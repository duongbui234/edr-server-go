package ledger

// Kế hoạch ghi danh sách IoC của một nguồn tin (06.17 mục 21.2 tới 21.4). Đây là phần thuần của một lần giao: nhận
// những gì đã đọc trong giao dịch, trả những gì phải ghi, không đụng PostgreSQL. Phần đọc và ghi ở iocsource.go.
//
// Ký hiệu dùng trong chú thích, trùng 06.17: E là các dòng của danh sách; E⁺ là dòng chưa hết hạn; M là phần của E⁺
// đang được đối chiếu (chưa thu hồi, không bị loại trừ); I là mọi giá trị được giao; I⁺ là phần chưa hết hạn; O là
// giá trị đang được đối chiếu ở danh sách khác.

import (
	"slices"
	"strings"
	"time"

	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
)

// sourceShortened: hạn mới sớm hơn hạn đang giữ mà còn dưới ngần này thì tính là mất giá trị (06.17 mục 21.3), để một
// server ghi sai valid_until không tắt cả danh sách mà không ai biết.
const sourceShortened = 7 * 24 * time.Hour

// SourceIoc là một giá trị Integration Service giao, đã được server kiểm và chuẩn hoá.
type SourceIoc struct {
	IocRow            // Giá trị, loại, mức, hạn và mô tả, đúng khuôn bảng ioc_entry.
	Version time.Time // modified lớn nhất trong các đối tượng mang giá trị; lưu vào source_version.
	// LiveVersion là modified lớn nhất trong các đối tượng CÒN HẠN mang giá trị; zero khi không còn đối tượng nào còn
	// hạn. Chỉ dùng để quyết việc xoá trí nhớ thu hồi: dùng Version thì một chỉ dấu kết thúc bằng phiên bản mới ghép
	// với một chỉ dấu cũ còn hạn sẽ làm giá trị đã thu hồi sống lại.
	LiveVersion time.Time
}

// sourceRow là một dòng đang có của danh sách nguồn, kèm những gì kế hoạch cần biết về nó.
type sourceRow struct {
	IocRow              // Nội dung đang lưu.
	Version   time.Time // source_version đang lưu.
	Revoked   bool      // Đã thu hồi (revoked_at khác NULL).
	Excluded  bool      // Đang nằm trong ioc_exclusion.
	Unexpired bool      // expires_at > now() theo giờ PostgreSQL, tức thuộc E⁺.
}

// matched cho biết dòng thuộc M.
func (r sourceRow) matched() bool { return r.Unexpired && !r.Revoked && !r.Excluded }

// sourcePlanInput là mọi điều đã đọc trong giao dịch của một lần giao.
type sourcePlanInput struct {
	Rows        []sourceRow // E: mọi dòng của danh sách; rỗng khi danh sách mới.
	Delivered   []SourceIoc // I: trọn nội dung được giao, value không trùng.
	Held        bool        // ioc_list.held trước lần giao.
	RestoreOnly bool        // Lượt giao lại để khôi phục: chỉ thêm và gia hạn.
	Accept      int         // accept_removal_up_to: số giá trị Administrator đã đồng ý cho mất; 0 với lượt thường.
	Truncated   bool        // Bản giao bị trần cắt, nên vắng mặt chưa chắc là nguồn đã gỡ (cappedBelow).
	Cap         int         // Trần của nguồn sau khi tính phần các nguồn khác đã chiếm (sourceCap).
	// Elsewhere là các giá trị của I ∪ M đang được đối chiếu ở danh sách khác; ElsewhereTotal là |O|, tổng số giá trị
	// khác nhau đang được đối chiếu ở danh sách khác (kể cả giá trị không liên quan lần giao này).
	Elsewhere      map[string]bool
	ElsewhereTotal int
	Excluded       map[string]bool // Giá trị của I đang nằm trong ioc_exclusion.
	Remembered     map[string]bool // Giá trị có trí nhớ thu hồi của danh sách, sau khi đã xoá ở bước 5.
	Now            time.Time       // now() của giao dịch.
}

