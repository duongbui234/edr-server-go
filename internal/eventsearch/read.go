// Package eventsearch áp hợp đồng đọc sự kiện 06.4 lên kho ClickHouse.
package eventsearch

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	agents "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

// Server đọc kho cho đúng một API Gateway client đã qua mTLS tại server gRPC.
type Server struct {
	es.UnimplementedEventSearchServiceServer
	collection *collectionReader // Số liệu ngoài đường đọc chính, nil khi chưa cấu hình.
	store      *eventread.Store  // Đường đọc kho sự kiện theo hợp đồng 06.4 mục 5.
	http       *http.Client      // Dùng chung cho kho và Prometheus, không theo chuyển hướng.
	now        func() time.Time  // Đồng hồ chụp một lần ở đầu lượt đọc.
	skew       time.Duration     // Dung sai lệch đồng hồ (MaxClockSkew): hạn lưu trong kho, Prometheus và Status của Agent Management.
	db         *sql.DB           // PostgreSQL runtime khi bật audit.
	audit      *audit.Recorder   // Vắng mặt khi lab tắt audit.
	exports    ExportConfig      // Cấu hình xuất tệp, do ServeExports đặt trước khi mở RPC.
	metrics    queryMetrics      // Số đo của các lượt đọc; đăng ký qua QueryCollector.
	mu         sync.Mutex        // Khoá cùng lúc hai ngân sách truy vấn.
	byUser     map[uuid.UUID]int // Chỉ giữ người đang có truy vấn.
	inFlight   int               // Tổng truy vấn đang giữ ngân sách trên lab một instance.
}

// NewServer dựng phần đọc dùng endpoint/password của tài khoản ClickHouse
// chỉ đọc, now/skew cho hạn lưu và db/recorder của kiểm toán (cùng nil để
// tắt). Trả lỗi cấu hình trước khi mở RPC.
func NewServer(endpoint, password string, now func() time.Time, skew time.Duration, db *sql.DB, recorder *audit.Recorder) (*Server, error) {
	u, err := storetls.ParseEndpoint(endpoint)
	if err != nil || password == "" {
		return nil, status.Error(codes.InvalidArgument, "endpoint hoặc mật khẩu ClickHouse của Event Search không hợp lệ")
	}
	if now == nil || skew < 0 || skew%time.Millisecond != 0 || (db == nil) != (recorder == nil) {
		return nil, status.Error(codes.InvalidArgument, "đồng hồ, dung sai hoặc cấu hình kiểm toán Event Search không hợp lệ")
	}
	client := &http.Client{
		// Không chuyển tiếp truy vấn và thông tin đăng nhập sang endpoint khác.
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	server := &Server{
		store: eventread.NewStore(u, eventstorecontract.EventSearchUser, password, client, skew),
		http:  client, // Run gắn cấu hình TLS vào đây, và store dùng chung con trỏ này.
		now:   now, skew: skew, db: db, audit: recorder,
		byUser:  make(map[uuid.UUID]int), // Giới hạn theo User ID đã được IAM kiểm.
		metrics: newQueryMetrics(),
	}
	server.ServeExports(ExportConfig{}) // Trần và hạn mặc định; Run gắn thêm cách lấy phạm vi chặn.
	return server, nil
}

// ReadEvents nhận actor đã kiểm, ảnh chụp hoàn tất và đúng một loại truy
// vấn. Trả dữ liệu sau khi commit bằng chứng. ID thiếu, bị chặn, hết hạn
// hoặc ngoài nhóm cùng trả NotFound; lỗi kho hay audit không có dữ liệu.
func (s *Server) ReadEvents(ctx context.Context, req *es.ReadEventsRequest) (*es.ReadEventsResponse, error) {
	now := s.now().UTC().Truncate(time.Millisecond)
	ctx, cancel := context.WithTimeout(ctx, contract.QueryTimeout) // Hạn chung, gồm cả bước commit bằng chứng.
	defer cancel()

	actor := req.GetActor()
	userID, ip, err := verifiedActor(actor)
	if err != nil {
		return nil, err
	}
	// Phạm vi chặn do API Gateway lấy từ Agent Management ngay trước lời gọi này
	// và gửi kèm yêu cầu, nên tuổi của nó tính từ lúc yêu cầu tới.
	holds, err := eventread.NewHolds(req.GetHolds(), now)
	if err != nil {
		return nil, status.Error(codes.Unavailable, "không áp dụng được ảnh chụp phạm vi chặn")
	}
	scope, err := readScope(actor)
	if err != nil {
		return nil, err
	}
	q, err := newReadQuery(req, now)
	if err != nil {
		return nil, err
	}
	if err := s.take(userID); err != nil {
		return nil, err
	}
	defer s.release(userID)

	view, err := eventread.Open(s.store, holds, scope, now)
	if err != nil {
		return nil, status.Error(codes.Unavailable, "không áp dụng được ảnh chụp phạm vi chặn")
	}
	out, err := readView(ctx, view, q)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded || errors.Is(err, eventread.ErrQueryTimeout) {
			return nil, status.Error(codes.DeadlineExceeded, "tra cứu quá hạn")
		}
		return nil, status.Error(codes.Unavailable, "chưa đọc được kho sự kiện")
	}
	if s.audit != nil {
		if err := s.recordRead(ctx, userID, ip, now, q, out); err != nil {
			if ctx.Err() == context.DeadlineExceeded {
				return nil, status.Error(codes.DeadlineExceeded, "tra cứu quá hạn")
			}
			return nil, status.Error(codes.Unavailable, "chưa ghi được kiểm toán sự kiện")
		}
	}
	if q.EventID != "" && len(out.GetItems()) == 0 {
		return nil, status.Error(codes.NotFound, "không tìm thấy sự kiện")
	}
	return out, nil
}

