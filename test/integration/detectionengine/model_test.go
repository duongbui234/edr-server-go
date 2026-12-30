package detectionengine_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// Sự kiện của kho giả chia thành ba nhóm chặn được, mỗi nhóm một bit trong
// fakeStore.held.
const heldGroups = 3

// fakeStore giả những gì sổ khớp dựa vào ở ClickHouse: giờ ghi kho, mốc an toàn khi
// có INSERT chậm, đồng hồ bị chỉnh lùi, và phạm vi bị chặn. Đồng hồ của nó chạy
// nhanh gấp 1.000 lần để vài giây test phủ được hơn một giờ dữ liệu.
type fakeStore struct {
	mu      sync.Mutex
	began   time.Time                        // Đồng hồ thật lúc bắt đầu test.
	back    time.Duration                    // Tổng các lần đồng hồ kho bị chỉnh lùi.
	writing map[int]time.Time                // INSERT đang chạy và đồng hồ thật lúc nó bắt đầu.
	events  []storedEvent                    // Mọi sự kiện đã hiện ra. Vị trí trong mảng là số của sự kiện.
	held    int                              // Các nhóm đang bị chặn.
	holds   [1 << heldGroups]eventread.Holds // Phạm vi chặn ứng với từng giá trị của held.
	inserts int                              // Số INSERT chậm đã chạy, làm khoá của writing.
}

// storedEvent là một sự kiện trong kho giả.
type storedEvent struct {
	ingest time.Time // Giờ ghi kho, đặt lúc INSERT bắt đầu.
	group  int       // Bit của nhóm chặn được. 0: không bao giờ bị chặn.
}

const (
	storeSpeed     = 1000                   // Đồng hồ kho nhanh gấp bao nhiêu lần đồng hồ thật.
	disturbedFor   = 4 * time.Second        // Giai đoạn gây rối ngắn nhất, tức hơn một giờ của kho.
	disturbedLimit = time.Minute            // Giai đoạn gây rối dài nhất, khi máy chậm chưa tạo đủ tình huống.
	stepEvery      = 900 * time.Millisecond // Khoảng cách giữa hai lần đồng hồ kho bị chỉnh lùi.
	clockStep      = 10 * time.Minute       // Một lần lùi, theo đồng hồ kho nên chỉ là 0,6 giây thật.
	minSteps       = 3                      // Số lần lùi ít nhất để giai đoạn gây rối được coi là đủ.
)

// now trả giờ của kho. Bên gọi giữ mu.
func (s *fakeStore) now() time.Time {
	return mark.Add(time.Since(s.began)*storeSpeed - s.back).Truncate(time.Millisecond)
}

// insert ghi một sự kiện mà INSERT kéo dài hold: giờ ghi kho đặt lúc đầu, dòng chỉ
// hiện ra lúc cuối.
func (s *fakeStore) insert(hold time.Duration) {
	s.mu.Lock()
	id, at := s.inserts, s.now()
	s.inserts++
	s.writing[id] = time.Now()
	s.mu.Unlock()
	time.Sleep(hold)
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.writing, id)
	e := storedEvent{ingest: at}
	if n := len(s.events); n%3 == 0 {
		e.group = 1 << (n / 3 % heldGroups)
	}
	s.events = append(s.events, e)
}

// horizon tính mốc an toàn như view ingest_horizon: giờ hiện tại trừ thời gian đã
// chạy của INSERT cũ nhất. Thời gian chạy không phụ thuộc đồng hồ bị chỉnh.
func (s *fakeStore) horizon() eventread.Horizon {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.horizonAt(s.now())
}

