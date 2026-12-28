package alertmanagement

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// cefSamples là thư mục mẫu dùng chung với phần gửi SIEM. Tệp .cef là dòng của tệp
// xuất; tệp .siem.cef cạnh nó do test của alertcontract kiểm.
const cefSamples = "../contract/alertcontract/testdata/cef"

// sampleRecord đọc một bản tin mẫu thành hồ sơ của cảnh báo vừa tạo từ đúng bản tin
// đó. Không dùng alertcontract.Decode ở đây vì có mẫu cố ý mang tên luật nhiều dòng,
// thứ mà Decode từ chối.
func sampleRecord(t *testing.T, value []byte) exportRecord {
	t.Helper()
	var p struct {
		SeverityID  uint32 `json:"severity_id"`
		StartTime   int64  `json:"start_time"`
		EndTime     int64  `json:"end_time"`
		Count       uint64 `json:"count"`
		FindingInfo struct {
			UID      string `json:"uid"`
			Title    string `json:"title"`
			Analytic struct {
				UID uuid.UUID `json:"uid"`
			} `json:"analytic"`
			Attacks []struct {
				Technique struct {
					UID string `json:"uid"`
				} `json:"technique"`
			} `json:"attacks"`
		} `json:"finding_info"`
		Observables []struct {
			Name   string                       `json:"name"`
			TypeID alertcontract.ObservableType `json:"type_id"`
			Value  string                       `json:"value"`
		} `json:"observables"`
		EDR struct {
			Source string `json:"source"`
			Agents []struct {
				AgentID  uuid.UUID `json:"agent_id"`
				Hostname string    `json:"hostname"`
				LastSeen int64     `json:"last_seen"`
			} `json:"agents"`
			Evidence []struct {
				DispositionID int `json:"disposition_id"`
			} `json:"evidence"`
			IoC *struct {
				Value string `json:"value"`
			} `json:"ioc"`
		} `json:"edr"`
	}
	require.NoError(t, json.Unmarshal(value, &p))
	id, err := parseAlertID(p.FindingInfo.UID)
	require.NoError(t, err, "ID cảnh báo của mẫu phải là 64 ký tự hex")

	record := exportRecord{Alert: Alert{
		ID: id, Source: p.EDR.Source, RuleID: p.FindingInfo.Analytic.UID, Title: p.FindingInfo.Title,
		Severity: p.SeverityID, EventCount: p.Count, Status: "new",
		FirstSeen: time.UnixMilli(p.StartTime).UTC(), LastSeen: time.UnixMilli(p.EndTime).UTC(),
	}}
	for _, a := range p.FindingInfo.Attacks {
		record.Attacks = append(record.Attacks, a.Technique.UID)
	}
	for _, o := range p.Observables {
		record.Observables = append(record.Observables, alertcontract.Observable{Name: o.Name, Type: o.TypeID, Value: o.Value})
	}
	// Kho trả bản cài thấy muộn nhất trước, đếm chúng và lấy tên của dòng đầu.
	for _, a := range p.EDR.Agents {
		record.Agents = append(record.Agents, alertcontract.Agent{ID: a.AgentID, Hostname: a.Hostname, LastSeen: time.UnixMilli(a.LastSeen).UTC()})
	}
	slices.SortFunc(record.Agents, func(a, b alertcontract.Agent) int { return b.LastSeen.Compare(a.LastSeen) })
	record.AgentCount = uint32(len(record.Agents))
	if len(record.Agents) > 0 {
		record.LatestHostname = record.Agents[0].Hostname
	}
	if p.EDR.IoC != nil {
		record.IoC = p.EDR.IoC.Value
	}
	// Sự kiện mẫu của các tệp xếp theo giờ, nên giá trị cuối cùng khác 0 là của sự
	// kiện muộn nhất có kết quả xử lý, đúng cách kho chọn.
	for _, e := range p.EDR.Evidence {
		if e.DispositionID != 0 {
			record.Disposition = e.DispositionID
		}
	}
	return record
}

