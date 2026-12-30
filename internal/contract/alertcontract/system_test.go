package alertcontract

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// ID dùng chung cho các test về cảnh báo hệ thống.
var (
	testMachine = uuid.MustParse("1f2e3d4c-5b6a-4798-8190-a1b2c3d4e5f6")
	testAgent   = uuid.MustParse("7dcff4ce-3c1a-4a55-8f0b-4a9c2f1f7e11")
	testGroup   = uuid.MustParse("3b0e5a7c-1d2f-4c3b-9a8e-7f6d5c4b3a21")
	testUser    = uuid.MustParse("9f8e7d6c-5b4a-4392-8170-6f5e4d3c2b1a")
	testTime    = time.Date(2026, 12, 21, 2, 15, 0, 0, time.UTC) // 09:15 giờ Việt Nam.
)

// TestSystemAlertMessage kiểm bảng luật hệ thống ở 06.19 mục 3.2: tên,
// mức độ, và mỗi loại gộp theo đúng thứ đã chốt.
func TestSystemAlertMessage(t *testing.T) {
	agent := Agent{ID: testAgent, GroupID: testGroup, Hostname: "KT-05"}
	for _, tt := range []struct {
		name     string
		alert    SystemAlert
		rule     string
		title    string
		severity int
		risk     int
		field    string
		entity   uuid.UUID
	}{
		{"nhân bản gộp theo bản cài", SystemAlert{Kind: KindCloneSuspected, MachineID: testMachine, Agent: agent},
			"84fa1f64-31bf-42c3-94d2-557ab90bafa7", "Nghi Agent bị nhân bản", 4, 70, "edr.agent_id", testAgent},
		{"khoá tạm gộp theo tài khoản", SystemAlert{Kind: KindAccountLocked, UserID: testUser, Username: "an.nguyen"},
			"95cc45e3-2ee4-4615-ab55-058b2a4f2654", "Tài khoản quản trị bị khoá tạm", 3, 40, "user.uid", testUser},
		{"thay Agent gộp theo Máy", SystemAlert{Kind: KindAgentReplaced, MachineID: testMachine, Agent: agent},
			"0b161e30-34c1-404a-a85c-c566dba969d9", "Agent bị thay bằng bản cài mới", 2, 20, "edr.machine_id", testMachine},
		{"đăng ký mới gộp theo nhóm", SystemAlert{Kind: KindAgentEnrolled, MachineID: testMachine, Agent: agent},
			"cc71fce9-c65c-4873-baef-3e39b5d8a31b", "Agent mới đăng ký", 2, 10, "edr.group_id", testGroup},
		{"đăng ký mới không rõ nhóm gộp theo Máy", SystemAlert{Kind: KindAgentEnrolled, MachineID: testMachine, Agent: Agent{ID: testAgent}},
			"cc71fce9-c65c-4873-baef-3e39b5d8a31b", "Agent mới đăng ký", 2, 10, "edr.machine_id", testMachine},
		{"huỷ đăng ký gộp theo nhóm", SystemAlert{Kind: KindAgentUnenrolled, MachineID: testMachine, Agent: agent},
			"cb87146e-4eac-433e-9298-47c1fd406b5c", "Agent đã bị huỷ đăng ký", 2, 10, "edr.group_id", testGroup},
		{"gỡ đúng mã gộp theo nhóm", SystemAlert{Kind: KindAgentUninstalled, MachineID: testMachine, Agent: agent},
			"193b13e7-a502-4d54-b0a3-f6f211a94d79", "Agent đã gỡ bằng mã", 2, 10, "edr.group_id", testGroup},
		{"gỡ không có mã còn hạn gộp theo Máy", SystemAlert{Kind: KindAgentUninstalledWithoutCode, MachineID: testMachine, Agent: agent},
			"886f83e7-1a1f-4f3f-a7a2-e58f0d52c3fd", "Agent bị gỡ mà không có mã còn hạn", 4, 70, "edr.machine_id", testMachine},
		{"gỡ chưa đối chiếu được mã gộp theo Máy", SystemAlert{Kind: KindAgentUninstalledUnverified, MachineID: testMachine, Agent: agent},
			"67637743-5f72-4202-b3a7-e5ac748a3f29", "Agent đã gỡ, chưa đối chiếu được mã", 3, 40, "edr.machine_id", testMachine},
		{"mất lớp bảo vệ gộp theo Máy", SystemAlert{Kind: KindAgentProtectionOff, MachineID: testMachine, Agent: agent},
			"af8c476e-8598-4cbe-820f-bc9f1a07c1ac", "Lớp bảo vệ bị tắt hoặc lỗi quá 15 phút", 4, 70, "edr.machine_id", testMachine},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.alert.OccurrenceID, tt.alert.OccurredAt = uuid.New(), testTime
			m, err := tt.alert.Message()
			require.NoError(t, err)
			require.NoError(t, check(m, tt.alert.Agent.GroupID == uuid.Nil), "tên và mô tả có sẵn phải nằm trong giới hạn")

			rule := uuid.MustParse(tt.rule)
			require.Equal(t, rule, m.RuleID)
			require.Equal(t, SourceSystem, m.Source)
			require.Equal(t, tt.title, m.Title)
			require.Equal(t, tt.severity, m.Severity)
			require.Equal(t, tt.risk, m.RiskScore)
			require.Equal(t, []string{tt.field}, m.EntityFields)
			require.Equal(t, tt.entity.String(), m.EntityValue)
			require.Equal(t, NewAlertID(rule, time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC), tt.entity.String()), m.AlertID)
			require.Equal(t, tt.alert.OccurrenceID, m.OccurrenceID)
			require.Equal(t, int64(1), m.Count)
			require.Equal(t, 1, m.RuleVersion)
			require.Equal(t, testTime, m.CreatedAt, "lấy giờ của outbox, để lần gửi lại giống hệt lần đầu")

			if tt.alert.Kind == KindAccountLocked {
				require.Empty(t, m.Agents)
				require.Equal(t, []Observable{{Name: "user.name", Type: ObservableUser, Value: "an.nguyen"}}, m.Observables)
				return
			}
			want := tt.alert.Agent
			want.LastSeen = testTime
			require.Equal(t, []Agent{want}, m.Agents)
		})
	}
}

