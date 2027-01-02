package agentsim

// Phần báo cáo của bài thử tải "content" (ticket 16 Phase 6; ngưỡng Q35: bản 300 MB đổi 2 trong 100 tệp, Agent chỉ tải 2 tệp,
// 100 Agent lên bản mới trong 10 phút). Tiến trình tải ghi content.csv; scripts/lab-load.sh ghi content-rollout.tsv (số Máy đã
// nạp theo API của trang Gói cập nhật) và gateway-downloads.tsv (/metrics của Gateway).

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Tên bài content, đúng tên mà scripts/lab-load.sh ghi vào TEST của meta.env.
const testContent = "content"

// contentAllLimit: từ lúc bấm Phát hành tới lúc Agent cuối nạp xong (Q35).
const contentAllLimit = 10 * time.Minute

// Tên các phép kiểm của bài content, cũng là cột đầu của bảng kết quả.
const (
	checkNameContentSeeded = "Trước khi bấm, mọi Agent đang chạy bản cũ"
	checkNameContentAll    = "Mọi Agent nạp bản mới ≤ 10 phút từ lúc bấm Phát hành"
	checkNameContentServer = "Server thấy mọi Máy đang chạy bản mới ≤ 10 phút"
	checkNameContentFiles  = "Mỗi Agent chỉ tải đúng các tệp đã đổi"
)

// rolloutInput là số liệu thô riêng của bài content; bài khác để rỗng.
type rolloutInput struct {
	events []reportContent // content.csv.
	server []reportLoaded  // content-rollout.tsv, theo giờ hỏi.
}

// reportContent là một dòng content.csv.
type reportContent struct {
	agent, at, files, bytes int64  // Chỉ số Agent, giờ (mili giây Unix), số tệp phải tải và byte đã nhận của lượt.
	action, version         string // ContentAction và phiên bản.
	busy                    bool   // Lượt tải bị trả 503 kèm Retry-After.
	failure                 string // Lỗi của lượt tải hay lần nạp.
}

// reportLoaded là một lần hỏi trang Gói cập nhật.
type reportLoaded struct {
	at             int64  // Giờ hỏi, mili giây Unix.
	version        string // Phiên bản đang phát hành.
	loaded, failed int64  // Số Máy đã báo đang chạy bản đó, và số Máy báo không nạp được.
}

// readRollout đọc content.csv của mọi tiến trình, content-rollout.tsv và gateway-downloads.tsv trong dir vào in. Trả lỗi khi
// tệp sai khuôn.
func readRollout(dir string, in *loadReportInput) error {
	runs, err := filepath.Glob(filepath.Join(dir, "*", "content.csv"))
	if err != nil {
		return err
	}
	for _, path := range runs {
		if err := readTable(path, ',', 8, true, in.addContent); err != nil {
			return err
		}
	}
	if err := readTable(filepath.Join(dir, "content-rollout.tsv"), '\t', 4, false, in.addContentServer); err != nil {
		return err
	}
	return readTable(filepath.Join(dir, "gateway-downloads.tsv"), '\t', 4, false, in.addGatewayDownloads)
}

// addContent đọc một dòng content.csv: agent, at_ms, action, version, files, bytes, busy, error.
func (in *loadReportInput) addContent(f []string) error {
	v, err := ints(f[0], f[1], f[4], f[5])
	if err != nil {
		return err
	}
	in.rollout.events = append(in.rollout.events, reportContent{
		agent: v[0], at: v[1], files: v[2], bytes: v[3], action: f[2], version: f[3], busy: f[6] == "1", failure: f[7],
	})
	return nil
}

// addContentServer đọc một dòng content-rollout.tsv: giờ, phiên bản đang phát hành, số đã nạp, số lỗi. Lần hỏi không được để
// trống các cột số và bị bỏ qua.
func (in *loadReportInput) addContentServer(f []string) error {
	if f[2] == "" {
		return nil
	}
	v, err := ints(f[0], f[2], f[3])
	if err != nil {
		return err
	}
	in.rollout.server = append(in.rollout.server, reportLoaded{at: v[0], version: f[1], loaded: v[1], failed: v[2]})
	return nil
}

