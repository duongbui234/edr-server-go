package agentmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// Tên trong bản ghi kiểm toán của việc chuyển Máy (LLD 9.3 mục 25). Người vận hành lọc đúng chuỗi này để làm lại các
// lần chuyển sau khi khôi phục database (mục 27.3), nên không đổi.
const (
	auditMachineMove   = "machine.move"
	auditMachineObject = "machine" // object_id là Machine ID.
)

// errGroupGone báo nhóm đích không có hoặc đã xoá.
var errGroupGone = errors.New("nhóm đích không còn dùng")

// lockLiveGroup giữ nhóm id khỏi bị xoá tới khi tx kết thúc (LLD 9.3 mục 20.2). Mọi đường đưa Máy hay token vào một
// nhóm phải gọi nó, vì khoá ngoại không giúp được: xoá nhóm chỉ ghi deleted_at, dòng nhóm vẫn còn.
//
// Bên xoá giữ FOR UPDATE nên hai bên chờ nhau. Bên này tới trước thì bên xoá đếm thấy Máy hay token mới và từ chối.
// Bên xoá commit trước thì PostgreSQL xét lại điều kiện sau khi chờ và câu này không ra dòng nào.
//
// Trả true khi nhóm còn dùng và đã giữ khoá; false khi không có hoặc đã xoá; lỗi khi PostgreSQL lỗi hoặc ctx hết hạn.
func lockLiveGroup(ctx context.Context, tx *sql.Tx, id uuid.UUID) (bool, error) {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM agent_group WHERE group_id = $1 AND deleted_at IS NULL FOR KEY SHARE`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("khoá nhóm đích: %w", err)
	}
	return true, nil
}

// machineMove là yêu cầu chuyển Máy đã kiểm khuôn dạng.
type machineMove struct {
	target   uuid.UUID            // Nhóm đích.
	agentIDs []string             // Bản cài cần chuyển, UUID dạng chuẩn, không trùng, theo thứ tự yêu cầu.
	from     map[string]uuid.UUID // Nhóm người dùng đang thấy của từng bản cài.
}

// checkMachineMove kiểm khuôn dạng yêu cầu trước khi mở giao dịch. Trả INVALID_REQUEST khi không có Máy, quá
// contract.MaxMovedMachines, UUID sai, thiếu nhóm đang thấy, hoặc một bản cài xuất hiện hai lần.
func checkMachineMove(req *am.MoveMachinesRequest) (machineMove, error) {
	target, err := parseMachineID(req.GetTargetGroupId()) // Cùng dạng UUID với mọi ID nhận từ API.
	if err != nil {
		return machineMove{}, err
	}
	if n := len(req.GetItems()); n == 0 || n > contract.MaxMovedMachines {
		return machineMove{}, adminInvalid()
	}
	in := machineMove{target: target, from: make(map[string]uuid.UUID, len(req.GetItems()))}
	for _, item := range req.GetItems() {
		agentID, err := parseMachineID(item.GetAgentId())
		if err != nil {
			return machineMove{}, err
		}
		from, err := parseMachineID(item.GetFromGroupId())
		if err != nil {
			return machineMove{}, err
		}
		id := agentID.String()
		if _, duplicated := in.from[id]; duplicated {
			return machineMove{}, adminInvalid()
		}
		in.agentIDs, in.from[id] = append(in.agentIDs, id), from
	}
	return in, nil
}

// MoveMachines chuyển 1–100 Máy sang một nhóm (LLD 9.3 mục 22.4). Người gọi là Administrator có cả nhóm cũ lẫn nhóm
// mới trong phạm vi. Mọi Máy và kiểm toán của chúng nằm trong một giao dịch: kiểm toán lỗi thì không Máy nào chuyển.
//
// Máy đã chuyển nhận policy của nhóm mới. Sự kiện đã nhận, lệnh đang chờ và bản cài cũ của Máy không đổi.
//
// Trả đúng một kết quả cho mỗi bản cài, theo thứ tự yêu cầu; không Máy nào chuyển được vẫn là thành công. Lỗi:
//   - PERMISSION_DENIED FORBIDDEN: sai vai trò, hoặc nhóm đích ngoài phạm vi; có ghi kiểm toán;
//   - INVALID_ARGUMENT INVALID_REQUEST: như checkMachineMove;
//   - NOT_FOUND: nhóm đích không có hoặc đã xoá;
//   - UNAVAILABLE: kho hoặc kiểm toán không ghi được, chưa Máy nào chuyển.
func (s *policyService) MoveMachines(ctx context.Context, req *am.MoveMachinesRequest) (*am.MoveMachinesResponse, error) {
	scope, event, err := authorizeAgentActor(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	in, invalid := checkMachineMove(req)
	if req.GetActor().GetRole() != iam.RoleAdministrator || invalid == nil && !scope.contains(in.target) {
		return nil, s.refuseMachineMove(ctx, event, in.target)
	}
	if invalid != nil {
		return nil, invalid
	}
	items, moved, err := s.moveMachines(ctx, scope, event, in)
	switch {
	case errors.Is(err, errGroupGone):
		return nil, adminNotFound()
	case err != nil:
		return nil, s.unavailable(ctx, "chuyển Máy sang nhóm khác", err)
	}
	// Chỉ báo sau commit: báo sớm hơn thì Gateway có thể hỏi và vẫn nhận policy của nhóm cũ. Thông báo mất thì lần đối
	// chiếu 60 giây bù.
	s.notices.agentsMoved(moved)
	return &am.MoveMachinesResponse{Items: items}, nil
}

// moveMachines chạy giao dịch chuyển Máy theo thứ tự khoá của LLD 9.3 mục 20.2: nhóm đích, rồi các bản cài theo ID.
// Giữ chỗ sự kiện khoá cùng dòng agent, nên mỗi bản ghi mang trọn nhóm cũ hoặc trọn nhóm mới.
//
// Tham số:
//   - scope: phạm vi nhóm của người gọi.
//   - event: phần chung của bản ghi kiểm toán, đã có người thực hiện.
//   - in:    yêu cầu đã kiểm; nhóm đích đã nằm trong scope.
//
// Trả kết quả từng bản cài theo thứ tự yêu cầu và ID các bản cài đã chuyển. Trả errGroupGone khi nhóm đích không còn;
// lỗi khác là lỗi kho hoặc kiểm toán, và không có gì được ghi.
func (s *policyService) moveMachines(ctx context.Context, scope adminScope, event audit.Event, in machineMove) ([]*am.MovedMachine, []uuid.UUID, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if live, err := lockLiveGroup(ctx, tx, in.target); err != nil {
		return nil, nil, err
	} else if !live {
		return nil, nil, errGroupGone
	}
	// Cùng thứ tự với tạo lệnh, để hai yêu cầu chung vài Máy không khoá chéo nhau.
	if _, err := tx.ExecContext(ctx, `
		SELECT agent_id FROM agent WHERE agent_id = ANY($1::uuid[]) ORDER BY agent_id FOR NO KEY UPDATE`, in.agentIDs); err != nil {
		return nil, nil, fmt.Errorf("khoá bản cài: %w", err)
	}
	known, err := readMovableMachines(ctx, tx, scope, in.agentIDs)
	if err != nil {
		return nil, nil, err
	}

	items := make([]*am.MovedMachine, 0, len(in.agentIDs))
	// record ghi một dòng kiểm toán trong cùng giao dịch; tham số như machineMoveEvent.
	record := func(machineID, reason string, details machineMoveDetails) error {
		row, err := machineMoveEvent(event, machineID, reason, details)
		if err != nil {
			return err
		}
		return s.audit.Write(ctx, tx, row)
	}
	var moved []uuid.UUID
	var movedIDs, denied []string // denied: ngoài phạm vi hoặc không có thật.
	for _, id := range in.agentIDs {
		machine, ok := known[id]
		if !ok {
			denied = append(denied, id)
			items = append(items, &am.MovedMachine{AgentId: id, Result: contract.MoveOutOfScope})
			continue
		}
		item := &am.MovedMachine{AgentId: id, Hostname: machine.hostname, GroupId: machine.group.String()}
		switch {
		case !machine.current:
			item.Result = contract.MoveEnded
		case machine.group == in.target: // Xét trước conflict, để gửi lại cùng yêu cầu không báo nhầm có người khác chuyển.
			item.Result = contract.MoveUnchanged
		case machine.group != in.from[id]:
			item.Result = contract.MoveConflict
		default:
			item.Result, item.GroupId = contract.MoveMoved, in.target.String()
			moved, movedIDs = append(moved, machine.agentID), append(movedIDs, id)
			if err := record(machine.machineID.String(), "", machineMoveDetails{
				AgentID: id, FromGroupID: machine.group.String(), ToGroupID: in.target.String(),
			}); err != nil {
				return nil, nil, err
			}
		}
		items = append(items, item)
	}
	if len(denied) > 0 {
		// Một dòng cho cả yêu cầu, nên ID các bản cài nằm trong details.
		if err := record("", contract.AuditReasonOutOfScope, machineMoveDetails{AgentIDs: denied, ToGroupID: in.target.String()}); err != nil {
			return nil, nil, err
		}
	}
	if len(moved) > 0 {
		// group_changed_at là một trong các mốc tính Máy chậm: Máy vừa chuyển có 5 phút để áp policy của nhóm mới. Nó cũng không
		// được sớm hơn lần xác nhận hạ của nhóm đích: đồng hồ PostgreSQL vừa lùi mà chỉ ghi giờ hiện tại thì Máy vào sau lần
		// xác nhận lại tự hạ khi giờ thật tới nơi (06.21 mục 4.1). Câu này chạy sau lockLiveGroup nên thấy lần xác nhận vừa commit.
		// GREATEST bỏ qua NULL, tức nhóm chưa ai xác nhận.
		if _, err := tx.ExecContext(ctx, `
			UPDATE agent SET group_id = $1, group_changed_at = GREATEST(statement_timestamp(),
			    (SELECT downgrade_confirmed_at FROM agent_group_version_target WHERE group_id = $1))
			WHERE agent_id = ANY($2::uuid[])`, in.target, movedIDs); err != nil {
			return nil, nil, fmt.Errorf("đổi nhóm của bản cài: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit chuyển nhóm: %w", err)
	}
	return items, moved, nil
}

// movableMachine là một bản cài trong phạm vi người gọi, đọc sau khi đã giữ khoá dòng.
type movableMachine struct {
	agentID, machineID uuid.UUID
	hostname           string    // Tên Máy đang lưu.
	group              uuid.UUID // Nhóm hiện tại.
	current            bool      // Còn là Agent hiện hành của Máy, tức active hoặc lost.
}

// readMovableMachines đọc các bản cài agentIDs mà scope được thấy, theo agent_id. Tách khỏi câu khoá: gộp làm một thì
// phải dựa vào việc PostgreSQL đọc lại dòng sau khi chờ. Bản cài không có hoặc ngoài phạm vi thì vắng mặt, không nói
// rõ là trường hợp nào. Trả lỗi khi PostgreSQL lỗi.
func readMovableMachines(ctx context.Context, tx *sql.Tx, scope adminScope, agentIDs []string) (map[string]movableMachine, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT agent_id, machine_id, hostname, group_id, lifecycle IN ('active', 'lost')
		FROM agent WHERE agent_id = ANY($1::uuid[])`, agentIDs)
	if err != nil {
		return nil, fmt.Errorf("đọc bản cài: %w", err)
	}
	defer func() { _ = rows.Close() }()
	known := make(map[string]movableMachine, len(agentIDs))
	for rows.Next() {
		var machine movableMachine
		if err := rows.Scan(&machine.agentID, &machine.machineID, &machine.hostname, &machine.group, &machine.current); err != nil {
			return nil, fmt.Errorf("đọc một bản cài: %w", err)
		}
		if scope.contains(machine.group) {
			known[machine.agentID.String()] = machine
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt bản cài: %w", err)
	}
	return known, nil
}

