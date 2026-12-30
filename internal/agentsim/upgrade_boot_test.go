package agentsim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
)

// Các phiên bản dùng trong bài thử nâng cấp.
var (
	version100 = packagecontract.Version{1, 0, 0}
	version110 = packagecontract.Version{1, 1, 0}
	version120 = packagecontract.Version{1, 2, 0}
)

// readUpgradeFile đọc một tệp JSON của thư mục nâng cấp.
func readUpgradeFile[T any](t *testing.T, stateFile, name string) T {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(stateFile+upgradeDirSuffix, name)) // #nosec G304 -- thư mục tạm của test
	require.NoError(t, err)
	var value T
	require.NoError(t, json.Unmarshal(data, &value))
	return value
}

// downloadedPackage đặt một gói đã kiểm vào thư mục tạm, như FetchPackage vừa tải xong. Trả thư mục và gói.
func downloadedPackage(t *testing.T, publisher *packagetest.Publisher, version packagecontract.Version, files ...packagetest.Content) (string, packagecontract.Package) {
	t.Helper()
	manifest := agentPackage()
	manifest.Version = version
	header := publisher.Sign(t, manifest, packagecontract.KindAgent, files...)
	pkg, err := header.Verify(publisher.Keys(t))
	require.NoError(t, err)
	return packagetest.Put(t, t.TempDir(), pkg.Manifest, header, files...), pkg
}

// behaviorContent là tệp behavior.json của một gói lab.
func behaviorContent(body string) packagetest.Content {
	return packagetest.Content{Name: behaviorFile, Data: []byte(body)}
}

// startOnTrial cài một gói vào ngăn trống của Máy ở stateFile rồi khởi động nó, như ngay sau một lần nâng cấp.
func startOnTrial(t *testing.T, stateFile string, version packagecontract.Version, body string) *Program {
	t.Helper()
	old, err := StartProgram(stateFile, version100)
	require.NoError(t, err)
	dir, pkg := downloadedPackage(t, packagetest.NewPublisher(t), version, behaviorContent(body))
	require.NoError(t, old.install(dir, pkg))
	require.NoError(t, old.switchSlot("lần-1"))
	require.NoError(t, old.Stop())
	program, err := StartProgram(stateFile, version100)
	require.NoError(t, err)
	return program
}

// Máy mới chạy phiên bản của bộ cài; từ lần sau thì ngăn quyết định, không phải cấu hình.
func TestFirstStartCreatesTheFirstSlot(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "agent.db")
	installed, err := InstalledVersion(stateFile, version110)
	require.NoError(t, err)
	require.Equal(t, version110, installed, "chưa cài gì thì theo cấu hình")
	require.NoDirExists(t, stateFile+upgradeDirSuffix, "chỉ hỏi phiên bản thì không được tạo ngăn")

	program, err := StartProgram(stateFile, version100)
	require.NoError(t, err)
	require.Equal(t, version100, program.Version)
	require.Equal(t, "a", program.Slot())
	require.False(t, program.OnTrial())
	require.NoError(t, program.Stop())

	installed, err = InstalledVersion(stateFile, version110)
	require.NoError(t, err)
	require.Equal(t, version100, installed)
}

// Bản mới chạy ở ngăn kia với một mã riêng. Tắt bình thường bao nhiêu lần cũng không sao; ba lần chết giữa chừng thì lần bật
// sau chạy bản cũ, và sổ giữ kết luận cho bản đó đọc.
func TestThreeUncleanStartsRollBack(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "agent.db")
	program := startOnTrial(t, stateFile, version110, `{"behavior":"ok"}`)
	require.Equal(t, version110, program.Version, "phiên bản lấy trong gói")
	require.Equal(t, "b", program.Slot())
	require.True(t, program.OnTrial())
	require.Equal(t, activeSlot{Slot: slotB, Previous: slotA, TrialID: "lần-1"}, readUpgradeFile[activeSlot](t, stateFile, activeFile))
	require.Equal(t, trialLog{TrialID: "lần-1", UncleanStarts: 1}, readUpgradeFile[trialLog](t, stateFile, trialFile))
	restart := func() {
		t.Helper()
		var err error
		program, err = StartProgram(stateFile, version100)
		require.NoError(t, err)
	}
	for range 5 {
		require.NoError(t, program.Stop())
		require.Equal(t, 0, readUpgradeFile[trialLog](t, stateFile, trialFile).UncleanStarts, "tắt máy bình thường không phải là hỏng")
		restart()
	}
	for want := 1; want <= maxUncleanStarts; want++ {
		require.Equal(t, version110, program.Version)
		require.Equal(t, want, readUpgradeFile[trialLog](t, stateFile, trialFile).UncleanStarts)
		program.abandon()
		restart()
	}
	require.Equal(t, version100, program.Version)
	require.False(t, program.OnTrial())
	require.Equal(t, activeSlot{Slot: slotA}, readUpgradeFile[activeSlot](t, stateFile, activeFile))
	require.Equal(t, trialLog{TrialID: "lần-1", UncleanStarts: 3, Verdict: signUnclean}, readUpgradeFile[trialLog](t, stateFile, trialFile))
	program.abandon()
}

