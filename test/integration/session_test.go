package integration

import (
	"context"
	"crypto/tls"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// kt05Seed: seed của kịch bản KT-05 trong test, như mặc định của edr-agent-sim.
const kt05Seed = 5

// KT-05: agent giả lập đăng ký, gửi ba lần đăng nhập sai trong một lô và
// nhận Ack; server lưu mốc 3 cho đúng agent đó. Chạy lại (tiến trình mới,
// cùng tệp trạng thái) thì HelloResult báo mốc 3 và agent gửi tiếp từ số 4,
// không gửi lại ba bản ghi đã Ack.
func TestKT05ReceivesAck(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	sim := lab.simConfig(lab.createToken(t, 1))
	path := filepath.Join(t.TempDir(), "agent.db")

	first := runKT05WithStateFile(t, sim, path)
	if !first.Enrolled {
		t.Fatal("lần chạy đầu phải Enroll")
	}
	want := agentsim.FlushResult{Batches: 1, Acked: 3, AckedSeq: 3}
	if first.Received != 0 || first.Flush != want {
		t.Fatalf("lần chạy đầu: HelloResult báo %d, %+v, mong đợi 0, %+v", first.Received, first.Flush, want)
	}

	second := runKT05WithStateFile(t, sim, path)
	want = agentsim.FlushResult{Batches: 1, Acked: 3, AckedSeq: 6}
	// Mốc 3 trong HelloResult của lần chạy hai là mốc server đã lưu bền.
	if second.Enrolled || second.AgentID != first.AgentID || second.Received != 3 || second.Flush != want {
		t.Fatalf("lần chạy hai: %+v, mong đợi cùng agent, %+v", second, want)
	}
}

// agent_id chỉ lấy từ chứng chỉ: Hello khai install_id của B trên chứng chỉ
// A bị từ chối. Phiên hợp lệ của A vẫn gửi được lô; HelloResult của B vẫn
// báo mốc 0.
func TestSessionAgentIDComesFromCertificate(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 2)
	agentA, stA := enrolledAgent(t, lab, token)
	agentB, stB := enrolledAgent(t, lab, token)

	session := openSession(t, lab, agentA, stA)
	pretendB := agentA
	pretendB.InstallID = agentB.InstallID
	ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
	defer cancel()
	clone, err := agentsim.OpenSession(ctx, lab.simConfig(""), pretendB, stA)
	if clone != nil {
		clone.Close()
	}
	var denied *agentsim.SessionClosedError
	if !errors.As(err, &denied) || denied.Reason != uplinkv1.CloseReason_CLOSE_REASON_DUPLICATE_SESSION {
		t.Fatalf("chứng chỉ A và install_id của B: %v, mong đợi DUPLICATE_SESSION", err)
	}
	enqueueKT05(t, stA)
	if _, err := session.Flush(context.Background()); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	session.Close()
	if acked := helloTelemetry(t, lab, agentA, stA); acked != 3 {
		t.Fatalf("HelloResult của agent A báo mốc %d, mong đợi 3", acked)
	}
	if acked := helloTelemetry(t, lab, agentB, stB); acked != 0 {
		t.Fatalf("HelloResult của agent B báo mốc %d: server ghi theo install_id trong Hello", acked)
	}
}

// Chứng chỉ agent do CA khác ký bị Gateway cắt ngay lúc bắt tay, không tới
// được Connect: cả khi agent giả lập tự gửi (CA lab nào cũng tên "EDR Server
// Internal CA" nên client Go coi là khớp CA Gateway liệt kê) lẫn khi client
// ép gửi bất kể CA Gateway liệt kê.
func TestCertificateFromAnotherCAIsRejected(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	otherLab := startLab(t)
	foreign, st := enrolledAgent(t, otherLab, otherLab.createToken(t, 1))

	// UNAVAILABLE: kết nối hỏng ở tầng TLS. UNAUTHENTICATED nghĩa là bắt tay
	// đã qua (không chứng chỉ) và lỗi đến từ Gateway: sai.
	_, err := agentsim.OpenSession(context.Background(), lab.simConfig(""), foreign, st)
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("agent giả lập dùng chứng chỉ CA lạ: lỗi = %v, mong đợi UNAVAILABLE do bắt tay thất bại", err)
	}

	cert := foreign.TLSCertificate()
	conn, err := grpc.NewClient(lab.gatewayAddr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		RootCAs:    lab.caPool,
		ServerName: "localhost",
		MinVersion: tls.VersionTLS13,
		// Ép gửi chứng chỉ bất kể CA Gateway liệt kê, như client sửa đổi.
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &cert, nil },
	})))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := uplinkv1.NewAgentSessionClient(conn).Connect(ctx)
	if err == nil {
		_, err = stream.Recv()
	}
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("ép gửi chứng chỉ CA lạ: lỗi = %v, mong đợi UNAVAILABLE do bắt tay thất bại", err)
	}
}

