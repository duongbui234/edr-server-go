package detectionengine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/pipe"
)

// clockBackMessage là dòng log khi mốc của mọi luật được đưa về trước, dùng chung
// cho vòng quét, vòng canh đồng hồ và việc đổi chế độ.
const clockBackMessage = "đồng hồ kho sự kiện vừa bị chỉnh lùi, đưa mốc của mọi luật về trước"

const (
	// filterLanes là số goroutine chạy luật lọc (LLD 06.16 mục 9). Hai goroutine để
	// một luật đang đọc bù hoặc đang lỗi không làm trễ các luật còn lại.
	filterLanes = 2
	// countLanes là số goroutine chạy luật đếm (mục 9). Tách khỏi luật lọc vì câu đếm
	// đọc cả ngữ cảnh của cửa sổ, nặng hơn nhiều: chạy chung thì một luật đếm chậm làm
	// cảnh báo tức thời tới muộn. Một goroutine giới hạn số câu nặng chạy cùng lúc.
	countLanes = 1
	// historyLanes là số goroutine đọc dữ liệu cũ: quét bù khoảng trống và chạy thử
	// (mục 9). Một goroutine dùng chung cho cả hai (takeTurns): mỗi tiến trình chạy nhiều
	// nhất một câu đọc dữ liệu cũ cùng lúc.
	historyLanes = 1
	// indicatorLanes là số goroutine đối chiếu IoC (06.17 mục 5.1). Chỉ có một luật IoC nên
	// hơn một goroutine không nhanh thêm.
	indicatorLanes = 1
	// idleWait là nhịp hỏi việc khi không có luật nào đến hạn. Luật tức thời đến hạn
	// ở đầu mỗi giây, nên nhịp này cộng thẳng vào độ trễ của cảnh báo.
	idleWait = 200 * time.Millisecond
	// maxRetryWait là thời gian chờ dài nhất giữa hai lần thử khi hạ tầng lỗi (mục 6.3).
	maxRetryWait = 30 * time.Second

	// claimTimeout là hạn của lần nhận việc: một câu SQL ngắn.
	claimTimeout = 10 * time.Second
	// turnTimeout là hạn từ lúc nhận việc tới lúc ghi xong. Cộng releaseTimeout vẫn
	// phải dưới 2 phút giữ việc của sổ khớp: quá mức đó thì bản khác nhận lại lô và
	// lượt này đọc kho cho không. Câu đọc kho tự dừng sau 30 giây ở phía kho, nên hạn
	// này chỉ chạm tới khi có kết nối treo.
	turnTimeout = 90 * time.Second
	// horizonTimeout là hạn hỏi mốc an toàn, lời gọi đầu tiên của lượt tới kho. Ngắn
	// để kho đứt mạng được nhận ra sớm, không phải sau cả turnTimeout.
	horizonTimeout = 10 * time.Second
	// releaseTimeout là hạn ghi lượt lỗi và trả việc.
	releaseTimeout = 10 * time.Second
)

// pace cho vòng quét biết làm gì sau một lượt.
type pace uint8

// Ba kết quả của một lượt.
const (
	rest pace = iota // Không có việc đến hạn: nghỉ idleWait rồi hỏi lại.
	next             // Xong một lượt, kể cả lượt lỗi vì chính luật: có thể còn việc, hỏi ngay.
	down             // Kho, PostgreSQL hoặc Agent Management đang lỗi: việc nào cũng sẽ lỗi như nhau nên chờ tăng dần.
)

// runLane gọi turn liên tục tới khi ctx bị huỷ. Đây là nhịp của một goroutine quét.
//
// Tham số turn chạy trọn một lượt rồi trả về; nó tự ghi log lỗi của mình.
func runLane(ctx context.Context, turn func(context.Context) pace) {
	timer := time.NewTimer(0) // Lượt đầu chạy ngay.
	defer timer.Stop()
	failures := 0 // Số lượt lỗi hạ tầng liên tiếp, quyết định thời gian chờ.
	for {
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		// Kiểm riêng thay vì trả về trong select: còn việc thì hạn chờ bằng 0, đồng hồ và
		// tín hiệu dừng cùng sẵn sàng, và select chọn bừa một bên. Chọn đồng hồ thì dịch
		// vụ đang dừng lại mở thêm một lượt.
		if ctx.Err() != nil {
			return
		}
		var wait time.Duration
		switch turn(ctx) {
		case rest:
			// Không đặt lại failures: PostgreSQL trả lời được chưa có nghĩa là kho sự
			// kiện đã sống lại. Hai goroutine cùng làn cũng thường giữ việc của nhau.
			wait = idleWait
		case next:
			failures = 0
		case down:
			failures++
			wait = ledger.Backoff(failures, maxRetryWait)
		}
		timer.Reset(wait)
	}
}

