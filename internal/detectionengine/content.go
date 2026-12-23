package detectionengine

// Kiểm và chuẩn hoá nội dung luật mà người dùng gõ (06.16 mục 3.2, 3.3, 10), trước khi
// lưu thành một phiên bản của luật SOC. Luật đi kèm server không đi qua đây.
//
// Mọi trần bằng đúng trần của database (migration 00001) và của bản tin cảnh báo
// (alertcontract), nên một nội dung qua được hàm này thì lưu được, chạy được và gửi
// được cảnh báo.

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"google.golang.org/genproto/googleapis/rpc/errdetails" // BadRequest: nêu từng trường sai, theo Google AIP-193.

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/pipe"
)

const (
	maxQueryRunes   = 8192   // CHECK của rule_version.query.
	minSchedule     = 5      // Chu kỳ ngắn nhất theo lịch; 1 là tức thời.
	maxDay          = 86400  // Trần của chu kỳ, cửa sổ đếm và thời gian chờ: 24 giờ.
	minGroupSeconds = 3600   // Cửa sổ gộp ngắn nhất: 1 giờ.
	maxGroupSeconds = 604800 // Cửa sổ gộp dài nhất: 7 ngày.
	maxRiskScore    = 100    // Điểm rủi ro từ 0 tới 100.
)

// queryTooLong là mã QueryProblem của truy vấn quá trần; các mã còn lại do gói pipe đặt.
const queryTooLong = "QUERY_TOO_LONG"

// Mã lỗi của một trường, đi trong BadRequest tới API Gateway rồi tới console, nơi đổi
// thành câu tiếng Việt cạnh ô nhập.
const (
	fieldRequired     = "REQUIRED"            // Bỏ trống trường bắt buộc, gồm cửa sổ đếm và mức độ của luật đếm.
	fieldTooLong      = "TOO_LONG"            // Quá trần ký tự.
	fieldInvalid      = "INVALID"             // Có ký tự hay định dạng không dùng được.
	fieldOutOfRange   = "OUT_OF_RANGE"        // Số nằm ngoài khoảng.
	fieldNotAllowed   = "NOT_ALLOWED"         // Trường không dùng cho loại luật này.
	fieldTooFrequent  = "TOO_FREQUENT"        // Luật đếm phải chạy mỗi 5 giây trở lên.
	fieldTooMany      = "TOO_MANY"            // Quá số phần tử.
	fieldDuplicate    = "DUPLICATE"           // Một phần tử ghi hai lần.
	fieldUnknownField = "UNKNOWN_FIELD"       // Trường thực thể ngoài danh mục của truy vấn.
	fieldCountField   = "MUST_BE_COUNT_FIELD" // Luật đếm chỉ gộp theo trường đứng sau by.
)

// attackID là mã kỹ thuật MITRE ATT&CK, ví dụ T1110 hay kỹ thuật con T1059.001.
var attackID = regexp.MustCompile(`^T[0-9]{4}(\.[0-9]{3})?$`)

// checked là kết quả kiểm một nội dung. Không có lỗi nào thì name và content lưu được.
type checked struct {
	name       string                                  // Tên luật đã bỏ khoảng trắng hai đầu.
	content    ledger.RuleContent                      // Nội dung phiên bản đã chuẩn hoá.
	problems   []*dev1.QueryProblem                    // Chỗ sai trong câu truy vấn, theo byte.
	violations []*errdetails.BadRequest_FieldViolation // Trường ngoài miền.
}

// invalid ghi một lỗi của trường field với mã code.
func (c *checked) invalid(field, code string) {
	c.violations = append(c.violations, &errdetails.BadRequest_FieldViolation{
		Field:  field, // Tên trường của RuleContent, cũng là tên ở JSON của REST.
		Reason: code,  // Một trong các hằng field… ở trên.
	})
}

// ok cho biết nội dung không có lỗi nào.
func (c *checked) ok() bool { return len(c.problems) == 0 && len(c.violations) == 0 }

