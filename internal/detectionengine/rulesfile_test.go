package detectionengine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
)

// goodRule trả một luật lọc đúng mọi trường, dạng JSON, với mã key. Mỗi cặp trong edits thay một đoạn chữ của luật đó
// bằng đoạn khác, để test chỉ nêu chỗ nó làm sai.
func goodRule(key string, edits ...string) string {
	rule := `{"key": "` + key + `", "name": "Tải tệp bằng certutil", "description": "Xem dòng lệnh.",
		"query": "class_uid=1007 activity_id=1", "every_seconds": 1, "window_seconds": 0, "alert_per_event": false,
		"entity_fields": [], "group_seconds": 86400, "cooldown_seconds": 300, "severity_id": 4, "risk_score": 70, "attack": ["T1105"]}`
	return strings.NewReplacer(edits...).Replace(rule)
}

// packageFile bọc các luật thành một tệp rules.json.
func packageFile(rules ...string) []byte {
	return []byte(`{"format": 1, "rules": [` + strings.Join(rules, ",") + `]}`)
}

// TestReadRulesFileKeepsEveryField: luật đúng đi qua nguyên vẹn, và format đứng sau rules vẫn đọc được.
func TestReadRulesFileKeepsEveryField(t *testing.T) {
	counting := goodRule("dang-nhap-sai", `class_uid=1007 activity_id=1`, `class_uid=3002 status_id=2 | stats count by user.name | where count >= 5`,
		`"every_seconds": 1`, `"every_seconds": 60`, `"window_seconds": 0`, `"window_seconds": 600`, `Tải tệp bằng certutil`, `  Dò mật khẩu `)
	got := readRulesFile("windows-co-ban", []byte(`{"rules": [`+goodRule("certutil-tai-tep")+`,`+counting+`], "format": 1}`))
	require.Empty(t, got.problems)
	require.Zero(t, got.bad)
	require.Equal(t, 2, got.count)
	require.Equal(t, []ledger.PackageRule{
		{
			ID: packageRuleID("windows-co-ban", "certutil-tai-tep"), Key: "certutil-tai-tep", Name: "Tải tệp bằng certutil",
			Content: ledger.RuleContent{Query: "class_uid=1007 activity_id=1", Description: "Xem dòng lệnh.", EverySeconds: 1, EntityFields: []string{},
				GroupSeconds: 86400, CooldownSeconds: 300, SeverityID: 4, RiskScore: 70, Attack: []string{"T1105"}},
		},
		{
			ID: packageRuleID("windows-co-ban", "dang-nhap-sai"), Key: "dang-nhap-sai", Name: "Dò mật khẩu", // Khoảng trắng hai đầu đã bỏ.
			Content: ledger.RuleContent{Query: "class_uid=3002 status_id=2 | stats count by user.name | where count >= 5", Description: "Xem dòng lệnh.",
				EverySeconds: 60, WindowSeconds: 600, EntityFields: []string{"user.name"}, // Luật đếm gộp theo trường đứng sau by.
				GroupSeconds: 86400, CooldownSeconds: 300, SeverityID: 4, RiskScore: 70, Attack: []string{"T1105"}},
		},
	}, got.rules)
}

// TestPackageRuleIDNeverChanges: đổi cách tính rule_id là mọi luật của gói thành luật khác, và cảnh báo cũ không mở được
// luật của nó. Hằng số này không bao giờ được sửa để test đạt.
func TestPackageRuleIDNeverChanges(t *testing.T) {
	require.Equal(t, "e3644b7b-883f-577e-8e1f-5139625502d0", packageRuleID("windows-co-ban", "certutil-tai-tep").String())
	require.NotEqual(t, packageRuleID("a", "b-c"), packageRuleID("a-b", "c"))
}

