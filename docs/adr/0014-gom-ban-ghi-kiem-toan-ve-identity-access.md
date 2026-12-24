# Gom bản ghi kiểm toán về Identity & Access, giữ bản gốc tại chỗ

Status: accepted (người dùng, 23/12/2026, grill Phase 3, Q19). Tên topic `audit` cũng đã chốt (người dùng, 23/12/2026, khi duyệt PR #5). Khuôn bản tin và các điểm ở cuối trang đã chốt cùng thiết kế chi tiết (người dùng, 24/12/2026).

Mỗi service ghi kiểm toán vào database của chính nó, cùng giao dịch với thao tác (04.3 mục 9.8 bước 12). Nhờ vậy không có thao tác nhạy cảm nào thành công mà thiếu bằng chứng. Đổi lại, bằng chứng nằm rải ở năm database: Agent Management, Identity & Access, Event Search, Alert Management và công cụ DLQ. Phase 3 thêm Detection engine là sáu. Câu hỏi thường gặp nhất, "người này đã làm gì hôm qua", vì vậy phải hỏi sáu nơi.

Từ Phase 3, mỗi service gửi thêm **một bản sao** của từng bản ghi kiểm toán lên một topic riêng. Identity & Access đọc topic đó, lưu vào một kho gom và là nơi duy nhất trả lời trang **Kiểm toán**. Bản gốc vẫn ở chỗ cũ và vẫn là bằng chứng chính. Chỉ Administrator được xem và xuất.

Bản sao đi bằng Transactional Outbox như [ADR 0005](0005-outbox-cho-canh-bao-quan-tri-va-dang-ky.md): dòng chờ gửi ghi cùng giao dịch với bản gốc, tiến trình nền gửi sau khi commit. Bên nhận loại bản gửi lại theo ID của bản ghi kiểm toán, ID này đã do nơi ghi cấp sẵn.

## Considered Options

- **Hỏi từng service mỗi lần mở trang rồi ghép lại.** Không thêm topic. Nhưng một service dừng là trang thiếu một phần đúng lúc cần điều tra, và phân trang theo giờ qua sáu nguồn vừa chậm vừa dễ sót. Mỗi service cũng phải mở quyền đọc bảng kiểm toán cho role runtime, vốn đang chỉ được thêm.
- **Ghi thẳng vào kho gom, bỏ bản gốc.** Ghi kiểm toán khi đó nằm ngoài giao dịch của thao tác: hoặc thao tác xong mà không có bằng chứng, hoặc Identity & Access dừng thì mọi thao tác dừng theo.
- **Identity & Access đọc thẳng database của service khác.** Trái [ADR 0002](0002-database-va-role-rieng-cho-tung-service.md).
- **Lưu bản gom ở ClickHouse.** Hợp với lượng ghi lớn, nhưng ClickHouse không có khoá duy nhất để loại bản gửi lại. Lượng kiểm toán đến từ thao tác của người, PostgreSQL đủ sức.

## Consequences

- Bản ghi mới hiện trên trang Kiểm toán chậm vài giây. Bus dừng thì chậm hơn nhưng không mất, và thao tác của người dùng không bị chặn.
- Trang Kiểm toán phải nói rõ dữ liệu có tới lúc nào, để người xem không hiểu "chưa thấy" là "không có".
- Kho gom chỉ cho thêm và đọc. Quy tắc này giống bảng gốc; việc xoá theo hạn 365 ngày chạy bằng quyền riêng.
- Service bị chiếm có thể gửi bản sao giả mang tên service khác, vì quyền trên bus chỉ chặn theo topic. Nó không sửa được bản gốc của service khác, nên khi nghi ngờ thì đối chiếu với bản gốc.
- Công cụ `edr-dlq` chạy theo lệnh, không có tiến trình nền. Cách nó gửi dòng chờ phải nêu trong thiết kế chi tiết.
- Bản ghi có trước khi nâng cấp chưa nằm trong kho gom. Thiết kế chi tiết phải quyết có chép lại hay không.

## Đã chốt ở thiết kế chi tiết

**Đã chốt** (người dùng, 24/12/2026), chi tiết ở [06.23 mục 8](../06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md#8-kiểm-toán-gom-phase-3-đợt-4):

- Topic `audit` dùng key là ID bản ghi kiểm toán, giữ 7 ngày như `alert`. Topic chở thêm mốc đầy đủ, key là tên nơi gửi.
- Bản tin mang đúng các cột của bảng kiểm toán, không thêm gì ngoài đó. Cột `operation_reason` có thể là chữ người dùng đã gõ.
- Mỗi service có số đo cho dòng chờ gửi cũ nhất, để biết bản gom đang chậm bao lâu.
- Dòng chờ do trigger của PostgreSQL ghi, nên mã ghi kiểm toán không đổi. Identity & Access ghi bản ghi của mình thẳng vào kho gom, không qua topic.
- Bản ghi có trước nâng cấp được chép sang. Xoá theo hạn 365 ngày làm sau.
