package agentsim

// Phần riêng của bài thử tải "download" (ticket 11 Phase 6; ngưỡng Q35, 06.21 mục 11): tải đều một quãng làm nền, rồi
// cả nhóm được giao một gói và cùng tải trong lúc vẫn gửi sự kiện. Ack lúc tải gói so với nền của chính lượt đó, vì số
// tuyệt đối đổi theo máy và theo việc khác đang chạy trên máy. Tiến trình tải ghi downloads.csv (LoadConfig.Download);
// scripts/lab-load.sh ghi gateway-downloads.tsv từ /metrics của Gateway.

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Tên bài download, đúng tên mà scripts/lab-load.sh ghi vào TEST của meta.env.
const testDownload = "download"

const (
	// downloadAllLimit: từ lúc cả nhóm được giao gói tới lúc Agent cuối cùng tải xong (Q35).
	downloadAllLimit = 10 * time.Minute
	// downloadAckRatio: Ack p95 lúc cả nhóm tải được cao hơn nền tới mức này (Q35).
	downloadAckRatio = 1.2
)

// Tên các phép kiểm của bài download, cũng là cột đầu của bảng kết quả.
const (
	checkNameDownloadAll   = "Mọi Agent tải xong gói ≤ 10 phút"
	checkNameDownloadAck   = "Ack p95 lúc cả nhóm tải ≤ 1,2 lần lúc tải đều"
	checkNameDownloadSlots = "Gateway không cho quá trần, tải xong thì trả hết chỗ"
)

// downloadInput là số liệu thô riêng của bài download; bài khác để rỗng.
type downloadInput struct {
	agents  []reportDownload  // downloads.csv: mỗi Agent một dòng.
	gateway []reportSlotCount // gateway-downloads.tsv, theo giờ lấy mẫu.
}

// reportDownload là một dòng downloads.csv, lần tải của một Agent.
type reportDownload struct {
	started, finished int64 // Yêu cầu đầu tiên và lúc đủ gói, mili giây Unix; 0 khi chưa tới.
	bytes             int64 // Byte nội dung nhận qua mạng.
	attempts          int64 // Số lượt đã thử.
	busy, busyWait    int64 // Số lần nhận 503 và tổng mili giây đã chờ theo Retry-After.
	broken            int64 // Số lượt hỏng vì lý do khác.
	failure           string
}

// reportSlotCount là một mẫu số đo tải gói của Gateway.
type reportSlotCount struct {
	at       int64 // Giờ lấy mẫu, mili giây Unix.
	running  int64 // edr_agent_gateway_downloads_running.
	full     int64 // edr_agent_gateway_downloads_rejected_total{reason="full"}.
	turnOver int64 // Như trên, reason="turn_over".
}

// addDownload đọc một dòng downloads.csv: agent, started_ms, finished_ms, bytes, attempts, busy, busy_wait_ms, broken,
// error. Trả lỗi khi cột số không phải số nguyên; hai cột giờ được để rỗng.
func (in *loadReportInput) addDownload(f []string) error {
	v, err := ints(cmp.Or(f[1], "0"), cmp.Or(f[2], "0"), f[3], f[4], f[5], f[6], f[7])
	if err != nil {
		return err
	}
	in.download.agents = append(in.download.agents, reportDownload{
		started: v[0], finished: v[1], bytes: v[2], attempts: v[3], busy: v[4], busyWait: v[5], broken: v[6], failure: f[8],
	})
	return nil
}

// addGatewayDownloads đọc một dòng gateway-downloads.tsv: giờ, đang chạy, từ chối vì đầy, từ chối vì hết lượt. Lần hỏi
// không được để trống các cột số và bị bỏ qua. Trả lỗi khi cột có chữ mà không phải số nguyên.
func (in *loadReportInput) addGatewayDownloads(f []string) error {
	if f[1] == "" {
		return nil
	}
	v, err := ints(f...)
	if err != nil {
		return err
	}
	in.download.gateway = append(in.download.gateway, reportSlotCount{at: v[0], running: v[1], full: v[2], turnOver: v[3]})
	return nil
}

