package updateservice_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
)

// restUpload là phần của một lượt tải lên ở REST mà test đọc.
type restUpload struct {
	ID            string `json:"id"`             // UUID của lượt.
	State         string `json:"state"`          // Tên ở contract.UploadStateName.
	ReceivedBytes int    `json:"received_bytes"` // Phần kế tiếp bắt đầu ở đây.
	Version       string `json:"version"`        // Có sau phần đầu tiên.
	ErrorCode     string `json:"error_code"`     // Mã từ chối gói.
}

// upload đọc lượt trong một phản hồi có mã want.
func (r reply) upload(t *testing.T, want int) restUpload {
	t.Helper()
	require.Equal(t, want, r.status, r.body)
	var body struct {
		Upload restUpload `json:"upload"` // Lượt sau thao tác.
	}
	require.NoError(t, json.Unmarshal([]byte(r.body), &body), r.body)
	return body.Upload
}

// requireCode đòi phản hồi lỗi có đúng mã HTTP và mã máy đọc được.
func (r reply) requireCode(t *testing.T, status int, code string) {
	t.Helper()
	require.Equal(t, status, r.status, r.body)
	require.Contains(t, r.body, `"code":"`+code+`"`)
}

// begin mở lượt qua REST và trả lượt.
func (c console) begin(t *testing.T, who account, size int) restUpload {
	t.Helper()
	return c.call(t, who, http.MethodPost, "/package-uploads", fmt.Sprintf(`{"file_name":"goi.edrpkg","size_bytes":%d}`, size)).upload(t, http.StatusCreated)
}

// part gửi data vào vị trí offset của lượt id.
func (c console) part(t *testing.T, who account, id string, offset int, data []byte) reply {
	t.Helper()
	return c.send(t, who, http.MethodPut, fmt.Sprintf("/package-uploads/%s/content?offset=%d", id, offset), "application/octet-stream", bytes.NewReader(data))
}

// denials đếm lần bị từ chối vì thiếu quyền của một tài khoản trong kiểm toán của Identity &
// Access.
func (c console) denials(t *testing.T, username string) int {
	t.Helper()
	var count int
	require.NoError(t, c.iam.QueryRowContext(t.Context(), `SELECT count(*) FROM audit_events
		WHERE event_type = 'access_denied' AND action = $1 AND reason_code = 'forbidden'
		  AND actor_id = (SELECT id::text FROM iam_users WHERE username = $2)`,
		contract.PackagesWrite, username).Scan(&count))
	return count
}

// TestOnlyFullScopeAdministratorImports (06.20 mục 15, ca 24): SOC Analyst, Read-only và
// Administrator chỉ được cấp vài nhóm gọi thẳng từng tuyến nhập gói đều bị từ chối, mỗi lần
// một bản ghi kiểm toán, và lượt đang chạy của người khác không đổi. Thiếu CSRF cũng bị chặn.
func TestOnlyFullScopeAdministratorImports(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.signingKey(t, "agent/k1.pem")
	c := startConsole(t, l.serve(t, serving{}))
	admin := c.login(t, "primary", "permanent-password")
	limited := c.createUser(t, admin, "mot-nhom", auth.RoleAdministrator)
	_, err := c.iam.ExecContext(t.Context(), `INSERT INTO iam_user_group_scope (user_id, group_id)
		SELECT id, gen_random_uuid() FROM iam_users WHERE username = 'mot-nhom'`)
	require.NoError(t, err)
	active := c.begin(t, admin, 5<<20)
	routes := []struct {
		method, path, contentType, body string // Yêu cầu gọi thẳng API.
	}{
		{http.MethodPost, "/package-uploads", "application/json", `{"file_name":"a","size_bytes":1}`},
		{http.MethodPut, "/package-uploads/" + active.ID + "/content?offset=0", "application/octet-stream", "x"},
		{http.MethodGet, "/package-uploads/" + active.ID, "", ""},
		{http.MethodPost, "/package-uploads/" + active.ID + "/cancel", "", ""},
	}
	refuseAll := func(t *testing.T, who account) {
		t.Helper()
		for _, route := range routes {
			c.send(t, who, route.method, route.path, route.contentType, bytes.NewReader([]byte(route.body))).requireCode(t, http.StatusForbidden, auth.Forbidden)
		}
	}
	for username, role := range map[string]string{"phan-tich": auth.RoleSOCAnalyst, "chi-xem": auth.RoleReadOnly} {
		refuseAll(t, c.createUser(t, admin, username, role))
		require.Equal(t, len(routes), c.denials(t, username), "Identity & Access ghi mỗi lần thiếu quyền")
	}
	refuseAll(t, limited)
	require.Zero(t, c.denials(t, "mot-nhom"), "đủ quyền, chỉ thiếu phạm vi: Update Service ghi")
	refused := append(l.audit(t, "package.import"), l.audit(t, "package.upload_cancel")...)
	require.Len(t, refused, len(routes))
	for _, row := range refused {
		require.Equal(t, []string{"failure", auth.Forbidden, "user"}, []string{row.Outcome, row.Reason, row.ActorType})
	}
	// Vẫn đọc được kho, nhưng không thấy lượt của ai.
	page := c.call(t, limited, http.MethodGet, "/packages", "")
	require.Equal(t, http.StatusOK, page.status)
	require.Contains(t, page.body, `"uploads":[]`)
	require.Contains(t, c.call(t, admin, http.MethodGet, "/packages", "").body, active.ID)

	forged := admin
	forged.csrf = "sai"
	c.part(t, forged, active.ID, 0, []byte("x")).requireCode(t, http.StatusForbidden, auth.CSRFInvalid)
	still := c.call(t, admin, http.MethodGet, "/package-uploads/"+active.ID, "").upload(t, http.StatusOK)
	require.Equal(t, restUpload{ID: active.ID, State: "receiving"}, still)
}

