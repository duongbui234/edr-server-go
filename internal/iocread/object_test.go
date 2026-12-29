package iocread_test

// Đọc đối tượng STIX 2.1 (LLD 06.17 mục 18). Mọi ca đi qua Read, cửa duy nhất mà Detection
// engine (nhập tệp) và Integration Service (nguồn TAXII) dùng.

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/iocread"
)

// Ba mã băm mẫu đủ ba độ dài, không phải băm của tệp rỗng.
const (
	sha256Value = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	sha1Value   = "a94a8fe5ccb19ba61c4c0873d391e987982fbbd3"
	md5Value    = "098f6bcd4621d373cade4e832627b4f6"
)

// indicator dựng một chỉ dấu hợp lệ mang pattern. edit ghi đè hay thêm trường; giá trị nil
// thì bỏ trường đó.
func indicator(pattern string, edit ...map[string]any) json.RawMessage {
	fields := map[string]any{
		"type": "indicator", "spec_version": "2.1", "id": "indicator--0f0e3b2a-7d55-4f4e-9d0e-000000000001",
		"created": "2026-12-20T00:00:00Z", "modified": "2026-12-20T00:00:00Z",
		"pattern": pattern, "pattern_type": "stix", "valid_from": "2026-12-20T00:00:00Z",
	}
	for _, e := range edit {
		for name, value := range e {
			if value == nil {
				delete(fields, name)
				continue
			}
			fields[name] = value
		}
	}
	data, err := json.Marshal(fields)
	if err != nil {
		panic(err) // Chỉ xảy ra khi test dựng giá trị không tuần tự hoá được.
	}
	return data
}

// mispPair dựng khuôn hai vế mà misp-stix xuất cho một IP. end là đầu của kết nối (src cho
// ip-src, dst cho ip-dst), family là ipv4-addr hay ipv6-addr.
func mispPair(end, family, address string) string {
	return fmt.Sprintf("network-traffic:%[1]s_ref.type = '%[2]s' AND network-traffic:%[1]s_ref.value = '%[3]s'", end, family, address)
}

// readAll chạy Read và gom mọi chỉ dấu được nhận.
func readAll(objects ...json.RawMessage) ([]iocread.Indicator, iocread.Report) {
	var accepted []iocread.Indicator
	report := iocread.Read(objects, func(i iocread.Indicator) bool {
		accepted = append(accepted, i)
		return true
	})
	return accepted, report
}

// Một chỉ dấu nối "hoặc" cho ra mỗi nhánh một giá trị đã chuẩn hoá, kèm phiên bản, hạn và
// mô tả của đối tượng.
func TestReadAcceptsAnIndicator(t *testing.T) {
	got, report := readAll(indicator(
		fmt.Sprintf("[file:hashes.'SHA-256' = '%s' OR ipv4-addr:value = '203.0.113.9']", sha256Value),
		map[string]any{"name": "Máy chủ điều khiển", "valid_until": "2027-03-01T00:00:00Z"},
	))

	require.Equal(t, iocread.Report{Indicators: 1}, report)
	require.Equal(t, []iocread.Indicator{{
		Position:    1,
		Modified:    time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
		ValidUntil:  time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC),
		Description: "Máy chủ điều khiển",
		Values:      []iocread.Value{{Value: sha256Value, Kind: "sha256"}, {Value: "203.0.113.9", Kind: "ip"}},
	}}, got)
}

