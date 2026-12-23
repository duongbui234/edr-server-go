package alertcontract

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/recordcontract"
)

// requireRecordError kiểm err là *RecordError mang đúng mã. Alert Management
// ghi mã này vào alert_reject.error_code.
func requireRecordError(t *testing.T, err error, code string) {
	t.Helper()
	var record *RecordError
	require.ErrorAs(t, err, &record)
	require.Equal(t, code, record.Code, "lỗi: %v", err)
	require.Contains(t, recordcontract.ErrorCodes(), record.Code)
	require.ErrorIs(t, err, record.Err)
}

// goldenWith trả nội dung tệp mẫu sau khi edit sửa cây JSON của nó.
func goldenWith(t *testing.T, edit func(root map[string]any)) []byte {
	t.Helper()
	golden, err := os.ReadFile("testdata/message-v1.json")
	require.NoError(t, err)
	var root map[string]any
	require.NoError(t, json.Unmarshal(golden, &root))
	edit(root)
	value, err := json.Marshal(root)
	require.NoError(t, err)
	return value
}

// at đi vào cây JSON theo path, ví dụ "edr.agents.hostname". Gặp mảng thì lấy
// phần tử đầu. Trả object chứa trường cuối và tên trường đó.
func at(t *testing.T, root map[string]any, path string) (map[string]any, string) {
	t.Helper()
	names := strings.Split(path, ".")
	node := root
	for _, name := range names[:len(names)-1] {
		next := node[name]
		if list, ok := next.([]any); ok {
			next = list[0]
		}
		node = next.(map[string]any)
	}
	last := names[len(names)-1]
	require.Contains(t, node, last, "tệp mẫu không có trường này, test sẽ không kiểm được gì")
	return node, last
}

// TestDecodeHeaders kiểm việc chọn khuôn theo header. Header sai thì trả lỗi
// ngay, không thử khuôn khác.
func TestDecodeHeaders(t *testing.T) {
	m := sampleMessage()
	value, err := Encode(m)
	require.NoError(t, err)
	header := func(key, value string) kgo.RecordHeader { return kgo.RecordHeader{Key: key, Value: []byte(value)} }
	for _, tt := range []struct {
		name    string
		headers []kgo.RecordHeader
		code    string
	}{
		{"đúng, kèm header truy vết", []kgo.RecordHeader{header("edr-type", "ocsf-2004"), header("traceparent", "00-ab"), header("edr-version", "1")}, ""},
		{"thiếu phiên bản", []kgo.RecordHeader{header("edr-type", "ocsf-2004")}, "MISSING_HEADER"},
		{"lặp loại", []kgo.RecordHeader{header("edr-type", "ocsf-2004"), header("edr-type", "ocsf-2004"), header("edr-version", "1")}, "DUPLICATE_HEADER"},
		{"loại của topic khác", []kgo.RecordHeader{header("edr-type", "status"), header("edr-version", "1")}, "UNKNOWN_TYPE"},
		{"phiên bản sau này", []kgo.RecordHeader{header("edr-type", "ocsf-2004"), header("edr-version", "2")}, "UNSUPPORTED_VERSION"},
		{"khuôn mới nhưng mất header", nil, "INVALID_PAYLOAD"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := NewRecord(m.AlertID, value)
			r.Headers = tt.headers
			got, err := Decode(r)
			if tt.code == "" {
				require.NoError(t, err)
				require.Equal(t, m, got)
				return
			}
			requireRecordError(t, err, tt.code)
			require.Zero(t, got)
		})
	}
}

// TestDecodeKey kiểm key phải là ID của chính cảnh báo trong value. Key sai
// thì bản tin nằm nhầm partition, tức là bên gửi có lỗi.
func TestDecodeKey(t *testing.T) {
	m := sampleMessage()
	value, err := Encode(m)
	require.NoError(t, err)
	for name, key := range map[string][]byte{
		"không có key":  nil,
		"ID bản tin":    []byte(m.OccurrenceID.String()),
		"cảnh báo khác": []byte(AlertID{1}.String()),
		"hex chữ hoa":   []byte(strings.ToUpper(m.AlertID.String())),
	} {
		t.Run(name, func(t *testing.T) {
			r := NewRecord(m.AlertID, value)
			r.Key = key
			_, err := Decode(r)
			requireRecordError(t, err, "INVALID_KEY")
		})
	}
}

