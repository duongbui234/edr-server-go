package agentmanagement

// Thử lại việc nâng cấp trên một Máy (06.21 mục 9.4). Agent nhớ phiên bản đã lỗi và không tự thử lại, kể cả sau khi khởi động
// lại; chỉ dấu retry_at mới hơn trong nội dung policy của riêng nó mới cho nó thử tiếp.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// upgradeRetryJoin nối sau upgradeStateJoin và cho ra vr.pending: Máy đang ở tình trạng mà Thử lại có tác dụng. Đó là đang
// lỗi, hoặc đã có lần thử mà phiên bản bị ngừng nên phải chờ: lần Thử lại bấm trước lúc ngừng thì hết tác dụng. Gói còn hay
// không xét riêng, vì người bấm phải được nghe đúng lý do. Nút trên trang và phép kiểm lúc bấm cùng dùng chỗ này.
const upgradeRetryJoin = `
	CROSS JOIN LATERAL (SELECT COALESCE(up.state = 'failed'
		OR up.state = 'waiting' AND vu.state = 'waiting' AND va.blocked = 'halted', false) AS pending) AS vr`

// upgradeRetryDetails là audit_events.details của agent_upgrade.retry (06.21 mục 13). Lần bị từ chối không có phần này.
type upgradeRetryDetails struct {
	MachineID string `json:"machine_id"`       // Máy của bản cài, vì đối tượng của bản ghi là bản cài.
	Version   string `json:"version"`          // Phiên bản được thử lại.
	Reason    string `json:"reason,omitempty"` // Lý do lỗi trước đó; vắng khi Máy chỉ đang chờ ở phiên bản bị ngừng.
}

