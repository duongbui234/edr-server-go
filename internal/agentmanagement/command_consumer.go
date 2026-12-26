package agentmanagement

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

const (
	commandPollRecords    = 100              // Số bản ghi tối đa mỗi lần lấy.
	commandPollWait       = 15 * time.Second // Topic yên bao lâu thì quay lại vòng để ghi log đã gộp.
	commandPingWait       = 5 * time.Second  // Hạn hỏi broker sau mỗi lượt không có bản tin nào.
	commandAttemptTimeout = 30 * time.Second // Hạn một lần áp; kết nối treo cũng được tính là lỗi và thử lại.
)

// CommandConsumerOptions là cấu hình một consumer của đường lệnh (LLD 9.3 mục 6.4).
type CommandConsumerOptions struct {
	Brokers      []string         // Địa chỉ Redpanda, dạng "host:port".
	Topic        string           // Thường là agentcommandcontract.ResultTopic.
	Group        string           // Thường là agentcommandcontract.ResultGroup; tên cố định để khởi động lại đọc tiếp.
	Kafka        []kgo.Opt        // TLS và danh tính SCRAM của service.
	LeaveTimeout time.Duration    // Hạn báo offset và rời group lúc dừng, suy từ EDR_SHUTDOWN_TIMEOUT. 0 là cắt ngay.
	Now          func() time.Time // Đồng hồ Agent Management, ghi vào các mốc của lệnh.
	Log          *slog.Logger     // Log vận hành.
	Metrics      *CommandMetrics  // Số đo dùng chung của đường lệnh.
	// Quarantine đếm mục cách ly bị bỏ. Chỉ consumer agent.scan dùng; nil thì không đếm.
	Quarantine *QuarantineMetrics
	// Audit ghi kiểm toán tin gỡ Agent, và Uninstalls đếm chúng. Chỉ consumer agent.scan dùng; ở đó Audit bắt buộc, còn
	// Uninstalls nil thì không đếm.
	Audit      *audit.Recorder
	Uninstalls *UninstallMetrics
}

// CommandConsumer đọc một topic và đưa từng bản tin cho apply. Offset chỉ được
// báo sau khi apply xong, nên không bản tin nào mất; đọc lại thì apply phải ra
// cùng kết quả.
type CommandConsumer struct {
	opts    []kgo.Opt     // Cấu hình Kafka đã kiểm, dùng lại mỗi lần vào group.
	leave   time.Duration // Hạn rời group lúc dừng.
	log     *slog.Logger
	retries prometheus.Counter // Số lần chờ rồi thử lại của topic này.
	// apply xử lý một bản tin. Trả nil khi đã áp hoặc đã đếm và bỏ; trả lỗi khi
	// đáng thử lại. Lỗi vĩnh viễn phải được apply tự bỏ, nếu không nó giữ hàng mãi.
	apply func(context.Context, *kgo.Record) error
	// flush ghi log đã gộp; stopping là lần ghi cuối lúc service dừng.
	flush func(ctx context.Context, stopping bool)
	// failedAt: UnixNano của lần gần nhất không đọc được topic hoặc không áp được
	// bản tin, theo now; 0 khi chưa có. Topic không có gì mới thì không tính.
	failedAt atomic.Int64
	now      func() time.Time
	pollWait time.Duration // Hạn một lượt đọc; commandPollWait, bài thử rút ngắn.
}

// lastFailure trả lần gần nhất không đọc được topic hoặc không áp được bản tin; giờ 0
// khi chưa từng hỏng. CommandSweeper dùng nó để không coi lúc Redpanda dừng, hay lúc
// kết quả đang kẹt ở đây, là Agent im lặng.
func (c *CommandConsumer) lastFailure() time.Time {
	at := c.failedAt.Load()
	if at == 0 {
		return time.Time{}
	}
	return time.Unix(0, at)
}

