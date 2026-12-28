// Package outbound là đường duy nhất Integration Service nối ra hệ thống của tổ chức
// (LLD 06.22 mục 4 và 21.1): SIEM, máy chủ email, và nguồn TAXII ở đợt sau. TLS luôn từ
// 1.2 trở lên, luôn kiểm chuỗi chứng chỉ và tên máy, địa chỉ bị chặn ngay lúc nối và mọi
// lỗi đổi thành một mã ở mục 4.3. Không chỗ nào khác trong dịch vụ gọi net.Dial hay
// tls.Dial. Kết nối chưa mã hoá chỉ có một đường là DialPlain, cho STARTTLS.
package outbound

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

const (
	// connectTimeout là hạn chung của phân giải tên, nối TCP và bắt tay TLS.
	connectTimeout = 10 * time.Second
	// probeTimeout là thời gian đọc thử sau bắt tay. Máy chủ TLS 1.3 từ chối chứng chỉ
	// phía EDR bằng một cảnh báo gửi sau bắt tay; không đọc thử thì lần ghi đầu vẫn
	// "thành công" và bản tin mất mà không ai biết.
	probeTimeout = time.Second
	// userTimeout là TCP_USER_TIMEOUT của mọi kết nối ra ngoài (Đ3).
	userTimeout = 30 * time.Second
)

// Target là một đích và thứ cần để tin nó.
type Target struct {
	Host string // Tên máy hoặc IP đã khai; cũng là ServerName mà chứng chỉ phải khớp.
	Port uint16 // Cổng TCP.
	// RootCAs là CA tin cậy: nạp CA nội bộ thì chỉ tin CA đó; nil thì dùng CA hệ thống.
	RootCAs *x509.CertPool
	// ClientCert là chứng chỉ phía EDR, trình ra khi máy chủ hỏi; nil là chưa nạp.
	ClientCert *tls.Certificate
}

// Dialer nối tới đích theo chính sách địa chỉ đã cho.
type Dialer struct {
	policy Policy // Quyết định địa chỉ nào được nối.
	// Resolver phân giải tên máy đã khai; nil là của hệ thống. Test tiêm bộ phân giải
	// giả để đổi địa chỉ của một tên mà không cần DNS thật.
	Resolver *net.Resolver
	// UserTimeout là TCP_USER_TIMEOUT của kết nối; 0 là 30 giây. Test đặt giá trị ngắn.
	UserTimeout time.Duration
}

// preparer là chính sách phải nhận ra mạng quanh nó trước khi kiểm được địa chỉ
// (EDRPolicy). Dialer gọi Prepare trước mỗi lần nối, đây cũng là lượt thử lại.
type preparer interface {
	Prepare(ctx context.Context) error
}

// NewDialer dựng Dialer với chính sách địa chỉ policy.
func NewDialer(policy Policy) *Dialer { return &Dialer{policy: policy} }

// Dial phân giải tên, nối TCP tới một địa chỉ được phép, bắt tay TLS rồi đọc thử một
// giây. Dùng cho đích chỉ nhận (SIEM): máy chủ không gửi gì trước. Huỷ ctx ở bất cứ bước
// nào thì Dial dừng.
//
// Trả kết nối sẵn để ghi, chưa đặt hạn. Lỗi là *Error mang mã ở mục 4.3.
func (d *Dialer) Dial(ctx context.Context, target Target) (*tls.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	conn, asked, err := d.dialTLS(ctx, target)
	if err != nil {
		return nil, err
	}
	if err := probe(ctx, conn, asked, target.ClientCert != nil); err != nil {
		_ = conn.Close() // Đã có lỗi đọc thử để trả.
		return nil, err
	}
	return conn, nil
}

// DialTLS như Dial nhưng không đọc thử sau bắt tay, cho giao thức mà máy chủ nói trước
// (SMTP ở chế độ TLS ngay): đọc thử sẽ nuốt mất lời chào. Lỗi bắt tay đến muộn tự lộ ở
// lần đọc đầu; người gọi nhận ra nó bằng IsTLSAlert.
//
// Trả kết nối đã bắt tay xong, chưa đặt hạn. Lỗi là *Error mang mã ở mục 4.3.
func (d *Dialer) DialTLS(ctx context.Context, target Target) (*tls.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	conn, _, err := d.dialTLS(ctx, target)
	return conn, err
}

