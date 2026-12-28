// Package email là phần giao thức của việc gửi email (LLD 06.22 mục 21 và 23): phiên SMTP
// trên TLS, đăng nhập, mã lỗi và nội dung thư. Nó không đụng kho; địa chỉ nào được nối do
// gói outbound quyết.
package email

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"slices"
	"strings"
	"time"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
)

// Các hạn của mục 21.1. Chúng là hạn đặt trên kết nối theo đồng hồ thật, không theo đồng hồ
// tiêm vào; test đặt giá trị ngắn qua Settings.
const (
	sessionTimeout = 2 * time.Minute  // Từ lúc nối tới lúc ghi xong dấu chấm kết thúc.
	replyTimeout   = 10 * time.Minute // Chờ trả lời sau dấu chấm (RFC 5321 mục 4.5.3.2.6).
	quitTimeout    = 5 * time.Second  // Lời chào tạm biệt: thư đã xong, không chờ lâu.
)

// Settings là cách mở một phiên tới máy chủ thư.
type Settings struct {
	Target outbound.Target // Máy chủ, cổng và CA tin cậy.
	Mode   string          // contract.TLSImplicit hay contract.TLSStartTLS.
	// Username rỗng là không đăng nhập. Khác rỗng thì chỉ đăng nhập sau khi đã có TLS.
	Username string
	// Password là mật khẩu dạng rõ. Phiên không giữ và không xoá nó: người gọi clear sau
	// khi Open trả về.
	Password  []byte
	LocalName string // Tên EHLO, lấy từ LocalName(EDR_API_GATEWAY_ORIGIN).
	// Timeout và ReplyTimeout bằng 0 lấy hai hạn của mục 21.1.
	Timeout      time.Duration
	ReplyTimeout time.Duration
}

// Dialer là đường nối ra ngoài mà phiên dùng; *outbound.Dialer thoả nó.
type Dialer interface {
	// DialTLS nối và bắt tay TLS ngay, không đọc thử.
	DialTLS(ctx context.Context, target outbound.Target) (*tls.Conn, error)
	// DialPlain nối TCP rõ, cho STARTTLS.
	DialPlain(ctx context.Context, target outbound.Target) (net.Conn, error)
}

// Session là một phiên SMTP đã qua TLS và đăng nhập. Không dùng chung giữa các goroutine.
// Mỗi Session phải được đóng bằng Quit hoặc Close.
type Session struct {
	ctx    context.Context // Ngữ cảnh của phiên; bị huỷ thì kết nối bị đóng.
	conn   net.Conn        // Kết nối TCP hay TLS; đóng nó là bỏ phiên.
	client *smtp.Client    // Hội thoại SMTP trên conn; nil trước khi chào.
	reply  time.Duration   // Hạn chờ trả lời sau dấu chấm.
	stop   func() bool     // Gỡ việc đóng kết nối khi ctx bị huỷ.
	// broken: kết nối không còn nhận được lệnh, vì đã đứt hoặc luồng DATA còn mở. Ghi bất
	// cứ lệnh nào lúc luồng DATA mở sẽ đóng nó và gửi dấu chấm (textproto.PrintfLine).
	broken bool
}

