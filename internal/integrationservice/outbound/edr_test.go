// Test trong gói: chỉ từ đây mới thay được lớp dải cố định (EDRPolicy.fixed). Bài thử
// phải thấy được ở phía đích, mà test chỉ mở được bộ nhận trên loopback, dải mà lớp
// đó luôn chặn.
package outbound

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
)

// logger ghi log của chính sách vào đầu ra của test.
func logger(t *testing.T) *slog.Logger { return slog.New(slog.NewTextHandler(t.Output(), nil)) }

// serverTLS dựng cấu hình máy chủ của bộ nhận từ một chứng chỉ.
func serverTLS(leaf tlstest.Leaf) *tls.Config {
	return &tls.Config{Certificates: []tls.Certificate{leaf.TLS}, MinVersion: tls.VersionTLS12}
}

// everything là lớp dải cố định giả: cho mọi địa chỉ, để còn lại đúng phần mạng EDR.
type everything struct{}

// Check cho mọi địa chỉ.
func (everything) Check(netip.Addr) error { return nil }

// Mạng giả của một lần cài, dựng trên 127.0.0.0/8 để test mở được bộ nhận ở mọi đích:
//
//   - backend 127.0.1.0/24: dịch vụ ở .5, PostgreSQL ở .2.
//   - data 127.0.2.0/24: dịch vụ ở .5, Redpanda ở .2.
//   - mạng của tổ chức 127.0.3.0/24: dịch vụ ở .5, SIEM ở .9.
//
// Gateway mặc định là 127.0.4.254; Web Console ở 127.0.5.7; dải khai thêm 127.0.6.0/24.
func testNetwork(t *testing.T, names map[string][]netip.Addr) EDRNetwork {
	t.Helper()
	all := map[string][]netip.Addr{
		"postgres":      {netip.MustParseAddr("127.0.1.2")},
		"redpanda":      {netip.MustParseAddr("127.0.2.2")},
		"edr.corp.test": {netip.MustParseAddr("127.0.5.7")},
	}
	for name, addresses := range names {
		all[name] = addresses
	}
	return EDRNetwork{
		StoreHosts:  []string{"postgres", "redpanda"},                      // Như cấu hình của dịch vụ.
		ConsoleHost: "edr.corp.test",                                       // Host của EDR_API_GATEWAY_ORIGIN.
		Extra:       []netip.Prefix{netip.MustParsePrefix("127.0.6.0/24")}, // EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS.
		Resolver:    tlstest.NewResolver(func(name string) []netip.Addr { return all[name] }),
		Cards: func() ([]netip.Prefix, error) { // Địa chỉ của tiến trình kèm dải của từng card.
			return []netip.Prefix{
				netip.MustParsePrefix("127.0.1.5/24"),
				netip.MustParsePrefix("127.0.2.5/24"),
				netip.MustParsePrefix("127.0.3.5/24"),
			}, nil
		},
		Gateways: func() ([]netip.Addr, error) { return []netip.Addr{netip.MustParseAddr("127.0.4.254")}, nil },
		Log:      logger(t),
	}
}

// receivers mở một bộ nhận trên mỗi địa chỉ, tất cả cùng một cổng, như một tên trả
// nhiều IP. Trả cổng và bộ nhận theo địa chỉ.
func receivers(t *testing.T, config *tls.Config, addresses ...string) (uint16, map[string]*tlstest.Receiver) {
	t.Helper()
	out := map[string]*tlstest.Receiver{}
	var port uint16 // 0 ở lần đầu: hệ điều hành chọn cổng trống.
	for _, address := range addresses {
		out[address] = tlstest.NewReceiverAt(t, netip.AddrPortFrom(netip.MustParseAddr(address), port).String(), config, tlstest.CloseCleanly)
		port = out[address].Port
	}
	return port, out
}