// Lô hỏng nhận Reject INVALID_BATCH, phiên vẫn mở và lô hợp lệ sau đó nhận
// Ack (06.1, "Lỗi và hành vi reconnect").
func TestInvalidBatchIsRejected(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, st := enrolledAgent(t, lab, lab.createToken(t, 1))
	session := openSession(t, lab, id, st)
	items, err := agentsim.KT05Records(kt05Seed)
	if err != nil {
		t.Fatal(err)
	}
	valid := batchFrame(1, 3, mustPayload(t, items))

	cases := map[string]*uplinkv1.AgentFrame{
		"count không khớp payload":   batchFrame(1, 2, mustPayload(t, items)),
		"payload không giải mã được": batchFrame(1, 1, []byte{0xff, 0xff, 0xff}),
		"first_seq bằng 0":           batchFrame(0, 3, mustPayload(t, items)),
	}
	for name, frame := range cases {
		reply, err := session.Send(frame)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if code := reply.GetReject().GetCode(); code != uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH {
			t.Fatalf("%s: trả %v, mong đợi Reject INVALID_BATCH", name, reply)
		}
	}
	reply, err := session.Send(valid)
	if err != nil {
		t.Fatal(err)
	}
	if got := reply.GetAck().GetReceived().GetAckedSeq(); got != 3 {
		t.Fatalf("lô hợp lệ sau lô hỏng: trả %v, mong đợi Ack 3", reply)
	}
}

// Lô bắt đầu sau mốc + 1 nhận Reject SEQ_GAP kèm expected_seq = mốc + 1, mốc
// giữ nguyên; gửi lại từ expected_seq thì nhận Ack (06.1, ca "gửi lô bắt đầu
// từ 43 khi mốc còn 41").
func TestBatchAfterGapIsRejected(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, st := enrolledAgent(t, lab, lab.createToken(t, 1))
	session := openSession(t, lab, id, st)
	items, err := agentsim.KT05Records(kt05Seed)
	if err != nil {
		t.Fatal(err)
	}

	reply, err := session.Send(batchFrame(5, 3, mustPayload(t, items)))
	if err != nil {
		t.Fatal(err)
	}
	reject := reply.GetReject()
	if reject.GetCode() != uplinkv1.RejectCode_REJECT_CODE_SEQ_GAP || reject.GetExpectedSeq() != 1 {
		t.Fatalf("lô từ 5 khi mốc 0: trả %v, mong đợi SEQ_GAP expected_seq=1", reply)
	}
	// Mốc giữ 0: gửi lại từ 1 được giữ chỗ và Ack đúng 3, không phải mốc khác.
	reply, err = session.Send(batchFrame(1, 3, mustPayload(t, items)))
	if err != nil {
		t.Fatal(err)
	}
	if got := reply.GetAck().GetReceived().GetAckedSeq(); got != 3 {
		t.Fatalf("gửi lại từ expected_seq: trả %v, mong đợi Ack 3", reply)
	}
}

