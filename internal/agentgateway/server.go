package agentgateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// maxFrameReadBytes là trần đọc một message gRPC của cổng agent: 1 MiB, gấp
// đôi trần hợp đồng uplinkcontract.MaxFrameBytes. Gateway chỉ gửi được
// SessionClosed PROTOCOL_ERROR cho frame đã đọc xong, vì grpc-go tự ghi
// status và kết thúc stream khi RecvMsg lỗi; khoảng giữa hai trần để frame
// quá trần hợp đồng nhận đúng lý do đóng (errFrameTooLarge). Frame dài hơn
// số này nhận status RESOURCE_EXHAUSTED. Đề xuất của người viết, chưa chốt.
const maxFrameReadBytes = 2 * uplinkcontract.MaxFrameBytes

// Giới hạn khuôn dạng Gateway kiểm trước khi chuyển Enroll (06.11, "Trình tự
// Enroll" bước 3). Gateway không kiểm token có tồn tại không: việc đó của
// Agent Management.
const (
	// maxCSRBytes: CSR P-384 thật khoảng 400 byte; 4 KiB chặn yêu cầu phình to
	// làm tốn CPU của Agent Management mà không chặn nhầm agent thật.
	maxCSRBytes = 4 << 10
	// unavailableRetryAfter: thời gian chờ tối thiểu báo cho agent khi Agent
	// Management không trả lời (RetryInfo của SERVER_UNAVAILABLE).
	unavailableRetryAfter = 5 * time.Second
	// unavailableRetryAfterMs: unavailableRetryAfter tính bằng mili giây, cho
	// retry_after_ms của phiên (Reject RETRY_LATER, SessionClosed
	// SERVER_UNAVAILABLE và SERVER_SHUTDOWN; 06.1).
	unavailableRetryAfterMs = uint32(unavailableRetryAfter / time.Millisecond)
	// overloadRetryAfterMs: thời gian chờ báo cho agent khi Gateway hết chỗ
	// xử lý lô (Reject RETRY_LATER). 06.1 đòi ít nhất 1 giây; lấy đúng mức
	// tối thiểu vì chỗ trống lại nhanh (một lô chiếm chỗ tối đa bằng hạn giữ
	// chỗ, hạn ghi bus và hạn xác nhận cộng lại), còn lịch Q34 của agent đã
	// tự giãn khi quá tải kéo dài.
	overloadRetryAfterMs = uint32(time.Second / time.Millisecond)
	// receiveHeldRetryAfterMs: thời gian chờ báo cho agent khi lô giao phạm
	// vi chặn sau khôi phục (Reject RETRY_LATER; 06.1 Q50 bước 2). Phạm vi
	// chỉ được thu hẹp khi vận hành chạy đối soát, việc tính bằng phút, nên
	// lấy bằng mức trần 60 giây của lịch thử lại Q34 để Agent không gửi lại
	// liên tục. Đề xuất của người viết, chưa chốt.
	receiveHeldRetryAfterMs = uint32(time.Minute / time.Millisecond)
)

