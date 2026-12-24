package dlq

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/sinkcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const (
	// rewindTimeout là hạn của cả lệnh rewind (kiểm group, đọc offset, ghi
	// mốc, kiểm toán start). Các bước đều là vài request nhỏ tới broker và
	// PostgreSQL; quá 30 giây là broker hay database có vấn đề, dừng để
	// người vận hành xem thay vì treo.
	rewindTimeout = 30 * time.Second
	// auditFinishTimeout là hạn riêng của dòng kiểm toán kết thúc của rewind
	// và replay, ghi cả khi ctx đã huỷ hay đã hết hạn của lệnh: dòng này cho
	// biết lệnh đã làm tới đâu, nên không bỏ chỉ vì lệnh bị ngắt; có hạn để
	// database treo không giữ lệnh mãi. Một INSERT nhỏ; 5 giây đủ.
	auditFinishTimeout = 5 * time.Second

	// Các giá trị của dòng kiểm toán (bảng audit_events, ADR 0009).
	rewindEventType  = "dlq_rewind"        // Loại sự kiện kiểm toán của lệnh rewind.
	rewindStart      = "dlq.rewind.start"  // Người vận hành bắt đầu lùi offset.
	rewindFinish     = "dlq.rewind.finish" // Kết quả lùi offset.
	rewindObjectType = "consumer_offset"   // Đối tượng: mốc của một group trên một partition.

	// reasonRewindRefused: lệnh dừng trước khi ghi mốc (group chưa rỗng,
	// toạ độ ngoài log còn giữ, mất khoá…); mốc trên broker chưa đổi.
	reasonRewindRefused = "REWIND_REFUSED"
	// reasonRewindUnconfirmed: đã gửi lệnh ghi mốc nhưng không nhận được xác
	// nhận; broker có thể đã ghi. Người vận hành phải xem mốc trên broker
	// trước khi mở lại consumer.
	reasonRewindUnconfirmed = "REWIND_COMMIT_UNCONFIRMED"
)

