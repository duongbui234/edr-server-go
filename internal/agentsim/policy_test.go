package agentsim

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// scheduleSection là mục duy nhất của Đợt 2; hai mục sau là mục giả để thử nhiều mục cùng lúc.
const (
	scheduleSection = uplinkv1.PolicySection_POLICY_SECTION_SCAN_SCHEDULE
	fakeSectionA    = uplinkv1.PolicySection(2)
	fakeSectionB    = uplinkv1.PolicySection(3)
)

// Tên ngắn cho các lý do lỗi.
const (
	noFailure      = uplinkv1.PolicyFailure_POLICY_FAILURE_UNSPECIFIED
	invalidContent = uplinkv1.PolicyFailure_POLICY_FAILURE_INVALID_CONTENT
	storageFailure = uplinkv1.PolicyFailure_POLICY_FAILURE_STORAGE
	engineFailure  = uplinkv1.PolicyFailure_POLICY_FAILURE_ENGINE
)

// digestOf trả SHA-256 của content, phiên bản của một mục.
func digestOf(content []byte) []byte {
	sum := sha256.Sum256(content)
	return sum[:]
}

// sectionOf dựng một mục của PolicyUpdate với chuỗi băm đúng.
func sectionOf(section uplinkv1.PolicySection, content []byte) *uplinkv1.PolicySectionContent {
	return &uplinkv1.PolicySectionContent{Section: section, Digest: digestOf(content), Content: content}
}

// policyLab chạy policyAgent trên một tệp trạng thái thật, không cần phiên.
type policyLab struct {
	t      *testing.T
	path   string
	st     *State
	agent  *policyAgent
	events []PolicyEvent
}

// newPolicyLab mở tệp trạng thái ở path (tạo nếu chưa có) và dựng bên nhận policy với support.
func newPolicyLab(t *testing.T, path string, support PolicySupport) *policyLab {
	t.Helper()
	l := &policyLab{t: t, path: path}
	st, err := OpenState(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })
	l.st = st
	support.Zone = func() *time.Location { return time.UTC }
	support.OnPolicy = func(e PolicyEvent) { l.events = append(l.events, e) }
	cfg := Config{Policy: &support, Log: slog.New(slog.DiscardHandler)}
	l.agent = newPolicyAgent(cfg, st, newMachineTime(cfg.clock(), cfg.Policy), nil)
	return l
}

// update giao một PolicyUpdate và trả báo cáo, nil khi Agent không gửi.
func (l *policyLab) update(seq uint32, sections ...*uplinkv1.PolicySectionContent) *uplinkv1.PolicyReport {
	l.t.Helper()
	var report *uplinkv1.PolicyReport
	l.agent.handle(l.t.Context(), &uplinkv1.PolicyUpdate{UpdateSeq: seq, Sections: sections},
		func(r *uplinkv1.PolicyReport) error { report = r; return nil })
	return report
}

// requireStatus kiểm tình trạng một mục: bản đang dùng, bản lỗi và lý do.
func requireStatus(t *testing.T, got *uplinkv1.PolicySectionStatus, section uplinkv1.PolicySection, applied, failed []byte, failure uplinkv1.PolicyFailure) {
	t.Helper()
	require.Equal(t, section, got.GetSection())
	require.Equal(t, applied, got.GetAppliedDigest(), "bản đang dùng")
	require.Equal(t, failed, got.GetFailedDigest(), "bản áp không được")
	require.Equal(t, failure, got.GetFailure())
	require.Equal(t, failure != noFailure, len(got.GetDetail()) > 0, "có lỗi thì có lời giải thích")
}

