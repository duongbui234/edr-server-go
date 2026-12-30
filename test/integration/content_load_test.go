package integration

// Xin nạp, phần bộ nhận diện trong Status, và trạng thái trên trang Máy (06.20 mục 26.1, 26.2 và 28), trên PostgreSQL và Redpanda
// thật.

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// Các lý do Agent báo, viết ngắn cho dễ đọc.
const (
	brokePackage = uplink.ContentFailure_CONTENT_FAILURE_PACKAGE_INVALID
	brokeStorage = uplink.ContentFailure_CONTENT_FAILURE_STORAGE
	brokeEngine  = uplink.ContentFailure_CONTENT_FAILURE_ENGINE
	brokeCrash   = uplink.ContentFailure_CONTENT_FAILURE_CRASH
)

// later giả là đã qua thêm d kể từ lần xin nạp gần nhất của mọi Máy.
func (l *contentLab) later(d time.Duration) {
	l.t.Helper()
	l.exec(`UPDATE content_load SET asked_at = asked_at - make_interval(secs => $1)`, d.Seconds())
}

// TestServerPermitsOnlyTheDecisionInForce (ca 53; mục 26.1): chỉ đúng Máy, đúng bản và đúng dấu đang được giao mới được phép. Hỏi
// lại trong cùng một quãng chạy vẫn là một lần, tắt mở bình thường 12 lần cũng vậy (ca 115), nên không bao giờ thành no_answer.
func TestServerPermitsOnlyTheDecisionInForce(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	l.stock("1.0.0", "1.1.0", "1.2.0")
	trialGroup := l.group("Nhóm thử", "")
	tester, plain := l.contentAgents(trialGroup, 1)[0], l.contentAgents(l.group("Kế toán", ""), 1)[0]
	require.False(t, plain.ask("1.0.0", 1, run(1), true), "chưa phát hành bản nào")
	l.releaseAll("1.0.0")
	first := plain.target().GetMark()
	l.releaseAll("1.1.0")
	second := plain.target().GetMark()
	l.chooseTrial(trialGroup)
	require.NoError(t, l.tryStart("1.2.0", false))
	trial := tester.target().GetMark()

	require.False(t, plain.ask("1.2.0", trial, run(1), false), "Máy ngoài nhóm thử")
	require.False(t, plain.ask("1.0.0", first, run(1), false), "bản của quyết định trước")
	require.False(t, plain.ask("1.1.0", first, run(1), false), "dấu của quyết định trước")
	require.True(t, tester.ask("1.2.0", trial, run(1), false))
	l.pause("trial")
	require.False(t, tester.ask("1.2.0", trial, run(1), false), "đang tạm dừng")
	require.Equal(t, "1.1.0", tester.target().GetVersion(), "bản thử đứng lại thì Máy thử theo bản đang phát hành")
	require.EqualValues(t, 5, l.refused("not_due"))

	for range 12 {
		require.True(t, plain.ask("1.1.0", second, run(1), false))
	}
	require.Equal(t, "loading/-/1", plain.load("1.1.0"))

	for name, bad := range map[string]*am.RequestContentLoadRequest{
		"phiên bản": {Version: "1.1", Mark: second, RunId: run(1)},
		"run_id":    {Version: "1.1.0", Mark: second, RunId: []byte("ngắn")},
	} {
		bad.GatewayInstanceId, bad.Session = "g", plain.session
		out, err := l.loads.RequestContentLoad(t.Context(), bad)
		require.NoError(t, err, name)
		require.False(t, out.GetProceed(), name)
	}
	require.EqualValues(t, 2, l.refused("invalid"))

	// Phiên đã bị thay, hoặc Gateway khác, thì không ghi gì.
	old := plain.session
	plain.open(contentSection)
	_, err := l.loads.RequestContentLoad(t.Context(), &am.RequestContentLoadRequest{GatewayInstanceId: "g", Session: old, Version: "1.1.0", Mark: second, RunId: run(9)})
	require.Error(t, err)
	_, err = l.loads.RequestContentLoad(t.Context(), &am.RequestContentLoadRequest{GatewayInstanceId: "khac", Session: plain.session, Version: "1.1.0", Mark: second, RunId: run(9)})
	require.Error(t, err)
	require.Equal(t, "loading/-/1", plain.load("1.1.0"))
	l.requireNoErrors()
}

