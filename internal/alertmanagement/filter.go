package alertmanagement

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
)

// Filter là bộ lọc đã kiểm của người gọi (06.19 mục 6.2). Giá trị zero không lọc
// gì. Cảnh báo phải khớp mọi trường được đặt; trường nhiều giá trị khớp một giá
// trị là đủ. Bộ lọc chỉ thu hẹp: phạm vi nhóm nằm riêng ở Scope và luôn có mặt.
type Filter struct {
	Statuses    []string    // Giá trị cột alert.status. Rỗng: mọi trạng thái.
	Severities  []int       // Mức độ 2 tới 5 theo OCSF. Rỗng: mọi mức.
	Sources     []string    // Giá trị cột alert.source. Rỗng: mọi nguồn.
	StillActive bool        // true: chỉ cảnh báo đã xử lý nhưng còn tiếp diễn (06.19 mục 5.3).
	Rule        uuid.UUID   // Một luật. uuid.Nil: mọi luật.
	Agents      []uuid.UUID // Các bản cài của một Máy. Rỗng: KHÔNG lọc, nên Máy không có bản cài nào thì bên gọi phải tự trả rỗng.
	Groups      []uuid.UUID // Các nhóm lúc nhận sự kiện, đã gồm nhóm con (LLD 9.3 mục 23.4). Rỗng: KHÔNG lọc, nên bên gọi không được đổi một nhóm đã chọn thành danh sách rỗng.
	ByEventTime bool        // false: From và To tính theo giờ nhận bản tin; true: theo giờ phát sinh.
	From        time.Time   // Cận dưới đóng. Zero: không giới hạn.
	To          time.Time   // Cận trên mở. Zero: không giới hạn.
	Query       string      // Chuỗi ở ô tìm. Rỗng: không tìm.
}

// stillActive là điều kiện "đã xử lý nhưng còn tiếp diễn" (06.19 mục 5.3), dùng
// chung cho bộ lọc và phép đếm của đầu trang. Bản tin mới làm message_count vượt
// mốc lúc đóng, kể cả bản tin count = 0. Viết bằng hằng để khớp điều kiện của chỉ
// mục một phần alert_still_active.
const stillActive = `a.status = 'resolved' AND a.message_count > a.messages_at_close`

// likeEscaper thoát ba ký tự có nghĩa riêng của LIKE, để người dùng gõ % hay _
// thì tìm đúng ký tự đó. Dấu \ là ký tự thoát mặc định của PostgreSQL nên nó cũng
// phải được thoát.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// where dựng điều kiện WHERE của bảng alert AS a: phạm vi, rồi từng bộ lọc được
// đặt. Danh sách dùng nó; việc đếm cần cùng bộ lọc (06.19 mục 6.3) cũng dùng được.
//
// Tham số:
//   - scope: phạm vi đã kiểm của người gọi. Luôn là điều kiện đầu, chiếm $1 và $2.
//
// Trả chuỗi điều kiện và các tham số $1, $2… của nó. Chuỗi chỉ ghép hằng của gói
// này với số thứ tự tham số; mọi giá trị của người dùng đi bằng tham số.
func (f Filter) where(scope Scope) (string, []any) {
	where, args := visibleAlert, scope.args()
	// param thêm một giá trị vào args và trả chỗ đặt ($n) của nó trong câu.
	param := func(value any) string {
		args = append(args, value)
		return "$" + strconv.Itoa(len(args))
	}
	if len(f.Statuses) > 0 {
		where += " AND a.status = ANY (" + param(f.Statuses) + "::text[])"
		if !slices.ContainsFunc(f.Statuses, func(s string) bool { return !contract.Open(s) }) {
			// Lặp lại điều kiện của chỉ mục alert_open bằng hằng: PostgreSQL chỉ
			// dùng được chỉ mục một phần khi thấy điều kiện ngay trong câu.
			where += " AND a.status IN ('new', 'in_progress')"
		}
	}
	if len(f.Severities) > 0 {
		where += " AND a.severity_id = ANY (" + param(f.Severities) + "::smallint[])"
	}
	if len(f.Sources) > 0 {
		where += " AND a.source = ANY (" + param(f.Sources) + "::text[])"
	}
	if f.StillActive {
		where += " AND " + stillActive
	}
	if f.Rule != uuid.Nil {
		where += " AND a.rule_id = " + param(f.Rule) + "::uuid"
	}
	// Hai bộ lọc theo bản cài và theo nhóm chỉ nhìn các dòng thuộc phạm vi (inScope):
	// thiếu vế đó thì người xem biết được Máy của nhóm khác có trong một cảnh báo.
	if len(f.Agents) > 0 {
		where += " AND a.alert_id IN (SELECT m.alert_id FROM alert_agent AS m WHERE m.agent_id = ANY (" +
			param(f.Agents) + "::uuid[]) AND " + inScope + ")"
	}
	if len(f.Groups) > 0 {
		where += " AND a.alert_id IN (SELECT m.alert_id FROM alert_agent AS m WHERE m.group_id = ANY (" +
			param(f.Groups) + "::uuid[]) AND " + inScope + ")"
	}
	// Cảnh báo trải từ first tới last. Nó thuộc khoảng [From, To) khi hai đoạn giao
	// nhau: kết thúc không trước From và bắt đầu trước To.
	first, last := "a.created_at", "a.last_received_at"
	if f.ByEventTime {
		first, last = "a.first_seen_at", "a.last_seen_at"
	}
	if !f.From.IsZero() {
		where += " AND " + last + " >= " + param(f.From) + "::timestamptz"
	}
	if !f.To.IsZero() {
		where += " AND " + first + " < " + param(f.To) + "::timestamptz"
	}
	if f.Query != "" {
		pattern := param("%" + likeEscaper.Replace(f.Query) + "%") // Khớp một phần, dùng cho tên luật và tên Máy.
		exact := param(f.Query)                                    // Khớp đúng cả giá trị, dùng cho IP, hash, tài khoản, thực thể.
		// Gom ID từ từng nơi rồi mới đọc cảnh báo, nhanh hơn thử từng cảnh báo với
		// ba phép OR. Nhánh tên Máy có inScope: thiếu nó thì dò được tên Máy của nhóm
		// khác trong cảnh báo chạm hai nhóm. Hai nhánh kia tìm trên phần thuộc cả
		// cảnh báo, ai xem được cảnh báo cũng đọc được ở trang chi tiết (mục 6.1).
		where += " AND a.alert_id IN (" +
			"SELECT alert_id FROM alert WHERE title ILIKE " + pattern + " OR lower(entity_value) = lower(" + exact + ")" +
			" UNION SELECT m.alert_id FROM alert_agent AS m WHERE m.hostname ILIKE " + pattern + " AND " + inScope +
			" UNION SELECT alert_id FROM alert_observable WHERE lower(value) = lower(" + exact + "))"
	}
	return where, args
}

