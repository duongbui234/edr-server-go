package dlq

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
)

// stallTimeout là thời gian tối đa một lần đọc DLQ chờ broker trả bản ghi kế
// tiếp. Quá hạn thì lệnh dừng với lỗi thay vì treo khi broker mất (thử lại
// có giới hạn, CODING_STANDARDS); người vận hành chạy lại lệnh khi broker về.
const stallTimeout = 30 * time.Second

// produceTimeout là hạn ghi một bản ghi phát lại, gồm mọi lần franz-go tự
// thử lại. Quá hạn thì bản ghi đó tính là lỗi và lần phát lại dừng.
const produceTimeout = 30 * time.Second

// offsetRange là khoảng offset còn giữ của một partition: [start, end), start
// là offset sớm nhất còn trên broker (log start), end là offset kế tiếp sẽ ghi.
type offsetRange struct {
	start int64 // Offset sớm nhất còn giữ; bản ghi trước đó đã hết hạn.
	end   int64 // High watermark: offset kế tiếp sẽ được ghi.
}

// newClient mở client Kafka của công cụ, không vào consumer group và không
// commit offset (06.4 mục 1: công cụ không được làm lệch tiến độ của Event
// normalize). Client ID cố định để broker và ACL (ticket 12) nhận ra công cụ.
//
// Tham số:
//   - brokers: địa chỉ broker từ Options.Brokers.
//   - opts:    tuỳ chọn thêm (đọc thẳng partition, cấu hình producer).
//
// Trả client; bên gọi đóng bằng Close. Lỗi khi tuỳ chọn không hợp lệ.
func newClient(brokers []string, opts ...kgo.Opt) (*kgo.Client, error) {
	base := []kgo.Opt{
		kgo.SeedBrokers(brokers...),
		kgo.ClientID(ServiceName),
	}
	client, err := kgo.NewClient(append(base, opts...)...)
	if err != nil {
		return nil, fmt.Errorf("mở client Kafka: %w", err)
	}
	return client, nil
}

// partitionRanges hỏi broker các partition của topic và khoảng offset còn
// giữ của từng partition.
//
// Tham số:
//   - ctx:    hạn của hai lời gọi Metadata và ListOffsets.
//   - client: client đã nối broker.
//   - topic:  topic DLQ.
//
// Trả map partition → khoảng; lỗi khi topic không tồn tại hoặc broker trả lỗi.
func partitionRanges(ctx context.Context, client *kgo.Client, topic string) (map[int32]offsetRange, error) {
	metadata := kmsg.NewPtrMetadataRequest()
	requestTopic := kmsg.NewMetadataRequestTopic()
	requestTopic.Topic = kmsg.StringPtr(topic)
	metadata.Topics = append(metadata.Topics, requestTopic)
	described, err := metadata.RequestWith(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("hỏi metadata của %s: %w", topic, err)
	}
	var partitions []int32
	for _, got := range described.Topics {
		if got.Topic == nil || *got.Topic != topic {
			return nil, fmt.Errorf("metadata thiếu tên topic %s", topic)
		}
		if err := kerr.ErrorForCode(got.ErrorCode); err != nil {
			return nil, fmt.Errorf("topic %s: %w", topic, err)
		}
		for _, partition := range got.Partitions {
			if err := kerr.ErrorForCode(partition.ErrorCode); err != nil {
				return nil, fmt.Errorf("metadata của %s/%d: %w", topic, partition.Partition, err)
			}
			partitions = append(partitions, partition.Partition)
		}
	}
	if len(partitions) == 0 {
		return nil, fmt.Errorf("topic %s không có partition nào", topic)
	}
	ranges := make(map[int32]offsetRange, len(partitions))
	for _, partition := range partitions {
		ranges[partition] = offsetRange{start: -1, end: -1} // Phản hồi thiếu không được hiểu là offset 0.
	}
	// -2 hỏi offset sớm nhất còn giữ, -1 hỏi offset kế tiếp sẽ ghi.
	for _, timestamp := range []int64{-2, -1} {
		request := kmsg.NewPtrListOffsetsRequest()
		request.ReplicaID = -1 // Client thường, không phải broker sao chép.
		listTopic := kmsg.NewListOffsetsRequestTopic()
		listTopic.Topic = topic
		for _, partition := range partitions {
			listPartition := kmsg.NewListOffsetsRequestTopicPartition()
			listPartition.Partition = partition
			listPartition.Timestamp = timestamp
			listTopic.Partitions = append(listTopic.Partitions, listPartition)
		}
		request.Topics = append(request.Topics, listTopic)
		listed, err := request.RequestWith(ctx, client)
		if err != nil {
			return nil, fmt.Errorf("hỏi offset của %s: %w", topic, err)
		}
		for _, got := range listed.Topics {
			if got.Topic != topic {
				return nil, fmt.Errorf("phản hồi ListOffsets lệch topic %s", topic)
			}
			for _, partition := range got.Partitions {
				if err := kerr.ErrorForCode(partition.ErrorCode); err != nil {
					return nil, fmt.Errorf("hỏi offset của %s/%d: %w", topic, partition.Partition, err)
				}
				current, ok := ranges[partition.Partition]
				if !ok || partition.Offset < 0 {
					return nil, fmt.Errorf("ListOffsets không xác nhận được mốc của %s/%d", topic, partition.Partition)
				}
				if timestamp == -2 {
					current.start = partition.Offset
				} else {
					current.end = partition.Offset
				}
				ranges[partition.Partition] = current
			}
		}
	}
	for partition, bounds := range ranges {
		if bounds.start < 0 || bounds.end < bounds.start {
			return nil, fmt.Errorf("không xác định được khoảng offset của %s/%d", topic, partition)
		}
	}
	return ranges, nil
}

