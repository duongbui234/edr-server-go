package iocread_test

// Đọc theo từng đối tượng cho bản chép của nguồn TAXII (LLD 06.22 mục 39.4).

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/iocread"
)

// Mỗi id một mục, lấy phiên bản mới nhất; chỉ dấu bị bỏ vẫn có mục kèm lý do, để bản chép biết phiên bản mới đã làm
// giá trị cũ mất hiệu lực.
func TestObjectsKeepsOneEntryPerID(t *testing.T) {
	const address = "[ipv4-addr:value = '203.0.113.9']"
	id := func(n int) map[string]any {
		return map[string]any{"id": fmt.Sprintf("indicator--%d", n)}
	}
	newer := "2026-12-21T00:00:00Z"
	objects := []json.RawMessage{
		indicator(address, id(1)),
		indicator(fmt.Sprintf("[file:hashes.MD5 = '%s' OR ipv4-addr:value = '10.0.0.1']", md5Value), id(1),
			map[string]any{"modified": newer, "name": "Mới hơn", "valid_until": "2027-03-01T00:00:00Z"}),
		indicator(address, id(2)),
		indicator(address, id(2), map[string]any{"modified": newer, "revoked": true}),
		indicator(address, id(3), map[string]any{"pattern_type": "yara"}),
		json.RawMessage(`{"type":"identity","id":"identity--1"}`),
	}

	got, unreadable, ok := iocread.Objects(objects, 100)

	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	require.True(t, ok)
	require.Zero(t, unreadable)
	require.Equal(t, []iocread.Object{
		{
			ID: "indicator--1", Modified: day.Add(24 * time.Hour), ValidUntil: time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC),
			Description: "Mới hơn", Values: []iocread.Value{{Value: md5Value, Kind: "md5"}}, Skipped: map[string]int{iocread.IPInternal: 1},
		},
		{ID: "indicator--2", Modified: day.Add(24 * time.Hour), Revoked: true, Skipped: map[string]int{iocread.Revoked: 1}},
		{ID: "indicator--3", Modified: day, Skipped: map[string]int{iocread.PatternType: 1}},
	}, got)
}

// Đối tượng hỏng mà đọc được id có mục Bad, để lượt kéo toàn bộ không xoá bản tốt đang giữ; không đọc được id thì chỉ
// đếm. Bản tốt cùng lượt thắng bản hỏng.
func TestObjectsMarksBrokenObjects(t *testing.T) {
	const address = "[ipv4-addr:value = '203.0.113.9']"
	id := func(n int) map[string]any {
		return map[string]any{"id": fmt.Sprintf("indicator--%d", n)}
	}
	objects := []json.RawMessage{
		indicator(address, id(1), map[string]any{"modified": "hôm qua"}),
		indicator(address, id(2), map[string]any{"valid_until": "0000-01-01T00:00:00Z"}),
		indicator(address, id(3), map[string]any{"type": 7}),
		indicator(address, id(4), map[string]any{"modified": "hôm qua"}),
		indicator(address, id(4)),
		indicator(address, map[string]any{"id": "indicator--\u0000"}),
		json.RawMessage(`42`),
	}

	got, unreadable, ok := iocread.Objects(objects, 100)

	require.True(t, ok)
	require.Equal(t, 2, unreadable)
	bad := map[string]bool{}
	for _, o := range got {
		bad[o.ID] = o.Bad
		require.Equal(t, o.Bad, len(o.Values) == 0, o.ID)
	}
	require.Equal(t, map[string]bool{"indicator--1": true, "indicator--2": true, "indicator--3": true, "indicator--4": false}, bad)
}

// Hai chỉ dấu chung id và modified mà khác mẫu: không biết bản nào đúng nên gộp giá trị của cả hai.
func TestObjectsMergesSameVersionWithDifferentPatterns(t *testing.T) {
	objects := []json.RawMessage{
		indicator("[ipv4-addr:value = '203.0.113.9']"),
		indicator("[ipv4-addr:value = '203.0.113.9' OR ipv4-addr:value = '198.51.100.7']"),
	}

	got, unreadable, ok := iocread.Objects(objects, 100)

	require.True(t, ok)
	require.Zero(t, unreadable)
	require.Len(t, got, 1)
	require.Equal(t, []iocread.Value{{Value: "203.0.113.9", Kind: "ip"}, {Value: "198.51.100.7", Kind: "ip"}}, got[0].Values)
}

// Vượt trần số giá trị thì không trả mục nào: cắt bớt sẽ làm giá trị bị cắt trông như nguồn đã gỡ. Đúng trần thì đủ.
func TestObjectsRefusesMoreValuesThanTheLimit(t *testing.T) {
	object := func(n int, pattern string) json.RawMessage {
		return indicator(pattern, map[string]any{"id": fmt.Sprintf("indicator--%d", n)})
	}
	two := func(a, b int) string {
		return fmt.Sprintf("[ipv4-addr:value = '203.0.113.%d' OR ipv4-addr:value = '203.0.113.%d']", a, b)
	}
	// Ba giá trị cộng theo mục: mục thứ hai mang lại một giá trị của mục đầu vẫn được tính, như bản chép tính.
	objects := []json.RawMessage{object(1, two(1, 2)), object(2, "[ipv4-addr:value = '203.0.113.1']")}

	got, unreadable, ok := iocread.Objects(objects, 3)
	require.True(t, ok)
	require.Zero(t, unreadable)
	require.Len(t, got, 2)

	got, _, ok = iocread.Objects(objects, 2)
	require.False(t, ok)
	require.Nil(t, got)
}

// Một mẫu "IN" hàng chục nghìn giá trị không phải chuỗi không bị trần số chuỗi chặn. Lý do bỏ phải được đếm, không giữ
// mỗi giá trị một phần tử: nhiều đối tượng như vậy làm hết bộ nhớ.
func TestObjectsCountsSkippedValuesByReason(t *testing.T) {
	const numbers = 20_000
	pattern := "[file:hashes.MD5 IN (1" + strings.Repeat(",1", numbers-1) + ")]"

	got, unreadable, ok := iocread.Objects([]json.RawMessage{indicator(pattern)}, 100)

	require.True(t, ok)
	require.Zero(t, unreadable)
	require.Len(t, got, 1)
	require.Empty(t, got[0].Values)
	require.Equal(t, map[string]int{iocread.ValueInvalid: numbers}, got[0].Skipped)
}

// Hai bản cùng id và modified gộp lại quá 1.000 giá trị, số nhiều nhất bản chép nhận cho một đối tượng: cả lượt đọc bị
// từ chối, không cắt bớt.
func TestObjectsRefusesAMergedObjectWithTooManyValues(t *testing.T) {
	version := func(from, to int) json.RawMessage {
		values := make([]string, 0, to-from)
		for n := from; n < to; n++ {
			values = append(values, fmt.Sprintf("'%032x'", n))
		}
		return indicator("[file:hashes.MD5 IN (" + strings.Join(values, ",") + ")]")
	}

	got, _, ok := iocread.Objects([]json.RawMessage{version(0, 600), version(600, 1000)}, 100_000)
	require.True(t, ok, "đúng 1.000 thì nhận")
	require.Len(t, got, 1)
	require.Len(t, got[0].Values, 1000)

	got, _, ok = iocread.Objects([]json.RawMessage{version(0, 600), version(600, 1001)}, 100_000)
	require.False(t, ok)
	require.Nil(t, got)
}
