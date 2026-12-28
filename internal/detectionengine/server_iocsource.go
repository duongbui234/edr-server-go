package detectionengine

// Hai RPC giao và xoá danh sách IoC của một nguồn tin (06.17 mục 21, 25). Chỉ Integration Service gọi được (rpcPolicy).
// Server kiểm lại toàn bộ nội dung trước khi mở giao dịch: một giá trị sai là lỗi phần mềm ở bên giao, nên cả lần giao
// bị từ chối để lỗi đó thấy được. Không có SQL ở đây.

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc"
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

// ApplySourceIocList nhận một lần giao trọn danh sách của một nguồn: tin header rồi các chunk. Trả các mã lỗi ghi ở
// proto; lỗi nào thì danh sách giữ nguyên.
func (s *server) ApplySourceIocList(stream grpc.ClientStreamingServer[dev1.ApplySourceIocListRequest, dev1.ApplySourceIocListResponse]) error {
	ctx := stream.Context()
	delivery, actor, err := readSourceDelivery(ctx, stream.Recv)
	if err != nil {
		return err
	}
	started := s.now() // Số đo tính từ lúc mở tới lúc commit giao dịch giao (06.17 mục 28).
	done, err := s.book.ApplySourceIocList(ctx, s.audit, actor, delivery)
	if err != nil {
		return s.sourceFailure(ctx, delivery.Source, err)
	}
	s.applied.Observe(s.now().Sub(started).Seconds())
	s.log.InfoContext(ctx, "đã nhận danh sách của nguồn IoC", "source_id", delivery.Source, "delivered", len(delivery.Values),
		"restore_only", delivery.RestoreOnly, "truncated", delivery.Truncated, "held", done.Held, "added", done.Added, "removed", done.Removed, "dropped", done.Dropped)
	out := &dev1.ApplySourceIocListResponse{
		Held:        done.Held,                     // Danh sách đang bị giữ.
		Current:     sourceCount(done.Current),     // Đang đối chiếu trước lần giao.
		WouldRemove: sourceCount(done.WouldRemove), // Sẽ mất.
		InList:      sourceCount(done.InList),      // Còn hạn sau lần giao.
		Added:       sourceCount(done.Added),       // Dòng mới.
		Removed:     sourceCount(done.Removed),     // Dòng bị xoá.
		Dropped:     sourceCount(done.Dropped),     // Không vào được vì trần.
	}
	if done.ScanID != uuid.Nil {
		out.ScanId = done.ScanID.String()
	}
	return stream.SendAndClose(out)
}

// sourceCount đổi một số đếm sang uint32 của hợp đồng. Mọi số đếm ở đây không quá contract.MaxSourceDelivery.
func sourceCount(n int) uint32 {
	return uint32(n) //nolint:gosec // Không âm và không quá 100.000 dòng.
}

