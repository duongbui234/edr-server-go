// Ca thử hàng chờ kiểm toán của bốn nguồn ghi còn lại (06.23 mục 8.1 và 8.8)
// trên PostgreSQL thật: Detection Engine, Alert Management, Event Search và
// edr-dlq. Nguồn Agent Management kiểm trong audit_sender_test.go.
package integration

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/dlq"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// TestAuditSourcesQueueOldAndNewRecords: nâng cấp từ lược đồ Đợt 3 xếp hàng
// mọi bản ghi đã có (người dùng, 24/12/2026); sau đó bản ghi role chạy vừa ghi
// cũng vào hàng, vòng gửi khoá và xoá được dòng, còn tự chèn hay sửa bản tin
// thì bị từ chối.
func TestAuditSourcesQueueOldAndNewRecords(t *testing.T) {
	ctx := t.Context()
	// Một container, mỗi nguồn một database như provision.sh.
	pg, err := tcpostgres.Run(ctx, "postgres:16.16-alpine", tcpostgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, pg)
	require.NoError(t, err)
	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	server, err := postgres.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Close() })

	for _, source := range []struct {
		service string                                      // Cột service của bản ghi.
		dir     string                                      // Thư mục migration dưới internal/.
		role    string                                      // Role chạy của service.
		before  int64                                       // Phiên bản lược đồ của Đợt 3.
		migrate func(ctx context.Context, db *sql.DB) error // Đường nâng cấp thật.
	}{
		{"detection-engine", "detectionengine", "detection_engine_runtime", 3, detectionengine.Migrate},
		{"alert-management", "alertmanagement", "alert_management_runtime", 2, alertmanagement.Migrate},
		{"event-search", "eventsearch", "event_search_runtime", 1, eventsearch.Migrate},
		{"edr-dlq", "dlq", "dlq_runtime", 1, dlq.Migrate},
	} {
		t.Run(source.service, func(t *testing.T) {
			database := "audit_" + source.dir
			for _, statement := range []string{
				`CREATE DATABASE ` + database,
				`CREATE ROLE ` + source.role + ` LOGIN PASSWORD 'role-test'`,
			} {
				_, err := server.ExecContext(t.Context(), statement)
				require.NoError(t, err)
			}
			target, err := url.Parse(dsn)
			require.NoError(t, err)
			target.Path = "/" + database
			owner := openTestDB(t, target.String())
			target.User = url.UserPassword(source.role, "role-test")
			runtime := openTestDB(t, target.String())

			provider, err := goose.NewProvider(goose.DialectPostgres, owner, os.DirFS("../../internal/"+source.dir+"/migrations"))
			require.NoError(t, err)
			_, err = provider.UpTo(t.Context(), source.before)
			require.NoError(t, err)
			insert := func(db *sql.DB) uuid.UUID {
				id := uuid.New()
				_, err := db.ExecContext(t.Context(), `
					INSERT INTO audit_events (id, occurred_at, service, event_type, actor_type, actor_id, action,
						object_type, outcome, request_id)
					VALUES ($1, now(), $2, 'test', 'system', 'test', 'test.write', 'audit', 'success', $3)`,
					id, source.service, uuid.New())
				require.NoError(t, err)
				return id
			}
			queued := func(id uuid.UUID) int {
				var n int
				require.NoError(t, owner.QueryRowContext(t.Context(), `
					SELECT count(*) FROM audit_outbox
					WHERE audit_id = $1 AND record->>'id' = $1::text AND record->>'service' = $2`,
					id, source.service).Scan(&n))
				return n
			}
			old := insert(owner)
			require.NoError(t, source.migrate(t.Context(), owner))
			require.Equal(t, 1, queued(old), "bản ghi trước nâng cấp chưa vào hàng chờ")
			require.Equal(t, 1, queued(insert(runtime)), "bản ghi mới của role chạy chưa vào hàng chờ")

			// Vòng gửi khoá dòng rồi xoá dòng đã được xác nhận.
			tx, err := runtime.BeginTx(t.Context(), nil)
			require.NoError(t, err)
			var id uuid.UUID
			require.NoError(t, tx.QueryRowContext(t.Context(),
				`SELECT audit_id FROM audit_outbox ORDER BY queued_at, audit_id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id))
			_, err = tx.ExecContext(t.Context(), `DELETE FROM audit_outbox WHERE audit_id = $1`, id)
			require.NoError(t, err)
			require.NoError(t, tx.Rollback())

			for _, statement := range []string{
				`INSERT INTO audit_outbox (audit_id, record) VALUES (gen_random_uuid(), '{}')`,
				`UPDATE audit_outbox SET record = '{}'`,
				`TRUNCATE audit_outbox`,
			} {
				_, err := runtime.ExecContext(t.Context(), statement)
				var denied *pgconn.PgError
				require.ErrorAs(t, err, &denied, statement)
				require.Equal(t, "42501", denied.Code, statement) // insufficient_privilege
			}
		})
	}
}

// openTestDB mở pool tới dsn và tự đóng khi test xong.
func openTestDB(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := postgres.Open(t.Context(), dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}
