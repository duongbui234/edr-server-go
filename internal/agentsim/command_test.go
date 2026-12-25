package agentsim

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tên ngắn cho các trạng thái và lý do trong bảng test.
const (
	received    = uplinkv1.CommandState_COMMAND_STATE_RECEIVED
	running     = uplinkv1.CommandState_COMMAND_STATE_RUNNING
	succeeded   = uplinkv1.CommandState_COMMAND_STATE_SUCCEEDED
	failed      = uplinkv1.CommandState_COMMAND_STATE_FAILED
	interrupted = uplinkv1.CommandState_COMMAND_STATE_INTERRUPTED
)

// commandLab chạy commandRunner trên một tệp trạng thái thật, không cần
// Gateway. Dùng trong synctest: giờ là giờ giả nên ca dài nhiều ngày chạy ngay.
type commandLab struct {
	t      *testing.T
	path   string             // Tệp trạng thái, giữ qua các lần khởi động lại.
	st     *State             // Mở lại ở mỗi lần start.
	runner *commandRunner     // Runner của lần chạy hiện tại.
	woke   chan struct{}      // Tín hiệu Máy thức dậy.
	mu     sync.Mutex         // Giữ scans: bộ quét được hẹn giờ đánh thức nên chạy không đồng bộ với bài thử.
	scans  []string           // Mã lệnh của mọi lần bộ quét được gọi; đọc qua scanned.
	scan   Scanner            // Bộ quét của ca; nil thì xong sau một phút.
	policy *PolicySupport     // Đặt thì Agent nhận policy và chạy lịch; nil thì chỉ làm lệnh.
	files  *FileSupport       // Đặt thì Agent có đĩa giả và khu cách ly; nil là Agent Đợt 2.
	stop   context.CancelFunc // Dừng runner và chờ nó thoát, rồi đóng tệp.
}

// newCommandLab dựng lab với tệp trạng thái mới và khởi động Agent.
func newCommandLab(t *testing.T, scan Scanner) *commandLab {
	t.Helper()
	l := &commandLab{t: t, path: filepath.Join(t.TempDir(), "agent.db"), woke: make(chan struct{}, 1), scan: scan}
	l.start()
	return l
}

// start mở tệp trạng thái và chạy runner, như Agent vừa khởi động.
func (l *commandLab) start() {
	l.t.Helper()
	st, err := OpenState(l.t.Context(), l.path)
	require.NoError(l.t, err)
	skipSync(l.t, st)
	l.st = st
	l.runner = newCommandRunner(Config{Log: slog.New(slog.DiscardHandler), Policy: l.policy, Files: l.files, Commands: &CommandSupport{
		Woke: l.woke,
		Scan: func(ctx context.Context, req ScanRequest) (ScanOutcome, error) {
			l.mu.Lock()
			l.scans = append(l.scans, req.CommandID)
			l.mu.Unlock()
			if l.scan != nil {
				return l.scan(ctx, req)
			}
			select {
			case <-ctx.Done():
				return ScanOutcome{}, ctx.Err()
			case <-time.After(time.Minute):
				return ScanOutcome{ScanID: "S-" + req.CommandID, NumFiles: 7, NumDetections: 2}, nil
			}
		},
	}}, st)
	ctx, cancel := context.WithCancel(l.t.Context())
	done := make(chan struct{})
	go func() { l.runner.run(ctx); close(done) }()
	l.stop = func() { cancel(); <-done; require.NoError(l.t, st.Close()) }
	synctest.Wait()
}

// scanned trả mã lệnh của mọi lần bộ quét được gọi tới lúc này.
func (l *commandLab) scanned() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.scans)
}

// online báo Agent vừa mở phiên với Gateway có giờ server là giờ giả hiện tại
// cộng skew.
func (l *commandLab) online(skew time.Duration) {
	l.runner.opened(&uplinkv1.HelloResult{ServerTimeUnixMs: time.Now().Add(skew).UnixMilli()})
	synctest.Wait()
}

// send giao một lệnh quét nhanh còn hạn ttl và trả mã lệnh.
func (l *commandLab) send(ttl time.Duration) string {
	id := uuid.NewString()
	l.resend(id, ttl)
	return id
}

// resend giao lệnh id, có thể là mã Agent đã có.
func (l *commandLab) resend(id string, ttl time.Duration) {
	l.runner.accept(l.t.Context(), &uplinkv1.Command{
		CommandId: id, ExpiresAtUnixMs: time.Now().Add(ttl).UnixMilli(),
		Body: &uplinkv1.Command_Scan{Scan: &uplinkv1.ScanCommand{Mode: uplinkv1.ScanMode_SCAN_MODE_QUICK}},
	})
	synctest.Wait()
}

