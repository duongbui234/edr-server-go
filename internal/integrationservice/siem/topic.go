package siem

// Đọc topic alert cho luồng gửi: hỏi ID, đầu và cuối, đọc thẳng partition từ chỗ cho
// trước và ghi offset vào group chỉ để xem độ trễ (06.22 mục 6.2).

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
)

// Head là ID, đầu và cuối của topic tại một thời điểm.
type Head struct {
	TopicID [16]byte        // Đổi khi topic bị xoá rồi tạo lại.
	Starts  map[int32]int64 // partition → offset của bản ghi cũ nhất còn lại.
	Ends    map[int32]int64 // partition → offset của bản ghi sẽ được ghi kế tiếp.
}

// ReadHead hỏi broker ID, các partition, đầu và cuối của topic. Lần bật SIEM dùng nó để
// biết "từ lúc bật" bắt đầu ở đâu; luồng gửi dùng nó để nhận ra topic bị tạo lại, ngắn
// lại hay đã xoá theo hạn.
//
// Tham số:
//   - ctx:    hạn của việc hỏi.
//   - client: client Kafka đã cấu hình danh tính; chỉ dùng để hỏi.
//   - topic:  alertcontract.Topic.
//
// Trả lỗi khi broker không trả lời được hoặc topic không có.
func ReadHead(ctx context.Context, client *kgo.Client, topic string) (Head, error) {
	metadata := kmsg.NewPtrMetadataRequest()
	named := kmsg.NewMetadataRequestTopic()
	named.Topic = kmsg.StringPtr(topic)
	metadata.Topics = append(metadata.Topics, named) // Chỉ hỏi một topic, không phải cả cụm.
	described, err := metadata.RequestWith(ctx, client)
	if err != nil {
		return Head{}, fmt.Errorf("hỏi metadata của %s: %w", topic, err)
	}
	if len(described.Topics) != 1 {
		return Head{}, fmt.Errorf("metadata trả %d topic khi hỏi %s", len(described.Topics), topic)
	}
	got := described.Topics[0]
	if err := kerr.ErrorForCode(got.ErrorCode); err != nil {
		return Head{}, fmt.Errorf("topic %s: %w", topic, err)
	}

	head := Head{TopicID: got.TopicID}
	// Một yêu cầu chỉ hỏi được một mốc giờ cho mỗi partition, nên đầu và cuối là hai yêu cầu.
	if head.Ends, err = listOffsets(ctx, client, topic, got.Partitions, timestampLatest); err != nil {
		return Head{}, fmt.Errorf("hỏi offset cuối của %s: %w", topic, err)
	}
	if head.Starts, err = listOffsets(ctx, client, topic, got.Partitions, timestampEarliest); err != nil {
		return Head{}, fmt.Errorf("hỏi offset đầu của %s: %w", topic, err)
	}
	return head, nil
}

// resendMargin là phần đọc lùi khi gửi lại theo giờ (mục 6.4): bản ghi cũ mang giờ của bên
// gửi, có thể lệch so với thứ tự trên topic.
const resendMargin = 10 * time.Minute

// Range là đoạn topic mà một lần gửi lại theo giờ phải đọc.
type Range struct {
	TopicID [16]byte        // Topic của các offset dưới đây.
	Start   map[int32]int64 // partition → offset đầu tiên có giờ ≥ from − 10 phút.
	End     map[int32]int64 // partition → cuối topic lúc hỏi: điểm dừng.
	// Truncated: có partition đã xoá bản ghi mà không còn bản nào cũ hơn from, nên không thể
	// biết đã xoá mất bản nào của đầu khoảng hay chưa.
	Truncated bool
}

// ReadRange hỏi đoạn topic của một lần gửi lại có đầu khoảng from. Trả lỗi khi broker không
// trả lời được hoặc topic không có.
func ReadRange(ctx context.Context, client *kgo.Client, topic string, from time.Time) (Range, error) {
	head, err := ReadHead(ctx, client, topic)
	if err != nil {
		return Range{}, err
	}
	partitions := make([]kmsg.MetadataResponseTopicPartition, 0, len(head.Ends))
	for partition := range head.Ends {
		p := kmsg.NewMetadataResponseTopicPartition()
		p.Partition = partition
		partitions = append(partitions, p)
	}
	// Offset đầu tiên có giờ ≥ at; không có bản nào như vậy thì broker trả -1: cuối topic.
	since := func(at time.Time) (map[int32]int64, error) {
		offsets, err := listOffsets(ctx, client, topic, partitions, at.UnixMilli())
		if err != nil {
			return nil, fmt.Errorf("hỏi offset theo giờ của %s: %w", topic, err)
		}
		for partition, offset := range offsets {
			if offset < 0 {
				offsets[partition] = head.Ends[partition]
			}
		}
		return offsets, nil
	}
	out := Range{TopicID: head.TopicID, End: head.Ends}
	if out.Start, err = since(from.Add(-resendMargin)); err != nil {
		return Range{}, err
	}
	atFrom, err := since(from)
	if err != nil {
		return Range{}, err
	}
	for partition, offset := range atFrom {
		// Đầu topic khác 0 là đã từng xoá; không còn bản nào đứng trước from là phần bị xoá có
		// thể chạm tới khoảng cần gửi.
		if start := head.Starts[partition]; start > 0 && offset <= start {
			out.Truncated = true
		}
	}
	return out, nil
}

