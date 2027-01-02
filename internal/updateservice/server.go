package updateservice

import (
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

// ServerOptions là những thứ cổng gRPC cần ngoài hai kho.
type ServerOptions struct {
	Log          *slog.Logger                // Ghi chi tiết lỗi, vì phản hồi gRPC chỉ mang câu chung.
	TrustedKeys  packagecontract.TrustedKeys // Khoá đọc lúc khởi động.
	MinFreeBytes uint64                      // Chỗ phải còn trống sau khi nhập gói.
	Rules        *RuleSync                   // Vòng báo cho Detection engine: trang cảnh báo khi quá lâu chưa báo được.
	Catalog      *CatalogSync                // Vòng báo cho Agent Management: trang cảnh báo khi quá lâu chưa báo được.
}

// server là cổng gRPC của Update Service (06.20 mục 9.2): kiểm người gọi, đọc hai kho và
// đổi sang thông điệp của hợp đồng. Không có SQL ở đây.
type server struct {
	updatev1.UnimplementedPackageAdminServiceServer
	packages *Packages               // Danh sách gói và lượt tải lên trong PostgreSQL.
	importer *Importer               // Nhận gói theo phần.
	files    *store.Store            // Thư mục kho, để đọc chỗ trống.
	log      *slog.Logger            // Log của tiến trình.
	keys     []*updatev1.TrustedKeys // Phần khoá của câu trả lời, dựng một lần vì khoá không đổi khi đang chạy.
	minFree  uint64                  // Chỗ phải còn trống.
	rules    *RuleSync               // Vòng báo cho Detection engine.
	catalog  *CatalogSync            // Vòng báo cho Agent Management.
}

// newServer dựng phần xử lý RPC trên hai kho.
func newServer(packages *Packages, files *store.Store, importer *Importer, options ServerOptions) *server {
	return &server{
		packages: packages,                                // Kho PostgreSQL của service.
		importer: importer,                                // Mọi việc ghi đi qua đây.
		files:    files,                                   // Volume package-store.
		log:      options.Log,                             // Chi tiết lỗi chỉ ghi ở đây, không trả cho người gọi.
		keys:     trustedKeysMessage(options.TrustedKeys), // Dùng lại cho mọi lời gọi; không ai sửa sau đó.
		minFree:  options.MinFreeBytes,                    // Trang ghi cạnh chỗ trống.
		rules:    options.Rules,                           // Chỉ hỏi Overdue.
		catalog:  options.Catalog,                         // Chỉ hỏi Overdue.
	}
}

// ListPackages trả kho gói, khoá đang tin và chỗ trống cho trang Gói cập nhật. Cả ba vai
// trò được xem: câu trả lời không có tên nhóm hay Máy nào.
//
// Lượt tải lên chỉ trả cho người nhập được gói.
//
// Lỗi: PERMISSION_DENIED khi actor thiếu hoặc sai, UNAVAILABLE khi không đọc được một
// trong hai kho.
func (s *server) ListPackages(ctx context.Context, req *updatev1.ListPackagesRequest) (*updatev1.ListPackagesResponse, error) {
	if err := requireViewer(req.GetActor()); err != nil {
		return nil, err
	}
	stored, err := s.packages.list(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc danh sách gói", "request_id", req.GetRequestId(), "err", err)
		return nil, status.Error(codes.Unavailable, "chưa đọc được kho gói")
	}
	free, err := s.files.FreeBytes()
	if err != nil {
		s.log.ErrorContext(ctx, "đọc chỗ trống của kho gói", "request_id", req.GetRequestId(), "err", err)
		return nil, status.Error(codes.Unavailable, "chưa đọc được kho gói")
	}
	// Hai giờ báo đọc từ database để còn sau khi dịch vụ khởi động lại; quá hạn hay chưa thì hai vòng báo tự tính.
	rulesSynced, err := s.packages.syncedAt(ctx, receiverDetectionEngine)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc giờ báo danh sách gói luật", "request_id", req.GetRequestId(), "err", err)
		return nil, status.Error(codes.Unavailable, "chưa đọc được kho gói")
	}
	catalogSynced, err := s.packages.syncedAt(ctx, receiverAgentManagement)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc giờ báo danh sách gói", "request_id", req.GetRequestId(), "err", err)
		return nil, status.Error(codes.Unavailable, "chưa đọc được kho gói")
	}
	out := &updatev1.ListPackagesResponse{
		TrustedKeys:    s.keys,                        // Đủ ba loại, kể cả loại chưa có khoá.
		FreeBytes:      free,                          // Chỗ trống lúc này.
		MinFreeBytes:   s.minFree,                     // Để người dùng biết còn nhập được bao nhiêu.
		ServerVersion:  packagecontract.ServerVersion, // Để người dùng đối chiếu với min_server_version của gói (06.20 mục 4.4).
		RulesOverdue:   s.rules.Overdue(),             // Gói luật mới nhập có thể chưa xem trước được.
		CatalogOverdue: s.catalog.Overdue(),           // Gói mới nhập có thể chưa chọn làm đích được.
	}
	if rulesSynced.Valid {
		out.RulesSyncedAt = timestamppb.New(rulesSynced.V)
	}
	if catalogSynced.Valid {
		out.CatalogSyncedAt = timestamppb.New(catalogSynced.V)
	}
	for _, p := range stored {
		out.Packages = append(out.Packages, packageMessage(p))
	}
	if !mayImport(req.GetActor()) {
		return out, nil
	}
	uploads, err := s.packages.recentUploads(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc các lượt tải lên", "request_id", req.GetRequestId(), "err", err)
		return nil, status.Error(codes.Unavailable, "chưa đọc được kho gói")
	}
	for _, u := range uploads {
		out.Uploads = append(out.Uploads, u.message())
	}
	return out, nil
}

