package agentgateway

import (
	"context"
	"log/slog"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// answerContentLoad hỏi Agent Management thay Agent: bộ nhận diện mã độc nó vừa tải đủ có được nạp không (06.20 mục 24.4,
// 25.1). Trả lời đi trên cùng stream. Không được trả lời thì Agent chạy tiếp bộ đang dùng và tự hỏi lại sau, nên mọi lỗi
// ở đây chỉ ghi log và im lặng: phiên và sự kiện không phụ thuộc việc này.
//
// Chỉ vòng Connect gọi hàm này, nên mỗi phiên chỉ có một lời xin đang xử lý; lời xin tới sau đợi trong stream.
//
// Tham số:
//   - ctx:    context của stream; Agent ngắt thì lời gọi dừng theo.
//   - stream: stream của phiên, để trả ContentLoadAnswer.
//   - ref:    Agent từ chứng chỉ và phiên do OpenSession cấp, không lấy từ frame.
//   - ask:    frame Agent gửi; nội dung không tin được, Agent Management kiểm.
//   - log:    logger đã gắn agent_id và session_id.
//
// Chỉ trả lỗi khi ghi stream hỏng, lúc đó phiên phải kết thúc.
func (s *sessionServer) answerContentLoad(ctx context.Context, stream uplink.AgentSession_ConnectServer, ref *am.SessionRef, ask *uplink.ContentLoadRequest, log *slog.Logger) error {
	if wait := s.contentLoadLimit.take(ref.GetAgentId(), 1); wait > 0 {
		s.contentLoadThrottled.Inc()
		// Mức debug: Agent gửi dồn không được làm đầy log; bộ đếm báo cho vận hành.
		log.DebugContext(ctx, "Agent vượt trần lời xin nạp bộ nhận diện", "wait", wait)
		return nil
	}
	callCtx, cancel := context.WithTimeout(ctx, s.amTimeout)
	defer cancel()
	answer, err := s.contents.RequestContentLoad(callCtx, &am.RequestContentLoadRequest{
		GatewayInstanceId: s.instanceID,      // Agent Management kiểm tiến trình này giữ phiên.
		Session:           ref,               // Danh tính của stream, không phải của nội dung lời xin.
		Version:           ask.GetVersion(),  // Bản Agent muốn nạp; chép nguyên, như ba trường dưới.
		Mark:              ask.GetMark(),     // Dấu của quyết định Agent đang làm theo: khác dấu hiện tại thì bị từ chối.
		RunId:             ask.GetRunId(),    // Lần chạy của Agent, để server đếm ba lần chết không báo.
		NoUsable:          ask.GetNoUsable(), // Agent không còn bộ nào dùng được, nên bản từng lỗi vẫn có thể được thử lại.
	})
	if err != nil {
		log.WarnContext(ctx, "không chuyển được lời xin nạp bộ nhận diện", "err", err)
		return nil // Không trả lời thay: chỉ khi đã ghi lần nạp thì Agent mới được đổi bộ nhận diện.
	}
	return stream.Send(&uplink.GatewayFrame{Body: &uplink.GatewayFrame_ContentLoadAnswer{ContentLoadAnswer: &uplink.ContentLoadAnswer{
		Seq:     ask.GetSeq(),        // Để Agent bỏ câu trả lời của lần hỏi nó đã thôi chờ.
		Proceed: answer.GetProceed(), // Quyết định của Agent Management, đã nằm trong database.
	}}})
}
