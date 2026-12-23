package detectionengine_test

import (
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// TestSeedCreatesRunningRuleOnce kiểm luật mẫu chạy được ngay từ mốc đã cho, và chạy
// lại lệnh seed không đụng tới luật mà người dùng đã đổi, tắt hay xoá.
func TestSeedCreatesRunningRuleOnce(t *testing.T) {
	l := newLab(t, limits)
	rec := audit.New("detection-engine", slog.New(slog.DiscardHandler), prometheus.NewRegistry())
	sample := ledger.SampleRule{
		ID: uuid.New(), Name: "Luật mẫu", Description: "Xem dòng lệnh.", Query: "class_uid=1007", Severity: 4, RiskScore: 70,
		Attacks: []string{"T1105"}, Group: 24 * time.Hour, Cooldown: 5 * time.Minute,
	}
	seed := func(from time.Time) bool {
		t.Helper()
		created, err := l.Seed(t.Context(), sample, from, rec)
		require.NoError(t, err)
		return created
	}
	require.True(t, seed(mark))
	require.Equal(t, mark, l.live(t, sample.ID).From)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule.seed' AND object_id = $1 AND actor_type = 'system' AND outcome = 'success'`, sample.ID.String()))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule WHERE source = 'soc' AND trialled_at IS NULL`), "luật mẫu chưa từng chạy thử")

	l.step(t, ledger.Filters, hits("KT-01", 0, 3)...)
	got := l.messages(t, sample.ID)
	require.Len(t, got, 1)
	require.EqualValues(t, 3, got[0].Count)
	require.Equal(t, "Luật mẫu", got[0].Title)
	require.Equal(t, alertcontract.SourceRule, got[0].Source)
	require.Equal(t, 4, got[0].Severity)
	require.Equal(t, 70, got[0].RiskScore)
	require.Equal(t, []string{"T1105"}, got[0].Attacks)

	for _, change := range []string{
		`UPDATE rule SET mode = 'paused', resume_mode = 'alert', name = 'Tên người dùng đặt'`,
		`UPDATE rule SET deleted_at = now()`,
	} {
		l.exec(t, change)
		before := l.number(t, `SELECT hashtext(string_agg(r::text || t::text, '')) FROM rule r JOIN scan_task t USING (rule_id)`)
		require.False(t, seed(mark.Add(time.Hour)))
		require.Equal(t, before, l.number(t, `SELECT hashtext(string_agg(r::text || t::text, '')) FROM rule r JOIN scan_task t USING (rule_id)`))
	}
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events`), "không đổi gì thì không có bằng chứng mới")
}
