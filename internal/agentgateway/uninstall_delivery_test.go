package agentgateway

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Tên ngắn cho các trạng thái và loại báo cáo dùng nhiều trong tệp này.
const (
	secretAcknowledged = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED
	secretLost         = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_LOST
	secretDeferred     = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_DEFERRED
	reportStored       = uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED
	reportLost         = uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_LOST
)

// pendingSecret dựng câu trả lời GetUninstallSecret có bí mật phiên bản version chờ giao, trong khi server đang tính mã
// theo phiên bản current. Mỗi phiên bản có giá trị riêng để phân biệt.
func pendingSecret(version, current uint64) *am.GetUninstallSecretResponse {
	return &am.GetUninstallSecretResponse{
		Session: &uplink.UninstallSecretSession{
			State: uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING, SecretVersion: version, CurrentVersion: current,
		},
		Secret: secretValue(version),
	}
}

// secretValue là giá trị bí mật của phiên bản version trong các bài ở đây.
func secretValue(version uint64) []byte {
	return bytes.Repeat([]byte{byte(version)}, uplinkcontract.UninstallSecretBytes) // #nosec G115 -- phiên bản nhỏ trong bài thử.
}

// settledSecret dựng câu trả lời không có bí mật nào chờ giao: phiên bản version ở trạng thái state.
func settledSecret(state uplink.UninstallSecretState, version uint64) *am.GetUninstallSecretResponse {
	return &am.GetUninstallSecretResponse{Session: &uplink.UninstallSecretSession{State: state, SecretVersion: version, CurrentVersion: version}}
}

// answerSecret trả cùng một câu trả lời cho mọi lần GetUninstallSecret.
func answerSecret(resp *am.GetUninstallSecretResponse) func(context.Context) (*am.GetUninstallSecretResponse, error) {
	return func(context.Context) (*am.GetUninstallSecretResponse, error) { return resp, nil }
}

// failSecret trả err cho mọi lần GetUninstallSecret.
func failSecret(err error) func(context.Context) (*am.GetUninstallSecretResponse, error) {
	return func(context.Context) (*am.GetUninstallSecretResponse, error) { return nil, err }
}

// setSecret đổi câu trả lời GetUninstallSecret khi phiên đang chạy.
func (h *harness) setSecret(answer func(context.Context) (*am.GetUninstallSecretResponse, error)) {
	h.management.set(func(f *fakeManagement) { f.getSecret = answer })
}

// secretChanged phát thông báo UNINSTALL_SECRET_CHANGED cho Agent a.
func (h *harness) secretChanged(t *testing.T, a *agentConn) {
	t.Helper()
	h.notices.send(t, a.id, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_UNINSTALL_SECRET_CHANGED)
	synctest.Wait()
}

// codeSupport là Hello của Agent biết kiểm mã gỡ, nên nhận được bí mật giữa phiên.
func codeSupport() *uplink.Hello {
	return &uplink.Hello{SupportsUninstallSecret: true, UninstallCodeVersion: 1}
}

// oldAgent là Hello của Agent nhận được bí mật lúc mở phiên nhưng chưa khai uninstall_code_version.
func oldAgent() *uplink.Hello { return &uplink.Hello{SupportsUninstallSecret: true} }

// reportSecret gửi báo cáo loại kind về bí mật phiên bản version.
func (a *agentConn) reportSecret(t *testing.T, kind uplink.UninstallSecretReportKind, version uint64) {
	t.Helper()
	a.send(t, &uplink.AgentFrame{Body: &uplink.AgentFrame_UninstallSecretReport{UninstallSecretReport: &uplink.UninstallSecretReport{
		Kind: kind, SecretVersion: version,
	}}})
}

// requireLast kiểm Agent đã nhận đúng count frame và frame cuối bằng want.
func (a *agentConn) requireLast(t *testing.T, count int, want *uplink.GatewayFrame) {
	t.Helper()
	frames := a.frames()
	require.Len(t, frames, count, "%v", frames)
	require.True(t, proto.Equal(want, frames[count-1]), "muốn %v, nhận %v", want, frames[count-1])
}

// offerFrame là frame giao bí mật phiên bản version khi server đang dùng phiên bản current.
func offerFrame(version, current uint64) *uplink.GatewayFrame {
	return &uplink.GatewayFrame{Body: &uplink.GatewayFrame_UninstallSecretOffer{UninstallSecretOffer: &uplink.UninstallSecretOffer{
		SecretVersion: version, Secret: secretValue(version), CurrentVersion: current,
	}}}
}