// machineMoveDetails là audit_events.details của machine.move. Trường vắng không xuất hiện trong bản ghi.
type machineMoveDetails struct {
	AgentID     string   `json:"agent_id,omitempty"`      // Bản cài đã chuyển.
	FromGroupID string   `json:"from_group_id,omitempty"` // Nhóm cũ, để biết sự kiện trước lúc này thuộc nhóm nào.
	ToGroupID   string   `json:"to_group_id,omitempty"`   // Nhóm mới; vắng khi người thiếu quyền gửi yêu cầu sai khuôn dạng.
	AgentIDs    []string `json:"agent_ids,omitempty"`     // Các bản cài bị từ chối vì ngoài phạm vi.
}

// machineMoveEvent dựng bản ghi kiểm toán machine.move.
//
// Tham số:
//   - event:     phần chung, đã có người thực hiện, IP và ID yêu cầu.
//   - machineID: Máy đã chuyển; rỗng khi bản ghi nói về cả yêu cầu.
//   - reason:    mã lý do khi thất bại; rỗng là thành công.
//   - details:   nhóm cũ, nhóm mới và các bản cài liên quan.
func machineMoveEvent(event audit.Event, machineID, reason string, details machineMoveDetails) (audit.Event, error) {
	raw, err := json.Marshal(details)
	if err != nil {
		return audit.Event{}, fmt.Errorf("đóng gói bằng chứng kiểm toán: %w", err)
	}
	event = operationEvent(event, auditMachineMove, auditMachineObject, machineID)
	event.Details = raw
	if reason != "" {
		event.Outcome, event.ReasonCode = "failure", reason
	}
	return event, nil
}

// refuseMachineMove ghi kiểm toán một yêu cầu bị từ chối vì quyền, để người thử chuyển Máy sang nhóm mình không quản
// để lại dấu.
//
// Tham số:
//   - event:  người thực hiện, IP và ID yêu cầu.
//   - target: nhóm đích đã yêu cầu; uuid.Nil khi yêu cầu còn sai khuôn dạng.
//
// Trả FORBIDDEN, hoặc UNAVAILABLE khi không ghi được kiểm toán.
func (s *policyService) refuseMachineMove(ctx context.Context, event audit.Event, target uuid.UUID) error {
	var details machineMoveDetails
	if target != uuid.Nil {
		details.ToGroupID = target.String()
	}
	event, err := machineMoveEvent(event, "", iam.Forbidden, details)
	if err != nil {
		return s.unavailable(ctx, "từ chối chuyển Máy", err)
	}
	if err := s.audit.Record(ctx, s.db, event); err != nil {
		return adminUnavailable() // Recorder đã ghi log và số đo.
	}
	return adminForbidden()
}