// sortedPartitions trả các partition của ranges theo thứ tự tăng, để kết quả
// in ra ổn định giữa các lần chạy.
func sortedPartitions(ranges map[int32]offsetRange) []int32 {
	partitions := make([]int32, 0, len(ranges))
	for partition := range ranges {
		partitions = append(partitions, partition)
	}
	slices.Sort(partitions)
	return partitions
}

// readRange đọc thẳng một partition từ offset from tới to (cả hai đầu), gọi
// visit cho từng bản ghi theo thứ tự offset. Bên gọi đã kiểm khoảng nằm trong
// phần còn giữ (partitionRanges); DLQ không nén và không giao dịch nên mọi
// offset trong khoảng là một bản ghi.
//
// Tham số:
//   - ctx:       huỷ thì dừng giữa chừng.
//   - opts:      broker và TLS/SCRAM do lệnh gọi cung cấp.
//   - topic:     topic DLQ.
//   - partition: partition cần đọc.
//   - from, to:  offset đầu và cuối, from ≤ to.
//   - visit:     xử lý một bản ghi; trả lỗi thì dừng đọc và trả lỗi đó.
//
// Trả lỗi của visit, lỗi broker khi đọc, hoặc lỗi khi broker không trả bản
// ghi kế tiếp trong stallTimeout.
func readRange(ctx context.Context, opts Options, topic string, partition int32, from, to int64, visit func(*kgo.Record) error) error {
	client, err := newClient(opts.Brokers, append([]kgo.Opt{
		// Đọc thẳng partition tại offset đã chọn: không consumer group, không
		// commit, nên đọc DLQ không đổi tiến độ của bên nào.
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{topic: {partition: kgo.NewOffset().At(from)}}),
	}, opts.KafkaOptions...)...)
	if err != nil {
		return err
	}
	defer client.Close()
	for next := from; next <= to; {
		pollCtx, cancel := context.WithTimeout(ctx, stallTimeout)
		fetches := client.PollFetches(pollCtx)
		// Đọc trạng thái hạn trước cancel: sau cancel, Err luôn khác nil.
		stalled := errors.Is(pollCtx.Err(), context.DeadlineExceeded)
		cancel()
		if err := ctx.Err(); err != nil {
			return err
		}
		progressed := false
		for _, fetchErr := range fetches.Errors() {
			if errors.Is(fetchErr.Err, context.DeadlineExceeded) {
				continue
			}
			return fmt.Errorf("đọc %s/%d: %w", topic, partition, fetchErr.Err)
		}
		var visitErr error
		fetches.EachRecord(func(record *kgo.Record) {
			if visitErr != nil || record.Offset < next || record.Offset > to {
				return
			}
			progressed = true
			next = record.Offset + 1
			visitErr = visit(record)
		})
		if visitErr != nil {
			return visitErr
		}
		if !progressed && stalled {
			return fmt.Errorf("broker không trả bản ghi %s:%d:%d trong %s", topic, partition, next, stallTimeout)
		}
	}
	return nil
}
