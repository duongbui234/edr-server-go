package agentsim

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
)

// LoadConfig là cấu hình chế độ tải của Agent giả lập (ticket 19 Phase 2,
// kế hoạch "Thử tải Phase 2B", Q30–Q33). Lệnh load đọc từ biến môi trường
// EDR_AGENT_SIM_LOAD_* (LoadCLIConfig).
type LoadConfig struct {
	// Dir: thư mục chứa tệp SQLite của từng Agent (agent-NNN.db) và tệp kết
	// quả thô (agents.csv, acks.csv, samples.csv, pages.csv, policies.csv,
	// downloads.csv) cho load-report.
	Dir string
	// GatewayAddrs: các Agent Gateway để chia phiên, Agent thứ i nối vào địa
	// chỉ i mod n; rỗng thì mọi Agent nối vào Config.GatewayAddr. Đăng ký luôn
	// qua Config.GatewayAddr. Tên trong chứng chỉ vẫn kiểm theo
	// Config.ServerName, nên phải đặt nó khi các địa chỉ khác tên đó.
	GatewayAddrs []string
	// Policy: Agent khai hỗ trợ cả bốn mục policy, áp và báo cáo từng
	// PolicyUpdate, ghi policies.csv. Không quét theo lịch, không đụng tệp nào:
	// bài thử chỉ đo đường phân phối.
	Policy bool
	// Download: cả nhóm cùng tải một gói giữa bài, ghi downloads.csv; nil thì
	// không tải gì.
	Download *LoadDownload
	// Content: mọi Agent nhận và nạp bộ nhận diện như Agent thật, ghi content.csv; nil thì Agent không khai hỗ trợ.
	Content *LoadRollout
	// Agents: số Agent trong tiến trình, dương.
	Agents int
	// FirstIndex: chỉ số của Agent đầu; Agent i có tên Máy LOAD-NNN và tệp
	// agent-NNN.db với NNN = FirstIndex + i. Hai tiến trình của bài ngắt mạng
	// (99 Agent bị ngắt, 1 Agent gửi đều) dùng dải chỉ số khác nhau.
	FirstIndex int
	// Rate: số sự kiện mỗi giây của một Agent, dương (kế hoạch: 2).
	Rate int
	// Window: thời gian gom tối đa trước khi xếp hàng và gửi (kế hoạch: một
	// giây). Bản ghi đầu của một lần gom chờ không quá Window.
	Window time.Duration
	// Duration: thời gian phát sinh sự kiện, tính từ lúc bắt đầu.
	Duration time.Duration
	// Drain: hạn gửi nốt sau khi ngừng phát sinh; hết hạn mà còn bản ghi chưa
	// Ack thì Agent báo lỗi, load-report tính là thiếu.
	Drain time.Duration
	// StartAt: giờ bắt đầu phát sinh; zero thì bắt đầu ngay sau khi mọi Agent
	// đã mở phiên. Bài ngắt mạng đặt cùng giờ cho hai tiến trình.
	StartAt time.Time
	// StatusEvery: chu kỳ gửi Status của mỗi Agent; 0 thì chỉ gửi một Status
	// lúc mở phiên đầu. Agent Management coi số đo quá 90 giây là "Chưa có
	// số liệu", nên lab-load đặt 60 giây.
	StatusEvery time.Duration
	// Seed: hạt giống nội dung (cùng seed cho cùng nội dung, giờ khác).
	Seed uint64
	// EnrollConcurrency: số Agent đăng ký hoặc mở phiên đầu cùng lúc; 0 thì 16.
	EnrollConcurrency int
	// WatchNetwork: bật bộ theo dõi giao diện mạng (networkWatcher) để phát
	// tín hiệu mạng phục hồi (Q46) cho mọi Agent.
	WatchNetwork bool
	// APIURL: gốc URL API Gateway (ví dụ "https://api-gateway:8443"); rỗng
	// thì không hỏi Event Search (không lấy mẫu, không đọc trang).
	APIURL string
	// APIOrigin: EDR_API_GATEWAY_ORIGIN của lab, gửi trong Origin.
	APIOrigin string
	// APIServerName: tên kiểm trong chứng chỉ Console (lab: "localhost").
	APIServerName string
	// APIRootCAs: chứng chỉ Console tin cậy (lab tự ký); nil thì dùng CA hệ thống.
	APIRootCAs *x509.CertPool
	// APIUser, APIPassword: tài khoản chỉ đọc lab-load tạo cho bài thử.
	APIUser, APIPassword string
	// SampleEvery: mỗi Agent lấy mẫu một bản ghi trong mỗi SampleEvery bản
	// ghi, lệch pha theo chỉ số để mẫu rải đều theo thời gian; 0 thì không.
	SampleEvery int
	// MaxPendingSamples: số mẫu đang hỏi tối đa; 0 thì 64.
	MaxPendingSamples int
	// SampleTimeout: hạn hỏi một mẫu tính từ giờ phát sinh; 0 thì 15 phút.
	SampleTimeout time.Duration
	// ProbeGrace: thời gian hỏi tiếp các mẫu còn dở sau khi Agent đã ngừng
	// gửi; 0 thì 2 phút.
	ProbeGrace time.Duration
	// PageEvery: chu kỳ đọc trang 50 dòng trong 24 giờ; 0 thì không đọc.
	PageEvery time.Duration
}

