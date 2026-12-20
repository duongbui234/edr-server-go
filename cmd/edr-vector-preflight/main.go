// Lệnh edr-vector-preflight kiểm đích bằng chính cấu hình của pipeline
// trước khi Vector vào consumer group. Chỉ in lỗi cấu hình, không đọc payload.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/sinkcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

const (
	// producerLimit là mặc định của message.max.bytes trong hai cấu hình
	// Vector ("${EDR_VECTOR_KAFKA_MAX_MESSAGE_BYTES:-2097152}"), bằng trần
	// của topic DLQ trong hợp đồng. Biến môi trường ghi đè thì start.sh
	// truyền cùng giá trị cho preflight và cho Vector.
	producerLimit = normcontract.DLQMaxMessageBytes

	// checkTimeout là hạn chung của mọi phép kiểm. Đủ cho vài vòng hỏi
	// Kafka và ClickHouse trong mạng nội bộ, và ngắn hơn nhiều so với
	// healthcheck của Compose (20 lần × 5 giây): preflight treo thì service
	// thoát với lỗi rõ ràng trước khi Compose coi nó là không khoẻ.
	checkTimeout = 20 * time.Second

	// responseLimit là số byte tối đa đọc từ response ClickHouse. Mọi kết
	// quả mong đợi đều nhỏ (một số hay danh sách cột); giới hạn để một
	// response lạ không làm preflight đọc mãi hay giữ nhiều bộ nhớ.
	responseLimit = 4096
)

// main chạy kiểm tra trong một hạn chung (checkTimeout) với tên pipeline
// start.sh truyền vào. In "đạt" và thoát 0 khi đủ điều kiện; in lỗi và thoát
// 1 nếu cấu hình thiếu hoặc không chứng minh được đủ điều kiện với Kafka và
// ClickHouse, để start.sh không chạy Vector.
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	err := check(ctx, os.Args[1:])
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "edr-vector-preflight:", err)
		os.Exit(1)
	}
	fmt.Println("edr-vector-preflight: đạt")
}

// check chạy các phép kiểm của một pipeline.
//
// Tham số:
//   - ctx:  hạn của cả lần kiểm (checkTimeout).
//   - args: đối số dòng lệnh; đúng một phần tử là tên pipeline
//     (event-normalize hoặc event-sink) do start.sh truyền.
//
// Broker và trần producer đọc từ môi trường như Vector. Trả nil khi đạt;
// lỗi khi sai đối số, EDR_VECTOR_KAFKA_MAX_MESSAGE_BYTES không phải số
// nguyên dương, hoặc một phép kiểm Kafka hay ClickHouse không đạt.
func check(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("dùng edr-vector-preflight event-normalize|event-sink")
	}
	limit := producerLimit
	if rawLimit, set := os.LookupEnv("EDR_VECTOR_KAFKA_MAX_MESSAGE_BYTES"); set {
		var err error
		limit, err = strconv.Atoi(rawLimit)
		if err != nil || limit <= 0 {
			return errors.New("EDR_VECTOR_KAFKA_MAX_MESSAGE_BYTES phải là số nguyên dương")
		}
	}

	switch args[0] {
	case "event-normalize":
		if err := checkKafka(ctx, "EDR_EVENT_NORMALIZE_KAFKA_BROKERS", limit,
			rawcontract.Topic, normcontract.DLQTopic, normcontract.Topic); err != nil {
			return err
		}
		// Cùng phép kiểm cho nhánh SCAN trước khi khởi động hai consumer.
		return checkKafka(ctx, "EDR_EVENT_NORMALIZE_KAFKA_BROKERS", limit,
			rawcontract.ScanTopic, normcontract.ScanDLQTopic, normcontract.Topic)
	case "event-sink":
		if err := checkKafka(ctx, "EDR_EVENT_SINK_KAFKA_BROKERS", limit, normcontract.Topic, sinkcontract.DLQTopic, ""); err != nil {
			return err
		}
		return checkClickHouse(ctx)
	default:
		return errors.New("pipeline phải là event-normalize hoặc event-sink")
	}
}