// TestSilentDeathsAreNoticedAfterThreeRuns (ca 53, 106, 116, 138; Đ23, Đ34, Đ42): Máy chết lặng ở ba quãng chạy thì quãng thứ tư bị
// từ chối và Máy có lỗi no_answer. Từ đó chỉ khi Máy không còn bản nào dùng được mới được thử lại, 24 giờ một lần. Dấu mới không
// xoá chuyện đó.
func TestSilentDeathsAreNoticedAfterThreeRuns(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	l.stock("1.0.0", "1.1.0")
	a := l.contentAgents(l.group("Kế toán", ""), 1)[0]
	l.releaseAll("1.0.0")
	mark := a.target().GetMark()
	for n := range byte(3) {
		require.True(t, a.ask("1.0.0", mark, run(n), false))
	}
	require.False(t, a.ask("1.0.0", mark, run(3), false), "quãng thứ tư mà chưa quãng nào báo được gì")
	require.Equal(t, "failed/no_answer/4", a.load("1.0.0"))
	require.EqualValues(t, 1, l.refused("no_answer"))
	require.EqualValues(t, []uint32{1, 1}, []uint32{l.rollout().GetReleased().GetFailed(), l.rollout().GetReleased().GetNotRetrying()})

	l.later(48 * time.Hour)
	require.False(t, a.ask("1.0.0", mark, run(4), false), "còn bản dùng được thì không thử nữa")
	l.later(-48*time.Hour + 23*time.Hour + 59*time.Minute)
	require.False(t, a.ask("1.0.0", mark, run(4), true), "chưa đủ 24 giờ")
	l.later(time.Minute)
	require.True(t, a.ask("1.0.0", mark, run(4), true))
	require.True(t, a.ask("1.0.0", mark, run(4), true), "mất câu trả lời rồi hỏi lại")
	require.False(t, a.ask("1.0.0", mark, run(5), true), "chết thêm lần nữa là thôi tới 24 giờ sau")
	require.False(t, a.ask("1.0.0", mark, run(6), true))
	l.later(24 * time.Hour)
	require.True(t, a.ask("1.0.0", mark, run(6), true))
	require.False(t, a.ask("1.0.0", mark, run(7), true))

	// Đồng hồ server vừa được chỉnh lùi: mốc cũ nằm ở tương lai thì cho luôn, không bắt chờ thêm mấy ngày.
	l.later(-72 * time.Hour)
	require.True(t, a.ask("1.0.0", mark, run(7), true))
	require.False(t, a.ask("1.0.0", mark, run(8), true))

	// Cùng bản đó với dấu mới, như sau khi có người bấm Chạy tiếp.
	l.exec(`UPDATE content_release SET mark = mark + 1`)
	require.False(t, a.ask("1.0.0", mark+1, run(9), false))
	l.later(24 * time.Hour)
	require.True(t, a.ask("1.0.0", mark+1, run(9), true))

	// Bản khác thì không dính gì tới lỗi cũ.
	l.releaseAll("1.1.0")
	require.True(t, a.askTarget(run(1)))
	require.Equal(t, "loading/-/1", a.load("1.1.0"))
	l.requireNoErrors()
}

// TestReportedFailuresNeverLookLikeSilence (ca 54, 86, 116): Máy còn báo được kết quả thì mỗi quãng chạy lại đếm từ đầu, dù nó lỗi
// mỗi giờ suốt một ngày hay mỗi lần bật là đĩa về trạng thái cũ. Công cụ quét từ chối nạp thì chỉ dấu mới mới cho thử lại.
func TestReportedFailuresNeverLookLikeSilence(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, true)
	l.stock("1.0.0")
	list := l.contentAgents(l.group("Kế toán", ""), 3)
	l.releaseAll("1.0.0")
	mark := list[0].target().GetMark()

	full, reset, engine := list[0], list[1], list[2]
	for n := range byte(24) {
		require.True(t, full.ask("1.0.0", mark, run(n), false), "lần %d", n)
		full.say(failsAt("", "1.0.0", mark, brokeStorage))
		require.Equal(t, "failed/storage/0", full.load("1.0.0"))
		l.later(time.Hour)
	}
	for n := range byte(8) {
		require.True(t, reset.ask("1.0.0", mark, run(n), false), "lần bật %d", n)
		reset.say(runs("1.0.0", mark))
		require.Equal(t, "loaded/-/0", reset.load("1.0.0"))
	}
	require.True(t, engine.ask("1.0.0", mark, run(1), false))
	engine.say(failsAt("", "1.0.0", mark, brokeEngine))
	require.False(t, engine.ask("1.0.0", mark, run(2), false), "cùng quyết định thì công cụ quét vẫn từ chối bản đó")
	l.exec(`UPDATE content_release SET mark = mark + 1`)
	require.True(t, engine.ask("1.0.0", mark+1, run(2), false))
	require.Equal(t, "loading/engine/1", engine.load("1.0.0"), "lỗi cũ còn đó tới khi Máy có kết quả mới")
	require.Zero(t, l.refused("no_answer"))
	l.requireNoErrors()
}

