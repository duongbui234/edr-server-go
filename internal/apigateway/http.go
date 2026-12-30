// Package apigateway phục vụ Web Console cùng các tuyến HTTPS quản trị.
package apigateway

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

type gateway struct {
	alerts alertsv1.AlertManagementServiceClient // Cảnh báo qua mTLS, vắng khi chưa cấu hình.
	rules  dev1.DetectionEngineServiceClient     // Luật phát hiện qua mTLS, vắng khi chưa cấu hình.
	events es.EventSearchServiceClient           // Kho sự kiện nội bộ, vắng khi chưa cấu hình.
	auth   iam.IdentityAccessServiceClient
	admin  am.AgentAdministrationServiceClient // RPC quản trị qua mTLS đến Agent Management.
	// integrations là Integration Service (kết nối ra ngoài), vắng khi chưa cấu hình.
	integrations integrationv1.IntegrationServiceClient
	// emailAdmin là phần máy chủ email của cùng dịch vụ đó, vắng khi chưa cấu hình.
	emailAdmin integrationv1.EmailAdminServiceClient
	// iocSources là phần nguồn IoC của cùng dịch vụ đó, vắng khi chưa cấu hình.
	iocSources integrationv1.IocSourceServiceClient
	// rulePackages là phần gói luật của Detection engine, vắng khi chưa cấu hình.
	rulePackages dev1.RulePackageAdminServiceClient
	// packages là Update Service (kho gói cập nhật), vắng khi chưa cấu hình.
	packages updatev1.PackageAdminServiceClient
	// commands là đường lệnh của Agent Management, vắng khi chưa gắn.
	commands am.AgentCommandServiceClient
	// policies là đường cây nhóm và policy của Agent Management, vắng khi chưa gắn.
	policies am.AgentPolicyServiceClient
	// upgrades là đường phiên bản Agent của Agent Management (06.21 mục 12.3), vắng khi chưa gắn.
	upgrades am.AgentUpgradeServiceClient
	// contents là đường phát hành bộ nhận diện mã độc của Agent Management (06.20 mục 25.3), vắng khi chưa gắn.
	contents am.AgentContentServiceClient
	// quarantine là đường tệp cách ly và ngoại lệ tệp của Agent Management, vắng khi chưa gắn.
	quarantine am.AgentQuarantineServiceClient
	// lifecycle là đường huỷ đăng ký, mã gỡ và cấp lại bí mật của Agent Management, vắng khi chưa gắn.
	lifecycle am.AgentLifecycleServiceClient
	origin    string
	mux       *http.ServeMux

	// Ngân sách đăng nhập theo giây (admitLogin). now là đồng hồ, tiêm qua
	// WithClock để test không phụ thuộc giờ thật.
	now         func() time.Time
	loginMu     sync.Mutex
	loginSecond int64          // Giây Unix của ngân sách đang tính.
	logins      int            // Lượt đã nhận trong giây đó, mọi IP.
	loginsByIP  map[string]int // Lượt đã nhận trong giây đó theo từng IP.

	// exportSlots giữ chỗ chạy của lượt xuất kiểm toán (maxParallelExports);
	// gửi vào là lấy một chỗ, nhận ra là trả.
	exportSlots chan struct{}

	// emailRules là quy tắc email trên cùng kết nối Alert Management, vắng khi chưa cấu hình.
	emailRules alertsv1.EmailRuleServiceClient

	// stixUpload bật khi một yêu cầu đang giữ thân tệp STIX (tối đa 16 MiB); lượt khác nhận 429.
	stixUpload atomic.Bool

	// packagePart bật khi một yêu cầu đang giữ một phần của gói cập nhật (tối đa 4 MiB); phần khác nhận 429.
	packagePart atomic.Bool
}

