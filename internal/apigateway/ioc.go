package apigateway

// Các tuyến của trang IoC (LLD 06.17 mục 7): xem danh sách, xem IoC, kiểm và nhập tệp CSV
// hay STIX, thu hồi, loại trừ và xoá danh sách.
// Identity & Access đã kiểm vai trò (ioc.read, ioc.write), Origin và CSRF trước khi tới đây;
// Detection engine kiểm lại vai trò và đọc tệp. API Gateway không đọc nội dung tệp.

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// registerIoc nối các tuyến IoC với hành động mà Identity & Access phải trả về. Chúng dùng
// cùng client Detection engine với các tuyến luật.
func (g *gateway) registerIoc() {
	g.protected(http.MethodGet, rules.IocListsPath, rules.IocRead, g.withRules(g.listIocLists))
	g.protected(http.MethodGet, rules.IocEntriesPath, rules.IocRead, g.withRules(g.listIocEntries))
	g.protected(http.MethodPost, rules.IocImportsPath, rules.IocWrite, g.withRules(g.importIocList))
	g.protected(http.MethodPost, rules.IocRevokePath, rules.IocWrite, g.withRules(g.revokeIoc))
	g.protected(http.MethodGet, rules.IocExclusionsPath, rules.IocRead, g.withRules(g.listIocExclusions))
	g.protected(http.MethodPost, rules.IocExclusionsPath, rules.IocWrite, g.withRules(g.addIocExclusion))
	g.protected(http.MethodDelete, rules.IocExclusionPath, rules.IocWrite, g.withRules(g.removeIocExclusion))
	g.protected(http.MethodDelete, rules.IocListPath, rules.IocWrite, g.withRules(g.deleteIocList))
}

// readIocBody đọc thân JSON của một tuyến đổi danh sách IoC: đúng kiểu nội dung, không
// query, không trường lạ. Trả false khi sai, sau khi đã trả lỗi 400.
func readIocBody(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, out any) bool {
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	if err != nil || contentType != "application/json" || r.URL.RawQuery != "" || !readJSON(w, r, out) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return false
	}
	return true
}

// iocValueBody là thân của loại trừ, và phần chung của thân thu hồi.
type iocValueBody struct {
	Value  string `json:"value"`  // Mã băm hay IP; Detection engine chuẩn hoá.
	Reason string `json:"reason"` // Vì sao; bắt buộc.
}

// iocRevokeBody là thân của thu hồi. Khác loại trừ ở list_id: loại trừ luôn áp cho mọi danh sách.
type iocRevokeBody struct {
	iocValueBody

	// ListID là danh sách của dòng được bấm. Vắng hay rỗng khi bấm từ một cảnh báo. Detection engine xem nó có phải
	// của một nguồn không rồi quyết thu hồi ở một hay mọi danh sách (06.17 mục 23).
	ListID string `json:"list_id"`
}

// revokeIoc thu hồi một giá trị ở danh sách nguồn được bấm, hoặc ở mọi danh sách. Trả số danh sách bị đánh dấu. list_id
// không phải UUID trả 400; danh sách không còn trả 404 IOC_LIST_NOT_FOUND. Tham số như listRules.
func (g *gateway) revokeIoc(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body iocRevokeBody
	if !readIocBody(w, r, session, &body) {
		return
	}
	if body.ListID != "" && uuid.Validate(body.ListID) != nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rules.RevokeIoc(r.Context(), &dev1.RevokeIocRequest{
		Actor:     adminActor(actor),      // Người thu hồi, cho kiểm quyền và kiểm toán.
		RequestId: session.GetRequestId(), // Nối bản ghi kiểm toán với lượt HTTP.
		Value:     body.Value,             // Giá trị cần thu hồi.
		Reason:    body.Reason,            // Vì sao.
		ListId:    body.ListID,            // Danh sách của dòng được bấm; rỗng là mọi danh sách.
	})
	if err != nil {
		writeIocError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int32{"lists": out.GetLists()})
}

// iocExclusionJSON là một giá trị bị loại trừ.
type iocExclusionJSON struct {
	Value     string `json:"value"`      // Hex thường hoặc IP dạng chuẩn.
	Kind      string `json:"kind"`       // sha256, sha1, md5 hoặc ip.
	Reason    string `json:"reason"`     // Vì sao bị bỏ qua.
	CreatedBy string `json:"created_by"` // Tên đăng nhập người loại trừ.
	CreatedAt string `json:"created_at"` // UTC, ba chữ số mili giây.
}