// LoadAgentResult là kết quả của một Agent sau bài thử, cũng là một dòng
// của agents.csv.
type LoadAgentResult struct {
	// Index: chỉ số Agent (LOAD-NNN).
	Index int
	// Hostname: tên Máy gửi trong HostInfo và Status.
	Hostname string
	// AgentID: agent_id do Agent Management cấp.
	AgentID string
	// QueueEpoch: queue_epoch lúc kết thúc, để tính event_id của Agent.
	QueueEpoch []byte
	// Generated: số bản ghi đã phát sinh và xếp hàng (bản ghi thực gửi).
	Generated int64
	// AckedSeq: mốc telemetry đã Ack lúc kết thúc.
	AckedSeq int64
	// Batches: số lô telemetry nhận Ack.
	Batches int
	// Sessions, Retries, Degraded: số phiên đã mở, số lần thử lại theo Q34,
	// số lần báo suy giảm (DeliverReport, cộng mọi lần gửi).
	Sessions, Retries, Degraded int
	// FirstEventAt, LastEventAt: giờ phát sinh của bản ghi đầu và cuối.
	FirstEventAt, LastEventAt time.Time
	// Error: lỗi khiến Agent dừng gửi hoặc phát sinh; rỗng khi không có.
	Error string
	// PolicyDigest: chuỗi băm (hex) của danh sách loại trừ quét trên đĩa lúc
	// kết thúc; rỗng khi chưa áp bản nào hoặc bài không bật Policy.
	PolicyDigest string
}

// LoadSummary là kết quả một lần RunLoad.
type LoadSummary struct {
	// Agents: kết quả từng Agent, theo chỉ số.
	Agents []LoadAgentResult
	// StartedAt: giờ bắt đầu phát sinh.
	StartedAt time.Time
	// Acks, Samples, Pages: số quan sát Ack telemetry, số mẫu và số lần đọc trang.
	Acks, Samples, Pages int
	// Policies: số lần một Agent xử lý xong một mục policy.
	Policies int
	// Downloads: số Agent đã tải xong gói, đúng mã băm.
	Downloads int
}

// ackRow là một Ack telemetry, một dòng của acks.csv.
type ackRow struct {
	agent int            // Chỉ số Agent nhận Ack (cột index của agents.csv).
	obs   AckObservation // Mốc nhận Ack và độ trễ từ lần gửi cuối, lần gửi đầu.
}

// policyRow là một mục policy một Agent vừa xử lý, một dòng của policies.csv.
type policyRow struct {
	agent   int         // Chỉ số Agent.
	gateway string      // Địa chỉ Gateway Agent nối vào.
	event   PolicyEvent // Kết quả áp và giờ gửi báo cáo.
}

// loadAgent là trạng thái chạy của một Agent trong RunLoad.
type loadAgent struct {
	// index, hostname: chỉ số và tên Máy.
	index    int
	hostname string
	// st, id: tệp trạng thái và định danh đã đăng ký.
	st *State
	id Identity
	// cfg: cấu hình nối Gateway riêng của Agent (tên Máy, OnAck, NetworkUp).
	cfg Config
	// sender: vòng gửi giữ phiên suốt bài thử.
	sender *uplinkSender
	// content: bộ sinh nội dung theo seed.
	content *loadContent
	// notify: có bản ghi mới trong hàng đợi; sức chứa 1, không chặn bên gửi tín hiệu.
	notify chan struct{}
	// mu giữ các trường dưới, vì bộ sinh và vòng gửi (OnAck) chạy hai goroutine.
	mu        sync.Mutex
	sampled   map[int64]time.Time // Số được lấy mẫu chưa Ack → giờ phát sinh.
	generated int64               // Số bản ghi telemetry đã sinh và xếp hàng trong bài.
	batches   int                 // Số lô telemetry đã được Ack.
	first     time.Time           // Giờ phát sinh của bản ghi đầu tiên; rỗng khi chưa sinh.
	last      time.Time           // Giờ phát sinh của bản ghi cuối cùng.
	err       error               // Lỗi đầu tiên làm Agent dừng; nil khi chạy hết bài.
}

// loadRun gom quan sát của mọi Agent trong một RunLoad.
type loadRun struct {
	// mu giữ acks, policies và downloads.
	mu        sync.Mutex
	acks      []ackRow
	policies  []policyRow
	downloads []downloadRow // Mỗi Agent một dòng khi bài có Download.
	contents  []contentRow  // Sự kiện bộ nhận diện của mọi Agent khi bài có Content.
	// prober: vòng hỏi mẫu; nil khi không hỏi Event Search.
	prober *sampleProber
}

