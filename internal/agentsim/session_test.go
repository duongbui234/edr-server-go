package agentsim

import (
	"crypto/x509"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protowire"

	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// connectScript là vai Gateway trong một phiên của cổng giả.
//
// Tham số:
//   - n:      phiên thứ mấy, đếm từ 1.
//   - stream: stream của phiên, Hello đã đọc và HelloResult đã trả.
//
// Trả nil để đóng stream không kèm lý do; lỗi gRPC để đóng bằng status đó.
type connectScript func(n int, stream uplinkv1.AgentSession_ConnectServer) error

// newSessionGateway mở cổng giả cấp chứng chỉ cho mọi Agent và chạy kịch bản
// script trong từng phiên.
//
// Cổng đọc Hello rồi trả HelloResult không có mốc và không đòi heartbeat trước
// khi gọi script, để mỗi test chỉ viết phần sau khi mở phiên. Agent khai nhận
// được bí mật mã gỡ thì cổng hứa gửi bí mật (PENDING); gửi hay không là việc
// của script.
//
// Tham số:
//   - t:      test đang chạy; lỗi dựng nào cũng dừng test.
//   - script: việc cổng làm sau HelloResult của từng phiên.
func newSessionGateway(t *testing.T, script connectScript) *fakeGateway {
	t.Helper()
	g := newFakeGateway(t, func(g *fakeGateway, _ int, req *enroll.EnrollRequest) (*enroll.EnrollResponse, error) {
		agentID := uuid.NewString()
		cert, err := g.issueAgentCert(req.GetCsrDer(), agentID)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return &enroll.EnrollResponse{AgentId: agentID, CertificateDer: cert}, nil
	})
	g.mu.Lock()
	defer g.mu.Unlock()
	g.connect = func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
		first, err := stream.Recv()
		if err != nil {
			return err
		}
		result := &uplinkv1.HelloResult{}
		if first.GetHello().GetSupportsUninstallSecret() {
			result.UninstallSecretSession = &uplinkv1.UninstallSecretSession{
				State: uplinkv1.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING, SecretVersion: 1,
			}
		}
		if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_HelloResult{HelloResult: result}}); err != nil {
			return err
		}
		return script(n, stream)
	}
	return g
}

// sessionAgent đăng ký một Agent giả lập với cổng giả của newSessionGateway.
//
// Trả cấu hình nối cổng, định danh và tệp trạng thái (tự đóng khi xong).
func sessionAgent(t *testing.T, script connectScript) (Config, Identity, *State) {
	t.Helper()
	return agentOf(t, newSessionGateway(t, script))
}

// agentOf là sessionAgent cho một cổng giả đã dựng sẵn.
func agentOf(t *testing.T, g *fakeGateway) (Config, Identity, *State) {
	t.Helper()
	caPEM, err := os.ReadFile(g.caFile)
	require.NoError(t, err)
	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM(caPEM))
	cfg := Config{
		GatewayAddr: g.addr,
		RootCAs:     roots,
		Token:       "edrenr_token-test-agentsim",
		Hostname:    "KT-05",
		Random:      func() float64 { return 0.5 }, // Hệ số jitter đúng 1.
		Log:         slog.New(slog.DiscardHandler),
	}
	st, err := OpenState(t.Context(), filepath.Join(t.TempDir(), "agent.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })
	id, _, err := EnsureEnrolled(t.Context(), cfg, st)
	require.NoError(t, err)
	return cfg, id, st
}

// enqueueRecords xếp n bản ghi telemetry vào hàng đợi của st. Cổng giả không
// đọc nội dung nên mỗi bản ghi chỉ là một byte.
func enqueueRecords(t *testing.T, st *State, n int) {
	t.Helper()
	items := make([][]byte, n)
	for i := range items {
		items[i] = []byte{1}
	}
	_, _, err := st.Enqueue(t.Context(), uplinkv1.Stream_STREAM_TELEMETRY, items)
	require.NoError(t, err)
}

// nextBatch đọc frame của Agent tới khi gặp một lô.
//
// Trả lô; lỗi của stream khi Agent đóng phiên trước.
func nextBatch(stream uplinkv1.AgentSession_ConnectServer) (*uplinkv1.UplinkBatch, error) {
	for {
		f, err := stream.Recv()
		if err != nil {
			return nil, err
		}
		if b := f.GetBatch(); b != nil {
			return b, nil
		}
	}
}

// ackUntil trả Ack cho mọi lô của Agent tới khi stop đóng.
//
// Tham số:
//   - stream: stream của phiên.
//   - stop:   đóng thì thôi nhận lô; kịch bản tự quyết đóng phiên ra sao.
//   - seen:   được gọi với từng lô, trước khi gửi Ack.
//
// Trả nil khi stop đóng hoặc Agent đóng phiên; lỗi khi không gửi được Ack.
func ackUntil(stream uplinkv1.AgentSession_ConnectServer, stop <-chan struct{}, seen func(*uplinkv1.UplinkBatch)) error {
	batches := make(chan *uplinkv1.UplinkBatch)
	go func() {
		defer close(batches)
		for {
			b, err := nextBatch(stream)
			if err != nil {
				return
			}
			select {
			case batches <- b:
			case <-stream.Context().Done(): // Kịch bản đã trả về.
				return
			}
		}
	}()
	for {
		select {
		case b, open := <-batches:
			if !open {
				return nil
			}
			seen(b)
			if err := stream.Send(ackOf(b)); err != nil {
				return err
			}
		case <-stop:
			return nil
		}
	}
}

// closedFrame dựng SessionClosed với lý do reason và thời gian chờ retryAfter.
func closedFrame(reason uplinkv1.CloseReason, retryAfter time.Duration) *uplinkv1.GatewayFrame {
	return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_SessionClosed{SessionClosed: &uplinkv1.SessionClosed{
		Reason: reason, RetryAfterMs: uint32(retryAfter / time.Millisecond), // #nosec G115 -- vài giây
	}}}
}

