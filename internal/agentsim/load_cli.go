package agentsim

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
)

// LoadCLIConfig là cấu hình của hai lệnh load-enroll và load (ticket 19
// Phase 2, kế hoạch "Thử tải Phase 2B"), đọc từ biến môi trường như các
// lệnh khác. Không có EDR_AGENT_SIM_STATE_FILE: mỗi Agent một tệp SQLite
// agent-NNN.db trong EDR_AGENT_SIM_LOAD_DIR.
type LoadCLIConfig struct {
	// GatewayAddr, ServerName, CAFile, EnrollToken: như CLIConfig.
	GatewayAddr string `env:"EDR_AGENT_SIM_GATEWAY_ADDR,required"`
	ServerName  string `env:"EDR_AGENT_SIM_SERVER_NAME"`
	CAFile      string `env:"EDR_AGENT_SIM_CA_FILE,required"`
	EnrollToken string `env:"EDR_AGENT_SIM_ENROLL_TOKEN"`
	// ReplyTimeout: hạn chờ trả lời sau mỗi lô (Config.ReplyTimeout). Mặc
	// định 30 giây: lâu hơn nhiều so với Ack bình thường (p99 ≤ 2 giây theo
	// Q31) nhưng đủ ngắn để Agent bị ngắt mạng mở phiên mới trong bài thử.
	// Phải dương.
	ReplyTimeout time.Duration `env:"EDR_AGENT_SIM_REPLY_TIMEOUT" envDefault:"30s"`
	// Dir: thư mục tệp trạng thái và kết quả thô (LoadConfig.Dir).
	Dir string `env:"EDR_AGENT_SIM_LOAD_DIR,required"`
	// Agents, FirstIndex: số Agent và chỉ số đầu (LOAD-NNN).
	Agents     int `env:"EDR_AGENT_SIM_LOAD_AGENTS" envDefault:"100"`
	FirstIndex int `env:"EDR_AGENT_SIM_LOAD_FIRST_INDEX" envDefault:"1"`
	// Rate: sự kiện/giây mỗi Agent; Window: thời gian gom tối đa.
	Rate   int           `env:"EDR_AGENT_SIM_LOAD_RATE" envDefault:"2"`
	Window time.Duration `env:"EDR_AGENT_SIM_LOAD_WINDOW" envDefault:"1s"`
	// Duration: thời gian phát; Drain: hạn gửi nốt sau đó.
	Duration time.Duration `env:"EDR_AGENT_SIM_LOAD_DURATION" envDefault:"15m"`
	Drain    time.Duration `env:"EDR_AGENT_SIM_LOAD_DRAIN" envDefault:"2m"`
	// StartAt: giờ bắt đầu phát (RFC 3339); rỗng thì bắt đầu ngay khi mọi
	// Agent đã mở phiên.
	StartAt time.Time `env:"EDR_AGENT_SIM_LOAD_START_AT"`
	// StatusEvery: chu kỳ Status mỗi Agent; 0 thì chỉ gửi một Status lúc mở
	// phiên đầu. Không được âm.
	StatusEvery time.Duration `env:"EDR_AGENT_SIM_LOAD_STATUS_INTERVAL" envDefault:"60s"`
	// Seed: hạt giống nội dung, khác seed của KT-05 để hai bộ dữ liệu không lẫn.
	Seed uint64 `env:"EDR_AGENT_SIM_LOAD_SEED" envDefault:"19"`
	// EnrollConcurrency: số Agent đăng ký hoặc mở phiên đầu cùng lúc.
	EnrollConcurrency int `env:"EDR_AGENT_SIM_LOAD_ENROLL_CONCURRENCY" envDefault:"16"`
	// WatchNetwork: phát tín hiệu mạng phục hồi (Q46) khi giao diện mạng
	// của container trở lại; tắt để thử Agent không có tín hiệu này.
	WatchNetwork bool `env:"EDR_AGENT_SIM_LOAD_WATCH_NETWORK" envDefault:"true"`
	// APIURL…APIPassword: Event Search qua API Gateway (LoadConfig). Mật
	// khẩu đọc từ biến môi trường, không từ đối số, để không lộ qua ps.
	// APIURL: địa chỉ HTTPS của API Gateway; rỗng thì không hỏi Event
	// Search (bài chỉ đo Ack).
	APIURL string `env:"EDR_AGENT_SIM_LOAD_API_URL"`
	// APIOrigin: Origin gửi kèm đăng nhập; API Gateway từ chối đăng nhập
	// khác EDR_API_GATEWAY_ORIGIN của lab. Bắt buộc khi có APIURL.
	APIOrigin string `env:"EDR_AGENT_SIM_LOAD_API_ORIGIN"`
	// APIServerName: tên kiểm trong chứng chỉ Console; khác tên trong
	// chứng chỉ thì bắt tay TLS thất bại.
	APIServerName string `env:"EDR_AGENT_SIM_LOAD_API_SERVER_NAME" envDefault:"localhost"`
	// APICAFile: CA tin chứng chỉ Console của lab; rỗng thì dùng kho CA hệ
	// thống, vốn không tin chứng chỉ tự cấp của lab nên mọi lượt hỏi lỗi.
	APICAFile string `env:"EDR_AGENT_SIM_LOAD_API_CA_FILE"`
	// APIUser, APIPassword: tài khoản chỉ đọc lab-load tạo cho bài thử.
	// Bắt buộc khi có APIURL.
	APIUser     string `env:"EDR_AGENT_SIM_LOAD_API_USER"`
	APIPassword string `env:"EDR_AGENT_SIM_LOAD_API_PASSWORD"`
	// SampleEvery: lấy mẫu một trong mỗi SampleEvery bản ghi của một Agent.
	// Mặc định 200: 100 Agent × 2 sự kiện/giây cho khoảng một mẫu mỗi giây,
	// đủ cho p95 mà không thêm tải đáng kể lên Event Search.
	SampleEvery int `env:"EDR_AGENT_SIM_LOAD_SAMPLE_EVERY" envDefault:"200"`
	// PageInterval: chu kỳ đọc trang 50 dòng trong 24 giờ; 0 thì không đọc.
	PageInterval time.Duration `env:"EDR_AGENT_SIM_LOAD_PAGE_INTERVAL" envDefault:"5s"`
	// SampleTimeout, ProbeGrace: như LoadConfig.
	SampleTimeout time.Duration `env:"EDR_AGENT_SIM_LOAD_SAMPLE_TIMEOUT" envDefault:"15m"`
	ProbeGrace    time.Duration `env:"EDR_AGENT_SIM_LOAD_PROBE_GRACE" envDefault:"2m"`
	// GatewayAddrs: chia phiên của các Agent qua nhiều Gateway, địa chỉ cách
	// nhau bằng dấu phẩy; rỗng thì mọi Agent nối vào GatewayAddr. Các địa chỉ
	// không phải tên trong chứng chỉ Gateway thì đặt EDR_AGENT_SIM_SERVER_NAME,
	// ví dụ hai container của cùng một service Compose.
	GatewayAddrs []string `env:"EDR_AGENT_SIM_LOAD_GATEWAY_ADDRS"`
	// Policy: Agent khai hỗ trợ policy, áp và báo cáo, ghi policies.csv (bài
	// policy của lab-load). Tắt thì Agent như bản chưa hỗ trợ, và số đo của các
	// bài khác so được với các lần chạy trước.
	Policy bool `env:"EDR_AGENT_SIM_LOAD_POLICY" envDefault:"false"`
	// DownloadVersion: phiên bản gói Agent mà cả nhóm cùng tải giữa bài (bài
	// download của lab-load); rỗng thì không tải.
	DownloadVersion string `env:"EDR_AGENT_SIM_LOAD_DOWNLOAD_VERSION"`
	// DownloadAfter, DownloadSpread: như LoadDownload.After và Spread. Mặc định 1
	// phút chờ ngẫu nhiên là số của Q35.
	DownloadAfter  time.Duration `env:"EDR_AGENT_SIM_LOAD_DOWNLOAD_AFTER" envDefault:"3m"`
	DownloadSpread time.Duration `env:"EDR_AGENT_SIM_LOAD_DOWNLOAD_SPREAD" envDefault:"1m"`
	// ContentSeedVersion: phiên bản bộ nhận diện mà Agent coi như đã có sẵn tệp (bài content của lab-load). Có giá trị thì mọi
	// Agent nhận và nạp bộ nhận diện; rỗng thì không khai hỗ trợ.
	ContentSeedVersion string `env:"EDR_AGENT_SIM_LOAD_CONTENT_SEED_VERSION"`
	// ContentSeedDir: thư mục chứa các tệp của ContentSeedVersion, cùng hệ tệp với Dir để hard link được.
	ContentSeedDir string `env:"EDR_AGENT_SIM_LOAD_CONTENT_SEED_DIR"`
	// ContentLoadTime: công cụ quét giả nạp một gói trong bao lâu, như CLIConfig. Không được âm.
	ContentLoadTime time.Duration `env:"EDR_AGENT_SIM_CONTENT_LOAD_TIME" envDefault:"1s"`
	// PackageKeysDir: khoá công khai kiểm chữ ký số của gói, như CLIConfig. Chỉ đọc
	// khi có DownloadVersion hoặc ContentSeedVersion.
	PackageKeysDir string `env:"EDR_AGENT_SIM_PACKAGE_KEYS_DIR" envDefault:"/etc/edr/package-keys"`
}