// publicExclusion đổi một dòng loại trừ của gRPC sang JSON.
func publicExclusion(x *dev1.IocExclusion) iocExclusionJSON {
	return iocExclusionJSON{
		Value: x.GetValue(), Kind: x.GetKind(), Reason: x.GetReason(), CreatedBy: x.GetCreatedBy(), CreatedAt: eventTime(x.GetCreatedAt()),
	}
}

// listIocExclusions trả một trang danh sách loại trừ. Tham số query (tuỳ chọn): limit,
// cursor. Tham số như listRules.
func (g *gateway) listIocExclusions(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	query, ok := singleValues(r, "limit", "cursor")
	in := &dev1.ListIocExclusionsRequest{Actor: adminActor(actor), Cursor: query.Get("cursor")}
	if ok && query.Has("limit") {
		limit, err := strconv.ParseInt(query.Get("limit"), 10, 32)
		ok = err == nil && limit >= 1
		in.Limit = int32(limit)
	}
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rules.ListIocExclusions(r.Context(), in)
	if err != nil {
		writeIocError(w, session.GetRequestId(), err)
		return
	}
	items := make([]iocExclusionJSON, 0, len(out.GetExclusions())) // [] chứ không phải null.
	for _, x := range out.GetExclusions() {
		items = append(items, publicExclusion(x))
	}
	var next *string // null là hết trang.
	if cursor := out.GetNextCursor(); cursor != "" {
		next = &cursor
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

// addIocExclusion loại trừ một giá trị, trả 201 kèm dòng vừa thêm. Tham số như listRules.
func (g *gateway) addIocExclusion(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body iocValueBody
	if !readIocBody(w, r, session, &body) {
		return
	}
	out, err := g.rules.AddIocExclusion(r.Context(), &dev1.AddIocExclusionRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), Value: body.Value, Reason: body.Reason,
	})
	if err != nil {
		writeIocError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusCreated, publicExclusion(out.GetExclusion()))
}

// removeIocExclusion bỏ loại trừ giá trị trong đường dẫn; thân mang lý do. Trả scan_id của
// việc đối chiếu lùi, rỗng khi không có. Tham số như listRules.
func (g *gateway) removeIocExclusion(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body struct {
		Reason string `json:"reason"` // Vì sao đối chiếu lại.
	}
	if !readIocBody(w, r, session, &body) {
		return
	}
	out, err := g.rules.RemoveIocExclusion(r.Context(), &dev1.RemoveIocExclusionRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), Value: r.PathValue("value"), Reason: body.Reason,
	})
	if err != nil {
		writeIocError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"scan_id": out.GetScanId()})
}