const (
	// loginsPerSecond là ngân sách chung của một bản Gateway: mỗi lượt đăng
	// nhập tốn một phép Argon2id (19 MiB RAM) ở Identity & Access, nên giới
	// hạn này giữ số phép băm trong khả năng của máy (06.23 mục 1.1).
	loginsPerSecond = 16
	// loginsPerIPPerSecond là trần của một IP trong ngân sách chung, trừ
	// trước ngân sách chung: một IP gửi rác chỉ dùng được một nửa, nửa còn lại
	// để Administrator ở IP khác vẫn đăng nhập được.
	loginsPerIPPerSecond = loginsPerSecond / 2
)

// Option chỉnh một thiết lập tuỳ chọn của NewHandler.
type Option func(*gateway)

// WithClock thay đồng hồ của Gateway bằng now: ngân sách đăng nhập và việc gọi
// một sự kiện là đã quá hạn lưu. Dùng trong test; khi chạy thật dùng time.Now.
func WithClock(now func() time.Time) Option {
	return func(g *gateway) { g.now = now }
}

type protectedHandler func(http.ResponseWriter, *http.Request, *iam.SessionRequest, *iam.CheckedIdentity)

// NewHandler mở dist đã đóng gói và đăng ký các tuyến 06.23. auth là client
// mTLS của IAM; admin là client mTLS của Agent Management. origin là địa chỉ HTTPS Web Console được phép gửi thao tác ghi.
// opts là các thiết lập tuỳ chọn (WithClock); không truyền thì dùng mặc định.
// Trả lỗi cấu hình nếu origin hay tệp đầu vào của console không hợp lệ.
func NewHandler(auth iam.IdentityAccessServiceClient, admin am.AgentAdministrationServiceClient, origin, dist string, opts ...Option) (http.Handler, error) {
	if err := validateOrigin(origin); err != nil {
		return nil, err
	}
	index := filepath.Join(dist, "index.html")
	info, err := os.Stat(index)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("thiếu index.html trong bản build Web Console")
	}
	g := &gateway{auth: auth, admin: admin, origin: origin, mux: http.NewServeMux(), now: time.Now,
		exportSlots: make(chan struct{}, maxParallelExports)}
	for _, opt := range opts {
		opt(g)
	}
	// Bảng tuyến của cổng 443 (06.23 mục 1.1). Mỗi tuyến gắn hành động mà
	// Identity & Access phải trả về cho đúng mẫu đó; lệch thì Gateway dừng.
	g.mux.HandleFunc("POST "+contract.LoginPath, g.login)
	g.protected("GET", contract.SessionPath, contract.SessionReadAction, g.getSession)
	g.protected("POST", contract.ActivityPath, contract.SessionActivityAction, g.recordActivity)
	g.protected("POST", contract.LogoutPath, contract.SessionLogoutAction, g.logout)
	g.protected("POST", contract.ChangeOwnPasswordPath, contract.ChangePasswordAction, g.changeOwnPassword)
	g.protected("GET", contract.UsersPath, contract.UsersReadAction, g.listUsers)
	g.protected("POST", contract.UsersPath, contract.UsersCreateAction, g.createUser)
	g.protected("PUT", contract.UserRolePath, contract.UserSetRoleAction, g.setUserRole)
	g.protected("POST", contract.UserLockPath, contract.UserLockAction, g.lockUser)
	g.protected("POST", contract.UserUnlockPath, contract.UserUnlockAction, g.unlockUser)
	g.protected("POST", contract.UserResetPath, contract.UserResetAction, g.resetUserPassword)
	g.protected("POST", contract.UserRevokePath, contract.UserRevokeAction, g.revokeUserSessions)
	g.protected("DELETE", contract.UserPath, contract.UserDeleteAction, g.deleteUser)
	g.protected("GET", contract.SecurityPolicyPath, contract.SecurityPolicyReadAction, g.getSecurityPolicy)
	g.protected("PUT", contract.SecurityPolicyPath, contract.SecurityPolicyWriteAction, g.updateSecurityPolicy)

	g.registerAgentAdministration()
	g.registerCommands()
	g.registerPolicies()
	g.registerQuarantine()
	g.registerLifecycle()
	g.registerEventSearch()
	g.registerAlerts()
	g.registerRules()
	g.registerIoc()
	g.registerAudit()
	g.registerIntegrations()
	g.registerEmailRules()
	g.registerEmailIntegration()
	g.registerIocSources()
	g.registerEmailHistory()
	g.registerPackages()
	g.registerContentRollout()
	g.registerRulePackages()

	apiNotFound := func(w http.ResponseWriter, r *http.Request) {
		writeError(w, requestID(r), http.StatusNotFound, "NOT_FOUND", "Không tìm thấy đường dẫn.")
	}
	g.mux.HandleFunc("/api", apiNotFound)
	g.mux.HandleFunc("/api/", apiNotFound)
	files := http.FileServer(http.Dir(dist))
	g.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		// Đường dẫn ứng dụng React có thể mở trực tiếp khi reload.
		// Tài nguyên có phần mở rộng vẫn dùng 404 của máy chủ tĩnh khi thiếu.
		if path.Ext(r.URL.Path) == "" {
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, index)
			return
		}
		files.ServeHTTP(w, r)
	})
	return g, nil
}