// RunLoad chạy chế độ tải (kế hoạch "Thử tải Phase 2B", Q33): đăng ký các
// Agent chưa đăng ký, mở phiên cho từng Agent, chờ tới StartAt, rồi mỗi
// Agent phát Rate sự kiện/giây trong Duration với nội dung theo seed và giờ
// phát sinh lấy lúc chạy, gom tối đa Window rồi xếp hàng một lần và gửi trên
// phiên đang mở bằng đúng vòng gửi của Deliver (lịch thử lại Q34, nhịp gửi
// bù, hạn chờ trả lời, hàng đợi đã nghỉ). Thời gian Ack đo bằng đồng hồ đơn
// điệu qua Config.OnAck. Khi APIURL có giá trị, bản ghi lấy mẫu được hỏi
// qua API Gateway mỗi giây sau Ack tới khi tra được, và một vòng khác đọc
// trang 50 dòng trong 24 giờ mỗi PageEvery. Cuối bài, ghi kết quả thô vào Dir.
//
// Tham số:
//   - ctx: huỷ thì dừng mọi Agent; kết quả đã có vẫn được ghi.
//   - cfg: cấu hình nối Gateway chung (địa chỉ, CA, token khi cần đăng ký,
//     ReplyTimeout, Clock); Hostname, OnAck, NetworkUp được đặt riêng cho
//     từng Agent.
//   - lc:  cấu hình bài thử.
//
// Trả kết quả từng Agent (lỗi của một Agent nằm trong LoadAgentResult.Error,
// không dừng Agent khác). Lỗi khi cấu hình sai, mở tệp trạng thái, đăng ký
// hay mở phiên đầu thất bại, hoặc ghi tệp kết quả lỗi.
func RunLoad(ctx context.Context, cfg Config, lc LoadConfig) (LoadSummary, error) {
	if err := lc.validate(); err != nil {
		return LoadSummary{}, err
	}
	agents, err := openLoadAgents(ctx, cfg, lc)
	defer closeLoadAgents(agents)
	if err != nil {
		return LoadSummary{}, err
	}
	clock := cfg.clock()
	run := &loadRun{}
	var lookup eventLookup
	if lc.APIURL != "" {
		probe := newAPIProbe(lc)
		lookup = probe
		run.prober = newSampleProber(probe, clock, orDefault(lc.MaxPendingSamples, 64), orDefaultDuration(lc.SampleTimeout, 15*time.Minute))
	}
	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	var watcher *networkWatcher
	if lc.WatchNetwork {
		watcher = newNetworkWatcher(hasRoutableInterface)
		go watcher.run(watchCtx, clock)
	}
	for i, a := range agents {
		a.cfg = cfg
		if len(lc.GatewayAddrs) > 0 {
			a.cfg.GatewayAddr = lc.GatewayAddrs[i%len(lc.GatewayAddrs)]
		}
		if lc.Policy {
			a.cfg.Policy = &PolicySupport{OnPolicy: run.onPolicy(a)}
			a.cfg.Files = &FileSupport{} // Để khai thêm ba mục về tệp; vòng gửi của bài tải không chạy khu cách ly.
			a.cfg.policy = newPolicyAgent(a.cfg, a.st, newMachineTime(clock, a.cfg.Policy), nil)
		}
		if lc.Content != nil {
			// Trước OpenSession: phiên đọc cfg.content và cfg.policy để khai hỗ trợ và nhận nội dung.
			if err := run.openContent(ctx, a, *lc.Content, clock); err != nil {
				return LoadSummary{}, fmt.Errorf("%s: mở bộ nhận diện: %w", a.hostname, err)
			}
			defer a.cfg.content.close() // Chạy sau stopContent bên dưới, vì defer đi ngược.
		}
		a.cfg.Hostname = a.hostname // Status cập nhật tên Máy theo Agent.
		a.cfg.OnAck = run.onAck(a)
		if watcher != nil {
			a.cfg.NetworkUp = watcher.subscribe()
		}
		a.sender = newUplinkSender(a.cfg, a.id, a.st)
	}
	// Bộ nhận diện chạy từ trước khi mở phiên tới sau lần gửi cuối: bản cũ phải được nạp xong trong quãng làm nền.
	stopContent := startContent(ctx, agents)
	defer stopContent()
	// Mở phiên đầu (gửi phần hàng đợi còn sót và một Status) trước giờ bắt
	// đầu, để bắt tay TLS của mọi Agent không rơi vào thời gian đo.
	if err := forEachLimited(ctx, agents, orDefault(lc.EnrollConcurrency, 16), func(a *loadAgent) error {
		return a.sender.send(ctx, true)
	}); err != nil {
		return LoadSummary{}, fmt.Errorf("mở phiên đầu: %w", err)
	}
	if wait := lc.StartAt.Sub(clock.Now()); !lc.StartAt.IsZero() && wait > 0 {
		select {
		case <-ctx.Done():
			return LoadSummary{}, ctx.Err()
		case <-clock.After(wait):
		}
	}

	start := clock.Now()
	genEnd := start.Add(lc.Duration)
	// Mọi lần gửi dừng ở hạn này, kể cả lần đang thử lại theo lịch Q34.
	sendCtx, cancelSend := context.WithDeadline(ctx, genEnd.Add(lc.Drain))
	defer cancelSend()
	var wg sync.WaitGroup
	for _, a := range agents {
		genDone := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			defer close(genDone)
			if err := a.generate(sendCtx, clock, start, genEnd, lc); err != nil {
				a.fail(fmt.Errorf("phát sinh: %w", err))
			}
		}()
		go func() {
			defer wg.Done()
			defer a.sender.close()
			if err := a.deliver(sendCtx, clock, genDone, lc.StatusEvery); err != nil {
				a.fail(fmt.Errorf("gửi: %w", err))
			}
		}()
		if lc.Download != nil {
			wg.Go(func() {
				// Lỗi nằm trong row, không gọi a.fail: tải hỏng không có nghĩa là mất sự kiện.
				row := a.download(sendCtx, clock, start, *lc.Download)
				run.mu.Lock()
				defer run.mu.Unlock()
				run.downloads = append(run.downloads, row)
			})
		}
	}
	probeDone := make(chan struct{})
	stopProbe := make(chan struct{})
	var pages []pageSample
	go func() {
		defer close(probeDone)
		if run.prober == nil {
			return
		}
		var pageWG sync.WaitGroup
		if lc.PageEvery > 0 {
			pageWG.Add(1)
			go func() {
				defer pageWG.Done()
				pages = readPages(sendCtx, lookup, clock, genEnd, lc.PageEvery)
			}()
		}
		run.prober.run(ctx, stopProbe, orDefaultDuration(lc.ProbeGrace, 2*time.Minute))
		pageWG.Wait()
	}()
	wg.Wait()
	close(stopProbe)
	<-probeDone
	stopContent() // Trước khi đọc run.contents.

	summary := LoadSummary{StartedAt: start, Pages: len(pages)}
	var samples []probeSample
	if run.prober != nil {
		samples = run.prober.results()
	}
	summary.Samples = len(samples)
	for _, a := range agents {
		res, err := a.result(ctx)
		if err != nil {
			return summary, err
		}
		summary.Agents = append(summary.Agents, res)
	}
	run.mu.Lock()
	acks, policies, downloads, contents := run.acks, run.policies, run.downloads, run.contents
	run.mu.Unlock()
	summary.Acks, summary.Policies = len(acks), len(policies)
	for _, row := range downloads {
		if row.err == nil {
			summary.Downloads++
		}
	}
	if err := writeLoadFiles(lc.Dir, summary.Agents, acks, samples, pages, policies, downloads); err != nil {
		return summary, err
	}
	if err := writeContentEvents(lc.Dir, contents); err != nil {
		return summary, err
	}
	return summary, nil
}

