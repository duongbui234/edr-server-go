package agentmanagement

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Tệp này áp sự kiện cách ly và bản kê vào PostgreSQL (LLD 9.4 mục 5).
//
// Vị trí của một tin là cặp (giờ giữ chỗ lô, số bản ghi trên luồng SCAN). Một dòng chỉ đổi khi vị trí của tin lớn hơn vị
// trí đang lưu, nên tin trùng, tin tới ngược thứ tự và tin phát lại từ DLQ ra cùng một danh sách.

// quarantineWriter áp các bản ghi cách ly của một lô SCAN trong giao dịch của bên gọi.
type quarantineWriter struct {
	tx         *sql.Tx
	agentID    uuid.UUID // Bản cài đã gửi, từ envelope do Gateway điền.
	receivedAt time.Time // Nửa đầu của vị trí, chung cho cả lô.
	now        time.Time // Giờ Agent Management, để kẹp giờ của Máy.
	// skipped gom lý do của mọi mục và phần bị bỏ. Bên gọi chỉ đếm vào số đo sau khi commit, để lô bị thử lại không
	// được đếm nhiều lần.
	skipped []string
}

// apply áp một bản ghi của luồng SCAN tại số thứ tự seq. Bản ghi không phải sự kiện cách ly hay bản kê thì không làm gì.
// Trả lỗi database; bên gọi phải rollback cả lô.
func (w *quarantineWriter) apply(ctx context.Context, record *scanv1.ScanItemV1, seq int64) error {
	switch {
	case record.GetQuarantineEvent() != nil:
		return w.applyEvent(ctx, record.GetQuarantineEvent(), record.GetEventTimeUnixMs(), seq)
	case record.GetQuarantineInventory() != nil:
		return w.applyInventory(ctx, record.GetQuarantineInventory(), seq)
	default:
		return nil
	}
}

// applyEvent áp một sự kiện cách ly, khôi phục hoặc xoá (LLD 9.4 mục 5.1). Sự kiện có dữ liệu sai hay mục bị bỏ vì chạm
// trần thì để lại dấu thiếu.
func (w *quarantineWriter) applyEvent(ctx context.Context, event *scanv1.QuarantineEvent, eventTimeMs, seq int64) error {
	item, present, skipped := readQuarantineEvent(event, eventTimeMs, w.receivedAt, w.now)
	if skipped != "" {
		return w.markIncomplete(ctx, false, skipped)
	}
	if item == nil {
		return nil
	}
	dropped, err := w.save(ctx, []quarantineItem{*item}, present, seq)
	if err != nil || dropped == 0 {
		return err
	}
	return w.markIncomplete(ctx, false, quarantineSkipLimit)
}

// applyInventory áp một phần bản kê (LLD 9.4 mục 5.2): sửa đúng khoảng mã mà phần này kể, rồi ghi nhận phần đã tới.
//
// Phần của một bản kê cũ hơn bản đang nhận vẫn sửa các mục theo vị trí, nhưng không ghi dấu nào: bản đang nhận mới nói
// được danh sách có đủ hay không.
func (w *quarantineWriter) applyInventory(ctx context.Context, inventory *scanv1.QuarantineInventoryV1, seq int64) error {
	part, ok := readInventoryPart(inventory, w.receivedAt, w.now)
	if !ok {
		// Thiếu phần này thì bản kê không bao giờ đủ, nên không cần dirty mới giữ được dấu thiếu.
		return w.markIncomplete(ctx, false, quarantineSkipInventory)
	}
	// Ghi mục đã rời trước rồi mới thêm mục mới: khu cách ly vừa đổi sạch 10.000 tệp thì mục cũ không được chiếm chỗ của
	// mục mới. Hai tập mã rời nhau nên thứ tự không đổi kết quả nào khác.
	if _, err := w.tx.ExecContext(ctx, `
		UPDATE agent_quarantine_item
		SET present = false, received_at = $5, record_seq = $6
		WHERE agent_id = $1 AND present AND item_id > $2 COLLATE "C" AND ($3 = '' OR item_id <= $3 COLLATE "C") -- $3 rỗng: tới hết.
		  AND item_id <> ALL ($4::text[]) AND (received_at, record_seq) < ($5::timestamptz, $6::bigint)`,
		w.agentID, part.after, part.through, part.listed, w.receivedAt, seq); err != nil {
		return fmt.Errorf("ghi tệp đã rời khu cách ly theo bản kê: %w", err)
	}
	dropped, err := w.save(ctx, part.items, true, seq)
	if err != nil {
		return err
	}
	skipped := part.skipped
	for range dropped {
		skipped = append(skipped, quarantineSkipLimit)
	}
	current, err := w.recordPart(ctx, part, seq)
	if err != nil {
		return err
	}
	if !current {
		w.skipped = append(w.skipped, skipped...) // Vẫn đếm vào số đo.
		return nil
	}
	if len(skipped) > 0 {
		if err := w.markIncomplete(ctx, true, skipped...); err != nil {
			return err
		}
	}
	return w.completeInventory(ctx)
}

