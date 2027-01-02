package integration

// Phiên bản Agent đích của nhóm (06.21 mục 4, 6 và 18; phiếu Phase 6 số 09). Ca 8 (xoá gói đang là đích) nằm ở
// package_catalog_test.go, ca 6 (các mảnh nối) ở internal/agentmanagement.

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// toVersion là thiết đặt "một phiên bản" của yêu cầu lưu.
func toVersion(version string) *am.AgentVersionSetting {
	return &am.AgentVersionSetting{Mode: am.AgentVersionMode_AGENT_VERSION_MODE_VERSION, Version: version}
}

// keepVersion là "Giữ nguyên bản đang chạy".
func keepVersion() *am.AgentVersionSetting {
	return &am.AgentVersionSetting{Mode: am.AgentVersionMode_AGENT_VERSION_MODE_KEEP}
}

// inheritVersion là "Theo nhóm cha".
func inheritVersion() *am.AgentVersionSetting {
	return &am.AgentVersionSetting{Mode: am.AgentVersionMode_AGENT_VERSION_MODE_INHERIT}
}

// lockedTo đặt ổ khoá lên một thiết đặt.
func lockedTo(setting *am.AgentVersionSetting) *am.AgentVersionSetting {
	setting.Locked = true
	return setting
}

// publish ghi các phiên bản Agent vào danh mục như Update Service vừa báo; mã nội dung của mỗi gói là SHA-256 của số
// phiên bản, mỗi gói 1000 byte.
func (l *groupTreeLab) publish(versions ...string) {
	l.t.Helper()
	for _, version := range versions {
		l.exec(`INSERT INTO package_catalog (kind, version, manifest_sha256, total_bytes, released_at, imported_at)
		        VALUES ('agent', $1::text, sha256(convert_to($1::text, 'UTF8')), 1000, now(), now())`, version)
	}
}

// trySaveTarget lưu mục phiên bản đích của group ở phiên bản policy đang có, xem trước rồi xác nhận như Console.
func (l *groupTreeLab) trySaveTarget(group string, setting *am.AgentVersionSetting) (*am.SaveGroupPolicyResponse, error) {
	l.t.Helper()
	return l.confirm(&am.SaveGroupPolicyRequest{
		Actor: commandActor("administrator"), GroupId: group, ExpectedVersion: l.get(group).GetVersion(), AgentVersion: setting})
}

// saveTarget là trySaveTarget phải thành công.
func (l *groupTreeLab) saveTarget(group string, setting *am.AgentVersionSetting) *am.SaveGroupPolicyResponse {
	l.t.Helper()
	out, err := l.trySaveTarget(group, setting)
	require.NoError(l.t, err)
	return out
}

// decidedAt đọc lúc quyết định đích đang lưu của group; zero khi nhóm chưa từng có quyết định.
func (l *groupTreeLab) decidedAt(group string) time.Time {
	l.t.Helper()
	var at *time.Time
	require.NoError(l.t, l.super.QueryRowContext(l.t.Context(),
		`SELECT decided_at FROM agent_group_version_target WHERE group_id = $1`, group).Scan(&at))
	if at == nil {
		return time.Time{}
	}
	return *at
}

// requireEffective kiểm đích đang có hiệu lực ở group. source và lockedBy rỗng là không có.
func (l *groupTreeLab) requireEffective(group, version, source, lockedBy string) {
	l.t.Helper()
	got := l.get(group).GetEffectiveAgentVersion()
	require.Equal(l.t, []string{version, source, lockedBy},
		[]string{got.GetVersion(), got.GetSource().GetGroupId(), got.GetLockedBy().GetGroupId()})
	// Dòng đã lưu, thứ gửi xuống Agent, phải khớp với thứ trang tính ra.
	require.Equal(l.t, 1, l.count(`SELECT count(*) FROM agent_group_version_target WHERE group_id = $1
		AND COALESCE(target, '') = $2 AND COALESCE(locked_by::text, '') = $3`, group, version, lockedBy))
}

// declareVersion đặt bản đang chạy của các bản cài và, khi supported, khai hỗ trợ mục phiên bản đích như Hello của một
// Agent có hỗ trợ.
func (l *groupTreeLab) declareVersion(running string, supported bool, ids ...string) {
	l.t.Helper()
	l.exec(`UPDATE agent SET agent_version = $2 WHERE agent_id = ANY($1::uuid[])`, ids, running)
	if supported {
		l.exec(`INSERT INTO agent_policy (agent_id, section, supported, reported_at)
		        SELECT id, 'agent_version', true, now() FROM unnest($1::uuid[]) AS id`, ids)
	}
}

// deliveryLab là một tiến trình Agent Management riêng có khoảng chờ ngẫu nhiên, cùng client của Agent Gateway để lấy
// policy.
type deliveryLab struct {
	l       *groupTreeLab
	gateway am.AgentPolicyServiceClient // Danh tính Agent Gateway.
}

