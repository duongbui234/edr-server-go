package integrationservice_test

// Trần của lượt đọc và của bản chép không được biến thành "nguồn đã gỡ" (06.22 mục 37.4, 39.4): giá trị danh sách đang
// giữ ở lại chừng nào nguồn còn phát hành, còn lần gỡ thật vẫn được áp.

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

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

// listed đếm 1 khi listed_values của nguồn chứa mọi giá trị trong values.
func (p *pullLab) listed(values []string) int {
	p.t.Helper()
	return p.number(`SELECT count(*) FROM ioc_source_state WHERE source_id = $1 AND listed_values @> $2::text[]`,
		p.source, values)
}

func TestIocLoopKeepsWhatTheReadCapDropped(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	old, newer := block(start, 0, 8), block(start.Add(2*time.Hour), 8, 20)
	between := block(start.Add(time.Hour), 100, 108)
	p := newPullLab(t, feed(old, newer), func(o *integrationservice.IocLoopOptions) { o.MaxReadObjects = 20 })
	p.run()
	require.Equal(t, span(0, 20), p.engine.values(sourceName))

	// Nguồn chỉ thêm 8 chỉ dấu, đẩy 8 chỉ dấu cũ nhất ra ngoài trần của lượt đọc.
	p.sim.Set(feed(old, between, newer))
	p.dueFull()
	p.run()
	require.False(t, p.state().held.Valid)
	require.Equal(t, slices.Concat(span(0, 20), span(100, 108)), p.engine.values(sourceName))

	// Gỡ thật một chỉ dấu cũ trong lúc vẫn vượt trần thì nó vẫn ra khỏi danh sách.
	p.sim.Set(feed(old[1:], between, newer))
	p.dueFull()
	p.run()
	require.Equal(t, slices.Concat(span(1, 20), span(100, 108)), p.engine.values(sourceName))
}

func TestIocLoopKeepsListedValuesReissuedUnderNewIDs(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	p := newPullLab(t, feed(block(start, 0, 20)), func(o *integrationservice.IocLoopOptions) { o.MaxMirrorValues = 40 })
	p.run()
	require.Equal(t, span(0, 20), p.engine.values(sourceName))

	// Tám giá trị được phát lại bằng đối tượng mới, cùng lúc 40 giá trị mới hơn lấp đầy trần.
	var reissued []json.RawMessage
	for n := range 8 {
		reissued = append(reissued, carrying(t, 100+n, start.Add(time.Hour), time.Time{}, n))
	}
	p.sim.Set(feed(block(start, 8, 20), reissued, block(start.Add(2*time.Hour), 200, 240)))
	p.dueFull()
	p.run()

	require.False(t, p.state().held.Valid)
	require.Subset(t, p.engine.values(sourceName), span(0, 20))
}

func TestIocLoopTakesTheNewVersionOfAnObjectBeyondTheCap(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	rest := block(start, 10, 20)
	p := newPullLab(t, feed([]json.RawMessage{carrying(t, 1, start, time.Time{}, 0, 1)}, rest),
		func(o *integrationservice.IocLoopOptions) { o.MaxMirrorValues = 20 })
	p.run()
	require.Equal(t, slices.Concat(span(0, 2), span(10, 20)), p.engine.values(sourceName))

	// Phiên bản mới của đối tượng 1 cho hết hạn cả hai giá trị, mà bản thân nó nằm ngoài trần của bản chép.
	expired := carrying(t, 1, start.Add(time.Hour), time.Now().Add(-time.Hour), 0, 1)
	p.sim.Set(feed([]json.RawMessage{expired}, rest, block(start.Add(2*time.Hour), 200, 240)))
	p.dueFull()
	p.run()

	require.False(t, p.state().held.Valid)
	got := p.engine.values(sourceName)
	require.NotContains(t, got, sha(0))
	require.NotContains(t, got, sha(1))
	require.Subset(t, got, span(10, 20))
}

func TestIocLoopRemembersWhatAHeldDeliveryAdded(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	p := newPullLab(t, feed(block(start, 0, 4)))
	p.run()

	p.sim.Set(feed(block(start, 3, 4), block(start.Add(time.Hour), 4, 6)))
	p.dueFull()
	p.run()
	require.True(t, p.state().held.Valid, "mất 3 trong 4")
	require.Equal(t, 1, p.listed(span(3, 6)), "giá trị mới đã vào danh sách dù phần gỡ còn giữ")

	// Xác nhận xong thì listed_values đúng là nội dung vừa giao, kể cả khi trước đó nó lệch.
	p.exec(`UPDATE ioc_source_state SET listed_values = $2::text[] WHERE source_id = $1`, p.source, span(0, 1))
	_, err := p.confirm(p.held())
	require.NoError(t, err)
	require.Equal(t, 1, p.listed(span(3, 6)))
	require.Zero(t, p.listed(span(0, 1)))

	// Lượt giao lại cũng nhớ: nó có thể thêm vào danh sách những giá trị của một lượt giao đã hỏng.
	p.exec(`UPDATE ioc_source_state SET listed_values = '{}' WHERE source_id = $1`, p.source)
	require.NoError(t, p.loop.Redeliver(t.Context()))
	require.Equal(t, 1, p.listed(span(3, 6)))
}