// takeTurns gộp hai loại việc vào một goroutine: quét bù khoảng trống và chạy thử cùng
// đọc dữ liệu cũ bằng lát dài, nên dùng chung một chỗ để mỗi tiến trình vẫn đọc kho
// nhiều nhất 4 câu cùng lúc (06.16 mục 9).
//
// Mỗi lượt hỏi loại đến phiên trước; loại đó hết việc thì hỏi luôn loại kia. Sau mỗi
// lần hỏi, phiên chuyển sang loại còn lại, nên một lượt thử dài không giữ quét bù đứng
// chờ và ngược lại.
//
// Tham số first và second chạy trọn một lượt của loại việc đó, như scanner.turn.
//
// Trả hàm lượt cho runLane. Hàm này giữ phiên trong biến của nó nên chỉ được một
// goroutine gọi.
func takeTurns(first, second func(context.Context) pace) func(context.Context) pace {
	turns := [2]func(context.Context) pace{first, second}
	due := 0 // Loại đến phiên.
	return func(ctx context.Context) pace {
		for range turns {
			turn := turns[due]
			due = 1 - due
			// Kho đang lỗi (down) thì dừng ở đây: loại kia đọc cùng kho, hỏi thêm chỉ lỗi nữa.
			if result := turn(ctx); result != rest {
				return result
			}
		}
		return rest
	}
}

// scanner chạy các lượt quét của một làn luật (LLD 06.16 mục 6, bước 1 tới 5).
// Nhiều goroutine dùng chung một scanner được: mọi trạng thái nằm trong sổ khớp.
type scanner struct {
	lane    ledger.Lane // Làn việc được nhận: luật lọc, luật đếm hay lượt chạy thử.
	book    *ledger.Ledger
	store   *eventread.Store
	holds   ledger.FetchHolds   // Lấy phạm vi bị chặn từ Agent Management.
	now     func() time.Time    // Đồng hồ tiến trình: eventread dùng để xét ảnh chụp phạm vi chặn còn mới và bỏ dòng hết hạn. Cùng đồng hồ với fetchHolds.
	limit   int                 // M của mục 4.2: số sự kiện nhiều nhất một luật được khớp trong một lát.
	release time.Duration       // Hạn ghi lượt lỗi và trả việc, đã tính phần dành cho lúc dịch vụ dừng.
	took    prometheus.Observer // edr_detection_scan_duration_seconds, nhãn type theo làn.
	compact prometheus.Counter  // edr_detection_compact_reads_total, nhãn type theo làn.
	wake    func()              // Báo vòng gửi outbox có thể vừa có bản tin mới. Không được chặn.
	log     *slog.Logger
}

// turn nhận một lô luật đến hạn, đọc lát kế tiếp của lô và ghi kết quả.
//
// Lỗi sau khi nhận việc đi qua Ledger.Fail: nó giữ mốc, trả việc và tự quyết có
// tính lỗi cho luật không. Dịch vụ dừng giữa lượt cũng đi đường này, để lần chạy
// sau nhận lại việc ngay thay vì chờ hết 2 phút giữ việc.
func (s *scanner) turn(ctx context.Context) pace {
	claimCtx, cancel := context.WithTimeout(ctx, claimTimeout)
	lot, err := s.book.Claim(claimCtx, s.lane)
	cancel()
	if err != nil {
		if ctx.Err() == nil { // Dịch vụ đang dừng thì lỗi huỷ là bình thường.
			s.log.WarnContext(ctx, "chưa nhận được việc quét, sẽ thử lại", "err", err)
		}
		return down
	}
	if lot == nil {
		return rest
	}
	turnCtx, cancel := context.WithTimeout(ctx, turnTimeout)
	defer cancel()
	slice, err := s.scan(turnCtx, lot)
	if err == nil {
		s.wake()
		return next
	}
	return s.fail(ctx, lot, slice, err)
}

