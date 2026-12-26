package eventsearch

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// treeAction là hành động kiểm toán của một lượt xem cây tiến trình (LLD 9.9 mục 10).
const treeAction = "events.process_tree"

// GetProcessTree dựng cây tiến trình quanh một sự kiện (LLD 9.9 mục 9). actor, holds như
// ReadEvents. Trả cây sau khi commit bằng chứng kiểm toán; hết giờ giữa chừng thì cây có
// complete = false. Lỗi: PermissionDenied, InvalidArgument (yêu cầu sai, EVENT_NO_PROCESS),
// NotFound (không có hoặc ngoài phạm vi), ResourceExhausted, DeadlineExceeded, Unavailable.
func (s *Server) GetProcessTree(ctx context.Context, req *es.GetProcessTreeRequest) (*es.GetProcessTreeResponse, error) {
	now := s.now().UTC().Truncate(time.Millisecond)
	start := time.Now() // Hạn dựng cây và hạn của ctx cùng theo đồng hồ thật.
	ctx, cancel := context.WithTimeout(ctx, contract.QueryTimeout)
	defer cancel()

	actor := req.GetActor()
	userID, ip, err := verifiedActor(actor)
	if err != nil {
		return nil, err
	}
	holds, err := eventread.NewHolds(req.GetHolds(), now)
	if err != nil {
		return nil, status.Error(codes.Unavailable, "không áp dụng được ảnh chụp phạm vi chặn")
	}
	scope, err := readScope(actor)
	if err != nil {
		return nil, err
	}
	at := req.GetEventTime()
	if !contract.ValidEventID(req.GetEventId()) || at == nil || at.CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, "ID hoặc giờ sự kiện không hợp lệ")
	}
	focus := eventread.Ref{EventID: req.GetEventId(), Time: at.AsTime().UTC().Truncate(time.Millisecond)} // Cột kho có độ phân giải mili giây.
	if err := s.take(userID); err != nil {
		return nil, err
	}
	defer s.release(userID)

	view, err := eventread.Open(s.store, holds, scope, now)
	if err != nil {
		return nil, status.Error(codes.Unavailable, "không áp dụng được ảnh chụp phạm vi chặn")
	}
	read := time.Now()
	tree, err := view.ProcessTree(ctx, eventread.TreeParams{Focus: focus, Cancel: start.Add(contract.ProcessTreeTimeLimit)})
	s.metrics.observe(queryTree, read)
	if err == nil && !tree.Complete {
		s.metrics.incomplete.WithLabelValues(queryTree).Inc()
	}
	var failure error
	reason := "" // Mã lỗi ghi vào bằng chứng khi lượt xem không trả được cây.
	switch {
	case errors.Is(err, eventread.ErrNotFound):
		failure, reason = status.Error(codes.NotFound, "không tìm thấy sự kiện"), auth.NotFound
	case errors.Is(err, eventread.ErrNoProcess):
		failure = rpcerr.New(codes.InvalidArgument, contract.Domain, contract.EventNoProcessReason, "sự kiện không gắn tiến trình nào")
		reason = contract.EventNoProcessReason
	case err != nil:
		return nil, searchFailed(ctx, err)
	}
	if err := s.auditTree(ctx, userID, ip, now, focus.EventID, tree, reason); err != nil {
		return nil, err
	}
	if failure != nil {
		return nil, failure
	}
	return treeResponse(tree), nil
}

// auditTree ghi người xem, sự kiện và số nút trước khi trả cây. reason khác rỗng là lượt
// xem không trả được cây. Ghi lỗi thì trả lỗi RPC và không nút nào được trả.
func (s *Server) auditTree(ctx context.Context, user uuid.UUID, ip netip.Addr, now time.Time, eventID string, tree eventread.ProcessTree, reason string) error {
	if s.audit == nil {
		return nil
	}
	outcome := "success"
	if reason != "" {
		outcome = "failure"
	}
	details, err := json.Marshal(struct {
		Rows     int  `json:"rows"`     // Số nút trả về.
		Complete bool `json:"complete"` // false: hết giờ trước khi dựng xong.
	}{Rows: len(tree.Nodes), Complete: tree.Complete})
	if err == nil {
		err = s.audit.Record(ctx, s.db, audit.Event{
			OccurredAt: now, EventType: "event_read", ActorType: "user", ActorID: user.String(), ActorIP: ip,
			Action: treeAction, ObjectType: "event", ObjectID: eventID,
			Outcome: outcome, ReasonCode: reason, RequestID: requestID(ctx),
			Details: details, // Chỉ số nút, không có dữ liệu sự kiện.
		})
	}
	return auditFailure(ctx, err)
}

// parentLinks đổi loại liên kết của eventread sang giá trị của hợp đồng.
var parentLinks = map[eventread.ParentLink]es.ParentLink{
	eventread.NoParent:        es.ParentLink_PARENT_LINK_UNSPECIFIED,
	eventread.LinkExact:       es.ParentLink_PARENT_LINK_EXACT,
	eventread.LinkInferred:    es.ParentLink_PARENT_LINK_INFERRED,
	eventread.LinkMissing:     es.ParentLink_PARENT_LINK_MISSING,
	eventread.LinkNotSearched: es.ParentLink_PARENT_LINK_NOT_SEARCHED,
}

// treeResponse đổi cây thành phản hồi RPC. Giờ rỗng của Go thành trường vắng, không thành
// năm 1.
func treeResponse(tree eventread.ProcessTree) *es.GetProcessTreeResponse {
	stamp := func(t time.Time) *timestamppb.Timestamp {
		if t.IsZero() {
			return nil
		}
		return timestamppb.New(t)
	}
	out := &es.GetProcessTreeResponse{FocusNodeId: tree.Focus, Truncated: tree.Truncated, Complete: tree.Complete}
	for _, node := range tree.Nodes {
		out.Nodes = append(out.Nodes, &es.ProcessNode{
			NodeId: node.ID, ParentNodeId: node.ParentID, ParentLink: parentLinks[node.Link], Pid: node.PID,
			StartedAt: stamp(node.StartedAt), EndedAt: stamp(node.EndedAt), // Vắng khi không biết.
			Name: node.Name, Path: node.Path, CmdLine: node.CmdLine, UserName: node.User,
			EventId: node.EventID, EventTime: stamp(node.EventTime), // Để Console mở chi tiết sự kiện khởi chạy.
			Blocked: node.Blocked, // Console ghi "đã bị chặn, không chạy".
		})
	}
	return out
}
