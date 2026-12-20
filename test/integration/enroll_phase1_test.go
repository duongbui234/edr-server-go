package integration

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"google.golang.org/grpc/codes"

	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// TestConcurrentEnrollRetriesIssueOnce gửi hai CSR hợp lệ với cùng bản cài
// và lượt cuối. So chứng chỉ, lượt token, audit và số lần phát sinh cảnh báo.
func TestConcurrentEnrollRetriesIssueOnce(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 1)
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	installID, guid := uuid.NewString(), uuid.NewString()
	type result struct {
		response *enrollv1.EnrollResponse
		err      error
	}
	results := make(chan result, 2)
	begin := make(chan struct{})
	for _, name := range []string{"KT-05", "KT-05 đổi tên"} {
		req := &enrollv1.EnrollRequest{
			Token:     token,                   // Cùng lượt cuối.
			InstallId: installID,               // Một bản cài duy nhất.
			CsrDer:    enrollCSR(t, name, key), // CSR khác nhưng cùng khoá.
			Host:      &enrollv1.HostInfo{MachineGuid: guid, Hostname: name},
		}
		go func() {
			<-begin
			response, err := lab.enrollRaw(t, req)
			results <- result{response: response, err: err}
		}()
	}
	close(begin)
	a, b := <-results, <-results
	require.NoError(t, a.err)
	require.NoError(t, b.err)
	require.Equal(t, a.response.GetAgentId(), b.response.GetAgentId())
	require.True(t, bytes.Equal(a.response.GetCertificateDer(), b.response.GetCertificateDer()))
	require.Empty(t, a.response.GetUninstallSecret())
	require.Empty(t, b.response.GetUninstallSecret())
	require.Equal(t, 1, lab.tokenUses(t, token))

	var installations, alerts, audits, secretSize int
	var version string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT
		  (SELECT count(*) FROM agent WHERE install_id = $2),
		  (SELECT count(*) FROM agent_alert_outbox WHERE agent_id = $1 AND kind = 'agent.enrolled'),
		  (SELECT count(*) FROM audit_events WHERE object_id = $1::text AND action = 'agent.enroll'),
		  octet_length(uninstall_secret_enc), uninstall_secret_key_version
		FROM agent WHERE agent_id = $1`, a.response.GetAgentId(), installID).
		Scan(&installations, &alerts, &audits, &secretSize, &version))
	require.Equal(t, 1, installations)
	require.Equal(t, 1, alerts)
	require.Equal(t, 1, audits)
	require.Equal(t, 32+12+16, secretSize, "bí mật, nonce và thẻ xác thực GCM")
	require.Equal(t, "test", version)
}

// TestEnrollRefusesUnsafeReplay kiểm đủ thứ tự từ chối của kết quả đã cấp.
// Thay đổi trạng thái qua PostgreSQL chỉ dùng để chuyển đồng hồ và vòng đời.
func TestEnrollRefusesUnsafeReplay(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 2)
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	csr := enrollCSR(t, "KT-05", key)
	req := &enrollv1.EnrollRequest{
		Token:     token,            // Còn một lượt để phát hiện lỗi rơi xuống nhánh cấp mới.
		InstallId: uuid.NewString(), // Giữ nguyên trong mọi lần gửi lại.
		CsrDer:    csr,
		Host:      &enrollv1.HostInfo{MachineGuid: uuid.NewString(), Hostname: "KT-05"},
	}
	response, err := lab.enrollRaw(t, req)
	require.NoError(t, err)
	agentID := response.GetAgentId()

	req.CsrDer = csrWithCurve(t, elliptic.P384())
	_, err = lab.enrollRaw(t, req)
	wantEnrollError(t, err, codes.AlreadyExists, "INSTALL_ID_CONFLICT")

	req.CsrDer = csr
	req.Token = lab.createToken(t, 1)
	_, err = lab.enrollRaw(t, req)
	wantEnrollError(t, err, codes.PermissionDenied, "TOKEN_INVALID")
	require.Zero(t, lab.tokenUses(t, req.GetToken()))

	req.Token = token
	_, err = managementOwnerDB.ExecContext(t.Context(), `UPDATE agent_certificate SET not_after = now() WHERE agent_id = $1`, agentID)
	require.NoError(t, err)
	_, err = lab.enrollRaw(t, req)
	wantEnrollError(t, err, codes.FailedPrecondition, "ENROLLMENT_CERT_EXPIRED")

	lab.revoke(t, agentID)
	_, err = lab.enrollRaw(t, req)
	wantEnrollError(t, err, codes.PermissionDenied, "CERT_REVOKED")

	_, err = managementOwnerDB.ExecContext(t.Context(), `UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1`, agentID)
	require.NoError(t, err)
	_, err = lab.enrollRaw(t, req)
	wantEnrollError(t, err, codes.FailedPrecondition, "ENROLLMENT_AGENT_TERMINATED")
	require.Equal(t, 1, lab.tokenUses(t, token))
}

// TestEnrollRequiresMachineGUID giữ lượt token khi bản cài mới thiếu
// HostInfo, GUID trống hoặc chỉ gồm khoảng trắng.
func TestEnrollRequiresMachineGUID(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 1)
	for _, host := range []*enrollv1.HostInfo{nil, {}, {MachineGuid: " \t\u00a0"}} {
		_, err := lab.enrollRaw(t, &enrollv1.EnrollRequest{
			Token:     token,                            // Giữ nguyên lượt nếu kiểm thất bại.
			InstallId: uuid.NewString(),                 // Mỗi lời gọi là một bản cài mới.
			CsrDer:    csrWithCurve(t, elliptic.P384()), // CSR hợp lệ để đi tới kiểm GUID.
			Host:      host,
		})
		wantEnrollError(t, err, codes.InvalidArgument, "MACHINE_GUID_REQUIRED")
	}
	require.Zero(t, lab.tokenUses(t, token))
}

// TestEnrollRollsBackWhenAuditFails làm PostgreSQL từ chối INSERT audit của
// Enroll, rồi thử lại từ cùng bản cài. Không được để lại Máy, Agent hay lượt.
func TestEnrollRollsBackWhenAuditFails(t *testing.T) {
	lab := startLab(t)
	token := lab.createToken(t, 1)
	ctx := t.Context()
	// Ca tuần tự này đo số dòng trước và sau lỗi để bắt cả ghi ngoài giao dịch.
	countWrites := func() [5]int {
		t.Helper()
		var counts [5]int
		require.NoError(t, managementOwnerDB.QueryRowContext(ctx, `
			SELECT (SELECT count(*) FROM machine),
			       (SELECT count(*) FROM agent),
			       (SELECT count(*) FROM agent_certificate),
			       (SELECT count(*) FROM audit_events),
			       (SELECT count(*) FROM agent_alert_outbox)`).
			Scan(&counts[0], &counts[1], &counts[2], &counts[3], &counts[4]))
		return counts
	}
	before := countWrites()
	// Dùng trigger riêng cho Enroll để ca không đổi quyền ghi của lệnh khác.
	_, err := managementOwnerDB.ExecContext(ctx, `
		CREATE FUNCTION integration_reject_enroll_audit() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'integration: lỗi ghi audit'; END $$;
		CREATE TRIGGER integration_reject_enroll_audit BEFORE INSERT ON audit_events
		FOR EACH ROW WHEN (NEW.action = 'agent.enroll') EXECUTE FUNCTION integration_reject_enroll_audit()`)
	require.NoError(t, err)
	defer func() {
		// Xoá cả trigger nếu có assertion thất bại giữa ca.
		_, err := managementOwnerDB.ExecContext(ctx, `DROP FUNCTION IF EXISTS integration_reject_enroll_audit() CASCADE`)
		require.NoError(t, err)
	}()
	req := &enrollv1.EnrollRequest{
		Token:     token,                            // Lỗi kiểm toán phải trả lại lượt này.
		InstallId: uuid.NewString(),                 // Tìm bản cài bị rollback sau lỗi.
		CsrDer:    csrWithCurve(t, elliptic.P384()), // Để thao tác tới bước INSERT audit.
		Host:      &enrollv1.HostInfo{MachineGuid: uuid.NewString(), Hostname: "KT-05"},
	}
	_, err = lab.enrollRaw(t, req)
	wantEnrollError(t, err, codes.Unavailable, "SERVER_UNAVAILABLE")
	require.Zero(t, lab.tokenUses(t, token))
	require.Equal(t, before, countWrites())

	_, err = managementOwnerDB.ExecContext(ctx, `DROP FUNCTION integration_reject_enroll_audit() CASCADE`)
	require.NoError(t, err)
	_, err = lab.enrollRaw(t, req)
	require.NoError(t, err)
	require.Equal(t, 1, lab.tokenUses(t, token))
	for i := range before {
		before[i]++
	}
	require.Equal(t, before, countWrites())
}

// TestEnrollMigrationPreservesLegacyGUIDs nâng một cơ sở dữ liệu còn ở lược
// đồ Phase 0, rồi kiểm mỗi Agent giữ Máy, bản cài, token và chứng chỉ riêng.
func TestEnrollMigrationPreservesLegacyGUIDs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pg, err := tcpostgres.Run(ctx, "postgres:16.16-alpine", tcpostgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, pg)
	require.NoError(t, err)
	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	db, err := postgres.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(ctx, `CREATE ROLE agent_management_runtime NOLOGIN`)
	require.NoError(t, err)
	// Migration 00018 cấp quyền cho role phục hồi; Compose tạo role này ở
	// bước cấp quyền trước migration.
	_, err = db.ExecContext(ctx, `CREATE ROLE agent_management_restore NOLOGIN`)
	require.NoError(t, err)
	migrations, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../internal/agentmanagement/migrations"))
	require.NoError(t, err)
	// Migration 3 thêm quyền runtime, vẫn giữ lược đồ lưu Agent của Phase 0.
	_, err = migrations.UpTo(ctx, 3)
	require.NoError(t, err)

	groupID, tokenID := uuid.New(), uuid.New()
	_, err = db.ExecContext(ctx, `INSERT INTO agent_group (group_id, name) VALUES ($1, 'Kế toán')`, groupID)
	require.NoError(t, err)
	duplicateGUID, uniqueGUID := uuid.NewString(), uuid.NewString()
	cases := []struct {
		guid, normalized, state string
	}{
		{"", "", "legacy_missing_guid"},
		{" \t\u00a0", "", "legacy_missing_guid"},
		{"\t" + strings.ToUpper(duplicateGUID), duplicateGUID, "legacy_duplicate_guid"},
		{duplicateGUID, duplicateGUID, "legacy_duplicate_guid"},
		{uniqueGUID, uniqueGUID, "verified"},
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO enrollment_token (token_id, token_hash, group_id, max_uses, used_count, expires_at, created_by)
		VALUES ($1, decode(repeat('a1', 32), 'hex'), $2, $3, $3, now() + interval '1 hour', 'cli')`,
		tokenID, groupID, len(cases))
	require.NoError(t, err)
	agentIDs, installIDs := make([]uuid.UUID, len(cases)), make([]uuid.UUID, len(cases))
	for i, tc := range cases {
		agentIDs[i], installIDs[i] = uuid.New(), uuid.New()
		_, err = db.ExecContext(ctx, `
			INSERT INTO agent (agent_id, install_id, public_key_sha256, group_id, enrolled_with_token_id,
			                   machine_guid, hostname, os_version, agent_version, enroll_response)
			VALUES ($1, $2, decode(repeat('b1', 32), 'hex'), $3, $4, $5, 'KT-05', 'Windows', '0', $6)`,
			agentIDs[i], installIDs[i], groupID, tokenID, tc.guid, []byte{byte(i)})
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, `
			INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after)
			VALUES ($1, $2, now() - interval '1 hour', now() + interval '1 hour')`, fmt.Sprintf("%x", i+1), agentIDs[i])
		require.NoError(t, err)
	}

	require.NoError(t, agentmanagement.Migrate(ctx, db))
	require.NoError(t, agentmanagement.Migrate(ctx, db))
	var machines, uses int
	require.NoError(t, db.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM machine), used_count FROM enrollment_token WHERE token_id = $1 AND group_id = $2`,
		tokenID, groupID).Scan(&machines, &uses))
	require.Equal(t, len(cases), machines)
	require.Equal(t, len(cases), uses)
	for i, tc := range cases {
		var machineID uuid.UUID
		var guid sql.NullString
		var state string
		var response []byte
		require.NoError(t, db.QueryRowContext(ctx, `
			SELECT machine_id, guid_key, identity_status, enroll_response
			FROM machine JOIN agent USING (machine_id) JOIN agent_certificate USING (agent_id)
			WHERE agent_id = $1 AND install_id = $2 AND enrolled_with_token_id = $3 AND group_id = $4
			  AND machine_guid = $5 AND lifecycle = 'active' AND serial_hex = $6 AND revoked_at IS NULL`,
			agentIDs[i], installIDs[i], tokenID, groupID, tc.guid, fmt.Sprintf("%x", i+1)).
			Scan(&machineID, &guid, &state, &response))
		require.Equal(t, agentIDs[i], machineID)
		require.Equal(t, sql.NullString{String: tc.normalized, Valid: tc.normalized != ""}, guid)
		require.Equal(t, tc.state, state)
		require.Equal(t, []byte{byte(i)}, response)
	}
}
