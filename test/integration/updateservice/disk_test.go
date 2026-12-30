package updateservice_test

// Kho gói trên một đĩa nhỏ của riêng nó (06.20 mục 15, ca 15) và thư mục do root chép vào (mục
// 7.4). Hai việc này cần một hệ tệp đầy được và hai user khác nhau, nên dịch vụ thật chạy trong
// container với kho là một tmpfs vài chục MB, bằng đúng user của image. Đĩa của máy chạy test
// không bị đụng tới.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	dockercontainer "github.com/moby/moby/api/types/container"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"google.golang.org/grpc"

	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const (
	storePath   = "/srv/edr/packages" // Kho gói trong container, như Compose.
	serviceUser = "65532"             // User của image dịch vụ.
	boxMinFree  = 4 * mib             // Mức phải còn trống mà dịch vụ trong container giữ.
)

// box là một container có kho riêng. Tiến trình chính chỉ ngủ, để dịch vụ chết và chạy lại mà
// tmpfs vẫn còn.
type box struct {
	*lab
	container testcontainers.Container // Nơi dịch vụ chạy và test đóng vai người vận hành.
	identity  string                   // Thư mục gốc của các volume danh tính, trên máy chạy test.
	env       []string                 // Cấu hình của dịch vụ.
	exited    chan struct{}            // Đóng khi lần chạy hiện tại của dịch vụ đã dừng.
}

// newBox dựng container với kho rộng sizeMB, chưa chạy dịch vụ. Khoá công khai của lab phải được
// đặt trước khi gọi.
func (l *lab) newBox(t *testing.T, sizeMB int) *box {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "edr-update-service")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "../../../cmd/edr-update-service") // #nosec G204 -- đường dẫn tạm của test
	build.Env = append(os.Environ(), "CGO_ENABLED=0")                                                         // Image Alpine không có glibc.
	output, err := build.CombinedOutput()
	require.NoError(t, err, string(output))

	b := &box{lab: l, identity: identities(t)}
	var files []testcontainers.ContainerFile
	for _, name := range []string{"ca.crt", "tls.crt", "tls.key", "client/tls.crt", "client/tls.key"} {
		files = append(files, testcontainers.ContainerFile{HostFilePath: filepath.Join(b.identity, mtls.UpdateService, name), ContainerFilePath: "/etc/edr/internal-tls/" + name, FileMode: 0o644})
	}
	keys, err := filepath.Glob(filepath.Join(l.keysDir, "*", "*.pem"))
	require.NoError(t, err)
	for _, key := range keys {
		name, err := filepath.Rel(l.keysDir, key)
		require.NoError(t, err)
		files = append(files, testcontainers.ContainerFile{HostFilePath: key, ContainerFilePath: "/etc/edr/package-keys/" + name, FileMode: 0o644})
	}
	// Dùng lại image PostgreSQL đã có trên máy: chỉ cần shell và các lệnh cơ bản.
	b.container, err = testcontainers.Run(t.Context(), "postgres:16.16-alpine",
		testcontainers.WithEntrypoint("sleep"), testcontainers.WithCmd("3600"),
		testcontainers.WithExposedPorts("8080/tcp"), testcontainers.WithFiles(files...),
		testcontainers.WithHostConfigModifier(func(host *dockercontainer.HostConfig) {
			// Gắn thẳng thay vì chép vào: nén 37 MB trong tiến trình có -race mất hơn mười giây.
			host.Binds = []string{binary + ":/usr/local/bin/edr-update-service:ro"}
			host.Tmpfs = map[string]string{storePath: fmt.Sprintf("size=%dm,uid=%s,mode=0755", sizeMB, serviceUser)}
		}))
	testcontainers.CleanupContainer(t, b.container, testcontainers.StopTimeout(0)) // sleep không nghe SIGTERM; đừng chờ nó.
	require.NoError(t, err)
	b.root(t, "mkdir -p /etc/edr/package-keys/agent /etc/edr/package-keys/content /etc/edr/package-keys/rules")
	address, err := pgContainer.ContainerIP(t.Context())
	require.NoError(t, err)
	b.env = []string{
		"EDR_UPDATE_SERVICE_DATABASE_URL=postgres://update_service_runtime:" + password + "@" + address + ":5432/" + l.database + "?sslmode=disable",
		"EDR_UPDATE_SERVICE_KAFKA_BROKERS=127.0.0.1:9",         // Không ai nghe; bản sao kiểm toán nằm chờ.
		"EDR_UPDATE_SERVICE_AGENT_MANAGEMENT_ADDR=127.0.0.1:9", // Không ai nghe; bài này không xoá gói.
		"EDR_UPDATE_SERVICE_DETECTION_ENGINE_ADDR=127.0.0.1:9", // Như trên; bài này không có gói luật.
		"EDR_KAFKA_USER=update-service",
		"EDR_KAFKA_PASSWORD=" + password,
		"EDR_KAFKA_CA_FILE=/etc/edr/internal-tls/ca.crt",
		"EDR_UPDATE_SERVICE_MIN_FREE_BYTES=" + strconv.Itoa(boxMinFree),
	}
	return b
}

