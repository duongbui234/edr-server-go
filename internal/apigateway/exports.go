package apigateway

// Các tuyến xuất tệp chạy nền (LLD 9.9 mục 8 và 10). Identity & Access đã kiểm quyền
// events.export, và Origin cùng CSRF cho tuyến tạo và huỷ; Event Search kiểm lại vai trò, chủ
// việc, câu truy vấn và ghi kiểm toán. API Gateway chỉ đổi khuôn và chuyển tệp.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// registerExports nối bốn tuyến xuất tệp. Cả bốn cùng đòi events.export, nên mỗi lần liệt
// kê, tải hay huỷ đều hỏi lại quyền hiện tại của người dùng.
func (g *gateway) registerExports() {
	g.protected(http.MethodGet, events.ExportsPath, events.EventsExport, g.listExports)
	g.protected(http.MethodPost, events.ExportsPath, events.EventsExport, g.createExport)
	g.protected(http.MethodGet, events.ExportFilePath, events.EventsExport, g.downloadExport)
	g.protected(http.MethodPost, events.ExportCancelPath, events.EventsExport, g.cancelExport)
}

// exportBody là thân của tuyến tạo việc. Không có agent_id hay class_uid: Console ghép hai
// bộ lọc đó vào query, để bản ghi kiểm toán đọc được đúng câu đã xuất.
type exportBody struct {
	Query     string `json:"query"`      // Câu pipe; rỗng là mọi sự kiện trong khoảng.
	From      string `json:"from"`       // Cận dưới, RFC 3339 tới mili giây.
	To        string `json:"to"`         // Cận trên, không gồm.
	TimeBasis string `json:"time_basis"` // event hoặc received.
	Format    string `json:"format"`     // csv hoặc jsonl.
	GroupID   string `json:"group_id"`   // Nhóm Máy lúc nhận, gồm nhóm con; rỗng là không lọc.
}

// exportJSON là một việc xuất trả cho Console.
type exportJSON struct {
	JobID     string `json:"job_id"`     // UUID của việc, dùng để tải, huỷ, xoá.
	Query     string `json:"query"`      // Câu đã ghép các ô lọc; rỗng là mọi sự kiện trong khoảng.
	From      string `json:"from"`       // UTC, ba chữ số mili giây, như mọi mốc dưới đây.
	To        string `json:"to"`         // Cận trên của khoảng, không tính chính nó.
	TimeBasis string `json:"time_basis"` // Khoảng lọc theo giờ nào: event hoặc received.
	Format    string `json:"format"`     // csv hoặc jsonl.
	State     string `json:"state"`      // queued, running, done, failed hoặc cancelled.
	// GroupID là nhóm Máy đã chọn lúc bấm Xuất, để trang ghi "Nhóm: Kế toán và nhóm con"; vắng là không lọc.
	GroupID string `json:"group_id,omitempty"`
	// Reason là mã lý do hỏng của việc failed, hoặc EXPORT_SCOPE_CHANGED trên việc done
	// mà người xem không còn đủ phạm vi để tải.
	Reason    string `json:"reason,omitempty"`
	RowCount  int64  `json:"row_count"`            // Số sự kiện đã ghi vào tệp tới lúc này.
	CreatedAt string `json:"created_at"`           // Lúc bấm Xuất.
	ExpiresAt string `json:"expires_at,omitempty"` // Hết tải được; chỉ việc đã kết thúc có.
}

// publicExport chuyển một việc của RPC thành JSON.
func publicExport(job *es.ExportJob) exportJSON {
	out := exportJSON{
		JobID: job.GetJobId(), Query: job.GetQuery(), From: eventTime(job.GetFrom()), To: eventTime(job.GetTo()),
		TimeBasis: job.GetTimeBasis(), Format: job.GetFormat(), State: job.GetState(), Reason: job.GetReason(),
		RowCount: job.GetRowCount(), CreatedAt: eventTime(job.GetCreatedAt()), GroupID: job.GetGroupId(),
	}
	if job.GetExpiresAt() != nil { // Mốc vắng mà đem định dạng sẽ ra năm 1970.
		out.ExpiresAt = eventTime(job.GetExpiresAt())
	}
	return out
}

