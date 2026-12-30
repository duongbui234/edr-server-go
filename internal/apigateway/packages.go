package apigateway

import (
	"context"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	packages "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
)

// packageRPCTimeout là hạn của mọi RPC tới Update Service trừ AppendUpload và RemovePackage:
// chúng chỉ đụng PostgreSQL, hỏi chỗ trống hay xoá phần dở của một lượt, nên quá hạn này là dịch
// vụ treo.
const packageRPCTimeout = 5 * time.Second

// packageRemoveRPCTimeout là hạn của RemovePackage. Update Service tự trả "còn chờ" sau 5 giây,
// nên hạn phải dài hơn, nếu không câu trả lời đó không bao giờ tới Console.
const packageRemoveRPCTimeout = 8 * time.Second

// WithUpdateService gắn client mTLS của Update Service. Không gắn, hoặc gắn nil, thì tuyến
// Gói cập nhật trả 503.
func WithUpdateService(client updatev1.PackageAdminServiceClient) Option {
	return func(g *gateway) { g.packages = client }
}

// registerPackages nối các tuyến kho gói (06.20 mục 9.5) với hành động mà Identity & Access
// phải trả về cho đúng mẫu tuyến đó.
func (g *gateway) registerPackages() {
	g.protected(http.MethodGet, packages.PackagesPath, packages.PackagesRead, g.withPackages(g.listPackages))
	g.protected(http.MethodDelete, packages.PackagePath, packages.PackagesWrite, g.withPackages(g.removePackage))
	g.protected(http.MethodPost, packages.PackageUploadsPath, packages.PackagesWrite, g.withPackages(g.beginUpload))
	g.protected(http.MethodPut, packages.PackageUploadContentPath, packages.PackagesWrite, g.withPackages(g.appendUpload))
	g.protected(http.MethodGet, packages.PackageUploadPath, packages.PackagesWrite, g.withPackages(g.getUpload))
	g.protected(http.MethodPost, packages.PackageUploadCancelPath, packages.PackagesWrite, g.withPackages(g.cancelUpload))
}

// packagesJSON là thân GET /api/v1/packages.
type packagesJSON struct {
	ServerVersion string            `json:"server_version"`  // Phiên bản EDR Server, để so với min_server_version của gói.
	FreeBytes     uint64            `json:"free_bytes"`      // Chỗ trống của kho gói.
	MinFreeBytes  uint64            `json:"min_free_bytes"`  // Phải còn trống ít nhất chừng này sau khi nhập.
	TrustedKeys   []trustedKeysJSON `json:"trusted_keys"`    // Một phần tử cho mỗi loại gói.
	Packages      []packageJSON     `json:"packages"`        // Gói chưa xoá; [] khi kho trống.
	Uploads       []uploadJSON      `json:"uploads"`         // Lượt đang chạy và 10 lượt gần nhất, mới trước; [] với người không nhập được gói.
	RulesSyncedAt *string           `json:"rules_synced_at"` // Lần gần nhất Detection engine nhận danh sách gói luật; null là chưa lần nào.
	RulesOverdue  bool              `json:"rules_overdue"`   // Quá 5 phút chưa báo được: gói luật mới nhập chưa xem trước được.
	// Lần gần nhất Agent Management nhận danh sách gói. Gói nhập sau giờ này chưa chọn làm đích được.
	CatalogSyncedAt *string `json:"catalog_synced_at"` // null khi chưa lần nào.
	CatalogOverdue  bool    `json:"catalog_overdue"`   // Đã quá 5 phút không báo được: trang phải cảnh báo.
}

// trustedKeysJSON là khoá công khai server đang tin cho một loại gói.
type trustedKeysJSON struct {
	Kind          string   `json:"kind"`           // agent, content hoặc rules; cũng là tên thư mục khoá.
	KeyIDs        []string `json:"key_ids"`        // Mã khoá; [] là chưa nhập được gói loại này.
	RejectedFiles []string `json:"rejected_files"` // Tệp khoá bị bỏ qua, ví dụ agent/K2.pem; [] khi không có.
}

