package updateservice_test

// Giết Update Service và làm đứt kết nối PostgreSQL ở từng bước (06.20 mục 15, ca 9).
//
// Dịch vụ chạy trong một tiến trình con: chính tệp test này, chạy lại với biến childEnv. Trước
// mỗi lần sửa đĩa, mỗi câu sửa database và quanh mỗi commit, tiến trình con đếm một bước; tới
// bước được chỉ định thì nó tự gửi SIGKILL cho mình. Sau đó test chạy lại dịch vụ, làm tiếp như
// Console, rồi đòi kết quả y như khi không có gì xảy ra. Băm tệp không sửa gì nên không là một
// bước: chết lúc đang băm giống hệt chết ở bước ngay sau nó.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

// childEnv là biến mang cấu hình của tiến trình con. Có nó thì TestMain chạy dịch vụ thay vì
// chạy test.
const childEnv = "EDR_TEST_UPDATE_SERVICE_CHILD"

// stepMark đứng đầu mỗi dòng stderr nêu một bước, để tách khỏi log của dịch vụ.
const stepMark = "bước: "

// childConfig là cấu hình của tiến trình con.
type childConfig struct {
	DSN      string         // Database của lab, role runtime.
	StoreDir string         // Kho gói của lab.
	KeysDir  string         // Thư mục khoá của lab.
	Identity string         // Volume danh tính của Update Service.
	Kill     int            // Chết ở bước thứ mấy, đếm từ 1; 0 là không chết.
	Catalog  catalogAddress // Agent Management mà dịch vụ báo; Address rỗng là không có.
}

// runChild chạy dịch vụ tới khi stdin đóng. In địa chỉ cổng gRPC ở dòng đầu của stdout; mỗi
// dòng đọc được từ stdin là một lần nhờ soát kho hoặc báo danh mục, trả lời bằng một dòng. Trả mã thoát.
func runChild(raw string) int {
	if err := serveChild(raw); err != nil {
		fmt.Fprintln(os.Stderr, "tiến trình con:", err)
		return 1
	}
	return 0
}

// serveChild làm phần việc của runChild. Trả lỗi khi không dựng được dịch vụ.
func serveChild(raw string) error {
	var cfg childConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return err
	}
	var steps atomic.Int64
	step := func(what string) {
		n := steps.Add(1)
		fmt.Fprintf(os.Stderr, "%s%d %s\n", stepMark, n, what)
		if int(n) == cfg.Kill {
			_ = syscall.Kill(os.Getpid(), syscall.SIGKILL) // Không defer, không đóng gì: như kill -9 hay OOM.
			select {}
		}
	}
	db, err := watchedDB(cfg.DSN, func(point string, _ bool) fault { step(point); return noFault })
	if err != nil {
		return err
	}
	files, err := store.Open(cfg.StoreDir)
	if err != nil {
		return err
	}
	files.OnWrite(func(op, name string) { step(op + " " + name) })
	identity, err := mtls.Load(filepath.Join(cfg.Identity, "ca.crt"), filepath.Join(cfg.Identity, "tls.crt"), filepath.Join(cfg.Identity, "tls.key"), mtls.UpdateService)
	if err != nil {
		return err
	}
	parts := assembly{db: db, files: files, keysDir: cfg.KeysDir, identity: identity, minFree: minFree, now: time.Now,
		log: slog.New(slog.NewTextHandler(os.Stderr, nil)), metrics: prometheus.NewRegistry()}
	if cfg.Catalog.Address != "" {
		if parts.catalog, err = cfg.Catalog.dial(); err != nil {
			return err
		}
	}
	service, err := parts.build()
	if err != nil {
		return err
	}
	ctx := context.Background() // Tiến trình thoát là dừng mọi thứ.
	go service.importer.Run(ctx)
	<-service.importer.Ready()
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	go func() { _ = service.server.Serve(listener) }()
	fmt.Println(listener.Addr())
	for asks := bufio.NewScanner(os.Stdin); asks.Scan(); {
		// Có Agent Management thì chạy trọn một lượt báo, trong đó có lượt soát. Vòng báo không tự chạy:
		// số bước phải như nhau ở mọi lần chạy.
		work := service.importer.Sweep
		if parts.catalog != nil {
			work = func(ctx context.Context) error { return service.catalog.Report(ctx, service.importer) }
		}
		if err := work(ctx); err != nil {
			return err
		}
		fmt.Println("đã soát")
	}
	return nil
}

