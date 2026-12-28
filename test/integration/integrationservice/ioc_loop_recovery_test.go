package integrationservice_test

// Các đường sai mà lượt review độc lập của ticket 22 chỉ ra: lời lưu chen vào lượt kéo đang chạy, trần giá trị của bản
// chép, bản chép sau khi đổi URL và việc giao lại.

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/duongbui234/edr-server-go/internal/integrationservice"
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

// Bản chép không giữ quá trần số giá trị: giữ các đối tượng mới nhất, phần cũ đếm vào dropped (06.22 mục 37.4).
func TestIocLoopCapsTheValuesItKeeps(t *testing.T) {
	t.Parallel()
	object := func(id int, age time.Duration, numbers ...int) json.RawMessage {
		values := make([]string, len(numbers))
		for i, n := range numbers {
			values[i] = "'" + sha(n) + "'"
		}
		return taxiisim.Indicator(id, "[file:hashes.'SHA-256' IN ("+strings.Join(values, ",")+")]", time.Now().Add(-age))
	}
	scenario := taxiisim.Scenario{}
	scenario.Objects = append(scenario.Objects, object(1, 3*time.Hour, 1, 2), object(2, 2*time.Hour, 3, 4), object(3, time.Hour, 5, 6))
	p := newPullLab(t, scenario, func(o *integrationservice.IocLoopOptions) { o.MaxMirrorValues = 4 })
	p.run()

	s := p.state()
	require.Empty(t, s.code)
	require.Equal(t, shas(3, 4, 5, 6), p.engine.values(sourceName))
	require.Equal(t, 2, s.dropped)
	var kept int
	p.scan(`SELECT coalesce(sum(cardinality(vals)), 0) FROM ioc_source_object WHERE source_id = $1`, &kept)
	require.Equal(t, 4, kept)

	// Lượt kéo phần mới thêm một đối tượng mới hơn: đối tượng cũ nhất còn lại nhường chỗ.
	later := taxiisim.Scenario{}
	later.Objects = append(later.Objects, object(4, time.Minute, 7, 8))
	p.sim.Set(later)
	p.due()
	p.run()
	p.scan(`SELECT coalesce(sum(cardinality(vals)), 0) FROM ioc_source_object WHERE source_id = $1`, &kept)
	require.Equal(t, 4, kept)
	require.Subset(t, p.engine.values(sourceName), shas(5, 6, 7, 8))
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

	p.engine.breakWith(status.Error(codes.InvalidArgument, "bản giao sai"))
	require.NoError(t, p.loop.Redeliver(t.Context()))
	p.engine.breakWith(nil)
	require.NoError(t, p.loop.Redeliver(t.Context()))
}
