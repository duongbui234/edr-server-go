package agentsim_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

const (
	checkPolicyApplied  = "Đổi policy nhóm gốc: mọi Agent báo đã áp ≤ 60 s"
	checkPolicyLast     = "Đổi hai lần sát nhau: mọi Agent dừng ở bản cuối"
	checkPolicyAck      = "Ack p95 lúc đổi policy không xấu hơn lúc không đổi"
	checkPolicyGateways = "Agent chia qua hai Gateway"
)

// policyReport dựng thư mục kết quả của bài policy mà mọi ngưỡng đều đạt: hai Agent trên hai Gateway, 60 giây
// không đổi gì, ba lần đổi cách nhau 20 giây rồi hai lần sát nhau. files ghi đè tệp cùng tên.
func policyReport(t *testing.T, files map[string]string) agentsim.LoadReportResult {
	t.Helper()
	d := newReportDir(t, "TEST=policy", "START_MS=1000000", "END_MS=1160000", "AGENTS=2", "RATE=2", "PROJECT=p",
		"POLICY_ENTRIES=500", "POLICY_BYTES=498000")
	// Cột cuối: chuỗi băm trên đĩa của Agent lúc hết bài.
	d.write("all/agents.csv", "index,hostname,agent_id,queue_epoch,generated,acked_seq,batches,sessions,retries,degraded,first_event_ms,last_event_ms,error,policy_digest\n"+
		fmt.Sprintf("1,LOAD-001,%s,%s,3,3,1,1,0,0,,,,e5\n2,LOAD-002,%s,%s,3,3,1,1,0,0,,,,e5\n", agentA.id, agentA.epoch, agentB.id, agentB.epoch))
	var acks []string
	for at := 1_001_000; at < 1_160_000; at += 1000 {
		acks = append(acks, fmt.Sprintf("%d,%d,100000,1,1", 1+at/1000%2, at))
	}
	d.table("all/acks.csv", "agent,ack_ms,elapsed_us,first_seq,records", acks)
	d.table("all/samples.csv", "agent,seq,event_id,event_ms,acked_ms,visible_ms,latency_ms,polls,errors,status",
		[]string{"1,1,x,1002000,1003000,1005000,3000,3,0,visible"})
	d.table("all/pages.csv", "started_ms,elapsed_ms,items,error", []string{"1010000,200,50,"})
	var store []string
	for _, a := range []reportAgent{agentA, agentB} {
		for seq := int64(1); seq <= 3; seq++ {
			store = append(store, storeRow(t, a, seq, 1_000_000+seq*500, 1_001_000+seq*500, 1))
		}
	}
	d.store(store)
	d.write("api-check.tsv", fmt.Sprintf("1\t%s\t3\t3\t0\n2\t%s\t3\t3\t0\n", agentA.id, agentB.id))
	// Cột: tên lần đổi, giờ gửi yêu cầu, giờ có phản hồi, chuỗi băm, số Agent server thấy đã áp, giờ nhận báo cáo cuối.
	d.write("changes.tsv", policyChanges)
	rows := []string{}
	for i, digest := range []string{"a1", "b2", "c3", "d4", "e5"} {
		saved := 1_060_100 + min(i, 3)*20_000
		rows = append(rows, fmt.Sprintf("1,gw-1:8443,%s,applied,true,%d", digest, saved+300), fmt.Sprintf("2,gw-2:8443,%s,applied,true,%d", digest, saved+900))
	}
	d.table("all/policies.csv", policyHeader, rows)
	for name, body := range files {
		d.write(name, body)
	}
	r, err := agentsim.LoadReport(d.dir)
	require.NoError(t, err)
	return r
}

const (
	policyHeader  = "agent,gateway,digest,result,reported,at_ms"
	policyChanges = "doi-1\t1060000\t1060100\ta1\t2\t1061000\n" +
		"doi-2\t1080000\t1080100\tb2\t2\t1081500\n" +
		"doi-3\t1100000\t1100100\tc3\t2\t1101000\n" +
		"sat-1\t1120000\t1120050\td4\t\t\n" +
		"sat-2\t1120060\t1120100\te5\t2\t1121100\n"
)