// sourcePlan là việc phải ghi của một lần giao, cùng những con số trả cho Integration Service.
type sourcePlan struct {
	Held    bool        // Giá trị mới của ioc_list.held.
	Current int         // |M| trước lần giao.
	Lost    int         // |lost|: số giá trị đang đối chiếu mà bản giao làm mất.
	Write   []SourceIoc // Thêm mới hoặc sửa trọn dòng, xếp theo value.
	Touch   []SourceIoc // Lượt bị giữ: chỉ ghi phiên bản và dấu thu hồi, không đụng hạn.
	Delete  []string    // Giá trị phải gỡ khỏi danh sách, xếp tăng.
	Added   int         // Số dòng mới.
	Dropped int         // Số giá trị còn hạn được giao mà không vào danh sách vì hết chỗ.
	// Changed cho biết thứ được đối chiếu có đổi (giá trị, loại, mức, mô tả, hạn hay dấu thu hồi): bên gọi chỉ tăng
	// change_seq và ghi kiểm toán khi vậy. Chỉ phiên bản đổi thì không tính.
	Changed bool
}

// sourceCap trả trần của một nguồn: trần khai của nguồn, không quá phần còn lại của contract.MaxSourceIocs sau các
// danh sách nguồn khác (06.17 mục 21.4). otherRows là số dòng chưa hết hạn của các danh sách đó.
func sourceCap(max, otherRows int) int {
	return min(max, atLeastZero(contract.MaxSourceIocs-otherRows))
}

// forgottenRevocations trả những giá trị phải xoá trí nhớ thu hồi vì nguồn phát hành lại chúng (06.17 mục 21.1 bước 5):
// có live_version mới hơn phiên bản đã thu hồi. Lượt restore_only không xoá gì. memory là trí nhớ của danh sách: giá
// trị và phiên bản đã thu hồi.
func forgottenRevocations(delivered []SourceIoc, memory map[string]time.Time, restoreOnly bool) []string {
	if restoreOnly || len(memory) == 0 {
		return nil
	}
	var forgotten []string
	for _, v := range delivered {
		revoked, ok := memory[v.Value]
		if ok && !v.LiveVersion.IsZero() && v.LiveVersion.After(revoked) {
			forgotten = append(forgotten, v.Value)
		}
	}
	return forgotten
}

// cappedBelow trả phiên bản cũ nhất được giao khi bản giao bị trần cắt mà phần còn hạn được giao vẫn đủ lấp trần của
// nguồn: giá trị đang giữ không mới hơn mốc đó mà vắng mặt thì coi là bị cắt (06.17 mục 21.3). Trần cắt theo phiên bản
// mới trước, nên giá trị mới hơn mốc mà vắng mặt chắc chắn là nguồn đã gỡ.
//
// Trả zero, tức không miễn giá trị nào, khi:
//   - bản giao trọn (Truncated là false);
//   - danh sách đang bị giữ: đã giữ thì chỉ người xác nhận, hay nguồn giao lại giá trị, mới thả được;
//   - phần còn hạn được giao ít hơn trần của nguồn: danh sách sẽ ngắn đi, nên vẫn để bước giữ bảo vệ nó.
func cappedBelow(in sourcePlanInput) time.Time {
	if !in.Truncated || in.Held {
		return time.Time{}
	}
	live := 0            // |I⁺|.
	var oldest time.Time // Phiên bản cũ nhất của I⁺.
	for _, v := range in.Delivered {
		if !v.ExpiresAt.After(in.Now) {
			continue
		}
		live++
		if oldest.IsZero() || v.Version.Before(oldest) {
			oldest = v.Version
		}
	}
	if live < in.Cap {
		return time.Time{}
	}
	return oldest
}

