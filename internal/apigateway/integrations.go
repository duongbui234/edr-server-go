package apigateway

import (
	"context"
	"net/http"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	integrations "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// integrationRPCTimeout là hạn của các RPC đọc và lưu cấu hình tới Integration Service:
// chúng chỉ đụng PostgreSQL, nên quá hạn này là dịch vụ treo. RPC gửi bản thử có hạn
// riêng, siemTestRPCTimeout.
const integrationRPCTimeout = 5 * time.Second

// WithIntegrationService gắn client mTLS của Integration Service. Không gắn, hoặc gắn
// nil, thì các tuyến tích hợp trả 503.
func WithIntegrationService(client integrationv1.IntegrationServiceClient) Option {
	return func(g *gateway) { g.integrations = client }
}

// registerIntegrations nối tuyến tích hợp (06.22 mục 9.2) với hành động mà Identity &
// Access phải trả về cho đúng mẫu tuyến đó.
func (g *gateway) registerIntegrations() {
	g.protected(http.MethodGet, integrations.IntegrationsPath, integrations.IntegrationsRead, g.getIntegrations)
	// Cấu hình và bản thử chỉ Administrator làm được, kể cả lượt đọc: địa chỉ SIEM và tên chứng chỉ.
	g.protected(http.MethodGet, integrations.SIEMPath, integrations.IntegrationsWrite, g.getSIEMConfig)
	g.protected(http.MethodPut, integrations.SIEMPath, integrations.IntegrationsWrite, g.putSIEMConfig)
	g.protected(http.MethodPost, integrations.SIEMTestPath, integrations.IntegrationsWrite, g.testSIEM)
	// Gửi lại và huỷ: quyết định dữ liệu nào đi ra ngoài lần nữa, nên cũng chỉ Administrator.
	g.protected(http.MethodPost, integrations.SIEMResendsPath, integrations.IntegrationsWrite, g.startSIEMResend)
	g.protected(http.MethodPost, integrations.SIEMResendCancelPath, integrations.IntegrationsWrite, g.cancelSIEMResend)
}

// integrationsJSON là thân GET /api/v1/integrations. Mỗi loại kết nối một khoá.
type integrationsJSON struct {
	SIEM siemStatusJSON  `json:"siem"` // Tình trạng gửi cảnh báo tới SIEM.
	SMTP *smtpStatusJSON `json:"smtp"` // Tình trạng gửi email; null khi Integration Service bản cũ.
	// IocSources là tình trạng mọi nguồn IoC, theo tên; [] khi chưa khai nguồn nào.
	IocSources []iocSourceStatusJSON `json:"ioc_sources"`
}

// siemStatusJSON là SiemStatus ở REST. Trường giờ chưa có đi ra là null. Không có địa
// chỉ hay cấu hình nào, vì cả ba vai trò đọc được.
type siemStatusJSON struct {
	State           string          `json:"state"`             // Tên ở contract.StateName.
	LastSentAt      *string         `json:"last_sent_at"`      // Lần gần nhất ghi được lên kết nối.
	LastErrorCode   string          `json:"last_error_code"`   // Mã lỗi kết nối; rỗng khi chưa lỗi lần nào.
	LastErrorAt     *string         `json:"last_error_at"`     // Giờ của lỗi trên.
	DownSince       *string         `json:"down_since"`        // Việc gửi hỏng từ lúc nào; null khi đang ổn hoặc SIEM tắt.
	PendingMessages uint64          `json:"pending_messages"`  // Bản tin cảnh báo chưa gửi.
	OldestPendingAt *string         `json:"oldest_pending_at"` // Tuổi của phần chờ.
	UpdatedAt       *string         `json:"updated_at"`        // Số liệu trên cập nhật lúc nào; null khi chưa có luồng gửi.
	Stale           bool            `json:"stale"`             // Luồng gửi không còn ghi nhịp: số liệu trên đã cũ.
	Gaps            []siemGapJSON   `json:"gaps"`              // Khoảng chưa gửi; [] khi không có.
	Resend          *siemResendJSON `json:"resend"`            // Lần gửi lại gần nhất; null khi chưa có.
}

// siemGapJSON là một khoảng không được gửi.
type siemGapJSON struct {
	ID     string  `json:"id"`     // Để gửi lại đúng khoảng này.
	From   *string `json:"from"`   // Đầu khoảng.
	To     *string `json:"to"`     // null: SIEM còn đang tắt.
	Resent bool    `json:"resent"` // Đã gửi lại xong.
	Lost   bool    `json:"lost"`   // Bản ghi đã bị xoá theo hạn, không gửi lại được.
}

// siemResendJSON là một lần gửi lại bằng tay.
type siemResendJSON struct {
	ID        string  `json:"id"`         // Để huỷ.
	State     string  `json:"state"`      // running, done, cancelled hoặc failed.
	From      *string `json:"from"`       // Đầu khoảng gửi lại.
	To        *string `json:"to"`         // Cuối khoảng gửi lại.
	SentCount uint64  `json:"sent_count"` // Số dòng đã gửi.
	SentUntil *string `json:"sent_until"` // Đã gửi tới bản tin lúc nào.
	ErrorCode string  `json:"error_code"` // Vì sao huỷ hoặc hỏng; rỗng khi không có.
}

// getIntegrations trả tình trạng các kết nối ra ngoài. Tham số truy vấn nào cũng là
// 400; chưa gắn client, hoặc Integration Service không trả lời được, là 503.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) getIntegrations(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	if g.integrations == nil {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), integrationRPCTimeout)
	defer cancel()
	out, err := g.integrations.GetOverview(ctx, &integrationv1.GetOverviewRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(),
	})
	if err != nil {
		// Mọi lỗi của lượt đọc này đều là phía server: Gateway đã kiểm quyền ở trên.
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	siem := out.GetSiem()
	state := integrations.StateName(siem.GetState())
	if state == "" {
		// Phản hồi thiếu tình trạng, hoặc dịch vụ bản mới hơn có tình trạng Gateway chưa biết.
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	body := siemStatusJSON{
		State:           state,
		LastSentAt:      optionalEventTime(siem.GetLastSentAt()),
		LastErrorCode:   siem.GetLastErrorCode(),
		LastErrorAt:     optionalEventTime(siem.GetLastErrorAt()),
		DownSince:       optionalEventTime(siem.GetDownSince()),
		PendingMessages: siem.GetPendingMessages(),
		OldestPendingAt: optionalEventTime(siem.GetOldestPendingAt()),
		UpdatedAt:       optionalEventTime(siem.GetUpdatedAt()),
		Stale:           siem.GetStale(),
		Gaps:            make([]siemGapJSON, 0, len(siem.GetGaps())), // make thay vì nil để JSON là [] chứ không phải null.
	}
	for _, gap := range siem.GetGaps() {
		body.Gaps = append(body.Gaps, siemGapJSON{
			ID: gap.GetId(), From: optionalEventTime(gap.GetFrom()), To: optionalEventTime(gap.GetTo()),
			Resent: gap.GetResent(), Lost: gap.GetLost(),
		})
	}
	if resend := siem.GetResend(); resend != nil {
		body.Resend = &siemResendJSON{
			ID: resend.GetId(), State: resend.GetState(),
			From: optionalEventTime(resend.GetFrom()), To: optionalEventTime(resend.GetTo()),
			SentCount: resend.GetSentCount(), SentUntil: optionalEventTime(resend.GetSentUntil()),
			ErrorCode: resend.GetErrorCode(),
		}
	}
	smtp, ok := toSMTPStatusJSON(out.GetSmtp())
	if !ok { // Tình trạng Gateway chưa biết, như với SIEM ở trên.
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	sources, ok := toIocStatusJSON(out.GetIocSources())
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	writeJSON(w, http.StatusOK, integrationsJSON{SIEM: body, SMTP: smtp, IocSources: sources})
}

// optionalEventTime như eventTime, nhưng mốc vắng mặt đi ra là null thay vì năm 1970.
func optionalEventTime(ts *timestamppb.Timestamp) *string {
	if ts == nil {
		return nil
	}
	text := eventTime(ts)
	return &text
}
