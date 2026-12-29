// Package updateservicecontract giữ tuyến REST và hành động phân quyền mà API Gateway,
// Identity & Access và Update Service cùng dùng (06.20 mục 9.5 và 10).
package updateservicecontract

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
