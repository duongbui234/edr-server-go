package agentsim

import (
	"bufio"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
)

// errTLS là lỗi mở phiên khi chứng chỉ Gateway hết hạn, hoặc khi bản mới hỏng phần TLS: từ trên Máy thì hai việc này giống nhau.
var errTLS = status.Error(codes.Unavailable, "bắt tay TLS hỏng")

// closedWith là lỗi khi server đóng phiên vì reason.
func closedWith(reason uplinkv1.CloseReason) error { return &SessionClosedError{Reason: reason} }

// newTrialLab dựng Máy vừa khởi động lại vào bản 1.1.0 đang chạy thử, chưa có phiên. change sửa Máy trước khi nó nâng; nil thì
// không sửa.
func newTrialLab(t *testing.T, change func(*upgradeLab)) *upgradeLab {
	t.Helper()
	l := newUpgradeLab(t)
	if change != nil {
		change(l)
	}
	l.online()
	require.NoError(t, l.assign(version110, nil))
	l.restarted()
	l.reports()
	return l
}

// again để bản cũ nối lại và cài lại 1.1.0 mà không ai bấm gì, rồi khởi động bản đó.
func (l *upgradeLab) again() {
	l.t.Helper()
	require.Equal(l.t, version100, l.program.Version)
	require.Equal(l.t, stateWaiting, l.online().GetState())
	l.after(time.Minute)
	l.restarted()
	l.reports()
	require.Equal(l.t, version110, l.program.Version)
}

// unsettled kiểm lần chạy thử vừa rồi không kết luận được: chưa báo lỗi, còn giữ gói đã tải, và nhớ đã thử một lần.
func (l *upgradeLab) unsettled() {
	l.t.Helper()
	l.rolledBack()
	task := l.progress().Task
	require.Equal(l.t, stateWaiting, task.State)
	require.Equal(l.t, 1, task.TrialAttempts)
	require.Empty(l.t, task.TrialID, "còn mã thì lần khởi động sau tính thêm một lần")
	require.Empty(l.t, l.progress().Failed)
	require.Equal(l.t, []string{"1.1.0"}, l.downloaded())
}

// broken kiểm 1.1.0 vừa bị bỏ vì sign: Hello kế tiếp kể lỗi, phần đã tải bị xoá, và Agent không tự thử lại, kể cả sau khi khởi
// động lại.
func (l *upgradeLab) broken(sign trialSign) {
	l.t.Helper()
	require.Equal(l.t, version100, l.program.Version)
	for range 2 {
		hello := l.online()
		require.Equal(l.t, stateFailed, hello.GetState())
		require.Equal(l.t, uplinkv1.UpgradeFailure_UPGRADE_FAILURE_START, hello.GetFailure())
		require.Equal(l.t, sign.detail(), string(hello.GetDetail()))
		require.NoError(l.t, l.assign(version110, nil))
		l.reports()
		l.after(24 * time.Hour)
		require.Empty(l.t, l.reports(), "tự thử lại bản đã lỗi")
		l.reboot()
	}
	require.Len(l.t, l.progress().Failed, 1)
	require.Empty(l.t, l.downloaded())
}

// Ca 19a: thời gian trong phiên cộng dồn qua các lần tắt máy bình thường, còn lần chạy bị sập thì không được cộng.
func TestTimeInSessionAddsUpOverCleanStops(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := newTrialLab(t, nil)
		stay := func(d time.Duration) {
			l.online()
			require.NoError(t, l.assign(version110, nil))
			l.after(d)
		}
		for range 5 { // Laptop tắt nhiều lần ở nhà, chưa gặp server.
			l.after(20 * time.Minute)
			l.reboot()
		}
		require.True(t, l.program.OnTrial())
		stay(4 * time.Minute)
		l.reboot()
		stay(5 * time.Minute)
		l.kill() // 5 phút này mất.
		l.boot()
		stay(5 * time.Minute)
		l.reboot()
		stay(59 * time.Second)
		require.True(t, l.program.OnTrial())
		l.after(time.Second)
		require.False(t, l.program.OnTrial())
		require.Nil(t, l.progress().Task)
	})
}