// run chạy dịch vụ bằng user của image, trên kho đang có, và chờ cổng gRPC mở. Trả người nhập gói.
func (b *box) run(t *testing.T) importer {
	t.Helper()
	b.exited = make(chan struct{})
	var log bytes.Buffer
	go func(exited chan struct{}) {
		defer close(exited)
		// Lệnh kết thúc khi dịch vụ chết hoặc container bị dọn; mã thoát không nói gì thêm.
		_, output, err := b.container.Exec(context.Background(), []string{"edr-update-service"}, tcexec.WithUser(serviceUser), tcexec.WithEnv(b.env), tcexec.Multiplexed())
		if err == nil {
			_, _ = io.Copy(&log, output)
		}
	}(b.exited)
	t.Cleanup(func() {
		b.kill(t)
		t.Logf("log của dịch vụ trong container:\n%s", log.String())
	})
	address, err := b.container.PortEndpoint(t.Context(), "8080/tcp", "")
	require.NoError(t, err)
	i := newImporter(dial(t, b.identity, mtls.APIGateway, address))
	require.Eventually(t, func() bool {
		_, err := i.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: i.actor}, grpc.WaitForReady(false))
		return err == nil
	}, waitLimit, 50*time.Millisecond, "dịch vụ trong container không mở cổng")
	return i
}

// kill giết dịch vụ và chờ nó dừng hẳn. Không chạy thì không làm gì.
func (b *box) kill(t *testing.T) {
	t.Helper()
	b.root(t, "pkill -9 -x edr-update-serv || true") // Linux cắt tên tiến trình còn 15 ký tự.
	<-b.exited
}

// root chạy một đoạn shell bằng root ngay trong kho, như người vận hành trên máy chủ. Trả phần
// lệnh in ra.
func (b *box) root(t *testing.T, script string) string {
	t.Helper()
	code, output, err := b.container.Exec(context.Background(), []string{"sh", "-euc", "cd " + storePath + "; " + script}, tcexec.WithUser("0"), tcexec.Multiplexed())
	require.NoError(t, err)
	data, err := io.ReadAll(output)
	require.NoError(t, err)
	require.Zero(t, code, "%s: %s", script, data)
	return strings.TrimSpace(string(data))
}

// free trả số byte còn trống của kho.
func (b *box) free(t *testing.T) int {
	t.Helper()
	blocks, err := strconv.Atoi(b.root(t, "df -k . | awk 'NR == 2 {print $4}'"))
	require.NoError(t, err)
	return blocks << 10
}

// refuseFull gửi phần kế tiếp và đòi nó bị từ chối vì hết chỗ, còn lượt giữ nguyên số byte.
func (i importer) refuseFull(t *testing.T, id string, file []byte) {
	t.Helper()
	before := i.settled(t, id).GetReceivedBytes()
	_, err := i.append(t, id, file, int(before)) // #nosec G115 -- không quá cỡ tệp
	require.Equal(t, contract.ReasonStoreFull, rpcerr.Reason(err), err)
	after := i.settled(t, id)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_RECEIVING, after.GetState())
	require.Equal(t, before, after.GetReceivedBytes())
}

