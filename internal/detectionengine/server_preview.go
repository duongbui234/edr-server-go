package detectionengine

// Các RPC của chạy thử trên dữ liệu cũ (06.16 mục 3.2, 10): StartPreview, ListScans,
// ListMatches và CancelPreview. Như các RPC ghi khác, lần ghi được thì kiểm toán nằm cùng giao dịch ở
// gói ledger, còn lần bị từ chối được ghi ở đây.

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// StartPreview tạo một lượt chạy thử trên dữ liệu cũ. Trả các mã lỗi ghi ở proto.
func (s *server) StartPreview(ctx context.Context, req *dev1.StartPreviewRequest) (*dev1.StartPreviewResponse, error) {
	id, parseErr := uuid.Parse(req.GetRuleId()) // ID sai khuôn thì uuid.Nil: kiểm toán để trống ô đối tượng.
	by, err := s.writer(ctx, req.GetActor(), ledger.ActionPreview, id)
	if err != nil {
		return nil, err
	}
	if parseErr != nil {
		return nil, status.Error(codes.InvalidArgument, "ID luật không hợp lệ")
	}
	if days := req.GetDays(); days < 1 || days > contract.MaxPreviewDays {
		s.refused(ctx, by, ledger.ActionPreview, id, "days_invalid")
		return nil, status.Error(codes.InvalidArgument, fmt.Sprintf("chỉ chạy thử được trên 1 đến %d ngày", contract.MaxPreviewDays))
	}
	scan, err := s.book.StartPreview(ctx, s.audit, by, ledger.PreviewRequest{
		Rule:    id,                                            // Luật cần thử.
		Version: req.GetVersion(),                              // 0: phiên bản đang chạy.
		Range:   time.Duration(req.GetDays()) * 24 * time.Hour, // Lùi từ mốc an toàn của kho.
	}, runnable, s.safeHorizon)
	if err != nil {
		return nil, s.writeFailure(ctx, by, ledger.ActionPreview, id, err)
	}
	return &dev1.StartPreviewResponse{ScanId: scan.String()}, nil
}

// ListScans trả khoảng trống phát hiện và lượt chạy thử. Trả các mã lỗi ghi ở proto.
func (s *server) ListScans(ctx context.Context, req *dev1.ListScansRequest) (*dev1.ListScansResponse, error) {
	viewer, err := viewerScope(req.GetActor())
	if err != nil {
		return nil, err
	}
	var rule uuid.NullUUID // Không hợp lệ (NULL) là mọi luật.
	if req.GetRuleId() != "" {
		id, err := uuid.Parse(req.GetRuleId())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "ID luật không hợp lệ")
		}
		// Valid: bằng chứng kiểm toán trỏ tới luật này.
		rule = uuid.NullUUID{UUID: id, Valid: true}
	}
	scans, truncated, err := s.book.Scans(ctx, rule, viewer)
	if err != nil {
		return nil, s.readFailure(ctx, err)
	}
	out := &dev1.ListScansResponse{Truncated: truncated}
	for _, scan := range scans {
		out.Scans = append(out.Scans, scanMessage(scan))
	}
	return out, nil
}

// CancelPreview huỷ một lượt chạy thử đang chạy. Trả các mã lỗi ghi ở proto.
func (s *server) CancelPreview(ctx context.Context, req *dev1.CancelPreviewRequest) (*dev1.CancelPreviewResponse, error) {
	id, parseErr := uuid.Parse(req.GetScanId())
	// Chưa biết luật của lượt thử nên dòng "forbidden" để trống ô đối tượng.
	by, err := s.writer(ctx, req.GetActor(), ledger.ActionPreviewCancel, uuid.Nil)
	if err != nil {
		return nil, err
	}
	if parseErr != nil {
		return nil, status.Error(codes.InvalidArgument, "ID lượt chạy thử không hợp lệ")
	}
	rule, err := s.book.CancelPreview(ctx, s.audit, by, id)
	if err != nil {
		return nil, s.writeFailure(ctx, by, ledger.ActionPreviewCancel, rule, err)
	}
	return &dev1.CancelPreviewResponse{}, nil
}

const (
	defaultMatches = 50  // Số dòng ListMatches trả khi limit bằng 0.
	maxMatches     = 200 // Số dòng nhiều nhất một lần hỏi (06.16 mục 10).
)

