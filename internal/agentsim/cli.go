package agentsim

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
)

// CLIConfig là cấu hình của lệnh edr-agent-sim, đọc từ biến môi trường như
// mọi binary của repo. Token đọc từ biến môi trường, không từ tham số dòng
// lệnh, để không lộ qua danh sách tiến trình (ps).
type CLIConfig struct {
	// GatewayAddr: địa chỉ cổng agent, ví dụ "agent-gateway:8443".
	GatewayAddr string `env:"EDR_AGENT_SIM_GATEWAY_ADDR,required"`
	// ProxyURL: HTTP proxy lab, ví dụ "http://proxy:3128". Rỗng thì nối
	// thẳng; khi đặt, Enroll, phiên và tải gói đều phải qua CONNECT.
	ProxyURL string `env:"EDR_AGENT_SIM_PROXY_URL"`
	// ServerName: tên kiểm trong chứng chỉ Gateway; rỗng thì lấy host của GatewayAddr.
	ServerName string `env:"EDR_AGENT_SIM_SERVER_NAME"`
	// CAFile: chứng chỉ CA nội bộ (PEM), tương ứng CA trong bộ cài agent.
	CAFile string `env:"EDR_AGENT_SIM_CA_FILE,required"`
	// StateFile: tệp SQLite trạng thái của máy giả lập (khoá, chứng chỉ,
	// agent_id, queue_epoch, hàng đợi chưa Ack); giữ qua các lần chạy, kể cả
	// khi tiến trình bị giết. SQLite ghi kèm hai tệp path-wal và path-shm cạnh
	// nó. Xoá cả ba (RemoveState) là cài mới: cần token để Enroll lại, ra
	// agent_id và queue_epoch mới, số thứ tự bắt đầu lại từ 1; agent cũ vẫn
	// còn ở server.
	StateFile string `env:"EDR_AGENT_SIM_STATE_FILE,required"`
	// EnrollToken: token đăng ký; chỉ cần ở lần chạy đầu.
	EnrollToken string `env:"EDR_AGENT_SIM_ENROLL_TOKEN"`
	// Hostname: tên máy giả lập gửi trong HostInfo. Mặc định là tên máy của
	// kịch bản KT-05 (spec Phase 0).
	Hostname string `env:"EDR_AGENT_SIM_HOSTNAME" envDefault:"KT-05"`
	// MachineGUID: đặt cùng UUID trên hai tệp trạng thái để thử cài lại trên
	// một Máy. Chỉ dùng khi tệp chưa có định danh bản cài.
	MachineGUID string `env:"EDR_AGENT_SIM_MACHINE_GUID"`
	// SupportsUninstallSecret mô phỏng Agent Phase 1; tắt để thử đường Phase 0.
	SupportsUninstallSecret bool `env:"EDR_AGENT_SIM_SUPPORTS_UNINSTALL_SECRET" envDefault:"true"`
	// Seed: hạt giống sinh bản ghi của kịch bản KT-05 và mã băm tệp của run-file;
	// cùng seed cho cùng dữ liệu (spec Phase 0).
	Seed uint64 `env:"EDR_AGENT_SIM_SEED" envDefault:"5"`
	// PackageVersion, PackageFile: gói lệnh fetch-package tải. Mặc định là
	// gói lab Compose mount vào Gateway (deploy/compose/packages).
	PackageVersion string `env:"EDR_AGENT_SIM_PACKAGE_VERSION" envDefault:"0.0.0-lab"`
	PackageFile    string `env:"EDR_AGENT_SIM_PACKAGE_FILE" envDefault:"edr-agent-lab.bin"`
	// DownloadDir: thư mục lưu gói tải về, cạnh tệp trạng thái trong lab.
	// Tệp đang tải dở nằm ở đây với đuôi .part, để lần chạy sau tải tiếp.
	DownloadDir string `env:"EDR_AGENT_SIM_DOWNLOAD_DIR" envDefault:"/var/lib/edr-agent-sim/downloads"`
	// DeliverTimeout: hạn của phần gửi trong lệnh kt05. Lệnh gửi theo lịch
	// thử lại Q34 như Agent thật; không có hạn thì Gateway hỏng hẳn làm lệnh
	// (và smoke đang chờ nó) treo mãi. Mặc định 2 phút: đủ cho các bước 1, 2,
	// 4… giây đầu của lịch khi lab vừa khởi động. Phải dương.
	DeliverTimeout time.Duration `env:"EDR_AGENT_SIM_DELIVER_TIMEOUT" envDefault:"2m"`
	// QueueLimitBytes: trần byte payload chờ gửi của mọi luồng (06.1 "Hàng
	// đợi simulator"). Mặc định 64 MiB (67108864); lệnh queue-full cần trần
	// nhỏ, ca thử dùng 65536. Phải dương: 0 không có nghĩa "không giới hạn".
	QueueLimitBytes int64 `env:"EDR_AGENT_SIM_QUEUE_LIMIT_BYTES" envDefault:"67108864"`
	// PlanUntil: số cuối lệnh kt05-plan xếp vào hàng đợi theo dải nghiệm thu
	// (PlanRecord). Mặc định 50, tức đủ dải 1–50 của kế hoạch; lab đặt 41,
	// 44… để dừng ở từng bước của ca. Phải dương.
	PlanUntil int64 `env:"EDR_AGENT_SIM_PLAN_UNTIL" envDefault:"50"`
	// DropAck: lệnh kt05-plan gửi một lô, nhận Ack rồi bỏ nó như mạng bị
	// ngắt sau khi server đã lưu mốc (kế hoạch mục 4, "Mất Ack sau khi lưu
	// mốc"). Mặc định tắt: gửi hết hàng đợi như kt05.
	DropAck bool `env:"EDR_AGENT_SIM_DROP_ACK"`
	// Commands: vai của máy khi lệnh session nhận lệnh từ server: on, off
	// (Agent bản cũ, không khai hỗ trợ) hoặc fail (bộ quét luôn lỗi).
	Commands CommandMode `env:"EDR_AGENT_SIM_COMMANDS" envDefault:"on"`
	// ScanDuration: một lần quét theo lệnh kéo dài bao lâu. Lab tăng lên để kịp
	// dừng Agent giữa lúc quét. Không được âm.
	ScanDuration time.Duration `env:"EDR_AGENT_SIM_SCAN_DURATION" envDefault:"2s"`
	// Policy: vai của máy khi lệnh session nhận policy, một trong các hằng
	// PolicyMode. Lịch dùng chung bộ quét với lệnh, nên Commands là off (Agent cũ
	// hơn cả policy) thì máy cũng không khai policy; đặt một vai lỗi ở đây cùng
	// lúc với Commands off là cấu hình sai.
	Policy PolicyMode `env:"EDR_AGENT_SIM_POLICY" envDefault:"on"`
	// Timezone: múi giờ của Máy, để xét lịch quét: tên IANA hoặc độ lệch so với
	// UTC như "7h". Rỗng thì theo hệ thống, trong container lab là UTC. Đặt được
	// độ lệch bất kỳ nên lab đưa Máy tới sát giờ hẹn mà không phải chờ (xem chú
	// thích của Main).
	Timezone MachineZone `env:"EDR_AGENT_SIM_TIMEZONE"`
}