// createExport tạo một việc xuất chạy nền và trả việc đó với mã 201. Câu sai trả 400
// EVENT_QUERY_INVALID kèm vị trí; đang có việc chưa xong trả 409 EXPORT_IN_PROGRESS; lọc
// theo nhóm ngoài phạm vi trả 403, chưa bung được nhóm trả 503 và không có việc nào.
func (g *gateway) createExport(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	var body exportBody
	if r.URL.RawQuery != "" || !readEventBody(w, r, &body) {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	req := &es.CreateExportRequest{
		Actor: adminActor(actor), // Danh tính và phạm vi từ Check, không nhận từ thân.
		Query: body.Query, TimeBasis: body.TimeBasis, Format: body.Format,
		GroupId: body.GroupID, // Nhớ cùng việc để trang ghi tên nhóm.
	}
	var fromOK, toOK bool
	req.From, fromOK = bodyTime(body.From)
	req.To, toOK = bodyTime(body.To)
	if !fromOK || !toOK || body.GroupID != "" && !queryUUID(body.GroupID) {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	if g.events == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	var err error
	if req.GroupIds, err = g.resolveGroupFilter(r.Context(), req.Actor, body.GroupID); err != nil {
		writeGroupFilterError(w, id, err)
		return
	}
	out, err := g.events.CreateExport(r.Context(), req)
	if err != nil {
		writeExportError(w, id, err)
		return
	}
	writeJSON(w, http.StatusCreated, publicExport(out.GetJob()))
}

// listExports trả các việc của người xem trong 24 giờ, mới nhất trước. Không nhận tham số.
func (g *gateway) listExports(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	if r.URL.RawQuery != "" {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	if g.events == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	out, err := g.events.ListExports(r.Context(), &es.ListExportsRequest{Actor: adminActor(actor)})
	if err != nil {
		writeExportError(w, id, err)
		return
	}
	items := make([]exportJSON, 0, len(out.GetItems())) // [] chứ không phải null.
	for _, job := range out.GetItems() {
		items = append(items, publicExport(job))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// cancelExport huỷ một việc chưa xong, hoặc xoá tệp của việc đã xong, rồi trả việc sau
// khi huỷ. Yêu cầu không có thân; ID sai khuôn hay thân lạ trả 400.
func (g *gateway) cancelExport(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	jobID := r.PathValue("job_id")
	if uuid.Validate(jobID) != nil || r.URL.RawQuery != "" {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	if !emptyBody(w, r, session) {
		return
	}
	if g.events == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	out, err := g.events.CancelExport(r.Context(), &es.CancelExportRequest{Actor: adminActor(actor), JobId: jobID})
	if err != nil {
		writeExportError(w, id, err)
		return
	}
	writeJSON(w, http.StatusOK, publicExport(out.GetJob()))
}

// downloadExport chuyển tệp của một việc đã xong từ Event Search tới trình duyệt, từng
// phần một, không giữ cả tệp trong bộ nhớ. Lỗi trước byte đầu tiên ra JSON như mọi tuyến;
// lỗi sau đó huỷ kết nối, để tệp dở không trông như đủ.
func (g *gateway) downloadExport(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	jobID := r.PathValue("job_id")
	if uuid.Validate(jobID) != nil || r.URL.RawQuery != "" {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	if g.events == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	// Tệp 100.000 sự kiện tới khoảng 130 MB. Hạn ghi chung 60 giây của cổng HTTPS sẽ cắt
	// nó trên đường dưới 2,2 MB/s, nên riêng tuyến này được 10 phút. Hạn của kết nối là
	// giờ thật của máy, không phải đồng hồ g.now mà test đặt được.
	deadline := time.Now().Add(events.DownloadTimeout)
	// ErrNotSupported chỉ xảy ra khi ResponseWriter không có kết nối thật (httptest).
	if err := http.NewResponseController(w).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	// Interceptor của kết nối gRPC chỉ đặt hạn cho RPC một phản hồi.
	ctx, cancel := context.WithDeadline(r.Context(), deadline)
	defer cancel()
	stream, err := g.events.DownloadExport(ctx, &es.DownloadExportRequest{Actor: adminActor(actor), JobId: jobID})
	if err != nil {
		writeExportError(w, id, err)
		return
	}
	first, err := stream.Recv() // Phần đầu mang việc; Event Search đã ghi kiểm toán trước khi gửi.
	if err != nil {
		writeExportError(w, id, err)
		return
	}
	// Đuôi tệp và loại nội dung lấy từ bảng cố định, không ghép chuỗi nhận được vào header.
	var extension, contentType string
	switch first.GetJob().GetFormat() {
	case events.ExportCSV:
		extension, contentType = "csv", "text/csv; charset=utf-8"
	case events.ExportJSONL:
		extension, contentType = "jsonl", "application/x-ndjson"
	default:
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	header := w.Header()
	header.Set("Content-Type", contentType)
	// Tên tệp do server đặt theo giờ tạo việc, nên tải lại vẫn cùng tên.
	header.Set("Content-Disposition", `attachment; filename="edr-events-`+
		first.GetJob().GetCreatedAt().AsTime().UTC().Format("20060102-150405")+"."+extension+`"`)
	header.Set("Cache-Control", "no-store")         // Dữ liệu sự kiện, không để bộ đệm nào giữ lại.
	header.Set("X-Content-Type-Options", "nosniff") // Ô có chữ lấy từ máy bị theo dõi, không để trình duyệt đoán là HTML.
	for {
		part, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			// Header 200 đã đi: chỉ còn cách đứt kết nối. net/http bắt riêng giá trị này,
			// không in ngăn xếp.
			panic(http.ErrAbortHandler)
		}
		if _, err := w.Write(part.GetData()); err != nil { // #nosec G705 -- tệp tải về với Content-Type cố định và nosniff.
			panic(http.ErrAbortHandler) // Người tải đã đóng kết nối hoặc hết hạn ghi.
		}
	}
}

// writeExportError thêm các lỗi riêng của xuất tệp vào writeEventError. Ở các tuyến này
// PERMISSION_DENIED là câu trả lời thật: vai trò người này không được xuất.
func writeExportError(w http.ResponseWriter, id string, err error) {
	switch code, reason := status.Code(err), rpcerr.Reason(err); {
	case code == codes.AlreadyExists && reason == events.ExportInProgressReason:
		writeError(w, id, http.StatusConflict, reason, "Bạn còn một việc xuất chưa xong. Đợi việc đó xong rồi tạo việc mới.")
	case code == codes.FailedPrecondition && reason == events.ExportNotReadyReason:
		writeError(w, id, http.StatusConflict, reason, "Tệp này chưa tải được. Xem trạng thái ở trang Tệp xuất.")
	case code == codes.FailedPrecondition && reason == events.ExportStaleReason:
		writeError(w, id, http.StatusConflict, reason, "Phạm vi dữ liệu bị chặn đã đổi sau khi tạo tệp, nên tệp đã bị xoá. Hãy xuất lại.")
	case code == codes.ResourceExhausted && reason == events.ExportStorageFullReason:
		writeError(w, id, http.StatusServiceUnavailable, reason, "Kho tệp xuất đã đầy. Xoá tệp không cần nữa, hoặc đợi tệp cũ hết hạn rồi thử lại.")
	case code == codes.PermissionDenied && reason == events.ExportScopeChangedReason:
		writeError(w, id, http.StatusForbidden, reason, "Quyền xem của bạn đã hẹp hơn lúc tạo tệp. Hãy xuất lại.")
	case code == codes.PermissionDenied:
		writeAuthError(w, id, auth.Forbidden)
	default:
		writeEventError(w, id, err)
	}
}
