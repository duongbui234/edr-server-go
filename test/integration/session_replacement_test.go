package integration

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestCheckSessionsAuthority kiểm từng cặp qua lời gọi mTLS đến dữ liệu đã commit.
func TestCheckSessionsAuthority(t *testing.T) {
	ctx := t.Context()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	record := l.storedAgent(t, id.AgentID)
	epoch := queueEpochOf(t, st) // Mọi lần mở dùng cùng hàng đợi của bản cài.
	client := am.NewAgentManagementServiceClient(l.agentManagement)
	const gatewayA, gatewayB = "gateway-a", "gateway-b"
	open := func(gateway string) *am.SessionRef {
		t.Helper()
		out, err := client.OpenSession(ctx, &am.OpenSessionRequest{
			AgentId: id.AgentID, CertificateSerialHex: record.serialHex, // Dữ liệu từ chứng chỉ của bản cài thật.
			GatewayInstanceId: gateway, InstallId: id.InstallID, MachineGuid: record.machineGUID,
			QueueEpoch: epoch,
		})
		require.NoError(t, err)
		return &am.SessionRef{AgentId: id.AgentID, SessionId: out.GetSessionId()}
	}
	check := func(gateway string, ref *am.SessionRef, expected am.SessionStanding) {
		t.Helper()
		out, err := client.CheckSessions(ctx, &am.CheckSessionsRequest{GatewayInstanceId: gateway, Sessions: []*am.SessionRef{ref}})
		require.NoError(t, err)
		require.Len(t, out.GetChecks(), 1)
		require.Equal(t, ref.GetAgentId(), out.GetChecks()[0].GetSession().GetAgentId())
		require.Equal(t, ref.GetSessionId(), out.GetChecks()[0].GetSession().GetSessionId())
		require.Equal(t, expected, out.GetChecks()[0].GetStanding())
	}

	a := open(gatewayA)
	check(gatewayA, a, am.SessionStanding_SESSION_STANDING_CURRENT)
	b := open(gatewayB)
	check(gatewayA, a, am.SessionStanding_SESSION_STANDING_REPLACED)
	check(gatewayB, b, am.SessionStanding_SESSION_STANDING_CURRENT)
	_, err := client.CheckSessions(ctx, &am.CheckSessionsRequest{GatewayInstanceId: gatewayB, Sessions: []*am.SessionRef{b, a}})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	check(gatewayA, &am.SessionRef{AgentId: uuid.NewString(), SessionId: a.GetSessionId()}, am.SessionStanding_SESSION_STANDING_CLOSED)
	_, err = client.CheckSessions(ctx, &am.CheckSessionsRequest{GatewayInstanceId: gatewayA, Sessions: []*am.SessionRef{a, a}})
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	identity := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = am.NewAgentManagementServiceClient(conn).CheckSessions(ctx, &am.CheckSessionsRequest{GatewayInstanceId: gatewayB, Sessions: []*am.SessionRef{b}})
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	// Cùng thả hai yêu cầu mở từ các Gateway. PostgreSQL chỉ công nhận
	// một cặp, kể cả khi hai lời gọi cùng chờ khoá Agent.
	type opening struct {
		gateway string
		reply   *am.OpenSessionResponse
		err     error
	}
	start := make(chan struct{})
	opened := make(chan opening, 2)
	for _, gateway := range []string{gatewayA, gatewayB} {
		go func() {
			<-start
			reply, err := client.OpenSession(ctx, &am.OpenSessionRequest{
				AgentId: id.AgentID, CertificateSerialHex: record.serialHex,
				GatewayInstanceId: gateway, InstallId: id.InstallID, MachineGuid: record.machineGUID,
				QueueEpoch: epoch,
			})
			opened <- opening{gateway: gateway, reply: reply, err: err}
		}()
	}
	close(start)
	var current, replaced int
	for _, result := range []opening{<-opened, <-opened} {
		require.NoError(t, result.err)
		ref := &am.SessionRef{AgentId: id.AgentID, SessionId: result.reply.GetSessionId()}
		reply, err := client.CheckSessions(ctx, &am.CheckSessionsRequest{GatewayInstanceId: result.gateway, Sessions: []*am.SessionRef{ref}})
		require.NoError(t, err)
		require.Len(t, reply.GetChecks(), 1)
		switch reply.GetChecks()[0].GetStanding() {
		case am.SessionStanding_SESSION_STANDING_CURRENT:
			current++
		case am.SessionStanding_SESSION_STANDING_REPLACED:
			replaced++
		}
	}
	require.Equal(t, 1, current)
	require.Equal(t, 1, replaced)

	l.revoke(t, id.AgentID)
	check(gatewayA, a, am.SessionStanding_SESSION_STANDING_CERT_REVOKED)
	check(gatewayB, b, am.SessionStanding_SESSION_STANDING_CERT_REVOKED)
}

