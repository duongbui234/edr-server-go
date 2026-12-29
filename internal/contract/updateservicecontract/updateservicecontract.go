// Package updateservicecontract giữ tuyến REST và hành động phân quyền mà API Gateway,
// Identity & Access và Update Service cùng dùng (06.20 mục 9.5 và 10).
package updateservicecontract

import (
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

const (
	// PackagesPath: tuyến REST đọc kho gói cập nhật (GET), chuyển sang ListPackages.
	PackagesPath = "/api/v1/packages"

	// PackagesRead: hành động phân quyền của việc xem kho: danh sách gói, tình trạng, mã
	// khoá công khai, chỗ trống. Cả ba vai trò; không theo phạm vi nhóm vì kho không gắn
	// với nhóm nào.
	PackagesRead = "packages.read"
	// PackagesWrite: hành động phân quyền của việc nhập, gửi tiếp, huỷ và xoá gói. Chỉ
	// Administrator; Update Service còn đòi phạm vi toàn bộ nhóm. Khai sẵn để bảng quyền
	// của Identity & Access đủ ngay từ đầu; tuyến dùng nó đến cùng phần nhập và xoá.
	PackagesWrite = "packages.write"
)

// kindNames là tên loại gói ở REST: đúng tên loại trong gói và tên thư mục khoá, để người
// vận hành thấy trên trang chữ nào thì tìm thư mục tên đó.
var kindNames = map[updatev1.StoredPackageKind]string{
	updatev1.StoredPackageKind_STORED_PACKAGE_KIND_AGENT:   string(packagecontract.KindAgent),
	updatev1.StoredPackageKind_STORED_PACKAGE_KIND_CONTENT: string(packagecontract.KindContent),
	updatev1.StoredPackageKind_STORED_PACKAGE_KIND_RULES:   string(packagecontract.KindRules),
}

// KindName đổi loại gói sang tên ở REST. Trả chuỗi rỗng khi giá trị là UNSPECIFIED hoặc
// ngoài enum.
func KindName(kind updatev1.StoredPackageKind) string { return kindNames[kind] }

// stateNames là tên tình trạng gói ở REST; trang Gói cập nhật của Console rẽ nhánh theo
// đúng các chuỗi này.
var stateNames = map[updatev1.PackageState]string{
	updatev1.PackageState_PACKAGE_STATE_AVAILABLE: "available", // Dùng được.
	updatev1.PackageState_PACKAGE_STATE_MISSING:   "missing",   // Thiếu tệp trong kho.
	updatev1.PackageState_PACKAGE_STATE_LOCKED:    "locked",    // Khoá ký đã bị gỡ khỏi server.
	updatev1.PackageState_PACKAGE_STATE_REMOVING:  "removing",  // Đang xoá, chờ bên nhận.
}

// StateName đổi tình trạng gói sang tên ở REST. Trả chuỗi rỗng khi giá trị là UNSPECIFIED
// hoặc ngoài enum.
func StateName(state updatev1.PackageState) string { return stateNames[state] }
