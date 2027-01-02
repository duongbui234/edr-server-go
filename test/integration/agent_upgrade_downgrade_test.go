package integration

// Hạ phiên bản Agent chỉ khi có xác nhận (06.21 mục 6.1, 10 và 18, ca 29–31g; phiếu Phase 6 số 14). Các bài ở đây xác nhận
// bằng đúng yêu cầu mà Console gửi, trên PostgreSQL thật. Phần "phải làm gì" của Agent có bài riêng ở internal/agentsim.

import (
	"bytes"
	"context"
	"math/rand/v2"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// downgradeRequest là yêu cầu "Hạ các Máy này" như Console gửi: chọn version cho group, đánh dấu xác nhận, kèm đúng số Máy
// và danh sách nhóm mất giá trị mà bản xem trước ngay lúc này cho thấy. Trả yêu cầu lưu thật, chưa gửi.
func (l *groupTreeLab) downgradeRequest(group, version string) *am.SaveGroupPolicyRequest {
	l.t.Helper()
	req := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: group, ExpectedVersion: l.get(group).GetVersion(),
		AgentVersion: toVersion(version), ConfirmDowngrade: true, DryRun: true}
	preview, err := l.policy.SaveGroupPolicy(l.t.Context(), req)
	require.NoError(l.t, err)
	req.DryRun, req.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
	req.ConfirmDowngradeMachines = preview.GetImpact().GetUpgrade().GetMachines()
	return req
}

// downgrade xác nhận hạ group về version và đòi server nhận.
func (l *groupTreeLab) downgrade(group, version string) {
	l.t.Helper()
	_, err := l.policy.SaveGroupPolicy(l.t.Context(), l.downgradeRequest(group, version))
	require.NoError(l.t, err)
}

// restoreAgentVersion quay group về phiên bản policy version, lấy cả phiên bản Agent đích, như trang Lịch sử: xem trước rồi
// lưu. confirm là có đánh dấu "Hạ các Máy này". arrive chạy giữa hai bước, nil là không làm gì. Trả lỗi của bước bị từ chối.
func (l *groupTreeLab) restoreAgentVersion(group string, version int32, confirm bool, arrive func()) error {
	l.t.Helper()
	req := &am.RestorePolicyVersionRequest{Actor: commandActor("administrator"), GroupId: group, Version: version,
		ExpectedVersion: l.get(group).GetVersion(), IncludesAgentVersion: true, ConfirmDowngrade: confirm, DryRun: true}
	preview, err := l.policy.RestorePolicyVersion(l.t.Context(), req)
	if err != nil {
		return err
	}
	req.DryRun, req.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
	req.ConfirmDowngradeMachines = preview.GetImpact().GetUpgrade().GetMachines()
	if arrive != nil {
		arrive()
	}
	_, err = l.policy.RestorePolicyVersion(l.t.Context(), req)
	return err
}

// marks đếm số nhóm đang có dấu xác nhận hạ.
func (l *groupTreeLab) marks() int {
	l.t.Helper()
	return l.count(`SELECT count(*) FROM agent_group_version_target WHERE downgrade_confirmed_at IS NOT NULL`)
}

// applies cho biết dấu xác nhận hạ đang có của nhóm Máy có lúc nào áp dụng cho Máy đó không, kể cả khi đồng hồ chạy tới:
// server chỉ giao dấu muộn hơn lúc Máy vào nhóm (06.21 mục 4.2).
func (l *groupTreeLab) applies(agentID string) bool {
	l.t.Helper()
	var out bool
	require.NoError(l.t, l.super.QueryRowContext(l.t.Context(), `
		SELECT COALESCE(t.downgrade_confirmed_at > COALESCE(a.group_changed_at, a.enrolled_at), false)
		FROM agent a JOIN agent_group_version_target t USING (group_id) WHERE a.agent_id = $1`, agentID).Scan(&out))
	return out
}

