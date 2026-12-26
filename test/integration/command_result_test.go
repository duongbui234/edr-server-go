package integration

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// resultBus là broker riêng của một bài thử cùng client ghi agent.cmdresult.
type resultBus struct {
	broker string
	kafka  *kgo.Client
}

// startResultBus dựng Redpanda riêng với topic agent.cmdresult.
func startResultBus(t *testing.T) *resultBus {
	t.Helper()
	broker := enrollmentAlertBroker(t)
	createTopic(t, broker, agentcommandcontract.ResultTopic)
	kafka, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.MetadataMinAge(100*time.Millisecond))
	require.NoError(t, err)
	t.Cleanup(kafka.Close)
	return &resultBus{broker: broker, kafka: kafka}
}

// resultOf dựng bản tin mà Gateway ghi cho một ảnh chụp item của Agent agentID.
func resultOf(agentID string, item *uplink.CommandResultItemV1) *am.AgentCommandResult {
	return &am.AgentCommandResult{
		GatewayInstanceId: "gateway-ket-qua", Session: &am.SessionRef{AgentId: agentID, SessionId: uuid.NewString()},
		InstallId: uuid.NewString(), QueueEpoch: newQueueEpoch(), RecordSeq: 1,
		ReceivedAtUnixMs: time.Now().UnixMilli(), Result: item,
	}
}

// send ghi result với key và header đúng hợp đồng, chờ broker xác nhận.
func (b *resultBus) send(t *testing.T, result *am.AgentCommandResult) {
	t.Helper()
	value, err := proto.Marshal(result)
	require.NoError(t, err)
	b.sendRaw(t, result.GetSession().GetAgentId(), agentcommandcontract.ResultHeaders(), value)
}

// sendRaw ghi byte tuỳ ý, để thử bản tin hỏng.
func (b *resultBus) sendRaw(t *testing.T, key string, headers []kgo.RecordHeader, value []byte) {
	t.Helper()
	require.NoError(t, b.kafka.ProduceSync(t.Context(), &kgo.Record{
		Topic: agentcommandcontract.ResultTopic, Key: []byte(key), Headers: headers, Value: value,
	}).FirstErr())
}

// startResults chạy consumer agent.cmdresult của Agent Management trên db. Trả
// registry chứa số đo và hàm dừng; test xong cũng tự dừng.
func (b *resultBus) startResults(t *testing.T, db *sql.DB, log *slog.Logger) (*prometheus.Registry, func()) {
	t.Helper()
	registry := prometheus.NewRegistry()
	metrics, err := agentmanagement.NewCommandMetrics(registry)
	require.NoError(t, err)
	consumer, err := agentmanagement.NewCommandResultConsumer(db, agentmanagement.CommandConsumerOptions{
		Brokers: []string{b.broker}, Topic: agentcommandcontract.ResultTopic, Group: agentcommandcontract.ResultGroup,
		LeaveTimeout: 5 * time.Second, Now: time.Now, Log: log, Metrics: metrics,
		// franz-go chỉ báo topic bị tạo lại sau sáu lần đọc hỏng, mặc định chờ tới
		// 2,5 giây giữa hai lần. Rút ngắn để bài thử không phải đợi.
		Kafka: []kgo.Opt{kgo.MetadataMinAge(100 * time.Millisecond), kgo.RetryBackoffFn(func(int) time.Duration { return 100 * time.Millisecond })},
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); consumer.Run(ctx) }()
	stop := func() { cancel(); <-done }
	t.Cleanup(stop)
	return registry, stop
}

// commandMetric đọc bộ đếm hoặc số lần quan sát của số đo name, cộng mọi chuỗi có
// nhãn reason bằng giá trị cho trước; reason rỗng là không lọc.
func commandMetric(t *testing.T, registry *prometheus.Registry, name, reason string) int {
	t.Helper()
	families, err := registry.Gather()
	require.NoError(t, err)
	total := 0.0
	for _, family := range families {
		if family.GetName() != name {
			continue
		}
		for _, metric := range family.GetMetric() {
			matched := reason == ""
			for _, label := range metric.GetLabel() {
				matched = matched || label.GetName() == "reason" && label.GetValue() == reason
			}
			if !matched {
				continue
			}
			if family.GetType() == dto.MetricType_HISTOGRAM {
				total += float64(metric.GetHistogram().GetSampleCount())
			} else {
				total += metric.GetCounter().GetValue()
			}
		}
	}
	return int(total)
}

const skippedMetric = "edr_agent_command_records_skipped_total"

// waitState chờ consumer đưa lệnh tới trạng thái want.
func (l *commandLab) waitState(t *testing.T, commandID, want string) *am.AgentCommand {
	t.Helper()
	require.Eventually(t, func() bool { return l.command(t, commandID).GetState() == want }, 20*time.Second, 50*time.Millisecond, "chờ lệnh thành %s", want)
	return l.command(t, commandID)
}