// TestAgentReplacementDownlink kiểm hai cổng Agent TLS với Redpanda và
// PostgreSQL thật. Nhịp đối soát dài để chỉ tín hiệu Kafka đánh thức A.
func TestAgentReplacementDownlink(t *testing.T) {
	broker := enrollmentAlertBroker(t)
	l := startLab(t)
	id, state := enrolledAgent(t, l, l.createToken(t, 1))
	l.stopAgentManagement()
	config := l.managementConfig
	config.KafkaBrokers = []string{broker}
	startEnrollmentAlertService(t, config)
	require.Eventually(t, func() bool {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err := am.NewAgentManagementServiceClient(l.agentManagement).ListRevokedCertificates(ctx, &am.ListRevokedCertificatesRequest{})
		return err == nil
	}, 10*time.Second, 50*time.Millisecond)

	bus, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		agentpresencecontract.Topic: {0: kgo.NewOffset().AtStart()}, // Quan sát tin nối/ngắt độc lập với service.
	}))
	require.NoError(t, err)
	t.Cleanup(bus.Close)
	notices, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		agentpresencecontract.DownlinkTopic: {0: kgo.NewOffset().AtStart()},
	}))
	require.NoError(t, err)
	t.Cleanup(notices.Close)
	opts := l.gatewayOptions
	opts.InstanceID = "replacement-a"
	var checksA, checksB atomic.Int32
	opts.AgentManagement = observeReplacementChecks(l.agentManagement, &checksA)
	gatewayA := replacementGateway(t, l, opts, broker, time.Minute)
	opts.InstanceID = "replacement-b"
	opts.AgentManagement = observeReplacementChecks(l.agentManagement, &checksB)
	gatewayB := replacementGateway(t, l, opts, broker, time.Minute)
	a := silentSession(t, gatewayA, id, state)
	openedA := readReplacementPresence(t, bus, id.AgentID, "replacement-a", am.AgentPresenceKind_AGENT_PRESENCE_KIND_CONNECTED)
	// Đợi A thực sự đọc từ group bắt đầu ở cuối topic trước khi mở B.
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		if checksA.Load() <= 1 {
			_, err := sendDownlink(t.Context(), bus, id.AgentID)
			require.NoError(c, err)
			require.Greater(c, checksA.Load(), int32(1))
		}
	}, 12*time.Second, 200*time.Millisecond)

	// Mốc Kafka trước khi B mở để phân biệt tin do AM phát với tin đánh thức A.
	marker, err := sendDownlink(t.Context(), bus, id.AgentID)
	require.NoError(t, err)
	b := silentSession(t, gatewayB, id, state)
	openedB := readReplacementPresence(t, bus, id.AgentID, "replacement-b", am.AgentPresenceKind_AGENT_PRESENCE_KIND_CONNECTED)
	require.NotEqual(t, openedA.GetSession().GetSessionId(), openedB.GetSession().GetSessionId())
	readReplacementDownlink(t, notices, id.AgentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_SESSION_REPLACED, marker)
	requireReplacementClose(t, a, uplink.CloseReason_CLOSE_REASON_REPLACED)

	client := emergencyClient(t, l)
	actor := &am.AdminActor{UserId: uuid.NewString(), Role: "administrator", AllGroups: true, Ip: "127.0.0.1"}
	target := emergencyTarget(t, client, actor, id)
	detail := func() *am.Machine {
		t.Helper()
		result, err := client.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: target.GetMachineId()})
		require.NoError(t, err)
		return result.GetMachine()
	}
	before := detail()
	require.Equal(t, "online", before.GetConnection())
	require.Equal(t, openedB.GetObservedAtUnixMs(), before.GetLastSeenAt().AsTime().UnixMilli())

	// Dùng giờ mới hơn B để test phát hiện cả trường hợp tin cũ của A được
	// áp dụng sai lên B. Đợi consumer thật commit offset sau cả hai tin.
	observation := &am.AgentPresenceObservation{Session: openedA.GetSession(), ObservedAtUnixMs: time.Now().UnixMilli()}
	require.Greater(t, observation.GetObservedAtUnixMs(), openedB.GetObservedAtUnixMs())
	var last *kgo.Record
	for _, kind := range []am.AgentPresenceKind{
		am.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS,
		am.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED,
	} {
		value, err := proto.Marshal(&am.AgentPresence{GatewayInstanceId: "replacement-a", Kind: kind, Observations: []*am.AgentPresenceObservation{observation}})
		require.NoError(t, err)
		last = &kgo.Record{Topic: agentpresencecontract.Topic, Key: []byte("replacement-a"), Value: value}
		require.NoError(t, bus.ProduceSync(t.Context(), last).FirstErr())
	}
	require.Eventually(t, func() bool { return replacementPresenceApplied(t.Context(), bus, last.Offset) }, 12*time.Second, 100*time.Millisecond)
	replayBaseline := checksB.Load()
	_, err = sendDownlink(t.Context(), bus, id.AgentID)
	require.NoError(t, err)
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		if checksB.Load() <= replayBaseline {
			_, err := sendDownlink(t.Context(), bus, id.AgentID)
			require.NoError(c, err)
			require.Greater(c, checksB.Load(), replayBaseline)
		}
	}, 12*time.Second, 200*time.Millisecond)
	require.True(t, proto.Equal(before, detail()))

	wrong := id
	wrong.InstallID = uuid.NewString()
	_, err = agentsim.OpenSession(t.Context(), gatewayA.simConfig(""), wrong, state)
	var closed *agentsim.SessionClosedError
	require.ErrorAs(t, err, &closed)
	require.Equal(t, uplink.CloseReason_CLOSE_REASON_DUPLICATE_SESSION, closed.Reason)
	requireReplacementAck(t, b)

	// AM công bố thu hồi khẩn cấp sau commit. Đọc topic để kiểm đúng dạng
	// thông báo, kể cả khi vòng nạp danh sách cũng đã đóng B.
	_, err = client.EmergencyRevokeCertificate(t.Context(), target)
	require.NoError(t, err)
	readReplacementDownlink(t, notices, id.AgentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_CERTIFICATE_REVOKED, marker)
	requireReplacementClose(t, b, uplink.CloseReason_CLOSE_REASON_CERT_REVOKED)
	// A không còn giữ stream nhưng phải nạp sê-ri từ tín hiệu để chặn tải gói.
	cert := id.TLSCertificate()
	pkgClient := agentsim.PackageClient(gatewayA.simConfig(""), &cert)
	t.Cleanup(pkgClient.CloseIdleConnections)
	pkgURL := agentsim.PackageURL(gatewayA.simConfig(""), labPackage)
	require.Eventually(t, func() bool {
		return getPackage(t, pkgClient, pkgURL, "").status == http.StatusForbidden
	}, 8*time.Second, 60*time.Millisecond)

}

