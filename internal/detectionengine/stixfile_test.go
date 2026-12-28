package detectionengine

// Đọc tệp STIX 2.1 mà SOC nhập (LLD 06.17 mục 19). Quy tắc của từng đối tượng đã kiểm ở
// internal/iocread; ở đây là phần của cả tệp: trần, khuôn bundle, hạn và gộp trùng.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/iocread"
)

// stixIndicator dựng một chỉ dấu đúng khuôn. extra là các trường thêm, viết dạng JSON.
func stixIndicator(n int, pattern string, extra ...string) string {
	fields := []string{
		`"type":"indicator","spec_version":"2.1","pattern_type":"stix"`,
		fmt.Sprintf(`"id":"indicator--%d","pattern":%q`, n, pattern),
		`"modified":"2026-12-20T00:00:00Z","valid_from":"2026-12-20T00:00:00Z"`,
	}
	return "{" + strings.Join(append(fields, extra...), ",") + "}"
}

// stixBundle gói các đối tượng vào một bundle.
func stixBundle(objects ...string) []byte {
	return []byte(`{"type":"bundle","id":"bundle--1","objects":[` + strings.Join(objects, ",") + `]}`)
}

// Giá trị của một tệp mang mức độ theo loại, hạn theo valid_until hay modified cộng 90 ngày,
// và được gộp khi trùng: hạn muộn nhất, mô tả của modified mới nhất.
func TestParseStixFileBuildsRows(t *testing.T) {
	content := stixBundle(
		stixIndicator(1, "[file:hashes.'SHA-256' = '"+sampleSHA256+"'] OR [ipv4-addr:value = '203.0.113.9']",
			`"name":"cũ hơn"`, `"valid_until":"2027-06-01T00:00:00Z"`),
		stixIndicator(2, "[ipv4-addr:value = '203.0.113.9']", `"name":"mới hơn"`, `"modified":"2026-12-22T00:00:00Z"`),
		stixIndicator(3, "[ipv4-addr:value = '198.51.100.20']", `"modified":"2027-01-01T00:00:00Z"`),
		stixIndicator(4, "[ipv4-addr:value = '198.51.100.21']", `"valid_until":"2026-12-01T00:00:00Z"`),
		`{"type":"identity","id":"identity--1"}`,
		stixIndicator(5, "[domain-name:value = 'evil.example.com']"),
	)
	content = append([]byte("\ufeff"), content...) // Tệp do công cụ trên Windows xuất hay có BOM.

	file, problems := parseStixFile(content, iocNow)

	require.Empty(t, problems)
	require.Equal(t, []iocRow{
		{Value: sampleSHA256, Kind: "sha256", Severity: 4, ExpiresAt: time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC), Description: "cũ hơn"},
		{Value: "203.0.113.9", Kind: "ip", Severity: 3, ExpiresAt: time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC), Description: "mới hơn"},
		// modified ở tương lai thì tính 90 ngày từ giờ nhập.
		{Value: "198.51.100.20", Kind: "ip", Severity: 3, ExpiresAt: iocNow.Add(90 * 24 * time.Hour)},
		{Value: "198.51.100.21", Kind: "ip", Severity: 3, ExpiresAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
	}, file.Rows)
	require.Equal(t, 1, file.Duplicated)
	require.Equal(t, 1, file.Expired)
	require.Equal(t, 5, file.Indicators)
	require.Equal(t, 1, file.Others)
	require.Equal(t, []iocread.Count{{Code: "VALUE_TYPE_UNSUPPORTED", N: 1}}, file.Skipped)
	require.Equal(t, []iocread.Skip{{Position: 6, Code: "VALUE_TYPE_UNSUPPORTED", Pattern: "[domain-name:value = 'evil.example.com']"}}, file.Examples)
}

// Chỉ dấu không có valid_until lấy hạn modified cộng 90 ngày.
func TestParseStixFileDefaultsExpiryFromModified(t *testing.T) {
	file, problems := parseStixFile(stixBundle(stixIndicator(1, "[ipv4-addr:value = '203.0.113.9']")), iocNow)

	require.Empty(t, problems)
	require.Equal(t, time.Date(2027, 3, 20, 0, 0, 0, 0, time.UTC), file.Rows[0].ExpiresAt)
}