// ackSpan gom Ack của một quãng trong bài: tải đều, cả nhóm tải, hay sau đó.
type ackSpan struct {
	first  []float64 // Mili giây từ lần gửi đầu của lô tới Ack; phép kiểm dùng số này (kế hoạch Q33).
	last   []float64 // Mili giây từ lần gửi được nhận tới Ack, không gồm thời gian chờ để gửi lại.
	resent int       // Số lô phải gửi hơn một lần, thường vì Gateway đang xử lý đủ 64 lô và trả RETRY_LATER.
}

// add ghi thêm một Ack vào quãng.
func (s *ackSpan) add(a reportAck) {
	s.first = append(s.first, float64(a.first)/float64(time.Millisecond))
	s.last = append(s.last, float64(a.elapsed)/float64(time.Millisecond))
	if a.first > a.elapsed { // Hai số chỉ khác nhau khi lô đã gửi lại.
		s.resent++
	}
}

// resentShare trả tỉ lệ lô phải gửi lại của quãng, dạng "11.4%"; "-" khi quãng không có Ack nào.
func (s *ackSpan) resentShare() string {
	if len(s.first) == 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(s.resent)/float64(len(s.first)))
}

// analyzeDownload thêm ba phép kiểm của bài download qua add và trả phần báo cáo riêng của nó.
//
// Tham số:
//   - in:  số liệu thô của cả bài; dùng meta, acks và download.
//   - w:   mốc của bài.
//   - add: ghi một phép kiểm vào kết quả.
func analyzeDownload(in loadReportInput, w loadWindow, add func(name, value string, pass bool)) string {
	want, _ := strconv.Atoi(in.meta["AGENTS"]) // Thiếu thì 0, và phép kiểm đầu không đạt.
	limit, _ := strconv.ParseInt(in.meta["DOWNLOAD_LIMIT"], 10, 64)
	given, _ := strconv.ParseInt(in.meta["DOWNLOAD_AT_MS"], 10, 64) // Lúc cả nhóm được giao gói.

	// --- Tải xong ---
	var (
		done, busy, broken, bytes, last int64
		took, waited                    []float64
		failure                         string
	)
	for _, d := range in.download.agents {
		busy, broken, bytes = busy+d.busy, broken+d.broken, bytes+d.bytes
		waited = append(waited, float64(d.busyWait))
		failure = cmp.Or(failure, d.failure)
		if d.finished > 0 {
			done++
			last = max(last, d.finished)
			took = append(took, float64(d.finished-d.started))
		}
	}
	all := want > 0 && done == int64(want)
	value := fmt.Sprintf("%d/%d Agent", done, want)
	if last > 0 {
		value += fmt.Sprintf(", Agent cuối sau %s", fmtSec(float64(last-given)))
	}
	if failure != "" {
		value += "; lỗi đầu tiên: " + failure
	}
	add(checkNameDownloadAll, value, all && last-given <= downloadAllLimit.Milliseconds())

	// --- Ack ---
	// Chưa xong hết thì lúc tải kéo tới hết bài: bỏ phần đuôi đi sẽ giấu đúng quãng tệ nhất.
	until := last
	if !all {
		until = w.end
	}
	var before, during, after ackSpan
	for _, a := range in.acks {
		switch {
		case a.at < w.start || a.at > w.end:
		case a.at < given:
			before.add(a)
		case a.at <= until:
			during.add(a)
		default:
			after.add(a)
		}
	}
	quiet, busyAck := newDist(before.first), newDist(during.first)
	if len(quiet) > 0 && len(busyAck) > 0 {
		ratio := busyAck.p(0.95) / quiet.p(0.95)
		add(checkNameDownloadAck, fmt.Sprintf("%.2f lần: %s so với %s", ratio, fmtMS(busyAck.p(0.95)), fmtMS(quiet.p(0.95))), ratio <= downloadAckRatio)
	} else {
		add(checkNameDownloadAck, "không có số đo", false)
	}

	// --- Chỗ của Gateway ---
	var peak, atPeak int64
	for _, s := range in.download.gateway {
		peak = max(peak, s.running)
		if limit > 0 && s.running == limit {
			atPeak++
		}
	}
	slots, slotsOK := "không có số đo", false
	var final reportSlotCount
	if n := len(in.download.gateway); n > 0 {
		final = in.download.gateway[n-1]
		slots = fmt.Sprintf("cao nhất %d/%d, cuối bài %d", peak, limit, final.running)
		slotsOK = peak > 0 && peak <= limit && final.running == 0
	}
	add(checkNameDownloadSlots, slots, slotsOK)

	// --- Phần báo cáo ---
	var b strings.Builder
	b.WriteString("\n## Cả nhóm cùng tải gói (06.21 mục 11)\n\n")
	rate := "không bóp đường ra của Gateway"
	if mbit := in.meta["DOWNLOAD_MBIT"]; mbit != "" && mbit != "0" {
		rate = fmt.Sprintf("đường ra của cổng agent bóp ở %s Mbit/s", mbit)
	}
	fmt.Fprintf(&b, "Gói %s byte, trần %d lượt cùng lúc, %s. Cả nhóm được giao gói ở giây %.0f; mỗi Agent chờ ngẫu nhiên tới %s giây rồi tải.\n\n",
		in.meta["DOWNLOAD_BYTES"], limit, rate, float64(given-w.start)/1000, in.meta["DOWNLOAD_SPREAD_SECONDS"])
	b.WriteString("| Ack từ lần gửi đầu | Số lô | p50 | p95 | p99 | Lớn nhất |\n| --- | --- | --- | --- | --- | --- |\n")
	writeDist(&b, "Tải đều, trước khi giao gói", quiet, fmtMS)
	writeDist(&b, "Từ lúc giao gói tới Agent cuối tải xong", busyAck, fmtMS)
	writeDist(&b, "Sau khi mọi Agent tải xong", newDist(after.first), fmtMS)
	b.WriteString("\n| Ack của lần gửi được nhận | Số lô | p50 | p95 | p99 | Lớn nhất |\n| --- | --- | --- | --- | --- | --- |\n")
	writeDist(&b, "Tải đều", newDist(before.last), fmtMS)
	writeDist(&b, "Cả nhóm tải", newDist(during.last), fmtMS)
	writeDist(&b, "Sau đó", newDist(after.last), fmtMS)
	fmt.Fprintf(&b, "\nLô phải gửi lại: tải đều %s, cả nhóm tải %s, sau đó %s. Quá 5%% thì p95 của bảng trên là một giây chờ gửi lại chứ không phải tốc độ của Gateway; khi đó phần chậm do tải gói chỉ thấy được ở bảng dưới.\n",
		before.resentShare(), during.resentShare(), after.resentShare())
	b.WriteString("\n| Mỗi Agent | Số Agent | p50 | p95 | p99 | Lớn nhất |\n| --- | --- | --- | --- | --- | --- |\n")
	writeDist(&b, "Từ yêu cầu đầu tiên tới lúc đủ gói", newDist(took), fmtSec)
	writeDist(&b, "Trong đó chờ Retry-After", newDist(waited), fmtSec)
	b.WriteString("\n| Byte đã nhận | Tốc độ chung | 503 mà Agent nhận | Lượt đứt | Mẫu chạm trần | Gateway từ chối vì đầy | Gateway từ chối vì hết 5 phút |\n| --- | --- | --- | --- | --- | --- | --- |\n")
	speed := "-"
	if last > given {
		// Byte trên mili giây, đổi sang Mbit trên giây; tính từ lúc giao gói nên gồm cả lúc mới có vài Agent tải.
		speed = fmt.Sprintf("%.0f Mbit/s", float64(bytes)*8/float64(last-given)/1000)
	}
	fmt.Fprintf(&b, "| %s | %s | %d | %d | %d/%d | %d | %d |\n", fmtBytes(float64(bytes)), speed, busy, broken, atPeak, len(in.download.gateway), final.full, final.turnOver)
	return b.String()
}
