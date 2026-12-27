package siem

// Kho lệch topic thì đặt lại gì (06.22 mục 6.2): topic bị tạo lại, ngắn lại, hay đã xoá
// theo hạn một đoạn mà luồng còn cần. Phần quyết định là hàm thuần; kho chỉ việc ghi.

import (
	"slices"
	"time"
)

// Reset là những việc phải ghi vào kho trong một giao dịch khi kho không còn khớp topic.
type Reset struct {
	TopicID [16]byte // ID topic mà mọi vị trí sau đây thuộc về.
	// Positions là next_offset đặt thẳng, kể cả lùi, của những partition cần đổi.
	Positions map[int32]int64
	Drop      []int32         // Bỏ mọi dòng chờ xác nhận của các partition này.
	TrimBelow map[int32]int64 // Bỏ dòng nằm hẳn trước offset này, kẹp dòng vắt ngang.
	Gap       *Gap            // Khoảng đã mất cần ghi; nil khi không mất gì.
	Alert     bool            // Thêm cảnh báo hệ thống integration.siem_backlog.
	Expired   int64           // Số bản tin chưa hề gửi mà topic đã xoá, cho số đo.
	Reason    string          // Một câu cho log.
}

// Gap là một khoảng không gửi được và cũng không gửi lại được.
type Gap struct {
	TopicID  [16]byte        // Topic của các offset dưới đây.
	From, To map[int32]int64 // partition → [From, To).
	Since    time.Time       // Giờ trên topic của bản đầu còn biết được; chỉ để hiện.
}

// planReset so kho với topic.
//
// Tham số:
//   - state:    vị trí đã lưu, đọc TRƯỚC khi hỏi topic để một lần ghi chen giữa không bị
//     đọc thành "topic ngắn lại".
//   - head:     ID, đầu và cuối topic vừa hỏi.
//   - window:   các dòng đã ghi còn giữ.
//   - reading:  chỗ phiên đang đọc; nil khi chưa mở phiên.
//   - last:     kết quả lần kiểm trước, để biết topic cũ từng dài tới đâu.
//   - at:       giờ hiện tại.
//
// Trả needed=false khi kho còn khớp topic.
func planReset(state State, head Head, window Window, reading map[int32]int64, last Head, at time.Time) (reset Reset, needed bool) {
	reset.TopicID = head.TopicID
	recreated := head.TopicID != state.TopicID
	gap := &Gap{TopicID: state.TopicID, From: map[int32]int64{}, To: map[int32]int64{}}
	// lose thêm [from, to) của một partition vào khoảng mất.
	lose := func(partition int32, from, to int64) {
		gap.From[partition], gap.To[partition] = from, to
		if sent, ok := window.Partitions[partition]; ok && sent.Unconfirmed >= 0 {
			if gap.Since.IsZero() || sent.UnconfirmedAt.Before(gap.Since) {
				gap.Since = sent.UnconfirmedAt
			}
		}
		reset.Alert = true
	}
	setPosition := func(partition int32, next int64) {
		if reset.Positions == nil {
			reset.Positions = map[int32]int64{}
		}
		reset.Positions[partition] = next
	}
	trim := func(partition int32, below int64) {
		if reset.TrimBelow == nil {
			reset.TrimBelow = map[int32]int64{}
		}
		reset.TrimBelow[partition] = below
	}

	for partition, next := range state.Positions {
		// risk: offset nhỏ nhất chưa chắc đã tới SIEM. Dòng chưa xác nhận đứng trước next.
		risk := next
		sent, written := window.Partitions[partition]
		if written && sent.Unconfirmed >= 0 {
			risk = min(risk, sent.Unconfirmed)
		}
		if recreated {
			to := next
			if last.TopicID == state.TopicID {
				to = max(to, last.Ends[partition]) // Bản đã lên topic cũ mà chưa kịp đọc.
			}
			lose(partition, risk, to)
			reset.Drop = append(reset.Drop, partition)
			reset.Reason = "topic cảnh báo đã bị tạo lại"
			continue
		}
		end, known := head.Ends[partition]
		if !known {
			continue
		}
		start := head.Starts[partition]
		if next > end {
			// Mất phần đuôi: bản ghi mới nằm dưới vị trí cũ sẽ không bao giờ được gửi.
			setPosition(partition, start)
			reset.Drop = append(reset.Drop, partition)
			lose(partition, min(risk, end), next)
			reset.Reason = "topic cảnh báo ngắn lại so với vị trí đã lưu"
			continue
		}
		// needed: offset nhỏ nhất còn có thể phải đọc.
		lowest := next
		switch current, open := reading[partition]; {
		case open: // Phiên đang mở: chỗ kế tiếp nó đọc.
			lowest = current
		case written:
			lowest = min(lowest, sent.Oldest)
		}
		if min(lowest, risk) >= start {
			continue
		}
		trim(partition, start)
		if next < start {
			setPosition(partition, start)
			reset.Expired += start - next
		}
		if risk < start {
			lose(partition, risk, start)
			reset.Reason = "topic đã xoá theo hạn bản tin chưa chắc đã tới SIEM"
		}
	}
	if recreated {
		for partition := range head.Ends {
			setPosition(partition, 0) // Mọi bản của topic mới đều chưa gửi.
		}
	} else {
		for partition := range head.Ends {
			if _, known := state.Positions[partition]; !known {
				setPosition(partition, 0) // Partition mới thêm: chưa gửi bản nào của nó.
			}
		}
	}
	slices.Sort(reset.Drop)
	if len(gap.From) > 0 {
		if gap.Since.IsZero() {
			gap.Since = window.LastSentAt
		}
		if gap.Since.IsZero() {
			gap.Since = at
		}
		reset.Gap = gap
	}
	needed = recreated || len(reset.Positions) > 0 || len(reset.Drop) > 0 || len(reset.TrimBelow) > 0
	return reset, needed
}
