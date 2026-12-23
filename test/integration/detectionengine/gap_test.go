package detectionengine_test

// Kiểm khoảng trống phát hiện (06.16 mục 7 và 10): người dùng quyết quét bù hay bỏ qua,
// yêu cầu quét lại, sửa luật lỗi, và phần đã quá hạn lưu. Lời gọi đi qua cổng gRPC mà
// API Gateway gọi; kết quả đọc kho do test đóng vai goroutine quét bù.

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// rejected kiểm lời gọi bị từ chối đúng mã gRPC và đúng reason.
func rejected(t *testing.T, err error, code codes.Code, reason string) {
	t.Helper()
	require.Equal(t, code, status.Code(err), "%v", err)
	require.Equal(t, reason, rpcerr.Reason(err))
}

// resolve gọi ResolveGap như console: người who quyết khoảng trống gap, scan true là
// quét bù, note là lý do. Đoạn gửi kèm là đoạn đang lưu, như người vừa mở trang.
func (a *rulesAPI) resolve(t *testing.T, who *am.AdminActor, gap string, scan bool, note string) (*dev1.Scan, error) {
	t.Helper()
	from, to := mark.Add(-time.Hour), mark // Dùng khi không có khoảng trống đó: server phải trả lời như thường.
	err := a.lab.admin.QueryRowContext(t.Context(), `SELECT scan_from, coalesce(scan_to, scan_from) FROM scan_task
		WHERE task_id::text = $1`, gap).Scan(&from, &to)
	if !errors.Is(err, sql.ErrNoRows) {
		require.NoError(t, err)
	}
	return a.resolveSeen(t, who, gap, scan, note, from, to)
}

// resolveSeen như resolve, với đoạn from tới to mà người quyết đang thấy trên trang.
func (a *rulesAPI) resolveSeen(t *testing.T, who *am.AdminActor, gap string, scan bool, note string, from, to time.Time) (*dev1.Scan, error) {
	t.Helper()
	resp, err := a.client.ResolveGap(t.Context(), &dev1.ResolveGapRequest{
		Actor:  who,                   // Ai quyết.
		ScanId: gap,                   // Khoảng trống nào.
		Scan:   scan,                  // Quét bù hay bỏ qua.
		Note:   note,                  // Vì sao.
		From:   timestamppb.New(from), // Đầu đoạn đang thấy.
		To:     timestamppb.New(to),   // Cuối đoạn đang thấy.
	})
	return resp.GetScan(), err
}

// rescan gọi StartRescan như console: quét lại luật rule từ from tới to.
func (a *rulesAPI) rescan(t *testing.T, who *am.AdminActor, rule string, from, to time.Time) (*dev1.Scan, error) {
	t.Helper()
	resp, err := a.client.StartRescan(t.Context(), &dev1.StartRescanRequest{
		Actor: who, RuleId: rule, From: timestamppb.New(from), To: timestamppb.New(to),
	})
	return resp.GetScan(), err
}

// gapsOf trả các khoảng trống của luật rule qua ListScans.
func (a *rulesAPI) gapsOf(t *testing.T, rule string) []*dev1.Scan {
	t.Helper()
	resp, err := a.client.ListScans(t.Context(), &dev1.ListScansRequest{Actor: actor(), RuleId: rule})
	require.NoError(t, err)
	var gaps []*dev1.Scan
	for _, s := range resp.GetScans() {
		if s.GetKind() == "gap" {
			gaps = append(gaps, s)
		}
	}
	return gaps
}

// health đọc lại tình trạng chạy của luật rule qua GetRule.
func (a *rulesAPI) health(t *testing.T, rule string) *dev1.RuleHealth {
	t.Helper()
	return a.detail(t, rule).GetRule().GetHealth()
}