// Ca 19h: chốt 1.1.0 rồi có người cài tay 1.0.0 và Máy lên lại 1.1.0 thì sổ mở lại từ đầu, dù cùng phiên bản.
func TestEveryTrialStartsAFreshLog(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "agent.db")
	program := startOnTrial(t, stateFile, version110, `{"behavior":"ok"}`)
	program.abandon()
	program, err := StartProgram(stateFile, version100)
	require.NoError(t, err)
	require.Equal(t, 2, readUpgradeFile[trialLog](t, stateFile, trialFile).UncleanStarts)
	require.NoError(t, program.commit())
	require.Equal(t, activeSlot{Slot: slotB}, readUpgradeFile[activeSlot](t, stateFile, activeFile))
	require.NoError(t, program.Stop())

	require.NoError(t, os.WriteFile(filepath.Join(stateFile+upgradeDirSuffix, activeFile), []byte(`{"slot":"a"}`), 0o600)) // Cài tay bản cũ.
	program, err = StartProgram(stateFile, version100)
	require.NoError(t, err)
	require.Equal(t, version100, program.Version)
	require.NoError(t, program.switchSlot("lần-2"))
	require.NoError(t, program.Stop())
	program, err = StartProgram(stateFile, version100)
	require.NoError(t, err)
	require.Equal(t, version110, program.Version)
	require.Equal(t, trialLog{TrialID: "lần-2", UncleanStarts: 1}, readUpgradeFile[trialLog](t, stateFile, trialFile))
	program.abandon()
}

// Ngăn mới không đọc được, hay chương trình khai phiên bản khác với gói (ca 19b), thì chạy ngay bản cũ mà không chờ ba lần.
func TestUnusableSlotRollsBackAtOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		body  string
		spoil bool // Làm hỏng behavior.json sau khi cài.
		want  trialSign
	}{
		"gói dán nhầm số":     {body: `{"behavior":"ok","version":"1.0.0"}`, want: signVersion},
		"ngăn không đọc được": {body: `{"behavior":"ok"}`, spoil: true, want: signUnreadable},
	} {
		t.Run(name, func(t *testing.T) {
			stateFile := filepath.Join(t.TempDir(), "agent.db")
			old, err := StartProgram(stateFile, version100)
			require.NoError(t, err)
			dir, pkg := downloadedPackage(t, packagetest.NewPublisher(t), version110, behaviorContent(tc.body))
			require.NoError(t, old.install(dir, pkg))
			require.NoError(t, old.switchSlot("lần-1"))
			require.NoError(t, old.Stop())
			if tc.spoil {
				require.NoError(t, os.WriteFile(filepath.Join(stateFile+upgradeDirSuffix, slotB.dir(), behaviorFile), []byte("{"), 0o600))
			}
			program, err := StartProgram(stateFile, version100)
			require.NoError(t, err)
			defer program.abandon()
			require.Equal(t, version100, program.Version)
			require.False(t, program.OnTrial())
			require.Equal(t, tc.want, readUpgradeFile[trialLog](t, stateFile, trialFile).Verdict)
		})
	}
}

// Cài hỏng thì ngăn đang chạy và tệp active còn nguyên.
func TestInstallRejectsAPackageItCannotRun(t *testing.T) {
	publisher := packagetest.NewPublisher(t)
	good, pkg := downloadedPackage(t, publisher, version110, behaviorContent(`{"behavior":"ok"}`))
	require.NoError(t, os.WriteFile(filepath.Join(good, behaviorFile), []byte(`{"behavior":"OK"}`), 0o600))
	odd, oddPkg := downloadedPackage(t, publisher, version110, behaviorContent(`{"behavior":"dance"}`))
	for name, tc := range map[string]struct {
		dir  string
		pkg  packagecontract.Package
		want string
	}{
		"tệp đổi sau khi đã kiểm": {dir: good, pkg: pkg, want: "tệp vừa cài"},
		"cách cư xử không biết":   {dir: odd, pkg: oddPkg, want: `behavior "dance"`},
		"mất gói đã tải":          {dir: filepath.Join(t.TempDir(), "không-có"), pkg: pkg, want: "mở gói đã tải"},
	} {
		t.Run(name, func(t *testing.T) {
			stateFile := filepath.Join(t.TempDir(), "agent.db")
			program, err := StartProgram(stateFile, version100)
			require.NoError(t, err)
			defer program.abandon()
			require.ErrorContains(t, program.install(tc.dir, tc.pkg), tc.want)
			installed, err := InstalledVersion(stateFile, version110)
			require.NoError(t, err)
			require.Equal(t, version100, installed)
		})
	}
}

