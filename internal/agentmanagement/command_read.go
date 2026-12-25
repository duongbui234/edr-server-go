package agentmanagement

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// commandColumns là các cột của hồ sơ lệnh, theo thứ tự scanCommand đọc. Tên Máy
// và nhóm lấy ở bản cài hiện tại (Đ6), nên lệnh cũ đi theo Máy khi chuyển nhóm. Câu
// dùng nó phải đọc từ commandSource.
const commandColumns = `cmd.command_id, cmd.batch_id, cmd.kind, cmd.scan_mode, cmd.state, cmd.agent_id, a.machine_id, a.hostname, a.group_id,
	cmd.created_by_name, cmd.created_at, cmd.expires_at, cmd.sent_at, cmd.received_at, cmd.started_at, cmd.finished_at,
	cmd.ended_at, cmd.last_activity_at, cmd.scan_id, cmd.num_files, cmd.num_detections, cmd.reason, cmd.detail,
	cmd.cancel_reason, cmd.cancelled_by_name, cmd.alert_id, COALESCE(cmd.item_id, ''), COALESCE(x.file_name, ''), COALESCE(x.path, ''), x.sha256`

// commandSource nối lệnh với bản cài nhận nó, và với ngoại lệ tệp khi là lệnh khôi phục:
// tên, chỗ cũ và mã băm lúc tạo lệnh nằm ở đó, còn nguyên sau khi tệp rời khu cách ly.
const commandSource = `agent_command cmd JOIN agent a USING (agent_id) LEFT JOIN agent_file_exception x ON x.command_id = cmd.command_id`

// commandFilter là bộ lọc của trang Lệnh sau khi kiểm và chuẩn hoá. Trường rỗng
// là không lọc. Trường viết hoa để JSON của nó làm dấu cho cursor.
type commandFilter struct {
	MachineID uuid.NullUUID // Mọi bản cài của Máy, kể cả bản đã bị thay.
	GroupID   uuid.NullUUID // Nhóm đã chọn, đã kiểm nằm trong phạm vi. Lọc theo nhóm hiện tại của Máy, gồm nhóm con (mục 23.4).
	BatchID   uuid.NullUUID // Các lệnh cùng một đợt.
	States    []string      // Đã sắp xếp và bỏ trùng, khác nil.
	Kinds     []string      // Loại lệnh, đã sắp xếp và bỏ trùng; luôn có ít nhất một.
	Author    string        // Đúng tên đăng nhập của người tạo.
	From, To  *time.Time    // Giờ tạo, gồm From, không gồm To.
	AlertID   []byte        // Các lệnh tạo từ một cảnh báo.
}

