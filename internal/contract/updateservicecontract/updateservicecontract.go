// Package updateservicecontract giữ tuyến REST, hành động phân quyền, cỡ phần tải lên và mã
// lỗi mà API Gateway, Identity & Access và Update Service cùng dùng (06.20 mục 9.5 và 10).
package updateservicecontract

import (
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

const (
	// PackagesPath: tuyến REST đọc kho gói cập nhật (GET), chuyển sang ListPackages.
	PackagesPath = "/api/v1/packages"
	// PackagePath: xoá một gói (DELETE), chuyển sang RemovePackage.
	PackagePath = PackagesPath + "/{package_id}"
	// PackageUploadsPath: tuyến REST mở một lượt tải lên (POST), chuyển sang BeginUpload.
	PackageUploadsPath = "/api/v1/package-uploads"
	// PackageUploadPath: xem tiến độ một lượt (GET), chuyển sang GetUpload.
	PackageUploadPath = PackageUploadsPath + "/{upload_id}"
	// PackageUploadContentPath: gửi một phần của tệp (PUT, thân là byte thô, ?offset=N),
	// chuyển sang AppendUpload.
	PackageUploadContentPath = PackageUploadPath + "/content"
	// PackageUploadCancelPath: huỷ lượt đang nhận (POST), chuyển sang CancelUpload.
	PackageUploadCancelPath = PackageUploadPath + "/cancel"

	// PackagesRead: hành động phân quyền của việc xem kho: danh sách gói, tình trạng, mã
	// khoá công khai, chỗ trống. Cả ba vai trò; không theo phạm vi nhóm vì kho không gắn
	// với nhóm nào.
	PackagesRead = "packages.read"
	// PackagesWrite: hành động phân quyền của việc nhập, gửi tiếp, huỷ và xoá gói. Chỉ
	// Administrator; Update Service còn đòi phạm vi toàn bộ nhóm.
	PackagesWrite = "packages.write"
)

const (
	// PartBytes là cỡ mỗi phần của lượt tải lên: 4 MiB, trừ phần cuối (06.20 mục 6.1). Mỗi
	// phần là một yêu cầu HTTP, nên số này cũng là trần bộ nhớ mà API Gateway giữ cho một
	// gói. Phần đầu của gói luôn nằm gọn trong phần đầu tiên, vì MaxHeaderBytes nhỏ hơn nhiều.
	PartBytes = 4 << 20
	// MaxUploadBytes là cỡ lớn nhất của một tệp .edrpkg: tổng cỡ các tệp lớn nhất của mọi
	// loại gói, cộng phần đầu dài nhất. Cùng con số với CHECK của bảng package_upload.
	MaxUploadBytes = 1<<30 + packagecontract.MaxHeaderBytes
	// MaxMessageBytes là trần một thông điệp mà cổng gRPC của Update Service nhận. Mặc định
	// của gRPC là đúng 4 MiB, không còn chỗ cho danh tính người gọi đi cạnh phần dữ liệu.
	MaxMessageBytes = PartBytes + 64<<10
	// MaxFileNameRunes là số ký tự tối đa của tên tệp người dùng chọn.
	MaxFileNameRunes = 255
)

// Domain là ErrorInfo.domain của mọi lỗi Update Service trả cho API Gateway.
const Domain = "update-service.edr"

// OffsetMetadata là khoá trong metadata của lỗi ReasonUploadOffset: số byte server đã
// nhận, dạng số thập phân. Console gửi tiếp từ đó.
const OffsetMetadata = "received_bytes"

// Mã của Update Service (06.20 mục 9.5), ngoài các mã mà bản thân gói quyết định ở
// packagecontract. Nhóm thứ nhất là lý do từ chối gói, ghi vào error_code của lượt và vào
// kiểm toán; Console đổi mỗi mã thành một câu. Không đổi chữ của mã đã phát hành.
const (
	// ReasonVersionReused: phiên bản này đã gắn với một nội dung khác, kể cả gói đã xoá.
	ReasonVersionReused packagecontract.Reason = "PACKAGE_VERSION_REUSED"
	// ReasonNotNewer: gói luật cũ hơn bản lớn nhất từng nhập của cùng tên.
	ReasonNotNewer packagecontract.Reason = "PACKAGE_NOT_NEWER"
	// ReasonLimit: kho đã đủ số gói của loại này, hoặc đủ số phiên bản của tên gói luật này.
	ReasonLimit packagecontract.Reason = "PACKAGE_LIMIT"
	// ReasonSignatureLimit: gói đã đủ chữ ký số của các khoá đang tin, không thêm được nữa.
	ReasonSignatureLimit packagecontract.Reason = "PACKAGE_SIGNATURE_LIMIT"
	// ReasonRemoving: đúng gói này đang được xoá; thử lại sau.
	ReasonRemoving packagecontract.Reason = "PACKAGE_REMOVING"
	// ReasonStoreFailed: server không đọc ghi được kho gói, thử lại cũng không xong.
	ReasonStoreFailed packagecontract.Reason = "PACKAGE_STORE_FAILED"
)

// Nhóm thứ hai là reason của lỗi gRPC và REST: yêu cầu không làm được, còn gói thì chưa
// bị xét. Lượt tải lên giữ nguyên.
const (
	// ReasonUploadActive: đang có một lượt khác; cả hệ thống mỗi lúc một lượt (Đ3).
	ReasonUploadActive = "PACKAGE_UPLOAD_ACTIVE"
	// ReasonUploadOffset: phần gửi lên không nối tiếp chỗ server đã nhận.
	ReasonUploadOffset = "PACKAGE_UPLOAD_OFFSET"
	// ReasonUploadClosed: lượt đã kết thúc hoặc đang kiểm, không nhận thêm và không huỷ được.
	ReasonUploadClosed = "PACKAGE_UPLOAD_CLOSED"
	// ReasonUploadBusy: API Gateway đang nhận một phần khác. Do Gateway tự trả.
	ReasonUploadBusy = "PACKAGE_UPLOAD_BUSY"
	// ReasonPartSize: phần không dài đúng PartBytes, hoặc phần cuối không vừa đủ tệp.
	ReasonPartSize = "PACKAGE_PART_SIZE"
	// ReasonStoreFull: ghi phần này xong thì đĩa còn trống dưới mức phải giữ.
	ReasonStoreFull = "PACKAGE_STORE_FULL"
)

// Nhóm thứ ba là vì sao một gói không xoá được. Là reason của lỗi gRPC và REST, và cũng nằm trong cột
// package.remove_error vì kết quả có thể tới sau khi yêu cầu xoá đã xong.
const (
	// ReasonPackageInUse: Agent Management trả lời gói đang được dùng, ví dụ đang là phiên bản đích.
	ReasonPackageInUse = "PACKAGE_IN_USE"
	// ReasonCatalogRejected: Agent Management không hiểu yêu cầu. Hai dịch vụ lệch bản; gọi lại cũng vậy.
	ReasonCatalogRejected = "CATALOG_REJECTED"
	// ReasonRemoveUnsupported: Detection engine đang giữ gói luật này, nên không xoá được từ trang Gói cập nhật;
	// gỡ nó ở trang Luật.
	ReasonRemoveUnsupported = "PACKAGE_REMOVE_UNSUPPORTED"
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

// useNames là tên ở REST của việc mà gói đang được dùng, trùng chữ với cột package.uses.
var useNames = map[updatev1.PackageUseKind]string{
	updatev1.PackageUseKind_PACKAGE_USE_KIND_UNSPECIFIED: "unknown",  // Việc mà bản này chưa biết: vẫn phải hiện là đang dùng.
	updatev1.PackageUseKind_PACKAGE_USE_KIND_TARGET:      "target",   // Phiên bản đích của một nhóm.
	updatev1.PackageUseKind_PACKAGE_USE_KIND_RELEASED:    "released", // Bộ nhận diện đang phát hành.
	updatev1.PackageUseKind_PACKAGE_USE_KIND_TRIAL:       "trial",    // Đang thử hoặc đang bị giữ lại.
	updatev1.PackageUseKind_PACKAGE_USE_KIND_PREVIOUS:    "previous", // Bản trước, để quay lại.
}

// UseName đổi việc đang dùng gói sang tên ở REST và trong database. Giá trị ngoài enum thành "unknown".
func UseName(use updatev1.PackageUseKind) string {
	if name, ok := useNames[use]; ok {
		return name
	}
	return useNames[updatev1.PackageUseKind_PACKAGE_USE_KIND_UNSPECIFIED]
}

// PackageUse đổi tên trong database sang giá trị của hợp đồng; tên lạ thành UNSPECIFIED.
func PackageUse(name string) updatev1.PackageUseKind {
	for use, candidate := range useNames {
		if candidate == name {
			return use
		}
	}
	return updatev1.PackageUseKind_PACKAGE_USE_KIND_UNSPECIFIED
}

// uploadStateNames là tên tình trạng lượt tải lên ở REST, trùng chữ với cột
// package_upload.state.
var uploadStateNames = map[updatev1.UploadState]string{
	updatev1.UploadState_UPLOAD_STATE_RECEIVING: "receiving", // Đang chờ phần kế tiếp.
	updatev1.UploadState_UPLOAD_STATE_VERIFYING: "verifying", // Đang kiểm mã băm.
	updatev1.UploadState_UPLOAD_STATE_DONE:      "done",      // Gói đã ở trong kho.
	updatev1.UploadState_UPLOAD_STATE_FAILED:    "failed",    // Bị từ chối.
	updatev1.UploadState_UPLOAD_STATE_CANCELLED: "cancelled", // Có người huỷ.
	updatev1.UploadState_UPLOAD_STATE_EXPIRED:   "expired",   // Quá lâu không có phần mới.
}

// UploadStateName đổi tình trạng lượt tải lên sang tên ở REST và trong database. Trả chuỗi
// rỗng khi giá trị là UNSPECIFIED hoặc ngoài enum.
func UploadStateName(state updatev1.UploadState) string { return uploadStateNames[state] }

// UploadState đổi tên trong database sang giá trị của hợp đồng. Trả UNSPECIFIED khi tên lạ,
// ví dụ mã cũ đọc phải tình trạng mà bản sau mới thêm.
func UploadState(name string) updatev1.UploadState {
	for state, candidate := range uploadStateNames {
		if candidate == name {
			return state
		}
	}
	return updatev1.UploadState_UPLOAD_STATE_UNSPECIFIED
}