// Mỗi lý do ở bảng 18.2 có mã riêng. Lý do của cả đối tượng thì không chỉ dấu nào được nhận.
func TestReadSkipsWholeIndicators(t *testing.T) {
	const good = "[ipv4-addr:value = '203.0.113.9']"
	deep := func(levels int) string { // levels tầng ngoặc, tầng ngoài cùng là [.
		return "[" + strings.Repeat("(", levels-1) + "ipv4-addr:value = '203.0.113.9'" + strings.Repeat(")", levels-1) + "]"
	}
	cases := []struct {
		name   string
		object json.RawMessage
		code   string
	}{
		{"phần tử là số", json.RawMessage(`7`), "BAD_OBJECT"},
		{"phần tử null", json.RawMessage(`null`), "BAD_OBJECT"},
		{"type không phải chuỗi", indicator(good, map[string]any{"type": 1}), "BAD_OBJECT"},
		{"thiếu id", indicator(good, map[string]any{"id": nil}), "BAD_OBJECT"},
		{"id ngoài ASCII", indicator(good, map[string]any{"id": "indicator--é"}), "BAD_OBJECT"},
		{"id có NUL", indicator(good, map[string]any{"id": "indicator--\x00"}), "BAD_OBJECT"},
		{"id quá 100 ký tự", indicator(good, map[string]any{"id": strings.Repeat("a", 101)}), "BAD_OBJECT"},
		{"thiếu modified", indicator(good, map[string]any{"modified": nil}), "BAD_OBJECT"},
		{"modified sai khuôn", indicator(good, map[string]any{"modified": "hôm qua"}), "BAD_OBJECT"},
		{"modified năm 0000", indicator(good, map[string]any{"modified": "0000-01-01T00:00:00Z"}), "BAD_OBJECT"},
		{"modified thành năm 10000 theo UTC", indicator(good, map[string]any{"modified": "9999-12-31T23:59:59-01:00"}), "BAD_OBJECT"},
		{"revoked là chuỗi", indicator(good, map[string]any{"revoked": "true"}), "BAD_OBJECT"},
		{"thiếu pattern", indicator(good, map[string]any{"pattern": nil}), "BAD_OBJECT"},
		{"pattern là số", indicator(good, map[string]any{"pattern": 5}), "BAD_OBJECT"},
		{"valid_until sai khuôn", indicator(good, map[string]any{"valid_until": "2027-13-01T00:00:00Z"}), "BAD_OBJECT"},
		{"valid_until năm 1969", indicator(good, map[string]any{"valid_until": "1969-12-31T00:00:00Z"}), "BAD_OBJECT"},
		{"name là số", indicator(good, map[string]any{"name": 3}), "BAD_OBJECT"},
		{"đã thu hồi", indicator(good, map[string]any{"revoked": true}), "REVOKED"},
		{"thu hồi mà không còn pattern", indicator(good, map[string]any{"revoked": true, "pattern": nil}), "REVOKED"},
		{"STIX 2.0", indicator(good, map[string]any{"spec_version": "2.0"}), "NOT_STIX_21"},
		{"thiếu spec_version", indicator(good, map[string]any{"spec_version": nil}), "NOT_STIX_21"},
		{"mẫu Snort", indicator(good, map[string]any{"pattern_type": "snort"}), "PATTERN_TYPE"},
		{"thiếu pattern_type", indicator(good, map[string]any{"pattern_type": nil}), "PATTERN_TYPE"},
		{"mẫu dài hơn 65536 byte", indicator(good + strings.Repeat(" ", 65536)), "PATTERN_TOO_LONG"},
		{"1001 giá trị", indicator("[ipv4-addr:value IN (" + strings.Repeat("'203.0.113.9',", 1000) + "'203.0.113.9')]"), "PATTERN_TOO_LONG"},
		{"17 tầng ngoặc", indicator(deep(17)), "PATTERN_TOO_LONG"},
		{"1000 tầng ngoặc", indicator(deep(1000)), "PATTERN_TOO_LONG"},
		{"thiếu ngoặc đóng", indicator("[ipv4-addr:value = '203.0.113.9'"), "PATTERN_SYNTAX"},
		{"nháy kép", indicator(`[ipv4-addr:value = "203.0.113.9"]`), "PATTERN_SYNTAX"},
		{"chuỗi không đóng", indicator("[ipv4-addr:value = '203.0.113.9]"), "PATTERN_SYNTAX"},
		{"dấu thoát lạ", indicator(`[ipv4-addr:value = '203.0.113.9\n']`), "PATTERN_SYNTAX"},
		{"không có ngoặc vuông", indicator("ipv4-addr:value = '203.0.113.9'"), "PATTERN_SYNTAX"},
		{"thừa chữ sau mẫu", indicator(good + " x"), "PATTERN_SYNTAX"},
		{"mẫu rỗng trong ngoặc", indicator("[]"), "PATTERN_SYNTAX"},
		{"nối bằng và", indicator("[ipv4-addr:value = '203.0.113.9' AND network-traffic:dst_port = 443]"), "PATTERN_CONDITION"},
		{"khuôn MISP kèm cổng", indicator("[" + mispPair("dst", "ipv4-addr", "203.0.113.9") + " AND network-traffic:dst_port = '443']"), "PATTERN_CONDITION"},
		{"cổng đứng trước khuôn MISP", indicator("[network-traffic:dst_port = '443' AND " + mispPair("dst", "ipv4-addr", "203.0.113.9") + "]"), "PATTERN_CONDITION"},
		{"khuôn MISP cả hai đầu kết nối", indicator("[(" + mispPair("src", "ipv4-addr", "203.0.113.9") + ") AND (" + mispPair("dst", "ipv4-addr", "198.51.100.20") + ")]"), "PATTERN_CONDITION"},
		{"khuôn MISP kèm khoảng thời gian", indicator("[" + mispPair("dst", "ipv4-addr", "203.0.113.9") + "] WITHIN 300 SECONDS"), "PATTERN_CONDITION"},
		{"type một đầu, value đầu kia", indicator("[network-traffic:src_ref.type = 'ipv4-addr' AND network-traffic:dst_ref.value = '203.0.113.9']"), "PATTERN_CONDITION"},
		{"value đứng trước type", indicator("[network-traffic:dst_ref.value = '203.0.113.9' AND network-traffic:dst_ref.type = 'ipv4-addr']"), "PATTERN_CONDITION"},
		{"type là tên miền", indicator("[" + mispPair("dst", "domain-name", "evil.example.com") + "]"), "PATTERN_CONDITION"},
		{"hai quan sát nối bằng và", indicator(good + " AND [ipv4-addr:value = '198.51.100.20']"), "PATTERN_CONDITION"},
		{"theo sau", indicator(good + " FOLLOWEDBY [ipv4-addr:value = '198.51.100.20']"), "PATTERN_CONDITION"},
		{"phủ định", indicator("[ipv4-addr:value NOT = '203.0.113.9']"), "PATTERN_CONDITION"},
		{"khác", indicator("[ipv4-addr:value != '203.0.113.9']"), "PATTERN_CONDITION"},
		{"lớn hơn", indicator("[file:size > 5]"), "PATTERN_CONDITION"},
		{"LIKE", indicator("[file:name LIKE '%.exe']"), "PATTERN_CONDITION"},
		{"MATCHES", indicator("[url:value MATCHES '^http']"), "PATTERN_CONDITION"},
		{"tập con", indicator("[ipv4-addr:value ISSUBSET '203.0.113.0/24']"), "PATTERN_CONDITION"},
		{"tồn tại", indicator("[EXISTS file:hashes.MD5]"), "PATTERN_CONDITION"},
		{"trong khoảng thời gian", indicator(good + " WITHIN 300 SECONDS"), "PATTERN_CONDITION"},
		{"lặp lại", indicator(good + " REPEATS 5 TIMES"), "PATTERN_CONDITION"},
		{"bắt đầu và kết thúc", indicator(good + " START t'2026-01-01T00:00:00Z' STOP t'2026-02-01T00:00:00Z'"), "PATTERN_CONDITION"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, report := readAll(tc.object)

			require.Empty(t, got)
			require.Equal(t, 1, report.Indicators)
			require.Equal(t, []iocread.Count{{Code: tc.code, N: 1}}, report.Skipped)
		})
	}
}