// Lệnh con của edr-agent-sim.
const (
	// cmdEnroll: đăng ký nếu chưa, in agent_id.
	cmdEnroll = "enroll"
	// cmdKT05: chạy kịch bản KT-05 tới khi nhận Ack.
	cmdKT05 = "kt05"
	// cmdSession: giữ phiên lâu dài, nối lại khi mất kết nối (Hold).
	cmdSession = "session"
	// cmdHello: mở phiên, in mốc telemetry trong HelloResult rồi đóng.
	cmdHello = "hello"
	// cmdFetchPackage: tải gói qua GET /pkg/…, tải tiếp nếu lần trước đứt.
	cmdFetchPackage = "fetch-package"
	// cmdQueueFull: chạy ca "Hàng đợi đầy" của 06.1 (mốc 41, bỏ 42–1000).
	cmdQueueFull = "queue-full"
	// cmdKT05Plan: một bước của dải nghiệm thu 1–50 (PlanRecord), có thể bỏ Ack.
	cmdKT05Plan = "kt05-plan"
	// cmdNewQueue: tạo lại hàng đợi, giữ danh tính (kế hoạch mục 4, "Agent
	// tạo lại hàng đợi").
	cmdNewQueue = "new-queue"
	// cmdProtection: gửi một cảnh báo tại máy (ALERT) và ba bản ghi lịch sử
	// bảo vệ (SCAN) cố định, cho ca 2B của lab-events (RunProtection).
	cmdProtection = "protection"
	// cmdCertutil: chạy kịch bản certutil tới khi nhận Ack (RunCertutil).
	cmdCertutil = "certutil"
	// cmdRunFile: chạy một tệp có mã băm và chờ Ack (RunFile), để thử đối chiếu IoC.
	cmdRunFile = "run-file"
	// cmdPolicyState: in policy và kỳ quét đang lưu trên đĩa, không nối Gateway.
	cmdPolicyState = "policy-state"
	// usage là cách dùng lệnh, in khi lệnh con sai.
	usage = "dùng: edr-agent-sim " + cmdEnroll + " | " + cmdKT05 + " | " + cmdSession + " | " + cmdHello + " | " + cmdFetchPackage + " | " + cmdQueueFull +
		" | " + cmdKT05Plan + " | " + cmdNewQueue + " | " + cmdProtection + " | " + cmdCertutil + " | " + cmdRunFile + " | " + cmdPolicyState + " | " + cmdLoadEnroll + " | " + cmdLoad + " | " + cmdLoadReport
)

