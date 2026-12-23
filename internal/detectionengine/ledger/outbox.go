package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// publishBatch là số bản tin gửi trong một lần. Bản tin dài nhất 900 KiB
// (alertcontract.MaxPayloadBytes), nên một lần gửi dùng nhiều nhất khoảng 18 MiB.
const publishBatch = 20

// Produce gửi các bản ghi và chờ Redpanda xác nhận từng bản ghi, đúng khuôn của
// kgo.Client.ProduceSync. Kết quả có thể tới sai thứ tự.
type Produce func(ctx context.Context, records ...*kgo.Record) kgo.ProduceResults

// unsendableErrors là các lỗi của đúng những byte đã gửi: gửi lại bao nhiêu lần cũng
// vẫn bị từ chối. Lỗi mà người vận hành sửa được cho mọi bản ghi (thiếu quyền, sai
// topic, chính sách của broker…) không được vào đây, vì bỏ qua là mất cảnh báo tới
// khi khởi động lại.
var unsendableErrors = []*kerr.Error{
	kerr.MessageTooLarge, // Bản ghi lớn hơn mức client hoặc topic nhận.
	kerr.InvalidRecord,   // Broker kiểm bản ghi và chê chính nội dung của nó.
}

// RejectCodes trả mọi giá trị mà Rejected.Code có thể mang, để bên đếm tạo sẵn
// đường số đo bằng 0.
func RejectCodes() []string {
	codes := make([]string, len(unsendableErrors))
	for i, known := range unsendableErrors {
		codes[i] = known.Message
	}
	return codes
}

// rejectCode trả tên lỗi Kafka khi cause thuộc unsendableErrors, rỗng với mọi lỗi
// khác và khi cause là nil.
func rejectCode(cause error) string {
	for _, known := range unsendableErrors {
		if errors.Is(cause, known) { // franz-go bọc thêm kích thước vào lỗi, nên so bằng errors.Is.
			return known.Message
		}
	}
	return ""
}

// errNoResult là kết quả của một bản ghi mà Produce không trả lời. Coi là chưa gửi:
// đánh dấu đã gửi khi chưa chắc là mất cảnh báo.
var errNoResult = errors.New("không có kết quả cho bản ghi")

// Rejected là một bản tin mà Redpanda không bao giờ nhận được byte của nó. Dòng
// outbox còn nguyên; chỉ tiến trình này thôi không gửi nó nữa.
type Rejected struct {
	OccurrenceID string                // Khoá của dòng alert_outbox, để người vận hành tìm đúng dòng.
	AlertID      alertcontract.AlertID // Cảnh báo chưa tới được Alert Management.
	Code         string                // Tên lỗi Kafka, một trong RejectCodes; làm nhãn số đo.
	Err          error                 // Lỗi đầy đủ của lần gửi riêng bản này, để ghi log.
}

// queued là một dòng outbox đã khoá để gửi.
type queued struct {
	occurrence string                // Khoá dòng, dùng khi đánh dấu đã gửi hoặc bỏ qua.
	alert      alertcontract.AlertID // Key của bản ghi.
	payload    []byte                // Byte đã lưu, gửi đi nguyên vẹn.
}

// record dựng bản ghi Redpanda của dòng. Mỗi lần gửi dựng mới, vì client ghi thêm
// vào bản ghi đã đưa cho nó.
func (q queued) record() *kgo.Record { return alertcontract.NewRecord(q.alert, q.payload) }

// skipped trả ID các dòng đã bỏ qua. Luôn khác nil: nil thành NULL trong SQL, và
// "<> ALL(NULL)" không chọn dòng nào.
func (l *Ledger) skipped() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.AppendSeq(make([]string, 0, len(l.unsendable)), maps.Keys(l.unsendable))
}

// skip nhớ để không gửi lại dòng occurrence trong tiến trình này.
func (l *Ledger) skip(occurrence string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.unsendable[occurrence] = true
}

