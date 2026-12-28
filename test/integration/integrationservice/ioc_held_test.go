package integrationservice_test

// Bản kéo chờ xác nhận (06.22 mục 39.5, 40, 41.3; ticket 23 của Phase 5): cùng PostgreSQL thật, Detection engine thật
// qua mTLS và server TAXII giả lập như ioc_loop_test.go. Test tự gọi từng lượt kéo (PullOne) và vòng theo dõi (Watch).

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/taxiisim"
)

// heldLab dựng một nguồn có bốn IoC (1 tới 4) đang được đối chiếu rồi một lượt kéo đêm chỉ còn IoC số 1, nên lượt đó
// bị giữ (mất 3 trong 4). Trả lab và bản chờ đọc được trên trang.
func heldLab(t *testing.T) (*pullLab, *integrationv1.IocHeldPull) {
	t.Helper()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2, 3, 4))
	p.run()
	p.night(hashes(time.Now(), 1))
	held := p.held()
	require.NotNil(t, held, "mất quá nửa thì phải chờ xác nhận")
	return p, held
}

// night đổi nội dung nguồn rồi chạy lượt kéo toàn bộ, như đồng hồ đã tới 01:00.
func (p *pullLab) night(scenario taxiisim.Scenario) {
	p.t.Helper()
	p.sim.Set(scenario)
	p.dueFull()
	p.run()
}

// hourly đổi nội dung nguồn rồi chạy lượt kéo phần mới, như đồng hồ đã qua một chu kỳ.
func (p *pullLab) hourly(scenario taxiisim.Scenario) {
	p.t.Helper()
	p.sim.Set(scenario)
	p.due()
	p.run()
}

// held trả bản đang chờ mà trang Tích hợp thấy; nil khi không có.
func (p *pullLab) held() *integrationv1.IocHeldPull {
	p.t.Helper()
	return p.status().Held // Trường optional: con trỏ nil nghĩa là không chờ.
}

// decide bấm Áp bản kéo (accept true) hay Bỏ với pull và số mà người bấm đang thấy, bằng vai trò role.
func (p *pullLab) decide(role, pullID string, wouldRemove uint32, accept bool) (*integrationv1.DecideIocPullResponse, error) {
	p.t.Helper()
	return p.sources.DecideIocPull(p.t.Context(), &integrationv1.DecideIocPullRequest{
		Actor: actor(role), SourceId: p.source, PullId: pullID, WouldRemove: wouldRemove, Accept: accept,
	})
}

// confirm là Administrator bấm Áp bản kéo đang thấy.
func (p *pullLab) confirm(held *integrationv1.IocHeldPull) (*integrationv1.DecideIocPullResponse, error) {
	p.t.Helper()
	return p.decide(auth.RoleAdministrator, held.GetPullId(), held.GetWouldRemove(), true)
}

// discard là Administrator bấm Bỏ bản kéo đang thấy.
func (p *pullLab) discard(held *integrationv1.IocHeldPull) error {
	p.t.Helper()
	_, err := p.decide(auth.RoleAdministrator, held.GetPullId(), held.GetWouldRemove(), false)
	return err
}

// heldAlerts chạy vòng theo dõi hai lần rồi đếm cảnh báo "có bản kéo chờ xác nhận" đang chờ đưa lên topic. Chạy hai
// lần để thấy cảnh báo không lặp theo nhịp của vòng.
func (p *pullLab) heldAlerts() int {
	p.t.Helper()
	require.NoError(p.t, p.loop.Watch(p.t.Context()))
	require.NoError(p.t, p.loop.Watch(p.t.Context()))
	var n int
	require.NoError(p.t, p.admin.QueryRowContext(p.t.Context(),
		`SELECT count(*) FROM alert_outbox WHERE kind = 'integration.ioc_pull_held' AND connection = $1`,
		"ioc:"+sourceName).Scan(&n))
	return n
}

// auditsOfAction trả các bản ghi kiểm toán của một hành động, theo thứ tự ghi.
func (p *pullLab) auditsOfAction(action string) []auditRow {
	p.t.Helper()
	var out []auditRow
	for _, row := range p.audits(p.t) {
		if row.Action == action {
			out = append(out, row)
		}
	}
	return out
}

