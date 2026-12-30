package integration

// Các nút Phát hành và Phát hành ngay (06.20 mục 22, 23, 26.5, 27.1, 29 và 31), trên PostgreSQL thật.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const (
	scheduleSection = uplink.PolicySection_POLICY_SECTION_SCAN_SCHEDULE
	contentSection  = uplink.PolicySection_POLICY_SECTION_CONTENT
)

// TestContentReachesAgentsOnlyAfterARelease (ca 31, 65; Q6): nhập xong thì chưa Máy nào được giao bản nào; bấm Phát hành khi chưa
// chọn nhóm thử thì ra thẳng mọi Máy, kèm khoảng chờ. Bộ nhận diện chưa nạp không làm Máy thành "Đang chờ áp dụng" policy.
func TestContentReachesAgentsOnlyAfterARelease(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	l.stock("1.0.0")
	a := l.contentAgents(l.group("Kế toán", ""), 1)[0]
	a.open(scheduleSection, contentSection)

	fetched, err := l.policies.FetchPolicy(t.Context(), &am.FetchPolicyRequest{GatewayInstanceId: "g", Session: a.session})
	require.NoError(t, err)
	report := &am.ReportPolicyRequest{GatewayInstanceId: "g", Session: a.session}
	for _, section := range fetched.GetSections() {
		if section.GetSection() == scheduleSection {
			report.Sections = append(report.Sections, &uplink.PolicySectionStatus{Section: scheduleSection, AppliedDigest: section.GetDigest()})
		}
	}
	require.Len(t, report.GetSections(), 1)
	_, err = l.policies.ReportPolicy(t.Context(), report)
	require.NoError(t, err)
	policyState := func() string {
		t.Helper()
		out, err := l.admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: a.id})
		require.NoError(t, err)
		return out.GetMachine().GetPolicyState()
	}
	before := policyState()
	require.Empty(t, a.target().GetVersion(), "nhập xong thì chưa Máy nào nhận")
	require.Equal(t, []string{"", "", ""}, l.stages())
	require.Equal(t, contract.ContentNone, a.shown().GetState())

	short := &am.ReleaseContentNowRequest{Actor: commandActor("administrator"), Version: "1.0.0", Revision: l.rollout().GetRevision(), Reason: " chín kýtự "}
	_, err = l.content.ReleaseContentNow(t.Context(), short)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	short.Reason = "mười ký tự"
	_, err = l.content.ReleaseContentNow(t.Context(), short)
	require.NoError(t, err)

	got := a.target()
	released := l.rollout().GetReleased()
	require.Equal(t, []any{"1.0.0", uint32(contentJitter.Seconds()), 0}, []any{got.GetVersion(), got.GetJitterSeconds(), len(got.GetWithdrawals())})
	require.Equal(t, []string{contract.ContentOriginReleaseNow, "mười ký tự", "lan"}, []string{released.GetOrigin(), released.GetReason(), released.GetStartedByName()})
	require.Equal(t, []any{true, uint32(1), uint32(0)}, []any{released.GetAvailable(), released.GetMachines(), released.GetLoaded()})
	require.Equal(t, before, policyState(), "bộ nhận diện không tính vào trạng thái policy")
	require.Equal(t, contract.ContentUnknown, a.shown().GetState(), "Máy chưa gửi Status nào")

	// Gói rời danh mục thì không ai được giao nữa; danh mục có lại đúng nội dung thì giao tiếp.
	l.exec(`DELETE FROM package_catalog`)
	require.Empty(t, a.target().GetVersion())
	require.False(t, l.rollout().GetReleased().GetAvailable())
	l.stock("1.0.0")
	require.Equal(t, "1.0.0", a.target().GetVersion())
	l.requireSoundContent()
	l.requireNoErrors()
}

