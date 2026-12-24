package alertcontract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

// sampleMessage trả đúng nội dung của testdata/message-v1.json, mỗi lần một
// bản mới để test sửa tự do.
func sampleMessage() Message {
	agentID := uuid.MustParse("7dcff4ce-3c1a-4a55-8f0b-4a9c2f1f7e11")
	groupID := uuid.MustParse("3b0e5a7c-1d2f-4c3b-9a8e-7f6d5c4b3a21")
	ruleID := uuid.MustParse("0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f")
	entity := `["` + agentID.String() + `","EICAR-Test-File"]`
	first := time.UnixMilli(1797757200000).UTC()
	last := first.Add(time.Minute)
	event := func(last byte) EventID { return EventID{0x01, 0x7f, 0x60, 0xfb, 31: last} }
	return Message{
		OccurrenceID: uuid.MustParse("5e1f0c3a-2b4d-4e6f-8a9b-0c1d2e3f4a5b"),
		AlertID:      NewAlertID(ruleID, time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC), entity),
		Source:       SourceEndpoint,
		RuleID:       ruleID, RuleVersion: 3,
		Title: "Cảnh báo tại máy", Description: "Lớp bảo vệ trên máy phát hiện mã độc.",
		Attacks: []string{"T1204.002"}, Severity: SeverityHigh, RiskScore: 70,
		EntityFields: []string{"edr.agent_id", "finding_info.types"}, EntityValue: entity,
		Count: 2, FirstSeen: first, LastSeen: last, CreatedAt: time.UnixMilli(1797757620500).UTC(),
		Agents: []Agent{{ID: agentID, GroupID: groupID, Hostname: "KT-05", LastSeen: last}},
		Evidence: []Evidence{
			{EventID: event(1), AgentID: agentID, GroupID: groupID, Time: first, ExpiresAt: first.Add(90 * 24 * time.Hour), Disposition: 3},
			{EventID: event(2), AgentID: agentID, GroupID: groupID, Time: last, ExpiresAt: last.Add(90 * 24 * time.Hour)},
		},
		Observables: []Observable{
			{Name: "file.name", Type: ObservableFileName, Value: "a.exe"},
			{Name: "file.path", Type: ObservableOther, Value: `C:\Users\nva\<a>&b.exe`},
			{Name: "file.hash.sha256", Type: ObservableHash, Value: "275a021bbfb6489e54d471899f7db9d1663fc695ec2fe2a2c4538aabf651fd0f"},
			{Name: "process.integrity", Type: ObservableOther, Value: "High"},
		},
	}
}

// sendAndRead đưa m qua Encode, NewRecord và Decode như khi đi qua Redpanda.
func sendAndRead(t *testing.T, m Message) Message {
	t.Helper()
	value, err := Encode(m)
	require.NoError(t, err)
	got, err := Decode(NewRecord(m.AlertID, value))
	require.NoError(t, err)
	return got
}

// TestMessageMatchesGoldenFile giữ khuôn trên topic đúng như 06.16 mục 8.2.
// Bản ghi khuôn này đang nằm trong topic và outbox lúc nâng cấp, nên tệp mẫu
// không được sửa. Thêm trường thì thêm tệp mẫu mới để so với Encode; tệp cũ
// giữ lại ở phần Decode, vì bản mới vẫn phải đọc được nó.
func TestMessageMatchesGoldenFile(t *testing.T) {
	golden, err := os.ReadFile("testdata/message-v1.json")
	require.NoError(t, err)
	want := sampleMessage()

	value, err := Encode(want)
	require.NoError(t, err)
	require.JSONEq(t, string(golden), string(value))
	require.NotContains(t, string(value), `\u003c`, "ký tự < không cần thoát")

	got, err := Decode(NewRecord(want.AlertID, golden))
	require.NoError(t, err)
	require.Equal(t, want, got)
}

