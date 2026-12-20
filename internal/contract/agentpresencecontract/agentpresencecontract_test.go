package agentpresencecontract

import (
	"testing"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// TestValidate kiểm khung dữ liệu ở ranh giới agent.status. Giờ quan sát sai
// vẫn được chuyển cho Agent Management để không bỏ qua việc đóng đúng phiên.
func TestValidate(t *testing.T) {
	observation := &amv1.AgentPresenceObservation{Session: &amv1.SessionRef{
		AgentId: "a5bea256-d73a-4e04-99b1-30455eb96d62", SessionId: "01dd87b6-042a-4026-9409-4519409ee1f9",
	}}
	event := &amv1.AgentPresence{GatewayInstanceId: "gateway-A", Kind: amv1.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED,
		Observations: []*amv1.AgentPresenceObservation{observation}}
	if err := Validate(event); err != nil {
		t.Fatal(err)
	}
	event.Observations = append(event.Observations, observation)
	if err := Validate(event); err == nil {
		t.Fatal("tin ngắt chứa hai phiên")
	}
	event.Kind = amv1.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS
	if err := Validate(event); err != nil {
		t.Fatal(err)
	}
}

// TestValidateRequiresCanonicalUUID kiểm agent_id và session_id chỉ được ở
// dạng chuẩn 36 ký tự chữ thường mà Gateway phát. uuid.Parse còn nhận dạng
// "urn:uuid:", ngoặc nhọn hay chữ hoa; PostgreSQL từ chối dạng urn, nên một
// bản tin như vậy sẽ làm consumer của Agent Management lỗi ở mọi lần thử.
func TestValidateRequiresCanonicalUUID(t *testing.T) {
	const canonical = "a5bea256-d73a-4e04-99b1-30455eb96d62"
	for _, id := range []string{
		"urn:uuid:" + canonical,
		"{" + canonical + "}",
		"A5BEA256-D73A-4E04-99B1-30455EB96D62",
		"a5bea256d73a4e0499b130455eb96d62",
	} {
		for _, field := range []string{"agent_id", "session_id"} {
			session := &amv1.SessionRef{AgentId: canonical, SessionId: canonical}
			if field == "agent_id" {
				session.AgentId = id
			} else {
				session.SessionId = id
			}
			event := &amv1.AgentPresence{GatewayInstanceId: "gateway-A", Kind: amv1.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS,
				Observations: []*amv1.AgentPresenceObservation{{Session: session}}}
			if err := Validate(event); err == nil {
				t.Errorf("%s = %q vẫn qua Validate", field, id)
			}
		}
	}
}

// TestValidateStatus kiểm khuôn dạng Status ở ranh giới agent.status: định
// danh chuẩn, epoch 16 byte, số từ 1, giờ nhận dương. Tên Máy và hàng đợi
// vắng vẫn hợp lệ (Agent chưa đo được).
func TestValidateStatus(t *testing.T) {
	valid := func() *amv1.AgentStatus {
		return &amv1.AgentStatus{
			GatewayInstanceId: "gateway-A",
			Session:           &amv1.SessionRef{AgentId: "a5bea256-d73a-4e04-99b1-30455eb96d62", SessionId: "01dd87b6-042a-4026-9409-4519409ee1f9"},
			InstallId:         "6f1b8f5e-1d0c-4c8e-9f3a-2b7d4e5c6a71",
			QueueEpoch:        make([]byte, QueueEpochBytes),
			RecordSeq:         1,
			ReceivedAtUnixMs:  1,
		}
	}
	if err := ValidateStatus(valid()); err != nil {
		t.Fatal(err)
	}
	for name, broken := range map[string]func(*amv1.AgentStatus){
		"gateway rỗng":    func(s *amv1.AgentStatus) { s.GatewayInstanceId = "" },
		"agent_id hoa":    func(s *amv1.AgentStatus) { s.Session.AgentId = "A5BEA256-D73A-4E04-99B1-30455EB96D62" },
		"thiếu phiên":     func(s *amv1.AgentStatus) { s.Session = nil },
		"install_id rỗng": func(s *amv1.AgentStatus) { s.InstallId = "" },
		"epoch 15 byte":   func(s *amv1.AgentStatus) { s.QueueEpoch = s.QueueEpoch[:15] },
		"số 0":            func(s *amv1.AgentStatus) { s.RecordSeq = 0 },
		"giờ nhận bằng 0": func(s *amv1.AgentStatus) { s.ReceivedAtUnixMs = 0 },
	} {
		status := valid()
		broken(status)
		if err := ValidateStatus(status); err == nil {
			t.Errorf("%s: Status sai mà vẫn hợp lệ", name)
		}
	}
}
