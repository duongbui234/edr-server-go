package detectionengine_test

// Kiểm việc lên phiên bản mới của một gói luật trên PostgreSQL thật (06.16 mục 21.2, 21.3 và 22; các ca G8, G9 và G12
// của mục 28). Người vận hành đổi chế độ qua gRPC như ở trang Luật; gói được áp dụng thẳng bằng ledger.

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// Viết ngắn ba chế độ mà SOC bấm ở trang Luật.
const (
	socAlert  = dev1.RuleMode_RULE_MODE_ALERT
	socTrial  = dev1.RuleMode_RULE_MODE_TRIAL
	socPaused = dev1.RuleMode_RULE_MODE_PAUSED
)

// ruleID trả ID của luật key trong gói packName: ID giống nhau qua mọi phiên bản.
func ruleID(key string) uuid.UUID { return packRule(key, "").ID }

// countRule là packRule thành luật đếm, cửa sổ 5 phút, chạy mỗi every giây. every dưới 60 là luật đếm chạy dày.
func countRule(key, note string, every uint32) ledger.PackageRule {
	r := packRule(key, note)
	r.Content.EverySeconds, r.Content.WindowSeconds = every, 300
	return r
}

// socSets đổi chế độ luật id như SOC Analyst bấm ở trang Luật, với change_seq đang thấy.
func (l *lab) socSets(t *testing.T, api *rulesAPI, id uuid.UUID, mode dev1.RuleMode) {
	t.Helper()
	seq := l.number(t, `SELECT change_seq FROM rule WHERE rule_id = $1`, id)
	_, err := api.setMode(t, analyst(), &dev1.Rule{RuleId: id.String(), ChangeSeq: int64(seq)}, mode)
	require.NoError(t, err)
}

// state trả "chế độ, còn trong gói hay không, lý do hệ thống tạm dừng" của luật id, để so một lần ba thứ.
func (l *lab) state(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var out string
	require.NoError(t, l.admin.QueryRowContext(t.Context(), `SELECT concat_ws(' ', mode, CASE WHEN package_present THEN 'trong-goi' ELSE 'ngoai-goi' END,
		CASE WHEN mode = 'paused' AND package_pause_seq = change_seq THEN package_pause END) FROM rule WHERE rule_id = $1`, id).Scan(&out))
	return out
}

// gap trả các khoảng trống của luật id dạng "trạng thái lý do từ→tới", giờ tính bằng số giờ sau mark.
func (l *lab) gap(t *testing.T, id uuid.UUID) []string {
	t.Helper()
	var out []string
	for _, g := range l.tasks(t, id, "gap") {
		out = append(out, fmt.Sprintf("%s %s %v→%v", g.State, g.Reason, g.From.Sub(mark).Hours(), g.To.Sub(mark).Hours()))
	}
	return out
}

// at đặt mốc an toàn của kho là mark cộng hours giờ.
func (l *lab) at(hours int) { l.safeAt(mark.Add(time.Duration(hours) * time.Hour)) }

