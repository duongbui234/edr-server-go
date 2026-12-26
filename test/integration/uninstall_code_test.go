package integration

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uninstallcodecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// issuedCodes đếm hồ sơ cấp mã của bản cài agentID.
func issuedCodes(t *testing.T, agentID string) int {
	t.Helper()
	return countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_uninstall_code WHERE agent_id = $1`, agentID)
}

// TestIssueUninstallCode: mã trả về là mã Agent chấp nhận, hồ sơ và kiểm toán khớp với nó và không chứa nó; bản cài đã kết thúc
// hay bị thu hồi vẫn lấy được mã (LLD 9.7 mục 4.4, Q23).
func TestIssueUninstallCode(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)

	t.Run("mã, hồ sơ và kiểm toán", func(t *testing.T) {
		t.Parallel()
		a, actor := l.readyAgent(t), commandActor("administrator")
		for _, ttl := range []time.Duration{time.Hour, 24 * time.Hour, 7 * 24 * time.Hour} { // Hai đầu của khoảng cho phép phải qua ràng buộc của bảng.
			req := a.codeRequest(actor)
			req.Reason, req.ExpiresInSeconds = "  thanh lý, biên bản 12 ", int64(ttl/time.Second)
			out, err := l.lifecycle.IssueUninstallCode(t.Context(), req)
			require.NoError(t, err)
			require.Regexp(t, `^[0-9A-Z]{4}(-[0-9A-Z]{4}){3}$`, out.GetCode())
			require.True(t, a.accepts(t, out.GetCode()))
			record := out.GetRecord()
			parsed, err := uninstallcodecontract.Parse(out.GetCode())
			require.NoError(t, err)
			require.Equal(t, parsed.ExpiresAt(), record.GetExpiresAt().AsTime(), "hồ sơ ghi đúng giờ nằm trong mã")
			require.Equal(t, uninstallcodecontract.ExpiresAt(record.GetIssuedAt().AsTime(), ttl), record.GetExpiresAt().AsTime())
			require.WithinDuration(t, time.Now(), record.GetIssuedAt().AsTime(), time.Minute)
			require.Equal(t, []string{"lan", "thanh lý, biên bản 12", "usable"}, []string{record.GetIssuedByName(), record.GetReason(), record.GetStatus()})
			require.Nil(t, record.GetVoidedAt())

			var stored string
			require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
				SELECT concat_ws('|', secret_version, reason, issued_by, issued_by_name) FROM agent_uninstall_code
				WHERE agent_id = $1 AND issued_at = $2 AND expires_at = $3`, a.id.AgentID, record.GetIssuedAt().AsTime(), record.GetExpiresAt().AsTime()).Scan(&stored))
			require.Equal(t, "1|thanh lý, biên bản 12|"+actor.GetUserId()+"|lan", stored)
		}
		require.Equal(t, 3, issuedCodes(t, a.id.AgentID))
		audits := lifecycleAudits(t, managementOwnerDB, actor.GetUserId(), a.id.AgentID)
		require.Len(t, audits, 3)
		for _, audit := range audits {
			require.Equal(t, []string{"agent.uninstall_code.issue", "success", ""}, []string{audit.Action, audit.Outcome, audit.Reason})
			var details map[string]string
			require.NoError(t, json.Unmarshal([]byte(audit.Details), &details))
			require.Equal(t, "thanh lý, biên bản 12", details["reason"])
			_, err := time.Parse(time.RFC3339, details["expires_at"])
			require.NoError(t, err)
			require.Len(t, details, 2, "không có trường nào khác, nhất là mã")
		}
	})

	t.Run("bản cài đã kết thúc vẫn lấy được mã", func(t *testing.T) {
		t.Parallel()
		for _, ended := range []string{"unenrolled", "uninstalled", "replaced", "thu hồi khẩn cấp"} {
			a := l.readyAgent(t)
			if ended == "thu hồi khẩn cấp" {
				l.revokeEmergency(t, commandActor("administrator"), a.id.AgentID)
			} else {
				endInstallation(t, a.id.AgentID, ended)
			}
			require.True(t, a.accepts(t, l.issueCode(t, a, time.Hour).GetCode()), ended)
		}
	})

	t.Run("hai người lấy trong cùng một phút", func(t *testing.T) {
		t.Parallel()
		a := l.readyAgent(t)
		first, second := l.issueCode(t, a, time.Hour), l.issueCode(t, a, time.Hour)
		if first.GetRecord().GetExpiresAt().AsTime().Equal(second.GetRecord().GetExpiresAt().AsTime()) {
			require.Equal(t, first.GetCode(), second.GetCode())
		}
		require.Equal(t, 2, issuedCodes(t, a.id.AgentID), "mỗi người một dòng hồ sơ")
	})
}

