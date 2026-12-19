package integration

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/protobuf/proto"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
)

// eventBrokers là địa chỉ Kafka của Redpanda dùng chung cho cả gói test,
// dựng trong runWithPostgres. Gateway của mọi lab ghi lô lên topic
// agent.events.raw ở đây trước khi trả Ack (06.1 "Trình tự ghi lô" bước 3).
// Test chạy song song tách dữ liệu theo key agent_id, như database dùng
// chung tách theo agent_id.
var eventBrokers []string

// eventBrokerImage: cùng image Redpanda với lab Compose, để test đọc lại
// envelope từ đúng phiên bản broker sẽ chạy thật.
const eventBrokerImage = "redpandadata/redpanda:v26.3.1"

// startEventBroker dựng Redpanda cho cả gói test và tạo topic agent.events.raw
// như redpanda-config của Compose: một partition, giữ rawcontract.Retention,
// ghi bền trước khi xác nhận, không tự tạo topic.
//
// Tham số:
//   - ctx: hạn cho việc dựng container và tạo topic.
//
// Trả địa chỉ Kafka đã ánh xạ ra host (client trên host nhận metadata đúng
// địa chỉ này) và hàm dọn container; lỗi khi không dựng được container,
// broker không lên, không áp được cấu hình cụm hoặc không tạo được topic.
func startEventBroker(ctx context.Context) (string, func(), error) {
	broker, err := testcontainers.Run(ctx, eventBrokerImage,
		testcontainers.WithExposedPorts("9092/tcp"),
		testcontainers.WithWaitStrategy(wait.ForMappedPort("9092/tcp")),
		testcontainers.WithEntrypoint("/bin/sh", "-ec"),
		// Broker chỉ biết cổng host được ánh xạ sau khi container chạy, nên
		// chờ test ghi địa chỉ đó vào tệp rồi mới khởi động Redpanda với địa
		// chỉ quảng bá đúng.
		testcontainers.WithCmd(`
			while [ ! -f /tmp/kafka-address ]; do sleep 0.1; done
			exec rpk redpanda start --mode=dev-container --smp=1 --memory=512M --check=false \
			  --kafka-addr 0.0.0.0:9092 --advertise-kafka-addr "$(cat /tmp/kafka-address)"
		`),
	)
	stop := func() { _ = testcontainers.TerminateContainer(broker) }
	if err != nil {
		stop()
		return "", nil, fmt.Errorf("dựng Redpanda: %w", err)
	}
	fail := func(err error) (string, func(), error) { stop(); return "", nil, err }
	addr, err := broker.PortEndpoint(ctx, "9092/tcp", "")
	if err != nil {
		return fail(fmt.Errorf("đọc cổng Kafka của Redpanda: %w", err))
	}
	// Ghi tệp tạm rồi đổi tên, để shell trong container chỉ thấy địa chỉ đầy đủ.
	if err := execBroker(ctx, broker, "/bin/sh", "-ec",
		`echo "$1" > /tmp/kafka-address.tmp && mv /tmp/kafka-address.tmp /tmp/kafka-address`, "kafka", addr); err != nil {
		return fail(err)
	}
	admin, err := kgo.NewClient(kgo.SeedBrokers(addr))
	if err != nil {
		return fail(err)
	}
	defer admin.Close()
	for deadline := time.Now().Add(30 * time.Second); ; {
		pingCtx, cancel := context.WithTimeout(ctx, time.Second)
		err := admin.Ping(pingCtx)
		cancel()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			return fail(fmt.Errorf("Redpanda không lên: %w", err))
		}
		time.Sleep(200 * time.Millisecond)
	}
	// Cấu hình cụm như lab: Ack chờ ghi bền, gõ sai tên topic thì lỗi.
	if err := execBroker(ctx, broker, "rpk", "cluster", "config", "set", "-X", "admin.hosts=127.0.0.1:9644",
		"write_caching_default=false", "auto_create_topics_enabled=false"); err != nil {
		return fail(err)
	}
	request := kmsg.NewPtrCreateTopicsRequest()
	topic := kmsg.NewCreateTopicsRequestTopic()
	topic.Topic = rawcontract.Topic // Topic Gateway ghi lô.
	topic.NumPartitions = 1         // Một partition như lab: thứ tự theo key giữ được.
	topic.ReplicationFactor = 1     // Gói test chỉ có một broker.
	retention := strconv.FormatInt(rawcontract.Retention.Milliseconds(), 10)
	topic.Configs = []kmsg.CreateTopicsRequestTopicConfig{{
		Name:  "retention.ms", // Thời hạn giữ 72 giờ của 06.4 mục 1.
		Value: &retention,
	}}
	request.Topics = append(request.Topics, topic)
	result, err := request.RequestWith(ctx, admin)
	if err != nil {
		return fail(fmt.Errorf("tạo topic %s: %w", rawcontract.Topic, err))
	}
	for _, created := range result.Topics {
		if created.ErrorCode != 0 {
			return fail(fmt.Errorf("tạo topic %s: mã lỗi Kafka %d", created.Topic, created.ErrorCode))
		}
	}
	return addr, stop, nil
}

