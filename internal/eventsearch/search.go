package eventsearch

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/protoadapt"
	"google.golang.org/protobuf/types/known/timestamppb"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/pipe"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// Hai mốc của một lượt tìm, tính từ lúc nhận yêu cầu (LLD 9.9 mục 5.2). Phần còn lại
// của contract.QueryTimeout dành cho ghi kiểm toán.
const (
	searchNoNewSlice = 20 * time.Second // Sau mốc này không chạy thêm lô.
	searchCancel     = 27 * time.Second // Kho phải dừng câu đang chạy.
)

// searchAction là hành động kiểm toán của một lượt tìm.
const searchAction = "events.search"

// searchQuery là lượt tìm đã kiểm: bộ lọc dùng cho kho, câu đã dịch và bằng chứng.
type searchQuery struct {
	readQuery
	Query string        `json:"query"` // Câu người dùng gõ; rỗng là mọi sự kiện.
	where *pipe.Program // Câu đã dịch; nil khi câu rỗng.
}

// searchCursor mang khoá cuối đã xử lý xong, khoảng giờ của trang đầu và dấu vân tay
// của câu cùng bộ lọc (LLD 9.9 mục 5.3).
type searchCursor struct {
	TimeMS  int64  `json:"t"`            // Giờ (theo time_basis) của khoá, mili giây Unix.
	EventID string `json:"id,omitempty"` // Rỗng khi dừng ở đầu một lát: mọi sự kiện từ t trở lên đã xong.
	FromMS  int64  `json:"from"`         // Cận dưới của trang đầu.
	ToMS    int64  `json:"to"`           // Cận trên của trang đầu, để trang sau không trượt theo giờ hiện tại.
	Filters string `json:"q"`            // Dấu vân tay; câu hay bộ lọc khác thì cursor không dùng được.
}

// SearchEvents tìm sự kiện bằng câu truy vấn trong phạm vi nhóm của actor. Trả dữ
// liệu sau khi commit bằng chứng kiểm toán. Hết giờ sau khi đã tìm được một phần thì
// trả trang với complete = false. Lỗi: như ReadEvents, thêm EVENT_QUERY_INVALID.
func (s *Server) SearchEvents(ctx context.Context, req *es.SearchEventsRequest) (*es.SearchEventsResponse, error) {
	now := s.now().UTC().Truncate(time.Millisecond)
	start := time.Now() // Hai mốc và hạn của ctx cùng theo đồng hồ thật.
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
	q, err := newSearchQuery(req, now)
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
	basis := eventread.Occurred
	if q.TimeBasis == "received" {
		basis = eventread.Received
	}
	found, err := view.Search(ctx, eventread.SearchParams{
		Filter:     eventread.Filter{Agent: q.agent, ClassUID: q.ClassUID, Basis: basis, From: *q.From, To: *q.To},
		Where:      q.where,
		After:      q.after,
		Limit:      int(q.Limit),
		NoNewSlice: start.Add(searchNoNewSlice),
		Cancel:     start.Add(searchCancel),
	})
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded || errors.Is(err, eventread.ErrQueryTimeout) {
			return nil, status.Error(codes.DeadlineExceeded, "tra cứu quá hạn")
		}
		return nil, status.Error(codes.Unavailable, "chưa đọc được kho sự kiện")
	}
	page := &es.EventPage{Complete: found.Complete, SearchedTo: timestamppb.New(found.SearchedTo)}
	for _, event := range found.Events {
		page.Items = append(page.Items, eventItem(event))
	}
	if !found.Next.Time.IsZero() {
		if page.NextCursor, err = q.encodeSearchCursor(found.Next); err != nil {
			return nil, status.Error(codes.Internal, "không tạo được cursor")
		}
	}
	if s.audit != nil {
		if err := s.recordSearch(ctx, userID, ip, now, q, page); err != nil {
			if ctx.Err() == context.DeadlineExceeded {
				return nil, status.Error(codes.DeadlineExceeded, "tra cứu quá hạn")
			}
			return nil, status.Error(codes.Unavailable, "chưa ghi được kiểm toán sự kiện")
		}
	}
	return &es.SearchEventsResponse{Result: &es.SearchEventsResponse_Page{Page: page}}, nil
}