// TestNewRecord kiểm topic, key và header, vì Alert Management dựa vào cả ba.
func TestNewRecord(t *testing.T) {
	m := sampleMessage()
	r := NewRecord(m.AlertID, []byte("{}"))
	require.Equal(t, "alert", r.Topic)
	require.Equal(t, "05b7295d519ea90b879df1406eb7dd41d2d200be2a09ea4d69a6dc7d44c973be", string(r.Key))
	require.Equal(t, []kgo.RecordHeader{
		{Key: "edr-type", Value: []byte("ocsf-2004")}, {Key: "edr-version", Value: []byte("1")},
	}, r.Headers)
	require.Equal(t, "{}", string(r.Value))
}

// TestUpdateMessage kiểm bản tin sau của một cảnh báo, và bản tin chỉ báo tấn
// công còn tiếp diễn (count = 0) khi cảnh báo đã chạm trần.
func TestUpdateMessage(t *testing.T) {
	want := sampleMessage()
	want.Update, want.Partial, want.Count = true, true, 0
	want.FirstSeen, want.Evidence, want.Observables = want.LastSeen, nil, nil
	require.Equal(t, want, sendAndRead(t, want))

	value, err := Encode(want)
	require.NoError(t, err)
	var got struct {
		ActivityID int    `json:"activity_id"`
		TypeUID    int    `json:"type_uid"`
		Count      *int64 `json:"count"`
	}
	require.NoError(t, json.Unmarshal(value, &got))
	require.Equal(t, 2, got.ActivityID)
	require.Equal(t, 200402, got.TypeUID)
	require.NotNil(t, got.Count, "count = 0 phải có mặt, không được bỏ như trường rỗng")
}

