package detectionengine_test

// Luật "Tình trạng phát hiện" (06.16 mục 8.3): Detection engine tự báo khi việc phát
// hiện gặp sự cố. Test đọc bản tin trong outbox, tức thứ Alert Management sẽ nhận.

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// newHealthLab là newLab đã có luật "Tình trạng phát hiện", như một engine vừa khởi động.
// Mốc đổi cửa sổ gộp đặt cách giờ hiện tại 12 giờ, để hai lần báo trong một test không
// rơi vào hai cửa sổ khác nhau.
func newHealthLab(t *testing.T, opts ledger.Options) *lab {
	t.Helper()
	opts.GroupStart = time.Duration((time.Now().UTC().Hour()+12)%24) * time.Hour
	l := newLab(t, opts)
	recorder := audit.New(detectionengine.Name, slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	_, err := l.EnsureHealthRule(t.Context(), recorder)
	require.NoError(t, err)
	return l
}

// health trả các bản tin "Tình trạng phát hiện", theo thứ tự tạo.
func (l *lab) health(t *testing.T) []alertcontract.Message {
	t.Helper()
	return l.messages(t, ledger.HealthRuleID)
}

// requireHealth kiểm những gì mọi cảnh báo tình trạng đều có, rồi trả bản tin.
//
// Tham số field là "edr.rule_id" khi sự cố thuộc về một luật, "edr.check" khi thuộc về
// cả hệ thống; value là đối tượng gặp lỗi.
func requireHealth(t *testing.T, m alertcontract.Message, field, value string) alertcontract.Message {
	t.Helper()
	require.Equal(t, alertcontract.SourceSystem, m.Source)
	require.Equal(t, ledger.HealthRuleID, m.RuleID)
	require.Equal(t, alertcontract.SeverityMedium, m.Severity)
	require.Equal(t, []string{field}, m.EntityFields)
	require.Equal(t, value, m.EntityValue)
	require.EqualValues(t, 1, m.Count)
	require.NotEmpty(t, m.Title)
	require.NotEmpty(t, m.Description, "người nhận phải biết xem gì tiếp")
	require.Empty(t, m.Agents, "không thuộc về Máy nào")
	require.Empty(t, m.Evidence)
	require.WithinDuration(t, time.Now(), m.FirstSeen, time.Minute)
	return m
}

// TestSkippedSliceRaisesOneHealthAlert kiểm luật lỗi tới mức bỏ lát thì có một cảnh báo
// về luật đó; bỏ lát tiếp trong 1 giờ không thêm bản tin; hết 1 giờ mà không có lỗi mới
// thì cũng không, và chỉ lỗi mới mới cập nhật cảnh báo.
func TestSkippedSliceRaisesOneHealthAlert(t *testing.T) {
	l := newHealthLab(t, limits)
	id := l.rule(t, spec{})
	for range 9 {
		l.fail(t, ledger.Filters, broken)
	}
	require.Empty(t, l.health(t), "chưa bỏ lát nào")

	l.fail(t, ledger.Filters, broken) // Lần thứ 10: bỏ lát.
	got := l.health(t)
	require.Len(t, got, 1)
	first := requireHealth(t, got[0], "edr.rule_id", id.String())
	require.Contains(t, first.Title, "Dò mật khẩu", "tiêu đề nói luật nào")
	require.False(t, first.Update)

	l.fail(t, ledger.Filters, broken)
	require.Len(t, l.health(t), 1, "chưa đủ 1 giờ")
	require.Zero(t, l.passCooldown(t), "không có phần nào nằm chờ để gửi sau")
	require.Len(t, l.health(t), 1, "hết 1 giờ mà không có lỗi mới thì không có bản tin mới")

	l.fail(t, ledger.Filters, broken)
	got = l.health(t)
	require.Len(t, got, 2)
	second := requireHealth(t, got[1], "edr.rule_id", id.String())
	require.True(t, second.Update)
	require.Equal(t, first.AlertID, second.AlertID)
}

// TestUncoveredRuleRaisesHealthAlert kiểm luật không xét được đủ sự kiện thì có cảnh báo
// về nó: phải đọc gọn, chạm trần thứ nhất của ngày, hoặc đã ngừng lưu vì trần thứ hai.
func TestUncoveredRuleRaisesHealthAlert(t *testing.T) {
	t.Run("lát đọc gọn", func(t *testing.T) {
		t.Parallel()
		l := newHealthLab(t, limits)
		id := l.rule(t, spec{})
		lot := l.claim(t, ledger.Filters)
		s := l.slice(t, lot)
		s.To, s.Compact = s.From.Add(time.Second), true
		require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), s, eventread.Result{}))

		got := l.health(t)
		require.Len(t, got, 1)
		require.Contains(t, requireHealth(t, got[0], "edr.rule_id", id.String()).Title, "chưa phủ hết")
	})

	t.Run("hết ngân sách ngày", func(t *testing.T) {
		t.Parallel()
		opts := limits
		opts.DailyMatches = 5
		l := newHealthLab(t, opts)
		id := l.rule(t, spec{})
		l.step(t, ledger.Filters, hits("KT-01", 0, 4)...)
		require.Empty(t, l.health(t), "còn trong ngân sách")

		l.step(t, ledger.Filters, hits("KT-01", 4, 6)...) // Chạm 5.
		got := l.health(t)
		require.Len(t, got, 1)
		requireHealth(t, got[0], "edr.rule_id", id.String())

		l.passCooldown(t)
		l.step(t, ledger.Filters)
		require.Len(t, l.health(t), 1, "không còn sự kiện khớp nào bị hạn chế thì không báo thêm")
	})

	t.Run("đã ngừng lưu tới hết ngày", func(t *testing.T) {
		t.Parallel()
		opts := limits
		opts.DailyMatches = 2
		l := newHealthLab(t, opts)
		l.rule(t, spec{})
		l.step(t, ledger.Filters, hits("KT-01", 0, 6)...) // Trần cuối là 4.
		require.Len(t, l.health(t), 1)

		l.passCooldown(t)
		l.step(t, ledger.Filters) // Lát sau không có kết quả nhưng luật vẫn mù tới hết ngày.
		require.Len(t, l.health(t), 2)
	})

	t.Run("luật Chạy thử dưới trần cuối", func(t *testing.T) {
		t.Parallel()
		opts := limits
		opts.DailyMatches = 2
		l := newHealthLab(t, opts)
		l.rule(t, spec{mode: "trial"})
		l.step(t, ledger.Filters, hits("KT-01", 0, 3)...)
		require.Empty(t, l.health(t), "Chạy thử không có trần mỗi cảnh báo nên chưa mất gì")
	})
}

