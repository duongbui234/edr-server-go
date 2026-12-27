package alertcontract

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// cefSample đọc một mẫu trong testdata/cef: bản tin (.json) và dòng CEF phải ra.
//
// Tham số: name là tên mẫu; suffix là ".siem.cef" (dòng gửi SIEM) hoặc ".cef" (dòng
// của tệp xuất). Trả nội dung hai tệp.
func cefSample(t *testing.T, name, suffix string) (value []byte, want string) {
	t.Helper()
	value, err := os.ReadFile(filepath.Join("testdata", "cef", name+".json"))
	require.NoError(t, err)
	line, err := os.ReadFile(filepath.Join("testdata", "cef", name+suffix))
	require.NoError(t, err)
	return value, strings.TrimSuffix(string(line), "\n") // Tệp kết thúc bằng xuống dòng, BuildCEF thì không.
}

// TestBuildCEFFromMessageMatchesSharedSamples giữ dòng gửi SIEM đúng từng byte như
// bộ mẫu chung: có ID bản tin, không có trạng thái, có số Máy, tên Máy và IoC.
func TestBuildCEFFromMessageMatchesSharedSamples(t *testing.T) {
	samples, err := filepath.Glob(filepath.Join("testdata", "cef", "*.json"))
	require.NoError(t, err)
	require.Len(t, samples, 5, "thiếu mẫu thì test không kiểm được gì")
	for _, path := range samples {
		name := strings.TrimSuffix(filepath.Base(path), ".json")
		t.Run(name, func(t *testing.T) {
			value, want := cefSample(t, name, ".siem.cef")
			// decodeFinding đọc JSON mà không kiểm, nên mẫu có tên luật nhiều dòng (topic
			// không bao giờ có) vẫn tới được hàm dựng: hàm phải tự thoát, không dựa vào bên gửi.
			m, err := decodeFinding(value)
			require.NoError(t, err)
			require.Equal(t, want, string(BuildCEF(CEFFromMessage(m))))
		})
	}
}

// TestCEFSamplesAreValidMessages kiểm các mẫu có tên luật một dòng đúng là bản tin
// mà topic alert chấp nhận, và đọc qua Decode (đường của phần gửi SIEM) ra cùng
// dòng. Nhờ vậy bộ mẫu không kiểm theo một khuôn không có thật.
func TestCEFSamplesAreValidMessages(t *testing.T) {
	for _, name := range []string{"dang-nhap-sai", "tai-may-ipv6", "muoi-lam-may", "khop-ioc"} {
		t.Run(name, func(t *testing.T) {
			value, want := cefSample(t, name, ".siem.cef")
			decoded, err := decodeFinding(value)
			require.NoError(t, err)
			m, err := Decode(NewRecord(decoded.AlertID, value))
			require.NoError(t, err)
			require.Equal(t, want, string(BuildCEF(CEFFromMessage(m))))
		})
	}
}

// TestCEFFromMessageCountsInstallsAndNames kiểm các dữ kiện dòng SIEM rút từ danh
// sách bản cài và sự kiện mẫu, ở những trường hợp bộ mẫu chung không có.
func TestCEFFromMessageCountsInstallsAndNames(t *testing.T) {
	agent := func(id byte, group byte, hostname string, second int64) Agent {
		return Agent{ID: uuid.UUID{15: id}, GroupID: uuid.UUID{15: group}, Hostname: hostname, LastSeen: time.Unix(second, 0)}
	}
	m := sampleMessage()
	// Bản cài 1 đổi nhóm giữa cửa sổ (hai dòng), bản cài 2 cùng tên Máy với bản cài 1,
	// bản cài 3 thấy muộn nhất nhưng chưa biết tên.
	m.Agents = []Agent{
		agent(1, 1, "KT-05", 10), agent(1, 2, "KT-05", 20), agent(2, 1, "KT-05", 30), agent(3, 1, "", 40),
	}
	// Hai sự kiện cùng giờ muộn nhất: lấy event_id nhỏ nhất, như câu SQL của tệp xuất.
	at := time.Unix(100, 0)
	m.Evidence = []Evidence{
		{EventID: EventID{9}, Time: at, Disposition: 2},
		{EventID: EventID{1}, Time: at, Disposition: 3},
		{EventID: EventID{0}, Time: at.Add(-time.Second), Disposition: 5},
		{EventID: EventID{0, 1}, Time: at.Add(time.Second)}, // Muộn hơn nhưng không có giá trị.
	}

	got := string(BuildCEF(CEFFromMessage(m)))

	require.Contains(t, got, " dhost=KT-05 cn1Label=HostCount cn1=3 cs4Label=Hosts cs4=KT-05 ")
	require.Contains(t, got, " act=3 ")
}

