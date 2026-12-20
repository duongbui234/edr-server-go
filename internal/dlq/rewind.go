package dlq

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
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

// rewindCommand nhận args sau "rewind", dùng broker, danh tính và database
// trong opts. In kế hoạch hoặc kết quả vào out. Cờ sai, không chứng minh được
// toạ độ còn giữ/group rỗng, hoặc lỗi ghi offset/kiểm toán đều trả lỗi.
// ctx huỷ thao tác, nhưng vẫn cho lần ghi kiểm toán cuối một hạn riêng.
func rewindCommand(ctx context.Context, opts Options, args []string, out io.Writer) (err error) {
	flags := flag.NewFlagSet("rewind", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	group := flags.String("group", "", "consumer group cần lùi")
	source := flags.String("source", "", "toạ độ topic:partition:offset từ cảnh báo")
	dryRun := flags.Bool("dry-run", false, "chỉ kiểm và in kế hoạch")
	if err := flags.Parse(args); err != nil {
		return err
	}
	parts := strings.Split(*source, ":")
	if flags.NArg() != 0 || len(parts) != 3 {
		return errors.New("rewind cần --group và --source topic:partition:offset")
	}
	at, err := sourceCoordinate(map[string]string{
		normcontract.HeaderSourceTopic: parts[0], normcontract.HeaderSourcePartition: parts[1], normcontract.HeaderSourceOffset: parts[2],
	})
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

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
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

	requestID := uuid.New()
	recorder := audit.New(ServiceName, opts.Log, prometheus.NewRegistry())
	// ObjectID chỉ chứa group và toạ độ đã qua danh sách cho phép.
	event := audit.Event{EventType: "dlq_rewind", ActorType: "operator", ActorID: opts.Actor,
		Action: "dlq.rewind.start", ObjectType: "consumer_offset", ObjectID: *group + "/" + at.String(),
		Outcome: "success", RequestID: requestID}
	if err := recorder.Record(ctx, db, event); err != nil {
		return err
	}
	reason := "REWIND_REFUSED"
	var summary string
	defer func() {
		finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer finishCancel()
		event.Action = "dlq.rewind.finish"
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
	reason = "REWIND_COMMIT_UNCONFIRMED"
	if err := commitRewind(ctx, client, *group, at, requestID.String()); err != nil {
		return fmt.Errorf("rewind request_id=%s: %w", requestID, err)
	}
	reason = ""
	summary = fmt.Sprintf("rewound request_id=%s group=%s source=%s from=%d to=%d\n", requestID, *group, at, current, at.Offset)
	return nil
}

// rewindPlan dùng danh tính lùi offset để kiểm group và đọc thẳng partition. Kiểm group
// classic rỗng, mốc đã commit thực sự ở sau at và bản ghi tại at tồn tại.
// Trả mốc cũ, hoặc lỗi khi broker không chứng minh được các điều kiện.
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

// commitRewind dùng coordinator của group để ghi đúng một partition tại at.
// Generation -1 chỉ được Redpanda chấp nhận khi group không có thành viên,
// kể cả khi consumer gia nhập sau bước DescribeGroups. Metadata lưu ID kiểm
// toán để đối chiếu khi phản hồi mất. Lỗi broker hoặc phản hồi thiếu trả lỗi.
func commitRewind(ctx context.Context, client *kgo.Client, group string, at Coordinate, requestID string) error {
	request := kmsg.NewPtrOffsetCommitRequest()
	request.Group = group
	request.Generation = -1
	request.Topics = []kmsg.OffsetCommitRequestTopic{{Topic: at.Topic, Partitions: []kmsg.OffsetCommitRequestTopicPartition{{
		Partition: at.Partition, Offset: at.Offset, LeaderEpoch: -1, Metadata: &requestID,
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
