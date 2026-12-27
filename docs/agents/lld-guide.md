# Viết LLD

Một LLD xong khi người viết mã đọc một lượt là làm được, không phải tự quyết điều gì ảnh hưởng tới người dùng, dữ liệu hay container khác. Mẫu để noi theo là [LLD 9.9](../06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) và [06.17](../06-thiet-ke-chi-tiet/17-ioc.md), mỗi bản khoảng 500–600 dòng.

Luồng đi qua nhiều container là **LLD luồng 9.N**, tệp `09-NN-ten.md`, số lấy từ mục 9 của 04.3. Phần nằm trong một container là **06.NN**, tệp `NN-ten.md`. Luồng đã có LLD thì viết thêm vào bản đó.

Văn phong, chú thích trong khối mã, dòng **Thay đổi**, nhãn `Đã chốt` và số mục cố định theo `AGENTS.md`.

## Các bước

### 1. Đối chiếu với mã

Đọc ticket, spec, mục tương ứng của 04.3, ADR, các LLD liền kề và mã sẽ đổi. Nạp skill của từng vùng mã theo bảng trong `AGENTS.md`; gần như LLD nào cũng cần `change-impact`.

**Xong khi** có danh sách: từng nhu cầu của spec và điểm "để LLD chốt" sẽ nằm ở mục nào, và mọi câu "hiện đang có" đã được xem trong mã.

### 2. Viết bản nháp