// readSourceDelivery đọc hết luồng bằng recv và kiểm: đúng một header đứng đầu, đủ value_count giá trị, mỗi giá trị ở
// dạng chuẩn và không trùng. Trả nội dung và người làm, hoặc INVALID_ARGUMENT, PERMISSION_DENIED hay lỗi của luồng.
func readSourceDelivery(ctx context.Context, recv func() (*dev1.ApplySourceIocListRequest, error)) (ledger.SourceDelivery, audit.Event, error) {
	invalid := func(message string) (ledger.SourceDelivery, audit.Event, error) {
		return ledger.SourceDelivery{}, audit.Event{}, status.Error(codes.InvalidArgument, message)
	}
	first, err := recv()
	if errors.Is(err, io.EOF) {
		return invalid("thiếu phần đầu của lần giao")
	}
	if err != nil {
		return ledger.SourceDelivery{}, audit.Event{}, err
	}
	header := first.GetHeader()
	if header == nil {
		return invalid("tin đầu phải là phần đầu của lần giao")
	}
	source, err := uuid.Parse(header.GetSourceId())
	if err != nil || source == uuid.Nil {
		return invalid("ID nguồn không hợp lệ")
	}
	name := header.GetSourceName()
	if !validLabel(name, contract.MaxIocListName) || name != strings.TrimSpace(name) {
		return invalid("tên nguồn phải có 1 đến 100 ký tự, không xuống dòng")
	}
	if header.GetMaxIocs() < contract.MinSourceCap || header.GetMaxIocs() > contract.MaxSourceIocs {
		return invalid("trần của nguồn ngoài miền")
	}
	if header.GetValueCount() > contract.MaxSourceDelivery || header.GetAcceptRemovalUpTo() > contract.MaxSourceDelivery {
		return invalid("quá số giá trị của một lần giao")
	}
	actor, err := sourceActor(ctx, header.GetActor(), header.GetRequestId())
	if err != nil {
		return ledger.SourceDelivery{}, audit.Event{}, err
	}
	total := int(header.GetValueCount())
	values := make([]ledger.SourceIoc, 0, total)
	seen := make(map[string]bool, total)
	for {
		message, err := recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ledger.SourceDelivery{}, audit.Event{}, err
		}
		chunk := message.GetChunk()
		if chunk == nil {
			return invalid("chỉ tin đầu được mang phần đầu")
		}
		if len(chunk.GetValues()) > contract.SourceIocChunkSize || len(values)+len(chunk.GetValues()) > total {
			return invalid("số giá trị không khớp phần đầu")
		}
		for _, v := range chunk.GetValues() {
			row, ok := sourceValue(v)
			if !ok {
				return invalid("có giá trị sai khuôn")
			}
			if seen[row.Value] {
				return invalid("có giá trị trùng")
			}
			seen[row.Value] = true
			values = append(values, row)
		}
	}
	if len(values) != total {
		return invalid("số giá trị không khớp phần đầu")
	}
	return ledger.SourceDelivery{
		Source: source, Name: name, Max: int(header.GetMaxIocs()), Values: values,
		Accept: int(header.GetAcceptRemovalUpTo()), RestoreOnly: header.GetRestoreOnly(), Truncated: header.GetTruncated(),
	}, actor, nil
}

// sourceValue kiểm một giá trị được giao. Giá trị phải đã ở dạng chuẩn của iocread và đúng loại: khác thì bên giao đọc
// sai, và lưu dạng khác sẽ không khớp sự kiện nào. ok=false khi có trường sai.
func sourceValue(v *dev1.SourceIoc) (ledger.SourceIoc, bool) {
	value, kind, code := iocread.Normalize(v.GetValue())
	if code != "" || value != v.GetValue() || kind != v.GetKind() {
		return ledger.SourceIoc{}, false
	}
	description := v.GetDescription()
	if v.GetSeverityId() < 2 || v.GetSeverityId() > 5 || utf8.RuneCountInString(description) > contract.MaxIocDescription ||
		!utf8.ValidString(description) || strings.ContainsFunc(description, unicode.IsControl) {
		return ledger.SourceIoc{}, false
	}
	expires, ok := sourceTime(v.GetExpiresAt())
	if !ok {
		return ledger.SourceIoc{}, false
	}
	version, ok := sourceTime(v.GetSourceVersion())
	if !ok {
		return ledger.SourceIoc{}, false
	}
	var live time.Time // Zero khi không còn đối tượng nào còn hạn mang giá trị.
	if v.GetLiveVersion() != nil {
		if live, ok = sourceTime(v.GetLiveVersion()); !ok {
			return ledger.SourceIoc{}, false
		}
	}
	return ledger.SourceIoc{
		IocRow:  ledger.IocRow{Value: value, Kind: kind, Severity: int(v.GetSeverityId()), ExpiresAt: expires, Description: description},
		Version: version, LiveVersion: live,
	}, true
}

// sourceTime đổi một Timestamp bắt buộc sang time.Time đã làm tròn tới micro giây của PostgreSQL, để giao lại cùng nội
// dung không bị coi là khác. ok=false khi vắng, sai khuôn hay ngoài miền PostgreSQL nhận được (năm 1 đến 9999).
func sourceTime(t *timestamppb.Timestamp) (time.Time, bool) {
	if t == nil || t.CheckValid() != nil {
		return time.Time{}, false
	}
	value := t.AsTime().Truncate(time.Microsecond)
	return value, value.Year() >= 1
}