// DialPlain nối TCP rõ tới target, cùng kiểm địa chỉ như Dial. Chỉ dành cho STARTTLS:
// người gọi phải lên TLS bằng Target.TLSConfig trước khi gửi bất cứ bí mật hay nội dung
// nào. RootCAs và ClientCert của target không được dùng ở bước này.
//
// Trả kết nối TCP, chưa đặt hạn. Lỗi là *Error mang mã ở mục 4.3.
func (d *Dialer) DialPlain(ctx context.Context, target Target) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	return d.connect(ctx, target)
}

// TLSConfig trả cấu hình TLS để tin target: từ TLS 1.2, tên máy phải khớp chứng chỉ và
// chuỗi phải dẫn tới CA đã khai (hay CA hệ thống). Không có tuỳ chọn bỏ kiểm. Chứng chỉ
// phía EDR do dialTLS thêm; phiên STARTTLS không dùng chứng chỉ phía EDR (Đ20).
func (t Target) TLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS12, // RFC 5425 và 06.22 mục 4.1.
		ServerName: t.Host,           // Tên mà chứng chỉ máy chủ phải khớp, kể cả khi là IP (khi đó cần IP SAN).
		RootCAs:    t.RootCAs,        // nil: CA hệ thống của image.
	}
}

// Blocked cho biết chắc chắn không nối được tới host vì chính sách địa chỉ: host là IP bị
// chặn, hay là tên mà mọi địa chỉ phân giải ra đều bị chặn. Dùng lúc lưu cấu hình, để người
// khai thấy sớm; chốt thật vẫn là lúc nối, trên địa chỉ của lần đó.
//
// Tham số: ctx giới hạn lần phân giải tên; host là tên hoặc IP đã chuẩn hoá.
//
// Trả false khi không biết chắc: tên không phân giải được, hoặc chính sách chưa nhận ra mạng.
func (d *Dialer) Blocked(ctx context.Context, host string) bool {
	if policy, ok := d.policy.(preparer); ok && policy.Prepare(ctx) != nil {
		return false
	}
	var addresses []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		addresses = []netip.Addr{ip}
	} else {
		resolver := d.Resolver
		if resolver == nil {
			resolver = net.DefaultResolver
		}
		if addresses, err = resolver.LookupNetIP(ctx, "ip", host); err != nil {
			return false
		}
	}
	for _, address := range addresses {
		// Cổng bất kỳ: chính sách chỉ xét địa chỉ.
		err := d.check(netip.AddrPortFrom(address.Unmap(), 1).String())
		var coded *Error
		if err == nil || errors.As(err, &coded) && coded.Code != contract.CodeAddressBlocked {
			return false
		}
	}
	return len(addresses) > 0
}

// connect phân giải tên và nối TCP tới một địa chỉ mà chính sách cho phép. ctx mang hạn
// chung của lần nối. Trả lỗi *Error.
func (d *Dialer) connect(ctx context.Context, target Target) (net.Conn, error) {
	if policy, ok := d.policy.(preparer); ok {
		// Người gọi đã huỷ thì để bước nối bên dưới trả đúng lỗi huỷ.
		if err := policy.Prepare(ctx); err != nil && ctx.Err() == nil {
			return nil, &Error{Code: contract.CodePolicyUnready, Err: err}
		}
	}
	var allowed atomic.Bool // Control chạy song song khi tên có cả IPv4 và IPv6.
	dialer := net.Dialer{
		Resolver: d.Resolver, // nil: bộ phân giải của hệ thống.
		// Control chạy sau khi phân giải tên và trước khi nối, với đúng địa chỉ sắp nối:
		// tên miền đổi IP sau lúc lưu vẫn bị kiểm, và tên có nhiều IP chỉ thử IP được phép.
		Control: func(_, address string, raw syscall.RawConn) error {
			if err := d.check(address); err != nil {
				var coded *Error
				if errors.As(err, &coded) { // Chính sách tự nói mã, ví dụ POLICY_UNREADY.
					return coded
				}
				return &Error{Code: contract.CodeAddressBlocked, Err: err}
			}
			allowed.Store(true)
			limit := d.UserTimeout
			if limit <= 0 {
				limit = userTimeout
			}
			if err := setUserTimeout(raw, limit); err != nil {
				return &Error{Code: contract.CodeConnectFailed, Err: fmt.Errorf("đặt TCP_USER_TIMEOUT: %w", err)}
			}
			return nil
		},
	}
	raw, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(target.Host, strconv.Itoa(int(target.Port))))
	if err != nil {
		return nil, dialError(err, allowed.Load())
	}
	return raw, nil
}

