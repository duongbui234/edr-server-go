package integrationservice_test

// Kiểm hai tuyến REST gửi lại (LLD 06.22 mục 9.2) bằng đúng đường trình duyệt đi: HTTPS tới
// API Gateway, Identity & Access quyết định quyền, Integration Service làm, bộ nhận syslog TLS
// là đầu kia.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
)

// resendsPath là tuyến tạo lần gửi lại, không có tiền tố /api/v1 (console.call tự thêm).
const resendsPath = "/integrations/siem/resends"

// windowBody dựng thân yêu cầu gửi lại theo giờ như trang Tích hợp gửi: RFC3339, mịn tới mili giây.
func windowBody(from, to time.Time) string {
	const layout = "2006-01-02T15:04:05.000Z07:00" // Khuôn của Date.toISOString ở trình duyệt.
	return fmt.Sprintf(`{"from":%q,"to":%q}`, from.UTC().Format(layout), to.UTC().Format(layout))
}

// resendView là phần của GET /integrations mà test này đọc.
type resendView struct {
	SIEM struct {
		Gaps []struct {
			ID     string  `json:"id"`     // Để gửi lại đúng khoảng.
			To     *string `json:"to"`     // null khi SIEM còn tắt.
			Resent bool    `json:"resent"` // Đã gửi lại xong.
		} `json:"gaps"`
		Resend *struct {
			ID        string `json:"id"`         // ID lần gửi lại.
			State     string `json:"state"`      // running, done, cancelled hoặc failed.
			SentCount uint64 `json:"sent_count"` // Số dòng đã gửi.
		} `json:"resend"`
	} `json:"siem"`
}

// view đọc thẻ tình trạng như một người dùng bất kỳ.
func (c console) view(t *testing.T, who account) resendView {
	t.Helper()
	out := c.call(t, who, http.MethodGet, "/integrations", "")
	require.Equal(t, http.StatusOK, out.status, out.body)
	var body resendView
	require.NoError(t, json.Unmarshal([]byte(out.body), &body), out.body)
	return body
}

// startResend gửi yêu cầu, đòi 202 và trả ID lần gửi lại.
func (c console) startResend(t *testing.T, who account, body string) string {
	t.Helper()
	out := c.call(t, who, http.MethodPost, resendsPath, body)
	require.Equal(t, http.StatusAccepted, out.status, out.body)
	var created struct {
		ID string `json:"id"` // ID của lần vừa tạo.
	}
	require.NoError(t, json.Unmarshal([]byte(out.body), &created), out.body)
	require.NotEmpty(t, created.ID)
	return created.ID
}