// Luôn trả lời bằng đúng update_seq và mọi mục đang hỗ trợ, kể cả khi nội dung đã có sẵn, bản gửi là bản
// cũ từng dùng, hay chỉ có mục lạ (bước 1, 4).
func TestPolicyAlwaysAnswers(t *testing.T) {
	l := newPolicyLab(t, filepath.Join(t.TempDir(), "agent.db"), PolicySupport{})
	old, latest := scheduleContent(t, "12:30", weekdays), scheduleContent(t, "02:00", []uint32{7})
	for i, step := range []struct {
		content *uplinkv1.PolicySectionContent
		applied []byte
		result  string
	}{
		{sectionOf(scheduleSection, old), old, "applied"},
		{sectionOf(scheduleSection, old), old, "unchanged"},
		{sectionOf(scheduleSection, latest), latest, "applied"},
		{sectionOf(scheduleSection, old), old, "applied"}, // Server lùi về bản sao cũ: không so mới cũ.
		{sectionOf(uplinkv1.PolicySection(99), latest), old, ""},
		{sectionOf(scheduleSection, nil), nil, "applied"}, // Lịch trống cũng là một bản, có chuỗi băm.
	} {
		seq := uint32(i + 1) // #nosec G115 -- vài phần tử.
		l.events = nil
		report := l.update(seq, step.content)
		require.Equal(t, seq, report.GetUpdateSeq())
		require.Len(t, report.GetSections(), 1, "chỉ kể mục Agent hỗ trợ")
		requireStatus(t, report.GetSections()[0], scheduleSection, digestOf(step.applied), nil, noFailure)
		if step.result == "" {
			require.Empty(t, l.events)
			continue
		}
		require.Len(t, l.events, 1)
		require.Equal(t, step.result, l.events[0].Result)
		require.True(t, l.events[0].Reported)
		require.Equal(t, seq, l.events[0].UpdateSeq)
	}
}

// Mục lỗi giữ bản cũ và nêu lý do; lần áp được sau đó xoá lỗi (bước 2).
func TestPolicyFailureKeepsOldContent(t *testing.T) {
	old, latest := scheduleContent(t, "12:30", weekdays), scheduleContent(t, "02:00", []uint32{7})
	corrupt := sectionOf(scheduleSection, latest)
	corrupt.Content = old
	garbage := sectionOf(scheduleSection, []byte{0xff, 0xff})
	played := noFailure // Lý do Agent đang đóng vai.
	diskFull := func(l *policyLab, on bool) {
		query := `DROP TRIGGER disk_full`
		if on {
			query = `CREATE TRIGGER disk_full BEFORE UPDATE ON scan_period BEGIN SELECT RAISE(ABORT, 'đĩa đầy'); END`
		}
		_, err := l.st.db.ExecContext(t.Context(), query)
		require.NoError(t, err)
	}
	for _, tt := range []struct {
		name    string
		content *uplinkv1.PolicySectionContent
		before  func(*policyLab)
		after   func(*policyLab)
		failure uplinkv1.PolicyFailure
	}{
		{name: "băm không khớp", content: corrupt, failure: invalidContent},
		{name: "không giải mã được", content: garbage, failure: invalidContent},
		{name: "chuỗi băm sai độ dài", content: &uplinkv1.PolicySectionContent{Section: scheduleSection, Digest: []byte{1}, Content: latest}, failure: invalidContent},
		{name: "đĩa đầy", content: sectionOf(scheduleSection, latest), failure: storageFailure,
			before: func(l *policyLab) { diskFull(l, true) }, after: func(l *policyLab) { diskFull(l, false) }},
		{name: "đóng vai đĩa đầy", content: sectionOf(scheduleSection, latest), failure: storageFailure,
			before: func(*policyLab) { played = storageFailure }, after: func(*policyLab) { played = noFailure }},
		{name: "đóng vai bộ phận thực thi từ chối", content: sectionOf(scheduleSection, latest), failure: engineFailure,
			before: func(*policyLab) { played = engineFailure }, after: func(*policyLab) { played = noFailure }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := newPolicyLab(t, filepath.Join(t.TempDir(), "agent.db"),
				PolicySupport{Fail: func(uplinkv1.PolicySection) uplinkv1.PolicyFailure { return played }})
			l.update(1, sectionOf(scheduleSection, old))
			if tt.before != nil {
				tt.before(l)
			}
			report := l.update(2, tt.content)
			if tt.after != nil {
				tt.after(l)
			}
			requireStatus(t, report.GetSections()[0], scheduleSection, digestOf(old), tt.content.GetDigest(), tt.failure)
			require.Equal(t, "failed", l.events[1].Result)
			require.Equal(t, tt.failure, l.events[1].Failure)

			// Lỗi còn được kể trong Hello của phiên sau, tới khi áp được một bản.
			statuses, err := l.agent.statuses(t.Context())
			require.NoError(t, err)
			requireStatus(t, statuses[0], scheduleSection, digestOf(old), tt.content.GetDigest(), tt.failure)
			report = l.update(3, sectionOf(scheduleSection, latest))
			requireStatus(t, report.GetSections()[0], scheduleSection, digestOf(latest), nil, noFailure)
		})
	}
}

