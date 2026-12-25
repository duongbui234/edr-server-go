package agentmanagement

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"time"

	"github.com/google/uuid"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Tệp này giữ phần không đụng database của danh sách tệp cách ly (LLD 9.4 mục 5.3): đọc sự kiện và bản kê Agent gửi,
// bỏ phần sai, và nói vì sao bỏ. Agent có thể lỗi hoặc đã bị chiếm quyền, nên một giá trị lạ không được làm hỏng cả lô
// và kéo theo lần quét gần nhất.

// Độ dài giữ lại của các trường chữ, tính bằng ký tự; khớp CHECK của migration 00026.
const (
	maxQuarantineName      = 255
	maxQuarantinePath      = 2048
	maxQuarantineDetection = 128
)

// Vì sao một mục hoặc một phần bản kê bị bỏ. Cũng là nhãn reason của edr_agent_quarantine_skipped_total.
const (
	quarantineSkipItemID    = "item_id"   // Mã mục rỗng, quá dài hoặc có ký tự ngoài ASCII in được.
	quarantineSkipFileName  = "file_name" // Tên tệp không còn ký tự nào sau khi làm sạch.
	quarantineSkipInventory = "inventory" // Cả phần bản kê sai khuôn, hoặc lô có quá maxInventoryParts phần.
	quarantineSkipLimit     = "limit"     // Bản cài đã chạm một trong hai trần của Đ9.
	quarantineSkipRejected  = "rejected"  // PostgreSQL từ chối cả lô vì lỗi vĩnh viễn.
)

// quarantineItem là một tệp cách ly đã làm sạch, ghi thẳng được vào agent_quarantine_item. Trường NULL nghĩa là Agent
// không gửi hoặc gửi sai dạng.
type quarantineItem struct {
	id            string         // Mã do Agent cấp, giữ nguyên từng byte.
	fileName      string         // Tên tệp, không rỗng.
	path          sql.NullString // Chỗ cũ của tệp.
	sha256        []byte         // 32 byte; nil thì không khôi phục được (Q20).
	detection     sql.NullString // Vì sao bị cách ly.
	size          sql.NullInt64  // Cỡ tệp, từ 0.
	quarantinedAt time.Time      // Giờ cách ly theo Máy, đã kẹp không vượt lúc nhận.
}

// inventoryPart là một phần bản kê đúng khuôn. Phần này nói đủ về mọi mục có mã trong khoảng (after, through].
type inventoryPart struct {
	id      uuid.UUID        // Bản kê chứa phần này.
	number  int32            // Số phần, từ 1.
	count   int32            // Tổng số phần.
	after   string           // Đầu khoảng, không gồm chính nó; rỗng là từ đầu.
	through string           // Cuối khoảng, gồm chính nó; rỗng là tới hết.
	items   []quarantineItem // Các mục ghi được.
	// listed là mã của mọi mục phần này có kể, gồm cả mục bị bỏ vì tên tệp. Thiếu mã ấy thì dòng đang có của mục bị
	// ghi nhầm là đã rời khu cách ly.
	listed  []string
	skipped []string // Lý do của từng mục bị bỏ, một phần tử mỗi mục.
}

// readQuarantineEvent đọc một sự kiện cách ly.
//
// Tham số:
//   - event:       nội dung Agent gửi.
//   - eventTimeMs: giờ xảy ra theo Máy, mili giây Unix.
//   - receivedAt:  giờ server giữ chỗ lô.
//   - now:         giờ Agent Management, cận trên thứ hai của giờ Máy.
//
// Trả mục và present = true khi tệp vào khu cách ly, false khi tệp rời khỏi đó. Trả nil khi không có gì để áp: skipped
// rỗng với thao tác thất bại hay thao tác server không biết, vì khu cách ly không đổi; có lý do khi thao tác đã thành
// mà dữ liệu sai, vì khi đó danh sách đang thiếu.
func readQuarantineEvent(event *scanv1.QuarantineEvent, eventTimeMs int64, receivedAt, now time.Time) (item *quarantineItem, present bool, skipped string) {
	if event.GetOutcome() != scanv1.QuarantineEvent_OUTCOME_SUCCESS {
		return nil, false, ""
	}
	switch event.GetAction() {
	case scanv1.QuarantineEvent_ACTION_ISOLATE:
		present = true
	case scanv1.QuarantineEvent_ACTION_RESTORE, scanv1.QuarantineEvent_ACTION_DELETE:
	default:
		return nil, false, ""
	}
	cleaned, skipped := cleanQuarantineItem(&scanv1.QuarantineItemV1{
		ItemId: event.GetItemId(), FileName: event.GetFileName(), Path: event.GetPath(), Sha256: event.GetSha256(),
		DetectionType: event.GetDetectionType(), Size: event.Size, QuarantinedAtUnixMs: eventTimeMs,
	}, receivedAt, now)
	if skipped != "" {
		return nil, false, skipped
	}
	return &cleaned, present, ""
}