// save ghi các mục của một tin tại số thứ tự seq bằng một câu.
//
// Tham số:
//   - items:   mã khác nhau từng đôi; hai dòng cùng mã làm PostgreSQL trả 21000.
//   - present: true khi tin nói tệp đang trong khu cách ly, false khi tệp đã rời.
//   - seq:     số bản ghi, nửa sau của vị trí.
//
// Trả số mục mới bị bỏ vì chạm trần (Đ9): quá MaxQuarantineItems tệp đang cách ly, hoặc quá MaxQuarantineRows dòng tính
// cả dấu của tệp đã rời. Mục đã có dòng luôn được cập nhật. Tin nói tệp đã rời chỉ tính trần sau, vì dấu đó chặn tin
// cách ly tới muộn làm tệp hiện lại.
func (w *quarantineWriter) save(ctx context.Context, items []quarantineItem, present bool, seq int64) (dropped int, err error) {
	if len(items) == 0 {
		return 0, nil
	}
	n := len(items)
	ids, names, paths, sums := make([]string, n), make([]string, n), make([]sql.NullString, n), make([][]byte, n)
	detections, sizes, times := make([]sql.NullString, n), make([]sql.NullInt64, n), make([]time.Time, n)
	for i, item := range items {
		ids[i], names[i], paths[i], sums[i] = item.id, item.fileName, item.path, item.sha256
		detections[i], sizes[i], times[i] = item.detection, item.size, item.quarantinedAt
	}
	if err := w.tx.QueryRowContext(ctx, `
		WITH input AS (
			SELECT * FROM unnest($5::text[], $6::text[], $7::text[], $8::bytea[], $9::text[], $10::bigint[], $11::timestamptz[])
				WITH ORDINALITY AS i(item_id, file_name, path, sha256, detection_type, size_bytes, quarantined_at, n)
		), fresh AS ( -- Mục chưa có dòng, đánh số theo thứ tự trong tin.
			SELECT i.item_id, row_number() OVER (ORDER BY i.n) AS rank
			FROM input i
			WHERE NOT EXISTS (SELECT 1 FROM agent_quarantine_item q WHERE q.agent_id = $1 AND q.item_id = i.item_id)
		), held AS ( -- Chỉ phải đếm khi có mục mới.
			SELECT count(*) AS total, count(*) FILTER (WHERE present) AS kept
			FROM agent_quarantine_item WHERE agent_id = $1 AND EXISTS (SELECT 1 FROM fresh)
		), dropped AS (
			SELECT f.item_id FROM fresh f CROSS JOIN held h
			WHERE h.total + f.rank > $13 OR ($2 AND h.kept + f.rank > $12)
		), saved AS (
			INSERT INTO agent_quarantine_item AS q
				(agent_id, item_id, present, received_at, record_seq, file_name, path, sha256, detection_type, size_bytes, quarantined_at)
			SELECT $1, i.item_id, $2, $3, $4, i.file_name, i.path, i.sha256, i.detection_type, i.size_bytes, i.quarantined_at
			FROM input i WHERE NOT EXISTS (SELECT 1 FROM dropped d WHERE d.item_id = i.item_id)
			ON CONFLICT (agent_id, item_id) DO UPDATE
			SET present = EXCLUDED.present, received_at = EXCLUDED.received_at, record_seq = EXCLUDED.record_seq, file_name = EXCLUDED.file_name,
			    path = COALESCE(EXCLUDED.path, q.path), sha256 = COALESCE(EXCLUDED.sha256, q.sha256), -- Tin khôi phục có thể thiếu các trường này.
			    detection_type = COALESCE(EXCLUDED.detection_type, q.detection_type), size_bytes = COALESCE(EXCLUDED.size_bytes, q.size_bytes),
			    quarantined_at = CASE WHEN EXCLUDED.present AND NOT q.present THEN EXCLUDED.quarantined_at ELSE q.quarantined_at END
			WHERE (q.received_at, q.record_seq) < (EXCLUDED.received_at, EXCLUDED.record_seq)
		)
		SELECT count(*) FROM dropped`,
		w.agentID, present, w.receivedAt, seq, ids, names, paths, sums, detections, sizes, times,
		contract.MaxQuarantineItems, contract.MaxQuarantineRows).Scan(&dropped); err != nil {
		return 0, fmt.Errorf("ghi tệp cách ly: %w", err)
	}
	return dropped, nil
}