// delivery chạy Agent Management với khoảng chờ jitter, như cấu hình EDR_AGENT_MANAGEMENT_UPGRADE_JITTER. Lưu policy qua
// client này (admin) thì nội dung phiên bản đích mang đúng khoảng chờ đó.
func (l *groupTreeLab) delivery(jitter time.Duration) (deliveryLab, am.AgentPolicyServiceClient) {
	l.t.Helper()
	srv := agentmanagement.NewGRPCServer(l.runtime, l.ca, loadInternalIdentity(l.t, l.identities, mtls.AgentManagement), agentmanagement.ServerOptions{
		AgentCertTTL: time.Hour, Log: slog.New(slog.DiscardHandler), UpgradeJitter: jitter,
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(l.t, err)
	go func() { _ = srv.Serve(listener) }()
	l.t.Cleanup(srv.Stop)
	gatewayIdentity := loadInternalIdentity(l.t, l.identities, mtls.AgentGateway)
	conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(gatewayIdentity.ClientTLS(mtls.AgentManagement))))
	require.NoError(l.t, err)
	l.t.Cleanup(func() { _ = conn.Close() })
	return deliveryLab{l: l, gateway: am.NewAgentPolicyServiceClient(conn)}, l.dial(listener.Addr().String()).policy
}

// content gọi FetchPolicy cho phiên hiện hành của bản cài như Agent Gateway. Trả mục phiên bản Agent đã giải mã, và nil
// khi server không có gì để gửi ở mục đó.
func (d deliveryLab) content(agentID string) *uplink.AgentVersionV1 {
	t := d.l.t
	t.Helper()
	var session string
	require.NoError(t, d.l.super.QueryRowContext(t.Context(),
		`SELECT session_id FROM agent_session WHERE agent_id = $1 AND is_current`, agentID).Scan(&session))
	out, err := d.gateway.FetchPolicy(t.Context(), &am.FetchPolicyRequest{GatewayInstanceId: "g", // Đúng instance mà machines() ghi.
		Session: &am.SessionRef{AgentId: agentID, SessionId: session}})
	require.NoError(t, err)
	for _, section := range out.GetSections() {
		if section.GetSection() == uplink.PolicySection_POLICY_SECTION_AGENT_VERSION {
			sum := sha256.Sum256(section.GetContent())
			require.Equal(t, sum[:], section.GetDigest(), "chuỗi băm Agent phải báo lại")
			got := &uplink.AgentVersionV1{}
			require.NoError(t, proto.Unmarshal(section.GetContent(), got))
			return got
		}
	}
	return nil
}