// after để giờ giả trôi d.
func (l *commandLab) after(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

// results đọc mọi ảnh chụp đang chờ gửi, theo thứ tự xếp.
func (l *commandLab) results() []*uplinkv1.CommandResultItemV1 {
	l.t.Helper()
	batch, err := l.st.pending(l.t.Context(), uplinkv1.Stream_STREAM_COMMAND_RESULT, 1000, 1<<20)
	require.NoError(l.t, err)
	var out []*uplinkv1.CommandResultItemV1
	for _, item := range batch.items {
		var r uplinkv1.CommandResultItemV1
		require.NoError(l.t, proto.Unmarshal(item, &r))
		out = append(out, &r)
	}
	return out
}

// states trả trạng thái của các ảnh chụp đang chờ gửi.
func (l *commandLab) states() []uplinkv1.CommandState {
	var out []uplinkv1.CommandState
	for _, r := range l.results() {
		out = append(out, r.GetState())
	}
	return out
}

// ackResults giả server đã nhận mọi ảnh chụp đang chờ.
func (l *commandLab) ackResults() {
	l.t.Helper()
	progress, err := l.st.Progress(l.t.Context(), uplinkv1.Stream_STREAM_COMMAND_RESULT)
	require.NoError(l.t, err)
	require.NoError(l.t, l.st.ack(l.t.Context(), &uplinkv1.Cursor{Stream: uplinkv1.Stream_STREAM_COMMAND_RESULT, AckedSeq: progress.LastSeq}))
}

// fillQueue giả hàng đợi đầy (delta dương) hoặc có chỗ lại (delta âm) bằng cách đổi
// số byte đang dùng trong tệp: trần là cấu hình của tiến trình, không đổi được khi
// Agent đang chạy.
func (l *commandLab) fillQueue(delta int64) {
	l.t.Helper()
	_, err := l.st.db.ExecContext(l.t.Context(), `UPDATE queue_usage SET payload_bytes = payload_bytes + ? WHERE id = 1`, delta)
	require.NoError(l.t, err)
}

// scanReports đọc các báo cáo quét đang chờ gửi trên luồng SCAN.
func (l *commandLab) scanReports() []*scanv1.ScanReport {
	l.t.Helper()
	batch, err := l.st.pending(l.t.Context(), uplinkv1.Stream_STREAM_SCAN, 1000, 1<<20)
	require.NoError(l.t, err)
	var out []*scanv1.ScanReport
	for _, item := range batch.items {
		var s scanv1.ScanItemV1
		require.NoError(l.t, proto.Unmarshal(item, &s))
		out = append(out, s.GetScanReport())
	}
	return out
}

// Đường thường: nhận, quét, xong. Số liệu nằm ngay trong bản ghi Xong, và báo
// cáo quét ghi nguồn là lệnh kèm mã lệnh.
func TestCommandRunsScanAndReportsOutcome(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newCommandLab(t, nil)
		defer func() { l.stop() }()
		l.online(0)
		id := l.send(time.Hour)
		started := time.Now()
		require.Equal(t, []uplinkv1.CommandState{received, running}, l.states())
		l.after(time.Minute)
		require.Equal(t, []uplinkv1.CommandState{received, running, succeeded}, l.states())
		last := l.results()[2]
		require.Equal(t, started.UnixMilli(), last.GetStartedAtUnixMs())
		require.Equal(t, started.Add(time.Minute).UnixMilli(), last.GetFinishedAtUnixMs())
		require.EqualValues(t, 7, last.GetScan().GetNumFiles())
		require.EqualValues(t, 2, last.GetScan().GetNumDetections())
		reports := l.scanReports()
		require.Len(t, reports, 1)
		require.Equal(t, last.GetScan().GetScanId(), reports[0].GetScanId())
		require.Equal(t, scanv1.ScanSource_SCAN_SOURCE_COMMAND, reports[0].GetSource())
		require.Equal(t, id, reports[0].GetCommandId())
	})
}

