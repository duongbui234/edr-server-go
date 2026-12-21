package agentsim_test

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
)

// reportAgent là một Agent trong dữ liệu tổng hợp của load-report.
type reportAgent struct {
	index     int
	id        string
	epoch     string // hex
	generated int64
	acked     int64
	sessions  int // Số phiên đã mở; 0 ghi là 1.
	retries   int // Số lần thử lại theo Q34.
}

// eventID tính ID của số seq theo công thức 06.4 mục 2 cho Agent a.
func (a reportAgent) eventID(t *testing.T, seq int64) string {
	t.Helper()
	epoch, err := hex.DecodeString(a.epoch)
	require.NoError(t, err)
	return rawcontract.EventID(a.id, epoch, 1, seq)
}

// reportDir dựng thư mục kết quả của một bài như scripts/lab-load.sh để lại.
type reportDir struct {
	t   *testing.T
	dir string
}

// newReportDir tạo thư mục tạm và ghi meta.env từ các cặp KEY=VALUE.
func newReportDir(t *testing.T, meta ...string) reportDir {
	t.Helper()
	d := reportDir{t: t, dir: t.TempDir()}
	d.write("meta.env", strings.Join(meta, "\n")+"\n")
	return d
}

// write ghi tệp name (đường dẫn tương đối) với nội dung body.
func (d reportDir) write(name, body string) {
	d.t.Helper()
	path := filepath.Join(d.dir, name)
	require.NoError(d.t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(d.t, os.WriteFile(path, []byte(body), 0o600))
}

// agents ghi agents.csv của tiến trình run.
func (d reportDir) agents(run string, agents ...reportAgent) {
	d.t.Helper()
	var b strings.Builder
	b.WriteString("index,hostname,agent_id,queue_epoch,generated,acked_seq,batches,sessions,retries,degraded,first_event_ms,last_event_ms,error\n")
	for _, a := range agents {
		fmt.Fprintf(&b, "%d,LOAD-%03d,%s,%s,%d,%d,1,%d,%d,0,,,\n", a.index, a.index, a.id, a.epoch, a.generated, a.acked, max(a.sessions, 1), a.retries)
	}
	d.write(run+"/agents.csv", b.String())
}

// table ghi tệp CSV name với dòng tiêu đề header và các dòng rows.
func (d reportDir) table(name, header string, rows []string) {
	d.t.Helper()
	d.write(name, header+"\n"+strings.Join(rows, "\n")+"\n")
}

// store ghi store.tsv: mỗi dòng (Agent, số, giờ phát sinh, giờ ghi kho, số bản sao).
func (d reportDir) store(rows []string) {
	d.t.Helper()
	d.write("store.tsv", strings.Join(rows, "\n")+"\n")
}

// storeRow là một dòng store.tsv: ID, Agent, epoch, số, giờ phát sinh, giờ
// ghi kho, giờ nhận, số bản sao.
func storeRow(t *testing.T, a reportAgent, seq, timeMS, ingestMS int64, copies int) string {
	t.Helper()
	return fmt.Sprintf("%s\t%s\t%s\t%d\t%d\t%d\t%d\t%d", a.eventID(t, seq), a.id, a.epoch, seq, timeMS, ingestMS, timeMS, copies)
}

// check tìm phép kiểm có tên name trong kết quả.
func check(t *testing.T, r agentsim.LoadReportResult, name string) agentsim.LoadCheck {
	t.Helper()
	for _, c := range r.Checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("không có phép kiểm %q trong %+v", name, r.Checks)
	return agentsim.LoadCheck{}
}

const (
	checkAckP95    = "Ack p95 ≤ 500 ms"
	checkAckP99    = "Ack p99 ≤ 2 s"
	checkQuery     = "Phát sinh tới tra được p95 ≤ 10 s"
	checkPage      = "Trang 50 dòng trong 24 giờ p95 ≤ 3 s"
	checkNoLoss    = "Không mất sự kiện hợp lệ"
	checkAPI       = "Event Search trả mỗi ID logic một lần"
	checkCatchUp   = "Bắt kịp trong 5 phút sau phục hồi"
	checkSteadyAck = "Agent gửi đều: hai Ack liên tiếp cách ≤ 5 s"
)

var (
	agentA = reportAgent{index: 1, id: "11111111-1111-1111-1111-111111111111", epoch: "0102030405060708090a0b0c0d0e0f10", generated: 3, acked: 3}
	agentB = reportAgent{index: 2, id: "22222222-2222-2222-2222-222222222222", epoch: "1112131415161718191a1b1c1d1e1f20", generated: 3, acked: 3}
)

// Bài tải đều (Q31–Q32): percentile theo hạng gần nhất trên mọi lô. 19 lô
// 100 ms và một lô 3 giây cho p95 = 100 ms (đạt) và p99 = 3 giây (không
// đạt). 19 mẫu tra được sau 3 giây và một mẫu hết hạn cho p95 = 3 giây; trang
// lỗi tính là chậm vô hạn. Kho có một bản sao vật lý thừa nhưng ID logic đủ.
func TestLoadReportSteadyThresholds(t *testing.T) {
	d := newReportDir(t, "TEST=steady", "START_MS=1000000", "END_MS=1100000", "AGENTS=2", "RATE=2", "PROJECT=p")
	retried := agentA
	retried.retries, retried.sessions = 3, 2
	d.agents("all", retried, agentB)
	var acks, samples, pages []string
	for i := range 20 {
		elapsed := 100_000
		if i == 7 {
			elapsed = 3_000_000
		}
		acks = append(acks, fmt.Sprintf("%d,%d,%d,1,1", 1+i%2, 1_001_000+i*1000, elapsed))
		status, visible, latency := "visible", fmt.Sprint(1_005_000+i*1000), "3000"
		if i == 3 {
			status, visible, latency = "timeout", "", ""
		}
		samples = append(samples, fmt.Sprintf("1,%d,x,%d,%d,%s,%s,3,0,%s", i, 1_002_000+i*1000, 1_003_000+i*1000, visible, latency, status))
		page := fmt.Sprintf("%d,200,50,", 1_010_000+i*5000)
		if i == 9 {
			page = fmt.Sprintf("%d,30000,0,HTTP 503", 1_010_000+i*5000)
		}
		pages = append(pages, page)
	}
	d.table("all/acks.csv", "agent,ack_ms,elapsed_us,first_seq,records", acks)
	d.table("all/samples.csv", "agent,seq,event_id,event_ms,acked_ms,visible_ms,latency_ms,polls,errors,status", samples)
	d.table("all/pages.csv", "started_ms,elapsed_ms,items,error", pages)
	d.store([]string{
		storeRow(t, agentA, 1, 1_000_000, 1_001_000, 2), storeRow(t, agentA, 2, 1_000_500, 1_001_500, 1),
		storeRow(t, agentA, 3, 1_001_000, 1_002_000, 1), storeRow(t, agentB, 1, 1_000_000, 1_001_000, 1),
		storeRow(t, agentB, 2, 1_000_500, 1_001_500, 1), storeRow(t, agentB, 3, 1_001_000, 1_002_000, 1),
	})
	d.write("api-check.tsv", fmt.Sprintf("1\t%s\t3\t3\t0\n2\t%s\t3\t3\t0\n", agentA.id, agentB.id))
	// Kích thước topic theo "rpk cluster logdirs describe --aggregate-into topic".
	d.write("topics.txt", "BROKER  DIR                     TOPIC             SIZE\n"+
		"0       /var/lib/redpanda/data  agent.events.raw  1200\n"+
		"0       /var/lib/redpanda/data  events.norm       6144\n")

	r, err := agentsim.LoadReport(d.dir)
	require.NoError(t, err)
	require.Equal(t, "steady", r.Test)
	// Sáu ID logic: 1200 B và 6 KiB trên topic là 200 B và 1024 B mỗi sự kiện.
	require.Contains(t, r.Markdown, "| agent.events.raw | 1.2 KiB | 200 B |")
	require.Contains(t, r.Markdown, "| events.norm | 6.0 KiB | 1024 B |")
	require.True(t, check(t, r, checkAckP95).Pass, "p95 = 100 ms")
	require.Equal(t, "100 ms", check(t, r, checkAckP95).Value)
	require.False(t, check(t, r, checkAckP99).Pass, "p99 = 3 giây vượt 2 giây")
	require.Equal(t, "3000 ms", check(t, r, checkAckP99).Value)
	require.True(t, check(t, r, checkQuery).Pass, "mẫu hết hạn là mẫu thứ 20, p95 là mẫu thứ 19")
	require.Equal(t, "3.0 s", check(t, r, checkQuery).Value)
	require.True(t, check(t, r, checkPage).Pass, "một trang lỗi là lần thứ 20")
	require.True(t, check(t, r, checkNoLoss).Pass)
	require.True(t, check(t, r, checkAPI).Pass)
	require.False(t, r.Passed(), "một phép kiểm không đạt thì bài không đạt")
	require.Contains(t, r.Markdown, "| 7 | 6 |", "bảng đối chiếu ghi bản sao vật lý 7 và ID logic 6")
	// Ack của mỗi Agent cách nhau 2 giây (hai Agent xen kẽ mỗi giây): không
	// khoảng nào quá 2 giây; 3 lần thử lại và một phiên mở thêm.
	require.Contains(t, r.Markdown, "| all | 2 | 3 | 1 | 0 | 0 | 2.0 s |", "bảng gửi lại theo tiến trình")
	require.FileExists(t, filepath.Join(d.dir, "report.md"))
}

// Ngưỡng Ack theo định nghĩa của kế hoạch (Q33, quyết định điều phối
// 20/12/2026): từ lần gửi đầu của lô tới Ack hợp lệ, tính cả thời gian chờ
// theo lịch Q34 sau RETRY_LATER. 18 lô nhận Ack ngay ở lần gửi đầu (100 ms),
// hai lô phải gửi lại và nhận Ack 1,5 giây sau lần gửi đầu dù lần gửi cuối
// chỉ mất 100 ms. Theo lần gửi đầu, p95 = 1500 ms (không đạt), p99 = 1500 ms
// (đạt); bảng vẫn có cột phụ "lần gửi cuối" với p95 = 100 ms.
func TestLoadReportAckThresholdsCountFromFirstSend(t *testing.T) {
	d := newReportDir(t, "TEST=steady", "START_MS=1000000", "END_MS=1100000", "AGENTS=1", "RATE=1", "PROJECT=p")
	d.agents("all", agentA)
	var acks []string
	for i := range 20 {
		first := 100_000
		if i == 4 || i == 11 {
			first = 1_500_000
		}
		acks = append(acks, fmt.Sprintf("1,%d,100000,%d,1,%d", 1_001_000+i*1000, i+1, first))
	}
	d.table("all/acks.csv", "agent,ack_ms,elapsed_us,first_seq,records,first_elapsed_us", acks)

	r, err := agentsim.LoadReport(d.dir)
	require.NoError(t, err)
	require.False(t, check(t, r, checkAckP95).Pass, "hai lô gửi lại vượt 500 ms tính từ lần gửi đầu")
	require.Equal(t, "1500 ms", check(t, r, checkAckP95).Value)
	require.True(t, check(t, r, checkAckP99).Pass)
	require.Equal(t, "1500 ms", check(t, r, checkAckP99).Value)
	require.Contains(t, r.Markdown, "| Cả bài, từ lần gửi đầu | 20 | 100 ms | 1500 ms | 1500 ms | 1500 ms |")
	require.Contains(t, r.Markdown, "| Cả bài, lần gửi cuối | 20 | 100 ms | 100 ms | 100 ms | 100 ms |")
}

// Bài ngắt mạng: R = lúc nối lại mạng. Ba bản ghi phát sinh khi ngắt vào kho
// tới 40 giây sau R; dữ liệu mới phát sinh từ R+20 giây có độ trễ 1 giây
// trong mọi khoảng 10 giây sau đó. Bắt kịp = muộn hơn trong hai mốc = 40
// giây. Agent gửi đều có hai Ack cách nhau lâu nhất 4 giây.
func TestLoadReportNetworkCatchUp(t *testing.T) {
	const start, f0, f1, end = 1_000_000, 1_060_000, 1_360_000, 1_660_000
	d := newReportDir(t, "TEST=network", fmt.Sprintf("START_MS=%d", start), fmt.Sprintf("END_MS=%d", end),
		fmt.Sprintf("FAULT_START_MS=%d", f0), fmt.Sprintf("FAULT_END_MS=%d", f1), "FAULT_RUN=cut", "STEADY_RUN=steady",
		"AGENTS=2", "RATE=2", "PROJECT=p")
	var rows []string
	seq := int64(0)
	add := func(timeMS, ingestMS int64) {
		seq++
		rows = append(rows, storeRow(t, agentA, seq, timeMS, ingestMS, 1))
	}
	add(1_010_000, 1_011_000)
	add(1_100_000, 1_380_000)
	add(1_200_000, 1_390_000)
	add(1_300_000, 1_400_000)
	for ts := int64(f1); ts < end; ts += 10_000 {
		latency := int64(1000)
		if ts < f1+20_000 {
			latency = 30_000
		}
		add(ts, ts+latency)
	}
	cut := agentA
	cut.generated, cut.acked = seq, seq
	steady := agentB
	steady.generated, steady.acked = 1, 1
	rows = append(rows, storeRow(t, steady, 1, 1_001_000, 1_002_000, 1))
	d.store(rows)
	d.agents("cut", cut)
	d.agents("steady", steady)
	var acks []string
	for at := int64(start + 1000); at < end; at += 1000 {
		if at > 1_370_000 && at < 1_374_000 {
			continue // Khoảng lặng 4 giây lúc 99 Agent gửi bù.
		}
		acks = append(acks, fmt.Sprintf("2,%d,80000,1,2", at))
	}
	d.table("steady/acks.csv", "agent,ack_ms,elapsed_us,first_seq,records", acks)
	d.write("api-check.tsv", fmt.Sprintf("1\t%s\t%d\t%d\t0\n2\t%s\t1\t1\t0\n", cut.id, seq, seq, steady.id))

	r, err := agentsim.LoadReport(d.dir)
	require.NoError(t, err)
	require.True(t, check(t, r, checkCatchUp).Pass)
	require.Equal(t, "40.0 s", check(t, r, checkCatchUp).Value)
	require.True(t, check(t, r, checkSteadyAck).Pass)
	require.Equal(t, "4.0 s", check(t, r, checkSteadyAck).Value)
	require.True(t, check(t, r, checkNoLoss).Pass)
	require.True(t, check(t, r, checkAPI).Pass)
	require.True(t, r.Passed())
	require.Contains(t, r.Markdown, "| 3 |", "ba bản ghi tồn lúc phục hồi")
}

// Đối chiếu định danh: Agent A được Ack tới 3 nhưng kho thiếu số 2; một
// dòng của B có ID không khớp công thức 06.4; B còn một bản ghi chưa gửi.
// Cả ba là mất hoặc sai sự kiện hợp lệ.
func TestLoadReportFindsMissingAndWrongIDs(t *testing.T) {
	d := newReportDir(t, "TEST=steady", "START_MS=1000000", "END_MS=1100000", "AGENTS=2", "RATE=2", "PROJECT=p")
	b := agentB
	b.generated = 4
	d.agents("all", agentA, b)
	wrong := storeRow(t, agentB, 2, 1_000_500, 1_001_500, 1)
	wrong = strings.Repeat("0", 64) + wrong[64:]
	d.store([]string{
		storeRow(t, agentA, 1, 1_000_000, 1_001_000, 1), storeRow(t, agentA, 3, 1_001_000, 1_002_000, 1),
		storeRow(t, agentB, 1, 1_000_000, 1_001_000, 1), wrong, storeRow(t, agentB, 3, 1_001_000, 1_002_000, 1),
	})
	d.write("api-check.tsv", fmt.Sprintf("1\t%s\t2\t2\t1\n", agentA.id))

	r, err := agentsim.LoadReport(d.dir)
	require.NoError(t, err)
	noLoss := check(t, r, checkNoLoss)
	require.False(t, noLoss.Pass)
	require.Equal(t, "thiếu 1, sai ID 1, chưa gửi 1", noLoss.Value)
	require.False(t, check(t, r, checkAPI).Pass, "API thiếu một ID so với kho")
	require.False(t, r.Passed())
}
