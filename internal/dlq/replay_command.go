package dlq

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// Giá trị cột kiểm toán của thao tác phát lại (đăng ký ở đây, không lấy từ
// đầu vào). Một lần chạy "replay" không --dry-run ghi: một dòng start trước
// khi ghi bất kỳ bản ghi nào, một dòng record cho mỗi bản ghi DLQ đã chọn,
// một dòng finish; mọi dòng cùng request_id.
const (
	auditEventType   = "dlq_replay"        // Loại sự kiện kiểm toán của công cụ.
	actionStart      = "dlq.replay.start"  // Người vận hành bắt đầu phát lại một phạm vi.
	actionRecord     = "dlq.replay.record" // Kết quả phát lại một bản ghi DLQ.
	actionFinish     = "dlq.replay.finish" // Kết quả cả lần phát lại.
	objectRange      = "dlq_range"         // Đối tượng: phạm vi đã chọn.
	objectRecord     = "dlq_record"        // Đối tượng: một bản ghi DLQ.
	reasonProduce    = "PRODUCE_FAILED"    // Broker không xác nhận bản ghi phát lại trong hạn.
	reasonIncomplete = "REPLAY_INCOMPLETE" // Lần phát lại dừng trước khi xử lý hết phạm vi.
)

// replayRun là trạng thái một lần chạy lệnh replay.
type replayRun struct {
	opts      Options         // Cấu hình của lần chạy.
	out       io.Writer       // stdout của lệnh.
	dryRun    bool            // true: chỉ in kế hoạch.
	errorCode string          // Chỉ phát lại bản ghi có mã lỗi này; rỗng là mọi mã.
	requestID uuid.UUID       // ID lần chạy, ghi vào kiểm toán và header bản ghi phát lại.
	db        *sql.DB         // Database kiểm toán (role runtime); nil khi chạy thử.
	recorder  *audit.Recorder // Bộ ghi kiểm toán; nil khi chạy thử.
	producer  *kgo.Client     // Client ghi bản ghi phát lại; nil khi chạy thử.

	planned, replayed, skipped, failed, filtered int // Bộ đếm in ở dòng tổng kết.
}

// replayCommand: "replay [--topic T] --partition P --from O1 --to O2
// [--error-code MÃ] [--dry-run]". Phát lại các bản ghi DLQ ở offset O1..O2
// (cả hai đầu) của partition P lên topic nguồn được cấp, để Event normalize
// đã sửa ánh xạ chuẩn hoá lại (06.4 mục 3; LLD 9.1 mục 3.1).
//
// Mỗi bản ghi dựng theo Plan: giữ ID, nhóm, tên Máy và giờ nhận gốc từ byte
// envelope trong DLQ, nên vẫn phát lại được khi topic nguồn đã hết hạn. Bản
// ghi không phát lại được (envelope không có định danh, header lệch envelope…)
// in một dòng "skip" và không chặn các bản ghi khác. Bản ghi DLQ không bị xoá
// hay đánh dấu: chúng giữ tới hạn lưu. Lệnh chỉ chạy một lần theo yêu cầu,
// không theo dõi DLQ, nên bản ghi phát lại mà vẫn lỗi chỉ vào DLQ thêm một
// lần và dừng ở đó.
//
// --dry-run in dòng "plan" cho mỗi bản ghi sẽ phát lại, không ghi bus, không
// mở database kiểm toán. Chạy thật thì ghi kiểm toán start trước khi ghi bản
// ghi đầu tiên; không ghi được thì dừng mà không phát lại gì. Mỗi bản ghi đã
// ghi in "replayed … to=<topic>:<partition>:<offset>"; dòng cuối là
// "replay request_id=… replayed=… skipped=… failed=… filtered=…".
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng; phát lại dừng giữa chừng và ghi kết quả.
//   - opts:   broker, database kiểm toán (bắt buộc khi chạy thật), người thực hiện.
//   - args:   cờ sau "replay".
//   - stdout: nơi in kế hoạch và kết quả.
//
// Trả lỗi khi cờ sai, phạm vi ngoài phần còn giữ, thiếu cấu hình, không ghi
// được kiểm toán, đọc broker lỗi, hoặc một bản ghi không ghi được lên bus.
func replayCommand(ctx context.Context, opts Options, args []string, stdout io.Writer) (err error) {
	fl, topic := newFlags("replay")
	partition := fl.Int("partition", -1, "partition DLQ (bắt buộc)")
	from := fl.Int64("from", -1, "offset DLQ đầu phạm vi (bắt buộc)")
	to := fl.Int64("to", -1, "offset DLQ cuối phạm vi, tính cả nó (bắt buộc)")
	errorCode := fl.String("error-code", "", "chỉ phát lại bản ghi có mã lỗi này")
	dryRun := fl.Bool("dry-run", false, "chỉ in kế hoạch, không ghi bus và không ghi kiểm toán")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() != 0 || *partition < 0 || *from < 0 || *to < *from {
		return errors.New("replay cần --partition, --from và --to với 0 ≤ from ≤ to\n" + usage)
	}
	if *errorCode != "" && !slices.Contains(normcontract.ErrorCodes, *errorCode) {
		return fmt.Errorf("--error-code %q ngoài tập mã lỗi của Event normalize", *errorCode)
	}
	if err := checkReplayTopic(opts, *topic); err != nil {
		return err
	}
	ranges, err := topicRanges(ctx, opts, *topic)
	if err != nil {
		return err
	}
	selected := int32(*partition) // #nosec G115 -- partition nhỏ, kiểm trong ranges ngay dưới
	bounds, ok := ranges[selected]
	if !ok || *from < bounds.start || *to >= bounds.end {
		return fmt.Errorf("phạm vi %s:%d:%d-%d ngoài phần DLQ còn giữ [%d, %d)", *topic, selected, *from, *to, bounds.start, bounds.end)
	}
	run := &replayRun{opts: opts, out: stdout, dryRun: *dryRun, errorCode: *errorCode, requestID: uuid.New()}
	scope := fmt.Sprintf("%s:%d:%d-%d", *topic, selected, *from, *to)
	if *errorCode != "" {
		scope += ";error_code=" + *errorCode
	}
	if !run.dryRun {
		closeRun, err := run.open(ctx, scope)
		if err != nil {
			return err
		}
		defer func() { err = closeRun(err) }()
	}
	err = readRange(ctx, opts, *topic, selected, *from, *to, func(record *kgo.Record) error {
		return run.handle(ctx, record)
	})
	if run.dryRun && err == nil {
		_, err = fmt.Fprintf(stdout, "dry-run planned=%d skipped=%d filtered=%d\n", run.planned, run.skipped, run.filtered)
	}
	return err
}

