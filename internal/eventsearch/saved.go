package eventsearch

// Truy vấn đã lưu (LLD 9.9 mục 7): câu tìm người dùng giữ lại để chạy lại, riêng hoặc
// chia sẻ cho cả đội. Lưu trong PostgreSQL của Event Search, nên cần bật kiểm toán. Mỗi
// lần tạo, sửa, xoá ghi kiểm toán trong cùng giao dịch.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/pipe"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Hành động kiểm toán của truy vấn đã lưu. Chia sẻ và bỏ chia sẻ là một lần sửa; bản
// ghi mang cờ shared sau khi sửa.
const (
	savedCreate = "saved_query.create"
	savedUpdate = "saved_query.update"
	savedDelete = "saved_query.delete"
)

// maxListBytes là trần byte chữ của một phản hồi danh sách, chừa chỗ dưới trần 4 MiB
// của một message gRPC. Truy vấn của chính người xem luôn được gửi: 100 câu dài nhất vẫn
// dưới trần.
const maxListBytes = 7 << 19 // 3,5 MiB.

// savedColumns là các cột đọc ra của một truy vấn, đúng thứ tự của scanSaved.
const savedColumns = "query_id, owner_id, owner_name, name, query, range_seconds, time_basis, shared, version, updated_at"

// ListSavedQueries trả truy vấn của actor rồi truy vấn người khác chia sẻ. Danh sách quá
// lớn thì cắt bớt phần của người khác và đặt truncated. Lỗi PermissionDenied, hoặc
// Unavailable khi không đọc được PostgreSQL.
func (s *Server) ListSavedQueries(ctx context.Context, req *es.ListSavedQueriesRequest) (*es.ListSavedQueriesResponse, error) {
	userID, _, err := verifiedActor(req.GetActor())
	if err != nil {
		return nil, err
	}
	if s.db == nil {
		return nil, errNoDatabase()
	}
	ctx, cancel := context.WithTimeout(ctx, contract.QueryTimeout)
	defer cancel()
	// $1 là người xem: chỉ truy vấn của họ hoặc đã chia sẻ. Của họ đứng trước để phần bị
	// cắt khi quá lớn luôn là của người khác.
	rows, err := s.db.QueryContext(ctx, "SELECT "+savedColumns+" FROM saved_query WHERE owner_id = $1 OR shared "+
		"ORDER BY owner_id = $1 DESC, lower(name), query_id", userID)
	if err != nil {
		return nil, errSavedStore()
	}
	defer func() { _ = rows.Close() }()
	out := &es.ListSavedQueriesResponse{}
	size := 0
	for rows.Next() {
		item, err := scanSaved(rows)
		if err != nil {
			return nil, errSavedStore()
		}
		size += len(item.GetName()) + len(item.GetQuery()) + len(item.GetOwnerName())
		if size > maxListBytes && item.GetOwnerId() != userID.String() {
			out.Truncated = true
			break
		}
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, errSavedStore()
	}
	return out, nil
}

// SaveQuery lưu mới khi query_id rỗng, ngược lại sửa truy vấn đó. Trả truy vấn sau khi
// lưu. Lỗi theo mô tả của RPC trong event_search.proto.
func (s *Server) SaveQuery(ctx context.Context, req *es.SaveQueryRequest) (*es.SaveQueryResponse, error) {
	userID, ip, err := s.savedWriter(req.GetActor())
	if err != nil {
		return nil, err
	}
	draft, err := newSavedDraft(req)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, contract.QueryTimeout)
	defer cancel()

	var saved *es.SavedQuery
	action := savedUpdate
	err = s.savedTx(ctx, func(tx *sql.Tx) error {
		if req.GetQueryId() == "" {
			action = savedCreate
			saved, err = insertSaved(ctx, tx, userID, req.GetActor().GetUsername(), draft)
		} else {
			saved, err = updateSaved(ctx, tx, userID, req.GetActor().GetRole(), req.GetQueryId(), req.GetVersion(), draft)
		}
		if err != nil {
			return err
		}
		return s.auditSaved(ctx, tx, userID, ip, action, saved)
	})
	if err != nil {
		return nil, err
	}
	return &es.SaveQueryResponse{Saved: saved}, nil
}