// TestDecodeRequiredFields xoá hoặc gán null cho từng trường của tệp mẫu.
// Trường bắt buộc bị thiếu phải ra lỗi, không được đọc thành 0 hay false: đọc
// count thiếu thành 0 là báo cho SOC rằng tấn công không có sự kiện nào.
func TestDecodeRequiredFields(t *testing.T) {
	id := sampleMessage().AlertID
	for _, path := range []string{
		"class_uid", "type_uid", "activity_id", "severity_id", "risk_score", "time", "start_time", "end_time", "count",
		"finding_info", "finding_info.uid", "finding_info.title", "finding_info.analytic", "finding_info.analytic.uid", "finding_info.analytic.version",
		"finding_info.attacks.technique",
		"observables.name", "observables.type_id", "observables.value",
		"metadata", "metadata.uid",
		"edr", "edr.source", "edr.entity", "edr.entity.fields", "edr.entity.value", "edr.partial",
		"edr.agents", "edr.agents.agent_id", "edr.agents.group_id", "edr.agents.last_seen",
		"edr.evidence.event_id", "edr.evidence.agent_id", "edr.evidence.group_id", "edr.evidence.time", "edr.evidence.expires_at",
	} {
		t.Run(path, func(t *testing.T) {
			_, err := Decode(NewRecord(id, goldenWith(t, func(root map[string]any) {
				node, name := at(t, root, path)
				delete(node, name)
			})))
			requireRecordError(t, err, "INVALID_PAYLOAD")

			_, err = Decode(NewRecord(id, goldenWith(t, func(root map[string]any) {
				node, name := at(t, root, path)
				node[name] = nil
			})))
			requireRecordError(t, err, "INVALID_PAYLOAD")
		})
	}
}

// TestDecodeIgnoresOptionalAndUnknownFields kiểm bản cũ đọc được bản tin của
// bên gửi mới hơn: trường thêm vào bị bỏ qua, trường không cần thì thiếu cũng
// được. Từ chối ở đây là SOC mất cảnh báo trong lúc nâng cấp.
func TestDecodeIgnoresOptionalAndUnknownFields(t *testing.T) {
	want := sampleMessage()
	want.Description, want.Attacks, want.Evidence[0].Disposition, want.Agents[0].Hostname = "", []string{}, 0, ""
	got, err := Decode(NewRecord(want.AlertID, goldenWith(t, func(root map[string]any) {
		for _, path := range []string{
			"category_uid", "is_alert", "finding_info.desc", "finding_info.attacks", "finding_info.related_events",
			"finding_info.analytic.name", "finding_info.analytic.type_id", "metadata.version", "metadata.product",
			"edr.agents.hostname", "edr.evidence.disposition_id",
		} {
			node, name := at(t, root, path)
			delete(node, name)
		}
		root["status_id"] = 1
		root["edr"].(map[string]any)["tenant"] = map[string]any{"id": "x"}
	})))
	require.NoError(t, err)
	require.Equal(t, want, got)
}

