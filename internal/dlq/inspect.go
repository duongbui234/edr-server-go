package dlq

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// headerOrder là thứ tự in header DLQ khi xem một bản ghi: nhóm chung, nhóm
// dựng lại, nhóm phần tử (06.4 mục 3). Header lạ in sau, theo tên.
var headerOrder = []string{
	normcontract.HeaderDLQVersion, normcontract.HeaderErrorCode, normcontract.HeaderSourceTopic,
	normcontract.HeaderSourcePartition, normcontract.HeaderSourceOffset, normcontract.HeaderDetectedAt,
	normcontract.HeaderAgentID, normcontract.HeaderGroupID, normcontract.HeaderHostname, normcontract.HeaderReceivedAt,
	normcontract.HeaderQueueEpoch, normcontract.HeaderStream, normcontract.HeaderFirstSeq, normcontract.HeaderCount,
	normcontract.HeaderPayloadVersion, normcontract.HeaderItemIndex, normcontract.HeaderRecordSeq, normcontract.HeaderEventID,
}

// statsKey là một dòng thống kê: topic nguồn và mã lỗi.
type statsKey struct {
	source    string // Header edr-source-topic; "-" khi thiếu.
	errorCode string // Header edr-error-code; "-" khi thiếu.
}

// statsLine là số bản ghi của một statsKey và bản ghi DLQ đầu, cuối của nó,
// để người vận hành chọn phạm vi phát lại.
type statsLine struct {
	records     int        // Số bản ghi DLQ.
	first, last Coordinate // Bản ghi đầu và cuối theo thứ tự đọc (partition rồi offset).
}

// statsCommand: "stats [--topic T]". Đọc mọi bản ghi còn giữ của topic DLQ
// (mọi partition) và in số bản ghi theo topic nguồn và mã lỗi (ticket 07:
// "thống kê theo nguồn và mã lỗi"). Mỗi partition in một dòng "topic=…
// partition=… start=… end=…", mỗi nhóm một dòng "source_topic=… error_code=…
// records=… first=… last=…", cuối cùng "total records=…".
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - opts:   cấu hình của lần chạy (broker).
//   - args:   cờ sau "stats".
//   - stdout: nơi in kết quả.
//
// Trả lỗi khi cờ sai, thiếu broker, topic không phải DLQ đã biết, hoặc đọc broker lỗi.
func statsCommand(ctx context.Context, opts Options, args []string, stdout io.Writer) error {
	fl, topic := newFlags("stats")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() != 0 {
		return errors.New(usage)
	}
	if err := checkTopic(opts, *topic); err != nil {
		return err
	}
	ranges, err := topicRanges(ctx, opts, *topic)
	if err != nil {
		return err
	}
	lines := map[statsKey]*statsLine{}
	total := 0
	for _, partition := range sortedPartitions(ranges) {
		bounds := ranges[partition]
		if _, err := fmt.Fprintf(stdout, "topic=%s partition=%d start=%d end=%d\n", *topic, partition, bounds.start, bounds.end); err != nil {
			return err
		}
		if bounds.start >= bounds.end {
			continue // Partition rỗng hoặc mọi bản ghi đã hết hạn.
		}
		err := readRange(ctx, opts, *topic, partition, bounds.start, bounds.end-1, func(record *kgo.Record) error {
			// Đọc header như Plan và replay (headerMap). Header thiếu hay lặp
			// lại (không biết tin giá trị nào) đếm vào nhãn "-".
			key := statsKey{source: "-", errorCode: "-"}
			if headers, err := headerMap(record); err == nil {
				if v, ok := headers[normcontract.HeaderSourceTopic]; ok {
					key.source = v
				}
				if v, ok := headers[normcontract.HeaderErrorCode]; ok {
					key.errorCode = v
				}
			}
			at := Coordinate{Topic: record.Topic, Partition: record.Partition, Offset: record.Offset}
			line := lines[key]
			if line == nil {
				line = &statsLine{first: at}
				lines[key] = line
			}
			line.records++
			line.last = at
			total++
			return nil
		})
		if err != nil {
			return err
		}
	}
	keys := make([]statsKey, 0, len(lines))
	for key := range lines {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b statsKey) int {
		return cmp.Or(strings.Compare(a.source, b.source), strings.Compare(a.errorCode, b.errorCode))
	})
	for _, key := range keys {
		line := lines[key]
		if _, err := fmt.Fprintf(stdout, "source_topic=%s error_code=%s records=%d first=%s last=%s\n",
			key.source, key.errorCode, line.records, line.first, line.last); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(stdout, "total records=%d\n", total)
	return err
}