// DeleteSavedQuery xoá truy vấn query_id nếu actor được phép và version còn đúng. Lỗi như
// SaveQuery.
func (s *Server) DeleteSavedQuery(ctx context.Context, req *es.DeleteSavedQueryRequest) (*es.DeleteSavedQueryResponse, error) {
	userID, ip, err := s.savedWriter(req.GetActor())
	if err != nil {
		return nil, err
	}
	if uuid.Validate(req.GetQueryId()) != nil || req.GetVersion() == 0 {
		return nil, errSavedInvalid()
	}
	ctx, cancel := context.WithTimeout(ctx, contract.QueryTimeout)
	defer cancel()
	err = s.savedTx(ctx, func(tx *sql.Tx) error {
		current, err := lockSaved(ctx, tx, userID, req.GetActor().GetRole(), req.GetQueryId(), req.GetVersion())
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM saved_query WHERE query_id = $1", req.GetQueryId()); err != nil {
			return errSavedStore()
		}
		return s.auditSaved(ctx, tx, userID, ip, savedDelete, current)
	})
	if err != nil {
		return nil, err
	}
	return &es.DeleteSavedQueryResponse{}, nil
}

// analystActor kiểm danh tính và nhận chỉ Administrator hay SOC Analyst, hai vai trò được
// lưu truy vấn và xuất tệp (LLD 9.9 mục 10). API Gateway đã kiểm quyền của tuyến; kiểm lại
// vai trò ở đây để một Gateway định tuyến nhầm không mở đường cho Read-only. denied là câu
// trả cho người bị từ chối.
func analystActor(actor *am.AdminActor, denied string) (uuid.UUID, netip.Addr, error) {
	userID, ip, err := verifiedActor(actor)
	if err != nil {
		return uuid.Nil, netip.Addr{}, err
	}
	if role := actor.GetRole(); role != auth.RoleAdministrator && role != auth.RoleSOCAnalyst {
		return uuid.Nil, netip.Addr{}, status.Error(codes.PermissionDenied, denied)
	}
	return userID, ip, nil
}

// savedWriter kiểm danh tính, quyền ghi và có PostgreSQL.
func (s *Server) savedWriter(actor *am.AdminActor) (uuid.UUID, netip.Addr, error) {
	userID, ip, err := analystActor(actor, "vai trò không được lưu truy vấn")
	if err != nil {
		return uuid.Nil, netip.Addr{}, err
	}
	if s.db == nil {
		return uuid.Nil, netip.Addr{}, errNoDatabase()
	}
	return userID, ip, nil
}

// savedDraft là nội dung đã kiểm của một lần lưu.
type savedDraft struct {
	name, query, basis string
	rangeSeconds       int64
	shared             bool
}

