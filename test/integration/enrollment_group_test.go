package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
)

// Hai việc của ticket 21 và 22 ở đường đăng ký: nhóm bị xoá đúng lúc có Máy hay token đang vào (LLD 9.3 mục 20.2), và
// Máy chuyển nhóm khi đang chờ duyệt cài lại (mục 22.4).

// groupToken cấp một token max lượt, hạn 1 giờ, vào group như Administrator bấm Tạo token.
func groupToken(t *testing.T, admin am.AgentAdministrationServiceClient, group string, uses int32) *am.CreateEnrollmentTokenResponse {
	t.Helper()
	out, err := admin.CreateEnrollmentToken(t.Context(), &am.CreateEnrollmentTokenRequest{
		Actor: commandActor("administrator"), GroupId: group, ExpiresAt: timestamppb.New(time.Now().Add(time.Hour)), MaxUses: uses,
	})
	require.NoError(t, err)
	return out
}

// reinstallation là một Máy có Agent hiện hành ở nhóm machineGroup và một bản cài mới đang chờ duyệt vào nhóm incoming.
type reinstallation struct {
	machineGroup, incoming string
	previous               string                // Agent hiện hành sẽ bị thay.
	token                  *am.EnrollmentToken   // Token của bản cài mới, một lượt.
	secret                 string                // Bí mật của token đó.
	enroll                 *enroll.EnrollRequest // Yêu cầu của bản cài mới, để hỏi lại sau quyết định.
	request                *am.EnrollmentRequest // Hồ sơ như Administrator toàn quyền thấy.
}

// waitingReinstallation dựng một hồ sơ chờ duyệt qua cổng Agent thật, với hai nhóm riêng.
func waitingReinstallation(t *testing.T, l *lab, admin am.AgentAdministrationServiceClient) reinstallation {
	t.Helper()
	r := reinstallation{machineGroup: machineMoveGroup(t), incoming: machineMoveGroup(t)}
	guid := uuid.NewString()
	old, err := l.enrollRaw(t, pendingEnrollInput(t, groupToken(t, admin, r.machineGroup, 1).GetEnrollmentToken(), guid))
	require.NoError(t, err)
	r.previous = old.GetAgentId()
	issued := groupToken(t, admin, r.incoming, 1)
	r.token, r.secret = issued.GetToken(), issued.GetEnrollmentToken()
	r.enroll = pendingEnrollInput(t, r.secret, guid)
	_, err = l.enrollRaw(t, r.enroll)
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
	items := listApprovalRequests(t, admin, commandActor("administrator", r.machineGroup, r.incoming), r.previous)
	require.Len(t, items, 1)
	r.request = items[0]
	return r
}

// move chuyển Máy của r sang nhóm to như Administrator bấm Chuyển nhóm.
func (r reinstallation) move(t *testing.T, l *lab, to string) {
	t.Helper()
	out, err := agentPolicyClient(t, l).MoveMachines(t.Context(), machineMoveRequest(commandActor("administrator"), to, r.machineGroup, r.previous))
	require.NoError(t, err)
	require.Equal(t, []string{"moved"}, machineMoveResults(out))
}