// Hai mốc giờ đặc biệt của ListOffsets.
const (
	timestampLatest   = -1 // Offset của bản ghi sẽ được ghi kế tiếp.
	timestampEarliest = -2 // Offset của bản ghi cũ nhất còn lại.
)

// listOffsets hỏi một mốc của mọi partition. Trả lỗi khi broker không trả đủ: phản hồi
// thiếu partition không được hiểu là "partition đó ở offset 0".
func listOffsets(ctx context.Context, client *kgo.Client, topic string,
	partitions []kmsg.MetadataResponseTopicPartition, timestamp int64,
) (map[int32]int64, error) {
	request := kmsg.NewPtrListOffsetsRequest()
	request.ReplicaID = -1 // Client thường, không phải broker sao chép.
	listTopic := kmsg.NewListOffsetsRequestTopic()
	listTopic.Topic = topic
	for _, p := range partitions {
		partition := kmsg.NewListOffsetsRequestTopicPartition()
		partition.Partition = p.Partition
		partition.Timestamp = timestamp
		listTopic.Partitions = append(listTopic.Partitions, partition)
	}
	request.Topics = append(request.Topics, listTopic)
	listed, err := request.RequestWith(ctx, client)
	if err != nil {
		return nil, err
	}
	offsets := map[int32]int64{}
	for _, t := range listed.Topics {
		for _, p := range t.Partitions {
			if err := kerr.ErrorForCode(p.ErrorCode); err != nil {
				return nil, fmt.Errorf("partition %d: %w", p.Partition, err)
			}
			offsets[p.Partition] = p.Offset
		}
	}
	if len(offsets) != len(partitions) || len(offsets) == 0 {
		return nil, fmt.Errorf("broker chỉ trả %d trên %d partition", len(offsets), len(partitions))
	}
	return offsets, nil
}

// reader đọc thẳng các partition từ một chỗ cho trước, không qua consumer group.
type reader struct {
	client  *kgo.Client // Client franz-go gán thẳng partition và offset.
	topic   string      // Tên topic đang đọc.
	topicID [16]byte    // ID topic lúc mở: topic bị tạo lại thì lệnh đọc báo lỗi, không đọc nhầm.
}

// openReader dựng client đọc bắt đầu ở next. Lời gọi không hỏi broker: bên gọi đã kiểm
// topic còn khớp chỗ đọc.
//
// Tham số:
//   - base:    seed broker, TLS và danh tính SCRAM.
//   - topic:   topic alert.
//   - topicID: ID topic mà next thuộc về, để ghi offset của group.
//   - next:    partition → offset đọc kế tiếp.
//
// Trả lỗi khi cấu hình client sai.
func openReader(base []kgo.Opt, topic string, topicID [16]byte, next map[int32]int64) (*reader, error) {
	offsets := map[int32]kgo.Offset{}
	for partition, offset := range next {
		offsets[partition] = kgo.NewOffset().At(offset)
	}
	client, err := kgo.NewClient(append(slices.Clone(base),
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{topic: offsets}),
		// Chỗ đọc không còn trên broker thì báo lỗi, không tự nhảy sang chỗ khác: mục 6.2
		// phải ghi khoảng mất và cảnh báo trước khi đọc tiếp.
		kgo.ConsumeResetOffset(kgo.NoResetOffset()),
	)...)
	if err != nil {
		return nil, fmt.Errorf("dựng client đọc %s: %w", topic, err)
	}
	return &reader{client: client, topic: topic, topicID: topicID}, nil
}

// commitGroup ghi offset đã gửi vào group, chỉ để công cụ giám sát thấy độ trễ. Vị trí
// quyết định bắt đầu từ đâu nằm ở PostgreSQL, nên ghi hỏng không mất gì.
//
// Tham số:
//   - group:     EDR: edr-integration-service-siem-v1.
//   - partition: partition vừa gửi.
//   - next:      offset ngay sau lô.
func (r *reader) commitGroup(ctx context.Context, group string, partition int32, next int64) error {
	request := kmsg.NewPtrOffsetCommitRequest()
	request.Group = group
	request.Generation = -1 // -1: ghi từ ngoài group, không phải một thành viên.
	topic := kmsg.NewOffsetCommitRequestTopic()
	topic.Topic, topic.TopicID = r.topic, r.topicID // Bản giao thức mới dùng ID, bản cũ dùng tên.
	p := kmsg.NewOffsetCommitRequestTopicPartition()
	p.Partition, p.Offset = partition, next
	topic.Partitions = append(topic.Partitions, p)
	request.Topics = append(request.Topics, topic)
	response, err := request.RequestWith(ctx, r.client)
	if err != nil {
		return fmt.Errorf("ghi offset của group %s: %w", group, err)
	}
	for _, t := range response.Topics {
		for _, p := range t.Partitions {
			if err := kerr.ErrorForCode(p.ErrorCode); err != nil {
				return fmt.Errorf("ghi offset của group %s: %w", group, err)
			}
		}
	}
	return nil
}