// scan chạy bước 2 tới 5 cho lô vừa nhận: phạm vi bị chặn, mốc an toàn, đọc lát,
// ghi kết quả.
//
// Trả lát đã chọn (rỗng khi lỗi trước bước đó) và lỗi để turn đưa vào Ledger.Fail.
// Đồng hồ kho vừa lùi thì đưa mốc của mọi luật về trước và coi như xong lượt.
func (s *scanner) scan(ctx context.Context, lot *ledger.Lot) (eventread.Slice, error) {
	holds, seq, err := s.book.SyncHolds(ctx, s.holds)
	if err != nil {
		return eventread.Slice{}, err
	}
	horizonCtx, cancel := context.WithTimeout(ctx, horizonTimeout)
	horizon, err := s.store.Horizon(horizonCtx) // Sau Claim: hỏi trước thì trông giống đồng hồ kho vừa lùi (mục 6.1).
	cancel()
	if err != nil {
		return eventread.Slice{}, err
	}
	slice, err := lot.Slice(horizon)
	if errors.Is(err, ledger.ErrStoreClockBack) {
		s.log.WarnContext(ctx, clockBackMessage, "horizon", horizon.Safe)
		return eventread.Slice{}, s.book.Rewind(ctx, lot, horizon.Safe)
	}
	if err != nil {
		return eventread.Slice{}, err
	}
	// Xét độ chậm trước khi đọc bù: sau một đợt kho dừng, lượt này có thể đuổi kịp mốc
	// trước khi vòng canh mốc kịp nhìn thấy.
	if lot.MayLag(horizon.StoreNow) {
		// Chỉ ghi log khi lỗi: trả lỗi ra thì Ledger.Fail có thể tính nó cho luật đang quét, và
		// một lần báo không được không đáng làm lượt quét dừng. Vòng canh mốc sẽ báo lại.
		if err := s.book.ReportLag(ctx, horizon); err != nil {
			s.log.WarnContext(ctx, "chưa báo được việc quét đang chậm", "err", err)
		}
	}
	// Read không gọi hàm đọc khi lát rỗng, nên không luật nào bị dịch và tính lỗi khi
	// chưa đọc kho. Lát 1 giây vẫn quá nặng thì nó gọi thêm một lần với lát đọc gọn, và
	// trả lát đó để ghi.
	slice, res, err := lot.Read(horizon, slice, func(part eventread.Slice) (eventread.Result, error) {
		return s.read(ctx, lot, holds, part)
	})
	if err != nil {
		return slice, err
	}
	return slice, s.book.Commit(ctx, lot, seq, slice, res)
}

// read dịch mọi luật của lô rồi chạy chúng trên lát bằng một câu truy vấn; lô của luật IoC
// thì đối chiếu lát với danh sách.
//
// Trả lỗi bọc pipe.ErrInvalid khi có luật không dịch được, hoặc lỗi của
// eventread.View.Scan. Lỗi không chứa câu truy vấn của người dùng.
func (s *scanner) read(ctx context.Context, lot *ledger.Lot, holds eventread.Holds, slice eventread.Slice) (eventread.Result, error) {
	// Luật "Đối chiếu IoC" không có câu truy vấn: nó so sự kiện với danh sách, và luôn đi
	// một mình trong làn của nó.
	ioc := lot.Rules[0].Language == "ioc"
	var (
		programs []pipe.Program
		iocs     map[string]time.Time // Giá trị phải tìm và hạn của nó.
	)
	if ioc {
		var err error
		if iocs, err = s.book.Indicators(ctx, lot); err != nil {
			return eventread.Result{}, err
		}
		if len(iocs) == 0 {
			return eventread.Result{}, nil // Danh sách rỗng: không hỏi kho, chỉ dời mốc.
		}
	} else {
		programs = make([]pipe.Program, len(lot.Rules))
		for i, r := range lot.Rules {
			program, err := compile(r)
			if err != nil {
				return eventread.Result{}, fmt.Errorf("luật %s phiên bản %d: %w", r.ID, r.Version, err)
			}
			programs[i] = program
		}
	}
	// Luật chạy trên mọi nhóm; ai được xem cảnh báo thì Alert Management lọc.
	view, err := eventread.Open(s.store, holds, eventread.Scope{All: true}, s.now())
	if err != nil {
		return eventread.Result{}, fmt.Errorf("mở lượt đọc kho: %w", err)
	}
	if slice.Compact {
		s.compact.Inc() // Đếm mọi lần đọc gọn, kể cả lần lỗi: số này báo đang có tấn công lớn hoặc luật quá rộng.
	}
	start := time.Now()
	var res eventread.Result
	if ioc {
		res, err = view.ScanIocs(ctx, iocs, slice, s.limit)
	} else {
		res, err = view.Scan(ctx, programs, slice, s.limit)
	}
	if err == nil || errors.Is(err, eventread.ErrTooHeavy) {
		// Tính cả lát quá nặng. Bỏ nó ra thì đúng lúc kho chậm nhất, số đo lại đẹp nhất.
		s.took.Observe(time.Since(start).Seconds())
	}
	return res, err
}

