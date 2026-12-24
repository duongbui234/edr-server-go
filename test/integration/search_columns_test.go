package integration

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// searchColumns là tám cột tách riêng của migration 00003 (LLD 9.9 mục 3), kèm biểu
// thức đọc JSON mà internal/pipe dùng trước khi có cột. Hai cách phải cho cùng giá
// trị, nếu không thì đổi sang cột làm đổi kết quả của luật và của trang Sự kiện.
var searchColumns = []struct {
	column string // Tên cột trong bảng events.
	json   string // Biểu thức đọc cùng trường từ cột raw.
}{
	{"process_name", `JSONExtract(raw, 'process', 'name', 'Nullable(String)')`},
	{"process_cmd_line", `JSONExtract(raw, 'process', 'cmd_line', 'Nullable(String)')`},
	{"process_file_path", `JSONExtract(raw, 'process', 'file', 'path', 'Nullable(String)')`},
	{"file_path", `JSONExtract(raw, 'file', 'path', 'Nullable(String)')`},
	{"dst_ip", `toIPv6OrNull(JSONExtractString(raw, 'dst_endpoint', 'ip'))`},
	{"process_pid", `JSONExtract(raw, 'process', 'pid', 'Nullable(Int64)')`},
	{"parent_pid", `JSONExtract(raw, 'process', 'parent_process', 'pid', 'Nullable(Int64)')`},
	{"actor_pid", `JSONExtract(raw, 'actor', 'process', 'pid', 'Nullable(Int64)')`},
}

// searchRaws là các dạng JSON mà cột phải đọc đúng. want là giá trị của tám cột theo
// thứ tự searchColumns, viết tay; nil là trường vắng mặt. want rỗng (không phải tám
// phần tử) nghĩa là chỉ so với cách đọc JSON: dữ liệu sai kiểu không có giá trị "đúng"
// nào ngoài giá trị mà hệ thống đã trả trước khi có cột.
var searchRaws = []struct {
	name string
	raw  string
	want []any
}{
	{
		name: "đủ trường",
		raw: `{"process":{"name":"certutil.exe","cmd_line":"certutil -urlcache","pid":4312,` +
			`"file":{"path":"C:\\Windows\\certutil.exe"},"parent_process":{"pid":1000}},` +
			`"actor":{"process":{"pid":888}},"file":{"path":"C:\\tmp\\a.exe"},"dst_endpoint":{"ip":"198.51.100.9"}}`,
		want: []any{"certutil.exe", "certutil -urlcache", `C:\Windows\certutil.exe`, `C:\tmp\a.exe`,
			"::ffff:198.51.100.9", float64(4312), float64(1000), float64(888)},
	},
	{name: "vắng cả tám trường", raw: `{"edr":{}}`, want: []any{nil, nil, nil, nil, nil, nil, nil, nil}},
	{
		// "Trường rỗng" khác "không có trường": so != khớp cái trước, không khớp cái sau.
		name: "chuỗi rỗng và số không",
		raw: `{"process":{"name":"","cmd_line":"","pid":0,"file":{"path":""},"parent_process":{"pid":0}},` +
			`"actor":{"process":{"pid":0}},"file":{"path":""},"dst_endpoint":{"ip":""}}`,
		want: []any{"", "", "", "", nil, float64(0), float64(0), float64(0)},
	},
	{
		name: "IPv6",
		raw:  `{"dst_endpoint":{"ip":"2001:db8::5"}}`,
		want: []any{nil, nil, nil, nil, "2001:db8::5", nil, nil, nil},
	},
	{
		name: "IP không đọc được",
		raw:  `{"dst_endpoint":{"ip":"không phải IP"}}`,
		want: []any{nil, nil, nil, nil, nil, nil, nil, nil},
	},
	{
		name: "sai kiểu",
		raw: `{"process":{"name":7,"cmd_line":{"a":1},"pid":"4312","file":{"path":["x"]},"parent_process":{"pid":true}},` +
			`"actor":{"process":{"pid":1.5}},"file":{"path":false},"dst_endpoint":{"ip":42}}`,
	},
	{name: "số quá lớn", raw: `{"process":{"pid":99999999999999999999,"name":null}}`},
	{name: "JSON cụt", raw: `{"process":{"name":"x","cmd_line":`},
	{name: "không phải object", raw: `["process"]`},
}