// BeginUpload mở một lượt tải lên cho Administrator có phạm vi toàn bộ nhóm. Lỗi như ghi ở
// package_admin.proto.
func (s *server) BeginUpload(ctx context.Context, req *updatev1.BeginUploadRequest) (*updatev1.BeginUploadResponse, error) {
	request := requestID(req.GetRequestId())
	who, err := s.requireImporter(ctx, req.GetActor(), request, auditImport, "")
	if err != nil {
		return nil, err
	}
	name := req.GetFileName()
	// Tên chỉ để hiện, không bao giờ thành đường dẫn. Vẫn cấm ký tự điều khiển vì nó đi vào
	// log và kiểm toán.
	if n := utf8.RuneCountInString(name); !utf8.ValidString(name) || n < 1 || n > contract.MaxFileNameRunes || strings.ContainsFunc(name, unicode.IsControl) {
		return nil, status.Errorf(codes.InvalidArgument, "tên tệp phải gồm 1 tới %d ký tự", contract.MaxFileNameRunes)
	}
	switch size := req.GetSizeBytes(); {
	case size == 0:
		return nil, status.Error(codes.InvalidArgument, "tệp rỗng")
	case size > uint64(contract.MaxUploadBytes):
		return nil, rpcerr.New(codes.InvalidArgument, contract.Domain, string(packagecontract.ReasonTooLarge), "tệp vượt cỡ lớn nhất của mọi loại gói")
	}
	u, err := s.importer.begin(ctx, who, request, name, int64(req.GetSizeBytes())) // #nosec G115 -- vừa chặn ở MaxUploadBytes
	if err != nil {
		return nil, s.importError(ctx, "mở lượt tải lên", request, err)
	}
	return &updatev1.BeginUploadResponse{Upload: u.message(), PartBytes: contract.PartBytes}, nil
}

