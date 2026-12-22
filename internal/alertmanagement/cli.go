package alertmanagement

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// usage là cách dùng, in khi lệnh sai.
const usage = `dùng:
  edr-alert-management                chạy dịch vụ
  edr-alert-management migrate        nâng schema (role migration)
  edr-alert-management rejects list   liệt kê bản ghi cảnh báo hỏng
  edr-alert-management rejects retry  xử lý lại mọi bản ghi hỏng
  edr-alert-management healthcheck    dùng cho HEALTHCHECK của image`

// IsCommand cho biết args là lệnh con của Command. Không có args, hoặc
// "healthcheck", thì hàm main giao cho khung chạy chung.
func IsCommand(args []string) bool { return len(args) > 0 && args[0] != "healthcheck" }

// Command chạy một lệnh con của người vận hành (06.19 mục 3.5).
//
//	migrate        chạy migration bằng role migration, trước khi dịch vụ khởi động.
//	rejects list   in mỗi bản ghi hỏng một dòng.
//	rejects retry  cho mọi bản ghi hỏng đi lại đường nhận, sau khi đã sửa lỗi hoặc nâng cấp.
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - args:   os.Args[1:].
//   - stdout: nơi in kết quả, dạng "khoá=giá trị" để script đọc được. Log và lỗi
//     không đi vào đây.
//
// Trả lỗi khi lệnh sai, không mở được database, hoặc còn bản ghi chưa xử lý được.
func Command(ctx context.Context, args []string, stdout io.Writer) error {
	switch {
	case len(args) == 1 && args[0] == "migrate":
		return postgres.RunMigrationCommand(ctx, DatabaseEnv, Migrate)
	case len(args) == 2 && args[0] == "rejects" && (args[1] == "list" || args[1] == "retry"):
	default:
		return errors.New(usage)
	}

	db, err := postgres.OpenFromEnv(ctx, DatabaseEnv)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }() // Lệnh sắp thoát, kết nối tự đóng.
	// Registry riêng, không xuất ra đâu: lệnh chạy xong là thoát, còn lỗi ghi
	// kiểm toán đã làm lệnh thất bại.
	recorder := audit.New(Name, slog.New(slog.NewJSONHandler(os.Stderr, nil)), prometheus.NewRegistry())
	store := NewStore(db, recorder)
	if args[1] == "list" {
		return printRejects(ctx, store, stdout)
	}
	// Tiến trình chạy trong container, không có phiên Console. UID hiệu dụng do hệ
	// điều hành xác định, cùng quy ước với các lệnh vận hành khác của repo.
	return RetryRejects(ctx, store, "cli:"+strconv.Itoa(os.Geteuid()), stdout)
}

// printRejects in các bản ghi hỏng đang chờ, mỗi dòng một bản ghi. Không in nội
// dung: đó là dữ liệu chưa kiểm, có thể chứa ký tự điều khiển terminal.
func printRejects(ctx context.Context, store *Store, stdout io.Writer) error {
	rejects, err := store.ListRejects(ctx)
	if err != nil {
		return err
	}
	for _, r := range rejects {
		if _, err := fmt.Fprintf(stdout, "reject=%s error_code=%s bytes=%d rejected_at=%s\n",
			r.RejectID, r.Code, r.Size, r.RejectedAt.UTC().Format(time.RFC3339)); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(stdout, "total=%d\n", len(rejects))
	return err
}

// RetryRejects cho mọi bản ghi hỏng đang chờ đi lại đường nhận, mỗi bản ghi một
// giao dịch: một bản ghi vẫn hỏng không cản các bản ghi khác. Chạy lại lệnh bao
// nhiêu lần cũng an toàn nhờ sổ bản tin.
//
// Tham số:
//   - ctx:    huỷ thì dừng giữa chừng; phần đã xử lý vẫn giữ.
//   - store:  kho cảnh báo.
//   - actor:  người thực hiện, ghi vào kiểm toán.
//   - stdout: nơi in kết quả từng bản ghi.
//
// Trả lỗi khi không ghi được kiểm toán (chưa xử lý gì), hoặc khi còn bản ghi chưa
// xử lý được; lý do của từng bản ghi nằm ở stdout.
func RetryRejects(ctx context.Context, store *Store, actor string, stdout io.Writer) error {
	rejects, err := store.ListRejects(ctx)
	if err != nil {
		return err
	}
	if len(rejects) == 0 {
		_, err := fmt.Fprintln(stdout, "total=0")
		return err
	}
	if err := store.RecordRetry(ctx, actor, len(rejects)); err != nil {
		return err
	}
	failed := 0
	for _, r := range rejects {
		result, err := store.RetryReject(ctx, r.RejectID)
		switch {
		case errors.Is(err, ErrRejectGone):
			// Người khác vừa xử lý xong cùng lúc: không phải lỗi.
			_, err = fmt.Fprintf(stdout, "reject=%s result=gone\n", r.RejectID)
		case err != nil:
			failed++
			// %q vì thông điệp của PostgreSQL có thể kèm một đoạn giá trị trong bản
			// tin, kể cả ký tự điều khiển terminal. Lý do chỉ in ra màn hình của
			// người vận hành, không vào log của dịch vụ.
			_, err = fmt.Fprintf(stdout, "reject=%s result=failed reason=%q\n", r.RejectID, err)
		default:
			_, err = fmt.Fprintf(stdout, "reject=%s result=%s\n", r.RejectID, result)
		}
		if err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(stdout, "total=%d failed=%d\n", len(rejects), failed); err != nil {
		return err
	}
	if failed > 0 {
		return fmt.Errorf("còn %d bản ghi chưa xử lý được", failed)
	}
	return nil
}
