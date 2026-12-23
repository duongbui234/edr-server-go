// Package detectionenginecontract giữ tuyến REST, hành động phân quyền, mã lỗi
// và tên giá trị mà API Gateway, Identity & Access và Detection engine cùng
// dùng cho trang Luật (06.16 mục 10).
package detectionenginecontract

import dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"

const (
	// RulesPath: tuyến REST đọc danh sách luật, chuyển sang ListRules.
	RulesPath = "/api/v1/rules"
	// RulePath: tuyến REST đọc một luật và mọi phiên bản, chuyển sang GetRule.
	RulePath = RulesPath + "/{rule_id}"
	// RulesRead: hành động phân quyền của hai tuyến đọc. Cả ba vai trò được làm.
	RulesRead = "rules.read"

	// Domain: domain của ErrorInfo trong lỗi Detection engine trả API Gateway.
	Domain = "detection-engine.edr"
	// NotFoundReason: không có luật, hoặc luật đã xoá (NOT_FOUND, HTTP 404).
	NotFoundReason = "RULE_NOT_FOUND"
)

// Tên chế độ luật: giá trị của cột rule.mode, cũng là tên ở REST.
var modeByName = map[string]dev1.RuleMode{
	"draft":  dev1.RuleMode_RULE_MODE_DRAFT,  // Nháp: không chạy.
	"trial":  dev1.RuleMode_RULE_MODE_TRIAL,  // Chạy thử: ghi kết quả khớp, không tạo cảnh báo.
	"alert":  dev1.RuleMode_RULE_MODE_ALERT,  // Bật cảnh báo.
	"paused": dev1.RuleMode_RULE_MODE_PAUSED, // Tạm dừng, nhớ chế độ trước.
}

// Mode đổi tên chế độ ở database và REST thành giá trị của hợp đồng gRPC. Tên
// lạ trả RULE_MODE_UNSPECIFIED.
func Mode(name string) dev1.RuleMode { return modeByName[name] }

// ModeName là chiều ngược lại của Mode. Giá trị lạ, gồm UNSPECIFIED, trả chuỗi
// rỗng.
func ModeName(mode dev1.RuleMode) string {
	for name, value := range modeByName {
		if value == mode {
			return name
		}
	}
	return ""
}