// TestEncodeCutsOversizeData kiểm từng dòng của bảng giới hạn ở 06.19 mục 3.1:
// dữ liệu quá dài bị cắt hoặc bỏ bớt, không làm Encode lỗi.
func TestEncodeCutsOversizeData(t *testing.T) {
	long := strings.Repeat("ế", 5000) // Mỗi chữ 3 byte, nên cắt theo byte sẽ ra kết quả sai.
	// expand lặp phần tử đầu của danh sách thành n phần tử khác nhau.
	agents := func(n int) (out []Agent) {
		for i := range n {
			a := sampleMessage().Agents[0]
			a.ID = uuid.NewSHA1(uuid.Nil, fmt.Append(nil, i))
			a.LastSeen = a.LastSeen.Add(time.Duration(i) * time.Second)
			out = append(out, a)
		}
		return out
	}
	for _, tt := range []struct {
		name string
		edit func(*Message)
		want func(t *testing.T, got Message)
	}{
		{"tên luật", func(m *Message) { m.Title = long }, func(t *testing.T, got Message) {
			require.Equal(t, strings.Repeat("ế", 200), got.Title)
		}},
		{"tên luật chỉ có khoảng trắng", func(m *Message) { m.Title = " \n\u00a0" }, func(t *testing.T, got Message) {
			require.Equal(t, "Luật 0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f", got.Title)
		}},
		{"tên luật nhiều dòng", func(m *Message) { m.Title = " Dò\r\nmật\u2028khẩu\u0085\t" }, func(t *testing.T, got Message) {
			require.Equal(t, "Dò  mật khẩu", got.Title)
		}},
		{"mô tả", func(m *Message) { m.Description = long }, func(t *testing.T, got Message) {
			require.Equal(t, strings.Repeat("ế", 2000), got.Description)
		}},
		{"mô tả giữ xuống dòng", func(m *Message) { m.Description = "a\nb" }, func(t *testing.T, got Message) {
			require.Equal(t, "a\nb", got.Description)
		}},
		{"giá trị thực thể", func(m *Message) { m.EntityValue = long }, func(t *testing.T, got Message) {
			require.Equal(t, strings.Repeat("ế", 1024), got.EntityValue)
		}},
		{"tên trường thực thể", func(m *Message) { m.EntityFields = append([]string{"", long}, slices.Repeat([]string{"a"}, 20)...) }, func(t *testing.T, got Message) {
			require.Equal(t, append([]string{strings.Repeat("ế", 128)}, slices.Repeat([]string{"a"}, 7)...), got.EntityFields)
		}},
		{"mã MITRE sai độ dài bị bỏ, không cắt", func(m *Message) { m.Attacks = []string{"", strings.Repeat("T", 33), "T\xff", "T1110"} }, func(t *testing.T, got Message) {
			require.Equal(t, []string{"T1110"}, got.Attacks)
		}},
		{"quá nhiều mã MITRE", func(m *Message) {
			for i := range 30 {
				m.Attacks = append(m.Attacks, "T1110", fmt.Sprintf("T%04d", i)) // Mã lặp không được chiếm chỗ của mã sau.
			}
		}, func(t *testing.T, got Message) {
			require.Len(t, got.Attacks, 20)
			require.Equal(t, []string{"T1204.002", "T1110", "T0000", "T0001"}, got.Attacks[:4])
		}},
		{"không có mã MITRE", func(m *Message) { m.Attacks = nil }, func(t *testing.T, got Message) {
			require.NotNil(t, got.Attacks, "nil thành NULL khi ghi vào cột attack NOT NULL")
			require.Empty(t, got.Attacks)
		}},
		{"tên Máy", func(m *Message) { m.Agents[0].Hostname = long }, func(t *testing.T, got Message) {
			require.Equal(t, strings.Repeat("ế", 255), got.Agents[0].Hostname)
		}},
		{"quá nhiều bản cài", func(m *Message) { m.Agents = agents(1001) }, func(t *testing.T, got Message) {
			require.Len(t, got.Agents, 1000)
			require.True(t, got.Partial, "bỏ bớt bản cài thì phải báo là chưa đủ")
			all := agents(1001)
			require.Equal(t, all[1000], got.Agents[0], "giữ bản cài thấy gần nhất")
			require.NotContains(t, got.Agents, all[0], "bỏ bản cài thấy lâu nhất")
		}},
		{"vượt giới hạn vẫn giữ mỗi nhóm một bản cài", func(m *Message) {
			m.Agents = agents(1500)
			m.Agents[3].GroupID, m.Agents[7].GroupID = uuid.Max, uuid.Max // Nhóm thứ hai chỉ có hai Máy, thấy lâu nhất.
		}, func(t *testing.T, got Message) {
			all := agents(1500)
			require.Len(t, got.Agents, 1000)
			require.Equal(t, uuid.Max, got.Agents[999].GroupID, "nhóm này vẫn phải thấy cảnh báo")
			require.Equal(t, all[7].ID, got.Agents[999].ID, "lấy bản cài mới nhất của nhóm")
			require.Equal(t, all[501].ID, got.Agents[998].ID, "phần còn lại theo thứ tự mới nhất")
		}},
		{"đúng 1.000 bản cài", func(m *Message) { m.Agents = agents(1000) }, func(t *testing.T, got Message) {
			require.Len(t, got.Agents, 1000)
			require.False(t, got.Partial)
		}},
		{"quá nhiều sự kiện mẫu", func(m *Message) {
			for i := range 30 {
				e := m.Evidence[0]
				e.EventID[0] = byte(i + 100)
				m.Evidence = append(m.Evidence, e)
			}
		}, func(t *testing.T, got Message) {
			require.Len(t, got.Evidence, 20)
			require.Equal(t, sampleMessage().Evidence, got.Evidence[:2], "giữ thứ tự bên gửi chọn")
		}},
		{"kết quả xử lý không vừa cột", func(m *Message) { m.Evidence[0].Disposition, m.Evidence[1].Disposition = 32768, -1 }, func(t *testing.T, got Message) {
			require.Zero(t, got.Evidence[0].Disposition)
			require.Zero(t, got.Evidence[1].Disposition)
		}},
		{"đối tượng", func(m *Message) {
			m.Observables = []Observable{
				{Name: long, Type: ObservableHash, Value: long},
				{Name: "", Type: ObservableIP, Value: "192.0.2.10"},
				{Name: "src_endpoint.ip", Type: ObservableIP, Value: ""},
				{Name: "x", Type: 0, Value: "y"},
			}
		}, func(t *testing.T, got Message) {
			require.Equal(t, []Observable{
				{Name: strings.Repeat("ế", 64), Type: ObservableHash, Value: strings.Repeat("ế", 512)},
				{Name: "x", Type: ObservableOther, Value: "y"},
			}, got.Observables)
		}},
		{"quá nhiều đối tượng", func(m *Message) {
			m.Observables = nil
			for i := range 60 {
				m.Observables = append(m.Observables, Observable{Name: "src_endpoint.ip", Type: ObservableIP, Value: fmt.Sprintf("192.0.2.%d", i)})
			}
		}, func(t *testing.T, got Message) {
			require.Len(t, got.Observables, 50)
			require.Equal(t, "192.0.2.0", got.Observables[0].Value)
		}},
		{"NUL và byte hỏng", func(m *Message) { m.EntityValue, m.Agents[0].Hostname = "a\x00b", "KT\xff\xfe05" }, func(t *testing.T, got Message) {
			require.Equal(t, "a\uFFFDb", got.EntityValue)
			require.Equal(t, "KT\uFFFD05", got.Agents[0].Hostname)
		}},
		{"giờ lẻ dưới mili giây và múi giờ khác", func(m *Message) {
			m.CreatedAt = m.CreatedAt.Add(999 * time.Microsecond).In(time.FixedZone("ICT", 7*3600))
		}, func(t *testing.T, got Message) {
			require.Equal(t, sampleMessage().CreatedAt, got.CreatedAt)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := sampleMessage()
			tt.edit(&m)
			got := sendAndRead(t, m)
			tt.want(t, got)
			require.Equal(t, normalize(m), got, "bên đọc nhận đúng phần bên gửi đã chuẩn hoá, kể cả thứ tự")
		})
	}
}

