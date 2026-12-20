package agentgateway

import (
	"context"
	"fmt"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// StatusWriter ghi các Status của một lô STREAM_STATUS lên agent.status
// (06.1 "Phân loại trên bus", việc mở 14, đề xuất chưa chốt). Lô STATUS đi
// qua giữ chỗ, ghi bus và xác nhận như lô sự kiện, chỉ khác chỗ ghi: Gateway
// phát từng Status cho Agent Management thay vì bọc RawUplinkBatch lên
// agent.events.raw. Run dùng KafkaRawWriter; test có thể thay.
type StatusWriter interface {
	// WriteAgentStatuses ghi mọi Status của một lô theo đúng thứ tự số, mỗi
	// Status một bản ghi Kafka key agent_id, header edr-type=status,
	// edr-version=1, và chỉ trả nil khi broker đã xác nhận đủ với acks=all.
	//
	// Tham số:
	//   - ctx:      mang hạn chờ broker (Options.BusWriteTimeout).
	//   - statuses: các Status đã giữ chỗ, theo số tăng dần.
	//
	// Trả nil khi mọi bản ghi đã được xác nhận; lỗi khi có bản ghi chưa chắc
	// đã ghi. Khi lỗi, Gateway không xác nhận lô và Agent gửi lại; Agent
	// Management bỏ Status có số đã áp, nên bản sao không làm hỏng gì.
	WriteAgentStatuses(ctx context.Context, statuses []*amv1.AgentStatus) error
}

// WriteAgentStatuses hiện thực StatusWriter bằng cùng producer acks=all của
// lô sự kiện: Agent chỉ xoá Status khỏi hàng đợi sau khi bus đã lưu bền nó,
// khác bản tin kết nối của StatusPublisher (được phép mất).
//
// Tham số: như StatusWriter.WriteAgentStatuses.
//
// Trả nil khi broker xác nhận mọi bản ghi; lỗi mã hoá, hoặc lỗi đầu tiên của
// broker (hết hạn chờ, topic không tồn tại, thiếu quyền ghi, mất kết nối).
func (w *KafkaRawWriter) WriteAgentStatuses(ctx context.Context, statuses []*amv1.AgentStatus) error {
	records := make([]*kgo.Record, 0, len(statuses))
	for _, status := range statuses {
		value, err := proto.Marshal(status)
		if err != nil {
			return fmt.Errorf("mã hoá Status: %w", err)
		}
		records = append(records, &kgo.Record{
			Topic: agentpresencecontract.Topic, // Cùng topic với bản tin kết nối; header tách hai loại.
			// Key agent_id (06.1 Q19): mọi Status của một Agent vào cùng
			// partition, nên Agent Management đọc chúng đúng thứ tự số.
			Key:   []byte(status.GetSession().GetAgentId()),
			Value: value,
			// Thiếu header thì Agent Management coi đây là bản tin kết nối
			// Phase 1 và đọc sai kiểu.
			Headers: agentpresencecontract.StatusHeaders(),
		})
	}
	return w.client.ProduceSync(ctx, records...).FirstErr()
}

// agentStatuses dựng một AgentStatus cho mỗi phần tử đã giữ chỗ của lô
// STATUS, theo các khoảng ReserveUplink trả (06.1 bước 3). Phần tử trước
// khoảng đầu (đã nhận từ trước) không được phát lại.
//
// Tham số:
//   - instanceID: ID bản Gateway đã giữ chỗ (gateway_instance_id).
//   - ref:        Agent (từ chứng chỉ) và phiên; agent_id cũng là key bus.
//   - installID:  install_id trong Hello của phiên.
//   - epoch:      queue_epoch của Hello.
//   - b:          lô Agent gửi, đã qua checkBatch.
//   - elements:   byte gốc từng phần tử của b, mỗi phần tử một StatusV1.
//   - runs:       các khoảng ReserveUplink trả, theo số tăng dần; giờ nhận
//     của khoảng là giờ Agent Management giữ chỗ lần đầu.
//
// Trả các AgentStatus theo thứ tự số. errRunsOutsideBatch khi một khoảng
// rỗng, nằm ngoài lô hoặc không nối tiếp khoảng trước; lỗi khi một phần tử
// không giải mã được (checkBatch đã giải mã cả lô nên không xảy ra).
func agentStatuses(instanceID string, ref *amv1.SessionRef, installID string, epoch []byte, b *uplinkv1.UplinkBatch, elements [][]byte, runs []*amv1.UplinkRun) ([]*amv1.AgentStatus, error) {
	var statuses []*amv1.AgentStatus
	last := b.GetFirstSeq() + int64(len(elements)) - 1 // checkBatch đã loại trường hợp tràn.
	for i, run := range runs {
		// Cùng điều kiện với rawEnvelopes: khoảng phải nằm gọn và nối tiếp.
		if run.GetFirstSeq() < b.GetFirstSeq() || run.GetLastSeq() < run.GetFirstSeq() || run.GetLastSeq() > last ||
			(i > 0 && run.GetFirstSeq() != runs[i-1].GetLastSeq()+1) {
			return nil, errRunsOutsideBatch
		}
		for seq := run.GetFirstSeq(); seq <= run.GetLastSeq(); seq++ {
			var status uplinkv1.StatusV1
			if err := proto.Unmarshal(elements[seq-b.GetFirstSeq()], &status); err != nil {
				return nil, fmt.Errorf("giải mã Status số %d: %w", seq, err)
			}
			statuses = append(statuses, &amv1.AgentStatus{
				GatewayInstanceId: instanceID, // Bản Gateway đã giữ chỗ, để lần theo khi đối soát.
				Session:           ref,        // agent_id từ chứng chỉ, không từ nội dung Status.
				InstallId:         installID,  // Agent Management chỉ áp Status của bản cài hiện hành.
				QueueEpoch:        epoch,      // Hàng đợi đã nghỉ thì Status bị bỏ.
				RecordSeq:         seq,        // Số gốc: Agent Management bỏ số đã áp hoặc cũ hơn.
				// Giờ Agent Management giữ chỗ lần đầu, theo đồng hồ của nó:
				// consumer đọc chậm không làm Status cũ trông như mới.
				ReceivedAtUnixMs: run.GetReceivedAtUnixMs(),
				Status:           &status,
			})
		}
	}
	return statuses, nil
}