// TestPackageUploadLimitsOverHTTP (06.20 mục 15, ca 24a): phần sai cỡ 400, phần quá 4 MiB
// 413, hai phần cùng lúc 429, lượt quá cỡ 413. Không lần nào làm hỏng lượt đang gửi.
func TestPackageUploadLimitsOverHTTP(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	c := startConsole(t, l.serve(t, serving{}))
	admin := c.login(t, "primary", "permanent-password")
	file := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", noise(1, 9<<20)}).sign(t, key)

	tooBig := fmt.Sprintf(`{"file_name":"a","size_bytes":%d}`, contract.MaxUploadBytes+1)
	c.call(t, admin, http.MethodPost, "/package-uploads", tooBig).requireCode(t, http.StatusRequestEntityTooLarge, string(packagecontract.ReasonTooLarge))
	id := c.begin(t, admin, len(file)).ID
	c.call(t, admin, http.MethodPost, "/package-uploads", `{"file_name":"a","size_bytes":1}`).requireCode(t, http.StatusConflict, contract.ReasonUploadActive)
	c.part(t, admin, id, 0, file[:partBytes-1]).requireCode(t, http.StatusBadRequest, contract.ReasonPartSize)
	c.part(t, admin, id, 0, file[:partBytes+1]).requireCode(t, http.StatusRequestEntityTooLarge, string(packagecontract.ReasonTooLarge))
	c.part(t, admin, uuid.NewString(), 0, file[:partBytes]).requireCode(t, http.StatusNotFound, auth.NotFound)
	c.part(t, admin, "khong-phai-uuid", 0, file[:partBytes]).requireCode(t, http.StatusNotFound, auth.NotFound)

	// Phần đầu dừng giữa thân nên còn giữ chỗ; phần thứ hai bị trả lời ngay.
	reading, body := io.Pipe()
	first := make(chan reply, 1)
	go func() {
		first <- c.send(t, admin, http.MethodPut, "/package-uploads/"+id+"/content?offset=0", "application/octet-stream", reading)
	}()
	_, err := body.Write(file[:1])
	require.NoError(t, err)
	require.True(t, l.eventually(t, func() bool { return c.part(t, admin, id, 0, nil).status == http.StatusTooManyRequests }), "phần thứ hai phải nhận 429")
	c.part(t, admin, id, 0, file[:10]).requireCode(t, http.StatusTooManyRequests, contract.ReasonUploadBusy)
	_, err = body.Write(file[1:partBytes])
	require.NoError(t, err)
	require.NoError(t, body.Close())
	got := (<-first).upload(t, http.StatusOK)
	require.Equal(t, restUpload{ID: id, State: "receiving", ReceivedBytes: partBytes, Version: "1.0.0"}, got)

	skipped := c.part(t, admin, id, 2*partBytes, file[2*partBytes:])
	skipped.requireCode(t, http.StatusConflict, contract.ReasonUploadOffset)
	require.Contains(t, skipped.body, fmt.Sprintf(`"received_bytes":%d`, partBytes))
	for offset := partBytes; offset < len(file); offset += partBytes {
		c.part(t, admin, id, offset, file[offset:min(offset+partBytes, len(file))]).upload(t, http.StatusOK)
	}
	c.settled(t, l, admin, id, "done")
}