// TestAgentVersionFollowsTheTree (06.21 mục 18, ca 1; Đ1): kế thừa, ghi đè, "giữ nguyên" chặn đích của nhóm cha, khoá, mở
// khoá, dời nhóm, xoá nhóm; lúc quyết định chỉ đổi khi đích đổi và luôn tăng.
func TestAgentVersionFollowsTheTree(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	l.publish("1.1.0", "1.2.0", "1.3.0")
	ids := l.chain("Kế toán", "Kế toán kho", "Kế toán kho lẻ")
	a, b, c := ids[0], ids[1], ids[2]
	d := l.group("Kinh doanh", "")

	l.requireEffective(c, "", "", "")
	require.Equal(t, am.AgentVersionMode_AGENT_VERSION_MODE_INHERIT, l.get(c).GetAgentVersion().GetMode())
	require.True(t, l.decidedAt(c).IsZero(), "chưa nhóm nào đặt")

	l.saveTarget(a, toVersion("1.1.0"))
	l.requireEffective(b, "1.1.0", a, "")
	l.requireEffective(c, "1.1.0", a, "")
	l.requireEffective(d, "", "", "")
	l.saveTarget(b, keepVersion())
	l.requireEffective(b, "", b, "")
	l.requireEffective(c, "", b, "") // "Giữ nguyên" chặn đích của nhóm cha cho cả nhánh.
	l.saveTarget(c, toVersion("1.2.0"))
	l.requireEffective(c, "1.2.0", c, "")

	// Khoá ở nhóm trên: báo trước hai nhóm sẽ mất giá trị riêng, xác nhận xong thì cả nhánh theo nhóm khoá.
	request := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: a, ExpectedVersion: l.get(a).GetVersion(),
		DryRun: true, AgentVersion: lockedTo(toVersion("1.3.0"))}
	preview, err := l.policy.SaveGroupPolicy(t.Context(), request)
	require.NoError(t, err)
	lost := map[string]string{}
	for _, loss := range preview.GetImpact().GetLosses() {
		lost[loss.GetGroupId()] = loss.GetAgentVersion().GetMode().String() + " " + loss.GetAgentVersion().GetVersion()
		require.Nil(t, loss.GetScanSchedule().GetValue(), "không mất lịch quét")
	}
	require.Equal(t, map[string]string{b: "AGENT_VERSION_MODE_KEEP ", c: "AGENT_VERSION_MODE_VERSION 1.2.0"}, lost)
	l.saveTarget(a, lockedTo(toVersion("1.3.0")))
	l.requireEffective(b, "1.3.0", a, a)
	l.requireEffective(c, "1.3.0", a, a)
	require.Equal(t, am.AgentVersionMode_AGENT_VERSION_MODE_INHERIT, l.get(c).GetAgentVersion().GetMode(), "giá trị riêng đã bị bỏ")
	_, err = l.trySaveTarget(b, keepVersion())
	requireCommandError(t, err, codes.FailedPrecondition, contract.PolicySectionLocked)

	// Mở khoá không trả lại giá trị đã mất.
	l.saveTarget(a, toVersion("1.3.0"))
	l.requireEffective(c, "1.3.0", a, "")

	// Dời nhóm C sang dưới D: C theo đích của D, và đó là một quyết định mới hơn quyết định trước.
	l.saveTarget(d, toVersion("1.1.0"))
	before := l.decidedAt(c)
	nodes, _ := l.tree(commandActor("administrator"))
	_, err = l.policy.MoveAgentGroup(t.Context(), &am.MoveAgentGroupRequest{
		Actor: commandActor("administrator"), GroupId: c, NewParentId: d, ExpectedRevision: nodes[c].GetGroup().GetRevision()})
	require.NoError(t, err)
	l.requireEffective(c, "1.1.0", d, "")
	require.True(t, l.decidedAt(c).After(before), "%v phải sau %v", l.decidedAt(c), before)

	// Đồng hồ PostgreSQL vừa lùi: quyết định mới vẫn không được cũ hơn quyết định trước.
	// Lùi trong 5 phút; xa hơn thì mốc bị coi là sai và được kéo về (06.21 mục 10, "Đồng hồ").
	l.exec(`UPDATE agent_group_version_target SET decided_at = date_trunc('milliseconds', now()) + interval '3 minutes' WHERE group_id = $1`, c)
	ahead := l.decidedAt(c)
	l.saveTarget(c, toVersion("1.2.0"))
	require.Equal(t, ahead.Add(time.Millisecond), l.decidedAt(c).In(ahead.Location()))

	// Xoá nhóm thì dòng đích của nó mất theo.
	nodes, _ = l.tree(commandActor("administrator"))
	require.NoError(t, l.remove(commandActor("administrator"), c, nodes[c].GetGroup().GetRevision()))
	require.Zero(t, l.count(`SELECT count(*) FROM agent_group_version_target WHERE group_id = $1`, c))
	l.requireSoundTree()
}

// TestNoTargetUntilSomeoneSetsOne (06.21 mục 18, ca 2): sau migration không nhóm nào có đích, Agent có hỗ trợ nhận nội dung
// rỗng; đặt đích thì nhận đủ phiên bản, mã nội dung, khoảng chờ và lúc quyết định; bỏ đích thì chỉ còn lúc quyết định.
func TestNoTargetUntilSomeoneSetsOne(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	require.Zero(t, l.count(`SELECT count(*) FROM agent_group_version_target WHERE target IS NOT NULL OR decided_at IS NOT NULL`))
	d, admin := l.delivery(30 * time.Minute)
	l.publish("1.1.0")
	machine := l.machines(contract.RootGroupID, 1, machineIn{opened: time.Minute})[0]
	l.declareVersion("1.0.0", true, machine)

	got := d.content(machine)
	require.NotNil(t, got, "Agent hỗ trợ nhận mục này dù chưa có đích")
	require.True(t, proto.Equal(&uplink.AgentVersionV1{}, got), "%v", got)

	request := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: contract.RootGroupID, AgentVersion: toVersion("1.1.0")}
	_, err := admin.SaveGroupPolicy(t.Context(), request)
	require.NoError(t, err)
	got = d.content(machine)
	sum := sha256.Sum256([]byte("1.1.0"))
	decided := l.decidedAt(contract.RootGroupID)
	require.True(t, proto.Equal(&uplink.AgentVersionV1{
		Version: "1.1.0", ManifestSha256: sum[:], JitterSeconds: 1800, DecidedAtUnixMs: decided.UnixMilli()}, got), "%v", got)

	// Gói không còn trong danh mục, rồi phiên bản đang ngừng: chỉ còn lúc quyết định.
	bare := &uplink.AgentVersionV1{DecidedAtUnixMs: decided.UnixMilli()}
	l.exec(`DELETE FROM package_catalog WHERE version = '1.1.0'`)
	got = d.content(machine)
	require.True(t, proto.Equal(bare, got), "%v", got)
	l.publish("1.1.0")
	l.exec(`INSERT INTO agent_version_halt (version, failed, tried) VALUES ('1.1.0', 5, 5)`)
	got = d.content(machine)
	require.True(t, proto.Equal(bare, got), "%v", got)
	require.True(t, l.get(contract.RootGroupID).GetEffectiveAgentVersion().GetHalted())
	l.exec(`DELETE FROM agent_version_halt`)

	request = &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: contract.RootGroupID, ExpectedVersion: 1, AgentVersion: inheritVersion()}
	_, err = admin.SaveGroupPolicy(t.Context(), request)
	require.NoError(t, err)
	got = d.content(machine)
	later := l.decidedAt(contract.RootGroupID)
	require.True(t, later.After(decided))
	require.True(t, proto.Equal(&uplink.AgentVersionV1{DecidedAtUnixMs: later.UnixMilli()}, got), "bỏ đích cũng là một quyết định: %v", got)

	// Đổi khoảng chờ cấu hình thì nội dung được ghi lại, còn lúc quyết định giữ nguyên.
	_, err = admin.SaveGroupPolicy(t.Context(), &am.SaveGroupPolicyRequest{
		Actor: commandActor("administrator"), GroupId: contract.RootGroupID, ExpectedVersion: 2, AgentVersion: toVersion("1.1.0")})
	require.NoError(t, err)
	decided = l.decidedAt(contract.RootGroupID)
	require.NoError(t, agentmanagement.RepairGroupTree(t.Context(), l.runtime, l.recorder(), time.Hour))
	require.EqualValues(t, 3600, d.content(machine).GetJitterSeconds())
	require.Equal(t, decided, l.decidedAt(contract.RootGroupID))
}

