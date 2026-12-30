package agentsim

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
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
	// SupportsUninstallCode: khai biết kiểm mã gỡ (Hello.uninstall_code_version); tắt để đóng vai Agent cuối Đợt 3, khi đó
	// server không cấp mã và không giao bí mật giữa phiên. SupportsUninstallSecret tắt thì phần này cũng tắt theo.
	SupportsUninstallCode bool `env:"EDR_AGENT_SIM_SUPPORTS_UNINSTALL_CODE" envDefault:"true"`
	// UninstallCode: mã gỡ cho lệnh uninstall. Đọc từ biến môi trường như token; rỗng thì lệnh đọc mã từ stdin.
	UninstallCode string `env:"EDR_AGENT_SIM_UNINSTALL_CODE"`
	// ClockOffset: đồng hồ của Máy lệch bao nhiêu, ví dụ "-120h" là Máy bị lùi năm ngày. Chỉ ảnh hưởng việc xét hạn mã gỡ
	// và giờ ghi trong tin gỡ.
	ClockOffset time.Duration `env:"EDR_AGENT_SIM_CLOCK_OFFSET"`
	// Version: phiên bản Agent của bộ cài, tức của ngăn chương trình đầu tiên. Máy đã có ngăn thì không dùng tới: phiên bản
	// đọc từ ngăn đang chạy. Dạng a.b.c.
	Version string `env:"EDR_AGENT_SIM_VERSION" envDefault:"1.0.0"`
	// SupportsUpgrade: lệnh session khai nhận mục phiên bản Agent và tự nâng cấp; tắt để đóng vai Agent bản cũ, mà trang Máy ghi
	// "Agent chưa hỗ trợ". Cần cả Commands và Policy khác off; thiếu thì phần này cũng tắt theo.
	SupportsUpgrade bool `env:"EDR_AGENT_SIM_SUPPORTS_UPGRADE" envDefault:"true"`
	// SupportsContent: lệnh session nhận và nạp bộ nhận diện mã độc; tắt để đóng vai Agent bản cũ, như SupportsUpgrade.
	SupportsContent bool `env:"EDR_AGENT_SIM_SUPPORTS_CONTENT" envDefault:"true"`
	// ContentLoadTime: công cụ quét giả nạp một bộ nhận diện trong bao lâu.
	ContentLoadTime time.Duration `env:"EDR_AGENT_SIM_CONTENT_LOAD_TIME" envDefault:"1s"`
	// TrialPeriod: bản vừa cài phải ở trong phiên bao lâu thì mới được chốt. Mặc định 10 phút như Agent thật; lab rút ngắn để
	// không chờ. Phải dương.
	TrialPeriod time.Duration `env:"EDR_AGENT_SIM_TRIAL_PERIOD" envDefault:"10m"`
	// Seed: hạt giống sinh bản ghi của kịch bản KT-05 và mã băm tệp của run-file;
	// cùng seed cho cùng dữ liệu (spec Phase 0).
	Seed uint64 `env:"EDR_AGENT_SIM_SEED" envDefault:"5"`
	// PackageKind, PackageVersion: gói lệnh fetch-package tải, như server giao cho Agent:
	// loại "agent" (phần mềm Agent) hoặc "content" (bộ nhận diện), và phiên bản như
	// "1.1.0". Phiên bản không có mặc định vì kho chỉ có gói người vận hành đã nhập.
	PackageKind    string `env:"EDR_AGENT_SIM_PACKAGE_KIND" envDefault:"agent"`
	PackageVersion string `env:"EDR_AGENT_SIM_PACKAGE_VERSION"`
	// PackageKeysDir: thư mục khoá công khai kiểm chữ ký số của gói, mỗi loại gói một thư
	// mục con; cho lệnh fetch-package, việc tự nâng cấp và bộ nhận diện. Đóng vai khoá có sẵn trong bộ cài Agent; lab gắn cùng thư mục với Update
	// Service.
	PackageKeysDir string `env:"EDR_AGENT_SIM_PACKAGE_KEYS_DIR" envDefault:"/etc/edr/package-keys"`
	// DownloadDir: thư mục lưu gói tải về, cạnh tệp trạng thái trong lab. Gói nằm ở
	// <loại>/<phiên bản>/, tệp đang tải dở cũng ở đó để lần chạy sau tải tiếp.
	DownloadDir string `env:"EDR_AGENT_SIM_DOWNLOAD_DIR" envDefault:"/var/lib/edr-agent-sim/downloads"`
	// DeliverTimeout: hạn của phần gửi trong lệnh kt05 và phần tải trong lệnh
	// fetch-package. Cả hai theo lịch thử lại Q34 như Agent thật; không có hạn
	// thì Gateway hỏng hẳn làm lệnh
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
	// PolicyFail: vai lỗi của từng mục khi lệnh session nhận policy, ví dụ
	// "app_blocks:engine,file_exceptions:storage" (PolicyFailures). Mục không có
	// tên thì theo Policy.
	PolicyFail PolicyFailures `env:"EDR_AGENT_SIM_POLICY_FAIL"`
	// Files: vai của lệnh session về tệp, một trong các hằng FileMode. Cần cả
	// Commands và Policy; một trong hai là off thì máy cũng như off ở đây.
	Files FileMode `env:"EDR_AGENT_SIM_FILES" envDefault:"on"`
	// FilesCrashAt: lệnh session thoát mã 3 ngay ở mốc này của việc cách ly hay
	// khôi phục (FileStep), như Agent bị giết. Rỗng thì không.
	FilesCrashAt FileStep `env:"EDR_AGENT_SIM_FILES_CRASH_AT"`
	// FilePath: tệp hoặc thư mục mà các lệnh disk-put, disk-link, disk-remove,
	// open-file và run-program làm việc với, dạng `C:\KeToan\bin\hoadon.dll`.
	FilePath string `env:"EDR_AGENT_SIM_FILE_PATH"`
	// FileContent, FileDetection, FileOwner, FileACL, FileLocked: tệp mà disk-put
	// đặt (xem DiskFile). Hai Máy đặt cùng FileContent và FileDetection thì có tệp
	// cùng mã băm.
	FileContent   string `env:"EDR_AGENT_SIM_FILE_CONTENT"`
	FileDetection string `env:"EDR_AGENT_SIM_FILE_DETECTION"`
	FileOwner     string `env:"EDR_AGENT_SIM_FILE_OWNER"`
	FileACL       string `env:"EDR_AGENT_SIM_FILE_ACL"`
	FileLocked    bool   `env:"EDR_AGENT_SIM_FILE_LOCKED"`
	// LinkTarget: đích của liên kết mà disk-link tạo.
	LinkTarget string `env:"EDR_AGENT_SIM_LINK_TARGET"`
	// RunTimes: số lần run-program chạy chương trình, liền nhau. Phải dương.
	RunTimes int `env:"EDR_AGENT_SIM_RUN_TIMES" envDefault:"1"`
	// Protection, ProtectionReason, ProtectionDetail: lệnh protection-set đặt lớp bảo vệ của Máy (on, off, error, omit), lý do
	// (turned_off, service_stopped, engine, no_content, driver hoặc rỗng) và lời giải thích.
	Protection       ProtectionMode `env:"EDR_AGENT_SIM_PROTECTION" envDefault:"on"`
	ProtectionReason string         `env:"EDR_AGENT_SIM_PROTECTION_REASON"`
	ProtectionDetail string         `env:"EDR_AGENT_SIM_PROTECTION_DETAIL"`
	// ProtectionWrong: lệnh protection-stop, protection-sleep, protection-wake đóng vai Agent làm sai Đ22.
	ProtectionWrong bool `env:"EDR_AGENT_SIM_PROTECTION_WRONG"`
	// StatusEvery: chu kỳ Status của lệnh session. Mặc định 1 phút như Agent thật; lab rút ngắn để không chờ. Phải dương.
	StatusEvery time.Duration `env:"EDR_AGENT_SIM_STATUS_EVERY" envDefault:"1m"`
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
	// cmdPolicyLists: in ba danh sách policy về tệp đang lưu trên đĩa.
	cmdPolicyLists = "policy-lists"
	// cmdDiskPut, cmdDiskLink, cmdDiskRemove, cmdDiskList: sửa và xem đĩa giả.
	cmdDiskPut    = "disk-put"
	cmdDiskLink   = "disk-link"
	cmdDiskRemove = "disk-remove"
	cmdDiskList   = "disk-list"
	// cmdQuarantineList: in sổ cách ly.
	cmdQuarantineList = "quarantine-list"
	// cmdOpenFile, cmdRunProgram: mở hoặc chạy một tệp qua lệnh session đang chạy.
	cmdOpenFile   = "open-file"
	cmdRunProgram = "run-program"
	// cmdUninstall: gỡ Agent bằng mã gỡ, hoặc gỡ tiếp lần gỡ dở.
	cmdUninstall = "uninstall"
	// cmdReenroll: đăng ký một bản cài mới bằng token trên Máy đã có Agent.
	cmdReenroll = "reenroll"
	// cmdInstallState: in tình trạng bản cài đang lưu trên đĩa, không nối Gateway.
	cmdInstallState = "install-state"
	// cmdUpgradeState: in phiên bản đang chạy và tiến độ nâng cấp trên đĩa, không nối Gateway.
	cmdUpgradeState = "upgrade-state"
	// cmdProtectionSet, cmdProtectionStop, cmdProtectionSleep, cmdProtectionWake: đổi lớp bảo vệ của Máy (protection_layer.go).
	cmdProtectionSet   = "protection-set"
	cmdProtectionStop  = "protection-stop"
	cmdProtectionSleep = "protection-sleep"
	cmdProtectionWake  = "protection-wake"
	// cmdContentState: in bộ nhận diện đang chạy và sổ của nó trên đĩa, không nối Gateway.
	cmdContentState = "content-state"
	// usage là cách dùng lệnh, in khi lệnh con sai.
	usage = "dùng: edr-agent-sim " + cmdEnroll + " | " + cmdKT05 + " | " + cmdSession + " | " + cmdHello + " | " + cmdFetchPackage + " | " + cmdQueueFull +
		" | " + cmdKT05Plan + " | " + cmdNewQueue + " | " + cmdProtection + " | " + cmdCertutil + " | " + cmdRunFile + " | " + cmdPolicyState + " | " + cmdPolicyLists +
		" | " + cmdDiskPut + " | " + cmdDiskLink + " | " + cmdDiskRemove + " | " + cmdDiskList + " | " + cmdQuarantineList +
		" | " + cmdOpenFile + " | " + cmdRunProgram + " | " + cmdProtectionSet + " | " + cmdProtectionStop + " | " + cmdProtectionSleep + " | " + cmdProtectionWake + " | " + cmdUninstall + " | " + cmdReenroll + " | " + cmdInstallState + " | " + cmdUpgradeState + " | " + cmdContentState + " | " + cmdLoadEnroll + " | " + cmdLoad + " | " + cmdLoadReport
)