// cliEnv là những gì mọi lệnh con dùng chung, Main dựng một lần.
type cliEnv struct {
	// cfg: cấu hình đọc từ biến môi trường.
	cfg CLIConfig
	// sim: cấu hình nối Gateway dựng từ cfg (CA đã đọc).
	sim Config
	// st: trạng thái của máy giả lập (định danh, hàng đợi), Main đóng khi xong.
	st *State
	// stdout: nơi in một dòng kết quả.
	stdout io.Writer
}

// commands ánh xạ tên lệnh con dùng tệp trạng thái đơn sang hàm chạy nó.
// Thêm lệnh con loại này cần một dòng ở đây và một mục ở usage; lệnh của
// chế độ tải (cấu hình riêng) đăng ký ở loadCommands (load_cli.go) và cũng
// cần một mục ở usage.
var commands = map[string]func(context.Context, cliEnv) error{
	cmdEnroll:       runEnroll,
	cmdKT05:         runKT05Command,
	cmdSession:      runSessionCommand,
	cmdHello:        runHello,
	cmdFetchPackage: runFetchPackage,
	cmdQueueFull:    runQueueFullCommand,
	cmdKT05Plan:     runKT05PlanCommand,
	cmdNewQueue:     runNewQueueCommand,
	cmdProtection:   runProtectionCommand,
	cmdCertutil:     runCertutilCommand,
	cmdRunFile:      runRunFileCommand,
	cmdPolicyState:  runPolicyStateCommand,
}

