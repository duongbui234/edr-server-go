package agentsim

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// policyBacklog: số PolicyUpdate chờ áp trong một phiên. Gateway đúng chỉ đẩy một frame cho mỗi lần
// lệch nên không bao giờ dồn tới đây; quá số này thì frame bị bỏ, server chưa thấy báo cáo sẽ gửi lại.
const policyBacklog = 16

// PolicySupport bật việc nhận policy và quét theo lịch của máy giả lập (Config.Policy). Mọi trường
// có thể để nil: khi đó Agent làm đúng mục 24 của LLD 9.3 và không báo gì ra ngoài.
type PolicySupport struct {
	// Zone trả múi giờ của Máy, hỏi lại ở mỗi lần xét lịch vì người dùng đổi được lúc Agent đang chạy.
	// nil thì dùng múi giờ hệ thống.
	Zone func() *time.Location
	// Wall là đồng hồ Windows, người dùng chỉnh được; chỉ dùng khi chưa biết giờ server. nil thì dùng
	// Config.Clock. Tách khỏi Config.Clock vì chỉnh giờ không làm sai thời gian đã trôi.
	Wall func() time.Time
	// Fail cho Agent đóng vai không áp được một mục: trả lý do phải báo, hoặc UNSPECIFIED để áp bình
	// thường. Gọi khi đã ghi hết mà chưa commit, nên mục luôn trở về bản cũ.
	Fail func(uplinkv1.PolicySection) uplinkv1.PolicyFailure
	// DropReport trả true để bỏ báo cáo sắp gửi, như mạng làm mất nó.
	DropReport func() bool
	// Step được gọi ở từng bước áp một mục, để dừng Agent đúng lúc đó.
	Step func(PolicyStep)
	// OnPolicy nhận kết quả của từng mục, sau khi đã gửi hoặc bỏ báo cáo.
	OnPolicy func(PolicyEvent)
	// OnSchedule nhận từng bước của lần quét theo lịch.
	OnSchedule func(ScheduleEvent)
}

// PolicyStep là một mốc trong lúc áp một mục policy.
type PolicyStep string

const (
	PolicyChecked   PolicyStep = "checked"   // Đã kiểm băm và giải mã, chưa ghi gì.
	PolicyWritten   PolicyStep = "written"   // Đã ghi trong giao dịch, chưa commit: chết ở đây thì còn bản cũ.
	PolicyCommitted PolicyStep = "committed" // Đã commit, chưa báo: chết ở đây thì đã là bản mới.
)

// PolicyEvent là kết quả áp một mục của một PolicyUpdate.
type PolicyEvent struct {
	Section   uplinkv1.PolicySection // Mục.
	Digest    []byte                 // Chuỗi băm server gửi.
	Result    string                 // applied, unchanged (đã dùng đúng nội dung này từ trước) hoặc failed.
	Failure   uplinkv1.PolicyFailure // Lý do; UNSPECIFIED khi không lỗi.
	UpdateSeq uint32                 // Số của PolicyUpdate trong stream.
	Reported  bool                   // PolicyReport đã giao cho kết nối.
	At        time.Time              // Giờ Máy ngay sau khi gửi hoặc bỏ báo cáo.
}

// ScheduleEvent là một bước của lần quét theo lịch.
type ScheduleEvent struct {
	Day     string            // Ngày địa phương của kỳ, "2026-12-29".
	State   string            // due (tới kỳ), started, finished, failed hoặc abandoned (bị ngắt hai lần nên bỏ).
	Attempt int               // Lần bắt đầu thứ mấy của kỳ này; 0 khi chưa bắt đầu.
	Mode    uplinkv1.ScanMode // Kiểu quét.
	ScanID  string            // Mã lần quét; chỉ có khi finished.
}

