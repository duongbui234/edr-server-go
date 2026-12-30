package integration

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"google.golang.org/grpc"

	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
	"github.com/duongbui234/edr-server-go/internal/dlq"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/identityaccess"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// sharedDB là database của Agent Management, dùng chung cho mọi test trong
// gói. Mỗi test tự tạo CA, token và agent riêng, nên dữ liệu không đụng nhau
// và test chạy song song được.
var sharedDB *sql.DB

// managementOwnerDB quan sát kết quả commit và gây lỗi có chủ đích bằng role
// migration. Các RPC trong test vẫn dùng sharedDB với role runtime.
var managementOwnerDB *sql.DB

// managementRuntimeDSN giúp lệnh CLI mở đúng database và role runtime của lab.
var managementRuntimeDSN string

// managementRuntimeURL mở pool runtime mới khi bài thử chạy lại toàn bộ service.
var managementRuntimeURL string

// managementRestoreURL và managementRestoreDB dùng role agent_management_restore
// của lệnh phục hồi sau khôi phục PostgreSQL (06.1 Q50; ticket 13).
var (
	managementRestoreURL string
	managementRestoreDB  *sql.DB
)

// gatewayOwnerDB là database của Agent Gateway bằng role migration. Từ Phase
// 2 Gateway runtime không mở database (ADR 0010); bảng mốc Phase 1 chỉ còn
// cho bài thử nâng cấp (Q14) ghi dữ liệu cũ rồi chạy lệnh export.
var gatewayOwnerDB *sql.DB

// dlqRuntimeURL là chuỗi kết nối role runtime của database kiểm toán công cụ
// DLQ (ticket 07), truyền cho dlq.Options như EDR_DLQ_DATABASE_URL.
var dlqRuntimeURL string

// dlqOwnerDB là pool role migration của database đó: role runtime chỉ được
// thêm kiểm toán, nên test đọc bằng chứng bằng role sở hữu bảng.
var dlqOwnerDB *sql.DB

// identityDB là database riêng của Identity & Access, dùng role runtime khi
// test HTTPS cấp phiên thật rồi gọi nghiệp vụ của Agent Management.
var identityDB *sql.DB

// Hai quyền riêng trên database Event Search để test audit qua runtime và
// gây lỗi INSERT có kiểm soát bằng role sở hữu schema.
var eventSearchRuntimeDB, eventSearchOwnerDB *sql.DB

// TestMain dựng một PostgreSQL 16 thật bằng testcontainers-go (cùng phiên bản
// với lab Compose), chạy migration của Agent Management và Agent Gateway,
// mỗi service một database, chạy test rồi dọn.
// Docker là điều kiện chạy; không có Docker thì gói test báo lỗi rõ ràng.
func TestMain(m *testing.M) {
	// Tiến trình con của TestAgentSimSurvivesKill: chạy agent giả lập thay
	// vì chạy test, và không dựng PostgreSQL.
	if os.Getenv(agentSimLoopEnv) != "" {
		os.Exit(runAgentSimLoop())
	}
	// Trước mọi goroutine của test: các test DNS đổi resolver của tiến trình.
	installTestDNS()
	os.Exit(runWithPostgres(m))
}