// AppendUpload ghi một phần của gói cho người đã mở lượt. Gói bị từ chối vẫn trả OK: lượt ở
// tình trạng FAILED kèm mã. Lỗi như ghi ở package_admin.proto.
func (s *server) AppendUpload(ctx context.Context, req *updatev1.AppendUploadRequest) (*updatev1.AppendUploadResponse, error) {
	request := requestID(req.GetRequestId())
	who, err := s.requireImporter(ctx, req.GetActor(), request, auditImport, req.GetUploadId())
	if err != nil {
		return nil, err
	}
	id, err := uploadID(req.GetUploadId())
	if err != nil {
		return nil, err
	}
	u, err := s.importer.append(ctx, who, id, req.GetOffset(), req.GetData())
	if errors.Is(err, errNotCreator) {
		s.importer.refused(ctx, who, request, auditImport, id.String())
	}
	if err != nil {
		return nil, s.importError(ctx, "nhận một phần của gói", request, err)
	}
	return &updatev1.AppendUploadResponse{Upload: u.message()}, nil
}

// GetUpload trả tiến độ một lượt; Console hỏi mỗi giây trong lúc server kiểm mã băm. Lỗi:
// PERMISSION_DENIED, NOT_FOUND, UNAVAILABLE.
func (s *server) GetUpload(ctx context.Context, req *updatev1.GetUploadRequest) (*updatev1.GetUploadResponse, error) {
	request := requestID(req.GetRequestId())
	if _, err := s.requireImporter(ctx, req.GetActor(), request, auditImport, req.GetUploadId()); err != nil {
		return nil, err
	}
	id, err := uploadID(req.GetUploadId())
	if err != nil {
		return nil, err
	}
	u, err := s.packages.upload(ctx, id)
	if err != nil {
		return nil, s.importError(ctx, "đọc lượt tải lên", request, err)
	}
	return &updatev1.GetUploadResponse{Upload: u.message()}, nil
}

// CancelUpload huỷ một lượt đang nhận, kể cả lượt do người khác mở. Lỗi như ghi ở
// package_admin.proto.
func (s *server) CancelUpload(ctx context.Context, req *updatev1.CancelUploadRequest) (*updatev1.CancelUploadResponse, error) {
	request := requestID(req.GetRequestId())
	who, err := s.requireImporter(ctx, req.GetActor(), request, auditUploadCancel, req.GetUploadId())
	if err != nil {
		return nil, err
	}
	id, err := uploadID(req.GetUploadId())
	if err != nil {
		return nil, err
	}
	u, err := s.importer.cancel(ctx, who, request, id)
	if err != nil {
		return nil, s.importError(ctx, "huỷ lượt tải lên", request, err)
	}
	return &updatev1.CancelUploadResponse{Upload: u.message()}, nil
}

// RemovePackage xoá một gói cho Administrator có phạm vi toàn bộ nhóm và chờ kết quả một lúc ngắn. Chưa có
// kết quả thì trả pending, và việc xoá tự làm tiếp. Lỗi như ghi ở package_admin.proto.
func (s *server) RemovePackage(ctx context.Context, req *updatev1.RemovePackageRequest) (*updatev1.RemovePackageResponse, error) {
	request := requestID(req.GetRequestId())
	who, err := s.requireImporter(ctx, req.GetActor(), request, auditRemove, req.GetPackageId())
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.GetPackageId())
	if err != nil {
		return nil, s.importError(ctx, "xoá gói", request, errPackageNotFound)
	}
	if err := s.importer.remove(ctx, who, request, id); err != nil {
		return nil, s.importError(ctx, "xoá gói", request, err)
	}
	pending, err := s.importer.awaitRemoval(ctx, id)
	if err != nil {
		return nil, s.importError(ctx, "chờ kết quả xoá gói", request, err)
	}
	return &updatev1.RemovePackageResponse{Pending: pending}, nil
}

// uploadID đọc mã lượt tải lên. Sai khuôn thì trả NOT_FOUND như mã không có thật.
func uploadID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, status.Error(codes.NotFound, errUploadNotFound.Error())
	}
	return id, nil
}

// requestID đọc mã yêu cầu do API Gateway cấp; không có hoặc sai khuôn thì tự sinh, vì cột
// request_id của lượt và của kiểm toán không được rỗng.
func requestID(value string) uuid.UUID {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.New()
	}
	return id
}