// Ba mục trong một PolicyUpdate, một mục lỗi: hai mục kia vẫn lên bản mới, và mục lỗi giữ bản cũ. Đợt 2
// chỉ có lịch quét nên hai mục còn lại là mục giả (LLD 9.3 mục 29).
func TestPolicySectionsAreIndependent(t *testing.T) {
	rejectBad := policySection{prepare: func(content []byte) (func(context.Context, *sql.Tx) error, error) {
		if string(content) == "hỏng" {
			return nil, errors.New("nội dung hỏng")
		}
		return func(context.Context, *sql.Tx) error { return nil }, nil
	}}
	schedule := scheduleContent(t, "12:30", weekdays)
	for _, tt := range []struct {
		name string
		bad  uplinkv1.PolicySection // Mục nhận nội dung hỏng.
	}{{"mục đầu lỗi", scheduleSection}, {"mục giữa lỗi", fakeSectionA}, {"mục cuối lỗi", fakeSectionB}} {
		t.Run(tt.name, func(t *testing.T) {
			l := newPolicyLab(t, filepath.Join(t.TempDir(), "agent.db"), PolicySupport{})
			l.agent.sections[fakeSectionA], l.agent.sections[fakeSectionB] = rejectBad, rejectBad
			content := map[uplinkv1.PolicySection][]byte{scheduleSection: schedule, fakeSectionA: []byte("a"), fakeSectionB: []byte("b")}
			content[tt.bad] = []byte("hỏng")
			order := []uplinkv1.PolicySection{scheduleSection, fakeSectionA, fakeSectionB}
			var sections []*uplinkv1.PolicySectionContent
			for _, section := range order {
				sections = append(sections, sectionOf(section, content[section]))
			}
			report := l.update(1, sections...)
			require.Len(t, report.GetSections(), len(order))
			for i, section := range order {
				if section == tt.bad {
					requireStatus(t, report.GetSections()[i], section, nil, digestOf(content[section]), invalidContent)
				} else {
					requireStatus(t, report.GetSections()[i], section, digestOf(content[section]), nil, noFailure)
				}
			}
		})
	}
}

