package agentsim

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// scanLog ghi mọi bản ghi luồng SCAN cổng giả nhận được.
type scanLog struct {
	mu    sync.Mutex
	items []*scanv1.ScanItemV1
	seqs  []int64           // Số của từng bản ghi, cùng thứ tự.
	other []uplinkv1.Stream // Luồng của các lô khác SCAN.
}

// add đọc một lô vào sổ. Lô không đọc được thì không ghi gì; bài thử thấy thiếu bản ghi.
func (l *scanLog) add(b *uplinkv1.UplinkBatch) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if b.GetStream() != uplinkv1.Stream_STREAM_SCAN {
		l.other = append(l.other, b.GetStream())
		return
	}
	var batch scanv1.ScanBatchV1
	if proto.Unmarshal(b.GetPayload(), &batch) != nil {
		return
	}
	for i, item := range batch.GetEvents() {
		l.items = append(l.items, item)
		l.seqs = append(l.seqs, b.GetFirstSeq()+int64(i))
	}
}

// uninstalls trả các tin gỡ đã nhận cùng số của chúng, và các luồng khác đã nhận lô.
func (l *scanLog) uninstalls() (events []*scanv1.ScanItemV1, seqs []int64, other []uplinkv1.Stream) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, item := range l.items {
		if item.GetUninstallEvent() != nil {
			events, seqs = append(events, item), append(seqs, l.seqs[i])
		}
	}
	return events, seqs, slices.Clone(l.other)
}

// uninstallLab là một Agent đã đăng ký với cổng giả, giữ bí mật 1, sẵn sàng gỡ.
type uninstallLab struct {
	t     *testing.T
	g     *fakeGateway
	id    Identity
	st    *State
	cfg   Config
	clock *manualClock
	log   *scanLog
	// runUntil là giờ của lab mà run cho đồng hồ chạy tới rồi đứng; nil thì đồng hồ còn đứng yên. Bài thử đặt nó.
	runUntil atomic.Pointer[time.Time]
}

// newUninstallLab dựng uninstallLab.
//
// Tham số:
//   - accepts: Gateway nhận tin gỡ; false là Gateway cuối Đợt 3.
//   - script:  việc cổng làm sau HelloResult; nil thì Ack mọi lô và ghi vào log.
func newUninstallLab(t *testing.T, accepts bool, script connectScript) *uninstallLab {
	t.Helper()
	l := &uninstallLab{t: t, clock: newManualClock(), log: &scanLog{}}
	if script == nil {
		script = func(_ int, stream uplinkv1.AgentSession_ConnectServer) error { return ackUntil(stream, nil, l.log.add) }
	}
	l.g = helloGateway(t, func(int, *uplinkv1.Hello) *uplinkv1.HelloResult {
		return &uplinkv1.HelloResult{AcceptsUninstallEvent: accepts}
	}, script)
	l.cfg, l.id, l.st = agentOf(t, l.g)
	l.cfg.Clock = l.clock
	skipSync(t, l.st)
	require.NoError(t, l.st.saveSecret(t.Context(), l.id.AgentID, 1, 0, secretOf(1)))
	return l
}

// expiry là giờ hết hạn của mã mà authorized dùng.
func (l *uninstallLab) expiry() time.Time {
	return l.clock.Now().Add(time.Hour).Truncate(time.Minute)
}

// authorized trả bộ gỡ đã nhận đúng mã.
func (l *uninstallLab) authorized() *Uninstaller {
	l.t.Helper()
	u, err := NewUninstaller(l.t.Context(), l.cfg, l.st)
	require.NoError(l.t, err)
	require.NoError(l.t, u.Authorize(l.t.Context(), codeFor(l.t, secretOf(1), l.id.AgentID, l.expiry())))
	return u
}