// importError đổi lỗi của Importer sang lỗi trả cho API Gateway. Lỗi đã có mã thì giữ
// nguyên. Lỗi kho chỉ nằm trong log: chi tiết của PostgreSQL và đường dẫn không ra ngoài.
//
// op là việc đang làm, để ghi log.
func (s *server) importError(ctx context.Context, op string, request uuid.UUID, err error) error {
	switch {
	case errors.Is(err, errUploadNotFound):
		return status.Error(codes.NotFound, errUploadNotFound.Error())
	case errors.Is(err, errPackageNotFound):
		return status.Error(codes.NotFound, errPackageNotFound.Error())
	case errors.Is(err, errNotCreator):
		return rpcerr.New(codes.PermissionDenied, contract.Domain, auth.Forbidden, errNotCreator.Error())
	case isPublic(err):
		return err
	case ctx.Err() != nil: // Trình duyệt bỏ yêu cầu, hoặc hết hạn RPC.
		return status.FromContextError(ctx.Err()).Err()
	}
	s.log.ErrorContext(ctx, op, "request_id", request, "err", err)
	return status.Error(codes.Unavailable, "chưa ghi được vào kho gói")
}

// mayImport cho biết người gọi nhập được gói: Administrator có phạm vi toàn bộ nhóm. Kho
// dùng chung cho mọi nhóm, nên người chỉ được cấp vài nhóm không được đổi nó (Đ12).
func mayImport(actor *am.AdminActor) bool {
	return actor.GetRole() == auth.RoleAdministrator && actor.GetAllGroups()
}

// requireImporter là requireViewer cộng phép kiểm của packages.write. Vai trò khác đã bị
// Identity & Access chặn và ghi kiểm toán, nên ở đây chỉ là lớp thứ hai. Phạm vi nhóm thì
// chỉ kiểm ở đây, nên lần bị từ chối cũng được ghi ở đây.
//
// action và object là việc đã thử và mã lượt tải lên hoặc mã gói, cho bản ghi kiểm toán. Trả người gọi;
// PERMISSION_DENIED, kèm reason FORBIDDEN khi là người dùng thiếu quyền.
func (s *server) requireImporter(ctx context.Context, actor *am.AdminActor, request uuid.UUID, action, object string) (caller, error) {
	if err := requireViewer(actor); err != nil {
		return caller{}, err
	}
	// requireViewer vừa kiểm hai giá trị này đọc được.
	who := caller{ID: uuid.MustParse(actor.GetUserId()), Name: actor.GetUsername(), IP: netip.MustParseAddr(actor.GetIp())}
	if mayImport(actor) {
		return who, nil
	}
	if actor.GetRole() == auth.RoleAdministrator {
		s.importer.refused(ctx, who, request, action, object)
	}
	return caller{}, rpcerr.New(codes.PermissionDenied, contract.Domain, auth.Forbidden, "nhập và xoá gói cần Administrator có phạm vi toàn bộ nhóm")
}

// packageMessage đổi một dòng của kho sang thông điệp.
func packageMessage(p storedPackage) *updatev1.StoredPackage {
	out := &updatev1.StoredPackage{
		PackageId:        p.ID.String(),
		Kind:             kindMessage(p.Kind),
		Name:             p.Name,
		Title:            p.Title,
		Version:          p.Version,
		MinServerVersion: p.MinServerVersion,
		ReleasedAt:       timestamppb.New(p.ReleasedAt),
		FileCount:        p.FileCount,
		TotalBytes:       p.TotalBytes,
		ManifestSha256:   hex.EncodeToString(p.ManifestSHA256), // Dạng mà edr-package inspect in ra.
		KeyIds:           p.KeyIDs,
		ImportedByName:   p.ImportedByName,
		ImportedAt:       timestamppb.New(p.ImportedAt),
		State:            stateMessage(p.State),
		RuleReview:       contract.Review(p.Review.State), // UNSPECIFIED ở hai loại kia.
		RuleProblems:     p.Review.Problems.message(),
		RuleProblemCount: p.Review.Count,
		RemoveError:      p.RemoveError, // Mã mà Console đổi thành câu.
	}
	for _, use := range p.Uses {
		out.Uses = append(out.Uses, contract.PackageUse(use))
	}
	return out
}

