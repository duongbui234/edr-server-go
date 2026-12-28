package apigateway

// Hai tuyến gửi lại bằng tay của trang Tích hợp (06.22 mục 9.2). Gateway chỉ kiểm khuôn của
// yêu cầu; khoảng giờ, khoảng chưa gửi và tình trạng đích do Integration Service kiểm.

import (
	"context"
	"net/http"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	integrations "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// resendRPCTimeout là hạn của hai RPC gửi lại. Dài hơn integrationRPCTimeout vì tạo lần gửi
// lại còn hỏi broker (dịch vụ cho việc đó 5 giây) rồi mới ghi PostgreSQL.
const resendRPCTimeout = 10 * time.Second

// siemResendRequestJSON là thân POST …/siem/resends: hoặc {from, to}, hoặc {gap_id}. Con trỏ
// để phân biệt trường vắng với chuỗi rỗng.
type siemResendRequestJSON struct {
	From  *string `json:"from"`   // Đầu khoảng gửi lại, RFC3339.
	To    *string `json:"to"`     // Cuối khoảng gửi lại, RFC3339.
	GapID *string `json:"gap_id"` // Gửi lại đúng khoảng chưa gửi này.
}

// siemResendCreatedJSON là thân trả về 202: ID để theo dõi và huỷ.
type siemResendCreatedJSON struct {
	ID string `json:"id"` // ID của lần gửi lại vừa tạo.
}

// startSIEMResend tạo một lần gửi lại. Trả 202 vì việc gửi còn chạy sau câu trả lời.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu.
//   - actor:   danh tính do Check trả.
//
// Thân sai khuôn, có trường lạ hay có cả gap_id lẫn from/to là 400; giờ không đọc được là 422;
// lỗi của dịch vụ đi qua writeIntegrationError.
func (g *gateway) startSIEMResend(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.integrationRequest(w, r, session) {
		return
	}
	var body siemResendRequestJSON
	// Hai cách chọn loại trừ nhau: nhận cả hai thì phải đoán người dùng muốn gửi lại cái gì.
	if !readJSON(w, r, &body) || body.GapID != nil && (body.From != nil || body.To != nil) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	request := &integrationv1.StartSiemResendRequest{Actor: adminActor(actor), RequestId: session.GetRequestId()}
	fields := map[string]string{} // Ô không đọc được → mã.
	// optional đọc một mốc giờ của thân; vắng thì trả nil để dịch vụ báo REQUIRED.
	optional := func(name string, text *string) *timestamppb.Timestamp {
		if text == nil {
			return nil
		}
		at, ok := queryTime(*text)
		if !ok {
			fields[name] = integrations.FieldInvalid
		}
		return at
	}
	request.From, request.To = optional("from", body.From), optional("to", body.To)
	if body.GapID != nil {
		if *body.GapID == "" { // Rỗng ở gRPC nghĩa là "theo giờ": chặn ở đây để báo đúng ô.
			fields["gap_id"] = integrations.FieldInvalid
		}
		request.GapId = *body.GapID
	}
	if len(fields) > 0 {
		writeFieldError(w, session.GetRequestId(), http.StatusUnprocessableEntity, auth.ValidationFailed, "Dữ liệu không đáp ứng yêu cầu.", fields)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), resendRPCTimeout)
	defer cancel()
	out, err := g.integrations.StartSiemResend(ctx, request)
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusAccepted, siemResendCreatedJSON{ID: out.GetId()})
}

// cancelSIEMResend huỷ lần gửi lại đang chạy. Không nhận thân; ID không đúng dạng là 400.
// Tham số như startSIEMResend.
func (g *gateway) cancelSIEMResend(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.integrationRequest(w, r, session) {
		return
	}
	id := r.PathValue(integrations.SIEMResendID)
	if !queryUUID(id) || r.ContentLength != 0 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), resendRPCTimeout)
	defer cancel()
	if _, err := g.integrations.CancelSiemResend(ctx, &integrationv1.CancelSiemResendRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), Id: id,
	}); err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, struct{}{}) // Trạng thái mới đọc ở GET /api/v1/integrations.
}
