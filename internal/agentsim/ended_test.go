package agentsim

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
)

// Hai lý do đóng phiên làm bản cài kết thúc.
const (
	certRevoked = uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED
	unenrolled  = uplinkv1.CloseReason_CLOSE_REASON_UNENROLLED
)

// helloGateway như newSessionGateway nhưng bài thử tự chọn HelloResult của từng phiên.
//
// Tham số:
//   - hello:  trả HelloResult cho phiên thứ n từ Hello nhận được.
//   - script: việc cổng làm sau HelloResult.
func helloGateway(t *testing.T, hello func(n int, got *uplinkv1.Hello) *uplinkv1.HelloResult, script connectScript) *fakeGateway {
	t.Helper()
	g := newSessionGateway(t, script)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.connect = func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
		first, err := stream.Recv()
		if err != nil {
			return err
		}
		if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_HelloResult{HelloResult: hello(n, first.GetHello())}}); err != nil {
			return err
		}
		return script(n, stream)
	}
	return g
}

// sessionCount trả số phiên đã mở tới cổng.
func (g *fakeGateway) sessionCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.sessions
}

// closeAlways là cổng đóng mọi phiên ngay với một lý do, thay cho HelloResult.
func closeAlways(t *testing.T, reason uplinkv1.CloseReason) *fakeGateway {
	t.Helper()
	g := newSessionGateway(t, nil)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.connect = func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
		if _, err := stream.Recv(); err != nil {
			return err
		}
		return stream.Send(closedFrame(reason, 0))
	}
	return g
}

// count đếm dòng của một bảng. table là hằng trong bài thử.
func count(t *testing.T, st *State, table string) int {
	t.Helper()
	var n int
	require.NoError(t, st.db.QueryRowContext(t.Context(), `SELECT count(*) FROM `+table).Scan(&n)) // #nosec G202 -- tên bảng viết sẵn trong bài thử.
	return n
}

// furnish cho Agent trong st có đủ mọi thứ: bí mật mã gỡ, số lần gõ sai, một tệp cách ly, policy, lệnh và hàng đợi.
func furnish(t *testing.T, st *State, agentID string) {
	t.Helper()
	require.NoError(t, st.saveSecret(t.Context(), agentID, 1, 0, secretOf(1)))
	_, err := st.countCodeAttempt(t.Context())
	require.NoError(t, err)
	l := &fileLab{t: t, st: st, guard: newFileGuard(Config{Files: &FileSupport{}}, st, nil)}
	except(t, st, "khác")
	_, err = st.PutFile(t.Context(), DiskFile{Path: invoicePath, Content: []byte("hoá đơn"), Detection: "LabTrojan"})
	require.NoError(t, err)
	require.Equal(t, uint32(1), l.scan().Detections)
	require.NoError(t, st.acceptCommand(t.Context(), &uplinkv1.Command{CommandId: uuid.NewString()}))
	enqueueRecords(t, st, 3)
}

// requireCleaned kiểm bản cài agentID đã được dọn đúng mục 3.3: mất gì và còn gì.
func requireCleaned(t *testing.T, st *State, agentID string, reason uplinkv1.CloseReason) {
	t.Helper()
	got, found, err := st.loadIdentity(t.Context(), currentInstall)
	require.NoError(t, err)
	require.True(t, found)
	require.Nil(t, got.privateKey)
	require.Nil(t, got.certificate)
	require.Equal(t, agentID, got.agentID)
	require.Equal(t, reason, got.ended)
	for _, table := range []string{"queue_record", "stream_progress", "queue", "owed_record", "command"} {
		require.Zero(t, count(t, st, table), table)
	}
	require.Equal(t, []int64{1}, secretVersions(t, st, agentID), "còn bí mật để kiểm mã gỡ")
	failures, err := st.codeFailures(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, failures)
	require.Len(t, quarantined(t, st), 1)
	require.Equal(t, 1, count(t, st, "policy_section"), "còn danh sách ngoại lệ tệp")
}

