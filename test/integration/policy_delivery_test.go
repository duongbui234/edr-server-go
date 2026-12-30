package integration

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Phần Agent Management của đường policy (LLD 9.3 mục 19, 21), trên PostgreSQL thật. Bài thử đóng vai Agent
// Gateway và Agent.

// TestPolicyReachesAgentAndIsReportedApplied đi hết đường của một thay đổi policy: đổi xong là Đang chờ, mọi nguồn
// đều báo có, lấy và lấy lại ra đúng nội dung mới nhất, báo cáo xong là Đã áp dụng và không còn gì để gửi.
func TestPolicyReachesAgentAndIsReportedApplied(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	a := l.newPolicyAgent(t)
	a.requireState(t, "pending") // Chưa mở phiên nào.
	require.Nil(t, a.view(t).GetReportedAt())

	require.False(t, a.openWith(t, using("")), "đang dùng đúng policy trống")
	a.requireState(t, "applied")
	_, due := a.fetch(t)
	require.False(t, due)

	setPolicy(t, a.group, "bản 1")
	a.requireState(t, "pending")
	require.True(t, a.waiting(t))
	content, due := a.fetch(t)
	require.True(t, due)
	require.Equal(t, "bản 1", content)

	// Frame hoặc báo cáo mất: server còn thấy lệch và gửi lại, với nội dung mới nhất lúc đó.
	setPolicy(t, a.group, "bản 2")
	require.True(t, a.waiting(t))
	content, _ = a.fetch(t)
	require.Equal(t, "bản 2", content)
	a.report(t, using("bản 2"))
	a.requireState(t, "applied")
	require.WithinDuration(t, time.Now(), a.view(t).GetReportedAt().AsTime(), time.Minute)
	require.False(t, a.waiting(t))
	_, due = a.fetch(t)
	require.False(t, due)

	// Phiên mới: Hello nói đang dùng bản nào thì server tin bản đó, và lệch thì gửi thẳng bản mới nhất.
	require.False(t, a.openWith(t, using("bản 2")))
	require.True(t, a.openWith(t, using("bản 0")))
	a.requireState(t, "pending")
	require.True(t, a.openWith(t, &uplink.PolicySectionStatus{Section: scanSection}), "chưa áp bản nào")
	content, _ = a.fetch(t)
	require.Equal(t, "bản 2", content)

	// Thời gian áp đo từ mốc muộn nhất, và chỉ một lần cho mỗi lần áp.
	a.report(t, using("bản 2"))
	a.report(t, using("bản 2"))
	families, err := l.metrics.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() == "edr_agent_policy_apply_seconds" {
			histogram := family.GetMetric()[0].GetHistogram()
			require.EqualValues(t, 2, histogram.GetSampleCount())
			require.Less(t, histogram.GetSampleSum(), 60.0)
			require.Positive(t, histogram.GetSampleSum())
			return
		}
	}
	t.Fatal("thiếu số đo thời gian áp policy")
}

// TestLostReportThenRevertNeverShowsApplied: Agent áp bản 2, báo cáo bị mất, rồi policy quay về bản 1 trong vòng
// một phút. Server phải ghi Đang chờ và gửi lại bản 1; nếu còn nhớ "đang dùng bản 1" thì trang ghi Đã áp dụng
// trong khi Agent chạy bản 2 (LLD 9.3 mục 21). Chuyển Máy đi rồi chuyển lại cũng vậy.
func TestLostReportThenRevertNeverShowsApplied(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	for name, change := range map[string]struct {
		away, back func(*testing.T, *policyAgent)
	}{
		"đổi policy rồi đổi lại": {
			func(t *testing.T, a *policyAgent) { setPolicy(t, a.group, "bản 2") },
			func(t *testing.T, a *policyAgent) { setPolicy(t, a.group, "bản 1") },
		},
		"chuyển Máy đi rồi chuyển lại": {
			func(t *testing.T, a *policyAgent) {
				other := newPolicyGroup(t, "")
				setPolicy(t, other, "bản 2")
				a.move(t, other)
			},
			func(t *testing.T, a *policyAgent) { a.move(t, a.group) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := l.newPolicyAgent(t)
			setPolicy(t, a.group, "bản 1")
			a.openWith(t, using("bản 1"))
			a.requireState(t, "applied")

			change.away(t, a)
			content, _ := a.fetch(t)
			require.Equal(t, "bản 2", content) // Agent áp bản này; báo cáo của nó không bao giờ tới.
			a.requireState(t, "pending")
			change.back(t, a)
			a.requireState(t, "pending")
			require.True(t, a.waiting(t), "server phải gửi lại bản 1")
			content, _ = a.fetch(t)
			require.Equal(t, "bản 1", content)
			a.requireState(t, "pending")
			a.report(t, using("bản 1"))
			a.requireState(t, "applied")
		})
	}
}