// Có bản chờ thì đúng một cảnh báo hệ thống mức Trung bình, mang tên nguồn.
func TestIocHeldPullRaisesOneMediumAlert(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2, 3, 4))
	p.run()
	require.Zero(t, p.heldAlerts(), "chưa giữ gì thì không cảnh báo")

	p.night(hashes(time.Now(), 1))

	require.Equal(t, 1, p.heldAlerts())
	// Kéo giờ và kéo đêm sau trong lúc vẫn chờ không báo lại.
	p.hourly(hashes(time.Now(), 5))
	p.night(hashes(time.Now(), 1))
	require.Equal(t, 1, p.heldAlerts())
	// Bản tin dựng từ dòng đó: mức Trung bình, thực thể là tên nguồn.
	message, err := alertcontract.SystemAlert{
		Kind: alertcontract.KindIocPullHeld, OccurrenceID: uuid.New(), OccurredAt: time.Now(), Connection: "ioc:" + sourceName,
	}.Message()
	require.NoError(t, err)
	require.Equal(t, alertcontract.SeverityMedium, message.Severity)
	require.Contains(t, alertcontract.GlobalRuleIDs(), message.RuleID.String(), "mọi tài khoản xem được")

	// Hết chờ rồi lại chờ là một đợt mới.
	p.night(hashes(time.Now(), 1, 2, 3, 4, 5))
	require.Nil(t, p.held())
	require.Equal(t, 1, p.heldAlerts())
	p.night(hashes(time.Now(), 1))
	require.Equal(t, 2, p.heldAlerts())
}

// Đúng một nửa thì áp bình thường. Lượt đêm đọc trọn cửa sổ số ngày hiệu lực, không đọc từ mốc.
func TestIocLoopAppliesExactlyHalf(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2, 3, 4))
	p.run()

	p.night(hashes(time.Now(), 1, 2))

	require.WithinDuration(t, time.Now().Add(-90*24*time.Hour-time.Hour), p.addedAfter()[0], time.Minute)
	require.Equal(t, shas(1, 2), p.engine.values(sourceName), "IoC không còn thấy thì hết hiệu lực")
	require.Nil(t, p.held())
	require.Zero(t, p.heldAlerts())
	require.Equal(t, 2.0, p.pulls("full", "ok"))
}

// Quá nửa (không chỉ rỗng) thì giữ: danh sách cũ vẫn được đối chiếu, trang nói sẽ bỏ bao nhiêu.
func TestIocLoopHoldsAPullThatLosesMoreThanHalf(t *testing.T) {
	t.Parallel()
	p, held := heldLab(t)

	require.Equal(t, shas(1, 2, 3, 4), p.engine.values(sourceName))
	require.EqualValues(t, 4, held.GetCurrent())
	require.EqualValues(t, 3, held.GetWouldRemove())
	require.NotEmpty(t, held.GetPullId())
	require.WithinDuration(t, time.Now(), held.GetSince().AsTime(), time.Minute)

	// Lượt kéo giờ vẫn chạy và phần thêm có hiệu lực; mốc chờ giữ nguyên giờ bắt đầu.
	p.hourly(hashes(time.Now(), 5))
	require.Equal(t, shas(1, 2, 3, 4, 5), p.engine.values(sourceName))
	require.Equal(t, held.GetPullId(), p.held().GetPullId())
	require.Equal(t, held.GetSince().AsTime(), p.held().GetSince().AsTime())
	require.EqualValues(t, 3, p.held().GetWouldRemove())
}