// TestEDRPolicyNeverReachesTheEDRNetworkOrServer: tên hay IP trỏ vào mạng container của
// EDR, địa chỉ máy chủ EDR, hay dải khai thêm đều bị chặn lúc nối, và bộ nhận đứng ở
// đó không thấy kết nối nào. Địa chỉ khác trên mạng của tổ chức vẫn nối được.
func TestEDRPolicyNeverReachesTheEDRNetworkOrServer(t *testing.T) {
	t.Parallel()
	ca := tlstest.NewCA(t, "CA thử")
	blocked := []struct {
		name    string // Vì sao bị chặn.
		host    string // Địa chỉ đã khai.
		address string // Địa chỉ thật mà host trỏ tới.
	}{
		{name: "tên của PostgreSQL", host: "postgres", address: "127.0.1.2"},
		{name: "tên của Redpanda", host: "redpanda", address: "127.0.2.2"},
		{name: "container khác trên mạng backend", host: "127.0.1.77", address: "127.0.1.77"},
		{name: "đầu .1 của mạng data", host: "127.0.2.1", address: "127.0.2.1"},
		{name: "đầu .1 của mạng tổ chức", host: "127.0.3.1", address: "127.0.3.1"},
		{name: "địa chỉ của chính tiến trình", host: "127.0.3.5", address: "127.0.3.5"},
		{name: "gateway mặc định", host: "127.0.4.254", address: "127.0.4.254"},
		{name: "địa chỉ Web Console", host: "127.0.5.7", address: "127.0.5.7"},
		{name: "dải khai thêm", host: "127.0.6.20", address: "127.0.6.20"},
		{name: "IPv4 của PostgreSQL viết trong IPv6", host: "::ffff:127.0.1.2", address: "127.0.1.2"},
	}
	for _, tt := range blocked {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			policy := NewEDRPolicy(testNetwork(t, nil))
			policy.fixed = everything{}
			dialer := NewDialer(policy)
			dialer.Resolver = policy.network.Resolver
			port, at := receivers(t, serverTLS(ca.Issue(t, "siem", []string{"postgres", "redpanda"})), tt.address)
			_, err := dialer.Dial(t.Context(), Target{Host: tt.host, Port: port, RootCAs: ca.Pool()})
			require.Equal(t, contract.CodeAddressBlocked, Code(err), "%v", err)
			require.Zero(t, at[tt.address].Accepted())
		})
	}
	t.Run("IP khác trên mạng của tổ chức vẫn nối được", func(t *testing.T) {
		t.Parallel()
		policy := NewEDRPolicy(testNetwork(t, nil))
		policy.fixed = everything{}
		port, at := receivers(t, serverTLS(ca.Issue(t, "siem", []string{"127.0.3.9"})), "127.0.3.9")
		conn, err := NewDialer(policy).Dial(context.Background(), Target{Host: "127.0.3.9", Port: port, RootCAs: ca.Pool()})
		require.NoError(t, err)
		require.NoError(t, conn.Close())
		require.Equal(t, 1, at["127.0.3.9"].Accepted())
	})
}

// switchable là câu trả lời DNS đổi được giữa hai lần nối.
type switchable struct {
	mu      sync.Mutex
	answers map[string][]netip.Addr // Tên → địa chỉ hiện tại.
}

// lookup trả địa chỉ hiện tại của name.
func (s *switchable) lookup(name string) []netip.Addr {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.answers[name]
}

// set đổi địa chỉ của name.
func (s *switchable) set(name string, addresses ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var parsed []netip.Addr
	for _, address := range addresses {
		parsed = append(parsed, netip.MustParseAddr(address))
	}
	s.answers[name] = parsed
}

// allowOnly là lớp dải cố định thật, trừ đúng một địa chỉ đóng vai SIEM của tổ chức.
type allowOnly struct{ address netip.Addr }

// Check cho address; địa chỉ khác theo FixedPolicy.
func (a allowOnly) Check(ip netip.Addr) error {
	if ip == a.address {
		return nil
	}
	return FixedPolicy{}.Check(ip)
}