// TestEveryReleasePathKeepsTheRules (ca 99, 111, 40): mỗi đường phát hành, từ mỗi tình hình, ra đúng ba bản đang mở, không vướng
// ràng buộc nào của database. Sau đó một Máy được giao bản mới xin nạp được, và lỗi của một Máy khác được ghi: đó là cách một dấu
// lệch giữa mảnh nội dung và cột mark lộ ra.
func TestEveryReleasePathKeepsTheRules(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, true)
	l.stock("1.0.0", "1.1.0", "1.2.0", "1.3.0")
	trialGroup, other := l.group("Nhóm thử", ""), l.group("Kế toán", "")
	child := l.group("Nhóm con của nhóm thử", trialGroup)
	onTrial, outside := l.contentAgents(child, 2), l.contentAgents(other, 2)

	type situation struct {
		name     string
		released []string // Phát hành lần lượt ra mọi Máy.
		trial    string   // Rồi bản này vào nhóm thử.
		then     func()   // Rồi giữ lại hay tạm dừng.
		paused   bool     // Bản đang phát hành đang tạm dừng.
	}
	situations := []situation{
		{name: "trống"},
		{name: "mới có một bản", released: []string{"1.0.0"}},
		{name: "đang phát hành", released: []string{"1.0.0", "1.1.0"}},
		{name: "chỉ có bản đang thử", trial: "1.2.0"},
		{name: "đang thử", released: []string{"1.0.0", "1.1.0"}, trial: "1.2.0"},
		{name: "đang bị giữ", released: []string{"1.0.0", "1.1.0"}, trial: "1.2.0", then: l.hold},
		{name: "bản thử đang tạm dừng", released: []string{"1.0.0", "1.1.0"}, trial: "1.2.0", then: func() { l.pause("trial") }},
		{name: "bản phát hành bị tạm dừng", released: []string{"1.0.0", "1.1.0"}, then: func() { l.pause("released") }, paused: true},
		{name: "bản phát hành bị tạm dừng, có bản thử", released: []string{"1.0.0", "1.1.0"}, trial: "1.2.0", then: func() { l.pause("released") }, paused: true},
	}
	paths := []struct {
		name    string
		version string // Bản được bấm.
		toTrial bool   // Vào nhóm thử thay vì ra mọi Máy.
		press   func() error
	}{
		{"Phát hành khi chưa chọn nhóm thử", "1.3.0", false, func() error { l.chooseTrial(""); return l.tryStart("1.3.0", false) }},
		{"Phát hành vào nhóm thử", "1.3.0", true, func() error { l.chooseTrial(trialGroup); return l.tryStart("1.3.0", false) }},
		{"Phát hành ngay bản mới", "1.3.0", false, func() error { l.chooseTrial(trialGroup); return l.tryNow("1.3.0", false) }},
		{"Phát hành ngay bản đang thử", "1.2.0", false, func() error { return l.tryNow("1.2.0", false) }},
	}
	for _, s := range situations {
		for _, path := range paths {
			if path.version == "1.2.0" && s.trial == "" {
				continue // Không có bản nào đang thử.
			}
			name := s.name + ": " + path.name
			l.exec(`DELETE FROM content_load`)
			l.exec(`DELETE FROM content_release`)
			l.chooseTrial("")
			l.releaseAll(s.released...)
			var trialMark int64
			if s.trial != "" {
				l.chooseTrial(trialGroup)
				require.NoError(t, l.tryStart(s.trial, false), name)
				trialMark = onTrial[0].target().GetMark()
			}
			if s.then != nil {
				s.then()
			}
			before := l.rollout()
			require.NoError(t, path.press(), name)

			// Ba bản phải có, tính theo bảng ở mục 22 chứ không đọc lại từ mã.
			want := []string{"", path.version, before.GetReleased().GetVersion()}
			switch {
			case path.toTrial:
				want = []string{path.version, before.GetReleased().GetVersion(), before.GetPrevious().GetVersion()}
			case s.paused:
				want[2] = before.GetPrevious().GetVersion() // Bản bị nghi ngờ không thành bản để quay lại (Đ28).
			}
			require.Equal(t, want, l.stages(), name)
			l.requireSoundContent()
			require.Greater(t, l.rollout().GetRevision(), before.GetRevision(), name)
			require.Zero(t, l.count(`SELECT count(*) FROM content_release WHERE stage <> 'trial' AND held_at IS NOT NULL`), name)

			reached := outside
			if path.toTrial {
				reached = onTrial
				require.NotEqual(t, path.version, outside[0].target().GetVersion(), name)
				require.Zero(t, onTrial[0].target().GetJitterSeconds(), "Máy thử tải ngay")
			} else {
				require.Equal(t, path.version, onTrial[0].target().GetVersion(), name)
			}
			require.True(t, reached[0].askTarget(run(1)), name)
			require.Equal(t, "loading/-/1", reached[0].load(path.version), name)
			reached[1].say(failsAt("", path.version, reached[1].target().GetMark(), uplink.ContentFailure_CONTENT_FAILURE_PACKAGE_INVALID))
			require.Equal(t, "failed/package_invalid/0", reached[1].load(path.version), name)

			if path.version == "1.2.0" { // Dòng cũ đổi trạng thái: ghi người và lý do của lần bấm này, và vẫn nhận lỗi của lúc thử.
				got := l.rollout().GetReleased()
				require.Equal(t, before.GetTrial().GetReleaseId(), got.GetReleaseId(), name)
				require.Equal(t, []string{contract.ContentOriginReleaseNow, releaseReason}, []string{got.GetOrigin(), got.GetReason()}, name)
				require.Greater(t, onTrial[0].target().GetMark(), trialMark, name)
				onTrial[1].say(failsAt("", "1.2.0", trialMark, uplink.ContentFailure_CONTENT_FAILURE_CRASH))
				require.Equal(t, "failed/crash/0", onTrial[1].load("1.2.0"), name)
			}
		}
	}
	l.requireNoErrors()
}

