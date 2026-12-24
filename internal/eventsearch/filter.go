package eventsearch

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// readQuery giữ bộ lọc đã kiểm dùng cho SQL và bằng chứng audit.
type readQuery struct {
	AgentID    string           `json:"agent_id,omitempty"`    // UUID chuẩn của bản cài, nếu lọc.
	EventID    string           `json:"event_id,omitempty"`    // ID chuẩn cho chi tiết.
	LastIngest bool             `json:"last_ingest,omitempty"` // Tìm mốc của bản cài trong toàn bộ lịch sử còn hạn.
	ClassUID   uint32           `json:"class_uid,omitempty"`   // 0 bỏ lọc loại.
	TimeBasis  string           `json:"time_basis,omitempty"`  // Giờ phát sinh hoặc nhận.
	From       *time.Time       `json:"from,omitempty"`        // Khoảng đã áp dụng, vắng ở chi tiết và lần ghi cuối.
	To         *time.Time       `json:"to,omitempty"`          // Cận trên (không gồm) của khoảng đã áp dụng; vắng cùng lúc với From.
	Limit      uint32           `json:"limit,omitempty"`       // Số dòng công khai tối đa của trang.
	agent      uuid.UUID        // AgentID đã phân tích, cho đường đọc kho; uuid.Nil khi không lọc.
	after      eventread.Cursor // Mốc trang đã kiểm, không vào bằng chứng bộ lọc.
	EventIDs   []string         `json:"event_ids,omitempty"` // Các ID đọc theo refs, để kiểm toán biết sự kiện nào được xem.
	refs       []eventread.Ref  // ID kèm giờ phát sinh đã kiểm, cho đường đọc kho.
	eventTime  time.Time        // Giờ phát sinh đi kèm EventID; rỗng thì kho phải tìm ID trong cả bảng.
}

// pageCursor mang khoá sắp xếp và khoảng gốc để trang sau giữ mặc định 24h.
// Console nhận cursor dạng base64 URL của JSON này và gửi lại nguyên văn;
// newReadQuery kiểm lại mọi trường vì cursor đi qua tay người dùng.
type pageCursor struct {
	TimeMS  int64  `json:"t"`     // Giờ (theo Basis) của dòng cuối trang trước, mili giây Unix.
	EventID string `json:"id"`    // event_id của dòng cuối trang trước, phá hoà khi cùng giờ.
	FromMS  int64  `json:"from"`  // Cận dưới của khoảng ở trang đầu, mili giây Unix.
	ToMS    int64  `json:"to"`    // Cận trên của khoảng ở trang đầu, để trang sau không trượt theo giờ hiện tại.
	Basis   string `json:"basis"` // "event" hoặc "received"; phải khớp time_basis của yêu cầu.
}

// maxCursorLength là độ dài lớn nhất của cursor nhận từ Console. Một cursor
// hợp lệ (JSON năm trường mã base64) dài khoảng 200 ký tự; trần này chặn
// chuỗi lớn trước khi giải mã base64 và JSON.
const maxCursorLength = 512

// newReadQuery tách loại đọc từ req và dùng now đã chụp cho mặc định. Trả
// InvalidArgument khi thiếu kiểu truy vấn, sai ID, filter, cursor hoặc giới hạn.
func newReadQuery(req *es.ReadEventsRequest, now time.Time) (readQuery, error) {
	var q readQuery
	invalid := status.Error(codes.InvalidArgument, "bộ lọc tra cứu không hợp lệ")
	// Giờ phát sinh chỉ có nghĩa khi đọc một event_id; đi kèm loại khác là gọi sai.
	at := req.GetEventTime()
	if at != nil {
		if _, ok := req.GetQuery().(*es.ReadEventsRequest_EventId); !ok || at.CheckValid() != nil {
			return q, invalid
		}
	}
	switch selection := req.GetQuery().(type) {
	case *es.ReadEventsRequest_EventId:
		if !contract.ValidEventID(selection.EventId) {
			return q, invalid
		}
		q.EventID = selection.EventId
		if at != nil {
			q.eventTime = at.AsTime().UTC().Truncate(time.Millisecond) // Cột kho có độ phân giải mili giây.
		}
		return q, nil
	case *es.ReadEventsRequest_Refs:
		items := selection.Refs.GetItems()
		if len(items) == 0 || len(items) > contract.MaxEventRefs {
			return q, invalid
		}
		for _, item := range items {
			if !contract.ValidEventID(item.GetEventId()) || item.GetTime() == nil || item.GetTime().CheckValid() != nil {
				return q, invalid
			}
			q.EventIDs = append(q.EventIDs, item.GetEventId())
			q.refs = append(q.refs, eventread.Ref{EventID: item.GetEventId(), Time: item.GetTime().AsTime().UTC().Truncate(time.Millisecond)})
		}
		return q, nil
	case *es.ReadEventsRequest_LastIngestAgentId:
		id, err := uuid.Parse(selection.LastIngestAgentId)
		if err != nil || id == uuid.Nil {
			return q, invalid
		}
		q.LastIngest, q.AgentID, q.agent = true, id.String(), id
		return q, nil
	case *es.ReadEventsRequest_Filters:
		// Đi tiếp sau switch để kiểm bộ lọc danh sách.
	default:
		return q, invalid
	}

	f := req.GetFilters()
	cursor := f.GetCursor()
	var page pageCursor
	var kept *timeRange
	if cursor != "" {
		if err := decodeCursor(cursor, &page); err != nil || !contract.ValidEventID(page.EventID) {
			return q, invalid
		}
		kept = &timeRange{fromMS: page.FromMS, toMS: page.ToMS}
	}
	q, err := filterQuery(f, now, kept)
	if err != nil {
		return q, err
	}
	if cursor != "" {
		if page.Basis != q.TimeBasis || page.TimeMS < page.FromMS || page.TimeMS >= page.ToMS {
			return q, invalid
		}
		q.after = eventread.Cursor{Time: time.UnixMilli(page.TimeMS), EventID: page.EventID}
	}
	return q, nil
}

