package apigateway

// Tải gói cập nhật lên theo phần (06.20 mục 6.1 và 9.5). Gateway chỉ chuyển tiếp: mỗi phần
// tối đa 4 MiB nằm trong bộ nhớ tới khi Update Service trả lời, không có gì ghi ra đĩa, và mỗi
// lúc chỉ một phần. Nhờ vậy gói 1 GiB cũng chỉ tốn chừng đó bộ nhớ.

import (
	"bytes"
	"context"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	packages "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// packagePartRPCTimeout là hạn của RPC ghi một phần: Update Service ghi 4 MiB xuống đĩa trong
// lúc giữ khoá dòng, và có thể phải chờ một yêu cầu giống hệt đang chạy. Ngắn hơn WriteTimeout
// 60 giây của cổng HTTPS để còn trả lời.
const packagePartRPCTimeout = 20 * time.Second

// withPackages chặn trước handler khi Gateway chưa được cấu hình địa chỉ Update Service: 503,
// như lúc dịch vụ đã dừng.
func (g *gateway) withPackages(next protectedHandler) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
		if g.packages == nil {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		next(w, r, session, actor)
	}
}

// uploadJSON là một lượt tải gói lên. Bốn trường loại gói, phiên bản, giờ phát hành và số tệp
// có ngay sau phần đầu tiên, khi chữ ký số đã kiểm đúng.
type uploadJSON struct {
	ID              string  `json:"id"`               // UUID của lượt, đi vào đường dẫn của các tuyến sau.
	FileName        string  `json:"file_name"`        // Tên tệp người dùng chọn; gửi tiếp phải chọn lại đúng tệp này.
	SizeBytes       uint64  `json:"size_bytes"`       // Cỡ cả tệp.
	ReceivedBytes   uint64  `json:"received_bytes"`   // Phần kế tiếp bắt đầu từ đây.
	State           string  `json:"state"`            // Tên ở contract.UploadStateName.
	Kind            string  `json:"kind"`             // agent, content hoặc rules; rỗng khi chưa đọc được gói.
	Name            string  `json:"name"`             // Tên gói luật; rỗng ở hai loại kia.
	Version         string  `json:"version"`          // Ba số; rỗng khi chưa đọc được gói.
	ReleasedAt      *string `json:"released_at"`      // Giờ phát hành ghi trong gói; null khi chưa đọc được.
	FileCount       uint32  `json:"file_count"`       // Số tệp; 0 khi chưa đọc được gói.
	PackageID       string  `json:"package_id"`       // Gói trong kho, khi done.
	AlreadyStored   bool    `json:"already_stored"`   // Kho đã có sẵn đúng gói này.
	SignaturesAdded bool    `json:"signatures_added"` // Gói có sẵn vừa được thêm chữ ký số.
	ErrorCode       string  `json:"error_code"`       // Mã từ chối gói, khi failed; Console đổi sang câu.
	ErrorDetail     string  `json:"error_detail"`     // Phần thay đổi của câu đó: tên tệp, phiên bản cần có…
	CreatedBy       string  `json:"created_by"`       // Người mở lượt; chỉ người này gửi tiếp được.
	CreatedByName   string  `json:"created_by_name"`  // Tên đăng nhập của người đó.
	CreatedAt       *string `json:"created_at"`       // Giờ mở lượt.
	UpdatedAt       *string `json:"updated_at"`       // Lần đổi gần nhất.
}

// uploadReplyJSON là thân trả của mọi tuyến về một lượt.
type uploadReplyJSON struct {
	Upload    uploadJSON `json:"upload"`               // Lượt sau thao tác.
	PartBytes uint32     `json:"part_bytes,omitempty"` // Cỡ mỗi phần; chỉ có ở lượt vừa mở.
}

// toUploadJSON đổi một lượt sang khuôn REST. Trả false khi gặp loại gói hay tình trạng
// Gateway chưa biết, như toPackagesJSON.
func toUploadJSON(in *updatev1.PackageUpload) (uploadJSON, bool) {
	kind, state := packages.KindName(in.GetKind()), packages.UploadStateName(in.GetState())
	unread := in.GetKind() == updatev1.StoredPackageKind_STORED_PACKAGE_KIND_UNSPECIFIED // Chưa đọc được gói.
	if state == "" || (kind == "" && !unread) {
		return uploadJSON{}, false
	}
	return uploadJSON{
		ID:              in.GetUploadId(),
		FileName:        in.GetFileName(),
		SizeBytes:       in.GetSizeBytes(),
		ReceivedBytes:   in.GetReceivedBytes(),
		State:           state,
		Kind:            kind,
		Name:            in.GetName(),
		Version:         in.GetVersion(),
		ReleasedAt:      optionalEventTime(in.GetReleasedAt()),
		FileCount:       in.GetFileCount(),
		PackageID:       in.GetPackageId(),
		AlreadyStored:   in.GetAlreadyStored(),
		SignaturesAdded: in.GetSignaturesAdded(),
		ErrorCode:       in.GetErrorCode(),
		ErrorDetail:     in.GetErrorDetail(),
		CreatedBy:       in.GetCreatedBy(),
		CreatedByName:   in.GetCreatedByName(),
		CreatedAt:       optionalEventTime(in.GetCreatedAt()),
		UpdatedAt:       optionalEventTime(in.GetUpdatedAt()),
	}, true
}