// replacementGateway dựng tiến trình Gateway thử với ID riêng và đợi
// worker nhả client Kafka trước khi test huỷ kết nối mTLS tới Management.
func replacementGateway(t *testing.T, l *lab, opts agentgateway.Options, broker string, interval time.Duration) *lab {
	t.Helper()
	if opts.Log == nil {
		opts.Log = slog.New(slog.DiscardHandler)
	}
	identity := loadInternalIdentity(t, l.internalIdentities, mtls.AgentGateway)
	conn, err := agentgateway.DialAgentManagement(l.managementConfig.GRPCAddr, identity)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	switch rpc := opts.AgentManagement.(type) {
	case checkRPC:
		rpc.ClientConnInterface = conn // Giữ điều khiển lỗi trên một đường mTLS riêng.
		opts.AgentManagement = rpc
	case *lostExceptionReports:
		rpc.ClientConnInterface = conn
	default:
		opts.AgentManagement = conn
	}

	opts.Revocations = agentgateway.NewRevocationList(conn, agentgateway.RevocationOptions{
		PollInterval: time.Minute, ReloadInterval: time.Minute, // Trong bài kiểm, chỉ tin Kafka yêu cầu nạp ngay.
		MaxStaleness: 2 * time.Minute, CallTimeout: time.Second, Log: opts.Log,
	})
	revCtx, stopRevocations := context.WithCancel(t.Context())
	revDone := make(chan struct{})
	go func() {
		defer close(revDone)
		opts.Revocations.Run(revCtx)
	}()
	t.Cleanup(func() { stopRevocations(); <-revDone })
	require.Eventually(t, func() bool { return opts.Revocations.Ready(t.Context()) == nil }, 8*time.Second, 20*time.Millisecond)

	consumer, err := agentgateway.NewDownlinkConsumer([]string{broker})
	require.NoError(t, err)
	opts.SessionChecks = agentgateway.NewSessionChecks(opts.AgentManagement, opts.InstanceID, opts.AgentManagementTimeout, opts.Log)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		opts.SessionChecks.Run(ctx, consumer, interval, opts.Revocations)
	}()
	t.Cleanup(func() { cancel(); <-done; consumer.Close() })
	publisher, err := agentgateway.NewStatusPublisher([]string{broker}, agentpresencecontract.Topic, opts.InstanceID, opts.Log)
	require.NoError(t, err)
	t.Cleanup(func() {
		flush, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		require.NoError(t, publisher.Close(flush))
	})
	opts.StatusPublisher = publisher
	addr, stop, crash := serveLabGatewayWithCrash(t, opts)
	return &lab{gatewayAddr: addr, caPool: l.caPool, gatewayOptions: opts, stopGateway: stop, crashGateway: crash}
}