// succeeded dựng ảnh chụp quét xong với số tệp files.
func succeeded(commandID string, files uint32) *uplink.CommandResultItemV1 {
	return &uplink.CommandResultItemV1{
		CommandId: commandID, State: uplink.CommandState_COMMAND_STATE_SUCCEEDED,
		StartedAtUnixMs: time.Now().Add(-time.Minute).UnixMilli(), FinishedAtUnixMs: time.Now().UnixMilli(),
		Result: &uplink.CommandResultItemV1_Scan{Scan: &uplink.ScanCommandResult{ScanId: "S-1", NumFiles: files, NumDetections: 2}},
	}
}

// TestCommandResultsUpdateCommands đi từ agent.cmdresult tới hồ sơ lệnh: Đã nhận,
// Đang chạy, Xong; bản trùng và bản tới muộn không đổi kết quả; bản tin hỏng bị
// đếm đúng loại và không chặn bản tin sau (LLD 9.3 mục 5.2, 6.4).
func TestCommandResultsUpdateCommands(t *testing.T) {
	t.Parallel()
	bus := startResultBus(t)
	l := startCommandLab(t)
	ids, _ := l.scanAgents(t, 4)
	var log bytes.Buffer // Chỉ đọc sau khi consumer đã dừng.
	registry, stop := bus.startResults(t, sharedDB, slog.New(slog.NewTextHandler(&log, nil)))

	normal := l.createScan(t, ids[0])
	bus.send(t, resultOf(ids[0], &uplink.CommandResultItemV1{CommandId: normal, State: uplink.CommandState_COMMAND_STATE_RECEIVED}))
	received := l.waitState(t, normal, "received")
	require.NotNil(t, received.GetReceivedAt())
	require.Nil(t, received.GetEndedAt())
	waiting := &uplink.CommandResultItemV1{CommandId: normal, State: uplink.CommandState_COMMAND_STATE_RECEIVED,
		Reason: uplink.CommandResultReason_COMMAND_RESULT_REASON_WAITING_SCAN}
	bus.send(t, resultOf(ids[0], waiting))
	require.Eventually(t, func() bool { return l.command(t, normal).GetReason() == "waiting_scan" }, 15*time.Second, 50*time.Millisecond,
		"trang Lệnh biết lệnh đang chờ lần quét theo lịch")
	running := &uplink.CommandResultItemV1{CommandId: normal, State: uplink.CommandState_COMMAND_STATE_RUNNING, StartedAtUnixMs: time.Now().UnixMilli()}
	bus.send(t, resultOf(ids[0], running))
	started := l.waitState(t, normal, "running")
	require.NotNil(t, started.GetStartedAt())
	require.Empty(t, started.GetReason(), "đã chạy thì hết lý do chờ")
	bus.send(t, resultOf(ids[0], succeeded(normal, 48213)))
	done := l.waitState(t, normal, "succeeded")
	require.EqualValues(t, 48213, done.GetNumFiles(), "số tệp có ngay cùng trạng thái Xong (Đ3)")
	require.EqualValues(t, 2, done.GetNumDetections())
	require.Equal(t, "S-1", done.GetScanId())
	require.NotNil(t, done.GetEndedAt())
	require.False(t, done.GetStartedAt().AsTime().Before(done.GetCreatedAt().AsTime()), "giờ Máy sớm hơn giờ tạo bị kẹp")

	// Từ đây tới hết: bản trùng, bản muộn và mọi loại bản tin hỏng, rồi một bản tin
	// tốt của lệnh khác. Bản tốt được áp nghĩa là không bản hỏng nào giữ hàng.
	last := l.createScan(t, ids[1])
	bus.send(t, resultOf(ids[0], running))
	bus.send(t, resultOf(ids[0], succeeded(normal, 1)))
	valid, err := proto.Marshal(resultOf(ids[1], succeeded(last, 5)))
	require.NoError(t, err)
	header := func(key, value string) kgo.RecordHeader { return kgo.RecordHeader{Key: key, Value: []byte(value)} }
	bus.sendRaw(t, ids[1], nil, valid)
	bus.sendRaw(t, ids[1], []kgo.RecordHeader{header("edr-type", "status"), header("edr-version", "1")}, valid)
	bus.sendRaw(t, ids[1], []kgo.RecordHeader{header("edr-type", "command-result"), header("edr-version", "2")}, valid)
	bus.sendRaw(t, ids[1], agentcommandcontract.ResultHeaders(), []byte{0xff, 0xff, 0xff})
	bus.sendRaw(t, ids[0], agentcommandcontract.ResultHeaders(), valid) // Key của Agent khác.
	bus.send(t, resultOf(ids[1], &uplink.CommandResultItemV1{CommandId: "'; DROP TABLE agent; --", State: uplink.CommandState_COMMAND_STATE_RUNNING}))
	bus.send(t, resultOf(ids[1], &uplink.CommandResultItemV1{CommandId: last, State: 77}))
	bus.send(t, resultOf(ids[1], succeeded(uuid.NewString(), 9)))
	bus.send(t, resultOf(ids[2], succeeded(last, 9))) // Agent khác báo kết quả thay.
	bus.send(t, resultOf(ids[1], &uplink.CommandResultItemV1{
		CommandId: last, State: uplink.CommandState_COMMAND_STATE_FAILED, Reason: uplink.CommandResultReason_COMMAND_RESULT_REASON_SCAN_ENGINE,
		Detail: []byte("bộ quét\x00 lỗi \xff" + strings.Repeat("x", 5000)),
	}))
	failed := l.waitState(t, last, "failed")
	require.Equal(t, "scan_engine", failed.GetReason())
	require.True(t, strings.HasPrefix(failed.GetDetail(), "bộ quét lỗi �x"), failed.GetDetail())
	require.Len(t, []rune(failed.GetDetail()), 1000)
	require.Nil(t, failed.NumFiles)

	require.True(t, proto.Equal(done, l.command(t, normal)), "kết quả thật đầu tiên thắng")
	for reason, want := range map[string]int{
		"MISSING_HEADER": 1, "UNKNOWN_TYPE": 1, "UNSUPPORTED_VERSION": 1, "INVALID_PAYLOAD": 1, "INVALID_KEY": 1,
		"invalid": 2, "unknown_command": 1, "wrong_agent": 1,
	} {
		require.Equal(t, want, commandMetric(t, registry, skippedMetric, reason), "loại %s", reason)
	}
	require.Zero(t, commandMetric(t, registry, "edr_agent_command_consumer_retries_total", ""))
	require.Zero(t, commandMetric(t, registry, "edr_agent_command_receive_seconds", ""), "Agent không online lúc tạo thì không đo")

	// Kết quả tới sau khi server đã kết luận vẫn được ghi, và xoá lý do của server.
	late := l.createScan(t, ids[3])
	_, err = managementOwnerDB.ExecContext(t.Context(), `
		UPDATE agent_command SET state = 'unknown', reason = 'agent_replaced', ended_at = now() WHERE command_id = $1`, late)
	require.NoError(t, err)
	bus.send(t, resultOf(ids[3], succeeded(late, 0)))
	recovered := l.waitState(t, late, "succeeded")
	require.Empty(t, recovered.GetReason())
	require.NotNil(t, recovered.NumFiles, "0 tệp khác với chưa báo")

	stop()
	require.Contains(t, log.String(), "reason=wrong_agent")
	require.NotContains(t, log.String(), "DROP TABLE", "chuỗi tuỳ ý của Agent không vào log")
}