// TestSystemAlertDescriptionPutsFactsBeforeAction: mô tả là câu dữ kiện của lần này rồi tới việc cần làm (LLD 9.4 mục
// 22.2); Action thay câu việc cần làm của luật khi bên gửi cần câu khác.
func TestSystemAlertDescriptionPutsFactsBeforeAction(t *testing.T) {
	for _, tt := range []struct {
		name, facts, action, want string
	}{
		{"không có gì thì giữ câu của luật", "", "", ProtectionOffAction},
		{"câu dữ kiện đứng trước", "Bị tắt: tắt trong phần cài đặt.", "", "Bị tắt: tắt trong phần cài đặt. " + ProtectionOffAction},
		{"câu việc cần làm được thay", "Lỗi.", "Hỏi người đang giữ Máy.", "Lỗi. Hỏi người đang giữ Máy."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := SystemAlert{Kind: KindAgentProtectionOff, OccurrenceID: uuid.New(), OccurredAt: testTime,
				MachineID: testMachine, Agent: Agent{ID: testAgent, GroupID: testGroup}, Facts: tt.facts, Action: tt.action}.Message()
			require.NoError(t, err)
			require.Equal(t, tt.want, m.Description)
			require.NotContains(t, GlobalRuleIDs(), m.RuleID.String(), "cảnh báo mang tên Máy chỉ người có phạm vi được xem")
		})
	}
}

