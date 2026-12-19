package identityaccess_test

import (
	"database/sql"
	"io"
	"log/slog"
	"net/netip"
	"net/url"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/duongbui234/edr-server-go/internal/identityaccess"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// TestBootstrap kiểm quyền runtime, tài khoản đầu tiên và bằng chứng trên PostgreSQL thật.
func TestBootstrap(t *testing.T) {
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
	adminDB, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })
	for _, stmt := range []string{
		`CREATE ROLE identity_access_migration LOGIN PASSWORD 'migration-test'`,
		`CREATE ROLE identity_access_runtime LOGIN PASSWORD 'runtime-test'`,
		`CREATE DATABASE edr_identity_access OWNER identity_access_migration`,
		`REVOKE CONNECT ON DATABASE edr_identity_access FROM PUBLIC`,
		`GRANT CONNECT ON DATABASE edr_identity_access TO identity_access_runtime`,
	} {
		if _, err := adminDB.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}

	// openRole kết nối database IAM bằng đúng một role, từ DSN của container tạm.
	openRole := func(role, password string) *sql.DB {
		t.Helper()
		roleURL, err := url.Parse(dsn)
		if err != nil {
			t.Fatal(err)
		}
		roleURL.Path = "/edr_identity_access"
		roleURL.User = url.UserPassword(role, password)
		db, err := postgres.Open(ctx, roleURL.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	owner := openRole("identity_access_migration", "migration-test")
	runtime := openRole("identity_access_runtime", "runtime-test")
	cidrs := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	if err := identityaccess.Migrate(ctx, owner, cidrs); err != nil {
		t.Fatal(err)
	}

	recorder := audit.New("identity-access", slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	store := identityaccess.NewStore(runtime, recorder)
	if err := store.InitAdmin(ctx, "first-admin", []byte("test-password-long-enough"), "1000"); err != nil {
		t.Fatal(err)
	}
	var role, event string
	if err := runtime.QueryRowContext(ctx, `SELECT role FROM iam_users WHERE username = 'first-admin'`).Scan(&role); err != nil || role != "administrator" {
		t.Fatalf("vai trò = %q, lỗi = %v", role, err)
	}
	if err := owner.QueryRowContext(ctx, `SELECT action FROM audit_events WHERE outcome = 'success'`).Scan(&event); err != nil || event != "admin.init" {
		t.Fatalf("hành động kiểm toán = %q, lỗi = %v", event, err)
	}
}
