package alertmanagement

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// ErrPositionMoved báo vị trí đọc trong PostgreSQL khác giá trị tiến trình đang
// giữ: kho vừa được khôi phục từ bản sao cũ, hoặc bản Alert Management khác đang
// đọc cùng partition (06.19 mục 3.4). Không có gì được ghi. Bên gọi phải đóng
// consumer, vào lại group và chọn lại vị trí; ghi đè sẽ làm mất mọi cảnh báo
// nằm giữa hai vị trí.
var ErrPositionMoved = errors.New("vị trí đọc topic đã bị đổi ở nơi khác")

// ErrRejectGone báo bản ghi hỏng không còn trong alert_reject: người khác vừa
// xử lý lại xong, hoặc dòng đã quá hạn và bị xoá.
var ErrRejectGone = errors.New("bản ghi hỏng không còn trong alert_reject")

// CodeDatabaseRejected là mã lỗi của bản tin đúng khuôn nhưng PostgreSQL từ chối
// vì chính dữ liệu của nó (06.19 mục 3.5). Các mã còn lại ở recordcontract.
const CodeDatabaseRejected = "DATABASE_REJECTED"

const (
	maxAlertEvents      = 50                  // Số sự kiện mẫu giữ cho một cảnh báo, bằng một lượt đọc của Event Search.
	maxAlertObservables = 100                 // Số đối tượng giữ cho một cảnh báo.
	purgeBatch          = 500                 // Số dòng xoá trong một giao dịch, để không giữ khoá lâu.
	rejectRetention     = 30 * 24 * time.Hour // Hạn giữ bản ghi hỏng.
)

// Result là kết quả ghi một bản ghi, cũng là nhãn result của metric
// edr_alert_messages_total.
type Result string

// Bốn kết quả có thể của một bản ghi trên topic alert.
const (
	Created   Result = "created"   // Tạo cảnh báo mới.
	Updated   Result = "updated"   // Cộng vào cảnh báo đã có.
	Duplicate Result = "duplicate" // Bản tin đã có trong sổ, không cộng.
	Rejected  Result = "rejected"  // Bản ghi hỏng, đã lưu nguyên byte vào alert_reject.
)

// Position chỉ ra một bản ghi trên topic và vị trí đọc mà tiến trình đang giữ.
type Position struct {
	Topic     string // Topic của bản ghi, luôn là alertcontract.Topic khi chạy thật.
	Partition int32  // Partition của bản ghi.
	Offset    int64  // Offset của bản ghi. Ghi xong thì vị trí đọc mới là Offset + 1.
	Held      int64  // Vị trí tiến trình đọc được lúc nhận partition, hoặc vừa ghi ở bản ghi trước. Khác giá trị trong kho thì không được ghi.
	// BrokerTime: giờ Redpanda nhận bản ghi (topic alert dùng LogAppendTime). Đi theo dòng khớp quy tắc email sang bên
	// gửi để đo độ trễ từ topic tới hộp thư. Giá trị zero thì cột topic_at là NULL.
	BrokerTime time.Time
}

// Store là nơi duy nhất trong dịch vụ có SQL. Dùng chung giữa nhiều goroutine được.
type Store struct {
	db       *sql.DB          // Pool role runtime. Role này không sửa được sổ bản tin và kiểm toán.
	recorder *audit.Recorder  // Ghi kiểm toán cùng giao dịch với việc xoá theo hạn và xử lý lại.
	now      func() time.Time // Đồng hồ của service: mọi mốc giờ của phần email lấy từ đây (06.19 mục 19).
	log      *slog.Logger     // Ghi lỗi của phần email mà không trả ra ngoài, ví dụ lỗi xét quy tắc.
	mail     *emailMetrics    // Số đo đếm của phần email.
	// directory hỏi cây nhóm của Agent Management; nil khi chưa khai địa chỉ.
	directory am.GroupDirectoryServiceClient
	// wake đánh thức vòng giao sau giao dịch ghi dòng khớp hoặc đổi quy tắc. Đệm 1: nhiều tín hiệu gộp làm một.
	wake chan struct{}
}

// StoreOption đổi một mặc định của Store.
type StoreOption func(*storeOptions)

// storeOptions gom các giá trị mà StoreOption đặt, trước khi Store được dựng.
type storeOptions struct {
	now     func() time.Time      // Đồng hồ của phần email.
	log     *slog.Logger          // Nơi ghi lỗi không trả ra ngoài.
	metrics prometheus.Registerer // Nơi đăng ký số đo của phần email.
	// directory hỏi cây nhóm của quy tắc theo nhóm.
	directory am.GroupDirectoryServiceClient
}

// WithClock thay đồng hồ của phần email, mặc định time.Now. Test dùng nó để tua giờ.
func WithClock(now func() time.Time) StoreOption { return func(o *storeOptions) { o.now = now } }

