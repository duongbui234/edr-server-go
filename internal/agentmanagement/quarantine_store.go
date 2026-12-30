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
	// counted, total, kept là số dòng và số tệp đang cách ly của bản cài, đọc một lần khi gặp mục mới đầu tiên rồi tự cộng trừ.
	// Đếm lại ở từng bản ghi thì một lô 256 sự kiện của bản cài đã đầy mất nhiều giây, và mọi Máy khác cùng partition phải
	// chờ. Trong một giao dịch chỉ có consumer này thêm dòng, còn lượt xoá theo hạn chỉ làm số thật nhỏ hơn.
	counted     bool
	total, kept int
	// skipped gom lý do của mọi mục và phần bị bỏ. Bên gọi chỉ đếm vào số đo sau khi commit, để lô bị thử lại không
	// được đếm nhiều lần.
	skipped []string
	// quarantined là mã các mục mà sự kiện cách ly trong lô vừa chuyển sang đang cách ly. Bản kê không tính: nó liệt kê cả tệp
	// cách ly từ trước. Bản đang thử đếm theo danh sách này (06.20 mục 26.3).
	quarantined []string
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
	dropped, turned, err := w.save(ctx, []quarantineItem{*item}, present, seq)
	if present {
		w.quarantined = append(w.quarantined, turned...)
	}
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
	result, err := w.tx.ExecContext(ctx, `
		UPDATE agent_quarantine_item
		SET present = false, received_at = $5, record_seq = $6
		WHERE agent_id = $1 AND present AND item_id > $2 COLLATE "C" AND ($3 = '' OR item_id <= $3 COLLATE "C") -- $3 rỗng: tới hết.
		  AND item_id <> ALL ($4::text[]) AND (received_at, record_seq) < ($5::timestamptz, $6::bigint)`,
		w.agentID, part.after, part.through, part.listed, w.receivedAt, seq)
	if err != nil {
		return fmt.Errorf("ghi tệp đã rời khu cách ly theo bản kê: %w", err)
	}
	gone, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("ghi tệp đã rời khu cách ly theo bản kê: %w", err)
	}
	w.kept -= int(gone)                                   // Chưa đếm thì số này bị ghi đè lúc đếm.
	dropped, _, err := w.save(ctx, part.items, true, seq) // Không đếm cho bản đang thử.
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

// save ghi các mục của một tin tại số thứ tự seq.
//
// Tham số:
//   - items:   mã khác nhau từng đôi; hai dòng cùng mã làm câu ghi theo lô trả 21000.
//   - present: true khi tin nói tệp đang trong khu cách ly, false khi tệp đã rời.
//   - seq:     số bản ghi, nửa sau của vị trí.
//
// Trả thêm turned: mã các mục vừa đổi trạng thái theo present (mục mới, hoặc đổi từ trạng thái kia sang).
//
// Trả số mục mới bị bỏ vì chạm trần (Đ9): quá MaxQuarantineItems tệp đang cách ly, hoặc quá MaxQuarantineRows dòng tính
// cả dấu của tệp đã rời. Mục đã có dòng luôn được cập nhật. Tin nói tệp đã rời chỉ tính trần sau, vì dấu đó chặn tin
// cách ly tới muộn làm tệp hiện lại.
func (w *quarantineWriter) save(ctx context.Context, items []quarantineItem, present bool, seq int64) (dropped int, turned []string, err error) {
	if len(items) == 0 {
		return 0, nil, nil
	}
	known, err := w.knownItems(ctx, items)
	if err != nil {
		return 0, nil, err
	}
	admitted := make([]quarantineItem, 0, len(items))
	for _, item := range items {
		if _, exists := known[item.id]; !exists {
			if err := w.count(ctx); err != nil {
				return 0, nil, err
			}
			if w.total >= contract.MaxQuarantineRows || present && w.kept >= contract.MaxQuarantineItems {
				dropped++
				continue
			}
			w.total++
			if present {
				w.kept++
			}
		}
		admitted = append(admitted, item)
	}
	applied, err := w.upsert(ctx, admitted, present, seq)
	if err != nil {
		return 0, nil, err
	}
	for _, id := range applied {
		if was, exists := known[id]; !exists || was != present {
			turned = append(turned, id)
		}
		switch was, exists := known[id]; {
		case !exists, was == present: // Mục mới đã cộng ở trên.
		case present:
			w.kept++
		default:
			w.kept--
		}
	}
	return dropped, turned, nil
}

// count đọc số dòng và số tệp đang cách ly của bản cài, một lần cho cả lô. Trả lỗi database.
func (w *quarantineWriter) count(ctx context.Context) error {
	if w.counted {
		return nil
	}
	if err := w.tx.QueryRowContext(ctx, `
		SELECT count(*), count(*) FILTER (WHERE present) FROM agent_quarantine_item WHERE agent_id = $1`, w.agentID).Scan(&w.total, &w.kept); err != nil {
		return fmt.Errorf("đếm tệp cách ly của bản cài: %w", err)
	}
	w.counted = true
	return nil
}

// knownItems trả các mục đã có dòng trong items, kèm tệp có đang trong khu cách ly không. Trả lỗi database.
func (w *quarantineWriter) knownItems(ctx context.Context, items []quarantineItem) (map[string]bool, error) {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.id)
	}
	rows, err := w.tx.QueryContext(ctx, `
		SELECT item_id, present FROM agent_quarantine_item WHERE agent_id = $1 AND item_id = ANY ($2::text[])`, w.agentID, ids)
	if err != nil {
		return nil, fmt.Errorf("tìm mục cách ly đã có: %w", err)
	}
	defer func() { _ = rows.Close() }()
	known := make(map[string]bool, len(items))
	for rows.Next() {
		var id string
		var present bool
		if err := rows.Scan(&id, &present); err != nil {
			return nil, fmt.Errorf("đọc mục cách ly đã có: %w", err)
		}
		known[id] = present
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt mục cách ly đã có: %w", err)
	}
	return known, nil
}