// TestSaveAgentVersionRefusals (06.21 mục 18, ca 3): chỉ chọn được phiên bản đang dùng được; gói bị khoá hay phiên bản bị
// ngừng không chặn việc sửa mục khác của nhóm đang lấy nó làm đích.
func TestSaveAgentVersionRefusals(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	l.publish("1.1.0", "1.2.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	l.exec(`INSERT INTO agent_version_halt (version, failed, tried) VALUES ('1.2.0', 5, 5)`)

	for _, tt := range []struct {
		name    string                  // Tên ca.
		setting *am.AgentVersionSetting // Thiết đặt gửi lên.
		code    codes.Code              // Mã gRPC phải trả.
		reason  string                  // Reason phải trả.
	}{
		{"không có trong danh mục", toVersion("9.9.9"), codes.FailedPrecondition, contract.AgentVersionUnavailable},
		{"đang ngừng", toVersion("1.2.0"), codes.FailedPrecondition, contract.AgentVersionHalted},
		{"thiếu một số", toVersion("1.2"), codes.InvalidArgument, contract.InvalidRequest},
		{"số 0 thừa", toVersion("1.02.0"), codes.InvalidArgument, contract.InvalidRequest},
		{"giữ nguyên mà kèm phiên bản", &am.AgentVersionSetting{Mode: am.AgentVersionMode_AGENT_VERSION_MODE_KEEP, Version: "1.1.0"}, codes.InvalidArgument, contract.InvalidRequest},
		{"không nói chọn gì", &am.AgentVersionSetting{}, codes.InvalidArgument, contract.InvalidRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := l.snapshot()
			request := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: group, ExpectedVersion: 1, AgentVersion: tt.setting}
			for _, dryRun := range []bool{true, false} { // Xem trước từ chối y như lúc lưu.
				request.DryRun = dryRun
				_, err := l.policy.SaveGroupPolicy(t.Context(), request)
				requireCommandError(t, err, tt.code, tt.reason)
			}
			require.Equal(t, before, l.snapshot())
		})
	}

	// Gói đang là đích bị khoá (rời danh mục): vẫn đổi được ổ khoá và lịch quét.
	l.exec(`DELETE FROM package_catalog WHERE version = '1.1.0'`)
	l.saveTarget(group, lockedTo(toVersion("1.1.0")))
	l.save(group, l.get(group).GetVersion(), weekdayScan(), false)
	require.False(t, l.get(group).GetEffectiveAgentVersion().GetAvailable())
	require.Equal(t, "1.1.0", l.get(group).GetEffectiveAgentVersion().GetVersion())
}

