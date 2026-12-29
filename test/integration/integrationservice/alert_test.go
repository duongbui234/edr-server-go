package integrationservice_test

// Kiểm cảnh báo hệ thống về chính kết nối SIEM (LLD 06.22 mục 8): SIEM hỏng quá 15 phút,
// bản tin chờ sắp mất, và phần mà trang Tích hợp phải nói ra. Cảnh báo được đọc từ topic
// alert như Alert Management đọc; các mốc 15 phút, 5 phút, 5 ngày do đồng hồ test đẩy.

import (
	"context"
	"encoding/binary"
	"hash/crc32"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// ID luật cố định của hai loại cảnh báo (06.19 mục 3.2). Viết thẳng ở đây chứ không lấy từ
// gói hợp đồng: đổi ID là tách cảnh báo đang gộp làm hai, test phải đỏ khi đó.
const (
	unreachableRule = "7ecaae7f-df4a-43cb-a468-6777ddcd695b"
	backlogRule     = "14ec2e9c-49ea-4e95-aea7-e3125c4e6a0a"
)

// systemAlerts đọc mọi cảnh báo hệ thống đang nằm trên topic của test có rule_id cho trước,
// theo thứ tự trên topic. Mỗi lần gọi đọc lại từ đầu topic bằng một client mới.
func (s *sendLab) systemAlerts(t *testing.T, rule string) []alertcontract.Message {
	t.Helper()
	return s.systemAlertsFrom(t, rule, 0)
}

// systemAlertsFrom như systemAlerts nhưng chỉ đọc từ offset from, để đi qua một lô hỏng.
func (s *sendLab) systemAlertsFrom(t *testing.T, rule string, from int64) []alertcontract.Message {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	head, err := siem.ReadHead(ctx, kafka, s.topic)
	require.NoError(t, err)
	start, end := max(from, head.Starts[0]), head.Ends[0] // Topic của test có một partition.
	if start >= end {
		return nil
	}
	consumer, err := kgo.NewClient(kgo.SeedBrokers(brokers...),
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{s.topic: {0: kgo.NewOffset().At(start)}}))
	require.NoError(t, err)
	defer consumer.Close()
	var out []alertcontract.Message
	for next := start; next < end; {
		fetches := consumer.PollFetches(ctx)
		require.NoError(t, fetches.Err())
		for _, r := range fetches.Records() {
			next = r.Offset + 1
			m, err := alertcontract.Decode(r)
			require.NoError(t, err)
			if m.Source == alertcontract.SourceSystem && m.RuleID.String() == rule {
				out = append(out, m)
			}
		}
	}
	return out
}

// waitForSystemAlerts chờ tới khi topic có đúng want cảnh báo của rule rồi trả chúng.
func (s *sendLab) waitForSystemAlerts(t *testing.T, rule string, want int) []alertcontract.Message {
	t.Helper()
	var got []alertcontract.Message
	eventually(t, func() bool { got = s.systemAlerts(t, rule); return len(got) >= want }, "cảnh báo hệ thống lên topic")
	require.Len(t, got, want)
	return got
}

// waitForPending chờ tới khi trang Tích hợp thấy đúng want bản tin chờ. Số này do vòng
// theo dõi ghi, cùng giao dịch với việc đổi tình trạng: thấy nó là vòng đó đã chạy xong.
func (s *sendLab) waitForPending(t *testing.T, want uint64) {
	t.Helper()
	eventually(t, func() bool { return s.overview().GetPendingMessages() == want }, "số bản tin chờ")
}

// watched chờ vòng theo dõi chạy thêm ba lượt, để chắc có lượt bắt đầu sau lời gọi và cảnh
// báo của nó (nếu có) đã kịp lên topic. Dùng trước khi khẳng định "chưa có gì xảy ra".
func (s *sendLab) watched(t *testing.T) {
	t.Helper()
	const runs = "edr_integration_siem_watch_runs_total"
	from := count(t, s.metrics, runs)
	eventually(t, func() bool { return count(t, s.metrics, runs) >= from+3 }, "vòng theo dõi chạy")
}

// advance đẩy đồng hồ tới trước d rồi chờ luồng gửi (của một SIEM đang bật) ghi nhịp theo
// giờ mới. Đồng hồ thật không nhảy; không chờ thì hai lần đẩy liền nhau, giữa lúc luồng đang
// nối, trông như luồng đã kẹt nhiều phút.
func (s *sendLab) advance(t *testing.T, clock *testClock, d time.Duration) {
	t.Helper()
	clock.advance(d)
	at := clock.now()
	eventually(t, func() bool { return s.overview().GetUpdatedAt().AsTime().After(at) }, "nhịp của luồng gửi theo giờ mới")
}

