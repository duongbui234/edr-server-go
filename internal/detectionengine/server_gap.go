package detectionengine

// Các RPC xử lý khoảng trống phát hiện (06.16 mục 7, 10): ResolveGap và StartRescan.
// ListScans nằm ở server_preview.go vì dùng chung với lượt chạy thử. Như các RPC ghi
// khác, lần ghi được thì kiểm toán nằm cùng giao dịch ở gói ledger, còn lần bị từ chối
// được ghi ở đây.

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// ResolveGap ghi quyết định quét bù hay bỏ qua một khoảng trống đang chờ. Trả các mã
// lỗi ghi ở proto.
func (s *server) ResolveGap(ctx context.Context, req *dev1.ResolveGapRequest) (*dev1.ResolveGapResponse, error) {
	id, parseErr := uuid.Parse(req.GetScanId())
	decision := ledger.GapDecision{
		Gap:  id,                               // Khoảng trống cần quyết.
		Scan: req.GetScan(),                    // Quét bù hay bỏ qua.
		Note: strings.TrimSpace(req.GetNote()), // Lý do người quyết gõ.
		From: req.GetFrom().AsTime(),           // Đầu đoạn người quyết đang thấy.
		To:   req.GetTo().AsTime(),             // Cuối đoạn người quyết đang thấy.
	}
	// Chưa đọc khoảng trống nên dòng "forbidden" và lỗi đầu vào để trống ô đối tượng.
	by, err := s.writer(ctx, req.GetActor(), decision.Action(), uuid.Nil)
	if err != nil {
		return nil, err
	}
	if parseErr != nil {
		return nil, status.Error(codes.InvalidArgument, "ID khoảng trống không hợp lệ")
	}
	// CheckValid từ chối cả giờ để trống, giờ mà AsTime sẽ lặng lẽ đổi thành năm 1970.
	if req.GetFrom().CheckValid() != nil || req.GetTo().CheckValid() != nil {
		s.refused(ctx, by, decision.Action(), uuid.Nil, "range_missing")
		return nil, status.Error(codes.InvalidArgument, "thiếu đoạn người quyết đang thấy")
	}
	if !decision.Scan && decision.Note == "" {
		s.refused(ctx, by, decision.Action(), uuid.Nil, "note_required")
		return nil, rpcerr.New(codes.InvalidArgument, contract.Domain, contract.GapNoteRequiredReason, "bỏ qua khoảng trống phải ghi lý do")
	}
	// Ký tự NUL không lưu được vào cột text của PostgreSQL.
	if utf8.RuneCountInString(decision.Note) > contract.MaxGapNote || strings.ContainsRune(decision.Note, 0) {
		s.refused(ctx, by, decision.Action(), uuid.Nil, "note_invalid")
		return nil, status.Errorf(codes.InvalidArgument, "lý do dài quá %d ký tự hoặc có ký tự không dùng được", contract.MaxGapNote)
	}
	rule, gap, err := s.book.ResolveGap(ctx, s.audit, by, decision)
	if err != nil {
		return nil, s.writeFailure(ctx, by, decision.Action(), rule, err)
	}
	return &dev1.ResolveGapResponse{Scan: scanMessage(gap)}, nil
}

// StartRescan tạo một việc quét lại đoạn người dùng chọn. Trả các mã lỗi ghi ở proto.
func (s *server) StartRescan(ctx context.Context, req *dev1.StartRescanRequest) (*dev1.StartRescanResponse, error) {
	id, parseErr := uuid.Parse(req.GetRuleId()) // ID sai khuôn thì uuid.Nil: kiểm toán để trống ô đối tượng.
	by, err := s.writer(ctx, req.GetActor(), ledger.ActionRescan, id)
	if err != nil {
		return nil, err
	}
	if parseErr != nil {
		return nil, status.Error(codes.InvalidArgument, "ID luật không hợp lệ")
	}
	// CheckValid từ chối cả giờ để trống, giờ mà AsTime sẽ lặng lẽ đổi thành năm 1970.
	if req.GetFrom().CheckValid() != nil || req.GetTo().CheckValid() != nil {
		s.refused(ctx, by, ledger.ActionRescan, id, "range_invalid")
		return nil, rpcerr.New(codes.InvalidArgument, contract.Domain, contract.RescanRangeInvalidReason, "thiếu đầu hoặc cuối đoạn quét lại")
	}
	scan, err := s.book.StartRescan(ctx, s.audit, by, ledger.RescanRequest{
		Rule: id,                     // Luật cần quét lại.
		From: req.GetFrom().AsTime(), // Đầu đoạn, theo giờ ghi kho.
		To:   req.GetTo().AsTime(),   // Cuối đoạn, không tính chính nó.
	}, s.safeHorizon)
	if err != nil {
		return nil, s.writeFailure(ctx, by, ledger.ActionRescan, id, err)
	}
	return &dev1.StartRescanResponse{Scan: scanMessage(scan)}, nil
}