// newSavedDraft kiểm tên, khoảng giờ, mốc thời gian, ID và câu truy vấn. Câu phải dịch
// được theo cú pháp của trang Sự kiện. Trả InvalidArgument; câu sai thì kèm chỗ sai.
func newSavedDraft(req *es.SaveQueryRequest) (savedDraft, error) {
	d := savedDraft{
		name: strings.TrimSpace(req.GetName()), query: req.GetQuery(), basis: req.GetTimeBasis(),
		rangeSeconds: int64(req.GetRangeSeconds()), shared: req.GetShared(),
	}
	if req.GetQueryId() != "" && (uuid.Validate(req.GetQueryId()) != nil || req.GetVersion() == 0) {
		return savedDraft{}, errSavedInvalid()
	}
	if !utf8.ValidString(d.name) || d.name == "" || utf8.RuneCountInString(d.name) > contract.MaxSavedQueryName ||
		strings.ContainsFunc(d.name, unicode.IsControl) { // NUL không lưu được; xuống dòng làm rối danh sách.
		return savedDraft{}, errSavedInvalid()
	}
	span := time.Duration(d.rangeSeconds) * time.Second
	if span < contract.MinSavedRange || span > contract.MaxSavedRange || (d.basis != "event" && d.basis != "received") {
		return savedDraft{}, errSavedInvalid()
	}
	if strings.TrimSpace(d.query) == "" {
		return savedDraft{}, invalidQuery(d.query, []pipe.Problem{{Code: pipe.CodeQueryEmpty, Message: "cần ít nhất một điều kiện"}})
	}
	parsed, _, err := compileSearch(d.query)
	if err != nil {
		return savedDraft{}, err
	}
	if parsed.GroupBy() != "" && d.basis == "received" {
		return savedDraft{}, statsNeedsOccurred(d.query, parsed)
	}
	return d, nil
}

// savedTx chạy work trong một giao dịch và commit khi work thành công. Lỗi của work được
// trả nguyên; lỗi mở hay commit thành Unavailable.
func (s *Server) savedTx(ctx context.Context, work func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return errSavedStore()
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi đã commit.
	if err := work(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return errSavedStore()
	}
	return nil
}

// insertSaved thêm một truy vấn của owner. Khoá tư vấn theo người giữ phép đếm và phép
// chèn liền nhau, để hai yêu cầu đồng thời không cùng lọt qua trần MaxSavedQueries.
func insertSaved(ctx context.Context, tx *sql.Tx, owner uuid.UUID, ownerName string, d savedDraft) (*es.SavedQuery, error) {
	// Hai khoá số nguyên: không trùng không gian khoá một số của trình chạy migration.
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext('saved_query'), hashtext($1))", owner.String()); err != nil {
		return nil, errSavedStore()
	}
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM saved_query WHERE owner_id = $1", owner).Scan(&count); err != nil {
		return nil, errSavedStore()
	}
	if count >= contract.MaxSavedQueries {
		return nil, rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.SavedQueryLimitReason, "đã đủ số truy vấn đã lưu")
	}
	saved, err := scanSaved(tx.QueryRowContext(ctx, "INSERT INTO saved_query "+
		"(query_id, owner_id, owner_name, name, query, range_seconds, time_basis, shared) "+
		"VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING "+savedColumns,
		uuid.New(), owner, ownerName, d.name, d.query, d.rangeSeconds, d.basis, d.shared))
	if err != nil {
		return nil, savedWriteError(err)
	}
	return saved, nil
}

// updateSaved ghi đè nội dung truy vấn id và tăng số bản. Chủ và tên chủ giữ nguyên, kể
// cả khi người sửa là Administrator.
func updateSaved(ctx context.Context, tx *sql.Tx, user uuid.UUID, role, id string, version uint32, d savedDraft) (*es.SavedQuery, error) {
	if _, err := lockSaved(ctx, tx, user, role, id, version); err != nil {
		return nil, err
	}
	saved, err := scanSaved(tx.QueryRowContext(ctx, "UPDATE saved_query SET name = $2, query = $3, range_seconds = $4, "+
		"time_basis = $5, shared = $6, version = version + 1, updated_at = now() WHERE query_id = $1 RETURNING "+savedColumns,
		id, d.name, d.query, d.rangeSeconds, d.basis, d.shared))
	if err != nil {
		return nil, savedWriteError(err)
	}
	return saved, nil
}

