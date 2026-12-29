package ledger

// Tính việc sẽ làm với từng luật khi áp dụng một gói (06.16 mục 21.2, 21.3). Xem trước và áp dụng gọi cùng một hàm
// planPackage trên cùng một câu đọc trạng thái, nên thứ được áp dụng luôn là thứ người dùng đã thấy. File này không có
// SQL.

import (
	"cmp"
	"reflect"
	"slices"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
)

// Lý do hệ thống tạm dừng một luật, trùng chữ với cột rule.package_pause.
const (
	pauseNoSlot = "no_slot" // Hết chỗ cho loại luật mà bản mới cần.
	pauseLeft   = "left"    // Luật bị bỏ khỏi gói, hoặc gói bị gỡ.
)

// Danh sách mà một luật nằm trong ở bản xem trước, trùng chữ với trường kind của REST.
const (
	ChangeAdded   = "added"   // Phiên bản đang dùng không có luật này, kể cả luật từng bị bỏ nay trở lại.
	ChangeChanged = "changed" // Có trong cả hai bản: đổi nội dung, đổi chế độ, hoặc vẫn Tạm dừng vì hết chỗ.
	ChangeDropped = "dropped" // Có trong phiên bản đang dùng, bản mới không có.
)

// heldRule là một luật có câu truy vấn đang nằm trong database, do heldRulesSQL đọc.
type heldRule struct {
	id      uuid.UUID // ID luật.
	seq     int64     // change_seq, đi vào mã bản xem trước.
	mode    string    // draft, trial, alert hoặc paused.
	resume  string    // Chế độ trước khi tạm dừng; rỗng khi không tạm dừng.
	ours    bool      // Luật của gói đang xét, còn hay đã bị bỏ.
	present bool      // Có trong phiên bản gói đang áp dụng.
	paused  string    // Lý do hệ thống tạm dừng; rỗng khi không phải hệ thống, hoặc đã có người đổi luật từ đó.
	shape   ruleShape // Loại và chu kỳ, để tính chỗ.

	// Ba trường dưới chỉ có ở luật của gói.
	key     string      // Mã luật trong gói. Rỗng khi cột package_key chưa có giá trị.
	name    string      // Tên hiện tại.
	content RuleContent // Nội dung của phiên bản đang chạy.
}

// running cho biết luật đang chiếm chỗ.
func (r heldRule) running() bool { return r.mode == "trial" || r.mode == "alert" }

// planAction là việc phải làm với chế độ của một luật.
type planAction int

const (
	keepMode     planAction = iota // Giữ chế độ. Luật mới mà giữ chế độ là vào Nháp.
	startAction                    // Từ Nháp vào Chạy thử, từ mốc an toàn.
	resumeAction                   // Chạy lại sau tạm dừng.
	pauseAction                    // Hệ thống tạm dừng.
)

// plannedRule là việc sẽ làm với một luật.
type plannedRule struct {
	rule       PackageRule // Luật trong tệp. Luật bị bỏ thì là ID, mã, tên và nội dung hiện tại.
	exists     bool        // Đã có dòng trong bảng rule.
	kind       string      // Một trong ba danh sách; rỗng khi luật giữ nguyên.
	newContent bool        // Thêm phiên bản mới cho luật đã có.
	action     planAction  // Việc với chế độ.
	before     string      // Chế độ hiện tại; rỗng khi luật chưa có.
	after      string      // Chế độ sau khi áp dụng.
	remembered string      // Chế độ trước lúc tạm dừng, khi before là paused.
	noSlot     bool        // Hết chỗ nên vào Nháp, bị tạm dừng, hoặc không chạy lại được.
	skipRest   bool        // Chạy lại và đoạn đã nghỉ ghi là đã bỏ qua (dòng 7).
	// Lý do phải ghi vào package_pause sau khi áp dụng; rỗng khi hệ thống không tạm dừng luật.
	pause string
}

// packagePlan là toàn bộ việc sẽ làm.
type packagePlan struct {
	rules   []plannedRule // Mọi luật trong tệp, theo thứ tự trong tệp.
	dropped []plannedRule // Các luật bị bỏ, theo mã luật.
}