// Options là những gì cổng agent cần để chạy. Run điền từ cấu hình; test
// integration điền trực tiếp.
type Options struct {
	// ServerCertificate: chứng chỉ và khoá của Gateway, do CA nội bộ cấp. Agent
	// kiểm chứng chỉ này bằng CA trong bộ cài.
	ServerCertificate tls.Certificate
	// ClientCAs: CA nội bộ. Chứng chỉ agent nào không do CA này ký thì bị
	// từ chối ngay lúc bắt tay.
	ClientCAs *x509.CertPool
	// AgentManagement: kết nối gRPC nội bộ tới Agent Management.
	AgentManagement grpc.ClientConnInterface
	// EnrollTimeout: hạn chờ Agent Management trả lời Enroll (06.11: 5 giây).
	// Quá hạn thì agent nhận SERVER_UNAVAILABLE thay vì chờ mãi.
	EnrollTimeout time.Duration
	// EnrollTotalPerMinute và EnrollPerIPPerMinute là hai hạn mức độc lập.
	// Giá trị 0 khi dựng server trực tiếp dùng mặc định lab 600 và 60.
	EnrollTotalPerMinute int
	EnrollPerIPPerMinute int
	// HeartbeatInterval: chu kỳ heartbeat báo cho agent trong HelloResult,
	// tối thiểu 1 giây (HelloResult ghi theo giây). Gateway đóng phiên khi
	// missedHeartbeats chu kỳ không nhận frame nào.
	HeartbeatInterval time.Duration
	// AgentManagementTimeout: hạn chờ mỗi lời gọi của phiên tới Agent
	// Management: OpenSession, ReserveUplink, CommitUplink, DeclareGap, đối
	// soát phiên, FetchCommands, FetchPolicy, ReportPolicy, ReportUpgrade,
	// RequestContentLoad và RPC mã gỡ. Quá hạn khi mở phiên thì agent nhận SessionClosed SERVER_UNAVAILABLE; khi
	// giữ chỗ thì lô nhận RETRY_LATER; khi lấy lệnh, lấy policy hay chuyển báo cáo
	// policy thì chỉ ghi log, lần đối chiếu sau hỏi lại; khi chuyển báo cáo nâng cấp
	// hay lời xin nạp bộ nhận diện thì cũng chỉ ghi log, Agent tự hỏi lại.
	AgentManagementTimeout time.Duration
	// InstanceID: ID riêng của tiến trình Gateway, gửi trong OpenSessionRequest
	// để nhận ra tiến trình giữ stream (06.1).
	InstanceID string
	// StatusPublisher phát tin nối, ngắt và giữ giờ quan sát cho bản gộp.
	// Lab tích hợp chỉ kiểm uplink có thể để nil khi không dựng broker.
	StatusPublisher *StatusPublisher
	// SessionChecks giữ sổ của đúng tiến trình và chia sẻ với worker Kafka.
	SessionChecks *SessionChecks
	// Revocations: danh sách thu hồi trong bộ nhớ (NewRevocationList); phía
	// gọi chạy Run của nó. Phiên, tải gói và Enroll mang chứng chỉ tra ở đây.
	Revocations *RevocationList
	// Packages: kho gói mở bằng os.Root (Config.PackageDir), để phục vụ
	// GET /pkg/<loại gói>/{version}/{file}. Phía gọi mở và đóng nó.
	Packages *os.Root
	// RawWriter: bộ ghi envelope lên agent.events.raw (06.1 "Trình tự ghi
	// lô" bước 3). Bắt buộc: thiếu thì Gateway không có chỗ lưu bền lô trước
	// khi Ack, nên NewServer từ chối dựng. Run dùng KafkaBusWriter; test bọc
	// nó để điều khiển thời điểm broker xác nhận. Phía gọi đóng nó.
	RawWriter RawBatchWriter
	// StatusWriter: bộ ghi Status lên agent.status (06.1 việc mở 14, đề
	// xuất chưa chốt). Không bắt buộc: thiếu thì lô STREAM_STATUS bị từ chối
	// UNSUPPORTED_VERSION, Agent bỏ Status mà vẫn gửi sự kiện. Run dùng
	// chính KafkaBusWriter. Phía gọi đóng nó.
	StatusWriter StatusWriter
	// CommandResultWriter: bộ ghi kết quả lệnh lên agent.cmdresult (LLD 9.3 mục
	// 3 bước 8). Không bắt buộc: thiếu thì lô STREAM_COMMAND_RESULT bị từ chối
	// UNSUPPORTED_VERSION, Agent giữ kết quả mà vẫn gửi sự kiện. Run dùng chính
	// KafkaBusWriter. Phía gọi đóng nó.
	CommandResultWriter CommandResultWriter
	// BusWriteTimeout: hạn chờ broker xác nhận mọi envelope của một lô. Quá
	// hạn thì Agent nhận RETRY_LATER, chỗ giữ còn nguyên. Phải dương.
	BusWriteTimeout time.Duration
	// MaxConcurrentBatches: số lô tối đa bản Gateway này xử lý cùng lúc, trên
	// mọi phiên (06.1: 64). Lô tới khi đã đủ chỗ nhận ngay RETRY_LATER kèm 1
	// giây, không xếp hàng chờ, để một nhóm Máy nối lại đồng loạt không giữ
	// hết kết nối tới Agent Management và broker. Heartbeat và mở phiên
	// không tính vào giới hạn này. Bắt buộc dương: NewServer panic như với
	// BusWriteTimeout, để không có mặc định thứ hai lệch với cấu hình.
	MaxConcurrentBatches int
	// MaxDownloads: số lượt tải gói tối đa cùng lúc trên bản Gateway này, chung cho
	// gói Agent và bộ nhận diện (06.21 mục 11). Quá thì 503 kèm Retry-After. Bắt
	// buộc dương, cùng lý do với MaxConcurrentBatches.
	MaxDownloads int
	// Metrics: registry Prometheus của service (app.Runtime.Metrics), nơi
	// NewServer đăng ký edr_agent_gateway_uplink_contract_errors_total,
	// edr_agent_gateway_command_result_throttled_total,
	// edr_agent_gateway_scan_throttled_total,
	// edr_agent_gateway_policy_report_throttled_total,
	// edr_agent_gateway_upgrade_report_throttled_total,
	// edr_agent_gateway_content_load_throttled_total,
	// edr_agent_gateway_downloads_running và
	// edr_agent_gateway_downloads_rejected_total. nil thì các bộ đếm vẫn chạy
	// nhưng không được xuất (test không đọc /metrics).
	Metrics prometheus.Registerer
	// Log: logger của service.
	Log *slog.Logger
}

