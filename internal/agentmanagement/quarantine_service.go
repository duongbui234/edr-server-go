package agentmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// quarantineService hiện thực AgentQuarantineService (LLD 9.4 mục 8.3): xem tệp cách ly, khôi phục, xem và gỡ
// ngoại lệ tệp. Chỉ API Gateway gọi được (bảng RPCPolicy); ở đây kiểm lại người dùng.
type quarantineService struct {
	am.UnimplementedAgentQuarantineServiceServer
	db        *sql.DB          // Pool role runtime.
	audit     *audit.Recorder  // Ghi kiểm toán cùng giao dịch với lệnh và ngoại lệ.
	downlink  *kgo.Client      // Phát gợi ý sau commit; nil thì chỉ còn lần đối chiếu 60 giây.
	log       *slog.Logger     // Chi tiết lỗi kho, vì phản hồi gRPC chỉ mang câu chung.
	metrics   *CommandMetrics  // Đếm lệnh kết thúc; nil thì không đếm.
	now       func() time.Time // Đồng hồ Agent Management, đồng hồ duy nhất để xét hạn của lệnh.
	lostAfter time.Duration    // Tham số của phép tính online dùng chung với trang Máy.
}

// errAgentNotVisible báo bản cài không có hoặc ngoài phạm vi nhóm của người gọi. Hai trường hợp trả giống nhau, để không
// dò được Máy của nhóm khác.
var errAgentNotVisible = errors.New("bản cài không có hoặc ngoài phạm vi")

// quarantineAgent là tình trạng một bản cài mà phần tệp cách ly cần biết.
type quarantineAgent struct {
	endedReason string // Vì sao không nhận lệnh được nữa; rỗng khi còn nhận được.
	restorable  bool   // Phiên gần nhất có khai lệnh khôi phục và danh sách ngoại lệ.
}

// readQuarantineAgent đọc tình trạng bản cài agentID trong giao dịch tx và kiểm nhóm hiện tại của nó nằm trong scope.
//
// Bên ghi phải khoá bản cài bằng lockAgent trước rồi mới gọi hàm này: gộp làm một câu thì phần đọc chứng chỉ dùng ảnh chụp
// từ trước lúc chờ khoá, và có thể tạo lệnh cho Agent vừa bị thu hồi.
//
// Trả errAgentNotVisible khi không có hoặc ngoài phạm vi; lỗi khác là lỗi database.
func readQuarantineAgent(ctx context.Context, tx *sql.Tx, scope adminScope, agentID uuid.UUID) (quarantineAgent, error) {
	var agent quarantineAgent
	var groupID uuid.UUID
	err := tx.QueryRowContext(ctx, `
		SELECT a.group_id, `+agentEndedReason+`, `+supportsRestore+`
		FROM agent a`+agentValidCertificate+`
		WHERE a.agent_id = $1`, agentID).Scan(&groupID, &agent.endedReason, &agent.restorable)
	switch {
	case errors.Is(err, sql.ErrNoRows), err == nil && !scope.contains(groupID):
		return quarantineAgent{}, errAgentNotVisible
	case err != nil:
		return quarantineAgent{}, fmt.Errorf("đọc tình trạng bản cài: %w", err)
	}
	return agent, nil
}

// lockAgent khoá dòng của bản cài agentID tới hết giao dịch. Khôi phục, gỡ ngoại lệ, vòng quét, mở phiên, lấy lệnh, báo cáo
// policy và thu hồi chứng chỉ đều khoá dòng này trước, nên chúng chạy lần lượt và danh sách ngoại lệ gửi Agent luôn khớp
// bảng ngoại lệ (LLD 9.4 mục 6.2). Không có bản cài thì không khoá gì, câu đọc sau sẽ thấy vắng. Trả lỗi database.
func lockAgent(ctx context.Context, tx *sql.Tx, agentID uuid.UUID) error {
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM agent WHERE agent_id = $1 FOR NO KEY UPDATE`, agentID); err != nil {
		return fmt.Errorf("khoá bản cài: %w", err)
	}
	return nil
}

// unavailable ghi lỗi kho vào log rồi trả UNAVAILABLE không kèm chi tiết. doing nói việc đang làm dở.
func (s *quarantineService) unavailable(ctx context.Context, doing string, err error) error {
	s.log.ErrorContext(ctx, "đường tệp cách ly gặp lỗi kho", "doing", doing, "err", err)
	return adminUnavailable()
}

// refuseRead ghi kiểm toán một lần xem bản cài không có hoặc ngoài phạm vi rồi trả NOT_FOUND, để người dò Máy của nhóm khác
// để lại dấu (LLD 9.4 mục 9). Không ghi được thì trả UNAVAILABLE.
//
// Tham số:
//   - event:   người thực hiện, IP và ID yêu cầu.
//   - agentID: bản cài đã hỏi, kể cả khi không có thật.
func (s *quarantineService) refuseRead(ctx context.Context, event audit.Event, agentID uuid.UUID) error {
	event = operationEvent(event, contract.AuditQuarantineRead, contract.AuditQuarantineObject, agentID.String())
	refusal := adminNotFound()
	event.Outcome, event.ReasonCode = "failure", rpcerr.Reason(refusal)
	if err := s.audit.Record(ctx, s.db, event); err != nil {
		return adminUnavailable() // Recorder đã ghi log và số đo.
	}
	return refusal
}

// refuseWrite ghi kiểm toán một lần khôi phục hoặc gỡ ngoại lệ bị từ chối, sau khi giao dịch nghiệp vụ đã huỷ, rồi trả
// refusal. Không ghi được thì vẫn từ chối, như huỷ lệnh: Recorder đã ghi log và số đo.
//
// Tham số:
//   - event:   người thực hiện, hành động và đối tượng.
//   - details: bằng chứng, đóng gói thành JSON.
//   - refusal: lỗi gRPC có reason; reason là mã lý do trong bản ghi.
func (s *quarantineService) refuseWrite(ctx context.Context, event audit.Event, details any, refusal error) error {
	event.Outcome, event.ReasonCode = "failure", rpcerr.Reason(refusal)
	raw, err := json.Marshal(details)
	if err != nil {
		return s.unavailable(ctx, "đóng gói bằng chứng kiểm toán", err)
	}
	event.Details = raw
	_ = s.audit.Record(ctx, s.db, event) // Quyết định từ chối giữ nguyên.
	return refusal
}

// quarantineRefused tạo lỗi FAILED_PRECONDITION với một trong bốn mã riêng của khôi phục (LLD 9.4 mục 8.4). API Gateway trả
// 409 cùng mã.
func quarantineRefused(reason, message string) error {
	return rpcerr.New(codes.FailedPrecondition, contract.Domain, reason, message)
}