// dialTLS nối rồi bắt tay TLS. asked cho biết máy chủ đã hỏi chứng chỉ phía EDR, để lỗi
// đến sau đó nói đúng nguyên nhân. Lỗi là *Error.
func (d *Dialer) dialTLS(ctx context.Context, target Target) (conn *tls.Conn, asked bool, err error) {
	raw, err := d.connect(ctx, target)
	if err != nil {
		return nil, false, err
	}
	var requested atomic.Bool
	config := target.TLSConfig()
	// Hàm này được gọi khi máy chủ hỏi chứng chỉ phía EDR: ghi nhớ để lỗi sau đó nói đúng
	// là do chứng chỉ, và trình chứng chỉ đã nạp nếu có.
	config.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
		requested.Store(true)
		if target.ClientCert == nil {
			return &tls.Certificate{}, nil // Chứng chỉ rỗng: nói với máy chủ là không có.
		}
		return target.ClientCert, nil
	}
	conn = tls.Client(raw, config)
	if err := conn.HandshakeContext(ctx); err != nil {
		_ = raw.Close() // Đã có lỗi bắt tay để trả.
		return nil, false, handshakeError(err, requested.Load(), target.ClientCert != nil)
	}
	return conn, requested.Load(), nil
}

// check đọc địa chỉ "ip:port" mà Control đưa và hỏi chính sách. Địa chỉ không đọc
// được, hoặc có vùng ("%eth0"), cũng là bị chặn, dù chính sách nói gì: netip.Prefix
// không so được địa chỉ có vùng nên chính sách nào quên việc đó sẽ cho lọt.
func (d *Dialer) check(address string) error {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("không đọc được địa chỉ %q: %w", address, err)
	}
	if addrPort.Addr().Zone() != "" {
		return fmt.Errorf("địa chỉ có vùng: %q", address)
	}
	return d.policy.Check(addrPort.Addr())
}

// probe đọc thử tối đa probeTimeout ngay sau bắt tay. Hết giờ mà không có gì là tốt:
// máy chủ syslog không gửi gì. Cảnh báo TLS, đóng kết nối hay lỗi khác là hỏng.
//
// Dữ liệu máy chủ gửi trong lúc này bị bỏ. SIEM không gửi gì; SMTP (máy chủ chào trước)
// dùng DialTLS và DialPlain, không qua bước này.
func probe(ctx context.Context, conn *tls.Conn, asked, presented bool) error {
	if err := conn.SetReadDeadline(time.Now().Add(probeTimeout)); err != nil {
		return &Error{Code: contract.CodeConnectionLost, Err: err}
	}
	// Người gọi huỷ thì đặt hạn về quá khứ để Read trả về ngay.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetReadDeadline(time.Unix(1, 0)) })
	defer stop()
	var buffer [1]byte
	_, err := conn.Read(buffer[:])
	var timeout net.Error
	switch {
	case ctx.Err() != nil:
		return &Error{Code: contract.CodeConnectFailed, Err: ctx.Err()}
	case err == nil, errors.As(err, &timeout) && timeout.Timeout():
		// Hết giờ đọc không làm hỏng kết nối TLS (lỗi timeout là tạm thời).
	case isAlert(err) && asked:
		return &Error{Code: clientCertCode(presented), Err: err}
	case isAlert(err):
		return &Error{Code: contract.CodeTLSHandshakeFailed, Err: err}
	default:
		return &Error{Code: contract.CodeConnectionLost, Err: err}
	}
	// Bỏ hạn đọc, người dùng kết nối tự đặt hạn của mình.
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		return &Error{Code: contract.CodeConnectionLost, Err: err}
	}
	return nil
}