// packageJSON là một gói trong kho.
type packageJSON struct {
	ID               string            `json:"id"`                 // UUID của lần nhập.
	Kind             string            `json:"kind"`               // agent, content hoặc rules.
	Name             string            `json:"name"`               // Tên gói luật; rỗng ở hai loại kia.
	Title            string            `json:"title"`              // Tên gói luật cho người đọc.
	Version          string            `json:"version"`            // Ba số.
	MinServerVersion string            `json:"min_server_version"` // Phiên bản EDR Server tối thiểu.
	ReleasedAt       *string           `json:"released_at"`        // Giờ phát hành ghi trong gói.
	FileCount        uint32            `json:"file_count"`         // Số tệp.
	TotalBytes       uint64            `json:"total_bytes"`        // Tổng cỡ các tệp.
	ManifestSHA256   string            `json:"manifest_sha256"`    // Mã nội dung, để đối chiếu với bên phát hành.
	KeyIDs           []string          `json:"key_ids"`            // Mã khoá của các chữ ký số đã kiểm đúng.
	ImportedByName   string            `json:"imported_by_name"`   // Người nhập.
	ImportedAt       *string           `json:"imported_at"`        // Giờ vào kho.
	State            string            `json:"state"`              // Tên ở contract.StateName.
	RuleReview       string            `json:"rule_review"`        // Tình trạng ở Detection engine: waiting, pending, rejected, applied; rỗng khi không phải gói luật.
	RuleProblems     []ruleProblemJSON `json:"rule_problems"`      // Các luật sai, đã cắt. Có khi đang waiting: Detection engine không nhận cả gói.
	RuleProblemCount uint32            `json:"rule_problem_count"` // Tổng số luật sai, kể cả phần bị cắt.
	Uses             []string          `json:"uses"`               // Tên ở contract.UseName; [] khi không ai dùng. Lấy ở lượt báo gần nhất.
	RemoveError      string            `json:"remove_error"`       // Vì sao lần xoá gần nhất không được; rỗng khi không có.
}

// listPackages trả kho gói cập nhật cho cả ba vai trò. Tham số truy vấn nào cũng là 400;
// chưa gắn client, hoặc Update Service không trả lời được, là 503.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) listPackages(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), packageRPCTimeout)
	defer cancel()
	out, err := g.packages.ListPackages(ctx, &updatev1.ListPackagesRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(),
	})
	if err != nil {
		// Mọi lỗi của lượt đọc này đều là phía server: Gateway đã kiểm quyền ở trên.
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	body, ok := toPackagesJSON(out)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	writeJSON(w, http.StatusOK, body)
}