// TestStatusMovesTheLoadRow (mục 26.2): Status là nơi duy nhất báo đã nạp hay đã lỗi. Lỗi báo lại mỗi phút không làm giờ lỗi nhảy
// và không xoá lần cho qua; chạy được rồi hỏng lần nữa thì là lỗi mới. Lỗi của lần phát hành khác không tính.
func TestStatusMovesTheLoadRow(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, true)
	l.stock("1.0.0", "1.1.0")
	trialGroup := l.group("Nhóm thử", "")
	a, outside := l.contentAgents(trialGroup, 1)[0], l.contentAgents(l.group("Kế toán", ""), 1)[0]
	l.releaseAll("1.0.0")
	mark := a.target().GetMark()
	type row struct {
		state               string
		acknowledged, fresh bool // fresh: ran_since_failure, Máy đã chạy được bản này sau lỗi đang ghi.
		quarantined         int
		failed              time.Time
	}
	read := func(version string) (r row) {
		t.Helper()
		var failed sql.NullTime
		require.NoError(t, l.super.QueryRowContext(t.Context(), `
			SELECT l.state, l.acknowledged, l.ran_since_failure, l.quarantined, l.failed_at
			FROM content_load l JOIN content_release r USING (release_id) WHERE l.agent_id = $1 AND r.version = $2`, a.id, version).
			Scan(&r.state, &r.acknowledged, &r.fresh, &r.quarantined, &failed))
		r.failed = failed.Time.UTC()
		return r
	}
	base := time.Now().Add(-time.Hour).Truncate(time.Millisecond).UTC()
	report := func(minute int, content *uplink.ContentStatus) {
		t.Helper()
		a.at = base.Add(time.Duration(minute) * time.Minute)
		a.say(content)
	}

	// Tải hỏng trước khi xin phép: chưa có dòng thì thêm.
	report(0, failsAt("", "1.0.0", mark, brokePackage))
	require.Equal(t, row{state: "failed", failed: base}, read("1.0.0"))
	l.exec(`UPDATE content_load SET acknowledged = true`) // Như Cho đi tiếp.
	report(1, failsAt("", "1.0.0", mark, brokePackage))
	require.Equal(t, row{state: "failed", acknowledged: true, failed: base}, read("1.0.0"), "vẫn là lỗi đã cho qua")
	require.True(t, a.ask("1.0.0", mark, run(1), false))
	loaded := runs("1.0.0", mark)
	loaded.Quarantined = 3
	report(2, loaded)
	require.Equal(t, row{state: "loaded", acknowledged: true, fresh: true, quarantined: 3, failed: base}, read("1.0.0"))
	loaded.Quarantined = 5
	report(3, loaded)
	require.Equal(t, 5, read("1.0.0").quarantined, "chỉ cộng phần thêm")
	loaded.Quarantined = 1
	report(4, loaded)
	require.Equal(t, 6, read("1.0.0").quarantined, "Agent đếm lại từ 0 thì số cũ không mất")
	report(5, failsAt("", "1.0.0", mark, brokePackage))
	require.Equal(t, row{state: "failed", quarantined: 6, failed: base.Add(5 * time.Minute)}, read("1.0.0"), "hỏng lần nữa là lỗi mới, chưa ai cho qua")
	report(6, failsAt("", "1.0.0", mark, brokeCrash))
	require.Equal(t, base.Add(6*time.Minute), read("1.0.0").failed, "lý do khác cũng là lỗi mới")
	require.Equal(t, uint32(1), l.rollout().GetReleased().GetNotRetrying())

	// Máy đã xin nạp lại theo quyết định mới: lỗi mang dấu cũ tới sau không đè lần thử đang chạy.
	l.exec(`UPDATE content_load SET state = 'loading', mark = mark + 10`)
	l.exec(`UPDATE content_release SET mark = mark + 10`)
	report(7, failsAt("", "1.0.0", mark, brokeEngine))
	require.Equal(t, "loading", read("1.0.0").state)

	// Lỗi có từ trước lần phát hành này là chuyện của lần khác; dấu lớn hơn dấu đang có thì ghi theo dấu đang có.
	l.chooseTrial(trialGroup)
	require.NoError(t, l.tryStart("1.1.0", false))
	trial := a.target().GetMark()
	report(8, failsAt("", "1.1.0", trial-1, brokeCrash))
	require.Empty(t, a.load("1.1.0"))
	report(9, failsAt("", "1.1.0", trial+500, brokeCrash))
	require.Equal(t, "failed/crash/0", a.load("1.1.0"))
	require.EqualValues(t, trial, l.count(`SELECT mark FROM content_load l JOIN content_release r USING (release_id, mark) WHERE r.version = '1.1.0'`))

	// Máy ngoài nhóm thử mà có sẵn bản đang thử thì không thuộc lần phát hành này.
	outside.say(runs("1.1.0", trial))
	require.Empty(t, outside.load("1.1.0"))
	l.requireNoErrors()
}

