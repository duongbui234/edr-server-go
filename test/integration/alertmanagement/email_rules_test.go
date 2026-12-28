package alertmanagement_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Quản trị quy tắc email (06.19 mục 22): quyền, kiểm trường, sửa chồng nhau, kiểm toán và trần số quy tắc.

// fieldViolations đọc mã lỗi của từng ô trong một lỗi VALIDATION_FAILED.
func fieldViolations(t *testing.T, err error) map[string]string {
	t.Helper()
	st, ok := status.FromError(err)
	require.True(t, ok)
	require.Equal(t, codes.InvalidArgument, st.Code())
	require.Equal(t, contract.ValidationFailedReason, rpcerr.Reason(err))
	out := map[string]string{}
	for _, detail := range st.Details() {
		if bad, ok := detail.(*errdetails.BadRequest); ok {
			for _, v := range bad.GetFieldViolations() {
				out[v.GetField()] = v.GetReason()
			}
		}
	}
	return out
}

// TestEmailRulesNeedAdministratorWithEveryGroup: quy tắc gửi dữ liệu của mọi nhóm tới địa chỉ tuỳ ý, nên SOC Analyst,
// Read-only và Administrator bị giới hạn nhóm không đọc cũng không ghi được, và mỗi lần thử đều có kiểm toán.
func TestEmailRulesNeedAdministratorWithEveryGroup(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	rule := l.rule(t, nil)
	actors := map[string]*am.AdminActor{
		"SOC Analyst": {UserId: uuid.NewString(), Role: auth.RoleSOCAnalyst, Ip: "192.0.2.7", AllGroups: true},
		"Read-only":   {UserId: uuid.NewString(), Role: auth.RoleReadOnly, Ip: "192.0.2.7", AllGroups: true},
		"Administrator bị giới hạn nhóm": {
			UserId: uuid.NewString(), Role: auth.RoleAdministrator, Ip: "192.0.2.7", GroupIds: []string{groupA.String()},
		},
	}
	for name, actor := range actors {
		t.Run(name, func(t *testing.T) {
			_, err := l.rules.ListEmailRules(t.Context(), &alertsv1.ListEmailRulesRequest{Actor: actor})
			require.Equal(t, codes.PermissionDenied, status.Code(err), "đọc: danh sách có địa chỉ người nhận")
			_, err = l.rules.CreateEmailRule(t.Context(), &alertsv1.CreateEmailRuleRequest{Actor: actor, Spec: spec(nil)})
			require.Equal(t, codes.PermissionDenied, status.Code(err))
			_, err = l.rules.UpdateEmailRule(t.Context(), &alertsv1.UpdateEmailRuleRequest{
				Actor: actor, RuleId: rule.GetRuleId(), Revision: rule.GetRevision(), Spec: spec(nil),
			})
			require.Equal(t, codes.PermissionDenied, status.Code(err))
			_, err = l.rules.DeleteEmailRule(t.Context(), &alertsv1.DeleteEmailRuleRequest{
				Actor: actor, RuleId: rule.GetRuleId(), Revision: rule.GetRevision(),
			})
			require.Equal(t, codes.PermissionDenied, status.Code(err))
			require.EqualValues(t, 4, l.number(t,
				"SELECT count(*) FROM audit_events WHERE actor_id = $1 AND outcome = 'failure'", actor.GetUserId()))
		})
	}
	require.Len(t, l.list(t).GetRules(), 1, "không lần thử nào đổi được gì")
}