// sendDownlink phát lại một thông báo rút gọn, cùng khuôn dạng với runtime.
func sendDownlink(ctx context.Context, bus *kgo.Client, agentID string) (int64, error) {
	value, err := proto.Marshal(&am.AgentDownlink{AgentId: agentID, Kind: am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_SESSION_REPLACED})
	if err != nil {
		return 0, err
	}
	record := &kgo.Record{Topic: agentpresencecontract.DownlinkTopic, Key: []byte(agentID), Value: value}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	err = bus.ProduceSync(ctx, record).FirstErr()
	return record.Offset, err
}

// requireReplacementAck gửi một lô KT-05 qua stream còn hiệu lực và đọc ACK.
func requireReplacementAck(t *testing.T, stream uplink.AgentSession_ConnectClient) {
	t.Helper()
	items, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)
	require.NoError(t, stream.Send(batchFrame(1, 3, mustPayload(t, items))))
	frame, err := stream.Recv()
	require.NoError(t, err)
	require.NotNil(t, frame.GetAck())
	require.EqualValues(t, 3, frame.GetAck().GetReceived().GetAckedSeq())
}

// requireReplacementAlive thăm stream còn mở mà không hỏi Agent Management:
// lô sai count bị Gateway trả Reject INVALID_BATCH trước bước giữ chỗ, nên
// phiên đã bị thay ở Agent Management vẫn trả lời nếu stream chưa bị đóng.
//
// Tham số:
//   - stream: stream của phiên cần thăm.
func requireReplacementAlive(t *testing.T, stream uplink.AgentSession_ConnectClient) {
	t.Helper()
	items, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)
	// count 4 với ba phần tử: sai cấu trúc, Gateway từ chối ở bước 1.
	require.NoError(t, stream.Send(batchFrame(1, 4, mustPayload(t, items))))
	frame, err := stream.Recv()
	require.NoError(t, err)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_INVALID_BATCH, frame.GetReject().GetCode(), "stream đã đóng: %v", frame)
}

// checkRPC quan sát hay làm chậm đúng lời gọi qua kết nối mTLS thật.
type checkRPC struct {
	grpc.ClientConnInterface
	invoke func(context.Context, string, any, any, error) error
}