// TestReleaseIsRefusedWithoutChangingAnything (ca 60 và phần từ chối của ca 111): mỗi lý do từ chối trả đúng mã, để nguyên tình
// hình, và có một dòng kiểm toán thất bại mang phiên bản đã chọn.
func TestReleaseIsRefusedWithoutChangingAnything(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	l.stock("1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.10.0")
	group := l.group("Nhóm thử", "")
	l.releaseAll("1.0.0", "1.2.0")

	refuse := func(reason string, call func(actor *am.AdminActor, revision int64) error) {
		t.Helper()
		before := l.rollout()
		actor := commandActor("administrator")
		requireCommandError(t, call(actor, before.GetRevision()), codes.FailedPrecondition, reason)
		require.Equal(t, before.GetRevision(), l.rollout().GetRevision())
		audits := l.contentAudits(actor)
		require.Len(t, audits, 1, reason)
		require.Equal(t, []string{"failure", reason, ""}, []string{audits[0].Outcome, audits[0].Reason, audits[0].ObjectID})
		require.Contains(t, audits[0].Details, `"version"`)
	}
	start := func(version string) func(*am.AdminActor, int64) error {
		return func(actor *am.AdminActor, revision int64) error {
			_, err := l.content.StartContentRelease(t.Context(), &am.StartContentReleaseRequest{Actor: actor, Version: version, Revision: revision})
			return err
		}
	}
	now := func(version string) func(*am.AdminActor, int64) error {
		return func(actor *am.AdminActor, revision int64) error {
			_, err := l.content.ReleaseContentNow(t.Context(), &am.ReleaseContentNowRequest{Actor: actor, Version: version, Revision: revision, Reason: releaseReason})
			return err
		}
	}

	refuse(contract.RolloutChanged, func(actor *am.AdminActor, revision int64) error { return start("1.3.0")(actor, revision-1) })
	refuse(contract.ContentUnavailable, start("1.4.0"))
	for _, version := range []string{"1.0.0", "1.1.0", "1.2.0"} { // Thấp hơn hoặc bằng bản đang phát hành.
		refuse(contract.ReleaseNotNewer, start(version))
		refuse(contract.ReleaseNotNewer, now(version))
	}
	l.chooseTrial(group)
	require.NoError(t, l.tryStart("1.10.0", false), "so từng số, không so chữ")
	refuse(contract.ReleaseNotNewer, start("1.3.0")) // Thấp hơn bản đang thử.
	refuse(contract.ReleaseNotNewer, start("1.10.0"))
	refuse(contract.ReleaseNotNewer, now("1.3.0"))
	l.exec(`UPDATE package_catalog SET manifest_sha256 = sha256('khac') WHERE version = '1.10.0'`)
	refuse(contract.ContentUnavailable, now("1.10.0")) // Gói đang thử không còn, dù số phiên bản vẫn có trong kho.

	l.exec(`UPDATE agent_group SET deleted_at = now() WHERE group_id = $1`, group)
	l.stock("1.11.0")
	refuse(contract.TrialGroupGone, start("1.11.0"))

	// Sai khuôn là 400 và không có gì đáng ghi kiểm toán.
	admin := commandActor("administrator")
	for _, version := range []string{"", "1.0", "1.0.0-beta", "01.0.0"} {
		requireCommandError(t, start(version)(admin, l.rollout().GetRevision()), codes.InvalidArgument, iam.InvalidRequest)
	}
	require.Empty(t, l.contentAudits(admin))
	l.requireNoErrors()
}