// Server gửi lại cùng mã ở mọi trạng thái: Agent không quét lần hai. Ảnh chụp
// giống bản đang chờ thì không xếp thêm; server đã nhận bản cũ thì báo lại.
func TestCommandIsScannedOnceHoweverOftenItIsSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newCommandLab(t, nil)
		defer func() { l.stop() }()
		l.online(0)
		id := l.send(time.Hour)
		for range 5 {
			l.resend(id, time.Hour)
		}
		require.Equal(t, []uplinkv1.CommandState{received, running}, l.states(), "ảnh chụp trùng không xếp thêm")
		l.after(time.Minute)
		l.ackResults()
		l.resend(id, time.Hour)
		require.Equal(t, []uplinkv1.CommandState{succeeded}, l.states(), "báo lại kết quả đang giữ")
		l.stop()
		l.start()
		l.online(0)
		l.resend(id, time.Hour)
		l.after(time.Hour)
		require.Equal(t, []string{id}, l.scanned())
	})
}

// Dừng Agent ở từng lúc: đang quét thì Bị gián đoạn và không quét lại; đã nhận
// mà chưa quét thì quét lần đầu sau khi có phiên.
func TestCommandAcrossRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newCommandLab(t, nil)
		defer func() { l.stop() }()
		l.online(0)
		first, second := l.send(time.Hour), l.send(time.Hour)
		l.after(30 * time.Second)
		require.Equal(t, []string{first}, l.scanned(), "mỗi lúc một lần quét")
		l.ackResults()
		l.stop()

		l.start()
		require.Equal(t, []uplinkv1.CommandState{interrupted}, l.states())
		require.Equal(t, uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_AGENT_STOPPED, l.results()[0].GetReason())
		l.after(10 * time.Minute)
		require.Equal(t, []string{first}, l.scanned(), "chưa có phiên thì chưa biết giờ server")
		l.online(0)
		l.after(time.Minute)
		require.Equal(t, []string{first, second}, l.scanned())
		require.Equal(t, []uplinkv1.CommandState{interrupted, running, succeeded}, l.states())
	})
}

// Quá hạn trước khi quét thì không quét (Đ4): Agent tắt qua hạn, và lệnh phải
// chờ một lần quét khác lâu hơn hạn của nó. Giờ server lệch 4 phút không làm
// mất lệnh còn hạn.
func TestCommandExpiresBeforeStart(t *testing.T) {
	expired := uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_EXPIRED_BEFORE_START
	t.Run("Agent tắt qua hạn", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			l := newCommandLab(t, nil)
			defer func() { l.stop() }()
			l.send(time.Hour) // Chưa có phiên nên chưa quét.
			l.stop()
			time.Sleep(2 * time.Hour)
			l.start()
			l.online(0)
			require.Empty(t, l.scanned())
			require.Equal(t, []uplinkv1.CommandState{received, interrupted}, l.states())
			require.Equal(t, expired, l.results()[1].GetReason())
		})
	})
	t.Run("chờ lần quét khác", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			l := newCommandLab(t, func(ctx context.Context, req ScanRequest) (ScanOutcome, error) {
				for range 30 {
					select {
					case <-ctx.Done():
						return ScanOutcome{}, ctx.Err()
					case <-time.After(10 * time.Minute):
						req.Progress()
					}
				}
				return ScanOutcome{ScanID: "S1"}, nil
			})
			defer func() { l.stop() }()
			l.online(0)
			long := l.send(24 * time.Hour)
			l.send(time.Hour)
			l.after(time.Hour + commandExpirySkew + time.Second)
			require.Equal(t, []uplinkv1.CommandState{received, running, received, interrupted}, l.states())
			require.Equal(t, expired, l.results()[3].GetReason())
			require.Equal(t, []string{long}, l.scanned())
		})
	})
	t.Run("giờ Gateway nhanh 4 phút", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			l := newCommandLab(t, nil)
			defer func() { l.stop() }()
			l.online(4 * time.Minute)
			id := l.send(time.Minute)
			require.Equal(t, []string{id}, l.scanned())
		})
	})
}

// Bộ quét đứng yên một giờ thì bị dừng và lệnh thành Lỗi (Đ10); lệnh sau chạy
// được. Máy ngủ mười giờ giữa lúc quét thì không tính.
func TestCommandStalledScanner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		l := newCommandLab(t, func(ctx context.Context, _ ScanRequest) (ScanOutcome, error) {
			select {
			case <-ctx.Done():
				return ScanOutcome{}, ctx.Err()
			case <-release:
				return ScanOutcome{ScanID: "S2"}, nil
			}
		})
		defer func() { l.stop() }()
		l.online(0)
		l.send(24 * time.Hour)
		l.after(scanStallAfter + time.Second)
		last := l.results()[2]
		require.Equal(t, failed, last.GetState())
		require.Equal(t, uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_SCAN_ENGINE, last.GetReason())
		require.Contains(t, string(last.GetDetail()), "không tiến triển")

		l.send(24 * time.Hour)
		for range 10 { // Máy ngủ chập chờn: mỗi lần thức dậy thì đếm lại.
			time.Sleep(50 * time.Minute)
			l.woke <- struct{}{}
			synctest.Wait()
		}
		close(release)
		synctest.Wait()
		require.Equal(t, []uplinkv1.CommandState{received, running, failed, received, running, succeeded}, l.states())
	})
}

