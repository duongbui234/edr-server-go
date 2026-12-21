package integration

// Agent giả lập chịu được restart (ticket 09, việc 0.4 "giữ khoá, danh tính
// và hàng đợi qua lần restart"; 06.1 "Hợp đồng gửi và mở lại phiên").
//
// Giới hạn tới ticket 02 và 03 của Phase 2 (06.1 việc mở 12): "server nhận
// mỗi bản ghi một lần" chỉ kiểm được qua mốc HelloResult báo (Agent
// Management lưu, ADR 0010), vì Gateway chưa ghi bản ghi vào Redpanda; server
// chưa đối chiếu last_seen_ack trong Hello nên test không thấy được agent gửi
// mốc nào.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// agentSimLoopEnv: có biến này thì tiến trình test là tiến trình con của
// TestAgentSimSurvivesKill (xem TestMain và runAgentSimLoop).
const agentSimLoopEnv = "EDR_TEST_AGENT_SIM_LOOP"

// runAgentSimLoop chạy lệnh "edr-agent-sim kt05" liên tục trong tiến trình
// con, mỗi lần chạy trọn in một dòng kết quả, tới khi bị giết. Cấu hình đọc
// từ EDR_AGENT_SIM_* như binary thật.
//
// Trả mã thoát 1 khi một lần chạy lỗi (lỗi in ra stderr); không bao giờ trả
// khi mọi lần chạy đều thành công.
func runAgentSimLoop() int {
	for {
		if err := agentsim.Main(context.Background(), []string{"kt05"}, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "edr-agent-sim kt05:", err)
			return 1
		}
	}
}