// ending là kết cục của một tiến trình con.
type ending struct {
	killed bool     // Đã chết đúng ở bước được chỉ định.
	steps  []string // Các bước đã tới, bước cuối là bước bị giết.
}

// runUntil chạy dịch vụ trong tiến trình con, làm drive, nhờ nó soát kho một lần rồi cho dừng.
// kill là bước phải chết; 0 là chạy hết.
//
// drive trả lỗi khi mất liên lạc với dịch vụ. Test hỏng khi dịch vụ chết vì lý do khác.
func (s *stage) runUntil(t *testing.T, kill int, drive func(i importer) error) ending {
	t.Helper()
	identity := identities(t)
	config, err := json.Marshal(childConfig{DSN: dsnFor(s.database, "update_service_runtime"), StoreDir: s.storeDir, KeysDir: s.keysDir,
		Identity: filepath.Join(identity, mtls.UpdateService), Kill: kill, Catalog: s.catalogAddress()})
	require.NoError(t, err)
	command := exec.CommandContext(t.Context(), os.Args[0]) // #nosec G204 -- chính tệp test đang chạy
	// Mặc định tiến trình dựng với -race ngủ một giây trước khi thoát.
	command.Env = append(os.Environ(), childEnv+"="+string(config), "GOMAXPROCS=2", "GORACE=atexit_sleep_ms=0")
	var log bytes.Buffer
	command.Stderr = &log
	ask, err := command.StdinPipe()
	require.NoError(t, err)
	answers, err := command.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, command.Start())

	lines := bufio.NewScanner(answers)
	var lost error
	if lines.Scan() { // Không có dòng nào: chết trước khi mở cổng.
		address := lines.Text()
		lost = drive(s.sender(dial(t, identity, mtls.APIGateway, address)))
		if lost == nil {
			_, _ = io.WriteString(ask, "soát\n") // Lỗi thì tiến trình đã chết; Wait bên dưới cho biết.
			lines.Scan()
		}
	}
	_ = ask.Close()
	err = command.Wait()
	t.Logf("log của tiến trình con (bước chết: %d):\n%s", kill, log.String())
	require.NotContains(t, log.String(), "DATA RACE")
	var out ending
	for line := range strings.Lines(log.String()) {
		if after, ok := strings.CutPrefix(line, stepMark); ok {
			out.steps = append(out.steps, strings.TrimSpace(after))
		}
	}
	ended := command.ProcessState.Sys().(syscall.WaitStatus)
	out.killed = ended.Signaled() && ended.Signal() == syscall.SIGKILL
	if !out.killed {
		require.NoError(t, err)
		require.NoError(t, lost, "mất liên lạc với một dịch vụ không bị giết")
	}
	return out
}

// stage là trạng thái của một câu chuyện, sống qua các lần dịch vụ chết.
type stage struct {
	*lab
	who    *am.AdminActor    // Administrator đang nhập gói; vẫn là người đó sau khi dịch vụ chạy lại.
	file   []byte            // Tệp người đó đang gửi.
	upload string            // Lượt mà trình duyệt đang nhớ; rỗng khi chưa nhận được trả lời nào.
	want   map[string]string // Kho phải có đúng các tệp này khi xong.
	poke   func()            // Nhờ dịch vụ xét lại ngay trong lúc chờ kiểm; nil thì chỉ chờ.
	ids    []string          // Mã các gói của phần chuẩn bị, theo nghĩa riêng của từng câu chuyện.
	host   *catalogHost      // Agent Management của câu chuyện; nil khi việc đó không cần nó.
}

// serving là cách chạy dịch vụ của câu chuyện trong tiến trình của test.
func (s *stage) serving(t *testing.T) serving {
	t.Helper()
	if s.host == nil {
		return serving{}
	}
	return serving{catalog: s.host.client(t), byHand: true}
}

// catalogAddress là cách tiến trình con gọi Agent Management của câu chuyện.
func (s *stage) catalogAddress() catalogAddress {
	if s.host == nil {
		return catalogAddress{}
	}
	return s.host.address
}

// sender là người gửi của câu chuyện, gọi vào client.
func (s *stage) sender(client updatev1.PackageAdminServiceClient) importer {
	return importer{client: client, actor: s.who}
}

