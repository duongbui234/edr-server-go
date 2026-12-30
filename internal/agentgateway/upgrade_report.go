package agentgateway

import (
	"context"
	"log/slog"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// answerUpgradeReport hỏi Agent Management thay Agent rồi trả lời trên cùng stream (06.21 mục 7.1, 12.2). Agent hỏi trước
// lần tải đầu tiên và trước khi cài; không được trả lời thì nó giữ bản đang chạy và tự hỏi lại. Vì vậy mọi lỗi ở đây chỉ
// ghi log và im lặng: phiên và sự kiện không phụ thuộc việc nâng cấp.
//
// Chỉ vòng Connect gọi hàm này, nên mỗi phiên chỉ có một báo cáo đang xử lý; báo cáo tới sau đợi trong stream.
//
// Tham số:
//   - ctx:    context của stream; Agent ngắt thì lời gọi dừng theo.
//   - stream: stream của phiên, để trả UpgradeAck.
//   - ref:    Agent từ chứng chỉ và phiên do OpenSession cấp, không lấy từ frame.
//   - report: frame Agent gửi; nội dung không tin được, Agent Management làm sạch.
//   - log:    logger đã gắn agent_id và session_id.
//
// Chỉ trả lỗi khi ghi stream hỏng, lúc đó phiên phải kết thúc.
func (s *sessionServer) answerUpgradeReport(ctx context.Context, stream uplink.AgentSession_ConnectServer, ref *am.SessionRef, report *uplink.UpgradeReport, log *slog.Logger) error {
	if wait := s.upgradeReportLimit.take(ref.GetAgentId(), 1); wait > 0 {
		s.upgradeReportThrottled.Inc()
		// Mức debug: Agent gửi dồn không được làm đầy log; bộ đếm báo cho vận hành.
		log.DebugContext(ctx, "Agent vượt trần báo cáo nâng cấp", "wait", wait)
		return nil
	}
	callCtx, cancel := context.WithTimeout(ctx, s.amTimeout)
	defer cancel()
	answer, err := s.upgrades.ReportUpgrade(callCtx, &am.ReportUpgradeRequest{
		GatewayInstanceId: s.instanceID,       // Agent Management kiểm tiến trình này giữ phiên.
		Session:           ref,                // Danh tính của stream, không phải của nội dung báo cáo.
		Status:            report.GetStatus(), // Chép nguyên.
	})
	if err != nil {
		log.WarnContext(ctx, "không chuyển được báo cáo nâng cấp", "err", err)
		return nil // Không trả lời thay: chỉ khi đã ghi trạng thái thì Agent mới được đi tiếp.
	}
	return stream.Send(&uplink.GatewayFrame{Body: &uplink.GatewayFrame_UpgradeAck{UpgradeAck: &uplink.UpgradeAck{
		Seq:     report.GetSeq(),     // Để Agent bỏ câu trả lời của lần hỏi nó đã thôi chờ.
		Proceed: answer.GetProceed(), // Quyết định của Agent Management, đã nằm trong database.
	}}})
}