// HelloResult báo chu kỳ heartbeat. Agent giả lập tự gửi Heartbeat theo chu
// kỳ đó nên phiên còn mở quá 3 chu kỳ không có lô; phiên im lặng (không gửi
// gì sau Hello) bị Gateway đóng sau 3 chu kỳ.
func TestHeartbeatKeepsSessionOpen(t *testing.T) {
	t.Parallel()
	lab := startLabWith(t, labOptions{heartbeat: time.Second})
	token := lab.createToken(t, 2)

	idAlive, stAlive := enrolledAgent(t, lab, token)
	alive := openSession(t, lab, idAlive, stAlive)
	if got := alive.Hello.GetHeartbeatIntervalSeconds(); got != 1 {
		t.Fatalf("HelloResult.heartbeat_interval_seconds = %d, mong đợi 1", got)
	}
	idSilent, stSilent := enrolledAgent(t, lab, token)
	silent := silentSession(t, lab, idSilent, stSilent)

	// 4,5 giây, quá 3 chu kỳ, không gửi lô nào.
	time.Sleep(4500 * time.Millisecond)
	enqueueKT05(t, stAlive)
	if _, err := alive.Flush(context.Background()); err != nil {
		t.Fatalf("phiên có heartbeat tự động bị đóng: %v", err)
	}
	// Gateway đã đóng phiên im lặng từ giây thứ 3, nên lỗi phải về ngay;
	// chờ tới sessionTimeout nghĩa là lỗi đến từ hạn của test, không từ Gateway.
	start := time.Now()
	_, err := silent.Recv()
	if status.Code(err) != codes.DeadlineExceeded || time.Since(start) > 2*time.Second {
		t.Fatalf("phiên im lặng 4,5 giây: lỗi = %v sau %s, mong đợi Gateway đã trả DEADLINE_EXCEEDED", err, time.Since(start))
	}
}

// Agent Management không chạy lúc mở phiên: agent nhận SessionClosed
// SERVER_UNAVAILABLE kèm retry_after_ms (06.1, "Lỗi và hành vi reconnect").
func TestOpenSessionReportsServerUnavailableWhenAgentManagementIsDown(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, st := enrolledAgent(t, lab, lab.createToken(t, 1))
	lab.stopAgentManagement()

	ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
	defer cancel()
	_, err := agentsim.OpenSession(ctx, lab.simConfig(""), id, st)
	var closed *agentsim.SessionClosedError
	if !errors.As(err, &closed) || closed.Reason != uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE || closed.RetryAfter <= 0 {
		t.Fatalf("mở phiên khi Agent Management dừng: lỗi = %v, mong đợi SessionClosed SERVER_UNAVAILABLE có thời gian chờ", err)
	}
}

// Gateway dừng có kế hoạch: phiên đang mở nhận SessionClosed SERVER_SHUTDOWN
// kèm thời gian chờ, thay vì bị cắt ngang (06.1).
func TestGatewayShutdownClosesSession(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, st := enrolledAgent(t, lab, lab.createToken(t, 1))
	session := openSession(t, lab, id, st)

	stopped := make(chan struct{})
	go func() { lab.stopGateway(); close(stopped) }()
	_, err := session.Send(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_Heartbeat{Heartbeat: &uplinkv1.Heartbeat{}}})
	var closed *agentsim.SessionClosedError
	if !errors.As(err, &closed) || closed.Reason != uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN || closed.RetryAfter <= 0 {
		t.Fatalf("Gateway dừng: lỗi = %v, mong đợi SessionClosed SERVER_SHUTDOWN có thời gian chờ", err)
	}
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("Gateway không dừng hẳn sau khi đóng phiên")
	}
}

// runKT05WithStateFile mở tệp trạng thái, chạy KT-05 rồi đóng tệp, như một
// lần chạy "edr-agent-sim kt05".
//
// Tham số:
//   - t:    test đang chạy; lỗi nào cũng làm test dừng.
//   - sim:  cấu hình agent giả lập trỏ vào lab (lab.simConfig).
//   - path: tệp trạng thái, giữ qua các lần gọi để giả lập restart.
//
// Trả báo cáo của RunKT05.
func runKT05WithStateFile(t *testing.T, sim agentsim.Config, path string) agentsim.KT05Report {
	t.Helper()
	st, err := agentsim.OpenState(context.Background(), path)
	if err != nil {
		t.Fatalf("mở trạng thái: %v", err)
	}
	defer func() { _ = st.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
	defer cancel()
	report, err := agentsim.RunKT05(ctx, sim, st, kt05Seed)
	if err != nil {
		t.Fatalf("KT-05: %v", err)
	}
	return report
}

// enrolledAgent đăng ký một máy giả lập mới bằng token.
//
// Tham số:
//   - t:     test đang chạy.
//   - lab:   lab đích.
//   - token: token đăng ký còn lượt.
//
// Trả định danh và trạng thái (tệp tạm, đóng khi test xong).
func enrolledAgent(t *testing.T, lab *lab, token string) (agentsim.Identity, *agentsim.State) {
	t.Helper()
	st := openState(t)
	id, _, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(token), st)
	if err != nil {
		t.Fatalf("Enroll: %v", err)
	}
	return id, st
}

