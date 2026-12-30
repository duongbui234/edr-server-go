// Package updateservice_test kiểm Update Service trên PostgreSQL thật (LLD 06.20 mục 15):
// cổng gRPC qua mTLS, quyền của role, và tuyến REST đi hết đường qua API Gateway. Cả gói
// dùng chung một container; mỗi test có database và thư mục kho riêng nên chạy song song
// được. Redpanda không có ở đây: dịch vụ phải phục vụ trang cả khi bus chưa tới được.
package updateservice_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net"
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
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/test/bufconn"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/updateservice"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

const (
	password   = "test-only-password" // Mật khẩu chung của mọi role trong container thử.
	templateDB = "edr_update_service" // Database do provision.sh tạo và migration dựng bảng. Mỗi test chép ra một bản.
	waitLimit  = 30 * time.Second     // Trần chờ dịch vụ mở cổng hoặc dừng. Chỉ chạm tới khi test sắp hỏng.
	minFree    = 1 << 20              // Mức phải còn trống mà server của test khai.
)

var (
	pgContainer *tcpostgres.PostgresContainer // Để chạy provision.sh.
	pgAddress   url.URL                       // Địa chỉ PostgreSQL; dsnFor đổi database và role.
	serverDB    *sql.DB                       // Superuser trên database postgres: tạo database của test.
)

func TestMain(m *testing.M) {
	if raw := os.Getenv(childEnv); raw != "" {
		os.Exit(runChild(raw)) // Tiến trình con của interrupt_test.go: chạy dịch vụ, không chạy test.
	}
	os.Exit(run(m))
}

// run dựng PostgreSQL rồi chạy test. Tách khỏi TestMain để defer dọn container chạy trước
// os.Exit. Trả 1 khi không dựng được.
func run(m *testing.M) int {
	err := startPostgres(context.Background())
	defer func() { _ = testcontainers.TerminateContainer(pgContainer) }()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dựng môi trường test Update Service (cần Docker):", err)
		return 1
	}
	return m.Run()
}

// startPostgres dựng PostgreSQL, cấp role bằng đúng provision.sh của Compose và chạy
// migration thật bằng role migration, để test quyền đúng như lab.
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
		// fsync=off: dữ liệu test không cần sống qua mất điện.
		testcontainers.WithCmd("postgres", "-c", "max_connections=200", "-c", "fsync=off"),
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
	if err := migrateTemplate(ctx, templateDB, "update_service_migration", updateservice.Migrate); err != nil {
		return err
	}
	if err := migrateTemplate(ctx, engineTemplateDB, "detection_engine_migration", detectionengine.Migrate); err != nil {
		return err
	}
	return migrateTemplate(ctx, catalogTemplateDB, "agent_management_migration", agentmanagement.Migrate)
}

// migrateTemplate chạy migration của một dịch vụ trên database mẫu của nó, bằng role migration.
func migrateTemplate(ctx context.Context, database, role string, migrate func(context.Context, *sql.DB) error) error {
	owner, err := postgres.Open(ctx, dsnFor(database, role))
	if err != nil {
		return err
	}
	if err := migrate(ctx, owner); err != nil {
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

// openDB mở pool tới database bằng role đã cho và tự đóng khi test xong.
func openDB(t *testing.T, database, role string) *sql.DB {
	t.Helper()
	db, err := postgres.Open(t.Context(), dsnFor(database, role))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// lab là môi trường riêng của một test: database chép từ bản mẫu, thư mục kho gói và thư
// mục khoá công khai.
type lab struct {
	database string       // Tên database riêng.
	runtime  *sql.DB      // Role runtime, đúng như dịch vụ.
	admin    *sql.DB      // Superuser trên database này: đặt dữ liệu và xem kết quả.
	files    *store.Store // Kho gói trên đĩa.
	storeDir string       // Thư mục thật của kho, để test xem và phá tệp.
	keysDir  string       // Thư mục khoá, đã có sẵn ba thư mục con rỗng.
}

// newLab tạo môi trường cho test hiện tại; mọi thứ tự dọn khi test xong.
func newLab(t *testing.T) *lab {
	t.Helper()
	l := &lab{database: "test_" + strings.ReplaceAll(uuid.NewString(), "-", ""), storeDir: t.TempDir(), keysDir: t.TempDir()}
	// Chủ database phải là role migration như provision.sh đặt: chủ database mới dùng được
	// schema public.
	_, err := serverDB.ExecContext(t.Context(), "CREATE DATABASE "+l.database+" TEMPLATE "+templateDB+" OWNER update_service_migration")
	require.NoError(t, err)
	l.runtime = openDB(t, l.database, "update_service_runtime")
	l.admin = openDB(t, l.database, "postgres")
	l.files, err = store.Open(l.storeDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.files.Close() })
	for _, kind := range packagecontract.Kinds() {
		require.NoError(t, os.Mkdir(filepath.Join(l.keysDir, string(kind)), 0o700))
	}
	return l
}

// writeKey đặt một khoá công khai P-256 mới vào file trong thư mục khoá và trả mã của nó.
func (l *lab) writeKey(t *testing.T, file string) string {
	t.Helper()
	id, err := packagecontract.KeyIDOf(&l.signingKey(t, file).PublicKey)
	require.NoError(t, err)
	return id.String()
}

// signingKey như writeKey nhưng trả khoá bí mật, để test đóng vai bên phát hành.
func (l *lab) signingKey(t *testing.T, file string) *ecdsa.PrivateKey {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	require.NoError(t, err)
	l.writeKeyFile(t, file, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	return private
}

// writeKeyFile ghi data vào file trong thư mục khoá, để dựng tệp hỏng hoặc bản chép.
func (l *lab) writeKeyFile(t *testing.T, file string, data []byte) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(l.keysDir, file), data, 0o600))
}