// TestUpgradeFollowsTheModeTable là ca G8: lên phiên bản có luật giữ nguyên, đổi, bỏ và thêm, khi SOC đã Bật, Tạm dừng
// và cho luật bị bỏ chạy lại; rồi luật bị bỏ trở lại. Luật có sẵn giữ chế độ (Q8), luật không đổi nội dung thì không bị
// đụng (Đ4).
func TestUpgradeFollowsTheModeTable(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	api := serveRules(t, l)
	v1 := func(key string) ledger.PackageRule { return packRule(key, "Bản đầu.") }
	v2 := func(key string) ledger.PackageRule { return packRule(key, "Bản sau.") }

	l.at(1)
	l.install(t, newPack([3]uint32{3, 0, 0}, v1("giu"), v1("doi"), v1("soc-dung-doi"), v1("soc-dung-bo"), v1("bo-chay-lai"), v1("bo-dung-lai"), v1("ve-lai")))
	l.socSets(t, api, ruleID("giu"), socAlert)
	l.socSets(t, api, ruleID("doi"), socAlert)
	l.socSets(t, api, ruleID("soc-dung-doi"), socPaused)
	l.socSets(t, api, ruleID("soc-dung-bo"), socPaused)
	seq := func(key string) int {
		return l.number(t, `SELECT change_seq FROM rule WHERE rule_id = $1`, ruleID(key))
	}
	kept := seq("giu")

	l.at(2)
	seen := l.install(t, newPack([3]uint32{3, 1, 0}, v1("giu"), v2("doi"), v2("soc-dung-doi"), v1("them")))
	// change viết gọn một dòng của bản xem trước.
	change := func(kind, key, before, after, remembered string) ledger.PackageChange {
		return ledger.PackageChange{Kind: kind, Key: key, ID: ruleID(key), Name: "Luật " + key, Before: before, After: after, Remembered: remembered}
	}
	require.Equal(t, []ledger.PackageChange{
		change(ledger.ChangeChanged, "doi", "alert", "alert", ""),
		change(ledger.ChangeChanged, "soc-dung-doi", "paused", "paused", "trial"),
		change(ledger.ChangeAdded, "them", "", "trial", ""),
		change(ledger.ChangeDropped, "bo-chay-lai", "trial", "paused", ""),
		change(ledger.ChangeDropped, "bo-dung-lai", "trial", "paused", ""),
		change(ledger.ChangeDropped, "soc-dung-bo", "paused", "paused", "trial"),
		change(ledger.ChangeDropped, "ve-lai", "trial", "paused", ""),
	}, seen.Changes)
	require.Equal(t, uint32(1), seen.Unchanged)
	require.Equal(t, kept, seq("giu"), "lượt đang quét của luật không đổi vẫn ghi được")
	require.Equal(t, "alert trong-goi", l.state(t, ruleID("doi")))
	require.Equal(t, "paused trong-goi", l.state(t, ruleID("soc-dung-doi")), "luật SOC tạm dừng vẫn tạm dừng, dù đổi nội dung")
	require.Equal(t, 2, l.number(t, `SELECT version FROM rule WHERE rule_id = $1`, ruleID("soc-dung-doi")))
	require.Equal(t, "paused ngoai-goi left", l.state(t, ruleID("ve-lai")))
	require.Equal(t, "paused ngoai-goi", l.state(t, ruleID("soc-dung-bo")), "SOC đã tạm dừng từ trước nên không phải do gói")
	for _, key := range []string{"giu", "doi"} {
		require.Equal(t, mark.Add(time.Hour), l.live(t, ruleID(key)).From, "%s: mốc đứng yên nên không hở đoạn nào", key)
		require.Empty(t, l.gap(t, ruleID(key)), key)
	}

	// SOC cho hai luật bị bỏ chạy lại; một luật trong đó lại bị SOC tạm dừng.
	l.socSets(t, api, ruleID("bo-chay-lai"), socAlert)
	l.socSets(t, api, ruleID("bo-dung-lai"), socTrial)
	l.socSets(t, api, ruleID("bo-dung-lai"), socPaused)
	rerun := seq("bo-chay-lai")

	l.at(3)
	seen = l.install(t, newPack([3]uint32{3, 2, 0}, v1("giu"), v2("doi"), v2("soc-dung-doi"), v1("them"), v1("soc-dung-bo"), v1("bo-dung-lai"), v1("ve-lai")))
	back := change(ledger.ChangeAdded, "ve-lai", "paused", "trial", "trial")
	back.RestSkipped = true
	require.Equal(t, []ledger.PackageChange{
		change(ledger.ChangeAdded, "soc-dung-bo", "paused", "paused", "trial"),
		change(ledger.ChangeAdded, "bo-dung-lai", "paused", "paused", "trial"),
		back,
	}, seen.Changes)
	require.Equal(t, uint32(4), seen.Unchanged)
	// Luật bị bỏ mà SOC đã cho chạy lại: bản mới vẫn không có nó thì không đụng tới (mục 21.2 dòng 12).
	require.Equal(t, "alert ngoai-goi", l.state(t, ruleID("bo-chay-lai")))
	require.Equal(t, rerun, seq("bo-chay-lai"))
	require.Equal(t, "active", l.live(t, ruleID("bo-chay-lai")).State)
	require.Equal(t, "paused trong-goi", l.state(t, ruleID("soc-dung-bo")))
	require.Equal(t, "paused trong-goi", l.state(t, ruleID("bo-dung-lai")), "SOC tạm dừng sau cùng thì vẫn Tạm dừng khi luật trở lại")
	require.Equal(t, "trial trong-goi", l.state(t, ruleID("ve-lai")))
	// Không lượt quét nào chạy trong bài, nên mốc còn ở lúc luật vào chạy (giờ 1) và đoạn đã nghỉ tính từ đó.
	require.Equal(t, []string{"skipped paused 1→3"}, l.gap(t, ruleID("ve-lai")), "đoạn nằm ngoài gói ghi là đã bỏ qua")
	require.Equal(t, mark.Add(3*time.Hour), l.live(t, ruleID("ve-lai")).From)
	require.Equal(t, kept, seq("giu"), "hai lần lên phiên bản không đụng luật không đổi")
}

