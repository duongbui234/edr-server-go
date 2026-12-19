package agentmanagementcontract

// MaxUplinkHolds giữ ảnh chụp dưới giới hạn gRPC và bộ nhớ truy vấn kho.
// Vượt giới hạn phải trả lỗi cả lượt đọc, vì cắt ảnh chụp làm hở dữ liệu.
// shortcut: giới hạn dưới kích thước trường multipart của ClickHouse 26.3, dùng bảng tham số ngoài khi lab cần nhiều khoảng hơn.
const MaxUplinkHolds = 1024