// sourceActor dựng người làm của một lần giao: actor rỗng là vòng kéo tự giao; có user_id thì là Administrator vừa xác
// nhận, phải đủ địa chỉ và quyền ghi. Trả PERMISSION_DENIED khi actor thiếu hay không được ghi.
func sourceActor(ctx context.Context, actor *am.AdminActor, request string) (audit.Event, error) {
	id, err := uuid.Parse(request)
	if err != nil || id == uuid.Nil {
		id = requestID(ctx)
	}
	if actor.GetUserId() == "" {
		return ledger.SystemSourceActor(id), nil
	}
	by, err := userSourceActor(actor, id)
	if err != nil {
		return audit.Event{}, err
	}
	return ledger.UserSourceActor(by), nil
}

// userSourceActor kiểm người dùng mà Integration Service chuyển: vai trò được ghi danh sách và địa chỉ hợp lệ.
func userSourceActor(actor *am.AdminActor, request uuid.UUID) (ledger.Author, error) {
	if err := checkActor(actor); err != nil {
		return ledger.Author{}, err
	}
	if !canWrite(actor.GetRole()) {
		return ledger.Author{}, status.Error(codes.PermissionDenied, "vai trò này không được đổi danh sách IoC")
	}
	ip, err := netip.ParseAddr(actor.GetIp())
	if err != nil || ip.Zone() != "" {
		return ledger.Author{}, status.Error(codes.PermissionDenied, "thiếu địa chỉ của người dùng")
	}
	return ledger.Author{UserID: uuid.MustParse(actor.GetUserId()), IP: ip, Request: request}, nil // checkActor đã kiểm UUID.
}

// DeleteSourceIocList xoá danh sách của một nguồn và ghi bia mộ. Trả các mã lỗi ghi ở proto.
func (s *server) DeleteSourceIocList(ctx context.Context, req *dev1.DeleteSourceIocListRequest) (*dev1.DeleteSourceIocListResponse, error) {
	source, err := uuid.Parse(req.GetSourceId())
	if err != nil || source == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "ID nguồn không hợp lệ")
	}
	// Người bấm Xoá ở lần đầu; vắng ở lượt Integration Service gọi lại (06.22 mục 39.6), kiểm toán ghi là hệ thống.
	// Đòi người ở đây thì lượt gọi lại không bao giờ gỡ được danh sách.
	by, err := sourceActor(ctx, req.GetActor(), req.GetRequestId())
	if err != nil {
		return nil, err
	}
	removed, err := s.book.DeleteSourceIocList(ctx, s.audit, by, source)
	if err != nil {
		return nil, s.sourceFailure(ctx, source, err)
	}
	return &dev1.DeleteSourceIocListResponse{Removed: sourceCount(removed)}, nil
}

// sourceFailure đổi lỗi của một thao tác trên danh sách nguồn sang lỗi gRPC. Lỗi hạ tầng chỉ vào log.
func (s *server) sourceFailure(ctx context.Context, source uuid.UUID, err error) error {
	switch {
	case errors.Is(err, ledger.ErrIocNotReady):
		return rpcerr.New(codes.Unavailable, contract.Domain, contract.IocNotReadyReason, "chưa có luật Đối chiếu IoC")
	case errors.Is(err, ledger.ErrIocSourceDeleted):
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.IocSourceDeletedReason, "nguồn đã bị xoá")
	case errors.Is(err, ledger.ErrIocListNameTaken):
		return rpcerr.New(codes.AlreadyExists, contract.Domain, contract.IocListNameTakenReason, "đã có danh sách khác mang tên nguồn")
	case errors.Is(err, audit.ErrWrite):
		return status.Error(codes.Unavailable, "chưa ghi được kiểm toán")
	}
	if ctx.Err() != nil {
		return status.FromContextError(ctx.Err()).Err()
	}
	s.log.ErrorContext(ctx, "không đổi được danh sách của nguồn IoC", "source_id", source, "err", err)
	return status.Error(codes.Unavailable, "chưa lưu được thay đổi")
}
