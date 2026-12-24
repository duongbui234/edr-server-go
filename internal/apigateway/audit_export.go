package apigateway

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// auditExportTimeout là hạn của cả luồng ExportAuditRecords: đọc tới 10.000 dòng
// rồi gửi theo lô. Ngắn hơn WriteTimeout 60 giây của cổng HTTPS để còn ghi tệp.
const auditExportTimeout = 30 * time.Second

// maxParallelExports là số lượt xuất chạy cùng lúc của một bản Gateway. Mỗi
// lượt giữ tới 64 MiB details và cả tệp CSV trong bộ nhớ, ở đây lẫn ở Identity
// & Access, nơi còn phục vụ đăng nhập. Đề xuất của người viết, chưa chốt
// (06.23 mục 8.7).
const maxParallelExports = 2

// auditExportColumns là dòng tiêu đề của tệp, cùng tên trường với GET /audit.
var auditExportColumns = []string{
	"id", "occurred_at", "service", "event_type", "actor_type", "actor_id", "actor_username", "actor_ip",
	"agent_id", "action", "object_type", "object_id", "outcome", "reason_code", "operation_reason",
	"request_id", "details", "received_at",
}

// auditExportBody là thân của POST /audit/export: cùng bộ lọc với query của
// GET /audit; trường rỗng hoặc vắng là không lọc.
type auditExportBody struct {
	Actor      string `json:"actor"`       // ID người thực hiện hoặc tên đăng nhập.
	Action     string `json:"action"`      // Hành động.
	ObjectType string `json:"object_type"` // Loại đối tượng.
	ObjectID   string `json:"object_id"`   // ID đối tượng.
	Service    string `json:"service"`     // Nơi ghi.
	Outcome    string `json:"outcome"`     // success hoặc failure.
	From       string `json:"from"`        // Cận dưới RFC 3339, gồm.
	To         string `json:"to"`          // Cận trên RFC 3339, không gồm.
}

// filter đổi thân thành bộ lọc của RPC. Trả false khi một giờ sai khuôn; khuôn
// của các trường còn lại do Identity & Access kiểm.
func (b auditExportBody) filter() (*iam.AuditFilter, bool) {
	out := &iam.AuditFilter{
		Actor: b.Actor, Action: b.Action, ObjectType: b.ObjectType, ObjectId: b.ObjectID,
		Service: b.Service, Outcome: b.Outcome,
	}
	var ok bool
	if b.From != "" {
		if out.From, ok = queryTime(b.From); !ok {
			return nil, false
		}
	}
	if b.To != "" {
		if out.To, ok = queryTime(b.To); !ok {
			return nil, false
		}
	}
	return out, true
}

// exportAuditRecords trả tệp CSV của mọi dòng khớp bộ lọc (06.23 mục 8.7). Check
// đã kiểm vai trò, Origin và CSRF; Identity & Access kiểm lại và ghi
// audit.export trước khi gửi dòng đầu. Tệp chỉ được viết ra khi đã nhận hết
// luồng, nên lỗi giữa chừng không ra tệp dở. Quá maxParallelExports lượt thì
// lượt sau chờ. Thân sai trả 400, vượt trần trả 422; luồng lỗi, quá hạn hay chờ
// chỗ quá hạn trả 503.
//
// Tham số như listAuditRecords.
func (g *gateway) exportAuditRecords(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, _ *iam.CheckedIdentity) {
	var body auditExportBody
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	if err != nil || contentType != "application/json" || r.URL.RawQuery != "" || !readJSON(w, r, &body) {
		writeAuthError(w, session.GetRequestId(), contract.InvalidRequest)
		return
	}
	filter, ok := body.filter()
	if !ok {
		writeAuthError(w, session.GetRequestId(), contract.InvalidRequest)
		return
	}
	// Interceptor của kết nối chỉ đặt hạn cho RPC một phản hồi.
	ctx, cancel := context.WithTimeout(r.Context(), auditExportTimeout)
	defer cancel()
	// Thời gian chờ chỗ tính vào hạn của lượt, nên không yêu cầu nào treo lâu
	// hơn auditExportTimeout. Chỗ được giữ tới khi ghi xong tệp.
	select {
	case g.exportSlots <- struct{}{}:
		defer func() { <-g.exportSlots }()
	case <-ctx.Done():
		writeAuthError(w, session.GetRequestId(), contract.Unavailable)
		return
	}
	stream, err := g.auth.ExportAuditRecords(ctx, &iam.ExportAuditRecordsRequest{Session: session, Filter: filter})
	if err != nil {
		writeRPCError(w, session.GetRequestId(), err)
		return
	}
	var file bytes.Buffer
	file.WriteString("\ufeff") // BOM để Excel đọc UTF-8, không đoán theo bảng mã của máy.
	rows := csv.NewWriter(&file)
	rows.UseCRLF = true // RFC 4180.
	// Ghi vào bytes.Buffer không lỗi; lỗi của csv.Writer được xét một lần ở rows.Error.
	_ = rows.Write(auditExportColumns)
	for {
		batch, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeRPCError(w, session.GetRequestId(), err)
			return
		}
		for _, record := range batch.GetItems() {
			item, ok := toAuditRecordJSON(record)
			if !ok {
				writeAuthError(w, session.GetRequestId(), contract.Unavailable)
				return
			}
			_ = rows.Write(auditCSVRow(item))
		}
	}
	rows.Flush()
	if rows.Error() != nil {
		writeAuthError(w, session.GetRequestId(), contract.Unavailable)
		return
	}
	header := w.Header()
	header.Set("Content-Type", "text/csv; charset=utf-8")
	// Tên tệp do server đặt, không lấy gì từ người dùng hay từ bản ghi.
	header.Set("Content-Disposition", `attachment; filename="edr-audit-`+g.now().UTC().Format("20060102-150405")+`.csv"`)
	header.Set("Cache-Control", "no-store")         // Nhật ký kiểm toán, không để bộ đệm nào giữ lại.
	header.Set("X-Content-Type-Options", "nosniff") // Ô có chữ người dùng gõ, không để trình duyệt đoán là HTML.
	// Lỗi ghi chỉ có thể do người dùng đã đóng kết nối.
	_, _ = w.Write(file.Bytes()) // #nosec G705 -- tệp tải về với Content-Type cố định và nosniff, không được hiển thị như trang.
}