// recordPart ghi nhận phần part của bản kê đã tới. Trả current = false khi phần thuộc một bản kê cũ hơn bản đang nhận,
// ví dụ do DLQ phát lại; khi đó không gì đổi.
func (w *quarantineWriter) recordPart(ctx context.Context, part inventoryPart, seq int64) (current bool, err error) {
	result, err := w.tx.ExecContext(ctx, `
		INSERT INTO agent_quarantine_inventory AS i (agent_id, inventory_id, received_at, record_seq, parts, part_count)
		VALUES ($1, $2, $3, $4, ARRAY[$5::integer], $6)
		ON CONFLICT (agent_id) DO UPDATE
		SET inventory_id = EXCLUDED.inventory_id, part_count = EXCLUDED.part_count,
		    dirty = i.dirty AND i.inventory_id IS NOT DISTINCT FROM EXCLUDED.inventory_id,
		    received_at = GREATEST(i.received_at, EXCLUDED.received_at),
		    record_seq = CASE WHEN (i.received_at, i.record_seq) < (EXCLUDED.received_at, EXCLUDED.record_seq) THEN EXCLUDED.record_seq ELSE i.record_seq END,
		    parts = CASE WHEN i.inventory_id = EXCLUDED.inventory_id
		                 THEN (SELECT array_agg(DISTINCT p ORDER BY p) FROM unnest(i.parts || EXCLUDED.parts) AS p) ELSE EXCLUDED.parts END
		WHERE i.inventory_id = EXCLUDED.inventory_id OR (i.received_at, i.record_seq) < (EXCLUDED.received_at, EXCLUDED.record_seq)`,
		w.agentID, part.id, w.receivedAt, seq, part.number, part.count)
	if err != nil {
		return false, fmt.Errorf("ghi phần bản kê đã tới: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("ghi phần bản kê đã tới: %w", err)
	}
	return n == 1, nil
}

// completeInventory chốt bản kê đang nhận khi vừa đủ phần: ghi giờ của nó, và xoá dấu thiếu nếu nó sạch. Chưa đủ phần, hoặc
// bản kê này đã chốt rồi, thì không đổi gì.
func (w *quarantineWriter) completeInventory(ctx context.Context) error {
	if _, err := w.tx.ExecContext(ctx, `
		UPDATE agent_quarantine_inventory SET complete_id = inventory_id, complete_at = received_at, skipped = dirty
		WHERE agent_id = $1 AND cardinality(parts) >= part_count AND complete_id IS DISTINCT FROM inventory_id`, w.agentID); err != nil {
		return fmt.Errorf("chốt bản kê đủ phần: %w", err)
	}
	return nil
}

// markIncomplete ghi dấu danh sách đang thiếu và nhớ các lý do để đếm.
//
//   - dirty:   true khi mục bị bỏ nằm trong bản kê đang nhận. Bản kê đó đủ phần cũng không được xoá dấu thiếu.
//   - reasons: mỗi mục hoặc phần bị bỏ một phần tử.
func (w *quarantineWriter) markIncomplete(ctx context.Context, dirty bool, reasons ...string) error {
	w.skipped = append(w.skipped, reasons...)
	return markQuarantineIncomplete(ctx, w.tx, w.agentID, dirty)
}

// markQuarantineIncomplete ghi dấu danh sách tệp cách ly của bản cài agentID đang thiếu, để trang nói vậy tới khi có một
// bản kê đủ phần mà không phải bỏ mục nào. db là giao dịch của lô, hoặc pool khi giao dịch của lô đã quay lui.
func markQuarantineIncomplete(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, agentID uuid.UUID, dirty bool) error {
	if _, err := db.ExecContext(ctx, `
		INSERT INTO agent_quarantine_inventory AS i (agent_id, skipped, dirty) VALUES ($1, true, $2)
		ON CONFLICT (agent_id) DO UPDATE SET skipped = true, dirty = i.dirty OR EXCLUDED.dirty`, agentID, dirty); err != nil {
		return fmt.Errorf("ghi dấu danh sách tệp cách ly đang thiếu: %w", err)
	}
	return nil
}
