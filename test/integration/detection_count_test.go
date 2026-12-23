package integration

import (
	"fmt"
	"maps"
	"math/rand/v2"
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
	"github.com/duongbui234/edr-server-go/internal/pipe"
)

// bruteForce là luật mẫu của LLD 06.16 mục 2: một IP đăng nhập sai quá 10 lần.
const bruteForce = `class_uid=3002 activity_id=1 status_id=2 | stats count by src_endpoint.ip | where count > 10`

// counting dịch một câu đếm hợp lệ với cửa sổ window. Trường thực thể là trường sau
// by, như rule_version của luật đếm.
func counting(t *testing.T, query string, window time.Duration) pipe.Program {
	t.Helper()
	q, err := pipe.Parse(query)
	require.NoError(t, err, query)
	p, err := pipe.Compile(q, []string{q.GroupBy()}, window)
	require.NoError(t, err)
	return p
}

// login dựng một lần đăng nhập sai của user từ ip, phát sinh lúc at theo đồng hồ Máy
// và ghi kho ở đầu lát một giây thứ second. user hoặc ip rỗng thì sự kiện không có
// trường đó. edit sửa dòng trước khi trả, có thể nil.
func (l *scanLab) login(t *testing.T, user, ip string, at time.Time, second int, edit func(*scanRow)) scanRow {
	t.Helper()
	fields := map[string]any{}
	if user != "" {
		fields["user"] = map[string]any{"name": user}
	}
	if ip != "" {
		fields["src_endpoint"] = map[string]any{"ip": ip}
	}
	return l.event(t, 3002, 1, fields, func(r *scanRow) {
		r.Time, r.IngestTime = formatStoreTime(at), formatStoreTime(l.second(second).From)
		if edit != nil {
			edit(r)
		}
	})
}

// seconds là lát ghi kho từ đầu lát thứ from tới đầu lát thứ to, của một phiên bản
// luật bắt đầu chạy ở lát 0.
func (l *scanLab) seconds(from, to int) eventread.Slice {
	s := l.second(from)
	s.To, s.Since = l.second(to).From, l.start
	s.Until = s.To
	return s
}

// countHeld chạy một luật đếm trên lát, với phạm vi đang chặn cho trước, và trả ID
// các sự kiện khớp đã sắp.
func (l *scanLab) countHeld(t *testing.T, program pipe.Program, holds *am.GetUplinkHoldsResponse, slice eventread.Slice) []string {
	t.Helper()
	result := l.scan(t, holds, slice, 5000, program)
	require.Empty(t, result.TooMany)
	return matched(result, 1)[0]
}

// count là countHeld khi không chặn gì.
func (l *scanLab) count(t *testing.T, program pipe.Program, slice eventread.Slice) []string {
	t.Helper()
	return l.countHeld(t, program, noHolds(), slice)
}

// Ví dụ xuyên suốt của LLD 06.16 mục 2: KT-05 ghi 10 lần sai và gửi ngay, lần thứ 11
// từ KT-07 tới muộn. Luật xét theo giờ phát sinh nên thấy cửa sổ 11 lần, và chỉ trả
// những sự kiện chưa trả ở lát trước.
func TestScanCountsAPasswordGuessingRun(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	rule := counting(t, bruteForce, 10*time.Minute)
	nine := lab.start.Truncate(time.Hour) // Giờ phát sinh, theo đồng hồ Máy, không liên quan giờ ghi kho.
	var first []scanRow
	for i := range 10 {
		first = append(first, lab.login(t, "admin", "192.0.2.10", nine.Add(time.Duration(i)*time.Second), 0, nil))
	}
	late := lab.login(t, "admin", "192.0.2.10", nine.Add(70*time.Second), 1, nil)
	replay := late
	replay.IngestTime, replay.AttemptID = formatStoreTime(lab.second(2).From), "00000000-0000-4000-8000-000000000002"
	next := []scanRow{
		lab.login(t, "admin", "192.0.2.10", nine.Add(3*time.Minute), 3, nil),
		lab.login(t, "admin", "192.0.2.10", nine.Add(3*time.Minute+time.Second), 3, nil),
	}
	lab.put(t, append(append(first, late, replay), next...)...)

	require.Empty(t, lab.count(t, rule, lab.seconds(0, 1)), "đúng 10 lần chưa phải quá 10")
	require.Equal(t, eventIDs(append(first, late)...), lab.count(t, rule, lab.seconds(1, 2)), "lần thứ 11 làm cả cửa sổ khớp")
	require.Empty(t, lab.count(t, rule, lab.seconds(2, 3)), "bản sao của Event sink không phải sự kiện mới")
	require.Equal(t, eventIDs(next...), lab.count(t, rule, lab.seconds(3, 4)), "cửa sổ đã báo thì chỉ trả phần mới")
}

