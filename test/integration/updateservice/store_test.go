package updateservice_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// TestRuntimeRoleStaysInsideItsOwnDatabase: role runtime của Update Service không nối được
// vào database của dịch vụ khác, và role của dịch vụ khác không nối được vào kho gói
// (ADR 0009).
func TestRuntimeRoleStaysInsideItsOwnDatabase(t *testing.T) {
	t.Parallel()
	others := map[string]string{ // Database → role runtime của chủ nó.
		"edr_agent_management":    "agent_management_runtime",
		"edr_agent_gateway":       "agent_gateway_runtime",
		"edr_identity_access":     "identity_access_runtime",
		"edr_dlq":                 "dlq_runtime",
		"edr_event_search":        "event_search_runtime",
		"edr_alert_management":    "alert_management_runtime",
		"edr_detection_engine":    "detection_engine_runtime",
		"edr_integration_service": "integration_service_runtime",
	}
	refused := func(database, role string) {
		t.Helper()
		db, err := postgres.Open(t.Context(), dsnFor(database, role))
		if db != nil {
			_ = db.Close() // Chỉ tới đây khi test sắp hỏng.
		}
		require.ErrorContains(t, err, "permission denied for database", "%s vào %s", role, database)
	}
	for database, role := range others {
		refused(database, "update_service_runtime")
		refused(templateDB, role)
	}
}

// insertPackage thêm một dòng gói Agent hợp lệ; $1 là phiên bản, $2 là tình trạng.
const insertPackage = `INSERT INTO package
	(package_id, kind, name, title, version, manifest_sha256, key_ids, min_server_version, released_at,
	 file_count, total_bytes, file_name, imported_by_name, imported_at, state, state_before, remove_request_id)
	VALUES (gen_random_uuid(), 'agent', '', '', $1::text, sha256($1::text::bytea), '{0123456789abcdef}', '0.6.0', '2026-12-01T02:00:00Z',
	 2, 4096, 'agent.edrpkg', 'quan-tri', '2026-12-30T02:00:00Z', $2::text,
	 CASE WHEN $2::text = 'removing' THEN 'available' END,
	 CASE WHEN $2::text IN ('removing', 'removed') THEN gen_random_uuid() END)`

// TestRuntimeRoleHasOnlyTheGrantsItNeeds: chiếm được dịch vụ cũng không xoá được dấu vết
// gói đã nhập (dòng đã xoá giữ mãi để biết phiên bản nào đã dùng), không sửa hay đọc kiểm
// toán, không sửa được lược đồ và không tự chèn bản tin vào hàng chờ kiểm toán.
func TestRuntimeRoleHasOnlyTheGrantsItNeeds(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for _, statement := range []string{
		`DELETE FROM package`,
		`TRUNCATE package`,
		`DELETE FROM audit_events`,
		`UPDATE audit_events SET action = 'x'`,
		`SELECT * FROM audit_events`,
		`INSERT INTO audit_outbox (audit_id, record) VALUES (gen_random_uuid(), '{}')`,
		`UPDATE audit_outbox SET record = '{}'`,
		`CREATE TABLE stray (id integer)`,
	} {
		_, err := l.runtime.ExecContext(t.Context(), statement)
		require.ErrorContains(t, err, "permission denied", statement)
	}
	// Phần được phép: thêm gói và đổi tình trạng của nó.
	_, err := l.runtime.ExecContext(t.Context(), insertPackage, "1.0.0", "available")
	require.NoError(t, err)
	_, err = l.runtime.ExecContext(t.Context(), `UPDATE package SET state = 'missing'`)
	require.NoError(t, err)
	// Đường ghi kiểm toán thật: thêm một dòng là trigger tự xếp nó vào hàng chờ.
	_, err = l.runtime.ExecContext(t.Context(), `INSERT INTO audit_events
		(id, occurred_at, service, event_type, actor_type, actor_id, action, object_type, outcome, request_id)
		VALUES (gen_random_uuid(), now(), 'update-service', 'configuration', 'user', 'u', 'package.import', 'package', 'success', gen_random_uuid())`)
	require.NoError(t, err)
	var queued int
	require.NoError(t, l.runtime.QueryRowContext(t.Context(), `SELECT count(*) FROM audit_outbox`).Scan(&queued))
	require.Equal(t, 1, queued)
}

// TestDatabaseReleasesAStuckStoreLock: máy mất điện khi đang giữ khoá kho thì phiên kẹt tự
// kết thúc, nên role runtime phải có hạn chờ giữa transaction (06.20 mục 11.1).
func TestDatabaseReleasesAStuckStoreLock(t *testing.T) {
	t.Parallel()
	var limit string
	require.NoError(t, newLab(t).runtime.QueryRowContext(t.Context(), `SHOW idle_in_transaction_session_timeout`).Scan(&limit))
	require.Equal(t, "30s", limit)
}

// TestOneLivePackagePerVersion: hai gói sống không được chung phiên bản vì phiên bản là tên
// thư mục trong kho; dòng đã xoá thì không chặn việc nhập lại.
func TestOneLivePackagePerVersion(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for _, state := range []string{"removed", "removed", "available"} {
		_, err := l.runtime.ExecContext(t.Context(), insertPackage, "1.0.0", state)
		require.NoError(t, err, state)
	}
	_, err := l.runtime.ExecContext(t.Context(), insertPackage, "1.0.0", "locked")
	require.ErrorContains(t, err, "package_live")
}