// checkKafka đọc Metadata và DescribeConfigs dưới danh tính runtime của
// Vector để chứng minh topic có mặt, danh tính có đúng quyền và trần kích
// thước của DLQ cùng đích đủ chứa bản ghi lớn nhất của nguồn.
//
// Tham số:
//   - ctx:        hạn của các lần hỏi broker.
//   - brokersEnv: tên biến môi trường chứa danh sách broker của pipeline.
//   - limit:      trần message.max.bytes của producer Vector.
//   - source:     topic Vector đọc (cần quyền READ).
//   - dlq:        topic DLQ Vector ghi (cần quyền WRITE).
//   - output:     topic đích chính (cần WRITE); rỗng khi đích là ClickHouse.
//
// Trả lỗi nếu thiếu broker, thiếu topic hay quyền, không biết chắc trần
// kích thước của từng topic, hoặc DLQ, đích hay producer không đủ chỗ.
func checkKafka(ctx context.Context, brokersEnv string, limit int, source, dlq, output string) error {
	brokers := strings.Split(os.Getenv(brokersEnv), ",")
	for i := range brokers {
		brokers[i] = strings.TrimSpace(brokers[i])
		if brokers[i] == "" {
			return fmt.Errorf("%s cần địa chỉ broker Kafka", brokersEnv)
		}
	}
	opts := []kgo.Opt{kgo.SeedBrokers(brokers...)}
	// Cùng TLS/SCRAM như Vector; chỉ fixture broker riêng chọn false.
	if os.Getenv("EDR_VECTOR_KAFKA_SECURE") != "false" {
		auth, err := storetls.KafkaOptionsFromEnv()
		if err != nil {
			return err
		}
		opts = append(opts, auth...)
	}
	client, err := kgo.NewClient(opts...)
	if err != nil {
		return errors.New("địa chỉ broker Kafka không hợp lệ")
	}
	defer client.Close()

	meta := kmsg.NewPtrMetadataRequest()
	// Thiếu cờ này thì broker không trả bitmask quyền của danh tính trên
	// từng topic (AuthorizedOperations để -2147483648), và preflight không
	// chứng minh được quyền đọc hay ghi.
	meta.IncludeTopicAuthorizedOperations = true
	configs := kmsg.NewPtrDescribeConfigsRequest()
	want := map[string]kmsg.ACLOperation{source: kmsg.ACLOperationRead, dlq: kmsg.ACLOperationWrite}
	if output != "" {
		want[output] = kmsg.ACLOperationWrite
	}
	for topic := range want {
		meta.Topics = append(meta.Topics, kmsg.MetadataRequestTopic{Topic: kmsg.StringPtr(topic)})
		configs.Resources = append(configs.Resources, kmsg.DescribeConfigsRequestResource{
			// Hỏi cấu hình của topic (không phải broker hay cụm).
			ResourceType: kmsg.ConfigResourceTypeTopic,
			// Tên topic cần đọc cấu hình.
			ResourceName: topic,
			// Chỉ cần trần kích thước bản ghi; không hỏi khoá khác để
			// response nhỏ và không phụ thuộc quyền đọc cấu hình khác.
			ConfigNames: []string{"max.message.bytes"},
		})
	}

	listed, err := meta.RequestWith(ctx, client)
	if err != nil {
		return fmt.Errorf("đọc metadata Kafka: %w", err)
	}
	seen := make(map[string]bool, len(want))
	for _, topic := range listed.Topics {
		if topic.Topic == nil {
			continue
		}
		name := *topic.Topic
		if err := kerr.ErrorForCode(topic.ErrorCode); err != nil {
			return fmt.Errorf("topic %s: %w", name, err)
		}
		operation, needed := want[name]
		// AuthorizedOperations là bitmask: bit thứ n bật khi danh tính có
		// quyền ACL mang mã n (READ = 3, WRITE = 4 theo giao thức Kafka).
		if needed && (len(topic.Partitions) == 0 || topic.AuthorizedOperations&(1<<operation) == 0) {
			return fmt.Errorf("không xác nhận được partition hoặc quyền %s trên %s", operation, name)
		}
		seen[name] = true
	}
	for name := range want {
		if !seen[name] {
			return fmt.Errorf("không có metadata của %s", name)
		}
	}

	described, err := configs.RequestWith(ctx, client)
	if err != nil {
		return fmt.Errorf("đọc trần kích thước Kafka: %w", err)
	}
	maxBytes := make(map[string]int, len(want))
	for _, resource := range described.Resources {
		if err := kerr.ErrorForCode(resource.ErrorCode); err != nil {
			return fmt.Errorf("đọc cấu hình topic %s: %w", resource.ResourceName, err)
		}
		for _, entry := range resource.Configs {
			if entry.Name == "max.message.bytes" && entry.Value != nil {
				// Bỏ lỗi parse: giá trị không phải số để lại 0, và vòng
				// kiểm ngay sau báo "không xác định được" cho topic đó.
				maxBytes[resource.ResourceName], _ = strconv.Atoi(*entry.Value)
			}
		}
	}
	for name := range want {
		if maxBytes[name] <= 0 {
			return fmt.Errorf("không xác định được max.message.bytes của %s", name)
		}
	}
	// DLQ sao nguyên value và thêm key/header, nên cần chừa chỗ bằng trần
	// nguồn hiện tại cộng phần bao. 1 MiB dư trong lab; kiểm tối thiểu 4 KiB.
	const dlqOverhead = 4 << 10
	if maxBytes[dlq]-maxBytes[source] < dlqOverhead {
		return fmt.Errorf("%s quá nhỏ so với %s và header DLQ", dlq, source)
	}
	if limit-maxBytes[source] < dlqOverhead {
		return fmt.Errorf("EDR_VECTOR_KAFKA_MAX_MESSAGE_BYTES quá nhỏ so với %s và header DLQ", source)
	}
	if output != "" && maxBytes[output] < maxBytes[source] {
		return fmt.Errorf("%s quá nhỏ so với %s", output, source)
	}
	return nil
}