// run cho đồng hồ của lab tự chạy nhanh tới giờ ở runUntil, cho các ca phải chờ hết 30 giây.
//
// Cứ 10ms thật không ai hẹn giờ mới thì đồng hồ nhảy 250ms, nên 30 giây của lab mất khoảng 1,2 giây thật. Tới runUntil thì
// đồng hồ đứng: phần việc sau hạn (đóng phiên, ghi kết quả) tốn giờ thật, để đồng hồ chạy tiếp thì máy bận đổi vài trăm ms
// đó thành nhiều giây của lab và làm bài đỏ dù bộ gỡ đúng. Đứng yên quá 10 giây thật là bộ gỡ đang chờ một hẹn giờ mà đồng
// hồ này không tới: cho nhảy một giờ để bài đỏ ở phép kiểm giờ thay vì treo.
func (l *uninstallLab) run() {
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		idle := 0 // Số nhịp 10ms đồng hồ đã đứng yên.
		for {
			select {
			case <-stop:
				return
			case <-l.clock.added:
			case <-time.After(10 * time.Millisecond):
				if end := l.runUntil.Load(); end != nil && l.clock.Now().Before(*end) {
					l.clock.advance(250 * time.Millisecond)
				} else if idle++; idle > 1000 {
					l.clock.advance(time.Hour)
				}
			}
		}
	}()
	l.t.Cleanup(func() { close(stop); <-done })
}

// requireGone kiểm tệp trạng thái ở path đã mất hẳn.
func requireGone(t *testing.T, path string) {
	t.Helper()
	for _, suffix := range stateFileSuffixes {
		_, err := os.Stat(path + suffix)
		require.ErrorIs(t, err, fs.ErrNotExist, "còn tệp%s", suffix)
	}
}

// Gỡ khi có mạng: server nhận đúng một tin gỡ mang giờ hết hạn của mã vừa dùng và giờ của Máy, Agent không gửi nốt
// telemetry, rồi không còn gì trên đĩa.
func TestUninstallReportsThenRemovesEverything(t *testing.T) {
	l := newUninstallLab(t, true, nil)
	enqueueRecords(t, l.st, 3)
	l.cfg.ClockOffset = -time.Minute
	report, err := l.authorized().Remove(t.Context())
	require.NoError(t, err)
	require.Equal(t, UninstallReport{AgentID: l.id.AgentID, Outcome: UninstallAcked}, report)

	events, _, other := l.log.uninstalls()
	require.Len(t, events, 1)
	require.Equal(t, l.expiry().UnixMilli(), events[0].GetUninstallEvent().GetCodeExpiresAtUnixMs())
	require.Equal(t, uint32(1), events[0].GetUninstallEvent().GetCodeVersion())
	require.Equal(t, l.clock.Now().Add(-time.Minute).UnixMilli(), events[0].GetEventTimeUnixMs())
	require.Empty(t, other, "chỉ gửi luồng SCAN")
	requireGone(t, l.st.path)
	requireNoAgentGoroutines(t)
}

// Server có thể áp tin gỡ và thu hồi chứng chỉ trước khi kịp trả Ack: phiên bị đóng với UNENROLLED hoặc CERT_REVOKED,
// lúc mở phiên hay sau khi nhận tin. Agent gỡ tiếp, không dừng lại ở bước dọn của bản cài đã kết thúc.
func TestUninstallFinishesWhenSessionIsClosedForGood(t *testing.T) {
	for _, reason := range []uplinkv1.CloseReason{unenrolled, certRevoked} {
		t.Run(reason.String(), func(t *testing.T) {
			l := newUninstallLab(t, true, func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
				if _, err := nextBatch(stream); err != nil {
					return err
				}
				return stream.Send(closedFrame(reason, 0))
			})
			report, err := l.authorized().Remove(t.Context())
			require.NoError(t, err)
			require.Equal(t, UninstallSessionEnded, report.Outcome)
			requireGone(t, l.st.path)
		})
	}
	t.Run("lúc mở phiên", func(t *testing.T) {
		l := newUninstallLab(t, true, nil)
		l.g.mu.Lock()
		l.g.connect = closeAlways(t, unenrolled).connect
		l.g.mu.Unlock()
		report, err := l.authorized().Remove(t.Context())
		require.NoError(t, err)
		require.Equal(t, UninstallSessionEnded, report.Outcome)
		requireGone(t, l.st.path)
	})
}

