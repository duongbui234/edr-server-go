package detectionengine_test

import (
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/pipe"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// TestForwardRulesTurnAgentReportsIntoAlerts kiểm hai luật đi kèm server: phát hiện
// của lớp bảo vệ trên máy thành cảnh báo nguồn "endpoint" với mức độ của sự kiện, và
// can thiệp vào Agent thành cảnh báo nguồn "system" mức Cao (LLD 06.16 mục 3.4).
func TestForwardRulesTurnAgentReportsIntoAlerts(t *testing.T) {
	l := newLab(t, limits)
	rec := audit.New("detection-engine", slog.New(slog.DiscardHandler), prometheus.NewRegistry())
	created, err := l.EnsureForwardRules(t.Context(), mark, rec)
	require.NoError(t, err)
	require.Equal(t, 2, created)

	lot := l.claim(t, ledger.Filters)
	require.Len(t, lot.Rules, 2, "cùng mốc nên đi chung một lô")
	for _, r := range lot.Rules {
		query, err := pipe.Parse(r.Query)
		require.NoError(t, err, "truy vấn của luật đi kèm phải đọc được")
		_, err = pipe.Compile(query, r.EntityFields, r.Window)
		require.NoError(t, err, "trường thực thể của luật đi kèm phải hợp lệ")
	}
	s := l.slice(t, lot)
	// 1.000 tệp cùng loại trên một Máy. Một sự kiện mang mức 6 của OCSF, cao hơn bốn
	// mức của cảnh báo.
	device := program(t, lot, ledger.DeviceAlertRuleID, hits(`["may-1","trojan"]`, 0, 1000))
	for i := range device {
		device[i].Severity = 2
	}
	device[500].Severity = 6
	tamper := program(t, lot, ledger.TamperRuleID, hits(`["may-1","synthetic"]`, 1000, 1001))
	tamper[0].Severity, tamper[0].Disposition = 1, 0 // Vector ghi can thiệp ở mức "thông tin".
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), s, eventread.Result{Matches: append(device, tamper...)}))

	got := l.messages(t, ledger.DeviceAlertRuleID)
	require.Len(t, got, 1)
	require.Equal(t, "Cảnh báo tại máy", got[0].Title)
	require.Equal(t, alertcontract.SourceEndpoint, got[0].Source)
	require.EqualValues(t, 1000, got[0].Count)
	require.False(t, got[0].Partial)
	require.Equal(t, alertcontract.SeverityCritical, got[0].Severity)
	require.Equal(t, []string{"edr.agent_id", "finding_info.types"}, got[0].EntityFields)

	got = l.messages(t, ledger.TamperRuleID)
	require.Len(t, got, 1)
	require.Equal(t, "Can thiệp Agent", got[0].Title)
	require.Equal(t, alertcontract.SourceSystem, got[0].Source)
	require.Equal(t, alertcontract.SeverityHigh, got[0].Severity)
	require.Equal(t, []string{"edr.agent_id", "edr.tamper_type"}, got[0].EntityFields)

	// Lần khởi động sau không tạo lại, không bật lại luật người dùng đã tạm dừng và
	// không dời mốc.
	l.exec(t, `UPDATE rule SET mode = 'paused', resume_mode = 'alert' WHERE rule_id = $1`, ledger.TamperRuleID)
	created, err = l.EnsureForwardRules(t.Context(), mark.Add(time.Hour), rec)
	require.NoError(t, err)
	require.Zero(t, created)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule WHERE rule_id = $1 AND mode = 'paused'`, ledger.TamperRuleID))
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'live' AND scan_from >= $1 AND live_since = $1`, mark))
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule.seed' AND actor_type = 'system'`))
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM rule WHERE source = 'system'`), "nguồn system làm server từ chối sửa")
}

// TestForwardRulesOneFailureDoesNotBlockTheOther kiểm một luật đi kèm không tạo
// được thì luật còn lại vẫn được tạo: mất cả hai là không phát hiện nào của Agent
// thành cảnh báo, chỉ vì lỗi của một luật.
func TestForwardRulesOneFailureDoesNotBlockTheOther(t *testing.T) {
	l := newLab(t, limits)
	rec := audit.New("detection-engine", slog.New(slog.DiscardHandler), prometheus.NewRegistry())
	// Database từ chối đúng luật đầu tiên trong danh sách.
	l.exec(t, `CREATE FUNCTION reject_device_rule() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'từ chối để thử' USING ERRCODE = '23514'; END $$`)
	l.exec(t, `CREATE TRIGGER reject_device_rule BEFORE INSERT ON rule FOR EACH ROW
		WHEN (NEW.rule_id = '`+ledger.DeviceAlertRuleID.String()+`') EXECUTE FUNCTION reject_device_rule()`)

	created, err := l.EnsureForwardRules(t.Context(), mark, rec)
	require.ErrorContains(t, err, "Cảnh báo tại máy")
	require.Equal(t, 1, created)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule WHERE rule_id = $1`, ledger.TamperRuleID))
}
