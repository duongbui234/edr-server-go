// Package integrationservice_test kiểm Integration Service trên PostgreSQL và Redpanda
// thật (LLD 06.22 mục 14, seam 2: biên gRPC và topic alert một đầu, máy chủ TLS do test
// điều khiển đầu kia). Cả gói dùng chung một container mỗi loại; mỗi test có database
// và topic riêng nên chạy song song được.
package integrationservice_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/test/bufconn"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

const (
	password   = "test-only-password"      // Mật khẩu chung của mọi role trong container thử.
	templateDB = "edr_integration_service" // Database do provision.sh tạo và migration dựng bảng. Mỗi test chép ra một bản.
	waitLimit  = 30 * time.Second          // Trần chờ một điều kiện. Chỉ chạm tới khi test sắp hỏng.
	pollEvery  = 20 * time.Millisecond     // Khoảng giữa hai lần xem lại điều kiện.
	// brokerScript khởi động Redpanda sau khi test ghi địa chỉ nhìn từ host: broker chỉ
	// biết cổng trên host sau khi container chạy.
	brokerScript = `while [ ! -f /tmp/kafka-address ]; do sleep 0.1; done
		exec rpk redpanda start --mode=dev-container --smp=1 --memory=512M --check=false --reactor-backend=epoll \
		  --kafka-addr "internal://0.0.0.0:29092,external://0.0.0.0:9092" \
		  --advertise-kafka-addr "internal://127.0.0.1:29092,external://$(cat /tmp/kafka-address)"`
)

var (
	pgContainer *tcpostgres.PostgresContainer // Để chạy provision.sh.
	pgAddress   url.URL                       // Địa chỉ PostgreSQL với tài khoản superuser, database postgres.
	serverDB    *sql.DB                       // Superuser trên database postgres: tạo database của test.

	brokerContainer testcontainers.Container // Redpanda dùng chung.
	brokers         []string                 // Địa chỉ Redpanda nhìn từ host.
	kafka           *kgo.Client              // Client gửi bản ghi và lệnh quản trị của test.
)

func TestMain(m *testing.M) {
	if config := os.Getenv(senderEnv); config != "" {
		os.Exit(runSender(config)) // Tiến trình gửi của một test: không dựng container, không chạy test.
	}
	if config := os.Getenv(emailSenderEnv); config != "" {
		os.Exit(runEmailSender(config)) // Như trên, cho luồng gửi email.
	}
	if config := os.Getenv(iocPullerEnv); config != "" {
		os.Exit(runIocPuller(config)) // Như trên, cho vòng kéo nguồn IoC.
	}
	os.Exit(run(m))
}

// run dựng PostgreSQL và Redpanda song song rồi chạy test. Tách khỏi TestMain để defer
// dọn container chạy trước os.Exit. Trả 1 khi không dựng được.
func run(m *testing.M) int {
	ctx := context.Background()
	var pgErr, brokerErr error
	var starting sync.WaitGroup
	starting.Go(func() { pgErr = startPostgres(ctx) })
	starting.Go(func() { brokerErr = startBroker(ctx) })
	starting.Wait()
	defer func() {
		_ = testcontainers.TerminateContainer(pgContainer)
		_ = testcontainers.TerminateContainer(brokerContainer)
	}()
	if err := errors.Join(pgErr, brokerErr); err != nil {
		fmt.Fprintln(os.Stderr, "dựng môi trường test Integration Service (cần Docker):", err)
		return 1
	}
	defer kafka.Close()
	return m.Run()
}

