package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Phép chiếu của Console. Khoá công khai và hash token chỉ dùng trong Enroll.
const adminEnrollmentStatus = `CASE WHEN r.status = 'pending' AND r.expires_at <= statement_timestamp()
	THEN 'expired' ELSE r.status END`

// adminEnrollmentSelect đọc hồ sơ cùng bản cài cũ, token và hai nhóm, theo thứ tự scanAdminEnrollment.
// Nhóm của bản cài cũ (g) là nhóm hiện tại của nó, không phải nhóm lưu lúc tạo
// hồ sơ: Máy có thể đã được chuyển trong lúc chờ, và người chỉ có nhóm mới không
// được thấy tên nhóm cũ (LLD 9.3 mục 22.4). r.target_group_id chỉ để phát hiện lệch.
const adminEnrollmentSelect = `
	SELECT r.request_id, r.machine_id, ` + adminEnrollmentStatus + `,
	       r.created_at, r.expires_at, r.decided_at, r.issued_agent_id, r.token_failure_reason,
	       a.agent_id, a.install_id, a.hostname, a.os_version, a.agent_version, a.lifecycle,
	       g.group_id, g.name, g.created_at, r.target_group_id,
	       r.install_id, r.hostname, r.os_version, r.agent_version, r.token_id,
	       incoming.group_id, incoming.name, incoming.created_at, t.group_id
	FROM enrollment_request r
	JOIN agent a ON a.agent_id = r.target_agent_id
	JOIN agent_group g ON g.group_id = a.group_id
	JOIN enrollment_token t ON t.token_id = r.token_id
	JOIN agent_group incoming ON incoming.group_id = r.incoming_group_id`

// ListEnrollmentRequests trả các hồ sơ mà actor đã kiểm có cả nhóm hiện tại
// của bản cài cũ lẫn nhóm của token.
// req chứa bộ lọc Máy, trạng thái và cursor. Lỗi quyền, bộ lọc hoặc đọc DB
// được trả bằng mã hợp đồng quản trị.
func (s *administrationService) ListEnrollmentRequests(ctx context.Context, req *am.ListEnrollmentRequestsRequest) (*am.ListEnrollmentRequestsResponse, error) {
	scope, _, err := authorizeAdmin(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	var machineID uuid.NullUUID
	if req.GetMachineId() != "" {
		id, err := uuid.Parse(req.GetMachineId())
		if err != nil || id == uuid.Nil {
			return nil, adminInvalid()
		}
		machineID = uuid.NullUUID{UUID: id, Valid: true}
	}
	state := req.GetStatus()
	switch state {
	case "":
		state = "pending"
	case "pending", "approved", "rejected", "expired", "stale", "token_unusable":
	default:
		return nil, adminInvalid()
	}
	filter := "enrollment-requests/" + machineID.UUID.String() + "/" + state
	n, after, err := adminPage(req.GetLimit(), req.GetCursor(), filter)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, adminEnrollmentSelect+`
		WHERE ($1 OR (a.group_id = ANY($2::uuid[]) AND r.incoming_group_id = ANY($2::uuid[]) AND t.group_id = ANY($2::uuid[])))
		  AND ($3::uuid IS NULL OR r.machine_id = $3)
		  AND ($4::timestamptz IS NULL OR r.created_at < $4 OR (r.created_at = $4 AND r.request_id > $5))
		  AND (`+adminEnrollmentStatus+`) = $6
		ORDER BY r.created_at DESC, r.request_id LIMIT $7`, scope.all, scope.groups, machineID, after.pageStart(), after.ID, state, n+1)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = rows.Close() }()
	out := &am.ListEnrollmentRequestsResponse{}
	for rows.Next() {
		record, err := scanAdminEnrollment(rows)
		if err != nil {
			return nil, adminUnavailable()
		}
		if len(out.Items) == n {
			last := out.Items[n-1]
			out.NextCursor = nextAdminCursor(last.GetCreatedAt().AsTime(), last.GetRequestId(), filter)
			break
		}
		out.Items = append(out.Items, record.request)
	}
	if rows.Err() != nil {
		return nil, adminUnavailable()
	}
	return out, nil
}

