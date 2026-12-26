package eventsearch

// Bốn RPC của xuất tệp chạy nền (LLD 9.9 mục 8 và 10): tạo, liệt kê, tải và huỷ. Phần
// đọc kho và ghi tệp chạy nền nằm ở export_worker.go.

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/pipe"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// exportOpenIndex là chỉ mục duy nhất giữ "mỗi người một việc chưa xong".
const exportOpenIndex = "export_job_one_open"

// exportColumns là các cột của một việc xuất mà người dùng được thấy, theo đúng thứ tự
// scanExport đọc.
const exportColumns = `job_id, query, range_from, range_to, time_basis, format, state, coalesce(reason, ''), row_count, created_at, expires_at, coalesce(filter_group_id::text, '')`

// scanExport đọc một dòng theo exportColumns; extra nhận thêm các cột đứng sau.
func scanExport(row interface{ Scan(...any) error }, extra ...any) (*es.ExportJob, error) {
	job := &es.ExportJob{}
	var from, to, created time.Time
	var expires sql.NullTime
	err := row.Scan(append([]any{&job.JobId, &job.Query, &from, &to, &job.TimeBasis, &job.Format, &job.State,
		&job.Reason, &job.RowCount, &created, &expires, &job.GroupId}, extra...)...)
	if err != nil {
		return nil, err
	}
	job.From, job.To, job.CreatedAt = timestamppb.New(from), timestamppb.New(to), timestamppb.New(created)
	if expires.Valid {
		job.ExpiresAt = timestamppb.New(expires.Time)
	}
	return job, nil
}

// ExportConfig là phần cấu hình xuất tệp mà cả RPC lẫn worker dùng.
type ExportConfig struct {
	// Holds lấy phạm vi đang bị chặn từ Agent Management, để lúc tải so lại với phạm vi
	// đã dùng khi dựng tệp. Nil thì không cho tải: thà từ chối còn hơn đưa ra dữ liệu có
	// thể vừa bị chặn.
	Holds func(context.Context) (eventread.Holds, error)
	// MaxBytes là trần tổng cỡ sau nén của mọi tệp; 0 là contract.MaxExportBytes.
	MaxBytes int64
	// TTL là thời gian giữ một việc sau khi nó kết thúc; 0 là contract.ExportTTL.
	TTL time.Duration
}

// ServeExports nhận cấu hình xuất tệp. Gọi trước khi mở RPC và trước NewExporter.
func (s *Server) ServeExports(cfg ExportConfig) {
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = contract.MaxExportBytes
	}
	if cfg.TTL <= 0 {
		cfg.TTL = contract.ExportTTL
	}
	s.exports = cfg
}