// TestIssueUninstallCodeRefusals: thứ tự kiểm và mã lỗi đúng bảng ở mục 4.4; lần bị từ chối có dòng kiểm toán thất bại và không
// có hồ sơ cấp mã.
func TestIssueUninstallCodeRefusals(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	ready := l.readyAgent(t)
	never := l.enrollForUninstall(t) // Chưa từng mở phiên.
	old := l.enrollForUninstall(t)   // Đã lưu bí mật nhưng là Agent bản cũ.
	old.connect(t, 0)
	require.NoError(t, old.report(reportStored, old.receive(t).GetSession().GetSecretVersion()))
	unstored := l.enrollForUninstall(t)
	unstored.connect(t, 1)
	lost := l.readyAgent(t)
	require.NoError(t, lost.report(reportLost, 1))
	downgradedLost := l.readyAgent(t) // Vừa báo mất vừa lùi về bản cũ: không biết kiểm mã được xét trước.
	require.NoError(t, downgradedLost.report(reportLost, 1))
	downgradedLost.connect(t, 0)
	noKey := l.readyAgent(t)
	execOwner(t, `UPDATE agent SET uninstall_secret_key_version = 'khong-co' WHERE agent_id = $1`, noKey.id.AgentID)

	admin, foreign := func() *am.AdminActor { return commandActor("administrator") }, uuid.NewString()
	for _, tt := range []struct {
		name    string
		agent   *uninstallAgent
		actor   *am.AdminActor
		edit    func(*am.IssueUninstallCodeRequest)
		code    codes.Code
		reason  string
		audited bool // Có dòng kiểm toán thất bại. Lỗi kho không phải một lần từ chối nên không có.
	}{
		{"chưa từng khai biết kiểm mã", never, admin(), nil, codes.FailedPrecondition, "AGENT_UNSUPPORTED", true},
		{"Agent bản cũ đã lưu bí mật", old, admin(), nil, codes.FailedPrecondition, "AGENT_UNSUPPORTED", true},
		{"chưa xác nhận đã lưu", unstored, admin(), nil, codes.FailedPrecondition, "UNINSTALL_SECRET_NOT_STORED", true},
		{"đã báo mất", lost, admin(), nil, codes.FailedPrecondition, "UNINSTALL_SECRET_LOST", true},
		{"báo mất rồi lùi bản", downgradedLost, admin(), nil, codes.FailedPrecondition, "AGENT_UNSUPPORTED", true},
		{"thiếu khoá mã hoá", noKey, admin(), nil, codes.Unavailable, "SERVICE_UNAVAILABLE", false},
		{"SOC Analyst", ready, commandActor("soc_analyst"), nil, codes.PermissionDenied, "FORBIDDEN", true},
		{"Read-only", ready, commandActor("read_only"), nil, codes.PermissionDenied, "FORBIDDEN", true},
		{"ngoài phạm vi nhóm", ready, commandActor("administrator", foreign), nil, codes.PermissionDenied, "FORBIDDEN", true},
		{"Máy khác", ready, admin(), func(r *am.IssueUninstallCodeRequest) { r.MachineId = lost.machineID }, codes.NotFound, "NOT_FOUND", true},
		{"ID Máy sai dạng", ready, admin(), func(r *am.IssueUninstallCodeRequest) { r.MachineId = "KT-09" }, codes.InvalidArgument, "INVALID_REQUEST", true},
		{"lý do trống", ready, admin(), func(r *am.IssueUninstallCodeRequest) { r.Reason = " \t" }, codes.InvalidArgument, "INVALID_REQUEST", true},
		{"lý do 501 ký tự", ready, admin(), func(r *am.IssueUninstallCodeRequest) { r.Reason = strings.Repeat("ư", 501) }, codes.InvalidArgument, "INVALID_REQUEST", true},
		{"lý do có xuống dòng", ready, admin(), func(r *am.IssueUninstallCodeRequest) { r.Reason = "a\nb" }, codes.InvalidArgument, "INVALID_REQUEST", true},
		{"hạn dưới một giờ", ready, admin(), func(r *am.IssueUninstallCodeRequest) { r.ExpiresInSeconds = 3599 }, codes.InvalidArgument, "INVALID_REQUEST", true},
		{"hạn quá 7 ngày", ready, admin(), func(r *am.IssueUninstallCodeRequest) { r.ExpiresInSeconds = 604801 }, codes.InvalidArgument, "INVALID_REQUEST", true},
		{"hạn tràn số", ready, admin(), func(r *am.IssueUninstallCodeRequest) { r.ExpiresInSeconds = 1 << 62 }, codes.InvalidArgument, "INVALID_REQUEST", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := tt.agent.codeRequest(tt.actor)
			if tt.edit != nil {
				tt.edit(req)
			}
			out, err := l.lifecycle.IssueUninstallCode(t.Context(), req)
			requireCommandError(t, err, tt.code, tt.reason)
			require.Empty(t, out.GetCode())
			want := []lifecycleAudit{}
			if tt.audited {
				want = append(want, lifecycleAudit{Action: "agent.uninstall_code.issue", Outcome: "failure", Reason: tt.reason})
			}
			require.Equal(t, want, lifecycleAudits(t, managementOwnerDB, tt.actor.GetUserId(), tt.agent.id.AgentID))
		})
	}
	for _, a := range []*uninstallAgent{ready, never, old, unstored, lost, downgradedLost, noKey} {
		require.Zero(t, issuedCodes(t, a.id.AgentID))
	}
}