// writeUpload trả kết quả của một RPC về lượt tải lên: lỗi err theo writePackageError, hoặc
// lượt upload với mã code. partBytes khác 0 chỉ ở lượt vừa mở.
func writeUpload(w http.ResponseWriter, id string, code int, upload *updatev1.PackageUpload, partBytes uint32, err error) {
	if err != nil {
		writePackageError(w, id, err)
		return
	}
	body, ok := toUploadJSON(upload)
	if !ok {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	writeJSON(w, code, uploadReplyJSON{Upload: body, PartBytes: partBytes})
}

// beginUpload mở một lượt tải gói lên từ thân JSON {file_name, size_bytes}.
//
// Trả 201 với lượt và cỡ mỗi phần; 400 khi tên tệp hay cỡ sai; 403; 409
// PACKAGE_UPLOAD_ACTIVE; 413 PACKAGE_TOO_LARGE; 503. Tham số như listPackages.
func (g *gateway) beginUpload(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var in struct {
		FileName  string `json:"file_name"`  // Tên tệp trên máy người dùng; Update Service kiểm độ dài.
		SizeBytes uint64 `json:"size_bytes"` // Cỡ cả tệp; số âm hay số lẻ làm readJSON trả false.
	}
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	if err != nil || contentType != "application/json" || r.URL.RawQuery != "" || !readJSON(w, r, &in) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), packageRPCTimeout)
	defer cancel()
	out, err := g.packages.BeginUpload(ctx, &updatev1.BeginUploadRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), FileName: in.FileName, SizeBytes: in.SizeBytes,
	})
	writeUpload(w, session.GetRequestId(), http.StatusCreated, out.GetUpload(), out.GetPartBytes(), err)
}

// appendUpload chuyển một phần của gói: thân là các byte thô, vị trí bắt đầu ở ?offset=.
//
// Trả 200 với lượt sau khi ghi, kể cả khi gói vừa bị từ chối (state failed). Lỗi: 400 khi yêu
// cầu sai dạng hoặc PACKAGE_PART_SIZE; 403; 404; 409 PACKAGE_UPLOAD_OFFSET (kèm
// received_bytes), PACKAGE_UPLOAD_CLOSED, PACKAGE_STORE_FULL; 413 khi thân quá 4 MiB; 429
// PACKAGE_UPLOAD_BUSY khi Gateway đang giữ một phần khác; 503.
func (g *gateway) appendUpload(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	query, ok := singleValues(r, "offset")
	offset, offsetErr := strconv.ParseUint(query.Get("offset"), 10, 64)
	if err != nil || contentType != "application/octet-stream" || !ok || offsetErr != nil {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	// Lấy chỗ trước khi đọc thân: phần thứ hai không được chiếm thêm 4 MiB. Chỗ được giữ tới
	// khi Update Service trả lời; ReadTimeout của cổng HTTPS chặn thân gửi chậm giữ chỗ mãi.
	if !g.packagePart.CompareAndSwap(false, true) {
		writeError(w, id, http.StatusTooManyRequests, packages.ReasonUploadBusy, "Server đang nhận một phần khác của gói. Hãy thử lại sau.")
		return
	}
	defer g.packagePart.Store(false)
	data, err := readPart(w, r)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		writeError(w, id, http.StatusRequestEntityTooLarge, string(packagecontract.ReasonTooLarge), "Mỗi phần của gói tối đa 4 MiB.")
		return
	}
	if err != nil { // Kết nối đứt, hoặc gửi quá chậm.
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), packagePartRPCTimeout)
	defer cancel()
	out, err := g.packages.AppendUpload(ctx, &updatev1.AppendUploadRequest{
		Actor: adminActor(actor), RequestId: id, UploadId: r.PathValue("upload_id"), Offset: offset, Data: data,
	})
	writeUpload(w, id, http.StatusOK, out.GetUpload(), 0, err)
}

