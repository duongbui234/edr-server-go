package siem

// Đọc topic alert cho luồng gửi: hỏi vị trí cuối, đọc thẳng partition từ vị trí trong
// PostgreSQL và ghi offset vào group chỉ để xem độ trễ (06.22 mục 6.2).

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
)

// Head là ID và offset cuối của topic tại một thời điểm.
type Head struct {
	TopicID [16]byte        // Đổi khi topic bị xoá rồi tạo lại.
	Ends    map[int32]int64 // partition → offset của bản ghi sẽ được ghi kế tiếp.
}

// ReadHead hỏi broker ID, các partition và offset cuối của topic. Lần bật SIEM dùng nó
// để biết "từ lúc bật" bắt đầu ở đâu.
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

	request := kmsg.NewPtrListOffsetsRequest()
	request.ReplicaID = -1 // Client thường, không phải broker sao chép.
	listTopic := kmsg.NewListOffsetsRequestTopic()
	listTopic.Topic = topic
	for _, p := range got.Partitions {
		partition := kmsg.NewListOffsetsRequestTopicPartition()
		partition.Partition = p.Partition
		partition.Timestamp = -1 // -1: offset kế tiếp sẽ ghi.
		listTopic.Partitions = append(listTopic.Partitions, partition)
	}
	request.Topics = append(request.Topics, listTopic)
	listed, err := request.RequestWith(ctx, client)
	if err != nil {
		return Head{}, fmt.Errorf("hỏi offset cuối của %s: %w", topic, err)
	}
	head := Head{TopicID: got.TopicID, Ends: map[int32]int64{}}
	for _, t := range listed.Topics {
		for _, p := range t.Partitions {
			if err := kerr.ErrorForCode(p.ErrorCode); err != nil {
				return Head{}, fmt.Errorf("hỏi offset cuối của %s/%d: %w", topic, p.Partition, err)
			}
			head.Ends[p.Partition] = p.Offset
		}
	}
	// Phản hồi thiếu partition không được hiểu là "partition đó bắt đầu từ 0".
	if len(head.Ends) != len(got.Partitions) || len(head.Ends) == 0 {
		return Head{}, fmt.Errorf("không xác định được offset cuối của %s", topic)
	}
	return head, nil
}

// errTopicChanged: vị trí trong kho không còn khớp topic (topic bị tạo lại hoặc ngắn
// lại). Đọc tiếp sẽ bỏ sót bản mới nằm dưới vị trí cũ, hoặc gửi lại mãi một đoạn.
var errTopicChanged = errors.New("topic alert đã bị tạo lại hoặc ngắn lại so với vị trí đã lưu")

// reader đọc thẳng các partition từ một vị trí cho trước, không qua consumer group.
type reader struct {
	client  *kgo.Client
	topic   string
	topicID [16]byte
	next    map[int32]int64 // partition → offset của bản ghi mà lần đọc kế tiếp trả về.
}

// openReader dựng client đọc từ vị trí đã lưu, sau khi kiểm vị trí còn khớp topic.
//
// Tham số:
//   - ctx:   hạn của việc hỏi broker.
//   - base:  seed broker, TLS và danh tính SCRAM.
//   - topic: topic alert.
//   - state: ID topic và vị trí đã lưu.
//
// Trả errTopicChanged khi không được đọc tiếp.
func openReader(ctx context.Context, base []kgo.Opt, topic string, state State) (*reader, error) {
	offsets := map[int32]kgo.Offset{}
	for partition, next := range state.Positions {
		offsets[partition] = kgo.NewOffset().At(next)
	}
	client, err := kgo.NewClient(append(slices.Clone(base),
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{topic: offsets}),
		// Vị trí cần đọc đã bị xoá theo hạn: đọc từ bản cũ nhất còn lại. Phần đã xoá
		// không còn cách nào lấy lại; ticket 07 ghi nó thành khoảng đã mất và cảnh báo.
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)...)
	if err != nil {
		return nil, fmt.Errorf("dựng client đọc %s: %w", topic, err)
	}
	head, err := ReadHead(ctx, client, topic)
	if err != nil {
		client.Close()
		return nil, err
	}
	// Ticket 07 thay phép dừng này bằng việc tự đặt lại vị trí (mục 6.2).
	for partition, next := range state.Positions {
		end, known := head.Ends[partition]
		if head.TopicID != state.TopicID || !known || next > end {
			client.Close()
			return nil, errTopicChanged
		}
	}
	return &reader{client: client, topic: topic, topicID: head.TopicID, next: maps.Clone(state.Positions)}, nil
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
