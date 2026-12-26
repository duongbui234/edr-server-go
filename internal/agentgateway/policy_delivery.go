package agentgateway

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Đường đẩy policy xuống Agent và nhận báo cáo (LLD 9.3 mục 19, bước 3, 5 và 7). Ba nguồn báo có policy cần
// gửi là OpenSession, CheckSessions và thông báo POLICY_CHANGED; cả ba chỉ đánh thức vòng Connect, cùng cách
// với lệnh, nên không có hai goroutine cùng ghi một stream.

// errPolicyWaiting: next thức dậy vì có thể có policy cần gửi, không phải vì Agent gửi frame. Đây là tín hiệu
// cho vòng Connect, không phải lỗi của phiên.
var errPolicyWaiting = errors.New("có thể có policy cần gửi xuống Agent")

// wakePolicies báo vòng Connect của stream này hỏi policy. Không bao giờ chờ, và nhiều lần gọi dồn gộp thành
// một lần hỏi, như wakeCommands.
func (c *checkedStream) wakePolicies() { signal(c.policies) }

// acceptsPolicy cho biết Agent có khai hỗ trợ ít nhất một mục policy không.
//
// Tham số:
//   - hello: Hello của phiên, do Agent tự khai.
//
// Trả false khi danh sách rỗng (Agent bản cũ) hoặc chỉ có giá trị mặc định của proto3: Agent đó không hiểu
// PolicyUpdate, nên không bao giờ được nhận. Trả true cả với số Gateway chưa biết, vì Agent Management mới là
// nơi quyết định mục nào gửi được.
func acceptsPolicy(hello *uplink.Hello) bool {
	return slices.ContainsFunc(hello.GetPolicySections(), func(status *uplink.PolicySectionStatus) bool {
		return status.GetSection() != uplink.PolicySection_POLICY_SECTION_UNSPECIFIED
	})
}

// deliverPolicy lấy các mục đang lệch của phiên rồi đẩy chúng trong một PolicyUpdate. Chỉ vòng Connect gọi hàm
// này, vì nó ghi stream. Không nhớ đã đẩy bản nào: frame mất thì hồ sơ ở Agent Management vẫn lệch, và lần đối
// chiếu sau lấy lại.
//
// Tham số:
//   - ctx:    context của stream; Agent ngắt thì lời gọi dừng theo.
//   - stream: stream của phiên.
//   - ref:    Agent từ chứng chỉ và phiên do OpenSession cấp, không lấy từ frame.
//   - last:   số của PolicyUpdate gần nhất trên stream này, 0 khi chưa đẩy.
//   - log:    logger đã gắn agent_id và session_id.
//
// Trả số của PolicyUpdate mới nhất sau lần gọi: tăng một khi có đẩy, giữ nguyên khi không mục nào lệch hoặc
// không lấy được. Không lấy được thì chỉ ghi log, vì phiên và sự kiện không phụ thuộc policy. Chỉ trả lỗi khi
// ghi stream hỏng, lúc đó phiên phải kết thúc.
func (s *sessionServer) deliverPolicy(ctx context.Context, stream uplink.AgentSession_ConnectServer, ref *am.SessionRef, last uint32, log *slog.Logger) (uint32, error) {
	callCtx, cancel := context.WithTimeout(ctx, s.amTimeout)
	defer cancel()
	fetched, err := s.policies.FetchPolicy(callCtx, &am.FetchPolicyRequest{
		GatewayInstanceId: s.instanceID, // Agent Management kiểm tiến trình này giữ phiên.
		Session:           ref,          // Policy của Agent khác không bao giờ tới stream này.
	})
	if err != nil {
		log.WarnContext(ctx, "không lấy được policy cần gửi", "err", err)
		return last, nil
	}
	if len(fetched.GetSections()) == 0 {
		return last, nil // Thông báo chỉ nói policy có thể đã đổi; Agent này đang dùng đúng bản.
	}
	last++
	if err := stream.Send(&uplink.GatewayFrame{Body: &uplink.GatewayFrame_PolicyUpdate{PolicyUpdate: &uplink.PolicyUpdate{
		Sections:  fetched.GetSections(), // Nguyên văn từ Agent Management, kèm chuỗi băm Agent phải báo lại.
		UpdateSeq: last,                  // Agent chép vào báo cáo, để forwardPolicyReport nhận ra báo cáo cũ.
	}}}); err != nil {
		return last, err
	}
	log.InfoContext(ctx, "đã đẩy policy xuống Agent", "update_seq", last, "sections", len(fetched.GetSections()))
	return last, nil
}

// forwardPolicyReport chuyển báo cáo của Agent cho Agent Management. Không trả lỗi: báo cáo mất thì không cần
// gửi bù, vì FetchPolicy đã xoá báo cáo cũ nên lần đối chiếu sau còn thấy lệch và gửi lại policy.
//
// Tham số:
//   - ctx:    context của stream.
//   - ref:    Agent từ chứng chỉ và phiên của stream.
//   - report: frame Agent gửi; nội dung không tin được, Agent Management làm sạch.
//   - latest: số của PolicyUpdate mới nhất trên stream này, 0 khi chưa đẩy.
//   - log:    logger đã gắn agent_id và session_id.
//
// Báo cáo bị bỏ trong hai trường hợp:
//   - Không trả lời PolicyUpdate mới nhất. Nó nói về một bản mà Agent Management đã xoá khỏi hồ sơ, nên ghi vào
//     thì trang có thể hiện Đã áp dụng trong khi Agent đang chuyển sang bản khác (LLD 9.3 mục 21).
//   - Agent đã báo quá policyReportLimit lần trong một phút. Chỉ báo cáo đúng số mới tính vào trần.
//
// Trả true khi báo cáo vừa làm một lệnh gửi được: lệnh khôi phục tệp chờ Agent nhận danh sách ngoại lệ (LLD 9.4 mục
// 6.1). Bên gọi hỏi lệnh ngay thay vì đợi lần đối chiếu.
func (s *sessionServer) forwardPolicyReport(ctx context.Context, ref *am.SessionRef, report *uplink.PolicyReport, latest uint32, log *slog.Logger) bool {
	if latest == 0 || report.GetUpdateSeq() != latest {
		log.DebugContext(ctx, "bỏ báo cáo policy cũ", "update_seq", report.GetUpdateSeq(), "latest", latest)
		return false
	}
	if wait := s.policyReportLimit.take(ref.GetAgentId(), 1); wait > 0 {
		s.policyReportThrottled.Inc()
		// Mức debug: Agent gửi dồn không được làm đầy log; bộ đếm báo cho vận hành.
		log.DebugContext(ctx, "Agent vượt trần báo cáo policy", "wait", wait)
		return false
	}
	callCtx, cancel := context.WithTimeout(ctx, s.amTimeout)
	defer cancel()
	saved, err := s.policies.ReportPolicy(callCtx, &am.ReportPolicyRequest{
		GatewayInstanceId: s.instanceID,         // Như FetchPolicy.
		Session:           ref,                  // Danh tính của stream, không phải của nội dung báo cáo.
		Sections:          report.GetSections(), // Chép nguyên.
	})
	if err != nil {
		log.WarnContext(ctx, "không chuyển được báo cáo policy", "err", err)
		return false
	}
	return saved.GetCommandsWaiting()
}
