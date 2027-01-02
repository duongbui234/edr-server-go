package agentgateway

import (
	"bytes"
	"context"
	"crypto/sha256"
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

// policySupport là Hello của Agent khai nhận mục lịch quét, chưa áp bản nào.
func policySupport() *uplink.Hello {
	return &uplink.Hello{PolicySections: []*uplink.PolicySectionStatus{{Section: uplink.PolicySection_POLICY_SECTION_SCAN_SCHEDULE}}}
}

// schedule dựng câu trả lời FetchPolicy có đúng mục lịch quét mang content.
func schedule(content string) *am.FetchPolicyResponse {
	sum := sha256.Sum256([]byte(content))
	return &am.FetchPolicyResponse{Sections: []*uplink.PolicySectionContent{{
		Section: uplink.PolicySection_POLICY_SECTION_SCAN_SCHEDULE, Digest: sum[:], Content: []byte(content),
	}}}
}

// alwaysPolicy trả cùng một câu trả lời cho mọi lần FetchPolicy.
func alwaysPolicy(resp *am.FetchPolicyResponse) func(context.Context) (*am.FetchPolicyResponse, error) {
	return func(context.Context) (*am.FetchPolicyResponse, error) { return resp, nil }
}

// policyUpdates trả các PolicyUpdate Agent đã nhận, theo thứ tự tới.
func (a *agentConn) policyUpdates() []*uplink.PolicyUpdate {
	var updates []*uplink.PolicyUpdate
	for _, frame := range a.frames() {
		if update := frame.GetPolicyUpdate(); update != nil {
			updates = append(updates, update)
		}
	}
	return updates
}

// report gửi báo cáo cho lần gửi policy số seq, mang detail để phân biệt các báo cáo.
func (a *agentConn) report(t *testing.T, seq uint32, detail string) {
	t.Helper()
	a.send(t, &uplink.AgentFrame{Body: &uplink.AgentFrame_PolicyReport{PolicyReport: &uplink.PolicyReport{
		UpdateSeq: seq,
		Sections:  []*uplink.PolicySectionStatus{{Section: uplink.PolicySection_POLICY_SECTION_SCAN_SCHEDULE, Detail: []byte(detail)}},
	}}})
}

// throttledReports đọc số báo cáo policy bị bỏ vì quá trần từ registry của Gateway.
func (h *harness) throttledReports(t *testing.T) float64 {
	t.Helper()
	return h.counter(t, "edr_agent_gateway_policy_report_throttled_total")
}

// counter đọc bộ đếm không nhãn name từ registry của Gateway.
func (h *harness) counter(t *testing.T, name string) float64 {
	t.Helper()
	families, err := h.metrics.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() == name {
			return family.GetMetric()[0].GetCounter().GetValue()
		}
	}
	t.Fatalf("thiếu số đo %s", name)
	return 0
}

// reportDetails trả detail của các báo cáo Gateway đã chuyển.
func reportDetails(reports []*am.ReportPolicyRequest) []string {
	var out []string
	for _, report := range reports {
		out = append(out, string(report.GetSections()[0].GetDetail()))
	}
	return out
}

// Tình trạng policy trong Hello tới Agent Management nguyên vẹn, kể cả mục lạ, mục lặp và chuỗi băm sai độ
// dài: Agent Management là nơi làm sạch (LLD 9.3 mục 21).
func TestHelloPolicySectionsReachOpenSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{}, nil)
		sections := []*uplink.PolicySectionStatus{
			{Section: uplink.PolicySection_POLICY_SECTION_SCAN_SCHEDULE, AppliedDigest: []byte("ngắn")},
			{Section: 77}, {Section: 77, Failure: 99, Detail: []byte{0, 0xff}},
		}
		agent := h.connect(t, "", &uplink.Hello{PolicySections: sections})
		require.NotNil(t, agent.frames()[0].GetHelloResult())
		require.Len(t, h.management.opens, 1)
		got := h.management.opens[0].GetPolicySections()
		require.Len(t, got, len(sections))
		for i := range sections {
			require.True(t, proto.Equal(sections[i], got[i]), "mục %d: %v", i, got[i])
		}
	})
}

