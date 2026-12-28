package tlstest

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
)

// NewResolver trả một bộ phân giải tên chạy trong tiến trình: câu hỏi DNS đi qua một
// đường ống trong bộ nhớ tới lookup, không gói tin nào ra mạng. Nhờ vậy test đổi được
// địa chỉ của một tên giữa hai lần nối và cho một tên nhiều địa chỉ, mà phần nối vẫn là
// phần của thư viện chuẩn.
//
// Tham số:
//   - lookup: trả địa chỉ của một tên (không có dấu chấm cuối) tại thời điểm hỏi; rỗng
//     là tên không tồn tại. Được gọi từ nhiều goroutine cùng lúc.
func NewResolver(lookup func(name string) []netip.Addr) *net.Resolver {
	return &net.Resolver{
		// Bộ phân giải viết bằng Go mới gọi Dial bên dưới; bộ của C hỏi thẳng hệ thống.
		PreferGo: true,
		// Go gọi Dial cho mỗi câu hỏi, với địa chỉ máy chủ DNS của máy này: bỏ qua nó.
		Dial: func(context.Context, string, string) (net.Conn, error) {
			client, server := net.Pipe()
			go answer(server, lookup) // Trả lời đúng một câu hỏi rồi thoát.
			return client, nil
		},
	}
}

// answer đọc một câu hỏi từ conn, trả lời theo lookup rồi đóng conn. Đường ống không
// phải net.PacketConn nên Go dùng khuôn DNS qua TCP: hai byte độ dài đứng trước gói.
// Câu hỏi hỏng hay phía hỏi đã đi thì chỉ đóng: bộ phân giải tự báo lỗi.
func answer(conn net.Conn, lookup func(string) []netip.Addr) {
	defer func() { _ = conn.Close() }()
	var size [2]byte
	if _, err := io.ReadFull(conn, size[:]); err != nil {
		return
	}
	query := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err := io.ReadFull(conn, query); err != nil {
		return
	}
	var parser dnsmessage.Parser
	header, err := parser.Start(query)
	if err != nil {
		return
	}
	question, err := parser.Question()
	if err != nil {
		return
	}
	addresses := lookup(strings.TrimSuffix(question.Name.String(), "."))
	reply := dnsmessage.Header{
		ID:       header.ID, // Bộ phân giải bỏ câu trả lời không khớp ID.
		Response: true,
		// Hai cờ dưới: thiếu thì Go coi câu trả lời rỗng là chuyển tuyến hỏng.
		Authoritative:      true,
		RecursionAvailable: true,
	}
	if len(addresses) == 0 {
		reply.RCode = dnsmessage.RCodeNameError // Tên không tồn tại.
	}
	message, err := build(reply, question, addresses)
	if err != nil {
		return
	}
	// Ghi độ dài và gói trong một lần; phía đọc đã đi thì không còn gì để làm.
	_, _ = conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(message))), message...)) // #nosec G115 -- vài bản ghi A, AAAA, xa trần 65535.
}

// build dựng gói trả lời: lặp lại câu hỏi, rồi các địa chỉ đúng loại được hỏi. Tên có
// địa chỉ nhưng không có loại này thì trả lời rỗng, không phải "không tồn tại".
func build(header dnsmessage.Header, question dnsmessage.Question, addresses []netip.Addr) ([]byte, error) {
	builder := dnsmessage.NewBuilder(nil, header)
	if err := builder.StartQuestions(); err != nil {
		return nil, err
	}
	if err := builder.Question(question); err != nil {
		return nil, err
	}
	if err := builder.StartAnswers(); err != nil {
		return nil, err
	}
	// TTL 0: không ai được nhớ câu trả lời, để lần hỏi sau thấy địa chỉ mới.
	record := dnsmessage.ResourceHeader{Name: question.Name, Class: dnsmessage.ClassINET, TTL: 0}
	for _, address := range addresses {
		var err error
		switch {
		case question.Type == dnsmessage.TypeA && address.Is4():
			err = builder.AResource(record, dnsmessage.AResource{A: address.As4()})
		case question.Type == dnsmessage.TypeAAAA && address.Is6():
			err = builder.AAAAResource(record, dnsmessage.AAAAResource{AAAA: address.As16()})
		}
		if err != nil {
			return nil, err
		}
	}
	return builder.Finish()
}
