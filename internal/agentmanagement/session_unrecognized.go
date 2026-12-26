package agentmanagement

import (
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Hai giá trị nhãn reason của edr_agent_unrecognized_sessions_total (LLD 9.7 mục 12).
const (
	sessionNoRecord      = "no_record"       // Agent CA đã ký chứng chỉ nhưng database không có dòng nào: có thể vừa lùi về bản sao cũ.
	sessionOutOfValidity = "out_of_validity" // Chứng chỉ ngoài thời hạn theo giờ PostgreSQL: có thể đồng hồ máy chủ sai.
)

// NewUnrecognizedSessions tạo bộ đếm lần mở phiên bị từ chối vì server không nhận ra Agent (Đ10). Bên gọi đăng ký nó vào
// registry của tiến trình rồi đưa vào ServerOptions.UnrecognizedSessions. Agent bình thường không làm nó tăng, nên khi
// nó tăng thì lỗi nằm ở server: nạp nhầm bản sao cũ, hoặc đồng hồ sai.
func NewUnrecognizedSessions() *prometheus.CounterVec {
	counter := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "edr_agent_unrecognized_sessions_total",
		Help: "Lần mở phiên bị từ chối vì server không có hồ sơ của Agent hoặc thấy chứng chỉ ngoài thời hạn.",
	}, []string{"reason"})
	// Tạo sẵn chuỗi 0 để cảnh báo "tăng trong 5 phút" thấy chuỗi từ lúc khởi động.
	for _, reason := range []string{sessionNoRecord, sessionOutOfValidity} {
		counter.WithLabelValues(reason)
	}
	return counter
}

// notRecognized đếm một lần mở phiên bị từ chối vì reason và dựng lỗi NOT_RECOGNIZED: Gateway đóng phiên SERVER_UNAVAILABLE,
// hẹn 5 phút, và Agent giữ nguyên khoá cùng hàng đợi.
//
// Tham số:
//   - reason: sessionNoRecord hoặc sessionOutOfValidity.
//   - msg:    câu cho người đọc log của Gateway, không chứa danh tính Agent.
func (s *service) notRecognized(reason, msg string) error {
	if s.opts.UnrecognizedSessions != nil {
		s.opts.UnrecognizedSessions.WithLabelValues(reason).Inc()
	}
	return agentmanagementcontract.OpenSessionError(codes.PermissionDenied,
		am.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_NOT_RECOGNIZED, msg)
}