// readPart đọc thân của một phần vào đúng một vùng nhớ. Đọc bằng io.ReadAll thì vùng nhớ
// được chép lại nhiều lần khi lớn dần, tốn gấp mấy lần cỡ của phần.
//
// Trả *http.MaxBytesError khi thân quá 4 MiB, kể cả khi mới chỉ khai trong Content-Length;
// lỗi khác là lỗi đọc.
func readPart(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	if r.ContentLength > packages.PartBytes { // Từ chối ngay, không đọc 4 MiB rồi mới biết.
		return nil, &http.MaxBytesError{Limit: packages.PartBytes}
	}
	var body bytes.Buffer
	// Buffer đòi còn trống MinRead byte mới biết đã hết thân, nên cấp dư chừng đó. Trình duyệt
	// luôn khai Content-Length; không khai (-1) thì buffer tự lớn dần tới trần.
	body.Grow(int(max(r.ContentLength, 0)) + bytes.MinRead)
	_, err := body.ReadFrom(http.MaxBytesReader(w, r.Body, packages.PartBytes))
	return body.Bytes(), err
}

// getUpload trả tiến độ một lượt; Console hỏi mỗi giây trong lúc server kiểm mã băm. Lỗi:
// 400, 403, 404, 503.
func (g *gateway) getUpload(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), packageRPCTimeout)
	defer cancel()
	out, err := g.packages.GetUpload(ctx, &updatev1.GetUploadRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), UploadId: r.PathValue("upload_id"),
	})
	writeUpload(w, session.GetRequestId(), http.StatusOK, out.GetUpload(), 0, err)
}

// cancelUpload huỷ lượt đang nhận, không có thân yêu cầu. Lỗi: 400, 403, 404, 409
// PACKAGE_UPLOAD_CLOSED khi lượt đã kết thúc hoặc đang kiểm, 503.
func (g *gateway) cancelUpload(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), packageRPCTimeout)
	defer cancel()
	out, err := g.packages.CancelUpload(ctx, &updatev1.CancelUploadRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), UploadId: r.PathValue("upload_id"),
	})
	writeUpload(w, session.GetRequestId(), http.StatusOK, out.GetUpload(), 0, err)
}

// packageConflicts là câu cho người dùng của các lỗi 409 theo mã; Console rẽ nhánh theo mã
// chứ không theo câu.
var packageConflicts = map[string]string{
	packages.ReasonUploadActive: "Đang có một lượt nhập gói khác. Chờ nó xong hoặc huỷ nó trước.",
	packages.ReasonUploadClosed: "Lượt nhập này đã kết thúc hoặc đang được kiểm.",
	packages.ReasonUploadOffset: "Phần vừa gửi không nối tiếp chỗ server đã nhận.",
	packages.ReasonStoreFull:    "Kho gói không đủ chỗ trống. Dọn đĩa rồi gửi tiếp; phần đã gửi vẫn còn.",
	// Ba mã của việc xoá gói (packages.go).
	packages.ReasonPackageInUse:      "Gói đang được dùng nên chưa xoá được.",
	packages.ReasonCatalogRejected:   "Agent Management không nhận yêu cầu xoá gói này. Xem log của Update Service.",
	packages.ReasonRemoveUnsupported: "Detection engine đang giữ gói luật này nên không xoá được ở đây. Gỡ nó ở trang Luật.",
}

// writePackageError đổi lỗi của Update Service sang mã HTTP của mục 9.5. Mã chưa biết và lỗi
// kho là 503, không lộ chi tiết.
func writePackageError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	message, conflict := packageConflicts[reason]
	switch {
	case code == codes.Aborted && reason == packages.ReasonUploadOffset:
		body := map[string]any{"code": reason, "message": message, "request_id": id}
		// Console gửi tiếp từ đây. Không đọc được số thì bỏ trường này, Console hỏi lại lượt.
		if received, err := strconv.ParseUint(rpcerr.Metadata(err)[packages.OffsetMetadata], 10, 64); err == nil {
			body[packages.OffsetMetadata] = received
		}
		writeJSON(w, http.StatusConflict, body)
	case code == codes.FailedPrecondition && conflict:
		writeError(w, id, http.StatusConflict, reason, message)
	case code == codes.NotFound:
		writeError(w, id, http.StatusNotFound, auth.NotFound, "Không tìm thấy lượt nhập gói này.")
	case code == codes.PermissionDenied && reason == auth.Forbidden:
		writeAuthError(w, id, auth.Forbidden)
	case code == codes.InvalidArgument && reason == string(packagecontract.ReasonTooLarge):
		writeError(w, id, http.StatusRequestEntityTooLarge, reason, "Tệp vượt cỡ lớn nhất của gói cập nhật.")
	case code == codes.InvalidArgument && reason == packages.ReasonPartSize:
		writeError(w, id, http.StatusBadRequest, reason, "Phần vừa gửi không đúng cỡ.")
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}