// planSourceApply tính việc phải ghi của một lần giao. Xem bảng ba loại lượt giao ở 06.17 mục 21.2.
func planSourceApply(in sourcePlanInput) sourcePlan {
	rows := make(map[string]sourceRow, len(in.Rows)) // E theo giá trị.
	unexpired := 0                                   // |E⁺|.
	for _, row := range in.Rows {
		rows[row.Value] = row
		if row.Unexpired {
			unexpired++
		}
	}
	delivered := make(map[string]SourceIoc, len(in.Delivered)) // I theo giá trị.
	for _, v := range in.Delivered {
		delivered[v.Value] = v
	}

	cut := cappedBelow(in) // Zero: mọi giá trị vắng mặt đều do nguồn không còn phát hành.
	plan := sourcePlan{Held: in.Held}
	lost := map[string]bool{}
	matchedElsewhere := 0 // |M ∩ O|, để tính |O ∪ M|.
	for _, row := range in.Rows {
		if !row.matched() {
			continue
		}
		plan.Current++
		if in.Elsewhere[row.Value] {
			matchedElsewhere++
		}
		v, ok := delivered[row.Value]
		// Vắng mặt mà không mới hơn giá trị cũ nhất còn được giao: trần của lần giao cắt nó, không phải nguồn gỡ. Nó
		// vẫn rời danh sách ở bước dưới, vì đã có đủ giá trị mới hơn lấp trần.
		if !ok && !cut.IsZero() && !row.Version.After(cut) {
			continue
		}
		if !ok || (v.ExpiresAt.Before(row.ExpiresAt) && v.ExpiresAt.Before(in.Now.Add(sourceShortened))) {
			lost[row.Value] = true
		}
	}
	plan.Lost = len(lost)
	// Đã giữ thì chỉ tự thả khi không mất gì (hoặc số mất không quá số đã xác nhận); chưa giữ thì chỉ giữ khi mất quá
	// một nửa.
	hold := plan.Lost > in.Accept && (in.Held || 2*plan.Lost > plan.Current)

	if in.RestoreOnly && len(in.Delivered) == 0 {
		return plan // Bản rỗng không thêm được gì mà còn bật cờ giữ.
	}

	// write thêm v vào phần ghi khi dòng chưa có hay khác bản giao; đánh dấu Changed khi thứ được đối chiếu đổi.
	write := func(v SourceIoc) {
		row, ok := rows[v.Value]
		if !ok {
			plan.Write = append(plan.Write, v)
			plan.Added++
			plan.Changed = true
			return
		}
		changed := row.Kind != v.Kind || row.Severity != v.Severity || row.Description != v.Description ||
			!row.ExpiresAt.Equal(v.ExpiresAt) || row.Revoked != in.Remembered[v.Value]
		if changed || !row.Version.Equal(v.Version) {
			plan.Write = append(plan.Write, v)
			plan.Changed = plan.Changed || changed
		}
	}
	// taken(v) cho biết giá trị tốn ngân sách 50.000 hay không: đã có ở danh sách khác hoặc không được đối chiếu thì không.
	free := func(value string) bool {
		return in.Elsewhere[value] || in.Excluded[value] || in.Remembered[value]
	}
	live := func(v SourceIoc) bool { return v.ExpiresAt.After(in.Now) } // v thuộc I⁺.

	switch {
	case in.RestoreOnly:
		plan.Held = in.Held || hold
		var candidates []SourceIoc // I⁺ − E⁺ − cũ.
		for _, v := range in.Delivered {
			if !live(v) {
				continue
			}
			row, ok := rows[v.Value]
			if ok && row.Version.After(v.Version) {
				continue // Dòng mang phiên bản mới hơn bản chép: không đụng tới.
			}
			switch {
			case ok && row.Unexpired:
				if v.ExpiresAt.After(row.ExpiresAt) {
					write(v) // Gia hạn; không bao giờ rút hạn.
				}
			default:
				candidates = append(candidates, v)
			}
		}
		room := atLeastZero(in.Cap - unexpired)
		budget := atLeastZero(contract.MaxActiveIocs - (in.ElsewhereTotal + plan.Current - matchedElsewhere))
		added := fill(candidates, room, budget, free)
		for _, v := range added {
			write(v)
		}
		plan.Dropped = len(candidates) - len(added)

	case hold:
		plan.Held = true
		kept := map[string]bool{} // K: có ở cả hai bản và không mất.
		var fresh []SourceIoc     // N = I⁺ − E⁺.
		liveCount := 0            // |I⁺|.
		for _, v := range in.Delivered {
			if !live(v) {
				continue
			}
			liveCount++
			row, ok := rows[v.Value]
			switch {
			case ok && row.Unexpired:
				if !lost[v.Value] {
					kept[v.Value] = true
					write(v)
				}
			default:
				fresh = append(fresh, v)
			}
		}
		room := atLeastZero(in.Cap - unexpired)
		budget := atLeastZero(contract.MaxActiveIocs - (in.ElsewhereTotal + plan.Current - matchedElsewhere))
		added := fill(fresh, room, budget, free)
		written := map[string]bool{}
		for _, v := range added {
			write(v)
			written[v.Value] = true
		}
		// |I⁺ ∩ đích|: đích gồm K, mọi dòng R (E⁺ − K) và phần vừa lấy thêm.
		inTarget := len(added)
		for _, v := range in.Delivered {
			if row, ok := rows[v.Value]; ok && row.Unexpired && live(v) {
				inTarget++
			}
		}
		plan.Dropped = liveCount - inTarget
		// Dòng đang có ngoài K mà bản giao vẫn nhắc tới: ghi phiên bản và dấu thu hồi theo trí nhớ, không đụng hạn. Không
		// làm vậy thì SOC thu hồi trong lúc giữ sẽ ghi nhớ phiên bản cũ, và lần giao kế làm IoC đó sống lại.
		for _, v := range in.Delivered {
			row, ok := rows[v.Value]
			if !ok || kept[v.Value] || written[v.Value] {
				continue
			}
			if revoked := in.Remembered[v.Value]; revoked != row.Revoked || !row.Version.Equal(v.Version) {
				plan.Touch = append(plan.Touch, v)
				plan.Changed = plan.Changed || revoked != row.Revoked
			}
		}

	default:
		plan.Held = false
		var candidates []SourceIoc // I⁺.
		for _, v := range in.Delivered {
			if live(v) {
				candidates = append(candidates, v)
			}
		}
		target := fill(candidates, in.Cap, atLeastZero(contract.MaxActiveIocs-in.ElsewhereTotal), free)
		plan.Dropped = len(candidates) - len(target)
		kept := make(map[string]bool, len(target))
		for _, v := range target {
			kept[v.Value] = true
			write(v)
		}
		// Nguồn báo hạn đã qua (I − I⁺) thì sửa hạn của dòng đang có, không xoá.
		for _, v := range in.Delivered {
			if live(v) {
				continue
			}
			if _, ok := rows[v.Value]; ok {
				kept[v.Value] = true
				write(v)
			}
		}
		for _, row := range in.Rows {
			if row.Unexpired && !kept[row.Value] {
				plan.Delete = append(plan.Delete, row.Value)
				plan.Changed = true
			}
		}
	}

	byValue := func(a, b SourceIoc) int { return strings.Compare(a.Value, b.Value) }
	slices.SortFunc(plan.Write, byValue) // Thứ tự cố định để kết quả và khoá dòng không tuỳ thứ tự map.
	slices.SortFunc(plan.Touch, byValue)
	slices.Sort(plan.Delete)
	return plan
}

// fill chọn từ candidates theo phiên bản mới trước rồi theo giá trị (06.17 mục 21.4), tối đa room phần tử, tốn không
// quá budget giá trị chưa có ở đâu khác. free cho biết giá trị không tốn ngân sách. Không sửa candidates.
func fill(candidates []SourceIoc, room, budget int, free func(string) bool) []SourceIoc {
	ordered := slices.Clone(candidates)
	slices.SortFunc(ordered, func(a, b SourceIoc) int {
		if c := b.Version.Compare(a.Version); c != 0 {
			return c
		}
		return strings.Compare(a.Value, b.Value)
	})
	chosen := make([]SourceIoc, 0, min(room, len(ordered)))
	for _, v := range ordered {
		if len(chosen) >= room {
			break
		}
		if !free(v.Value) {
			if budget == 0 {
				continue // Vẫn xét tiếp: phần tử sau có thể không tốn ngân sách.
			}
			budget--
		}
		chosen = append(chosen, v)
	}
	return chosen
}

// atLeastZero chặn số âm: chỗ và ngân sách hết thì là 0.
func atLeastZero(n int) int { return max(n, 0) }
