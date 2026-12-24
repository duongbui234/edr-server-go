package detectionengine

// Các RPC của trang IoC (LLD 06.17 mục 3, 7): kiểm người gọi và tham số, đọc tệp CSV,
// gọi sổ và đổi lỗi sang mã gRPC. Không có SQL ở đây.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// iocKinds là các loại IoC lọc được, bằng CHECK cột kind.
var iocKinds = map[string]bool{"": true, "sha256": true, "sha1": true, "md5": true, "ip": true}

// ImportIocList kiểm (dry_run) hoặc nhập một tệp CSV. Tệp sai trả phản hồi mang danh sách
// lỗi, không phải lỗi gRPC. Lỗi còn lại như khai ở tệp .proto. Lần kiểm không ghi kiểm
// toán; lần nhập bị từ chối thì ghi.
func (s *server) ImportIocList(ctx context.Context, req *dev1.ImportIocListRequest) (*dev1.ImportIocListResponse, error) {
	by, err := s.iocWriter(ctx, req.GetActor(), req.GetRequestId(), req.GetDryRun())
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.GetListName())
	if !validLabel(name, contract.MaxIocListName) {
		return nil, status.Error(codes.InvalidArgument, "tên danh sách phải có 1 đến 100 ký tự, không xuống dòng")
	}
	if !validLabel(req.GetFileName(), contract.MaxIocFileName) {
		return nil, status.Error(codes.InvalidArgument, "tên tệp phải có 1 đến 255 ký tự")
	}
	if req.GetExpectedRevision() < 0 {
		return nil, status.Error(codes.InvalidArgument, "số của danh sách không hợp lệ")
	}
	file, problems, total := parseIocFile(req.GetContent(), s.now())
	if total > 0 {
		if !req.GetDryRun() {
			s.refusedIoc(ctx, by, "file_invalid")
		}
		out := &dev1.ImportIocListResponse{ErrorCount: int32(total)} //nolint:gosec // Nhiều nhất bằng số dòng của tệp 3 MiB.
		for _, p := range problems {
			out.Errors = append(out.Errors, &dev1.IocFileError{Line: int32(p.Line), Column: p.Column, Code: p.Code, Value: p.Value}) //nolint:gosec // Số dòng của tệp 3 MiB.
		}
		return out, nil
	}
	rows := make([]ledger.IocRow, len(file.Rows))
	for i, r := range file.Rows {
		rows[i] = ledger.IocRow(r) // Cùng trường, cùng thứ tự.
	}
	done, err := s.book.ImportIocList(ctx, s.audit, by, ledger.IocImport{
		List:     name,                            // Tên người dùng đặt.
		File:     req.GetFileName(),               // Để biết đang dùng tệp nào.
		SHA256:   sha256.Sum256(req.GetContent()), // Đối chiếu được với tệp gốc.
		Rows:     rows,                            // Nội dung mới của danh sách.
		Revision: int(req.GetExpectedRevision()),  // Chống hai người đè nhau.
		DryRun:   req.GetDryRun(),                 // Chỉ kiểm.
		ByName:   req.GetActor().GetUsername(),    // Hiện ở trang IoC.
	})
	if err != nil {
		return nil, s.iocFailure(ctx, by, req.GetDryRun(), err)
	}
	out := &dev1.ImportIocListResponse{
		Committed: !req.GetDryRun(),
		Summary: &dev1.IocImportSummary{
			Added: int32(done.Added), Kept: int32(done.Kept), Removed: int32(done.Removed), Revived: int32(done.Revived), //nolint:gosec // Không quá số dòng của danh sách.
			Duplicated: int32(file.Duplicated), Expired: int32(file.Expired), Excluded: int32(done.Excluded), //nolint:gosec // Không quá 10.000.
			ActiveTotal: int32(done.Active), IgnoredColumns: file.Ignored, //nolint:gosec // Không quá MaxActiveIocs.
		},
	}
	if done.ListID != uuid.Nil {
		out.ListId = done.ListID.String()
	}
	if done.ScanID != uuid.Nil {
		out.ScanId = done.ScanID.String()
	}
	return out, nil
}

// validLabel cho biết s dùng làm tên được: 1 đến limit ký tự, không ký tự điều khiển.
func validLabel(s string, limit int) bool {
	n := utf8.RuneCountInString(s)
	return n >= 1 && n <= limit && !strings.ContainsFunc(s, unicode.IsControl)
}

