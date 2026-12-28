package siem

import (
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// unacked trả số byte trong hàng gửi của socket: chưa gửi, hoặc đã gửi mà TCP đầu kia chưa
// ACK, kể cả FIN. 0 nghĩa là đầu kia đã nhận đủ. Trả lỗi khi socket đã hỏng, ví dụ vừa
// nhận RST.
func unacked(conn *net.TCPConn) (int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var pending int
	var failed error
	if err := raw.Control(func(fd uintptr) {
		pending, failed = unix.IoctlGetInt(int(fd), unix.SIOCOUTQ) // #nosec G115 -- fd nhỏ.
		if failed != nil {
			return
		}
		// Xem sau hàng gửi: RST dọn trống hàng, chỉ lỗi của socket còn cho biết.
		code, err := unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_ERROR) // #nosec G115 -- fd nhỏ.
		switch {
		case err != nil:
			failed = err
		case code != 0:
			failed = syscall.Errno(code)
		}
	}); err != nil {
		return 0, err
	}
	return pending, failed
}