// sessionTimeout: hạn sống của mọi phiên trong test. Gateway sai mà không
// bao giờ trả lời thì Recv của test hết hạn và test báo đỏ, thay vì treo tới
// hạn 10 phút của go test.
const sessionTimeout = 30 * time.Second

// openSession mở phiên cho id, sống tối đa sessionTimeout; t.Cleanup đóng phiên.
//
// Tham số:
//   - t:   test đang chạy.
//   - lab: lab đích.
//   - id:  định danh đã đăng ký.
//   - st:  trạng thái của máy giả lập (epoch, mốc, hàng đợi).
//
// Trả phiên đã nhận HelloResult, có vòng heartbeat tự động.
func openSession(t *testing.T, lab *lab, id agentsim.Identity, st *agentsim.State) *agentsim.Session {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
	t.Cleanup(cancel)
	session, err := agentsim.OpenSession(ctx, lab.simConfig(""), id, st)
	if err != nil {
		t.Fatalf("mở phiên: %v", err)
	}
	t.Cleanup(session.Close)
	return session
}

// helloTelemetry mở một phiên mới bằng định danh và trạng thái của agent rồi
// trả mốc telemetry server báo trong HelloResult (06.1: Agent đọc mốc của
// server qua HelloResult; ADR 0010: mốc do Agent Management lưu). Phiên mới
// thay phiên đang mở của agent, nên chỉ gọi khi phiên cũ đã xong việc.
//
// Tham số:
//   - lab:   lab đang chạy.
//   - id, st: định danh và trạng thái của agent giả lập.
//
// Trả mốc telemetry; dừng test khi không mở được phiên hay thiếu mốc.
func helloTelemetry(t *testing.T, lab *lab, id agentsim.Identity, st *agentsim.State) int64 {
	t.Helper()
	session := openSession(t, lab, id, st)
	defer session.Close()
	acked, ok := agentsim.ReceivedOf(session.Hello, uplinkv1.Stream_STREAM_TELEMETRY)
	if !ok {
		t.Fatal("HelloResult thiếu mốc telemetry")
	}
	return acked
}

// enqueueKT05 xếp ba bản ghi KT-05 (seed kt05Seed) vào hàng đợi telemetry.
//
// Tham số:
//   - t:  test đang chạy.
//   - st: trạng thái của máy giả lập.
func enqueueKT05(t *testing.T, st *agentsim.State) {
	t.Helper()
	items, err := agentsim.KT05Records(kt05Seed)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.Enqueue(context.Background(), uplinkv1.Stream_STREAM_TELEMETRY, items); err != nil {
		t.Fatal(err)
	}
}

// mustPayload ghép các TelemetryItemV1 đã mã hoá thành TelemetryBatchV1.
//
// Tham số:
//   - t:     test đang chạy.
//   - items: bản ghi đã mã hoá (KT05Records).
//
// Trả byte của TelemetryBatchV1.
func mustPayload(t *testing.T, items [][]byte) []byte {
	t.Helper()
	batch := &uplinkv1.TelemetryBatchV1{}
	for _, raw := range items {
		item := &uplinkv1.TelemetryItemV1{}
		if err := proto.Unmarshal(raw, item); err != nil {
			t.Fatal(err)
		}
		batch.Events = append(batch.Events, item)
	}
	out, err := proto.Marshal(batch)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// batchFrame dựng frame lô telemetry TelemetryBatchV1 tự chọn số, để test
// gửi được lô sai mà agent giả lập không tự tạo.
//
// Tham số:
//   - first:   first_seq của lô.
//   - count:   count ghi trong lô, có thể cố ý lệch với payload.
//   - payload: byte của TelemetryBatchV1, có thể cố ý hỏng.
func batchFrame(first int64, count uint32, payload []byte) *uplinkv1.AgentFrame {
	return &uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_Batch{Batch: &uplinkv1.UplinkBatch{
		Stream:         uplinkv1.Stream_STREAM_TELEMETRY,
		FirstSeq:       first,
		Count:          count,
		PayloadVersion: uplinkcontract.TelemetryPayloadV1,
		Payload:        payload,
	}}}
}