// Ca 19a: gói late_crash tắt mỗi lần, một phút sau khi nối được. Ba lần thì về bản cũ, và server biết ngay trong Hello.
func TestLateCrashRollsBack(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := newTrialLab(t, nil)
		for range maxUncleanStarts {
			require.Equal(t, version110, l.program.Version)
			require.Equal(t, stateRestarting, l.online().GetState())
			require.NoError(t, l.assign(version110, nil))
			l.after(lateFailureAfter)
			l.kill()
			l.boot()
		}
		l.broken(signUnclean)
	})
}

// Ca 19a: bản treo bị quay về sau 2 phút dù Máy không có mạng.
func TestHangingProgramRollsBackWithoutNetwork(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := newTrialLab(t, func(l *upgradeLab) { l.plays = behaviorHang })
		l.after(readyWithin)
		l.rolledBack()
		l.broken(signNotReady)
	})
}

// Ca 19b: gói dán số 1.1.0 mà chương trình khai 1.0.0. Không quay về thì Agent cài đi cài lại mãi.
func TestMislabelledPackageRollsBack(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := newTrialLab(t, func(l *upgradeLab) { l.body = `{"behavior":"ok","version":"1.0.0"}` })
		l.broken(signVersion)
	})
}

// Ca 19c (Đ10): từ trên Máy, chứng chỉ Gateway hết hạn trông y như bản mới hỏng TLS. Vì vậy lần đầu chỉ quay về, và bản tốt lên
// được ở lần sau mà không ai phải bấm.
func TestGatewayFailureDuringATrialIsTriedAgain(t *testing.T) {
	t.Parallel()
	for _, outage := range []time.Duration{10 * time.Minute, 15 * time.Minute, 40 * time.Minute} {
		for name, before := range map[string]func(*upgradeLab){
			"trước khi vào phiên": func(*upgradeLab) {},
			"sau khi đã vào phiên": func(l *upgradeLab) {
				l.online()
				require.NoError(l.t, l.assign(version110, nil))
				l.after(9 * time.Minute)
				l.offline()
			},
		} {
			t.Run(fmt.Sprintf("%s/%s", outage, name), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					l := newTrialLab(t, nil)
					before(l)
					passed := l.refusing(outage, true, errTLS)
					require.Equal(t, sessionWithin, passed)
					l.unsettled()
					l.after(outage - passed)
					l.again()
					l.accepted()
				})
			})
		}
	}
}