// WithLogger đặt logger của Store. Mặc định bỏ mọi dòng log, cho lệnh vận hành và test không cần đọc log.
func WithLogger(log *slog.Logger) StoreOption { return func(o *storeOptions) { o.log = log } }

// WithMetrics đăng ký số đo đếm của phần email vào reg. Mặc định một registry riêng không ai đọc.
func WithMetrics(reg prometheus.Registerer) StoreOption {
	return func(o *storeOptions) { o.metrics = reg }
}

// NewStore gắn pool và bộ ghi kiểm toán của tiến trình.
//
// Tham số:
//   - db:       pool tới edr_alert_management bằng role runtime. Bên gọi đóng.
//   - recorder: bộ ghi kiểm toán của dịch vụ hoặc của lệnh vận hành.
//   - options:  đồng hồ, logger và nơi đăng ký số đo, khi khác mặc định.
func NewStore(db *sql.DB, recorder *audit.Recorder, options ...StoreOption) *Store {
	o := storeOptions{now: time.Now, log: slog.New(slog.DiscardHandler), metrics: prometheus.NewRegistry()}
	for _, option := range options {
		option(&o)
	}
	return &Store{
		db: db, recorder: recorder, now: o.now, log: o.log,
		mail: newEmailMetrics(o.metrics), wake: make(chan struct{}, 1), directory: o.directory,
	}
}

// Apply cộng một bản tin vào hồ sơ và ghi vị trí đọc trong một giao dịch
// (06.19 mục 3.3). Gọi lại với cùng bản tin không làm thay đổi gì thêm.
//
// Tham số:
//   - ctx: huỷ thì giao dịch bị huỷ, bản tin sẽ được giao lại.
//   - at:  toạ độ của bản ghi và vị trí tiến trình đang giữ.
//   - m:   bản tin từ alertcontract.Decode, đã kiểm đủ giới hạn.
//
// Trả Created, Updated hoặc Duplicate. Ba loại lỗi, bên gọi xử lý khác nhau:
//   - ErrPositionMoved: không ghi gì. Đóng consumer rồi vào lại group.
//   - Lỗi mà isPermanent trả true (SQLSTATE lớp 22, 23): chuyển sang Reject.
//   - Lỗi khác: tạm thời. Thử lại, không bỏ qua.
func (s *Store) Apply(ctx context.Context, at Position, m alertcontract.Message) (Result, error) {
	var result Result
	var mail emailOutcome
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if result, mail, err = s.merge(ctx, tx, m, at.BrokerTime); err != nil {
			return err
		}
		return advance(ctx, tx, at)
	})
	if err != nil {
		return "", err
	}
	s.afterEmail(mail) // Sau commit: lần thử lại của một giao dịch huỷ không được đếm.
	return result, nil
}