// stateFrame là frame nói phiên bản version đang ở trạng thái state và cũng là phiên bản server đang dùng.
func stateFrame(state uplink.UninstallSecretState, version uint64) *uplink.GatewayFrame {
	return &uplink.GatewayFrame{Body: &uplink.GatewayFrame_UninstallSecretSession{UninstallSecretSession: &uplink.UninstallSecretSession{
		State: state, SecretVersion: version, CurrentVersion: version,
	}}}
}

// Mở phiên khi có bí mật chờ giao: HelloResult và offer cùng nói server đang dùng phiên bản nào. Lần đối chiếu ngay
// trước đó cũng báo có bí mật chờ, nhưng Gateway chỉ hỏi và giao một lần (LLD 9.7 mục 6.2 bước 3).
func TestSecretWaitingAtOpenIsOfferedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{checkSecret: true, getSecret: answerSecret(pendingSecret(5, 2))}, nil)
		agent := h.connect(t, "", codeSupport())
		agent.requireLast(t, 2, offerFrame(5, 2))
		meta := agent.frames()[0].GetHelloResult().GetUninstallSecretSession()
		require.True(t, proto.Equal(pendingSecret(5, 2).GetSession(), meta), "%v", meta)
		asks, _ := h.management.secretCalls()
		require.Equal(t, 1, asks)
	})
}

// Thông báo cấp lại đánh thức thẳng phiên của đúng Agent đó, không gọi CheckSessions: bí mật mới đi ngay giữa phiên.
// Không còn gì chờ giao thì Agent nghe trạng thái hiện tại.
func TestSecretChangedNoticeDeliversMidSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{getSecret: answerSecret(settledSecret(secretAcknowledged, 1))}, nil)
		target := h.connect(t, "", codeSupport())
		other := h.connect(t, "", codeSupport())
		require.Len(t, target.frames(), 1, "đã xác nhận từ trước thì HelloResult là đủ")
		checksBefore, _ := h.management.calls()

		h.setSecret(answerSecret(pendingSecret(7, 1)))
		h.secretChanged(t, target)
		target.requireLast(t, 2, offerFrame(7, 1))
		h.setSecret(answerSecret(settledSecret(secretAcknowledged, 7)))
		h.secretChanged(t, target)
		target.requireLast(t, 3, stateFrame(secretAcknowledged, 7))

		require.Len(t, other.frames(), 1)
		checks, _ := h.management.calls()
		require.Equal(t, checksBefore, checks)
		ask := h.management.secretAsks[len(h.management.secretAsks)-1]
		require.Equal(t, "gateway-test", ask.GetGatewayInstanceId())
		require.Equal(t, target.id, ask.GetSession().GetAgentId())
		require.NotEmpty(t, ask.GetSession().GetSessionId())
	})
}

// Mất thông báo thì vòng đối chiếu 60 giây tìm ra bí mật chờ giao. Cờ tắt rồi thì không giao lại: mỗi lần giao là một
// dòng kiểm toán (LLD 9.7 mục 6.2 bước 2).
func TestReconcileFindsSecretWhenNoticeIsLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{getSecret: answerSecret(settledSecret(secretAcknowledged, 1))}, nil)
		agent := h.connect(t, "", codeSupport())
		h.management.set(func(f *fakeManagement) { f.checkSecret, f.getSecret = true, answerSecret(pendingSecret(2, 1)) })
		time.Sleep(agentpresencecontract.Interval)
		agent.requireLast(t, 2, offerFrame(2, 1))
		h.management.set(func(f *fakeManagement) { f.checkSecret = false })
		agent.heartbeat(t)
		time.Sleep(2 * agentpresencecontract.Interval)
		require.Len(t, agent.frames(), 2)
	})
}