// ListCommands trả một trang lệnh trong phạm vi nhóm của người gọi, mới tạo
// trước (LLD 9.3 mục 6.3). Lệnh ngoài phạm vi thì vắng mặt, kể cả khi lọc đúng
// Máy, đợt hay cảnh báo của nó, hoặc lọc theo một nhóm cha của nó.
//
// Cursor gắn với nhóm đã chọn, không gắn với các nhóm bung ra từ nó: cây đổi giữa
// hai trang thì trang sau theo cây mới chứ không báo cursor hỏng.
//
// Lỗi: PERMISSION_DENIED khi sai vai trò, hoặc khi lọc theo nhóm ngoài phạm vi
// (có ghi kiểm toán); INVALID_ARGUMENT khi bộ lọc, limit hay cursor sai;
// UNAVAILABLE khi không đọc được kho hoặc không ghi được kiểm toán.
func (s *commandService) ListCommands(ctx context.Context, req *am.ListCommandsRequest) (*am.ListCommandsResponse, error) {
	scope, event, err := authorizeCommand(ctx, req.GetActor(), commandReaders)
	if err != nil {
		return nil, err
	}
	filter, err := checkCommandFilter(req)
	if err != nil {
		return nil, err
	}
	if filter.GroupID.Valid && !scope.contains(filter.GroupID.UUID) {
		return nil, s.refuseRead(ctx, event, "", commandAuditDetails{GroupID: filter.GroupID.UUID.String()}, iam.Forbidden, adminForbidden())
	}
	key, err := filter.cursorKey()
	if err != nil {
		return nil, s.unavailable(ctx, "dựng dấu bộ lọc lệnh", err)
	}
	limit, after, err := adminPage(req.GetLimit(), req.GetCursor(), key)
	if err != nil {
		return nil, err
	}
	group := filter.GroupID
	if group.UUID == rootGroupID {
		group.Valid = false // Nhóm gốc là không lọc, cùng nghĩa với ResolveGroupFilter.
	}
	// Mốc trang so cả cặp (giờ tạo, mã lệnh) đúng như thứ tự sắp xếp, nên lệnh mới
	// chen vào đầu danh sách không làm trang sau lặp hay sót.
	// #nosec G202 -- chỉ ghép hằng và số thứ tự tham số, không ghép giá trị nào.
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+commandColumns+`
		FROM `+commandSource+`
		WHERE ($1 OR a.group_id = ANY($2::uuid[]))
		  AND ($3::uuid IS NULL OR a.machine_id = $3)
		  AND ($4::uuid IS NULL OR a.group_id IN (`+groupsUnder(4)+`))
		  AND ($5::uuid IS NULL OR cmd.batch_id = $5)
		  AND (cardinality($6::text[]) = 0 OR cmd.state = ANY($6))
		  AND ($7::text = '' OR cmd.created_by_name = $7)
		  AND ($8::timestamptz IS NULL OR cmd.created_at >= $8)
		  AND ($9::timestamptz IS NULL OR cmd.created_at < $9)
		  AND ($10::bytea IS NULL OR cmd.alert_id = $10)
		  AND ($11::timestamptz IS NULL OR (cmd.created_at, cmd.command_id) < ($11, $12::uuid))
		  AND cmd.kind = ANY($14::text[])
		ORDER BY cmd.created_at DESC, cmd.command_id DESC
		LIMIT $13`, scope.all, scope.groups, filter.MachineID, group, filter.BatchID, filter.States, filter.Author,
		filter.From, filter.To, filter.AlertID, after.pageStart(), after.ID, limit+1, filter.Kinds)
	if err != nil {
		return nil, s.unavailable(ctx, "đọc danh sách lệnh", err)
	}
	defer func() { _ = rows.Close() }()
	out := &am.ListCommandsResponse{}
	for rows.Next() {
		command, err := scanCommand(rows)
		if err != nil {
			return nil, s.unavailable(ctx, "đọc danh sách lệnh", err)
		}
		if len(out.Items) == limit { // Dòng thừa chỉ để biết còn trang sau.
			last := out.Items[limit-1]
			out.NextCursor = nextAdminCursor(last.CreatedAt.AsTime(), last.CommandId, key)
			break
		}
		out.Items = append(out.Items, command)
	}
	if err := rows.Err(); err != nil {
		return nil, s.unavailable(ctx, "đọc danh sách lệnh", err)
	}
	return out, nil
}

// GetCommand trả hồ sơ một lệnh trong phạm vi nhóm của người gọi.
//
// Lỗi: PERMISSION_DENIED khi sai vai trò; INVALID_ARGUMENT khi mã sai dạng;
// NOT_FOUND khi không có lệnh hoặc lệnh ngoài phạm vi, không nói rõ là trường hợp
// nào; UNAVAILABLE khi không đọc được kho, hoặc không ghi được kiểm toán của lần
// từ chối.
func (s *commandService) GetCommand(ctx context.Context, req *am.GetCommandRequest) (*am.GetCommandResponse, error) {
	scope, event, err := authorizeCommand(ctx, req.GetActor(), commandReaders)
	if err != nil {
		return nil, err
	}
	id, ok := parseCommandID(req.GetCommandId())
	if !ok {
		return nil, adminInvalid()
	}
	command, err := scanCommand(s.db.QueryRowContext(ctx, `
		SELECT `+commandColumns+`
		FROM `+commandSource+`
		WHERE cmd.command_id = $1 AND ($2 OR a.group_id = ANY($3::uuid[]))`, id, scope.all, scope.groups))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, s.refuseRead(ctx, event, id.String(), commandAuditDetails{}, iam.NotFound, adminNotFound())
	}
	if err != nil {
		return nil, s.unavailable(ctx, "đọc lệnh", err)
	}
	return &am.GetCommandResponse{Command: command}, nil
}