// verifiedActor kiểm vai trò và danh tính mà Identity & Access đã xác nhận. Trả ID
// người dùng và IP cho kiểm toán, hoặc PermissionDenied.
func verifiedActor(actor *am.AdminActor) (uuid.UUID, netip.Addr, error) {
	userID, userErr := uuid.Parse(actor.GetUserId())
	ip, ipErr := netip.ParseAddr(actor.GetIp())
	switch actor.GetRole() {
	case auth.RoleAdministrator, auth.RoleSOCAnalyst, auth.RoleReadOnly:
	default:
		return uuid.Nil, netip.Addr{}, status.Error(codes.PermissionDenied, "vai trò không có quyền tra cứu")
	}
	if userErr != nil || userID == uuid.Nil || ipErr != nil || ip.Zone() != "" ||
		(actor.GetAllGroups() && len(actor.GetGroupIds()) > 0) {
		return uuid.Nil, netip.Addr{}, status.Error(codes.PermissionDenied, "thiếu phạm vi đã xác thực")
	}
	return userID, ip, nil
}

// readScope đổi phạm vi nhóm trong actor mà Identity & Access đã kiểm thành phạm
// vi đọc kho. Trả PermissionDenied khi một ID nhóm sai khuôn: bỏ qua ID đó thì
// kết quả thiếu mà người dùng không biết.
func readScope(actor *am.AdminActor) (eventread.Scope, error) {
	scope := eventread.Scope{All: actor.GetAllGroups()}
	for _, group := range actor.GetGroupIds() {
		id, err := uuid.Parse(group)
		if err != nil || id == uuid.Nil {
			return eventread.Scope{}, status.Error(codes.PermissionDenied, "phạm vi nhóm không hợp lệ")
		}
		scope.Groups = append(scope.Groups, id)
	}
	return scope, nil
}

