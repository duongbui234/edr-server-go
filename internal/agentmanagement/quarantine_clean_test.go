package agentmanagement

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
)

// Giờ dùng chung của các ca: server nhận lô lúc receivedAt, tệp bị cách ly trước đó một giờ.
var (
	cleanReceived    = time.Date(2026, 12, 29, 12, 31, 0, 0, time.UTC)
	cleanQuarantined = cleanReceived.Add(-time.Hour)
)

// sampleHash là một SHA-256 hợp lệ ở hai dạng: chữ Agent gửi và byte lưu.
var (
	sampleHash      = strings.Repeat("5e", 32)
	sampleHashBytes = bytes.Repeat([]byte{0x5e}, 32)
)

// TestReadQuarantineEvent: chỉ thao tác thành công mới đổi danh sách; dữ liệu sai bị bỏ hay để trống đúng bảng ở
// LLD 9.4 mục 5.1 và 5.3.
func TestReadQuarantineEvent(t *testing.T) {
	size := func(n int64) *int64 { return &n }
	full := func(edit func(*scanv1.QuarantineEvent)) *scanv1.QuarantineEvent {
		event := &scanv1.QuarantineEvent{
			ItemId: "q-1", FileName: "hoadon.dll", OperationId: "op-1",
			Action: scanv1.QuarantineEvent_ACTION_ISOLATE, Outcome: scanv1.QuarantineEvent_OUTCOME_SUCCESS,
			Path: `C:\KeToan\bin\hoadon.dll`, Sha256: sampleHash, DetectionType: "LabTrojan", Size: size(2048),
		}
		edit(event)
		return event
	}
	base := quarantineItem{
		id: "q-1", fileName: "hoadon.dll", path: text(`C:\KeToan\bin\hoadon.dll`), sha256: sampleHashBytes,
		detection: text("LabTrojan"), size: number(2048), quarantinedAt: cleanQuarantined,
	}
	with := func(edit func(*quarantineItem)) *quarantineItem { out := base; edit(&out); return &out }
	same := func(*quarantineItem) {}
	for _, tc := range []struct {
		name    string
		event   *scanv1.QuarantineEvent
		at      int64           // event_time_unix_ms; 0 lấy cleanQuarantined.
		want    *quarantineItem // nil là không áp gì.
		present bool
		skipped string // Lý do bị đếm; rỗng khi không phải lỗi.
	}{
		{name: "cách ly đủ trường", event: full(func(*scanv1.QuarantineEvent) {}), want: with(same), present: true},
		{name: "khôi phục", event: full(func(e *scanv1.QuarantineEvent) { e.Action = scanv1.QuarantineEvent_ACTION_RESTORE }), want: with(same)},
		{name: "xoá", event: full(func(e *scanv1.QuarantineEvent) { e.Action = scanv1.QuarantineEvent_ACTION_DELETE }), want: with(same)},
		{name: "thao tác thất bại", event: full(func(e *scanv1.QuarantineEvent) { e.Outcome = scanv1.QuarantineEvent_OUTCOME_FAILURE })},
		{name: "thất bại kèm mã sai cũng không đếm", event: full(func(e *scanv1.QuarantineEvent) { e.Outcome, e.ItemId = scanv1.QuarantineEvent_OUTCOME_FAILURE, "" })},
		{name: "thao tác không rõ", event: full(func(e *scanv1.QuarantineEvent) { e.Action = 0 })},
		{name: "Agent bản cũ thiếu bốn trường mới", event: full(func(e *scanv1.QuarantineEvent) { e.Path, e.Sha256, e.DetectionType, e.Size = "", "", "", nil }),
			want: &quarantineItem{id: "q-1", fileName: "hoadon.dll", quarantinedAt: cleanQuarantined}, present: true},
		{name: "mã rỗng", event: full(func(e *scanv1.QuarantineEvent) { e.ItemId = "" }), skipped: "item_id"},
		{name: "mã 128 ký tự còn nhận", event: full(func(e *scanv1.QuarantineEvent) { e.ItemId = strings.Repeat("a", 128) }),
			want: with(func(i *quarantineItem) { i.id = strings.Repeat("a", 128) }), present: true},
		{name: "mã 200 ký tự bị bỏ, không cắt", event: full(func(e *scanv1.QuarantineEvent) { e.ItemId = strings.Repeat("a", 200) }), skipped: "item_id"},
		{name: "mã có ký tự điều khiển bị bỏ, không sửa", event: full(func(e *scanv1.QuarantineEvent) { e.ItemId = "q-1\x01" }), skipped: "item_id"},
		{name: "mã ngoài ASCII", event: full(func(e *scanv1.QuarantineEvent) { e.ItemId = "tệp-1" }), skipped: "item_id"},
		{name: "tên có byte NUL", event: full(func(e *scanv1.QuarantineEvent) { e.FileName = "hoa\x00don\n.dll" }), want: with(same), present: true},
		// Trình duyệt hiện "hoadon<RLO>fdp.exe" thành "hoadonexe.pdf": người trực tưởng là tệp PDF rồi cho phép nó.
		{name: "tên có ký tự đảo chiều chữ", event: full(func(e *scanv1.QuarantineEvent) {
			e.FileName, e.Path = "hoa\u202edon\u2066.dll\u200f", "C:\\KeToan\\bin\\\u202dhoadon.dll\u061c"
		}),
			want: with(same), present: true},
		{name: "tên chỉ có ký tự điều khiển", event: full(func(e *scanv1.QuarantineEvent) { e.FileName = "\x00\x01" }), skipped: "file_name"},
		{name: "tên và đường dẫn dài bị cắt theo ký tự", event: full(func(e *scanv1.QuarantineEvent) {
			e.FileName, e.Path, e.DetectionType = strings.Repeat("ế", 300), strings.Repeat("ế", 3000), strings.Repeat("ế", 200)
		}), want: with(func(i *quarantineItem) {
			i.fileName, i.path, i.detection = strings.Repeat("ế", 255), text(strings.Repeat("ế", 2048)), text(strings.Repeat("ế", 128))
		}), present: true},
		{name: "mã băm thiếu ký tự", event: full(func(e *scanv1.QuarantineEvent) { e.Sha256 = sampleHash[1:] }), want: with(func(i *quarantineItem) { i.sha256 = nil }), present: true},
		{name: "mã băm không phải hex", event: full(func(e *scanv1.QuarantineEvent) { e.Sha256 = strings.Repeat("zz", 32) }), want: with(func(i *quarantineItem) { i.sha256 = nil }), present: true},
		{name: "mã băm viết hoa", event: full(func(e *scanv1.QuarantineEvent) { e.Sha256 = strings.ToUpper(sampleHash) }), want: with(same), present: true},
		{name: "cỡ âm", event: full(func(e *scanv1.QuarantineEvent) { e.Size = size(-1) }), want: with(func(i *quarantineItem) { i.size = number(0); i.size.Valid = false }), present: true},
		{name: "cỡ 0 khác với không biết", event: full(func(e *scanv1.QuarantineEvent) { e.Size = size(0) }), want: with(func(i *quarantineItem) { i.size = number(0) }), present: true},
		{name: "giờ năm 2099 kẹp về lúc nhận", event: full(func(*scanv1.QuarantineEvent) {}), at: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli(),
			want: with(func(i *quarantineItem) { i.quarantinedAt = cleanReceived }), present: true},
		{name: "giờ quá lớn", event: full(func(*scanv1.QuarantineEvent) {}), at: math.MaxInt64, want: with(func(i *quarantineItem) { i.quarantinedAt = cleanReceived }), present: true},
		{name: "giờ âm coi như thiếu", event: full(func(*scanv1.QuarantineEvent) {}), at: -5, want: with(func(i *quarantineItem) { i.quarantinedAt = cleanReceived }), present: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			at := tc.at
			if at == 0 {
				at = cleanQuarantined.UnixMilli()
			}
			got, present, skipped := readQuarantineEvent(tc.event, at, cleanReceived, cleanReceived.Add(time.Second))
			require.Equal(t, tc.want, got)
			require.Equal(t, tc.present, present)
			require.Equal(t, tc.skipped, skipped)
		})
	}
}

