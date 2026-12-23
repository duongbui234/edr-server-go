package detectionengine_test

// Kiểm chạy thử trên dữ liệu cũ (06.16 mục 3.2, 5, 10) qua cổng gRPC mà API Gateway
// gọi, trên PostgreSQL thật. Kết quả đọc kho do test đóng vai vòng chạy thử: nhận
// việc rồi ghi như bộ lập lịch.

import (
	"context"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// preview gọi StartPreview như console: người who thử phiên bản đang chạy của luật
// trên days ngày dữ liệu cũ. Trả ID lượt thử.
func (a *rulesAPI) preview(t *testing.T, who *am.AdminActor, rule *dev1.Rule, days uint32) string {
	t.Helper()
	resp, err := a.client.StartPreview(t.Context(), &dev1.StartPreviewRequest{
		Actor:  who,              // Ai chạy.
		RuleId: rule.GetRuleId(), // Luật nào.
		Days:   days,             // Bao nhiêu ngày.
	})
	require.NoError(t, err)
	return resp.GetScanId()
}

// scan đọc lại một việc quét của luật bằng ListScans.
func (a *rulesAPI) scan(t *testing.T, rule *dev1.Rule, id string) *dev1.Scan {
	t.Helper()
	resp, err := a.client.ListScans(t.Context(), &dev1.ListScansRequest{Actor: actor(), RuleId: rule.GetRuleId()})
	require.NoError(t, err)
	for _, s := range resp.GetScans() {
		if s.GetScanId() == id {
			return s
		}
	}
	require.FailNow(t, "không thấy việc quét", id)
	return nil
}

// finishPreviews đóng vai goroutine chạy thử tới khi hết việc: mỗi lượt nhận một
// lát và ghi là không có gì khớp. Quá 100 lượt nghĩa là lượt thử không chịu xong.
func (l *lab) finishPreviews(t *testing.T) {
	t.Helper()
	for range 100 {
		l.due(t)
		lot, err := l.Claim(t.Context(), ledger.Previews)
		require.NoError(t, err)
		if lot == nil {
			return
		}
		require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), l.slice(t, lot), eventread.Result{}))
	}
	require.FailNow(t, "lượt chạy thử không xong sau 100 lát")
}

// TestPreviewWithoutAnyMatchCountsAsTrialled: chạy thử một luật Nháp trên dữ liệu cũ.
// Không khớp gì vẫn tính là đã thử, nên lần bật sau không hỏi xác nhận (06.16 mục 13,
// ca "Bật luật"), và không có cảnh báo nào.
func TestPreviewWithoutAnyMatchCountsAsTrialled(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	now := mark.Add(48 * time.Hour) // Mốc an toàn lúc người dùng bấm chạy thử.
	l.safeAt(now)

	id := api.preview(t, analyst(), draft, 1)
	l.finishPreviews(t)

	got := api.scan(t, draft, id)
	require.Equal(t, "preview", got.GetKind())
	require.Equal(t, "done", got.GetState())
	require.Equal(t, uint32(1), got.GetRuleVersion())
	require.Equal(t, now.Add(-24*time.Hour), got.GetRangeFrom().AsTime())
	require.Equal(t, now, got.GetTo().AsTime())
	require.Equal(t, now, got.GetFrom().AsTime(), "đã quét hết khoảng")
	require.Zero(t, got.GetMatches())
	require.Zero(t, got.GetAlerts())
	require.False(t, got.GetPartial())

	_, err := api.setMode(t, analyst(), draft, dev1.RuleMode_RULE_MODE_ALERT)

	require.NoError(t, err, "đã thử rồi thì bật không hỏi xác nhận")
	require.Zero(t, l.number(t, `SELECT count(*) FROM alert_group`))
	require.Zero(t, l.number(t, `SELECT count(*) FROM alert_outbox`))
	require.Equal(t, []string{"rule.create success", "rule.preview success", "rule.enable success"}, l.auditTrail(t))
	require.NotEqual(t, uuid.Nil, uuid.MustParse(id))
}

// previewStep đóng vai một lượt của goroutine chạy thử: nhận lát kế tiếp và ghi
// matches là kết quả đọc được. Trả lát đó.
func (l *lab) previewStep(t *testing.T, matches ...eventread.Match) eventread.Slice {
	t.Helper()
	return l.step(t, ledger.Previews, matches...)
}

