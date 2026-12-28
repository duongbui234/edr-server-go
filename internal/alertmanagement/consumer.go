package alertmanagement

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// Group là consumer group của dịch vụ. Tên cố định, nên khởi động lại vẫn đọc
// tiếp; ACL của Redpanda chỉ cho tài khoản alert-management dùng đúng tên này.
const Group = "edr-alert-management-v1"

const (
	pollRecords     = 64               // Số bản ghi tối đa mỗi lần lấy.
	firstRetryDelay = time.Second      // Lần chờ đầu khi PostgreSQL lỗi, sau đó nhân đôi.
	maxRetryDelay   = 30 * time.Second // Trần của mỗi lần chờ, để kho vừa sống lại không bị dồn yêu cầu.
	attemptTimeout  = 30 * time.Second // Hạn của một lần ghi. Kết nối bị treo mà không báo lỗi cũng được tính là lỗi và thử lại.
	stalledAfter    = time.Minute      // Kẹt lâu hơn mức này thì /readyz báo chưa sẵn sàng.
	rejoinDelay     = time.Second      // Nghỉ trước khi vào lại group, để hai bản tranh nhau không quay vòng liên tục.
	leaveTimeout    = 3 * time.Second  // Hạn báo offset và rời group lúc dừng. Phải nằm gọn trong EDR_SHUTDOWN_TIMEOUT (mặc định 15 giây).
	checkInterval   = 30 * time.Second // Topic yên bao lâu thì so lại vị trí đọc với PostgreSQL một lần.
)

// Hai việc có thể bị kẹt vì PostgreSQL, dùng làm khoá của Consumer.busy.
const (
	taskPosition = "đọc vị trí"
	taskRecord   = "ghi bản ghi"
)

// ConsumerOptions là cấu hình của vòng đọc topic alert.
type ConsumerOptions struct {
	Brokers []string              // Địa chỉ Redpanda, dạng "host:port".
	Topic   string                // Thường là alertcontract.Topic. Test dùng topic riêng cho mỗi ca.
	Group   string                // Thường là Group.
	Kafka   []kgo.Opt             // TLS và danh tính SCRAM của dịch vụ.
	Check   time.Duration         // Topic yên bao lâu thì so lại vị trí đọc với PostgreSQL. 0: checkInterval.
	Now     func() time.Time      // Đồng hồ của tiến trình, time.Now khi chạy thật.
	Log     *slog.Logger          // Log vận hành. Không bao giờ nhận nội dung bản ghi.
	Metrics prometheus.Registerer // Nơi đăng ký số đo của việc nhận bản tin.
}

// Consumer đọc topic alert và ghi từng bản ghi xuống Store (06.19 mục 3). Nó giữ
// hai cam kết: không bản tin nào bị bỏ mà không ai biết, và không ghi đè vị trí
// đọc khi kho vừa được khôi phục.
type Consumer struct {
	store   *Store
	topic   string        // Topic đang đọc.
	opts    []kgo.Opt     // Cấu hình Kafka đã kiểm, dùng lại mỗi lần vào group.
	check   time.Duration // Khoảng giữa hai lần so vị trí khi topic yên.
	now     func() time.Time
	log     *slog.Logger
	metrics *intakeMetrics

	// mu bảo vệ ba map dưới đây. franz-go gọi startOffsets từ goroutine quản lý
	// group, còn vòng đọc và /readyz chạy ở goroutine khác.
	mu sync.Mutex
	// held: partition → vị trí trong PostgreSQL mà tiến trình này biết. Đây là
	// giá trị so sánh ở bước ghi vị trí.
	held map[int32]int64
	// expected: partition → offset nhỏ nhất chưa xử lý, để phát hiện bản ghi đã
	// bị topic xoá trước khi đọc. 0 khi không kết luận được: kho mới chưa biết
	// trước đó đã đọc tới đâu.
	expected map[int32]int64
	// busy: việc đang làm → giờ bắt đầu lần thử đầu tiên. Dùng cho /readyz.
	busy map[string]time.Time
}

