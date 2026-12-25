package integration

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// Ba mã băm mẫu: SHA-256, SHA-1 và MD5 khác nhau ở độ dài.
var (
	iocSHA256 = strings.Repeat("a1", 32)
	iocSHA1   = strings.Repeat("b2", 20)
	iocMD5    = strings.Repeat("c3", 16)
)

// scanIocs đối chiếu lát với các IoC cho trước, không phạm vi nào bị chặn.
func (l *scanLab) scanIocs(t *testing.T, slice eventread.Slice, limit int, iocs map[string]time.Time) eventread.Result {
	t.Helper()
	now := time.Now()
	held, err := eventread.NewHolds(noHolds(), now)
	require.NoError(t, err)
	view, err := eventread.Open(l.reader, held, eventread.Scope{All: true}, now)
	require.NoError(t, err)
	result, err := view.ScanIocs(t.Context(), iocs, slice, limit)
	require.NoError(t, err)
	return result
}

// stillValid cho mọi giá trị một hạn còn lâu mới tới.
func (l *scanLab) stillValid(values ...string) map[string]time.Time {
	out := make(map[string]time.Time, len(values))
	for _, v := range values {
		out[v] = l.start.Add(24 * time.Hour)
	}
	return out
}

// iocHits viết mỗi kết quả thành "event_id giá_trị", đã sắp, để so một lần.
func iocHits(result eventread.Result) []string {
	var out []string
	for _, m := range result.Matches {
		out = append(out, m.EventID.String()+" "+m.Indicator)
	}
	slices.Sort(out)
	return out
}

// wantHits dựng cùng dạng từ các cặp (dòng, giá trị).
func wantHits(pairs ...any) []string {
	var out []string
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, pairs[i].(scanRow).EventID+" "+pairs[i+1].(string))
	}
	slices.Sort(out)
	return out
}

// hashes dựng mảng hashes của đối tượng file OCSF.
func hashes(values ...string) []any {
	var out []any
	for _, v := range values {
		out = append(out, map[string]any{"algorithm_id": 99, "value": v})
	}
	return out
}

// hashedFile dựng đối tượng file OCSF mang các mã băm.
func hashedFile(values ...string) map[string]any {
	return map[string]any{"name": "a.exe", "path": `C:\Users\Public\a.exe`, "hashes": hashes(values...)}
}

// releasedOnly là phạm vi "vừa gỡ chặn" gồm đúng một bản ghi của row.
func releasedOnly(t *testing.T, lab *scanLab, row scanRow) eventread.Holds {
	t.Helper()
	epoch, err := hex.DecodeString(row.QueueEpoch)
	require.NoError(t, err)
	held, err := eventread.NewHolds(&am.GetUplinkHoldsResponse{Complete: true, Holds: []*am.UplinkHold{{
		AgentId: lab.agent, Stream: uplinkv1.Stream_STREAM_TELEMETRY, QueueEpoch: epoch, FirstSeq: row.RecordSeq, LastSeq: row.RecordSeq,
	}}}, time.Now())
	require.NoError(t, err)
	return held
}