// checkClickHouse kiểm quyền INSERT, lược đồ bảng đầu vào và kết nối view
// kho bằng tài khoản của Vector từ môi trường. Không chèn dòng thăm dò.
//
// Tham số:
//   - ctx: hạn của các truy vấn.
//
// Trả nil khi đạt; lỗi khi endpoint hay mật khẩu sai dạng, CA không đọc
// được, hoặc một phép kiểm không đạt. Lỗi chỉ nêu tên phép kiểm và mã HTTP,
// không kèm nội dung response hay mật khẩu.
func checkClickHouse(ctx context.Context) error {
	// Cùng cờ tắt TLS và SCRAM của Kafka: chỉ fixture test (ClickHouse tạm
	// không có TLS) đặt false. Tên biến nói Kafka vì lab chỉ có một công tắc
	// bảo mật cho cả pipeline Vector.
	secure := os.Getenv("EDR_VECTOR_KAFKA_SECURE") != "false"
	endpoint, err := clickHouseEndpoint(os.Getenv("EDR_EVENT_SINK_CLICKHOUSE_ENDPOINT"), secure)
	if err != nil {
		return err
	}
	password := os.Getenv("EDR_EVENT_SINK_CLICKHOUSE_PASSWORD")
	if password == "" {
		return errors.New("thiếu EDR_EVENT_SINK_CLICKHOUSE_PASSWORD")
	}
	client := &http.Client{
		// Không chuyển bí mật sang đích khác nếu đích trả redirect.
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	if secure {
		tlsConfig, err := storetls.ClientConfig(os.Getenv("EDR_CLICKHOUSE_CA_FILE"))
		if err != nil {
			return err
		}
		// Đi thẳng tới kho đã xác minh, dùng cùng CA với Event sink.
		transport := &http.Transport{TLSClientConfig: tlsConfig}
		defer transport.CloseIdleConnections()
		client.Transport = transport
	}
	for _, step := range []struct {
		label, query, expected string
	}{
		{"quyền ghi ClickHouse", "CHECK GRANT INSERT ON edr.events_raw", "1"},
		{"lược đồ ClickHouse", `SELECT name, type FROM system.columns WHERE database = 'edr' AND table = 'events_raw' ORDER BY position FORMAT TabSeparatedRaw`,
			"event_id\tFixedString(64)\nagent_id\tUUID\ngroup_id\tUUID\nhostname\tString\nqueue_epoch\tFixedString(32)\n" +
				"record_seq\tInt64\nstream\tEnum8('TELEMETRY' = 1, 'ALERT' = 2, 'SCAN' = 3)\n" +
				"time\tDateTime64(3, 'UTC')\nreceived_at\tDateTime64(3, 'UTC')\n" +
				"class_uid\tUInt32\nactivity_id\tUInt16\nstatus_id\tUInt16\nseverity_id\tUInt8\nocsf_version\tLowCardinality(String)\n" +
				"user_name\tNullable(String)\nsrc_ip\tNullable(IPv6)\nraw\tString"},
		{"view ghi ClickHouse", `SELECT count() FROM system.tables WHERE database = 'edr' AND name = 'events_raw'
			AND engine = 'Null' AND has(arrayZip(dependencies_database, dependencies_table), ('edr', 'events_raw_to_events'))`, "1"},
	} {
		if err := checkQuery(ctx, client, endpoint.String(), password, step.label, step.query, step.expected); err != nil {
			return err
		}
	}
	return nil
}

// clickHouseEndpoint kiểm EDR_EVENT_SINK_CLICKHOUSE_ENDPOINT, mỗi điều kiện
// một thông báo riêng để người vận hành biết phần nào của URL cần sửa.
//
// Tham số:
//   - raw:    giá trị biến môi trường.
//   - secure: false chỉ khi fixture test tắt bảo mật; khi đó nhận cả http.
//
// Trả URL đã phân tích; lỗi khi không phân tích được, sai lược đồ, thiếu
// host, chứa tên người dùng hay mật khẩu (mật khẩu đi riêng qua
// EDR_EVENT_SINK_CLICKHOUSE_PASSWORD, không để lộ trong URL), hoặc có query
// hay fragment (Vector tự thêm tham số truy vấn của nó).
func clickHouseEndpoint(raw string, secure bool) (*url.URL, error) {
	const name = "EDR_EVENT_SINK_CLICKHOUSE_ENDPOINT"
	endpoint, err := url.Parse(raw)
	switch {
	case err != nil:
		return nil, errors.New(name + " không phải URL hợp lệ")
	case secure && endpoint.Scheme != "https":
		return nil, errors.New(name + " phải dùng https khi bật bảo mật")
	case endpoint.Scheme != "https" && endpoint.Scheme != "http":
		return nil, errors.New(name + " phải dùng http hoặc https")
	case endpoint.Host == "":
		return nil, errors.New(name + " thiếu host của ClickHouse")
	case endpoint.User != nil:
		return nil, errors.New(name + " không được chứa tên người dùng hay mật khẩu")
	case endpoint.RawQuery != "" || endpoint.Fragment != "":
		return nil, errors.New(name + " không được có query hay fragment")
	}
	return endpoint, nil
}

// checkQuery gửi một truy vấn kiểm cấu hình qua HTTP với tài khoản INSERT
// của Event sink.
//
// Tham số:
//   - ctx:      hạn của truy vấn.
//   - client:   client HTTP đã gắn CA của kho (hoặc HTTP thường ở fixture),
//     không theo redirect.
//   - endpoint: URL ClickHouse đã kiểm bằng clickHouseEndpoint.
//   - password: mật khẩu của eventstorecontract.EventSinkUser.
//   - label:    tên phép kiểm, in trong lỗi.
//   - query:    câu SQL gửi trong thân request.
//   - expected: kết quả nhỏ, cố định mong đợi sau khi bỏ khoảng trắng hai đầu.
//
// Trả nil khi kết quả khớp; lỗi chỉ nêu label và mã HTTP, không trả nội
// dung response hay mật khẩu.
func checkQuery(ctx context.Context, client *http.Client, endpoint, password, label, query, expected string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(query)) // #nosec G704 -- URL do người vận hành đặt, không nhận từ sự kiện hay request bên ngoài.
	if err != nil {
		return fmt.Errorf("%s: không tạo được truy vấn", label)
	}
	request.SetBasicAuth(eventstorecontract.EventSinkUser, password)
	response, err := client.Do(request) // #nosec G704 -- chỉ truy vấn endpoint ClickHouse đã cấu hình, không theo redirect.
	if err != nil {
		return fmt.Errorf("%s: không kết nối được ClickHouse", label)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: ClickHouse trả HTTP %d", label, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, responseLimit))
	if err != nil || strings.TrimSpace(string(body)) != expected {
		return fmt.Errorf("%s không khớp cấu hình cần thiết", label)
	}
	return nil
}
