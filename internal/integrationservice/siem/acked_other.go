//go:build !linux

package siem

import "net"

// unacked không hỏi được ngoài Linux nên coi như đã nhận đủ: dịch vụ chỉ chạy trong
// container Linux. Bản này để gói vẫn biên dịch được trên máy phát triển khác.
func unacked(*net.TCPConn) (int, error) { return 0, nil }