// rewindCommand chạy lệnh "edr-dlq rewind": lùi mốc của một consumer group
// về toạ độ bản ghi bị đích từ chối (Vector #24543, ticket 21), để pipeline
// đọc và xử lý lại bản ghi đó.
//
// Tham số:
//   - ctx:  huỷ thao tác; dòng kiểm toán kết thúc vẫn có hạn riêng.
//   - opts: broker, tuỳ chọn TLS/SCRAM của danh tính dlq-rewind, URL
//     database kiểm toán và người thực hiện, từ OptionsFromEnv.
//   - args: đối số sau "rewind": --group, --source topic:partition:offset
//     từ cảnh báo, --dry-run.
//   - out:  nơi in kế hoạch hoặc kết quả.
//
// Trả nil khi đã in kế hoạch (dry-run) hoặc đã ghi mốc và kiểm toán; lỗi khi
// cờ sai, group và topic không thuộc danh sách cho phép, không chứng minh
// được group rỗng và toạ độ còn giữ, lệnh rewind khác đang giữ khoá, hoặc
// ghi mốc hay kiểm toán lỗi.
func rewindCommand(ctx context.Context, opts Options, args []string, out io.Writer) (err error) {
	flags := flag.NewFlagSet("rewind", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	group := flags.String("group", "", "consumer group cần lùi")
	source := flags.String("source", "", "toạ độ topic:partition:offset từ cảnh báo")
	dryRun := flags.Bool("dry-run", false, "chỉ kiểm và in kế hoạch")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("rewind cần --group và --source topic:partition:offset")
	}
	// Cùng luật đọc toạ độ với show, nên chuỗi chép từ cảnh báo trỏ đúng một
	// bản ghi ở cả hai lệnh.
	at, err := ParseCoordinate(*source)
	if err != nil {
		return err
	}
	var topic string
	switch *group {
	case normcontract.ConsumerGroup:
		topic = rawcontract.Topic
	case normcontract.ScanConsumerGroup:
		// Group lịch sử chỉ được lùi đúng topic nguồn đã duyệt.
		topic = rawcontract.ScanTopic
	case sinkcontract.ConsumerGroup:
		topic = normcontract.Topic
	}
	if at.Topic != topic {
		return errors.New("group và topic nguồn không thuộc phạm vi lùi offset")
	}
	if len(opts.Brokers) == 0 {
		return fmt.Errorf("thiếu biến môi trường %s", EnvBrokers)
	}

	ctx, cancel := context.WithTimeout(ctx, rewindTimeout)
	defer cancel()
	client, err := newClient(opts.Brokers, opts.KafkaOptions...)
	if err != nil {
		return err
	}
	defer client.Close()

	if *dryRun {
		current, err := rewindPlan(ctx, client, opts, *group, at)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "plan group=%s source=%s from=%d to=%d\n", *group, at, current, at.Offset)
		return err
	}

	if opts.DatabaseURL == "" || opts.Actor == "" {
		return fmt.Errorf("rewind cần danh tính người thực hiện và %s", EnvDatabaseURL)
	}
	db, err := postgres.Open(ctx, opts.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	// requestID nối dòng start, dòng finish và metadata của mốc ghi trên
	// broker, để đối chiếu khi phản hồi commit bị mất.
	requestID := uuid.New()
	// Registry riêng: lệnh dòng lệnh không xuất số đo, chỉ cần recorder.
	recorder := audit.New(ServiceName, opts.Log, prometheus.NewRegistry())
	event := audit.Event{
		EventType:  rewindEventType,
		ActorType:  "operator",  // Người vận hành chạy lệnh, không phải service.
		ActorID:    opts.Actor,  // cli:<UID hiệu dụng>, quy ước lệnh quản trị.
		Action:     rewindStart, // Đổi thành rewindFinish ở dòng kết thúc.
		ObjectType: rewindObjectType,
		// Chỉ chứa group và toạ độ đã qua danh sách cho phép ở trên, không
		// chứa nội dung bản ghi.
		ObjectID:  *group + "/" + at.String(),
		Outcome:   "success", // Dòng start ghi khi bắt đầu; kết quả thật ở dòng finish.
		RequestID: requestID,
	}
	if err := recorder.Record(ctx, db, event); err != nil {
		return err // Không có bằng chứng start thì không lùi offset.
	}
	// reason là mã lý do ghi vào dòng finish; rỗng khi thành công. Đặt
	// trước từng bước để mọi đường return đều ghi đúng giai đoạn đã tới.
	reason := reasonRewindRefused
	var summary string
	defer func() {
		finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), auditFinishTimeout)
		defer finishCancel()
		event.Action = rewindFinish
		if reason != "" {
			event.Outcome, event.ReasonCode = "failure", reason
		}
		if auditErr := recorder.Record(finishCtx, db, event); auditErr != nil {
			err = errors.Join(err, fmt.Errorf("ghi kiểm toán kết thúc rewind request_id=%s: %w", requestID, auditErr))
		}
		// Chỉ in thành công khi cả coordinator và bộ ghi kiểm toán đã xác nhận.
		if err == nil {
			_, err = io.WriteString(out, summary)
		}
		// Sau dòng finish để lượt gửi này gồm cả nó; chạy cả khi lệnh lỗi.
		err = errors.Join(err, flushAfterCommand(ctx, opts, db, out))
	}()

	// Hai lệnh rewind dùng cùng database không thể cùng kiểm rồi ghi mốc
	// của một group. Giao dịch này chỉ giữ khoá; bằng chứng start đã ghi riêng.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var locked bool
	if err := tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended($1, 0))", ServiceName+"/rewind/"+*group).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return errors.New("đang có lệnh rewind khác cho group này")
	}

	current, err := rewindPlan(ctx, client, opts, *group, at)
	if err != nil {
		return err
	}
	// Nếu mất phản hồi thì broker có thể đã ghi. Để người vận hành xác minh
	// mốc trên broker trước khi mở consumer, không báo chắc chắn là chưa ghi.
	reason = reasonRewindUnconfirmed
	if err := commitRewind(ctx, client, *group, at, requestID.String()); err != nil {
		return fmt.Errorf("rewind request_id=%s: %w", requestID, err)
	}
	reason = ""
	summary = fmt.Sprintf("rewound request_id=%s group=%s source=%s from=%d to=%d\n", requestID, *group, at, current, at.Offset)
	return nil
}