// TestSystemAlertForProtectionBurst: cảnh báo chung về lớp bảo vệ mang mọi Máy của bản tin, gộp theo đợt, và cửa sổ gộp
// tính theo giờ mở đợt nên một đợt kéo qua mốc đổi ngày vẫn là một cảnh báo (LLD 9.4 ca 9 và 46).
func TestSystemAlertForProtectionBurst(t *testing.T) {
	burst := uuid.MustParse("5a1d9b3e-7c24-4f86-91aa-0d3b5e2c8f10")
	opened := time.Date(2026, 12, 20, 16, 40, 0, 0, time.UTC) // 23:40 giờ Việt Nam: ngày gộp trước testTime.
	agents := make([]Agent, MaxAgents)
	for i := range agents {
		agents[i] = Agent{ID: uuid.New(), GroupID: testGroup, Hostname: "KT", LastSeen: testTime}
	}
	batch := func(at time.Time) SystemAlert {
		return SystemAlert{Kind: KindAgentProtectionOffMany, OccurrenceID: uuid.New(), OccurredAt: at, GroupAt: opened,
			BurstID: burst, Agents: agents, Facts: "Bản tin đầu có 1000 Máy."}
	}
	first, err := batch(opened).Message()
	require.NoError(t, err)
	later, err := batch(opened.Add(40 * time.Hour)).Message() // Hai ngày gộp sau.
	require.NoError(t, err)

	rule := uuid.MustParse("7ae2fa33-5eb5-4051-8d24-17dbb0463a67")
	require.Equal(t, rule, first.RuleID)
	require.Equal(t, "Nhiều Máy cùng mất lớp bảo vệ", first.Title)
	require.Equal(t, "Bản tin đầu có 1000 Máy. "+protectionManyAction, first.Description)
	require.Equal(t, SeverityHigh, first.Severity)
	require.Equal(t, 70, first.RiskScore)
	require.Equal(t, []string{"edr.protection_burst"}, first.EntityFields)
	require.Equal(t, burst.String(), first.EntityValue)
	require.Equal(t, NewAlertID(rule, WindowStart(opened, DefaultGroupStart, DefaultGroupLength), burst.String()), first.AlertID)
	require.Equal(t, first.AlertID, later.AlertID, "cửa sổ gộp theo giờ mở đợt, không theo giờ của bản tin")
	require.Equal(t, int64(1), later.Count, "số lần là số bản tin, không phải số Máy")
	require.Equal(t, agents, first.Agents)
	require.NotContains(t, GlobalRuleIDs(), rule.String(), "cảnh báo mang tên Máy chỉ người có phạm vi được xem")
	_, err = Encode(first)
	require.NoError(t, err, "đủ trần số Máy vẫn mã hoá được")
}

// TestSystemAlertGroupsMassEnrollment kiểm lý do gộp theo nhóm: cài 1.000 Máy
// của một nhóm trong một ngày chỉ ra một cảnh báo.
func TestSystemAlertGroupsMassEnrollment(t *testing.T) {
	ids := map[AlertID]bool{}
	for i := range 1000 {
		m, err := SystemAlert{
			Kind: KindAgentEnrolled, OccurrenceID: uuid.New(), OccurredAt: testTime.Add(time.Duration(i) * time.Second),
			MachineID: uuid.New(), Agent: Agent{ID: uuid.New(), GroupID: testGroup},
		}.Message()
		require.NoError(t, err)
		ids[m.AlertID] = true
	}
	require.Len(t, ids, 1)
}