// TestOtherSavesLeaveTheTargetAlone (06.21 mục 18, ca 4): lưu lịch quét, và lưu bằng Console cũ không gửi mục này, không
// đổi đích, không đổi lúc quyết định, không mất dấu xác nhận.
func TestOtherSavesLeaveTheTargetAlone(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	l.publish("1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, lockedTo(toVersion("1.1.0")))
	// Ghi thẳng dấu, để bài này chỉ kiểm việc các lần lưu khác không xoá nó.
	l.exec(`UPDATE agent_group_version_target SET downgrade_confirmed_at = decided_at, downgrade_content = '\x2801' WHERE group_id = $1`, group)
	row := func() string {
		var out string
		require.NoError(t, l.super.QueryRowContext(t.Context(),
			`SELECT to_jsonb(x)::text FROM agent_group_version_target x WHERE group_id = $1`, group).Scan(&out))
		return out
	}
	before := row()
	l.save(group, 1, weekdayScan(), true)
	require.Equal(t, before, row())
	l.saveLists(group, folders(`D:\a`, 1), nil)
	require.Equal(t, before, row())
	setting := l.get(group).GetAgentVersion()
	require.Equal(t, []any{am.AgentVersionMode_AGENT_VERSION_MODE_VERSION, "1.1.0", true},
		[]any{setting.GetMode(), setting.GetVersion(), setting.GetLocked()}, "thiết đặt riêng đi theo sang phiên bản policy mới")
}

// TestOldBinaryKeepsTheTarget (06.21 mục 18, ca 5; mục 6.3): bản cũ lưu một phiên bản policy thì đích còn nguyên và quay về
// phiên bản đó cũng không đổi đích; yêu cầu quay về thiếu includes_agent_version giữ đích; bản cũ xoá nhóm rồi bản mới dựng
// lại thì nhóm không có đích.
func TestOldBinaryKeepsTheTarget(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	l.publish("1.1.0", "1.2.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0")) // Phiên bản policy 1.

	// Bản cũ lưu phiên bản 2: chỉ có dòng policy và số phiên bản, không biết gì về phiên bản đích.
	l.exec(`INSERT INTO agent_group_policy (group_id, version, origin, created_by, created_by_name) VALUES ($1, 2, 'save', gen_random_uuid(), 'cũ')`, group)
	l.exec(`UPDATE agent_group SET policy_version = 2 WHERE group_id = $1`, group)
	require.NoError(t, agentmanagement.RepairGroupTree(t.Context(), l.runtime, l.recorder(), 0))
	l.requireEffective(group, "1.1.0", group, "")

	l.saveTarget(group, toVersion("1.2.0")) // Phiên bản 3.
	restore := func(version int32, includes bool) {
		t.Helper()
		_, err := l.policy.RestorePolicyVersion(t.Context(), &am.RestorePolicyVersionRequest{Actor: commandActor("administrator"), GroupId: group,
			Version: version, ExpectedVersion: l.get(group).GetVersion(), IncludesAgentVersion: includes})
		require.NoError(t, err)
	}
	restore(2, true) // Phiên bản của bản cũ không nói gì về đích.
	l.requireEffective(group, "1.2.0", group, "")
	restore(1, false) // Console cũ không cho người dùng thấy đích sẽ đổi.
	l.requireEffective(group, "1.2.0", group, "")
	restore(1, true)
	l.requireEffective(group, "1.1.0", group, "")

	history := func(version int32) *am.GetPolicyVersionResponse {
		t.Helper()
		out, err := l.policy.GetPolicyVersion(t.Context(), &am.GetPolicyVersionRequest{Actor: commandActor("read_only"), GroupId: group, Version: version})
		require.NoError(t, err)
		return out
	}
	require.Nil(t, history(2).GetAgentVersion(), "phiên bản của bản cũ không có mục này")
	require.Nil(t, history(2).GetPreviousAgentVersion(), "không nói gì về đích thì cũng không có gì để so")
	require.Equal(t, "1.2.0", history(3).GetAgentVersion().GetVersion())
	require.Equal(t, "1.1.0", history(3).GetPreviousAgentVersion().GetVersion(), "bỏ qua phiên bản của bản cũ")

	// Bản cũ xoá nhóm còn Máy: nó không biết bảng đích. Bản mới dựng lại nhóm mà không mang theo đích.
	l.machines(group, 1, machineIn{opened: time.Hour})
	l.exec(`UPDATE agent_group SET deleted_at = now() WHERE group_id = $1`, group)
	before := l.decidedAt(group)
	require.NoError(t, agentmanagement.RepairGroupTree(t.Context(), l.runtime, l.recorder(), 0))
	l.requireEffective(group, "", "", "")
	require.Equal(t, am.AgentVersionMode_AGENT_VERSION_MODE_INHERIT, l.get(group).GetAgentVersion().GetMode())
	require.True(t, l.decidedAt(group).After(before), "mất đích cũng là một quyết định mới")
	l.requireSoundTree()
}

