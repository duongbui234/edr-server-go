package detectionengine_test

// Ca G10 của 06.16 mục 28: mô phỏng như TestModel, thêm việc áp dụng phiên bản mới của gói luật, gỡ gói rồi nhập lại,
// trong lúc các bản quét, SOC sửa, tạm dừng, chạy lại, phạm vi chặn đổi và đồng hồ kho lùi.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// minUpgrades là số lần áp dụng được ít nhất để giai đoạn gây rối được coi là đủ: bốn phiên bản là hai vòng một luật bị bỏ
// rồi trở lại.
const minUpgrades = 4

// minRemovals là số vòng gỡ, nhập lại rồi áp dụng ít nhất của ca có gỡ gói.
const minRemovals = 2

// upgradesLimit là giai đoạn gây rối dài nhất của bài này, rộng hơn disturbedLimit của TestModel. Mỗi lần có luật bị đổi
// giữa lúc xem trước và áp dụng thì phải xem lại, nên trên máy đang chạy cả gói test, một lần áp dụng có thể mất 20 giây.
const upgradesLimit = 3 * time.Minute

// upgrade xem trước gói p rồi áp dụng ngay, với mốc an toàn của kho giả, như Administrator làm ở trang Gói luật. Giữ
// m.clock như resume: đồng hồ kho lùi giữa lúc đọc mốc và lúc commit thì không ai lùi mốc đó nữa. Trả lỗi của xem trước
// hay áp dụng; ledger.ErrPreviewStale khi có người đổi luật ở giữa hai việc.
func (m *model) upgrade(p pack) error {
	m.clock.Lock()
	defer m.clock.Unlock()
	file, err := m.PackageFile(m.ctx, p.ref.ID)
	if err != nil {
		return err
	}
	seen, err := m.PreviewPackage(m.ctx, file, p.rules)
	if err != nil {
		return err
	}
	rec := audit.New(detectionengine.Name, slog.New(slog.DiscardHandler), prometheus.NewRegistry())
	_, _, err = m.ApplyPackage(m.ctx, rec, ledger.Author{UserID: uuid.New(), Request: uuid.New()}, "quantri", seen.Token, file, p.rules,
		func(context.Context) (eventread.Horizon, error) { return m.store.horizon(), nil })
	return err
}

// remove gỡ lần nhập đang dùng của gói p, như Administrator làm ở thẻ Gói luật. Không giữ m.clock vì việc gỡ không đọc
// kho sự kiện; khoá trần do chính RemovePackage lấy. Trả lỗi của ledger.
func (m *model) remove(p pack) error {
	rec := audit.New(detectionengine.Name, slog.New(slog.DiscardHandler), prometheus.NewRegistry())
	_, err := m.RemovePackage(m.ctx, rec, ledger.Author{UserID: uuid.New(), Request: uuid.New()}, p.ref.ID, contract.RulePackageApplied)
	return err
}

