package apigateway

import (
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// WithAgentQuarantine gắn client mTLS của đường tệp cách ly và ngoại lệ tệp (LLD 9.4 mục 8.3), chạy cùng cổng với
// phần quản trị của Agent Management. Không gắn, hoặc gắn nil, thì bốn tuyến đó trả 503.
func WithAgentQuarantine(client am.AgentQuarantineServiceClient) Option {
	return func(g *gateway) { g.quarantine = client }
}

// registerQuarantine nối bốn tuyến tệp cách ly và ngoại lệ tệp (LLD 9.4 mục 8.4) với hành động mà Identity &
// Access phải trả về cho đúng mẫu tuyến đó.
func (g *gateway) registerQuarantine() {
	g.protected(http.MethodGet, contract.QuarantinePath, contract.QuarantineReadAction, g.withQuarantine(g.listQuarantine))
	g.protected(http.MethodPost, contract.RestoreQuarantinePath, contract.QuarantineWriteAction, g.withQuarantine(g.restoreQuarantine))
	g.protected(http.MethodGet, contract.FileExceptionsPath, contract.QuarantineReadAction, g.withQuarantine(g.listFileExceptions))
	g.protected(http.MethodPost, contract.RemoveFileExceptionPath, contract.QuarantineWriteAction, g.withQuarantine(g.removeFileException))
}

// withQuarantine chỉ gọi next khi đã gắn client; chưa gắn thì trả 503 thay vì gọi qua con trỏ nil. Kiểm sau Check,
// nên người không có quyền vẫn nhận 401 hay 403.
func (g *gateway) withQuarantine(next protectedHandler) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
		if g.quarantine == nil {
			writeAuthError(w, session.GetRequestId(), auth.Unavailable)
			return
		}
		next(w, r, session, actor)
	}
}

// quarantineItemJSON là một tệp Agent đang giữ trong khu cách ly. Tên, đường dẫn và lý do do Agent gửi: Console chỉ
// hiện như chữ thường. Giá trị vắng là null, để trang nói rõ thiếu gì thay vì hiện ô trống.
type quarantineItemJSON struct {
	ItemID        string     `json:"item_id"`        // Mã mục do Agent cấp, gửi lại khi khôi phục.
	FileName      string     `json:"file_name"`      // Tên tệp.
	Path          *string    `json:"path"`           // Chỗ cũ, nơi tệp sẽ về khi khôi phục.
	SHA256        *string    `json:"sha256"`         // null thì không khôi phục được (RESTORE_NO_HASH).
	DetectionType *string    `json:"detection_type"` // Vì sao bị cách ly.
	Size          *int64     `json:"size"`           // Cỡ tệp, byte; null là không biết, khác với tệp rỗng.
	QuarantinedAt *time.Time `json:"quarantined_at"` // Giờ cách ly theo đồng hồ của Máy, đã kẹp ở server.
	CommandID     *string    `json:"command_id"`     // Lệnh khôi phục gần nhất của mục.
	CommandState  *string    `json:"command_state"`  // Trạng thái của lệnh đó, một trong mười trạng thái của lệnh.
	Gone          bool       `json:"gone"`           // Tệp đã rời khu cách ly; chỉ gặp khi hỏi đúng một item_id.
}

// quarantinePageJSON là phản hồi của GET /quarantine.
type quarantinePageJSON struct {
	adminPageJSON[quarantineItemJSON]
	InventoryAt *time.Time `json:"inventory_at"` // Bản kê đủ gần nhất; null thì có thể thiếu tệp cách ly từ trước.
	Incomplete  bool       `json:"incomplete"`   // Có mục bị bỏ vì quá trần hoặc sai dạng.
	CanRestore  bool       `json:"can_restore"`  // Bản cài còn hoạt động và Agent nhận được lệnh khôi phục.
}