// registerCounter tạo một bộ đếm không nhãn và đăng ký vào reg bằng registerMetric.
//
// Tham số:
//   - reg:  registry của service; nil thì chỉ tạo bộ đếm, không xuất.
//   - name: tên số đo, kết thúc bằng _total.
//   - help: ý nghĩa của số đo, hiện trong /metrics.
//
// Trả bộ đếm dùng được.
func registerCounter(reg prometheus.Registerer, name, help string) prometheus.Counter {
	return registerMetric[prometheus.Counter](reg, name, prometheus.NewCounter(prometheus.CounterOpts{Name: name, Help: help}))
}

// registerMetric đăng ký số đo metric vào reg. Test dựng nhiều Gateway trên cùng
// registry thì dùng lại số đo đã đăng ký.
//
// Tham số:
//   - reg:    registry của service; nil thì không đăng ký.
//   - name:   tên số đo, chỉ để ghi vào thông báo panic.
//   - metric: số đo vừa tạo.
//
// Trả metric, hoặc số đo cùng tên đã có trong reg. Panic khi reg từ chối vì lý do
// khác trùng tên (lỗi lắp ráp: một số đo khác loại cùng tên).
func registerMetric[M prometheus.Collector](reg prometheus.Registerer, name string, metric M) M {
	if reg == nil {
		return metric
	}
	if err := reg.Register(metric); err != nil {
		var existing prometheus.AlreadyRegisteredError
		if errors.As(err, &existing) {
			return existing.ExistingCollector.(M)
		}
		panic(fmt.Sprintf("agentgateway.NewServer: đăng ký số đo %s: %v", name, err))
	}
	return metric
}

