package eventread

import (
	"bytes"
	"cmp"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	agents "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// MaxHoldsAge là tuổi lớn nhất của phạm vi bị chặn khi mở lượt đọc (LLD 06.16
// mục 9). Phạm vi mới có thể xuất hiện sau một lần khôi phục, nên bên gọi phải
// lấy lại cho mỗi lượt thay vì giữ bản cũ.
const MaxHoldsAge = 30 * time.Second

// Holds là phạm vi đang bị chặn sau khôi phục: các khoảng số thứ tự mà kho có
// thể chứa hai phiên bản, nên không được cho ai đọc tới khi vận hành gỡ (06.1
// Q50). Chỉ NewHolds tạo được giá trị dùng được; giá trị rỗng của Go bị Open từ
// chối, để quên lấy phạm vi không thành "không chặn gì".
//
// Detection engine còn lưu phạm vi vào PostgreSQL để biết lúc nào nó đổi (LLD
// 06.16 mục 4.6). Hai giá trị cùng tập khoảng luôn cho cùng JSON, vì danh sách
// đã được sắp và bỏ trùng.
type Holds struct {
	ranges  []holdRange // Các khoảng khác nhau, đã sắp thứ tự. Rỗng là không chặn gì.
	takenAt time.Time   // Giờ gọi GetUplinkHolds, theo đồng hồ của tiến trình đọc. Giờ rỗng: đọc lại từ JSON, chỉ dùng được làm Slice.Only.
}

// holdRange là một khoảng số thứ tự đang chặn của một Agent, một luồng.
type holdRange struct {
	Agent  uuid.UUID `json:"agent_id"`    // Bản cài có dữ liệu bị chặn.
	Stream uint8     `json:"stream"`      // Luồng 1–5 của 06.1.
	Epoch  string    `json:"queue_epoch"` // Epoch dạng hex. Rỗng: chặn mọi epoch của Agent và luồng đó.
	First  int64     `json:"first_seq"`   // Số đầu, từ 1.
	Last   int64     `json:"last_seq"`    // Số cuối, tính cả nó.
}

// compare sắp hai khoảng theo mọi trường, để danh sách chỉ có một thứ tự.
func (r holdRange) compare(o holdRange) int {
	return cmp.Or(bytes.Compare(r.Agent[:], o.Agent[:]), cmp.Compare(r.Stream, o.Stream),
		cmp.Compare(r.Epoch, o.Epoch), cmp.Compare(r.First, o.First), cmp.Compare(r.Last, o.Last))
}

// NewHolds kiểm phản hồi GetUplinkHolds của Agent Management và đổi thành tham
// số truy vấn.
//
//   - resp: phản hồi nguyên vẹn, kể cả khi không có khoảng nào.
//   - takenAt: giờ của tiến trình này lúc gọi RPC, để Open biết phạm vi cũ hay mới.
//
// Trả lỗi khi phản hồi thiếu dấu hoàn tất, quá MaxUplinkHolds khoảng, hoặc có
// khoảng sai khuôn. Đọc kho với phạm vi thiếu sẽ lộ dữ liệu lẽ ra phải ẩn, nên
// một khoảng hỏng làm hỏng cả lượt.
func NewHolds(resp *am.GetUplinkHoldsResponse, takenAt time.Time) (Holds, error) {
	if !resp.GetComplete() {
		return Holds{}, errors.New("ảnh chụp phạm vi chặn chưa hoàn tất")
	}
	if len(resp.GetHolds()) > agents.MaxUplinkHolds {
		return Holds{}, fmt.Errorf("ảnh chụp phạm vi chặn quá %d khoảng", agents.MaxUplinkHolds)
	}
	ranges := make([]holdRange, 0, len(resp.GetHolds()))
	for i, h := range resp.GetHolds() {
		agent, err := uuid.Parse(h.GetAgentId())
		stream, epoch := h.GetStream(), h.GetQueueEpoch()
		_, knownStream := uplinkv1.Stream_name[int32(stream)] // Luồng 1–5 của 06.1; 0 là UNSPECIFIED.
		if err != nil || agent == uuid.Nil || stream == uplinkv1.Stream_STREAM_UNSPECIFIED || !knownStream ||
			(len(epoch) != 0 && len(epoch) != 16) || h.GetFirstSeq() < 1 || h.GetLastSeq() < h.GetFirstSeq() {
			return Holds{}, fmt.Errorf("khoảng chặn thứ %d sai khuôn", i+1)
		}
		ranges = append(ranges, holdRange{
			Agent: agent, Stream: uint8(stream), // #nosec G115 -- stream đã kiểm là một giá trị của enum, nhỏ hơn 256.
			Epoch: hex.EncodeToString(epoch), First: h.GetFirstSeq(), Last: h.GetLastSeq(),
		})
	}
	return Holds{ranges: sortRanges(ranges), takenAt: takenAt}, nil
}

// sortRanges sắp danh sách và bỏ khoảng trùng, để hai ảnh chụp cùng nội dung
// bằng nhau dù Agent Management trả theo thứ tự nào.
func sortRanges(ranges []holdRange) []holdRange {
	slices.SortFunc(ranges, holdRange.compare)
	return slices.Compact(ranges)
}

// param trả danh sách khoảng ở dạng mảng tuple mà ClickHouse đọc được. Chuỗi chỉ
// gồm UUID và hex đã chuẩn hoá cùng ba số đã kiểm, nên không chen được SQL.
func (h Holds) param() string {
	var out strings.Builder
	out.WriteByte('[')
	for i, r := range h.ranges {
		if i > 0 {
			out.WriteByte(',')
		}
		fmt.Fprintf(&out, "('%s',%d,'%s',%d,%d)", r.Agent, r.Stream, r.Epoch, r.First, r.Last)
	}
	out.WriteByte(']')
	return out.String()
}

// Empty cho biết không có khoảng nào.
func (h Holds) Empty() bool { return len(h.ranges) == 0 }

// Equal cho biết hai ảnh chụp có cùng tập khoảng, không xét giờ lấy.
func (h Holds) Equal(o Holds) bool { return slices.Equal(h.ranges, o.ranges) }

// Covers cho biết mọi khoảng của o đã nằm trọn trong một khoảng của h, tức o không chặn
// thêm gì so với h. Xuất tệp dùng nó lúc tải: tệp dựng khi phạm vi chặn là h vẫn đưa ra
// được nếu phạm vi hiện tại chỉ giữ nguyên, thu hẹp hay gỡ bớt.
//
// Khoảng mới ghép từ hai khoảng cũ liền nhau bị coi là chặn thêm: sai về phía từ chối.
func (h Holds) Covers(o Holds) bool {
	for _, r := range o.ranges {
		if !slices.ContainsFunc(h.ranges, func(old holdRange) bool {
			return old.Agent == r.Agent && old.Stream == r.Stream && (old.Epoch == "" || old.Epoch == r.Epoch) &&
				old.First <= r.First && old.Last >= r.Last
		}) {
			return false
		}
	}
	return true
}

// Without trả các khoảng của h không còn trong now, tức phần vừa được gỡ chặn
// khi h là ảnh chụp cũ. So nguyên khoảng: một khoảng bị thu hẹp được coi là gỡ
// cả khoảng cũ, còn phần vẫn chặn đã nằm trong now nên lượt quét bù không đọc nó.
//
// Kết quả không có giờ lấy, nên chỉ dùng được làm Slice.Only; đưa nó vào Open là
// đọc kho với phạm vi chặn thiếu, và Open sẽ từ chối.
func (h Holds) Without(now Holds) Holds {
	var gone []holdRange
	for _, r := range h.ranges {
		if _, still := slices.BinarySearchFunc(now.ranges, r, holdRange.compare); !still {
			gone = append(gone, r)
		}
	}
	return Holds{ranges: gone}
}

// MarshalJSON trả danh sách khoảng để lưu vào PostgreSQL, "[]" khi rỗng. Giờ lấy
// không được lưu: phạm vi đọc lại từ kho luôn là phạm vi cũ.
func (h Holds) MarshalJSON() ([]byte, error) {
	if h.ranges == nil {
		return []byte("[]"), nil
	}
	return json.Marshal(h.ranges)
}

// UnmarshalJSON đọc danh sách do MarshalJSON ghi. Trả lỗi khi JSON hỏng hoặc một
// khoảng sai khuôn: param ghép thẳng Epoch vào tham số, nên không tin cột đã lưu.
func (h *Holds) UnmarshalJSON(data []byte) error {
	var ranges []holdRange
	if err := json.Unmarshal(data, &ranges); err != nil {
		return fmt.Errorf("đọc phạm vi chặn đã lưu: %w", err)
	}
	for i, r := range ranges {
		epoch, err := hex.DecodeString(r.Epoch)
		if err != nil || (len(epoch) != 0 && len(epoch) != 16) || r.Agent == uuid.Nil || r.Stream == 0 || r.First < 1 || r.Last < r.First {
			return fmt.Errorf("khoảng chặn đã lưu thứ %d sai khuôn", i+1)
		}
	}
	*h = Holds{ranges: sortRanges(ranges)}
	return nil
}

// check báo lỗi khi phạm vi đã quá MaxHoldsAge tính tới now. Phạm vi chưa dựng
// bằng NewHolds có takenAt là năm 1, nên cũng rơi vào đây. takenAt sau now nghĩa
// là đồng hồ máy vừa bị chỉnh lùi, tuổi thật không biết được, nên cũng là lỗi:
// lấy lại phạm vi là đủ.
func (h Holds) check(now time.Time) error {
	if age := now.Sub(h.takenAt); age < 0 || age > MaxHoldsAge {
		return fmt.Errorf("ảnh chụp phạm vi chặn lệch %s so với lượt đọc", age)
	}
	return nil
}