// Reject lưu nguyên byte một bản ghi không xử lý được và dời vị trí đọc qua nó,
// trong một giao dịch (06.19 mục 3.5). Nhờ vậy bản ghi hỏng không chặn các cảnh
// báo sau nó, và vẫn còn đủ dữ liệu để xử lý lại khi đã sửa lỗi.
//
// Tham số:
//   - ctx:  huỷ thì giao dịch bị huỷ, bản ghi sẽ được giao lại.
//   - at:   toạ độ của bản ghi và vị trí tiến trình đang giữ.
//   - r:    bản ghi gốc. Key, header và value được chép nguyên.
//   - code: một mã trong recordcontract.ErrorCodes hoặc CodeDatabaseRejected.
//
// Đọc lại cùng bản ghi thì không tạo dòng thứ hai. Trả ErrPositionMoved như
// Apply; mọi lỗi khác bên gọi phải thử lại, vì bỏ qua là mất hẳn bản ghi.
func (s *Store) Reject(ctx context.Context, at Position, r *kgo.Record, code string) error {
	headers, err := encodeHeaders(r.Headers)
	if err != nil {
		return err
	}
	// Bản ghi xoá (tombstone) của Kafka có value nil. pgx đổi nil thành NULL và
	// cột payload từ chối NULL, nên phải ghi chuỗi rỗng.
	payload := r.Value
	if payload == nil {
		payload = []byte{}
	}
	sum := sha256.Sum256(payload)
	return s.inTx(ctx, func(tx *sql.Tx) error {
		// key nil được giữ là NULL, để lúc xử lý lại vẫn phân biệt được bản ghi
		// không có key với bản ghi có key rỗng.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO alert_reject (topic, partition, record_offset, error_code, record_key, headers, payload, payload_sha256, rejected_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
			ON CONFLICT DO NOTHING`,
			at.Topic, at.Partition, at.Offset, code, r.Key, headers, payload, sum[:]); err != nil {
			return fmt.Errorf("lưu bản ghi hỏng: %w", err)
		}
		return advance(ctx, tx, at)
	})
}

// StoredPosition trả offset kế tiếp cần đọc của một partition theo PostgreSQL.
// Partition chưa từng đọc thì tạo dòng với vị trí 0, để bước ghi vị trí của
// Apply luôn có dòng để so.
//
// Tham số:
//   - ctx:       hạn của lần đọc.
//   - topic:     topic đang đọc.
//   - partition: partition vừa được Redpanda giao.
//
// Trả lỗi khi không đọc được kho; bên gọi thử lại, không tự đoán vị trí.
func (s *Store) StoredPosition(ctx context.Context, topic string, partition int32) (int64, error) {
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO alert_position (topic, partition, next_offset) VALUES ($1, $2, 0) ON CONFLICT DO NOTHING`,
		topic, partition); err != nil {
		return 0, fmt.Errorf("tạo vị trí đọc: %w", err)
	}
	var next int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT next_offset FROM alert_position WHERE topic = $1 AND partition = $2`,
		topic, partition).Scan(&next); err != nil {
		return 0, fmt.Errorf("đọc vị trí đọc: %w", err)
	}
	return next, nil
}

// RejectID nhận diện một dòng của alert_reject. Có cả mã băm vì topic bị tạo lại
// thì offset đếm lại từ 0: hai bản ghi khác nhau có thể trùng cả ba số đầu.
type RejectID struct {
	Topic     string   // Topic của bản ghi gốc.
	Partition int32    // Partition của bản ghi gốc.
	Offset    int64    // Offset của bản ghi gốc.
	SHA256    [32]byte // SHA-256 của value.
}

// String in toạ độ và 12 ký tự đầu của mã băm, dùng trong đầu ra của lệnh rejects.
func (id RejectID) String() string {
	return fmt.Sprintf("%s:%d:%d:%x", id.Topic, id.Partition, id.Offset, id.SHA256[:6])
}

// RejectSummary là một dòng của lệnh "rejects list". Không mang nội dung bản
// ghi: một bản ghi có thể tới 1 MiB, và nội dung là dữ liệu chưa kiểm.
type RejectSummary struct {
	RejectID
	Code       string    // Mã lỗi lúc từ chối.
	Size       int       // Số byte của value.
	RejectedAt time.Time // Giờ từ chối, theo đồng hồ PostgreSQL.
}

// ListRejects trả mọi bản ghi hỏng đang chờ, theo thứ tự trên topic. Trả danh
// sách rỗng khi không có bản ghi nào, lỗi khi không đọc được kho.
func (s *Store) ListRejects(ctx context.Context) ([]RejectSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT topic, partition, record_offset, payload_sha256, error_code, octet_length(payload), rejected_at
		FROM alert_reject ORDER BY topic, partition, record_offset, rejected_at`)
	if err != nil {
		return nil, fmt.Errorf("đọc bản ghi hỏng: %w", err)
	}
	defer func() { _ = rows.Close() }() // rows.Err bên dưới đã báo mọi lỗi đọc.
	var out []RejectSummary
	for rows.Next() {
		var r RejectSummary
		var sum []byte
		if err := rows.Scan(&r.Topic, &r.Partition, &r.Offset, &sum, &r.Code, &r.Size, &r.RejectedAt); err != nil {
			return nil, fmt.Errorf("đọc một bản ghi hỏng: %w", err)
		}
		copy(r.SHA256[:], sum) // Ràng buộc của bảng bảo đảm đúng 32 byte.
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc bản ghi hỏng: %w", err)
	}
	return out, nil
}

