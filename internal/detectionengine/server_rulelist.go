package detectionengine

// Danh sách luật của trang Luật (06.16 mục 24.2): đọc bộ lọc và mốc trang của yêu cầu, rồi trả một trang.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
)

// maxRuleName là số ký tự nhiều nhất của tên luật, bằng CHECK của cột rule.name.
const maxRuleName = 200

// rulePageToken là khuôn JSON của mốc trang. API Gateway và trình duyệt chỉ chuyển tiếp nguyên văn, nên mọi trường
// được kiểm lại khi nhận về.
type rulePageToken struct {
	NowUS int64     `json:"n"` // Giờ kho của trang đầu, micro giây Unix: để mọi trang xét "chậm lịch" như nhau.
	Rank  int       `json:"r"` // Hạng của luật cuối trang trước.
	Name  string    `json:"s"` // Tên của nó.
	ID    uuid.UUID `json:"i"` // ID của nó.
}

// encodeRulePageToken viết mốc thành chuỗi gửi cho người gọi; nil thành chuỗi rỗng. now là giờ đã dùng để xếp hạng.
func encodeRulePageToken(next *ledger.RulePageKey, now time.Time) string {
	if next == nil {
		return ""
	}
	// Số, chuỗi và UUID nên Marshal không thể lỗi.
	raw, _ := json.Marshal(rulePageToken{NowUS: now.UnixMicro(), Rank: next.Rank, Name: next.Name, ID: next.ID})
	return base64.RawURLEncoding.EncodeToString(raw)
}

// decodeRulePageToken đọc lại mốc trang: khoá của luật cuối trang trước và giờ của trang đầu. Trả false khi chuỗi không
// phải mốc do encodeRulePageToken viết.
func decodeRulePageToken(value string) (*ledger.RulePageKey, time.Time, bool) {
	if len(value) > contract.MaxRulePageToken {
		return nil, time.Time{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, time.Time{}, false
	}
	var t rulePageToken
	if json.Unmarshal(raw, &t) != nil || t.NowUS <= 0 || t.Rank < ledger.RankFailing || t.Rank > ledger.RankOther ||
		t.ID == uuid.Nil || !validNameText(t.Name) {
		return nil, time.Time{}, false
	}
	return &ledger.RulePageKey{Rank: t.Rank, Name: t.Name, ID: t.ID}, time.UnixMicro(t.NowUS).UTC(), true
}

// validNameText cho biết value so được với tên luật: không dài hơn một tên, và không có byte 0 mà PostgreSQL không nhận.
func validNameText(value string) bool {
	return utf8.RuneCountInString(value) <= maxRuleName && !strings.ContainsRune(value, 0)
}

// rulePageRequest đổi yêu cầu gRPC thành bộ lọc của sổ khớp. Now và After lấy từ mốc trang khi có; trang đầu để Now
// zero cho bên gọi điền giờ kho.
//
// Trả INVALID_ARGUMENT khi page_size, page_token, package_name hay name_contains sai.
func rulePageRequest(req *dev1.ListRulesRequest) (ledger.RulePageRequest, error) {
	out := ledger.RulePageRequest{
		Size:          int(req.GetPageSize()),     // 0: mọi luật.
		Package:       req.GetPackageName(),       // Rỗng: không lọc theo gói.
		NameContains:  req.GetNameContains(),      // Rỗng: không lọc theo tên.
		DroppedDrafts: req.GetWithDroppedDrafts(), // Liệt kê cả luật Nháp không còn trong gói.
		Slack:         behindAfter,                // Cùng ngưỡng với cờ behind của từng luật.
	}
	switch {
	case req.GetPageSize() > contract.RulesPageSize:
		return out, status.Error(codes.InvalidArgument, "page_size quá lớn")
	case out.Package != "" && !packagecontract.ValidPackageName(out.Package):
		return out, status.Error(codes.InvalidArgument, "tên gói không hợp lệ")
	case utf8.RuneCountInString(out.NameContains) > contract.MaxRuleNameFilter || strings.ContainsRune(out.NameContains, 0):
		return out, status.Error(codes.InvalidArgument, "đoạn tên cần tìm không hợp lệ")
	}
	if token := req.GetPageToken(); token != "" {
		after, now, ok := decodeRulePageToken(token)
		if !ok || out.Size == 0 { // Đọc mọi luật thì không có trang sau nào để mà đứng.
			return out, status.Error(codes.InvalidArgument, "page_token không hợp lệ")
		}
		out.After, out.Now = after, now
	}
	return out, nil
}

// ListRules trả luật chưa xoá kèm tình trạng chạy: mọi luật khi page_size là 0, một trang khi có page_size. Trả các mã
// lỗi ghi ở proto.
func (s *server) ListRules(ctx context.Context, req *dev1.ListRulesRequest) (*dev1.ListRulesResponse, error) {
	viewer, err := viewerScope(req.GetActor()) // Luật hiện cho mọi người; phạm vi nhóm chỉ giới hạn số đếm.
	if err != nil {
		return nil, err
	}
	filter, err := rulePageRequest(req)
	if err != nil {
		return nil, err
	}
	if filter.Now.IsZero() {
		// Cắt tới micro giây, độ phân giải của PostgreSQL và của mốc trang, để thứ tự và cờ behind dùng đúng một giờ.
		filter.Now = s.storeNow(ctx).Truncate(time.Microsecond)
	}
	page, err := s.book.RulePage(ctx, filter, viewer)
	if err != nil {
		return nil, s.readFailure(ctx, err)
	}
	out := &dev1.ListRulesResponse{
		NextPageToken: encodeRulePageToken(page.Next, filter.Now), // Rỗng ở trang cuối.
		Total:         page.Total,                                 // Cả bộ lọc.
		Failing:       page.Failing,                               // Cả bộ lọc.
		Behind:        page.Behind,                                // Cả bộ lọc.
		PackageNames:  page.PackageNames,                          // Cho ô chọn gói.
		DroppedDrafts: page.DroppedDrafts,                         // Số luật đang ẩn.
	}
	for _, r := range page.Rules {
		out.Rules = append(out.Rules, ruleMessage(r, filter.Now))
	}
	return out, nil
}