func (c checkRPC) Invoke(ctx context.Context, method string, req, out any, opts ...grpc.CallOption) error {
	err := c.ClientConnInterface.Invoke(ctx, method, req, out, opts...)
	return c.invoke(ctx, method, req, out, err)
}

func observeReplacementChecks(conn grpc.ClientConnInterface, checks *atomic.Int32) checkRPC {
	return checkRPC{ClientConnInterface: conn, invoke: func(_ context.Context, method string, _, _ any, err error) error {
		if method == am.AgentManagementService_CheckSessions_FullMethodName && err == nil {
			checks.Add(1)
		}
		return err
	}}
}

func readReplacementPresence(t *testing.T, bus *kgo.Client, agentID, gatewayID string, kind am.AgentPresenceKind) *am.AgentPresenceObservation {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	for {
		fetches := bus.PollRecords(ctx, 1)
		require.NoError(t, fetches.Err())
		for record := range fetches.RecordsAll() {
			if record.Topic != agentpresencecontract.Topic || string(record.Key) != gatewayID {
				continue
			}
			var notice am.AgentPresence
			require.NoError(t, proto.Unmarshal(record.Value, &notice))
			for _, observation := range notice.GetObservations() {
				if notice.GetKind() == kind && observation.GetSession().GetAgentId() == agentID {
					return observation
				}
			}
		}
	}
}

func readReplacementDownlink(t *testing.T, bus *kgo.Client, agentID string, kind am.AgentDownlinkKind, after int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	for {
		fetches := bus.PollRecords(ctx, 1)
		require.NoError(t, fetches.Err())
		for record := range fetches.RecordsAll() {
			if record.Topic != agentpresencecontract.DownlinkTopic || string(record.Key) != agentID || record.Offset <= after {
				continue
			}
			var notice am.AgentDownlink
			require.NoError(t, proto.Unmarshal(record.Value, &notice))
			if notice.GetKind() == kind {
				require.Equal(t, agentID, notice.GetAgentId())
				require.Empty(t, notice.ProtoReflect().GetUnknown())
				return
			}
		}
	}
}

// replacementPresenceApplied đợi nhóm xử lý trạng thái đã ghi offset
// sau bản tin, thay vì đoán thời gian consumer ghi PostgreSQL.
func replacementPresenceApplied(ctx context.Context, bus *kgo.Client, offset int64) bool {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	req := kmsg.NewPtrOffsetFetchRequest()
	req.Group = "edr-agent-management-presence-v1"
	req.Topics = []kmsg.OffsetFetchRequestTopic{{Topic: agentpresencecontract.Topic, Partitions: []int32{0}}}
	resp, err := req.RequestWith(ctx, bus)
	return err == nil && len(resp.Topics) == 1 && len(resp.Topics[0].Partitions) == 1 &&
		resp.Topics[0].Partitions[0].Offset > offset
}

func requireReplacementClose(t *testing.T, stream uplink.AgentSession_ConnectClient, reason uplink.CloseReason) {
	t.Helper()
	frame, err := stream.Recv()
	require.NoError(t, err)
	require.Equal(t, reason, frame.GetSessionClosed().GetReason())
	_, err = stream.Recv()
	require.ErrorIs(t, err, io.EOF)
}