// TestIocMessageRoundTrips kiểm cảnh báo nguồn ioc: edr.ioc và tên luật khác tiêu đề đi qua
// topic nguyên vẹn (06.17 mục 6), còn bản tin của luật thường không mang edr.ioc.
func TestIocMessageRoundTrips(t *testing.T) {
	want := sampleMessage()
	want.Source, want.Title, want.AnalyticName = SourceIoC, "Phát hiện IoC 203.0.113.9", "Đối chiếu IoC"
	want.IoC = &Indicator{Kind: "ip", Value: "203.0.113.9", Lists: []string{"Chiến dịch X", "Nguồn B"}}
	require.Equal(t, want, sendAndRead(t, want))

	value, err := Encode(want)
	require.NoError(t, err)
	var got struct {
		FindingInfo struct {
			Title    string `json:"title"`
			Analytic struct {
				Name string `json:"name"`
			} `json:"analytic"`
		} `json:"finding_info"`
		EDR struct {
			Source string         `json:"source"`
			IoC    map[string]any `json:"ioc"`
		} `json:"edr"`
	}
	require.NoError(t, json.Unmarshal(value, &got))
	require.Equal(t, "Phát hiện IoC 203.0.113.9", got.FindingInfo.Title)
	require.Equal(t, "Đối chiếu IoC", got.FindingInfo.Analytic.Name)
	require.Equal(t, "ioc", got.EDR.Source)
	require.Equal(t, map[string]any{"kind": "ip", "value": "203.0.113.9", "lists": []any{"Chiến dịch X", "Nguồn B"}}, got.EDR.IoC)

	plain, err := Encode(sampleMessage())
	require.NoError(t, err)
	require.NotContains(t, string(plain), `"ioc"`)
}