// lockSaved khoá dòng của truy vấn id tới hết giao dịch và kiểm user được sửa nó ở đúng
// version. Truy vấn riêng của người khác trả NotFound như không tồn tại, kể cả với
// Administrator; truy vấn chia sẻ chỉ chủ hoặc Administrator sửa, xoá.
func lockSaved(ctx context.Context, tx *sql.Tx, user uuid.UUID, role, id string, version uint32) (*es.SavedQuery, error) {
	current, err := scanSaved(tx.QueryRowContext(ctx, "SELECT "+savedColumns+" FROM saved_query WHERE query_id = $1 FOR UPDATE", id))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, errSavedStore()
	}
	mine := current.GetOwnerId() == user.String()
	switch {
	case err != nil || (!mine && !current.GetShared()):
		return nil, status.Error(codes.NotFound, "không có truy vấn đã lưu")
	case !mine && role != auth.RoleAdministrator:
		return nil, status.Error(codes.PermissionDenied, "chỉ người lưu hoặc Administrator được sửa")
	case current.GetVersion() != version:
		return nil, rpcerr.New(codes.Aborted, contract.Domain, contract.SavedQueryChangedReason, "truy vấn vừa được sửa")
	}
	return current, nil
}

// scanSaved đọc một dòng theo thứ tự savedColumns. row là *sql.Row hoặc *sql.Rows.
func scanSaved(row interface{ Scan(...any) error }) (*es.SavedQuery, error) {
	q := &es.SavedQuery{}
	var updated time.Time
	if err := row.Scan(&q.QueryId, &q.OwnerId, &q.OwnerName, &q.Name, &q.Query,
		&q.RangeSeconds, &q.TimeBasis, &q.Shared, &q.Version, &updated); err != nil {
		return nil, err
	}
	q.UpdatedAt = timestamppb.New(updated)
	return q, nil
}

// savedWriteError đổi lỗi ghi: trùng tên của cùng người thành ALREADY_EXISTS, còn lại
// thành UNAVAILABLE.
func savedWriteError(err error) error {
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "23505" && pg.ConstraintName == "saved_query_owner_name" {
		return rpcerr.New(codes.AlreadyExists, contract.Domain, contract.SavedQueryNameReason, "đã có truy vấn cùng tên")
	}
	return errSavedStore()
}

// auditSaved ghi ai làm gì với truy vấn saved, trong giao dịch của chính việc đó: không
// ghi được thì việc đó cũng không xảy ra.
func (s *Server) auditSaved(ctx context.Context, tx *sql.Tx, user uuid.UUID, ip netip.Addr, action string, saved *es.SavedQuery) error {
	details, err := json.Marshal(map[string]any{
		"name": saved.GetName(), "query": saved.GetQuery(), "range_seconds": saved.GetRangeSeconds(),
		"time_basis": saved.GetTimeBasis(), "shared": saved.GetShared(), "version": saved.GetVersion(),
		"owner_id": saved.GetOwnerId(), // Administrator sửa truy vấn của người khác thì vẫn biết của ai.
	})
	if err != nil {
		return errSavedStore()
	}
	err = s.audit.Write(ctx, tx, audit.Event{
		OccurredAt: s.now().UTC().Truncate(time.Millisecond), EventType: "saved_query_change",
		ActorType: "user", ActorID: user.String(), ActorIP: ip,
		Action: action, ObjectType: "saved_query", ObjectID: saved.GetQueryId(),
		Outcome: "success", RequestID: requestID(ctx), Details: details,
	})
	if err != nil {
		return status.Error(codes.Unavailable, "chưa ghi được kiểm toán truy vấn đã lưu")
	}
	return nil
}

// errNoDatabase: Event Search chạy với kiểm toán tắt nên không có PostgreSQL.
func errNoDatabase() error {
	return status.Error(codes.Unavailable, "truy vấn đã lưu cần PostgreSQL của Event Search")
}

// errSavedStore: PostgreSQL không đọc hay ghi được. Chi tiết nằm trong log của database.
func errSavedStore() error {
	return status.Error(codes.Unavailable, "chưa đọc ghi được truy vấn đã lưu")
}

// errSavedInvalid: tên, khoảng giờ, mốc thời gian, ID hay số bản sai khuôn.
func errSavedInvalid() error {
	return status.Error(codes.InvalidArgument, "truy vấn đã lưu không hợp lệ")
}