func TestIocHeldPullIsAppliedWhenTheAdministratorConfirms(t *testing.T) {
	t.Parallel()
	p, held := heldLab(t)
	require.Equal(t, 1, p.heldAlerts())
	p.sim.Set(taxiisim.Scenario{Status: http.StatusInternalServerError}) // Xác nhận không cần server TAXII.

	admin := actor(auth.RoleAdministrator)
	out, err := p.sources.DecideIocPull(t.Context(), &integrationv1.DecideIocPullRequest{
		Actor: admin, RequestId: uuid.NewString(), SourceId: p.source,
		PullId: held.GetPullId(), WouldRemove: held.GetWouldRemove(), Accept: true,
	})

	require.NoError(t, err)
	require.EqualValues(t, 3, out.GetRemovedValues())
	require.Equal(t, shas(1), p.engine.values(sourceName))
	require.Empty(t, p.sim.Requests(), "không gọi server TAXII")
	require.Nil(t, p.held())
	require.EqualValues(t, 1, p.status().GetInList())
	require.False(t, p.state().claimed, "nhả việc khi xong")
	require.Equal(t, 1, p.heldAlerts(), "đã cảnh báo rồi, không thêm")

	// Detection engine ghi kiểm toán theo người xác nhận và đúng số người đó đã thấy.
	last := p.engine.deliveries()[len(p.engine.deliveries())-1]
	require.Equal(t, admin.GetUserId(), last.GetActor().GetUserId())
	require.EqualValues(t, 3, last.GetAcceptRemovalUpTo())
	require.False(t, last.GetRestoreOnly())
	// Lọc theo actor_type: occurred_at của bộ phát hiện chỉ tới giây nên "dòng mới nhất" không xác định.
	require.Equal(t, []string{admin.GetUserId()}, p.engine.column(
		`SELECT actor_id FROM audit_events WHERE action = 'ioc.source_apply' AND actor_type = 'user'`))

	rows := p.auditsOfAction(contract.ActionIocSourcePullAccept)
	require.Len(t, rows, 1)
	require.Equal(t, "success", rows[0].Outcome)
	require.Equal(t, sourceName, rows[0].Details["name"])
	require.EqualValues(t, 3, rows[0].Details["would_remove"])
	require.EqualValues(t, 3, rows[0].Details["removed"])
	require.EqualValues(t, 4, rows[0].Details["current"])
	require.NotContains(t, rows[0].Details, "url")

	// Bấm lần nữa: bản đó không còn.
	_, err = p.confirm(held)
	refusedWith(t, err, codes.Aborted, contract.ReasonIocPullChanged)
}

func TestIocHeldPullIsDiscarded(t *testing.T) {
	t.Parallel()
	p, held := heldLab(t)
	require.Equal(t, 1, p.heldAlerts())

	require.NoError(t, p.discard(held))

	require.Nil(t, p.held())
	require.Equal(t, shas(1, 2, 3, 4), p.engine.values(sourceName), "bỏ thì không gỡ gì")
	rows := p.auditsOfAction(contract.ActionIocSourcePullDiscard)
	require.Len(t, rows, 1)
	require.Equal(t, "success", rows[0].Outcome)
	require.EqualValues(t, 3, rows[0].Details["would_remove"])

	// Kéo giờ sau đó: bộ phát hiện vẫn giữ, nhưng không hỏi lại về cùng lần kéo toàn bộ.
	p.hourly(hashes(time.Now(), 5))
	require.Equal(t, shas(1, 2, 3, 4, 5), p.engine.values(sourceName))
	require.Nil(t, p.held())
	require.Equal(t, 1, p.heldAlerts())

	// Lần kéo toàn bộ kế vẫn làm mất quá nhiều thì hỏi lại, là một bản khác.
	p.night(hashes(time.Now(), 1))
	again := p.held()
	require.NotNil(t, again)
	require.NotEqual(t, held.GetPullId(), again.GetPullId())
	require.Equal(t, 2, p.heldAlerts())
}

