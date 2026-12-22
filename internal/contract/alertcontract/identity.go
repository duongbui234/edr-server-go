package alertcontract

import (
	"crypto/sha256"
	"strconv"
	"time"

	"github.com/google/uuid"
)

const (
	// DefaultGroupStart là giờ bắt đầu cửa sổ gộp, tính từ 00:00 UTC. 20:00
	// UTC là 03:00 giờ Việt Nam: tấn công kéo dài qua giờ này thành hai cảnh
	// báo, nên chọn giờ ít việc thay vì giờ vào ca (06.16 mục 8.1).
	DefaultGroupStart = 20 * time.Hour
	// DefaultGroupLength là độ dài cửa sổ gộp mặc định.
	DefaultGroupLength = 24 * time.Hour

	// alertIDPrefix tách mã băm này khỏi mọi mã băm khác của hệ thống. Đổi
	// công thức thì đổi số cuối, để ID mới không trùng ID cũ.
	alertIDPrefix = "edr-alert-v1"
)

// WindowStart trả đầu cửa sổ gộp chứa giờ at. Các kết quả khớp của cùng một
// luật và cùng thực thể trong một cửa sổ được gộp vào một cảnh báo.
//
// Tham số:
//   - at: giờ phát sinh của sự kiện. Máy sai đồng hồ có thể cho giờ trước
//     1970, hàm vẫn trả cửa sổ đúng.
//   - start: giờ trong ngày (UTC) mà cửa sổ bắt đầu, thường là
//     DefaultGroupStart. Detection engine lấy từ EDR_DETECTION_ENGINE_GROUP_START.
//   - length: độ dài cửa sổ, từ 1 giờ tới 7 ngày theo cấu hình của luật. Phải
//     dương; bằng 0 thì hàm panic vì chia cho 0.
func WindowStart(at time.Time, start, length time.Duration) time.Time {
	origin, size := start.Milliseconds(), length.Milliseconds()
	elapsed := at.UnixMilli() - origin
	windows := elapsed / size
	// Phép chia số nguyên của Go làm tròn về 0. Với giờ trước gốc phải làm
	// tròn xuống, nếu không hai cửa sổ hai bên gốc nhập làm một.
	if elapsed%size < 0 {
		windows--
	}
	return time.UnixMilli(origin + windows*size).UTC()
}

// NewAlertID tính ID cảnh báo (06.16 mục 8.1). Cùng đầu vào luôn cho cùng ID,
// nên quét lại một đoạn dữ liệu hay khởi động lại dịch vụ không sinh cảnh báo
// thứ hai cho cùng một việc.
//
// Tham số:
//   - rule: luật sinh ra cảnh báo.
//   - windowStart: kết quả của WindowStart.
//   - entity: thực thể ĐẦY ĐỦ. Không đưa giá trị đã cắt vào đây: hai đường
//     dẫn dài chỉ khác nhau ở đuôi sẽ thành một cảnh báo.
func NewAlertID(rule uuid.UUID, windowStart time.Time, entity string) AlertID {
	// Thực thể đứng cuối vì chỉ nó có thể chứa ký tự xuống dòng. Đứng giữa thì
	// hai bộ đầu vào khác nhau có thể ghép ra cùng một chuỗi.
	return sha256.Sum256([]byte(alertIDPrefix + "\n" + rule.String() + "\n" +
		strconv.FormatInt(windowStart.UnixMilli(), 10) + "\n" + entity))
}