// TestReadRulesFileRejectsWholeFile: lỗi của cả tệp cho đúng một dòng và không đếm luật nào.
func TestReadRulesFileRejectsWholeFile(t *testing.T) {
	many := make([]string, contract.MaxPackageRules+1)
	for i := range many {
		many[i] = goodRule(fmt.Sprintf("luat-%d", i))
	}
	for _, tt := range []struct {
		name string
		data []byte // Nguyên tệp.
		code string // Mã phải nhận.
		in   string // Đoạn chữ phải có trong detail.
	}{
		{"không phải UTF-8", []byte("{\"format\": 1, \"rules\": [\"\xff\"]}"), problemFile, "UTF-8"},
		{"tệp rỗng", nil, problemFile, "đối tượng"},
		{"không phải đối tượng", []byte(`[]`), problemFile, "đối tượng"},
		{"JSON cắt cụt", []byte(`{"format": 1, "rules": [`), problemFile, "cắt cụt"},
		{"JSON sai cú pháp", []byte(`{"format": 1, "rules": [}]}`), problemFile, "byte"},
		{"chữ thừa sau dấu đóng", append(packageFile(goodRule("a")), " x"...), problemFile, "thừa"},
		{"hai đối tượng nối nhau", append(packageFile(goodRule("a")), "{}"...), problemFile, "thừa"},
		{"thiếu format", []byte(`{"rules": []}`), problemFile, "format"},
		{"format là chuỗi", []byte(`{"format": "1", "rules": []}`), problemFile, "format"},
		{"format là null", []byte(`{"format": null, "rules": []}`), problemFile, "format"},
		{"format là số lẻ", []byte(`{"format": 1.5, "rules": []}`), problemFile, "format"},
		{"format là số âm", []byte(`{"format": -1, "rules": []}`), problemFile, "format"},
		{"format viết hai lần", []byte(`{"format": 1, "format": 1, "rules": []}`), problemFile, "format"},
		{"thiếu rules", []byte(`{"format": 1}`), problemFile, "rules"},
		{"rules là null", []byte(`{"format": 1, "rules": null}`), problemFile, "rules"},
		{"rules là đối tượng", []byte(`{"format": 1, "rules": {}}`), problemFile, "rules"},
		{"rules viết hai lần", []byte(`{"format": 1, "rules": [], "rules": []}`), problemFile, "rules"},
		{"trường lạ ở ngoài cùng", []byte(`{"format": 1, "rules": [], "Format": 2}`), problemFile, `"Format"`},
		// Khuôn mới có thể thêm trường, nên câu trả lời phải là khuôn lạ chứ không phải trường lạ.
		{"khuôn mới hơn", []byte(`{"a": 1, "b": 2, "c": 3, "format": 2, "rules": []}`), problemFormat, "2"},
		{"khuôn số 0", []byte(`{"format": 0, "rules": []}`), problemFormat, "0"},
		{"không có luật nào", packageFile(), problemEmpty, ""},
		{"2.001 luật", packageFile(many...), problemTooMany, "2000"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := readRulesFile("windows-co-ban", tt.data)
			require.Len(t, got.problems, 1)
			require.Equal(t, tt.code, got.problems[0].Code)
			require.Empty(t, got.problems[0].RuleKey)
			require.Contains(t, got.problems[0].Detail, tt.in)
			require.Equal(t, 1, got.bad)
			require.Zero(t, got.count)
			require.Empty(t, got.rules)
		})
	}
	require.Zero(t, readRulesFile("windows-co-ban", packageFile(many[:contract.MaxPackageRules]...)).bad, "đúng 2.000 luật thì nhận")
}