// downSIEM bật SIEM trỏ tới một đoạn mạng đang đứt, rồi chờ trang ghi giờ bắt đầu hỏng.
func (s *sendLab) downSIEM(t *testing.T) (*tlstest.Receiver, *proxy) {
	t.Helper()
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	siemNetwork.setDown(true)
	s.enable(0, siemNetwork.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING)
	eventually(t, func() bool { return s.overview().GetDownSince() != nil }, "ghi giờ bắt đầu hỏng")
	return receiver, siemNetwork
}

// TestSIEMDownPastFifteenMinutesRaisesOneMediumAlert: SIEM ngừng 14 phút thì chưa báo; quá
// 15 phút thì đúng một cảnh báo mức Trung bình về kết nối siem, và không thêm cảnh báo nào
// khi nó còn hỏng tiếp.
func TestSIEMDownPastFifteenMinutesRaisesOneMediumAlert(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	s.downSIEM(t)

	s.advance(t, clock, 14*time.Minute)
	s.publishFindings(t, 2)
	s.watched(t)
	require.Empty(t, s.systemAlerts(t, unreachableRule), "chưa đủ 15 phút")
	require.EqualValues(t, 2, s.overview().GetPendingMessages())
	require.NotNil(t, s.overview().GetOldestPendingAt())

	s.advance(t, clock, 2*time.Minute)
	alert := s.waitForSystemAlerts(t, unreachableRule, 1)[0]
	require.Equal(t, "Không gửi được cảnh báo tới SIEM", alert.Title)
	require.Equal(t, alertcontract.SeverityMedium, alert.Severity)
	require.Equal(t, 50, alert.RiskScore)
	require.Equal(t, []string{"edr.integration"}, alert.EntityFields)
	require.Equal(t, "siem", alert.EntityValue)
	require.Empty(t, alert.Agents, "không mang dữ liệu của Máy nào")

	s.advance(t, clock, time.Hour)
	s.waitForPending(t, 3) // Chính cảnh báo vừa lên topic cũng chờ tới SIEM.
	s.watched(t)
	require.Len(t, s.systemAlerts(t, unreachableRule), 1, "một đợt hỏng, một cảnh báo")
}

// waitForDownCleared chờ trang không còn ghi "hỏng từ lúc nào".
func (s *sendLab) waitForDownCleared(t *testing.T) {
	t.Helper()
	eventually(t, func() bool { return s.overview().GetDownSince() == nil }, "coi là đã khoẻ")
}

// TestSIEMBackWithinFifteenMinutesRaisesNothingAndTheNextOutageStartsAfresh: hỏng dưới 15
// phút thì không báo; nối lại chưa đủ 5 phút thì chưa coi là khoẻ; khoẻ rồi thì đợt hỏng
// sau tính giờ lại từ đầu.
func TestSIEMBackWithinFifteenMinutesRaisesNothingAndTheNextOutageStartsAfresh(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	_, siemNetwork := s.downSIEM(t)

	s.advance(t, clock, 14*time.Minute)
	siemNetwork.setDown(false)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	s.advance(t, clock, 46*time.Second) // Tới nhịp đóng sạch: SIEM xác nhận.
	s.waitForCleanClose(t, time.Time{})
	s.advance(t, clock, 3*time.Minute) // Tổng gần 18 phút kể từ lúc hỏng, mới nối gần 4 phút.
	s.watched(t)
	require.NotNil(t, s.overview().GetDownSince(), "nối lại 4 phút chưa đủ để coi là khoẻ")
	require.Empty(t, s.systemAlerts(t, unreachableRule), "SIEM đã xác nhận lại trước mốc 15 phút")

	s.advance(t, clock, 2*time.Minute)
	s.waitForDownCleared(t)
	require.Empty(t, s.systemAlerts(t, unreachableRule))

	siemNetwork.cut()
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING)
	eventually(t, func() bool { return s.overview().GetDownSince() != nil }, "đợt hỏng mới")
	s.advance(t, clock, 14*time.Minute)
	s.watched(t)
	require.Empty(t, s.systemAlerts(t, unreachableRule), "đợt hỏng mới tính từ lúc đứt lại")
}