// Main chạy lệnh edr-agent-sim. Lệnh con:
//
//	enroll   đăng ký nếu chưa đăng ký, rồi in agent_id. Chạy lại thì dùng
//	         định danh đã lưu, không Enroll nữa.
//	kt05     chạy kịch bản KT-05: đăng ký nếu chưa, xếp ba lần đăng nhập sai
//	         vào hàng đợi, mở phiên, gửi mọi bản ghi chưa Ack (kể cả của lần
//	         chạy trước bị tắt giữa chừng) và chờ Ack.
//	session  đăng ký nếu chưa, gửi phần hàng đợi còn lại rồi giữ phiên tới khi
//	         nhận tín hiệu dừng: báo Status mỗi phút, nối lại khi mất kết nối,
//	         thoát với lỗi khi Gateway đóng phiên và không cho nối lại. Trong
//	         lúc đó nhận lệnh, nhận policy và quét theo lịch; xem "Policy và
//	         lịch quét" dưới đây.
//	hello    mở phiên bằng định danh đã lưu, in mốc telemetry server báo
//	         trong HelloResult rồi đóng, không gửi lô.
//	fetch-package
//	         đăng ký nếu chưa, tải gói EDR_AGENT_SIM_PACKAGE_VERSION /
//	         EDR_AGENT_SIM_PACKAGE_FILE về EDR_AGENT_SIM_DOWNLOAD_DIR; lần
//	         trước đứt thì tải tiếp.
//	queue-full
//	         trên tệp trạng thái mới: gửi tới mốc 41, xếp 42–1000 khi mất
//	         kết nối, làm đầy hàng đợi để bỏ 42–1000, rồi nối lại gửi
//	         GapNotice trước và phần còn lại sau. Cần trần nhỏ
//	         (EDR_AGENT_SIM_QUEUE_LIMIT_BYTES=65536).
//	protection
//	         đăng ký nếu chưa, gửi một cảnh báo tại máy trên luồng ALERT và
//	         ba bản ghi lịch sử bảo vệ trên luồng SCAN (RunProtection). Chạy
//	         lại không gửi thêm số nào.
//	certutil đăng ký nếu chưa, gửi chuỗi explorer → Word → cmd và ba lần chạy
//	         certutil -urlcache trong một lô (RunCertutil), để thử luật mẫu của
//	         Detection engine và cây tiến trình. Mỗi lần chạy là sáu sự kiện mới.
//	run-file đăng ký nếu chưa, gửi một lần chạy tệp kèm SHA-256 dựng từ
//	         EDR_AGENT_SIM_SEED (RunFile), để nhập mã đó làm IoC. Mỗi lần
//	         chạy là một sự kiện mới, giờ phát sinh là giờ hiện tại.
//	policy-state
//	         in policy và kỳ quét đang lưu trên đĩa, không nối Gateway. Chạy khi
//	         lệnh session trên cùng tệp đã dừng, ví dụ sau khi đóng vai chết giữa
//	         lúc áp, để biết Agent còn bản cũ hay đã là bản mới.
//	load-enroll
//	         đăng ký các Agent của bài thử tải (LoadCLIConfig), mỗi Agent
//	         một tệp agent-NNN.db trong EDR_AGENT_SIM_LOAD_DIR.
//	load     chạy bài thử tải (RunLoad), ghi kết quả thô vào cùng thư mục.
//	load-report
//	         đọc kết quả thô của một bài trong EDR_AGENT_SIM_LOAD_REPORT_DIR
//	         (LoadReport), in report.md ra stdout.
//
// # Policy và lịch quét (lệnh session)
//
// EDR_AGENT_SIM_POLICY chọn vai:
//
//	on                 áp, báo cáo và quét theo lịch (mặc định)
//	off                Agent bản cũ, không khai mục nào
//	fail-storage       mọi lần áp báo Lỗi, lý do storage (đĩa đầy)
//	fail-engine        mọi lần áp báo Lỗi, lý do engine
//	crash-before-save  tiến trình thoát mã 3 trước khi lưu xong: còn bản cũ
//	crash-after-save   thoát mã 3 sau khi lưu, trước khi báo: đã là bản mới
//	lose-report        mất báo cáo đầu tiên sau mỗi lần khởi động
//	no-report          áp nhưng không bao giờ báo, để thử Máy chậm
//
// Mỗi mục policy vừa xử lý và mỗi bước quét theo lịch in một dòng ra stdout:
//
//	policy section=scan_schedule digest=<hex> result=applied|unchanged|failed failure=none|invalid_content|storage|engine update_seq=1 reported=true at=<giờ UTC>
//	schedule day=2026-12-29 state=due|started|finished|failed|abandoned attempt=1 mode=quick|full scan_id=…
//
// Lịch tới kỳ nhanh trong lab, không đổi hợp đồng, bằng một trong hai cách:
//
//   - Đặt lịch vào phút kế tiếp. Container lab chạy giờ UTC và Agent bắt đầu
//     quét đúng đầu phút, nên chỉ phải chờ dưới hai phút. Giờ hẹn phải ở sau lúc
//     Agent nhận lịch, vì kỳ đã qua thì không quét bù (Đ14).
//
//   - Lịch đã đặt sẵn, ví dụ 12:30 hằng ngày, và Agent đã nhận: dừng Agent rồi
//     mở lại với múi giờ làm giờ địa phương thành 12:29:50 ngày mai. Mười giây
//     sau là tới kỳ:
//
//     now=$(date -u +%s)
//     tz=$(((now / 86400 + 1) * 86400 + 12 * 3600 + 30 * 60 - 10 - now))s
//     scripts/compose.sh run --rm -e EDR_AGENT_SIM_TIMEZONE="$tz" agent-sim session
//
// EDR_AGENT_SIM_SCAN_DURATION kéo dài lần quét, để kịp gửi lệnh vào lúc lịch
// đang chạy hay dừng Agent giữa lúc quét.
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - args:   os.Args[1:].
//   - stdout: nơi in kết quả, một dòng để script đọc được:
//     "enrolled agent_id=…" hoặc "reused agent_id=…" (enroll);
//     "kt05 agent_id=… batches=… acked=… acked_seq=…" (kt05);
//     "session agent_id=… acked=… acked_seq=…" (session, rồi vẫn chạy tiếp và
//     in thêm các dòng policy, schedule ở trên);
//     "policy-state section=scan_schedule digest=… mode=… days=… time=… day=…
//     starts=… done=…", hoặc "policy-state none" khi chưa nhận bản nào
//     (policy-state);
//     "hello agent_id=… telemetry=…" (hello);
//     "package path=… bytes=… resumed_from=… sha256=…" (fetch-package);
//     "run-file agent_id=… sha256=… batches=… acked=… acked_seq=…" (run-file);
//     "queue-full agent_id=… gap_first=… gap_last=… dropped=… level=…
//     batches=… acked=… acked_seq=…" (queue-full);
//     "kt05-plan agent_id=… queue_epoch=… received=… batches=… acked=…
//     acked_seq=… ack_dropped=…" (kt05-plan);
//     "new-queue agent_id=… queue_epoch=… dropped=…" (new-queue);
//     "protection agent_id=… queue_epoch=… alert_acked=… scan_acked=…"
//     (protection);
//     "certutil agent_id=… batches=… acked=… acked_seq=…" (certutil);
//     "load-enroll agents=…" (load-enroll);
//     "load agents=… generated=… acked=… failed=… acks=… samples=…
//     pages=…" (load);
//     nội dung report.md nhiều dòng (load-report).
//
// Trả lỗi khi lệnh con sai; cấu hình sai, gồm EDR_AGENT_SIM_DELIVER_TIMEOUT,
// EDR_AGENT_SIM_QUEUE_LIMIT_BYTES hay EDR_AGENT_SIM_PLAN_UNTIL không dương,
// hoặc biến của chế độ tải sai (LoadConfig.validate); CA hay tệp trạng thái
// đọc không được; Enroll thất bại; với kt05, kt05-plan, queue-full,
// new-queue, protection, certutil khi phiên hay lô thất bại; với fetch-package khi tên
// tệp gói không hợp lệ, không tạo được thư mục tải, hay tải gói lỗi (xem
// DownloadPackage); với load khi đăng ký hay bài thử lỗi (RunLoad); với
// load-report khi không đọc được kết quả thô hoặc có phép kiểm không đạt.
func Main(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New(usage)
	}
	// Lệnh tải có cấu hình riêng và mỗi Agent một tệp trạng thái, nên chạy
	// trước khi đọc CLIConfig (vốn bắt buộc EDR_AGENT_SIM_STATE_FILE).
	if run := loadCommands[args[0]]; run != nil {
		return run(ctx, stdout)
	}
	if commands[args[0]] == nil {
		return errors.New(usage)
	}
	var cfg CLIConfig
	if err := config.Load(&cfg); err != nil {
		return err
	}
	// 0 hay âm không có nghĩa "không giới hạn" ở lệnh một lần: báo lỗi cấu
	// hình trước khi mở tệp trạng thái hay kết nối.
	if cfg.DeliverTimeout <= 0 {
		return fmt.Errorf("EDR_AGENT_SIM_DELIVER_TIMEOUT = %s, phải dương", cfg.DeliverTimeout)
	}
	if cfg.ScanDuration < 0 { // 0 là quét xong ngay, dùng khi đo thời gian.
		return fmt.Errorf("EDR_AGENT_SIM_SCAN_DURATION = %s, không được âm", cfg.ScanDuration)
	}
	if cfg.Commands == CommandsOff && cfg.Policy != PolicyOn && cfg.Policy != PolicyOff {
		return fmt.Errorf("EDR_AGENT_SIM_POLICY = %s cần EDR_AGENT_SIM_COMMANDS khác off: Agent bản cũ không nhận policy", cfg.Policy)
	}
	// Trần hàng đợi 0 hay âm cũng không có nghĩa "không giới hạn".
	if cfg.QueueLimitBytes <= 0 {
		return fmt.Errorf("EDR_AGENT_SIM_QUEUE_LIMIT_BYTES = %d, phải dương", cfg.QueueLimitBytes)
	}
	// Số bản ghi bắt đầu từ 1: số cuối 0 hay âm là cấu hình sai, không phải
	// "không xếp gì".
	if cfg.PlanUntil <= 0 {
		return fmt.Errorf("EDR_AGENT_SIM_PLAN_UNTIL = %d, phải dương", cfg.PlanUntil)
	}
	if cfg.ProxyURL != "" {
		// Báo cấu hình sai trước khi mở tệp trạng thái hoặc kết nối.
		if _, err := httpProxyAddr(cfg.ProxyURL); err != nil {
			return err
		}
	}
	caPEM, err := os.ReadFile(cfg.CAFile)
	if err != nil {
		return fmt.Errorf("đọc CA: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return fmt.Errorf("%s không có chứng chỉ PEM nào", cfg.CAFile)
	}
	st, err := OpenState(ctx, cfg.StateFile)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	// Trần áp cho mọi lần xếp hàng của lệnh; quá 1 TiB thì báo lỗi cấu hình.
	if err := st.SetQueueLimit(cfg.QueueLimitBytes); err != nil {
		return fmt.Errorf("EDR_AGENT_SIM_QUEUE_LIMIT_BYTES: %w", err)
	}

	return commands[args[0]](ctx, cliEnv{
		cfg: cfg,
		sim: Config{
			GatewayAddr: cfg.GatewayAddr,
			// Dùng cùng proxy cho mọi lệnh con khi cấu hình có giá trị.
			ProxyURL:                cfg.ProxyURL,
			ServerName:              cfg.ServerName,
			RootCAs:                 roots,
			Token:                   cfg.EnrollToken,
			Hostname:                cfg.Hostname,
			MachineGUID:             cfg.MachineGUID,
			SupportsUninstallSecret: cfg.SupportsUninstallSecret,
			DeliverTimeout:          cfg.DeliverTimeout, // Lệnh kt05 không treo khi Gateway hỏng hẳn.
		},
		st:     st,
		stdout: stdout,
	})
}

