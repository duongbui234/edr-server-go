package detectionengine_test

// Kiểm hai quyết định của đợt 2 (người dùng, 23/12/2026): khoảng trống sinh ra lúc luật
// đang Bật chỉ được quét khi luật đang Bật (06.16 mục 7), và số đếm chỉ tính nhóm Máy
// người xem được thấy (mục 11).

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
)

// limitedTo là một SOC Analyst chỉ được xem nhóm group.
func limitedTo(group uuid.UUID) *am.AdminActor {
	who := analyst()
	who.AllGroups, who.GroupIds = false, []string{group.String()}
	return who
}

// noBackfill đòi làn quét bù không có việc nào để làm.
func (l *lab) noBackfill(t *testing.T, why string) {
	t.Helper()
	l.due(t)
	lot, err := l.Claim(t.Context(), ledger.Backfill)
	require.NoError(t, err)
	require.Nil(t, lot, why)
}

// switchTo đổi chế độ luật id qua API, như người trực bấm nút ở trang luật.
func (a *rulesAPI) switchTo(t *testing.T, id uuid.UUID, mode dev1.RuleMode) *dev1.Rule {
	t.Helper()
	rule, err := a.setMode(t, analyst(), a.detail(t, id.String()).GetRule(), mode)
	require.NoError(t, err)
	return rule
}

// TestGapOfAnAlertingRuleIsNotScannedInTrial: luật đang Bật lỗi và để lại khoảng trống,
// người trực chuyển nó sang Chạy thử để sửa. Đoạn đó không được quét lúc Chạy thử, vì
// quét lúc này thì không sinh cảnh báo và đoạn thành "Đã quét". Phần bỏ qua trong lúc Chạy
// thử là khoảng riêng và được quét ngay như trước.
func TestGapOfAnAlertingRuleIsNotScannedInTrial(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	id := l.rule(t, spec{})
	l.safeAt(mark.Add(5 * time.Minute))
	for range 10 {
		l.fail(t, ledger.Filters, broken) // Lần thứ 10 bỏ lát và ghi khoảng trống.
	}
	gaps := api.gapsOf(t, id.String())
	require.Len(t, gaps, 1)
	require.True(t, gaps[0].GetAlertOnly())

	api.switchTo(t, id, dev1.RuleMode_RULE_MODE_TRIAL)

	l.noBackfill(t, "đoạn của lúc Bật chờ luật Bật lại")
	require.Equal(t, "active", api.gapsOf(t, id.String())[0].GetState())
	require.Equal(t, uint32(1), api.health(t, id.String()).GetOpenGaps(), "vẫn tính là chưa quét")

	l.safeAt(mark.Add(10 * time.Minute))
	l.fail(t, ledger.Filters, broken) // Vẫn lỗi trong lúc Chạy thử.
	gaps = api.gapsOf(t, id.String())
	require.Len(t, gaps, 2, "phần của lúc Chạy thử không nối vào phần của lúc Bật")
	require.NotEqual(t, gaps[0].GetAlertOnly(), gaps[1].GetAlertOnly())
	l.finishBackfill(t, hits("KT-01", 10, 13)...)
	require.Zero(t, l.sent(t, id), "lúc Chạy thử không sinh cảnh báo")
	require.Equal(t, uint32(1), api.health(t, id.String()).GetOpenGaps(), "chỉ đoạn của lúc Chạy thử được quét")

	api.switchTo(t, id, dev1.RuleMode_RULE_MODE_ALERT)
	l.finishBackfill(t, hits("KT-01", 10, 13)...)
	l.passCooldown(t)

	require.Equal(t, 3, l.sent(t, id), "đoạn được quét lúc Bật nên có cảnh báo")
	require.Zero(t, api.health(t, id.String()).GetOpenGaps())
}

// TestPausedGapKeepsTheModeItWasPausedFrom: đoạn tạm dừng thuộc về chế độ trước khi dừng,
// kể cả khi người trực chạy lại ở chế độ khác rồi mới quyết quét bù.
func TestPausedGapKeepsTheModeItWasPausedFrom(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	switched := mark.Add(time.Hour)
	rule := api.running(t, l, switched)
	id := uuid.MustParse(rule.GetRuleId())
	api.switchTo(t, id, dev1.RuleMode_RULE_MODE_PAUSED)
	l.safeAt(switched.Add(3 * time.Hour))
	api.switchTo(t, id, dev1.RuleMode_RULE_MODE_TRIAL)

	gaps := api.gapsOf(t, rule.GetRuleId())
	require.Len(t, gaps, 1)
	require.True(t, gaps[0].GetAlertOnly())
	got, err := api.resolve(t, analyst(), gaps[0].GetScanId(), true, "")
	require.NoError(t, err)
	require.Equal(t, "active", got.GetState())
	l.noBackfill(t, "quyết quét bù rồi vẫn chờ luật Bật")

	api.switchTo(t, id, dev1.RuleMode_RULE_MODE_ALERT)
	l.finishBackfill(t, hits("KT-01", 3601, 3604)...)
	require.Equal(t, "done", api.gapsOf(t, rule.GetRuleId())[0].GetState())
}

