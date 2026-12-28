package iocread

// Đọc đối tượng STIX theo từng id cho bản chép của nguồn TAXII (LLD 06.22 mục 39.4). Read chỉ đưa ra chỉ dấu được
// nhận; bản chép còn cần biết đối tượng nào bị bỏ và vì sao: phiên bản mới đã thu hồi hay đổi sang mẫu không nhận thì
// giá trị cũ mất hiệu lực, còn phiên bản hỏng thì bản tốt đang giữ phải ở lại. Luật đọc là một: cùng readHead và
// readIndicator với Read.

import (
	"bytes"
	"encoding/json"
	"slices"
	"time"
)

// maxObjectValues là số giá trị nhiều nhất của một mục, bằng CHECK của cột ioc_source_object.vals.
const maxObjectValues = 1000

// Object là trạng thái của một chỉ dấu sau khi gom phiên bản.
type Object struct {
	ID       string    // id STIX, ASCII in được, tối đa 100 ký tự.
	Modified time.Time // Phiên bản (UTC); zero khi Bad.
	Revoked  bool      // Nguồn đã thu hồi.
	// Bad: đối tượng hỏng (BAD_OBJECT) nhưng đọc được id. Bên gọi không ghi nó vào bản chép, và cũng không coi là
	// nguồn đã gỡ nó.
	Bad         bool
	ValidUntil  time.Time // Hạn nguồn đặt; zero khi không có.
	Description string    // Như Indicator.Description.
	Values      []Value   // Giá trị được nhận, không trùng; rỗng khi chỉ dấu hay mọi giá trị bị bỏ.
	// Skipped: mã lý do → số chỉ dấu hay giá trị bị bỏ vì lý do đó; nil khi không bỏ gì. Đếm chứ không giữ mỗi lần một
	// phần tử: một mẫu "IN (1,1,1,…)" bỏ hàng chục nghìn giá trị, và nhiều đối tượng như vậy làm hết bộ nhớ của tiến trình.
	Skipped map[string]int
}

// Objects đọc objects và trả mỗi id một mục, modified mới trước; unreadable là số phần tử hỏng không đọc được id.
// Đối tượng loại khác indicator không có mục. Đối tượng hỏng được đánh dấu hay đếm, không thành lỗi.
//
// maxValues là số giá trị nhiều nhất của cả kết quả (cộng theo mục). Không có trần thì một server trả nhiều đối tượng,
// mỗi cái 1.000 giá trị, làm hết bộ nhớ của tiến trình. ok là false, và không trả mục nào, khi vượt trần đó hay khi một
// đối tượng gộp từ nhiều bản quá maxObjectValues giá trị: cắt bớt rồi chạy tiếp sẽ làm giá trị bị cắt trông như nguồn đã
// gỡ, và Detection engine gỡ nó khỏi danh sách (06.22 mục 37.4).
func Objects(objects []json.RawMessage, maxValues int) (out []Object, unreadable int, ok bool) {
	heads := make([]head, len(objects))
	latest := map[string]int{} // id → vị trí của phiên bản được xét, cùng luật với Read.
	for i, data := range objects {
		heads[i] = readHead(data)
		h := &heads[i]
		if h.class != classIndicator {
			continue
		}
		j, seen := latest[h.id]
		if !seen || h.modified.After(heads[j].modified) || (h.modified.Equal(heads[j].modified) && h.revoked && !heads[j].revoked) {
			latest[h.id] = i
		}
	}

	// Kết quả xếp mới trước; sắp ổn định nên các bản cùng modified giữ thứ tự gốc.
	order := make([]int, len(heads))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return heads[b].modified.Compare(heads[a].modified) })

	index := map[string]int{} // id → vị trí trong out.
	total := 0                // Số giá trị các mục đang giữ.
	for _, i := range order {
		h := &heads[i]
		var one Object
		switch h.class {
		case classOther:
			continue
		case classBad:
			id := readableID(objects[i])
			if id == "" {
				unreadable++
				continue
			}
			if _, good := latest[id]; good {
				continue // Cùng lượt có bản đọc được: nó quyết.
			}
			one = Object{ID: id, Bad: true, Skipped: map[string]int{BadObject: 1}}
		case classIndicator:
			if w := &heads[latest[h.id]]; w != h &&
				(!h.modified.Equal(w.modified) || h.revoked != w.revoked || bytes.Equal(h.fields.Pattern, w.fields.Pattern)) {
				continue // Bản cũ hơn hay bản chép giống hệt.
			}
			one = readObject(i+1, h)
		}
		at, seen := index[one.ID]
		before := 0 // Số giá trị mục này đang giữ trước khi nhận bản vừa đọc.
		if seen {
			before = len(out[at].Values)
			if !merge(&out[at], one) {
				return nil, 0, false
			}
		} else {
			at = len(out)
			index[one.ID] = at
			out = append(out, one)
		}
		if total += len(out[at].Values) - before; total > maxValues {
			return nil, 0, false // Dừng ngay: đây là chỗ chặn bộ nhớ.
		}
	}
	return out, unreadable, true
}

// readObject xét một phiên bản đã chọn bằng readIndicator, với bộ đếm riêng để biết lý do bỏ của đúng đối tượng này.
func readObject(position int, h *head) Object {
	one := Object{ID: h.id, Modified: h.modified, Revoked: h.revoked}
	tally := skipTally{counts: map[string]int{}}
	readIndicator(position, h, &tally, func(i Indicator) bool {
		one.ValidUntil, one.Description = i.ValidUntil, i.Description
		for _, v := range i.Values {
			if len(one.Values) < maxObjectValues && !slices.Contains(one.Values, v) {
				one.Values = append(one.Values, v)
			}
		}
		return true
	})
	if len(tally.counts) > 0 {
		one.Skipped = tally.counts // Bộ đếm riêng của đối tượng này, không ai dùng chung.
	}
	if tally.counts[BadObject] > 0 {
		one.Bad = true
	}
	return one
}

// merge gộp hai bản cùng id mà cùng được xét: hai bản cùng modified khác mẫu. Bản tốt thắng bản hỏng.
//
// Trả false khi gộp lại thì đối tượng quá maxObjectValues giá trị, số nhiều nhất bản chép nhận cho một đối tượng.
func merge(into *Object, other Object) bool {
	switch {
	case other.Bad:
		return true
	case into.Bad:
		*into = other
		return true
	}
	for _, v := range other.Values {
		if !slices.Contains(into.Values, v) {
			into.Values = append(into.Values, v)
		}
	}
	if into.Skipped == nil && other.Skipped != nil {
		into.Skipped = map[string]int{} // Không dùng chung map của other.
	}
	for code, n := range other.Skipped {
		into.Skipped[code] += n
	}
	return len(into.Values) <= maxObjectValues
}

// readableID trả id của một phần tử hỏng khi nó đạt cùng phép kiểm với chỉ dấu tốt, không thì rỗng.
func readableID(data json.RawMessage) string {
	var fields struct {
		ID json.RawMessage `json:"id"`
	}
	if json.Unmarshal(data, &fields) != nil {
		return ""
	}
	id, ok := stringField(fields.ID)
	if !ok || !ValidID(id) {
		return ""
	}
	return id
}
