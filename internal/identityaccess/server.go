package identityaccess

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// maxParallelHashes giới hạn số phép Argon2id chạy cùng lúc. Mỗi phép dùng
// khoảng 19 MiB RAM; không giới hạn thì một loạt đăng nhập có thể làm cạn RAM.
const maxParallelHashes = 4

// AuthServer hiện thực IdentityAccessService cho API Gateway qua mTLS.
type AuthServer struct {
	iam.UnimplementedIdentityAccessServiceServer
	store     *Store           // Pool runtime và bộ ghi audit của tiến trình.
	origin    string           // Origin HTTPS của Web Console được phép gửi thao tác ghi.
	now       func() time.Time // Giờ server; test thay bằng đồng hồ điều khiển được.
	dummyHash string           // Hash giả cho tài khoản không tồn tại, để thời gian kiểm gần như nhau.
	hashSlots chan struct{}    // Semaphore cho Argon2id.
	// groupScopeFixture bật đọc bảng fixture iam_user_group_scope trong Check.
	// Chỉ lab nghiệm thu bật (EDR_IDENTITY_ACCESS_GROUP_SCOPE_FIXTURE); tắt thì
	// mọi tài khoản có toàn bộ nhóm như M1, dù bảng có dòng.
	groupScopeFixture bool
}

// Option chỉnh cấu hình của AuthServer khi dựng, ngoài store, origin và đồng hồ.
type Option func(*AuthServer)

// WithGroupScopeFixture cho Check đọc phạm vi nhóm từ bảng fixture
// iam_user_group_scope (06.23 việc mở 10). Chỉ dùng cho lab nghiệm thu: quyết
// định điều phối 20/12/2026 giữ fixture tắt mặc định trong sản phẩm.
func WithGroupScopeFixture() Option {
	return func(s *AuthServer) { s.groupScopeFixture = true }
}

// NewAuthServer tạo server với store runtime và origin Web Console từ cấu hình.
// opts là tuỳ chọn từ cấu hình triển khai (ví dụ WithGroupScopeFixture).
func NewAuthServer(store *Store, origin string, opts ...Option) *AuthServer {
	return NewAuthServerWithClock(store, origin, time.Now, opts...)
}

