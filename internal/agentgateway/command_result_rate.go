package agentgateway

import (
	"sync"
	"time"
)

const (
	// commandResultWindow là cửa sổ trượt của trần kết quả lệnh.
	commandResultWindow = time.Minute
	// commandResultLimit là số bản ghi COMMAND_RESULT tối đa Gateway nhận từ một
	// Agent trong một cửa sổ (LLD 9.3 mục 6.4). Đủ cho 100 ảnh chụp lúc Agent
	// tạo hàng đợi mới. Không có trần thì một Agent bị chiếm quyền gửi dồn vài
	// chục giây là kết quả của mọi Máy khác trễ nhiều phút, vì consumer đọc chậm
	// hơn Gateway ghi nhiều lần.
	commandResultLimit = 600
)

// acceptedResults là một lô kết quả đã nhận: lúc nhận và số bản ghi.
type acceptedResults struct {
	at      time.Time
	records int
}

// commandResultLimiter giữ trần kết quả lệnh của từng Agent trên bản Gateway
// này. Đếm theo agent_id chứ không theo phiên, để nối lại không xoá trần.
type commandResultLimiter struct {
	// now là đồng hồ; Run truyền time.Now, test truyền đồng hồ giả.
	now func() time.Time

	mu sync.Mutex
	// agents: các lô đã nhận trong cửa sổ, theo thứ tự thời gian. Mục nào cũng
	// có ít nhất một lô, vì lô bị từ chối không được ghi.
	agents    map[string][]acceptedResults
	lastSweep time.Time // Lần dọn agents gần nhất.
}

// newCommandResultLimiter tạo bộ đếm rỗng chạy theo đồng hồ now.
func newCommandResultLimiter(now func() time.Time) *commandResultLimiter {
	return &commandResultLimiter{now: now, agents: make(map[string][]acceptedResults)}
}

// take xin nhận một lô kết quả lệnh. Lô được tính ngay khi xin, kể cả khi sau
// đó bus lỗi và Agent gửi lại: mỗi lần thử đều tốn giữ chỗ và một lần ghi bus.
//
// Tham số:
//   - agentID: agent_id từ chứng chỉ, không từ nội dung lô.
//   - records: số bản ghi của lô, không quá uplinkcontract.MaxBatchRecords.
//
// Trả 0 khi được nhận. Vượt trần thì trả thời gian chờ tới khi đủ chỗ cho cả
// lô, tối đa một cửa sổ, và không tính lô đó.
func (l *commandResultLimiter) take(agentID string, records int) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	taken := l.agents[agentID]
	for len(taken) > 0 && expiredResults(taken[0], now) {
		taken = taken[1:]
	}
	free := commandResultLimit
	for _, batch := range taken {
		free -= batch.records
	}
	if records <= free {
		l.agents[agentID] = append(taken, acceptedResults{at: now, records: records})
		return 0
	}
	// Tìm lô mà khi nó ra khỏi cửa sổ thì vừa đủ chỗ.
	for _, batch := range taken {
		free += batch.records
		if records <= free {
			return batch.at.Add(commandResultWindow).Sub(now)
		}
	}
	// Lô lớn hơn cả trần thì không bao giờ vừa. Không xảy ra: checkBatch giữ
	// mỗi lô trong 256 bản ghi.
	return commandResultWindow
}

// sweep xoá mục của Agent mà lô mới nhất đã ra khỏi cửa sổ, mỗi cửa sổ một lần,
// để bản đồ không giữ mọi Agent từng kết nối. Phía gọi giữ mu.
func (l *commandResultLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < commandResultWindow {
		return
	}
	for agentID, taken := range l.agents {
		if expiredResults(taken[len(taken)-1], now) {
			delete(l.agents, agentID)
		}
	}
	l.lastSweep = now
}

// expiredResults cho biết lô batch đã ra khỏi cửa sổ tính tới now chưa. Lô nhận
// đúng một cửa sổ trước là đã ra.
func expiredResults(batch acceptedResults, now time.Time) bool {
	return now.Sub(batch.at) >= commandResultWindow
}

// commandResultRetryAfterMs đổi thời gian chờ của take thành retry_after_ms.
// Làm tròn lên để Agent không quay lại sớm hơn một mili giây rồi bị từ chối lần
// nữa, và không dưới mức tối thiểu 1 giây của RETRY_LATER (06.1).
func commandResultRetryAfterMs(wait time.Duration) uint32 {
	ms := (wait + time.Millisecond - 1) / time.Millisecond
	return max(uint32(ms), overloadRetryAfterMs) // #nosec G115 -- take trả từ 0 tới một phút
}
