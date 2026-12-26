package integration

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Ngoại lệ tệp sống theo kết quả lệnh khôi phục và theo người dùng (LLD 9.4 mục 6.3).

// restoreResult dựng ảnh chụp kết quả của một lệnh khôi phục.
func restoreResult(commandID string, state uplink.CommandState, reason uplink.CommandResultReason) *uplink.CommandResultItemV1 {
	return &uplink.CommandResultItemV1{
		CommandId: commandID, State: state, Reason: reason,
		StartedAtUnixMs: time.Now().Add(-time.Minute).UnixMilli(), FinishedAtUnixMs: time.Now().UnixMilli(),
	}
}

const (
	stateSucceeded = uplink.CommandState_COMMAND_STATE_SUCCEEDED
	stateFailed    = uplink.CommandState_COMMAND_STATE_FAILED
	reasonStorage  = uplink.CommandResultReason_COMMAND_RESULT_REASON_STORAGE
)

// TestQuarantineExceptionFollowsCommand: ngoại lệ đúng bảng ở LLD 9.4 mục 6.3 với từng trạng thái của lệnh, và với kết quả tới
// muộn sau khi server đã kết luận.
func TestQuarantineExceptionFollowsCommand(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	bus := startResultBus(t)
	bus.startResults(t, sharedDB, slog.New(slog.DiscardHandler))
	for _, tc := range []struct {
		state string
		kept  bool // Ngoại lệ còn sau vòng quét.
	}{
		{"pending", true}, {"sent", true}, {"received", true}, {"running", true}, {"succeeded", true}, {"unknown", true},
		{"failed", false}, {"interrupted", false}, {"expired", false}, {"cancelled", false},
	} {
		t.Run(tc.state, func(t *testing.T) {
			ids, _ := l.restoreAgents(t, 1)
			agentID, sum := ids[0], contentHash("tệp "+tc.state)
			hold(t, agentID, "q-1", sum)
			commandID := l.restore(t, agentID, "q-1")
			finishCommand(t, commandID, tc.state)
			if tc.kept {
				l.settle(t, agentID, hex.EncodeToString(sum))
			} else {
				require.Empty(t, l.exceptions(t, agentID), "trang coi là không còn trước khi vòng quét tới")
				l.settle(t, agentID)
			}
			if slices.Contains([]string{"succeeded", "failed", "interrupted"}, tc.state) {
				return // Đã có kết quả thật: mọi tin sau không đổi gì.
			}
			// Kết quả thật tới sau, dù server đã kết luận Hết hạn, Đã huỷ hay Không rõ kết quả.
			bus.send(t, resultOf(agentID, restoreResult(commandID, stateSucceeded, 0)))
			l.waitState(t, commandID, "succeeded")
			l.settle(t, agentID, hex.EncodeToString(sum))
		})
	}

	t.Run("Không rõ kết quả rồi Agent báo Lỗi", func(t *testing.T) {
		ids, _ := l.restoreAgents(t, 1)
		hold(t, ids[0], "q-1", contentHash("x"))
		commandID := l.restore(t, ids[0], "q-1")
		finishCommand(t, commandID, "unknown")
		bus.send(t, resultOf(ids[0], restoreResult(commandID, stateFailed, reasonStorage)))
		require.Equal(t, "storage", l.waitState(t, commandID, "failed").GetReason())
		l.settle(t, ids[0])
	})

	t.Run("chuyển Máy sang nhóm khác thì ngoại lệ đi theo", func(t *testing.T) {
		ids, group := l.restoreAgents(t, 1)
		sum := contentHash("đi theo Máy")
		hold(t, ids[0], "q-1", sum)
		finishCommand(t, l.restore(t, ids[0], "q-1"), "succeeded")
		moved, err := agentPolicyClient(t, l.lab).MoveMachines(t.Context(),
			machineMoveRequest(commandActor("administrator"), machineMoveGroup(t), group, ids[0]))
		require.NoError(t, err)
		require.Equal(t, []string{"moved"}, machineMoveResults(moved))
		l.settle(t, ids[0], hex.EncodeToString(sum))
	})

	t.Run("hai tệp cùng nội dung, một Xong một Lỗi", func(t *testing.T) {
		ids, _ := l.restoreAgents(t, 1)
		sum := contentHash("cùng nội dung")
		hold(t, ids[0], "q-1", sum)
		hold(t, ids[0], "q-2", sum)
		first, second := l.restore(t, ids[0], "q-1"), l.restore(t, ids[0], "q-2")
		finishCommand(t, first, "succeeded")
		finishCommand(t, second, "failed")
		l.settle(t, ids[0], hex.EncodeToString(sum))
		require.Eventually(t, func() bool { // Vòng quét của bài khác có thể đang giữ khoá bản cài.
			require.NoError(t, l.sweeper.Sweep(t.Context()))
			return countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_file_exception WHERE command_id = $1 AND removed_reason = 'restore_not_done'`, second) == 1
		}, 10*time.Second, 20*time.Millisecond)
	})

	t.Run("lần trước Không rõ kết quả, lần sau Lỗi, lần trước về Xong sau 40 ngày", func(t *testing.T) {
		ids, _ := l.restoreAgents(t, 1)
		sum := contentHash("y")
		hold(t, ids[0], "q-1", sum)
		first := l.restore(t, ids[0], "q-1")
		finishCommand(t, first, "unknown")
		second := l.restore(t, ids[0], "q-1")
		require.Equal(t, []string{hex.EncodeToString(sum)}, allowed(t, ids[0]))
		finishCommand(t, second, "failed")
		l.settle(t, ids[0])
		execOwner(t, `UPDATE agent_command SET created_at = created_at - interval '40 days', ended_at = now() - interval '40 days' WHERE command_id = $1`, first)
		bus.send(t, resultOf(ids[0], restoreResult(first, stateSucceeded, 0)))
		l.waitState(t, first, "succeeded")
		l.settle(t, ids[0], hex.EncodeToString(sum))
	})
}

// TestQuarantineRemoveException: gỡ có hiệu lực ngay dù còn lệnh của mã đó; lệnh Chờ gửi bị huỷ kèm kiểm toán; lệnh Agent đã nhận về
// Xong muộn không bật lại ngoại lệ (LLD 9.4 mục 6.3).
func TestQuarantineRemoveException(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	bus := startResultBus(t)
	bus.startResults(t, sharedDB, slog.New(slog.DiscardHandler))
	for _, state := range []string{"pending", "sent", "running", "succeeded", "unknown"} {
		t.Run(state, func(t *testing.T) {
			ids, _ := l.restoreAgents(t, 1)
			agentID, sum := ids[0], contentHash("xấu")
			hold(t, agentID, "q-1", sum)
			commandID := l.restore(t, agentID, "q-1")
			finishCommand(t, commandID, state)
			actor := commandActor("soc_analyst")
			require.NoError(t, l.remove(t, actor, agentID, sum))
			require.Empty(t, allowed(t, agentID))
			require.Empty(t, l.exceptions(t, agentID))

			audits := quarantineAudits(t, actor)
			cancelled := 0
			command := l.command(t, commandID)
			if state == "pending" {
				cancelled = 1
				require.Equal(t, []string{"cancelled", "user", "lan"}, []string{command.GetState(), command.GetCancelReason(), command.GetCancelledByName()})
				require.Len(t, audits, 2)
				require.Equal(t, []string{"agent_command.cancel", "agent_command", commandID, "success"},
					[]string{audits[1].Action, audits[1].Object, audits[1].ObjectID, audits[1].Outcome})
			} else {
				require.Equal(t, state, command.GetState())
				require.Len(t, audits, 1)
			}
			require.Equal(t, []string{"file_exception.remove", "file_exception", hex.EncodeToString(sum), "success"},
				[]string{audits[0].Action, audits[0].Object, audits[0].ObjectID, audits[0].Outcome})
			require.JSONEq(t, fmt.Sprintf(`{"agent_id":%q,"file_name":"q-1.dll","cancelled_commands":%d}`, agentID, cancelled), audits[0].Details)

			// Gỡ lần nữa: không còn gì để gỡ.
			requireCommandError(t, l.remove(t, actor, agentID, sum), codes.NotFound, "NOT_FOUND")
			// Agent đã kịp trả tệp và báo muộn.
			bus.send(t, resultOf(agentID, restoreResult(commandID, stateSucceeded, 0)))
			l.waitState(t, commandID, "succeeded")
			l.settle(t, agentID)
		})
	}

	// Vòng quét đã gỡ ngoại lệ của lệnh hỏng, rồi người dùng cấm đúng mã đó qua một tệp khác: kết quả muộn của lệnh hỏng không
	// được bật lại.
	ids, _ := l.restoreAgents(t, 1)
	sum := contentHash("xấu")
	hold(t, ids[0], "q-1", sum)
	hold(t, ids[0], "q-2", sum)
	first := l.restore(t, ids[0], "q-1")
	finishCommand(t, first, "expired")
	l.settle(t, ids[0])
	l.restore(t, ids[0], "q-2")
	require.NoError(t, l.remove(t, commandActor("administrator"), ids[0], sum))
	bus.send(t, resultOf(ids[0], restoreResult(first, stateSucceeded, 0)))
	l.waitState(t, first, "succeeded")
	l.settle(t, ids[0])
}

// TestQuarantineRevocationEndsRestores: ba nơi thu hồi chứng chỉ kết thúc cả lệnh khôi phục, và ngoại lệ theo sau (LLD 9.3 mục 5.4).
func TestQuarantineRevocationEndsRestores(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	for name, revoke := range map[string]func(*testing.T, string){
		"khẩn cấp": func(t *testing.T, agentID string) { l.revokeEmergency(t, commandActor("administrator"), agentID) },
		"CLI":      func(t *testing.T, agentID string) { l.revoke(t, agentID) },
	} {
		t.Run(name, func(t *testing.T) {
			ids, _ := l.restoreAgents(t, 1)
			for _, item := range []string{"cho", "chay"} {
				hold(t, ids[0], item, contentHash(item))
			}
			pending, running := l.restore(t, ids[0], "cho"), l.restore(t, ids[0], "chay")
			finishCommand(t, running, "running")
			revoke(t, ids[0])
			l.requireEnded(t, pending, "pending", "certificate_revoked")
			l.requireEnded(t, running, "running", "certificate_revoked")
			l.settle(t, ids[0], hex.EncodeToString(contentHash("chay"))) // Không rõ kết quả thì giữ (Đ7).
		})
	}

	// Nơi thứ ba: duyệt cài lại Agent. Bản cài mới của cùng Máy bắt đầu không có ngoại lệ nào (Q28).
	t.Run("duyệt cài lại", func(t *testing.T) {
		client, actor := pendingAdmin(t, l.lab)
		token, guid := l.createToken(t, 2), uuid.NewString()
		old, err := l.enrollRaw(t, pendingEnrollInput(t, token, guid))
		require.NoError(t, err)
		oldID := old.GetAgentId()
		declareRestore(t, oldID)
		hold(t, oldID, "xong", contentHash("xong"))
		hold(t, oldID, "cho", contentHash("cho"))
		finishCommand(t, l.restore(t, oldID, "xong"), "succeeded")
		pending := l.restore(t, oldID, "cho")
		_, err = l.enrollRaw(t, pendingEnrollInput(t, token, guid))
		wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
		requests := listApprovalRequests(t, client, actor, oldID)
		require.Len(t, requests, 1)
		_, err = client.ApproveEnrollmentRequest(t.Context(), approvalRequest(actor, requests[0]))
		require.NoError(t, err)
		l.requireEnded(t, pending, "pending", "agent_replaced")
		l.settle(t, oldID, hex.EncodeToString(contentHash("xong")))
		var newID string
		require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT replaced_by FROM agent WHERE agent_id = $1`, oldID).Scan(&newID))
		require.Empty(t, l.exceptions(t, newID))
		require.Empty(t, allowed(t, newID))
		require.Empty(t, l.itemIDs(t, newID), "khu cách ly của bản cài mới chờ bản kê của chính nó")
	})
}

