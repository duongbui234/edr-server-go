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
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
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
	Query   string                  `json:"query"`              // Câu người dùng gõ; rỗng là mọi sự kiện.
	Group   *openedGroup            `json:"group,omitempty"`    // Nhóm của bảng đếm đang mở.
	GroupID string                  `json:"group_id,omitempty"` // Nhóm Máy đã chọn; danh sách đã bung nằm ở phạm vi đọc, không ghi vào bằng chứng.
	where   *pipe.Program           // Câu đã dịch; nil khi câu rỗng.
	bucket  *eventread.BucketFilter // Điều kiện kho của Group; nil khi không mở nhóm.
	count   *countBy                // Khác nil: trả bảng đếm thay cho danh sách.
}

// openedGroup là nhóm của bảng đếm mà người dùng mở, ghi vào bằng chứng.
type openedGroup struct {
	Field string  `json:"field"`
	Value *string `json:"value"` // null là nhóm "không có trường này".
}

// countBy là phần "stats count by" của câu.
type countBy struct {
	field    string        // Tên trường sau by.
	by       pipe.Grouping // Biểu thức đếm của trường đó.
	moreThan int           // Chỉ giữ nhóm có nhiều hơn số này sự kiện; 0 là mọi nhóm.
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

// SearchEvents tìm hoặc đếm sự kiện bằng câu truy vấn trong phạm vi nhóm của actor, thu
// hẹp thêm theo nhóm Máy đã chọn nếu có.
// Trả dữ liệu sau khi commit bằng chứng kiểm toán. Câu chỉ có điều kiện, hoặc kèm một
// nhóm đang mở, trả danh sách; hết giờ sau khi đã tìm được một phần thì trang có
// complete = false. Câu có stats trả bảng đếm; hết giờ thì là lỗi, không trả số dở.
// Lỗi: như ReadEvents, thêm EVENT_QUERY_INVALID và EVENT_TOO_MANY_GROUPS.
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
	// Áp trước mọi lượt đọc nên danh sách, bảng đếm và nhóm đang mở cùng một phạm vi.
	scope, group, err := narrowScope(scope, req)
	if err != nil {
		return nil, err
	}
	q, err := newSearchQuery(req, group, now)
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
	filter := eventread.Filter{Agent: q.agent, ClassUID: q.ClassUID, From: *q.From, To: *q.To}
	if q.TimeBasis == "received" {
		filter.Basis = eventread.Received
	}
	if q.count != nil {
		read := time.Now()
		counts, err := countEvents(ctx, view, q, filter, start.Add(searchCancel))
		s.metrics.observe(queryStats, read)
		if err != nil {
			return nil, err
		}
		counts.From, counts.To = timestamppb.New(filter.From), timestamppb.New(filter.To)
		if err := s.auditSearch(ctx, userID, ip, now, q, len(counts.GetItems()), true); err != nil {
			return nil, err
		}
		return &es.SearchEventsResponse{Result: &es.SearchEventsResponse_Counts{Counts: counts}}, nil
	}
	read := time.Now()
	found, err := view.Search(ctx, eventread.SearchParams{
		Filter:     filter,
		Where:      q.where,
		Bucket:     q.bucket,
		After:      q.after,
		Limit:      int(q.Limit),
		NoNewSlice: start.Add(searchNoNewSlice),
		Cancel:     start.Add(searchCancel),
	})
	s.metrics.observe(querySearch, read)
	if err != nil {
		return nil, searchFailed(ctx, err)
	}
	if !found.Complete {
		s.metrics.incomplete.WithLabelValues(querySearch).Inc()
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
	if err := s.auditSearch(ctx, userID, ip, now, q, len(page.Items), page.Complete); err != nil {
		return nil, err
	}
	return &es.SearchEventsResponse{Result: &es.SearchEventsResponse_Page{Page: page}}, nil
}

// searchFailed đổi lỗi đọc kho của lượt tìm hay đếm thành lỗi RPC. Lát đếm ngắn nhất
// vẫn hết bộ nhớ cũng báo quá hạn: cách gỡ giống nhau là thu hẹp khoảng hoặc loại.
func searchFailed(ctx context.Context, err error) error {
	if ctx.Err() == context.DeadlineExceeded || errors.Is(err, eventread.ErrQueryTimeout) || errors.Is(err, eventread.ErrTooHeavy) {
		return status.Error(codes.DeadlineExceeded, "tra cứu quá hạn")
	}
	return status.Error(codes.Unavailable, "chưa đọc được kho sự kiện")
}

// countEvents trả bảng đếm của câu có stats (LLD 9.9 mục 6): ngưỡng áp sau khi cộng
// xong mọi lát, bảng giữ tối đa contract.MaxGroups nhóm lớn nhất.
//
// cancel là giờ kho phải dừng câu đang chạy. Trả lỗi RPC như searchFailed, hoặc
// EVENT_TOO_MANY_GROUPS.
func countEvents(ctx context.Context, view *eventread.View, q searchQuery, filter eventread.Filter, cancel time.Time) (*es.EventCounts, error) {
	tally, err := view.Tally(ctx, eventread.TallyParams{Filter: filter, Where: q.where, Group: q.count.by, Cancel: cancel})
	if errors.Is(err, eventread.ErrTooManyBuckets) {
		return nil, rpcerr.New(codes.InvalidArgument, contract.Domain, contract.TooManyGroupsReason, "quá nhiều nhóm")
	}
	if err != nil {
		return nil, searchFailed(ctx, err)
	}
	counts := &es.EventCounts{Field: q.count.field, TotalEvents: tally.Total, Missing: tally.Missing}
	for _, bucket := range tally.Buckets {
		if bucket.Count <= int64(q.count.moreThan) {
			break // Nhóm xếp giảm dần, phần còn lại đều không đạt ngưỡng.
		}
		counts.TotalGroups++
		if len(counts.Items) < contract.MaxGroups {
			counts.Items = append(counts.Items, &es.EventCount{Value: bucket.Value, Count: bucket.Count})
		}
	}
	return counts, nil
}

// newSearchQuery kiểm bộ lọc, cursor và câu truy vấn của req; group là nhóm Máy đã chọn
// ở dạng chuẩn, từ narrowScope; now cho mặc định khoảng giờ. Trả InvalidArgument; câu
// sai thì kèm mọi chỗ sai.
func newSearchQuery(req *es.SearchEventsRequest, group string, now time.Time) (searchQuery, error) {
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
	q := searchQuery{readQuery: filters, Query: req.GetQuery(), GroupID: group}
	parsed, where, err := compileSearch(q.Query)
	if err != nil {
		return searchQuery{}, err
	}
	q.where = where
	if group := req.GetGroup(); group != nil {
		by, err := pipe.GroupingBy(group.GetField())
		if err != nil {
			return searchQuery{}, invalid
		}
		q.Group = &openedGroup{Field: group.GetField(), Value: group.Value}
		q.bucket = &eventread.BucketFilter{By: by, Value: group.Value}
	} else if field := parsed.GroupBy(); field != "" {
		if q.TimeBasis == "received" {
			return searchQuery{}, statsNeedsOccurred(q.Query, parsed)
		}
		by, err := pipe.GroupingBy(field)
		if err != nil || cursor != "" { // Bảng đếm không chia trang.
			return searchQuery{}, invalid
		}
		q.count = &countBy{field: field, by: by, moreThan: parsed.MoreThan()}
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

// compileSearch phân tích câu của trang Sự kiện và dịch phần điều kiện. Câu trống trả
// điều kiện nil: mọi sự kiện. Câu sai trả INVALID_ARGUMENT EVENT_QUERY_INVALID kèm một
// QueryProblem cho mỗi chỗ sai.
func compileSearch(query string) (pipe.Query, *pipe.Program, error) {
	if strings.TrimSpace(query) == "" {
		return pipe.Query{}, nil, nil
	}
	parsed, err := pipe.ParseSearch(query)
	if bad, ok := errors.AsType[*pipe.Error](err); ok { // ParseSearch chỉ trả *pipe.Error.
		return pipe.Query{}, nil, invalidQuery(query, bad.Problems)
	}
	if err != nil {
		return pipe.Query{}, nil, status.Error(codes.InvalidArgument, "truy vấn không dùng được")
	}
	program, err := pipe.CompileSearch(parsed)
	if err != nil {
		return pipe.Query{}, nil, status.Error(codes.InvalidArgument, "truy vấn không dùng được")
	}
	return parsed, &program, nil
}

// statsNeedsOccurred là lỗi của câu đếm đi với giờ nhận, chỉ vào phần stats của query.
func statsNeedsOccurred(query string, parsed pipe.Query) error {
	return invalidQuery(query, []pipe.Problem{
		parsed.StatsProblem(query, "chỉ đếm được theo giờ phát sinh: đổi mốc thời gian sang giờ phát sinh"),
	})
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

// fingerprint là dấu vân tay của câu, nhóm đang mở và các ô lọc, không gồm khoảng giờ
// (cursor giữ riêng) và cỡ trang (đổi giữa các trang được). Nhóm Máy tính theo nhóm đã
// chọn, không theo danh sách đã bung: cây nhóm đổi giữa hai trang thì vẫn tải thêm được.
func (q searchQuery) fingerprint() (string, error) {
	parts := []any{q.Query, q.AgentID, q.ClassUID, q.TimeBasis, q.Group}
	if q.GroupID != "" { // Chỉ thêm khi có lọc, để cursor do bản trước cấp vẫn dùng được sau khi nâng cấp.
		parts = append(parts, q.GroupID)
	}
	raw, err := json.Marshal(parts)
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

// auditSearch ghi người tìm, câu, bộ lọc đã áp và số dòng trả trước khi handler phát dữ
// liệu. rows là số sự kiện của trang hay số nhóm của bảng đếm; complete false là hết
// giờ trước khi tìm hết. Ghi lỗi thì trả lỗi RPC và không dòng nào được trả.
func (s *Server) auditSearch(ctx context.Context, user uuid.UUID, ip netip.Addr, now time.Time, q searchQuery, rows int, complete bool) error {
	if s.audit == nil {
		return nil
	}
	details, err := json.Marshal(struct {
		searchQuery
		Rows     int  `json:"rows"`
		Complete bool `json:"complete"`
	}{searchQuery: q, Rows: rows, Complete: complete})
	if err == nil {
		err = s.audit.Record(ctx, s.db, audit.Event{
			OccurredAt: now, EventType: "event_read", ActorType: "user", ActorID: user.String(), ActorIP: ip,
			Action: searchAction, ObjectType: "event",
			Outcome: "success", RequestID: requestID(ctx),
			Details: details, // Câu, bộ lọc và số dòng; không có dữ liệu sự kiện.
		})
	}
	return auditFailure(ctx, err)
}

// auditFailure đổi lỗi ghi kiểm toán của một lượt đọc thành lỗi gRPC, nil khi đã ghi. Lượt
// đọc không trả dữ liệu khi chưa ghi được.
func auditFailure(ctx context.Context, err error) error {
	switch {
	case err == nil:
		return nil
	case ctx.Err() == context.DeadlineExceeded:
		return status.Error(codes.DeadlineExceeded, "tra cứu quá hạn")
	default:
		return status.Error(codes.Unavailable, "chưa ghi được kiểm toán sự kiện")
	}
}