// startBroker dựng Redpanda một node và chờ tới khi nó nhận kết nối.
func startBroker(ctx context.Context) error {
	var err error
	brokerContainer, err = testcontainers.Run(ctx, "redpandadata/redpanda:v26.3.1",
		testcontainers.WithExposedPorts("9092/tcp"),
		testcontainers.WithWaitStrategy(wait.ForMappedPort("9092/tcp")),
		testcontainers.WithEntrypoint("/bin/sh", "-ec"), testcontainers.WithCmd(brokerScript))
	if err != nil {
		return fmt.Errorf("dựng Redpanda: %w", err)
	}
	address, err := brokerContainer.PortEndpoint(ctx, "9092/tcp", "")
	if err != nil {
		return fmt.Errorf("địa chỉ Redpanda: %w", err)
	}
	// Ghi tệp tạm rồi đổi tên, để broker không đọc phải địa chỉ ghi dở.
	code, output, err := brokerContainer.Exec(ctx, []string{"/bin/sh", "-ec",
		`echo "$1" >/tmp/kafka-address.tmp && mv /tmp/kafka-address.tmp /tmp/kafka-address`, "sh", address}, tcexec.Multiplexed())
	if err != nil {
		return fmt.Errorf("ghi địa chỉ Redpanda: %w", err)
	}
	if code != 0 {
		out, _ := io.ReadAll(output)
		return fmt.Errorf("ghi địa chỉ Redpanda trả mã %d: %s", code, out)
	}
	brokers = []string{address}
	if kafka, err = kgo.NewClient(kgo.SeedBrokers(address)); err != nil {
		return fmt.Errorf("dựng client Kafka: %w", err)
	}
	for deadline := time.Now().Add(waitLimit); ; time.Sleep(100 * time.Millisecond) {
		ping, cancel := context.WithTimeout(ctx, time.Second)
		err := kafka.Ping(ping)
		cancel()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("chờ Redpanda lên: %w", err)
		}
	}
}

// eventually chờ tới khi condition đúng, trần waitLimit. Không dùng require.Eventually
// vì nó gọi condition ở goroutine khác, mà condition ở đây có require.
func eventually(t *testing.T, condition func() bool, what string) {
	t.Helper()
	for deadline := time.Now().Add(waitLimit); !condition(); time.Sleep(pollEvery) {
		if time.Now().After(deadline) {
			require.FailNow(t, "quá hạn chờ: "+what)
		}
	}
}

// startPostgres dựng PostgreSQL, cấp role bằng đúng provision.sh của Compose và
// chạy migration thật bằng role migration, để test quyền đúng như lab.
func startPostgres(ctx context.Context) error {
	const scripts = "../../../deploy/compose/postgres/"
	// provision.sh chạy với "set -u": thiếu mật khẩu của một dịch vụ là dừng, nên đặt đủ.
	env := map[string]string{"PGPASSWORD": password}
	for _, service := range []string{"AGENT_MANAGEMENT", "AGENT_GATEWAY", "IDENTITY_ACCESS", "DLQ", "EVENT_SEARCH", "ALERT_MANAGEMENT", "DETECTION_ENGINE", "INTEGRATION_SERVICE", "UPDATE_SERVICE"} {
		env["EDR_"+service+"_DB_MIGRATION_PASSWORD"] = password
		env["EDR_"+service+"_DB_RUNTIME_PASSWORD"] = password
	}
	env["EDR_AGENT_MANAGEMENT_DB_RESTORE_PASSWORD"] = password
	var files []testcontainers.ContainerFile
	for _, name := range []string{"provision.sh", "service.sql", "restore-role.sql"} {
		files = append(files, testcontainers.ContainerFile{HostFilePath: scripts + name, ContainerFilePath: "/etc/edr/postgres/" + name, FileMode: 0o644})
	}
	var err error
	pgContainer, err = tcpostgres.Run(ctx, "postgres:16.16-alpine",
		tcpostgres.WithDatabase("postgres"), tcpostgres.WithUsername("postgres"), tcpostgres.WithPassword(password),
		testcontainers.WithEnv(env), testcontainers.WithFiles(files...),
		// max_connections=400: các bài chạy song song, mỗi bài có người gửi, vòng theo dõi và
		// người đưa cảnh báo cùng dùng database; mặc định 100 làm bài hỏng vì hết chỗ nối.
		// fsync=off: dữ liệu test không cần sống qua mất điện.
		testcontainers.WithCmd("postgres", "-c", "max_connections=400", "-c", "fsync=off"),
		tcpostgres.BasicWaitStrategies())
	if err != nil {
		return fmt.Errorf("dựng PostgreSQL: %w", err)
	}
	code, output, err := pgContainer.Exec(ctx, []string{"sh", "/etc/edr/postgres/provision.sh"}, tcexec.Multiplexed())
	if err != nil {
		return fmt.Errorf("chạy provision.sh: %w", err)
	}
	if code != 0 {
		out, _ := io.ReadAll(output)
		return fmt.Errorf("provision.sh trả mã %d: %s", code, out)
	}
	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return fmt.Errorf("địa chỉ PostgreSQL: %w", err)
	}
	address, err := url.Parse(dsn)
	if err != nil {
		return fmt.Errorf("đọc địa chỉ PostgreSQL: %w", err)
	}
	pgAddress = *address
	if serverDB, err = postgres.Open(ctx, dsn); err != nil {
		return err
	}
	owner, err := postgres.Open(ctx, dsnFor(templateDB, "integration_service_migration"))
	if err != nil {
		return err
	}
	if err := integrationservice.Migrate(ctx, owner); err != nil {
		return err
	}
	return owner.Close() // CREATE DATABASE … TEMPLATE từ chối khi còn ai nối vào bản mẫu.
}

