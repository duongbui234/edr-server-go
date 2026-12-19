package agentgateway

import (
	"context"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// negotiateUninstallSecret lấy dữ liệu của ref đã xác thực, sau khi đọc
// được mốc nhận. Trả metadata, offer nếu hợp lệ, hoặc lý do đóng khi AM
// xác nhận phiên đã hết hiệu lực. Lỗi tạm báo DEFERRED.
func (s *sessionServer) negotiateUninstallSecret(ctx context.Context, ref *am.SessionRef) (*uplink.UninstallSecretSession, *uplink.UninstallSecretOffer, uplink.CloseReason) {
	callCtx, cancel := context.WithTimeout(ctx, s.openTimeout)
	defer cancel()
	resp, err := s.am.GetUninstallSecret(callCtx, &am.GetUninstallSecretRequest{
		GatewayInstanceId: s.instanceID,
		Session:           ref,
	})
	keep := uplink.CloseReason_CLOSE_REASON_UNSPECIFIED
	if reason := secretSessionCloseReason(err); reason != keep {
		return nil, nil, reason
	}
	if err == nil {
		meta := resp.GetSession()
		value := resp.GetSecret()
		if meta.GetSecretVersion() > 0 {
			switch meta.GetState() {
			case uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING:
				if len(value) == uplinkcontract.UninstallSecretBytes {
					return meta, &uplink.UninstallSecretOffer{SecretVersion: meta.GetSecretVersion(), Secret: value}, keep
				}
			case uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_LOST:
				if len(value) == 0 {
					return meta, nil, keep
				}
			}
		}
		clear(value)
	}
	return &uplink.UninstallSecretSession{State: uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_DEFERRED}, nil, keep
}

// forwardUninstallReport dùng ref từ stream để chuyển report đã qua kiểm
// khuôn dạng. Kết quả tạm sẽ được Agent đối chiếu ở lần mở sau; trả lý do
// đóng khi có bằng chứng phiên đã hết hiệu lực.
func (s *sessionServer) forwardUninstallReport(ctx context.Context, ref *am.SessionRef, report *uplink.UninstallSecretReport) uplink.CloseReason {
	callCtx, cancel := context.WithTimeout(ctx, s.openTimeout)
	defer cancel()
	_, err := s.am.ReportUninstallSecret(callCtx, &am.ReportUninstallSecretRequest{
		GatewayInstanceId: s.instanceID,
		Session:           ref,
		Report:            report,
	})
	return secretSessionCloseReason(err)
}

// secretSessionCloseReason đọc bằng chứng lỗi từ AM đã xác thực. Lỗi quyền
// không có lý do đã đăng ký, lỗi mạng hay version cũ đều giữ stream.
func secretSessionCloseReason(err error) uplink.CloseReason {
	if status.Code(err) == codes.PermissionDenied {
		for _, detail := range status.Convert(err).Details() {
			info, ok := detail.(*errdetails.ErrorInfo)
			if !ok || info.GetDomain() != agentmanagementcontract.Domain {
				continue
			}
			switch info.GetReason() {
			case "CERT_REVOKED":
				return uplink.CloseReason_CLOSE_REASON_CERT_REVOKED
			case "UNENROLLED":
				return uplink.CloseReason_CLOSE_REASON_UNENROLLED
			case "REPLACED":
				return uplink.CloseReason_CLOSE_REASON_REPLACED
			case "SESSION_CLOSED":
				return uplink.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE
			}
		}
	}
	return uplink.CloseReason_CLOSE_REASON_UNSPECIFIED
}
