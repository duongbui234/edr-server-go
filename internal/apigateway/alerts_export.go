package apigateway

import (
	"mime"
	"net/http"

	"google.golang.org/grpc"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	alerts "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// alertExportBody là thân của POST /alerts/export (06.19 mục 9.2). Người xuất
// không nằm ở đây: lấy từ phiên đã kiểm.
type alertExportBody struct {
	AlertIDs []string `json:"alert_ids"` // 1 tới 100 cảnh báo; Alert Management kiểm số lượng và khuôn ID.
	Format   string   `json:"format"`    // "cef" hoặc "stix".
}

// exportFormats đổi tên khuôn của REST sang hợp đồng nội bộ và đuôi tệp tải về.
var exportFormats = map[string]struct {
	rpc       alertsv1.ExportFormat // Giá trị gửi Alert Management.
	extension string                // Đuôi tên tệp, để hệ điều hành mở đúng công cụ.
}{
	alerts.CEFFormat:  {alertsv1.ExportFormat_EXPORT_FORMAT_CEF, ".cef"},
	alerts.STIXFormat: {alertsv1.ExportFormat_EXPORT_FORMAT_STIX, ".stix.json"},
}

// exportAlerts trả tệp CEF hoặc STIX của các cảnh báo đã chọn để trình duyệt tải
// về. Check đã kiểm vai trò, Origin và CSRF trước khi tới đây; Alert Management
// kiểm phạm vi nhóm và ghi kiểm toán. Thân sai khuôn trả 400, có cảnh báo ngoài
// phạm vi trả 404, tệp quá cỡ trả 422. Tham số như listAlerts.
func (g *gateway) exportAlerts(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body alertExportBody
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	if err != nil || contentType != "application/json" || r.URL.RawQuery != "" ||
		!readJSONWithin(w, r, &body, alerts.MaxExportBody) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	format, ok := exportFormats[body.Format]
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.alerts.ExportAlerts(r.Context(), &alertsv1.ExportAlertsRequest{
		Actor:    adminActor(actor), // Người xuất, từ Check.
		AlertIds: body.AlertIDs,     // Đúng thứ tự người dùng chọn.
		Format:   format.rpc,        // Khuôn tệp.
	}, grpc.MaxCallRecvMsgSize(alerts.MaxExportMessage)) // Tệp tới 8 MiB, trên mức 4 MiB mặc định của gRPC.
	if err != nil {
		writeAlertError(w, session.GetRequestId(), err)
		return
	}
	header := w.Header()
	header.Set("Content-Type", out.GetContentType())
	// attachment: trình duyệt lưu tệp thay vì hiển thị. Tên tệp do server đặt, không
	// lấy gì từ người dùng hay từ cảnh báo.
	header.Set("Content-Disposition", `attachment; filename="edr-canh-bao-`+g.now().UTC().Format("20060102-150405")+format.extension+`"`)
	header.Set("Cache-Control", "no-store")         // Dữ liệu cảnh báo, không để bộ đệm nào giữ lại.
	header.Set("X-Content-Type-Options", "nosniff") // Tệp chứa dữ liệu do máy trạm gửi lên, không để trình duyệt đoán là HTML.
	// Lỗi ghi chỉ có thể do người dùng đã đóng kết nối.
	_, _ = w.Write(out.GetContent()) // #nosec G705 -- tệp tải về với Content-Type cố định và nosniff, không được hiển thị như trang.
}
