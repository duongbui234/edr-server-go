package detectionengine_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
)

// broker đóng vai Redpanda của vòng gửi outbox: nhớ mọi bản ghi nhận được, và chỉ xác
// nhận các bản ghi mà accept và whole cho qua.
type broker struct {
	received []*kgo.Record
	accept   func(n int) error // n là số thứ tự của bản ghi trong lần gửi. nil: xác nhận hết.
	// whole xét cả lô một lần gửi: trả lỗi thì mọi bản ghi của lô nhận lỗi đó, như
	// broker thật từ chối một lô. nil: không xét.
	whole func(records []*kgo.Record) error
}

// produce có khuôn của kgo.Client.ProduceSync. Kết quả trả ngược thứ tự gửi, vì
// client thật cũng không giữ thứ tự.
func (b *broker) produce(_ context.Context, records ...*kgo.Record) kgo.ProduceResults {
	out := make(kgo.ProduceResults, len(records))
	for i, r := range records {
		b.received = append(b.received, r)
		result := kgo.ProduceResult{Record: r}
		if b.accept != nil {
			result.Err = b.accept(i)
		}
		if b.whole != nil {
			if err := b.whole(records); err != nil {
				result.Err = err
			}
		}
		out[len(records)-1-i] = result
	}
	return out
}

// sentIDs trả key của các bản ghi đã nhận, theo thứ tự.
func (b *broker) sentIDs() []string {
	var out []string
	for _, r := range b.received {
		out = append(out, string(r.Key))
	}
	return out
}

// queue đưa n bản tin của n cảnh báo khác nhau vào outbox, cũ trước mới sau.
func (l *lab) queue(t *testing.T, n int) {
	t.Helper()
	l.rule(t, spec{perEvent: true}) // Mỗi sự kiện một cảnh báo, nên mỗi sự kiện một bản tin.
	l.step(t, ledger.Filters, hits("KT-01", 0, n)...)
	l.exec(t, `UPDATE alert_outbox o SET created_at = created_at + n.row * interval '1 millisecond'
		FROM (SELECT occurrence_id, row_number() OVER (ORDER BY occurrence_id) AS row FROM alert_outbox) n WHERE n.occurrence_id = o.occurrence_id`)
	require.Equal(t, n, l.number(t, `SELECT count(*) FROM alert_outbox WHERE published_at IS NULL`))
}

// noReject là hàm báo bỏ qua của test không chờ bản tin nào bị bỏ.
func noReject(t *testing.T) func(ledger.Rejected) {
	return func(r ledger.Rejected) {
		t.Errorf("không được bỏ qua bản tin của cảnh báo %s: %v", r.AlertID, r.Err)
	}
}

// oldestKeys trả key của n bản ghi đứng đầu hàng chờ.
func (l *lab) oldestKeys(t *testing.T, n int) []string {
	t.Helper()
	rows, err := l.admin.QueryContext(t.Context(), `SELECT encode(alert_id, 'hex') FROM alert_outbox ORDER BY created_at, occurrence_id LIMIT $1`, n)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		out = append(out, id)
	}
	require.NoError(t, rows.Err())
	return out
}

// refusing trả phép xét lô của một broker từ chối cả lô bằng cause khi lô có một key trong bad.
func refusing(cause error, bad ...string) func([]*kgo.Record) error {
	return func(records []*kgo.Record) error {
		for _, r := range records {
			if slices.Contains(bad, string(r.Key)) {
				return fmt.Errorf("%w (từ chối trong test)", cause)
			}
		}
		return nil
	}
}

// TestPublishSendsOldestFirstInBatches kiểm outbox được gửi hết theo từng lô, bản tin
// cũ đi trước, và bản tin đã gửi không đi lại.
func TestPublishSendsOldestFirstInBatches(t *testing.T) {
	l := newLab(t, limits)
	l.queue(t, 25)
	var b broker
	for _, want := range []int{20, 5, 0} {
		n, err := l.Publish(t.Context(), b.produce, noReject(t))
		require.NoError(t, err)
		require.Equal(t, want, n)
	}
	var want []string
	rows, err := l.admin.QueryContext(t.Context(), `SELECT encode(alert_id, 'hex') FROM alert_outbox ORDER BY created_at`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		want = append(want, id)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, want, b.sentIDs(), "key của bản ghi là ID cảnh báo")
	for _, r := range b.received {
		_, err := alertcontract.Decode(r)
		require.NoError(t, err)
		require.Equal(t, alertcontract.Topic, r.Topic)
	}
}

// TestPublishResendsOnlyWhatWasRefused kiểm Redpanda từ chối một phần lô: phần đã xác
// nhận không đi lại, phần còn lại đi lại đúng byte cũ.
func TestPublishResendsOnlyWhatWasRefused(t *testing.T) {
	l := newLab(t, limits)
	l.queue(t, 4)
	refused := errors.New("NOT_LEADER_FOR_PARTITION")
	b := broker{accept: func(n int) error {
		if n%2 == 1 {
			return refused
		}
		return nil
	}}
	n, err := l.Publish(t.Context(), b.produce, noReject(t))
	require.ErrorIs(t, err, refused)
	require.Equal(t, 2, n)

	b.accept = nil
	n, err = l.Publish(t.Context(), b.produce, noReject(t))
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.Len(t, b.received, 6)
	for i, again := range b.received[4:] {
		first := b.received[2*i+1]
		require.Equal(t, first.Key, again.Key)
		require.Equal(t, first.Value, again.Value)
	}
}