// policySection là cách Agent xử lý một mục. Bài thử thêm mục giả.
type policySection struct {
	// prepare kiểm và giải mã nội dung, không ghi gì. Trả hàm ghi phần riêng của mục trong giao dịch
	// lưu nội dung; lỗi thì mục báo INVALID_CONTENT.
	prepare func(content []byte) (save func(context.Context, *sql.Tx) error, err error)

	// Ba trường sau dành cho mục giữ nội dung ở nơi khác thay cho tệp SQLite (phiên bản Agent, 06.21 mục 8.1). Có store thì
	// không dùng prepare.

	// store kiểm rồi ghi nội dung; beforeCommit chạy khi đã kiểm mà chưa ghi, lỗi của nó bỏ lần ghi. Trả lỗi bọc
	// errInvalidContent khi nội dung sai khuôn; lỗi khác báo STORAGE.
	store func(ctx context.Context, content []byte, beforeCommit func() error) error
	// digest trả chuỗi băm của nội dung đang dùng; nil khi chưa có.
	digest func() []byte
	// reported được gọi khi báo cáo nói mục này đã áp xong đã giao cho kết nối.
	reported func()
}

// errInvalidContent: policySection.store không đọc được nội dung server gửi.
var errInvalidContent = errors.New("nội dung policy sai khuôn")

// policyAgent nhận policy cho một máy giả lập. Sống qua nhiều phiên: mỗi phiên có một goroutine gọi
// handle, và hai phiên không bao giờ chồng nhau (Session.Close chờ goroutine đó).
type policyAgent struct {
	support  *PolicySupport
	st       *State       // Nội dung và chuỗi băm đang dùng.
	time     *machineTime // Giờ để biết kỳ quét nào đã qua khi nhận lịch.
	clock    Clock        // Giờ ghi vào PolicyEvent.
	log      *slog.Logger
	changed  func() // Báo bên chạy lịch là vừa có nội dung mới; nil khi không có ai chạy lịch.
	sections map[uplinkv1.PolicySection]policySection

	mu sync.Mutex
	// failed: bản áp không được gần nhất của từng mục, để Hello và mọi báo cáo sau còn nói tới. Chỉ
	// trong bộ nhớ: đĩa đầy thì không ghi được, và khởi động lại thì server luôn gửi lại mục đang lệch.
	failed map[uplinkv1.PolicySection]*uplinkv1.PolicySectionStatus
}

// newPolicyAgent dựng bên nhận policy. cfg.Policy phải khác nil.
//
// Tham số:
//   - cfg:     Policy, Clock và Log; có Files thì khai thêm ba mục về tệp.
//   - st:      tệp trạng thái của máy.
//   - at:      giờ server ước lượng, dùng chung với bên chạy lệnh.
//   - changed: gọi sau khi một mục đổi nội dung; nil được.
func newPolicyAgent(cfg Config, st *State, at *machineTime, changed func()) *policyAgent {
	p := &policyAgent{
		support: cfg.Policy, st: st, time: at, clock: cfg.clock(), log: cfg.logger(), changed: changed,
		failed: map[uplinkv1.PolicySection]*uplinkv1.PolicySectionStatus{},
	}
	p.sections = map[uplinkv1.PolicySection]policySection{
		uplinkv1.PolicySection_POLICY_SECTION_SCAN_SCHEDULE: {prepare: p.prepareSchedule},
	}
	if cfg.Files != nil { // Agent Đợt 2 không khai ba mục này nên không bao giờ nhận chúng.
		p.sections[uplinkv1.PolicySection_POLICY_SECTION_SCAN_EXCLUSIONS] = policySection{prepare: prepareFileSection(parseExclusions)}
		p.sections[uplinkv1.PolicySection_POLICY_SECTION_APP_BLOCKS] = policySection{prepare: prepareFileSection(parseBlocks)}
		p.sections[uplinkv1.PolicySection_POLICY_SECTION_FILE_EXCEPTIONS] = policySection{prepare: prepareFileSection(parseExceptions)}
	}
	if cfg.upgrader != nil { // Agent không biết tự nâng cấp thì không khai mục này, và server ghi "Agent chưa hỗ trợ".
		p.sections[uplinkv1.PolicySection_POLICY_SECTION_AGENT_VERSION] = cfg.upgrader.section()
	}
	if cfg.content != nil { // Như trên, với bộ nhận diện.
		p.sections[uplinkv1.PolicySection_POLICY_SECTION_CONTENT] = cfg.content.section()
	}
	return p
}

// digests đọc chuỗi băm của mọi mục đang dùng, từ tệp trạng thái và từ các mục tự giữ nội dung. Trả lỗi khi đọc tệp lỗi.
func (p *policyAgent) digests(ctx context.Context) (map[uplinkv1.PolicySection][]byte, error) {
	using, err := p.st.policyDigests(ctx)
	if err != nil {
		return nil, err
	}
	for section, handling := range p.sections {
		if handling.digest != nil {
			using[section] = handling.digest()
		}
	}
	return using, nil
}