// cliEnv là những gì mọi lệnh con dùng chung, Main dựng một lần.
type cliEnv struct {
	// cfg: cấu hình đọc từ biến môi trường.
	cfg CLIConfig
	// sim: cấu hình nối Gateway dựng từ cfg (CA đã đọc).
	sim Config
	// first: phiên bản của bộ cài (EDR_AGENT_SIM_VERSION), đã kiểm khuôn.
	first packagecontract.Version
	// st: trạng thái của máy giả lập (định danh, hàng đợi), do withState mở và đóng.
	st *State
	// stdout: nơi in một dòng kết quả.
	stdout io.Writer
	// stdin: chỗ lệnh uninstall đọc mã khi biến môi trường không có.
	stdin io.Reader
}

// withState mở tệp trạng thái, chạy run với env.st trỏ tới nó, rồi đóng.
//
// Trả lỗi của run; lỗi khi không mở được tệp hay EDR_AGENT_SIM_QUEUE_LIMIT_BYTES quá lớn.
func (env cliEnv) withState(ctx context.Context, run func(context.Context, cliEnv) error) error {
	st, err := OpenState(ctx, env.cfg.StateFile)
	if err != nil {
		return err
	}
	return env.useState(ctx, st, run)
}

// useState chạy run với env.st là st rồi đóng st. Trả lỗi như withState, trừ lỗi mở tệp.
func (env cliEnv) useState(ctx context.Context, st *State, run func(context.Context, cliEnv) error) error {
	defer func() { _ = st.Close() }() // Mọi lần ghi đã commit; lệnh uninstall đã đóng trước rồi cũng không sao.
	// Trần áp cho mọi lần xếp hàng của lệnh; quá 1 TiB thì báo lỗi cấu hình.
	if err := st.SetQueueLimit(env.cfg.QueueLimitBytes); err != nil {
		return fmt.Errorf("EDR_AGENT_SIM_QUEUE_LIMIT_BYTES: %w", err)
	}
	env.st = st
	return run(ctx, env)
}

