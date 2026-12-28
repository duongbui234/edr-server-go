package integrationservice_test

// Trần của một nguồn IoC (06.22 mục 37.4): quá trần thì cả lượt hỏng TAXII_TOO_LARGE, không cắt bớt. Cắt bớt thì phần bị
// cắt vắng ở lần giao và Detection engine gỡ nó như nguồn đã gỡ.

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/taxiisim"
)

// block dựng các chỉ dấu từ from tới to (không kể to), mỗi cái một SHA-256, cùng một modified.
func block(modified time.Time, from, to int) []json.RawMessage {
	var objects []json.RawMessage
	for n := from; n < to; n++ {
		objects = append(objects, hashIndicator(n, modified))
	}
	return objects
}

// feed dựng kịch bản phục vụ các khối chỉ dấu.
func feed(blocks ...[]json.RawMessage) taxiisim.Scenario {
	return taxiisim.Scenario{PageSize: 100, Objects: slices.Concat(blocks...)}
}

// span trả sha(n) với n từ from tới to (không kể to).
func span(from, to int) []string {
	out := []string{}
	for n := from; n < to; n++ {
		out = append(out, sha(n))
	}
	return out
}

// carrying dựng chỉ dấu số id mang các SHA-256 của numbers; validUntil khác giờ rỗng thì đặt hạn đó.
func carrying(t *testing.T, id int, modified, validUntil time.Time, numbers ...int) json.RawMessage {
	t.Helper()
	values := make([]string, len(numbers))
	for i, n := range numbers {
		values[i] = "'" + sha(n) + "'"
	}
	raw := taxiisim.Indicator(id, "[file:hashes.'SHA-256' IN ("+strings.Join(values, ",")+")]", modified)
	if validUntil.IsZero() {
		return raw
	}
	var object map[string]any
	require.NoError(t, json.Unmarshal(raw, &object))
	object["valid_until"] = validUntil.UTC().Format(time.RFC3339)
	out, err := json.Marshal(object)
	require.NoError(t, err)
	return out
}

// revoke trả bản thu hồi của hashIndicator(n, …) với phiên bản modified.
func revoke(t *testing.T, n int, modified time.Time) json.RawMessage {
	t.Helper()
	var object map[string]any
	require.NoError(t, json.Unmarshal(hashIndicator(n, modified), &object))
	object["revoked"] = true
	out, err := json.Marshal(object)
	require.NoError(t, err)
	return out
}

func TestIocLoopKeepsTheListWhenTheSourceOutgrowsTheObjectCap(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	old := block(start, 0, 20)
	p := newPullLab(t, feed(old), func(o *integrationservice.IocLoopOptions) { o.MaxObjects = 20 })
	p.run() // Đúng trần thì nạp đủ.
	require.Equal(t, span(0, 20), p.engine.values(sourceName))
	before := p.state()
	refused := func() {
		t.Helper()
		s := p.state()
		require.Equal(t, "TAXII_TOO_LARGE", s.code)
		require.Equal(t, before.mark, s.mark)
		require.Equal(t, before.indicators, s.indicators)
		require.False(t, s.held.Valid)
		require.Equal(t, span(0, 20), p.engine.values(sourceName), "không áp một phần")
	}

	// Lượt kéo phần mới chỉ đọc một chỉ dấu, nhưng bản chép sẽ thành 21 đối tượng.
	p.sim.Set(feed(block(start.Add(time.Hour), 100, 101)))
	p.due()
	p.run()
	refused()

	// Nguồn lớn quá trần của lượt đọc: cùng lượt có chỉ dấu mới, một giá trị phát lại bằng id mới và một bản thu hồi.
	gone := []json.RawMessage{revoke(t, 0, start.Add(time.Hour))}
	reissued := []json.RawMessage{carrying(t, 300, start, time.Time{}, 1)}
	p.sim.Set(feed(gone, old[2:], reissued, block(start.Add(2*time.Hour), 200, 205)))
	p.dueFull()
	p.run()
	refused()

	// Nguồn thu lại trong trần thì lượt sau áp cả, kể cả phần gỡ.
	p.sim.Set(feed(gone, old[1:]))
	p.dueFull()
	p.run()
	require.Empty(t, p.state().code)
	require.Equal(t, span(1, 20), p.engine.values(sourceName))
}

