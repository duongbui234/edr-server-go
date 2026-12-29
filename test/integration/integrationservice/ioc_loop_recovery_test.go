package integrationservice_test

// Các đường sai mà lượt review độc lập của ticket 22 chỉ ra: lời lưu chen vào lượt kéo đang chạy, trần của danh sách,
// bản chép sau khi đổi URL và việc giao lại.

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/duongbui234/edr-server-go/internal/taxiisim"
)

// holdFirstRequest giữ yêu cầu đầu tiên tới server TAXII giả cho tới khi test gọi release, để test chen một thao tác
// vào giữa lượt kéo. arrived đóng khi yêu cầu đã tới. fail=true thì yêu cầu bị giữ nhận 401, như server từ chối bí
// mật cũ; false thì nó được trả lời bình thường.
func holdFirstRequest(p *pullLab, fail bool) (arrived <-chan struct{}, release func()) {
	reached, gate := make(chan struct{}), make(chan struct{})
	var once sync.Once
	hold := func(w http.ResponseWriter, _ *http.Request) bool {
		first := false
		once.Do(func() { first = true })
		if !first {
			return false
		}
		close(reached)
		<-gate
		if fail {
			w.WriteHeader(http.StatusUnauthorized)
		}
		return fail
	}
	p.fault.Store(&hold)
	return reached, sync.OnceFunc(func() { close(gate) })
}

// Người khai lưu cấu hình mới trong lúc lượt cũ đang chạy: lời lưu hẹn kéo ngay, và lượt cũ (hỏng hay được) không
// được đẩy lịch đó đi cả một chu kỳ, cũng không ghi lỗi của cấu hình cũ.
func TestIocLoopKeepsTheSaveMadeWhileAPullWasRunning(t *testing.T) {
	t.Parallel()
	for name, fail := range map[string]bool{"lượt cũ hỏng": true, "lượt cũ được": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
			edited := p.edit(p.config())
			edited.Settings.IntervalSeconds = 86400
			p.save(edited)
			arrived, release := holdFirstRequest(p, fail)
			defer release()

			done := make(chan error, 1)
			go func() {
				_, err := p.loop.PullOne(t.Context())
				done <- err
			}()
			<-arrived
			p.save(p.edit(p.config())) // Lưu lại: version tăng, hẹn kéo ngay.
			release()
			require.NoError(t, <-done)

			s := p.state()
			require.False(t, s.claimed)
			require.Empty(t, s.code, "lỗi của cấu hình cũ không phải lỗi của nguồn")
			require.Zero(t, s.failures)
			require.LessOrEqual(t, s.pullIn, 1.0, "lời lưu đã hẹn kéo ngay")
			p.run()
			require.Empty(t, p.state().code)
			require.Equal(t, shas(1), p.engine.values(sourceName))
		})
	}
}

// Lời lưu cũng xoá chuỗi hỏng, để lần hỏng đầu sau khi sửa không phải chờ lâu như lần thứ mười.
func TestSavingASourceForgetsTheBackoff(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.exec(`UPDATE ioc_source_state SET failures = 9`)
	p.save(p.edit(p.config()))
	require.Zero(t, p.state().failures)
}

