package agentgateway

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Đường giao bí mật mã gỡ và nhận báo cáo (LLD 9.7 mục 6.2). Lúc mở phiên, Connect hỏi một lần rồi giao ngay sau
// HelloResult. Giữa phiên, ba nguồn báo có bí mật mới là CheckSessions, thông báo UNINSTALL_SECRET_CHANGED và lần hẹn
// hỏi lại; cả ba chỉ đánh thức vòng Connect, cùng cách với lệnh và policy, nên không có hai goroutine cùng ghi một stream.

// secretRetryAfter: chưa lấy được bí mật, lúc mở phiên (DEFERRED) hay giữa phiên, thì cứ sau khoảng này Gateway hỏi lại,
// tới khi được hoặc phiên đóng. Thiếu ở lúc mở thì Agent mới cài phải chờ tới phiên sau mới gỡ được bằng mã. Thiếu ở giữa
// phiên thì phải chờ một giờ: Agent Management đã ghi là giao rồi, nên cờ đối chiếu tắt trong khoảng đó.
//
// Câu trả lời sai hợp đồng cũng được hỏi lại, dù chính Agent Management đó sẽ trả lời y như vậy: nó thường là bản khác đang
// được thay trong lúc nâng hoặc lùi, còn phiên này có thể sống nhiều ngày. Vòng này luôn dừng cùng phiên.
const secretRetryAfter = time.Minute

// errSecretWaiting: next thức dậy vì cần hỏi bí mật mã gỡ, không phải vì Agent gửi frame. Đây là tín hiệu cho vòng
// Connect, không phải lỗi của phiên.
var errSecretWaiting = errors.New("cần hỏi lại bí mật mã gỡ của Agent")

// wakeSecret báo vòng Connect của stream này hỏi bí mật mã gỡ. Không bao giờ chờ, và nhiều lần gọi dồn gộp thành một
// lần hỏi, như wakeCommands.
func (c *checkedStream) wakeSecret() { signal(c.secrets) }

// acceptsSecretUpdates cho biết Agent có nhận được tin về bí mật mã gỡ sau HelloResult và offer đầu tiên không.
//
// Tham số:
//   - hello: Hello của phiên, do Agent tự khai.
//
// Trả true khi Agent khai uninstall_code_version từ 1. Agent bản cũ gặp frame nó chưa biết thì ngừng gửi hẳn, nên với nó
// mọi đường giữa phiên đều tắt, kể cả câu trả lời cho báo cáo STORED (LLD 9.7 mục 8.1).
func acceptsSecretUpdates(hello *uplink.Hello) bool { return hello.GetUninstallCodeVersion() >= 1 }

// fetchUninstallSecret hỏi Agent Management trạng thái bí mật của phiên ref. Nếu có bí mật chờ giao thì Agent Management
// đã ghi kiểm toán một lần giao trước khi trả về.
//
// Tham số:
//   - ctx: context của stream; Agent ngắt thì lời gọi dừng theo.
//   - ref: Agent từ chứng chỉ và phiên do OpenSession cấp, không lấy từ frame.
//   - log: logger đã gắn agent_id và session_id. Không bao giờ nhận giá trị bí mật.
//
// Trả một trong ba dạng:
//   - (trạng thái, offer hoặc nil, UNSPECIFIED): dùng được. Có offer khi trạng thái là PENDING; bên gọi phải gửi nó hoặc
//     xoá bí mật trong nó.
//   - (nil, nil, UNSPECIFIED): chưa lấy được vì lời gọi lỗi, quá hạn hoặc câu trả lời sai hợp đồng; đã ghi log và xoá bí
//     mật nhận kèm. Phiên vẫn dùng được, vì sự kiện không phụ thuộc đường này.
//   - (nil, nil, lý do đóng): Agent Management xác nhận phiên đã hết hiệu lực.
func (s *sessionServer) fetchUninstallSecret(ctx context.Context, ref *am.SessionRef, log *slog.Logger) (*uplink.UninstallSecretSession, *uplink.UninstallSecretOffer, uplink.CloseReason) {
	callCtx, cancel := context.WithTimeout(ctx, s.amTimeout)
	defer cancel()
	resp, err := s.am.GetUninstallSecret(callCtx, &am.GetUninstallSecretRequest{
		GatewayInstanceId: s.instanceID, // Agent Management kiểm tiến trình này giữ phiên.
		Session:           ref,          // Bí mật của Agent khác không bao giờ tới stream này.
	})
	keep := uplink.CloseReason_CLOSE_REASON_UNSPECIFIED
	if err != nil {
		reason := secretSessionCloseReason(err)
		if reason == keep {
			log.WarnContext(ctx, "không lấy được bí mật mã gỡ", "err", err)
		}
		return nil, nil, reason
	}
	meta := resp.GetSession()
	value := resp.GetSecret()
	if meta.GetSecretVersion() > 0 {
		switch meta.GetState() {
		case uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING:
			if len(value) == uplinkcontract.UninstallSecretBytes {
				return meta, &uplink.UninstallSecretOffer{
					SecretVersion:  meta.GetSecretVersion(), // Agent chép lại vào báo cáo STORED.
					Secret:         value,
					CurrentVersion: meta.GetCurrentVersion(), // Agent giữ phiên bản này tới khi nghe ACKNOWLEDGED (LLD 9.7 mục 6.1).
				}, keep
			}
		case uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_LOST:
			if len(value) == 0 {
				return meta, nil, keep
			}
		}
	}
	clear(value) // Câu trả lời sai hợp đồng có thể vẫn mang bí mật.
	log.ErrorContext(ctx, "Agent Management trả trạng thái bí mật mã gỡ sai hợp đồng", "state", meta.GetState().String())
	return nil, nil, keep
}