// newSearchQuery kiểm bộ lọc, cursor và câu truy vấn của req; now cho mặc định khoảng
// giờ. Trả InvalidArgument; câu sai thì kèm mọi chỗ sai.
func newSearchQuery(req *es.SearchEventsRequest, now time.Time) (searchQuery, error) {
	invalid := status.Error(codes.InvalidArgument, "bộ lọc tra cứu không hợp lệ")
	cursor := req.GetCursor()
	var page searchCursor
	var kept *timeRange
	if cursor != "" {
		if err := decodeCursor(cursor, &page); err != nil || (page.EventID != "" && !contract.ValidEventID(page.EventID)) {
			return searchQuery{}, invalid
		}
		kept = &timeRange{fromMS: page.FromMS, toMS: page.ToMS}
	}
	filters, err := filterQuery(req, now, kept)
	if err != nil {
		return searchQuery{}, err
	}
	q := searchQuery{readQuery: filters, Query: req.GetQuery()}
	if q.where, err = compileSearch(q.Query); err != nil {
		return searchQuery{}, err
	}
	if cursor != "" {
		mark, err := q.fingerprint()
		if err != nil || page.Filters != mark || page.TimeMS < page.FromMS || page.TimeMS >= page.ToMS {
			return searchQuery{}, invalid
		}
		q.after = eventread.Cursor{Time: time.UnixMilli(page.TimeMS), EventID: page.EventID}
	}
	return q, nil
}

// compileSearch dịch câu của trang Sự kiện. Câu trống trả nil: mọi sự kiện. Câu sai
// trả INVALID_ARGUMENT EVENT_QUERY_INVALID kèm một QueryProblem cho mỗi chỗ sai.
func compileSearch(query string) (*pipe.Program, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	parsed, err := pipe.Parse(query)
	if bad, ok := errors.AsType[*pipe.Error](err); ok { // Parse chỉ trả *pipe.Error.
		return nil, invalidQuery(query, bad.Problems)
	}
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "truy vấn không dùng được")
	}
	if parsed.GroupBy() != "" {
		return nil, invalidQuery(query, []pipe.Problem{{
			Pos: len([]rune(query)), Code: pipe.CodeStatsInvalid, Message: "trang này chưa đếm được: bỏ phần sau dấu |",
		}})
	}
	program, err := pipe.Compile(parsed, nil, 0)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "truy vấn không dùng được")
	}
	return &program, nil
}

// invalidQuery dựng lỗi của một câu sai, vị trí tính bằng byte của query.
func invalidQuery(query string, problems []pipe.Problem) error {
	details := []protoadapt.MessageV1{&errdetails.ErrorInfo{Reason: contract.QueryInvalidReason, Domain: contract.Domain}}
	for _, p := range problems {
		offset, length := p.Span(query)
		details = append(details, &es.QueryProblem{
			Reason:  p.Code,
			Offset:  uint32(offset), // #nosec G115 -- chỗ sai nằm trong câu dài tối đa 8.192 ký tự; câu dài hơn báo ở vị trí 0.
			Length:  uint32(length), // #nosec G115 -- như trên.
			Message: p.Message,
		})
	}
	base := status.New(codes.InvalidArgument, "truy vấn chưa dùng được")
	full, err := base.WithDetails(details...)
	if err != nil { // Chỉ xảy ra khi không tuần tự hoá được detail; vẫn trả đúng mã lỗi.
		return base.Err()
	}
	return full.Err()
}

// fingerprint là dấu vân tay của câu và các ô lọc, không gồm khoảng giờ (cursor giữ
// riêng) và cỡ trang (đổi giữa các trang được).
func (q searchQuery) fingerprint() (string, error) {
	raw, err := json.Marshal([]any{q.Query, q.AgentID, q.ClassUID, q.TimeBasis})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16]), nil
}

// encodeSearchCursor mã hoá khoá next cùng khoảng giờ và dấu vân tay của q.
func (q searchQuery) encodeSearchCursor(next eventread.Cursor) (string, error) {
	mark, err := q.fingerprint()
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(searchCursor{
		TimeMS: next.Time.UnixMilli(), EventID: next.EventID,
		FromMS: q.From.UnixMilli(), ToMS: q.To.UnixMilli(), Filters: mark,
	})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// recordSearch ghi người tìm, câu, bộ lọc đã áp và số dòng trả. Lỗi commit trả về
// trước lúc handler phát dữ liệu.
func (s *Server) recordSearch(ctx context.Context, user uuid.UUID, ip netip.Addr, now time.Time, q searchQuery, page *es.EventPage) error {
	details, err := json.Marshal(struct {
		searchQuery
		Rows     int  `json:"rows"`
		Complete bool `json:"complete"` // false: hết giờ trước khi tìm hết.
	}{searchQuery: q, Rows: len(page.GetItems()), Complete: page.GetComplete()})
	if err != nil {
		return err
	}
	return s.audit.Record(ctx, s.db, audit.Event{
		OccurredAt: now, EventType: "event_read", ActorType: "user", ActorID: user.String(), ActorIP: ip,
		Action: searchAction, ObjectType: "event",
		Outcome: "success", RequestID: requestID(ctx),
		Details: details, // Câu, bộ lọc và số dòng; không có dữ liệu sự kiện.
	})
}