// addGap ghi thẳng một khoảng trống của luật rule, đúng khuôn sổ khớp ghi, và trả ID.
//
// Tham số: reason và state theo mục 7; from và to theo đồng hồ kho.
func (l *lab) addGap(t *testing.T, rule uuid.UUID, reason, state string, from, to time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to) VALUES ($1, $2, 'gap', $3, $4, $5, $6)`,
		id, rule, reason, state, from, to)
	return id
}

// finishBackfill đóng vai goroutine quét bù tới khi hết việc. Lát nào cũng ghi đúng
// found, như khi mọi sự kiện đó nằm trong mọi lát: sổ khớp phải bỏ phần đã ghi. Quá
// 100 lượt nghĩa là khoảng trống không chịu xong.
func (l *lab) finishBackfill(t *testing.T, found ...eventread.Match) {
	t.Helper()
	for range 100 {
		l.due(t)
		lot, err := l.Claim(t.Context(), ledger.Backfill)
		require.NoError(t, err)
		if lot == nil {
			return
		}
		require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), l.slice(t, lot), eventread.Result{Matches: found}))
	}
	require.FailNow(t, "khoảng trống không quét xong sau 100 lát")
}

// TestBackfillOfAPausedGapReportsOnlyWhatWasMissed: tạm dừng 3 giờ rồi chạy lại thì
// trang Luật hiện còn 3 giờ chưa quét cho tới khi có người quyết. Chọn quét bù thì đoạn
// đó có đủ cảnh báo, và thứ đã báo trước khi dừng không báo lại (ticket 12).
func TestBackfillOfAPausedGapReportsOnlyWhatWasMissed(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	switched := mark.Add(time.Hour)
	rule := api.running(t, l, switched)
	id := uuid.MustParse(rule.GetRuleId())
	paused := switched.Add(time.Minute)
	l.safeAt(paused)
	l.step(t, ledger.Filters, hits("KT-01", 3601, 3603)...) // Hai sự kiện báo trước khi dừng.
	rule, err := api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_PAUSED)
	require.NoError(t, err)
	l.safeAt(paused.Add(3 * time.Hour))

	rule, err = api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_ALERT)

	require.NoError(t, err)
	require.Equal(t, uint64(3*3600), rule.GetHealth().GetUnscannedSeconds(), "chưa trả lời thì còn 3 giờ chưa quét")
	require.Equal(t, uint32(1), rule.GetHealth().GetOpenGaps())
	gaps := api.gapsOf(t, rule.GetRuleId())
	require.Len(t, gaps, 1)
	require.Equal(t, "waiting", gaps[0].GetState())

	got, err := api.resolve(t, analyst(), gaps[0].GetScanId(), true, "")

	require.NoError(t, err)
	require.Equal(t, "active", got.GetState())
	require.Equal(t, "paused", got.GetReason())
	require.Equal(t, paused, got.GetFrom().AsTime())
	l.finishBackfill(t, hits("KT-01", 3601, 3605)...) // Hai sự kiện cũ và hai sự kiện trong lúc dừng.
	l.passCooldown(t)
	require.Equal(t, 4, l.matched(t, id))
	require.Equal(t, 4, l.sent(t, id), "sự kiện đã báo không được cộng lần hai")
	require.Equal(t, "done", api.gapsOf(t, rule.GetRuleId())[0].GetState())
	require.Zero(t, api.health(t, rule.GetRuleId()).GetUnscannedSeconds())
	require.Zero(t, api.health(t, rule.GetRuleId()).GetOpenGaps())
	require.Contains(t, l.auditTrail(t), "rule.gap_scan success")
}

// TestSkippingAGapNeedsAReason: bỏ qua phải nói lý do, lý do nằm trong kiểm toán cùng
// đoạn bị bỏ, và khoảng trống đã quyết thì không quyết lại được (ticket 12).
func TestSkippingAGapNeedsAReason(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	rule := l.rule(t, spec{})
	gap := l.addGap(t, rule, "paused", "waiting", mark.Add(-3*time.Hour), mark).String()
	who := analyst()

	_, err := api.resolve(t, who, gap, false, "   ")

	rejected(t, err, codes.InvalidArgument, "GAP_NOTE_REQUIRED")
	_, err = api.resolve(t, who, gap, false, strings.Repeat("ộ", 501))
	require.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
	require.Equal(t, "waiting", api.gapsOf(t, rule.String())[0].GetState(), "bị từ chối thì khoảng trống giữ nguyên")

	got, err := api.resolve(t, who, gap, false, "  Máy đang bảo trì  ")

	require.NoError(t, err)
	require.Equal(t, "skipped", got.GetState())
	require.Zero(t, api.health(t, rule.String()).GetUnscannedSeconds())
	l.due(t)
	lot, err := l.Claim(t.Context(), ledger.Backfill)
	require.NoError(t, err)
	require.Nil(t, lot, "đã bỏ qua thì không ai quét")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule.gap_skip' AND outcome = 'success'
		AND actor_id = $1 AND object_id = $2 AND operation_reason = 'Máy đang bảo trì' AND details->>'scan_id' = $3
		AND (details->>'from')::timestamptz = $4 AND (details->>'to')::timestamptz = $5`,
		who.GetUserId(), rule.String(), gap, mark.Add(-3*time.Hour), mark))

	_, err = api.resolve(t, who, gap, true, "")
	refusedWith(t, err, "GAP_NOT_WAITING")
	_, err = api.resolve(t, who, uuid.NewString(), true, "")
	rejected(t, err, codes.NotFound, "GAP_NOT_FOUND")
	var live uuid.UUID // Việc quét của luật đang chạy không phải khoảng trống.
	require.NoError(t, l.admin.QueryRowContext(t.Context(), `SELECT task_id FROM scan_task WHERE rule_id = $1 AND kind = 'live'`, rule).Scan(&live))
	_, err = api.resolve(t, who, live.String(), false, "x")
	rejected(t, err, codes.NotFound, "GAP_NOT_FOUND")
	_, err = api.resolve(t, actor(), gap, true, "") // Read-only.
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	require.Equal(t, []string{
		"rule.gap_skip failure note_required", "rule.gap_skip failure note_invalid", "rule.gap_skip success",
		"rule.gap_scan failure gap_not_waiting", "rule.gap_scan failure gap_not_found", "rule.gap_skip failure gap_not_found",
		"rule.gap_scan failure forbidden",
	}, l.auditTrail(t))
}