// validateOrigin kiểm cấu hình công khai là một origin HTTPS, cùng định dạng
// Origin do trình duyệt gửi. Không nhận đường dẫn, userinfo hoặc query.
func validateOrigin(origin string) error {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" ||
		u.User != nil || origin != "https://"+u.Host {
		return errors.New("origin Web Console phải là địa chỉ HTTPS không kèm đường dẫn")
	}
	return nil
}

// ServeHTTP kiểm đường dẫn trước khi mux có thể chuyển hướng hoặc làm sạch.
// Gateway chỉ dựng RPC từ trường đã kiểm, IP của kết nối và tuyến server.
func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.EscapedPath() != r.URL.Path || strings.ContainsRune(r.URL.Path, '\\') ||
		path.Clean(r.URL.Path) != r.URL.Path || !strings.HasPrefix(r.URL.Path, "/") {
		writeError(w, uuid.NewString(), http.StatusBadRequest, contract.InvalidRequest, "Đường dẫn không hợp lệ.")
		return
	}
	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Cache-Control", "no-store")
		id := uuid.NewString()
		// Chỉ tạo metadata mới từ ID server, không chuyển header HTTP vào gRPC.
		ctx := metadata.NewOutgoingContext(r.Context(), metadata.Pairs(contract.RequestIDMetadata, id))
		r = r.WithContext(ctx)
		for name := range r.Header {
			key := strings.ToLower(name)
			if key == "forwarded" || key == "x-real-ip" || key == "authorization" ||
				strings.HasPrefix(key, "x-forwarded-") || strings.HasPrefix(key, "x-user-") ||
				strings.HasPrefix(key, "x-edr-") {
				delete(r.Header, name)
			}
		}
	}
	g.mux.ServeHTTP(w, r)
}

// requestID lấy UUID Gateway đã cấp từ metadata gửi IAM và dùng lại trong JSON lỗi.
func requestID(r *http.Request) string {
	md, _ := metadata.FromOutgoingContext(r.Context())
	ids := md.Get(contract.RequestIDMetadata)
	if len(ids) == 1 {
		return ids[0]
	}
	return uuid.NewString()
}

// remoteIP dùng đầu TCP mà net/http đã quan sát. Trả chuỗi rỗng khi thiếu IP.
func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return ""
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || ip.Zone() != "" {
		return ""
	}
	return ip.Unmap().String()
}

// singleHeader chỉ dùng header có đúng một giá trị. Header lặp bị coi như thiếu.
func singleHeader(r *http.Request, name string) string {
	values := r.Header.Values(name)
	if len(values) == 1 {
		return values[0]
	}
	return ""
}