// TestFlappingSIEMRaisesOneAlertNotAStream: SIEM nối được rồi đứt, lần nào cũng trước mốc 5
// phút được coi là khoẻ. Đó là một đợt hỏng liền: đúng một cảnh báo sau 15 phút, dù chập
// chờn nửa giờ.
func TestFlappingSIEMRaisesOneAlertNotAStream(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	_, siemNetwork := s.downSIEM(t)
	since := s.overview().GetDownSince().AsTime()

	for range 8 {
		siemNetwork.setDown(false)
		s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED) // Nối lại xong mới cắt tiếp.
		s.advance(t, clock, 4*time.Minute)
		siemNetwork.cut()
		s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING)
		require.Equal(t, since, s.overview().GetDownSince().AsTime(), "vẫn là đợt hỏng cũ")
	}
	s.waitForSystemAlerts(t, unreachableRule, 1)
	s.watched(t)
	require.Len(t, s.systemAlerts(t, unreachableRule), 1)
}

// TestSIEMThatNeverClosesCountsAsBroken: SIEM đọc hết nhưng không đóng theo, nên không dòng
// nào được xác nhận. Kết nối mở bao lâu cũng không làm nó khoẻ.
func TestSIEMThatNeverClosesCountsAsBroken(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, func(o *siem.LoopOptions) { clock.use(o); o.CloseTimeout = 500 * time.Millisecond })
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.NeverClose)
	s.enable(0, receiver.Port, 2)
	sent := s.publishFindings(t, 2)
	delivered(t, sent, receiver)

	s.advance(t, clock, 46*time.Second) // Tới nhịp đóng sạch đầu tiên.
	eventually(t, func() bool { return s.overview().GetDownSince() != nil }, "không đóng theo là hỏng")
	for range 3 {
		s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
		s.advance(t, clock, 6*time.Minute) // Lâu hơn mốc khoẻ, và qua nhịp kế tiếp.
		s.watched(t)
		require.NotNil(t, s.overview().GetDownSince(), "chưa lần nào SIEM xác nhận")
	}
	s.waitForSystemAlerts(t, unreachableRule, 1)
}

// TestDisabledSIEMIsNotBroken: tắt một SIEM đang hỏng thì không báo, dù tắt bao lâu; bật lại
// thì tính giờ từ đầu.
func TestDisabledSIEMIsNotBroken(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	_, siemNetwork := s.downSIEM(t)
	s.advance(t, clock, 14*time.Minute)

	s.disable(1, siemNetwork.Port)
	s.publishFindings(t, 1)
	s.waitForDownCleared(t)
	clock.advance(6 * 24 * time.Hour)
	s.watched(t)
	require.Empty(t, s.systemAlerts(t, unreachableRule))
	require.Empty(t, s.systemAlerts(t, backlogRule))
	got := s.overview()
	require.Zero(t, got.GetPendingMessages(), "đang tắt thì không bản nào chờ gửi")
	require.Nil(t, got.GetOldestPendingAt())
	require.False(t, got.GetStale(), "đang tắt thì không có số liệu nào để cũ")

	s.enable(2, siemNetwork.Port, 2)
	eventually(t, func() bool { return s.overview().GetDownSince() != nil }, "đợt hỏng của lần bật mới")
	s.advance(t, clock, 14*time.Minute)
	s.watched(t)
	require.Empty(t, s.systemAlerts(t, unreachableRule))
}

