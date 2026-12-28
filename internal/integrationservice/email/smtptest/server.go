// Package smtptest là máy chủ SMTP chạy trong tiến trình test, do test điều khiển: trả mã
// bất kỳ ở từng bước, treo, đứt, không nhận STARTTLS hay chèn dữ liệu trước bắt tay
// (LLD 06.22 mục 29). Chỉ test dùng gói này.
package smtptest

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// Step là một bước của hội thoại, để chọn chỗ máy chủ cư xử khác.
type Step string

// Các bước, theo thứ tự của một phiên gửi.
const (
	Greeting Step = "greeting" // Lời chào ngay sau khi nối.
	EHLO     Step = "ehlo"     // Trả lời EHLO, cả trước lẫn sau TLS.
	StartTLS Step = "starttls" // Trả lời lệnh STARTTLS.
	Auth     Step = "auth"     // Kết luận của AUTH.
	Mail     Step = "mail"     // MAIL FROM.
	Rcpt     Step = "rcpt"     // RCPT TO.
	Data     Step = "data"     // Lệnh DATA, trước nội dung.
	Dot      Step = "dot"      // Sau dấu chấm kết thúc.
)

// Config là cách máy chủ cư xử. Giá trị rỗng là máy chủ STARTTLS ngoan, không đăng nhập.
type Config struct {
	TLS        *tls.Config // Chứng chỉ máy chủ; bắt buộc.
	Implicit   bool        // true: TLS từ byte đầu.
	NoSTARTTLS bool        // true: không quảng cáo và không nhận STARTTLS.
	Mechanisms []string    // Cơ chế AUTH quảng cáo sau TLS; rỗng là không quảng cáo AUTH.
	Username   string      // Khác rỗng: MAIL đòi đăng nhập đúng tên này.
	Password   string      // Mật khẩu đúng của Username.
	// Replies thay câu trả lời mặc định của một bước, ví dụ {Rcpt: "550 5.1.1 no such user"}.
	// Nhiều dòng thì nối bằng "\r\n".
	Replies map[Step]string
	// Recipient trả câu trả lời RCPT theo từng địa chỉ; chuỗi rỗng là dùng mặc định.
	Recipient func(address string) string
	Drop      Step   // Đóng kết nối ở bước này mà không trả lời.
	Hang      Step   // Không bao giờ trả lời ở bước này; giữ kết nối tới khi phía kia đóng.
	Inject    string // Byte rõ gửi kèm câu 220 của STARTTLS, trước bắt tay.
}

// Line là một dòng lệnh máy chủ nhận được.
type Line struct {
	Text string // Không gồm CRLF.
	TLS  bool   // true: tới qua kênh đã mã hoá.
}

// Message là một thư máy chủ đã nhận, tức đã trả 2xx sau dấu chấm.
type Message struct {
	From string   // Địa chỉ của MAIL FROM.
	To   []string // Địa chỉ của các RCPT được nhận.
	Data []byte   // Nội dung sau khi bỏ dấu chấm đệm, dòng kết thúc CRLF.
	TLS  bool     // true: phiên đã mã hoá.
}

// Server là một máy chủ SMTP trên 127.0.0.1.
type Server struct {
	Port uint16 // Cổng đang nghe.

	listener net.Listener
	wg       sync.WaitGroup

	mu       sync.Mutex // Bảo vệ mọi trường dưới đây.
	config   Config
	conns    []net.Conn // Kết nối đang mở, đóng khi Stop.
	lines    []Line
	messages []Message
	sessions int // Số kết nối TCP đã nhận.
	stopped  bool
}

// New mở máy chủ với config và tự đóng khi test xong.
func New(t testing.TB, config Config) *Server {
	t.Helper()
	var listen net.ListenConfig
	// Dùng context.Background chứ không t.Context: máy chủ phải sống tới Cleanup.
	listener, err := listen.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	_, port, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	number, err := strconv.ParseUint(port, 10, 16)
	require.NoError(t, err)
	s := &Server{Port: uint16(number), listener: listener, config: config}
	s.wg.Go(s.accept)
	t.Cleanup(s.Stop)
	return s
}

// accept nhận kết nối tới khi listener bị đóng.
func (s *Server) accept() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return // Stop đã đóng listener.
		}
		s.mu.Lock()
		if s.stopped {
			s.mu.Unlock()
			_ = conn.Close()
			return
		}
		s.sessions++
		s.conns = append(s.conns, conn)
		config := s.config // Bản chụp: đổi cấu hình chỉ áp cho phiên sau.
		s.wg.Go(func() { s.serve(conn, config) })
		s.mu.Unlock()
	}
}