// Bỏ chỉ nói về đợt giữ đang chờ: Detection engine thả ra rồi giữ lại là một đợt mới, phải hiện trên trang và được báo,
// kể cả trước lượt kéo toàn bộ kế.
func TestIocHeldPullAfterADiscardAndARecoveryIsShownAgain(t *testing.T) {
	t.Parallel()
	p, held := heldLab(t)
	require.Equal(t, 1, p.heldAlerts())
	require.NoError(t, p.discard(held))
	p.hourly(hashes(time.Now(), 1, 2, 3, 4)) // Nguồn đủ lại: Detection engine thả.
	require.Equal(t, []string{"false"}, p.engine.column(`SELECT held::text FROM ioc_list WHERE name = $1`, sourceName))

	// Sự cố mới trong cùng ngày: nguồn thu hồi ba trong bốn chỉ dấu.
	var withdrawn []json.RawMessage
	for _, n := range []int{1, 2, 3} {
		object := strings.Replace(string(hashIndicator(n, time.Now())), `"pattern_type"`, `"revoked":true,"pattern_type"`, 1)
		withdrawn = append(withdrawn, json.RawMessage(object))
	}
	p.hourly(taxiisim.Scenario{Objects: withdrawn})

	require.Equal(t, shas(1, 2, 3, 4), p.engine.values(sourceName), "bị giữ thì không gỡ")
	require.NotNil(t, p.held(), "đợt giữ mới phải hiện trên trang")
	require.Equal(t, 2, p.heldAlerts(), "và được báo")
}

// Service dừng lúc đang áp: lời giao bị cắt trong ngân sách dừng và nguồn được nhả, không bị giữ tới hết hạn claim.
func TestIocHeldPullConfirmationIsCutWhenTheServiceStops(t *testing.T) {
	t.Parallel()
	p, held := heldLab(t)
	lifetime, stop := context.WithCancel(t.Context())
	defer stop()
	stopping := integrationv1.NewIocSourceServiceClient(p.conn(t, mtls.APIGateway, func(o *integrationservice.ServerOptions) {
		o.Detection, o.Lifetime, o.StopTimeout = p.engine, lifetime, 2*time.Second
	}))
	stalled := p.engine.stall()
	answer := make(chan error, 1)
	go func() {
		_, err := stopping.DecideIocPull(t.Context(), &integrationv1.DecideIocPullRequest{
			Actor: actor(auth.RoleAdministrator), SourceId: p.source, PullId: held.GetPullId(),
			WouldRemove: held.GetWouldRemove(), Accept: true,
		})
		answer <- err
	}()
	select {
	case <-stalled:
	case <-time.After(waitLimit):
		t.Fatal("việc áp chưa gọi Detection engine")
	}

	stop()

	select {
	case err := <-answer:
		require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	case <-time.After(10 * time.Second): // Ngân sách dừng là 2 giây; hạn của lời giao là 40 giây.
		t.Fatal("việc áp không dừng theo service")
	}
	require.False(t, p.state().claimed, "nguồn phải được nhả")
	require.NotNil(t, p.held(), "bản chờ còn nguyên")
}

// Kéo đêm làm đổi bản chép rồi giao hỏng: số người bấm thấy vẫn khớp nhưng tập sẽ mất đã khác. Lần bấm đầu chỉ tính
// lại, lần bấm sau mới áp.
func TestIocHeldPullDoesNotApplyAPullNobodySaw(t *testing.T) {
	t.Parallel()
	p, held := heldLab(t)
	p.engine.breakWith(status.Error(codes.Unavailable, "dừng"))
	p.night(hashes(time.Now(), 2)) // Cũng mất 3 trong 4, nhưng là {1, 3, 4} thay vì {2, 3, 4}.
	require.Equal(t, "DETECTION_UNAVAILABLE", p.state().code)
	p.engine.breakWith(nil)
	p.sim.Set(taxiisim.Scenario{Status: http.StatusInternalServerError}) // Server TAXII chết.
	require.Equal(t, held.GetPullId(), p.held().GetPullId(), "giao hỏng nên trang còn số cũ")
	require.EqualValues(t, 3, p.held().GetWouldRemove())

	_, err := p.confirm(held)

	refusedWith(t, err, codes.Aborted, contract.ReasonIocPullChanged)
	require.Equal(t, shas(1, 2, 3, 4), p.engine.values(sourceName), "không gỡ gì")
	fresh := p.held()
	require.NotNil(t, fresh)
	require.NotEqual(t, held.GetPullId(), fresh.GetPullId())
	require.EqualValues(t, 3, fresh.GetWouldRemove())
	require.False(t, p.state().claimed)

	out, err := p.confirm(fresh)
	require.NoError(t, err)
	require.EqualValues(t, 3, out.GetRemovedValues())
	require.Equal(t, shas(2), p.engine.values(sourceName))
}