// decodeSecret bỏ mã hoá base64url chuẩn của mã phiên hoặc CSRF, nil khi sai.
func decodeSecret(text string) []byte {
	b64 := base64.RawURLEncoding.Strict()
	if len(text) != b64.EncodedLen(contract.SecretSize) {
		return nil
	}
	value, err := b64.DecodeString(text)
	if err != nil {
		return nil
	}
	return value
}

// protected đăng ký cùng một phương thức/mẫu cho Check và handler đích.
// action là hành động Identity & Access phải trả cho tuyến này. Check thất
// bại, sai hành động hoặc thiếu danh tính thì dừng tại Gateway, không gọi handler.
func (g *gateway) protected(method, template, action string, handler protectedHandler) {
	g.mux.HandleFunc(method+" "+template, func(w http.ResponseWriter, r *http.Request) {
		// ServeMux cũng có thể dùng mẫu GET cho HEAD; hợp đồng chỉ cấp GET.
		if r.Method != method {
			writeError(w, requestID(r), http.StatusNotFound, "NOT_FOUND", "Không tìm thấy đường dẫn.")
			return
		}
		session := &iam.SessionRequest{
			Ip: remoteIP(r), Method: method, RouteTemplate: template, RequestId: requestID(r),
			Origin: singleHeader(r, "Origin"), CsrfToken: decodeSecret(singleHeader(r, contract.CSRFHeader)),
		}
		if cookies := r.CookiesNamed(contract.SessionCookie); len(cookies) == 1 {
			session.SessionToken = decodeSecret(cookies[0].Value)
		}
		res, err := g.auth.Check(r.Context(), &iam.CheckRequest{Session: session})
		if err != nil {
			// Trạng thái gRPC kể cả PermissionDenied tại mTLS không phải quyết định phiên.
			writeAuthError(w, session.RequestId, contract.Unavailable)
			return
		}
		switch res.GetDecision() {
		case iam.CheckDecision_CHECK_DECISION_ALLOWED:
			identity := res.GetIdentity()
			if identity.GetIp() != session.GetIp() || !validGroupScope(identity) || identity.GetAction() != action ||
				uuid.Validate(identity.GetUserId()) != nil || !validRole(identity.GetRole()) {
				writeAuthError(w, session.RequestId, contract.Unavailable)
				return
			}
			handler(w, r, session, identity)
		case iam.CheckDecision_CHECK_DECISION_SESSION_INVALID:
			writeAuthError(w, session.RequestId, contract.SessionInvalid)
		case iam.CheckDecision_CHECK_DECISION_FORBIDDEN:
			writeAuthError(w, session.RequestId, contract.Forbidden)
		case iam.CheckDecision_CHECK_DECISION_CSRF_INVALID:
			writeAuthError(w, session.RequestId, contract.CSRFInvalid)
		case iam.CheckDecision_CHECK_DECISION_PASSWORD_CHANGE_REQUIRED:
			writeAuthError(w, session.RequestId, contract.PasswordChange)
		default:
			writeAuthError(w, session.RequestId, contract.Unavailable)
		}
	})
}

// validGroupScope kiểm biểu diễn phạm vi do IAM cấp, gồm phạm vi rỗng.
func validGroupScope(identity *iam.CheckedIdentity) bool {
	if identity.GetAllGroups() && len(identity.GetGroupIds()) != 0 {
		return false
	}
	for _, id := range identity.GetGroupIds() {
		group, err := uuid.Parse(id)
		if err != nil || group == uuid.Nil {
			return false
		}
	}
	return true
}