// TestMarkedBadReleaseNeedsConfirmation (ca 60; mục 23.3): bản từng bị đánh dấu lỗi chỉ phát hành lại được khi người bấm xác nhận.
// Lệnh rút của lần trước vẫn được gửi, nhưng dấu mới lớn hơn nên Máy đã rời nạp lại được.
func TestMarkedBadReleaseNeedsConfirmation(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	l.stock("1.0.0", "1.1.0")
	a := l.contentAgents(l.group("Kế toán", ""), 1)[0]
	l.releaseAll("1.0.0", "1.1.0")
	withdrawn := l.withdraw("1.0.0")
	require.Equal(t, []string{"", "1.0.0", ""}, l.stages())

	requireCommandError(t, l.tryStart("1.1.0", false), codes.FailedPrecondition, contract.ReleaseMarkedBad)
	requireCommandError(t, l.tryNow("1.1.0", false), codes.FailedPrecondition, contract.ReleaseMarkedBad)
	require.NoError(t, l.tryStart("1.1.0", true))
	got := a.target()
	require.Equal(t, "1.1.0", got.GetVersion())
	require.Len(t, got.GetWithdrawals(), 1)
	require.Equal(t, []any{"1.0.0", withdrawn}, []any{got.GetWithdrawals()[0].GetAboveVersion(), got.GetWithdrawals()[0].GetMark()})
	require.Greater(t, got.GetMark(), withdrawn, "Agent so hai dấu này để biết có phải rời không")
	require.True(t, a.askTarget(run(1)))
	l.requireSoundContent()
}

// TestDecisionMarksOnlyGrow (mục 23.1): dấu của mỗi quyết định lớn hơn dấu trước dù đồng hồ lùi, và lớn hơn mọi dấu Máy từng thấy
// dù database vừa về một bản cũ.
func TestDecisionMarksOnlyGrow(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	l.stock("1.0.0", "1.1.0", "1.2.0")
	a := l.contentAgents(l.group("Kế toán", ""), 1)[0]
	l.releaseAll("1.0.0")
	first := a.target().GetMark()
	require.InDelta(t, time.Now().UnixMilli(), first, float64(time.Hour.Milliseconds()), "dấu là giờ, tính bằng mili giây")

	ahead := first + time.Hour.Milliseconds()
	l.exec(`UPDATE content_rollout SET last_mark = $1, revision = $1`, ahead) // Như lúc đồng hồ từng chạy nhanh một giờ.
	l.releaseAll("1.1.0")
	require.Equal(t, ahead+1, a.target().GetMark())
	require.Equal(t, ahead+1, l.rollout().GetRevision())
	l.exec(`INSERT INTO agent_status_report (agent_id, queue_epoch, record_seq, received_at, content_seen) VALUES ($1, $2, 1, now(), $3)`, a.id, a.epoch, ahead+500)
	l.releaseAll("1.2.0")
	require.Equal(t, ahead+501, a.target().GetMark())
	l.requireSoundContent()
}

