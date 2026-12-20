package identityaccess_test

import (
	"encoding/base64"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/identityaccess"
)

// checkScope gọi Check tuyến GET /api/v1/events bằng cookie phiên của user và
// trả danh tính đã kiểm. Dừng test nếu Check lỗi hoặc không cho phép.
func checkScope(t *testing.T, c adminTestConsole, user adminTestSession) *iam.CheckedIdentity {
	t.Helper()
	token, err := base64.RawURLEncoding.DecodeString(user.cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := c.rpc.Check(t.Context(), &iam.CheckRequest{Session: &iam.SessionRequest{
		SessionToken: token, Ip: "127.0.0.1", Method: "GET", RouteTemplate: events.EventsPath, RequestId: uuid.NewString(),
	}})
	if err != nil || reply.GetDecision() != iam.CheckDecision_CHECK_DECISION_ALLOWED {
		t.Fatalf("Check: %v %v", reply, err)
	}
	return reply.GetIdentity()
}

// Fixture giới hạn nhóm chỉ là công cụ nghiệm thu: quyết định điều phối
// 20/12/2026 (spec Phase 2 phần 4 b1) cho Check đọc bảng iam_user_group_scope
// chỉ khi cấu hình lab bật, mặc định tắt trong sản phẩm. Khi tắt, một dòng
// fixture trong bảng không được thu hẹp phạm vi của tài khoản.
func TestGroupScopeFixtureIsOffByDefault(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")
	scoped := c.createActiveUser(t, admin, "unscoped-analyst", "soc_analyst")
	if _, err := c.owner.ExecContext(t.Context(),
		`INSERT INTO iam_user_group_scope (user_id, group_id) VALUES ($1, $2)`, scoped.userID, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	if identity := checkScope(t, c, scoped); !identity.GetAllGroups() || len(identity.GetGroupIds()) != 0 {
		t.Fatalf("fixture tắt mà Check vẫn thu hẹp phạm vi: %v", identity)
	}
}

// Fixture giới hạn nhóm của Phase 2 (06.23 mục 7, dòng "Phase 2, ba vai trò";
// kế hoạch "Nghiệm thu Phase 2", Web Console): mặc định M1 mọi tài khoản có
// toàn bộ nhóm. Khi bảng iam_user_group_scope có dòng của một tài khoản, Check
// trả đúng các nhóm đó và all_groups=false, đọc lại ở mỗi lần kiểm. Role
// runtime chỉ đọc bảng; chỉ lab (superuser hay role migration) ghi fixture.
// Test bật fixture bằng WithGroupScopeFixture, như lab-events và lab-console.
func TestGroupScopeFixtureLimitsCheckedIdentity(t *testing.T) {
	c := startAdminTestConsoleWithOptions(t, time.Now, identityaccess.WithGroupScopeFixture())
	ctx := t.Context()
	admin := c.login(t, "primary", "primary-password")
	scoped := c.createActiveUser(t, admin, "scoped-analyst", "soc_analyst")
	token, err := base64.RawURLEncoding.DecodeString(scoped.cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	check := func() *iam.CheckedIdentity {
		t.Helper()
		reply, err := c.rpc.Check(ctx, &iam.CheckRequest{Session: &iam.SessionRequest{
			SessionToken: token, Ip: "127.0.0.1", Method: "GET", RouteTemplate: events.EventsPath, RequestId: uuid.NewString(),
		}})
		if err != nil || reply.GetDecision() != iam.CheckDecision_CHECK_DECISION_ALLOWED {
			t.Fatalf("Check tài khoản giới hạn: %v %v", reply, err)
		}
		return reply.GetIdentity()
	}

	if identity := check(); !identity.GetAllGroups() || len(identity.GetGroupIds()) != 0 {
		t.Fatalf("không có fixture vẫn phải là toàn bộ nhóm: %v", identity)
	}

	groups := []string{uuid.NewString(), uuid.NewString()}
	slices.Sort(groups)
	for _, group := range []string{groups[1], groups[0]} {
		if _, err := c.owner.ExecContext(ctx,
			`INSERT INTO iam_user_group_scope (user_id, group_id) VALUES ($1, $2)`, scoped.userID, group); err != nil {
			t.Fatal(err)
		}
	}
	identity := check()
	if identity.GetAllGroups() || !slices.Equal(identity.GetGroupIds(), groups) {
		t.Fatalf("fixture hai nhóm phải trả all_groups=false và đúng hai nhóm theo thứ tự: %v", identity)
	}

	// Administrator không có dòng fixture vẫn giữ toàn bộ nhóm.
	adminToken, err := base64.RawURLEncoding.DecodeString(admin.cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := c.rpc.Check(ctx, &iam.CheckRequest{Session: &iam.SessionRequest{
		SessionToken: adminToken, Ip: "127.0.0.1", Method: "GET", RouteTemplate: events.EventsPath, RequestId: uuid.NewString(),
	}})
	if err != nil || !reply.GetIdentity().GetAllGroups() {
		t.Fatalf("Administrator mất toàn bộ nhóm: %v %v", reply, err)
	}

	var canRead, canWrite bool
	if err := c.owner.QueryRowContext(ctx, `
		SELECT has_table_privilege('identity_access_runtime', 'iam_user_group_scope', 'SELECT'),
		       has_table_privilege('identity_access_runtime', 'iam_user_group_scope', 'INSERT,UPDATE,DELETE,TRUNCATE')`).
		Scan(&canRead, &canWrite); err != nil {
		t.Fatal(err)
	}
	if !canRead || canWrite {
		t.Fatalf("role runtime: đọc=%v (cần true), ghi=%v (cần false)", canRead, canWrite)
	}
}