// searchColumnValues đọc tám cột và tám biểu thức JSON của mọi dòng thuộc agent,
// theo thứ tự record_seq. Hai lát trả về: giá trị theo cột và giá trị theo JSON, mỗi
// dòng tám phần tử; nil là NULL.
func searchColumnValues(t *testing.T, store *eventStore, agent string) (columns, fromJSON [][]any) {
	t.Helper()
	selected := make([]string, 0, 2*len(searchColumns))
	for i, c := range searchColumns {
		selected = append(selected, c.column+" AS c"+strconv.Itoa(i), c.json+" AS j"+strconv.Itoa(i))
	}
	out := store.queryAsAdmin(t, "SELECT "+strings.Join(selected, ", ")+" FROM edr.events WHERE agent_id = '"+agent+
		"' ORDER BY record_seq FORMAT JSONEachRow SETTINGS output_format_json_quote_64bit_integers = 0")
	decoder := json.NewDecoder(strings.NewReader(out))
	for decoder.More() {
		var row map[string]any
		require.NoError(t, decoder.Decode(&row), out)
		var c, j []any
		for i := range searchColumns {
			c = append(c, row["c"+strconv.Itoa(i)])
			j = append(j, row["j"+strconv.Itoa(i)])
		}
		columns, fromJSON = append(columns, c), append(fromJSON, j)
	}
	return columns, fromJSON
}

// insertSearchRaws ghi một dòng cho mỗi phần tử của searchRaws qua events_raw, đúng
// đường Event sink đi, và trả mã bản cài riêng của lượt ghi.
func insertSearchRaws(t *testing.T, store *eventStore) string {
	t.Helper()
	agent, group := uuid.NewString(), uuid.NewString()
	rows := make([]eventStoreRow, len(searchRaws))
	for i, tt := range searchRaws {
		rows[i] = testStoreRow(agent, group, 1, int64(i+1), time.Now().UTC().Add(-time.Minute))
		rows[i].Raw = tt.raw
	}
	store.insertAsSink(t, rows...)
	return agent
}

// requireSearchColumns kiểm mọi dòng của agent: cột đọc giống JSON, và giống giá trị
// viết tay khi searchRaws có ghi.
func requireSearchColumns(t *testing.T, store *eventStore, agent string) {
	t.Helper()
	columns, fromJSON := searchColumnValues(t, store, agent)
	// Đủ số dòng nghĩa là JSON hỏng không làm lần ghi nào thất bại.
	require.Len(t, columns, len(searchRaws))
	for i, tt := range searchRaws {
		require.Equal(t, fromJSON[i], columns[i], "cột khác cách đọc JSON: %s", tt.name)
		if tt.want != nil {
			require.Equal(t, tt.want, columns[i], tt.name)
		}
	}
}