// Lần quét dài được báo lại mỗi 6 giờ, để server không coi là Agent im lặng.
func TestCommandRepeatsSnapshotWhileUnfinished(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newCommandLab(t, func(ctx context.Context, req ScanRequest) (ScanOutcome, error) {
			for {
				select {
				case <-ctx.Done():
					return ScanOutcome{}, ctx.Err()
				case <-time.After(30 * time.Minute):
					req.Progress()
				}
			}
		})
		defer func() { l.stop() }()
		l.online(0)
		l.send(time.Hour)
		for range 4 {
			l.ackResults()
			require.Empty(t, l.states())
			l.after(snapshotRepeat + commandTick)
			require.Equal(t, []uplinkv1.CommandState{running}, l.states())
		}

		// Tới lượt báo lại mà hàng đợi đầy thì báo ngay khi có chỗ, không đợi sáu giờ nữa.
		l.ackResults()
		l.fillQueue(DefaultQueueLimitBytes)
		l.after(snapshotRepeat + commandTick)
		require.Empty(t, l.states())
		l.fillQueue(-DefaultQueueLimitBytes)
		l.after(commandTick)
		require.Equal(t, []uplinkv1.CommandState{running}, l.states())
	})
}

// Hàng đợi đầy lúc quét xong: sổ vẫn có kết quả, ảnh chụp và báo cáo quét xếp
// cùng nhau khi có chỗ. Hàng đợi mới thì ảnh chụp chưa Ack được xếp lại, còn
// báo cáo quét thì không, để server không thấy hai lần quét.
func TestCommandResultSurvivesQueueTrouble(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newCommandLab(t, nil)
		defer func() { l.stop() }()
		l.online(0)
		l.send(time.Hour)
		l.ackResults()
		l.fillQueue(DefaultQueueLimitBytes)
		l.after(time.Minute)
		require.Empty(t, l.states())
		require.Empty(t, l.scanReports())
		l.fillQueue(-DefaultQueueLimitBytes)
		l.after(commandTick)
		require.Equal(t, []uplinkv1.CommandState{succeeded}, l.states())
		require.Len(t, l.scanReports(), 1)

		_, err := l.st.NewQueue(t.Context())
		require.NoError(t, err)
		l.after(commandTick)
		require.Equal(t, []uplinkv1.CommandState{succeeded}, l.states())
		require.Empty(t, l.scanReports())
	})
}

// Không ghi được mã lệnh lúc nhận (đĩa đầy) thì coi như chưa nhận: không quét, không
// báo gì, và quét đúng một lần khi server gửi lại lúc đã có chỗ.
func TestCommandNotAcceptedWithoutLedger(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newCommandLab(t, nil)
		defer func() { l.stop() }()
		l.online(0)
		_, err := l.st.db.ExecContext(t.Context(), `CREATE TRIGGER disk_full BEFORE INSERT ON command BEGIN SELECT RAISE(ABORT, 'đĩa đầy'); END`)
		require.NoError(t, err)
		id := l.send(time.Hour)
		l.after(5 * time.Minute)
		require.Empty(t, l.scanned())
		require.Empty(t, l.states())
		_, err = l.st.db.ExecContext(t.Context(), `DROP TRIGGER disk_full`)
		require.NoError(t, err)
		l.after(5 * time.Minute)
		require.Empty(t, l.scanned(), "lệnh chưa ghi được mã thì không tự chạy")
		l.resend(id, time.Hour)
		l.after(5 * time.Minute)
		require.Equal(t, []string{id}, l.scanned())
		require.Equal(t, []uplinkv1.CommandState{received, running, succeeded}, l.states())
	})
}