// Đối chiếu IoC khớp mã băm ở cả năm chỗ một sự kiện để tệp, IP nguồn và IP đích, chữ
// hoa như chữ thường, IPv4 viết trong IPv6 như IPv4 (06.17 mục 4). Giá trị ở chỗ khác,
// ví dụ trong dòng lệnh, không phải là khớp. Test này cũng là phép kiểm khoá: khoá Go
// gửi đi lệch khoá kho tính ở bất kỳ loại giá trị nào thì dòng đó mất.
func TestIocScanFindsValuesWhereverTheEventKeepsThem(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	process := lab.event(t, 1007, 1, map[string]any{"process": map[string]any{"file": hashedFile(strings.ToUpper(iocSHA256))}}, nil)
	module := lab.event(t, 1005, 1, map[string]any{"module": map[string]any{"file": hashedFile(iocSHA1)}}, nil)
	job := lab.event(t, 1006, 1, map[string]any{"job": map[string]any{"file": hashedFile(iocMD5)}}, nil)
	file := lab.event(t, 1001, 1, map[string]any{"file": hashedFile(iocSHA256)}, nil)
	finding := lab.event(t, 2004, 1, map[string]any{"evidences": []any{map[string]any{"file": hashedFile(iocSHA1)}}}, nil)
	quarantined := lab.event(t, 7002, 1, map[string]any{"file": hashedFile(iocMD5)}, nil) // Tệp bị cách ly hoặc khôi phục (LLD 9.4 Đ11).
	source := lab.event(t, 4001, 1, map[string]any{"src_endpoint": map[string]any{"ip": "198.51.100.7"}}, nil)
	target := lab.event(t, 4001, 1, map[string]any{"dst_endpoint": map[string]any{"ip": "203.0.113.9"}}, nil)
	mapped := lab.event(t, 4001, 1, map[string]any{"dst_endpoint": map[string]any{"ip": "::ffff:203.0.113.10"}}, nil)
	// Hai dạng viết gọn dễ lệch nhau: một nhóm 0 đơn không được thay bằng "::", và trong
	// hai dãy 0 dài bằng nhau thì thay dãy đầu (RFC 5952).
	single := lab.event(t, 4001, 1, map[string]any{"dst_endpoint": map[string]any{"ip": "2001:0DB8:0000:0001:0001:0001:0001:0001"}}, nil)
	tied := lab.event(t, 4001, 1, map[string]any{"dst_endpoint": map[string]any{"ip": "2001:db8:0:0:1:0:0:1"}}, nil)
	mentioned := lab.process(t, "ping 203.0.113.9 "+iocSHA256, nil)
	lab.put(t, process, module, job, file, finding, quarantined, source, target, mapped, single, tied, mentioned)

	result := lab.scanIocs(t, lab.second(0), 100, lab.stillValid(iocSHA256, iocSHA1, iocMD5,
		"198.51.100.7", "203.0.113.9", "203.0.113.10", "2001:db8:0:1:1:1:1:1", "2001:db8::1:0:0:1"))
	require.Empty(t, result.TooMany)
	require.Equal(t, wantHits(process, iocSHA256, module, iocSHA1, job, iocMD5, file, iocSHA256, finding, iocSHA1, quarantined, iocMD5,
		source, "198.51.100.7", target, "203.0.113.9", mapped, "203.0.113.10",
		single, "2001:db8:0:1:1:1:1:1", tied, "2001:db8::1:0:0:1"), iocHits(result))
}

// Mỗi kết quả mang đủ những gì một cảnh báo IoC cần: thực thể là cặp giá trị và bản cài,
// giá trị khớp đứng đầu danh sách đối tượng (06.17 mục 6).
func TestIocScanReturnsWhatAnAlertNeeds(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	row := lab.event(t, 1005, 1, map[string]any{"module": map[string]any{"file": hashedFile(iocMD5)},
		"dst_endpoint": map[string]any{"ip": "203.0.113.9"}}, nil)
	lab.put(t, row)

	result := lab.scanIocs(t, lab.second(0), 100, lab.stillValid(iocMD5, "203.0.113.9"))
	require.Len(t, result.Matches, 2, "một cặp (sự kiện, IoC) là một kết quả")
	byValue := map[string]eventread.Match{}
	for _, m := range result.Matches {
		byValue[m.Indicator] = m
	}
	hash, address := byValue[iocMD5], byValue["203.0.113.9"]
	require.Equal(t, `["`+iocMD5+`","`+lab.agent+`"]`, hash.Entity)
	require.Equal(t, `["203.0.113.9","`+lab.agent+`"]`, address.Entity)
	require.Equal(t, alertcontract.Observable{Name: "file.hash.md5", Type: alertcontract.ObservableHash, Value: iocMD5}, hash.Observables[0])
	require.Equal(t, alertcontract.Observable{Name: "dst_endpoint.ip", Type: alertcontract.ObservableIP, Value: "203.0.113.9"}, address.Observables[0])
	require.Contains(t, hash.Observables, alertcontract.Observable{Name: "file.name", Type: alertcontract.ObservableFileName, Value: "a.exe"})
	require.Equal(t, lab.agent, hash.AgentID.String())
	require.Equal(t, lab.group, hash.GroupID.String())
	require.Equal(t, "KT-05", hash.Hostname)
}

// Danh sách của hãng thường ghi cả ba mã băm của một tệp: một sự kiện chỉ tính một, ưu
// tiên SHA-256 rồi SHA-1 rồi MD5 (Đ3). Mã đã hết hạn không chiếm lượt của mã còn hạn.
func TestIocScanCountsOneHashPerEvent(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	row := lab.event(t, 1001, 1, map[string]any{"file": hashedFile(iocMD5, iocSHA1, iocSHA256)}, nil)
	lab.put(t, row)

	require.Equal(t, wantHits(row, iocSHA256), iocHits(lab.scanIocs(t, lab.second(0), 100, lab.stillValid(iocMD5, iocSHA1, iocSHA256))))
	require.Equal(t, wantHits(row, iocSHA1), iocHits(lab.scanIocs(t, lab.second(0), 100, lab.stillValid(iocMD5, iocSHA1))))
	expired := lab.stillValid(iocMD5, iocSHA1)
	expired[iocSHA256] = lab.start.Add(-time.Hour)
	require.Equal(t, wantHits(row, iocSHA1), iocHits(lab.scanIocs(t, lab.second(0), 100, expired)))
}

