// Package ledger là nơi duy nhất của Detection engine có SQL trên việc quét, sổ
// khớp, cảnh báo đang gộp và outbox. Nó giữ hai cam kết của LLD 06.16 mục 1.1:
//
//   - Không bỏ sót: mốc của luật chỉ dời khi kết quả của lát đã được lưu, trong
//     cùng một giao dịch.
//   - Không báo lặp: mỗi sự kiện chỉ được tính một lần cho mỗi luật và chế độ,
//     dù lát được đọc lại bao nhiêu lần.
//
// Bên gọi không thấy SQL, thẻ giữ việc hay thứ tự khoá. Một lượt chạy:
//
//	lot, err := l.Claim(ctx, lane)            // nil: không có việc
//	holds, seq, err := l.SyncHolds(ctx, fetch)
//	slice, err := lot.Slice(horizon)          // ErrStoreClockBack: gọi Rewind
//	res, err := view.Scan(ctx, programs, slice) // bỏ qua khi slice.Empty()
//	err = l.Commit(ctx, lot, seq, slice, res)
//	if err != nil { err = l.Fail(ctx, lot, slice, err) }
//
// Dừng ở bất kỳ đâu trước khi Commit xong thì không có gì được ghi, và lượt sau
// đọc lại đúng lát đó.
package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/pipe"
)

const (
	lotSize = 100             // Số luật lọc nhiều nhất trong một lô, để một câu truy vấn kho không dài quá.
	holdFor = 2 * time.Minute // Thời gian giữ việc (LLD 06.16 mục 6.1). Dài hơn hai lần đọc kho 30 giây cộng lần ghi; bản đã chết thì sau chừng này bản khác nhận lại.

	minSlice         = time.Second     // Lát ngắn nhất. Vẫn quá nặng thì phải đọc gọn, không chia nhỏ thêm.
	compactSlice     = 5 * time.Minute // Đoạn dài nhất một lần đọc gọn (LLD 06.16 mục 4.2).
	compactJoin      = time.Minute     // Hai lần đọc gọn cách nhau không quá chừng này thuộc cùng một khoảng trống (mục 6.2).
	maxBackfillSlice = 6 * time.Hour   // Lát dài nhất của quét bù.
	quickRead        = 5 * time.Second // Đọc nhanh hơn mức này thì lát kế tiếp dài gấp đôi.

	noisyAlertMatches = 20 // Trần mỗi cảnh báo khi luật đã hết ngân sách ngày (mục 4.2).
	// iocDailyMatches là số kết quả của một IoC trong một ngày phát hiện, trước khi mỗi cảnh báo
	// của nó chỉ còn giữ noisyAlertMatches (06.17 mục 5.4). Thấp hơn trần của cả luật nhiều, vì
	// mọi IoC chung một luật: không có mức này thì một IP công cộng trong danh sách ăn hết phần
	// của các IoC khác.
	iocDailyMatches = 5_000
	previewLimit    = 10_000 // Số kết quả nhiều nhất của một lượt chạy thử (mục 3.2).
	maxScans        = 200    // Số việc quét nhiều nhất Scans trả, để phản hồi không lớn mãi.

	maxFailures     = 10              // Số lần lỗi liên tiếp trước khi bỏ qua lát và ghi khoảng trống (mục 6.3).
	maxRuleBackoff  = 5 * time.Minute // Chờ lâu nhất giữa hai lần thử của luật đang chạy. Câu nhận việc coi giờ hẹn xa hơn mức này là đồng hồ PostgreSQL vừa lùi.
	maxGapBackoff   = time.Hour       // Chờ lâu nhất giữa hai lần thử của một khoảng trống; câu nhận việc dùng như trên.
	clockBackMargin = time.Second     // Mốc an toàn thấp hơn mốc của luật quá mức này là đồng hồ kho vừa bị chỉnh lùi (mục 4.1).
)

// ErrHoldsChanged báo phạm vi bị chặn đã đổi từ lúc đọc kho tới lúc ghi. Không có
// gì được ghi. Kết quả đọc bằng phạm vi cũ mà vẫn được ghi thì mốc nhảy qua phần
// vừa gỡ chặn, và phần đó không ai quét nữa (LLD 06.16 mục 4.6).
var ErrHoldsChanged = errors.New("phạm vi bị chặn đã đổi trong lúc đọc")

// ErrStoreClockBack báo đồng hồ kho vừa bị chỉnh lùi: mốc an toàn nhỏ hơn mốc của
// luật. Bên gọi phải gọi Rewind, nếu không các dòng ghi sau lúc lùi bị bỏ sót.
var ErrStoreClockBack = errors.New("đồng hồ kho bị chỉnh lùi")

