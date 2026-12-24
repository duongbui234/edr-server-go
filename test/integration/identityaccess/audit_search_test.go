package identityaccess_test

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

// auditPage là phản hồi của GET /api/v1/audit theo hợp đồng HTTPS. Test tự khai
// khuôn riêng, không dùng kiểu của Gateway, để đổi tên trường JSON làm ca đỏ.
type auditPage struct {
	Items      []auditItem `json:"items"`       // Mới nhất trước.
	NextCursor *string     `json:"next_cursor"` // null khi hết.
	// RejectedCount: số bản tin kho gom không ghi được, từ trước tới nay.
	RejectedCount int64 `json:"rejected_count"`
	// Sources: tình trạng của bốn nơi gửi mốc đầy đủ.
	Sources []auditSource `json:"sources"`
	// CompleteUntil: mốc nhỏ nhất của bốn nơi; null khi còn nơi chưa gửi mốc.
	CompleteUntil *time.Time `json:"complete_until"`
}

// auditSource là một nơi gửi trên trang.
type auditSource struct {
	Service       string     `json:"service"`
	CompleteUntil *time.Time `json:"complete_until"` // null: chưa nhận mốc nào.
	Stale         bool       `json:"stale"`
}

// auditItem là một bản ghi trên trang. Trường con trỏ là trường có thể null.
type auditItem struct {
	ID            string          `json:"id"`
	OccurredAt    time.Time       `json:"occurred_at"`
	Service       string          `json:"service"`
	ActorType     string          `json:"actor_type"`
	ActorID       *string         `json:"actor_id"`
	ActorUsername *string         `json:"actor_username"`
	ActorIP       *string         `json:"actor_ip"`
	Action        string          `json:"action"`
	ObjectType    string          `json:"object_type"`
	ObjectID      *string         `json:"object_id"`
	Outcome       string          `json:"outcome"`
	ReasonCode    *string         `json:"reason_code"`
	RequestID     string          `json:"request_id"`
	Details       json.RawMessage `json:"details"`
}

// searchAudit gọi trang kiểm toán bằng phiên session với bộ lọc query và đòi 200.
func (c adminTestConsole) searchAudit(t *testing.T, session adminTestSession, query url.Values) auditPage {
	t.Helper()
	path := "/audit"
	if len(query) != 0 {
		path += "?" + query.Encode()
	}
	got := c.expect(t, session, http.MethodGet, path, "", http.StatusOK, "")
	var page auditPage
	if err := json.Unmarshal(got.body, &page); err != nil {
		t.Fatalf("đọc trang kiểm toán: %v", err)
	}
	return page
}

// TestAuditSearchShowsIdentityRecordsToAdministrator: Administrator thấy thao tác
// của Identity & Access, gồm cả lần bị từ chối, mới nhất trước; người khác nhận
// 403 (06.23 mục 8.7).
func TestAuditSearchShowsIdentityRecordsToAdministrator(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")
	c.expect(t, admin, http.MethodPost, "/users",
		`{"username":"an","role":"soc_analyst","temporary_password":"temporary-password"}`, http.StatusCreated, "")
	// Đăng nhập sai để có một bản ghi thất bại mang mã lý do.
	c.expect(t, adminTestSession{}, http.MethodPost, "/auth/login",
		`{"username":"primary","password":"wrong-password"}`, http.StatusUnauthorized, "LOGIN_DENIED")

	page := c.searchAudit(t, admin, nil)

	var created, denied *auditItem
	for i, item := range page.Items {
		if i > 0 && item.OccurredAt.After(page.Items[i-1].OccurredAt) {
			t.Fatalf("dòng %d mới hơn dòng trước nó: trang phải xếp mới nhất trước", i)
		}
		switch {
		case item.Action == "users.create" && item.Outcome == "success":
			created = &page.Items[i]
		case item.Action == "auth.login" && item.Outcome == "failure":
			denied = &page.Items[i]
		}
	}
	if created == nil || created.Service != "identity-access" || created.ActorUsername == nil || *created.ActorUsername != "primary" {
		t.Fatalf("thiếu bản ghi tạo tài khoản với tên người làm: %+v", created)
	}
	if denied == nil || denied.ReasonCode == nil || *denied.ReasonCode == "" {
		t.Fatalf("thiếu lần đăng nhập bị từ chối kèm lý do: %+v", denied)
	}

	soc := c.login(t, "an", "temporary-password")
	c.expect(t, soc, http.MethodPost, "/auth/password/change",
		`{"current_password":"temporary-password","new_password":"analyst-password"}`, http.StatusNoContent, "")
	soc = c.login(t, "an", "analyst-password")
	c.expect(t, soc, http.MethodGet, "/audit", "", http.StatusForbidden, "FORBIDDEN")

	// Lần bị từ chối vừa rồi phải tra được ngay trên trang.
	refused := c.searchAudit(t, admin, url.Values{"action": {"audit.read"}, "outcome": {"failure"}})
	if len(refused.Items) != 1 || refused.Items[0].ActorUsername == nil || *refused.Items[0].ActorUsername != "an" {
		t.Fatalf("thiếu bản ghi access_denied của SOC Analyst: %+v", refused.Items)
	}
}

