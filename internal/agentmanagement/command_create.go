package agentmanagement

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// alertIDBytes là độ dài ID cảnh báo dạng nhị phân; khớp CHECK của migration 00024.
const alertIDBytes = 32

// errBatchConflict báo batch_id đã thuộc một yêu cầu khác nội dung hoặc khác người.
var errBatchConflict = errors.New("mã đợt lệnh đã dùng cho yêu cầu khác")

// scanRequest là yêu cầu tạo lệnh quét đã kiểm khuôn dạng.
type scanRequest struct {
	batchID  uuid.UUID     // Console sinh khi mở hộp thoại, giữ nguyên khi gửi lại.
	agentIDs []string      // UUID dạng chuẩn, không trùng, theo thứ tự yêu cầu.
	mode     string        // contract.ScanModeQuick hoặc ScanModeFull.
	ttl      time.Duration // Hạn tính từ lúc tạo.
	alertID  []byte        // nil khi tạo từ trang Máy.
}

// scanTarget là kết quả của một bản cài. Nó cũng là khuôn của cột
// agent_command_batch.results, nên đổi tên thẻ JSON là làm hỏng việc trả lại kết
// quả của các đợt đã lưu.
type scanTarget struct {
	AgentID     string `json:"agent_id"`               // Bản cài đã yêu cầu.
	Result      string `json:"result"`                 // Một trong các hằng contract.Target*.
	Hostname    string `json:"hostname,omitempty"`     // Rỗng khi ngoài phạm vi.
	MachineID   string `json:"machine_id,omitempty"`   // Rỗng khi ngoài phạm vi.
	CommandID   string `json:"command_id,omitempty"`   // Có khi created hoặc existing.
	EndedReason string `json:"ended_reason,omitempty"` // Có khi agent_ended.
}

// CreateScanCommands tạo lệnh quét cho 1–100 bản cài (LLD 9.3 mục 4.2). Lệnh,
// kết quả từng Máy và kiểm toán nằm trong một giao dịch: kiểm toán không ghi
// được thì không có lệnh nào. Gửi lại cùng batch_id thì nhận kết quả cũ.
//
// Trả đúng một kết quả cho mỗi agent_id, theo thứ tự yêu cầu. Không tạo được
// lệnh nào vẫn là thành công. Lỗi:
//   - PERMISSION_DENIED FORBIDDEN: không phải Administrator hay SOC Analyst;
//   - INVALID_ARGUMENT COMMAND_TOO_MANY_TARGETS: quá 100 bản cài;
//   - INVALID_ARGUMENT INVALID_REQUEST: UUID sai hoặc trùng, kiểu quét lạ, hạn
//     ngoài 1 giờ–7 ngày, alert_id không dài 32 byte;
//   - ALREADY_EXISTS COMMAND_BATCH_CONFLICT: batch_id thuộc yêu cầu khác;
//   - UNAVAILABLE: kho hoặc kiểm toán không ghi được, chưa có lệnh nào.
func (s *commandService) CreateScanCommands(ctx context.Context, req *am.CreateScanCommandsRequest) (*am.CreateScanCommandsResponse, error) {
	scope, event, err := authorizeCommand(ctx, req.GetActor(), commandWriters)
	if err != nil {
		return nil, err
	}
	in, err := checkScanRequest(req)
	if err != nil {
		return nil, err
	}
	targets, err := s.createScan(ctx, scope, event, req.GetActor().GetUsername(), in)
	switch {
	case errors.Is(err, errBatchConflict):
		return nil, commandBatchConflict()
	case err != nil:
		return nil, s.unavailable(ctx, "tạo lệnh quét", err)
	}
	out := &am.CreateScanCommandsResponse{}
	for _, target := range targets {
		out.Targets = append(out.Targets, &am.CommandTarget{
			AgentId: target.AgentID, Hostname: target.Hostname, Result: target.Result,
			CommandId: target.CommandID, MachineId: target.MachineID, EndedReason: target.EndedReason,
		})
	}
	return out, nil
}