// TestEDRPolicyBlocksANameThatMovesAfterItWasSaved: tên trỏ tới SIEM của tổ chức lúc
// khai rồi đổi sang địa chỉ bị chặn (06.22 mục 4.2, Q29). Không kết nối nào tới đích
// mới.
func TestEDRPolicyBlocksANameThatMovesAfterItWasSaved(t *testing.T) {
	t.Parallel()
	ca := tlstest.NewCA(t, "CA thử")
	dns := &switchable{answers: map[string][]netip.Addr{}}
	dns.set("siem.corp.test", "127.0.3.9")
	policy := NewEDRPolicy(testNetwork(t, nil))
	policy.fixed = allowOnly{address: netip.MustParseAddr("127.0.3.9")}

	port, at := receivers(t, serverTLS(ca.Issue(t, "siem", []string{"siem.corp.test"})), "127.0.3.9", "127.0.0.1", "127.0.1.2", "::1")
	dialer := NewDialer(policy)
	dialer.Resolver = tlstest.NewResolver(dns.lookup)
	target := Target{Host: "siem.corp.test", Port: port, RootCAs: ca.Pool()}
	conn, err := dialer.Dial(t.Context(), target)
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	for _, moved := range []string{"127.0.0.1", "::1", "::ffff:127.0.0.1", "169.254.169.254", "::ffff:169.254.169.254", "fe80::1", "127.0.1.2"} {
		dns.set("siem.corp.test", moved)
		_, err := dialer.Dial(t.Context(), target)
		require.Equal(t, contract.CodeAddressBlocked, Code(err), "%s: %v", moved, err)
	}
	for _, address := range []string{"127.0.0.1", "127.0.1.2", "::1"} {
		require.Zero(t, at[address].Accepted(), address)
	}
	require.Equal(t, 1, at["127.0.3.9"].Accepted())
}

// TestEDRPolicyNeverDialsABlockedAddressOfAName: tên trả nhiều IP, một IP bị chặn thì
// chỉ IP được phép được nối. Đổi vai hai địa chỉ để địa chỉ bị chặn có lượt đứng đầu
// danh sách.
func TestEDRPolicyNeverDialsABlockedAddressOfAName(t *testing.T) {
	t.Parallel()
	ca := tlstest.NewCA(t, "CA thử")
	config := serverTLS(ca.Issue(t, "siem", []string{"siem.corp.test"}))
	for _, tt := range []struct {
		name    string // Tên ca.
		blocked string // IP nằm trong dải khai thêm.
		allowed string // IP của tổ chức.
	}{
		{name: "IP thấp bị chặn", blocked: "127.0.3.8", allowed: "127.0.3.9"},
		{name: "IP cao bị chặn", blocked: "127.0.3.9", allowed: "127.0.3.8"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			network := testNetwork(t, nil)
			network.Extra = []netip.Prefix{netip.MustParsePrefix(tt.blocked + "/32")}
			policy := NewEDRPolicy(network)
			policy.fixed = everything{}
			port, at := receivers(t, config, tt.blocked, tt.allowed)
			dialer := NewDialer(policy)
			dialer.Resolver = tlstest.NewResolver(func(string) []netip.Addr {
				return []netip.Addr{netip.MustParseAddr("127.0.3.8"), netip.MustParseAddr("127.0.3.9")}
			})
			conn, err := dialer.Dial(t.Context(), Target{Host: "siem.corp.test", Port: port, RootCAs: ca.Pool()})
			require.NoError(t, err)
			require.NoError(t, conn.Close())
			require.Zero(t, at[tt.blocked].Accepted())
			require.Equal(t, 1, at[tt.allowed].Accepted())
		})
	}
}