// TestContentPermissionsAndAudit (ca 71; mục 31): ai gọi được RPC nào, ai bấm được nút nào, tên nhóm và tên Máy ngoài phạm vi
// không lộ, và mỗi thao tác có một bản ghi kiểm toán đủ dữ kiện.
func TestContentPermissionsAndAudit(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	l.stock("1.0.0", "1.1.0", "1.2.0")
	trialGroup, other := l.group("Nhóm thử", ""), l.group("Kế toán", "")
	tester, plain := l.contentAgents(trialGroup, 1)[0], l.contentAgents(other, 1)[0]

	_, err := l.content.RequestContentLoad(t.Context(), &am.RequestContentLoadRequest{GatewayInstanceId: "g", Session: plain.session})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "chỉ Agent Gateway xin nạp hộ Agent")
	_, err = l.loads.GetContentRollout(t.Context(), &am.GetContentRolloutRequest{Actor: commandActor("administrator")})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = l.loads.ReleaseContentNow(t.Context(), &am.ReleaseContentNowRequest{Actor: commandActor("administrator"), Version: "1.0.0", Reason: releaseReason})
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	revision := l.rollout().GetRevision()
	for _, actor := range []*am.AdminActor{commandActor("soc_analyst"), commandActor("read_only"), commandActor("administrator", trialGroup)} {
		_, err := l.content.StartContentRelease(t.Context(), &am.StartContentReleaseRequest{Actor: actor, Version: "1.0.0", Revision: revision})
		requireCommandError(t, err, codes.PermissionDenied, iam.Forbidden)
		_, err = l.content.ReleaseContentNow(t.Context(), &am.ReleaseContentNowRequest{Actor: actor, Version: "1.0.0", Revision: revision, Reason: releaseReason})
		requireCommandError(t, err, codes.PermissionDenied, iam.Forbidden)
		audits := l.contentAudits(actor)
		require.Len(t, audits, 2)
		for _, a := range audits {
			require.Equal(t, []string{"failure", iam.Forbidden}, []string{a.Outcome, a.Reason})
		}
	}
	require.Equal(t, []string{"", "", ""}, l.stages())

	// Ba lần bấm được, mỗi lần một người, để đọc từng bản ghi.
	pressed := func(call func(actor *am.AdminActor, revision int64) error) map[string]any {
		t.Helper()
		actor := commandActor("administrator")
		require.NoError(t, call(actor, l.rollout().GetRevision()))
		audits := l.contentAudits(actor)
		require.Len(t, audits, 1)
		require.Equal(t, "success", audits[0].Outcome)
		out := map[string]any{"action": audits[0].Action, "object": audits[0].ObjectID}
		require.NoError(t, json.Unmarshal([]byte(audits[0].Details), &out))
		require.Len(t, out["content_id"], 64)
		delete(out, "content_id")
		return out
	}
	start := func(version string) func(*am.AdminActor, int64) error {
		return func(actor *am.AdminActor, revision int64) error {
			_, err := l.content.StartContentRelease(t.Context(), &am.StartContentReleaseRequest{Actor: actor, Version: version, Revision: revision})
			return err
		}
	}
	first := pressed(start("1.0.0"))
	require.Equal(t, map[string]any{"action": contract.ContentReleaseAction, "object": l.rollout().GetReleased().GetReleaseId(), "version": "1.0.0"}, first)
	l.chooseTrial(trialGroup)
	require.Equal(t, map[string]any{"action": contract.ContentReleaseAction, "version": "1.1.0", "trial_group_id": trialGroup, "trial_hours": 4.0},
		withoutObject(t, pressed(start("1.1.0")), l.rollout().GetTrial()))
	third := pressed(func(actor *am.AdminActor, revision int64) error {
		_, err := l.content.ReleaseContentNow(t.Context(), &am.ReleaseContentNowRequest{Actor: actor, Version: "1.2.0", Revision: revision, Reason: "  " + releaseReason + "\n"})
		return err
	})
	require.Equal(t, map[string]any{"action": contract.ContentReleaseNowAction, "version": "1.2.0", "reason": releaseReason, "replaced": "1.0.0", "ended_trial": "1.1.0"},
		withoutObject(t, third, l.rollout().GetReleased()))

	// Người chỉ có phạm vi nhóm Kế toán: thấy mọi con số, không thấy tên nhóm thử hay tên Máy thử.
	require.True(t, tester.askTarget(run(1)))
	require.True(t, plain.askTarget(run(1)))
	l.exec(`UPDATE agent SET hostname = 'MAY-THU' WHERE agent_id = $1`, tester.id)
	scoped := commandActor("read_only", other)
	seen, err := l.content.GetContentRollout(t.Context(), &am.GetContentRolloutRequest{Actor: scoped})
	require.NoError(t, err)
	require.NotNil(t, seen.GetRollout().GetTrialGroup(), "có chọn nhóm thử")
	require.Empty(t, seen.GetRollout().GetTrialGroup().GetGroupId()+seen.GetRollout().GetTrialGroup().GetName())
	require.EqualValues(t, 2, seen.GetRollout().GetReleased().GetMachines())
	loads, err := l.content.ListContentLoads(t.Context(), &am.ListContentLoadsRequest{Actor: scoped, ReleaseId: seen.GetRollout().GetReleased().GetReleaseId()})
	require.NoError(t, err)
	require.Len(t, loads.GetItems(), 1)
	require.Equal(t, []any{plain.id, uint32(1)}, []any{loads.GetItems()[0].GetMachineId(), loads.GetOutsideScope()})
	history, err := l.content.ListContentReleases(t.Context(), &am.ListContentReleasesRequest{Actor: scoped})
	require.NoError(t, err)
	require.Len(t, history.GetItems(), 3)
	require.NotContains(t, history.String()+loads.String()+seen.String(), "Nhóm thử")
	require.NotContains(t, loads.String(), "MAY-THU")

	stranger := commandActor("khách")
	_, err = l.content.GetContentRollout(t.Context(), &am.GetContentRolloutRequest{Actor: stranger})
	requireCommandError(t, err, codes.PermissionDenied, iam.Forbidden)
	_, err = l.content.ListContentReleases(t.Context(), &am.ListContentReleasesRequest{Actor: stranger})
	requireCommandError(t, err, codes.PermissionDenied, iam.Forbidden)
	_, err = l.content.ListContentLoads(t.Context(), &am.ListContentLoadsRequest{Actor: stranger, ReleaseId: uuid.NewString()})
	requireCommandError(t, err, codes.PermissionDenied, iam.Forbidden)

	// Không ghi được kiểm toán thì không phát hành.
	l.stock("1.3.0")
	restore := l.blockAudit()
	err = l.tryNow("1.3.0", false)
	restore()
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Equal(t, "1.2.0", l.rollout().GetReleased().GetVersion())
}

