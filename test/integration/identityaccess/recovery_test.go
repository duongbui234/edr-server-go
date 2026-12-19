package identityaccess_test

import (
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/netip"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/duongbui234/edr-server-go/internal/identityaccess"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// TestRecoverAdmin kiểm đường khôi phục trên PostgreSQL với quyền runtime thật.
func TestRecoverAdmin(t *testing.T) {
	ctx := t.Context()
	pg, err := tcpostgres.Run(ctx, "postgres:16.16-alpine", tcpostgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, pg)
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close() })
	execRecoverySQL(t, owner, "CREATE ROLE identity_access_runtime LOGIN PASSWORD 'runtime-test'")
	if err := identityaccess.Migrate(ctx, owner, []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}); err != nil {
		t.Fatal(err)
	}
	roleURL, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	roleURL.User = url.UserPassword("identity_access_runtime", "runtime-test")
	runtime, err := postgres.Open(ctx, roleURL.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	recorder := audit.New("identity-access", slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	store := identityaccess.NewStore(runtime, recorder)
	const oldPassword = "Initial-admin-2026"
	if err := store.InitAdmin(ctx, "recovery-admin", []byte(oldPassword), "1000"); err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	if err := runtime.QueryRowContext(ctx, "SELECT id FROM iam_users WHERE username = 'recovery-admin'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	execRecoverySQL(t, owner, "UPDATE iam_security_policy SET password_history_count = 1")
	execRecoverySQL(t, owner, "UPDATE iam_users SET manually_locked = true, failed_logins = 5, locked_until = now() + interval '1 hour' WHERE id = $1", id)
	execRecoverySQL(t, owner, `
		INSERT INTO iam_sessions (token_digest, user_id, credential_version, csrf_token, ip, restricted,
			created_at, last_active_at, idle_deadline, absolute_deadline)
		VALUES ($1, $2, 1, $1, '192.0.2.1', false, now(), now(), now() + interval '30 min', now() + interval '12 hours')
	`, make([]byte, 32), id)
	readState := func() (string, bool) {
		t.Helper()
		var hash string
		var recovered bool
		if err := owner.QueryRowContext(ctx, `
			SELECT password_hash, must_change_password AND NOT manually_locked AND failed_logins = 0
				AND locked_until IS NULL AND credential_version = 2
				AND EXISTS (SELECT FROM iam_sessions WHERE user_id = $1 AND end_reason = 'admin_recovery')
				AND EXISTS (SELECT FROM iam_security_policy WHERE '203.0.113.9'::inet <<= ANY(allowed_admin_cidrs) AND version = 2)
			FROM iam_users WHERE id = $1
		`, id).Scan(&hash, &recovered); err != nil {
			t.Fatal(err)
		}
		return hash, recovered
	}
	password := []byte("Temporary-admin-2026")
	cidr := netip.MustParsePrefix("203.0.113.9/32")
	if err := store.RecoverAdmin(ctx, id, []byte(oldPassword), "1002", "access_lost", cidr); err == nil {
		t.Fatal("khôi phục chấp nhận mật khẩu hiện hành khi bật lịch sử")
	}
	execRecoverySQL(t, owner, "REVOKE INSERT ON audit_events FROM identity_access_runtime")
	if err := store.RecoverAdmin(ctx, id, password, "1002", "access_lost", cidr); !errors.Is(err, audit.ErrWrite) {
		t.Fatalf("lỗi thu hồi ghi kiểm toán = %v", err)
	}
	hash, recovered := readState()
	if recovered || !identityaccess.VerifyPassword([]byte(oldPassword), hash) {
		t.Fatal("lỗi kiểm toán đã thay đổi trạng thái khôi phục")
	}
	execRecoverySQL(t, owner, "GRANT INSERT ON audit_events TO identity_access_runtime")
	execRecoverySQL(t, owner, "UPDATE iam_users SET role = 'read_only' WHERE id = $1", id)
	if err := store.RecoverAdmin(ctx, id, password, "1002", "access_lost", cidr); err == nil {
		t.Fatal("khôi phục được tài khoản Read-only")
	}
	execRecoverySQL(t, owner, "UPDATE iam_users SET role = 'administrator', deleted_at = $2 WHERE id = $1", id, time.Now())
	if err := store.RecoverAdmin(ctx, id, password, "1002", "access_lost", cidr); err == nil {
		t.Fatal("khôi phục được tài khoản đã xoá")
	}
	execRecoverySQL(t, owner, "UPDATE iam_users SET deleted_at = NULL WHERE id = $1", id)
	if err := store.RecoverAdmin(ctx, id, password, "1002", "access_lost", cidr); err != nil {
		t.Fatal(err)
	}
	hash, recovered = readState()
	if !recovered || !identityaccess.VerifyPassword(password, hash) {
		t.Fatal("khôi phục thiếu mật khẩu tạm, mở khoá, thu hồi phiên hoặc CIDR cứu hộ")
	}
	var actor, target, reason string
	if err := owner.QueryRowContext(ctx, `
		SELECT actor_id, object_id, operation_reason FROM audit_events
		WHERE actor_type = 'operator' AND action = 'admin.recover' AND outcome = 'success'
	`).Scan(&actor, &target, &reason); err != nil || actor != "1002" || target != id.String() || reason != "access_lost" {
		t.Fatalf("kiểm toán khôi phục = %q %q %q, lỗi = %v", actor, target, reason, err)
	}
}

// execRecoverySQL bố trí tình trạng tài khoản và sự cố quyền ghi bằng owner của DB thử.
func execRecoverySQL(t *testing.T, db *sql.DB, statement string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), statement, args...); err != nil {
		t.Fatal(err)
	}
}