// Ca 19c, 19f và 19g: những gì có thể do server hay mạng thì được thử lại đúng một lần. Lần thứ hai vẫn vậy thì là bản mới hỏng.
// Bấm Thử lại thì đếm lại từ đầu, và lần đó chạy bản mới thật chứ không dùng kết luận cũ còn trong sổ.
func TestInconclusiveTrialFailsTheSecondTime(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		fail func(*testing.T, *upgradeLab) // Bản mới cư xử thế nào, tới lúc bị quay về.
		sign trialSign
	}{
		"hỏng TLS": {sign: signNoSession, fail: func(t *testing.T, l *upgradeLab) {
			require.Equal(t, sessionWithin, l.refusing(time.Hour, true, errTLS))
		}},
		"không nối được TCP": {sign: signOffline, fail: func(t *testing.T, l *upgradeLab) {
			require.Equal(t, offlineLimit, l.refusing(5*time.Hour, false, errTLS))
		}},
		"late_silent: bỏ phiên rồi không nối lại": {sign: signOffline, fail: func(t *testing.T, l *upgradeLab) {
			l.online()
			require.NoError(t, l.resend())
			l.after(lateFailureAfter)
			l.offline()
			l.after(offlineLimit - time.Second)
			require.True(t, l.program.OnTrial())
			require.Empty(t, l.done)
			l.after(time.Second)
		}},
		"no_upgrade: không nhận đích": {sign: signNoTarget, fail: func(_ *testing.T, l *upgradeLab) {
			l.online()
			l.after(defaultTrialPeriod)
		}},
		"nhận đích mà không ghi được": {sign: signNoTarget, fail: func(t *testing.T, l *upgradeLab) {
			l.online()
			l.blockProgress(true)
			require.Error(t, l.resend())
			require.Empty(t, l.reports(), "kết quả của bản đang chạy thử do bộ khởi động nói")
			l.after(defaultTrialPeriod)
			l.blockProgress(false)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newTrialLab(t, nil)
				tc.fail(t, l)
				l.unsettled()
				l.again()
				tc.fail(t, l)
				l.rolledBack()
				l.broken(tc.sign)

				l.online()
				require.NoError(t, l.assign(version110, func(v *uplinkv1.AgentVersionV1) { v.RetryAtUnixMs = 5 }))
				l.restarted()
				l.reports()
				require.Equal(t, version110, l.program.Version)
				tc.fail(t, l)
				l.rolledBack()
				require.Equal(t, stateWaiting, l.progress().Task.State)
				require.Equal(t, 1, l.progress().Task.TrialAttempts, "lần Thử lại đếm riêng")
				require.Equal(t, stateWaiting, l.online().GetState())
				l.after(time.Minute)
				l.restarted()
				l.accepted()
				require.Empty(t, l.progress().Failed, "chốt được thì không còn là bản lỗi")
			})
		})
	}
}

// Hai bộ đếm "không ở trong phiên" sống qua lần mất điện, và về 0 mỗi khi vào được phiên.
func TestOfflineTimeSurvivesRestarts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := newTrialLab(t, nil)
		l.after(110 * time.Minute)
		l.online()
		l.offline()
		l.after(70 * time.Minute)
		require.True(t, l.program.OnTrial())
		l.kill()
		l.boot()
		l.after(40 * time.Minute)
		l.reboot()
		l.after(9 * time.Minute)
		require.Empty(t, l.done)
		l.after(time.Minute)
		l.unsettled()
	})
}

// Ca 20: server tự nhận là nó đang bận thì không phải lỗi của bản mới. Server báo sai giao thức thì quay về ngay.
func TestBusyServerIsNotTheNewVersionsFault(t *testing.T) {
	t.Parallel()
	for _, reason := range []uplinkv1.CloseReason{uplinkv1.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE, uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN} {
		t.Run(reason.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newTrialLab(t, nil)
				require.Equal(t, 30*time.Minute, l.refusing(30*time.Minute, true, closedWith(reason)))
				require.True(t, l.program.OnTrial())
				l.refuse(true, closedWith(uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR))
				l.rolledBack()
				l.broken(signProtocol)
			})
		})
	}
}

// Ca 19g: bản tốt vẫn được chốt khi Agent Management vừa lùi giữa lúc chạy thử, khi database vừa khôi phục nên server không còn
// đích nào, và sau khi Agent Management dừng 15 phút mà phiên vẫn mở.
func TestGoodVersionSettlesDespiteServerTrouble(t *testing.T) {
	t.Parallel()
	for name, trouble := range map[string]func(*testing.T, *upgradeLab){
		"server vừa lùi về bản cũ": func(_ *testing.T, l *upgradeLab) {
			l.online()
			l.after(5 * time.Minute)
			l.offline()
			l.open(false)
			l.after(5 * time.Minute)
		},
		"database vừa khôi phục": func(t *testing.T, l *upgradeLab) {
			l.online()
			require.NoError(t, l.policy(&uplinkv1.AgentVersionV1{DecidedAtUnixMs: 9}))
			l.after(defaultTrialPeriod)
		},
		"Agent Management dừng 15 phút": func(_ *testing.T, l *upgradeLab) {
			l.online()
			l.after(defaultTrialPeriod)
			l.unsettled()
			l.after(5 * time.Minute)
			l.again()
			l.accepted()
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newTrialLab(t, nil)
				trouble(t, l)
				require.Equal(t, version110, l.program.Version)
				require.False(t, l.program.OnTrial())
				require.Empty(t, l.progress().Failed)
			})
		})
	}
}

