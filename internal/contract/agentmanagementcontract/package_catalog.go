package agentmanagementcontract

// Phần của hợp đồng Update Service → Agent Management mà package_catalog.proto không mô tả được
// (06.20 mục 8.1, 8.2 và 9.3).
const (
	// MaxCatalogPackages là số gói tối đa trong một lần SyncPackages. Kho thường có nhiều nhất 15
	// gói Agent và bộ nhận diện; nhận lại từ kho có thể làm nhiều hơn. Quá số này là
	// INVALID_ARGUMENT, nên bên gửi phải tự biết để không gửi hỏng mãi.
	MaxCatalogPackages = 200

	// PackageInUse là reason của FAILED_PRECONDITION khi RetirePackage xin xoá một phiên bản đang
	// được dùng, ví dụ đang là phiên bản đích của một nhóm. Gọi lại ngay cũng vẫn như vậy.
	PackageInUse = "PACKAGE_IN_USE"
)