// TestBuildCEFSystemAlertWithoutMachine kiểm cảnh báo hệ thống không gắn Máy vẫn là
// một dòng đọc được, không nói "0 Máy" và không có tên Máy.
func TestBuildCEFSystemAlertWithoutMachine(t *testing.T) {
	m, err := SystemAlert{
		Kind: KindAccountLocked, OccurrenceID: uuid.UUID{15: 7}, OccurredAt: time.Unix(1797757200, 0),
		UserID: uuid.UUID{15: 8}, Username: "quantri",
	}.Message()
	require.NoError(t, err)

	got := string(BuildCEF(CEFFromMessage(m)))

	require.Contains(t, got, "|Tài khoản quản trị bị khoá tạm|5|cs1Label=AlertID cs1="+m.AlertID.String()+" externalId=00000000-0000-0000-0000-000000000007 ")
	require.True(t, strings.HasSuffix(got, " cnt=1 suser=quantri cat=system"), got)
	for _, field := range []string{"cn1", "cs4", "dhost"} {
		require.NotContains(t, got, field)
	}
}

// wide trả chuỗi n ký tự bốn byte. Nhờ vậy dòng vượt trần byte trong khi số ký tự
// vẫn nằm trong trần của hợp đồng, giống tên đặt bằng chữ ngoài bảng Latin.
func wide(n int) string { return strings.Repeat("𝔸", n) }

// hostNames trả 10 tên Máy khác nhau, mỗi tên n ký tự, cùng các bản cài mang tên đó.
// Tên đứng trước được thấy muộn hơn, nên là thứ tự của cs4.
func hostNames(n int) (names []string, agents []Agent) {
	for i := range MaxCEFHosts {
		names = append(names, fmt.Sprintf("%02d", i)+wide(n-2))
		agents = append(agents, Agent{ID: uuid.UUID{15: byte(i + 1)}, Hostname: names[i], LastSeen: time.Unix(1797757200-int64(i), 0)})
	}
	return names, agents
}

// bigLine là một dòng có đủ mọi trường được phép bỏ. Tham số là số ký tự của từng
// giá trị; bên gọi chỉnh để dòng vượt trần tới đúng bước cần thử.
func bigLine(user, file, path, hash, title, host int) CEFLine {
	return CEFLine{
		AlertID: AlertID{1}, RuleID: uuid.UUID{15: 9}, Title: wide(title), Severity: SeverityHigh, Source: SourceRule,
		FirstSeen: time.Unix(1797757200, 0), LastSeen: time.Unix(1797757201, 0), Count: 1,
		Observables: []Observable{
			{Name: "user.name", Type: ObservableUser, Value: wide(user)},
			{Name: "file.name", Type: ObservableFileName, Value: wide(file)},
			{Name: "file.path", Type: ObservableOther, Value: wide(path)},
			{Name: "file.hash.sha256", Type: ObservableHash, Value: wide(hash)},
		},
		LatestHostname: wide(host), HostCount: 15, Status: "new",
		Agents:  []Agent{{ID: uuid.UUID{15: 1}, Hostname: "KT-05"}},
		Attacks: slices.Repeat([]string{strings.Repeat("T", MaxAttackID)}, MaxAttacks),
	}
}

// TestBuildCEFCapDropsHostNamesFirst kiểm bước 1 của 06.22 mục 7.3: dòng quá trần
// thì bớt tên Máy từ cuối, chỉ bớt đủ để vừa, và không đụng trường nào khác.
func TestBuildCEFCapDropsHostNamesFirst(t *testing.T) {
	names, agents := hostNames(MaxHostname)
	line := bigLine(5, 5, 5, 5, 5, 5)
	line.Agents = agents

	got := string(BuildCEF(line))

	require.LessOrEqual(t, len(got), MaxCEFBytes)
	require.True(t, utf8.ValidString(got))
	kept := 0
	for kept < len(names) && strings.Contains(got, names[kept]) {
		kept++
	}
	require.Positive(t, kept)
	require.Less(t, kept, len(names))
	require.Contains(t, got, " cs4="+strings.Join(names[:kept], ",")+" ", "giữ nguyên các tên đứng đầu")
	require.Greater(t, len(got)+len(","+names[kept]), MaxCEFBytes, "chỉ bớt đủ để vừa")
	for _, field := range []string{" suser=", " fname=", " filePath=", " cs3="} {
		require.Contains(t, got, field)
	}
}