// ruleOf trả đúng phần của luật l.rule mà các lời gọi API cần.
func ruleOf(id uuid.UUID) *dev1.Rule { return &dev1.Rule{RuleId: id.String(), ChangeSeq: 1} }

// TestPreviewCountsMatchesAndPredictedAlerts: lượt thử cho biết luật khớp bao nhiêu
// lần và sẽ báo bao nhiêu cảnh báo, mà không tạo cảnh báo nào, kể cả khi luật đang Bật.
// Mọi số đo của luật đang chạy giữ nguyên.
func TestPreviewCountsMatchesAndPredictedAlerts(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	rule := l.rule(t, spec{}) // Đang Bật cảnh báo, mốc ở mark.
	l.safeAt(mark.Add(48 * time.Hour))
	id := api.preview(t, analyst(), ruleOf(rule), 1)

	// Cửa sổ gộp mặc định bắt đầu 20:00 UTC, tức 11 giờ sau mark: thực thể "a" có hai
	// cửa sổ, thực thể "b" có một.
	const nextDay = 12 * 60 * 60
	l.previewStep(t, hit("a", 1), hit("a", 2), hit("a", 3), hit("b", 4), hit("a", nextDay))
	require.Equal(t, uint64(3), api.scan(t, ruleOf(rule), id).GetAlerts(),
		"gộp theo giờ của từng sự kiện, như luật đang chạy, dù cả hai cửa sổ nằm trong một lát")
	// Lát sau: một sự kiện mới của cảnh báo đã đếm, và một sự kiện câu đếm trả lại.
	l.previewStep(t, hit("a", 5), hit("a", 1))

	got := api.scan(t, ruleOf(rule), id)
	require.Equal(t, "active", got.GetState())
	require.Equal(t, uint64(6), got.GetMatches(), "sự kiện trả lại không đếm lần hai")
	require.Equal(t, uint64(3), got.GetAlerts())
	require.False(t, got.GetPartial())

	l.finishPreviews(t)

	require.Equal(t, "done", api.scan(t, ruleOf(rule), id).GetState())
	require.Equal(t, 6, l.number(t, `SELECT count(*) FROM rule_match WHERE scope = 'preview:' || $1`, id))
	require.Zero(t, l.number(t, `SELECT count(*) FROM alert_group`), "không tạo cảnh báo thật")
	require.Zero(t, l.number(t, `SELECT count(*) FROM alert_outbox`))
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule_day`), "không ăn vào trần ngày của luật")
	require.Zero(t, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'gap'`), "không sinh khoảng trống")
	require.Equal(t, mark, l.live(t, rule).From, "mốc của luật đang chạy giữ nguyên")
	require.Zero(t, api.only(t).GetMatchesToday())
	// ID cảnh báo dự kiến không trùng ID cảnh báo thật của cùng luật, thực thể, cửa sổ.
	real := alertcontract.NewAlertID(rule, alertcontract.WindowStart(mark, alertcontract.DefaultGroupStart, 24*time.Hour), "a")
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule_match WHERE alert_id = $1`, real[:]))
}

// matchesOf gọi ListMatches của một lượt thử như người dùng who.
func (a *rulesAPI) matchesOf(t *testing.T, who *am.AdminActor, scan string, limit uint32) []*dev1.Match {
	t.Helper()
	resp, err := a.client.ListMatches(t.Context(), &dev1.ListMatchesRequest{
		Actor: who,                                           // Người xem; phạm vi nhóm của họ lọc kết quả.
		By:    &dev1.ListMatchesRequest_ScanId{ScanId: scan}, // Kết quả của một lượt chạy thử.
		Limit: limit,                                         // Số dòng nhiều nhất.
	})
	require.NoError(t, err)
	require.Empty(t, resp.GetNextCursor(), "chưa phân trang")
	return resp.GetMatches()
}

// TestPreviewSamplesStayInTheViewersGroups: vài kết quả mẫu của lượt thử, mới khớp
// trước. Người chỉ được xem một nhóm không thấy bản cài của nhóm khác (06.16 mục 10).
func TestPreviewSamplesStayInTheViewersGroups(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	rule := l.rule(t, spec{})
	l.safeAt(mark.Add(48 * time.Hour))
	id := api.preview(t, analyst(), ruleOf(rule), 1)
	other := hit("b", 2)
	other.GroupID, other.AgentID = groupB, agentID(2)
	l.previewStep(t, hit("a", 1), other)
	l.previewStep(t, hit("a", 3))

	viewer := actor() // Read-only xem được.
	viewer.AllGroups = true
	got := api.matchesOf(t, viewer, id, 0)

	require.Len(t, got, 3)
	require.Equal(t, "a", got[0].GetEntity(), "lát sau đứng trước")
	require.Equal(t, mark.Add(3*time.Second), got[0].GetEventTime().AsTime())
	first := eventID(3)
	require.Equal(t, hex.EncodeToString(first[:]), got[0].GetEventId())
	require.Equal(t, agentID(1).String(), got[0].GetAgentId())
	require.Equal(t, rule.String(), got[0].GetRuleId())
	require.Equal(t, uint32(1), got[0].GetRuleVersion())
	require.NotNil(t, got[0].GetMatchedAt())
	require.Empty(t, got[0].GetAlertId(), "chạy thử không có cảnh báo")
	require.Equal(t, "b", got[1].GetEntity(), "trong một lát, sự kiện mới hơn đứng trước")
	require.Len(t, api.matchesOf(t, viewer, id, 2), 2)

	limited := analyst()
	limited.GroupIds = []string{groupB.String()}
	got = api.matchesOf(t, limited, id, 0)
	require.Len(t, got, 1)
	require.Equal(t, agentID(2).String(), got[0].GetAgentId())
	require.Empty(t, api.matchesOf(t, analyst(), id, 0), "không được xem nhóm nào thì không thấy dòng nào")
}

// total cộng mọi dòng của số đo name mà sổ khớp đếm.
func (l *lab) total(t *testing.T, name string) float64 {
	t.Helper()
	registry := prometheus.NewRegistry()
	registry.MustRegister(l.Collectors()...)
	families, err := registry.Gather()
	require.NoError(t, err)
	sum := 0.0
	for _, f := range families {
		if f.GetName() != name {
			continue
		}
		for _, m := range f.GetMetric() {
			sum += m.GetCounter().GetValue()
		}
	}
	return sum
}

// TestPreviewCutAtTheResultLimitSaysSo: lượt thử dừng ở 10.000 kết quả (06.16 mục 3.2).
// Còn kết quả bị bỏ hay còn đoạn chưa đọc thì ghi rõ là chưa đủ. Luật vẫn tính là đã thử.
func TestPreviewCutAtTheResultLimitSaysSo(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		slices [][]eventread.Match // Kết quả của từng lát.
	}{
		{"có kết quả bị bỏ", [][]eventread.Match{hits("a", 0, 6000), hits("a", 6000, 10001)}},
		{"chạm đúng trần khi còn đoạn chưa đọc", [][]eventread.Match{hits("a", 0, 10000)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t, limits)
			api := serveRules(t, l)
			draft := api.draft(t, filterRule())
			l.safeAt(mark.Add(48 * time.Hour))
			id := api.preview(t, analyst(), draft, 1)

			for _, found := range tt.slices {
				l.previewStep(t, found...)
			}

			got := api.scan(t, draft, id)
			require.Equal(t, "done", got.GetState())
			require.True(t, got.GetPartial())
			require.Equal(t, uint64(10000), got.GetMatches())
			require.True(t, got.GetFrom().AsTime().Before(got.GetTo().AsTime()) || len(tt.slices) > 1, "phần sau không được đọc")
			l.due(t)
			lot, err := l.Claim(t.Context(), ledger.Previews)
			require.NoError(t, err)
			require.Nil(t, lot, "lượt thử đã dừng")
			_, err = api.setMode(t, analyst(), draft, dev1.RuleMode_RULE_MODE_ALERT)
			require.NoError(t, err)
			require.Zero(t, l.total(t, "edr_detection_matches_total"), "kết quả chạy thử không vào số đo của luật đang chạy")
		})
	}
}

// TestPreviewThatMatchesTooMuchEvenInOneSecondSaysSo: một giây dữ liệu đã khớp quá
// trần của một lát thì không chia nhỏ được nữa; lượt thử dừng và ghi là chưa đủ, thay
// vì thử lại mãi.
func TestPreviewThatMatchesTooMuchEvenInOneSecondSaysSo(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	id := api.preview(t, analyst(), draft, 1)

	var lengths []time.Duration
	for range 20 {
		l.due(t)
		lot, err := l.Claim(t.Context(), ledger.Previews)
		require.NoError(t, err)
		if lot == nil {
			break
		}
		s := l.slice(t, lot)
		lengths = append(lengths, s.To.Sub(s.From))
		require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), s, eventread.Result{TooMany: []int{0}}))
	}

	require.Equal(t, time.Second, lengths[len(lengths)-1], "đã chia tới lát ngắn nhất")
	got := api.scan(t, draft, id)
	require.Equal(t, "done", got.GetState())
	require.True(t, got.GetPartial())
	require.Zero(t, l.total(t, "edr_detection_rule_failures_total"), "không tính là luật đang chạy bị lỗi")
}

// TestCancelledPreviewStopsAndDoesNotCount: huỷ giữa chừng. Lát đang đọc dở không được
// ghi, luật không tính là đã thử, và chạy thử lại được ngay.
func TestCancelledPreviewStopsAndDoesNotCount(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	l.safeAt(mark.Add(48 * time.Hour))
	who := analyst()
	id := api.preview(t, who, draft, 1)
	l.previewStep(t, hit("a", 1))
	reading := l.claim(t, ledger.Previews) // Đang đọc lát thứ hai thì người dùng bấm huỷ.

	_, err := api.client.CancelPreview(t.Context(), &dev1.CancelPreviewRequest{Actor: who, ScanId: id})
	require.NoError(t, err)
	require.NoError(t, l.Commit(t.Context(), reading, l.seq(t), l.slice(t, reading), eventread.Result{Matches: hits("a", 2, 4)}))

	got := api.scan(t, draft, id)
	require.Equal(t, "skipped", got.GetState())
	require.Empty(t, got.GetLastError(), "huỷ không phải lỗi")
	require.Equal(t, uint64(1), got.GetMatches())
	l.due(t)
	lot, err := l.Claim(t.Context(), ledger.Previews)
	require.NoError(t, err)
	require.Nil(t, lot)
	_, err = api.setMode(t, who, draft, dev1.RuleMode_RULE_MODE_ALERT)
	refusedWith(t, err, "RULE_NOT_TRIALLED")

	_, err = api.client.CancelPreview(t.Context(), &dev1.CancelPreviewRequest{Actor: who, ScanId: id})
	refusedWith(t, err, "PREVIEW_NOT_RUNNING")
	_, err = api.client.CancelPreview(t.Context(), &dev1.CancelPreviewRequest{Actor: who, ScanId: uuid.NewString()})
	require.Equal(t, codes.NotFound, status.Code(err))
	require.Equal(t, "SCAN_NOT_FOUND", rpcerr.Reason(err))
	_, err = api.client.CancelPreview(t.Context(), &dev1.CancelPreviewRequest{Actor: actor(), ScanId: id})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "Read-only không huỷ được")
	require.Equal(t, []string{
		"rule.create success", "rule.preview success", "rule.preview_cancel success", "rule.enable failure not_trialled",
		"rule.preview_cancel failure preview_not_running", "rule.preview_cancel failure scan_not_found", "rule.preview_cancel failure forbidden",
	}, l.auditTrail(t))
	api.preview(t, who, draft, 1) // Chạy thử lại được.
}

// TestOneRunningPreviewPerRule: luật đang có lượt thử thì không tạo thêm (06.16 mục 10);
// luật khác vẫn chạy thử được.
func TestOneRunningPreviewPerRule(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	first, second := api.draft(t, filterRule()), api.draft(t, filterRule())
	api.preview(t, analyst(), first, 1)

	_, err := api.client.StartPreview(t.Context(), &dev1.StartPreviewRequest{Actor: analyst(), RuleId: first.GetRuleId(), Days: 7})

	require.Equal(t, codes.ResourceExhausted, status.Code(err), "%v", err)
	require.Equal(t, "PREVIEW_RUNNING", rpcerr.Reason(err))
	api.preview(t, analyst(), second, 1)
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'preview'`))
	l.finishPreviews(t)
	api.preview(t, analyst(), first, 7) // Lượt trước xong rồi.
}

