package outbound

import (
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// setUserTimeout đặt TCP_USER_TIMEOUT: dữ liệu đã gửi mà không được ACK quá d, hoặc cửa sổ
// nhận của đầu kia bằng 0 quá d, thì hệ điều hành cắt kết nối và lần đọc, ghi kế tiếp trả
// lỗi. Không có nó, một đầu nhận biến mất không chào giữ kết nối "sống" hàng phút.
//
// raw là socket sắp nối, d là hạn; trả lỗi khi hệ điều hành từ chối.
func setUserTimeout(raw syscall.RawConn, d time.Duration) error {
	var failed error
	if err := raw.Control(func(fd uintptr) {
		failed = unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_USER_TIMEOUT, int(d.Milliseconds())) // #nosec G115 -- fd nhỏ.
	}); err != nil {
		return err
	}
	return failed
}
