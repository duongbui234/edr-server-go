package agentmanagement

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// lifecycleService hiện thực AgentLifecycleService (LLD 9.7 mục 8.3): huỷ đăng ký, lấy mã gỡ, cấp lại bí mật mã gỡ. Chỉ
// API Gateway gọi được (bảng RPCPolicy); ở đây kiểm lại người dùng.
type lifecycleService struct {
	am.UnimplementedAgentLifecycleServiceServer
	db       *sql.DB           // Pool role runtime.
	audit    *audit.Recorder   // Kiểm toán nằm cùng giao dịch: không ghi được thì không làm (Q22, Q30).
	downlink *kgo.Client       // Phát gợi ý sau commit; nil thì chỉ còn vòng đối chiếu của Gateway.
	log      *slog.Logger      // Chi tiết lỗi kho, vì phản hồi gRPC chỉ mang câu chung.
	metrics  *CommandMetrics   // Đếm lệnh kết thúc theo bản cài; nil thì không đếm.
	secrets  *UninstallSecrets // Mã hoá và mở bí mật mã gỡ.
}

// lifecycleWriters là vai trò của agents.unenroll và uninstall_codes.write (Q8, Đ11).
var lifecycleWriters = []string{iam.RoleAdministrator}

// lifecycleTarget là đích của một thao tác, đã qua kiểm khuôn dạng.
type lifecycleTarget struct {
	machineID, agentID uuid.UUID
}

// parseLifecycleTarget đọc hai ID từ đường dẫn quản trị. Trả INVALID_REQUEST khi sai khuôn.
func parseLifecycleTarget(machineID, agentID string) (lifecycleTarget, error) {
	machine, err := parseMachineID(machineID)
	if err != nil {
		return lifecycleTarget{}, err
	}
	agent, err := parseMachineID(agentID)
	if err != nil {
		return lifecycleTarget{}, err
	}
	return lifecycleTarget{machineID: machine, agentID: agent}, nil
}

// unavailable ghi lỗi kho vào log rồi trả UNAVAILABLE không kèm chi tiết. doing nói việc đang làm dở. err không được mang
// giá trị cột của bảng agent: lỗi PostgreSQL có thể kèm cả hàng, trong đó có bí mật đã mã hoá.
func (s *lifecycleService) unavailable(ctx context.Context, doing string, err error) error {
	s.log.ErrorContext(ctx, "đường vòng đời Agent gặp lỗi kho", "doing", doing, "err", err)
	return adminUnavailable()
}

// refuse ghi kiểm toán thất bại cho một thao tác bị từ chối rồi trả chính lỗi đó. Ghi hỏng thì vẫn từ chối; Recorder tự
// báo vận hành (06.23 mục 4).
//
// Tham số:
//   - event: người thực hiện, hành động và đối tượng đã điền, không kèm nội dung chưa kiểm.
//   - err:   lỗi sẽ trả cho người gọi; reason của nó thành mã lý do kiểm toán.
func (s *lifecycleService) refuse(ctx context.Context, event audit.Event, err error) error {
	event.Outcome, event.ReasonCode = "failure", rpcerr.Reason(err)
	_ = s.audit.Record(ctx, s.db, event) // Recorder đã báo lỗi ghi; thao tác vẫn bị từ chối.
	return err
}

// lockInstallation khoá Máy rồi bản cài, cùng thứ tự với đăng ký, duyệt cài lại và áp tin gỡ (LLD 9.7 mục 3.2), nên các
// việc đó chạy lần lượt trên một Máy.
//
// Tham số:
//   - tx:     giao dịch của bên gọi; giữ khoá tới commit hoặc rollback.
//   - target: Máy và bản cài phải thuộc nhau.
//
// Trả nhóm hiện tại, vòng đời đang lưu và giờ PostgreSQL đọc **sau** khi có khoá. sql.ErrNoRows khi không có cặp này;
// lỗi khác là lỗi database.
func lockInstallation(ctx context.Context, tx *sql.Tx, target lifecycleTarget) (groupID uuid.UUID, lifecycle string, now time.Time, err error) {
	if err := lockMachine(ctx, tx, target.machineID); err != nil {
		return uuid.Nil, "", time.Time{}, err
	}
	err = tx.QueryRowContext(ctx, `
		SELECT group_id, lifecycle::text FROM agent
		WHERE agent_id = $1 AND machine_id = $2 FOR NO KEY UPDATE`, target.agentID, target.machineID).Scan(&groupID, &lifecycle)
	if err != nil {
		return uuid.Nil, "", time.Time{}, err
	}
	// Câu riêng: đặt chung với câu khoá thì PostgreSQL lấy giờ trước khi chờ khoá.
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return uuid.Nil, "", time.Time{}, err
	}
	return groupID, lifecycle, now, nil
}