// story là một việc mà dịch vụ có thể bị dừng ở giữa.
type story struct {
	name string // Tên ca.
	// prepare dựng kho và database trước lúc việc đó bắt đầu, với dịch vụ chưa chạy.
	prepare func(t *testing.T, s *stage)
	// drive làm việc của người dùng. Gọi lại sau khi mất liên lạc thì làm tiếp từ chỗ dừng. Trả
	// lỗi gRPC khi mất liên lạc.
	drive func(t *testing.T, i importer, s *stage) error
	// check so kết quả cuối, sau một lượt soát kho.
	check func(t *testing.T, i importer, s *stage)
}

// deliver gửi s.file như Console: hỏi lại lượt đang có rồi gửi tiếp từ số byte server đã nhận.
// Trả lượt đã kết thúc, hoặc lỗi gRPC đầu tiên.
func (i importer) deliver(t *testing.T, s *stage) (*updatev1.PackageUpload, error) {
	t.Helper()
	tick := time.NewTicker(10 * time.Millisecond) // Nhịp hỏi tiến độ trong lúc chờ kiểm.
	defer tick.Stop()
	for {
		if s.upload == "" {
			// Chưa biết lượt nào: mở trang ra mà thấy lượt của mình đang dở thì chọn lại tệp để gửi tiếp.
			got, err := i.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: i.actor})
			if err != nil {
				return nil, err
			}
			if all := got.GetUploads(); len(all) > 0 && active(all[0]) {
				s.upload = all[0].GetUploadId()
				continue
			}
			begun, err := i.client.BeginUpload(t.Context(), &updatev1.BeginUploadRequest{Actor: i.actor, RequestId: uuid.NewString(),
				FileName: "goi.edrpkg", SizeBytes: uint64(len(s.file))})
			if err != nil {
				return nil, err
			}
			s.upload = begun.GetUpload().GetUploadId()
		}
		got, err := i.client.GetUpload(t.Context(), &updatev1.GetUploadRequest{Actor: i.actor, UploadId: s.upload})
		if err != nil {
			return nil, err
		}
		u := got.GetUpload()
		switch {
		case u.GetState() == updatev1.UploadState_UPLOAD_STATE_RECEIVING:
			if _, err := i.append(t, s.upload, s.file, int(u.GetReceivedBytes())); err != nil { // #nosec G115 -- không quá cỡ tệp
				return nil, err
			}
		case active(u):
			if s.poke != nil {
				s.poke()
			}
			<-tick.C
		default:
			return u, nil
		}
	}
}

// active cho biết lượt chưa kết thúc.
func active(u *updatev1.PackageUpload) bool {
	return u.GetState() == updatev1.UploadState_UPLOAD_STATE_RECEIVING || u.GetState() == updatev1.UploadState_UPLOAD_STATE_VERIFYING
}

// deliverAll là drive của mọi câu chuyện chỉ gửi một tệp.
func deliverAll(t *testing.T, i importer, s *stage) error {
	t.Helper()
	_, err := i.deliver(t, s)
	return err
}

// contents trả các tệp phải có trong kho khi thư mục dir giữ gói file, với các tệp files.
func contents(dir string, header []byte, files ...part) map[string]string {
	out := map[string]string{filepath.Join(dir, packagecontract.ManifestFileName): hexSum(header)}
	for _, f := range files {
		out[filepath.Join(dir, f.name)] = hexSum(f.data)
	}
	return out
}

// twoParts là hai tệp của một gói dài hơn một phần, để có cả phần đầu tiên lẫn phần nối tiếp.
func twoParts() []part {
	return []part{{"edr-agent.msi", noise(1, partBytes)}, {"edrdrv.sys", noise(2, 1000)}}
}

// requireOneImport đòi kho có đúng một gói đang sống, dùng được, và đúng imports bản ghi nhập
// thành công. Trả gói đó.
func (s *stage) requireOneImport(t *testing.T, i importer, imports int) *updatev1.StoredPackage {
	t.Helper()
	live := i.livePackages(t)
	require.Len(t, live, 1)
	require.Equal(t, updatev1.PackageState_PACKAGE_STATE_AVAILABLE, live[0].GetState())
	rows := s.audit(t, "package.import")
	require.Len(t, rows, imports)
	for _, row := range rows {
		require.Equal(t, "success", row.Outcome)
	}
	require.Len(t, s.verify(t, "agent/1.0.0").Manifest.Files, 2)
	return live[0]
}