// TestRescanWaitsOnlyWhenAskedWhileAlerting: yêu cầu quét lại lúc Chạy thử thì quét ngay
// lúc Chạy thử; yêu cầu lúc Bật thì chờ nếu luật bị chuyển sang Chạy thử trước khi quét.
func TestRescanWaitsOnlyWhenAskedWhileAlerting(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	switched := mark.Add(time.Hour)
	rule := api.running(t, l, switched)
	id := uuid.MustParse(rule.GetRuleId())
	l.safeAt(switched.Add(time.Hour))
	l.step(t, ledger.Filters)

	asked, err := api.rescan(t, analyst(), rule.GetRuleId(), switched, switched.Add(time.Minute))
	require.NoError(t, err)
	require.True(t, asked.GetAlertOnly())
	api.switchTo(t, id, dev1.RuleMode_RULE_MODE_TRIAL)
	l.noBackfill(t, "yêu cầu lúc Bật chờ luật Bật")

	asked, err = api.rescan(t, analyst(), rule.GetRuleId(), switched, switched.Add(time.Minute))
	require.NoError(t, err)
	require.False(t, asked.GetAlertOnly())
	l.claim(t, ledger.Backfill) // Yêu cầu lúc Chạy thử được nhận ngay.
}

// TestCountsStayInTheViewersGroups: người chỉ được xem một số nhóm chỉ thấy số đếm của các
// nhóm đó, ở "Khớp hôm nay" và ở lượt chạy thử. Không thì họ đoán được sự kiện của nhóm
// khác bằng cách thử một truy vấn hẹp rồi đọc số.
func TestCountsStayInTheViewersGroups(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	id := l.rule(t, spec{})
	l.safeAt(mark.Add(48 * time.Hour))
	other := hit("b", 2)
	other.GroupID, other.AgentID = groupB, agentID(2)
	l.step(t, ledger.Filters, hit("a", 1), other, hit("a", 3))
	scan := api.preview(t, analyst(), ruleOf(id), 1)
	l.previewStep(t, hit("a", 1), other, hit("a", 3))
	l.finishPreviews(t)

	today := func(who *am.AdminActor) uint64 {
		resp, err := api.client.GetRule(t.Context(), &dev1.GetRuleRequest{Actor: who, RuleId: id.String()})
		require.NoError(t, err)
		listed, err := api.client.ListRules(t.Context(), &dev1.ListRulesRequest{Actor: who})
		require.NoError(t, err)
		require.Len(t, listed.GetRules(), 1)
		require.Equal(t, resp.GetRule().GetMatchesToday(), listed.GetRules()[0].GetMatchesToday())
		return resp.GetRule().GetMatchesToday()
	}
	preview := func(who *am.AdminActor) *dev1.Scan {
		resp, err := api.client.ListScans(t.Context(), &dev1.ListScansRequest{Actor: who, RuleId: id.String()})
		require.NoError(t, err)
		for _, s := range resp.GetScans() {
			if s.GetScanId() == scan {
				return s
			}
		}
		require.FailNow(t, "không thấy lượt thử")
		return nil
	}

	require.Equal(t, uint64(3), today(analyst()))
	require.Equal(t, uint64(1), today(limitedTo(groupB)))
	require.Zero(t, today(limitedTo(uuid.New())), "không có nhóm nào khớp")

	all := preview(analyst())
	require.Equal(t, []uint64{3, 2}, []uint64{all.GetMatches(), all.GetAlerts()})
	require.False(t, all.GetScoped())
	limited := preview(limitedTo(groupB))
	require.Equal(t, []uint64{1, 1}, []uint64{limited.GetMatches(), limited.GetAlerts()})
	require.True(t, limited.GetScoped())
	require.False(t, limited.GetCountsHidden())

	// Phản hồi của một lần ghi cũng không lộ số của nhóm khác.
	changed, err := api.setMode(t, limitedTo(groupB), api.detail(t, id.String()).GetRule(), dev1.RuleMode_RULE_MODE_TRIAL)
	require.NoError(t, err)
	require.Zero(t, changed.GetMatchesToday(), "sổ Chạy thử chưa có gì")

	// Sổ của lượt thử bị dọn dần (sự kiện hết hạn lưu, hoặc sau 7 ngày). Thiếu dù một dòng thì
	// số đếm lại theo nhóm thấp hơn thật, nên nói là ẩn thay vì trả số thiếu hay số 0.
	gone := `DELETE FROM rule_match WHERE ctid IN (SELECT ctid FROM rule_match WHERE scope = $1 AND group_id <> $2 LIMIT $3)`
	for _, purged := range []int{1, 100} { // Mất một dòng của nhóm khác, rồi mất gần hết.
		l.exec(t, gone, "preview:"+scan, groupB, purged)
		limited = preview(limitedTo(groupB))
		require.True(t, limited.GetCountsHidden())
		require.Zero(t, limited.GetMatches())
		require.Zero(t, limited.GetAlerts())
	}
	require.Equal(t, uint64(3), preview(analyst()).GetMatches(), "người xem mọi nhóm vẫn thấy số đã lưu")
}