// prepareSchedule là policySection.prepare của lịch quét: ghi kèm kỳ gần nhất đã qua là đã xử lý, nên
// kỳ qua trước lúc nhận lịch không bị quét bù (Đ14).
func (p *policyAgent) prepareSchedule(content []byte) (func(context.Context, *sql.Tx) error, error) {
	schedule, err := parseSchedule(content)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, tx *sql.Tx) error {
		now, _ := p.time.localNow() // PolicyUpdate chỉ tới sau HelloResult nên đây là giờ server.
		return writePeriod(ctx, tx, startingPeriod(schedule, now))
	}, nil
}

// statuses trả tình trạng mọi mục Agent hỗ trợ, cho Hello và PolicyReport. Chuỗi băm đọc từ đĩa, nên
// nói đúng bản sẽ dùng sau khi khởi động lại. Trả lỗi khi đọc tệp lỗi.
func (p *policyAgent) statuses(ctx context.Context) ([]*uplinkv1.PolicySectionStatus, error) {
	applied, err := p.digests(ctx)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []*uplinkv1.PolicySectionStatus
	for _, section := range slices.Sorted(maps.Keys(p.sections)) {
		status := &uplinkv1.PolicySectionStatus{Section: section, AppliedDigest: applied[section]}
		if f := p.failed[section]; f != nil {
			status.FailedDigest, status.Failure, status.Detail = f.GetFailedDigest(), f.GetFailure(), f.GetDetail()
		}
		out = append(out, status)
	}
	return out, nil
}

// handle áp một PolicyUpdate rồi trả lời nó (bước 1–4). Luôn trả lời, kể cả khi nội dung đã có sẵn hay
// mọi mục đều lỗi: server dựa vào báo cáo để biết mục nào còn lệch.
//
// Tham số:
//   - ctx:    không nên huỷ theo stream, để mục đang ghi dở được ghi trọn.
//   - update: frame vừa nhận.
//   - send:   gửi PolicyReport trên đúng stream đã nhận update. Lỗi thì thôi: phiên đã hỏng, và Hello
//     của phiên sau nói lại bản đang dùng.
func (p *policyAgent) handle(ctx context.Context, update *uplinkv1.PolicyUpdate, send func(*uplinkv1.PolicyReport) error) {
	var events []PolicyEvent
	for _, content := range update.GetSections() {
		if _, known := p.sections[content.GetSection()]; !known {
			// Server mới hơn Agent. Báo cáo chỉ kể mục Agent hỗ trợ, nên server biết mục này không được áp.
			p.log.WarnContext(ctx, "bỏ mục policy Agent chưa hỗ trợ", "section", content.GetSection())
			continue
		}
		result, failure, err := p.apply(ctx, content)
		if err != nil {
			p.log.WarnContext(ctx, "không áp được mục policy, giữ bản cũ", "section", content.GetSection(), "failure", failure, "err", err)
		}
		p.remember(content, failure, err)
		events = append(events, PolicyEvent{
			Section: content.GetSection(), Digest: content.GetDigest(), Result: result, Failure: failure, UpdateSeq: update.GetUpdateSeq(),
		})
	}
	reported := p.report(ctx, update.GetUpdateSeq(), send)
	for _, event := range events {
		if told := p.sections[event.Section].reported; told != nil && reported && event.Result != policyFailed {
			told()
		}
	}
	if p.support.OnPolicy == nil {
		return
	}
	for _, event := range events {
		event.Reported, event.At = reported, p.clock.Now()
		p.support.OnPolicy(event)
	}
}

// Các giá trị của PolicyEvent.Result.
const (
	policyApplied   = "applied"
	policyUnchanged = "unchanged"
	policyFailed    = "failed"
)