// stories là mọi việc mà dịch vụ có thể bị dừng ở giữa.
func stories() []story {
	// stored nhập trước một gói Agent 1.0.0 rồi dừng dịch vụ. Trả gói đó để test ký thêm.
	stored := func(t *testing.T, s *stage) draft {
		t.Helper()
		key := s.signingKey(t, "agent/k1.pem")
		d := newDraft(t, packagecontract.KindAgent, "1.0.0", twoParts()...)
		s.file = d.sign(t, key)
		service := s.start(t, serving{})
		s.ids = []string{s.sender(service.client).store(t, s.file).GetPackageId()}
		service.stop()
		s.want = s.tree(t)
		return d
	}
	return []story{
		{
			name: "nhập gói mới",
			prepare: func(t *testing.T, s *stage) {
				d := newDraft(t, packagecontract.KindAgent, "1.0.0", twoParts()...)
				s.file = d.sign(t, s.signingKey(t, "agent/k1.pem"))
				s.want = contents("agent/1.0.0", s.file[:len(s.file)-len(d.content)], twoParts()...)
			},
			drive: deliverAll,
			check: func(t *testing.T, i importer, s *stage) { s.requireOneImport(t, i, 1) },
		},
		{
			name: "thay gói thiếu tệp",
			prepare: func(t *testing.T, s *stage) {
				stored(t, s)
				require.NoError(t, os.Remove(filepath.Join(s.storeDir, "agent/1.0.0/edrdrv.sys")))
			},
			drive: deliverAll,
			check: func(t *testing.T, i importer, s *stage) {
				require.NotEqual(t, s.ids[0], s.requireOneImport(t, i, 2).GetPackageId())
				require.Len(t, s.audit(t, "package.missing"), 1)
			},
		},
		{
			name: "thay gói có tệp hỏng mà cỡ không đổi",
			prepare: func(t *testing.T, s *stage) {
				stored(t, s)
				require.NoError(t, os.WriteFile(filepath.Join(s.storeDir, "agent/1.0.0/edrdrv.sys"), noise(9, 1000), 0o600))
			},
			drive: deliverAll,
			check: func(t *testing.T, i importer, s *stage) {
				require.NotEqual(t, s.ids[0], s.requireOneImport(t, i, 2).GetPackageId())
				require.Len(t, s.audit(t, "package.missing"), 1)
			},
		},
		{
			name: "thêm chữ ký số",
			prepare: func(t *testing.T, s *stage) {
				s.file = stored(t, s).sign(t, s.signingKey(t, "agent/k2.pem"))
				delete(s.want, "agent/1.0.0/package.manifest") // Phần đầu gộp so bằng requireOneImport.
			},
			drive: deliverAll,
			check: func(t *testing.T, i importer, s *stage) {
				got := s.requireOneImport(t, i, 2)
				require.Equal(t, s.ids[0], got.GetPackageId(), "vẫn là lần nhập cũ")
				require.Len(t, got.GetKeyIds(), 2)
				require.Len(t, s.verify(t, "agent/1.0.0").KeyIDs, 2)
				rows := s.audit(t, "package.import")
				require.True(t, rows[0].Details["signatures_added"] == true || rows[1].Details["signatures_added"] == true, rows)
			},
		},
		{
			name: "gói sai mã băm",
			prepare: func(t *testing.T, s *stage) {
				s.file = newDraft(t, packagecontract.KindAgent, "1.0.0", twoParts()...).sign(t, s.signingKey(t, "agent/k1.pem"))
				s.file[len(s.file)-1] ^= 1
				s.want = map[string]string{}
			},
			drive: deliverAll,
			check: func(t *testing.T, i importer, s *stage) {
				require.Empty(t, i.livePackages(t))
				rows := s.audit(t, "package.import")
				require.Len(t, rows, 1)
				require.Equal(t, "failure", rows[0].Outcome)
				// Chết sau khi đã dời chỗ nhận đi mà chưa commit thì lần sau không còn gì để băm lại.
				require.Contains(t, []string{string(packagecontract.ReasonHashMismatch), string(contract.ReasonStoreFailed)}, rows[0].Reason)
			},
		},
		{
			name: "huỷ lượt",
			prepare: func(t *testing.T, s *stage) {
				s.file = newDraft(t, packagecontract.KindAgent, "1.0.0", twoParts()...).sign(t, s.signingKey(t, "agent/k1.pem"))
				service := s.start(t, serving{})
				i := s.sender(service.client)
				s.upload = i.begin(t, len(s.file)).GetUploadId()
				_, err := i.append(t, s.upload, s.file, 0)
				require.NoError(t, err)
				service.stop()
				s.want = map[string]string{}
			},
			drive: func(t *testing.T, i importer, s *stage) error {
				_, err := i.client.CancelUpload(t.Context(), &updatev1.CancelUploadRequest{Actor: i.actor, UploadId: s.upload})
				if status.Code(err) == codes.FailedPrecondition {
					return nil // Lần trước đã huỷ xong mà không kịp trả lời.
				}
				return err
			},
			check: func(t *testing.T, i importer, s *stage) {
				got, err := i.client.GetUpload(t.Context(), &updatev1.GetUploadRequest{Actor: i.actor, UploadId: s.upload})
				require.NoError(t, err)
				require.Equal(t, updatev1.UploadState_UPLOAD_STATE_CANCELLED, got.GetUpload().GetState())
				require.Len(t, s.audit(t, "package.upload_cancel"), 1)
				require.Empty(t, s.audit(t, "package.import"))
			},
		},
		{name: "soát kho", prepare: prepareMessyStore, drive: func(*testing.T, importer, *stage) error { return nil }, check: checkMessyStore},
	}
}