// commands ánh xạ tên lệnh con dùng tệp trạng thái đơn sang hàm chạy nó. Main mở tệp trạng thái cho mọi lệnh, trừ session.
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

	cmdPolicyLists:    runPolicyListsCommand,
	cmdDiskPut:        runDiskPutCommand,
	cmdDiskLink:       runDiskLinkCommand,
	cmdDiskRemove:     runDiskRemoveCommand,
	cmdDiskList:       runDiskListCommand,
	cmdQuarantineList: runQuarantineListCommand,
	cmdOpenFile:       runOpenFileCommand,
	cmdRunProgram:     runProgramCommand,

	cmdUninstall:    runUninstallCommand,
	cmdReenroll:     runReenrollCommand,
	cmdInstallState: runInstallStateCommand,
	cmdUpgradeState: runUpgradeStateCommand,

	cmdProtectionSet:   runProtectionSetCommand,
	cmdProtectionStop:  runProtectionStopCommand,
	cmdProtectionSleep: runProtectionStopCommand, // Ngủ xử như dừng (LLD 9.4 Đ22).
	cmdProtectionWake:  runProtectionWakeCommand,

	cmdContentState: runContentStateCommand,
}

// Main chạy lệnh edr-agent-sim. Lệnh con:
//
//	enroll   đăng ký nếu chưa đăng ký, rồi in agent_id. Chạy lại thì dùng
//	         định danh đã lưu, không Enroll nữa. Bản cài đã kết thúc (bị huỷ
//	         đăng ký, bị thu hồi) mà có token thì đăng ký một bản cài mới.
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
//	         đăng ký nếu chưa, tải gói EDR_AGENT_SIM_PACKAGE_KIND /
//	         EDR_AGENT_SIM_PACKAGE_VERSION về EDR_AGENT_SIM_DOWNLOAD_DIR, kiểm
//	         chữ ký số bằng khoá trong EDR_AGENT_SIM_PACKAGE_KEYS_DIR và mã băm
//	         từng tệp (06.20 mục 4.3). Đứt thì tải tiếp tới khi hết
//	         EDR_AGENT_SIM_DELIVER_TIMEOUT; lần chạy sau cũng tải tiếp.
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
//	policy-lists, disk-put, disk-link, disk-remove, disk-list,
//	quarantine-list, open-file, run-program
//	         đĩa giả và khu cách ly của Máy; xem "Tệp, cách ly và chặn ứng
//	         dụng" dưới đây. Không nối Gateway.
//	uninstall, reenroll, install-state
//	         gỡ bằng mã, đăng ký lại và xem tình trạng bản cài; xem "Gỡ và
//	         đăng ký lại" dưới đây.
//	protection-set, protection-stop, protection-sleep, protection-wake
//	         đổi lớp bảo vệ của Máy; xem "Lớp bảo vệ" dưới đây. Không nối Gateway.
//	upgrade-state
//	         in phiên bản đang chạy và tiến độ nâng cấp trên đĩa (UpgradeState)
//	         thành một dòng JSON; xem "Nâng cấp" dưới đây. Chạy được cả khi
//	         lệnh session đang chạy.
//	content-state
//	         in bộ nhận diện đang chạy và sổ của nó trên đĩa (ContentState)
//	         thành một dòng JSON; xem "Bộ nhận diện" dưới đây. Chạy được cả
//	         khi lệnh session đang chạy.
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
// Lịch tới kỳ nhanh trong lab, không đổi hợp đồng, bằng một trong hai cách.
//
// Cách một: đặt lịch vào phút kế tiếp. Container lab chạy giờ UTC và Agent bắt
// đầu quét đúng đầu phút, nên chỉ phải chờ dưới hai phút. Giờ hẹn phải ở sau
// lúc Agent nhận lịch, vì kỳ đã qua thì không quét bù (Đ14).
//
// Cách hai: lịch đã đặt sẵn, ví dụ 12:30 hằng ngày, và Agent đã nhận. Dừng Agent
// rồi mở lại với múi giờ làm giờ địa phương thành 12:29:50 ngày mai; mười giây
// sau là tới kỳ:
//
//	now=$(date -u +%s)
//	tz=$(((now / 86400 + 1) * 86400 + 12 * 3600 + 30 * 60 - 10 - now))s
//	scripts/compose.sh run --rm -e EDR_AGENT_SIM_TIMEZONE="$tz" agent-sim session
//
// EDR_AGENT_SIM_SCAN_DURATION kéo dài lần quét, để kịp gửi lệnh vào lúc lịch
// đang chạy hay dừng Agent giữa lúc quét.
//
// EDR_AGENT_SIM_POLICY_FAIL làm riêng từng mục lỗi, ví dụ "app_blocks:engine";
// tên mục là scan_schedule, scan_exclusions, app_blocks, file_exceptions,
// agent_version, lý do là storage, engine, invalid_content.
//
// # Tệp, cách ly và chặn ứng dụng (LLD 9.4)
//
// Máy giả lập có một đĩa giả nằm trong tệp trạng thái. Đĩa trống thì lần quét báo
// số liệu cố định (48.213 tệp, 1 phát hiện LabScanDetection). Đã có tệp thì mỗi lần
// quét kiểm từng tệp, cách ly tệp có EDR_AGENT_SIM_FILE_DETECTION, và báo số phát hiện
// thật.
//
// Các lệnh dưới đây chạy được cả khi lệnh session đang chạy trên cùng tệp trạng thái,
// và in JSON, mỗi kết quả một dòng:
//
//	disk-put         đặt hoặc ghi đè tệp EDR_AGENT_SIM_FILE_PATH với
//	                 EDR_AGENT_SIM_FILE_CONTENT, _DETECTION, _OWNER, _ACL, _LOCKED
//	disk-link        thay EDR_AGENT_SIM_FILE_PATH (và mọi thứ trong nó) bằng một
//	                 liên kết tới EDR_AGENT_SIM_LINK_TARGET
//	disk-remove      xoá EDR_AGENT_SIM_FILE_PATH, cùng mọi thứ bên trong
//	disk-list        liệt kê đĩa giả (mảng DiskEntry)
//	quarantine-list  liệt kê sổ cách ly (mảng QuarantinedFile)
//	policy-lists     ba danh sách đang dùng (PolicyList theo tên mục)
//	open-file        mở EDR_AGENT_SIM_FILE_PATH để đọc (FileAccess)
//	run-program      chạy EDR_AGENT_SIM_FILE_PATH, EDR_AGENT_SIM_RUN_TIMES lần
//
// open-file và run-program cần một lệnh session đang chạy: nó đếm số lần thử trong
// phút của chặn ứng dụng, nên chính nó phải làm. Quá 30 giây không ai trả lời thì lệnh
// lỗi.
//
// EDR_AGENT_SIM_FILES chọn vai của lệnh session: on (mặc định), off (Agent Đợt 2) hoặc
// fail-restore (mọi lần khôi phục báo Lỗi, lý do storage).
// EDR_AGENT_SIM_FILES_CRASH_AT dừng tiến trình với mã 3 ở một mốc, ví dụ
// isolate-moved hay restore-renamed (hằng FileStep); chạy lại không đặt biến này để
// xem Agent làm tiếp.
//
// # Lớp bảo vệ (LLD 9.4 mục 21.1)
//
// Mỗi Status của Máy giả lập mang lớp bảo vệ: công cụ quét và phần chặn đang bật, bị tắt hay lỗi. Lệnh session gửi Status mỗi
// EDR_AGENT_SIM_STATUS_EVERY (mặc định 1m), và ngay khi trạng thái đổi, không dày hơn 10 giây. Các lệnh dưới đây chạy được cả
// khi lệnh session đang chạy trên cùng tệp trạng thái:
//
//	protection-set    đặt EDR_AGENT_SIM_PROTECTION (on, off, error, omit là Agent bản cũ),
//	                  _REASON (turned_off, service_stopped, engine, no_content, driver) và _DETAIL
//	protection-stop   Windows bắt đầu tắt, hoặc Agent được yêu cầu dừng: công cụ quét dừng mà Status
//	                  còn mang trạng thái trước đó trong 5 phút
//	protection-sleep  Windows sắp ngủ: như protection-stop
//	protection-wake   Máy vừa thức dậy: Status để trống trường này tới khi công cụ quét chạy, 30 giây
//
// EDR_AGENT_SIM_PROTECTION_WRONG=true làm ba lệnh sau đóng vai Agent làm sai Đ22: báo "bị tắt" ngay lúc dừng, và báo "lỗi"
// trong lúc công cụ quét chưa kịp chạy. Lệnh session khởi động lại thì công cụ quét chạy lại, ở trạng thái đã đặt.
//
// # Gỡ và đăng ký lại (LLD 9.7)
//
//	uninstall      kiểm mã gỡ rồi gỡ Agent. Mã ở EDR_AGENT_SIM_UNINSTALL_CODE,
//	               hoặc ở stdin, mỗi dòng một mã:
//	               printf '%s\n' "$code" | scripts/compose.sh run --rm -T agent-sim uninstall
//	               Mã bị từ chối thì in một câu tiếng Việt và thoát mã 1. Gõ sai
//	               năm lần liên tiếp thì khoá 15 phút; mỗi lần chạy lệnh là một
//	               lần Agent khởi động nên khoá lại từ đầu.
//	reenroll       đăng ký bản cài mới bằng EDR_AGENT_SIM_ENROLL_TOKEN trên Máy
//	               đã có Agent, kể cả khi server không nhận ra Agent đó. Danh
//	               tính và hàng đợi cũ chỉ mất sau khi đã có chứng chỉ mới.
//	install-state  in tình trạng bản cài (InstallState), gồm các phiên bản bí
//	               mật đang giữ, thành một dòng JSON.
//
// EDR_AGENT_SIM_CLOCK_OFFSET cho Máy chạy lệch giờ, ví dụ "-120h" để dùng lại mã đã hết
// hạn. EDR_AGENT_SIM_SUPPORTS_UNINSTALL_CODE=false đóng vai Agent cuối Đợt 3.
//
// Lệnh session đang chạy trên cùng tệp trạng thái thì tự dừng khi thấy dấu "đang gỡ", in
// "session stopped reason=uninstalling" và thoát mã 0; lệnh uninstall chờ nó dừng. Lần gỡ
// bị ngắt giữa chừng thì lệnh session hoặc uninstall kế tiếp gỡ tiếp, không hỏi mã; mọi
// lệnh cần nối Gateway khác báo lỗi. Gỡ xong thì tệp trạng thái mất, kể cả đĩa giả.
//
// # Nâng cấp (LLD 06.21 mục 8)
//
// Chương trình của Agent nằm trong hai ngăn ở thư mục "<tệp trạng thái>-upgrade". Ngăn đầu tiên do bộ cài tạo, mang phiên bản
// EDR_AGENT_SIM_VERSION. Lệnh session nhận đích qua policy, hỏi server, tải gói, kiểm bằng khoá công khai trong
// EDR_AGENT_SIM_PACKAGE_KEYS_DIR, cài vào ngăn trống, rồi khởi động lại trong cùng tiến trình: bỏ mọi thứ trong bộ nhớ và nạp
// lại từ đĩa. Danh tính, hàng đợi và mốc đã Ack nằm ngoài hai ngăn nên giữ nguyên. Các lệnh khác khai phiên bản của ngăn đang
// dùng nhưng không tự nâng cấp.
//
// Mỗi lần chương trình bắt đầu, mỗi lần hỏi server và mỗi lượt tải in một dòng. Tin đang chờ gửi mà Hello kể thay (như bản đã
// lỗi, sau khi khởi động lại) cũng in một dòng upgrade, với answer=none:
//
//	program version=1.0.0 slot=a trial=false
//	upgrade version=1.1.0 state=waiting|downloading|restarting|failed|held failure=none|package_invalid|storage|install|start answer=proceed|refused|none detail="…"
//	upgrade-download version=1.1.0 downloaded=<byte> resumed=<byte> err="…"
//
// Bản vừa cài chạy thử: ở trong phiên đủ EDR_AGENT_SIM_TRIAL_PERIOD (mặc định 10m) và nhận được đích thì mới được chốt; có dấu
// hiệu hỏng thì lệnh session tự quay về ngăn cũ và báo server. Các mốc khác của lần chạy thử không đổi được.
//
// Gói lab mang tệp behavior.json {"behavior":"…"} để đóng vai một bản hỏng: ok (mặc định), crash, hang, late_crash, silent,
// late_silent, no_upgrade (programBehavior). Bản crash và late_crash làm lệnh session thoát mã 3; bật lại là việc của phía gọi,
// như Windows bật lại dịch vụ, và lần bật thứ tư thì chạy bản cũ.
//
// # Bộ nhận diện (LLD 06.20 mục 24)
//
// Các gói và sổ nằm trong thư mục "<tệp trạng thái>-content". Lệnh session nhận bản được giao qua policy, tải các tệp đã đổi, xin
// phép server rồi nạp; tự về bản trước khi bản đang chạy bị rút hay làm Agent chết ba lần. Mỗi việc in một dòng; version rỗng ở
// content-running là không còn bản nào:
//
//	content-download version=1.1.0 files=<số tệp phải tải> downloaded=<byte> resumed=<byte> err="…"
//	content-ask version=1.1.0 answer=proceed|refused|none no_usable=false
//	content-running version=1.1.0
//	content-failed version=1.1.0 failure=storage|package_invalid|engine|crash detail="…"
//	content-crashed version=1.1.0
//
// Gói lab mang behavior.json để đóng vai bản hỏng: ok (mặc định), engine, hang, crash, early_crash, late_crash, crash_once, silent,
// silent_early, quarantine:N (contentBehavior). Agent chết vì bộ nhận diện thì lệnh tự chạy lại chương trình sau vài giây, không
// thoát.
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - args:   os.Args[1:].
//   - stdout: nơi in kết quả, một dòng để script đọc được:
//     "enrolled agent_id=…" hoặc "reused agent_id=…" (enroll, reenroll);
//     "uninstalled agent_id=… report=acked|session-ended|timed-out|…"
//     (uninstall, và session khi gỡ tiếp; giá trị là UninstallOutcome), hoặc
//     "not-installed" khi Máy không có Agent nào (uninstall);
//     "kt05 agent_id=… batches=… acked=… acked_seq=…" (kt05);
//     "session agent_id=… acked=… acked_seq=…" (session, rồi vẫn chạy tiếp và
//     in thêm các dòng policy, schedule, program, upgrade, content ở trên);
//     "policy-state section=scan_schedule digest=… mode=… days=… time=… day=…
//     starts=… done=…", hoặc "policy-state none" khi chưa nhận bản nào
//     (policy-state);
//     "hello agent_id=… telemetry=…" (hello);
//     "package kind=… version=… content=… files=… bytes=… downloaded=…
//     resumed=… dir=…" khi gói đã đủ và đúng (fetch-package);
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
//     pages=… policies=…" (load);
//     nội dung report.md nhiều dòng (load-report).
//
// Trả lỗi khi lệnh con sai; cấu hình sai, gồm EDR_AGENT_SIM_DELIVER_TIMEOUT,
// EDR_AGENT_SIM_QUEUE_LIMIT_BYTES hay EDR_AGENT_SIM_PLAN_UNTIL không dương,
// EDR_AGENT_SIM_TRIAL_PERIOD không dương, EDR_AGENT_SIM_VERSION sai dạng, hoặc biến của chế độ tải sai
// (LoadConfig.validate); CA, tệp trạng thái hay ngăn chương trình đọc không
// được; Enroll thất bại; với kt05, kt05-plan, queue-full,
// new-queue, protection, certutil khi phiên hay lô thất bại; với fetch-package khi cấu
// hình gói sai, không có khoá công khai, hay gói bị từ chối hoặc tải lỗi (xem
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
	run := commands[args[0]]
	if run == nil {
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
	if cfg.TrialPeriod <= 0 { // 0 mà hiểu là mặc định thì người chạy tưởng đã tắt được lần chạy thử.
		return fmt.Errorf("EDR_AGENT_SIM_TRIAL_PERIOD = %s, phải dương", cfg.TrialPeriod)
	}
	if cfg.ScanDuration < 0 { // 0 là quét xong ngay, dùng khi đo thời gian.
		return fmt.Errorf("EDR_AGENT_SIM_SCAN_DURATION = %s, không được âm", cfg.ScanDuration)
	}
	if cfg.Commands == CommandsOff && cfg.Policy != PolicyOn && cfg.Policy != PolicyOff {
		return fmt.Errorf("EDR_AGENT_SIM_POLICY = %s cần EDR_AGENT_SIM_COMMANDS khác off: Agent bản cũ không nhận policy", cfg.Policy)
	}
	// Agent không nhận policy thì cũng không có danh sách ngoại lệ, nên không có phần về tệp. Vai mặc định khi đó âm
	// thầm thành off; vai người chạy cố ý đặt thì báo lỗi.
	noPolicy := cfg.Commands == CommandsOff || cfg.Policy == PolicyOff
	if noPolicy && len(cfg.PolicyFail) > 0 {
		return errors.New("EDR_AGENT_SIM_POLICY_FAIL cần Agent nhận policy: EDR_AGENT_SIM_COMMANDS và EDR_AGENT_SIM_POLICY khác off")
	}
	if noPolicy && cfg.Files != FilesOn && cfg.Files != FilesOff {
		return fmt.Errorf("EDR_AGENT_SIM_FILES = %s cần EDR_AGENT_SIM_COMMANDS và EDR_AGENT_SIM_POLICY khác off", cfg.Files)
	}
	if (noPolicy || cfg.Files == FilesOff) && cfg.FilesCrashAt != "" {
		return fmt.Errorf("EDR_AGENT_SIM_FILES_CRASH_AT = %s cần Agent có khu cách ly: EDR_AGENT_SIM_FILES khác off", cfg.FilesCrashAt)
	}
	if cfg.ContentLoadTime < 0 { // 0 là nạp xong ngay.
		return fmt.Errorf("EDR_AGENT_SIM_CONTENT_LOAD_TIME = %s, không được âm", cfg.ContentLoadTime)
	}
	if cfg.RunTimes <= 0 {
		return fmt.Errorf("EDR_AGENT_SIM_RUN_TIMES = %d, phải dương", cfg.RunTimes)
	}
	if cfg.StatusEvery <= 0 { // 0 mà hiểu là mặc định thì người chạy tưởng đã tắt được Status.
		return fmt.Errorf("EDR_AGENT_SIM_STATUS_EVERY = %s, phải dương", cfg.StatusEvery)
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
	first, err := packagecontract.ParseVersion(cfg.Version)
	if err != nil {
		return fmt.Errorf("EDR_AGENT_SIM_VERSION: %w", err)
	}
	if cfg.ProxyURL != "" {
		// Báo cấu hình sai trước khi mở tệp trạng thái hoặc kết nối.
		if _, err := httpProxyAddr(cfg.ProxyURL); err != nil {
			return err
		}
	}
	if args[0] == cmdUninstall {
		if gone, err := removeLeftovers(cfg.StateFile); err != nil {
			return err
		} else if gone {
			_, err := fmt.Fprintln(stdout, "not-installed")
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
	env := cliEnv{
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
			SupportsUninstallCode:   cfg.SupportsUninstallCode,
			ClockOffset:             cfg.ClockOffset,
			TrialPeriod:             cfg.TrialPeriod,    // Chỉ lệnh session dùng.
			StatusEvery:             cfg.StatusEvery,    // Chỉ lệnh session dùng.
			DeliverTimeout:          cfg.DeliverTimeout, // Lệnh kt05 không treo khi Gateway hỏng hẳn.
		},
		first:  first,
		stdout: stdout,
		stdin:  os.Stdin,
	}
	if cfg.SupportsContent {
		env.sim.Content = &ContentSupport{} // Để mọi lệnh có đăng ký đều ghi lại server đã cấp danh tính; lệnh session đặt lại đủ trường.
	}
	if args[0] == cmdSession {
		return run(ctx, env) // Tự mở tệp trạng thái: mỗi lần nâng cấp là một lần nạp lại từ đĩa.
	}
	installed, err := InstalledVersion(cfg.StateFile, first)
	if err != nil {
		if args[0] != cmdUninstall {
			return err
		}
		installed = first // Máy có ngăn hỏng vẫn phải gỡ được.
	}
	env.sim.Version = installed.String()
	return env.withState(ctx, run)
}

// sessionReplyTimeout: hạn chờ trả lời của lệnh session. Lệnh giữ phiên lâu
// dài nên không có hạn thì mạng đứt im lặng làm nó chờ Ack mãi. Bằng mặc định
// của chế độ tải: lâu hơn nhiều so với một Ack bình thường.
const sessionReplyTimeout = 30 * time.Second

// runSessionCommand là lệnh con session: chạy chương trình trong ngăn đang dùng, và chạy lại từ đầu sau mỗi lần nâng cấp
// (RunPrograms). Khác các lệnh khác, env.st là nil: mỗi chương trình tự mở tệp trạng thái, như một tiến trình mới.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - env: cấu hình và stdout do Main dựng.
//
// Trả lỗi như runSessionProgram, và lỗi của bộ khởi động.
func runSessionCommand(ctx context.Context, env cliEnv) error {
	return RunPrograms(ctx, env.cfg.StateFile, env.first, func(ctx context.Context, program *Program) error {
		st, err := program.OpenState(ctx, env.cfg.StateFile)
		if err != nil {
			return program.HoldUnreadable(ctx, env.sim, err)
		}
		return env.useState(ctx, st, func(ctx context.Context, env cliEnv) error { return runSessionProgram(ctx, env, program) })
	})
}

// runSessionProgram giữ phiên lâu dài (Program.Hold) để Console quan sát kết
// nối. In một dòng sau khi gửi hết phần hàng đợi có sẵn, rồi tiếp tục giữ phiên
// và nối lại khi mất kết nối.
//
// Tham số:
//   - ctx:     huỷ khi nhận tín hiệu dừng.
//   - env:     cấu hình, trạng thái và stdout.
//   - program: chương trình trong ngăn đang dùng.
//
// Máy đang gỡ Agent dở thì lệnh chỉ làm một việc là gỡ nốt, không hỏi mã. Lệnh
// uninstall bắt đầu trong lúc phiên đang chạy thì phiên tự dừng để nhường.
//
// Trả nil khi được yêu cầu dừng hoặc khi nhường cho lệnh uninstall; lỗi đăng ký,
// lỗi in kết quả, lỗi của lần gỡ nốt, lý do Gateway đóng phiên mà Agent không
// được nối lại, ErrRestartToUpgrade, hoặc ErrProgramDied.
func runSessionProgram(ctx context.Context, env cliEnv, program *Program) error {
	env.sim.Version = program.Version.String()
	id, _, err := EnsureEnrolled(ctx, env.sim, env.st)
	if errors.Is(err, ErrUninstalling) {
		u, err := NewUninstaller(ctx, env.sim, env.st)
		if err != nil {
			return err
		}
		return finishUninstall(ctx, env, u)
	}
	if err != nil {
		return err
	}
	// Dòng session in từ vòng gửi, các dòng khác in từ những goroutine khác.
	out := &lineWriter{w: env.stdout}
	if _, err := fmt.Fprintf(out, "program version=%s slot=%s trial=%t\n", program.Version, program.Slot(), program.OnTrial()); err != nil {
		return err
	}
	cfg := env.sim
	cfg.Content = nil
	cfg.ReplyTimeout = sessionReplyTimeout
	cfg.Commands = SimulatedScan(env.cfg.Commands, env.cfg.ScanDuration, cfg.clock(), env.st)
	crash := func() { os.Exit(crashExitCode) } // Thoát thẳng, không dọn gì: đúng như tiến trình bị giết.
	if cfg.Commands != nil {
		cfg.Policy = SimulatedPolicy(env.cfg.Policy, env.cfg.Timezone.location(), out, crash)
	}
	if cfg.Policy != nil {
		env.cfg.PolicyFail.apply(cfg.Policy)
		cfg.Files = SimulatedFiles(env.cfg.Files, env.cfg.FilesCrashAt, crash)
		cfg.Upgrade = env.upgradeSupport(ctx, program, out)
		cfg.Content = env.contentSupport(ctx, out)
	}
	err = program.Hold(ctx, cfg, id, env.st, func(r DeliverReport) error {
		_, err := fmt.Fprintf(out, "session agent_id=%s acked=%d acked_seq=%d\n", id.AgentID, r.Flush.Acked, r.Flush.AckedSeq)
		return err
	})
	if errors.Is(err, ErrUninstalling) {
		_, err = fmt.Fprintln(out, "session stopped reason=uninstalling")
	}
	return err
}

// ExitCode đổi kết quả của Main thành mã thoát của lệnh: 0 khi xong, crashExitCode khi chương trình trong ngăn tự tắt, 1 với mọi
// lỗi khác.
func ExitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrProgramDied):
		return crashExitCode
	default:
		return 1
	}
}

