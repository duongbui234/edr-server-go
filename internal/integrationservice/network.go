package integrationservice

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
)

// Phần cấu hình mà chính sách địa chỉ cần (06.22 mục 4.2). Luật chặn nằm cả ở gói
// outbound; đây chỉ đọc biến môi trường thành đầu vào của nó.

// addressRules đọc hai biến quyết định địa chỉ nào bị chặn thêm. Trả EDRNetwork mới có
// Extra và ConsoleHost; Run điền phần còn lại.
//
// Trả lỗi nêu tên biến khi một dải không phải CIDR, hoặc viết IPv4 trong dạng IPv6
// (dải đó không khớp địa chỉ nào lúc nối), hoặc origin không có tên máy.
func (cfg Config) addressRules() (outbound.EDRNetwork, error) {
	var network outbound.EDRNetwork
	for _, text := range cfg.BlockedCIDRs {
		text = strings.TrimSpace(text)
		if text == "" { // Compose ghép dải ingress với biến của người vận hành, biến rỗng để lại dấu phẩy.
			continue
		}
		prefix, err := netip.ParsePrefix(text)
		if err != nil || prefix.Addr().Is4In6() {
			return outbound.EDRNetwork{}, fmt.Errorf("EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS phải là các dải CIDR cách nhau bằng dấu phẩy, IPv4 viết dạng IPv4: %q sai", text)
		}
		network.Extra = append(network.Extra, prefix)
	}
	if cfg.ConsoleOrigin != "" {
		origin, err := url.Parse(cfg.ConsoleOrigin)
		if err != nil || origin.Hostname() == "" {
			return outbound.EDRNetwork{}, errors.New("EDR_API_GATEWAY_ORIGIN phải là địa chỉ có tên máy, ví dụ https://edr.example")
		}
		network.ConsoleHost = origin.Hostname() // Bỏ cổng và ngoặc vuông của IPv6.
	}
	return network, nil
}

// storeHosts trả host của PostgreSQL (mọi host trong chuỗi kết nối) và của từng broker
// Redpanda, không trùng. Mạng chứa IP của chúng là mạng của EDR.
//
// Tham số:
//   - databaseURL: EDR_INTEGRATION_SERVICE_DATABASE_URL.
//   - brokers:     EDR_INTEGRATION_SERVICE_KAFKA_BROKERS, mỗi phần tử là "host:cổng"
//     hoặc chỉ host.
//
// Trả lỗi khi không đọc được chuỗi kết nối.
func storeHosts(databaseURL string, brokers []string) ([]string, error) {
	db, err := pgconn.ParseConfig(databaseURL) // Cùng cách đọc với driver; lỗi của nó đã che mật khẩu.
	if err != nil {
		return nil, fmt.Errorf("đọc chuỗi kết nối PostgreSQL: %w", err)
	}
	all := []string{db.Host}
	for _, fallback := range db.Fallbacks { // Các host khác của chuỗi nhiều máy chủ.
		all = append(all, fallback.Host)
	}
	for _, broker := range brokers {
		broker = strings.TrimSpace(broker)
		host, _, err := net.SplitHostPort(broker)
		if err != nil { // Không ghi cổng: cả chuỗi là host.
			host = strings.Trim(broker, "[]")
		}
		all = append(all, host)
	}
	var hosts []string
	for _, host := range all {
		// Đường dẫn là socket Unix: không đi qua mạng nào.
		if host != "" && !strings.HasPrefix(host, "/") && !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	return hosts, nil
}