// prepareMessyStore dựng một kho cần mọi việc của lượt soát cùng lúc:
//   - 1.0.0 không có dòng, nằm ở .locked: phải được nhận lại;
//   - 1.1.0 có dòng nhưng thư mục của nó nằm ở .locked dưới một tên lạ: phải được trả lại;
//   - 1.2.0 mất một tệp: phải thành thiếu tệp;
//   - 1.3.0 dùng được, có thêm một bản thừa ở .locked: bản thừa phải bị xoá;
//   - một lượt tải lên bỏ quên 3 giờ: phải hết hạn;
//   - một thư mục trong .staging và một trong .trash không ai nhận: phải bị xoá.
func prepareMessyStore(t *testing.T, s *stage) {
	key := s.signingKey(t, "agent/k1.pem")
	service := s.start(t, serving{})
	i := s.sender(service.client)
	for n := range 4 {
		version := fmt.Sprintf("1.%d.0", n)
		file := newDraft(t, packagecontract.KindAgent, version, part{"a.bin", noise(byte(n), 100)}, part{"b.bin", []byte("b")}).sign(t, key)
		s.ids = append(s.ids, i.store(t, file).GetPackageId())
	}
	s.want = s.tree(t)
	delete(s.want, "agent/1.2.0/b.bin")
	s.file = newDraft(t, packagecontract.KindAgent, "2.0.0", twoParts()...).sign(t, key)
	s.upload = i.begin(t, len(s.file)).GetUploadId()
	_, err := i.append(t, s.upload, s.file, 0)
	require.NoError(t, err)
	service.stop()

	s.forget(t, s.ids[0])
	_, err = s.admin.ExecContext(t.Context(), `UPDATE package_upload SET created_at = now() - interval '3 hours', updated_at = now() - interval '3 hours' WHERE upload_id = $1`, s.upload)
	require.NoError(t, err)
	at := func(name string) string { return filepath.Join(s.storeDir, name) }
	require.NoError(t, os.MkdirAll(at(".locked"), 0o700))
	require.NoError(t, os.Rename(at("agent/1.0.0"), at(".locked/"+uuid.NewString())))
	require.NoError(t, os.Rename(at("agent/1.1.0"), at(".locked/"+uuid.NewString())))
	require.NoError(t, os.Remove(at("agent/1.2.0/b.bin")))
	require.NoError(t, os.CopyFS(at(".locked/"+uuid.NewString()), os.DirFS(at("agent/1.3.0"))))
	for _, dir := range []string{".staging/", ".trash/"} {
		require.NoError(t, os.CopyFS(at(dir+uuid.NewString()), os.DirFS(at("agent/1.3.0"))))
	}
}

