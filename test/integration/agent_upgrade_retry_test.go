package integration

// Thử lại việc nâng cấp trên một Máy, và phần nâng cấp của "command restored" (06.21 mục 9.4, 10 và 18; phiếu Phase 6
// số 12).

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// retry bấm Thử lại phiên bản version trên Máy của a bằng quyền của actor.
func (a *upgradeAgent) retry(ctx context.Context, actor *am.AdminActor, version string) error {
	_, err := a.l.console.RetryUpgrade(ctx, &am.RetryUpgradeRequest{Actor: actor, MachineId: a.id, AgentId: a.id, Version: version})
	return err
}

// fails đưa a tới "Lỗi" ở version như một Agent thật: xin tải, được phép, rồi báo hết chỗ trống.
func (a *upgradeAgent) fails(version string) {
	a.l.t.Helper()
	a.open("1.0.0", nil)
	require.True(a.l.t, a.ask(version, saysDownloading))
	a.send(&uplink.UpgradeStatus{Version: version, State: saysFailed, Failure: uplink.UpgradeFailure_UPGRADE_FAILURE_STORAGE})
	require.Equal(a.l.t, "failed/storage/t", a.row(version))
}

// retryAudits đọc các dòng kiểm toán của người actor về bản cài.
func (l *upgradeLab) retryAudits(actor *am.AdminActor) []commandAudit {
	l.t.Helper()
	rows, err := l.super.QueryContext(l.t.Context(), `
		SELECT action, COALESCE(object_id, ''), outcome, COALESCE(reason_code, ''), COALESCE(details::text, '')
		FROM audit_events WHERE actor_id = $1 AND object_type = 'agent' ORDER BY occurred_at`, actor.GetUserId())
	require.NoError(l.t, err)
	defer func() { _ = rows.Close() }()
	var out []commandAudit
	for rows.Next() {
		var a commandAudit
		require.NoError(l.t, rows.Scan(&a.Action, &a.ObjectID, &a.Outcome, &a.Reason, &a.Details))
		out = append(out, a)
	}
	require.NoError(l.t, rows.Err())
	return out
}

// refused bấm Thử lại phải bị từ chối với code và reason, không đổi dòng tiến độ, và để lại đúng một dòng kiểm toán thất bại.
func (a *upgradeAgent) refused(actor *am.AdminActor, version string, code codes.Code, reason string) {
	t := a.l.t
	t.Helper()
	before := a.row(version)
	requireCommandError(t, a.retry(t.Context(), actor, version), code, reason)
	require.Equal(t, before, a.row(version))
	require.Equal(t, []commandAudit{{Action: contract.AuditUpgradeRetry, ObjectID: a.id, Outcome: "failure", Reason: reason}}, a.l.retryAudits(actor))
}

