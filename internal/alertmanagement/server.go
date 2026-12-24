package alertmanagement

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Server là cổng gRPC của Alert Management (06.19 mục 9.1): kiểm người gọi và
// tham số, gọi Store, đổi lỗi sang mã gRPC. Không có SQL ở đây.
type Server struct {
	alertsv1.UnimplementedAlertManagementServiceServer
	store *Store       // Nơi đọc kho.
	log   *slog.Logger // Ghi chi tiết lỗi kho, vì phản hồi gRPC chỉ mang câu chung.
}

// NewServer dựng cổng gRPC trên store, ghi lỗi vào log của tiến trình.
func NewServer(store *Store, log *slog.Logger) *Server {
	return &Server{store: store, log: log}
}

// ListAlerts trả một trang cảnh báo trong phạm vi của actor, khớp bộ lọc, mới
// nhận trước. Trường lọc vắng mặt nghĩa là không lọc. Trả các mã lỗi ghi ở proto.
func (s *Server) ListAlerts(ctx context.Context, req *alertsv1.ListAlertsRequest) (*alertsv1.ListAlertsResponse, error) {
	who, err := newViewer(req.GetActor())
	if err != nil {
		return nil, err
	}
	// Bộ lọc kiểm lại ở mọi trang: mốc trang không mang theo bộ lọc hay phạm vi.
	filter, err := newFilter(req.GetFilter())
	if err != nil {
		return nil, err
	}
	limit := req.GetLimit()
	if limit == 0 {
		limit = contract.DefaultPage
	}
	if limit > contract.MaxPage {
		return nil, rpcerr.New(codes.InvalidArgument, contract.Domain, contract.PageLimitReason, "vượt giới hạn trang")
	}
	after, err := decodeCursor(req.GetCursor())
	if err != nil {
		return nil, err
	}
	alerts, next, err := s.store.List(ctx, who.scope, filter, after, int(limit))
	if err != nil {
		return nil, s.readFailure(ctx, err)
	}
	out := &alertsv1.ListAlertsResponse{}
	for _, a := range alerts {
		out.Alerts = append(out.Alerts, alertMessage(a))
	}
	if next != (Cursor{}) {
		if out.NextCursor, err = encodeCursor(next); err != nil {
			return nil, status.Error(codes.Internal, "không dựng được mốc trang sau")
		}
	}
	return out, nil
}

// GetAlert trả hồ sơ một cảnh báo trong phạm vi của actor. Không thấy thì ghi một
// dòng kiểm toán rồi mới trả NOT_FOUND. Trả các mã lỗi ghi ở proto.
func (s *Server) GetAlert(ctx context.Context, req *alertsv1.GetAlertRequest) (*alertsv1.GetAlertResponse, error) {
	who, err := newViewer(req.GetActor())
	if err != nil {
		return nil, err
	}
	id, err := parseAlertID(req.GetAlertId())
	if err != nil {
		return nil, err
	}
	d, err := s.store.Get(ctx, who.scope, id)
	if errors.Is(err, ErrAlertNotFound) {
		if err := s.store.RecordMissing(ctx, who.id, who.ip, requestID(ctx), id); err != nil {
			return nil, status.Error(codes.Unavailable, "chưa ghi được kiểm toán") // Recorder đã ghi log và số đo.
		}
		return nil, rpcerr.New(codes.NotFound, contract.Domain, contract.NotFoundReason, "không tìm thấy cảnh báo")
	}
	if err != nil {
		return nil, s.readFailure(ctx, err)
	}

	out := &alertsv1.GetAlertResponse{
		Alert:              alertMessage(d.Alert),      // Cùng khuôn với dòng danh sách.
		Description:        d.Description,              // Mô tả luật.
		AgentsOutsideScope: d.OutsideScope,             // Để trang nói rõ danh sách Máy chưa đủ.
		History:            historyMessages(d.History), // Ai đã đổi trạng thái, lúc nào, vì sao.
	}
	if d.IoC != nil { // Vắng mặt ở cảnh báo không phải của IoC.
		out.Ioc = &alertsv1.AlertIoc{Kind: d.IoC.Kind, Value: d.IoC.Value, Lists: d.IoC.Lists}
	}
	for _, a := range d.Agents {
		group := ""
		if a.GroupID != uuid.Nil {
			group = a.GroupID.String()
		}
		out.Agents = append(out.Agents, &alertsv1.AlertAgent{
			AgentId: a.ID.String(), GroupId: group, Hostname: a.Hostname, LastSeenAt: timestamppb.New(a.LastSeen),
		})
	}
	for _, e := range d.Events {
		event := &alertsv1.AlertEvent{
			EventId:   e.EventID.String(),           // Mở nội dung ở Event Search.
			AgentId:   e.AgentID.String(),           // Máy nào, đối chiếu với danh sách Máy.
			Time:      timestamppb.New(e.Time),      // Event Search cần để không tìm ID trong cả kho.
			ExpiresAt: timestamppb.New(e.ExpiresAt), // Qua giờ này trang ghi "đã quá hạn lưu".
		}
		if e.Disposition != 0 { // Vắng mặt khác "chỉ ghi nhận": trang phải ghi là chưa biết.
			disposition := uint32(e.Disposition) // #nosec G115 -- cột smallint, bên ghi chỉ nhận giá trị dương.
			event.DispositionId = &disposition
		}
		out.Events = append(out.Events, event)
	}
	for _, o := range d.Observables {
		out.Observables = append(out.Observables, &alertsv1.AlertObservable{
			Name: o.Name, TypeId: uint32(o.Type), Value: o.Value, // #nosec G115 -- cột smallint, bên ghi chỉ nhận giá trị dương.
		})
	}
	for _, p := range d.Pulses {
		out.Pulses = append(out.Pulses, &alertsv1.AlertPulse{ReceivedAt: timestamppb.New(p.ReceivedAt), EventCount: p.EventCount})
	}
	return out, nil
}