// CountRejects trả số bản ghi hỏng đang chờ, cho metric edr_alert_rejects_waiting.
func (s *Store) CountRejects(ctx context.Context) (int64, error) {
	var n int64
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM alert_reject`).Scan(&n); err != nil {
		return 0, fmt.Errorf("đếm bản ghi hỏng: %w", err)
	}
	return n, nil
}

// RetryReject cho một bản ghi hỏng đi lại đường của bản tin thường và xoá nó
// khỏi alert_reject, trong một giao dịch (06.19 mục 3.5). Không đụng tới vị trí
// đọc: vị trí là của consumer đang chạy.
//
// Tham số:
//   - ctx: huỷ thì giao dịch bị huỷ, bản ghi vẫn còn trong alert_reject.
//   - id:  dòng cần xử lý, lấy từ ListRejects.
//
// Trả kết quả như Apply. Trả ErrRejectGone khi dòng không còn. Trả
// *alertcontract.RecordError khi bản đang chạy vẫn chưa đọc được bản ghi, hoặc
// lỗi của PostgreSQL; hai trường hợp này dòng được giữ nguyên.
func (s *Store) RetryReject(ctx context.Context, id RejectID) (Result, error) {
	var result Result
	var mail emailOutcome
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		// Xoá trước rồi mới xử lý: DELETE khoá dòng, nên hai người chạy lệnh cùng
		// lúc thì chỉ một người lấy được. Lỗi ở bước sau huỷ cả giao dịch và dòng
		// trở lại. Không dùng SELECT … FOR UPDATE vì nó đòi quyền UPDATE, mà bản
		// ghi gốc không được phép sửa.
		record := &kgo.Record{Topic: id.Topic, Partition: id.Partition, Offset: id.Offset}
		var headers []byte
		err := tx.QueryRowContext(ctx, `
			DELETE FROM alert_reject
			WHERE topic = $1 AND partition = $2 AND record_offset = $3 AND payload_sha256 = $4
			RETURNING record_key, headers, payload`,
			id.Topic, id.Partition, id.Offset, id.SHA256[:]).Scan(&record.Key, &headers, &record.Value)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrRejectGone
		}
		if err != nil {
			return fmt.Errorf("lấy bản ghi hỏng: %w", err)
		}
		if record.Headers, err = decodeHeaders(headers); err != nil {
			return err
		}
		m, err := alertcontract.Decode(record)
		if err != nil {
			return err
		}
		// Bản ghi đi lại không còn giờ broker, nên topic_at là NULL.
		result, mail, err = s.merge(ctx, tx, m, time.Time{})
		return err
	})
	if err != nil {
		return "", err
	}
	s.afterEmail(mail)
	return result, nil
}

// RecordRetry ghi một dòng kiểm toán cho cả lần chạy "rejects retry" (06.19 mục
// 9.2). Lệnh gọi trước khi xử lý bản ghi đầu tiên: không ghi được dấu vết thì
// không được làm.
//
// Tham số:
//   - ctx:     hạn của lần ghi.
//   - actor:   người chạy lệnh, dạng "cli:<UID>".
//   - waiting: số bản ghi sắp xử lý.
//
// Trả audit.ErrWrite khi không ghi được.
func (s *Store) RecordRetry(ctx context.Context, actor string, waiting int) error {
	details, err := json.Marshal(map[string]int{"records": waiting})
	if err != nil {
		return fmt.Errorf("dựng bằng chứng xử lý lại: %w", err)
	}
	return s.recorder.Record(ctx, s.db, audit.Event{
		EventType:  "alert_reject",        // Nhóm việc trên bản ghi hỏng.
		ActorType:  "operator",            // Người vận hành chạy lệnh trên máy chủ.
		ActorID:    actor,                 // UID hệ điều hành, không có phiên Console.
		Action:     "alert.retry_rejects", // Cho bản ghi hỏng đi lại đường nhận.
		ObjectType: "alert_reject",        // Tác động lên bảng bản ghi hỏng.
		Outcome:    "success",             // Yêu cầu được chấp nhận; kết quả từng bản ghi in ra màn hình.
		Details:    details,               // Số bản ghi lúc bắt đầu.
		RequestID:  uuid.New(),            // Lệnh không đi qua API Gateway nên tự sinh.
	})
}

// Purged là số dòng một lần Purge đã xoá.
type Purged struct {
	Alerts  int64 `json:"alerts"`  // Cảnh báo quá hạn lưu. Bảng con bị xoá theo, không tính vào đây.
	Rejects int64 `json:"rejects"` // Bản ghi hỏng quá 30 ngày mà không ai xử lý.
}

// more cho biết có thể còn dòng quá hạn, vì lần này đã chạm trần một đợt.
func (p Purged) more() bool { return p.Alerts == purgeBatch || p.Rejects == purgeBatch }

// Purge xoá một đợt cảnh báo quá hạn lưu và bản ghi hỏng quá 30 ngày (06.19 mục
// 4 "Hạn lưu"). Có xoá thì ghi một dòng kiểm toán trong cùng giao dịch; không
// ghi được thì không xoá gì.
//
// Tham số:
//   - ctx:       huỷ thì giao dịch bị huỷ.
//   - retention: hạn lưu tính từ lần nhận bản tin gần nhất. So hoàn toàn bằng
//     đồng hồ PostgreSQL, vì last_received_at cũng do nó ghi.
//
// Trả số dòng đã xoá. Bên gọi gọi tiếp khi Purged.more là true.
func (s *Store) Purge(ctx context.Context, retention time.Duration) (Purged, error) {
	var out Purged
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		// Bản ghi hỏng trước, cảnh báo sau: cùng thứ tự khoá với RetryReject. Ngược
		// lại thì hai bên có thể chờ nhau và PostgreSQL phải huỷ một bên.
		n, err := deleteRows(ctx, tx, `
			WITH expired AS MATERIALIZED (
				SELECT topic, partition, record_offset, payload_sha256 FROM alert_reject
				WHERE rejected_at < now() - make_interval(secs => $1) ORDER BY rejected_at LIMIT $2)
			DELETE FROM alert_reject r USING expired e
			WHERE (r.topic, r.partition, r.record_offset, r.payload_sha256) = (e.topic, e.partition, e.record_offset, e.payload_sha256)`,
			rejectRetention.Seconds(), purgeBatch)
		if err != nil {
			return fmt.Errorf("xoá bản ghi hỏng quá hạn: %w", err)
		}
		out.Rejects = n
		// SKIP LOCKED: cảnh báo đang được SOC đổi trạng thái hay đang nhận bản
		// tin thì để đợt sau, không bắt người dùng chờ. MATERIALIZED buộc
		// PostgreSQL chọn dòng đúng một lần; không có nó, câu con có thể chạy
		// lại và xoá quá số dòng của một đợt.
		n, err = deleteRows(ctx, tx, `
			WITH expired AS MATERIALIZED (
				SELECT alert_id FROM alert WHERE last_received_at < now() - make_interval(secs => $1)
				ORDER BY last_received_at LIMIT $2 FOR UPDATE SKIP LOCKED)
			DELETE FROM alert USING expired WHERE alert.alert_id = expired.alert_id`,
			retention.Seconds(), purgeBatch)
		if err != nil {
			return fmt.Errorf("xoá cảnh báo quá hạn: %w", err)
		}
		out.Alerts = n
		if out == (Purged{}) {
			return nil
		}
		details, err := json.Marshal(out)
		if err != nil {
			return fmt.Errorf("dựng bằng chứng xoá theo hạn: %w", err)
		}
		return s.recorder.Write(ctx, tx, audit.Event{
			EventType:  "alert_retention", // Nhóm việc hạn lưu.
			ActorType:  "system",          // Dịch vụ tự chạy theo giờ, không ai bấm.
			ActorID:    Name,              // Tên dịch vụ.
			Action:     "alert.purge",     // Xoá theo hạn lưu.
			ObjectType: "alert",           // Một dòng cho cả đợt nên không có ObjectID.
			Outcome:    "success",         // Giao dịch lỗi thì dòng này cũng bị huỷ.
			Details:    details,           // Số dòng đã xoá của từng loại.
			RequestID:  uuid.New(),        // Không có yêu cầu của người dùng nên tự sinh.
		})
	})
	if err != nil {
		return Purged{}, err
	}
	return out, nil
}

// deleteRows chạy một câu DELETE trong tx và trả số dòng đã xoá.
func deleteRows(ctx context.Context, tx *sql.Tx, query string, args ...any) (int64, error) {
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// inTx chạy work trong một giao dịch: work trả nil thì commit, trả lỗi thì huỷ.
// Lỗi của work được trả nguyên để bên gọi phân loại; lỗi mở và commit được bọc
// nhưng vẫn giữ SQLSTATE bên trong.
func (s *Store) inTx(ctx context.Context, work func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Sau Commit thì không làm gì; ở nhánh lỗi đã có lỗi gốc để trả.
	if err := work(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// merge chạy bước 1 tới 5 của giao dịch nhận (06.19 mục 3.3): ghi sổ bản tin, cộng
// bản tin vào hồ sơ, rồi xét quy tắc email (mục 19.1). Mọi phép gộp ở bảng alert và alert_agent chỉ dùng cộng,
// nhỏ nhất, lớn nhất và "đã từng", nên thứ tự bản tin tới không làm đổi kết quả.
// Riêng sự kiện mẫu và đối tượng: quá trần thì bản tin tới trước được giữ.
//
// Tham số:
//   - ctx:     hạn của giao dịch.
//   - tx:      giao dịch do Apply, RetryReject hay việc tạo cảnh báo hệ thống mở.
//   - m:       bản tin đã qua Decode.
//   - topicAt: giờ broker của bản ghi; zero khi bản tin không qua topic.
//
// Trả Duplicate khi bản tin đã có trong sổ; khi đó không đọc ghi gì thêm. emailOutcome nói phần email đã làm gì,
// để bên gọi đếm sau khi commit.
func (s *Store) merge(ctx context.Context, tx *sql.Tx, m alertcontract.Message, topicAt time.Time) (Result, emailOutcome, error) {
	// (1) Sổ bản tin. Ghi trước dòng alert nên khoá ngoại được kiểm lúc commit.
	// Tiến trình khác đang xử lý cùng bản tin thì câu này đợi tới khi nó commit,
	// rồi báo 0 dòng.
	added, err := tx.ExecContext(ctx, `
		INSERT INTO alert_occurrence (occurrence_id, alert_id, event_count, received_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT DO NOTHING`,
		m.OccurrenceID, m.AlertID[:], m.Count)
	if err != nil {
		return "", emailOutcome{}, fmt.Errorf("ghi sổ bản tin: %w", err)
	}
	if n, err := added.RowsAffected(); err != nil {
		return "", emailOutcome{}, fmt.Errorf("ghi sổ bản tin: %w", err)
	} else if n == 0 {
		return Duplicate, emailOutcome{}, nil
	}

	// (2) Hồ sơ cảnh báo. Không đụng tới các cột trạng thái: cảnh báo đã đóng giữ
	// nguyên trạng thái, SOC thấy nó còn tiếp diễn nhờ message_count tăng.
	//
	// Ba cột chỉ dấu để NULL khi bản tin không mang edr.ioc. lists phải là slice khác nil: nil vào
	// PostgreSQL là NULL, mà cảnh báo có chỉ dấu thì cột danh sách không được NULL.
	var (
		iocKind, iocValue sql.NullString
		iocLists          []string
	)
	if m.IoC != nil {
		iocKind, iocValue = sql.NullString{String: m.IoC.Kind, Valid: true}, sql.NullString{String: m.IoC.Value, Valid: true}
		iocLists = append([]string{}, m.IoC.Lists...)
	}
	var (
		created  bool
		severity int16  // Mức của cảnh báo sau khi gộp, cho việc xét quy tắc.
		source   string // Nguồn của cảnh báo sau khi gộp.
	)
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO alert AS a (alert_id, source, rule_id, rule_version, title, description, attack,
		  severity_id, risk_score, entity_fields, entity_value, event_count, message_count, partial,
		  first_seen_at, last_seen_at, created_at, last_received_at, ioc_kind, ioc_value, ioc_lists)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 1, $13, $14, $15, now(), now(), $16, $17, $18)
		ON CONFLICT (alert_id) DO UPDATE SET
		  event_count = a.event_count + EXCLUDED.event_count,
		  message_count = a.message_count + 1,
		  partial = a.partial OR EXCLUDED.partial, -- Đã thiếu một lần thì tổng luôn là "từ N trở lên".
		  first_seen_at = LEAST(a.first_seen_at, EXCLUDED.first_seen_at),
		  last_seen_at = GREATEST(a.last_seen_at, EXCLUDED.last_seen_at),
		  severity_id = GREATEST(a.severity_id, EXCLUDED.severity_id), -- Giữ mức nặng nhất đã thấy.
		  risk_score = GREATEST(a.risk_score, EXCLUDED.risk_score),
		  -- Luật được sửa giữa cửa sổ gộp thì hồ sơ theo nội dung của phiên bản cao nhất.
		  title = CASE WHEN EXCLUDED.rule_version > a.rule_version THEN EXCLUDED.title ELSE a.title END,
		  description = CASE WHEN EXCLUDED.rule_version > a.rule_version THEN EXCLUDED.description ELSE a.description END,
		  attack = CASE WHEN EXCLUDED.rule_version > a.rule_version THEN EXCLUDED.attack ELSE a.attack END,
		  entity_fields = CASE WHEN EXCLUDED.rule_version > a.rule_version THEN EXCLUDED.entity_fields ELSE a.entity_fields END,
		  rule_version = GREATEST(a.rule_version, EXCLUDED.rule_version),
		  -- Một cảnh báo luôn nói về một giá trị. Danh sách có giá trị đó có thể thêm giữa chừng: giữ hợp
		  -- của các tên, tên tới trước được giữ khi quá trần.
		  ioc_kind = coalesce(a.ioc_kind, EXCLUDED.ioc_kind),
		  ioc_value = coalesce(a.ioc_value, EXCLUDED.ioc_value),
		  ioc_lists = CASE WHEN EXCLUDED.ioc_lists IS NULL THEN a.ioc_lists ELSE coalesce((
		    SELECT array_agg(u.name ORDER BY u.first) FROM (
		      SELECT name, min(position) AS first
		      FROM unnest(a.ioc_lists || EXCLUDED.ioc_lists) WITH ORDINALITY AS all_names (name, position)
		      GROUP BY name ORDER BY first LIMIT $19) AS u), '{}') END,
		  last_received_at = GREATEST(a.last_received_at, EXCLUDED.last_received_at) -- Đồng hồ PostgreSQL lùi thì cảnh báo không tụt xuống dưới.
		RETURNING message_count = 1, severity_id, source`,
		m.AlertID[:], string(m.Source), m.RuleID, m.RuleVersion, m.Title, m.Description, m.Attacks,
		m.Severity, m.RiskScore, m.EntityFields, m.EntityValue, m.Count, m.Partial,
		m.FirstSeen, m.LastSeen, iocKind, iocValue, iocLists, alertcontract.MaxIndicatorLists).Scan(&created, &severity, &source); err != nil {
		return "", emailOutcome{}, fmt.Errorf("gộp hồ sơ cảnh báo: %w", err)
	}

	if err := mergeAgents(ctx, tx, m); err != nil {
		return "", emailOutcome{}, err
	}
	if err := mergeEvidence(ctx, tx, m); err != nil {
		return "", emailOutcome{}, err
	}
	if err := mergeObservables(ctx, tx, m); err != nil {
		return "", emailOutcome{}, err
	}
	// Xét quy tắc sau khi Máy đã gộp, vì thư ghi tên Máy của cả cảnh báo (06.19 mục 19.1).
	mail, err := s.emailStep(ctx, tx, newEmailInput(m, severity, source, topicAt, s.now()))
	if err != nil {
		return "", emailOutcome{}, err
	}
	if created {
		return Created, mail, nil
	}
	return Updated, mail, nil
}