// TestRetryChangesOnlyThatMachine (06.21 mục 9.4; mục 18, ca 23; phiếu 12 tiêu chí 10): Thử lại KT-07 thì chỉ nội dung policy
// của KT-07 đổi, chỉ Agent đó được gợi ý lấy lại policy, và Agent được tải tiếp. Bấm khi phiên bản đang ngừng cũng được, kể
// cả khi lần Thử lại trước đó bấm trước lúc ngừng. Có kiểm toán.
func TestRetryChangesOnlyThatMachine(t *testing.T) {
	broker := enrollmentAlertBroker(t) // Broker riêng, nên bài này chạy tuần tự như các bài khác dựng broker.
	producer, err := kgo.NewClient(kgo.SeedBrokers(broker))
	require.NoError(t, err)
	t.Cleanup(producer.Close)
	l := startUpgradeLab(t, producer)
	l.publish("1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	list := l.agents(group, "1.0.0", 2)
	kt07, kt08 := list[0], list[1]
	kt07.fails("1.1.0")
	kt08.fails("1.1.0")
	delivery, _ := l.delivery(0)
	before, neighbour := delivery.content(kt07.id), delivery.content(kt08.id)
	require.Zero(t, before.GetRetryAtUnixMs())

	actor := commandActor("administrator", group)
	require.NoError(t, kt07.retry(t.Context(), actor, "1.1.0"))
	require.Equal(t, "waiting/-/f", kt07.row("1.1.0"), "lần lỗi cũ thôi được đếm")
	require.Equal(t, "failed/storage/t", kt08.row("1.1.0"))
	first := delivery.content(kt07.id)
	require.NotZero(t, first.GetRetryAtUnixMs())
	require.True(t, proto.Equal(neighbour, delivery.content(kt08.id)), "Máy khác không nhận gì mới")
	want := proto.CloneOf(before)
	want.RetryAtUnixMs = first.GetRetryAtUnixMs()
	require.True(t, proto.Equal(want, first), "chỉ thêm dấu Thử lại")
	require.Equal(t, []am.AgentDownlinkKind{am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED}, downlinkKinds(t, broker, kt07.id, 1))
	audits := l.retryAudits(actor)
	require.Len(t, audits, 1)
	require.JSONEq(t, fmt.Sprintf(`{"machine_id": %q, "version": "1.1.0", "reason": "storage"}`, kt07.id), audits[0].Details)
	audits[0].Details = ""
	require.Equal(t, commandAudit{Action: "agent_upgrade.retry", ObjectID: kt07.id, Outcome: "success"}, audits[0])

	// Báo cáo cũ của Agent, gửi trước khi nó thấy dấu mới, không đưa dòng về Lỗi; thấy dấu rồi thì được tải.
	kt07.send(&uplink.UpgradeStatus{Version: "1.1.0", State: saysFailed, Failure: uplink.UpgradeFailure_UPGRADE_FAILURE_STORAGE})
	require.Equal(t, "waiting/-/f", kt07.row("1.1.0"))
	again := &uplink.UpgradeStatus{Version: "1.1.0", State: saysDownloading, RetryAtUnixMs: first.GetRetryAtUnixMs()}
	require.True(t, kt07.send(again))
	require.False(t, kt08.ask("1.1.0", saysDownloading))

	// Bị ngừng sau lần Thử lại: dấu cũ hết tác dụng. Bấm nữa thì chỉ Máy đó đi.
	l.halt("1.1.0")
	require.False(t, kt07.send(again))
	require.Equal(t, contract.UpgradeBlockedHalted, kt07.shown().GetBlocked())
	require.True(t, kt07.shown().GetRetryable())
	require.NoError(t, kt07.retry(t.Context(), actor, "1.1.0"))
	require.Empty(t, kt07.shown().GetBlocked())
	require.False(t, kt07.shown().GetRetryable())
	second := delivery.content(kt07.id)
	require.Greater(t, second.GetRetryAtUnixMs(), first.GetRetryAtUnixMs())
	again.RetryAtUnixMs = second.GetRetryAtUnixMs()
	require.True(t, kt07.send(again))
	require.Equal(t, contract.UpgradeFailed, kt08.shown().GetState())
	require.Empty(t, delivery.content(kt08.id).GetVersion())

	// Đồng hồ PostgreSQL vừa lùi: dấu mới vẫn phải lớn hơn dấu cũ và lần ngừng, không thì Agent hay server bỏ qua nó.
	l.exec(`UPDATE agent_version_halt SET halted_at = now() + interval '2 hours'`)
	l.exec(`UPDATE agent_upgrade SET retry_at = now() + interval '3 hours', state = 'failed', reason = 'other', finished_at = now()`+
		`, retry_content = CASE WHEN retry_content = '' THEN '\x3001'::bytea ELSE retry_content END WHERE agent_id = $1`, kt07.id)
	require.NoError(t, kt07.retry(t.Context(), actor, "1.1.0"))
	require.Greater(t, delivery.content(kt07.id).GetRetryAtUnixMs(), time.Now().Add(179*time.Minute).UnixMilli())
	require.NoError(t, kt08.retry(t.Context(), actor, "1.1.0"))
	require.Greater(t, delivery.content(kt08.id).GetRetryAtUnixMs(), time.Now().Add(119*time.Minute).UnixMilli())
	require.Empty(t, l.errors.String())
}

// TestRetryIsRefused (06.21 mục 9.4, 13; mục 18, ca 23, 33; phiếu 12 tiêu chí 10): ai được bấm, và khi nào không có gì để thử
// lại. Máy ngoài phạm vi trả như không có, để người bấm không dò được Máy của nhóm khác.
func TestRetryIsRefused(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.1.0", "1.2.0")
	group, other := l.group("Kế toán", ""), l.group("Kho", "")
	l.saveTarget(group, toVersion("1.1.0"))
	list := l.agents(group, "1.0.0", 2)
	a, waiting := list[0], list[1]
	a.fails("1.1.0")
	waiting.open("1.0.0", nil)

	for _, role := range []string{iam.RoleSOCAnalyst, iam.RoleReadOnly} {
		a.refused(commandActor(role), "1.1.0", codes.PermissionDenied, iam.Forbidden)
		a.refused(commandActor(role, group), "1.1.0", codes.PermissionDenied, iam.Forbidden)
	}
	outside := commandActor("administrator", other)
	a.refused(outside, "1.1.0", codes.NotFound, iam.NotFound)
	missing := status.Convert(a.l.retryMissing(commandActor("administrator", other)))
	require.Equal(t, missing.Message(), status.Convert(a.retry(t.Context(), outside, "1.1.0")).Message(), "không phân biệt được với Máy không có")

	waiting.refused(commandActor("administrator"), "1.1.0", codes.FailedPrecondition, contract.UpgradeNotFailed)
	a.refused(commandActor("administrator"), "1.2.0", codes.FailedPrecondition, contract.UpgradeNotFailed)
	for _, wrong := range []string{"", "1.1", "v1.1.0", "1.1.0'; DROP TABLE agent"} {
		a.refused(commandActor("administrator"), wrong, codes.InvalidArgument, contract.InvalidRequest)
	}
	// ID bản cài sai khuôn không được vào kiểm toán.
	actor := commandActor("administrator")
	_, err := l.console.RetryUpgrade(t.Context(), &am.RetryUpgradeRequest{Actor: actor, MachineId: a.id, AgentId: "x", Version: "1.1.0"})
	requireCommandError(t, err, codes.InvalidArgument, contract.InvalidRequest)
	require.Equal(t, []commandAudit{{Action: "agent_upgrade.retry", Outcome: "failure", Reason: contract.InvalidRequest}}, l.retryAudits(actor))
	_, err = l.upgrades.RetryUpgrade(t.Context(), &am.RetryUpgradeRequest{Actor: actor, MachineId: a.id, AgentId: a.id, Version: "1.1.0"})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "Agent Gateway không được gọi")

	// Kiểm toán hỏng thì không thử lại.
	unblock := l.blockAudit()
	require.Equal(t, codes.Unavailable, status.Code(a.retry(t.Context(), commandActor("administrator"), "1.1.0")))
	require.Equal(t, "failed/storage/t", a.row("1.1.0"))
	unblock()

	// Gói bị xoá: Máy vẫn lỗi, nhưng thử lại cũng không có gì để tải.
	l.exec(`DELETE FROM package_catalog WHERE version = '1.1.0'`)
	a.refused(commandActor("administrator"), "1.1.0", codes.FailedPrecondition, contract.AgentVersionUnavailable)
	require.False(t, a.shown().GetRetryable())
	l.publish("1.1.0")
	require.True(t, a.shown().GetRetryable())
	// Đích vừa đổi trong lúc trang đang mở.
	l.saveTarget(group, toVersion("1.2.0"))
	a.refused(commandActor("administrator"), "1.1.0", codes.FailedPrecondition, contract.UpgradeNotFailed)
	l.saveTarget(group, toVersion("1.1.0"))
	// Bản cài đã kết thúc.
	l.exec(`UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1`, a.id)
	a.refused(commandActor("administrator"), "1.1.0", codes.NotFound, iam.NotFound)
}