// deleteIocList xoá danh sách trong đường dẫn ở đúng revision người xoá đang thấy. Trả 204.
// Danh sách của một nguồn TAXII trả 409 IOC_LIST_FROM_SOURCE. Tham số như listRules.
func (g *gateway) deleteIocList(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body struct {
		Revision int32  `json:"revision"` // Số của danh sách đang hiện trên màn hình.
		Reason   string `json:"reason"`   // Vì sao xoá.
	}
	if !readIocBody(w, r, session, &body) {
		return
	}
	list := r.PathValue("list_id")
	if uuid.Validate(list) != nil || body.Revision < 1 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	if _, err := g.rules.DeleteIocList(r.Context(), &dev1.DeleteIocListRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), ListId: list,
		ExpectedRevision: body.Revision, Reason: body.Reason,
	}); err != nil {
		writeIocError(w, session.GetRequestId(), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// iocListJSON là một danh sách IoC kèm số giá trị theo tình trạng.
type iocListJSON struct {
	ListID     string `json:"list_id"`     // UUID ổn định qua mọi lần nhập.
	Name       string `json:"name"`        // Tên người dùng đặt.
	Revision   int32  `json:"revision"`    // Gửi lại khi nhập, để không đè lần nhập của người khác.
	FileName   string `json:"file_name"`   // Tệp của lần nhập gần nhất.
	ImportedBy string `json:"imported_by"` // Tên đăng nhập người nhập.
	ImportedAt string `json:"imported_at"` // UTC, ba chữ số mili giây.
	Active     int32  `json:"active"`      // Đang được đối chiếu.
	Expired    int32  `json:"expired"`     // Hết hạn.
	Revoked    int32  `json:"revoked"`     // Đã thu hồi.
	Excluded   int32  `json:"excluded"`    // Bị loại trừ.

	RetroRemainingSeconds int64 `json:"retro_remaining_seconds"` // Đoạn còn phải tìm lùi; 0 khi không còn việc đang chạy.
	RetroIncomplete       bool  `json:"retro_incomplete"`        // Có đoạn lùi đang chờ người quyết.

	// SourceID là nguồn TAXII sở hữu danh sách, rỗng với danh sách nhập từ tệp. Console dựa vào
	// nó để gắn nhãn, liên kết sang trang Tích hợp và ẩn nút nhập đè, nút xoá (06.17 mục 26).
	SourceID string `json:"source_id"`
}

// iocEntryJSON là một giá trị trong một danh sách.
type iocEntryJSON struct {
	ListID       string  `json:"list_id"`       // Danh sách chứa nó.
	ListName     string  `json:"list_name"`     // Tên để hiện mà không phải tra thêm.
	Value        string  `json:"value"`         // Hex thường hoặc IP dạng chuẩn.
	Kind         string  `json:"kind"`          // sha256, sha1, md5 hoặc ip.
	SeverityID   int32   `json:"severity_id"`   // 2 tới 5.
	Description  string  `json:"description"`   // Lời của nguồn IoC.
	ExpiresAt    string  `json:"expires_at"`    // Sự kiện vào kho sau giờ này không được đối chiếu.
	AddedAt      string  `json:"added_at"`      // Lần đầu giá trị này vào danh sách.
	State        string  `json:"state"`         // active, expired, revoked hoặc excluded.
	RevokedBy    string  `json:"revoked_by"`    // Rỗng khi chưa thu hồi.
	RevokeReason string  `json:"revoke_reason"` // Rỗng khi chưa thu hồi.
	RevokedAt    *string `json:"revoked_at"`    // null khi chưa thu hồi.
	LastMatchAt  *string `json:"last_match_at"` // Sự kiện khớp gần nhất người xem được thấy; null khi chưa có.
	SourceID     string  `json:"source_id"`     // Nguồn tin giữ danh sách của dòng này; rỗng với danh sách nhập từ tệp.
}

// listIocLists trả mọi danh sách IoC. Tuyến này không nhận tham số nào. Tham số như listRules.
func (g *gateway) listIocLists(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.rules.ListIocLists(r.Context(), &dev1.ListIocListsRequest{Actor: adminActor(actor)})
	if err != nil {
		writeIocError(w, session.GetRequestId(), err)
		return
	}
	items := make([]iocListJSON, 0, len(out.GetLists())) // [] chứ không phải null khi chưa nhập gì.
	for _, l := range out.GetLists() {
		items = append(items, iocListJSON{
			ListID:     l.GetListId(),                // Dùng để lọc trang IoC.
			Name:       l.GetName(),                  // Tên hiện ở danh sách.
			Revision:   l.GetRevision(),              // Console gửi lại khi nhập.
			FileName:   l.GetFileName(),              // Đang dùng tệp nào.
			ImportedBy: l.GetImportedBy(),            // Ai nhập.
			ImportedAt: eventTime(l.GetImportedAt()), // Nhập lúc nào.
			Active:     l.GetActive(),                // Số đang đối chiếu.
			Expired:    l.GetExpired(),               // Số đã hết hạn.
			Revoked:    l.GetRevoked(),               // Số đã thu hồi.
			Excluded:   l.GetExcluded(),              // Số bị loại trừ.

			RetroRemainingSeconds: l.GetRetroRemainingSeconds(), // Trang IoC đổi ra số ngày đã tìm xong.
			RetroIncomplete:       l.GetRetroIncomplete(),       // Trang IoC chỉ sang luật để quyết.
			SourceID:              l.GetSourceId(),              // Rỗng là danh sách tệp.
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// listIocEntries trả một trang IoC. Tham số query (đều tuỳ chọn): list_id, kind, state, q,
// value, limit, cursor. Tham số lạ, lặp hay sai dạng trả 400. Tham số như listRules.
func (g *gateway) listIocEntries(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	query, ok := singleValues(r, "list_id", "kind", "state", "q", "value", "limit", "cursor")
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in := &dev1.ListIocEntriesRequest{
		Actor:  adminActor(actor),                  // Cho kiểm quyền.
		ListId: query.Get("list_id"),               // Rỗng là mọi danh sách.
		Kind:   query.Get("kind"),                  // Detection engine kiểm giá trị.
		State:  rules.IocState(query.Get("state")), // Tên rỗng là mọi tình trạng.
		Q:      query.Get("q"),                     // Đúng giá trị hoặc phần đầu.
		Value:  query.Get("value"),                 // Đúng một giá trị, khi đi từ cảnh báo tới.
		Cursor: query.Get("cursor"),                // Chuỗi mờ của trang trước.
	}
	if query.Has("state") && in.State == dev1.IocState_IOC_STATE_UNSPECIFIED {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	if query.Has("limit") {
		limit, err := strconv.ParseInt(query.Get("limit"), 10, 32)
		if err != nil || limit < 1 {
			writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
			return
		}
		in.Limit = int32(limit)
	}
	out, err := g.rules.ListIocEntries(r.Context(), in)
	if err != nil {
		writeIocError(w, session.GetRequestId(), err)
		return
	}
	items := make([]iocEntryJSON, 0, len(out.GetEntries()))
	for _, e := range out.GetEntries() {
		item := iocEntryJSON{
			ListID:       e.GetListId(),                    // Danh sách chứa nó.
			ListName:     e.GetListName(),                  // Tên danh sách.
			Value:        e.GetValue(),                     // Giá trị đã chuẩn hoá.
			Kind:         e.GetKind(),                      // Loại.
			SeverityID:   e.GetSeverityId(),                // Mức của cảnh báo.
			Description:  e.GetDescription(),               // Mô tả của nguồn.
			ExpiresAt:    eventTime(e.GetExpiresAt()),      // Hạn.
			AddedAt:      eventTime(e.GetAddedAt()),        // Lần đầu thêm.
			State:        rules.IocStateName(e.GetState()), // Tên tình trạng của REST.
			RevokedBy:    e.GetRevokedBy(),                 // Ai thu hồi.
			RevokeReason: e.GetRevokeReason(),              // Vì sao.
			SourceID:     e.GetSourceId(),                  // Để hộp thoại nói đúng phạm vi thu hồi.
		}
		if e.GetRevokedAt() != nil {
			at := eventTime(e.GetRevokedAt())
			item.RevokedAt = &at
		}
		if e.GetLastMatchAt() != nil {
			at := eventTime(e.GetLastMatchAt())
			item.LastMatchAt = &at
		}
		items = append(items, item)
	}
	var next *string // null là hết trang.
	if cursor := out.GetNextCursor(); cursor != "" {
		next = &cursor
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

// singleValues đọc query của r, chỉ nhận các tên trong allowed, mỗi tên một giá trị không
// rỗng. Trả false khi query sai dạng, có tên lạ, tên lặp, giá trị rỗng, không phải UTF-8 hay
// chứa NUL: protobuf không mã hoá được chuỗi sai UTF-8 và PostgreSQL không nhận NUL, nên để
// lọt thì người gọi nhận 503 thay vì 400.
func singleValues(r *http.Request, allowed ...string) (url.Values, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, false
	}
	known := 0
	for _, name := range allowed {
		values, ok := query[name]
		if !ok {
			continue
		}
		if len(values) != 1 || values[0] == "" || !utf8.ValidString(values[0]) || strings.ContainsRune(values[0], 0) {
			return nil, false
		}
		known++
	}
	return query, known == len(query)
}

// iocImportJSON là kết quả một lần kiểm hay nhập tệp dùng được.
type iocImportJSON struct {
	Committed bool               `json:"committed"` // false: chỉ kiểm, chưa ghi gì.
	ListID    string             `json:"list_id"`   // Rỗng khi kiểm một danh sách chưa có.
	ScanID    string             `json:"scan_id"`   // Việc đối chiếu lùi; rỗng khi không có.
	Summary   iocImportSumupJSON `json:"summary"`   // So với bản đang có của danh sách.
	// SkippedExamples là tối đa 100 chỗ tệp STIX bị bỏ: line là thứ tự đối tượng trong
	// objects, value là pattern cắt 64 ký tự. [] với CSV.
	SkippedExamples []iocFileProblemJSON `json:"skipped_examples"`
}

// iocImportSumupJSON là các số của một lần kiểm hay nhập.
type iocImportSumupJSON struct {
	Added          int32    `json:"added"`           // Giá trị mới của danh sách.
	Kept           int32    `json:"kept"`            // Giá trị có ở cả hai bản.
	Removed        int32    `json:"removed"`         // Giá trị bị bỏ.
	Revived        int32    `json:"revived"`         // Đã thu hồi, sẽ có hiệu lực lại.
	Duplicated     int32    `json:"duplicated"`      // Dòng trùng trong tệp, đã gộp.
	Expired        int32    `json:"expired"`         // Dòng đã hết hạn.
	Excluded       int32    `json:"excluded"`        // Dòng nằm trong danh sách loại trừ.
	ActiveTotal    int32    `json:"active_total"`    // Số đang hiệu lực trên mọi danh sách sau khi nhập.
	IgnoredColumns []string `json:"ignored_columns"` // Cột lạ của tệp.

	Indicators   int32              `json:"indicators"`    // Tệp STIX: số chỉ dấu đã xét. 0 với CSV.
	OtherObjects int32              `json:"other_objects"` // Tệp STIX: số đối tượng không phải chỉ dấu.
	Skipped      []iocSkipCountJSON `json:"skipped"`       // Tệp STIX: số bỏ qua theo từng lý do.
}

// iocSkipCountJSON là số chỉ dấu hay giá trị bị bỏ vì một lý do.
type iocSkipCountJSON struct {
	Code  string `json:"code"`  // Mã lý do, Console đổi thành câu.
	Count uint32 `json:"count"` // Số bị bỏ.
}

// iocFileProblemJSON là một chỗ sai của tệp.
type iocFileProblemJSON struct {
	Line   int32  `json:"line"`   // Số dòng trong tệp, từ 1; 0 là cả tệp.
	Column string `json:"column"` // Tên cột; rỗng là cả dòng.
	Code   string `json:"code"`   // Mã ổn định, Console đổi thành câu.
	Value  string `json:"value"`  // Nội dung ô sai, cắt ở 64 ký tự.
}

// iocFileErrorJSON là lỗi 422 của một tệp sai: cấu trúc lỗi chung thêm danh sách chỗ sai.
type iocFileErrorJSON struct {
	Code       string               `json:"code"`        // Luôn là IOC_FILE_INVALID.
	Message    string               `json:"message"`     // Câu cho người dùng.
	RequestID  string               `json:"request_id"`  // Để tra log.
	ErrorCount int32                `json:"error_count"` // Tổng số lỗi.
	Errors     []iocFileProblemJSON `json:"errors"`      // Tối đa 100 lỗi đầu.
}

// iocImportBusyMessage là câu của lỗi IOC_IMPORT_BUSY, dù Gateway hay Detection engine từ chối.
const iocImportBusyMessage = "Đang đọc một tệp STIX khác. Thử lại sau ít phút."

// iocUpload là điều API Gateway đòi ở thân của một định dạng tệp.
type iocUpload struct {
	format      dev1.IocFileFormat // Giá trị chuyển cho Detection engine.
	contentType string             // Content-Type bắt buộc; kiểu khác thì trình duyệt không gửi nhầm được.
	limit       int64              // Trần byte của thân.
	tooLarge    string             // Câu của lỗi 413.
	unusable    string             // Câu của lỗi 422.
}

// iocUploads là các giá trị của tham số format (06.17 mục 25.2). Không có format là CSV.
var iocUploads = map[string]iocUpload{
	"csv": {
		format: dev1.IocFileFormat_IOC_FILE_FORMAT_UNSPECIFIED, contentType: "text/csv", limit: rules.MaxIocFile,
		tooLarge: "Tệp lớn hơn 3 MiB.", unusable: "Tệp có dòng sai nên không nhập dòng nào.",
	},
	"stix": {
		format: dev1.IocFileFormat_IOC_FILE_FORMAT_STIX, contentType: "application/json", limit: rules.MaxStixFile,
		tooLarge: "Tệp lớn hơn 16 MiB.", unusable: "Tệp STIX không dùng được nên không nhập gì.",
	},
}

// importIocList kiểm (dry_run=true) hoặc nhập một tệp CSV hay STIX gửi làm thân yêu cầu.
// Query bắt buộc đủ list, file, revision, dry_run; format tuỳ chọn là csv (mặc định) hoặc
// stix. Tham số như listRules.
//
// Trả 200 với kết quả, 422 IOC_FILE_INVALID khi tệp không dùng được, 409 IOC_LIST_CHANGED,
// IOC_LIMIT hay IOC_LIST_FROM_SOURCE (tên trùng danh sách của một nguồn), 429 IOC_IMPORT_BUSY, 503 IOC_NOT_READY, 413 khi thân quá trần của định
// dạng, 400 khi yêu cầu sai dạng.
func (g *gateway) importIocList(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	invalid := func() { writeAuthError(w, session.GetRequestId(), auth.InvalidRequest) }
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	query, ok := singleValues(r, "list", "file", "revision", "dry_run", "format")
	name, want := "csv", 4 // Số tham số bắt buộc; format thêm một.
	if query.Has("format") {
		name, want = query.Get("format"), 5
	}
	upload, known := iocUploads[name]
	if err != nil || !ok || len(query) != want || !known || contentType != upload.contentType {
		invalid()
		return
	}
	revision, err := strconv.ParseInt(query.Get("revision"), 10, 32)
	dryRun := query.Get("dry_run")
	if err != nil || revision < 0 || (dryRun != "true" && dryRun != "false") {
		invalid()
		return
	}
	if upload.format == dev1.IocFileFormat_IOC_FILE_FORMAT_STIX {
		// Detection engine chỉ đọc một tệp STIX một lúc (06.17 mục 19) nhưng từ chối sau khi đã
		// nhận trọn thông điệp. Chặn từ đây, trước khi đọc thân, để nhiều lượt gửi cùng lúc không
		// giữ mỗi lượt 16 MiB. Chỗ được giữ tới khi Detection engine trả lời; ReadTimeout của cổng
		// HTTPS chặn thân gửi chậm giữ chỗ mãi.
		if !g.stixUpload.CompareAndSwap(false, true) {
			writeError(w, session.GetRequestId(), http.StatusTooManyRequests, rules.IocImportBusyReason, iocImportBusyMessage)
			return
		}
		defer g.stixUpload.Store(false)
	}
	content, err := io.ReadAll(http.MaxBytesReader(w, r.Body, upload.limit))
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		writeError(w, session.GetRequestId(), http.StatusRequestEntityTooLarge, "IOC_FILE_TOO_LARGE", upload.tooLarge)
		return
	}
	if err != nil {
		invalid()
		return
	}
	out, err := g.rules.ImportIocList(r.Context(), &dev1.ImportIocListRequest{
		Actor:            adminActor(actor),      // Người nhập, cho kiểm quyền và kiểm toán.
		RequestId:        session.GetRequestId(), // Nối bản ghi kiểm toán với lượt HTTP.
		ListName:         query.Get("list"),      // Tên danh sách.
		FileName:         query.Get("file"),      // Tên tệp, để người sau biết.
		Content:          content,                // Nguyên tệp; Detection engine đọc.
		ExpectedRevision: int32(revision),        // Bản người nhập đang thấy.
		DryRun:           dryRun == "true",       // Chỉ kiểm.
		Format:           upload.format,          // Cách đọc nội dung.
	})
	if err != nil {
		writeIocError(w, session.GetRequestId(), err)
		return
	}
	if out.GetErrorCount() > 0 {
		bad := iocFileErrorJSON{
			Code: rules.IocFileInvalidReason, Message: upload.unusable, RequestID: session.GetRequestId(),
			ErrorCount: out.GetErrorCount(), Errors: publicProblems(out.GetErrors()),
		}
		w.Header().Set("Cache-Control", "no-store") // Như mọi phản hồi lỗi.
		writeJSON(w, http.StatusUnprocessableEntity, bad)
		return
	}
	s := out.GetSummary()
	skipped := make([]iocSkipCountJSON, 0, len(s.GetSkipped())) // [] chứ không phải null.
	for _, c := range s.GetSkipped() {
		skipped = append(skipped, iocSkipCountJSON{Code: c.GetCode(), Count: c.GetCount()})
	}
	writeJSON(w, http.StatusOK, iocImportJSON{
		Committed: out.GetCommitted(), ListID: out.GetListId(), ScanID: out.GetScanId(),
		Summary: iocImportSumupJSON{
			Added: s.GetAdded(), Kept: s.GetKept(), Removed: s.GetRemoved(), Revived: s.GetRevived(),
			Duplicated: s.GetDuplicated(), Expired: s.GetExpired(), Excluded: s.GetExcluded(), ActiveTotal: s.GetActiveTotal(),
			IgnoredColumns: append([]string{}, s.GetIgnoredColumns()...), // [] chứ không phải null.
			Indicators:     s.GetIndicators(), OtherObjects: s.GetOtherObjects(), Skipped: skipped,
		},
		SkippedExamples: publicProblems(out.GetSkippedExamples()),
	})
}

// publicProblems đổi các chỗ sai hay bị bỏ của tệp sang JSON. Luôn trả mảng, không null.
func publicProblems(problems []*dev1.IocFileError) []iocFileProblemJSON {
	out := make([]iocFileProblemJSON, 0, len(problems))
	for _, p := range problems {
		out = append(out, iocFileProblemJSON{Line: p.GetLine(), Column: p.GetColumn(), Code: p.GetCode(), Value: p.GetValue()})
	}
	return out
}

// writeIocError đổi lỗi của Detection engine ở các tuyến IoC sang lỗi HTTPS với mã cố định.
// Lỗi không biết trước trả 503, như writeRuleError.
func writeIocError(w http.ResponseWriter, id string, err error) {
	code, reason := status.Code(err), rpcerr.Reason(err)
	switch {
	case code == codes.ResourceExhausted && reason == rules.IocImportBusyReason:
		writeError(w, id, http.StatusTooManyRequests, reason, iocImportBusyMessage)
	case code == codes.Aborted && reason == rules.IocListChangedReason:
		writeError(w, id, http.StatusConflict, reason, "Người khác vừa đổi danh sách này, hoặc tên này đã có. Tải lại để xem bản mới.")
	case code == codes.NotFound && reason == rules.IocNotFoundReason:
		writeError(w, id, http.StatusNotFound, reason, "Giá trị này không còn ở trạng thái đó. Tải lại để xem bản mới.")
	case code == codes.NotFound && reason == rules.IocListNotFoundReason:
		writeError(w, id, http.StatusNotFound, reason, "Danh sách này không còn.")
	case code == codes.AlreadyExists && reason == rules.IocAlreadyExcludedReason:
		writeError(w, id, http.StatusConflict, reason, "Giá trị này đã được loại trừ.")
	case code == codes.FailedPrecondition && reason == rules.IocListFromSourceReason:
		// Nhập đè hay xoá danh sách của một nguồn: lần giao kế sẽ ghi lại nên Detection engine từ chối.
		writeError(w, id, http.StatusConflict, reason, "Danh sách này do một nguồn TAXII giữ. Đổi hay xoá nguồn ở trang Tích hợp; trang IoC chỉ loại trừ và thu hồi từng giá trị.")
	case code == codes.FailedPrecondition && reason == rules.IocExclusionLimitReason:
		writeError(w, id, http.StatusConflict, reason, "Danh sách loại trừ đã đủ "+strconv.Itoa(rules.MaxIocExclusions)+" giá trị. Bỏ bớt trước khi thêm.")
	case code == codes.FailedPrecondition && reason == rules.IocLimitReason:
		writeFieldError(w, id, http.StatusConflict, reason,
			"Nhập tệp này thì quá "+strconv.Itoa(rules.MaxActiveIocs)+" IoC đang hiệu lực. Bỏ bớt IoC của danh sách khác trước.", limitNumbers(err))
	case code == codes.Unavailable && reason == rules.IocNotReadyReason:
		writeError(w, id, http.StatusServiceUnavailable, reason, "Chưa nhập được: luật Đối chiếu IoC chưa được tạo. Chạy lệnh seed của Detection engine.")
	case code == codes.InvalidArgument:
		writeAuthError(w, id, auth.InvalidRequest)
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}

// limitNumbers lấy "active" và "adding" từ ErrorInfo của lỗi IOC_LIMIT; nil khi không có.
func limitNumbers(err error) map[string]string {
	for _, detail := range status.Convert(err).Details() {
		if info, ok := detail.(*errdetails.ErrorInfo); ok {
			return info.GetMetadata()
		}
	}
	return nil
}