// TestCommandResultsWaitForDatabase: PostgreSQL ngừng thì bản tin chờ chứ không
// bị bỏ, và được áp khi kho có lại (LLD 9.3 Đ8).
func TestCommandResultsWaitForDatabase(t *testing.T) {
	t.Parallel()
	bus := startResultBus(t)
	l := startCommandLab(t)
	ids, _ := l.scanAgents(t, 2)
	commands := []string{l.createScan(t, ids[0]), l.createScan(t, ids[1])}

	// Pool riêng của consumer, ngắt được mà không đụng các bài thử khác. Không giữ
	// kết nối rảnh nên mỗi giao dịch phải mở kết nối mới.
	var down atomic.Bool
	config, err := pgx.ParseConfig(managementRuntimeURL)
	require.NoError(t, err)
	config.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if down.Load() {
			return nil, errors.New("PostgreSQL đang dừng")
		}
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, addr)
	}
	db := stdlib.OpenDB(*config)
	db.SetMaxIdleConns(0)
	t.Cleanup(func() { _ = db.Close() })

	down.Store(true)
	registry, _ := bus.startResults(t, db, slog.New(slog.DiscardHandler))
	for i, id := range commands {
		bus.send(t, resultOf(ids[i], succeeded(id, 7)))
	}
	require.Eventually(t, func() bool {
		return commandMetric(t, registry, "edr_agent_command_consumer_retries_total", "") >= 2
	}, 20*time.Second, 50*time.Millisecond)
	for _, id := range commands {
		require.Equal(t, "pending", l.command(t, id).GetState())
	}
	down.Store(false)
	for _, id := range commands {
		require.EqualValues(t, 7, l.waitState(t, id, "succeeded").GetNumFiles())
	}
	require.Zero(t, commandMetric(t, registry, skippedMetric, ""))
}