// listQuarantine trả một trang tệp đang cách ly của một bản cài, mới cách ly trước. Tham số trên địa chỉ:
//
//   - agent_id: bản cài cần xem, bắt buộc.
//   - item_id: chỉ lấy đúng mục này; khi đó mục đã rời khu cách ly vẫn được trả, với gone là true.
//   - limit: 1 tới MaxAdminLimit; thiếu thì Agent Management dùng mặc định.
//   - cursor: mốc của trang trước, chuyển nguyên vẹn.
//
// Tham số sai trả 400; bản cài không có hoặc ngoài phạm vi trả 404. session cho ID của yêu cầu trong lỗi, actor là
// danh tính và phạm vi nhóm do Check trả.
func (g *gateway) listQuarantine(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	query, ok := singleValues(r, "agent_id", "item_id", "limit", "cursor")
	agentID, idOK := canonicalUUID(query.Get("agent_id"))
	limit, limitOK := pageLimit(query.Get("limit"))
	itemID := query.Get("item_id")
	if !ok || !idOK || !limitOK || query.Has("item_id") && !validItemID(itemID) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.quarantine.ListQuarantineItems(r.Context(), &am.ListQuarantineItemsRequest{
		Actor: adminActor(actor), AgentId: agentID, ItemId: itemID, Limit: limit, Cursor: query.Get("cursor"),
	})
	if err != nil {
		writeQuarantineError(w, session.GetRequestId(), err)
		return
	}
	page := quarantinePageJSON{
		adminPageJSON: adminPageJSON[quarantineItemJSON]{
			Items: make([]quarantineItemJSON, 0, len(out.GetItems())), NextCursor: cursorJSON(out.GetNextCursor()),
		},
		InventoryAt: optionalTime(out.GetInventoryAt()), Incomplete: out.GetIncomplete(), CanRestore: out.GetCanRestore(),
	}
	for _, item := range out.GetItems() {
		page.Items = append(page.Items, quarantineItemJSON{
			ItemID: item.GetItemId(), FileName: item.GetFileName(), Path: optionalMachineText(item.GetPath()),
			SHA256: optionalMachineText(hex.EncodeToString(item.GetSha256())), DetectionType: optionalMachineText(item.GetDetectionType()),
			Size: item.Size, QuarantinedAt: optionalTime(item.GetQuarantinedAt()), // Size là con trỏ: vắng khác với 0.
			CommandID: optionalMachineText(item.GetCommandId()), CommandState: optionalMachineText(item.GetCommandState()), Gone: item.GetGone(),
		})
	}
	writeJSON(w, http.StatusOK, page)
}

// restoreBody là thân của POST /quarantine/restore. Người khôi phục không nằm ở đây: lấy từ phiên đã kiểm.
type restoreBody struct {
	BatchID          string  `json:"batch_id"`           // Console sinh khi mở hộp thoại; giữ nguyên khi gửi lại để không tạo lệnh hai lần.
	AgentID          string  `json:"agent_id"`           // Bản cài đang giữ tệp.
	ItemID           string  `json:"item_id"`            // Mục cần khôi phục.
	ExpiresInSeconds int64   `json:"expires_in_seconds"` // Hạn của lệnh, 1 giờ tới 7 ngày.
	AlertID          *string `json:"alert_id"`           // Cảnh báo dẫn tới lệnh; null khi tạo từ trang Máy.
}

// message kiểm khuôn của thân và đổi sang yêu cầu gRPC, chưa có danh tính. Trả false khi thiếu trường, UUID hay mã
// mục sai, hạn ngoài 1 giờ–7 ngày, hoặc mã cảnh báo sai dạng.
func (b restoreBody) message() (*am.RestoreQuarantineItemRequest, bool) {
	batchID, batchOK := canonicalUUID(b.BatchID)
	agentID, agentOK := canonicalUUID(b.AgentID)
	if !batchOK || !agentOK || !validItemID(b.ItemID) || !validCommandTTL(b.ExpiresInSeconds) {
		return nil, false
	}
	in := &am.RestoreQuarantineItemRequest{BatchId: batchID, AgentId: agentID, ItemId: b.ItemID, ExpiresInSeconds: b.ExpiresInSeconds}
	if b.AlertID != nil {
		alertID, ok := alertIDBytes(*b.AlertID)
		if !ok {
			return nil, false
		}
		in.AlertId = alertID
	}
	return in, true
}