// Nghe UNENROLLED hoặc CERT_REVOKED thì Agent dọn khoá, chứng chỉ, hàng đợi và sổ lệnh, giữ bí mật mã gỡ và phần bảo vệ,
// rồi không bao giờ nối lại, kể cả sau khi khởi động lại và kể cả khi còn token. Khoá đã xoá không còn đọc được từ tệp.
func TestEndedInstallIsCleanedAndStaysOffline(t *testing.T) {
	for _, reason := range []uplinkv1.CloseReason{unenrolled, certRevoked} {
		t.Run(reason.String(), func(t *testing.T) {
			g := closeAlways(t, reason)
			cfg, id, st := agentOf(t, g)
			furnish(t, st, id.AgentID)
			key, err := x509.MarshalPKCS8PrivateKey(id.PrivateKey)
			require.NoError(t, err)

			require.ErrorIs(t, Hold(t.Context(), cfg, id, st, nil), endedErrors[reason])
			requireCleaned(t, st, id.AgentID, reason)
			for _, suffix := range stateFileSuffixes {
				raw, err := os.ReadFile(st.path + suffix)
				if err != nil {
					require.ErrorIs(t, err, fs.ErrNotExist)
					continue
				}
				require.False(t, bytes.Contains(raw, key[len(key)-64:]), "tệp%s còn khoá đã xoá", suffix)
			}

			require.NoError(t, st.Close())
			reopened, err := OpenState(t.Context(), st.path)
			require.NoError(t, err)
			t.Cleanup(func() { _ = reopened.Close() })
			_, _, err = EnsureEnrolled(t.Context(), cfg, reopened)
			require.ErrorIs(t, err, endedErrors[reason])
			require.Equal(t, 1, g.sessionCount(), "không nối lại")
			require.Len(t, g.received(), 1, "không tự đăng ký lại")
		})
	}
}

// Agent chết trước khi dọn xong thì lần bật sau nối tới server, nghe cùng lý do và dọn lại. Ghi đĩa lỗi giữa chừng thì
// không có gì bị xoá.
func TestCleaningIsRedoneAfterACrash(t *testing.T) {
	cfg, id, st := agentOf(t, closeAlways(t, unenrolled))
	furnish(t, st, id.AgentID)
	queued, commands := count(t, st, "queue_record"), count(t, st, "command")
	_, err := st.db.ExecContext(t.Context(), `CREATE TRIGGER full BEFORE DELETE ON command BEGIN SELECT RAISE(ABORT, 'đĩa đầy'); END`)
	require.NoError(t, err)
	err = Hold(t.Context(), cfg, id, st, nil)
	require.ErrorIs(t, err, ErrUnenrolled)
	require.ErrorContains(t, err, "đĩa đầy")
	require.Equal(t, queued, count(t, st, "queue_record"))
	require.Equal(t, commands, count(t, st, "command"))

	_, err = st.db.ExecContext(t.Context(), `DROP TRIGGER full`)
	require.NoError(t, err)
	again, _, err := EnsureEnrolled(t.Context(), cfg, st)
	require.NoError(t, err, "chưa dọn được thì bản cài vẫn còn khoá để hỏi lại server")
	require.Equal(t, id.AgentID, again.AgentID)
	require.ErrorIs(t, Hold(t.Context(), cfg, again, st, nil), ErrUnenrolled)
	requireCleaned(t, st, id.AgentID, unenrolled)
}

