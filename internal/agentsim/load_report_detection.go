package agentsim

// Phần riêng của bài thử tải "detection" (ticket 20 Phase 3; LLD 06.16 mục 13, ca 5):
// tải đều như bài steady trong khi Detection engine chạy 50 luật lọc và 10 luật đếm.
// scripts/lab-load.sh ghi thêm ba tệp vào thư mục kết quả:
//
//	lag.tsv                giờ lấy mẫu, độ trễ của luật chậm nhất, độ trễ mốc đọc an toàn,
//	                       số bản tin chờ gửi, tuổi bản tin chờ lâu nhất (cổng /metrics)
//	matches.tsv            event_id và giờ ghi kết quả khớp của các luật tức thời
//	detection-metrics.txt  toàn bộ /metrics của Detection engine cuối bài
//
// và các khoá RULES_*, GAPS trong meta.env.

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

// Tên bài detection, đúng tên mà scripts/lab-load.sh ghi vào TEST của meta.env.
const testDetection = "detection"

// Ngưỡng của bài detection.
const (
	// scanLagLimit: luật chậm nhất trễ lịch dưới mức này suốt bài (ticket 20; 06.16
	// mục 13, ca 5). Đo bằng edr_detection_scan_lag_seconds.
	scanLagLimit = 10 * time.Second
	// lagSampleGapLimit: quãng dài nhất được phép không có số đo độ trễ. Bộ lấy mẫu
	// hỏi mỗi 2 giây; kho hay PostgreSQL không trả lời thì số đo vắng mặt, và một
	// quãng dài như vậy có thể giấu chính lúc luật trễ.
	lagSampleGapLimit = 30 * time.Second
	// storeMatchP95Limit: từ lúc sự kiện vào kho tới lúc luật tức thời ghi kết quả
	// khớp và bản tin cảnh báo (06.16 mục 12, "Độ trễ dự kiến").
	storeMatchP95Limit = 3 * time.Second
)

// Tên các phép kiểm của phát hiện, cũng là cột đầu của bảng kết quả.
const (
	checkNameScanLag    = "Luật chậm nhất trễ < 10 s"
	checkNameRulesLive  = "Đủ số luật đang chạy"
	checkNameNoGaps     = "Không khoảng trống phát hiện, không luật lỗi"
	checkNameStoreMatch = "Luật tức thời: vào kho tới ghi khớp p95 ≤ 3 s"
)

// Tên số đo của Detection engine mà báo cáo đọc (06.16 mục 12).
const (
	metricMatches  = "edr_detection_matches_total"         // Có mặt từ lúc tiến trình khởi động, kể cả khi bằng 0.
	metricFailures = "edr_detection_rule_failures_total"   // Chỉ có mặt sau lượt lỗi đầu tiên.
	metricScanTime = "edr_detection_scan_duration_seconds" // Histogram theo làn.
	metricCompact  = "edr_detection_compact_reads_total"   // Chỉ có mặt sau lần đọc gọn đầu tiên.
)

// reportLag là một dòng lag.tsv. Số đo vắng mặt lúc lấy mẫu là NaN.
type reportLag struct {
	at      int64   // Giờ lấy mẫu, mili giây Unix.
	scan    float64 // edr_detection_scan_lag_seconds, giây.
	horizon float64 // edr_detection_horizon_lag_seconds, giây.
	waiting float64 // edr_detection_outbox_waiting.
	oldest  float64 // edr_detection_outbox_oldest_seconds, giây.
}

// reportMatch là một dòng matches.tsv: một sự kiện được một luật tức thời ghi khớp.
type reportMatch struct {
	eventID string // event_id dạng hex, khoá để tìm giờ vào kho trong store.tsv.
	at      int64  // matched_at của sổ khớp (đồng hồ PostgreSQL), mili giây Unix.
}

// detectionInput là số liệu thô riêng của bài detection; bài khác để rỗng.
type detectionInput struct {
	lag     []reportLag                  // lag.tsv theo thứ tự lấy mẫu.
	matches []reportMatch                // matches.tsv.
	metrics map[string]*dto.MetricFamily // detection-metrics.txt; nil khi không có.
}

