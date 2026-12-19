package uplinkcontract

import (
	"errors"
	"fmt"
	"slices"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// ReportedAcks đọc Hello.last_seen_ack thành mốc Agent báo cho từng luồng
// có mốc nhận, đầu vào N của bảng "Mở phiên và đối chiếu mốc" (06.1). Agent
// Gateway gọi để đóng phiên PROTOCOL_ERROR khi Hello sai khuôn dạng; Agent
// Management gọi lại trước khi đối chiếu, vì không tin nội dung chỉ qua một
// lớp kiểm.
//
// Tham số:
//   - cursors: last_seen_ack nguyên văn từ Hello (hoặc từ OpenSessionRequest,
//     nơi Gateway chép nguyên văn).
//
// Trả map có đủ mọi luồng của ReceiveStreams; luồng Agent không báo mang mốc
// 0, như Agent chưa nhận Ack nào của luồng đó. Lỗi khi một phần tử nil, luồng
// không thuộc ReceiveStreams, một luồng báo hai lần (không biết tin giá trị
// nào) hoặc mốc âm.
func ReportedAcks(cursors []*uplinkv1.Cursor) (map[uplinkv1.Stream]int64, error) {
	reported := make(map[uplinkv1.Stream]int64, len(ReceiveStreams))
	seen := make(map[uplinkv1.Stream]bool, len(cursors))
	for _, c := range cursors {
		switch {
		case c == nil:
			return nil, errors.New("last_seen_ack có phần tử rỗng")
		case !slices.Contains(ReceiveStreams, c.GetStream()):
			return nil, fmt.Errorf("last_seen_ack có luồng %s không có mốc nhận", c.GetStream())
		case seen[c.GetStream()]:
			return nil, fmt.Errorf("last_seen_ack báo luồng %s hai lần", c.GetStream())
		case c.GetAckedSeq() < 0:
			return nil, fmt.Errorf("last_seen_ack của luồng %s âm", c.GetStream())
		}
		seen[c.GetStream()] = true
		reported[c.GetStream()] = c.GetAckedSeq()
	}
	// Điền 0 cho luồng không báo để phía gọi không phân biệt "không báo" với
	// "báo 0": cả hai nghĩa là Agent chưa xoá bản ghi nào của luồng.
	for _, stream := range ReceiveStreams {
		if !seen[stream] {
			reported[stream] = 0
		}
	}
	return reported, nil
}