// TestMachinesOfATargetAreCountedByUpgradeState (06.21 mục 5.2, 6.2 và 18, ca 7): bản xem trước đếm trước khi lưu và không
// ghi gì; Agent chưa khai mục này, hay khai bản không phải ba số, không nhận đích; trạng thái policy chung và cờ chậm
// không đổi.
func TestMachinesOfATargetAreCountedByUpgradeState(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	d, _ := l.delivery(0)
	l.publish("1.10.0")
	parent := l.group("Kế toán", "")
	child, own := l.group("Kế toán kho", parent), l.group("Kế toán trưởng", parent)
	l.saveTarget(own, keepVersion())
	l.exec(`UPDATE agent_group_policy_target SET changed_at = now() - interval '1 hour'`)
	online := machineIn{opened: time.Hour, report: "applied"}
	lower := l.machines(parent, 2, online)
	l.declareVersion("1.9.0", true, lower...) // 1.9.0 thấp hơn 1.10.0: so theo số, không theo chữ.
	higher := l.machines(child, 1, online)
	l.declareVersion("2.0.0", true, higher...)
	same := l.machines(child, 1, online)
	l.declareVersion("1.10.0", true, same...)
	silent := l.machines(child, 1, online) // Chưa khai mục phiên bản đích.
	l.declareVersion("1.0.0", false, silent...)
	odd := l.machines(child, 1, online) // Khai mục mà bản không phải ba số.
	l.declareVersion("0.0.0-sim", true, odd...)
	l.machines(child, 1, machineIn{}) // Chưa mở phiên nào.
	skipped := l.machines(own, 1, online)
	l.declareVersion("1.0.0", true, skipped...)

	admin := commandActor("administrator")
	policyCounts := func() []uint32 {
		nodes, _ := l.tree(admin)
		n := nodes[child]
		return []uint32{n.GetApplied(), n.GetPending(), n.GetSlow(), n.GetFailed(), n.GetUnsupported()}
	}
	before, snapshot := policyCounts(), l.snapshot()

	request := &am.SaveGroupPolicyRequest{Actor: admin, GroupId: parent, DryRun: true, AgentVersion: toVersion("1.10.0")}
	preview, err := l.policy.SaveGroupPolicy(t.Context(), request)
	require.NoError(t, err)
	up := preview.GetImpact().GetUpgrade()
	// Nhóm tự đặt "giữ nguyên" không nhận đích nên Máy của nó không được đếm.
	require.Equal(t, []uint32{7, 2, 1, 1, 2}, []uint32{up.GetMachines(), up.GetUpgrade(), up.GetDowngrade(), up.GetOnTarget(), up.GetUnsupported()})
	require.EqualValues(t, 2000, up.GetDownloadBytes())
	require.Equal(t, snapshot, l.snapshot(), "xem trước không ghi gì")
	nodes, _ := l.tree(admin)
	require.Nil(t, nodes[child].GetUpgrade(), "chưa có đích thì không có số")

	l.saveTarget(parent, toVersion("1.10.0"))
	nodes, _ = l.tree(admin)
	require.True(t, proto.Equal(&am.UpgradeCounts{Waiting: 2}, nodes[parent].GetUpgrade()), "%v", nodes[parent].GetUpgrade())
	require.True(t, proto.Equal(&am.UpgradeCounts{OnTarget: 1, Higher: 1, Unsupported: 2, Waiting: 1}, nodes[child].GetUpgrade()), "%v", nodes[child].GetUpgrade())
	require.Nil(t, nodes[own].GetUpgrade())
	require.Equal(t, before, policyCounts(), "mục này không tham gia trạng thái policy chung")

	require.Equal(t, "1.10.0", d.content(lower[0]).GetVersion())
	require.Nil(t, d.content(silent[0]))
	require.Nil(t, d.content(odd[0]))

	// Người chỉ có một nhóm thấy số của đúng nhóm đó, và không thấy tên nhóm nguồn ngoài phạm vi.
	scoped := commandActor("read_only", child)
	nodes, _ = l.tree(scoped)
	require.NotNil(t, nodes[child].GetUpgrade())
	out, err := l.policy.GetGroupPolicy(t.Context(), &am.GetGroupPolicyRequest{Actor: scoped, GroupId: child})
	require.NoError(t, err)
	require.Equal(t, "1.10.0", out.GetEffectiveAgentVersion().GetVersion())
	require.Empty(t, out.GetEffectiveAgentVersion().GetSource().GetName())
}