// TestApprovalFollowsMovedMachine: Máy chuyển nhóm khi đang chờ duyệt cài lại. Người chỉ có nhóm mới thấy, duyệt được
// yêu cầu; lần duyệt đầu báo Máy vừa chuyển, lần sau thành công. Người chỉ có nhóm cũ không còn thấy gì. Không câu trả
// lời nào nhắc tới nhóm cũ.
func TestApprovalFollowsMovedMachine(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	admin, _ := pendingAdmin(t, l)
	r := waitingReinstallation(t, l, admin)
	require.Equal(t, r.machineGroup, r.request.GetPrevious().GetGroup().GetGroupId())
	to := machineMoveGroup(t)
	r.move(t, l, to)

	before := commandActor("administrator", r.machineGroup, r.incoming)
	require.Empty(t, listApprovalRequests(t, admin, before, r.previous))
	_, err := admin.GetEnrollmentRequest(t.Context(), &am.GetEnrollmentRequestRequest{Actor: before, RequestId: r.request.GetRequestId()})
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")
	_, err = admin.ApproveEnrollmentRequest(t.Context(), approvalRequest(before, r.request))
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")
	_, err = admin.RejectEnrollmentRequest(t.Context(), &am.RejectEnrollmentRequestRequest{Actor: before, RequestId: r.request.GetRequestId(), ExpectedAgentId: r.previous})
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")

	// requireNewGroup kiểm hồ sơ chỉ nói tới nhóm hiện tại của Máy.
	requireNewGroup := func(item *am.EnrollmentRequest) {
		t.Helper()
		require.Equal(t, to, item.GetPrevious().GetGroup().GetGroupId())
		require.Equal(t, "nhom-"+to, item.GetPrevious().GetGroup().GetName())
		require.Equal(t, r.incoming, item.GetIncoming().GetGroup().GetGroupId())
		require.NotContains(t, protojson.Format(item), r.machineGroup, "cả ID lẫn tên nhóm cũ")
	}
	after := commandActor("administrator", to, r.incoming)
	items := listApprovalRequests(t, admin, after, r.previous)
	require.Len(t, items, 1)
	requireNewGroup(items[0])

	_, err = admin.ApproveEnrollmentRequest(t.Context(), approvalRequest(after, items[0]))
	requireCommandError(t, err, codes.FailedPrecondition, "APPROVAL_GROUP_CHANGED")
	detail, err := admin.GetEnrollmentRequest(t.Context(), &am.GetEnrollmentRequestRequest{Actor: after, RequestId: r.request.GetRequestId()})
	require.NoError(t, err)
	require.Equal(t, "pending", detail.GetRequest().GetStatus())
	requireNewGroup(detail.GetRequest())
	require.Zero(t, l.tokenUses(t, r.secret))
	require.Equal(t, 1, agentsInGroup(t, to), "Agent cũ vẫn hiện hành")

	approved, err := admin.ApproveEnrollmentRequest(t.Context(), approvalRequest(after, detail.GetRequest()))
	require.NoError(t, err)
	require.Equal(t, "approved", approved.GetRequest().GetStatus())
	requireNewGroup(approved.GetRequest())
	issued, err := l.enrollRaw(t, r.enroll)
	require.NoError(t, err)
	require.Equal(t, approved.GetRequest().GetIssuedAgentId(), issued.GetAgentId())
	require.Equal(t, 1, agentsInGroup(t, r.incoming))
}

// TestRejectionFollowsMovedMachine: từ chối không so nhóm nữa, nên người chỉ có nhóm mới từ chối được ngay lần đầu.
func TestRejectionFollowsMovedMachine(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	admin, _ := pendingAdmin(t, l)
	r := waitingReinstallation(t, l, admin)
	to := machineMoveGroup(t)
	r.move(t, l, to)

	rejected, err := admin.RejectEnrollmentRequest(t.Context(), &am.RejectEnrollmentRequestRequest{
		Actor: commandActor("administrator", to, r.incoming), RequestId: r.request.GetRequestId(), ExpectedAgentId: r.previous,
	})
	require.NoError(t, err)
	require.Equal(t, "rejected", rejected.GetRequest().GetStatus())
	require.NotContains(t, protojson.Format(rejected.GetRequest()), r.machineGroup)
	_, err = l.enrollRaw(t, r.enroll)
	wantEnrollError(t, err, codes.PermissionDenied, "APPROVAL_REJECTED")
	require.Equal(t, 1, agentsInGroup(t, to))
}

// TestApprovalClosesDeadTokenDespiteMove: Máy đã chuyển nhóm mà token cũng hết dùng được thì báo thẳng token. Bảo người
// duyệt "kiểm lại rồi duyệt" là vô ích vì lần sau cũng không duyệt được.
func TestApprovalClosesDeadTokenDespiteMove(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	admin, actor := pendingAdmin(t, l)
	r := waitingReinstallation(t, l, admin)
	r.move(t, l, machineMoveGroup(t))
	_, err := admin.RevokeEnrollmentToken(t.Context(), &am.RevokeEnrollmentTokenRequest{Actor: actor, TokenId: r.token.GetTokenId()})
	require.NoError(t, err)
	_, err = admin.ApproveEnrollmentRequest(t.Context(), approvalRequest(actor, r.request))
	requireCommandError(t, err, codes.FailedPrecondition, "TOKEN_INVALID")
}

// TestApprovalRacesMove: chuyển Máy và duyệt cài lại chạy cùng lúc. Chuyển tới trước thì lần duyệt đang chờ khoá thấy
// nhóm mới, và người không có nhóm mới bị từ chối. Duyệt tới trước thì bản cài cũ đã kết thúc nên không chuyển được.
func TestApprovalRacesMove(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	admin, _ := pendingAdmin(t, l)
	api := agentPolicyClient(t, l)
	const lockAgent = `SELECT 1 FROM agent WHERE agent_id = $1 FOR UPDATE`
	for _, tc := range []struct {
		name      string
		moveFirst bool
		limited   bool // Người duyệt chỉ có nhóm cũ và nhóm của token.
		code      codes.Code
		reason    string
		moved     string
	}{
		{"chuyển trước", true, false, codes.FailedPrecondition, "APPROVAL_GROUP_CHANGED", "moved"},
		{"chuyển trước, người duyệt chỉ có nhóm cũ", true, true, codes.PermissionDenied, "FORBIDDEN", "moved"},
		{"duyệt trước", false, true, codes.OK, "", "ended"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, to := waitingReinstallation(t, l, admin), machineMoveGroup(t)
			approver := commandActor("administrator")
			if tc.limited {
				approver = commandActor("administrator", r.machineGroup, r.incoming)
			}
			var (
				moved              *am.MoveMachinesResponse
				moveErr, approvErr error
			)
			move := func() {
				moved, moveErr = api.MoveMachines(t.Context(), machineMoveRequest(commandActor("administrator"), to, r.machineGroup, r.previous))
			}
			approve := func() {
				_, approvErr = admin.ApproveEnrollmentRequest(t.Context(), approvalRequest(approver, r.request))
			}
			if tc.moveFirst {
				inOrder(t, lockAgent, r.previous, move, approve)
			} else {
				inOrder(t, lockAgent, r.previous, approve, move)
			}
			require.NoError(t, moveErr)
			require.Equal(t, []string{tc.moved}, machineMoveResults(moved))
			requireCommandError(t, approvErr, tc.code, tc.reason)
		})
	}
}