// readDetection đọc ba tệp của bài detection trong dir. Tệp thiếu thì trường tương
// ứng rỗng và phép kiểm cần nó sẽ không đạt. Trả lỗi khi một tệp sai định dạng.
func readDetection(dir string) (detectionInput, error) {
	var in detectionInput
	// number đổi một ô của lag.tsv; ô trống là số đo vắng mặt.
	number := func(text string) (float64, error) {
		if text == "" {
			return math.NaN(), nil
		}
		return strconv.ParseFloat(text, 64)
	}
	err := readTable(filepath.Join(dir, "lag.tsv"), '\t', 5, false, func(f []string) error {
		at, err := strconv.ParseInt(f[0], 10, 64)
		if err != nil {
			return err
		}
		var values [4]float64
		for i := range values {
			if values[i], err = number(f[i+1]); err != nil {
				return err
			}
		}
		in.lag = append(in.lag, reportLag{at: at, scan: values[0], horizon: values[1], waiting: values[2], oldest: values[3]})
		return nil
	})
	if err != nil {
		return in, err
	}
	err = readTable(filepath.Join(dir, "matches.tsv"), '\t', 2, false, func(f []string) error {
		at, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			return err
		}
		in.matches = append(in.matches, reportMatch{eventID: f[0], at: at})
		return nil
	})
	if err != nil {
		return in, err
	}
	body, err := os.ReadFile(filepath.Join(dir, "detection-metrics.txt")) // #nosec G304 -- thư mục kết quả do người chạy chọn
	if errors.Is(err, fs.ErrNotExist) {
		return in, nil
	}
	if err != nil {
		return in, err
	}
	// Tên số đo của Prometheus trong repo đều theo khuôn cũ (chữ, số, gạch dưới).
	parser := expfmt.NewTextParser(model.LegacyValidation)
	if in.metrics, err = parser.TextToMetricFamilies(bytes.NewReader(body)); err != nil {
		return in, fmt.Errorf("đọc detection-metrics.txt: %w", err)
	}
	return in, nil
}

// analyzeDetection thêm bốn phép kiểm của phát hiện qua add và trả phần báo cáo
// riêng của bài detection.
//
// Tham số:
//   - in:  số liệu thô của cả bài; dùng meta, store và detection.
//   - w:   mốc của bài; chỉ số đo lấy trong lúc phát mới tính.
//   - add: ghi một phép kiểm vào kết quả.
func analyzeDetection(in loadReportInput, w loadWindow, add func(name, value string, pass bool)) string {
	d := in.detection

	// --- Độ trễ của luật ---
	var scan []float64 // Mili giây, để dùng chung cách tính phân vị của báo cáo.
	var horizonMax, waitingMax, oldestMax float64
	last, widest := w.start, int64(0) // Quãng dài nhất không có số đo, tính cả đầu và cuối bài.
	for _, s := range d.lag {
		if s.at < w.start || s.at > w.end {
			continue
		}
		// max của Go trả NaN khi một bên là NaN, nên chỉ so số đo có mặt.
		if !math.IsNaN(s.horizon) {
			horizonMax = max(horizonMax, s.horizon)
		}
		if !math.IsNaN(s.waiting) {
			waitingMax = max(waitingMax, s.waiting)
		}
		if !math.IsNaN(s.oldest) {
			oldestMax = max(oldestMax, s.oldest)
		}
		if math.IsNaN(s.scan) {
			continue
		}
		scan = append(scan, s.scan*1000)
		widest = max(widest, s.at-last)
		last = s.at
	}
	widest = max(widest, w.end-last)
	lags := newDist(scan)
	if len(lags) == 0 {
		add(checkNameScanLag, "không có số đo", false)
	} else {
		worst := lags.p(1)
		// Hai số lẻ: 9,97 giây làm tròn một số lẻ thành "10.0 s", đọc như đã vi phạm ngưỡng.
		add(checkNameScanLag,
			fmt.Sprintf("%.2f s (%d mẫu, quãng thiếu số lâu nhất %s)", worst/1000, len(lags), fmtSec(float64(widest))),
			worst < float64(scanLagLimit.Milliseconds()) && widest <= lagSampleGapLimit.Milliseconds())
	}

	// --- Số luật thật sự chạy ---
	// meta đọc một số nguyên của meta.env; ok = false khi thiếu hay sai.
	meta := func(key string) (n int, ok bool) {
		n, err := strconv.Atoi(in.meta[key])
		return n, err == nil
	}
	wantFilter, okWF := meta("RULES_FILTER")
	wantCount, okWC := meta("RULES_COUNT")
	liveFilter, okLF := meta("RULES_FILTER_RUNNING")
	liveCount, okLC := meta("RULES_COUNT_RUNNING")
	add(checkNameRulesLive, fmt.Sprintf("%d luật lọc, %d luật đếm", liveFilter, liveCount),
		okWF && okWC && okLF && okLC && liveFilter >= wantFilter && liveCount >= wantCount)

	// --- Khoảng trống và luật lỗi ---
	// Khoảng trống đếm trong database: số đo edr_detection_gaps bỏ đoạn đã quét xong và
	// vắng mặt khi không có đoạn nào, nên không phân biệt được "không có" với "không đo".
	gaps, okGaps := meta("GAPS")
	if _, ok := d.metrics[metricMatches]; !ok || !okGaps {
		add(checkNameNoGaps, "không có số đo cuối bài", false)
	} else {
		failures := sumCounter(d.metrics[metricFailures])
		add(checkNameNoGaps, fmt.Sprintf("%d khoảng trống, %.0f lượt lỗi", gaps, failures), gaps == 0 && failures == 0)
	}

	// --- Vào kho tới ghi khớp ---
	ingest := make(map[string]int64, len(in.store))
	for _, s := range in.store {
		ingest[s.eventID] = s.ingest
	}
	waits := make([]float64, 0, len(d.matches))
	for _, m := range d.matches {
		at, ok := ingest[m.eventID]
		if !ok {
			waits = append(waits, math.Inf(1)) // Khớp một sự kiện không có trong kho: tính là chậm vô hạn, không bỏ ra.
			continue
		}
		waits = append(waits, float64(m.at-at))
	}
	match := newDist(waits)
	if len(match) == 0 {
		add(checkNameStoreMatch, "không có kết quả khớp", false)
	} else {
		add(checkNameStoreMatch, fmt.Sprintf("%s (%d kết quả)", fmtSec(match.p(0.95)), len(match)),
			match.p(0.95) <= float64(storeMatchP95Limit.Milliseconds()))
	}

	// --- Phần báo cáo ---
	var b strings.Builder
	fmt.Fprintf(&b, "\n## Phát hiện (06.16 mục 13, ca 5)\n\nYêu cầu %d luật lọc và %d luật đếm do bài tạo; đang chạy %d và %d (gồm luật đi kèm server).\n",
		wantFilter, wantCount, liveFilter, liveCount)
	b.WriteString("\n| Số đo lấy trong lúc phát | p50 | p95 | p99 | Lớn nhất |\n| --- | --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| Độ trễ lịch của luật chậm nhất | %s | %s | %s | %s |\n", fmtSec(lags.p(0.5)), fmtSec(lags.p(0.95)), fmtSec(lags.p(0.99)), fmtSec(lags.p(1)))
	fmt.Fprintf(&b, "| Vào kho tới ghi khớp (luật tức thời) | %s | %s | %s | %s |\n", fmtSec(match.p(0.5)), fmtSec(match.p(0.95)), fmtSec(match.p(0.99)), fmtSec(match.p(1)))
	fmt.Fprintf(&b, "\nLớn nhất trong lúc phát: mốc đọc an toàn chậm %.1f s; %.0f bản tin chờ gửi, bản lâu nhất %.1f s.\n", horizonMax, waitingMax, oldestMax)
	b.WriteString("\n| Làn | Số lát | Thời gian kho đọc một lát, p95 (cận trên khoang) | Số lần đọc gọn |\n| --- | --- | --- | --- |\n")
	compact := countersByLabel(d.metrics[metricCompact], "type")
	for _, row := range laneDurations(d.metrics[metricScanTime]) {
		fmt.Fprintf(&b, "| %s | %d | %s | %.0f |\n", row.lane, row.count, row.p95, compact[row.lane])
	}
	b.WriteString("\n| Kết quả khớp theo chế độ | Số |\n| --- | --- |\n")
	matched := countersByLabel(d.metrics[metricMatches], "mode")
	for _, mode := range []string{"alert", "trial"} {
		fmt.Fprintf(&b, "| %s | %.0f |\n", mode, matched[mode])
	}
	return b.String()
}

