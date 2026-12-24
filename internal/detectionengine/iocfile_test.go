package detectionengine

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

// Ba mã băm mẫu, đủ ba độ dài. Không phải băm của tệp rỗng.
const (
	sampleSHA256 = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	sampleSHA1   = "a94a8fe5ccb19ba61c4c0873d391e987982fbbd3"
	sampleMD5    = "098f6bcd4621d373cade4e832627b4f6"
)

// iocNow là giờ nhập của mọi ca: 10:00 ngày 24/12/2026 giờ Việt Nam.
var iocNow = time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)

// Tệp chỉ có cột value: loại suy từ giá trị, mức và hạn lấy mặc định của Q36.
func TestParseIocFileFillsDefaults(t *testing.T) {
	file, errs, total := parseIocFile([]byte("value\n"+strings.ToUpper(sampleSHA256)+"\n  203.0.113.9  \n"), iocNow)

	require.Empty(t, errs)
	require.Zero(t, total)
	expires := iocNow.Add(90 * 24 * time.Hour)
	require.Equal(t, []iocRow{
		{Value: sampleSHA256, Kind: "sha256", Severity: 4, ExpiresAt: expires},
		{Value: "203.0.113.9", Kind: "ip", Severity: 3, ExpiresAt: expires},
	}, file.Rows)
}

// Excel tiếng Việt xuất dấu chấm phẩy, BOM và ô có nháy; cột lạ được nêu tên.
func TestParseIocFileReadsExcelExport(t *testing.T) {
	content := "\ufeffValue;TYPE;severity;expires_at;description;expire_at\r\n" +
		sampleMD5 + ";md5;critical;2027-03-31;\"Mã độc; bản 2 \"\"x\"\"\";2027-01-01\r\n" +
		"::ffff:203.0.113.9;;low;2027-01-02T15:04:05+07:00;;\r\n" +
		";;;;;\r\n"

	file, errs, _ := parseIocFile([]byte(content), iocNow)

	require.Empty(t, errs)
	require.Equal(t, []string{"expire_at"}, file.Ignored)
	require.Len(t, file.Rows, 2)
	require.Equal(t, sampleMD5, file.Rows[0].Value)
	require.Equal(t, 5, file.Rows[0].Severity)
	require.Equal(t, `Mã độc; bản 2 "x"`, file.Rows[0].Description)
	// Hết ngày 31/03/2027 giờ Việt Nam là 17:00 UTC cùng ngày.
	require.True(t, file.Rows[0].ExpiresAt.Equal(time.Date(2027, 3, 31, 17, 0, 0, 0, time.UTC)), file.Rows[0].ExpiresAt)
	// IPv4 viết trong IPv6 lưu như IPv4, đúng dạng cột đối chiếu của kho.
	require.Equal(t, "203.0.113.9", file.Rows[1].Value)
	require.Equal(t, 2, file.Rows[1].Severity)
	require.True(t, file.Rows[1].ExpiresAt.Equal(time.Date(2027, 1, 2, 8, 4, 5, 0, time.UTC)), file.Rows[1].ExpiresAt)
}