// TestAuditSearchFiltersAndPages: bộ lọc và phân trang theo khoá. Mỗi trang giữ
// khoảng giờ của trang đầu, không dòng nào lặp hay sót.
func TestAuditSearchFiltersAndPages(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")
	for _, name := range []string{"an", "binh", "chi"} {
		c.expect(t, admin, http.MethodPost, "/users",
			`{"username":"`+name+`","role":"read_only","temporary_password":"temporary-password"}`, http.StatusCreated, "")
	}
	created := url.Values{"action": {"users.create"}, "actor": {"primary"}, "object_type": {"user"},
		"service": {"identity-access"}, "outcome": {"success"}}

	all := c.searchAudit(t, admin, created)
	require.Len(t, all.Items, 3)
	require.Nil(t, all.NextCursor)

	t.Run("actor nhận cả ID tài khoản", func(t *testing.T) {
		byID := url.Values{"action": {"users.create"}, "actor": {*all.Items[0].ActorID}}
		require.Len(t, c.searchAudit(t, admin, byID).Items, 3)
	})
	t.Run("object_id chọn đúng một đối tượng", func(t *testing.T) {
		one := url.Values{"object_id": {*all.Items[1].ObjectID}, "action": {"users.create"}}
		page := c.searchAudit(t, admin, one)
		require.Len(t, page.Items, 1)
		require.Equal(t, all.Items[1].ID, page.Items[0].ID)
	})
	t.Run("bộ lọc không khớp trả trang rỗng", func(t *testing.T) {
		page := c.searchAudit(t, admin, url.Values{"actor": {"nobody"}})
		require.Empty(t, page.Items)
		require.Nil(t, page.NextCursor)
	})
	t.Run("đi hết các trang", func(t *testing.T) {
		var seen []string
		query := url.Values{"action": {"users.create"}, "limit": {"2"}}
		for range 3 {
			page := c.searchAudit(t, admin, query)
			for _, item := range page.Items {
				seen = append(seen, item.ID)
			}
			if page.NextCursor == nil {
				break
			}
			query.Set("cursor", *page.NextCursor)
		}
		require.Equal(t, []string{all.Items[0].ID, all.Items[1].ID, all.Items[2].ID}, seen)
	})
	t.Run("khoảng giờ đóng ở đầu, mở ở cuối", func(t *testing.T) {
		at := all.Items[0].OccurredAt
		atOnly := url.Values{"action": {"users.create"}, "from": {at.Format(time.RFC3339)},
			"to": {at.Add(time.Second).Format(time.RFC3339)}}
		require.NotEmpty(t, c.searchAudit(t, admin, atOnly).Items)
		before := url.Values{"action": {"users.create"}, "from": {at.Add(-time.Hour).Format(time.RFC3339)},
			"to": {all.Items[2].OccurredAt.Format(time.RFC3339)}}
		require.Empty(t, c.searchAudit(t, admin, before).Items)
	})
	t.Run("tham số sai trả 400", func(t *testing.T) {
		for _, query := range []string{
			"limit=201", "limit=0", "outcome=maybe", "action=Users.Create", "cursor=khong-phai-cursor",
			"from=hom-qua", "from=2026-01-02T00:00:00Z&to=2026-01-01T00:00:00Z", "actor=", "la=1", "actor=a&actor=b",
		} {
			c.expect(t, admin, http.MethodGet, "/audit?"+query, "", http.StatusBadRequest, "INVALID_REQUEST")
		}
	})
}

// TestAuditSearchKeepsFutureRecordsWithoutUpperBound: bản ghi mang giờ của máy
// chạy nhanh hơn vẫn hiện khi không nêu to (CODING_STANDARDS, "Thời gian giữa
// nhiều máy").
func TestAuditSearchKeepsFutureRecordsWithoutUpperBound(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")
	_, err := c.owner.ExecContext(t.Context(), `
		INSERT INTO audit_events (id, occurred_at, service, event_type, actor_type, actor_id, action, object_type, outcome, request_id)
		VALUES (gen_random_uuid(), now() + interval '30 seconds', 'identity-access', 'session', 'system', 'identity-access',
		        'clock.ahead', 'audit', 'success', gen_random_uuid())`)
	require.NoError(t, err)
	require.Len(t, c.searchAudit(t, admin, url.Values{"action": {"clock.ahead"}}).Items, 1)
}