// Options là các giới hạn lấy từ cấu hình (LLD 06.16 mục 12). Bên gọi đã kiểm:
// gói này không tự thay giá trị sai bằng mặc định.
type Options struct {
	MaxSlice     time.Duration // Lát dài nhất của luật đang chạy, tròn giây. Dài thì đọc bù nhanh hơn nhưng dễ quá nặng.
	AlertMatches int           // Số kết quả lưu nhiều nhất cho một cảnh báo.
	DailyMatches int           // Số kết quả một ngày phát hiện của một luật trước khi hạ trần mỗi cảnh báo. Gấp đôi số này thì ngừng lưu.
	GroupStart   time.Duration // Giờ trong ngày (UTC) bắt đầu cửa sổ gộp và ngày phát hiện của DailyMatches, thường là alertcontract.DefaultGroupStart.
}

// Ledger ghi và đọc kho của Detection engine. Dùng chung giữa nhiều goroutine và
// nhiều tiến trình được: mọi tranh chấp giải quyết bằng khoá của PostgreSQL.
type Ledger struct {
	db   *sql.DB // Pool role runtime. Role này không sửa được sổ khớp và phiên bản luật.
	opts Options // Các trần, cố định từ lúc khởi động.

	matches  *prometheus.CounterVec // Kết quả mới đã vào sổ khớp, theo chế độ của luật.
	failures *prometheus.CounterVec // Lần luật bị tính lỗi, theo mã của FaultCode.
	// Kết quả mới của luật IoC, theo loại IoC.
	iocMatches *prometheus.CounterVec

	mu         sync.Mutex      // Giữ unsendable: nhiều goroutine gọi Publish được.
	unsendable map[string]bool // ID dòng outbox không gửi nữa (outbox.go). Chỉ ở bộ nhớ, để khởi động lại là thử lại.

	iocs iocCache // Danh sách IoC đã nạp (iocmatch.go), để mỗi giây không đọc lại hàng chục nghìn dòng.
}

// New gắn pool và giới hạn.
//
// Tham số:
//   - db:   pool tới edr_detection_engine bằng role runtime. Bên gọi đóng.
//   - opts: giới hạn đã kiểm lúc đọc cấu hình.
func New(db *sql.DB, opts Options) *Ledger {
	l := &Ledger{
		db: db, opts: opts,
		unsendable: map[string]bool{}, // Ghi vào map nil thì panic ở lần đầu bỏ qua một bản tin.
		matches: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_detection_matches_total",                             // Tên số đo; dashboard và cảnh báo tra theo tên này.
			Help: "Matches newly stored in the match ledger, by rule mode.", // Lời giải thích hiện ở /metrics.
		}, []string{"mode"}), // Nhãn chế độ: khớp của luật chạy thử không lẫn vào khớp sinh cảnh báo.
		failures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_detection_rule_failures_total",             // Tên số đo mà cảnh báo "luật lỗi liên tục" đọc.
			Help: "Failed runs charged to a rule, by error code.", // Lời giải thích hiện ở /metrics.
		}, []string{"code"}), // Nhãn mã lỗi, ít giá trị; thiếu nó thì không biết luật lỗi vì sao.
		iocMatches: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_ioc_matches_total",                                                // Tên số đo trong 06.17 mục 10.
			Help: "Matches of indicators newly stored in the ledger, by indicator kind.", // Lời giải thích hiện ở /metrics.
		}, []string{"kind"}), // Chỉ loại IoC: giá trị làm nhãn thì số đường lên tới 50.000 và lộ danh sách.
	}
	for _, mode := range []string{"trial", "alert"} {
		l.matches.WithLabelValues(mode) // Có mặt với giá trị 0 ngay từ đầu, để lần khớp đầu tiên cũng hiện trong rate().
	}
	for _, kind := range IocKinds() {
		l.iocMatches.WithLabelValues(kind) // Như trên: số 0 có mặt từ đầu.
	}
	return l
}

// Collectors trả các bộ đếm của sổ khớp, để bên gọi đăng ký vào registry của tiến
// trình. Chúng nằm ở đây vì chỉ giao dịch ghi mới biết kết quả nào thật sự mới và
// lượt lỗi nào bị tính cho luật.
func (l *Ledger) Collectors() []prometheus.Collector {
	return []prometheus.Collector{l.matches, l.failures, l.iocMatches}
}

// countFailures cộng n lần luật bị tính lỗi với mã code. n bằng 0 thì không làm gì,
// để mã chưa từng xảy ra không hiện thành một đường toàn số 0.
func (l *Ledger) countFailures(code string, n int) {
	if n > 0 {
		l.failures.WithLabelValues(code).Add(float64(n))
	}
}