// EnrollLoadAgents đăng ký các Agent của bài thử chưa đăng ký (lệnh
// load-enroll), để lab-load dựng xong 100 Agent trước khi bắt đầu đo và hai
// tiến trình của bài ngắt mạng bắt đầu cùng giờ.
//
// Tham số:
//   - ctx: huỷ thì dừng giữa chừng; Agent đã đăng ký vẫn giữ trong tệp.
//   - cfg: cấu hình nối Gateway, có token đăng ký.
//   - lc:  cấu hình bài thử (Dir, Agents, FirstIndex, EnrollConcurrency).
//
// Trả số Agent đã có định danh; lỗi khi cấu hình sai, mở tệp hay đăng ký lỗi.
func EnrollLoadAgents(ctx context.Context, cfg Config, lc LoadConfig) (int, error) {
	if err := lc.validate(); err != nil {
		return 0, err
	}
	agents, err := openLoadAgents(ctx, cfg, lc)
	closeLoadAgents(agents)
	if err != nil {
		return 0, err
	}
	return len(agents), nil
}

// validate kiểm cấu hình bài thử, báo lỗi theo tên biến môi trường.
func (lc LoadConfig) validate() error {
	switch {
	case lc.Dir == "":
		return errors.New("EDR_AGENT_SIM_LOAD_DIR không được rỗng")
	case lc.Agents <= 0:
		return fmt.Errorf("EDR_AGENT_SIM_LOAD_AGENTS = %d, phải dương", lc.Agents)
	case lc.FirstIndex < 0:
		return fmt.Errorf("EDR_AGENT_SIM_LOAD_FIRST_INDEX = %d, không được âm", lc.FirstIndex)
	case lc.Rate <= 0:
		return fmt.Errorf("EDR_AGENT_SIM_LOAD_RATE = %d, phải dương", lc.Rate)
	case lc.Window <= 0:
		return fmt.Errorf("EDR_AGENT_SIM_LOAD_WINDOW = %s, phải dương", lc.Window)
	case lc.Duration < 0 || lc.Drain < 0:
		return errors.New("EDR_AGENT_SIM_LOAD_DURATION và EDR_AGENT_SIM_LOAD_DRAIN không được âm")
	// Hai điều kiện tách riêng để thông báo chỉ nêu đúng biến bị sai.
	case lc.SampleEvery < 0:
		return fmt.Errorf("EDR_AGENT_SIM_LOAD_SAMPLE_EVERY = %d, không được âm", lc.SampleEvery)
	case lc.Download != nil && (lc.Download.After < 0 || lc.Download.Spread < 0):
		return errors.New("EDR_AGENT_SIM_LOAD_DOWNLOAD_AFTER và EDR_AGENT_SIM_LOAD_DOWNLOAD_SPREAD không được âm")
	case lc.PageEvery < 0:
		return fmt.Errorf("EDR_AGENT_SIM_LOAD_PAGE_INTERVAL = %s, không được âm", lc.PageEvery)
	case lc.APIURL != "" && (lc.APIOrigin == "" || lc.APIUser == "" || lc.APIPassword == ""):
		return errors.New("hỏi Event Search cần EDR_AGENT_SIM_LOAD_API_ORIGIN, EDR_AGENT_SIM_LOAD_API_USER và EDR_AGENT_SIM_LOAD_API_PASSWORD")
	}
	return nil
}

