package agentsim

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
)

// Ngưỡng nghiệm thu trong lab (kế hoạch "Thử tải Phase 2B", Q31–Q32).
const (
	// ackP95Limit, ackP99Limit: thời gian nhận Ack khi tải ổn định.
	ackP95Limit = 500 * time.Millisecond
	ackP99Limit = 2 * time.Second
	// queryP95Limit: từ khi phát sinh đến khi tra được, bài tải ổn định.
	queryP95Limit = 10 * time.Second
	// pageP95Limit: một trang 50 sự kiện trong khoảng 24 giờ.
	pageP95Limit = 3 * time.Second
	// catchUpLimit: xử lý hết phần tồn và đưa độ trễ dữ liệu mới về mức
	// bình thường trong 5 phút từ lúc phục hồi.
	catchUpLimit = 5 * time.Minute
	// steadyAckGapLimit: Máy gửi đều nhận hai Ack liên tiếp cách tối đa 5 giây.
	steadyAckGapLimit = 5 * time.Second
	// normalStoreLatency: độ trễ tới kho p95 coi là "mức bình thường" của
	// dữ liệu mới sau phục hồi. Lấy bằng ngưỡng tra được của Q31, vì tra được
	// không thể sớm hơn lúc ghi kho.
	normalStoreLatency = queryP95Limit
	// catchUpBucket: độ rộng khoảng (theo giờ phát sinh) để xét độ trễ dữ liệu mới.
	catchUpBucket = 10 * time.Second
)

// Tên các phép kiểm, cũng là cột đầu của bảng kết quả trong report.md.
const (
	checkNameAckP95     = "Ack p95 ≤ 500 ms"
	checkNameAckP99     = "Ack p99 ≤ 2 s"
	checkNameQuery      = "Phát sinh tới tra được p95 ≤ 10 s"
	checkNamePage       = "Trang 50 dòng trong 24 giờ p95 ≤ 3 s"
	checkNameNoLoss     = "Không mất sự kiện hợp lệ"
	checkNameAPI        = "Event Search trả mỗi ID logic một lần"
	checkNameCatchUp    = "Bắt kịp trong 5 phút sau phục hồi"
	checkNameSteadyGaps = "Agent gửi đều: hai Ack liên tiếp cách ≤ 5 s"
)

// LoadCheck là một phép kiểm của bài thử tải.
type LoadCheck struct {
	// Name: tên phép kiểm kèm ngưỡng.
	Name string
	// Value: số đo được, đã định dạng.
	Value string
	// Pass: đạt ngưỡng.
	Pass bool
}

// LoadReportResult là kết quả load-report của một bài thử.
type LoadReportResult struct {
	// Test: tên bài (steady, network, clickhouse, detection, policy).
	Test string
	// Checks: các phép kiểm áp cho bài, theo thứ tự trong báo cáo.
	Checks []LoadCheck
	// Markdown: nội dung report.md.
	Markdown string
}

// Passed cho biết mọi phép kiểm đều đạt.
func (r LoadReportResult) Passed() bool {
	for _, c := range r.Checks {
		if !c.Pass {
			return false
		}
	}
	return len(r.Checks) > 0
}

// reportAck, reportSample, reportPage, reportStore, reportStat, reportHost,
// reportDisk, reportAgentRow, reportAPI là một dòng của các tệp kết quả thô.
type (
	// reportAck: một dòng acks.csv, một lô nhận Ack hợp lệ.
	reportAck struct {
		run     string        // Tiến trình tải (all, cut, steady); thư mục con chứa tệp.
		agent   int           // Số thứ tự Agent trong bài (cột agent).
		at      int64         // Giờ nhận Ack, mili giây Unix; dùng chia nhóm theo mốc sự cố.
		elapsed time.Duration // Lần gửi cuối (lần nhận Ack) tới Ack, đồng hồ đơn điệu của simulator.
		// first: lần gửi đầu của lô tới Ack hợp lệ, tính cả thời gian chờ theo
		// lịch Q34 sau RETRY_LATER hay hết hạn chờ; định nghĩa đo của kế hoạch
		// (Q33). Tệp cũ chưa có cột này thì bằng elapsed.
		first time.Duration
	}
	// reportSample: một dòng samples.csv, một ID lấy mẫu để hỏi Event Search.
	reportSample struct {
		agent          int    // Số thứ tự Agent phát sự kiện.
		run            string // Tiến trình tải chứa Agent.
		event, visible int64  // Mili giây Unix; visible = 0 khi chưa thấy.
		status         string // visible, timeout hoặc skipped; chỉ visible có độ trễ.
	}
	// reportPage: một dòng pages.csv, một lần đọc trang 50 dòng trong 24 giờ.
	reportPage struct {
		started int64         // Giờ bắt đầu đọc, mili giây Unix.
		elapsed time.Duration // Thời gian tới khi có phản hồi.
		failed  bool          // Lỗi (ví dụ HTTP 503); tính như vô cùng ở phân vị.
	}
	// reportStore: một dòng store.tsv, lần ghi đầu của một ID logic trong edr.events.
	reportStore struct {
		eventID, agentID, epoch string // ID logic, Agent và epoch hàng đợi (hex).
		seq, time, ingest       int64  // Số bản ghi; giờ phát sinh và ingest_time, mili giây Unix.
		copies                  int    // Số bản sao vật lý cùng ID.
	}
	// reportStat: một dòng stats.tsv của docker stats.
	reportStat struct {
		at       int64   // Giờ lấy mẫu, mili giây Unix.
		name     string  // Tên service (đã bỏ tiền tố project).
		cpu, mem float64 // Phần trăm một lõi; byte.
	}
	// reportHost: một dòng host.tsv, tải và bộ nhớ của máy chủ.
	reportHost struct {
		at              int64   // Giờ lấy mẫu, mili giây Unix.
		load1           float64 // Tải trung bình 1 phút (/proc/loadavg).
		total, idle     int64   // Bộ đếm CPU cộng dồn (/proc/stat); hai mẫu liền nhau cho % bận.
		memAvailableKiB int64   // MemAvailable trong /proc/meminfo.
	}
	// reportDisk: một dòng disk.tsv, dung lượng một volume.
	reportDisk struct {
		at   int64  // Giờ lấy mẫu, mili giây Unix.
		name string // Tên dữ liệu (redpanda, clickhouse, agent-sim).
		kib  int64  // Dung lượng theo du, KiB.
	}
	// reportAgentRow: một dòng agents.csv kèm tiến trình chứa nó.
	reportAgentRow struct {
		run string          // Tiến trình tải.
		res LoadAgentResult // Kết quả của Agent do simulator ghi.
	}
	// reportAPI: một dòng api-check.tsv, đối chiếu Event Search với kho cho một Agent.
	reportAPI struct {
		index                   int    // Số thứ tự Agent được hỏi.
		agentID                 string // agent_id của Agent đó.
		items, distinct, differ int64  // Số dòng API trả, số ID khác nhau, chênh với số ID trong kho.
	}
)