// TestATopicRecreatedWhileTheSIEMIsDisabledRaisesNothing: SIEM đang tắt thì không xét (06.22
// mục 8), nên topic bị tạo lại trong lúc đó không sinh cảnh báo tồn, kể cả khi bật lại. Phần
// của topic cũ hiện là đã mất trên trang, cho người bật lại thấy.
func TestATopicRecreatedWhileTheSIEMIsDisabledRaisesNothing(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	before := s.publishFindings(t, 1)
	delivered(t, before, receiver)
	version = s.disable(version, receiver.Port)
	s.openGap(t)
	s.publishFindings(t, 2) // Chỉ nằm trên topic sắp bị xoá.

	rpk(t, "topic", "delete", s.topic)
	kafka.PurgeTopicsFromClient(s.topic) // Client gửi bản ghi cũng nhớ ID của topic cũ.
	s.createTopic(t)
	s.enable(version, receiver.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	delivered(t, append(before, s.publishFindings(t, 1)...), receiver)

	s.watched(t)
	require.Zero(t, s.queuedAlerts(t))
	require.Empty(t, s.systemAlerts(t, backlogRule))
	require.True(t, slices.ContainsFunc(s.gaps(), func(g *integrationv1.SiemGap) bool { return g.GetLost() }),
		"phần của topic cũ phải hiện là đã mất")
}

// TestPendingOlderThanFiveDaysRaisesOneHighAlert: bản tin chờ 5 ngày thì đúng một cảnh báo mức
// Cao, trước khi topic xoá ở ngày thứ 7; hết tồn rồi tồn lại thì báo lại.
func TestPendingOlderThanFiveDaysRaisesOneHighAlert(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	_, siemNetwork := s.downSIEM(t)
	s.publishFindings(t, 3)
	s.waitForPending(t, 3)

	s.advance(t, clock, 5*24*time.Hour-time.Hour)
	s.watched(t)
	require.Empty(t, s.systemAlerts(t, backlogRule), "chưa đủ 5 ngày")

	s.advance(t, clock, 2*time.Hour)
	alert := s.waitForSystemAlerts(t, backlogRule, 1)[0]
	require.Equal(t, "Bản tin chờ gửi SIEM sắp mất hoặc đã mất", alert.Title)
	require.Equal(t, alertcontract.SeverityHigh, alert.Severity)
	require.Equal(t, 70, alert.RiskScore)
	require.Equal(t, "siem", alert.EntityValue)
	s.advance(t, clock, 24*time.Hour)
	s.watched(t)
	require.Len(t, s.systemAlerts(t, backlogRule), 1, "một đợt tồn, một cảnh báo")

	siemNetwork.setDown(false) // SIEM chạy lại: gửi hết, rồi lần đóng sạch xác nhận.
	s.waitForPending(t, 0)
	s.advance(t, clock, 46*time.Second)
	eventually(t, func() bool { return s.overview().GetOldestPendingAt() == nil }, "hết phần chờ")

	siemNetwork.cut()
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING)
	s.publishFindings(t, 1) // Đồng hồ test đã đi trước hơn 5 ngày, nên bản này coi như cũ ngay.
	s.waitForSystemAlerts(t, backlogRule, 2)
}

// TestAFailedOutboxWriteLosesNoAlert: cờ "đã báo" và dòng outbox đi trong một giao dịch
// (06.22 mục 8). Ghi dòng hỏng thì cờ cũng không được đặt, nên khi kho ghi lại được thì cảnh
// báo vẫn đi.
func TestAFailedOutboxWriteLosesNoAlert(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	var logs logBuffer // Đọc log để biết vòng theo dõi đã thử xếp cảnh báo và hỏng.
	s := newSendLab(t, func(o *siem.LoopOptions) {
		clock.use(o)
		o.Log = slog.New(slog.NewTextHandler(&logs, nil))
	})
	s.downSIEM(t)
	s.exec(t, "REVOKE INSERT ON alert_outbox FROM integration_service_runtime")
	clock.advance(16 * time.Minute)
	// Dấu hai chấm: thông điệp của lỗi ghi, khác dòng log của lần xếp được.
	eventually(t, func() bool { return strings.Count(logs.String(), "xếp cảnh báo hệ thống: ") >= 2 }, "đã thử xếp và hỏng")
	require.Zero(t, s.queuedAlerts(t))

	s.exec(t, "GRANT INSERT ON alert_outbox TO integration_service_runtime")
	s.waitForSystemAlerts(t, unreachableRule, 1)
}