// showCommand: "show [--topic T] --partition P --offset O" in một bản ghi DLQ
// theo toạ độ của nó; "show [--topic T] --source <topic>:<partition>:<offset>"
// in mọi bản ghi DLQ sinh từ một bản ghi nguồn (một envelope có thể có nhiều
// phần tử lỗi, cùng byte, khác index). Xem printRecord cho định dạng.
//
// Nội dung bản ghi chỉ đi ra stdout cho người vận hành đã chạy lệnh, không
// vào log (06.4 mục 3).
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - opts:   cấu hình của lần chạy (broker).
//   - args:   cờ sau "show".
//   - stdout: nơi in bản ghi.
//
// Trả lỗi khi cờ sai hoặc thiếu, toạ độ ngoài phần còn giữ, không có bản ghi
// nào của toạ độ nguồn, hoặc đọc broker lỗi.
func showCommand(ctx context.Context, opts Options, args []string, stdout io.Writer) error {
	fl, topic := newFlags("show")
	partition := fl.Int("partition", -1, "partition của bản ghi DLQ")
	offset := fl.Int64("offset", -1, "offset của bản ghi DLQ")
	source := fl.String("source", "", "toạ độ bản ghi nguồn <topic>:<partition>:<offset>")
	if err := fl.Parse(args); err != nil {
		return err
	}
	byCoordinate := *partition >= 0 && *offset >= 0
	if fl.NArg() != 0 || byCoordinate == (*source != "") {
		return errors.New("show cần đúng một trong hai: --partition và --offset, hoặc --source\n" + usage)
	}
	if err := checkTopic(opts, *topic); err != nil {
		return err
	}
	// want là toạ độ nguồn cần tìm, đọc cùng luật với rewind: "007" và "7"
	// là cùng một offset.
	var want Coordinate
	if !byCoordinate {
		var err error
		if want, err = ParseCoordinate(*source); err != nil {
			return err
		}
	}
	ranges, err := topicRanges(ctx, opts, *topic)
	if err != nil {
		return err
	}
	if byCoordinate {
		at := Coordinate{Topic: *topic, Partition: int32(*partition), Offset: *offset} // #nosec G115 -- partition nhỏ, kiểm trong ranges ngay dưới
		bounds, ok := ranges[at.Partition]
		if !ok || at.Offset < bounds.start || at.Offset >= bounds.end {
			return fmt.Errorf("không có bản ghi %s: partition này còn giữ offset [%d, %d)", at, bounds.start, bounds.end)
		}
		return readRange(ctx, opts, *topic, at.Partition, at.Offset, at.Offset, func(record *kgo.Record) error {
			return printRecord(stdout, record)
		})
	}
	found := 0
	for _, p := range sortedPartitions(ranges) {
		bounds := ranges[p]
		if bounds.start >= bounds.end {
			continue
		}
		err := readRange(ctx, opts, *topic, p, bounds.start, bounds.end-1, func(record *kgo.Record) error {
			headers, err := headerMap(record)
			if err != nil {
				return nil // Header lặp: không xác định được nguồn, không khớp toạ độ nào.
			}
			at, err := sourceCoordinate(headers)
			if err != nil || at != want {
				return nil
			}
			found++
			return printRecord(stdout, record)
		})
		if err != nil {
			return err
		}
	}
	if found == 0 {
		return fmt.Errorf("không có bản ghi DLQ nào của nguồn %s trong %s", want, *topic)
	}
	return nil
}

// topicRanges mở client, hỏi khoảng offset còn giữ của từng partition của
// topic rồi đóng client. Xem partitionRanges.
func topicRanges(ctx context.Context, opts Options, topic string) (map[int32]offsetRange, error) {
	client, err := newClient(opts.Brokers, opts.KafkaOptions...)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	return partitionRanges(ctx, client, topic)
}