// slots đếm chỗ của ba loại trần (mục 4.7).
type slots struct {
	filters  int // Luật lọc.
	counting int // Luật đếm, gồm cả luật đếm chạy dày.
	frequent int // Luật đếm chạy dày.
}

// slotsOf trả các chỗ mà một luật với hình dạng s chiếm khi đang chạy.
func slotsOf(s ruleShape) slots {
	switch {
	case s.filter():
		return slots{filters: 1}
	case s.frequent():
		return slots{counting: 1, frequent: 1}
	}
	return slots{counting: 1}
}

// add cộng o vào chỗ đang chiếm.
func (s *slots) add(o slots) {
	s.filters, s.counting, s.frequent = s.filters+o.filters, s.counting+o.counting, s.frequent+o.frequent
}

// minus trả phần của s mà o không có, không bao giờ âm.
func (s slots) minus(o slots) slots {
	return slots{filters: max(s.filters-o.filters, 0), counting: max(s.counting-o.counting, 0), frequent: max(s.frequent-o.frequent, 0)}
}

// common trả các chỗ có trong cả s lẫn o.
func (s slots) common(o slots) slots {
	return slots{filters: min(s.filters, o.filters), counting: min(s.counting, o.counting), frequent: min(s.frequent, o.frequent)}
}

// take chiếm thêm need nếu mọi loại chỗ trong need đều còn, và trả có chiếm được không. Đang chạy vượt trần thì coi như
// còn 0 chỗ.
func (s *slots) take(need slots) bool {
	if need.filters > 0 && s.filters >= contract.MaxRunningFilters ||
		need.counting > 0 && s.counting >= contract.MaxRunningCounts ||
		need.frequent > 0 && s.frequent >= contract.MaxFrequentCounts {
		return false
	}
	s.add(need)
	return true
}

// shapeOf trả hình dạng của một nội dung luật.
func shapeOf(c RuleContent) ruleShape {
	return ruleShape{window: c.WindowSeconds, every: c.EverySeconds}
}