// open chuẩn bị lần phát lại thật: mở database kiểm toán bằng role runtime,
// ghi dòng start với phạm vi đã chọn, rồi mở producer. Ghi start trước mọi
// bản ghi phát lại: không có bằng chứng thì không phát lại gì.
//
// Tham số:
//   - ctx:   hạn của kết nối và lần ghi.
//   - scope: phạm vi "<topic>:<partition>:<từ>-<tới>[;error_code=MÃ]".
//
// Trả hàm kết thúc (bên gọi gọi với lỗi của phần đọc và phát lại; hàm in dòng
// tổng kết, ghi dòng finish, gửi hàng chờ kiểm toán, đóng producer và
// database, trả lỗi cuối cùng);
// lỗi khi thiếu EDR_DLQ_DATABASE_URL, không kết nối hay không ghi được start.
func (r *replayRun) open(ctx context.Context, scope string) (func(error) error, error) {
	if r.opts.DatabaseURL == "" {
		return nil, fmt.Errorf("thiếu biến môi trường %s: phát lại cần database kiểm toán", EnvDatabaseURL)
	}
	db, err := postgres.Open(ctx, r.opts.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("mở database kiểm toán: %w", err)
	}
	r.db = db
	// Registry riêng: công cụ dòng lệnh không mở cổng số đo; lỗi ghi vẫn ra log.
	r.recorder = audit.New(ServiceName, r.opts.Log, prometheus.NewRegistry())
	if err := r.audit(ctx, actionStart, objectRange, scope, ""); err != nil {
		_ = db.Close()
		return nil, err
	}
	producer, err := newClient(r.opts.Brokers, append([]kgo.Opt{
		// Chờ mọi bản sao đồng bộ ghi, như Gateway ghi agent.events.raw.
		kgo.RequiredAcks(kgo.AllISRAcks()),
		// Giới hạn thời gian thử lại của mỗi bản ghi (CODING_STANDARDS: thử
		// lại có giới hạn); quá hạn thì dừng và báo lỗi thay vì treo.
		kgo.RecordDeliveryTimeout(produceTimeout),
	}, r.opts.KafkaOptions...)...)
	if err != nil {
		_ = r.audit(ctx, actionFinish, objectRange, scope, reasonIncomplete)
		_ = db.Close()
		return nil, err
	}
	r.producer = producer
	return func(runErr error) error {
		r.producer.Close()
		defer func() { _ = r.db.Close() }()
		_, printErr := fmt.Fprintf(r.out, "replay request_id=%s replayed=%d skipped=%d failed=%d filtered=%d\n",
			r.requestID, r.replayed, r.skipped, r.failed, r.filtered)
		reason := ""
		switch {
		case r.failed > 0:
			reason = reasonProduce
		case runErr != nil:
			reason = reasonIncomplete
		}
		// Ghi kết quả cả khi ctx đã huỷ, để lần dừng giữa chừng vẫn có dòng
		// finish; cùng hạn auditFinishTimeout với rewind.
		finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), auditFinishTimeout)
		defer finishCancel()
		finishErr := r.audit(finishCtx, actionFinish, objectRange, scope, reason)
		// Sau dòng finish để lượt gửi này gồm cả nó.
		flushErr := flushAfterCommand(ctx, r.opts, r.db, r.out)
		return errors.Join(runErr, printErr, finishErr, flushErr)
	}, nil
}