// TestPreviewResumesAfterTheEngineStops: Detection engine dừng giữa lượt thử thì lần
// chạy sau làm tiếp từ phần chưa đọc: dừng êm trả việc ngay, chết đột ngột thì sau khi
// hết hạn giữ.
func TestPreviewResumesAfterTheEngineStops(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	l.safeAt(mark.Add(48 * time.Hour))
	id := api.preview(t, analyst(), draft, 1)
	done := l.previewStep(t, hit("a", 1))

	lot := l.claim(t, ledger.Previews) // Dừng êm: vòng quét trả việc qua Fail.
	require.NoError(t, l.Fail(t.Context(), lot, l.slice(t, lot), context.Canceled))
	lot, err := l.Claim(t.Context(), ledger.Previews)
	require.NoError(t, err)
	require.NotNil(t, lot, "nhận lại được ngay")
	require.Equal(t, done.To.UTC(), l.slice(t, lot).From.UTC(), "làm tiếp từ phần chưa đọc")

	// Chết đột ngột: không ai trả việc, bản mới phải chờ hết hạn giữ.
	other, err := l.Claim(t.Context(), ledger.Previews)
	require.NoError(t, err)
	require.Nil(t, other)
	l.exec(t, `UPDATE scan_task SET claimed_until = clock_timestamp() - interval '1 second'`)
	lot = l.claim(t, ledger.Previews)
	require.Equal(t, done.To.UTC(), l.slice(t, lot).From.UTC())
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), l.slice(t, lot), eventread.Result{}))
	l.finishPreviews(t)

	got := api.scan(t, draft, id)
	require.Equal(t, "done", got.GetState())
	require.Equal(t, uint64(1), got.GetMatches())
}

