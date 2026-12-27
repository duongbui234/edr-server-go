//go:build !linux

package outbound

import (
	"syscall"
	"time"
)

// setUserTimeout không làm gì ngoài Linux: dịch vụ chỉ chạy trong container Linux. Bản này
// để gói vẫn biên dịch được trên máy phát triển khác.
func setUserTimeout(syscall.RawConn, time.Duration) error { return nil }