// TestPublishKeepsOccurrenceIDWhenStoppedAfterAck kiểm engine dừng đúng lúc Redpanda đã
// nhận mà PostgreSQL chưa ghi: lần sau gửi lại cùng ID bản tin, nên Alert Management
// bỏ được bản thứ hai.
func TestPublishKeepsOccurrenceIDWhenStoppedAfterAck(t *testing.T) {
	l := newLab(t, limits)
	l.queue(t, 1)
	var b broker
	ctx, stop := context.WithCancel(t.Context())
	n, err := l.Publish(ctx, func(ctx context.Context, records ...*kgo.Record) kgo.ProduceResults {
		defer stop()
		return b.produce(ctx, records...)
	}, noReject(t))
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, n)
	n, err = l.Publish(t.Context(), b.produce, noReject(t))
	require.NoError(t, err)
	require.Equal(t, 1, n)

	require.Len(t, b.received, 2)
	first, err := alertcontract.Decode(b.received[0])
	require.NoError(t, err)
	second, err := alertcontract.Decode(b.received[1])
	require.NoError(t, err)
	require.Equal(t, first, second)
}

// TestTwoInstancesNeverPublishTheSameMessage kiểm bản thứ hai không đứng chờ và không
// gửi trùng các bản tin mà bản thứ nhất đang gửi.
func TestTwoInstancesNeverPublishTheSameMessage(t *testing.T) {
	l := newLab(t, limits)
	l.queue(t, 21)
	var slow, quick broker
	n, err := l.Publish(t.Context(), func(ctx context.Context, records ...*kgo.Record) kgo.ProduceResults {
		got, err := l.Publish(ctx, quick.produce, noReject(t)) // Bản thứ hai chạy trong lúc bản thứ nhất chờ Redpanda.
		require.NoError(t, err)
		require.Equal(t, 1, got)
		return slow.produce(ctx, records...)
	}, noReject(t))
	require.NoError(t, err)
	require.Equal(t, 20, n)
	require.NotContains(t, slow.sentIDs(), quick.sentIDs()[0])
}

// TestPublishSkipsTheRecordTheBrokerCanNeverAccept kiểm bản tin mà Redpanda không bao
// giờ nhận không giữ đầu hàng mãi (CODING_STANDARDS, "Thử lại có giới hạn"): các bản
// cùng lô vẫn đi, bản hỏng được báo một lần, nằm lại trong outbox và được thử lại sau
// khi khởi động lại.
func TestPublishSkipsTheRecordTheBrokerCanNeverAccept(t *testing.T) {
	for _, permanent := range []*kerr.Error{kerr.MessageTooLarge, kerr.InvalidRecord} {
		t.Run(permanent.Message, func(t *testing.T) {
			l := newLab(t, limits)
			l.queue(t, 3)
			poison := l.oldestKeys(t, 1)[0]
			b := broker{whole: refusing(permanent, poison)}
			var rejected []ledger.Rejected
			reject := func(r ledger.Rejected) { rejected = append(rejected, r) }

			n, err := l.Publish(t.Context(), b.produce, reject)
			require.NoError(t, err)
			require.Equal(t, 2, n, "hai bản cùng lô với bản hỏng vẫn đi")
			require.Len(t, rejected, 1)
			require.Equal(t, poison, rejected[0].AlertID.String())
			require.Equal(t, permanent.Message, rejected[0].Code)
			require.ErrorIs(t, rejected[0].Err, permanent)

			b.received = nil
			n, err = l.Publish(t.Context(), b.produce, reject)
			require.NoError(t, err)
			require.Zero(t, n)
			require.Empty(t, b.received, "bản đã bỏ qua không được gửi lại")
			require.Len(t, rejected, 1, "mỗi bản chỉ báo một lần")
			backlog, err := l.Backlog(t.Context())
			require.NoError(t, err)
			require.Equal(t, 1, backlog.Waiting, "dòng còn nguyên để số đo outbox thấy nó")

			_, err = ledger.New(l.runtime, limits).Publish(t.Context(), b.produce, reject)
			require.NoError(t, err)
			require.Equal(t, []string{poison}, b.sentIDs(), "khởi động lại thì thử lại")
		})
	}
}

// TestPublishReachesPastABatchFullOfSkippedRecords kiểm cả một lô hỏng không che mất
// bản tin xếp sau.
func TestPublishReachesPastABatchFullOfSkippedRecords(t *testing.T) {
	l := newLab(t, limits)
	l.queue(t, 21)
	b := broker{whole: refusing(kerr.InvalidRecord, l.oldestKeys(t, 20)...)}
	rejected := 0
	reject := func(ledger.Rejected) { rejected++ }
	n, err := l.Publish(t.Context(), b.produce, reject)
	require.NoError(t, err)
	require.Zero(t, n)
	require.Equal(t, 20, rejected)
	n, err = l.Publish(t.Context(), b.produce, reject)
	require.NoError(t, err)
	require.Equal(t, 1, n)
}

