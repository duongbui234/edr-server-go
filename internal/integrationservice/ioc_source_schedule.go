package integrationservice

// Các phép tính giờ và mốc của vòng kéo nguồn IoC (06.22 mục 38.2, 39.2, 39.3). Không chạm kho hay mạng.

import (
	"encoding/binary"
	"time"

	"github.com/google/uuid"
)

const (
	// fullPullHour là giờ kéo toàn bộ theo múi giờ của service (Đ55).
	fullPullHour = 1
	// markSkew là độ lệch đồng hồ nhận được giữa server TAXII và EDR: mốc muộn hơn giờ EDR quá mức này bị bỏ.
	markSkew = 5 * time.Minute
	// markFallback thay cho một mốc ở tương lai: kéo lại một giờ gần nhất.
	markFallback = time.Hour
	// maxMarkBytes bằng CHECK của cột ioc_source_state.added_mark.
	maxMarkBytes = 64
	// firstRetry là thời gian chờ sau lần hỏng đầu; mỗi lần hỏng tiếp theo thì gấp đôi.
	firstRetry = 5 * time.Minute
	// maxRetryAfterWait là mức chờ dài nhất theo header Retry-After của server.
	maxRetryAfterWait = time.Hour
)

// nextFullAt trả giờ kéo toàn bộ kế tiếp, sau now: 01:00 theo zone cộng một đoạn dưới 60 phút cố định của nguồn, để hai
// mươi nguồn không kéo cùng lúc.
//
// Tham số: now là giờ của tiến trình; zone lấy từ EDR_INTEGRATION_SERVICE_TIMEZONE; id là source_id.
func nextFullAt(now time.Time, zone *time.Location, id uuid.UUID) time.Time {
	offset := time.Duration(binary.BigEndian.Uint32(id[:4])%3600) * time.Second
	year, month, day := now.In(zone).Date()
	at := time.Date(year, month, day, fullPullHour, 0, 0, 0, zone).Add(offset)
	if !at.After(now) {
		// time.Date tự đưa ngày 32 sang tháng sau.
		at = time.Date(year, month, day+1, fullPullHour, 0, 0, 0, zone).Add(offset)
	}
	return at
}

// nextMark trả mốc added_mark ghi sau một lượt kéo thành công (06.22 mục 39.2). Mọi mốc là giờ của server TAXII, giữ
// nguyên văn chuỗi server gửi.
//
// Tham số:
//   - previous: mốc đang lưu; rỗng khi chưa có.
//   - seen:     X-TAXII-Date-Added-Last lớn nhất của lượt; rỗng khi server không gửi.
//   - now:      giờ của tiến trình, cho chốt kiểm mốc ở tương lai.
//   - full:     lượt kéo toàn bộ được ghi mốc lùi; lượt kéo phần mới thì không.
func nextMark(previous, seen string, now time.Time, full bool) string {
	at, err := time.Parse(time.RFC3339Nano, seen)
	if err != nil || len(seen) > maxMarkBytes {
		return previous
	}
	// Một header ghi năm 2100 sẽ làm mọi lượt kéo giờ rỗng cho tới lượt đêm.
	if at.After(now.Add(markSkew)) {
		return now.Add(-markFallback).UTC().Format(time.RFC3339Nano)
	}
	if old, err := time.Parse(time.RFC3339Nano, previous); !full && err == nil && old.After(at) {
		return previous
	}
	return seen
}

// iocRetryDelay trả thời gian chờ trước lượt thử lại (06.22 mục 38.2): 5 phút gấp đôi theo số lần hỏng liền, không quá
// chu kỳ kéo; server bảo chờ lâu hơn (429) thì theo nó, tối đa một giờ.
//
// Tham số: failures là số lần hỏng liền trước lần này; interval là chu kỳ của nguồn; retryAfter lấy từ header, 0 khi
// không có.
func iocRetryDelay(failures int, interval, retryAfter time.Duration) time.Duration {
	delay := firstRetry
	for range max(failures, 0) {
		if delay >= interval {
			break // Cũng chặn phép nhân đôi tràn khi số hỏng rất lớn.
		}
		delay *= 2
	}
	return max(min(delay, interval), min(retryAfter, maxRetryAfterWait))
}