// Dòng của một lần gửi lại cũ theo ý người bấm, không phải cảnh báo đang chờ (06.22 mục 8 và
// 14): lần đó đang chạy, đã huỷ hay đã hỏng đều không sinh cảnh báo tồn, và cũng không che phần
// chờ thật sau đó.
func TestResendLinesAreNotTheBacklog(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		end  func(t *testing.T, s *sendLab, id string) // Cách kết thúc lần gửi lại đang chạy.
	}{
		{"đã huỷ", func(t *testing.T, s *sendLab, id string) { require.NoError(t, s.cancel(t, id)) }},
		{"đã hỏng", func(t *testing.T, s *sendLab, _ string) {
			// Topic xoá phần còn phải gửi lại: lần đó kết thúc "failed" (RANGE_EXPIRED). Luồng
			// chính đã đi qua đoạn này nên việc xoá không làm mất gì của nó.
			rpk(t, "topic", "trim-prefix", s.topic, "--offset", "550", "--no-confirm")
			s.waitResend(t, s.overview().GetResend().GetId(), contract.ResendFailed)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			clock := newTestClock()
			s := newSendLab(t, func(o *siem.LoopOptions) { clock.use(o); o.ResendRate = 100 })
			receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
			siemNetwork := newProxy(t, receiver.Port) // Đứng giữa để cắt được SIEM ở cuối bài.
			version := s.enable(0, siemNetwork.Port, 2)
			s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
			gap, _ := s.gapOf(t, version, siemNetwork.Port, func() { s.publishFindings(t, 600) }) // Gửi lại mất chừng 6 giây.
			id := s.resendGap(t, gap.GetId())
			eventually(t, func() bool { return len(receiver.Frames()) >= 10 }, "đang gửi lại")

			s.advance(t, clock, 6*24*time.Hour)
			s.watched(t)
			require.Equal(t, contract.ResendRunning, s.overview().GetResend().GetState(), "lúc đó lần gửi lại còn đang chạy")
			require.Empty(t, s.systemAlerts(t, backlogRule))
			require.Nil(t, s.overview().GetOldestPendingAt())

			tt.end(t, s, id)
			s.advance(t, clock, time.Hour)
			s.watched(t)
			require.Empty(t, s.systemAlerts(t, backlogRule))

			siemNetwork.cut()
			s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING)
			s.publishFindings(t, 1) // Giờ trên topic là giờ thật của broker, còn đồng hồ test đã đi trước hơn 6 ngày.
			s.waitForSystemAlerts(t, backlogRule, 1)
		})
	}
}

// publishUnreadable ghi vào topic của test một lô mà không ai giải mã được: đầu lô và CRC
// đúng nên broker nhận, còn phần thân khai là gzip mà không phải gzip.
func (s *sendLab) publishUnreadable(t *testing.T) {
	t.Helper()
	head, err := siem.ReadHead(t.Context(), kafka, s.topic)
	require.NoError(t, err)
	now := time.Now().UnixMilli()
	batch := kmsg.NewRecordBatch()
	batch.Magic, batch.Attributes = 2, 1 // Khuôn lô hiện hành; bit 0 của Attributes: nén gzip.
	batch.FirstTimestamp, batch.MaxTimestamp = now, now
	batch.ProducerID, batch.ProducerEpoch, batch.FirstSequence = -1, -1, -1 // Không phải producer idempotent.
	batch.NumRecords, batch.Records = 1, []byte("không phải gzip")
	encoded := batch.AppendTo(nil)
	// Length tính từ sau chính nó (bỏ 8 byte offset và 4 byte độ dài); CRC phủ từ Attributes.
	const lengthFrom, crcAt, crcFrom = 12, 17, 21
	binary.BigEndian.PutUint32(encoded[8:], uint32(len(encoded)-lengthFrom)) // #nosec G115 -- lô vài chục byte.
	binary.BigEndian.PutUint32(encoded[crcAt:], crc32.Checksum(encoded[crcFrom:], crc32.MakeTable(crc32.Castagnoli)))

	request := kmsg.NewPtrProduceRequest()
	request.Acks, request.TimeoutMillis = -1, 10_000
	topic := kmsg.NewProduceRequestTopic()
	topic.Topic, topic.TopicID = s.topic, head.TopicID // Bản giao thức mới dùng ID, bản cũ dùng tên.
	partition := kmsg.NewProduceRequestTopicPartition()
	partition.Records = encoded
	topic.Partitions = append(topic.Partitions, partition)
	request.Topics = append(request.Topics, topic)
	response, err := request.RequestWith(t.Context(), kafka)
	require.NoError(t, err)
	require.Zero(t, response.Topics[0].Partitions[0].ErrorCode, "broker nhận lô hỏng")
}

// TestAnUnreadableRecordIsNeverNothingPending: bản ghi đang chờ không đọc được thì luồng đứng
// lại ở đó. Trang vẫn đếm phần chờ, không nói "đang gửi", và có cảnh báo như mọi kiểu hỏng.
func TestAnUnreadableRecordIsNeverNothingPending(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	delivered(t, s.publishFindings(t, 1), receiver)

	s.publishUnreadable(t)
	s.publishFindings(t, 2)
	s.waitForPending(t, 3)
	s.watched(t)
	require.NotNil(t, s.overview().GetOldestPendingAt(), "không đọc được giờ cũng không phải là không chờ gì")

	s.advance(t, clock, time.Minute)
	eventually(t, func() bool {
		got := s.overview()
		return got.GetState() == integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING &&
			got.GetLastErrorCode() == contract.CodeTopicUnreadable && got.GetDownSince() != nil
	}, "trang nói không đọc được hàng đợi")

	// Cảnh báo lên topic ở sau bốn bản đã ghi ở trên; đọc từ đó để không vấp lô hỏng.
	s.advance(t, clock, 15*time.Minute)
	eventually(t, func() bool { return len(s.systemAlertsFrom(t, unreachableRule, 4)) == 1 }, "cảnh báo hệ thống lên topic")
}