// dsnFor trả chuỗi kết nối tới database bằng role của container thử.
func dsnFor(database, role string) string {
	address := pgAddress
	address.Path, address.User = "/"+database, url.UserPassword(role, password)
	return address.String()
}

// lab là môi trường riêng của một test: một database chép từ bản mẫu và một thư mục
// khoá mã hoá bí mật.
type lab struct {
	database string    // Tên database riêng.
	runtime  *sql.DB   // Role runtime, đúng như dịch vụ.
	admin    *sql.DB   // Superuser trên database này: gây lỗi và xem quyền.
	keyDir   string    // Thư mục tệp khoá, đã có khoá "v1" như sau job integration-key-init.
	logs     logBuffer // Mọi dòng log của dịch vụ, để test tìm bí mật trong đó.
}

// logBuffer gom log của dịch vụ; nhiều goroutine ghi cùng lúc nên cần khoá.
type logBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

// Write thêm một đoạn log.
func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

// String trả toàn bộ log đã gom.
func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

// allowLoopback là chính sách địa chỉ của test: bộ nhận thử đứng trên 127.0.0.1, dải
// mà dịch vụ thật luôn chặn.
type allowLoopback struct{}

// Check cho mọi địa chỉ.
func (allowLoopback) Check(netip.Addr) error { return nil }

// requireClientCert là chế độ máy chủ đòi và kiểm chứng chỉ phía EDR.
const requireClientCert = tls.RequireAndVerifyClientCert

// serverTLS dựng cấu hình TLS của bộ nhận từ một chứng chỉ.
func serverTLS(leaf tlstest.Leaf) *tls.Config {
	return &tls.Config{Certificates: []tls.Certificate{leaf.TLS}, MinVersion: tls.VersionTLS12}
}

// newLab tạo database cho test hiện tại. Kết nối tự đóng khi test xong.
func newLab(t *testing.T) *lab {
	t.Helper()
	l := &lab{database: "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")}
	// Chủ database phải là role migration như provision.sh đặt: chủ database mới dùng
	// được schema public.
	_, err := serverDB.ExecContext(t.Context(), "CREATE DATABASE "+l.database+" TEMPLATE "+templateDB+" OWNER integration_service_migration")
	require.NoError(t, err)
	l.runtime = l.open(t, "integration_service_runtime")
	l.admin = l.open(t, "postgres")
	l.keyDir = t.TempDir()
	require.NoError(t, secretbox.Init(l.keyDir, "v1"))
	return l
}