// Publish gửi các bản tin cũ nhất trong outbox lên topic alert (LLD 06.16 mục 6,
// bước 6; ADR 0005). Nhiều bản gọi cùng lúc được: mỗi bản khoá phần của mình.
//
// published_at chỉ được đặt sau khi Redpanda xác nhận. Dừng giữa hai việc đó thì lần
// sau gửi lại đúng byte cũ với cùng ID bản tin, và Alert Management bỏ bản trùng.
//
// Broker nhận hoặc từ chối cả lô ghi vào một partition. Khi lỗi thuộc loại không bao
// giờ sửa được, mỗi bản được gửi riêng lại để biết đúng bản hỏng; chỉ bản đó bị bỏ
// qua cho tới khi tiến trình khởi động lại (CODING_STANDARDS, "Thử lại có giới hạn").
//
// Tham số:
//   - ctx:     hạn của cả lô, gồm lúc chờ Redpanda. Phải dưới 30 giây của
//     abandonedAfterSQL, vì PostgreSQL im lặng suốt lúc chờ đó.
//   - produce: gửi lên Redpanda.
//   - reject:  được gọi một lần cho mỗi bản tin vừa bị bỏ qua, để ghi log và đếm.
//
// Trả số bản tin đã được xác nhận. Lỗi có thể đi cùng số khác 0: Redpanda từ chối
// vài bản ghi, các bản ghi còn lại vẫn được tính là đã gửi. Bản tin bị bỏ qua không
// phải là lỗi trả về, vì thử lại cả lô không giúp gì cho nó.
func (l *Ledger) Publish(ctx context.Context, produce Produce, reject func(Rejected)) (int, error) {
	var (
		sent    int
		refused error // Lỗi của các bản ghi sẽ được thử lại.
	)
	if err := l.inTx(ctx, func(tx *sql.Tx) error {
		var batch []queued
		if err := each(ctx, tx, func(rows *sql.Rows) error {
			var (
				occurrence  string
				id, payload []byte
			)
			if err := rows.Scan(&occurrence, &id, &payload); err != nil {
				return err
			}
			batch = append(batch, queued{occurrence: occurrence, alert: alertcontract.AlertID(id), payload: payload}) // settle luôn ghi đủ 32 byte.
			return nil
		}, `SELECT occurrence_id, alert_id, payload FROM alert_outbox WHERE published_at IS NULL AND occurrence_id <> ALL($2::uuid[])
			ORDER BY created_at, occurrence_id LIMIT $1 FOR UPDATE SKIP LOCKED`, publishBatch, l.skipped()); err != nil {
			return fmt.Errorf("đọc outbox: %w", err)
		}
		if len(batch) == 0 {
			return nil
		}
		records := make([]*kgo.Record, len(batch))
		row := make(map[*kgo.Record]int, len(batch)) // Kết quả tới sai thứ tự nên tra theo con trỏ bản ghi.
		results := make([]error, len(batch))
		for i, q := range batch {
			records[i], results[i] = q.record(), errNoResult
			row[records[i]] = i
		}
		for _, result := range produce(ctx, records...) {
			results[row[result.Record]] = result.Err
		}
		var acked []string
		for i, q := range batch {
			err := results[i]
			if rejectCode(err) != "" && len(batch) > 1 {
				err = produce(ctx, q.record()).FirstErr() // Đi một mình thì lỗi là của đúng bản này.
			}
			switch code := rejectCode(err); {
			case err == nil:
				acked = append(acked, q.occurrence)
			case code != "":
				l.skip(q.occurrence)
				reject(Rejected{OccurrenceID: q.occurrence, AlertID: q.alert, Code: code, Err: err})
			default:
				refused = fmt.Errorf("gửi topic %s: %w", alertcontract.Topic, err) // Các bản ghi của một lô thường lỗi như nhau, giữ một lỗi là đủ.
			}
		}
		if len(acked) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE alert_outbox SET published_at = clock_timestamp() WHERE occurrence_id = ANY($1::uuid[])`, acked); err != nil {
			return fmt.Errorf("đánh dấu đã gửi: %w", err)
		}
		sent = len(acked)
		return nil
	}); err != nil {
		return 0, err // Giao dịch đã huỷ, nên chưa bản tin nào được đánh dấu.
	}
	return sent, refused
}