// stepBack chỉnh lùi đồng hồ kho ít nhất by, và đủ để nó nằm dưới below một phút.
// Đọc giờ, tính độ lùi và lùi trong cùng một lần khoá: đồng hồ kho nhanh gấp 1.000
// lần, nên tính trước rồi lùi sau thì bên gọi bị chen ngang 60 ms là hết biên.
//
// Tham số:
//   - below: mốc đồng hồ phải lùi qua.
//   - by:    độ lùi ít nhất.
//
// Trả mốc an toàn đúng tại lúc lùi.
func (s *fakeStore) stepBack(below time.Time, by time.Duration) eventread.Horizon {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	by = max(by, now.Sub(below)+time.Minute)
	s.back += by
	return s.horizonAt(now.Add(-by).Truncate(time.Millisecond))
}

// horizonAt là horizon khi đồng hồ kho đang chỉ now. Bên gọi giữ mu.
func (s *fakeStore) horizonAt(now time.Time) eventread.Horizon {
	safe := now
	for _, since := range s.writing {
		if h := now.Add(-time.Since(since)*storeSpeed - time.Millisecond); h.Before(safe) {
			safe = h.Truncate(time.Millisecond)
		}
	}
	return eventread.Horizon{Safe: safe, StoreNow: now, ShortestRetention: 7 * 24 * time.Hour, LongestRetention: 90 * 24 * time.Hour}
}

// scan trả số của các sự kiện trong lát mà phạm vi holds cho đọc. Lát của khoảng
// "vừa gỡ chặn" chỉ trả sự kiện thuộc các nhóm vừa gỡ.
func (s *fakeStore) scan(holds eventread.Holds, slice eventread.Slice) []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	hidden, only := s.groupsOf(holds), s.groupsOf(slice.Only)
	var found []int
	for n, e := range s.events {
		if !e.ingest.Before(slice.From) && e.ingest.Before(slice.To) && e.group&hidden == 0 && (only == 0 || e.group&only != 0) {
			found = append(found, n)
		}
	}
	return found
}

// groupsOf trả các nhóm mà holds chặn. Bên gọi giữ mu.
func (s *fakeStore) groupsOf(holds eventread.Holds) int {
	for groups, h := range s.holds {
		if h.Equal(holds) {
			return groups
		}
	}
	panic("phạm vi chặn không do test này tạo ra")
}

// fetch đóng vai GetUplinkHolds của Agent Management.
func (s *fakeStore) fetch(context.Context) (eventread.Holds, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.holds[s.held], nil
}

// model là một lượt chạy của TestModel.
type model struct {
	*lab
	ctx      context.Context // Huỷ khi hết giai đoạn gây rối.
	store    *fakeStore
	rules    []uuid.UUID // Bốn luật lọc rồi hai luật đếm.
	editable []uuid.UUID // Luật SOC được sửa nội dung; rỗng là mọi luật. Luật trong gói thì SOC không sửa được.
	mu       sync.Mutex
	problems map[string]int // Lỗi không được phép có, và số lần gặp.
	// clock được giữ bởi việc nào sai khi đồng hồ kho lùi hoặc thẻ giữ việc đổi chủ
	// ngay giữa chừng: stepClockBack, resume và goroutine làm thẻ hết hạn.
	clock sync.Mutex
	steps atomic.Int32 // Số lần đã lùi đồng hồ kho.
}

// check ghi lại lỗi không được phép có. Lỗi do test tự huỷ context thì bỏ qua.
func (m *model) check(where string, err error) {
	if err == nil || m.ctx.Err() != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.problems[where+": "+err.Error()]++
}

