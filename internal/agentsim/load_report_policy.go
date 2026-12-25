package agentsim

// Phần riêng của bài thử tải "policy" (ticket 24 Phase 4; ngưỡng Q32, LLD 9.3 mục 29): tải đều như bài steady
// qua hai Agent Gateway, trong khi policy của nhóm gốc đổi ba lần cách nhau rồi hai lần sát nhau. Mỗi lần đổi
// cả lịch quét và danh sách loại trừ dài (LLD 9.4 việc mở 4); chuỗi băm trong hai tệp dưới đây là của danh sách.
// scripts/lab-load.sh ghi changes.tsv; mỗi tiến trình tải ghi policies.csv (LoadConfig.Policy) và cột
// policy_digest của agents.csv.

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Tên bài policy, đúng tên mà scripts/lab-load.sh ghi vào TEST của meta.env.
const testPolicy = "policy"

const (
	// policyApplyLimit: từ lúc bấm Lưu tới lúc server nhận báo cáo đã áp của Agent cuối cùng (Q32).
	policyApplyLimit = 60 * time.Second
	// policySpacedChanges: số lần đổi cách nhau phải đạt ngưỡng liên tiếp (ticket 24).
	policySpacedChanges = 3
	// policyAckWindow: Ack nhận trong khoảng này sau mỗi lần đổi được tính là "lúc đổi policy". Dài hơn nhiều so
	// với thời gian áp thật (vài giây) để gồm cả lúc 100 Agent cùng báo cáo.
	policyAckWindow = 15 * time.Second
	// policyAckRatio, policyAckSlack: Ack p95 lúc đổi được cao hơn lúc không đổi tới mức lớn hơn trong hai mức
	// này. Hai lần đo của cùng một hệ thống không bao giờ bằng nhau tuyệt đối; không có biên thì bài đỏ ngẫu nhiên.
	policyAckRatio = 1.2
	policyAckSlack = 50 * time.Millisecond
)

// Tên các phép kiểm của policy, cũng là cột đầu của bảng kết quả.
const (
	checkNamePolicyApplied  = "Đổi policy nhóm gốc: mọi Agent báo đã áp ≤ 60 s"
	checkNamePolicyLast     = "Đổi hai lần sát nhau: mọi Agent dừng ở bản cuối"
	checkNamePolicyAck      = "Ack p95 lúc đổi policy không xấu hơn lúc không đổi"
	checkNamePolicyGateways = "Agent chia qua hai Gateway"
)

// policyInput là số liệu thô riêng của bài policy; bài khác để rỗng.
type policyInput struct {
	changes []reportChange      // changes.tsv theo thứ tự đổi.
	applied []reportPolicyApply // policies.csv của mọi tiến trình tải.
}

// reportChange là một dòng changes.tsv: một lần Administrator lưu policy của nhóm gốc.
type reportChange struct {
	name        string // doi-N là lần đổi cách nhau; sat-1, sat-2 là hai lần sát nhau.
	sent, saved int64  // Giờ gửi yêu cầu lưu và giờ có phản hồi, mili giây Unix.
	digest      string // Policy đích sau lần lưu, hex.
	agents      int    // Số Agent server thấy đang dùng đúng bản này; -1 khi script không chờ (sat-1).
	lastReport  int64  // Giờ PostgreSQL nhận báo cáo cuối cùng của các Agent đó; 0 khi không có.
}

// waited cho biết script đã chờ Agent áp bản này. sat-1 bị thay ngay nên không chờ.
func (c reportChange) waited() bool { return c.agents >= 0 }

// elapsed là thời gian từ lúc bấm Lưu tới báo cáo cuối, mili giây. Hai giờ do hai tiến trình ghi nhưng cùng
// máy Docker, dùng chung đồng hồ nhân nên trừ thẳng được.
func (c reportChange) elapsed() int64 { return c.lastReport - c.sent }