// openLoadAgents mở tệp trạng thái và đăng ký (nếu chưa) từng Agent, tối đa
// EnrollConcurrency Agent cùng lúc. Gateway giới hạn 60 lượt đăng ký mới mỗi
// phút mỗi IP; Agent bị RATE_LIMITED chờ theo RetryInfo (enrollWithRetry).
//
// Tham số:
//   - ctx: huỷ thì dừng.
//   - cfg: cấu hình nối Gateway và token.
//   - lc:  cấu hình bài thử.
//
// Trả các Agent đã mở (phía gọi đóng bằng closeLoadAgents, kể cả khi lỗi);
// lỗi đầu tiên khi mở tệp hay đăng ký.
func openLoadAgents(ctx context.Context, cfg Config, lc LoadConfig) ([]*loadAgent, error) {
	if err := os.MkdirAll(lc.Dir, 0o700); err != nil {
		return nil, fmt.Errorf("tạo thư mục bài thử: %w", err)
	}
	agents := make([]*loadAgent, lc.Agents)
	for i := range agents {
		index := lc.FirstIndex + i
		content, err := newLoadContent(lc.Seed, index)
		if err != nil {
			return nil, err
		}
		agents[i] = &loadAgent{
			index:    index,
			hostname: fmt.Sprintf("LOAD-%03d", index),
			content:  content,
			notify:   make(chan struct{}, 1),
			sampled:  map[int64]time.Time{},
		}
	}
	err := forEachLimited(ctx, agents, orDefault(lc.EnrollConcurrency, 16), func(a *loadAgent) error {
		st, err := OpenState(ctx, filepath.Join(lc.Dir, fmt.Sprintf("agent-%03d.db", a.index)))
		if err != nil {
			return err
		}
		a.st = st
		enrollCfg := cfg
		enrollCfg.Hostname = a.hostname
		enrollCfg.MachineGUID = "" // Mỗi Agent một Máy riêng, GUID tự sinh.
		a.id, _, err = EnsureEnrolled(ctx, enrollCfg, st)
		if err != nil {
			return fmt.Errorf("%s: %w", a.hostname, err)
		}
		return nil
	})
	return agents, err
}

// closeLoadAgents đóng tệp trạng thái của các Agent đã mở.
func closeLoadAgents(agents []*loadAgent) {
	for _, a := range agents {
		if a != nil && a.st != nil {
			_ = a.st.Close()
		}
	}
}

// forEachLimited chạy fn cho từng Agent, tối đa limit lời gọi cùng lúc.
//
// Tham số:
//   - ctx:    huỷ thì không bắt đầu lời gọi mới.
//   - agents: các Agent.
//   - limit:  số lời gọi đồng thời tối đa, dương.
//   - fn:     việc cho một Agent.
//
// Trả lỗi đầu tiên (các lời gọi đang chạy vẫn chạy hết); ctx.Err() khi huỷ.
func forEachLimited(ctx context.Context, agents []*loadAgent, limit int, fn func(*loadAgent) error) error {
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	slots := make(chan struct{}, limit)
	for _, a := range agents {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return ctx.Err()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			if err := fn(a); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}

// onAck trả hàm Config.OnAck của Agent a: ghi Ack telemetry và chuyển các
// mẫu đã được Ack sang vòng hỏi Event Search.
//
// Tham số:
//   - a: Agent sở hữu phiên gọi hàm.
func (r *loadRun) onAck(a *loadAgent) func(AckObservation) {
	return func(o AckObservation) {
		// Status không phải sự kiện; chỉ lô telemetry vào số đo Ack (Q31).
		if o.Stream != uplinkv1.Stream_STREAM_TELEMETRY {
			return
		}
		r.mu.Lock()
		r.acks = append(r.acks, ackRow{agent: a.index, obs: o})
		r.mu.Unlock()
		a.mu.Lock()
		a.batches++
		var ready []probeSample
		for seq, at := range a.sampled {
			if seq <= o.AckedSeq {
				ready = append(ready, probeSample{Agent: a.index, Seq: seq, EventAt: at, AckedAt: o.At})
				delete(a.sampled, seq)
			}
		}
		a.mu.Unlock()
		// Không có mẫu tới hạn thì không đọc tệp trạng thái: hàm chạy trên
		// goroutine gửi của phiên, mỗi lô một lần.
		if r.prober == nil || len(ready) == 0 {
			return
		}
		epoch, err := a.st.QueueEpoch(context.Background())
		if err != nil {
			return // Tệp lỗi: Agent sẽ tự báo lỗi ở lần ghi sau; bỏ mẫu.
		}
		for _, s := range ready {
			s.EventID = rawcontract.EventID(a.id.AgentID, epoch, int32(uplinkv1.Stream_STREAM_TELEMETRY), s.Seq)
			r.prober.submit(s)
		}
	}
}

// onPolicy trả hàm PolicySupport.OnPolicy của Agent a: ghi lại lần áp kèm
// Gateway mà Agent nối vào.
func (r *loadRun) onPolicy(a *loadAgent) func(PolicyEvent) {
	return func(e PolicyEvent) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.policies = append(r.policies, policyRow{agent: a.index, gateway: a.cfg.GatewayAddr, event: e})
	}
}

