package agentgateway

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// knownStreams là các luồng của hợp đồng uplink (enum Stream của 06.1). Mỗi
// luồng một dãy số liền mạch và một dòng mốc trong agent_receive_cursor.
//
// Câu SQL nhận stream dưới dạng int32 (kiểu gốc của enum protobuf); cột
// smallint của PostgreSQL nhận được vì mọi giá trị nằm trong 1–5 (CHECK của
// bảng).
var knownStreams = []uplinkv1.Stream{
	uplinkv1.Stream_STREAM_TELEMETRY,
	uplinkv1.Stream_STREAM_ALERT,
	uplinkv1.Stream_STREAM_SCAN,
	uplinkv1.Stream_STREAM_STATUS,
	uplinkv1.Stream_STREAM_COMMAND_RESULT,
}

// errEpochChanged: agent mở phiên với queue_epoch khác epoch đã lưu, tức
// agent đã tạo lại hàng đợi. Đối chiếu epoch (ghi khoảng mất kind 2, đưa mốc
// về 0) là việc của Phase 2 (spec Phase 0, "Out of Scope"). Phase 0 đóng
// phiên thay vì trả mốc của hàng đợi cũ: mốc cũ làm agent bỏ nhầm bản ghi mới
// chưa gửi.
var errEpochChanged = errors.New("queue_epoch khác epoch đã lưu (đối chiếu epoch ở Phase 2)")

// cursorStore đọc và ghi mốc đã nhận trong database của Gateway (spec Phase
// 0, "Dữ liệu": Gateway sở hữu agent_receive_cursor). Ở Phase 0 mốc chỉ dùng
// để trả HelloResult và Ack; giữ chỗ quanh lần ghi Redpanda (cột pending_*)
// làm ở việc 2.1.
type cursorStore struct {
	// db: database edr_agent_gateway, đã chạy migration của Gateway.
	db *sql.DB
}

// open tạo dòng mốc còn thiếu cho mọi luồng của agent rồi trả mốc hiện tại,
// cho HelloResult.received (06.1, "Mở phiên và đối chiếu mốc", ca "chưa có
// hàng tiến độ": mốc 0 với epoch của Hello).
//
// Phase 0 không đối chiếu mốc agent báo trong Hello.last_seen_ack (Phase 2):
// server trả mốc của chính nó, agent bỏ các bản ghi tới mốc đó.
//
// Tham số:
//   - ctx: hạn chờ của bước mở phiên.
//   - key: agent và queue_epoch của phiên.
//
// Trả mốc theo thứ tự knownStreams. errEpochChanged khi một luồng đã lưu
// epoch khác; lỗi khác khi database lỗi.
func (c *cursorStore) open(ctx context.Context, key queueKey) ([]*uplinkv1.Cursor, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch mốc: %w", err)
	}
	// Rollback sau Commit không làm gì; để đây cho mọi nhánh lỗi.
	defer func() { _ = tx.Rollback() }()

	result := make([]*uplinkv1.Cursor, 0, len(knownStreams))
	for _, stream := range knownStreams {
		// ON CONFLICT DO NOTHING: phiên trước đã tạo dòng thì giữ nguyên mốc.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_receive_cursor (agent_id, stream, queue_epoch) VALUES ($1, $2, $3)
			ON CONFLICT (agent_id, stream) DO NOTHING`, key.agentID, int32(stream), key.epoch); err != nil {
			return nil, fmt.Errorf("tạo mốc: %w", err)
		}
		var (
			stored []byte
			acked  int64
		)
		if err := tx.QueryRowContext(ctx, `
			SELECT queue_epoch, acked_seq FROM agent_receive_cursor WHERE agent_id = $1 AND stream = $2`,
			key.agentID, int32(stream)).Scan(&stored, &acked); err != nil {
			return nil, fmt.Errorf("đọc mốc: %w", err)
		}
		if !bytes.Equal(stored, key.epoch) {
			return nil, errEpochChanged
		}
		result = append(result, &uplinkv1.Cursor{Stream: stream, AckedSeq: acked})
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit mốc: %w", err)
	}
	return result, nil
}

// queueKey xác định hàng đợi gửi của một agent: agent_id (từ chứng chỉ đã
// xác thực, không từ nội dung agent gửi) và queue_epoch (16 byte trong
// Hello). Mốc chỉ ghi được khi dòng mốc còn mang đúng epoch này.
type queueKey struct {
	// agentID: lấy từ URI trong chứng chỉ (agentIDFromChains).
	agentID uuid.UUID
	// epoch: queue_epoch của phiên, đã kiểm độ dài.
	epoch []byte
}

// batchOutcome là kết quả ghi mốc cho một lô.
type batchOutcome struct {
	// acked: mốc sau lô, trả trong Ack; chỉ có nghĩa khi gap = false.
	acked int64
	// gap: lô bắt đầu sau mốc + 1 (SEQ_GAP); mốc giữ nguyên.
	gap bool
	// expected: số agent phải gửi tiếp (mốc + 1), khi gap = true.
	expected int64
}

// advance ghi mốc cho một lô đã kiểm hợp lệ, theo bước 2 và 4 của "Trình tự
// ghi lô" (06.1), phần Phase 0: chưa giữ chỗ, chưa ghi Redpanda.
//   - last ≤ mốc: lô đã nhận trọn (agent gửi lại), trả mốc hiện tại;
//   - first > mốc + 1: khoảng thiếu, trả expected = mốc + 1, giữ mốc;
//   - còn lại (nối tiếp hoặc chồng lên mốc): mốc = last.
//
// Tham số:
//   - ctx:    hạn chờ.
//   - key:    agent và queue_epoch của phiên; dòng mốc phải còn mang epoch này.
//   - stream: luồng của lô.
//   - first:  first_seq của lô (≥ 1, đã kiểm).
//   - last:   first_seq + count − 1.
//
// Trả kết quả; errEpochChanged khi dòng mốc không còn mang epoch của phiên;
// lỗi khác khi database lỗi.
func (c *cursorStore) advance(ctx context.Context, key queueKey, stream uplinkv1.Stream, first, last int64) (batchOutcome, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return batchOutcome{}, fmt.Errorf("mở giao dịch mốc: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var acked int64
	// FOR UPDATE: hai phiên cùng agent (Phase 0 chưa đóng phiên trùng) không
	// đọc cùng mốc rồi ghi đè lên nhau.
	err = tx.QueryRowContext(ctx, `
		SELECT acked_seq FROM agent_receive_cursor
		WHERE agent_id = $1 AND stream = $2 AND queue_epoch = $3 FOR UPDATE`,
		key.agentID, int32(stream), key.epoch).Scan(&acked)
	if errors.Is(err, sql.ErrNoRows) {
		return batchOutcome{}, errEpochChanged
	}
	if err != nil {
		return batchOutcome{}, fmt.Errorf("đọc mốc: %w", err)
	}
	switch {
	case last <= acked:
		return batchOutcome{acked: acked}, nil
	case first > acked+1:
		return batchOutcome{gap: true, expected: acked + 1}, nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_receive_cursor SET acked_seq = $3 WHERE agent_id = $1 AND stream = $2`,
		key.agentID, int32(stream), last); err != nil {
		return batchOutcome{}, fmt.Errorf("ghi mốc: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return batchOutcome{}, fmt.Errorf("commit mốc: %w", err)
	}
	return batchOutcome{acked: last}, nil
}