// TestEDRPolicyRefusesEverythingUntilItKnowsTheNetwork: chưa phân giải được một kho,
// hay kho ở ngoài mọi card, thì không nối đi đâu (POLICY_UNREADY). Lần nối sau thử lại.
func TestEDRPolicyRefusesEverythingUntilItKnowsTheNetwork(t *testing.T) {
	t.Parallel()
	ca := tlstest.NewCA(t, "CA thử")
	config := serverTLS(ca.Issue(t, "siem", []string{"127.0.3.9"}))
	cases := []struct {
		name   string                                     // Vì sao chưa nhận ra được.
		spoil  func(network *EDRNetwork, dns *switchable) // Làm hỏng.
		repair func(dns *switchable)                      // Sửa lại mà không dựng lại chính sách; nil: không sửa được.
	}{
		{
			name:   "một kho chưa phân giải được",
			spoil:  func(_ *EDRNetwork, dns *switchable) { dns.set("redpanda") },
			repair: func(dns *switchable) { dns.set("redpanda", "127.0.2.2") },
		},
		{
			name:   "IP của kho ngoài mọi card",
			spoil:  func(_ *EDRNetwork, dns *switchable) { dns.set("redpanda", "198.51.100.7") },
			repair: func(dns *switchable) { dns.set("redpanda", "127.0.2.2") },
		},
		{
			name: "không đọc được card mạng",
			spoil: func(network *EDRNetwork, _ *switchable) {
				network.Cards = func() ([]netip.Prefix, error) { return nil, errors.New("hỏng") }
			},
		},
		{
			name: "không đọc được bảng định tuyến",
			spoil: func(network *EDRNetwork, _ *switchable) {
				network.Gateways = func() ([]netip.Addr, error) { return nil, errors.New("hỏng") }
			},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dns := &switchable{answers: map[string][]netip.Addr{}}
			dns.set("postgres", "127.0.1.2")
			dns.set("redpanda", "127.0.2.2")
			network := testNetwork(t, nil)
			network.Resolver = tlstest.NewResolver(dns.lookup)
			tt.spoil(&network, dns)
			policy := NewEDRPolicy(network)
			policy.fixed = everything{}
			port, at := receivers(t, config, "127.0.3.9")
			dialer := NewDialer(policy)
			target := Target{Host: "127.0.3.9", Port: port, RootCAs: ca.Pool()}

			_, err := dialer.Dial(t.Context(), target)
			require.Equal(t, contract.CodePolicyUnready, Code(err), "%v", err)
			require.Equal(t, contract.CodePolicyUnready, Code(policy.Check(netip.MustParseAddr("127.0.3.9"))), "Check cũng từ chối")
			require.Zero(t, at["127.0.3.9"].Accepted())

			if tt.repair == nil {
				return
			}
			tt.repair(dns)
			conn, err := dialer.Dial(t.Context(), target)
			require.NoError(t, err)
			require.NoError(t, conn.Close())
		})
	}
}

// TestEDRPolicyKeepsWorkingWithoutTheConsoleName: tên Web Console không có trong DNS
// thì bỏ phần đó, mạng EDR vẫn bị chặn và SIEM vẫn nối được. Kho ở loopback (chạy
// ngoài Compose) không cần nằm trong dải card nào.
func TestEDRPolicyKeepsWorkingWithoutTheConsoleName(t *testing.T) {
	t.Parallel()
	network := testNetwork(t, nil)
	network.ConsoleHost = "khong-co.corp.test"
	network.StoreHosts = []string{"127.0.0.1", "postgres"}
	policy := NewEDRPolicy(network)
	require.NoError(t, policy.Prepare(t.Context()))
	require.NoError(t, policy.Check(netip.MustParseAddr("10.20.30.40")))
	require.Error(t, policy.Check(netip.MustParseAddr("127.0.1.2")))
}

// TestEDRPolicyDoesNotKeepAHalfDoneDetection: huỷ giữa lúc đang phân giải (dịch vụ đang dừng,
// lời gọi hết hạn) thì không lưu gì. Lưu phần làm dở thì địa chỉ của Web Console không bao giờ
// bị chặn nữa.
func TestEDRPolicyDoesNotKeepAHalfDoneDetection(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	console := netip.MustParseAddr("127.0.5.7")
	var interrupt atomic.Bool // true: lời hỏi tên Console huỷ luôn việc nhận ra mạng.
	interrupt.Store(true)
	network := testNetwork(t, nil)
	network.Resolver = tlstest.NewResolver(func(name string) []netip.Addr {
		switch name {
		case "postgres":
			return []netip.Addr{netip.MustParseAddr("127.0.1.2")}
		case "redpanda":
			return []netip.Addr{netip.MustParseAddr("127.0.2.2")}
		case "edr.corp.test":
			if interrupt.Load() {
				cancel()
				return nil
			}
			return []netip.Addr{console}
		}
		return nil
	})
	policy := NewEDRPolicy(network)
	policy.fixed = everything{} // Mạng giả nằm trên loopback, dải cố định sẽ chặn hết.

	require.ErrorIs(t, policy.Prepare(ctx), context.Canceled)
	require.Equal(t, contract.CodePolicyUnready, Code(policy.Check(console)))

	interrupt.Store(false)
	require.NoError(t, policy.Prepare(t.Context()))
	require.ErrorContains(t, policy.Check(console), "thuộc EDR Server")
}