// TestDecidingAGapThatGrewIsRefused: đoạn dài thêm sau khi người quyết mở trang thì cả
// bỏ qua lẫn quét bù đều bị từ chối, để không ai quyết phần mình chưa từng thấy (spec
// Phase 3, nhu cầu 43 và 46).
func TestDecidingAGapThatGrewIsRefused(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	rule := l.rule(t, spec{})
	gap := l.addGap(t, rule, "overflow", "waiting", mark.Add(-3*time.Hour), mark).String()
	seenFrom, seenTo := mark.Add(-3*time.Hour), mark.Add(-time.Hour) // Lúc mở trang đoạn còn ngắn hơn.

	for _, scan := range []bool{false, true} {
		_, err := api.resolveSeen(t, analyst(), gap, scan, "Đang bị dò", seenFrom, seenTo)
		rejected(t, err, codes.FailedPrecondition, "GAP_CHANGED")
	}
	require.Equal(t, "waiting", api.gapsOf(t, rule.String())[0].GetState())
	require.Equal(t, []string{"rule.gap_skip failure gap_changed", "rule.gap_scan failure gap_changed"}, l.auditTrail(t))
	_, err := api.client.ResolveGap(t.Context(), &dev1.ResolveGapRequest{Actor: analyst(), ScanId: gap, Scan: true})
	require.Equal(t, codes.InvalidArgument, status.Code(err), "không nói đang thấy đoạn nào thì không quyết: %v", err)

	got, err := api.resolve(t, analyst(), gap, false, "Đang bị dò")
	require.NoError(t, err)
	require.Equal(t, "skipped", got.GetState())
}