// crashExitCode là mã thoát của các vai chết giữa chừng (áp policy, cách ly, khôi
// phục, gói cập nhật tự tắt), để script phân biệt với lỗi thường (mã 1).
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
		return rememberEnd(ctx, env.st, id.AgentID, err)
	}
	defer session.Close()
	acked, ok := ReceivedOf(session.Hello, uplinkv1.Stream_STREAM_TELEMETRY)
	if !ok {
		return errors.New("HelloResult thiếu mốc telemetry")
	}
	_, err = fmt.Fprintf(env.stdout, "hello agent_id=%s telemetry=%d\n", id.AgentID, acked)
	return err
}

// runEnroll là lệnh con enroll: đăng ký nếu chưa, in agent_id. Bản cài đã kết
// thúc mà có token thì đăng ký lại, như người ở Máy chạy lại bộ cài (LLD 9.7 mục
// 3.4).
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - env: cấu hình, trạng thái và stdout do Main dựng.
//
// Trả lỗi khi Enroll thất bại hay in không được.
func runEnroll(ctx context.Context, env cliEnv) error {
	id, enrolled, err := EnsureEnrolled(ctx, env.sim, env.st)
	if env.sim.Token != "" && (errors.Is(err, ErrUnenrolled) || errors.Is(err, ErrCertRevoked)) {
		return runReenrollCommand(ctx, env)
	}
	if err != nil {
		return err
	}
	if enrolled {
		return printEnrolled(env.stdout, id)
	}
	_, err = fmt.Fprintf(env.stdout, "reused agent_id=%s\n", id.AgentID)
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

// runFetchPackage là lệnh con fetch-package: đăng ký nếu chưa, tải và kiểm gói
// đã cấu hình, tải tiếp nếu bị đứt.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng; phần đã tải còn lại cho lần sau.
//   - env: cấu hình (gói, khoá công khai, thư mục tải), trạng thái và stdout do
//     Main dựng.
//
// Trả lỗi khi cấu hình gói sai, không có khoá nào cho loại gói, Enroll thất bại,
// DownloadPackage lỗi hay hết DeliverTimeout, hoặc in không được. Bản cài đã bị
// thu hồi chứng chỉ thì được dọn trước khi trả (rememberEnd).
func runFetchPackage(ctx context.Context, env cliEnv) error {
	// Báo cấu hình sai trước khi Enroll tiêu một lượt của token.
	req, err := packageRequest(env.cfg)
	if err != nil {
		return err
	}
	id, _, err := EnsureEnrolled(ctx, env.sim, env.st)
	if err != nil {
		return err
	}
	// Tính từ sau Enroll, vốn có thể chờ duyệt lâu.
	downloadCtx, cancel := context.WithTimeout(ctx, env.cfg.DeliverTimeout)
	defer cancel()
	got, err := DownloadPackage(downloadCtx, env.sim, id, req)
	if err != nil {
		return rememberEnd(ctx, env.st, id.AgentID, err)
	}
	manifest := got.Package.Manifest
	_, err = fmt.Fprintf(env.stdout, "package kind=%s version=%s content=%x files=%d bytes=%d downloaded=%d resumed=%d dir=%s\n",
		manifest.Kind, manifest.Version, got.Package.Header.ContentID(), len(manifest.Files), manifest.ContentSize(),
		got.Downloaded, got.Resumed, req.Dir)
	return err
}

// packageRequest đổi cấu hình của lệnh fetch-package thành yêu cầu tải.
//
// cfg: cấu hình đọc từ biến môi trường.
//
// Trả lỗi khi loại gói không tải được từ Gateway, phiên bản thiếu hay sai dạng, không
// đọc được thư mục khoá, hoặc không có khoá nào tin được cho loại gói đó: thiếu khoá thì
// mọi gói đều bị từ chối vì chữ ký số, và người chạy không biết lỗi ở máy mình.
func packageRequest(cfg CLIConfig) (PackageRequest, error) {
	kind := packagecontract.Kind(cfg.PackageKind)
	if !slices.Contains(packagecontract.ServedKinds(), kind) {
		return PackageRequest{}, fmt.Errorf("EDR_AGENT_SIM_PACKAGE_KIND = %q, phải là một trong %v", cfg.PackageKind, packagecontract.ServedKinds())
	}
	version, err := packagecontract.ParseVersion(cfg.PackageVersion)
	if err != nil {
		return PackageRequest{}, fmt.Errorf("EDR_AGENT_SIM_PACKAGE_VERSION: %w", err)
	}
	keys, err := packagecontract.LoadTrustedKeys(cfg.PackageKeysDir)
	if err != nil {
		return PackageRequest{}, fmt.Errorf("EDR_AGENT_SIM_PACKAGE_KEYS_DIR: %w", err)
	}
	if len(keys.For(kind)) == 0 {
		return PackageRequest{}, fmt.Errorf("%s không có khoá công khai nào dùng được cho gói loại %s (tệp bị bỏ qua: %v)",
			cfg.PackageKeysDir, kind, keys.Ignored())
	}
	return PackageRequest{
		Kind: kind, Version: version, Keys: keys,
		Dir: filepath.Join(cfg.DownloadDir, string(kind), version.String()), // Hai đoạn sau đã kiểm nên không thoát ra ngoài.
	}, nil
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
	id, _, err := env.st.loadIdentity(ctx, currentInstall)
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