// TestEncodeCutsTheIndicator kiểm phần edr.ioc theo cùng quy tắc với các trường khác: quá
// giới hạn thì cắt, thiếu giá trị thì bỏ cả phần, không làm mất cảnh báo.
func TestEncodeCutsTheIndicator(t *testing.T) {
	m := sampleMessage()
	names := []string{strings.Repeat("ế", 300), "", "b", "c", "d", "e", "f"}
	m.IoC = &Indicator{Kind: "sha256", Value: strings.Repeat("a", 200), Lists: names}
	got := sendAndRead(t, m)
	require.Equal(t, &Indicator{Kind: "sha256", Value: strings.Repeat("a", 64),
		Lists: []string{strings.Repeat("ế", 100), "b", "c", "d", "e"}}, got.IoC)
	require.Equal(t, "", names[1], "Encode không được sửa slice của bên gọi")
	require.Len(t, names, 7)

	m.IoC = &Indicator{Kind: "ip"}
	require.Nil(t, sendAndRead(t, m).IoC)
}

// TestEncodeRemovesDuplicates kiểm việc gộp phần tử trùng. Cùng bản cài ở hai
// nhóm là hai dòng, vì cả hai nhóm đều phải thấy cảnh báo.
func TestEncodeRemovesDuplicates(t *testing.T) {
	m := sampleMessage()
	a := m.Agents[0]
	older, renamed, moved := a, a, a
	older.Hostname, older.LastSeen = "TEN-CU", a.LastSeen.Add(-time.Hour)
	renamed.Hostname = "KT-05B" // Cùng giờ thấy: lấy tên lớn hơn, không phụ thuộc thứ tự.
	moved.GroupID, moved.LastSeen = uuid.MustParse("9f8e7d6c-5b4a-4392-8170-6f5e4d3c2b1a"), a.LastSeen.Add(-time.Minute)
	m.Evidence = append(m.Evidence, m.Evidence[0])
	m.Observables = append(m.Observables, m.Observables[0])

	for _, order := range [][]Agent{{older, a, renamed, moved}, {moved, renamed, a, older}} {
		m.Agents = order
		got := sendAndRead(t, m)
		require.Equal(t, []Agent{renamed, moved}, got.Agents)
		require.Equal(t, sampleMessage().Evidence, got.Evidence)
		require.Equal(t, sampleMessage().Observables, got.Observables)
	}
}

// TestEncodeKeepsCallerSlices kiểm Encode không sửa dữ liệu của bên gọi:
// Detection engine còn dùng danh sách đó để ghi alert_group.
func TestEncodeKeepsCallerSlices(t *testing.T) {
	build := func() Message {
		m := sampleMessage()
		m.Agents = append(m.Agents, Agent{ID: uuid.Max, GroupID: uuid.Max, Hostname: strings.Repeat("a", 300), LastSeen: m.LastSeen.Add(time.Hour)})
		m.Observables[0].Value, m.Evidence[0].Disposition, m.EntityFields[0] = strings.Repeat("a", 600), -1, strings.Repeat("a", 200)
		return m
	}
	m := build()
	_, err := Encode(m)
	require.NoError(t, err)
	require.Equal(t, build(), m)
}

// TestAlertIDUsesFullEntity kiểm hai thực thể chỉ khác nhau sau chỗ bị cắt
// vẫn là hai cảnh báo, dù phần hiển thị giống hệt nhau.
func TestAlertIDUsesFullEntity(t *testing.T) {
	prefix := strings.Repeat("a", MaxEntityValue)
	window := WindowStart(time.Now(), DefaultGroupStart, DefaultGroupLength)
	send := func(entity string) Message {
		m := sampleMessage()
		m.EntityValue, m.AlertID = entity, NewAlertID(m.RuleID, window, entity)
		return sendAndRead(t, m)
	}
	one, two := send(prefix+"1"), send(prefix+"2")
	require.Equal(t, one.EntityValue, two.EntityValue)
	require.NotEqual(t, one.AlertID, two.AlertID)
}

