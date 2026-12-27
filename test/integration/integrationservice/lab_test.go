// Package integrationservice_test kiểm Integration Service trên PostgreSQL thật
// (LLD 06.22 mục 14, seam 2: biên gRPC). Cả gói dùng chung một container
// PostgreSQL; mỗi test có database riêng chép từ bản mẫu nên chạy song song được.
package integrationservice_test

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/test/bufconn"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const (
	password   = "test-only-password"      // Mật khẩu chung của mọi role trong container thử.
	templateDB = "edr_integration_service" // Database do provision.sh tạo và migration dựng bảng. Mỗi test chép ra một bản.
)

var (
	pgContainer *tcpostgres.PostgresContainer // Để chạy provision.sh.
	pgAddress   url.URL                       // Địa chỉ PostgreSQL với tài khoản superuser, database postgres.
	serverDB    *sql.DB                       // Superuser trên database postgres: tạo database của test.
)

func TestMain(m *testing.M) { os.Exit(run(m)) }

// run dựng PostgreSQL rồi chạy test. Tách khỏi TestMain để defer dọn container chạy
// trước os.Exit. Trả 1 khi không dựng được.
func run(m *testing.M) int {
	ctx := context.Background()
	err := startPostgres(ctx)
	defer func() { _ = testcontainers.TerminateContainer(pgContainer) }()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dựng môi trường test Integration Service (cần Docker):", err)
		return 1
	}
	return m.Run()
}

// startPostgres dựng PostgreSQL, cấp role bằng đúng provision.sh của Compose và
// chạy migration thật bằng role migration, để test quyền đúng như lab.
func startPostgres(ctx context.Context) error {
	const scripts = "../../../deploy/compose/postgres/"
	// provision.sh chạy với "set -u": thiếu mật khẩu của một dịch vụ là dừng, nên đặt đủ.
	env := map[string]string{"PGPASSWORD": password}
	for _, service := range []string{"AGENT_MANAGEMENT", "AGENT_GATEWAY", "IDENTITY_ACCESS", "DLQ", "EVENT_SEARCH", "ALERT_MANAGEMENT", "DETECTION_ENGINE", "INTEGRATION_SERVICE"} {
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
		// fsync=off: dữ liệu test không cần sống qua mất điện.
		testcontainers.WithCmd("postgres", "-c", "fsync=off"),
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

// lab là môi trường riêng của một test: một database chép từ bản mẫu.
type lab struct {
	database string  // Tên database riêng.
	runtime  *sql.DB // Role runtime, đúng như dịch vụ.
	admin    *sql.DB // Superuser trên database này: gây lỗi và xem quyền.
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

// client mở cổng gRPC của Integration Service trên kho của test và trả client gọi
// vào đó bằng chứng chỉ của caller. Server dựng bằng đúng hàm của dịch vụ nên mọi
// lời gọi đi qua mTLS và bảng quyền RPC như chạy thật; bufconn chỉ thay đường mạng.
func (l *lab) client(t *testing.T, caller string) integrationv1.IntegrationServiceClient {
	t.Helper()
	_, load := internalIdentities(t)
	listener := bufconn.Listen(1 << 20)
	server := integrationservice.NewGRPCServer(integrationservice.NewStore(l.runtime), load(mtls.IntegrationService), logger(t))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///integration-service",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(credentials.NewTLS(load(caller).ClientTLS(mtls.IntegrationService))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return integrationv1.NewIntegrationServiceClient(conn)
}

// actor là người gọi hợp lệ với vai trò cho trước, như API Gateway gắn sau khi Check.
func actor(role string) *am.AdminActor {
	return &am.AdminActor{UserId: uuid.NewString(), Role: role, Ip: "192.0.2.7", AllGroups: true}
}