// Mỗi dòng sai nêu số dòng của tệp, cột, mã lý do và giá trị đã gõ.
func TestParseIocFileNamesEveryBadRow(t *testing.T) {
	cases := []struct {
		name, row, column, code, value string
	}{
		{"ô value trống", ",ip", "value", "VALUE_REQUIRED", ""},
		{"chuỗi không phải gì", "khong-phai", "value", "VALUE_UNKNOWN", "khong-phai"},
		{"dải IP", "203.0.113.0/24", "value", "VALUE_UNSUPPORTED", "203.0.113.0/24"},
		{"tên miền", "evil.example.com", "value", "VALUE_UNSUPPORTED", "evil.example.com"},
		{"URL", "http://evil.example.com/a", "value", "VALUE_UNSUPPORTED", "http://evil.example.com/a"},
		{"IP nội bộ", "10.1.2.3", "value", "IP_INTERNAL", "10.1.2.3"},
		{"IP nội bộ viết trong IPv6", "::ffff:192.168.0.1", "value", "IP_INTERNAL", "::ffff:192.168.0.1"},
		{"loopback", "127.0.0.1", "value", "IP_INTERNAL", "127.0.0.1"},
		{"link-local", "fe80::1", "value", "IP_INTERNAL", "fe80::1"},
		{"multicast", "224.0.0.1", "value", "IP_INTERNAL", "224.0.0.1"},
		{"địa chỉ không", "0.0.0.0", "value", "IP_INTERNAL", "0.0.0.0"},
		{"IPv6 có zone", "fe80::1%eth0", "value", "IP_UNMATCHABLE", "fe80::1%eth0"},
		{"IPv4-compatible", "::203.0.113.9", "value", "IP_UNMATCHABLE", "::203.0.113.9"},
		{"SHA-256 của tệp rỗng", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", "value", "HASH_EMPTY_FILE", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"SHA-1 của tệp rỗng", "DA39A3EE5E6B4B0D3255BFEF95601890AFD80709", "value", "HASH_EMPTY_FILE", "DA39A3EE5E6B4B0D3255BFEF95601890AFD80709"},
		{"MD5 của tệp rỗng", "d41d8cd98f00b204e9800998ecf8427e", "value", "HASH_EMPTY_FILE", "d41d8cd98f00b204e9800998ecf8427e"},
		{"loại lạ", "203.0.113.9,domain", "type", "TYPE_INVALID", "domain"},
		{"loại không khớp", "203.0.113.9,md5", "type", "TYPE_MISMATCH", "md5"},
		{"mức lạ", "203.0.113.9,,nang", "severity", "SEVERITY_INVALID", "nang"},
		{"ngày kiểu Excel", "203.0.113.9,,,31/03/2027", "expires_at", "EXPIRES_INVALID", "31/03/2027"},
		{"năm không lưu được", "203.0.113.9,,,0000-01-01", "expires_at", "EXPIRES_INVALID", "0000-01-01"},
		{"mô tả quá dài", "203.0.113.9,,,," + strings.Repeat("ă", 501), "description", "DESCRIPTION_TOO_LONG", strings.Repeat("ă", 64)},
		{"ký tự NUL", "203.0.113.9,,,,a\x00b", "description", "ROW_INVALID", "a\x00b"},
		{"thừa ô", "203.0.113.9,,,,,du", "", "ROW_INVALID", "du"},
		{"nháy giữa ô", "203.0.113.9,i\"p", "", "ROW_INVALID", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Dòng 2 đúng, dòng 3 sai: cả tệp bị từ chối và lỗi chỉ đúng dòng 3.
			content := "value,type,severity,expires_at,description\n198.51.100.7\n" + tc.row + "\n"

			file, errs, total := parseIocFile([]byte(content), iocNow)

			require.Equal(t, []iocFileError{{Line: 3, Column: tc.column, Code: tc.code, Value: tc.value}}, errs)
			require.Equal(t, 1, total)
			require.Empty(t, file.Rows, "tệp có dòng sai thì không nhận dòng nào")
		})
	}
}