// TestRescanReadsAChosenRangeAgain: người dùng chọn một đoạn đã qua để quét lại. Sự
// kiện đã khớp không báo lại, và đoạn đang quét lại không bị tính là "chưa quét"
// (ticket 12).
func TestRescanReadsAChosenRangeAgain(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	switched := mark.Add(time.Hour)
	rule := api.running(t, l, switched)
	id := uuid.MustParse(rule.GetRuleId())
	now := switched.Add(time.Minute)
	l.safeAt(now)
	l.step(t, ledger.Filters, hits("KT-01", 3601, 3603)...)
	who := analyst()

	got, err := api.rescan(t, who, rule.GetRuleId(), switched, now)

	require.NoError(t, err)
	require.Equal(t, "gap", got.GetKind())
	require.Equal(t, "manual", got.GetReason())
	require.Equal(t, "active", got.GetState())
	require.Equal(t, switched, got.GetFrom().AsTime())
	require.Equal(t, now, got.GetTo().AsTime())
	health := api.health(t, rule.GetRuleId())
	require.Equal(t, uint32(1), health.GetOpenGaps())
	require.Zero(t, health.GetUnscannedSeconds(), "đoạn này đã xét một lần")
	l.finishBackfill(t, hits("KT-01", 3601, 3604)...) // Thêm một sự kiện lần trước không thấy.
	l.passCooldown(t)
	require.Equal(t, 3, l.matched(t, id))
	require.Equal(t, 3, l.sent(t, id))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule.rescan' AND outcome = 'success'
		AND actor_id = $1 AND object_id = $2 AND details->>'scan_id' = $3`, who.GetUserId(), rule.GetRuleId(), got.GetScanId()))
}

// TestRefusedRescans: đoạn không dùng được, luật không chạy và người không có quyền đều
// bị từ chối, không tạo việc quét và để lại dòng kiểm toán.
func TestRefusedRescans(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	running := l.rule(t, spec{})
	paused := l.rule(t, spec{mode: "trial"})
	l.exec(t, `UPDATE rule SET mode = 'paused', resume_mode = 'trial' WHERE rule_id = $1`, paused)
	now := mark.Add(time.Hour)
	l.safeAt(now)
	from, to := mark.Add(-time.Hour), mark // Mốc của luật vừa tạo là mark.
	for _, tc := range []struct {
		name     string
		rule     string
		from, to time.Time
		code     codes.Code
		reason   string
	}{
		{"luật nháp", draft.GetRuleId(), from, to, codes.FailedPrecondition, "RULE_NOT_RUNNING"},
		{"luật tạm dừng", paused.String(), from, to, codes.FailedPrecondition, "RULE_NOT_RUNNING"},
		{"đoạn rỗng", running.String(), to, to, codes.InvalidArgument, "RESCAN_RANGE_INVALID"},
		{"đoạn ngược", running.String(), to, from, codes.InvalidArgument, "RESCAN_RANGE_INVALID"},
		{"cuối sau mốc của luật", running.String(), from, to.Add(time.Second), codes.InvalidArgument, "RESCAN_RANGE_INVALID"},
		{"đầu cũ hơn hạn lưu dài nhất", running.String(), now.Add(-90*24*time.Hour - time.Minute), to, codes.InvalidArgument, "RESCAN_RANGE_INVALID"},
		{"không có luật", uuid.NewString(), from, to, codes.NotFound, "RULE_NOT_FOUND"},
	} {
		_, err := api.rescan(t, analyst(), tc.rule, tc.from, tc.to)
		require.Equal(t, tc.code, status.Code(err), "%s: %v", tc.name, err)
		require.Equal(t, tc.reason, rpcerr.Reason(err), tc.name)
	}
	_, err := api.rescan(t, actor(), running.String(), from, to)
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	require.Zero(t, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'gap'`))
	require.Equal(t, []string{
		"rule.create success",
		"rule.rescan failure rule_not_running", "rule.rescan failure rule_not_running",
		"rule.rescan failure range_invalid", "rule.rescan failure range_invalid", "rule.rescan failure range_invalid",
		"rule.rescan failure range_invalid", "rule.rescan failure rule_not_found", "rule.rescan failure forbidden",
	}, l.auditTrail(t))
}

// TestEditingAFailedRuleRetriesItsGapAtOnce: khoảng trống của luật lỗi đang chờ tới một
// giờ sau mới thử lại. Sửa luật thì nó được quét ngay bằng bản mới, không để người sửa
// chờ (ticket 12).
func TestEditingAFailedRuleRetriesItsGapAtOnce(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	draft := api.draft(t, filterRule())
	l.safeAt(mark)
	rule, err := api.confirm(t, analyst(), draft, dev1.RuleMode_RULE_MODE_ALERT)
	require.NoError(t, err)
	id := uuid.MustParse(rule.GetRuleId())
	l.addGap(t, id, "failed", "active", mark.Add(-time.Hour), mark)
	l.exec(t, `UPDATE scan_task SET failures = 10, last_error = 'QUERY_INVALID', next_run_at = clock_timestamp() + interval '59 minutes' WHERE kind = 'gap'`)
	lot, err := l.Claim(t.Context(), ledger.Backfill)
	require.NoError(t, err)
	require.Nil(t, lot, "chưa tới giờ thử lại")
	fixed := filterRule()
	fixed.Query = `class_uid=1007 process.cmd_line="*bitsadmin*"`

	_, err = api.client.AddRuleVersion(t.Context(), &dev1.AddRuleVersionRequest{
		Actor: analyst(), RuleId: rule.GetRuleId(), ExpectedChangeSeq: rule.GetChangeSeq(), Content: fixed,
	})

	require.NoError(t, err)
	lot, err = l.Claim(t.Context(), ledger.Backfill)
	require.NoError(t, err)
	require.NotNil(t, lot, "sửa xong thì quét lại ngay")
	require.Equal(t, fixed.GetQuery(), lot.Rules[0].Query)
	gap := l.tasks(t, id, "gap")[0]
	require.Zero(t, gap.Failures)
	require.Empty(t, gap.LastError)
}