// NewServer tạo cổng agent: một listener TLS 1.3 cho cả Enroll (không chứng
// chỉ) và phiên, tải gói (có chứng chỉ), theo 06.1 "Một cổng cho đăng ký,
// phiên và tải gói".
//
// Tham số:
//   - opts: chứng chỉ, CA, kết nối Agent Management, bộ ghi bus, chu kỳ
//     heartbeat, các hạn chờ, ID bản Gateway, logger (xem Options).
//
// Trả *http.Server chưa lắng nghe; phía gọi gọi ServeTLS(listener, "", "")
// (chứng chỉ đã nằm trong TLSConfig) và Shutdown khi dừng. Panic khi thiếu
// RawWriter, hoặc BusWriteTimeout, MaxConcurrentBatches hay MaxDownloads không dương: đó là lỗi
// lắp ráp của phía gọi (Run kiểm cấu hình trước), và Gateway chạy tiếp sẽ không bao giờ Ack được
// hay không cho ai tải gói.
func NewServer(opts Options) *http.Server {
	if opts.RawWriter == nil || opts.BusWriteTimeout <= 0 || opts.MaxConcurrentBatches <= 0 || opts.MaxDownloads <= 0 {
		panic("agentgateway.NewServer: thiếu RawWriter, hoặc BusWriteTimeout, MaxConcurrentBatches hay MaxDownloads không dương")
	}
	if opts.EnrollTotalPerMinute <= 0 {
		opts.EnrollTotalPerMinute = defaultEnrollTotal
	}
	if opts.EnrollPerIPPerMinute <= 0 {
		opts.EnrollPerIPPerMinute = defaultEnrollPerIP
	}
	grpcSrv := grpc.NewServer(
		// Mọi RPC đi qua kiểm chứng chỉ trước khi tới handler.
		grpc.ChainUnaryInterceptor(requireCertUnary),
		grpc.ChainStreamInterceptor(requireCertStream),
		// Trần đọc một message (frame của phiên, lời gọi Enroll): gRPC đọc
		// độ dài trước và từ chối message dài hơn mà không cấp phát (06.1
		// "Gateway giới hạn kích thước frame trước khi cấp phát"). Không đặt
		// thì mặc định 4 MiB.
		grpc.MaxRecvMsgSize(maxFrameReadBytes),
	)
	enrollv1.RegisterAgentEnrollmentServer(grpcSrv, &enrollProxy{
		am:          amv1.NewAgentManagementServiceClient(opts.AgentManagement),
		timeout:     opts.EnrollTimeout,
		revocations: opts.Revocations,
		log:         opts.Log,
		limits: enrollLimiter{
			total: opts.EnrollTotalPerMinute,        // Giới hạn toàn bộ lời gọi trên bản Gateway này.
			perIP: opts.EnrollPerIPPerMinute,        // Giới hạn lượt chưa xác nhận đang chờ duyệt.
			ips:   make(map[netip.Addr][]time.Time), // Lưu riêng cửa sổ cho từng địa chỉ đã quan sát.
			// Phần của từng IP trong giới hạn tổng, trừ trước giới hạn tổng.
			shares: make(map[netip.Addr][]time.Time),
		},
	})
	// stopping đóng khi http.Server.Shutdown bắt đầu (RegisterOnShutdown bên
	// dưới): phiên đang mở gửi SessionClosed SERVER_SHUTDOWN rồi kết thúc,
	// thay vì giữ Shutdown chờ tới hết hạn.
	stopping := make(chan struct{})
	if opts.SessionChecks == nil {
		opts.SessionChecks = NewSessionChecks(opts.AgentManagement, opts.InstanceID, opts.AgentManagementTimeout, opts.Log)
	}
	uplinkv1.RegisterAgentSessionServer(grpcSrv, &sessionServer{
		am:          amv1.NewAgentManagementServiceClient(opts.AgentManagement),
		commands:    amv1.NewAgentCommandServiceClient(opts.AgentManagement), // Lấy lệnh, cùng kết nối mTLS.
		policies:    amv1.NewAgentPolicyServiceClient(opts.AgentManagement),  // Lấy policy và chuyển báo cáo, như trên.
		upgrades:    amv1.NewAgentUpgradeServiceClient(opts.AgentManagement), // Hỏi thay Agent trước khi nâng cấp, như trên.
		contents:    amv1.NewAgentContentServiceClient(opts.AgentManagement), // Hỏi thay Agent trước khi nạp bộ nhận diện, như trên.
		heartbeat:   opts.HeartbeatInterval,
		amTimeout:   opts.AgentManagementTimeout, // Hạn của mọi lời gọi tới Agent Management.
		instanceID:  opts.InstanceID,
		checks:      opts.SessionChecks,
		presence:    opts.StatusPublisher, // Bộ phát dùng ID của tiến trình đang giữ stream.
		revocations: opts.Revocations,
		stopping:    stopping,
		raw:         opts.RawWriter,    // Ghi lô lên bus giữa giữ chỗ và xác nhận.
		statuses:    opts.StatusWriter, // Ghi Status lên agent.status, cùng bước với raw.
		// Ghi kết quả lệnh lên agent.cmdresult, cùng bước với raw.
		commandResults: opts.CommandResultWriter,
		// Trần kết quả lệnh của từng Agent, sống bằng tiến trình Gateway.
		commandResultLimit: newCommandResultLimiter(time.Now),
		commandResultThrottled: registerCounter(opts.Metrics, "edr_agent_gateway_command_result_throttled_total",
			"Số lô kết quả lệnh bị trả RETRY_LATER vì một Agent gửi quá 600 bản ghi mỗi phút. Cũng tăng khi Redpanda dừng, vì lô gửi lại sau lần ghi không được xác nhận vẫn bị tính."),
		// Trần luồng SCAN của từng Agent, cùng cách đếm.
		scanLimit: newScanLimiter(time.Now),
		scanThrottled: registerCounter(opts.Metrics, "edr_agent_gateway_scan_throttled_total",
			"Số lô SCAN bị trả RETRY_LATER vì một Agent gửi quá 600 bản ghi mỗi phút. Cũng tăng khi Redpanda dừng, như số lô kết quả lệnh."),
		// Trần báo cáo policy của từng Agent, cũng sống bằng tiến trình Gateway.
		policyReportLimit: newPolicyReportLimiter(time.Now),
		policyReportThrottled: registerCounter(opts.Metrics, "edr_agent_gateway_policy_report_throttled_total",
			"Số báo cáo policy bị bỏ vì một Agent gửi quá 60 báo cáo mỗi phút."),
		// Trần báo cáo nâng cấp của từng Agent, cùng cách đếm.
		upgradeReportLimit: newUpgradeReportLimiter(time.Now),
		upgradeReportThrottled: registerCounter(opts.Metrics, "edr_agent_gateway_upgrade_report_throttled_total",
			"Số báo cáo nâng cấp bị bỏ vì một Agent gửi quá 60 báo cáo mỗi phút. Agent không được trả lời nên giữ bản đang chạy và tự hỏi lại."),
		// Trần lời xin nạp bộ nhận diện của từng Agent, cùng cách đếm.
		contentLoadLimit: newContentLoadLimiter(time.Now),
		contentLoadThrottled: registerCounter(opts.Metrics, "edr_agent_gateway_content_load_throttled_total",
			"Số lời xin nạp bộ nhận diện bị bỏ vì một Agent gửi quá 6 lời xin mỗi phút. Agent không được trả lời nên chạy tiếp bộ đang dùng và tự hỏi lại."),
		busTimeout: opts.BusWriteTimeout, // Hạn chờ broker cho mỗi lô.
		// Mỗi phần tử của kênh là một chỗ xử lý lô; dung lượng là trần chung
		// của mọi phiên trên bản Gateway này.
		batchSlots: make(chan struct{}, opts.MaxConcurrentBatches),
		// Bộ đếm lỗi trái hợp đồng, xuất qua registry của service nếu có.
		contractErrors: registerCounter(opts.Metrics, "edr_agent_gateway_uplink_contract_errors_total",
			"Số lần Agent Management từ chối ReserveUplink hay DeclareGap vì yêu cầu trái hợp đồng; Gateway đóng phiên thay vì để Agent gửi lại."),
		log: opts.Log,
	})

	srv := &http.Server{
		Handler: routeRequests(grpcSrv, &packageHandler{
			root: opts.Packages, revocations: opts.Revocations, log: opts.Log,
			downloads: newDownloadLimiter(opts.MaxDownloads, time.Now, opts.Metrics), // Sống bằng tiến trình Gateway.
		}),
		TLSConfig: &tls.Config{
			// Certificates: chứng chỉ server gửi cho agent lúc bắt tay.
			Certificates: []tls.Certificate{opts.ServerCertificate},
			// VerifyClientCertIfGiven: không có chứng chỉ vẫn bắt tay được (để
			// Enroll); có thì phải do ClientCAs ký, sai là cắt ngay lúc bắt
			// tay. RequireAndVerify thì agent mới không Enroll được; Request…
			// không Verify thì chứng chỉ giả lọt qua.
			ClientAuth: tls.VerifyClientCertIfGiven,
			ClientCAs:  opts.ClientCAs,
			// TLS 1.3: bỏ bộ mã yếu và bắt tay cũ của 1.2 (04.3 mục 11.2).
			MinVersion: tls.VersionTLS13,
			// ALPN: gRPC cần HTTP/2 ("h2"); tải gói đi h2 hoặc http/1.1 cho
			// công cụ không có HTTP/2 (06.1).
			NextProtos: []string{"h2", "http/1.1"},
		},
		// Chặn client mở kết nối rồi gửi header nhỏ giọt để giữ tài nguyên.
		ReadHeaderTimeout: 10 * time.Second,
		// WriteByteTimeout đóng kết nối HTTP/2 khi một lần ghi xuống TCP quá hạn này.
		// Agent mất mạng giữa lúc tải thì khung RST_STREAM mà downloadLimiter dùng để cắt
		// cũng kẹt trong đúng kết nối đó; thiếu hạn này goroutine, tệp đang mở và kết nối
		// còn treo tới khi TCP bỏ cuộc, khoảng 15 phút. Phiên gRPC chung cổng cũng chịu
		// hạn này: kết nối không nhận nổi một khung trong 30 giây thì phiên đã hỏng.
		HTTP2: &http.HTTP2Config{WriteByteTimeout: downloadWriteTimeout},
	}
	// Shutdown gọi các hàm này trong goroutine riêng mỗi lần được gọi;
	// sync.Once để gọi Shutdown hai lần không đóng kênh hai lần (panic).
	var once sync.Once
	srv.RegisterOnShutdown(func() { once.Do(func() { close(stopping) }) })
	return srv
}