// TestBuildCEFCapDropsFieldsInOrder kiểm các bước 2 tới 5 của 06.22 mục 7.3: hết
// tên Máy thì bỏ cả trường theo thứ tự cs3, filePath, fname, suser. Trường còn lại
// còn nguyên giá trị, và AlertID, số Máy luôn còn.
func TestBuildCEFCapDropsFieldsInOrder(t *testing.T) {
	zoned := "fe80::1%" + wide(MaxObservableValue-len("fe80::1%")) // IPv6 kèm tên card mạng rất dài.
	for _, tt := range []struct {
		name string
		line CEFLine
		kept []string // Trường được phép bỏ mà còn lại, trong " cs3=", " filePath=", " fname=", " suser=".
	}{
		{"bỏ MITRE", bigLine(256, 512, 512, 512, 5, 5), []string{" filePath=", " fname=", " suser="}},
		{"bỏ tới đường dẫn", bigLine(512, 512, 512, 512, 5, 5), []string{" fname=", " suser="}},
		{"bỏ tới tên tệp", bigLine(512, 512, 512, 512, MaxTitle, MaxHostname), []string{" suser="}},
		{"bỏ tới tài khoản", func() CEFLine {
			line := bigLine(512, 512, 512, 512, MaxTitle, MaxHostname)
			line.Observables = append(line.Observables, Observable{Name: "src_endpoint.ip", Type: ObservableIP, Value: zoned})
			return line
		}(), nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := string(BuildCEF(tt.line))

			require.LessOrEqual(t, len(got), MaxCEFBytes)
			require.True(t, utf8.ValidString(got))
			require.Contains(t, got, "|cs1Label=AlertID cs1="+tt.line.AlertID.String()+" ")
			require.Contains(t, got, " cn1Label=HostCount cn1=15")
			require.NotContains(t, got, "cs4", "hết tên thì bỏ cả cs4 và nhãn của nó")
			require.Contains(t, got, " fileHash="+tt.line.Observables[3].Value+" ")
			require.Contains(t, got, " dhost="+tt.line.LatestHostname+" ")
			require.Contains(t, got, " cs2Label=Status cs2=new")
			values := map[string]string{
				" cs3=":      strings.Join(tt.line.Attacks, ","),
				" filePath=": tt.line.Observables[2].Value,
				" fname=":    tt.line.Observables[1].Value,
				" suser=":    tt.line.Observables[0].Value,
			}
			for field, value := range values {
				if slices.Contains(tt.kept, field) {
					require.Contains(t, got+" ", field+value+" ", "trường còn lại phải nguyên giá trị")
				} else {
					require.NotContains(t, got, field)
				}
			}
		})
	}
}

// TestBuildCEFWorstCaseFits dựng dòng dài nhất có thể: mọi giá trị không được bỏ
// đều dài hơn trần hợp đồng và toàn ký tự bốn byte. Phần còn lại sau khi bỏ hết
// vẫn phải vừa trần, nếu không BuildCEF trả một dòng quá MaxCEFBytes.
func TestBuildCEFWorstCaseFits(t *testing.T) {
	line := bigLine(9000, 9000, 9000, 9000, 9000, 9000)
	line.MessageID, line.Source, line.IoC, line.Status = uuid.UUID{15: 1}, SourceIoC, wide(9000), wide(9000)
	line.Count, line.HostCount, line.Disposition = math.MaxUint64, math.MaxInt, math.MaxInt
	line.Observables = append(line.Observables,
		Observable{Name: "src_endpoint.ip", Type: ObservableIP, Value: "fe80::1%" + wide(9000)})

	got := string(BuildCEF(line))

	require.LessOrEqual(t, len(got), MaxCEFBytes)
	require.Contains(t, got, " c6a2=fe80::1%") // Trường không được bỏ vẫn còn, chỉ bị cắt theo trần hợp đồng.
	require.Contains(t, got, " cs5="+wide(MaxIndicatorValue)+" ")
	t.Logf("dòng dài nhất: %d byte", len(got))
}

// cefKeys trả các khoá của phần mở rộng theo thứ tự, đọc như một SIEM: chỉ dấu
// bằng không bị thoát mới ngăn khoá với giá trị.
func cefKeys(extension string) []string {
	var keys []string
	escaped := false
	for i, r := range extension {
		switch {
		case escaped:
			escaped = false
		case r == '\\':
			escaped = true
		case r == '=':
			keys = append(keys, extension[strings.LastIndexByte(extension[:i], ' ')+1:i])
		}
	}
	return keys
}

