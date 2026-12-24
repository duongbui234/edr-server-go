package apigateway

// Các tuyến truy vấn đã lưu (LLD 9.9 mục 7 và 10). Identity & Access đã kiểm vai trò,
// và Origin cùng CSRF cho tuyến ghi; Event Search kiểm lại vai trò, chủ sở hữu, số bản và
// câu truy vấn.

import (
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"strconv"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// registerSavedQueries nối các tuyến truy vấn đã lưu với hành động mà Identity & Access
// phải trả về cho đúng mẫu tuyến.
func (g *gateway) registerSavedQueries() {
	g.protected(http.MethodGet, events.SavedQueriesPath, events.EventsRead, g.listSavedQueries)
	g.protected(http.MethodPost, events.SavedQueriesPath, events.SavedQueriesWrite, g.createSavedQuery)
	g.protected(http.MethodPut, events.SavedQueryPath, events.SavedQueriesWrite, g.updateSavedQuery)
	g.protected(http.MethodDelete, events.SavedQueryPath, events.SavedQueriesWrite, g.deleteSavedQuery)
}

// savedQueryBody là phần nội dung người dùng soạn, chung cho lưu mới và sửa.
type savedQueryBody struct {
	Name         string `json:"name"`          // Tên người dùng đặt.
	Query        string `json:"query"`         // Câu pipe đã ghép bộ lọc.
	RangeSeconds uint32 `json:"range_seconds"` // Khoảng giờ tính lùi từ lúc chạy.
	TimeBasis    string `json:"time_basis"`    // event hoặc received.
	Shared       bool   `json:"shared"`        // Cả đội thấy và chạy được.
}

// savedQueryJSON là một truy vấn trả cho Console. Không gửi User ID của người lưu: Console
// chỉ cần biết truy vấn có phải của người xem không.
type savedQueryJSON struct {
	QueryID      string `json:"query_id"`      // UUID của truy vấn đã lưu.
	OwnerName    string `json:"owner_name"`    // Tên đăng nhập người lưu.
	Mine         bool   `json:"mine"`          // Của người đang xem.
	Name         string `json:"name"`          // Tên người lưu đặt.
	Query        string `json:"query"`         // Câu pipe.
	RangeSeconds uint32 `json:"range_seconds"` // Độ dài khoảng giờ, tính lùi từ lúc chạy.
	TimeBasis    string `json:"time_basis"`    // event hoặc received.
	Shared       bool   `json:"shared"`        // Cả đội thấy và chạy được.
	Version      uint32 `json:"version"`       // Gửi lại khi sửa hay xoá.
	UpdatedAt    string `json:"updated_at"`    // UTC, ba chữ số mili giây.
}

// publicSavedQuery chuyển một truy vấn của RPC thành JSON; viewer là User ID người xem.
func publicSavedQuery(q *es.SavedQuery, viewer string) savedQueryJSON {
	return savedQueryJSON{
		QueryID: q.GetQueryId(), OwnerName: q.GetOwnerName(), Mine: q.GetOwnerId() == viewer,
		Name: q.GetName(), Query: q.GetQuery(), RangeSeconds: q.GetRangeSeconds(), TimeBasis: q.GetTimeBasis(),
		Shared: q.GetShared(), Version: q.GetVersion(), UpdatedAt: eventTime(q.GetUpdatedAt()),
	}
}

// listSavedQueries trả truy vấn của người xem và truy vấn được chia sẻ. Không nhận tham số.
func (g *gateway) listSavedQueries(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	if r.URL.RawQuery != "" {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	if g.events == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	out, err := g.events.ListSavedQueries(r.Context(), &es.ListSavedQueriesRequest{Actor: adminActor(actor)})
	if err != nil {
		writeSavedError(w, id, err)
		return
	}
	items := make([]savedQueryJSON, 0, len(out.GetItems())) // [] chứ không phải null.
	for _, item := range out.GetItems() {
		items = append(items, publicSavedQuery(item, actor.GetUserId()))
	}
	writeJSON(w, http.StatusOK, struct {
		Items     []savedQueryJSON `json:"items"`
		Truncated bool             `json:"truncated"` // Còn truy vấn chia sẻ chưa gửi.
	}{Items: items, Truncated: out.GetTruncated()})
}

// createSavedQuery lưu mới và trả truy vấn với mã 201.
func (g *gateway) createSavedQuery(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body savedQueryBody
	if r.URL.RawQuery != "" || !readEventBody(w, r, &body) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	g.saveQuery(w, r, session, actor, http.StatusCreated, body.request("", 0))
}

// updateSavedQuery ghi đè truy vấn trong đường dẫn, kèm số bản người sửa đang thấy.
func (g *gateway) updateSavedQuery(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	queryID := r.PathValue("query_id")
	var body struct {
		Version uint32 `json:"version"`
		savedQueryBody
	}
	if uuid.Validate(queryID) != nil || r.URL.RawQuery != "" || !readEventBody(w, r, &body) || body.Version == 0 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	g.saveQuery(w, r, session, actor, http.StatusOK, body.request(queryID, body.Version))
}

// readEventBody đọc thân JSON tới 64 KiB của tuyến truy vấn đã lưu và xuất tệp; false khi
// không phải JSON hoặc có trường lạ.
func readEventBody(w http.ResponseWriter, r *http.Request, out any) bool {
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	return err == nil && contentType == "application/json" && readJSONWithin(w, r, out, events.MaxSearchBody)
}

// request dựng yêu cầu RPC; queryID rỗng và version 0 là lưu mới. Actor điền ở saveQuery.
func (b savedQueryBody) request(queryID string, version uint32) *es.SaveQueryRequest {
	return &es.SaveQueryRequest{
		QueryId: queryID, Version: version, Name: b.Name, Query: b.Query,
		RangeSeconds: b.RangeSeconds, TimeBasis: b.TimeBasis, Shared: b.Shared,
	}
}

// saveQuery gửi req dưới danh tính đã kiểm và trả truy vấn sau khi lưu với mã code.
func (g *gateway) saveQuery(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity, code int, req *es.SaveQueryRequest) {
	id := session.GetRequestId()
	if g.events == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	req.Actor = adminActor(actor) // Danh tính từ Check, không nhận từ thân.
	out, err := g.events.SaveQuery(r.Context(), req)
	if err != nil {
		writeSavedError(w, id, err)
		return
	}
	writeJSON(w, code, publicSavedQuery(out.GetSaved(), actor.GetUserId()))
}

// deleteSavedQuery xoá truy vấn trong đường dẫn ở đúng số bản trong ?version=.
func (g *gateway) deleteSavedQuery(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	queryID := r.PathValue("query_id")
	query, err := url.ParseQuery(r.URL.RawQuery)
	version, versionErr := strconv.ParseUint(query.Get("version"), 10, 32)
	if uuid.Validate(queryID) != nil || err != nil || len(query) != 1 || len(query["version"]) != 1 || versionErr != nil || version == 0 {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	if g.events == nil {
		writeAuthError(w, id, auth.Unavailable)
		return
	}
	if _, err := g.events.DeleteSavedQuery(r.Context(), &es.DeleteSavedQueryRequest{
		Actor: adminActor(actor), QueryId: queryID, Version: uint32(version),
	}); err != nil {
		writeSavedError(w, id, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeSavedError thêm các lỗi riêng của truy vấn đã lưu vào writeEventError. Ở các tuyến
// này PERMISSION_DENIED là câu trả lời thật: người này không được sửa truy vấn đó.
func writeSavedError(w http.ResponseWriter, id string, err error) {
	switch code, reason := status.Code(err), rpcerr.Reason(err); {
	case code == codes.Aborted && reason == events.SavedQueryChangedReason:
		writeError(w, id, http.StatusConflict, reason, "Truy vấn này vừa được sửa. Tải lại danh sách rồi làm lại.")
	case code == codes.AlreadyExists && reason == events.SavedQueryNameReason:
		writeError(w, id, http.StatusConflict, reason, "Bạn đã có truy vấn cùng tên.")
	case code == codes.FailedPrecondition && reason == events.SavedQueryLimitReason:
		writeError(w, id, http.StatusConflict, reason, fmt.Sprintf("Mỗi người lưu được tối đa %d truy vấn. Hãy xoá bớt.", events.MaxSavedQueries))
	case code == codes.PermissionDenied:
		writeAuthError(w, id, auth.Forbidden)
	default:
		writeEventError(w, id, err)
	}
}