// Agent bị giết ở từng bước lúc áp policy: chép nguyên ba tệp SQLite đúng lúc đó rồi mở bản chép, như lần
// khởi động sau thấy đĩa. Lần nào cũng dùng trọn bản cũ hoặc trọn bản mới: nội dung, chuỗi băm và kỳ đã xử
// lý luôn đi cùng nhau (bước 3).
func TestPolicySurvivesKillAtEveryStep(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.db")
	copies := map[PolicyStep]string{}
	var order []PolicyStep
	recording := false
	l := newPolicyLab(t, path, PolicySupport{Step: func(step PolicyStep) {
		if !recording {
			return
		}
		order = append(order, step)
		copies[step] = filepath.Join(dir, string(step)+".db")
		copyState(t, path, copies[step])
	}})
	old, latest := scheduleContent(t, "12:30", everyDay), scheduleContent(t, "00:00", everyDay)
	l.update(1, sectionOf(scheduleSection, old))
	// Kỳ đang quét dở của lịch cũ: bản mới phải xoá nó, bản cũ phải còn nguyên.
	_, err := l.st.db.ExecContext(t.Context(), `UPDATE scan_period SET starts = 1, done = 0`)
	require.NoError(t, err)
	recording = true
	l.update(2, sectionOf(scheduleSection, latest))
	require.Equal(t, []PolicyStep{PolicyChecked, PolicyWritten, PolicyCommitted}, order)

	for step, want := range map[PolicyStep][]byte{PolicyChecked: old, PolicyWritten: old, PolicyCommitted: latest} {
		t.Run(string(step), func(t *testing.T) {
			require.NoError(t, VerifyState(t.Context(), copies[step]))
			after := newPolicyLab(t, copies[step], PolicySupport{})
			statuses, err := after.agent.statuses(t.Context())
			require.NoError(t, err)
			requireStatus(t, statuses[0], scheduleSection, digestOf(want), nil, noFailure)
			var (
				content []byte
				starts  int
				done    bool
			)
			require.NoError(t, after.st.db.QueryRowContext(t.Context(), `
				SELECT s.content, p.starts, p.done FROM policy_section s JOIN scan_period p`).Scan(&content, &starts, &done))
			require.Equal(t, want, content)
			require.Equal(t, string(want) == string(latest), done, "kỳ đã xử lý đi cùng đúng lịch của nó")
			require.Equal(t, done, starts == 0)
			// Server thấy lệch thì gửi lại, và lần này áp được.
			report := after.update(1, sectionOf(scheduleSection, latest))
			requireStatus(t, report.GetSections()[0], scheduleSection, digestOf(latest), nil, noFailure)
		})
	}
}

// policyFrame dựng frame PolicyUpdate mang một lịch.
func policyFrame(seq uint32, content []byte) *uplinkv1.GatewayFrame {
	return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_PolicyUpdate{PolicyUpdate: &uplinkv1.PolicyUpdate{
		UpdateSeq: seq, Sections: []*uplinkv1.PolicySectionContent{sectionOf(scheduleSection, content)},
	}}}
}

// policySession là vai Gateway trong một phiên của policyGateway.
//
// Tham số:
//   - n:      phiên thứ mấy, đếm từ 1.
//   - hello:  Hello của Agent.
//   - stream: đã trả HelloResult.
type policySession func(n int, hello *uplinkv1.Hello, stream uplinkv1.AgentSession_ConnectServer) error

// policyAgentOn đăng ký một Agent với cổng giả chạy kịch bản script. Khác sessionAgent ở chỗ kịch bản
// thấy cả Hello, và HelloResult mang giờ server.
func policyAgentOn(t *testing.T, script policySession) (Config, Identity, *State) {
	t.Helper()
	g := newSessionGateway(t, nil)
	g.mu.Lock()
	g.connect = func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
		first, err := stream.Recv()
		if err != nil {
			return err
		}
		if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_HelloResult{
			HelloResult: &uplinkv1.HelloResult{ServerTimeUnixMs: time.Now().UnixMilli()},
		}}); err != nil {
			return err
		}
		return script(n, first.GetHello(), stream)
	}
	g.mu.Unlock()
	return agentOf(t, g)
}

// policyReports trả Ack cho mọi lô và chuyển mọi PolicyReport vào reports, tới khi Agent đóng phiên.
func policyReports(stream uplinkv1.AgentSession_ConnectServer, reports chan<- *uplinkv1.PolicyReport) error {
	for {
		f, err := stream.Recv()
		if errors.Is(err, io.EOF) || stream.Context().Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		if r := f.GetPolicyReport(); r != nil {
			reports <- r
		}
		if b := f.GetBatch(); b != nil {
			if err := stream.Send(ackOf(b)); err != nil {
				return err
			}
		}
	}
}