// analyzeRollout thêm các phép kiểm của bài content qua add và trả phần báo cáo riêng của nó.
//
// Tham số:
//   - in:  số liệu thô của cả bài; dùng meta, acks, rollout và download.gateway.
//   - w:   mốc của bài.
//   - add: ghi một phép kiểm vào kết quả.
func analyzeRollout(in loadReportInput, w loadWindow, add func(name, value string, pass bool)) string {
	number := func(key string) int64 {
		n, _ := strconv.ParseInt(in.meta[key], 10, 64) // Thiếu thì 0, và phép kiểm dùng nó không đạt.
		return n
	}
	want, given := number("AGENTS"), number("RELEASE_AT_MS")
	oldVersion, newVersion := in.meta["CONTENT_OLD_VERSION"], in.meta["CONTENT_VERSION"]
	wantFiles, wantBytes := number("CONTENT_CHANGED"), number("CONTENT_CHANGED")*number("CONTENT_FILE_BYTES")

	seeded, loaded := map[int64]int64{}, map[int64]int64{} // Agent → giờ bắt đầu chạy bản cũ, bản mới.
	files, bytes := map[int64]int64{}, map[int64]int64{}   // Agent → số tệp phải tải (lớn nhất), byte đã nhận (cộng).
	var busy, broken int
	var failure string
	for _, e := range in.rollout.events {
		switch {
		case e.action == string(ContentRunning) && e.version == oldVersion && e.at < given:
			seeded[e.agent] = e.at
		case e.action == string(ContentRunning) && e.version == newVersion:
			if _, again := loaded[e.agent]; !again {
				loaded[e.agent] = e.at
			}
		case e.action == string(ContentDownload) && e.version == newVersion:
			files[e.agent] = max(files[e.agent], e.files)
			bytes[e.agent] += e.bytes
			if e.busy {
				busy++
			} else if e.failure != "" {
				broken++
			}
		case e.action == string(ContentFailed):
			failure = cmp.Or(failure, e.failure)
		}
	}
	add(checkNameContentSeeded, fmt.Sprintf("%d/%d Agent", len(seeded), want), want > 0 && int64(len(seeded)) == want)

	var last, quietFrom int64
	var took []float64
	for _, at := range loaded {
		last = max(last, at)
		took = append(took, float64(at-given))
	}
	for _, at := range seeded {
		quietFrom = max(quietFrom, at)
	}
	all := want > 0 && int64(len(loaded)) == want
	value := fmt.Sprintf("%d/%d Agent", len(loaded), want)
	if last > 0 {
		value += fmt.Sprintf(", Agent cuối sau %s", fmtSec(float64(last-given)))
	}
	if failure != "" {
		value += "; lỗi đầu tiên: " + failure
	}
	add(checkNameContentAll, value, all && last-given <= contentAllLimit.Milliseconds())

	var seenAt, best int64
	for _, s := range in.rollout.server {
		if s.version != newVersion {
			continue
		}
		best = max(best, s.loaded)
		if seenAt == 0 && want > 0 && s.loaded >= want {
			seenAt = s.at
		}
	}
	server := fmt.Sprintf("cao nhất %d/%d Máy", best, want)
	if seenAt > 0 {
		server = fmt.Sprintf("%d/%d Máy sau %s", best, want, fmtSec(float64(seenAt-given)))
	}
	add(checkNameContentServer, server, seenAt > 0 && seenAt-given <= contentAllLimit.Milliseconds())

	var right, total int64
	lowFiles, highFiles, lowBytes, highBytes := int64(-1), int64(0), int64(-1), int64(0)
	for agent, n := range bytes {
		total += n
		if files[agent] == wantFiles && n == wantBytes {
			right++
		}
		if lowFiles < 0 || files[agent] < lowFiles {
			lowFiles = files[agent]
		}
		if lowBytes < 0 || n < lowBytes {
			lowBytes = n
		}
		highFiles, highBytes = max(highFiles, files[agent]), max(highBytes, n)
	}
	add(checkNameContentFiles, fmt.Sprintf("%d/%d Agent; mỗi Agent %d tới %d tệp, %d tới %d byte", right, want, max(lowFiles, 0), highFiles,
		max(lowBytes, 0), highBytes), want > 0 && right == want)

	limit := number("DOWNLOAD_LIMIT")
	var peak int64
	var atPeak int
	for _, s := range in.download.gateway {
		peak = max(peak, s.running)
		if limit > 0 && s.running == limit {
			atPeak++
		}
	}
	var final reportSlotCount
	slots, slotsOK := "không có số đo", false
	if n := len(in.download.gateway); n > 0 {
		final = in.download.gateway[n-1]
		slots = fmt.Sprintf("cao nhất %d/%d, cuối bài %d", peak, limit, final.running)
		// Lượt tải 6 MB xong trong chưa tới một nhịp lấy mẫu là chuyện thường, nên đỉnh 0 không phải lỗi.
		slotsOK = peak <= limit && final.running == 0
	}
	add(checkNameDownloadSlots, slots, slotsOK)

	// --- Ack ---
	// Nền tính từ lúc mọi Agent đã chạy bản cũ, để phần nạp bản cũ không lẫn vào số đem so.
	until := last
	if !all {
		until = w.end
	}
	var before, during, after ackSpan
	for _, a := range in.acks {
		switch {
		case a.at < max(w.start, quietFrom) || a.at > w.end:
		case a.at < given:
			before.add(a)
		case a.at <= until:
			during.add(a)
		default:
			after.add(a)
		}
	}

	var b strings.Builder
	b.WriteString("\n## Phát hành bộ nhận diện (06.20 mục 24, Q35)\n\n")
	fmt.Fprintf(&b, "Gói %s tệp × %s byte, đổi %d tệp (%s sang %s). Khoảng chờ ngẫu nhiên %s, trần %d lượt tải cùng lúc, đường ra của cổng agent bóp ở %s Mbit/s (0 là không bóp). Bấm Phát hành ở giây %.0f.\n\n",
		in.meta["CONTENT_FILES"], in.meta["CONTENT_FILE_BYTES"], wantFiles, oldVersion, newVersion, in.meta["CONTENT_JITTER"], limit,
		in.meta["DOWNLOAD_MBIT"], float64(given-w.start)/1000)
	b.WriteString("| Mỗi Agent | Số Agent | p50 | p95 | p99 | Lớn nhất |\n| --- | --- | --- | --- | --- | --- |\n")
	writeDist(&b, "Từ lúc bấm tới lúc nạp xong bản mới", newDist(took), fmtSec)
	b.WriteString("\n| Byte nội dung tải cho bản mới, mọi Agent | 503 mà Agent nhận | Lượt hỏng khác | Mẫu chạm trần | Gateway từ chối vì đầy (cả bài) | Gateway từ chối vì hết 5 phút |\n| --- | --- | --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| %d | %d | %d | %d/%d | %d | %d |\n", total, busy, broken, atPeak, len(in.download.gateway), final.full, final.turnOver)
	b.WriteString("\n| Ack từ lần gửi đầu | Số lô | p50 | p95 | p99 | Lớn nhất |\n| --- | --- | --- | --- | --- | --- |\n")
	writeDist(&b, "Tải đều, trước khi bấm", newDist(before.first), fmtMS)
	writeDist(&b, "Từ lúc bấm tới Agent cuối nạp xong", newDist(during.first), fmtMS)
	writeDist(&b, "Sau đó", newDist(after.first), fmtMS)
	fmt.Fprintf(&b, "\nLô phải gửi lại: trước khi bấm %s, lúc phát hành %s, sau đó %s.\n", before.resentShare(), during.resentShare(), after.resentShare())
	return b.String()
}