// Các ca gỡ mà không báo được. Mã đúng thì luôn gỡ được, và server không bao giờ nhận một tin gỡ sai.
func TestUninstallWithoutReport(t *testing.T) {
	for _, tt := range []struct {
		name     string
		accepts  bool
		prepare  func(l *uninstallLab) // Việc làm trước khi gõ mã.
		want     UninstallOutcome
		sessions int // Số phiên được phép mở.
	}{
		{name: "Gateway cũ", accepts: false, prepare: func(*uninstallLab) {}, want: UninstallOldGateway, sessions: 1},
		{name: "bản cài đã kết thúc", accepts: true, want: UninstallNoCertificate, prepare: func(l *uninstallLab) {
			require.NoError(l.t, l.st.endInstallation(l.t.Context(), l.id.AgentID, unenrolled))
		}},
		{name: "hàng đợi đầy cảnh báo và SCAN", accepts: true, want: UninstallQueueFull, prepare: func(l *uninstallLab) {
			_, _, err := l.st.Enqueue(l.t.Context(), uplinkv1.Stream_STREAM_ALERT, [][]byte{make([]byte, 100)})
			require.NoError(l.t, err)
			_, _, err = l.st.Enqueue(l.t.Context(), uplinkv1.Stream_STREAM_SCAN, [][]byte{make([]byte, 100)})
			require.NoError(l.t, err)
			require.NoError(l.t, l.st.SetQueueLimit(210))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := newUninstallLab(t, tt.accepts, nil)
			tt.prepare(l)
			report, err := l.authorized().Remove(t.Context())
			require.NoError(t, err)
			require.Equal(t, tt.want, report.Outcome)
			require.Equal(t, tt.sessions, l.g.sessionCount())
			events, _, _ := l.log.uninstalls()
			require.Empty(t, events)
			requireGone(t, l.st.path)
		})
	}
}

// Hàng đợi đầy mà còn telemetry thì bỏ bớt telemetry cũ để tin gỡ có chỗ.
func TestUninstallDropsTelemetryToReport(t *testing.T) {
	l := newUninstallLab(t, true, nil)
	enqueueRecords(t, l.st, 50)
	usage, err := l.st.QueueUsage(t.Context())
	require.NoError(t, err)
	require.NoError(t, l.st.SetQueueLimit(usage.PayloadBytes))
	report, err := l.authorized().Remove(t.Context())
	require.NoError(t, err)
	require.Equal(t, UninstallAcked, report.Outcome)
}