// mergeAgents là bước 3: thêm các bản cài của m vào cảnh báo bằng một câu, dù
// bản tin có 1.000 bản cài. Bản cài đã có thì giữ tên và giờ của lần thấy muộn
// nhất. Danh sách này quyết định ai xem được cảnh báo.
func mergeAgents(ctx context.Context, tx *sql.Tx, m alertcontract.Message) error {
	if len(m.Agents) == 0 {
		return nil // Cảnh báo hệ thống về tài khoản: không gắn với Máy nào.
	}
	n := len(m.Agents)
	ids, groups := make([]uuid.UUID, n), make([]uuid.NullUUID, n)
	names, seen := make([]string, n), make([]time.Time, n)
	for i, a := range m.Agents {
		ids[i], names[i], seen[i] = a.ID, a.Hostname, a.LastSeen
		// Khuôn Phase 1 không ghi nhóm. Lưu NULL chứ không lưu UUID toàn số 0,
		// để điều kiện phân quyền theo nhóm không bao giờ khớp nhầm.
		groups[i] = uuid.NullUUID{UUID: a.GroupID, Valid: a.GroupID != uuid.Nil}
	}
	// GROUP BY vì ON CONFLICT DO UPDATE không cho một câu sửa cùng một dòng hai
	// lần. ORDER BY để hai giao dịch khoá các dòng theo cùng thứ tự.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO alert_agent AS m (alert_id, agent_id, group_id, hostname, last_seen_at)
		SELECT $1, u.agent_id, u.group_id, max(u.hostname), max(u.last_seen_at)
		FROM unnest($2::uuid[], $3::uuid[], $4::text[], $5::timestamptz[]) AS u (agent_id, group_id, hostname, last_seen_at)
		GROUP BY u.agent_id, u.group_id
		ORDER BY u.agent_id, u.group_id
		ON CONFLICT (alert_id, agent_id, group_id) DO UPDATE SET
		  -- Tên theo lần thấy muộn nhất. Hai lần cùng giờ thì lấy tên lớn hơn, để kết quả không phụ thuộc thứ tự.
		  hostname = CASE WHEN (EXCLUDED.last_seen_at, EXCLUDED.hostname) > (m.last_seen_at, m.hostname) THEN EXCLUDED.hostname ELSE m.hostname END,
		  last_seen_at = GREATEST(m.last_seen_at, EXCLUDED.last_seen_at)`,
		m.AlertID[:], ids, groups, names, seen); err != nil {
		return fmt.Errorf("gộp danh sách Máy: %w", err)
	}
	return nil
}

// mergeEvidence là bước 4: thêm sự kiện mẫu của m, dừng ở maxAlertEvents. Phép
// đếm không bị tranh chấp vì bước 2 đã khoá dòng alert. NOT EXISTS bỏ sự kiện đã
// có trước khi LIMIT tính chỗ, nếu không phần đã có sẽ chiếm chỗ của phần mới.
func mergeEvidence(ctx context.Context, tx *sql.Tx, m alertcontract.Message) error {
	if len(m.Evidence) == 0 {
		return nil
	}
	n := len(m.Evidence)
	ids, agents, groups := make([][]byte, n), make([]uuid.UUID, n), make([]uuid.UUID, n)
	times, expires, dispositions := make([]time.Time, n), make([]time.Time, n), make([]sql.NullInt16, n)
	for i, e := range m.Evidence {
		ids[i], agents[i], groups[i], times[i], expires[i] = e.EventID[:], e.AgentID, e.GroupID, e.Time, e.ExpiresAt
		// 0 nghĩa là không có thông tin, lưu NULL. Decode đã chặn giá trị quá smallint.
		dispositions[i] = sql.NullInt16{Int16: int16(e.Disposition), Valid: e.Disposition != 0} // #nosec G115 -- Decode đã giới hạn 0 tới 32767.
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO alert_event (alert_id, event_id, agent_id, group_id, event_time, expires_at, disposition_id)
		SELECT $1, u.* FROM unnest($2::bytea[], $3::uuid[], $4::uuid[], $5::timestamptz[], $6::timestamptz[], $7::smallint[])
		  AS u (event_id, agent_id, group_id, event_time, expires_at, disposition_id)
		WHERE NOT EXISTS (SELECT FROM alert_event e WHERE e.alert_id = $1 AND e.event_id = u.event_id)
		LIMIT greatest(0, $8 - (SELECT count(*) FROM alert_event WHERE alert_id = $1))
		ON CONFLICT DO NOTHING`,
		m.AlertID[:], ids, agents, groups, times, expires, dispositions, maxAlertEvents); err != nil {
		return fmt.Errorf("thêm sự kiện mẫu: %w", err)
	}
	return nil
}

