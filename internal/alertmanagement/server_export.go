package alertmanagement

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// ExportAlerts dựng tệp CEF hoặc STIX 2.1 của 1 tới 100 cảnh báo trong phạm vi của
// actor (06.19 mục 7). Kiểm lại vai trò ở đây dù Identity & Access đã kiểm. Mọi lần
// trả lời có nội dung, và mọi lần từ chối vì quyền, phạm vi hay cỡ tệp, đều để lại
// một dòng kiểm toán; không ghi được thì không trả tệp. Trả các mã lỗi ghi ở proto.
func (s *Server) ExportAlerts(ctx context.Context, req *alertsv1.ExportAlertsRequest) (*alertsv1.ExportAlertsResponse, error) {
	who, err := newViewer(req.GetActor())
	if err != nil {
		return nil, err
	}
	ids, details, invalid := exportRequest(req)
	request := requestID(ctx)
	if role := req.GetActor().GetRole(); role != auth.RoleAdministrator && role != auth.RoleSOCAnalyst {
		// Không ghi được kiểm toán thì vẫn từ chối; Recorder đã ghi log và số đo.
		_ = s.store.RecordExport(ctx, who.id, who.ip, request, "forbidden", details)
		return nil, status.Error(codes.PermissionDenied, "vai trò này không được xuất cảnh báo")
	}
	if invalid != nil {
		return nil, invalid
	}
	// refuse ghi dòng kiểm toán của lần từ chối rồi mới trả lời.
	refuse := func(code string, answer error) (*alertsv1.ExportAlertsResponse, error) {
		if err := s.store.RecordExport(ctx, who.id, who.ip, request, code, details); err != nil {
			return nil, status.Error(codes.Unavailable, "chưa ghi được kiểm toán") // Recorder đã ghi log và số đo.
		}
		return nil, answer
	}

	records, err := s.store.Export(ctx, who.scope, ids)
	if errors.Is(err, ErrAlertNotFound) {
		return refuse(contract.NotFoundReason,
			rpcerr.New(codes.NotFound, contract.Domain, contract.NotFoundReason, "có cảnh báo không tìm thấy"))
	}
	if err != nil {
		return nil, s.readFailure(ctx, err)
	}

	out := &alertsv1.ExportAlertsResponse{}
	if req.GetFormat() == alertsv1.ExportFormat_EXPORT_FORMAT_CEF {
		out.Content, out.ContentType = buildCEF(records), contract.CEFContentType
	} else {
		out.Content, err = buildSTIX(records)
		if err != nil {
			s.log.ErrorContext(ctx, "không dựng được tệp STIX", "err", err)
			return nil, status.Error(codes.Internal, "không dựng được tệp xuất")
		}
		out.ContentType = contract.STIXContentType
	}
	if len(out.Content) > contract.MaxExportBytes {
		return refuse(contract.ExportTooLargeReason,
			rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ExportTooLargeReason, "tệp xuất quá 8 MiB, chọn ít cảnh báo hơn"))
	}
	// Ghi kiểm toán trước khi trả: tệp đã tới tay người dùng thì không lấy lại được.
	if err := s.store.RecordExport(ctx, who.id, who.ip, request, "", details); err != nil {
		return nil, status.Error(codes.Unavailable, "chưa ghi được kiểm toán")
	}
	return out, nil
}

// exportRequest kiểm khuôn của yêu cầu xuất trước khi đọc kho.
//
// Trả các ID, bằng chứng cho dòng kiểm toán, hoặc INVALID_ARGUMENT khi danh sách
// rỗng, quá trần, có ID sai khuôn hay trùng, hoặc khuôn tệp không hợp lệ. Khi lỗi
// thì bằng chứng là nil: không ghi dữ liệu chưa kiểm vào kiểm toán.
func exportRequest(req *alertsv1.ExportAlertsRequest) ([]alertcontract.AlertID, *exportDetails, error) {
	invalid := func(msg string) ([]alertcontract.AlertID, *exportDetails, error) {
		return nil, nil, status.Error(codes.InvalidArgument, msg)
	}
	details := &exportDetails{Count: len(req.GetAlertIds()), AlertIDs: req.GetAlertIds()}
	switch req.GetFormat() {
	case alertsv1.ExportFormat_EXPORT_FORMAT_CEF:
		details.Format = contract.CEFFormat
	case alertsv1.ExportFormat_EXPORT_FORMAT_STIX:
		details.Format = contract.STIXFormat
	default:
		return invalid("khuôn tệp không hợp lệ")
	}
	if details.Count == 0 || details.Count > contract.MaxExportBatch {
		return invalid(fmt.Sprintf("số cảnh báo phải từ 1 tới %d", contract.MaxExportBatch))
	}
	ids := make([]alertcontract.AlertID, 0, details.Count)
	seen := map[alertcontract.AlertID]bool{}
	for _, text := range req.GetAlertIds() {
		id, err := parseAlertID(text)
		if err != nil {
			return nil, nil, err
		}
		if seen[id] {
			return invalid("một cảnh báo xuất hiện hai lần")
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, details, nil
}