// TestConfirmedDowngradeReachesOnlyThatBranch (06.21 mục 6.1, 10, 15; mục 18, ca 29, 31c và 31e; phiếu 14 tiêu chí 1, 2, 8):
// đích thấp hơn chưa làm Máy nào hạ; bản xem trước nói số Máy sẽ hạ kể cả khi đích không đổi; xác nhận thì nhóm đó và nhóm con
// kế thừa hạ, nhóm khác không; trang sang Đang chờ ngay dù Agent còn nhắc HELD; xác nhận không còn sau khi đổi đích.
func TestConfirmedDowngradeReachesOnlyThatBranch(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	delivery, _ := l.delivery(0)
	l.publish("1.0.0", "1.1.0")
	parent := l.group("Kế toán", "")
	child := l.group("Kế toán kho", parent)
	other := l.group("Kho", "")
	l.saveTarget(parent, toVersion("1.1.0"))
	l.saveTarget(other, toVersion("1.1.0"))
	own := l.agents(parent, "1.1.0", 1)[0]
	inherited := l.agents(child, "1.1.0", 1)[0]
	outside := l.agents(other, "1.1.0", 1)[0]

	l.saveTarget(parent, toVersion("1.0.0"))
	l.saveTarget(other, toVersion("1.0.0"))
	for _, a := range []*upgradeAgent{own, inherited, outside} {
		a.open("1.1.0", nil)
		require.False(t, a.ask("1.0.0", saysDownloading), "đích thấp hơn mà chưa ai xác nhận")
		require.Equal(t, contract.UpgradeHigher, a.shown().GetState())
	}
	require.False(t, own.send(&uplink.UpgradeStatus{Version: "1.0.0", State: saysHeld}))
	require.Equal(t, contract.UpgradeHigher, own.shown().GetState())

	preview, err := l.policy.SaveGroupPolicy(t.Context(), &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: parent,
		ExpectedVersion: l.get(parent).GetVersion(), AgentVersion: toVersion("1.0.0"), DryRun: true})
	require.NoError(t, err)
	impact := preview.GetImpact().GetUpgrade()
	require.Equal(t, []uint32{2, 2}, []uint32{impact.GetMachines(), impact.GetDowngrade()}, "đích không đổi vẫn phải nói số Máy trước khi đánh dấu")
	require.Zero(t, l.marks(), "xem trước không ghi gì")

	decided := l.decidedAt(parent)
	l.downgrade(parent, "1.0.0")
	require.Equal(t, decided, l.decidedAt(parent), "xác nhận không phải một quyết định đích mới")
	for _, a := range []*upgradeAgent{own, inherited} {
		require.Equal(t, contract.UpgradeWaiting, a.shown().GetState())
		got := delivery.content(a.id)
		require.Equal(t, "1.0.0", got.GetVersion())
		require.NotZero(t, got.GetDowngradeConfirmedAtUnixMs())
		require.GreaterOrEqual(t, got.GetDowngradeConfirmedAtUnixMs(), got.GetDecidedAtUnixMs(), "dấu cũ hơn quyết định thì Agent bỏ qua")
	}
	own.open("1.1.0", &uplink.UpgradeStatus{Version: "1.0.0", State: saysHeld})
	require.Equal(t, contract.UpgradeWaiting, own.shown().GetState(), "HELD trong Hello là câu trả lời cho lần trước")
	require.True(t, own.ask("1.0.0", saysDownloading))
	require.True(t, inherited.ask("1.0.0", saysDownloading))

	outside.open("1.1.0", nil)
	require.Zero(t, delivery.content(outside.id).GetDowngradeConfirmedAtUnixMs())
	require.False(t, outside.ask("1.0.0", saysDownloading))
	require.Equal(t, contract.UpgradeHigher, outside.shown().GetState())
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_group_policy_agent_version v JOIN agent_group g USING (group_id)
		WHERE v.group_id = $1 AND v.version = g.policy_version AND v.downgrade_confirmed`, parent), "lịch sử ghi có xác nhận")
	require.Equal(t, 1, l.count(`SELECT count(*) FROM audit_events
		WHERE action = 'agent_policy.save' AND object_id = $1 AND details::jsonb @> '{"confirm_downgrade": true}'`, parent))

	// Xác nhận gắn với đúng đích lúc bấm: đổi đích rồi chọn lại 1.0.0 mà không xác nhận thì không Máy nào hạ nữa.
	l.saveTarget(parent, toVersion("1.1.0"))
	l.saveTarget(parent, toVersion("1.0.0"))
	require.Zero(t, l.marks())
	require.False(t, inherited.ask("1.0.0", saysDownloading))
	require.Empty(t, l.errors.String())
}

// TestConfirmationThatAlsoLocksReachesGroupsThatLoseTheirTarget (06.21 mục 6.1; phiếu 14 tiêu chí 1, 2): một lần lưu vừa khoá
// vừa xác nhận thì nhóm con vừa mất đích riêng cũng nhận dấu. Máy của nó đã nằm trong số mà bản xem trước nói.
func TestConfirmationThatAlsoLocksReachesGroupsThatLoseTheirTarget(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.0.0", "1.1.0")
	parent := l.group("Kế toán", "")
	child := l.group("Kế toán kho", parent)
	l.saveTarget(parent, toVersion("1.1.0"))
	l.saveTarget(child, toVersion("1.1.0")) // Đích riêng, sẽ mất khi nhóm cha khoá.
	machine := l.agents(child, "1.1.0", 1)[0]

	locked := toVersion("1.0.0")
	locked.Locked = true
	req := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: parent, ExpectedVersion: l.get(parent).GetVersion(),
		AgentVersion: locked, DryRun: true}
	preview, err := l.policy.SaveGroupPolicy(t.Context(), req)
	require.NoError(t, err)
	require.Len(t, preview.GetImpact().GetLosses(), 1)
	require.EqualValues(t, 1, preview.GetImpact().GetUpgrade().GetDowngrade())
	req.DryRun, req.ConfirmedLosses = false, preview.GetImpact().GetLossesDigest()
	req.ConfirmDowngrade, req.ConfirmDowngradeMachines = true, preview.GetImpact().GetUpgrade().GetMachines()
	_, err = l.policy.SaveGroupPolicy(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, 2, l.marks())
	require.True(t, l.applies(machine.id))
}

// TestMachinesThatArriveLaterKeepTheirVersion (06.21 mục 4.1 và 10; mục 18, ca 30 và 31a; phiếu 14 tiêu chí 3, 6): Máy chuyển
// vào hay đăng ký vào sau lần xác nhận giữ bản đang chạy, kể cả khi đồng hồ PostgreSQL vừa lùi nên giờ vào nhóm sớm hơn dấu.
// Cả một nhóm dời xuống dưới nhóm đã xác nhận cũng vậy.
func TestMachinesThatArriveLaterKeepTheirVersion(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	delivery, _ := l.delivery(0)
	l.publish("1.0.0", "1.1.0")
	from := l.group("Kinh doanh", "")
	group := l.group("Kế toán", "")
	l.saveTarget(from, toVersion("1.1.0"))
	l.saveTarget(group, toVersion("1.1.0"))
	movers := l.agents(from, "1.1.0", 2)
	branch := l.group("Nhân sự", "") // Chưa đặt đích; Máy của nó có trước lần xác nhận.
	staff := l.agents(branch, "1.1.0", 1)[0]
	l.downgrade(group, "1.0.0")

	// Dời cả nhóm: Máy không đổi nhóm nên giờ vào nhóm vẫn sớm hơn dấu. Chỉ việc dấu là của từng dòng đích, không chép từ
	// nhóm cha, giữ cho nó không hạ.
	_, err := l.policy.MoveAgentGroup(t.Context(), &am.MoveAgentGroupRequest{
		Actor: commandActor("administrator"), GroupId: branch, NewParentId: group, ExpectedRevision: 1})
	require.NoError(t, err)
	staff.open("1.1.0", nil)
	require.Equal(t, "1.0.0", delivery.content(staff.id).GetVersion(), "nhóm vừa dời lấy đích của nhóm cha")
	require.Zero(t, delivery.content(staff.id).GetDowngradeConfirmedAtUnixMs())
	require.False(t, staff.ask("1.0.0", saysDownloading))
	require.Equal(t, contract.UpgradeHigher, staff.shown().GetState())

	move := func(a *upgradeAgent) {
		t.Helper()
		out, err := l.policy.MoveMachines(t.Context(), machineMoveRequest(commandActor("administrator"), group, from, a.id))
		require.NoError(t, err)
		require.Equal(t, []string{"moved"}, machineMoveResults(out))
	}

	move(movers[0])
	movers[0].open("1.1.0", nil)
	got := delivery.content(movers[0].id)
	require.Equal(t, "1.0.0", got.GetVersion())
	require.Zero(t, got.GetDowngradeConfirmedAtUnixMs())
	require.False(t, movers[0].ask("1.0.0", saysDownloading))
	require.Equal(t, contract.UpgradeHigher, movers[0].shown().GetState())

	// Đồng hồ lùi ngay sau lần xác nhận: dấu nằm hơi ở tương lai, trong mức không bị coi là sai. Máy tới lúc này không được hạ,
	// cả khi giờ thật tới mốc của dấu.
	l.exec(`UPDATE agent_group_version_target SET downgrade_confirmed_at = date_trunc('milliseconds', now()) + interval '3 minutes'
	        WHERE group_id = $1`, group)
	move(movers[1])
	require.False(t, l.applies(movers[1].id), "Máy chuyển vào")

	token, err := agentmanagement.CreateToken(t.Context(), l.runtime,
		agentmanagement.TokenSpec{Group: "Kế toán", MaxUses: 1, TTL: time.Hour, CreatedBy: "test"})
	require.NoError(t, err)
	enrolled, err := l.sessions.Enroll(t.Context(), &am.EnrollRequest{Request: pendingEnrollInput(t, token, uuid.NewString())})
	require.NoError(t, err)
	require.False(t, l.applies(enrolled.GetResponse().GetAgentId()), "Máy đăng ký vào")
}

// TestConfirmationIsRefusedWhenTheGroupHasGrown (06.21 mục 6.1 bước 4; mục 18, ca 31e; phiếu 14 tiêu chí 8): nhóm thêm Máy sau
// lúc xem thì từ chối và không đổi gì; Máy vốn trong nhóm vừa lên bản cao, hay nhóm bớt Máy, thì không.
func TestConfirmationIsRefusedWhenTheGroupHasGrown(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.0.0", "1.1.0")
	from := l.group("Kinh doanh", "")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	l.agents(group, "1.1.0", 2)
	late := l.agents(group, "1.0.0", 1)[0]
	movers := l.agents(from, "1.1.0", 2)
	move := func(to, out string, a *upgradeAgent) {
		t.Helper()
		_, err := l.policy.MoveMachines(t.Context(), machineMoveRequest(commandActor("administrator"), to, out, a.id))
		require.NoError(t, err)
	}

	request := l.downgradeRequest(group, "1.0.0")
	require.EqualValues(t, 3, request.GetConfirmDowngradeMachines())
	move(group, from, movers[0])
	before := l.snapshot()
	_, err := l.policy.SaveGroupPolicy(t.Context(), request)
	requireCommandError(t, err, codes.FailedPrecondition, contract.DowngradeCountChanged)
	require.Equal(t, before, l.snapshot())
	require.Zero(t, l.marks())

	// Xem lại thì thấy số mới. Máy vốn trong nhóm vừa lên 1.1.0 không làm lần lưu bị từ chối.
	request = l.downgradeRequest(group, "1.0.0")
	require.EqualValues(t, 4, request.GetConfirmDowngradeMachines())
	l.exec(`UPDATE agent SET agent_version = '1.1.0' WHERE agent_id = $1`, late.id)
	_, err = l.policy.SaveGroupPolicy(t.Context(), request)
	require.NoError(t, err)
	require.Equal(t, 1, l.marks())

	// Máy đăng ký sau lúc xem cũng là thêm Máy.
	request = l.downgradeRequest(group, "1.0.0")
	token, err := agentmanagement.CreateToken(t.Context(), l.runtime,
		agentmanagement.TokenSpec{Group: "Kế toán", MaxUses: 1, TTL: time.Hour, CreatedBy: "test"})
	require.NoError(t, err)
	_, err = l.sessions.Enroll(t.Context(), &am.EnrollRequest{Request: pendingEnrollInput(t, token, uuid.NewString())})
	require.NoError(t, err)
	_, err = l.policy.SaveGroupPolicy(t.Context(), request)
	requireCommandError(t, err, codes.FailedPrecondition, contract.DowngradeCountChanged)

	// Nhóm bớt Máy thì mọi Máy còn lại đều đã nằm trong số người dùng thấy.
	request = l.downgradeRequest(group, "1.0.0")
	move(from, group, movers[0])
	_, err = l.policy.SaveGroupPolicy(t.Context(), request)
	require.NoError(t, err)
}

// TestConfirmationIsRefusedWhenItCannotApply (06.21 mục 6.1 và 18, ca 3): xác nhận chỉ đi kèm một số phiên bản đặt được cho
// chính nhóm đang lưu; xem trước từ chối y như lúc lưu. Phiên bản đang ngừng vẫn xác nhận được khi đích không đổi.
func TestConfirmationIsRefusedWhenItCannotApply(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	l.publish("1.0.0", "1.1.0", "1.2.0")
	group := l.group("Kế toán", "")
	locked := l.group("Kho", "")
	under := l.group("Kho lẻ", locked)
	gone := l.group("Kinh doanh", "")
	l.saveTarget(group, toVersion("1.1.0"))
	l.saveTarget(locked, lockedTo(toVersion("1.1.0")))
	l.saveTarget(gone, toVersion("1.2.0"))
	l.exec(`DELETE FROM package_catalog WHERE version = '1.2.0'`)

	for _, tt := range []struct {
		name    string                  // Tên ca.
		group   string                  // Nhóm được lưu.
		setting *am.AgentVersionSetting // Thiết đặt gửi kèm xác nhận; nil là yêu cầu không gửi mục này.
		code    codes.Code              // Mã gRPC phải trả.
		reason  string                  // Reason phải trả.
	}{
		{"giữ nguyên", group, keepVersion(), codes.InvalidArgument, contract.ConfirmDowngradeNotAllowed},
		{"theo nhóm cha", group, inheritVersion(), codes.InvalidArgument, contract.ConfirmDowngradeNotAllowed},
		{"không gửi mục phiên bản", group, nil, codes.InvalidArgument, contract.ConfirmDowngradeNotAllowed},
		{"nhóm dưới ổ khoá", under, toVersion("1.0.0"), codes.FailedPrecondition, contract.PolicySectionLocked},
		{"gói không còn", gone, toVersion("1.2.0"), codes.FailedPrecondition, contract.AgentVersionUnavailable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := l.snapshot()
			request := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: tt.group,
				ExpectedVersion: l.get(tt.group).GetVersion(), AgentVersion: tt.setting, ConfirmDowngrade: true, ConfirmDowngradeMachines: 100}
			for _, dryRun := range []bool{true, false} {
				request.DryRun = dryRun
				_, err := l.policy.SaveGroupPolicy(t.Context(), request)
				requireCommandError(t, err, tt.code, tt.reason)
			}
			require.Equal(t, before, l.snapshot())
			require.Zero(t, l.marks())
		})
	}

	// Quay về mà không lấy phiên bản đích thì không có phiên bản nào để gắn xác nhận vào.
	_, err := l.policy.RestorePolicyVersion(t.Context(), &am.RestorePolicyVersionRequest{Actor: commandActor("administrator"),
		GroupId: group, Version: 1, ExpectedVersion: l.get(group).GetVersion(), ConfirmDowngrade: true})
	requireCommandError(t, err, codes.InvalidArgument, contract.ConfirmDowngradeNotAllowed)

	// Đang ngừng chỉ chặn việc chọn làm đích mới (mục 6.1 bước 3): đích đã có thì vẫn xác nhận được, Máy hạ khi được chạy tiếp.
	l.exec(`INSERT INTO agent_version_halt (version, failed, tried) VALUES ('1.1.0', 5, 5), ('1.0.0', 5, 5)`)
	l.downgrade(group, "1.1.0")
	require.Equal(t, 1, l.marks())
	request := &am.SaveGroupPolicyRequest{Actor: commandActor("administrator"), GroupId: group, ExpectedVersion: l.get(group).GetVersion(),
		AgentVersion: toVersion("1.0.0"), ConfirmDowngrade: true, DryRun: true}
	_, err = l.policy.SaveGroupPolicy(t.Context(), request)
	requireCommandError(t, err, codes.FailedPrecondition, contract.AgentVersionHalted)
}

// TestRestoringAPolicyVersionDowngradesOnlyWithItsOwnConfirmation (06.21 mục 6.1 và 10; mục 18, ca 32; Đ7; phiếu 14 tiêu
// chí 5, 8): quay về phiên bản policy từng được xác nhận không mang theo lần xác nhận đó. Muốn hạ thì xác nhận lại.
func TestRestoringAPolicyVersionDowngradesOnlyWithItsOwnConfirmation(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.0.0", "1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0")) // Phiên bản policy 1.
	a := l.agents(group, "1.1.0", 1)[0]
	l.downgrade(group, "1.0.0")             // 2, có xác nhận.
	l.saveTarget(group, toVersion("1.1.0")) // 3.
	a.open("1.1.0", nil)

	require.NoError(t, l.restoreAgentVersion(group, 2, false, nil)) // 4.
	require.Zero(t, l.marks())
	require.False(t, a.ask("1.0.0", saysDownloading))
	require.Equal(t, contract.UpgradeHigher, a.shown().GetState())

	l.saveTarget(group, toVersion("1.1.0")) // 5.
	require.NoError(t, l.restoreAgentVersion(group, 2, true, nil))
	require.True(t, a.ask("1.0.0", saysDownloading))
	var confirmed string
	require.NoError(t, l.super.QueryRowContext(t.Context(), `
		SELECT string_agg(version::text, ',' ORDER BY version) FROM agent_group_policy_agent_version
		WHERE group_id = $1 AND downgrade_confirmed`, group).Scan(&confirmed))
	require.Equal(t, "2,6", confirmed)

	l.saveTarget(group, toVersion("1.1.0")) // 7.
	err := l.restoreAgentVersion(group, 2, true, func() { l.agents(group, "1.1.0", 1) })
	requireCommandError(t, err, codes.FailedPrecondition, contract.DowngradeCountChanged)
	require.Zero(t, l.marks())
}

// TestRestoredDatabaseForgetsEveryDowngradeConfirmation (06.21 mục 10 và 10.1; mục 18, ca 31; Q30, Q37; phiếu 14 tiêu chí 4):
// bản sao mang đích thấp và dấu xác nhận thì khôi phục xong không Máy nào hạ, cả sau khi mở khoá. Xác nhận trong lúc khoá thì
// Máy hạ sau khi mở.
func TestRestoredDatabaseForgetsEveryDowngradeConfirmation(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.0.0", "1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	a := l.agents(group, "1.1.0", 1)[0]
	a.open("1.1.0", nil)
	l.downgrade(group, "1.0.0") // Đây là thứ bản sao sẽ mang theo.
	require.True(t, a.ask("1.0.0", saysDownloading))
	admin := commandActor("administrator")

	l.locked()
	require.Zero(t, l.marks())
	a.open("1.1.0", nil)
	require.False(t, a.ask("1.0.0", saysDownloading))
	require.NoError(t, l.unlock(admin, l.lockView(admin)))
	require.False(t, a.ask("1.0.0", saysDownloading), "mở khoá là đồng ý với đích, không phải xác nhận hạ")
	require.Equal(t, contract.UpgradeHigher, a.shown().GetState())

	l.locked()
	l.downgrade(group, "1.0.0")
	a.open("1.1.0", nil)
	require.False(t, a.ask("1.0.0", saysDownloading), "đang khoá thì chưa Máy nào đổi phiên bản")
	require.NoError(t, l.unlock(admin, l.lockView(admin)))
	require.True(t, a.ask("1.0.0", saysDownloading))
}

// TestWrongServerClockOnlyEverPreventsADowngrade (06.21 mục 4.1 và 10; mục 18, ca 31a; phiếu 14 tiêu chí 6): PostgreSQL chạy
// trước một ngày rồi được chỉnh lại. Dấu ghi trong lúc đó bị xoá, không Máy nào hạ hay thành Lỗi, và lần xác nhận kế tiếp có
// hiệu lực ngay, kể cả với Máy đăng ký lúc đồng hồ sai và kể cả khi bấm trước lần quét.
func TestWrongServerClockOnlyEverPreventsADowngrade(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	delivery, _ := l.delivery(0)
	l.publish("1.0.0", "1.1.0")
	group := l.group("Kế toán", "")
	other := l.group("Kho", "")
	l.saveTarget(group, toVersion("1.1.0"))
	l.saveTarget(other, toVersion("1.1.0"))
	list := l.agents(group, "1.1.0", 3)
	settled, moved, born := list[0], list[1], list[2]
	lagging := l.agents(other, "1.0.0", 1)[0]
	l.downgrade(group, "1.0.0")

	const ahead = `date_trunc('milliseconds', now()) + interval '1 day'`
	l.exec(`UPDATE agent_group_version_target SET decided_at = ` + ahead + ` WHERE decided_at IS NOT NULL`)
	l.exec(`UPDATE agent_group_version_target SET downgrade_confirmed_at = `+ahead+` WHERE group_id = $1`, group)
	l.exec(`UPDATE agent SET group_changed_at = `+ahead+` WHERE agent_id = ANY($1::uuid[])`, []string{moved.id, lagging.id})
	l.exec(`UPDATE agent SET enrolled_at = `+ahead+` WHERE agent_id = $1`, born.id)
	l.exec(`INSERT INTO agent_upgrade (agent_id, version, state, counted, finished_at, reported_at, changed_at)
	        VALUES ($1, '1.1.0', 'upgraded', true, `+ahead+`, `+ahead+`, `+ahead+`)`, lagging.id)

	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Zero(t, l.marks(), "dấu ghi lúc đồng hồ sai")
	require.Zero(t, l.count(`SELECT count(*) FROM (
		SELECT decided_at AS at FROM agent_group_version_target
		UNION ALL SELECT group_changed_at FROM agent
		UNION ALL SELECT finished_at FROM agent_upgrade
		UNION ALL SELECT reported_at FROM agent_upgrade
		UNION ALL SELECT changed_at FROM agent_upgrade) AS written WHERE at > statement_timestamp()`))
	settled.open("1.1.0", nil)
	got := delivery.content(settled.id)
	require.Zero(t, got.GetDowngradeConfirmedAtUnixMs())
	require.LessOrEqual(t, got.GetDecidedAtUnixMs(), int64(l.count(`SELECT floor(extract(epoch FROM statement_timestamp()) * 1000)::bigint`)),
		"nội dung gửi xuống cũng phải được mã hoá lại")
	// Máy đang chạy thấp hơn đích mà dòng "đã lên" ghi lúc đồng hồ sai: không được thành Lỗi.
	lagging.open("1.0.0", nil)
	require.Equal(t, "upgraded/-/t", lagging.row("1.1.0"))
	require.Zero(t, l.counted("failed"))
	for _, a := range []*upgradeAgent{settled, moved, born} {
		a.open("1.1.0", nil)
		require.False(t, a.ask("1.0.0", saysDownloading))
	}

	l.downgrade(group, "1.0.0")
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, 1, l.marks(), "vòng quét không được xoá lần xác nhận mới")
	for _, a := range []*upgradeAgent{settled, moved, born} {
		require.True(t, a.ask("1.0.0", saysDownloading))
	}

	// Đích đã đặt từ trước còn mang giờ ở tương lai, chưa lần quét nào sửa: xác nhận ngay lúc này cũng phải có hiệu lực.
	l.saveTarget(group, toVersion("1.1.0"))
	l.saveTarget(group, toVersion("1.0.0"))
	l.exec(`UPDATE agent_group_version_target SET decided_at = `+ahead+` WHERE group_id = $1`, group)
	l.downgrade(group, "1.0.0")
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, 1, l.marks())
	require.True(t, settled.ask("1.0.0", saysDownloading))
	require.Empty(t, l.errors.String())
}

// TestArrivalsDuringAConfirmationKeepTheirVersion (06.21 mục 6.1 bước 4; mục 18, ca 31g; phiếu 14 tiêu chí 8): Máy chuyển vào
// hay đăng ký đúng lúc lưu thì lần xác nhận bị từ chối, hoặc Máy đó không hạ. Hai thứ tự khó được ép bằng khoá của
// PostgreSQL, rồi 200 lượt mỗi loại để giao dịch commit xen kẽ tuỳ ý.
func TestArrivalsDuringAConfirmationKeepTheirVersion(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.0.0", "1.1.0")
	from := l.group("Kinh doanh", "")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	l.agents(group, "1.1.0", 1)
	mover := l.agents(from, "1.1.0", 1)[0]
	const rounds = 200
	token, err := agentmanagement.CreateToken(t.Context(), l.runtime,
		agentmanagement.TokenSpec{Group: "Kế toán", MaxUses: rounds + 10, TTL: time.Hour, CreatedBy: "test"})
	require.NoError(t, err)
	admin := commandActor("administrator")
	move := func(ctx context.Context, to, out string) error {
		_, err := l.policy.MoveMachines(ctx, machineMoveRequest(admin, to, out, mover.id))
		return err
	}
	// enrollment dựng một yêu cầu đăng ký trên goroutine của bài; hàm trả về gửi nó và cho biết bản cài mới.
	enrollment := func() func(context.Context) (string, error) {
		request := &am.EnrollRequest{Request: pendingEnrollInput(t, token, uuid.NewString())}
		return func(ctx context.Context) (string, error) {
			out, err := l.sessions.Enroll(ctx, request)
			return out.GetResponse().GetAgentId(), err
		}
	}
	// hold giữ một khoá trong một giao dịch riêng tới khi gọi hàm trả về.
	hold := func(query string) (release func()) {
		t.Helper()
		tx, err := l.super.BeginTx(t.Context(), nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = tx.Rollback() })
		_, err = tx.ExecContext(t.Context(), query)
		require.NoError(t, err)
		return func() { require.NoError(t, tx.Commit()) }
	}

	// Lần xác nhận đã đếm xong và chưa commit: Máy tới phải chờ, rồi vào nhóm sau dấu mà không nhận nó.
	for _, arrival := range []string{"chuyển", "đăng ký"} {
		l.saveTarget(group, toVersion("1.1.0"))
		request := l.downgradeRequest(group, "1.0.0")
		release := hold(`LOCK TABLE audit_events IN EXCLUSIVE MODE`)
		confirmed, arrived := make(chan error, 1), make(chan error, 1)
		go func() {
			_, err := l.policy.SaveGroupPolicy(t.Context(), request)
			confirmed <- err
		}()
		l.waitBlocked("INSERT INTO audit_events")
		newcomer := mover.id
		var enrolledID string
		if arrival == "chuyển" {
			go func() { arrived <- move(t.Context(), group, from) }()
		} else {
			send := enrollment()
			go func() {
				id, err := send(t.Context())
				enrolledID = id
				arrived <- err
			}()
		}
		l.waitBlocked("FOR KEY SHARE")
		release()
		require.NoError(t, <-confirmed, arrival)
		require.NoError(t, <-arrived, arrival)
		if enrolledID != "" {
			newcomer = enrolledID
		}
		require.False(t, l.applies(newcomer), arrival)
		if arrival == "chuyển" {
			require.NoError(t, move(t.Context(), from, group))
		}
	}

	refused := 0
	for i := range 2 * rounds {
		enrolling := i >= rounds
		l.saveTarget(group, toVersion("1.1.0")) // Đổi đích xoá dấu của lượt trước.
		request := l.downgradeRequest(group, "1.0.0")
		var send func(context.Context) (string, error)
		if enrolling {
			send = enrollment()
		}
		// Đổi bên đi trước và đi trước bao lâu, để hai giao dịch chen nhau ở mọi bước.
		lead := time.Duration(rand.IntN(8)) * time.Millisecond
		var confirmErr, arriveErr error
		newcomer := mover.id
		var wg sync.WaitGroup
		wg.Go(func() {
			if i%2 == 0 {
				time.Sleep(lead)
			}
			_, confirmErr = l.policy.SaveGroupPolicy(t.Context(), request)
		})
		wg.Go(func() {
			if i%2 == 1 {
				time.Sleep(lead)
			}
			if enrolling {
				newcomer, arriveErr = send(t.Context())
				return
			}
			arriveErr = move(t.Context(), group, from)
		})
		wg.Wait()
		require.NoError(t, arriveErr, "lượt %d", i)
		if confirmErr != nil {
			require.Equal(t, contract.DowngradeCountChanged, rpcerr.Reason(confirmErr), "lượt %d: %v", i, confirmErr)
			refused++
		} else {
			require.False(t, l.applies(newcomer), "lượt %d", i)
		}
		if !enrolling {
			require.NoError(t, move(t.Context(), from, group))
		}
	}
	t.Logf("%d trong %d lượt bị từ chối vì nhóm đã thêm Máy", refused, 2*rounds)
}

// TestDowngradeRepeatsOnAMachineWhoseDiskIsRolledBack (06.21 mục 10; mục 18, ca 30; phiếu 14 tiêu chí 7): Máy có đĩa bị trả về
// lúc còn chạy 1.1.0 sau mỗi lần bật thì hạ lại mỗi lần bằng đúng lần xác nhận đó, và không bao giờ bị ghi Lỗi.
func TestDowngradeRepeatsOnAMachineWhoseDiskIsRolledBack(t *testing.T) {
	t.Parallel()
	m := startUpgradeMachine(t)
	files := []packagetest.Content{{Name: "edr-agent.bin", Data: bytes.Repeat([]byte("a"), 4<<10)}}
	m.release(packagecontract.Version{1, 0, 0}, files, files) // Có trong danh mục để hạ về được.
	m.release(packagecontract.Version{1, 1, 0}, files, files)
	settled := func() bool {
		state := m.installed()
		return !state.OnTrial && state.Task == nil && len(state.Downloads) == 0
	}
	// reach chạy Agent tới khi trang hiện nó đúng đích ở bản version và ngăn đã chốt, rồi dừng.
	reach := func(version string) {
		t.Helper()
		stop := m.run(nil)
		require.Eventually(t, func() bool {
			state, _ := m.shows()
			return state == contract.UpgradeOnTarget && m.machine(m.machineID).GetAgentVersion() == version && m.installed().Version == version && settled()
		}, sessionTimeout, 20*time.Millisecond, "chờ Máy ở %s", version)
		stop()
	}
	reach("1.1.0")
	// Hai ngăn chương trình, tệp active và tệp tiến độ nằm cả trong thư mục này. Hàng đợi sự kiện ở tệp trạng thái không bị
	// trả theo: Agent giả lập không chạy tiếp được với hàng đợi cũ hơn mốc server đã nhận, là chuyện khác với bài này.
	disk, snapshot := m.path+"-upgrade", t.TempDir()
	require.NoError(t, os.CopyFS(snapshot, os.DirFS(disk)))

	var group string
	require.NoError(t, m.super.QueryRowContext(t.Context(), `SELECT group_id FROM agent WHERE agent_id = $1`, m.id.AgentID).Scan(&group))
	m.downgrade(group, "1.0.0")
	reach("1.0.0")
	for boot := range 2 {
		require.NoError(t, os.RemoveAll(disk))
		require.NoError(t, os.CopyFS(disk, os.DirFS(snapshot)))
		require.Equal(t, "1.1.0", m.installed().Version, "lần bật %d: đĩa đã bị trả về", boot)
		reach("1.0.0")
	}
	require.Zero(t, m.count(`SELECT count(*) FROM agent_upgrade WHERE state = 'failed'`))
	require.Zero(t, m.counted("failed"))
}