// sessionReplyTimeout: hạn chờ trả lời của lệnh session. Lệnh giữ phiên lâu
// dài nên không có hạn thì mạng đứt im lặng làm nó chờ Ack mãi. Bằng mặc định
// của chế độ tải: lâu hơn nhiều so với một Ack bình thường.
const sessionReplyTimeout = 30 * time.Second

// runSessionCommand là lệnh con session: giữ phiên lâu dài (Hold) để Console
// quan sát kết nối. In một dòng sau khi gửi hết phần hàng đợi có sẵn, rồi tiếp
// tục giữ phiên và nối lại khi mất kết nối.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - env: cấu hình, trạng thái và stdout do Main dựng.
//
// Trả nil khi được yêu cầu dừng; lỗi đăng ký, lỗi in kết quả, hoặc lý do
// Gateway đóng phiên mà Agent không được nối lại.
func runSessionCommand(ctx context.Context, env cliEnv) error {
	id, _, err := EnsureEnrolled(ctx, env.sim, env.st)
	if err != nil {
		return err
	}
	cfg := env.sim
	cfg.ReplyTimeout = sessionReplyTimeout
	cfg.Commands = SimulatedScan(env.cfg.Commands, env.cfg.ScanDuration, cfg.clock(), env.st)
	// Dòng session in từ vòng gửi, dòng policy và schedule in từ hai goroutine khác.
	out := &lineWriter{w: env.stdout}
	if cfg.Commands != nil {
		// Thoát thẳng, không dọn gì: đúng như tiến trình bị giết.
		cfg.Policy = SimulatedPolicy(env.cfg.Policy, env.cfg.Timezone.location(), out, func() { os.Exit(crashExitCode) })
	}
	return Hold(ctx, cfg, id, env.st, func(r DeliverReport) error {
		_, err := fmt.Fprintf(out, "session agent_id=%s acked=%d acked_seq=%d\n", id.AgentID, r.Flush.Acked, r.Flush.AckedSeq)
		return err
	})
}