// TestModelWithRulePackages: ba luật của một gói chạy cùng ba luật SOC trong khi gói liên tục lên phiên bản mới. Mỗi
// luật phải có đủ mọi sự kiện đúng một lần sau khi quét bù, và không câu nào lỗi, kể cả khoá chéo.
//
// Ba ca: "bật cảnh báo" chỉ đổi nội dung luật, nên luật giữ chế độ và mốc, và cảnh báo không sót, không lặp; "bỏ rồi
// trả lại" chạy thử, có thêm hai luật bị bỏ ở phiên bản này và trở lại ở phiên bản sau, để lại đoạn đã bỏ qua mà người
// trực quét bù; "gỡ rồi nhập lại" chạy thử, sau mỗi phiên bản thì gỡ cả gói, nhập lại đúng bản đó rồi áp dụng, nên cả ba
// luật nghỉ rồi trở lại. Ca này không chạy ở chế độ Bật vì luật trở lại sau khi gỡ luôn vào Chạy thử.
func TestModelWithRulePackages(t *testing.T) {
	for _, tt := range []struct {
		name    string
		mode    string
		drops   bool // Luật a và b vắng mặt ở mọi phiên bản lẻ.
		removes bool // Sau mỗi phiên bản mới thì gỡ gói, nhập lại và áp dụng lại.
	}{{name: "bật cảnh báo", mode: "alert"}, {name: "bỏ rồi trả lại", mode: "trial", drops: true}, {name: "gỡ rồi nhập lại", mode: "trial", removes: true}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			opts := limits
			opts.AlertMatches, opts.DailyMatches = 1<<30, 1<<30 // Để đối chiếu được từng sự kiện.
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
			// version dựng phiên bản 3.n.0: a và c đổi mô tả ở mỗi phiên bản, b giữ nguyên nội dung.
			version := func(n int) pack {
				note := fmt.Sprintf("Phiên bản %d.", n)
				a, b, c := packRule("a", note), packRule("b", "Không đổi."), countRule("c", note, 5)
				c.Content.WindowSeconds = 600
				a.Content.CooldownSeconds, b.Content.CooldownSeconds, c.Content.CooldownSeconds = 1, 1, 1
				if tt.drops && n%2 == 1 {
					return newPack([3]uint32{3, uint32(n), 0}, c) // #nosec G115 -- vài trăm phiên bản.
				}
				return newPack([3]uint32{3, uint32(n), 0}, a, b, c) // #nosec G115 -- như trên.
			}
			m.trust(t, rulesKey)
			m.safeAt(mark)
			m.install(t, version(0))
			m.exec(t, `UPDATE rule SET mode = $1, change_seq = change_seq + 1 WHERE package_name = $2`, tt.mode, packName)
			soc := func(window int) uuid.UUID { return m.rule(t, spec{mode: tt.mode, cooldown: 1, window: window}) }
			// Vị trí giữ như TestModel: 0 và 1 bị SOC tạm dừng và chạy lại, 2 và 5 hỏng lúc đầu. Luật a chịu cả hai: SOC tạm
			// dừng nó trong lúc gói bỏ rồi trả lại nó. Luật b thì SOC không đụng, nên lần nào gói bỏ rồi trả lại nó cũng để
			// lại một đoạn nghỉ "đã bỏ qua". Để b ở vị trí 1 thì trên máy chậm, lần nào cũng có một lần tạm dừng chen vào, và
			// bài không bao giờ tạo đủ tình huống.
			first, second, third := soc(0), soc(0), soc(600)
			m.rules = []uuid.UUID{ruleID("a"), first, second, ruleID("b"), ruleID("c"), third}
			m.editable = []uuid.UUID{first, second, third}

			var background, workers sync.WaitGroup
			var quit atomic.Bool
			var upgrades atomic.Int32 // Số lần đã áp dụng được trong lúc gây rối.
			var removals atomic.Int32 // Số vòng gỡ, nhập lại rồi áp dụng đã xong.
			m.disturb(&background)
			background.Go(func() {
				next := version(1)
				delivered := false
				again := false // next là bản vừa gỡ, đang được nhập lại.
				for n := 1; m.ctx.Err() == nil; {
					time.Sleep(20 * time.Millisecond) // Chờ thật: các bản đang chạy trên PostgreSQL thật.
					if !delivered {
						_, err := m.PutPackage(m.ctx, next.content(0))
						m.check("giao gói", err)
						delivered = err == nil
						continue
					}
					err := m.upgrade(next)
					if errors.Is(err, ledger.ErrPreviewStale) {
						continue // Có người vừa đổi luật: xem lại rồi áp dụng.
					}
					m.check("áp dụng gói", err)
					if err != nil {
						continue // Đã ghi vào m.problems; vòng lặp không được đi tiếp như đã áp dụng.
					}
					upgrades.Add(1)
					if tt.removes && !again {
						err := m.remove(next)
						m.check("gỡ gói", err)
						if err == nil {
							time.Sleep(100 * time.Millisecond) // Để các bản đang quét kịp chạm vào lúc gói đã gỡ.
							next.ref.ID = uuid.New()           // Nhập lại đúng tệp đó là một lần nhập mới.
							delivered, again = false, true
							continue
						}
					}
					if again {
						removals.Add(1)
					}
					n++
					next, delivered, again = version(n), false, false
				}
			})
			lanes := []ledger.Lane{ledger.Filters, ledger.Filters, ledger.Counts, ledger.Backfill, ledger.Backfill}
			for w := range 2 * len(lanes) {
				workers.Go(func() {
					random := rand.New(rand.NewPCG(uint64(w), 17)) // #nosec G404 -- dữ liệu test, hạt giống cố định.
					for !quit.Load() {
						if !m.turn(lanes[w%len(lanes)], func(n int) bool { return random.IntN(n) == 0 }) {
							time.Sleep(2 * time.Millisecond)
						}
					}
				})
			}
			// returned đếm đoạn nghỉ đã ghi là bỏ qua, tức số lần một luật rời gói, do bị bỏ hay do gói bị gỡ, rồi trở lại. Lần
			// nào bị SOC tạm dừng chen vào thì không tính; luật b không bị chen nên lần nào cũng tính.
			returned := func() int {
				return m.number(t, `SELECT count(*) FROM scan_task WHERE reason = 'paused' AND state = 'skipped'`)
			}
			// enough cho biết gói đã lên đủ số phiên bản, cùng mọi tình huống của TestModel và của ca này đã xảy ra.
			enough := func() bool {
				return upgrades.Load() >= minUpgrades && m.disturbedEnough(t) && (!tt.drops && !tt.removes || returned() > 0) &&
					(!tt.removes || removals.Load() >= minRemovals)
			}
			for since := time.Duration(0); since < disturbedFor || since < upgradesLimit && !enough(); since = time.Since(m.store.began) {
				time.Sleep(20 * time.Millisecond) // Chờ thật: như TestModel.
			}
			quit.Store(true)
			workers.Wait()
			t.Logf("gây rối %v, lùi đồng hồ %d lần, áp dụng %d lần, gỡ rồi nhập lại %d vòng", time.Since(m.store.began).Round(time.Millisecond),
				m.steps.Load(), upgrades.Load(), removals.Load())
			stop()
			background.Wait()
			m.ctx = t.Context()
			require.Empty(t, m.problems)
			require.GreaterOrEqual(t, upgrades.Load(), int32(minUpgrades), "phải áp dụng đủ số lần, nếu không test không kiểm được gì")
			if tt.drops || tt.removes {
				require.Positive(t, returned(), "phải có luật trở lại sau khi rời gói")
			}
			if tt.removes {
				require.GreaterOrEqual(t, removals.Load(), int32(minRemovals), "phải gỡ rồi nhập lại đủ số vòng")
			}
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
