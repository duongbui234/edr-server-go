package integration

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/health"
)

// TestEmergencyRevocationEvidenceFailureReported kiểm ticket 24 mục 3: khi
// cả kiểm toán lẫn bằng chứng dự phòng đều không ghi được, giao dịch bị
// huỷ, chứng chỉ vẫn dùng được, và sự cố được báo bằng log cùng metric
// edr_emergency_revocation_evidence_total{result="failed"} của chính tiến
// trình Agent Management. Log không chứa thông tin xác thực nào của lab.
func TestEmergencyRevocationEvidenceFailureReported(t *testing.T) {
	ctx := t.Context()
	broker := enrollmentAlertBroker(t)
	l := startLab(t)
	token := l.createToken(t, 1)
	id, st := enrolledAgent(t, l, token)

	// Chạy Agent Management đầy đủ (Run) để metric được đăng ký như runtime,
	// với registry và log của ca thử để đọc lại.
	logFile, err := os.Create(filepath.Join(t.TempDir(), "agent-management.log"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = logFile.Close() })
	registry := prometheus.NewRegistry()
	l.stopAgentManagement()
	cfg := l.managementConfig
	cfg.KafkaBrokers = []string{broker} // Run cần Kafka cho outbox và agent.status.
	startObservedManagement(t, cfg, slog.New(slog.NewTextHandler(logFile, &slog.HandlerOptions{Level: slog.LevelDebug})), registry)
	client, actor := pendingAdmin(t, l)
	// Đợi gRPC của Run nhận kết nối trước khi gửi yêu cầu thu hồi.
	require.Eventually(t, func() bool {
		callCtx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		_, err := client.ListMachines(callCtx, &am.ListMachinesRequest{Actor: actor, Limit: 1})
		return err == nil
	}, 10*time.Second, 50*time.Millisecond)
	req := emergencyTarget(t, client, actor, id)
	actorID, err := uuid.Parse(actor.GetUserId())
	require.NoError(t, err)

	// Chặn cả hai đường ghi, chỉ cho actor của ca này. UUID đã được parse.
	_, err = managementOwnerDB.ExecContext(ctx, fmt.Sprintf(`
		ALTER TABLE audit_events ADD CONSTRAINT test_evidence_failure_audit
		  CHECK (actor_id <> '%s') NOT VALID;
		ALTER TABLE emergency_revocation_evidence ADD CONSTRAINT test_evidence_failure_evidence
		  CHECK (actor_id <> '%s') NOT VALID`, actorID, actorID))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := managementOwnerDB.Exec(`
			ALTER TABLE audit_events DROP CONSTRAINT IF EXISTS test_evidence_failure_audit;
			ALTER TABLE emergency_revocation_evidence DROP CONSTRAINT IF EXISTS test_evidence_failure_evidence`)
		require.NoError(t, err)
	})
	_, err = client.EmergencyRevokeCertificate(ctx, req)
	require.Equal(t, codes.Unavailable, status.Code(err))

	// Giao dịch bị huỷ: chứng chỉ chưa thu hồi và còn mở phiên được.
	require.False(t, l.storedAgent(t, id.AgentID).revoked)
	openSession(t, l, id, st).Close()
	var evidence int
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx, `
		SELECT count(*) FROM emergency_revocation_evidence WHERE actor_id = $1`, actorID).Scan(&evidence))
	require.Zero(t, evidence)

	// Metric: đúng một lần "failed", không có "stored".
	require.Equal(t, map[string]float64{"failed": 1}, evidenceCounter(t, registry))

	logs, err := os.ReadFile(logFile.Name())
	require.NoError(t, err)
	text := string(logs)
	require.Contains(t, text, "đường kiểm toán thu hồi khẩn cấp gặp lỗi")
	require.Contains(t, text, "fallback_evidence=failed")
	require.Contains(t, text, "metric=edr_emergency_revocation_evidence_total")
	// Thông tin xác thực của lab: mật khẩu PostgreSQL, token đăng ký, khoá
	// riêng của Agent CA, của danh tính mTLS nội bộ và khoá mã hoá bí mật mã
	// gỡ. Lỗi SQL thô cũng không được lọt ra (có thể mang nội dung dòng).
	secrets := []string{"test-only-password", token, cfg.DatabaseURL}
	for _, path := range []string{filepath.Join(cfg.CADir, "ca.key"), cfg.InternalTLSKeyFile} {
		secrets = append(secrets, pemBody(t, path)...)
	}
	uninstallKey, err := os.ReadFile(filepath.Join(cfg.UninstallKeyDir, cfg.UninstallKeyVersion))
	require.NoError(t, err)
	secrets = append(secrets, hex.EncodeToString(uninstallKey), base64.StdEncoding.EncodeToString(uninstallKey))
	for _, secret := range append(secrets, "violates check constraint", "Failing row") {
		require.NotContains(t, text, secret, "log sự cố lộ dữ liệu nhạy cảm")
	}
}

// startObservedManagement chạy agentmanagement.Run với cfg, ghi log vào log
// và metric vào registry do ca thử giữ. Trả hàm dừng; t.Cleanup cũng dừng.
//
// Bài gọi hàm này trên database dùng chung thì không được chạy song song. Lúc khởi
// động, Run tính lại policy đích của mọi nhóm, tức xoá nội dung mà các bài policy vừa đặt
// thẳng vào bảng cho nhóm của chúng.
func startObservedManagement(t *testing.T, cfg agentmanagement.Config, log *slog.Logger, registry *prometheus.Registry) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	rt := &app.Runtime{
		Log:     log,          // Log của tiến trình, đọc lại để kiểm nội dung.
		Health:  health.New(), // Run đăng ký kiểm tra PostgreSQL vào đây.
		Metrics: registry,     // Metric thật mà Run đăng ký, đọc qua Gather.
	}
	go func() {
		defer close(done)
		if err := agentmanagement.Run(ctx, rt, cfg); err != nil {
			t.Errorf("Agent Management chạy: %v", err)
		}
	}()
	stop := func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("Agent Management chưa dừng")
		}
	}
	t.Cleanup(stop)
	return stop
}

// evidenceCounter đọc edr_emergency_revocation_evidence_total từ registry,
// trả giá trị theo nhãn result; map rỗng khi chưa có lần đếm nào.
func evidenceCounter(t *testing.T, registry *prometheus.Registry) map[string]float64 {
	t.Helper()
	families, err := registry.Gather()
	require.NoError(t, err)
	out := map[string]float64{}
	for _, family := range families {
		if family.GetName() != "edr_emergency_revocation_evidence_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "result" {
					out[label.GetValue()] = metric.GetCounter().GetValue()
				}
			}
		}
	}
	return out
}

// pemBody trả các dòng base64 dài của tệp PEM path, đủ để nhận ra khoá nếu
// nó bị in vào log, bỏ dòng BEGIN/END vốn không bí mật.
func pemBody(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		if len(line) >= 32 && !strings.HasPrefix(line, "-----") {
			lines = append(lines, line)
		}
	}
	require.NotEmpty(t, lines, path)
	return lines
}