// TestSystemAlertForConnection: cảnh báo về một kết nối ra ngoài gộp theo kết nối mỗi ngày,
// không mang Máy nào.
func TestSystemAlertForConnection(t *testing.T) {
	for _, tt := range []struct {
		name       string
		kind       string
		connection string
		rule       string
		title      string
		severity   int
		risk       int
	}{
		{"không gửi được SIEM", KindSIEMUnreachable, "siem", "7ecaae7f-df4a-43cb-a468-6777ddcd695b",
			"Không gửi được cảnh báo tới SIEM", 3, 50},
		{"bản tin chờ sắp mất hoặc đã mất", KindSIEMBacklog, "siem", "14ec2e9c-49ea-4e95-aea7-e3125c4e6a0a",
			"Bản tin chờ gửi SIEM sắp mất hoặc đã mất", 4, 70},
		{"không liên lạc được Integration Service", KindIntegrationUnreachable, "integration-service",
			"29d83cfd-45b4-44b7-8714-05eff8381c5f", "Không liên lạc được Integration Service", 3, 50},
		{"cảnh báo email bị từ chối", KindEmailRejected, "integration-service",
			"63e32ed8-9702-4f03-b5d9-6b4b02fb84e4", "Có cảnh báo không chuyển đi gửi email được", 3, 50},
		{"không gửi được email", KindSMTPUnreachable, "smtp", "96b9bfe6-3519-4daf-b932-67735ae9d157",
			"Không gửi được email", 3, 50},
		{"không đồng bộ được cây nhóm", KindGroupSyncFailed, "agent-management",
			"e93559b6-d345-4e92-86d8-295be8501cc7", "Không đồng bộ được cây nhóm cho quy tắc email", 3, 50},
		{"nguồn IoC có bản kéo chờ xác nhận", KindIocPullHeld, "ioc:CERT nội bộ",
			"e9dfecf3-5680-4874-b00d-5572d16deb33", "Nguồn IoC có bản kéo chờ xác nhận", 3, 50},
		{"nguồn IoC đang hỏng", KindIocSourceFailing, "ioc:CERT nội bộ",
			"7cb91f4e-b4ed-48e9-be10-e9efb18cb49a", "Nguồn IoC đang hỏng", 3, 50},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := SystemAlert{Kind: tt.kind, OccurrenceID: testUser, OccurredAt: testTime, Connection: tt.connection}.Message()
			require.NoError(t, err)
			require.NoError(t, check(m, false), "tên và mô tả có sẵn phải nằm trong giới hạn")

			rule := uuid.MustParse(tt.rule)
			require.Equal(t, rule, m.RuleID)
			require.Equal(t, tt.title, m.Title)
			require.Equal(t, tt.severity, m.Severity)
			require.Equal(t, tt.risk, m.RiskScore)
			require.Equal(t, []string{"edr.integration"}, m.EntityFields)
			require.Equal(t, tt.connection, m.EntityValue)
			require.Equal(t, NewAlertID(rule, time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC), tt.connection), m.AlertID)
			require.Empty(t, m.Agents)
			require.Empty(t, m.Observables)
			require.Contains(t, GlobalRuleIDs(), tt.rule, "mọi tài khoản phải xem được")
		})
	}
	require.Contains(t, GlobalRuleIDs(), HealthRuleID)
	require.Len(t, GlobalRuleIDs(), 12, "thêm luật vào đây là cho mọi tài khoản xem nó")
}

// TestSystemAlertForContent: hai cảnh báo của bộ nhận diện mức Trung bình, không gắn Máy nên mọi tài khoản thấy, gộp theo phiên
// bản kèm giờ: hai lần giữ trong một ngày là hai cảnh báo, gửi lại cùng một lần thì không (06.20 mục 30).
func TestSystemAlertForContent(t *testing.T) {
	for _, tt := range []struct{ kind, rule, title string }{
		{KindContentTrialHeld, "3c0f4b7e-8d6a-4f0b-9a51-2e7d5c1b9f43", "Bộ nhận diện đang thử bị giữ lại"},
		{KindContentImportOverdue, "b91a6d25-47fe-4c3a-8f02-6d1e0a94c7b8", "Quá 7 ngày chưa nhập bộ nhận diện mới"},
	} {
		t.Run(tt.kind, func(t *testing.T) {
			build := func(at time.Time) Message {
				m, err := SystemAlert{Kind: tt.kind, OccurrenceID: testUser, OccurredAt: at, ContentVersion: "2026.112.1"}.Message()
				require.NoError(t, err)
				require.NoError(t, check(m, false), "tên và mô tả có sẵn phải nằm trong giới hạn")
				return m
			}
			first := build(testTime)
			require.Equal(t, uuid.MustParse(tt.rule), first.RuleID)
			require.Equal(t, []any{tt.title, SeverityMedium, 50}, []any{first.Title, first.Severity, first.RiskScore})
			require.Equal(t, []string{"edr.content_release"}, first.EntityFields)
			require.Contains(t, first.EntityValue, "2026.112.1 (2026-12-21 02:15:")
			require.Empty(t, first.Agents)
			require.Contains(t, GlobalRuleIDs(), tt.rule)
			require.Equal(t, first, build(testTime))
			require.NotEqual(t, first.AlertID, build(testTime.Add(2*time.Hour)).AlertID)

			_, err := SystemAlert{Kind: tt.kind, OccurrenceID: testUser, OccurredAt: testTime}.Message()
			require.Error(t, err, "thiếu phiên bản")
		})
	}
}