// auditCSVRow trả các ô của một dòng theo thứ tự auditExportColumns. Cột NULL là
// ô rỗng.
func auditCSVRow(r auditRecordJSON) []string {
	cells := []string{
		r.ID, r.OccurredAt.Format(time.RFC3339Nano), r.Service, r.EventType, r.ActorType, text(r.ActorID),
		text(r.ActorUsername), text(r.ActorIP), text(r.AgentID), r.Action, r.ObjectType, text(r.ObjectID),
		r.Outcome, text(r.ReasonCode), text(r.OperationReason), r.RequestID, string(r.Details),
		r.ReceivedAt.Format(time.RFC3339Nano),
	}
	for i, cell := range cells {
		cells[i] = spreadsheetSafe(cell)
	}
	return cells
}

// text đổi trường có thể null thành ô CSV.
func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// spreadsheetSafe chèn ' để bảng tính không chạy chữ trong ô như công thức. Một
// số ô chứa chữ người dùng gõ, hay tên lấy từ máy trạm, nên người mở tệp không
// được bị chúng điều khiển. Hai chỗ phải chặn:
//
//   - đầu ô: ô bắt đầu bằng =, +, -, @, tab hoặc xuống dòng;
//   - giữa ô, ngay sau ";", tab hay xuống dòng: Excel ở máy dùng ";" làm dấu
//     tách (gồm Windows tiếng Việt) cắt dòng tại đó, và dấu ngoặc kép giữa ô
//     không giữ được ô. Dấu ngoặc kép hay dấu cách chen giữa vẫn phải chặn.
//
// cell là chữ của một ô trước khi csv.Writer bọc ngoặc kép. Trả ô đã chèn ',
// hoặc nguyên cell khi không có gì phải chặn.
func spreadsheetSafe(cell string) string {
	var out strings.Builder // Chỉ cấp phát khi phải chèn giữa ô.
	copied := 0             // Số byte đầu của cell đã chép vào out.
	for i := range len(cell) {
		if strings.IndexByte(";\t\r\n", cell[i]) < 0 {
			continue
		}
		rest := strings.TrimLeft(cell[i+1:], `" `)
		if rest != "" && strings.IndexByte("=+-@", rest[0]) >= 0 {
			// ' đứng ngay sau chỗ cắt, nên mảnh bị tách ra luôn bắt đầu bằng nó.
			out.WriteString(cell[copied : i+1])
			out.WriteByte('\'')
			copied = i + 1
		}
	}
	if copied > 0 {
		out.WriteString(cell[copied:])
		cell = out.String()
	}
	if cell != "" && strings.IndexByte("=+-@\t\r\n", cell[0]) >= 0 {
		return "'" + cell
	}
	return cell
}