// TestSIEMResendOverREST: tạo lần gửi lại theo giờ và theo khoảng chưa gửi, huỷ, và mọi lời
// từ chối ra đúng mã HTTP cùng mã lỗi.
func TestSIEMResendOverREST(t *testing.T) {
	t.Parallel()
	// 20 dòng/giây: lần gửi lại 200 bản còn chạy khi các lời gọi sau tới.
	s := newSendLab(t, func(o *siem.LoopOptions) { o.ResendRate = 20 })
	c := startConsole(t, s.client)
	admin := c.login(t, "primary", "permanent-password")
	now := time.Now()
	lastHour := windowBody(now.Add(-time.Hour), now.Add(time.Minute))

	off := c.call(t, admin, http.MethodPost, resendsPath, lastHour)
	require.Equal(t, "SIEM_DISABLED", decodeError(t, off, http.StatusConflict).Code)

	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	sent := s.publishFindings(t, 200)
	delivered(t, sent, receiver) // Lần đầu, qua luồng chính.

	// Ô sai: 422 kèm tên ô; không lần nào được tạo.
	for name, tt := range map[string]struct {
		body   string            // Thân gửi lên.
		fields map[string]string // Ô sai mà phản hồi phải nêu.
	}{
		"thiếu cả hai mốc":   {`{}`, map[string]string{"from": "REQUIRED", "to": "REQUIRED"}},
		"giờ không đọc được": {`{"from":"hôm qua","to":"2026-12-28T03:00:00Z"}`, map[string]string{"from": "INVALID"}},
		"quá 7 ngày":         {windowBody(now.Add(-8*24*time.Hour), now), map[string]string{"from": "OUT_OF_RANGE"}},
		"khoảng ngược":       {windowBody(now, now.Add(-time.Hour)), map[string]string{"to": "INVALID"}},
		"khoảng không có":    {`{"gap_id":"` + uuid.NewString() + `"}`, map[string]string{"gap_id": "INVALID"}},
		"gap_id rỗng":        {`{"gap_id":""}`, map[string]string{"gap_id": "INVALID"}},
	} {
		out := c.call(t, admin, http.MethodPost, resendsPath, tt.body)
		refused := decodeError(t, out, http.StatusUnprocessableEntity)
		require.Equal(t, "VALIDATION_FAILED", refused.Code, name)
		require.Equal(t, tt.fields, refused.Fields, name)
	}
	// Thân sai khuôn: 400.
	for name, body := range map[string]string{
		"rỗng":            "",
		"không phải JSON": "{",
		"trường lạ":       `{"from":"2026-12-28T03:00:00Z","all":true}`,
		"sai kiểu":        `{"from":5}`,
		"cả hai cách":     `{"gap_id":"` + uuid.NewString() + `","from":"2026-12-28T03:00:00Z"}`,
	} {
		out := c.call(t, admin, http.MethodPost, resendsPath, body)
		require.Equal(t, "INVALID_REQUEST", decodeError(t, out, http.StatusBadRequest).Code, name)
	}
	require.Equal(t, http.StatusBadRequest, c.call(t, admin, http.MethodPost, resendsPath+"?x=1", lastHour).status)
	require.Nil(t, c.view(t, admin).SIEM.Resend, "không lời nào ở trên tạo được lần gửi lại")

	id := c.startResend(t, admin, lastHour)
	again := c.call(t, admin, http.MethodPost, resendsPath, lastHour)
	require.Equal(t, "SIEM_RESEND_RUNNING", decodeError(t, again, http.StatusConflict).Code)
	running := c.view(t, admin).SIEM.Resend
	require.NotNil(t, running)
	require.Equal(t, id, running.ID)
	require.Equal(t, "running", running.State)

	cancelPath := resendsPath + "/" + id + "/cancel"
	require.Equal(t, http.StatusBadRequest, c.call(t, admin, http.MethodPost, cancelPath, `{}`).status, "tuyến huỷ không nhận thân")
	cancelled := c.call(t, admin, http.MethodPost, cancelPath, "")
	require.Equal(t, http.StatusOK, cancelled.status, cancelled.body)
	require.Equal(t, "cancelled", c.view(t, admin).SIEM.Resend.State)
	finished := c.call(t, admin, http.MethodPost, cancelPath, "")
	require.Equal(t, "SIEM_RESEND_NOT_RUNNING", decodeError(t, finished, http.StatusConflict).Code)
	unknown := c.call(t, admin, http.MethodPost, resendsPath+"/"+uuid.NewString()+"/cancel", "")
	require.Equal(t, "NOT_FOUND", decodeError(t, unknown, http.StatusNotFound).Code)
	malformed := c.call(t, admin, http.MethodPost, resendsPath+"/khong-phai-id/cancel", "")
	require.Equal(t, "INVALID_REQUEST", decodeError(t, malformed, http.StatusBadRequest).Code)

	// Theo khoảng chưa gửi: tắt, ghi vài bản, bật lại, bấm "Gửi lại" của khoảng đó.
	version = s.disable(version, receiver.Port)
	s.openGap(t)
	missed := s.publishFindings(t, 3)
	s.enable(version, receiver.Port, 2)
	s.closedGap(t)
	gaps := c.view(t, admin).SIEM.Gaps
	require.Len(t, gaps, 1)
	gapResend := c.startResend(t, admin, `{"gap_id":"`+gaps[0].ID+`"}`)
	eventually(t, func() bool {
		resend := c.view(t, admin).SIEM.Resend
		return resend != nil && resend.ID == gapResend && resend.State == "done"
	}, "gửi lại khoảng chưa gửi xong")
	delivered(t, append(sent, missed...), receiver)
	require.True(t, c.view(t, admin).SIEM.Gaps[0].Resent)
}

// TestOnlyAdministratorReachesResendRoutes: SOC Analyst và Read-only gọi thẳng API tạo hay huỷ
// gửi lại đều bị 403, Identity & Access ghi access_denied, Integration Service không nhận gì.
func TestOnlyAdministratorReachesResendRoutes(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	c := startConsole(t, s.client)
	admin := c.login(t, "primary", "permanent-password")
	routes := []struct{ path, body string }{
		{resendsPath, `{"gap_id":"` + uuid.NewString() + `"}`},
		{resendsPath + "/" + uuid.NewString() + "/cancel", ""},
	}
	for _, who := range []account{
		c.createUser(t, admin, "phan-tich", auth.RoleSOCAnalyst),
		c.createUser(t, admin, "chi-xem", auth.RoleReadOnly),
	} {
		for _, route := range routes {
			out := c.call(t, who, http.MethodPost, route.path, route.body)
			require.Equal(t, "FORBIDDEN", decodeError(t, out, http.StatusForbidden).Code, route.path)
		}
	}
	require.Empty(t, s.audits(t), "Integration Service không nhận lời gọi nào")
	require.Equal(t, 4, c.denied(t, "integrations.write")) // Hai tài khoản × hai tuyến.

	// Thiếu token CSRF thì lời ghi bị từ chối; Gateway chưa có client thì 503.
	forged := account{cookie: admin.cookie, csrf: ""}
	off := startConsole(t, nil)
	operator := off.login(t, "primary", "permanent-password")
	for _, route := range routes {
		require.Equal(t, http.StatusForbidden, c.call(t, forged, http.MethodPost, route.path, route.body).status, route.path)
		out := off.call(t, operator, http.MethodPost, route.path, route.body)
		require.Equal(t, http.StatusServiceUnavailable, out.status, "%s: %s", route.path, out.body)
	}
}