// TestDroppedAndReturningRulesUnderFullCaps là ca G9: luật bị bỏ rồi trở lại, hay đổi loại, khi hết chỗ và khi còn chỗ.
// Bản xem trước luôn nêu tên luật thiếu chỗ.
func TestDroppedAndReturningRulesUnderFullCaps(t *testing.T) {
	t.Parallel()
	a := func() ledger.PackageRule { return packRule("a", "Bản đầu.") }
	b := func() ledger.PackageRule { return packRule("b", "Bản đầu.") } // Luật ở lại, vì gói phải có ít nhất một luật.
	// noSlot trả các mã luật mà bản xem trước báo thiếu chỗ.
	noSlot := func(seen ledger.PackagePreview) []string {
		out := []string{}
		for _, c := range seen.Changes {
			if c.NoSlot {
				out = append(out, c.Key)
			}
		}
		return out
	}
	// full cho các luật SOC chiếm thêm chỗ tới đủ n luật lọc (window 0) hay n luật đếm chạy thưa, và trả ID của chúng.
	full := func(t *testing.T, l *lab, n, window int) []uuid.UUID {
		t.Helper()
		var ids []uuid.UUID
		running := func() int {
			return l.number(t, `SELECT count(*) FROM rule r JOIN rule_version v USING (rule_id, version)
				WHERE r.mode IN ('trial', 'alert') AND (v.window_seconds > 0) = ($1::integer > 0)`, window)
		}
		for running() < n {
			ids = append(ids, l.rule(t, spec{window: window, every: 60}))
		}
		return ids
	}

	// Đ2: luật Nháp bị bỏ, rồi trở lại khi hết chỗ và khi còn chỗ.
	t.Run("luật Nháp bị bỏ rồi trở lại", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, limits)
		l.trust(t, rulesKey)
		api := serveRules(t, l)
		soc := full(t, l, 200, 0)
		require.Equal(t, []string{"a", "b"}, noSlot(l.install(t, newPack([3]uint32{3, 0, 0}, a(), b()))))
		l.install(t, newPack([3]uint32{3, 1, 0}, b()))
		require.Equal(t, "draft ngoai-goi", l.state(t, ruleID("a")))
		require.Equal(t, []string{"a"}, noSlot(l.install(t, newPack([3]uint32{3, 2, 0}, a(), b()))))
		require.Equal(t, "draft trong-goi", l.state(t, ruleID("a")))
		l.install(t, newPack([3]uint32{3, 3, 0}, b()))
		l.socSets(t, api, soc[0], socPaused)
		require.Empty(t, noSlot(l.install(t, newPack([3]uint32{3, 4, 0}, a(), b()))))
		require.Equal(t, "trial trong-goi", l.state(t, ruleID("a")))
		require.Equal(t, "draft trong-goi", l.state(t, ruleID("b")), "luật Nháp ở cả hai bản thì giữ Nháp")
	})

	// Đ3: luật đang Bật đổi sang loại khác khi loại mới hết chỗ, rồi có chỗ.
	t.Run("đổi loại khi hết chỗ rồi có chỗ", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, limits)
		l.trust(t, rulesKey)
		api := serveRules(t, l)
		l.at(1)
		l.install(t, newPack([3]uint32{3, 0, 0}, a()))
		l.socSets(t, api, ruleID("a"), socAlert)
		soc := full(t, l, 50, 300)

		l.at(2)
		seen := l.install(t, newPack([3]uint32{3, 1, 0}, countRule("a", "Thành luật đếm.", 60)))
		require.Equal(t, []ledger.PackageChange{{Kind: ledger.ChangeChanged, Key: "a", ID: ruleID("a"), Name: "Luật a", Counting: true,
			Before: "alert", After: "paused", NoSlot: true}}, seen.Changes)
		require.Equal(t, "paused trong-goi no_slot", l.state(t, ruleID("a")))
		require.Equal(t, mark.Add(time.Hour), l.live(t, ruleID("a")).From)

		l.socSets(t, api, soc[0], socPaused)
		l.at(3)
		seen = l.install(t, newPack([3]uint32{3, 2, 0}, countRule("a", "Thành luật đếm.", 60)))
		require.Empty(t, noSlot(seen))
		require.Equal(t, "alert trong-goi", l.state(t, ruleID("a")), "về đúng chế độ trước khi bị dừng")
		require.Equal(t, []string{"waiting paused 1→3"}, l.gap(t, ruleID("a")), "đoạn đã nghỉ chờ người quyết")
	})

	// Luật từng Bật của gói đã bỏ nó (gỡ gói cũng để luật ở trạng thái này, mục 23), nhập lại khi hết chỗ rồi có chỗ.
	t.Run("luật từng Bật bị bỏ rồi trở lại", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, limits)
		l.trust(t, rulesKey)
		api := serveRules(t, l)
		l.at(1)
		l.install(t, newPack([3]uint32{3, 0, 0}, a(), b()))
		l.socSets(t, api, ruleID("a"), socAlert)
		l.at(2)
		l.install(t, newPack([3]uint32{3, 1, 0}, b()))
		soc := full(t, l, 200, 0)

		l.at(3)
		require.Equal(t, []string{"a"}, noSlot(l.install(t, newPack([3]uint32{3, 2, 0}, a(), b()))))
		require.Equal(t, "paused trong-goi left", l.state(t, ruleID("a")), "giữ lý do left, nên lần có chỗ vẫn vào Chạy thử")
		l.socSets(t, api, soc[0], socPaused)
		l.at(4)
		seen := l.install(t, newPack([3]uint32{3, 3, 0}, a(), b()))
		require.Empty(t, noSlot(seen))
		require.Equal(t, "trial trong-goi", l.state(t, ruleID("a")))
		require.Equal(t, []string{"skipped paused 1→4"}, l.gap(t, ruleID("a")), "mốc còn ở giờ 1 vì bài không chạy lượt quét nào")
	})

	// Luật hết chỗ, rồi bị bỏ, rồi trở lại: cả đoạn từ lúc hết chỗ ghi là đã bỏ qua.
	t.Run("hết chỗ rồi bị bỏ rồi trở lại", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, limits)
		l.trust(t, rulesKey)
		api := serveRules(t, l)
		l.at(1)
		l.install(t, newPack([3]uint32{3, 0, 0}, a(), b()))
		l.socSets(t, api, ruleID("a"), socAlert)
		soc := full(t, l, 50, 300)
		counting := countRule("a", "Thành luật đếm.", 60)
		l.at(2)
		require.Equal(t, []string{"a"}, noSlot(l.install(t, newPack([3]uint32{3, 1, 0}, counting, b()))))
		l.at(3)
		l.install(t, newPack([3]uint32{3, 2, 0}, b()))
		require.Equal(t, "paused ngoai-goi left", l.state(t, ruleID("a")))
		l.socSets(t, api, soc[0], socPaused)
		l.at(4)
		l.install(t, newPack([3]uint32{3, 3, 0}, counting, b()))
		require.Equal(t, "trial trong-goi", l.state(t, ruleID("a")))
		require.Equal(t, []string{"skipped paused 1→4"}, l.gap(t, ruleID("a")))
	})
}

