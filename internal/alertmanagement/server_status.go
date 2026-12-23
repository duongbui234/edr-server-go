package alertmanagement

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// SetAlertStatus đổi trạng thái 1 tới 100 cảnh báo trong phạm vi của actor, hoặc
// không đổi cái nào (06.19 mục 5.2). Kiểm lại vai trò ở đây dù Identity & Access
// đã kiểm, để lỗi ở Gateway không thành quyền ghi cho Read-only. Trả các mã lỗi
// ghi ở proto.
func (s *Server) SetAlertStatus(ctx context.Context, req *alertsv1.SetAlertStatusRequest) (*alertsv1.SetAlertStatusResponse, error) {
	who, err := newViewer(req.GetActor())
	if err != nil {
		return nil, err
	}
	if role := req.GetActor().GetRole(); role != auth.RoleAdministrator && role != auth.RoleSOCAnalyst {
		// Không ghi được kiểm toán thì vẫn từ chối; Recorder đã ghi log và số đo.
		_ = s.store.RecordDenied(ctx, who.id, who.ip, requestID(ctx), "forbidden", nil)
		return nil, status.Error(codes.PermissionDenied, "vai trò này không được đổi trạng thái cảnh báo")
	}
	change, err := statusChange(req)
	if err != nil {
		return nil, err
	}
	change.By, change.IP, change.Request = who.id, who.ip, requestID(ctx)

	alerts, problems, err := s.store.SetStatus(ctx, who.scope, change)
	if errors.Is(err, audit.ErrWrite) {
		return nil, status.Error(codes.Unavailable, "chưa ghi được kiểm toán") // Recorder đã ghi log và số đo.
	}
	if err != nil {
		s.log.ErrorContext(ctx, "không đổi được trạng thái cảnh báo", "err", err)
		return nil, status.Error(codes.Unavailable, "chưa đổi được trạng thái cảnh báo")
	}
	out := &alertsv1.SetAlertStatusResponse{}
	for _, a := range alerts {
		out.Alerts = append(out.Alerts, alertMessage(a))
	}
	for _, p := range problems {
		out.Problems = append(out.Problems, &alertsv1.AlertProblem{AlertId: p.ID.String(), Reason: p.Reason})
	}
	return out, nil
}

// statusChange kiểm khuôn của yêu cầu trước khi mở giao dịch. Chưa điền người
// đổi: bên gọi điền By, IP và Request.
//
// Trả INVALID_ARGUMENT khi danh sách rỗng, quá trần, có ID sai khuôn hoặc trùng,
// trạng thái đích không hợp lệ (kể cả Mới), lý do sai khuôn hoặc actor thiếu tên
// đăng nhập; kèm reason ALERT_REASON_REQUIRED khi Cảnh báo sai mà lý do rỗng.
func statusChange(req *alertsv1.SetAlertStatusRequest) (StatusChange, error) {
	invalid := func(msg string) (StatusChange, error) {
		return StatusChange{}, status.Error(codes.InvalidArgument, msg)
	}
	change := StatusChange{To: contract.StatusName(req.GetStatus()), ByName: req.GetActor().GetUsername()}
	if change.ByName == "" {
		return invalid("thiếu tên đăng nhập của người đổi")
	}
	if change.To == "" || change.To == contract.StatusNew {
		return invalid("trạng thái mới không hợp lệ")
	}
	if n := len(req.GetAlerts()); n == 0 || n > contract.MaxStatusBatch {
		return invalid(fmt.Sprintf("số cảnh báo phải từ 1 tới %d", contract.MaxStatusBatch))
	}
	seen := map[alertcontract.AlertID]bool{}
	for _, alert := range req.GetAlerts() {
		id, err := parseAlertID(alert.GetAlertId())
		if err != nil {
			return StatusChange{}, err
		}
		if seen[id] {
			return invalid("một cảnh báo xuất hiện hai lần")
		}
		seen[id] = true
		change.Targets = append(change.Targets, StatusTarget{ID: id, Seq: alert.GetStatusSeq()})
	}
	// Lý do là một dòng: ký tự điều khiển (xuống dòng, tab, NUL) và hai dấu ngắt
	// dòng của Unicode bị từ chối, để lịch sử và tệp xuất không bị chèn dòng giả.
	change.Reason = strings.TrimSpace(req.GetReason())
	if utf8.RuneCountInString(change.Reason) > contract.MaxReason ||
		strings.ContainsFunc(change.Reason, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }) {
		return invalid(fmt.Sprintf("lý do phải là một dòng tối đa %d ký tự", contract.MaxReason))
	}
	if change.To == contract.StatusFalsePositive && change.Reason == "" {
		return StatusChange{}, rpcerr.New(codes.InvalidArgument, contract.Domain, contract.ReasonRequiredReason, "cảnh báo sai phải có lý do")
	}
	return change, nil
}

// historyMessages đổi lịch sử trạng thái của kho sang message của hợp đồng, giữ
// nguyên thứ tự mới nhất trước.
func historyMessages(history []StatusEntry) []*alertsv1.AlertStatusChange {
	var out []*alertsv1.AlertStatusChange
	for _, h := range history {
		out = append(out, &alertsv1.AlertStatusChange{
			From:      contract.ParseStatus(h.From),
			To:        contract.ParseStatus(h.To),
			Reason:    h.Reason,
			ChangedBy: h.ChangedBy,
			ChangedAt: timestamppb.New(h.ChangedAt),
		})
	}
	return out
}