// generate phát Rate sự kiện/giây từ start tới end (không tính end), gom
// tối đa Window rồi xếp hàng một lần và báo vòng gửi.
//
// Tham số:
//   - ctx:   huỷ thì dừng (lỗi ctx.Err() chỉ trả khi chưa tới end).
//   - clock: đồng hồ của bài thử.
//   - start, end: khoảng phát sinh.
//   - lc:    Rate, Window, SampleEvery, Agents.
//
// Trả nil khi đã phát hết; lỗi xếp hàng (tệp lỗi, hàng đợi đầy) hay ctx.
func (a *loadAgent) generate(ctx context.Context, clock Clock, start, end time.Time, lc LoadConfig) error {
	interval := time.Second / time.Duration(lc.Rate)
	next := start
	var (
		items   [][]byte
		times   []time.Time
		flushAt time.Time // Hạn gom của lần gom đang mở.
	)
	for {
		due := next
		if len(items) > 0 && flushAt.Before(due) {
			due = flushAt
		}
		if len(items) == 0 && !next.Before(end) {
			return nil
		}
		if wait := due.Sub(clock.Now()); wait > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-clock.After(wait):
			}
		}
		now := clock.Now()
		// Hết hạn gom hoặc đã hết giờ phát sinh: xếp hàng trước khi sinh tiếp,
		// để bản ghi đầu của lần gom không chờ quá Window.
		if len(items) > 0 && (!now.Before(flushAt) || !next.Before(end)) {
			if err := a.enqueue(ctx, items, times, lc); err != nil {
				return err
			}
			items, times = nil, nil
			continue
		}
		item, err := a.content.next(now)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			flushAt = now.Add(lc.Window)
		}
		items = append(items, item)
		times = append(times, now)
		next = next.Add(interval)
	}
}

// enqueue xếp một lần gom vào hàng đợi, ghi số được lấy mẫu và báo vòng gửi.
//
// Tham số:
//   - ctx:   huỷ thì bỏ giao dịch.
//   - items: bản ghi đã mã hoá; times: giờ phát sinh tương ứng.
//   - lc:    SampleEvery và Agents để chọn mẫu.
//
// Trả lỗi của State.Enqueue.
func (a *loadAgent) enqueue(ctx context.Context, items [][]byte, times []time.Time, lc LoadConfig) error {
	first, _, err := a.st.Enqueue(ctx, uplinkv1.Stream_STREAM_TELEMETRY, items)
	if err != nil {
		return err
	}
	a.mu.Lock()
	if a.generated == 0 {
		a.first = times[0]
	}
	a.generated += int64(len(items))
	a.last = times[len(times)-1]
	if lc.SampleEvery > 0 {
		// Lệch pha theo chỉ số: các Agent lấy mẫu ở những số khác nhau nên
		// mẫu rải đều theo thời gian thay vì dồn vào cùng một giây.
		phase := int64(a.index * lc.SampleEvery / max(lc.Agents, 1) % lc.SampleEvery)
		for i := range items {
			if seq := first + int64(i); (seq+phase)%int64(lc.SampleEvery) == 0 {
				a.sampled[seq] = times[i]
			}
		}
	}
	a.mu.Unlock()
	select {
	case a.notify <- struct{}{}:
	default: // Đã có tín hiệu chờ: lần gửi tới sẽ gửi cả phần này.
	}
	return nil
}

// deliver gửi hàng đợi mỗi khi có bản ghi mới, trên phiên giữ suốt bài thử,
// gửi Status mỗi statusEvery, và gửi nốt một lần khi bộ sinh đã dừng.
//
// Tham số:
//   - ctx:         hạn của mọi lần gửi (hết giờ phát sinh + Drain).
//   - clock:       đồng hồ để tính chu kỳ Status.
//   - genDone:     đóng khi bộ sinh đã xếp hàng lần cuối.
//   - statusEvery: chu kỳ Status; 0 thì không gửi thêm.
//
// Trả nil khi đã gửi hết sau khi bộ sinh dừng; lỗi vĩnh viễn của vòng gửi
// hoặc ctx.Err() khi hết hạn.
func (a *loadAgent) deliver(ctx context.Context, clock Clock, genDone <-chan struct{}, statusEvery time.Duration) error {
	lastStatus := clock.Now() // Phiên đầu vừa gửi một Status.
	for {
		final, contentChanged := false, false
		select {
		case <-a.cfg.content.changes(): // Vừa nạp xong: gửi Status ngay như Hold. nil khi bài không có Content.
			contentChanged = true
		case <-a.notify:
		case <-genDone:
			final = true
		case <-ctx.Done():
			return ctx.Err()
		}
		withStatus := contentChanged || (statusEvery > 0 && clock.Now().Sub(lastStatus) >= statusEvery)
		if err := a.sender.send(ctx, withStatus); err != nil {
			return err
		}
		if withStatus {
			lastStatus = clock.Now()
		}
		if final {
			return nil
		}
	}
}