// restoreQuarantine tạo lệnh khôi phục một tệp và ngoại lệ cho nội dung của nó trên đúng Máy đó. Trả mã lệnh;
// existing là true khi tệp đang có lệnh khôi phục chưa kết thúc và lệnh đó được trả lại. Thân sai khuôn trả 400 mà
// không gọi Agent Management. Tham số như listQuarantine.
func (g *gateway) restoreQuarantine(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body restoreBody
	if r.URL.RawQuery != "" || !readBody(w, r, &body) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in, ok := body.message()
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in.Actor = adminActor(actor)
	out, err := g.quarantine.RestoreQuarantineItem(r.Context(), in)
	if err != nil {
		writeQuarantineError(w, session.GetRequestId(), err)
		return
	}
	if out.GetCommandId() == "" { // Sai hợp đồng: Console sẽ mở một lệnh không có mã.
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		CommandID string `json:"command_id"` // Mở được ở trang Lệnh.
		Existing  bool   `json:"existing"`   // true khi là lệnh đang có, không phải lệnh vừa tạo.
	}{out.GetCommandId(), out.GetExisting()})
}

// fileExceptionJSON là một nội dung tệp được phép trên một bản cài. Nhiều lần khôi phục cùng nội dung là một dòng.
type fileExceptionJSON struct {
	SHA256        string     `json:"sha256"`          // Nội dung được phép; gửi lại khi gỡ.
	FileName      string     `json:"file_name"`       // Tên tệp của lần khôi phục gần nhất.
	Path          *string    `json:"path"`            // Chỗ cũ của tệp đó.
	CreatedAt     *time.Time `json:"created_at"`      // Lần khôi phục gần nhất.
	CreatedByName string     `json:"created_by_name"` // Người khôi phục.
	CommandID     *string    `json:"command_id"`      // Lệnh khôi phục gần nhất.
	CommandState  *string    `json:"command_state"`   // Trạng thái của lệnh; null khi lệnh đã xoá theo hạn lưu.
}