// login nhận JSON và Origin qua HTTPS rồi gửi tên, mật khẩu và IP cho IAM.
// Chỉ đặt cookie khi IAM trả phiên đã commit và phản hồi đúng hợp đồng.
func (g *gateway) login(w http.ResponseWriter, r *http.Request) {
	id := requestID(r)
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	ip := remoteIP(r)
	if singleHeader(r, "Origin") != g.origin || contentType != "application/json" || ip == "" {
		writeAuthError(w, id, contract.InvalidRequest)
		return
	}
	var in map[string]string
	if !readJSON(w, r, &in) || len(in) != 2 ||
		!validText(in["username"], contract.MaxUsernameLength) || !validText(in["password"], contract.MaxPasswordLength) {
		writeAuthError(w, id, contract.InvalidRequest)
		return
	}
	if !g.admitLogin(ip) {
		writeAuthError(w, id, contract.Unavailable)
		return
	}
	out, err := g.auth.Login(r.Context(), &iam.LoginRequest{
		Username: in["username"], Password: in["password"], Ip: ip, RequestId: id,
	})
	if err != nil {
		writeRPCError(w, id, err)
		return
	}
	if len(out.GetSessionToken()) != contract.SecretSize || !validSession(out.GetSession()) {
		writeAuthError(w, id, contract.Unavailable)
		return
	}
	setSessionCookie(w, base64.RawURLEncoding.EncodeToString(out.GetSessionToken()), 0)
	writeSession(w, out.Session)
}

// admitLogin quyết định một lượt đăng nhập từ ip (IP Gateway thấy trên kết
// nối) có được gửi sang Identity & Access để băm mật khẩu hay không, theo
// ngân sách của giây hiện tại. Trừ trần theo IP trước rồi mới tới ngân sách
// chung; lượt bị trần IP chặn không tốn ngân sách chung. Trả false khi một
// trong hai đã hết; bên gọi trả 503 tạm thời.
func (g *gateway) admitLogin(ip string) bool {
	second := g.now().Unix()
	g.loginMu.Lock()
	defer g.loginMu.Unlock()
	if g.loginSecond != second || g.loginsByIP == nil {
		// Sang giây mới: làm mới cả hai ngân sách. Map chỉ chứa IP được nhận
		// trong giây này nên không vượt loginsPerSecond mục.
		g.loginSecond = second
		g.logins = 0
		g.loginsByIP = make(map[string]int)
	}
	if g.loginsByIP[ip] >= loginsPerIPPerSecond || g.logins >= loginsPerSecond {
		return false
	}
	g.loginsByIP[ip]++
	g.logins++
	return true
}

// maxBody là trần thân của mọi tuyến không đặt trần riêng. 8 KiB đủ cho 384 ký tự Unicode kể cả khi dùng escape
// surrogate pair.
const maxBody = 8 << 10

// readJSON đọc đúng một giá trị JSON UTF-8 từ thân đã giới hạn kích thước.
// Giá trị trả về false gồm lỗi đọc, mã hoá, cú pháp hoặc JSON thừa.
func readJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	return readJSONWithin(w, r, out, maxBody)
}

// readJSONWithin như readJSON nhưng thân tối đa limit byte, cho tuyến có thân lớn
// hơn mức chung.
func readJSONWithin(w http.ResponseWriter, r *http.Request, out any, limit int64) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	return err == nil && utf8.Valid(data) && decodeStrict(data, out)
}

// decodeStrict giải mã data vào out. Trả false khi có trường lạ, sai cú pháp, hoặc còn gì đứng sau giá trị đầu.
func decodeStrict(data []byte, out any) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(out) == nil && errors.Is(dec.Decode(new(json.RawMessage)), io.EOF)
}

// validText kiểm số code point theo OpenAPI và từ chối NUL không lưu được ở PostgreSQL.
func validText(s string, maxLength int) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= maxLength && !strings.ContainsRune(s, 0)
}

// getSession khôi phục dữ liệu phiên/CSRF cùng origin; IAM kiểm lại trước khi trả.
func (g *gateway) getSession(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	out, err := g.auth.GetSession(r.Context(), &iam.GetSessionRequest{Session: in})
	if err != nil {
		writeRPCError(w, in.RequestId, err)
		return
	}
	if !validSession(out.GetSession()) {
		writeAuthError(w, in.RequestId, contract.Unavailable)
		return
	}
	writeSession(w, out.Session)
}