// TestBuildCEFMatchesSharedSamples giữ dòng CEF đúng như bộ mẫu chung: tên luật có
// dấu gạch đứng và xuống dòng, đường dẫn Windows, IPv6 và tiếng Việt.
func TestBuildCEFMatchesSharedSamples(t *testing.T) {
	samples, err := filepath.Glob(filepath.Join(cefSamples, "*.json"))
	require.NoError(t, err)
	require.Len(t, samples, 5, "thiếu mẫu thì test không kiểm được gì")
	for _, path := range samples {
		name := strings.TrimSuffix(filepath.Base(path), ".json")
		t.Run(name, func(t *testing.T) {
			value, err := os.ReadFile(path)
			require.NoError(t, err)
			want, err := os.ReadFile(filepath.Join(cefSamples, name+".cef"))
			require.NoError(t, err)
			require.Equal(t, string(want), string(buildCEF([]exportRecord{sampleRecord(t, value)})))
		})
	}
}

// TestBuildCEFCountsMachinesBeyondTheOnesRead kiểm số Máy lấy từ cột đếm của kho,
// không đếm lại danh sách Máy: kho chỉ đọc 100 Máy thấy gần nhất của một cảnh báo.
func TestBuildCEFCountsMachinesBeyondTheOnesRead(t *testing.T) {
	record := exportRecord{
		Alert:  Alert{Source: "rule", Title: "a", Severity: 2, Status: "new", AgentCount: 250, LatestHostname: "KT-01"},
		Agents: []alertcontract.Agent{{ID: uuid.UUID{15: 1}, Hostname: "KT-01"}},
	}
	require.Contains(t, string(buildCEF([]exportRecord{record})), " dhost=KT-01 cn1Label=HostCount cn1=250 cs4Label=Hosts cs4=KT-01 ")
}

