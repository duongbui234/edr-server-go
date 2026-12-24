package identityaccess

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

const (
	// auditWindow là khoảng mặc định khi yêu cầu không nêu from.
	auditWindow = 24 * time.Hour
	// auditPageDetailsBudget là tổng số byte details tối đa của một trang. Một
	// trang 200 dòng với bằng chứng lớn có thể vượt giới hạn 4 MiB mặc định của
	// gRPC; chạm mức này thì trang dừng sớm và next_cursor đi tiếp.
	auditPageDetailsBudget = 2 << 20
	// auditStaleAfter: một nơi im, hoặc mốc của nó tụt, quá chừng này là đang trễ.
	// Gấp sáu nhịp gửi mốc 10 giây, đủ cho vài lần gửi lỗi (06.23 mục 8.5).
	auditStaleAfter = 60 * time.Second
)

// auditIdentifier là khuôn của action, object_type và service: mã do server đặt.
// Lọc bằng chuỗi khác khuôn chắc chắn không khớp dòng nào, và bộ lọc được chép
// vào bằng chứng nên không nhận chữ tự do ở những trường này.
var auditIdentifier = regexp.MustCompile(`^[a-z0-9_.-]*$`)

// auditFilter là bộ lọc đã kiểm; trường rỗng là không lọc. Thẻ JSON là khuôn
// của details trong bản ghi audit.read.
type auditFilter struct {
	Actor      string     `json:"actor,omitempty"`       // ID người thực hiện hoặc tên đăng nhập.
	Action     string     `json:"action,omitempty"`      // Hành động.
	ObjectType string     `json:"object_type,omitempty"` // Loại đối tượng.
	ObjectID   string     `json:"object_id,omitempty"`   // ID đối tượng.
	Service    string     `json:"service,omitempty"`     // Nơi ghi.
	Outcome    string     `json:"outcome,omitempty"`     // success hoặc failure.
	From       time.Time  `json:"from"`                  // Cận dưới đã áp dụng, gồm.
	To         *time.Time `json:"to,omitempty"`          // Cận trên, không gồm; nil là không chặn.
}

// auditCursor là khoá (occurred_at, id) của dòng cuối trang trước cùng khoảng
// giờ của trang đầu, để khoảng mặc định không trượt khi tải thêm.
type auditCursor struct {
	from     time.Time  // Cận dưới của trang đầu.
	to       *time.Time // Cận trên của trang đầu, nil là không chặn.
	occurred time.Time  // Giờ của dòng cuối đã trả.
	id       uuid.UUID  // ID của dòng đó, phân biệt các dòng cùng giây.
}

// encode trả cursor mờ base64url; client chỉ chuyển lại, không đọc nội dung.
func (c auditCursor) encode() string {
	to := ""
	if c.to != nil {
		to = c.to.UTC().Format(time.RFC3339Nano)
	}
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join([]string{
		c.from.UTC().Format(time.RFC3339Nano), to, c.occurred.UTC().Format(time.RFC3339Nano), c.id.String(),
	}, "|")))
}

// decodeAuditCursor đọc lại cursor do encode tạo; sai định dạng thì trả false.
func decodeAuditCursor(text string) (auditCursor, bool) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(text)
	if err != nil {
		return auditCursor{}, false
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 4 {
		return auditCursor{}, false
	}
	var out auditCursor
	from, errFrom := time.Parse(time.RFC3339Nano, parts[0])
	occurred, errOccurred := time.Parse(time.RFC3339Nano, parts[2])
	id, errID := uuid.Parse(parts[3])
	if errFrom != nil || errOccurred != nil || errID != nil {
		return auditCursor{}, false
	}
	out.from, out.occurred, out.id = from, occurred, id
	if parts[1] != "" {
		to, err := time.Parse(time.RFC3339Nano, parts[1])
		if err != nil {
			return auditCursor{}, false
		}
		out.to = &to
	}
	return out, true
}