// Mở phiên mà đang có policy cần gửi: Gateway hỏi đúng phiên vừa mở rồi đẩy nguyên nội dung trong một
// PolicyUpdate số 1, sau HelloResult và sau bí mật mã gỡ (LLD 9.3 mục 19, 23.2).
func TestPolicyWaitingAtOpenFollowsHelloResultAndSecret(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		content := schedule("bản 1")
		management := &fakeManagement{
			openPolicy: true, checkPolicy: true, fetchPolicy: alwaysPolicy(content),
			secret: bytes.Repeat([]byte{7}, uplinkcontract.UninstallSecretBytes),
		}
		h := startHarness(t, management, nil)
		hello := policySupport()
		hello.SupportsUninstallSecret = true
		agent := h.connect(t, "", hello)

		frames := agent.frames()
		require.Len(t, frames, 3)
		require.NotNil(t, frames[0].GetHelloResult())
		require.NotNil(t, frames[1].GetUninstallSecretOffer())
		update := frames[2].GetPolicyUpdate()
		require.EqualValues(t, 1, update.GetUpdateSeq())
		require.Len(t, update.GetSections(), 1)
		require.True(t, proto.Equal(content.GetSections()[0], update.GetSections()[0]))
		require.Len(t, management.asks, 1)
		require.Equal(t, "gateway-test", management.asks[0].GetGatewayInstanceId())
		require.Equal(t, agent.id, management.asks[0].GetSession().GetAgentId())
		require.NotEmpty(t, management.asks[0].GetSession().GetSessionId())
	})
}

// Thông báo POLICY_CHANGED đánh thức thẳng phiên của đúng Agent đó, không gọi CheckSessions. Agent
// Management trả rỗng thì không có frame nào: thông báo chỉ nói policy có thể đã đổi.
func TestPolicyChangedNoticeFetchesWithoutCheckingSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{}, nil)
		target := h.connect(t, "", policySupport())
		other := h.connect(t, "", policySupport())
		checksBefore, _ := h.management.calls()

		h.notices.send(t, target.id, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED)
		require.Empty(t, target.policyUpdates())
		h.management.set(func(f *fakeManagement) { f.fetchPolicy = alwaysPolicy(schedule("bản 1")) })
		h.notices.send(t, target.id, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED)
		require.Len(t, target.policyUpdates(), 1)
		require.EqualValues(t, 1, target.policyUpdates()[0].GetUpdateSeq(), "lần hỏi rỗng không tốn số")
		require.Empty(t, other.policyUpdates())
		checks, commands := h.management.calls()
		require.Equal(t, checksBefore, checks)
		require.Zero(t, commands, "thông báo policy không hỏi lệnh")
	})
}

// Mất thông báo thì vòng đối chiếu 60 giây tìm ra policy cần gửi, trong ngưỡng 90 giây của Q32.
func TestReconcileFindsPolicyWhenNoticeIsLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{fetchPolicy: alwaysPolicy(schedule("bản 1"))}, nil)
		agent := h.connect(t, "", policySupport())
		h.management.set(func(f *fakeManagement) { f.checkPolicy = true })
		require.Empty(t, agent.policyUpdates())
		time.Sleep(agentpresencecontract.Interval)
		require.Len(t, agent.policyUpdates(), 1)
	})
}

// Agent chưa khai mục nào không bao giờ nhận PolicyUpdate, dù mọi nguồn đều báo có (LLD 9.3 mục 23.1 "Bên cũ
// gặp bên mới"). Agent khai cả hai đường thì lệnh và policy không lẫn vào nhau.
func TestAgentWithoutPolicySupportNeverGetsPolicy(t *testing.T) {
	hellos := map[string]*uplink.Hello{
		"Agent bản cũ, không có trường này": scanSupport(),
		"chỉ khai giá trị mặc định": {PolicySections: []*uplink.PolicySectionStatus{{}},
			SupportedCommands: scanSupport().GetSupportedCommands()},
	}
	for name, hello := range hellos {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startHarness(t, &fakeManagement{openPolicy: true, checkPolicy: true, fetchPolicy: alwaysPolicy(schedule("bản 1"))}, nil)
				agent := h.connect(t, "", hello)
				h.notices.send(t, agent.id, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED)
				time.Sleep(agentpresencecontract.Interval)
				require.True(t, agent.open())
				require.Len(t, agent.frames(), 1, "chỉ có HelloResult")
				asks, _ := h.management.policyCalls()
				require.Zero(t, asks)
			})
		})
	}
}

