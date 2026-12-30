package ledger

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
)

// Ba hình dạng luật mà trần phân biệt.
var (
	filterShape   = ruleShape{every: 1}                // Luật lọc.
	countingShape = ruleShape{window: 600, every: 300} // Luật đếm thưa.
	frequentShape = ruleShape{window: 600, every: 5}   // Luật đếm chạy dày.
)

// planID trả một ID cố định cho mã luật key, để luật trong tệp và luật đang có cùng mã là cùng một luật.
func planID(key string) uuid.UUID { return uuid.NewSHA1(uuid.Nil, []byte(key)) }

// fileRule là luật key trong tệp với hình dạng shape.
func fileRule(key string, shape ruleShape) PackageRule {
	return PackageRule{ID: planID(key), Key: key, Name: "Luật " + key, Content: RuleContent{Query: "mới", WindowSeconds: shape.window, EverySeconds: shape.every}}
}

// owned là luật key của gói đang có ở chế độ mode, với nội dung khác bản trong tệp. edit sửa thêm.
func owned(key, mode string, shape ruleShape, edit func(*heldRule)) heldRule {
	h := heldRule{
		id: planID(key), key: key, name: "Luật " + key, mode: mode, ours: true, present: true, shape: shape,
		content: RuleContent{Query: "cũ", WindowSeconds: shape.window, EverySeconds: shape.every},
	}
	if edit != nil {
		edit(&h)
	}
	return h
}

// others trả n luật SOC đang chạy với hình dạng shape, để chiếm chỗ.
func others(n int, shape ruleShape) []heldRule {
	out := make([]heldRule, n)
	for i := range out {
		out[i] = heldRule{id: planID(fmt.Sprintf("soc-%d-%d-%d", shape.window, shape.every, i)), mode: "alert", shape: shape}
	}
	return out
}