// TestPreviewRunsBesideTheLiveRules: lượt thử chạy ở làn riêng, nên đang đọc dở một lát
// thử thì luật đang chạy vẫn đọc, ghi và báo như thường.
func TestPreviewRunsBesideTheLiveRules(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	live := l.rule(t, spec{})
	tried := l.rule(t, spec{})
	l.exec(t, `UPDATE rule SET mode = 'paused', resume_mode = 'alert' WHERE rule_id = $1`, tried)
	l.exec(t, `UPDATE scan_task SET state = 'stopped' WHERE rule_id = $1`, tried)
	api.preview(t, analyst(), ruleOf(tried), 1)

	reading := l.claim(t, ledger.Previews)
	require.Len(t, reading.Rules, 1)
	require.Equal(t, tried, reading.Rules[0].ID, "làn chạy thử chỉ nhận lượt thử")
	lot := l.claim(t, ledger.Filters)
	require.Len(t, lot.Rules, 1)
	require.Equal(t, live, lot.Rules[0].ID, "làn luật lọc không nhận lượt thử")
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), l.slice(t, lot), eventread.Result{Matches: hits("a", 1, 3)}))
	require.Equal(t, 2, l.sent(t, live))
	for _, lane := range []ledger.Lane{ledger.Counts, ledger.Backfill} {
		none, err := l.Claim(t.Context(), lane)
		require.NoError(t, err)
		require.Nil(t, none)
	}
	require.NoError(t, l.Commit(t.Context(), reading, l.seq(t), l.slice(t, reading), eventread.Result{Matches: hits("a", 1, 3)}))
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM rule_match WHERE rule_id = $1`, tried))
}

// TestPreviewKeepsTheVersionItWasAskedFor: thử được phiên bản chưa chạy hay đã cũ. Sửa
// luật giữa chừng không đổi nội dung đang thử.
func TestPreviewKeepsTheVersionItWasAskedFor(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	edited := filterRule()
	edited.Query = `class_uid=1007 process.cmd_line="*bitsadmin*"`
	added, err := api.client.AddRuleVersion(t.Context(), &dev1.AddRuleVersionRequest{
		Actor: analyst(), RuleId: draft.GetRuleId(), ExpectedChangeSeq: draft.GetChangeSeq(), Content: edited,
	})
	require.NoError(t, err)

	resp, err := api.client.StartPreview(t.Context(), &dev1.StartPreviewRequest{Actor: analyst(), RuleId: draft.GetRuleId(), Days: 1, Version: 1})
	require.NoError(t, err)

	reading := l.claim(t, ledger.Previews)
	require.Equal(t, 1, reading.Rules[0].Version)
	require.Equal(t, filterRule().GetQuery(), reading.Rules[0].Query)
	_, err = api.client.AddRuleVersion(t.Context(), &dev1.AddRuleVersionRequest{
		Actor: analyst(), RuleId: draft.GetRuleId(), ExpectedChangeSeq: added.GetRule().GetChangeSeq(), Content: filterRule(),
	})
	require.NoError(t, err)
	require.NoError(t, l.Commit(t.Context(), reading, l.seq(t), l.slice(t, reading), eventread.Result{Matches: hits("a", 1, 2)}))

	again := l.claim(t, ledger.Previews) // Lát bị sửa chen ngang được đọc lại, vẫn bằng phiên bản 1.
	require.Equal(t, reading.Rules[0].Query, again.Rules[0].Query)
	require.NoError(t, l.Commit(t.Context(), again, l.seq(t), l.slice(t, again), eventread.Result{Matches: hits("a", 1, 2)}))
	got := api.scan(t, draft, resp.GetScanId())
	require.Equal(t, uint64(1), got.GetMatches())
	require.Equal(t, uint32(1), got.GetRuleVersion())
}

// TestCountingPreviewRemembersWhatItAlreadyReturned: câu đếm của lượt thử coi mọi phần
// từ đầu khoảng tới lát hiện tại là đã trả, như luật đang chạy tính từ lúc bật.
func TestCountingPreviewRemembersWhatItAlreadyReturned(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	rule := l.rule(t, spec{mode: "trial", window: 300, fields: []string{"src_endpoint.ip"}})
	l.exec(t, `UPDATE rule_version SET query = 'class_uid=3002 | stats count by src_endpoint.ip | where count>5' WHERE rule_id = $1`, rule)
	now := mark.Add(48 * time.Hour)
	l.safeAt(now)
	api.preview(t, analyst(), ruleOf(rule), 1)

	first := l.previewStep(t)
	second := l.previewStep(t)

	require.Equal(t, now.Add(-24*time.Hour), first.Since.UTC())
	require.Equal(t, first.Since, second.Since, "đầu khoảng không dời theo lát")
	require.Equal(t, first.To, second.From)
	require.Equal(t, second.To, second.Until)
}

// TestRefusedPreviewRequests: lời gọi bị từ chối không tạo lượt thử nào và để lại dòng
// kiểm toán.
func TestRefusedPreviewRequests(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	system := uuid.New()
	l.exec(t, `INSERT INTO rule (rule_id, source, name, mode, version) VALUES ($1, 'system', 'Tình trạng phát hiện', 'alert', 1)`, system)
	l.exec(t, `INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, group_seconds,
		cooldown_seconds, severity_id, risk_score, description, created_by) VALUES ($1, 1, 'none', '', 1, 0, 'event', 86400, 300, 3, 40, '', 'system')`, system)
	broken := l.rule(t, spec{})
	l.exec(t, `UPDATE rule_version SET query = 'process.cmd_line="*certutil' WHERE rule_id = $1`, broken)
	request := func(rule string, days, version uint32) *dev1.StartPreviewRequest {
		return &dev1.StartPreviewRequest{Actor: analyst(), RuleId: rule, Days: days, Version: version}
	}
	readOnly := request(draft.GetRuleId(), 1, 0)
	readOnly.Actor = actor()
	for _, tt := range []struct {
		name   string
		req    *dev1.StartPreviewRequest
		code   codes.Code
		reason string // Reason trong ErrorInfo; rỗng khi lỗi không có.
		audit  string // Lý do trong kiểm toán.
	}{
		{"read-only", readOnly, codes.PermissionDenied, "", "forbidden"},
		{"0 ngày", request(draft.GetRuleId(), 0, 0), codes.InvalidArgument, "", "days_invalid"},
		{"8 ngày", request(draft.GetRuleId(), 8, 0), codes.InvalidArgument, "", "days_invalid"},
		{"không có luật", request(uuid.NewString(), 1, 0), codes.NotFound, "RULE_NOT_FOUND", "rule_not_found"},
		{"không có phiên bản", request(draft.GetRuleId(), 1, 9), codes.NotFound, "RULE_NOT_FOUND", "version_not_found"},
		{"luật không quét kho", request(system.String(), 1, 0), codes.FailedPrecondition, "RULE_NOT_RUNNABLE", "query_invalid"},
		{"truy vấn hỏng", request(broken.String(), 1, 0), codes.FailedPrecondition, "RULE_NOT_RUNNABLE", "query_invalid"},
	} {
		before := len(l.auditTrail(t))
		_, err := api.client.StartPreview(t.Context(), tt.req)
		require.Equal(t, tt.code, status.Code(err), "%s: %v", tt.name, err)
		require.Equal(t, tt.reason, rpcerr.Reason(err), tt.name)
		require.Equal(t, []string{"rule.preview failure " + tt.audit}, l.auditTrail(t)[before:], tt.name)
	}
	api.storeErr = errors.New("kho dừng")

	_, err := api.client.StartPreview(t.Context(), request(draft.GetRuleId(), 1, 0))

	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Contains(t, l.auditTrail(t), "rule.preview failure store_unavailable")
	require.Zero(t, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'preview'`))
}

