package pipe

import (
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// kind là kiểu giá trị của một trường, quyết định phép so và cách kiểm giá trị.
type kind uint8

const (
	text    kind = iota // Chữ: không phân biệt hoa thường, nhận dấu *.
	number              // Số nguyên.
	address             // Địa chỉ IP: nhận cả dải CIDR.
)

// field là một trường dùng được trong truy vấn.
type field struct {
	kind kind
	expr string // Biểu thức SQL trên cột của bảng events. NULL khi sự kiện không có trường này.
}

// column trả trường đọc từ một cột có sẵn hoặc biểu thức trên cột.
func column(k kind, expr string) field { return field{kind: k, expr: expr} }

// inRaw trả trường đọc từ JSON OCSF trong cột raw. path là đường dẫn, các tầng cách
// nhau bằng dấu chấm. Kiểu Nullable để phân biệt trường vắng mặt với giá trị rỗng.
func inRaw(k kind, path string) field {
	keys := "'" + strings.ReplaceAll(path, ".", "', '") + "'"
	switch k {
	case number:
		return field{kind: k, expr: "JSONExtract(raw, " + keys + ", 'Nullable(Int64)')"}
	case address:
		return field{kind: k, expr: "toIPv6OrNull(JSONExtractString(raw, " + keys + "))"} // IPv4 thành dạng ::ffff:a.b.c.d, cùng dạng với cột src_ip.
	default:
		return field{kind: k, expr: "JSONExtract(raw, " + keys + ", 'Nullable(String)')"}
	}
}

// fields là danh mục trường. Chỉ những tên ở đây đi được vào SQL. Tên theo OCSF
// v1.4.0 như Event normalize ghi (06.4 mục 3). Trường có cột riêng thì đọc cột,
// nhanh hơn phân tích JSON nhiều lần. Tám cột của migration 00003 (LLD 9.9 mục 3)
// cho đúng giá trị như đọc JSON; câu quét của internal/eventread phải mang chúng theo.
var fields = map[string]field{
	// Loại và kết quả của sự kiện, mọi sự kiện đều có.
	"class_uid":    column(number, "class_uid"),
	"activity_id":  column(number, "activity_id"),
	"status_id":    column(number, "status_id"),
	"severity_id":  column(number, "severity_id"),
	"category_uid": inRaw(number, "category_uid"),
	"type_uid":     inRaw(number, "type_uid"),

	// Nơi phát sinh, do server gắn từ chứng chỉ của Agent.
	"edr.agent_id":    column(text, "toString(agent_id)"),
	"edr.group_id":    column(text, "toString(group_id)"),
	"edr.event_id":    column(text, "toString(event_id)"),
	"edr.stream":      column(text, "toString(stream)"), // TELEMETRY, ALERT hoặc SCAN.
	"device.hostname": column(text, "nullIf(hostname, '')"),

	// Đăng nhập.
	"user.name":            column(text, "user_name"),
	"user.uid":             inRaw(text, "user.uid"),
	"src_endpoint.ip":      column(address, "src_ip"),
	"logon_type_id":        inRaw(number, "logon_type_id"),
	"logon_type":           inRaw(text, "logon_type"),
	"edr.windows_event_id": inRaw(number, "edr.windows_event_id"),

	// Tiến trình.
	"process.name":               column(text, "process_name"),
	"process.cmd_line":           column(text, "process_cmd_line"),
	"process.pid":                column(number, "process_pid"),
	"process.parent_process.pid": column(number, "parent_pid"),
	"process.integrity_id":       inRaw(number, "process.integrity_id"),
	"process.file.path":          column(text, "process_file_path"),
	"process.user.name":          inRaw(text, "process.user.name"),
	"process.user.uid":           inRaw(text, "process.user.uid"),
	"actor.process.pid":          column(number, "actor_pid"),
	"edr.signer_subject":         inRaw(text, "edr.signer_subject"),

	// Tệp và DLL.
	"file.name":        inRaw(text, "file.name"),
	"file.path":        column(text, "file_path"),
	"module.file.name": inRaw(text, "module.file.name"),
	"module.file.path": inRaw(text, "module.file.path"),

	// Kết nối mạng.
	"src_endpoint.port":            inRaw(number, "src_endpoint.port"),
	"dst_endpoint.ip":              column(address, "dst_ip"),
	"dst_endpoint.port":            inRaw(number, "dst_endpoint.port"),
	"connection_info.direction_id": inRaw(number, "connection_info.direction_id"),
	"connection_info.protocol_num": inRaw(number, "connection_info.protocol_num"),

	// Dịch vụ Windows và tác vụ hẹn giờ.
	"win_service.name":               inRaw(text, "win_service.name"),
	"win_service.cmd_line":           inRaw(text, "win_service.cmd_line"),
	"win_service.service_start_name": inRaw(text, "win_service.service_start_name"),
	"job.name":                       inRaw(text, "job.name"),
	"job.cmd_line":                   inRaw(text, "job.cmd_line"),
	"job.file.path":                  inRaw(text, "job.file.path"),
	"job.user.name":                  inRaw(text, "job.user.name"),
	"edr.run_as":                     inRaw(text, "edr.run_as"),

	// Phát hiện của lớp bảo vệ trên máy. Event normalize luôn ghi đúng một loại.
	"finding_info.uid":   inRaw(text, "finding_info.uid"),
	"finding_info.types": column(text, "JSONExtract(raw, 'finding_info', 'types', 1, 'Nullable(String)')"),
	"action_id":          inRaw(number, "action_id"),
	"disposition_id":     inRaw(number, "disposition_id"),
	"edr.tamper_type":    inRaw(text, "edr.tamper_type"),
}

// Fields trả tên mọi trường dùng được trong truy vấn, đã sắp, để hiện cho người
// viết luật.
func Fields() []string { return slices.Sorted(maps.Keys(fields)) }

// entity trả biểu thức String không NULL của trường, đã đưa về một cách viết.
func (f field) entity() string {
	switch f.kind {
	case address:
		// Kho lưu IPv4 dạng ::ffff:192.0.2.10; người dùng và IoC viết 192.0.2.10.
		return `ifNull(replaceRegexpOne(toString(` + f.expr + `), '^::ffff:([0-9.]+)$', '\\1'), '')`
	case number:
		return "ifNull(toString(" + f.expr + "), '')"
	default:
		return "ifNull(lowerUTF8(" + f.expr + "), '')"
	}
}

// maxGroupValue là số ký tự nhiều nhất của một giá trị đếm, bằng giá trị đối tượng
// của cảnh báo đếm (LLD 9.9 mục 6).
const maxGroupValue = 512

// Grouping là cách đếm theo một trường sau "stats count by". Chỉ GroupingBy tạo được
// giá trị dùng được.
type Grouping struct{ field field }

// GroupingBy trả cách đếm theo trường name. Trả lỗi bọc ErrInvalid khi name không có
// trong danh mục: tên có thể do trình duyệt gửi lên khi mở một nhóm.
func GroupingBy(name string) (Grouping, error) {
	f, ok := fields[name]
	if !ok {
		return Grouping{}, fmt.Errorf("%w: không có trường %q", ErrInvalid, name)
	}
	return Grouping{f}, nil
}

// Value trả biểu thức String của giá trị đếm, NULL khi sự kiện không có trường này để
// đếm được riêng. Cùng cách viết với trường gộp của luật đếm: chữ về chữ thường,
// IPv4 ở dạng thường; chữ cắt ở maxGroupValue ký tự.
func (g Grouping) Value() string {
	switch g.field.kind {
	case address:
		return `replaceRegexpOne(toString(` + g.field.expr + `), '^::ffff:([0-9.]+)$', '\\1')`
	case number:
		return "toString(" + g.field.expr + ")"
	default:
		return "leftUTF8(lowerUTF8(" + g.field.expr + "), " + strconv.Itoa(maxGroupValue) + ")"
	}
}

// Equals trả biểu thức 0 hoặc 1: giá trị đếm của dòng đúng bằng value; value nil là
// "không có trường này". So bằng đúng biểu thức đã đếm, nên mở một nhóm thì ra đúng
// các sự kiện của nhóm: dấu * trong giá trị không thành ký tự đại diện, giá trị bị
// cắt vẫn khớp. value đi qua bind, không ghép vào SQL.
func (g Grouping) Equals(bind Bind, value *string) string {
	if value == nil {
		return "isNull(" + g.Value() + ")"
	}
	return "ifNull(" + g.Value() + " = " + bind("String", *value) + ", 0)"
}

// compare kiểm phép và giá trị người dùng gõ rồi trả phép so của SQL.
//
//   - op:  "=", "!=", ">", "<", ">=" hoặc "<=".
//   - raw: giá trị đã bỏ dấu nháy, khác rỗng.
//
// badOp cho biết lỗi nằm ở phép so chứ không ở giá trị, để báo đúng vị trí. Lỗi là
// thông điệp cho người viết luật.
func (f field) compare(op, raw string) (c comparison, badOp bool, err error) {
	if f.kind == number {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return c, false, fmt.Errorf("trường này cần một số nguyên, không nhận %q", raw)
		}
		return comparison{field: f, op: op, typ: "Int64", values: []string{strconv.FormatInt(n, 10)}}, false, nil
	}
	if op != "=" && op != "!=" {
		return c, true, fmt.Errorf("trường này chỉ so được bằng =, != hoặc IN")
	}
	not := ""
	if op == "!=" {
		not = "NOT "
	}
	if f.kind == address {
		first, last, err := ipRange(raw)
		if err != nil {
			return c, false, err
		}
		return comparison{field: f, op: not + "BETWEEN", typ: "IPv6", values: []string{first, last}}, false, nil
	}
	return comparison{field: f, op: not + "ILIKE", typ: "String", values: []string{likePattern(raw)}}, false, nil
}

