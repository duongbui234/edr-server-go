package iocread_test

// Đọc theo từng đối tượng cho bản chép của nguồn TAXII (LLD 06.22 mục 39.4).

import (
	"encoding/json"
	"fmt"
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

	got, unreadable := iocread.Objects(objects, 100, nil)

	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	require.Zero(t, unreadable)
	require.Equal(t, []iocread.Object{
		{
			ID: "indicator--1", Modified: day.Add(24 * time.Hour), ValidUntil: time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC),
			Description: "Mới hơn", Values: []iocread.Value{{Value: md5Value, Kind: "md5"}}, Skipped: []string{iocread.IPInternal},
		},
		{ID: "indicator--2", Modified: day.Add(24 * time.Hour), Revoked: true, Skipped: []string{iocread.Revoked}},
		{ID: "indicator--3", Modified: day, Skipped: []string{iocread.PatternType}},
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

	got, unreadable := iocread.Objects(objects, 100, nil)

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

	got, unreadable := iocread.Objects(objects, 100, nil)

	require.Zero(t, unreadable)
	require.Len(t, got, 1)
	require.Equal(t, []iocread.Value{{Value: "203.0.113.9", Kind: "ip"}, {Value: "198.51.100.7", Kind: "ip"}}, got[0].Values)
}

// Trần số giá trị giữ các đối tượng mới nhất; phần cũ hơn chỉ còn số đếm, kể cả đối tượng nhỏ đứng sau đối tượng
// không vừa.
func TestObjectsKeepsTheNewestValuesUpToTheLimit(t *testing.T) {
	object := func(n int, modified, pattern string) json.RawMessage {
		return indicator(pattern, map[string]any{"id": fmt.Sprintf("indicator--%d", n), "modified": modified})
	}
	two := func(a, b int) string {
		return fmt.Sprintf("[ipv4-addr:value = '203.0.113.%d' OR ipv4-addr:value = '203.0.113.%d']", a, b)
	}
	objects := []json.RawMessage{
		object(1, "2026-12-21T00:00:00Z", "[ipv4-addr:value = '203.0.113.1']"),
		object(2, "2026-12-23T00:00:00Z", two(2, 3)),
		object(3, "2026-12-22T00:00:00Z", two(4, 5)),
	}

	got, unreadable := iocread.Objects(objects, 3, nil)

	require.Zero(t, unreadable)
	require.Len(t, got, 3)
	require.Equal(t, "indicator--2", got[0].ID)
	require.Len(t, got[0].Values, 2)
	require.Zero(t, got[0].Over)
	for _, over := range got[1:] {
		require.Empty(t, over.Values, over.ID)
	}
	require.Equal(t, []int{2, 1}, []int{got[1].Over, got[2].Over})
}

// Mục vượt trần chỉ còn mang giá trị được xin giữ, mỗi giá trị một lần, trừ khi mục sau đặt hạn muộn hơn.
func TestObjectsKeepTheAskedValuesBeyondTheCap(t *testing.T) {
	object := func(id int, modified, validUntil, pattern string) json.RawMessage {
		until := ""
		if validUntil != "" {
			until = `,"valid_until":"` + validUntil + `"`
		}
		return json.RawMessage(fmt.Sprintf(`{"type":"indicator","spec_version":"2.1","id":"indicator--%d","modified":%q,`+
			`"pattern_type":"stix","pattern":%q%s}`, id, modified, pattern, until))
	}
	address := func(n int) string { return fmt.Sprintf("[ipv4-addr:value = '203.0.113.%d']", n) }
	kept := map[string]bool{"203.0.113.2": true, "203.0.113.3": true}
	objects := []json.RawMessage{
		object(1, "2026-12-25T00:00:00Z", "", address(1)),                     // Trong trần.
		object(2, "2026-12-24T00:00:00Z", "", address(2)),                     // Được xin giữ, không đặt hạn.
		object(3, "2026-12-23T00:00:00Z", "", address(2)),                     // Bản lặp không hạn: thôi.
		object(4, "2026-12-22T00:00:00Z", "2027-01-05T00:00:00Z", address(2)), // Hạn do nguồn đặt: giữ.
		object(5, "2026-12-21T00:00:00Z", "2027-01-02T00:00:00Z", address(2)), // Hạn sớm hơn: thôi.
		object(6, "2026-12-20T00:00:00Z", "", address(3)),                     // Giá trị xin giữ thứ hai.
		object(7, "2026-12-19T00:00:00Z", "", address(4)),                     // Không ai xin.
	}

	got, unreadable := iocread.Objects(objects, 1, map[string]bool{})
	require.Zero(t, unreadable)
	require.Len(t, got, len(objects))
	for _, over := range got[1:] {
		require.Empty(t, over.Values, over.ID)
	}

	// Trần 3: một giá trị trong trần, rồi hai mục vượt trần còn mang được.
	got, _ = iocread.Objects(objects, 3, kept)
	carried := map[string]int{}
	for _, o := range got {
		carried[o.ID] = len(o.Values)
	}
	require.Equal(t, map[string]int{
		"indicator--1": 1, "indicator--2": 1, "indicator--3": 1, "indicator--4": 1,
		"indicator--5": 0, "indicator--6": 1, "indicator--7": 0,
	}, carried)
}
