package ledger

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// publishBatch là số bản tin gửi trong một lần. Bản tin dài nhất 900 KiB
// (alertcontract.MaxPayloadBytes), nên một lần gửi dùng nhiều nhất khoảng 18 MiB.
const publishBatch = 20

// Produce gửi các bản ghi và chờ Redpanda xác nhận từng bản ghi, đúng khuôn của
// kgo.Client.ProduceSync. Kết quả có thể tới sai thứ tự.
type Produce func(ctx context.Context, records ...*kgo.Record) kgo.ProduceResults

// Publish gửi các bản tin cũ nhất trong outbox lên topic alert (LLD 06.16 mục 6,
// bước 6; ADR 0005). Nhiều bản gọi cùng lúc được: mỗi bản khoá phần của mình.
//
// published_at chỉ được đặt sau khi Redpanda xác nhận. Dừng giữa hai việc đó thì lần
// sau gửi lại đúng byte cũ với cùng ID bản tin, và Alert Management bỏ bản trùng.
//
// Tham số:
//   - ctx:     hạn của cả lô, gồm lúc chờ Redpanda. Phải dưới 30 giây của
//     abandonedAfterSQL, vì PostgreSQL im lặng suốt lúc chờ đó.
//   - produce: gửi lên Redpanda.
//
// Trả số bản tin đã được xác nhận. Lỗi có thể đi cùng số khác 0: Redpanda từ chối
// vài bản ghi, các bản ghi còn lại vẫn được tính là đã gửi.
func (l *Ledger) Publish(ctx context.Context, produce Produce) (int, error) {
	var (
		sent    int
		refused error // Lỗi của các bản ghi chưa được xác nhận.
	)
	if err := l.inTx(ctx, func(tx *sql.Tx) error {
		var records []*kgo.Record
		occurrences := make(map[*kgo.Record]string) // Bản ghi về dòng outbox của nó.
		if err := each(ctx, tx, func(rows *sql.Rows) error {
			var (
				occurrence  string
				id, payload []byte
			)
			if err := rows.Scan(&occurrence, &id, &payload); err != nil {
				return err
			}
			r := alertcontract.NewRecord(alertcontract.AlertID(id), payload) // settle luôn ghi đủ 32 byte.
			records, occurrences[r] = append(records, r), occurrence
			return nil
		}, `SELECT occurrence_id, alert_id, payload FROM alert_outbox WHERE published_at IS NULL
			ORDER BY created_at, occurrence_id LIMIT $1 FOR UPDATE SKIP LOCKED`, publishBatch); err != nil {
			return fmt.Errorf("đọc outbox: %w", err)
		}
		if len(records) == 0 {
			return nil
		}
		var acked []string
		for _, result := range produce(ctx, records...) {
			if result.Err != nil {
				refused = fmt.Errorf("gửi topic %s: %w", alertcontract.Topic, result.Err) // Các bản ghi của một lô thường lỗi như nhau, giữ một lỗi là đủ.
				continue
			}
			acked = append(acked, occurrences[result.Record])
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