// checkContent kiểm nội dung in và chuẩn hoá nó để lưu. Báo mọi lỗi tìm thấy một lượt,
// để người viết luật không phải sửa từng lỗi một.
//
// Luật đếm (truy vấn có stats count by) được lưu với entity_fields là đúng trường sau by
// và group_by = 'entity': engine gộp cảnh báo theo thứ được đếm, và một luật đếm gộp
// theo từng sự kiện thì không có nghĩa (06.16 mục 3.3, 8.1).
//
// Tham số in là message RuleContent do API Gateway chuyển từ trình duyệt; mọi trường
// đều là dữ liệu chưa tin được.
func checkContent(in *dev1.RuleContent) checked {
	out := checked{
		name: strings.TrimSpace(in.GetName()), // Bỏ khoảng trắng hai đầu để hai tên trông giống nhau không cùng tồn tại.
		content: ledger.RuleContent{
			Query:           in.GetQuery(),                               // Giữ nguyên văn: vị trí lỗi lần sau tính trên đúng câu này.
			Description:     strings.TrimSpace(in.GetDescription()),      // Lời cho người xử lý cảnh báo.
			EverySeconds:    in.GetEverySeconds(),                        // Chu kỳ chạy, kiểm ở checkNumbers.
			WindowSeconds:   in.GetWindowSeconds(),                       // Cửa sổ đếm; 0 là luật lọc.
			AlertPerEvent:   in.GetAlertPerEvent(),                       // Mỗi sự kiện một cảnh báo.
			EntityFields:    append([]string{}, in.GetEntityFields()...), // Không nil, để kho ghi mảng rỗng.
			GroupSeconds:    in.GetGroupSeconds(),                        // Độ dài cửa sổ gộp.
			CooldownSeconds: in.GetCooldownSeconds(),                     // Khoảng cách tối thiểu giữa hai bản tin.
			SeverityID:      in.GetSeverityId(),                          // Mức độ; 0 là theo sự kiện.
			RiskScore:       in.GetRiskScore(),                           // Điểm rủi ro.
			Attack:          append([]string{}, in.GetAttack()...),       // Không nil, như EntityFields.
		},
	}
	out.checkTexts()
	out.checkNumbers()
	out.checkLists()
	out.checkQuery()
	return out
}

// checkTexts kiểm tên và mô tả.
func (c *checked) checkTexts() {
	switch {
	case c.name == "":
		c.invalid("name", fieldRequired)
	case utf8.RuneCountInString(c.name) > alertcontract.MaxTitle:
		c.invalid("name", fieldTooLong)
	case strings.ContainsFunc(c.name, breaksLine): // Tên là tiêu đề một dòng của cảnh báo.
		c.invalid("name", fieldInvalid)
	}
	switch {
	case utf8.RuneCountInString(c.content.Description) > alertcontract.MaxDescription:
		c.invalid("description", fieldTooLong)
	case strings.ContainsFunc(c.content.Description, func(r rune) bool { // Mô tả được xuống dòng, không nhận ký tự điều khiển khác.
		return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
	}):
		c.invalid("description", fieldInvalid)
	}
}

// breaksLine cho biết r là ký tự điều khiển hoặc dấu ngắt dòng của Unicode.
func breaksLine(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }

// checkNumbers kiểm khoảng của các số.
func (c *checked) checkNumbers() {
	v := c.content
	if v.EverySeconds != 1 && (v.EverySeconds < minSchedule || v.EverySeconds > maxDay) {
		c.invalid("every_seconds", fieldOutOfRange)
	}
	if v.WindowSeconds > maxDay {
		c.invalid("window_seconds", fieldOutOfRange)
	}
	if v.GroupSeconds < minGroupSeconds || v.GroupSeconds > maxGroupSeconds {
		c.invalid("group_seconds", fieldOutOfRange)
	}
	if v.CooldownSeconds > maxDay {
		c.invalid("cooldown_seconds", fieldOutOfRange)
	}
	if v.SeverityID == 1 || v.SeverityID > 5 { // 0: lấy từ sự kiện; 2 tới 5 theo OCSF.
		c.invalid("severity_id", fieldOutOfRange)
	}
	if v.RiskScore > maxRiskScore {
		c.invalid("risk_score", fieldOutOfRange)
	}
}