// Sự kiện vào kho sau hạn của IoC không khớp, kể cả khi lát bắt đầu trước hạn. Bản sao,
// dòng hết hạn lưu và dòng đang bị chặn theo đúng hợp đồng đọc (06.4 mục 5).
func TestIocScanHonoursExpiryAndTheReadContract(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	target := func(ip string, edit func(*scanRow)) scanRow {
		return lab.event(t, 4001, 1, map[string]any{"dst_endpoint": map[string]any{"ip": ip}}, edit)
	}
	at := func(d time.Duration) string { return formatStoreTime(lab.start.Add(d)) }
	before := target("203.0.113.9", nil)
	after := target("203.0.113.9", func(r *scanRow) { r.IngestTime = at(500 * time.Millisecond) })
	moved := target("203.0.113.9", nil)
	copyOfMoved := moved
	copyOfMoved.IngestTime, copyOfMoved.GroupID = at(2*time.Second), lab.agent // Máy đổi nhóm giữa hai lần ghi.
	gone := target("203.0.113.9", func(r *scanRow) { r.ExpiresAt = formatStoreTime(time.Now().Add(2 * time.Second)) })
	lab.put(t, before, after, moved, copyOfMoved, gone)

	valid := map[string]time.Time{"203.0.113.9": lab.start.Add(500 * time.Millisecond)}
	require.Equal(t, wantHits(before, "203.0.113.9", moved, "203.0.113.9"), iocHits(lab.scanIocs(t, lab.second(0), 100, valid)))
	require.Empty(t, lab.scanIocs(t, lab.second(2), 100, lab.stillValid("203.0.113.9")).Matches, "bản sao ở lát sau không phải sự kiện mới")
	require.Empty(t, lab.scanIocs(t, lab.second(0), 100, map[string]time.Time{"203.0.113.9": lab.start}).Matches, "IoC đã hết hạn trước lát")

	// Quét bù sau gỡ chặn chỉ xét phần vừa gỡ; phần đang chặn thì không đọc.
	held := releasedOnly(t, lab, moved)
	slice := lab.second(0)
	slice.Only = held
	require.Equal(t, wantHits(moved, "203.0.113.9"), iocHits(lab.scanIocs(t, slice, 100, lab.stillValid("203.0.113.9"))))
}

// Khoá 64 bit chỉ để tìm nhanh: hai giá trị khác nhau trùng khoá thì không phải khớp
// (06.17 mục 4). Trùng khoá thật không dựng được, nên test ghi khoá của giá trị xấu vào
// một sự kiện mang giá trị khác.
func TestIocScanIgnoresAKeyWithoutItsValue(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	innocent := lab.event(t, 4001, 1, map[string]any{"dst_endpoint": map[string]any{"ip": "198.51.100.1"}}, nil)
	key := strings.TrimSpace(lab.queryAsAdmin(t, "SELECT halfMD5('203.0.113.9')"))
	line, err := json.Marshal(struct {
		scanRow
		Keys []string `json:"ioc_keys"`
	}{innocent, []string{key}})
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(line, &fields))
	columns := slices.Sorted(maps.Keys(fields))
	// Cột MATERIALIZED chỉ nhận giá trị ghi tay khi bật thiết lập này và khi câu INSERT kê
	// tên cột; không kê thì kho bỏ qua trường đó và tự tính.
	lab.queryAsAdmin(t, "INSERT INTO edr.events ("+strings.Join(columns, ", ")+") SETTINGS insert_allow_materialized_columns = 1 FORMAT JSONEachRow\n"+string(line))
	require.Equal(t, key, strings.TrimSpace(lab.queryAsAdmin(t, "SELECT arrayStringConcat(arrayMap(k -> toString(k), ioc_keys), ',') FROM edr.events")),
		"khoá giả phải nằm trong kho, nếu không test không dựng được ca trùng khoá")

	result := lab.scanIocs(t, lab.second(0), 100, lab.stillValid("203.0.113.9"))
	require.Empty(t, result.Matches)
}

// Lát có nhiều hơn M cặp (sự kiện, IoC) thì báo quá nhiều và không trả phần cắt dở.
func TestIocScanReportsTooManyPairs(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	both := func() scanRow {
		return lab.event(t, 4001, 1, map[string]any{"src_endpoint": map[string]any{"ip": "198.51.100.7"},
			"dst_endpoint": map[string]any{"ip": "203.0.113.9"}}, nil)
	}
	lab.put(t, both(), both())
	iocs := lab.stillValid("198.51.100.7", "203.0.113.9")

	require.Len(t, lab.scanIocs(t, lab.second(0), 4, iocs).Matches, 4)
	for name, limit := range map[string]int{"quá số cặp": 3, "quá số sự kiện": 1} {
		result := lab.scanIocs(t, lab.second(0), limit, iocs)
		require.Equal(t, []int{0}, result.TooMany, name)
		require.Empty(t, result.Matches, name)
	}
}

