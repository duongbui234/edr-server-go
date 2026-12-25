package agentmanagement

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// tokenBytes: số byte ngẫu nhiên của token. 32 byte = 256 bit, đoán mò không
// được, nên lưu SHA-256 là đủ (04.3 mục 9.2 bước 0).
const tokenBytes = 32

// TokenSpec mô tả thao tác cấp token ở CLI và lab.
type TokenSpec struct {
	Group     string        // Tên nhóm đã có, người vận hành chọn.
	MaxUses   int           // Số lượt đăng ký dương, nằm trong miền integer của PostgreSQL.
	TTL       time.Duration // Hạn dựa theo đồng hồ PostgreSQL; phải dương.
	CreatedBy string        // Danh tính do nơi gọi lấy từ ngữ cảnh vận hành.
}

// CreateToken dùng cho lệnh cục bộ và bộ kiểm lab. ctx giới hạn giao dịch,
// db dùng vai trò runtime, spec lấy từ cờ và ngữ cảnh CLI. Trả token sau
// commit, hoặc lỗi khi đầu vào/nhóm sai hay ghi nghiệp vụ/kiểm toán thất bại.
func CreateToken(ctx context.Context, db *sql.DB, spec TokenSpec) (string, error) {
	if spec.Group == "" || spec.MaxUses <= 0 || spec.MaxUses > math.MaxInt32 || spec.TTL <= 0 || spec.CreatedBy == "" {
		return "", adminInvalid()
	}
	var groupID uuid.UUID
	err := db.QueryRowContext(ctx, `SELECT group_id FROM agent_group WHERE name = $1 AND deleted_at IS NULL`, spec.Group).Scan(&groupID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", adminNotFound()
	}
	if err != nil {
		return "", adminUnavailable()
	}
	s := administrationService{db: db, audit: audit.New(mtls.AgentManagement, slog.Default(), prometheus.NewRegistry())}
	_, token, err := s.createToken(ctx, groupID, nil, spec.TTL, int32(spec.MaxUses), operatorEvent(spec.CreatedBy))
	return token, err
}

// operatorEvent tạo ngữ cảnh kiểm toán cho thao tác CLI đã được cấp quyền
// kết nối bằng vai trò runtime. id lấy từ tiến trình trên máy chủ.
func operatorEvent(id string) audit.Event {
	return audit.Event{ActorType: "operator", ActorID: id, RequestID: uuid.New()}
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