// forget xoá mọi dòng về gói packageID, như khi database được khôi phục về trước lúc nhập nó.
func (l *lab) forget(t *testing.T, packageID string) {
	t.Helper()
	for _, statement := range []string{`DELETE FROM package_upload WHERE package_id = $1`, `DELETE FROM package WHERE package_id = $1`} {
		_, err := l.admin.ExecContext(t.Context(), statement, packageID)
		require.NoError(t, err)
	}
}

// checkMessyStore đòi kho của prepareMessyStore đã được dọn, mỗi việc để lại đúng một bản ghi.
func checkMessyStore(t *testing.T, i importer, s *stage) {
	states := map[string]updatev1.PackageState{}
	for _, p := range i.livePackages(t) {
		states[p.GetVersion()] = p.GetState()
	}
	require.Equal(t, map[string]updatev1.PackageState{
		"1.0.0": updatev1.PackageState_PACKAGE_STATE_AVAILABLE,
		"1.1.0": updatev1.PackageState_PACKAGE_STATE_AVAILABLE,
		"1.2.0": updatev1.PackageState_PACKAGE_STATE_MISSING,
		"1.3.0": updatev1.PackageState_PACKAGE_STATE_AVAILABLE,
	}, states)
	require.Len(t, s.audit(t, "package.adopt"), 1)
	require.Len(t, s.audit(t, "package.missing"), 2, "1.1.0 lúc đầu và 1.2.0")
	require.Len(t, s.audit(t, "package.recover"), 1)
	rows := s.audit(t, "package.import")
	require.Equal(t, "UPLOAD_EXPIRED", rows[len(rows)-1].Reason)
	require.Len(t, rows, 5, "bốn lần nhập và một lượt hết hạn")
}

// newStage dựng một lab đã qua phần chuẩn bị của câu chuyện.
func (st story) newStage(t *testing.T) *stage {
	t.Helper()
	s := &stage{lab: newLab(t), who: actor(auth.RoleAdministrator)}
	st.prepare(t, s)
	return s
}

// settle chạy lại dịch vụ, làm nốt câu chuyện và so kết quả. Soát thêm một lượt nữa không được
// đổi gì.
func (st story) settle(t *testing.T, s *stage) {
	t.Helper()
	service := s.start(t, s.serving(t))
	i := s.sender(service.client)
	require.NoError(t, st.drive(t, i, s))
	st.finish(t, service, i, s)
}

// finish soát kho rồi so kết quả, hai lần.
func (st story) finish(t *testing.T, service *running, i importer, s *stage) {
	t.Helper()
	for range 2 {
		service.round(t)
		tree := s.tree(t)
		if _, compared := s.want["agent/1.0.0/package.manifest"]; !compared && len(s.want) > 0 {
			delete(tree, "agent/1.0.0/package.manifest")
		}
		require.Equal(t, s.want, tree)
		require.Zero(t, service.gauge(t, "edr_update_unowned_dirs"))
		st.check(t, i, s)
	}
}

// TestKilledServiceFinishesTheJobAfterRestart giết dịch vụ ở từng bước của từng câu chuyện.
func TestKilledServiceFinishesTheJobAfterRestart(t *testing.T) {
	t.Parallel()
	for _, st := range slices.Concat(stories(), revocationStories(), removalStories()) {
		t.Run(st.name, func(t *testing.T) {
			t.Parallel()
			run := func(t *testing.T, kill int) ending {
				t.Helper()
				s := st.newStage(t)
				end := s.runUntil(t, kill, func(i importer) error { return st.drive(t, i, s) })
				st.settle(t, s)
				return end
			}
			whole := run(t, 0) // Chạy trọn một lần để biết có bao nhiêu bước.
			require.False(t, whole.killed)
			require.Greater(t, len(whole.steps), 8, "phải đếm được các bước")
			for n := range len(whole.steps) {
				t.Run(whole.steps[n], func(t *testing.T) {
					t.Parallel()
					require.True(t, run(t, n+1).killed, "dịch vụ phải chết ở bước này")
				})
			}
		})
	}
}