// upsert ghi các mục đã qua bước xét trần; items, present và seq như save. Trả mã các mục thật sự đổi: mục có tin mới hơn trong
// database thì đứng yên. Lỗi là lỗi database.
func (w *quarantineWriter) upsert(ctx context.Context, items []quarantineItem, present bool, seq int64) (applied []string, err error) {
	n := len(items)
	ids, names, paths, sums := make([]string, n), make([]string, n), make([]sql.NullString, n), make([][]byte, n)
	detections, sizes, times := make([]sql.NullString, n), make([]sql.NullInt64, n), make([]time.Time, n)
	for i, item := range items {
		ids[i], names[i], paths[i], sums[i] = item.id, item.fileName, item.path, item.sha256
		detections[i], sizes[i], times[i] = item.detection, item.size, item.quarantinedAt
	}
	rows, err := w.tx.QueryContext(ctx, `
		INSERT INTO agent_quarantine_item AS q
			(agent_id, item_id, present, received_at, record_seq, file_name, path, sha256, detection_type, size_bytes, quarantined_at)
		SELECT $1, i.item_id, $2, $3, $4, i.file_name, i.path, i.sha256, i.detection_type, i.size_bytes, i.quarantined_at
		FROM unnest($5::text[], $6::text[], $7::text[], $8::bytea[], $9::text[], $10::bigint[], $11::timestamptz[])
			AS i(item_id, file_name, path, sha256, detection_type, size_bytes, quarantined_at)
		ON CONFLICT (agent_id, item_id) DO UPDATE
		SET present = EXCLUDED.present, received_at = EXCLUDED.received_at, record_seq = EXCLUDED.record_seq, file_name = EXCLUDED.file_name,
		    path = COALESCE(EXCLUDED.path, q.path), sha256 = COALESCE(EXCLUDED.sha256, q.sha256), -- Tin khôi phục có thể thiếu các trường này.
		    detection_type = COALESCE(EXCLUDED.detection_type, q.detection_type), size_bytes = COALESCE(EXCLUDED.size_bytes, q.size_bytes),
		    quarantined_at = CASE WHEN EXCLUDED.present AND NOT q.present THEN EXCLUDED.quarantined_at ELSE q.quarantined_at END
		WHERE (q.received_at, q.record_seq) < (EXCLUDED.received_at, EXCLUDED.record_seq)
		RETURNING q.item_id`,
		w.agentID, present, w.receivedAt, seq, ids, names, paths, sums, detections, sizes, times)
	if err != nil {
		return nil, fmt.Errorf("ghi tệp cách ly: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("đọc mục cách ly vừa ghi: %w", err)
		}
		applied = append(applied, id)
	}
	if err := rows.Err(); err != nil { // Câu ghi trả từng dòng nên lỗi ràng buộc có thể tới ở đây.
		return nil, fmt.Errorf("ghi tệp cách ly: %w", err)
	}
	return applied, nil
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

// saveTrialFiles ghi các tệp vừa bị cách ly vào bản đang thử, trong cùng giao dịch ghi danh sách cách ly (06.20 mục 26.3). Không
// có bản đang thử, Máy không thuộc nhóm thử và chưa được phép nạp, hoặc lô tới trước lần cho phép đầu tiên thì không ghi gì.
//
// Tham số:
//   - agentID:    bản cài đã gửi lô.
//   - receivedAt: giờ server nhận lô, không phải giờ Máy ghi: Máy sai giờ không được làm bản xấu lọt qua.
//   - items:      mã các mục vừa chuyển sang đang cách ly.
//
// Trả lỗi database; bên gọi phải rollback cả lô.
func saveTrialFiles(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, receivedAt time.Time, items []string) error {
	if len(items) == 0 {
		return nil
	}
	// Trần: quá 10 tệp là đã giữ lại, không cần đếm hết 10.000 tệp của một Máy. Trần tính phần chưa ai cho qua của cả bản.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO content_trial_file (release_id, agent_id, item_id, received_at)
		SELECT ctr.release_id, a.agent_id, i.item_id, $3
		FROM agent a`+contentTargetJoin+`
		CROSS JOIN unnest($2::text[]) AS i(item_id)
		WHERE a.agent_id = $1 AND ctr.release_id IS NOT NULL
		  AND (ctg.group_id IS NOT NULL OR EXISTS (SELECT 1 FROM content_load l WHERE l.release_id = ctr.release_id AND l.agent_id = a.agent_id))
		  -- Chỉ tính từ lúc Máy đầu tiên được phép nạp: trước đó thì tệp do bản cũ bắt.
		  AND $3 >= (SELECT min(first_asked_at) FROM content_load WHERE release_id = ctr.release_id)
		  -- Quá 10 tệp là đã giữ lại, không cần đếm hết 10.000 tệp của một Máy (Đ21).
		  AND (SELECT count(*) FROM content_trial_file WHERE release_id = ctr.release_id AND NOT acknowledged) < $4::bigint
		ON CONFLICT DO NOTHING`, // Tin trùng, hoặc cùng tệp được báo lại.
		agentID, items, receivedAt, contract.MaxTrialQuarantineFiles); err != nil {
		return fmt.Errorf("ghi tệp bị cách ly trong lúc thử: %w", err)
	}
	return nil
}