// readFailure đổi lỗi của Store sang lỗi gRPC và ghi chi tiết vào log. Bên gọi
// chỉ biết là quá hạn hay chưa đọc được, không thấy câu SQL hay tên bảng.
func (s *Server) readFailure(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, ErrQueryTimeout), errors.Is(ctx.Err(), context.DeadlineExceeded):
		s.log.WarnContext(ctx, "đọc cảnh báo quá hạn", "err", err)
		return rpcerr.New(codes.DeadlineExceeded, contract.Domain, contract.TimeoutReason, "đọc cảnh báo quá hạn")
	case ctx.Err() != nil:
		return status.Error(codes.Canceled, "bên gọi đã huỷ") // Người dùng đóng trang, không phải lỗi của dịch vụ.
	default:
		s.log.ErrorContext(ctx, "không đọc được cảnh báo", "err", err)
		return status.Error(codes.Unavailable, "chưa đọc được cảnh báo")
	}
}

// viewer là người gọi đã kiểm: ai, từ đâu và được xem phần nào.
type viewer struct {
	id    uuid.UUID  // User ID, ghi vào kiểm toán.
	ip    netip.Addr // IP do API Gateway quan sát, ghi vào kiểm toán.
	scope Scope      // Phạm vi nhóm, đi vào mọi câu đọc.
}

// newViewer kiểm actor do API Gateway chuyển sau khi Identity & Access đã xác
// nhận phiên. Kiểm lại ở đây để lỗi ở Gateway không thành lộ dữ liệu.
//
// Trả PERMISSION_DENIED khi vai trò lạ, thiếu người dùng hay IP, vừa có toàn bộ
// nhóm vừa có danh sách nhóm, hoặc một ID nhóm sai. Không bỏ qua ID nhóm sai: kết
// quả sẽ thiếu mà người dùng không biết.
func newViewer(actor *am.AdminActor) (viewer, error) {
	denied := status.Error(codes.PermissionDenied, "thiếu danh tính hoặc phạm vi đã xác thực")
	switch actor.GetRole() {
	case auth.RoleAdministrator, auth.RoleSOCAnalyst, auth.RoleReadOnly:
	default:
		return viewer{}, denied
	}
	id, idErr := uuid.Parse(actor.GetUserId())
	ip, ipErr := netip.ParseAddr(actor.GetIp())
	if idErr != nil || id == uuid.Nil || ipErr != nil || ip.Zone() != "" ||
		(actor.GetAllGroups() && len(actor.GetGroupIds()) > 0) {
		return viewer{}, denied
	}
	who := viewer{id: id, ip: ip, scope: Scope{All: actor.GetAllGroups()}}
	for _, value := range actor.GetGroupIds() {
		group, err := uuid.Parse(value)
		if err != nil || group == uuid.Nil {
			return viewer{}, denied
		}
		who.scope.Groups = append(who.scope.Groups, group)
	}
	return who, nil
}

// requestID lấy ID yêu cầu do API Gateway gửi trong metadata. Thiếu hoặc sai khuôn
// thì sinh ID mới, để dòng kiểm toán luôn ghi được.
func requestID(ctx context.Context) uuid.UUID {
	if values := metadata.ValueFromIncomingContext(ctx, auth.RequestIDMetadata); len(values) == 1 {
		if id, err := uuid.Parse(values[0]); err == nil && id != uuid.Nil {
			return id
		}
	}
	return uuid.New()
}