func TestIocLoopLeavesAListedValueWithItsLatestExpiry(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	short := carrying(t, 1, start, time.Now().Add(2*time.Hour), 0)
	long := carrying(t, 2, start.Add(time.Hour), time.Now().Add(200*time.Hour), 0)
	p := newPullLab(t, feed([]json.RawMessage{short, long}),
		func(o *integrationservice.IocLoopOptions) { o.MaxMirrorValues = 4 })
	p.run()
	require.Equal(t, span(0, 1), p.engine.values(sourceName))

	// Lượt kéo phần mới đẩy cả hai ra ngoài trần: chỉ đối tượng có hạn muộn nhất còn mang giá trị.
	p.sim.Set(feed(block(start.Add(2*time.Hour), 200, 210)))
	p.due()
	p.run()

	var until time.Time
	p.scan(`SELECT max(valid_until) FROM ioc_source_object
		WHERE source_id = $1 AND '`+sha(0)+`' = ANY(vals)`, &until)
	require.WithinDuration(t, time.Now().Add(200*time.Hour), until, time.Hour)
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

// Lượt giao lại chỉ thêm, nên giá trị nguồn đang thiếu vẫn ở trong danh sách và vẫn phải được nhớ.
func TestIocLoopKeepsListedValuesThroughARestoreDelivery(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	old, newer, newest := block(start, 0, 20), block(start.Add(time.Hour), 100, 120), block(start.Add(2*time.Hour), 120, 140)
	p := newPullLab(t, feed(old, newer), func(o *integrationservice.IocLoopOptions) { o.MaxMirrorValues = 40 })
	p.run()

	p.sim.Set(feed(newer, newest)) // Nguồn tạm thiếu 0 tới 19, đúng lúc Detection engine không trả lời.
	p.engine.breakWith(status.Error(codes.Unavailable, "tạm ngừng"))
	p.dueFull()
	p.run()
	p.engine.breakWith(nil)
	require.NoError(t, p.loop.Redeliver(t.Context()))

	p.hourly(feed(old)) // Nguồn đăng lại.
	require.False(t, p.state().held.Valid)
	require.Subset(t, p.engine.values(sourceName), span(0, 20))
}

// Lần giao bị giữ không gỡ gì; nguồn đăng lại đủ thì đợt giữ phải tự thả, kể cả khi bản chép đã đầy giá trị mới.
func TestIocLoopReleasesAHoldWhenTheValuesReturn(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	old := block(start, 0, 20)
	p := newPullLab(t, feed(old), func(o *integrationservice.IocLoopOptions) { o.MaxMirrorValues = 40 })
	p.run()

	p.night(feed(old[15:]))
	require.True(t, p.state().held.Valid)
	p.hourly(feed(block(start.Add(time.Hour), 100, 140)))
	p.hourly(feed(old[:15]))

	require.False(t, p.state().held.Valid)
	require.Subset(t, p.engine.values(sourceName), span(0, 20))
}

func TestIocLoopReadsARevocationBeyondTheReadCap(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	p := newPullLab(t, feed(block(start, 0, 10)), func(o *integrationservice.IocLoopOptions) { o.MaxReadObjects = 20 })
	p.run()

	// Chỉ dấu 0 bị thu hồi, cùng lúc 25 chỉ dấu mới hơn đẩy bản thu hồi ra ngoài trần của lượt đọc.
	revoked := []json.RawMessage{revoke(t, 0, start.Add(time.Hour))}
	p.sim.Set(feed(revoked, block(start, 1, 10), block(start.Add(2*time.Hour), 200, 225)))
	p.dueFull()
	p.run()

	require.False(t, p.state().held.Valid)
	got := p.engine.values(sourceName)
	require.NotContains(t, got, sha(0))
	require.Subset(t, got, span(1, 10))
}

func TestIocLoopKeepsValuesReissuedBeyondTheReadCap(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	later := block(start.Add(2*time.Hour), 8, 20)
	p := newPullLab(t, feed(block(start, 0, 8), later), func(o *integrationservice.IocLoopOptions) { o.MaxReadObjects = 20 })
	p.run()

	// Tám giá trị cũ nhất được phát lại bằng id mới, giữ modified cũ: bản mới nằm ngoài trần, bản cũ không còn.
	var reissued []json.RawMessage
	for n := range 8 {
		reissued = append(reissued, carrying(t, 100+n, start, time.Time{}, n))
	}
	p.sim.Set(feed(reissued, later, block(start.Add(3*time.Hour), 200, 208)))
	p.dueFull()
	p.run()

	require.False(t, p.state().held.Valid)
	require.Subset(t, p.engine.values(sourceName), span(0, 20))
}

// Hai đối tượng cùng mang một giá trị đang giữ: một cái bị thu hồi thì cái còn lại vẫn giữ giá trị ở danh sách.
func TestIocLoopKeepsEveryCarrierOfAListedValue(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	first := carrying(t, 1, start, time.Now().Add(100*time.Hour), 0)
	second := carrying(t, 2, start.Add(time.Hour), time.Now().Add(200*time.Hour), 0)
	p := newPullLab(t, feed([]json.RawMessage{first, second}),
		func(o *integrationservice.IocLoopOptions) { o.MaxMirrorValues = 4 })
	p.run()
	p.hourly(feed(block(start.Add(2*time.Hour), 200, 210))) // Đẩy cả hai ra ngoài trần.

	var gone map[string]any
	require.NoError(t, json.Unmarshal(second, &gone))
	gone["revoked"], gone["modified"] = true, start.Add(3*time.Hour).UTC().Format(time.RFC3339Nano)
	revoked, err := json.Marshal(gone)
	require.NoError(t, err)
	p.hourly(feed([]json.RawMessage{revoked}))

	require.Contains(t, p.engine.values(sourceName), sha(0))
}
