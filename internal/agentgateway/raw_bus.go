package agentgateway

import (
	"context"
	"errors"
	"fmt"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// RawBatchWriter ghi các envelope của một lô lên bus sự kiện (06.1 "Trình tự
// ghi lô" bước 3). Đây là adapter thay được của Gateway: Run dùng
// KafkaRawWriter; test tích hợp bọc nó để dừng đúng trước hoặc sau khi broker
// xác nhận, hoặc giả broker lỗi (seam duy nhất spec Phase 2 thêm).
type RawBatchWriter interface {
	// WriteRawBatches ghi mọi envelope của một lô theo đúng thứ tự, mỗi
	// envelope một bản ghi Kafka key agent_id, và chỉ trả nil khi broker đã
	// xác nhận đủ mọi bản ghi với acks=all.
	//
	// Tham số:
	//   - ctx:       mang hạn chờ broker (Options.BusWriteTimeout); hết hạn
	//     thì trả lỗi thay vì chờ mãi.
	//   - envelopes: các khoảng liên tiếp của một lô, theo số tăng dần.
	//
	// Trả nil khi mọi envelope đã được xác nhận; lỗi khi có ít nhất một
	// envelope chưa chắc đã được ghi. Khi lỗi, một số envelope có thể đã nằm
	// trên bus: Gateway không xác nhận lô và Agent gửi lại, tạo bản sao cùng
	// định danh (06.1 bước 3, chấp nhận trùng vật lý).
	WriteRawBatches(ctx context.Context, envelopes []*rawv1.RawUplinkBatch) error
}

// KafkaRawWriter ghi envelope lên agent.events.raw hoặc agent.scan của Redpanda bằng
// producer đồng bộ có xác nhận của mọi bản sao đồng bộ (acks=all). Khác
// StatusPublisher (cho phép mất một lần báo kết nối), mỗi lần ghi ở đây chờ
// kết quả rồi mới trả, vì Agent chỉ được xoá bản ghi sau khi bus đã lưu bền.
type KafkaRawWriter struct {
	// client: producer franz-go dùng chung cho mọi phiên của tiến trình.
	client *kgo.Client
}

// NewKafkaRawWriter tạo producer cho các broker cấu hình. Chưa kết nối ngay:
// broker chưa lên thì Gateway vẫn khởi động, lô đầu tiên nhận RETRY_LATER.
//
// Tham số:
//   - brokers: địa chỉ Kafka (EDR_AGENT_GATEWAY_KAFKA_BROKERS).
//
// Trả bộ ghi; phía gọi Close khi dừng. Lỗi khi danh sách broker rỗng hoặc
// cấu hình client sai.
// kafkaOpts truyền cấu hình TLS và danh tính của service gọi.
func NewKafkaRawWriter(brokers []string, kafkaOpts ...kgo.Opt) (*KafkaRawWriter, error) {
	if len(brokers) == 0 {
		return nil, errors.New("cấu hình ghi lô lên bus thiếu địa chỉ Kafka")
	}
	client, err := kgo.NewClient(append([]kgo.Opt{
		// SeedBrokers: địa chỉ đầu tiên để tìm leader của topic đã tạo trước.
		kgo.SeedBrokers(brokers...),
		// RequiredAcks: chờ mọi bản sao đồng bộ ghi xong rồi mới coi là đã
		// nhận (06.1 bước 3: acks=all). Thiếu thì broker chết ngay sau khi
		// trả lời có thể làm mất lô đã Ack cho Agent.
		kgo.RequiredAcks(kgo.AllISRAcks()),
		// AllowIdempotentProduceCancellation: cho hạn chờ của mỗi lô huỷ được
		// cả bản ghi đang bay, để broker treo chỉ làm Agent nhận RETRY_LATER
		// sau BusWriteTimeout thay vì giữ phiên mãi. Cái giá là lần gửi lại
		// có thể tạo bản sao, điều 06.1 bước 3 đã chấp nhận (cùng định danh,
		// nhóm, tên Máy và giờ nhận).
		kgo.AllowIdempotentProduceCancellation(),
	}, kafkaOpts...)...)
	if err != nil {
		return nil, fmt.Errorf("cấu hình ghi lô lên bus: %w", err)
	}
	return &KafkaRawWriter{client: client}, nil
}

// WriteRawBatches hiện thực RawBatchWriter: mã hoá từng envelope, ghi lên
// topic của luồng với key agent_id và chờ broker xác nhận đủ.
//
// Tham số: như RawBatchWriter.WriteRawBatches.
//
// Trả nil khi broker xác nhận mọi bản ghi; lỗi mã hoá, hoặc lỗi đầu tiên của
// broker (hết hạn chờ, topic không tồn tại, mất kết nối).
func (w *KafkaRawWriter) WriteRawBatches(ctx context.Context, envelopes []*rawv1.RawUplinkBatch) error {
	records := make([]*kgo.Record, 0, len(envelopes))
	for _, envelope := range envelopes {
		value, err := proto.Marshal(envelope)
		if err != nil {
			return fmt.Errorf("mã hoá envelope: %w", err)
		}
		topic := rawcontract.Topic
		if envelope.GetBatch().GetStream() == uplinkv1.Stream_STREAM_SCAN {
			topic = rawcontract.ScanTopic
		}
		records = append(records, &kgo.Record{
			Topic: topic, // Topic tạo trước; lab tắt tự tạo topic.
			// Key agent_id (06.4 mục 1): mọi lô của một Agent vào cùng
			// partition nên giữ thứ tự khi đọc lại.
			Key:   []byte(envelope.GetAgentId()),
			Value: value,
		})
	}
	// ProduceSync gửi tất cả rồi chờ từng kết quả; FirstErr trả lỗi của bản
	// ghi đầu tiên không được xác nhận.
	return w.client.ProduceSync(ctx, records...).FirstErr()
}

// Close đóng producer. Gọi sau khi cổng agent đã dừng, khi không còn phiên
// nào đang ghi; bản ghi còn chờ (nếu có) bị huỷ và phiên của nó đã không Ack.
func (w *KafkaRawWriter) Close() { w.client.Close() }

// errRunsOutsideBatch: kết quả giữ chỗ trả khoảng không nằm gọn trong lô hoặc
// không nối tiếp nhau. Đó là lỗi hợp đồng giữa hai service, không phải lỗi
// của Agent.
var errRunsOutsideBatch = errors.New("khoảng giữ chỗ không nằm gọn, nối tiếp trong lô")

// rawEnvelopes dựng một RawUplinkBatch cho mỗi khoảng liên tiếp cùng nhóm,
// tên Máy và giờ nhận mà ReserveUplink trả (06.4 mục 2; 06.1 bước 3).
// Envelope đặt lại first_seq và count theo khoảng, giữ byte và thứ tự từng
// phần tử như Agent gửi.
//
// Tham số:
//   - ref:      cặp Agent (từ chứng chỉ) và phiên; agent_id cũng là key bus.
//   - epoch:    queue_epoch của Hello mở phiên.
//   - b:        lô Agent gửi, đã qua checkBatch.
//   - elements: byte gốc từng phần tử của b (SplitElements), phần tử i mang
//     số b.first_seq + i.
//   - runs:     các khoảng ReserveUplink trả, theo số tăng dần.
//
// Trả các envelope theo thứ tự khoảng; errRunsOutsideBatch khi một khoảng
// rỗng, nằm ngoài lô hoặc không nối tiếp khoảng trước.
func rawEnvelopes(ref *amv1.SessionRef, epoch []byte, b *uplinkv1.UplinkBatch, elements [][]byte, runs []*amv1.UplinkRun) ([]*rawv1.RawUplinkBatch, error) {
	envelopes := make([]*rawv1.RawUplinkBatch, 0, len(runs))
	last := b.GetFirstSeq() + int64(len(elements)) - 1 // checkBatch đã loại trường hợp tràn.
	for i, run := range runs {
		if run.GetFirstSeq() < b.GetFirstSeq() || run.GetLastSeq() < run.GetFirstSeq() || run.GetLastSeq() > last ||
			(i > 0 && run.GetFirstSeq() != runs[i-1].GetLastSeq()+1) {
			return nil, errRunsOutsideBatch
		}
		from := run.GetFirstSeq() - b.GetFirstSeq() // Vị trí phần tử đầu của khoảng trong lô.
		to := run.GetLastSeq() - b.GetFirstSeq() + 1
		envelopes = append(envelopes, &rawv1.RawUplinkBatch{
			AgentId:                 ref.GetAgentId(), // Từ chứng chỉ mTLS, không từ nội dung lô.
			GroupId:                 run.GetGroupId(), // Nhóm lúc giữ chỗ lần đầu: ai được đọc sự kiện.
			FirstReceivedTimeUnixMs: run.GetReceivedAtUnixMs(),
			Batch: &uplinkv1.UplinkBatch{
				Stream:         b.GetStream(),
				FirstSeq:       run.GetFirstSeq(),
				Count:          uint32(to - from), // #nosec G115 -- không vượt count của lô (uint32)
				PayloadVersion: b.GetPayloadVersion(),
				Payload:        uplinkcontract.JoinElements(elements[from:to]),
			},
			QueueEpoch: epoch,             // Tách bản ghi cùng số của hai lần tạo hàng đợi.
			Hostname:   run.GetHostname(), // Tên Máy lúc giữ chỗ; rỗng là "Chưa biết".
		})
	}
	return envelopes, nil
}