// FetchPolicy lỗi hoặc treo thì phiên vẫn mở và vẫn nhận lô; lần đối chiếu sau hỏi lại.
func TestFetchPolicyFailureKeepsSessionAndRetriesAtReconcile(t *testing.T) {
	failures := map[string]func(context.Context) (*am.FetchPolicyResponse, error){
		"Agent Management báo lỗi": func(context.Context) (*am.FetchPolicyResponse, error) {
			return nil, status.Error(codes.Unavailable, "kho dừng")
		},
		"Agent Management treo quá hạn": func(ctx context.Context) (*am.FetchPolicyResponse, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}
	for name, fail := range failures {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startHarness(t, &fakeManagement{openPolicy: true, fetchPolicy: fail}, nil)
				agent := h.connect(t, "", policySupport())
				time.Sleep(harnessCallTimeout) // Hết hạn chờ của lần hỏi bị treo.
				require.True(t, agent.open())
				require.Empty(t, agent.policyUpdates())
				agent.send(t, telemetryFrame(t, 1))
				require.EqualValues(t, 1, agent.frames()[1].GetAck().GetReceived().GetAckedSeq())

				h.management.set(func(f *fakeManagement) { f.fetchPolicy, f.checkPolicy = alwaysPolicy(schedule("bản 1")), true })
				time.Sleep(agentpresencecontract.Interval)
				require.Len(t, agent.policyUpdates(), 1)
			})
		})
	}
}

// Chỉ báo cáo trả lời PolicyUpdate mới nhất của stream được chuyển. Báo cáo cũ nói về bản mà Agent
// Management đã xoá khỏi hồ sơ, nên ghi nó vào sẽ ra Đã áp dụng sai (LLD 9.3 mục 21).
func TestOnlyReportsForLatestUpdateAreForwarded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{fetchPolicy: alwaysPolicy(schedule("bản 1"))}, nil)
		agent := h.connect(t, "", policySupport())
		agent.report(t, 0, "chưa nhận gì")
		agent.report(t, 1, "số chưa gửi")
		push := func() {
			t.Helper()
			h.notices.send(t, agent.id, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED)
			synctest.Wait()
		}
		push()
		agent.report(t, 1, "trả lời 1")
		push()
		agent.report(t, 1, "trả lời 1 tới muộn")
		agent.report(t, 2, "trả lời 2")
		require.True(t, agent.open(), "báo cáo cũ không phải lỗi giao thức")

		updates := agent.policyUpdates()
		require.Len(t, updates, 2)
		require.EqualValues(t, 2, updates[1].GetUpdateSeq())
		_, reports := h.management.policyCalls()
		require.Equal(t, []string{"trả lời 1", "trả lời 2"}, reportDetails(reports))
		require.Equal(t, "gateway-test", reports[0].GetGatewayInstanceId())
		require.Equal(t, agent.id, reports[0].GetSession().GetAgentId(), "danh tính lấy từ stream")
	})
}

// Phiên mới đếm lại từ 1, nên báo cáo của phiên cũ không lọt qua nhờ trùng số: Agent chỉ được trả lời trên
// stream đã nhận PolicyUpdate.
func TestUpdateSeqRestartsWithEachStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{openPolicy: true, fetchPolicy: alwaysPolicy(schedule("bản 1"))}, nil)
		first := h.connect(t, "", policySupport())
		require.EqualValues(t, 1, first.policyUpdates()[0].GetUpdateSeq())
		h.management.set(func(f *fakeManagement) { f.openPolicy = false })
		second := h.connect(t, first.id, policySupport())
		second.report(t, 1, "trả lời của stream trước")
		_, reports := h.management.policyCalls()
		require.Empty(t, reports)
	})
}