// TestWorstCaseFitsRedpandaLimit dựng bản tin lớn nhất có thể: mọi danh sách
// đầy, mọi chuỗi dài hết mức và gồm toàn ký tự mà JSON ghi thành 6 byte. Bản
// tin vượt giới hạn của Redpanda sẽ kẹt trong outbox mãi.
func TestWorstCaseFitsRedpandaLimit(t *testing.T) {
	// wide trả chuỗi n ký tự điều khiển. Bốn ký tự cuối là id viết theo cơ số 7
	// (từ \x01 tới \x07), để các chuỗi khác nhau mà không có ký tự nào ngắn hơn 6 byte.
	wide := func(n int, id int) string {
		out := bytes.Repeat([]byte{1}, n)
		for i := range 4 {
			out[n-1-i] += byte(id % 7)
			id /= 7
		}
		return string(out)
	}
	m := sampleMessage()
	m.Title, m.Description = strings.Repeat("\U0001F600", MaxTitle), wide(MaxDescription, 0)
	m.EntityValue, m.EntityFields = wide(MaxEntityValue, 0), slices.Repeat([]string{wide(MaxEntityField, 0)}, MaxEntityFields)
	m.Attacks = nil
	for i := range MaxAttacks {
		m.Attacks = append(m.Attacks, wide(MaxAttackID, i))
	}
	m.RuleVersion, m.Count, m.Update, m.Partial = 1<<31-1, 1<<63-1, true, true
	m.Agents, m.Evidence, m.Observables = nil, nil, nil
	for i := range MaxAgents {
		m.Agents = append(m.Agents, Agent{ID: uuid.New(), GroupID: uuid.New(), Hostname: wide(MaxHostname, i), LastSeen: maxTime})
	}
	for i := range MaxEvidence {
		m.Evidence = append(m.Evidence, Evidence{
			EventID: EventID{byte(i)}, AgentID: uuid.New(), GroupID: uuid.New(),
			Time: minTime, ExpiresAt: maxTime, Disposition: maxSmallint,
		})
	}
	m.Evidence[0].EventID[31] = 1 // ID toàn 0 bị coi là thiếu.
	for i := range MaxObservables {
		m.Observables = append(m.Observables, Observable{Name: wide(MaxObservableName, i), Type: ObservableOther, Value: wide(MaxObservableValue, i)})
	}

	full, err := marshal(normalize(m))
	require.NoError(t, err)
	require.Greater(t, len(full), 1<<20, "ca này phải vượt 1 MiB khi chưa rút tên Máy, nếu không test không kiểm được gì")

	value, err := Encode(m)
	require.NoError(t, err)
	t.Logf("trước khi rút tên Máy: %d byte, sau: %d byte, giới hạn: %d byte", len(full), len(value), MaxPayloadBytes)
	require.LessOrEqual(t, len(value), MaxPayloadBytes)
	got, err := Decode(NewRecord(m.AlertID, value))
	require.NoError(t, err)
	require.Len(t, got.Agents, MaxAgents, "rút ngắn tên Máy, không bỏ bản cài")
	require.Equal(t, 63, utf8.RuneCountInString(got.Agents[0].Hostname))
	require.Len(t, got.Observables, MaxObservables)
}

