package agentgateway

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Đường gửi lệnh xuống Agent (LLD 9.3 mục 3, bước 4 và 6). Ba nguồn báo có
// lệnh: OpenSession, CheckSessions và thông báo COMMAND_PENDING. Cả ba chỉ
// đánh thức vòng Connect; chính vòng đó hỏi lệnh rồi gửi, nên không bao giờ có
// hai goroutine cùng ghi một stream.

// errCommandsWaiting: next thức dậy vì có thể có lệnh chờ, không phải vì Agent
// gửi frame. Đây là tín hiệu cho vòng Connect, không phải lỗi của phiên.
var errCommandsWaiting = errors.New("có thể có lệnh chờ gửi xuống Agent")

// wakeCommands báo vòng Connect của stream này hỏi lệnh. Không bao giờ chờ:
// kênh giữ một tín hiệu, nên nhiều thông báo dồn gộp thành một lần hỏi. Tín
// hiệu tới khi vòng đang hỏi thì còn nằm lại và cho thêm đúng một lần nữa, vì
// lệnh mới có thể được tạo sau khi lần đang chạy đã đọc kho.
func (c *checkedStream) wakeCommands() { signal(c.commands) }

// signal đặt một tín hiệu vào kênh một chỗ wake mà không chờ; đã có tín hiệu nằm
// sẵn thì thôi.
func signal(wake chan<- struct{}) {
	select {
	case wake <- struct{}{}:
	default: // Đã có một tín hiệu chờ sẵn.
	}
}

// wakeAgent đánh thức mọi stream của một Agent mà tiến trình này đang giữ. Khác
// hai loại thông báo cũ, không gọi CheckSessions trước: FetchCommands, FetchPolicy và
// GetUninstallSecret tự kiểm phiên, và thông báo sai chỉ tốn một lần hỏi (LLD 9.3 mục 3).
//
// Tham số:
//   - agentID: Agent trong thông báo COMMAND_PENDING, POLICY_CHANGED hoặc
//     UNINSTALL_SECRET_CHANGED, UUID dạng chuẩn.
//   - wake:    việc cần đánh thức: wakeCommands, wakePolicies hoặc wakeSecret.
//
// Không làm gì khi Agent đang nối vào Gateway khác hoặc đang tắt.
func (s *SessionChecks) wakeAgent(agentID string, wake func(*checkedStream)) {
	for _, stream := range s.snapshot(agentID) {
		wake(stream)
	}
}

// acceptsCommands cho biết Agent có khai nhận ít nhất một loại lệnh không.
//
// Tham số:
//   - hello: Hello của phiên, do Agent tự khai.
//
// Trả false khi danh sách rỗng (Agent bản cũ) hoặc chỉ có giá trị mặc định của
// proto3. Trả true cả với số Gateway chưa biết: Agent Management mới là nơi
// quyết định loại nào gửi được.
func acceptsCommands(hello *uplink.Hello) bool {
	return slices.ContainsFunc(hello.GetSupportedCommands(), func(kind uplink.CommandKind) bool {
		return kind != uplink.CommandKind_COMMAND_KIND_UNSPECIFIED
	})
}

// deliverCommands lấy một lượt lệnh gửi được của phiên rồi đẩy từng frame Command
// xuống Agent. Chỉ vòng Connect gọi hàm này, vì nó ghi stream. Gateway không
// nhớ đã đẩy lệnh nào: frame mất thì lần đối chiếu sau lấy lại đúng lệnh đó, và
// Agent bỏ trùng theo mã lệnh.
//
// Tham số:
//   - ctx:    context của stream; Agent ngắt thì lời gọi dừng theo.
//   - stream: stream của phiên.
//   - ref:    Agent từ chứng chỉ và phiên do OpenSession cấp, không lấy từ frame.
//   - log:    logger đã gắn agent_id và session_id.
//
// Trả more = true khi Agent Management nói còn lệnh Chờ gửi mà gửi được ngay (LLD
// 9.4 mục 6.1): bên gọi đánh thức chính mình để hỏi lượt sau, và frame Agent gửi
// trong lúc đó vẫn được đọc xen kẽ. Lỗi là nil khi đã đẩy hết lượt, khi không còn
// lệnh nào, và cả khi không lấy được lệnh: phiên và luồng sự kiện không phụ thuộc
// đường lệnh, lần đối chiếu 60 giây sau hỏi lại. Chỉ trả lỗi khi ghi stream hỏng,
// lúc đó phiên phải kết thúc.
func (s *sessionServer) deliverCommands(ctx context.Context, stream uplink.AgentSession_ConnectServer, ref *am.SessionRef, log *slog.Logger) (more bool, err error) {
	callCtx, cancel := context.WithTimeout(ctx, s.amTimeout)
	defer cancel()
	fetched, err := s.commands.FetchCommands(callCtx, &am.FetchCommandsRequest{
		GatewayInstanceId: s.instanceID, // Agent Management kiểm tiến trình này giữ phiên.
		Session:           ref,          // Lệnh của Agent khác không bao giờ tới stream này.
	})
	if err != nil {
		log.WarnContext(ctx, "không lấy được lệnh chờ gửi", "err", err)
		return false, nil
	}
	for _, command := range fetched.GetCommands() {
		if err := stream.Send(&uplink.GatewayFrame{Body: &uplink.GatewayFrame_Command{Command: command}}); err != nil {
			return false, err
		}
		log.InfoContext(ctx, "đã đẩy lệnh xuống Agent", "command_id", command.GetCommandId())
	}
	return fetched.GetMore(), nil
}