// TestPublishKeepsRecordsThatOnlyFailTogether kiểm lô bị chê quá lớn mà từng bản thì
// vừa: không bản nào bị bỏ.
func TestPublishKeepsRecordsThatOnlyFailTogether(t *testing.T) {
	l := newLab(t, limits)
	l.queue(t, 3)
	b := broker{whole: func(records []*kgo.Record) error {
		if len(records) > 1 {
			return kerr.MessageTooLarge
		}
		return nil
	}}
	n, err := l.Publish(t.Context(), b.produce, noReject(t))
	require.NoError(t, err)
	require.Equal(t, 3, n)
}

// TestPublishRetriesWhatAnOperatorCanFix kiểm lỗi của cấu hình broker không làm mất
// bản tin nào: sửa xong là bản tin đi, không cần khởi động lại.
func TestPublishRetriesWhatAnOperatorCanFix(t *testing.T) {
	for _, temporary := range []*kerr.Error{kerr.TopicAuthorizationFailed, kerr.UnknownTopicOrPartition, kerr.PolicyViolation} {
		t.Run(temporary.Message, func(t *testing.T) {
			l := newLab(t, limits)
			l.queue(t, 2)
			b := broker{whole: func([]*kgo.Record) error { return temporary }}
			n, err := l.Publish(t.Context(), b.produce, noReject(t))
			require.ErrorIs(t, err, temporary)
			require.Zero(t, n)
			b.whole = nil
			n, err = l.Publish(t.Context(), b.produce, noReject(t))
			require.NoError(t, err)
			require.Equal(t, 2, n)
		})
	}
}

// TestBacklog kiểm các số tồn đọng mà Prometheus đọc: luật chậm nhất, khoảng trống
// theo lý do, và bản tin đang chờ.
func TestBacklog(t *testing.T) {
	l := newLab(t, limits)
	empty, err := l.Backlog(t.Context())
	require.NoError(t, err)
	require.Equal(t, ledger.Backlog{Gaps: map[ledger.GapKind]int{}, Iocs: map[string]int{}, Packages: map[string]int{}}, empty)

	slow, quick := l.rule(t, spec{every: 60}), l.rule(t, spec{})
	paused, deleted := l.rule(t, spec{}), l.rule(t, spec{})
	l.exec(t, `UPDATE scan_task SET scan_from = $2 WHERE rule_id = $1`, quick, mark.Add(2*time.Minute))
	// Luật tạm dừng và luật đã xoá không bao giờ đuổi kịp, nên không được tính là chậm.
	l.exec(t, `UPDATE rule SET mode = 'paused', resume_mode = 'alert' WHERE rule_id = $1`, paused)
	l.exec(t, `UPDATE scan_task SET state = 'stopped', scan_from = $2 WHERE rule_id = $1`, paused, mark.Add(-time.Hour))
	l.exec(t, `UPDATE rule SET deleted_at = now() WHERE rule_id = $1`, deleted)
	l.exec(t, `UPDATE scan_task SET scan_from = $2 WHERE rule_id = $1`, deleted, mark.Add(-time.Hour))
	for _, gap := range []struct {
		rule          any
		reason, state string
	}{{slow, "failed", "active"}, {quick, "failed", "active"}, {slow, "released", "active"}, {slow, "paused", "waiting"},
		{slow, "expired", "lost"}, {slow, "failed", "done"}, {deleted, "failed", "active"}} {
		l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to) VALUES (gen_random_uuid(), $1, 'gap', $2, $3, $4, $5)`,
			gap.rule, gap.reason, gap.state, mark, mark.Add(time.Minute))
	}
	l.exec(t, `INSERT INTO alert_outbox (occurrence_id, alert_id, payload, created_at, published_at) VALUES
		(gen_random_uuid(), '\x00', '{}', now() - interval '90 seconds', NULL),
		(gen_random_uuid(), '\x00', '{}', now() - interval '10 seconds', NULL),
		(gen_random_uuid(), '\x00', '{}', now() - interval '1 hour', now())`)

	got, err := l.Backlog(t.Context())
	require.NoError(t, err)
	require.Equal(t, mark.Add(time.Minute), got.Due.UTC(), "mốc của luật chậm nhất cộng chu kỳ của nó")
	require.Equal(t, map[ledger.GapKind]int{
		{Reason: "failed", State: "active"}: 2, {Reason: "released", State: "active"}: 1,
		{Reason: "paused", State: "waiting"}: 1, {Reason: "expired", State: "lost"}: 1,
	}, got.Gaps, "khoảng trống đã quét xong hoặc của luật đã xoá thì không còn là việc tồn")
	require.Equal(t, 2, got.Waiting)
	require.InDelta(t, 90, got.Oldest.Seconds(), 5)
}