// Cửa sổ đã vượt ngưỡng trước khi phiên bản luật này chạy thì chưa ai được báo, nên
// vẫn trả đủ. Đã vượt ở một lát mà phiên bản này quét thì chỉ trả phần mới.
func TestScanCountsWindowsTheRuleVersionNeverReported(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	at := lab.start.Add(-10 * time.Minute)
	var old []scanRow
	for i := range 4 {
		old = append(old, lab.login(t, "admin", "", at.Add(time.Duration(i)*time.Second), 0, nil))
	}
	next := lab.login(t, "admin", "", at.Add(time.Minute), 1, nil)
	lab.put(t, append(slices.Clone(old), next)...)
	rule := counting(t, failedUser+"> 3", 10*time.Minute)

	slice := lab.seconds(1, 2) // Since ở đầu lát 0: lát 0 đã do phiên bản này quét.
	require.Equal(t, eventIDs(next), lab.count(t, rule, slice))
	slice.Since = slice.From // Phiên bản mới bắt đầu chạy từ lát này.
	require.Equal(t, eventIDs(append(slices.Clone(old), next)...), lab.count(t, rule, slice))
}

// failedUser là câu đếm số lần đăng nhập sai theo tài khoản; phần where để test tự nối.
const failedUser = `class_uid=3002 activity_id=1 status_id=2 | stats count by user.name | where count `

// Ngưỡng và cửa sổ đúng như người viết luật gõ: "> N" cần N + 1 lần, ">= N" cần N
// lần, cửa sổ gồm cả hai đầu và trượt theo giờ phát sinh, không theo giờ tới kho.
func TestScanCountsUpToTheThresholdWithinTheWindow(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	// Một giờ chẵn theo đồng hồ Máy, để một trường hợp đặt được sự kiện vắt qua hai giờ.
	hour := lab.start.Truncate(time.Hour).Add(-24 * time.Hour)
	every := func(step time.Duration, n int) []time.Duration {
		out := make([]time.Duration, n)
		for i := range out {
			out[i] = time.Duration(i) * step
		}
		return out
	}
	for second, tt := range []struct {
		name   string
		where  string
		window time.Duration
		at     []time.Duration // Giờ phát sinh của từng lần, tính từ hour.
		found  int             // Số sự kiện đầu danh sách được trả; 0 là luật không khớp.
	}{
		{"đúng ngưỡng", "> 3", 10 * time.Minute, every(time.Second, 3), 0},
		{"quá ngưỡng một lần", "> 3", 10 * time.Minute, every(time.Second, 4), 4},
		{"từ N lần, đúng N", ">= 3", 10 * time.Minute, every(time.Second, 3), 3},
		{"từ N lần, thiếu một", ">= 3", 10 * time.Minute, every(time.Second, 2), 0},
		{"hai đầu cách đúng một cửa sổ", ">= 3", 10 * time.Minute, every(5*time.Minute, 3), 3},
		{"quá cửa sổ một mili giây", ">= 3", 10 * time.Minute, []time.Duration{0, 5 * time.Minute, 10*time.Minute + time.Millisecond}, 0},
		{"vắt qua hai ô giờ", "> 3", 10 * time.Minute, []time.Duration{59*time.Minute + 50*time.Second, time.Hour + 5*time.Second, time.Hour + 10*time.Second, time.Hour + 20*time.Second}, 4},
		// Cửa sổ dài hơn một ô 10 phút nhiều lần: phải đọc mọi ô ở giữa.
		{"cửa sổ 6 giờ, cách nhau 30 phút", "> 11", 6 * time.Hour, every(30*time.Minute, 12), 12},
		{"cửa sổ 6 giờ, thiếu một lần", "> 12", 6 * time.Hour, every(30*time.Minute, 12), 0},
		// 9 phút và 34 phút nằm ở hai ô cách nhau ba ô: số ô mỗi phía phải làm tròn lên.
		{"cửa sổ không chia hết cho 10 phút", ">= 2", 25 * time.Minute, []time.Duration{9 * time.Minute, 34 * time.Minute}, 2},
		// Máy gửi bù cùng lúc các lần cách nhau một giờ: không được cộng dồn.
		{"gửi bù không cộng dồn", "> 1", 10 * time.Minute, every(time.Hour, 5), 0},
		{"lần lẻ ngoài cụm không được trả", "> 3", 10 * time.Minute, append(every(time.Second, 4), 20*time.Minute), 4},
		{"cửa sổ 1 phút", "> 1", time.Minute, every(61*time.Second, 4), 0},
	} {
		rule := counting(t, failedUser+tt.where, tt.window)
		// put ghi các lần của một tài khoản riêng: before lần đầu tới kho ở lát at, phần
		// còn lại tới ở lát kế tiếp. Mỗi lát chỉ có một tài khoản là mới, nên các trường
		// hợp không lẫn vào nhau.
		put := func(user string, at, before int) []scanRow {
			var rows []scanRow
			for i, offset := range tt.at {
				slice := at
				if i >= before {
					slice++
				}
				rows = append(rows, lab.login(t, user, "", hour.Add(offset), slice, nil))
			}
			lab.put(t, rows...)
			return rows
		}
		first := 3 * second
		together := put(fmt.Sprintf("user-%d", second), first, len(tt.at))
		require.Equal(t, eventIDs(together[:tt.found]...), lab.count(t, rule, lab.seconds(first, first+1)), tt.name)

		// Lần cuối tới sau các lần kia: ngữ cảnh đọc từ kho phải lùi đủ một cửa sổ. Bỏ qua
		// trường hợp mà phần tới trước đã tự vượt ngưỡng.
		if tt.found != 0 && tt.found != len(tt.at) {
			continue
		}
		split := put(fmt.Sprintf("late-%d", second), first+1, len(tt.at)-1)
		require.Empty(t, lab.count(t, rule, lab.seconds(first+1, first+2)), "%s: chưa đủ số lần", tt.name)
		require.Equal(t, eventIDs(split[:tt.found]...), lab.count(t, rule, lab.seconds(first+2, first+3)), "%s: lần cuối tới muộn", tt.name)
	}
}

