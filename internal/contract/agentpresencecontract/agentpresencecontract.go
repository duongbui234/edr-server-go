// Package agentpresencecontract dùng chung cho agent.status và agent.downlink.
package agentpresencecontract

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

const (
	DownlinkTopic  = "agent.downlink"  // Topic báo thay phiên hoặc thu hồi để Gateway đi đối chiếu.
	Topic          = "agent.status"    // Topic kết nối, dùng một topic cấu hình chung cho hai service.
	Interval       = 60 * time.Second  // Nhịp heartbeat và chụp bản gộp mặc định theo 06.1.
	SilenceTimeout = 180 * time.Second // Đủ thời gian này thì AM suy ra offline do im lặng.
	BatchSize      = 256               // Chia bản gộp để mỗi bản tin có kích thước hữu hạn.
)

// ValidGatewayInstanceID kiểm ID do tiến trình Gateway cấp khi khởi động.
// Trả false nếu trống, vượt giới hạn lưu trữ hoặc có dấu cách ở hai đầu.
func ValidGatewayInstanceID(id string) bool {
	return id != "" && len(id) <= 256 && strings.TrimSpace(id) == id && !strings.ContainsRune(id, 0)
}

// Validate kiểm bản tin đọc từ bus hoặc chuẩn bị phát. Giờ quan sát để bên
// nhận kiểm theo đồng hồ của nó, do tin ngắt vẫn có hiệu lực khi giờ bị sai.
func Validate(event *amv1.AgentPresence) error {
	if !ValidGatewayInstanceID(event.GetGatewayInstanceId()) {
		return errors.New("gateway_instance_id sai dạng")
	}
	observations := event.GetObservations()
	if len(observations) == 0 || len(observations) > BatchSize {
		return errors.New("số quan sát ngoài giới hạn")
	}
	switch event.GetKind() {
	case amv1.AgentPresenceKind_AGENT_PRESENCE_KIND_CONNECTED, amv1.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED:
		if len(observations) != 1 {
			return errors.New("tin nối hoặc ngắt phải có đúng một phiên")
		}
	case amv1.AgentPresenceKind_AGENT_PRESENCE_KIND_OBSERVATIONS:
	default:
		return errors.New("loại bản tin trạng thái không hợp lệ")
	}
	for _, observation := range observations {
		session := observation.GetSession()
		if !canonicalID(session.GetAgentId()) {
			return errors.New("agent_id sai dạng")
		}
		if !canonicalID(session.GetSessionId()) {
			return errors.New("session_id sai dạng")
		}
	}
	return nil
}

// canonicalID kiểm id là UUID khác 0 ở dạng chuẩn 36 ký tự chữ thường có gạch
// nối, đúng dạng uuid.UUID.String() mà Gateway phát. uuid.Parse còn nhận
// "urn:uuid:…", ngoặc nhọn, chữ hoa và dạng không gạch nối; PostgreSQL từ chối
// dạng urn, nên bản tin mang dạng đó sẽ lỗi ở mọi lần Agent Management thử
// ghi. Trả false cho mọi dạng khác dạng chuẩn.
func canonicalID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed != uuid.Nil && parsed.String() == id
}

// QueueEpochBytes là độ dài queue_epoch (UUID nhị phân, 06.1 Hello).
const QueueEpochBytes = 16

// ValidateStatus kiểm một Status đọc từ agent.status trước khi Agent
// Management áp (06.1 "Phân loại trên bus", việc mở 14). Chỉ kiểm khuôn dạng
// định danh và số; tên Máy, hàng đợi vắng là hợp lệ. Lỗi ở đây là lỗi
// INVALID_PAYLOAD: thử lại không bao giờ thành công.
//
// Tham số:
//   - status: bản tin đã giải mã.
//
// Trả nil khi hợp lệ; lỗi mô tả trường sai.
func ValidateStatus(status *amv1.AgentStatus) error {
	switch {
	case !ValidGatewayInstanceID(status.GetGatewayInstanceId()):
		return errors.New("gateway_instance_id sai dạng")
	case !canonicalID(status.GetSession().GetAgentId()):
		return errors.New("agent_id sai dạng")
	case !canonicalID(status.GetSession().GetSessionId()):
		return errors.New("session_id sai dạng")
	case !canonicalID(status.GetInstallId()):
		return errors.New("install_id sai dạng")
	case len(status.GetQueueEpoch()) != QueueEpochBytes:
		return errors.New("queue_epoch phải dài 16 byte")
	case status.GetRecordSeq() < 1:
		return errors.New("record_seq phải từ 1")
	case status.GetReceivedAtUnixMs() <= 0:
		return errors.New("received_at_unix_ms phải dương")
	}
	return nil
}