// loadReportInput là mọi số liệu thô của một bài. Tệp tuỳ chọn thiếu thì
// trường tương ứng rỗng; analyzeLoad bỏ bảng của trường rỗng.
type loadReportInput struct {
	meta    map[string]string // Cặp khoá=giá trị của meta.env (TEST, START_MS, FAULT_*_MS, COMMIT...).
	agents  []reportAgentRow  // agents.csv của mọi tiến trình tải.
	acks    []reportAck       // acks.csv: mỗi lô được Ack một dòng, kèm độ trễ.
	samples []reportSample    // samples.csv: sự kiện lấy mẫu và lúc tra được.
	pages   []reportPage      // pages.csv: các lần đọc trang 50 dòng.
	store   []reportStore     // store.tsv: lần ghi đầu của mỗi ID logic trong kho.
	stats   []reportStat      // stats.tsv: CPU và RAM từng container (docker stats).
	host    []reportHost      // host.tsv: tải, CPU và RAM của máy chủ.
	disk    []reportDisk      // disk.tsv: dung lượng thư mục dữ liệu từng kho.
	api     []reportAPI       // api-check.tsv: đối chiếu Event Search với kho.
	parts   []string          // parts.tsv: số part và số bản sao vật lý của edr.events.
	topics  []reportTopic     // topics.txt: byte log từng topic Redpanda cuối bài.
	// detection: lag.tsv, matches.tsv và detection-metrics.txt, chỉ đọc ở bài detection.
	detection detectionInput
	// policy: changes.tsv và policies.csv, chỉ đọc ở bài policy.
	policy policyInput
	// download: downloads.csv và gateway-downloads.tsv, chỉ có ở bài download.
	download downloadInput
	// rollout: content.csv, content-rollout.tsv và gateway-downloads.tsv, chỉ có ở bài content.
	rollout rolloutInput
}

// reportTopic là dung lượng một topic Redpanda cuối bài (topics.txt).
type reportTopic struct {
	name  string // Tên topic.
	bytes int64  // Byte log thật của topic (cột SIZE của rpk).
}

// loadWindow là các mốc thời gian của bài, mili giây Unix.
type loadWindow struct {
	start, end int64  // Lúc bắt đầu và kết thúc phát (START_MS, END_MS).
	faultStart int64  // 0 khi bài không có sự cố.
	faultEnd   int64  // Lúc phục hồi (R); 0 khi bài không có sự cố.
	faultRun   string // Tiến trình có Agent bị ngắt mạng; rỗng = mọi Agent chịu sự cố.
	steadyRun  string // Tiến trình có Agent gửi đều của bài network.
	test       string // Tên bài: steady, network, clickhouse, detection, policy, download hoặc content.
}

// steadyLoad cho biết bài phát tải đều suốt, không có sự cố: các bài steady,
// detection và policy, cùng chịu ngưỡng Ack, tra cứu và trang của Q31–Q32. Bài
// download không ở đây: Q35 so Ack lúc tải gói với lúc tải đều trong cùng lượt,
// không so với một số cố định.
func (w loadWindow) steadyLoad() bool {
	return w.test == "steady" || w.test == testDetection || w.test == testPolicy
}

// hasFault cho biết bài có sự cố.
func (w loadWindow) hasFault() bool { return w.faultEnd > 0 }

// affected cho biết Agent thuộc tiến trình run có chịu sự cố không. run là
// tên thư mục con của tiến trình tải chứa Agent. Trả false khi bài không có
// sự cố hoặc run là tiến trình gửi đều của bài network.
func (w loadWindow) affected(run string) bool {
	return w.hasFault() && (w.faultRun == "" || w.faultRun == run)
}

// phase xếp giờ phát sinh hay giờ nhận t (ms) của Agent thuộc run vào
// nhóm: "Cả bài" khi bài không có sự cố, "Không chịu sự cố" cho Agent gửi
// đều của bài network, còn lại theo mốc sự cố.
//
// Tham số:
//   - run: tiến trình tải chứa Agent.
//   - t:   mốc cần xếp, mili giây Unix.
//
// Trả một trong các hằng phase*.
func (w loadWindow) phase(run string, t int64) string {
	switch {
	case !w.hasFault():
		return phaseWhole
	case !w.affected(run):
		return phaseAll
	case t < w.faultStart:
		return phaseBefore
	case t < w.faultEnd:
		return phaseDuring
	default:
		return phaseAfter
	}
}

// Nhóm thời gian trong các bảng.
const (
	phaseWhole  = "Cả bài"
	phaseAll    = "Không chịu sự cố"
	phaseBefore = "Trước sự cố"
	phaseDuring = "Trong sự cố"
	phaseAfter  = "Sau phục hồi"
)

// LoadReport đọc kết quả thô của một bài trong dir (scripts/lab-load.sh:
// meta.env, mỗi tiến trình tải một thư mục con có agents.csv, acks.csv,
// samples.csv, pages.csv; store.tsv, stats.tsv, host.tsv, disk.tsv,
// parts.tsv, api-check.tsv; bài detection thêm lag.tsv, matches.tsv,
// detection-metrics.txt; bài policy thêm changes.tsv và policies.csv; bài download thêm downloads.csv và
// gateway-downloads.tsv), tính số đo và các phép kiểm, rồi ghi report.md vào dir.
//
// Percentile theo hạng gần nhất: sắp tăng dần, lấy phần tử thứ ⌈p·n⌉. Mẫu
// không tra được và trang lỗi tính là chậm vô hạn, không bị bỏ ra.
//
// Tham số:
//   - dir: thư mục kết quả của bài.
//
// Trả kết quả; lỗi khi thiếu meta.env, thiếu TEST hay một tệp sai định dạng.
func LoadReport(dir string) (LoadReportResult, error) {
	in, err := readLoadReport(dir)
	if err != nil {
		return LoadReportResult{}, err
	}
	r := analyzeLoad(in)
	if err := os.WriteFile(filepath.Join(dir, "report.md"), []byte(r.Markdown), 0o600); err != nil {
		return r, fmt.Errorf("ghi report.md: %w", err)
	}
	return r, nil
}

