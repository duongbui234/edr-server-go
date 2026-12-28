package integrationservice_test

// Các tuyến nguồn IoC qua HTTPS thật (06.22 mục 41.3): Check ở Identity & Access, mTLS tới
// Integration Service, server TAXII giả lập.

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/apigateway"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/taxiisim"
)

// TestIOCSourceRoutes: Administrator khai, kéo thử, bật, tắt và xoá qua REST; mật khẩu không trở lại;
// vai trò khác chỉ thấy thẻ tình trạng.
func TestIOCSourceRoutes(t *testing.T) {
	t.Parallel()
	const secret = "mat-khau-\"co\"-ky-tu-la"
	scenario := taxiisim.Sample(time.Now())
	scenario.Username, scenario.Password = "edr", secret
	s := newIOCLab(t, scenario)
	c := startConsole(t, s.pages, apigateway.WithIocSourceAdmin(s.sources))
	admin := c.login(t, "primary", "permanent-password")
	const path = "/integrations/ioc-sources"

	body := map[string]any{
		"name": "CERT", "url": s.url, "auth_kind": "basic", "username": "edr", "secret": secret, "ca_pem": string(s.ca.PEM),
		"interval_seconds": 3600, "validity_days": 90, "severity_sha256": 4, "severity_sha1": 4,
		"severity_md5": 4, "severity_ip": 3, "max_iocs": 10000,
	}
	encode := func(value map[string]any) string {
		data, err := json.Marshal(value)
		require.NoError(t, err)
		return string(data)
	}

	out := c.call(t, admin, http.MethodPost, path, encode(body))
	require.Equal(t, http.StatusCreated, out.status, out.body)
	var saved struct {
		SourceID string `json:"source_id"` // Để dựng đường dẫn các bước sau.
		Version  uint64 `json:"version"`
	}
	require.NoError(t, json.Unmarshal([]byte(out.body), &saved), out.body)
	item := path + "/" + saved.SourceID
	version := func(v uint64) string { return encode(map[string]any{"version": v}) }

	duplicate := c.call(t, admin, http.MethodPost, path, encode(body))
	require.Equal(t, http.StatusConflict, duplicate.status, duplicate.body)
	require.Contains(t, duplicate.body, "IOC_SOURCE_NAME_TAKEN")

	early := c.call(t, admin, http.MethodPost, item+"/enable", version(saved.Version))
	require.Equal(t, http.StatusConflict, early.status, early.body)
	require.Contains(t, early.body, "IOC_SOURCE_NOT_TESTED")

	pulled := c.call(t, admin, http.MethodPost, item+"/test", "")
	require.Equal(t, http.StatusOK, pulled.status, pulled.body)
	require.Contains(t, pulled.body, `"error_code":""`)
	require.Contains(t, pulled.body, `"accepted":5`)
	require.Contains(t, pulled.body, `{"code":"IP_INTERNAL","count":1}`)

	enabled := c.call(t, admin, http.MethodPost, item+"/enable", version(saved.Version))
	require.Equal(t, http.StatusOK, enabled.status, enabled.body)
	var toggled struct {
		Version uint64 `json:"version"`
	}
	require.NoError(t, json.Unmarshal([]byte(enabled.body), &toggled))
	disabled := c.call(t, admin, http.MethodPost, item+"/disable", version(toggled.Version))
	require.Equal(t, http.StatusOK, disabled.status, disabled.body)

	listed := c.call(t, admin, http.MethodGet, path, "")
	require.Equal(t, http.StatusOK, listed.status, listed.body)
	require.Contains(t, listed.body, `"auth_kind":"basic"`)
	require.Contains(t, listed.body, `"has_secret":true`)
	for _, reply := range []reply{out, duplicate, pulled, listed} {
		require.NotContains(t, reply.body, "mat-khau-")
	}

	// Sửa: giữ bí mật khi không gửi; giá trị sai theo từng ô; bản cũ là 409.
	require.NoError(t, json.Unmarshal([]byte(disabled.body), &toggled))
	delete(body, "secret")
	delete(body, "ca_pem")
	body["version"], body["interval_seconds"] = toggled.Version, 60
	invalid := c.call(t, admin, http.MethodPut, item, encode(body))
	require.Equal(t, http.StatusUnprocessableEntity, invalid.status, invalid.body)
	require.Contains(t, invalid.body, `"interval_seconds":"OUT_OF_RANGE"`)
	body["interval_seconds"] = 7200
	updated := c.call(t, admin, http.MethodPut, item, encode(body))
	require.Equal(t, http.StatusOK, updated.status, updated.body)
	stale := c.call(t, admin, http.MethodPut, item, encode(body))
	require.Equal(t, http.StatusConflict, stale.status, stale.body)
	require.Contains(t, stale.body, "INTEGRATION_VERSION_CONFLICT")

	// Khuôn sai là 400, ID lạ là 404.
	for name, call := range map[string]reply{
		"thiếu version khi sửa": c.call(t, admin, http.MethodPut, item, `{}`),
		"có version khi khai":   c.call(t, admin, http.MethodPost, path, encode(body)),
		"trường lạ":             c.call(t, admin, http.MethodPost, item+"/enable", `{"version":1,"x":1}`),
		"ID không phải UUID":    c.call(t, admin, http.MethodPost, path+"/abc/test", ""),
	} {
		require.Equal(t, http.StatusBadRequest, call.status, "%s: %s", name, call.body)
	}
	missing := c.call(t, admin, http.MethodPost, path+"/00000000-0000-4000-8000-000000000000/test", "")
	require.Equal(t, http.StatusNotFound, missing.status, missing.body)

	for _, who := range []account{
		c.createUser(t, admin, "phan-tich", auth.RoleSOCAnalyst),
		c.createUser(t, admin, "chi-xem", auth.RoleReadOnly),
	} {
		overview := c.call(t, who, http.MethodGet, "/integrations", "")
		require.Equal(t, http.StatusOK, overview.status, overview.body)
		require.Contains(t, overview.body, `"name":"CERT","state":"disabled"`)
		require.NotContains(t, overview.body, "localhost") // Không URL, không tài khoản.
		for _, call := range []reply{
			c.call(t, who, http.MethodGet, path, ""),
			c.call(t, who, http.MethodPost, path, encode(body)),
			c.call(t, who, http.MethodPost, item+"/test", ""),
			c.call(t, who, http.MethodPost, item+"/enable", version(1)),
			c.call(t, who, http.MethodDelete, item+"?version=1", ""),
		} {
			require.Equal(t, http.StatusForbidden, call.status, call.body)
		}
	}

	// Xoá: cần đúng một ?version=; bản cũ là 409. Lab này không có Detection engine nên danh sách còn chờ gỡ.
	require.NoError(t, json.Unmarshal([]byte(updated.body), &saved))
	for name, query := range map[string]string{
		"thiếu version": "", "version không phải số": "?version=moi", "version 0": "?version=0",
		"tham số lạ": "?version=1&x=1", "hai version": "?version=1&version=2",
	} {
		bad := c.call(t, admin, http.MethodDelete, item+query, "")
		require.Equal(t, http.StatusBadRequest, bad.status, "%s: %s", name, bad.body)
	}
	old := c.call(t, admin, http.MethodDelete, item+"?version=1", "")
	require.Equal(t, http.StatusConflict, old.status, old.body)
	require.Contains(t, old.body, "INTEGRATION_VERSION_CONFLICT")
	current := item + "?version=" + strconv.FormatUint(saved.Version, 10)
	deleted := c.call(t, admin, http.MethodDelete, current, "")
	require.Equal(t, http.StatusOK, deleted.status, deleted.body)
	require.JSONEq(t, `{"removed_values":0,"list_removal_pending":true}`, deleted.body)
	gone := c.call(t, admin, http.MethodDelete, current, "")
	require.Equal(t, http.StatusNotFound, gone.status, gone.body)
	require.JSONEq(t, `{"sources":[]}`, c.call(t, admin, http.MethodGet, path, "").body)
}