// logger ghi log của dịch vụ vào đầu ra của test: go test chỉ in khi test hỏng.
func logger(t *testing.T) *slog.Logger { return slog.New(slog.NewTextHandler(t.Output(), nil)) }

// identities cấp chứng chỉ mTLS nội bộ bằng đúng lệnh của lab, trả thư mục gốc của các volume
// danh tính.
func identities(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, agentmanagement.ProvisionInternalCA(t.TempDir(), dir, time.Now()))
	return dir
}

// loadIdentity nạp cặp chứng chỉ trong dir, là volume của dịch vụ name hoặc thư mục con
// client/ của nó.
func loadIdentity(t *testing.T, dir, name string) *mtls.Identity {
	t.Helper()
	id, err := mtls.Load(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"), name)
	require.NoError(t, err)
	return id
}

// serving là cách chạy dịch vụ trong một test. Giá trị zero là bình thường.
type serving struct {
	caller  string                         // Danh tính bên gọi; rỗng là API Gateway.
	minFree uint64                         // Mức phải còn trống; 0 là minFree của test.
	idle    bool                           // Không chạy goroutine của kho, để dựng lại lúc dịch vụ chết ngay trước việc đó.
	now     func() time.Time               // Đồng hồ của dịch vụ; nil là giờ thật.
	db      *sql.DB                        // Pool của dịch vụ; nil là pool role runtime của lab.
	catalog am.PackageCatalogServiceClient // Agent Management; nil thì không có, và vòng báo cho nó không chạy.
	rules   dev1.RulePackageServiceClient  // Detection engine; nil thì không có, và vòng báo cho nó không chạy.
	byHand  bool                           // Có bên nhận nhưng không vòng báo nào tự chạy: test gọi round hay report cho từng lượt.
}

// assembly là những thứ cần để dựng dịch vụ. Tiến trình con cũng dựng từ đây nên không có
// *testing.T.
type assembly struct {
	db       *sql.DB                        // Role runtime.
	files    *store.Store                   // Kho gói.
	keysDir  string                         // Thư mục khoá, đọc một lần như lúc khởi động.
	identity *mtls.Identity                 // Chứng chỉ server của dịch vụ.
	minFree  uint64                         // Mức phải còn trống.
	now      func() time.Time               // Đồng hồ.
	log      *slog.Logger                   // Lý do từ chối nằm ở đây.
	metrics  *prometheus.Registry           // Registry riêng của lần chạy này.
	catalog  am.PackageCatalogServiceClient // Agent Management; nil khi bài đó không cần, lúc đó đừng chạy vòng báo cho nó.
	rules    dev1.RulePackageServiceClient  // Detection engine; nil khi bài đó không cần, lúc đó đừng chạy vòng báo cho nó.
}

// built là dịch vụ đã dựng mà chưa chạy goroutine nào.
type built struct {
	importer *updateservice.Importer    // Goroutine của kho nằm ở Run của nó.
	catalog  *updateservice.CatalogSync // Vòng báo cho Agent Management.
	rules    *updateservice.RuleSync    // Vòng báo cho Detection engine.
	server   *grpc.Server               // Cổng gRPC, chưa lắng nghe.
}

// build dựng phần nhập gói, vòng báo và cổng gRPC bằng đúng các hàm của dịch vụ.
func (a assembly) build() (built, error) {
	keys, err := packagecontract.LoadTrustedKeys(a.keysDir)
	if err != nil {
		return built{}, err
	}
	packages := updateservice.NewPackages(a.db)
	catalog := updateservice.NewCatalogSync(packages, a.catalog, updateservice.CatalogSyncOptions{
		Log: a.log, Metrics: a.metrics, Now: a.now, // Như Importer bên dưới.
	})
	rules := updateservice.NewRuleSync(packages, a.rules, updateservice.RuleSyncOptions{
		Log: a.log, Metrics: a.metrics, Now: a.now, // Như Importer bên dưới.
	})
	importer, err := updateservice.NewImporter(packages, a.files, updateservice.ImporterOptions{
		Log:          a.log,                                           // Như bản chạy thật.
		Metrics:      a.metrics,                                       // Test đọc số đo từ đây.
		Recorder:     audit.New(updateservice.Name, a.log, a.metrics), // Kiểm toán vào database của test.
		TrustedKeys:  keys,                                            // Khoá đang có trong thư mục lúc này.
		MinFreeBytes: a.minFree,                                       // Kiểm trước mỗi phần.
		Now:          a.now,                                           // Đồng hồ của test.
		Changed:      func() { catalog.Wake(); rules.Wake() },         // Như Run của dịch vụ.
	})
	if err != nil {
		return built{}, err
	}
	return built{importer: importer, catalog: catalog, rules: rules, server: updateservice.NewGRPCServer(packages, a.files, importer, a.identity, updateservice.ServerOptions{
		Log:          a.log,     // Chi tiết lỗi của kho nằm ở đây.
		TrustedKeys:  keys,      // Như lúc khởi động.
		MinFreeBytes: a.minFree, // Hiện cạnh chỗ trống.
		Catalog:      catalog,   // Trang hỏi đã quá lâu chưa báo được chưa.
		Rules:        rules,     // Như trên.
	})}, nil
}

// running là một lần chạy dịch vụ trong tiến trình của test.
type running struct {
	client   updatev1.PackageAdminServiceClient // Gọi vào cổng gRPC.
	importer *updateservice.Importer            // Để nhờ soát kho ngay thay vì chờ một phút.
	metrics  *prometheus.Registry               // Số đo của lần chạy này.
	catalog  *updateservice.CatalogSync         // Vòng báo cho Agent Management.
	reports  bool                               // Có Agent Management, nên round báo được.
	rules    *updateservice.RuleSync            // Vòng báo cho Detection engine.
	stop     func()                             // Dừng êm và chờ dừng xong; gọi nhiều lần được. Tự gọi khi test xong.
}

// client mở cổng gRPC của Update Service trên môi trường của test và trả client gọi vào đó
// bằng chứng chỉ của caller. Không có goroutine của kho; test nhập gói dùng serve.
func (l *lab) client(t *testing.T, caller string) updatev1.PackageAdminServiceClient {
	t.Helper()
	return l.serve(t, serving{caller: caller, idle: true})
}

// serve như start, cho test chỉ cần client.
func (l *lab) serve(t *testing.T, how serving) updatev1.PackageAdminServiceClient {
	t.Helper()
	return l.start(t, how).client
}

// start chạy Update Service trên môi trường của test. Mọi lời gọi đi qua mTLS và bảng quyền RPC
// như chạy thật; bufconn chỉ thay đường mạng.
func (l *lab) start(t *testing.T, how serving) *running {
	t.Helper()
	if how.caller == "" {
		how.caller = mtls.APIGateway
	}
	if how.minFree == 0 {
		how.minFree = minFree
	}
	if how.now == nil {
		how.now = time.Now
	}
	if how.db == nil {
		how.db = l.runtime
	}
	dir, metrics := identities(t), prometheus.NewRegistry()
	service, err := assembly{db: how.db, files: l.files, keysDir: l.keysDir, minFree: how.minFree, now: how.now, log: logger(t), metrics: metrics,
		catalog: how.catalog, rules: how.rules, identity: loadIdentity(t, filepath.Join(dir, mtls.UpdateService), mtls.UpdateService)}.build()
	require.NoError(t, err)
	listener := bufconn.Listen(1 << 20)
	go func() { _ = service.server.Serve(listener) }()
	ctx, cancel := context.WithCancel(context.Background()) // Không dùng t.Context(): nó bị huỷ trước Cleanup.
	var worker sync.WaitGroup
	if !how.idle {
		worker.Go(func() { service.importer.Run(ctx) })
		<-service.importer.Ready() // Dịch vụ thật cũng chờ rồi mới mở cổng.
		if how.catalog != nil && !how.byHand {
			worker.Go(func() { service.catalog.Run(ctx, service.importer) })
		}
		if how.rules != nil && !how.byHand {
			worker.Go(func() { service.rules.Run(ctx, service.importer) })
		}
	}
	stop := func() { service.server.Stop(); cancel(); worker.Wait() } // Chờ xong rồi mới đóng kho và database.
	t.Cleanup(stop)

	client := dial(t, dir, how.caller, "update-service",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	return &running{client: client, importer: service.importer, catalog: service.catalog, reports: how.catalog != nil, rules: service.rules, metrics: metrics, stop: stop}
}

// dial trả client gọi vào cổng gRPC của Update Service ở address, bằng chứng chỉ của dịch vụ
// caller. dir là thư mục gốc của các volume danh tính; options thêm cách nối riêng của test.
func dial(t *testing.T, dir, caller, address string, options ...grpc.DialOption) updatev1.PackageAdminServiceClient {
	t.Helper()
	pair := filepath.Join(dir, caller)
	// Dịch vụ vừa nhận vừa gọi giữ chứng chỉ để gọi ở thư mục con riêng.
	if _, err := os.Stat(filepath.Join(pair, mtls.ClientPairDir)); err == nil {
		pair = filepath.Join(pair, mtls.ClientPairDir)
	}
	secure := grpc.WithTransportCredentials(credentials.NewTLS(loadIdentity(t, pair, caller).ClientTLS(mtls.UpdateService)))
	conn, err := grpc.NewClient("passthrough:///"+address, append(options, secure)...)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return updatev1.NewPackageAdminServiceClient(conn)
}

// sweep nhờ dịch vụ soát kho ngay và chờ xong.
func (r *running) sweep(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()
	require.NoError(t, r.importer.Sweep(ctx))
}

// round chạy trọn một lượt báo cho Agent Management, trong đó có một lượt soát kho. Dịch vụ chạy không
// có Agent Management thì chỉ soát kho. Không dùng khi vòng báo đang tự chạy.
func (r *running) round(t *testing.T) {
	t.Helper()
	if !r.reports {
		r.sweep(t)
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()
	require.NoError(t, r.catalog.Report(ctx, r.importer))
}

// gauge đọc một số đo chỉ có một giá trị.
func (r *running) gauge(t *testing.T, name string) float64 {
	t.Helper()
	families, err := r.metrics.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() == name {
			return family.GetMetric()[0].GetGauge().GetValue()
		}
	}
	require.Fail(t, "không có số đo "+name)
	return 0
}

// syncAge đọc số giây từ lần báo được gần nhất cho một bên nhận: "agent_management" hoặc "detection_engine". Hai vòng
// báo dùng chung một tên số đo, khác nhãn receiver.
func (r *running) syncAge(t *testing.T, receiver string) float64 {
	t.Helper()
	families, err := r.metrics.Gather()
	require.NoError(t, err)
	for _, family := range families {
		for _, metric := range family.GetMetric() {
			if family.GetName() == "edr_update_sync_age_seconds" && metric.GetLabel()[0].GetValue() == receiver {
				return metric.GetGauge().GetValue()
			}
		}
	}
	require.Fail(t, "không có số đo cho bên nhận "+receiver)
	return 0
}

// actor là người gọi hợp lệ với vai trò cho trước, như API Gateway gắn sau khi Check.
func actor(role string) *am.AdminActor {
	return &am.AdminActor{UserId: uuid.NewString(), Role: role, Ip: "192.0.2.7", AllGroups: true, Username: "quan-tri"}
}
