package integration

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Bốn mục policy. Agent của Đợt 2 chỉ khai scanSection.
const (
	scanSection      = uplink.PolicySection_POLICY_SECTION_SCAN_SCHEDULE
	exclusionSection = uplink.PolicySection_POLICY_SECTION_SCAN_EXCLUSIONS
	blockSection     = uplink.PolicySection_POLICY_SECTION_APP_BLOCKS
	exceptionSection = uplink.PolicySection_POLICY_SECTION_FILE_EXCEPTIONS
)

// policyLab là lab cho đường policy giữa Agent Management và Agent (LLD 9.3 mục 19, 21). Policy đích được ghi
// thẳng vào PostgreSQL, vì các bài ở đây thử việc đưa policy tới Agent, không thử việc soạn nó. Nội dung là chuỗi
// bất kỳ: đường này không đọc nội dung, chỉ so SHA-256.
type policyLab struct {
	*commandLab
	policy  am.AgentPolicyServiceClient // Danh tính Agent Gateway: lấy policy, chuyển báo cáo.
	metrics *prometheus.Registry        // Số đo của Agent Management trong lab này.
}

// startPolicyLab dựng lab có số đo policy.
func startPolicyLab(t *testing.T) *policyLab {
	t.Helper()
	registry, clock := prometheus.NewRegistry(), &commandClock{}
	metrics, err := agentmanagement.NewPolicyMetrics(registry)
	require.NoError(t, err)
	l := startLabWith(t, labOptions{presenceNow: clock.now, policyMetrics: metrics})
	return &policyLab{
		commandLab: commandLabOn(t, l, clock), policy: am.NewAgentPolicyServiceClient(l.agentManagement), metrics: registry,
	}
}

// digestOf là chuỗi băm Agent phải báo lại cho content.
func digestOf(content string) []byte {
	sum := sha256.Sum256([]byte(content))
	return sum[:]
}

// using là tình trạng "đang dùng content, không lỗi".
func using(content string) *uplink.PolicySectionStatus {
	return &uplink.PolicySectionStatus{Section: scanSection, AppliedDigest: digestOf(content)}
}

// in đổi status sang mục section.
func in(section uplink.PolicySection, status *uplink.PolicySectionStatus) *uplink.PolicySectionStatus {
	status.Section = section
	return status
}

// refusing là tình trạng "áp content không được vì reason, vẫn dùng old".
func refusing(old, content string, reason uplink.PolicyFailure, detail string) *uplink.PolicySectionStatus {
	status := using(old)
	status.FailedDigest, status.Failure, status.Detail = digestOf(content), reason, []byte(detail)
	return status
}

// execOwner chạy một câu ghi bằng role chủ bảng, để dựng dữ liệu mà không đường nào của sản phẩm tạo ra được.
func execOwner(t *testing.T, query string, args ...any) {
	t.Helper()
	_, err := managementOwnerDB.ExecContext(t.Context(), query, args...)
	require.NoError(t, err)
}

// newPolicyGroup tạo nhóm dưới parent (rỗng là nhóm gốc) với policy trống ở cả ba mục. Trả ID nhóm.
func newPolicyGroup(t *testing.T, parent string) string {
	t.Helper()
	if parent == "" {
		parent = "00000000-0000-4000-8000-000000000001"
	}
	id := uuid.NewString()
	execOwner(t, `INSERT INTO agent_group (group_id, name, parent_id) VALUES ($1, 'policy-' || $1::uuid::text, $2)`, id, parent)
	setPolicy(t, id, "")
	setList(t, id, "scan_exclusions", "")
	setList(t, id, "app_blocks", "")
	return id
}

// setList đặt policy đích của một danh sách của nhóm, như một lần lưu vừa commit.
func setList(t *testing.T, group, section, content string) {
	t.Helper()
	execOwner(t, `INSERT INTO agent_policy_content (digest, content) VALUES (sha256($1), $1) ON CONFLICT DO NOTHING`, []byte(content))
	execOwner(t, `
		INSERT INTO agent_group_list_target AS t (group_id, section, digest, entries) VALUES ($1, $2, sha256($3), CASE WHEN $3 = ''::bytea THEN 0 ELSE 1 END)
		ON CONFLICT (group_id, section) DO UPDATE SET digest = EXCLUDED.digest, entries = EXCLUDED.entries,
			changed_at = CASE WHEN t.digest = EXCLUDED.digest THEN t.changed_at ELSE statement_timestamp() END`, group, section, []byte(content))
}

// setPolicy đặt policy đích của nhóm, như một lần lưu vừa commit.
func setPolicy(t *testing.T, group, content string) {
	t.Helper()
	execOwner(t, `
		INSERT INTO agent_group_policy_target AS t (group_id, section, content) VALUES ($1, 'scan_schedule', $2)
		ON CONFLICT (group_id, section) DO UPDATE SET content = EXCLUDED.content,
			changed_at = CASE WHEN t.content = EXCLUDED.content THEN t.changed_at ELSE statement_timestamp() END`, group, []byte(content))
}

