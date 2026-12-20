// Package eventsearch áp hợp đồng đọc sự kiện 06.4 lên kho ClickHouse.
package eventsearch

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	agents "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Server đọc kho cho đúng một API Gateway client đã qua mTLS tại server gRPC.
type Server struct {
	es.UnimplementedEventSearchServiceServer
	collection *collectionReader // Số liệu ngoài đường đọc chính, nil khi chưa cấu hình.
	store      url.URL           // Endpoint ClickHouse trong mạng dữ liệu.
	password   string            // Mật khẩu của tài khoản chỉ đọc, không vào URL hoặc lỗi.
	http       *http.Client      // Dùng chung kết nối kho, không theo chuyển hướng.
	now        func() time.Time  // Đồng hồ chụp một lần ở đầu lượt đọc.
	skew       time.Duration     // Dung sai lệch đồng hồ (MaxClockSkew): hạn lưu trong kho, Prometheus và Status của Agent Management.
	db         *sql.DB           // PostgreSQL runtime khi bật audit.
	audit      *audit.Recorder   // Vắng mặt khi lab tắt audit.
	mu         sync.Mutex        // Khoá cùng lúc hai ngân sách truy vấn.
	byUser     map[uuid.UUID]int // Chỉ giữ người đang có truy vấn.
	inFlight   int               // Tổng truy vấn đang giữ ngân sách trên lab một instance.
}

// NewServer dựng phần đọc dùng endpoint/password của tài khoản ClickHouse
// chỉ đọc, now/skew cho hạn lưu và db/recorder của kiểm toán (cùng nil để
// tắt). Trả lỗi cấu hình trước khi mở RPC.
func NewServer(endpoint, password string, now func() time.Time, skew time.Duration, db *sql.DB, recorder *audit.Recorder) (*Server, error) {
	u, err := parseEndpoint(endpoint)
	if err != nil || password == "" {
		return nil, status.Error(codes.InvalidArgument, "endpoint hoặc mật khẩu ClickHouse của Event Search không hợp lệ")
	}
	if now == nil || skew < 0 || skew%time.Millisecond != 0 || (db == nil) != (recorder == nil) {
		return nil, status.Error(codes.InvalidArgument, "đồng hồ, dung sai hoặc cấu hình kiểm toán Event Search không hợp lệ")
	}
	return &Server{
		store: u, password: password,
		http: &http.Client{
			// Không chuyển tiếp truy vấn và thông tin đăng nhập sang endpoint khác.
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		},
		now: now, skew: skew, db: db, audit: recorder,
		byUser: make(map[uuid.UUID]int), // Giới hạn theo User ID đã được IAM kiểm.
	}, nil
}

// parseEndpoint kiểm một endpoint HTTP nội bộ lấy từ cấu hình khởi động:
// ClickHouse của NewServer và Prometheus của newCollectionReader. raw là
// chuỗi URL trong biến môi trường. Chỉ nhận http hoặc https có host, không
// có thông tin đăng nhập, query, fragment hay đường dẫn khác "/": mật khẩu
// không nằm trong URL (nơi nó có thể lọt vào log lỗi), và đường dẫn mỗi nơi
// gọi tự đặt không bị cấu hình đổi. Trả URL đã phân tích, hoặc lỗi khi raw
// không phân tích được hay vi phạm một trong các điều kiện trên.
func parseEndpoint(raw string) (url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return url.URL{}, errors.New("endpoint không hợp lệ")
	}
	return *u, nil
}

// ReadEvents nhận actor đã kiểm, ảnh chụp hoàn tất và đúng một loại truy
// vấn. Trả dữ liệu sau khi commit bằng chứng. ID thiếu, bị chặn, hết hạn
// hoặc ngoài nhóm cùng trả NotFound; lỗi kho hay audit không có dữ liệu.
func (s *Server) ReadEvents(ctx context.Context, req *es.ReadEventsRequest) (*es.ReadEventsResponse, error) {
	now := s.now().UTC().Truncate(time.Millisecond)
	ctx, cancel := context.WithTimeout(ctx, contract.QueryTimeout) // Hạn chung, gồm cả bước commit bằng chứng.
	defer cancel()

	actor := req.GetActor()
	userID, userErr := uuid.Parse(actor.GetUserId())
	ip, ipErr := netip.ParseAddr(actor.GetIp())
	switch actor.GetRole() {
	case auth.RoleAdministrator, auth.RoleSOCAnalyst, auth.RoleReadOnly:
	default:
		return nil, status.Error(codes.PermissionDenied, "vai trò không có quyền tra cứu")
	}
	if userErr != nil || userID == uuid.Nil || ipErr != nil || ip.Zone() != "" ||
		(actor.GetAllGroups() && len(actor.GetGroupIds()) > 0) {
		return nil, status.Error(codes.PermissionDenied, "thiếu phạm vi đã xác thực")
	}
	params, err := readParameters(req, now, s.skew)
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

	out, err := s.readStore(ctx, params, q)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded || status.Code(err) == codes.DeadlineExceeded {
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
	requestID := uuid.New() // Dùng ID riêng nếu lượt gọi nội bộ không mang ID từ Gateway.
	if ids := metadata.ValueFromIncomingContext(ctx, auth.RequestIDMetadata); len(ids) == 1 {
		if parsed, err := uuid.Parse(ids[0]); err == nil && parsed != uuid.Nil {
			requestID = parsed
		}
	}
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
		Outcome: outcome, ReasonCode: reason, RequestID: requestID,
		Details: details, // Chỉ bộ lọc đã kiểm và số dòng, không có dữ liệu sự kiện.
	})
}

// millisecondStamp chuyển số mili giây UTC từ ClickHouse thành timestamp RPC.
func millisecondStamp(ms int64) *timestamppb.Timestamp {
	return timestamppb.New(time.UnixMilli(ms).UTC())
}