// TestQuarantineRacesResolveInOrder: khôi phục đua với khôi phục, với gỡ, với thu hồi đều chạy lần lượt trên khoá bản cài; đua với huỷ thì
// chạy trên khoá của lệnh. Mỗi cặp thử cả hai thứ tự.
func TestQuarantineRacesResolveInOrder(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	const lockAgent = `SELECT 1 FROM agent WHERE agent_id = $1 FOR UPDATE`
	sum := contentHash("đua")
	prepare := func() string {
		ids, _ := l.restoreAgents(t, 1)
		hold(t, ids[0], "q-1", sum)
		return ids[0]
	}
	request := func(agentID string, out **am.RestoreQuarantineItemResponse, err *error) func() {
		return func() {
			*out, *err = l.files.RestoreQuarantineItem(t.Context(), restoreRequest(commandActor("administrator"), agentID, "q-1"))
		}
	}
	erase := func(agentID string, err *error) func() {
		return func() { *err = l.remove(t, commandActor("administrator"), agentID, sum) }
	}
	revoke := func(agentID string, err *error) func() {
		return func() {
			_, *err = agentmanagement.RevokeCertificates(t.Context(), sharedDB, agentmanagement.RevokeSpec{AgentID: uuid.MustParse(agentID), RequestedBy: "cli:0"})
		}
	}
	var (
		first, second *am.RestoreQuarantineItemResponse
		err1, err2    error
	)

	agentID := prepare()
	inOrder(t, lockAgent, agentID, request(agentID, &first, &err1), request(agentID, &second, &err2))
	require.NoError(t, err1)
	require.NoError(t, err2)
	require.Equal(t, first.GetCommandId(), second.GetCommandId())
	require.Equal(t, []bool{false, true}, []bool{first.GetExisting(), second.GetExisting()})
	require.Equal(t, 1, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_command WHERE agent_id = $1`, agentID))

	// Khôi phục trước, gỡ sau: gỡ huỷ luôn lệnh. Gỡ trước, khôi phục sau: khôi phục tạo lại.
	agentID = prepare()
	inOrder(t, lockAgent, agentID, request(agentID, &first, &err1), erase(agentID, &err2))
	require.NoError(t, err1)
	require.NoError(t, err2)
	require.Equal(t, "cancelled", l.command(t, first.GetCommandId()).GetState())
	require.Empty(t, allowed(t, agentID))
	agentID = prepare()
	old := l.restore(t, agentID, "q-1")
	inOrder(t, lockAgent, agentID, erase(agentID, &err2), request(agentID, &first, &err1))
	require.NoError(t, err1)
	require.NoError(t, err2)
	require.Equal(t, "cancelled", l.command(t, old).GetState())
	require.NotEqual(t, old, first.GetCommandId())
	require.Equal(t, []string{hex.EncodeToString(sum)}, allowed(t, agentID))

	agentID = prepare()
	inOrder(t, lockAgent, agentID, request(agentID, &first, &err1), revoke(agentID, &err2))
	require.NoError(t, err1)
	require.NoError(t, err2)
	l.requireEnded(t, first.GetCommandId(), "pending", "certificate_revoked")
	l.settle(t, agentID)
	agentID = prepare()
	inOrder(t, lockAgent, agentID, revoke(agentID, &err2), request(agentID, &first, &err1))
	require.NoError(t, err2)
	requireCommandError(t, err1, codes.FailedPrecondition, "AGENT_ENDED")
	require.Empty(t, allowed(t, agentID))

	// Huỷ đua với gỡ: cả hai muốn lệnh không chạy, bên nào trước cũng ra Đã huỷ và không còn ngoại lệ.
	const lockCommand = `SELECT 1 FROM agent_command WHERE command_id = $1 FOR UPDATE`
	for _, cancelFirst := range []bool{true, false} {
		agentID = prepare()
		commandID := l.restore(t, agentID, "q-1")
		cancel := func() { _, err1 = l.cancel(t, commandActor("administrator"), commandID) }
		pair := []func(){cancel, erase(agentID, &err2)}
		if !cancelFirst {
			slices.Reverse(pair)
		}
		inOrder(t, lockCommand, commandID, pair[0], pair[1])
		require.NoError(t, err1)
		require.NoError(t, err2)
		require.Equal(t, "cancelled", l.command(t, commandID).GetState())
		require.Empty(t, allowed(t, agentID))
	}
}

// TestQuarantineStorm: nhiều người khôi phục, gỡ, huỷ cùng lúc với kết quả của Agent, thu hồi và vòng quét. Không deadlock; trong
// mọi ảnh chụp, danh sách gửi Agent khớp bảng ngoại lệ, không có lệnh Chờ gửi nào mà ngoại lệ đã gỡ, và mỗi mục có nhiều nhất một
// lệnh mở. Hết việc thì mọi ngoại lệ đúng bảng ở LLD 9.4 mục 6.3.
func TestQuarantineStorm(t *testing.T) {
	t.Parallel()
	const agents, items, workers = 3, 4, 8
	l := startQuarantineLab(t)
	ids, _ := l.restoreAgents(t, agents)
	doomed, _ := l.restoreAgents(t, 1) // Bị thu hồi giữa chừng.
	all := append(slices.Clone(ids), doomed...)
	sums := [][]byte{contentHash("nội dung 0"), contentHash("nội dung 1"), contentHash("nội dung 2")}
	for _, agentID := range all {
		for i := range items {
			hold(t, agentID, fmt.Sprintf("q-%d", i), sums[i%len(sums)]) // q-0 và q-3 cùng nội dung.
		}
	}
	seed := uint64(time.Now().UnixNano()) // #nosec G115 -- hạt giống
	deadline := time.Now().Add(5 * time.Second)
	var (
		running           sync.WaitGroup
		restored, removed atomic.Int64
		problems          = make(chan error, 1000)
	)
	expect := func(err error, reasons ...string) bool {
		if err != nil && !slices.Contains(reasons, rpcerr.Reason(err)) {
			problems <- err
		}
		return err == nil
	}
	for n := range workers {
		running.Go(func() {
			rng := rand.New(rand.NewPCG(seed, uint64(n))) // #nosec G404,G115 -- lựa chọn ngẫu nhiên của bài thử
			actor := commandActor("administrator")
			for time.Now().Before(deadline) {
				agentID, item := all[rng.IntN(len(all))], rng.IntN(items)
				switch rng.IntN(6) {
				case 0, 1:
					_, err := l.files.RestoreQuarantineItem(t.Context(), restoreRequest(actor, agentID, fmt.Sprintf("q-%d", item)))
					if expect(err, "AGENT_ENDED") {
						restored.Add(1)
					}
				case 2:
					if expect(l.remove(t, actor, agentID, sums[rng.IntN(len(sums))]), "NOT_FOUND") {
						removed.Add(1)
					}
				case 3: // Kết quả hoặc bước tiến của một lệnh bất kỳ, chỉ khoá dòng lệnh như consumer.
					to := []string{"sent", "running", "succeeded", "failed", "unknown", "expired"}[rng.IntN(6)]
					_, err := managementOwnerDB.ExecContext(t.Context(), `
						UPDATE agent_command SET state = $2, ended_at = CASE WHEN $2 IN ('sent', 'running') THEN NULL ELSE now() END
						WHERE command_id = (SELECT command_id FROM agent_command WHERE agent_id = $1
							AND (state IN ('pending', 'sent', 'running') OR state IN ('unknown', 'expired', 'cancelled') AND $2 IN ('succeeded', 'failed'))
							ORDER BY random() LIMIT 1)`, agentID, to)
					expect(err)
				case 4:
					var commandID string
					err := managementOwnerDB.QueryRowContext(t.Context(), `
						SELECT command_id FROM agent_command WHERE agent_id = $1 ORDER BY created_at DESC LIMIT 1`, agentID).Scan(&commandID)
					if err == nil {
						_, err = l.api.CancelCommand(t.Context(), &am.CancelCommandRequest{Actor: actor, CommandId: commandID})
						expect(err, "COMMAND_ALREADY_SENT", "COMMAND_ENDED")
					}
				case 5:
					expect(l.sweeper.Sweep(t.Context()))
				}
			}
		})
	}
	running.Go(func() {
		time.Sleep(2 * time.Second)
		_, err := agentmanagement.RevokeCertificates(t.Context(), sharedDB, agentmanagement.RevokeSpec{AgentID: uuid.MustParse(doomed[0]), RequestedBy: "cli:0"})
		expect(err)
	})
	// broken trả các bản cài có dữ liệu trái điều phải luôn đúng, trong một ảnh chụp.
	broken := func() []string {
		rows, err := managementOwnerDB.QueryContext(t.Context(), `
			SELECT a.agent_id::text || ' ' || w.what FROM unnest($1::uuid[]) AS a(agent_id)
			CROSS JOIN LATERAL (
				SELECT 'danh sách lệch' AS what WHERE
					COALESCE((SELECT content FROM agent_exception_target e WHERE e.agent_id = a.agent_id), '') IS DISTINCT FROM
					COALESCE((SELECT string_agg('\x0a20'::bytea || s.sha256, ''::bytea ORDER BY s.sha256)
					          FROM (SELECT DISTINCT sha256 FROM agent_file_exception x WHERE x.agent_id = a.agent_id AND x.removed_at IS NULL) s), '')
				UNION ALL
				SELECT 'lệnh chờ mà ngoại lệ đã gỡ ' || c.command_id FROM agent_command c JOIN agent_file_exception x USING (command_id)
				WHERE c.agent_id = a.agent_id AND c.state = 'pending' AND x.removed_at IS NOT NULL
			) w`, all)
		require.NoError(t, err)
		defer func() { _ = rows.Close() }()
		var out []string
		for rows.Next() {
			var line string
			require.NoError(t, rows.Scan(&line))
			out = append(out, line)
		}
		require.NoError(t, rows.Err())
		return out
	}
	for time.Now().Before(deadline) {
		require.Empty(t, broken(), "hạt giống %d", seed)
		time.Sleep(5 * time.Millisecond)
	}
	running.Wait()
	close(problems)
	for err := range problems {
		require.NoError(t, err, "hạt giống %d", seed)
	}
	t.Logf("%d lần khôi phục, %d lần gỡ", restored.Load(), removed.Load())
	require.Greater(t, restored.Load(), int64(20), "bài thử phải có gì để đua, kể cả trên máy đang tải nặng")
	require.Eventually(t, func() bool {
		require.NoError(t, l.sweeper.Sweep(t.Context()))
		return countRows(t, managementOwnerDB, `
			SELECT count(*) FROM agent_file_exception x JOIN agent_command c USING (command_id)
			WHERE x.agent_id = ANY($1::uuid[]) AND CASE
				WHEN x.removed_reason = 'user' THEN false -- Người dùng gỡ thì không theo lệnh nữa.
				WHEN c.state IN ('failed', 'interrupted', 'expired', 'cancelled') THEN x.removed_at IS NULL
				WHEN c.state = 'unknown' THEN false -- Còn, trừ khi có lệnh mới cho cùng mục.
				ELSE x.removed_at IS NOT NULL END`, all) == 0
	}, 10*time.Second, 20*time.Millisecond)
	require.Empty(t, broken())
}

// TestQuarantineSweeperOnOwnDatabase: phần của vòng quét nhìn cả database nên phải có database riêng: xoá theo hạn, số Agent có bản kê
// quá cũ, và lệnh khôi phục sau khi khôi phục database. Không song song vì đặt biến môi trường của tiến trình test.
func TestQuarantineSweeperOnOwnDatabase(t *testing.T) {
	at := time.Now().UTC().Truncate(time.Second)
	newSweeper := func(t *testing.T, db *sql.DB) (*agentmanagement.QuarantineSweeper, *prometheus.Registry) {
		t.Helper()
		registry := prometheus.NewRegistry()
		metrics, err := agentmanagement.NewQuarantineMetrics(registry)
		require.NoError(t, err)
		return agentmanagement.NewQuarantineSweeper(db, func() time.Time { return at }, slog.New(slog.DiscardHandler), metrics, nil), registry
	}
	open := sweptCommand{state: "pending", created: -time.Hour, expires: 23 * time.Hour, activity: -time.Hour}
	// restoreCommand đổi một lệnh dựng sẵn thành lệnh khôi phục có ngoại lệ.
	restoreCommand := func(t *testing.T, l *sweepLab, state string) string {
		t.Helper()
		c := open
		c.state = state
		id := l.insert(at, c)
		for _, query := range []string{
			`UPDATE agent_command SET kind = 'restore', item_id = 'q-1' WHERE command_id = $1`,
			`INSERT INTO agent_file_exception (command_id, agent_id, item_id, sha256, file_name, created_at, created_by, created_by_name)
			 SELECT command_id, agent_id, 'q-1', sha256('x'), 'x.dll', created_at, created_by, 'lan' FROM agent_command WHERE command_id = $1`,
			`INSERT INTO agent_exception_target (agent_id, content) SELECT agent_id, '\x0a20'::bytea || sha256('x') FROM agent_command WHERE command_id = $1`,
		} {
			_, err := l.super.ExecContext(t.Context(), query, id)
			require.NoError(t, err)
		}
		return id
	}
	exec := func(t *testing.T, l *sweepLab, query string, args ...any) {
		t.Helper()
		_, err := l.super.ExecContext(t.Context(), query, args...)
		require.NoError(t, err)
	}

	t.Run("xoá theo hạn", func(t *testing.T) {
		l := startSweepLab(t, at)
		sweeper, _ := newSweeper(t, l.runtime)
		command := l.insert(at, open)
		exec(t, l, `
			INSERT INTO agent_quarantine_item (agent_id, item_id, present, received_at, record_seq, file_name, quarantined_at)
			SELECT c.agent_id, i.id, i.present, now() - i.age, 1, 'x', now() FROM agent_command c,
				(VALUES ('con-giu', true, interval '400 days'), ('roi-29', false, interval '29 days'), ('roi-31', false, interval '31 days')) AS i(id, present, age)
			WHERE c.command_id = $1`, command)
		exec(t, l, `
			INSERT INTO agent_quarantine_item (agent_id, item_id, present, received_at, record_seq, file_name, quarantined_at)
			SELECT c.agent_id, 'nhieu-' || n, false, now() - interval '40 days', 1, 'x', now() FROM agent_command c, generate_series(1, 1200) AS n WHERE c.command_id = $1`, command)
		exec(t, l, `
			INSERT INTO agent_file_exception (command_id, agent_id, item_id, sha256, file_name, created_at, created_by, created_by_name, removed_at, removed_reason)
			SELECT gen_random_uuid(), c.agent_id, e.id, sha256('x'), 'x', now() - interval '500 days', gen_random_uuid(), 'lan', now() - e.age, CASE WHEN e.age IS NOT NULL THEN 'user' END
			FROM agent_command c, (VALUES ('con', NULL::interval), ('go-364', interval '364 days'), ('go-366', interval '366 days')) AS e(id, age)
			WHERE c.command_id = $1`, command)
		require.NoError(t, sweeper.Purge(t.Context()))
		var items, exceptions string
		require.NoError(t, l.super.QueryRowContext(t.Context(), `
			SELECT (SELECT string_agg(item_id, ' ' ORDER BY item_id) FROM agent_quarantine_item),
			       (SELECT string_agg(item_id, ' ' ORDER BY item_id) FROM agent_file_exception)`).Scan(&items, &exceptions))
		require.Equal(t, []string{"con-giu roi-29", "con go-364"}, []string{items, exceptions})
	})

	t.Run("số Agent có bản kê quá cũ", func(t *testing.T) {
		l := startSweepLab(t, at)
		sweeper, registry := newSweeper(t, l.runtime)
		stale := func() float64 {
			t.Helper()
			require.NoError(t, sweeper.CountStale(t.Context()))
			families, err := registry.Gather()
			require.NoError(t, err)
			for _, family := range families {
				if family.GetName() == "edr_agent_quarantine_stale_inventory" {
					return family.GetMetric()[0].GetGauge().GetValue()
				}
			}
			t.Fatal("thiếu số đo")
			return 0
		}
		// agent dựng một Agent đang online; complete là tuổi bản kê đủ gần nhất, 0 là chưa có.
		agent := func(enrolled, complete time.Duration, supported bool) {
			t.Helper()
			command := l.insert(at, open)
			exec(t, l, `UPDATE agent SET enrolled_at = $2 WHERE agent_id = (SELECT agent_id FROM agent_command WHERE command_id = $1)`, command, at.Add(-enrolled))
			exec(t, l, `WITH cert AS (
					INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after)
					SELECT 'a' || replace(command_id::text, '-', ''), agent_id, now() - interval '1 day', now() + interval '1 day' FROM agent_command WHERE command_id = $1 RETURNING *)
				INSERT INTO agent_session (session_id, agent_id, certificate_serial_hex, gateway_service, gateway_instance_id, opened_at, last_seen_at)
				SELECT gen_random_uuid(), agent_id, serial_hex, 'agent-gateway', 'g', now(), now() FROM cert`, command)
			exec(t, l, `INSERT INTO agent_policy (agent_id, section, supported, reported_at)
				SELECT agent_id, 'file_exceptions', $2, now() FROM agent_command WHERE command_id = $1`, command, supported)
			if complete > 0 {
				exec(t, l, `INSERT INTO agent_quarantine_inventory (agent_id, inventory_id, received_at, record_seq, parts, complete_id, complete_at)
					SELECT agent_id, $1, $2, 1, '{1}', $1, $2 FROM agent_command WHERE command_id = $1`, command, at.Add(-complete))
			}
		}
		require.Zero(t, stale())
		agent(h24(100), 47*time.Hour, true)
		agent(h24(100), 49*time.Hour, false) // Agent bản cũ không khai mục ngoại lệ thì không phải gửi bản kê.
		agent(time.Hour, 0, true)            // Vừa cài, bản kê đầu tiên đang trên đường.
		require.Zero(t, stale())
		agent(h24(100), 49*time.Hour, true)
		agent(h24(100), 0, true)
		require.InDelta(t, 2, stale(), 0)
		exec(t, l, `UPDATE agent_session SET last_seen_at = now() - interval '10 minutes', opened_at = now() - interval '1 hour'`)
		require.Zero(t, stale(), "Máy tắt thì không gửi được bản kê")
	})

	for _, choice := range []string{"keep", "cancel"} {
		t.Run("khôi phục database, chọn "+choice, func(t *testing.T) {
			l := startSweepLab(t, at)
			pending, sent := restoreCommand(t, l, "pending"), restoreCommand(t, l, "sent")
			require.NoError(t, l.runtime.Close())
			t.Setenv("EDR_AGENT_MANAGEMENT_DATABASE_URL", engineDSN(t, l.name, "agent_management_runtime"))
			var out strings.Builder
			require.Eventually(t, func() bool { // PostgreSQL đóng phiên của pool vừa đóng sau một nhịp.
				out.Reset()
				return agentmanagement.Command(t.Context(), []string{"command", "restored", choice}, &out) == nil
			}, 10*time.Second, 50*time.Millisecond)
			require.Equal(t, 2, strings.Count(out.String(), "kind=restore"))

			db, err := postgres.Open(t.Context(), engineDSN(t, l.name, "agent_management_runtime"))
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			sweeper, _ := newSweeper(t, db)
			live := func(id string) bool {
				t.Helper()
				var exception, target bool
				require.NoError(t, l.super.QueryRowContext(t.Context(), `
					SELECT x.removed_at IS NULL, octet_length(e.content) > 0 FROM agent_file_exception x JOIN agent_exception_target e USING (agent_id) WHERE x.command_id = $1`, id).
					Scan(&exception, &target))
				require.Equal(t, exception, target)
				return exception
			}
			require.NoError(t, sweeper.Sweep(t.Context()))
			if choice == "keep" {
				require.Equal(t, []string{"pending", "sent"}, []string{l.state(pending), l.state(sent)})
				require.True(t, live(pending))
				require.True(t, live(sent))
				return
			}
			require.Equal(t, []string{"cancelled", "unknown"}, []string{l.state(pending), l.state(sent)})
			require.False(t, live(pending))
			require.True(t, live(sent), "Không rõ kết quả thì giữ (Đ7)")
			// Agent thật ra đã làm xong lệnh sau lúc sao lưu; kết quả đọc lại đưa lệnh về Xong.
			exec(t, l, `UPDATE agent_command SET state = 'succeeded', ended_at = now() WHERE command_id = $1`, pending)
			require.NoError(t, sweeper.Sweep(t.Context()))
			require.True(t, live(pending))
		})
	}
}

// TestRunServesQuarantinePath chạy cả tiến trình Agent Management: sự kiện cách ly thành danh sách, khôi phục phát hai thông báo theo đúng
// thứ tự, gỡ ngoại lệ thì báo ngay. Redpanda dừng thì khôi phục vẫn commit và lần đối chiếu tìm ra lệnh (LLD 9.4 mục 11).
//
// Không song song, xem startObservedManagement.
func TestRunServesQuarantinePath(t *testing.T) {
	bus := startResultBus(t)
	createTopic(t, bus.broker, rawcontract.ScanTopic)
	for name, brokers := range map[string][]string{"Redpanda chạy": {bus.broker}, "Redpanda dừng": {"127.0.0.1:1"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lab := startLab(t)
			id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
			g := lab.asGateway(t, "gateway-run", id, newQueueEpoch())
			openScanSession(t, g, scanKind, restoreKind)
			declareRestore(t, id.AgentID)
			lab.stopAgentManagement() // Nhường cổng cho tiến trình đầy đủ dưới đây.
			cfg := lab.managementConfig
			cfg.KafkaBrokers = brokers
			cfg.ShutdownTimeout = 9 * time.Second // Ngắn hơn hạn chờ dừng 10 giây của hàm dựng.
			registry := prometheus.NewRegistry()
			startObservedManagement(t, cfg, slog.New(slog.DiscardHandler), registry)
			l := quarantineLabOn(t, commandLabOn(t, lab, &commandClock{}))
			require.Eventually(t, func() bool { // Cổng gRPC vừa mở lại, kết nối cũ cần nối lại.
				_, err := g.client.CheckSessions(t.Context(), &am.CheckSessionsRequest{GatewayInstanceId: g.instance, Sessions: []*am.SessionRef{g.session}})
				return err == nil
			}, 20*time.Second, 100*time.Millisecond)

			if name == "Redpanda dừng" {
				hold(t, id.AgentID, "q-1", contentHash("q-1"))
				begin := time.Now()
				commandID := l.restore(t, id.AgentID, "q-1")
				require.Less(t, time.Since(begin), 5*time.Second)
				applyExceptions(t, id.AgentID)
				got, _ := waiting(t, g)
				require.True(t, got, "không có thông báo nào, lần đối chiếu bù")
				require.Equal(t, commandID, l.fetchTurn(t, g).GetCommands()[0].GetCommandId())
				return
			}
			now := time.Now()
			require.NoError(t, bus.kafka.ProduceSync(t.Context(), scanBatchRecord(t, id.AgentID, now, 1, 1, fileEvent(now, "q-1", isolate),
				edited(fileEvent(now, "x", isolate), func(e *scanv1.QuarantineEvent) { e.ItemId = "" }))).FirstErr())
			require.Eventually(t, func() bool { return len(l.itemIDs(t, id.AgentID)) == 1 }, 20*time.Second, 50*time.Millisecond)
			require.Equal(t, 1, commandMetric(t, registry, "edr_agent_quarantine_skipped_total", "item_id"))
			commandID := l.restore(t, id.AgentID, "q-1")

			const changed, pending = am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_COMMAND_PENDING
			require.Equal(t, []am.AgentDownlinkKind{changed, pending}, downlinkKinds(t, bus.broker, id.AgentID, 2), "Agent phải nhận ngoại lệ trước")
			require.NoError(t, l.remove(t, commandActor("administrator"), id.AgentID, contentHash("q-1")))
			require.Equal(t, []am.AgentDownlinkKind{changed, pending, changed}, downlinkKinds(t, bus.broker, id.AgentID, 3))
			require.Equal(t, "cancelled", l.command(t, commandID).GetState())
		})
	}

	// Vòng quét của mọi tiến trình đang chạy trong các bài thử cùng nhìn một database, nên phần này cần database riêng mới biết
	// thông báo do vòng quét nào phát.
	t.Run("vòng quét gỡ ngoại lệ thì báo policy đổi", func(t *testing.T) {
		t.Parallel()
		l := startSweepLab(t, time.Now())
		command := l.insert(l.at, sweptCommand{state: "pending", created: -time.Hour, expires: time.Hour, activity: -time.Hour})
		var agentID string
		require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT agent_id FROM agent_command WHERE command_id = $1`, command).Scan(&agentID))
		for _, query := range []string{
			`WITH cert AS (
				INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after)
				VALUES ('a1', $1, now() - interval '1 day', now() + interval '1 day') RETURNING *)
			 INSERT INTO agent_session (session_id, agent_id, certificate_serial_hex, gateway_service, gateway_instance_id, opened_at, last_seen_at)
			 SELECT gen_random_uuid(), agent_id, serial_hex, 'agent-gateway', 'g', now(), now() FROM cert`,
			`UPDATE agent_command SET kind = 'restore', item_id = 'q-1', state = 'expired', ended_at = now() WHERE agent_id = $1`,
			`INSERT INTO agent_file_exception (command_id, agent_id, item_id, sha256, file_name, created_at, created_by, created_by_name)
			 SELECT command_id, agent_id, 'q-1', sha256('x'), 'x.dll', created_at, created_by, 'lan' FROM agent_command WHERE agent_id = $1`,
			`INSERT INTO agent_exception_target (agent_id, content) VALUES ($1, '\x0a20'::bytea || sha256('x'))`,
		} {
			_, err := l.super.ExecContext(t.Context(), query, agentID)
			require.NoError(t, err)
		}
		producer, err := kgo.NewClient(kgo.SeedBrokers(bus.broker))
		require.NoError(t, err)
		t.Cleanup(producer.Close)
		notices := agentmanagement.NewPolicyNotices(l.runtime, producer, time.Now, slog.New(slog.DiscardHandler))
		runUntilStopped(t, notices.Run)
		metrics, err := agentmanagement.NewQuarantineMetrics(prometheus.NewRegistry())
		require.NoError(t, err)
		runUntilStopped(t, agentmanagement.NewQuarantineSweeper(l.runtime, time.Now, slog.New(slog.DiscardHandler), metrics, notices).Run) // Lượt đầu chạy ngay.
		require.Equal(t, []am.AgentDownlinkKind{am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED}, downlinkKinds(t, bus.broker, agentID, 1))
	})
}

// downlinkKinds đọc agent.downlink từ đầu tới khi có n thông báo của Agent agentID, và trả loại của chúng theo thứ tự trên topic.
func downlinkKinds(t *testing.T, broker, agentID string, n int) []am.AgentDownlinkKind {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		agentpresencecontract.DownlinkTopic: {0: kgo.NewOffset().AtStart()}, // Chỉ quan sát, không vào consumer group.
	}))
	require.NoError(t, err)
	defer client.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var kinds []am.AgentDownlinkKind
	for len(kinds) < n {
		fetches := client.PollFetches(ctx)
		require.NoError(t, ctx.Err(), "chờ thông báo quá lâu, đã có %v", kinds)
		for record := range fetches.RecordsAll() {
			var notice am.AgentDownlink
			require.NoError(t, proto.Unmarshal(record.Value, &notice))
			if notice.GetAgentId() == agentID && notice.GetKind() != am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_SESSION_REPLACED {
				kinds = append(kinds, notice.GetKind())
			}
		}
	}
	return kinds
}