// Không có mạng, hay luồng SCAN còn dồn nhiều bản ghi: Agent gỡ sau đúng 30 giây.
func TestUninstallWaitsAtMostThirtySeconds(t *testing.T) {
	for _, tt := range []struct {
		name    string
		prepare func(l *uninstallLab)
	}{
		{name: "không có mạng", prepare: func(l *uninstallLab) { l.cfg.GatewayAddr = "127.0.0.1:1" }},
		{name: "5.000 bản ghi SCAN đang chờ", prepare: func(l *uninstallLab) {
			// Một câu cho cả 5.000 dòng: xếp từng dòng qua Enqueue mất cả phút khi chạy với -race.
			_, err := l.st.db.ExecContext(l.t.Context(), `INSERT INTO stream_progress (stream, last_seq) VALUES (?, 5000)`, int(uplinkv1.Stream_STREAM_SCAN))
			require.NoError(l.t, err)
			_, err = l.st.db.ExecContext(l.t.Context(), `
				WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 5000)
				INSERT INTO queue_record (stream, seq, item) SELECT ?, i, x'01' FROM n`, int(uplinkv1.Stream_STREAM_SCAN))
			require.NoError(l.t, err)
		}},
		{name: "server hẹn nối lại sau 5 phút", prepare: func(l *uninstallLab) {
			l.g.mu.Lock()
			defer l.g.mu.Unlock()
			l.g.connect = func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
				return stream.Send(closedFrame(uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE, 5*time.Minute))
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := newUninstallLab(t, true, nil)
			tt.prepare(l)
			u := l.authorized()
			var marked, reported time.Time
			u.Step = func(at UninstallStep) {
				switch at {
				case UninstallQueued:
					// Đồng hồ đứng yên tới lúc này nên marked cũng là giờ Remove đặt hạn báo.
					marked = l.clock.Now()
					deadline := marked.Add(uninstallReportTimeout)
					l.runUntil.Store(&deadline)
				case UninstallReported:
					reported = l.clock.Now()
				}
			}
			l.run()
			report, err := u.Remove(t.Context())
			require.NoError(t, err)
			require.Equal(t, UninstallTimedOut, report.Outcome)
			// Bộ gỡ đúng thì reported là đúng hạn; quá 5 giây là nó đã chờ thêm và run đã cho đồng hồ nhảy một giờ.
			require.WithinRange(t, reported, marked.Add(25*time.Second), marked.Add(uninstallReportTimeout+5*time.Second))
			requireGone(t, l.st.path)
		})
	}
}

// Mất kết nối giữa lúc gửi, hay server cho hàng đợi nghỉ, thì Agent nối lại và gửi tiếp trong 30 giây đó. Hàng đợi mới
// thì tin gỡ được xếp lại từ số 1.
func TestUninstallReconnectsWithinTheDeadline(t *testing.T) {
	for _, tt := range []struct {
		name  string
		first func(stream uplinkv1.AgentSession_ConnectServer) error // Vai Gateway ở phiên đầu, trước cả HelloResult.
	}{
		{name: "mất kết nối", first: func(uplinkv1.AgentSession_ConnectServer) error { return nil }},
		{name: "hàng đợi đã nghỉ", first: func(stream uplinkv1.AgentSession_ConnectServer) error {
			return stream.Send(closedFrame(uplinkv1.CloseReason_CLOSE_REASON_QUEUE_EPOCH_RETIRED, 0))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := newUninstallLab(t, true, nil)
			l.g.mu.Lock()
			serve := l.g.connect
			l.g.connect = func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
				if n == 1 {
					if _, err := stream.Recv(); err != nil {
						return err
					}
					return tt.first(stream)
				}
				return serve(n, stream)
			}
			l.g.mu.Unlock()
			u := l.authorized()
			done := make(chan UninstallReport, 1)
			go func() {
				report, err := u.Remove(t.Context())
				if err == nil {
					done <- report
				}
			}()
			l.clock.await(t, time.Second) // Bước đầu của lịch thử lại.
			l.clock.advance(time.Second)
			require.Equal(t, UninstallAcked, receive(t, done).Outcome)
			events, seqs, _ := l.log.uninstalls()
			require.Len(t, events, 1)
			require.Equal(t, []int64{1}, seqs)
		})
	}
}