// readLoadReport đọc mọi tệp của bài; tệp tuỳ chọn thiếu thì bỏ qua.
//
// Tham số:
//   - dir: thư mục kết quả của bài (EDR_AGENT_SIM_LOAD_REPORT_DIR).
//
// Trả số liệu thô; lỗi khi thiếu meta.env, meta.env thiếu TEST, không liệt
// kê được thư mục, hay một tệp có dòng sai định dạng (lỗi kèm tên tệp và số
// dòng).
func readLoadReport(dir string) (loadReportInput, error) {
	in := loadReportInput{meta: map[string]string{}}
	metaBody, err := os.ReadFile(filepath.Join(dir, "meta.env")) // #nosec G304 -- thư mục kết quả do người chạy chọn
	if err != nil {
		return in, fmt.Errorf("đọc meta.env: %w", err)
	}
	for _, line := range strings.Split(string(metaBody), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			in.meta[k] = v
		}
	}
	if in.meta["TEST"] == "" {
		return in, errors.New("meta.env thiếu TEST")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return in, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		run := e.Name()
		sub := filepath.Join(dir, run)
		if _, err := os.Stat(filepath.Join(sub, "agents.csv")); err != nil {
			continue
		}
		if err := in.readRun(sub, run); err != nil {
			return in, err
		}
	}
	readers := []struct {
		name string
		sep  rune
		cols int
		fn   func([]string) error
	}{
		{"store.tsv", '\t', 8, in.addStore},
		{"stats.tsv", '\t', 4, in.addStat},
		{"host.tsv", '\t', 5, in.addHost},
		{"disk.tsv", '\t', 3, in.addDisk},
		{"api-check.tsv", '\t', 5, in.addAPI},
		{"parts.tsv", '\t', 2, func(f []string) error { in.parts = f; return nil }},
	}
	for _, r := range readers {
		if err := readTable(filepath.Join(dir, r.name), r.sep, r.cols, false, r.fn); err != nil {
			return in, err
		}
	}
	topics, err := readTopics(filepath.Join(dir, "topics.txt"))
	if err != nil {
		return in, err
	}
	in.topics = topics
	if in.meta["TEST"] == testDetection {
		if in.detection, err = readDetection(dir); err != nil {
			return in, err
		}
	}
	if in.meta["TEST"] == testPolicy {
		if in.policy.changes, err = readPolicyChanges(dir); err != nil {
			return in, err
		}
	}
	if in.meta["TEST"] == testDownload {
		if err := readTable(filepath.Join(dir, "gateway-downloads.tsv"), '\t', 4, false, in.addGatewayDownloads); err != nil {
			return in, err
		}
	}
	if in.meta["TEST"] == testContent {
		if err := readRollout(dir, &in); err != nil {
			return in, err
		}
	}
	return in, nil
}

// readTopics đọc bảng "rpk cluster logdirs describe --aggregate-into topic"
// mà scripts/lab-load.sh lưu cuối bài: dòng tiêu đề có cột TOPIC và SIZE
// (byte), các cột cách nhau bằng khoảng trắng. Kích thước này là byte thật
// của log, không gồm phần Redpanda cấp trước cho segment như "du".
//
// Tham số:
//   - path: đường dẫn topics.txt; không có tệp thì trả rỗng.
//
// Trả các topic theo thứ tự trong tệp; lỗi khi không đọc được tệp, thiếu cột
// hay SIZE không phải số.
func readTopics(path string) ([]reportTopic, error) {
	body, err := os.ReadFile(path) // #nosec G304 -- tệp trong thư mục kết quả
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	topicCol, sizeCol := -1, -1
	var out []reportTopic
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if topicCol < 0 {
			topicCol, sizeCol = slices.Index(fields, "TOPIC"), slices.Index(fields, "SIZE")
			if topicCol < 0 || sizeCol < 0 {
				return nil, fmt.Errorf("%s: dòng đầu thiếu cột TOPIC hoặc SIZE", path)
			}
			continue
		}
		if len(fields) <= max(topicCol, sizeCol) {
			continue // Dòng báo lỗi của rpk, không có kích thước.
		}
		size, err := strconv.ParseInt(fields[sizeCol], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: SIZE %q: %w", path, fields[sizeCol], err)
		}
		out = append(out, reportTopic{name: fields[topicCol], bytes: size})
	}
	return out, nil
}

// fmtBytes định dạng byte: dưới 1 MiB theo KiB, còn lại theo MiB.
func fmtBytes(v float64) string {
	if v < 1<<20 {
		return fmt.Sprintf("%.1f KiB", v/(1<<10))
	}
	return fmt.Sprintf("%.1f MiB", v/(1<<20))
}

// readRun đọc sáu tệp CSV của một tiến trình tải: agents.csv, acks.csv,
// samples.csv, policies.csv, downloads.csv và pages.csv, cột theo thứ tự writeLoadFiles (load.go) ghi.
//
// Tham số:
//   - dir: thư mục con của tiến trình.
//   - run: tên thư mục con đó, ghi vào từng dòng để biết Agent thuộc tiến
//     trình nào (bài network có hai tiến trình).
//
// Trả lỗi khi một tệp có dòng thiếu cột, hay cột số, hex không đổi được;
// tệp không có thì bỏ qua như readTable.
func (in *loadReportInput) readRun(dir, run string) error {
	err := readTable(filepath.Join(dir, "agents.csv"), ',', 13, true, func(f []string) error {
		epoch, err := hex.DecodeString(f[3])
		if err != nil {
			return err
		}
		res := LoadAgentResult{Hostname: f[1], AgentID: f[2], QueueEpoch: epoch, Error: f[12]}
		if res.Index, err = strconv.Atoi(f[0]); err != nil {
			return err
		}
		if res.Generated, err = strconv.ParseInt(f[4], 10, 64); err != nil {
			return err
		}
		if res.AckedSeq, err = strconv.ParseInt(f[5], 10, 64); err != nil {
			return err
		}
		if res.Sessions, err = strconv.Atoi(f[7]); err != nil {
			return err
		}
		if res.Retries, err = strconv.Atoi(f[8]); err != nil {
			return err
		}
		if len(f) > 13 { // Cột có từ bài policy; tệp cũ không có.
			res.PolicyDigest = f[13]
		}
		in.agents = append(in.agents, reportAgentRow{run: run, res: res})
		return nil
	})
	if err != nil {
		return err
	}
	err = readTable(filepath.Join(dir, "acks.csv"), ',', 5, true, func(f []string) error {
		n, err := ints(f[0], f[1], f[2])
		if err != nil {
			return err
		}
		ack := reportAck{run: run, agent: int(n[0]), at: n[1], elapsed: time.Duration(n[2]) * time.Microsecond}
		ack.first = ack.elapsed
		if len(f) > 5 && f[5] != "" {
			// Cột thứ sáu first_elapsed_us; tệp của bản trước lượt sửa cuối Phase 2 không có.
			us, err := strconv.ParseInt(f[5], 10, 64)
			if err != nil {
				return err
			}
			ack.first = time.Duration(us) * time.Microsecond
		}
		in.acks = append(in.acks, ack)
		return nil
	})
	if err != nil {
		return err
	}
	err = readTable(filepath.Join(dir, "samples.csv"), ',', 10, true, func(f []string) error {
		n, err := ints(f[0], f[3])
		if err != nil {
			return err
		}
		s := reportSample{agent: int(n[0]), run: run, event: n[1], status: f[9]}
		if f[5] != "" {
			if s.visible, err = strconv.ParseInt(f[5], 10, 64); err != nil {
				return err
			}
		}
		in.samples = append(in.samples, s)
		return nil
	})
	if err != nil {
		return err
	}
	if err := readTable(filepath.Join(dir, "policies.csv"), ',', 6, true, in.addPolicyApply); err != nil {
		return err
	}
	if err := readTable(filepath.Join(dir, "downloads.csv"), ',', 9, true, in.addDownload); err != nil {
		return err
	}
	return readTable(filepath.Join(dir, "pages.csv"), ',', 4, true, func(f []string) error {
		n, err := ints(f[0], f[1])
		if err != nil {
			return err
		}
		in.pages = append(in.pages, reportPage{started: n[0], elapsed: time.Duration(n[1]) * time.Millisecond, failed: f[3] != ""})
		return nil
	})
}

