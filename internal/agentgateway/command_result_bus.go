package agentgateway

import (
	"context"
	"fmt"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
)

// CommandResultWriter ghi kết quả lệnh của một lô STREAM_COMMAND_RESULT lên
// agent.cmdresult (LLD 9.3 mục 3 bước 8). Lô đi qua giữ chỗ, ghi bus và xác
// nhận như lô STATUS, chỉ khác topic. Run dùng KafkaBusWriter; test có thể thay.
type CommandResultWriter interface {
	// WriteCommandResults ghi mọi kết quả của một lô theo đúng thứ tự số, mỗi
	// kết quả một bản ghi Kafka key agent_id, và chỉ trả nil khi broker đã xác
	// nhận đủ với acks=all.
	//
	// Tham số:
	//   - ctx:     mang hạn chờ broker (Options.BusWriteTimeout).
	//   - results: các kết quả đã giữ chỗ, theo số tăng dần.
	//
	// Trả nil khi mọi bản ghi đã được xác nhận; lỗi khi có bản ghi chưa chắc đã
	// ghi. Khi lỗi, Gateway không xác nhận lô và Agent gửi lại; bản tin trùng
	// không đổi trạng thái lệnh ở Agent Management.
	WriteCommandResults(ctx context.Context, results []*am.AgentCommandResult) error
}

// WriteCommandResults hiện thực CommandResultWriter bằng cùng producer acks=all
// của lô sự kiện: Agent chỉ xoá kết quả khỏi hàng đợi sau khi bus đã lưu bền nó.
//
// Tham số: như CommandResultWriter.WriteCommandResults.
//
// Trả nil khi broker xác nhận mọi bản ghi; lỗi mã hoá, hoặc lỗi đầu tiên của
// broker (hết hạn chờ, topic không tồn tại, thiếu quyền ghi, mất kết nối).
func (w *KafkaBusWriter) WriteCommandResults(ctx context.Context, results []*am.AgentCommandResult) error {
	records := make([]*kgo.Record, 0, len(results))
	for _, result := range results {
		value, err := proto.Marshal(result)
		if err != nil {
			return fmt.Errorf("mã hoá kết quả lệnh: %w", err)
		}
		records = append(records, &kgo.Record{
			Topic: agentcommandcontract.ResultTopic, // Topic tạo trước; lab tắt tự tạo topic.
			// Key agent_id: mọi kết quả của một Agent vào cùng partition, nên
			// Agent Management đọc Đã nhận, Đang chạy, Xong theo đúng thứ tự gửi.
			Key:   []byte(result.GetSession().GetAgentId()),
			Value: value,
			// Thiếu header thì Agent Management đếm là bản tin hỏng và bỏ qua.
			Headers: agentcommandcontract.ResultHeaders(),
		})
	}
	return w.produce(ctx, records)
}

// commandResults dựng một AgentCommandResult cho mỗi phần tử đã giữ chỗ của lô
// COMMAND_RESULT, theo các khoảng ReserveUplink trả. Phần tử trước khoảng đầu
// (đã nhận từ trước) không được phát lại.
//
// Nội dung Agent gửi được chép nguyên. Mã lệnh sai dạng hay trạng thái lạ không
// bị loại ở đây: từ chối lô làm Agent dừng cả luồng, còn Agent Management đếm
// rồi bỏ qua đúng bản tin đó (LLD 9.3 mục 6.4).
//
// Tham số:
//   - instanceID: ID bản Gateway đã giữ chỗ.
//   - ref:        Agent (từ chứng chỉ) và phiên; agent_id cũng là key bus.
//   - installID:  install_id của Hello, dạng UUID chuẩn.
//   - epoch:      queue_epoch của Hello.
//   - b:          lô Agent gửi, đã qua checkBatch.
//   - elements:   byte gốc từng phần tử, mỗi phần tử một CommandResultItemV1.
//   - runs:       các khoảng ReserveUplink trả, theo số tăng dần.
//
// Trả các kết quả theo thứ tự số. errRunsOutsideBatch khi một khoảng rỗng, nằm
// ngoài lô hoặc không nối tiếp khoảng trước; lỗi khi một phần tử không giải mã
// được (checkBatch đã giải mã cả lô nên không xảy ra).
func commandResults(instanceID string, ref *am.SessionRef, installID string, epoch []byte, b *uplink.UplinkBatch, elements [][]byte, runs []*am.UplinkRun) ([]*am.AgentCommandResult, error) {
	if err := checkRuns(b, len(elements), runs); err != nil {
		return nil, err
	}
	var results []*am.AgentCommandResult
	for _, run := range runs {
		for seq := run.GetFirstSeq(); seq <= run.GetLastSeq(); seq++ {
			var item uplink.CommandResultItemV1
			if err := proto.Unmarshal(elements[seq-b.GetFirstSeq()], &item); err != nil {
				return nil, fmt.Errorf("giải mã kết quả lệnh số %d: %w", seq, err)
			}
			results = append(results, &am.AgentCommandResult{
				GatewayInstanceId: instanceID, // Bản Gateway đã giữ chỗ, để lần theo khi điều tra.
				Session:           ref,        // agent_id từ chứng chỉ: Agent không báo thay Máy khác được.
				InstallId:         installID,  // Bản cài của phiên.
				QueueEpoch:        epoch,      // Tách bản ghi cùng số của hai lần tạo hàng đợi.
				RecordSeq:         seq,        // Số gốc trên luồng, để đối chiếu khi điều tra.
				// Giờ Agent Management giữ chỗ lần đầu, theo đồng hồ của nó:
				// consumer đọc chậm không làm kết quả cũ trông như mới.
				ReceivedAtUnixMs: run.GetReceivedAtUnixMs(),
				Result:           &item,
			})
		}
	}
	return results, nil
}