// checkLists kiểm mã ATT&CK và trường thực thể.
func (c *checked) checkLists() {
	switch attack := c.content.Attack; {
	case len(attack) > alertcontract.MaxAttacks:
		c.invalid("attack", fieldTooMany)
	case slices.ContainsFunc(attack, func(code string) bool { return !attackID.MatchString(code) }):
		c.invalid("attack", fieldInvalid)
	case repeats(attack):
		c.invalid("attack", fieldDuplicate)
	}
	switch fields := c.content.EntityFields; {
	case len(fields) > alertcontract.MaxEntityFields:
		c.invalid("entity_fields", fieldTooMany)
	case slices.ContainsFunc(fields, func(name string) bool { return !slices.Contains(pipe.Fields(), name) }):
		c.invalid("entity_fields", fieldUnknownField)
	case repeats(fields):
		c.invalid("entity_fields", fieldDuplicate)
	}
}

// repeats cho biết values có phần tử ghi hai lần.
func repeats(values []string) bool {
	return len(slices.Compact(slices.Sorted(slices.Values(values)))) != len(values)
}

// checkQuery phân tích câu truy vấn rồi kiểm các trường phụ thuộc loại luật mà câu
// chọn: có stats count by là luật đếm, không có là luật lọc.
func (c *checked) checkQuery() {
	if utf8.RuneCountInString(c.content.Query) > maxQueryRunes {
		// Câu quá dài thì không phân tích: trần này cũng giữ công phân tích có hạn. Báo
		// như một lỗi của truy vấn để CheckQuery cũng thấy.
		// Reason là mã ổn định; Message nói trần độ dài cho người viết.
		c.problems = append(c.problems, &dev1.QueryProblem{Reason: queryTooLong, Message: "truy vấn dài quá 8.192 ký tự"})
		return
	}
	query, err := pipe.Parse(c.content.Query)
	if bad, ok := errors.AsType[*pipe.Error](err); ok { // Parse chỉ trả *pipe.Error.
		for _, p := range bad.Problems {
			c.problems = append(c.problems, queryProblem(c.content.Query, p))
		}
		return
	}
	v := &c.content
	by := query.GroupBy()
	if by == "" { // Luật lọc.
		if v.WindowSeconds > 0 {
			c.invalid("window_seconds", fieldNotAllowed)
		}
		if v.AlertPerEvent && len(v.EntityFields) > 0 { // Mỗi sự kiện một cảnh báo thì không gộp theo trường nào.
			c.invalid("entity_fields", fieldNotAllowed)
		}
		return
	}
	if v.WindowSeconds == 0 {
		c.invalid("window_seconds", fieldRequired)
	}
	if v.EverySeconds == 1 { // Luật đếm đọc cả cửa sổ mỗi lần chạy, không chạy tức thời.
		c.invalid("every_seconds", fieldTooFrequent)
	}
	if v.SeverityID == 0 { // Cảnh báo đếm gộp nhiều sự kiện nên không có mức độ của sự kiện để lấy.
		c.invalid("severity_id", fieldRequired)
	}
	if v.AlertPerEvent {
		c.invalid("alert_per_event", fieldNotAllowed)
	}
	switch {
	case len(v.EntityFields) == 0:
		v.EntityFields = []string{by} // Trường được đếm là thực thể của cảnh báo.
	case !slices.Equal(v.EntityFields, []string{by}):
		c.invalid("entity_fields", fieldCountField)
	}
}

// queryProblem đổi một chỗ sai của gói pipe sang message của hợp đồng, với vị trí tính
// bằng byte của query. query dài tối đa 8.192 ký tự nên vị trí luôn vừa uint32.
func queryProblem(query string, p pipe.Problem) *dev1.QueryProblem {
	offset, length := p.Span(query)
	return &dev1.QueryProblem{
		Reason:  p.Code,         // Mã ổn định.
		Offset:  uint32(offset), // #nosec G115 -- query ≤ 8.192 ký tự, tức ≤ 32 KiB.
		Length:  uint32(length), // #nosec G115 -- như trên.
		Message: p.Message,      // Câu giải thích tiếng Việt.
	}
}