// TestEncodeRejectsMissingFields kiểm mỗi trường bắt buộc đều được đòi. Đây
// là lỗi của bên gọi, phải lộ ra lúc ghi outbox chứ không phải ở Alert Management.
func TestEncodeRejectsMissingFields(t *testing.T) {
	for name, edit := range map[string]func(*Message){
		"ID bản tin":              func(m *Message) { m.OccurrenceID = uuid.Nil },
		"ID cảnh báo":             func(m *Message) { m.AlertID = AlertID{} },
		"nguồn":                   func(m *Message) { m.Source = "" },
		"nguồn lạ":                func(m *Message) { m.Source = "soc" },
		"ID luật":                 func(m *Message) { m.RuleID = uuid.Nil },
		"phiên bản luật":          func(m *Message) { m.RuleVersion = 0 },
		"phiên bản luật quá lớn":  func(m *Message) { m.RuleVersion = 1 << 31 },
		"mức độ thấp hơn 2":       func(m *Message) { m.Severity = 1 },
		"mức độ cao hơn 5":        func(m *Message) { m.Severity = 6 },
		"điểm âm":                 func(m *Message) { m.RiskScore = -1 },
		"điểm trên 100":           func(m *Message) { m.RiskScore = 101 },
		"trường thực thể":         func(m *Message) { m.EntityFields = []string{""} },
		"số sự kiện âm":           func(m *Message) { m.Count = -1 },
		"giờ đầu":                 func(m *Message) { m.FirstSeen = time.Time{} },
		"giờ cuối":                func(m *Message) { m.LastSeen = time.Time{} },
		"giờ tạo":                 func(m *Message) { m.CreatedAt = time.Time{} },
		"giờ sau năm 2299":        func(m *Message) { m.LastSeen = maxTime.Add(time.Millisecond) },
		"giờ đầu sau giờ cuối":    func(m *Message) { m.FirstSeen = m.LastSeen.Add(time.Millisecond) },
		"ID bản cài":              func(m *Message) { m.Agents[0].ID = uuid.Nil },
		"danh sách bản cài":       func(m *Message) { m.Agents = nil },
		"nhóm của bản cài":        func(m *Message) { m.Agents[0].GroupID = uuid.Nil },
		"giờ của bản cài":         func(m *Message) { m.Agents[0].LastSeen = time.Time{} },
		"ID sự kiện mẫu":          func(m *Message) { m.Evidence[0].EventID = EventID{} },
		"bản cài của sự kiện mẫu": func(m *Message) { m.Evidence[0].AgentID = uuid.Nil },
		"nhóm của sự kiện mẫu":    func(m *Message) { m.Evidence[0].GroupID = uuid.Nil },
		"giờ của sự kiện mẫu":     func(m *Message) { m.Evidence[0].Time = time.Time{} },
		"hạn lưu của sự kiện mẫu": func(m *Message) { m.Evidence[0].ExpiresAt = time.Time{} },
	} {
		t.Run(name, func(t *testing.T) {
			m := sampleMessage()
			edit(&m)
			_, err := Encode(m)
			require.Error(t, err)
		})
	}
}

// FuzzEncode kiểm lời hứa chính của gói: với mọi chuỗi mà kẻ tấn công đặt
// được, bản tin gửi được thì đọc được, và đọc ra đúng phần đã chuẩn hoá.
func FuzzEncode(f *testing.F) {
	f.Add("Dò mật khẩu", "192.0.2.10", "KT-05", "file.path", `C:\a.exe`, "T1110", int64(1797757200000), uint8(3))
	f.Add("\u2028", "\x00", "\xff", "\u0085", "\ud7ff\U0010ffff", "", int64(-1), uint8(0))
	f.Add(strings.Repeat("ế", 300), strings.Repeat("\xff", 2000), strings.Repeat("a", 300), "", "", strings.Repeat("T", 40), int64(0), uint8(255))
	f.Fuzz(func(t *testing.T, title, entity, hostname, name, value, code string, at int64, repeat uint8) {
		m := sampleMessage()
		m.Title, m.Description, m.EntityValue, m.Attacks = title, entity, entity, []string{code}
		m.EntityFields = append(m.EntityFields, name)
		m.AlertID = NewAlertID(m.RuleID, m.FirstSeen, entity)
		m.Observables = append(m.Observables, Observable{Name: name, Type: ObservableType(at), Value: value})
		for i := range int(repeat) {
			a := m.Agents[0]
			a.ID[0], a.Hostname, a.LastSeen = byte(i/2), hostname, a.LastSeen.Add(time.Duration(i%3)*time.Second)
			m.Agents = append(m.Agents, a)
		}
		m.LastSeen = time.UnixMilli(at)
		want := normalize(m)
		require.Equal(t, want, normalize(want), "chuẩn hoá lần hai không được đổi gì")

		body, err := Encode(m)
		if badTime(m.LastSeen) || m.LastSeen.Before(m.FirstSeen) {
			require.Error(t, err)
			return
		}
		require.NoError(t, err)
		require.LessOrEqual(t, len(body), MaxPayloadBytes)
		got, err := Decode(NewRecord(m.AlertID, body))
		require.NoError(t, err)
		require.Equal(t, want, got)
	})
}