// planPackage tính việc sẽ làm với từng luật khi áp dụng một gói. Hàm thuần: cùng đầu vào cho cùng kết quả, không đọc
// database và không đọc giờ. Số dòng trong chú thích là số dòng của bảng ở 06.16 mục 21.2.
//
// Tham số:
//   - rules: các luật trong tệp, theo thứ tự trong tệp. Thứ tự này cũng là thứ tự lấy chỗ.
//   - held:  mọi luật có câu truy vấn đang có, kể cả luật ngoài gói vì chúng chiếm chỗ.
//
// Luật ở dòng 12 (đã bị bỏ từ trước, nay SOC cho chạy lại) và dòng 13 (bản nhân bản của SOC) không có trong kết quả: không
// ai đụng tới chúng.
func planPackage(rules []PackageRule, held []heldRule) packagePlan {
	current := make(map[uuid.UUID]heldRule, len(held))
	for _, h := range held {
		current[h.id] = h
	}
	inFile := make(map[uuid.UUID]PackageRule, len(rules))
	for _, r := range rules {
		inFile[r.ID] = r
	}

	var (
		out  packagePlan
		used slots // Chỗ đang bị chiếm.
	)
	// Mục 21.3 bước 1: chỗ của mọi luật đang chạy, trừ luật sắp bị bỏ. Luật có trong tệp chỉ giữ loại chỗ mà nội dung
	// mới còn cần.
	for _, h := range held {
		next, listed := inFile[h.id]
		if !listed && h.ours && h.present {
			out.dropped = append(out.dropped, dropRule(h))
			continue
		}
		if !h.running() {
			continue
		}
		have := slotsOf(h.shape)
		if listed {
			have = have.common(slotsOf(shapeOf(next.Content)))
		}
		used.add(have)
	}
	slices.SortFunc(out.dropped, func(a, b plannedRule) int {
		// Mã luật có thể rỗng nên so thêm ID, để hai lần tính cho cùng thứ tự.
		return cmp.Or(cmp.Compare(a.rule.Key, b.rule.Key), slices.Compare(a.rule.ID[:], b.rule.ID[:]))
	})

	out.rules = make([]plannedRule, len(rules))
	for i, r := range rules {
		h, exists := current[r.ID]
		out.rules[i] = plannedRule{
			rule: r, exists: exists,
			newContent: exists && (h.name != r.Name || !sameContent(h.content, r.Content)), // Dòng 8: không đổi thì không thêm phiên bản.
			before:     h.mode, after: h.mode,                                              // Dòng 2, 3, 5: giữ chế độ. Các dòng khác đổi ở dưới.
			remembered: h.resume,
		}
	}

	// Mục 21.3 bước 2: luật đang chạy cần thêm loại chỗ (dòng 4). Luật đếm thành chạy dày xét trước luật đổi loại, vì
	// nếu bị dừng thì nó trả thêm một chỗ đếm.
	for _, changesType := range []bool{false, true} {
		for i := range out.rules {
			p := &out.rules[i]
			h, next := current[p.rule.ID], shapeOf(p.rule.Content)
			if !h.running() || (h.shape.filter() != next.filter()) != changesType { // Luật chưa có dòng nào thì không đang chạy.
				continue
			}
			have, want := slotsOf(h.shape), slotsOf(next)
			if need := want.minus(have); need == (slots{}) || used.take(need) {
				continue // Dòng 3, hoặc dòng 4 khi có chỗ.
			}
			used = used.minus(have.common(want)) // Bị dừng thì trả mọi chỗ còn giữ từ bước 1.
			p.action, p.after, p.noSlot, p.pause = pauseAction, "paused", true, pauseNoSlot
		}
	}

	// Mục 21.3 bước 3: luật sắp chạy lấy chỗ sau cùng, để luật đang chạy không mất chỗ vào tay luật mới.
	for i := range out.rules {
		p := &out.rules[i]
		h := current[p.rule.ID]
		switch {
		case !p.exists, h.mode == "draft" && !h.present: // Dòng 1.
			p.after = "draft"
			if p.noSlot = !used.take(slotsOf(shapeOf(p.rule.Content))); !p.noSlot {
				p.action, p.after = startAction, "trial"
			}
		case h.mode == "paused" && h.paused != "": // Dòng 6 và 7. Luật do SOC tạm dừng (dòng 5) thì giữ nguyên.
			if p.noSlot = !used.take(slotsOf(shapeOf(p.rule.Content))); p.noSlot {
				p.pause = h.paused
				continue
			}
			p.action, p.after = resumeAction, h.resume
			if h.paused == pauseLeft {
				p.after, p.skipRest = "trial", true
			}
		}
	}

	for i := range out.rules {
		p := &out.rules[i]
		switch {
		case !current[p.rule.ID].present: // Luật chưa có dòng nào cũng rơi vào đây.
			p.kind = ChangeAdded
		case p.newContent || p.after != p.before || p.noSlot:
			p.kind = ChangeChanged
		}
	}
	return out
}

// dropRule trả việc sẽ làm với một luật có trong phiên bản đang dùng mà bản mới không có (dòng 9, 10, 11).
func dropRule(h heldRule) plannedRule {
	out := plannedRule{
		// Luật vẫn giữ tên và nội dung hiện tại.
		rule: PackageRule{ID: h.id, Key: h.key, Name: h.name, Content: h.content}, exists: true,
		kind: ChangeDropped, before: h.mode, after: h.mode, remembered: h.resume,
	}
	switch {
	case h.running(): // Dòng 9.
		out.action, out.after, out.pause = pauseAction, "paused", pauseLeft
	case h.paused != "": // Dòng 10: hệ thống đã tạm dừng thì lý do nay là rời gói. SOC tạm dừng thì giữ nguyên.
		out.pause = pauseLeft
	}
	return out
}

// sameContent cho biết hai nội dung luật như nhau. Mảng nil và mảng rỗng là một.
func sameContent(a, b RuleContent) bool {
	for _, c := range []*RuleContent{&a, &b} {
		c.EntityFields, c.Attack = append([]string{}, c.EntityFields...), append([]string{}, c.Attack...)
	}
	return reflect.DeepEqual(a, b) // So mọi trường, nên thêm trường vào RuleContent thì không phải nhớ sửa ở đây.
}
