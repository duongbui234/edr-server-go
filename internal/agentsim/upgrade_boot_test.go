package agentsim

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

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

// Bản mới chạy ở ngăn kia với một mã riêng. Sổ chạy thử đếm lần khởi động không có dấu dừng sạch, và mở lại từ đầu cho mỗi
// lần chạy thử.
func TestTrialLogCountsUncleanStarts(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "agent.db")
	program := startOnTrial(t, stateFile, version110, `{"behavior":"ok"}`)
	require.Equal(t, version110, program.Version, "phiên bản lấy trong gói")
	require.Equal(t, "b", program.Slot())
	require.True(t, program.OnTrial())
	require.Equal(t, activeSlot{Slot: slotB, Previous: slotA, TrialID: "lần-1"}, readUpgradeFile[activeSlot](t, stateFile, activeFile))
	require.Equal(t, trialLog{TrialID: "lần-1", UncleanStarts: 1}, readUpgradeFile[trialLog](t, stateFile, trialFile))

	require.NoError(t, program.Stop())
	require.Equal(t, 0, readUpgradeFile[trialLog](t, stateFile, trialFile).UncleanStarts, "tắt máy bình thường không phải là hỏng")

	for want := 1; want <= 2; want++ { // Hai lần chết giữa chừng.
		program, err := StartProgram(stateFile, version100)
		require.NoError(t, err)
		program.abandon()
		require.Equal(t, want, readUpgradeFile[trialLog](t, stateFile, trialFile).UncleanStarts)
	}

	program, err := StartProgram(stateFile, version100)
	require.NoError(t, err)
	require.NoError(t, program.switchSlot("lần-2"))
	require.NoError(t, program.Stop())
	program, err = StartProgram(stateFile, version100)
	require.NoError(t, err)
	require.Equal(t, trialLog{TrialID: "lần-2", UncleanStarts: 1}, readUpgradeFile[trialLog](t, stateFile, trialFile), "sổ của lần trước không áp cho lần này")
	require.NoError(t, program.commit())
	require.Equal(t, activeSlot{Slot: slotA}, readUpgradeFile[activeSlot](t, stateFile, activeFile))
	require.NoError(t, program.Stop())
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

// Bộ khởi động chạy lại từ đĩa sau mỗi lần nâng cấp, và dừng hẳn với mọi kết quả khác.
func TestRunProgramsRestartsAfterAnUpgrade(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "agent.db")
	broken := errors.New("đĩa hỏng")
	dir, pkg := downloadedPackage(t, packagetest.NewPublisher(t), version110, behaviorContent(`{}`))
	var ran []packagecontract.Version
	err := RunPrograms(t.Context(), stateFile, version100, func(_ context.Context, program *Program) error {
		ran = append(ran, program.Version)
		if len(ran) > 1 {
			return broken
		}
		require.NoError(t, program.install(dir, pkg))
		require.NoError(t, program.switchSlot("lần-1"))
		return ErrRestartToUpgrade
	})
	require.ErrorIs(t, err, broken)
	require.Equal(t, []packagecontract.Version{version100, version110}, ran)
	require.Equal(t, 0, readUpgradeFile[trialLog](t, stateFile, trialFile).UncleanStarts, "dừng vì lỗi khác vẫn là dừng sạch")

	err = RunPrograms(t.Context(), stateFile, version100, func(context.Context, *Program) error { return ErrProgramDied })
	require.ErrorIs(t, err, ErrProgramDied)
	require.Equal(t, 1, readUpgradeFile[trialLog](t, stateFile, trialFile).UncleanStarts)
}

// Gói lab đóng vai bản lỗi: crash tắt ngay, hang và silent sống mà không nối server.
func TestLabPackagesPlayBrokenPrograms(t *testing.T) {
	for behavior, dies := range map[programBehavior]bool{behaviorCrash: true, behaviorHang: false, behaviorSilent: false} {
		t.Run(string(behavior), func(t *testing.T) {
			stateFile := filepath.Join(t.TempDir(), "agent.db")
			body, err := json.Marshal(programFile{Behavior: behavior})
			require.NoError(t, err)
			program := startOnTrial(t, stateFile, version110, string(body))
			defer program.abandon()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
				defer cancel()
				started := time.Now()
				// Không có cấu hình cổng agent nào: chạm tới Hold thật thì bài thử đỏ ngay.
				err := program.Hold(ctx, Config{}, Identity{}, nil, nil)
				if dies {
					require.ErrorIs(t, err, ErrProgramDied)
					return
				}
				require.NoError(t, err)
				require.Equal(t, time.Hour, time.Since(started), "chỉ dừng khi được bảo dừng")
			})
		})
	}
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