// validAuditText kiểm một trường lọc: UTF-8, không quá dài và không có ký tự
// điều khiển (PostgreSQL không nhận NUL).
func validAuditText(s string) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= contract.MaxAuditFilterLength &&
		!strings.ContainsFunc(s, unicode.IsControl)
}

// newAuditFilter kiểm bộ lọc của yêu cầu. now là giờ server, dùng cho khoảng
// mặc định. Trả false khi một trường sai khuôn hoặc khoảng giờ rỗng.
func newAuditFilter(in *iam.AuditFilter, now time.Time) (auditFilter, bool) {
	f := auditFilter{
		Actor: in.GetActor(), Action: in.GetAction(), ObjectType: in.GetObjectType(),
		ObjectID: in.GetObjectId(), Service: in.GetService(), Outcome: in.GetOutcome(),
	}
	if !validAuditText(f.Actor) || !validAuditText(f.ObjectID) ||
		!validAuditText(f.Action) || !validAuditText(f.ObjectType) || !validAuditText(f.Service) ||
		!auditIdentifier.MatchString(f.Action) || !auditIdentifier.MatchString(f.ObjectType) ||
		!auditIdentifier.MatchString(f.Service) ||
		(f.Outcome != "" && f.Outcome != "success" && f.Outcome != "failure") {
		return auditFilter{}, false
	}
	// Thiếu to thì không chặn trên: bản ghi của máy có đồng hồ chạy nhanh vài
	// giây vẫn hiện (CODING_STANDARDS, "Thời gian giữa nhiều máy").
	end := now
	if in.GetTo() != nil {
		if in.GetTo().CheckValid() != nil {
			return auditFilter{}, false
		}
		to := in.GetTo().AsTime()
		f.To, end = &to, to
	}
	f.From = end.Add(-auditWindow)
	if in.GetFrom() != nil {
		if in.GetFrom().CheckValid() != nil {
			return auditFilter{}, false
		}
		f.From = in.GetFrom().AsTime()
	}
	if f.To != nil && !f.From.Before(*f.To) {
		return auditFilter{}, false
	}
	return f, true
}

// auditReadEvidence là details của bản ghi audit.read và audit.export: bộ lọc đã
// áp dụng và số dòng đã trả, kể cả 0 (06.23 mục 8.7).
type auditReadEvidence struct {
	auditFilter
	Rows int `json:"rows"` // Số dòng của trang này, hoặc của cả tệp xuất.
}