// errGroupInUse báo nhóm chưa trống nên không xoá được.
var errGroupInUse = errors.New("nhóm còn Máy hoặc token")

// deleteGroupLikeServer xoá nhóm group đúng các câu của LLD 9.3 mục 22.3, trong một giao dịch. Bỏ khoá nhóm gốc: khoá
// đó chỉ xếp hàng các lần sửa cây với nhau, còn giữ nó ở đây làm mọi bài tạo nhóm chạy song song phải chờ.
//
// Token chỉ chặn xoá khi còn hiệu lực. expiring khác rỗng thì trước khi đếm, chờ token đó hết hạn: đúng khe hở của mục
// 20.2, token còn hạn lúc bên kia bắt đầu mà hết hạn lúc bên xoá đếm.
//
// Trả errGroupInUse khi nhóm chưa trống, và khi đó không đổi gì.
func deleteGroupLikeServer(ctx context.Context, group, expiring string) error {
	tx, err := managementOwnerDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var revision int
	if err := tx.QueryRowContext(ctx, `SELECT revision FROM agent_group WHERE group_id = $1 AND deleted_at IS NULL FOR UPDATE`, group).Scan(&revision); err != nil {
		return err
	}
	for live := expiring != ""; live; {
		if err := tx.QueryRowContext(ctx, `
			SELECT expires_at > clock_timestamp() FROM enrollment_token CROSS JOIN pg_sleep(0.01) WHERE token_id = $1`, expiring).Scan(&live); err != nil {
			return err
		}
	}
	var machines, tokens int
	if err := tx.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM agent WHERE group_id = $1 AND lifecycle IN ('active', 'lost')),
		       (SELECT count(*) FROM enrollment_token WHERE group_id = $1 AND revoked_at IS NULL
		          AND used_count < max_uses AND expires_at > statement_timestamp())`, group).Scan(&machines, &tokens); err != nil {
		return err
	}
	if machines+tokens > 0 {
		return errGroupInUse
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_group SET deleted_at = statement_timestamp() WHERE group_id = $1`, group); err != nil {
		return err
	}
	return tx.Commit()
}