// Máy tắt lúc gần đủ 10 phút, bật lại thì giờ đã đủ trước khi đích kịp tới. Bản tốt không được bị quay về vì vậy.
func TestTargetGetsTimeToArriveAfterARestart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := newTrialLab(t, nil)
		l.online()
		require.NoError(t, l.assign(version110, nil))
		l.after(9*time.Minute + 59*time.Second)
		l.reboot()
		l.online()
		l.after(targetGrace - time.Second)
		require.Empty(t, l.done)
		require.NoError(t, l.assign(version110, nil))
		l.after(time.Second)
		require.False(t, l.program.OnTrial())
	})
}

// Rút ngắn thời gian chạy thử cho lab thì hạn chờ đích vẫn là một phút: bản tốt trên máy chậm không bị quay về, còn đích tới là
// chốt ngay.
func TestShortTrialStillWaitsForTheTarget(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := newTrialLab(t, func(l *upgradeLab) { l.trial = 50 * time.Millisecond })
		l.online()
		l.after(targetGrace - time.Second)
		require.Empty(t, l.done)
		require.NoError(t, l.assign(version110, nil))
		l.after(0)
		require.False(t, l.program.OnTrial())
		require.Equal(t, version110, l.program.Version)
	})
}

// Đích đổi trong lúc bản mới đang chạy thử: quay về rồi thì cài đích mới, không cài lại bản cũ.
func TestTargetChangedDuringATrial(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := newTrialLab(t, nil)
		l.online()
		require.NoError(t, l.assign(version120, nil))
		require.Empty(t, l.reports(), "đang chạy thử thì chỉ cất nội dung đi")
		l.offline()
		l.refusing(time.Hour, true, errTLS)
		l.rolledBack()
		l.online()
		l.after(time.Minute)
		require.Equal(t, []string{"10m0s downloading 1.2.0", "10m0s restarting 1.2.0"}, l.reports())
		l.restarted()
		require.Equal(t, version120, l.program.Version)
	})
}

// Bên canh phân biệt được hỏng ở mạng với hỏng sau khi đã nối TCP, kể cả khi đi qua proxy: chỉ ca sau mới có thể là lỗi của bản
// mới trong 10 phút.
func TestTrialSeesWhetherTCPConnected(t *testing.T) {
	listen := func(serve func(net.Conn)) string {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					return // Bài thử đã đóng cổng.
				}
				serve(conn)
				_ = conn.Close()
			}
		}()
		return listener.Addr().String()
	}
	answer := func(line string) func(net.Conn) {
		return func(conn net.Conn) {
			if _, err := http.ReadRequest(bufio.NewReader(conn)); err == nil {
				_, _ = io.WriteString(conn, line)
			}
		}
	}
	closed := listen(func(net.Conn) {})
	noTLS := listen(func(net.Conn) {}) // Nhận kết nối rồi đóng ngay: bắt tay TLS hỏng.
	unused, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	refused := unused.Addr().String()
	require.NoError(t, unused.Close())
	for name, tc := range map[string]struct {
		cfg     Config
		reached bool
	}{
		"không ai nghe":              {cfg: Config{GatewayAddr: refused}},
		"TLS hỏng":                   {cfg: Config{GatewayAddr: noTLS}, reached: true},
		"proxy từ chối":              {cfg: Config{GatewayAddr: closed, ProxyURL: "http://" + listen(answer("HTTP/1.1 503 Service Unavailable\r\n\r\n"))}},
		"proxy cho qua rồi TLS hỏng": {cfg: Config{GatewayAddr: closed, ProxyURL: "http://" + listen(answer("HTTP/1.1 200 OK\r\n\r\n"))}, reached: true},
	} {
		t.Run(name, func(t *testing.T) {
			_, id, st := sessionAgent(t, nil)
			program := startOnTrial(t, filepath.Join(t.TempDir(), "agent.db"), version110, `{}`)
			defer program.abandon()
			tc.cfg.ServerName, tc.cfg.RootCAs = "cổng", x509.NewCertPool()
			tc.cfg.trial = newTrialWatch(program, tc.cfg)
			_, err := OpenSession(t.Context(), tc.cfg, id, st)
			require.Error(t, err)
			require.Equal(t, tc.reached, !tc.cfg.trial.state.reached.IsZero())
		})
	}
}

