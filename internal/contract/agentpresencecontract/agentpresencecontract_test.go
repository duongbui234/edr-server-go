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