// routeRequests phân luồng theo request (06.1, "Một cổng cho đăng ký, phiên
// và tải gói"): gRPC (HTTP/2, content-type application/grpc) sang grpcSrv;
// GET /pkg/<loại gói>/{version}/{file} sang packages; còn lại 404.
//
// Tham số:
//   - grpcSrv:  gRPC server của cổng agent (Enroll, AgentSession), do NewServer tạo.
//   - packages: phần tải gói; mỗi loại gói Agent tải được có một tuyến.
//
// Trả handler gắn vào http.Server của cổng agent.
func routeRequests(grpcSrv *grpc.Server, packages *packageHandler) http.Handler {
	mux := http.NewServeMux()
	for _, kind := range packagecontract.ServedKinds() {
		mux.Handle(packagecontract.ServePattern(kind), packages.serve(kind))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor == 2 && strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc") {
			grpcSrv.ServeHTTP(w, r)
			return
		}
		// ServeMux trả lời đường dẫn có ".." hay "//" bằng một chuyển hướng tới dạng gọn.
		// Không URL đúng nào của hợp đồng như vậy, nên trả 404 luôn.
		if path.Clean(r.URL.Path) != r.URL.Path {
			http.NotFound(w, r)
			return
		}
		// ServeMux trả 404 cho đường dẫn khác, 405 cho phương thức khác GET/HEAD.
		mux.ServeHTTP(w, r)
	})
}