// checkScanRequest kiểm khuôn dạng yêu cầu trước khi mở giao dịch. Trần số Máy
// xét trước từng ID, để chọn nhầm vài trăm Máy nhận đúng lỗi quá trần.
func checkScanRequest(req *am.CreateScanCommandsRequest) (scanRequest, error) {
	if len(req.GetAgentIds()) > contract.MaxCommandTargets {
		return scanRequest{}, commandTooManyTargets()
	}
	batchID, err := parseMachineID(req.GetBatchId())
	if err != nil {
		return scanRequest{}, err
	}
	in := scanRequest{batchID: batchID, agentIDs: make([]string, 0, len(req.GetAgentIds()))}
	seen := make(map[uuid.UUID]struct{}, len(req.GetAgentIds()))
	for _, value := range req.GetAgentIds() {
		id, err := parseMachineID(value)
		if err != nil {
			return scanRequest{}, err
		}
		if _, duplicated := seen[id]; duplicated {
			return scanRequest{}, adminInvalid()
		}
		seen[id] = struct{}{}
		in.agentIDs = append(in.agentIDs, id.String())
	}
	switch req.GetScanMode() {
	case uplink.ScanMode_SCAN_MODE_QUICK:
		in.mode = contract.ScanModeQuick
	case uplink.ScanMode_SCAN_MODE_FULL:
		in.mode = contract.ScanModeFull
	default:
		return scanRequest{}, adminInvalid()
	}
	if in.ttl, in.alertID, err = checkCommandTerms(req.GetExpiresInSeconds(), req.GetAlertId()); err != nil {
		return scanRequest{}, err
	}
	if len(in.agentIDs) == 0 {
		return scanRequest{}, adminInvalid()
	}
	return in, nil
}

// checkCommandTerms kiểm hai phần chung của yêu cầu quét và yêu cầu khôi phục tệp.
//
// Tham số:
//   - seconds: hạn của lệnh, từ MinCommandTTL tới MaxCommandTTL.
//   - alertID: cảnh báo dẫn tới lệnh, 32 byte; rỗng khi tạo từ trang Máy.
//
// Trả hạn và ID cảnh báo (nil khi không có), hoặc INVALID_REQUEST.
func checkCommandTerms(seconds int64, alertID []byte) (time.Duration, []byte, error) {
	// So bằng giây trước khi nhân: một số rất lớn nhân với time.Second bị tràn và
	// có thể rơi vào khoảng hợp lệ.
	if seconds < int64(contract.MinCommandTTL/time.Second) || seconds > int64(contract.MaxCommandTTL/time.Second) {
		return 0, nil, adminInvalid()
	}
	ttl := time.Duration(seconds) * time.Second
	switch len(alertID) {
	case 0:
		return ttl, nil, nil
	case alertIDBytes:
		return ttl, alertID, nil
	default:
		return 0, nil, adminInvalid()
	}
}

// digest băm nội dung yêu cầu, để cùng batch_id mà khác nội dung thì bị từ chối.
// Thứ tự Máy cũng là nội dung, vì kết quả trả theo thứ tự đó. JSON của một
// struct có thứ tự trường cố định nên hai lần gửi giống nhau ra cùng mã băm.
func (r scanRequest) digest() ([]byte, error) {
	raw, err := json.Marshal(struct {
		Kind     string   `json:"kind"`
		AgentIDs []string `json:"agent_ids"`
		ScanMode string   `json:"scan_mode"`
		Seconds  int64    `json:"expires_in_seconds"`
		AlertID  string   `json:"alert_id"`
	}{contract.CommandKindScan, r.agentIDs, r.mode, int64(r.ttl / time.Second), hex.EncodeToString(r.alertID)})
	if err != nil {
		return nil, fmt.Errorf("băm yêu cầu tạo lệnh: %w", err)
	}
	sum := sha256.Sum256(raw)
	return sum[:], nil
}