// Bộ khởi động chạy lại từ đĩa sau mỗi lần nâng cấp và mỗi lần quay về, và dừng hẳn với mọi kết quả khác.
func TestRunProgramsRestartsAfterAnUpgrade(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "agent.db")
	done := errors.New("xong bài thử")
	dir, pkg := downloadedPackage(t, packagetest.NewPublisher(t), version110, behaviorContent(`{}`))
	var ran []packagecontract.Version
	err := RunPrograms(t.Context(), stateFile, version100, func(_ context.Context, program *Program) error {
		ran = append(ran, program.Version)
		switch len(ran) {
		case 1:
			require.NoError(t, program.install(dir, pkg))
			require.NoError(t, program.switchSlot("lần-1"))
			return ErrRestartToUpgrade
		case 2:
			require.NoError(t, program.rollBack(signNoSession))
			return ErrRolledBack
		}
		return done
	})
	require.ErrorIs(t, err, done)
	require.Equal(t, []packagecontract.Version{version100, version110, version100}, ran)
}

// Chương trình được bảo dừng, hay dừng vì server và mạng, thì có dấu dừng sạch. Tự tắt, hay bị server báo sai giao thức, thì
// không.
func TestOnlyOrderlyStopsAreClean(t *testing.T) {
	closed := func(reason uplinkv1.CloseReason) error {
		return fmt.Errorf("mở phiên: %w", &SessionClosedError{Reason: reason})
	}
	for name, tc := range map[string]struct {
		err   error
		clean bool
	}{
		"được bảo dừng":             {clean: true},
		"lệnh gỡ ở tiến trình khác": {err: ErrUninstalling, clean: true},
		"đăng ký lại ở nơi khác":    {err: errReenrolledElsewhere, clean: true},
		"bị thu hồi":                {err: closed(uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED), clean: true},
		"server trả lỗi lạ":         {err: fmt.Errorf("gửi: %w", status.Error(codes.Internal, "hỏng")), clean: true},
		"luồng đã dừng từ trước":    {err: &StreamStoppedError{}, clean: true},
		"sai giao thức":             {err: closed(uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR)},
		"tự tắt":                    {err: ErrProgramDied},
		"đọc tệp lỗi":               {err: errors.New("đĩa hỏng")},
	} {
		t.Run(name, func(t *testing.T) {
			stateFile := filepath.Join(t.TempDir(), "agent.db")
			startOnTrial(t, stateFile, version110, `{}`).abandon()
			before := readUpgradeFile[trialLog](t, stateFile, trialFile).UncleanStarts
			err := RunPrograms(t.Context(), stateFile, version100, func(context.Context, *Program) error { return tc.err })
			require.ErrorIs(t, err, tc.err)
			want := before
			if !tc.clean {
				want++
			}
			require.Equal(t, want, readUpgradeFile[trialLog](t, stateFile, trialFile).UncleanStarts)
		})
	}
}

// enrolledState mở tệp trạng thái ở path và ghi vào đó một bản cài đã đăng ký. Phía gọi đóng.
func enrolledState(t *testing.T, path string) *State {
	t.Helper()
	st, err := OpenState(t.Context(), path)
	require.NoError(t, err)
	skipSync(t, st)
	id := storedIdentity{installID: "bản-cài", machineGUID: "máy", privateKey: []byte{1}, agentID: "agent", certificate: []byte{2}}
	require.NoError(t, st.saveInstall(t.Context(), currentInstall, id))
	require.NoError(t, st.saveEnrollment(t.Context(), currentInstall, id))
	return st
}