// TestAuditViewIsRecordedOrRefused: mỗi lượt xem ghi audit.read kèm bộ lọc và
// số dòng; không ghi được thì 503 và không dòng nào đi ra (06.23 mục 8.7).
func TestAuditViewIsRecordedOrRefused(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")

	c.searchAudit(t, admin, url.Values{"actor": {"primary"}, "outcome": {"success"}})
	views := c.searchAudit(t, admin, url.Values{"action": {"audit.read"}})
	require.Len(t, views.Items, 1, "lượt xem trước phải có trong kho, lượt đang xem thì chưa")
	require.Equal(t, "audit", views.Items[0].ObjectType)
	var evidence struct {
		Actor   string    `json:"actor"`
		Outcome string    `json:"outcome"`
		From    time.Time `json:"from"`
		Rows    *int      `json:"rows"`
	}
	require.NoError(t, json.Unmarshal(views.Items[0].Details, &evidence))
	require.Equal(t, "primary", evidence.Actor)
	require.Equal(t, "success", evidence.Outcome)
	require.False(t, evidence.From.IsZero())
	require.NotNil(t, evidence.Rows)
	require.Positive(t, *evidence.Rows)

	repair := c.breakAudit(t)
	refused := c.expect(t, admin, http.MethodGet, "/audit", "", http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
	require.NotContains(t, string(refused.body), "items")
	repair()
}

// TestAuditPageStopsAtDetailsBudget: trang dừng sớm khi bằng chứng quá lớn để
// phản hồi gRPC không vượt giới hạn, và next_cursor đi tiếp được.
func TestAuditPageStopsAtDetailsBudget(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")
	for range 3 {
		_, err := c.owner.ExecContext(t.Context(), `
			INSERT INTO audit_events (id, occurred_at, service, event_type, actor_type, actor_id, action, object_type,
			                          outcome, request_id, details)
			VALUES (gen_random_uuid(), now(), 'identity-access', 'session', 'system', 'identity-access', 'big.evidence',
			        'audit', 'success', gen_random_uuid(), jsonb_build_object('blob', $1::text))`,
			strings.Repeat("x", 900<<10))
		require.NoError(t, err)
	}
	query := url.Values{"action": {"big.evidence"}}
	first := c.searchAudit(t, admin, query)
	require.Len(t, first.Items, 2)
	require.NotNil(t, first.NextCursor)
	query.Set("cursor", *first.NextCursor)
	second := c.searchAudit(t, admin, query)
	require.Len(t, second.Items, 1)
	require.Nil(t, second.NextCursor)
}

// TestAuditArchiveReceivesRecordsFromBeforeUpgrade: bản ghi ghi trước migration
// kho gom hiện đúng một lần sau nâng cấp (người dùng, 24/12/2026).
func TestAuditArchiveReceivesRecordsFromBeforeUpgrade(t *testing.T) {
	const oldID = "11111111-1111-1111-1111-111111111111"
	c := startAdminTestConsoleSeeded(t, time.Now, func(t *testing.T, owner *sql.DB) {
		migrations, err := goose.NewProvider(goose.DialectPostgres, owner,
			os.DirFS("../../../internal/identityaccess/migrations"))
		require.NoError(t, err)
		_, err = migrations.UpTo(t.Context(), 4) // Lược đồ của Đợt 3.
		require.NoError(t, err)
		_, err = owner.ExecContext(t.Context(), `
			INSERT INTO audit_events (id, occurred_at, service, event_type, actor_type, actor_id, action, object_type, outcome, request_id)
			VALUES ($1, now() - interval '1 hour', 'identity-access', 'session', 'system', 'identity-access',
			        'before.upgrade', 'audit', 'success', gen_random_uuid())`, oldID)
		require.NoError(t, err)
	})
	admin := c.login(t, "primary", "primary-password")
	page := c.searchAudit(t, admin, url.Values{"action": {"before.upgrade"}})
	require.Len(t, page.Items, 1)
	require.Equal(t, oldID, page.Items[0].ID)
}

// TestAuditArchiveIsAppendOnlyForRuntime: role chạy thêm và đọc được kho gom,
// không sửa, xoá hay làm rỗng được (ADR 0014).
func TestAuditArchiveIsAppendOnlyForRuntime(t *testing.T) {
	c := startAdminTestConsole(t)
	conn, err := c.owner.Conn(t.Context())
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	_, err = conn.ExecContext(t.Context(), "SET ROLE identity_access_runtime")
	require.NoError(t, err)
	_, err = conn.ExecContext(t.Context(), "SELECT count(*) FROM audit_archive")
	require.NoError(t, err)
	for _, statement := range []string{
		"UPDATE audit_archive SET action = 'x'", "DELETE FROM audit_archive", "TRUNCATE audit_archive",
		"ALTER TABLE audit_archive ADD COLUMN x int", "SELECT * FROM audit_events",
	} {
		_, err := conn.ExecContext(t.Context(), statement)
		var denied *pgconn.PgError
		require.ErrorAs(t, err, &denied, statement)
		require.Equal(t, "42501", denied.Code, statement) // insufficient_privilege, gồm cả "phải là chủ bảng".
	}
	_, err = conn.ExecContext(t.Context(), "RESET ROLE")
	require.NoError(t, err)
}