// change chạy work trong một giao dịch của role runtime, như trang Luật sẽ làm: lấy khoá trần trước mọi khoá dòng, cùng
// khoá mà SetMode, việc sửa luật và việc áp dụng gói lấy. Thiếu khoá đó thì mô phỏng đổi được chế độ giữa lúc áp dụng gói
// đã đọc trạng thái và lúc nó ghi, điều server thật không cho xảy ra.
func (m *model) change(where string, work func(tx *sql.Tx) error) {
	tx, err := m.runtime.BeginTx(m.ctx, nil)
	if err != nil {
		m.check(where, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	// Chuỗi khoá trùng capsLockSQL của gói ledger; khoá tự nhả khi giao dịch xong.
	if _, err = tx.ExecContext(m.ctx, `SELECT pg_advisory_xact_lock(hashtext('edr.detection.rule_caps'))`); err == nil {
		err = work(tx)
	}
	if err == nil {
		err = tx.Commit()
	}
	m.check(where, err)
}

// all chạy lần lượt các câu SQL với cùng tham số đầu là ID luật.
func (m *model) all(tx *sql.Tx, rule uuid.UUID, queries ...string) error {
	for _, q := range queries {
		if _, err := tx.ExecContext(m.ctx, q, rule); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return nil
}

// edit lưu một phiên bản mới của luật (LLD 06.16 mục 6.2, đoạn "Sửa luật").
func (m *model) edit(rule uuid.UUID) {
	m.change("sửa luật", func(tx *sql.Tx) error {
		return m.all(tx, rule, `SELECT 1 FROM rule WHERE rule_id = $1 FOR NO KEY UPDATE`,
			`INSERT INTO rule_version SELECT v.rule_id, v.version + 1, v.language, v.query, v.every_seconds, v.window_seconds, v.group_by, v.entity_fields,
				v.group_seconds, v.cooldown_seconds, v.severity_id, v.risk_score, v.attack, v.description, v.created_by
				FROM rule_version v JOIN rule r USING (rule_id, version) WHERE v.rule_id = $1`,
			`UPDATE rule SET version = version + 1, change_seq = change_seq + 1 WHERE rule_id = $1`,
			`UPDATE scan_task SET version_since = scan_from, next_run_at = clock_timestamp() WHERE rule_id = $1 AND kind = 'live'`)
	})
}

// pause tạm dừng luật đang chạy.
func (m *model) pause(rule uuid.UUID) {
	m.change("tạm dừng", func(tx *sql.Tx) error {
		return m.all(tx, rule, `UPDATE rule SET mode = 'paused', resume_mode = mode, change_seq = change_seq + 1 WHERE rule_id = $1 AND mode <> 'paused'`,
			`UPDATE scan_task SET state = 'stopped' WHERE rule_id = $1 AND kind = 'live'`)
	})
}

// resume cho luật đang tạm dừng chạy lại từ mốc an toàn và ghi khoảng trống
// "paused" cho đoạn đã nghỉ. Kho vừa lùi đồng hồ thì để lần sau.
func (m *model) resume(rule uuid.UUID) {
	// Mốc an toàn lấy trước giao dịch ghi nó. Đồng hồ kho lùi ở giữa hai việc thì
	// luật nhận mốc của đồng hồ cũ sau khi Rewind đã chạy, và không ai lùi mốc đó nữa.
	m.clock.Lock()
	defer m.clock.Unlock()
	safe := m.store.horizon().Safe
	m.change("chạy lại", func(tx *sql.Tx) error {
		var from time.Time
		err := tx.QueryRowContext(m.ctx, `SELECT t.scan_from FROM rule r JOIN scan_task t USING (rule_id)
			WHERE r.rule_id = $1 AND r.mode = 'paused' AND t.kind = 'live' FOR NO KEY UPDATE`, rule).Scan(&from)
		if errors.Is(err, sql.ErrNoRows) || err == nil && safe.Before(from) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := m.all(tx, rule, `UPDATE rule SET mode = resume_mode, resume_mode = NULL, change_seq = change_seq + 1 WHERE rule_id = $1`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(m.ctx, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to)
			VALUES (gen_random_uuid(), $1, 'gap', 'paused', 'waiting', $2, $3)`, rule, from, safe); err != nil {
			return err
		}
		_, err = tx.ExecContext(m.ctx, `UPDATE scan_task SET state = 'active', scan_from = $2, version_since = $2, next_run_at = clock_timestamp()
			WHERE rule_id = $1 AND kind = 'live'`, rule, safe)
		return err
	})
}

// turn chạy một lượt của làn, đúng trình tự ở đầu gói ledger. Trả false khi không
// có việc.
//
// Tham số fault(n) cho biết có gây lỗi hay không, xác suất 1/n. Giai đoạn cuối
// truyền hàm luôn trả false.
func (m *model) turn(lane ledger.Lane, fault func(n int) bool) bool {
	lot, err := m.Claim(m.ctx, lane)
	m.check("nhận việc", err)
	if lot == nil {
		return false
	}
	fail := func(slice eventread.Slice, cause error) bool {
		m.check("ghi lỗi", m.Fail(m.ctx, lot, slice, cause))
		return true
	}
	if fault(40) {
		return true // Tiến trình chết ngay sau khi nhận việc.
	}
	holds, seq, err := m.SyncHolds(m.ctx, m.store.fetch)
	if err != nil {
		m.check("lấy phạm vi chặn", err)
		return fail(eventread.Slice{}, err)
	}
	horizon := m.store.horizon()
	slice, err := lot.Slice(horizon)
	if errors.Is(err, ledger.ErrStoreClockBack) {
		m.check("lùi mốc", m.Rewind(m.ctx, lot, horizon.Safe))
		return true
	}
	m.check("chọn lát", err)
	var res eventread.Result
	if !slice.Empty() {
		found := m.store.scan(holds, slice)
		// Luật 2 và luật 5 hỏng trong nửa đầu rồi tự khỏi. Máy chậm chưa đủ mười lần lỗi
		// liền trong nửa đó thì chúng hỏng tiếp, tới khi lát đầu tiên bị bỏ qua.
		if fault(1) {
			early := time.Since(m.store.began) < disturbedFor/2
			for _, r := range lot.Rules {
				if (r.ID == m.rules[2] || r.ID == m.rules[5]) && (early || !m.skipped(r.ID)) {
					return fail(slice, broken)
				}
			}
		}
		switch {
		case fault(15):
			return fail(slice, broken)
		case fault(25):
			return fail(slice, context.DeadlineExceeded)
		case fault(25):
			return fail(slice, eventread.ErrTooHeavy)
		case fault(25): // Đọc gọn: kết quả thiếu.
			slice.Compact, found = true, found[:min(len(found), 3)]
		}
		for i := range lot.Rules {
			if fault(30) {
				res.TooMany = append(res.TooMany, i)
				continue
			}
			for _, n := range found {
				match := hit(fmt.Sprint("ip", n%7), n)
				match.Program = i
				res.Matches = append(res.Matches, match)
			}
		}
		if fault(3) {
			res.Took = 10 * time.Second // Đọc chậm thì lát kế tiếp không dài thêm.
		}
	}
	if fault(40) {
		return true // Chết trước khi ghi.
	}
	if err := m.Commit(m.ctx, lot, seq, slice, res); err != nil {
		if !errors.Is(err, ledger.ErrHoldsChanged) {
			m.check("ghi kết quả", err)
		}
		return fail(slice, err)
	}
	return true
}

// skipped cho biết luật đã có lát bị bỏ qua vì lỗi đủ số lần.
func (m *model) skipped(rule uuid.UUID) bool {
	var found bool
	err := m.admin.QueryRowContext(m.ctx, `SELECT EXISTS (SELECT 1 FROM scan_task WHERE rule_id = $1 AND reason = 'failed')`, rule).Scan(&found)
	m.check("đọc khoảng trống của luật", err)
	return found
}

// stepClockBack chỉnh lùi đồng hồ kho theo đúng trường hợp server tự xử lý được
// (LLD 06.16 mục 4.1): một lượt quét đang chạy thấy bước lùi trước khi đồng hồ
// đuổi kịp mốc. Nó nhận một lô, lùi đồng hồ về trước mốc của lô, rồi gọi Rewind
// bằng chính lô đó, trong khi các bản khác vẫn đang chạy.
//
// Lùi theo giờ mà không xem ai đang quét thì trên máy chậm, 0,6 giây thật có thể
// trôi hết trước khi lượt nào nhìn vào: các bản đang bận, luật có mốc cao đang tạm
// dừng hoặc bị một tiến trình đã chết giữ, hay giai đoạn gây rối vừa hết. Đó là
// bước lùi mà mục 4.1 nói server không tự thấy được, nên sự kiện ghi sau đó bị
// sót đúng theo thiết kế và phép đối chiếu cuối test hỏng.
//
// Tham số patient: còn chờ được một lô đã đuổi kịp đồng hồ, để bước lùi đúng bằng
// clockStep. Khi false thì lô nào cũng được và bước lùi dài thêm cho đủ thấy, để
// máy chậm, nơi luật luôn tụt sau đồng hồ, vẫn có bước lùi.
//
// Trả true khi đã lùi.
func (m *model) stepClockBack(patient bool) bool {
	m.clock.Lock()
	defer m.clock.Unlock()
	lot, err := m.Claim(m.ctx, ledger.Filters) // Chỉ luật đang chạy mới so mốc với mốc an toàn.
	m.check("nhận việc", err)
	if lot == nil {
		lot, err = m.Claim(m.ctx, ledger.Counts)
		m.check("nhận việc", err)
	}
	if lot == nil {
		return false
	}
	var from time.Time // Mốc của lô. Mọi luật trong lô có cùng mốc.
	err = m.admin.QueryRowContext(m.ctx, `SELECT scan_from FROM scan_task WHERE rule_id = $1 AND kind = 'live'`, lot.Rules[0].ID).Scan(&from)
	lag := m.store.horizon().StoreNow.Sub(from) // Lô đang tụt sau đồng hồ kho bao nhiêu.
	if err != nil || patient && lag > clockStep/2 {
		m.check("đọc mốc của lô", err)
		// context.Canceled là lỗi hạ tầng với sổ khớp: trả việc, giữ mốc, không tính lỗi cho luật.
		m.check("trả việc", m.Fail(m.ctx, lot, eventread.Slice{}, context.Canceled))
		return false
	}
	horizon := m.store.stepBack(from, clockStep) // Đồng hồ kho về dưới mốc của lô ít nhất một phút.
	if _, err := lot.Slice(horizon); !errors.Is(err, ledger.ErrStoreClockBack) {
		m.check("thấy bước lùi", fmt.Errorf("lô mốc %v không thấy đồng hồ lùi: %w", from, err))
	}
	// Đồng hồ đã lùi thì Rewind phải chạy xong, kể cả khi giai đoạn gây rối vừa hết.
	m.check("lùi mốc", m.Rewind(context.WithoutCancel(m.ctx), lot, horizon.Safe))
	m.steps.Add(1)
	return true
}

// disturbedEnough cho biết giai đoạn gây rối đã tạo đủ tình huống TestModel phải
// kiểm: đủ số lần lùi đồng hồ, cả hai luật hỏng đã bị bỏ qua lát, và đã có khoảng
// vừa gỡ chặn.
func (m *model) disturbedEnough(t *testing.T) bool {
	t.Helper()
	return m.steps.Load() >= minSteps &&
		m.number(t, `SELECT count(DISTINCT rule_id) FROM scan_task WHERE reason = 'failed' AND rule_id IN ($1, $2)`, m.rules[2], m.rules[5]) == 2 &&
		m.number(t, `SELECT count(*) FROM scan_task WHERE reason = 'released'`) > 0
}

// disturb gây rối trong lúc các bản đang chạy, tới khi context bị huỷ.
func (m *model) disturb(background *sync.WaitGroup) {
	every := func(pause time.Duration, work func(random *rand.Rand)) {
		background.Go(func() {
			random := rand.New(rand.NewPCG(uint64(pause), 7)) // #nosec G404 -- dữ liệu test, hạt giống cố định để dễ chạy lại.
			for m.ctx.Err() == nil {
				time.Sleep(pause) // Chờ thật: test này đo tranh chấp trên PostgreSQL thật.
				work(random)
			}
		})
	}
	sqlEvery := func(pause time.Duration, where, query string) {
		every(pause, func(*rand.Rand) { _, err := m.admin.ExecContext(m.ctx, query); m.check(where, err) })
	}
	every(2*time.Millisecond, func(*rand.Rand) { m.store.insert(0) })
	every(3*time.Millisecond, func(random *rand.Rand) { m.store.insert(time.Duration(random.IntN(8)) * time.Millisecond) })
	every(60*time.Millisecond, func(random *rand.Rand) {
		m.store.mu.Lock()
		m.store.held = random.IntN(1 << heldGroups)
		m.store.mu.Unlock()
	})
	stepped := time.Now() // Lần lùi đồng hồ gần nhất. Chỉ goroutine ngay dưới đọc và ghi.
	every(50*time.Millisecond, func(*rand.Rand) {
		// Chưa lùi được thì 50 ms sau thử lại. Quá hai chu kỳ thì không chờ lô đã đuổi kịp nữa.
		if since := time.Since(stepped); since >= stepEvery && m.stepClockBack(since < 2*stepEvery) {
			stepped = time.Now()
		}
	})
	every(15*time.Millisecond, func(*rand.Rand) { _, err := m.FlushDue(m.ctx); m.check("gửi cooldown", err) })
	editable := m.editable
	if editable == nil {
		editable = m.rules
	}
	every(12*time.Millisecond, func(random *rand.Rand) { m.edit(editable[random.IntN(len(editable))]) })
	every(70*time.Millisecond, func(random *rand.Rand) {
		if rule := m.rules[random.IntN(2)]; random.IntN(2) == 0 {
			m.pause(rule)
		} else {
			m.resume(rule)
		}
	})
	sqlEvery(5*time.Millisecond, "làm việc đến hạn", `UPDATE scan_task SET next_run_at = clock_timestamp()
		WHERE task_id IN (SELECT task_id FROM scan_task WHERE claim_id IS NULL AND state = 'active' FOR UPDATE SKIP LOCKED)`)
	every(25*time.Millisecond, func(*rand.Rand) {
		m.clock.Lock() // Thẻ đổi chủ giữa lúc stepClockBack nhận lô và gọi Rewind thì Rewind không làm gì.
		defer m.clock.Unlock()
		_, err := m.admin.ExecContext(m.ctx, `UPDATE scan_task SET claimed_until = clock_timestamp() - interval '1 second'
			WHERE task_id IN (SELECT task_id FROM scan_task WHERE claim_id IS NOT NULL AND random() < 0.3 FOR UPDATE SKIP LOCKED)`)
		m.check("làm thẻ hết hạn", err)
	})
}

// TestModel chạy 10 bản trên cả ba làn, trong khi kho ghi chậm và lùi đồng hồ, phạm
// vi chặn đổi, luật bị sửa, tạm dừng và hỏng, thẻ hết hạn, tiến trình chết giữa
// chừng. Đồng hồ kho chỉ lùi khi một lượt đang chạy thấy được (stepClockBack), và
// giai đoạn gây rối dài thêm trên máy chậm cho tới khi mọi tình huống đã xảy ra
// (disturbedEnough). Sau đó mọi khoảng trống được quét bù, và hai cam kết ở LLD
// 06.16 mục 1.1 phải đúng với từng sự kiện:
//
//   - Không bỏ sót: mỗi luật có đủ mọi sự kiện trong sổ khớp.
//   - Không báo lặp: tổng số lần đã gửi bằng số dòng sổ khớp.
//
// Bất kỳ lỗi PostgreSQL nào, kể cả deadlock, cũng làm test hỏng.
func TestModel(t *testing.T) {
	for _, tt := range []struct {
		name  string
		mode  string
		daily int // Trần ngày. Thấp thì luật chạm trần cuối và phần còn lại phải nằm trong khoảng trống.
	}{{"bật cảnh báo", "alert", 1 << 30}, {"chạy thử, trần thấp", "trial", 300}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel() // Hai database riêng.
			opts := limits
			opts.AlertMatches, opts.DailyMatches = 1<<30, tt.daily // Kết quả vượt trần mỗi cảnh báo không vào sổ khớp, nên bỏ trần đó để đối chiếu được.
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			m := &model{lab: newLab(t, opts), ctx: ctx, store: &fakeStore{began: time.Now(), writing: map[int]time.Time{}}, problems: map[string]int{}}
			for groups := range m.store.holds {
				var ranges [][2]int64
				for bit := range heldGroups {
					if groups&(1<<bit) != 0 {
						ranges = append(ranges, [2]int64{int64(bit*100 + 1), int64(bit*100 + 100)})
					}
				}
				m.store.holds[groups] = blocked(t, ranges...)
			}
			for i := range 6 {
				m.rules = append(m.rules, m.rule(t, spec{mode: tt.mode, cooldown: 1, window: i / 4 * 600}))
			}

			var background, workers sync.WaitGroup
			var quit atomic.Bool // Bật khi giai đoạn gây rối đã đủ, để các bản dừng.
			m.disturb(&background)
			lanes := []ledger.Lane{ledger.Filters, ledger.Filters, ledger.Counts, ledger.Backfill, ledger.Backfill}
			for w := range 2 * len(lanes) {
				workers.Go(func() {
					random := rand.New(rand.NewPCG(uint64(w), 99)) // #nosec G404 -- như trên.
					for !quit.Load() {
						if !m.turn(lanes[w%len(lanes)], func(n int) bool { return random.IntN(n) == 0 }) {
							time.Sleep(2 * time.Millisecond)
						}
					}
				})
			}
			// Kết quả không được phụ thuộc tốc độ máy: hết disturbedFor mà chưa đủ tình huống
			// thì gây rối tiếp. Quá disturbedLimit thì dừng và các require bên dưới báo thiếu gì.
			for since := time.Duration(0); since < disturbedFor || since < disturbedLimit && !m.disturbedEnough(t); since = time.Since(m.store.began) {
				time.Sleep(20 * time.Millisecond) // Chờ thật: các bản đang chạy trên PostgreSQL thật.
			}
			quit.Store(true)
			workers.Wait()
			// In ra để một lần hỏng trên CI cho biết máy đã kéo giai đoạn gây rối dài tới đâu.
			t.Logf("gây rối %v, đồng hồ kho bị lùi %d lần", time.Since(m.store.began).Round(time.Millisecond), m.steps.Load())
			stop()
			background.Wait()
			m.ctx = t.Context()
			require.Empty(t, m.problems)
			require.Positive(t, m.number(t, `SELECT count(*) FROM scan_task WHERE reason = 'failed'`), "phải có lát bị bỏ qua, nếu không test không kiểm được gì")
			require.Positive(t, m.number(t, `SELECT count(*) FROM scan_task WHERE reason = 'released'`))
			require.GreaterOrEqual(t, m.steps.Load(), int32(minSteps), "phải lùi đồng hồ đủ số lần, nếu không test không kiểm được gì")
			m.finish(t)
			require.Empty(t, m.problems)

			for i, rule := range m.rules {
				require.Equal(t, len(m.store.events), m.matched(t, rule), "luật %d bỏ sót hoặc ghi thừa", i)
				if tt.mode == "alert" {
					require.Equal(t, len(m.store.events), m.sent(t, rule), "luật %d gửi sai số lần", i)
					require.Equal(t, len(m.store.events), m.number(t, `SELECT sum(stored_count) FROM alert_group WHERE rule_id = $1`, rule))
				}
			}
		})
	}
}

// stalledFor là thời gian phần việc quét bù được phép không giảm trước khi coi là kẹt.
const stalledFor = time.Minute

// finish gỡ mọi chặn, cho mọi luật chạy lại, duyệt mọi khoảng trống đang chờ người
// quyết, rồi quét tới khi hết việc và gửi hết phần đang chờ cooldown.
//
// Không đặt hạn cho cả lượt quét bù: gây rối càng lâu thì càng nhiều việc, mà máy chậm vừa gây rối lâu hơn vừa quét chậm
// hơn. Thay vào đó phần dữ liệu còn phải đọc phải giảm đều; đứng yên quá stalledFor là kẹt.
func (m *model) finish(t *testing.T) {
	t.Helper()
	m.store.held = 0
	// Đồng hồ kho chạy thêm hơn 11 phút, qua lần lùi cuối, để resume bên dưới không bị
	// hoãn. Chờ ở đây không che mất lần lùi nào: lần nào cũng đã được Rewind.
	time.Sleep(700 * time.Millisecond)
	for _, rule := range m.rules {
		m.resume(rule)
	}
	_, _, err := m.SyncHolds(m.ctx, m.store.fetch)
	require.NoError(t, err)
	// Luật trong gói bị bỏ rồi trở lại để đoạn đã nghỉ là "đã bỏ qua" (06.16 mục 21.2). Người trực quét bù nó bằng tay.
	m.exec(t, `UPDATE scan_task SET state = 'active', finished_at = NULL WHERE kind = 'gap' AND state = 'skipped' AND reason = 'paused'`)
	last := mark
	for _, e := range m.store.events {
		if e.ingest.After(last) {
			last = e.ingest
		}
	}
	noFault := func(int) bool { return false }
	// left trả số việc còn lại và tổng số giây dữ liệu mà chúng còn phải đọc. Chỉ đếm việc thì không thấy một khoảng dài
	// đang được đọc dần từng lát.
	left := func() (tasks int, seconds float64) {
		require.NoError(t, m.admin.QueryRowContext(m.ctx, `SELECT count(*), COALESCE(sum(extract(epoch FROM COALESCE(scan_to, $1::timestamptz) - scan_from)), 0)
			FROM scan_task WHERE kind = 'gap' AND state <> 'done' OR kind = 'live' AND scan_from <= $1`, last).Scan(&tasks, &seconds))
		return tasks, seconds
	}
	lanes := []ledger.Lane{ledger.Filters, ledger.Counts, ledger.Backfill, ledger.Backfill, ledger.Backfill, ledger.Backfill}
	fewest, least, moved := math.MaxInt, math.Inf(1), time.Now() // Ít nhất từng thấy, và lúc thấy.
	for tasks, seconds := left(); tasks > 0; tasks, seconds = left() {
		if tasks < fewest || seconds < least {
			fewest, least, moved = min(fewest, tasks), min(least, seconds), time.Now()
		}
		require.Less(t, time.Since(moved), stalledFor, "quét bù bị kẹt: còn %d việc, %.0f giây dữ liệu", tasks, seconds)
		// Luật đã qua sự kiện cuối thì dừng: luật hết trần ngày mà chạy tiếp thì mỗi lát
		// lại kéo dài khoảng trống, và vòng này không bao giờ xong.
		m.exec(t, `UPDATE scan_task SET next_run_at = clock_timestamp() - interval '1 second', claim_id = NULL, claimed_until = NULL,
			state = CASE WHEN state = 'waiting' THEN 'active' WHEN kind = 'live' AND scan_from > $1 THEN 'stopped' ELSE state END`, last)
		// Nhiều bản quét cùng lúc như khi server chạy thật, để đợt quét bù dài không chiếm hết giờ của gói test. Mọi bản
		// dừng rồi mới sang vòng sau, vì câu trên bỏ thẻ giữ việc của tất cả.
		var workers sync.WaitGroup
		for _, lane := range lanes {
			workers.Go(func() {
				for range 50 {
					if !m.turn(lane, noFault) {
						return
					}
				}
			})
		}
		workers.Wait()
	}
	for m.passCooldown(t) > 0 {
	}
}
