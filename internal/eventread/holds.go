package eventread

import (
	"encoding/hex"
	"errors"
	"fmt"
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
type Holds struct {
	ranges  string    // Danh sách khoảng ở dạng mảng tuple của ClickHouse; "[]" là không chặn gì.
	takenAt time.Time // Giờ gọi GetUplinkHolds, theo đồng hồ của tiến trình đọc.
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
	var ranges strings.Builder
	ranges.WriteByte('[')
	for i, h := range resp.GetHolds() {
		agent, err := uuid.Parse(h.GetAgentId())
		stream, epoch := h.GetStream(), h.GetQueueEpoch()
		_, knownStream := uplinkv1.Stream_name[int32(stream)] // Luồng 1–5 của 06.1; 0 là UNSPECIFIED.
		if err != nil || agent == uuid.Nil || stream == uplinkv1.Stream_STREAM_UNSPECIFIED || !knownStream ||
			(len(epoch) != 0 && len(epoch) != 16) || h.GetFirstSeq() < 1 || h.GetLastSeq() < h.GetFirstSeq() {
			return Holds{}, fmt.Errorf("khoảng chặn thứ %d sai khuôn", i+1)
		}
		if i > 0 {
			ranges.WriteByte(',')
		}
		// Chuỗi tuple chỉ gồm UUID và hex đã chuẩn hoá cùng ba số đã kiểm.
		// epoch rỗng nghĩa là chặn mọi epoch của Agent và luồng đó.
		fmt.Fprintf(&ranges, "('%s',%d,'%s',%d,%d)", agent, stream, hex.EncodeToString(epoch), h.GetFirstSeq(), h.GetLastSeq())
	}
	ranges.WriteByte(']')
	return Holds{ranges: ranges.String(), takenAt: takenAt}, nil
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
