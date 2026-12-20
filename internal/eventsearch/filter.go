package eventsearch

import (
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// readQuery giữ bộ lọc đã kiểm dùng cho SQL và bằng chứng audit.
type readQuery struct {
	AgentID    string     `json:"agent_id,omitempty"`    // UUID chuẩn của bản cài, nếu lọc.
	EventID    string     `json:"event_id,omitempty"`    // ID chuẩn cho chi tiết.
	LastIngest bool       `json:"last_ingest,omitempty"` // Tìm mốc của bản cài trong toàn bộ lịch sử còn hạn.
	ClassUID   uint32     `json:"class_uid,omitempty"`   // 0 bỏ lọc loại.
	TimeBasis  string     `json:"time_basis,omitempty"`  // Giờ phát sinh hoặc nhận.
	From       *time.Time `json:"from,omitempty"`        // Khoảng đã áp dụng, vắng ở chi tiết và lần ghi cuối.
	To         *time.Time `json:"to,omitempty"`
	Limit      uint32     `json:"limit,omitempty"` // Số dòng công khai tối đa của trang.
	cursor     pageCursor // Mốc trang đã kiểm, không vào bằng chứng bộ lọc.
}

// pageCursor mang khoá sắp xếp và khoảng gốc để trang sau giữ mặc định 24h.
type pageCursor struct {
	TimeMS  int64  `json:"t"`
	EventID string `json:"id"`
	FromMS  int64  `json:"from"`
	ToMS    int64  `json:"to"`
	Basis   string `json:"basis"`
}

// newReadQuery tách loại đọc từ req và dùng now đã chụp cho mặc định. Trả
// InvalidArgument khi thiếu kiểu truy vấn, sai ID, filter, cursor hoặc giới hạn.
func newReadQuery(req *es.ReadEventsRequest, now time.Time) (readQuery, error) {
	var q readQuery
	invalid := status.Error(codes.InvalidArgument, "bộ lọc tra cứu không hợp lệ")
	switch selection := req.GetQuery().(type) {
	case *es.ReadEventsRequest_EventId:
		if !contract.ValidEventID(selection.EventId) {
			return q, invalid
		}
		q.EventID = selection.EventId
		return q, nil
	case *es.ReadEventsRequest_LastIngestAgentId:
		id, err := uuid.Parse(selection.LastIngestAgentId)
		if err != nil || id == uuid.Nil {
			return q, invalid
		}
		q.LastIngest, q.AgentID = true, id.String()
		return q, nil
	case *es.ReadEventsRequest_Filters:
		// Đi tiếp sau switch để kiểm bộ lọc danh sách.
	default:
		return q, invalid
	}

	f := req.GetFilters()
	q.ClassUID, q.TimeBasis, q.Limit = f.GetClassUid(), f.GetTimeBasis(), f.GetLimit()
	switch q.TimeBasis {
	case "":
		q.TimeBasis = "event"
	case "event", "received":
	default:
		return q, invalid
	}
	if q.Limit == 0 {
		q.Limit = contract.DefaultPage
	}
	if q.Limit > contract.MaxPage {
		return q, rpcerr.New(codes.InvalidArgument, contract.Domain, contract.PageLimitReason, "vượt giới hạn trang")
	}
	if f.GetAgentId() != "" {
		id, err := uuid.Parse(f.GetAgentId())
		if err != nil || id == uuid.Nil {
			return q, invalid
		}
		q.AgentID = id.String()
	}

	to := now
	if t := f.GetTo(); t != nil {
		if !validReadTime(t) {
			return q, invalid
		}
		to = t.AsTime()
	}
	cursor := f.GetCursor()
	if cursor != "" {
		if len(cursor) > 512 {
			return q, invalid
		}
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || json.Unmarshal(raw, &q.cursor) != nil || !contract.ValidEventID(q.cursor.EventID) || q.cursor.Basis != q.TimeBasis {
			return q, invalid
		}
		if f.GetTo() == nil {
			to = time.UnixMilli(q.cursor.ToMS).UTC()
		}
	}
	from := to.Add(-contract.DefaultRange)
	switch {
	case f.GetFrom() != nil:
		if !validReadTime(f.GetFrom()) {
			return q, invalid
		}
		from = f.GetFrom().AsTime()
	case cursor != "":
		from = time.UnixMilli(q.cursor.FromMS).UTC()
	}
	if !validReadTime(timestamppb.New(from)) || !validReadTime(timestamppb.New(to)) || !from.Before(to) {
		return q, invalid
	}
	if to.Sub(from) > contract.MaxRange {
		return q, rpcerr.New(codes.InvalidArgument, contract.Domain, contract.RangeLimitReason, "vượt giới hạn 30 ngày")
	}
	if cursor != "" && (q.cursor.FromMS != from.UnixMilli() || q.cursor.ToMS != to.UnixMilli() ||
		q.cursor.TimeMS < q.cursor.FromMS || q.cursor.TimeMS >= q.cursor.ToMS) {
		return q, invalid
	}
	q.From, q.To = &from, &to
	return q, nil
}

// validReadTime kiểm độ phân giải và miền DateTime64 của cận nhận từ RPC/cursor.
func validReadTime(ts *timestamppb.Timestamp) bool {
	t := ts.AsTime()
	return ts.CheckValid() == nil && t.Year() >= 1900 && t.Year() < 2300 && t.Nanosecond()%int(time.Millisecond) == 0
}