// TestRestoreNeverConfirmsADowngrade (06.21 mục 18, ca 32; Đ7): quay về phiên bản policy có đích thấp hơn không kèm xác
// nhận thì không Máy nào hạ.
func TestRestoreNeverConfirmsADowngrade(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	d, _ := l.delivery(0)
	l.publish("1.1.0", "1.3.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	l.saveTarget(group, toVersion("1.3.0"))
	machine := l.machines(group, 1, machineIn{opened: time.Minute})[0]
	l.declareVersion("1.3.0", true, machine)

	_, err := l.policy.RestorePolicyVersion(t.Context(), &am.RestorePolicyVersionRequest{
		Actor: commandActor("administrator"), GroupId: group, Version: 1, ExpectedVersion: 2, IncludesAgentVersion: true})
	require.NoError(t, err)
	got := d.content(machine)
	require.Equal(t, "1.1.0", got.GetVersion())
	require.Zero(t, got.GetDowngradeConfirmedAtUnixMs())
	nodes, _ := l.tree(commandActor("administrator"))
	require.EqualValues(t, 1, nodes[group].GetUpgrade().GetHigher())
}

// TestAgentVersionPermissionsAndAudit (06.21 mục 13 và 18, ca 33): chỉ Administrator phạm vi toàn bộ đặt được đích; mỗi lần
// đặt, và mỗi nhóm mất giá trị, có đúng một dòng kiểm toán; danh sách phiên bản cho cả ba vai trò.
func TestAgentVersionPermissionsAndAudit(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	l.publish("1.1.0", "1.2.0")
	parent := l.group("Kế toán", "")
	child := l.group("Kế toán kho", parent)
	machine := l.machines(parent, 1, machineIn{opened: time.Hour})[0]
	l.declareVersion("1.0.0", true, machine)

	for _, actor := range []*am.AdminActor{commandActor("soc_analyst"), commandActor("read_only"), commandActor("administrator", parent)} {
		request := &am.SaveGroupPolicyRequest{Actor: actor, GroupId: parent, AgentVersion: toVersion("1.1.0")}
		_, err := l.policy.SaveGroupPolicy(t.Context(), request)
		requireCommandError(t, err, codes.PermissionDenied, iam.Forbidden)
		l.requireAudit(actor, "agent_policy.save", parent, iam.Forbidden, "")
	}

	l.saveTarget(child, toVersion("1.2.0"))
	admin := commandActor("administrator")
	request := &am.SaveGroupPolicyRequest{Actor: admin, GroupId: parent, DryRun: true, AgentVersion: lockedTo(toVersion("1.1.0"))}
	preview, err := l.policy.SaveGroupPolicy(t.Context(), request)
	require.NoError(t, err)
	require.Empty(t, l.treeAudits(admin), "xem trước không ghi kiểm toán")
	request.DryRun, request.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
	_, err = l.policy.SaveGroupPolicy(t.Context(), request)
	require.NoError(t, err)

	audits := l.treeAudits(admin) // Xếp theo hành động: clear trước save.
	require.Len(t, audits, 2)
	detail := func(a commandAudit, key string) any {
		t.Helper()
		var out map[string]any
		require.NoError(t, json.Unmarshal([]byte(a.Details), &out))
		return out[key]
	}
	require.Equal(t, []string{"agent_policy.clear", child, "success"}, []string{audits[0].Action, audits[0].ObjectID, audits[0].Outcome})
	require.Equal(t, map[string]any{"mode": "version", "version": "1.2.0", "locked": false}, detail(audits[0], "lost_agent_version"))
	require.Equal(t, []string{"agent_policy.save", parent, "success"}, []string{audits[1].Action, audits[1].ObjectID, audits[1].Outcome})
	require.Equal(t, map[string]any{"mode": "inherit", "locked": false}, detail(audits[1], "agent_version_before"))
	require.Equal(t, map[string]any{"mode": "version", "version": "1.1.0", "locked": true}, detail(audits[1], "agent_version_after"))
	require.EqualValues(t, 1, detail(audits[1], "upgrade_machines"))
	require.EqualValues(t, 0, detail(audits[1], "downgrade_machines"))

	// Danh sách phiên bản: cả ba vai trò, số cao trước, kèm phiên bản đang ngừng kể cả khi gói đã mất.
	l.exec(`INSERT INTO agent_version_halt (version, failed, tried) VALUES ('1.10.0', 5, 7)`)
	client := l.upgradeClient()
	for _, role := range []string{"administrator", "soc_analyst", "read_only"} {
		out, err := client.ListAgentVersions(t.Context(), &am.ListAgentVersionsRequest{Actor: commandActor(role)})
		require.NoError(t, err, role)
		got := []string{}
		for _, v := range out.GetVersions() {
			got = append(got, v.GetVersion())
		}
		require.Equal(t, []string{"1.10.0", "1.2.0", "1.1.0"}, got)
		require.False(t, out.GetVersions()[0].GetAvailable())
		require.EqualValues(t, []uint32{5, 7}, []uint32{out.GetVersions()[0].GetHalt().GetFailed(), out.GetVersions()[0].GetHalt().GetTried()})
		require.True(t, out.GetVersions()[1].GetAvailable())
		require.Nil(t, out.GetVersions()[1].GetHalt())
	}
	_, err = client.ListAgentVersions(t.Context(), &am.ListAgentVersionsRequest{Actor: commandActor("khách")})
	requireCommandError(t, err, codes.PermissionDenied, iam.Forbidden)
}

// upgradeClient mở AgentUpgradeService bằng danh tính API Gateway.
func (l *groupTreeLab) upgradeClient() am.AgentUpgradeServiceClient {
	l.t.Helper()
	srv := agentmanagement.NewGRPCServer(l.runtime, l.ca, loadInternalIdentity(l.t, l.identities, mtls.AgentManagement), agentmanagement.ServerOptions{
		AgentCertTTL: time.Hour, Log: slog.New(slog.DiscardHandler),
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(l.t, err)
	go func() { _ = srv.Serve(listener) }()
	l.t.Cleanup(srv.Stop)
	identity := loadInternalIdentity(l.t, l.identities, mtls.APIGateway)
	conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(l.t, err)
	l.t.Cleanup(func() { _ = conn.Close() })
	return am.NewAgentUpgradeServiceClient(conn)
}

// TestUpgradePagesAtTenThousandMachines (06.21 mục 18, ca 36): cây nhóm, trang Nhóm và bản xem trước đếm 10.000 Máy trong hạn
// 5 giây mà API Gateway đặt cho một lời gọi. Ngưỡng thiết kế là 1 giây trên máy không tải; bài ghi số đo vào log.
func TestUpgradePagesAtTenThousandMachines(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	l.publish("1.1.0")
	group := l.group("Kế toán", "")
	ids := make([]string, 10_000)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	tx, err := l.super.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	for _, query := range []string{
		`SET LOCAL session_replication_role = replica`, // Bỏ khoá ngoại tới token, như machines().
		`INSERT INTO machine SELECT id, id::text, 'verified' FROM unnest($1::uuid[]) AS id`,
		`INSERT INTO agent (agent_id, install_id, public_key_sha256, group_id, enrolled_with_token_id, machine_guid, hostname,
		                    os_version, agent_version, enroll_response, machine_id, lifecycle)
		 SELECT id, gen_random_uuid(), decode(repeat('00', 32), 'hex'), $2, gen_random_uuid(), id::text, 'KT', 'w', '1.0.0', '', id, 'active'
		 FROM unnest($1::uuid[]) AS id`,
		`INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after)
		 SELECT 'a' || replace(id::text, '-', ''), id, now() - interval '1 day', now() + interval '1 year' FROM unnest($1::uuid[]) AS id`,
		`INSERT INTO agent_session (session_id, agent_id, certificate_serial_hex, gateway_service, gateway_instance_id, opened_at, last_seen_at)
		 SELECT gen_random_uuid(), id, 'a' || replace(id::text, '-', ''), 'agent-gateway', 'g', now() - interval '1 hour', now()
		 FROM unnest($1::uuid[]) AS id`,
		`INSERT INTO agent_policy (agent_id, section, supported, reported_at) SELECT id, 'agent_version', true, now() FROM unnest($1::uuid[]) AS id`,
	} {
		args := []any{}
		for n, arg := range []any{ids, group} {
			if placeholder := []string{"$1", "$2"}[n]; strings.Contains(query, placeholder) {
				args = append(args, arg)
			}
		}
		_, err := tx.ExecContext(t.Context(), query, args...)
		require.NoError(t, err, query)
	}
	require.NoError(t, tx.Commit())
	l.exec(`ANALYZE`) // Máy thật có thống kê; bảng vừa nạp thì chưa.

	timed := func(name string, call func(ctx context.Context) error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		begin := time.Now()
		require.NoError(t, call(ctx), name)
		t.Logf("%s: %s", name, time.Since(begin))
	}
	admin := commandActor("administrator")
	timed("xem trước đặt đích", func(ctx context.Context) error {
		out, err := l.policy.SaveGroupPolicy(ctx, &am.SaveGroupPolicyRequest{Actor: admin, GroupId: group, DryRun: true, AgentVersion: toVersion("1.1.0")})
		require.EqualValues(t, 10_000, out.GetImpact().GetUpgrade().GetUpgrade())
		return err
	})
	l.saveTarget(group, toVersion("1.1.0"))
	timed("cây nhóm", func(ctx context.Context) error {
		out, err := l.policy.GetGroupTree(ctx, &am.GetGroupTreeRequest{Actor: admin})
		for _, node := range out.GetGroups() {
			if node.GetGroup().GetGroupId() == group {
				require.EqualValues(t, 10_000, node.GetUpgrade().GetWaiting())
			}
		}
		return err
	})
	timed("trang một nhóm", func(ctx context.Context) error {
		_, err := l.policy.GetGroupPolicy(ctx, &am.GetGroupPolicyRequest{Actor: admin, GroupId: group})
		return err
	})
}