// move chuyển Máy sang nhóm group, như một lần chuyển nhóm vừa commit.
func (a *policyAgent) move(t *testing.T, group string) {
	t.Helper()
	execOwner(t, `UPDATE agent SET group_id = $2, group_changed_at = statement_timestamp() WHERE agent_id = $1`, a.id.AgentID, group)
}

// TestFailedSectionIsRetriedAfterAnHour: mục Agent báo lỗi hiện lý do, không bị gửi lại mỗi 60 giây, và được gửi
// lại sau 1 giờ, ngay ở phiên mới, hoặc ngay khi có bản khác (LLD 9.3 mục 19).
func TestFailedSectionIsRetriedAfterAnHour(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	a := l.newPolicyAgent(t)
	setPolicy(t, a.group, "bản 1")
	a.openWith(t, using("bản 1"))
	setPolicy(t, a.group, "bản 2")
	a.fetch(t)
	broken := refusing("bản 1", "bản 2", uplink.PolicyFailure_POLICY_FAILURE_STORAGE, "đĩa đầy\x00")
	a.report(t, broken)
	view := a.view(t)
	require.Equal(t, "failed", view.GetState())
	require.Equal(t, "storage", view.GetFailure())
	require.Equal(t, "đĩa đầy", view.GetDetail())
	require.False(t, a.waiting(t), "trong giờ đầu không gửi lại")

	age := func(d time.Duration) {
		t.Helper()
		execOwner(t, `UPDATE agent_policy SET reported_at = statement_timestamp() - make_interval(secs => $2) WHERE agent_id = $1`, a.id.AgentID, d.Seconds())
	}
	age(59 * time.Minute)
	require.False(t, a.waiting(t))
	age(61 * time.Minute)
	require.True(t, a.waiting(t))
	content, _ := a.fetch(t)
	require.Equal(t, "bản 2", content)
	view = a.view(t)
	require.Equal(t, "pending", view.GetState(), "đang thử lại thì không còn là Lỗi")
	require.Empty(t, view.GetFailure())
	require.Empty(t, view.GetDetail())

	// Máy vừa khởi động lại có thể đã hết lỗi, nên phiên mới được gửi ngay dù Hello còn nói lỗi.
	require.True(t, a.openWith(t, broken))
	require.Equal(t, "failed", a.view(t).GetState())
	require.False(t, a.waiting(t), "lần đối chiếu ngay sau đó vẫn theo quy tắc 1 giờ")

	// Có bản khác thì lỗi cũ không nói gì về nó.
	setPolicy(t, a.group, "bản 3")
	view = a.view(t)
	require.Equal(t, "pending", view.GetState())
	require.Empty(t, view.GetFailure(), "lý do của bản cũ không được hiện cho bản mới")
	require.True(t, a.waiting(t))
	a.fetch(t)
	a.report(t, using("bản 3"))
	a.requireState(t, "applied")
}