// Agent giả lập dừng sau khi xếp hàng mà chưa gửi: lần chạy sau gửi cả bản
// ghi còn sót, đúng số thứ tự (spec Phase 0: restart giữ hàng đợi).
func TestAgentSimSendsQueuedRecordsAfterRestart(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	sim := lab.simConfig(lab.createToken(t, 1))
	path := filepath.Join(t.TempDir(), "agent.db")

	// Lần chạy một: đăng ký và xếp ba bản ghi rồi "chết" trước khi mở phiên.
	st, err := agentsim.OpenState(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := agentsim.EnsureEnrolled(context.Background(), sim, st); err != nil {
		t.Fatal(err)
	}
	enqueueKT05(t, st)
	_ = st.Close()

	report := runKT05WithStateFile(t, sim, path)
	want := agentsim.FlushResult{Batches: 1, Acked: 6, AckedSeq: 6}
	if report.Flush != want {
		t.Fatalf("sau restart: %+v, mong đợi %+v", report.Flush, want)
	}
}

// killRounds: số lần giết agent giả lập trong TestAgentSimSurvivesKill. Phần
// lớn một lần chạy KT-05 nằm sau bước xếp hàng (nối, mở phiên, gửi), nên với
// từng ấy lần giết ở điểm ngẫu nhiên, gần như chắc có lần rơi sau bước đó.
const killRounds = 8

// Agent giả lập bị giết (SIGKILL) ở điểm ngẫu nhiên trong một lần chạy,
// nhiều lần liên tiếp: lúc đang ghi hàng đợi, lúc đang gửi lô, giữa lúc
// server đã Ack và lúc ghi mốc vào tệp. Sau đó tệp trạng thái vẫn nguyên
// vẹn, agent vẫn là agent cũ (không Enroll lại, cùng queue_epoch), và mọi số
// thứ tự đã cấp đều tới server: mốc HelloResult bằng mốc agent và số kế tiếp đứng
// ngay sau mốc.
func TestAgentSimSurvivesKill(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	path := filepath.Join(t.TempDir(), "agent.db")
	items, err := agentsim.KT05Records(kt05Seed)
	if err != nil {
		t.Fatal(err)
	}
	// perRun: số bản ghi mỗi lần chạy KT-05 xếp vào hàng đợi.
	perRun := int64(len(items))

	st, err := agentsim.OpenState(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(lab.createToken(t, 1)), st)
	_ = st.Close()
	if err != nil {
		t.Fatal(err)
	}
	epoch := queueEpoch(t, path)

	completed := 0
	for range killRounds {
		completed += runAgentSimUntilKilled(t, lab, path)
	}

	if err := agentsim.VerifyState(context.Background(), path); err != nil {
		t.Fatalf("sau khi bị giết: %v", err)
	}
	if again := queueEpoch(t, path); string(again) != string(epoch) {
		t.Fatalf("queue_epoch sau khi bị giết = %x, mong đợi giữ nguyên %x", again, epoch)
	}
	st, err = agentsim.OpenState(context.Background(), path)
	if err != nil {
		t.Fatalf("mở lại trạng thái sau khi bị giết: %v", err)
	}
	defer func() { _ = st.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
	defer cancel()
	// Không token: Enroll lại là lỗi, nên chạy được là đã dùng định danh cũ.
	report, err := agentsim.RunKT05(ctx, lab.simConfig(""), st, kt05Seed)
	if err != nil {
		t.Fatalf("KT-05 sau khi bị giết: %v", err)
	}
	if report.Enrolled || report.AgentID != id.AgentID {
		t.Fatalf("sau khi bị giết: agent %s (Enroll lại: %v), mong đợi giữ %s", report.AgentID, report.Enrolled, id.AgentID)
	}

	acked := report.Flush.AckedSeq
	// Mỗi lần chạy trọn và lần chạy cuối xếp đúng perRun bản ghi. Mốc vượt
	// con số đó là có lần bị giết sau khi đã xếp hàng; không có thì các lần
	// giết đều rơi trước bước xếp hàng và test chưa thử được ca cần thử.
	minimum := perRun * int64(completed+1)
	if acked <= minimum {
		t.Fatalf("mốc %d sau %d lần chạy trọn: không lần giết nào rơi sau bước xếp hàng", acked, completed)
	}
	// Enqueue là một giao dịch: bị giết giữa chừng thì không có lần xếp hàng
	// nào chỉ ghi được một phần.
	if acked%perRun != 0 {
		t.Fatalf("mốc %d không là bội của %d: có lần xếp hàng chỉ ghi một phần", acked, perRun)
	}
	if cursor := helloTelemetry(t, lab, id, st); cursor != acked {
		t.Fatalf("HelloResult báo mốc %d, mong đợi %d", cursor, acked)
	}
	// Hàng đợi đã rỗng: bản ghi kế tiếp nhận số ngay sau mốc, tức không số
	// nào đã cấp mà chưa tới server.
	if first, _, err := st.Enqueue(context.Background(), uplinkv1.Stream_STREAM_TELEMETRY, items); err != nil || first != acked+1 {
		t.Fatalf("số kế tiếp = %d (lỗi %v), mong đợi %d", first, err, acked+1)
	}
}

// runAgentSimUntilKilled chạy agent giả lập ở tiến trình con trên tệp path,
// đo một lần chạy KT-05 trọn, rồi giết (SIGKILL) ở một điểm ngẫu nhiên trong
// lần chạy kế tiếp. Đo thay vì đoán, để dưới -race hay trên CI chậm điểm giết
// vẫn rải đều qua các bước của một lần chạy.
//
// Tham số:
//   - t:    test đang chạy.
//   - lab:  lab đích (địa chỉ Gateway, tệp CA).
//   - path: tệp trạng thái đã đăng ký.
//
// Trả số lần KT-05 tiến trình con báo chạy trọn trước khi chết.
func runAgentSimUntilKilled(t *testing.T, lab *lab, path string) int {
	t.Helper()
	// "-test.run=^$": tiến trình con không chạy test nào; TestMain thấy
	// agentSimLoopEnv và chạy runAgentSimLoop.
	cmd := exec.Command(os.Args[0], "-test.run=^$") // #nosec G204 -- chính binary test
	cmd.Env = append(os.Environ(), append(lab.simEnv(path), agentSimLoopEnv+"=1")...)
	// stderr: lỗi của tiến trình con, in khi test đỏ. exec chép xong vào
	// đây trước khi Wait trả, nên đọc sau Wait không tranh chấp.
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Test đỏ giữa chừng thì vẫn giết tiến trình con, để nó không chạy tiếp
	// và goroutine đọc stdout thoát khi ống đóng.
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })

	// completedRuns nhận một tín hiệu cho mỗi dòng kết quả, tức mỗi lần chạy
	// trọn; đóng khi ống stdout đóng (tiến trình con chết). Không đệm: dòng
	// nào cũng được đếm đúng một lần, ở phía test.
	completedRuns := make(chan struct{})
	go func() {
		defer close(completedRuns)
		for sc := bufio.NewScanner(stdout); sc.Scan(); {
			completedRuns <- struct{}{}
		}
	}()
	// waitRun chờ một lần chạy trọn; tiến trình con chết hay quá hạn thì test đỏ.
	waitRun := func() {
		select {
		case _, ok := <-completedRuns:
			if !ok {
				_ = cmd.Wait()
				t.Fatalf("agent giả lập dừng trước khi bị giết: %s", stderr.String())
			}
		case <-time.After(sessionTimeout):
			t.Fatal("agent giả lập không chạy trọn KT-05 trong hạn")
		}
	}

	waitRun()
	started := time.Now()
	waitRun()
	runDuration := time.Since(started)
	completed := 2
	time.Sleep(rand.N(runDuration))
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	for range completedRuns {
		completed++
	}
	var exit *exec.ExitError
	// ExitCode -1: tiến trình kết thúc vì tín hiệu, ở đây là SIGKILL của test;
	// mã khác nghĩa là nó tự thoát vì lỗi trước khi bị giết.
	if err := cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != -1 {
		t.Fatalf("agent giả lập thoát vì %v, mong đợi bị SIGKILL: %s", err, stderr.String())
	}
	return completed
}