// senderLock trùng số của khoá tư vấn mà luồng gửi giữ (06.22 mục 6).
const senderLock = 0x45445253494d01

// overviewAt đọc trang Tích hợp qua một API chạy theo đồng hồ test, để tuổi của số liệu tính
// theo cùng giờ với luồng gửi.
func (s *sendLab) overviewAt(t *testing.T, clock *testClock) *integrationv1.SiemStatus {
	t.Helper()
	client := s.lab.client(t, mtls.APIGateway, func(o *integrationservice.ServerOptions) { o.Now = clock.now })
	out, err := client.GetOverview(t.Context(), &integrationv1.GetOverviewRequest{Actor: actor("read_only")})
	require.NoError(t, err)
	return out.GetSiem()
}

// TestASenderWaitingForTheSendLockIsReported: bản đang chạy không giành được khoá gửi thì
// không dòng tình trạng nào đổi. Trang không được trình số cũ như số mới, và cảnh báo vẫn
// lên topic dù không ai giữ được khoá để gửi.
func TestASenderWaitingForTheSendLockIsReported(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	s.stop()
	holder, err := s.admin.Conn(t.Context())
	require.NoError(t, err)
	_, err = holder.ExecContext(t.Context(), "SELECT pg_advisory_lock($1)", int64(senderLock))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = holder.ExecContext(context.Background(), "SELECT pg_advisory_unlock_all()") // Trả kết nối sạch về pool.
		_ = holder.Close()
	})
	s.metrics = prometheus.NewRegistry()
	s.startLoop(t, s.metrics, clock.use) // Bản này đứng chờ khoá.
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)

	clock.advance(3 * time.Minute)
	s.watched(t)
	require.True(t, s.overviewAt(t, clock).GetStale(), "không nhịp nào trong ba phút")
	clock.advance(time.Minute)
	eventually(t, func() bool { return s.overview().GetLastErrorCode() == contract.CodeSenderStalled }, "luồng gửi bị kẹt")
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING, s.overview().GetState())

	clock.advance(15 * time.Minute)
	s.waitForSystemAlerts(t, unreachableRule, 1)
}

// TestASenderHungOnTheDatabaseIsNotPresentedAsConnected: kết nối tới SIEM còn mở nhưng luồng
// gửi treo khi ghi vị trí. Trang không được nói "đang gửi" mãi, và sau 15 phút có cảnh báo.
func TestASenderHungOnTheDatabaseIsNotPresentedAsConnected(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	delivered(t, s.publishFindings(t, 1), receiver)

	// Khoá bảng dòng đã gửi: luồng ghi được lên kết nối nhưng không commit được.
	blocker, err := s.admin.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = blocker.Rollback() }) // Chạy trước khi luồng gửi được dừng.
	_, err = blocker.ExecContext(t.Context(), "LOCK TABLE siem_sent IN EXCLUSIVE MODE")
	require.NoError(t, err)
	s.publishFindings(t, 1)
	s.waitForPending(t, 1)

	clock.advance(3 * time.Minute)
	s.watched(t)
	clock.advance(time.Minute)
	eventually(t, func() bool {
		return s.overview().GetState() == integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING &&
			s.overview().GetLastErrorCode() == contract.CodeSenderStalled
	}, "trang không còn nói đang gửi")
	clock.advance(15 * time.Minute)
	s.waitForSystemAlerts(t, unreachableRule, 1)
}