// iocWriter xác nhận actor được đổi danh sách IoC (ioc.write) và trả người làm. Kiểm lại
// vai trò ở đây dù Identity & Access đã kiểm. requestID rỗng hay sai thì lấy ID trong
// metadata. Trả PERMISSION_DENIED; lần nhập thật bị từ chối được ghi kiểm toán.
func (s *server) iocWriter(ctx context.Context, actor *am.AdminActor, request string, dryRun bool) (ledger.Author, error) {
	if err := checkActor(actor); err != nil {
		return ledger.Author{}, err
	}
	ip, err := netip.ParseAddr(actor.GetIp()) // Đi vào dòng kiểm toán.
	if err != nil || ip.Zone() != "" {
		return ledger.Author{}, status.Error(codes.PermissionDenied, "thiếu địa chỉ của người dùng")
	}
	id, err := uuid.Parse(request)
	if err != nil || id == uuid.Nil {
		id = requestID(ctx)
	}
	by := ledger.Author{UserID: uuid.MustParse(actor.GetUserId()), IP: ip, Request: id} // checkActor đã kiểm UUID.
	if !canWrite(actor.GetRole()) {
		if !dryRun {
			s.refusedIoc(ctx, by, "forbidden")
		}
		return ledger.Author{}, status.Error(codes.PermissionDenied, "vai trò này không được đổi danh sách IoC")
	}
	return by, nil
}

// refusedIoc ghi một lần nhập bị từ chối. Không ghi được thì vẫn từ chối: Recorder đã ghi
// log và số đo.
func (s *server) refusedIoc(ctx context.Context, by ledger.Author, reason string) {
	_ = s.book.RefusedIoc(ctx, s.audit, by, ledger.ActionIocImport, reason)
}

// iocFailure đổi lỗi ghi danh sách sang lỗi gRPC, ghi kiểm toán lần bị từ chối khi không
// phải lần kiểm. Lỗi hạ tầng chỉ vào log.
func (s *server) iocFailure(ctx context.Context, by ledger.Author, dryRun bool, err error) error {
	refused := func(reason string) {
		if !dryRun {
			s.refusedIoc(ctx, by, reason)
		}
	}
	switch {
	case errors.Is(err, ledger.ErrIocNotReady):
		refused("not_ready")
		return rpcerr.New(codes.Unavailable, contract.Domain, contract.IocNotReadyReason, "chưa có luật Đối chiếu IoC")
	case errors.Is(err, ledger.ErrIocListChanged):
		refused("list_changed")
		return rpcerr.New(codes.Aborted, contract.Domain, contract.IocListChangedReason, "người khác vừa nhập danh sách này")
	case errors.Is(err, audit.ErrWrite):
		return status.Error(codes.Unavailable, "chưa ghi được kiểm toán")
	}
	if limit, ok := errors.AsType[*ledger.IocLimitError](err); ok {
		refused("limit")
		base := status.New(codes.FailedPrecondition, "quá trần IoC đang hiệu lực")
		full, detailErr := base.WithDetails(&errdetails.ErrorInfo{
			Reason: contract.IocLimitReason, Domain: contract.Domain,
			Metadata: map[string]string{"active": strconv.Itoa(limit.Active), "adding": strconv.Itoa(limit.Adding)},
		})
		if detailErr != nil { // Chỉ xảy ra khi không tuần tự hoá được detail; vẫn trả đúng mã lỗi.
			return base.Err()
		}
		return full.Err()
	}
	if ctx.Err() != nil {
		return status.FromContextError(ctx.Err()).Err()
	}
	s.log.ErrorContext(ctx, "không nhập được danh sách IoC", "err", err)
	return status.Error(codes.Unavailable, "chưa lưu được danh sách")
}

// ListIocLists trả mọi danh sách IoC. Mọi vai trò xem được (ioc.read).
func (s *server) ListIocLists(ctx context.Context, req *dev1.ListIocListsRequest) (*dev1.ListIocListsResponse, error) {
	if err := checkActor(req.GetActor()); err != nil {
		return nil, err
	}
	lists, err := s.book.IocLists(ctx)
	if err != nil {
		return nil, s.iocReadFailure(ctx, err)
	}
	out := &dev1.ListIocListsResponse{}
	for _, l := range lists {
		out.Lists = append(out.Lists, &dev1.IocList{
			ListId: l.ID.String(), Name: l.Name, Revision: int32(l.Revision), FileName: l.File, ImportedBy: l.ImportedBy, //nolint:gosec // Số lần nhập.
			ImportedAt: timestamppb.New(l.ImportedAt), Active: int32(l.Active), Expired: int32(l.Expired), //nolint:gosec // Không quá số dòng của danh sách.
			Revoked: int32(l.Revoked), Excluded: int32(l.Excluded), //nolint:gosec // Như trên.
		})
	}
	return out, nil
}