// Lệnh con của chế độ tải.
const (
	// cmdLoadEnroll: đăng ký các Agent của bài thử, chưa phát gì.
	cmdLoadEnroll = "load-enroll"
	// cmdLoad: chạy bài thử (RunLoad).
	cmdLoad = "load"
)

// loadCommands là các lệnh con có cấu hình riêng (LoadCLIConfig), Main
// chạy trước khi đọc CLIConfig và mở tệp trạng thái đơn.
var loadCommands = map[string]func(context.Context, io.Writer) error{
	cmdLoadEnroll: runLoadEnroll,
	cmdLoad:       runLoadCommand,
	cmdLoadReport: runLoadReport,
}

// loadSetup đọc LoadCLIConfig, kiểm cấu hình và dựng Config, LoadConfig.
//
// Trả cấu hình nối Gateway và cấu hình bài thử; lỗi khi thiếu biến bắt
// buộc, giá trị sai, hay CA đọc không được.
func loadSetup() (Config, LoadConfig, error) {
	var cfg LoadCLIConfig
	if err := config.Load(&cfg); err != nil {
		return Config{}, LoadConfig{}, err
	}
	// Chép từng trường cùng tên; nghĩa và hậu quả khi sai ghi ở trường tương
	// ứng của LoadCLIConfig phía trên và của LoadConfig (load.go).
	lc := LoadConfig{
		Dir:               cfg.Dir,               // Thư mục tệp trạng thái và kết quả thô.
		Agents:            cfg.Agents,            // Số Agent của tiến trình.
		FirstIndex:        cfg.FirstIndex,        // Chỉ số Agent đầu (LOAD-NNN).
		Rate:              cfg.Rate,              // Sự kiện/giây mỗi Agent.
		Window:            cfg.Window,            // Thời gian gom tối đa một lô.
		Duration:          cfg.Duration,          // Thời gian phát.
		Drain:             cfg.Drain,             // Hạn gửi nốt sau khi ngừng phát.
		StartAt:           cfg.StartAt,           // Giờ bắt đầu chung của mọi tiến trình.
		StatusEvery:       cfg.StatusEvery,       // Chu kỳ Status mỗi Agent.
		Seed:              cfg.Seed,              // Hạt giống nội dung.
		EnrollConcurrency: cfg.EnrollConcurrency, // Số Agent đăng ký hay mở phiên đầu cùng lúc.
		WatchNetwork:      cfg.WatchNetwork,      // Phát tín hiệu mạng phục hồi (Q46).
		APIURL:            cfg.APIURL,            // API Gateway; rỗng là không hỏi Event Search.
		APIOrigin:         cfg.APIOrigin,         // Origin của đăng nhập.
		APIServerName:     cfg.APIServerName,     // Tên kiểm trong chứng chỉ Console.
		APIUser:           cfg.APIUser,           // Tài khoản chỉ đọc.
		APIPassword:       cfg.APIPassword,       // Mật khẩu của tài khoản đó.
		SampleEvery:       cfg.SampleEvery,       // Lấy mẫu một trong mỗi SampleEvery bản ghi.
		SampleTimeout:     cfg.SampleTimeout,     // Hạn hỏi một mẫu, tính từ giờ phát sinh.
		ProbeGrace:        cfg.ProbeGrace,        // Thời gian hỏi tiếp mẫu còn dở sau khi Agent ngừng gửi.
		PageEvery:         cfg.PageInterval,      // Chu kỳ đọc trang 50 dòng (EDR_AGENT_SIM_LOAD_PAGE_INTERVAL).
		GatewayAddrs:      cfg.GatewayAddrs,      // Các Gateway để chia phiên.
		Policy:            cfg.Policy,            // Khai hỗ trợ và áp policy.
	}
	if cfg.DownloadVersion != "" {
		// Cùng cách kiểm với lệnh fetch-package: sai phiên bản hay thiếu khoá thì dừng ngay, không đợi tới lúc tải.
		request, err := packageRequest(CLIConfig{
			PackageKind: string(packagecontract.KindAgent), PackageVersion: cfg.DownloadVersion, PackageKeysDir: cfg.PackageKeysDir,
		})
		if err != nil {
			return Config{}, LoadConfig{}, err
		}
		lc.Download = &LoadDownload{Version: request.Version, Keys: request.Keys, After: cfg.DownloadAfter, Spread: cfg.DownloadSpread}
	}
	if cfg.ContentSeedVersion != "" {
		if cfg.ContentSeedDir == "" {
			return Config{}, LoadConfig{}, errors.New("EDR_AGENT_SIM_LOAD_CONTENT_SEED_DIR không được rỗng khi có EDR_AGENT_SIM_LOAD_CONTENT_SEED_VERSION")
		}
		if cfg.ContentLoadTime < 0 {
			return Config{}, LoadConfig{}, fmt.Errorf("EDR_AGENT_SIM_CONTENT_LOAD_TIME = %s, không được âm", cfg.ContentLoadTime)
		}
		keys, err := packagecontract.LoadTrustedKeys(cfg.PackageKeysDir)
		if err != nil {
			return Config{}, LoadConfig{}, fmt.Errorf("đọc khoá công khai của gói: %w", err)
		}
		lc.Content = &LoadRollout{Keys: keys, SeedVersion: cfg.ContentSeedVersion, SeedDir: cfg.ContentSeedDir, LoadTime: cfg.ContentLoadTime}
	}
	// Kiểm cấu hình bài thử trước khi đọc tệp, để lỗi nêu đúng biến sai.
	if err := lc.validate(); err != nil {
		return Config{}, LoadConfig{}, err
	}
	if cfg.ReplyTimeout <= 0 {
		return Config{}, LoadConfig{}, fmt.Errorf("EDR_AGENT_SIM_REPLY_TIMEOUT = %s, phải dương", cfg.ReplyTimeout)
	}
	// LoadConfig coi 0 là "dùng mặc định" cho ba trường này; ở CLI mặc định
	// đã nằm trong envDefault, nên 0 hay âm là cấu hình sai, không được âm
	// thầm thay bằng mặc định (CODING_STANDARDS, Cấu hình).
	if cfg.EnrollConcurrency <= 0 {
		return Config{}, LoadConfig{}, fmt.Errorf("EDR_AGENT_SIM_LOAD_ENROLL_CONCURRENCY = %d, phải dương", cfg.EnrollConcurrency)
	}
	if cfg.SampleTimeout <= 0 {
		return Config{}, LoadConfig{}, fmt.Errorf("EDR_AGENT_SIM_LOAD_SAMPLE_TIMEOUT = %s, phải dương", cfg.SampleTimeout)
	}
	if cfg.ProbeGrace <= 0 {
		return Config{}, LoadConfig{}, fmt.Errorf("EDR_AGENT_SIM_LOAD_PROBE_GRACE = %s, phải dương", cfg.ProbeGrace)
	}
	if cfg.StatusEvery < 0 {
		return Config{}, LoadConfig{}, fmt.Errorf("EDR_AGENT_SIM_LOAD_STATUS_INTERVAL = %s, không được âm", cfg.StatusEvery)
	}
	roots, err := readPool(cfg.CAFile)
	if err != nil {
		return Config{}, LoadConfig{}, err
	}
	if cfg.APICAFile != "" {
		if lc.APIRootCAs, err = readPool(cfg.APICAFile); err != nil {
			return Config{}, LoadConfig{}, err
		}
	}
	return Config{
		GatewayAddr:  cfg.GatewayAddr,
		ServerName:   cfg.ServerName,
		RootCAs:      roots,
		Token:        cfg.EnrollToken,
		ReplyTimeout: cfg.ReplyTimeout, // Mạng đứt im lặng thì mở phiên mới thay vì chờ mãi.
		// Agent sản phẩm thương lượng bí mật mã gỡ và biết kiểm mã; giữ như mặc định của CLI.
		SupportsUninstallSecret: true,
		SupportsUninstallCode:   true,
	}, lc, nil
}