// cefExtensionPart trả phần mở rộng: mọi thứ sau dấu gạch đứng chưa thoát thứ bảy.
func cefExtensionPart(line string) string {
	pipes, escaped := 0, false
	for i, r := range line {
		switch {
		case escaped:
			escaped = false
		case r == '\\':
			escaped = true
		case r == '|':
			if pipes++; pipes == 7 {
				return line[i+1:]
			}
		}
	}
	return ""
}

// FuzzBuildCEF kiểm với đầu vào bất kỳ: đúng một dòng, UTF-8 hợp lệ, không quá
// trần, không chèn được trường hay cột mới, và trường bị bỏ đúng thứ tự.
func FuzzBuildCEF(f *testing.F) {
	f.Add("a|b\nc", `x\`, "KT-05", "T1110")
	f.Add("\r\n|\\|", "k=v\r\ncs1=y", "a,b=c", "a=b|c")
	f.Add("\xff\xfe", "\x00\x1b\x7f", "\u2028\u2029\u0085", "𝔸")
	f.Add(wide(600), wide(3000), wide(600), wide(200))
	f.Add(strings.Repeat(`|`, 9000), strings.Repeat(`=`, 9000), strings.Repeat(`\`, 9000), strings.Repeat("\n", 9000))
	f.Fuzz(func(t *testing.T, title, value, hostname, attack string) {
		observed := func(name string) Observable { return Observable{Name: name, Type: ObservableOther, Value: value} }
		line := CEFLine{
			AlertID: AlertID{1}, MessageID: uuid.UUID{15: 1}, RuleID: uuid.UUID{15: 2}, Title: title,
			Severity: SeverityCritical, Source: SourceIoC, Count: 1,
			Observables: []Observable{
				observed("src_endpoint.ip"), observed("user.name"), observed("file.name"),
				observed("file.path"), observed("file.hash.sha256"),
			},
			LatestHostname: hostname, HostCount: 2, IoC: value, Disposition: 3, Status: value,
			Agents:  []Agent{{ID: uuid.UUID{15: 3}, Hostname: hostname}, {ID: uuid.UUID{15: 4}, Hostname: "x" + hostname}},
			Attacks: []string{attack, attack},
		}

		got := string(BuildCEF(line))

		require.LessOrEqual(t, len(got), MaxCEFBytes)
		require.True(t, utf8.ValidString(got))
		require.False(t, strings.ContainsFunc(got, func(r rune) bool {
			return unicode.IsControl(r) || r == '\u2028' || r == '\u2029'
		}), "không còn ký tự ngắt dòng hay điều khiển: %q", got)
		require.True(t, strings.HasPrefix(got, "CEF:0|EDR Server|EDR Server|1.0|"), got)
		extension := cefExtensionPart(got)
		require.True(t, strings.HasPrefix(extension, "cs1Label=AlertID cs1="), got)

		known := []string{
			"cs1Label", "cs1", "externalId", "start", "end", "cnt", "src", "c6a2Label", "c6a2", "suser", "fname", "filePath",
			"fileHash", "dhost", "cn1Label", "cn1", "cs4Label", "cs4", "cs5Label", "cs5", "cat", "act", "cs2Label", "cs2",
			"cs3Label", "cs3",
		}
		keys := cefKeys(extension)
		for i, key := range keys {
			require.Contains(t, known, key, got)
			require.NotContains(t, keys[:i], key, "một khoá hai lần: %q", got)
		}

		// Thứ tự bỏ: một trường đã bị bỏ thì mọi trường đứng trước nó trong thứ tự
		// cũng đã bị bỏ.
		earlierKept := false
		for _, field := range []struct {
			key      string
			hasValue bool // Đầu vào có giá trị, nên vắng mặt nghĩa là đã bị bỏ.
		}{
			{"cs4", true}, // Luôn có: bản cài thứ hai mang tên "x…".
			{"cs3", true}, // Hai mã nối bằng dấu phẩy không bao giờ rỗng.
			{"filePath", value != ""},
			{"fname", value != ""},
			{"suser", value != ""},
		} {
			switch kept := slices.Contains(keys, field.key); {
			case kept:
				earlierKept = true
			case field.hasValue:
				require.False(t, earlierKept, "bỏ %s trong khi trường đứng trước còn: %q", field.key, got)
			}
		}
		require.Contains(t, keys, "cn1", "số Máy không bao giờ bị bỏ")
	})
}