// likePattern đổi chuỗi có dấu * thành mẫu của ILIKE. Ba ký tự có nghĩa riêng trong
// mẫu được thoát trước, nên người dùng gõ sao thì khớp vậy.
func likePattern(raw string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`, `*`, `%`).Replace(raw)
}

// ipRange trả địa chỉ đầu và cuối của một IP hoặc dải CIDR, dạng IPv6 như kho lưu.
func ipRange(raw string) (first, last string, err error) {
	bad := fmt.Errorf("%q không phải địa chỉ IP hay dải CIDR", raw)
	var addr netip.Addr
	bits := -1 // -1: một địa chỉ, không phải dải.
	if strings.Contains(raw, "/") {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return "", "", bad
		}
		addr, bits = prefix.Addr(), prefix.Bits()
	} else if addr, err = netip.ParseAddr(raw); err != nil || addr.Zone() != "" { // Vùng (%eth0) chỉ có nghĩa trên một máy.
		return "", "", bad
	}
	switch {
	case bits < 0:
		bits = 128
	case addr.Is4():
		bits += 96 // Phần ::ffff: đứng trước IPv4.
	}
	low, high := addr.As16(), addr.As16()
	for i := bits; i < 128; i++ {
		mask := byte(0x80) >> (i % 8)
		low[i/8] &^= mask
		high[i/8] |= mask
	}
	return netip.AddrFrom16(low).String(), netip.AddrFrom16(high).String(), nil
}