// TestDecodeRejectsInvalidValues kiểm bản tin đủ trường nhưng sai giá trị,
// gồm mọi giới hạn mà Encode đã áp: chỉ bên gửi không dùng gói này mới vượt.
func TestDecodeRejectsInvalidValues(t *testing.T) {
	id := sampleMessage().AlertID
	long := func(n int) string { return strings.Repeat("ế", n+1) }
	repeat := func(t *testing.T, root map[string]any, path string, n int) {
		node, name := at(t, root, path)
		list := node[name].([]any)
		for len(list) <= n {
			list = append(list, list[0])
		}
		node[name] = list
	}
	set := func(path string, value any) func(*testing.T, map[string]any) {
		return func(t *testing.T, root map[string]any) {
			node, name := at(t, root, path)
			node[name] = value
		}
	}
	tooMany := func(path string, limit int) func(*testing.T, map[string]any) {
		return func(t *testing.T, root map[string]any) { repeat(t, root, path, limit) }
	}
	for name, edit := range map[string]func(*testing.T, map[string]any){
		"lớp OCSF khác":              set("class_uid", 2001),
		"type_uid lệch activity_id":  set("type_uid", 200402),
		"hành động đóng cảnh báo":    func(_ *testing.T, root map[string]any) { root["activity_id"], root["type_uid"] = 3, 200403 },
		"mức độ thông tin":           set("severity_id", 1),
		"điểm trên 100":              set("risk_score", 101),
		"số sự kiện âm":              set("count", -1),
		"số sự kiện lẻ":              set("count", 1.5),
		"số sự kiện là chuỗi":        set("count", "2"),
		"giờ là chuỗi":               set("start_time", "2026-12-20T00:00:00Z"),
		"giờ lẻ":                     set("start_time", 1.5),
		"giờ đầu sau giờ cuối":       set("start_time", 1797757260001),
		"giờ quá xa":                 set("end_time", int64(1)<<62),
		"giờ âm quá xa":              set("start_time", -(int64(1) << 62)),
		"nguồn lạ":                   set("edr.source", "vendor"),
		"phiên bản luật là chữ":      set("finding_info.analytic.version", "ba"),
		"phiên bản luật bằng 0":      set("finding_info.analytic.version", "0"),
		"phiên bản luật quá lớn":     set("finding_info.analytic.version", "2147483648"),
		"ID cảnh báo ngắn":           set("finding_info.uid", "d77b"),
		"ID cảnh báo quá dài":        set("finding_info.uid", strings.Repeat("a", 66)),
		"ID cảnh báo không phải hex": set("finding_info.uid", strings.Repeat("g", 64)),
		"ID bản tin sai":             set("metadata.uid", "5e1f"),
		"tên luật dài":               set("finding_info.title", long(MaxTitle)),
		"tên luật nhiều dòng":        set("finding_info.title", "a\nb"),
		"tên luật toàn dấu cách":     set("finding_info.title", "  "),
		"mô tả dài":                  set("finding_info.desc", long(MaxDescription)),
		"mô tả có NUL":               set("finding_info.desc", "a\x00b"),
		"thực thể dài":               set("edr.entity.value", long(MaxEntityValue)),
		"không có trường thực thể":   set("edr.entity.fields", []any{}),
		"tên trường thực thể rỗng":   set("edr.entity.fields", []any{""}),
		"tên trường thực thể dài":    set("edr.entity.fields", []any{long(MaxEntityField)}),
		"mã MITRE dài":               set("finding_info.attacks.technique.uid", long(MaxAttackID)),
		"tên Máy dài":                set("edr.agents.hostname", long(MaxHostname)),
		"kết quả xử lý quá lớn":      set("edr.evidence.disposition_id", maxSmallint+1),
		"tên đối tượng dài":          set("observables.name", long(MaxObservableName)),
		"giá trị đối tượng dài":      set("observables.value", long(MaxObservableValue)),
		"loại đối tượng quá lớn":     set("observables.type_id", maxSmallint+1),
		"nhiều trường thực thể":      tooMany("edr.entity.fields", MaxEntityFields),
		"nhiều mã MITRE":             tooMany("finding_info.attacks", MaxAttacks),
		"nhiều bản cài":              tooMany("edr.agents", MaxAgents),
		"nhiều sự kiện mẫu":          tooMany("edr.evidence", MaxEvidence),
		"nhiều đối tượng":            tooMany("observables", MaxObservables),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Decode(NewRecord(id, goldenWith(t, func(root map[string]any) { edit(t, root) })))
			requireRecordError(t, err, "INVALID_PAYLOAD")
		})
	}
	for name, value := range map[string]string{
		"rỗng": "", "không phải JSON": "\x08\x01", "JSON cụt": `{"class_uid":2004`, "null": "null",
		"mảng": "[]", "thừa dữ liệu ở cuối": "{}{}", "lồng quá sâu": strings.Repeat("[", 20000),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Decode(NewRecord(id, []byte(value)))
			requireRecordError(t, err, "INVALID_PAYLOAD")
			r := NewRecord(id, []byte(value))
			r.Headers = nil
			_, err = Decode(r)
			requireRecordError(t, err, "INVALID_PAYLOAD")
		})
	}
}

// TestDecodeAcceptsNewObservableType kiểm loại đối tượng mà bản này chưa biết
// vẫn được giữ, để bên gửi thêm loại mới mà không phải nâng cấp bên đọc trước.
func TestDecodeAcceptsNewObservableType(t *testing.T) {
	want := sampleMessage()
	want.Observables[0].Type = 28
	require.Equal(t, want, sendAndRead(t, want))
}