// Server không nhận ra Agent (vừa khôi phục database) hay đang trục trặc thì chỉ hẹn nối lại. Agent giữ khoá và hàng
// đợi, chờ đúng thời gian hẹn rồi gửi nốt (Đ10).
func TestUnrecognizedAgentKeepsEverythingAndWaits(t *testing.T) {
	const retryAfter = 5 * time.Minute
	batches := make(chan holdBatch, 16)
	g := newSessionGateway(t, nil)
	g.mu.Lock()
	g.connect = func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
		if _, err := stream.Recv(); err != nil {
			return err
		}
		if n == 1 {
			return stream.Send(closedFrame(uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE, retryAfter))
		}
		if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_HelloResult{HelloResult: &uplinkv1.HelloResult{}}}); err != nil {
			return err
		}
		return ackUntil(stream, nil, recordTo(batches, n))
	}
	g.mu.Unlock()
	cfg, id, st := agentOf(t, g)
	enqueueRecords(t, st, 3)
	clock := newManualClock()
	cfg.Clock = clock
	stop, done := startHold(t, cfg, id, st)
	clock.await(t, retryAfter)
	clock.advance(retryAfter - time.Second)
	require.Equal(t, 1, g.sessionCount(), "chưa đủ hẹn thì chưa nối lại")
	kept, _, err := EnsureEnrolled(t.Context(), cfg, st)
	require.NoError(t, err)
	require.Equal(t, id.CertificateDER, kept.CertificateDER)
	clock.advance(time.Second)
	require.Equal(t, holdBatch{2, uplinkv1.Stream_STREAM_TELEMETRY, 1, 3}, receive(t, batches))
	stop()
	require.NoError(t, receive(t, done))
}

// Lý do đóng tới muộn từ phiên của bản cài cũ không được xoá danh tính vừa đăng ký lại; Máy đang gỡ Agent thì không lý do
// đóng nào làm Agent dọn khoá, vì còn cần khoá để báo đã gỡ.
func TestLateCloseReasonDoesNotTouchOtherInstall(t *testing.T) {
	t.Run("bản cài khác", func(t *testing.T) {
		st := openTempState(t)
		old, next := uuid.NewString(), uuid.NewString()
		installAs(t, st, next)
		enqueueRecords(t, st, 2)
		err := rememberEnd(t.Context(), st, old, &SessionClosedError{Reason: unenrolled})
		require.ErrorIs(t, err, ErrUnenrolled)
		got, _, err := st.loadIdentity(t.Context(), currentInstall)
		require.NoError(t, err)
		require.NotNil(t, got.privateKey)
		require.Equal(t, 2, count(t, st, "queue_record"))
	})
	t.Run("đang gỡ", func(t *testing.T) {
		st := openTempState(t)
		agentID := uuid.NewString()
		installAs(t, st, agentID)
		require.NoError(t, st.markUninstalling(t.Context(), agentID, time.Now().Add(time.Hour)))
		require.ErrorIs(t, rememberEnd(t.Context(), st, agentID, &SessionClosedError{Reason: unenrolled}), ErrUnenrolled)
		got, _, err := st.loadIdentity(t.Context(), currentInstall)
		require.NoError(t, err)
		require.NotNil(t, got.privateKey)
	})
}

// Lần khôi phục tệp đang dở lúc bản cài kết thúc để lại một bản tạm trên đĩa. Sổ lệnh sắp mất nên bản tạm phải được xoá
// cùng lúc, nếu không một tệp từng bị cách ly nằm lại mà không ai biết.
func TestEndingRemovesHalfRestoredFile(t *testing.T) {
	st := openTempState(t)
	agentID, command := uuid.NewString(), uuid.NewString()
	installAs(t, st, agentID)
	furnish(t, st, agentID)
	item := quarantined(t, st)[0]
	_, err := st.db.ExecContext(t.Context(), `INSERT INTO command (command_id, kind, scan_mode, item_id, expires_at_ms, state) VALUES (?, 2, 0, ?, 0, 2)`, command, item.ItemID)
	require.NoError(t, err)
	putFile(t, st, invoicePath+restoreTempMark+command, "một phần")
	require.NoError(t, st.endInstallation(t.Context(), agentID, unenrolled))
	for _, path := range diskPaths(t, st) {
		require.NotContains(t, path, restoreTempMark)
	}
	require.Len(t, quarantined(t, st), 1)
}

