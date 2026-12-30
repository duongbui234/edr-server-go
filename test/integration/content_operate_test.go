package integration

// Tạm dừng, Chạy tiếp, Quay lại bản trước và việc giữ lại sau khi khôi phục database (06.20 mục 26.5, 27.2 và 27.3; phiếu Phase 6
// số 19). Việc Agent tự rời một bản bị rút (ca 59, 103, 114, 120, 127 phía Máy) nằm ở internal/agentsim.

import (
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// releaseID đọc khoá của lần phát hành đang ở stage, như trang gửi lại khi bấm.
func (l *contentLab) releaseID(stage string) string {
	l.t.Helper()
	got := l.rollout()
	release := map[string]*am.ContentRelease{
		contract.ContentStageTrial: got.GetTrial(), contract.ContentStageReleased: got.GetReleased(),
	}[stage]
	require.NotEmpty(l.t, release.GetReleaseId(), "không có bản nào ở "+stage)
	return release.GetReleaseId()
}

// pressPause bấm Tạm dừng ở bản đang ở stage. Trả lỗi nguyên văn.
func (l *contentLab) pressPause(stage string) error {
	l.t.Helper()
	_, err := l.content.PauseContentRelease(l.t.Context(), &am.PauseContentReleaseRequest{
		Actor: commandActor("administrator"), ReleaseId: l.releaseID(stage)})
	return err
}

// pressResume bấm Chạy tiếp ở bản đang ở stage, với tình hình đang có. Trả lỗi nguyên văn.
func (l *contentLab) pressResume(stage string) error {
	l.t.Helper()
	_, err := l.content.ResumeContentRelease(l.t.Context(), &am.ResumeContentReleaseRequest{
		Actor: commandActor("administrator"), ReleaseId: l.releaseID(stage), Revision: l.rollout().GetRevision()})
	return err
}

// pressReturn bấm Quay lại bản trước ở bản đang phát hành. Trả lỗi nguyên văn.
func (l *contentLab) pressReturn(reason string) error {
	l.t.Helper()
	_, err := l.content.ReturnToPreviousContent(l.t.Context(), &am.ReturnToPreviousContentRequest{
		Actor: commandActor("administrator"), ReleaseId: l.releaseID(contract.ContentStageReleased),
		Revision: l.rollout().GetRevision(), Reason: reason})
	return err
}

// returnReason là một lý do hợp lệ của Quay lại.
const returnReason = "Bắt nhầm phần mềm kế toán"

// history đọc mọi lần phát hành, khoá là "phiên bản/cách ra".
func (l *contentLab) history() map[string]*am.ContentRelease {
	l.t.Helper()
	page, err := l.content.ListContentReleases(l.t.Context(), &am.ListContentReleasesRequest{Actor: commandActor("read_only"), Limit: 100})
	require.NoError(l.t, err)
	out := map[string]*am.ContentRelease{}
	for _, item := range page.GetItems() {
		key := item.GetVersion() + "/" + item.GetOrigin()
		if _, ok := out[key]; !ok { // Mới nhất trước: giữ dòng mới nhất.
			out[key] = item
		}
	}
	return out
}

// mayLoad xin nạp version theo dấu đang ghi ở lần phát hành còn mở của nó, kể cả khi server không giao bản đó cho Máy này.
func (a *contentAgent) mayLoad(version string, runID byte) bool {
	a.l.t.Helper()
	var mark int64
	require.NoError(a.l.t, a.l.super.QueryRowContext(a.l.t.Context(),
		`SELECT mark FROM content_release WHERE version = $1 ORDER BY mark DESC LIMIT 1`, version).Scan(&mark))
	return a.ask(version, mark, run(runID), false)
}

// mayLoadWithNothingElse như mayLoad, khi Máy báo không còn bản nào dùng được (no_usable).
func (a *contentAgent) mayLoadWithNothingElse(version string, runID byte) bool {
	a.l.t.Helper()
	var mark int64
	require.NoError(a.l.t, a.l.super.QueryRowContext(a.l.t.Context(),
		`SELECT mark FROM content_release WHERE version = $1 ORDER BY mark DESC LIMIT 1`, version).Scan(&mark))
	return a.ask(version, mark, run(runID), true)
}

// requireAssigned kiểm server giao đúng bản version cho Máy, rỗng là không giao bản nào.
func (a *contentAgent) requireAssigned(version, why string) {
	a.l.t.Helper()
	require.Equal(a.l.t, version, a.target().GetVersion(), why)
}

// Ca 55: Tạm dừng khi một nửa số Máy đã nhận. Nửa kia và Máy cài mới được giao bản trước, nửa đã nhận giữ bản đang chạy, và chỉ
// Administrator bấm được. Không xét revision, nên bấm được từ một trang đã cũ.
func TestPauseReleasedContent(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, true)
	l.stock("1.0.0", "2.0.0")
	l.releaseAll("1.0.0")
	agents := l.contentAgents(l.group("Kế toán", ""), 4)
	for _, a := range agents {
		a.runTrial()
	}
	l.releaseAll("2.0.0")
	for _, a := range agents[:2] {
		a.runTrial()
	}
	oldMark := agents[2].target().GetMark()

	_, err := l.content.PauseContentRelease(t.Context(), &am.PauseContentReleaseRequest{
		Actor: commandActor("read_only"), ReleaseId: l.releaseID(contract.ContentStageReleased)})
	requireCommandError(t, err, codes.PermissionDenied, iam.Forbidden)

	before := l.rollout().GetRevision()
	require.NoError(t, l.pressPause(contract.ContentStageReleased))
	paused := l.rollout()
	require.Greater(t, paused.GetRevision(), before)
	require.Equal(t, contract.ContentPausedManual, paused.GetReleased().GetPausedReason())
	require.Equal(t, uint32(4), paused.GetReleased().GetMachines(), "Máy của bản đang tạm dừng vẫn được đếm")
	require.Equal(t, uint32(2), paused.GetReleased().GetLoaded())
	for _, a := range agents[2:] {
		a.requireAssigned("1.0.0", "Máy chưa nhận thì được giao bản trước")
		require.False(t, a.ask("2.0.0", oldMark, run(2), false), "không Máy nào nạp thêm bản bị dừng")
		require.Equal(t, contract.ContentCurrent, a.shown().GetState())
	}
	require.Equal(t, contract.ContentAhead, agents[0].shown().GetState(), "Máy đã nhận vẫn dùng bản đó")
	fresh := l.contentAgents(l.group("Nhân sự", ""), 1)[0]
	fresh.requireAssigned("1.0.0", "Máy cài mới vẫn có bộ nhận diện")
	require.True(t, fresh.askTarget(run(1)))

	requireCommandError(t, l.pressPause(contract.ContentStageReleased), codes.FailedPrecondition, contract.ReleaseEnded)
	// Lần bấm được, và hai lần bị từ chối (người chỉ xem, bấm lần nữa), đều có kiểm toán.
	for outcome, want := range map[string]int{"success": 1, "failure": 2} {
		require.Equal(t, want, l.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND outcome = $2`, contract.ContentPauseAction, outcome), outcome)
	}
	l.requireNoErrors()
}

// Ca 47 và 137: tạm dừng bản đang thử thì đồng hồ thử đứng, Chạy tiếp thì đi tiếp từ chỗ đã đứng; Chạy tiếp không gỡ được việc bị
// giữ, Cho đi tiếp không nhận một bản chỉ bị tạm dừng, và Chạy tiếp bằng trang đã cũ bị từ chối.
func TestPauseAndResumeContentTrial(t *testing.T) {
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 2)
	l.elapse(time.Hour)
	l.sweep()
	requireCommandError(t, l.pressResume(contract.ContentStageTrial), codes.FailedPrecondition, contract.ReleaseEnded)
	require.NoError(t, l.pressPause(contract.ContentStageTrial))
	late := l.contentAgents(l.trialGroup, 1)[0]
	late.requireAssigned("1.0.0", "Máy thử chưa nhận không được giao bản bị dừng")
	require.False(t, late.mayLoad("2.0.0", 1))
	requireCommandError(t, l.continueWith(0, 0, 0), codes.FailedPrecondition, contract.ReleaseEnded)

	l.elapse(5 * time.Hour)
	l.sweep()
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages(), "đang tạm dừng thì không tự ra")

	_, err := l.content.ResumeContentRelease(t.Context(), &am.ResumeContentReleaseRequest{
		Actor: commandActor("administrator"), ReleaseId: l.releaseID(contract.ContentStageTrial), Revision: l.rollout().GetRevision() - 1})
	requireCommandError(t, err, codes.FailedPrecondition, contract.RolloutChanged)
	oldMark := agents[0].target().GetMark()
	require.NoError(t, l.pressResume(contract.ContentStageTrial))
	require.Greater(t, late.target().GetMark(), oldMark)
	require.Equal(t, "2.0.0", late.target().GetVersion())
	require.Zero(t, late.target().GetJitterSeconds(), "Máy thử tải ngay")
	l.requireSoundContent()
	l.elapse(3*time.Hour - time.Minute)
	l.sweep()
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages(), "còn phải thử đủ 3 giờ")
	l.elapse(2 * time.Minute)
	l.sweep()
	l.requireReleased("2.0.0")

	// Vừa bị giữ vừa bị tạm dừng thì Chạy tiếp bị từ chối và không gỡ gì.
	l.stock("4.0.0")
	require.NoError(t, l.tryStart("3.0.0", false))
	require.NoError(t, l.pressPause(contract.ContentStageTrial))
	l.hold()
	requireCommandError(t, l.pressResume(contract.ContentStageTrial), codes.FailedPrecondition, contract.ReleaseEnded)
	require.NotNil(t, l.rollout().GetTrial().GetPausedAt())
	require.NotEmpty(t, l.rollout().GetTrial().GetHeldReason())
	l.requireNoErrors()
}

// Chạy tiếp bản đang phát hành cấp dấu mới, tính lại mốc 3 ngày, và Máy lại được giao bản đó (ca 99 vế Tạm dừng rồi Chạy tiếp).
func TestResumeReleasedContent(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, true)
	l.stock("1.0.0", "2.0.0")
	l.releaseAll("1.0.0", "2.0.0")
	a := l.contentAgents(l.group("Kế toán", ""), 1)[0]
	oldMark := a.target().GetMark()
	require.NoError(t, l.pressPause(contract.ContentStageReleased))
	a.requireAssigned("1.0.0", "đang tạm dừng")
	l.exec(`UPDATE content_release SET effective_from = now() - interval '4 days' WHERE stage = 'released'`)
	require.NoError(t, l.pressResume(contract.ContentStageReleased))
	got := a.target()
	require.Equal(t, "2.0.0", got.GetVersion())
	require.Greater(t, got.GetMark(), oldMark)
	require.Equal(t, uint32(contentJitter/time.Second), got.GetJitterSeconds())
	require.Empty(t, l.rollout().GetReleased().GetPausedReason())
	require.Equal(t, 1, l.count(`SELECT count(*) FROM content_release WHERE stage = 'released' AND effective_from > now() - interval '1 minute'`))
	l.requireSoundContent()
	require.True(t, a.askTarget(run(1)))
	l.requireNoErrors()
}

// Ca 80 và 112: bản đang phát hành bị tạm dừng rồi bản mới ra mọi Máy thì bản bị dừng không bao giờ được giao lại, kể cả khi tạm
// dừng bản mới hay bấm Quay lại. Lệnh rút của lần Bỏ trước đó vẫn đi kèm.
func TestPausedContentIsNeverAssignedAgain(t *testing.T) {
	l := startTrialLab(t) // 1.0.0 đang phát hành; nhóm thử đã chọn.
	l.stock("4.0.0", "5.0.0")
	l.chooseTrial("")
	l.releaseAll("2.0.0")
	l.chooseTrial(l.trialGroup)
	l.tried("4.0.0", 1)
	require.NoError(t, l.dropTrial(commandActor("administrator"), ""))
	require.NoError(t, l.pressPause(contract.ContentStageReleased)) // Tạm dừng 2.0.0.
	l.chooseTrial("")
	l.releaseAll("5.0.0")
	require.Equal(t, []string{"", "5.0.0", "1.0.0"}, l.stages(), "bản bị dừng không thành bản trước")
	require.NoError(t, l.pressPause(contract.ContentStageReleased))
	a := l.contentAgents(l.otherGroup, 1)[0]
	a.requireAssigned("1.0.0", "tạm dừng bản mới thì về bản trước, không phải bản đã dừng")
	require.NotEmpty(t, a.target().GetWithdrawals(), "lệnh rút của lần Bỏ còn đi kèm")
	require.NoError(t, l.pressReturn(returnReason))
	require.Equal(t, []string{"", "1.0.0", ""}, l.stages())
	a.requireAssigned("1.0.0", "sau Quay lại")
	requireCommandError(t, l.pressReturn(returnReason), codes.FailedPrecondition, contract.NoPreviousContent)
	l.requireSoundContent()
	l.requireNoErrors()
}

// Ca 80 (bản đầu tiên) và 107: tạm dừng khi không có bản trước. Không còn bản nào để giao, Máy đã có vẫn là đúng bản, Máy chưa
// có gì không bị tính là quá hạn, trang không thành "chưa phát hành bản nào", và không quay lại được. Bản mới ra mọi Máy sau đó
// cũng không lấy bản bị dừng làm bản trước.
func TestPauseTheFirstContent(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, true)
	l.stock("1.0.0", "2.0.0")
	l.releaseAll("1.0.0")
	agents := l.contentAgents(l.group("Kế toán", ""), 2)
	agents[0].runTrial()
	require.NoError(t, l.pressPause(contract.ContentStageReleased))
	agents[1].requireAssigned("", "không có bản trước để giao")
	l.exec(`UPDATE content_release SET effective_from = effective_from - interval '4 days', released_at = released_at - interval '4 days'`)
	l.exec(`UPDATE agent SET enrolled_at = enrolled_at - interval '4 days'`)
	require.Equal(t, contract.ContentCurrent, agents[0].shown().GetState())
	agents[1].say(&uplink.ContentStatus{})
	behind := agents[1].shown()
	require.Equal(t, contract.ContentBehind, behind.GetState())
	require.False(t, behind.GetOverdue())
	require.Equal(t, "1.0.0", l.rollout().GetReleased().GetVersion())
	requireCommandError(t, l.pressReturn(returnReason), codes.FailedPrecondition, contract.NoPreviousContent)

	l.releaseAll("2.0.0")
	require.Equal(t, []string{"", "2.0.0", ""}, l.stages())
	requireCommandError(t, l.pressReturn(returnReason), codes.FailedPrecondition, contract.NoPreviousContent)
	l.requireNoErrors()
}

// Ca 56, 90, 98 và 114: Quay lại khi có Máy ở bản mới, Máy ở bản cũ, Máy đang thử bản thứ ba và Máy từng chết ba lần vì bản đích.
// Mọi Máy được giao bản trước kèm lệnh rút; chỉ bản đang phát hành bị đánh dấu lỗi; lịch sử còn cả hai lý do.
func TestReturnToThePreviousContent(t *testing.T) {
	l := startTrialLab(t)
	l.stock("4.0.0")
	crashed := l.contentAgents(l.otherGroup, 1)[0]
	crashed.say(failsAt("", "1.0.0", crashed.target().GetMark(), uplink.ContentFailure_CONTENT_FAILURE_CRASH))
	l.chooseTrial("")
	require.NoError(t, l.tryNow("2.0.0", false))
	l.chooseTrial(l.trialGroup)
	current := l.contentAgents(l.otherGroup, 1)[0]
	current.runTrial()
	crashed.runTrial()
	stopped := l.tried("3.0.0", 1)[0]

	requireCommandError(t, l.pressReturn("ngắn"), codes.InvalidArgument, iam.InvalidRequest)
	require.Equal(t, []string{"3.0.0", "2.0.0", "1.0.0"}, l.stages(), "bị từ chối thì không đổi gì")
	require.NoError(t, l.pressReturn(returnReason))
	require.Equal(t, []string{"", "1.0.0", ""}, l.stages())
	l.requireSoundContent()

	released := l.rollout().GetReleased()
	require.Equal(t, []string{contract.ContentOriginReturn, returnReason}, []string{released.GetOrigin(), released.GetReason()})
	history := l.history()
	bad := history["2.0.0/release_now"]
	require.Equal(t, releaseReason, bad.GetReason(), "lý do của lần Phát hành ngay còn đó")
	require.Equal(t, []string{"returned", returnReason}, []string{bad.GetEndedReason(), bad.GetEndedNote()})
	require.True(t, bad.GetBad())
	require.Equal(t, "stopped", history["3.0.0/release"].GetEndedReason())
	require.False(t, history["3.0.0/release"].GetBad(), "bản đang thử chỉ thôi thử")

	for _, a := range []*contentAgent{current, stopped} {
		got := a.target()
		require.Equal(t, "1.0.0", got.GetVersion())
		require.Zero(t, got.GetJitterSeconds(), "Quay lại là việc gấp")
		require.Equal(t, "1.0.0", got.GetWithdrawals()[0].GetAboveVersion())
		require.Equal(t, got.GetMark(), got.GetWithdrawals()[0].GetMark())
		require.Equal(t, contract.ContentWithdrawn, a.shown().GetState(), "tới khi Máy làm theo")
	}
	require.True(t, crashed.mayLoadWithNothingElse("1.0.0", 9), "Máy không còn bản nào khác vẫn xin được bản đích")
	current.runTrial()
	require.Equal(t, contract.ContentCurrent, current.shown().GetState())

	require.Equal(t, "/false", l.syncContent("1.0.0", "3.0.0", "4.0.0")["3.0.0"], "bản thôi thử trở lại kho")

	// Ca 98: bản mới ra mọi Máy thì bản đã thôi thử là bản cũ, và Máy tắt từ lúc đó vẫn được bảo rời nó.
	l.chooseTrial("")
	l.releaseAll("4.0.0")
	require.Equal(t, "/true", l.syncContent("1.0.0", "3.0.0", "4.0.0")["3.0.0"], "không còn ai cần nên được tự xoá")
	require.Equal(t, contract.ContentWithdrawn, stopped.shown().GetState())
	l.requireNoErrors()
}

// Ca 60 và 120: phát hành lại bản đã rút phải xác nhận thêm; Máy đang chạy sẵn nó chỉ nâng dấu, Máy đã rời nạp lại được.
func TestReleaseReturnedContentAgain(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, true)
	l.stock("1.0.0", "2.0.0")
	l.releaseAll("1.0.0", "2.0.0")
	agents := l.contentAgents(l.group("Kế toán", ""), 2)
	for _, a := range agents {
		a.runTrial()
	}
	require.NoError(t, l.pressReturn(returnReason))
	stayed, left := agents[0], agents[1] // stayed tắt từ lúc đó tới khi bản được phát hành lại.
	left.runTrial()

	require.Equal(t, contract.ReleaseMarkedBad, rpcerr.Reason(l.tryStart("2.0.0", false)))
	require.NoError(t, l.tryStart("2.0.0", true))
	got := stayed.target()
	require.Equal(t, "2.0.0", got.GetVersion())
	require.Greater(t, got.GetMark(), got.GetWithdrawals()[0].GetMark(), "dấu mới hơn lệnh rút thì không còn bị rút")
	stayed.say(runs("2.0.0", got.GetMark()))
	require.Equal(t, contract.ContentCurrent, stayed.shown().GetState())
	require.True(t, left.askTarget(run(2)), "Máy đã rời nạp lại được")
	l.requireNoErrors()
}

// Ca 78: gói của bản trước không còn trong kho thì không quay lại được, và không gì đổi.
func TestReturnNeedsThePreviousPackage(t *testing.T) {
	t.Parallel()
	l := startContentLab(t, false)
	l.stock("1.0.0", "2.0.0")
	l.releaseAll("1.0.0", "2.0.0")
	l.exec(`DELETE FROM package_catalog WHERE version = '1.0.0'`)
	requireCommandError(t, l.pressReturn(returnReason), codes.FailedPrecondition, contract.ContentUnavailable)
	require.Equal(t, []string{"", "2.0.0", "1.0.0"}, l.stages())
	require.Zero(t, l.count(`SELECT count(*) FROM content_release WHERE bad_at IS NOT NULL`))
	l.requireNoErrors()
}

// commandRestored chạy đúng lệnh "command restored keep" trên database của phòng thử, như người vận hành.
func (l *contentLab) commandRestored() {
	l.t.Helper()
	l.t.Setenv("EDR_AGENT_MANAGEMENT_DATABASE_URL", engineDSN(l.t, l.name, "agent_management_runtime"))
	l.runtime.SetMaxIdleConns(0) // Lệnh đòi không còn kết nối nào của dịch vụ.
	require.Eventually(l.t, func() bool {
		var out strings.Builder
		return agentmanagement.Command(l.t.Context(), []string{"command", "restored", "keep"}, &out) == nil
	}, 10*time.Second, 50*time.Millisecond)
}

// Ca 91, 102 và 132: "command restored" giữ bản đang thử và tạm dừng bản đang phát hành, không xoá dòng nào của từng Máy, làm
// trang mở từ trước hết bấm được; Cho đi tiếp sau đó là thử lại đủ giờ.
func TestCommandRestoredLocksContent(t *testing.T) {
	l := startTrialLab(t)
	agents := l.tried("2.0.0", 10)
	for _, a := range agents[1:] {
		a.quiet(time.Hour) // Chín Máy nạp rồi im.
	}
	l.elapse(time.Hour)
	l.sweep()
	rows := l.count(`SELECT count(*) FROM content_load`)
	silent := l.rollout().GetTrial().GetSilent()
	stale := l.rollout().GetRevision()
	releasedID := l.releaseID(contract.ContentStageReleased)

	l.commandRestored()
	got := l.rollout()
	require.Equal(t, contract.ContentHeldRestored, got.GetTrial().GetHeldReason())
	require.Nil(t, got.GetTrial().GetClockFrom())
	require.Equal(t, contract.ContentPausedRestored, got.GetReleased().GetPausedReason())
	require.Equal(t, rows, l.count(`SELECT count(*) FROM content_load`), "không xoá dòng nào của từng Máy")
	require.Equal(t, silent, got.GetTrial().GetSilent())
	require.Equal(t, 1, l.alerts("held"))
	for _, a := range agents { // Không lệnh rút nào được sinh ra, nên không Máy nào lùi theo database.
		require.Empty(t, a.target().GetWithdrawals())
	}
	_, err := l.content.ResumeContentRelease(t.Context(), &am.ResumeContentReleaseRequest{
		Actor: commandActor("administrator"), ReleaseId: releasedID, Revision: stale})
	requireCommandError(t, err, codes.FailedPrecondition, contract.RolloutChanged)

	l.commandRestored() // Chạy lại không sinh thêm cảnh báo.
	require.Equal(t, 1, l.alerts("held"))

	require.NoError(t, l.pressResume(contract.ContentStageReleased))
	l.continueSeen()
	require.Equal(t, silent, l.rollout().GetTrial().GetSilent(), "Máy chết lặng trước lúc sao lưu vẫn là chưa ổn")
	l.sweep()
	for _, a := range agents {
		a.runTrial()
	}
	l.sweep()
	l.elapse(3*time.Hour + 59*time.Minute)
	l.sweep()
	require.Equal(t, []string{"2.0.0", "1.0.0", ""}, l.stages(), "thử lại đủ 4 giờ")
	l.elapse(2 * time.Minute)
	l.sweep()
	l.requireReleased("2.0.0")
}

// Ca 135: quên chạy lệnh thì Agent Management tự nhận ra lúc khởi động qua database_ref, làm đúng một lần kể cả khi hai tiến trình
// khởi động cùng lúc.
func TestRestoredContentIsNoticedAtStartup(t *testing.T) {
	l := startTrialLab(t)
	l.tried("2.0.0", 1)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	recorder := audit.New(mtls.AgentManagement, log, prometheus.NewRegistry())
	check := func() bool {
		found, err := agentmanagement.CheckRestoredContent(t.Context(), l.runtime, recorder, log, l.metrics)
		require.NoError(t, err)
		return found
	}
	require.False(t, check(), "database không bị dựng lại")
	l.exec(`UPDATE content_rollout SET database_ref = 'ban-khac/1'`) // Như sau khi nạp bản đổ: OID của bảng khác số đã chép.
	results := make([]bool, 2)
	errs := make([]error, 2)
	var starting sync.WaitGroup
	for i := range results {
		starting.Go(func() {
			results[i], errs[i] = agentmanagement.CheckRestoredContent(t.Context(), l.runtime, recorder, log, l.metrics)
		})
	}
	starting.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.NotEqual(t, results[0], results[1], "đúng một tiến trình làm")
	require.False(t, check(), "khởi động lại lần nữa thì không làm lại")
	l.requireHeld(contract.ContentHeldRestored)
	require.Equal(t, contract.ContentPausedRestored, l.rollout().GetReleased().GetPausedReason())
	require.Equal(t, 1, l.alerts("held"))
	require.Equal(t, 1.0, l.unlabeled("edr_agent_management_content_restore_detected_total"))

	l.exec(`UPDATE content_rollout SET database_ref = 'ban-khac/2'`)
	l.commandRestored()
	require.False(t, check(), "đã chạy lệnh rồi thì khởi động không làm gì")
}

// Agent giả lập thật đi trọn đường: Tạm dừng rồi Quay lại, Máy tự về bản trước còn trên đĩa mà không tải gì.
func TestAgentReturnsToThePreviousContent(t *testing.T) {
	t.Parallel()
	m := startContentMachine(t, true)
	m.publish(packagecontract.Version{1, 0, 0}, "ok", "mẫu 1")
	m.publish(packagecontract.Version{1, 1, 0}, "ok", "mẫu 2")
	// Lab không báo Gateway khi trạng thái đổi, nên Agent được tắt rồi mở phiên mới để nhận nội dung ngay.
	m.releaseAll("1.0.0")
	stop := m.run()
	m.requireShown(contract.ContentCurrent, "1.0.0")
	stop()
	m.releaseAll("1.1.0")
	stop = m.run()
	m.requireShown(contract.ContentCurrent, "1.1.0")
	stop()
	require.NoError(t, m.pressPause(contract.ContentStageReleased))
	require.NoError(t, m.pressReturn(returnReason))
	m.downloaded("1.0.0") // Bỏ các việc của những lần nạp trước.
	stop = m.run()
	m.requireShown(contract.ContentCurrent, "1.0.0")
	require.Zero(t, m.downloaded("1.0.0"), "bản trước còn trên đĩa")
	stop()
	m.requireNoErrorsBesidesCutCalls()
}