// TestDecodePhase1KeepsUsername kiểm tên đăng nhập Identity & Access gửi kèm thành
// đối tượng user.name, để trang Cảnh báo hiện tên thay cho ID tài khoản.
func TestDecodePhase1KeepsUsername(t *testing.T) {
	const occurrence = "0d9c8b7a-6f5e-4d3c-8b2a-190817263544"
	got, err := Decode(&kgo.Record{Topic: Topic, Key: []byte(occurrence), Value: []byte(`{"occurrence_id":"` + occurrence +
		`","user_id":"` + testUser.String() + `","username":"an.ke-toan","kind":"account_temporarily_locked",` +
		`"occurred_at":"2026-12-21T02:15:00.123456Z"}`)})
	require.NoError(t, err)
	require.Equal(t, []Observable{{Name: "user.name", Type: ObservableUser, Value: "an.ke-toan"}}, got.Observables)
}

// TestDecodePhase1 kiểm khuôn cũ của Agent Management và Identity & Access.
// Bản ghi khuôn này còn trong topic và outbox lúc nâng cấp.
func TestDecodePhase1(t *testing.T) {
	const occurrence = "0d9c8b7a-6f5e-4d3c-8b2a-190817263544"
	agentJSON := func(kind string) string {
		return `{"occurrence_id":"` + occurrence + `","kind":"` + kind + `","machine_id":"` + testMachine.String() +
			`","agent_id":"` + testAgent.String() + `","occurred_at":"2026-12-21T02:15:00.123456Z"}`
	}
	accountJSON := `{"occurrence_id":"` + occurrence + `","user_id":"` + testUser.String() +
		`","kind":"account_temporarily_locked","occurred_at":"2026-12-21T02:15:00.123456Z","locked_until":"2026-12-21T02:30:00.123456Z"}`
	seen := testTime.Add(123 * time.Millisecond) // Phần nhỏ hơn mili giây bị bỏ, giống khuôn mới.

	for _, tt := range []struct {
		name   string
		value  string
		rule   uuid.UUID
		fields string
		entity uuid.UUID
	}{
		{"nghi nhân bản", agentJSON(KindCloneSuspected), systemRules[KindCloneSuspected].id, "edr.agent_id", testAgent},
		{"thay Agent", agentJSON(KindAgentReplaced), systemRules[KindAgentReplaced].id, "edr.machine_id", testMachine},
		{"đăng ký mới", agentJSON(KindAgentEnrolled), systemRules[KindAgentEnrolled].id, "edr.machine_id", testMachine},
		{"khoá tài khoản", accountJSON, systemRules[KindAccountLocked].id, "user.uid", testUser},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Decode(&kgo.Record{Topic: Topic, Key: []byte(occurrence), Value: []byte(tt.value)})
			require.NoError(t, err)
			require.Equal(t, occurrence, got.OccurrenceID.String())
			require.Equal(t, tt.rule, got.RuleID)
			require.Equal(t, []string{tt.fields}, got.EntityFields)
			require.Equal(t, tt.entity.String(), got.EntityValue)
			require.Equal(t, seen, got.FirstSeen)
			require.Equal(t, seen, got.LastSeen)
			require.Equal(t, seen, got.CreatedAt)
			require.NotNil(t, got.Attacks, "nil thành NULL khi ghi vào cột attack NOT NULL")
			if tt.fields == "user.uid" {
				require.Empty(t, got.Agents)
			} else {
				require.Equal(t, []Agent{{ID: testAgent, LastSeen: seen}}, got.Agents, "khuôn cũ không có nhóm và tên Máy")
			}
		})
	}

	t.Run("khuôn cũ và khuôn mới ra cùng cảnh báo", func(t *testing.T) {
		old, err := Decode(&kgo.Record{Key: []byte(occurrence), Value: []byte(agentJSON(KindCloneSuspected))})
		require.NoError(t, err)
		m, err := SystemAlert{
			Kind: KindCloneSuspected, OccurrenceID: old.OccurrenceID, OccurredAt: testTime,
			MachineID: testMachine, Agent: Agent{ID: testAgent, GroupID: testGroup, Hostname: "KT-05"},
		}.Message()
		require.NoError(t, err)
		require.Equal(t, old.AlertID, sendAndRead(t, m).AlertID)
	})

	for name, tt := range map[string]struct{ key, value, code string }{
		"key không phải ID bản tin": {uuid.NewString(), accountJSON, "INVALID_KEY"},
		"loại lạ":                   {occurrence, agentJSON("agent.deleted"), "INVALID_PAYLOAD"},
		"thiếu ID bản tin":          {occurrence, strings.Replace(accountJSON, "occurrence_id", "x", 1), "INVALID_PAYLOAD"},
		"thiếu tài khoản":           {occurrence, strings.Replace(accountJSON, "user_id", "x", 1), "INVALID_PAYLOAD"},
		"thiếu Máy":                 {occurrence, strings.Replace(agentJSON(KindAgentReplaced), "machine_id", "x", 1), "INVALID_PAYLOAD"},
		"thiếu giờ":                 {occurrence, strings.Replace(accountJSON, "occurred_at", "x", 1), "INVALID_PAYLOAD"},
		"giờ sai khuôn":             {occurrence, strings.Replace(accountJSON, "2026-12-21T02:15", "21/12/2026", 1), "INVALID_PAYLOAD"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Decode(&kgo.Record{Key: []byte(tt.key), Value: []byte(tt.value)})
			requireRecordError(t, err, tt.code)
		})
	}
}

