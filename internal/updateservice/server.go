package updateservice

import (
	"context"
	"encoding/hex"
	"log/slog"
	"net/netip"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

// serverVersion là phiên bản của EDR Server, để người dùng đối chiếu với phiên bản tối
// thiểu ghi trong gói (06.20 mục 4.4). Số giữa tăng khi xong một phase, số cuối tăng khi
// phát hành bản sửa. LLD đặt hằng này ở packagecontract.ServerVersion, vì edr-package cũng
// cần nó; khi phần định dạng gói (ticket 02) vào nhánh chung thì chuyển sang dùng hằng đó.
const serverVersion = "0.6.0"

// ServerOptions là những thứ cổng gRPC cần ngoài hai kho.
type ServerOptions struct {
	Log          *slog.Logger                // Ghi chi tiết lỗi, vì phản hồi gRPC chỉ mang câu chung.
	TrustedKeys  packagecontract.TrustedKeys // Khoá đọc lúc khởi động.
	MinFreeBytes uint64                      // Chỗ phải còn trống sau khi nhập gói.
}

// server là cổng gRPC của Update Service (06.20 mục 9.2): kiểm người gọi, đọc hai kho và
// đổi sang thông điệp của hợp đồng. Không có SQL ở đây.
type server struct {
	updatev1.UnimplementedPackageAdminServiceServer
	packages *Packages               // Danh sách gói trong PostgreSQL.
	files    *store.Store            // Thư mục kho, để đọc chỗ trống.
	log      *slog.Logger            // Log của tiến trình.
	keys     []*updatev1.TrustedKeys // Phần khoá của câu trả lời, dựng một lần vì khoá không đổi khi đang chạy.
	minFree  uint64                  // Chỗ phải còn trống.
}

// newServer dựng phần xử lý RPC trên hai kho.
func newServer(packages *Packages, files *store.Store, options ServerOptions) *server {
	return &server{
		packages: packages,                                // Kho PostgreSQL của service.
		files:    files,                                   // Volume package-store.
		log:      options.Log,                             // Chi tiết lỗi chỉ ghi ở đây, không trả cho người gọi.
		keys:     trustedKeysMessage(options.TrustedKeys), // Dùng lại cho mọi lời gọi; không ai sửa sau đó.
		minFree:  options.MinFreeBytes,                    // Trang ghi cạnh chỗ trống.
	}
}

// ListPackages trả kho gói, khoá đang tin và chỗ trống cho trang Gói cập nhật. Cả ba vai
// trò được xem: câu trả lời không có tên nhóm hay Máy nào.
//
// Chưa có lượt tải lên, tình trạng ở Detection engine và giờ báo cho hai bên nhận: các
// trường đó để trống tới khi có phần ghi chúng (ticket 04, 07 và 22).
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
	out := &updatev1.ListPackagesResponse{
		TrustedKeys:   s.keys,        // Đủ ba loại, kể cả loại chưa có khoá.
		FreeBytes:     free,          // Chỗ trống lúc này.
		MinFreeBytes:  s.minFree,     // Để người dùng biết còn nhập được bao nhiêu.
		ServerVersion: serverVersion, // Đối chiếu với min_server_version của gói.
	}
	for _, p := range stored {
		out.Packages = append(out.Packages, packageMessage(p))
	}
	return out, nil
}

// packageMessage đổi một dòng của kho sang thông điệp.
func packageMessage(p storedPackage) *updatev1.StoredPackage {
	return &updatev1.StoredPackage{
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
	}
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
