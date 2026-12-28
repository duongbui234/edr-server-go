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
	Skipped     []string  // Một mã cho mỗi chỉ dấu hay giá trị bị bỏ, theo thứ tự bảng 18.2.
	// Over là số giá trị bị bỏ vì trần maxValues. Khác 0 thì Values chỉ còn những giá trị bên gọi xin giữ (keep); mục
	// không vì thế mà thành "nguồn đã gỡ".
	Over int
}

// Objects đọc objects và trả mỗi id một mục, modified mới trước; unreadable là số phần tử hỏng không đọc được id.
// Đối tượng loại khác indicator không có mục. Hàm không trả lỗi: đối tượng hỏng được đánh dấu hay đếm.
//
// maxValues là số giá trị nhiều nhất được giữ trong kết quả, tính từ mục mới nhất; mục làm vượt trần và mọi mục cũ
// hơn có giá trị chỉ còn số đếm ở Over. Không có trần thì một server trả nhiều đối tượng, mỗi cái 1.000 giá trị, làm
// hết bộ nhớ của tiến trình (06.22 mục 37.4).
//
// keep là những giá trị mà mục vượt trần vẫn phải mang theo: danh sách của nguồn đang giữ chúng (nil: không có). Mỗi giá
// trị đó luôn có ít nhất một mục mang; các mục khác cũng mang nó cho tới khi phần lặp tới maxValues, để một mục bị thu
// hồi ở lượt sau không lấy giá trị đi khỏi danh sách trong khi mục khác vẫn phát hành.
func Objects(objects []json.RawMessage, maxValues int, keep map[string]bool) (out []Object, unreadable int) {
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

	// Xét mới trước để trần giữ phần mới nhất; sắp ổn định nên các bản cùng modified giữ thứ tự gốc.
	order := make([]int, len(heads))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return heads[b].modified.Compare(heads[a].modified) })

	index := map[string]int{} // id → vị trí trong out.
	total := 0                // Số giá trị đã xét, gồm cả phần vượt trần.
	carried := retention{keep: keep, spare: maxValues, carried: map[string]bool{}}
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
			one = Object{ID: id, Bad: true, Skipped: []string{BadObject}}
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
			merge(&out[at], one)
		} else {
			at = len(out)
			index[one.ID] = at
			out = append(out, one)
		}
		entry := &out[at]
		total += len(entry.Values) - before
		if n := len(entry.Values); n > before && total > maxValues {
			// Chỉ lọc phần vừa thêm: phần mục đã mang từ bản trước cùng id ở lại.
			entry.Values = append(slices.Clip(entry.Values[:before]), carried.pick(entry.Values[before:])...)
			entry.Over += n - len(entry.Values)
			if len(entry.Values) == 0 {
				entry.Values = nil // Bỏ tham chiếu ngay: đây là chỗ chặn bộ nhớ.
			}
		} else {
			carried.note(entry.Values)
		}
	}
	return out, unreadable
}

// retention nhớ giá trị đang giữ nào đã có mục mang, để giới hạn phần lặp giữ ngoài trần.
type retention struct {
	keep    map[string]bool // Giá trị bên gọi xin giữ.
	carried map[string]bool // Giá trị xin giữ đã có ít nhất một mục mang.
	spare   int             // Số bản lặp còn được giữ ngoài trần.
}

// note ghi rằng một mục đang mang values.
func (r *retention) note(values []Value) {
	for _, v := range values {
		if r.keep[v.Value] {
			r.carried[v.Value] = true
		}
	}
}

// pick trả những giá trị của values mà mục vượt trần còn phải mang: được xin giữ, và là lần đầu hoặc còn chỗ cho bản lặp.
func (r *retention) pick(values []Value) []Value {
	var out []Value
	for _, v := range values {
		if !r.keep[v.Value] {
			continue
		}
		if r.carried[v.Value] {
			if r.spare == 0 {
				continue
			}
			r.spare--
		}
		r.carried[v.Value] = true
		out = append(out, v)
	}
	return out
}

// Mentions cho biết data có phải một chỉ dấu mang ít nhất một giá trị trong values. Chỉ dấu đã thu hồi, hỏng hay có mẫu
// không nhận thì không mang giá trị nào.
func Mentions(data json.RawMessage, values map[string]bool) bool {
	if len(values) == 0 {
		return false
	}
	objects, _ := Objects([]json.RawMessage{data}, maxObjectValues, nil)
	return len(objects) == 1 && slices.ContainsFunc(objects[0].Values, func(v Value) bool { return values[v.Value] })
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
	for _, c := range tally.ordered() {
		for range c.N {
			one.Skipped = append(one.Skipped, c.Code)
		}
	}
	if tally.counts[BadObject] > 0 {
		one.Bad = true
	}
	return one
}

// merge gộp hai bản cùng id mà cùng được xét: hai bản cùng modified khác mẫu. Bản tốt thắng bản hỏng.
func merge(into *Object, other Object) {
	switch {
	case other.Bad:
		return
	case into.Bad:
		*into = other
		return
	}
	for _, v := range other.Values {
		if len(into.Values) < maxObjectValues && !slices.Contains(into.Values, v) {
			into.Values = append(into.Values, v)
		}
	}
	into.Skipped = append(into.Skipped, other.Skipped...)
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