// reportPolicyApply là một dòng policies.csv: một Agent xử lý xong một PolicyUpdate.
type reportPolicyApply struct {
	agent    int    // Số thứ tự Agent.
	gateway  string // Địa chỉ Gateway mà Agent nối vào.
	digest   string // Chuỗi băm server gửi, hex.
	reported bool   // Agent đang dùng bản này và báo cáo đã gửi.
	at       int64  // Giờ gửi báo cáo, mili giây Unix.
}

// readPolicyChanges đọc changes.tsv trong dir. Tệp thiếu thì trả rỗng và các phép kiểm sẽ không đạt. Trả lỗi khi
// một dòng sai định dạng.
func readPolicyChanges(dir string) ([]reportChange, error) {
	var out []reportChange
	err := readTable(filepath.Join(dir, "changes.tsv"), '\t', 6, false, func(f []string) error {
		times, err := ints(f[1], f[2], f[5])
		if err != nil {
			return err
		}
		c := reportChange{name: f[0], sent: times[0], saved: times[1], digest: f[3], agents: -1, lastReport: times[2]}
		if f[4] != "" {
			if c.agents, err = strconv.Atoi(f[4]); err != nil {
				return err
			}
		}
		out = append(out, c)
		return nil
	})
	return out, err
}

// addPolicyApply đọc một dòng policies.csv: agent, gateway, digest, result, reported, at_ms. Trả lỗi khi cột số
// không phải số nguyên.
func (in *loadReportInput) addPolicyApply(f []string) error {
	values, err := ints(f[0], f[5])
	if err != nil {
		return err
	}
	in.policy.applied = append(in.policy.applied, reportPolicyApply{
		agent: int(values[0]), gateway: f[1], digest: f[2], at: values[1],
		reported: f[3] != policyFailed && f[4] == "true",
	})
	return nil
}

