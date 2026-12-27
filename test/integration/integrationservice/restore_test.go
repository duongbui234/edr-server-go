package integrationservice_test

// Khôi phục PostgreSQL của Integration Service về một bản sao cũ (LLD 06.22 mục 6.6, phiếu 10
// Phase 5), bằng pg_dump và pg_restore thật với đúng cờ của scripts/lab-restore.sh. Ca khôi
// phục khi dịch vụ đang chạy nằm ở send_test.go (vị trí bị lùi giữa chừng) và resend_test.go
// (đang gửi lại).

import (
	"io"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	tcexec "github.com/testcontainers/testcontainers-go/exec"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
)

// inPostgres chạy một công cụ của PostgreSQL trong container thử và đòi nó thoát 0. Mật khẩu
// superuser đã nằm ở biến PGPASSWORD của container.
func inPostgres(t *testing.T, command ...string) {
	t.Helper()
	code, output, err := pgContainer.Exec(t.Context(), command, tcexec.Multiplexed())
	require.NoError(t, err)
	out, err := io.ReadAll(output)
	require.NoError(t, err)
	require.Zero(t, code, "%v: %s", command, out)
}

// backup chụp database của test như "lab-restore.sh backup" và trả tên tệp trong container.
func (l *lab) backup(t *testing.T) string {
	t.Helper()
	file := "/tmp/" + l.database + ".dump"
	inPostgres(t, "pg_dump", "-h", "127.0.0.1", "-U", "postgres", "-Fc", "-f", file, l.database)
	return file
}

// restore nạp tệp đè lên database của test rồi chạy migration như job
// integration-service-migrate, đúng thứ tự của "lab-restore.sh restore".
func (l *lab) restore(t *testing.T, file string) {
	t.Helper()
	inPostgres(t, "pg_restore", "-h", "127.0.0.1", "-U", "postgres", "--clean", "--if-exists",
		"--single-transaction", "--exit-on-error", "-d", l.database, file)
	require.NoError(t, integrationservice.Migrate(t.Context(), l.open(t, "integration_service_migration")))
}

// TestRestoringAnOlderCopyBringsBackItsConfigAndSendsAgainFromThere: khôi phục lúc dịch vụ đã
// dừng thì cấu hình, khoảng chưa gửi và vị trí cùng lùi về bản sao. Chạy lại, SIEM nhận lại
// mọi bản phát sau lúc sao lưu với đúng ID cũ, và việc gửi đi tiếp.
func TestRestoringAnOlderCopyBringsBackItsConfigAndSendsAgainFromThere(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	before := s.publishFindings(t, 3)
	delivered(t, before, receiver)
	eventually(t, func() bool { return s.position(t) == 3 }, "đã commit ba bản đầu")
	file := s.backup(t) // Như lab: chụp lúc dịch vụ đang chạy.

	after := s.publishFindings(t, 3)
	delivered(t, append(before, after...), receiver)
	eventually(t, func() bool { return s.position(t) == 6 }, "đã commit ba bản sau")
	s.disable(version, receiver.Port) // Đổi cấu hình sau bản sao: phải mất khi khôi phục.
	eventually(t, func() bool { return len(s.gaps()) == 1 }, "luồng gửi đã áp lần tắt")

	s.stop() // lab-restore.sh dừng dịch vụ trước khi nạp.
	s.restore(t, file)

	restored := s.stored()
	require.Equal(t, version, restored.GetVersion(), "cấu hình quay về bản sao")
	require.True(t, restored.GetEnabled(), "lần tắt sau bản sao không còn")
	require.EqualValues(t, 2, restored.GetMinSeverity())
	require.Empty(t, s.gaps(), "khoảng của lần tắt đó cũng không còn")
	require.EqualValues(t, 3, s.position(t), "vị trí lùi cùng bản sao")

	s.startLoop(t, prometheus.NewRegistry(), nil) // Dịch vụ chạy lại.
	// Ba bản sau lúc sao lưu tới SIEM lần thứ hai, cùng ID.
	eventually(t, func() bool {
		got := deliveries(t, receiver.Frames())
		for _, id := range after {
			if got[id] < 2 {
				return false
			}
		}
		return true
	}, "gửi lại từ lúc sao lưu")
	eventually(t, func() bool { return s.position(t) == 6 }, "đã bắt kịp topic")
	fresh := s.publishFindings(t, 1)
	delivered(t, append(append(before, after...), fresh...), receiver)
}

// TestAResendStillRunningInTheRestoredCopyRunsAgain: bản sao chụp lúc một lần gửi lại đang
// chạy thì khôi phục xong lần đó chạy tiếp tới hết, dù trước lúc khôi phục nó đã xong.
func TestAResendStillRunningInTheRestoredCopyRunsAgain(t *testing.T) {
	t.Parallel()
	r := newSlowResend(t, 600, 200) // Chừng 3 giây, đủ để chụp lúc đang chạy.
	file := r.backup(t)
	r.waitResend(t, r.id, contract.ResendDone)
	delivered(t, r.missed, r.receiver)
	r.stop()

	r.restore(t, file)
	restored := r.overview().GetResend()
	require.Equal(t, contract.ResendRunning, restored.GetState(), "bản sao chụp lúc đang gửi")
	require.Less(t, restored.GetSentCount(), uint64(len(r.missed)), "và chưa gửi hết")

	r.startLoop(t, prometheus.NewRegistry(), func(o *siem.LoopOptions) { o.ResendRate = 500 })
	done := r.waitResend(t, r.id, contract.ResendDone)
	require.GreaterOrEqual(t, done.GetSentCount(), uint64(len(r.missed)), "chạy tiếp từ chỗ trong bản sao tới hết")
	delivered(t, r.missed, r.receiver)
}