// Ca 19d: phần dùng chung không bị đụng tới, dù bản mới được chốt hay bị quay về. Lệnh đã làm không chạy lại, tệp cách ly vẫn khôi
// phục được, và mã gỡ cấp trước khi nâng vẫn đúng.
func TestUpgradeKeepsCommandsQuarantineAndUninstallCode(t *testing.T) {
	t.Parallel()
	for name, upgrade := range map[string]func(*upgradeLab){
		"đã chốt": func(l *upgradeLab) { l.accepted() },
		"đã quay về": func(l *upgradeLab) {
			l.refuse(true, closedWith(uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR))
			l.rolledBack()
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				machine, item := newRestoreLab(t, nil)
				agentID := uuid.NewString()
				installAs(t, machine.st, agentID)
				require.NoError(t, machine.st.saveSecret(t.Context(), agentID, 1, 0, secretOf(1)))
				scan := &uplinkv1.Command{
					CommandId: uuid.NewString(), ExpiresAtUnixMs: time.Now().Add(24 * time.Hour).UnixMilli(),
					Body: &uplinkv1.Command_Scan{Scan: &uplinkv1.ScanCommand{Mode: uplinkv1.ScanMode_SCAN_MODE_QUICK}},
				}
				machine.runner.accept(t.Context(), scan)
				time.Sleep(2 * time.Minute)
				synctest.Wait()
				require.Len(t, machine.scans, 1)
				machine.stop()

				l := newUpgradeLabAt(t, machine.path)
				l.online()
				require.NoError(t, l.assign(version110, nil))
				l.restarted()
				upgrade(l)
				l.shutdown()

				machine.start()
				defer func() { machine.stop() }()
				machine.online(0)
				machine.runner.accept(t.Context(), scan)
				time.Sleep(2 * time.Minute)
				synctest.Wait()
				require.Len(t, machine.scans, 1, "lệnh đã xong không quét lại")
				require.Equal(t, []QuarantinedFile{item}, quarantined(t, machine.st))
				state, reason := machine.outcomeOf(machine.restore(item.ItemID, invoiceBody))
				require.Equal(t, uplinkv1.CommandState_COMMAND_STATE_SUCCEEDED, state)
				require.Equal(t, noReason, reason)
				const today = 27 * 365 * 24 * time.Hour // Giờ giả bắt đầu từ năm 2000, sớm hơn mọi hạn ghi được vào mã.
				uninstaller, err := NewUninstaller(t.Context(), Config{ClockOffset: today}, machine.st)
				require.NoError(t, err)
				expires := time.Now().Add(today + time.Hour).Truncate(time.Minute)
				require.NoError(t, uninstaller.Authorize(t.Context(), codeFor(t, secretOf(1), agentID, expires)))
			})
		})
	}
}

// errPowerLoss là lỗi của mọi lần ghi sau khi Máy mất điện.
var errPowerLoss = errors.New("mất điện")