// kindMessage đổi loại gói sang giá trị của hợp đồng. CHECK của bảng chỉ cho ba loại, nên
// UNSPECIFIED chỉ ra ngoài khi mã cũ đọc phải loại của bản sau.
func kindMessage(kind packagecontract.Kind) updatev1.StoredPackageKind {
	switch kind {
	case packagecontract.KindAgent:
		return updatev1.StoredPackageKind_STORED_PACKAGE_KIND_AGENT
	case packagecontract.KindContent:
		return updatev1.StoredPackageKind_STORED_PACKAGE_KIND_CONTENT
	case packagecontract.KindRules:
		return updatev1.StoredPackageKind_STORED_PACKAGE_KIND_RULES
	default:
		return updatev1.StoredPackageKind_STORED_PACKAGE_KIND_UNSPECIFIED
	}
}

// stateMessage đổi tình trạng sang giá trị của hợp đồng; giá trị lạ thành UNSPECIFIED như
// kindMessage.
func stateMessage(state packageState) updatev1.PackageState {
	switch state {
	case stateAvailable:
		return updatev1.PackageState_PACKAGE_STATE_AVAILABLE
	case stateMissing:
		return updatev1.PackageState_PACKAGE_STATE_MISSING
	case stateLocked:
		return updatev1.PackageState_PACKAGE_STATE_LOCKED
	case stateRemoving:
		return updatev1.PackageState_PACKAGE_STATE_REMOVING
	default:
		return updatev1.PackageState_PACKAGE_STATE_UNSPECIFIED
	}
}

// trustedKeysMessage dựng phần khoá của câu trả lời: đủ ba loại theo thứ tự cố định, mỗi
// loại gồm mã khoá đang tin và tệp bị bỏ qua. Lý do bỏ qua chỉ nằm trong log.
//
// keys: kết quả đọc thư mục khoá lúc khởi động.
func trustedKeysMessage(keys packagecontract.TrustedKeys) []*updatev1.TrustedKeys {
	var out []*updatev1.TrustedKeys
	for _, kind := range packagecontract.Kinds() {
		message := &updatev1.TrustedKeys{Kind: kindMessage(kind), KeyIds: keyIDs(keys, kind)}
		for _, ignored := range keys.Ignored() {
			// File là "agent/K2.pem", hoặc chỉ "agent" khi cả thư mục con không đọc được.
			if owner, _, _ := strings.Cut(ignored.File, "/"); owner == string(kind) {
				// Tên tệp trên đĩa có thể không phải UTF-8, mà protobuf từ chối mã hoá cả thông
				// điệp khi có một chuỗi như vậy: một tệp tên lạ sẽ làm hỏng cả trang.
				message.RejectedFiles = append(message.RejectedFiles, strings.ToValidUTF8(ignored.File, "\uFFFD"))
			}
		}
		out = append(out, message)
	}
	return out
}

// requireViewer kiểm lại danh tính API Gateway chuyển tới: đúng một trong ba vai trò, ID
// tài khoản và IP đúng dạng. Identity & Access đã kiểm quyền; đây là lớp thứ hai.
//
// Trả nil khi hợp lệ, PERMISSION_DENIED khi thiếu hoặc sai. Lỗi không mang reason vì đây là
// lỗi triển khai, không phải người dùng thiếu quyền: Gateway trả 503.
func requireViewer(actor *am.AdminActor) error {
	denied := status.Error(codes.PermissionDenied, "thiếu danh tính đã xác thực")
	switch actor.GetRole() {
	case auth.RoleAdministrator, auth.RoleSOCAnalyst, auth.RoleReadOnly:
	default:
		return denied
	}
	id, idErr := uuid.Parse(actor.GetUserId())
	ip, ipErr := netip.ParseAddr(actor.GetIp())
	// Zone ("%eth0") chỉ có ở địa chỉ link-local; IP của người dùng qua Gateway không mang nó.
	if idErr != nil || id == uuid.Nil || ipErr != nil || ip.Zone() != "" {
		return denied
	}
	return nil
}
