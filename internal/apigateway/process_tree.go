package apigateway

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// processNodeJSON là một tiến trình của cây (LLD 9.9 mục 9). Trường không biết thì giờ là
// null và chữ là chuỗi rỗng.
type processNodeJSON struct {
	NodeID       string  `json:"node_id"`        // Chỉ có nghĩa trong phản hồi này.
	ParentNodeID string  `json:"parent_node_id"` // Rỗng ở nút trên cùng.
	ParentLink   string  `json:"parent_link"`    // none, exact, inferred, missing hoặc not_searched.
	PID          int64   `json:"pid"`            // Số hiệu tiến trình của Windows.
	StartedAt    *string `json:"started_at"`     // Giờ tạo tiến trình.
	EndedAt      *string `json:"ended_at"`       // Giờ kết thúc.
	Name         string  `json:"name"`           // Tên tệp chạy.
	Path         string  `json:"path"`           // Đường dẫn tệp chạy.
	CmdLine      string  `json:"cmd_line"`       // Dòng lệnh, cắt ở 2.048 ký tự.
	UserName     string  `json:"user_name"`      // Tài khoản chạy.
	EventID      string  `json:"event_id"`       // Sự kiện khởi chạy; rỗng khi không có.
	EventTime    *string `json:"event_time"`     // Giờ phát sinh của sự kiện khởi chạy.
	Blocked      bool    `json:"blocked"`        // Chặn ứng dụng không cho chạy: tiến trình chưa bao giờ chạy.
}

// getProcessTree kiểm event_id, event_time rồi xin ảnh chụp phạm vi chặn và gọi Event Search.
// Phạm vi nhóm lấy từ Check. Lỗi tham số trả 400; EVENT_NO_PROCESS trả 400 kèm mã của nó.
func (g *gateway) getProcessTree(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("event_id")
	query, err := url.ParseQuery(r.URL.RawQuery)
	at, timeErr := time.Parse(time.RFC3339Nano, query.Get("event_time"))
	if !events.ValidEventID(id) || err != nil || len(query) != 1 || len(query["event_time"]) != 1 ||
		timeErr != nil || at.Nanosecond()%int(time.Millisecond) != 0 { // Cột kho có độ phân giải mili giây.
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.processTree(r.Context(), &es.GetProcessTreeRequest{
		Actor: adminActor(actor), EventId: id, EventTime: timestamppb.New(at),
	})
	if err != nil {
		writeEventError(w, session.GetRequestId(), err)
		return
	}
	stamp := func(ts *timestamppb.Timestamp) *string {
		if ts == nil {
			return nil
		}
		value := eventTime(ts)
		return &value
	}
	nodes := make([]processNodeJSON, 0, len(out.GetNodes()))
	for _, node := range out.GetNodes() {
		link := strings.ToLower(strings.TrimPrefix(node.GetParentLink().String(), "PARENT_LINK_"))
		if node.GetParentLink() == es.ParentLink_PARENT_LINK_UNSPECIFIED {
			link = "none"
		}
		nodes = append(nodes, processNodeJSON{
			NodeID: node.GetNodeId(), ParentNodeID: node.GetParentNodeId(), ParentLink: link, PID: node.GetPid(),
			StartedAt: stamp(node.GetStartedAt()), EndedAt: stamp(node.GetEndedAt()),
			Name: node.GetName(), Path: node.GetPath(), CmdLine: node.GetCmdLine(), UserName: node.GetUserName(),
			EventID: node.GetEventId(), EventTime: stamp(node.GetEventTime()), Blocked: node.GetBlocked(),
		})
	}
	writeJSON(w, http.StatusOK, struct {
		FocusNodeID string            `json:"focus_node_id"` // Nút của sự kiện đang xem.
		Truncated   bool              `json:"truncated"`     // Còn tiến trình con chưa hiện.
		Complete    bool              `json:"complete"`      // false: hết giờ, còn tầng chưa tìm.
		Nodes       []processNodeJSON `json:"nodes"`         // Cha trước con.
	}{FocusNodeID: out.GetFocusNodeId(), Truncated: out.GetTruncated(), Complete: out.GetComplete(), Nodes: nodes})
}

// processTree xin ảnh chụp chặn mới rồi gọi Event Search, như readEvents.
func (g *gateway) processTree(ctx context.Context, req *es.GetProcessTreeRequest) (*es.GetProcessTreeResponse, error) {
	if g.events == nil {
		return nil, status.Error(codes.Unavailable, "chưa cấu hình đường đọc sự kiện")
	}
	holds, err := g.uplinkHolds(ctx)
	if err != nil {
		return nil, err
	}
	req.Holds = holds // Ảnh chụp chỉ sống trong yêu cầu này.
	return g.events.GetProcessTree(ctx, req)
}
