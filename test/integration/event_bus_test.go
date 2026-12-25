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
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/protobuf/proto"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/sinkcontract"
)

// eventBrokers là địa chỉ Kafka của Redpanda dùng chung cho cả gói test,
// dựng trong runWithPostgres. Gateway của mọi lab ghi lô lên topic
// agent.events.raw ở đây trước khi trả Ack (06.1 "Trình tự ghi lô" bước 3).
// Test chạy song song tách dữ liệu theo key agent_id, như database dùng
// chung tách theo agent_id.
var eventBrokers []string

// sharedEventBus là Redpanda dùng chung đó, kèm địa chỉ và mạng Docker cho
// container chạy cạnh broker (Event normalize, ticket 05).
var sharedEventBus eventBus

// eventBrokerImage: cùng image Redpanda với lab Compose, để test đọc lại
// envelope từ đúng phiên bản broker sẽ chạy thật.
const eventBrokerImage = "redpandadata/redpanda:v26.3.1"

// eventBrokerAlias, eventBrokerInternalPort: tên và cổng Kafka của Redpanda
// trong mạng Docker riêng của gói test. Container khác (Event normalize) nối
// broker qua địa chỉ này; client trên host dùng cổng đã ánh xạ. Hai listener
// là cần thiết vì Kafka trả cho client địa chỉ quảng bá trong metadata: một
// địa chỉ không thể đúng cho cả host lẫn container.
const (
	eventBrokerAlias        = "redpanda"
	eventBrokerInternalPort = "29092"
)

// eventBus là Redpanda dùng chung của gói test.
type eventBus struct {
	// addr: địa chỉ Kafka đã ánh xạ ra host, cho client chạy trong tiến
	// trình test (Gateway của lab, test đọc topic).
	addr string
	// internalAddr: địa chỉ Kafka trong mạng Docker riêng, cho container
	// chạy cạnh broker (Event normalize).
	internalAddr string
	// network: tên mạng Docker riêng mà broker và các container đi kèm nối vào.
	network string
	// broker: container Redpanda, để test có broker riêng chạy rpk trong đó
	// (ví dụ rút thời hạn lưu ở ticket 07). Không dùng với broker dùng chung.
	broker testcontainers.Container
}

// startEventBroker dựng Redpanda cho cả gói test trong một mạng Docker riêng
// và tạo topic như redpanda-config của Compose: agent.events.raw và
// events.norm giữ 72 giờ, events.raw.dlq và events.norm.dlq giữ 7 ngày với
// giới hạn bản ghi 2 MiB; mỗi topic một partition; ghi bền trước khi xác nhận, không tự tạo
// topic.
//
// Tham số:
//   - ctx: hạn cho việc dựng mạng, container và tạo topic.
//
// Trả địa chỉ broker cho host và cho container (eventBus) cùng hàm dọn
// container và mạng; lỗi như startEventBrokerWith.
func startEventBroker(ctx context.Context) (eventBus, func(), error) {
	return startEventBrokerWith(ctx, normcontract.DLQMaxMessageBytes)
}

// eventBrokerStartup là trần chờ Redpanda nhận kết nối Kafka sau khi container
// chạy. Broker khoẻ lên trong vài giây kể cả khi make test dựng hàng chục
// container cùng lúc; broker không lên sau trần này là broker đã chết (xem
// redpandaReactorFlag), chờ thêm chỉ làm lỗi đến muộn.
const eventBrokerStartup = 30 * time.Second

// redpandaReactorFlag chọn backend epoll cho reactor Seastar của mọi Redpanda
// gói test dựng. Backend mặc định linux-aio giữ khoảng 11 nghìn slot AIO của
// kernel cho mỗi broker (/proc/sys/fs/aio-nr, đo 20/12/2026), trong khi
// fs.aio-max-nr mặc định của Linux, trên máy dev lẫn runner CI, là 65536. make
// test chạy song song tới GOMAXPROCS test, mỗi test có thể dựng broker riêng,
// nên từ broker thứ bảy trở đi Redpanda thoát ngay với "Could not setup Async
// I/O ... exceeds the capacity in /proc/sys/fs/aio-max-nr" và test báo
// "Redpanda không lên". Backend epoll xử lý mạng bằng epoll, chỉ còn 1024 slot
// AIO cho đĩa, đủ cho khoảng 60 broker cùng lúc. Ghi bền và Ack không đổi vì
// đĩa vẫn đi qua AIO. Lab Compose chỉ chạy một broker nên giữ mặc định.
const redpandaReactorFlag = "--reactor-backend=epoll"