// lockExportStorage giữ khoá tư vấn chung của kho tệp xuất tới hết giao dịch tx rồi trả
// tổng cỡ sau nén của mọi tệp đang giữ. Tạo việc và ghi mảnh đều đi qua khoá này, nên
// hai bên không cùng thấy còn chỗ cho một chỗ trống. Gọi trước khi khoá dòng việc nào,
// để hai giao dịch không chờ nhau vòng tròn.
func lockExportStorage(ctx context.Context, tx *sql.Tx) (int64, error) {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('edr.export.storage'))`); err != nil {
		return 0, err
	}
	var used int64
	err := tx.QueryRowContext(ctx, `SELECT coalesce(sum(byte_count), 0)::bigint FROM export_job`).Scan(&used)
	return used, err
}

// exportActor kiểm người gọi của một RPC xuất tệp. Trả ID người dùng và IP cho kiểm toán;
// PERMISSION_DENIED, hoặc UNAVAILABLE khi không có PostgreSQL.
func (s *Server) exportActor(actor *am.AdminActor) (uuid.UUID, netip.Addr, error) {
	userID, ip, err := analystActor(actor, "vai trò không được xuất tệp")
	if err != nil {
		return uuid.Nil, netip.Addr{}, err
	}
	if s.db == nil { // NewServer giữ db và audit cùng có hoặc cùng vắng.
		return uuid.Nil, netip.Addr{}, status.Error(codes.Unavailable, "xuất tệp cần PostgreSQL của Event Search")
	}
	return userID, ip, nil
}

// exportDetails là phần details của bản ghi kiểm toán xuất tệp (LLD 9.9 mục 8.4). Không
// có dữ liệu sự kiện.
type exportDetails struct {
	Query     string    `json:"query"`              // Câu của việc xuất; rỗng là mọi sự kiện.
	From      time.Time `json:"from"`               // Cận dưới của khoảng đã chốt.
	To        time.Time `json:"to"`                 // Cận trên, không tính chính nó.
	TimeBasis string    `json:"time_basis"`         // event hoặc received.
	Format    string    `json:"format"`             // csv hoặc jsonl.
	GroupID   string    `json:"group_id,omitempty"` // Nhóm Máy đã chọn, không ghi danh sách đã bung; vắng là không lọc.
	Rows      *int64    `json:"rows,omitempty"`     // Vắng lúc tạo: chưa biết số sự kiện.
}

// exportAudit dựng bản ghi kiểm toán của một lần tạo, tải hay huỷ.
func exportAudit(ctx context.Context, action string, user uuid.UUID, ip netip.Addr, job *es.ExportJob, rows *int64) (audit.Event, error) {
	details, err := json.Marshal(exportDetails{
		Query: job.GetQuery(), From: job.GetFrom().AsTime(), To: job.GetTo().AsTime(),
		TimeBasis: job.GetTimeBasis(), Format: job.GetFormat(), GroupID: job.GetGroupId(), Rows: rows,
	})
	if err != nil {
		return audit.Event{}, fmt.Errorf("mã hoá chi tiết kiểm toán xuất tệp: %w", err)
	}
	return audit.Event{
		EventType: "event_export", ActorType: "user", ActorID: user.String(), ActorIP: ip,
		Action: action, ObjectType: "export", ObjectID: job.GetJobId(),
		Outcome: "success", RequestID: requestID(ctx), Details: details,
	}, nil
}

// exportNeedsEvents là chỗ sai của một câu đếm gửi để xuất, chỉ vào phần stats. Bảng
// đếm có tối đa 1.000 dòng nên chép ngay trên trang được (LLD 9.9 mục 8.3).
func exportNeedsEvents(query string, parsed pipe.Query) []pipe.Problem {
	return []pipe.Problem{parsed.StatsProblem(query, "câu đếm không xuất được ra tệp: bỏ phần stats để xuất sự kiện")}
}

// CreateExport ghi một việc xuất và bằng chứng kiểm toán trong cùng giao dịch. Khoảng
// giờ, câu, phạm vi nhóm và mốc dữ liệu được chốt tại đây, nên tệp không phụ thuộc việc
// chạy sớm hay muộn. Phạm vi nhóm là phạm vi của người tạo đã thu hẹp theo nhóm Máy họ
// chọn; worker và lượt tải chỉ dùng phạm vi đó, không bung lại cây. Lỗi: xem proto.
func (s *Server) CreateExport(ctx context.Context, req *es.CreateExportRequest) (*es.CreateExportResponse, error) {
	now := s.now().UTC().Truncate(time.Millisecond)
	ctx, cancel := context.WithTimeout(ctx, contract.QueryTimeout)
	defer cancel()
	userID, ip, err := s.exportActor(req.GetActor())
	if err != nil {
		return nil, err
	}
	scope, err := readScope(req.GetActor())
	if err != nil {
		return nil, err
	}
	scope, group, err := narrowScope(scope, req)
	if err != nil {
		return nil, err
	}
	if format := req.GetFormat(); format != contract.ExportCSV && format != contract.ExportJSONL {
		return nil, status.Error(codes.InvalidArgument, "định dạng tệp phải là csv hoặc jsonl")
	}
	// Khoảng giờ và mốc thời gian theo đúng luật của lượt tìm.
	filters, err := filterQuery(&es.SearchEventsRequest{From: req.GetFrom(), To: req.GetTo(), TimeBasis: req.GetTimeBasis()}, now, nil)
	if err != nil {
		return nil, err
	}
	query := strings.TrimSpace(req.GetQuery())
	parsed, _, err := compileSearch(query)
	if err != nil {
		return nil, err
	}
	if parsed.GroupBy() != "" {
		return nil, invalidQuery(query, exportNeedsEvents(query, parsed))
	}
	unavailable := status.Error(codes.Unavailable, "chưa tạo được việc xuất")
	inProgress := rpcerr.New(codes.AlreadyExists, contract.Domain, contract.ExportInProgressReason, "còn một việc xuất chưa xong")
	// Người đang có một việc chưa xong được trả lời ngay từ PostgreSQL, không đụng kho: loạt
	// yêu cầu dồn dập không chiếm chỗ truy vấn mà lượt tìm của người khác cần. Chỉ mục duy
	// nhất ở lệnh ghi bên dưới vẫn là chốt chặn khi hai yêu cầu tới cùng lúc.
	var open bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM export_job
		WHERE owner_id = $1 AND state IN ('queued', 'running'))`, userID).Scan(&open); err != nil {
		return nil, unavailable
	}
	if open {
		return nil, inProgress
	}
	horizon, err := s.store.Horizon(ctx) // Mốc dữ liệu theo đồng hồ kho (mục 8.1).
	if err != nil {
		return nil, status.Error(codes.Unavailable, "chưa đọc được kho sự kiện")
	}

	groups := make([]string, 0, len(scope.Groups))
	for _, id := range scope.Groups {
		groups = append(groups, id.String())
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, unavailable
	}
	defer func() { _ = tx.Rollback() }()
	used, err := lockExportStorage(ctx, tx)
	if err != nil {
		return nil, unavailable
	}
	if used >= s.exports.MaxBytes {
		return nil, rpcerr.New(codes.ResourceExhausted, contract.Domain, contract.ExportStorageFullReason, "kho tệp xuất đã đầy")
	}
	job, err := scanExport(tx.QueryRowContext(ctx, `INSERT INTO export_job
		(job_id, owner_id, all_groups, group_ids, query, time_basis, range_from, range_to, format, state, ingest_before, filter_group_id)
		VALUES ($1, $2, $3, $4::uuid[], $5, $6, $7, $8, $9, 'queued', $10, nullif($11, '')::uuid)
		RETURNING `+exportColumns,
		uuid.New(), userID, scope.All, groups, query, filters.TimeBasis, *filters.From, *filters.To, req.GetFormat(), horizon.StoreNow, group))
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" && pgErr.ConstraintName == exportOpenIndex {
		return nil, inProgress
	}
	if err != nil {
		return nil, unavailable
	}
	event, err := exportAudit(ctx, contract.EventsExport, userID, ip, job, nil)
	if err != nil {
		return nil, status.Error(codes.Internal, "không dựng được bản ghi kiểm toán")
	}
	event.OccurredAt = now
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return nil, status.Error(codes.Unavailable, "chưa ghi được kiểm toán sự kiện")
	}
	if err := tx.Commit(); err != nil {
		return nil, unavailable
	}
	return &es.CreateExportResponse{Job: job}, nil
}