// refuseRead ghi kiểm toán một lần đọc bị từ chối rồi trả lỗi cho người gọi, để
// người dò lệnh của nhóm khác để lại dấu (LLD 9.3 mục 8).
//
// Tham số:
//   - event:     người thực hiện, IP và ID yêu cầu.
//   - commandID: mã đã hỏi, kể cả khi không có thật; rỗng với danh sách.
//   - details:   nhóm đã định lọc; để trống với chi tiết một lệnh.
//   - reason:    mã lý do cố định trong bản ghi.
//   - refusal:   lỗi trả cho người gọi khi đã ghi được.
//
// Trả refusal, hoặc UNAVAILABLE khi không ghi được kiểm toán.
func (s *commandService) refuseRead(ctx context.Context, event audit.Event, commandID string, details commandAuditDetails, reason string, refusal error) error {
	event = operationEvent(event, contract.AuditCommandRead, contract.AuditCommandObject, commandID)
	event.Outcome, event.ReasonCode = "failure", reason
	if details.GroupID != "" {
		raw, err := json.Marshal(details)
		if err != nil {
			return s.unavailable(ctx, "đóng gói bằng chứng kiểm toán", err)
		}
		event.Details = raw
	}
	if err := s.audit.Record(ctx, s.db, event); err != nil {
		return adminUnavailable() // Recorder đã ghi log và số đo.
	}
	return refusal
}

// checkCommandFilter kiểm và chuẩn hoá bộ lọc. Trả INVALID_REQUEST khi một ô sai
// khuôn: bỏ qua ô sai thì người dùng thấy danh sách không đúng điều đã lọc.
func checkCommandFilter(req *am.ListCommandsRequest) (commandFilter, error) {
	// PostgreSQL không nhận byte 0 trong text: để lọt thì câu đọc hỏng, bên gọi nhận
	// UNAVAILABLE và cứ thử lại một yêu cầu không bao giờ đúng.
	if strings.ContainsRune(req.GetCreatedByName(), 0) {
		return commandFilter{}, adminInvalid()
	}
	filter := commandFilter{States: []string{}, Author: req.GetCreatedByName()}
	for _, field := range []struct {
		value string         // Giá trị trong yêu cầu, rỗng là không lọc.
		into  *uuid.NullUUID // Nơi nhận.
	}{
		{req.GetMachineId(), &filter.MachineID},
		{req.GetGroupId(), &filter.GroupID},
		{req.GetBatchId(), &filter.BatchID},
	} {
		if field.value == "" {
			continue
		}
		id, err := parseMachineID(field.value)
		if err != nil {
			return commandFilter{}, err
		}
		*field.into = uuid.NullUUID{UUID: id, Valid: true}
	}
	known := contract.CommandStates()
	for _, state := range req.GetStates() {
		if !slices.Contains(known, state) {
			return commandFilter{}, adminInvalid()
		}
		if !slices.Contains(filter.States, state) {
			filter.States = append(filter.States, state)
		}
	}
	slices.Sort(filter.States) // Cùng bộ lọc viết khác thứ tự vẫn dùng chung cursor.
	// Không nói loại nào thì chỉ lấy lệnh quét: API Gateway bản cũ không biết trường này, và không đọc được lệnh khôi phục
	// (LLD 9.4 mục 8.3).
	filter.Kinds = []string{contract.CommandKindScan}
	if len(req.GetKinds()) > 0 {
		filter.Kinds = nil
	}
	for _, kind := range req.GetKinds() {
		if kind != contract.CommandKindScan && kind != contract.CommandKindRestore {
			return commandFilter{}, adminInvalid()
		}
		if !slices.Contains(filter.Kinds, kind) {
			filter.Kinds = append(filter.Kinds, kind)
		}
	}
	slices.Sort(filter.Kinds)
	for _, bound := range []struct {
		value *timestamppb.Timestamp
		into  **time.Time
	}{{req.GetCreatedFrom(), &filter.From}, {req.GetCreatedTo(), &filter.To}} {
		if bound.value == nil {
			continue
		}
		if !bound.value.IsValid() {
			return commandFilter{}, adminInvalid()
		}
		at := bound.value.AsTime()
		*bound.into = &at
	}
	switch len(req.GetAlertId()) {
	case 0:
	case alertIDBytes:
		filter.AlertID = req.GetAlertId()
	default:
		return commandFilter{}, adminInvalid()
	}
	return filter, nil
}