// rewindPlan kiểm điều kiện lùi offset bằng danh tính dlq-rewind: group
// classic rỗng, mốc đã commit thực sự ở sau at, và bản ghi tại at còn trong
// log (đọc thẳng partition, không vào group).
//
// Tham số:
//   - ctx:    hạn của các request.
//   - client: client Kafka của danh tính dlq-rewind.
//   - opts:   broker và tuỳ chọn kết nối, để readRange mở client đọc riêng.
//   - group:  consumer group cần lùi (đã qua danh sách cho phép).
//   - at:     toạ độ bản ghi cần xử lý lại.
//
// Trả mốc đang commit của group trên partition đó; lỗi khi group chưa rỗng,
// chưa có mốc, mốc không ở sau at, toạ độ ngoài log còn giữ hoặc broker lỗi.
func rewindPlan(ctx context.Context, client *kgo.Client, opts Options, group string, at Coordinate) (int64, error) {
	describe := kmsg.NewPtrDescribeGroupsRequest()
	describe.Groups = []string{group}
	groups, err := describe.RequestWith(ctx, client)
	if err != nil {
		return 0, err
	}
	if len(groups.Groups) != 1 || groups.Groups[0].Group != group {
		return 0, errors.New("không xác định được trạng thái group")
	}
	g := groups.Groups[0]
	if err := kerr.ErrorForCode(g.ErrorCode); err != nil {
		return 0, fmt.Errorf("kiểm group: %w", err)
	}
	if g.State != "Empty" || len(g.Members) != 0 {
		return 0, errors.New("group chưa rỗng hoặc chưa có lịch sử")
	}

	fetch := kmsg.NewPtrOffsetFetchRequest()
	fetch.Group = group
	// Đòi broker trả mốc đã ổn định: còn giao dịch commit đang dở thì broker
	// trả lỗi tạm thời thay vì mốc cũ, nên kế hoạch không dựa trên mốc sắp
	// bị ghi đè.
	fetch.RequireStable = true
	fetch.Topics = []kmsg.OffsetFetchRequestTopic{{Topic: at.Topic, Partitions: []int32{at.Partition}}}
	offsets, err := fetch.RequestWith(ctx, client)
	if err != nil {
		return 0, err
	}
	if err := kerr.ErrorForCode(offsets.ErrorCode); err != nil {
		return 0, fmt.Errorf("đọc lịch sử offset: %w", err)
	}
	if len(offsets.Topics) != 1 || offsets.Topics[0].Topic != at.Topic || len(offsets.Topics[0].Partitions) != 1 {
		return 0, errors.New("không xác định được lịch sử offset")
	}
	p := offsets.Topics[0].Partitions[0]
	if p.Partition != at.Partition || p.Offset < 0 {
		return 0, errors.New("partition chưa có mốc đã commit")
	}
	if err := kerr.ErrorForCode(p.ErrorCode); err != nil {
		return 0, fmt.Errorf("đọc offset partition: %w", err)
	}
	if p.Offset <= at.Offset {
		return 0, errors.New("chỉ được lùi về trước mốc đã commit")
	}
	ranges, err := partitionRanges(ctx, client, at.Topic)
	if err != nil {
		return 0, err
	}
	bounds, ok := ranges[at.Partition]
	if !ok || at.Offset < bounds.start || at.Offset >= bounds.end || p.Offset > bounds.end {
		return 0, fmt.Errorf("toạ độ hoặc mốc đã commit ngoài log còn giữ tại %s", at)
	}
	// Có thể có lỗ trong log. Chỉ đọc chính xác offset đã chọn, không dùng
	// nội dung bản ghi và không in bản ghi ra ngoài.
	err = readRange(ctx, opts, at.Topic, at.Partition, at.Offset, at.Offset, func(_ *kgo.Record) error { return nil })
	return p.Offset, err
}

// commitRewind dùng coordinator của group để ghi mốc của đúng một partition
// tại at.
//
// Tham số:
//   - ctx:       hạn của request.
//   - client:    client Kafka của danh tính dlq-rewind.
//   - group:     consumer group cần lùi.
//   - at:        toạ độ mốc mới (bản ghi đầu tiên được đọc lại).
//   - requestID: ID kiểm toán, ghi vào metadata của mốc để đối chiếu khi
//     phản hồi bị mất.
//
// Trả nil khi broker xác nhận; lỗi khi broker lỗi, phản hồi thiếu hay lệch
// toạ độ.
func commitRewind(ctx context.Context, client *kgo.Client, group string, at Coordinate, requestID string) error {
	request := kmsg.NewPtrOffsetCommitRequest()
	request.Group = group
	// Generation -1: commit ngoài phiên của group. Redpanda chỉ nhận khi
	// group không có thành viên, kể cả khi consumer gia nhập sau bước
	// DescribeGroups, nên không ghi đè mốc của consumer đang chạy.
	request.Generation = -1
	request.Topics = []kmsg.OffsetCommitRequestTopic{{Topic: at.Topic, Partitions: []kmsg.OffsetCommitRequestTopicPartition{{
		Partition: at.Partition,
		Offset:    at.Offset,
		// -1: không gắn leader epoch. Mốc lùi không đến từ một lần fetch
		// có epoch; gắn epoch đoán thì broker có thể từ chối hoặc consumer
		// cắt log sai khi kiểm truncation.
		LeaderEpoch: -1,
		Metadata:    &requestID,
	}}}}
	response, err := request.RequestWith(ctx, client)
	if err != nil {
		return err
	}
	if len(response.Topics) != 1 || response.Topics[0].Topic != at.Topic ||
		len(response.Topics[0].Partitions) != 1 || response.Topics[0].Partitions[0].Partition != at.Partition {
		return errors.New("phản hồi commit offset thiếu hoặc lệch toạ độ")
	}
	return kerr.ErrorForCode(response.Topics[0].Partitions[0].ErrorCode)
}