// Trần của danh sách không được làm mờ ranh giới giữa "bị cắt" và "nguồn đã gỡ". Nguồn chỉ thêm thì không bị giữ;
// nguồn gỡ hay thay hết giá trị đang ở danh sách thì bị giữ, dù danh sách lúc nào cũng đầy (06.17 mục 21.3).
func TestIocLoopTellsACapTrimFromARemoval(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour) // Mốc modified; khối sau mới hơn khối trước.
	// block dựng các chỉ dấu từ from tới to (không kể to) cùng một modified, như một feed đóng dấu cả lô.
	block := func(at time.Duration, from, to int) []json.RawMessage {
		var objects []json.RawMessage
		for n := from; n < to; n++ {
			objects = append(objects, hashIndicator(n, start.Add(at)))
		}
		return objects
	}
	feed := func(blocks ...[]json.RawMessage) taxiisim.Scenario {
		return taxiisim.Scenario{PageSize: 100, Objects: slices.Concat(blocks...)}
	}
	values := func(from, to int) []string {
		var out []string
		for n := from; n < to; n++ {
			out = append(out, sha(n))
		}
		return out
	}
	setup := func(t *testing.T) *pullLab {
		p := newPullLab(t, feed(block(0, 0, 400)))
		p.setCap(p.source, 100)
		p.run()
		require.Equal(t, values(0, 100), p.engine.values(sourceName))
		return p
	}

	t.Run("gỡ giá trị đang ở danh sách thì bị giữ", func(t *testing.T) {
		t.Parallel()
		p := setup(t)
		p.sim.Set(feed(block(0, 75, 400))) // 75 trong 100 giá trị đang ở danh sách bị gỡ, cùng modified với phần còn lại.
		p.dueFull()
		p.run()
		require.EqualValues(t, 75, p.state().held.Int64)
		require.Subset(t, p.engine.values(sourceName), values(0, 75))
	})

	t.Run("chỉ thêm thì không bị giữ, thay hết thì bị giữ", func(t *testing.T) {
		t.Parallel()
		p := setup(t)
		// 500 giá trị mới hơn đẩy cả danh sách cũ ra ngoài trần của danh sách, ở một lượt phần mới.
		p.sim.Set(feed(block(0, 0, 400), block(time.Hour, 1000, 1500)))
		p.due()
		p.run()
		require.False(t, p.state().held.Valid, "trần cắt không phải là nguồn gỡ, held_removing = %d", p.state().held.Int64)
		require.Equal(t, values(1000, 1100), p.engine.values(sourceName))

		// Nguồn đóng dấu giờ mới lên toàn giá trị khác: không giá trị nào đang ở danh sách còn được phát hành.
		p.sim.Set(feed(block(2*time.Hour, 2000, 2500)))
		p.dueFull()
		p.run()
		require.EqualValues(t, 100, p.state().held.Int64)
		require.Subset(t, p.engine.values(sourceName), values(1000, 1100))
	})
}

// Đổi URL sang collection dùng cùng id STIX với modified cũ hơn: bản của collection mới phải thắng, không thì một chỉ
// dấu đã thu hồi ở nguồn cũ làm giá trị của nguồn mới không bao giờ được đối chiếu.
func TestIocLoopReplacesTheMirrorAfterTheURLChanges(t *testing.T) {
	t.Parallel()
	old := hashes(time.Now().Add(-time.Hour), 1, 2)
	old.Objects[0] = json.RawMessage(strings.Replace(string(old.Objects[0]), `"pattern_type"`, `"revoked":true,"pattern_type"`, 1))
	p := newPullLab(t, old)
	p.run()
	require.Equal(t, shas(2), p.engine.values(sourceName))

	// Collection thứ hai trên cùng server.
	moved := func(_ http.ResponseWriter, r *http.Request) bool {
		r.URL.Path = strings.Replace(r.URL.Path, "/other/", taxiisim.CollectionPath, 1)
		return false
	}
	p.fault.Store(&moved)
	p.sim.Set(hashes(time.Now().Add(-48*time.Hour), 1, 2))
	edited := p.edit(p.config())
	edited.Settings.Url = strings.Replace(p.url, taxiisim.CollectionPath, "/other/", 1)
	saved := p.save(edited).GetSource()
	require.Empty(t, p.pull(saved.GetSourceId()).GetErrorCode())
	_, err := p.toggle(saved.GetSourceId(), p.config().GetVersion(), true)
	require.NoError(t, err)
	p.run()

	require.Empty(t, p.state().code)
	require.Equal(t, shas(1, 2), p.engine.values(sourceName))
}