// certFreeMethods: các RPC gọi được khi kết nối không có chứng chỉ. Chỉ
// Enroll: agent chưa đăng ký thì chưa có chứng chỉ (06.1).
var certFreeMethods = map[string]bool{
	enrollv1.AgentEnrollment_Enroll_FullMethodName: true,
}

// requireCertUnary chặn RPC unary cần chứng chỉ khi kết nối không có.
//
// Tham số (theo grpc.UnaryServerInterceptor, thư viện gRPC truyền vào):
//   - ctx:     context của RPC, mang thông tin TLS của kết nối.
//   - req:     yêu cầu đã giải mã, chuyển nguyên cho handler.
//   - info:    tên đầy đủ của RPC (info.FullMethod), để biết RPC có cần chứng chỉ không.
//   - handler: handler thật của RPC, chỉ gọi khi qua được bước kiểm.
//
// Trả kết quả của handler; UNAUTHENTICATED khi bị chặn.
func requireCertUnary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if err := checkCert(ctx, info.FullMethod); err != nil {
		return nil, err
	}
	return handler(ctx, req)
}

// requireCertStream như requireCertUnary, cho RPC stream (AgentSession/Connect).
//
// Tham số (theo grpc.StreamServerInterceptor, thư viện gRPC truyền vào):
//   - srv:     đối tượng hiện thực dịch vụ, chuyển nguyên cho handler.
//   - ss:      stream của RPC; ss.Context() mang thông tin TLS của kết nối.
//   - info:    tên đầy đủ của RPC.
//   - handler: handler thật của RPC.
//
// Trả lỗi của handler; UNAUTHENTICATED khi bị chặn.
func requireCertStream(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	if err := checkCert(ss.Context(), info.FullMethod); err != nil {
		return err
	}
	return handler(srv, ss)
}

// checkCert trả nil khi method không cần chứng chỉ, hoặc kết nối có chứng
// chỉ đã được xác minh bằng CA nội bộ lúc bắt tay; UNAUTHENTICATED nếu không.
//
// Tham số:
//   - ctx:    context của RPC, mang thông tin TLS của kết nối.
//   - method: tên đầy đủ của RPC, ví dụ "/edr.lab.uplink.v1.AgentSession/Connect".
func checkCert(ctx context.Context, method string) error {
	if certFreeMethods[method] {
		return nil
	}
	if len(verifiedChains(ctx)) == 0 {
		return status.Error(codes.Unauthenticated, "cần chứng chỉ agent")
	}
	return nil
}

// verifiedChains lấy các chuỗi chứng chỉ đã xác minh của kết nối từ ctx.
// Rỗng khi kết nối không gửi chứng chỉ. Chỉ dùng VerifiedChains, không dùng
// PeerCertificates: PeerCertificates có cả khi chưa xác minh.
//
// Tham số:
//   - ctx: context của RPC; thư viện gRPC gắn thông tin peer (địa chỉ, TLS) vào đây.
func verifiedChains(ctx context.Context) [][]*x509.Certificate {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil
	}
	// grpc.Server.ServeHTTP điền AuthInfo từ r.TLS của request.
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok {
		return nil
	}
	return info.State.VerifiedChains
}

// enrollProxy nhận Enroll của agent và chuyển sang Agent Management (06.11,
// "Trình tự Enroll" bước 3). Gateway không kiểm token, không giữ khoá CA.
type enrollProxy struct {
	enrollv1.UnimplementedAgentEnrollmentServer

	// am: client gRPC nội bộ của Agent Management.
	am amv1.AgentManagementServiceClient
	// timeout: hạn chờ Agent Management (Options.EnrollTimeout). Thiếu thì
	// agent chờ mãi khi Agent Management treo.
	timeout time.Duration
	// revocations: danh sách thu hồi; kết nối mang chứng chỉ đã thu hồi gọi
	// Enroll thì bị từ chối (06.11, "Trình tự Enroll" bước 3).
	revocations *RevocationList
	// log: logger của service, ghi lỗi hạ tầng mà agent không được thấy chi tiết.
	log *slog.Logger
	// limits giữ ngân sách của tiến trình, dùng chung cho mọi kết nối Enroll.
	limits enrollLimiter
}