// analyzePolicy thêm bốn phép kiểm của việc đổi policy qua add và trả phần báo cáo riêng của bài policy.
//
// Tham số:
//   - in:  số liệu thô của cả bài; dùng meta, agents, acks và policy.
//   - w:   mốc của bài.
//   - add: ghi một phép kiểm vào kết quả.
func analyzePolicy(in loadReportInput, w loadWindow, add func(name, value string, pass bool)) string {
	p := in.policy
	want, err := strconv.Atoi(in.meta["AGENTS"])
	known := err == nil && want > 0 // Không biết phải có bao nhiêu Agent thì không phép đếm nào đạt.

	// --- Thời gian tới Agent cuối ---
	var (
		values []string
		spaced int
	)
	onTime := known
	for _, c := range p.changes {
		if !c.waited() {
			continue
		}
		if strings.HasPrefix(c.name, "doi-") {
			spaced++
		}
		text := fmt.Sprintf("%s %s", c.name, fmtSec(float64(c.elapsed())))
		if c.agents != want || c.lastReport == 0 {
			text, onTime = fmt.Sprintf("%s chỉ %d/%d Agent", c.name, c.agents, want), false
		}
		onTime = onTime && c.elapsed() <= policyApplyLimit.Milliseconds()
		values = append(values, text)
	}
	add(checkNamePolicyApplied, cmp.Or(strings.Join(values, ", "), "không có số đo"), onTime && spaced >= policySpacedChanges)

	// --- Hai lần sát nhau ---
	// Đọc từ đĩa của Agent lúc hết bài, không từ báo cáo: báo cáo cuối có thể đúng mà Agent còn áp thêm bản cũ.
	last, settled := "", 0
	if n := len(p.changes); n >= 2 && !p.changes[n-2].waited() {
		last = p.changes[n-1].digest
	}
	for _, a := range in.agents {
		if last != "" && a.res.PolicyDigest == last {
			settled++
		}
	}
	add(checkNamePolicyLast, fmt.Sprintf("%d/%d Agent", settled, want), known && settled == want)

	// --- Ack ---
	quiet, during := ackAroundChanges(in.acks, p.changes, w)
	limit := max(quiet.p(0.95)*policyAckRatio, quiet.p(0.95)+float64(policyAckSlack.Milliseconds()))
	add(checkNamePolicyAck, fmt.Sprintf("%s so với %s", fmtMS(during.p(0.95)), fmtMS(quiet.p(0.95))),
		len(quiet) > 0 && len(during) > 0 && during.p(0.95) <= limit)

	// --- Gateway ---
	gateways := map[string]map[int]bool{} // Địa chỉ → các Agent nối vào.
	for _, a := range p.applied {
		if gateways[a.gateway] == nil {
			gateways[a.gateway] = map[int]bool{}
		}
		gateways[a.gateway][a.agent] = true
	}
	var split []string
	for _, name := range slices.Sorted(maps.Keys(gateways)) {
		split = append(split, fmt.Sprintf("%s %d", name, len(gateways[name])))
	}
	add(checkNamePolicyGateways, cmp.Or(strings.Join(split, ", "), "không có số đo"), len(gateways) >= 2)

	// --- Phần báo cáo ---
	var b strings.Builder
	b.WriteString("\n## Đổi policy nhóm gốc (LLD 9.3 mục 29)\n\n")
	if entries := in.meta["POLICY_ENTRIES"]; entries != "" {
		fmt.Fprintf(&b, "Mỗi lần đổi lịch quét và cả danh sách loại trừ %s mục; nội dung danh sách gửi mỗi Agent là %s byte. ", entries, cmp.Or(in.meta["POLICY_BYTES"], "?"))
	}
	b.WriteString("Thời gian tính từ lúc gửi yêu cầu lưu. \"Tới báo cáo cuối\" là giờ PostgreSQL nhận báo cáo đã áp của Agent cuối cùng; " +
		"ba cột phân vị là giờ từng Agent gửi báo cáo của nó.\n\n")
	b.WriteString("| Lần đổi | Agent đã áp | Tới báo cáo cuối | p50 | p95 | Lớn nhất | Lưu xong sau |\n| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, c := range p.changes {
		var waits []float64
		for _, a := range p.applied {
			if a.reported && a.digest == c.digest {
				waits = append(waits, float64(a.at-c.sent))
			}
		}
		d := newDist(waits)
		agents, elapsed := "không chờ", "-"
		if c.waited() {
			agents = strconv.Itoa(c.agents)
		}
		if c.lastReport > 0 {
			elapsed = fmtSec(float64(c.elapsed()))
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s |\n", c.name, agents, elapsed,
			fmtMS(d.p(0.5)), fmtMS(d.p(0.95)), fmtMS(d.p(1)), fmtMS(float64(c.saved-c.sent)))
	}
	b.WriteString("\n| Ack từ lần gửi đầu | Số lô | p50 | p95 | p99 | Lớn nhất |\n| --- | --- | --- | --- | --- | --- |\n")
	writeDist(&b, "Trước lần đổi đầu tiên", quiet, fmtMS)
	writeDist(&b, fmt.Sprintf("Trong %.0f giây sau mỗi lần đổi", policyAckWindow.Seconds()), during, fmtMS)
	fmt.Fprintf(&b, "\nĐạt khi p95 lúc đổi không vượt mức lớn hơn trong hai mức: %.1f lần lúc không đổi, hoặc cao hơn %s.\n",
		policyAckRatio, fmtMS(float64(policyAckSlack.Milliseconds())))
	return b.String()
}

// ackAroundChanges tách thời gian Ack (từ lần gửi đầu của lô, mili giây) thành hai nhóm theo giờ nhận Ack: từ lúc
// bắt đầu phát tới lần đổi đầu tiên, và trong policyAckWindow sau mỗi lần đổi.
func ackAroundChanges(acks []reportAck, changes []reportChange, w loadWindow) (quiet, during dist) {
	if len(changes) == 0 {
		return nil, nil
	}
	var before, after []float64
	for _, a := range acks {
		if a.at < w.start || a.at > w.end {
			continue
		}
		ms := float64(a.first) / float64(time.Millisecond)
		if a.at < changes[0].sent {
			before = append(before, ms)
			continue
		}
		if slices.ContainsFunc(changes, func(c reportChange) bool {
			return a.at >= c.sent && a.at < c.sent+policyAckWindow.Milliseconds()
		}) {
			after = append(after, ms)
		}
	}
	return newDist(before), newDist(after)
}