// ReportPolicy lỗi thì phiên vẫn mở: mất một báo cáo không cần gửi bù, vì server còn thấy lệch.
func TestReportPolicyFailureKeepsSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{
			openPolicy: true, fetchPolicy: alwaysPolicy(schedule("bản 1")), reportFail: status.Error(codes.Unavailable, "kho dừng"),
		}, nil)
		agent := h.connect(t, "", policySupport())
		agent.report(t, 1, "đã áp")
		require.True(t, agent.open())
		agent.send(t, telemetryFrame(t, 1))
		frames := agent.frames()
		require.EqualValues(t, 1, frames[len(frames)-1].GetAck().GetReceived().GetAckedSeq())
	})
}

// Một Agent gửi dồn 10.000 báo cáo: chỉ 60 cái mỗi phút tới Agent Management, phần còn lại bị bỏ và đếm.
// Nối lại không xoá trần; Agent khác vẫn báo được ngay (LLD 9.3 mục 23.1).
func TestPolicyReportFloodIsThrottledPerAgentAcrossSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{openPolicy: true, fetchPolicy: alwaysPolicy(schedule("bản 1"))}, nil)
		require.Zero(t, h.throttledReports(t), "số đo có sẵn từ đầu, để cảnh báo \"tăng\" có mốc 0")
		flood := h.connect(t, "", policySupport())
		flood.report(t, 7, "sai số thì không tính vào trần")
		for range 10_000 {
			require.NoError(t, flood.stream.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_PolicyReport{PolicyReport: &uplink.PolicyReport{
				UpdateSeq: 1, Sections: []*uplink.PolicySectionStatus{{Section: uplink.PolicySection_POLICY_SECTION_SCAN_SCHEDULE}},
			}}}))
		}
		synctest.Wait()
		_, reports := h.management.policyCalls()
		require.Len(t, reports, 60)
		require.InDelta(t, 9_940, h.throttledReports(t), 0)
		require.True(t, flood.open())

		again := h.connect(t, flood.id, policySupport())
		again.report(t, 1, "nối lại")
		_, reports = h.management.policyCalls()
		require.Len(t, reports, 60, "nối lại không xoá trần")
		h.connect(t, "", policySupport()).report(t, 1, "Agent khác")
		_, reports = h.management.policyCalls()
		require.Equal(t, "Agent khác", string(reports[len(reports)-1].GetSections()[0].GetDetail()))

		time.Sleep(time.Minute)
		again.report(t, 1, "hết cửa sổ")
		_, reports = h.management.policyCalls()
		require.Equal(t, "hết cửa sổ", string(reports[len(reports)-1].GetSections()[0].GetDetail()))
	})
}

// Agent treo mà policy còn lệch: mỗi 60 giây Gateway bị đánh thức để đẩy lại, nhưng phiên vẫn đóng đúng 180
// giây sau frame cuối của Agent (LLD 9.3 mục 19).
func TestPolicyWakeupsDoNotExtendSilenceDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{checkPolicy: true, fetchPolicy: alwaysPolicy(schedule("bản 1"))}, nil)
		agent := h.connect(t, "", policySupport())
		time.Sleep(30 * time.Second)
		agent.report(t, 1, "frame cuối cùng của Agent")
		silentSince := time.Now()
		time.Sleep(179 * time.Second)
		require.True(t, agent.open())
		require.GreaterOrEqual(t, len(agent.policyUpdates()), 3, "vẫn được đánh thức trong lúc Agent im lặng")
		select {
		case <-agent.closed:
		case <-time.After(time.Minute): // Hạn bị kéo dài thì báo đỏ thay vì chờ mãi.
			t.Fatal("phiên im lặng không đóng")
		}
		require.Equal(t, 180*time.Second, time.Since(silentSince))
		require.Equal(t, codes.DeadlineExceeded, status.Code(agent.err))
	})
}
