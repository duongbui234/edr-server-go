package apigateway

import (
	"encoding/hex"
	"mime"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	alerts "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// maxCommandBody là trần thân của POST /commands (LLD 9.3 mục 6.5). Lớn hơn mức
// chung 8 KiB để chọn nhầm vài trăm Máy vẫn đọc được thân và nhận đúng
// COMMAND_TOO_MANY_TARGETS thay vì lỗi khuôn dạng.
const maxCommandBody = 64 << 10

// commandCreateBody là thân của POST /commands (LLD 9.3 mục 6.5). Người tạo không
// nằm ở đây: lấy từ phiên đã kiểm.
type commandCreateBody struct {
	BatchID          string   `json:"batch_id"`           // Console sinh khi mở hộp thoại; giữ nguyên khi gửi lại để không tạo lệnh hai lần.
	Kind             string   `json:"kind"`               // Loại lệnh; Đợt 1 chỉ có scan.
	AgentIDs         []string `json:"agent_ids"`          // Các bản cài nhận lệnh, 1–100, khác nhau.
	ScanMode         string   `json:"scan_mode"`          // quick hoặc full.
	ExpiresInSeconds int64    `json:"expires_in_seconds"` // Hạn tính từ lúc server tạo lệnh, 1 giờ tới 7 ngày.
	AlertID          *string  `json:"alert_id"`           // Cảnh báo dẫn tới lệnh; null khi tạo từ trang Máy.
}

// commandTargetsJSON là phản hồi khi yêu cầu được nhận, kể cả khi không tạo được
// lệnh nào.
type commandTargetsJSON struct {
	BatchID string              `json:"batch_id"` // Đợt lệnh, để mở trang Lệnh lọc theo đợt.
	Targets []commandTargetJSON `json:"targets"`  // Mỗi bản cài một phần tử, theo thứ tự yêu cầu.
}

// commandTargetJSON là kết quả của một bản cài (LLD 9.3 mục 4.2). Giá trị vắng là null.
type commandTargetJSON struct {
	AgentID     string  `json:"agent_id"`     // Bản cài đã yêu cầu.
	Hostname    *string `json:"hostname"`     // Tên Máy; null khi ngoài phạm vi hoặc chưa biết tên.
	Result      string  `json:"result"`       // created, existing, unsupported, agent_ended hoặc out_of_scope.
	CommandID   *string `json:"command_id"`   // Chỉ có khi created hoặc existing.
	MachineID   *string `json:"machine_id"`   // Máy của bản cài; null khi ngoài phạm vi.
	EndedReason *string `json:"ended_reason"` // Chỉ có khi agent_ended.
}

// createCommands tạo lệnh quét cho nhiều bản cài. Check đã kiểm vai trò, Origin và CSRF
// trước khi tới đây. Thân sai khuôn trả 400 mà không gọi Agent Management. Yêu cầu được
// nhận thì luôn trả 200: bản cài bị từ chối nằm trong targets, không phải lỗi của cả yêu cầu.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính và phạm vi nhóm do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) createCommands(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body commandCreateBody
	contentType, _, err := mime.ParseMediaType(singleHeader(r, "Content-Type"))
	if err != nil || contentType != "application/json" || r.URL.RawQuery != "" ||
		!readJSONWithin(w, r, &body, maxCommandBody) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	// Xét trần trước các trường khác: người chọn nhầm cần biết đúng việc phải sửa.
	if len(body.AgentIDs) > contract.MaxCommandTargets {
		writeTooManyTargets(w, session.GetRequestId())
		return
	}
	in, ok := body.message()
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in.Actor = adminActor(actor)
	out, err := g.commands.CreateScanCommands(r.Context(), in)
	if err != nil {
		writeCommandError(w, session.GetRequestId(), err)
		return
	}
	created := commandTargetsJSON{BatchID: in.GetBatchId(), Targets: make([]commandTargetJSON, 0, len(out.GetTargets()))}
	for _, target := range out.GetTargets() {
		created.Targets = append(created.Targets, commandTargetJSON{
			AgentID: target.GetAgentId(), Hostname: optionalMachineText(target.GetHostname()), Result: target.GetResult(),
			CommandID: optionalMachineText(target.GetCommandId()), MachineID: optionalMachineText(target.GetMachineId()),
			EndedReason: optionalMachineText(target.GetEndedReason()),
		})
	}
	writeJSON(w, http.StatusOK, created)
}

// message kiểm khuôn của thân và đổi sang yêu cầu gRPC, chưa có danh tính. Trả false khi
// thiếu trường, loại lệnh hay kiểu quét lạ, UUID sai, không có hoặc trùng bản cài, hạn
// ngoài 1 giờ–7 ngày, hoặc mã cảnh báo sai dạng.
func (b commandCreateBody) message() (*am.CreateScanCommandsRequest, bool) {
	mode := parseScanMode(b.ScanMode)
	// So theo giây, không đổi sang time.Duration: số quá lớn nhân lên sẽ tràn và lọt vào khoảng.
	tooShort := b.ExpiresInSeconds < int64(contract.MinCommandTTL/time.Second)
	tooLong := b.ExpiresInSeconds > int64(contract.MaxCommandTTL/time.Second)
	batchID, ok := canonicalUUID(b.BatchID)
	if !ok || b.Kind != contract.CommandKindScan || mode == uplink.ScanMode_SCAN_MODE_UNSPECIFIED ||
		tooShort || tooLong || len(b.AgentIDs) == 0 {
		return nil, false
	}
	in := &am.CreateScanCommandsRequest{BatchId: batchID, ScanMode: mode, ExpiresInSeconds: b.ExpiresInSeconds}
	for _, text := range b.AgentIDs {
		id, ok := canonicalUUID(text)
		if !ok || slices.Contains(in.AgentIds, id) {
			return nil, false
		}
		in.AgentIds = append(in.AgentIds, id)
	}
	if b.AlertID != nil {
		alertID, ok := alertIDBytes(*b.AlertID)
		if !ok {
			return nil, false
		}
		in.AlertId = alertID
	}
	return in, true
}

// parseScanMode đổi kiểu quét dạng chữ sang giá trị của hợp đồng. Tên lạ hoặc rỗng thành
// SCAN_MODE_UNSPECIFIED, bên gọi từ chối.
func parseScanMode(name string) uplink.ScanMode {
	switch name {
	case contract.ScanModeQuick:
		return uplink.ScanMode_SCAN_MODE_QUICK
	case contract.ScanModeFull:
		return uplink.ScanMode_SCAN_MODE_FULL
	default:
		return uplink.ScanMode_SCAN_MODE_UNSPECIFIED
	}
}

// canonicalUUID kiểm text như queryUUID rồi viết lại bằng chữ thường. Cùng một ID viết
// hoa và viết thường phải ra một chuỗi, nếu không chúng lọt qua phép kiểm trùng.
func canonicalUUID(text string) (string, bool) {
	if !queryUUID(text) {
		return "", false
	}
	return uuid.MustParse(text).String(), true // queryUUID vừa phân tích được nên không panic.
}

// alertIDBytes đổi mã cảnh báo 64 ký tự hex của API sang 32 byte của hợp đồng nội bộ. Trả
// false khi sai khuôn. Không hỏi Alert Management mã này có thật không (LLD 9.3 mục 6.5).
func alertIDBytes(text string) ([]byte, bool) {
	if !alerts.ValidAlertID(text) {
		return nil, false
	}
	data, err := hex.DecodeString(text)
	return data, err == nil
}