// readInventoryPart đọc một phần bản kê. receivedAt và now như readQuarantineEvent.
//
// Trả false khi phần sai khuôn: mã bản kê không phải UUID, số phần ngoài 1–count, khoảng ngược hay không đúng chỗ của
// phần, mã mục ngoài khoảng hoặc không tăng dần. Khi đó không mục nào dùng được, vì không biết khoảng nào đã được kể
// đủ. Mục có mã hay tên sai trong một phần đúng khuôn thì chỉ bỏ riêng mục đó.
func readInventoryPart(inventory *scanv1.QuarantineInventoryV1, receivedAt, now time.Time) (inventoryPart, bool) {
	id, ok := parseCommandID(inventory.GetInventoryId()) // Cùng dạng UUID 36 ký tự với mã lệnh.
	number, count := inventory.GetPart(), inventory.GetPartCount()
	if !ok || number < 1 || number > count || count > contract.MaxInventoryParts {
		return inventoryPart{}, false
	}
	after, through := inventory.GetAfterItemId(), inventory.GetThroughItemId()
	// Đầu khoảng chỉ rỗng ở phần đầu, cuối khoảng chỉ rỗng ở phần cuối. Phần giữa mà để trống thì khoảng của nó trùm lên
	// các phần khác, và các mục của những phần đó bị ghi là đã rời khu cách ly.
	if (after == "") != (number == 1) || (through == "") != (number == count) {
		return inventoryPart{}, false
	}
	if after != "" && !printableID(after, contract.MaxQuarantineItemID) || through != "" && !printableID(through, contract.MaxQuarantineItemID) {
		return inventoryPart{}, false
	}
	if through != "" && through <= after { // So theo byte, như collation "C" của cột item_id.
		return inventoryPart{}, false
	}
	part := inventoryPart{
		id: id, number: int32(number), count: int32(count), after: after, through: through, // #nosec G115 -- đã kiểm không quá MaxInventoryParts
		items: make([]quarantineItem, 0, len(inventory.GetItems())), listed: make([]string, 0, len(inventory.GetItems())),
	}
	last := after // Mã hợp lệ gần nhất; mã sau phải lớn hơn hẳn.
	for _, raw := range inventory.GetItems() {
		item, skipped := cleanQuarantineItem(raw, receivedAt, now)
		if skipped == quarantineSkipItemID {
			// Mã sai không thể trùng dòng nào trong database, nên không cần nằm trong listed.
			part.skipped = append(part.skipped, skipped)
			continue
		}
		if raw.GetItemId() <= last || through != "" && raw.GetItemId() > through {
			return inventoryPart{}, false
		}
		last = raw.GetItemId()
		part.listed = append(part.listed, last)
		if skipped != "" {
			part.skipped = append(part.skipped, skipped)
			continue
		}
		part.items = append(part.items, item)
	}
	return part, true
}

// cleanQuarantineItem làm sạch một mục theo bảng ở LLD 9.4 mục 5.3.
//
// Trả lý do bỏ khi mã sai dạng hoặc tên không còn gì; trường khác sai thì chỉ để trống trường đó. Mã được giữ nguyên
// hoặc bỏ cả mục, không bao giờ sửa hay cắt.
func cleanQuarantineItem(raw *scanv1.QuarantineItemV1, receivedAt, now time.Time) (item quarantineItem, skipped string) {
	if !printableID(raw.GetItemId(), contract.MaxQuarantineItemID) {
		return quarantineItem{}, quarantineSkipItemID
	}
	name := cleanText(raw.GetFileName(), maxQuarantineName)
	if !name.Valid {
		return quarantineItem{}, quarantineSkipFileName
	}
	item = quarantineItem{
		id: raw.GetItemId(), fileName: name.String,
		path:          cleanText(raw.GetPath(), maxQuarantinePath),
		detection:     cleanText(raw.GetDetectionType(), maxQuarantineDetection),
		quarantinedAt: scanFinishedAt(raw.GetQuarantinedAtUnixMs(), receivedAt, now), // Cùng cách kẹp với giờ quét.
	}
	if sum, err := hex.DecodeString(raw.GetSha256()); err == nil && len(sum) == sha256.Size {
		item.sha256 = sum
	}
	if raw.Size != nil && raw.GetSize() >= 0 {
		item.size = sql.NullInt64{Int64: raw.GetSize(), Valid: true}
	}
	return item, ""
}