// Agent giả lập gửi lô rồi tắt trước khi ghi Ack vào tệp (server đã nhận,
// agent không biết). Chạy lại: cùng agent, không Enroll; HelloResult báo mốc
// server, agent bỏ các bản ghi tới mốc đó và chỉ gửi phần còn lại (06.1, "Mở
// phiên và đối chiếu mốc": agent mất Ack). Ca agent chia lại lô cho phần đã
// gửi mà chưa có Ack chờ server giữ chỗ (06.1 việc mở 12).
func TestAgentSimResendsOnlyUnackedRecordsAfterRestart(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	path := filepath.Join(t.TempDir(), "agent.db")
	items, err := agentsim.KT05Records(kt05Seed)
	if err != nil {
		t.Fatal(err)
	}

	// Lần chạy một: xếp sáu bản ghi (1–6), gửi lô 1–4 bằng frame thô để
	// server Ack mà tệp trạng thái không ghi mốc, rồi "tắt".
	st, err := agentsim.OpenState(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(lab.createToken(t, 1)), st)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, _, err := st.Enqueue(context.Background(), uplinkv1.Stream_STREAM_TELEMETRY, items); err != nil {
			t.Fatal(err)
		}
	}
	session := openSession(t, lab, id, st)
	first4 := [][]byte{items[0], items[1], items[2], items[0]}
	reply, err := session.Send(batchFrame(1, 4, mustPayload(t, first4)))
	if err != nil || reply.GetAck().GetReceived().GetAckedSeq() != 4 {
		t.Fatalf("lô 1–4: %v (lỗi %v), mong đợi Ack 4", reply, err)
	}
	session.Close()
	_ = st.Close()

	// Lần chạy hai: không token, nên chỉ chạy được bằng định danh đã lưu.
	st, err = agentsim.OpenState(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	again, enrolled, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(""), st)
	if err != nil || enrolled || again.AgentID != id.AgentID {
		t.Fatalf("sau restart: agent %s (Enroll lại: %v, lỗi %v), mong đợi giữ %s", again.AgentID, enrolled, err, id.AgentID)
	}
	session = openSession(t, lab, again, st)
	ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
	defer cancel()
	res, err := session.Flush(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := (agentsim.FlushResult{Batches: 1, Acked: 2, AckedSeq: 6}); res != want {
		t.Fatalf("sau restart: %+v, mong đợi chỉ gửi 5–6: %+v", res, want)
	}
	session.Close()
	if cursor := helloTelemetry(t, lab, again, st); cursor != 6 {
		t.Fatalf("HelloResult báo mốc %d, mong đợi 6", cursor)
	}
}