// Agent bản cũ gặp frame lạ thì ngừng gửi hẳn. Nó báo STORED cho bí mật đầu tiên, rồi mọi nguồn đều báo có bí mật mới:
// không một frame nào được gửi thêm ngoài Ack của lô nó gửi (LLD 9.7 mục 6.2 bước 6, mục 8.1).
func TestOldAgentGetsNoFrameAfterStored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{checkSecret: true, getSecret: answerSecret(pendingSecret(1, 0))}, nil)
		agent := h.connect(t, "", oldAgent())
		require.Len(t, agent.frames(), 2, "HelloResult và offer như hôm nay")
		agent.reportSecret(t, reportStored, 1)
		_, reports := h.management.secretCalls()
		require.Len(t, reports, 1, "báo cáo vẫn tới Agent Management")
		require.Len(t, agent.frames(), 2)

		h.setSecret(answerSecret(pendingSecret(2, 1)))
		h.secretChanged(t, agent)
		time.Sleep(2 * agentpresencecontract.Interval)
		require.Len(t, agent.frames(), 2)
		asks, _ := h.management.secretCalls()
		require.Equal(t, 1, asks, "hỏi là đã ghi kiểm toán một lần giao")
		agent.send(t, telemetryFrame(t, 1))
		require.EqualValues(t, 1, agent.frames()[2].GetAck().GetReceived().GetAckedSeq())
		require.True(t, agent.open())
	})
}

// Đường bí mật lỗi lúc mở phiên thì Gateway tự hỏi lại mỗi 60 giây tới khi được, rồi thôi (LLD 9.7 mục 6.2 bước 3).
// Agent bản cũ thì không: nó không nhận được gì giữa phiên.
func TestDeferredSecretIsAskedAgainEveryMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{getSecret: failSecret(status.Error(codes.Unavailable, "kho dừng"))}, nil)
		agent := h.connect(t, "", codeSupport())
		require.Equal(t, secretDeferred, agent.frames()[0].GetHelloResult().GetUninstallSecretSession().GetState())
		for want := 2; want <= 3; want++ {
			time.Sleep(59 * time.Second)
			agent.heartbeat(t)
			asks, _ := h.management.secretCalls()
			require.Equal(t, want-1, asks)
			time.Sleep(time.Second)
			synctest.Wait()
			asks, _ = h.management.secretCalls()
			require.Equal(t, want, asks)
			require.Len(t, agent.frames(), 1, "chưa lấy được thì không gửi gì")
		}
		h.setSecret(answerSecret(pendingSecret(1, 0)))
		time.Sleep(time.Minute)
		agent.requireLast(t, 2, offerFrame(1, 0))
		agent.heartbeat(t)
		time.Sleep(2 * time.Minute)
		require.Len(t, agent.frames(), 2)
		asks, _ := h.management.secretCalls()
		require.Equal(t, 4, asks, "được rồi thì thôi hỏi")

		h.setSecret(failSecret(status.Error(codes.Unavailable, "kho dừng")))
		old := h.connect(t, "", oldAgent())
		time.Sleep(2 * time.Minute)
		require.Len(t, old.frames(), 1)
		asks, _ = h.management.secretCalls()
		require.Equal(t, 5, asks)
	})
}

// Phiên mở lúc đường bí mật lỗi, rồi Administrator cấp lại giữa phiên: Agent nhận ngay theo thông báo, báo đã lưu và
// nghe ghi nhận, phiên không bị đóng dù HelloResult nói phiên bản 0 (LLD 9.7 mục 13).
func TestRotationReachesDeferredSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{}, nil) // Không đặt bí mật: bản giả trả UNAVAILABLE.
		agent := h.connect(t, "", codeSupport())
		time.Sleep(10 * time.Second)
		h.setSecret(answerSecret(pendingSecret(9, 4)))
		h.secretChanged(t, agent)
		agent.requireLast(t, 2, offerFrame(9, 4))
		agent.reportSecret(t, reportStored, 9)
		agent.requireLast(t, 3, stateFrame(secretAcknowledged, 9))
		time.Sleep(2 * time.Minute)
		require.Len(t, agent.frames(), 3, "đã lấy được thì lần hẹn hỏi lại không chạy nữa")
		require.True(t, agent.open())
	})
}

