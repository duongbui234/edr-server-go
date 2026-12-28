package outbound

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"sync/atomic"
	"time"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// detectTimeout là hạn phân giải tên khi nhận ra mạng EDR: một lần cho các kho, một
// lần cho tên Web Console. DNS của Docker trả lời tại chỗ; hạn này ngắn hơn
// connectTimeout để lần nối đầu còn báo được POLICY_UNREADY thay vì quá hạn nối.
const detectTimeout = 3 * time.Second

// EDRNetwork là thứ EDRPolicy cần để nhận ra mạng container của EDR và địa chỉ của
// máy chủ EDR (LLD 06.22 mục 4.2). Bốn trường sau cùng để nil là dùng của máy đang
// chạy; test tiêm bản giả.
type EDRNetwork struct {
	// StoreHosts: host của PostgreSQL và của từng broker Redpanda, lấy từ cấu hình của
	// dịch vụ. Dải card mạng nào chứa IP của chúng là mạng của EDR. Thiếu thì container
	// khác của EDR không bị chặn.
	StoreHosts []string
	// ConsoleHost: host trong EDR_API_GATEWAY_ORIGIN, để chặn IP của máy chủ EDR mà
	// người dùng gõ vào trình duyệt. Rỗng là bỏ qua.
	ConsoleHost string
	// Extra: dải khai thêm ở EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS, cho địa chỉ máy chủ
	// mà dịch vụ không tự nhận ra được (card mạng khác, mạng Docker khác).
	Extra []netip.Prefix
	// Resolver: phân giải các host ở trên; nil là của hệ thống.
	Resolver *net.Resolver
	// Cards: địa chỉ của tiến trình kèm dải của từng card mạng.
	Cards func() ([]netip.Prefix, error)
	// Gateways: các gateway mặc định của tiến trình.
	Gateways func() ([]netip.Addr, error)
	// Log: nơi báo đã nhận ra những dải nào và khi không phân giải được tên Web Console.
	Log *slog.Logger
}

// EDRPolicy là chính sách địa chỉ của dịch vụ chạy thật: các dải cố định của
// FixedPolicy, cộng mạng container của EDR, địa chỉ máy chủ EDR và dải khai thêm. Mọi
// loại kết nối (SIEM, sau này máy chủ thư và TAXII) dùng chung một giá trị.
//
// Chưa nhận ra được mạng EDR thì không địa chỉ nào được nối (POLICY_UNREADY). Việc
// nhận ra thử lại ở mỗi lần nối, tới khi được một lần thì giữ nguyên kết quả: mạng của
// container không đổi khi nó đang chạy. Nhiều goroutine dùng chung được.
type EDRPolicy struct {
	network EDRNetwork
	fixed   Policy // Luôn là FixedPolicy; chỉ test trong gói thay, để mở bộ nhận trên loopback.
	// blocked: mọi dải và địa chỉ của EDR; nil là chưa nhận ra.
	blocked atomic.Pointer[[]netip.Prefix]
}

// NewEDRPolicy dựng chính sách trên network. Chưa hỏi mạng nào: Prepare làm việc đó.
func NewEDRPolicy(network EDRNetwork) *EDRPolicy {
	if network.Resolver == nil {
		network.Resolver = net.DefaultResolver
	}
	if network.Cards == nil {
		network.Cards = machineCards
	}
	if network.Gateways == nil {
		network.Gateways = machineGateways
	}
	if network.Log == nil { // Quên gắn logger không được làm sập tiến trình lúc nhận ra mạng.
		network.Log = slog.Default()
	}
	return &EDRPolicy{network: network, fixed: FixedPolicy{}}
}

// Prepare nhận ra mạng EDR nếu chưa nhận ra. Dialer gọi trước mỗi lần nối; dịch vụ gọi
// một lần lúc khởi động để báo sớm.
//
// Huỷ ctx (dịch vụ đang dừng, lời gọi hết hạn) thì việc phân giải dừng ngay và không lưu
// gì, lần sau nhận ra lại từ đầu: kết quả dùng chung cho cả dịch vụ, lưu một kết quả làm
// dở thì phần chưa kịp phân giải bị bỏ qua mãi. Mỗi lần phân giải còn bị chặn bởi
// detectTimeout.
//
// Trả lỗi khi không đọc được card mạng hay bảng định tuyến, một kho chưa phân giải
// được, hoặc IP của kho không nằm trong dải card nào (loopback thì được, vì dải cố
// định đã chặn nó).
func (p *EDRPolicy) Prepare(ctx context.Context) error {
	if p.blocked.Load() != nil {
		return nil
	}
	blocked, err := p.detect(ctx)
	if err == nil {
		err = ctx.Err() // Tên Web Console không phân giải được chỉ ghi log: huỷ lúc đó phải thành lỗi ở đây.
	}
	if err != nil {
		return fmt.Errorf("chưa nhận ra mạng nội bộ của EDR: %w", err)
	}
	if p.blocked.CompareAndSwap(nil, &blocked) { // Hai lần nối cùng lúc: chỉ một lần ghi log.
		p.network.Log.InfoContext(ctx, "đã nhận ra mạng nội bộ của EDR", "blocked", blocked)
	}
	return nil
}