// Bài đổi policy (ticket 24 Phase 4, ngưỡng Q32): đủ ngưỡng của bài tải đều cộng bốn phép kiểm của policy.
func TestLoadReportPolicyPasses(t *testing.T) {
	r := policyReport(t, nil)
	for _, name := range []string{checkAckP95, checkAckP99, checkQuery, checkPage, checkNoLoss, checkAPI} {
		require.True(t, check(t, r, name).Pass, name)
	}
	require.Equal(t, "doi-1 1.0 s, doi-2 1.5 s, doi-3 1.0 s, sat-2 1.0 s", check(t, r, checkPolicyApplied).Value)
	require.Equal(t, "2/2 Agent", check(t, r, checkPolicyLast).Value)
	require.Equal(t, "100 ms so với 100 ms", check(t, r, checkPolicyAck).Value)
	require.Equal(t, "gw-1:8443 1, gw-2:8443 1", check(t, r, checkPolicyGateways).Value)
	require.True(t, r.Passed())
	require.Contains(t, r.Markdown, "danh sách loại trừ 500 mục; nội dung danh sách gửi mỗi Agent là 498000 byte")
	require.Contains(t, r.Markdown, "| doi-2 | 2 | 1.5 s | 400 ms | 1000 ms | 1000 ms | 100 ms |", "số đo từng mốc")
}

// Mỗi phép kiểm của policy không đạt được một mình. Không có ca này thì một phép kiểm luôn đạt cũng qua được
// bài trên.
func TestLoadReportPolicyFails(t *testing.T) {
	// slowAcks: Ack chậm gấp đôi trong 15 giây sau mỗi lần đổi.
	var slowAcks strings.Builder
	slowAcks.WriteString("agent,ack_ms,elapsed_us,first_seq,records\n")
	for at := 1_001_000; at < 1_160_000; at += 1000 {
		elapsed := 100_000
		if at >= 1_060_000 && (at-1_060_000)%20_000 < 15_000 && at < 1_135_000 {
			elapsed = 200_000
		}
		fmt.Fprintf(&slowAcks, "%d,%d,%d,1,1\n", 1+at/1000%2, at, elapsed)
	}
	agents := func(digestB string) string {
		return "index,hostname,agent_id,queue_epoch,generated,acked_seq,batches,sessions,retries,degraded,first_event_ms,last_event_ms,error,policy_digest\n" +
			fmt.Sprintf("1,LOAD-001,%s,%s,3,3,1,1,0,0,,,,e5\n2,LOAD-002,%s,%s,3,3,1,1,0,0,,,,%s\n", agentA.id, agentA.epoch, agentB.id, agentB.epoch, digestB)
	}
	for _, tt := range []struct {
		name  string
		files map[string]string
		check string
	}{
		{"một lần đổi quá 60 giây", map[string]string{"changes.tsv": strings.Replace(policyChanges, "1081500", "1140200", 1)}, checkPolicyApplied},
		{"một Agent không báo", map[string]string{"changes.tsv": strings.Replace(policyChanges, "c3\t2", "c3\t1", 1)}, checkPolicyApplied},
		{"không Agent nào báo", map[string]string{"changes.tsv": strings.Replace(policyChanges, "c3\t2\t1101000", "c3\t0\t", 1)}, checkPolicyApplied},
		{"mới đổi được hai lần", map[string]string{"changes.tsv": strings.Join(strings.SplitAfter(policyChanges, "\n")[1:], "")}, checkPolicyApplied},
		{"một Agent dừng ở bản giữa", map[string]string{"all/agents.csv": agents("d4")}, checkPolicyLast},
		{"một Agent chưa có bản nào", map[string]string{"all/agents.csv": agents("")}, checkPolicyLast},
		{"không có hai lần đổi sát nhau", map[string]string{"changes.tsv": strings.Join(strings.SplitAfter(policyChanges, "\n")[:3], "")}, checkPolicyLast},
		{"Ack chậm đi lúc đổi", map[string]string{"all/acks.csv": slowAcks.String()}, checkPolicyAck},
		{"mọi Agent vào một Gateway", map[string]string{"all/policies.csv": policyHeader + "\n1,gw-1:8443,e5,applied,true,1121000\n2,gw-1:8443,e5,applied,true,1121000\n"}, checkPolicyGateways},
		{"không có số đo nào", map[string]string{"changes.tsv": ""}, checkPolicyApplied},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := policyReport(t, tt.files)
			require.False(t, check(t, r, tt.check).Pass, "%+v", check(t, r, tt.check))
			require.False(t, r.Passed())
		})
	}
}