// Lý do của một giá trị chỉ bỏ nhánh đó: chỉ dấu vẫn được nhận, nhánh kia vẫn vào (Đ50).
func TestReadSkipsSingleValues(t *testing.T) {
	cases := []struct{ name, comparison, code string }{
		{"khuôn MISP ghi IPv6 dưới ipv4-addr", mispPair("dst", "ipv4-addr", "2001:db8::1"), "VALUE_INVALID"},
		{"khuôn MISP với IP nội bộ", mispPair("src", "ipv4-addr", "10.0.0.8"), "IP_INTERNAL"},
		{"tên miền", "domain-name:value = 'evil.example.com'", "VALUE_TYPE_UNSUPPORTED"},
		{"URL", "url:value = 'http://evil.example.com/a'", "VALUE_TYPE_UNSUPPORTED"},
		{"SHA-512", "file:hashes.'SHA-512' = 'ab'", "VALUE_TYPE_UNSUPPORTED"},
		{"tên tệp", "file:name = 'a.exe'", "VALUE_TYPE_UNSUPPORTED"},
		{"cổng là số", "network-traffic:dst_port = 443", "VALUE_TYPE_UNSUPPORTED"},
		{"đường dẫn có chỉ số", "email-message:to_refs[0].value = 'a@example.com'", "VALUE_TYPE_UNSUPPORTED"},
		{"mã băm ngắn", "file:hashes.'SHA-256' = 'abcd'", "VALUE_INVALID"},
		{"MD5 ghi dưới SHA-256", "file:hashes.'SHA-256' = '098f6bcd4621d373cade4e832627b4f6'", "VALUE_INVALID"},
		{"mã băm có chữ ngoài hex", "file:hashes.MD5 = 'zz8f6bcd4621d373cade4e832627b4f6'", "VALUE_INVALID"},
		{"IP sai", "ipv4-addr:value = '999.1.1.1'", "VALUE_INVALID"},
		{"dải CIDR", "ipv4-addr:value = '203.0.113.0/24'", "VALUE_INVALID"},
		{"IPv6 ghi dưới ipv4-addr", "ipv4-addr:value = '2001:db8::1'", "VALUE_INVALID"},
		{"IPv4 ghi dưới ipv6-addr", "ipv6-addr:value = '203.0.113.9'", "VALUE_INVALID"},
		{"IP là số", "ipv4-addr:value = 5", "VALUE_INVALID"},
		{"IP nội bộ", "ipv4-addr:value = '10.0.0.8'", "IP_INTERNAL"},
		{"IPv4-compatible", "ipv6-addr:value = '::203.0.113.9'", "IP_UNMATCHABLE"},
		{"mã băm tệp rỗng", "file:hashes.MD5 = 'd41d8cd98f00b204e9800998ecf8427e'", "HASH_EMPTY_FILE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, report := readAll(indicator("[" + tc.comparison + " OR ipv4-addr:value = '198.51.100.20']"))

			require.Len(t, got, 1)
			require.Equal(t, []iocread.Value{{Value: "198.51.100.20", Kind: "ip"}}, got[0].Values)
			require.Equal(t, []iocread.Count{{Code: tc.code, N: 1}}, report.Skipped)
		})
	}
}