// newCommandConsumer dựng vòng đọc, chưa kết nối.
//
// Tham số:
//   - opts:  địa chỉ, danh tính, hạn dừng, log và số đo.
//   - apply: việc của topic; xem CommandConsumer.apply.
//   - flush: ghi log đã gộp của apply.
//
// Trả lỗi khi thiếu broker, topic, group, đồng hồ hay số đo, hoặc tuỳ chọn Kafka
// mâu thuẫn, để cấu hình sai lộ ra lúc khởi động.
func newCommandConsumer(opts CommandConsumerOptions, apply func(context.Context, *kgo.Record) error, flush func(context.Context, bool)) (*CommandConsumer, error) {
	if len(opts.Brokers) == 0 || opts.Topic == "" || opts.Group == "" || opts.Now == nil || opts.Log == nil || opts.Metrics == nil {
		return nil, errors.New("cấu hình consumer lệnh thiếu broker, topic, group, đồng hồ, log hoặc số đo")
	}
	c := &CommandConsumer{
		leave: opts.LeaveTimeout, log: opts.Log, now: opts.Now, retries: opts.Metrics.retries.WithLabelValues(opts.Topic), apply: apply, flush: flush,
		pollWait: commandPollWait,
	}
	c.opts = append([]kgo.Opt{
		kgo.SeedBrokers(opts.Brokers...),
		kgo.ConsumeTopics(opts.Topic),
		kgo.ConsumerGroup(opts.Group), // Mỗi partition chỉ một bản của service xử lý.
		kgo.AutoCommitMarks(),         // Chỉ báo offset của bản tin đã commit xuống PostgreSQL.
		kgo.BlockRebalanceOnPoll(),    // Không giao lại partition khi đang áp dở một lượt.
		// Group chưa có offset, hoặc offset đã hết hạn giữ: đọc từ bản tin cũ
		// nhất còn lại. Đọc thừa vô hại, đọc thiếu là mất kết quả lệnh.
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	}, opts.Kafka...)
	if err := kgo.ValidateOpts(c.opts...); err != nil {
		return nil, fmt.Errorf("cấu hình consumer lệnh: %w", err)
	}
	return c, nil
}