// startEventBrokerWith là startEventBroker với giới hạn kích thước bản ghi
// của events.raw.dlq chọn được, để một test riêng dựng broker có DLQ từ chối
// bản ghi (ca "DLQ bị từ chối" của Q15) mà không đụng broker dùng chung.
//
// Tham số:
//   - ctx:          hạn cho việc dựng mạng, container và tạo topic.
//   - dlqMaxBytes:  max.message.bytes của events.raw.dlq; Compose dùng
//     normcontract.DLQMaxMessageBytes.
//
// Trả eventBus cùng hàm dọn container và mạng; lỗi khi không dựng được mạng
// hay container, broker không lên, không áp được cấu hình cụm hoặc không tạo
// được topic.
func startEventBrokerWith(ctx context.Context, dlqMaxBytes int) (eventBus, func(), error) {
	net, err := network.New(ctx)
	if err != nil {
		return eventBus{}, nil, fmt.Errorf("tạo mạng Docker cho Redpanda: %w", err)
	}
	broker, err := testcontainers.Run(ctx, eventBrokerImage,
		testcontainers.WithExposedPorts("9092/tcp"),
		testcontainers.WithWaitStrategy(wait.ForMappedPort("9092/tcp")),
		// Tên eventBrokerAlias trong mạng riêng: container khác gọi broker
		// bằng tên này, như service redpanda của Compose.
		network.WithNetwork([]string{eventBrokerAlias}, net),
		testcontainers.WithEntrypoint("/bin/sh", "-ec"),
		// Broker chỉ biết cổng host được ánh xạ sau khi container chạy, nên
		// chờ test ghi địa chỉ đó vào tệp rồi mới khởi động Redpanda với địa
		// chỉ quảng bá đúng. Listener "internal" cho container trong mạng
		// riêng, "external" cho client trên host. redpandaReactorFlag giữ số
		// slot AIO của broker đủ nhỏ để nhiều test song song cùng dựng broker.
		testcontainers.WithCmd(`
			while [ ! -f /tmp/kafka-address ]; do sleep 0.1; done
			exec rpk redpanda start --mode=dev-container --smp=1 --memory=512M --check=false `+redpandaReactorFlag+` \
			  --kafka-addr "internal://0.0.0.0:`+eventBrokerInternalPort+`,external://0.0.0.0:9092" \
			  --advertise-kafka-addr "internal://`+eventBrokerAlias+`:`+eventBrokerInternalPort+`,external://$(cat /tmp/kafka-address)"
		`),
	)
	stop := func() {
		_ = testcontainers.TerminateContainer(broker)
		// Gỡ mạng sau container: Docker từ chối gỡ mạng còn container nối vào.
		_ = net.Remove(context.Background())
	}
	if err != nil {
		stop()
		return eventBus{}, nil, fmt.Errorf("dựng Redpanda: %w", err)
	}
	fail := func(err error) (eventBus, func(), error) { stop(); return eventBus{}, nil, err }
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
	// Chờ có điều kiện tới khi broker nhận kết nối, trần eventBrokerStartup.
	for deadline := time.Now().Add(eventBrokerStartup); ; {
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
	// Topic Gateway ghi lô, topic Event normalize ghi sự kiện chuẩn hoá (giữ
	// 72 giờ), DLQ của Event normalize và của Event sink (giữ 7 ngày), theo
	// 06.4 mục 1.
	for _, spec := range []struct {
		name      string
		retention time.Duration
		maxBytes  int // max.message.bytes; 0: mặc định của broker.
	}{
		{rawcontract.Topic, rawcontract.Retention, 0},
		{rawcontract.ScanTopic, rawcontract.Retention, 0},
		{normcontract.Topic, normcontract.Retention, 0},
		{normcontract.DLQTopic, normcontract.DLQRetention, dlqMaxBytes},
		{normcontract.ScanDLQTopic, normcontract.DLQRetention, normcontract.DLQMaxMessageBytes},
		// DLQ của Event sink (ticket 08): bản ghi events.norm sai lược đồ đích.
		{sinkcontract.DLQTopic, sinkcontract.DLQRetention, sinkcontract.DLQMaxMessageBytes},
		// agent.status (ticket 16): mọi lab có chỗ ghi Status mà Deliver gửi
		// sau sự kiện, kể cả khi test không đọc nó. Giữ 72 giờ như raw; ca
		// cần đọc agent.status dùng broker riêng (statusBrokers).
		{agentpresencecontract.Topic, rawcontract.Retention, 0},
		// agent.cmdresult (LLD 9.3 mục 6.4): kết quả lệnh, giữ 7 ngày.
		{agentcommandcontract.ResultTopic, 7 * 24 * time.Hour, 0},
		// audit (06.23 mục 8.2): vòng gửi kiểm toán của các dịch vụ và của
		// edr-dlq cần chỗ ghi.
		{auditcontract.Topic, auditcontract.Retention, 0},
	} {
		topic := kmsg.NewCreateTopicsRequestTopic()
		topic.Topic = spec.name
		topic.NumPartitions = 1     // Một partition như lab: thứ tự theo key giữ được.
		topic.ReplicationFactor = 1 // Gói test chỉ có một broker.
		retention := strconv.FormatInt(spec.retention.Milliseconds(), 10)
		topic.Configs = []kmsg.CreateTopicsRequestTopicConfig{{
			Name:  "retention.ms", // Thời hạn giữ của 06.4 mục 1.
			Value: &retention,
		}}
		if spec.maxBytes > 0 {
			maxBytes := strconv.Itoa(spec.maxBytes)
			topic.Configs = append(topic.Configs, kmsg.CreateTopicsRequestTopicConfig{
				Name:  "max.message.bytes", // Bản ghi lớn hơn bị broker từ chối.
				Value: &maxBytes,
			})
		}
		request.Topics = append(request.Topics, topic)
	}
	result, err := request.RequestWith(ctx, admin)
	if err != nil {
		return fail(fmt.Errorf("tạo topic: %w", err))
	}
	for _, created := range result.Topics {
		if created.ErrorCode != 0 {
			return fail(fmt.Errorf("tạo topic %s: mã lỗi Kafka %d", created.Topic, created.ErrorCode))
		}
	}
	return eventBus{
		addr:         addr,
		internalAddr: eventBrokerAlias + ":" + eventBrokerInternalPort,
		network:      net.Name,
		broker:       broker,
	}, stop, nil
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
// partition 0 trên agent.events.raw; xem topicEnd.
func rawTopicEnd(t *testing.T, ctx context.Context, client *kgo.Client) int64 {
	t.Helper()
	return topicEnd(t, ctx, client, rawcontract.Topic)
}

// topicEnd hỏi broker offset kế tiếp sẽ được ghi (high watermark) của
// partition 0 trên một topic một partition của gói test.
//
// Tham số:
//   - t:      test đang chạy.
//   - ctx:    hạn của lời gọi.
//   - client: client Kafka đã nối broker của gói test.
//   - name:   tên topic.
//
// Trả offset đó; 0 khi topic chưa có bản ghi nào.
func topicEnd(t *testing.T, ctx context.Context, client *kgo.Client, name string) int64 {
	t.Helper()
	request := kmsg.NewPtrListOffsetsRequest()
	request.ReplicaID = -1 // Client thường, không phải broker sao chép.
	topic := kmsg.NewListOffsetsRequestTopic()
	topic.Topic = name
	partition := kmsg.NewListOffsetsRequestTopicPartition()
	partition.Partition = 0
	partition.Timestamp = -1 // -1: hỏi offset cuối (latest).
	topic.Partitions = append(topic.Partitions, partition)
	request.Topics = append(request.Topics, topic)
	response, err := request.RequestWith(ctx, client)
	if err != nil {
		t.Fatalf("hỏi offset cuối của %s: %v", name, err)
	}
	if len(response.Topics) != 1 || len(response.Topics[0].Partitions) != 1 {
		t.Fatalf("hỏi offset cuối của %s: trả %d topic", name, len(response.Topics))
	}
	got := response.Topics[0].Partitions[0]
	if got.ErrorCode != 0 {
		t.Fatalf("hỏi offset cuối của %s: mã lỗi Kafka %d", name, got.ErrorCode)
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