// TestCommandResultsReadRecreatedTopic: agent.cmdresult bị xoá rồi tạo lại thì
// consumer đang chạy tự đọc topic mới từ đầu (LLD 9.3 mục 6.4, 10.2).
func TestCommandResultsReadRecreatedTopic(t *testing.T) {
	t.Parallel()
	bus := startResultBus(t)
	l := startCommandLab(t)
	ids, _ := l.scanAgents(t, 2)
	first, second := l.createScan(t, ids[0]), l.createScan(t, ids[1])
	bus.startResults(t, sharedDB, slog.New(slog.DiscardHandler))
	bus.send(t, resultOf(ids[0], succeeded(first, 1)))
	l.waitState(t, first, "succeeded")

	request := kmsg.NewPtrDeleteTopicsRequest()
	request.TimeoutMillis = 10_000
	request.TopicNames = []string{agentcommandcontract.ResultTopic} // Phiên bản cũ đọc TopicNames, từ v6 đọc Topics.
	named := kmsg.NewDeleteTopicsRequestTopic()
	named.Topic = kmsg.StringPtr(agentcommandcontract.ResultTopic)
	request.Topics = append(request.Topics, named)
	response, err := request.RequestWith(t.Context(), bus.kafka)
	require.NoError(t, err)
	require.Zero(t, response.Topics[0].ErrorCode)
	bus.kafka.PurgeTopicsFromClient(agentcommandcontract.ResultTopic) // Client ghi cũng nhớ ID của topic cũ.
	createTopic(t, bus.broker, agentcommandcontract.ResultTopic)

	bus.send(t, resultOf(ids[1], succeeded(second, 2)))
	require.EqualValues(t, 2, l.waitState(t, second, "succeeded").GetNumFiles())
}

// TestRunServesCommandPath chạy cả tiến trình Agent Management: tạo lệnh phát
// đúng một thông báo không kèm nội dung, Gateway lấy lệnh, Agent báo Đã nhận và
// số đo thời gian nhận tăng (LLD 9.3 mục 3, 11).
//
// Không song song, xem startObservedManagement.
func TestRunServesCommandPath(t *testing.T) {
	bus := startResultBus(t)
	l := startLab(t)
	id, _ := enrolledAgent(t, l, l.createToken(t, 1))
	l.stopAgentManagement() // Nhường cổng cho tiến trình đầy đủ dưới đây.
	cfg := l.managementConfig
	cfg.KafkaBrokers = []string{bus.broker}
	cfg.ShutdownTimeout = 9 * time.Second // Ngắn hơn hạn chờ dừng 10 giây của hàm dựng.
	registry := prometheus.NewRegistry()
	startObservedManagement(t, cfg, slog.New(slog.DiscardHandler), registry)

	c := commandLabOn(t, l, &commandClock{})
	g := l.asGateway(t, "gateway-run", id, newQueueEpoch())
	require.Eventually(t, func() bool { // Cổng gRPC vừa mở lại, kết nối cũ cần nối lại.
		_, err := g.open()
		return err == nil
	}, 20*time.Second, 100*time.Millisecond)
	openScanSession(t, g, scanKind)
	commandID := c.createScan(t, id.AgentID)

	downlink, err := kgo.NewClient(kgo.SeedBrokers(bus.broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		agentpresencecontract.DownlinkTopic: {0: kgo.NewOffset().AtStart()},
	}))
	require.NoError(t, err)
	t.Cleanup(downlink.Close)
	readReplacementDownlink(t, downlink, id.AgentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_COMMAND_PENDING, -1)

	commands, err := c.fetch(t, g)
	require.NoError(t, err)
	require.Len(t, commands, 1)
	bus.send(t, resultOf(id.AgentID, &uplink.CommandResultItemV1{CommandId: commandID, State: uplink.CommandState_COMMAND_STATE_RECEIVED}))
	c.waitState(t, commandID, "received")
	require.Eventually(t, func() bool {
		return commandMetric(t, registry, "edr_agent_command_receive_seconds", "") == 1
	}, 5*time.Second, 50*time.Millisecond, "Agent online lúc tạo thì có một lần đo")
}

// TestRuntimeRoleBoundsIdleTransactions: bước cấp quyền đặt hạn 30 giây cho giao
// dịch bỏ dở của role runtime, để máy chạy Agent Management mất điện không giữ
// khoá một Máy hàng giờ (LLD 9.3 mục 4.3). Role migration không bị giới hạn.
func TestRuntimeRoleBoundsIdleTransactions(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		db   *sql.DB
		want string
	}{"runtime": {sharedDB, "30s"}, "migration": {managementOwnerDB, "0"}} {
		t.Run(name, func(t *testing.T) {
			var got string
			require.NoError(t, tc.db.QueryRowContext(t.Context(), `SHOW idle_in_transaction_session_timeout`).Scan(&got))
			require.Equal(t, tc.want, got)
		})
	}
}
