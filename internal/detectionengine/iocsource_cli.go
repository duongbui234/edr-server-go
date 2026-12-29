package detectionengine

// Lệnh vận hành "edr-detection-engine ioc-source" (06.17 mục 21.7). Khôi phục Integration Service về bản sao cũ làm mất
// nguồn khai sau bản sao lưu, còn danh sách của nguồn vẫn ở đây: trang IoC không cho xoá, khai lại cùng tên thì bị từ
// chối, và nó chiếm trần của các nguồn tới khi hết hạn. Người vận hành dọn bằng lệnh này, đi cùng đường xoá, bia mộ và
// kiểm toán với việc xoá nguồn ở trang Tích hợp.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strconv"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// IocSourceUsage là cách dùng của lệnh, in khi gõ sai.
const IocSourceUsage = "dùng: edr-detection-engine ioc-source list | ioc-source delete <source_id>"

// ErrIocSourceUsage báo gõ sai lệnh ioc-source; main thoát mã 2.
var ErrIocSourceUsage = errors.New(IocSourceUsage)

// IocSourceCommand chạy "ioc-source list" hay "ioc-source delete <source_id>" trên database ở DatabaseEnv (role
// runtime là đủ), in kết quả ra stdout. args là phần sau "ioc-source". Trả ErrIocSourceUsage khi gõ sai, hoặc lỗi cấu
// hình, PostgreSQL hay kiểm toán.
func IocSourceCommand(ctx context.Context, args []string, stdout io.Writer) error {
	var source uuid.UUID
	switch {
	case len(args) == 1 && args[0] == "list":
	case len(args) == 2 && args[0] == "delete":
		id, err := uuid.Parse(args[1])
		if err != nil || id == uuid.Nil {
			return ErrIocSourceUsage
		}
		source = id
	default:
		return ErrIocSourceUsage
	}
	db, err := postgres.OpenFromEnv(ctx, DatabaseEnv)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()        // Lệnh sắp thoát, mọi giao dịch đã xong.
	book := ledger.New(db, ledger.Options{}) // Lệnh không ghi kết quả khớp nên không dùng tới các trần.
	lists, err := book.SourceLists(ctx)
	if err != nil {
		return err
	}
	if args[0] == "list" {
		for _, list := range lists {
			// Tên đi trong ngoặc kép: nó do người dùng đặt, có thể chứa khoảng trắng.
			if _, err := fmt.Fprintf(stdout, "%s\t%q\t%d\n", list.Source, list.Name, list.Entries); err != nil {
				return err
			}
		}
		return nil
	}
	// Từ chối ID không có danh sách: gõ nhầm mà báo xong thì người vận hành tưởng đã dọn.
	if !slices.ContainsFunc(lists, func(l ledger.SourceList) bool { return l.Source == source }) {
		return fmt.Errorf("không có danh sách của nguồn %s; xem bằng ioc-source list", source)
	}
	recorder := audit.New(Name, slog.New(slog.NewJSONHandler(os.Stderr, nil)), prometheus.NewRegistry())
	// Danh tính người vận hành là UID hiệu dụng của tiến trình, tiền tố "cli:" để phân biệt với người dùng Console.
	removed, err := book.DeleteSourceIocList(ctx, recorder, ledger.OperatorSourceActor("cli:"+strconv.Itoa(os.Geteuid())), source)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "đã xoá danh sách của nguồn %s: %d dòng\n", source, removed)
	return err
}