// withoutObject kiểm bản ghi kiểm toán trỏ đúng lần phát hành release rồi bỏ trường đó, để phần còn lại so được bằng chữ.
func withoutObject(t *testing.T, entry map[string]any, release *am.ContentRelease) map[string]any {
	t.Helper()
	require.Equal(t, release.GetReleaseId(), entry["object"])
	delete(entry, "object")
	return entry
}

// syncContent báo cả danh mục bộ nhận diện như Update Service, trả câu trả lời của từng phiên bản thành "uses/superseded".
func (l *contentLab) syncContent(versions ...string) map[string]string {
	l.t.Helper()
	req := &am.SyncPackagesRequest{}
	for _, version := range versions {
		req.Packages = append(req.Packages, catalogPackage(contentKind, version, 1, 0))
	}
	out, err := l.store.SyncPackages(l.t.Context(), req)
	require.NoError(l.t, err)
	got := map[string]string{}
	for _, usage := range out.GetStatuses() {
		names := []string{}
		for _, use := range usage.GetUses() {
			names = append(names, strings.TrimPrefix(use.String(), "CATALOG_PACKAGE_USE_"))
		}
		got[usage.GetVersion()] = fmt.Sprintf("%s/%t", strings.Join(names, ","), usage.GetSuperseded())
	}
	return got
}