// Thứ được đếm là giá trị đã chuẩn hoá của trường sau by, trên mọi Máy, và kết quả
// mang đủ những gì cảnh báo cần như kết quả của luật lọc.
func TestScanCountsOneEntityAcrossSpellingsAndHosts(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	at := lab.start.Add(-10 * time.Minute)
	users := counting(t, failedUser+"> 3", 10*time.Minute)

	var mixed []scanRow
	for i, name := range []string{"Admin", "ADMIN", "admin", "aDmIn"} {
		mixed = append(mixed, lab.login(t, name, "", at.Add(time.Duration(i)*time.Second), 0, nil))
	}
	lab.put(t, mixed...)
	result := lab.scan(t, noHolds(), lab.seconds(0, 1), 100, users)
	require.Equal(t, eventIDs(mixed...), matched(result, 1)[0])
	for _, m := range result.Matches {
		require.Equal(t, "admin", m.Entity, "Admin và ADMIN là một tài khoản")
	}

	// Một IP dò bốn Máy, mỗi Máy một lần.
	byIP := counting(t, `class_uid=3002 status_id=2 | stats count by src_endpoint.ip | where count > 3`, 10*time.Minute)
	var hosts []scanRow
	for i := range 4 {
		hosts = append(hosts, lab.login(t, fmt.Sprintf("u%d", i), "198.51.100.7", at, 1, func(r *scanRow) {
			r.AgentID = fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
			r.SeverityID = 3
			r.Raw = `{"disposition_id":2,"user":{"name":"x"}}`
		}))
	}
	lab.put(t, hosts...)
	result = lab.scan(t, noHolds(), lab.seconds(1, 2), 100, byIP)
	require.Equal(t, eventIDs(hosts...), matched(result, 1)[0])
	agents := map[string]bool{}
	for _, m := range result.Matches {
		require.Equal(t, "198.51.100.7", m.Entity)
		require.Equal(t, 2, m.Disposition, "lớp bảo vệ trên máy đã làm gì")
		require.Equal(t, 3, m.Severity)
		require.Equal(t, "KT-05", m.Hostname)
		require.Equal(t, uuid.MustParse(lab.group), m.GroupID)
		require.Equal(t, at, m.Time)
		require.Equal(t, lab.start.Add(7*24*time.Hour), m.ExpiresAt)
		require.Contains(t, m.Observables, alertcontract.Observable{Name: "src_endpoint.ip", Type: alertcontract.ObservableIP, Value: "198.51.100.7"})
		require.Len(t, m.Observables, 2, "IP nguồn và tài khoản")
		agents[m.AgentID.String()] = true
	}
	require.Len(t, agents, 4)

	// Không được đếm: lần thành công, sự kiện thiếu trường đếm, bản sao, và dòng sắp hết hạn.
	success := func(r *scanRow) { r.StatusID = 1 }
	var none []scanRow
	for range 3 {
		none = append(none,
			lab.login(t, "ok", "", at, 2, nil),
			lab.login(t, "", "203.0.113.5", at, 2, nil))
	}
	replayed := lab.login(t, "replayed", "", at, 2, nil)
	for range 3 {
		copied := replayed
		copied.AttemptID = uuid.NewString()
		none = append(none, copied)
	}
	none = append(none,
		lab.login(t, "ok", "", at, 2, success),
		lab.login(t, "replayed", "", at, 2, nil),
		lab.login(t, "replayed", "", at, 2, nil),
		lab.login(t, "expiring", "", at, 2, nil), lab.login(t, "expiring", "", at, 2, nil), lab.login(t, "expiring", "", at, 2, nil),
		lab.login(t, "expiring", "", at, 2, func(r *scanRow) { r.ExpiresAt = formatStoreTime(time.Now().Add(2 * time.Second)) }))
	lab.put(t, none...)
	require.Empty(t, lab.count(t, users, lab.seconds(2, 3)))

	// Dòng đang bị chặn không được đếm.
	var held []scanRow
	for range 4 {
		held = append(held, lab.login(t, "held", "", at, 3, nil))
	}
	lab.put(t, held...)
	holds := &am.GetUplinkHoldsResponse{Complete: true, Holds: []*am.UplinkHold{{
		AgentId: lab.agent, Stream: uplinkv1.Stream_STREAM_TELEMETRY, FirstSeq: held[3].RecordSeq, LastSeq: held[3].RecordSeq}}}
	require.Empty(t, lab.scan(t, holds, lab.seconds(3, 4), 100, users).Matches)
	require.Equal(t, eventIDs(held...), lab.count(t, users, lab.seconds(3, 4)))
}

