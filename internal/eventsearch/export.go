package eventsearch

// Ba RPC của xuất tệp chạy nền (LLD 9.9 mục 8 và 10): tạo, liệt kê và tải. Phần đọc
// kho và ghi tệp chạy nền nằm ở export_worker.go.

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
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/pipe"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// exportOpenIndex là chỉ mục duy nhất giữ "mỗi người một việc chưa xong".
const exportOpenIndex = "export_job_one_open"

// exportColumns là các cột của một việc xuất mà người dùng được thấy, theo đúng thứ tự
// scanExport đọc.
const exportColumns = `job_id, query, range_from, range_to, time_basis, format, state, coalesce(reason, ''), row_count, created_at, expires_at`

// scanExport đọc một dòng theo exportColumns; extra nhận thêm các cột đứng sau.
func scanExport(row interface{ Scan(...any) error }, extra ...any) (*es.ExportJob, error) {
	job := &es.ExportJob{}
	var from, to, created time.Time
	var expires sql.NullTime
	err := row.Scan(append([]any{&job.JobId, &job.Query, &from, &to, &job.TimeBasis, &job.Format, &job.State,
		&job.Reason, &job.RowCount, &created, &expires}, extra...)...)
	if err != nil {
		return nil, err
	}
	job.From, job.To, job.CreatedAt = timestamppb.New(from), timestamppb.New(to), timestamppb.New(created)
	if expires.Valid {
		job.ExpiresAt = timestamppb.New(expires.Time)
	}
	return job, nil
}

// exportActor kiểm người gọi của một RPC xuất tệp. API Gateway đã kiểm quyền
// events.export; kiểm lại vai trò ở đây để một Gateway định tuyến nhầm không mở đường
// cho Read-only. Trả ID người dùng và IP cho kiểm toán; PERMISSION_DENIED, hoặc
// UNAVAILABLE khi không có PostgreSQL.
func (s *Server) exportActor(actor *am.AdminActor) (uuid.UUID, netip.Addr, error) {
	userID, ip, err := verifiedActor(actor)
	if err != nil {
		return uuid.Nil, netip.Addr{}, err
	}
	if role := actor.GetRole(); role != auth.RoleAdministrator && role != auth.RoleSOCAnalyst {
		return uuid.Nil, netip.Addr{}, status.Error(codes.PermissionDenied, "vai trò không được xuất tệp")
	}
	if s.db == nil { // NewServer giữ db và audit cùng có hoặc cùng vắng.
		return uuid.Nil, netip.Addr{}, status.Error(codes.Unavailable, "xuất tệp cần PostgreSQL của Event Search")
	}
	return userID, ip, nil
}

// exportDetails là phần details của bản ghi kiểm toán xuất tệp (LLD 9.9 mục 8.4). Không
// có dữ liệu sự kiện.
type exportDetails struct {
	Query     string    `json:"query"`
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
	TimeBasis string    `json:"time_basis"`
	Format    string    `json:"format"`
	Rows      *int64    `json:"rows,omitempty"` // Vắng lúc tạo: chưa biết số sự kiện.
}

// exportAudit dựng bản ghi kiểm toán của một lần tạo hay tải tệp.
func exportAudit(ctx context.Context, action string, user uuid.UUID, ip netip.Addr, job *es.ExportJob, rows *int64) (audit.Event, error) {
	details, err := json.Marshal(exportDetails{
		Query: job.GetQuery(), From: job.GetFrom().AsTime(), To: job.GetTo().AsTime(),
		TimeBasis: job.GetTimeBasis(), Format: job.GetFormat(), Rows: rows,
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
// chạy sớm hay muộn. Lỗi: xem proto.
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
	horizon, err := s.store.Horizon(ctx) // Mốc dữ liệu theo đồng hồ kho (mục 8.1).
	if err != nil {
		return nil, status.Error(codes.Unavailable, "chưa đọc được kho sự kiện")
	}

	groups := make([]string, 0, len(scope.Groups))
	for _, id := range scope.Groups {
		groups = append(groups, id.String())
	}
	unavailable := status.Error(codes.Unavailable, "chưa tạo được việc xuất")
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, unavailable
	}
	defer func() { _ = tx.Rollback() }()
	job, err := scanExport(tx.QueryRowContext(ctx, `INSERT INTO export_job
		(job_id, owner_id, all_groups, group_ids, query, time_basis, range_from, range_to, format, state, ingest_before)
		VALUES ($1, $2, $3, $4::uuid[], $5, $6, $7, $8, $9, 'queued', $10)
		RETURNING `+exportColumns,
		uuid.New(), userID, scope.All, groups, query, filters.TimeBasis, *filters.From, *filters.To, req.GetFormat(), horizon.StoreNow))
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" && pgErr.ConstraintName == exportOpenIndex {
		return nil, rpcerr.New(codes.AlreadyExists, contract.Domain, contract.ExportInProgressReason, "còn một việc xuất chưa xong")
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
	unavailable := status.Error(codes.Unavailable, "chưa đọc được danh sách việc xuất")
	rows, err := s.db.QueryContext(ctx, `SELECT `+exportColumns+` FROM export_job
		WHERE owner_id = $1 AND (expires_at IS NULL OR expires_at > clock_timestamp())
		ORDER BY created_at DESC, job_id LIMIT $2`, userID, contract.MaxListedExports)
	if err != nil {
		return nil, unavailable
	}
	defer func() { _ = rows.Close() }()
	out := &es.ListExportsResponse{}
	for rows.Next() {
		job, err := scanExport(rows)
		if err != nil {
			return nil, unavailable
		}
		out.Items = append(out.Items, job)
	}
	if rows.Err() != nil {
		return nil, unavailable
	}
	return out, nil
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
	var chunks int
	job, err := scanExport(s.db.QueryRowContext(ctx, `SELECT `+exportColumns+`, chunk_count FROM export_job
		WHERE job_id = $1 AND owner_id = $2 AND (expires_at IS NULL OR expires_at > clock_timestamp())`, id, userID), &chunks)
	if errors.Is(err, sql.ErrNoRows) {
		return missing
	}
	if err != nil {
		return unavailable
	}
	if job.GetState() != contract.ExportDone {
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ExportNotReadyReason, "việc xuất chưa có tệp để tải")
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