// TestDecodeErrorHidesContent kiểm lỗi không chép giá trị trong bản ghi. Lỗi
// đi vào log, còn giá trị có thể dài hàng trăm KB hoặc chứa dòng log giả.
func TestDecodeErrorHidesContent(t *testing.T) {
	secret := "BI-MAT\n" + strings.Repeat("x", 100000)
	quoted, err := json.Marshal(secret)
	require.NoError(t, err)
	for _, path := range []string{
		"count", "start_time", "finding_info.uid", "finding_info.analytic.uid", "finding_info.analytic.version",
		"finding_info.title", "edr.source", "edr.agents.agent_id", "edr.evidence.event_id",
	} {
		value := goldenWith(t, func(root map[string]any) {
			node, name := at(t, root, path)
			node[name] = json.RawMessage(quoted)
		})
		_, err := Decode(NewRecord(sampleMessage().AlertID, value))
		requireRecordError(t, err, "INVALID_PAYLOAD")
		require.NotContains(t, err.Error(), "BI-MAT", path)
		require.Less(t, len(err.Error()), 300, path)
	}
	for _, field := range []string{"occurrence_id", "occurred_at", "machine_id", "kind"} {
		_, err := Decode(&kgo.Record{Value: []byte(`{"` + field + `":` + string(quoted) + `}`)})
		requireRecordError(t, err, "INVALID_PAYLOAD")
		require.NotContains(t, err.Error(), "BI-MAT", field)
	}
}

// FuzzDecode kiểm Decode không panic với value bất kỳ, và bản tin đã đọc được
// thì gửi lại vẫn đọc ra y như cũ. withHeaders chọn khuôn mới hoặc Phase 1.
func FuzzDecode(f *testing.F) {
	golden, err := os.ReadFile("testdata/message-v1.json")
	require.NoError(f, err)
	f.Add(golden, true)
	f.Add([]byte(`{"occurrence_id":"0d9c8b7a-6f5e-4d3c-8b2a-190817263544","kind":"agent.enrolled","machine_id":"1f2e3d4c-5b6a-4798-8190-a1b2c3d4e5f6","agent_id":"7dcff4ce-3c1a-4a55-8f0b-4a9c2f1f7e11","occurred_at":"2026-12-21T02:15:00Z"}`), false)
	f.Fuzz(func(t *testing.T, value []byte, withHeaders bool) {
		// Tính trước key đúng, để fuzz đi qua được bước so key.
		m, err := decodePhase1(value)
		key := m.OccurrenceID.String()
		if withHeaders {
			m, err = decodeFinding(value)
			key = m.AlertID.String()
		}
		r := &kgo.Record{Key: []byte(key), Value: value}
		if withHeaders {
			r.Headers = messageType.Headers()
		}
		got, decodeErr := Decode(r)
		if err != nil {
			require.Error(t, decodeErr)
		}
		if decodeErr != nil {
			requireRecordError(t, decodeErr, recordcontract.ErrorInvalidPayload)
			return
		}
		for i := range got.Agents {
			if got.Agents[i].GroupID == uuid.Nil { // Chỉ có ở khuôn Phase 1; Encode không nhận.
				got.Agents[i].GroupID = testGroup
			}
		}
		require.Equal(t, got, sendAndRead(t, got))
	})
}
