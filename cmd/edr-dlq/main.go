// Lệnh edr-dlq là công cụ vận hành DLQ của Event normalize (04.3 mục 11.4
// "Topic lỗi"; 06.4 mục 3; ticket 07 Phase 2): thống kê, xem, chạy thử và
// phát lại có kiểm toán. Là công cụ dòng lệnh cho người vận hành, không phải
// service: không có cổng nào, không chạy nền, không có tuyến qua Web Console.
//
// Cấu hình qua biến môi trường EDR_DLQ_KAFKA_BROKERS và EDR_DLQ_DATABASE_URL
// (xem internal/dlq.OptionsFromEnv). Lệnh con: migrate, stats, show, replay,
// rewind, audit-flush (xem internal/dlq.Command).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/dlq"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

// main chạy một lệnh con; lỗi in ra stderr và thoát mã 1.
func main() {
	// Ctrl+C hay docker stop huỷ lần đọc hoặc phát lại đang chạy; phát lại
	// dừng giữa chừng vẫn ghi dòng kiểm toán kết thúc.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	args := os.Args[1:]
	opts := dlq.OptionsFromEnv()
	var err error
	// Job migration chỉ dùng PostgreSQL, nên không nhận bí mật Redpanda.
	if len(args) > 0 && args[0] != "migrate" {
		opts.KafkaOptions, err = storetls.KafkaOptionsFromEnv()
	}
	if err == nil {
		err = dlq.Command(ctx, opts, args, os.Stdout)
	}
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "edr-dlq:", err)
		os.Exit(1)
	}
}