// addStore đọc một dòng store.tsv (mỗi ID logic một dòng, lần ghi đầu).
// f là các cột của dòng (scripts/lab-load.sh): event_id, agent_id,
// queue_epoch, seq, giờ phát sinh, giờ ghi kho, giờ nhận (không dùng ở
// đây), số bản sao vật lý. Trả lỗi khi cột số không phải số nguyên.
func (in *loadReportInput) addStore(f []string) error {
	n, err := ints(f[3], f[4], f[5], f[7])
	if err != nil {
		return err
	}
	in.store = append(in.store, reportStore{eventID: f[0], agentID: f[1], epoch: f[2], seq: n[0], time: n[1], ingest: n[2], copies: int(n[3])})
	return nil
}

// addStat đọc một dòng stats.tsv (docker stats: tên, CPU%, "dùng / giới hạn").
// f là các cột: mốc đo (ms), tên container, CPU%, RAM "dùng / giới hạn".
// Trả lỗi khi mốc đo không phải số. Dòng có CPU hay RAM không đọc được (như
// "--" khi container vừa dừng) bị bỏ, không lỗi.
func (in *loadReportInput) addStat(f []string) error {
	at, err := strconv.ParseInt(f[0], 10, 64)
	if err != nil {
		return err
	}
	cpu, err := strconv.ParseFloat(strings.TrimSuffix(f[2], "%"), 64)
	if err != nil {
		return nil // Container vừa dừng: docker stats in "--"; bỏ lần đo này.
	}
	used, _, _ := strings.Cut(f[3], "/")
	mem, err := parseBytes(strings.TrimSpace(used))
	if err != nil {
		return nil
	}
	in.stats = append(in.stats, reportStat{at: at, name: f[1], cpu: cpu, mem: mem})
	return nil
}

// addHost đọc một dòng host.tsv (tải 1 phút, jiffies tổng và rảnh, RAM còn trống KiB).
// f là các cột: mốc đo (ms), tải 1 phút, jiffies tổng, jiffies rảnh, RAM
// còn trống. Trả lỗi khi một cột không phải số.
func (in *loadReportInput) addHost(f []string) error {
	at, err := strconv.ParseInt(f[0], 10, 64)
	if err != nil {
		return err
	}
	load1, err := strconv.ParseFloat(f[1], 64)
	if err != nil {
		return err
	}
	n, err := ints(f[2], f[3], f[4])
	if err != nil {
		return err
	}
	in.host = append(in.host, reportHost{at: at, load1: load1, total: n[0], idle: n[1], memAvailableKiB: n[2]})
	return nil
}

// addDisk đọc một dòng disk.tsv (tên, KiB).
// f là các cột: mốc đo (ms), tên kho, KiB. Trả lỗi khi mốc hay KiB không
// phải số nguyên.
func (in *loadReportInput) addDisk(f []string) error {
	n, err := ints(f[0], f[2])
	if err != nil {
		return err
	}
	in.disk = append(in.disk, reportDisk{at: n[0], name: f[1], kib: n[1]})
	return nil
}

// addAPI đọc một dòng api-check.tsv (chỉ số, Agent, số dòng API, số ID
// khác nhau, số ID lệch so với kho). f là năm cột theo thứ tự đó. Trả lỗi
// khi cột số không phải số nguyên.
func (in *loadReportInput) addAPI(f []string) error {
	n, err := ints(f[0], f[2], f[3], f[4])
	if err != nil {
		return err
	}
	in.api = append(in.api, reportAPI{index: int(n[0]), agentID: f[1], items: n[1], distinct: n[2], differ: n[3]})
	return nil
}

// readTable đọc tệp bảng path, mỗi dòng cols cột, gọi fn cho từng dòng.
// header: bỏ dòng đầu. Tệp không có thì không lỗi (tệp tuỳ chọn).
//
// Tham số:
//   - path:   tệp cần đọc.
//   - sep:    ký tự phân cột (',' cho CSV, '\t' cho TSV).
//   - cols:   số cột tối thiểu; dòng ít hơn là lỗi, dòng nhiều hơn vẫn nhận
//     (cột mới thêm ở cuối, như first_elapsed_us của acks.csv).
//   - header: true khi dòng đầu là tiêu đề.
//   - fn:     xử lý một dòng; lỗi của fn dừng việc đọc.
//
// Bỏ dòng trống. Trả lỗi (kèm tên tệp và số dòng) khi không mở được tệp,
// dòng không đọc được, thiếu cột hay fn trả lỗi.
func readTable(path string, sep rune, cols int, header bool, fn func([]string) error) error {
	f, err := os.Open(path) // #nosec G304 -- tệp trong thư mục kết quả
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	r := csv.NewReader(bufio.NewReader(f))
	r.Comma = sep
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	for line := 1; ; line++ {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s dòng %d: %w", path, line, err)
		}
		if (header && line == 1) || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		if len(rec) < cols {
			return fmt.Errorf("%s dòng %d: %d cột, cần %d", path, line, len(rec), cols)
		}
		if err := fn(rec); err != nil {
			return fmt.Errorf("%s dòng %d: %w", path, line, err)
		}
	}
}

// ints đổi các chuỗi số nguyên; chuỗi rỗng là 0.
func ints(texts ...string) ([]int64, error) {
	out := make([]int64, len(texts))
	for i, t := range texts {
		if t == "" {
			continue
		}
		v, err := strconv.ParseInt(t, 10, 64)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// parseBytes đổi kích thước docker stats ("512.3MiB", "1.2GB", "800kB") ra byte.
func parseBytes(text string) (float64, error) {
	units := []struct {
		suffix string
		scale  float64
	}{{"KiB", 1 << 10}, {"MiB", 1 << 20}, {"GiB", 1 << 30}, {"TiB", 1 << 40}, {"kB", 1e3}, {"MB", 1e6}, {"GB", 1e9}, {"B", 1}}
	for _, u := range units {
		if v, ok := strings.CutSuffix(text, u.suffix); ok {
			f, err := strconv.ParseFloat(v, 64)
			return f * u.scale, err
		}
	}
	return 0, fmt.Errorf("kích thước %q không rõ đơn vị", text)
}

// percentile trả phần tử hạng gần nhất ⌈p·n⌉ của sorted (tăng dần); NaN khi rỗng.
func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return math.NaN()
	}
	rank := int(math.Ceil(p*float64(len(sorted)))) - 1
	return sorted[max(0, min(rank, len(sorted)-1))]
}

// dist là phân phối một đại lượng (mili giây), đã sắp.
type dist []float64

// newDist sắp bản sao của values.
func newDist(values []float64) dist {
	out := slices.Clone(values)
	sort.Float64s(out)
	return out
}

// p trả percentile p của phân phối.
func (d dist) p(q float64) float64 { return percentile(d, q) }

// fmtMS định dạng mili giây: "123 ms", "∞", "-" khi không có số.
func fmtMS(v float64) string {
	switch {
	case math.IsNaN(v):
		return "-"
	case math.IsInf(v, 1):
		return "∞"
	}
	return fmt.Sprintf("%.0f ms", v)
}

// fmtSec định dạng mili giây theo giây: "3.0 s".
func fmtSec(v float64) string {
	switch {
	case math.IsNaN(v):
		return "-"
	case math.IsInf(v, 1):
		return "∞"
	}
	return fmt.Sprintf("%.1f s", v/1000)
}

