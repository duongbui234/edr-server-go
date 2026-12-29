package detectionengine

// Các RPC của trang IoC (LLD 06.17 mục 3, 7): kiểm người gọi và tham số, đọc tệp CSV,
// gọi sổ và đổi lỗi sang mã gRPC. Không có SQL ở đây.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"math"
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
	"github.com/duongbui234/edr-server-go/internal/iocread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// iocKinds là các loại IoC lọc được, bằng CHECK cột kind.
var iocKinds = map[string]bool{"": true, "sha256": true, "sha1": true, "md5": true, "ip": true}

// ImportIocList kiểm (dry_run) hoặc nhập một tệp CSV hay STIX. Tệp sai trả phản hồi mang
// danh sách lỗi, không phải lỗi gRPC. Lỗi còn lại như khai ở tệp .proto. Lần kiểm không ghi
// kiểm toán; lần nhập bị từ chối thì ghi.
func (s *server) ImportIocList(ctx context.Context, req *dev1.ImportIocListRequest) (*dev1.ImportIocListResponse, error) {
	by, err := s.iocWriter(ctx, req.GetActor(), req.GetRequestId(), ledger.ActionIocImport, !req.GetDryRun())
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
	var (
		file     stixFile       // Tệp CSV chỉ điền phần iocFile.
		problems []iocFileError // Chỗ sai làm cả tệp không nhập được.
		total    int            // Tổng số chỗ sai; CSV trả nhiều nhất 100 nhưng đếm đủ.
		format   string         // Ghi vào kiểm toán.
	)
	switch req.GetFormat() {
	case dev1.IocFileFormat_IOC_FILE_FORMAT_UNSPECIFIED: // Bản cũ không gửi format.
		format = "csv"
		file.iocFile, problems, total = parseIocFile(req.GetContent(), s.now())
	case dev1.IocFileFormat_IOC_FILE_FORMAT_STIX:
		if !s.stixReading.CompareAndSwap(false, true) {
			if !req.GetDryRun() {
				s.refusedIoc(ctx, by, ledger.ActionIocImport, "busy")
			}
			return nil, rpcerr.New(codes.ResourceExhausted, contract.Domain, contract.IocImportBusyReason, "đang đọc một tệp STIX khác")
		}
		defer s.stixReading.Store(false) // Giữ tới hết RPC: các dòng còn nằm trong bộ nhớ khi ghi.
		format = "stix"
		file, problems = parseStixFile(req.GetContent(), s.now())
		total = len(problems)
	default:
		return nil, status.Error(codes.InvalidArgument, "định dạng tệp không hỗ trợ")
	}
	if total > 0 {
		if !req.GetDryRun() {
			s.refusedIoc(ctx, by, ledger.ActionIocImport, "file_invalid")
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
	skipped, counts := map[string]int{}, []*dev1.IocSkipCount(nil) // Cho kiểm toán và cho phản hồi.
	for _, c := range file.Skipped {
		skipped[c.Code] = c.N
		counts = append(counts, &dev1.IocSkipCount{Code: c.Code, Count: uint32(c.N)}) //nolint:gosec // Nhiều nhất 20.000 đối tượng, mỗi cái 1.000 giá trị.
	}
	done, err := s.book.ImportIocList(ctx, s.audit, by, ledger.IocImport{
		List:     name,                            // Tên người dùng đặt.
		File:     req.GetFileName(),               // Để biết đang dùng tệp nào.
		SHA256:   sha256.Sum256(req.GetContent()), // Đối chiếu được với tệp gốc.
		Rows:     rows,                            // Nội dung mới của danh sách.
		Revision: int(req.GetExpectedRevision()),  // Chống hai người đè nhau.
		DryRun:   req.GetDryRun(),                 // Chỉ kiểm.
		ByName:   req.GetActor().GetUsername(),    // Hiện ở trang IoC.
		Format:   format,                          // csv hoặc stix.
		Skipped:  skipped,                         // Rỗng thì không vào kiểm toán.
	})
	if err != nil {
		return nil, s.iocFailure(ctx, by, ledger.ActionIocImport, !req.GetDryRun(), err)
	}
	out := &dev1.ImportIocListResponse{
		Committed: !req.GetDryRun(),
		Summary: &dev1.IocImportSummary{
			Added: int32(done.Added), Kept: int32(done.Kept), Removed: int32(done.Removed), Revived: int32(done.Revived), //nolint:gosec // Không quá số dòng của danh sách.
			Duplicated: int32(file.Duplicated), Expired: int32(file.Expired), Excluded: int32(done.Excluded), //nolint:gosec // Không quá 10.000.
			ActiveTotal: int32(done.Active), IgnoredColumns: file.Ignored, //nolint:gosec // Không quá MaxActiveIocs.
			Indicators: int32(file.Indicators), OtherObjects: int32(file.Others), Skipped: counts, //nolint:gosec // Không quá 20.000 đối tượng.
		},
	}
	for _, x := range file.Examples { // Chỗ bỏ qua đầu tiên, để người nhập tìm lại trong tệp.
		out.SkippedExamples = append(out.SkippedExamples, &dev1.IocFileError{Line: int32(x.Position), Code: x.Code, Value: x.Pattern}) //nolint:gosec // Không quá 20.000.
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
// metadata. record: ghi kiểm toán action khi vai trò không được làm; false với lần kiểm
// tệp, vì nó không định đổi gì. Trả PERMISSION_DENIED.
func (s *server) iocWriter(ctx context.Context, actor *am.AdminActor, request, action string, record bool) (ledger.Author, error) {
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
		if record {
			s.refusedIoc(ctx, by, action, "forbidden")
		}
		return ledger.Author{}, status.Error(codes.PermissionDenied, "vai trò này không được đổi danh sách IoC")
	}
	return by, nil
}

// refusedIoc ghi một thao tác bị từ chối. Không ghi được thì vẫn từ chối: Recorder đã ghi
// log và số đo.
func (s *server) refusedIoc(ctx context.Context, by ledger.Author, action, reason string) {
	_ = s.book.RefusedIoc(ctx, s.audit, by, action, reason)
}

// iocFailure đổi lỗi ghi danh sách sang lỗi gRPC. record: ghi kiểm toán action bị từ chối
// (false với lần kiểm tệp). Lỗi hạ tầng chỉ vào log.
func (s *server) iocFailure(ctx context.Context, by ledger.Author, action string, record bool, err error) error {
	// refused ghi kiểm toán rồi dựng lỗi gRPC cho một lần bị từ chối.
	refused := func(audited string, code codes.Code, reason, message string) error {
		if record {
			s.refusedIoc(ctx, by, action, audited)
		}
		return rpcerr.New(code, contract.Domain, reason, message)
	}
	switch {
	case errors.Is(err, ledger.ErrIocNotReady):
		return refused("not_ready", codes.Unavailable, contract.IocNotReadyReason, "chưa có luật Đối chiếu IoC")
	case errors.Is(err, ledger.ErrIocListChanged):
		return refused("list_changed", codes.Aborted, contract.IocListChangedReason, "người khác vừa nhập danh sách này")
	case errors.Is(err, ledger.ErrIocNotFound):
		return refused("not_found", codes.NotFound, contract.IocNotFoundReason, "không còn gì để làm với giá trị này")
	case errors.Is(err, ledger.ErrIocListNotFound):
		return refused("not_found", codes.NotFound, contract.IocListNotFoundReason, "không có danh sách này")
	case errors.Is(err, ledger.ErrIocListFromSource):
		return refused("list_from_source", codes.FailedPrecondition, contract.IocListFromSourceReason, "danh sách do một nguồn tin giao")
	case errors.Is(err, ledger.ErrIocExcluded):
		return refused("already_excluded", codes.AlreadyExists, contract.IocAlreadyExcludedReason, "giá trị đã được loại trừ")
	case errors.Is(err, ledger.ErrIocExclusionLimit):
		return refused("limit", codes.FailedPrecondition, contract.IocExclusionLimitReason, "danh sách loại trừ đã đầy")
	case errors.Is(err, audit.ErrWrite):
		return status.Error(codes.Unavailable, "chưa ghi được kiểm toán")
	}
	if limit, ok := errors.AsType[*ledger.IocLimitError](err); ok {
		if record {
			s.refusedIoc(ctx, by, action, "limit")
		}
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
	s.log.ErrorContext(ctx, "không đổi được danh sách IoC", "action", action, "err", err)
	return status.Error(codes.Unavailable, "chưa lưu được thay đổi")
}

// iocValue chuẩn hoá value đúng như khi nhập tệp, để gõ hoa hay dạng IPv4 trong IPv6 vẫn
// trỏ tới cùng một IoC. Trả INVALID_ARGUMENT khi không phải mã băm hay IP dùng được.
func iocValue(raw string) (value, kind string, err error) {
	value, kind, code := iocread.Normalize(strings.TrimSpace(raw))
	if code != "" {
		return "", "", status.Errorf(codes.InvalidArgument, "giá trị IoC không hợp lệ (%s)", code)
	}
	return value, kind, nil
}

// iocReason bỏ khoảng trắng thừa và đòi lý do 1 tới 500 ký tự, không xuống dòng.
func iocReason(raw string) (string, error) {
	reason := strings.TrimSpace(raw)
	if !utf8.ValidString(reason) || !validLabel(reason, contract.MaxIocReason) {
		return "", status.Error(codes.InvalidArgument, "lý do phải có 1 đến 500 ký tự, không xuống dòng")
	}
	return reason, nil
}

// RevokeIoc thu hồi một giá trị ở danh sách nguồn được chỉ, hoặc ở mọi danh sách đang có nó (06.17 mục 23). Lỗi như khai
// ở tệp .proto.
func (s *server) RevokeIoc(ctx context.Context, req *dev1.RevokeIocRequest) (*dev1.RevokeIocResponse, error) {
	by, err := s.iocWriter(ctx, req.GetActor(), req.GetRequestId(), ledger.ActionIocRevoke, true)
	if err != nil {
		return nil, err
	}
	value, _, err := iocValue(req.GetValue())
	if err != nil {
		return nil, err
	}
	reason, err := iocReason(req.GetReason())
	if err != nil {
		return nil, err
	}
	list := uuid.Nil // Bấm từ một cảnh báo: không có dòng nào, nên thu hồi ở mọi danh sách.
	if id := req.GetListId(); id != "" {
		if list, err = uuid.Parse(id); err != nil || list == uuid.Nil {
			return nil, status.Error(codes.InvalidArgument, "ID danh sách không hợp lệ")
		}
	}
	lists, err := s.book.RevokeIoc(ctx, s.audit, by, req.GetActor().GetUsername(), list, value, reason)
	if err != nil {
		return nil, s.iocFailure(ctx, by, ledger.ActionIocRevoke, true, err)
	}
	return &dev1.RevokeIocResponse{Lists: int32(lists)}, nil //nolint:gosec // Số danh sách.
}

// ListIocExclusions trả một trang danh sách loại trừ. Mọi vai trò xem được (ioc.read).
func (s *server) ListIocExclusions(ctx context.Context, req *dev1.ListIocExclusionsRequest) (*dev1.ListIocExclusionsResponse, error) {
	if err := checkActor(req.GetActor()); err != nil {
		return nil, err
	}
	if req.GetLimit() < 0 || req.GetLimit() > contract.MaxIocPage {
		return nil, status.Error(codes.InvalidArgument, "limit ngoài 1 đến 200")
	}
	limit := int(req.GetLimit())
	if limit == 0 {
		limit = contract.DefaultIocPage
	}
	after := ""
	if cursor := req.GetCursor(); cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || !utf8.Valid(raw) || strings.ContainsRune(string(raw), 0) {
			return nil, status.Error(codes.InvalidArgument, "cursor không hợp lệ")
		}
		after = string(raw)
	}
	found, err := s.book.IocExclusions(ctx, after, limit+1) // Thừa một dòng để biết còn trang sau không.
	if err != nil {
		return nil, s.iocReadFailure(ctx, err)
	}
	out := &dev1.ListIocExclusionsResponse{}
	if len(found) > limit {
		found = found[:limit]
		out.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(found[limit-1].Value))
	}
	for _, x := range found {
		out.Exclusions = append(out.Exclusions, publicExclusion(x))
	}
	return out, nil
}

// publicExclusion đổi một dòng loại trừ sang khuôn của gRPC.
func publicExclusion(x ledger.IocExclusion) *dev1.IocExclusion {
	return &dev1.IocExclusion{
		Value: x.Value, Kind: x.Kind, Reason: x.Reason, CreatedBy: x.CreatedBy, CreatedAt: timestamppb.New(x.CreatedAt),
	}
}

// AddIocExclusion loại trừ vĩnh viễn một giá trị. Lỗi như khai ở tệp .proto.
func (s *server) AddIocExclusion(ctx context.Context, req *dev1.AddIocExclusionRequest) (*dev1.AddIocExclusionResponse, error) {
	by, err := s.iocWriter(ctx, req.GetActor(), req.GetRequestId(), ledger.ActionIocExclude, true)
	if err != nil {
		return nil, err
	}
	value, kind, err := iocValue(req.GetValue())
	if err != nil {
		return nil, err
	}
	reason, err := iocReason(req.GetReason())
	if err != nil {
		return nil, err
	}
	added, err := s.book.AddIocExclusion(ctx, s.audit, by, ledger.IocExclusion{
		Value: value, Kind: kind, Reason: reason,
		CreatedBy: req.GetActor().GetUsername(), // Hiện ở trang IoC.
	})
	if err != nil {
		return nil, s.iocFailure(ctx, by, ledger.ActionIocExclude, true, err)
	}
	return &dev1.AddIocExclusionResponse{Exclusion: publicExclusion(added)}, nil
}

// RemoveIocExclusion bỏ loại trừ một giá trị. Lỗi như khai ở tệp .proto.
func (s *server) RemoveIocExclusion(ctx context.Context, req *dev1.RemoveIocExclusionRequest) (*dev1.RemoveIocExclusionResponse, error) {
	by, err := s.iocWriter(ctx, req.GetActor(), req.GetRequestId(), ledger.ActionIocUnexclude, true)
	if err != nil {
		return nil, err
	}
	value, _, err := iocValue(req.GetValue())
	if err != nil {
		return nil, err
	}
	reason, err := iocReason(req.GetReason())
	if err != nil {
		return nil, err
	}
	scan, err := s.book.RemoveIocExclusion(ctx, s.audit, by, value, reason)
	if err != nil {
		return nil, s.iocFailure(ctx, by, ledger.ActionIocUnexclude, true, err)
	}
	out := &dev1.RemoveIocExclusionResponse{}
	if scan != uuid.Nil {
		out.ScanId = scan.String()
	}
	return out, nil
}

// DeleteIocList xoá cả một danh sách. Lỗi như khai ở tệp .proto.
func (s *server) DeleteIocList(ctx context.Context, req *dev1.DeleteIocListRequest) (*dev1.DeleteIocListResponse, error) {
	by, err := s.iocWriter(ctx, req.GetActor(), req.GetRequestId(), ledger.ActionIocDeleteList, true)
	if err != nil {
		return nil, err
	}
	list, err := uuid.Parse(req.GetListId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "ID danh sách không hợp lệ")
	}
	reason, err := iocReason(req.GetReason())
	if err != nil {
		return nil, err
	}
	if err := s.book.DeleteIocList(ctx, s.audit, by, list, int(req.GetExpectedRevision()), reason); err != nil {
		return nil, s.iocFailure(ctx, by, ledger.ActionIocDeleteList, true, err)
	}
	return &dev1.DeleteIocListResponse{}, nil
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
		list := &dev1.IocList{
			ListId: l.ID.String(), Name: l.Name, Revision: int32(l.Revision), FileName: l.File, ImportedBy: l.ImportedBy, //nolint:gosec // Số lần nhập.
			ImportedAt: timestamppb.New(l.ImportedAt), Active: int32(l.Active), Expired: int32(l.Expired), //nolint:gosec // Không quá số dòng của danh sách.
			Revoked: int32(l.Revoked), Excluded: int32(l.Excluded), //nolint:gosec // Như trên.
			// Làm tròn lên: còn vài mili giây cũng là chưa xong.
			RetroRemainingSeconds: int64(math.Ceil(l.RetroRemaining.Seconds())), RetroIncomplete: l.RetroIncomplete,
		}
		if l.Source.Valid {
			list.SourceId = l.Source.UUID.String() // Trang IoC ghi "Nguồn TAXII" và không cho nhập đè hay xoá danh sách này.
		}
		out.Lists = append(out.Lists, list)
	}
	return out, nil
}