// settled chờ server kiểm xong lượt id rồi đòi tình trạng want.
func (c console) settled(t *testing.T, l *lab, who account, id, want string) {
	t.Helper()
	var last restUpload
	require.True(t, l.eventually(t, func() bool {
		last = c.call(t, who, http.MethodGet, "/package-uploads/"+id, "").upload(t, http.StatusOK)
		return last.State != "verifying"
	}))
	require.Equal(t, want, last.State, last.ErrorCode)
}

// TestUploadSurvivesALostSession (06.20 mục 15, ca 24a): phiên hết giữa chừng thì phần kế
// tiếp nhận 401; đăng nhập lại rồi gửi tiếp từ chỗ server đã nhận.
func TestUploadSurvivesALostSession(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	c := startConsole(t, l.serve(t, serving{}))
	admin := c.login(t, "primary", "permanent-password")
	file := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", noise(1, 6<<20)}).sign(t, key)
	id := c.begin(t, admin, len(file)).ID
	c.part(t, admin, id, 0, file[:partBytes]).upload(t, http.StatusOK)
	require.Equal(t, http.StatusNoContent, c.call(t, admin, http.MethodPost, "/auth/logout", "").status)
	c.part(t, admin, id, partBytes, file[partBytes:]).requireCode(t, http.StatusUnauthorized, auth.SessionInvalid)

	again := c.login(t, "primary", "permanent-password")
	at := c.call(t, again, http.MethodGet, "/package-uploads/"+id, "").upload(t, http.StatusOK).ReceivedBytes
	require.Equal(t, partBytes, at)
	c.part(t, again, id, at, file[at:]).upload(t, http.StatusOK)
	c.settled(t, l, again, id, "done")
	l.verify(t, "agent/1.0.0")
}

// TestUploadWaitsForIdentityAccess (06.20 mục 15, ca 24c): Identity & Access dừng thì không yêu
// cầu nào qua được, kể cả của phiên đang tốt, nhưng lượt dở còn nguyên và gửi tiếp được khi nó
// chạy lại.
func TestUploadWaitsForIdentityAccess(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	file := newDraft(t, packagecontract.KindAgent, "1.0.0", twoParts()...).sign(t, l.signingKey(t, "agent/k1.pem"))
	c := startConsole(t, l.serve(t, serving{}))
	admin := c.login(t, "primary", "permanent-password")
	id := c.begin(t, admin, len(file)).ID
	c.part(t, admin, id, 0, file[:partBytes]).upload(t, http.StatusOK)
	kept := l.tree(t)

	c.stopIAM()
	c.part(t, admin, id, partBytes, file[partBytes:]).requireCode(t, http.StatusServiceUnavailable, auth.Unavailable)
	require.Equal(t, kept, l.tree(t), "chưa kiểm được quyền thì không được ghi gì")
	c.runIAM()
	// gRPC chờ một nhịp rồi mới nối lại, nên những lần gửi đầu có thể vẫn bị từ chối.
	require.True(t, l.eventually(t, func() bool { return c.part(t, admin, id, partBytes, file[partBytes:]).status == http.StatusOK }))
	c.settled(t, l, admin, id, "done")
}

// remove bấm nút Xoá gói id trên Console: một yêu cầu DELETE không có thân.
func (c console) remove(t *testing.T, who account, id string) reply {
	t.Helper()
	return c.call(t, who, http.MethodDelete, "/packages/"+id, "")
}