// Enroll kiểm khuôn dạng và hạn mức, rồi chuyển yêu cầu nguyên văn sang Agent Management.
//
// Tham số:
//   - ctx: context của RPC; huỷ khi agent ngắt kết nối.
//   - req: yêu cầu của agent.
//
// Trả kết quả của Agent Management. Lỗi:
//   - PERMISSION_DENIED CERT_REVOKED: kết nối mang chứng chỉ đã thu hồi,
//     kiểm trước mọi lỗi khuôn dạng;
//   - RESOURCE_EXHAUSTED RATE_LIMITED kèm RetryInfo: vượt trần theo IP
//     trong hạn mức tổng (một nửa hạn mức tổng mỗi IP, kể cả lượt hỏi), hạn
//     mức tổng, hạn mức IP cho lượt chưa phải lượt hỏi, hoặc nhịp hỏi của
//     hồ sơ đã phân loại;
//   - PERMISSION_DENIED TOKEN_INVALID: token thiếu tiền tố "edrenr_";
//   - INVALID_ARGUMENT INVALID_CSR: CSR rỗng hoặc quá 4 KiB;
//   - INVALID_ARGUMENT không ErrorInfo: install_id không phải UUID khác rỗng (06.11 việc mở 14);
//   - UNAVAILABLE SERVER_UNAVAILABLE kèm RetryInfo: Agent Management không
//     trả lời trong hạn, hoặc lỗi hạ tầng (infrastructureCodes), hoặc kết
//     nối mang chứng chỉ khi Gateway không biết danh sách thu hồi (chưa nạp
//     hay quá hạn làm mới);
//   - lỗi nghiệp vụ của Agent Management (có ErrorInfo, hoặc mã lỗi phía
//     agent): chuyển nguyên cho agent.
func (p *enrollProxy) Enroll(ctx context.Context, req *enrollv1.EnrollRequest) (*enrollv1.EnrollResponse, error) {
	// Bước 3 của 06.11 "Trình tự Enroll", trước mọi kiểm tra khuôn dạng: kết
	// nối mang chứng chỉ (máy đã đăng ký gọi Enroll lại) mà chứng chỉ đã thu
	// hồi thì từ chối, để máy bị thu hồi không tự đăng ký lại bằng chính kết
	// nối đó. Kết nối không chứng chỉ (máy mới) không qua bước này.
	if chains := verifiedChains(ctx); len(chains) > 0 {
		switch p.revocations.standing(chains[0][0]) {
		case certRevoked:
			return nil, enrollcontract.Error(codes.PermissionDenied, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_CERT_REVOKED, "chứng chỉ đã bị thu hồi")
		case certUnknown:
			// Agent Management không kiểm chứng chỉ của kết nối trong Enroll,
			// nên không biết danh sách thì báo bận thay vì cho qua.
			return nil, enrollcontract.RetryError(codes.Unavailable, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_SERVER_UNAVAILABLE,
				"máy chủ tạm thời không xử lý được, thử lại sau", unavailableRetryAfter)
		case certValid:
		}
	}
	// Nguồn từ kết nối TLS, cùng IP cho các Máy sau proxy. IP không đọc được
	// thành giá trị rỗng và dùng chung một ngân sách.
	ip := peerIP(ctx)
	addr, _ := netip.ParseAddr(connectionIP(ctx)) // Lỗi parse để addr rỗng, dùng chung một ngân sách.
	// Trần theo IP rồi giới hạn tổng, trước khi tốn RPC phân loại.
	if wait := p.limits.takeAdmission(addr); wait > 0 {
		return nil, enrollRateError(wait)
	}
	// Dùng một hạn chờ cho cả phân loại và xử lý Enroll.
	callCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	formatErr := enrollFormatError(req)
	var pendingID string
	if formatErr == nil {
		classified, err := p.am.ClassifyEnrollment(callCtx, &amv1.ClassifyEnrollmentRequest{Request: req})
		if err != nil {
			return nil, p.enrollUnavailable(ctx, err)
		}
		pendingID = classified.GetPendingRequestId()
	}
	if pendingID == "" {
		if wait := p.limits.takeIP(addr); wait > 0 {
			return nil, enrollRateError(wait)
		}
	}
	if formatErr != nil {
		return nil, formatErr
	}
	resp, err := p.am.Enroll(callCtx, &amv1.EnrollRequest{
		Request:          req,       // Yêu cầu nguyên văn để Agent Management kiểm lại.
		PeerIp:           ip,        // IP thấy trên kết nối để ghi kiểm toán.
		PendingRequestId: pendingID, // Ràng buộc lượt được miễn hạn mức IP vào đúng hồ sơ.
	})
	if err == nil {
		return resp.GetResponse(), nil
	}
	// Agent cần status nghiệp vụ gốc để biết dừng hay thử lại.
	if rpcerr.Reason(err) != "" || !infrastructureCodes[status.Code(err)] {
		return nil, err
	}
	return nil, p.enrollUnavailable(ctx, err)
}

