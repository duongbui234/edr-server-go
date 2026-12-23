package apigateway

// Các tuyến xử lý khoảng trống phát hiện (06.16 mục 7 và 10): quyết quét bù hay bỏ qua
// một khoảng đang chờ, và yêu cầu quét lại một đoạn đã qua. Danh sách khoảng trống đi
// cùng tuyến đọc lượt chạy thử (rules_preview.go). API Gateway chỉ chuyển tiếp; mọi phép
// kiểm nghiệp vụ và kiểm toán nằm ở Detection engine.

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// gapDecisionBody là thân của POST /scans/{scan_id}/resolve.
type gapDecisionBody struct {
	// Scan là con trỏ để phân biệt "false" với vắng mặt: vắng mặt mà coi là false thì
	// một thân thiếu trường thành lệnh bỏ qua.
	Scan *bool  `json:"scan"` // true: quét bù. false: bỏ qua.
	Note string `json:"note"` // Lý do; bắt buộc khi bỏ qua.
	// From, To là đoạn người quyết đang thấy, chép nguyên từ danh sách việc quét. Bắt
	// buộc: đoạn đã đổi thì Detection engine từ chối.
	From string `json:"from"` // Đầu đoạn, RFC 3339.
	To   string `json:"to"`   // Cuối đoạn.
}

// rescanBody là thân của POST /rules/{rule_id}/rescans.
type rescanBody struct {
	From string `json:"from"` // Đầu đoạn giờ ghi kho, RFC 3339 có múi giờ.
	To   string `json:"to"`   // Cuối đoạn, không tính chính nó.
}

// resolveGap quyết một khoảng trống đang chờ và trả khoảng trống sau khi đổi. Tham số
// như listRules.
func (g *gateway) resolveGap(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("scan_id")
	var body gapDecisionBody
	if uuid.Validate(id) != nil || !readRuleBody(w, r, &body) || body.Scan == nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	from, fromErr := time.Parse(time.RFC3339Nano, body.From)
	to, toErr := time.Parse(time.RFC3339Nano, body.To)
	if fromErr != nil || toErr != nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rules.ResolveGap(r.Context(), &dev1.ResolveGapRequest{
		Actor:  adminActor(actor),     // Người quyết, cho kiểm quyền và kiểm toán.
		ScanId: id,                    // Khoảng trống cần quyết.
		Scan:   *body.Scan,            // Quét bù hay bỏ qua.
		Note:   body.Note,             // Lý do, vào kiểm toán.
		From:   timestamppb.New(from), // Đoạn người quyết đang thấy; đã đổi thì bị từ chối.
		To:     timestamppb.New(to),   // Như From.
	})
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, publicScan(out.GetScan()))
}

// startRescan tạo một việc quét lại và trả nó với mã 201. Lượt quét chạy sau đó ở
// Detection engine; console hỏi tiến độ bằng listScans. Tham số như listRules.
func (g *gateway) startRescan(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("rule_id")
	var body rescanBody
	if uuid.Validate(id) != nil || !readRuleBody(w, r, &body) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	from, fromErr := time.Parse(time.RFC3339Nano, body.From)
	to, toErr := time.Parse(time.RFC3339Nano, body.To)
	if fromErr != nil || toErr != nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rules.StartRescan(r.Context(), &dev1.StartRescanRequest{
		Actor:  adminActor(actor),     // Người yêu cầu, cho kiểm quyền và kiểm toán.
		RuleId: id,                    // Luật cần quét lại.
		From:   timestamppb.New(from), // Đầu đoạn giờ ghi kho.
		To:     timestamppb.New(to),   // Cuối đoạn, không tính chính nó.
	})
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusCreated, publicScan(out.GetScan()))
}
