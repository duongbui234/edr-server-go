package apigateway

// Danh sách luật của trang Luật (06.16 mục 24.2, 24.3): một trang 100 luật, lọc theo gói và theo tên.

import (
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"google.golang.org/grpc"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// ruleListJSON là một trang luật cùng số đếm của cả bộ lọc.
type ruleListJSON struct {
	Items         []ruleJSON `json:"items"`           // Luật lỗi, luật chậm lịch, rồi theo tên.
	NextPageToken string     `json:"next_page_token"` // Gửi lại ở page_token để đọc trang sau; rỗng ở trang cuối.
	Total         uint32     `json:"total"`           // Số luật của bộ lọc.
	Failing       uint32     `json:"failing"`         // Số luật đang lỗi trong đó.
	Behind        uint32     `json:"behind"`          // Số luật chậm lịch trong đó.
	PackageNames  []string   `json:"package_names"`   // Mọi tên gói đang có luật, cho ô chọn gói.
	DroppedDrafts uint32     `json:"dropped_drafts"`  // Số luật Nháp không còn trong gói đang bị ẩn.
}

// ruleListRequest đọc tham số của tuyến danh sách luật thành yêu cầu gRPC: package, name, dropped_drafts và page_token.
// Giá trị rỗng là không lọc. Trả false khi có tham số lạ, tham số viết hai lần hoặc giá trị sai, để một lỗi chính tả
// không lặng lẽ thành "không lọc".
func ruleListRequest(rawQuery string) (*dev1.ListRulesRequest, bool) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return nil, false
	}
	out := &dev1.ListRulesRequest{PageSize: rules.RulesPageSize} // Luôn một trang: đọc mọi luật quá nặng cho trình duyệt.
	for key, values := range query {
		if len(values) != 1 {
			return nil, false
		}
		value := values[0]
		// Chuỗi gRPC phải là UTF-8, và PostgreSQL không nhận byte 0.
		if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
			return nil, false
		}
		switch key {
		case "package":
			if value != "" && !packagecontract.ValidPackageName(value) {
				return nil, false
			}
			out.PackageName = value
		case "name":
			if utf8.RuneCountInString(value) > rules.MaxRuleNameFilter {
				return nil, false
			}
			out.NameContains = value
		case "dropped_drafts":
			if value != "true" && value != "false" {
				return nil, false
			}
			out.WithDroppedDrafts = value == "true"
		case "page_token":
			if len(value) > rules.MaxRulePageToken {
				return nil, false
			}
			out.PageToken = value // Detection engine kiểm khuôn của mốc.
		default:
			return nil, false
		}
	}
	return out, true
}

// listRules trả một trang luật kèm tình trạng chạy, theo bộ lọc ở ruleListRequest. Tham số sai trả 400; Detection
// engine không trả lời được thì trả 503.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) listRules(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	in, ok := ruleListRequest(r.URL.RawQuery)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in.Actor = adminActor(actor)
	// 100 luật, mỗi luật truy vấn tới 8.192 ký tự và mô tả 2.000 ký tự tiếng Việt, có thể vượt 4 MiB mặc định.
	out, err := g.rules.ListRules(r.Context(), in, grpc.MaxCallRecvMsgSize(rules.MaxRulePackageReply))
	if err != nil {
		writeRuleError(w, session.GetRequestId(), err)
		return
	}
	list := ruleListJSON{
		Items:         make([]ruleJSON, 0, len(out.GetRules())),     // make thay vì nil để JSON là [] chứ không phải null.
		NextPageToken: out.GetNextPageToken(),                       // Rỗng ở trang cuối.
		Total:         out.GetTotal(),                               // Cả bộ lọc.
		Failing:       out.GetFailing(),                             // Cả bộ lọc.
		Behind:        out.GetBehind(),                              // Cả bộ lọc.
		PackageNames:  append([]string{}, out.GetPackageNames()...), // [] khi chưa luật nào thuộc gói.
		DroppedDrafts: out.GetDroppedDrafts(),                       // Số luật đang ẩn.
	}
	for _, r := range out.GetRules() {
		list.Items = append(list.Items, publicRule(r))
	}
	writeJSON(w, http.StatusOK, list)
}