// newFilter kiểm bộ lọc của một RPC và đổi nó sang Filter. API Gateway đã kiểm
// khuôn của tham số REST; kiểm lại ở đây để một lỗi ở đó không thành kết quả rộng
// hơn điều người dùng chọn.
//
// Tham số:
//   - in: bộ lọc trong yêu cầu, nil là không lọc.
//
// Trả INVALID_ARGUMENT khi một giá trị ngoài miền; không bỏ qua giá trị sai.
func newFilter(in *alertsv1.AlertFilter) (Filter, error) {
	out := Filter{StillActive: in.GetStillActive(), ByEventTime: in.GetByEventTime(), Query: in.GetQuery()}
	invalid := func(what string) (Filter, error) {
		return Filter{}, status.Error(codes.InvalidArgument, what+" trong bộ lọc không hợp lệ")
	}
	for _, value := range in.GetStatuses() {
		name := contract.StatusName(value)
		if name == "" {
			return invalid("trạng thái")
		}
		out.Statuses = append(out.Statuses, name)
	}
	for _, value := range in.GetSeverityIds() {
		if value < alertcontract.SeverityLow || value > alertcontract.SeverityCritical {
			return invalid("mức độ")
		}
		out.Severities = append(out.Severities, int(value))
	}
	for _, value := range in.GetSources() {
		name := contract.SourceName(value)
		if name == "" {
			return invalid("nguồn")
		}
		out.Sources = append(out.Sources, name)
	}
	var ok bool
	if out.Rule, ok = filterID(in.GetRuleId()); !ok {
		return invalid("ID luật")
	}
	groups := in.GetGroupIds()
	if len(groups) == 0 && in.GetGroupId() != "" {
		groups = []string{in.GetGroupId()} // API Gateway bản cũ gửi một nhóm, chưa bung nhóm con.
	}
	for _, value := range groups {
		id, ok := filterID(value)
		if !ok || id == uuid.Nil { // Bỏ qua phần tử sai thì danh sách có thể thành rỗng, tức không lọc.
			return invalid("ID nhóm")
		}
		out.Groups = append(out.Groups, id)
	}
	for _, value := range in.GetAgentIds() {
		id, ok := filterID(value)
		if !ok || id == uuid.Nil { // Chuỗi rỗng trong danh sách không phải "không lọc".
			return invalid("ID bản cài")
		}
		out.Agents = append(out.Agents, id)
	}
	if out.From, ok = filterTime(in.GetFrom()); !ok {
		return invalid("giờ bắt đầu")
	}
	if out.To, ok = filterTime(in.GetTo()); !ok {
		return invalid("giờ kết thúc")
	}
	if !out.From.IsZero() && !out.To.IsZero() && !out.From.Before(out.To) {
		return invalid("khoảng giờ")
	}
	if out.Query != "" {
		// Đếm theo ký tự, không theo byte: tên luật tiếng Việt dài gấp đôi khi tính byte.
		// PostgreSQL không nhận byte 0 trong text nên chặn ở đây thay vì báo lỗi kho.
		length := utf8.RuneCountInString(out.Query)
		if length < contract.MinQuery || length > contract.MaxQuery || strings.ContainsRune(out.Query, 0) {
			return invalid("chuỗi tìm")
		}
	}
	return out, nil
}

// filterID đọc một ID của bộ lọc. Chuỗi rỗng trả uuid.Nil và true (không lọc).
// Trả false khi không phải UUID hoặc là UUID toàn số 0.
func filterID(text string) (uuid.UUID, bool) {
	if text == "" {
		return uuid.Nil, true
	}
	id, err := uuid.Parse(text)
	return id, err == nil && id != uuid.Nil
}

// filterTime đọc một mốc giờ của bộ lọc. Vắng mặt trả giờ zero và true (không
// giới hạn). Trả false khi mốc nằm ngoài miền mà protobuf cho phép.
func filterTime(value *timestamppb.Timestamp) (time.Time, bool) {
	if value == nil {
		return time.Time{}, true
	}
	if value.CheckValid() != nil {
		return time.Time{}, false
	}
	return value.AsTime(), true
}