// runWithPostgres tách khỏi TestMain để defer chạy trước os.Exit.
// Trả mã thoát của m.Run, hoặc 1 khi không dựng được PostgreSQL.
func runWithPostgres(m *testing.M) int {
	ctx := context.Background()
	const password = "test-only-password"
	// Dùng cùng bước cấp quyền của Compose. Mỗi cặp role có chung mật khẩu
	// thử nghiệm, nhưng quyền thực vẫn được PostgreSQL kiểm tra theo tên role.
	pg, err := tcpostgres.Run(ctx, "postgres:16.16-alpine",
		tcpostgres.WithDatabase("postgres"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword(password),
		testcontainers.WithEnv(map[string]string{
			"PGPASSWORD": password,
			"EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD": password,
			"EDR_AGENT_MANAGEMENT_DB_RUNTIME_PASSWORD":   password,
			"EDR_AGENT_MANAGEMENT_DB_RESTORE_PASSWORD":   password,
			"EDR_AGENT_GATEWAY_DB_MIGRATION_PASSWORD":    password,
			"EDR_AGENT_GATEWAY_DB_RUNTIME_PASSWORD":      password,
			"EDR_IDENTITY_ACCESS_DB_MIGRATION_PASSWORD":  password,
			"EDR_IDENTITY_ACCESS_DB_RUNTIME_PASSWORD":    password,
			"EDR_DLQ_DB_MIGRATION_PASSWORD":              password,
			"EDR_DLQ_DB_RUNTIME_PASSWORD":                password,
			"EDR_EVENT_SEARCH_DB_MIGRATION_PASSWORD":     password,
			"EDR_EVENT_SEARCH_DB_RUNTIME_PASSWORD":       password,
			"EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD": password,
			"EDR_ALERT_MANAGEMENT_DB_RUNTIME_PASSWORD":   password,
			"EDR_DETECTION_ENGINE_DB_MIGRATION_PASSWORD": password,
			"EDR_DETECTION_ENGINE_DB_RUNTIME_PASSWORD":   password,
			// provision.sh chạy với "set -u" nên đòi mật khẩu của mọi service, kể cả service bài test không dùng.
			"EDR_INTEGRATION_SERVICE_DB_MIGRATION_PASSWORD": password,
			"EDR_INTEGRATION_SERVICE_DB_RUNTIME_PASSWORD":   password,
			"EDR_UPDATE_SERVICE_DB_MIGRATION_PASSWORD":      password,
			"EDR_UPDATE_SERVICE_DB_RUNTIME_PASSWORD":        password,
		}),
		testcontainers.WithFiles(
			testcontainers.ContainerFile{HostFilePath: "../../deploy/compose/postgres/provision.sh", ContainerFilePath: "/etc/edr/postgres/provision.sh", FileMode: 0o644},
			testcontainers.ContainerFile{HostFilePath: "../../deploy/compose/postgres/service.sql", ContainerFilePath: "/etc/edr/postgres/service.sql", FileMode: 0o644},
			testcontainers.ContainerFile{HostFilePath: "../../deploy/compose/postgres/restore-role.sql", ContainerFilePath: "/etc/edr/postgres/restore-role.sql", FileMode: 0o644},
		),
		// Chờ tới khi PostgreSQL thật sự nhận kết nối (image khởi động lại
		// một lần sau khi init, nên chỉ chờ cổng mở là chưa đủ).
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dựng PostgreSQL cho test integration (cần Docker):", err)
		return 1
	}
	defer func() { _ = testcontainers.TerminateContainer(pg) }()
	code, output, err := pg.Exec(ctx, []string{"sh", "/etc/edr/postgres/provision.sh"})
	if err != nil {
		fmt.Fprintln(os.Stderr, "chạy bước cấp quyền PostgreSQL:", err)
		return 1
	}
	if code != 0 {
		log, _ := io.ReadAll(output)
		fmt.Fprintf(os.Stderr, "cấp quyền PostgreSQL (mã %d): %s\n", code, log)
		return 1
	}

	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintln(os.Stderr, "lấy chuỗi kết nối PostgreSQL:", err)
		return 1
	}
	baseDSN, err := url.Parse(dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "đọc chuỗi kết nối PostgreSQL:", err)
		return 1
	}
	sharedDB, err = migrateAndOpenRuntime(ctx, *baseDSN, "agent_management", password, agentmanagement.Migrate)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = sharedDB.Close() }()
	managementDSN := *baseDSN
	managementDSN.Path = "/edr_agent_management"
	managementDSN.User = url.UserPassword("agent_management_runtime", password)
	managementRuntimeURL = managementDSN.String()
	managementDSN.User = url.UserPassword("agent_management_migration", password)
	managementOwnerDB, err = postgres.Open(ctx, managementDSN.String())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = managementOwnerDB.Close() }()
	managementDSN.User = url.UserPassword("agent_management_runtime", password)
	managementRuntimeDSN = managementDSN.String()
	// Role phục hồi (ticket 13): lệnh lập và thu hẹp phạm vi chặn chạy bằng
	// role này, không bằng runtime hay migration.
	managementDSN.User = url.UserPassword("agent_management_restore", password)
	managementRestoreURL = managementDSN.String()
	managementRestoreDB, err = postgres.Open(ctx, managementRestoreURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = managementRestoreDB.Close() }()
	gatewayRuntimeDB, err := migrateAndOpenRuntime(ctx, *baseDSN, "agent_gateway", password, agentgateway.Migrate)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	_ = gatewayRuntimeDB.Close() // Chỉ cần migration đã chạy; runtime không dùng database.
	gatewayDSN := *baseDSN
	gatewayDSN.Path = "/edr_agent_gateway"
	gatewayDSN.User = url.UserPassword("agent_gateway_migration", password)
	gatewayOwnerDB, err = postgres.Open(ctx, gatewayDSN.String())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = gatewayOwnerDB.Close() }()
	identityDB, err = migrateAndOpenRuntime(ctx, *baseDSN, "identity_access", password, func(ctx context.Context, db *sql.DB) error {
		return identityaccess.Migrate(ctx, db, []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")})
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = identityDB.Close() }()
	// Database kiểm toán của công cụ DLQ (ticket 07): test chạy công cụ bằng
	// role runtime (chỉ INSERT kiểm toán) và đọc bằng chứng bằng role migration.
	dlqRuntimeDB, err := migrateAndOpenRuntime(ctx, *baseDSN, "dlq", password, dlq.Migrate)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	_ = dlqRuntimeDB.Close() // Công cụ tự mở kết nối theo dlqRuntimeURL.
	dlqDSN := *baseDSN
	dlqDSN.Path = "/edr_dlq"
	dlqDSN.User = url.UserPassword("dlq_runtime", password)
	dlqRuntimeURL = dlqDSN.String()
	dlqDSN.User = url.UserPassword("dlq_migration", password)
	dlqOwnerDB, err = postgres.Open(ctx, dlqDSN.String())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = dlqOwnerDB.Close() }()
	eventSearchRuntimeDB, err = migrateAndOpenRuntime(ctx, *baseDSN, "event_search", password, eventsearch.Migrate)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = eventSearchRuntimeDB.Close() }()
	eventSearchDSN := *baseDSN
	eventSearchDSN.Path = "/edr_event_search"
	eventSearchDSN.User = url.UserPassword("event_search_migration", password)
	eventSearchOwnerDB, err = postgres.Open(ctx, eventSearchDSN.String())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = eventSearchOwnerDB.Close() }()
	// Redpanda dùng chung: Gateway của mọi lab ghi lô lên đây trước khi trả
	// Ack, như lab Compose (ticket 02 của Phase 2).
	bus, stopBroker, err := startEventBroker(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dựng Redpanda cho test integration (cần Docker):", err)
		return 1
	}
	defer stopBroker()
	sharedEventBus = bus
	eventBrokers = []string{bus.addr}
	// Event normalize chỉ được dựng khi test đầu tiên cần nó (ticket 05);
	// dừng trước broker (defer chạy ngược thứ tự) để gỡ được mạng chung.
	defer stopEventNormalize()
	// Kho và Event sink dùng chung (ticket 08) cũng dựng khi cần và dừng
	// trước broker, cùng lý do.
	defer stopEventSink()
	return m.Run()
}