// Phiên đầu: Agent khai hỗ trợ mà chưa có bản nào, nhận hai PolicyUpdate liền sau HelloResult và trả lời
// từng cái theo thứ tự. Nối lại thì Hello nói đúng bản đang dùng.
func TestPolicyOverSession(t *testing.T) {
	hellos, reports, closing := make(chan *uplinkv1.Hello, 4), make(chan *uplinkv1.PolicyReport, 16), make(chan struct{})
	first, second := scheduleContent(t, "12:30", weekdays), scheduleContent(t, "02:00", []uint32{7})
	cfg, id, st := policyAgentOn(t, func(n int, hello *uplinkv1.Hello, stream uplinkv1.AgentSession_ConnectServer) error {
		hellos <- hello
		if n > 1 {
			return policyReports(stream, reports)
		}
		for i, content := range [][]byte{first, second} {
			if err := stream.Send(policyFrame(uint32(i+1), content)); err != nil { // #nosec G115 -- hai phần tử.
				return err
			}
		}
		go func() { _ = policyReports(stream, reports) }()
		<-closing
		return stream.Send(closedFrame(uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN, time.Millisecond))
	})
	cfg.Policy = &PolicySupport{}
	cfg.Commands = &CommandSupport{Scan: longScan(1)}
	clock := newManualClock()
	cfg.Clock = clock
	stop, done := startHold(t, cfg, id, st)

	hello := receive(t, hellos)
	require.Len(t, hello.GetPolicySections(), 1)
	requireStatus(t, hello.GetPolicySections()[0], scheduleSection, nil, nil, noFailure)
	for i, content := range [][]byte{first, second} {
		report := receive(t, reports)
		require.EqualValues(t, i+1, report.GetUpdateSeq())
		requireStatus(t, report.GetSections()[0], scheduleSection, digestOf(content), nil, noFailure)
	}
	close(closing)
	clock.await(t, time.Second) // Bước đầu của lịch Q34.
	clock.advance(time.Second)
	hello = receive(t, hellos)
	requireStatus(t, hello.GetPolicySections()[0], scheduleSection, digestOf(second), nil, noFailure)
	stop()
	require.NoError(t, receive(t, done))
	requireNoAgentGoroutines(t)
}

// Agent bản cũ: không khai mục nào, và không trả lời PolicyUpdate dù Gateway gửi nhầm. Phiên vẫn chạy.
func TestPolicyUnsupportedAgentStaysSilent(t *testing.T) {
	hellos, reports, batches := make(chan *uplinkv1.Hello, 1), make(chan *uplinkv1.PolicyReport, 1), make(chan holdBatch, 4)
	cfg, id, st := policyAgentOn(t, func(n int, hello *uplinkv1.Hello, stream uplinkv1.AgentSession_ConnectServer) error {
		hellos <- hello
		if err := stream.Send(policyFrame(1, nil)); err != nil {
			return err
		}
		return ackUntil(stream, nil, recordTo(batches, n))
	})
	cfg.Commands = &CommandSupport{Scan: longScan(1)}
	stop, done := startHold(t, cfg, id, st)
	require.Empty(t, receive(t, hellos).GetPolicySections())
	require.Equal(t, uplinkv1.Stream_STREAM_STATUS, receive(t, batches).stream)
	enqueueRecords(t, st, 1)
	require.Equal(t, uplinkv1.Stream_STREAM_TELEMETRY, receive(t, batches).stream)
	stop()
	require.NoError(t, receive(t, done))
	require.Empty(t, reports)
	digests, err := st.policyDigests(t.Context())
	require.NoError(t, err)
	require.Empty(t, digests)
}