// ListExports trả các việc của người gọi chưa hết hạn: đang chờ, đang chạy, hoặc kết
// thúc trong 24 giờ qua.
func (s *Server) ListExports(ctx context.Context, req *es.ListExportsRequest) (*es.ListExportsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, contract.QueryTimeout)
	defer cancel()
	userID, _, err := s.exportActor(req.GetActor())
	if err != nil {
		return nil, err
	}
	current, err := readScope(req.GetActor())
	if err != nil {
		return nil, err
	}
	unavailable := status.Error(codes.Unavailable, "chưa đọc được danh sách việc xuất")
	rows, err := s.db.QueryContext(ctx, `SELECT `+exportColumns+`, all_groups, to_json(group_ids) FROM export_job
		WHERE owner_id = $1 AND (expires_at IS NULL OR expires_at > clock_timestamp())
		ORDER BY created_at DESC, job_id LIMIT $2`, userID, contract.MaxListedExports)
	if err != nil {
		return nil, unavailable
	}
	defer func() { _ = rows.Close() }()
	out := &es.ListExportsResponse{}
	for rows.Next() {
		var all bool
		var groups []byte
		job, err := scanExport(rows, &all, &groups)
		if err != nil {
			return nil, unavailable
		}
		made, err := storedScope(all, groups)
		if err != nil {
			return nil, unavailable
		}
		// Trang tải tệp bằng đường dẫn thường, không đọc được lỗi của lượt tải: nói trước ở
		// đây để nó không đưa ra đường dẫn sẽ bị từ chối.
		if job.GetState() == contract.ExportDone && !scopeCovers(current, made) {
			job.Reason = contract.ExportScopeChangedReason
		}
		out.Items = append(out.Items, job)
	}
	if rows.Err() != nil {
		return nil, unavailable
	}
	return out, nil
}

