package agentmanagement

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// restoreNotDone là các trạng thái mà lệnh khôi phục chắc chắn không trả tệp về, nên ngoại lệ của nó phải bị gỡ (LLD 9.4
// mục 6.3). Không rõ kết quả không nằm ở đây: tệp có thể đã về chỗ cũ (Đ7).
const restoreNotDone = `('failed', 'interrupted', 'expired', 'cancelled')`

// ListQuarantineItems trả một trang tệp Agent đang giữ trong khu cách ly, mới cách ly trước, kèm lệnh khôi phục gần nhất của
// từng tệp (LLD 9.4 mục 8.3). Hỏi đúng một item_id thì trả cả tệp đã rời khu cách ly, với gone = true; server chưa thấy mục đó
// thì danh sách rỗng, không phải NOT_FOUND, vì sự kiện cách ly có thể tới sau cảnh báo vài giây.
//
// Lỗi: PERMISSION_DENIED khi sai vai trò; INVALID_ARGUMENT khi ID, limit hay cursor sai; NOT_FOUND khi bản cài không có hoặc
// ngoài phạm vi (có ghi kiểm toán); UNAVAILABLE khi không đọc được kho hoặc không ghi được kiểm toán đó.
func (s *quarantineService) ListQuarantineItems(ctx context.Context, req *am.ListQuarantineItemsRequest) (*am.ListQuarantineItemsResponse, error) {
	scope, event, err := authorizeCommand(ctx, req.GetActor(), commandReaders)
	if err != nil {
		return nil, err
	}
	agentID, err := parseMachineID(req.GetAgentId())
	if err != nil {
		return nil, err
	}
	if req.GetItemId() != "" && !printableID(req.GetItemId(), contract.MaxQuarantineItemID) {
		return nil, adminInvalid()
	}
	limit, after, err := quarantinePage(req.GetLimit(), req.GetCursor(), cursorOfItems, agentID)
	if err != nil {
		return nil, err
	}
	out := &am.ListQuarantineItemsResponse{}
	err = readSnapshot(ctx, s.db, func(tx *sql.Tx) error {
		agent, err := readQuarantineAgent(ctx, tx, scope, agentID)
		if err != nil {
			return err
		}
		out.CanRestore = agent.endedReason == "" && agent.restorable
		var completeAt sql.NullTime
		err = tx.QueryRowContext(ctx, `
			SELECT complete_at, skipped FROM agent_quarantine_inventory WHERE agent_id = $1`, agentID).Scan(&completeAt, &out.Incomplete)
		if err != nil && !errors.Is(err, sql.ErrNoRows) { // Không có dòng: chưa có bản kê nào và chưa bỏ mục nào.
			return fmt.Errorf("đọc bản kê cách ly: %w", err)
		}
		out.InventoryAt = machineTimestamp(completeAt)
		return s.readQuarantinePage(ctx, tx, agentID, req.GetItemId(), limit, after, out)
	})
	switch {
	case errors.Is(err, errAgentNotVisible):
		return nil, s.refuseRead(ctx, event, agentID)
	case err != nil:
		return nil, s.unavailable(ctx, "đọc tệp cách ly", err)
	}
	return out, nil
}

