package ledger

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/pipe"
)

// TestErrorKinds kiểm bảng phân loại của mục 6.3. Xếp nhầm lỗi hạ tầng thành lỗi
// của luật thì kho dừng 10 phút là mọi luật bỏ lát; xếp ngược lại thì một luật
// hỏng giữ mốc mãi.
func TestErrorKinds(t *testing.T) {
	tests := []struct {
		name      string
		cause     error
		transient bool
		code      string // Rỗng: không phải lỗi của luật hay của lát.
	}{
		{"mất kết nối", errors.New("dial tcp: connection refused"), true, ""},
		{"quá hạn", context.DeadlineExceeded, true, ""},
		{"PostgreSQL khoá chéo", &pgconn.PgError{Code: "40P01"}, true, ""},
		{"PostgreSQL thiếu quyền", &pgconn.PgError{Code: "42501"}, true, ""},
		{"PostgreSQL đang tắt", &pgconn.PgError{Code: "57P01"}, true, ""},
		{"phạm vi chặn đổi", ErrHoldsChanged, false, ""},
		{"lát quá nặng", eventread.ErrTooHeavy, false, "TOO_HEAVY"},
		{"truy vấn hỏng", &eventread.ProgramError{Code: "53"}, false, "CLICKHOUSE_53"},
		{"dữ liệu không hợp lệ", &pgconn.PgError{Code: "22P05"}, false, "SQLSTATE_22P05"},
		{"trái ràng buộc", &pgconn.PgError{Code: "23514"}, false, "SQLSTATE_23514"},
		{"câu truy vấn sai cú pháp", parseError(`process.name=`), false, "QUERY_INVALID"},
		{"trường thực thể không còn trong danh mục", compileError("process.khong_co"), false, "QUERY_INVALID"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wrapped := fmt.Errorf("ghi sổ khớp: %w", tt.cause) // Bên gọi luôn bọc thêm ngữ cảnh.
			require.Equal(t, tt.transient, Transient(wrapped))
			require.Equal(t, tt.code, FaultCode(wrapped))
		})
	}
}

// parseError trả lỗi thật của pipe.Parse với câu truy vấn hỏng query, nil nếu câu
// lại hợp lệ (khi đó bài kiểm phân loại sẽ báo sai).
func parseError(query string) error {
	_, err := pipe.Parse(query)
	return err
}

// compileError trả lỗi thật của pipe.Compile khi trường thực thể entity không có
// trong danh mục, tức danh mục đã đổi sau khi luật được lưu.
func compileError(entity string) error {
	query, err := pipe.Parse(`class_uid=1007`)
	if err != nil {
		return nil // Câu mẫu hỏng: trả nil để bài kiểm báo sai thay vì đạt nhầm.
	}
	_, err = pipe.Compile(query, []string{entity}, 0)
	return err
}