// TestPlanPackageFollowsEveryRow đi qua mười ba dòng của bảng ở 06.16 mục 21.2. Mỗi ca có đúng một luật của gói; full cho
// biết loại chỗ mà luật cần đã hết.
func TestPlanPackageFollowsEveryRow(t *testing.T) {
	same := func(h *heldRule) { h.content = fileRule(h.key, h.shape).Content } // Nội dung đang có trùng bản trong tệp.
	absent := func(h *heldRule) { h.present = false }                          // Bản đang dùng không có luật này.
	bySOC := func(h *heldRule) { h.resume = "alert" }                          // SOC tạm dừng luật đang Bật.
	bySystem := func(reason string, present bool) func(*heldRule) {            // Hệ thống tạm dừng luật đang Bật.
		return func(h *heldRule) { h.resume, h.paused, h.present = "alert", reason, present }
	}
	for _, tt := range []struct {
		name string
		held *heldRule   // Luật của gói đang có; nil là chưa có dòng nào.
		file bool        // Bản mới có luật này, dạng luật lọc.
		full bool        // Đã đủ 200 luật lọc khác đang chạy.
		want plannedRule // Trừ trường rule, được kiểm riêng.
	}{
		{"1: chưa có, còn chỗ", nil, true, false, plannedRule{kind: ChangeAdded, action: startAction, after: "trial"}},
		{"1: chưa có, hết chỗ", nil, true, true, plannedRule{kind: ChangeAdded, after: "draft", noSlot: true}},
		{"1: Nháp mà bản đang dùng không có, còn chỗ", new(owned("a", "draft", filterShape, absent)), true, false,
			plannedRule{exists: true, kind: ChangeAdded, newContent: true, action: startAction, before: "draft", after: "trial"}},
		{"1: Nháp mà bản đang dùng không có, hết chỗ", new(owned("a", "draft", filterShape, absent)), true, true,
			plannedRule{exists: true, kind: ChangeAdded, newContent: true, before: "draft", after: "draft", noSlot: true}},
		{"2: Nháp trong cả hai bản, nay còn chỗ", new(owned("a", "draft", filterShape, nil)), true, false,
			plannedRule{exists: true, kind: ChangeChanged, newContent: true, before: "draft", after: "draft"}},
		{"3: đang Bật, cùng loại, hết chỗ", new(owned("a", "alert", filterShape, nil)), true, true,
			plannedRule{exists: true, kind: ChangeChanged, newContent: true, before: "alert", after: "alert"}},
		{"4: đang Bật, đổi loại, còn chỗ", new(owned("a", "alert", countingShape, nil)), true, false,
			plannedRule{exists: true, kind: ChangeChanged, newContent: true, before: "alert", after: "alert"}},
		{"4: đang Bật, đổi loại, hết chỗ", new(owned("a", "alert", countingShape, nil)), true, true,
			plannedRule{exists: true, kind: ChangeChanged, newContent: true, action: pauseAction, before: "alert", after: "paused", noSlot: true, pause: pauseNoSlot}},
		{"5: SOC tạm dừng", new(owned("a", "paused", filterShape, bySOC)), true, false,
			plannedRule{exists: true, kind: ChangeChanged, newContent: true, before: "paused", after: "paused", remembered: "alert"}},
		{"5: SOC tạm dừng, từng bị bỏ nay trở lại", new(owned("a", "paused", filterShape, func(h *heldRule) { bySOC(h); absent(h) })), true, false,
			plannedRule{exists: true, kind: ChangeAdded, newContent: true, before: "paused", after: "paused", remembered: "alert"}},
		{"6: hết chỗ từ trước, nay còn chỗ", new(owned("a", "paused", filterShape, bySystem(pauseNoSlot, true))), true, false,
			plannedRule{exists: true, kind: ChangeChanged, newContent: true, action: resumeAction, before: "paused", after: "alert", remembered: "alert"}},
		{"6: vẫn hết chỗ", new(owned("a", "paused", filterShape, bySystem(pauseNoSlot, true))), true, true,
			plannedRule{exists: true, kind: ChangeChanged, newContent: true, before: "paused", after: "paused", remembered: "alert", noSlot: true, pause: pauseNoSlot}},
		{"6: vẫn hết chỗ, nội dung không đổi", new(owned("a", "paused", filterShape, func(h *heldRule) { bySystem(pauseNoSlot, true)(h); same(h) })), true, true,
			plannedRule{exists: true, kind: ChangeChanged, before: "paused", after: "paused", remembered: "alert", noSlot: true, pause: pauseNoSlot}},
		{"7: từng rời gói, còn chỗ", new(owned("a", "paused", filterShape, bySystem(pauseLeft, false))), true, false,
			plannedRule{exists: true, kind: ChangeAdded, newContent: true, action: resumeAction, before: "paused", after: "trial", remembered: "alert", skipRest: true}},
		{"7: từng rời gói, hết chỗ", new(owned("a", "paused", filterShape, bySystem(pauseLeft, false))), true, true,
			plannedRule{exists: true, kind: ChangeAdded, newContent: true, before: "paused", after: "paused", remembered: "alert", noSlot: true, pause: pauseLeft}},
		{"7: trở lại lúc hết chỗ, lần sau có chỗ", new(owned("a", "paused", filterShape, bySystem(pauseLeft, true))), true, false,
			plannedRule{exists: true, kind: ChangeChanged, newContent: true, action: resumeAction, before: "paused", after: "trial", remembered: "alert", skipRest: true}},
		{"8: nội dung không đổi", new(owned("a", "trial", filterShape, same)), true, true,
			plannedRule{exists: true, before: "trial", after: "trial"}},
		{"8: chỉ đổi tên", new(owned("a", "trial", filterShape, func(h *heldRule) { same(h); h.name = "Tên cũ" })), true, true,
			plannedRule{exists: true, kind: ChangeChanged, newContent: true, before: "trial", after: "trial"}},
		{"9: bị bỏ khi đang chạy", new(owned("a", "trial", filterShape, nil)), false, false,
			plannedRule{exists: true, kind: ChangeDropped, action: pauseAction, before: "trial", after: "paused", pause: pauseLeft}},
		{"10: bị bỏ khi SOC đã tạm dừng", new(owned("a", "paused", filterShape, bySOC)), false, false,
			plannedRule{exists: true, kind: ChangeDropped, before: "paused", after: "paused", remembered: "alert"}},
		{"10: bị bỏ khi hệ thống đã tạm dừng", new(owned("a", "paused", filterShape, bySystem(pauseNoSlot, true))), false, false,
			plannedRule{exists: true, kind: ChangeDropped, before: "paused", after: "paused", remembered: "alert", pause: pauseLeft}},
		{"11: bị bỏ khi đang Nháp", new(owned("a", "draft", filterShape, nil)), false, false,
			plannedRule{exists: true, kind: ChangeDropped, before: "draft", after: "draft"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var (
				rules []PackageRule
				held  []heldRule
			)
			if tt.file {
				rules = append(rules, fileRule("a", filterShape))
			}
			if tt.held != nil {
				held = append(held, *tt.held)
			}
			if tt.full {
				n := contract.MaxRunningFilters
				if tt.held != nil && tt.held.running() && tt.held.shape.filter() {
					n-- // Luật của gói đang giữ chỗ còn lại.
				}
				held = append(held, others(n, filterShape)...)
			}
			got := planPackage(rules, held)
			list := got.dropped
			if tt.file {
				list = got.rules
				require.Empty(t, got.dropped)
			}
			require.Len(t, list, 1)
			require.Equal(t, planID("a"), list[0].rule.ID)
			require.Equal(t, "a", list[0].rule.Key)
			tt.want.rule = list[0].rule
			require.Equal(t, tt.want, list[0])
		})
	}

	t.Run("12: bị bỏ từ trước rồi SOC cho chạy lại", func(t *testing.T) {
		got := planPackage(nil, []heldRule{owned("a", "alert", filterShape, absent)})
		require.Empty(t, got.rules)
		require.Empty(t, got.dropped)
	})
	t.Run("13: bản nhân bản của SOC", func(t *testing.T) {
		got := planPackage(nil, []heldRule{owned("a", "alert", filterShape, func(h *heldRule) { h.ours, h.present = false, false })})
		require.Empty(t, got.dropped)
	})
}