// ListMatches trả kết quả khớp của một lượt chạy thử, chỉ gồm sự kiện thuộc phạm vi
// nhóm của người gọi. Trả các mã lỗi ghi ở proto.
func (s *server) ListMatches(ctx context.Context, req *dev1.ListMatchesRequest) (*dev1.ListMatchesResponse, error) {
	viewer, err := viewerScope(req.GetActor())
	if err != nil {
		return nil, err
	}
	by, ok := req.GetBy().(*dev1.ListMatchesRequest_ScanId)
	switch {
	case req.GetBy() == nil:
		return nil, status.Error(codes.InvalidArgument, "thiếu cách lọc kết quả")
	case !ok:
		return nil, status.Error(codes.Unimplemented, "bản này mới xem được kết quả của một lượt chạy thử")
	case req.GetCursor() != "":
		return nil, status.Error(codes.InvalidArgument, "chưa phân trang được")
	case req.GetLimit() > maxMatches:
		return nil, status.Error(codes.InvalidArgument, "limit quá lớn")
	}
	id, err := uuid.Parse(by.ScanId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "ID lượt chạy thử không hợp lệ")
	}
	limit := int(req.GetLimit())
	if limit == 0 {
		limit = defaultMatches
	}
	matches, err := s.book.PreviewMatches(ctx, id, viewer, limit)
	if errors.Is(err, ledger.ErrScanNotFound) {
		return nil, rpcerr.New(codes.NotFound, contract.Domain, contract.ScanNotFoundReason, "không tìm thấy lượt chạy thử")
	}
	if err != nil {
		return nil, s.readFailure(ctx, err)
	}
	out := &dev1.ListMatchesResponse{}
	for _, m := range matches {
		out.Matches = append(out.Matches, &dev1.Match{
			RuleId:      m.Rule.String(),                // Luật đã khớp.
			RuleVersion: m.Version,                      // Phiên bản lúc khớp.
			EventId:     hex.EncodeToString(m.Event[:]), // 64 ký tự hex, như Event Search.
			AgentId:     m.Agent.String(),               // Bản cài gửi sự kiện.
			Entity:      m.Entity,                       // Thực thể dùng để gộp.
			EventTime:   timestamppb.New(m.EventTime),   // Giờ phát sinh.
			MatchedAt:   timestamppb.New(m.MatchedAt),   // Giờ luật khớp.
		}) // alert_id để rỗng: chạy thử không có cảnh báo.
	}
	return out, nil
}

// viewerScope kiểm actor như checkActor và trả phạm vi nhóm được xem. Trả
// PERMISSION_DENIED thêm khi vừa có toàn bộ nhóm vừa có danh sách nhóm, hoặc một ID
// nhóm sai: bỏ qua ID sai thì kết quả thiếu mà người dùng không biết.
func viewerScope(actor *am.AdminActor) (eventread.Scope, error) {
	if err := checkActor(actor); err != nil {
		return eventread.Scope{}, err
	}
	denied := status.Error(codes.PermissionDenied, "phạm vi nhóm không hợp lệ")
	if actor.GetAllGroups() && len(actor.GetGroupIds()) > 0 {
		return eventread.Scope{}, denied
	}
	scope := eventread.Scope{All: actor.GetAllGroups()}
	for _, value := range actor.GetGroupIds() {
		group, err := uuid.Parse(value)
		if err != nil || group == uuid.Nil {
			return eventread.Scope{}, denied
		}
		scope.Groups = append(scope.Groups, group)
	}
	return scope, nil
}

// scanMessage đổi một việc quét sang khuôn gRPC.
func scanMessage(s ledger.Scan) *dev1.Scan {
	out := &dev1.Scan{
		ScanId:      s.ID.String(),           // task_id.
		RuleId:      s.Rule.String(),         // Luật sở hữu.
		Kind:        s.Kind,                  // gap hoặc preview.
		Reason:      s.Reason,                // Lý do của khoảng trống.
		State:       s.State,                 // Đang chạy, xong, đã bỏ…
		From:        timestamppb.New(s.From), // Đầu phần chưa quét.
		To:          timestamppb.New(s.To),   // Cuối khoảng.
		Matches:     s.Matches,               // Số kết quả đã ghi.
		Partial:     s.Partial,               // Lượt thử chưa đủ.
		LastError:   s.LastError,             // Mã lỗi, không có nội dung sự kiện.
		Alerts:      s.Alerts,                // Số cảnh báo dự kiến.
		RuleVersion: s.Version,               // Phiên bản được thử.
		AlertOnly:   s.AlertOnly,             // Khoảng trống chờ luật Bật cảnh báo mới được quét.
		Scoped:      s.Scoped,                // Số đếm chỉ tính các nhóm người xem được thấy.

		CountsHidden: s.CountsHidden, // Không còn tính được số theo nhóm.
	}
	if !s.RangeFrom.IsZero() {
		out.RangeFrom = timestamppb.New(s.RangeFrom)
	}
	return out
}