// recordActivity yêu cầu IAM gia hạn idle theo giờ server và kiểm lại phiên trong giao dịch.
func (g *gateway) recordActivity(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	_, err := g.auth.RecordActivity(r.Context(), &iam.RecordActivityRequest{Session: in})
	if err != nil {
		writeRPCError(w, in.RequestId, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// logout kết thúc đúng phiên và xoá cookie sau khi IAM đã commit.
func (g *gateway) logout(w http.ResponseWriter, r *http.Request, in *iam.SessionRequest, _ *iam.CheckedIdentity) {
	_, err := g.auth.Logout(r.Context(), &iam.LogoutRequest{Session: in})
	if err != nil {
		writeRPCError(w, in.RequestId, err)
		return
	}
	setSessionCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// validRole đối chiếu ba vai trò cố định với enum của OpenAPI.
func validRole(role string) bool {
	return role == contract.RoleAdministrator || role == contract.RoleSOCAnalyst || role == contract.RoleReadOnly
}

// validSession kiểm IAM đã gửi đủ trường phản hồi và các mốc hợp lệ.
func validSession(s *iam.Session) bool {
	return uuid.Validate(s.GetUserId()) == nil && validRole(s.GetRole()) && len(s.GetCsrfToken()) == contract.SecretSize &&
		s.GetIdleExpiresAt().IsValid() && s.GetAbsoluteExpiresAt().IsValid()
}

// writeSession kết xuất đúng các trường OpenAPI, không gồm mã phiên hay IP.
func writeSession(w http.ResponseWriter, s *iam.Session) {
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id": s.UserId, "role": s.Role, "password_change_required": s.PasswordChangeRequired,
		"username":        s.Username, // Rỗng khi Identity & Access còn là bản cũ; Console khi đó ẩn nút "Của tôi".
		"csrf_token":      base64.RawURLEncoding.EncodeToString(s.CsrfToken),
		"idle_expires_at": s.IdleExpiresAt.AsTime(), "absolute_expires_at": s.AbsoluteExpiresAt.AsTime(),
	})
}

// setSessionCookie đặt cookie host-only; maxAge=-1 gửi Max-Age=0 để xoá.
func setSessionCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: contract.SessionCookie, Value: value, Path: "/", HttpOnly: true,
		Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: maxAge,
	})
}

// rpcOutcomes là các cặp (mã gRPC, reason) IAM được phép trả như quyết
// định nghiệp vụ. Cặp khác, lỗi mTLS hay lỗi truyền tải đều thành 503.
var rpcOutcomes = map[codes.Code][]string{
	codes.InvalidArgument:    {contract.InvalidRequest, contract.ValidationFailed},
	codes.Unauthenticated:    {contract.LoginDenied, contract.SessionInvalid},
	codes.PermissionDenied:   {contract.Forbidden, contract.CSRFInvalid, contract.PasswordChange},
	codes.NotFound:           {contract.NotFound},
	codes.AlreadyExists:      {contract.NameAlreadyExists},
	codes.FailedPrecondition: {contract.LastAdministrator, contract.CallerIPExcluded, contract.ExportTooLarge},
	codes.Aborted:            {contract.PolicyVersionConflict},
}