// Check trả nil khi được nối tới ip. Trả *Error mã POLICY_UNREADY khi chưa nhận ra
// mạng EDR; lỗi khác là địa chỉ bị chặn. Địa chỉ IPv6 mang một IPv4 bên trong được
// xét cả hai, nếu không "::ffff:<IP của PostgreSQL>" lách được.
func (p *EDRPolicy) Check(ip netip.Addr) error {
	blocked := p.blocked.Load()
	if blocked == nil {
		return &Error{Code: contract.CodePolicyUnready, Err: errors.New("chưa nhận ra mạng nội bộ của EDR")}
	}
	if err := p.fixed.Check(ip); err != nil {
		return err
	}
	forms := []netip.Addr{ip}
	if inner, ok := embeddedIPv4(ip); ok {
		forms = append(forms, inner)
	}
	for _, form := range forms {
		for _, prefix := range *blocked {
			if prefix.Contains(form) {
				return fmt.Errorf("địa chỉ %s thuộc EDR Server (dải %s)", ip, prefix)
			}
		}
	}
	return nil
}

// detect trả mọi dải và địa chỉ phải chặn ngoài dải cố định, theo bảng ở mục 4.2.
func (p *EDRPolicy) detect(ctx context.Context) ([]netip.Prefix, error) {
	cards, err := p.network.Cards()
	if err != nil {
		return nil, fmt.Errorf("đọc card mạng: %w", err)
	}
	gateways, err := p.network.Gateways()
	if err != nil {
		return nil, fmt.Errorf("đọc gateway mặc định: %w", err)
	}
	blocked := slices.Clone(p.network.Extra)
	for _, card := range cards {
		blocked = append(blocked, single(card.Addr())) // Địa chỉ của chính tiến trình.
		// Docker đặt đầu bridge trên máy chủ ở địa chỉ .1 của mỗi dải: qua đó tới được
		// mọi cổng máy chủ đang nghe. Dải chỉ có một địa chỉ thì không có .1.
		if first := card.Masked().Addr().Next(); card.Contains(first) {
			blocked = append(blocked, single(first))
		}
	}
	for _, gateway := range gateways {
		blocked = append(blocked, single(gateway))
	}

	call, cancel := context.WithTimeout(ctx, detectTimeout)
	defer cancel()
	for _, host := range p.network.StoreHosts {
		addresses, err := p.resolve(call, host)
		if err != nil {
			return nil, fmt.Errorf("phân giải kho %q: %w", host, err)
		}
		for _, address := range addresses {
			found := false
			for _, card := range cards {
				if card.Contains(address) {
					blocked, found = append(blocked, card.Masked()), true // Cả dải, gồm mọi container khác.
				}
			}
			// Kho ở ngoài mọi dải thì không biết mạng EDR là dải nào: không đoán.
			if !found && !address.IsLoopback() {
				return nil, fmt.Errorf("địa chỉ %s của kho %q không nằm trong dải của card mạng nào", address, host)
			}
		}
	}

	if host := p.network.ConsoleHost; host != "" {
		lookup, stop := context.WithTimeout(ctx, detectTimeout) // Hạn riêng: kho chậm không ăn mất phần này.
		defer stop()
		addresses, err := p.resolve(lookup, host)
		if err != nil {
			// Tên nội bộ của Console thường không có trong DNS của Docker: chặn hết vì nó
			// thì tích hợp không dùng được (mục 4.2).
			p.network.Log.WarnContext(ctx, "không phân giải được tên Web Console nên không chặn được địa chỉ của nó", "host", host, "err", err)
		}
		for _, address := range addresses {
			blocked = append(blocked, single(address))
		}
	}
	return blocked, nil
}

// resolve trả địa chỉ của host: chính nó khi là IP, không thì hỏi Resolver. IPv4 luôn
// ở dạng IPv4, cùng dạng với dải của card mạng.
func (p *EDRPolicy) resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	if address, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{address.Unmap()}, nil
	}
	addresses, err := p.network.Resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, errors.New("tên không có địa chỉ nào")
	}
	for i := range addresses {
		addresses[i] = addresses[i].Unmap() // LookupNetIP có thể trả IPv4 lồng trong IPv6.
	}
	return addresses, nil
}

// single là dải chỉ gồm đúng một địa chỉ.
func single(address netip.Addr) netip.Prefix { return netip.PrefixFrom(address, address.BitLen()) }