// readView chạy truy vấn q đã kiểm trên lượt đọc view và dựng phản hồi RPC: mốc
// ghi kho cuối, một sự kiện kèm OCSF đã chiếu, hoặc một trang danh sách kèm
// cursor. Sự kiện không đọc được cho phản hồi rỗng, để ReadEvents ghi kiểm toán
// rồi mới trả NotFound. Lỗi là lỗi của kho hoặc JSON OCSF hỏng.
func readView(ctx context.Context, view *eventread.View, q readQuery) (*es.ReadEventsResponse, error) {
	out := &es.ReadEventsResponse{}
	switch {
	case q.LastIngest:
		at, err := view.LastIngest(ctx, q.agent)
		if err != nil {
			return nil, err
		}
		if !at.IsZero() { // Tập rỗng thì để trống mốc, không trả năm 1.
			out.LastIngestAt = timestamppb.New(at)
		}
	case len(q.refs) > 0:
		events, err := view.ByRefs(ctx, q.refs, false) // Danh sách của một cảnh báo không cần OCSF.
		if err != nil {
			return nil, err
		}
		for _, event := range events {
			out.Items = append(out.Items, eventItem(event))
		}
	case q.EventID != "":
		event, err := readOne(ctx, view, q)
		if errors.Is(err, eventread.ErrNotFound) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		item := eventItem(event)
		if item.OcsfJson, err = projectOCSF(event.Raw); err != nil {
			return nil, err
		}
		out.Items = []*es.EventItem{item}
	default:
		basis := eventread.Occurred
		if q.TimeBasis == "received" {
			basis = eventread.Received
		}
		events, next, err := view.Page(ctx, eventread.Filter{
			Agent: q.agent, ClassUID: q.ClassUID, Basis: basis, From: *q.From, To: *q.To,
		}, q.after, int(q.Limit))
		if err != nil {
			return nil, err
		}
		for _, event := range events {
			out.Items = append(out.Items, eventItem(event))
		}
		if next.EventID != "" {
			if out.NextCursor, err = q.encodeCursor(next); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// readOne đọc sự kiện q.EventID kèm OCSF. Có giờ phát sinh thì kho chỉ tìm ở
// đúng giờ đó (06.19 việc mở 8). Trả eventread.ErrNotFound khi không đọc được,
// hoặc lỗi của kho.
func readOne(ctx context.Context, view *eventread.View, q readQuery) (eventread.Event, error) {
	if q.eventTime.IsZero() {
		return view.ByID(ctx, q.EventID)
	}
	found, err := view.ByRefs(ctx, []eventread.Ref{{EventID: q.EventID, Time: q.eventTime}}, true)
	if err != nil {
		return eventread.Event{}, err
	}
	if len(found) == 0 {
		return eventread.Event{}, eventread.ErrNotFound
	}
	return found[0], nil
}

// eventItem đổi một sự kiện của kho thành dòng danh sách (06.4 mục 5): định
// danh, loại và ba mốc giờ. OCSF đầy đủ chỉ thêm ở truy vấn chi tiết. Mã mục cách
// ly chỉ có khi đọc theo ID; trang danh sách và kết quả tìm để trống.
func eventItem(e eventread.Event) *es.EventItem {
	return &es.EventItem{
		EventId:     e.ID,                          // ID logic (06.4 mục 2), khoá của tuyến chi tiết.
		AgentId:     e.AgentID,                     // Bản cài gửi sự kiện.
		Hostname:    e.Hostname,                    // Tên máy lúc sự kiện phát sinh, do Agent ghi.
		ClassUid:    e.ClassUID,                    // Loại OCSF, khớp bộ lọc class_uid.
		StatusId:    e.StatusID,                    // Kết quả OCSF (thành công, thất bại...).
		OcsfVersion: e.OCSFVersion,                 // Phiên bản OCSF của bản ghi (1.4.0 ở M1).
		Time:        timestamppb.New(e.Time),       // Giờ phát sinh, theo đồng hồ máy cài Agent.
		ReceivedAt:  timestamppb.New(e.ReceivedAt), // Giờ Agent Gateway nhận lô.
		IngestTime:  timestamppb.New(e.IngestedAt), // Giờ Event sink ghi kho của lần ghi đầu.

		QuarantineItemId: e.QuarantineItem, // Trang cảnh báo mở hộp khôi phục bằng mã này (LLD 9.4 mục 10).
	}
}

// take giữ một lượt cho user đã chuẩn hoá. Trả lý do giới hạn cá nhân
// trước giới hạn tổng; không xếp hàng để một người không chiếm lượt của người khác.
func (s *Server) take(user uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byUser[user] >= contract.MaxUserQueries {
		return rpcerr.New(codes.ResourceExhausted, contract.Domain, contract.UserLimitReason, "quá số lượt của người dùng")
	}
	if s.inFlight >= contract.MaxGlobalQueries {
		return rpcerr.New(codes.ResourceExhausted, contract.Domain, contract.GlobalLimitReason, "quá số lượt của lab")
	}
	s.byUser[user]++
	s.inFlight++
	return nil
}

// release trả lượt đã lấy của user ở mọi nhánh thoát, kể cả huỷ hoặc lỗi audit.
func (s *Server) release(user uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byUser[user]--
	s.inFlight--
	if s.byUser[user] == 0 {
		delete(s.byUser, user)
	}
}

// recordRead ghi người đã kiểm, ID yêu cầu và bộ lọc thực thi của q cùng số
// dòng công khai trong out. Lỗi commit trả về trước lúc handler phát dữ liệu.
func (s *Server) recordRead(ctx context.Context, user uuid.UUID, ip netip.Addr, now time.Time, q readQuery, out *es.ReadEventsResponse) error {
	rows := len(out.GetItems())
	action, outcome, reason := contract.EventsRead, "success", ""
	if q.LastIngest {
		action = agents.MachinesReadAction
		if out.GetLastIngestAt() != nil {
			rows = 1 // Một mốc công khai, không ghi số sự kiện đã dùng để tính mốc.
		}
	}
	if q.EventID != "" && rows == 0 {
		outcome, reason = "failure", auth.NotFound // Cùng mã cho mọi ID không đọc được.
	}
	details, err := json.Marshal(struct {
		readQuery
		Rows int `json:"rows"`
	}{readQuery: q, Rows: rows})
	if err != nil {
		return err
	}
	return s.audit.Record(ctx, s.db, audit.Event{
		OccurredAt: now, EventType: "event_read", ActorType: "user", ActorID: user.String(), ActorIP: ip,
		Action: action, ObjectType: "event", ObjectID: q.EventID,
		Outcome: outcome, ReasonCode: reason, RequestID: requestID(ctx),
		Details: details, // Chỉ bộ lọc đã kiểm và số dòng, không có dữ liệu sự kiện.
	})
}

// requestID trả ID lượt HTTP mà API Gateway gửi kèm, hoặc ID mới khi lời gọi nội bộ
// không mang ID nào.
func requestID(ctx context.Context) uuid.UUID {
	if ids := metadata.ValueFromIncomingContext(ctx, auth.RequestIDMetadata); len(ids) == 1 {
		if parsed, err := uuid.Parse(ids[0]); err == nil && parsed != uuid.Nil {
			return parsed
		}
	}
	return uuid.New()
}