// printRecord in một bản ghi DLQ cho người vận hành, mỗi dòng "khoá=giá trị",
// kết thúc bằng một dòng trống:
//
//	dlq=<topic>:<partition>:<offset>  toạ độ bản ghi DLQ
//	key=<Kafka key>                   agent_id, hoặc toạ độ nguồn khi envelope hỏng
//	<header>=<giá trị>                mọi header, theo headerOrder
//	value_bytes=<n>                   độ dài byte envelope gốc
//	element_base64=<…>                byte gốc của phần tử lỗi (cắt theo index gốc)
//	element_json=<…>                  phần tử đã giải mã (TELEMETRY phiên bản 1)
//	value_json=<…>                    giá trị JSON một dòng của bản ghi events.norm.dlq (sự kiện chuẩn hoá)
//	value_base64=<…>                  byte gốc khi lỗi không thuộc một phần tử đã cắt được, hoặc không phải JSON
//	replay=ready destination=… …      hoặc replay=refused reason=<mã> detail=<giải thích>
//
// Tham số:
//   - w:      nơi in (stdout của lệnh).
//   - record: bản ghi đọc từ DLQ.
//
// Trả lỗi ghi của w.
func printRecord(w io.Writer, record *kgo.Record) error {
	var b strings.Builder
	fmt.Fprintf(&b, "dlq=%s\n", Coordinate{Topic: record.Topic, Partition: record.Partition, Offset: record.Offset})
	fmt.Fprintf(&b, "key=%s\n", record.Key)
	headers := slices.Clone(record.Headers)
	slices.SortStableFunc(headers, func(a, b kgo.RecordHeader) int {
		ia, ib := slices.Index(headerOrder, a.Key), slices.Index(headerOrder, b.Key)
		if ia < 0 && ib < 0 {
			return strings.Compare(a.Key, b.Key)
		}
		if ia < 0 || ib < 0 {
			return cmp.Compare(ib, ia) // Header đã biết (chỉ số ≥ 0) in trước header lạ (-1).
		}
		return cmp.Compare(ia, ib)
	})
	for _, header := range headers {
		fmt.Fprintf(&b, "%s=%s\n", header.Key, header.Value)
	}
	fmt.Fprintf(&b, "value_bytes=%d\n", len(record.Value))
	replay, planErr := Plan(record)
	if planErr == nil && replay.Element != nil {
		fmt.Fprintf(&b, "element_base64=%s\n", base64.StdEncoding.EncodeToString(replay.Element))
		if text, ok := elementJSON(replay, record); ok {
			fmt.Fprintf(&b, "element_json=%s\n", text)
		}
	} else if compact, ok := valueJSON(record); ok {
		fmt.Fprintf(&b, "value_json=%s\n", compact)
	} else {
		fmt.Fprintf(&b, "value_base64=%s\n", base64.StdEncoding.EncodeToString(record.Value))
	}
	var refused *NotReplayableError
	switch {
	case planErr == nil:
		fmt.Fprintf(&b, "replay=ready destination=%s first_seq=%d count=%d event_id=%s\n",
			replay.Destination, replay.FirstSeq, replay.Count, replay.EventID)
	case errors.As(planErr, &refused):
		fmt.Fprintf(&b, "replay=refused reason=%s detail=%s\n", refused.Reason, refused.Detail)
	default:
		fmt.Fprintf(&b, "replay=refused reason=INTERNAL detail=%s\n", planErr)
	}
	b.WriteString("\n")
	_, err := io.WriteString(w, b.String())
	return err
}

// valueJSON trả giá trị bản ghi events.norm.dlq dạng JSON một dòng. Giá trị
// là nguyên byte sự kiện OCSF trên events.norm (06.4 mục 3), đọc được trực
// tiếp nên không cần cắt theo index như envelope.
//
// Tham số:
//   - record: bản ghi đọc từ DLQ.
//
// Trả JSON đã bỏ khoảng trắng và true; false khi bản ghi không thuộc topic chỉ
// đọc hoặc giá trị không phải JSON hợp lệ (khi đó in base64).
func valueJSON(record *kgo.Record) (string, bool) {
	if !slices.Contains(readOnlyTopics, record.Topic) || !json.Valid(record.Value) {
		return "", false
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, record.Value); err != nil {
		return "", false
	}
	return compact.String(), true
}

// elementJSON giải mã byte phần tử của lô TELEMETRY phiên bản 1 thành JSON
// một dòng để người vận hành đọc được lỗi ánh xạ.
//
// Tham số:
//   - replay: kế hoạch có byte phần tử, luồng và phiên bản.
//   - record: bản ghi DLQ (đọc phiên bản payload từ header đã khớp envelope).
//
// Trả JSON và true; false khi luồng hay phiên bản chưa có kiểu phần tử, hoặc
// byte không giải mã được (khi đó chỉ có element_base64).
func elementJSON(replay Replay, record *kgo.Record) (string, bool) {
	if replay.Stream != uplinkv1.Stream_STREAM_TELEMETRY {
		return "", false
	}
	// Đọc header như Plan (headerMap); Plan đã từ chối header lặp nên ở đây
	// lỗi chỉ xảy ra khi gọi sai thứ tự, và khi đó không giải mã.
	headers, err := headerMap(record)
	if err != nil {
		return "", false
	}
	if version, ok := headers[normcontract.HeaderPayloadVersion]; ok &&
		version != strconv.FormatUint(uint64(uplinkcontract.TelemetryPayloadV1), 10) {
		return "", false
	}
	var item uplinkv1.TelemetryItemV1
	if err := proto.Unmarshal(replay.Element, &item); err != nil {
		return "", false
	}
	text, err := protojson.Marshal(&item)
	if err != nil {
		return "", false
	}
	return string(text), true
}