// Các dạng mẫu được nhận của mục 18.3 và Đ50.
func TestReadAcceptedPatternShapes(t *testing.T) {
	cases := []struct {
		name, pattern string
		want          []string
	}{
		{"hai quan sát nối hoặc", "[ipv4-addr:value = '203.0.113.9'] OR [ipv4-addr:value = '198.51.100.20']", []string{"203.0.113.9", "198.51.100.20"}},
		{"ngoặc tròn hai tầng", "([ipv4-addr:value = '203.0.113.9'] OR ([(ipv4-addr:value = '198.51.100.20')]))", []string{"203.0.113.9", "198.51.100.20"}},
		{"khuôn MISP ip-dst", "[" + mispPair("dst", "ipv4-addr", "203.0.113.9") + "]", []string{"203.0.113.9"}},
		{"khuôn MISP ip-src, IPv6", "[" + mispPair("src", "ipv6-addr", "2001:db8::1") + "]", []string{"2001:db8::1"}},
		{"khuôn MISP của đối tượng, trong ngoặc tròn", "[(" + mispPair("dst", "ipv4-addr", "203.0.113.9") + ")]", []string{"203.0.113.9"}},
		{"khuôn MISP nối hoặc", "[" + mispPair("dst", "ipv4-addr", "203.0.113.9") + " OR ipv4-addr:value = '198.51.100.20'] OR [" + mispPair("src", "ipv4-addr", "192.0.2.7") + "]", []string{"203.0.113.9", "198.51.100.20", "192.0.2.7"}},
		{"IN là nhiều phép hoặc", "[ipv4-addr:value IN ('203.0.113.9', '198.51.100.20')]", []string{"203.0.113.9", "198.51.100.20"}},
		{"đuôi /32", "[ipv4-addr:value = '203.0.113.9/32']", []string{"203.0.113.9"}},
		{"đuôi /128", "[ipv6-addr:value = '2001:DB8::1/128']", []string{"2001:db8::1"}},
		{"IPv4 viết trong IPv6", "[ipv6-addr:value = '::ffff:203.0.113.9']", []string{"203.0.113.9"}},
		{"mã băm viết hoa, khoá không nháy không gạch", "[file:hashes.sha256 = '" + strings.ToUpper(sha256Value) + "']", []string{sha256Value}},
		{"khoá có gạch viết thường", "[file:hashes.'sha-1' = '" + sha1Value + "']", []string{sha1Value}},
		{"MD-5", "[file:hashes.'MD-5' = '" + md5Value + "']", []string{md5Value}},
		{"xuống dòng và tab trong mẫu", "[\n\tipv4-addr:value = '203.0.113.9'\r\n]", []string{"203.0.113.9"}},
		{"đúng 16 tầng ngoặc", "[" + strings.Repeat("(", 15) + "ipv4-addr:value = '203.0.113.9'" + strings.Repeat(")", 15) + "]", []string{"203.0.113.9"}},
		{"đúng 65536 byte", "[ipv4-addr:value = '203.0.113.9']" + strings.Repeat(" ", 65536-len("[ipv4-addr:value = '203.0.113.9']")), []string{"203.0.113.9"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, report := readAll(indicator(tc.pattern))

			require.Empty(t, report.Skipped)
			require.Len(t, got, 1)
			var values []string
			for _, v := range got[0].Values {
				values = append(values, v.Value)
			}
			require.Equal(t, tc.want, values)
		})
	}
	t.Run("đúng 1000 giá trị", func(t *testing.T) {
		got, report := readAll(indicator("[ipv4-addr:value IN (" + strings.Repeat("'203.0.113.9',", 999) + "'203.0.113.9')]"))

		require.Empty(t, report.Skipped)
		require.Len(t, got[0].Values, 1000)
	})
}