// Lỗi của cả tệp mang số dòng 0, trừ lỗi của dòng tiêu đề.
func TestParseIocFileRejectsWholeFile(t *testing.T) {
	cases := []struct {
		name, content, code string
		line                int
	}{
		{"rỗng", "", "FILE_EMPTY", 0},
		{"chỉ có tiêu đề", "value,type\n", "FILE_EMPTY", 0},
		{"không phải UTF-8", "\xff\xfev\x00a\x00", "FILE_ENCODING", 0},
		{"thiếu cột value", "ioc,type\n203.0.113.9,ip\n", "HEADER_NO_VALUE", 1},
		{"trùng cột", "value,Value\n203.0.113.9,x\n", "HEADER_DUPLICATE", 1},
		{"quá 10.000 dòng", "value\n" + strings.Repeat("203.0.113.9\n", 10_001), "FILE_TOO_MANY_ROWS", 0},
		{"quá 3 MiB", "value\n" + strings.Repeat("#", 3<<20), "FILE_TOO_LARGE", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file, errs, total := parseIocFile([]byte(tc.content), iocNow)

			require.Len(t, errs, 1)
			require.Equal(t, tc.code, errs[0].Code)
			require.Equal(t, tc.line, errs[0].Line)
			require.Equal(t, 1, total)
			require.Empty(t, file.Rows)
		})
	}
}

// Chỉ 100 lỗi đầu được trả, nhưng tổng đếm đủ.
func TestParseIocFileCapsErrors(t *testing.T) {
	_, errs, total := parseIocFile([]byte("value\n"+strings.Repeat("sai\n", 250)), iocNow)

	require.Len(t, errs, 100)
	require.Equal(t, 101, errs[99].Line)
	require.Equal(t, 250, total)
}

// Hai dòng cùng giá trị gộp lại: mức cao nhất, hạn xa nhất, mô tả của dòng đầu.
// Dòng hết hạn được nhận và đếm, không làm từ chối tệp.
func TestParseIocFileMergesDuplicatesAndCountsExpired(t *testing.T) {
	content := "value,severity,expires_at,description\n" +
		"203.0.113.9,high,2027-01-01,đầu\n" +
		"::ffff:203.0.113.9,low,2027-06-01,sau\n" +
		"198.51.100.7,,2026-01-01,cũ\n"

	file, errs, _ := parseIocFile([]byte(content), iocNow)

	require.Empty(t, errs)
	require.Equal(t, 1, file.Duplicated)
	require.Equal(t, 1, file.Expired)
	require.Len(t, file.Rows, 2)
	require.Equal(t, 4, file.Rows[0].Severity)
	require.Equal(t, "đầu", file.Rows[0].Description)
	require.True(t, file.Rows[0].ExpiresAt.Equal(time.Date(2027, 6, 1, 17, 0, 0, 0, time.UTC)), file.Rows[0].ExpiresAt)
}

// Tệp bất kỳ, kể cả hỏng, không làm bộ đọc treo hay trả nửa chừng.
func FuzzParseIocFile(f *testing.F) {
	for _, seed := range []string{
		"", "value\n", "value;type\n203.0.113.9;ip\n", "value\n\"", "value,\"a\n", "\ufeffvalue\r\n" + sampleSHA1,
		"value\n\"a\nb\",c\n", "value,type\n" + sampleSHA256 + ",sha256,\"", ",,,\n;;;\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, content []byte) {
		file, errs, total := parseIocFile(content, iocNow)

		require.LessOrEqual(t, len(errs), 100)
		require.GreaterOrEqual(t, total, len(errs))
		if total > 0 {
			require.Empty(t, file.Rows)
		} else {
			require.NotEmpty(t, file.Rows)
		}
		for _, row := range file.Rows { // Mọi dòng được nhận phải thoả ràng buộc của bảng ioc_entry.
			require.GreaterOrEqual(t, len(row.Value), 2)
			require.LessOrEqual(t, len(row.Value), 64)
			require.Contains(t, []string{"sha256", "sha1", "md5", "ip"}, row.Kind)
			require.GreaterOrEqual(t, row.Severity, 2)
			require.LessOrEqual(t, row.Severity, 5)
			require.True(t, utf8.ValidString(row.Description))
			require.NotContains(t, row.Description, "\x00")
			require.LessOrEqual(t, utf8.RuneCountInString(row.Description), 500)
		}
		for _, e := range errs {
			require.True(t, utf8.ValidString(e.Value))
			require.LessOrEqual(t, utf8.RuneCountInString(e.Value), 64)
		}
	})
}