// TestSystemAlertForHaltedVersion: cảnh báo ngừng phiên bản Agent không gắn Máy, và thực thể mang cả giờ ngừng, nên ngừng lần
// nữa trong cùng ngày là một cảnh báo mới còn gửi lại cùng lần ngừng thì không (06.21 mục 9.2).
func TestSystemAlertForHaltedVersion(t *testing.T) {
	halted := func(occurrence uuid.UUID, at time.Time) Message {
		m, err := SystemAlert{Kind: KindUpgradeHalted, OccurrenceID: occurrence, OccurredAt: at, AgentVersion: "1.1.0"}.Message()
		require.NoError(t, err)
		require.NoError(t, check(m, false), "tên và mô tả có sẵn phải nằm trong giới hạn")
		return m
	}
	first := halted(testUser, testTime)
	require.Equal(t, uuid.MustParse("84a55279-5354-48c9-9d85-0069e43a70a1"), first.RuleID, "đổi ID thì cảnh báo đang gộp tách làm hai")
	require.Equal(t, "Phiên bản Agent bị ngừng vì nhiều Máy lỗi", first.Title)
	require.Equal(t, 4, first.Severity)
	require.Equal(t, 70, first.RiskScore)
	require.Equal(t, []string{"edr.agent_version"}, first.EntityFields)
	require.Equal(t, "1.1.0 (ngừng 2026-12-21 02:15 UTC)", first.EntityValue)
	require.Empty(t, first.Agents, "cảnh báo này ai cũng xem được nên không mang Máy nào")
	require.Contains(t, GlobalRuleIDs(), first.RuleID.String())

	require.Equal(t, first, halted(testUser, testTime), "gửi lại cùng lần ngừng cho cùng bản tin, nên Alert Management bỏ trùng")
	again := halted(testAgent, testTime.Add(2*time.Hour)) // Cùng ngày: cùng cửa sổ gộp, khác giờ ngừng.
	require.NotEqual(t, first.AlertID, again.AlertID)

	// Giờ viết theo UTC, dù giá trị đọc từ database mang múi giờ nào.
	local := halted(testUser, testTime.In(time.FixedZone("ICT", 7*60*60)))
	require.Equal(t, first.EntityValue, local.EntityValue)

	_, err := SystemAlert{Kind: KindUpgradeHalted, OccurrenceID: testUser, OccurredAt: testTime}.Message()
	require.Error(t, err, "thiếu phiên bản thì không dựng được")
}

// TestSystemAlertRejectsMissingFacts kiểm các trường hợp bên gọi điền thiếu.
func TestSystemAlertRejectsMissingFacts(t *testing.T) {
	agent := Agent{ID: testAgent, GroupID: testGroup}
	for name, alert := range map[string]SystemAlert{
		"loại lạ":                  {Kind: "agent.deleted", MachineID: testMachine, Agent: agent},
		"thiếu loại":               {MachineID: testMachine, Agent: agent},
		"thiếu Máy":                {Kind: KindCloneSuspected, Agent: agent},
		"thiếu bản cài":            {Kind: KindAgentReplaced, MachineID: testMachine},
		"khoá tạm thiếu tài khoản": {Kind: KindAccountLocked, MachineID: testMachine, Agent: agent},
		"SIEM thiếu kết nối":       {Kind: KindSIEMUnreachable, MachineID: testMachine, Agent: agent},
		"cảnh báo chung thiếu đợt": {Kind: KindAgentProtectionOffMany, Agents: []Agent{agent}},
		"cảnh báo chung thiếu Máy": {Kind: KindAgentProtectionOffMany, BurstID: testUser},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := alert.Message()
			require.Error(t, err)
		})
	}
}