// Luật đếm khớp quá nhiều sự kiện thì không trả phần bị cắt. Đọc gọn thì trả năm sự
// kiện mới nhất của mỗi thực thể vượt ngưỡng (LLD 06.16 mục 4.2 và 4.5).
func TestScanCountsUnderTheResultLimit(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	at := lab.start.Add(-10 * time.Minute)
	var loud, second []scanRow
	for i := range 30 {
		loud = append(loud, lab.login(t, "loud", "", at.Add(time.Duration(i)*time.Second), 0, nil))
	}
	for i := range 6 {
		second = append(second, lab.login(t, "second", "", at.Add(time.Duration(i)*time.Second), 0, nil))
	}
	quiet := lab.login(t, "quiet", "", at, 0, nil)
	lab.put(t, append(append(slices.Clone(loud), second...), quiet)...)
	rule := counting(t, failedUser+"> 3", 10*time.Minute)

	exact := lab.scan(t, noHolds(), lab.seconds(0, 1), 36, rule)
	require.Empty(t, exact.TooMany, "đúng trần chưa phải là vượt")
	require.Equal(t, eventIDs(append(slices.Clone(loud), second...)...), matched(exact, 1)[0])

	over := lab.scan(t, noHolds(), lab.seconds(0, 1), 35, rule)
	require.Equal(t, []int{0}, over.TooMany)
	require.Empty(t, over.Matches, "kết quả bị cắt không được trả")

	compact := lab.seconds(0, 1)
	compact.Compact = true
	result := lab.scan(t, noHolds(), compact, 35, rule)
	require.Empty(t, result.TooMany)
	require.Equal(t, eventIDs(append(slices.Clone(loud[25:]), second[1:]...)...), matched(result, 1)[0])

	// Trần nhỏ hơn số kết quả của đọc gọn: vẫn trả đủ M, mỗi thực thể một sự kiện mới
	// nhất trước rồi mới tới sự kiện thứ hai. Đợt dò từ hàng nghìn IP vì thế vẫn báo ngay.
	tight := lab.scan(t, noHolds(), compact, 3, rule)
	require.Empty(t, tight.TooMany)
	require.Equal(t, eventIDs(loud[29], second[5], loud[28]), matched(tight, 1)[0])
}