// TestFileDamagedWhileTheServiceIsDown (06.20 mục 15, ca 9): dịch vụ chết sau khi gói đã tới chỗ
// Agent tải mà chưa commit, rồi một tệp ở đó bị hỏng. Lần chạy sau phải băm lại chứ không tin
// thư mục: lượt hỏng và gói rời khỏi chỗ Agent tải.
func TestFileDamagedWhileTheServiceIsDown(t *testing.T) {
	t.Parallel()
	st := stories()[0]
	s := st.newStage(t)
	steps := s.runUntil(t, 0, func(i importer) error { return st.drive(t, i, s) }).steps
	kill := 0
	for n, step := range steps {
		if strings.Contains(step, "-> agent/1.0.0") {
			kill = n + 2 // Bước ngay sau lần đổi chỗ, tính từ 1.
		}
	}
	require.NotZero(t, kill, steps)

	s = st.newStage(t)
	require.True(t, s.runUntil(t, kill, func(i importer) error { return st.drive(t, i, s) }).killed)
	require.Equal(t, s.want, s.tree(t), "gói đã ở chỗ đích, chưa có dòng")
	damaged := filepath.Join(s.storeDir, "agent/1.0.0/edrdrv.sys")
	require.NoError(t, os.WriteFile(damaged, noise(9, 1000), 0o600))

	service := s.start(t, serving{})
	i := s.sender(service.client)
	u, err := i.deliver(t, s)
	require.NoError(t, err)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_FAILED, u.GetState())
	require.Equal(t, string(packagecontract.ReasonHashMismatch), u.GetErrorCode())
	require.Equal(t, "edrdrv.sys", u.GetErrorDetail())
	service.sweep(t)
	require.Empty(t, s.tree(t), "không được để lại hay nhận lại gói của một lượt đã báo hỏng")
	require.Empty(t, i.livePackages(t))
	require.Len(t, s.audit(t, "package.import"), 1)
	i.store(t, s.file) // Nhập lại đúng tệp đó thì được.
}

// TestLostCommitAnswerDoesNotRepeatTheJob: kết nối tới PostgreSQL đứt đúng lúc commit, nên dịch
// vụ không biết giao dịch đã ghi hay chưa. Thử từng lần commit của từng câu chuyện, cả khi
// PostgreSQL chưa nhận được COMMIT lẫn khi đã ghi xong. Dịch vụ không khởi động lại.
func TestLostCommitAnswerDoesNotRepeatTheJob(t *testing.T) {
	t.Parallel()
	for _, st := range slices.Concat(stories(), revocationStories(), removalStories()) {
		t.Run(st.name, func(t *testing.T) {
			t.Parallel()
			// run chạy trọn câu chuyện, đứt ở lần commit thứ n theo kiểu how. Trả số lần commit.
			run := func(t *testing.T, n int, how fault) int {
				t.Helper()
				s := st.newStage(t)
				var commits atomic.Int64
				db, err := watchedDB(dsnFor(s.database, "update_service_runtime"), func(point string, writing bool) fault {
					// Lượt soát nào cũng chạy câu xoá lượt cũ, ở đây không xoá gì; số lượt soát thì đổi
					// theo thời gian chờ nên không đếm.
					if writing && !strings.Contains(point, "DELETE FROM package_upload") && int(commits.Add(1)) == n {
						return how
					}
					return noFault
				})
				require.NoError(t, err)
				t.Cleanup(func() { _ = db.Close() })
				run := s.serving(t)
				run.db = db
				service := s.start(t, run)
				i := s.sender(service.client)
				s.poke = func() { // Lượt gặp đúng lần đứt thì lỗi; lần sau làm lại.
					if s.host != nil {
						_ = service.catalog.Report(t.Context(), service.importer)
						return
					}
					_ = service.importer.Sweep(t.Context())
				}
				for attempt := 1; ; attempt++ {
					err := st.drive(t, i, s)
					if err == nil {
						break
					}
					require.Equal(t, codes.Unavailable, status.Code(err), err)
					require.Less(t, attempt, 3, "chỉ đứt một lần nên không được lỗi mãi")
				}
				s.poke()
				// Lượt báo nào cũng ghi giờ báo được, nên các lượt của finish không thuộc câu chuyện nữa.
				told := int(commits.Load())
				st.finish(t, service, i, s)
				return told
			}
			total := run(t, 0, noFault)
			require.Positive(t, total)
			for name, how := range map[string]fault{"trước khi ghi": dropBefore, "sau khi ghi": dropAfter} {
				for n := range total {
					t.Run(fmt.Sprintf("%s lần commit %d", name, n+1), func(t *testing.T) {
						t.Parallel()
						require.GreaterOrEqual(t, run(t, n+1, how), n+1, "phải tới được lần commit này")
					})
				}
			}
		})
	}
}
