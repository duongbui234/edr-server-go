// Lệnh edr-package là công cụ của bên phát hành (LLD 06.20 mục 4.5): sinh khoá
// ký, đóng gói, ký thêm, xem và kiểm một tệp .edrpkg. Chạy ở máy của bên phát
// hành, không phải container và không chạy trên server, vì khoá bí mật không bao
// giờ được nằm trên server (ADR 0018).
//
// Lệnh con: keygen, build, sign, inspect, verify (xem internal/packagetool.Command).
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/duongbui234/edr-server-go/internal/packagetool"
)

// main chạy một lệnh con; lỗi in ra stderr và thoát mã 1, để script của bên phát
// hành dừng lại ngay khi một gói không đạt.
func main() {
	if err := packagetool.Command(os.Args[1:], time.Now(), os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "edr-package:", err)
		os.Exit(1)
	}
}
