package agentmanagement

import (
	"context"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// skipLogWindow là khoảng gộp log: mỗi Agent và loại có nhiều nhất một dòng
// trong khoảng này (LLD 9.3 mục 5.2).
const skipLogWindow = time.Minute

// skipLog gộp log của các bản ghi bị bỏ vì nội dung Agent gửi: kết quả lệnh, tệp cách
// ly và bản kê. Không gộp thì một Agent bị chiếm quyền làm đầy log bằng bản ghi hỏng.
//
// Chỉ vòng đọc của một consumer gọi nên không có khoá.
type skipLog struct {
	log    *slog.Logger
	now    func() time.Time // Đồng hồ tiêm vào, để test đi hết một phút không phải chờ.
	groups map[skipKey]*skipGroup
}

// skipKey phân nhóm log. agentID lấy từ chứng chỉ, nên số nhóm không vượt số
// Agent nhân số loại.
type skipKey struct {
	agentID string
	reason  string // Một trong các hằng skip* hoặc quarantineSkip*.
}

// skipGroup là phần chưa ghi log của một nhóm.
type skipGroup struct {
	loggedAt  time.Time   // Lúc ghi dòng gần nhất; hết skipLogWindow mới được ghi dòng sau.
	records   int         // Số bản ghi bị bỏ từ dòng đó.
	commandID string      // Mã lệnh của bản ghi mới nhất, rỗng khi không phải UUID hoặc không phải kết quả lệnh.
	last      *kgo.Record // Bản ghi mới nhất, chỉ để lấy toạ độ.
}

// newSkipLog dựng bộ gộp ghi vào log, đo giờ bằng now.
func newSkipLog(log *slog.Logger, now func() time.Time) *skipLog {
	return &skipLog{log: log, now: now, groups: map[skipKey]*skipGroup{}}
}

// add ghi nhận một bản ghi bị bỏ. Bản ghi đầu của nhóm ra log ngay.
//
// Tham số:
//   - agentID:   bản cài đã gửi, từ chứng chỉ của phiên.
//   - reason:    loại, một trong các hằng skip* hoặc quarantineSkip*.
//   - commandID: mã lệnh đã xác nhận là UUID; rỗng khi không phải, để chuỗi tuỳ
//     ý của Agent không vào log.
//   - record:    bản ghi Kafka, lấy toạ độ.
func (l *skipLog) add(ctx context.Context, agentID, reason, commandID string, record *kgo.Record) {
	key := skipKey{agentID: agentID, reason: reason}
	group := l.groups[key]
	if group == nil {
		group = &skipGroup{}
		l.groups[key] = group
	}
	group.records++
	group.commandID = commandID
	group.last = &kgo.Record{Topic: record.Topic, Partition: record.Partition, Offset: record.Offset} // Không giữ value của bản ghi lớn trong bộ nhớ.
	if l.now().Sub(group.loggedAt) >= skipLogWindow {
		l.write(ctx, key, group)
	}
}

// flush ghi các nhóm đã hết khoảng gộp mà còn số chưa ghi, và quên nhóm đã yên.
// Vòng đọc gọi đều, kể cả khi topic không có gì mới.
//
//   - all: ghi cả nhóm chưa hết khoảng gộp, dùng lúc service dừng.
func (l *skipLog) flush(ctx context.Context, all bool) {
	for key, group := range l.groups {
		switch {
		case !all && l.now().Sub(group.loggedAt) < skipLogWindow:
		case group.records > 0:
			l.write(ctx, key, group)
		default:
			delete(l.groups, key)
		}
	}
}

// write ghi một dòng cho nhóm rồi mở khoảng gộp mới.
func (l *skipLog) write(ctx context.Context, key skipKey, group *skipGroup) {
	level := slog.LevelWarn
	if key.reason == skipWrongAgent {
		level = slog.LevelError // Một Agent báo kết quả thay Agent khác: người vận hành phải xem.
	}
	attrs := []any{"agent_id", key.agentID, "reason", key.reason, "records", group.records,
		"topic", group.last.Topic, "partition", group.last.Partition, "offset", group.last.Offset}
	if group.commandID != "" {
		attrs = append(attrs, "command_id", group.commandID)
	}
	l.log.Log(ctx, level, "bỏ bản ghi hỏng của Agent", attrs...) // Trường topic nói đó là kết quả lệnh hay lô quét.
	group.loggedAt, group.records = l.now(), 0
}