// mergeObservables là bước 5: thêm đối tượng tìm được (IP, tài khoản, tệp, hash)
// của m, dừng ở maxAlertObservables.
func mergeObservables(ctx context.Context, tx *sql.Tx, m alertcontract.Message) error {
	if len(m.Observables) == 0 {
		return nil
	}
	n := len(m.Observables)
	names, types, values := make([]string, n), make([]int16, n), make([]string, n)
	for i, o := range m.Observables {
		names[i], types[i], values[i] = o.Name, int16(o.Type), o.Value // #nosec G115 -- Decode đã giới hạn 1 tới 32767.
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO alert_observable (alert_id, name, type_id, value)
		SELECT $1, u.* FROM unnest($2::text[], $3::smallint[], $4::text[]) AS u (name, type_id, value)
		WHERE NOT EXISTS (SELECT FROM alert_observable o WHERE o.alert_id = $1 AND o.name = u.name AND o.value = u.value)
		LIMIT greatest(0, $5 - (SELECT count(*) FROM alert_observable WHERE alert_id = $1))
		ON CONFLICT DO NOTHING`,
		m.AlertID[:], names, types, values, maxAlertObservables); err != nil {
		return fmt.Errorf("thêm đối tượng: %w", err)
	}
	return nil
}

// advance là bước 6: dời vị trí đọc qua bản ghi at, chỉ khi vị trí trong kho
// đúng bằng giá trị tiến trình đang giữ (06.19 mục 3.4). Chạy cho mọi bản ghi,
// kể cả bản tin trùng và bản ghi hỏng.
//
// Trả ErrPositionMoved khi vị trí đã bị đổi ở nơi khác; bên gọi huỷ giao dịch.
func advance(ctx context.Context, tx *sql.Tx, at Position) error {
	moved, err := tx.ExecContext(ctx, `
		UPDATE alert_position SET next_offset = $3 WHERE topic = $1 AND partition = $2 AND next_offset = $4`,
		at.Topic, at.Partition, at.Offset+1, at.Held)
	if err != nil {
		return fmt.Errorf("ghi vị trí đọc: %w", err)
	}
	n, err := moved.RowsAffected()
	if err != nil {
		return fmt.Errorf("ghi vị trí đọc: %w", err)
	}
	if n != 1 {
		return ErrPositionMoved
	}
	return nil
}

// storedHeader là một header Kafka trong cột alert_reject.headers. Value là
// []byte nên encoding/json tự ghi thành base64, giữ được mọi byte.
type storedHeader struct {
	Key   string `json:"key"`
	Value []byte `json:"value"`
}

// encodeHeaders đổi header của bản ghi sang JSON để lưu cùng bản ghi hỏng.
// Bản ghi không có header thành mảng rỗng.
//
// Tên header có byte không phải UTF-8 hoặc ký tự NUL được thay bằng U+FFFD, vì
// kiểu jsonb từ chối chúng và bản ghi sẽ không bao giờ lưu được. Không mất gì
// khi xử lý lại: hai tên mà hợp đồng dùng chỉ có ký tự ASCII.
func encodeHeaders(in []kgo.RecordHeader) ([]byte, error) {
	out := make([]storedHeader, 0, len(in))
	for _, h := range in {
		key := strings.ReplaceAll(strings.ToValidUTF8(h.Key, "\uFFFD"), "\x00", "\uFFFD")
		out = append(out, storedHeader{Key: key, Value: h.Value})
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("mã hoá header của bản ghi hỏng: %w", err)
	}
	return raw, nil
}

// decodeHeaders đọc lại cột headers để dựng bản ghi Kafka khi xử lý lại. Trả lỗi
// khi cột không phải JSON do encodeHeaders ghi.
func decodeHeaders(raw []byte) ([]kgo.RecordHeader, error) {
	var stored []storedHeader
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, fmt.Errorf("đọc header của bản ghi hỏng: %w", err)
	}
	out := make([]kgo.RecordHeader, len(stored))
	for i, h := range stored {
		out[i] = kgo.RecordHeader{Key: h.Key, Value: h.Value}
	}
	return out, nil
}

// isPermanent cho biết err do chính dữ liệu của bản tin gây ra, thử lại bao
// nhiêu lần cũng vẫn lỗi: SQLSTATE lớp 22 (dữ liệu sai) hoặc 23 (vi phạm ràng
// buộc). Mọi lỗi khác, kể cả thiếu quyền hay thiếu bảng, làm hỏng mọi bản tin
// như nhau nên phải thử lại thay vì bỏ (06.19 mục 3.5).
func isPermanent(err error) bool {
	pg, ok := errors.AsType[*pgconn.PgError](err)
	return ok && (strings.HasPrefix(pg.Code, "22") || strings.HasPrefix(pg.Code, "23"))
}