// NewConsumer dựng vòng đọc, chưa kết nối.
//
// Tham số:
//   - store: nơi ghi bản tin.
//   - opts:  địa chỉ, danh tính, đồng hồ, log và metric.
//
// Trả lỗi khi thiếu broker, topic, group hoặc tuỳ chọn Kafka mâu thuẫn, để cấu
// hình sai lộ ra lúc khởi động thay vì trong vòng đọc.
func NewConsumer(store *Store, opts ConsumerOptions) (*Consumer, error) {
	if len(opts.Brokers) == 0 || opts.Topic == "" || opts.Group == "" {
		return nil, errors.New("cấu hình đọc cảnh báo thiếu broker, topic hoặc group")
	}
	c := &Consumer{
		store:    store,
		topic:    opts.Topic,
		check:    cmp.Or(opts.Check, checkInterval),
		now:      opts.Now,
		log:      opts.Log,
		held:     map[int32]int64{},
		expected: map[int32]int64{},
		busy:     map[string]time.Time{},
	}
	c.opts = append([]kgo.Opt{
		kgo.SeedBrokers(opts.Brokers...),
		kgo.ConsumeTopics(opts.Topic),
		kgo.ConsumerGroup(opts.Group), // Mỗi partition chỉ một bản xử lý tại một thời điểm.
		kgo.AutoCommitMarks(),         // Chỉ báo offset của bản ghi đã commit xuống PostgreSQL.
		// Không thu hay giao lại partition khi đang xử lý dở một lượt bản ghi. Thiếu
		// dòng này thì phần còn lại của lượt cũ có thể được ghi bằng vị trí vừa đọc
		// cho lần giao mới, và vị trí trong kho nhảy qua các bản ghi chưa đọc.
		kgo.BlockRebalanceOnPoll(),
		// Broker mất dữ liệu ở đoạn không xác định được thì đọc lại từ bản ghi cũ
		// nhất. Mặc định của franz-go chỉ lùi một phút trước bản ghi vừa đọc, có thể
		// bỏ sót; đọc lại thừa thì vô hại nhờ sổ bản tin.
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.AdjustFetchOffsetsFn(c.startOffsets), // Chọn vị trí thấp hơn giữa Redpanda và PostgreSQL.
	}, opts.Kafka...)
	if err := kgo.ValidateOpts(c.opts...); err != nil {
		return nil, fmt.Errorf("cấu hình đọc cảnh báo: %w", err)
	}
	c.metrics = newIntakeMetrics(opts.Metrics)
	return c, nil
}