// ListAuditRecords trả một trang của kho gom, mới nhất trước, cho Administrator
// (06.23 mục 8.7), kèm tình trạng của các nơi gửi. Kiểm lại phiên và quyền trong giao dịch, và ghi audit.read
// cùng giao dịch trước khi trả: ghi lỗi thì trả UNAVAILABLE, không dòng nào đi
// ra. Bộ lọc, limit hay cursor sai trả INVALID_REQUEST.
//
// Tham số:
//   - ctx: hạn của RPC.
//   - in:  phiên do API Gateway gửi, bộ lọc, số dòng và cursor từ query HTTPS.
func (s *AuthServer) ListAuditRecords(ctx context.Context, in *iam.ListAuditRecordsRequest) (*iam.ListAuditRecordsResponse, error) {
	limit := int(in.GetLimit())
	if limit == 0 {
		limit = contract.DefaultAuditLimit
	}
	filter, ok := newAuditFilter(in.GetFilter(), s.clock())
	if !ok || limit < 1 || limit > contract.MaxAuditLimit {
		return nil, errInvalidRequest
	}
	var after *auditCursor
	if in.GetCursor() != "" {
		cursor, ok := decodeAuditCursor(in.GetCursor())
		if !ok {
			return nil, errInvalidRequest
		}
		// Khoảng giờ lấy theo trang đầu, bỏ from và to của yêu cầu này.
		filter.From, filter.To, after = cursor.from, cursor.to, &cursor
	}
	var out *iam.ListAuditRecordsResponse
	err := s.run(ctx, in.GetSession(), operation{
		action: contract.AuditReadAction, locks: sessionReadLocks, // Chỉ đọc phiên, như Check của tuyến GET.
		audit: true, eventType: "audit_access", objectType: "audit",
	}, func(tx *sql.Tx, _ *caller, event *audit.Event) error {
		var err error
		if out, err = readAuditPage(ctx, tx, filter, after, limit); err != nil {
			return err
		}
		if out.Sources, out.CompleteUntil, err = readAuditSources(ctx, tx, s.clock()); err != nil {
			return err
		}
		event.Details, err = json.Marshal(auditReadEvidence{auditFilter: filter, Rows: len(out.Items)})
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ExportAuditRecords trả mọi dòng khớp bộ lọc theo lô, mới nhất trước, cho
// Administrator xuất ra tệp (06.23 mục 8.7). Đọc hết và ghi audit.export cùng
// một giao dịch, commit xong mới gửi lô đầu: ghi lỗi thì trả UNAVAILABLE và
// không dòng nào đi ra. Vượt trần trả EXPORT_TOO_LARGE, có bản ghi thất bại.
//
// Tham số:
//   - in:     phiên do API Gateway gửi và bộ lọc trong thân yêu cầu HTTPS.
//   - stream: nơi nhận các lô; hạn của nó do API Gateway đặt.
func (s *AuthServer) ExportAuditRecords(in *iam.ExportAuditRecordsRequest,
	stream grpc.ServerStreamingServer[iam.ExportAuditRecordsResponse]) error {
	ctx := stream.Context()
	filter, ok := newAuditFilter(in.GetFilter(), s.clock())
	if !ok {
		return errInvalidRequest
	}
	var records []*iam.AuditRecord
	err := s.run(ctx, in.GetSession(), operation{
		action: contract.AuditExportAction, locks: sessionReadLocks, // Chỉ đọc phiên.
		audit: true, eventType: "audit_access", objectType: "audit",
	}, func(tx *sql.Tx, _ *caller, event *audit.Event) error {
		var err, encodeErr error
		records, err = readAuditExport(ctx, tx, filter)
		// Đặt trước khi xét lỗi để lần bị từ chối cũng giữ bộ lọc.
		event.Details, encodeErr = json.Marshal(auditReadEvidence{auditFilter: filter, Rows: len(records)})
		if err != nil {
			return err
		}
		return encodeErr
	})
	if err != nil {
		return err
	}
	for _, batch := range auditBatches(records) {
		if err := stream.Send(&iam.ExportAuditRecordsResponse{Items: batch}); err != nil {
			return err // Gateway đã bỏ luồng; lỗi gRPC giữ nguyên.
		}
	}
	return nil
}

// readAuditExport đọc mọi dòng khớp filter. Trả errExportTooLarge khi vượt trần
// số dòng hoặc trần tổng cỡ details, để không xuất tệp cắt bớt.
func readAuditExport(ctx context.Context, tx *sql.Tx, filter auditFilter) ([]*iam.AuditRecord, error) {
	// Lấy dư một dòng để biết đã vượt trần.
	rows, err := queryAudit(ctx, tx, filter, nil, contract.MaxAuditExportRows+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var records []*iam.AuditRecord
	detailsBytes := 0
	for rows.Next() {
		item, _, err := scanAuditRecord(rows)
		if err != nil {
			return nil, err
		}
		detailsBytes += len(item.DetailsJson)
		if len(records) == contract.MaxAuditExportRows || detailsBytes > contract.MaxAuditExportDetails {
			return nil, errExportTooLarge
		}
		records = append(records, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt kho gom kiểm toán: %w", err)
	}
	return records, nil
}

// auditBatches chia records thành các lô gửi đi: tối đa AuditExportBatch dòng, và
// dừng sớm trước khi tổng details của lô quá auditPageDetailsBudget, để mỗi
// message nằm trong giới hạn 4 MiB mặc định của gRPC.
func auditBatches(records []*iam.AuditRecord) [][]*iam.AuditRecord {
	var batches [][]*iam.AuditRecord
	start, size := 0, 0
	for i, record := range records {
		if i > start && (i-start == contract.AuditExportBatch || size+len(record.DetailsJson) > auditPageDetailsBudget) {
			batches = append(batches, records[start:i])
			start, size = i, 0
		}
		size += len(record.DetailsJson)
	}
	if start < len(records) {
		batches = append(batches, records[start:])
	}
	return batches
}

// readAuditSources trả tình trạng của mọi nơi gửi mốc theo thứ tự tên, và mốc
// đầy đủ chung là mốc nhỏ nhất của chúng; mốc chung nil khi còn nơi chưa gửi
// mốc nào (06.23 mục 8.5).
//
// now là giờ của Identity & Access, chỉ so với received_at; độ tụt của mốc so
// hai giờ của database nguồn. Mỗi phép so chỉ dùng một đồng hồ.
func readAuditSources(ctx context.Context, tx *sql.Tx, now time.Time) ([]*iam.AuditSource, *timestamppb.Timestamp, error) {
	rows, err := tx.QueryContext(ctx, `SELECT service, complete_until, as_of, received_at FROM audit_source`)
	if err != nil {
		return nil, nil, fmt.Errorf("đọc mốc đầy đủ: %w", err)
	}
	defer func() { _ = rows.Close() }()
	type mark struct{ complete, asOf, received time.Time }
	marks := map[string]mark{}
	for rows.Next() {
		var service string
		var m mark
		if err := rows.Scan(&service, &m.complete, &m.asOf, &m.received); err != nil {
			return nil, nil, fmt.Errorf("đọc dòng mốc đầy đủ: %w", err)
		}
		marks[service] = m
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("duyệt mốc đầy đủ: %w", err)
	}
	var (
		sources []*iam.AuditSource
		oldest  time.Time // Mốc nhỏ nhất đã thấy.
		missing bool      // Còn nơi chưa gửi mốc nào.
	)
	for _, service := range auditcontract.WatermarkServices() {
		source := &iam.AuditSource{Service: service}
		sources = append(sources, source)
		m, ok := marks[service]
		if !ok {
			missing = true
			continue
		}
		source.CompleteUntil = timestamppb.New(m.complete)
		source.Stale = now.Sub(m.received) > auditStaleAfter || m.asOf.Sub(m.complete) > auditStaleAfter
		if oldest.IsZero() || m.complete.Before(oldest) {
			oldest = m.complete
		}
	}
	if missing {
		return sources, nil, nil
	}
	return sources, timestamppb.New(oldest), nil
}

// queryAudit mở con trỏ đọc tối đa limit dòng khớp filter, mới nhất trước, đứng
// sau vị trí after (nil là từ đầu). Bên gọi đóng rows.
func queryAudit(ctx context.Context, tx *sql.Tx, filter auditFilter, after *auditCursor, limit int) (*sql.Rows, error) {
	// Từ đầu thì gửi NULL cho khoá, nên điều kiện phân trang không lọc gì.
	var afterTime, afterID any
	if after != nil {
		afterTime, afterID = after.occurred, after.id
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT a.id, a.occurred_at, a.service, a.event_type, a.actor_type, a.actor_id, u.username, host(a.actor_ip),
		       a.agent_id::text, a.action, a.object_type, a.object_id, a.outcome, a.reason_code, a.operation_reason,
		       a.request_id, a.details, a.received_at
		FROM audit_archive AS a
		LEFT JOIN iam_users AS u ON a.actor_type = 'user' AND u.id::text = a.actor_id
		WHERE a.occurred_at >= $7
		  AND ($8::timestamptz IS NULL OR a.occurred_at < $8)
		  AND ($1 = '' OR a.actor_id = $1 OR a.actor_id = (SELECT id::text FROM iam_users WHERE username = $1))
		  AND ($2 = '' OR a.action = $2)
		  AND ($3 = '' OR a.object_type = $3)
		  AND ($4 = '' OR a.object_id = $4)
		  AND ($5 = '' OR a.service = $5)
		  AND ($6 = '' OR a.outcome = $6)
		  AND ($9::timestamptz IS NULL OR (a.occurred_at, a.id) < ($9, $10::uuid))
		ORDER BY a.occurred_at DESC, a.id DESC
		LIMIT $11`,
		filter.Actor, filter.Action, filter.ObjectType, filter.ObjectID, filter.Service, filter.Outcome,
		filter.From, filter.To, afterTime, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("đọc kho gom kiểm toán: %w", err)
	}
	return rows, nil
}

// auditKey là vị trí của một dòng trong thứ tự của trang, cho cursor.
type auditKey struct {
	occurred time.Time
	id       uuid.UUID
}

// scanAuditRecord đọc dòng hiện tại của queryAudit thành message trên dây. Cột
// NULL đi ra là chuỗi rỗng.
func scanAuditRecord(rows *sql.Rows) (*iam.AuditRecord, auditKey, error) {
	var (
		key                                   auditKey
		received                              time.Time
		actorID, username, actorIP, agentID   sql.NullString
		objectID, reasonCode, operationReason sql.NullString
		details                               []byte
		item                                  = &iam.AuditRecord{}
	)
	if err := rows.Scan(&key.id, &key.occurred, &item.Service, &item.EventType, &item.ActorType, &actorID, &username,
		&actorIP, &agentID, &item.Action, &item.ObjectType, &objectID, &item.Outcome, &reasonCode,
		&operationReason, &item.RequestId, &details, &received); err != nil {
		return nil, auditKey{}, fmt.Errorf("đọc dòng kho gom: %w", err)
	}
	item.Id, item.OccurredAt, item.ReceivedAt = key.id.String(), timestamppb.New(key.occurred), timestamppb.New(received)
	item.ActorId, item.ActorUsername, item.ActorIp = actorID.String, username.String, actorIP.String
	item.AgentId, item.ObjectId = agentID.String, objectID.String
	item.ReasonCode, item.OperationReason = reasonCode.String, operationReason.String
	item.DetailsJson = string(details)
	return item, key, nil
}

// readAuditPage đọc tối đa limit dòng khớp filter, đứng sau vị trí after (nil ở
// trang đầu). next_cursor được đặt khi còn dòng, kể cả khi trang dừng sớm vì
// bằng chứng lớn.
func readAuditPage(ctx context.Context, tx *sql.Tx, filter auditFilter, after *auditCursor, limit int) (*iam.ListAuditRecordsResponse, error) {
	out := &iam.ListAuditRecordsResponse{}
	// Đếm cả bảng, không theo bộ lọc: bản tin bị từ chối chưa giải mã được thì
	// không biết nó thuộc bộ lọc nào. Đếm trước khi mở con trỏ đọc trang, vì một
	// kết nối không chạy hai câu cùng lúc.
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM audit_archive_reject`).Scan(&out.RejectedCount); err != nil {
		return nil, fmt.Errorf("đếm bản tin kiểm toán bị từ chối: %w", err)
	}
	rows, err := queryAudit(ctx, tx, filter, after, limit+1) // Lấy dư một dòng để biết còn trang sau.
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var last auditCursor
	detailsBytes := 0
	for rows.Next() {
		item, key, err := scanAuditRecord(rows)
		if err != nil {
			return nil, err
		}
		if len(out.Items) == limit || (len(out.Items) > 0 && detailsBytes+len(item.DetailsJson) > auditPageDetailsBudget) {
			out.NextCursor = last.encode()
			break
		}
		detailsBytes += len(item.DetailsJson)
		out.Items = append(out.Items, item)
		last = auditCursor{from: filter.From, to: filter.To, occurred: key.occurred, id: key.id}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt kho gom kiểm toán: %w", err)
	}
	return out, nil
}