// readQuarantinePage đọc một trang tệp cách ly vào out trong ảnh chụp tx.
//
// Tham số:
//   - itemID: chỉ lấy đúng mục này, kể cả khi nó đã rời khu cách ly; rỗng là mọi mục đang giữ.
//   - limit:  số mục một trang.
//   - after:  hàng cuối của trang trước; giờ nil là từ đầu.
//
// Trả lỗi database.
func (s *quarantineService) readQuarantinePage(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, itemID string, limit int, after quarantineCursor, out *am.ListQuarantineItemsResponse) error {
	// Lệnh gần nhất lấy một lần cho cả trang: tìm riêng cho từng mục thì mỗi mục chưa từng khôi phục phải đi hết lịch sử lệnh
	// của bản cài.
	rows, err := tx.QueryContext(ctx, `
		WITH page AS (
			SELECT item_id, file_name, COALESCE(path, '') AS path, sha256, COALESCE(detection_type, '') AS detection_type, size_bytes, quarantined_at, present
			FROM agent_quarantine_item
			WHERE agent_id = $1 AND (present OR item_id = $2) AND ($2 = '' OR item_id = $2)
			  AND ($3::timestamptz IS NULL OR quarantined_at < $3 OR (quarantined_at = $3 AND item_id > $4 COLLATE "C"))
			ORDER BY quarantined_at DESC, item_id LIMIT $5
		), latest AS (
			SELECT DISTINCT ON (item_id) item_id, command_id, state FROM agent_command
			WHERE agent_id = $1 AND kind = 'restore' AND item_id IN (SELECT item_id FROM page)
			ORDER BY item_id, created_at DESC, command_id DESC
		)
		SELECT p.item_id, p.file_name, p.path, p.sha256, p.detection_type, p.size_bytes, p.quarantined_at, NOT p.present,
		       COALESCE(l.command_id::text, ''), COALESCE(l.state, '')
		FROM page p LEFT JOIN latest l ON l.item_id = p.item_id
		ORDER BY p.quarantined_at DESC, p.item_id`, agentID, itemID, after.at, after.key, limit+1)
	if err != nil {
		return fmt.Errorf("đọc tệp cách ly: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		item := &am.QuarantineItem{}
		var size sql.NullInt64
		var quarantinedAt time.Time
		if err := rows.Scan(&item.ItemId, &item.FileName, &item.Path, &item.Sha256, &item.DetectionType, &size, &quarantinedAt,
			&item.Gone, &item.CommandId, &item.CommandState); err != nil {
			return fmt.Errorf("đọc một tệp cách ly: %w", err)
		}
		if size.Valid { // Không biết cỡ khác với tệp rỗng.
			item.Size = &size.Int64
		}
		item.QuarantinedAt = timestamppb.New(quarantinedAt)
		if len(out.Items) == limit { // Dòng thừa chỉ để biết còn trang sau.
			last := out.Items[limit-1]
			out.NextCursor = encodeQuarantineCursor(cursorOfItems, agentID, last.GetQuarantinedAt().AsTime(), last.GetItemId())
			break
		}
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("duyệt tệp cách ly: %w", err)
	}
	return nil
}

// ListFileExceptions trả một trang ngoại lệ còn hiệu lực của một bản cài, mỗi SHA-256 một dòng, lần khôi phục gần nhất trước
// (LLD 9.4 mục 8.3). Ngoại lệ của lệnh đã hỏng coi như không còn, kể cả khi vòng quét 30 giây chưa gỡ nó (mục 6.3).
//
// Lỗi như ListQuarantineItems.
func (s *quarantineService) ListFileExceptions(ctx context.Context, req *am.ListFileExceptionsRequest) (*am.ListFileExceptionsResponse, error) {
	scope, event, err := authorizeCommand(ctx, req.GetActor(), commandReaders)
	if err != nil {
		return nil, err
	}
	agentID, err := parseMachineID(req.GetAgentId())
	if err != nil {
		return nil, err
	}
	limit, after, err := quarantinePage(req.GetLimit(), req.GetCursor(), cursorOfExceptions, agentID)
	if err != nil {
		return nil, err
	}
	out := &am.ListFileExceptionsResponse{}
	err = readSnapshot(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := readQuarantineAgent(ctx, tx, scope, agentID); err != nil {
			return err
		}
		return s.readExceptionPage(ctx, tx, agentID, limit, after, out)
	})
	switch {
	case errors.Is(err, errAgentNotVisible):
		return nil, s.refuseRead(ctx, event, agentID)
	case err != nil:
		return nil, s.unavailable(ctx, "đọc ngoại lệ tệp", err)
	}
	return out, nil
}