// Phiên đứt khi còn PolicyUpdate chưa áp: Hello của phiên sau nói đúng bản trên đĩa, và không mục nào của
// stream cũ được áp sau khi Hello đã gửi (bước 3).
func TestPolicyOfOldSessionIsSettledBeforeHello(t *testing.T) {
	contents := [][]byte{scheduleContent(t, "01:00", everyDay), scheduleContent(t, "02:00", everyDay), scheduleContent(t, "03:00", everyDay)}
	hellos := make(chan *uplinkv1.Hello, 4)
	entered, release := make(chan struct{}, 8), make(chan struct{})
	cfg, id, st := policyAgentOn(t, func(n int, hello *uplinkv1.Hello, stream uplinkv1.AgentSession_ConnectServer) error {
		hellos <- hello
		if n > 1 {
			return ackUntil(stream, nil, func(*uplinkv1.UplinkBatch) {})
		}
		for i, content := range contents {
			if err := stream.Send(policyFrame(uint32(i+1), content)); err != nil { // #nosec G115 -- ba phần tử.
				return err
			}
		}
		<-entered // Agent đang áp dở mục đầu.
		return stream.Send(closedFrame(uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN, time.Millisecond))
	})
	applied := make(chan PolicyEvent, 8)
	cfg.Policy = &PolicySupport{
		OnPolicy: func(e PolicyEvent) { applied <- e },
		Step: func(step PolicyStep) {
			if step == PolicyChecked { // Trước giao dịch: lúc này tệp SQLite còn rảnh cho phần khác của Agent.
				entered <- struct{}{}
				<-release
			}
		},
	}
	cfg.Commands = &CommandSupport{Scan: longScan(1)}
	clock := newManualClock()
	cfg.Clock = clock
	stop, done := startHold(t, cfg, id, st)
	receive(t, hellos)
	// Mục đầu còn đang áp: Agent chưa được bắt đầu chờ nối lại (hẹn giờ 1 giây của lịch Q34). 100 ms giờ
	// thật chỉ để mã sai kịp lộ ra; mã đúng không phụ thuộc máy nhanh hay chậm.
	for early := time.After(100 * time.Millisecond); early != nil; {
		select {
		case d := <-clock.added:
			require.NotEqual(t, time.Second, d, "nối lại khi mục của phiên cũ còn đang áp")
		case <-early:
			early = nil
		}
	}
	close(release)
	clock.await(t, time.Second)
	clock.advance(time.Second)
	hello := receive(t, hellos)
	last := receive(t, applied)
	for len(applied) > 0 {
		last = <-applied
	}
	require.Equal(t, last.Digest, hello.GetPolicySections()[0].GetAppliedDigest())
	stop()
	require.NoError(t, receive(t, done))
	digests, err := st.policyDigests(t.Context())
	require.NoError(t, err)
	require.Equal(t, last.Digest, digests[scheduleSection], "không có gì được áp thêm sau Hello")
}

// Đóng vai mất báo cáo: mục vẫn được áp, server không nhận báo cáo đó, và báo cáo sau vẫn tới.
func TestPolicyDropsOneReport(t *testing.T) {
	reports := make(chan *uplinkv1.PolicyReport, 4)
	first, second := scheduleContent(t, "12:30", weekdays), scheduleContent(t, "02:00", []uint32{7})
	cfg, id, st := policyAgentOn(t, func(_ int, _ *uplinkv1.Hello, stream uplinkv1.AgentSession_ConnectServer) error {
		for i, content := range [][]byte{first, second} {
			if err := stream.Send(policyFrame(uint32(i+1), content)); err != nil { // #nosec G115 -- hai phần tử.
				return err
			}
		}
		return policyReports(stream, reports)
	})
	dropped := false
	events := make(chan PolicyEvent, 4)
	cfg.Policy = &PolicySupport{
		DropReport: func() bool { now := !dropped; dropped = true; return now },
		OnPolicy:   func(e PolicyEvent) { events <- e },
	}
	cfg.Commands = &CommandSupport{Scan: longScan(1)}
	stop, done := startHold(t, cfg, id, st)
	require.EqualValues(t, 2, receive(t, reports).GetUpdateSeq())
	lost, sent := receive(t, events), receive(t, events)
	require.Equal(t, "applied", lost.Result)
	require.False(t, lost.Reported)
	require.True(t, sent.Reported)
	stop()
	require.NoError(t, receive(t, done))
}

// Nhận policy mà không có bộ quét, hay có khu cách ly mà không nhận danh sách ngoại lệ, là cấu hình sai: báo ngay thay vì
// âm thầm bỏ việc.
func TestHoldRefusesPolicyWithoutScanner(t *testing.T) {
	require.ErrorContains(t, Hold(t.Context(), Config{Policy: &PolicySupport{}}, Identity{}, nil, nil), "Config.Commands")
	require.ErrorContains(t, Hold(t.Context(), Config{Commands: &CommandSupport{}, Files: &FileSupport{}}, Identity{}, nil, nil), "Config.Policy")
}

