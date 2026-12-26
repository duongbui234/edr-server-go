package integration

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protowire"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

func TestTicket19RejectsCloneBeforeFirstSession(t *testing.T) {
	lab := startLab(t)
	id, st := enrolledAgent(t, lab, lab.createToken(t, 1))
	clone := id
	clone.InstallID = uuid.NewString()
	session, err := agentsim.OpenSession(context.Background(), lab.simConfig(""), clone, st)
	if session != nil {
		session.Close()
	}
	var denied *agentsim.SessionClosedError
	if !errors.As(err, &denied) || denied.Reason != uplinkv1.CloseReason_CLOSE_REASON_DUPLICATE_SESSION {
		t.Fatalf("bản sao: %v, cần DUPLICATE_SESSION", err)
	}
}

func TestTicket19OpenSessionInternalRejectsClone(t *testing.T) {
	lab := startLab(t)
	ctx := context.Background()
	agentID, groupID, tokenID, installID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	serial := agentID.String()[:8]
	if serial[0] == '0' {
		serial = "1" + serial
	}
	for _, seed := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO agent_group (group_id, name) VALUES ($1, $1::uuid::text)`, []any{groupID}},
		{`INSERT INTO enrollment_token (token_id, token_hash, group_id, max_uses, expires_at, created_by) VALUES ($1, decode(replace($1::uuid::text,'-','') || replace($1::uuid::text,'-',''), 'hex'), $2, 1, now()+interval '1 hour', 'test')`, []any{tokenID, groupID}},
		{`INSERT INTO machine (machine_id, guid_key, identity_status) VALUES ($1, $1::uuid::text, 'verified')`, []any{agentID}},
		{`INSERT INTO agent (agent_id, install_id, public_key_sha256, group_id, enrolled_with_token_id, machine_id, machine_guid, hostname, os_version, agent_version, enroll_response) VALUES ($1, $2, decode(repeat('ab', 32),'hex'), $3, $4, $1, $1::uuid::text, 'KT-05', 'Windows', '1.0', '')`, []any{agentID, installID, groupID, tokenID}},
		{`INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after) VALUES ($1, $2, now()-interval '1 hour', now()+interval '1 hour')`, []any{serial, agentID}},
	} {
		if _, err := managementOwnerDB.ExecContext(ctx, seed.query, seed.args...); err != nil {
			t.Fatal(err)
		}
	}
	request := &amv1.OpenSessionRequest{AgentId: agentID.String(), CertificateSerialHex: serial, GatewayInstanceId: "ticket-19-test",
		QueueEpoch: newQueueEpoch()} // Khuôn dạng đúng để tới bước kiểm bản cài.
	// Gắn trường theo số wire để ca đỏ chạy được trước khi sinh hợp đồng mới.
	wire := protowire.AppendTag(nil, 4, protowire.BytesType)
	wire = protowire.AppendString(wire, uuid.NewString())
	wire = protowire.AppendTag(wire, 5, protowire.BytesType)
	wire = protowire.AppendString(wire, agentID.String())
	request.ProtoReflect().SetUnknown(wire)
	_, err := amv1.NewAgentManagementServiceClient(lab.agentManagement).OpenSession(ctx, request)
	if status.Code(err) != codes.PermissionDenied || rpcerr.Reason(err) != "DUPLICATE_SESSION" {
		t.Fatalf("bản sao: %v, cần PERMISSION_DENIED/DUPLICATE_SESSION", err)
	}
}

func ticket19Dial(t *testing.T, l *lab, id agentsim.Identity) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient(l.gatewayAddr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		RootCAs: l.caPool, ServerName: "localhost", MinVersion: tls.VersionTLS13,
		Certificates: []tls.Certificate{id.TLSCertificate()},
	})))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func ticket19Hello(t *testing.T, conn *grpc.ClientConn, id agentsim.Identity, st *agentsim.State, install, guid string, want uplinkv1.CloseReason) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "agent-id", uuid.NewString(), "certificate-serial-hex", "abcd")
	epoch, err := st.QueueEpoch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := uplinkv1.NewAgentSessionClient(conn).Connect(ctx)
	if err != nil {
		return err
	}
	if err := stream.Send(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_Hello{Hello: &uplinkv1.Hello{
		InstallId: install, MachineGuid: guid, QueueEpoch: epoch, AgentVersion: "ticket19",
	}}}); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	frame, err := stream.Recv()
	if err != nil {
		return err
	}
	if want == uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED {
		if frame.GetHelloResult() == nil {
			t.Fatalf("cần HelloResult, nhận %v", frame)
		}
	} else if frame.GetSessionClosed() == nil || frame.GetSessionClosed().GetReason() != want {
		t.Fatalf("cần SessionClosed %v, nhận %v", want, frame)
	}
	return nil
}

func TestTicket19GatewayIdentityMatrix(t *testing.T) {
	ctx := t.Context()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	stored := l.storedAgent(t, id.AgentID)
	conn := ticket19Dial(t, l, id)
	call := func(install, guid string, want uplinkv1.CloseReason) {
		t.Helper()
		if err := ticket19Hello(t, conn, id, st, install, guid, want); err != nil {
			t.Fatal(err)
		}
	}
	clone := uplinkv1.CloseReason_CLOSE_REASON_DUPLICATE_SESSION
	ok := uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := managementOwnerDB.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	call(id.InstallID, "", clone)
	call(uuid.NewString(), stored.machineGUID, clone)
	call("bad-id", stored.machineGUID, uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR)
	call(strings.ToUpper(id.InstallID), "\t"+strings.ToUpper(stored.machineGUID)+"\n", ok)
	s := openSession(t, l, id, st)
	// Hello bị từ chối rollback cả giao dịch mở phiên: mốc vẫn 0.
	if acked, _ := agentsim.ReceivedOf(s.Hello, uplinkv1.Stream_STREAM_TELEMETRY); acked != 0 {
		t.Fatalf("HelloResult sau các Hello bị từ chối báo mốc %d, mong đợi 0", acked)
	}
	enqueueKT05(t, st)
	if f, err := s.Flush(ctx); err != nil || f.AckedSeq != 3 {
		t.Fatalf("Flush: %+v, %v", f, err)
	}
	call(id.InstallID, uuid.NewString(), clone)
	call(uuid.NewString(), stored.machineGUID, clone)
	// Mốc giữ 3 sau các Hello bị từ chối: lô 4–6 được Ack tới 6, không SEQ_GAP.
	enqueueKT05(t, st)
	if f, err := s.Flush(ctx); err != nil || f.AckedSeq != 6 {
		t.Fatalf("Flush sau từ chối: %+v, %v", f, err)
	}
	s.Close()
	call(id.InstallID, uuid.NewString(), clone)
	call(uuid.NewString(), stored.machineGUID, clone)
	exec(`UPDATE agent SET lifecycle = 'lost' WHERE agent_id = $1`, id.AgentID)
	call(id.InstallID, uuid.NewString(), clone)
	call(uuid.NewString(), stored.machineGUID, clone)
	if lifecycle := l.storedAgent(t, id.AgentID).lifecycle; lifecycle != "lost" {
		t.Fatalf("vòng đời sau từ chối = %s", lifecycle)
	}
	call(id.InstallID, stored.machineGUID, ok)
	// Tám lần từ chối trong cùng một giờ chỉ để lại một cảnh báo nghi nhân bản
	// (loại trùng theo Agent), vẫn bền vững dù phiên bị từ chối.
	var count, distinctIDs int
	var occurrenceID uuid.UUID
	if err := managementOwnerDB.QueryRowContext(ctx, `SELECT count(*), count(DISTINCT occurrence_id), min(occurrence_id::text) FROM agent_alert_outbox WHERE kind = 'agent.clone_suspected' AND agent_id = $1 AND published_at IS NULL AND occurred_at <= clock_timestamp()`, id.AgentID).Scan(&count, &distinctIDs, &occurrenceID); err != nil || count != 1 || distinctIDs != 1 {
		t.Fatalf("outbox: %d dòng, %d ID, lỗi %v", count, distinctIDs, err)
	}
	l.stopAgentManagement()
	var durableID uuid.UUID
	if err := managementOwnerDB.QueryRowContext(ctx, `SELECT occurrence_id FROM agent_alert_outbox WHERE occurrence_id = $1`, occurrenceID).Scan(&durableID); err != nil || durableID != occurrenceID {
		t.Fatalf("outbox sau khi dừng AM: %s, %v", durableID, err)
	}
	l.restartAgentManagement(t)
	exec(`UPDATE machine SET identity_status = 'legacy_missing_guid', guid_key = NULL WHERE machine_id = (SELECT machine_id FROM agent WHERE agent_id = $1)`, id.AgentID)
	call(id.InstallID, "", ok)
	call(id.InstallID, uuid.NewString(), ok)
	call(uuid.NewString(), "", clone)
	var guid sql.NullString
	if err := managementOwnerDB.QueryRowContext(ctx, `SELECT guid_key FROM machine JOIN agent USING(machine_id) WHERE agent_id = $1`, id.AgentID).Scan(&guid); err != nil || guid.Valid {
		t.Fatalf("GUID cũ bị sửa qua Hello: %v, %v", guid, err)
	}
	// Đẩy cảnh báo đã có ra ngoài cửa sổ loại trùng một giờ, để lần từ chối
	// dưới phải ghi dòng mới và gặp lỗi quyền INSERT.
	exec(`UPDATE agent_alert_outbox SET occurred_at = occurred_at - interval '61 minutes' WHERE agent_id = $1 AND kind = 'agent.clone_suspected'`, id.AgentID)
	exec(`REVOKE INSERT ON agent_alert_outbox FROM agent_management_runtime`)
	defer exec(`GRANT INSERT ON agent_alert_outbox TO agent_management_runtime`)
	call(uuid.NewString(), "", uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE)
	call(id.InstallID, "", ok)
	exec(`UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1`, id.AgentID)
	call(id.InstallID, "", uplinkv1.CloseReason_CLOSE_REASON_UNENROLLED)
	l.revoke(t, id.AgentID)
	_, err := amv1.NewAgentManagementServiceClient(l.agentManagement).OpenSession(ctx, &amv1.OpenSessionRequest{
		AgentId: id.AgentID, InstallId: uuid.NewString(), CertificateSerialHex: stored.serialHex, GatewayInstanceId: "ticket19",
		QueueEpoch: newQueueEpoch(), // Khuôn dạng đúng để tới bước kiểm vòng đời.
	})
	// Vòng đời đứng trước thu hồi (LLD 9.7 mục 3.3), và cả hai đứng trước việc so bản cài.
	if status.Code(err) != codes.PermissionDenied || rpcerr.Reason(err) != "UNENROLLED" {
		t.Fatalf("AM phải ưu tiên vòng đời đã kết thúc: %v", err)
	}
}

func TestTicket19ShortCertificateLifetime(t *testing.T) {
	l := startLabWith(t, labOptions{ticket19CertTTL: 5 * time.Second})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	stored := l.storedAgent(t, id.AgentID)
	conn := ticket19Dial(t, l, id)
	if err := ticket19Hello(t, conn, id, st, id.InstallID, stored.machineGUID, uplinkv1.CloseReason_CLOSE_REASON_UNSPECIFIED); err != nil {
		t.Fatal(err)
	}
	wait := time.Until(stored.notAfter.Add(100 * time.Millisecond))
	if wait > 6*time.Second {
		t.Fatalf("chứng chỉ test quá dài: %v", wait)
	}
	time.Sleep(wait)
	// TLS của kết nối cũ đã bắt tay khi chứng chỉ còn hạn. AM chặn stream mới, nhưng không nói UNENROLLED: ngoài thời hạn
	// theo giờ server có thể chỉ là đồng hồ server sai (LLD 9.7 Đ10).
	if err := ticket19Hello(t, conn, id, st, id.InstallID, stored.machineGUID, uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE); err != nil {
		t.Fatal(err)
	}
	// Bắt tay mới bị chặn tại TLS, trước khi đọc Hello.
	fresh := ticket19Dial(t, l, id)
	if err := ticket19Hello(t, fresh, id, st, id.InstallID, stored.machineGUID, 0); status.Code(err) != codes.Unavailable {
		t.Fatalf("chứng chỉ hết hạn khi bắt tay: %v, cần UNAVAILABLE", err)
	}
}