// Stop đóng listener và mọi kết nối, rồi chờ các goroutine. Gọi nhiều lần được. Sau Stop,
// cổng từ chối kết nối, giống máy chủ thư đã tắt.
func (s *Server) Stop() {
	s.mu.Lock()
	if !s.stopped {
		s.stopped = true
		_ = s.listener.Close()
		for _, conn := range s.conns {
			_ = conn.Close()
		}
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// Change sửa cấu hình cho các phiên mở sau lời gọi này.
func (s *Server) Change(edit func(*Config)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	edit(&s.config)
}

// Lines trả mọi dòng lệnh đã nhận, theo thứ tự.
func (s *Server) Lines() []Line {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.lines)
}

// Messages trả các thư đã nhận.
func (s *Server) Messages() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.messages)
}

// Sessions trả số kết nối đã nhận.
func (s *Server) Sessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions
}

// Received cho biết có dòng lệnh nào chứa fragment (không phân biệt hoa thường).
func (s *Server) Received(fragment string) bool {
	return slices.ContainsFunc(s.Lines(), func(l Line) bool {
		return strings.Contains(strings.ToUpper(l.Text), strings.ToUpper(fragment))
	})
}

// record ghi một dòng lệnh đã nhận.
func (s *Server) record(text string, encrypted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, Line{Text: text, TLS: encrypted})
}

// session là trạng thái của một kết nối.
type session struct {
	server        *Server
	config        Config
	conn          net.Conn
	reader        *bufio.Reader
	encrypted     bool
	authenticated bool
	from          string
	to            []string
}

// serve chạy một phiên tới khi phía kia đóng, QUIT, hay cấu hình bảo đứt.
func (s *Server) serve(conn net.Conn, config Config) {
	ses := &session{server: s, config: config, conn: conn}
	defer func() { _ = ses.conn.Close() }()
	if config.Implicit && !ses.upgrade() {
		return
	}
	ses.reader = bufio.NewReader(ses.conn)
	if !ses.reply(Greeting, "220 mail.test ESMTP") {
		return
	}
	for {
		line, ok := ses.read()
		if !ok || !ses.command(line) {
			return
		}
	}
}

// upgrade bắt tay TLS phía máy chủ trên kết nối hiện tại; false khi bắt tay hỏng.
func (s *session) upgrade() bool {
	conn := tls.Server(s.conn, s.config.TLS)
	if err := conn.HandshakeContext(context.Background()); err != nil {
		return false
	}
	s.conn, s.encrypted = conn, true
	s.reader = bufio.NewReader(conn)
	return true
}

// read đọc một dòng lệnh và ghi nó lại.
func (s *session) read() (string, bool) {
	line, err := s.reader.ReadString('\n')
	if err != nil {
		return "", false
	}
	line = strings.TrimRight(line, "\r\n")
	s.server.record(line, s.encrypted)
	return line, true
}

// write gửi một câu trả lời; false khi không ghi được.
func (s *session) write(text string) bool {
	_, err := s.conn.Write([]byte(text + "\r\n"))
	return err == nil
}

// reply trả lời ở bước step, áp Drop, Hang và Replies của cấu hình. false là phiên đã xong.
func (s *session) reply(step Step, fallback string) bool {
	switch {
	case s.config.Drop == step:
		return false
	case s.config.Hang == step:
		var sink [256]byte // Đọc bỏ tới khi phía kia đóng, để không giữ goroutine sau test.
		for {
			if _, err := s.reader.Read(sink[:]); err != nil {
				return false
			}
		}
	}
	if custom, ok := s.config.Replies[step]; ok {
		return s.write(custom)
	}
	return s.write(fallback)
}

// accepted cho biết bước step có được trả mã 2xx hay không (mặc định là có).
func (s *session) accepted(step Step) bool {
	custom, ok := s.config.Replies[step]
	return !ok || strings.HasPrefix(custom, "2")
}

// command xử lý một dòng lệnh; false là đóng phiên.
func (s *session) command(line string) bool {
	verb, argument, _ := strings.Cut(line, " ")
	switch strings.ToUpper(verb) {
	case "EHLO", "HELO":
		return s.reply(EHLO, s.capabilities())
	case "STARTTLS":
		return s.startTLS()
	case "AUTH":
		return s.auth(argument)
	case "MAIL":
		if s.config.Username != "" && !s.authenticated {
			return s.write("530 5.7.0 authentication required")
		}
		s.from, s.to = address(argument), nil
		return s.reply(Mail, "250 2.1.0 ok")
	case "RCPT":
		to := address(argument)
		if s.config.Recipient != nil {
			if custom := s.config.Recipient(to); custom != "" {
				if strings.HasPrefix(custom, "2") {
					s.to = append(s.to, to)
				}
				return s.write(custom)
			}
		}
		if s.accepted(Rcpt) {
			s.to = append(s.to, to)
		}
		return s.reply(Rcpt, "250 2.1.5 ok")
	case "DATA":
		return s.data()
	case "RSET":
		s.from, s.to = "", nil
		return s.write("250 2.0.0 ok")
	case "QUIT":
		s.write("221 2.0.0 bye")
		return false
	default:
		return s.write("502 5.5.1 not implemented")
	}
}