// TestPreviewGivesUpOnARuleThatKeepsFailing: thử lại có giới hạn. Sau 10 lần lỗi vì
// chính truy vấn, lượt thử bị bỏ kèm mã lỗi và luật không tính là đã thử.
func TestPreviewGivesUpOnARuleThatKeepsFailing(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	id := api.preview(t, analyst(), draft, 1)

	for n := 1; n <= 10; n++ {
		lot := l.claim(t, ledger.Previews)
		require.NoError(t, l.Fail(t.Context(), lot, l.slice(t, lot), &eventread.ProgramError{Code: "62"}))
		if n < 10 {
			got := api.scan(t, draft, id)
			require.Equal(t, "active", got.GetState(), "lần %d", n)
			require.NotEmpty(t, got.GetLastError())
		}
		if n == 1 {
			again, err := l.Claim(t.Context(), ledger.Previews)
			require.NoError(t, err)
			require.Nil(t, again, "lỗi thì chờ rồi mới thử lại")
		}
	}

	got := api.scan(t, draft, id)
	require.Equal(t, "skipped", got.GetState())
	require.True(t, got.GetPartial())
	require.NotEmpty(t, got.GetLastError())
	_, err := api.setMode(t, analyst(), draft, dev1.RuleMode_RULE_MODE_ALERT)
	refusedWith(t, err, "RULE_NOT_TRIALLED")
	require.Zero(t, l.total(t, "edr_detection_rule_failures_total"))
}

// TestListScansPutsUnfinishedFirst: ListScans trả cả khoảng trống phát hiện, chưa xong
// trước rồi mới nhất trước, và không trả mốc của luật đang chạy.
func TestListScansPutsUnfinishedFirst(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	rule := l.rule(t, spec{})
	api.preview(t, analyst(), ruleOf(rule), 1)
	l.finishPreviews(t)
	l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, created_at)
		VALUES ($1, $2, 'gap', 'paused', 'waiting', $3, $4, now() - interval '1 hour')`, uuid.New(), rule, mark, mark.Add(time.Hour))
	api.preview(t, analyst(), ruleOf(rule), 2)

	resp, err := api.client.ListScans(t.Context(), &dev1.ListScansRequest{Actor: actor()}) // Rỗng rule_id: mọi luật.

	require.NoError(t, err)
	var got []string
	for _, s := range resp.GetScans() {
		got = append(got, s.GetKind()+" "+s.GetState()+" "+s.GetReason())
	}
	require.Equal(t, []string{"preview active ", "gap waiting paused", "preview done "}, got)
	require.Nil(t, resp.GetScans()[1].GetRangeFrom(), "khoảng trống không có khoảng đã chọn")
}
