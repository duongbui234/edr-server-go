package agentgateway

import (
	"slices"
	"sync"
	"time"
)

const (
	// commandResultWindow là cửa sổ trượt của mọi trần theo Agent trong tệp này.
	commandResultWindow = time.Minute
	// commandResultLimit là số bản ghi COMMAND_RESULT tối đa Gateway nhận từ một
	// Agent trong một cửa sổ (LLD 9.3 mục 6.4). Đủ cho 100 ảnh chụp lúc Agent
	// tạo hàng đợi mới. Không có trần thì một Agent bị chiếm quyền gửi dồn vài
	// chục giây là kết quả của mọi Máy khác trễ nhiều phút, vì consumer đọc chậm
	// hơn Gateway ghi nhiều lần.
	commandResultLimit = 600
	// scanRecordLimit là số bản ghi SCAN tối đa từ một Agent trong một cửa sổ (LLD 9.4
	// mục 5.4). Consumer ghi từng sự kiện cách ly vào PostgreSQL, khoảng một mili giây
	// mỗi sự kiện, nên trần này giữ một Agent dưới một giây trong mỗi phút của
	// partition. Agent cách ly 10.000 tệp trong một lần quét thì gửi hết trong 17 phút.
	scanRecordLimit = 600
	// policyReportLimit là số PolicyReport tối đa Gateway chuyển từ một Agent trong
	// một cửa sổ (LLD 9.3 mục 23.1). Mỗi báo cáo là một giao dịch PostgreSQL ở Agent
	// Management; Agent bình thường chỉ báo khi policy đổi, nhiều nhất vài lần một phút.
	policyReportLimit = 60
	// upgradeReportLimit là số UpgradeReport tối đa Gateway chuyển từ một Agent trong một cửa sổ (06.21 mục 12.2). Mỗi báo
	// cáo cũng là một giao dịch PostgreSQL. Agent đúng hợp đồng chỉ gửi vài báo cáo cho cả một lần nâng cấp.
	upgradeReportLimit = 60
	// contentLoadLimit là số ContentLoadRequest tối đa Gateway chuyển từ một Agent trong một cửa sổ (06.20 mục 25.1), tức
	// trung bình mỗi 10 giây một lời gọi. Đếm sáu lời gọi một phút thay vì cấm hai lời gọi cách nhau dưới 10 giây, vì Agent
	// đúng hợp đồng có thể hỏi lại ngay khi nối lại hay khi nhận quyết định mới; ngoài hai lúc đó nó chờ ít nhất một phút.
	// Mỗi lời gọi là một giao dịch PostgreSQL có khoá dòng của tình hình phát hành.
	contentLoadLimit = 6
)

// acceptedResults là một lô, hoặc một báo cáo hay lời xin, đã nhận: lúc nhận và số bản ghi.
type acceptedResults struct {
	at      time.Time
	records int
}

// agentLimiter giữ một trần cho từng Agent trên bản Gateway này: kết quả lệnh, luồng
// SCAN, báo cáo policy, báo cáo nâng cấp hoặc lời xin nạp bộ nhận diện. Đếm theo agent_id chứ không theo phiên, để nối lại không xoá trần.
type agentLimiter struct {
	// limit là số bản ghi mỗi Agent được nhận trong một cửa sổ.
	limit int
	// now là đồng hồ; Run truyền time.Now, test truyền đồng hồ giả.
	now func() time.Time

	mu sync.Mutex
	// agents: các lô đã nhận trong cửa sổ, theo thứ tự thời gian. Mục nào cũng
	// có ít nhất một lô: lô bị từ chối không được ghi, và refund xoá mục đã rỗng.
	// sweep đọc lô cuối của mỗi mục nên mục rỗng sẽ làm nó panic.
	agents    map[string][]acceptedResults
	lastSweep time.Time // Lần dọn agents gần nhất.
}

// newCommandResultLimiter tạo trần kết quả lệnh, rỗng, chạy theo đồng hồ now.
func newCommandResultLimiter(now func() time.Time) *agentLimiter {
	return &agentLimiter{limit: commandResultLimit, now: now, agents: make(map[string][]acceptedResults)}
}

// newScanLimiter tạo trần luồng SCAN.
func newScanLimiter(now func() time.Time) *agentLimiter {
	return &agentLimiter{limit: scanRecordLimit, now: now, agents: make(map[string][]acceptedResults)}
}

// newPolicyReportLimiter tạo trần báo cáo policy, mỗi báo cáo tính là một bản ghi.
func newPolicyReportLimiter(now func() time.Time) *agentLimiter {
	return &agentLimiter{limit: policyReportLimit, now: now, agents: make(map[string][]acceptedResults)}
}

// newUpgradeReportLimiter tạo trần báo cáo nâng cấp, mỗi báo cáo tính là một bản ghi. Tách khỏi trần báo cáo policy để
// Agent gửi dồn loại này không làm mất loại kia.
func newUpgradeReportLimiter(now func() time.Time) *agentLimiter {
	return &agentLimiter{limit: upgradeReportLimit, now: now, agents: make(map[string][]acceptedResults)}
}

// newContentLoadLimiter tạo trần lời xin nạp bộ nhận diện, mỗi lời xin tính là một bản ghi. Trần riêng vì lý do như trên.
func newContentLoadLimiter(now func() time.Time) *agentLimiter {
	return &agentLimiter{limit: contentLoadLimit, now: now, agents: make(map[string][]acceptedResults)}
}

// take xin nhận một lô. Lô được tính ngay khi xin, để hai phiên của
// cùng Agent không cùng lọt qua chỗ trống cuối. Lô dừng trước bước ghi bus thì
// phía gọi trả lại bằng refund.
//
// Tham số:
//   - agentID: agent_id từ chứng chỉ, không từ nội dung lô.
//   - records: số bản ghi của lô, không quá uplinkcontract.MaxBatchRecords.
//
// Trả 0 khi được nhận. Vượt trần thì trả thời gian chờ tới khi đủ chỗ cho cả
// lô, tối đa một cửa sổ, và không tính lô đó.
func (l *agentLimiter) take(agentID string, records int) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	taken := l.agents[agentID]
	for len(taken) > 0 && expiredResults(taken[0], now) {
		taken = taken[1:]
	}
	free := l.limit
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

// refund trả lại phần take đã trừ cho một lô chưa ghi gì lên bus. Trần bảo vệ
// consumer của topic, nên lô không tới đó thì chưa phải "nhận". Thiếu
// bước này, lúc Agent Management dừng, một Agent bình thường gửi lại cùng một lô
// vài lần là tự làm cạn trần của mình.
//
// Tham số: đúng cặp agentID, records đã đưa cho take. Lô đã ra khỏi cửa sổ thì
// không còn gì để trả, hàm không làm gì.
func (l *agentLimiter) refund(agentID string, records int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	taken := l.agents[agentID]
	// Tìm từ cuối, vì lô vừa xin nằm ở đó. Lô khác cùng số bản ghi do phiên song
	// song của Agent này xin thì xoá nhầm cũng chỉ lệch thời gian giữa hai lần xin.
	for i := len(taken) - 1; i >= 0; i-- {
		if taken[i].records == records {
			taken = slices.Delete(taken, i, i+1)
			break
		}
	}
	if len(taken) == 0 {
		delete(l.agents, agentID)
		return
	}
	l.agents[agentID] = taken
}

// sweep xoá mục của Agent mà lô mới nhất đã ra khỏi cửa sổ, mỗi cửa sổ một lần,
// để bản đồ không giữ mọi Agent từng kết nối. Phía gọi giữ mu.
func (l *agentLimiter) sweep(now time.Time) {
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