// open mở pool tới database của test bằng role đã cho và tự đóng khi test xong.
func (l *lab) open(t *testing.T, role string) *sql.DB {
	t.Helper()
	db, err := postgres.Open(t.Context(), dsnFor(l.database, role))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// logger ghi log của dịch vụ vào đầu ra của test: go test chỉ in khi test hỏng.
func logger(t *testing.T) *slog.Logger { return slog.New(slog.NewTextHandler(t.Output(), nil)) }

// internalIdentities cấp chứng chỉ mTLS nội bộ bằng đúng lệnh của lab và trả hàm
// nạp danh tính của một dịch vụ theo tên.
func internalIdentities(t *testing.T) (dir string, load func(name string) *mtls.Identity) {
	t.Helper()
	dir = t.TempDir()
	require.NoError(t, agentmanagement.ProvisionInternalCA(t.TempDir(), dir, time.Now()))
	return dir, func(name string) *mtls.Identity {
		t.Helper()
		id, err := mtls.Load(filepath.Join(dir, name, "ca.crt"), filepath.Join(dir, name, "tls.crt"), filepath.Join(dir, name, "tls.key"), name)
		require.NoError(t, err)
		return id
	}
}

// client như conn nhưng trả client của IntegrationService.
func (l *lab) client(t *testing.T, caller string, edits ...func(*integrationservice.ServerOptions)) integrationv1.IntegrationServiceClient {
	t.Helper()
	return integrationv1.NewIntegrationServiceClient(l.conn(t, caller, edits...))
}

// conn mở cổng gRPC của Integration Service trên kho của test và trả kết nối gọi
// vào đó bằng chứng chỉ của caller. Server dựng bằng đúng hàm của dịch vụ nên mọi
// lời gọi đi qua mTLS và bảng quyền RPC như chạy thật; bufconn chỉ thay đường mạng.
//
// edits sửa các tuỳ chọn mặc định của server trước khi dựng, như chính sách địa chỉ,
// DNS khác hay nối luồng gửi vào.
func (l *lab) conn(t *testing.T, caller string, edits ...func(*integrationservice.ServerOptions)) *grpc.ClientConn {
	t.Helper()
	dir, load := internalIdentities(t)
	listener := bufconn.Listen(1 << 20)
	// Log đi cả vào đầu ra của test lẫn vào l.logs.
	log := slog.New(slog.NewTextHandler(io.MultiWriter(t.Output(), &l.logs), nil))
	store := integrationservice.NewStore(l.runtime, audit.New(integrationservice.Name, log, prometheus.NewRegistry()))
	options := integrationservice.ServerOptions{
		Log:              log,             // Logger được thu lại.
		SecretKeyDir:     l.keyDir,        // Thư mục khoá riêng của test.
		SecretKeyVersion: "v1",            // Phiên bản khoá mặc định.
		Policy:           allowLoopback{}, // Cho nối tới bộ nhận trên loopback.
		SyslogHostname:   "edr-server",    // Giá trị mặc định khi chạy thật.
		Now:              time.Now,        // Đồng hồ thật: hạn chứng chỉ thử tính từ giờ thật.
		CloseTimeout:     2 * time.Second, // Ngắn hơn 10 giây để ca "SIEM không đóng" chạy nhanh.
	}
	for _, edit := range edits {
		edit(&options)
	}
	server := integrationservice.NewGRPCServer(store, load(mtls.IntegrationService), options)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	// Alert Management vừa nhận vừa gọi: chứng chỉ để gọi nằm ở thư mục con riêng.
	pair := filepath.Join(dir, caller)
	if caller == mtls.AlertManagement {
		pair = filepath.Join(pair, mtls.ClientPairDir)
	}
	identity, err := mtls.Load(filepath.Join(pair, "ca.crt"), filepath.Join(pair, "tls.crt"), filepath.Join(pair, "tls.key"), caller)
	require.NoError(t, err)
	conn, err := grpc.NewClient("passthrough:///integration-service",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.IntegrationService))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// actor là người gọi hợp lệ với vai trò cho trước, như API Gateway gắn sau khi Check.
func actor(role string) *am.AdminActor {
	return &am.AdminActor{UserId: uuid.NewString(), Role: role, Ip: "192.0.2.7", AllGroups: true}
}