// healthTitled trả các bản tin tình trạng có tiêu đề chứa part, để test tách hai sự cố
// xảy ra cùng lúc trên một luật.
func (l *lab) healthTitled(t *testing.T, part string) []alertcontract.Message {
	t.Helper()
	return slices.DeleteFunc(l.health(t), func(m alertcontract.Message) bool { return !strings.Contains(m.Title, part) })
}

// TestExpiredDataRaisesHealthAlert kiểm dữ liệu quá hạn lưu trước khi được quét thì có
// cảnh báo về luật: lát đọc tới muộn, hoặc đoạn chờ quyết không ai quyết tới lúc hết hạn.
func TestExpiredDataRaisesHealthAlert(t *testing.T) {
	const expired = "hết hạn"
	t.Run("lát đã quá hạn lưu khi được đọc", func(t *testing.T) {
		t.Parallel()
		l := newHealthLab(t, limits)
		id := l.rule(t, spec{})
		l.horizon.ShortestRetention = 7 * 24 * time.Hour // Kho giả đứng ở mark+10 ngày, nên mốc của luật đã quá hạn.
		l.step(t, ledger.Filters)

		got := l.healthTitled(t, expired)
		require.Len(t, got, 1)
		requireHealth(t, got[0], "edr.rule_id", id.String())
	})

	t.Run("đoạn chờ quyết quá hạn lưu", func(t *testing.T) {
		t.Parallel()
		l := newHealthLab(t, limits)
		id := l.rule(t, spec{})
		lot := l.claim(t, ledger.Filters)
		s := l.slice(t, lot)
		s.To, s.Compact = s.From.Add(time.Second), true // Sinh một khoảng overflow chờ quyết.
		require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), s, eventread.Result{}))
		require.Empty(t, l.healthTitled(t, expired))

		horizon := func(context.Context) (eventread.Horizon, error) {
			h := l.horizon
			h.LongestRetention = time.Hour
			return h, nil
		}
		swept, err := l.Cleanup(t.Context(), horizon)
		require.NoError(t, err)
		require.EqualValues(t, 1, swept.Lost)

		got := l.healthTitled(t, expired)
		require.Len(t, got, 1)
		requireHealth(t, got[0], "edr.rule_id", id.String())
	})
}