// TestContentStatusNeverStopsTheReader (ca 109; mục 25.1, 26.2): số quá lớn, dấu vô lý, phiên bản và lý do lạ được cắt hoặc bỏ, đếm
// lại, và tin của Máy kế tiếp vẫn được đọc. Status không có phần này thì mọi cột về NULL.
func TestContentStatusNeverStopsTheReader(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, true)
	l.stock("1.0.0")
	list := l.contentAgents(l.group("Kế toán", ""), 2)
	a, next := list[0], list[1]
	l.releaseAll("1.0.0")
	mark := a.target().GetMark()
	columns := func() string {
		t.Helper()
		var out string
		require.NoError(t, l.super.QueryRowContext(t.Context(), `
			SELECT concat_ws(' ', COALESCE(NULLIF(content_version, ''), CASE WHEN content_version = '' THEN 'trống' ELSE 'NULL' END),
			       COALESCE((content_mark - $2)::text, 'NULL'), COALESCE((content_seen - $2)::text, 'NULL'),
			       COALESCE(content_quarantined::text, 'NULL'), COALESCE(content_crashes::text, 'NULL'), content_at IS NOT NULL)
			FROM agent_status_report WHERE agent_id = $1`, a.id, mark).Scan(&out))
		return out
	}

	huge := runs("1.0.0", mark)
	huge.Quarantined, huge.Crashes = math.MaxUint32, math.MaxUint32
	for range 3 {
		a.say(huge)
	}
	require.Equal(t, "1.0.0 0 0 100000 100 t", columns())
	require.Equal(t, 100_000, l.count(`SELECT quarantined FROM content_load WHERE agent_id = $1`, a.id))
	next.say(runs("1.0.0", mark))
	require.Equal(t, "loaded/-/0", next.load("1.0.0"))

	a.say(&uplink.ContentStatus{LoadedVersion: "1.0.0", ActedMark: math.MaxInt64, SeenMark: math.MaxInt64})
	require.Equal(t, "1.0.0 NULL NULL 0 0 t", columns(), "dấu ở tương lai xa thì không nhận: nó sẽ đẩy mọi dấu sau này đi theo")
	require.EqualValues(t, 2, l.ignored("future_mark"))
	a.say(&uplink.ContentStatus{LoadedVersion: "1.0.0", ActedMark: mark, SeenMark: mark + 7})
	require.Equal(t, "1.0.0 0 7 0 0 t", columns())
	require.EqualValues(t, 1, l.ignored("newer_mark"), "Máy đã thấy một dấu server chưa cấp: database vừa về bản cũ")
	a.say(&uplink.ContentStatus{LoadedVersion: "bản lạ\x00", ActedMark: mark, SeenMark: mark, Quarantined: 4})
	require.Equal(t, "NULL NULL 0 NULL NULL f", columns())
	a.say(&uplink.ContentStatus{SeenMark: mark, FailedVersion: "1.0.0-x", FailedMark: mark, Failure: brokeCrash})
	require.Equal(t, "trống 0 0 0 0 t", strings.Replace(columns(), fmt.Sprint(-mark), "0", 1), "chưa có bộ nhận diện khác với không báo")
	require.EqualValues(t, 2, l.ignored("version"))
	a.say(&uplink.ContentStatus{FailedVersion: "1.0.0", FailedMark: math.MinInt64, Failure: 99, Detail: []byte("x\x00\xff")})
	require.Equal(t, "loaded/-/0", a.load("1.0.0"), "dấu âm không thuộc lần phát hành nào")
	a.say(&uplink.ContentStatus{FailedVersion: "1.0.0", FailedMark: math.MaxInt64, Failure: 99, Detail: []byte(strings.Repeat("ký tự\x00\xff", 1000))})
	require.Equal(t, "failed/other/0", a.load("1.0.0"))
	require.EqualValues(t, 2, l.ignored("failure"))
	require.Equal(t, contract.ContentFailureOther, a.shown().GetFailure())
	require.NotEmpty(t, a.shown().GetDetail())

	a.say(nil)
	require.Equal(t, "NULL NULL NULL NULL NULL f", columns())
	next.say(runs("1.0.0", mark))
	l.requireNoErrors()
}