// enrollGateway là cổng chỉ nhận Enroll: refuse trả lỗi cho lời gọi thứ n, nil thì cấp chứng chỉ với agent_id mới.
func enrollGateway(t *testing.T, refuse func(n int) error) *fakeGateway {
	t.Helper()
	return newFakeGateway(t, func(g *fakeGateway, n int, req *enroll.EnrollRequest) (*enroll.EnrollResponse, error) {
		if err := refuse(n); err != nil {
			return nil, err
		}
		agentID := uuid.NewString()
		cert, err := g.issueAgentCert(req.GetCsrDer(), agentID)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return &enroll.EnrollResponse{AgentId: agentID, CertificateDer: cert}, nil
	})
}

// refusal dựng lỗi Enroll với reason.
func refusal(reason enroll.EnrollErrorReason) error {
	return enrollcontract.Error(codes.FailedPrecondition, reason, "bị từ chối trong bài thử")
}

// Đăng ký lại trên Máy đã có Agent, cho cả bản cài đã kết thúc lẫn bản cài server không nhận ra: install_id và khoá mới,
// cùng Máy. Danh tính và hàng đợi cũ chỉ mất sau khi đã có chứng chỉ mới; bí mật mã gỡ cũ thì vẫn còn.
func TestReenrollReplacesInstallOnlyAfterNewCertificate(t *testing.T) {
	for _, ended := range []bool{true, false} {
		t.Run(map[bool]string{true: "đã huỷ đăng ký", false: "server không nhận ra"}[ended], func(t *testing.T) {
			g := enrollGateway(t, func(n int) error {
				if n == 2 {
					return refusal(enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_REJECTED)
				}
				return nil
			})
			cfg, old, st := agentOf(t, g)
			furnish(t, st, old.AgentID)
			if ended {
				require.NoError(t, st.endInstallation(t.Context(), old.AgentID, unenrolled))
			}
			queued := count(t, st, "queue_record")

			_, err := Reenroll(t.Context(), cfg, st)
			require.ErrorContains(t, err, "bị từ chối")
			got, _, err := EnsureEnrolled(t.Context(), cfg, st)
			if ended {
				require.ErrorIs(t, err, ErrUnenrolled)
			} else {
				require.NoError(t, err, "bị từ chối thì bản cài cũ vẫn nối lại được")
				require.Equal(t, old.CertificateDER, got.CertificateDER)
			}
			require.Equal(t, queued, count(t, st, "queue_record"))

			next, err := Reenroll(t.Context(), cfg, st)
			require.NoError(t, err)
			require.NotEqual(t, old.AgentID, next.AgentID)
			reqs := g.received()
			require.Len(t, reqs, 3)
			require.NotEqual(t, reqs[0].GetInstallId(), reqs[1].GetInstallId())
			require.NotEqual(t, reqs[1].GetInstallId(), reqs[2].GetInstallId(), "bị từ chối hẳn thì ra lệnh lại là yêu cầu mới")
			require.Equal(t, reqs[0].GetHost().GetMachineGuid(), reqs[2].GetHost().GetMachineGuid())
			firstKey, err := csrPublicKey(reqs[0].GetCsrDer())
			require.NoError(t, err)
			nextKey, err := csrPublicKey(reqs[2].GetCsrDer())
			require.NoError(t, err)
			require.NotEqual(t, firstKey, nextKey)

			now, _, err := EnsureEnrolled(t.Context(), cfg, st)
			require.NoError(t, err)
			require.Equal(t, next.AgentID, now.AgentID)
			require.Equal(t, 1, count(t, st, "identity"))
			for _, table := range []string{"queue_record", "stream_progress", "queue", "command"} {
				require.Zero(t, count(t, st, table), table)
			}
			require.Equal(t, []int64{1}, secretVersions(t, st, old.AgentID), "mã của bản cài cũ còn gỡ được tới khi có bí mật mới")
			require.Len(t, quarantined(t, st), 1)
		})
	}
}