// TestEmailRuleRejectsBadFields: mỗi ô sai được chỉ đích danh. Địa chỉ đi vào tiêu đề thư nên tên hiển thị, xuống dòng
// và ký tự ngoài ASCII đều bị từ chối.
func TestEmailRuleRejectsBadFields(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	many := make([]string, contract.MaxRecipients+1)
	for i := range many {
		many[i] = fmt.Sprintf("soc%d@example.com", i)
	}
	for _, tt := range []struct {
		name  string
		edit  func(*alertsv1.EmailRuleSpec)
		field string
		code  string
	}{
		{"thiếu tên", func(s *alertsv1.EmailRuleSpec) { s.Name = "  " }, "name", "REQUIRED"},
		{"tên quá dài", func(s *alertsv1.EmailRuleSpec) { s.Name = strings.Repeat("ạ", 101) }, "name", "TOO_LARGE"},
		{"tên xuống dòng", func(s *alertsv1.EmailRuleSpec) { s.Name = "a\r\nBcc: x" }, "name", "INVALID"},
		{"mức Thông tin", func(s *alertsv1.EmailRuleSpec) { s.MinSeverity = 1 }, "min_severity", "OUT_OF_RANGE"},
		{"gộp 0 phút", func(s *alertsv1.EmailRuleSpec) { s.DigestMinutes = 0 }, "digest_minutes", "OUT_OF_RANGE"},
		{"gộp 6 phút", func(s *alertsv1.EmailRuleSpec) { s.DigestMinutes = 6 }, "digest_minutes", "OUT_OF_RANGE"},
		{"không nguồn", func(s *alertsv1.EmailRuleSpec) { s.Sources = nil }, "sources", "REQUIRED"},
		{"nguồn lạ", func(s *alertsv1.EmailRuleSpec) { s.Sources = []string{"rule", "x"} }, "sources", "INVALID"},
		{"không người nhận", func(s *alertsv1.EmailRuleSpec) { s.Recipients = []string{"", " "} }, "recipients", "REQUIRED"},
		{"quá 20 người nhận", func(s *alertsv1.EmailRuleSpec) { s.Recipients = many }, "recipients", "TOO_LARGE"},
		{"kèm tên hiển thị", func(s *alertsv1.EmailRuleSpec) { s.Recipients = []string{"SOC <soc@example.com>"} }, "recipients.0", "INVALID"},
		{"có xuống dòng", func(s *alertsv1.EmailRuleSpec) {
			s.Recipients = []string{"a@example.com", "soc@example.com\nBcc: x@example.com"}
		}, "recipients.1", "INVALID"},
		{"ngoài ASCII", func(s *alertsv1.EmailRuleSpec) { s.Recipients = []string{"sóc@example.com"} }, "recipients.0", "INVALID"},
		{"nhóm không phải ID", func(s *alertsv1.EmailRuleSpec) { s.GroupId = "kế toán" }, "group_id", "INVALID"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := l.rules.CreateEmailRule(t.Context(), &alertsv1.CreateEmailRuleRequest{Actor: adminActor(), Spec: spec(tt.edit)})
			require.Equal(t, map[string]string{tt.field: tt.code}, fieldViolations(t, err))
		})
	}

	_, err := l.rules.CreateEmailRule(t.Context(), &alertsv1.CreateEmailRuleRequest{
		Actor: adminActor(), Spec: spec(func(s *alertsv1.EmailRuleSpec) { s.GroupId = groupA.String() }),
	})
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "nhóm không có trong bản chép và chưa khai Agent Management")
	require.Equal(t, contract.GroupUnknownReason, rpcerr.Reason(err))
	require.Empty(t, l.list(t).GetRules())
}