// Xoá tệp trạng thái là cài mới (spec Phase 0, "Agent giả lập"): khoá,
// chứng chỉ, hàng đợi cũ mất theo tệp. Không token thì agent giả lập báo
// lỗi thay vì tự nhận một định danh; có token thì Enroll ra agent_id mới,
// queue_epoch mới, số thứ tự bắt đầu lại từ 1. Agent cũ vẫn còn ở server.
func TestDeletedStateFileIsNewInstall(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 2)
	path := filepath.Join(t.TempDir(), "agent.db")
	before := runKT05WithStateFile(t, lab.simConfig(token), path)
	epochBefore := queueEpoch(t, path)
	// Giữ bản sao tệp của bản cài cũ để cuối test đọc mốc của agent cũ qua
	// HelloResult, như máy cũ được khôi phục từ ảnh đĩa.
	oldInstall := copyStateFile(t, path)

	if err := agentsim.RemoveState(path); err != nil {
		t.Fatal(err)
	}

	st, err := agentsim.OpenState(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
	defer cancel()
	_, err = agentsim.RunKT05(ctx, lab.simConfig(""), st, kt05Seed)
	_ = st.Close()
	if err == nil {
		t.Fatal("tệp trạng thái đã xoá, không token: KT-05 chạy được, mong đợi lỗi chưa đăng ký")
	}

	after := runKT05WithStateFile(t, lab.simConfig(token), path)
	if !after.Enrolled || after.AgentID == before.AgentID {
		t.Fatalf("sau khi xoá tệp: agent %s (Enroll: %v), mong đợi Enroll ra agent mới khác %s", after.AgentID, after.Enrolled, before.AgentID)
	}
	if want := (agentsim.FlushResult{Batches: 1, Acked: 3, AckedSeq: 3}); after.Flush != want {
		t.Fatalf("sau khi xoá tệp: %+v, mong đợi số bắt đầu lại từ 1: %+v", after.Flush, want)
	}
	if string(queueEpoch(t, path)) == string(epochBefore) {
		t.Fatal("sau khi xoá tệp: queue_epoch giữ nguyên, mong đợi epoch mới")
	}
	old, err := agentsim.OpenState(context.Background(), oldInstall)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = old.Close() }()
	oldID, _, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(""), old)
	if err != nil || oldID.AgentID != before.AgentID {
		t.Fatalf("bản sao tệp cũ: agent %s, lỗi %v, mong đợi %s", oldID.AgentID, err, before.AgentID)
	}
	if cursor := helloTelemetry(t, lab, oldID, old); cursor != 3 {
		t.Fatalf("HelloResult của agent cũ báo mốc %d, mong đợi giữ 3", cursor)
	}
}

// copyStateFile chép tệp trạng thái đã đóng ở path (kèm -wal, -shm nếu còn)
// sang thư mục tạm của test.
//
// Tham số:
//   - path: tệp trạng thái; không State nào đang mở nó.
//
// Trả đường dẫn bản sao; dừng test khi đọc hay ghi lỗi.
func copyStateFile(t *testing.T, path string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), filepath.Base(path))
	for _, suffix := range []string{"", "-wal", "-shm"} {
		data, err := os.ReadFile(path + suffix)
		if errors.Is(err, os.ErrNotExist) && suffix != "" {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst+suffix, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

// queueEpoch đọc queue_epoch trong tệp trạng thái path.
//
// Tham số:
//   - t:    test đang chạy.
//   - path: tệp trạng thái; không State nào khác đang mở nó.
//
// Trả epoch đã lưu (QueueEpoch tạo mới nếu tệp chưa có).
func queueEpoch(t *testing.T, path string) []byte {
	t.Helper()
	st, err := agentsim.OpenState(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	epoch, err := st.QueueEpoch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return epoch
}