// TestPackageRemovalOverHTTP (06.20 mục 15, ca 24 phần xoá) đi hết đường của nút Xoá: HTTPS → quyền ở
// Identity & Access → Update Service → Agent Management. Hai vai trò kia, Administrator chỉ được cấp vài
// nhóm và yêu cầu thiếu CSRF đều bị từ chối, và kho không đổi. Rồi mỗi kết quả một mã HTTP: đang dùng 409, Agent
// Management dừng 202, xoá xong 204, không còn 404, gói luật 409.
func TestPackageRemovalOverHTTP(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newCatalogHost(t)
	_, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
	rules := newDraft(t, packagecontract.KindRules, "3.0.0", part{packagecontract.RulesFileName, []byte("luật")}).sign(t, l.signingKey(t, "rules/k3.pem"))
	service := l.start(t, serving{catalog: host.client(t)})
	i := newImporter(service.client)
	id, ruleID := i.store(t, file).GetPackageId(), i.store(t, rules).GetPackageId()
	l.requireCatalog(t, host, "agent/1.0.0")
	kept := l.tree(t)
	c := startConsole(t, service.client)
	admin := c.login(t, "primary", "permanent-password")

	for username, role := range map[string]string{"phan-tich": auth.RoleSOCAnalyst, "chi-xem": auth.RoleReadOnly} {
		c.remove(t, c.createUser(t, admin, username, role), id).requireCode(t, http.StatusForbidden, auth.Forbidden)
		require.Equal(t, 1, c.denials(t, username), "Identity & Access ghi lần thiếu quyền")
	}
	require.Empty(t, l.audit(t, "package.remove"), "hai lần đó không tới Update Service")
	limited := c.createUser(t, admin, "mot-nhom", auth.RoleAdministrator)
	_, err := c.iam.ExecContext(t.Context(), `INSERT INTO iam_user_group_scope (user_id, group_id)
		SELECT id, gen_random_uuid() FROM iam_users WHERE username = 'mot-nhom'`)
	require.NoError(t, err)
	c.remove(t, limited, id).requireCode(t, http.StatusForbidden, auth.Forbidden)
	forged := admin
	forged.csrf = "sai"
	c.remove(t, forged, id).requireCode(t, http.StatusForbidden, auth.CSRFInvalid)
	c.remove(t, account{}, id).requireCode(t, http.StatusUnauthorized, auth.SessionInvalid)
	l.heldByEngine(t, ruleID)
	c.remove(t, admin, ruleID).requireCode(t, http.StatusConflict, contract.ReasonRemoveUnsupported)
	host.use(packagecontract.KindAgent, "1.0.0", false, target)
	c.remove(t, admin, id).requireCode(t, http.StatusConflict, contract.ReasonPackageInUse)
	require.Contains(t, c.call(t, admin, http.MethodGet, "/packages", "").body, `"remove_error":"`+contract.ReasonPackageInUse+`"`)
	// Câu trả lời cho người bấm Xoá tới trước phần còn lại của lượt báo, là phần ghi gói đang dùng vào việc gì.
	require.True(t, l.eventually(t, func() bool {
		return strings.Contains(c.call(t, admin, http.MethodGet, "/packages", "").body, `"uses":["target"]`)
	}))
	require.Equal(t, kept, l.tree(t), "mọi lần từ chối ở trên không đụng vào kho")

	host.use(packagecontract.KindAgent, "1.0.0", false)
	host.stop()
	waiting := c.remove(t, admin, id)
	require.Equal(t, http.StatusAccepted, waiting.status, waiting.body)
	require.JSONEq(t, `{"state":"removing"}`, waiting.body)
	require.Contains(t, c.call(t, admin, http.MethodGet, "/packages", "").body, `"state":"removing"`)
	host.start(t)
	// Bấm lại khi đang xoá là chờ tiếp. gRPC có thể còn đang chờ để nối lại, nên lần bấm đầu vẫn có thể là 202;
	// vòng báo chạy song song có thể xoá xong trước cả lần bấm, khi đó là 404.
	require.True(t, l.eventually(t, func() bool {
		return c.remove(t, admin, id).status != http.StatusAccepted
	}))
	c.remove(t, admin, id).requireCode(t, http.StatusNotFound, "NOT_FOUND")
	// Lượt nhập đã mang gói đó vào thì vẫn nhớ nó ở package_id; chỉ danh sách gói không còn dòng nào.
	require.NotContains(t, c.call(t, admin, http.MethodGet, "/packages", "").body, `"id":"`+id+`"`)
	require.NotContains(t, fmt.Sprint(l.tree(t)), "agent/1.0.0")
	require.False(t, host.has(t, "agent/1.0.0"))

	// Mọi thứ đang chạy thì một lần bấm là xong.
	again := i.store(t, file).GetPackageId()
	done := c.remove(t, admin, again)
	require.Equal(t, http.StatusNoContent, done.status, done.body)
	require.Empty(t, done.body)
}