// Đọc gọn của câu đối chiếu giữ năm sự kiện mới nhất của mỗi cặp (IoC, bản cài) và không bao
// giờ báo quá nhiều (06.17 mục 5.4): một IoC ồn không đẩy IoC khác, hay Máy khác, ra ngoài.
func TestIocScanCompactKeepsEveryIndicatorAndMachine(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	const noisy, quiet = "203.0.113.9", "198.51.100.7"
	other := uuid.NewString()
	to := func(ip, agent string, at int) scanRow {
		return lab.event(t, 4001, 1, map[string]any{"dst_endpoint": map[string]any{"ip": ip}}, func(r *scanRow) {
			r.AgentID, r.Time = agent, formatStoreTime(lab.start.Add(time.Duration(at)*time.Second))
		})
	}
	var here, there []scanRow
	for i := range 40 {
		here, there = append(here, to(noisy, lab.agent, i)), append(there, to(noisy, other, i))
	}
	rare := to(quiet, lab.agent, 0)
	lab.put(t, slices.Concat(here, there, []scanRow{rare})...)
	iocs := lab.stillValid(noisy, quiet)

	require.Equal(t, []int{0}, lab.scanIocs(t, lab.second(0), 20, iocs).TooMany, "lát đầy đủ thì báo để chia nhỏ")

	slice := lab.second(0)
	slice.Compact = true
	result := lab.scanIocs(t, slice, 20, iocs)
	require.Empty(t, result.TooMany)
	var want []any
	for _, row := range slices.Concat(here[35:], there[35:], []scanRow{rare}) {
		ip := noisy
		if row.EventID == rare.EventID {
			ip = quiet
		}
		want = append(want, row, ip)
	}
	require.Equal(t, wantHits(want...), iocHits(result))

	// Trần dòng nhỏ hơn số cặp nhân năm thì mỗi cặp vẫn được một sự kiện trước khi cặp nào được
	// sự kiện thứ hai.
	pairs := map[string]bool{}
	for _, m := range lab.scanIocs(t, slice, 3, iocs).Matches {
		pairs[m.Entity] = true
	}
	require.Len(t, pairs, 3)
}

// Đọc gọn khi một IoC khớp 200.000 sự kiện lớn phải chạy được bằng đúng tài khoản chỉ đọc của
// Detection engine, trong trần bộ nhớ của nó: đọc gọn là mức cuối, lỗi ở đây thì luật đứng yên
// (06.17 mục 5.4, 15).
func TestIocScanCompactStaysWithinTheAccountMemory(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	const noisy, quiet = "203.0.113.9", "198.51.100.7"
	lab.queryAsAdmin(t, fmt.Sprintf(`INSERT INTO edr.events (event_id, agent_id, group_id, stream, record_seq, queue_epoch, time, received_at, class_uid, raw, ingest_time, expires_at)
		SELECT lower(hex(SHA256(toString(number)))), '%s', '%s', 'TELEMETRY', number, '%s', '%s', '%s', 4001,
		  '{"dst_endpoint":{"ip":"%s"},"process":{"cmd_line":"' || repeat('x', 4000) || '"}}', '%[7]s', '%[8]s' FROM numbers(200000)`,
		lab.agent, lab.group, strings.Repeat("0", 32), formatStoreTime(lab.start), formatStoreTime(lab.start), noisy,
		formatStoreTime(lab.start), formatStoreTime(lab.start.Add(24*time.Hour))))
	rare := lab.event(t, 4001, 1, map[string]any{"dst_endpoint": map[string]any{"ip": quiet}}, nil)
	lab.put(t, rare)
	iocs := lab.stillValid(noisy, quiet)
	for i := range 50_000 { // Danh sách đầy, như khi chạy thật.
		iocs[fmt.Sprintf("%064x", i)] = lab.start.Add(24 * time.Hour)
	}

	slice := lab.second(0)
	slice.Compact = true
	result := lab.scanIocs(t, slice, 5000, iocs)

	require.Empty(t, result.TooMany)
	found := map[string]int{}
	for _, m := range result.Matches {
		found[m.Indicator]++
	}
	require.Equal(t, map[string]int{noisy: 5, quiet: 1}, found)
	lab.queryAsAdmin(t, `SYSTEM FLUSH LOGS`)
	t.Log("đọc gọn 200.000 sự kiện 4 KB (bộ nhớ, ms):", lab.queryAsAdmin(t, `SELECT formatReadableSize(max(memory_usage)), max(query_duration_ms)
		FROM system.query_log WHERE user = 'edr_detection' AND type != 'QueryStart' FORMAT TSV`))
}