// ListIocEntries trả một trang IoC theo bộ lọc. Mọi vai trò xem được (ioc.read).
func (s *server) ListIocEntries(ctx context.Context, req *dev1.ListIocEntriesRequest) (*dev1.ListIocEntriesResponse, error) {
	viewer, err := viewerScope(req.GetActor())
	if err != nil {
		return nil, err
	}
	filter := ledger.IocFilter{
		Kind: req.GetKind(), Viewer: viewer,
		Query: strings.ToLower(strings.TrimSpace(req.GetQ())),
		Value: strings.ToLower(strings.TrimSpace(req.GetValue())),
	}
	filter.State = contract.IocStateName(req.GetState())
	switch {
	case !iocKinds[filter.Kind]:
		return nil, status.Error(codes.InvalidArgument, "loại IoC không hợp lệ")
	case filter.State == "" && req.GetState() != dev1.IocState_IOC_STATE_UNSPECIFIED:
		return nil, status.Error(codes.InvalidArgument, "tình trạng không hợp lệ")
	case utf8.RuneCountInString(filter.Query) > 64 || strings.ContainsRune(filter.Query, 0):
		return nil, status.Error(codes.InvalidArgument, "từ tìm không hợp lệ")
	case utf8.RuneCountInString(filter.Value) > 64 || strings.ContainsRune(filter.Value, 0):
		return nil, status.Error(codes.InvalidArgument, "giá trị không hợp lệ")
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
		if e.Source.Valid {
			entry.SourceId = e.Source.UUID.String()
		}
		if !e.RevokedAt.IsZero() {
			entry.RevokedAt = timestamppb.New(e.RevokedAt)
		}
		if !e.LastMatch.IsZero() {
			entry.LastMatchAt = timestamppb.New(e.LastMatch)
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