// TestReadRulesFileNamesEachMistake: mỗi chỗ sai của một luật cho đúng mã, đúng luật và đúng trường.
func TestReadRulesFileNamesEachMistake(t *testing.T) {
	problem := func(code, detail string) []ledger.PackageProblem {
		return []ledger.PackageProblem{{RuleKey: "a", Code: code, Detail: detail}}
	}
	for _, tt := range []struct {
		name string
		rule string                  // Luật duy nhất của tệp.
		want []ledger.PackageProblem // Danh sách phải nhận, đúng thứ tự.
	}{
		{"không phải đối tượng", `7`, []ledger.PackageProblem{{Code: problemKey, Detail: "luật thứ 1"}}},
		{"null", `null`, []ledger.PackageProblem{{Code: problemKey, Detail: "luật thứ 1"}}},
		{"thiếu key", goodRule("a", `"key": "a", `, ``), []ledger.PackageProblem{{Code: problemKey, Detail: "luật thứ 1"}}},
		{"key sai khuôn", goodRule("Có Dấu"), []ledger.PackageProblem{{Code: problemKey, Detail: "luật thứ 1"}}},
		{"key là số", goodRule("a", `"key": "a"`, `"key": 7`), []ledger.PackageProblem{{Code: problemKey, Detail: "luật thứ 1"}}},
		{"thiếu key và sai trường khác", goodRule("", `"risk_score": 70`, `"risk_score": 101`), []ledger.PackageProblem{
			{Code: problemKey, Detail: "luật thứ 1"}, {Code: fieldOutOfRange, Detail: "luật thứ 1, risk_score"},
		}},
		{"trường viết hoa", goodRule("a", `"query"`, `"Query"`), []ledger.PackageProblem{
			{RuleKey: "a", Code: problemUnknown, Detail: `"Query"`}, {RuleKey: "a", Code: fieldRequired, Detail: "query"},
		}},
		{"trường lạ có NUL", goodRule("a", `"key"`, `"x\u0000y": 1, "key"`), problem(problemUnknown, `"x?y"`)},
		{"trường lạ rất dài", goodRule("a", `"key"`, `"`+strings.Repeat("đ", 5000)+`": 1, "key"`), problem(problemUnknown, `"`+strings.Repeat("đ", maxFieldName)+`…"`)},
		{"trường viết ba lần", goodRule("a", `"risk_score": 70`, `"risk_score": 1, "risk_score": 2, "risk_score": 3`), problem(problemFieldTwice, `"risk_score"`)},
		// Lấy giá trị sau cùng hay đầu tiên đều có thể chạy sai luật, nên câu truy vấn thứ hai cũng không được dùng.
		{"câu truy vấn viết hai lần", goodRule("a", `"query"`, `"query": "|", "query"`), problem(problemFieldTwice, `"query"`)},
		{"key viết hai lần", goodRule("a", `"key": "a"`, `"key": "a", "key": "b"`), problem(problemFieldTwice, `"key"`)},
		{"severity_id là null", goodRule("a", `"severity_id": 4`, `"severity_id": null`), problem(problemFieldType, "severity_id")},
		{"số âm", goodRule("a", `"window_seconds": 0`, `"window_seconds": -1`), problem(problemFieldType, "window_seconds")},
		{"số lẻ", goodRule("a", `"every_seconds": 1`, `"every_seconds": 1.0`), problem(problemFieldType, "every_seconds")},
		{"số viết kiểu mũ", goodRule("a", `"every_seconds": 1`, `"every_seconds": 1e2`), problem(problemFieldType, "every_seconds")},
		{"số quá 32 bit", goodRule("a", `"risk_score": 70`, `"risk_score": 4294967296`), problem(problemFieldType, "risk_score")},
		{"số viết thành chuỗi", goodRule("a", `"risk_score": 70`, `"risk_score": "70"`), problem(problemFieldType, "risk_score")},
		{"đúng sai viết thành số", goodRule("a", `"alert_per_event": false`, `"alert_per_event": 0`), problem(problemFieldType, "alert_per_event")},
		{"tên là null", goodRule("a", `"name": "Tải tệp bằng certutil"`, `"name": null`), problem(problemFieldType, "name")},
		{"mảng là null", goodRule("a", `"entity_fields": []`, `"entity_fields": null`), problem(problemFieldType, "entity_fields")},
		{"phần tử mảng là null", goodRule("a", `["T1105"]`, `["T1105", null]`), problem(problemFieldType, "attack")},
		{"tên rỗng", goodRule("a", `Tải tệp bằng certutil`, ` `), problem(fieldRequired, "name")},
		{"tên quá dài", goodRule("a", `Tải tệp bằng certutil`, strings.Repeat("a", 5000)), problem(fieldTooLong, "name")},
		{"số ngoài khoảng", goodRule("a", `"every_seconds": 1`, `"every_seconds": 2`), problem(fieldOutOfRange, "every_seconds")},
		{"câu truy vấn có chữ lạ", goodRule("a", `class_uid=1007 activity_id=1`, `mọi thứ ; ở đây`), nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := readRulesFile("windows-co-ban", packageFile(tt.rule))
			require.Equal(t, 1, got.count)
			require.Equal(t, 1, got.bad)
			require.Empty(t, got.rules)
			if tt.want == nil { // Mã của gói pipe: chỉ kiểm nó chỉ tới câu truy vấn và vị trí tính bằng ký tự.
				require.NotEmpty(t, got.problems)
				for _, p := range got.problems {
					require.Equal(t, "a", p.RuleKey)
					require.Regexp(t, `^query, ký tự [0-9]+: `, p.Detail)
				}
				return
			}
			require.Equal(t, tt.want, got.problems)
		})
	}
}