// Run đọc topic tới khi ctx bị huỷ. Bản ghi đang ghi dở lúc đó bị huỷ giao dịch
// và không được báo offset, nên lần chạy sau đọc lại.
//
// Mỗi vòng lặp là một lần vào group. Rời group rồi vào lại là cách duy nhất để
// buộc chọn lại vị trí bắt đầu khi vị trí trong kho đã bị đổi ở nơi khác.
func (c *Consumer) Run(ctx context.Context) {
	for ctx.Err() == nil {
		err := c.consume(ctx)
		if errors.Is(err, ErrPositionMoved) {
			c.metrics.moved.Inc()
		}
		if err != nil && ctx.Err() == nil {
			c.log.WarnContext(ctx, "vào lại group đọc cảnh báo", "err", err)
		}
		_ = wait(ctx, rejoinDelay) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}

// Check báo lỗi khi một việc với PostgreSQL đã kẹt quá stalledAfter, dùng cho
// /readyz (06.19 mục 3.5). Kiểm này bắt được cả lỗi mà ping không thấy, ví dụ
// thiếu quyền trên một bảng.
func (c *Consumer) Check(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for task, since := range c.busy {
		if waited := c.now().Sub(since); waited > stalledAfter {
			return fmt.Errorf("chưa %s được trong %v", task, waited.Round(time.Second))
		}
	}
	return nil
}

// consume vào group một lần rồi đọc tới khi ctx bị huỷ hoặc phải vào lại group.
//
// Trả ErrPositionMoved khi vị trí trong kho bị đổi ở nơi khác, UNKNOWN_TOPIC_ID
// khi topic đã bị xoá rồi tạo lại, lỗi của franz-go khi không dựng được client,
// hoặc nil khi ctx bị huỷ.
func (c *Consumer) consume(ctx context.Context) error {
	// Bỏ vị trí của lần vào group trước. Partition nào được giao lại thì
	// startOffsets đọc lại từ kho; partition đã sang bản khác thì không so nữa.
	c.mu.Lock()
	clear(c.held)
	clear(c.expected)
	c.mu.Unlock()
	// Đời của client tách khỏi ctx: dịch vụ dừng thì client còn phải báo nốt
	// offset và rời group. closeClient quyết định khi nào cắt.
	life, cut := context.WithCancel(context.Background())
	defer cut()
	client, err := kgo.NewClient(append(slices.Clone(c.opts), kgo.WithContext(life))...)
	if err != nil {
		return fmt.Errorf("dựng client Kafka: %w", err)
	}
	defer closeClient(client, cut)
	for {
		poll, cancel := context.WithTimeout(ctx, c.check)
		fetches := client.PollRecords(poll, pollRecords)
		cancel()
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(fetches.Err0(), context.DeadlineExceeded) { // Hết hạn chờ mà topic không có gì mới.
			if err := c.checkPositions(ctx); err != nil {
				return err
			}
			client.AllowRebalance()
			continue
		}
		failed := false
		var recreated error // Khác nil khi phải vào lại group vì topic đã bị tạo lại.
		for _, fetchErr := range fetches.Errors() {
			failed = true
			if errors.Is(fetchErr.Err, kerr.UnknownTopicID) {
				// Topic đã bị xoá rồi tạo lại cùng tên. franz-go giữ ID cũ suốt đời
				// client và lỗi này lặp mãi, nên phải vào lại group bằng client mới.
				// Ghi xong bản ghi đã lấy rồi mới đi: topic cũ không còn để đọc lại.
				recreated = fmt.Errorf("topic %s bị tạo lại: %w", fetchErr.Topic, fetchErr.Err)
				continue
			}
			c.log.WarnContext(ctx, "đọc topic cảnh báo", "topic", fetchErr.Topic, "partition", fetchErr.Partition, "err", fetchErr.Err)
		}
		for record := range fetches.RecordsAll() {
			if err := c.handle(ctx, record); err != nil {
				return err
			}
			client.MarkCommitRecords(record)
		}
		if recreated != nil {
			return recreated
		}
		client.AllowRebalance() // Xong cả lượt: cho phép chia lại partition trước lần đọc kế tiếp.
		if failed && fetches.NumRecords() == 0 {
			// Lỗi như thiếu quyền trả về ngay lập tức; nghỉ để không ghi log liên tục.
			_ = wait(ctx, firstRetryDelay) // ctx bị huỷ thì PollRecords ở vòng sau trả về ngay.
		}
	}
}

// checkPositions so vị trí đang giữ với PostgreSQL khi topic yên. Bước ghi vị trí
// chỉ phát hiện kho vừa được khôi phục khi có bản ghi mới; topic yên cả đêm thì
// các cảnh báo bị lùi mất sẽ thiếu cả đêm mà không ai biết (06.19 mục 3.4).
//
// Trả ErrPositionMoved khi kho lùi, hoặc ctx.Err() khi dịch vụ dừng. Không đọc
// được kho thì thử lại như khi ghi bản ghi, nên kẹt quá một phút là /readyz báo.
func (c *Consumer) checkPositions(ctx context.Context) error {
	c.mu.Lock()
	held := maps.Clone(c.held)
	c.mu.Unlock()
	for partition, want := range held {
		stored, err := c.readPosition(ctx, c.topic, partition)
		switch {
		case err != nil:
			return err
		case stored < want:
			return ErrPositionMoved
		case stored > want:
			// Bản khác đã đọc tiếp: partition này không còn là của tiến trình. Quên nó
			// đi, nếu không mỗi lần so lại thấy lệch và hai bản thay nhau vào lại
			// group mãi. Lỡ vẫn còn giữ thì bản ghi kế tiếp báo ErrPositionMoved.
			c.mu.Lock()
			delete(c.held, partition)
			c.mu.Unlock()
		}
	}
	return nil
}

// readPosition đọc vị trí đã lưu của một partition, thử lại tới khi đọc được.
// Chỉ trả lỗi khi ctx bị huỷ.
func (c *Consumer) readPosition(ctx context.Context, topic string, partition int32) (int64, error) {
	var stored int64
	err := c.retry(ctx, taskPosition, func(ctx context.Context) error {
		var err error
		stored, err = c.store.StoredPosition(ctx, topic, partition)
		return err
	})
	return stored, err
}

// closeClient báo nốt offset đã đánh dấu, rời group rồi đóng client, trong
// leaveTimeout.
//
// Tham số:
//   - client: client của lần vào group này.
//   - cut:    huỷ context của client. Close tự nó không có hạn: broker treo thì nó
//     chờ mãi, và chỉ huỷ context này mới làm các yêu cầu đang chờ trả lỗi ngay.
//
// Không rời được thì group tự loại bản này khi hết session timeout, và offset
// chưa báo được đọc lại từ vị trí trong PostgreSQL.
func closeClient(client *kgo.Client, cut context.CancelFunc) {
	client.AllowRebalance() // Rời group cũng là một lần chia lại; không cho phép thì Close chờ mãi.
	timer := time.AfterFunc(leaveTimeout, cut)
	defer timer.Stop()
	client.Close()
}

// startOffsets chọn vị trí bắt đầu cho các partition vừa được giao (06.19 mục
// 3.4). franz-go gọi hàm này sau khi đọc offset của group và trước khi lấy bản
// ghi đầu tiên.
//
// Tham số:
//   - ctx:     bị huỷ khi group chia lại partition hoặc client đóng.
//   - offsets: offset mà Redpanda nhớ cho group, theo topic và partition.
//
// Hàm thử lại tới khi đọc được PostgreSQL; heartbeat của group vẫn chạy nên
// partition không bị thu trong lúc chờ. Chỉ trả lỗi khi ctx bị huỷ.
func (c *Consumer) startOffsets(ctx context.Context, offsets map[string]map[int32]kgo.Offset) (map[string]map[int32]kgo.Offset, error) {
	for topic, partitions := range offsets {
		for partition, committed := range partitions {
			stored, err := c.readPosition(ctx, topic, partition)
			if err != nil {
				return nil, err
			}
			group := committed.EpochOffset().Offset // Âm khi group chưa từng báo offset.
			start := chooseStart(group, stored)
			switch start {
			case fromBeginning:
				partitions[partition] = kgo.NewOffset().AtStart()
			case group:
				// Giữ nguyên offset của Redpanda, kể cả epoch, để franz-go phát hiện
				// được broker mất dữ liệu.
			default:
				// Xoá epoch vì nó thuộc về offset của group, không thuộc vị trí này.
				partitions[partition] = kgo.NewOffset().At(start).WithEpoch(-1)
			}
			c.mu.Lock()
			c.held[partition], c.expected[partition] = stored, stored
			c.mu.Unlock()
			c.log.InfoContext(ctx, "nhận partition của topic cảnh báo", "topic", topic, "partition", partition,
				"group_offset", group, "stored_offset", stored, "start_offset", start)
		}
	}
	return offsets, nil
}

// fromBeginning là giá trị chooseStart trả khi phải đọc từ đầu topic.
const fromBeginning = -1

// chooseStart chọn vị trí bắt đầu theo bảng ở 06.19 mục 3.4: lấy số thấp hơn,
// thiếu một bên thì đọc từ đầu topic. Đọc lại luôn vô hại nhờ sổ bản tin, nên
// chọn thấp chỉ tốn thời gian, còn chọn cao là mất cảnh báo.
//
// Tham số:
//   - group:  offset Redpanda nhớ cho group, âm khi không có.
//   - stored: vị trí trong PostgreSQL, 0 khi chưa đọc gì.
//
// Trả vị trí bắt đầu, hoặc fromBeginning.
func chooseStart(group, stored int64) int64 {
	if stored == 0 || group < 0 {
		return fromBeginning
	}
	return min(group, stored)
}

// handle xử lý trọn một bản ghi: giải mã, ghi vào hồ sơ hoặc alert_reject, dời
// vị trí đọc. Chỉ trả về khi bản ghi đã commit, hoặc khi không được ghi nữa.
//
// Trả ErrPositionMoved khi phải vào lại group, hoặc ctx.Err() khi dịch vụ dừng.
// Không có trường hợp nào bản ghi bị bỏ mà hàm trả nil.
func (c *Consumer) handle(ctx context.Context, record *kgo.Record) error {
	// BrokerTime đi theo dòng khớp quy tắc email sang bên gửi, để đo độ trễ từ topic tới hộp thư.
	at := Position{Topic: record.Topic, Partition: record.Partition, Offset: record.Offset, Held: c.position(ctx, record),
		BrokerTime: record.Timestamp}
	m, err := alertcontract.Decode(record)
	code := "" // Khác rỗng nghĩa là bản ghi phải vào alert_reject.
	if err != nil {
		bad, ok := errors.AsType[*alertcontract.RecordError](err)
		if !ok {
			// Hợp đồng nói mọi lỗi của Decode là RecordError. Nếu có ngày sai thì
			// dừng và báo, không đoán.
			return fmt.Errorf("giải mã bản ghi: %w", err)
		}
		code = bad.Code
		c.log.ErrorContext(ctx, "bản ghi cảnh báo hỏng, chuyển vào alert_reject", "error_code", code,
			"topic", at.Topic, "partition", at.Partition, "offset", at.Offset, "err", bad.Err)
	}

	var result Result
	err = c.retry(ctx, taskRecord, func(ctx context.Context) error {
		if code == "" {
			var err error
			if result, err = c.store.Apply(ctx, at, m); err == nil || !isPermanent(err) {
				return err
			}
			// Bản tin đúng khuôn nhưng PostgreSQL không nhận dữ liệu. Các lần thử
			// sau đi thẳng vào nhánh lưu bản ghi hỏng.
			code = CodeDatabaseRejected
			c.logDatabaseReject(ctx, at, err)
		}
		result = Rejected
		return c.store.Reject(ctx, at, record, code)
	})
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.held[record.Partition] = record.Offset + 1
	// max: đang đọc lại phần đã xử lý thì offset nhỏ nhất chưa xử lý giữ nguyên.
	c.expected[record.Partition] = max(c.expected[record.Partition], record.Offset+1)
	c.mu.Unlock()
	c.metrics.observe(result, record.Timestamp, c.now())
	return nil
}

// logDatabaseReject ghi lý do PostgreSQL từ chối một bản tin. Chỉ ghi mã, bảng
// và tên ràng buộc: thông điệp gốc của PostgreSQL có thể kèm giá trị trong bản
// tin, là dữ liệu kẻ tấn công kiểm soát được.
func (c *Consumer) logDatabaseReject(ctx context.Context, at Position, err error) {
	var sqlstate, table, constraint string
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		sqlstate, table, constraint = pg.Code, pg.TableName, pg.ConstraintName
	}
	c.log.ErrorContext(ctx, "PostgreSQL từ chối bản tin cảnh báo, chuyển vào alert_reject", "error_code", CodeDatabaseRejected,
		"topic", at.Topic, "partition", at.Partition, "offset", at.Offset,
		"sqlstate", sqlstate, "table", table, "constraint", constraint)
}

