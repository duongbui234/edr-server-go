package siem

// Các mốc thời gian của việc nối lại: nhịp đóng sạch (06.22 mục 6.3) và giãn cách giữa
// hai lần nối (mục 6.2). Đều là hàm thuần để soát đúng bảng của LLD.

import "time"

const (
	rhythmBase = 45 * time.Second // Nhịp ban đầu, cũng là trần sau các lần đóng sạch được (Đ2).
	rhythmMin  = 5 * time.Second  // Sàn khi SIEM hay cắt kết nối.
	rhythmStep = 5 * time.Second  // Mỗi lần đóng sạch được thì nhích lại về nhịp ban đầu.
	rhythmMax  = time.Hour        // Trần khi SIEM không chịu đóng theo.
)

// replayWindow là khoảng gửi lại sau khi đứt (Q15): dòng đã xác nhận vẫn được giữ chừng
// này, vì SIEM có thể đọc vào bộ nhớ rồi chết trước khi xử lý.
const replayWindow = 5 * time.Minute

// afterCleanClose trả nhịp kế tiếp sau một lần đóng sạch được. current là nhịp đang dùng:
// đang trên nhịp ban đầu thì về ngay, đang dưới thì cộng dần lên.
func afterCleanClose(current time.Duration) time.Duration {
	if current > rhythmBase {
		return rhythmBase
	}
	return min(current+rhythmStep, rhythmBase)
}

// afterNotClosing trả nhịp kế tiếp khi SIEM không đóng theo: gấp đôi, để bản gửi lại
// thưa dần với một SIEM không bao giờ đóng.
func afterNotClosing(current time.Duration) time.Duration {
	return min(2*current, rhythmMax)
}

// afterBreak trả nhịp kế tiếp khi kết nối đứt vì lý do khác. age là tuổi của kết nối vừa
// đứt: lấy một nửa để lần sau EDR đóng trước khi SIEM hay bộ cân tải cắt.
func afterBreak(age time.Duration) time.Duration {
	return min(max(age/2, rhythmMin), rhythmBase)
}

// backoffDelay là giãn cách trước lần nối kế tiếp, chưa xê dịch: shortest gấp đôi theo số
// lần hỏng trước đó (failures, từ 0), tối đa longest.
func backoffDelay(failures int, shortest, longest time.Duration) time.Duration {
	if failures >= 30 { // Chặn tràn số khi dịch trái.
		return longest
	}
	return min(shortest<<failures, longest)
}