// Gói lab đóng vai bản lỗi, dưới sự canh chừng của bộ khởi động: crash tắt ngay; hang bị quay về sau 2 phút, silent sau 2 giờ,
// và không bản nào chạm tới server.
func TestLabPackagesPlayBrokenPrograms(t *testing.T) {
	for behavior, tc := range map[programBehavior]struct {
		want  error
		after time.Duration
		sign  trialSign
	}{
		behaviorCrash:  {want: ErrProgramDied},
		behaviorHang:   {want: ErrRolledBack, after: readyWithin, sign: signNotReady},
		behaviorSilent: {want: ErrRolledBack, after: offlineLimit, sign: signOffline},
	} {
		t.Run(string(behavior), func(t *testing.T) {
			stateFile := tempState(t)
			body, err := json.Marshal(programFile{Behavior: behavior})
			require.NoError(t, err)
			program := startOnTrial(t, stateFile, version110, string(body))
			defer program.abandon()
			synctest.Test(t, func(t *testing.T) {
				st := enrolledState(t, stateFile)
				defer func() { require.NoError(t, st.Close()) }()
				started := time.Now()
				// Không có cấu hình cổng agent nào: chạm tới Hold thật thì bài thử đỏ ngay.
				err := program.Hold(t.Context(), Config{Log: slog.New(slog.DiscardHandler)}, Identity{}, st, nil)
				require.ErrorIs(t, err, tc.want)
				require.Equal(t, tc.after, time.Since(started))
				require.Equal(t, tc.sign, readUpgradeFile[trialLog](t, stateFile, trialFile).Verdict)
			})
		})
	}
}

// Ca 19d: bản mới đổi khuôn tệp trạng thái. Lúc chạy thử nó không được đổi, nên coi như không đọc được và bị quay về; bản cũ còn
// nguyên danh tính và hàng đợi.
func TestTrialNeverChangesTheSharedStateFile(t *testing.T) {
	stateFile := tempState(t)
	program := startOnTrial(t, stateFile, version120, `{"behavior":"ok"}`)
	synctest.Test(t, func(t *testing.T) {
		st := enrolledState(t, stateFile)
		enqueueRecords(t, st, 3)
		// Bỏ dấu của migration cuối: với binary này, tệp thành một khuôn cũ còn phải nâng.
		var latest int64
		require.NoError(t, st.db.QueryRowContext(t.Context(), `SELECT max(version_id) FROM goose_db_version`).Scan(&latest))
		mark := func(query string) {
			_, err := st.db.ExecContext(t.Context(), query, latest)
			require.NoError(t, err)
		}
		mark(`DELETE FROM goose_db_version WHERE version_id = ?`)

		_, err := program.OpenState(t.Context(), stateFile)
		require.ErrorIs(t, err, errStateLayout)
		started := time.Now()
		require.ErrorIs(t, program.HoldUnreadable(t.Context(), Config{Log: slog.New(slog.DiscardHandler)}, err), ErrRolledBack)
		require.Equal(t, readyWithin, time.Since(started))
		program.abandon()
		var migrated bool
		require.NoError(t, st.db.QueryRowContext(t.Context(), `SELECT EXISTS (SELECT 1 FROM goose_db_version WHERE version_id = ?)`, latest).Scan(&migrated))
		require.False(t, migrated, "bản đang chạy thử đã đổi khuôn")

		mark(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, 1)`) // Với bản cũ, tệp vẫn đúng khuôn của nó.
		require.NoError(t, st.Close())
		program, err = StartProgram(stateFile, version100)
		require.NoError(t, err)
		defer program.abandon()
		require.Equal(t, version100, program.Version)
		st, err = program.OpenState(t.Context(), stateFile)
		require.NoError(t, err)
		defer func() { require.NoError(t, st.Close()) }()
		require.NoError(t, st.readable(t.Context()))
		waiting, err := st.pending(t.Context(), uplinkv1.Stream_STREAM_TELEMETRY, 10, 1<<20)
		require.NoError(t, err)
		require.Len(t, waiting.items, 3)
		require.ErrorIs(t, program.HoldUnreadable(t.Context(), Config{}, errStateLayout), errStateLayout, "ngăn đã chốt thì không còn bản nào để về")
	})
}

// Chương trình chết vì bộ nhận diện thì được bật lại sau vài giây như Windows làm, và lần chạy thử thấy đó là một lần khởi động dở;
// chết vì chính nó thì để phía gọi quyết định.
func TestContentCrashRestartsTheProgram(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		var runs []time.Duration
		err := RunPrograms(t.Context(), filepath.Join(t.TempDir(), "agent.db"), version100, func(context.Context, *Program) error {
			if runs = append(runs, time.Since(began)); len(runs) < 3 {
				return ErrContentCrashed
			}
			return ErrProgramDied
		})
		require.ErrorIs(t, err, ErrProgramDied)
		require.Equal(t, []time.Duration{0, contentRestartDelay, 2 * contentRestartDelay}, runs)

		ctx, stop := context.WithCancel(t.Context())
		require.NoError(t, RunPrograms(ctx, filepath.Join(t.TempDir(), "agent.db"), version100, func(context.Context, *Program) error {
			stop() // Máy tắt trong lúc dịch vụ chưa kịp bật lại.
			return ErrContentCrashed
		}))
	})
}