// Không ghi được sổ (đĩa đầy, giả bằng trigger từ chối): chưa ghi RUNNING thì
// chưa quét; quét xong mà chưa ghi được thì giữ kết quả và ghi lại sau.
func TestCommandWaitsForDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newCommandLab(t, nil)
		defer func() { l.stop() }()
		full := func(on bool) {
			query := `DROP TRIGGER disk_full`
			if on {
				query = `CREATE TRIGGER disk_full BEFORE UPDATE OF state ON command BEGIN SELECT RAISE(ABORT, 'đĩa đầy'); END`
			}
			_, err := l.st.db.ExecContext(t.Context(), query)
			require.NoError(t, err)
		}
		full(true)
		l.online(0)
		id := l.send(time.Hour)
		l.after(5 * time.Minute)
		require.Empty(t, l.scanned(), "chưa ghi được RUNNING thì chưa quét")
		full(false)
		l.after(commandTick)
		require.Equal(t, []string{id}, l.scanned())
		full(true)
		l.after(5 * time.Minute)
		require.Equal(t, []uplinkv1.CommandState{received, running}, l.states())
		full(false)
		l.after(commandTick)
		require.Equal(t, []uplinkv1.CommandState{received, running, succeeded}, l.states())
	})
}

// Bộ quét báo lỗi, kiểu quét lạ và lời giải thích quá dài đều thành Lỗi kèm lý
// do, không làm hỏng lệnh sau.
func TestCommandFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newCommandLab(t, func(context.Context, ScanRequest) (ScanOutcome, error) {
			return ScanOutcome{}, errors.New(longText())
		})
		defer func() { l.stop() }()
		l.online(0)
		l.send(time.Hour)
		last := l.results()[2]
		require.Equal(t, failed, last.GetState())
		require.Len(t, []rune(string(last.GetDetail())), commandDetailRunes)

		l.runner.accept(t.Context(), &uplinkv1.Command{CommandId: uuid.NewString(), ExpiresAtUnixMs: time.Now().Add(time.Hour).UnixMilli(),
			Body: &uplinkv1.Command_Scan{Scan: &uplinkv1.ScanCommand{Mode: 9}}})
		synctest.Wait()
		last = l.results()[4]
		require.Equal(t, uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_UNSUPPORTED, last.GetReason())
		require.Len(t, l.scanned(), 1)
	})
}

// longText trả chuỗi tiếng Việt dài hơn trần, để thử cắt theo ký tự.
func longText() string {
	text := make([]rune, 0, 3*commandDetailRunes)
	for len(text) < 3*commandDetailRunes {
		text = append(text, 'ệ')
	}
	return string(text)
}

// Sổ giữ đủ commandKeep lệnh gần nhất, và không xoá lệnh chưa báo xong.
func TestCommandLedgerKeepsRecentIDs(t *testing.T) {
	st, err := OpenState(t.Context(), filepath.Join(t.TempDir(), "agent.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	_, err = st.db.ExecContext(t.Context(), `
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 1200)
		INSERT INTO command (command_id, scan_mode, expires_at_ms, state, queued_state)
		SELECT 'c' || i, 1, 0, 3, CASE WHEN i = 1 THEN 2 ELSE 3 END FROM n`)
	require.NoError(t, err)
	require.NoError(t, st.acceptCommand(t.Context(), &uplinkv1.Command{CommandId: "mới"}))
	var total, owed int
	require.NoError(t, st.db.QueryRowContext(t.Context(), `SELECT count(*), sum(command_id = 'c1') FROM command`).Scan(&total, &owed))
	require.Equal(t, commandKeep+1, total, "1.000 lệnh gần nhất và lệnh c1 còn nợ kết quả")
	require.Equal(t, 1, owed)
}

// Nâng Agent từ bản chưa có lý do chờ lịch: lệnh đã báo xong từ trước không bị báo lại lần nữa.
func TestLedgerUpgradeDoesNotReportAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.db")
	st, err := OpenState(t.Context(), path)
	require.NoError(t, err)
	migrations, err := fs.Sub(migrationFiles, "migrations")
	require.NoError(t, err)
	p, err := goose.NewProvider(goose.DialectSQLite3, st.db, migrations)
	require.NoError(t, err)
	_, err = p.DownTo(t.Context(), 9)
	require.NoError(t, err)
	_, err = st.db.ExecContext(t.Context(), `
		INSERT INTO command (command_id, scan_mode, expires_at_ms, state, reason, queued_state, queued_seq) VALUES ('cũ', 1, 0, ?, ?, ?, 0)`,
		int32(failed), int32(uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_SCAN_ENGINE), int32(failed))
	require.NoError(t, err)
	require.NoError(t, st.Close())

	st, err = OpenState(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	require.NoError(t, st.queueOwedSnapshots(t.Context(), func(commandRecord) *scanv1.ScanItemV1 { return nil }))
	progress, err := st.Progress(t.Context(), uplinkv1.Stream_STREAM_COMMAND_RESULT)
	require.NoError(t, err)
	require.Zero(t, progress.LastSeq)
}