// decodeCursor giải cursor base64 URL của JSON vào out. Cursor đi qua tay người dùng,
// nên bên gọi còn phải kiểm từng trường. Lỗi khi chuỗi quá dài hoặc không giải được.
func decodeCursor(cursor string, out any) error {
	if len(cursor) > maxCursorLength {
		return errors.New("cursor quá dài")
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// listFilters là các bộ lọc chung của danh sách (EventFilters) và tìm (SearchEventsRequest).
type listFilters interface {
	GetAgentId() string
	GetClassUid() uint32
	GetTimeBasis() string
	GetFrom() *timestamppb.Timestamp
	GetTo() *timestamppb.Timestamp
	GetLimit() uint32
}

// timeRange là khoảng giờ mà cursor giữ từ trang đầu, mili giây Unix.
type timeRange struct{ fromMS, toMS int64 }

// filterQuery kiểm các bộ lọc chung và chốt khoảng giờ: cận bỏ trống lấy của cursor
// (kept, nil ở trang đầu), rồi tới mặc định 24 giờ tính từ now. Cận ghi rõ phải trùng
// khoảng của cursor. Trả InvalidArgument khi một bộ lọc sai.
func filterQuery(f listFilters, now time.Time, kept *timeRange) (readQuery, error) {
	var q readQuery
	invalid := status.Error(codes.InvalidArgument, "bộ lọc tra cứu không hợp lệ")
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
		q.AgentID, q.agent = id.String(), id
	}

	to := now
	if t := f.GetTo(); t != nil {
		if !validReadTime(t) {
			return q, invalid
		}
		to = t.AsTime()
	}
	if f.GetTo() == nil && kept != nil {
		to = time.UnixMilli(kept.toMS).UTC()
	}
	from := to.Add(-contract.DefaultRange)
	switch {
	case f.GetFrom() != nil:
		if !validReadTime(f.GetFrom()) {
			return q, invalid
		}
		from = f.GetFrom().AsTime()
	case kept != nil:
		from = time.UnixMilli(kept.fromMS).UTC()
	}
	if !validReadTime(timestamppb.New(from)) || !validReadTime(timestamppb.New(to)) || !from.Before(to) {
		return q, invalid
	}
	if to.Sub(from) > contract.MaxRange {
		return q, rpcerr.New(codes.InvalidArgument, contract.Domain, contract.RangeLimitReason, "vượt giới hạn 30 ngày")
	}
	if kept != nil && (kept.fromMS != from.UnixMilli() || kept.toMS != to.UnixMilli()) {
		return q, invalid
	}
	q.From, q.To = &from, &to
	return q, nil
}

// encodeCursor mã hoá mốc next của trang vừa đọc cùng khoảng giờ của q thành
// chuỗi Console gửi lại ở trang sau. Lỗi chỉ xảy ra khi JSON không mã hoá được.
func (q readQuery) encodeCursor(next eventread.Cursor) (string, error) {
	raw, err := json.Marshal(pageCursor{
		TimeMS: next.Time.UnixMilli(), EventID: next.EventID, // Khoá cuối đã trả.
		Basis: q.TimeBasis, FromMS: q.From.UnixMilli(), ToMS: q.To.UnixMilli(),
	})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// validReadTime kiểm độ phân giải và miền DateTime64 của cận nhận từ RPC/cursor.
func validReadTime(ts *timestamppb.Timestamp) bool {
	t := ts.AsTime()
	return ts.CheckValid() == nil && t.Year() >= 1900 && t.Year() < 2300 && t.Nanosecond()%int(time.Millisecond) == 0
}
