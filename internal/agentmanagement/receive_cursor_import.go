package agentmanagement

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"sort"

	"github.com/duongbui234/edr-server-go/internal/contract/receivecursorcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// ImportResult đếm kết quả một lần chép mốc, in cho người vận hành.
type ImportResult struct {
	Agents   int // Số Agent trong tài liệu.
	Inserted int // Mốc chưa có ở Agent Management, vừa thêm.
	Kept     int // Mốc đã có cùng epoch và không thấp hơn mốc chép: giữ nguyên.
}

// errImportConflict: dữ liệu Agent Management khác tài liệu chép; nâng cấp
// phải dừng để đối soát, không ghi gì.
var errImportConflict = errors.New("mốc ở Agent Management khác mốc chép từ Gateway")

// ImportReceiveCursors chép mốc Phase 1 (tài liệu của lệnh export ở Gateway)
// vào bảng tiến độ của Agent Management và đối chiếu từng Agent, luồng, epoch
// và mốc, bước cuối của nâng cấp Phase 1 lên Phase 2 trước khi mở Gateway mới
// (Q14, ADR 0010; 06.1 "Tiến độ nhận PostgreSQL": epoch của từng mốc thành
// hàng đợi hiện hành).
//
// Cả lần chép là một giao dịch: lỗi ở bất kỳ đâu (tài liệu hỏng hay bị cắt,
// dữ liệu khác, mất kết nối giữa chừng) thì không ghi gì, chạy lại an toàn.
// Chạy lại sau khi Gateway mới đã nhận thêm thì giữ mốc đã tiến, không ghi đè.
//
// Tham số:
//   - ctx: huỷ thì rollback.
//   - db:  database edr_agent_management bằng role migration (ADR 0009); bảng
//     tiến độ đã được migration 00014 tạo.
//   - r:   tài liệu receivecursorcontract, đọc hết và kiểm trước khi ghi.
//
// Trả số Agent, số mốc thêm và giữ; lỗi khi tài liệu không hợp lệ; lỗi bọc
// errImportConflict khi Agent không tồn tại, Agent đã có hàng đợi hiện hành
// khác, mốc đã có mang epoch khác hoặc thấp hơn mốc chép; lỗi database.
func ImportReceiveCursors(ctx context.Context, db *sql.DB, r io.Reader) (ImportResult, error) {
	cursors, err := receivecursorcontract.Decode(r)
	if err != nil {
		return ImportResult{}, err
	}
	// Gom theo Agent và sắp theo agent_id để mọi lần chạy khoá theo cùng thứ tự.
	byAgent := map[string][]receivecursorcontract.Cursor{}
	var agents []string
	for _, c := range cursors {
		if _, ok := byAgent[c.AgentID]; !ok {
			agents = append(agents, c.AgentID)
		}
		byAgent[c.AgentID] = append(byAgent[c.AgentID], c)
	}
	sort.Strings(agents)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ImportResult{}, fmt.Errorf("mở giao dịch chép mốc: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	result := ImportResult{Agents: len(agents)}
	for _, agent := range agents {
		rows := byAgent[agent]
		if err := importAgentEpoch(ctx, tx, agent, rows[0].Epoch()); err != nil {
			return ImportResult{}, err
		}
		for _, c := range rows {
			inserted, err := importCursor(ctx, tx, c)
			if err != nil {
				return ImportResult{}, err
			}
			if inserted {
				result.Inserted++
			} else {
				result.Kept++
			}
		}
	}
	// Đối chiếu lại sau khi ghi, trong cùng giao dịch: mọi mốc chép đều có ở
	// Agent Management với cùng epoch và không thấp hơn.
	for _, c := range cursors {
		var epoch []byte
		var acked int64
		if err := tx.QueryRowContext(ctx, `
			SELECT queue_epoch, acked_seq FROM agent_receive_cursor WHERE agent_id = $1 AND stream = $2`,
			c.AgentID, c.Stream).Scan(&epoch, &acked); err != nil {
			return ImportResult{}, fmt.Errorf("đối chiếu Agent %s luồng %d: %w", c.AgentID, c.Stream, err)
		}
		if !bytes.Equal(epoch, c.Epoch()) || acked < c.AckedSeq {
			return ImportResult{}, fmt.Errorf("%w: Agent %s luồng %d lệch sau khi chép", errImportConflict, c.AgentID, c.Stream)
		}
	}
	if err := tx.Commit(); err != nil {
		return ImportResult{}, fmt.Errorf("commit chép mốc: %w", err)
	}
	return result, nil
}

// importAgentEpoch khoá hàng agent rồi các hàng epoch theo thứ tự khoá của
// 06.1, và bảo đảm epoch của tài liệu là hàng đợi hiện hành của Agent.
//
// Tham số:
//   - ctx, tx: giao dịch của lần chép.
//   - agent:   agent_id đã kiểm dạng.
//   - epoch:   queue_epoch 16 byte của mọi mốc của Agent trong tài liệu.
//
// Trả nil khi epoch đã là hàng đợi hiện hành hoặc vừa được thêm; lỗi bọc
// errImportConflict khi Agent không có hoặc đã có epoch khác; lỗi database.
func importAgentEpoch(ctx context.Context, tx *sql.Tx, agent string, epoch []byte) error {
	var exists int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM agent WHERE agent_id = $1 FOR NO KEY UPDATE`, agent).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: Agent %s không có ở Agent Management", errImportConflict, agent)
	}
	if err != nil {
		return fmt.Errorf("khoá Agent %s: %w", agent, err)
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT queue_epoch, state FROM agent_queue_epoch
		WHERE agent_id = $1 ORDER BY queue_epoch FOR UPDATE`, agent)
	if err != nil {
		return fmt.Errorf("khoá epoch của Agent %s: %w", agent, err)
	}
	var known int
	current := false
	for rows.Next() {
		var stored []byte
		var state int16
		if err := rows.Scan(&stored, &state); err != nil {
			_ = rows.Close()
			return fmt.Errorf("đọc epoch của Agent %s: %w", agent, err)
		}
		known++
		current = current || bytes.Equal(stored, epoch) && state == epochCurrent
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("đọc epoch của Agent %s: %w", agent, err)
	}
	switch {
	case current:
		// Lần chạy trước, hoặc Gateway mới đã mở phiên cùng hàng đợi.
		return nil
	case known > 0:
		return fmt.Errorf("%w: Agent %s đã có hàng đợi khác", errImportConflict, agent)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_queue_epoch (agent_id, queue_epoch, state, first_seen_at)
		VALUES ($1, $2, $3, clock_timestamp())`, agent, epoch, epochCurrent); err != nil {
		return fmt.Errorf("lưu epoch của Agent %s: %w", agent, err)
	}
	return nil
}

// importCursor thêm một mốc chép, hoặc giữ mốc đã có nếu cùng epoch và
// không thấp hơn.
//
// Tham số:
//   - ctx, tx: giao dịch của lần chép, đã khoá Agent và epoch.
//   - c:       hàng của tài liệu đã kiểm.
//
// Trả true khi vừa thêm, false khi giữ mốc đã có; lỗi bọc errImportConflict
// khi mốc đã có mang epoch khác hoặc thấp hơn mốc chép (Gateway mới mở trước
// khi chép, hay dữ liệu đã bị sửa); lỗi database.
func importCursor(ctx context.Context, tx *sql.Tx, c receivecursorcontract.Cursor) (bool, error) {
	var epoch []byte
	var acked int64
	err := tx.QueryRowContext(ctx, `
		SELECT queue_epoch, acked_seq FROM agent_receive_cursor
		WHERE agent_id = $1 AND stream = $2 FOR UPDATE`, c.AgentID, c.Stream).Scan(&epoch, &acked)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_receive_cursor (agent_id, stream, queue_epoch, acked_seq)
			VALUES ($1, $2, $3, $4)`, c.AgentID, c.Stream, c.Epoch(), c.AckedSeq); err != nil {
			return false, fmt.Errorf("thêm mốc Agent %s luồng %d: %w", c.AgentID, c.Stream, err)
		}
		return true, nil
	case err != nil:
		return false, fmt.Errorf("khoá mốc Agent %s luồng %d: %w", c.AgentID, c.Stream, err)
	case !bytes.Equal(epoch, c.Epoch()):
		return false, fmt.Errorf("%w: Agent %s luồng %d mang epoch khác", errImportConflict, c.AgentID, c.Stream)
	case acked < c.AckedSeq:
		return false, fmt.Errorf("%w: Agent %s luồng %d có mốc %d thấp hơn mốc chép %d",
			errImportConflict, c.AgentID, c.Stream, acked, c.AckedSeq)
	}
	return false, nil
}

// importCommand chạy "edr-agent-management receive-cursor import": đọc tài
// liệu từ in, mở database bằng EDR_AGENT_MANAGEMENT_DATABASE_URL (chạy trong
// job agent-management-migrate để dùng role migration) và in một dòng kết quả.
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - in:     stdin, tài liệu của "edr-agent-gateway receive-cursor export".
//   - stdout: nơi in "receive-cursor import agents=… inserted=… kept=…".
//
// Trả lỗi mở database hoặc lỗi của ImportReceiveCursors; khi lỗi, Agent
// Management giữ nguyên dữ liệu trước lần chạy.
func importCommand(ctx context.Context, in io.Reader, stdout io.Writer) error {
	db, err := postgres.OpenFromEnv(ctx, "EDR_AGENT_MANAGEMENT_DATABASE_URL")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	result, err := ImportReceiveCursors(ctx, db, in)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "receive-cursor import agents=%d inserted=%d kept=%d\n", result.Agents, result.Inserted, result.Kept)
	return err
}