// TestPlanPackageSharesSlots đi qua cách lấy chỗ ở 06.16 mục 21.3 với cả ba trần.
func TestPlanPackageSharesSlots(t *testing.T) {
	// after trả chế độ sau của từng luật trong tệp, theo thứ tự.
	after := func(p packagePlan) []string {
		out := make([]string, len(p.rules))
		for i, r := range p.rules {
			out[i] = r.after
		}
		return out
	}
	const filters, counts, frequents = contract.MaxRunningFilters, contract.MaxRunningCounts, contract.MaxFrequentCounts

	t.Run("luật mới lấy chỗ theo thứ tự trong gói", func(t *testing.T) {
		rules := make([]PackageRule, 200)
		for i := range rules {
			rules[i] = fileRule(fmt.Sprintf("r%d", i), filterShape)
		}
		got := planPackage(rules, others(filters-50, filterShape))
		for i, r := range got.rules {
			require.Equal(t, i >= 50, r.noSlot, "luật thứ %d", i+1)
		}
	})
	t.Run("hết chỗ luật lọc thì luật đếm đứng sau vẫn vào được", func(t *testing.T) {
		got := planPackage([]PackageRule{fileRule("loc", filterShape), fileRule("dem", countingShape), fileRule("day", frequentShape)},
			append(others(filters, filterShape), others(counts-1, countingShape)...))
		require.Equal(t, []string{"draft", "trial", "draft"}, after(got)) // Một chỗ đếm còn lại vào tay luật đứng trước.
	})
	t.Run("hết chỗ chạy dày thì luật đếm thưa vẫn vào được", func(t *testing.T) {
		got := planPackage([]PackageRule{fileRule("day", frequentShape), fileRule("thua", countingShape)}, others(frequents, frequentShape))
		require.Equal(t, []string{"draft", "trial"}, after(got))
	})
	t.Run("luật bị bỏ nhường chỗ ngay", func(t *testing.T) {
		held := append(others(filters-1, filterShape), owned("cu", "alert", filterShape, nil))
		require.Equal(t, []string{"trial", "draft"}, after(planPackage([]PackageRule{fileRule("m1", filterShape), fileRule("m2", filterShape)}, held)))
	})
	t.Run("luật SOC cho chạy lại sau khi bị bỏ vẫn chiếm chỗ", func(t *testing.T) {
		held := append(others(filters-1, filterShape), owned("cu", "alert", filterShape, func(h *heldRule) { h.present = false }))
		require.Equal(t, []string{"draft"}, after(planPackage([]PackageRule{fileRule("m1", filterShape)}, held)))
	})
	t.Run("đang chạy vượt trần thì coi như còn 0 chỗ", func(t *testing.T) {
		held := append(others(filters+20, filterShape), owned("cu", "alert", filterShape, nil))
		got := planPackage([]PackageRule{fileRule("cu", filterShape), fileRule("moi", filterShape)}, held)
		require.Equal(t, []string{"alert", "draft"}, after(got), "không tạm dừng luật nào để bù")
	})
	t.Run("lọc thành đếm trả chỗ lọc cho luật mới", func(t *testing.T) {
		held := append(others(filters-1, filterShape), owned("doi", "alert", filterShape, nil))
		require.Equal(t, []string{"trial", "alert"}, after(planPackage([]PackageRule{fileRule("moi", filterShape), fileRule("doi", countingShape)}, held)))
	})
	t.Run("đếm dày thành thưa trả chỗ chạy dày và giữ chỗ đếm", func(t *testing.T) {
		held := append(others(frequents-1, frequentShape), others(counts-frequents, countingShape)...)
		held = append(held, owned("doi", "alert", frequentShape, nil)) // Đủ 50 luật đếm, trong đó 10 chạy dày.
		require.Equal(t, []string{"alert", "draft"}, after(planPackage([]PackageRule{fileRule("doi", countingShape), fileRule("moi", frequentShape)}, held)))
	})
	t.Run("luật đang chạy xin chỗ trước luật mới đứng trước nó", func(t *testing.T) {
		held := append(others(counts-1, countingShape), owned("doi", "alert", filterShape, nil))
		require.Equal(t, []string{"draft", "alert"}, after(planPackage([]PackageRule{fileRule("moi", countingShape), fileRule("doi", countingShape)}, held)))
	})
	t.Run("đủ 50 luật đếm, R1 lọc thành đếm và R2 đếm thưa thành dày", func(t *testing.T) {
		rules := []PackageRule{fileRule("r1", countingShape), fileRule("r2", frequentShape)}
		held := append(others(counts-1, countingShape), owned("r1", "alert", filterShape, nil), owned("r2", "alert", countingShape, nil))
		require.Equal(t, []string{"paused", "alert"}, after(planPackage(rules, held)), "còn chỗ chạy dày")

		// Hết chỗ chạy dày: R2 được xét trước dù đứng sau, bị dừng nên trả một chỗ đếm cho R1.
		held = append(others(frequents, frequentShape), others(counts-1-frequents, countingShape)...)
		held = append(held, owned("r1", "alert", filterShape, nil), owned("r2", "alert", countingShape, nil))
		require.Equal(t, []string{"alert", "paused"}, after(planPackage(rules, held)), "hết chỗ chạy dày")
	})
	t.Run("luật bị bỏ xếp theo mã", func(t *testing.T) {
		got := planPackage(nil, []heldRule{owned("c", "draft", filterShape, nil), owned("a", "draft", filterShape, nil), owned("b", "draft", filterShape, nil)})
		require.Equal(t, []string{"a", "b", "c"}, []string{got.dropped[0].rule.Key, got.dropped[1].rule.Key, got.dropped[2].rule.Key})
	})
}