// Các phiên bản cùng id gom lại: chỉ bản modified lớn nhất được xét, cùng modified thì bản thu
// hồi thắng. Bản cũ hơn bỏ, không đếm.
func TestReadKeepsOnlyTheLatestVersion(t *testing.T) {
	older := indicator("[ipv4-addr:value = '203.0.113.9']")
	newer := indicator("[ipv4-addr:value = '198.51.100.20']", map[string]any{"modified": "2026-12-21T00:00:00Z"})
	revoked := indicator("[ipv4-addr:value = '198.51.100.20']", map[string]any{"modified": "2026-12-21T00:00:00Z", "revoked": true})
	broken := indicator("[[[", map[string]any{"modified": "2026-12-22T00:00:00Z"})

	t.Run("bản mới hơn thắng dù đứng trước", func(t *testing.T) {
		got, report := readAll(newer, older)

		require.Equal(t, 1, report.Indicators)
		require.Len(t, got, 1)
		require.Equal(t, "198.51.100.20", got[0].Values[0].Value)
		require.Equal(t, 1, got[0].Position)
	})
	t.Run("bản mới đã thu hồi thì không nạp lại bản cũ", func(t *testing.T) {
		got, report := readAll(older, revoked)

		require.Empty(t, got)
		require.Equal(t, []iocread.Count{{Code: "REVOKED", N: 1}}, report.Skipped)
	})
	t.Run("cùng modified thì bản thu hồi thắng", func(t *testing.T) {
		got, report := readAll(revoked, newer)

		require.Empty(t, got)
		require.Equal(t, []iocread.Count{{Code: "REVOKED", N: 1}}, report.Skipped)
	})
	t.Run("bản mới nhất hỏng mẫu thì không lùi về bản cũ", func(t *testing.T) {
		got, report := readAll(older, broken)

		require.Empty(t, got)
		require.Equal(t, 1, report.Indicators)
		require.Equal(t, []iocread.Count{{Code: "PATTERN_SYNTAX", N: 1}}, report.Skipped)
	})
}