// abandonedAfterSQL cho PostgreSQL tự huỷ giao dịch khi bên gọi im lặng quá 30
// giây. Máy chạy dịch vụ mất điện hay mất mạng giữa giao dịch thì PostgreSQL vẫn
// thấy kết nối còn mở và giữ các khoá tới khi TCP báo chết, mặc định hơn 2 giờ.
// Trong lúc đó SKIP LOCKED của Claim bỏ qua các việc ấy dù hạn giữ đã hết, và mọi
// bản khác đứng chờ nếu khoá là hold_snapshot.
//
// Chỉ tính thời gian im lặng giữa hai câu SQL, không tính câu đang chạy.
const abandonedAfterSQL = `SET LOCAL idle_in_transaction_session_timeout = '30s'`

// inTx chạy work trong một giao dịch: work trả nil thì commit, trả lỗi thì huỷ.
//
// Tham số:
//   - ctx:  huỷ thì giao dịch bị huỷ.
//   - work: các câu SQL của giao dịch, chỉ dùng tx.
//
// Trả nguyên lỗi của work để bên gọi còn so được ErrHoldsChanged, hoặc lỗi mở và
// đóng giao dịch.
func (l *Ledger) inTx(ctx context.Context, work func(tx *sql.Tx) error) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Sau Commit thì không làm gì; ở nhánh lỗi đã có lỗi gốc để trả.
	if _, err := tx.ExecContext(ctx, abandonedAfterSQL); err != nil {
		return fmt.Errorf("đặt hạn giao dịch: %w", err)
	}
	if err := work(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// each chạy câu truy vấn và gọi scan cho từng dòng.
//
// Tham số:
//   - q:    giao dịch hoặc pool.
//   - scan: đọc một dòng; trả lỗi thì dừng.
//   - sql, args: câu truy vấn và tham số của nó.
//
// Trả lỗi của truy vấn, của scan, hoặc lỗi giữa chừng. Đọc thiếu dòng mà không
// báo thì bên gọi tưởng đã khoá hết các dòng cần khoá.
func each(ctx context.Context, q querier, scan func(rows *sql.Rows) error, query string, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }() // rows.Err bên dưới đã báo mọi lỗi đọc.
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// querier là phần chung của *sql.DB và *sql.Tx mà each cần.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Transient cho biết cause là lỗi hạ tầng: kho, PostgreSQL hoặc Agent Management
// không trả lời được. Bên gọi chờ một lúc rồi mới nhận việc tiếp, vì việc nào
// cũng sẽ lỗi như nhau. Các lỗi khác là của riêng lô, nhận việc tiếp được ngay.
//
// Lỗi lạ cũng tính là hạ tầng, nên lát được đọc lại mãi thay vì bị bỏ. Vì vậy bên
// đọc kho phải trả đúng eventread.ErrTooHeavy và *eventread.ProgramError: lỗi của
// luật mà trả dạng khác thì luật đứng yên ở lát đó và không có khoảng trống nào.
func Transient(cause error) bool {
	return !errors.Is(cause, ErrHoldsChanged) && FaultCode(cause) == ""
}

// FaultCode trả mã ngắn khi cause là lỗi của luật, của dữ liệu của nó hoặc của lát,
// tức là làm lại y như cũ vẫn lỗi:
//
//	QUERY_INVALID    câu truy vấn hoặc trường thực thể không dịch được
//	CLICKHOUSE_<mã>  kho từ chối câu đã dịch
//	SQLSTATE_<mã>    PostgreSQL từ chối dữ liệu, chỉ lớp 22 và 23
//	TOO_HEAVY        kho không đọc nổi lát; chia nhỏ lát thì có thể được
//
// Trả rỗng với mọi lỗi khác, gồm lỗi khoá, mất kết nối và thiếu quyền. Mã này vào
// cột scan_task.last_error, số đo và log. Thông điệp gốc của các lỗi trên không
// được ghi ra đó, vì nó có thể chép giá trị trong sự kiện hoặc câu người dùng gõ.
func FaultCode(cause error) string {
	if errors.Is(cause, pipe.ErrInvalid) {
		return invalidQueryCode
	}
	if program, ok := errors.AsType[*eventread.ProgramError](cause); ok {
		return "CLICKHOUSE_" + program.Code
	}
	if pg, ok := errors.AsType[*pgconn.PgError](cause); ok && (strings.HasPrefix(pg.Code, "22") || strings.HasPrefix(pg.Code, "23")) {
		return "SQLSTATE_" + pg.Code
	}
	if errors.Is(cause, eventread.ErrTooHeavy) {
		return tooHeavyCode
	}
	return ""
}