// Lần hỏi giữa phiên không dùng được thì Gateway không gửi gì và giữ trạng thái cũ: phiên vẫn nhận lô, báo cáo của Agent
// vẫn được trả lời, và lần đối chiếu sau giao được bí mật (LLD 9.7 mục 6.2 bước 3).
func TestMidSessionSecretFailureKeepsState(t *testing.T) {
	short := pendingSecret(2, 1)
	short.Secret = short.GetSecret()[:31]
	noVersion := pendingSecret(2, 1)
	noVersion.Session.SecretVersion = 0
	leaking := settledSecret(secretAcknowledged, 2)
	leaking.Secret = secretValue(2)
	failures := map[string]func(context.Context) (*am.GetUninstallSecretResponse, error){
		"Agent Management báo lỗi": failSecret(status.Error(codes.Unavailable, "kho dừng")),
		"Agent Management treo quá hạn": func(ctx context.Context) (*am.GetUninstallSecretResponse, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
		"bí mật thiếu một byte":              answerSecret(short),
		"không có phiên bản":                 answerSecret(noVersion),
		"đã xác nhận mà vẫn kèm bí mật":      answerSecret(leaking),
		"câu trả lời rỗng":                   answerSecret(&am.GetUninstallSecretResponse{}),
		"bản cài chưa khai nhận được mã":     failSecret(rpcerr.New(codes.FailedPrecondition, agentmanagementcontract.Domain, "UNSUPPORTED", "")),
		"bị từ chối mà không rõ vì sao":      failSecret(status.Error(codes.PermissionDenied, "")),
		"bị từ chối bởi một domain lạ":       failSecret(rpcerr.New(codes.PermissionDenied, "khac.edr", "UNENROLLED", "")),
		"Agent Management trả trạng thái lạ": answerSecret(settledSecret(99, 2)),
	}
	for name, fail := range failures {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startHarness(t, &fakeManagement{getSecret: answerSecret(settledSecret(secretAcknowledged, 1))}, nil)
				agent := h.connect(t, "", codeSupport())
				h.setSecret(fail)
				h.secretChanged(t, agent)
				time.Sleep(harnessCallTimeout) // Hết hạn chờ của lần hỏi bị treo.
				require.Len(t, agent.frames(), 1)
				agent.send(t, telemetryFrame(t, 1))
				require.EqualValues(t, 1, agent.frames()[1].GetAck().GetReceived().GetAckedSeq())
				agent.reportSecret(t, reportLost, 1)
				agent.requireLast(t, 3, stateFrame(secretLost, 1))

				// Agent Management có thể đã ghi là giao rồi mới mất câu trả lời. Lúc đó cờ đối chiếu tắt một giờ, nên
				// Gateway phải tự hỏi lại.
				h.setSecret(answerSecret(pendingSecret(2, 1)))
				time.Sleep(secretRetryAfter)
				agent.requireLast(t, 4, offerFrame(2, 1))
			})
		})
	}
}

// Agent báo lại tới khi nghe được trạng thái, nên mỗi báo cáo được nhận đều có trả lời, kể cả báo cáo lặp. Agent
// Management không nhận thì Gateway im lặng để Agent báo lại, và phiên vẫn mở (LLD 9.7 mục 6.2 bước 4, 6).
func TestAcceptedSecretReportIsAnsweredEveryTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{getSecret: answerSecret(pendingSecret(3, 1))}, nil)
		agent := h.connect(t, "", codeSupport())
		h.management.set(func(f *fakeManagement) { f.secretReportFail = status.Error(codes.DeadlineExceeded, "quá hạn") })
		agent.reportSecret(t, reportStored, 3)
		require.Len(t, agent.frames(), 2)
		require.True(t, agent.open())

		h.management.set(func(f *fakeManagement) { f.secretReportFail = nil })
		for count := 3; count <= 4; count++ {
			agent.reportSecret(t, reportStored, 3)
			agent.requireLast(t, count, stateFrame(secretAcknowledged, 3))
		}
		agent.reportSecret(t, reportLost, 3)
		agent.requireLast(t, 5, stateFrame(secretLost, 3))
		_, reports := h.management.secretCalls()
		require.Len(t, reports, 4)
		require.Equal(t, agent.id, reports[0].GetSession().GetAgentId(), "danh tính lấy từ stream")
		require.EqualValues(t, 3, reports[0].GetReport().GetSecretVersion())
	})
}