// migrateAndOpenRuntime dùng DSN của container test (dsn), tên miền database
// (domain), mật khẩu thử nghiệm (password) và hàm migrate của service. Hàm
// trả pool runtime cho bài test, hoặc lỗi kết nối hay chạy migration. ctx
// truyền thời hạn cho kết nối và migration.
func migrateAndOpenRuntime(ctx context.Context, dsn url.URL, domain, password string, migrate func(context.Context, *sql.DB) error) (*sql.DB, error) {
	dsn.Path = "/edr_" + domain
	dsn.User = url.UserPassword(domain+"_migration", password)
	migrationDB, err := postgres.Open(ctx, dsn.String())
	if err != nil {
		return nil, err
	}
	defer func() { _ = migrationDB.Close() }()
	if err := migrate(ctx, migrationDB); err != nil {
		return nil, err
	}
	dsn.User = url.UserPassword(domain+"_runtime", password)
	return postgres.Open(ctx, dsn.String())
}

// lab là một bộ Agent Management và Agent Gateway chạy trong tiến trình test,
// với CA lab riêng.
type lab struct {
	// gatewayAddr: địa chỉ cổng agent của Gateway, dạng "127.0.0.1:port".
	gatewayAddr string
	// gatewayOptions giữ cấu hình TLS và kết nối nội bộ để dựng thêm một Gateway.
	gatewayOptions agentgateway.Options
	// caPool: tập chứng chỉ CA lab, để kiểm chứng chỉ trả về và để agent
	// giả lập tin Gateway.
	caPool *x509.CertPool
	// caFile: tệp PEM của CA lab, cho agent giả lập chạy ở tiến trình khác
	// (EDR_AGENT_SIM_CA_FILE).
	caFile string
	// stopAgentManagement dừng gRPC của Agent Management, để thử Gateway
	// khi Agent Management không trả lời.
	stopAgentManagement func()
	// restartAgentManagement dựng lại Agent Management trên cùng địa chỉ sau
	// stopAgentManagement, như container được khởi động lại.
	restartAgentManagement func(t *testing.T)
	// stopGateway bắt đầu dừng cổng agent (http.Server.Shutdown), để thử
	// phiên đang mở nhận SERVER_SHUTDOWN. Trả khi cổng đã dừng hẳn.
	stopGateway func()
	// crashGateway cắt cổng agent và tắt publisher để mô phỏng mất tiến trình.
	crashGateway func()
	// stopStatusPublisher dừng nhịp bản gộp và đóng producer agent.status của
	// Gateway, còn phiên đang mở vẫn mở. Trả khi các bản tin đã xếp hàng được
	// gửi xong, nên tin test phát sau đó đứng sau mọi tin của Gateway. Test tự
	// phát agent.status phải gọi nó trước, nếu không bản gộp kế tiếp của Gateway
	// ghi đè giá trị test vừa đặt. Không làm gì khi lab không bật statusBrokers.
	stopStatusPublisher func()
	// revocations: danh sách thu hồi của Gateway, để test đọc Ready (/readyz).
	revocations *agentgateway.RevocationList
	// agentManagement: kết nối gRPC nội bộ tới Agent Management, như Gateway
	// dùng, để test gọi thẳng hợp đồng nội bộ (ListRevokedCertificates).
	agentManagement *grpc.ClientConn
	// internalIdentities: nơi bước cấp ghi chứng chỉ mTLS trong lab tạm của test.
	internalIdentities string
	// managementConfig dùng lại DB, CA và khoá mã gỡ khi khởi động Run.
	managementConfig agentmanagement.Config
	// revocationPoll: chu kỳ Gateway hỏi danh sách thu hồi, cũng là độ trễ
	// tối đa từ lúc thu hồi tới lúc Gateway từ chối chứng chỉ.
	revocationPoll time.Duration
	// packages: kho gói mà Gateway đọc, để test thêm, sửa gói và so bản tải về.
	packages labPackages
	// rawWriter: bộ ghi bus thật, chưa bọc. Test dựng thêm Gateway "khởi
	// động lại" bằng nó khi Gateway đầu dùng bộ ghi điều khiển được.
	rawWriter agentgateway.RawBatchWriter
}

// labPackage là tệp chính của gói Agent mà startLabWith đặt vào kho gói của Gateway.
var labPackage = packagecontract.Ref{Kind: packagecontract.KindAgent, Version: packagecontract.Version{1, 0, 0}, File: "edr-agent-lab.bin"}