// powerOutcome là kết cục của một lần nâng cấp, để so lần mất điện với lần không mất.
type powerOutcome struct {
	version packagecontract.Version // Bản chạy sau cùng.
	settled bool                    // Ngăn đang dùng đã chốt.
	failed  []failedVersion         // Phiên bản không tự thử lại nữa.
	task    *upgradeTask            // Việc còn kể trong Hello.
	trials  int                     // Số lần chạy thử, đếm theo mã.
	kept    []string                // Phần đã tải còn trên đĩa.
}

// powerLab chạy trọn một lần nâng cấp nhiều lần, mỗi lần cắt điện ở những chỗ khác nhau.
type powerLab struct {
	t         *testing.T
	dir       string
	st        *State // Dùng chung: bài này không xét tệp trạng thái, và mở SQLite mỗi lần thì quá chậm.
	publisher *packagetest.Publisher
	// plays: bản mới cư xử thế nào ở lần chạy thử thứ nhất, thứ hai. silent ở đây là nối TCP được mà không vào được phiên.
	plays []programBehavior
	runs  int
}

// run đi từ 1.0.0 tới khi Máy đứng yên, cắt điện ngay trước lần ghi thứ cuts[0], cuts[1]…, đếm từ lúc bản cũ được phép cài.
// Trả kết cục và số lần ghi đã đếm.
func (p *powerLab) run(cuts ...int) (powerOutcome, int) {
	p.t.Helper()
	p.runs++
	dir := filepath.Join(p.dir, fmt.Sprint(p.runs))
	require.NoError(p.t, os.Mkdir(dir, 0o700))
	l := &upgradeLab{t: p.t, path: filepath.Join(dir, "agent.db"), publisher: p.publisher, free: math.MaxInt64, began: time.Now(), st: p.st, keepState: true}
	var (
		counting, off bool
		writes        int
		trials        []string
	)
	l.step = func(UpgradeStep) error { counting = true; return nil }
	l.power = func() error {
		if off {
			return errPowerLoss
		}
		if counting {
			writes++
			off = slices.Contains(cuts, writes)
		}
		if off {
			return errPowerLoss
		}
		return nil
	}
	running := false
	for steps := 0; ; steps++ {
		require.Less(p.t, steps, 40, "Máy không bao giờ đứng yên, cắt điện ở %v", cuts)
		if running {
			l.kill()
		}
		off = false // Có điện lại.
		l.plays = p.plays[min(len(trials), len(p.plays)-1)]
		if active, err := readActive(l.path); err == nil && slices.Contains(trials, active.TrialID) {
			l.plays = p.plays[min(len(trials), len(p.plays))-1] // Vẫn là lần chạy thử đang dở.
		}
		if err := l.tryBoot(); err != nil {
			require.ErrorIs(p.t, err, errPowerLoss)
			running = false
			continue
		}
		running = true
		if id := l.program.active.TrialID; id != "" && !slices.Contains(trials, id) {
			trials = append(trials, id)
		}
		if l.live(); off || len(l.done) > 0 {
			continue
		}
		break
	}
	progress := readUpgradeFile[upgradeProgress](p.t, l.path, progressFile)
	out := powerOutcome{
		version: l.program.Version, settled: !l.program.OnTrial(), failed: progress.Failed, task: progress.Task, trials: len(trials), kept: l.downloaded(),
	}
	l.kill()
	require.NoError(p.t, os.RemoveAll(dir))
	return out, writes
}

// readActive đọc tệp active của Máy ở stateFile; lỗi khi Máy chưa có ngăn nào.
func readActive(stateFile string) (activeSlot, error) {
	disk, err := viewUpgradeDisk(stateFile)
	if err != nil {
		return activeSlot{}, err
	}
	defer disk.close()
	var active activeSlot
	_, err = disk.read(activeFile, &active)
	return active, err
}