// retryMissing bấm Thử lại trên một Máy không tồn tại. Trả lỗi của server.
func (l *upgradeLab) retryMissing(actor *am.AdminActor) error {
	_, err := l.console.RetryUpgrade(l.t.Context(), &am.RetryUpgradeRequest{Actor: actor, MachineId: uuid.NewString(), AgentId: uuid.NewString(), Version: "1.1.0"})
	return err
}

// TestRetryButtonMatchesTheServer (06.21 mục 9.4, 15): với mọi tình trạng của Máy, trang hiện nút Thử lại đúng khi bấm vào sẽ
// được nhận. Lệch một phía thì có nút bấm vào luôn bị từ chối, hoặc Máy lỗi mà không ai thử lại được.
func TestRetryButtonMatchesTheServer(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	group := l.group("Kế toán", "")
	l.publish("1.1.0")
	l.saveTarget(group, toVersion("1.1.0"))
	a := l.agents(group, "1.0.0", 1)[0]
	a.open("1.0.0", nil)
	accepted := 0
	for _, row := range []string{
		"", `'waiting', NULL, NULL, false`, `'downloading', NULL, NULL, false`, `'restarting', NULL, NULL, false`, `'held', NULL, NULL, false`,
		`'upgraded', NULL, now(), true`, `'failed', 'storage', now(), true`, `'failed', 'silent', now(), false`,
	} {
		for _, running := range []string{"1.0.0", "1.1.0", "2.0.0", "dev"} {
			for _, halted := range []bool{false, true} {
				for _, packaged := range []bool{false, true} {
					l.exec(`DELETE FROM agent_upgrade`)
					l.exec(`DELETE FROM agent_version_halt`)
					l.exec(`DELETE FROM package_catalog`)
					l.exec(`UPDATE agent SET agent_version = $1`, running)
					if row != "" {
						l.exec(`INSERT INTO agent_upgrade (agent_id, version, state, reason, finished_at, counted) VALUES ($1, '1.1.0', `+row+`)`, a.id)
					}
					if halted {
						l.halt("1.1.0")
					}
					if packaged {
						l.publish("1.1.0")
					}
					page := a.shown().GetRetryable()
					err := a.retry(t.Context(), commandActor("administrator"), "1.1.0")
					require.Equal(t, page, err == nil, "dòng %q, đang chạy %s, ngừng %v, còn gói %v: trang %v, server %v", row, running, halted, packaged, page, err)
					if err != nil {
						require.Contains(t, []string{contract.UpgradeNotFailed, contract.AgentVersionUnavailable}, rpcerr.Reason(err))
						continue
					}
					accepted++
					require.Empty(t, a.shown().GetBlocked(), "thử lại rồi thì không còn gì chặn")
					require.True(t, a.shown().GetState() == contract.UpgradeWaiting && !a.shown().GetRetryable())
				}
			}
		}
	}
	require.Equal(t, 5, accepted, "hai dòng lỗi, ngừng hay không; và dòng đang chờ khi phiên bản bị ngừng")
	require.Empty(t, l.errors.String())
}