// Open nối tới máy chủ, lên TLS, chào và đăng nhập (mục 21.1). Không byte bí mật hay nội
// dung nào đi trước khi TLS xong.
//
// Tham số:
//   - ctx:      huỷ thì kết nối bị đóng, kể cả sau khi Open đã trả về.
//   - dialer:   đường nối ra ngoài, giữ chính sách địa chỉ.
//   - settings: máy chủ, chế độ TLS, tài khoản.
//
// Trả phiên sẵn để gửi. Lỗi là *Error mang mã ở mục 21.2.
func Open(ctx context.Context, dialer Dialer, settings Settings) (*Session, error) {
	var conn net.Conn
	switch settings.Mode {
	case contract.TLSImplicit:
		encrypted, err := dialer.DialTLS(ctx, settings.Target)
		if err != nil {
			return nil, dialFailed(ctx, err)
		}
		conn = encrypted
	case contract.TLSStartTLS:
		plain, err := dialer.DialPlain(ctx, settings.Target)
		if err != nil {
			return nil, dialFailed(ctx, err)
		}
		conn = plain
	default: // CHECK của bảng chặn; giữ để không bao giờ rơi về gửi rõ.
		return nil, fmt.Errorf("chế độ TLS lạ %q", settings.Mode)
	}
	timeout, reply := settings.Timeout, settings.ReplyTimeout
	if timeout <= 0 {
		timeout = sessionTimeout
	}
	if reply <= 0 {
		reply = replyTimeout
	}
	s := &Session{ctx: ctx, conn: conn, reply: reply}
	s.stop = context.AfterFunc(ctx, func() { _ = conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		s.Close()
		return nil, s.lost(err, true)
	}
	if err := s.start(settings); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// dialFailed đổi lỗi của bước nối sang *Error của phiên, giữ mã của mục 4.3.
func dialFailed(ctx context.Context, err error) error {
	cause := err
	if ctxErr := ctx.Err(); ctxErr != nil {
		cause = errors.Join(ctxErr, err)
	}
	return &Error{Code: outbound.Code(err), Link: true, cause: cause}
}

// start chạy lời chào, STARTTLS và đăng nhập trên kết nối vừa mở. Lỗi là *Error.
func (s *Session) start(settings Settings) error {
	client, err := smtp.NewClient(s.conn, settings.Target.Host) // Đọc lời chào 220.
	if err != nil {
		// TLS 1.3 có thể từ chối máy khách sau bắt tay; cảnh báo đó tới ở lần đọc đầu.
		if outbound.IsTLSAlert(err) {
			return &Error{Code: contract.CodeTLSHandshakeFailed, Link: true, cause: err}
		}
		return s.linkFailed(err, contract.CodeSMTPGreetingFailed)
	}
	s.client = client
	// EHLO; máy chủ không biết EHLO thì thư viện thử HELO, khi đó không có phần mở rộng nào.
	if err := client.Hello(settings.LocalName); err != nil {
		return s.linkFailed(err, contract.CodeSMTPGreetingFailed)
	}
	if settings.Mode == contract.TLSStartTLS {
		if err := s.startTLS(settings.Target); err != nil {
			return err
		}
	}
	if settings.Username == "" {
		return nil
	}
	return s.authenticate(settings.Username, settings.Password)
}

// startTLS đòi và chạy STARTTLS (Đ20). Máy chủ không nhận thì lỗi; không có đường lùi về
// gửi rõ. Byte máy chủ gửi thêm trước bắt tay bị bỏ cùng bộ đệm cũ của thư viện.
func (s *Session) startTLS(target outbound.Target) error {
	if ok, _ := s.client.Extension("STARTTLS"); !ok {
		return &Error{Code: contract.CodeSTARTTLSUnavailable, Link: true}
	}
	err := s.client.StartTLS(target.TLSConfig()) // Lệnh, bắt tay, rồi EHLO lại.
	if err == nil {
		return nil
	}
	state, upgraded := s.client.TLSConnectionState()
	switch {
	case upgraded && state.HandshakeComplete: // TLS xong, EHLO sau đó hỏng.
		return s.linkFailed(err, contract.CodeSMTPGreetingFailed)
	case upgraded: // Bắt tay hỏng.
		s.broken = true
		return &Error{Code: outbound.HandshakeError(err).Code, Link: true, cause: err}
	default: // Máy chủ từ chối lệnh STARTTLS.
		return s.linkFailed(err, contract.CodeSTARTTLSUnavailable)
	}
}

// authenticate đăng nhập bằng PLAIN, không có thì LOGIN. Lệnh tự viết từ []byte rồi clear:
// smtp.PlainAuth đòi string và smtp.Client.Auth ghép mật khẩu mã base64 vào một string
// không xoá được (CODING_STANDARDS.md, "Bí mật trong bộ nhớ"). Bản sao còn trong bộ đệm của
// bufio và TLS thì chấp nhận.
func (s *Session) authenticate(username string, password []byte) error {
	_, offered := s.client.Extension("AUTH")
	mechanisms := strings.Fields(strings.ToUpper(offered))
	switch {
	case slices.Contains(mechanisms, "PLAIN"):
		// RFC 4616: định danh uỷ quyền rỗng, tên, mật khẩu, cách nhau bằng byte 0.
		plain := make([]byte, 0, len(username)+len(password)+2)
		plain = append(plain, 0)
		plain = append(plain, username...)
		plain = append(plain, 0)
		plain = append(plain, password...)
		defer clear(plain)
		return s.authLine("AUTH PLAIN ", plain, 235)
	case slices.Contains(mechanisms, "LOGIN"):
		if err := s.client.Text.PrintfLine("AUTH LOGIN"); err != nil {
			return s.lost(err, true)
		}
		if err := s.authReply(334); err != nil { // Máy chủ hỏi tên.
			return err
		}
		if err := s.authLine("", []byte(username), 334); err != nil { // Rồi hỏi mật khẩu.
			return err
		}
		return s.authLine("", password, 235)
	default:
		// Không gửi thư mà không đăng nhập: người khai đã nói máy chủ này cần đăng nhập.
		return &Error{Code: contract.CodeAuthUnsupported, Link: true}
	}
}

// authLine ghi prefix rồi base64 của secret thành một dòng, không qua string, và đọc câu
// trả lời mang mã expect.
func (s *Session) authLine(prefix string, secret []byte, expect int) error {
	line := make([]byte, base64.StdEncoding.EncodedLen(len(secret)))
	defer clear(line)
	base64.StdEncoding.Encode(line, secret)
	w := s.client.Text.W
	// bufio.Writer giữ lỗi của lần ghi đầu và trả nó ở Flush.
	_, _ = w.WriteString(prefix)
	_, _ = w.Write(line)
	_, _ = w.WriteString("\r\n")
	if err := w.Flush(); err != nil {
		return s.lost(err, true)
	}
	return s.authReply(expect)
}

// authReply đọc câu trả lời của một bước đăng nhập; mã khác expect là AUTH_FAILED.
func (s *Session) authReply(expect int) error {
	if _, _, err := s.client.Text.ReadResponse(expect); err != nil {
		return s.linkFailed(err, contract.CodeAuthFailed)
	}
	return nil
}

// Send gửi một thư tới một người nhận trên phiên này (mục 21.2, 23).
//
// Tham số:
//   - from, to:  địa chỉ đã kiểm bằng ParseAddress.
//   - data:      cả thư, gồm tiêu đề, dòng kết thúc CRLF.
//   - beforeDot: chạy khi nội dung đã ghi vào phiên và ngay trước dấu chấm kết thúc; nó trả
//     lỗi thì dấu chấm không đi, máy chủ bỏ thư và Send trả nguyên lỗi đó. nil là không có.
//
// Trả nil khi máy chủ trả 2xx sau dấu chấm: máy chủ đã nhận, không nghĩa là thư tới hộp.
// Lỗi của hội thoại là *Error mang mã ở mục 21.2.
func (s *Session) Send(from, to string, data []byte, beforeDot func() error) error {
	if err := s.client.Mail(from); err != nil {
		return s.linkFailed(err, contract.CodeSenderRejected)
	}
	if err := s.client.Rcpt(to); err != nil {
		return s.recipientFailed(err)
	}
	// DATA viết tay thay vì smtp.Client.Data: hạn chờ phải đặt lại giữa dấu chấm và câu trả
	// lời, và phải dừng được ngay trước dấu chấm.
	text := s.client.Text
	id, err := text.Cmd("DATA")
	if err != nil {
		return s.lost(err, true)
	}
	text.StartResponse(id)
	defer text.EndResponse(id)
	if _, _, err := text.ReadResponse(354); err != nil {
		if reply, ok := replyOf(err); ok { // Chưa có nội dung nào đi, thử lại được.
			return &Error{Code: contract.CodeSMTPTemporary, Reply: reply.Code}
		}
		return s.lost(err, true)
	}
	body := text.DotWriter()
	s.broken = true // Từ đây tới khi đọc xong trả lời, không lệnh nào được ghi.
	if _, err := body.Write(data); err != nil {
		return s.lost(err, true)
	}
	if beforeDot != nil {
		if err := beforeDot(); err != nil {
			s.Close() // Đóng trước dấu chấm: máy chủ bỏ thư.
			return err
		}
	}
	if err := body.Close(); err != nil { // Ghi dấu chấm; một phần có thể đã đi.
		return s.unknown(err)
	}
	if err := s.conn.SetDeadline(time.Now().Add(s.reply)); err != nil {
		return s.unknown(err)
	}
	if _, _, err := text.ReadResponse(2); err != nil {
		reply, ok := replyOf(err)
		switch {
		case !ok || reply.Code < 400: // Đứt, quá hạn, hay câu không đọc được.
			return s.unknown(err)
		case reply.Code < 500: // Máy chủ nói chưa nhận.
			s.broken = false
			return &Error{Code: contract.CodeSMTPTemporary, Reply: reply.Code}
		case relayDenied(reply):
			s.broken = false
			return &Error{Code: contract.CodeRelayDenied, Reply: reply.Code}
		default:
			s.broken = false
			return &Error{Code: contract.CodeMessageRejected, Reply: reply.Code, Permanent: true}
		}
	}
	s.broken = false
	return nil
}

// Check là lượt thăm dò của mục 24: MAIL FROM rồi RSET, không người nhận, không nội dung.
//
// Trả nil khi máy chủ nhận địa chỉ gửi; lỗi là *Error.
func (s *Session) Check(from string) error {
	if err := s.client.Mail(from); err != nil {
		return s.linkFailed(err, contract.CodeSenderRejected)
	}
	_ = s.client.Reset() // Đã biết đường đi thông; lỗi ở RSET không đổi kết luận.
	return nil
}

// Quit chào tạm biệt khi phiên còn nhận lệnh, rồi đóng kết nối.
func (s *Session) Quit() {
	if !s.broken && s.client != nil {
		if err := s.conn.SetDeadline(time.Now().Add(quitTimeout)); err == nil {
			_ = s.client.Quit() // Thư đã xong; lỗi lúc chào không đổi gì.
		}
	}
	s.Close()
}

// Close đóng kết nối mà không ghi thêm gì. Gọi nhiều lần được.
func (s *Session) Close() {
	s.stop()
	s.broken = true
	_ = s.conn.Close() // Đóng một phiên đang bỏ; không còn gì để làm với lỗi.
}

// linkFailed đổi lỗi của một bước thuộc đường: máy chủ trả lời khác mong đợi thì là code,
// còn lại là đứt kết nối.
func (s *Session) linkFailed(err error, code string) *Error {
	if reply, ok := replyOf(err); ok {
		return &Error{Code: code, Reply: reply.Code, Link: true}
	}
	return s.lost(err, true)
}

// recipientFailed phân loại câu trả lời của RCPT TO (mục 21.2).
func (s *Session) recipientFailed(err error) *Error {
	reply, ok := replyOf(err)
	switch {
	case !ok:
		return s.lost(err, true)
	// 552 ở RCPT là "quá nhiều người nhận", RFC 5321 mục 4.5.3.1.10 bảo coi như 452.
	case reply.Code < 500 || reply.Code == 552:
		return &Error{Code: contract.CodeSMTPTemporary, Reply: reply.Code}
	case relayDenied(reply):
		return &Error{Code: contract.CodeRelayDenied, Reply: reply.Code}
	default:
		return &Error{Code: contract.CodeRecipientRejected, Reply: reply.Code, Permanent: true}
	}
}

// lost là lỗi mất kết nối; link cho biết nó xảy ra trước dấu chấm.
func (s *Session) lost(err error, link bool) *Error {
	s.broken = true
	cause := err
	// textproto đưa nguyên dòng máy chủ trả vào lỗi khi dòng đó không đúng khuôn. Câu của máy chủ thư thường chứa địa
	// chỉ và IP, có khi vọng lại cả dữ liệu đăng nhập, mà lỗi này được ghi log (mục 21.2): bỏ nó ở mọi bước.
	var protocol textproto.ProtocolError
	var reply *textproto.Error
	if errors.As(err, &protocol) || errors.As(err, &reply) {
		cause = errors.New("máy chủ trả câu không đọc được")
	}
	if ctxErr := s.ctx.Err(); ctxErr != nil { // Ta tự đóng vì bị huỷ: giữ nguyên nhân đó.
		cause = errors.Join(ctxErr, cause)
	}
	return &Error{Code: contract.CodeConnectionLost, Link: link, cause: cause}
}

// unknown là mất kết nối sau khi đã ghi dấu chấm: không rõ máy chủ đã nhận thư chưa (Đ34).
func (s *Session) unknown(err error) *Error {
	failed := s.lost(err, false)
	failed.Unknown = true
	return failed
}

// replyOf lấy câu trả lời khác mong đợi của máy chủ ra khỏi err.
func replyOf(err error) (*textproto.Error, bool) {
	var reply *textproto.Error
	ok := errors.As(err, &reply)
	return reply, ok
}

// relayDenied cho biết câu trả lời mang mã mở rộng 5.7.x (RFC 3463): chính sách hay cấm
// chuyển tiếp, sửa được ở máy chủ thư, nên là lỗi tạm (Đ31).
func relayDenied(reply *textproto.Error) bool { return strings.HasPrefix(reply.Msg, "5.7.") }
