package agentmanagement

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
)

// tokenBytes: số byte ngẫu nhiên của token. 32 byte = 256 bit, đoán mò không
// được, nên lưu SHA-256 là đủ (04.3 mục 9.2 bước 0).
const tokenBytes = 32

// TokenSpec mô tả một token đăng ký cần tạo.
type TokenSpec struct {
	// Group: tên nhóm máy agent sẽ vào khi đăng ký bằng token này. Chưa có
	// nhóm tên đó thì nhóm được tạo.
	Group string
	// MaxUses: số lần đăng ký tối đa (> 0). Giới hạn thiệt hại khi token lộ.
	MaxUses int
	// TTL: thời gian token còn dùng được, tính từ lúc tạo. Âm cho phép test
	// tạo token đã quá hạn.
	TTL time.Duration
	// CreatedBy: ai tạo token, ghi vào enrollment_token.created_by. Lệnh con
	// ghi "cli" (06.11), test ghi "test".
	CreatedBy string
}

// CreateToken tạo token đăng ký và trả token nguyên văn. Token nguyên văn
// chỉ có ở kết quả này; database chỉ giữ SHA-256 của nó.
//
// Dùng cho lệnh con "token create" (Phase 0 chưa có console; 06.11 việc mở 6)
// và cho test.
//
// Tham số:
//   - ctx:  huỷ thì bỏ giữa chừng (giao dịch rollback).
//   - db:   database của Agent Management.
//   - spec: nhóm, số lượt, hạn, người tạo.
//
// Trả token dạng "edrenr_<base64url>". Lỗi khi spec sai (nhóm rỗng, số lượt
// <= 0) hoặc database lỗi.
func CreateToken(ctx context.Context, db *sql.DB, spec TokenSpec) (string, error) {
	if spec.Group == "" || spec.MaxUses <= 0 || spec.CreatedBy == "" {
		return "", errors.New("token cần nhóm, số lượt > 0 và người tạo")
	}
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("sinh token: %w", err)
	}
	hash := sha256.Sum256(raw)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("mở giao dịch tạo token: %w", err)
	}
	// Rollback sau Commit không làm gì; gọi ở defer để mọi nhánh lỗi đều dọn.
	defer func() { _ = tx.Rollback() }()

	// Tạo nhóm nếu chưa có, rồi lấy group_id. "DO UPDATE SET name =
	// EXCLUDED.name" không đổi gì nhưng làm RETURNING trả dòng có sẵn (DO
	// NOTHING thì không trả dòng nào khi nhóm đã có).
	var groupID uuid.UUID
	err = tx.QueryRowContext(ctx, `
		INSERT INTO agent_group (group_id, name) VALUES ($1, $2)
		ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		RETURNING group_id`, uuid.New(), spec.Group).Scan(&groupID)
	if err != nil {
		return "", fmt.Errorf("tạo nhóm %q: %w", spec.Group, err)
	}

	// expires_at tính bằng now() của PostgreSQL, cùng đồng hồ với bước kiểm
	// hạn lúc Enroll, để lệch giờ giữa các máy không làm token hết hạn sớm hay muộn.
	_, err = tx.ExecContext(ctx, `
		INSERT INTO enrollment_token (token_id, token_hash, group_id, max_uses, expires_at, created_by)
		VALUES ($1, $2, $3, $4, now() + make_interval(secs => $5), $6)`,
		uuid.New(), hash[:], groupID, spec.MaxUses, spec.TTL.Seconds(), spec.CreatedBy)
	if err != nil {
		return "", fmt.Errorf("ghi token: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit token: %w", err)
	}
	return enrollcontract.TokenPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// hashToken đổi token nguyên văn thành SHA-256 để tra trong enrollment_token.
//
// Tham số:
//   - token: chuỗi agent gửi trong EnrollRequest.token.
//
// Trả hash và true; false khi token sai khuôn dạng (thiếu tiền tố, không
// phải base64url, sai độ dài). Token sai khuôn dạng chắc chắn không có
// trong database, nên phía gọi trả thẳng TOKEN_INVALID.
func hashToken(token string) ([]byte, bool) {
	encoded, ok := strings.CutPrefix(token, enrollcontract.TokenPrefix)
	if !ok {
		return nil, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(raw) != tokenBytes {
		return nil, false
	}
	hash := sha256.Sum256(raw)
	return hash[:], true
}