// sumCounter cộng mọi chuỗi của một họ counter; họ nil là 0.
func sumCounter(family *dto.MetricFamily) float64 {
	var total float64
	for _, m := range family.GetMetric() {
		total += m.GetCounter().GetValue()
	}
	return total
}

// countersByLabel trả giá trị counter theo giá trị của nhãn label.
func countersByLabel(family *dto.MetricFamily, label string) map[string]float64 {
	out := map[string]float64{}
	for _, m := range family.GetMetric() {
		out[labelValue(m, label)] += m.GetCounter().GetValue()
	}
	return out
}

// labelValue trả giá trị nhãn name của một chuỗi, rỗng khi không có nhãn đó.
func labelValue(m *dto.Metric, name string) string {
	for _, l := range m.GetLabel() {
		if l.GetName() == name {
			return l.GetValue()
		}
	}
	return ""
}

// laneDuration là thời gian đọc kho của một làn quét.
type laneDuration struct {
	lane  string // Nhãn type: filter, count, backfill hoặc preview.
	count uint64 // Số lát đã đọc.
	p95   string // Cận trên của khoang histogram chứa phân vị 95.
}

// laneDurations đọc histogram thời gian đọc lát, mỗi làn một dòng theo tên làn.
// Histogram chỉ giữ số lát theo khoang nên p95 là cận trên của khoang, không phải số
// đo chính xác.
func laneDurations(family *dto.MetricFamily) []laneDuration {
	var out []laneDuration
	for _, m := range family.GetMetric() {
		h := m.GetHistogram()
		row := laneDuration{lane: labelValue(m, "type"), count: h.GetSampleCount(), p95: "-"}
		rank := uint64(math.Ceil(0.95 * float64(row.count))) // Cùng cách lấy hạng với phân vị của báo cáo.
		previous := 0.0
		for _, bucket := range h.GetBucket() {
			if row.count == 0 {
				break
			}
			if bucket.GetCumulativeCount() >= rank {
				if math.IsInf(bucket.GetUpperBound(), 1) {
					row.p95 = "> " + fmtMS(previous*1000)
				} else {
					row.p95 = fmtMS(bucket.GetUpperBound() * 1000)
				}
				break
			}
			previous = bucket.GetUpperBound()
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b laneDuration) int { return strings.Compare(a.lane, b.lane) })
	return out
}