// TestPolicyRPCsRefuseOtherSessions: báo cáo từ phiên cũ, từ Gateway khác hay cho Agent khác không ghi đè trạng
// thái mới, và không lấy được policy (LLD 9.3 mục 21). Bị từ chối thì báo cáo đang lưu giữ nguyên.
func TestPolicyRPCsRefuseOtherSessions(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	a, neighbor := l.newPolicyAgent(t), l.newPolicyAgent(t)
	setPolicy(t, a.group, "bản 1")
	a.openWith(t, using(""))
	neighbor.openWith(t, using(""))
	old := a.session
	a.openWith(t, using(""))
	refuse := func(instance string, session *am.SessionRef, code codes.Code, reason string) {
		t.Helper()
		requireCommandError(t, a.reportAs(t, instance, session, using("bản 1")), code, reason)
		_, err := l.policy.FetchPolicy(t.Context(), &am.FetchPolicyRequest{GatewayInstanceId: instance, Session: session})
		requireCommandError(t, err, code, reason)
		a.requireState(t, "pending")
		var applied []byte
		// Lọc đúng mục mà bài đặt: Agent này không khai mục bộ nhận diện nên còn một dòng 'content' (chưa hỗ trợ, không có
		// mã nội dung), và không lọc thì PostgreSQL trả dòng nào trước là tuỳ lúc.
		require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT applied_digest FROM agent_policy WHERE agent_id = $1 AND section = 'scan_schedule'`, a.id.AgentID).Scan(&applied))
		require.Equal(t, digestOf(""), applied, "không gì bị xoá hay ghi đè")
	}
	refuse(a.instance, old, codes.PermissionDenied, "REPLACED")
	refuse("gateway-khac", a.session, codes.PermissionDenied, "FORBIDDEN")
	refuse(a.instance, &am.SessionRef{AgentId: a.id.AgentID, SessionId: uuid.NewString()}, codes.PermissionDenied, "SESSION_CLOSED")
	refuse(a.instance, &am.SessionRef{AgentId: a.id.AgentID, SessionId: neighbor.session.GetSessionId()}, codes.PermissionDenied, "SESSION_CLOSED")
	refuse(a.instance, &am.SessionRef{AgentId: "KT-05", SessionId: a.session.GetSessionId()}, codes.InvalidArgument, "INVALID_REQUEST")
	out, err := a.client.CheckSessions(t.Context(), &am.CheckSessionsRequest{GatewayInstanceId: a.instance, Sessions: []*am.SessionRef{old}})
	require.NoError(t, err)
	require.False(t, out.GetChecks()[0].GetPolicyWaiting(), "phiên đã bị thay không được báo có policy")

	l.revoke(t, a.id.AgentID)
	refuse(a.instance, a.session, codes.PermissionDenied, "CERT_REVOKED")
}

// TestMalformedPolicyStatusKeepsSessionWorking: giá trị lạ trong Hello hay trong báo cáo không làm hỏng lần mở
// phiên và không chặn sự kiện; mục hợp lệ vẫn được ghi (LLD 9.3 mục 21). Đi qua cổng Agent thật.
func TestMalformedPolicyStatusKeepsSessionWorking(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	var forty []*uplink.PolicySectionStatus
	forty = append(forty, using("bản 1"))
	for i := range 39 {
		forty = append(forty, &uplink.PolicySectionStatus{Section: uplink.PolicySection(50 + i), AppliedDigest: []byte{1}})
	}
	short := &uplink.PolicySectionStatus{Section: scanSection, AppliedDigest: []byte("12345")}
	for _, tc := range []struct {
		name     string
		sections []*uplink.PolicySectionStatus
		state    string // Khi policy đích là "bản 1".
		failure  string
		detail   string
	}{
		{"chuỗi băm 5 byte", []*uplink.PolicySectionStatus{short}, "pending", "", ""},
		{"chỉ có mục lạ", []*uplink.PolicySectionStatus{{Section: 77, AppliedDigest: digestOf("bản 1")}}, "unsupported", "", ""},
		{"mục lặp, phần tử cuối thắng", []*uplink.PolicySectionStatus{short, using("bản 0"), using("bản 1")}, "applied", "", ""},
		{"40 phần tử", forty, "applied", "", ""},
		{"lý do 0", []*uplink.PolicySectionStatus{refusing("bản 0", "bản 1", 0, "a")}, "failed", "other", "a"},
		{"lý do 99, detail có byte NUL và sai UTF-8", []*uplink.PolicySectionStatus{refusing("bản 0", "bản 1", 99, "a\x00\xffb")}, "failed", "other", "a\uFFFDb"},
		{"detail dài 200 KiB", []*uplink.PolicySectionStatus{refusing("bản 0", "bản 1", 3, strings.Repeat("x", 200<<10))}, "failed", "engine", strings.Repeat("x", 1000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := l.newPolicyAgent(t)
			setPolicy(t, a.group, "bản 1")
			requireSaved := func() {
				t.Helper()
				view := a.view(t)
				require.Equal(t, tc.state, view.GetState())
				require.Equal(t, tc.failure, view.GetFailure())
				require.Equal(t, tc.detail, view.GetDetail())
			}
			agent := a.dialRaw(t, l.lab, tc.sections...)
			require.NoError(t, agent.stream.Send(batchFrame(1, 3, mustPayload(t, telemetryItems(t, 1, 3)))))
			var ack *uplink.Ack
			for ack == nil { // PolicyUpdate của lần mở phiên có thể tới trước.
				ack = agent.next(t).GetAck()
			}
			require.EqualValues(t, 3, ack.GetReceived().GetAckedSeq(), "sự kiện vẫn được nhận")

			// Cùng Hello mà không có Gateway lấy policy ngay sau đó, để đọc được đúng phần đã ghi.
			a.openWith(t, tc.sections...)
			requireSaved()

			// Cùng nội dung ở báo cáo: mục hợp lệ được ghi, phiên vẫn dùng được.
			a.openWith(t, using("bản 0"))
			a.fetch(t)
			a.report(t, tc.sections...)
			if tc.state != "unsupported" { // Báo cáo toàn mục lạ thì không đổi gì: mục lịch quét vẫn đang chờ.
				requireSaved()
			} else {
				a.requireState(t, "pending")
			}
		})
	}
}

// TestAgentWithoutPolicySupportSeesNoNewFrame: Agent bản cũ không khai mục nào nên không bao giờ nhận PolicyUpdate,
// và trang ghi "Agent chưa hỗ trợ". Agent lùi từ bản có hỗ trợ về bản cũ cũng vậy (LLD 9.3 mục 23.1).
func TestAgentWithoutPolicySupportSeesNoNewFrame(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	a := l.newPolicyAgent(t)
	setPolicy(t, a.group, "bản 1")
	require.True(t, a.openWith(t, using("bản 0")))
	require.False(t, a.openWith(t), "lùi về bản cũ")
	a.requireState(t, "unsupported")
	require.False(t, a.waiting(t))
	_, due := a.fetch(t)
	require.False(t, due)

	old := a.dialRaw(t, l.lab)
	require.Empty(t, old.ping(t))
	a.requireState(t, "unsupported")
	// Báo cáo trên phiên chưa từng nhận PolicyUpdate bị bỏ, không đóng phiên.
	old.answer(t, 1, using("bản 1"))
	require.Empty(t, old.ping(t))
	a.requireState(t, "unsupported")

	// Nâng lại thì nhận ngay ở phiên mới.
	upgraded := a.dialRaw(t, l.lab, &uplink.PolicySectionStatus{Section: scanSection})
	update := upgraded.next(t).GetPolicyUpdate()
	require.Equal(t, "bản 1", string(update.GetSections()[0].GetContent()))
	upgraded.answer(t, update.GetUpdateSeq(), using("bản 1"))
	require.Empty(t, upgraded.ping(t))
	a.requireState(t, "applied")
}

// setExceptions đặt danh sách ngoại lệ tệp gửi xuống một bản cài, như lúc khôi phục một tệp cách ly.
func (a *policyAgent) setExceptions(t *testing.T, content string) {
	t.Helper()
	execOwner(t, `INSERT INTO agent_exception_target (agent_id, content) VALUES ($1, $2)
		ON CONFLICT (agent_id) DO UPDATE SET content = EXCLUDED.content, changed_at = statement_timestamp()`, a.id.AgentID, []byte(content))
}

// states rút gọn sectionViews thành trạng thái theo thứ tự: lịch quét, loại trừ, chặn, ngoại lệ tệp.
func (a *policyAgent) states(t *testing.T) []string {
	t.Helper()
	_, sections := a.sectionViews(t)
	return []string{sections["scan_schedule"].GetState(), sections["scan_exclusions"].GetState(), sections["app_blocks"].GetState(), sections["file_exceptions"].GetState()}
}

// fourSections là tình trạng "đang dùng" của cả bốn mục, theo thứ tự như states.
func fourSections(schedule, exclusions, blocks, exceptions string) []*uplink.PolicySectionStatus {
	return []*uplink.PolicySectionStatus{using(schedule), in(exclusionSection, using(exclusions)), in(blockSection, using(blocks)), in(exceptionSection, using(exceptions))}
}

// TestFourSectionsReachTheAgent: Agent khai cả bốn mục nhận đúng những mục đang lệch, mỗi mục từ bảng của nó, và trang
// Máy ghi từng mục (LLD 9.4 mục 4.3).
func TestFourSectionsReachTheAgent(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	a := l.newPolicyAgent(t)
	// Agent vừa cài: có hỗ trợ mà chưa áp bản nào, kể cả danh sách trống.
	fresh := []*uplink.PolicySectionStatus{{Section: scanSection}, {Section: exclusionSection}, {Section: blockSection}, {Section: exceptionSection}}
	require.True(t, a.openWith(t, fresh...))
	a.requireState(t, "pending")
	require.Equal(t, map[uplink.PolicySection]string{scanSection: "", exclusionSection: "", blockSection: "", exceptionSection: ""}, a.fetchAll(t))
	a.report(t, fourSections("", "", "", "")...)
	require.Equal(t, []string{"applied", "applied", "applied", "applied"}, a.states(t))
	require.False(t, a.waiting(t))

	setList(t, a.group, "scan_exclusions", "loại trừ 1")
	require.Equal(t, []string{"applied", "pending", "applied", "applied"}, a.states(t))
	require.True(t, a.waiting(t))
	require.Equal(t, map[uplink.PolicySection]string{exclusionSection: "loại trừ 1"}, a.fetchAll(t), "chỉ gửi mục lệch")
	a.report(t, fourSections("", "loại trừ 1", "", "")...)

	setList(t, a.group, "app_blocks", "chặn 1")
	a.setExceptions(t, "ngoại lệ 1")
	setPolicy(t, a.group, "lịch 1")
	require.Equal(t, map[uplink.PolicySection]string{scanSection: "lịch 1", blockSection: "chặn 1", exceptionSection: "ngoại lệ 1"}, a.fetchAll(t))
	a.report(t, fourSections("lịch 1", "loại trừ 1", "chặn 1", "ngoại lệ 1")...)
	a.requireState(t, "applied")

	// Chuyển Máy: policy theo nhóm mới, ngoại lệ tệp đi theo Máy (Q28).
	other := newPolicyGroup(t, "")
	setList(t, other, "app_blocks", "chặn 2")
	a.move(t, other)
	require.Equal(t, []string{"pending", "pending", "pending", "applied"}, a.states(t))
	require.Equal(t, map[uplink.PolicySection]string{scanSection: "", exclusionSection: "", blockSection: "chặn 2"}, a.fetchAll(t))
	a.report(t, fourSections("", "", "chặn 2", "ngoại lệ 1")...)

	// Khôi phục database về trước ngoại lệ đầu tiên: không còn dòng nào, mà Agent còn giữ ngoại lệ.
	execOwner(t, `DELETE FROM agent_exception_target WHERE agent_id = $1`, a.id.AgentID)
	require.Equal(t, []string{"applied", "applied", "applied", "pending"}, a.states(t))
	require.True(t, a.openWith(t, fourSections("", "", "chặn 2", "ngoại lệ 1")...))
	require.Equal(t, map[uplink.PolicySection]string{exceptionSection: ""}, a.fetchAll(t))

	// Mỗi mục áp xong là một lần đo: 4 mục đầu tiên, 1 loại trừ, 3 mục, rồi 3 mục của nhóm mới.
	families, err := l.metrics.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() == "edr_agent_policy_apply_seconds" {
			histogram := family.GetMetric()[0].GetHistogram()
			require.EqualValues(t, 11, histogram.GetSampleCount())
			require.Less(t, histogram.GetSampleSum(), 11*60.0)
		}
	}
}

// TestOneFailedSectionDoesNotHoldTheOthers: Agent báo lỗi một trong ba mục của nhóm thì hai mục kia vẫn lên bản mới, Máy
// hiện Lỗi, và trang chỉ đúng mục lỗi kèm lý do. Mục lỗi không bị gửi lại mỗi 60 giây (ticket 27, 28).
func TestOneFailedSectionDoesNotHoldTheOthers(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	names := []string{"scan_schedule", "scan_exclusions", "app_blocks"}
	for broken, section := range []uplink.PolicySection{scanSection, exclusionSection, blockSection} {
		t.Run(names[broken], func(t *testing.T) {
			t.Parallel()
			a := l.newPolicyAgent(t)
			a.openWith(t, fourSections("", "", "", "")...)
			setPolicy(t, a.group, "mới")
			setList(t, a.group, "scan_exclusions", "mới")
			setList(t, a.group, "app_blocks", "mới")
			require.Len(t, a.fetchAll(t), 3)
			report := fourSections("mới", "mới", "mới", "")
			report[broken] = in(section, refusing("", "mới", uplink.PolicyFailure_POLICY_FAILURE_STORAGE, "đĩa đầy"))
			a.report(t, report...)

			machine, sections := a.sectionViews(t)
			require.Equal(t, "failed", machine.GetPolicyState())
			for i, name := range names {
				if i == broken {
					require.Equal(t, []string{"failed", "storage", "đĩa đầy"}, []string{sections[name].GetState(), sections[name].GetFailure(), sections[name].GetDetail()})
					continue
				}
				require.Equal(t, []string{"applied", "", ""}, []string{sections[name].GetState(), sections[name].GetFailure(), sections[name].GetDetail()}, name)
			}
			require.False(t, a.waiting(t), "trong giờ đầu không gửi lại mục lỗi")

			// Một mục khác đổi thì vẫn gửi, kèm luôn mục lỗi vì nó còn lệch.
			other := []string{"scan_exclusions", "app_blocks", "scan_exclusions"}[broken]
			setList(t, a.group, other, "mới hơn")
			require.True(t, a.waiting(t))
			require.Len(t, a.fetchAll(t), 2)
		})
	}
}

// TestAgentWithoutListSupport: Agent Đợt 2 không khai hai danh sách. Danh sách trống thì Máy vẫn là Đã áp dụng, vì không có
// gì để theo; có mục thì là Agent chưa hỗ trợ, và không có gì được gửi (Đ8; LLD 9.4 mục 13).
func TestAgentWithoutListSupport(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	a := l.newPolicyAgent(t)
	require.False(t, a.openWith(t, using("")))
	require.Equal(t, []string{"applied", "applied", "applied", "applied"}, a.states(t))
	setList(t, a.group, "app_blocks", "chặn 1")
	require.Equal(t, []string{"applied", "applied", "unsupported", "applied"}, a.states(t))
	a.requireState(t, "unsupported")
	require.False(t, a.waiting(t))
	require.Empty(t, a.fetchAll(t))
	setPolicy(t, a.group, "lịch 1")
	a.requireState(t, "pending") // Mục chờ xấu hơn mục chưa hỗ trợ.
	setPolicy(t, a.group, "")
	setList(t, a.group, "app_blocks", "")
	a.requireState(t, "applied")
}

// TestMissingOrStaleTargetIsPending: nhóm chưa có dòng policy đích, hoặc vượt trần nên dòng còn là bản cũ, thì Máy là Đang
// chờ chứ không phải Đã áp dụng. Không có gì mới để gửi nên Gateway không bị hỏi mãi (LLD 9.4 mục 4.3, 4.4).
func TestMissingOrStaleTargetIsPending(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	a := l.newPolicyAgent(t)
	a.openWith(t, fourSections("", "", "", "")...)
	a.requireState(t, "applied")
	execOwner(t, `DELETE FROM agent_group_list_target WHERE group_id = $1 AND section = 'app_blocks'`, a.group)
	require.Equal(t, []string{"applied", "applied", "pending", "applied"}, a.states(t))
	require.False(t, a.waiting(t))
	require.Empty(t, a.fetchAll(t))
	require.False(t, a.openWith(t, fourSections("", "", "bản cũ", "")...))
	require.Equal(t, "pending", a.states(t)[2])

	setList(t, a.group, "app_blocks", "chặn 1")
	execOwner(t, `UPDATE agent_group_list_target SET over_limit = true WHERE group_id = $1`, a.group)
	require.Equal(t, map[uplink.PolicySection]string{blockSection: "chặn 1"}, a.fetchAll(t), "bản cũ đang giữ vẫn được gửi cho Máy chưa có")
	a.report(t, fourSections("", "", "chặn 1", "")...)
	require.Equal(t, []string{"applied", "pending", "pending", "applied"}, a.states(t))
	require.False(t, a.waiting(t))
	require.Empty(t, a.fetchAll(t))
	execOwner(t, `UPDATE agent_group_list_target SET over_limit = false WHERE group_id = $1`, a.group)
	a.requireState(t, "applied")
}

// TestStuckSectionCountsAsSlow: một mục kẹt 40 phút thì Máy là chậm, kể cả khi mục khác vừa đổi. Lấy mốc của mục mới nhất
// thì Máy kẹt không bao giờ bị tính là chậm nếu policy đổi thường xuyên (LLD 9.4 mục 4.3).
func TestStuckSectionCountsAsSlow(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	a := l.newPolicyAgent(t)
	a.openWith(t, fourSections("", "", "", "")...)
	execOwner(t, `UPDATE agent_session SET opened_at = now() - interval '1 hour' WHERE session_id = $1`, a.session.GetSessionId())
	setList(t, a.group, "scan_exclusions", "kẹt")
	setPolicy(t, a.group, "vừa đổi")
	machine, _ := a.sectionViews(t)
	require.False(t, machine.GetPolicySlow())
	execOwner(t, `UPDATE agent_group_list_target SET changed_at = now() - interval '40 minutes' WHERE group_id = $1 AND section = 'scan_exclusions'`, a.group)
	machine, sections := a.sectionViews(t)
	require.True(t, machine.GetPolicySlow())
	require.Equal(t, []bool{false, true}, []bool{sections["scan_schedule"].GetSlow(), sections["scan_exclusions"].GetSlow()})
	require.Len(t, l.listAgents(t, &am.ListMachinesRequest{GroupId: a.group, PolicySlow: true}), 1)
}

// TestReportPolicyTellsWhetherCommandsWait: phản hồi của báo cáo policy cho biết có lệnh gửi được không, để Gateway hỏi
// lệnh ngay sau khi Agent nhận danh sách ngoại lệ (LLD 9.4 mục 6.1).
func TestReportPolicyTellsWhetherCommandsWait(t *testing.T) {
	t.Parallel()
	l := startPolicyLab(t)
	a := l.newPolicyAgent(t)
	a.openWith(t, using(""))
	execOwner(t, `UPDATE agent SET supported_commands = '{1}' WHERE agent_id = $1`, a.id.AgentID)
	waiting := func() bool {
		t.Helper()
		out, err := l.policy.ReportPolicy(t.Context(), &am.ReportPolicyRequest{GatewayInstanceId: a.instance, Session: a.session, Sections: []*uplink.PolicySectionStatus{using("")}})
		require.NoError(t, err)
		return out.GetCommandsWaiting()
	}
	require.False(t, waiting())
	l.createScan(t, a.id.AgentID)
	require.True(t, waiting())
}