// fact là một lần đăng nhập mà test đối chiếu tự biết, để tính tay bằng Go.
type fact struct {
	row    scanRow
	user   string        // Tài khoản chữ thường, là thực thể.
	at     time.Duration // Giờ phát sinh tính từ một mốc.
	counts bool          // Có khớp bộ lọc của luật không.
}

// overThreshold tính tay kết quả đúng: sự kiện thuộc ít nhất một cửa sổ dài window
// có từ atLeast lần trở lên của cùng tài khoản. Nó duyệt mọi cửa sổ kết thúc ở từng
// sự kiện, không dùng gì chung với câu truy vấn đang được kiểm.
func overThreshold(facts []fact, window time.Duration, atLeast int) []string {
	found := map[string]bool{}
	for _, end := range facts {
		if !end.counts {
			continue
		}
		var inside []string
		for _, f := range facts {
			if f.counts && f.user == end.user && f.at >= end.at-window && f.at <= end.at {
				inside = append(inside, f.row.EventID)
			}
		}
		if len(inside) >= atLeast {
			for _, id := range inside {
				found[id] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// Đối chiếu ngẫu nhiên (LLD 06.16 mục 13): nhiều lát nhỏ, một lát lớn và kết quả tính
// tay cho cùng tập sự kiện, kể cả khi sự kiện tới muộn, có bản sao, và có phần bị
// chặn rồi được gỡ.
func TestScanCountsTheSameInManySlicesAsInOne(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	const ingestSeconds = 600 // Giờ ghi kho trải trong 10 phút kể từ đầu lát mặc định.
	base := lab.start.Add(-48 * time.Hour)
	for _, tt := range []struct {
		seed    uint64
		window  time.Duration
		atLeast int
		events  int
	}{
		{1, 10 * time.Minute, 3, 150},
		{2, 90 * time.Minute, 6, 150},
		{3, 3 * time.Hour, 8, 180},
		{4, 25 * time.Minute, 2, 60},
	} {
		t.Run(fmt.Sprintf("cửa sổ %s từ %d lần", tt.window, tt.atLeast), func(t *testing.T) {
			rng := rand.New(rand.NewPCG(tt.seed, 7)) //nolint:gosec // Dữ liệu test phải lặp lại được theo seed.
			ms := func(limit time.Duration) time.Duration {
				return time.Duration(rng.Int64N(limit.Milliseconds())) * time.Millisecond
			}
			stored := func(d time.Duration) string { return formatStoreTime(lab.start.Add(d)) }
			agents := []string{lab.agent, uuid.NewString(), uuid.NewString()}
			prefix := fmt.Sprintf("s%d-", tt.seed) // Tách các trường hợp: cùng một kho, mỗi luật chỉ thấy tài khoản của mình.
			// Vài tâm cụm để có chỗ dày vượt ngưỡng và chỗ thưa không vượt.
			centers := make([]time.Duration, 10)
			for i := range centers {
				centers[i] = ms(8 * tt.window)
			}
			var facts []fact
			var rows []scanRow
			for range tt.events {
				user := prefix + []string{"an", "binh", "chi", "dung", "em"}[rng.IntN(5)]
				typed := user
				if rng.IntN(3) == 0 {
					typed = strings.ToUpper(user)
				}
				at := centers[rng.IntN(len(centers))] + ms(tt.window*3/2)
				ingest := ms(ingestSeconds * time.Second) // Ngẫu nhiên so với giờ phát sinh, nên nhiều lần tới muộn.
				counts := rng.IntN(8) != 0
				row := lab.login(t, typed, "192.0.2.10", base.Add(at), 0, func(r *scanRow) {
					r.AgentID = agents[rng.IntN(len(agents))]
					r.EventID = eventIDFor(r.AgentID, r.QueueEpoch, r.Stream, r.RecordSeq)
					r.IngestTime, r.ReceivedAt = stored(ingest), stored(ingest)
					if !counts {
						r.StatusID = 1 // Đăng nhập đúng.
					}
				})
				facts = append(facts, fact{row: row, user: user, at: at, counts: counts})
				rows = append(rows, row)
				// Bản sao: Event sink phát lại (cùng giờ nhận) hoặc Agent gửi lại (nhận sau).
				for range rng.IntN(8) / 6 {
					later := ingest + ms(ingestSeconds*time.Second-ingest) + time.Millisecond
					copied := row
					copied.AttemptID, copied.IngestTime = uuid.NewString(), stored(later)
					if rng.IntN(2) == 0 {
						copied.ReceivedAt = stored(later)
					}
					rows = append(rows, copied)
				}
			}
			lab.put(t, rows...)
			// Chặn vài đoạn record_seq của một Máy. Đoạn bắt đầu ở sự kiện nằm trong cửa sổ vượt
			// ngưỡng, nên chắc chắn chặn làm đổi kết quả.
			after := overThreshold(facts, tt.window, tt.atLeast)
			holds := &am.GetUplinkHoldsResponse{Complete: true}
			matching := 0
			for _, f := range facts {
				if f.row.AgentID != lab.agent || !slices.Contains(after, f.row.EventID) {
					continue
				}
				if matching%7 == 0 {
					holds.Holds = append(holds.Holds, &am.UplinkHold{AgentId: lab.agent, Stream: uplinkv1.Stream_STREAM_TELEMETRY, FirstSeq: f.row.RecordSeq, LastSeq: f.row.RecordSeq + 1})
				}
				matching++
			}
			require.NotEmpty(t, holds.Holds)
			visible := slices.DeleteFunc(slices.Clone(facts), func(f fact) bool {
				return slices.ContainsFunc(holds.Holds, func(h *am.UplinkHold) bool {
					return f.row.AgentID == h.AgentId && f.row.RecordSeq >= h.FirstSeq && f.row.RecordSeq <= h.LastSeq
				})
			})
			before := overThreshold(visible, tt.window, tt.atLeast)
			// Dữ liệu phải đủ để phân biệt: có khớp, không khớp hết, và phần bị chặn làm đổi kết quả.
			require.NotEmpty(t, before)
			require.Less(t, len(after), len(facts))
			require.NotEqual(t, before, after)

			rule := counting(t, fmt.Sprintf(`user.name="%s*" %s>= %d`, prefix, failedUser, tt.atLeast), tt.window)
			whole := lab.seconds(0, ingestSeconds+1)
			require.Equal(t, before, lab.countHeld(t, rule, holds, whole), "một lát lớn, đang chặn")
			require.Equal(t, after, lab.countHeld(t, rule, noHolds(), whole), "một lát lớn, không chặn")

			// Nhiều lát nhỏ nối nhau như luật chạy theo lịch, khi phần kia đang bị chặn.
			found := map[string]bool{}
			for from := 0; from <= ingestSeconds; {
				to := min(from+1+rng.IntN(40), ingestSeconds+1)
				for _, id := range lab.countHeld(t, rule, holds, lab.seconds(from, to)) {
					found[id] = true
				}
				from = to
			}
			require.Equal(t, before, slices.Sorted(maps.Keys(found)), "nhiều lát nhỏ, đang chặn")

			// Gỡ chặn rồi quét bù: chỉ phần vừa gỡ là mới, ngữ cảnh tới cuối khoảng trống
			// (mục 4.6). Gộp với những gì đã trả phải bằng kết quả như chưa từng chặn.
			released, err := eventread.NewHolds(holds, time.Now())
			require.NoError(t, err)
			for from := 0; from <= ingestSeconds; {
				to := min(from+60+rng.IntN(240), ingestSeconds+1)
				slice := lab.seconds(from, to)
				slice.Since, slice.Only, slice.Until = slice.From, released, lab.second(ingestSeconds+1).From
				for _, id := range lab.countHeld(t, rule, noHolds(), slice) {
					require.Contains(t, after, id, "quét bù không được trả sự kiện ngoài cửa sổ vượt ngưỡng")
					found[id] = true
				}
				from = to
			}
			require.Equal(t, after, slices.Sorted(maps.Keys(found)), "nhiều lát nhỏ rồi quét bù phần vừa gỡ")
		})
	}
}
