package integrationservice

import (
	"context"
	"database/sql"
	"fmt"
)

// Store đọc và ghi database edr_integration_service bằng role runtime. Mọi câu SQL
// của dịch vụ nằm ở đây.
type Store struct {
	db *sql.DB // Pool kết nối của role integration_service_runtime.
}

// NewStore dựng Store trên db, pool đã mở bằng role runtime.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// SiemConfigured cho biết Administrator đã khai đích SIEM hay chưa: bảng
// siem_config có nhiều nhất một dòng. Trả lỗi khi không đọc được kho.
func (s *Store) SiemConfigured(ctx context.Context) (bool, error) {
	var configured bool // true khi đã có dòng cấu hình.
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM siem_config)`).Scan(&configured); err != nil {
		return false, fmt.Errorf("đọc cấu hình SIEM: %w", err)
	}
	return configured, nil
}