// TestReadRulesFileChecksEveryRule: luật thứ 3 và 17 cùng sai thì cả hai được nêu tên, và mã trùng chỉ báo ở luật đứng
// sau.
func TestReadRulesFileChecksEveryRule(t *testing.T) {
	rules := make([]string, 20)
	for i := range rules {
		rules[i] = goodRule(fmt.Sprintf("luat-%d", i+1))
	}
	rules[2] = goodRule("luat-3", `"risk_score": 70`, `"risk_score": 700`, `"group_seconds": 86400`, `"group_seconds": 1`)
	rules[16] = goodRule("luat-17", `["T1105"]`, `["1105"]`)
	rules[19] = goodRule("luat-1")
	got := readRulesFile("windows-co-ban", packageFile(rules...))
	require.Equal(t, []ledger.PackageProblem{
		{RuleKey: "luat-3", Code: fieldOutOfRange, Detail: "group_seconds"},
		{RuleKey: "luat-3", Code: fieldOutOfRange, Detail: "risk_score"},
		{RuleKey: "luat-17", Code: fieldInvalid, Detail: "attack"},
		{RuleKey: "luat-1", Code: problemKeyTwice, Detail: "luật thứ 20"},
	}, got.problems)
	require.Equal(t, 3, got.bad, "đếm số luật sai, không đếm số lỗi")
	require.Equal(t, 20, got.count)
}

// TestReadRulesFileCutsProblemList: 20 gói bị từ chối đủ làm phản hồi vượt trần gRPC nếu danh sách không bị cắt; số luật
// sai vẫn đếm đủ.
func TestReadRulesFileCutsProblemList(t *testing.T) {
	t.Run("theo số dòng", func(t *testing.T) {
		rules := make([]string, 300)
		for i := range rules {
			rules[i] = goodRule(fmt.Sprintf("luat-%d", i), `"risk_score": 70`, `"risk_score": 700`)
		}
		got := readRulesFile("windows-co-ban", packageFile(rules...))
		require.Len(t, got.problems, contract.MaxPackageProblems)
		require.Equal(t, 300, got.bad)
	})
	t.Run("một luật có rất nhiều trường lạ", func(t *testing.T) {
		var extra strings.Builder
		for i := range 5000 {
			fmt.Fprintf(&extra, `"x%d": 1, `, i)
		}
		got := readRulesFile("windows-co-ban", packageFile(goodRule("a", `"key"`, extra.String()+`"key"`)))
		require.Len(t, got.problems, contract.MaxPackageProblems)
		require.Equal(t, 1, got.bad)
	})
	t.Run("theo số byte", func(t *testing.T) {
		// Mỗi dòng dài nhất có thể: ký tự 3 byte, lặp tới trần 200 ký tự.
		long := strings.Repeat("ế", 1000)
		problems := make([]ledger.PackageProblem, contract.MaxPackageProblems)
		for i := range problems {
			problems[i] = ledger.PackageProblem{RuleKey: "a", Code: problemUnknown, Detail: long}
		}
		var got rulesFile
		got.report(problems)
		data, err := json.Marshal(got.problems)
		require.NoError(t, err)
		require.Less(t, len(got.problems), contract.MaxPackageProblems)
		require.LessOrEqual(t, len(data), contract.MaxPackageProblemBytes+contract.MaxPackageProblems) // Cộng các dấu phẩy.
	})
}

// TestReadRulesFileStopsEarlyOnHugeArray: tệp 20 MiB toàn {} là khoảng 7 triệu luật. Phải dừng ở luật thứ 2.001 và không
// chiếm quá vài lần cỡ tệp, không thì một gói làm tiến trình hết bộ nhớ.
func TestReadRulesFileStopsEarlyOnHugeArray(t *testing.T) {
	const size = 20 << 20
	data := append([]byte(`{"format": 1, "rules": [{}`), bytes.Repeat([]byte(`,{}`), size/3)...)
	data = append(data, `]}`...)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	got := readRulesFile("windows-co-ban", data)
	runtime.ReadMemStats(&after)
	require.Equal(t, problemTooMany, got.problems[0].Code)
	require.Zero(t, got.count)
	allocated := after.TotalAlloc - before.TotalAlloc // Tổng đã cấp, kể cả phần đã thu hồi, nên chặn trên của phần đang giữ.
	t.Logf("cấp phát %d MiB cho tệp %d MiB", allocated>>20, len(data)>>20)
	require.Less(t, allocated, uint64(6*size))
}