// RetryUpgrade cho một Máy thử lại phiên bản đích mà nó đã lỗi, hoặc đang chờ vì phiên bản đó bị ngừng (06.21 mục 9.4). Chỉ
// nội dung policy của Agent này đổi, nên Máy khác không tải gì thêm. Dòng tiến độ về "đang chờ", và lần lỗi cũ thôi được đếm.
//
// Lỗi:
//   - PERMISSION_DENIED FORBIDDEN: không phải Administrator;
//   - INVALID_ARGUMENT INVALID_REQUEST: ID hay phiên bản sai khuôn;
//   - NOT_FOUND: không có Máy, bản cài không còn là bản hiện hành của Máy, hoặc nhóm của nó ngoài phạm vi;
//   - FAILED_PRECONDITION UPGRADE_NOT_FAILED: Máy không lỗi ở phiên bản đó, hoặc phiên bản đó không còn là đích;
//   - FAILED_PRECONDITION AGENT_VERSION_UNAVAILABLE: gói không còn trong danh mục;
//   - UNAVAILABLE: kho hoặc kiểm toán không ghi được.
//
// Mọi trường hợp lỗi đều không đổi gì. Lần bị từ chối có dòng kiểm toán thất bại, trừ khi actor sai khuôn.
func (s *agentUpgradeService) RetryUpgrade(ctx context.Context, req *am.RetryUpgradeRequest) (*am.RetryUpgradeResponse, error) {
	scope, event, err := authorizeAgentActor(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	event = operationEvent(event, contract.AuditUpgradeRetry, "agent", "")
	if id, err := parseMachineID(req.GetAgentId()); err == nil {
		event.ObjectID = id.String() // Chỉ ID đúng khuôn mới vào kiểm toán.
	}
	target, targetErr := parseLifecycleTarget(req.GetMachineId(), req.GetAgentId())
	_, versionErr := packagecontract.ParseVersion(req.GetVersion())
	switch {
	case !slices.Contains(upgradeRetriers, req.GetActor().GetRole()):
		return nil, s.refuse(ctx, event, adminForbidden())
	case targetErr != nil || versionErr != nil:
		return nil, s.refuse(ctx, event, adminInvalid())
	}
	refusal, err := s.retry(ctx, scope, event, target, req.GetVersion())
	if err != nil {
		return nil, s.unavailable(ctx, "thử lại việc nâng cấp", err)
	}
	if refusal != nil {
		return nil, s.refuse(ctx, event, refusal)
	}
	publishAgentDownlink(ctx, s.downlink, s.log, target.agentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED)
	return &am.RetryUpgradeResponse{}, nil
}

// upgradeRetriers là vai trò của agents.retry_upgrade (06.21 mục 13).
var upgradeRetriers = []string{iam.RoleAdministrator}

// retry chạy giao dịch của RetryUpgrade, khoá Máy, bản cài rồi dòng tiến độ, cùng thứ tự với báo cáo của Agent.
//
// Tham số:
//   - scope:   phạm vi nhóm của người gọi, so với nhóm hiện tại của bản cài.
//   - event:   bản ghi kiểm toán thành công, còn thiếu details.
//   - target:  Máy và bản cài đã kiểm khuôn.
//   - version: phiên bản người bấm đang thấy, ba số.
//
// Trả refusal khác nil khi không thử lại được, err khi kho hoặc kiểm toán lỗi. Cả hai trường hợp không có gì được ghi.
func (s *agentUpgradeService) retry(ctx context.Context, scope adminScope, event audit.Event, target lifecycleTarget, version string) (refusal, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	groupID, lifecycle, _, err := lockInstallation(ctx, tx, target)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return adminNotFound(), nil
	case err != nil:
		return nil, fmt.Errorf("khoá bản cài: %w", err)
	case !scope.contains(groupID), lifecycle != "active" && lifecycle != "lost": // Bản cài đã kết thúc thì trang đang xem đã cũ.
		return adminNotFound(), nil
	}
	// Vòng quét im lặng ghi bảng này mà không khoá bản cài, nên phải khoá chính dòng tiến độ rồi mới đọc.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM agent_upgrade WHERE agent_id = $1 AND version = $2 FOR UPDATE`, target.agentID, version); err != nil {
		return nil, fmt.Errorf("khoá dòng tiến độ nâng cấp: %w", err)
	}
	var (
		pending, available bool
		reason             sql.NullString
		retryAt            time.Time
	)
	err = tx.QueryRowContext(ctx, `
		SELECT vr.pending, vc.version IS NOT NULL, vu.reason,
		       -- Agent so theo mili giây, và chỉ thử lại khi dấu mới lớn hơn dấu nó nhớ. Đồng hồ PostgreSQL có thể vừa lùi, nên
		       -- dấu mới phải lớn hơn cả dấu cũ lẫn lần ngừng đang mở, không chỉ bằng giờ hiện tại.
		       GREATEST(date_trunc('milliseconds', statement_timestamp()),
		                date_trunc('milliseconds', vu.retry_at) + interval '1 millisecond',
		                date_trunc('milliseconds', vh.halted_at) + interval '1 millisecond')
		FROM agent a`+upgradeStateJoin+upgradeRetryJoin+`
		WHERE a.agent_id = $1 AND vt.target = $2`, target.agentID, version).Scan(&pending, &available, &reason, &retryAt)
	switch {
	case errors.Is(err, sql.ErrNoRows), err == nil && !pending:
		return upgradeNotFailed(), nil
	case err != nil:
		return nil, fmt.Errorf("đọc tình trạng nâng cấp: %w", err)
	case !available:
		return groupRefused(contract.AgentVersionUnavailable, "Phiên bản này không còn trong kho gói."), nil
	}
	content, err := marshalFragment(&uplink.AgentVersionV1{RetryAtUnixMs: retryAt.UnixMilli()})
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_upgrade
		SET state = 'waiting', reason = NULL, detail = NULL, finished_at = NULL, counted = false,
		    retry_at = $3, retry_content = $4, changed_at = statement_timestamp()
		WHERE agent_id = $1 AND version = $2`, target.agentID, version, retryAt, content); err != nil {
		return nil, fmt.Errorf("ghi lần thử lại: %w", err)
	}
	if err := writeAuditDetails(ctx, tx, s.audit, event, upgradeRetryDetails{
		MachineID: target.machineID.String(), Version: version, Reason: reason.String,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit lần thử lại: %w", err)
	}
	return nil, nil
}

// upgradeNotFailed báo không có gì để thử lại: Máy không lỗi ở phiên bản đó, vừa được người khác bấm Thử lại, hoặc đích đã đổi.
func upgradeNotFailed() error {
	return groupRefused(contract.UpgradeNotFailed, "Máy không lỗi ở phiên bản này.")
}

// refuse ghi kiểm toán thất bại cho một thao tác bị từ chối rồi trả chính lỗi đó. Ghi hỏng thì vẫn từ chối; Recorder tự báo
// vận hành.
//
// Tham số:
//   - event: người thực hiện, hành động và đối tượng đã điền.
//   - err:   lỗi sẽ trả cho người gọi; reason của nó thành mã lý do kiểm toán.
func (s *agentUpgradeService) refuse(ctx context.Context, event audit.Event, err error) error {
	event.Outcome, event.ReasonCode = "failure", rpcerr.Reason(err)
	_ = s.audit.Record(ctx, s.db, event) // Recorder đã báo lỗi ghi; thao tác vẫn bị từ chối.
	return err
}