// TestDataExpiredBeforeItsScanIsLost: đoạn đã quá hạn lưu ngắn nhất lúc được đọc thì
// ghi thành khoảng trống "đã mất", dù lượt quét vẫn đọc và xong phần còn lại. Khoảng
// 'released' không ghi, vì phần đầu của nó thường quá hạn mà không chứa dòng nào vừa gỡ
// (06.16 mục 7, ticket 12).
func TestDataExpiredBeforeItsScanIsLost(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	rule := l.rule(t, spec{})
	released := l.rule(t, spec{})
	const week = 7 * 24 * time.Hour
	l.safeAt(mark.Add(week - 30*time.Minute))
	l.horizon.ShortestRetention = week // Luồng ngắn nhất chỉ còn từ mark-30m.
	l.addGap(t, rule, "failed", "active", mark.Add(-time.Hour), mark)
	l.addGap(t, released, "released", "active", mark.Add(-time.Hour), mark)

	l.finishBackfill(t)

	type gap struct {
		state, reason string
		from, to      time.Time
	}
	gapsOf := func(id uuid.UUID) []gap {
		var out []gap
		for _, g := range l.tasks(t, id, "gap") {
			out = append(out, gap{g.State, g.Reason, g.From, g.To})
		}
		return out
	}
	require.Equal(t, []gap{
		{"lost", "expired", mark.Add(-time.Hour), mark.Add(-30 * time.Minute)}, // Nhiều lát nối thành một dòng.
		{"done", "failed", mark, mark},
	}, gapsOf(rule))
	require.Equal(t, []gap{{"done", "released", mark, mark}}, gapsOf(released))

	// Luật đang chạy bị bỏ lại quá một tuần cũng mất phần cũ như vậy.
	l.safeAt(mark.Add(week + 24*time.Hour))
	l.horizon.ShortestRetention = week
	l.step(t, ledger.Filters)
	l.step(t, ledger.Filters)

	require.Equal(t, []gap{{"done", "released", mark, mark}, {"lost", "expired", mark, mark.Add(10 * time.Minute)}}, gapsOf(released))
	health := api.health(t, rule.String())
	require.Zero(t, health.GetOpenGaps(), "đã mất thì không còn gì để quét")
	require.Zero(t, health.GetUnscannedSeconds())
	var lost []string
	for _, g := range api.gapsOf(t, rule.String()) {
		if g.GetState() == "lost" {
			lost = append(lost, g.GetReason())
		}
	}
	require.Equal(t, []string{"expired", "expired"}, lost, "trang Luật thấy được cả hai đoạn đã mất")
}

// TestScanListSaysWhenItIsCut: danh sách việc quét chỉ trả 200 dòng, đoạn chưa xong đứng
// trước, và nói rõ khi còn việc không trả. Cắt lặng thì người trực tưởng đã thấy hết.
func TestScanListSaysWhenItIsCut(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	rule := l.rule(t, spec{})
	l.addGap(t, rule, "overflow", "waiting", mark.Add(-time.Hour), mark)
	l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to)
		SELECT gen_random_uuid(), $1, 'gap', 'failed', 'done', $2, $2 FROM generate_series(1, 199)`, rule, mark)
	list := func() *dev1.ListScansResponse {
		resp, err := api.client.ListScans(t.Context(), &dev1.ListScansRequest{Actor: actor(), RuleId: rule.String()})
		require.NoError(t, err)
		return resp
	}
	require.Len(t, list().GetScans(), 200)
	require.False(t, list().GetTruncated(), "đúng 200 dòng thì không thiếu gì")

	l.addGap(t, rule, "failed", "done", mark, mark)

	require.Len(t, list().GetScans(), 200)
	require.True(t, list().GetTruncated())
	require.Equal(t, "waiting", list().GetScans()[0].GetState(), "đoạn chưa xong đứng trước")
}