// CancelExport huỷ một việc chưa xong, hoặc xoá tệp của việc đã xong, theo yêu cầu của
// chính chủ. Đổi trạng thái, xoá mảnh tệp và ghi events.export_cancel trong một giao
// dịch. Việc đã failed hay cancelled không còn gì để huỷ: trả nguyên, không ghi kiểm
// toán. Worker đang làm việc này thấy ở lần ghi kế tiếp (nó chỉ ghi vào việc còn
// running) và bỏ phần vừa đọc. Lỗi: xem proto.
func (s *Server) CancelExport(ctx context.Context, req *es.CancelExportRequest) (*es.CancelExportResponse, error) {
	now := s.now().UTC().Truncate(time.Millisecond)
	ctx, cancel := context.WithTimeout(ctx, contract.QueryTimeout)
	defer cancel()
	userID, ip, err := s.exportActor(req.GetActor())
	if err != nil {
		return nil, err
	}
	// Không nói rõ vì không có, của người khác hay đã hết hạn.
	missing := status.Error(codes.NotFound, "không tìm thấy việc xuất")
	unavailable := status.Error(codes.Unavailable, "chưa huỷ được việc xuất")
	id, err := uuid.Parse(req.GetJobId())
	if err != nil {
		return nil, missing
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, unavailable
	}
	defer func() { _ = tx.Rollback() }()
	// Khoá dòng trước khi xoá mảnh: worker đang ghi lô thì đợi nó xong rồi mới xoá.
	job, err := scanExport(tx.QueryRowContext(ctx, `SELECT `+exportColumns+` FROM export_job
		WHERE job_id = $1 AND owner_id = $2 AND (expires_at IS NULL OR expires_at > clock_timestamp()) FOR UPDATE`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, missing
	}
	if err != nil {
		return nil, unavailable
	}
	if state := job.GetState(); state == contract.ExportFailed || state == contract.ExportCancelled {
		return &es.CancelExportResponse{Job: job}, nil
	}
	// Tệp đã xong giữ nguyên hạn cũ; việc chưa xong lấy hạn từ bây giờ, để lượt dọn xoá
	// được dòng của nó.
	job, err = scanExport(tx.QueryRowContext(ctx, `UPDATE export_job SET state = 'cancelled',
			finished_at = coalesce(finished_at, clock_timestamp()),
			expires_at = coalesce(expires_at, clock_timestamp() + make_interval(secs => $2)),
			claim_id = NULL, claimed_until = NULL, chunk_count = 0, byte_count = 0, resume_time = NULL, resume_event = NULL
		WHERE job_id = $1 RETURNING `+exportColumns, id, s.exports.TTL.Seconds()))
	if err != nil {
		return nil, unavailable
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM export_chunk WHERE job_id = $1`, id); err != nil {
		return nil, unavailable
	}
	rows := job.GetRowCount()
	event, err := exportAudit(ctx, contract.EventsExportCancel, userID, ip, job, &rows)
	if err != nil {
		return nil, status.Error(codes.Internal, "không dựng được bản ghi kiểm toán")
	}
	event.OccurredAt = now
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return nil, status.Error(codes.Unavailable, "chưa ghi được kiểm toán sự kiện")
	}
	if err := tx.Commit(); err != nil {
		return nil, unavailable
	}
	return &es.CancelExportResponse{Job: job}, nil
}

// DownloadExport gửi tệp của một việc đã xong cho chính chủ của nó. Phần đầu mang việc
// (để API Gateway đặt tên và loại tệp), các phần sau mang dữ liệu đã giải nén. Bản ghi
// events.export_download commit trước phần đầu; ghi lỗi thì không gửi gì.
func (s *Server) DownloadExport(req *es.DownloadExportRequest, stream es.EventSearchService_DownloadExportServer) error {
	ctx, cancel := context.WithTimeout(stream.Context(), contract.DownloadTimeout)
	defer cancel()
	userID, ip, err := s.exportActor(req.GetActor())
	if err != nil {
		return err
	}
	// Không nói rõ vì không có, của người khác hay đã hết hạn.
	missing := status.Error(codes.NotFound, "không tìm thấy tệp xuất")
	unavailable := status.Error(codes.Unavailable, "chưa đọc được tệp xuất")
	id, err := uuid.Parse(req.GetJobId())
	if err != nil {
		return missing
	}
	current, err := readScope(req.GetActor())
	if err != nil {
		return err
	}
	var chunks int
	var all bool
	var groups, held []byte
	job, err := scanExport(s.db.QueryRowContext(ctx, `SELECT `+exportColumns+`, chunk_count, all_groups, to_json(group_ids), holds
		FROM export_job WHERE job_id = $1 AND owner_id = $2 AND (expires_at IS NULL OR expires_at > clock_timestamp())`, id, userID),
		&chunks, &all, &groups, &held)
	if errors.Is(err, sql.ErrNoRows) {
		return missing
	}
	if err != nil {
		return unavailable
	}
	if job.GetState() != contract.ExportDone {
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ExportNotReadyReason, "việc xuất chưa có tệp để tải")
	}
	made, err := storedScope(all, groups)
	if err != nil {
		return unavailable
	}
	if !scopeCovers(current, made) {
		return rpcerr.New(codes.PermissionDenied, contract.Domain, contract.ExportScopeChangedReason, "phạm vi nhóm đã hẹp hơn lúc tạo tệp")
	}
	if err := s.checkExportHolds(ctx, id, held); err != nil {
		return err
	}
	rows := job.GetRowCount()
	event, err := exportAudit(ctx, contract.EventsExportDownload, userID, ip, job, &rows)
	if err != nil {
		return status.Error(codes.Internal, "không dựng được bản ghi kiểm toán")
	}
	if err := s.audit.Record(ctx, s.db, event); err != nil {
		return status.Error(codes.Unavailable, "chưa ghi được kiểm toán sự kiện")
	}
	if err := stream.Send(&es.DownloadExportResponse{Job: job}); err != nil {
		return err
	}
	// Đọc từng mảnh một, để bộ nhớ không theo cỡ tệp.
	for seq := 1; seq <= chunks; seq++ {
		var data []byte
		if err := s.db.QueryRowContext(ctx, `SELECT data FROM export_chunk WHERE job_id = $1 AND seq = $2`, id, seq).Scan(&data); err != nil {
			return unavailable // Gồm cả việc bị xoá giữa lúc đang tải.
		}
		if err := sendChunk(data, stream); err != nil {
			return err
		}
	}
	return nil
}

// storedScope đọc phạm vi nhóm đã chốt trong một việc: cột all_groups và group_ids ở
// dạng JSON. Trả lỗi khi cột hỏng.
func storedScope(all bool, groups []byte) (eventread.Scope, error) {
	scope := eventread.Scope{All: all}
	if err := json.Unmarshal(groups, &scope.Groups); err != nil {
		return eventread.Scope{}, fmt.Errorf("đọc phạm vi nhóm đã lưu: %w", err)
	}
	return scope, nil
}

// scopeCovers cho biết người đang có phạm vi current được xem mọi thứ mà phạm vi made
// xem được, tức tệp dựng bằng made không chứa gì ngoài quyền hiện tại.
func scopeCovers(current, made eventread.Scope) bool {
	if current.All {
		return true
	}
	return !made.All && !slices.ContainsFunc(made.Groups, func(group uuid.UUID) bool { return !slices.Contains(current.Groups, group) })
}

// checkExportHolds so phạm vi bị chặn hiện tại với phạm vi đã dùng để dựng tệp (held, cột
// holds của việc id). Có chặn thêm thì tệp có thể chứa dữ liệu vừa bị chặn: xoá tệp, đổi
// việc thành failed/EXPORT_STALE trong một giao dịch và trả FAILED_PRECONDITION. Không
// xoá thì sau khi gỡ chặn tệp đó lại tải được, dù đã từng bị coi là không an toàn. Trả
// UNAVAILABLE khi không hỏi được phạm vi hay không ghi được.
func (s *Server) checkExportHolds(ctx context.Context, id uuid.UUID, held []byte) error {
	unavailable := status.Error(codes.Unavailable, "chưa kiểm được phạm vi bị chặn")
	if s.exports.Holds == nil {
		return unavailable
	}
	var made eventread.Holds // Cột rỗng là chưa chặn gì: mọi khoảng hiện tại đều là chặn thêm.
	if held != nil {
		if err := json.Unmarshal(held, &made); err != nil {
			return unavailable
		}
	}
	current, err := s.exports.Holds(ctx)
	if err != nil {
		return unavailable
	}
	if made.Covers(current) {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return unavailable
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE export_job SET state = 'failed', reason = $2, chunk_count = 0, byte_count = 0
		WHERE job_id = $1 AND state = 'done'`, id, contract.ExportStaleReason); err != nil {
		return unavailable
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM export_chunk WHERE job_id = $1`, id); err != nil {
		return unavailable
	}
	if err := tx.Commit(); err != nil {
		return unavailable
	}
	return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ExportStaleReason, "phạm vi bị chặn đã đổi, tệp đã bị xoá")
}

// sendChunk giải nén một mảnh và gửi theo các phần tối đa MaxDownloadPart. Trả lỗi RPC
// khi mảnh hỏng, hoặc lỗi của luồng.
func sendChunk(data []byte, stream es.EventSearchService_DownloadExportServer) error {
	broken := status.Error(codes.DataLoss, "tệp xuất hỏng")
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return broken
	}
	for {
		part := make([]byte, contract.MaxDownloadPart) // Phần đã đưa vào Send thì không sửa nữa.
		// Không dùng io.ReadFull: nó trả ErrUnexpectedEOF cả khi mảnh bị cụt lẫn khi phần
		// cuối ngắn hơn bộ đệm. gzip chỉ trả EOF khi đã đọc trọn và khớp mã kiểm.
		n, err := 0, error(nil)
		for n < len(part) && err == nil {
			var read int
			read, err = reader.Read(part[n:])
			n += read
		}
		if n > 0 {
			if sendErr := stream.Send(&es.DownloadExportResponse{Data: part[:n]}); sendErr != nil {
				return sendErr
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return broken
		}
	}
}