// TestIssueUninstallCodeNeedsAudit: kiểm toán hỏng thì không ai nhận được mã và không có hồ sơ (LLD 9.7 mục 11).
func TestIssueUninstallCodeNeedsAudit(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	a := l.readyAgent(t)
	restore := blockAgentAudit(t, managementOwnerDB, a.id.AgentID, "agent.uninstall_code.issue")
	out, err := l.lifecycle.IssueUninstallCode(t.Context(), a.codeRequest(commandActor("administrator")))
	requireCommandError(t, err, codes.Unavailable, "SERVICE_UNAVAILABLE")
	require.Empty(t, out.GetCode())
	require.Zero(t, issuedCodes(t, a.id.AgentID))
	restore()
	require.True(t, a.accepts(t, l.issueCode(t, a, time.Hour).GetCode()))
}

// TestUninstallCodeIssuedAfterRotationIsUsable: lần lấy mã phải chờ một lần Cấp lại đang giữ khoá thì giờ cấp đọc sau khi có
// khoá. Đọc trước thì mã mang giờ sớm hơn mốc huỷ, và gỡ đúng quy trình thành cảnh báo mức Cao (LLD 9.7 mục 4.4).
func TestUninstallCodeIssuedAfterRotationIsUsable(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	a := l.readyAgent(t)
	tx, err := managementOwnerDB.BeginTx(t.Context(), nil) // Đứng thay lần Cấp lại, để dừng được giữa lúc nó giữ khoá.
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(t.Context(), lockMachineSQL, a.machineID)
	require.NoError(t, err)
	var holder int
	require.NoError(t, tx.QueryRowContext(t.Context(), `SELECT pg_backend_pid()`).Scan(&holder))
	type result struct {
		out *am.IssueUninstallCodeResponse
		err error
	}
	issued := make(chan result, 1)
	go func() {
		out, err := l.lifecycle.IssueUninstallCode(t.Context(), a.codeRequest(commandActor("administrator")))
		issued <- result{out, err}
	}()
	require.Eventually(t, func() bool {
		return countRows(t, managementOwnerDB, `SELECT count(*) FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))`, holder) == 1
	}, 10*time.Second, 5*time.Millisecond, "lần lấy mã phải chờ khoá của Máy")
	_, err = tx.ExecContext(t.Context(), `UPDATE agent SET uninstall_codes_valid_from = clock_timestamp() WHERE agent_id = $1`, a.id.AgentID)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	got := <-issued
	require.NoError(t, got.err)
	require.Equal(t, 1, countRows(t, managementOwnerDB, `
		SELECT count(*) FROM agent_uninstall_code c JOIN agent a USING (agent_id)
		WHERE a.agent_id = $1 AND c.issued_at >= a.uninstall_codes_valid_from`, a.id.AgentID))
	require.True(t, a.accepts(t, got.out.GetCode()))
}

// rotationRow là bí mật đang chờ giao của một bản cài, đọc thẳng từ database.
type rotationRow struct {
	version               uint64
	secret                []byte // Dạng đã mã hoá.
	validFrom, requested  time.Time
	reason, requestedName string
}