// TestDeletedGroupTakesNothingIn: xoá nhóm chạy cùng lúc với đăng ký, duyệt cài lại, cấp token và chuyển Máy, theo cả
// hai thứ tự. Bên vào nhóm tới trước thì nhóm không xoá được; bên xoá tới trước thì bên kia bị từ chối. Không lúc nào
// có Máy hay token còn hiệu lực trong nhóm đã xoá (LLD 9.3 mục 20.2).
//
// Thứ tự do hàng chờ khoá của PostgreSQL quyết định: một giao dịch giữ sẵn dòng nhóm, bên thứ hai chỉ bắt đầu khi bên
// thứ nhất đã xếp hàng.
func TestDeletedGroupTakesNothingIn(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	api := agentPolicyClient(t, l.lab)
	const lockGroup = `SELECT 1 FROM agent_group WHERE group_id = $1 FOR UPDATE`

	// entry là một lần đưa Máy hoặc token vào nhóm group.
	type entry struct {
		group   string
		tokenID string       // Token đăng ký đã có của nhóm; rỗng khi việc này không dùng token.
		run     func() error // Gọi RPC thật.
		refused func(error)  // Kiểm lỗi khi nhóm đã bị xoá trước.
	}
	for _, tc := range []struct {
		name    string
		prepare func(t *testing.T) entry
	}{
		{"đăng ký", func(t *testing.T) entry {
			group := machineMoveGroup(t)
			token := groupToken(t, l.admin, group, 1)
			in := pendingEnrollInput(t, token.GetEnrollmentToken(), uuid.NewString())
			return entry{group: group, tokenID: token.GetToken().GetTokenId(),
				run: func() error { _, err := l.enrollRaw(t, in); return err },
				refused: func(err error) {
					wantEnrollError(t, err, codes.PermissionDenied, "TOKEN_INVALID")
					require.Zero(t, l.tokenUses(t, token.GetEnrollmentToken()))
				}}
		}},
		{"duyệt cài lại", func(t *testing.T) entry {
			r := waitingReinstallation(t, l.lab, l.admin)
			return entry{group: r.incoming, tokenID: r.token.GetTokenId(),
				run: func() error {
					_, err := l.admin.ApproveEnrollmentRequest(t.Context(), approvalRequest(commandActor("administrator"), r.request))
					return err
				},
				refused: func(err error) {
					requireCommandError(t, err, codes.FailedPrecondition, "TOKEN_INVALID")
					state, err := l.admin.GetEnrollmentRequest(t.Context(), &am.GetEnrollmentRequestRequest{Actor: commandActor("administrator"), RequestId: r.request.GetRequestId()})
					require.NoError(t, err)
					require.Equal(t, []string{"token_unusable", "TOKEN_INVALID"}, []string{state.GetRequest().GetStatus(), state.GetRequest().GetTokenFailureReason()})
					require.Equal(t, 1, agentsInGroup(t, r.machineGroup), "Agent cũ vẫn hiện hành")
				}}
		}},
		{"cấp token", func(t *testing.T) entry {
			group := machineMoveGroup(t)
			return entry{group: group,
				run: func() error {
					_, err := l.admin.CreateEnrollmentToken(t.Context(), &am.CreateEnrollmentTokenRequest{
						Actor: commandActor("administrator"), GroupId: group, ExpiresAt: timestamppb.New(time.Now().Add(time.Hour)), MaxUses: 1,
					})
					return err
				},
				refused: func(err error) { requireCommandError(t, err, codes.NotFound, "NOT_FOUND") }}
		}},
		{"chuyển Máy", func(t *testing.T) entry {
			ids, from := l.scanAgents(t, 2)
			group := machineMoveGroup(t)
			return entry{group: group,
				run: func() error {
					_, err := api.MoveMachines(t.Context(), machineMoveRequest(commandActor("administrator"), group, from, ids...))
					return err
				},
				refused: func(err error) {
					requireCommandError(t, err, codes.NotFound, "NOT_FOUND")
					require.Equal(t, 2, agentsInGroup(t, from))
				}}
		}},
	} {
		t.Run(tc.name+" tới trước", func(t *testing.T) {
			e := tc.prepare(t)
			var enterErr, deleteErr error
			inOrder(t, lockGroup, e.group, func() { enterErr = e.run() }, func() { deleteErr = deleteGroupLikeServer(t.Context(), e.group, "") })
			require.NoError(t, enterErr)
			require.ErrorIs(t, deleteErr, errGroupInUse)
		})
		t.Run(tc.name+" tới sau", func(t *testing.T) {
			e := tc.prepare(t)
			if e.tokenID != "" {
				_, err := managementOwnerDB.ExecContext(t.Context(), `UPDATE enrollment_token SET expires_at = clock_timestamp() + interval '1 second' WHERE token_id = $1`, e.tokenID)
				require.NoError(t, err)
			}
			var enterErr, deleteErr error
			inOrder(t, lockGroup, e.group, func() { deleteErr = deleteGroupLikeServer(t.Context(), e.group, e.tokenID) }, func() { enterErr = e.run() })
			require.NoError(t, deleteErr)
			e.refused(enterErr)
			require.Zero(t, agentsInGroup(t, e.group))
			require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM enrollment_token WHERE group_id = $1 AND expires_at > now()`, e.group))
		})
	}
}

// TestDeletedGroupNameIssuesNoToken: CLI tra nhóm theo tên trong các nhóm đang dùng, và nhóm đã xoá không cấp được
// token kể cả khi gửi thẳng ID.
func TestDeletedGroupNameIssuesNoToken(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	admin, actor := pendingAdmin(t, l)
	group := machineMoveGroup(t)
	require.NoError(t, deleteGroupLikeServer(t.Context(), group, ""))
	_, err := admin.CreateEnrollmentToken(t.Context(), &am.CreateEnrollmentTokenRequest{
		Actor: actor, GroupId: group, ExpiresAt: timestamppb.New(time.Now().Add(time.Hour)), MaxUses: 1,
	})
	requireCommandError(t, err, codes.NotFound, "NOT_FOUND")
	_, err = agentmanagement.CreateToken(t.Context(), sharedDB, agentmanagement.TokenSpec{Group: "nhom-" + group, MaxUses: 1, TTL: time.Hour, CreatedBy: "test"})
	requireCommandError(t, err, codes.NotFound, "NOT_FOUND")
}