// apply kiểm, giải mã và ghi một mục (bước 2, 3). Mục khác không bị ảnh hưởng.
//
// Trả policyApplied hoặc policyUnchanged khi Agent đang dùng đúng nội dung này. Trả policyFailed kèm lý
// do và lỗi khi không áp được; đĩa còn nguyên bản cũ.
func (p *policyAgent) apply(ctx context.Context, content *uplinkv1.PolicySectionContent) (string, uplinkv1.PolicyFailure, error) {
	if sum := sha256.Sum256(content.GetContent()); !bytes.Equal(sum[:], content.GetDigest()) {
		return policyFailed, uplinkv1.PolicyFailure_POLICY_FAILURE_INVALID_CONTENT, errors.New("chuỗi băm không khớp nội dung")
	}
	section := p.sections[content.GetSection()]
	var save func(context.Context, *sql.Tx) error
	if section.store == nil {
		var err error
		if save, err = section.prepare(content.GetContent()); err != nil {
			return policyFailed, uplinkv1.PolicyFailure_POLICY_FAILURE_INVALID_CONTENT, err
		}
	}
	p.step(PolicyChecked)
	using, err := p.digests(ctx)
	if err != nil {
		return policyFailed, uplinkv1.PolicyFailure_POLICY_FAILURE_STORAGE, err
	}
	if bytes.Equal(using[content.GetSection()], content.GetDigest()) {
		// Đúng nội dung đang dùng: không ghi gì, để kỳ đang chờ hay đang quét dở không bị đặt lại (bước 8).
		return policyUnchanged, uplinkv1.PolicyFailure_POLICY_FAILURE_UNSPECIFIED, nil
	}
	played := uplinkv1.PolicyFailure_POLICY_FAILURE_UNSPECIFIED // Lý do của vai lỗi, nếu Agent đang đóng vai.
	beforeCommit := func() error {
		p.step(PolicyWritten)
		if p.support.Fail != nil {
			played = p.support.Fail(content.GetSection())
		}
		if played != uplinkv1.PolicyFailure_POLICY_FAILURE_UNSPECIFIED {
			return fmt.Errorf("máy giả lập đóng vai lỗi %s", played)
		}
		return nil
	}
	if section.store != nil {
		err = section.store(ctx, content.GetContent(), beforeCommit)
	} else {
		err = p.st.savePolicySection(ctx, content, save, beforeCommit)
	}
	switch {
	case played != uplinkv1.PolicyFailure_POLICY_FAILURE_UNSPECIFIED:
		return policyFailed, played, err
	case errors.Is(err, errInvalidContent):
		return policyFailed, uplinkv1.PolicyFailure_POLICY_FAILURE_INVALID_CONTENT, err
	case err != nil:
		return policyFailed, uplinkv1.PolicyFailure_POLICY_FAILURE_STORAGE, err
	}
	p.step(PolicyCommitted)
	if p.changed != nil {
		p.changed()
	}
	return policyApplied, uplinkv1.PolicyFailure_POLICY_FAILURE_UNSPECIFIED, nil
}

// step gọi PolicySupport.Step nếu có.
func (p *policyAgent) step(at PolicyStep) {
	if p.support.Step != nil {
		p.support.Step(at)
	}
}

// remember ghi nhớ bản áp không được để báo cáo, hoặc xoá lỗi cũ khi mục vừa áp được.
func (p *policyAgent) remember(content *uplinkv1.PolicySectionContent, failure uplinkv1.PolicyFailure, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err == nil {
		delete(p.failed, content.GetSection())
		return
	}
	p.failed[content.GetSection()] = &uplinkv1.PolicySectionStatus{
		FailedDigest: content.GetDigest(), // Đúng chuỗi server gửi, để nó nhận ra bản nào lỗi.
		Failure:      failure,
		Detail:       cutRunes(err.Error(), commandDetailRunes),
	}
}

// report gửi PolicyReport trả lời update_seq là seq. Trả true khi báo cáo đã giao cho kết nối.
func (p *policyAgent) report(ctx context.Context, seq uint32, send func(*uplinkv1.PolicyReport) error) bool {
	sections, err := p.statuses(ctx)
	if err != nil {
		// Không biết đang dùng bản nào thì im: server thấy còn lệch và gửi lại.
		p.log.WarnContext(ctx, "chưa báo cáo được policy", "update_seq", seq, "err", err)
		return false
	}
	if p.support.DropReport != nil && p.support.DropReport() {
		return false
	}
	if err := send(&uplinkv1.PolicyReport{Sections: sections, UpdateSeq: seq}); err != nil {
		p.log.WarnContext(ctx, "phiên đóng trước khi gửi báo cáo policy", "update_seq", seq, "err", err)
		return false
	}
	return true
}