// Lệnh session đi trọn đường từ biến môi trường tới dòng cho script đọc: khai hỗ trợ, áp bản server đẩy và in
// kết quả. Agent bản cũ thì không khai.
func TestSessionCommandReportsPolicy(t *testing.T) {
	content := scheduleContent(t, "12:30", weekdays)
	for _, tt := range []struct {
		name, commands, files, upgrade, content string
		supported                               int // Số mục Agent khai trong Hello.
	}{{"mặc định", "on", "on", "true", "true", 6}, {"Agent chưa nạp bộ nhận diện", "on", "on", "true", "false", 5},
		{"Agent chưa tự nâng cấp", "on", "on", "false", "false", 4}, {"Agent Đợt 2", "on", "off", "false", "false", 1},
		{"Agent bản cũ", "off", "on", "true", "true", 0}} {
		t.Run(tt.name, func(t *testing.T) {
			g := newSessionGateway(t, nil)
			hellos, reports := make(chan *uplinkv1.Hello, 1), make(chan *uplinkv1.PolicyReport, 1)
			g.mu.Lock()
			g.connect = func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
				first, err := stream.Recv()
				if err != nil {
					return err
				}
				hellos <- first.GetHello()
				if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_HelloResult{
					HelloResult: &uplinkv1.HelloResult{ServerTimeUnixMs: time.Now().UnixMilli()},
				}}); err != nil {
					return err
				}
				if len(first.GetHello().GetPolicySections()) > 0 {
					if err := stream.Send(policyFrame(7, content)); err != nil {
						return err
					}
				}
				return policyReports(stream, reports)
			}
			g.mu.Unlock()
			t.Setenv("EDR_AGENT_SIM_GATEWAY_ADDR", g.addr)
			t.Setenv("EDR_AGENT_SIM_CA_FILE", g.caFile)
			t.Setenv("EDR_AGENT_SIM_STATE_FILE", filepath.Join(t.TempDir(), "agent.db"))
			t.Setenv("EDR_AGENT_SIM_ENROLL_TOKEN", "edrenr_token-test-agentsim")
			t.Setenv("EDR_AGENT_SIM_SUPPORTS_UNINSTALL_SECRET", "false")
			t.Setenv("EDR_AGENT_SIM_COMMANDS", tt.commands)
			t.Setenv("EDR_AGENT_SIM_FILES", tt.files)
			t.Setenv("EDR_AGENT_SIM_SUPPORTS_UPGRADE", tt.upgrade)
			t.Setenv("EDR_AGENT_SIM_SUPPORTS_CONTENT", tt.content)

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			output, stdout := io.Pipe()
			lines, done := make(chan string, 16), make(chan error, 1)
			go func() {
				for scanner := bufio.NewScanner(output); scanner.Scan(); {
					lines <- scanner.Text()
				}
			}()
			go func() { done <- Main(ctx, []string{"session"}, stdout) }()
			require.Len(t, receive(t, hellos).GetPolicySections(), tt.supported)
			require.Equal(t, "program version=1.0.0 slot=a trial=false", receive(t, lines))
			seen := []string{receive(t, lines)}
			if tt.supported > 0 {
				require.EqualValues(t, 7, receive(t, reports).GetUpdateSeq())
				seen = append(seen, receive(t, lines)) // Dòng session và dòng policy in từ hai goroutine nên thứ tự không cố định.
				require.Contains(t, strings.Join(seen, "\n"), fmt.Sprintf("policy section=scan_schedule digest=%x result=applied failure=none update_seq=7 reported=true at=", digestOf(content)))
			}
			require.Contains(t, strings.Join(seen, "\n"), "session agent_id=")
			cancel()
			require.NoError(t, receive(t, done))
			require.NoError(t, stdout.Close())
		})
	}
}