// sendSecretOffer đẩy offer xuống Agent, trừ khi phiên đã phải đóng trong lúc hỏi: lúc đó bí mật bị xoá mà không gửi. Chỉ
// Connect gọi hàm này, vì nó ghi stream.
//
// Tham số:
//   - stream: stream của phiên.
//   - offer:  offer từ fetchUninstallSecret. Sau khi gọi, bên gọi không được dùng hay sửa nó nữa: hoặc nó đã bị xoá, hoặc
//     đã thuộc về grpc-go.
//   - wake:   các tín hiệu đóng phiên; chỉ dùng revoked và checked.
//
// Trả nil khi đã gửi. Mọi lỗi đều kết thúc phiên, bên gọi đưa nó cho endSession: context của stream đã huỷ,
// sessionCheckClosed, errGatewayStopping, hoặc lỗi ghi stream.
func (s *sessionServer) sendSecretOffer(stream uplink.AgentSession_ConnectServer, offer *uplink.UninstallSecretOffer, wake wakeups) error {
	err := stream.Context().Err()
	if err == nil {
		err = pendingSessionClose(wake.revoked, wake.checked)
	}
	if err == nil {
		select {
		case <-s.stopping:
			err = errGatewayStopping
		default:
		}
	}
	if err != nil {
		clear(offer.GetSecret())
		return err
	}
	return stream.Send(&uplink.GatewayFrame{Body: &uplink.GatewayFrame_UninstallSecretOffer{UninstallSecretOffer: offer}})
}

// deliverUninstallSecret hỏi lại bí mật mã gỡ giữa phiên rồi nói cho Agent biết: một UninstallSecretOffer khi có bí mật
// chờ giao, một UninstallSecretSession khi không. Chỉ gọi cho phiên acceptsSecretUpdates, và chỉ từ vòng Connect.
//
// Tham số:
//   - ctx:    context của stream.
//   - stream: stream của phiên.
//   - ref:    Agent từ chứng chỉ và phiên do OpenSession cấp.
//   - held:   trạng thái bí mật phiên này đang giữ.
//   - wake:   các tín hiệu đóng phiên, xem sendSecretOffer.
//   - log:    logger đã gắn agent_id và session_id.
//
// Trả trạng thái phiên giữ sau lần gọi: trạng thái mới, hoặc đúng held khi chưa lấy được. again là true khi chưa lấy được
// và bên gọi phải hỏi lại sau secretRetryAfter. Lỗi khác nil thì phiên phải kết thúc qua endSession.
func (s *sessionServer) deliverUninstallSecret(ctx context.Context, stream uplink.AgentSession_ConnectServer, ref *am.SessionRef, held *uplink.UninstallSecretSession, wake wakeups, log *slog.Logger) (state *uplink.UninstallSecretSession, again bool, err error) {
	meta, offer, reason := s.fetchUninstallSecret(ctx, ref, log)
	switch {
	case reason != uplink.CloseReason_CLOSE_REASON_UNSPECIFIED:
		return held, false, sessionCheckClosed(reason)
	case meta == nil:
		return held, true, nil
	case offer != nil:
		if err := s.sendSecretOffer(stream, offer, wake); err != nil {
			return held, false, err
		}
	default:
		if err := sendSecretState(stream, meta); err != nil {
			return held, false, err
		}
	}
	log.InfoContext(ctx, "đã báo Agent trạng thái bí mật mã gỡ", "state", meta.GetState().String(), "secret_version", meta.GetSecretVersion())
	return meta, false, nil
}