// TestASendSessionThatKeepsFailingIsReported: kho từ chối một câu ghi của luồng gửi thì phiên bị bỏ rồi
// dựng lại mãi. Nhịp vẫn mới và không lần nối nào hỏng, nhưng cảnh báo không tới SIEM: phải thành "hỏng từ
// lúc nào" và một cảnh báo hệ thống.
func TestASendSessionThatKeepsFailingIsReported(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		revoke    string // Câu rút quyền của role runtime, làm một bước của mọi phiên hỏng.
		connected bool   // true: rút sau khi luồng đã nối và gửi được một dòng.
	}{
		{"hỏng lúc áp lần bật, chưa nối lần nào", "REVOKE INSERT ON siem_position FROM integration_service_runtime", false},
		{"hỏng lúc ghi vị trí, sau khi đã nối", "REVOKE INSERT ON siem_sent FROM integration_service_runtime", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			clock := newTestClock()
			s := newSendLab(t, clock.use)
			receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
			if !tt.connected {
				s.exec(t, tt.revoke)
			}
			s.enable(0, receiver.Port, 2)
			if tt.connected {
				s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
				delivered(t, s.publishFindings(t, 1), receiver)
				// Vòng theo dõi phải thấy dòng này đã ghi trước khi kho bắt đầu từ chối. Nếu chưa, lần đầu nó thấy vị
				// trí mới có thể là sau khi đồng hồ đã đẩy: nó tính là luồng vừa tiến, mốc kẹt tính lại từ giờ đó, và
				// bài không bao giờ đủ thời gian.
				eventually(t, func() bool { return s.overview().GetLastSentAt() != nil }, "ghi dòng đã gửi")
				s.watched(t)
				s.exec(t, tt.revoke)
			}
			s.publishFindings(t, 1)

			s.watched(t)
			// s.advance chờ luồng gửi ghi nhịp theo giờ mới. Đẩy đồng hồ trần thì trên máy chậm vòng theo dõi còn
			// thấy nhịp cũ và ghi nhận "nhịp đứng"; nhịp mới tới sau đó đổi loại trục trặc, mốc 30 giây tính lại
			// từ giờ đã đẩy, mà đồng hồ test không tự chạy nên không bao giờ đủ.
			s.advance(t, clock, 3*time.Minute) // Quá mốc kẹt 2 phút.
			s.watched(t)
			clock.advance(time.Minute) // Trục trặc liền 30 giây mới kết luận.
			eventually(t, func() bool { return s.overview().GetDownSince() != nil }, "ghi giờ bắt đầu hỏng")
			clock.advance(15 * time.Minute)
			s.waitForSystemAlerts(t, unreachableRule, 1)
		})
	}
}

// TestADroppedSendSessionNoLongerClaimsAConnection: phiên gửi bị bỏ vì kho thì không còn kết nối nào tới
// SIEM. Trang không được nói "đang gửi" trong lúc chờ phiên sau, kể cả khi lần đóng cuối là sạch.
func TestADroppedSendSessionNoLongerClaimsAConnection(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	delivered(t, s.publishFindings(t, 1), receiver)

	// Xếp hàng chờ sẵn khoá gửi: phiên bị bỏ nhả khoá là test giữ nó, nên không phiên nào chen vào sau.
	holder, err := s.admin.Conn(t.Context())
	require.NoError(t, err)
	granted := make(chan error, 1)
	go func() {
		_, err := holder.ExecContext(context.Background(), "SELECT pg_advisory_lock($1)", int64(senderLock))
		granted <- err
	}()
	t.Cleanup(func() {
		_, _ = holder.ExecContext(context.Background(), "SELECT pg_advisory_unlock_all()") // Trả kết nối sạch về pool.
		_ = holder.Close()
	})
	eventually(t, func() bool {
		var waiting int
		err := s.admin.QueryRowContext(t.Context(), "SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted").Scan(&waiting)
		return err == nil && waiting == 1
	}, "test đã xếp hàng chờ khoá gửi")

	s.exec(t, "REVOKE INSERT ON siem_sent FROM integration_service_runtime")
	s.publishFindings(t, 1) // Lô này ghi được lên kết nối rồi không commit được.
	select {
	case err := <-granted:
		require.NoError(t, err)
	case <-time.After(waitLimit):
		t.Fatal("phiên gửi không bị bỏ")
	}
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING, s.overview().GetState())
}

// TestTheAlertPublisherSurvivesARecreatedTopic: client ghi nhớ ID của topic. Topic alert bị tạo lại trong
// lúc service chạy thì cảnh báo sau đó vẫn phải lên được topic mới.
func TestTheAlertPublisherSurvivesARecreatedTopic(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, func(o *siem.LoopOptions) {
		// Client hỏi lại metadata sau mỗi giây, thay cho 5 phút mặc định khi chạy thật.
		o.Brokers = append(o.Brokers, kgo.MetadataMinAge(100*time.Millisecond), kgo.MetadataMaxAge(time.Second))
	})
	// Xếp thẳng vào hàng: bài này chỉ thử đoạn từ hàng chờ lên topic.
	const queue = "INSERT INTO alert_outbox (id, kind, connection, occurred_at) " +
		"VALUES (gen_random_uuid(), 'integration.siem_unreachable', 'siem', now())"
	s.exec(t, queue)
	s.waitForSystemAlerts(t, unreachableRule, 1) // Từ đây client ghi đã nhớ ID topic.

	rpk(t, "topic", "delete", s.topic)
	kafka.PurgeTopicsFromClient(s.topic) // Client gửi bản ghi của test cũng nhớ ID cũ.
	s.createTopic(t)
	time.Sleep(3 * time.Second) // Cho client ghi hỏi lại metadata; từ ngoài không có gì để quan sát.
	s.exec(t, queue)
	s.waitForSystemAlerts(t, unreachableRule, 1)
}