// cursorKey trả dấu của bộ lọc để gắn vào cursor. Băm thay vì chép nguyên: mười
// ô lọc dài hơn trần 512 ký tự của cursor.
func (f commandFilter) cursorKey() (string, error) {
	raw, err := json.Marshal(f)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return "commands/" + hex.EncodeToString(sum[:]), nil
}

// scanCommand đọc một hàng theo commandColumns. Cột NULL thành trường vắng: với
// số tệp và số phát hiện, vắng khác với 0. Giữ nguyên lỗi để bên gọi phân biệt
// hàng vắng với lỗi kho.
func scanCommand(row interface{ Scan(...any) error }) (*am.AgentCommand, error) {
	command := &am.AgentCommand{}
	var created, expires, activity time.Time
	var sent, received, started, finished, ended sql.NullTime
	var files, detections sql.NullInt64
	var scanID, reason, detail, cancelReason, cancelledBy sql.NullString
	restore := &am.RestoreTarget{}
	if err := row.Scan(&command.CommandId, &command.BatchId, &command.Kind, &command.ScanMode, &command.State, &command.AgentId,
		&command.MachineId, &command.Hostname, &command.GroupId, &command.CreatedByName, &created, &expires,
		&sent, &received, &started, &finished, &ended, &activity, &scanID, &files, &detections, &reason, &detail,
		&cancelReason, &cancelledBy, &command.AlertId, &restore.ItemId, &restore.FileName, &restore.Path, &restore.Sha256); err != nil {
		return nil, err
	}
	if command.GetKind() == contract.CommandKindRestore {
		// Bảng ghi scan_mode của lệnh khôi phục là quick chỉ để bản cũ đọc được; ra ngoài thì để trống.
		command.Restore, command.ScanMode = restore, ""
	}
	command.CreatedAt, command.ExpiresAt = timestamppb.New(created), timestamppb.New(expires)
	command.LastActivityAt = timestamppb.New(activity)
	command.SentAt, command.ReceivedAt = machineTimestamp(sent), machineTimestamp(received)
	command.StartedAt, command.FinishedAt = machineTimestamp(started), machineTimestamp(finished)
	command.EndedAt = machineTimestamp(ended)
	command.ScanId, command.Reason, command.Detail = scanID.String, reason.String, detail.String
	command.CancelReason, command.CancelledByName = cancelReason.String, cancelledBy.String
	command.NumFiles, command.NumDetections = optionalCount(files), optionalCount(detections)
	return command, nil
}

// optionalCount đổi cột số đếm thành trường optional; NULL thành vắng.
func optionalCount(value sql.NullInt64) *uint64 {
	if !value.Valid {
		return nil
	}
	count := uint64(value.Int64) // #nosec G115 -- CHECK của bảng buộc cột từ 0.
	return &count
}