// execBroker chạy lệnh cmd trong container broker và đòi mã thoát 0.
//
// Tham số:
//   - ctx:    hạn của lệnh.
//   - broker: container Redpanda.
//   - cmd:    lệnh và đối số.
//
// Trả lỗi kèm đầu ra của lệnh khi lệnh không chạy được hoặc mã thoát khác 0.
func execBroker(ctx context.Context, broker testcontainers.Container, cmd ...string) error {
	code, output, err := broker.Exec(ctx, cmd)
	if err != nil {
		return fmt.Errorf("chạy %v trong Redpanda: %w", cmd, err)
	}
	if code != 0 {
		out, _ := io.ReadAll(output)
		return fmt.Errorf("%v trong Redpanda trả mã %d: %s", cmd, code, out)
	}
	return nil
}

// rawEnvelopes đọc lại từ broker thật mọi RawUplinkBatch đã ghi với key
// agentID trên agent.events.raw, theo thứ tự offset. Gateway chỉ trả Ack sau
// khi broker xác nhận, nên mọi lô đã Ack đều có trong kết quả.
//
// Tham số:
//   - t:       test đang chạy; lỗi đọc hay giải mã làm test dừng.
//   - agentID: Agent cần lọc; cũng là key Kafka Gateway đặt.
//
// Trả các envelope của Agent đó, rỗng khi chưa có bản ghi nào.
func rawEnvelopes(t *testing.T, agentID string) []*rawv1.RawUplinkBatch {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	client, err := kgo.NewClient(
		kgo.SeedBrokers(eventBrokers...),
		// Đọc thẳng partition từ đầu, không vào consumer group: test chỉ
		// quan sát, không được để lại offset đã commit.
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{rawcontract.Topic: {0: kgo.NewOffset().AtStart()}}),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	end := rawTopicEnd(t, ctx, client)
	var out []*rawv1.RawUplinkBatch
	for next := int64(0); next < end; {
		fetches := client.PollFetches(ctx)
		if err := ctx.Err(); err != nil {
			t.Fatalf("đọc %s tới offset %d: dừng ở %d: %v", rawcontract.Topic, end, next, err)
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			t.Fatalf("đọc %s/%d: %v", topic, partition, err)
		})
		fetches.EachRecord(func(r *kgo.Record) {
			next = r.Offset + 1
			if r.Offset >= end || string(r.Key) != agentID {
				return
			}
			envelope := &rawv1.RawUplinkBatch{}
			if err := proto.Unmarshal(r.Value, envelope); err != nil {
				t.Fatalf("giải mã envelope ở offset %d: %v", r.Offset, err)
			}
			out = append(out, envelope)
		})
	}
	return out
}

// rawTopicEnd hỏi broker offset kế tiếp sẽ được ghi (high watermark) của
// partition 0 trên agent.events.raw.
//
// Tham số:
//   - t:      test đang chạy.
//   - ctx:    hạn của lời gọi.
//   - client: client Kafka đã nối broker của gói test.
//
// Trả offset đó; 0 khi topic chưa có bản ghi nào.
func rawTopicEnd(t *testing.T, ctx context.Context, client *kgo.Client) int64 {
	t.Helper()
	request := kmsg.NewPtrListOffsetsRequest()
	request.ReplicaID = -1 // Client thường, không phải broker sao chép.
	topic := kmsg.NewListOffsetsRequestTopic()
	topic.Topic = rawcontract.Topic
	partition := kmsg.NewListOffsetsRequestTopicPartition()
	partition.Partition = 0
	partition.Timestamp = -1 // -1: hỏi offset cuối (latest).
	topic.Partitions = append(topic.Partitions, partition)
	request.Topics = append(request.Topics, topic)
	response, err := request.RequestWith(ctx, client)
	if err != nil {
		t.Fatalf("hỏi offset cuối của %s: %v", rawcontract.Topic, err)
	}
	if len(response.Topics) != 1 || len(response.Topics[0].Partitions) != 1 {
		t.Fatalf("hỏi offset cuối của %s: trả %d topic", rawcontract.Topic, len(response.Topics))
	}
	got := response.Topics[0].Partitions[0]
	if got.ErrorCode != 0 {
		t.Fatalf("hỏi offset cuối của %s: mã lỗi Kafka %d", rawcontract.Topic, got.ErrorCode)
	}
	return got.Offset
}

