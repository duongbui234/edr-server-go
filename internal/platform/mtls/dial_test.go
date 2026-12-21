package mtls

import "testing"

// TestDialRejectsAddressWithoutHostPort kiểm Dial từ chối ngay lúc khởi động
// địa chỉ nội bộ sai dạng. Dial nối "passthrough:///" + addr, nên một địa chỉ
// thiếu cổng hay đã mang scheme (dns:///…) không lỗi khi tạo client mà chỉ lỗi
// ở lời gọi đầu tiên, khi dịch vụ đã báo sẵn sàng.
func TestDialRejectsAddressWithoutHostPort(t *testing.T) {
	t.Parallel()
	// Identity rỗng đủ cho test: Dial kiểm địa chỉ trước khi dùng chứng chỉ.
	id := &Identity{}
	for _, addr := range []string{
		"",                             // Biến môi trường để trống.
		"agent-management",             // Thiếu cổng.
		":8080",                        // Thiếu tên dịch vụ.
		"agent-management:",            // Thiếu số cổng.
		"dns:///agent-management:8080", // Đã có scheme: passthrough sẽ coi cả chuỗi là địa chỉ.
	} {
		if conn, err := id.Dial(addr, AgentManagement); err == nil {
			_ = conn.Close()
			t.Errorf("Dial(%q) phải lỗi", addr)
		}
	}
	conn, err := id.Dial("agent-management:8080", AgentManagement)
	if err != nil {
		t.Fatalf("Dial địa chỉ đúng dạng lỗi: %v", err)
	}
	_ = conn.Close()
}