// TestTwoRetriesAtOnceMakeOne (06.21 mục 9.4): hai người cùng bấm thì một người được nhận; người kia biết Máy không còn lỗi.
func TestTwoRetriesAtOnceMakeOne(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	for _, a := range l.agents(group, "1.0.0", 30) {
		a.fails("1.1.0")
		results := make([]error, 2)
		var wg sync.WaitGroup
		for i := range results {
			wg.Go(func() { results[i] = a.retry(t.Context(), commandActor("administrator"), "1.1.0") })
		}
		wg.Wait()
		if results[0] != nil {
			results[0], results[1] = results[1], results[0]
		}
		require.NoError(t, results[0])
		requireCommandError(t, results[1], codes.FailedPrecondition, contract.UpgradeNotFailed)
	}
	require.Equal(t, 30, l.count(`SELECT count(*) FROM audit_events WHERE action = 'agent_upgrade.retry' AND outcome = 'success'`))
}

// TestRestoredDatabaseForgetsUpgradeProgress (06.21 mục 10; phiếu 12 tiêu chí 11): sau "command restored", lần nâng cấp đang dở
// hay đã xong về Đang chờ, và không kết quả nào của bản sao còn được đếm. Máy lỗi giữ lý do nên vẫn thử lại được. Máy đã lên
// trước lúc sao lưu rồi bị hạ sau đó thì nối lại không thành Lỗi. Không song song vì đặt biến môi trường của tiến trình test.
func TestRestoredDatabaseForgetsUpgradeProgress(t *testing.T) {
	for _, choice := range []string{"keep", "cancel"} {
		t.Run(choice, func(t *testing.T) {
			l := startUpgradeLab(t, nil)
			l.publish("1.0.0", "1.1.0")
			group := l.group("Kế toán", "")
			l.saveTarget(group, toVersion("1.1.0"))
			list := l.agents(group, "1.0.0", 7)
			rows := []string{`'waiting', NULL, NULL, false`, `'downloading', NULL, NULL, false`, `'restarting', NULL, NULL, false`,
				`'upgraded', NULL, now(), true`, `'upgraded', NULL, now(), false`, `'failed', 'start_failed', now(), true`, `'held', NULL, NULL, false`}
			for i, row := range rows {
				l.exec(`INSERT INTO agent_upgrade (agent_id, version, state, reason, finished_at, counted) VALUES ($1, '1.1.0', `+row+`)`, list[i].id)
			}
			l.exec(`UPDATE agent_upgrade SET detail = 'thoát mã 3', retry_at = now(), retry_content = '\x3001' WHERE state = 'failed'`)

			// Lệnh chạy khi dịch vụ còn dừng.
			require.NoError(t, l.runtime.Close())
			require.Eventually(t, func() bool {
				return l.count(`SELECT count(*) FROM pg_stat_activity WHERE usename = 'agent_management_runtime' AND datname = current_database()`) == 0
			}, 10*time.Second, 20*time.Millisecond)
			t.Setenv("EDR_AGENT_MANAGEMENT_DATABASE_URL", engineDSN(t, l.name, "agent_management_runtime"))
			var out strings.Builder
			require.NoError(t, agentmanagement.Command(t.Context(), []string{"command", "restored", choice}, &out))
			require.Equal(t, restoredLockNotice+"command restored "+choice+" commands=0\n", out.String())

			for i, want := range []string{"waiting/-/f", "waiting/-/f", "waiting/-/f", "waiting/-/f", "waiting/-/f", "failed/start_failed/f", "held/-/f"} {
				require.Equal(t, want, list[i].row("1.1.0"), rows[i])
			}
			require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_upgrade WHERE detail = 'thoát mã 3' AND retry_at IS NOT NULL AND finished_at IS NOT NULL`))
			// Lệnh khoá luôn trong giao dịch của nó (06.21 mục 10.1): không còn dấu nào chưa khoá, và có kiểm toán.
			openLock := func() string {
				var id string
				require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT lock_id FROM agent_upgrade_lock WHERE released_at IS NULL`).Scan(&id))
				return id
			}
			first := openLock()
			require.Zero(t, l.count(`SELECT count(*) FROM agent_restore_mark WHERE NOT upgrades_locked`))
			require.Len(t, l.auditsOf(contract.AuditUpgradeLock), 1)

			require.NoError(t, agentmanagement.Command(t.Context(), []string{"command", "restored", choice}, &out), "chạy lại không hỏng gì")
			require.NotEqual(t, first, openLock(), "chạy lại là khoá mới, nên trang mở từ trước không mở được")
			require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_upgrade_lock`))
			require.Len(t, l.auditsOf(contract.AuditUpgradeLock), 2)
		})
	}
}

// TestRestoredMachinesAreNotBlamed (06.21 mục 10): database về lúc 1.1.0 còn là đích và Máy đã lên; sau lúc sao lưu Máy bị hạ
// về 1.0.0. Có chạy "command restored" thì Máy nối lại là Đang chờ, còn Máy vẫn chạy 1.1.0 thì Đã lên mà không đếm.
func TestRestoredMachinesAreNotBlamed(t *testing.T) {
	l := startUpgradeLab(t, nil)
	l.publish("1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	list := l.agents(group, "1.0.0", 2)
	for _, a := range list {
		a.open("1.0.0", nil)
		require.True(t, a.ask("1.1.0", saysRestarting))
		a.open("1.1.0", nil)
	}
	t.Setenv("EDR_AGENT_MANAGEMENT_DATABASE_URL", engineDSN(t, l.name, "agent_management_runtime"))
	// Lệnh đòi không còn kết nối nào của dịch vụ. Hai tiến trình của lab nối lại được ngay sau đó.
	l.runtime.SetMaxIdleConns(0)
	var out strings.Builder
	require.Eventually(t, func() bool {
		return agentmanagement.Command(t.Context(), []string{"command", "restored", "keep"}, &out) == nil
	}, 10*time.Second, 50*time.Millisecond)

	lowered, still := list[0], list[1]
	lowered.open("1.0.0", nil)
	require.Equal(t, "waiting/-/f", lowered.row("1.1.0"))
	require.Equal(t, contract.UpgradeWaiting, lowered.shown().GetState())
	still.open("1.1.0", nil)
	require.Equal(t, "upgraded/-/f", still.row("1.1.0"))
	require.Equal(t, contract.UpgradeOnTarget, still.shown().GetState())
	require.EqualValues(t, 2, l.counted("upgraded"), "chỉ hai lần lên thật trước lúc sao lưu")
	require.Empty(t, l.errors.String())
}