// ListIocEntries trả một trang IoC theo bộ lọc. Mọi vai trò xem được (ioc.read).
func (s *server) ListIocEntries(ctx context.Context, req *dev1.ListIocEntriesRequest) (*dev1.ListIocEntriesResponse, error) {
	if err := checkActor(req.GetActor()); err != nil {
		return nil, err
	}
	filter := ledger.IocFilter{Kind: req.GetKind(), Query: strings.ToLower(strings.TrimSpace(req.GetQ()))}
	filter.State = contract.IocStateName(req.GetState())
	switch {
	case !iocKinds[filter.Kind]:
		return nil, status.Error(codes.InvalidArgument, "loại IoC không hợp lệ")
	case filter.State == "" && req.GetState() != dev1.IocState_IOC_STATE_UNSPECIFIED:
		return nil, status.Error(codes.InvalidArgument, "tình trạng không hợp lệ")
	case utf8.RuneCountInString(filter.Query) > 64 || strings.ContainsRune(filter.Query, 0):
		return nil, status.Error(codes.InvalidArgument, "từ tìm không hợp lệ")
	case req.GetLimit() < 0 || req.GetLimit() > contract.MaxIocPage:
		return nil, status.Error(codes.InvalidArgument, "limit ngoài 1 đến 200")
	}
	filter.Limit = int(req.GetLimit())
	if filter.Limit == 0 {
		filter.Limit = contract.DefaultIocPage
	}
	if id := req.GetListId(); id != "" {
		list, err := uuid.Parse(id)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "ID danh sách không hợp lệ")
		}
		filter.List = list
	}
	if cursor := req.GetCursor(); cursor != "" {
		value, list, ok := decodeIocCursor(cursor)
		if !ok {
			return nil, status.Error(codes.InvalidArgument, "cursor không hợp lệ")
		}
		filter.AfterValue, filter.AfterList = value, list
	}
	filter.Limit++ // Đọc thừa một dòng để biết còn trang sau không.
	entries, err := s.book.IocEntries(ctx, filter)
	if err != nil {
		return nil, s.iocReadFailure(ctx, err)
	}
	out := &dev1.ListIocEntriesResponse{}
	if len(entries) == filter.Limit {
		entries = entries[:len(entries)-1]
		last := entries[len(entries)-1]
		out.NextCursor = encodeIocCursor(last.Value, last.List)
	}
	for _, e := range entries {
		entry := &dev1.IocEntry{
			ListId: e.List.String(), ListName: e.ListName, Value: e.Value, Kind: e.Kind, SeverityId: int32(e.Severity), //nolint:gosec // 2 tới 5.
			Description: e.Description, ExpiresAt: timestamppb.New(e.ExpiresAt), AddedAt: timestamppb.New(e.AddedAt),
			State: contract.IocState(e.State), RevokedBy: e.RevokedBy, RevokeReason: e.RevokeReason,
		}
		if !e.RevokedAt.IsZero() {
			entry.RevokedAt = timestamppb.New(e.RevokedAt)
		}
		out.Entries = append(out.Entries, entry)
	}
	return out, nil
}

// iocReadFailure đổi lỗi đọc danh sách IoC sang lỗi gRPC. Lỗi kho chỉ vào log.
func (s *server) iocReadFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return status.FromContextError(ctx.Err()).Err() // Bên gọi huỷ hoặc hết hạn.
	}
	s.log.ErrorContext(ctx, "không đọc được danh sách IoC", "err", err)
	return status.Error(codes.Unavailable, "chưa đọc được danh sách IoC")
}

// encodeIocCursor gói khoá của dòng cuối trang thành chuỗi mờ.
func encodeIocCursor(value string, list uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(value + " " + list.String()))
}

// decodeIocCursor đọc lại cursor do encodeIocCursor tạo. Trả false khi sai khuôn.
func decodeIocCursor(cursor string) (string, uuid.UUID, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return "", uuid.Nil, false
	}
	value, id, ok := strings.Cut(string(raw), " ")
	if !ok || !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		return "", uuid.Nil, false
	}
	list, err := uuid.Parse(id)
	return value, list, err == nil
}