// errBrokerUnavailable là lỗi bộ ghi giả trả khi test cần broker "hết hạn
// chờ" mà không phải dừng Redpanda dùng chung của cả gói.
var errBrokerUnavailable = errors.New("broker hết hạn chờ (giả lập trong test)")

// writePlan là cách một lần ghi bus diễn ra trong test: nhận ctx và các
// envelope Gateway muốn ghi, cùng bộ ghi thật để gọi (hoặc không) tuỳ ca.
type writePlan func(ctx context.Context, envelopes []*rawv1.RawUplinkBatch, real agentgateway.RawBatchWriter) error

// controlledWriter bọc bộ ghi bus thật của Gateway (adapter thay được của
// ticket 02). Mặc định chuyển thẳng xuống bộ ghi thật; once đặt cách diễn ra
// cho đúng lần ghi kế tiếp, để test dừng trước hoặc sau khi broker xác nhận.
// Dữ liệu đã ghi thì luôn đi qua bộ ghi thật, nên test đọc lại từ Redpanda.
type controlledWriter struct {
	real agentgateway.RawBatchWriter // Bộ ghi Kafka thật của lab.
	mu   sync.Mutex                  // Giữ next giữa goroutine test và phiên Gateway.
	next writePlan                   // Kế hoạch cho lần ghi kế tiếp; nil: ghi thật.
}

// wrap là hàm cho labOptions.rawWriter: nhớ bộ ghi thật rồi trả chính w.
func (w *controlledWriter) wrap(real agentgateway.RawBatchWriter) agentgateway.RawBatchWriter {
	w.real = real
	return w
}

// once đặt plan cho đúng lần ghi kế tiếp; các lần sau lại ghi thật.
func (w *controlledWriter) once(plan writePlan) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.next = plan
}

// WriteRawBatches hiện thực agentgateway.RawBatchWriter: chạy kế hoạch đã
// đặt (một lần) hoặc ghi thật. Trả đúng kết quả của kế hoạch hay bộ ghi thật.
func (w *controlledWriter) WriteRawBatches(ctx context.Context, envelopes []*rawv1.RawUplinkBatch) error {
	w.mu.Lock()
	plan := w.next
	w.next = nil
	w.mu.Unlock()
	if plan == nil {
		return w.real.WriteRawBatches(ctx, envelopes)
	}
	return plan(ctx, envelopes, w.real)
}

// failBeforeBroker là kế hoạch broker hết hạn chờ trước khi nhận được gì:
// không ghi envelope nào, trả lỗi như hết BusWriteTimeout.
func failBeforeBroker(context.Context, []*rawv1.RawUplinkBatch, agentgateway.RawBatchWriter) error {
	return errBrokerUnavailable
}

// writeFirstThenFail là kế hoạch chỉ phần đầu lên bus: broker xác nhận
// envelope đầu, rồi hết hạn chờ với phần còn lại (06.1 bước 3, "chỉ một
// phần thành công").
func writeFirstThenFail(ctx context.Context, envelopes []*rawv1.RawUplinkBatch, real agentgateway.RawBatchWriter) error {
	if err := real.WriteRawBatches(ctx, envelopes[:1]); err != nil {
		return err
	}
	return errBrokerUnavailable
}

// pauseAfterBroker trả kế hoạch ghi thật, báo qua written rằng broker đã xác
// nhận, rồi chờ release trước khi trả kết quả cho Gateway. result là lỗi trả
// về sau khi được thả (nil: Gateway đi tiếp tới CommitUplink).
func pauseAfterBroker(written chan<- struct{}, release <-chan struct{}, result error) writePlan {
	return func(ctx context.Context, envelopes []*rawv1.RawUplinkBatch, real agentgateway.RawBatchWriter) error {
		if err := real.WriteRawBatches(ctx, envelopes); err != nil {
			return err
		}
		close(written)
		<-release
		return result
	}
}