// Tệp không đọc được trọn thì bị từ chối cả tệp, mỗi lý do một mã, ở dòng 0.
func TestParseStixFileRejectsWholeFile(t *testing.T) {
	one := stixIndicator(1, "[ipv4-addr:value = '203.0.113.9']")
	nested := func(levels int) string { // Tệp lồng đúng levels tầng: bundle, objects, đối tượng, rồi các mảng.
		return `{"type":"bundle","objects":[{"type":"x","a":` + strings.Repeat("[", levels-3) + strings.Repeat("]", levels-3) + `}]}`
	}
	indicators := func(values int) []byte { // Một tệp mang đúng values địa chỉ khác nhau.
		var objects []string
		for start := 0; start < values; start += 1000 {
			var addrs []string
			for i := start; i < min(start+1000, values); i++ {
				addrs = append(addrs, fmt.Sprintf("'11.%d.%d.%d'", i>>16, i>>8&255, i&255))
			}
			objects = append(objects, stixIndicator(start, "[ipv4-addr:value IN ("+strings.Join(addrs, ",")+")]"))
		}
		return stixBundle(objects...)
	}
	cases := []struct {
		name    string
		content []byte
		code    string
	}{
		{"rỗng", nil, "STIX_NOT_JSON"},
		{"CSV", []byte("value\n203.0.113.9\n"), "STIX_NOT_JSON"},
		{"JSON cụt", stixBundle(one)[:40], "STIX_NOT_JSON"},
		{"thừa sau JSON", append(stixBundle(one), '{'), "STIX_NOT_JSON"},
		{"không phải UTF-8", []byte("{\"type\":\"bundle\",\"objects\":[\"\xff\"]}"), "STIX_NOT_JSON"},
		{"mảng", []byte("[" + one + "]"), "STIX_NOT_BUNDLE"},
		{"không phải bundle", []byte(one), "STIX_NOT_BUNDLE"},
		{"thiếu objects", []byte(`{"type":"bundle"}`), "STIX_NOT_BUNDLE"},
		{"objects không phải mảng", []byte(`{"type":"bundle","objects":{}}`), "STIX_NOT_BUNDLE"},
		{"objects hai lần", []byte(`{"type":"bundle","objects":[],"objects":[` + one + `]}`), "STIX_NOT_BUNDLE"},
		{"bundle 2.0", []byte(`{"type":"bundle","spec_version":"2.0","objects":[` + one + `]}`), "STIX_VERSION"},
		{"lồng 33 tầng", []byte(nested(33)), "STIX_TOO_DEEP"},
		{"lồng một triệu tầng", []byte(strings.Repeat("[", 1_000_000)), "STIX_TOO_DEEP"},
		{"20.001 đối tượng", stixBundle(strings.Split(strings.Repeat("1\n", 20_001)[:2*20_001-1], "\n")...), "STIX_TOO_MANY_OBJECTS"},
		{"10.001 giá trị", indicators(10_001), "STIX_TOO_MANY_VALUES"},
		{"không còn giá trị nào", stixBundle(stixIndicator(1, "[domain-name:value = 'a.example.com']")), "STIX_NO_VALUES"},
		{"bundle rỗng", stixBundle(), "STIX_NO_VALUES"},
		{"quá 16 MiB", append(stixBundle(one), make([]byte, 16<<20)...), "FILE_TOO_LARGE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file, problems := parseStixFile(tc.content, iocNow)

			require.NotEmpty(t, problems)
			require.Equal(t, iocFileError{Code: tc.code}, problems[0])
			if tc.code != "STIX_NO_VALUES" {
				require.Len(t, problems, 1)
			}
			require.Empty(t, file.Rows)
		})
	}
	t.Run("không còn giá trị nào thì kèm chỗ bị bỏ để biết vì sao", func(t *testing.T) {
		_, problems := parseStixFile(stixBundle(stixIndicator(1, "[domain-name:value = 'a.example.com']")), iocNow)

		require.Equal(t, []iocFileError{
			{Code: "STIX_NO_VALUES"},
			{Line: 1, Code: "VALUE_TYPE_UNSUPPORTED", Value: "[domain-name:value = 'a.example.com']"},
		}, problems)

		many := strings.Split(strings.Repeat("1\n", 150)[:2*150-1], "\n") // 150 đối tượng hỏng.
		_, problems = parseStixFile(stixBundle(many...), iocNow)

		require.Len(t, problems, maxIocErrors) // Một lỗi của cả tệp cộng các chỗ bỏ, không quá trần.
		require.Equal(t, iocFileError{Line: 99, Code: "BAD_OBJECT"}, problems[maxIocErrors-1])
	})
	t.Run("đúng 32 tầng, 20.000 đối tượng và 10.000 giá trị thì nhận", func(t *testing.T) {
		_, problems := parseStixFile([]byte(nested(32)), iocNow)
		require.Equal(t, []iocFileError{{Code: "STIX_NO_VALUES"}}, problems) // Qua được trần, chỉ không có IoC.

		file, problems := parseStixFile(indicators(10_000), iocNow)
		require.Empty(t, problems)
		require.Len(t, file.Rows, 10_000)

		objects := strings.Split(strings.Repeat(one+"\n", 20_000), "\n")
		file, problems = parseStixFile(stixBundle(objects[:20_000]...), iocNow)
		require.Empty(t, problems)
		require.Len(t, file.Rows, 1)
	})
}

// Tệp bất kỳ không làm bộ đọc hoảng loạn, và mọi dòng được nhận thoả ràng buộc của bảng.
func FuzzParseStixFile(f *testing.F) {
	f.Add(stixBundle(stixIndicator(1, "[ipv4-addr:value = '203.0.113.9']", `"name":"a"`)))
	f.Add([]byte(`{"type":"bundle","objects":[{},null,1,"a",[{"b":"]}\""}]]}`))
	f.Add([]byte(strings.Repeat(`{"a":`, 100)))
	f.Fuzz(func(t *testing.T, content []byte) {
		file, problems := parseStixFile(content, iocNow)

		require.LessOrEqual(t, len(problems), maxIocErrors)
		if len(problems) > 0 {
			require.Empty(t, file.Rows)
			require.Zero(t, problems[0].Line) // Lỗi đầu luôn là lỗi của cả tệp.
			if problems[0].Code != "STIX_NO_VALUES" {
				require.Len(t, problems, 1)
			}
			return
		}
		require.NotEmpty(t, file.Rows)
		require.LessOrEqual(t, len(file.Rows), maxIocRows)
		for _, row := range file.Rows {
			require.Contains(t, []string{"sha256", "sha1", "md5", "ip"}, row.Kind)
			require.GreaterOrEqual(t, len(row.Value), 2)
			require.LessOrEqual(t, len(row.Value), 64)
			require.NotContains(t, row.Description, "\x00")
			require.LessOrEqual(t, len([]rune(row.Description)), maxIocDescription)
			require.False(t, row.ExpiresAt.IsZero())
		}
	})
}