// TestStoreLearnsWhichContentIsNeeded (ca 68; mục 29): bản đang thử, đang phát hành và bản trước không xoá được; bản trước nữa và
// bản thử bị thay được đánh dấu để Update Service tự xoá; bản chưa phát hành thì giữ.
func TestStoreLearnsWhichContentIsNeeded(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	stored := []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0", "1.5.0"}
	require.Equal(t, map[string]string{"1.0.0": "/false", "1.1.0": "/false", "1.2.0": "/false", "1.3.0": "/false", "1.4.0": "/false", "1.5.0": "/false"},
		l.syncContent(stored...), "chưa phát hành bản nào")
	l.releaseAll("1.0.0", "1.1.0", "1.2.0")
	l.chooseTrial(l.group("Nhóm thử", ""))
	require.NoError(t, l.tryStart("1.3.0", false))
	require.NoError(t, l.tryStart("1.4.0", false))
	want := map[string]string{
		"1.0.0": "/true",          // Bản trước nữa: hết ai cần.
		"1.1.0": "PREVIOUS/false", // Còn để quay lại.
		"1.2.0": "RELEASED/false",
		"1.3.0": "/true", // Bị bản mới hơn thay lúc đang thử.
		"1.4.0": "TRIAL/false",
		"1.5.0": "/false", // Mới nhập, chưa bấm.
	}
	require.Equal(t, want, l.syncContent(stored...))
	l.hold()
	require.Equal(t, want, l.syncContent(stored...), "bị giữ thì vẫn là bản đang thử")

	retire := func(version string) error {
		_, err := l.store.RetirePackage(t.Context(), &am.RetirePackageRequest{Kind: contentKind, Version: version})
		return err
	}
	for _, version := range []string{"1.1.0", "1.2.0", "1.4.0"} {
		require.Equal(t, contract.PackageInUse, rpcerr.Reason(retire(version)), version)
	}
	for _, version := range []string{"1.0.0", "1.3.0", "1.5.0"} {
		require.NoError(t, retire(version), version)
	}
	requireCommandError(t, l.tryNow("1.5.0", false), codes.FailedPrecondition, contract.ContentUnavailable)

	// Bản chưa từng phát hành mà thấp hơn bản đang phát hành thì vẫn giữ: chưa ai quyết gì về nó.
	require.Equal(t, "/false", l.syncContent("1.1.0", "1.1.5", "1.2.0", "1.4.0")["1.1.5"])

	// Lần thử bị dừng giữa chừng (nút Dừng là phiếu 17, nên ghi thẳng database): chưa ai chê bản này nên nó ở lại kho, tới khi
	// một bản cao hơn ra mọi Máy (mục 29, dòng cuối bảng).
	l.exec(`UPDATE content_release SET stage = 'ended', ended_at = now(), ended_reason = 'stopped', held_at = NULL, held_reason = NULL
		WHERE version = '1.4.0'`)
	require.Equal(t, "/false", l.syncContent("1.2.0", "1.4.0", "1.6.0")["1.4.0"], "bản bị dừng vẫn dùng lại được")
	l.chooseTrial("")
	l.releaseAll("1.6.0")
	require.Equal(t, "/true", l.syncContent("1.2.0", "1.4.0", "1.6.0")["1.4.0"], "đã có bản cao hơn ra mọi Máy")
	l.requireSoundContent()
}

// TestReleaseRacesWithDeletingThePackage (ca 68): phát hành đua với xoá gói, 200 lượt. Đúng một bên thắng, và bên thua thua vì đúng
// lý do. lead tự chỉnh giờ xuất phát về phía bên vừa thua, như TestRetireRacesWithSettingTheTarget.
func TestReleaseRacesWithDeletingThePackage(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	const races = 200
	version := func(n int) string { return fmt.Sprintf("1.%d.0", n) }
	all := make([]string, races)
	for n := range all {
		all[n] = version(n)
	}
	l.stock(all...)
	var lead time.Duration // Dương: hoãn bên xoá. Âm: hoãn bên phát hành.
	current, released, retired := "", 0, 0
	for n := range races {
		revision := l.rollout().GetRevision()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second) // Kẹt thì test hỏng ở đây chứ không treo.
		start := make(chan struct{})
		var releaseErr, retireErr error
		var racers sync.WaitGroup
		// time.Sleep ở đây không chờ điều kiện nào; nó chỉ xê dịch giờ xuất phát, và giá trị âm trả về ngay.
		racers.Go(func() {
			<-start
			time.Sleep(-lead)
			_, releaseErr = l.content.StartContentRelease(ctx, &am.StartContentReleaseRequest{
				Actor: commandActor("administrator"), Version: version(n), Revision: revision})
		})
		racers.Go(func() {
			<-start
			time.Sleep(lead)
			_, retireErr = l.store.RetirePackage(ctx, &am.RetirePackageRequest{Kind: contentKind, Version: version(n)})
		})
		close(start)
		racers.Wait()
		cancel()
		if releaseErr == nil {
			released++
			current = version(n)
			lead -= time.Millisecond
			require.Equal(t, contract.PackageInUse, rpcerr.Reason(retireErr), "đã phát hành thì không được xoá: %v", retireErr)
		} else {
			retired++
			lead += time.Millisecond
			require.Equal(t, contract.ContentUnavailable, rpcerr.Reason(releaseErr), "thua thì phải thua vì gói đã xoá: %v", releaseErr)
			require.NoError(t, retireErr)
		}
		require.Equal(t, current, l.rollout().GetReleased().GetVersion())
	}
	t.Logf("xoá thắng %d lần, phát hành thắng %d lần", retired, released)
	require.Positive(t, retired, "chưa lần nào bên xoá thắng nên cuộc đua chưa được thử")
	require.Positive(t, released, "chưa lần nào bên phát hành thắng nên cuộc đua chưa được thử")
	l.requireNoErrors()
}