// ackOf dựng Ack nhận trọn lô b.
func ackOf(b *uplinkv1.UplinkBatch) *uplinkv1.GatewayFrame {
	return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_Ack{Ack: &uplinkv1.Ack{
		Received: &uplinkv1.Cursor{Stream: b.GetStream(), AckedSeq: b.GetFirstSeq() + int64(b.GetCount()) - 1},
	}}}
}

// rejectOf dựng Reject từ chối lô b.
//
// Tham số:
//   - b:          lô vừa nhận.
//   - code:       mã từ chối.
//   - retryAfter: thời gian server buộc Agent chờ; 0 khi không yêu cầu.
func rejectOf(b *uplinkv1.UplinkBatch, code uplinkv1.RejectCode, retryAfter time.Duration) *uplinkv1.GatewayFrame {
	return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_Reject{Reject: &uplinkv1.Reject{
		Stream: b.GetStream(), FirstSeq: b.GetFirstSeq(), Code: code,
		RetryAfterMs: uint32(retryAfter / time.Millisecond), // #nosec G115 -- vài chục giây
	}}}
}

// secretOffer dựng offer bí mật mã gỡ phiên bản 1, khớp PENDING mà
// newSessionGateway hứa trong HelloResult. Giá trị luôn như nhau nên Agent
// nhận lại ở phiên sau vẫn hợp lệ.
func secretOffer() *uplinkv1.GatewayFrame {
	return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_UninstallSecretOffer{
		UninstallSecretOffer: &uplinkv1.UninstallSecretOffer{SecretVersion: 1, Secret: make([]byte, uplinkcontract.UninstallSecretBytes)},
	}}
}

// futureFrame dựng một frame mang trường oneof số 10 mà bản này chưa biết,
// như server mới hơn gửi xuống.
func futureFrame() *uplinkv1.GatewayFrame {
	f := &uplinkv1.GatewayFrame{}
	f.ProtoReflect().SetUnknown(protowire.AppendBytes(protowire.AppendTag(nil, 10, protowire.BytesType), []byte("mới")))
	return f
}

// Server gửi xuống bất cứ lúc nào: ngay sau HelloResult khi Agent chưa gửi
// gì, và chen giữa lô với Ack của nó. Frame đẩy xuống không bao giờ bị hiểu
// là trả lời của lô, nên Flush vẫn nhận đúng Ack và phiên vẫn dùng tiếp.
func TestPushedFramesAreNotTakenForTheAck(t *testing.T) {
	cfg, id, st := sessionAgent(t, func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
		if err := stream.Send(futureFrame()); err != nil {
			return err
		}
		for {
			batch, err := nextBatch(stream)
			if err != nil {
				return err
			}
			for _, f := range []*uplinkv1.GatewayFrame{futureFrame(), secretOffer(), ackOf(batch)} {
				if err := stream.Send(f); err != nil {
					return err
				}
			}
		}
	})
	session, err := OpenSession(t.Context(), cfg, id, st)
	require.NoError(t, err)
	defer session.Close()

	for _, want := range []FlushResult{
		{Batches: 1, Acked: 2, AckedSeq: 2},
		{Batches: 1, Acked: 1, AckedSeq: 3},
	} {
		enqueueRecords(t, st, int(want.Acked))
		got, err := session.Flush(t.Context())
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
}

// Gateway hứa gửi bí mật mã gỡ rồi im: OpenSession không treo mà bỏ phiên khi
// hết hạn chờ trả lời, đo bằng đồng hồ tiêm vào. Lỗi là tạm thời nên vòng gửi
// sẽ nối lại.
func TestOpenSessionGivesUpOnMissingSecretOffer(t *testing.T) {
	const replyTimeout = 30 * time.Second
	cfg, id, st := sessionAgent(t, func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
		<-stream.Context().Done()
		return nil
	})
	clock := newManualClock()
	cfg.Clock, cfg.ReplyTimeout, cfg.SupportsUninstallSecret = clock, replyTimeout, true
	done := make(chan error, 1)
	go func() {
		_, err := OpenSession(t.Context(), cfg, id, st)
		done <- err
	}()
	clock.await(t, replyTimeout) // Hạn chờ HelloResult.
	clock.await(t, replyTimeout) // Hạn chờ bí mật.
	clock.advance(replyTimeout)
	require.ErrorIs(t, receive(t, done), ErrReplyTimeout)
}
