package outbound

import (
	"fmt"
	"net/netip"
)

// Policy quyết định có được nối tới một địa chỉ IP hay không. Dialer hỏi nó ngay lúc
// nối, trên địa chỉ thật đã phân giải, nên tên miền đổi IP sau lúc lưu vẫn bị chặn
// (LLD 06.22 mục 4.2). Dịch vụ dùng EDRPolicy; test tiêm chính sách cho phép loopback
// để chạy máy chủ TLS trong tiến trình test. Không biến môi trường nào thay được chính
// sách.
type Policy interface {
	// Check trả nil khi được nối tới ip, lỗi khi bị chặn. Lỗi thường thành mã
	// ADDRESS_BLOCKED; *Error thì giữ mã của nó.
	Check(ip netip.Addr) error
}

// FixedPolicy chặn những dải không bao giờ là đích của một SIEM, máy chủ thư hay nguồn
// IoC: chính máy này (loopback), địa chỉ tự gán của đoạn mạng (link-local, nơi máy ảo
// đám mây đặt dịch vụ metadata chứa khoá), multicast và dải dành riêng. IP mạng nội bộ
// của tổ chức vẫn được nối.
//
// Đây chỉ là phần biết trước khi cài: mạng container của EDR và địa chỉ máy chủ EDR do
// EDRPolicy chặn thêm, nên dịch vụ chạy thật không dùng riêng FixedPolicy.
type FixedPolicy struct{}

// blockedRanges là các dải cố định của mục 4.2.
var blockedRanges = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),         // "Mạng này"; 0.0.0.0 trên Linux nghĩa là chính máy này.
	netip.MustParsePrefix("127.0.0.0/8"),       // Loopback IPv4.
	netip.MustParsePrefix("169.254.0.0/16"),    // Link-local, gồm 169.254.169.254 (metadata máy ảo).
	netip.MustParsePrefix("224.0.0.0/4"),       // Multicast.
	netip.MustParsePrefix("240.0.0.0/4"),       // Dành riêng, gồm broadcast 255.255.255.255.
	netip.MustParsePrefix("::/128"),            // Địa chỉ chưa xác định.
	netip.MustParsePrefix("::1/128"),           // Loopback IPv6.
	netip.MustParsePrefix("fe80::/10"),         // Link-local IPv6.
	netip.MustParsePrefix("ff00::/8"),          // Multicast IPv6.
	netip.MustParsePrefix("fd00:ec2::254/128"), // Metadata của máy ảo đám mây qua IPv6.
}

// Các dạng IPv6 mang một địa chỉ IPv4 bên trong: phải lấy IPv4 ra kiểm lại, nếu không
// "::ffff:127.0.0.1" lách được dải 127.0.0.0/8.
var (
	mapped     = netip.MustParsePrefix("::ffff:0:0/96") // IPv4 trong dạng IPv6.
	compatible = netip.MustParsePrefix("::/96")         // Dạng cũ IPv4-compatible.
	nat64      = netip.MustParsePrefix("64:ff9b::/96")  // NAT64: IPv6 chuyển sang IPv4.
	sixToFour  = netip.MustParsePrefix("2002::/16")     // 6to4: IPv4 nằm ở byte 2 tới 5.
)

// Check trả lỗi khi ip rỗng, có vùng ("%eth0") hoặc nằm trong một dải cố định.
// netip.Prefix.Contains trả false với địa chỉ có vùng, nên phải từ chối trước khi so dải.
func (FixedPolicy) Check(ip netip.Addr) error {
	if !ip.IsValid() || ip.Zone() != "" {
		return fmt.Errorf("địa chỉ không dùng được: %q", ip.String())
	}
	if blocked(ip) {
		return fmt.Errorf("địa chỉ %s thuộc dải bị chặn", ip)
	}
	if inner, ok := embeddedIPv4(ip); ok && blocked(inner) {
		return fmt.Errorf("địa chỉ %s chứa IPv4 bị chặn %s", ip, inner)
	}
	return nil
}

// blocked cho biết ip có nằm trong một dải cố định hay không.
func blocked(ip netip.Addr) bool {
	for _, prefix := range blockedRanges {
		if prefix.Contains(ip) { // Contains trả false khi khác họ IPv4/IPv6.
			return true
		}
	}
	return false
}

// embeddedIPv4 trả địa chỉ IPv4 nằm trong một địa chỉ IPv6 thuộc các dạng chuyển đổi;
// ok=false khi ip không thuộc dạng nào.
func embeddedIPv4(ip netip.Addr) (netip.Addr, bool) {
	if !ip.Is6() {
		return netip.Addr{}, false
	}
	bytes := ip.As16()
	switch {
	case mapped.Contains(ip), compatible.Contains(ip), nat64.Contains(ip):
		return netip.AddrFrom4([4]byte(bytes[12:16])), true // IPv4 ở bốn byte cuối.
	case sixToFour.Contains(ip):
		return netip.AddrFrom4([4]byte(bytes[2:6])), true // IPv4 ngay sau "2002:".
	}
	return netip.Addr{}, false
}
