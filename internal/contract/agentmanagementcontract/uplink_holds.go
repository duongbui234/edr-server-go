package agentmanagementcontract

// MaxUplinkHolds là số khoảng chặn tối đa trong một ảnh chụp GetUplinkHolds,
// để ảnh chụp nằm dưới giới hạn thông điệp gRPC và dưới kích thước trường
// multipart mà ClickHouse 26.3 nhận khi Event Search gửi các khoảng làm
// tham số truy vấn. Vượt giới hạn thì trả lỗi cả lượt đọc (503), vì cắt ảnh
// chụp làm hở dữ liệu lẽ ra phải ẩn.
//
// Đề xuất của người viết, chưa chốt (06.1 việc mở 17): mỗi Agent không đọc
// được kho tạo 3 khoảng NULL, nên hơn khoảng 340 Agent như vậy là mọi lượt
// đọc sự kiện trả 503 tới khi đối soát (receive-hold reconcile) thay chúng
// bằng khoảng theo epoch. Khi cần nhiều khoảng hơn, chuyển sang bảng tham số
// ngoài của ClickHouse thay vì nâng giới hạn này.
const MaxUplinkHolds = 1024