// TestTwoAdministratorsPressAtOnce (mục 23.1): hai người bấm trên cùng một tình hình thì đúng một người được, người kia nhận
// ROLLOUT_CHANGED chứ không đè lên lần kia.
func TestTwoAdministratorsPressAtOnce(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	l.stock("1.0.0", "1.1.0")
	revision := l.rollout().GetRevision()
	errs := make([]error, 2)
	var pressing sync.WaitGroup
	for i, version := range []string{"1.0.0", "1.1.0"} {
		pressing.Go(func() {
			_, errs[i] = l.content.StartContentRelease(t.Context(), &am.StartContentReleaseRequest{
				Actor: commandActor("administrator"), Version: version, Revision: revision})
		})
	}
	pressing.Wait()
	won := 0
	if errs[won] != nil {
		won = 1
	}
	require.NoError(t, errs[won])
	require.Equal(t, contract.RolloutChanged, rpcerr.Reason(errs[1-won]))
	require.Equal(t, 1, l.count(`SELECT count(*) FROM content_release`))
}

// TestContentHistoryPages: lịch sử phát hành mới nhất trước, phân trang không sót và không lặp, sai cursor hay limit là 400.
func TestContentHistoryPages(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	want := []string{}
	for n := range 7 {
		version := fmt.Sprintf("1.%d.0", n)
		l.stock(version)
		l.releaseAll(version)
		want = append([]string{version}, want...)
	}
	got, cursor := []string{}, ""
	for {
		page, err := l.content.ListContentReleases(t.Context(), &am.ListContentReleasesRequest{Actor: commandActor("read_only"), Limit: 3, Cursor: cursor})
		require.NoError(t, err)
		for _, item := range page.GetItems() {
			got = append(got, item.GetVersion())
		}
		if cursor = page.GetNextCursor(); cursor == "" {
			break
		}
	}
	require.Equal(t, want, got)
	for _, req := range []*am.ListContentReleasesRequest{{Limit: 101}, {Limit: -1}, {Cursor: "khong-phai-cursor"}} {
		req.Actor = commandActor("read_only")
		_, err := l.content.ListContentReleases(t.Context(), req)
		requireCommandError(t, err, codes.InvalidArgument, iam.InvalidRequest)
	}
}

// TestContentMigrationRoundTrip: lùi migration rồi nâng lại khi đang có một bản phát hành. Sau khi lùi, Agent Management bản trước
// ghi được Status và policy; nâng lại thì bắt đầu từ trống với đúng một dòng tình hình mang mã của database này.
func TestContentMigrationRoundTrip(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	l.stock("1.0.0")
	l.contentAgents(l.group("Kế toán", ""), 1)
	l.releaseAll("1.0.0")
	_, err := l.runtime.ExecContext(t.Context(), `DELETE FROM content_release`)
	require.ErrorContains(t, err, "permission denied", "lịch sử phát hành không xoá được")
	_, err = l.runtime.ExecContext(t.Context(), `DELETE FROM content_rollout`)
	require.ErrorContains(t, err, "permission denied")

	owner, err := postgres.Open(t.Context(), engineDSN(t, l.name, "agent_management_migration"))
	require.NoError(t, err)
	defer func() { require.NoError(t, owner.Close()) }()
	migrations, err := goose.NewProvider(goose.DialectPostgres, owner, os.DirFS("../../internal/agentmanagement/migrations"))
	require.NoError(t, err)
	_, err = migrations.DownTo(t.Context(), 29) // Lược đồ ngay trước phần này.
	require.NoError(t, err)
	require.Zero(t, l.count(`SELECT count(*) FROM agent_policy WHERE section = 'content'`))
	require.Zero(t, l.count(`SELECT count(*) FROM information_schema.columns WHERE table_name = 'agent_status_report' AND column_name LIKE 'content%'`))
	_, err = migrations.Up(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, l.count(`SELECT count(*) FROM content_rollout, pg_control_system()
		WHERE database_ref = system_identifier || '/' || 'content_rollout'::regclass::oid`))
	l.releaseAll("1.0.0")
	require.Equal(t, []string{"", "1.0.0", ""}, l.stages())
}