// enrollFormatError kiểm dữ liệu req trước khi gọi phân loại qua mTLS. Trả
// lỗi khuôn dạng để Gateway chỉ gửi lỗi đó sau khi đã tính hạn mức IP.
func enrollFormatError(req *enrollv1.EnrollRequest) error {
	if !strings.HasPrefix(req.GetToken(), enrollcontract.TokenPrefix) {
		return enrollcontract.Error(codes.PermissionDenied, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_TOKEN_INVALID, "token không hợp lệ")
	}
	if n := len(req.GetCsrDer()); n == 0 || n > maxCSRBytes {
		return enrollcontract.Error(codes.InvalidArgument, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_INVALID_CSR, "CSR rỗng hoặc quá 4 KiB")
	}
	if id, err := uuid.Parse(req.GetInstallId()); err != nil || id == uuid.Nil {
		return status.Error(codes.InvalidArgument, "install_id phải là UUID khác rỗng")
	}
	return nil
}

// enrollRateError báo Agent cần đợi wait do bộ giới hạn Gateway tính.
func enrollRateError(wait time.Duration) error {
	return enrollcontract.RetryError(codes.ResourceExhausted, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_RATE_LIMITED,
		"vượt giới hạn tần suất đăng ký, thử lại sau", wait)
}

// enrollUnavailable ghi mã gRPC của lỗi phân loại hoặc Enroll. Chỉ trả lỗi
// tạm thời và thời gian chờ, giữ dữ liệu yêu cầu ngoài log và phản hồi.
func (p *enrollProxy) enrollUnavailable(ctx context.Context, err error) error {
	p.log.WarnContext(ctx, "Agent Management không xử lý được Enroll", "grpc_code", status.Code(err))
	return enrollcontract.RetryError(codes.Unavailable, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_SERVER_UNAVAILABLE,
		"máy chủ tạm thời không xử lý được, thử lại sau", unavailableRetryAfter)
}

// infrastructureCodes là các gRPC status code Agent Management trả (hoặc
// thư viện gRPC tự sinh) khi lỗi nằm ở hạ tầng, không ở yêu cầu của agent:
// mất kết nối, quá hạn, lỗi database, hai service lệch phiên bản
// (UNIMPLEMENTED). Agent nên thử lại sau, nên Gateway đổi chúng thành
// SERVER_UNAVAILABLE. Mã ngoài danh sách là lỗi của yêu cầu, được chuyển
// nguyên; đổi chúng thành "thử lại" thì agent gửi lại mãi một yêu cầu sai.
var infrastructureCodes = map[codes.Code]bool{
	codes.Unavailable:       true,
	codes.DeadlineExceeded:  true,
	codes.Internal:          true,
	codes.Unknown:           true,
	codes.Canceled:          true,
	codes.Unimplemented:     true,
	codes.ResourceExhausted: true,
	codes.Aborted:           true,
	codes.DataLoss:          true,
}

// connectionIP trả địa chỉ peer của kết nối ở dạng chuẩn: IPv4 ánh xạ trong
// IPv6 đổi về IPv4, bỏ zone. Đây là "IP kết nối" của Máy (06.1); sau NAT hay bộ
// chia tải thì là IP của thiết bị đó. Rỗng khi không đọc được.
//
// Tham số:
//   - ctx: context của RPC, mang địa chỉ peer do thư viện gRPC gắn.
func connectionIP(ctx context.Context) string {
	addr, err := netip.ParseAddr(peerIP(ctx))
	if err != nil {
		return ""
	}
	return addr.WithZone("").Unmap().String()
}

// peerIP trả IP của agent mà Gateway thấy, để Agent Management ghi kiểm
// toán. Rỗng khi không đọc được. Qua bộ chia tải thì cần PROXY protocol mới
// thấy IP thật (06.11); Phase 0 chưa có bộ chia tải.
//
// Tham số:
//   - ctx: context của RPC, mang địa chỉ peer do thư viện gRPC gắn.
func peerIP(ctx context.Context) string {
	p, ok := peer.FromContext(ctx)
	if !ok || p.Addr == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(p.Addr.String())
	if err != nil {
		return ""
	}
	return host
}