// Tám cột tách riêng cho cùng giá trị như đọc JSON, cho dòng ghi sau migration lẫn
// dòng ghi trước đó, và migration chạy lại được.
func TestSearchColumnsReadLikeTheJSON(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{})
	requireSearchColumns(t, store, insertSearchRaws(t, store))

	// Dựng lại kho như trước migration 00003: bỏ tám cột và dòng ghi phiên bản. Dòng ghi
	// lúc này nằm trong phần dữ liệu không có cột, như dữ liệu thật trước khi nâng cấp.
	drops := make([]string, len(searchColumns))
	for i, c := range searchColumns {
		drops[i] = "DROP COLUMN " + c.column
	}
	store.queryAsAdmin(t, "ALTER TABLE edr.events "+strings.Join(drops, ", ")+" SETTINGS mutations_sync = 2")
	forget := "ALTER TABLE edr.schema_migrations DELETE WHERE version = 3 SETTINGS mutations_sync = 2"
	store.queryAsAdmin(t, forget)
	before := insertSearchRaws(t, store)

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	output, err := store.migrate(ctx, nil)
	require.NoError(t, err, output)
	requireSearchColumns(t, store, before)

	// Chạy lại cả tệp 00003 khi cột đã có: ClickHouse không có giao dịch cho DDL, nên lần
	// chạy sau một lỗi giữa chừng gặp đúng tình huống này.
	store.queryAsAdmin(t, forget)
	output, err = store.migrate(ctx, nil)
	require.NoError(t, err, output)
	requireSearchColumns(t, store, before)
}

// Mỗi trong tám trường có cột riêng làm được điều kiện của luật lọc, trường gộp của
// cảnh báo và trường đếm của luật đếm. Câu quét áp lại điều kiện trên bảng tạm chỉ có
// các cột được liệt kê, nên thiếu một cột thì cả lô luật không quét được.
func TestScanUsesEverySearchColumn(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	// sample dựng một sự kiện có đủ tám trường; name là tên tiến trình, n phân biệt giá trị
	// của bảy trường còn lại.
	sample := func(name, n string, pid int) scanRow {
		return lab.event(t, 1007, 1, map[string]any{
			"process": map[string]any{"name": name, "cmd_line": "a -x" + n, "pid": 10 + pid,
				"file": map[string]any{"path": `C:\A\` + n + `.exe`}, "parent_process": map[string]any{"pid": 20 + pid}},
			"actor": map[string]any{"process": map[string]any{"pid": 30 + pid}},
			"file":  map[string]any{"path": `C:\F\` + n}, "dst_endpoint": map[string]any{"ip": "198.51.100." + n},
		}, nil)
	}
	first := sample("a.exe", "9", 0)
	second := sample("A.EXE", "9", 0) // Chữ hoa: thực thể và phép so không phân biệt hoa thường.
	other := sample("b.exe", "8", 1)
	missing := lab.event(t, 1007, 1, map[string]any{"edr": map[string]any{}}, nil)
	lab.put(t, first, second, other, missing)

	tests := []struct {
		field  string // Tên trường trong câu truy vấn.
		value  string // Giá trị của first và second như người dùng gõ.
		entity string // Thực thể mà cảnh báo gộp theo, đã chuẩn hoá.
	}{
		{"process.name", `a.exe`, `a.exe`},
		{"process.cmd_line", `"a -x9"`, `a -x9`},
		{"process.file.path", `"C:\A\9.exe"`, `c:\a\9.exe`},
		{"file.path", `"C:\F\9"`, `c:\f\9`},
		{"dst_endpoint.ip", `198.51.100.9`, `198.51.100.9`},
		{"process.pid", `10`, `10`},
		{"process.parent_process.pid", `20`, `20`},
		{"actor.process.pid", `30`, `30`},
	}
	require.Len(t, tests, len(searchColumns))
	want := eventIDs(first, second)
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			// Điều kiện lọc và trường gộp.
			result := lab.scan(t, noHolds(), lab.second(0), 100, program(t, tt.field+"="+tt.value, tt.field))
			require.Equal(t, want, matched(result, 1)[0])
			for _, m := range result.Matches {
				require.Equal(t, tt.entity, m.Entity)
			}
			// Luật đếm: hai sự kiện cùng giá trị đạt ngưỡng, một sự kiện giá trị khác và một
			// sự kiện không có trường thì không.
			rule := counting(t, "class_uid=1007 | stats count by "+tt.field+" | where count >= 2", 10*time.Minute)
			require.Equal(t, want, lab.count(t, rule, lab.seconds(0, 1)))
		})
	}
}