// Cùng id, cùng modified, cùng trạng thái thu hồi mà khác mẫu: không biết bản nào đúng nên xét
// cả hai. Tệp viết tay chép khối mà quên đổi id không được lặng lẽ mất chỉ dấu thứ hai.
func TestReadKeepsBothIndicatorsThatShareAVersion(t *testing.T) {
	first := indicator("[ipv4-addr:value = '203.0.113.1']")
	second := indicator("[ipv4-addr:value = '203.0.113.2']")

	got, report := readAll(first, second)

	require.Equal(t, 2, report.Indicators)
	require.Len(t, got, 2)
	require.Equal(t, "203.0.113.2", got[1].Values[0].Value)

	// Bản giống hệt chỉ tính một.
	got, report = readAll(first, first)

	require.Equal(t, 1, report.Indicators)
	require.Len(t, got, 1)
}

// Đối tượng loại khác đếm riêng, không tính là bỏ. Mỗi đối tượng mỗi lý do một ví dụ, mẫu cắt
// 64 ký tự. Số bỏ qua xếp theo thứ tự của bảng 18.2.
func TestReadTalliesOtherObjectsAndExamples(t *testing.T) {
	long := "[domain-name:value IN ('a.example.com','b.example.com','" + strings.Repeat("c", 80) + ".example.com')]"
	got, report := readAll(
		json.RawMessage(`{"type":"identity","id":"identity--1"}`),
		indicator(long),
		json.RawMessage(`{"type":"marking-definition"}`),
		indicator("[ipv4-addr:value = '203.0.113.9']", map[string]any{"id": "indicator--2", "revoked": true}),
	)

	require.Len(t, got, 1)
	require.Empty(t, got[0].Values)
	require.Equal(t, iocread.Report{
		Indicators: 2, Others: 2,
		Skipped: []iocread.Count{{Code: "REVOKED", N: 1}, {Code: "VALUE_TYPE_UNSUPPORTED", N: 3}},
		Examples: []iocread.Skip{
			{Position: 2, Code: "VALUE_TYPE_UNSUPPORTED", Pattern: long[:64]},
			{Position: 4, Code: "REVOKED", Pattern: "[ipv4-addr:value = '203.0.113.9']"},
		},
	}, report)
}

// Chỉ 100 ví dụ đầu được giữ, số đếm vẫn đủ.
func TestReadCapsExamples(t *testing.T) {
	objects := make([]json.RawMessage, 250)
	for i := range objects {
		objects[i] = json.RawMessage(`1`)
	}

	_, report := readAll(objects...)

	require.Len(t, report.Examples, 100)
	require.Equal(t, []iocread.Count{{Code: "BAD_OBJECT", N: 250}}, report.Skipped)
}

// Mô tả lấy name, thiếu thì description; ký tự điều khiển thành dấu cách; cắt 500 ký tự.
func TestReadDescription(t *testing.T) {
	cases := []struct {
		name string
		edit map[string]any
		want string
	}{
		{"name đứng trước", map[string]any{"name": "tên", "description": "mô tả"}, "tên"},
		{"thiếu name", map[string]any{"description": "mô tả"}, "mô tả"},
		{"name toàn khoảng trắng", map[string]any{"name": "  ", "description": "mô tả"}, "mô tả"},
		{"ký tự điều khiển", map[string]any{"name": "a\x00b\nc"}, "a b c"},
		{"cắt 500 ký tự", map[string]any{"name": strings.Repeat("ă", 501)}, strings.Repeat("ă", 500)},
		{"không có gì", map[string]any{}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := readAll(indicator("[ipv4-addr:value = '203.0.113.9']", tc.edit))

			require.Len(t, got, 1)
			require.Equal(t, tc.want, got[0].Description)
		})
	}
}

