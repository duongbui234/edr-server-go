package apigateway

import (
	"encoding/json"
	"net/http"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// maxPolicyBody là trần thân của PUT /agent-groups/{group_id}/policy (LLD 9.4 mục 8.4). Trường hợp xấu nhất hợp lệ
// là 500 mục, mỗi mục một đường dẫn 1.024 byte và ghi chú 200 ký tự, khoảng 1 MiB; ký tự viết dạng \uXXXX dài hơn.
const maxPolicyBody = 2 << 20

// policyEntryJSON là một mục của loại trừ quét hoặc chặn ứng dụng trong phản hồi.
type policyEntryJSON struct {
	Kind  string `json:"kind"`  // folder, file hoặc sha256.
	Value string `json:"value"` // Đường dẫn đã chuẩn hoá, hoặc 64 ký tự hex thường.
	Note  string `json:"note"`  // Vì sao có mục này.
}

// policyListJSON là phần của riêng một nhóm ở một danh sách.
type policyListJSON struct {
	Entries []policyEntryJSON `json:"entries"` // Theo thứ tự người dùng nhập; mảng rỗng khi nhóm không thêm gì.
	Locked  bool              `json:"locked"`  // Nhóm bên dưới không thêm được.
}

// effectiveEntryJSON là một mục đang có hiệu lực ở một nhóm.
type effectiveEntryJSON struct {
	Kind   string        `json:"kind"`   // Như policyEntryJSON.
	Value  string        `json:"value"`  // Như policyEntryJSON.
	Note   *string       `json:"note"`   // null khi nhóm nguồn ngoài phạm vi người xem.
	Source *groupRefJSON `json:"source"` // Nhóm đã thêm mục này.
}

// effectiveListJSON là một danh sách đang có hiệu lực, đã cộng dồn từ nhóm gốc xuống.
type effectiveListJSON struct {
	Entries  []effectiveEntryJSON `json:"entries"`
	LockedBy *groupRefJSON        `json:"locked_by"` // Nhóm đang khoá; null khi không khoá.
}

// listLossJSON là một danh sách mà nhóm bên dưới sẽ mất. Chỉ nêu số mục: một lần khoá có thể làm mất hàng nghìn mục.
type listLossJSON struct {
	Section string `json:"section"` // scan_exclusions hoặc app_blocks.
	Entries uint32 `json:"entries"` // Số mục sẽ mất.
	Locked  bool   `json:"locked"`  // Mất cả khoá riêng.
}

// policyListBody là một danh sách trong thân lưu. Con trỏ để phân biệt thiếu trường hay null với giá trị rỗng: danh
// sách trống là xoá hết mục, nên thiếu entries không được hiểu như vậy.
type policyListBody struct {
	Entries *[]*struct {
		Kind  *string `json:"kind"`
		Value *string `json:"value"`
		Note  *string `json:"note"` // Chuỗi rỗng đi tiếp để Agent Management chỉ đúng dòng thiếu ghi chú.
	} `json:"entries"`
	Locked *bool `json:"locked"`
}

// parsePolicyList đọc một danh sách trong thân lưu. raw rỗng là vắng cả mục: trả nil, true, tức giữ nguyên danh
// sách đang có. Trả false khi raw là null, thiếu một trong hai trường, có trường lạ, hoặc một dòng thiếu kind,
// value hay note. Nội dung từng dòng do Agent Management kiểm, để lỗi nói được dòng nào sai và vì sao.
func parsePolicyList(raw json.RawMessage) (*am.PolicyListSetting, bool) {
	if len(raw) == 0 {
		return nil, true
	}
	var in *policyListBody
	if !decodeStrict(raw, &in) || in == nil || in.Entries == nil || in.Locked == nil {
		return nil, false
	}
	out := &am.PolicyListSetting{Entries: make([]*am.PolicyEntry, 0, len(*in.Entries)), Locked: *in.Locked}
	for _, entry := range *in.Entries {
		if entry == nil || entry.Kind == nil || entry.Value == nil || entry.Note == nil {
			return nil, false
		}
		out.Entries = append(out.Entries, &am.PolicyEntry{Kind: *entry.Kind, Value: *entry.Value, Note: *entry.Note})
	}
	return out, true
}

// toPolicyListJSON đổi phần của riêng một nhóm sang JSON; in vắng cho danh sách trống, không khoá.
func toPolicyListJSON(in *am.PolicyListSetting) policyListJSON {
	out := policyListJSON{Entries: make([]policyEntryJSON, 0, len(in.GetEntries())), Locked: in.GetLocked()}
	for _, entry := range in.GetEntries() {
		out.Entries = append(out.Entries, policyEntryJSON{Kind: entry.GetKind(), Value: entry.GetValue(), Note: entry.GetNote()})
	}
	return out
}

// toVersionListJSON đổi một danh sách của một phiên bản sang JSON. Trả nil khi vắng: phiên bản do Agent Management
// bản cũ lưu không nói gì về danh sách, khác với danh sách trống.
func toVersionListJSON(in *am.PolicyListSetting) *policyListJSON {
	if in == nil {
		return nil
	}
	out := toPolicyListJSON(in)
	return &out
}

// toEffectiveListJSON đổi một danh sách đang có hiệu lực sang JSON.
func toEffectiveListJSON(in *am.EffectiveList) effectiveListJSON {
	out := effectiveListJSON{Entries: make([]effectiveEntryJSON, 0, len(in.GetEntries())), LockedBy: toGroupRefJSON(in.GetLockedBy())}
	for _, item := range in.GetEntries() {
		out.Entries = append(out.Entries, effectiveEntryJSON{
			Kind: item.GetEntry().GetKind(), Value: item.GetEntry().GetValue(),
			Note: optionalMachineText(item.GetEntry().GetNote()), Source: toGroupRefJSON(item.GetSource()),
		})
	}
	return out
}

// toListLossesJSON đổi các danh sách sẽ mất của một nhóm sang JSON; luôn là mảng.
func toListLossesJSON(in []*am.PolicyListLoss) []listLossJSON {
	out := make([]listLossJSON, 0, len(in))
	for _, loss := range in {
		out = append(out, listLossJSON{Section: loss.GetSection(), Entries: loss.GetEntries(), Locked: loss.GetLocked()})
	}
	return out
}

// writeRefusalList trả một lỗi kèm danh sách chi tiết ở ngay thân lỗi, để Console chỉ đúng dòng sai hoặc đúng nhóm
// quá trần (LLD 9.4 mục 8.4).
//
// Tham số:
//   - id:      ID của yêu cầu.
//   - code:    mã HTTP.
//   - reason:  mã lỗi máy đọc được.
//   - message: câu tiếng Việt cho người dùng.
//   - field:   tên trường trong thân lỗi, cũng là khoá trong metadata.
//   - text:    chuỗi JSON Agent Management gửi, một mảng T. Vắng hoặc hỏng thì trường là mảng rỗng: người dùng vẫn
//     nhận đúng mã lỗi, chỉ thiếu phần chỉ chỗ.
func writeRefusalList[T any](w http.ResponseWriter, id string, code int, reason, message, field, text string) {
	var list []T
	if err := json.Unmarshal([]byte(text), &list); err != nil || list == nil {
		list = []T{} // Giải mã hỏng giữa chừng để lại phần đầu; bỏ luôn, vì danh sách cụt trông như đã đủ.
	}
	w.Header().Set("Cache-Control", "no-store") // Như writeError: phản hồi lỗi gắn với một phiên.
	writeJSON(w, code, map[string]any{"code": reason, "message": message, "request_id": id, field: list})
}