// position trả vị trí tiến trình đang giữ cho partition của record. Nó còn kiểm
// xem topic có xoá mất đoạn nào trước record không. Phải kiểm ở mọi bản ghi: khi
// PostgreSQL dừng lâu hơn hạn lưu của topic, franz-go tự nhảy tới bản ghi cũ nhất
// còn lại mà không báo lỗi.
func (c *Consumer) position(ctx context.Context, record *kgo.Record) int64 {
	c.mu.Lock()
	held, known := c.held[record.Partition]
	expected := c.expected[record.Partition]
	c.mu.Unlock()
	if expected > 0 && record.Offset > expected {
		c.metrics.gaps.Inc()
		c.log.ErrorContext(ctx, "mất cảnh báo: topic đã xoá bản ghi theo hạn trước khi được đọc",
			"topic", record.Topic, "partition", record.Partition, "from_offset", expected, "to_offset", record.Offset-1)
	}
	if !known {
		return -1 // Không khớp giá trị nào trong kho, nên bước ghi vị trí báo ErrPositionMoved và consumer vào lại group.
	}
	return held
}

// retry chạy do tới khi thành công, chờ 1, 2, 4… tới 30 giây giữa các lần. Không
// giới hạn số lần: lỗi tới được đây làm hỏng mọi bản ghi như nhau, nên bỏ qua một
// bản ghi là bỏ hết cảnh báo trong lúc PostgreSQL dừng (ngoại lệ đã chốt ở
// CODING_STANDARDS.md, 06.19 mục 3.5).
//
// Tham số:
//   - ctx:  huỷ thì dừng chờ và trả ctx.Err().
//   - task: taskPosition hoặc taskRecord, để /readyz và log nói đúng việc đang kẹt.
//   - do:   một lần thử, nhận context có hạn attemptTimeout.
//
// Trả nil khi thành công, ErrPositionMoved khi do trả lỗi đó, hoặc ctx.Err().
func (c *Consumer) retry(ctx context.Context, task string, do func(context.Context) error) error {
	c.mu.Lock()
	c.busy[task] = c.now()
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.busy, task)
		c.mu.Unlock()
	}()
	for delay := firstRetryDelay; ; delay = min(2*delay, maxRetryDelay) {
		attempt, cancel := context.WithTimeout(ctx, attemptTimeout)
		err := do(attempt)
		cancel()
		if err == nil || errors.Is(err, ErrPositionMoved) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c.metrics.retries.Inc()
		c.log.WarnContext(ctx, "PostgreSQL lỗi, sẽ thử lại", "task", task, "retry_in", delay.String(), "err", err)
		if err := wait(ctx, delay); err != nil {
			return err
		}
	}
}

// wait chờ d hoặc tới khi ctx bị huỷ. Trả nil khi chờ đủ, ctx.Err() khi bị huỷ.
func wait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