// Phiên đang giữ phiên bản 0 mà Agent báo cáo: Agent biết kiểm mã thì báo cáo được chuyển để Agent Management xét, vì
// Agent coi PROTOCOL_ERROR là lỗi vĩnh viễn và ngừng hẳn. Agent bản cũ giữ hành vi đang có. Báo cáo sai khuôn thì cả hai
// đều bị đóng phiên (LLD 9.7 mục 6.2 bước 4).
func TestSecretReportWhileHoldingVersionZero(t *testing.T) {
	refused := rpcerr.New(codes.FailedPrecondition, agentmanagementcontract.Domain, "SECRET_VERSION_MISMATCH", "")
	for _, tt := range []struct {
		name    string
		hello   func() *uplink.Hello
		kind    uplink.UninstallSecretReportKind
		version uint64
		fail    error
		want    *uplink.GatewayFrame // nil là không có trả lời.
		closed  bool
	}{
		{"Agent biết kiểm mã, được nhận", codeSupport, reportStored, 6, nil, stateFrame(secretAcknowledged, 6), false},
		{"Agent biết kiểm mã, bị từ chối", codeSupport, reportStored, 6, refused, nil, false},
		{"Agent biết kiểm mã, không có phiên bản", codeSupport, reportStored, 0, nil, nil, true},
		{"Agent biết kiểm mã, không rõ loại", codeSupport, 0, 6, nil, nil, true},
		{"Agent biết kiểm mã, loại lạ", codeSupport, 9, 6, nil, nil, true},
		{"Agent bản cũ", oldAgent, reportStored, 6, nil, nil, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startHarness(t, &fakeManagement{secretReportFail: tt.fail}, nil)
				agent := h.connect(t, "", tt.hello())
				require.Equal(t, secretDeferred, agent.frames()[0].GetHelloResult().GetUninstallSecretSession().GetState())
				agent.reportSecret(t, tt.kind, tt.version)
				_, reports := h.management.secretCalls()
				if tt.closed {
					require.Equal(t, uplink.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, agent.closing().GetReason())
					require.Empty(t, reports)
					return
				}
				require.True(t, agent.open())
				require.Len(t, reports, 1)
				if tt.want == nil {
					require.Len(t, agent.frames(), 1)
					return
				}
				agent.requireLast(t, 2, tt.want)
			})
		})
	}
}

// Agent Management có bằng chứng phiên đã hết hiệu lực thì Gateway đóng phiên với đúng lý do, dù bằng chứng tới từ lần
// hỏi giữa phiên hay từ lần chuyển báo cáo.
func TestSecretCallsCloseSessionOnEvidence(t *testing.T) {
	for reason, want := range map[string]uplink.CloseReason{
		"UNENROLLED":     uplink.CloseReason_CLOSE_REASON_UNENROLLED,
		"CERT_REVOKED":   uplink.CloseReason_CLOSE_REASON_CERT_REVOKED,
		"REPLACED":       uplink.CloseReason_CLOSE_REASON_REPLACED,
		"SESSION_CLOSED": uplink.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE,
	} {
		t.Run(reason, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				denied := rpcerr.New(codes.PermissionDenied, agentmanagementcontract.Domain, reason, "")
				h := startHarness(t, &fakeManagement{getSecret: answerSecret(settledSecret(secretAcknowledged, 1))}, nil)
				asking, reporting := h.connect(t, "", codeSupport()), h.connect(t, "", codeSupport())
				h.management.set(func(f *fakeManagement) { f.getSecret, f.secretReportFail = failSecret(denied), denied })
				h.secretChanged(t, asking)
				reporting.reportSecret(t, reportLost, 1)
				for _, agent := range []*agentConn{asking, reporting} {
					require.False(t, agent.open())
					require.Equal(t, want, agent.closing().GetReason())
					require.Equal(t, retryAfterFor(want), agent.closing().GetRetryAfterMs())
				}
			})
		})
	}
}

// Bản cài kết thúc đúng lúc Gateway đang hỏi bí mật mới: bí mật lấy về bị bỏ, Agent chỉ nghe lý do đóng.
func TestSecretFetchedAsAgentEndsIsNotSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{getSecret: answerSecret(settledSecret(secretAcknowledged, 1))}, nil)
		agent := h.connect(t, "", codeSupport())
		release := make(chan struct{})
		h.setSecret(func(context.Context) (*am.GetUninstallSecretResponse, error) {
			<-release
			return pendingSecret(2, 1), nil
		})
		h.secretChanged(t, agent)
		h.revoke(t, agent, 1, true)
		require.NoError(t, h.revocations.refresh(t.Context(), false))
		close(release)
		require.False(t, agent.open())
		require.Len(t, agent.frames(), 2)
		require.Equal(t, uplink.CloseReason_CLOSE_REASON_UNENROLLED, agent.closing().GetReason())
	})
}