// TestStoreClockSteppedBackRaisesHealthAlert kiểm cả ba nơi đưa mốc về trước khi đồng hồ
// kho lùi đều báo: lượt quét, vòng canh mốc và việc đổi chế độ.
func TestStoreClockSteppedBackRaisesHealthAlert(t *testing.T) {
	back := mark.Add(-time.Minute) // Mốc an toàn thấp hơn mốc của luật đang chạy.
	for name, see := range map[string]func(*testing.T, *lab){
		"lượt quét thấy": func(t *testing.T, l *lab) {
			lot := l.claim(t, ledger.Filters)
			l.safeAt(back)
			_, err := lot.Slice(l.horizon)
			require.ErrorIs(t, err, ledger.ErrStoreClockBack)
			require.NoError(t, l.Rewind(t.Context(), lot, l.horizon.Safe))
		},
		"vòng canh mốc thấy": func(t *testing.T, l *lab) {
			l.safeAt(back)
			_, rewound, err := l.WatchMarks(t.Context(), func(context.Context) (eventread.Horizon, error) { return l.horizon, nil })
			require.NoError(t, err)
			require.True(t, rewound)
		},
		"đổi chế độ thấy": func(t *testing.T, l *lab) {
			api := serveRules(t, l)
			draft := api.draft(t, filterRule())
			l.safeAt(back)
			_, err := api.setMode(t, analyst(), draft, dev1.RuleMode_RULE_MODE_TRIAL)
			require.NoError(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newHealthLab(t, limits)
			l.rule(t, spec{})
			see(t, l)

			got := l.health(t)
			require.Len(t, got, 1, "một sự cố, một bản tin: mốc vừa lùi không tính là đang chậm")
			requireHealth(t, got[0], "edr.check", "clock")
		})
	}
}

// TestRuleBehindStoreClockRaisesHealthAlert kiểm mốc của luật đang chạy chậm hơn giờ kho
// quá một chu kỳ cộng 60 giây thì có cảnh báo, gộp một mục cho cả hệ thống; đuổi kịp rồi
// thì không còn bản tin nào.
func TestRuleBehindStoreClockRaisesHealthAlert(t *testing.T) {
	l := newHealthLab(t, limits)
	l.rule(t, spec{every: 60})
	paused := l.rule(t, spec{})
	l.exec(t, `UPDATE rule SET mode = 'paused', resume_mode = 'alert' WHERE rule_id = $1`, paused)
	l.exec(t, `UPDATE scan_task SET state = 'stopped', scan_from = scan_from - interval '1 day' WHERE rule_id = $1`, paused)
	at := func(lag time.Duration) eventread.Horizon {
		h := l.horizon
		h.StoreNow = mark.Add(lag)
		return h
	}

	require.NoError(t, l.ReportLag(t.Context(), at(2*time.Minute)))
	require.Empty(t, l.health(t), "đúng một chu kỳ cộng 60 giây thì chưa chậm, và luật tạm dừng không tính")

	require.NoError(t, l.ReportLag(t.Context(), at(2*time.Minute+time.Second)))
	require.NoError(t, l.ReportLag(t.Context(), at(3*time.Minute)))
	got := l.health(t)
	require.Len(t, got, 1)
	requireHealth(t, got[0], "edr.check", "horizon")

	l.passCooldown(t)
	l.safeAt(mark.Add(3 * time.Minute))
	l.step(t, ledger.Filters) // Mốc đuổi kịp.
	require.NoError(t, l.ReportLag(t.Context(), at(3*time.Minute+time.Second)))
	require.Len(t, l.health(t), 1, "sự cố hết thì không có bản tin mới")
}