// crashExitCode là mã thoát của hai vai chết giữa lúc áp policy, để script phân
// biệt với lỗi thường (mã 1).
const crashExitCode = 3

// lineWriter cho nhiều goroutine cùng in vào w; mỗi lần Write là một dòng trọn.
type lineWriter struct {
	mu sync.Mutex
	w  io.Writer
}

// Write ghi một dòng, không xen với dòng của goroutine khác. Trả như w.
func (l *lineWriter) Write(line []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(line)
}

// runPolicyStateCommand là lệnh con policy-state: in bản policy và kỳ quét trên
// đĩa, đúng những gì lần chạy sau sẽ dùng.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - env: trạng thái và stdout do Main dựng.
//
// Trả lỗi khi đọc tệp trạng thái lỗi, nội dung đang lưu không đọc được, hay in
// không được.
func runPolicyStateCommand(ctx context.Context, env cliEnv) error {
	line, err := env.st.policyStateLine(ctx)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(env.stdout, line)
	return err
}

// runHello là lệnh con hello: mở phiên bằng định danh đã lưu, in mốc
// telemetry Agent Management trả trong HelloResult rồi đóng phiên, không gửi
// lô. Smoke và bài nâng cấp đọc mốc của server qua đây (ADR 0010: mốc thuộc
// Agent Management), không đọc database.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - env: cấu hình, trạng thái và stdout do Main dựng.
//
// Trả lỗi khi chưa đăng ký mà không có token, mở phiên lỗi (kể cả Gateway
// đóng phiên), HelloResult thiếu mốc telemetry hay in không được.
func runHello(ctx context.Context, env cliEnv) error {
	id, _, err := EnsureEnrolled(ctx, env.sim, env.st)
	if err != nil {
		return err
	}
	// Connect: hàng đợi đã nghỉ thì tạo hàng đợi mới, mốc in ra là 0.
	session, err := Connect(ctx, env.sim, id, env.st)
	if err != nil {
		return rememberRevocation(ctx, env.st, err)
	}
	defer session.Close()
	acked, ok := ReceivedOf(session.Hello, uplinkv1.Stream_STREAM_TELEMETRY)
	if !ok {
		return errors.New("HelloResult thiếu mốc telemetry")
	}
	_, err = fmt.Fprintf(env.stdout, "hello agent_id=%s telemetry=%d\n", id.AgentID, acked)
	return err
}

// runEnroll là lệnh con enroll: đăng ký nếu chưa, in agent_id.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - env: cấu hình, trạng thái và stdout do Main dựng.
//
// Trả lỗi khi Enroll thất bại hay in không được.
func runEnroll(ctx context.Context, env cliEnv) error {
	id, enrolled, err := EnsureEnrolled(ctx, env.sim, env.st)
	if err != nil {
		return err
	}
	verb := "reused"
	if enrolled {
		verb = "enrolled"
	}
	_, err = fmt.Fprintf(env.stdout, "%s agent_id=%s\n", verb, id.AgentID)
	return err
}