// TestAgentReplacementReconciliation bỏ phát agent.downlink ở Management.
// Hai Gateway vẫn chạy với broker thật. Chỉ đối soát định kỳ có thể đóng A
// và B; lỗi của RPC, phản hồi sai hoặc quá hạn phải giữ stream đang chạy.
func TestAgentReplacementReconciliation(t *testing.T) {
	broker := enrollmentAlertBroker(t)
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	opts := l.gatewayOptions
	opts.InstanceID = "fallback-a"
	opts.AgentManagementTimeout = time.Second
	var phase atomic.Int32
	const (
		rpcFailure = iota
		invalidReply
		expiredReply
		delayedReply
	)
	exercised := make(chan int32, 1)
	release := make(chan struct{})
	opts.AgentManagement = checkRPC{ClientConnInterface: l.agentManagement, invoke: func(ctx context.Context, method string, _, out any, err error) error {
		if err != nil || method != am.AgentManagementService_CheckSessions_FullMethodName {
			return err
		}
		resp := out.(*am.CheckSessionsResponse)
		if len(resp.GetChecks()) != 1 || resp.GetChecks()[0].GetStanding() != am.SessionStanding_SESSION_STANDING_REPLACED {
			return nil
		}
		step := phase.Load()
		if step == expiredReply {
			// Mô phỏng trung gian trả kết quả sau khi hạn chờ cục bộ đã hết.
			<-ctx.Done()
		}
		select {
		case exercised <- step:
		default:
		}
		switch step {
		case rpcFailure:
			return status.Error(codes.Unavailable, "đường đối soát tạm ngắt")
		case invalidReply:
			resp.Checks = append(resp.Checks, resp.Checks[0])
		case delayedReply:
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	}}
	const interval = 90 * time.Millisecond
	gatewayA := replacementGateway(t, l, opts, broker, interval)
	opts.InstanceID = "fallback-b"
	opts.AgentManagement = l.agentManagement
	gatewayB := replacementGateway(t, l, opts, broker, interval)
	a := silentSession(t, gatewayA, id, st)
	b := silentSession(t, gatewayB, id, st)
	waitCheck := func(step int32) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		for {
			select {
			case got := <-exercised:
				if got == step {
					return
				}
			case <-ctx.Done():
				t.Fatalf("Gateway chưa đối soát ở bước %d", step)
			}
		}
	}
	for step := int32(rpcFailure); step <= expiredReply; step++ {
		phase.Store(step)
		waitCheck(step)
		// A đã bị B thay ở Agent Management nên lô thật của A nhận REPLACED
		// ngay khi giữ chỗ (06.1 bước 2). Bài này chỉ hỏi đối soát có đóng A
		// không, nên thăm A bằng lô Gateway tự từ chối.
		requireReplacementAlive(t, a)
	}
	requireReplacementAck(t, b)

	// Khi kết quả về, Gateway A đã giữ cả C của cùng Agent. A cũ mới là
	// tham chiếu nằm trong lời gọi bị chặn; C không được nhận SessionClosed.
	phase.Store(delayedReply)
	waitCheck(delayedReply)
	c := silentSession(t, gatewayA, id, st)
	close(release)
	requireReplacementClose(t, a, uplink.CloseReason_CLOSE_REASON_REPLACED)
	requireReplacementClose(t, b, uplink.CloseReason_CLOSE_REASON_REPLACED)
	requireReplacementAck(t, c)
}

// TestAgentReplacementDelayedOpen giữ phản hồi mở A sau commit, trong lúc
// B mở qua Gateway thứ hai. A phải nhận SessionClosed ngay ở frame đầu tiên.
func TestAgentReplacementDelayedOpen(t *testing.T) {
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	opts := l.gatewayOptions
	opts.InstanceID = "slow-open"
	opened := make(chan struct{})
	release := make(chan struct{})
	opts.AgentManagement = checkRPC{ClientConnInterface: l.agentManagement, invoke: func(ctx context.Context, method string, _, _ any, err error) error {
		if err != nil || method != am.AgentManagementService_OpenSession_FullMethodName {
			return err
		}
		close(opened)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}}
	addr, _ := serveLabGateway(t, opts)
	gatewayA := &lab{gatewayAddr: addr, caPool: l.caPool}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	result := make(chan error, 1)
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	go func() {
		defer close(done)
		session, err := agentsim.OpenSession(ctx, gatewayA.simConfig(""), id, st)
		if session != nil {
			session.Close()
		}
		result <- err
	}()
	select {
	case <-opened:
	case <-ctx.Done():
		t.Fatal("Agent Management chưa commit phiên A")
	}
	b := silentSession(t, l, id, st)
	close(release)
	select {
	case err := <-result:
		var closed *agentsim.SessionClosedError
		require.ErrorAs(t, err, &closed)
		require.Equal(t, uplink.CloseReason_CLOSE_REASON_REPLACED, closed.Reason)
	case <-ctx.Done():
		t.Fatal("Gateway chưa trả phản hồi cho A")
	}
	requireReplacementAck(t, b)
}