// TestLinesTheSIEMNeverConfirmsAgeIntoTheHighAlert: SIEM đọc hết nhưng không đóng theo, nên vị trí đã qua
// mọi bản mà chưa dòng nào được xác nhận. Chúng vẫn mất khi topic xoá, nên tuổi của chúng vẫn tính vào mốc
// 5 ngày.
func TestLinesTheSIEMNeverConfirmsAgeIntoTheHighAlert(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, func(o *siem.LoopOptions) { clock.use(o); o.CloseTimeout = 500 * time.Millisecond })
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.NeverClose)
	s.enable(0, receiver.Port, 2)
	delivered(t, s.publishFindings(t, 2), receiver)

	s.advance(t, clock, 6*24*time.Hour)
	s.waitForSystemAlerts(t, backlogRule, 1)
}

// queuedAlerts đếm dòng đang chờ trong alert_outbox. Chỉ để biết người đưa cảnh báo đã làm
// tới đâu (khi nào giết tiến trình, khi nào đếm trên topic); điều được khẳng định nằm trên topic.
func (s *sendLab) queuedAlerts(t *testing.T) int {
	t.Helper()
	var n int
	require.NoError(t, s.admin.QueryRowContext(context.Background(), "SELECT count(*) FROM alert_outbox").Scan(&n))
	return n
}

// exec chạy một câu quản trị trên database của test.
func (s *sendLab) exec(t *testing.T, statement string) {
	t.Helper()
	_, err := s.admin.ExecContext(context.Background(), statement)
	require.NoError(t, err)
}

// TestKillingTheServiceAroundThePublishKeepsExactlyOneAlert: giết Integration Service như
// `kill -9` giữa lần đổi tình trạng và lúc cảnh báo lên topic, hay giữa lúc topic nhận và lúc
// xoá dòng, thì không mất cảnh báo và không thành hai cảnh báo.
func TestKillingTheServiceAroundThePublishKeepsExactlyOneAlert(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		blocked string // Quyền rút của role runtime, để tiến trình dừng đúng chỗ cần giết.
		onTopic int    // Số bản tin cảnh báo tối thiểu đã lên topic lúc giết.
	}{
		{"trước khi lên topic", "SELECT", 0},
		{"sau khi topic nhận, trước khi xoá dòng", "DELETE", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := newSendLab(t, nil)
			s.downSIEM(t)
			since := s.overview().GetDownSince().AsTime()
			s.stop()
			s.exec(t, "REVOKE "+tt.blocked+" ON alert_outbox FROM integration_service_runtime")

			kill := s.startSenderAhead(t, 16*time.Minute)
			eventually(t, func() bool { return s.queuedAlerts(t) == 1 && len(s.systemAlerts(t, unreachableRule)) >= tt.onTopic },
				"cảnh báo đã xếp hàng")
			if tt.onTopic == 0 {
				require.Empty(t, s.systemAlerts(t, unreachableRule), "chưa kịp lên topic")
			}
			kill()
			s.exec(t, "GRANT "+tt.blocked+" ON alert_outbox TO integration_service_runtime")
			before := len(s.systemAlerts(t, unreachableRule))

			s.metrics = prometheus.NewRegistry()
			s.startLoop(t, s.metrics, func(o *siem.LoopOptions) {
				o.Now = func() time.Time { return time.Now().Add(16 * time.Minute) }
			})
			eventually(t, func() bool { return s.queuedAlerts(t) == 0 }, "hàng cảnh báo đã gửi hết")
			s.watched(t)

			got := s.systemAlerts(t, unreachableRule)
			require.Len(t, got, before+1, "bản chạy lại đưa đúng một lần nữa, rồi thôi")
			for _, m := range got {
				require.Equal(t, got[0], m, "mọi bản trên topic là cùng một lần xảy ra, Alert Management chỉ đếm một")
			}
			require.Equal(t, since, s.overview().GetDownSince().AsTime(), "khởi động lại không tính đợt hỏng từ đầu")
		})
	}
}