// live để chương trình vừa khởi động chạy tới khi nó tự dừng hoặc không còn gì để làm.
func (l *upgradeLab) live() {
	l.t.Helper()
	if l.program.OnTrial() && l.plays != behaviorOK {
		if l.plays == behaviorSilent {
			l.refusing(time.Hour, true, errTLS)
		} else {
			l.after(readyWithin) // crash đã dừng, hang vừa hết hạn.
		}
		return
	}
	if l.up == nil {
		return // Đã dừng ngay lúc bật.
	}
	l.online()
	_ = l.assign(version110, nil) // Mất điện thì không ghi được, và vòng ngoài thấy.
	l.after(defaultTrialPeriod + time.Minute)
}

// secondLossWithin: lần mất điện thứ hai rơi vào một trong chừng này lần ghi ngay sau lần thứ nhất. Đủ dài để phủ trọn một lần
// quay về và phần tính nó, hoặc trọn một lần cài; xét mọi cặp thì mất gần nửa phút mà không thêm ca nào khác loại.
const secondLossWithin = 12

// powerParts: số phần chạy song song của mỗi ca, mỗi phần lấy các lần mất điện thứ nhất cách nhau chừng này. Một phần chạy cả ca thì
// mất gần 20 giây.
const powerParts = 4

// Ca 19h: mất điện trước hoặc sau từng lần ghi đĩa, từ lúc được phép cài tới lúc Máy đứng yên, và hai lần mất điện liền nhau. Kết
// cục phải như khi không mất điện, và mỗi lần chạy thử được tính đúng một lần.
func TestPowerLossNeverChangesTheOutcome(t *testing.T) {
	failed := func(sign trialSign) powerOutcome {
		start := uplinkv1.UpgradeFailure_UPGRADE_FAILURE_START
		return powerOutcome{
			version: version100, settled: true,
			failed: []failedVersion{{Version: "1.1.0", Failure: start, Detail: sign.detail()}},
			task:   &upgradeTask{Version: "1.1.0", State: stateFailed, Failure: start, Detail: sign.detail()},
		}
	}
	upgraded := powerOutcome{version: version110, settled: true}
	for name, tc := range map[string]struct {
		plays  []programBehavior
		want   powerOutcome
		trials int
	}{
		"bản tốt":                     {plays: []programBehavior{behaviorOK}, want: upgraded, trials: 1},
		"bản tự tắt":                  {plays: []programBehavior{behaviorCrash}, want: failed(signUnclean), trials: 1},
		"bản treo":                    {plays: []programBehavior{behaviorHang}, want: failed(signNotReady), trials: 1},
		"hai lần không kết luận được": {plays: []programBehavior{behaviorSilent}, want: failed(signNoSession), trials: 2},
		"không kết luận được rồi chạy tốt": {plays: []programBehavior{behaviorSilent, behaviorOK}, want: upgraded, trials: 2},
	} {
		tc.want.trials = tc.trials
		for part := range powerParts {
			t.Run(fmt.Sprintf("%s, phần %d", name, part+1), func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					p := &powerLab{t: t, dir: t.TempDir(), publisher: packagetest.NewPublisher(t), plays: tc.plays}
					var err error
					p.st, err = OpenState(context.Background(), filepath.Join(p.dir, "agent.db"))
					require.NoError(t, err)
					defer func() { require.NoError(t, p.st.Close()) }()
					got, writes := p.run()
					require.Equal(t, tc.want, got, "không mất điện")
					require.Greater(t, writes, 10)
					for first := part + 1; first <= writes; first += powerParts {
						got, second := p.run(first)
						require.Equal(t, tc.want, got, "mất điện trước lần ghi %d", first)
						for again := first + 1; again <= min(second, first+secondLossWithin); again++ {
							got, _ := p.run(first, again)
							require.Equal(t, tc.want, got, "mất điện trước lần ghi %d và %d", first, again)
						}
					}
					t.Logf("%d lần ghi, %d lượt chạy", writes, p.runs)
				})
			})
		}
	}
}