// TestUpgradeAtFullCapsKeepsRunningRules: cả ba trần đã đầy thì luật đang chạy lên phiên bản mới cùng loại vẫn chạy, không
// luật nào bị chặn (mục 21.2 dòng 3).
func TestUpgradeAtFullCapsKeepsRunningRules(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	pack := func(v [3]uint32, note string) pack {
		return newPack(v, packRule("loc", note), countRule("dem-thua", note, 60), countRule("dem-day", note, 5))
	}
	l.install(t, pack([3]uint32{3, 0, 0}, "Bản đầu."))
	for range 199 {
		l.rule(t, spec{})
	}
	for range 40 {
		l.rule(t, spec{window: 300, every: 60})
	}
	for range 9 {
		l.rule(t, spec{window: 300, every: 5})
	}

	seen := l.install(t, pack([3]uint32{3, 1, 0}, "Bản sau."))
	require.Len(t, seen.Changes, 3)
	for _, c := range seen.Changes {
		require.False(t, c.NoSlot, c.Key)
		require.Equal(t, "trial", c.After, c.Key)
	}
	require.Equal(t, map[string]string{"loc": "trial", "dem-thua": "trial", "dem-day": "trial"}, l.modes(t))
}

// TestDroppedRuleStillOpensFromItsAlerts: luật bị bỏ khỏi gói không bị xoá, nên liên kết từ cảnh báo cũ vẫn mở được nó,
// đủ các phiên bản (mục 21.2).
func TestDroppedRuleStillOpensFromItsAlerts(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	api := serveRules(t, l)
	l.install(t, newPack([3]uint32{3, 0, 0}, packRule("bo", "Bản đầu."), packRule("giu", "Bản đầu.")))
	l.install(t, newPack([3]uint32{3, 1, 0}, packRule("bo", "Bản sau."), packRule("giu", "Bản đầu.")))
	l.install(t, newPack([3]uint32{3, 2, 0}, packRule("giu", "Bản đầu.")))

	got, err := api.client.GetRule(t.Context(), &dev1.GetRuleRequest{Actor: actor(), RuleId: ruleID("bo").String()})
	require.NoError(t, err)
	require.Equal(t, dev1.RuleMode_RULE_MODE_PAUSED, got.GetRule().GetMode())
	require.Equal(t, "Luật bo", got.GetRule().GetContent().GetName())
	require.Len(t, got.GetVersions(), 2)
}