// sendSecretState gửi trạng thái bí mật meta xuống Agent trong một frame UninstallSecretSession. Bên gọi phải chắc phiên
// là acceptsSecretUpdates. Trả lỗi khi ghi stream hỏng.
func sendSecretState(stream uplink.AgentSession_ConnectServer, meta *uplink.UninstallSecretSession) error {
	return stream.Send(&uplink.GatewayFrame{Body: &uplink.GatewayFrame_UninstallSecretSession{UninstallSecretSession: meta}})
}

// reportedSecretState cho biết một báo cáo được Agent Management nhận thì bí mật ở trạng thái nào.
//
// Tham số:
//   - report: báo cáo của Agent, nội dung không tin được.
//
// Trả ACKNOWLEDGED cho STORED, LOST cho LOST. Phiên bản được báo cũng là phiên bản server đang dùng: Agent Management chỉ
// nhận STORED khi phiên bản đó vừa thành hoặc đã là hiện tại, và chỉ nhận LOST về phiên bản hiện tại. Trả nil khi báo cáo
// sai khuôn: không có phiên bản, hoặc loại không phải hai loại trên.
func reportedSecretState(report *uplink.UninstallSecretReport) *uplink.UninstallSecretSession {
	version := report.GetSecretVersion()
	if version == 0 {
		return nil
	}
	state := &uplink.UninstallSecretSession{SecretVersion: version, CurrentVersion: version}
	switch report.GetKind() {
	case uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED:
		state.State = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED
	case uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_LOST:
		state.State = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_LOST
	default:
		return nil
	}
	return state
}

// forwardUninstallReport chuyển báo cáo đã qua kiểm khuôn dạng cho Agent Management, với danh tính lấy từ stream.
//
// Tham số:
//   - ctx:    context của stream.
//   - ref:    Agent từ chứng chỉ và phiên của stream.
//   - report: báo cáo của Agent, chép nguyên.
//   - log:    logger đã gắn agent_id và session_id.
//
// Trả accepted = true khi Agent Management đã ghi, kể cả báo cáo lặp. Lời gọi lỗi, quá hạn hoặc bị từ chối thì accepted là
// false và phiên giữ nguyên: Agent báo lại, hoặc đối chiếu ở lần mở sau. Lý do khác UNSPECIFIED khi có bằng chứng phiên đã
// hết hiệu lực và phải đóng.
func (s *sessionServer) forwardUninstallReport(ctx context.Context, ref *am.SessionRef, report *uplink.UninstallSecretReport, log *slog.Logger) (accepted bool, reason uplink.CloseReason) {
	callCtx, cancel := context.WithTimeout(ctx, s.amTimeout)
	defer cancel()
	_, err := s.am.ReportUninstallSecret(callCtx, &am.ReportUninstallSecretRequest{
		GatewayInstanceId: s.instanceID,
		Session:           ref,
		Report:            report,
	})
	if err != nil {
		log.WarnContext(ctx, "Agent Management chưa nhận báo cáo về bí mật mã gỡ", "err", err)
	}
	return err == nil, secretSessionCloseReason(err)
}

// secretSessionCloseReason đọc bằng chứng lỗi từ AM đã xác thực. Lỗi quyền
// không có lý do đã đăng ký, lỗi mạng hay version cũ đều giữ stream.
func secretSessionCloseReason(err error) uplink.CloseReason {
	if status.Code(err) == codes.PermissionDenied {
		for _, detail := range status.Convert(err).Details() {
			info, ok := detail.(*errdetails.ErrorInfo)
			if !ok || info.GetDomain() != agentmanagementcontract.Domain {
				continue
			}
			switch info.GetReason() {
			case "CERT_REVOKED":
				return uplink.CloseReason_CLOSE_REASON_CERT_REVOKED
			case "UNENROLLED":
				return uplink.CloseReason_CLOSE_REASON_UNENROLLED
			case "REPLACED":
				return uplink.CloseReason_CLOSE_REASON_REPLACED
			case "SESSION_CLOSED":
				return uplink.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE
			}
		}
	}
	return uplink.CloseReason_CLOSE_REASON_UNSPECIFIED
}
