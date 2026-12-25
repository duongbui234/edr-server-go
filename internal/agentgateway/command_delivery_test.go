package agentgateway

import (
	"bytes"
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// scanSupport là Hello của Agent khai nhận được lệnh quét.
func scanSupport() *uplink.Hello {
	return &uplink.Hello{SupportedCommands: []uplink.CommandKind{uplink.CommandKind_COMMAND_KIND_SCAN}}
}

// Khả năng Agent khai trong Hello tới Agent Management nguyên vẹn, kể cả số
// Gateway chưa biết và số trùng: Agent Management là nơi lọc (LLD 9.3 mục 6.3).
func TestHelloSupportedCommandsReachOpenSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{openWaiting: true, fetch: always(scanCommands("lenh-1"))}, nil)
		kinds := []uplink.CommandKind{uplink.CommandKind_COMMAND_KIND_SCAN, 77, 77}
		// last_command_seq không dùng nữa (Đ2): Agent gửi số bất kỳ thì phiên và lệnh vẫn như thường.
		agent := h.connect(t, "", &uplink.Hello{SupportedCommands: kinds, LastCommandSeq: 987_654})
		frames := agent.frames()
		require.NotNil(t, frames[0].GetHelloResult())
		require.Equal(t, "lenh-1", frames[len(frames)-1].GetCommand().GetCommandId())
		require.Len(t, h.management.opens, 1)
		require.Equal(t, kinds, h.management.opens[0].GetSupportedCommands())
	})
}

// scanCommands dựng câu trả lời FetchCommands gồm các lệnh quét nhanh mang ids.
func scanCommands(ids ...string) *am.FetchCommandsResponse {
	resp := &am.FetchCommandsResponse{}
	for _, id := range ids {
		resp.Commands = append(resp.Commands, &uplink.Command{
			CommandId: id, ExpiresAtUnixMs: 1_800_000_000_000,
			Body: &uplink.Command_Scan{Scan: &uplink.ScanCommand{Mode: uplink.ScanMode_SCAN_MODE_QUICK}},
		})
	}
	return resp
}

// always trả cùng một câu trả lời cho mọi lần FetchCommands.
func always(resp *am.FetchCommandsResponse) func(context.Context) (*am.FetchCommandsResponse, error) {
	return func(context.Context) (*am.FetchCommandsResponse, error) { return resp, nil }
}

// Mở phiên mà đang có lệnh chờ: Gateway hỏi lệnh cho đúng phiên vừa mở rồi đẩy
// nguyên từng lệnh, sau HelloResult và sau bí mật mã gỡ (LLD 9.3 mục 3). Cả
// OpenSession lẫn lần đối chiếu ngay sau đó đều báo có lệnh, nhưng chỉ một lần hỏi.
func TestCommandsWaitingAtOpenFollowHelloResultAndSecret(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		commands := scanCommands("c1", "c2")
		management := &fakeManagement{
			openWaiting: true, checkWaiting: true, fetch: always(commands),
			secret: bytes.Repeat([]byte{7}, uplinkcontract.UninstallSecretBytes),
		}
		h := startHarness(t, management, nil)
		hello := scanSupport()
		hello.SupportsUninstallSecret = true
		agent := h.connect(t, "", hello)

		frames := agent.frames()
		require.Len(t, frames, 4)
		require.NotNil(t, frames[0].GetHelloResult())
		require.NotNil(t, frames[1].GetUninstallSecretOffer())
		for i, want := range commands.GetCommands() {
			require.True(t, proto.Equal(want, frames[2+i].GetCommand()), "frame %d: %v", 2+i, frames[2+i])
		}
		require.Len(t, management.fetches, 1)
		require.Equal(t, "gateway-test", management.fetches[0].GetGatewayInstanceId())
		require.Equal(t, agent.id, management.fetches[0].GetSession().GetAgentId())
		require.NotEmpty(t, management.fetches[0].GetSession().GetSessionId())
	})
}

// Thông báo COMMAND_PENDING đánh thức thẳng phiên của đúng Agent đó, không gọi
// CheckSessions như hai loại thông báo cũ (LLD 9.3 mục 3).
func TestCommandPendingNoticeFetchesWithoutCheckingSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{fetch: always(scanCommands("c1"))}, nil)
		target := h.connect(t, "", scanSupport())
		other := h.connect(t, "", scanSupport())
		require.Empty(t, target.commandIDs())
		checksBefore, _ := h.management.calls()

		h.notices.send(t, target.id, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_COMMAND_PENDING)
		require.Equal(t, []string{"c1"}, target.commandIDs())
		require.Empty(t, other.commandIDs())
		checks, fetches := h.management.calls()
		require.Equal(t, checksBefore, checks)
		require.Equal(t, 1, fetches)
	})
}