// Lệnh đăng ký lại bị ngắt trong lúc chờ thì lần sau gửi tiếp đúng yêu cầu đó; server không thấy hai yêu cầu cho một Máy.
func TestReenrollResumesTheSameRequest(t *testing.T) {
	g := enrollGateway(t, func(n int) error {
		if n == 2 {
			return status.Error(codes.Unavailable, "mất phản hồi")
		}
		return nil
	})
	cfg, _, st := agentOf(t, g)
	_, err := Reenroll(t.Context(), cfg, st)
	require.Equal(t, codes.Unavailable, status.Code(err))
	_, err = Reenroll(t.Context(), cfg, st)
	require.NoError(t, err)
	reqs := g.received()
	require.Equal(t, reqs[1].GetInstallId(), reqs[2].GetInstallId())

	cfg.Token = ""
	_, err = Reenroll(t.Context(), cfg, st)
	require.ErrorIs(t, err, errNoToken)
	require.Len(t, g.received(), 3)
	require.Equal(t, 1, count(t, st, "identity"), "thiếu token thì không để lại bản cài dở")
}

// Yêu cầu bị đóng vì Agent cũ vừa bị huỷ đăng ký: Agent tự đăng ký lại một lần và vào thẳng (Đ4). Lần thứ hai còn bị đóng
// thì dừng, kể cả khi tiến trình chết ngay sau lần tự đăng ký lại đầu tiên.
func TestStaleApprovalRetriesExactlyOnce(t *testing.T) {
	stale := refusal(enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_STALE)
	open := func(t *testing.T, g *fakeGateway) (Config, *State) {
		t.Helper()
		caPEM, err := os.ReadFile(g.caFile)
		require.NoError(t, err)
		block, _ := pem.Decode(caPEM)
		ca, err := x509.ParseCertificate(block.Bytes)
		require.NoError(t, err)
		roots := x509.NewCertPool()
		roots.AddCert(ca)
		st, err := OpenState(t.Context(), filepath.Join(t.TempDir(), "agent.db"))
		require.NoError(t, err)
		t.Cleanup(func() { _ = st.Close() })
		return Config{GatewayAddr: g.addr, RootCAs: roots, Token: "edrenr_token-test-agentsim", Hostname: "KT-12"}, st
	}
	t.Run("vào thẳng ở lần thứ hai", func(t *testing.T) {
		g := enrollGateway(t, func(n int) error {
			if n == 1 {
				return stale
			}
			return nil
		})
		cfg, st := open(t, g)
		id, enrolled, err := EnsureEnrolled(t.Context(), cfg, st)
		require.NoError(t, err)
		require.True(t, enrolled)
		require.NotEqual(t, g.received()[0].GetInstallId(), id.InstallID)
	})
	t.Run("chết sau khi đã tạo bản cài thứ hai", func(t *testing.T) {
		ctx, kill := context.WithCancel(t.Context())
		g := enrollGateway(t, func(n int) error {
			if n == 2 {
				kill() // Lần tự đăng ký lại chưa có trả lời thì Agent chết.
			}
			return stale
		})
		cfg, st := open(t, g)
		_, _, err := EnsureEnrolled(ctx, cfg, st)
		require.Error(t, err)
		_, _, err = EnsureEnrolled(t.Context(), cfg, st)
		require.True(t, refusedForGood(err), "%v", err)
		reqs := g.received()
		require.Len(t, reqs, 3)
		require.Equal(t, reqs[1].GetInstallId(), reqs[2].GetInstallId(), "không tạo bản cài thứ ba")
	})
	t.Run("lệnh đăng ký lại", func(t *testing.T) {
		g := enrollGateway(t, func(n int) error {
			if n == 1 || n == 4 {
				return nil
			}
			return stale
		})
		cfg, _, st := agentOf(t, g)
		_, err := Reenroll(t.Context(), cfg, st)
		require.True(t, refusedForGood(err), "%v", err)
		require.Len(t, g.received(), 3, "một lần theo lệnh, một lần tự làm")
		_, err = Reenroll(t.Context(), cfg, st)
		require.NoError(t, err)
	})
}