// capabilities dựng trả lời EHLO theo trạng thái TLS của phiên.
func (s *session) capabilities() string {
	lines := []string{"mail.test"}
	if !s.encrypted && !s.config.NoSTARTTLS && !s.config.Implicit {
		lines = append(lines, "STARTTLS")
	}
	if s.encrypted && len(s.config.Mechanisms) > 0 {
		lines = append(lines, "AUTH "+strings.Join(s.config.Mechanisms, " "))
	}
	lines = append(lines, "8BITMIME")
	for i := range lines {
		separator := "-"
		if i == len(lines)-1 {
			separator = " "
		}
		lines[i] = "250" + separator + lines[i]
	}
	return strings.Join(lines, "\r\n")
}

// startTLS trả lời STARTTLS rồi bắt tay, có thể chèn thêm byte rõ ngay sau câu 220.
func (s *session) startTLS() bool {
	if s.encrypted || s.config.NoSTARTTLS {
		return s.write("502 5.5.1 STARTTLS not available")
	}
	if custom, ok := s.config.Replies[StartTLS]; ok {
		return s.write(custom)
	}
	if s.config.Drop == StartTLS {
		return false
	}
	// Ghi một lần để byte chèn thêm nằm cùng gói với câu 220, đúng kiểu tấn công chèn lệnh.
	if _, err := s.conn.Write([]byte("220 2.0.0 ready\r\n" + s.config.Inject)); err != nil {
		return false
	}
	return s.upgrade()
}

// auth nhận PLAIN hay LOGIN và so với tên, mật khẩu đúng.
func (s *session) auth(argument string) bool {
	mechanism, initial, _ := strings.Cut(argument, " ")
	// ask gửi lời nhắc 334 rồi đọc một dòng base64.
	ask := func(prompt string) (string, bool) {
		if !s.write("334 " + prompt) {
			return "", false
		}
		return s.read()
	}
	var username, password string
	switch strings.ToUpper(mechanism) {
	case "PLAIN":
		response := initial
		if response == "" {
			line, ok := ask("")
			if !ok {
				return false
			}
			response = line
		}
		decoded, _ := base64.StdEncoding.DecodeString(response)
		parts := bytes.Split(decoded, []byte{0})
		if len(parts) == 3 {
			username, password = string(parts[1]), string(parts[2])
		}
	case "LOGIN":
		first, ok := ask("VXNlcm5hbWU6") // "Username:"
		if !ok {
			return false
		}
		second, ok := ask("UGFzc3dvcmQ6") // "Password:"
		if !ok {
			return false
		}
		decodedName, _ := base64.StdEncoding.DecodeString(first)
		decodedPassword, _ := base64.StdEncoding.DecodeString(second)
		username, password = string(decodedName), string(decodedPassword)
	default:
		return s.write("504 5.5.4 unrecognized authentication type")
	}
	if username != s.config.Username || password != s.config.Password {
		return s.reply(Auth, "535 5.7.8 authentication credentials invalid")
	}
	s.authenticated = s.accepted(Auth)
	return s.reply(Auth, "235 2.7.0 authentication successful")
}

// data nhận nội dung thư tới dấu chấm.
func (s *session) data() bool {
	if _, custom := s.config.Replies[Data]; custom || s.config.Drop == Data || s.config.Hang == Data {
		return s.reply(Data, "")
	}
	if len(s.to) == 0 {
		return s.write("503 5.5.1 no valid recipients")
	}
	if !s.write("354 end data with <CR><LF>.<CR><LF>") {
		return false
	}
	var body bytes.Buffer
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			return false // Đứt trước dấu chấm: thư bị bỏ.
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "." {
			break
		}
		body.WriteString(strings.TrimPrefix(line, ".")) // Bỏ dấu chấm đệm (RFC 5321 mục 4.5.2).
		body.WriteString("\r\n")
	}
	s.server.record(".", s.encrypted)
	if s.config.Drop != Dot && s.config.Hang != Dot && s.accepted(Dot) {
		s.server.mu.Lock()
		s.server.messages = append(s.server.messages, Message{From: s.from, To: slices.Clone(s.to), Data: body.Bytes(), TLS: s.encrypted})
		s.server.mu.Unlock()
	}
	return s.reply(Dot, "250 2.0.0 queued")
}

// address lấy địa chỉ trong cặp ngoặc của "FROM:<a@b> BODY=8BITMIME".
func address(argument string) string {
	_, rest, found := strings.Cut(argument, "<")
	if !found {
		return ""
	}
	inside, _, _ := strings.Cut(rest, ">")
	return inside
}