// readPool đọc tệp PEM path thành tập CA tin cậy.
//
// Trả lỗi khi đọc tệp lỗi hay tệp không có chứng chỉ PEM nào.
func readPool(path string) (*x509.CertPool, error) {
	pem, err := os.ReadFile(path) // #nosec G304 -- đường dẫn do người vận hành cấu hình
	if err != nil {
		return nil, fmt.Errorf("đọc CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("%s không có chứng chỉ PEM nào", path)
	}
	return pool, nil
}

// runLoadEnroll là lệnh con load-enroll: đăng ký các Agent chưa đăng ký của
// bài thử, in "load-enroll agents=N".
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - stdout: nơi in một dòng kết quả.
//
// Trả lỗi cấu hình, đăng ký hay in.
func runLoadEnroll(ctx context.Context, stdout io.Writer) error {
	cfg, lc, err := loadSetup()
	if err != nil {
		return err
	}
	n, err := EnrollLoadAgents(ctx, cfg, lc)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "load-enroll agents=%d\n", n)
	return err
}

// runLoadCommand là lệnh con load: chạy RunLoad và in một dòng tổng
// "load agents=… generated=… acked=… failed=… acks=… samples=… pages=…
// policies=… downloads=…".
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng; kết quả đã có vẫn được ghi.
//   - stdout: nơi in một dòng kết quả.
//
// Trả lỗi của RunLoad, lỗi khi có Agent báo lỗi (đã nêu trong agents.csv),
// hay lỗi in.
func runLoadCommand(ctx context.Context, stdout io.Writer) error {
	cfg, lc, err := loadSetup()
	if err != nil {
		return err
	}
	summary, err := RunLoad(ctx, cfg, lc)
	if err != nil {
		return err
	}
	var generated, acked int64
	var failed []string
	for _, a := range summary.Agents {
		generated += a.Generated
		acked += a.AckedSeq
		if a.Error != "" {
			failed = append(failed, fmt.Sprintf("%s: %s", a.Hostname, a.Error))
		}
	}
	if _, err := fmt.Fprintf(stdout, "load agents=%d generated=%d acked=%d failed=%d acks=%d samples=%d pages=%d policies=%d downloads=%d\n",
		len(summary.Agents), generated, acked, len(failed), summary.Acks, summary.Samples, summary.Pages, summary.Policies, summary.Downloads); err != nil {
		return err
	}
	if len(failed) > 0 {
		// Báo lỗi đầu tiên để script thấy ngay; mọi lỗi nằm trong agents.csv.
		return fmt.Errorf("%d Agent lỗi, ví dụ %s", len(failed), failed[0])
	}
	return nil
}