// TestEmailRuleSaveConflictsAndAudit: tên không trùng theo chữ hoa thường, người lưu sau bằng bản cũ bị từ chối, và
// mỗi thay đổi có một dòng kiểm toán.
func TestEmailRuleSaveConflictsAndAudit(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	created := l.rule(t, func(s *alertsv1.EmailRuleSpec) {
		s.Name = " Kế toán "
		s.Sources = []string{"system", "rule", "rule"}
		s.Recipients = []string{"SOC@Example.com", " soc@example.com ", "it@example.com"}
	})
	require.Equal(t, "Kế toán", created.GetSpec().GetName())
	require.Equal(t, []string{"rule", "system"}, created.GetSpec().GetSources())
	require.Equal(t, []string{"soc@example.com", "it@example.com"}, created.GetSpec().GetRecipients(), "chữ thường, bỏ trùng")
	require.EqualValues(t, 1, created.GetRevision())

	_, err := l.rules.CreateEmailRule(t.Context(), &alertsv1.CreateEmailRuleRequest{
		Actor: adminActor(), Spec: spec(func(s *alertsv1.EmailRuleSpec) { s.Name = "KẾ TOÁN" }),
	})
	require.Equal(t, codes.AlreadyExists, status.Code(err))
	require.Equal(t, contract.EmailRuleNameReason, rpcerr.Reason(err))

	saved := l.update(t, created, func(s *alertsv1.EmailRuleSpec) { s.Recipients = []string{"it@example.com"} })
	require.EqualValues(t, 2, saved.GetRevision())
	_, err = l.rules.UpdateEmailRule(t.Context(), &alertsv1.UpdateEmailRuleRequest{
		Actor: adminActor(), RuleId: created.GetRuleId(), Revision: created.GetRevision(), Spec: created.GetSpec(),
	})
	require.Equal(t, codes.Aborted, status.Code(err), "người lưu sau bằng bản cũ")
	require.Equal(t, contract.VersionConflictReason, rpcerr.Reason(err))
	_, err = l.rules.DeleteEmailRule(t.Context(), &alertsv1.DeleteEmailRuleRequest{
		Actor: adminActor(), RuleId: created.GetRuleId(), Revision: created.GetRevision(),
	})
	require.Equal(t, codes.Aborted, status.Code(err))

	_, err = l.rules.DeleteEmailRule(t.Context(), &alertsv1.DeleteEmailRuleRequest{
		Actor: adminActor(), RuleId: saved.GetRuleId(), Revision: saved.GetRevision(),
	})
	require.NoError(t, err)
	require.Empty(t, l.list(t).GetRules())
	_, err = l.rules.UpdateEmailRule(t.Context(), &alertsv1.UpdateEmailRuleRequest{
		Actor: adminActor(), RuleId: saved.GetRuleId(), Revision: saved.GetRevision() + 1, Spec: saved.GetSpec(),
	})
	require.Equal(t, codes.NotFound, status.Code(err))
	l.rule(t, func(s *alertsv1.EmailRuleSpec) { s.Name = "Kế toán" }) // Tên của quy tắc đã xoá dùng lại được.

	for action, want := range map[string]int64{"alert.email_rule.create": 2, "alert.email_rule.update": 1, "alert.email_rule.delete": 1} {
		require.Equal(t, want, l.number(t,
			"SELECT count(*) FROM audit_events WHERE action = $1 AND outcome = 'success' AND object_type = 'email_rule'", action), action)
	}
}

// TestEmailRuleLimitHoldsUnderConcurrentCreates: đã có 99 quy tắc thì hai lời tạo cùng lúc chỉ một lời được.
func TestEmailRuleLimitHoldsUnderConcurrentCreates(t *testing.T) {
	t.Parallel()
	l := newMailLab(t)
	for range contract.MaxEmailRules - 1 {
		l.rule(t, nil)
	}
	errs := make([]error, 2)
	var workers sync.WaitGroup
	for i := range errs {
		workers.Go(func() {
			_, errs[i] = l.rules.CreateEmailRule(t.Context(), &alertsv1.CreateEmailRuleRequest{Actor: adminActor(), Spec: spec(nil)})
		})
	}
	workers.Wait()
	failed := errs[0]
	if failed == nil {
		failed = errs[1]
	}
	require.Equal(t, codes.FailedPrecondition, status.Code(failed), "đúng một lời bị từ chối")
	require.Equal(t, contract.EmailRuleLimitReason, rpcerr.Reason(failed))
	require.True(t, errs[0] == nil || errs[1] == nil, "đúng một lời thành công")
	require.Len(t, l.list(t).GetRules(), contract.MaxEmailRules)
}