// policyAgent là một bản cài thật trong nhóm riêng, với bài thử đóng vai Agent Gateway giữ phiên của nó.
type policyAgent struct {
	*gatewayCaller
	l       *policyLab
	state   *agentsim.State
	group   string
	machine string // Machine ID, để đọc trang Máy.
}

// newPolicyAgent đăng ký một bản cài rồi đặt nó vào nhóm mới. Chưa mở phiên nào.
func (l *policyLab) newPolicyAgent(t *testing.T) *policyAgent {
	t.Helper()
	id, state := enrolledAgent(t, l.lab, l.createToken(t, 1))
	a := &policyAgent{gatewayCaller: l.asGateway(t, "gateway-policy", id, queueEpochOf(t, state)), l: l, state: state, group: newPolicyGroup(t, "")}
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(),
		`UPDATE agent SET group_id = $2 WHERE agent_id = $1 RETURNING machine_id`, id.AgentID, a.group).Scan(&a.machine))
	return a
}

// openWith mở phiên với tình trạng policy sections, như Gateway chép từ Hello. Trả policy_waiting.
func (a *policyAgent) openWith(t *testing.T, sections ...*uplink.PolicySectionStatus) bool {
	t.Helper()
	out, err := a.client.OpenSession(t.Context(), &am.OpenSessionRequest{
		AgentId: a.id.AgentID, CertificateSerialHex: a.record.serialHex, GatewayInstanceId: a.instance,
		InstallId: a.id.InstallID, MachineGuid: a.record.machineGUID, QueueEpoch: a.epoch,
		PolicySections: sections, HelloObservedAtUnixMs: time.Now().UnixMilli(),
	})
	require.NoError(t, err)
	a.session = &am.SessionRef{AgentId: a.id.AgentID, SessionId: out.GetSessionId()}
	return out.GetPolicyWaiting()
}

// waiting đọc policy_waiting của phiên đang giữ qua CheckSessions, như lần đối chiếu 60 giây.
func (a *policyAgent) waiting(t *testing.T) bool {
	t.Helper()
	out, err := a.client.CheckSessions(t.Context(), &am.CheckSessionsRequest{GatewayInstanceId: a.instance, Sessions: []*am.SessionRef{a.session}})
	require.NoError(t, err)
	require.Len(t, out.GetChecks(), 1)
	return out.GetChecks()[0].GetPolicyWaiting()
}

// fetchAll lấy policy cho phiên đang giữ. Trả nội dung của từng mục lệch, đã kiểm chuỗi băm và thứ tự mục.
func (a *policyAgent) fetchAll(t *testing.T) map[uplink.PolicySection]string {
	t.Helper()
	out, err := a.l.policy.FetchPolicy(t.Context(), &am.FetchPolicyRequest{GatewayInstanceId: a.instance, Session: a.session})
	require.NoError(t, err)
	contents, last := map[uplink.PolicySection]string{}, uplink.PolicySection(0)
	for _, section := range out.GetSections() {
		require.Greater(t, section.GetSection(), last, "mỗi mục một lần, theo thứ tự số")
		last = section.GetSection()
		require.Equal(t, digestOf(string(section.GetContent())), section.GetDigest())
		contents[last] = string(section.GetContent())
	}
	return contents
}

// fetch như fetchAll, cho Agent chỉ khai lịch quét. Trả nội dung mục đó, và false khi không lệch.
func (a *policyAgent) fetch(t *testing.T) (content string, due bool) {
	t.Helper()
	contents := a.fetchAll(t)
	content, due = contents[scanSection]
	delete(contents, scanSection)
	require.Empty(t, contents)
	return content, due
}

// reportAs chuyển báo cáo cho phiên session, như Gateway instance. Trả lỗi gRPC nguyên văn.
func (a *policyAgent) reportAs(t *testing.T, instance string, session *am.SessionRef, sections ...*uplink.PolicySectionStatus) error {
	t.Helper()
	_, err := a.l.policy.ReportPolicy(t.Context(), &am.ReportPolicyRequest{GatewayInstanceId: instance, Session: session, Sections: sections})
	return err
}

// report chuyển báo cáo cho phiên đang giữ.
func (a *policyAgent) report(t *testing.T, sections ...*uplink.PolicySectionStatus) {
	t.Helper()
	require.NoError(t, a.reportAs(t, a.instance, a.session, sections...))
}

// sectionViews đọc bốn mục policy trên trang chi tiết Máy theo tên mục, và kiểm trạng thái chung của Máy là mục xấu nhất.
func (a *policyAgent) sectionViews(t *testing.T) (machine *am.Machine, sections map[string]*am.MachinePolicySection) {
	t.Helper()
	out, err := a.l.admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: a.machine})
	require.NoError(t, err)
	var names []string
	states, slow := map[string]bool{}, false
	sections = map[string]*am.MachinePolicySection{}
	for _, section := range out.GetPolicy() {
		names = append(names, section.GetSection())
		states[section.GetState()] = true
		slow = slow || section.GetSlow()
		sections[section.GetSection()] = section
	}
	require.Equal(t, []string{"scan_schedule", "scan_exclusions", "app_blocks", "file_exceptions"}, names)
	worst := "applied"
	for _, state := range []string{"unsupported", "pending", "failed"} {
		if states[state] {
			worst = state
		}
	}
	require.Equal(t, worst, out.GetMachine().GetPolicyState())
	require.Equal(t, slow && worst == "pending", out.GetMachine().GetPolicySlow())
	return out.GetMachine(), sections
}