// createScan chạy giao dịch tạo lệnh theo đúng thứ tự khoá của LLD 9.3 mục 4.3:
// đợt lệnh, Agent, rồi lệnh. Sau commit mới phát thông báo; phát hỏng thì
// Gateway vẫn thấy lệnh ở lần đối chiếu 60 giây.
//
// Tham số:
//   - scope:  phạm vi nhóm của người gọi.
//   - event:  phần chung của bản ghi kiểm toán, đã có người thực hiện.
//   - author: tên đăng nhập, lưu cùng lệnh để danh sách không phải hỏi Identity & Access.
//   - in:     yêu cầu đã kiểm khuôn dạng.
//
// Trả kết quả từng bản cài. Trả errBatchConflict khi batch_id thuộc yêu cầu
// khác; lỗi khác là lỗi kho hoặc kiểm toán, và không có gì được ghi.
func (s *commandService) createScan(ctx context.Context, scope adminScope, event audit.Event, author string, in scanRequest) ([]scanTarget, error) {
	now := s.now()
	digest, err := in.digest()
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stored, err := claimBatch(ctx, tx, in.batchID, event.ActorID, digest, now)
	if err != nil || stored != nil {
		return stored, err // Đợt đã có: trả kết quả cũ, không ghi gì.
	}
	ended := map[string]int{} // Số lệnh cũ bị kết thúc theo trạng thái; chỉ đếm vào số đo khi đã commit.
	targets, eligible, err := assessTargets(ctx, tx, scope, in.agentIDs, now, ended)
	if err != nil {
		return nil, err
	}
	created, err := insertCommands(ctx, tx, s.lostAfter, newCommand{
		batchID: in.batchID, kind: contract.CommandKindScan, mode: in.mode, alertID: in.alertID,
		ttl: in.ttl, actorID: event.ActorID, author: author,
	}, eligible, now)
	if err != nil {
		return nil, err
	}
	for i := range targets {
		if id, ok := created[targets[i].AgentID]; ok {
			targets[i].Result, targets[i].CommandID = contract.TargetCreated, id.String()
		}
	}
	event.OccurredAt = now
	if err := s.auditCreate(ctx, tx, event, in, targets, now); err != nil {
		return nil, err
	}
	results, err := json.Marshal(targets)
	if err != nil {
		return nil, fmt.Errorf("đóng gói kết quả đợt lệnh: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_command_batch SET results = $2::jsonb WHERE batch_id = $1`, in.batchID, string(results)); err != nil {
		return nil, fmt.Errorf("lưu kết quả đợt lệnh: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit lệnh: %w", err)
	}
	for state, n := range ended {
		s.metrics.countEnded(state, n)
	}
	for agentID := range created {
		publishAgentDownlink(ctx, s.downlink, s.log, uuid.MustParse(agentID), am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_COMMAND_PENDING)
	}
	return targets, nil
}

// claimBatch giữ chỗ cho yêu cầu. Yêu cầu trùng chạy cùng lúc chờ ở câu INSERT
// tới khi bên kia commit, rồi đọc kết quả của bên đó.
//
// Tham số:
//   - batchID: mã đợt do Console sinh, khoá chống tạo trùng.
//   - actorID: người gửi; người khác dùng lại mã đợt thì bị từ chối.
//   - digest:  SHA-256 của nội dung yêu cầu, để nhận ra cùng mã mà khác nội dung.
//   - now:     giờ tạo đợt.
//
// Trả nil, nil khi đợt là mới; kết quả đã lưu khi cùng người gửi lại cùng nội
// dung; errBatchConflict khi khác người hoặc khác nội dung.
func claimBatch(ctx context.Context, tx *sql.Tx, batchID uuid.UUID, actorID string, digest []byte, now time.Time) ([]scanTarget, error) {
	inserted, err := tx.ExecContext(ctx, `
		INSERT INTO agent_command_batch (batch_id, created_by, created_at, request_sha256)
		VALUES ($1, $2, $3, $4) ON CONFLICT (batch_id) DO NOTHING`, batchID, actorID, now, digest)
	if err != nil {
		return nil, fmt.Errorf("giữ chỗ đợt lệnh: %w", err)
	}
	if rows, err := inserted.RowsAffected(); err != nil {
		return nil, fmt.Errorf("giữ chỗ đợt lệnh: %w", err)
	} else if rows == 1 {
		return nil, nil
	}
	var author string
	var storedDigest, results []byte
	if err := tx.QueryRowContext(ctx, `
		SELECT created_by::text, request_sha256, results FROM agent_command_batch WHERE batch_id = $1`, batchID).
		Scan(&author, &storedDigest, &results); err != nil {
		return nil, fmt.Errorf("đọc đợt lệnh đã có: %w", err)
	}
	if author != actorID || !bytes.Equal(storedDigest, digest) {
		return nil, errBatchConflict
	}
	var targets []scanTarget
	if err := json.Unmarshal(results, &targets); err != nil {
		return nil, fmt.Errorf("đọc kết quả đợt lệnh: %w", err)
	}
	return targets, nil
}

// assessTargets khoá các bản cài rồi xếp loại từng cái theo bảng ở mục 4.2: ngoài
// phạm vi, hết nhận lệnh, chưa hỗ trợ, đang có lệnh, hoặc tạo được.
//
// Tham số:
//   - scope:    phạm vi nhóm của người gọi.
//   - agentIDs: danh sách yêu cầu, UUID dạng chuẩn.
//   - now:      giờ Agent Management, để xét hạn chứng chỉ và hạn lệnh.
//   - ended:    nhận số lệnh cũ bị kết thúc vì quá hạn, theo trạng thái.
//
// Trả kết quả theo thứ tự agentIDs, trong đó bản cài tạo được còn để trống
// Result, và danh sách riêng các bản cài đó.
func assessTargets(ctx context.Context, tx *sql.Tx, scope adminScope, agentIDs []string, now time.Time, ended map[string]int) (targets []scanTarget, eligible []string, err error) {
	// Khoá theo thứ tự ID để hai yêu cầu chung vài Máy không khoá chéo nhau.
	if _, err := tx.ExecContext(ctx, `
		SELECT agent_id FROM agent WHERE agent_id = ANY($1::uuid[]) ORDER BY agent_id FOR NO KEY UPDATE`, agentIDs); err != nil {
		return nil, nil, fmt.Errorf("khoá bản cài: %w", err)
	}
	known, err := readScanTargets(ctx, tx, scope, agentIDs)
	if err != nil {
		return nil, nil, err
	}
	// Từ đây chỉ dùng các bản cài trong phạm vi, còn nhận lệnh và có hỗ trợ. Truyền
	// cả danh sách ban đầu thì người gọi đổi được trạng thái lệnh của nhóm khác.
	for _, id := range agentIDs {
		if target, ok := known[id]; ok && target.Result == "" {
			eligible = append(eligible, id)
		}
	}
	open, err := openScans(ctx, tx, eligible, now, ended)
	if err != nil {
		return nil, nil, err
	}
	targets = make([]scanTarget, 0, len(agentIDs))
	for _, id := range agentIDs {
		target, ok := known[id]
		if !ok {
			// Không có và ngoài phạm vi trả giống nhau, để không dò được Máy của nhóm khác.
			target = scanTarget{AgentID: id, Result: contract.TargetOutOfScope}
		}
		if commandID, running := open[id]; running {
			target.Result, target.CommandID = contract.TargetExisting, commandID
		}
		targets = append(targets, target)
	}
	creatable := eligible[:0]
	for _, id := range eligible {
		if _, running := open[id]; !running {
			creatable = append(creatable, id)
		}
	}
	return targets, creatable, nil
}

// readScanTargets đọc tình trạng các bản cài sau khi đã giữ khoá. Tách khỏi câu
// khoá: gộp làm một thì phần đọc chứng chỉ dùng ảnh chụp từ trước lúc chờ khoá,
// và có thể tạo lệnh cho Agent vừa bị thu hồi.
//
// Tham số:
//   - tx:       giao dịch đã giữ khoá dòng của các bản cài.
//   - scope:    phạm vi nhóm của người ra lệnh; bản cài ngoài phạm vi thì vắng.
//   - agentIDs: các bản cài trong yêu cầu, đã kiểm dạng UUID.
//
// Trả các bản cài trong phạm vi, theo agent_id. Result là agent_ended hoặc
// unsupported khi không tạo được, rỗng khi còn phải xét lệnh đang có.
func readScanTargets(ctx context.Context, tx *sql.Tx, scope adminScope, agentIDs []string) (map[string]scanTarget, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.agent_id, a.machine_id, a.hostname, a.group_id,
		       `+agentEndedReason+`,
		       `+supportsScan+`
		FROM agent a`+agentValidCertificate+`
		WHERE a.agent_id = ANY($1::uuid[])`, agentIDs)
	if err != nil {
		return nil, fmt.Errorf("đọc tình trạng bản cài: %w", err)
	}
	defer func() { _ = rows.Close() }()
	known := make(map[string]scanTarget, len(agentIDs))
	for rows.Next() {
		var target scanTarget
		var groupID uuid.UUID
		var supported bool
		if err := rows.Scan(&target.AgentID, &target.MachineID, &target.Hostname, &groupID, &target.EndedReason, &supported); err != nil {
			return nil, fmt.Errorf("đọc tình trạng bản cài: %w", err)
		}
		switch {
		case !scope.contains(groupID):
			continue
		case target.EndedReason != "":
			target.Result = contract.TargetAgentEnded
		case !supported:
			target.Result = contract.TargetUnsupported
		}
		known[target.AgentID] = target
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc tình trạng bản cài: %w", err)
	}
	return known, nil
}

// openScans dọn lệnh quét đã quá hạn của các bản cài rồi trả lệnh còn mở, theo
// agent_id. Phải dọn ở đây vì lượt quét hạn 30 giây có thể chưa tới, và vì lệnh
// Đã gửi quá hạn thành Không rõ kết quả ngay khi có người tạo lệnh mới (Đ5).
//
// Tham số:
//   - tx:       giao dịch đã giữ khoá dòng của các bản cài.
//   - agentIDs: các bản cài tạo được lệnh; rỗng thì không làm gì.
//   - now:      giờ Agent Management, cùng đồng hồ đã đặt hạn.
//   - ended:    cộng số lệnh bị kết thúc vào đây theo trạng thái, để đếm sau commit.
//
// Trả lỗi khi PostgreSQL lỗi; bên gọi phải rollback.
func openScans(ctx context.Context, tx *sql.Tx, agentIDs []string, now time.Time, ended map[string]int) (map[string]string, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	var expired, unknown int
	if err := tx.QueryRowContext(ctx, `
		WITH ended AS (
			UPDATE agent_command
			SET state = CASE state WHEN 'pending' THEN 'expired' ELSE 'unknown' END, ended_at = $2
			WHERE agent_id = ANY($1::uuid[]) AND kind = 'scan' AND state IN ('pending', 'sent') AND expires_at <= $2
			RETURNING state
		)
		SELECT count(*) FILTER (WHERE state = 'expired'), count(*) FILTER (WHERE state = 'unknown') FROM ended`,
		agentIDs, now).Scan(&expired, &unknown); err != nil {
		return nil, fmt.Errorf("kết thúc lệnh quá hạn: %w", err)
	}
	ended[contract.CommandExpired] += expired
	ended[contract.CommandUnknown] += unknown
	rows, err := tx.QueryContext(ctx, `
		SELECT agent_id, command_id FROM agent_command
		WHERE agent_id = ANY($1::uuid[]) AND kind = 'scan' AND `+openState, agentIDs)
	if err != nil {
		return nil, fmt.Errorf("tìm lệnh chưa kết thúc: %w", err)
	}
	defer func() { _ = rows.Close() }()
	open := make(map[string]string)
	for rows.Next() {
		var agentID, commandID string
		if err := rows.Scan(&agentID, &commandID); err != nil {
			return nil, fmt.Errorf("đọc lệnh chưa kết thúc: %w", err)
		}
		open[agentID] = commandID
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt lệnh chưa kết thúc: %w", err)
	}
	return open, nil
}

// newCommand là phần chung của các lệnh trong một lần thêm.
type newCommand struct {
	batchID uuid.UUID      // Đợt lệnh.
	kind    string         // contract.CommandKind*.
	mode    string         // Kiểu quét; lệnh khôi phục ghi ScanModeQuick cho có, vì bản cũ không đọc được NULL.
	itemID  sql.NullString // Mục cách ly; chỉ có ở lệnh khôi phục.
	alertID []byte         // Cảnh báo dẫn tới lệnh; nil khi tạo từ trang Máy.
	ttl     time.Duration  // Hạn tính từ lúc tạo.
	actorID string         // Người tạo.
	author  string         // Tên đăng nhập của người tạo, để danh sách không phải hỏi Identity & Access.
}

// insertCommands thêm một lệnh Chờ gửi cho mỗi bản cài, bằng một câu INSERT.
//
// Tham số:
//   - tx:        giao dịch đã giữ khoá dòng của các bản cài.
//   - lostAfter: tham số của phép tính online dùng chung với trang Máy.
//   - in:        nội dung chung của các lệnh.
//   - agentIDs:  các bản cài nhận lệnh; rỗng thì không làm gì.
//   - now:       giờ tạo, theo đồng hồ Agent Management.
//
// Trả mã lệnh theo agent_id, hoặc lỗi database.
func insertCommands(ctx context.Context, tx *sql.Tx, lostAfter time.Duration, in newCommand, agentIDs []string, now time.Time) (map[string]uuid.UUID, error) {
	created := make(map[string]uuid.UUID, len(agentIDs))
	if len(agentIDs) == 0 {
		return created, nil
	}
	commandIDs := make([]string, 0, len(agentIDs))
	for _, agentID := range agentIDs {
		id := uuid.New()
		created[agentID] = id
		commandIDs = append(commandIDs, id.String())
	}
	// agent_online lấy từ cùng phép tính với trang Máy; chỉ dùng cho số đo thời
	// gian nhận lệnh.
	if _, err := tx.ExecContext(ctx, machinePresenceClock+`
		INSERT INTO agent_command (command_id, batch_id, agent_id, kind, scan_mode, alert_id, created_at, created_by, created_by_name,
		                           agent_online, expires_at, last_activity_at, item_id)
		SELECT new.command_id, $6::uuid, a.agent_id, $7::text, $8::text, $9::bytea, $1, $10::uuid, $11::text, state.connection = 'online', $12::timestamptz, $1, $13::text
		FROM unnest($4::uuid[], $5::uuid[]) AS new(command_id, agent_id)
		JOIN agent a ON a.agent_id = new.agent_id`+machineConnectionJoin,
		now, agentpresencecontract.SilenceTimeout.Seconds(), lostAfter.Seconds(), commandIDs, agentIDs,
		in.batchID, in.kind, in.mode, in.alertID, in.actorID, in.author, now.Add(in.ttl), in.itemID); err != nil {
		return nil, fmt.Errorf("thêm lệnh: %w", err)
	}
	return created, nil
}

// auditCreate ghi một dòng thành công cho mỗi lệnh đã tạo, và một dòng thất bại
// cho cả yêu cầu khi có bản cài ngoài phạm vi (LLD 9.3 mục 8).
//
// Tham số:
//   - tx:      giao dịch tạo lệnh; ghi lỗi thì bên gọi huỷ cả giao dịch.
//   - event:   người thực hiện, IP, ID yêu cầu và giờ quyết định.
//   - in:      yêu cầu đã kiểm.
//   - targets: kết quả từng bản cài.
//   - now:     giờ tạo, để ghi hạn của lệnh.
func (s *commandService) auditCreate(ctx context.Context, tx *sql.Tx, event audit.Event, in scanRequest, targets []scanTarget, now time.Time) error {
	var denied []string // Bản cài ngoài phạm vi hoặc không có thật.
	for _, target := range targets {
		switch target.Result {
		case contract.TargetOutOfScope:
			denied = append(denied, target.AgentID)
		case contract.TargetCreated:
			created := operationEvent(event, contract.AuditCommandCreate, contract.AuditCommandObject, target.CommandID)
			if err := s.writeAudit(ctx, tx, created, commandAuditDetails{
				AgentID: target.AgentID, ScanMode: in.mode, ExpiresAt: now.Add(in.ttl).UTC().Format(time.RFC3339),
				BatchID: in.batchID.String(), AlertID: hex.EncodeToString(in.alertID),
			}); err != nil {
				return err
			}
		}
	}
	if len(denied) == 0 {
		return nil
	}
	refused := operationEvent(event, contract.AuditCommandCreate, contract.AuditCommandObject, "") // Không có mã lệnh nào để ghi.
	refused.Outcome, refused.ReasonCode = "failure", contract.AuditReasonOutOfScope
	return s.writeAudit(ctx, tx, refused, commandAuditDetails{BatchID: in.batchID.String(), AgentIDs: denied})
}

// commandAuditDetails là audit_events.details của đường lệnh. Trường vắng không
// xuất hiện trong bản ghi.
type commandAuditDetails struct {
	AgentID   string   `json:"agent_id,omitempty"`   // Bản cài nhận lệnh.
	ScanMode  string   `json:"scan_mode,omitempty"`  // quick hoặc full.
	ExpiresAt string   `json:"expires_at,omitempty"` // Hạn của lệnh, RFC 3339 UTC.
	BatchID   string   `json:"batch_id,omitempty"`   // Nối các dòng của cùng yêu cầu.
	AlertID   string   `json:"alert_id,omitempty"`   // Hex của cảnh báo dẫn tới lệnh.
	AgentIDs  []string `json:"agent_ids,omitempty"`  // Các bản cài bị từ chối vì ngoài phạm vi.
	GroupID   string   `json:"group_id,omitempty"`   // Nhóm ngoài phạm vi mà người gọi định lọc.
	Reason    string   `json:"reason,omitempty"`     // Vì sao hệ thống tự huỷ lệnh.
	State     string   `json:"state,omitempty"`      // Trạng thái sau lựa chọn của người vận hành khi khôi phục.
}

// writeAudit thêm event kèm details vào giao dịch tx của bên gọi.
func (s *commandService) writeAudit(ctx context.Context, tx *sql.Tx, event audit.Event, details commandAuditDetails) error {
	return writeAuditDetails(ctx, tx, s.audit, event, details)
}

// writeAuditDetails thêm event vào giao dịch tx của bên gọi, với details đóng gói thành
// JSON. Trả lỗi đóng gói, hoặc audit.ErrWrite; bên gọi phải huỷ cả giao dịch.
func writeAuditDetails(ctx context.Context, tx *sql.Tx, recorder *audit.Recorder, event audit.Event, details any) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("đóng gói bằng chứng kiểm toán: %w", err)
	}
	event.Details = raw
	return recorder.Write(ctx, tx, event)
}
