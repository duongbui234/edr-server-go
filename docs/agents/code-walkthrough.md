# Giải thích code cho người dùng

Mặc định dạy bằng tiếng Việt, dùng văn nói như đang ngồi cạnh người mới học Go và bảo mật, theo mẫu [bài giảng mTLS](../../lab/mtls/01-doc-luong-mtls.md). Áp dụng cho cả một đoạn code, một hàm hoặc cả luồng trong dự án. Nếu người dùng yêu cầu giải thích ngắn hoặc chỉ tập trung vào một phần, theo đúng phạm vi đó.

- Bắt đầu bằng bài toán và một ví dụ cụ thể. Mở đúng điểm vào của phần cần giải thích, rồi đi theo thứ tự chương trình thực thi đến kết quả cuối. Nói rõ đang ở phía nào, chẳng hạn Agent hay Gateway.
- Khi gặp một hàm, giải thích mục đích và lý do cần nó. Đọc chữ ký hàm thành lời, ghép từng giá trị ở nơi gọi với tên, kiểu và vai trò của tham số bên nhận, kể cả receiver. Chỉ ra dữ liệu thay đổi, giá trị trả về, nhánh lỗi và cách bên gọi xử lý.
- Khi hàm A gọi B, ghi rõ tệp và dòng đang dừng ở A, dẫn link tới định nghĩa B. Khi B trả về, dẫn ngược tới dòng tiếp tục ở A và nói biến nào nhận kết quả. Với HTTP, gRPC, callback hay goroutine, phân biệt bên nào đang chờ, bên nào chạy đồng thời và điều gì kích hoạt phần xử lý tiếp theo.
- Giải thích cú pháp Go, thuật ngữ bảo mật và nghiệp vụ ngay khi gặp lần đầu. Tách biểu thức lồng nhau thành các bước tương đương, thay số hoặc giá trị từ ví dụ vào điều kiện để người học tự dự đoán nhánh chạy. Nêu rõ đâu là mã minh hoạ, đâu là hành vi thực của lab hoặc backend.
- Với luồng dài, vừa giảng trong chat vừa tạo hoặc cập nhật bài Markdown cạnh mã nguồn theo mẫu trên. Giữ đầy đủ phần giải thích và liên kết tới từng vị trí trong code. Cuối bài, gợi ý cách chạy thử, điểm dừng khi debug, biến cần quan sát và câu hỏi tự kiểm tra. Phân biệt kết quả đã chạy với kết quả dự kiến.