// Hạ về bản thấp mà bản đó không khởi động được: Agent về bản cũ, và một lần Thử lại cho hạ tiếp bằng đúng dấu xác nhận đó,
// không cần xác nhận lại (06.21 mục 10; mục 18, ca 31d). Dấu chỉ coi là đã dùng khi bản đích đã chạy.
func TestFailedDowngradeIsRetriedWithoutANewConfirmation(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		lower := packagecontract.Version{0, 9, 0}
		// confirmed là đích có dấu xác nhận hạ, ghi cùng lúc với quyết định.
		confirmed := func(v *uplinkv1.AgentVersionV1) { v.DecidedAtUnixMs, v.DowngradeConfirmedAtUnixMs = 40, 40 }
		l := newUpgradeLab(t)
		l.online()
		require.NoError(t, l.assign(version100, nil)) // Dấu có sẵn ở nội dung đầu tiên thì Agent không dùng.
		l.plays = behaviorHang
		require.NoError(t, l.assign(lower, confirmed))
		l.restarted()
		require.Equal(t, lower, l.program.Version)
		l.after(readyWithin)
		l.rolledBack()
		require.Equal(t, version100, l.program.Version)
		require.Equal(t, stateFailed, l.online().GetState())

		l.plays = "" // Lần này bản thấp chạy tốt.
		require.NoError(t, l.assign(lower, func(v *uplinkv1.AgentVersionV1) {
			confirmed(v)
			v.RetryAtUnixMs = 50 // Lần Thử lại, không kèm xác nhận mới.
		}))
		l.restarted()
		require.Equal(t, lower, l.program.Version)
	})
}

// Ca 24b (06.21 mục 8.2 và 18): Máy đã lỗi 1.1.0, được cài tay đúng bản đó, hạ về 1.0.0 theo xác nhận, rồi được đặt lại 1.1.0.
// Bản đã chạy được thì không còn là bản lỗi, nên Agent tự lên lại mà không ai phải bấm Thử lại.
func TestFailedVersionInstalledByHandIsNotRememberedAsFailed(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := newUpgradeLab(t)
		l.online()
		l.plays = behaviorHang
		require.NoError(t, l.assign(version110, nil))
		l.restarted()
		l.after(readyWithin)
		l.rolledBack()
		require.Equal(t, stateFailed, l.online().GetState())

		l.plays = "" // Bản cài tay chạy tốt.
		l.installByHand(version110)
		require.Equal(t, version110, l.program.Version)
		require.NoError(t, l.resend()) // Agent xét lại đích và thấy mình đang chạy đúng bản đó.
		require.Empty(t, l.progress().Failed)

		l.online()
		lower := func(v *uplinkv1.AgentVersionV1) { v.DecidedAtUnixMs, v.DowngradeConfirmedAtUnixMs = 40, 40 }
		require.NoError(t, l.assign(version100, lower))
		l.restarted()
		require.Equal(t, version100, l.program.Version)
		l.online()
		require.NoError(t, l.assign(version100, lower)) // Bản chạy thử chỉ chốt khi đã nhận đích.
		l.after(defaultTrialPeriod)                     // Chốt xong thì Agent mới xét đích kế tiếp.
		require.False(t, l.program.OnTrial())
		require.Nil(t, l.progress().Task)

		require.NoError(t, l.assign(version110, func(v *uplinkv1.AgentVersionV1) { v.DecidedAtUnixMs = 60 }))
		l.restarted()
		require.Equal(t, version110, l.program.Version)
	})
}

// installByHand đóng vai người chạy bộ cài trên Máy: dừng Agent, ghi đè chương trình của ngăn đang chạy rồi khởi động lại. Tiến
// độ nâng cấp và danh tính giữ nguyên. Bài thử chỉ dùng khi ngăn đang chạy là ngăn đầu tiên.
func (l *upgradeLab) installByHand(version packagecontract.Version) {
	l.t.Helper()
	l.shutdown()
	disk, err := openUpgradeDisk(l.path)
	require.NoError(l.t, err)
	require.NoError(l.t, disk.createFirstSlot(version))
	disk.close()
	l.boot()
}
