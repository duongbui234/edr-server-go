package integrationservice_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// TestRuntimeRoleStaysInsideItsOwnDatabase: role runtime của Integration Service
// không nối được vào database của dịch vụ khác (ADR 0009).
func TestRuntimeRoleStaysInsideItsOwnDatabase(t *testing.T) {
	t.Parallel()
	for _, database := range []string{
		"edr_agent_management", "edr_agent_gateway", "edr_identity_access", "edr_dlq",
		"edr_event_search", "edr_alert_management", "edr_detection_engine",
	} {
		db, err := postgres.Open(t.Context(), dsnFor(database, "integration_service_runtime"))
		if db != nil {
			_ = db.Close() // Chỉ tới đây khi test sắp hỏng.
		}
		require.ErrorContains(t, err, "permission denied for database", database)
	}
}

// TestRuntimeRoleHasOnlyTheGrantsItNeeds: chiếm được dịch vụ cũng không xoá hay sửa
// được dấu vết kiểm toán, không sửa được lược đồ, và không tự chèn được bản tin vào
// hàng chờ kiểm toán.
func TestRuntimeRoleHasOnlyTheGrantsItNeeds(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for _, statement := range []string{
		`DELETE FROM audit_events`,
		`UPDATE audit_events SET action = 'x'`,
		`SELECT * FROM audit_events`,
		`INSERT INTO audit_outbox (audit_id, record) VALUES (gen_random_uuid(), '{}')`,
		`UPDATE audit_outbox SET record = '{}'`,
		`DELETE FROM siem_config`,
		`DELETE FROM siem_status`,
		`CREATE TABLE stray (id integer)`,
	} {
		_, err := l.runtime.ExecContext(t.Context(), statement)
		require.ErrorContains(t, err, "permission denied", statement)
	}
	// Đường ghi kiểm toán thật: thêm một dòng là trigger tự xếp nó vào hàng chờ.
	_, err := l.runtime.ExecContext(t.Context(), `INSERT INTO audit_events
		(id, occurred_at, service, event_type, actor_type, actor_id, action, object_type, outcome, request_id)
		VALUES (gen_random_uuid(), now(), 'integration-service', 'configuration', 'user', 'u', 'integration.siem.save', 'siem', 'success', gen_random_uuid())`)
	require.NoError(t, err)
	var queued int
	require.NoError(t, l.runtime.QueryRowContext(t.Context(), `SELECT count(*) FROM audit_outbox`).Scan(&queued))
	require.Equal(t, 1, queued)
}