// Mất thông báo thì vòng đối chiếu 60 giây tìm ra lệnh (LLD 9.3 mục 3, Q32).
func TestReconcileFindsCommandWhenNoticeIsLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{fetch: always(scanCommands("c1"))}, nil)
		agent := h.connect(t, "", scanSupport())
		h.management.set(func(f *fakeManagement) { f.checkWaiting = true })
		time.Sleep(agentpresencecontract.Interval)
		require.Equal(t, []string{"c1"}, agent.commandIDs())
	})
}

// Nhiều thông báo tới trong lúc đang hỏi lệnh gộp thành đúng một lần hỏi nữa.
// Không bỏ hẳn được lần đó: lệnh có thể được tạo sau khi lần đang chạy đã đọc kho.
func TestBurstOfNoticesCollapsesIntoOneFetch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		h := startHarness(t, &fakeManagement{fetch: func(context.Context) (*am.FetchCommandsResponse, error) {
			<-release
			return scanCommands("c1"), nil
		}}, nil)
		agent := h.connect(t, "", scanSupport())
		for range 5 {
			h.notices.send(t, agent.id, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_COMMAND_PENDING)
			synctest.Wait()
		}
		_, fetches := h.management.calls()
		require.Equal(t, 1, fetches, "chỉ một lần hỏi tại một thời điểm")
		close(release)
		require.Equal(t, []string{"c1", "c1"}, agent.commandIDs())
		_, fetches = h.management.calls()
		require.Equal(t, 2, fetches)
	})
}

// FetchCommands lỗi hoặc treo thì phiên vẫn mở và vẫn nhận lô; lần đối chiếu
// sau hỏi lại (LLD 9.3 mục 3).
func TestFetchCommandsFailureKeepsSessionAndRetriesAtReconcile(t *testing.T) {
	failures := map[string]func(context.Context) (*am.FetchCommandsResponse, error){
		"Agent Management báo lỗi": func(context.Context) (*am.FetchCommandsResponse, error) {
			return nil, status.Error(codes.Unavailable, "kho dừng")
		},
		"Agent Management treo quá hạn": func(ctx context.Context) (*am.FetchCommandsResponse, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}
	for name, fail := range failures {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startHarness(t, &fakeManagement{fetch: fail}, nil)
				agent := h.connect(t, "", scanSupport())
				h.notices.send(t, agent.id, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_COMMAND_PENDING)
				time.Sleep(harnessCallTimeout) // Hết hạn chờ của lần hỏi bị treo.
				require.True(t, agent.open())
				require.Empty(t, agent.commandIDs())
				agent.send(t, telemetryFrame(t, 1))
				require.EqualValues(t, 1, agent.frames()[1].GetAck().GetReceived().GetAckedSeq())

				h.management.set(func(f *fakeManagement) { f.fetch, f.checkWaiting = always(scanCommands("c1")), true })
				time.Sleep(agentpresencecontract.Interval)
				require.Equal(t, []string{"c1"}, agent.commandIDs())
			})
		})
	}
}

// Agent chưa khai loại lệnh nào không bao giờ nhận Command, dù mọi nguồn đều
// báo có lệnh (LLD 9.3 mục 6.1 "Bên cũ gặp bên mới").
func TestAgentWithoutCommandSupportNeverGetsCommands(t *testing.T) {
	hellos := map[string]*uplink.Hello{
		"Agent bản cũ, không có trường này": {},
		"chỉ khai giá trị mặc định":         {SupportedCommands: []uplink.CommandKind{uplink.CommandKind_COMMAND_KIND_UNSPECIFIED}},
	}
	for name, hello := range hellos {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startHarness(t, &fakeManagement{openWaiting: true, checkWaiting: true, fetch: always(scanCommands("c1"))}, nil)
				agent := h.connect(t, "", hello)
				h.notices.send(t, agent.id, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_COMMAND_PENDING)
				time.Sleep(agentpresencecontract.Interval)
				require.True(t, agent.open())
				require.Len(t, agent.frames(), 1, "chỉ có HelloResult")
				_, fetches := h.management.calls()
				require.Zero(t, fetches)
			})
		})
	}
}