// readExceptionPage đọc một trang ngoại lệ vào out trong ảnh chụp tx. limit và after như readQuarantinePage. Trả lỗi database.
func (s *quarantineService) readExceptionPage(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, limit int, after quarantineCursor, out *am.ListFileExceptionsResponse) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT sha256, file_name, path, created_at, created_by_name, command_id, command_state
		FROM (
			SELECT DISTINCT ON (x.sha256) x.sha256, x.file_name, COALESCE(x.path, '') AS path, x.created_at, x.created_by_name, x.command_id,
			       COALESCE(c.state, '') AS command_state -- Rỗng khi lệnh đã xoá theo hạn lưu; ngoại lệ thì còn.
			FROM agent_file_exception x LEFT JOIN agent_command c ON c.command_id = x.command_id
			WHERE x.agent_id = $1 AND x.removed_at IS NULL AND COALESCE(c.state NOT IN `+restoreNotDone+`, true)
			ORDER BY x.sha256, x.created_at DESC, x.command_id DESC
		) live
		WHERE $2::timestamptz IS NULL OR created_at < $2 OR (created_at = $2 AND sha256 > $3::bytea)
		ORDER BY created_at DESC, sha256 LIMIT $4`, agentID, after.at, []byte(after.key), limit+1)
	if err != nil {
		return fmt.Errorf("đọc ngoại lệ tệp: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		item := &am.FileException{}
		var createdAt time.Time
		if err := rows.Scan(&item.Sha256, &item.FileName, &item.Path, &createdAt, &item.CreatedByName, &item.CommandId, &item.CommandState); err != nil {
			return fmt.Errorf("đọc một ngoại lệ tệp: %w", err)
		}
		item.CreatedAt = timestamppb.New(createdAt)
		if len(out.Items) == limit { // Dòng thừa chỉ để biết còn trang sau.
			last := out.Items[limit-1]
			out.NextCursor = encodeQuarantineCursor(cursorOfExceptions, agentID, last.GetCreatedAt().AsTime(), string(last.GetSha256()))
			break
		}
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("duyệt ngoại lệ tệp: %w", err)
	}
	return nil
}

// Danh sách mà một cursor thuộc về; byte đầu của cursor.
const (
	cursorOfItems      byte = 'q' // Tệp cách ly, khoá phụ là item_id.
	cursorOfExceptions byte = 'x' // Ngoại lệ tệp, khoá phụ là SHA-256.
)

// quarantineCursor là hàng cuối của trang trước. Không dùng adminCursor vì khoá phụ ở đây không phải UUID.
type quarantineCursor struct {
	at  *time.Time // Khoá sắp xếp thứ nhất; nil là từ đầu danh sách.
	key string     // Khoá phân biệt các hàng cùng giờ: item_id, hoặc 32 byte SHA-256.
}

// cursorHeader là độ dài phần đầu cố định của cursor: loại danh sách, bản cài, giờ tính bằng micro giây. PostgreSQL giữ
// tới micro giây nên giờ không bị làm tròn.
const cursorHeader = 1 + len(uuid.UUID{}) + 8

// encodeQuarantineCursor mã hoá hàng cuối trang thành cursor mờ. Dạng nhị phân, để mã mục dài nhất vẫn dưới trần 512 ký tự.
//
//   - list:    cursorOfItems hoặc cursorOfExceptions.
//   - agentID: bản cài đang xem; trang sau hỏi bản cài khác thì cursor bị từ chối.
func encodeQuarantineCursor(list byte, agentID uuid.UUID, at time.Time, key string) string {
	raw := make([]byte, 0, cursorHeader+len(key))
	raw = append(append(raw, list), agentID[:]...)
	raw = binary.BigEndian.AppendUint64(raw, uint64(at.UnixMicro())) // #nosec G115 -- đọc lại bằng phép đổi ngược.
	return base64.RawURLEncoding.EncodeToString(append(raw, key...))
}

// quarantinePage kiểm limit và cursor của một trong hai danh sách. Trả INVALID_REQUEST khi limit ngoài 1–100, hoặc cursor
// hỏng, của danh sách khác hay của bản cài khác.
func quarantinePage(limit int32, cursor string, list byte, agentID uuid.UUID) (int, quarantineCursor, error) {
	if limit == 0 {
		limit = contract.DefaultAdminLimit
	}
	if limit < 1 || limit > contract.MaxAdminLimit || len(cursor) > 512 {
		return 0, quarantineCursor{}, adminInvalid()
	}
	if cursor == "" {
		return int(limit), quarantineCursor{}, nil
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil || len(raw) <= cursorHeader || raw[0] != list || uuid.UUID(raw[1:1+len(agentID)]) != agentID {
		return 0, quarantineCursor{}, adminInvalid()
	}
	at := time.UnixMicro(int64(binary.BigEndian.Uint64(raw[1+len(agentID) : cursorHeader]))).UTC() // #nosec G115 -- ngược của encodeQuarantineCursor.
	key := string(raw[cursorHeader:])
	validKey := printableID(key, contract.MaxQuarantineItemID)
	if list == cursorOfExceptions {
		validKey = len(key) == sha256.Size
	}
	// Giờ ngoài khoảng của PostgreSQL làm câu đọc hỏng, và bên gọi nhận UNAVAILABLE cho một yêu cầu không bao giờ đúng.
	if !validKey || at.Year() < 1970 || at.Year() > 9999 {
		return 0, quarantineCursor{}, adminInvalid()
	}
	return int(limit), quarantineCursor{at: &at, key: key}, nil
}