// handle xử lý một bản ghi DLQ trong phạm vi: lọc theo mã lỗi, dựng kế hoạch,
// rồi in (chạy thử) hoặc ghi lên đích và kiểm toán (chạy thật).
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng; dừng cả lần ghi đang chờ broker.
//   - record: bản ghi đọc từ partition DLQ.
//
// Trả lỗi để dừng lần phát lại: in lỗi, không ghi được kiểm toán của bản
// ghi, hoặc broker không xác nhận bản ghi phát lại.
func (r *replayRun) handle(ctx context.Context, record *kgo.Record) error {
	at := Coordinate{Topic: record.Topic, Partition: record.Partition, Offset: record.Offset}
	if r.errorCode != "" {
		// Đọc header như Plan (headerMap): header lặp lại thì không lọc theo
		// một giá trị tuỳ ý mà để Plan từ chối bên dưới (MALFORMED_HEADERS),
		// để bản ghi hỏng có dòng skip và kiểm toán thay vì chỉ bị đếm lọc.
		if headers, err := headerMap(record); err == nil && headers[normcontract.HeaderErrorCode] != r.errorCode {
			r.filtered++
			return nil
		}
	}
	replay, err := Plan(record)
	var refused *NotReplayableError
	if errors.As(err, &refused) {
		r.skipped++
		if _, err := fmt.Fprintf(r.out, "skip dlq=%s reason=%s detail=%s\n", at, refused.Reason, refused.Detail); err != nil {
			return err
		}
		if r.dryRun {
			return nil
		}
		return r.audit(ctx, actionRecord, objectRecord, at.String(), refused.Reason)
	}
	if err != nil {
		return err
	}
	if r.dryRun {
		r.planned++
		_, err := fmt.Fprintf(r.out, "plan %s to=%s\n", describe(replay), replay.Destination)
		return err
	}
	produced, err := r.producer.ProduceSync(ctx, &kgo.Record{
		Topic: replay.Destination,
		Key:   replay.Key,
		Value: replay.Value,
		Headers: []kgo.RecordHeader{
			{Key: rawcontract.HeaderReplayOf, Value: []byte(at.String())},
			{Key: rawcontract.HeaderReplayRequestID, Value: []byte(r.requestID.String())},
		},
	}).First()
	if err != nil {
		r.failed++
		// Log chỉ có toạ độ và request_id, không có nội dung bản ghi.
		r.opts.Log.Error("không phát lại được bản ghi DLQ", "dlq", at.String(), "request_id", r.requestID, "error", err)
		_, _ = fmt.Fprintf(r.out, "failed dlq=%s reason=%s\n", at, reasonProduce)
		return errors.Join(fmt.Errorf("phát lại %s: %w", at, err), r.audit(ctx, actionRecord, objectRecord, at.String(), reasonProduce))
	}
	r.replayed++
	if _, err := fmt.Fprintf(r.out, "replayed %s to=%s\n", describe(replay),
		Coordinate{Topic: produced.Topic, Partition: produced.Partition, Offset: produced.Offset}); err != nil {
		return err
	}
	return r.audit(ctx, actionRecord, objectRecord, at.String(), "")
}

// audit ghi một dòng kiểm toán của lần phát lại bằng giao dịch riêng.
//
// Tham số:
//   - ctx:        hạn của lần ghi.
//   - action:     actionStart, actionRecord hoặc actionFinish.
//   - objectType: objectRange hoặc objectRecord.
//   - objectID:   phạm vi hoặc toạ độ bản ghi DLQ.
//   - reason:     mã lý do khi thất bại; rỗng là thành công.
//
// Trả audit.ErrWrite khi không ghi được (bộ ghi đã báo log và bộ đếm).
func (r *replayRun) audit(ctx context.Context, action, objectType, objectID, reason string) error {
	outcome := "success"
	if reason != "" {
		outcome = "failure"
	}
	return r.recorder.Record(ctx, r.db, audit.Event{
		EventType:  auditEventType,
		ActorType:  "operator",
		ActorID:    r.opts.Actor,
		Action:     action,
		ObjectType: objectType,
		ObjectID:   objectID,
		Outcome:    outcome,
		ReasonCode: reason,
		RequestID:  r.requestID,
	})
}

// describe in phần chung của dòng "plan" và "replayed": toạ độ DLQ và nguồn,
// rồi định danh, nhóm, tên Máy, giờ nhận và số của bản ghi sẽ có trên bus.
// Phát lại một phần tử in record_seq và event_id; cả envelope in first_seq và count.
func describe(replay Replay) string {
	var b strings.Builder
	fmt.Fprintf(&b, "dlq=%s source=%s error_code=%s agent_id=%s group_id=%s hostname=%s received_at=%d stream=%s",
		replay.DLQ, replay.Source, replay.ErrorCode, replay.AgentID, replay.GroupID, replay.Hostname, replay.ReceivedAt, replay.Stream)
	if replay.EventID != "" {
		fmt.Fprintf(&b, " record_seq=%d event_id=%s", replay.FirstSeq, replay.EventID)
	} else {
		fmt.Fprintf(&b, " first_seq=%d count=%d", replay.FirstSeq, replay.Count)
	}
	return b.String()
}