// TestReadInventoryPart: phần bản kê sai khuôn bị bỏ cả phần, còn mục sai trong một phần đúng khuôn thì chỉ bỏ mục đó
// (LLD 9.4 mục 5.3).
func TestReadInventoryPart(t *testing.T) {
	const id = "0f5c1f0e-6a0d-4b52-9d1f-3f0a7a1f7d11"
	item := func(itemID string) *scanv1.QuarantineItemV1 {
		return &scanv1.QuarantineItemV1{ItemId: itemID, FileName: itemID + ".dll", QuarantinedAtUnixMs: cleanQuarantined.UnixMilli()}
	}
	clean := func(itemID string) quarantineItem {
		return quarantineItem{id: itemID, fileName: itemID + ".dll", quarantinedAt: cleanQuarantined}
	}
	// part là phần giữa hợp lệ, khoảng (b, m].
	part := func(edit func(*scanv1.QuarantineInventoryV1)) *scanv1.QuarantineInventoryV1 {
		p := &scanv1.QuarantineInventoryV1{InventoryId: id, Part: 2, PartCount: 3, AfterItemId: "b", ThroughItemId: "m",
			Items: []*scanv1.QuarantineItemV1{item("c"), item("m")}}
		edit(p)
		return p
	}
	want := inventoryPart{id: uuid.MustParse(id), number: 2, count: 3, after: "b", through: "m",
		items: []quarantineItem{clean("c"), clean("m")}, listed: []string{"c", "m"}}
	with := func(edit func(*inventoryPart)) *inventoryPart { out := want; edit(&out); return &out }
	for _, tc := range []struct {
		name string
		part *scanv1.QuarantineInventoryV1
		want *inventoryPart // nil là bỏ cả phần.
	}{
		{"phần giữa", part(func(*scanv1.QuarantineInventoryV1) {}), with(func(*inventoryPart) {})},
		{"khu cách ly trống", &scanv1.QuarantineInventoryV1{InventoryId: id, Part: 1, PartCount: 1},
			&inventoryPart{id: uuid.MustParse(id), number: 1, count: 1, items: []quarantineItem{}, listed: []string{}}},
		{"phần giữa không có mục nào", part(func(p *scanv1.QuarantineInventoryV1) { p.Items = nil }),
			with(func(p *inventoryPart) { p.items, p.listed = []quarantineItem{}, []string{} })},
		{"mục thiếu tên vẫn được kể trong khoảng", part(func(p *scanv1.QuarantineInventoryV1) { p.Items[0].FileName = "\x00" }),
			with(func(p *inventoryPart) { p.items, p.skipped = []quarantineItem{clean("m")}, []string{"file_name"} })},
		{"hai mã chỉ khác nhau ở ký tự điều khiển", part(func(p *scanv1.QuarantineInventoryV1) {
			p.Items = []*scanv1.QuarantineItemV1{item("c\x01"), item("c\x02"), item("m")}
		}), with(func(p *inventoryPart) {
			p.items, p.listed, p.skipped = []quarantineItem{clean("m")}, []string{"m"}, []string{"item_id", "item_id"}
		})},
		{"mã 200 ký tự", part(func(p *scanv1.QuarantineInventoryV1) { p.Items[0] = item(strings.Repeat("c", 200)) }),
			with(func(p *inventoryPart) {
				p.items, p.listed, p.skipped = []quarantineItem{clean("m")}, []string{"m"}, []string{"item_id"}
			})},
		{"một mã lặp hai lần", part(func(p *scanv1.QuarantineInventoryV1) { p.Items = append(p.Items, item("m")) }), nil},
		{"mã không tăng dần", part(func(p *scanv1.QuarantineInventoryV1) { p.Items = []*scanv1.QuarantineItemV1{item("m"), item("c")} }), nil},
		{"mã ở ngay đầu khoảng", part(func(p *scanv1.QuarantineInventoryV1) { p.Items[0] = item("b") }), nil},
		{"mã quá cuối khoảng", part(func(p *scanv1.QuarantineInventoryV1) { p.Items[1] = item("n") }), nil},
		{"khoảng ngược", part(func(p *scanv1.QuarantineInventoryV1) { p.AfterItemId, p.ThroughItemId, p.Items = "m", "b", nil }), nil},
		{"mã bản kê không phải UUID", part(func(p *scanv1.QuarantineInventoryV1) { p.InventoryId = "ban-ke-1" }), nil},
		{"số phần bằng 0", part(func(p *scanv1.QuarantineInventoryV1) { p.Part = 0 }), nil},
		{"số phần quá tổng", part(func(p *scanv1.QuarantineInventoryV1) { p.Part = 4 }), nil},
		{"tổng số phần quá 1.000", part(func(p *scanv1.QuarantineInventoryV1) { p.PartCount = 1001 }), nil},
		{"mã đầu khoảng sai dạng", part(func(p *scanv1.QuarantineInventoryV1) { p.AfterItemId = "b\x00" }), nil},
		{"phần giữa thiếu cuối khoảng thì xoá nhầm các phần sau", part(func(p *scanv1.QuarantineInventoryV1) { p.ThroughItemId = "" }), nil},
		{"phần giữa thiếu đầu khoảng thì xoá nhầm các phần trước", part(func(p *scanv1.QuarantineInventoryV1) { p.AfterItemId = "" }), nil},
		{"phần cuối không kể tới hết", part(func(p *scanv1.QuarantineInventoryV1) { p.Part = 3 }), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := readInventoryPart(tc.part, cleanReceived, cleanReceived.Add(time.Second))
			require.Equal(t, tc.want != nil, ok)
			if tc.want != nil {
				require.Equal(t, *tc.want, got)
			}
		})
	}
}
