package main

// proto.go – nạp uplink.proto (chép từ 06.1) lúc chạy, không cần protoc.
//
// Sản phẩm thật chạy protoc để sinh code Go có kiểu sẵn (ví dụ uplinkv1.AgentFrame).
// Lab không có protoc, nên dịch .proto ngay lúc chạy bằng protocompile, rồi
// dùng dynamicpb: một message "chung" đặt/đọc trường theo tên. Dữ liệu ra
// trên dây giống hệt code sinh sẵn; chỉ cách viết code khác.

import (
	"context"
	_ "embed" // cho phép //go:embed nhúng file vào chương trình lúc build

	"github.com/bufbuild/protocompile"                // trình dịch .proto viết bằng Go
	"google.golang.org/protobuf/reflect/protoreflect" // mô tả kiểu (descriptor) và giá trị protobuf
	"google.golang.org/protobuf/types/dynamicpb"      // message dựng theo descriptor lúc chạy
)

// uplinkProto chứa toàn bộ nội dung file uplink.proto, được nhúng vào chương
// trình lúc build. Nhờ vậy chạy `go run .` ở thư mục nào cũng đọc được.
//
//go:embed uplink.proto
var uplinkProto string

// Schema giữ bản mô tả (descriptor) của file uplink.proto đã dịch.
// Descriptor cho biết mỗi message có trường nào, số thứ tự bao nhiêu, kiểu gì.
type Schema struct {
	// fd: descriptor của cả file, từ đó tra ra từng message theo tên.
	fd protoreflect.FileDescriptor
}

// LoadSchema dịch uplink.proto thành descriptor. Gọi một lần lúc khởi động.
// Trả về *Schema. Dừng chương trình nếu .proto có lỗi cú pháp (qua must).
func LoadSchema() *Schema {
	c := protocompile.Compiler{
		// Resolver: chỗ trình dịch tìm nội dung file khi gặp tên file.
		// Ở đây là một map trong bộ nhớ: tên "uplink.proto" → chuỗi đã nhúng,
		// nên không cần file trên đĩa.
		Resolver: &protocompile.SourceResolver{
			Accessor: protocompile.SourceAccessorFromMap(map[string]string{"uplink.proto": uplinkProto}),
		},
	}
	// Compile trả danh sách file đã dịch, theo thứ tự tên đưa vào; chỉ có một.
	files := must(c.Compile(context.Background(), "uplink.proto"))
	return &Schema{fd: files[0]}
}

// New tạo một message rỗng theo tên kiểu trong .proto.
//
// Tham số:
//   - name: tên message, không kèm package, ví dụ "AgentFrame", "UplinkBatch".
//
// Tên sai thì ByName trả nil và NewMessage panic: lab dừng ngay để lộ lỗi.
func (s *Schema) New(name string) *dynamicpb.Message {
	return dynamicpb.NewMessage(s.fd.Messages().ByName(protoreflect.Name(name)))
}

// Các hàm dưới đây đặt/đọc trường theo tên, để code lab đọc gần với file .proto
// (set(b, "first_seq", …) thay vì b.Set(descriptor của trường số 2, …)).

// set gán giá trị cho một trường của message.
//
// Tham số:
//   - m:     message cần sửa.
//   - field: tên trường đúng như trong .proto, ví dụ "first_seq".
//   - v:     giá trị đã bọc bằng các hàm vEnum, vI64, vStr…; kiểu phải khớp
//     kiểu trường, sai thì panic.
//
// Gán vào một trường thuộc oneof (ví dụ "batch" trong AgentFrame.body) sẽ tự
// xoá trường khác cùng oneof.
func set(m *dynamicpb.Message, field string, v protoreflect.Value) {
	m.Set(m.Descriptor().Fields().ByName(protoreflect.Name(field)), v)
}

// get đọc giá trị một trường của message.
//
// Tham số:
//   - m:     message cần đọc (nhận protoreflect.Message để đọc được cả message con).
//   - field: tên trường trong .proto.
//
// Trả về protoreflect.Value; gọi tiếp .Int(), .Uint(), .Enum(), .Message()…
// tuỳ kiểu trường. Trường chưa đặt thì trả giá trị mặc định (0, rỗng).
func get(m protoreflect.Message, field string) protoreflect.Value {
	return m.Get(m.Descriptor().Fields().ByName(protoreflect.Name(field)))
}

// which cho biết trường nào đang được đặt trong oneof "body" của frame.
// AgentFrame và GatewayFrame đều có oneof body: mỗi frame chỉ mang một loại
// nội dung (hello, batch, ack, reject…), và bên nhận dùng hàm này để rẽ nhánh.
//
// Tham số:
//   - m: một AgentFrame hoặc GatewayFrame.
//
// Trả về tên trường, ví dụ "batch" hoặc "ack"; chuỗi rỗng nếu chưa đặt trường nào.
func which(m protoreflect.Message) string {
	f := m.WhichOneof(m.Descriptor().Oneofs().ByName("body"))
	if f == nil {
		return ""
	}
	return string(f.Name())
}

// Các hàm bọc giá trị Go thành protoreflect.Value để truyền vào set.
// Mỗi hàm ứng với một kiểu trường trong .proto:

// vEnum bọc số của một giá trị enum (ví dụ 1 = STREAM_TELEMETRY).
func vEnum(n int32) protoreflect.Value { return protoreflect.ValueOfEnum(protoreflect.EnumNumber(n)) }

// vI64 bọc số nguyên có dấu 64 bit, cho trường int64 (first_seq, acked_seq…).
func vI64(n int64) protoreflect.Value { return protoreflect.ValueOfInt64(n) }

// vU32 bọc số nguyên không dấu 32 bit, cho trường uint32 (count, payload_version…).
func vU32(n uint32) protoreflect.Value { return protoreflect.ValueOfUint32(n) }

// vStr bọc chuỗi, cho trường string.
func vStr(s string) protoreflect.Value { return protoreflect.ValueOfString(s) }

// vBytes bọc mảng byte, cho trường bytes (ví dụ payload chứa một message đã mã hoá).
func vBytes(b []byte) protoreflect.Value { return protoreflect.ValueOfBytes(b) }

// vMsg bọc một message con, cho trường có kiểu message (ví dụ AgentFrame.batch).
func vMsg(m *dynamicpb.Message) protoreflect.Value { return protoreflect.ValueOfMessage(m) }