// writeRPCError chỉ chuyển những quyết định nghiệp vụ đã đăng ký từ IAM.
// Lỗi 422 mang thêm "fields" từ BadRequest; thông báo gRPC hay SQL không đi ra.
func writeRPCError(w http.ResponseWriter, id string, err error) {
	reason := rpcerr.Reason(err)
	if !slices.Contains(rpcOutcomes[status.Code(err)], reason) {
		writeAuthError(w, id, contract.Unavailable)
		return
	}
	if reason == contract.ValidationFailed {
		fields := map[string]string{}
		for _, detail := range status.Convert(err).Details() {
			if badRequest, ok := detail.(*errdetails.BadRequest); ok {
				for _, violation := range badRequest.GetFieldViolations() {
					fields[violation.GetField()] = violation.GetReason()
				}
			}
		}
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"code": reason, "message": "Dữ liệu không đáp ứng yêu cầu.", "request_id": id, "fields": fields,
		})
		return
	}
	writeAuthError(w, id, reason)
}

// writeAuthError ánh xạ mã máy đọc được sang HTTP và thông báo tiếng Việt an toàn.
func writeAuthError(w http.ResponseWriter, id, reason string) {
	switch reason {
	case contract.InvalidRequest:
		writeError(w, id, 400, reason, "Yêu cầu không hợp lệ.")
	case contract.LoginDenied:
		writeError(w, id, 401, reason, "Không thể đăng nhập với thông tin đã cung cấp.")
	case contract.SessionInvalid:
		setSessionCookie(w, "", -1)
		writeError(w, id, 401, reason, "Phiên không còn hiệu lực. Vui lòng đăng nhập lại.")
	case contract.PasswordChange:
		writeError(w, id, 403, reason, "Bạn cần đổi mật khẩu trước khi tiếp tục.")
	case contract.CSRFInvalid, contract.Forbidden:
		writeError(w, id, 403, reason, "Bạn không có quyền thực hiện yêu cầu này.")
	case contract.NotFound:
		writeError(w, id, 404, reason, "Không tìm thấy tài khoản.")
	case contract.LastAdministrator:
		writeError(w, id, 409, reason, "Hệ thống cần còn ít nhất một Administrator đang hoạt động.")
	case contract.NameAlreadyExists:
		writeError(w, id, 409, reason, "Tên tài khoản đã được sử dụng.")
	case contract.CallerIPExcluded:
		writeError(w, id, 409, reason, "Danh sách IP mới không còn chứa địa chỉ bạn đang dùng.")
	case contract.PolicyVersionConflict:
		writeError(w, id, 409, reason, "Cấu hình đã được người khác thay đổi. Hãy tải lại rồi thử lại.")
	case contract.ExportTooLarge:
		writeError(w, id, 422, reason, "Bộ lọc khớp quá nhiều bản ghi để xuất thành một tệp. Hãy thu hẹp khoảng thời gian hoặc bộ lọc.")
	default:
		writeError(w, id, 503, contract.Unavailable, "Hệ thống tạm thời không thể xử lý yêu cầu.")
	}
}

// writeError trả cấu trúc lỗi chung, không chuyển thông báo thô từ hệ thống.
func writeError(w http.ResponseWriter, id string, code int, reason, message string) {
	writeFieldError(w, id, code, reason, message, nil)
}

// writeFieldError như writeError, thêm "fields" khi lỗi chỉ rõ được phần nào sai.
//
// Tham số:
//   - id:      ID của yêu cầu, để người dùng báo lại và tra log.
//   - code:    mã HTTP.
//   - reason:  mã máy đọc được mà Console rẽ nhánh theo.
//   - message: thông báo tiếng Việt an toàn cho người dùng.
//   - fields:  ánh xạ phần sai (tên trường hay ID đối tượng) sang mã; nil thì không gửi.
func writeFieldError(w http.ResponseWriter, id string, code int, reason, message string, fields map[string]string) {
	w.Header().Set("Cache-Control", "no-store") // Phản hồi lỗi gắn với một phiên, không để proxy hay trình duyệt giữ lại.
	body := map[string]any{"code": reason, "message": message, "request_id": id}
	if fields != nil {
		body["fields"] = fields
	}
	writeJSON(w, code, body)
}

// writeJSON viết JSON sau khi đặt status; lỗi ghi chỉ có thể do kết nối đã đóng.
func writeJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}