// GetEnrollmentRequest tra ID từ req và kiểm phạm vi trên cả hai nhóm.
// Trả 404 nếu vắng, 403 nếu thiếu quyền, hoặc bản chiếu đọc cho Console.
func (s *administrationService) GetEnrollmentRequest(ctx context.Context, req *am.GetEnrollmentRequestRequest) (*am.GetEnrollmentRequestResponse, error) {
	scope, _, err := authorizeAdmin(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.GetRequestId())
	if err != nil || id == uuid.Nil {
		return nil, adminInvalid()
	}
	record, err := readAdminEnrollment(s.db.QueryRowContext(ctx, adminEnrollmentSelect+` WHERE r.request_id = $1`, id), scope)
	if err != nil {
		return nil, err
	}
	return &am.GetEnrollmentRequestResponse{Request: record.request}, nil
}

// RejectEnrollmentRequest chỉ đóng yêu cầu mà Administrator vừa xem. Khoá
// theo install ID, Máy và hồ sơ để quyết định nhất quán với Enroll và duyệt.
// Không so nhóm: Máy vừa được chuyển nhóm thì người có nhóm mới vẫn từ chối
// được ngay (LLD 9.3 mục 22.4).
func (s *administrationService) RejectEnrollmentRequest(ctx context.Context, req *am.RejectEnrollmentRequestRequest) (*am.RejectEnrollmentRequestResponse, error) {
	scope, event, err := authorizeAdmin(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	id, idErr := uuid.Parse(req.GetRequestId())
	expected, agentErr := uuid.Parse(req.GetExpectedAgentId())
	if idErr != nil || agentErr != nil || id == uuid.Nil || expected == uuid.Nil {
		return nil, adminInvalid()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = tx.Rollback() }()
	record, err := lockAdminEnrollment(ctx, tx, id, scope)
	if err != nil {
		return nil, err
	}
	result := record.request
	if result.GetPrevious().GetAgentId() != expected.String() {
		return nil, adminEnrollmentConflict(contract.ApprovalStale)
	}
	switch result.GetStatus() {
	case "rejected":
		return &am.RejectEnrollmentRequestResponse{Request: result}, nil
	case "stale":
		return nil, adminEnrollmentConflict(contract.ApprovalStale)
	case "expired":
		if result.GetDecidedAt() != nil {
			return nil, adminEnrollmentConflict(contract.ApprovalExpired)
		}
	case "pending":
	default:
		return nil, adminEnrollmentConflict(contract.ApprovalAlreadyDecided)
	}
	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, adminUnavailable()
	}
	if !now.Before(result.GetExpiresAt().AsTime()) {
		if expireEnrollmentRequest(ctx, tx, s.audit, id, now) != nil || tx.Commit() != nil {
			return nil, adminUnavailable()
		}
		return nil, adminEnrollmentConflict(contract.ApprovalExpired)
	}
	// Bản cài cũ đã kết thúc thì không còn gì để thay, hồ sơ đã xem không còn khớp.
	if result.Previous.Lifecycle != "active" && result.Previous.Lifecycle != "lost" {
		return nil, adminEnrollmentConflict(contract.ApprovalStale)
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE enrollment_request SET status = 'rejected', decided_at = $2, decided_by = $3 WHERE request_id = $1`,
		id, now, event.ActorID)
	event.OccurredAt = now
	if err != nil || s.audit.Write(ctx, tx, operationEvent(event, "enrollment_request.reject", "enrollment_request", id.String())) != nil || tx.Commit() != nil {
		return nil, adminUnavailable()
	}
	result.Status, result.DecidedAt = "rejected", timestamppb.New(now)
	return &am.RejectEnrollmentRequestResponse{Request: result}, nil
}

// lockAdminEnrollment tìm khoá từ ID hồ sơ, rồi giữ install ID, Máy và dòng
// hồ sơ tới lúc tx kết thúc. Đọc lại trạng thái và phạm vi sau khi chờ khoá.
// Trả lỗi 404 khi không có hồ sơ, 403 khi ngoài nhóm và 503 khi DB lỗi.
func lockAdminEnrollment(ctx context.Context, tx *sql.Tx, id uuid.UUID, scope adminScope) (adminEnrollmentRecord, error) {
	var installID, machineID uuid.UUID
	err := tx.QueryRowContext(ctx, `SELECT install_id, machine_id FROM enrollment_request WHERE request_id = $1`, id).
		Scan(&installID, &machineID)
	if errors.Is(err, sql.ErrNoRows) {
		return adminEnrollmentRecord{}, adminNotFound()
	}
	if err != nil || lockEnrollKey(ctx, tx, "install-id", installID.String()) != nil || lockMachine(ctx, tx, machineID) != nil {
		return adminEnrollmentRecord{}, adminUnavailable()
	}
	return readAdminEnrollment(tx.QueryRowContext(ctx, adminEnrollmentSelect+` WHERE r.request_id = $1 FOR UPDATE OF r`, id), scope)
}

// adminEnrollmentConflict tạo mã 409 cho trạng thái hay Agent cần thay đã đổi.
func adminEnrollmentConflict(reason string) error {
	return rpcerr.New(codes.FailedPrecondition, contract.Domain, reason, "Hồ sơ đăng ký không còn khớp quyết định.")
}

type adminEnrollmentRecord struct {
	request    *am.EnrollmentRequest // Bản chiếu an toàn để trả Console; nhóm của bản cài cũ là nhóm hiện tại.
	savedGroup uuid.UUID             // Nhóm của bản cài cũ lưu trong hồ sơ. Khác nhóm hiện tại là Máy đã được chuyển. Không trả ra ngoài.
	tokenGroup uuid.UUID             // Nhóm thực của token được liên kết.
}

// readAdminEnrollment đọc row theo ID và kiểm phạm vi theo nhóm hiện tại của
// bản cài cũ cùng nhóm của token. Không kiểm nhóm lưu trong hồ sơ, nếu không
// người chỉ có nhóm mới bị chặn. Trả lỗi quản trị thay cho lỗi SQL thô.
func readAdminEnrollment(row *sql.Row, scope adminScope) (adminEnrollmentRecord, error) {
	record, err := scanAdminEnrollment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return adminEnrollmentRecord{}, adminNotFound()
	}
	if err != nil {
		return adminEnrollmentRecord{}, adminUnavailable()
	}
	if !scope.contains(record.tokenGroup) ||
		!scope.contains(uuid.MustParse(record.request.Previous.Group.GroupId)) ||
		!scope.contains(uuid.MustParse(record.request.Incoming.Group.GroupId)) {
		return adminEnrollmentRecord{}, adminForbidden()
	}
	return record, nil
}

// scanAdminEnrollment chỉ đọc các cột an toàn từ câu chiếu adminEnrollmentSelect.
func scanAdminEnrollment(row interface{ Scan(...any) error }) (adminEnrollmentRecord, error) {
	out := &am.EnrollmentRequest{
		ConflictReason: "MACHINE_GUID_CONFLICT", // Ticket 16 chỉ tạo hồ sơ khi trùng GUID.
		Previous:       &am.PreviousEnrollmentInstallation{Group: &am.AgentGroup{}},
		Incoming:       &am.IncomingEnrollmentInstallation{Group: &am.AgentGroup{}},
	}
	record := adminEnrollmentRecord{request: out}
	old, incoming := out.Previous, out.Incoming
	var created, expires, oldGroupCreated, incomingGroupCreated time.Time
	var decided sql.NullTime
	var issued, failure sql.NullString
	if err := row.Scan(&out.RequestId, &out.MachineId, &out.Status, &created, &expires, &decided, &issued, &failure,
		&old.AgentId, &old.InstallId, &old.Hostname, &old.OsVersion, &old.AgentVersion, &old.Lifecycle,
		&old.Group.GroupId, &old.Group.Name, &oldGroupCreated, &record.savedGroup,
		&incoming.InstallId, &incoming.Hostname, &incoming.OsVersion, &incoming.AgentVersion, &incoming.TokenId,
		&incoming.Group.GroupId, &incoming.Group.Name, &incomingGroupCreated, &record.tokenGroup); err != nil {
		return adminEnrollmentRecord{}, err
	}
	out.CreatedAt, out.ExpiresAt = timestamppb.New(created), timestamppb.New(expires)
	if decided.Valid {
		out.DecidedAt = timestamppb.New(decided.Time)
	}
	out.IssuedAgentId, out.TokenFailureReason = issued.String, failure.String
	old.Group.CreatedAt = timestamppb.New(oldGroupCreated)
	incoming.Group.CreatedAt = timestamppb.New(incomingGroupCreated)
	return record, nil
}