func TestIocLoopKeepsTheListWhenTheSourceOutgrowsTheValueCap(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	p := newPullLab(t, feed(block(start, 0, 20)), func(o *integrationservice.IocLoopOptions) { o.MaxValues = 20 })
	p.run()

	// Lượt kéo phần mới đọc một giá trị, nhưng bản chép sẽ thành 21.
	p.sim.Set(feed(block(start.Add(time.Hour), 100, 101)))
	p.due()
	p.run()
	require.Equal(t, "TAXII_TOO_LARGE", p.state().code)
	require.Equal(t, 20, p.state().indicators)
	require.Equal(t, span(0, 20), p.engine.values(sourceName))

	// Riêng lượt đọc đã quá trần giá trị.
	p.sim.Set(feed(block(start, 0, 21)))
	p.dueFull()
	p.run()
	require.Equal(t, "TAXII_TOO_LARGE", p.state().code)
	require.Equal(t, span(0, 20), p.engine.values(sourceName))

	// Lượt kéo toàn bộ đếm sau khi bỏ phần nguồn đã gỡ: thay một giá trị thì bản chép vẫn 20.
	p.sim.Set(feed(block(start, 1, 20), block(start.Add(time.Hour), 100, 101)))
	p.dueFull()
	p.run()
	require.Empty(t, p.state().code)
	require.Equal(t, slices.Concat(span(1, 20), span(100, 101)), p.engine.values(sourceName))
}

// Nguồn thay một phần chỉ dấu: cửa sổ vẫn trong trần, nhưng bản chép cộng phần mới thì quá. Lượt thử lại phải là lượt
// kéo toàn bộ, để phần nguồn đã gỡ rời bản chép ngay chứ không đợi tới đêm trong khi mọi lượt phần mới đều hỏng.
func TestIocLoopPullsEverythingAfterAnIncrementalPullOutgrowsTheCap(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	p := newPullLab(t, feed(block(start, 0, 20)), func(o *integrationservice.IocLoopOptions) { o.MaxObjects = 20 })
	p.run()
	p.exec(`UPDATE ioc_source_state SET next_full_at = clock_timestamp() + interval '20 hours'`) // Kéo đêm còn xa.

	p.sim.Set(feed(block(start, 10, 20), block(start.Add(time.Hour), 100, 110)))
	p.due()
	p.run()
	failed := p.state()
	require.Equal(t, "TAXII_TOO_LARGE", failed.code)
	require.LessOrEqual(t, failed.fullIn, failed.pullIn+1, "lượt thử lại phải kéo toàn bộ")

	// Như thể đã đợi hết thời gian lùi.
	p.exec(`UPDATE ioc_source_state SET next_pull_at = next_pull_at - make_interval(secs => $1),
		next_full_at = next_full_at - make_interval(secs => $1)`, failed.pullIn+1)
	p.run()
	require.Empty(t, p.state().code)
	require.Equal(t, slices.Concat(span(10, 20), span(100, 110)), p.engine.values(sourceName))
}

// Đổi số ngày hiệu lực là đổi cửa sổ của lượt kéo toàn bộ: lượt kế phải là lượt đó, không đợi tới đêm. Đây là cách
// Administrator đưa một nguồn quá trần về trong trần.
func TestIocLoopPullsEverythingAtOnceAfterTheValidityDaysChange(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.run()
	p.exec(`UPDATE ioc_source_state SET next_full_at = clock_timestamp() + interval '20 hours'`)

	// Lưu mà không đổi cửa sổ thì lịch kéo toàn bộ giữ nguyên.
	p.save(p.edit(p.config()))
	require.Greater(t, p.state().fullIn, 3600.0)

	edited := p.edit(p.config())
	edited.Settings.ValidityDays = 30 // Còn xa mốc 7 ngày, nên không bị tính là mất (06.17 mục 21.3).
	p.save(edited)
	require.LessOrEqual(t, p.state().fullIn, 0.0)
	before := p.pulls("full", "ok")
	p.run()
	require.Equal(t, before+1, p.pulls("full", "ok"))
}
