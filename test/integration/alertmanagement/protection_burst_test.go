package alertmanagement_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// Ca 15 và 46 của LLD 9.4: bản tin cảnh báo chung mang nhiều Máy của nhiều nhóm. Hai lô của một đợt vào một cảnh báo với số
// lần là số bản tin, gửi lại một lô không cộng thêm, và tài khoản chỉ có một nhóm thấy đúng Máy của nhóm mình.
func TestProtectionBurstAlertKeepsGroupScope(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	burst, opened := uuid.New(), baseDay
	// batch dựng bản tin của một lô như Agent Management gửi, với machines Máy thuộc group.
	batch := func(at time.Time, facts string, agents []alertcontract.Agent) alertcontract.Message {
		t.Helper()
		record, err := alertcontract.SystemAlert{Kind: alertcontract.KindAgentProtectionOffMany, OccurrenceID: uuid.New(),
			OccurredAt: at, GroupAt: opened, BurstID: burst, Agents: agents, Facts: facts}.Record()
		require.NoError(t, err)
		m, err := alertcontract.Decode(record)
		require.NoError(t, err)
		return m
	}
	machine := func(group uuid.UUID, hostname string) alertcontract.Agent {
		return alertcontract.Agent{ID: uuid.New(), GroupID: group, Hostname: hostname, LastSeen: opened}
	}
	mine, theirs := uuid.New(), uuid.New()
	first := batch(opened, "Bản tin đầu có 3 Máy: 3 lỗi vì driver không nạp được.",
		[]alertcontract.Agent{machine(mine, "KT-01"), machine(theirs, "KHO-01"), machine(theirs, "KHO-02")})
	// Lô sau của cùng đợt, hai ngày gộp sau giờ mở.
	second := batch(opened.Add(48*time.Hour), "Bản tin đầu có 1 Máy: 1 lỗi vì driver không nạp được.",
		[]alertcontract.Agent{machine(mine, "KT-02")})

	require.Equal(t, []alertmanagement.Result{alertmanagement.Created, alertmanagement.Updated, alertmanagement.Duplicate},
		l.apply(t, first, second, first))

	got, err := l.store.Get(t.Context(), alertmanagement.Scope{Groups: []uuid.UUID{mine}}, first.AlertID)
	require.NoError(t, err)
	require.EqualValues(t, 2, got.EventCount, "số lần là số bản tin, không phải số Máy")
	require.Equal(t, first.Description, got.Description, "giữ câu của bản tin đầu")
	require.True(t, got.OutsideScope, "còn Máy ngoài phạm vi")
	var names []string
	for _, a := range got.Agents {
		names = append(names, a.Hostname)
	}
	require.ElementsMatch(t, []string{"KT-01", "KT-02"}, names)

	all, err := l.store.Get(t.Context(), alertmanagement.Scope{All: true}, first.AlertID)
	require.NoError(t, err)
	require.Len(t, all.Agents, 4)
	require.False(t, all.OutsideScope)

	_, err = l.store.Get(t.Context(), alertmanagement.Scope{Groups: []uuid.UUID{uuid.New()}}, first.AlertID)
	require.ErrorIs(t, err, alertmanagement.ErrAlertNotFound, "nhóm không có Máy nào trong đợt thì không thấy")
}

// 200 Máy cùng tắt đi trong một bản tin, nên dòng khớp quy tắc email, vốn chụp số liệu lúc khớp lần đầu (06.19 mục 19), có
// đủ 200 Máy. Lô tới sau của cùng đợt không đổi con số đã chụp.
func TestProtectionBurstEmailCountsEveryMachineOfTheFirstMessage(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	rule := l.rule(t, nil)
	burst := uuid.New()
	// batch dựng bản tin của một lô gồm count Máy cùng một nhóm, tạo lúc này theo đồng hồ của bài thử.
	batch := func(count int) alertcontract.Message {
		t.Helper()
		now := l.clock.Now()
		agents := make([]alertcontract.Agent, count)
		for i := range agents {
			agents[i] = alertcontract.Agent{ID: uuid.New(), GroupID: groupA, Hostname: "KT", LastSeen: now}
		}
		record, err := alertcontract.SystemAlert{Kind: alertcontract.KindAgentProtectionOffMany, OccurrenceID: uuid.New(),
			OccurredAt: now, GroupAt: now, BurstID: burst, Agents: agents}.Record()
		require.NoError(t, err)
		m, err := alertcontract.Decode(record)
		require.NoError(t, err)
		return m
	}

	l.apply(t, batch(200))
	captured := `SELECT machine_count FROM email_match WHERE rule_id = $1`
	require.EqualValues(t, 200, l.number(t, captured, rule.GetRuleId()))

	l.apply(t, batch(30))
	require.EqualValues(t, 200, l.number(t, captured, rule.GetRuleId()), "dòng đã khớp giữ số liệu lúc khớp")
}

// Đ16 và mục 22.3 của LLD 9.4: cảnh báo lớp bảo vệ không gộp vào cảnh báo "Can thiệp Agent" của cùng Máy trong cùng ngày, và
// lọc theo bản cài của Máy, là điều liên kết "Cảnh báo của Máy này" ở trang Máy làm, thấy cả hai.
func TestProtectionAlertStaysApartFromTamperAlert(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	machine := uuid.New()
	agent := alertcontract.Agent{ID: uuid.New(), GroupID: groupA, Hostname: "KT-05", LastSeen: baseDay}
	tamperRule := uuid.MustParse("2936248d-3caf-4a03-a53f-209002431695") // Luật "Can thiệp Agent" của Detection engine.
	// Cảnh báo can thiệp như Detection engine gửi: gộp theo bản cài và loại can thiệp.
	tamper := newMessage(t, 1, func(m *alertcontract.Message) {
		entity := fmt.Sprintf(`["%s","disable_protection"]`, agent.ID)
		m.Source, m.RuleID, m.Title = alertcontract.SourceSystem, tamperRule, "Can thiệp Agent"
		m.EntityFields, m.EntityValue = []string{"edr.agent_id", "edr.tamper_type"}, entity
		m.AlertID = alertcontract.NewAlertID(tamperRule, baseDay, entity)
		m.Agents = []alertcontract.Agent{agent}
	})
	// Cảnh báo lớp bảo vệ của cùng Máy 15 phút sau, dựng bằng đúng code Agent Management dùng.
	record, err := alertcontract.SystemAlert{Kind: alertcontract.KindAgentProtectionOff, OccurrenceID: uuid.New(),
		OccurredAt: baseDay.Add(15 * time.Minute), MachineID: machine, Agent: agent,
		Facts: "Bị tắt: tắt trong phần cài đặt. Đã 15 phút không được bảo vệ."}.Record()
	require.NoError(t, err)
	off, err := alertcontract.Decode(record)
	require.NoError(t, err)

	require.Equal(t, []alertmanagement.Result{alertmanagement.Created, alertmanagement.Created}, l.apply(t, tamper, off))

	got, _, err := l.store.List(t.Context(), alertmanagement.Scope{All: true},
		alertmanagement.Filter{Agents: []uuid.UUID{agent.ID}}, alertmanagement.Cursor{}, 10)
	require.NoError(t, err)
	var rules []uuid.UUID
	for _, a := range got {
		rules = append(rules, a.RuleID)
		require.EqualValues(t, 1, a.EventCount, "không cảnh báo nào nuốt bản tin của cảnh báo kia")
	}
	require.ElementsMatch(t, []uuid.UUID{tamperRule, off.RuleID}, rules)
}