// TestEDRPolicyKeepsTheOrganisationReachable: với mạng như trong Compose, IP nội bộ của
// tổ chức vẫn được; mạng container, máy chủ EDR và dạng IPv6 của chúng thì không.
func TestEDRPolicyKeepsTheOrganisationReachable(t *testing.T) {
	t.Parallel()
	policy := NewEDRPolicy(EDRNetwork{
		StoreHosts: []string{"172.18.0.3", "172.19.0.2"}, // PostgreSQL, Redpanda.
		Extra:      []netip.Prefix{netip.MustParsePrefix("172.30.243.0/24")},
		Cards: func() ([]netip.Prefix, error) {
			return []netip.Prefix{
				netip.MustParsePrefix("127.0.0.1/8"), netip.MustParsePrefix("172.18.0.5/16"),
				netip.MustParsePrefix("172.19.0.5/16"), netip.MustParsePrefix("172.20.0.5/16"),
				netip.MustParsePrefix("fd00:18::5/64"),
			}, nil
		},
		Gateways: func() ([]netip.Addr, error) { return []netip.Addr{netip.MustParseAddr("172.18.0.1")}, nil },
		Log:      logger(t),
	})
	require.NoError(t, policy.Prepare(t.Context()))
	for _, address := range []string{
		"172.18.0.3", "172.18.200.1", "172.19.0.2", "172.20.0.1", "172.20.0.5", "172.30.243.1", "172.30.243.20",
		"::ffff:172.18.0.3", "64:ff9b::ac12:3", "2002:ac12:3::1", "fd00:18::5", "fd00:18::1",
		"127.0.0.1", "169.254.169.254", "::1", "fe80::1", "::ffff:127.0.0.1",
	} {
		err := policy.Check(netip.MustParseAddr(address))
		require.Error(t, err, address)
		var coded *Error
		require.NotErrorAs(t, err, &coded, address) // Bị chặn, không phải chưa sẵn sàng.
	}
	for _, address := range []string{"10.0.0.5", "172.20.0.9", "172.31.0.10", "192.168.1.10", "203.0.113.9", "fd12:3456::1", "fd00:18:0:1::7"} {
		require.NoError(t, policy.Check(netip.MustParseAddr(address)), address)
	}
}

// TestRouteTablesYieldDefaultGateways đọc đúng khuôn hai bảng định tuyến của Linux:
// chỉ lấy gateway của tuyến mặc định.
func TestRouteTablesYieldDefaultGateways(t *testing.T) {
	t.Parallel()
	// Cột Gateway là số 32 bit theo thứ tự byte của máy: 010012AC trên x86 là 172.18.0.1.
	got, err := gateways4(strings.NewReader("Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"eth0\t00000000\t010012AC\t0003\t0\t0\t0\t00000000\t0\t0\t0\n" +
		"eth0\t000012AC\t00000000\t0001\t0\t0\t0\t0000FFFF\t0\t0\t0\n" +
		"eth1\t000014AC\t010014AC\t0003\t0\t0\t0\t0000FFFF\t0\t0\t0\n"))
	require.NoError(t, err)
	require.Equal(t, []netip.Addr{netip.MustParseAddr("172.18.0.1")}, got)

	got, err = gateways6(strings.NewReader(
		"00000000000000000000000000000000 00 00000000000000000000000000000000 00 fd000018000000000000000000000001 00000400 00000001 00000000 00000003     eth0\n" +
			"fd000018000000000000000000000000 40 00000000000000000000000000000000 00 00000000000000000000000000000000 00000100 00000001 00000000 00000001     eth0\n" +
			"00000000000000000000000000000000 00 00000000000000000000000000000000 00 00000000000000000000000000000000 ffffffff 00000001 00000000 00200200       lo\n"))
	require.NoError(t, err)
	require.Equal(t, []netip.Addr{netip.MustParseAddr("fd00:18::1")}, got)
}

// TestThisMachineNetworkIsReadable: card mạng và bảng định tuyến thật của máy chạy test
// đọc được, và loopback có trong đó.
func TestThisMachineNetworkIsReadable(t *testing.T) {
	t.Parallel()
	cards, err := machineCards()
	require.NoError(t, err)
	require.Contains(t, cards, netip.MustParsePrefix("127.0.0.1/8"))
	_, err = machineGateways()
	require.NoError(t, err)
}