// silentSession mở phiên bằng chứng chỉ của id, gửi Hello, nhận HelloResult
// rồi không gửi gì nữa (không có vòng heartbeat như agentsim.Session), để
// thử Gateway đóng phiên im lặng.
//
// Tham số:
//   - t:   test đang chạy.
//   - lab: lab đích.
//   - id:  định danh đã đăng ký.
//   - st:  trạng thái của máy giả lập; chỉ lấy queue_epoch.
//   - supported: các loại lệnh Agent khai nhận được; bỏ trống là Agent bản cũ.
//
// Trả stream đã qua HelloResult; sống tối đa sessionTimeout.
func silentSession(t *testing.T, lab *lab, id agentsim.Identity, st *agentsim.State, supported ...uplinkv1.CommandKind) uplinkv1.AgentSession_ConnectClient {
	t.Helper()
	// Danh sách rỗng thì Gateway không bao giờ gửi frame Command.
	return rawSession(t, lab, id, st, &uplinkv1.Hello{SupportedCommands: supported})
}

// rawSession là silentSession với khai báo tuỳ ý: hello mang khả năng Agent khai, hàm này điền phần định danh
// (install_id, machine_guid, queue_epoch) rồi gửi. Bài thử tự gửi và tự đọc mọi frame sau HelloResult.
func rawSession(t *testing.T, lab *lab, id agentsim.Identity, st *agentsim.State, hello *uplinkv1.Hello) uplinkv1.AgentSession_ConnectClient {
	t.Helper()
	epoch, err := st.QueueEpoch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cert := id.TLSCertificate()
	conn, err := grpc.NewClient(lab.gatewayAddr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		RootCAs:      lab.caPool,
		ServerName:   "localhost",
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
	})))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
	t.Cleanup(cancel)
	stream, err := uplinkv1.NewAgentSessionClient(conn).Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	hello.InstallId = id.InstallID                                 // UUID mà agent đã dùng để đăng ký.
	hello.MachineGuid = lab.storedAgent(t, id.AgentID).machineGUID // GUID đã khai trong Enroll.
	hello.QueueEpoch = epoch                                       // Cùng hàng đợi của agent đã đăng ký.
	if err := stream.Send(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_Hello{Hello: hello}}); err != nil {
		t.Fatal(err)
	}
	reply, err := stream.Recv()
	if err != nil || reply.GetHelloResult() == nil {
		t.Fatalf("mở phiên im lặng: trả %v, lỗi %v", reply, err)
	}
	return stream
}

// agentManagementOutage: Agent Management vắng mặt đủ lâu để backoff nối lại
// mặc định của gRPC (1 s nhân 1,6 mỗi lần, tối đa 120 s) đẩy lần thử kế tiếp
// ra sau lúc nó lên lại vài giây.
const agentManagementOutage = 18 * time.Second

// Agent Management sập rồi lên lại (container khởi động lại): Gateway phục vụ
// agent lại trong vài giây, không phải chờ backoff nối lại tăng dần của gRPC
// (tới 2 phút), trong lúc đó mọi agent không mở được phiên.
func TestGatewayRecoversQuicklyAfterAgentManagementRestart(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, st := enrolledAgent(t, lab, lab.createToken(t, 1))

	lab.stopAgentManagement()
	time.Sleep(agentManagementOutage)
	lab.restartAgentManagement(t)

	restarted := time.Now()
	// Hạn: backoff tối đa của Gateway (2 s, cộng jitter 20 %) cộng thời gian
	// nối và mở phiên. Backoff mặc định của gRPC thường làm quá hạn này.
	deadline := restarted.Add(5 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		session, err := agentsim.OpenSession(ctx, lab.simConfig(""), id, st)
		cancel()
		if err == nil {
			session.Close()
			t.Logf("mở phiên được sau %s", time.Since(restarted).Round(100*time.Millisecond))
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("Agent Management đã lên lại %s mà Gateway vẫn chưa mở được phiên: %v", time.Since(restarted).Round(100*time.Millisecond), err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