// compile dịch truy vấn của luật r. Lỗi nào cũng bọc pipe.ErrInvalid, tức lỗi của
// luật, và chỉ nêu vị trí: thông điệp của pipe chép phần người dùng gõ, không được
// vào log.
func compile(r ledger.Rule) (pipe.Program, error) {
	if r.Language != "pipe" {
		return pipe.Program{}, fmt.Errorf("%w: ngôn ngữ %s chưa chạy được", pipe.ErrInvalid, r.Language)
	}
	query, err := pipe.Parse(r.Query)
	if bad, ok := errors.AsType[*pipe.Error](err); ok {
		return pipe.Program{}, fmt.Errorf("%w: sai ở ký tự %d", pipe.ErrInvalid, bad.Problems[0].Pos+1)
	}
	if err != nil {
		return pipe.Program{}, pipe.ErrInvalid
	}
	// r.Window chọn loại luật: 0 là luật lọc, khác 0 là luật đếm.
	program, err := pipe.Compile(query, r.EntityFields, r.Window)
	if err != nil { // Thông điệp gốc có thể chép tên trường do người dùng gõ.
		return pipe.Program{}, fmt.Errorf("%w: câu không hợp với loại luật hoặc trường thực thể của nó", pipe.ErrInvalid)
	}
	return program, nil
}

// fail ghi lượt lỗi vào sổ khớp, ghi log và chọn nhịp kế tiếp.
//
// Tham số:
//   - ctx:   ctx của vòng quét. Có thể đã bị huỷ vì dịch vụ dừng.
//   - lot:   lô đang giữ.
//   - slice: lát đang đọc, rỗng khi lỗi trước bước chọn lát.
//   - cause: lỗi của lượt.
func (s *scanner) fail(ctx context.Context, lot *ledger.Lot, slice eventread.Slice, cause error) pace {
	// Tách khỏi tín hiệu dừng: ctx đã huỷ thì câu trả việc không chạy được.
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.release)
	defer cancel()
	if err := s.book.Fail(releaseCtx, lot, slice, cause); err != nil {
		s.log.ErrorContext(ctx, "không trả được việc quét, việc tự về hàng chờ sau 2 phút", "err", err)
		return down
	}
	if ctx.Err() != nil {
		return down // Dịch vụ đang dừng, lượt bị huỷ giữa chừng là bình thường.
	}
	if errors.Is(cause, ledger.ErrHoldsChanged) {
		s.log.InfoContext(ctx, "phạm vi bị chặn vừa đổi, đọc lại lát")
		return next
	}
	if code := ledger.FaultCode(cause); code != "" {
		// Chỉ ghi mã: thông điệp gốc có thể chép giá trị trong sự kiện. Lô nhiều luật
		// thì chưa biết luật nào hỏng, sổ khớp cho từng luật chạy riêng ở lượt sau.
		s.log.WarnContext(ctx, "lượt quét lỗi vì luật hoặc lát quá nặng", "code", code, "rules", len(lot.Rules),
			"first_rule_id", lot.Rules[0].ID, "from", slice.From, "to", slice.To)
		return next
	}
	s.log.WarnContext(ctx, "chưa quét được, giữ mốc và thử lại", "err", cause)
	return down
}