// TestHealthRuleIsAlwaysOnAndReadOnly kiểm luật "Tình trạng phát hiện": khởi động lại bao
// nhiêu lần cũng một luật, hiện trên trang Luật, không tạm dừng, không sửa, không thử,
// không quét lại được, và không lượt quét nào nhận nó. Không có RPC xoá luật.
func TestHealthRuleIsAlwaysOnAndReadOnly(t *testing.T) {
	l := newHealthLab(t, limits)
	created, err := l.EnsureHealthRule(t.Context(), audit.New(detectionengine.Name, slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry()))
	require.NoError(t, err)
	require.False(t, created, "lần khởi động sau không tạo luật thứ hai")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_version`))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule.seed' AND object_id = $1`, ledger.HealthRuleID.String()))

	api := serveRules(t, l)
	rule := api.only(t)
	require.Equal(t, ledger.HealthRuleID.String(), rule.GetRuleId())
	require.Equal(t, "system", rule.GetSource())
	require.Equal(t, dev1.RuleMode_RULE_MODE_ALERT, rule.GetMode())
	require.Empty(t, rule.GetContent().GetQuery())
	require.Nil(t, rule.GetHealth(), "không quét kho nên không có tình trạng chạy")

	for _, mode := range []dev1.RuleMode{dev1.RuleMode_RULE_MODE_PAUSED, dev1.RuleMode_RULE_MODE_TRIAL} {
		_, err := api.setMode(t, analyst(), rule, mode)
		refusedWith(t, err, "RULE_MODE_NOT_ALLOWED")
	}
	_, err = api.client.AddRuleVersion(t.Context(), &dev1.AddRuleVersionRequest{
		Actor: analyst(), RuleId: rule.GetRuleId(), ExpectedChangeSeq: rule.GetChangeSeq(), Content: filterRule(),
	})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	require.Equal(t, "RULE_NOT_EDITABLE", rpcerr.Reason(err))
	_, err = api.client.StartPreview(t.Context(), &dev1.StartPreviewRequest{Actor: analyst(), RuleId: rule.GetRuleId(), Days: 1})
	refusedWith(t, err, "RULE_NOT_RUNNABLE")
	_, err = api.client.StartRescan(t.Context(), &dev1.StartRescanRequest{
		Actor: analyst(), RuleId: rule.GetRuleId(), From: timestamppb.New(mark.Add(-time.Hour)), To: timestamppb.New(mark),
	})
	refusedWith(t, err, "RULE_NOT_RUNNING")

	for _, lane := range []ledger.Lane{ledger.Filters, ledger.Counts, ledger.Backfill, ledger.Previews} {
		lot, err := l.Claim(t.Context(), lane)
		require.NoError(t, err)
		require.Nil(t, lot, "luật không quét kho nên không bao giờ tự sinh sự cố về mình")
	}
}

// TestHoldsDownRaisesOneHealthAlert kiểm tình huống không lấy được phạm vi bị chặn thành
// một cảnh báo của cả hệ thống, báo lại trong vòng 1 giờ không thêm bản tin. Phép đo 5
// phút nằm ở dịch vụ và được TestHoldsWatchReportsAfterFiveMinutes kiểm.
func TestHoldsDownRaisesOneHealthAlert(t *testing.T) {
	l := newHealthLab(t, limits)
	require.NoError(t, l.ReportHoldsDown(t.Context()))
	require.NoError(t, l.ReportHoldsDown(t.Context()))
	got := l.health(t)
	require.Len(t, got, 1)
	requireHealth(t, got[0], "edr.check", "holds")
}
