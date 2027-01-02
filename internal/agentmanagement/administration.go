package agentmanagement

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// administrationService đọc và quản trị hồ sơ thuộc Agent Management.
type administrationService struct {
	am.UnimplementedAgentAdministrationServiceServer
	db                 *sql.DB                // Kết nối runtime, chỉ có quyền trên cột được quản trị.
	audit              *audit.Recorder        // Bằng chứng trong PostgreSQL của Agent Management.
	enrollment         *service               // Bên cấp chứng chỉ và bí mật cho cả Enroll lẫn duyệt.
	presenceNow        func() time.Time       // Đồng hồ của Agent Management khi đọc trạng thái.
	lostAfter          time.Duration          // Ngưỡng offline để chiếu vòng đời lost.
	revocationEvidence *prometheus.CounterVec // Đếm các lần dùng bằng chứng thay cho kiểm toán.
	gate               treeGate               // Hàng chờ sửa cây nhóm, chung với policyService.
	jitter             time.Duration          // Khoảng chờ ngẫu nhiên ghi vào phiên bản đích của nhóm mới.
}

type adminScope struct {
	all    bool     // true nếu IAM cấp toàn bộ nhóm.
	groups []string // ID đã chuẩn hoá do IAM cấp, rỗng nghĩa là không có nhóm.
}

// contains kiểm groupID lấy từ database, dùng cho thao tác trên một đối tượng.
func (scope adminScope) contains(groupID uuid.UUID) bool {
	return scope.all || slices.Contains(scope.groups, groupID.String())
}

// authorizeAdmin kiểm actor do API Gateway chuyển sau mTLS. authorizeAdmin
// trả phạm vi và thông tin kiểm toán, hoặc FORBIDDEN nếu sai vai trò/định dạng.
func authorizeAdmin(ctx context.Context, actor *am.AdminActor) (adminScope, audit.Event, error) {
	if actor.GetRole() != iam.RoleAdministrator {
		return adminScope{}, audit.Event{}, adminForbidden()
	}
	return authorizeAgentActor(ctx, actor)
}

// authorizeAgentActor xác minh actor do API Gateway chuyển sau khi nơi gọi
// kiểm vai trò. ctx mang request ID; trả phạm vi nhóm và bằng chứng hoặc FORBIDDEN.
func authorizeAgentActor(ctx context.Context, actor *am.AdminActor) (adminScope, audit.Event, error) {
	userID, userErr := uuid.Parse(actor.GetUserId())
	ip, ipErr := netip.ParseAddr(actor.GetIp())
	if userErr != nil || userID == uuid.Nil ||
		ipErr != nil || ip.Zone() != "" || actor.GetAllGroups() && len(actor.GetGroupIds()) != 0 {
		return adminScope{}, audit.Event{}, adminForbidden()
	}
	scope := adminScope{all: actor.GetAllGroups(), groups: make([]string, 0, len(actor.GetGroupIds()))}
	for _, group := range actor.GetGroupIds() {
		id, err := uuid.Parse(group)
		if err != nil || id == uuid.Nil {
			return adminScope{}, audit.Event{}, adminForbidden()
		}
		scope.groups = append(scope.groups, id.String())
	}

	requestID := uuid.New() // Lời gọi trực tiếp có ID riêng khi Gateway không cấp.
	if ids := metadata.ValueFromIncomingContext(ctx, iam.RequestIDMetadata); len(ids) == 1 {
		if supplied, err := uuid.Parse(ids[0]); err == nil && supplied != uuid.Nil {
			requestID = supplied
		}
	}
	return scope, audit.Event{ActorType: "user", ActorID: userID.String(), ActorIP: ip, RequestID: requestID}, nil
}

// adminInvalid trả mã hợp đồng cho đầu vào sai của đường quản trị.
func adminInvalid() error {
	return rpcerr.New(codes.InvalidArgument, contract.Domain, iam.InvalidRequest, "Dữ liệu yêu cầu không hợp lệ.")
}

// adminForbidden trả mã hợp đồng khi vai trò hay nhóm thực nằm ngoài quyền.
func adminForbidden() error {
	return rpcerr.New(codes.PermissionDenied, contract.Domain, iam.Forbidden, "Không có quyền thực hiện thao tác.")
}

// adminNotFound trả mã hợp đồng khi đối tượng không tồn tại.
func adminNotFound() error {
	return rpcerr.New(codes.NotFound, contract.Domain, iam.NotFound, "Không tìm thấy đối tượng.")
}

// adminUnavailable giấu lỗi PostgreSQL và chỉ báo kết quả nghiệp vụ chưa xác nhận.
func adminUnavailable() error {
	return rpcerr.New(codes.Unavailable, contract.Domain, contract.ServiceUnavailable, "Tạm thời không thể thực hiện thao tác.")
}

type adminCursor struct {
	Created time.Time // Khoá sắp xếp thứ nhất, lấy từ hàng cuối của trang trước.
	ID      uuid.UUID // Khoá phân biệt những hàng tạo cùng thời điểm.
	Filter  string    // Bộ lọc chuẩn hoá của trang đầu, giữ nguyên giữa các trang.
}

// adminPage kiểm limit và cursor từ bên gọi. filter phải khớp truy vấn hiện
// tại; phạm vi nhóm luôn lấy lại từ actor mới. Trả INVALID_REQUEST khi sai.
func adminPage(limit int32, cursor, filter string) (int, adminCursor, error) {
	if limit == 0 {
		limit = contract.DefaultAdminLimit
	}
	var after adminCursor
	if limit < 1 || limit > contract.MaxAdminLimit || len(cursor) > 512 {
		return 0, after, adminInvalid()
	}
	if cursor != "" {
		raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
		if err != nil || json.Unmarshal(raw, &after) != nil || after.ID == uuid.Nil ||
			after.Created.IsZero() || after.Filter != filter {
			return 0, adminCursor{}, adminInvalid()
		}
	}
	return int(limit), after, nil
}

// pageStart đổi mốc vắng mặt thành NULL, để SQL bắt đầu từ hàng mới nhất.
func (c adminCursor) pageStart() *time.Time {
	if c.Created.IsZero() {
		return nil
	}
	return &c.Created
}

// nextAdminCursor mã hoá khoá của hàng cuối trang và bộ lọc vào cursor mờ.
func nextAdminCursor(created time.Time, id, filter string) string {
	data, _ := json.Marshal(adminCursor{Created: created.UTC(), ID: uuid.MustParse(id), Filter: filter})
	return base64.RawURLEncoding.EncodeToString(data)
}

// operationEvent hoàn tất bằng chứng thành công bằng tên hành động, loại
// đối tượng và ID do nghiệp vụ ghi nhận, trước khi commit thao tác.
func operationEvent(event audit.Event, action, objectType, objectID string) audit.Event {
	event.EventType = action
	event.Action = action
	event.ObjectType = objectType
	event.ObjectID = objectID
	event.Outcome = "success"
	return event
}