// analyzeLoad tính mọi số đo và phép kiểm của bài.
//
// Tham số:
//   - in: số liệu thô do readLoadReport đọc.
//
// Trả tên bài, các phép kiểm Q31–Q32 (đạt hay không) và nội dung report.md.
// Không trả lỗi: mốc thiếu trong meta.env coi là 0, bảng của tệp thiếu bị
// bỏ, và phép kiểm thiếu số liệu ghi là không đạt.
func analyzeLoad(in loadReportInput) LoadReportResult {
	w := loadWindow{test: in.meta["TEST"], faultRun: in.meta["FAULT_RUN"], steadyRun: in.meta["STEADY_RUN"]}
	w.start, _ = strconv.ParseInt(in.meta["START_MS"], 10, 64)
	w.end, _ = strconv.ParseInt(in.meta["END_MS"], 10, 64)
	w.faultStart, _ = strconv.ParseInt(in.meta["FAULT_START_MS"], 10, 64)
	w.faultEnd, _ = strconv.ParseInt(in.meta["FAULT_END_MS"], 10, 64)
	runOf := map[string]string{} // agent_id → tiến trình.
	runOfIndex := map[int]string{}
	for _, a := range in.agents {
		runOf[a.res.AgentID] = a.run
		runOfIndex[a.res.Index] = a.run
	}
	var b strings.Builder
	r := LoadReportResult{Test: w.test}
	add := func(name, value string, pass bool) {
		r.Checks = append(r.Checks, LoadCheck{Name: name, Value: value, Pass: pass})
	}

	title := "Thử tải mốc 2B"
	switch w.test {
	case testDetection:
		title = "Thử tải phát hiện (Phase 3)"
	case testPolicy:
		title = "Thử tải đổi policy (Phase 4)"
	case testDownload:
		title = "Thử tải cả nhóm cùng tải gói (Phase 6)"
	case testContent:
		title = "Thử tải phát hành bộ nhận diện (Phase 6)"
	}
	fmt.Fprintf(&b, "# %s: %s\n\n", title, w.test)
	fmt.Fprintf(&b, "Commit `%s`, project `%s`. Bắt đầu %s UTC, phát %s, %s Agent × %s sự kiện/giây.",
		in.meta["COMMIT"], in.meta["PROJECT"], time.UnixMilli(w.start).UTC().Format("02/01/2006 15:04:05"),
		time.Duration(w.end-w.start)*time.Millisecond, in.meta["AGENTS"], in.meta["RATE"])
	if w.hasFault() {
		fmt.Fprintf(&b, " Sự cố từ giây %.0f tới giây %.0f.", float64(w.faultStart-w.start)/1000, float64(w.faultEnd-w.start)/1000)
	}
	memKB, _ := strconv.ParseFloat(in.meta["HOST_MEM_KB"], 64)
	fmt.Fprintf(&b, " Máy chủ %s CPU, %.1f GiB RAM; tải 1/5/15 phút trước bài %s, sau bài %s.\n\n",
		in.meta["HOST_CPUS"], memKB/(1<<20), in.meta["HOST_LOAD_BEFORE"], in.meta["HOST_LOAD_AFTER"])

	// --- Ack ---
	ackGroups := map[string][]float64{}
	var ackOrder []string
	// ensure ghi nhóm key vào thứ tự xuất hiện order khi gặp lần đầu.
	ensure := func(m map[string][]float64, order *[]string, key string) {
		if _, ok := m[key]; !ok {
			*order = append(*order, key)
			m[key] = nil
		}
	}
	// push thêm giá trị v vào nhóm key.
	push := func(m map[string][]float64, order *[]string, key string, v float64) {
		ensure(m, order, key)
		m[key] = append(m[key], v)
	}
	// Ngưỡng và nhóm theo pha dùng số đo từ lần gửi đầu (Q33); số đo của
	// lần gửi cuối chỉ là cột phụ để thấy phần chờ thử lại.
	var allAcks, lastAcks []float64
	byAgent := map[int][]int64{}
	for _, a := range in.acks {
		ms := float64(a.first) / float64(time.Millisecond)
		allAcks = append(allAcks, ms)
		lastAcks = append(lastAcks, float64(a.elapsed)/float64(time.Millisecond))
		push(ackGroups, &ackOrder, w.phase(a.run, a.at), ms)
		if a.at >= w.start && a.at <= w.end {
			byAgent[a.agent] = append(byAgent[a.agent], a.at)
		}
	}
	all := newDist(allAcks)
	if w.steadyLoad() {
		add(checkNameAckP95, fmtMS(all.p(0.95)), len(all) > 0 && all.p(0.95) <= float64(ackP95Limit/time.Millisecond))
		add(checkNameAckP99, fmtMS(all.p(0.99)), len(all) > 0 && all.p(0.99) <= float64(ackP99Limit/time.Millisecond))
	}
	gaps := map[int]float64{}
	// gapsOver: theo tiến trình, số khoảng giữa hai Ack liên tiếp quá 2 và
	// quá 5 giây (ngưỡng của Agent gửi đều).
	gapsOver := map[string][2]int{}
	for agent, ats := range byAgent {
		slices.Sort(ats)
		c := gapsOver[runOfIndex[agent]]
		for i := 1; i < len(ats); i++ {
			g := float64(ats[i] - ats[i-1])
			gaps[agent] = max(gaps[agent], g)
			if g > 2000 {
				c[0]++
			}
			if g > float64(steadyAckGapLimit.Milliseconds()) {
				c[1]++
			}
		}
		gapsOver[runOfIndex[agent]] = c
	}
	if w.steadyRun != "" {
		worst, seen := 0.0, false
		for agent, g := range gaps {
			if runOfIndex[agent] == w.steadyRun {
				worst, seen = max(worst, g), true
			}
		}
		add(checkNameSteadyGaps, fmtSec(worst), seen && worst <= float64(steadyAckGapLimit/time.Millisecond))
	}

	// --- Tra được ---
	queryGroups := map[string][]float64{}
	var queryOrder []string
	sampleCounts := map[string][3]int{} // thấy, hết hạn, bỏ qua.
	var steadyQuery []float64
	for _, s := range in.samples {
		key := w.phase(s.run, s.event)
		c := sampleCounts[key]
		switch s.status {
		case sampleVisible:
			c[0]++
			v := float64(s.visible - s.event)
			push(queryGroups, &queryOrder, key, v)
			steadyQuery = append(steadyQuery, v)
		case sampleSkipped:
			// Bộ hỏi đã đủ mẫu đang chờ nên không hỏi mẫu này: đếm riêng,
			// không tính vào phân phối.
			c[2]++
			ensure(queryGroups, &queryOrder, key)
		default:
			c[1]++
			push(queryGroups, &queryOrder, key, math.Inf(1))
			steadyQuery = append(steadyQuery, math.Inf(1))
		}
		sampleCounts[key] = c
	}
	if w.steadyLoad() {
		q := newDist(steadyQuery)
		add(checkNameQuery, fmtSec(q.p(0.95)), len(q) > 0 && q.p(0.95) <= float64(queryP95Limit/time.Millisecond))
	}

	// --- Trang ---
	pageGroups := map[string][]float64{}
	var pageOrder []string
	pageErrors := map[string]int{}
	var allPages []float64
	for _, p := range in.pages {
		// Trang do tiến trình không bị ngắt mạng đọc; chỉ bài dừng ClickHouse
		// làm Event Search mất kho, nên chỉ bài đó tách nhóm theo giờ đọc.
		key := phaseWhole
		if w.test == "clickhouse" {
			key = w.phase("", p.started)
		}
		v := float64(p.elapsed) / float64(time.Millisecond)
		if p.failed {
			v = math.Inf(1)
			pageErrors[key]++
		}
		push(pageGroups, &pageOrder, key, v)
		allPages = append(allPages, v)
	}
	if w.steadyLoad() {
		pd := newDist(allPages)
		add(checkNamePage, fmtSec(pd.p(0.95)), len(pd) > 0 && pd.p(0.95) <= float64(pageP95Limit/time.Millisecond))
	}

	// --- Kho: độ trễ, đối chiếu, bắt kịp ---
	storeGroups := map[string][]float64{}
	var storeOrder []string
	present := map[string]map[int64]bool{}
	phaseCounts := map[string]int{}
	var physical, logical, mismatched int64
	for _, s := range in.store {
		run := runOf[s.agentID]
		key := w.phase(run, s.time)
		// ingest_time do ClickHouse ghi, giờ phát sinh do simulator ghi. Trong lab hai
		// container chạy trên cùng máy Docker, dùng chung đồng hồ nhân nên trừ thẳng
		// được; chạy trên nhiều máy thì phải đo và trừ lệch giờ trước.
		push(storeGroups, &storeOrder, key, float64(s.ingest-s.time))
		phaseCounts[key]++
		physical += int64(s.copies)
		logical++
		if present[s.agentID] == nil {
			present[s.agentID] = map[int64]bool{}
		}
		present[s.agentID][s.seq] = true
		epoch, err := hex.DecodeString(s.epoch)
		if err != nil || rawcontract.EventID(s.agentID, epoch, 1, s.seq) != s.eventID {
			mismatched++
		}
	}
	var generated, acked, missing, unacked, beyond int64
	agentErrors := 0
	for _, a := range in.agents {
		generated += a.res.Generated
		acked += a.res.AckedSeq
		unacked += a.res.Generated - a.res.AckedSeq
		if a.res.Error != "" {
			agentErrors++
		}
		for seq := int64(1); seq <= a.res.AckedSeq; seq++ {
			if !present[a.res.AgentID][seq] {
				missing++
			}
		}
		for seq := range present[a.res.AgentID] {
			if seq > a.res.AckedSeq {
				beyond++
			}
		}
	}
	lossText := fmt.Sprintf("thiếu %d, sai ID %d, chưa gửi %d", missing, mismatched, unacked)
	if agentErrors > 0 {
		lossText += fmt.Sprintf(", %d Agent lỗi", agentErrors)
	}
	add(checkNameNoLoss, lossText, len(in.agents) > 0 && missing == 0 && mismatched == 0 && unacked == 0 && agentErrors == 0)

	ackedByIndex := map[int]int64{}
	for _, a := range in.agents {
		ackedByIndex[a.res.Index] = a.res.AckedSeq
	}
	apiOK := len(in.api) > 0
	var apiParts []string
	for _, a := range in.api {
		ok := a.items == a.distinct && a.differ == 0 && a.items == ackedByIndex[a.index]
		apiOK = apiOK && ok
		apiParts = append(apiParts, fmt.Sprintf("LOAD-%03d: %d dòng, %d ID, lệch kho %d", a.index, a.items, a.distinct, a.differ))
	}
	if len(apiParts) == 0 {
		apiParts = []string{"không có số liệu"}
	}
	add(checkNameAPI, strings.Join(apiParts, "; "), apiOK)

	var special string // Phần báo cáo riêng của bài detection, policy và download; rỗng ở bài khác.
	switch w.test {
	case testDetection:
		special = analyzeDetection(in, w, add)
	case testPolicy:
		special = analyzePolicy(in, w, add)
	case testDownload:
		special = analyzeDownload(in, w, add)
	case testContent:
		special = analyzeRollout(in, w, add)
	}

	var catchUp catchUpResult
	if w.hasFault() {
		catchUp = computeCatchUp(in.store, runOf, w)
		add(checkNameCatchUp, catchUp.text(), catchUp.recovered && catchUp.total <= catchUpLimit)
	}

	// --- Viết báo cáo ---
	b.WriteString("## Kết quả\n\n| Phép kiểm | Đo được | Đạt |\n| --- | --- | --- |\n")
	for _, c := range r.Checks {
		mark := "✘"
		if c.Pass {
			mark = "✔"
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", c.Name, c.Value, mark)
	}
	b.WriteString("\n## Thời gian nhận Ack (đồng hồ đơn điệu)\n\n| Nhóm (giờ nhận Ack) | Số lô | p50 | p95 | p99 | Lớn nhất |\n| --- | --- | --- | --- | --- | --- |\n")
	writeDist(&b, "Cả bài, từ lần gửi đầu", all, fmtMS)
	if w.hasFault() {
		for _, k := range orderPhases(ackOrder) {
			writeDist(&b, k+", từ lần gửi đầu", newDist(ackGroups[k]), fmtMS)
		}
	}
	writeDist(&b, "Cả bài, lần gửi cuối", newDist(lastAcks), fmtMS)
	b.WriteString("\nNgưỡng tính từ lần gửi đầu của lô tới Ack hợp lệ (kế hoạch Q33), gồm cả thời gian Agent chờ theo lịch Q34 sau `RETRY_LATER` (ví dụ Gateway đã xử lý đủ 64 lô cùng lúc) hay sau khi hết hạn chờ trả lời. Dòng \"lần gửi cuối\" chỉ tính lần gửi nhận Ack, để thấy phần chờ thử lại.\n")
	b.WriteString("\n| Tiến trình | Agent | Lần thử lại (Q34) | Phiên mở thêm | Khoảng Ack > 2 s | Khoảng Ack > 5 s | Khoảng Ack lớn nhất |\n| --- | --- | --- | --- | --- | --- | --- |\n")
	type runTotals struct {
		agents, retries, extra int
		worst                  float64
	}
	totals := map[string]*runTotals{}
	var runNames []string
	for _, a := range in.agents {
		t := totals[a.run]
		if t == nil {
			t = &runTotals{}
			totals[a.run] = t
			runNames = append(runNames, a.run)
		}
		t.agents++
		t.retries += a.res.Retries
		t.extra += max(a.res.Sessions-1, 0)
		t.worst = max(t.worst, gaps[a.res.Index])
	}
	sort.Strings(runNames)
	for _, name := range runNames {
		t := totals[name]
		c := gapsOver[name]
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %d | %s |\n", name, t.agents, t.retries, t.extra, c[0], c[1], fmtSec(t.worst))
	}

	b.WriteString("\n## Độ trễ tới kho (ingest_time − giờ phát sinh, lần ghi đầu)\n\n| Nhóm (giờ phát sinh) | Số sự kiện | p50 | p95 | p99 | Lớn nhất |\n| --- | --- | --- | --- | --- | --- |\n")
	for _, k := range orderPhases(storeOrder) {
		writeDist(&b, k, newDist(storeGroups[k]), fmtSec)
	}

	b.WriteString("\n## Phát sinh tới tra được (mẫu, hỏi Event Search mỗi giây)\n\n| Nhóm (giờ phát sinh) | Thấy | Hết hạn | Bỏ qua | p50 | p95 | p99 | Lớn nhất |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, k := range orderPhases(queryOrder) {
		d := newDist(queryGroups[k])
		c := sampleCounts[k]
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %s | %s | %s | %s |\n", k, c[0], c[1], c[2], fmtSec(d.p(0.5)), fmtSec(d.p(0.95)), fmtSec(d.p(0.99)), fmtSec(d.p(1)))
	}

	b.WriteString("\n## Trang 50 dòng trong 24 giờ\n\n| Nhóm (giờ đọc) | Số lần | Lỗi | p50 | p95 | p99 | Lớn nhất |\n| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, k := range orderPhases(pageOrder) {
		d := newDist(pageGroups[k])
		fmt.Fprintf(&b, "| %s | %d | %d | %s | %s | %s | %s |\n", k, len(d), pageErrors[k], fmtMS(d.p(0.5)), fmtMS(d.p(0.95)), fmtMS(d.p(0.99)), fmtMS(d.p(1)))
	}

	if w.hasFault() {
		b.WriteString("\n## Bắt kịp sau phục hồi\n\n| Phần tồn lúc phục hồi | Ghi hết phần tồn sau | Tốc độ bắt kịp | Dữ liệu mới về p95 ≤ 10 s từ | Bắt kịp |\n| --- | --- | --- | --- | --- |\n")
		fmt.Fprintf(&b, "| %d | %s | %s | %s | %s |\n", catchUp.backlog, fmtSec(float64(catchUp.drain.Milliseconds())), catchUp.rateText(),
			catchUp.normalText(), catchUp.text())
		b.WriteString("\nPhần tồn là sự kiện của Agent chịu sự cố phát sinh trước lúc phục hồi mà chưa vào kho lúc đó. Dữ liệu mới xét theo khoảng 10 giây giờ phát sinh, tính từ lúc phục hồi.\n")
	}

	b.WriteString("\n## Đối chiếu định danh\n\n| Bản ghi phát | Đã Ack | Bản sao vật lý | ID logic | Thiếu | Sai ID | Chưa gửi | Ngoài Ack |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	fmt.Fprintf(&b, "| %d | %d | %d | %d | %d | %d | %d | %d |\n", generated, acked, physical, logical, missing, mismatched, unacked, beyond)
	b.WriteString("\n| Nhóm (giờ phát sinh) | ID logic trong kho |\n| --- | --- |\n")
	for _, k := range orderPhases(storeOrder) {
		fmt.Fprintf(&b, "| %s | %d |\n", k, phaseCounts[k])
	}
	if len(in.parts) == 2 {
		rows, _ := strconv.ParseFloat(in.parts[0], 64)
		bytes, _ := strconv.ParseFloat(in.parts[1], 64)
		perEvent := math.NaN()
		if rows > 0 {
			perEvent = bytes / rows
		}
		fmt.Fprintf(&b, "\nBảng `edr.events`: %.0f dòng vật lý, %.1f MiB trên đĩa (%.0f byte mỗi dòng sau nén).\n", rows, bytes/(1<<20), perEvent)
	}
	if len(in.topics) > 0 {
		b.WriteString("\n| Topic | Dung lượng cuối bài | Byte mỗi ID logic |\n| --- | --- | --- |\n")
		for _, t := range in.topics {
			perEvent := "-"
			if logical > 0 {
				perEvent = fmt.Sprintf("%.0f B", float64(t.bytes)/float64(logical))
			}
			fmt.Fprintf(&b, "| %s | %s | %s |\n", t.name, fmtBytes(float64(t.bytes)), perEvent)
		}
		b.WriteString("\nDung lượng log theo `rpk cluster logdirs describe` (một bản sao, chưa gồm phần cấp trước cho segment). Byte mỗi ID logic chia cho mọi ID của bài, kể cả topic không chở sự kiện.\n")
	}
	fmt.Fprintf(&b, "\nEvent Search (Administrator, theo Agent): %s.\n", strings.Join(apiParts, "; "))

	b.WriteString(special)
	writeResources(&b, in, w)
	r.Markdown = b.String()
	return r
}

// orderPhases xếp các nhóm theo thứ tự thời gian của bài.
func orderPhases(keys []string) []string {
	rank := map[string]int{phaseWhole: 0, phaseAll: 1, phaseBefore: 2, phaseDuring: 3, phaseAfter: 4}
	out := slices.Clone(keys)
	slices.SortFunc(out, func(a, b string) int { return rank[a] - rank[b] })
	return out
}

// writeDist ghi một dòng bảng phân phối: nhóm, số phần tử, p50, p95, p99, lớn nhất.
//
// Tham số:
//   - b:      báo cáo đang dựng.
//   - name:   tên nhóm ở cột đầu.
//   - d:      phân phối đã sắp.
//   - format: cách in một giá trị (fmtMS hay fmtSec).
func writeDist(b *strings.Builder, name string, d dist, format func(float64) string) {
	fmt.Fprintf(b, "| %s | %d | %s | %s | %s | %s |\n", name, len(d), format(d.p(0.5)), format(d.p(0.95)), format(d.p(0.99)), format(d.p(1)))
}

// catchUpResult là kết quả bắt kịp sau phục hồi.
type catchUpResult struct {
	// backlog: số sự kiện tồn lúc phục hồi (phát sinh trước R, vào kho sau R).
	backlog int
	// drain: từ R tới lúc sự kiện tồn cuối cùng vào kho.
	drain time.Duration
	// normalFrom: từ R tới đầu khoảng 10 giây đầu tiên mà mọi khoảng từ đó
	// về sau có độ trễ tới kho p95 ≤ 10 giây; âm khi không có.
	normalFrom time.Duration
	// recovered: phần tồn đã ghi hết và dữ liệu mới đã về mức bình thường.
	recovered bool
	// total: muộn hơn trong drain và normalFrom.
	total time.Duration
}

// computeCatchUp tính bắt kịp từ dữ liệu kho (kế hoạch: "trong 5 phút từ
// lúc phục hồi, xử lý hết phần tồn tại thời điểm đó và đưa độ trễ dữ liệu
// mới về mức bình thường, trong khi các Agent vẫn phát dữ liệu").
//
// Tham số:
//   - store: dòng kho (lần ghi đầu của mỗi ID).
//   - runOf: agent_id → tiến trình, để chọn Agent chịu sự cố.
//   - w:     mốc của bài; R = w.faultEnd.
func computeCatchUp(store []reportStore, runOf map[string]string, w loadWindow) catchUpResult {
	r := w.faultEnd
	var res catchUpResult
	cleared := r // Mốc ghi xong bản cuối của phần tồn; chưa có bản nào thì bằng R.
	buckets := map[int64][]float64{}
	var last int64 = -1
	for _, s := range store {
		if !w.affected(runOf[s.agentID]) {
			continue
		}
		if s.time < r && s.ingest >= r {
			res.backlog++
			cleared = max(cleared, s.ingest)
		}
		if s.time >= r {
			k := (s.time - r) / catchUpBucket.Milliseconds()
			buckets[k] = append(buckets[k], float64(s.ingest-s.time))
			last = max(last, k)
		}
	}
	res.drain = time.Duration(cleared-r) * time.Millisecond
	res.normalFrom = -1
	for k := last; k >= 0; k-- {
		d := newDist(buckets[k])
		if len(d) == 0 {
			continue
		}
		if d.p(0.95) > float64(normalStoreLatency.Milliseconds()) {
			break
		}
		res.normalFrom = time.Duration(k) * catchUpBucket
	}
	res.recovered = res.normalFrom >= 0
	res.total = max(res.drain, res.normalFrom)
	return res
}

// text: thời gian bắt kịp, hoặc lý do chưa bắt kịp.
func (c catchUpResult) text() string {
	if !c.recovered {
		return "chưa về mức bình thường trước khi hết bài"
	}
	return fmtSec(float64(c.total.Milliseconds()))
}

// rateText: số sự kiện tồn ghi được mỗi giây trong thời gian ghi hết phần tồn.
func (c catchUpResult) rateText() string {
	if c.backlog == 0 || c.drain <= 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f sự kiện/giây", float64(c.backlog)/c.drain.Seconds())
}

// normalText: từ lúc phục hồi tới khoảng dữ liệu mới về mức bình thường.
func (c catchUpResult) normalText() string {
	if !c.recovered {
		return "không"
	}
	return "giây " + strconv.FormatFloat(c.normalFrom.Seconds(), 'f', 0, 64)
}

// writeResources ghi bảng CPU, RAM từng container, tải máy chủ và đĩa,
// chỉ tính các lần đo trong thời gian phát.
//
// Tham số:
//   - b:  báo cáo đang dựng.
//   - in: số liệu thô; dùng stats, host, disk và meta (PROJECT để bỏ tiền tố
//     tên container).
//   - w:  mốc của bài; lần đo ngoài [start, end] bị bỏ.
func writeResources(b *strings.Builder, in loadReportInput, w loadWindow) {
	type usage struct {
		cpuSum, cpuMax, memMax float64
		n                      int
	}
	byName := map[string]*usage{}
	var names []string
	prefix := in.meta["PROJECT"] + "-"
	for _, s := range in.stats {
		if s.at < w.start || s.at > w.end {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(s.name, prefix), "-1")
		u := byName[name]
		if u == nil {
			u = &usage{}
			byName[name] = u
			names = append(names, name)
		}
		u.cpuSum += s.cpu
		u.cpuMax = max(u.cpuMax, s.cpu)
		u.memMax = max(u.memMax, s.mem)
		u.n++
	}
	sort.Strings(names)
	b.WriteString("\n## Tài nguyên trong thời gian phát (docker stats mỗi 10 giây)\n\n| Container | CPU trung bình | CPU lớn nhất | RAM lớn nhất |\n| --- | --- | --- | --- |\n")
	var cpuTotal, memTotal float64
	for _, n := range names {
		u := byName[n]
		cpuTotal += u.cpuSum / float64(u.n)
		memTotal += u.memMax
		fmt.Fprintf(b, "| %s | %.1f%% | %.1f%% | %.0f MiB |\n", n, u.cpuSum/float64(u.n), u.cpuMax, u.memMax/(1<<20))
	}
	fmt.Fprintf(b, "| Tổng | %.1f%% | - | %.0f MiB |\n", cpuTotal, memTotal/(1<<20))
	b.WriteString("\nCPU tính theo phần trăm một lõi (100% = một lõi bận).\n")

	var loadSum, loadMax, busySum, busyMax float64
	var minAvail int64 = math.MaxInt64
	var n, busyN int
	var prev *reportHost
	for i := range in.host {
		h := &in.host[i]
		if h.at < w.start || h.at > w.end {
			prev = h
			continue
		}
		loadSum += h.load1
		loadMax = max(loadMax, h.load1)
		minAvail = min(minAvail, h.memAvailableKiB)
		n++
		if prev != nil && h.total > prev.total {
			busy := 100 * (1 - float64(h.idle-prev.idle)/float64(h.total-prev.total))
			busySum += busy
			busyMax = max(busyMax, busy)
			busyN++
		}
		prev = h
	}
	if n > 0 {
		fmt.Fprintf(b, "\nMáy chủ: tải 1 phút trung bình %.2f, lớn nhất %.2f", loadSum/float64(n), loadMax)
		if busyN > 0 {
			fmt.Fprintf(b, "; CPU bận trung bình %.1f%%, lớn nhất %.1f%% của %s CPU", busySum/float64(busyN), busyMax, in.meta["HOST_CPUS"])
		}
		fmt.Fprintf(b, "; RAM còn trống ít nhất %.1f GiB. Số đo gồm cả tiến trình khác trên máy chủ.\n", float64(minAvail)/(1<<20))
	}

	type span struct{ first, last, peak int64 }
	disks := map[string]*span{}
	var diskNames []string
	for _, d := range in.disk {
		s := disks[d.name]
		if s == nil {
			s = &span{first: d.kib}
			disks[d.name] = s
			diskNames = append(diskNames, d.name)
		}
		s.last = d.kib
		s.peak = max(s.peak, d.kib)
	}
	if len(diskNames) > 0 {
		b.WriteString("\n| Dữ liệu trên đĩa | Đầu bài | Cuối bài | Lớn nhất |\n| --- | --- | --- | --- |\n")
		for _, name := range diskNames {
			s := disks[name]
			fmt.Fprintf(b, "| %s | %.1f MiB | %.1f MiB | %.1f MiB |\n", name, float64(s.first)/1024, float64(s.last)/1024, float64(s.peak)/1024)
		}
	}
}

// loadReportConfig là cấu hình lệnh load-report.
type loadReportConfig struct {
	// Dir: thư mục kết quả của một bài (scripts/lab-load.sh).
	Dir string `env:"EDR_AGENT_SIM_LOAD_REPORT_DIR,required"`
}

// cmdLoadReport: tính số đo của một bài từ kết quả thô, ghi report.md.
const cmdLoadReport = "load-report"

// runLoadReport là lệnh con load-report: in report.md ra stdout.
//
// Tham số:
//   - ctx:    không dùng (lệnh chỉ đọc tệp).
//   - stdout: nơi in báo cáo.
//
// Trả lỗi đọc tệp, lỗi ghi, hoặc lỗi khi có phép kiểm không đạt.
func runLoadReport(_ context.Context, stdout io.Writer) error {
	var cfg loadReportConfig
	if err := config.Load(&cfg); err != nil {
		return err
	}
	r, err := LoadReport(cfg.Dir)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(stdout, r.Markdown); err != nil {
		return err
	}
	var failed []string
	for _, c := range r.Checks {
		if !c.Pass {
			failed = append(failed, c.Name)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("bài %s không đạt: %s", r.Test, strings.Join(failed, "; "))
	}
	return nil
}
