package apigateway

import (
	"fmt"
	"testing"
	"time"
)

// TestAdmitLoginChargesSourceBeforeTotal kiểm ngân sách đăng nhập theo giây:
// mỗi IP dùng tối đa loginsPerIPPerSecond lượt trước khi chạm tới ngân sách
// chung loginsPerSecond, nên một IP gửi rác không khoá được Administrator ở
// IP khác. Ngân sách chung vẫn là lớp chặn cuối; sang giây mới thì làm mới.
func TestAdmitLoginChargesSourceBeforeTotal(t *testing.T) {
	now := time.Unix(1000, 0)
	g := &gateway{now: func() time.Time { return now }}
	ip := func(i int) string { return fmt.Sprintf("192.0.2.%d", i) }
	for i := range loginsPerIPPerSecond {
		if !g.admitLogin(ip(1)) {
			t.Fatalf("lượt %d của IP 1 bị chặn", i+1)
		}
	}
	for range 5 {
		if g.admitLogin(ip(1)) {
			t.Fatal("IP 1 vượt trần theo IP vẫn được nhận")
		}
	}
	// Phần còn lại của ngân sách chung chia cho các IP khác.
	for i := range loginsPerSecond - loginsPerIPPerSecond {
		if !g.admitLogin(ip(2 + i)) {
			t.Fatalf("IP %d bị chặn sau khi IP 1 gửi quá trần", 2+i)
		}
	}
	if g.admitLogin(ip(200)) {
		t.Fatal("ngân sách chung không còn chặn khi đã đủ lượt")
	}
	now = now.Add(time.Second)
	if !g.admitLogin(ip(1)) {
		t.Fatal("sang giây mới IP 1 vẫn bị chặn")
	}
}