// Agent treo mà bí mật còn chưa lấy được: Gateway tự hỏi lại mỗi 60 giây, nhưng phiên vẫn đóng đúng 180 giây sau frame
// cuối của Agent.
func TestSecretRetriesDoNotExtendSilenceDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{checkSecret: true}, nil)
		agent := h.connect(t, "", codeSupport())
		time.Sleep(30 * time.Second)
		agent.heartbeat(t) // Frame cuối cùng của Agent.
		silentSince := time.Now()
		time.Sleep(179 * time.Second)
		require.True(t, agent.open())
		select {
		case <-agent.closed:
		case <-time.After(time.Minute): // Hạn bị kéo dài thì báo đỏ thay vì chờ mãi.
			t.Fatal("phiên im lặng không đóng")
		}
		require.Equal(t, 180*time.Second, time.Since(silentSince))
		asks, _ := h.management.secretCalls()
		require.GreaterOrEqual(t, asks, 4, "vẫn hỏi lại trong lúc Agent im lặng")
	})
}

// secretClient là Agent Management giả gọi thẳng, để bài thử giữ được đúng vùng nhớ mà Gateway nhận.
type secretClient struct {
	am.AgentManagementServiceClient
	resp *am.GetUninstallSecretResponse
}

func (c secretClient) GetUninstallSecret(context.Context, *am.GetUninstallSecretRequest, ...grpc.CallOption) (*am.GetUninstallSecretResponse, error) {
	return c.resp, nil
}

// silentStream là stream không gửi được gì; Send bị gọi là hỏng bài thử.
type silentStream struct {
	uplink.AgentSession_ConnectServer
	ctx context.Context
}

func (s silentStream) Context() context.Context { return s.ctx }
func (silentStream) Send(*uplink.GatewayFrame) error {
	panic("không được gửi bí mật")
}

// Bí mật dạng rõ bị xoá khỏi bộ nhớ ở mọi nhánh không gửi nó đi (CODING_STANDARDS "Bí mật trong bộ nhớ").
func TestUnsentSecretIsCleared(t *testing.T) {
	zero := make([]byte, uplinkcontract.UninstallSecretBytes)
	closedWith := func(reason uplink.CloseReason) <-chan uplink.CloseReason {
		ch := make(chan uplink.CloseReason, 1)
		ch <- reason
		return ch
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	stopped := make(chan struct{})
	close(stopped)
	revoked, replaced := uplink.CloseReason_CLOSE_REASON_CERT_REVOKED, uplink.CloseReason_CLOSE_REASON_REPLACED
	for _, tt := range []struct {
		name     string
		ctx      context.Context
		wake     wakeups
		stopping <-chan struct{}
		want     error
	}{
		{"Agent đã ngắt", cancelled, wakeups{}, nil, context.Canceled},
		{"chứng chỉ vừa bị thu hồi", t.Context(), wakeups{revoked: closedWith(revoked)}, nil, sessionCheckClosed(revoked)},
		{"phiên vừa bị thay", t.Context(), wakeups{checked: closedWith(replaced)}, nil, sessionCheckClosed(replaced)},
		{"Gateway đang dừng", t.Context(), wakeups{}, stopped, errGatewayStopping},
	} {
		t.Run(tt.name, func(t *testing.T) {
			offer := &uplink.UninstallSecretOffer{SecretVersion: 1, Secret: secretValue(1)}
			server := &sessionServer{stopping: tt.stopping}
			require.ErrorIs(t, server.sendSecretOffer(silentStream{ctx: tt.ctx}, offer, tt.wake), tt.want)
			require.Equal(t, zero, offer.GetSecret())
		})
	}
	t.Run("Agent Management trả lời sai hợp đồng", func(t *testing.T) {
		resp := settledSecret(secretAcknowledged, 1)
		resp.Secret = secretValue(1)
		server := &sessionServer{am: secretClient{resp: resp}, amTimeout: time.Second}
		meta, offer, reason := server.fetchUninstallSecret(t.Context(), &am.SessionRef{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
		require.Nil(t, meta)
		require.Nil(t, offer)
		require.Zero(t, reason)
		require.Equal(t, zero, resp.GetSecret())
	})
}
