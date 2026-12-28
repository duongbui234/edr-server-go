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
}

// Objects đọc objects và trả mỗi id một mục, theo thứ tự id được quyết; unreadable là số phần tử hỏng không đọc được
// id. Đối tượng loại khác indicator không có mục. Hàm không trả lỗi: đối tượng hỏng được đánh dấu hay đếm.
func Objects(objects []json.RawMessage) (out []Object, unreadable int) {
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

	index := map[string]int{} // id → vị trí trong out.
	for i := range heads {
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
		if !seen {
			index[one.ID] = len(out)
			out = append(out, one)
			continue
		}
		merge(&out[at], one)
	}
	return out, unreadable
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