Theo [khuôn](#khuôn) bên dưới. Thiết kế cần container, topic hay luồng khác 04.3 thì theo quy tắc ở 04.3 mục 18.

Gặp một lựa chọn, xét xem ai nên quyết:

- **Đã chốt** ở spec, ADR hay kế hoạch: dẫn số Q, giữ nguyên ý. Thấy cần đổi thì đưa thành một điểm Đ.
- **Người dùng nên biết**: đổi điều người dùng thấy, đổi quyền, mất dữ liệu, tốn tài nguyên rõ rệt, hoặc khó đảo ngược. Thành một điểm Đ ở mục 1.2, kèm hậu quả "Nếu không theo". Bước 5 nói ai chốt.
- **Còn lại**: chọn cách đơn giản nhất và ghi lý do ngay tại chỗ.

**Xong khi** mọi mục của khuôn có nội dung hoặc một câu nói vì sao không áp dụng.

### 3. Chạy thử

Trích SQL, Protobuf, VRL thẳng từ tài liệu rồi chạy, để thứ đã chạy đúng là thứ người ta đọc. Dùng container tạm theo phiên bản ghim, với role runtime của service; lab `edr-lab` của người dùng để nguyên. Phần Protobuf mới ghép vào một bản chép của `proto/` rồi chạy `buf lint`, `buf build`, `buf breaking`. Con số quyết định thiết kế thì đo; con số ước lượng thì ghi là ước lượng.

**Xong khi** mục Kiểm tra bản nháp ghi từng khối đã chạy hay chưa, trên phiên bản nào, ra kết quả gì.

### 4. Review độc lập

Tự soát theo [các câu hỏi soát lỗi](#câu-hỏi-soát-lỗi) trước. Sau đó giao một agent mới, chỉ đưa LLD, spec và tệp này, yêu cầu nó đối chiếu với mã và tìm kịch bản làm thiết kế sai. Đừng kể cho nó phần nào bạn tin là đúng.

**Xong khi** một vòng review không còn lỗi mất dữ liệu, sai quyền hay kẹt. Mỗi điểm nêu ra đã được sửa, hoặc có lý do ghi trong LLD; mỗi lỗi đã sửa có một ca ở mục Kiểm thử.

### 5. Tự duyệt

Người dùng ra quyết định lúc grill và không đọc LLD (người dùng, 27/12/2026). Người viết tự duyệt khi bước 1–4 đều đạt "Xong khi", vì bước 4 là lần cuối có người soát trước khi viết mã.

- Điểm Đ làm khác một điều người dùng đã chốt: hỏi trong chat và chờ trả lời. Nêu điều đang chốt, đề xuất, và hậu quả nếu giữ nguyên.
- Điểm Đ còn lại: chốt theo đề xuất, ghi `Đã chốt (tự duyệt, dd/mm/yyyy)`. Nhãn `(người dùng, …)` chỉ dành cho điều người dùng đã nói.

Thêm một dòng cho LLD vào [README của thư mục](../06-thiet-ke-chi-tiet/README.md). Gộp nhánh theo mục Commits and Pull Requests của `AGENTS.md` như mọi ticket. Trong chat, báo ngắn bằng lời thường: tính năng chạy thế nào, đã chốt điểm Đ nào và vì sao, phần nào chưa chạy thử.

**Xong khi** mọi điểm Đ đã có nhãn `Đã chốt`. Trước đó, Trạng thái là "Bản nháp" và chưa viết mã.

### 6. Sau khi duyệt

Đổi Trạng thái, đánh dấu từng điểm Đ, sửa các tài liệu ở mục "Tài liệu sửa sau khi duyệt", và sửa các ticket mà LLD làm đổi.

Khi viết mã mà phải khác LLD thì sửa LLD trong cùng commit, kèm dòng **Thay đổi** nêu số ticket. Khác với điều người dùng đã chốt thì hỏi trước.

## Khuôn

Thứ tự này dùng cho LLD mới. Mục 3 trở đi tách hoặc gộp theo nội dung, miễn mỗi dòng trong bảng có chỗ trả lời. Thêm phần vào LLD đã có thì nối vào cuối, để các số mục đang được dẫn đứng yên.

| Mục | Phải trả lời được |
| --- | --- |
| Đầu trang | Trạng thái, HLD cha (mục nào của 04.3), các dòng **Thay đổi** |
| 1. Mục tiêu và ranh giới | Người dùng làm được gì; phần nào dễ sai nhất; cái gì nằm ngoài. **1.1** bảng quyết định đã chốt theo số Q. **1.2** bảng điểm Đ: đề xuất, nếu không theo thì sao |
| 2. Ví dụ xuyên suốt | Một kịch bản thật có giờ, tên Máy và con số, đi từ đầu tới cuối. Các mục sau dùng lại đúng ví dụ này |
| Dữ liệu | Bảng, cột, ràng buộc, index, quyền của role; ai xoá dữ liệu cũ và khi nào; migration chạy thế nào trên bảng đang có dữ liệu |
| Trạng thái | Bảng chuyển trạng thái: từ đâu sang đâu, ai chuyển, trong giao dịch nào, tranh chấp thì ai thắng |
| Hợp đồng | Protobuf, topic, tuyến REST; mã lỗi và khi nào trả; bên cũ gặp trường hoặc giá trị mới thì sao |
| Quyền và kiểm toán | Hành động, vai trò, phạm vi nhóm, bản ghi kiểm toán của từng thao tác |
| Trang | Người dùng thấy gì lúc bình thường, lúc trống, lúc lỗi, lúc không đủ quyền |
| Hành vi khi lỗi | Bảng: tình huống, hệ thống làm gì, người dùng thấy gì. Có một dòng cho từng dịch vụ và kho mà phần này phụ thuộc |
| Cấu hình, số đo, triển khai | Biến và mặc định; số đo và ngưỡng cần chú ý; thứ tự nâng cấp; đường lùi |
| Kiểm thử | Bảng: seam, kịch bản, dấu hiệu đúng. Mỗi điểm Đ và mỗi dòng "Hành vi khi lỗi" có ít nhất một ca |
| Tài liệu sửa sau khi duyệt | Tài liệu nào, mục nào |
| Thứ tự làm | Các bước, mỗi bước chạy được riêng, dẫn số ticket |
| Việc còn mở | Bảng: việc, căn cứ, ai quyết, khi nào |
| Kiểm tra bản nháp | Kết quả của bước 3 |

Khối Go chỉ cần khi interface của module là một quyết định; còn lại để cho lúc viết mã.

**Protobuf có một nhà.** Mỗi tệp `.proto` có một LLD giữ bản chép, ghi ở đầu `scripts/proto-sync.sh`. Phần chưa có trong `proto/` đặt ở LLD mới, ghi rõ sẽ thêm vào tệp nào. Lúc viết mã thì chuyển nó sang khối của LLD đang giữ tệp đó.

## Câu hỏi soát lỗi

Đây là các lỗi mà review đã bắt được ở những LLD trước. Trả lời từng câu cho từng bảng, topic và vòng lặp trong thiết kế. `CODING_STANDARDS.md` giữ phần giới hạn tần suất, đồng hồ giữa hai máy, thử lại, loại trùng cảnh báo, bí mật và cấu hình; soát cả tệp đó.

**Dừng giữa chừng**

- Tiến trình chết trước commit, sau commit mà chưa báo offset, hoặc giữa hai bước: ai làm tiếp, và có làm hai lần không?
- Máy mất điện khi đang giữ khoá trong giao dịch: khoá được nhả sau bao lâu?

**Bản tin**

- Tới hai lần, tới ngược thứ tự, tới rất muộn: kết quả có giống nhau không?
- Bản tin hỏng, hoặc quá lớn nên broker không bao giờ nhận: nó có chặn những bản tin sau không?

**Khôi phục và đồng hồ**

- PostgreSQL trở về bản sao cũ, khi dịch vụ đã dừng và khi vẫn đang chạy: điều gì mất, điều gì chạy lại, số phiên bản lùi thì sao?
- Đồng hồ của PostgreSQL, ClickHouse hay Agent lùi: mốc nào sai theo?
- Topic bị xoá rồi tạo lại: bên đọc và bên gửi có tự chạy tiếp không?

**Nhiều người và nhiều tiến trình**

- Hai người sửa cùng lúc, hoặc quyết định dựa trên trang đã cũ: người sau có được báo không?
- Mọi đường ghi có khoá các dòng theo cùng thứ tự không?

**Trần**

- Mỗi danh sách, thông điệp gRPC, bản ghi và truy vấn có trần nào? Chạm trần thì người dùng có biết không, hay kết quả bị cắt mà trông như đủ?
- Một Máy, một IoC hay một người dùng ồn có chiếm hết phần của những cái khác không?

**Nâng cấp**

- Bên cũ và bên mới chạy song song ở từng bước triển khai: bên nào gặp thứ nó không hiểu?
- Migration đụng ràng buộc, index hay cột cũ nào, tên thật trong database là gì, và khoá bảng bao lâu?
- Lùi lại bản cũ sau khi đã có dữ liệu mới thì sao?

**Quyền**

- Mọi đường đọc và ghi có đi qua cùng một điều kiện phạm vi nhóm không, kể cả mở thẳng bằng ID, xuất tệp, con số tổng?
- RPC và topic mới đã có trong danh sách được phép của service và ACL của Redpanda chưa?