// accept trả false thì Read dừng ở đó, để bên gọi thôi ngay khi đã quá trần.
func TestReadStopsWhenAsked(t *testing.T) {
	calls := 0
	iocread.Read([]json.RawMessage{
		indicator("[ipv4-addr:value = '203.0.113.9']"),
		indicator("[ipv4-addr:value = '198.51.100.20']", map[string]any{"id": "indicator--2"}),
	}, func(iocread.Indicator) bool {
		calls++
		return false
	})

	require.Equal(t, 1, calls)
}

// Đối tượng bất kỳ, kể cả cố ý phá, không làm bộ đọc treo, hoảng loạn hay trả giá trị không lưu
// được vào bảng ioc_entry.
func FuzzRead(f *testing.F) {
	for _, pattern := range []string{
		"", "[", "[ipv4-addr:value = '203.0.113.9']", "[file:hashes.'SHA-256' IN ('a','b')] OR ([x:y = 1])",
		"[a:b = 'x\\'y']", "[" + mispPair("dst", "ipv4-addr", "203.0.113.9") + "]",
		"[a:b[*].c != t'2026-01-01T00:00:00Z']", strings.Repeat("(", 70000), "[ipv4-addr:value = '::ffff:1.2.3.4/128']",
	} {
		f.Add(string(indicator(pattern)))
	}
	f.Add(`{"type":"indicator","id":"x","modified":"2026-01-01T00:00:00Z","name":1}`)
	f.Fuzz(func(t *testing.T, object string) {
		if !json.Valid([]byte(object)) {
			t.Skip("bên gọi chỉ đưa JSON đúng cú pháp")
		}
		_, report := readAll(json.RawMessage(object))

		require.LessOrEqual(t, report.Indicators+report.Others, 1)
		require.LessOrEqual(t, len(report.Examples), iocread.MaxExamples)
		iocread.Read([]json.RawMessage{json.RawMessage(object)}, func(i iocread.Indicator) bool {
			require.LessOrEqual(t, len([]rune(i.Description)), 500)
			require.NotContains(t, i.Description, "\x00")
			require.LessOrEqual(t, len(i.Values), 1000)
			for _, v := range i.Values {
				require.GreaterOrEqual(t, len(v.Value), 2)
				require.LessOrEqual(t, len(v.Value), 64)
				require.Contains(t, []string{"sha256", "sha1", "md5", "ip"}, v.Kind)
			}
			return true
		})
	})
}

// Ngữ pháp mẫu STIX cho chú thích /* … */ và // … ở ngoài chuỗi. Trong chuỗi thì là chữ thường.
func TestReadSkipsPatternComments(t *testing.T) {
	for name, pattern := range map[string]string{
		"khối giữa mẫu":               "[ipv4-addr:value = /* c2 */ '203.0.113.1']",
		"khối sau mẫu":                "[ipv4-addr:value = '203.0.113.1'] /* c2 */",
		"tới hết dòng":                "// c2\n[ipv4-addr:value = '203.0.113.1'] // hết",
		"khối chứa dấu nháy":          "[ipv4-addr:value = '203.0.113.1' /* máy 'c2' ] */ ]",
		"nhiều chú thích kề":          "/**//**/[ipv4-addr:value = '203.0.113.1']/**/",
		"dấu // trong chú thích khối": "[ipv4-addr:value = '203.0.113.1' /* http://a */]",
	} {
		t.Run(name, func(t *testing.T) {
			got, report := readAll(indicator(pattern))

			require.Empty(t, report.Skipped)
			require.Len(t, got, 1)
			require.Equal(t, "203.0.113.1", got[0].Values[0].Value)
		})
	}
	for name, pattern := range map[string]string{
		"khối không đóng":   "[ipv4-addr:value = '203.0.113.1'] /* c2",
		"một dấu gạch chéo": "[ipv4-addr:value = '203.0.113.1'] / c2",
		"chú thích che hết": "// [ipv4-addr:value = '203.0.113.1']",
	} {
		t.Run(name, func(t *testing.T) {
			got, report := readAll(indicator(pattern))

			require.Empty(t, got)
			require.Equal(t, []iocread.Count{{Code: "PATTERN_SYNTAX", N: 1}}, report.Skipped)
		})
	}
}