// Kéo giờ thu hồi thêm một giá trị: cùng lần kéo đêm nhưng số sẽ mất lớn hơn. Số cũ không áp được.
func TestIocHeldPullDoesNotApplyAnOldNumber(t *testing.T) {
	t.Parallel()
	p, held := heldLab(t)
	revoked := strings.Replace(string(hashIndicator(1, time.Now())), `"pattern_type"`, `"revoked":true,"pattern_type"`, 1)
	p.hourly(taxiisim.Scenario{Objects: rawObjects(revoked)})
	require.EqualValues(t, 4, p.held().GetWouldRemove())

	_, err := p.confirm(held)

	refusedWith(t, err, codes.Aborted, contract.ReasonIocPullChanged)
	require.Equal(t, shas(1, 2, 3, 4), p.engine.values(sourceName))

	_, err = p.confirm(p.held())
	require.NoError(t, err)
	require.Empty(t, p.engine.values(sourceName))
}

// Cấu hình đổi sau khi bị giữ làm số sẽ mất lớn hơn số người bấm thấy: bộ phát hiện vẫn giữ và người đó xem số mới.
func TestIocHeldPullStaysWhenApplyingWouldRemoveMoreThanShown(t *testing.T) {
	t.Parallel()
	p, held := heldLab(t)
	edited := p.edit(p.config())
	edited.Settings.ValidityDays = 1 // Số 1 chỉ còn chưa đầy một ngày: cũng là mất.
	p.save(edited)

	_, err := p.confirm(held)

	refusedWith(t, err, codes.Aborted, contract.ReasonIocPullChanged)
	require.Equal(t, shas(1, 2, 3, 4), p.engine.values(sourceName))
	require.EqualValues(t, 4, p.held().GetWouldRemove())
	require.False(t, p.state().claimed)
}

// Chốt áp cho mọi lần giao, không riêng kéo đêm; đã giữ thì chỉ tự thả khi bản mới không gỡ gì.
func TestIocLoopReleasesAHeldListOnlyWhenNothingWouldBeRemoved(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2, 3, 4))
	p.run()
	// version dựng phiên bản mới của các chỉ dấu numbers, thu hồi hay không.
	version := func(revoked bool, numbers ...int) taxiisim.Scenario {
		scenario := hashes(time.Now(), numbers...)
		for i := range scenario.Objects {
			if revoked {
				scenario.Objects[i] = json.RawMessage(strings.Replace(string(scenario.Objects[i]), `"pattern_type"`, `"revoked":true,"pattern_type"`, 1))
			}
		}
		return scenario
	}

	p.hourly(version(true, 1, 2, 3)) // Kéo giờ, không phải kéo đêm.
	require.Equal(t, shas(1, 2, 3, 4), p.engine.values(sourceName))
	require.EqualValues(t, 3, p.held().GetWouldRemove())

	p.hourly(version(false, 1, 2)) // Còn mất một trong bốn: dưới một nửa nhưng vẫn giữ.
	require.Equal(t, shas(1, 2, 3, 4), p.engine.values(sourceName))
	require.EqualValues(t, 1, p.held().GetWouldRemove())

	p.hourly(version(false, 3))
	require.Nil(t, p.held(), "không còn gỡ gì thì tự thả")
}