// readRotation đọc bí mật đang chờ giao và mốc huỷ mã của bản cài a.
func readRotation(t *testing.T, a *uninstallAgent) rotationRow {
	t.Helper()
	var r rotationRow
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT r.secret_version, r.secret_enc, a.uninstall_codes_valid_from, r.requested_at, r.reason, r.requested_by_name
		FROM agent_secret_rotation r JOIN agent a USING (agent_id) WHERE a.agent_id = $1`, a.id.AgentID).
		Scan(&r.version, &r.secret, &r.validFrom, &r.requested, &r.reason, &r.requestedName))
	r.validFrom, r.requested = r.validFrom.UTC(), r.requested.UTC() // Để so bằng với giờ trong Protobuf.
	return r
}

// TestRotateUninstallSecret: lần đầu sinh bí mật chờ giao với số phiên bản không dùng lại sau khôi phục; bấm lại khi đang chờ
// giữ bí mật nhưng huỷ thêm các mã vừa cấp và có kiểm toán riêng (LLD 9.7 mục 6.2 bước 1).
func TestRotateUninstallSecret(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)

	t.Run("bấm lần đầu rồi bấm lại", func(t *testing.T) {
		t.Parallel()
		a, first, second := l.readyAgent(t), commandActor("administrator"), commandActor("administrator")
		second.Username = "hoa"
		before := time.Now().Add(-time.Minute)
		out, err := l.rotate(t, a, first)
		require.NoError(t, err)
		require.False(t, out.GetExisting())
		one := readRotation(t, a)
		require.Greater(t, one.version, uint64(before.UnixMilli()), "số phiên bản lấy theo giờ PostgreSQL, không phải 2") // #nosec G115 -- giờ hiện tại
		require.Equal(t, one.requested, out.GetRotation().GetRequestedAt().AsTime())
		require.Equal(t, one.requested, one.validFrom)
		require.Equal(t, []string{"lan", "nghi lộ mã"}, []string{out.GetRotation().GetRequestedByName(), out.GetRotation().GetReason()})

		out, err = l.rotate(t, a, second)
		require.NoError(t, err)
		require.True(t, out.GetExisting())
		require.Equal(t, "lan", out.GetRotation().GetRequestedByName(), "lần đang chờ vẫn là của người bấm trước")
		two := readRotation(t, a)
		require.Equal(t, []any{one.version, one.secret, one.requested}, []any{two.version, two.secret, two.requested})
		require.True(t, two.validFrom.After(one.validFrom), "huỷ cả những mã vừa lấy trong lúc chờ")
		for _, actor := range []*am.AdminActor{first, second} {
			require.Equal(t, []lifecycleAudit{{Action: "agent.uninstall_secret.rotate", Outcome: "success",
				Details: fmt.Sprintf(`{"reason": "nghi lộ mã", "secret_version": %d}`, one.version)}},
				lifecycleAudits(t, managementOwnerDB, actor.GetUserId(), a.id.AgentID))
		}
	})

	t.Run("phiên bản hiện tại đi trước đồng hồ thì cộng 1", func(t *testing.T) {
		t.Parallel()
		a := l.readyAgent(t)
		const ahead = uint64(9_000_000_000_000) // Mili giây của năm 2255.
		execOwner(t, `UPDATE agent SET uninstall_secret_version = $2 WHERE agent_id = $1`, a.id.AgentID, ahead)
		require.Equal(t, ahead+1, l.mustRotate(t, a))
	})

	t.Run("Agent đã báo mất bí mật thì cấp lại được", func(t *testing.T) {
		t.Parallel()
		a := l.readyAgent(t)
		require.NoError(t, a.report(reportLost, 1))
		require.NotZero(t, l.mustRotate(t, a))
	})

	// Khoá mã hoá của server bị mất thì không mở được bí mật nào mã hoá bằng nó. Cấp lại là lối ra duy nhất, trừ huỷ đăng ký.
	t.Run("mất khoá của bí mật hiện tại", func(t *testing.T) {
		t.Parallel()
		a := l.readyAgent(t)
		execOwner(t, `UPDATE agent SET uninstall_secret_key_version = 'da-mat' WHERE agent_id = $1`, a.id.AgentID)
		next := l.mustRotate(t, a)
		a.receive(t)
		require.NoError(t, a.report(reportStored, next))
		require.True(t, a.accepts(t, l.issueCode(t, a, time.Hour).GetCode()))
	})

	t.Run("mất khoá của bí mật đang chờ thì thay nó", func(t *testing.T) {
		t.Parallel()
		a := l.readyAgent(t)
		// Phiên bản hiện tại đi trước đồng hồ, để số mới không chỉ lớn hơn nhờ giờ PostgreSQL đã trôi.
		execOwner(t, `UPDATE agent SET uninstall_secret_version = 9000000000000 WHERE agent_id = $1`, a.id.AgentID)
		stuck := l.mustRotate(t, a)
		execOwner(t, `UPDATE agent_secret_rotation SET key_version = 'da-mat' WHERE agent_id = $1`, a.id.AgentID)
		_, err := a.ask()
		require.Error(t, err)

		out, err := l.rotate(t, a, commandActor("administrator"))
		require.NoError(t, err)
		require.False(t, out.GetExisting(), "bí mật cũ không bao giờ giao được nữa")
		next := readRotation(t, a).version
		require.Greater(t, next, stuck, "Agent có thể đã lưu bí mật cũ dưới số đó mà chưa kịp báo")
		a.receive(t)
		require.NoError(t, a.report(reportStored, next))
		require.True(t, a.accepts(t, l.issueCode(t, a, time.Hour).GetCode()))
	})

	t.Run("kiểm toán hỏng", func(t *testing.T) {
		t.Parallel()
		a := l.readyAgent(t)
		restore := blockAgentAudit(t, managementOwnerDB, a.id.AgentID, "agent.uninstall_secret.rotate")
		_, err := l.rotate(t, a, commandActor("administrator"))
		requireCommandError(t, err, codes.Unavailable, "SERVICE_UNAVAILABLE")
		require.Equal(t, 1, countRows(t, managementOwnerDB, `
			SELECT count(*) FROM agent a WHERE agent_id = $1 AND uninstall_codes_valid_from IS NULL
			AND NOT EXISTS (SELECT 1 FROM agent_secret_rotation r WHERE r.agent_id = a.agent_id)`, a.id.AgentID), "không đổi gì")
		restore()
		l.mustRotate(t, a)
	})
}

// TestRotateUninstallSecretRefusals: bản cài không nối về được nữa thì từ chối và nói đúng một trong năm lý do (LLD 9.7 mục 6.2).
func TestRotateUninstallSecretRefusals(t *testing.T) {
	t.Parallel()
	l := startUninstallLab(t)
	never := l.enrollForUninstall(t)
	unstored := l.enrollForUninstall(t)
	unstored.connect(t, 1)
	ended := map[string]*uninstallAgent{}
	for _, reason := range []string{"replaced", "unenrolled", "uninstalled", "certificate_revoked", "certificate_expired"} {
		a := l.readyAgent(t)
		switch reason {
		case "certificate_revoked":
			l.revokeEmergency(t, commandActor("administrator"), a.id.AgentID)
		case "certificate_expired":
			execOwner(t, `UPDATE agent_certificate SET not_before = now() - interval '2 days', not_after = now() - interval '1 day' WHERE agent_id = $1`, a.id.AgentID)
		default:
			endInstallation(t, a.id.AgentID, reason)
		}
		ended[reason] = a
	}
	ready := l.readyAgent(t)
	refuse := func(a *uninstallAgent, actor *am.AdminActor, code codes.Code, reason, endedReason string) {
		t.Helper()
		_, err := l.rotate(t, a, actor)
		requireCommandError(t, err, code, reason)
		require.Equal(t, endedReason, rpcerr.Metadata(err)["ended_reason"])
		require.Equal(t, []lifecycleAudit{{Action: "agent.uninstall_secret.rotate", Outcome: "failure", Reason: reason}},
			lifecycleAudits(t, managementOwnerDB, actor.GetUserId(), a.id.AgentID))
		require.Zero(t, countRows(t, managementOwnerDB, `SELECT count(*) FROM agent_secret_rotation WHERE agent_id = $1`, a.id.AgentID))
	}
	for reason, a := range ended {
		refuse(a, commandActor("administrator"), codes.FailedPrecondition, "AGENT_ENDED", reason)
	}
	refuse(never, commandActor("administrator"), codes.FailedPrecondition, "AGENT_UNSUPPORTED", "")
	refuse(unstored, commandActor("administrator"), codes.FailedPrecondition, "UNINSTALL_SECRET_NOT_STORED", "")
	refuse(ready, commandActor("soc_analyst"), codes.PermissionDenied, "FORBIDDEN", "")
	refuse(ready, commandActor("administrator", uuid.NewString()), codes.PermissionDenied, "FORBIDDEN", "")
	ready.machineID = never.machineID
	refuse(ready, commandActor("administrator"), codes.NotFound, "NOT_FOUND", "")
}
