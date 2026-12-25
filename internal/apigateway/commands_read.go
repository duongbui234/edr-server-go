package apigateway

import (
	"encoding/hex"
	"net/http"
	"slices"
	"strconv"
	"time"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// commandJSON là một lệnh trong danh sách và chi tiết (LLD 9.3 mục 6.5, 9.4 mục 8.4). Giá trị vắng là null.
type commandJSON struct {
	CommandID       string     `json:"command_id"`        // Mã lệnh.
	BatchID         string     `json:"batch_id"`          // Đợt lệnh: các lệnh tạo trong một yêu cầu.
	Kind            string     `json:"kind"`              // scan hoặc restore.
	ScanMode        *string    `json:"scan_mode"`         // quick hoặc full; null với lệnh khôi phục.
	State           string     `json:"state"`             // Một trong mười trạng thái; Console đổi sang nhãn.
	AgentID         string     `json:"agent_id"`          // Bản cài nhận lệnh.
	MachineID       string     `json:"machine_id"`        // Máy của bản cài.
	Hostname        *string    `json:"hostname"`          // Tên Máy hiện tại; null khi chưa biết.
	GroupID         string     `json:"group_id"`          // Nhóm hiện tại của bản cài (Đ6).
	CreatedByName   string     `json:"created_by_name"`   // Tên đăng nhập của người tạo.
	CreatedAt       *time.Time `json:"created_at"`        // Giờ tạo.
	ExpiresAt       *time.Time `json:"expires_at"`        // Quá giờ này thì không gửi nữa.
	SentAt          *time.Time `json:"sent_at"`           // Lần đầu giao cho Agent Gateway.
	ReceivedAt      *time.Time `json:"received_at"`       // Server nhận tin đầu tiên của Agent về lệnh.
	StartedAt       *time.Time `json:"started_at"`        // Bắt đầu quét, theo đồng hồ của Máy.
	FinishedAt      *time.Time `json:"finished_at"`       // Quét xong hoặc dừng, theo đồng hồ của Máy.
	EndedAt         *time.Time `json:"ended_at"`          // Server ghi trạng thái kết thúc; null là chưa kết thúc.
	LastActivityAt  *time.Time `json:"last_activity_at"`  // Tin cuối của Agent, hoặc lần gửi cuối khi chưa có tin.
	ScanID          *string    `json:"scan_id"`           // Mã lần quét do Agent cấp.
	NumFiles        *uint64    `json:"num_files"`         // Số tệp đã quét; null là Agent không báo, khác 0.
	NumDetections   *uint64    `json:"num_detections"`    // Số phát hiện; null như trên.
	Reason          *string    `json:"reason"`            // Mã lý do khi Lỗi, Bị gián đoạn hoặc Không rõ kết quả.
	Detail          *string    `json:"detail"`            // Lời giải thích của Agent: chữ thường, Console không dựng thành HTML.
	CancelReason    *string    `json:"cancel_reason"`     // Vì sao bị huỷ.
	CancelledByName *string    `json:"cancelled_by_name"` // Người huỷ; null khi hệ thống tự huỷ.
	AlertID         *string    `json:"alert_id"`          // Cảnh báo dẫn tới lệnh, 64 ký tự hex.

	Restore *restoreTargetJSON `json:"restore"` // Tệp của lệnh khôi phục; null với lệnh quét.
}

// restoreTargetJSON là tệp mà một lệnh khôi phục đưa về chỗ cũ. Tên và đường dẫn do Agent gửi, chỉ hiện như chữ thường.
type restoreTargetJSON struct {
	ItemID   string  `json:"item_id"`   // Mục trong khu cách ly.
	FileName string  `json:"file_name"` // Tên tệp lúc tạo lệnh.
	Path     *string `json:"path"`      // Chỗ cũ; null khi không biết.
	SHA256   *string `json:"sha256"`    // Nội dung tệp, 64 ký tự hex thường.
}

// publicCommand chuyển một lệnh từ RPC sang JSON, dùng chung cho danh sách, chi tiết và huỷ.
func publicCommand(c *am.AgentCommand) commandJSON {
	// Hai trường này loại trừ nhau: kiểu quét chỉ có nghĩa với lệnh quét, tệp chỉ có ở lệnh khôi phục.
	var mode *string
	var restore *restoreTargetJSON
	if c.GetKind() != contract.CommandKindRestore {
		mode = optionalMachineText(c.GetScanMode())
	} else if target := c.GetRestore(); target != nil {
		restore = &restoreTargetJSON{
			ItemID: target.GetItemId(), FileName: target.GetFileName(),
			Path: optionalMachineText(target.GetPath()), SHA256: optionalMachineText(hex.EncodeToString(target.GetSha256())),
		}
	}
	return commandJSON{
		CommandID: c.GetCommandId(), BatchID: c.GetBatchId(), Kind: c.GetKind(), ScanMode: mode, Restore: restore, State: c.GetState(),
		AgentID: c.GetAgentId(), MachineID: c.GetMachineId(), Hostname: optionalMachineText(c.GetHostname()), GroupID: c.GetGroupId(),
		CreatedByName: c.GetCreatedByName(), CreatedAt: optionalTime(c.GetCreatedAt()), ExpiresAt: optionalTime(c.GetExpiresAt()),
		SentAt: optionalTime(c.GetSentAt()), ReceivedAt: optionalTime(c.GetReceivedAt()),
		StartedAt: optionalTime(c.GetStartedAt()), FinishedAt: optionalTime(c.GetFinishedAt()),
		EndedAt: optionalTime(c.GetEndedAt()), LastActivityAt: optionalTime(c.GetLastActivityAt()),
		ScanID: optionalMachineText(c.GetScanId()), NumFiles: c.NumFiles, NumDetections: c.NumDetections, // Con trỏ: vắng khác với 0.
		Reason: optionalMachineText(c.GetReason()), Detail: optionalMachineText(c.GetDetail()),
		CancelReason: optionalMachineText(c.GetCancelReason()), CancelledByName: optionalMachineText(c.GetCancelledByName()),
		AlertID: optionalMachineText(hex.EncodeToString(c.GetAlertId())),
	}
}

// listCommands trả một trang lệnh trong phạm vi nhóm của người xem, mới nhất trước. Tham số
// sai trả 400; lọc theo nhóm ngoài phạm vi trả 403. Tham số như createCommands.
func (g *gateway) listCommands(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	in, ok := commandListQuery(r)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in.Actor = adminActor(actor)
	out, err := g.commands.ListCommands(r.Context(), in)
	if err != nil {
		writeCommandError(w, session.GetRequestId(), err)
		return
	}
	page := adminPageJSON[commandJSON]{Items: make([]commandJSON, 0, len(out.GetItems())), NextCursor: cursorJSON(out.GetNextCursor())}
	for _, c := range out.GetItems() {
		page.Items = append(page.Items, publicCommand(c))
	}
	writeJSON(w, http.StatusOK, page)
}

// commandListQuery chuyển query của trình duyệt thành yêu cầu danh sách. Tên tham số trùng
// tên trường của ListCommandsRequest (LLD 9.3 mục 6.3), mọi tham số đều tuỳ chọn:
//
//   - machine_id, group_id, batch_id: UUID dạng 36 ký tự, khác toàn số 0.
//   - states: một hoặc nhiều trạng thái cách nhau bằng dấu phẩy, không lặp.
//   - created_by_name: đúng tên đăng nhập của người tạo.
//   - created_from, created_to: RFC3339, chính xác tới mili giây.
//   - alert_id: 64 ký tự hex thường.
//   - limit: 1 tới MaxAdminLimit; thiếu thì Agent Management dùng mặc định.
//   - cursor: mốc của trang trước, chuyển nguyên vẹn.
//
// Yêu cầu luôn hỏi đủ hai loại lệnh: để trống kinds thì Agent Management chỉ trả lệnh quét, vì nó tưởng đang nói với
// API Gateway bản cũ (LLD 9.4 mục 8.3). Trả false khi có tham số lạ, lặp, rỗng hoặc sai giá trị.
func commandListQuery(r *http.Request) (*am.ListCommandsRequest, bool) {
	query, ok := singleValues(r, "machine_id", "group_id", "states", "created_by_name", "created_from", "created_to",
		"batch_id", "alert_id", "limit", "cursor")
	if !ok {
		return nil, false
	}
	in := &am.ListCommandsRequest{Kinds: []string{contract.CommandKindScan, contract.CommandKindRestore}}
	for name := range query {
		value, ok := query.Get(name), true
		switch name {
		case "machine_id":
			in.MachineId, ok = value, queryUUID(value)
		case "group_id":
			in.GroupId, ok = value, queryUUID(value)
		case "batch_id":
			in.BatchId, ok = value, queryUUID(value)
		case "states":
			in.States, ok = enumList(value, knownCommandState)
		case "created_by_name":
			in.CreatedByName, ok = value, validText(value, auth.MaxUsernameLength)
		case "created_from":
			in.CreatedFrom, ok = queryTime(value)
		case "created_to":
			in.CreatedTo, ok = queryTime(value)
		case "alert_id":
			in.AlertId, ok = alertIDBytes(value)
		case "limit":
			n, err := strconv.ParseInt(value, 10, 32)
			in.Limit, ok = int32(n), err == nil && n >= 1 && n <= contract.MaxAdminLimit
		case "cursor":
			in.Cursor = value
		}
		if !ok {
			return nil, false
		}
	}
	return in, true
}

// knownCommandState trả nguyên name khi nó là một trong mười trạng thái, rỗng khi lạ; đúng
// dạng hàm mà enumList cần.
func knownCommandState(name string) string {
	if slices.Contains(contract.CommandStates(), name) {
		return name
	}
	return ""
}

// getCommand trả hồ sơ một lệnh. Mã sai khuôn trả 400; không có, đã xoá theo hạn hoặc ngoài
// phạm vi đều trả cùng một lỗi 404. Tham số như createCommands.
func (g *gateway) getCommand(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("command_id")
	if !queryUUID(id) || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.commands.GetCommand(r.Context(), &am.GetCommandRequest{Actor: adminActor(actor), CommandId: id})
	writeCommand(w, session.GetRequestId(), out.GetCommand(), err)
}

// writeCommand trả hồ sơ một lệnh, hoặc lỗi err của RPC. command nil mà không có lỗi là phản
// hồi sai hợp đồng, trả 503 thay vì một hồ sơ toàn giá trị rỗng.
func writeCommand(w http.ResponseWriter, id string, command *am.AgentCommand, err error) {
	switch {
	case err != nil:
		writeCommandError(w, id, err)
	case command == nil:
		writeAuthError(w, id, auth.Unavailable)
	default:
		writeJSON(w, http.StatusOK, publicCommand(command))
	}
}