func TestIocHeldPullRefusals(t *testing.T) {
	t.Parallel()
	p, held := heldLab(t)

	for _, role := range []string{auth.RoleSOCAnalyst, auth.RoleReadOnly} {
		for _, accept := range []bool{true, false} {
			_, err := p.decide(role, held.GetPullId(), held.GetWouldRemove(), accept)
			require.Equal(t, codes.PermissionDenied, status.Code(err), "%s: %v", role, err)
		}
	}
	// Bản khác với bản đang chờ.
	for _, accept := range []bool{true, false} {
		for _, pullID := range []string{uuid.NewString(), "", "abc"} {
			_, err := p.decide(auth.RoleAdministrator, pullID, held.GetWouldRemove(), accept)
			refusedWith(t, err, codes.Aborted, contract.ReasonIocPullChanged)
		}
	}
	_, err := p.decide(auth.RoleAdministrator, held.GetPullId(), 1<<31+5, true) // Số lớn hơn cột integer.
	refusedWith(t, err, codes.Aborted, contract.ReasonIocPullChanged)

	// Một lượt kéo đang giữ nguồn.
	p.exec(`UPDATE ioc_source_state SET claim_id = gen_random_uuid(), claimed_until = clock_timestamp() + interval '10 minutes'`)
	for _, accept := range []bool{true, false} {
		_, err := p.decide(auth.RoleAdministrator, held.GetPullId(), held.GetWouldRemove(), accept)
		refusedWith(t, err, codes.Aborted, contract.ReasonIocSourceBusy)
	}
	p.exec(`UPDATE ioc_source_state SET claim_id = NULL, claimed_until = NULL`)

	require.Equal(t, shas(1, 2, 3, 4), p.engine.values(sourceName), "không lời bị từ chối nào gỡ gì")
	require.NotNil(t, p.held())
	refused := p.auditsOfAction(contract.ActionIocSourcePullAccept)
	require.NotEmpty(t, refused)
	for _, row := range refused {
		require.Equal(t, "failure", row.Outcome, row.Reason)
	}

	missing := &integrationv1.DecideIocPullRequest{Actor: actor(auth.RoleAdministrator), SourceId: uuid.NewString(), PullId: held.GetPullId()}
	_, err = p.sources.DecideIocPull(t.Context(), missing)
	refusedWith(t, err, codes.NotFound, contract.ReasonIocSourceNotFound)

	// Tắt nguồn bỏ bản chờ, nên không còn gì để quyết.
	_, err = p.toggle(p.source, p.config().GetVersion(), false)
	require.NoError(t, err)
	require.Nil(t, p.held())
	_, err = p.confirm(held)
	refusedWith(t, err, codes.Aborted, contract.ReasonIocPullChanged)
}

// Bộ phát hiện dừng hay mất phản hồi: báo UNAVAILABLE, nhả việc, và lần bấm sau vẫn làm được.
func TestIocHeldPullConfirmationSurvivesAnEngineThatDoesNotAnswer(t *testing.T) {
	t.Parallel()
	p, held := heldLab(t)

	p.engine.breakWith(status.Error(codes.Unavailable, "dừng"))
	_, err := p.confirm(held)
	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	require.Equal(t, shas(1, 2, 3, 4), p.engine.values(sourceName))
	require.False(t, p.state().claimed)
	require.NotNil(t, p.held())
	rows := p.auditsOfAction(contract.ActionIocSourcePullAccept)
	require.Len(t, rows, 1)
	require.Equal(t, "detection_unavailable", rows[0].Reason)

	p.engine.breakWith(nil)
	p.engine.loseReplies(true)
	_, err = p.confirm(held)
	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	require.Equal(t, shas(1), p.engine.values(sourceName), "bộ phát hiện đã áp dù phản hồi mất")
	require.False(t, p.state().claimed)

	p.engine.loseReplies(false)
	out, err := p.confirm(held)
	require.NoError(t, err)
	require.Zero(t, out.GetRemovedValues())
	require.Nil(t, p.held())
}

