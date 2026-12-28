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
// keep là những giá trị mà mục vượt trần vẫn phải mang theo: danh sách của nguồn đang giữ chúng (nil: không có). Một
// giá trị được giữ ngoài trần một lần cho mỗi hạn muộn hơn lần trước, và cả phần giữ thêm không quá maxValues.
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
	capped := map[int]bool{}  // Vị trí trong out đã bị lọc vì trần: phần còn lại của nó không lọc lại.
	carried := retention{keep: keep, spare: maxValues, expiry: map[string]time.Time{}, implicit: map[string]bool{}}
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
		if n := len(entry.Values); n > 0 && total > maxValues {
			from := 0 // Giá trị đã qua lần lọc trước của chính mục này thì ở lại.
			if capped[at] {
				from = before
			}
			capped[at] = true
			fresh := entry.Values[from:]
			entry.Values = append(slices.Clip(entry.Values[:from]), carried.pick(fresh, entry.ValidUntil)...)
			entry.Over += n - len(entry.Values)
			if len(entry.Values) == 0 {
				entry.Values = nil // Bỏ tham chiếu ngay: đây là chỗ chặn bộ nhớ.
			}
		} else {
			carried.note(entry.Values, entry.ValidUntil)
		}
	}
	return out, unreadable
}

// retention nhớ giá trị đang giữ nào đã có mục mang theo, để phần giữ ngoài trần không phình vì những bản lặp.
type retention struct {
	keep     map[string]bool      // Giá trị bên gọi xin giữ.
	spare    int                  // Số giá trị còn được giữ ngoài trần.
	expiry   map[string]time.Time // Hạn muộn nhất do nguồn đặt đã có mục mang, theo giá trị.
	implicit map[string]bool      // Đã có mục không đặt hạn mang giá trị; mục mới nhất cho hạn suy ra muộn nhất.
}

// note ghi rằng một mục có hạn until (zero: nguồn không đặt) đang mang values.
func (r *retention) note(values []Value, until time.Time) {
	for _, v := range values {
		if !r.keep[v.Value] {
			continue
		}
		if until.IsZero() {
			r.implicit[v.Value] = true
		} else if until.After(r.expiry[v.Value]) {
			r.expiry[v.Value] = until
		}
	}
}

// pick trả những giá trị của values mà mục vượt trần còn phải mang: được xin giữ, và chưa có mục nào mang nó với hạn
// không kém. until là hạn của mục (zero: nguồn không đặt).
func (r *retention) pick(values []Value, until time.Time) []Value {
	var out []Value
	for _, v := range values {
		later := !r.implicit[v.Value]
		if !until.IsZero() {
			later = until.After(r.expiry[v.Value])
		}
		if r.spare == 0 || !r.keep[v.Value] || !later {
			continue
		}
		r.spare--
		out = append(out, v)
		r.note([]Value{v}, until)
	}
	return out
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