// TestSteadyRunStartsOverAfterAGap (mục 26.2, 26.4): content_steady_from là lúc Máy bắt đầu báo đều cùng một bản. Đổi bản, hụt tin
// quá 5 phút hay đồng hồ lùi thì tính lại từ đầu.
func TestSteadyRunStartsOverAfterAGap(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, true)
	a := l.contentAgents(l.group("Kế toán", ""), 1)[0]
	base := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
	for _, step := range []struct {
		name    string
		at      time.Duration
		content *uplink.ContentStatus
		want    time.Duration // Mốc báo đều sau Status này; âm là không có.
	}{
		{"tin đầu", 0, runs("1.0.0", 1), 0},
		{"một phút sau", time.Minute, runs("1.0.0", 1), 0},
		{"đúng 5 phút", 6 * time.Minute, runs("1.0.0", 1), 0},
		{"hụt quá 5 phút", 11*time.Minute + time.Second, runs("1.0.0", 1), 11*time.Minute + time.Second},
		{"đổi bản", 12 * time.Minute, runs("1.1.0", 2), 12 * time.Minute},
		{"đồng hồ lùi", 10 * time.Minute, runs("1.1.0", 2), 10 * time.Minute},
		{"thôi báo", 13 * time.Minute, nil, -1},
		{"báo lại", 14 * time.Minute, runs("1.1.0", 2), 14 * time.Minute},
	} {
		a.at = base.Add(step.at)
		a.say(step.content)
		var from sql.NullTime
		require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT content_steady_from FROM agent_status_report WHERE agent_id = $1`, a.id).Scan(&from))
		require.Equal(t, step.want >= 0, from.Valid, step.name)
		if from.Valid {
			require.Equal(t, base.Add(step.want).UTC(), from.Time.UTC(), step.name)
		}
	}
}

// TestMachinePageKnowsEightContentStates (ca 65, 67, 92; mục 25.4, 28): từng trạng thái ở mục 28, "quá hạn" ở đúng 3 ngày, Máy vừa cài
// thì chưa bị chê, bản đang tạm dừng thì so với bản trước.
func TestMachinePageKnowsEightContentStates(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, true)
	l.stock("1.0.0", "1.1.0", "1.2.0", "1.10.0")
	group := l.group("Kế toán", "")
	list := l.contentAgents(group, 3)
	a, old, second := list[0], list[1], list[2]
	l.exec(`UPDATE agent SET enrolled_at = now() - interval '30 days'`)
	require.Equal(t, contract.ContentNone, a.shown().GetState())
	l.releaseAll("1.0.0", "1.1.0")

	// Agent chưa từng khai mục này là chưa hỗ trợ, ngay ở phiên đầu; khai rồi thì chưa biết, tới Status đầu tiên.
	l.exec(`DELETE FROM agent_policy WHERE agent_id = $1`, old.id)
	old.open(scheduleSection)
	require.Equal(t, contract.ContentUnsupported, old.shown().GetState())
	require.Nil(t, old.target(), "không gửi mục Agent không khai")
	old.open(scheduleSection, contentSection)
	require.Equal(t, contract.ContentUnknown, old.shown().GetState())
	first, mark := l.rollout().GetPrevious(), a.target().GetMark()
	require.Equal(t, "1.0.0", first.GetVersion())
	old.say(runs("1.0.0", mark-1))
	require.Equal(t, contract.ContentBehind, old.shown().GetState())
	old.open(scheduleSection) // Bản Agent mới vừa lùi về bản cũ.
	old.say(nil)
	require.Equal(t, contract.ContentUnsupported, old.shown().GetState())

	see := func(version string, acted int64) *am.MachineContent {
		t.Helper()
		a.say(runs(version, acted))
		return a.shown()
	}
	got := see("1.0.0", mark-1)
	require.Equal(t, []any{contract.ContentBehind, "1.0.0", "1.1.0", false}, []any{got.GetState(), got.GetVersion(), got.GetExpected(), got.GetOverdue()})
	require.Equal(t, contract.ContentBehind, see("", 0).GetState(), "chưa có bộ nhận diện nào")
	require.NotNil(t, got.GetReportedAt())
	got = see("1.1.0", mark)
	require.Equal(t, []any{contract.ContentCurrent, "", false}, []any{got.GetState(), got.GetFailure(), got.GetOverdue()})
	require.Equal(t, contract.ContentAhead, see("1.10.0", mark).GetState(), "so từng số, không so chữ")
	// Giao lại cùng nội dung xoá báo cáo policy, nhưng bản đang chạy lấy từ Status nên trang không quên.
	require.NotNil(t, a.target())
	require.Equal(t, "1.10.0", a.shown().GetVersion())

	second.say(failsAt("1.0.0", "1.1.0", mark, brokeCrash))
	got = second.shown()
	require.Equal(t, []string{contract.ContentFailed, "1.0.0", contract.ContentFailureCrash}, []string{got.GetState(), got.GetVersion(), got.GetFailure()})

	// Quá hạn khi bản phát hành ra đã hơn 3 ngày và Máy cũng đã cài hơn 3 ngày.
	see("1.0.0", mark-1)
	since := func(d time.Duration) {
		t.Helper()
		l.exec(`UPDATE content_release SET effective_from = now() - make_interval(secs => $1) WHERE stage = 'released'`, d.Seconds())
	}
	since(3*24*time.Hour - time.Minute)
	require.False(t, a.shown().GetOverdue())
	since(3*24*time.Hour + time.Second)
	require.True(t, a.shown().GetOverdue())
	require.True(t, second.shown().GetOverdue(), "lỗi cũng tính quá hạn")
	l.exec(`UPDATE agent SET enrolled_at = now() - interval '1 day' WHERE agent_id = $1`, a.id)
	require.False(t, a.shown().GetOverdue(), "Máy cài hôm qua")
	l.exec(`UPDATE agent SET enrolled_at = now() - interval '30 days'`)

	// Bản đang phát hành bị tạm dừng: so với bản trước; không còn bản trước thì vẫn so với nó nhưng không chê Máy.
	l.pause("released")
	got = a.shown()
	require.Equal(t, []any{contract.ContentCurrent, "1.0.0"}, []any{got.GetState(), got.GetExpected()})
	require.Equal(t, contract.ContentAhead, see("1.1.0", mark).GetState())
	see("1.0.0", mark-1)
	l.exec(`UPDATE content_release SET stage = 'ended', ended_at = now(), ended_reason = 'replaced' WHERE stage = 'previous'`)
	got = a.shown()
	require.Equal(t, []any{contract.ContentBehind, "1.1.0", false}, []any{got.GetState(), got.GetExpected(), got.GetOverdue()})
	l.exec(`UPDATE content_release SET stage = 'previous', ended_at = NULL, ended_reason = NULL WHERE stage = 'ended'`)
	l.exec(`UPDATE content_release SET paused_at = NULL, paused_reason = NULL`)

	// Có lệnh rút Máy chưa làm theo thì nói chuyện đó trước mọi chuyện khác; rời rồi thì thôi.
	withdrawn := l.withdraw("1.0.0")
	require.Equal(t, contract.ContentWithdrawn, see("1.1.0", mark).GetState())
	require.Equal(t, contract.ContentWithdrawn, see("1.10.0", mark).GetState())
	require.Equal(t, contract.ContentCurrent, see("1.0.0", mark-1).GetState(), "không cao hơn 1.0.0 thì lệnh không nói tới nó")
	require.NoError(t, l.tryStart("1.1.0", true))
	again := a.target().GetMark()
	require.Greater(t, again, withdrawn)
	require.Equal(t, contract.ContentCurrent, see("1.1.0", again).GetState(), "dùng theo quyết định mới hơn lệnh rút")

	// Máy đang trong nhóm thử được đánh dấu, và lọc theo giá trị lạ là 400.
	l.chooseTrial(group)
	require.NoError(t, l.tryStart("1.2.0", false))
	require.True(t, a.shown().GetInTrial())
	require.Equal(t, "1.1.0", a.shown().GetExpected(), "vẫn so với bản đang phát hành")
	_, err := l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: commandActor("read_only"), ContentState: "la"})
	requireCommandError(t, err, codes.InvalidArgument, iam.InvalidRequest)
	l.exec(`UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1`, old.id)
	require.NotContains(t, l.inState(contract.ContentUnsupported), old.id)
	ended, err := l.admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: old.id})
	require.NoError(t, err)
	require.Nil(t, ended.GetMachine().GetContent())

	// Số đo đếm đúng như trang.
	require.NoError(t, agentmanagement.NewContentCounter(l.runtime, nil, l.metrics).Count(t.Context()))
	for _, state := range contract.ContentStates {
		require.EqualValues(t, len(l.inState(state)), l.counter("edr_agent_management_content_machines", state), state)
	}
	l.requireNoErrors()
}

// fleet nạp n bản cài vào group bằng vài câu SQL, mỗi bản có phiên hiện hành và khai mục bộ nhận diện. Trả ID của chúng.
func (l *contentLab) fleet(group string, n int) []string {
	l.t.Helper()
	ids := make([]string, n)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	tx, err := l.super.BeginTx(l.t.Context(), nil)
	require.NoError(l.t, err)
	defer func() { _ = tx.Rollback() }()
	for _, query := range []string{
		`SET LOCAL session_replication_role = replica`, // Bỏ khoá ngoại tới token, như machines().
		`INSERT INTO machine SELECT id, id::text, 'verified' FROM unnest($1::uuid[]) AS id`,
		`INSERT INTO agent (agent_id, install_id, public_key_sha256, group_id, enrolled_with_token_id, machine_guid, hostname,
		                    os_version, agent_version, enroll_response, machine_id, lifecycle)
		 SELECT id, gen_random_uuid(), decode(repeat('00', 32), 'hex'), $2, gen_random_uuid(), id::text, 'MAY-' || lpad((n % 1000)::text, 4, '0'), 'w', '1.0.0', '', id, 'active'
		 FROM unnest($1::uuid[]) WITH ORDINALITY AS list(id, n)`, // Tên lặp lại, để phân trang phải dựa vào cả ID.
		`INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after)
		 SELECT 'a' || replace(id::text, '-', ''), id, now() - interval '1 day', now() + interval '1 year' FROM unnest($1::uuid[]) AS id`,
		`INSERT INTO agent_session (session_id, agent_id, certificate_serial_hex, gateway_service, gateway_instance_id, opened_at, last_seen_at)
		 SELECT gen_random_uuid(), id, 'a' || replace(id::text, '-', ''), 'agent-gateway', 'g', now() - interval '1 hour', now()
		 FROM unnest($1::uuid[]) AS id`,
		`INSERT INTO agent_policy (agent_id, section, supported, reported_at) SELECT id, 'content', true, now() FROM unnest($1::uuid[]) AS id`,
	} {
		args := []any{}
		for i, arg := range []any{ids, group} {
			if strings.Contains(query, fmt.Sprintf("$%d", i+1)) {
				args = append(args, arg)
			}
		}
		_, err := tx.ExecContext(l.t.Context(), query, args...)
		require.NoError(l.t, err, query)
	}
	require.NoError(l.t, tx.Commit())
	return ids
}

// TestMachinesOfAReleaseArePaged (ca 73; mục 25.2, 31): danh sách 3.000 Máy của một lần phát hành đi hết các trang không sót, không
// lặp, lọc được theo trạng thái; Máy ngoài phạm vi chỉ có số.
func TestMachinesOfAReleaseArePaged(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	l.stock("1.0.0")
	near, far := l.group("Kế toán", ""), l.group("Kinh doanh", "")
	inside, outside := l.fleet(near, 2_000), l.fleet(far, 1_000)
	l.releaseAll("1.0.0")
	release := l.rollout().GetReleased().GetReleaseId()
	l.exec(`INSERT INTO content_load (release_id, agent_id, state, mark, first_asked_at, asked_at, loaded_at, failed_at, failure, detail)
	        SELECT $1, id, CASE n % 3 WHEN 0 THEN 'loaded' WHEN 1 THEN 'failed' ELSE 'loading' END, 1, now(), now(),
	               CASE WHEN n % 3 = 0 THEN now() END, CASE WHEN n % 3 = 1 THEN now() END, CASE WHEN n % 3 = 1 THEN 'storage' END, CASE WHEN n % 3 = 1 THEN 'đĩa đầy' END
	        FROM unnest($2::uuid[]) WITH ORDINALITY AS list(id, n)`, release, append(append([]string{}, inside...), outside...))
	l.exec(`UPDATE agent SET lifecycle = 'uninstalled' WHERE agent_id = $1`, inside[0])

	walk := func(actor *am.AdminActor, state string) (map[string]*am.ContentLoad, uint32) {
		t.Helper()
		got, names := map[string]*am.ContentLoad{}, []string{}
		req := &am.ListContentLoadsRequest{Actor: actor, ReleaseId: release, State: state, Limit: 100}
		for {
			page, err := l.content.ListContentLoads(t.Context(), req)
			require.NoError(t, err)
			for _, item := range page.GetItems() {
				require.NotContains(t, got, item.GetMachineId(), "lặp qua hai trang")
				got[item.GetMachineId()] = item
				names = append(names, item.GetHostname())
			}
			if req.Cursor = page.GetNextCursor(); req.Cursor == "" {
				require.IsIncreasing(t, append([]string{""}, compact(names)...))
				return got, page.GetOutsideScope()
			}
		}
	}
	all, hidden := walk(commandActor("read_only"), "")
	require.Len(t, all, 3_000)
	require.Zero(t, hidden)
	require.True(t, all[inside[0]].GetGone(), "đã gỡ thì vẫn là chuyện của lần phát hành này")
	require.False(t, all[inside[1]].GetGone())
	scoped, hidden := walk(commandActor("read_only", near), contract.ContentLoadFailed)
	require.Len(t, scoped, 667)
	require.EqualValues(t, 333, hidden)
	for _, item := range scoped {
		require.Equal(t, []string{contract.ContentLoadFailed, contract.ContentFailureStorage, "đĩa đầy", "Kế toán"},
			[]string{item.GetState(), item.GetFailure(), item.GetDetail(), item.GetGroup().GetName()})
		require.NotNil(t, item.GetChangedAt())
	}

	for name, req := range map[string]*am.ListContentLoadsRequest{
		"ID sai": {ReleaseId: "x"}, "trạng thái lạ": {ReleaseId: release, State: "la"}, "limit": {ReleaseId: release, Limit: 101},
		"cursor": {ReleaseId: release, Cursor: "x"},
	} {
		req.Actor = commandActor("read_only")
		_, err := l.content.ListContentLoads(t.Context(), req)
		requireCommandError(t, err, codes.InvalidArgument, iam.InvalidRequest)
		require.Equal(t, codes.InvalidArgument, status.Code(err), name)
	}
	_, err := l.content.ListContentLoads(t.Context(), &am.ListContentLoadsRequest{Actor: commandActor("read_only"), ReleaseId: uuid.NewString()})
	require.Equal(t, codes.NotFound, status.Code(err))
}

// compact bỏ các tên đứng liền nhau mà giống nhau.
func compact(names []string) []string {
	out := names[:0:0]
	for i, name := range names {
		if i == 0 || name != names[i-1] {
			out = append(out, name)
		}
	}
	return out
}

// TestContentQueriesAtTenThousandMachines (ca 76): mỗi câu ở mục 23, 26 và 28 với 10.000 Máy, một nửa đang thử. Ngưỡng thiết kế là 1
// giây trên máy không tải; bài chỉ đòi xong trong 5 giây, là hạn API Gateway đặt cho một lời gọi, và ghi số đo vào log.
func TestContentQueriesAtTenThousandMachines(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, true)
	l.stock("1.0.0", "1.1.0", "1.2.0")
	trialGroup, other := l.group("Nhóm thử", ""), l.group("Kế toán", "")
	l.fleet(l.group("Nhóm con", trialGroup), 5_000)
	l.fleet(other, 5_000)
	agents := l.contentAgents(other, 1)
	l.releaseAll("1.0.0", "1.1.0")
	l.chooseTrial(trialGroup)
	require.NoError(t, l.tryStart("1.2.0", false))
	l.exec(`INSERT INTO agent_status_report (agent_id, queue_epoch, record_seq, received_at, content_version, content_mark, content_seen, content_at)
	        SELECT agent_id, decode(repeat('00', 16), 'hex'), 1, now(), '1.' || (random() * 2)::int || '.0', 1, 1, now() FROM agent WHERE agent_id <> $1`, agents[0].id)
	l.exec(`INSERT INTO content_load (release_id, agent_id, state, mark, first_asked_at, asked_at, loaded_at)
	        SELECT release_id, agent_id, 'loaded', mark, now(), now(), now() FROM content_release, agent WHERE stage = 'trial'`)
	// Hai trăm lần phát hành đã bị rút: trạng thái của mỗi Máy hỏi chúng.
	l.exec(`INSERT INTO content_release (version, manifest_sha256, origin, stage, first_mark, mark, content, started_at, started_by, started_by_name,
	                                     released_at, effective_from, bad_at, withdraw_mark, withdraw_above, ended_at, ended_reason)
	        SELECT '0.' || n || '.0', sha256('x'), 'release', 'ended', n, n, '', now() - interval '1 year', gen_random_uuid(), 'lan',
	               now(), now(), now(), 1 + n, '0.1.0', now(), 'dropped' FROM generate_series(1, 200) AS n`)
	l.exec(`ANALYZE`) // Máy thật có thống kê; bảng vừa nạp thì chưa.

	timed := func(name string, call func(ctx context.Context) error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		begin := time.Now()
		require.NoError(t, call(ctx), name)
		t.Logf("%s: %s", name, time.Since(begin))
	}
	reader := commandActor("read_only")
	timed("tình hình phát hành", func(ctx context.Context) error {
		out, err := l.content.GetContentRollout(ctx, &am.GetContentRolloutRequest{Actor: reader})
		require.EqualValues(t, 5_000, out.GetRollout().GetTrial().GetMachines())
		require.EqualValues(t, 5_001, out.GetRollout().GetReleased().GetMachines())
		return err
	})
	timed("lịch sử phát hành", func(ctx context.Context) error {
		_, err := l.content.ListContentReleases(ctx, &am.ListContentReleasesRequest{Actor: reader, Limit: 100})
		return err
	})
	for _, state := range []string{"", contract.ContentBehind, contract.ContentWithdrawn} {
		timed("danh sách Máy lọc "+state, func(ctx context.Context) error {
			_, err := l.admin.ListMachines(ctx, &am.ListMachinesRequest{Actor: reader, Limit: 100, ContentState: state})
			return err
		})
	}
	timed("đếm Máy theo trạng thái", agentmanagement.NewContentCounter(l.runtime, nil, l.metrics).Count)
	timed("lấy policy của một Máy", func(ctx context.Context) error {
		_, err := l.policies.FetchPolicy(ctx, &am.FetchPolicyRequest{GatewayInstanceId: "g", Session: agents[0].session})
		return err
	})
	target := agents[0].target()
	timed("xin nạp", func(ctx context.Context) error {
		out, err := l.loads.RequestContentLoad(ctx, &am.RequestContentLoadRequest{GatewayInstanceId: "g", Session: agents[0].session,
			Version: target.GetVersion(), Mark: target.GetMark(), RunId: run(1)})
		require.True(t, out.GetProceed())
		return err
	})
	begin := time.Now()
	for range 20 {
		agents[0].say(runs(target.GetVersion(), target.GetMark()))
	}
	t.Logf("một Status qua Redpanda: %s", time.Since(begin)/20)
	// Ca xấu cho phép tìm lệnh rút: gần hai nghìn lệnh và không lệnh nào trúng Máy nào, nên không lệnh nào cho dừng sớm.
	l.exec(`UPDATE content_release SET withdraw_above = '1.2.0' WHERE withdraw_mark IS NOT NULL`)
	l.exec(`INSERT INTO content_release (version, manifest_sha256, origin, stage, first_mark, mark, content, started_at, started_by, started_by_name,
	                                     released_at, effective_from, bad_at, withdraw_mark, withdraw_above, ended_at, ended_reason)
	        SELECT '0.' || n || '.0', sha256('x'), 'release', 'ended', n, n, '', now() - interval '1 year', gen_random_uuid(), 'lan',
	               now(), now(), now(), n, '1.2.0', now(), 'dropped' FROM generate_series(1000, 2700) AS n`)
	l.exec(`ANALYZE content_release`)
	timed("đếm Máy, 1900 lệnh rút không trúng ai", agentmanagement.NewContentCounter(l.runtime, nil, l.metrics).Count)
	timed("danh sách Máy lọc bản cũ, 1900 lệnh rút", func(ctx context.Context) error {
		_, err := l.admin.ListMachines(ctx, &am.ListMachinesRequest{Actor: reader, Limit: 100, ContentState: contract.ContentBehind})
		return err
	})
	timed("phát hành ngay", func(ctx context.Context) error {
		_, err := l.content.ReleaseContentNow(ctx, &am.ReleaseContentNowRequest{Actor: commandActor("administrator"), Version: "1.2.0",
			Revision: l.rollout().GetRevision(), Reason: releaseReason})
		return err
	})
	l.requireNoErrors()
}