// Giao lại hỏng vì Detection engine chưa lên thì báo lỗi để vòng giao lại thử sớm; lời từ chối vĩnh viễn thì không,
// vì thử lại không đổi được gì.
func TestIocLoopReportsARedeliveryWorthRetrying(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.run()

	p.engine.breakWith(status.Error(codes.Unavailable, "chưa lên"))
	require.Error(t, p.loop.Redeliver(t.Context()))
	require.False(t, p.state().claimed)

	require.Zero(t, p.redeliveryFailures("DETECTION_REJECTED"))
	p.engine.breakWith(status.Error(codes.InvalidArgument, "bản giao sai"))
	require.NoError(t, p.loop.Redeliver(t.Context()))
	// Lỗi vĩnh viễn không được thử lại sớm, nên số đo là chỗ để thấy nó ngoài một dòng log.
	require.EqualValues(t, 1, p.redeliveryFailures("DETECTION_REJECTED"))
	p.engine.breakWith(nil)
	require.NoError(t, p.loop.Redeliver(t.Context()))
}

// PostgreSQL của Integration Service dừng giữa một lượt kéo (dòng cuối bảng ở 06.22 mục 45): lượt đó không giao gì,
// danh sách và mốc còn nguyên; PostgreSQL chạy lại và hạn giữ việc hết thì lượt sau kéo xong.
func TestIocLoopLosesNothingWhenPostgreSQLStopsMidPull(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2, 3))
	p.run()
	before := p.state()
	require.NotEmpty(t, before.mark)

	// Lúc server giả sắp trả trang thứ hai: cấm nối mới vào database của Integration Service rồi cắt mọi phiên đang mở,
	// như khi máy chủ PostgreSQL tắt. Lệnh chạy qua serverDB vì PostgreSQL không cho đóng cửa database đang đứng trong.
	var once sync.Once
	var stopped, cut error // Lỗi của hai lệnh dừng; hook chạy ở goroutine của server giả nên kiểm ở goroutine test.
	ctx := t.Context()
	stop := func(_ http.ResponseWriter, r *http.Request) bool {
		if r.URL.Query().Get("next") != "" {
			once.Do(func() {
				_, stopped = serverDB.ExecContext(ctx, "ALTER DATABASE "+p.database+" ALLOW_CONNECTIONS false")
				_, cut = serverDB.ExecContext(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1", p.database)
			})
		}
		return false // Server giả vẫn trả trang như thường: chỉ database hỏng.
	}
	p.sim.Set(hashes(time.Now(), 1, 2, 3, 4, 5))
	p.due()
	p.fault.Store(&stop)

	claimed, err := p.loop.PullOne(ctx)

	require.NoError(t, stopped)
	require.NoError(t, cut)
	require.NoError(t, err, "việc đã nhận trước khi database dừng")
	require.True(t, claimed)
	require.Equal(t, shas(1, 2, 3), p.engine.values(sourceName), "không ghi được bản chép thì không giao gì")

	// PostgreSQL chạy lại. Bỏ các kết nối rỗi đã bị cắt để câu đọc kế không nhận phải kết nối chết.
	_, err = serverDB.ExecContext(ctx, "ALTER DATABASE "+p.database+" ALLOW_CONNECTIONS true")
	require.NoError(t, err)
	p.fault.Store(nil)
	for _, db := range []*sql.DB{p.runtime, p.admin} {
		db.SetMaxIdleConns(0) // Đóng mọi kết nối đang rỗi.
		db.SetMaxIdleConns(2) // Trả về mặc định của database/sql.
	}
	left := p.state()
	require.Equal(t, before.mark, left.mark, "mốc không được dời")
	require.True(t, left.claimed, "không ghi được thì không nhả được việc")
	p.idle() // Hạn giữ còn thì chưa ai nhận lại.

	p.exec(`UPDATE ioc_source_state SET claimed_until = clock_timestamp() - interval '1 second' WHERE claim_id IS NOT NULL`)
	p.run()

	done := p.state()
	require.Empty(t, done.code)
	require.NotEqual(t, before.mark, done.mark)
	require.False(t, done.claimed)
	require.Equal(t, shas(1, 2, 3, 4, 5), p.engine.values(sourceName))
}

// redeliveryFailures đọc số lần giao lại hỏng theo mã ở reason; 0 khi chưa có.
func (p *pullLab) redeliveryFailures(reason string) float64 {
	p.t.Helper()
	families, err := p.registry.Gather()
	require.NoError(p.t, err)
	for _, family := range families {
		if family.GetName() != "edr_ioc_source_redelivery_failures_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "reason" && label.GetValue() == reason {
					return metric.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}