// runKT05Command là lệnh con kt05: chạy kịch bản KT-05 tới Ack.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - env: cấu hình (seed), trạng thái và stdout do Main dựng.
//
// Trả lỗi khi Enroll, phiên hay lô thất bại (kèm số lô đã gửi), hay in
// không được.
func runKT05Command(ctx context.Context, env cliEnv) error {
	report, err := RunKT05(ctx, env.sim, env.st, env.cfg.Seed)
	if err != nil {
		return fmt.Errorf("KT-05 (đã gửi %d lô, %d bản ghi nhận Ack): %w", report.Flush.Batches, report.Flush.Acked, err)
	}
	_, err = fmt.Fprintf(env.stdout, "kt05 agent_id=%s batches=%d acked=%d acked_seq=%d\n",
		report.AgentID, report.Flush.Batches, report.Flush.Acked, report.Flush.AckedSeq)
	return err
}

// runCertutilCommand là lệnh con certutil: gửi ba lần chạy certutil tới Ack.
// Tham số và lỗi như runKT05Command.
func runCertutilCommand(ctx context.Context, env cliEnv) error {
	report, err := RunCertutil(ctx, env.sim, env.st)
	if err != nil {
		return fmt.Errorf("certutil (đã gửi %d lô, %d bản ghi nhận Ack): %w", report.Flush.Batches, report.Flush.Acked, err)
	}
	_, err = fmt.Fprintf(env.stdout, "certutil agent_id=%s batches=%d acked=%d acked_seq=%d\n",
		report.AgentID, report.Flush.Batches, report.Flush.Acked, report.Flush.AckedSeq)
	return err
}

// runRunFileCommand là lệnh con run-file: gửi một lần chạy tệp tới Ack và in mã băm của
// tệp để người gọi nhập làm IoC. Tham số và lỗi như runKT05Command.
func runRunFileCommand(ctx context.Context, env cliEnv) error {
	report, err := RunFile(ctx, env.sim, env.st, env.cfg.Seed)
	if err != nil {
		return fmt.Errorf("run-file (đã gửi %d lô, %d bản ghi nhận Ack): %w", report.Flush.Batches, report.Flush.Acked, err)
	}
	_, err = fmt.Fprintf(env.stdout, "run-file agent_id=%s sha256=%s batches=%d acked=%d acked_seq=%d\n",
		report.AgentID, RunFileSHA256(env.cfg.Seed), report.Flush.Batches, report.Flush.Acked, report.Flush.AckedSeq)
	return err
}

// runFetchPackage là lệnh con fetch-package: đăng ký nếu chưa, tải gói đã
// cấu hình, tải tiếp nếu lần trước đứt.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng; phần đã tải giữ ở tệp .part.
//   - env: cấu hình (gói, thư mục tải), trạng thái và stdout do Main dựng.
//
// Trả lỗi khi tên tệp gói không phải một tên tệp đơn, Enroll thất bại,
// không tạo được thư mục tải, tải gói lỗi, hay in không được.
func runFetchPackage(ctx context.Context, env cliEnv) error {
	ref := packagecontract.Ref{Version: env.cfg.PackageVersion, File: env.cfg.PackageFile}
	// Tên tệp gói cũng là tên tệp đích: phải là một tên đơn, không "..",
	// không "/", để không ghi ra ngoài thư mục tải.
	if !filepath.IsLocal(ref.File) || filepath.Base(ref.File) != ref.File {
		return fmt.Errorf("EDR_AGENT_SIM_PACKAGE_FILE %q không phải một tên tệp", ref.File)
	}
	id, _, err := EnsureEnrolled(ctx, env.sim, env.st)
	if err != nil {
		return err
	}
	// 0o700: thư mục chứa gói chưa kiểm chữ ký, chỉ tiến trình agent được
	// đọc ghi, như thư mục dữ liệu của agent thật (04.2).
	if err := os.MkdirAll(env.cfg.DownloadDir, 0o700); err != nil {
		return fmt.Errorf("tạo thư mục tải: %w", err)
	}
	res, err := DownloadPackage(ctx, env.sim, id, ref, filepath.Join(env.cfg.DownloadDir, ref.File))
	if err != nil {
		return rememberRevocation(ctx, env.st, err)
	}
	_, err = fmt.Fprintf(env.stdout, "package path=%s bytes=%d resumed_from=%d sha256=%s\n",
		res.Path, res.Bytes, res.ResumedFrom, res.SHA256)
	return err
}