// TestForgedOrBlockedPackageDoesNotBlockTheRealOne là ca G12: gói giả 999999.0.0 đã áp dụng rồi khoá của nó bị gỡ thì bản
// thật số nhỏ hơn vẫn áp dụng được. Bản mới hơn bị từ chối không đụng tới bản đang dùng. Luật đã áp dụng vẫn chạy sau khi
// khoá ký bị gỡ, và trang Gói luật ghi khoá đã gỡ. Gói đang chờ mà khoá bị gỡ rồi được ký thêm khoá khác thử ở
// TestRemovingLastKeyBlocksPendingPackage.
func TestForgedOrBlockedPackageDoesNotBlockTheRealOne(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	l.at(1)
	forged := newPack([3]uint32{999999, 0, 0}, packRule("a", "Gói giả."))
	l.install(t, forged)

	// Khoá của gói giả bị gỡ; khoá thật là otherKey.
	l.trust(t, otherKey)
	held, err := l.Packages(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)
	require.Equal(t, ledger.BlockKeyRemoved, held[0].Blocked)
	require.Equal(t, "applied", held[0].State)
	require.Equal(t, uint32(1), held[0].Running, "luật đã áp dụng vẫn chạy")
	require.Equal(t, "trial trong-goi", l.state(t, ruleID("a")))
	l.horizon = eventread.Horizon{Safe: mark.Add(2 * time.Hour), StoreNow: mark.Add(2 * time.Hour), ShortestRetention: 30 * 24 * time.Hour, LongestRetention: 90 * 24 * time.Hour}
	l.step(t, ledger.Filters) // Vẫn nhận việc và ghi kết quả quét.

	genuine := newPack([3]uint32{3, 1, 0}, packRule("a", "Bản thật."))
	genuine.ref.KeyIDs = []string{otherKey}
	got, err := l.SyncPackages(t.Context(), []ledger.PackageRef{genuine.ref, forged.ref}, []string{otherKey})
	require.NoError(t, err)
	states := map[uuid.UUID]string{}
	for _, s := range got {
		states[s.ID] = s.State
	}
	require.Equal(t, map[uuid.UUID]string{genuine.ref.ID: ledger.PackageNeeded, forged.ref.ID: "applied"}, states)
	seen := l.install(t, genuine)
	require.Equal(t, "999999.0.0", seen.Replaces)

	// Bản mới hơn bị từ chối: bản đang dùng vẫn là đang dùng.
	bad := newPack([3]uint32{3, 2, 0}, packRule("a", "Bản hỏng."))
	bad.ref.KeyIDs = []string{otherKey}
	refused, err := l.PutPackage(t.Context(), bad.content(1))
	require.NoError(t, err)
	require.Equal(t, "rejected", refused.State)
	got, err = l.SyncPackages(t.Context(), []ledger.PackageRef{genuine.ref}, []string{otherKey})
	require.NoError(t, err)
	require.Equal(t, "applied", got[0].State)
	require.Equal(t, map[string]string{"a": "trial"}, l.modes(t))
}