// toPackagesJSON đổi câu trả lời của Update Service sang khuôn REST.
//
// Trả false khi gặp loại gói hay tình trạng (của gói, của gói luật, của lượt tải lên) Gateway chưa biết, tức Update Service là bản mới
// hơn: báo tạm thời không dùng được thay vì hiện một gói với tình trạng sai.
func toPackagesJSON(in *updatev1.ListPackagesResponse) (packagesJSON, bool) {
	body := packagesJSON{
		ServerVersion:   in.GetServerVersion(),
		FreeBytes:       in.GetFreeBytes(),
		MinFreeBytes:    in.GetMinFreeBytes(),
		RulesSyncedAt:   optionalEventTime(in.GetRulesSyncedAt()),
		RulesOverdue:    in.GetRulesOverdue(),
		CatalogSyncedAt: optionalEventTime(in.GetCatalogSyncedAt()),
		CatalogOverdue:  in.GetCatalogOverdue(),
		TrustedKeys:     make([]trustedKeysJSON, 0, len(in.GetTrustedKeys())), // make thay vì nil để JSON là [] chứ không phải null.
		Packages:        make([]packageJSON, 0, len(in.GetPackages())),        // Như trên.
		Uploads:         make([]uploadJSON, 0, len(in.GetUploads())),          // Như trên.
	}
	for _, keys := range in.GetTrustedKeys() {
		kind := packages.KindName(keys.GetKind())
		if kind == "" {
			return packagesJSON{}, false
		}
		body.TrustedKeys = append(body.TrustedKeys, trustedKeysJSON{
			// Bắt đầu từ mảng rỗng để JSON là [] khi loại này chưa có khoá, hoặc không tệp nào bị bỏ qua.
			Kind: kind, KeyIDs: append([]string{}, keys.GetKeyIds()...), RejectedFiles: append([]string{}, keys.GetRejectedFiles()...),
		})
	}
	for _, p := range in.GetPackages() {
		kind, state := packages.KindName(p.GetKind()), packages.StateName(p.GetState())
		review, known := packages.ReviewName(p.GetRuleReview())
		if kind == "" || state == "" || !known {
			return packagesJSON{}, false
		}
		uses := make([]string, 0, len(p.GetUses())) // [] chứ không phải null.
		for _, use := range p.GetUses() {
			uses = append(uses, packages.UseName(use)) // Việc chưa biết vẫn hiện là đang dùng, không làm hỏng cả trang.
		}
		body.Packages = append(body.Packages, packageJSON{
			ID:               p.GetPackageId(),
			Kind:             kind,
			Name:             p.GetName(),
			Title:            p.GetTitle(),
			Version:          p.GetVersion(),
			MinServerVersion: p.GetMinServerVersion(),
			ReleasedAt:       optionalEventTime(p.GetReleasedAt()),
			FileCount:        p.GetFileCount(),
			TotalBytes:       p.GetTotalBytes(),
			ManifestSHA256:   p.GetManifestSha256(),
			KeyIDs:           append([]string{}, p.GetKeyIds()...),
			ImportedByName:   p.GetImportedByName(),
			ImportedAt:       optionalEventTime(p.GetImportedAt()),
			State:            state,
			RuleReview:       review,
			RuleProblems:     publicRuleProblems(p.GetRuleProblems()),
			RuleProblemCount: p.GetRuleProblemCount(),
			Uses:             uses,
			RemoveError:      p.GetRemoveError(),
		})
	}
	for _, u := range in.GetUploads() {
		upload, ok := toUploadJSON(u)
		if !ok {
			return packagesJSON{}, false
		}
		body.Uploads = append(body.Uploads, upload)
	}
	return body, true
}

// removePackage xoá một gói khỏi kho, không có thân yêu cầu (06.20 mục 7.2).
//
// Trả 204 khi đã xoá xong; 202 {"state":"removing"} khi Agent Management chưa trả lời, lúc đó việc
// xoá tự làm tiếp và trang xem kết quả ở danh sách. Lỗi: 400; 403; 404 khi gói không còn; 409
// PACKAGE_IN_USE, CATALOG_REJECTED, PACKAGE_REMOVE_UNSUPPORTED; 503, khi đó yêu cầu có thể đã được ghi
// nên trang phải đọc lại danh sách. Tham số như listPackages.
func (g *gateway) removePackage(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := session.GetRequestId()
	if r.URL.RawQuery != "" {
		writeAuthError(w, id, auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), packageRemoveRPCTimeout)
	defer cancel()
	out, err := g.packages.RemovePackage(ctx, &updatev1.RemovePackageRequest{
		Actor: adminActor(actor), RequestId: id, PackageId: r.PathValue("package_id"),
	})
	switch {
	case status.Code(err) == codes.NotFound:
		writeError(w, id, http.StatusNotFound, auth.NotFound, "Không tìm thấy gói này. Có thể gói đã được xoá.")
	case err != nil:
		writePackageError(w, id, err)
	case out.GetPending():
		writeJSON(w, http.StatusAccepted, struct {
			State string `json:"state"` // Luôn là removing, đúng tên ở danh sách gói.
		}{packages.StateName(updatev1.PackageState_PACKAGE_STATE_REMOVING)})
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