// Dịch vụ dừng giữa lượt kéo đêm: không ghi gì, không tính là hỏng, lượt sau làm lại đủ.
func TestIocLoopLosesNothingWhenTheNightlyPullIsInterrupted(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2, 3, 4, 5, 6)) // Ba trang.
	p.run()
	mark := p.state().mark
	p.sim.Set(hashes(time.Now(), 1, 2, 3, 4, 5))
	p.dueFull()

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	var pages atomic.Int32
	interrupt := func(_ http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/objects/") && pages.Add(1) == 2 {
			stop()               // Service nhận tín hiệu dừng khi đang đọc trang hai.
			<-r.Context().Done() // Client cắt kết nối.
			panic(http.ErrAbortHandler)
		}
		return false
	}
	p.fault.Store(&interrupt)
	claimed, err := p.loop.PullOne(ctx)
	require.NoError(t, err)
	require.True(t, claimed)

	s := p.state()
	require.Equal(t, shas(1, 2, 3, 4, 5, 6), p.engine.values(sourceName))
	require.Equal(t, 6, s.indicators, "bản chép không đổi")
	require.Equal(t, mark, s.mark)
	require.Zero(t, s.failures)
	require.Empty(t, s.code)
	require.False(t, s.claimed)

	p.fault.Store(nil)
	p.run() // Lượt đêm vẫn đến hạn.
	require.Equal(t, shas(1, 2, 3, 4, 5), p.engine.values(sourceName))
}

// Qua REST: SOC Analyst và Read-only thấy là đang chờ mà không quyết được; Administrator áp hoặc bỏ.
func TestIOCHeldPullRoutes(t *testing.T) {
	t.Parallel()
	p, held := heldLab(t)
	c := startConsole(t, p.pages, apigateway.WithIocSourceAdmin(p.sources))
	admin := c.login(t, "primary", "permanent-password")
	path := "/integrations/ioc-sources/" + p.source + "/pull"
	body := func(pullID string, wouldRemove int, accept bool) string {
		data, err := json.Marshal(map[string]any{"pull_id": pullID, "would_remove": wouldRemove, "accept": accept})
		require.NoError(t, err)
		return string(data)
	}
	// overview đọc khối held của nguồn duy nhất trong GET /integrations.
	overview := func(who account) map[string]any {
		out := c.call(t, who, http.MethodGet, "/integrations", "")
		require.Equal(t, http.StatusOK, out.status, out.body)
		var page struct {
			Sources []struct {
				Held map[string]any `json:"held"`
			} `json:"ioc_sources"`
		}
		require.NoError(t, json.Unmarshal([]byte(out.body), &page), out.body)
		require.Len(t, page.Sources, 1)
		return page.Sources[0].Held
	}

	for _, who := range []account{
		c.createUser(t, admin, "phan-tich", auth.RoleSOCAnalyst),
		c.createUser(t, admin, "chi-xem", auth.RoleReadOnly),
	} {
		seen := overview(who)
		require.Equal(t, held.GetPullId(), seen["pull_id"])
		require.EqualValues(t, 4, seen["current"])
		require.EqualValues(t, 3, seen["would_remove"])
		require.NotEmpty(t, seen["since"])
		out := c.call(t, who, http.MethodPost, path, body(held.GetPullId(), 3, true))
		require.Equal(t, http.StatusForbidden, out.status, out.body)
	}

	for name, data := range map[string]string{
		"thiếu accept":  `{"pull_id":"` + held.GetPullId() + `","would_remove":3}`,
		"thiếu số":      `{"pull_id":"` + held.GetPullId() + `","accept":true}`,
		"thiếu pull_id": `{"would_remove":3,"accept":true}`,
		"trường lạ":     `{"pull_id":"` + held.GetPullId() + `","would_remove":3,"accept":true,"x":1}`,
		"số âm":         body(held.GetPullId(), -1, true),
		"ID không UUID": body("abc", 3, true),
	} {
		out := c.call(t, admin, http.MethodPost, path, data)
		require.Equal(t, http.StatusBadRequest, out.status, "%s: %s", name, out.body)
	}

	stale := c.call(t, admin, http.MethodPost, path, body(held.GetPullId(), 2, true))
	require.Equal(t, http.StatusConflict, stale.status, stale.body)
	require.Contains(t, stale.body, "IOC_PULL_CHANGED")

	applied := c.call(t, admin, http.MethodPost, path, body(held.GetPullId(), 3, true))
	require.Equal(t, http.StatusOK, applied.status, applied.body)
	require.JSONEq(t, `{"removed_values":3}`, applied.body)
	require.Nil(t, overview(admin))
	require.Equal(t, shas(1), p.engine.values(sourceName))
}