// view đọc mục lịch quét trên trang chi tiết Máy.
func (a *policyAgent) view(t *testing.T) *am.MachinePolicySection {
	t.Helper()
	_, sections := a.sectionViews(t)
	return sections["scan_schedule"]
}

// requireState kiểm trạng thái áp dụng chung đang hiện trên trang Máy.
func (a *policyAgent) requireState(t *testing.T, want string) {
	t.Helper()
	machine, _ := a.sectionViews(t)
	require.Equal(t, want, machine.GetPolicyState())
}

// rawAgent là Agent nói thẳng gRPC với cổng Agent, để bài thử tự quyết từng frame.
type rawAgent struct {
	stream uplink.AgentSession_ConnectClient
	frames chan *uplink.GatewayFrame // Mọi frame sau HelloResult; đóng khi stream kết thúc.
}

// dialRaw mở phiên của a qua cổng Agent của gateway, khai policy sections.
func (a *policyAgent) dialRaw(t *testing.T, gateway *lab, sections ...*uplink.PolicySectionStatus) *rawAgent {
	t.Helper()
	r := &rawAgent{
		stream: rawSession(t, gateway, a.id, a.state, &uplink.Hello{PolicySections: sections}),
		frames: make(chan *uplink.GatewayFrame, 1024), // Đủ cho mọi frame của một bài, nên goroutine đọc không bao giờ kẹt.
	}
	go func() {
		defer close(r.frames)
		for {
			frame, err := r.stream.Recv()
			if err != nil {
				return // Stream đóng hoặc hết hạn sessionTimeout.
			}
			r.frames <- frame
		}
	}()
	return r
}

// next chờ frame kế tiếp của Gateway.
func (r *rawAgent) next(t *testing.T) *uplink.GatewayFrame {
	t.Helper()
	select {
	case frame, open := <-r.frames:
		require.True(t, open, "phiên đã đóng")
		return frame
	case <-time.After(15 * time.Second):
		t.Fatal("Gateway không gửi frame nào")
		return nil
	}
}

// ping gửi một lô sai khuôn dạng rồi trả mọi frame Gateway đã gửi trước câu từ chối của nó. Dùng để biết chắc
// không còn frame nào đang tới, và phiên còn mở.
func (r *rawAgent) ping(t *testing.T) []*uplink.GatewayFrame {
	t.Helper()
	require.NoError(t, r.stream.Send(batchFrame(1, 4, nil))) // count 4 mà không có phần tử nào.
	for before := []*uplink.GatewayFrame(nil); ; {
		frame := r.next(t)
		if frame.GetReject().GetCode() == uplink.RejectCode_REJECT_CODE_INVALID_BATCH {
			return before
		}
		before = append(before, frame)
	}
}

// answer gửi báo cáo cho PolicyUpdate số seq.
func (r *rawAgent) answer(t *testing.T, seq uint32, sections ...*uplink.PolicySectionStatus) {
	t.Helper()
	require.NoError(t, r.stream.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_PolicyReport{
		PolicyReport: &uplink.PolicyReport{UpdateSeq: seq, Sections: sections},
	}}))
}

// seatInstance là ID tiến trình Gateway giữ các phiên do seatAgents dựng.
const seatInstance = "gateway-dung-san"

// seatAgents ghi thẳng một phiên hiện hành cho mỗi bản cài, mở từ opened trước và có tin gần nhất từ silent trước.
// Dùng khi cần nhiều Agent online hoặc cần tuổi phiên chính xác; mở phiên thật luôn lấy giờ hiện tại.
func seatAgents(t *testing.T, agentIDs []string, opened, silent time.Duration) {
	t.Helper()
	execOwner(t, `
		INSERT INTO agent_session (session_id, agent_id, certificate_serial_hex, gateway_service, gateway_instance_id, opened_at, last_seen_at)
		SELECT gen_random_uuid(), c.agent_id, c.serial_hex, 'agent-gateway', $2,
		       now() - make_interval(secs => $3), now() - make_interval(secs => $4)
		FROM agent_certificate c WHERE c.agent_id = ANY($1::uuid[])`, agentIDs, seatInstance, opened.Seconds(), silent.Seconds())
}

// runUntilStopped chạy một vòng nền như Run của dịch vụ. Trả hàm huỷ vòng và chờ nó thoát, gọi nhiều lần được;
// test xong cũng tự dừng.
func runUntilStopped(t *testing.T, run func(context.Context)) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); run(ctx) }()
	stop = func() { cancel(); <-done }
	t.Cleanup(stop)
	return stop
}
