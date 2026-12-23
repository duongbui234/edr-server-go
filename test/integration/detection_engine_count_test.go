package integration

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// countRule tạo một luật đếm đang bật cảnh báo với cửa sổ 10 phút, mốc là giờ hiện
// tại của kho. Chu kỳ 5 giây là chu kỳ ngắn nhất của luật đếm. cooldown 0 giây làm
// một lần đếm thừa lộ ra ngay trên topic. groupBy là trường sau by của câu, bên lưu
// luật ghi nó vào entity_fields.
func (l *engineLab) countRule(t *testing.T, query, groupBy string) uuid.UUID {
	t.Helper()
	id, from := uuid.New(), l.store.horizon(t).Horizon
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO rule (rule_id, source, name, mode, version) VALUES ($1, 'soc', 'Luật đếm thử', 'alert', 1)`, []any{id}},
		{`INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, entity_fields, group_seconds, cooldown_seconds, severity_id, risk_score, created_by)
			VALUES ($1, 1, 'pipe', $2, 5, 600, 'entity', ARRAY[$3], 86400, 0, 4, 70, 'test')`, []any{id, query, groupBy}},
		{`INSERT INTO scan_task (task_id, rule_id, kind, state, scan_from, live_since, version_since) VALUES ($1, $2, 'live', 'active', $3, $3, $3)`, []any{uuid.New(), id, from}},
	} {
		_, err := l.db.ExecContext(t.Context(), stmt.sql, stmt.args...)
		require.NoError(t, err)
	}
	return id
}

// failedLogonRow dựng một dòng events_raw: một lần đăng nhập sai của user từ ip, do
// Máy agent ghi lúc at.
func failedLogonRow(agent string, seq int64, at time.Time, user, ip string) eventStoreRow {
	row := testStoreRow(agent, uuid.NewSHA1(uuid.NameSpaceOID, []byte(agent)).String(), 1, seq, time.Now().UTC())
	row.Time, row.UserName = formatStoreTime(at), &user
	address := "::ffff:" + ip // Kho lưu IPv4 ở dạng này.
	row.SrcIP, row.Raw = &address, "{}"
	return row
}

// Ca 6 của LLD 06.16 mục 13, trên đúng đường của lab: ba bản ghi đăng nhập sai của
// kịch bản KT-05 → Event normalize → Event sink → kho → engine → topic alert, với luật
// đếm "từ 3 lần" theo IP nguồn.
func TestPasswordGuessingOnKT05BecomesOneAlert(t *testing.T) {
	requireEventNormalize(t)
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	kt05, marker := uuid.NewString(), uuid.NewString()
	// Kho dùng chung với test khác, và cùng seed cho cùng IP: chỉ đếm hai Máy của test này.
	rule := lab.countRule(t, fmt.Sprintf(`class_uid=3002 activity_id=1 status_id=2 edr.agent_id IN (%s, %s) | stats count by src_endpoint.ip | where count >= 3`, kt05, marker), "src_endpoint.ip")
	lab.start(t)

	items, err := agentsim.KT05Records(1)
	require.NoError(t, err)
	epoch, err := hex.DecodeString(goldenEpoch)
	require.NoError(t, err)
	group := uuid.NewSHA1(uuid.NameSpaceOID, []byte(kt05)).String()
	produceRawEnvelopes(t, rawEnvelope(kt05, group, "KT-05", epoch, time.Now().UnixMilli(), 1, items))

	messages := lab.waitCount(t, rule, 3)
	require.Len(t, messages, 1, "ba lần sai là một bản tin")
	m := messages[0]
	require.Equal(t, int64(3), m.Count)
	require.Equal(t, "Luật đếm thử", m.Title)
	require.Equal(t, alertcontract.SourceRule, m.Source)
	require.Equal(t, alertcontract.SeverityHigh, m.Severity, "luật đếm lấy mức độ của luật")
	require.Equal(t, 70, m.RiskScore)
	require.Equal(t, []string{"src_endpoint.ip"}, m.EntityFields)
	require.False(t, m.Update)
	require.Len(t, m.Agents, 1)
	require.Equal(t, "KT-05", m.Agents[0].Hostname)
	require.Contains(t, m.Observables, alertcontract.Observable{Name: "src_endpoint.ip", Type: alertcontract.ObservableIP, Value: m.EntityValue})
	var evidence []string
	for _, e := range m.Evidence {
		evidence = append(evidence, e.EventID.String())
	}
	require.ElementsMatch(t, []string{eventIDFor(kt05, goldenEpoch, 1, 1), eventIDFor(kt05, goldenEpoch, 1, 2), eventIDFor(kt05, goldenEpoch, 1, 3)}, evidence)

	// Đánh dấu bằng một cuộc dò khác, ghi kho sau: khi nó thành cảnh báo thì luật đã xét
	// thêm ít nhất một lát, và cuộc dò của KT-05 không có bản tin thứ hai.
	now := time.Now()
	for seq := range int64(3) {
		store.insertAsSink(t, failedLogonRow(marker, seq+1, now, "marker", "203.0.113.200"))
	}
	lab.waitCount(t, rule, 6)
	require.Len(t, aboutAgent(lab.alerts(t, rule), kt05), 1)

	lag, ok := lab.metric(t, "edr_detection_scan_duration_seconds", map[string]string{"type": "count"})
	require.True(t, ok)
	require.Positive(t, lag, "số đo của luật đếm tách khỏi luật lọc")
}

// Một IP dò nhiều Máy là một cảnh báo của IP đó, và một tài khoản viết hoa thường
// khác nhau là một cảnh báo của tài khoản đó (ticket 07).
func TestCountRuleAlertsOnWhatItCounts(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	hosts := []string{uuid.NewString(), uuid.NewString(), uuid.NewString()}
	quoted, err := json.Marshal(hosts) // ["a","b","c"] là đúng danh sách giá trị của IN khi đổi ngoặc.
	require.NoError(t, err)
	where := fmt.Sprintf(`class_uid=3002 status_id=2 edr.agent_id IN (%s)`, quoted[1:len(quoted)-1])
	byIP := lab.countRule(t, where+` | stats count by src_endpoint.ip | where count >= 3`, "src_endpoint.ip")
	byUser := lab.countRule(t, where+` | stats count by user.name | where count >= 3`, "user.name")
	lab.start(t)

	at := time.Now().Add(-time.Minute)
	for i, user := range []string{"Admin", "ADMIN", "admin"} {
		store.insertAsSink(t, failedLogonRow(hosts[i], 1, at.Add(time.Duration(i)*time.Second), user, "198.51.100.99"))
	}
	for rule, want := range map[uuid.UUID][2]string{byIP: {"src_endpoint.ip", "198.51.100.99"}, byUser: {"user.name", "admin"}} {
		messages := lab.waitCount(t, rule, 3)
		require.Len(t, messages, 1, want[0])
		require.Equal(t, []string{want[0]}, messages[0].EntityFields)
		require.Equal(t, want[1], messages[0].EntityValue)
		require.Len(t, messages[0].Agents, 3, want[0])
	}
}