// runQueueFullCommand là lệnh con queue-full: chạy ca "Hàng đợi đầy" của
// 06.1 (RunQueueFull) và in một dòng kết quả cho test lab.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - env: cấu hình, trạng thái (đã đặt trần) và stdout do Main dựng.
//
// Trả lỗi của RunQueueFull (kèm số lô, số GapNotice đã gửi) hay in không được.
func runQueueFullCommand(ctx context.Context, env cliEnv) error {
	report, err := RunQueueFull(ctx, env.sim, env.st)
	if err != nil {
		return fmt.Errorf("hàng đợi đầy (đã gửi %d lô, %d GapNotice): %w", report.Flush.Batches, report.Flush.Gaps, err)
	}
	_, err = fmt.Fprintf(env.stdout, "queue-full agent_id=%s gap_first=%d gap_last=%d dropped=%d level=%s batches=%d acked=%d acked_seq=%d\n",
		report.AgentID, report.GapFirst, report.GapLast, report.Flush.Dropped, report.Usage.Level,
		report.Flush.Batches, report.Flush.Acked, report.Flush.AckedSeq)
	return err
}

// runKT05PlanCommand là lệnh con kt05-plan: một bước của dải nghiệm thu
// (RunPlan) và một dòng kết quả cho lab.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - env: cấu hình (PlanUntil, DropAck), trạng thái và stdout do Main dựng.
//
// Trả lỗi của RunPlan (kèm số lô, số bản ghi đã Ack) hay in không được.
func runKT05PlanCommand(ctx context.Context, env cliEnv) error {
	report, err := RunPlan(ctx, env.sim, env.st, env.cfg.PlanUntil, env.cfg.DropAck)
	if err != nil {
		return fmt.Errorf("dải nghiệm thu (đã gửi %d lô, %d bản ghi nhận Ack): %w", report.Flush.Batches, report.Flush.Acked, err)
	}
	_, err = fmt.Fprintf(env.stdout, "kt05-plan agent_id=%s queue_epoch=%x received=%d batches=%d acked=%d acked_seq=%d ack_dropped=%d\n",
		report.AgentID, report.QueueEpoch, report.Received, report.Flush.Batches, report.Flush.Acked, report.Flush.AckedSeq, report.AckDropped)
	return err
}

// runNewQueueCommand là lệnh con new-queue: Agent tạo lại hàng đợi gửi mà
// giữ danh tính (kế hoạch mục 4, "Agent tạo lại hàng đợi"; ca khôi phục về
// epoch cũ Q49). Lần mở phiên sau gửi epoch mới, server cho epoch cũ nghỉ và
// ghi khoảng mất loại 2.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng; hàng đợi cũ giữ nguyên.
//   - env: trạng thái và stdout do Main dựng.
//
// Trả lỗi khi máy chưa đăng ký (không có gì để giữ), tệp trạng thái lỗi hay
// in không được.
func runNewQueueCommand(ctx context.Context, env cliEnv) error {
	id, _, err := env.st.loadIdentity(ctx)
	if err != nil {
		return err
	}
	if id.agentID == "" {
		return errors.New("máy giả lập chưa đăng ký: không có hàng đợi để tạo lại")
	}
	dropped, err := env.st.NewQueue(ctx)
	if err != nil {
		return err
	}
	epoch, err := env.st.QueueEpoch(ctx)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(env.stdout, "new-queue agent_id=%s queue_epoch=%x dropped=%d\n", id.agentID, epoch, dropped)
	return err
}

// runProtectionCommand là lệnh con protection: Agent giả lập gửi cảnh báo tại
// máy và lịch sử bảo vệ (Phase 2 mốc 2B) để lab-events kiểm hai luồng này
// tới Web Console qua HTTPS.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng; số chưa Ack vẫn nằm trong hàng đợi.
//   - env: cấu hình nối Gateway, trạng thái và stdout do Main dựng.
//
// Trả lỗi của RunProtection (đăng ký, xếp hàng, phiên hay lô thất bại, quá
// hạn DeliverTimeout) hay in không được.
func runProtectionCommand(ctx context.Context, env cliEnv) error {
	report, err := RunProtection(ctx, env.sim, env.st)
	if err != nil {
		return fmt.Errorf("lịch sử bảo vệ: %w", err)
	}
	// Một dòng key=value để script đọc agent_id và queue_epoch, rồi tự tính
	// event_id của từng bản ghi.
	_, err = fmt.Fprintf(env.stdout, "protection agent_id=%s queue_epoch=%x alert_acked=%d scan_acked=%d\n",
		report.AgentID, report.QueueEpoch, report.AlertAckedSeq, report.ScanAckedSeq)
	return err
}