// TestFullDiskPausesTheUpload (06.20 mục 15, ca 15): đĩa bị dịch vụ khác lấp giữa lúc gửi thì
// phần kế tiếp bị từ chối khi vẫn còn trống mức phải giữ, nên việc nhập không kéo các dịch vụ
// khác xuống. Dọn đĩa xong thì gửi tiếp từ chỗ cũ.
func TestFullDiskPausesTheUpload(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	b := l.newBox(t, 24)
	i := b.run(t)

	big := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", noise(1, 10*mib)}).sign(t, key)
	b.root(t, "dd if=/dev/zero of=day bs=1M count=12 2>/dev/null") // Còn 12 MB, trừ 4 MB phải giữ là không đủ 10 MB.
	id := i.begin(t, len(big)).GetUploadId()
	i.refuseFull(t, id, big)
	b.root(t, "rm day")
	_, err := i.append(t, id, big, 0)
	require.NoError(t, err)
	b.root(t, "dd if=/dev/zero of=day bs=1M count=11 2>/dev/null") // Đủ cho phần này nhưng không đủ cho cả gói.
	i.refuseFull(t, id, big)
	require.GreaterOrEqual(t, b.free(t), boxMinFree)
	b.kill(t) // Người vận hành dọn đĩa rồi khởi động lại dịch vụ.
	b.root(t, "rm day")
	again := b.run(t)
	again.actor = i.actor
	for u := again.settled(t, id); u.GetState() == updatev1.UploadState_UPLOAD_STATE_RECEIVING; u = again.settled(t, id) {
		_, err := again.append(t, id, big, int(u.GetReceivedBytes())) // #nosec G115 -- không quá cỡ tệp
		require.NoError(t, err)
	}
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available}, again.states(t))
	require.GreaterOrEqual(t, b.free(t), boxMinFree)

	// Đĩa hết chỗ thật sự giữa lúc ghi: mỗi tệp một byte chiếm cả một khối 4 KB, nên phép kiểm
	// theo số byte không thấy trước.
	var many []part
	for n := range 900 {
		many = append(many, part{fmt.Sprintf("tep-%03d", n), []byte{byte(n)}})
	}
	small := newDraft(t, packagecontract.KindAgent, "1.1.0", many...).sign(t, key)
	b.root(t, fmt.Sprintf("head -c %d /dev/zero > day", b.free(t)-boxMinFree-mib))
	// Mức phải giữ là 4 MB, còn các tệp này chiếm 3,6 MB: phần còn lại do dịch vụ khác lấp.
	b.kill(t)
	for n, value := range b.env {
		if strings.HasPrefix(value, "EDR_UPDATE_SERVICE_MIN_FREE_BYTES=") {
			b.env[n] = "EDR_UPDATE_SERVICE_MIN_FREE_BYTES=1"
		}
	}
	b.root(t, fmt.Sprintf("head -c %d /dev/zero > day2", b.free(t)-mib))
	last := b.run(t)
	id = last.begin(t, len(small)).GetUploadId()
	last.refuseFull(t, id, small)
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available}, last.states(t))
	b.root(t, "rm day day2")
	_, err = last.append(t, id, small, 0)
	require.NoError(t, err)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, last.settled(t, id).GetState())
	require.Equal(t, "901", b.root(t, "ls agent/1.1.0 | wc -l"))
	require.Len(t, l.audit(t, "package.import"), 2)
}

// TestDirectoriesCopiedInByRoot (06.20 mục 7.4): bản sao lưu do root chép vào thì dịch vụ không
// đổi được quyền, giờ sửa hay thư mục cha của nó. Gói đủ tệp vẫn được nhận lại; thư mục hỏng hay
// không vào được không chặn việc nhập gói cùng phiên bản, và không bị xoá.
func TestDirectoriesCopiedInByRoot(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	// Dài hơn một phần, để lần nhập lại băm gói trong kho trước khi thay nó.
	file := newDraft(t, packagecontract.KindAgent, "1.0.0", twoParts()...).sign(t, key)
	b := l.newBox(t, 32)
	i := b.run(t)
	stored := i.store(t, file)
	b.kill(t)
	b.root(t, "cp -r agent/1.0.0 /tmp/sao-luu; rm -r agent/1.0.0; umask 022; cp -r /tmp/sao-luu agent/1.0.0; chmod 644 agent/1.0.0/*")
	require.Equal(t, "0", b.root(t, "stat -c %u agent/1.0.0"))
	l.forget(t, stored.GetPackageId())

	i = b.run(t)
	require.True(t, l.eventually(t, func() bool { return len(i.livePackages(t)) == 1 }), "gói do root chép vào phải được nhận lại")
	require.Equal(t, available, i.states(t)["1.0.0"])

	// Một tệp của gói đó hỏng: dịch vụ không dời riêng được tệp ra khỏi thư mục của root.
	b.root(t, "echo sai | dd of=agent/1.0.0/edrdrv.sys conv=notrunc 2>/dev/null")
	again := i.store(t, file)
	require.False(t, again.GetAlreadyStored())
	require.Equal(t, hexSum(twoParts()[1].data), strings.Fields(b.root(t, "sha256sum agent/1.0.0/edrdrv.sys"))[0])
	require.Equal(t, serviceUser, b.root(t, "stat -c %u agent/1.0.0"))

	// Thư mục root mà dịch vụ không vào được.
	b.root(t, "mkdir -m 700 agent/1.1.0; echo ghi-chu > agent/1.1.0/ghi-chu")
	_, next := agentPackage(t, "1.1.0", 2, key)
	i.store(t, next)
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available, "1.1.0": available}, i.states(t))
	require.Equal(t, "ghi-chu", b.root(t, "cat agent/.*/ghi-chu"), "thư mục của người vận hành còn nguyên, dưới một tên Agent không tải được")
}