// labManifest là manifest của gói chứa labPackage; danh sách tệp do packagetest điền.
//
// Giờ phát hành nằm hẳn trong quá khứ: Last-Modified của gói khác lúc test chạy, nên
// If-Range chỉ khớp khi Agent gửi đúng giờ phát hành đã ký.
func labManifest() packagecontract.Manifest {
	return packagecontract.Manifest{
		Kind: labPackage.Kind, Version: labPackage.Version, MinServerVersion: packagecontract.Version{0, 6, 0},
		ReleasedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

// labPackages là kho gói của một lab: thư mục mà Gateway đọc, và bên phát hành đã ký gói
// trong đó. Test tự đặt gói vào kho thay cho Update Service.
type labPackages struct {
	store     string                 // Gốc của kho, như volume package-store.
	publisher *packagetest.Publisher // Giữ khoá ký; Keys của nó là khoá mà Agent tin.
	bytes     []byte                 // Nội dung của labPackage, để so với bản tải về.
}

// writeLabPackages dựng kho gói cho Gateway của test:
//
//	<base>/secret.txt                               tệp NGOÀI kho, không được tải
//	<base>/packages/agent/1.0.0/package.manifest    phần đầu có chữ ký số
//	<base>/packages/agent/1.0.0/edr-agent-lab.bin   64 KiB ngẫu nhiên
//	<base>/packages/agent/1.0.0/notes.txt           tệp nhỏ thứ hai
//
// Trả thư mục kho đã mở bằng os.Root (đóng khi test xong) và thông tin của kho.
func writeLabPackages(t *testing.T) (*os.Root, labPackages) {
	t.Helper()
	base := t.TempDir()
	// 64 KiB: đủ lớn để có đoạn giữa (Range 100-199) và phần tải tiếp.
	packages := labPackages{store: filepath.Join(base, "packages"), publisher: packagetest.NewPublisher(t), bytes: make([]byte, 64<<10)}
	if _, err := rand.Read(packages.bytes); err != nil {
		t.Fatal(err)
	}
	packages.publisher.Publish(t, packages.store, labManifest(), packages.files()...)
	if err := os.WriteFile(filepath.Join(base, "secret.txt"), []byte("bí mật ngoài thư mục gói"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(packages.store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root, packages
}

// files trả hai tệp của gói lab, đúng thứ tự trong manifest.
func (p labPackages) files() []packagetest.Content {
	return []packagetest.Content{{Name: labPackage.File, Data: p.bytes}, {Name: "notes.txt", Data: []byte("ghi chú phát hành")}}
}

// request trả yêu cầu tải gói lab về một thư mục mới, với khoá mà Agent của lab tin.
func (p labPackages) request(t *testing.T) agentsim.PackageRequest {
	t.Helper()
	return agentsim.PackageRequest{Kind: labPackage.Kind, Version: labPackage.Version, Keys: p.publisher.Keys(t), Dir: t.TempDir()}
}

// labOptions là tuỳ chọn của startLabWith; giá trị 0 lấy mặc định của lab.
type labOptions struct {
	ticket19CertTTL time.Duration
	// presenceNow cho API Máy dùng cùng giờ với consumer trong ca mất liên lạc.
	presenceNow func() time.Time
	lostAfter   time.Duration // Ngưỡng riêng để kiểm cấu hình thời gian offline.
	// policyMetrics nhận số đo của đường policy; nil thì Agent Management của lab không đo.
	policyMetrics *agentmanagement.PolicyMetrics
	// log ghi log của hai service khi bài kiểm thử cần kiểm nội dung. Mặc
	// định bỏ log để nhiều lab chạy song song không trộn thông báo.
	log *slog.Logger
	// heartbeat: chu kỳ heartbeat của Gateway; mặc định 60 giây như cấu hình
	// mặc định. Test heartbeat đặt ngắn để không phải chờ lâu.
	heartbeat time.Duration
	// statusBrokers bật producer trạng thái thật cho các ca kiểm agent.status.
	statusBrokers []string
	// revocationPageSize: số dòng mỗi trang Gateway xin khi nạp danh sách
	// thu hồi; 0 = mặc định của server. Test đặt 1 để Gateway phải đi nhiều trang.
	revocationPageSize int32
	// revocationMaxStaleness: tuổi tối đa của danh sách thu hồi; mặc định 1
	// phút như cấu hình. Test danh sách quá hạn đặt ngắn.
	revocationMaxStaleness time.Duration
	// rawWriter bọc bộ ghi bus thật của Gateway (adapter thay được, seam
	// duy nhất spec Phase 2 thêm) để test dừng đúng trước hoặc sau khi broker
	// xác nhận, hoặc giả broker lỗi. nil: Gateway dùng thẳng bộ ghi thật.
	rawWriter func(agentgateway.RawBatchWriter) agentgateway.RawBatchWriter
	// maxConcurrentBatches: trần số lô Gateway xử lý cùng lúc; 0 = mặc định
	// 64 của Gateway. Test quá tải đặt nhỏ để không phải dựng 65 Agent.
	maxConcurrentBatches int
	// busWriteTimeout: hạn Gateway chờ broker xác nhận một lô; 0 = 5 giây như
	// mặc định của cấu hình. Test giữ lần ghi bus lâu phải đặt dài hơn thời
	// gian giữ, nếu không Gateway hết hạn trước và lô đang giữ nhận
	// RETRY_LATER thay vì Ack.
	busWriteTimeout time.Duration
	// rawBrokers: broker Gateway ghi lô; rỗng thì dùng Redpanda dùng chung.
	// Test khôi phục (ticket 13) đặt broker riêng để lệnh phục hồi chỉ thấy
	// dữ liệu của test đó.
	rawBrokers []string
}

// startLab dựng lab với tuỳ chọn mặc định (xem startLabWith).
func startLab(t *testing.T) *lab {
	t.Helper()
	return startLabWith(t, labOptions{})
}

// startLabWith dựng CA lab, Agent Management (gRPC nội bộ) và Agent Gateway
// (cổng agent TLS) trên các cổng ngẫu nhiên của 127.0.0.1; t.Cleanup dừng
// tất cả.
//
// Tham số:
//   - t:    test đang chạy.
//   - opts: tuỳ chọn; xem labOptions.
func startLabWith(t *testing.T, opts labOptions) *lab {
	t.Helper()
	if opts.ticket19CertTTL == 0 {
		opts.ticket19CertTTL = 10 * 365 * 24 * time.Hour
	}
	if opts.heartbeat == 0 {
		opts.heartbeat = agentpresencecontract.Interval
	}
	if opts.revocationMaxStaleness == 0 {
		opts.revocationMaxStaleness = time.Minute
	}
	log := opts.log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	// CA lab riêng của test, và chứng chỉ server của Gateway cho tên 127.0.0.1.
	caDir := t.TempDir()
	ca, err := agentmanagement.InitCA(caDir, time.Now())
	if err != nil {
		t.Fatalf("khởi tạo CA: %v", err)
	}
	certPEM, keyPEM, err := ca.IssueServerCert([]string{"localhost"}, []net.IP{net.ParseIP("127.0.0.1")}, 24*time.Hour)
	if err != nil {
		t.Fatalf("cấp chứng chỉ Gateway: %v", err)
	}
	serverCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(ca.CertPEM())

	// Bộ cấp danh tính của Compose, dùng hai CA riêng như lab thật.
	internalIdentities := t.TempDir()
	if err := agentmanagement.ProvisionInternalCA(t.TempDir(), internalIdentities, time.Now()); err != nil {
		t.Fatal(err)
	}
	amIdentity := loadInternalIdentity(t, internalIdentities, mtls.AgentManagement)
	gwIdentity := loadInternalIdentity(t, internalIdentities, mtls.AgentGateway)
	keyDir := t.TempDir()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	const keyVersion = "test"
	if err := os.WriteFile(filepath.Join(keyDir, keyVersion), key, 0o600); err != nil {
		t.Fatal(err)
	}
	secrets, err := agentmanagement.LoadUninstallSecrets(keyDir, keyVersion)
	if err != nil {
		t.Fatal(err)
	}
	// Agent Management: gRPC qua mTLS trên cổng ngẫu nhiên.
	amListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// serveAgentManagement chạy một server Agent Management trên listener l;
	// restartAgentManagement gọi lại nó trên cùng địa chỉ.
	serveAgentManagement := func(l net.Listener) *grpc.Server {
		srv := agentmanagement.NewGRPCServer(sharedDB, ca, amIdentity, agentmanagement.ServerOptions{
			AgentCertTTL:     opts.ticket19CertTTL, // Hạn bài thử chứng chỉ.
			Log:              log,                  // Log của từng lab riêng.
			UninstallSecrets: secrets,              // Cùng khoá qua restart như volume lab.
			PresenceNow:      opts.presenceNow,     // Đồng hồ điều khiển được cho ca kiểm mất liên lạc.
			LostAfter:        opts.lostAfter,       // Dùng mặc định khi bài thử không truyền ngưỡng.
			PolicyMetrics:    opts.policyMetrics,   // Chỉ các ca đọc số đo policy mới truyền.
		})
		go func() { _ = srv.Serve(l) }()
		return srv
	}
	// amMu giữ am: test có thể dừng và dựng lại Agent Management.
	var amMu sync.Mutex
	am := serveAgentManagement(amListener)
	stopAgentManagement := func() { amMu.Lock(); defer amMu.Unlock(); am.Stop() }
	t.Cleanup(stopAgentManagement)
	restartAgentManagement := func(t *testing.T) {
		t.Helper()
		l, err := net.Listen("tcp", amListener.Addr().String())
		if err != nil {
			t.Fatalf("mở lại cổng Agent Management: %v", err)
		}
		amMu.Lock()
		defer amMu.Unlock()
		am = serveAgentManagement(l)
	}

	// Gateway gọi Agent Management qua mTLS và dùng cách nối lại của Run.
	amConn, err := agentgateway.DialAgentManagement(amListener.Addr().String(), gwIdentity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = amConn.Close() })

	// Danh sách thu hồi: hỏi mỗi 200 ms để test thu hồi không phải chờ 10
	// giây như cấu hình mặc định. Chờ nạp lần đầu xong rồi mới trả lab, như
	// Gateway thật báo /readyz 503 tới lúc đó.
	const revocationPoll = revocationPollForTests
	revocations := agentgateway.NewRevocationList(amConn, agentgateway.RevocationOptions{
		PollInterval:   revocationPoll,
		ReloadInterval: 5 * time.Minute,
		PageSize:       opts.revocationPageSize,
		MaxStaleness:   opts.revocationMaxStaleness,
		CallTimeout:    5 * time.Second,
		Log:            log,
	})
	revocationsCtx, stopRevocations := context.WithCancel(context.Background())
	revocationsDone := make(chan struct{})
	go func() { defer close(revocationsDone); revocations.Run(revocationsCtx) }()
	t.Cleanup(func() { stopRevocations(); <-revocationsDone })
	for deadline := time.Now().Add(10 * time.Second); revocations.Ready(context.Background()) != nil; {
		if time.Now().After(deadline) {
			t.Fatal("Gateway không nạp được danh sách thu hồi")
		}
		time.Sleep(20 * time.Millisecond)
	}

	packageRoot, packages := writeLabPackages(t)
	instanceID := "test-" + t.Name()
	var publisher *agentgateway.StatusPublisher
	stopPublisher := func() {}
	if len(opts.statusBrokers) != 0 {
		var err error
		publisher, err = agentgateway.NewStatusPublisher(opts.statusBrokers, agentpresencecontract.Topic, instanceID, log)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			publisher.Run(ctx, 100*time.Millisecond) // Cùng bản gộp, rút ngắn lúc chờ trong ca tích hợp.
		}()
		stopPublisher = sync.OnceFunc(func() {
			cancel()
			<-done
			flushCtx, stop := context.WithTimeout(context.Background(), 3*time.Second)
			defer stop()
			if err := publisher.Close(flushCtx); err != nil {
				t.Error(err)
			}
		})
		t.Cleanup(stopPublisher)
	}
	// Bộ ghi bus thật lên Redpanda dùng chung của gói test; test cần điều
	// khiển thời điểm ghi thì bọc nó qua opts.rawWriter.
	rawBrokers := eventBrokers
	if len(opts.rawBrokers) != 0 {
		rawBrokers = opts.rawBrokers
	}
	kafkaWriter, err := agentgateway.NewKafkaBusWriter(rawBrokers)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(kafkaWriter.Close)
	var rawWriter agentgateway.RawBatchWriter = kafkaWriter
	if opts.rawWriter != nil {
		rawWriter = opts.rawWriter(kafkaWriter)
	}
	// Bộ ghi Status: lên broker riêng của ca khi ca đọc agent.status
	// (statusBrokers, cùng chỗ với tin kết nối), nếu không thì lên broker
	// dùng chung. Không bọc qua opts.rawWriter: các ca giả broker lỗi chỉ
	// nhắm luồng sự kiện.
	statusWriter := kafkaWriter
	if len(opts.statusBrokers) != 0 {
		statusWriter, err = agentgateway.NewKafkaBusWriter(opts.statusBrokers)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(statusWriter.Close)
	}
	gatewayOptions := agentgateway.Options{
		ServerCertificate: serverCert,
		ClientCAs:         pool,
		AgentManagement:   amConn,
		EnrollTimeout:     5 * time.Second,
		// HeartbeatInterval: 60 giây như mặc định, hoặc ngắn cho test heartbeat.
		HeartbeatInterval: opts.heartbeat,
		// AgentManagementTimeout: như mặc định của cấu hình.
		AgentManagementTimeout: 5 * time.Second,
		// InstanceID: tên test, để log phân biệt các lab chạy song song.
		InstanceID:      instanceID,
		StatusPublisher: publisher, // Chỉ các ca dùng broker mới phát tin trạng thái.
		// Packages: kho gói lab riêng của test (writeLabPackages).
		Packages: packageRoot,
		// Revocations: danh sách thu hồi đã nạp ở trên.
		Revocations: revocations,
		// RawWriter: ghi envelope lên agent.events.raw trước khi xác nhận lô.
		RawWriter: rawWriter,
		// StatusWriter: ghi Status lên agent.status trước khi xác nhận lô STATUS.
		StatusWriter: statusWriter,
		// CommandResultWriter: ghi kết quả lệnh lên agent.cmdresult, cùng broker với lô sự kiện.
		CommandResultWriter: kafkaWriter,
		// BusWriteTimeout: 5 giây như mặc định của cấu hình; test giữ lần ghi
		// bus lâu đặt dài hơn.
		BusWriteTimeout: cmp.Or(opts.busWriteTimeout, 5*time.Second),
		// MaxConcurrentBatches: 64 như mặc định của cấu hình; test quá tải đặt nhỏ.
		MaxConcurrentBatches: cmp.Or(opts.maxConcurrentBatches, 64),
		MaxDownloads:         32, // Mặc định của cấu hình; không bài nào ở đây tải đủ nhiều để chạm tới.
		Log:                  log,
	}
	gatewayAddr, stopGateway, closeGateway := serveLabGatewayWithCrash(t, gatewayOptions)

	identityDir := filepath.Join(internalIdentities, mtls.AgentManagement)
	return &lab{
		gatewayAddr:            gatewayAddr,
		gatewayOptions:         gatewayOptions,
		caPool:                 pool,
		caFile:                 agentmanagement.CACertPath(caDir),
		stopAgentManagement:    stopAgentManagement,
		restartAgentManagement: restartAgentManagement,
		stopGateway:            stopGateway,
		crashGateway:           func() { stopPublisher(); closeGateway() },
		stopStatusPublisher:    stopPublisher, // Đã bọc OnceFunc: t.Cleanup gọi lại không sao.
		revocationPoll:         revocationPoll,
		agentManagement:        amConn,
		internalIdentities:     internalIdentities,
		managementConfig: agentmanagement.Config{
			DatabaseURL:         managementRuntimeURL,                  // Cùng database qua mỗi lần khởi động.
			CADir:               caDir,                                 // Cùng Agent CA đã dùng để cấp chứng chỉ.
			GRPCAddr:            amListener.Addr().String(),            // Dùng lại cổng sau khi dừng gRPC.
			AgentCertTTL:        opts.ticket19CertTTL,                  // Cùng hạn với gRPC của lab.
			InternalTLSCAFile:   filepath.Join(identityDir, "ca.crt"),  // CA nội bộ của lab.
			InternalTLSCertFile: filepath.Join(identityDir, "tls.crt"), // Chứng chỉ Agent Management của lab.
			InternalTLSKeyFile:  filepath.Join(identityDir, "tls.key"), // Khoá riêng của chứng chỉ đó.
			UninstallKeyDir:     keyDir,                                // Volume khoá của lab.
			UninstallKeyVersion: keyVersion,                            // Cùng phiên bản khoá trước khi dừng.
			// LostAfter bằng envDefault 720h của Config: Run từ chối giá trị
			// không dương, và literal này không đi qua bước đọc biến môi trường.
			LostAfter: 720 * time.Hour,
		},
		revocations: revocations,
		packages:    packages,
		rawWriter:   kafkaWriter,
	}
}

// serveLabGateway mở cổng Agent TLS thật theo opts rồi trả địa chỉ và hàm
// dừng. Đăng ký cleanup cho test, lỗi mở cổng làm dừng test ngay.
func serveLabGateway(t *testing.T, opts agentgateway.Options) (string, func()) {
	t.Helper()
	addr, stop, _ := serveLabGatewayWithCrash(t, opts)
	return addr, stop
}

// serveLabGatewayWithCrash còn trả hàm cắt ngay kết nối TCP, không chạy
// callback báo shutdown của Gateway. Caller tắt publisher khi mô phỏng kill.
func serveLabGatewayWithCrash(t *testing.T, opts agentgateway.Options) (string, func(), func()) {
	t.Helper()
	return serveLabGatewayAt(t, opts, "127.0.0.1:0")
}

// serveLabGatewayAt mở cổng Agent ở đúng địa chỉ addr, để test dựng lại
// Gateway tại chỗ cũ sau crashGateway như container được khởi động lại. Trả
// như serveLabGatewayWithCrash.
func serveLabGatewayAt(t *testing.T, opts agentgateway.Options, addr string) (string, func(), func()) {
	t.Helper()
	gw := agentgateway.NewServer(opts)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		if err := gw.ServeTLS(listener, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("cổng agent dừng bất thường: %v", err)
		}
	}()
	stop := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = gw.Shutdown(ctx)
	}
	t.Cleanup(stop)
	return listener.Addr().String(), stop, func() { _ = gw.Close() }
}

// loadInternalIdentity đọc danh tính name từ cây thư mục base mà bước cấp
// vừa ghi, theo đúng tên các tệp Compose mount cho dịch vụ.
func loadInternalIdentity(t *testing.T, base, name string) *mtls.Identity {
	t.Helper()
	dir := filepath.Join(base, name)
	identity, err := mtls.Load(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"), name)
	if err != nil {
		t.Fatal(err)
	}
	return identity
}

// createToken tạo token lab cho nhóm riêng của test, hạn 1 giờ.
// maxUses: số lượt đăng ký tối đa.
func (l *lab) createToken(t *testing.T, maxUses int) string {
	t.Helper()
	return l.createTokenWithTTL(t, maxUses, time.Hour)
}

// revocationPollForTests là chu kỳ Gateway của test hỏi danh sách thu hồi:
// 200 ms để test thu hồi không phải chờ 10 giây như cấu hình mặc định.
const revocationPollForTests = 200 * time.Millisecond

// revoke thu hồi chứng chỉ của agent bằng đúng hàm lệnh con "cert revoke"
// dùng, như Admin chạy lệnh.
//
// Tham số:
//   - t:       test đang chạy; lỗi làm test dừng.
//   - agentID: agent cần thu hồi chứng chỉ.
func (l *lab) revoke(t *testing.T, agentID string) {
	t.Helper()
	revoked, err := agentmanagement.RevokeCertificates(context.Background(), sharedDB,
		agentmanagement.RevokeSpec{AgentID: uuid.MustParse(agentID), RequestedBy: "cli:0"})
	if err != nil || len(revoked.Certificates) != 1 {
		t.Fatalf("thu hồi chứng chỉ của %s: %d chứng chỉ, lỗi %v", agentID, len(revoked.Certificates), err)
	}
}

// createTokenWithTTL tạo token lab có hạn ttl theo giờ PostgreSQL.
func (l *lab) createTokenWithTTL(t *testing.T, maxUses int, ttl time.Duration) string {
	t.Helper()
	ctx := context.Background()
	group := "test-" + t.Name()
	if _, err := sharedDB.ExecContext(ctx, `
		INSERT INTO agent_group (group_id, name) VALUES ($1, $2) ON CONFLICT (name) WHERE deleted_at IS NULL DO NOTHING`,
		uuid.New(), group); err != nil {
		t.Fatalf("chuẩn bị nhóm cho token: %v", err)
	}
	token, err := agentmanagement.CreateToken(ctx, sharedDB, agentmanagement.TokenSpec{
		Group:     group,
		MaxUses:   maxUses,
		TTL:       ttl,
		CreatedBy: "test",
	})
	if err != nil {
		t.Fatalf("tạo token: %v", err)
	}
	return token
}

// tokenUses đọc số lượt đã dùng của token trong database của Agent
// Management. Database lưu SHA-256 của 32 byte sau tiền tố "edrenr_" (06.11).
func (l *lab) tokenUses(t *testing.T, token string) int {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(token, "edrenr_"))
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	var used int
	if err := sharedDB.QueryRowContext(context.Background(),
		`SELECT used_count FROM enrollment_token WHERE token_hash = $1`, hash[:]).Scan(&used); err != nil {
		t.Fatalf("đọc used_count: %v", err)
	}
	return used
}

// storedAgent là những gì Agent Management lưu về một agent sau Enroll:
// dòng agent, nhóm của nó và chứng chỉ đã cấp.
type storedAgent struct {
	installID      string    // agent.install_id
	machineGUID    string    // agent.machine_guid từ Hello của bản cài thử.
	lifecycle      string    // agent.lifecycle
	groupName      string    // agent_group.name của agent.group_id
	enrollResponse []byte    // agent.enroll_response (protobuf)
	serialHex      string    // agent_certificate.serial_hex
	revoked        bool      // agent_certificate.revoked_at IS NOT NULL
	notBefore      time.Time // agent_certificate.not_before
	notAfter       time.Time // agent_certificate.not_after
}

// storedAgent đọc agent agentID cùng chứng chỉ của nó trong database của
// Agent Management (spec Phase 0: test kiểm "dữ liệu đã lưu trong PostgreSQL").
func (l *lab) storedAgent(t *testing.T, agentID string) storedAgent {
	t.Helper()
	var a storedAgent
	err := sharedDB.QueryRowContext(context.Background(), `
		SELECT a.install_id::text, a.machine_guid, a.lifecycle::text, g.name, a.enroll_response,
		       c.serial_hex, c.revoked_at IS NOT NULL, c.not_before, c.not_after
		FROM agent a
		JOIN agent_group g USING (group_id)
		JOIN agent_certificate c USING (agent_id)
		WHERE a.agent_id = $1`, agentID).
		Scan(&a.installID, &a.machineGUID, &a.lifecycle, &a.groupName, &a.enrollResponse, &a.serialHex, &a.revoked, &a.notBefore, &a.notAfter)
	if err != nil {
		t.Fatalf("đọc agent %s đã lưu: %v", agentID, err)
	}
	return a
}

// simConfig là cấu hình agent giả lập trỏ vào cổng agent của lab.
// token: token đăng ký; rỗng khi test không cần Enroll.
func (l *lab) simConfig(token string) agentsim.Config {
	return agentsim.Config{
		GatewayAddr: l.gatewayAddr,
		ServerName:  gatewayServerName,
		RootCAs:     l.caPool,
		Token:       token,
		Hostname:    "KT-05",
	}
}

// gatewayServerName: tên trong chứng chỉ Gateway của lab, agent giả lập kiểm
// khi bắt tay (simConfig, simEnv).
const gatewayServerName = "localhost"

// simEnv là cấu hình của simConfig ở dạng biến môi trường EDR_AGENT_SIM_*,
// cho agent giả lập chạy ở tiến trình khác như binary edr-agent-sim thật.
// Token đặt rỗng: tiến trình con chỉ chạy được bằng định danh đã lưu trong
// path, kể cả khi máy dev có sẵn EDR_AGENT_SIM_ENROLL_TOKEN.
//
// Tham số:
//   - path: tệp trạng thái (EDR_AGENT_SIM_STATE_FILE).
//
// Trả danh sách "TÊN=giá trị", nối sau os.Environ() để ghi đè.
func (l *lab) simEnv(path string) []string {
	return []string{
		"EDR_AGENT_SIM_GATEWAY_ADDR=" + l.gatewayAddr,
		"EDR_AGENT_SIM_SERVER_NAME=" + gatewayServerName,
		"EDR_AGENT_SIM_CA_FILE=" + l.caFile,
		"EDR_AGENT_SIM_STATE_FILE=" + path,
		"EDR_AGENT_SIM_ENROLL_TOKEN=",
		fmt.Sprintf("EDR_AGENT_SIM_SEED=%d", kt05Seed),
	}
}

// enrollRaw gửi một EnrollRequest tự dựng qua kết nối không chứng chỉ, để
// test được các yêu cầu sai mà agent giả lập không bao giờ tự tạo.
func (l *lab) enrollRaw(t *testing.T, req *enrollv1.EnrollRequest) (*enrollv1.EnrollResponse, error) {
	t.Helper()
	conn, err := agentsim.DialWithoutCertificate(l.simConfig(""))
	if err != nil {
		t.Fatalf("mở kết nối: %v", err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return enrollv1.NewAgentEnrollmentClient(conn).Enroll(ctx, req)
}
