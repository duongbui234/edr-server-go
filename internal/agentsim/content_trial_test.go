package agentsim

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// Tệp này thử hai luật đếm lần chết chạy cùng nhau: lần chạy thử bản Agent mới của bộ khởi động (06.21 mục 8.4) và sổ bộ nhận
// diện của Agent (06.20 mục 24.4). Bộ khởi động, bên canh và contentAgent đều là thật; server và lượt tải do contentLab đóng vai.

// watchTrial trả bên canh thật của chương trình đang chạy thử, với thời gian chạy thử mặc định. Gọi trong synctest.
func watchTrial(program *Program) *trialWatch {
	return newTrialWatch(program, Config{Log: slog.New(slog.DiscardHandler)})
}

// Bản Agent mới làm Máy chết ba lần lúc chạy thử: bộ nhận diện không bị tính lần nào, kể cả khi công cụ quét cũng chết theo, và
// Máy quay về bản cũ vẫn chạy đúng bộ nhận diện đó. Từ đó lần chết của bản cũ lại được đếm như thường.
func TestDeathsDuringATrialBelongToTheNewAgent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		running := l.publish("1.1.0", "ok")
		l.uses(running, 200)
		l.shutdown() // Bản Agent cũ dừng sạch để khởi động lại vào bản mới.

		program := startOnTrial(t, l.path, version110, `{"behavior":"ok"}`)
		for range maxUncleanStarts {
			require.True(t, program.OnTrial())
			l.watch = watchTrial(program)
			l.boot()
			l.after(2 * time.Minute)
			l.faults <- ContentEngineDied
			synctest.Wait()
			l.kill()
			program.abandon()
			var err error
			program, err = StartProgram(l.path, version100)
			require.NoError(t, err)
		}
		defer program.abandon()
		require.Equal(t, version100, program.Version, "lần bật thứ tư chạy bản cũ")
		require.False(t, program.OnTrial())

		l.watch = nil
		l.boot()
		require.Equal(t, running.Version, l.lastStatus().GetLoadedVersion())
		require.Zero(t, l.lastStatus().GetCrashes())
		require.Empty(t, l.failures())
		l.kill()
		l.boot()
		require.EqualValues(t, 1, l.lastStatus().GetCrashes(), "bản đã chốt chết thì tính cho bộ nhận diện")
	})
}

// Bên canh chốt ngăn mới thì bộ nhận diện được đổi lại ngay, và từ đó lần chết tính cho nó.
func TestKeptAgentVersionCountsContentDeathsAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		l.shutdown()
		program := startOnTrial(t, l.path, version110, `{"behavior":"ok"}`)
		defer program.abandon()

		l.watch = watchTrial(program)
		l.boot()
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		verdict := make(chan trialSign, 1)
		go func(w *trialWatch) { verdict <- w.run(ctx) }(l.watch)
		l.assign(l.publish("1.1.0", "ok"), 200)
		l.after(time.Minute)
		require.Empty(t, l.requests(), "đang chạy thử thì không đổi bộ nhận diện")

		l.watch.ready()
		l.watch.entered(false) // Server không nhận báo cáo nâng cấp: không phải chờ đích.
		l.after(defaultTrialPeriod + 2*l.loadTime)
		require.False(t, program.OnTrial())
		require.Equal(t, signNone, <-verdict)
		require.Len(t, l.requests(), 1)
		require.Equal(t, "1.1.0", l.running())
		require.Equal(t, stopRunning, l.ledger().Stop)
		l.kill()
		l.watch = nil
		l.boot()
		require.EqualValues(t, 1, l.lastStatus().GetCrashes())
	})
}

// Bộ nhận diện đang làm Agent chết, 90 giây sau mỗi lần nạp hay bật, không để một lần nâng cấp Agent lọt vào giữa: nó chưa chạy
// yên đủ thời gian chạy thử nên Agent chưa khởi động lại. Ba lần chết vì vậy tính cho nó, không cho bản Agent mới.
func TestAgentUpgradeNeverStartsWhileContentKeepsKilling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newContentLab(t)
		l.uses(l.publish("1.0.0", "ok"), 100)
		l.uses(l.publish("1.1.0", "late_crash"), 200)
		for range maxContentCrashes {
			l.after(lateCrashAfter - 10*time.Second) // Đã chạy hơn một phút mà chưa tới lúc chết.
			require.False(t, l.agent.claimRestart())
			l.crashed()
		}
		require.Equal(t, "1.0.0", l.running())
		require.Equal(t, []string{"1.1.0 CRASH"}, l.failures())
		require.False(t, l.agent.claimRestart(), "bản vừa về cũng chưa tin được")
		l.after(defaultTrialPeriod)
		require.True(t, l.agent.claimRestart())
		l.agent.releaseRestart()
	})
}