// parseAlertID đọc ID cảnh báo dạng 64 ký tự hex thường từ RPC hoặc cursor. Trả
// INVALID_ARGUMENT khi sai khuôn.
func parseAlertID(text string) (alertcontract.AlertID, error) {
	var id alertcontract.AlertID
	if !contract.ValidAlertID(text) {
		return id, status.Error(codes.InvalidArgument, "ID cảnh báo không hợp lệ")
	}
	if _, err := hex.Decode(id[:], []byte(text)); err != nil {
		return id, status.Error(codes.InvalidArgument, "ID cảnh báo không hợp lệ")
	}
	return id, nil
}

// pageCursor là nội dung của cursor: JSON này mã base64 URL. Người dùng giữ và gửi
// lại nên decodeCursor kiểm mọi trường.
type pageCursor struct {
	Received int64  `json:"t"`  // last_received_at của dòng cuối, micro giây Unix. PostgreSQL lưu tới micro giây; làm tròn hơn sẽ sót dòng.
	AlertID  string `json:"id"` // alert_id của dòng cuối, phá hoà khi cùng giờ.
}

// maxCursorLength chặn chuỗi lớn trước khi giải mã. Cursor hợp lệ dài khoảng 130
// ký tự.
const maxCursorLength = 256

// encodeCursor dựng cursor của trang sau từ khoá sắp xếp của dòng cuối.
func encodeCursor(c Cursor) (string, error) {
	raw, err := json.Marshal(pageCursor{Received: c.LastReceived.UnixMicro(), AlertID: c.ID.String()})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// decodeCursor đọc cursor từ yêu cầu; chuỗi rỗng là trang đầu. Trả INVALID_ARGUMENT
// khi không phải cursor do encodeCursor dựng.
func decodeCursor(text string) (Cursor, error) {
	if text == "" {
		return Cursor{}, nil
	}
	invalid := status.Error(codes.InvalidArgument, "mốc trang không hợp lệ")
	if len(text) > maxCursorLength {
		return Cursor{}, invalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return Cursor{}, invalid
	}
	var page pageCursor
	if json.Unmarshal(raw, &page) != nil || page.Received <= 0 {
		return Cursor{}, invalid
	}
	id, err := parseAlertID(page.AlertID)
	if err != nil {
		return Cursor{}, invalid
	}
	return Cursor{LastReceived: time.UnixMicro(page.Received), ID: id}, nil
}

// alertMessage đổi một dòng của kho sang message của hợp đồng.
func alertMessage(a Alert) *alertsv1.Alert {
	return &alertsv1.Alert{
		AlertId:          a.ID.String(),                   // 64 ký tự hex, khoá của tuyến chi tiết.
		Source:           contract.ParseSource(a.Source),  // Nơi phát hiện; thiếu thì Console không biết nhãn nguồn.
		RuleId:           a.RuleID.String(),               // Luật đã tạo cảnh báo, để lọc các cảnh báo cùng luật.
		RuleVersion:      a.RuleVersion,                   // Phiên bản cao nhất đã góp vào.
		Title:            a.Title,                         // Tên luật, chữ chính của dòng danh sách.
		Attack:           a.Attacks,                       // Mã MITRE ATT&CK.
		SeverityId:       a.Severity,                      // Mức độ OCSF 2 tới 5.
		RiskScore:        a.RiskScore,                     // Điểm rủi ro 0 tới 100.
		EntityFields:     a.EntityFields,                  // Trường dùng để gộp, cho Console đặt nhãn thực thể.
		EntityValue:      a.EntityValue,                   // Giá trị của các trường đó.
		EventCount:       a.EventCount,                    // Số lần của cả cảnh báo.
		Partial:          a.Partial,                       // Thiếu thì người xem tưởng số lần là số đúng.
		FirstSeenAt:      timestamppb.New(a.FirstSeen),    // Giờ phát sinh sớm nhất.
		LastSeenAt:       timestamppb.New(a.LastSeen),     // Giờ phát sinh muộn nhất.
		LastReceivedAt:   timestamppb.New(a.LastReceived), // Khoá sắp xếp của danh sách.
		Status:           contract.ParseStatus(a.Status),  // Trạng thái xử lý hiện tại.
		StatusSeq:        a.StatusSeq,                     // Người dùng gửi lại khi đổi; thiếu thì không phát hiện được hai người cùng sửa.
		EventsAfterClose: a.EventsAfterClose,              // nil khi đang mở; con trỏ giữ khác biệt giữa "vắng" và 0.
		AgentCount:       a.AgentCount,                    // Số bản cài trong phạm vi người xem.
		LatestHostname:   a.LatestHostname,                // Tên Máy thấy gần nhất trong phạm vi.
		AccountName:      a.AccountName,                   // Tên đăng nhập khi thực thể là tài khoản.
		StillActive:      a.StillActive,                   // Thiếu thì cảnh báo đã chạm trần mà còn tiếp diễn trông như đã yên.
	}
}
