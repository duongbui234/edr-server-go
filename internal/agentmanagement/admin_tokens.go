package agentmanagement

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// enrollmentMetadataColumns là phép chiếu dùng cho danh sách và trả token. Hash
// chỉ xuất hiện trong INSERT. Trạng thái lấy thời gian tại lúc đọc PostgreSQL.
const enrollmentMetadataColumns = `token_id, group_id, created_at, created_by, expires_at, max_uses, used_count, revoked_at,
	CASE WHEN revoked_at IS NOT NULL THEN 'revoked'
	     WHEN expires_at <= statement_timestamp() THEN 'expired'
	     WHEN used_count >= max_uses THEN 'exhausted'
	     ELSE 'active' END AS status`

// ListEnrollmentTokens trả trang metadata trong nhóm của actor và khớp bộ
// lọc req. Lỗi khi sai quyền, bộ lọc, phân trang hoặc PostgreSQL ngừng đọc.
func (s *administrationService) ListEnrollmentTokens(ctx context.Context, req *am.ListEnrollmentTokensRequest) (*am.ListEnrollmentTokensResponse, error) {
	scope, _, err := authorizeAdmin(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	var groupID uuid.NullUUID
	if req.GetGroupId() != "" {
		id, err := uuid.Parse(req.GetGroupId())
		if err != nil || id == uuid.Nil {
			return nil, adminInvalid()
		}
		if !scope.contains(id) {
			return nil, adminForbidden()
		}
		groupID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if !contract.TokenStatusFilter(req.GetStatus()) {
		return nil, adminInvalid()
	}
	filter := "tokens/" + groupID.UUID.String() + "/" + req.GetStatus()
	n, after, err := adminPage(req.GetLimit(), req.GetCursor(), filter)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT * FROM (
			SELECT `+enrollmentMetadataColumns+` FROM enrollment_token
			WHERE ($1 OR group_id = ANY($2::uuid[])) AND ($3::uuid IS NULL OR group_id = $3)
			  AND ($4::timestamptz IS NULL OR created_at < $4 OR (created_at = $4 AND token_id > $5))
		) AS scoped
		WHERE ($6 = '' OR status = $6)
		ORDER BY created_at DESC, token_id
		LIMIT $7`, scope.all, scope.groups, groupID, after.pageStart(), after.ID, req.GetStatus(), n+1)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = rows.Close() }()
	out := &am.ListEnrollmentTokensResponse{}
	for rows.Next() {
		token, err := scanToken(rows)
		if err != nil {
			return nil, adminUnavailable()
		}
		if len(out.Items) == n {
			last := out.Items[n-1]
			out.NextCursor = nextAdminCursor(last.CreatedAt.AsTime(), last.TokenId, filter)
			break
		}
		out.Items = append(out.Items, token)
	}
	if err := rows.Err(); err != nil {
		return nil, adminUnavailable()
	}
	return out, nil
}

// CreateEnrollmentToken kiểm actor, nhóm và các trường cấp token trong req.
// Trả bí mật một lần sau commit, hoặc lỗi quyền, đầu vào hay ghi PostgreSQL.
func (s *administrationService) CreateEnrollmentToken(ctx context.Context, req *am.CreateEnrollmentTokenRequest) (*am.CreateEnrollmentTokenResponse, error) {
	scope, event, err := authorizeAdmin(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	groupID, err := uuid.Parse(req.GetGroupId())
	if err != nil || groupID == uuid.Nil || !req.GetExpiresAt().IsValid() || req.GetMaxUses() <= 0 {
		return nil, adminInvalid()
	}
	if !scope.contains(groupID) {
		return nil, adminForbidden()
	}
	expiresAt := req.GetExpiresAt().AsTime()
	token, secret, err := s.createToken(ctx, groupID, &expiresAt, 0, req.GetMaxUses(), event)
	if err != nil {
		return nil, err
	}
	return &am.CreateEnrollmentTokenResponse{Token: token, EnrollmentToken: secret}, nil
}

// createToken dùng chung đường HTTPS và CLI. groupID là nhóm đã chọn,
// expiresAt là hạn tuyệt đối từ HTTPS; CLI truyền nil để dùng TTL tương đối.
// maxUses đến từ yêu cầu đã kiểm, event chứa người thực hiện đã xác minh.
// Ghi hash và kiểm toán trong một giao dịch, trả bí mật chỉ sau commit.
// Nhóm không có hoặc đã xoá trả NOT_FOUND và không cấp gì.
func (s *administrationService) createToken(ctx context.Context, groupID uuid.UUID, expiresAt *time.Time, ttl time.Duration, maxUses int32, event audit.Event) (*am.EnrollmentToken, string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", adminUnavailable()
	}
	defer func() { _ = tx.Rollback() }()
	// Giữ nhóm tới lúc commit: bên xoá nhóm đếm token còn hiệu lực sau khi có khoá, nên hoặc thấy token này và từ chối,
	// hoặc xoá xong trước và ở đây không còn nhóm.
	live, err := lockLiveGroup(ctx, tx, groupID)
	if err != nil {
		return nil, "", adminUnavailable()
	}
	if !live {
		return nil, "", adminNotFound()
	}

	// 32 byte đủ entropy để lưu SHA-256; raw chỉ tồn tại trong tiến trình.
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, "", adminUnavailable()
	}
	hash := sha256.Sum256(raw)
	token, err := scanToken(tx.QueryRowContext(ctx, `
		WITH deadline AS (
			SELECT statement_timestamp() AS now,
			       COALESCE($4::timestamptz, statement_timestamp() + make_interval(secs => $5)) AS expires
		)
		INSERT INTO enrollment_token (token_id, token_hash, group_id, expires_at, max_uses, created_by)
		SELECT $1, $2, $3, expires, $6, $7 FROM deadline WHERE expires > now
		RETURNING `+enrollmentMetadataColumns, uuid.New(), hash[:], groupID, expiresAt, ttl.Seconds(), maxUses, event.ActorID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", adminInvalid()
	}
	if err != nil || s.audit.Write(ctx, tx, operationEvent(event, "enrollment_token.create", "enrollment_token", token.GetTokenId())) != nil || tx.Commit() != nil {
		return nil, "", adminUnavailable()
	}
	return token, enrollcontract.TokenPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// RevokeEnrollmentToken khoá token từ req rồi kiểm đúng nhóm của dòng đó.
// Trả metadata đã thu hồi, kể cả khi gọi lại. Lỗi quyền, không tìm thấy hoặc
// lỗi PostgreSQL đều không đổi lượt và không thu hồi chứng chỉ Agent.
func (s *administrationService) RevokeEnrollmentToken(ctx context.Context, req *am.RevokeEnrollmentTokenRequest) (*am.RevokeEnrollmentTokenResponse, error) {
	scope, event, err := authorizeAdmin(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.GetTokenId())
	if err != nil || id == uuid.Nil {
		return nil, adminInvalid()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = tx.Rollback() }()
	// Enroll khoá cùng dòng để dùng lượt; thu hồi và đăng ký không vượt nhau.
	token, err := scanToken(tx.QueryRowContext(ctx, `SELECT `+enrollmentMetadataColumns+`
		FROM enrollment_token WHERE token_id = $1 FOR UPDATE`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, adminNotFound()
	}
	if err != nil {
		return nil, adminUnavailable()
	}
	if !scope.contains(uuid.MustParse(token.GroupId)) {
		return nil, adminForbidden()
	}
	if token.RevokedAt != nil {
		return &am.RevokeEnrollmentTokenResponse{Token: token}, nil
	}
	token, err = scanToken(tx.QueryRowContext(ctx, `
		UPDATE enrollment_token SET revoked_at = statement_timestamp() WHERE token_id = $1
		RETURNING `+enrollmentMetadataColumns, id))
	if err != nil || s.audit.Write(ctx, tx, operationEvent(event, "enrollment_token.revoke", "enrollment_token", id.String())) != nil || tx.Commit() != nil {
		return nil, adminUnavailable()
	}
	return &am.RevokeEnrollmentTokenResponse{Token: token}, nil
}

// scanToken đọc đúng phép chiếu tokenColumns từ row do SELECT/RETURNING
// cấp. Lỗi gốc giữ lại cho bên gọi phân biệt hàng vắng và lỗi hạ tầng.
func scanToken(row interface{ Scan(...any) error }) (*am.EnrollmentToken, error) {
	var id, group uuid.UUID
	var created, expires time.Time
	var revoked sql.NullTime
	token := &am.EnrollmentToken{}
	if err := row.Scan(&id, &group, &created, &token.CreatedBy, &expires,
		&token.MaxUses, &token.UsedCount, &revoked, &token.Status); err != nil {
		return nil, err
	}
	token.TokenId, token.GroupId = id.String(), group.String()
	token.CreatedAt, token.ExpiresAt = timestamppb.New(created), timestamppb.New(expires)
	if revoked.Valid {
		token.RevokedAt = timestamppb.New(revoked.Time)
	}
	return token, nil
}