// listFileExceptions trả một trang ngoại lệ còn hiệu lực của một bản cài, mới nhất trước. Nhận agent_id, limit,
// cursor như listQuarantine; lỗi và tham số cũng như vậy.
func (g *gateway) listFileExceptions(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	query, ok := singleValues(r, "agent_id", "limit", "cursor")
	agentID, idOK := canonicalUUID(query.Get("agent_id"))
	limit, limitOK := pageLimit(query.Get("limit"))
	if !ok || !idOK || !limitOK {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.quarantine.ListFileExceptions(r.Context(), &am.ListFileExceptionsRequest{
		Actor: adminActor(actor), AgentId: agentID, Limit: limit, Cursor: query.Get("cursor"),
	})
	if err != nil {
		writeQuarantineError(w, session.GetRequestId(), err)
		return
	}
	page := adminPageJSON[fileExceptionJSON]{Items: make([]fileExceptionJSON, 0, len(out.GetItems())), NextCursor: cursorJSON(out.GetNextCursor())}
	for _, item := range out.GetItems() {
		page.Items = append(page.Items, fileExceptionJSON{
			SHA256: hex.EncodeToString(item.GetSha256()), FileName: item.GetFileName(), Path: optionalMachineText(item.GetPath()),
			CreatedAt: optionalTime(item.GetCreatedAt()), CreatedByName: item.GetCreatedByName(),
			CommandID: optionalMachineText(item.GetCommandId()), CommandState: optionalMachineText(item.GetCommandState()),
		})
	}
	writeJSON(w, http.StatusOK, page)
}

// removeFileException gỡ một nội dung khỏi danh sách được phép của một bản cài và trả 204. Lệnh khôi phục còn Chờ
// gửi của cùng nội dung bị Agent Management huỷ theo. Không có ngoại lệ nào thì 404. Tham số như listQuarantine.
func (g *gateway) removeFileException(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body struct {
		AgentID string `json:"agent_id"` // Bản cài đang có ngoại lệ.
		SHA256  string `json:"sha256"`   // Nội dung thôi được phép, 64 ký tự hex thường.
	}
	ok := r.URL.RawQuery == "" && readBody(w, r, &body)
	agentID, idOK := canonicalUUID(body.AgentID)
	digest, digestOK := sha256Bytes(body.SHA256)
	if !ok || !idOK || !digestOK {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	if _, err := g.quarantine.RemoveFileException(r.Context(), &am.RemoveFileExceptionRequest{
		Actor: adminActor(actor), AgentId: agentID, Sha256: digest,
	}); err != nil {
		writeQuarantineError(w, session.GetRequestId(), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// validItemID kiểm mã mục cách ly: 1–128 ký tự ASCII in được, đúng khuôn mà Agent Management lưu (LLD 9.4 mục
// 5.3). Mã khác khuôn chắc chắn không có trong danh sách.
func validItemID(id string) bool {
	return id != "" && len(id) <= contract.MaxQuarantineItemID &&
		!strings.ContainsFunc(id, func(r rune) bool { return r < ' ' || r > '~' })
}

// pageLimit đọc tham số limit của một danh sách. Chuỗi rỗng trả 0, tức để Agent Management dùng mặc định. Trả false
// khi không phải số nguyên trong 1–MaxAdminLimit.
func pageLimit(text string) (int32, bool) {
	if text == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(text, 10, 32)
	return int32(n), err == nil && n >= 1 && n <= contract.MaxAdminLimit
}

// sha256Bytes đổi mã băm 64 ký tự hex thường của API sang 32 byte của hợp đồng nội bộ. Trả false khi sai khuôn, kể
// cả chữ hoa: một nội dung chỉ có một cách viết.
func sha256Bytes(text string) ([]byte, bool) {
	digest, err := hex.DecodeString(text)
	return digest, err == nil && len(text) == 64 && strings.ToLower(text) == text
}

// quarantineRefusals là câu trả cho mỗi lý do Agent Management từ chối khôi phục (LLD 9.4 mục 8.4). Mọi lý do trong
// bảng ra HTTP 409 với mã cùng tên.
var quarantineRefusals = map[string]string{
	contract.AgentEnded:         "Bản cài này đã kết thúc nên không nhận lệnh được nữa.",
	contract.AgentUnsupported:   "Agent trên Máy này chưa hỗ trợ khôi phục tệp.",
	contract.RestoreNoHash:      "Tệp không có mã băm nên không khôi phục được.",
	contract.FileExceptionLimit: "Máy này đã có số ngoại lệ tệp tối đa. Hãy gỡ bớt rồi thử lại.",
}

// writeQuarantineError đổi lỗi của Agent Management sang lỗi HTTPS cho bốn tuyến tệp cách ly. Mã cố định; thông điệp
// nội bộ không ra ngoài. Lỗi không có trong bảng trả 503, kể cả PERMISSION_DENIED không có lý do: đó là mTLS từ
// chối API Gateway, không phải lỗi của người dùng.
func writeQuarantineError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	switch {
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	case code == codes.PermissionDenied && reason == auth.Forbidden:
		writeAuthError(w, id, auth.Forbidden)
	case code == codes.NotFound && reason == auth.NotFound:
		// Ngoài phạm vi, tệp đã rời khu cách ly và không có ngoại lệ cho cùng một câu, để không lộ bản cài của nhóm khác.
		writeError(w, id, http.StatusNotFound, reason, "Không tìm thấy bản cài, tệp cách ly hoặc ngoại lệ.")
	case code == codes.AlreadyExists && reason == contract.CommandBatchConflict:
		writeError(w, id, http.StatusConflict, reason, "Mã đợt lệnh đã dùng cho một yêu cầu khác.")
	case code == codes.FailedPrecondition && quarantineRefusals[reason] != "":
		writeError(w, id, http.StatusConflict, reason, quarantineRefusals[reason])
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}
