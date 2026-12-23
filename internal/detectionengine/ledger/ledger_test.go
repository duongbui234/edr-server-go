package ledger

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// TestErrorKinds kiểm bảng phân loại của mục 6.3. Xếp nhầm lỗi hạ tầng thành lỗi
// của luật thì kho dừng 10 phút là mọi luật bỏ lát; xếp ngược lại thì một luật
// hỏng giữ mốc mãi.
func TestErrorKinds(t *testing.T) {
	tests := []struct {
		name      string
		cause     error
		transient bool
		fault     bool // Lỗi nằm ở luật hoặc dữ liệu của nó.
		code      string
	}{
		{"mất kết nối", errors.New("dial tcp: connection refused"), true, false, ""},
		{"quá hạn", context.DeadlineExceeded, true, false, ""},
		{"PostgreSQL khoá chéo", &pgconn.PgError{Code: "40P01"}, true, false, ""},
		{"PostgreSQL thiếu quyền", &pgconn.PgError{Code: "42501"}, true, false, ""},
		{"PostgreSQL đang tắt", &pgconn.PgError{Code: "57P01"}, true, false, ""},
		{"phạm vi chặn đổi", ErrHoldsChanged, false, false, ""},
		{"lát quá nặng", eventread.ErrTooHeavy, false, false, "TOO_HEAVY"},
		{"truy vấn hỏng", &eventread.ProgramError{Code: "53"}, false, true, "CLICKHOUSE_53"},
		{"dữ liệu không hợp lệ", &pgconn.PgError{Code: "22P05"}, false, true, "SQLSTATE_22P05"},
		{"trái ràng buộc", &pgconn.PgError{Code: "23514"}, false, true, "SQLSTATE_23514"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wrapped := fmt.Errorf("ghi sổ khớp: %w", tt.cause) // Bên gọi luôn bọc thêm ngữ cảnh.
			require.Equal(t, tt.transient, Transient(wrapped))
			require.Equal(t, tt.fault, ruleFault(wrapped))
			if tt.code != "" {
				require.Equal(t, tt.code, faultCode(wrapped))
			}
		})
	}
}