// Gỡ thì xoá mọi tệp trong khu cách ly, kể cả bản tạm của lần khôi phục dở; không tệp nào về chỗ cũ (Đ9). Khoá và bí mật
// mất trước tệp trạng thái.
func TestUninstallErasesQuarantine(t *testing.T) {
	l := newUninstallLab(t, true, nil)
	guard := &fileLab{t: t, st: l.st, guard: newFileGuard(Config{Files: &FileSupport{}}, l.st, nil)}
	for _, name := range []string{"a.dll", "b.dll", "c.dll"} {
		_, err := l.st.PutFile(t.Context(), DiskFile{Path: `C:\KeToan\` + name, Content: []byte(name), Detection: "LabTrojan"})
		require.NoError(t, err)
	}
	require.Equal(t, uint32(3), guard.scan().Detections)
	item, command := quarantined(t, l.st)[0], uuid.NewString()
	_, err := l.st.db.ExecContext(t.Context(), `INSERT INTO command (command_id, kind, scan_mode, item_id, expires_at_ms, state) VALUES (?, 2, 0, ?, 0, 2)`, command, item.ItemID)
	require.NoError(t, err)
	putFile(t, l.st, item.Path+restoreTempMark+command, "một phần")

	u := l.authorized()
	seen := false
	u.Step = func(at UninstallStep) {
		if at != UninstallQueueRemoved {
			return
		}
		seen = true
		for _, table := range []string{"quarantine_file", "quarantine_item", "identity", "uninstall_secret", "queue_record", "owed_record", "command"} {
			require.Zero(t, count(t, l.st, table), table)
		}
		disk, err := l.st.Disk(t.Context())
		require.NoError(t, err)
		for _, entry := range disk {
			require.Equal(t, diskFolder, entry.Kind, "không tệp nào về chỗ cũ: %s", entry.Path)
		}
	}
	_, err = u.Remove(t.Context())
	require.NoError(t, err)
	require.True(t, seen)
}

// Agent chết ở từng mốc của việc gỡ rồi bật lại: nó gỡ tiếp mà không hỏi mã lần nữa. Bật lại khi mã đã hết hạn thì không
// gửi tin gỡ chưa gửi, vì server sẽ thấy một mã hết hạn và báo mức Cao cho một lần gỡ đúng quy trình.
func TestUninstallResumesAfterACrash(t *testing.T) {
	for _, step := range uninstallSteps {
		for _, expired := range []bool{false, true} {
			name := string(step)
			if expired {
				name += ", bật lại khi mã đã hết hạn"
			}
			t.Run(name, func(t *testing.T) {
				l := newUninstallLab(t, true, nil)
				furnish(t, l.st, l.id.AgentID)
				crashed := filepath.Join(t.TempDir(), "agent.db")
				u, err := NewUninstaller(t.Context(), l.cfg, l.st)
				require.NoError(t, err)
				ctx, kill := context.WithCancel(t.Context())
				u.Step = func(at UninstallStep) {
					if at == step {
						copyState(t, l.st.path, crashed) // Ảnh đĩa đúng lúc Agent bị giết.
						kill()
					}
				}
				require.NoError(t, u.Authorize(ctx, codeFor(t, secretOf(1), l.id.AgentID, l.expiry())))
				if _, err := u.Remove(ctx); step != UninstallQueueRemoved { // Sau mốc cuối chỉ còn xoá tệp.
					require.ErrorIs(t, err, context.Canceled)
				}
				sentBefore, _, _ := l.log.uninstalls()

				if expired {
					l.clock.advance(2 * time.Hour)
				}
				st, err := OpenState(t.Context(), crashed)
				require.NoError(t, err)
				t.Cleanup(func() { _ = st.Close() })
				_, _, err = EnsureEnrolled(t.Context(), l.cfg, st)
				require.ErrorIs(t, err, ErrUninstalling, "không làm việc nào khác")
				resumed, err := NewUninstaller(t.Context(), l.cfg, st)
				require.NoError(t, err)
				report, err := resumed.Remove(t.Context())
				require.NoError(t, err)
				require.Equal(t, l.id.AgentID, report.AgentID)
				requireGone(t, crashed)

				events, seqs, _ := l.log.uninstalls()
				beforeReport := step == UninstallMarked || step == UninstallQueued
				switch {
				case beforeReport && expired:
					require.Equal(t, UninstallCodeExpired, report.Outcome)
					require.Empty(t, events)
				case beforeReport:
					require.Equal(t, UninstallAcked, report.Outcome)
					require.Len(t, events, 1)
				default:
					require.Equal(t, UninstallAcked, report.Outcome)
					require.Equal(t, len(sentBefore), len(events), "đã báo xong thì không báo lại")
				}
				for _, seq := range seqs {
					require.Equal(t, seqs[0], seq, "gửi lại thì vẫn cùng số, server bỏ trùng được")
				}
			})
		}
	}
}

// Agent chết ngay sau khi nhận Ack của tin gỡ: bật lại thì biết là đã báo xong, không chờ mạng và không báo lại, kể cả khi
// mã đã hết hạn trong lúc tắt.
func TestUninstallRemembersTheAck(t *testing.T) {
	l := newUninstallLab(t, true, nil)
	u := l.authorized()
	mark, _, err := l.st.uninstallMark(t.Context())
	require.NoError(t, err)
	queued, err := u.queueEvent(t.Context(), mark)
	require.NoError(t, err)
	require.True(t, queued)
	require.NoError(t, l.st.ack(t.Context(), &uplinkv1.Cursor{Stream: uplinkv1.Stream_STREAM_SCAN, AckedSeq: 1}))
	l.clock.advance(2 * time.Hour)
	report, err := u.Remove(t.Context())
	require.NoError(t, err)
	require.Equal(t, UninstallAcked, report.Outcome)
	require.Zero(t, l.g.sessionCount())
}

// Lệnh session bị giết để lại dấu "đang chạy" trong tệp: bên gỡ chờ nó một lúc có hạn rồi gỡ như thường.
func TestUninstallDoesNotWaitForeverForKilledSession(t *testing.T) {
	l := newUninstallLab(t, true, nil)
	_, err := l.st.holdSession(t.Context())
	require.NoError(t, err)
	u := l.authorized()
	done := make(chan error, 1)
	go func() {
		_, err := u.Remove(t.Context())
		done <- err
	}()
	l.clock.await(t, holderPoll)
	require.Zero(t, l.g.sessionCount())
	l.clock.advance(holderTimeout)
	require.NoError(t, receive(t, done))
	require.Equal(t, 1, l.g.sessionCount())
}

// Chưa gõ mã đúng thì không gỡ được gì.
func TestRemoveNeedsAnAcceptedCode(t *testing.T) {
	l := newUninstallLab(t, true, nil)
	u, err := NewUninstaller(t.Context(), l.cfg, l.st)
	require.NoError(t, err)
	_, err = u.Remove(t.Context())
	require.Error(t, err)
	_, _, err = EnsureEnrolled(t.Context(), l.cfg, l.st)
	require.NoError(t, err)
	require.Zero(t, l.g.sessionCount())
}

// Máy vừa đăng ký lại mà bí mật của bản cài mới chưa lưu xong: mã của bản cài cũ vẫn gỡ được, và không gửi tin. Tin sẽ
// mang agent_id mới, server không có mã nào của nó và báo mức Cao sai (mục 3.4).
func TestOldInstallCodeUninstallsSilently(t *testing.T) {
	l := newUninstallLab(t, true, nil)
	next, err := Reenroll(t.Context(), l.cfg, l.st)
	require.NoError(t, err)
	report, err := l.authorized().Remove(t.Context()) // Mã tính cho bản cài cũ, l.id.
	require.NoError(t, err)
	require.Equal(t, UninstallReport{AgentID: next.AgentID, Outcome: UninstallOldInstall}, report)
	require.Zero(t, l.g.sessionCount())
	requireGone(t, l.st.path)
}

// Lệnh session đang giữ phiên mà lệnh uninstall chạy ở tiến trình khác trên cùng tệp: session thấy dấu "đang gỡ" và tự
// dừng, bên gỡ chờ nó dừng rồi mới gửi tin và xoá. Tệp trạng thái không bị tạo lại.
func TestHoldStepsAsideForUninstall(t *testing.T) {
	l := newUninstallLab(t, true, nil)
	l.cfg.Clock = nil // Hai tiến trình thật thì dùng đồng hồ thật.
	_, held := startHold(t, l.cfg, l.id, l.st)
	require.Eventually(t, func() bool { return l.g.sessionCount() == 1 }, 10*time.Second, 5*time.Millisecond)

	other, err := OpenState(t.Context(), l.st.path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = other.Close() })
	u, err := NewUninstaller(t.Context(), l.cfg, other)
	require.NoError(t, err)
	require.NoError(t, u.Authorize(t.Context(), codeFor(t, secretOf(1), l.id.AgentID, time.Now().Add(time.Hour).Truncate(time.Minute))))
	u.Step = func(at UninstallStep) {
		if at == UninstallQueued {
			running, err := other.sessionHeld(t.Context())
			require.NoError(t, err)
			require.False(t, running, "phải chờ session dừng hẳn rồi mới xếp và gửi tin gỡ")
		}
	}
	report, err := u.Remove(t.Context())
	require.NoError(t, err)
	require.Equal(t, UninstallAcked, report.Outcome)
	require.ErrorIs(t, receive(t, held), ErrUninstalling)
	require.Equal(t, 2, l.g.sessionCount(), "phiên của session, rồi phiên của bên gỡ")
	require.NoError(t, l.st.Close())
	requireGone(t, l.st.path)
}

// Hold không chạy khi Máy đang gỡ Agent, và dừng khi lệnh reenroll thay danh tính nó đang dùng.
func TestHoldStopsWhenInstallChangesElsewhere(t *testing.T) {
	l := newUninstallLab(t, true, nil)
	l.cfg.Clock = nil
	_, held := startHold(t, l.cfg, l.id, l.st)
	require.Eventually(t, func() bool { return l.g.sessionCount() == 1 }, 10*time.Second, 5*time.Millisecond)
	next, err := Reenroll(t.Context(), l.cfg, l.st)
	require.NoError(t, err)
	require.ErrorIs(t, receive(t, held), errReenrolledElsewhere)

	require.NoError(t, l.st.markUninstalling(t.Context(), next.AgentID, time.Now().Add(time.Hour)))
	require.ErrorIs(t, Hold(t.Context(), l.cfg, next, l.st, nil), ErrUninstalling)
	_, err = Reenroll(t.Context(), l.cfg, l.st)
	require.ErrorIs(t, err, ErrUninstalling)
	require.False(t, errors.Is(err, ErrUnenrolled))
}

// Phiên cũ gãy trước khi Hold kịp nhìn lại bản cài: đồng hồ đứng yên nên bên theo dõi chỉ nhìn một lần, lúc bắt đầu, rồi
// server đóng phiên vì chứng chỉ cũ bị thu hồi. Hold vẫn phải nói đúng lý do Máy đổi bản cài.
func TestHoldNamesTheChangeWhenOldSessionFailsFirst(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(t *testing.T, l *uninstallLab) // Việc tiến trình khác làm trên cùng tệp.
		want   error
	}{
		{name: "đăng ký lại", want: errReenrolledElsewhere, change: func(t *testing.T, l *uninstallLab) {
			_, err := Reenroll(t.Context(), l.cfg, l.st)
			require.NoError(t, err)
		}},
		{name: "đang gỡ", want: ErrUninstalling, change: func(t *testing.T, l *uninstallLab) {
			require.NoError(t, l.st.markUninstalling(t.Context(), l.id.AgentID, l.expiry()))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			closing := make(chan struct{})
			l := newUninstallLab(t, true, func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
				if err := ackUntil(stream, closing, func(*uplinkv1.UplinkBatch) {}); err != nil {
					return err
				}
				return stream.Send(closedFrame(uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED, 0))
			})
			_, held := startHold(t, l.cfg, l.id, l.st)
			// Chờ tới khi phiên đã gửi hết và bên theo dõi đã nhìn xong lần đầu; hai hẹn giờ này tới theo thứ tự bất kỳ.
			for waiting := map[time.Duration]bool{holdStatusEvery: true, holdWatchEvery: true}; len(waiting) > 0; {
				delete(waiting, receive(t, l.clock.added))
			}
			tt.change(t, l)
			close(closing)
			err := receive(t, held)
			require.ErrorIs(t, err, tt.want)
			require.NotErrorIs(t, err, ErrCertRevoked)
		})
	}
}

// Mã hết hạn trong lúc Agent còn đang chờ lệnh session nhường: vẫn báo, vì server cho lệch 5 phút. Chỉ lần chạy sau, khi Máy đã
// tắt rồi bật lại, mới không báo nữa.
func TestUninstallReportsWhenCodeExpiresWhileStarting(t *testing.T) {
	l := newUninstallLab(t, true, nil)
	u := l.authorized()
	u.cfg.ClockOffset = 2 * time.Hour // Từ lúc mã được nhận tới lúc xếp tin, giờ của Máy đã qua hạn.
	report, err := u.Remove(t.Context())
	require.NoError(t, err)
	require.Equal(t, UninstallAcked, report.Outcome)
}

// Đĩa không ghi được nữa thì Agent không báo được, nhưng vẫn gỡ: mã đúng thì phải gỡ được, và chạy lại lần nào cũng kẹt ở cùng
// một chỗ thì không ai gỡ nổi Máy đó.
func TestUninstallFinishesOnAFullDisk(t *testing.T) {
	for _, table := range []string{"queue_record", "uninstall", "identity"} {
		t.Run("không ghi được "+table, func(t *testing.T) {
			l := newUninstallLab(t, true, nil)
			u := l.authorized()
			for _, change := range []string{"INSERT ON", "UPDATE ON", "DELETE ON"} {
				_, err := l.st.db.ExecContext(t.Context(), `CREATE TRIGGER "full `+change+`" BEFORE `+change+` `+table+` BEGIN SELECT RAISE(ABORT, 'database or disk is full'); END`)
				require.NoError(t, err)
			}
			report, err := u.Remove(t.Context())
			require.NoError(t, err)
			require.Equal(t, l.id.AgentID, report.AgentID)
			if table == "queue_record" {
				require.Equal(t, UninstallNotSaved, report.Outcome)
			}
			requireGone(t, l.st.path)
		})
	}
}

// Hai tiến trình cùng gỡ một Agent, như lệnh session được trình quản lý dịch vụ bật lại đúng lúc người ở Máy đang gỡ: chỉ một bên
// báo và xoá. Bên kia chờ, rồi không đụng tới tệp của bản cài mới vừa đăng ký ở cùng đường dẫn.
func TestOnlyOneProcessUninstalls(t *testing.T) {
	l := newUninstallLab(t, true, nil)
	first := l.authorized()
	path := l.st.path
	otherState, err := OpenState(t.Context(), path)
	require.NoError(t, err)
	other, err := NewUninstaller(t.Context(), l.cfg, otherState)
	require.NoError(t, err)

	started := make(chan struct{})
	type result struct {
		report UninstallReport
		err    error
	}
	done := make(chan result, 1)
	first.Step = func(at UninstallStep) {
		if at != UninstallQueued {
			return
		}
		go func() {
			close(started)
			report, err := other.Remove(t.Context())
			done <- result{report, err}
		}()
		<-started
		l.clock.await(t, holderPoll) // Bên thứ hai đang chờ, chưa mở phiên nào.
	}
	report, err := first.Remove(t.Context())
	require.NoError(t, err)
	require.Equal(t, UninstallAcked, report.Outcome)
	requireGone(t, path)

	// Máy cài lại ngay, trước khi bên thứ hai kịp nhìn lại.
	fresh, err := OpenState(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = fresh.Close() })
	installAs(t, fresh, uuid.NewString())
	l.clock.advance(holderPoll)
	second := receive(t, done)
	require.NoError(t, second.err)
	require.Equal(t, UninstallReport{AgentID: l.id.AgentID, Outcome: UninstallByOther}, second.report)
	require.FileExists(t, path)
	require.NoError(t, VerifyState(t.Context(), path))
	require.Equal(t, 1, count(t, fresh, "identity"))
	events, _, _ := l.log.uninstalls()
	require.Len(t, events, 1)
}