// fail ghi lỗi đầu tiên của Agent.
func (a *loadAgent) fail(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err == nil {
		a.err = err
	}
}

// result đọc kết quả cuối của Agent từ tệp trạng thái và bộ đếm.
//
// Tham số:
//   - ctx: huỷ thì bỏ lần đọc.
//
// Trả kết quả; lỗi khi đọc tệp trạng thái lỗi.
func (a *loadAgent) result(ctx context.Context) (LoadAgentResult, error) {
	progress, err := a.st.Progress(context.WithoutCancel(ctx), uplinkv1.Stream_STREAM_TELEMETRY)
	if err != nil {
		return LoadAgentResult{}, err
	}
	epoch, err := a.st.QueueEpoch(context.WithoutCancel(ctx))
	if err != nil {
		return LoadAgentResult{}, err
	}
	digests, err := a.st.policyDigests(context.WithoutCancel(ctx))
	if err != nil {
		return LoadAgentResult{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	res := LoadAgentResult{
		Index: a.index, Hostname: a.hostname, AgentID: a.id.AgentID, QueueEpoch: epoch,
		Generated: a.generated, AckedSeq: progress.AckedSeq, Batches: a.batches,
		FirstEventAt: a.first, LastEventAt: a.last,
		PolicyDigest: hex.EncodeToString(digests[uplinkv1.PolicySection_POLICY_SECTION_SCAN_EXCLUSIONS]),
	}
	if a.sender != nil {
		res.Sessions, res.Retries, res.Degraded = a.sender.report.Sessions, a.sender.report.Retries, a.sender.report.Degraded
	}
	if a.err != nil {
		res.Error = a.err.Error()
	}
	return res, nil
}

// readPages đọc trang 50 dòng trong 24 giờ mỗi every tới end (kế hoạch Q31).
//
// Tham số:
//   - ctx:    huỷ thì dừng.
//   - lookup: client API.
//   - clock:  đồng hồ đo thời gian đọc.
//   - end:    hết giờ phát sinh; không đọc thêm sau mốc này.
//   - every:  chu kỳ đọc, dương.
//
// Trả mọi lần đọc, kể cả lần lỗi (Err khác rỗng).
func readPages(ctx context.Context, lookup eventLookup, clock Clock, end time.Time, every time.Duration) []pageSample {
	var out []pageSample
	for {
		select {
		case <-ctx.Done():
			return out
		case <-clock.After(every):
		}
		started := clock.Now()
		if !started.Before(end) {
			return out
		}
		// Hạn 30 giây: trần thời gian truy vấn của API (Q25–Q26).
		reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		items, err := lookup.page(reqCtx, started.Add(-24*time.Hour), started, 50)
		cancel()
		s := pageSample{StartedAt: started, Elapsed: clock.Now().Sub(started), Items: items}
		if err != nil {
			s.Err = err.Error()
		}
		out = append(out, s)
	}
}

// newAPIProbe dựng client API Gateway từ cấu hình bài thử.
func newAPIProbe(lc LoadConfig) *apiProbe {
	return &apiProbe{
		base: lc.APIURL, origin: lc.APIOrigin, user: lc.APIUser, password: lc.APIPassword,
		client: &http.Client{
			// Hạn của một yêu cầu; vòng hỏi đặt hạn riêng cho từng lần đọc trang.
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				// Proxy: nil — client trong mạng Compose nối thẳng API Gateway.
				TLSClientConfig: &tls.Config{
					RootCAs:    lc.APIRootCAs,    // Chứng chỉ Console tự ký của lab.
					ServerName: lc.APIServerName, // Chứng chỉ cấp cho localhost, khác tên service.
					MinVersion: tls.VersionTLS12,
				},
				MaxIdleConnsPerHost: 4, // Hai vòng hỏi dùng lại kết nối, không bắt tay mỗi lần.
			},
		},
	}
}

// orDefault trả v, hoặc def khi v không dương.
func orDefault(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

// orDefaultDuration trả v, hoặc def khi v không dương.
func orDefaultDuration(v, def time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return def
}

// writeLoadFiles ghi kết quả thô của bài thử vào dir, mỗi tệp một bảng CSV
// có dòng tiêu đề; giờ là mili giây Unix, thời lượng là micro giây (Ack) hoặc
// mili giây (mẫu, trang).
//
// Tham số:
//   - dir:      thư mục bài thử.
//   - agents:   kết quả từng Agent → agents.csv.
//   - acks:     Ack telemetry → acks.csv.
//   - samples:  mẫu Event Search → samples.csv.
//   - pages:    lần đọc trang → pages.csv.
//   - policies: lần áp policy → policies.csv.
//   - downloads: lần tải gói → downloads.csv.
//
// Trả lỗi ghi tệp đầu tiên.
func writeLoadFiles(dir string, agents []LoadAgentResult, acks []ackRow, samples []probeSample, pages []pageSample, policies []policyRow, downloads []downloadRow) error {
	ms := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return strconv.FormatInt(t.UnixMilli(), 10)
	}
	tables := map[string][][]string{
		"agents.csv": {{"index", "hostname", "agent_id", "queue_epoch", "generated", "acked_seq", "batches", "sessions", "retries", "degraded", "first_event_ms", "last_event_ms", "error", "policy_digest"}},
		// first_elapsed_us ở cuối: load-report đọc tệp cũ không có cột này.
		"acks.csv":    {{"agent", "ack_ms", "elapsed_us", "first_seq", "records", "first_elapsed_us"}},
		"samples.csv": {{"agent", "seq", "event_id", "event_ms", "acked_ms", "visible_ms", "latency_ms", "polls", "errors", "status"}},
		"pages.csv":   {{"started_ms", "elapsed_ms", "items", "error"}},
		// result và reported như dòng "policy" của lệnh session; at_ms là giờ gửi báo cáo.
		"policies.csv": {{"agent", "gateway", "digest", "result", "reported", "at_ms"}},
		// finished_ms rỗng khi Agent chưa tải xong; busy là số lần nhận 503.
		"downloads.csv": {{"agent", "started_ms", "finished_ms", "bytes", "attempts", "busy", "busy_wait_ms", "broken", "error"}},
	}
	for _, a := range agents {
		tables["agents.csv"] = append(tables["agents.csv"], []string{
			strconv.Itoa(a.Index), a.Hostname, a.AgentID, hex.EncodeToString(a.QueueEpoch),
			strconv.FormatInt(a.Generated, 10), strconv.FormatInt(a.AckedSeq, 10), strconv.Itoa(a.Batches),
			strconv.Itoa(a.Sessions), strconv.Itoa(a.Retries), strconv.Itoa(a.Degraded),
			ms(a.FirstEventAt), ms(a.LastEventAt), a.Error, a.PolicyDigest,
		})
	}
	for _, r := range acks {
		tables["acks.csv"] = append(tables["acks.csv"], []string{
			strconv.Itoa(r.agent), ms(r.obs.At), strconv.FormatInt(r.obs.Elapsed.Microseconds(), 10),
			strconv.FormatInt(r.obs.FirstSeq, 10), strconv.Itoa(r.obs.Records),
			strconv.FormatInt(r.obs.FirstElapsed.Microseconds(), 10), // Từ lần gửi đầu (ngưỡng Q33).
		})
	}
	for _, s := range samples {
		latency := ""
		if !s.VisibleAt.IsZero() {
			latency = strconv.FormatInt(s.VisibleAt.Sub(s.EventAt).Milliseconds(), 10)
		}
		tables["samples.csv"] = append(tables["samples.csv"], []string{
			strconv.Itoa(s.Agent), strconv.FormatInt(s.Seq, 10), s.EventID, ms(s.EventAt), ms(s.AckedAt), ms(s.VisibleAt),
			latency, strconv.Itoa(s.Polls), strconv.Itoa(s.Errors), s.Status,
		})
	}
	for _, p := range pages {
		tables["pages.csv"] = append(tables["pages.csv"], []string{
			ms(p.StartedAt), strconv.FormatInt(p.Elapsed.Milliseconds(), 10), strconv.Itoa(p.Items), p.Err,
		})
	}
	for _, p := range policies {
		tables["policies.csv"] = append(tables["policies.csv"], []string{
			strconv.Itoa(p.agent), p.gateway, hex.EncodeToString(p.event.Digest), p.event.Result,
			strconv.FormatBool(p.event.Reported), ms(p.event.At),
		})
	}
	for _, d := range downloads {
		var failure string
		if d.err != nil {
			failure = d.err.Error()
		}
		tables["downloads.csv"] = append(tables["downloads.csv"], []string{
			strconv.Itoa(d.agent), ms(d.started), ms(d.finished), strconv.FormatInt(d.bytes, 10), strconv.Itoa(d.attempts),
			strconv.Itoa(d.busy), strconv.FormatInt(d.busyWait.Milliseconds(), 10), strconv.Itoa(d.broken), failure,
		})
	}
	for name, rows := range tables {
		if err := writeCSV(filepath.Join(dir, name), rows); err != nil {
			return err
		}
	}
	return nil
}

// writeCSV ghi rows vào path (tạo mới hoặc ghi đè), quyền chỉ chủ đọc ghi.
func writeCSV(path string, rows [][]string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) // #nosec G304 -- đường dẫn trong thư mục bài thử
	if err != nil {
		return fmt.Errorf("tạo %s: %w", path, err)
	}
	w := csv.NewWriter(f)
	if err := w.WriteAll(rows); err != nil {
		_ = f.Close()
		return fmt.Errorf("ghi %s: %w", path, err)
	}
	return f.Close()
}