// FuzzBuildCEFOneLinePerAlert kiểm không chuỗi nào chèn được thêm dòng hay thêm cột
// ở phần đầu: mỗi cảnh báo đúng một dòng, phần đầu đúng bảy dấu gạch đứng chưa thoát.
func FuzzBuildCEFOneLinePerAlert(f *testing.F) {
	f.Add("a|b\nc", `x\`, "KT-05")
	f.Add("\r\n|\\|", "k=v\r\ncs1=y", "a b")
	f.Fuzz(func(t *testing.T, title, value, hostname string) {
		record := exportRecord{Alert: Alert{Title: title, LatestHostname: hostname, Source: "rule", Status: "new", Severity: 2}}
		record.Observables = []alertcontract.Observable{{Name: "user.name", Type: alertcontract.ObservableUser, Value: value}}
		out := string(buildCEF([]exportRecord{record, record}))
		require.NotContains(t, out, "\r")
		require.NotContains(t, out, "\u2028")
		require.NotContains(t, out, "\u2029")
		lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		require.Len(t, lines, 2)
		require.Equal(t, lines[0], lines[1])
		require.GreaterOrEqual(t, unescapedPipes(lines[0]), 7)
		// Bảy dấu đầu tiên tách bảy phần đầu; dấu nằm sau đó thuộc phần mở rộng.
		require.True(t, strings.HasPrefix(cefField(lines[0], 7), "cs1Label=AlertID "), lines[0])
	})
}

// unescapedPipes đếm dấu gạch đứng không đứng sau một số lẻ dấu gạch chéo ngược.
func unescapedPipes(line string) int {
	count, escaped := 0, false
	for _, r := range line {
		switch {
		case escaped:
			escaped = false
		case r == '\\':
			escaped = true
		case r == '|':
			count++
		}
	}
	return count
}

// cefField trả phần còn lại của dòng sau dấu gạch đứng chưa thoát thứ n.
func cefField(line string, n int) string {
	escaped := false
	for i, r := range line {
		switch {
		case escaped:
			escaped = false
		case r == '\\':
			escaped = true
		case r == '|':
			if n--; n == 0 {
				return line[i+1:]
			}
		}
	}
	return ""
}

// stixSchemas là bộ JSON Schema của OASIS, chép vào repo để test không phải tải mạng.
const stixSchemas = "testdata/stix-schema"

// stixBundleSchema biên dịch schema của bundle. Mỗi tệp được đăng ký theo $id của
// nó, nên mọi $ref tương đối giải ra tệp trong repo.
func stixBundleSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	compiler := jsonschema.NewCompiler()
	files, err := filepath.Glob(filepath.Join(stixSchemas, "*", "*.json"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	bundle := ""
	for _, path := range files {
		file, err := os.Open(path)
		require.NoError(t, err)
		document, err := jsonschema.UnmarshalJSON(file)
		require.NoError(t, file.Close())
		require.NoError(t, err, path)
		id, ok := document.(map[string]any)["$id"].(string)
		require.True(t, ok, "%s thiếu $id", path)
		require.NoError(t, compiler.AddResource(id, document))
		if strings.HasSuffix(path, filepath.Join("common", "bundle.json")) {
			bundle = id
		}
	}
	schema, err := compiler.Compile(bundle)
	require.NoError(t, err)
	return schema
}

// requireValidSTIX kiểm tệp là một bundle đúng schema và mọi tham chiếu "_ref" trỏ
// tới một đối tượng có trong bundle, mỗi ID một lần. Schema không kiểm hai điều sau.
// Trả các đối tượng theo ID.
func requireValidSTIX(t *testing.T, schema *jsonschema.Schema, content []byte) map[string]map[string]any {
	t.Helper()
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
	require.NoError(t, err)
	require.NoError(t, schema.Validate(document))

	var bundle struct {
		Objects []map[string]any `json:"objects"`
	}
	require.NoError(t, json.Unmarshal(content, &bundle))
	objects := map[string]map[string]any{}
	for _, object := range bundle.Objects {
		id := object["id"].(string)
		require.NotContains(t, objects, id, "ID lặp trong bundle")
		require.True(t, strings.HasPrefix(id, object["type"].(string)+"--"), id)
		objects[id] = object
	}
	for _, object := range bundle.Objects {
		for name, value := range object {
			var refs []any
			switch {
			case strings.HasSuffix(name, "_ref"):
				refs = []any{value}
			case strings.HasSuffix(name, "_refs"):
				refs = value.([]any)
			}
			for _, ref := range refs {
				require.Contains(t, objects, ref, "%s của %s trỏ ra ngoài bundle", name, object["id"])
			}
		}
	}
	return objects
}

// ofType trả các đối tượng của một loại.
func ofType(objects map[string]map[string]any, kind string) []map[string]any {
	var found []map[string]any
	for _, object := range objects {
		if object["type"] == kind {
			found = append(found, object)
		}
	}
	return found
}

// stixRecords dựng hai cảnh báo của cùng một luật: cảnh báo đầu có đủ mọi phần,
// cảnh báo sau không có đối tượng, không có Máy và không có mã MITRE.
func stixRecords() []exportRecord {
	at := func(minute int) time.Time { return time.Date(2026, 12, 20, 8, minute, 0, 500e6, time.UTC) }
	rule := uuid.MustParse("0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f")
	agent := func(last byte, hostname string) alertcontract.Agent {
		return alertcontract.Agent{ID: uuid.UUID{15: last}, Hostname: hostname, LastSeen: at(2)}
	}
	return []exportRecord{
		{
			Alert: Alert{
				ID: alertcontract.AlertID{1}, Source: "rule", RuleID: rule, RuleVersion: 3, Title: "IP đăng nhập sai quá 10 lần",
				Attacks: []string{"T1110", "T1110.001"}, Severity: 4, EventCount: 13,
				FirstSeen: at(0), LastSeen: at(2), LastReceived: at(3), Status: "in_progress",
			},
			CreatedAt: at(1), StatusChangedAt: at(5),
			Agents: []alertcontract.Agent{agent(1, "KT-05"), agent(2, "")},
			Observables: []alertcontract.Observable{
				{Name: "src_endpoint.ip", Type: alertcontract.ObservableIP, Value: "192.0.2.10"},
				{Name: "dst_endpoint.ip", Type: alertcontract.ObservableIP, Value: "2001:db8::10"},
				{Name: "user.name", Type: alertcontract.ObservableUser, Value: "nva"},
				{Name: "user.name", Type: alertcontract.ObservableUser, Value: "Nguyễn <a>&b"},
				{Name: "file.name", Type: alertcontract.ObservableFileName, Value: "eicar.com"},
				{Name: "file.hash.sha256", Type: alertcontract.ObservableHash, Value: "275a021bbfb6489e54d471899f7db9d1663fc695ec2fe2a2c4538aabf651fd0f"},
				{Name: "file.path", Type: alertcontract.ObservableOther, Value: `C:\a\eicar.com`},
			},
		},
		{
			Alert: Alert{
				ID: alertcontract.AlertID{2}, Source: "rule", RuleID: rule, RuleVersion: 3, Title: "IP đăng nhập sai quá 10 lần",
				Severity: 2, EventCount: 0, FirstSeen: at(10), LastSeen: at(10), LastReceived: at(11), Status: "new",
			},
			CreatedAt: at(11),
		},
	}
}

// TestBuildSTIXPassesSchema kiểm bundle của hai cảnh báo và của các mẫu CEF đúng
// schema STIX 2.1 của OASIS.
func TestBuildSTIXPassesSchema(t *testing.T) {
	schema := stixBundleSchema(t)
	content, err := buildSTIX(stixRecords())
	require.NoError(t, err)
	requireValidSTIX(t, schema, content)

	samples, err := filepath.Glob(filepath.Join(cefSamples, "*.json"))
	require.NoError(t, err)
	var records []exportRecord
	for _, path := range samples {
		value, err := os.ReadFile(path)
		require.NoError(t, err)
		record := sampleRecord(t, value)
		record.CreatedAt, record.LastReceived = record.FirstSeen, record.LastSeen
		records = append(records, record)
	}
	content, err = buildSTIX(records)
	require.NoError(t, err)
	requireValidSTIX(t, schema, content)

	// Schema phải thật sự bắt lỗi, nếu không mọi phép kiểm ở trên đều qua.
	broken, err := jsonschema.UnmarshalJSON(strings.NewReader(strings.Replace(string(content), `"count":`, `"count":-`, 1)))
	require.NoError(t, err)
	require.Error(t, schema.Validate(broken))
}

// TestBuildSTIXObjects kiểm mỗi phần của cảnh báo thành đúng đối tượng theo bảng ở
// 06.19 mục 7. ID của đối tượng quan sát được tính độc lập bằng uuid5 của Python
// trên JSON chuẩn hoá, để nền tảng khác nạp vào không tạo bản thứ hai.
func TestBuildSTIXObjects(t *testing.T) {
	content, err := buildSTIX(stixRecords())
	require.NoError(t, err)
	objects := requireValidSTIX(t, stixBundleSchema(t), content)

	for kind, count := range map[string]int{
		"sighting": 2, "indicator": 1, "attack-pattern": 2, "relationship": 2, "identity": 2, "observed-data": 1,
		"ipv4-addr": 1, "ipv6-addr": 1, "user-account": 2, "file": 2,
	} {
		require.Len(t, ofType(objects, kind), count, kind)
	}
	for _, id := range []string{
		"ipv4-addr--a2fbe2c6-009e-52e0-b452-90b71e3109c2",
		"ipv6-addr--b7b5453e-3c50-5e2e-a8f9-538df72abf4a",
		"user-account--f7febea2-a1bc-538b-9b57-2705e93c7353",
		"user-account--d15b7cf4-7e75-564f-9cfc-9a82194f753e",
		"file--81cd5849-b574-5c68-837c-27b66888141d",
		"file--00f91c70-2975-500a-919c-fe3a0d6c125a",
	} {
		require.Contains(t, objects, id)
	}

	indicator := ofType(objects, "indicator")[0]
	require.Equal(t, "rule_id=0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f rule_version=3", indicator["pattern"])
	require.NotContains(t, indicator["name"], "đăng nhập", "chỉ ghi ID và phiên bản luật")

	var full, bare map[string]any
	for _, sighting := range ofType(objects, "sighting") {
		if sighting["description"] != "IP đăng nhập sai quá 10 lần" {
			t.Fatalf("mô tả lạ: %v", sighting["description"])
		}
		if sighting["count"] == float64(13) {
			full = sighting
		} else {
			bare = sighting
		}
	}
	require.Equal(t, indicator["id"], full["sighting_of_ref"])
	require.Equal(t, indicator["id"], bare["sighting_of_ref"])
	require.Equal(t, []any{"severity:high", "status:in_progress"}, full["labels"])
	require.Equal(t, []any{map[string]any{"source_name": "EDR Server", "external_id": alertcontract.AlertID{1}.String()}}, full["external_references"])
	require.Equal(t, "2026-12-20T08:00:00.500Z", full["first_seen"])
	require.Equal(t, "2026-12-20T08:02:00.500Z", full["last_seen"])
	require.Equal(t, "2026-12-20T08:01:00.500Z", full["created"])
	require.Equal(t, "2026-12-20T08:05:00.500Z", full["modified"], "đổi trạng thái sau bản tin cuối")
	require.Len(t, full["where_sighted_refs"], 2)
	require.Len(t, full["observed_data_refs"], 1)
	require.NotContains(t, bare, "where_sighted_refs")
	require.NotContains(t, bare, "observed_data_refs")
	require.Equal(t, "2026-12-20T08:11:00.500Z", bare["modified"])

	observed := ofType(objects, "observed-data")[0]
	require.Equal(t, float64(13), observed["number_observed"])
	require.Len(t, observed["object_refs"], 6)
	require.Equal(t, full["modified"], observed["modified"])

	var names []any
	for _, identity := range ofType(objects, "identity") {
		require.Equal(t, "system", identity["identity_class"])
		names = append(names, identity["name"])
	}
	require.ElementsMatch(t, []any{"KT-05", "00000000-0000-0000-0000-000000000002"}, names, "bản cài chưa có tên thì dùng ID")
}

// TestBuildSTIXStableIdentifiers kiểm xuất hai lần ra đúng cùng một tệp, và đổi
// trạng thái chỉ đổi nội dung cùng "modified", không đổi ID nào.
func TestBuildSTIXStableIdentifiers(t *testing.T) {
	first, err := buildSTIX(stixRecords())
	require.NoError(t, err)
	second, err := buildSTIX(stixRecords())
	require.NoError(t, err)
	require.Equal(t, string(first), string(second))

	changed := stixRecords()
	changed[0].Status, changed[0].StatusChangedAt = "resolved", changed[0].StatusChangedAt.Add(time.Hour)
	third, err := buildSTIX(changed)
	require.NoError(t, err)
	schema := stixBundleSchema(t)
	before, after := requireValidSTIX(t, schema, first), requireValidSTIX(t, schema, third)
	require.ElementsMatch(t, slices.Collect(maps.Keys(before)), slices.Collect(maps.Keys(after)))
	for id, object := range after {
		if object["type"] == "sighting" && object["count"] == float64(13) {
			require.Equal(t, "2026-12-20T09:05:00.500Z", object["modified"])
			require.NotEqual(t, before[id]["labels"], object["labels"])
		}
	}
}