// Agent treo mà có lệnh Đã gửi: mỗi 60 giây Gateway bị đánh thức để đẩy lại,
// nhưng phiên vẫn đóng đúng 180 giây sau frame cuối của Agent (LLD 9.3 mục 3).
func TestCommandWakeupsDoNotExtendSilenceDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{checkWaiting: true, fetch: always(scanCommands("c1"))}, nil)
		agent := h.connect(t, "", scanSupport())
		time.Sleep(30 * time.Second)
		agent.heartbeat(t) // Frame cuối cùng của Agent.
		silentSince := time.Now()
		time.Sleep(179 * time.Second)
		require.True(t, agent.open())
		require.GreaterOrEqual(t, len(agent.commandIDs()), 3, "vẫn được đánh thức trong lúc Agent im lặng")
		select {
		case <-agent.closed:
		case <-time.After(time.Minute): // Hạn bị kéo dài thì báo đỏ thay vì chờ mãi.
			t.Fatal("phiên im lặng không đóng")
		}
		require.Equal(t, 180*time.Second, time.Since(silentSince))
		require.Equal(t, codes.DeadlineExceeded, status.Code(agent.err))
	})
}

// Heartbeat tới trong lúc vòng phiên đang chờ FetchCommands thì Agent không im
// lặng: hạn 180 giây hết giữa lần chờ cũng không được đóng phiên.
func TestHeartbeatDuringFetchKeepsSessionOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{}, nil)
		agent := h.connect(t, "", scanSupport())
		h.management.set(func(f *fakeManagement) {
			f.fetch = func(ctx context.Context) (*am.FetchCommandsResponse, error) {
				<-ctx.Done() // Treo hết hạn 5 giây.
				return nil, ctx.Err()
			}
		})
		time.Sleep(177 * time.Second)
		h.notices.send(t, agent.id, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_COMMAND_PENDING)
		time.Sleep(time.Second)
		agent.heartbeat(t) // Giây 178, vòng phiên bận tới giây 182.
		time.Sleep(10 * time.Second)
		require.True(t, agent.open())
	})
}

// telemetryFrame dựng một lô telemetry một bản ghi mang số seq.
func telemetryFrame(t *testing.T, seq int64) *uplink.AgentFrame {
	t.Helper()
	payload, err := proto.Marshal(&uplink.TelemetryBatchV1{Events: []*uplink.TelemetryItemV1{{
		Body: &uplink.TelemetryItemV1_Process{Process: &uplink.ProcessActivityV1{}},
	}}})
	require.NoError(t, err)
	return &uplink.AgentFrame{Body: &uplink.AgentFrame_Batch{Batch: &uplink.UplinkBatch{
		Stream: uplink.Stream_STREAM_TELEMETRY, FirstSeq: seq, Count: 1,
		PayloadVersion: uplinkcontract.TelemetryPayloadV1, Payload: payload,
	}}}
}

// Agent Management trả tối đa 20 lệnh một lần. Còn nữa thì Gateway gửi xong lượt này mới hỏi lượt sau, và dừng khi
// phản hồi hết báo còn (LLD 9.4 mục 6.1).
func TestRemainingCommandsAreFetchedInTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		turns := []*am.FetchCommandsResponse{scanCommands("c1", "c2"), scanCommands("c3")}
		turns[0].More = true
		turn := 0
		h := startHarness(t, &fakeManagement{openWaiting: true, fetch: func(context.Context) (*am.FetchCommandsResponse, error) {
			turn++
			return turns[turn-1], nil // Hỏi quá hai lần là lỗi: chỉ số vượt mảng.
		}}, nil)
		agent := h.connect(t, "", scanSupport())
		require.Equal(t, []string{"c1", "c2", "c3"}, agent.commandIDs())
		_, fetches := h.management.calls()
		require.Equal(t, 2, fetches)
	})
}

// Lệnh khôi phục chỉ gửi được sau khi Agent báo đã áp danh sách ngoại lệ. Báo cáo đó phải làm Gateway hỏi lệnh ngay,
// không đợi lần đối chiếu 60 giây (LLD 9.4 mục 6.1).
func TestPolicyReportThatFreesACommandFetchesIt(t *testing.T) {
	for _, tt := range []struct {
		name  string
		kinds []uplink.CommandKind // Loại lệnh Agent khai trong Hello.
		want  []string
	}{
		{"Agent nhận lệnh", []uplink.CommandKind{uplink.CommandKind_COMMAND_KIND_RESTORE}, []string{"r1"}},
		{"Agent không nhận lệnh nào", nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startHarness(t, &fakeManagement{
					openPolicy: true, fetchPolicy: alwaysPolicy(schedule("a")), reportWaiting: true, fetch: always(scanCommands("r1")),
				}, nil)
				hello := policySupport()
				hello.SupportedCommands = tt.kinds
				agent := h.connect(t, "", hello)
				require.Empty(t, agent.commandIDs())
				agent.report(t, agent.policyUpdates()[0].GetUpdateSeq(), "đã áp")
				require.Equal(t, tt.want, agent.commandIDs())
			})
		})
	}
}