// Run đọc topic tới khi ctx bị huỷ. Bản tin đang áp dở lúc đó không được báo
// offset, nên lần chạy sau đọc lại. Không đưa vào /readyz: tạo lệnh và mở phiên
// vẫn phải phục vụ khi việc đọc kết quả bị kẹt.
func (c *CommandConsumer) Run(ctx context.Context) {
	defer c.flush(ctx, true)
	for ctx.Err() == nil {
		if err := c.consume(ctx); err != nil && ctx.Err() == nil {
			c.failedAt.Store(c.now().UnixNano())
			c.log.WarnContext(ctx, "vào lại group đọc đường lệnh", "err", err)
		}
		_ = sleepContext(ctx, firstRetryBackoff) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}

// consume vào group một lần rồi đọc tới khi ctx bị huỷ hoặc phải vào lại group.
//
// Trả UNKNOWN_TOPIC_ID khi topic đã bị xoá rồi tạo lại, lỗi của franz-go khi
// không dựng được client, hoặc nil/ctx.Err() khi service dừng.
func (c *CommandConsumer) consume(ctx context.Context) error {
	// Đời của client tách khỏi ctx: service dừng thì client còn phải báo nốt
	// offset và rời group, trong hạn c.leave.
	life, cut := context.WithCancel(context.Background())
	defer cut()
	client, err := kgo.NewClient(append(slices.Clone(c.opts), kgo.WithContext(life))...)
	if err != nil {
		return fmt.Errorf("dựng client Kafka: %w", err)
	}
	defer func() {
		client.AllowRebalance() // Rời group cũng là một lần chia lại; không cho phép thì Close chờ mãi.
		// Close không có hạn: broker treo thì chỉ huỷ context của client mới làm
		// các yêu cầu đang chờ trả lỗi.
		timer := time.AfterFunc(c.leave, cut)
		defer timer.Stop()
		client.Close() // Báo offset đã đánh dấu rồi rời group.
	}()
	for {
		poll, cancel := context.WithTimeout(ctx, c.pollWait)
		fetches := client.PollRecords(poll, commandPollRecords)
		cancel()
		if ctx.Err() != nil {
			return nil
		}
		failed := false
		var recreated error // Khác nil khi phải vào lại group bằng client mới.
		for _, fetchErr := range fetches.Errors() {
			switch {
			case pollIdle(fetchErr):
				// Client dựng lúc broker không tới được cũng chỉ báo hết hạn chờ, nên
				// phải hỏi broker mới phân biệt được với topic không có gì mới.
				if err := c.ping(ctx, client); err != nil && ctx.Err() == nil {
					c.failedAt.Store(c.now().UnixNano())
					c.log.WarnContext(ctx, "không hỏi được Redpanda của đường lệnh", "err", err)
				}
			case errors.Is(fetchErr.Err, kerr.UnknownTopicID):
				// franz-go giữ ID cũ của topic suốt đời client và lỗi này lặp mãi.
				// Áp xong bản tin đã lấy rồi mới đi: topic cũ không còn để đọc lại.
				recreated = fmt.Errorf("topic %s bị tạo lại: %w", fetchErr.Topic, fetchErr.Err)
			default:
				failed = true
				c.failedAt.Store(c.now().UnixNano())
				c.log.WarnContext(ctx, "đọc topic của đường lệnh", "topic", fetchErr.Topic, "partition", fetchErr.Partition, "err", fetchErr.Err)
			}
		}
		for record := range fetches.RecordsAll() {
			if err := c.handle(ctx, record); err != nil {
				return err
			}
			client.MarkCommitRecords(record)
		}
		c.flush(ctx, false)
		if recreated != nil {
			return recreated
		}
		client.AllowRebalance() // Xong cả lượt: cho phép chia lại partition.
		if failed && fetches.NumRecords() == 0 {
			// Lỗi như thiếu quyền trả về ngay; nghỉ để không ghi log liên tục.
			_ = sleepContext(ctx, firstRetryBackoff) // ctx bị huỷ thì vòng sau trả về ngay.
		}
	}
}

// pollIdle cho biết err chỉ là hết hạn chờ của chính lượt đọc: franz-go trả nguyên
// lỗi của context, không kèm topic. Lỗi vào group (ErrGroupSession) cũng không kèm
// topic và có thể bọc một lần quá hạn kết nối, nhưng nghĩa là không đọc được.
func pollIdle(err kgo.FetchError) bool {
	var session *kgo.ErrGroupSession
	return err.Topic == "" && !errors.As(err.Err, &session) && errors.Is(err.Err, context.DeadlineExceeded)
}

// ping hỏi xem có broker nào trả lời không, tối đa commandPingWait. Trả lỗi của lần
// hỏi cuối khi không broker nào trả lời.
func (c *CommandConsumer) ping(ctx context.Context, client *kgo.Client) error {
	ctx, cancel := context.WithTimeout(ctx, commandPingWait)
	defer cancel()
	return client.Ping(ctx)
}

// handle áp một bản tin. Lỗi tạm thời của PostgreSQL thử lại không giới hạn,
// thưa dần từ 1 tới 30 giây: bỏ qua là lệnh đã quét xong lại hiện Không rõ kết
// quả (Đ8, ngoại lệ thứ bảy ở CODING_STANDARDS.md, "Thử lại có giới hạn"). Chỉ
// trả lỗi khi ctx bị huỷ; bên gọi khi đó không được đánh dấu offset.
func (c *CommandConsumer) handle(ctx context.Context, record *kgo.Record) error {
	for delay := firstRetryBackoff; ; delay = min(2*delay, maxRetryBackoff) {
		attempt, cancel := context.WithTimeout(ctx, commandAttemptTimeout)
		err := c.apply(attempt, record)
		cancel()
		switch {
		case err == nil:
			return nil
		case ctx.Err() != nil:
			return ctx.Err()
		}
		c.failedAt.Store(c.now().UnixNano())
		c.retries.Inc()
		c.log.WarnContext(ctx, "chưa ghi được bản tin của đường lệnh, sẽ thử lại", "topic", record.Topic,
			"partition", record.Partition, "offset", record.Offset, "retry_in", delay.String(), "err", err)
		if err := sleepContext(ctx, delay); err != nil {
			return err
		}
	}
}
