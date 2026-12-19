package agentmanagementcontract

// MaxUplinkHolds giữ ảnh chụp dưới giới hạn gRPC và bộ nhớ truy vấn kho.
// Vượt giới hạn phải trả lỗi cả lượt đọc, vì cắt ảnh chụp làm hở dữ liệu.
const MaxUplinkHolds = 8192