// NewAuthServerWithClock như NewAuthServer nhưng nhận đồng hồ now, để kiểm
// hạn phiên 30 phút và 12 giờ mà không phải chờ thật. opts như NewAuthServer.
func NewAuthServerWithClock(store *Store, origin string, now func() time.Time, opts ...Option) *AuthServer {
	// Hash của một mật khẩu ngẫu nhiên không ai biết; chỉ dùng để tốn cùng chi phí băm.
	dummy, err := HashPassword([]byte(rand.Text()))
	if err != nil {
		panic("không tạo được hash giả: " + err.Error()) // rand.Text luôn đủ 26 ký tự.
	}
	s := &AuthServer{
		store: store, origin: origin, now: now, dummyHash: dummy,
		hashSlots: make(chan struct{}, maxParallelHashes),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// clock trả giờ server ở UTC, cắt tới micro giây như PostgreSQL lưu.
func (s *AuthServer) clock() time.Time {
	return s.now().UTC().Truncate(time.Microsecond)
}

// verify chạy Argon2id trong giới hạn song song. Trả false khi sai mật khẩu;
// lỗi nếu ctx bị huỷ trước khi có chỗ băm.
func (s *AuthServer) verify(ctx context.Context, password []byte, hash string) (bool, error) {
	select {
	case s.hashSlots <- struct{}{}:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	defer func() { <-s.hashSlots }()
	if hash == "" {
		hash = s.dummyHash
	}
	return VerifyPassword(password, hash), nil
}

// policy là ảnh cấu hình bảo mật đọc trong giao dịch đã giữ khoá hàng chính sách.
type policy struct {
	version         int64
	rules           passwordRules
	maxAgeDays      int
	failedLimit     int
	lockSeconds     int
	maxSessions     int
	idleSeconds     int
	absoluteSeconds int
	cidrs           []string // Dạng chữ đã chuẩn hoá, theo thứ tự lưu.
}

// loadPolicy khoá hàng cấu hình bằng lock ("FOR SHARE" hoặc "FOR UPDATE") rồi
// đọc. FOR SHARE cho phép nhiều Check song song; FOR UPDATE tuần tự hoá thao
// tác có thể làm mất Administrator cuối cùng hoặc đổi cấu hình.
func loadPolicy(ctx context.Context, tx *sql.Tx, lock string) (policy, error) {
	var p policy
	var cidrs string
	// lock chỉ nhận hai hằng trong mã, không đến từ yêu cầu.
	err := tx.QueryRowContext(ctx, `
		SELECT version, min_password_length, password_history_count, require_uppercase,
		       require_lowercase, require_digit, require_special_character, max_password_age_days,
		       failed_login_limit, temporary_lock_seconds, max_concurrent_sessions,
		       idle_timeout_seconds, absolute_timeout_seconds,
		       array_to_string(allowed_admin_cidrs::text[], ',')
		FROM iam_security_policy WHERE singleton `+lock,
	).Scan(&p.version, &p.rules.minLength, &p.rules.history, &p.rules.uppercase, &p.rules.lowercase,
		&p.rules.digit, &p.rules.special, &p.maxAgeDays, &p.failedLimit, &p.lockSeconds, &p.maxSessions,
		&p.idleSeconds, &p.absoluteSeconds, &cidrs)
	p.cidrs = strings.Split(cidrs, ",")
	return p, err
}

// ipAllowed cho biết ip thuộc một CIDR trong p. ip đã chuẩn hoá IPv4.
func (p policy) ipAllowed(ip netip.Addr) bool {
	for _, text := range p.cidrs {
		if prefix, err := netip.ParsePrefix(text); err == nil && prefix.Contains(ip) {
			return true
		}
	}
	return false
}

// idleDeadline tính hạn không hoạt động từ mốc now, không vượt hạn tuyệt đối.
func (p policy) idleDeadline(now, absolute time.Time) time.Time {
	idle := now.Add(time.Duration(p.idleSeconds) * time.Second)
	if idle.After(absolute) {
		return absolute
	}
	return idle
}

// locks chọn chế độ khoá cho hàng cấu hình, hàng tài khoản người gọi và hàng
// phiên. Thứ tự lấy khoá luôn là cấu hình, tài khoản, phiên (06.23 mục 2.3).
type locks struct {
	policy  string // "FOR SHARE" hoặc "FOR UPDATE".
	user    string // "FOR SHARE" hoặc "FOR UPDATE".
	session string // "FOR SHARE" hoặc "FOR UPDATE".
}

var (
	// sessionReadLocks cho lần kiểm chỉ đọc: Check của tuyến GET và
	// GetSession. Khoá chia sẻ trên hàng phiên để các GET song song của cùng
	// một trang Console không xếp hàng chờ nhau commit (lượt sửa cuối Phase
	// 2 mục 11); thao tác ghi trên phiên (FOR UPDATE) vẫn chờ chúng và ngược
	// lại. Không ghi gì dưới các khoá này: phiên hết hạn được kết thúc ở giao
	// dịch riêng (expire) để không phải nâng khoá chia sẻ lên khoá ghi, việc
	// mà hai giao dịch cùng làm sẽ deadlock.
	sessionReadLocks = locks{policy: "FOR SHARE", user: "FOR SHARE", session: "FOR SHARE"}
	// readLocks cho Check của tuyến ghi và RPC chỉ sửa hàng phiên (dời hạn
	// idle, đăng xuất): khoá ghi hàng phiên trước khi đọc mốc hạn.
	readLocks = locks{policy: "FOR SHARE", user: "FOR SHARE", session: "FOR UPDATE"}
	// selfLocks cho RPC sửa tài khoản của chính người gọi (đổi mật khẩu).
	selfLocks = locks{policy: "FOR SHARE", user: "FOR UPDATE", session: "FOR UPDATE"}
	// adminLocks tuần tự hoá thao tác quản trị trên cùng hàng cấu hình.
	adminLocks = locks{policy: "FOR UPDATE", user: "FOR SHARE", session: "FOR UPDATE"}
)

// caller là người gọi đã qua kiểm phiên trong giao dịch hiện tại.
type caller struct {
	digest     []byte     // SHA-256 của mã phiên, khoá chính hàng phiên.
	userID     uuid.UUID  // Tài khoản của phiên.
	role       string     // Vai trò hiện hành, đọc lại ở mỗi lần kiểm.
	ip         netip.Addr // IP Gateway quan sát, đã khớp IP lúc đăng nhập.
	username   string     // Tên đăng nhập, để dịch vụ đích ghi lịch sử đọc được. Không dùng để cấp quyền.
	restricted bool       // Phiên chỉ được đổi mật khẩu.
	csrf       []byte     // Token CSRF của phiên, trả lại cho GetSession.
	idle       time.Time  // Hạn không hoạt động hiện tại.
	absolute   time.Time  // Hạn tuyệt đối, không bao giờ kéo dài.
	action     string     // Hành động suy ra từ tuyến.
	method     string     // Phương thức HTTP đã khớp.
	template   string     // Mẫu tuyến đã khớp.
	requestID  uuid.UUID  // ID yêu cầu do Gateway cấp.
	policy     policy     // Cấu hình đọc dưới khoá của giao dịch này.
}

// verdict là kết luận kiểm phiên khi không cho qua.
type verdict struct {
	decision iam.CheckDecision // Kết luận trả cho Gateway.
	expired  string            // idle_timeout/absolute_timeout nếu phiên vừa hết hạn.
}

// authorize kiểm req trong tx theo thứ tự cấu hình → tài khoản → phiên
// (06.23 mục 2.3): digest, IP, trạng thái, thế hệ xác thực, hai hạn, giới
// hạn phiên hạn chế, rồi quyền và CSRF. Trả caller khi được phép; verdict khi
// bị từ chối. Lỗi là lỗi hệ thống hoặc tuyến chưa đăng ký.
func (s *AuthServer) authorize(ctx context.Context, tx *sql.Tx, req *iam.SessionRequest, l locks) (*caller, verdict, error) {
	invalid := verdict{decision: iam.CheckDecision_CHECK_DECISION_SESSION_INVALID}
	action, ok := routeAction(req.GetMethod(), req.GetRouteTemplate())
	if !ok {
		return nil, verdict{}, errUnknownRoute
	}
	ip, err := netip.ParseAddr(req.GetIp())
	if err != nil || ip.Zone() != "" {
		return nil, invalid, nil
	}
	c := &caller{
		ip: ip.Unmap(), action: action, method: req.GetMethod(), template: req.GetRouteTemplate(),
		requestID: requestUUID(req.GetRequestId()),
	}
	p, err := loadPolicy(ctx, tx, l.policy)
	if err != nil {
		return nil, verdict{}, err
	}
	c.policy = p
	if len(req.GetSessionToken()) != contract.SecretSize {
		return nil, invalid, nil
	}
	digest := sha256.Sum256(req.GetSessionToken())
	c.digest = digest[:]
	// Đọc user_id trước để khoá hàng tài khoản trước hàng phiên, đúng thứ tự khoá.
	if err := tx.QueryRowContext(ctx, `SELECT user_id FROM iam_sessions WHERE token_digest = $1`,
		c.digest).Scan(&c.userID); errors.Is(err, sql.ErrNoRows) {
		return nil, invalid, nil
	} else if err != nil {
		return nil, verdict{}, err
	}
	var credentialVersion int64
	var mustChange, manuallyLocked, deleted bool
	var lockedUntil sql.NullTime
	if err := tx.QueryRowContext(ctx, `
		SELECT role, username, credential_version, must_change_password, manually_locked, locked_until, deleted_at IS NOT NULL
		FROM iam_users WHERE id = $1 `+l.user,
		c.userID).Scan(&c.role, &c.username, &credentialVersion, &mustChange, &manuallyLocked, &lockedUntil, &deleted); err != nil {
		return nil, verdict{}, err
	}
	var sessionVersion int64
	var sessionIP string
	var ended bool
	if err := tx.QueryRowContext(ctx, `
		SELECT credential_version, csrf_token, host(ip), restricted, idle_deadline, absolute_deadline, ended_at IS NOT NULL
		FROM iam_sessions WHERE token_digest = $1 `+l.session,
		c.digest).Scan(&sessionVersion, &c.csrf, &sessionIP, &c.restricted, &c.idle, &c.absolute, &ended); err != nil {
		return nil, verdict{}, err
	}
	// Giờ server lấy sau khi đã giữ khoá, để thao tác vừa commit trước đó được tính.
	now := s.clock()
	boundIP, err := netip.ParseAddr(sessionIP)
	switch {
	case ended, err != nil, boundIP.Unmap() != c.ip, !p.ipAllowed(c.ip), deleted, manuallyLocked,
		lockedUntil.Valid && now.Before(lockedUntil.Time), sessionVersion != credentialVersion:
		return nil, invalid, nil
	case !now.Before(c.absolute):
		return nil, verdict{decision: invalid.decision, expired: "absolute_timeout"}, nil
	case !now.Before(c.idle):
		return nil, verdict{decision: invalid.decision, expired: "idle_timeout"}, nil
	}
	c.restricted = c.restricted || mustChange
	switch {
	case c.restricted && !slices.Contains(restrictedActions, action):
		return nil, verdict{decision: iam.CheckDecision_CHECK_DECISION_PASSWORD_CHANGE_REQUIRED}, nil
	case !c.restricted && !roleAllowed(c.role, action):
		return nil, verdict{decision: iam.CheckDecision_CHECK_DECISION_FORBIDDEN}, nil
	}
	// Mọi tuyến không phải GET thay đổi trạng thái: cần Origin đúng và CSRF của chính phiên.
	if c.method != "GET" && (req.GetOrigin() != s.origin ||
		subtle.ConstantTimeCompare(req.GetCsrfToken(), c.csrf) != 1) {
		return nil, verdict{decision: iam.CheckDecision_CHECK_DECISION_CSRF_INVALID}, nil
	}
	return c, verdict{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED}, nil
}

// requestUUID đọc ID yêu cầu do Gateway cấp; ID sai định dạng thì cấp ID mới
// để bằng chứng vẫn có khoá nối.
func requestUUID(text string) uuid.UUID {
	id, err := uuid.Parse(text)
	if err != nil {
		return uuid.New()
	}
	return id
}

// denialReason là mã lý do audit cho kết luận từ chối có ghi bằng chứng (403).
func denialReason(d iam.CheckDecision) string {
	switch d {
	case iam.CheckDecision_CHECK_DECISION_FORBIDDEN:
		return "forbidden"
	case iam.CheckDecision_CHECK_DECISION_CSRF_INVALID:
		return "csrf_invalid"
	case iam.CheckDecision_CHECK_DECISION_PASSWORD_CHANGE_REQUIRED:
		return "password_change_required"
	default:
		return ""
	}
}

// decisionError đổi kết luận từ chối thành lỗi gRPC cho RPC ghi đã kiểm lại phiên.
func decisionError(d iam.CheckDecision) error {
	switch d {
	case iam.CheckDecision_CHECK_DECISION_FORBIDDEN:
		return rpcError(codes.PermissionDenied, contract.Forbidden)
	case iam.CheckDecision_CHECK_DECISION_CSRF_INVALID:
		return rpcError(codes.PermissionDenied, contract.CSRFInvalid)
	case iam.CheckDecision_CHECK_DECISION_PASSWORD_CHANGE_REQUIRED:
		return rpcError(codes.PermissionDenied, contract.PasswordChange)
	default:
		return rpcError(codes.Unauthenticated, contract.SessionInvalid)
	}
}

// writeSavepoint ghi event trong tx sau một savepoint. Nếu INSERT audit lỗi,
// quay về savepoint để phần còn lại (kết thúc phiên, bộ đếm sai, outbox) vẫn
// commit được; Recorder đã báo lỗi qua log và metric. Lỗi trả về là lỗi của
// chính savepoint, khi đó giao dịch không dùng được nữa.
func (s *AuthServer) writeSavepoint(ctx context.Context, tx *sql.Tx, event audit.Event) error {
	if _, err := tx.ExecContext(ctx, "SAVEPOINT audit_event"); err != nil {
		return err
	}
	if s.store.audit.Write(ctx, tx, event) != nil {
		_, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT audit_event")
		return err
	}
	return nil
}

// settle xử lý kết luận từ chối v của req sau khi authorize trả về. Giao dịch
// kiểm tx được bỏ trước (không ghi gì trong đó), rồi phiên vừa hết hạn được
// kết thúc một lần bằng giao dịch riêng (expire); từ chối 403 ghi audit bằng
// giao dịch riêng. Trả lỗi hệ thống nếu không commit được việc kết thúc phiên.
//
// Tham số:
//   - ctx: context của RPC; huỷ thì bỏ việc ghi.
//   - tx:  giao dịch của authorize, có thể chỉ giữ khoá chia sẻ.
//   - req: yêu cầu đã kiểm, lấy mã phiên và ID yêu cầu.
//   - v:   kết luận từ chối của authorize.
func (s *AuthServer) settle(ctx context.Context, tx *sql.Tx, req *iam.SessionRequest, v verdict) error {
	// Nhả khoá đọc trước khi ghi: nâng khoá chia sẻ hàng phiên lên khoá ghi
	// trong cùng giao dịch sẽ deadlock khi hai Check GET cùng gặp hết hạn.
	_ = tx.Rollback()
	if v.expired != "" {
		return s.expire(ctx, req, v.expired)
	}
	if reason := denialReason(v.decision); reason != "" {
		s.recordDenial(ctx, req, reason)
	}
	return nil
}

// expire kết thúc phiên của req vì hết hạn và ghi bằng chứng session.expire
// trong cùng một giao dịch riêng (06.23 mục 2.3: ghi lần kết thúc đúng một
// lần). Câu UPDATE chỉ chuyển hàng phiên chưa kết thúc và vẫn còn quá hạn ở
// giờ server lúc ghi: giữa lần đọc dưới khoá chia sẻ và lúc này, một lần dời
// hạn idle (RecordActivity, Check của tuyến ghi) có thể đã commit, khi đó
// phiên không còn hết hạn và không bị kết thúc.
//
// Tham số:
//   - ctx:    context của RPC.
//   - req:    yêu cầu đã kiểm, lấy mã phiên và ID yêu cầu.
//   - reason: idle_timeout hoặc absolute_timeout, ghi vào end_reason.
//
// Trả nil khi đã kết thúc và ghi bằng chứng, hoặc khi không còn gì để kết
// thúc (lượt khác đã kết thúc, hoặc hạn đã được dời); lỗi SQL khác.
func (s *AuthServer) expire(ctx context.Context, req *iam.SessionRequest, reason string) error {
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.clock()
	var userID uuid.UUID
	// ended_at IS NULL: chỉ lượt đầu gặp hết hạn ghi bằng chứng; UPDATE tự
	// khoá hàng nên các lượt song song chờ nhau và lượt sau thấy hàng đã kết thúc.
	err = tx.QueryRowContext(ctx, `
		UPDATE iam_sessions SET ended_at = $2, end_reason = $3
		WHERE token_digest = $1 AND ended_at IS NULL
		  AND (idle_deadline <= $2 OR absolute_deadline <= $2)
		RETURNING user_id
	`, digestOf(req.GetSessionToken()), now, reason).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.writeSavepoint(ctx, tx, audit.Event{
		OccurredAt: now, EventType: "session", ActorType: "system", ActorID: Name,
		Action: "session.expire", ObjectType: "user", ObjectID: userID.String(),
		Outcome: "success", OperationReason: reason, RequestID: requestUUID(req.GetRequestId()),
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// recordDenial ghi bằng chứng từ chối quyền bằng giao dịch riêng. Người thực
// hiện chỉ gán khi mã phiên khớp một phiên còn tồn tại; lỗi ghi đã được
// Recorder báo qua log và metric, quyết định từ chối giữ nguyên.
func (s *AuthServer) recordDenial(ctx context.Context, req *iam.SessionRequest, reason string) {
	event := audit.Event{
		EventType: "access_denied", ActorType: "anonymous", ObjectType: "api_route",
		ObjectID: req.GetMethod() + " " + req.GetRouteTemplate(), Outcome: "failure",
		ReasonCode: reason, RequestID: requestUUID(req.GetRequestId()),
	}
	event.Action, _ = routeAction(req.GetMethod(), req.GetRouteTemplate())
	if ip, err := netip.ParseAddr(req.GetIp()); err == nil {
		event.ActorIP = ip.Unmap()
	}
	var userID uuid.UUID
	if s.store.db.QueryRowContext(ctx, `SELECT user_id FROM iam_sessions WHERE token_digest = $1`,
		digestOf(req.GetSessionToken())).Scan(&userID) == nil {
		event.ActorType, event.ActorID = "user", userID.String()
	}
	auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	_ = s.store.audit.Record(auditCtx, s.store.db, event)
}

// digestOf tính SHA-256 của mã phiên như cột token_digest.
func digestOf(token []byte) []byte {
	sum := sha256.Sum256(token)
	return sum[:]
}

// Check kiểm một yêu cầu Web Console trước khi Gateway chuyển tới RPC đích.
// Trả CheckResponse có kết luận; lỗi gRPC chỉ khi không quyết định được
// (DB lỗi, tuyến chưa đăng ký) để Gateway trả 503 và dừng.
func (s *AuthServer) Check(ctx context.Context, in *iam.CheckRequest) (*iam.CheckResponse, error) {
	req := in.GetSession()
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, errUnavailable
	}
	defer func() { _ = tx.Rollback() }()
	// Tuyến GET chỉ đọc (06.23 mục 2.3: GET luôn thụ động): khoá chia sẻ hàng
	// phiên để các GET song song của một trang không chờ nhau. Tuyến ghi có
	// thể dời hạn idle (touch) nên khoá ghi hàng phiên ngay khi đọc.
	l := readLocks
	if req.GetMethod() == "GET" {
		l = sessionReadLocks
	}
	c, v, err := s.authorize(ctx, tx, req, l)
	if err != nil {
		return nil, s.systemError(ctx, req, err)
	}
	if c == nil {
		if err := s.settle(ctx, tx, req, v); err != nil {
			return nil, s.systemError(ctx, req, err)
		}
		return &iam.CheckResponse{Decision: v.decision}, nil
	}
	// Thao tác ghi thông thường là hoạt động của người dùng: dời hạn idle.
	// Tuyến hoạt động để RecordActivity tự kiểm lại và cập nhật.
	if c.method != "GET" && c.action != contract.SessionActivityAction {
		if err := s.touch(ctx, tx, c); err != nil {
			return nil, s.systemError(ctx, req, err)
		}
	}
	// Phạm vi nhóm đọc trong cùng giao dịch, sau khi phiên đã hợp lệ, để mỗi
	// lần kiểm thấy fixture mới nhất mà không cần đăng nhập lại. Fixture tắt
	// (mặc định sản phẩm) thì không đọc bảng: mọi tài khoản có toàn bộ nhóm.
	var groups []string
	if s.groupScopeFixture {
		groups, err = groupScope(ctx, tx, c.userID)
		if err != nil {
			return nil, s.systemError(ctx, req, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, s.systemError(ctx, req, err)
	}
	return &iam.CheckResponse{Decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, Identity: &iam.CheckedIdentity{
		UserId: c.userID.String(), Role: c.role, Ip: c.ip.String(), Action: c.action, Username: c.username,
		// all_groups chỉ khi tài khoản không có dòng fixture nào (mặc định M1).
		AllGroups: len(groups) == 0, GroupIds: groups,
	}}, nil
}

// groupScope đọc các nhóm của fixture giới hạn nhóm (bảng iam_user_group_scope,
// migration 00003) cho tài khoản userID, trong tx của lần kiểm phiên.
// Trả danh sách ID nhóm đã sắp xếp; rỗng nghĩa là toàn bộ nhóm. Lỗi là lỗi DB.
func groupScope(ctx context.Context, tx *sql.Tx, userID uuid.UUID) ([]string, error) {
	// ORDER BY để Gateway và test nhận thứ tự ổn định giữa các lần gọi.
	rows, err := tx.QueryContext(ctx,
		`SELECT group_id::text FROM iam_user_group_scope WHERE user_id = $1 ORDER BY group_id::text`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var groups []string
	for rows.Next() {
		var group string
		if err := rows.Scan(&group); err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

// touch đặt mốc hoạt động của phiên c bằng giờ server và dời hạn idle,
// không vượt hạn tuyệt đối. Bên gọi đã giữ khoá hàng phiên.
func (s *AuthServer) touch(ctx context.Context, tx *sql.Tx, c *caller) error {
	now := s.clock()
	c.idle = c.policy.idleDeadline(now, c.absolute)
	_, err := tx.ExecContext(ctx, `
		UPDATE iam_sessions SET last_active_at = $2, idle_deadline = $3 WHERE token_digest = $1
	`, c.digest, now, c.idle)
	return err
}

// systemError ghi log lỗi hệ thống không kèm dữ liệu bí mật và trả 503 cho Gateway.
func (s *AuthServer) systemError(ctx context.Context, req *iam.SessionRequest, err error) error {
	if errors.Is(err, errUnknownRoute) {
		s.store.log.ErrorContext(ctx, "tuyến chưa đăng ký ở Identity & Access",
			"method", req.GetMethod(), "route", req.GetRouteTemplate(), "request_id", req.GetRequestId())
		return errUnavailable
	}
	s.store.log.ErrorContext(ctx, "lỗi hệ thống khi kiểm phiên", "request_id", req.GetRequestId(),
		"err_type", errorType(err))
	return errUnavailable
}

// errorType mô tả loại lỗi cho log mà không in thông báo SQL có thể chứa giá trị hàng.
func errorType(err error) string {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "context"
	case errors.Is(err, sql.ErrTxDone), errors.Is(err, sql.ErrConnDone):
		return "connection"
	default:
		return "database"
	}
}

// operation mô tả một RPC chạy sau kiểm phiên: hành động mong đợi, khoá cần
// giữ và đối tượng ghi vào audit.
type operation struct {
	action     string // Hành động RPC này phục vụ; tuyến khác hành động bị từ chối.
	locks      locks  // Chế độ khoá cấu hình và tài khoản người gọi.
	audit      bool   // Ghi audit thành công trong cùng giao dịch.
	eventType  string // Loại sự kiện audit.
	objectType string // Loại đối tượng chịu tác động.
	objectID   string // ID đối tượng, có thể do fn đặt lại qua event.
}

// run mở giao dịch, kiểm lại phiên req cho op.action (06.23: RPC ghi kiểm lại
// phiên trong giao dịch để không vượt qua lần thu hồi vừa commit), chạy fn rồi
// commit cùng audit. fn trả lỗi nghiệp vụ thì rollback và ghi audit thất bại
// bằng giao dịch riêng. Lỗi audit thành công huỷ thao tác và trả 503.
func (s *AuthServer) run(ctx context.Context, req *iam.SessionRequest, op operation,
	fn func(tx *sql.Tx, c *caller, event *audit.Event) error) error {
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return errUnavailable
	}
	defer func() { _ = tx.Rollback() }()
	c, v, err := s.authorize(ctx, tx, req, op.locks)
	if err != nil {
		return s.systemError(ctx, req, err)
	}
	if c == nil {
		if err := s.settle(ctx, tx, req, v); err != nil {
			return s.systemError(ctx, req, err)
		}
		return decisionError(v.decision)
	}
	if c.action != op.action {
		return s.systemError(ctx, req, errUnknownRoute)
	}
	event := audit.Event{
		EventType: op.eventType, ActorType: "user", ActorID: c.userID.String(), ActorIP: c.ip,
		Action: op.action, ObjectType: op.objectType, ObjectID: op.objectID, Outcome: "success",
		RequestID: c.requestID,
	}
	if err := fn(tx, c, &event); err != nil {
		_ = tx.Rollback()
		if !isBusiness(err) {
			s.store.log.ErrorContext(ctx, "thao tác Identity & Access thất bại",
				"action", op.action, "request_id", c.requestID, "err_type", errorType(err))
		}
		event.Outcome, event.ReasonCode, event.OccurredAt = "failure", reasonCode(err), time.Time{}
		if op.audit {
			auditCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			_ = s.store.audit.Record(auditCtx, s.store.db, event)
		}
		if isBusiness(err) {
			return err
		}
		return errUnavailable
	}
	if op.audit {
		event.OccurredAt = s.clock()
		if err := s.store.audit.Write(ctx, tx, event); err != nil {
			return errUnavailable
		}
	}
	if err := tx.Commit(); err != nil {
		return errUnavailable
	}
	return nil
}

// endSessions kết thúc mọi phiên còn mở của userID với mã lý do reason.
func endSessions(ctx context.Context, tx *sql.Tx, userID uuid.UUID, now time.Time, reason string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE iam_sessions SET ended_at = $2, end_reason = $3 WHERE user_id = $1 AND ended_at IS NULL
	`, userID, now, reason)
	return err
}

// sessionProto chiếu phiên của c sang hợp đồng gRPC, gồm token CSRF.
func sessionProto(c *caller) *iam.Session {
	return &iam.Session{
		UserId: c.userID.String(), Role: c.role, PasswordChangeRequired: c.restricted, CsrfToken: c.csrf,
		IdleExpiresAt: timestamppb.New(c.idle), AbsoluteExpiresAt: timestamppb.New(c.absolute),
	}
}

// GetSession trả lại phiên đầy đủ và token CSRF khi Web Console nạp lại trang.
func (s *AuthServer) GetSession(ctx context.Context, in *iam.GetSessionRequest) (*iam.GetSessionResponse, error) {
	var out *iam.Session
	// Chỉ đọc phiên: khoá chia sẻ như Check của tuyến GET (sessionReadLocks).
	err := s.run(ctx, in.GetSession(), operation{action: contract.SessionReadAction, locks: sessionReadLocks},
		func(_ *sql.Tx, c *caller, _ *audit.Event) error {
			out = sessionProto(c)
			return nil
		})
	if err != nil {
		return nil, err
	}
	return &iam.GetSessionResponse{Session: out}, nil
}

// RecordActivity dời hạn idle khi người dùng thao tác trên console. Kiểm lại
// phiên trong giao dịch nên yêu cầu tới sau hạn không hồi sinh được phiên.
func (s *AuthServer) RecordActivity(ctx context.Context, in *iam.RecordActivityRequest) (*iam.RecordActivityResponse, error) {
	err := s.run(ctx, in.GetSession(), operation{action: contract.SessionActivityAction, locks: readLocks},
		func(tx *sql.Tx, c *caller, _ *audit.Event) error {
			return s.touch(ctx, tx, c)
		})
	if err != nil {
		return nil, err
	}
	return &iam.RecordActivityResponse{}, nil
}

// Logout kết thúc đúng phiên của yêu cầu và ghi audit cùng giao dịch.
func (s *AuthServer) Logout(ctx context.Context, in *iam.LogoutRequest) (*iam.LogoutResponse, error) {
	err := s.run(ctx, in.GetSession(), operation{
		action: contract.SessionLogoutAction, locks: readLocks, audit: true, eventType: "session", objectType: "user",
	}, func(tx *sql.Tx, c *caller, event *audit.Event) error {
		event.ObjectID = c.userID.String()
		_, err := tx.ExecContext(ctx, `
			UPDATE iam_sessions SET ended_at = $2, end_reason = 'logout' WHERE token_digest = $1
		`, c.digest, s.clock())
		return err
	})
	if err != nil {
		return nil, err
	}
	return &iam.LogoutResponse{}, nil
}
