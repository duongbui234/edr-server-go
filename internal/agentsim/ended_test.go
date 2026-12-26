package agentsim

import (
	"bytes"
	"crypto/x509"
	"io/fs"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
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
	attempts, err := st.codeAttempts(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, attempts.failures)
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
