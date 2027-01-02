# LLD luồng 9.4 · Loại trừ quét, chặn ứng dụng và tệp cách ly

**Trạng thái** Đã duyệt (người dùng, 26/12/2026) cho Đợt 3 của Phase 4, đã có mã ([ticket 26](../../.scratch/phase-4-policy-lenh/issues/26-lld-loai-tru-chan-ung-dung-cach-ly.md)). Mục 18 tới 29, tình trạng lớp bảo vệ của Phase 6: đã duyệt (tự duyệt, 30/12/2026, sau ba vòng review độc lập); bốn bước ở mục 28 đã có mã ([ticket 20](../../.scratch/phase-6-cap-nhat-bao-cao/issues/20-tinh-trang-lop-bao-ve.md)). HLD cha là [04.3 mục 9.4](../03-kien-truc-backend.md). Đường gửi lệnh và policy xuống Agent nằm ở [LLD 9.3](09-03-gui-xuong-agent.md); bản này chỉ thêm phần mới vào đường đó.

**Thay đổi 26/12/2026** Bản đầu, viết theo Q5, Q8, Q15, Q16, Q20, Q21, Q26, Q28, Q31 của Phase 4 (người dùng, 25/12/2026). Mười một điểm Đ1–Đ11 là đề xuất của người viết, chưa chốt. Sửa theo: tài liệu này, [danh mục LLD](README.md). Chưa sửa theo: các tài liệu ở mục 14, chờ duyệt.

**Thay đổi 26/12/2026** **Đã chốt** (người dùng, 26/12/2026): duyệt cả mười một điểm Đ1–Đ11. Sửa theo: mục 1.2, 16 (việc mở 1), [04.3](../03-kien-truc-backend.md) v1.13, [LLD 9.3](09-03-gui-xuong-agent.md) việc mở 3 và 5, [06.23](23-danh-tinh-va-quan-tri.md) mục 1.2, kế hoạch, `GLOSSARY.md`, spec và ticket 27, 29–31 của Phase 4. Chưa sửa theo: các mục còn lại ở mục 14, đổi cùng mã.

**Thay đổi 26/12/2026** Ticket 27–33, viết mã và review cả đợt. Không đổi điểm nào trong Đ1–Đ11, trừ (1); các điểm dưới đây là **đề xuất của người viết, chưa chốt**, chờ người dùng xem ở PR Đợt 3. (1) Chặn ứng dụng xét **mọi tệp được dùng để tạo tiến trình**, không chỉ `.exe` như bản đã duyệt: ticket 28 đòi đổi tên tệp vẫn bị chặn, mà đổi đuôi là cách lách dễ nhất. Sửa theo: mục 3.2. (2) Trần cho luồng SCAN của một Agent, là Đ12. Sửa theo: mục 1.2, 5.4, 11, 12, 13. (3) Agent làm tiếp việc cách ly dở ngay khi ghi được đĩa, không chờ khởi động lại; mỗi lúc chỉ một bản kê chờ gửi; tên tạm bị chiếm thì báo Lỗi. Sửa theo: mục 7. (4) Bỏ ký tự đổi hướng chữ khỏi tên và đường dẫn. Sửa theo: mục 5.3. (5) Trang Nhóm có nút bỏ cả danh sách đang nằm dưới khoá, và hỏi khi người khác đổi đúng mục đang sửa dở. Sửa theo: mục 10. (6) Thêm index theo bản cài cho ngoại lệ. Sửa theo: mục 4.1. Các tài liệu ở mục 14 đã sửa cùng mã. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** **Đã chốt** (người dùng, 26/12/2026), khi xem PR Đợt 3: điểm (1) và (2) của dòng trên. (1) Chặn ứng dụng xét mọi tệp dùng để tạo tiến trình, không chỉ `.exe`. (2) Đ12, trần luồng SCAN của một Agent. Sửa theo: Trạng thái, mục 1.2, 3.2, 5.4, việc mở 5, [06.1](01-giao-tiep-agent-server.md), [04.3](../03-kien-truc-backend.md) v1.15. Chưa sửa theo: không có. Các điểm (3)–(6) của dòng trên vẫn là đề xuất.

**Thay đổi 27/12/2026** **Đã chốt** (người dùng, 27/12/2026), giữ nguyên như mã đang chạy: các điểm (3)–(6) của dòng ticket 27–33. (3) Cách Agent làm tiếp việc cách ly dở, một bản kê chờ gửi, tên tạm bị chiếm. (4) Bỏ ký tự đổi hướng chữ. (5) Nút bỏ cả danh sách dưới khoá và câu hỏi khi người khác đổi đúng mục đang sửa. (6) Index theo bản cài cho ngoại lệ. Dòng này giải quyết câu "vẫn là đề xuất" của dòng trên; dòng ticket 27–33 không còn điểm nào chưa chốt. Sửa theo: tài liệu này. Chưa sửa theo: không có.

**Thay đổi 30/12/2026** Thêm **bản nháp** phần tình trạng lớp bảo vệ, theo Q9, Q13, Q24, Q28 của Phase 6 (người dùng, 29/12/2026); ticket 15 của Phase 6. Mục 1 tới 17 giữ nguyên. (1) Mục 18 tới 29, gồm năm điểm Đ13–Đ17, đều là đề xuất của người viết, chưa chốt. (2) Phần phát hành bộ nhận diện nằm ở [06.20 mục 20 tới 40](20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện). Sửa theo: tài liệu này, 06.20, [danh mục LLD](README.md), ticket 20. Chưa sửa theo: các tài liệu ở mục 28, chờ duyệt.

**Thay đổi 30/12/2026** Sửa bản nháp phần tình trạng lớp bảo vệ theo **review vòng 1**. Không có quyết định mới của người dùng; mọi điểm vẫn là đề xuất của người viết, chưa chốt. (1) Ba lỗi chặn: `Status` thiếu trường này không còn xoá bộ đếm; Máy đang nối mà ngừng báo là "Chưa biết", và `Status` tới thưa vẫn được cộng; đợt chung đã nguội không hút Máy lẻ. Sửa theo: mục 19, 20, 21, 22.1, 23, 24. (2) Cảnh báo chung gửi theo lô sau 90 giây, cảnh báo ghi trạng thái và lý do. Sửa theo: mục 22.2, 22.4. (3) Thiếu bộ nhận diện chỉ được đếm khi bản cài từng bật. Sửa theo: mục 20, 24. (4) Đ14, Đ15, Đ17 chuyển sang **chờ người dùng trả lời**; Đ14 đổi đề xuất sang "vẫn báo khi Máy im lặng". Thêm Đ18, Đ19, Đ20. Sửa theo: mục 18.2, 18.3, 20.1. (5) Giới hạn chấp nhận và bảng xử lý từng dòng review. Sửa theo: mục 25.1, 29. Sửa theo, cho cả năm: mục 27, ticket 20 và 26 của Phase 6. Chưa sửa theo: các tài liệu ở mục 28, chờ duyệt; [danh mục LLD](README.md) còn ghi phần này chưa review; ticket 35 của Phase 6 còn ghi khôi phục database không sinh cảnh báo thứ hai.

**Thay đổi 30/12/2026** Tình trạng lớp bảo vệ: ghi ba quyết định của người dùng, và sửa theo **review vòng 2**. (1) **Đã chốt** (người dùng, 30/12/2026): Q40, tắt rồi mất kết nối vẫn cảnh báo khi Máy đã báo đang tắt được khoảng 1 phút (Đ14); Q41, quá 20 Máy rải rác trong một giờ thì giữ cảnh báo riêng và thêm một cảnh báo chung (Đ17); Q42, 15 phút cộng dồn, bật liền đủ 5 phút mới tính lại (Đ15). Bỏ các lựa chọn còn lại của ba điểm này. Sửa theo: mục 18.1, 18.2, 18.3, 20.1, việc mở 7. Các số (2)–(5) là đề xuất của người viết, chưa chốt. (2) Tắt máy bình thường không còn thành báo động: Agent giữ trạng thái trước đó lúc dừng (Đ22); server chỉ tính khi đã chắc là đang tắt, và dùng một điều kiện ở mọi nơi (Đ21). Nối chốc lát rồi mất vẫn bị báo. `Status` trống không làm quên trạng thái đã biết. Sửa theo: mục 19, 20, 20.1, 21, 22.1, 23, 24. (3) Đợt chung chỉ nhận Máy trong một giờ (Đ18); cảnh báo riêng không còn kẹt sau đợt chung đang đợi. Sửa theo: mục 22.1, 22.4. (4) Máy chưa từng có bộ nhận diện được báo sau 4 giờ nối mạng (Đ19); con số này **chờ người dùng**. Sửa theo: mục 18.3, 20, 22.2, việc mở 9. (5) Giới hạn chấp nhận, ca 34–47, và kết quả thử. Sửa theo: mục 25.1, 27, 29. Sửa theo, cho cả năm: ticket 20, 26 và 35 của Phase 6; ticket 35 không còn ghi sai như dòng trên nêu. Chưa sửa theo: các tài liệu ở mục 28, chờ duyệt; [danh mục LLD](README.md) còn ghi phần này chưa review.

**Thay đổi 30/12/2026** Tình trạng lớp bảo vệ: sửa theo **review vòng 3**. Không có quyết định mới của người dùng; các số dưới đây là đề xuất của người viết, chưa chốt. (1) `Status` cũ còn trong hàng đợi không còn thành báo động giả: quãng mất kết nối chỉ được cộng khi phiên sau nói tắt đủ 45 giây, nên cảnh báo sau khi nối lại muộn hơn 45 tới 105 giây; Agent giữ nhiều nhất một `Status` chưa được Ack. Sửa theo: mục 18.2 (Đ21), 20, 21.1, 21.3, 25. (2) Máy được chép vào cảnh báo chung vẫn đếm theo giờ của chính nó, nên không hút Máy lẻ vào đợt cũ (Đ18). Máy vừa nối lại mà chưa chắc thì chưa được đếm. Sửa theo: mục 18.2, 22.1, 22.2. (3) `Status` giữ chỗ ở phiên cũ mà lên bus ở phiên mới được coi là một phiên riêng. Sửa theo: mục 20. (4) `command restored` quên các đợt chưa cảnh báo của bản sao; câu "không cần thêm việc gì vào `command restored`" của bản trước là sai. Sửa theo: mục 19, 20, 25.1. (5) Cảnh báo về Máy đã im lặng không nêu số phút. Sửa theo: mục 20.1, 22.2, 23. (6) Máy ngủ thì Agent xử như dừng, thức dậy xử như khởi động (Đ22). Sửa theo: mục 18.2, 21.1, 25.1. Sửa theo, cho cả sáu: mục 27 (ca 4, 11, 33, 37, 39, và 48–54 mới), 28, 29, ticket 20 và 35 của Phase 6. Mục 18.3 giữ nguyên, còn chờ người dùng. Chưa sửa theo: các tài liệu ở mục 28, chờ duyệt; trong đó mục 10.3 của [LLD 9.3](09-03-gui-xuong-agent.md) chưa có việc mới của `command restored`.

**Thay đổi 30/12/2026** Tình trạng lớp bảo vệ: đổi một câu lệnh theo 06.20, sau review vòng 2 của phần bộ nhận diện. Câu hỏi "server có bản nào để giao cho Máy này không" xét gói có trong danh mục, không xét nội dung có rỗng không: từ nay nội dung luôn kèm danh sách bản đang bị rút, nên không có bản nào để giao thì nó vẫn khác rỗng. Ý nghĩa của câu này không đổi. Sửa theo: mục 20. Chưa sửa theo: như dòng trên.

**Thay đổi 30/12/2026** Tình trạng lớp bảo vệ: duyệt mục 18 tới 29; ticket 15 của Phase 6. Chưa có mã. (1) **Đã chốt** (người dùng, 30/12/2026, Q43): Máy nối với server đủ 4 giờ mà chưa có bộ nhận diện nào thì cảnh báo; bỏ hai phương án kia. Câu lệnh không đổi. Sửa theo: mục 18.1, 18.2 (Đ19), 18.3, 27 (ca 44), 28 (bước 4, việc mở 9), 29. (2) **Đã chốt** (tự duyệt, 30/12/2026): Đ13, Đ16, Đ18 tới Đ22 theo đề xuất. Review vòng 3 không còn lỗi mất dữ liệu, sai quyền hay kẹt; phần sửa theo vòng đó và câu lệnh đổi ở dòng trên không có vòng review riêng, chỉ được kiểm bằng mô hình và SQL. Sửa theo: Trạng thái, mục 18, 18.2. (3) Quãng "đang dừng" của Agent tính từ dấu dừng ở 06.20, không phải sổ chạy thử của 06.21, vì từ review vòng 4 của 06.20 hai bên giữ hai sổ. Sửa theo: mục 21.1. (4) Các dòng trên ghi "Chưa sửa theo: các tài liệu ở mục 28, chờ duyệt", gồm mục 10.3 của LLD 9.3: đã sửa. Sửa theo: 04.3 v1.59, 06.1, LLD 9.3, `GLOSSARY.md`, [danh mục LLD](README.md), ticket 15, 20, 25, 26, 35. Chưa sửa theo: các chỗ "cùng mã" ở mục 28, làm ở ticket 20; cột "Ghi ở" của kế hoạch, sửa lúc gộp vào `phase6/dot-1`.

**Thay đổi 30/12/2026** Chốt việc mở 8. (1) **Đã chốt** (người dùng, 30/12/2026, Q44): SOC Analyst có một trong các nhóm của một cảnh báo chung thì đóng được cả cảnh báo. Không đổi luật và không đổi câu SQL nào. Sửa theo: mục 25.1, Việc còn mở, [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md) (Q44). Chưa sửa theo: không còn chỗ nào.

**Thay đổi 30/12/2026** Ticket 20 của Phase 6, bước 1 tới 3. Không có quyết định mới của người dùng và không đổi luật nào; chỉ sửa chỗ tài liệu lệch với câu lệnh và mã. (1) Câu ở mục 22.1 ép kiểu ba tham số (`$3::text`, `$4::text`, `$5::bigint`): thiếu thì PostgreSQL từ chối câu lệnh. Sửa theo: mục 22.1. (2) `SystemAlert` thêm năm trường, không phải bốn: thêm `Action`. Sửa theo: mục 22.2, 28, [06.19](19-alert-management.md) mục 3.2. (3) Hai số ví dụ của phần gộp: 21 Máy cách nhau 2,5 phút ra 16 cảnh báo riêng (đã ghi 17); 150 Máy cách nhau 2 phút ra 15 cảnh báo riêng (đã ghi 20), số cảnh báo chung vẫn 5. Câu lệnh đúng như đã duyệt: Máy “sắp tới lượt” được đếm từ trước 5 phút. Sửa theo: mục 22.1, ca 42. Chưa sửa theo: mục 29 ghi lần chạy bản nháp ngày 30/12/2026, giữ nguyên chữ.

**Thay đổi 30/12/2026** Ticket 20 của Phase 6, bước 4: cảnh báo sau 4 giờ cho Máy chưa từng có bộ nhận diện đã có mã (Q43, người dùng, 30/12/2026; không đổi quyết định nào). (1) Câu "việc cần làm" của hàng thiếu bộ nhận diện dùng cho mọi cảnh báo riêng có lý do `no_content`, cả mốc 4 giờ lẫn mốc 15 phút của Máy có rồi mất, vì ở cả hai việc cần biết là Máy có tải được không (tự duyệt, 30/12/2026). Sửa theo: mục 22.2. Chưa sửa theo: không. Dòng này giải quyết việc còn lại của bước 4 mà dòng trên chưa làm.

**Thay đổi 02/01/2027** Theo [LLD 9.14](09-14-dashboard-va-so-lieu-theo-ngay.md) đã duyệt (tự duyệt, 02/01/2027). Bảng tiêu chí lớp bảo vệ do LLD đó giữ, nội dung không đổi. Từ ticket 26, `applyStatus` còn xoá mốc "bắt đầu đi sau" của bộ nhận diện khi Máy đi kịp. Sửa theo: mục 20, 24. Chưa sửa theo: không có; phần mã thuộc ticket 26.

## 1. Mục tiêu và ranh giới

Bộ quét của Agent đôi khi nhầm. Nó cách ly một tệp của phần mềm kế toán, và hôm nay server chỉ có một dòng lịch sử: không ai biết tệp nào đang bị giữ và không trả lại được. LLD này thêm bốn thứ:

| Phần | Người dùng làm được gì | Mục |
| --- | --- | --- |
| Loại trừ quét | Bảo Agent bỏ qua một thư mục, một tệp hoặc một mã SHA-256, cho cả nhóm Máy | 3, 4 |
| Chặn ứng dụng | Cấm một chương trình theo SHA-256 hoặc đường dẫn, cho cả nhóm Máy | 3, 4 |
| Tệp cách ly | Xem Agent đang giữ tệp nào trên từng Máy | 5 |
| Khôi phục và ngoại lệ tệp | Trả tệp về chỗ cũ mà lần quét sau không cách ly lại; gỡ ngoại lệ khi biết tệp là xấu | 6 |

**Phần dễ sai nhất là khôi phục.** Trả tệp về trước khi Agent biết tệp được phép thì bộ quét cách ly lại ngay. Cách làm: server chỉ gửi lệnh khôi phục **sau khi** Agent báo đã nhận danh sách ngoại lệ có tệp đó (mục 6.1).

Không có container, topic hay luồng mới. Ngoài phạm vi: cách ly một tệp từ xa (Q1), khôi phục nhiều tệp một lần, tải tệp cách ly về server, chặn theo chữ ký nhà phát hành, chặn DLL và script, nhập danh sách từ tệp, cảnh báo khi một chương trình bị chặn.

**Để nắm nhanh**, đọc mục 1, 2, 3.1, 6.1 và 10. Các mục còn lại là SQL, hợp đồng và ca kiểm thử cho người viết mã.

### 1.1 Đã chốt

**Đã chốt** (người dùng, 25/12/2026).

| Q | Quyết định |
| --- | --- |
| 5, 15 | Hai mục policy mới. Danh sách cộng dồn từ nhóm cha xuống, nhóm con chỉ thêm |
| 16 | Nhóm cha khoá một mục thì các nhóm bên dưới mất danh sách riêng ở mục đó, sau khi liệt kê và xác nhận |
| 8 | Ba vai trò cùng xem. Chỉ Administrator sửa policy. Administrator và SOC Analyst khôi phục tệp và gỡ ngoại lệ |
| 20 | Khôi phục tạo ngoại lệ cho đúng SHA-256 trên đúng Máy đó. Khôi phục thất bại, hết hạn hoặc bị huỷ thì gỡ ngoại lệ. Tệp không có mã băm thì không khôi phục được |
| 21 | Danh sách tệp cách ly dựng từ sự kiện, kèm bản kê đầy đủ Agent gửi khi khởi động và mỗi ngày, trên luồng SCAN |
| 26 | Loại trừ nhận thư mục, tệp, SHA-256. Chặn nhận tệp, SHA-256. Không nhận ký tự đại diện hay cả ổ đĩa. Mỗi mục có ghi chú. Tối đa 500 mục cho mỗi Máy sau khi cộng dồn |
| 28 | Ngoại lệ giữ khi Máy chuyển nhóm, mất khi cài lại Agent, không vượt được chặn ứng dụng |
| 31 | Tệp cách ly từ trước hiện ra khi có bản kê đầu tiên |

### 1.2 Các điểm duyệt cùng LLD

**Đã chốt** (người dùng, 26/12/2026): Đ1–Đ11 khi duyệt LLD, Đ12 khi xem PR Đợt 3.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ1 | Chỉ nhận đường dẫn tuyệt đối trên ổ đĩa của Máy, như `C:\KeToan`. Từ chối đường dẫn mạng `\\may\chung`, tên ngắn 8.3 như `PROGRA~1`, biến như `%TEMP%`. So không phân biệt hoa thường, thư mục gồm mọi thư mục con | Nhận mà Agent không khớp được thì mục nằm trong danh sách nhưng không có tác dụng, và không ai biết |
| Đ2 | Trần 500 mục tính **chung** cho loại trừ và chặn. Mỗi đường dẫn tối đa 1.024 byte. Cả cây tối đa 10.000 mục riêng và 32 MiB nội dung gửi xuống. Trần chung là cách ticket 28 đang ghi | Tính riêng từng danh sách thì một Máy có thể phải nhận 1.000 mục, khoảng 1 MiB mỗi lần policy đổi |
| Đ3 | Loại trừ có tác dụng với mọi cách Agent kiểm tệp: quét theo lệnh, theo lịch, và lúc tệp vừa được mở. Loại trừ theo SHA-256 **không** làm quét nhanh hơn, vì phải đọc tệp mới tính được mã | Chỉ bỏ qua lúc quét thì tệp vẫn bị cách ly ngay khi có người mở nó |
| Đ4 | Agent không bao giờ chặn các chương trình Windows cần để khởi động và tệp của chính nó, dù policy ghi. Không đọc được tệp để tính mã thì cho chạy | Một mục sai ở nhóm gốc làm cả công ty không khởi động được Máy, và không còn Agent nào để nhận policy sửa lại |
| Đ5 | Chương trình bị chặn thì gửi **sự kiện**, tự nó không thành cảnh báo. Lần đầu gửi ngay; các lần sau trong cùng một phút gộp thành một sự kiện kèm số lần thử | Mỗi lần nhân viên bấm một phần mềm bị cấm là một cảnh báo cho SOC. Muốn cảnh báo thì viết luật trên sự kiện này |
| Đ6 | Khôi phục chỉ về đúng chỗ cũ. Chỗ đó đã có tệp khác thì báo Lỗi, không ghi đè, không đổi tên | Ghi đè làm mất tệp người dùng vừa cài lại. Đổi tên thì phần mềm vẫn không chạy mà trang ghi Xong |
| Đ7 | Lệnh khôi phục ở **Không rõ kết quả** thì **giữ** ngoại lệ, trang ghi rõ để người trực quyết định | Gỡ thì tệp có thể đã về chỗ cũ và bị cách ly lại, dù người trực đã cho phép. Giữ thì một tệp vẫn được phép dù chưa chắc đã khôi phục |
| Đ8 | Agent chưa hỗ trợ một mục mới mà mục đó đang **trống** thì không tính là "Agent chưa hỗ trợ" | Vừa nâng server xong là mọi Máy đang Đã áp dụng chuyển thành Agent chưa hỗ trợ, dù chưa ai đặt danh sách nào |
| Đ9 | Mỗi Máy hiện tối đa 10.000 tệp cách ly và có tối đa 1.000 ngoại lệ. Phần vượt trần được đếm và trang nói rõ là chưa đủ | Một Agent hỏng hoặc bị chiếm quyền làm đầy database |
| Đ10 | Chốt tên hai quyền đang là đề xuất ở 06.23: `quarantine.read` và `quarantine.write` | Phải đặt tên khác trước khi viết mã |
| Đ11 | Mã băm của tệp bị cách ly, tệp được khôi phục và chương trình bị chặn được đối chiếu với danh sách IoC như mọi sự kiện khác, gộp vào cảnh báo IoC của Máy đó trong ngày | Giấu mã băm khỏi chỗ đối chiếu thì cảnh báo giữ đúng như Phase 3, nhưng khôi phục một tệp đang nằm trong danh sách IoC sẽ không ai được báo |
| Đ12 | Một Agent gửi tối đa **600 bản ghi luồng SCAN mỗi phút**, và một lô chỉ được áp 16 phần bản kê cuối (mục 5.4) | Một Agent bị chiếm quyền gửi dồn vài giây là danh sách cách ly và lần quét gần nhất của mọi Máy cùng partition đứng hàng chục giây |

## 2. Ví dụ xuyên suốt

Thứ Ba 29/12/2026. Nhóm Kế toán có 38 Máy, trong đó có KT-05.

```text
09:00  hoa (Administrator) thêm vào nhóm gốc    chặn SHA-256 của psexec.exe, ghi chú "cấm công cụ quản trị từ xa"
09:02  hoa thêm vào nhóm Kế toán                loại trừ thư mục D:\SaoLuu, ghi chú "sao lưu đêm làm máy chậm"
                                                KT-05 nhận 2 mục: 1 của nhóm gốc, 1 của Kế toán
12:30  KT-05 quét theo lịch                     bỏ qua D:\SaoLuu; cách ly C:\KeToan\bin\hoadon.dll vì nghi mã độc
12:31  Trang Máy và cảnh báo trên Console       KT-05 đang giữ 1 tệp: hoadon.dll, chỗ cũ, SHA-256 5e88…, LabTrojan
13:05  lan (SOC Analyst) bấm Khôi phục          hộp thoại nói tệp này sẽ được phép trên KT-05, lan xác nhận
13:05  Agent Management                         một giao dịch: lệnh khôi phục, ngoại lệ 5e88… cho KT-05, kiểm toán
13:05  → KT-05                                  danh sách ngoại lệ mới; Agent ghi xuống đĩa, báo đã áp
13:05  → KT-05                                  lệnh khôi phục; tệp về C:\KeToan\bin, báo Xong
12:30 hôm sau                                   KT-05 quét lại: hoadon.dll còn nguyên. KT-09 vẫn cách ly tệp đó
```

Tuần sau hãng xác nhận `hoadon.dll` là xấu. `lan` gỡ ngoại lệ trên trang Máy; lần quét kế tiếp KT-05 cách ly lại.

## 3. Quy tắc chung của hai danh sách

### 3.1 Đường dẫn và mã băm

Server kiểm lúc lưu và lưu dạng đã chuẩn hoá. Sai một mục thì từ chối cả lần lưu, policy giữ nguyên, trang chỉ đúng dòng sai.

| Bước | Quy tắc | Mã lý do |
| --- | --- | --- |
| 0 | Loại không phải thư mục, tệp hay SHA-256, hoặc là thư mục trong chặn ứng dụng | `bad_kind` |
| 1 | Bỏ khoảng trắng hai đầu, đổi `/` thành `\`, viết hoa chữ ổ đĩa | – |
| 2 | Bắt đầu bằng `\\` là đường dẫn mạng hoặc đường dẫn thiết bị. Xét trước khi gộp `\`, nếu không thì mọi đường dẫn mạng bị báo nhầm là thiếu ổ đĩa | `network_path` |
| 3 | Gộp `\` lặp, bỏ `\` cuối. Chỉ còn chữ ổ đĩa, như `C:` hay `C:\`, là cả ổ đĩa | `drive_root` |
| 4 | Phải có dạng `X:\…`. Chỉ ghi tên tệp hoặc đường dẫn tương đối thì sai | `not_absolute` |
| 5 | Có `*` hoặc `?` | `wildcard` |
| 6 | Có `<`, `>`, `"`, `\|`, ký tự điều khiển, hoặc `:` ngoài chữ ổ đĩa | `bad_character` |
| 7 | Có thành phần `.` hoặc `..`, hoặc thành phần kết thúc bằng dấu chấm hay dấu cách | `bad_segment` |
| 8 | Có thành phần dạng `%TEN%` | `environment_variable` |
| 9 | Có thành phần dạng tên ngắn: tối đa 8 ký tự, có `~` rồi tới số, phần mở rộng tối đa 3 ký tự | `short_name` |
| 10 | Dài hơn 1.024 byte UTF-8 | `too_long` |
| 11 | SHA-256 không phải 64 ký tự hex, hoặc là mã của tệp rỗng | `bad_sha256`, `empty_file_hash` |
| 12 | Thiếu ghi chú, ghi chú dài hơn 200 ký tự, hoặc có ký tự điều khiển | `note_required`, `note_too_long`, `note_bad_character` |
| 13 | Trùng một mục khác trong cùng danh sách của nhóm, không kể hoa thường | `duplicate` |
| 14 | Chỉ với chặn theo đường dẫn: tệp Windows cần để khởi động (mục 3.2) | `protected_file` |

`backup~1` là tên hợp lệ mà bước 9 vẫn từ chối. Chấp nhận, vì ngược lại là một mục không bao giờ khớp. Người gặp ca này dùng thư mục cha.

**Agent so thế nào.** Agent lấy tên thật của tệp bằng `GetFinalPathNameByHandle`: tên dài, chữ ổ đĩa thật, đã đi hết liên kết. Rồi đưa cả hai về dạng Unicode NFC và so theo thứ tự ký tự, không phân biệt hoa thường (`CompareStringOrdinal`). Bỏ bước NFC thì "Kế toán" gõ bằng dấu tổ hợp không bao giờ khớp thư mục "Kế toán" trên đĩa, dù nhìn giống hệt. Server cũng so NFC khi tìm mục trùng.

- Mục là **tệp**: hai chuỗi bằng nhau.
- Mục là **thư mục**: tên thật bắt đầu bằng mục đó cộng `\`, nên gồm mọi tầng bên dưới. `D:\SaoLuu` không khớp `D:\SaoLuu2`.
- Dùng tên thật để người dùng thường không đặt được một liên kết trong thư mục loại trừ rồi trỏ tới mã độc ở chỗ khác.
- Mục viết theo một liên kết, ví dụ `C:\Data` thật ra trỏ tới `E:\Data`, thì không khớp. Trang nhắc ghi đường dẫn thật. Agent không tự đổi, vì liên kết đổi được sau lúc lưu.

### 3.2 Thứ tự ưu tiên

Với một tệp trên một Máy, Agent xét từ trên xuống:

| Câu hỏi | Kết quả | Khi nào xét |
| --- | --- | --- |
| Tệp đang bị **chặn ứng dụng**? | Không cho chạy, dù có loại trừ hay ngoại lệ | Lúc tạo tiến trình |
| Tệp có **ngoại lệ** trên Máy này? | Không cách ly, không báo phát hiện | Ngay trước khi cách ly |
| Tệp nằm trong **loại trừ quét**? | Không kiểm, không báo phát hiện | Đường dẫn: trước khi đọc tệp. SHA-256: ngay trước khi cách ly |
| Còn lại | Kiểm và cách ly như thường | |

Agent đọc ngoại lệ và loại trừ **ngay lúc quyết định**, không chụp danh sách từ đầu lần quét. Lần quét dài vài giờ mà dùng danh sách cũ thì cách ly lại đúng tệp vừa được khôi phục.

Thêm loại trừ không tự trả các tệp đã bị cách ly. Bỏ loại trừ thì tệp được kiểm lại ở lần quét sau. Telemetry về tiến trình và tệp vẫn gửi như thường, nên luật phát hiện ở server không bị loại trừ này che mất.

**Tệp không bao giờ chặn** (Đ4): `smss.exe`, `csrss.exe`, `wininit.exe`, `winlogon.exe`, `services.exe`, `lsass.exe`, `svchost.exe`, `LogonUI.exe`, `userinit.exe`, `dwm.exe`, `fontdrvhost.exe` trong `Windows\System32`, và mọi tệp của EDR Agent. Server từ chối các tệp Windows này khi ghi bằng đường dẫn. Ghi bằng SHA-256, hoặc ghi đường dẫn của EDR Agent, thì server không biết đó là tệp nào, nên Agent là chốt cuối: nó bỏ qua mục đó và vẫn áp các mục khác.

Chặn xét **mọi tệp được dùng để tạo tiến trình**, dù phần mở rộng là gì (**đã chốt**, người dùng, 26/12/2026): đổi `psexec.exe` thành `cong-cu.com` không lách được. DLL và script do chương trình khác nạp thì không xét. Chương trình đang chạy khi policy tới thì không bị dừng, vì diệt tiến trình nằm ngoài phạm vi (Q1).

## 4. Hai mục policy mới

### 4.1 Migration

```sql
-- internal/agentmanagement/migrations/00026_loai_tru_chan_ung_dung_cach_ly.sql
-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

ALTER TABLE agent_group
  -- Phiên bản đang giữ hai danh sách hiện hành của nhóm; 0 là chưa từng đặt. Tách khỏi policy_version vì bản cũ lưu lịch
  -- thì tăng policy_version mà không biết danh sách: con trỏ này đứng yên nên không mất gì (mục 4.4).
  ADD COLUMN list_version integer NOT NULL DEFAULT 0;

-- Danh sách riêng của một nhóm ở một phiên bản. Bản mới luôn ghi đủ hai dòng cho mỗi phiên bản, kể cả khi trống;
-- không có dòng nghĩa là phiên bản đó do bản cũ lưu và không nói gì về danh sách.
CREATE TABLE agent_group_policy_list (
  group_id uuid NOT NULL REFERENCES agent_group(group_id), -- Nhóm sở hữu.
  version  integer NOT NULL, -- Phiên bản policy của nhóm.
  section  text NOT NULL CHECK (section IN ('scan_exclusions', 'app_blocks')), -- Loại trừ quét hoặc chặn ứng dụng.
  entries  jsonb NOT NULL DEFAULT '[]' -- Mảng {kind, value, note}, đã chuẩn hoá, theo thứ tự người dùng nhập.
           CHECK (jsonb_typeof(entries) = 'array' AND jsonb_array_length(entries) <= 500),
  locked   boolean NOT NULL DEFAULT false, -- true: nhóm bên dưới không thêm được.
  -- Không có khoá ngoại tới agent_group_policy: bản cũ xoá lịch sử quá 365 ngày sẽ kéo theo danh sách đang hiện hành.
  PRIMARY KEY (group_id, version, section)
);

-- Nội dung gửi xuống Agent, lưu một lần cho mọi nhóm dùng chung. Nhóm không thêm mục nào thì có cùng nội dung với nhóm cha.
CREATE TABLE agent_policy_content (
  digest  bytea PRIMARY KEY CHECK (octet_length(digest) = 32), -- Phiên bản Agent báo lại (LLD 9.3 Đ11).
  content bytea NOT NULL CHECK (octet_length(content) <= 1048576), -- Protobuf của mục.
  used_at timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lần gần nhất một policy đích trỏ tới; để dọn nội dung không ai dùng.
  CHECK (digest = sha256(content))
);
INSERT INTO agent_policy_content (digest, content) VALUES (sha256(''), ''); -- Danh sách trống, luôn có.

-- Policy đích của hai danh sách, một dòng cho mỗi nhóm đang dùng và mỗi mục. Tách khỏi agent_group_policy_target để
-- Agent Management bản cũ không bao giờ thấy mục nó không biết.
CREATE TABLE agent_group_list_target (
  group_id   uuid NOT NULL REFERENCES agent_group(group_id), -- Nhóm chứa Máy.
  section    text NOT NULL CHECK (section IN ('scan_exclusions', 'app_blocks')),
  digest     bytea NOT NULL REFERENCES agent_policy_content(digest), -- Nội dung sau khi cộng dồn.
  entries    integer NOT NULL CHECK (entries BETWEEN 0 AND 500), -- Số mục sau khi cộng dồn và bỏ trùng.
  locked_by  uuid REFERENCES agent_group(group_id), -- Nhóm đang khoá mục này; NULL khi không khoá.
  changed_at timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lần gần nhất digest đổi. Một mốc tính Máy chậm.
  over_limit boolean NOT NULL DEFAULT false, -- true: nhóm vượt trần nên dòng này còn là bản cũ (mục 4.4). Máy ở đó không được hiện Đã áp dụng.
  PRIMARY KEY (group_id, section)
);
CREATE INDEX agent_group_list_target_digest ON agent_group_list_target (digest); -- Tìm nội dung không còn ai dùng.
INSERT INTO agent_group_list_target (group_id, section, digest, entries)
SELECT g.group_id, s.section, sha256(''), 0
FROM agent_group g CROSS JOIN (VALUES ('scan_exclusions'), ('app_blocks')) AS s(section)
WHERE g.deleted_at IS NULL;

-- Agent báo thêm hai danh sách và ngoại lệ tệp (mục 6).
ALTER TABLE agent_policy
  DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check CHECK (section IN ('scan_schedule', 'scan_exclusions', 'app_blocks', 'file_exceptions'));

-- Lệnh khôi phục đi cùng bảng với lệnh quét, nên dùng lại mười trạng thái, hạn, huỷ và trang Lệnh.
ALTER TABLE agent_command
  -- Mã mục cách ly; chỉ có ở lệnh khôi phục. Bản cũ đọc scan_mode vào chuỗi và NULL làm cả trang Lệnh lỗi sau khi lùi,
  -- nên lệnh khôi phục ghi 'quick' cho có; cột đó chỉ có nghĩa khi kind là scan.
  ADD COLUMN item_id text CHECK (char_length(item_id) BETWEEN 1 AND 128),
  DROP CONSTRAINT agent_command_kind_check,
  ADD CONSTRAINT agent_command_kind_check CHECK (kind IN ('scan', 'restore')),
  ADD CONSTRAINT agent_command_item_check CHECK ((kind = 'restore') = (item_id IS NOT NULL));
-- Hai người cùng khôi phục một tệp chỉ có một lệnh, kể cả khi mã có lỗi.
CREATE UNIQUE INDEX agent_command_one_open_restore ON agent_command (agent_id, item_id)
  WHERE kind = 'restore' AND state IN ('pending', 'sent', 'received', 'running');

-- Mỗi lệnh khôi phục có đúng một dòng. Một SHA-256 được phép khi còn ít nhất một dòng chưa gỡ.
CREATE TABLE agent_file_exception (
  command_id      uuid PRIMARY KEY, -- Lệnh đã sinh ra nó. Không có khoá ngoại vì lệnh bị xoá sau 365 ngày còn ngoại lệ thì không.
  agent_id        uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài được phép; cài lại là bản cài khác nên không theo sang (Q28).
  item_id         text NOT NULL, -- Mục cách ly được khôi phục.
  sha256          bytea NOT NULL CHECK (octet_length(sha256) = 32), -- Nội dung được phép.
  file_name       text NOT NULL, -- Tên tệp lúc khôi phục, để trang còn hiện khi mục đã rời khu cách ly.
  path            text, -- Chỗ cũ của tệp.
  created_at      timestamptz NOT NULL, -- Giờ tạo.
  created_by      uuid NOT NULL, -- Người khôi phục.
  created_by_name text NOT NULL, -- Tên đăng nhập lúc đó.
  removed_at      timestamptz, -- NULL khi còn hiệu lực.
  removed_reason  text CHECK (removed_reason IN ('user', 'restore_not_done')), -- Người gỡ, hoặc lệnh khôi phục không thành.
  removed_by_name text, -- Người gỡ; NULL khi hệ thống gỡ.
  CHECK ((removed_at IS NULL) = (removed_reason IS NULL))
);
CREATE INDEX agent_file_exception_live ON agent_file_exception (agent_id, sha256) WHERE removed_at IS NULL;
CREATE INDEX agent_file_exception_agent ON agent_file_exception (agent_id); -- Tìm cả dòng đã gỡ mà còn bật lại được; thiếu nó thì mỗi lần gỡ quét cả bảng.
CREATE INDEX agent_file_exception_removed ON agent_file_exception (removed_at) WHERE removed_at IS NOT NULL; -- Xoá theo hạn lưu.

-- Danh sách ngoại lệ gửi xuống từng bản cài. Không có dòng nghĩa là chưa từng có ngoại lệ.
CREATE TABLE agent_exception_target (
  agent_id   uuid PRIMARY KEY REFERENCES agent(agent_id),
  content    bytea NOT NULL CHECK (octet_length(content) <= 65536), -- FileExceptionsV1; rỗng khi mọi ngoại lệ đã gỡ.
  digest     bytea NOT NULL GENERATED ALWAYS AS (sha256(content)) STORED, -- Phiên bản Agent báo lại.
  changed_at timestamptz NOT NULL DEFAULT statement_timestamp() -- Lần gần nhất content đổi.
);

-- Tệp cách ly theo tin mới nhất về từng mục (mục 5). Dòng của tệp đã rời khu cách ly được giữ 30 ngày, để một tin cũ
-- tới muộn không làm nó hiện lại.
CREATE TABLE agent_quarantine_item (
  agent_id       uuid NOT NULL REFERENCES agent(agent_id),
  item_id        text COLLATE "C" NOT NULL CHECK (char_length(item_id) BETWEEN 1 AND 128), -- So theo byte, đúng thứ tự Agent chia bản kê.
  present        boolean NOT NULL, -- true: đang trong khu cách ly.
  received_at    timestamptz NOT NULL, -- Giờ giữ chỗ của tin mới nhất về mục này.
  record_seq     bigint NOT NULL, -- Số bản ghi trên luồng SCAN của tin đó; phân thứ tự khi cùng giờ.
  file_name      text NOT NULL CHECK (char_length(file_name) <= 255), -- Đã cắt và bỏ ký tự điều khiển.
  path           text CHECK (char_length(path) <= 2048), -- Chỗ cũ; NULL khi Agent bản cũ không gửi.
  sha256         bytea CHECK (octet_length(sha256) = 32), -- NULL khi không có hoặc sai dạng; khi đó không khôi phục được (Q20).
  detection_type text CHECK (char_length(detection_type) <= 128), -- Vì sao bị cách ly; NULL khi Agent bản cũ không gửi.
  size_bytes     bigint CHECK (size_bytes >= 0), -- NULL khi không biết.
  quarantined_at timestamptz NOT NULL, -- Giờ cách ly theo Máy, kẹp không vượt received_at.
  PRIMARY KEY (agent_id, item_id)
);
CREATE INDEX agent_quarantine_item_list ON agent_quarantine_item (agent_id, quarantined_at DESC, item_id) WHERE present; -- Trang Máy.
CREATE INDEX agent_quarantine_item_gone ON agent_quarantine_item (received_at) WHERE NOT present; -- Xoá theo hạn lưu.

-- Bản kê của mỗi bản cài: phần nào đã tới, lần gần nhất tới đủ, và có mục nào bị bỏ không.
CREATE TABLE agent_quarantine_inventory (
  agent_id     uuid PRIMARY KEY REFERENCES agent(agent_id),
  inventory_id uuid, -- Bản kê đang nhận; NULL khi chưa có bản nào mà đã phải bỏ mục.
  received_at  timestamptz NOT NULL DEFAULT '-infinity', -- Vị trí của phần mới nhất đã tới, để bản kê cũ phát lại không thay bản đang nhận.
  record_seq   bigint NOT NULL DEFAULT 0,
  parts        integer[] NOT NULL DEFAULT '{}', -- Các phần đã tới, tăng dần, không trùng.
  part_count   integer NOT NULL DEFAULT 1 CHECK (part_count BETWEEN 1 AND 1000), -- Tổng số phần.
  dirty        boolean NOT NULL DEFAULT false, -- Bản kê đang nhận có mục bị bỏ.
  complete_id  uuid, -- Bản kê đủ phần gần nhất.
  complete_at  timestamptz, -- Giờ nhận của nó; NULL khi chưa có.
  skipped      boolean NOT NULL DEFAULT false -- true: có mục bị bỏ, nên danh sách đang thiếu. Chỉ một bản kê đủ và sạch mới xoá dấu này.
);

GRANT UPDATE (list_version) ON agent_group TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_group_policy_list, agent_policy_content TO agent_management_runtime; -- Lịch sử không sửa được.
GRANT UPDATE (used_at) ON agent_policy_content TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON agent_group_list_target TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_file_exception TO agent_management_runtime;
GRANT UPDATE (removed_at, removed_reason, removed_by_name) ON agent_file_exception TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE ON agent_exception_target, agent_quarantine_inventory TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON agent_quarantine_item TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DELETE FROM agent_command WHERE kind = 'restore'; -- Mất lịch sử khôi phục; bản cũ không hiểu loại này.
DROP INDEX agent_command_one_open_restore;
ALTER TABLE agent_command
  DROP CONSTRAINT agent_command_item_check, DROP CONSTRAINT agent_command_kind_check, DROP COLUMN item_id,
  ADD CONSTRAINT agent_command_kind_check CHECK (kind IN ('scan'));
DELETE FROM agent_policy WHERE section <> 'scan_schedule'; -- Phiên sau Agent khai lại.
ALTER TABLE agent_policy DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check CHECK (section IN ('scan_schedule'));
DROP TABLE agent_quarantine_inventory, agent_quarantine_item, agent_exception_target, agent_file_exception,
  agent_group_list_target, agent_policy_content, agent_group_policy_list; -- Mất danh sách, ngoại lệ và lịch sử của chúng.
ALTER TABLE agent_group DROP COLUMN list_version;
```

Bảng `agent_command` chỉ giữ lệnh trong 365 ngày nên hai ràng buộc mới kiểm xong nhanh. Migration giữ `AccessExclusiveLock` trên `agent_group` và `agent_command`, `ShareRowExclusiveLock` trên `agent` tới lúc commit. Mọi thứ đọc nhóm, mở phiên và đăng ký chờ trong lúc đó, dưới một giây; quá 5 giây không lấy được khoá thì migration dừng và chạy lại.

| Dữ liệu | Ai xoá, khi nào |
| --- | --- |
| Danh sách trong lịch sử policy | Ngay sau lượt xoá lịch sử policy đang có: dòng không còn phiên bản tương ứng và không phải `list_version` của một nhóm đang dùng |
| Nội dung không policy đích nào trỏ tới | Cùng lượt đó, khi `used_at` quá 1 ngày |
| Tệp đã rời khu cách ly | Lượt mới mỗi giờ, sau 30 ngày. Phải dài hơn mọi đường phát lại: topic 72 giờ, DLQ 7 ngày |
| Ngoại lệ đã gỡ | Cùng lượt trên, sau 365 ngày |
| Ngoại lệ còn hiệu lực, tệp đang cách ly | Không tự xoá |

### 4.2 Cộng dồn

Policy đích của một nhóm là hợp các danh sách từ nhóm gốc xuống nhóm đó. Gặp nhóm khoá mục thì dừng ở nhóm ấy. Trùng nhau thì giữ mục của nhóm gần gốc nhất. Kết quả xếp theo thứ tự cố định rồi mới tuần tự hoá, nên cùng danh sách luôn ra cùng chuỗi băm.

Khoá, xem trước, xác nhận, quay về bản cũ và dời nhóm đi theo đường của [LLD 9.3 mục 20.3](09-03-gui-xuong-agent.md#203-lưu-policy), trong cùng giao dịch và cùng một số phiên bản cho cả ba mục. Mỗi lần ghi phiên bản mới thì ghi luôn hai dòng danh sách và trỏ `list_version` tới nó. Khác với hiện nay:

- **Chỉ mất đúng mục bị khoá.** Mã đang có ghi một phiên bản trống cho nhóm mất giá trị, vì khi đó chỉ có một mục. Nay phiên bản ấy chép nguyên các mục không bị khoá: khoá lịch quét ở nhóm gốc không được xoá danh sách chặn của nhóm con, và ngược lại. Dời nhóm làm mất hai mục vì hai nhóm khoá khác nhau thì `cause_group_id` ghi nhóm gần gốc hơn.
- **Tạo và xoá nhóm** thêm và xoá hai dòng `agent_group_list_target` cùng lúc với dòng lịch quét.
- **Trần.** Sau khi tính, nhóm nào có quá 500 mục, tính chung hai danh sách, thì từ chối bằng `POLICY_TOO_MANY_ENTRIES`, kèm tên nhóm và số mục. Xét **mọi** nhóm, kể cả nhóm chưa có Máy. Nhờ vậy chuyển Máy không bao giờ vượt trần và không cần kiểm lại. Cả cây quá 10.000 mục riêng cũng bị từ chối bằng mã này.
- **Trần tổng.** Nội dung gửi xuống của mọi nhóm, mỗi nội dung khác nhau tính một lần, tối đa 32 MiB; quá thì `POLICY_TOO_LARGE`. Hai trần trên không đủ: nhóm gốc có 490 đường dẫn dài và 999 nhóm con mỗi nhóm thêm 9 mục thì vẫn hợp lệ, nhưng một lần lưu phải ghi 1.000 nội dung, mỗi cái 500 KiB. Agent Management cộng dồn từng nhóm và dừng ngay khi chạm trần. Danh sách 50 mục ở mỗi nhóm trong 1.000 nhóm chỉ khoảng 3 MiB.
- **Chỉ từ chối khi chính thao tác này làm vượt thêm.** Nhóm đang vượt trần từ trước, do bản cũ dời nhóm trong lúc lùi bản, thì giữ policy đích cũ và không chặn việc sửa nhóm khác. Bớt mục ở một nhóm đang vượt luôn được nhận, dù vẫn còn vượt. Tạo nhóm mới dưới một nhóm đang vượt thì bị từ chối, vì nhóm mới cũng vượt. Danh sách riêng của một nhóm không bao giờ quá 500 mục. Cả cây quá 10.000 mục thì lỗi không kèm tên nhóm nào.
- **Nhóm mất giá trị** chỉ gồm nhóm vừa rơi vào dưới khoá do chính thao tác này. Nhóm đã nằm dưới khoá từ trước thì không tính, để người sửa nhóm A không bị hỏi về danh sách của nhóm B.
- **Danh sách nhóm mất giá trị** chỉ nêu số mục sẽ mất ở từng mục, không nêu từng dòng: 1.000 nhóm có thể mất hàng nghìn dòng, vượt trần 4 MiB của gRPC. Chuỗi băm để xác nhận vẫn tính trên nội dung đầy đủ.

```sql
-- Ghi nội dung mới, mỗi câu tối đa 8 MiB. DO UPDATE để khoá dòng đang có: lượt dọn không xoá được nó trước khi policy đích trỏ tới.
INSERT INTO agent_policy_content (digest, content)
SELECT DISTINCT sha256(c), c FROM unnest($1::bytea[]) AS c
ON CONFLICT (digest) DO UPDATE SET used_at = statement_timestamp();

-- Ghi policy đích của các nhóm có thay đổi, cả danh sách trong một câu.
INSERT INTO agent_group_list_target AS t (group_id, section, digest, entries, locked_by)
SELECT * FROM unnest($1::uuid[], $2::text[], $3::bytea[], $4::integer[], $5::uuid[])
ON CONFLICT (group_id, section) DO UPDATE
SET digest = EXCLUDED.digest, entries = EXCLUDED.entries, locked_by = EXCLUDED.locked_by, over_limit = false,
    changed_at = CASE WHEN t.digest = EXCLUDED.digest THEN t.changed_at ELSE statement_timestamp() END;

-- Nhóm đang vượt trần: giữ nội dung cũ, chỉ ghi dấu. Dòng còn thiếu thì để thiếu; Máy ở đó cũng là Đang chờ.
UPDATE agent_group_list_target SET over_limit = true WHERE group_id = ANY ($1::uuid[]) AND NOT over_limit;

-- Dọn nội dung không ai dùng, mỗi giờ.
DELETE FROM agent_policy_content c
WHERE c.used_at < statement_timestamp() - interval '1 day' AND c.digest <> sha256('')
  AND NOT EXISTS (SELECT 1 FROM agent_group_list_target t WHERE t.digest = c.digest); -- Mã chọn dòng bằng FOR UPDATE SKIP LOCKED trước, để không deadlock với lần lưu đang chạy.

-- Dọn danh sách của phiên bản đã bị xoá, sau lượt xoá lịch sử policy.
DELETE FROM agent_group_policy_list l USING agent_group g
WHERE g.group_id = l.group_id AND (l.version <> g.list_version OR g.deleted_at IS NOT NULL)
  AND NOT EXISTS (SELECT 1 FROM agent_group_policy p WHERE p.group_id = l.group_id AND p.version = l.version);
```

**Cỡ một lần gửi** (việc mở 5 của LLD 9.3). Trường hợp xấu nhất là 500 đường dẫn dài 1.024 byte cộng 1.000 ngoại lệ, dưới 600 KiB. gRPC nhận tới 4 MiB, nên mọi mục đi trọn trong một frame `PolicyUpdate`, không phải chia. Mục Agent đang dùng đúng thì không gửi lại. Danh sách thường gặp khoảng 50 mục là 3 KiB (ước lượng), nên một lần đổi ở nhóm gốc của 10.000 Máy là khoảng 30 MB. Danh sách dài nhất thì tới 5 GB; chưa có giới hạn cho ca này (việc mở 4).

### 4.3 Trạng thái áp dụng của một Máy

Một Máy nay có bốn mục: lịch quét, loại trừ quét, chặn ứng dụng, ngoại lệ tệp. Câu dưới thay câu ở LLD 9.3 mục 21; trạng thái chung là mục xấu nhất.

```sql
-- targets: mọi policy đích của bản cài a. Dùng chung cho danh sách Máy, OpenSession, CheckSessions và FetchPolicy.
SELECT a.agent_id,
       CASE WHEN s.session_id IS NULL THEN 'pending'
            WHEN bool_or(x.state = 'failed') THEN 'failed'
            WHEN bool_or(x.state = 'pending') THEN 'pending'
            WHEN bool_or(x.state = 'unsupported') THEN 'unsupported'
            ELSE 'applied' END AS policy_state,
       min(x.changed_at) FILTER (WHERE x.state = 'pending') AS waiting_since -- Mục chờ lâu nhất. Lấy mục mới nhất thì Máy kẹt mà mục khác vừa đổi sẽ không bao giờ bị tính là chậm.
FROM agent a
LEFT JOIN agent_session s ON s.agent_id = a.agent_id AND s.is_current
CROSS JOIN LATERAL (
  SELECT t.changed_at,
         CASE WHEN t.digest IS NULL OR t.over_limit THEN 'pending' -- Nhóm thiếu dòng hoặc vượt trần: Máy chưa theo policy thật, không được nói là đã áp.
              WHEN p.applied_digest = t.digest AND p.supported THEN 'applied'
              WHEN NOT COALESCE(p.supported, false) THEN
                CASE WHEN t.section <> 'scan_schedule' AND t.digest = sha256('') THEN 'applied' ELSE 'unsupported' END -- Đ8.
              WHEN p.failed_digest = t.digest THEN 'failed'
              ELSE 'pending' END AS state
  FROM (
    SELECT m.section, COALESCE(g.digest, l.digest) AS digest, COALESCE(g.changed_at, l.changed_at) AS changed_at,
           COALESCE(l.over_limit, false) AS over_limit
    FROM (VALUES ('scan_schedule'), ('scan_exclusions'), ('app_blocks')) AS m(section)
    LEFT JOIN agent_group_policy_target g ON g.group_id = a.group_id AND g.section = m.section
    LEFT JOIN agent_group_list_target l ON l.group_id = a.group_id AND l.section = m.section
    UNION ALL
    SELECT 'file_exceptions', COALESCE(e.digest, sha256('')), COALESCE(e.changed_at, a.enrolled_at), false -- Không có dòng là danh sách trống.
    FROM (VALUES (1)) AS one LEFT JOIN agent_exception_target e ON e.agent_id = a.agent_id
  ) t
  LEFT JOIN agent_policy p ON p.agent_id = a.agent_id AND p.section = t.section
) x
WHERE a.lifecycle IN ('active', 'lost')
GROUP BY a.agent_id, s.session_id;
```

Bản cài chưa từng có ngoại lệ thì không có dòng ở `agent_exception_target`, và câu trên coi đó là danh sách trống chứ không bỏ qua mục này. Bỏ qua thì sai sau khi khôi phục database về trước ngoại lệ đầu tiên: server không còn gì để so, còn Agent cứ giữ ngoại lệ mà không ai thấy.

Máy chậm vẫn tính như LLD 9.3 mục 21: quá 5 phút từ mốc muộn nhất trong ba mốc `waiting_since`, lần chuyển nhóm và lần mở phiên.

Hai chỗ trong mã đang chỉ biết lịch quét phải tính theo mục đang đổi: số Máy có Agent chưa hỗ trợ ở phần xem trước, và số đo thời gian áp `edr_agent_policy_apply_seconds`. Không sửa thì lưu danh sách chặn khi mọi Agent còn bản cũ vẫn báo 0 Máy không theo.

Trong mã, câu trên được viết thành một phép nối phẳng cho mỗi mục (`policy_state.go`), giữ đúng các quy tắc: gộp theo từng Máy thì trang 10.000 Máy có lần mất 5 giây, vì PostgreSQL dịch câu sang mã máy trước khi chạy.

**Mục cần gửi** cho một phiên dùng cùng khối `t`: có `digest`, khác bản Agent đang dùng, theo quy tắc gửi lại của LLD 9.3 mục 21. Mục thiếu `digest` thì không có gì để gửi nên không tính, nếu không Gateway sẽ hỏi mãi.

Ngăn chi tiết Máy vẫn hiện từng mục. Mục lỗi giữ bản cũ và không chặn các mục khác (Q18).

### 4.4 Lùi bản rồi nâng lại

Agent Management bản cũ không biết hai danh sách. Nó lưu lịch thì tăng `policy_version` và không ghi danh sách, còn `list_version` đứng yên. Bản mới luôn đọc danh sách qua `list_version`, nên bản cũ lưu bao nhiêu lần, chạy song song hay xoá lịch sử quá hạn thì danh sách vẫn còn. Không cần bước chép nào.

Policy đích thì có thể lệch, vì bản cũ tạo, dời hoặc xoá nhóm mà không động tới `agent_group_list_target`. Bước tự sửa lúc khởi động ([LLD 9.3 mục 20.2](09-03-gui-xuong-agent.md#202-khoá)) tính lại cả bảng này, thêm dòng thiếu và xoá dòng của nhóm đã xoá. Hai ca bản cũ có thể để lại:

- **Nhóm vượt trần** vì bị dời vào dưới một nhóm nhiều mục. Bước tự sửa bỏ qua riêng nhóm đó, giữ policy đích cũ, đặt `over_limit`, ghi log, và vẫn sửa các nhóm khác. Máy trong nhóm hiện Đang chờ, vì chúng chưa theo policy thật. Trang Nhóm ghi "Nhóm này có 600 mục, quá 500, nên chưa áp dụng được. Bớt mục hoặc dời nhóm".
- **Danh sách riêng nằm dưới một nhóm đang khoá.** Danh sách vẫn được giữ mà không có hiệu lực; trang ghi "Không áp dụng vì nhóm trên đang khoá". Mở khoá thì nó có hiệu lực trở lại. Trong lúc còn khoá, chỉ bỏ được cả danh sách bằng nút **Bỏ cả danh sách**, không sửa từng mục.

Quay về một phiên bản lưu từ trước Đợt 3 thì chỉ đổi lịch quét, danh sách giữ nguyên, vì phiên bản đó không nói gì về danh sách.

## 5. Danh sách tệp cách ly

Agent giữ bản gốc; server chỉ có thông tin về tệp. Consumer `agent.scan` đang đọc lần quét gần nhất nay đọc thêm hai loại bản ghi, cùng consumer group. Không đọc lại 72 giờ cũ: tệp cách ly từ trước hiện ra khi có bản kê đầu tiên (Q31).

**Vị trí** của một tin là cặp (`received_at`, `record_seq`), như lần quét gần nhất. Tin chỉ được áp khi vị trí của nó lớn hơn vị trí đang lưu của mục đó. Vì vậy tin trùng, tin tới ngược thứ tự và tin phát lại từ DLQ ra cùng một danh sách, không cần nhớ `event_id`.

### 5.1 Sự kiện

| Sự kiện, kết quả thành công | Áp |
| --- | --- |
| Cách ly | `present = true` |
| Khôi phục, xoá | `present = false` |
| Bất kỳ thao tác nào thất bại | Không áp; chỉ nằm trong lịch sử bảo vệ |

```sql
INSERT INTO agent_quarantine_item AS q
  (agent_id, item_id, present, received_at, record_seq, file_name, path, sha256, detection_type, size_bytes, quarantined_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (agent_id, item_id) DO UPDATE
SET present = EXCLUDED.present, received_at = EXCLUDED.received_at, record_seq = EXCLUDED.record_seq, file_name = EXCLUDED.file_name,
    path = COALESCE(EXCLUDED.path, q.path), sha256 = COALESCE(EXCLUDED.sha256, q.sha256), -- Tin khôi phục có thể thiếu các trường này.
    detection_type = COALESCE(EXCLUDED.detection_type, q.detection_type), size_bytes = COALESCE(EXCLUDED.size_bytes, q.size_bytes),
    quarantined_at = CASE WHEN EXCLUDED.present AND NOT q.present THEN EXCLUDED.quarantined_at ELSE q.quarantined_at END
WHERE (q.received_at, q.record_seq) < (EXCLUDED.received_at, EXCLUDED.record_seq);
```

### 5.2 Bản kê

Một bản ghi tối đa 256 KiB, chứa khoảng 600 tệp. Bản kê lớn hơn thì chia thành nhiều bản ghi, và **mỗi phần đứng một mình được**: Agent xếp các mục theo `item_id`, mỗi phần nói "đây là mọi mục có mã trong khoảng này". Server sửa đúng khoảng đó, không phải chờ đủ các phần. Mất một phần thì khoảng của nó giữ nguyên tới bản kê hôm sau. Cách kia là gom đủ rồi mới thay cả danh sách: cần chỗ chứa tạm, và mất một phần là mất cả bản kê của ngày.

```sql
-- Các mục có trong phần này: như mục 5.1 với present = true, một câu cho cả phần, lấy từ unnest các cột.
-- Mục đang có trong khoảng mà phần này không kể: đã rời khu cách ly trước lúc chụp.
UPDATE agent_quarantine_item
SET present = false, received_at = $5, record_seq = $6
WHERE agent_id = $1 AND present AND item_id > $2 COLLATE "C" AND ($3 = '' OR item_id <= $3 COLLATE "C") -- $3 rỗng: tới hết.
  AND item_id <> ALL ($4::text[]) AND (received_at, record_seq) < ($5::timestamptz, $6::bigint);
```

- Sự kiện xảy ra sau lúc chụp có số bản ghi lớn hơn, nên bản kê không ghi đè lên nó. Điều này đúng vì Agent chụp và xếp mọi phần trong cùng giao dịch với sổ cách ly (mục 7).
- Khu cách ly trống thì gửi một phần, khoảng là toàn bộ, không mục nào.
- `agent_quarantine_inventory` nhớ các phần đã tới, chỉ để trang ghi "Bản kê gần nhất 08:02 hôm nay" và để số đo ở mục 12 biết Máy nào lâu không gửi:

```sql
-- $5 là số phần, $6 là tổng số phần. Phần của bản kê khác chỉ được nhận khi nó mới hơn, nên một bản kê cũ phát lại từ
-- DLQ không xoá dấu của bản kê đang nhận dở.
INSERT INTO agent_quarantine_inventory AS i (agent_id, inventory_id, received_at, record_seq, parts, part_count)
VALUES ($1, $2, $3, $4, ARRAY[$5::integer], $6)
ON CONFLICT (agent_id) DO UPDATE
SET inventory_id = EXCLUDED.inventory_id, part_count = EXCLUDED.part_count,
    dirty = i.dirty AND i.inventory_id IS NOT DISTINCT FROM EXCLUDED.inventory_id,
    received_at = GREATEST(i.received_at, EXCLUDED.received_at),
    record_seq = CASE WHEN (i.received_at, i.record_seq) < (EXCLUDED.received_at, EXCLUDED.record_seq) THEN EXCLUDED.record_seq ELSE i.record_seq END,
    parts = CASE WHEN i.inventory_id = EXCLUDED.inventory_id
                 THEN (SELECT array_agg(DISTINCT p ORDER BY p) FROM unnest(i.parts || EXCLUDED.parts) AS p) ELSE EXCLUDED.parts END
WHERE i.inventory_id = EXCLUDED.inventory_id OR (i.received_at, i.record_seq) < (EXCLUDED.received_at, EXCLUDED.record_seq);

-- Vừa phải bỏ một mục: ghi dấu để trang nói danh sách đang thiếu. $2 là true khi mục nằm trong bản kê đang nhận.
INSERT INTO agent_quarantine_inventory AS i (agent_id, skipped, dirty) VALUES ($1, true, $2)
ON CONFLICT (agent_id) DO UPDATE SET skipped = true, dirty = i.dirty OR EXCLUDED.dirty;

-- Sau cùng: vừa đủ phần thì ghi lại, và chỉ bản kê sạch mới xoá dấu thiếu. Phần phát lại sau đó không đổi gì.
UPDATE agent_quarantine_inventory SET complete_id = inventory_id, complete_at = received_at, skipped = dirty
WHERE agent_id = $1 AND cardinality(parts) >= part_count AND complete_id IS DISTINCT FROM inventory_id;
```

Cả lô SCAN được áp trong một giao dịch: lần quét gần nhất, các sự kiện và các phần bản kê theo đúng thứ tự trong lô. Phần của một bản kê cũ hơn bản đang nhận thì vẫn áp các mục theo vị trí, nhưng không ghi dấu nào.

### 5.3 Dữ liệu Agent gửi không tin được

Kiểm và làm sạch trước khi ghi, để một giá trị lạ không làm hỏng cả lô và kéo theo lần quét gần nhất:

| Trường | Sai thì |
| --- | --- |
| `item_id`: 1–128 ký tự ASCII in được | Bỏ mục. **Không bao giờ sửa hay cắt**: hai mã khác nhau có thể thành một |
| Tên tệp | Bỏ ký tự điều khiển và ký tự đổi hướng chữ, cắt theo cột. Không còn gì thì bỏ mục. Để lại ký tự đổi hướng thì `hoadon<U+202E>fdp.exe` hiện thành `hoadonexe.pdf`, và người trực cho phép nhầm một chương trình |
| Đường dẫn, loại phát hiện | Như tên tệp; không còn gì thì để trống |
| SHA-256, cỡ tệp | Sai dạng hoặc âm thì để trống |
| Giờ cách ly | Kẹp như giờ quét |
| Bản kê: `inventory_id` là UUID, `part` trong 1–`part_count`, khoảng không ngược, đầu khoảng chỉ rỗng ở phần đầu và cuối khoảng chỉ rỗng ở phần cuối, mã trong khoảng và tăng dần nghiêm ngặt | Bỏ cả phần. Một phần ở giữa mà để trống khoảng sẽ xoá nhầm mục của các phần khác. Bản kê đó không bao giờ đủ phần, nên không xoá được dấu thiếu |

- Mã của mục bị bỏ vì tên tệp vẫn nằm trong danh sách mã `$4` ở mục 5.2. Không thì dòng đang có của nó bị ghi là đã rời khu cách ly.
- Một mã lặp hai lần trong câu ghi theo lô làm PostgreSQL trả `21000`. Bước kiểm tăng dần đã chặn; consumer này vẫn coi `21000` là lỗi vĩnh viễn như lớp 22 và 23, để một chỗ sót không giữ cả partition.
- **Trần.** Bản cài đang có 10.000 tệp cách ly thì mục mới bị bỏ (Đ9). Tính cả dấu của tệp đã rời thì tối đa 20.000 dòng: một Agent cứ cách ly rồi khôi phục bằng mã mới sẽ thêm dòng mãi mà không bao giờ có quá 10.000 tệp. Mục đã có dòng thì luôn được cập nhật. Trần 10.000 chỉ chặn tệp mới vào khu cách ly; dấu "đã rời" của một mã lạ chỉ tính vào trần 20.000. Bản kê ghi tệp đã rời trước rồi mới thêm tệp mới, để tệp cũ không chiếm chỗ. Số dòng đếm một lần cho mỗi lô: đếm lại ở từng sự kiện thì một lô 256 sự kiện mất 7,5 giây.
- Mục nào bị bỏ cũng được đếm và đặt `skipped`. PostgreSQL từ chối cả lô vì một lỗi vĩnh viễn thì giao dịch đã quay lui, nên dấu này được đặt bằng một câu riêng. Trang ghi "Danh sách chưa đủ: Máy có quá 10.000 tệp cách ly hoặc Agent gửi thông tin sai dạng" tới khi có một bản kê đủ phần mà không phải bỏ mục nào.
- Byte sai UTF-8 không tới được đây: Gateway đã từ chối cả lô. Vì vậy Agent phải sửa trước khi gửi (mục 7 bước 4).

Tên và đường dẫn luôn hiện như chữ thường.

### 5.4 Một Agent gửi dồn

**Đã chốt** (người dùng, 26/12/2026, Đ12).

Consumer của `agent.scan` ghi từng tệp vào PostgreSQL, còn Gateway chỉ ghi nguyên lô lên bus, nên một Agent gửi dồn thì mọi Máy cùng partition phải chờ. Đo trên một partition: 40 lô sự kiện làm danh sách của Máy khác tới chậm 13 giây; 8 lô, mỗi lô 256 bản kê nhỏ, làm chậm 39 giây.

- **Agent Gateway** nhận tối đa 600 bản ghi SCAN mỗi phút từ một Agent, đếm và trả lời như trần kết quả lệnh ([LLD 9.3 mục 6.4](09-03-gui-xuong-agent.md#64-topic-và-hai-consumer)): quá thì `RETRY_LATER` kèm thời gian chờ, Agent giữ lô trong hàng đợi, không mất gì. Một lần quét cách ly 10.000 tệp thì danh sách đủ sau 17 phút.
- **Agent Management** chỉ áp 16 phần bản kê cuối của một lô. Agent bình thường có một hoặc hai phần trong một lô, vì mỗi phần gần bằng cả lô. Phần bị bỏ được đếm và đặt dấu thiếu như mục 5.3; bản kê đủ và sạch nằm sau nó trong cùng lô thì xoá dấu đó ngay.

## 6. Khôi phục và ngoại lệ tệp

### 6.1 Đường đi

```text
Console ─► Agent Management ─ một giao dịch ─► lệnh khôi phục (Chờ gửi), ngoại lệ, danh sách ngoại lệ mới, kiểm toán
                 │ agent.downlink: policy đổi
                 ▼
          Agent Gateway ─ FetchPolicy ─► PolicyUpdate ─► Agent ghi danh sách ngoại lệ, trả PolicyReport
                 │ ReportPolicy trả commands_waiting = true
                 ▼
          Agent Gateway ─ FetchCommands ─► Command ─► Agent đưa tệp về chỗ cũ, báo kết quả
```

Lệnh khôi phục chỉ **gửi được** khi Agent đã báo đang dùng đúng danh sách ngoại lệ mới nhất. Điều kiện này thêm vào định nghĩa "lệnh gửi được" mà `OpenSession`, `CheckSessions` và `FetchCommands` dùng chung:

```sql
-- $1 là giờ Agent Management.
cmd.state IN ('pending', 'sent') AND cmd.expires_at > $1 AND (
  (cmd.kind = 'scan' AND 1 = ANY (a.supported_commands))
  OR (cmd.kind = 'restore' AND 2 = ANY (a.supported_commands) AND EXISTS (
    SELECT 1 FROM agent_policy p JOIN agent_exception_target t ON t.agent_id = p.agent_id
    WHERE p.agent_id = a.agent_id AND p.section = 'file_exceptions' AND p.supported AND p.applied_digest = t.digest)))
```

**Mỗi lần lấy tối đa 20 lệnh** (việc mở 3 của LLD 9.3). Lệnh chưa gửi đi trước, rồi tới lệnh lâu chưa được gửi lại nhất. Mã băm trong `RestoreCommand` lấy từ dòng ngoại lệ của chính lệnh đó, kể cả khi dòng ấy đã bị gỡ. Còn lệnh Chờ gửi mà **gửi được** thì phản hồi có `more`, Gateway gửi xong rồi hỏi tiếp; Gateway bản cũ thì lần đối chiếu 60 giây lấy phần sau. Lệnh còn chờ Agent nhận ngoại lệ không được tính vào `more`: Gateway sẽ hỏi lại mãi ngay trong vòng đọc frame, và báo cáo "đã áp" mà nó đang chờ không bao giờ được đọc.

```sql
-- FetchCommands: thay phần chọn lệnh ở LLD 9.3 mục 5.4. $1 là giờ Agent Management, $2 là bản cài.
WITH pick AS (
  SELECT cmd.command_id FROM agent_command cmd JOIN agent a USING (agent_id)
  WHERE cmd.agent_id = $2 AND /* lệnh gửi được */ true
  ORDER BY cmd.state = 'pending' DESC, cmd.last_activity_at, cmd.command_id LIMIT 20 FOR UPDATE OF cmd)
UPDATE agent_command c SET state = 'sent', sent_at = COALESCE(c.sent_at, $1), last_activity_at = $1
FROM pick WHERE c.command_id = pick.command_id
RETURNING c.command_id, c.kind, c.scan_mode, c.item_id, c.expires_at;
```

Agent không ghi được danh sách ngoại lệ thì lệnh đứng ở Chờ gửi tới hết hạn, và tệp vẫn nằm an toàn trong khu cách ly. Trang Lệnh ghi "Đang chờ Máy nhận ngoại lệ tệp".

`ReportPolicyResponse` thêm `commands_waiting`, nên Gateway hỏi lệnh ngay sau báo cáo. Gateway bản cũ bỏ qua trường này thì lần đối chiếu 60 giây bù. `OpenSession` phải lưu tình trạng policy trong `Hello` **trước** khi tìm lệnh chờ, ngược với thứ tự trong mã hiện nay; không thì Agent vừa nối lại phải đợi thêm 60 giây.

### 6.2 Tạo lệnh khôi phục

Một giao dịch, khoá theo thứ tự của LLD 9.3 mục 4.3 (đợt lệnh, `agent`, `agent_command`) rồi tới `agent_file_exception`, `agent_exception_target`:

1. Giữ chỗ `batch_id` như lệnh quét. Gửi lại cùng mã và cùng nội dung thì nhận lại đúng kết quả cũ.
2. Khoá bản cài. Ngoài phạm vi hoặc không có thì `NOT_FOUND`. Đã kết thúc hoặc bị thu hồi thì `AGENT_ENDED`. Không khai loại lệnh 2 hoặc mục ngoại lệ thì `AGENT_UNSUPPORTED`.
3. Mục phải đang trong khu cách ly, nếu không thì `NOT_FOUND`. Không có mã băm thì `RESTORE_NO_HASH`.
4. Lệnh khôi phục của mục này đã quá hạn thì được kết thúc trước, như lệnh quét: Chờ gửi thành Hết hạn, Đã gửi thành Không rõ kết quả. Sau đó còn lệnh đang mở thì trả lại chính lệnh đó, kết quả `existing`; ngoại lệ của nó đã bị gỡ thì bật lại, vì người này vừa muốn có tệp. Tạo lệnh mới thì gỡ ngoại lệ của các lệnh cũ ở Không rõ kết quả của cùng mục, với lý do `restore_not_done`: tệp còn trong khu cách ly nghĩa là lần đó không thành. Không gỡ thì lần này báo Lỗi mà tệp vẫn được phép.
5. Bản cài đã có 1.000 SHA-256 được phép thì `FILE_EXCEPTION_LIMIT`. Đếm sau khi thêm, nên tệp có cùng nội dung với một tệp đã được phép vẫn khôi phục được.
6. Thêm lệnh, thêm ngoại lệ, tính lại danh sách ngoại lệ, ghi kiểm toán, commit. Rồi phát hai thông báo: policy đổi và có lệnh.

```sql
-- Bước 4, trước khi thêm lệnh mới cho mục $2.
UPDATE agent_file_exception x SET removed_at = statement_timestamp(), removed_reason = 'restore_not_done'
FROM agent_command c
WHERE c.command_id = x.command_id AND x.agent_id = $1 AND x.item_id = $2 AND x.removed_at IS NULL AND c.state = 'unknown';

-- Danh sách ngoại lệ còn hiệu lực của bản cài. Agent Management tuần tự hoá thành FileExceptionsV1 rồi ghi câu sau.
SELECT DISTINCT sha256 FROM agent_file_exception WHERE agent_id = $1 AND removed_at IS NULL ORDER BY sha256;

INSERT INTO agent_exception_target AS t (agent_id, content) VALUES ($1, $2)
ON CONFLICT (agent_id) DO UPDATE SET content = EXCLUDED.content, changed_at = statement_timestamp()
WHERE t.content <> EXCLUDED.content; -- Tệp khác có cùng nội dung: danh sách không đổi, Agent không phải nhận lại.
```

### 6.3 Ngoại lệ sống tới khi nào

| Lệnh khôi phục ở | Ngoại lệ |
| --- | --- |
| Chờ gửi, Đã gửi, Đã nhận, Đang chạy | Còn |
| Xong | Còn, tới khi có người gỡ. Đã bị vòng quét gỡ trước đó thì bật lại |
| Không rõ kết quả | Còn (Đ7). Kết quả thật tới sau mà là Lỗi thì gỡ. Có lệnh khôi phục mới cho cùng mục thì gỡ theo mục 6.2 bước 4 |
| Lỗi, Bị gián đoạn, Hết hạn, Đã huỷ | Gỡ trong 30 giây |

Gỡ do **một** vòng quét làm, cùng nhịp 30 giây với lượt quét hạn, thay vì sửa từng chỗ làm lệnh kết thúc. Có năm chỗ như vậy (kết quả từ Agent, người dùng huỷ, hết hạn, thu hồi, khôi phục database), và bản cũ cũng có thể kết thúc lệnh khi đang lùi. Một vòng quét thì không sót chỗ nào và tiến trình chết giữa chừng thì lượt sau làm tiếp. Trong 30 giây đó tệp vẫn nằm trong khu cách ly; chỉ một bản khác có cùng nội dung trên Máy đó mới được bỏ qua thêm chừng ấy lâu.

Vòng này đi cả hai chiều. Sau khi khôi phục database, một lệnh có thể thành Hết hạn hoặc Đã huỷ rồi mới thành Xong khi kết quả cũ được đọc lại; ngoại lệ đã gỡ phải sống lại, nếu không lần quét sau cách ly lại tệp vừa trả.

```sql
-- Mỗi bản cài một giao dịch. Bản cài đang bị khoá thì để lượt sau.
SELECT x.agent_id FROM agent_file_exception x JOIN agent_command c USING (command_id)
WHERE x.removed_at IS NULL AND c.state IN ('failed', 'interrupted', 'expired', 'cancelled')
UNION -- Chiều ngược lại: lệnh vừa thành Xong trong 30 ngày. Tính từ lúc kết quả tới, vì Máy có thể tắt nhiều tháng rồi mới báo.
SELECT x.agent_id FROM agent_file_exception x JOIN agent_command c USING (command_id)
WHERE c.ended_at > statement_timestamp() - interval '30 days' AND x.removed_reason = 'restore_not_done' AND c.state = 'succeeded'
LIMIT 500;

SELECT 1 FROM agent WHERE agent_id = $1 FOR NO KEY UPDATE SKIP LOCKED;
UPDATE agent_file_exception x
SET removed_at = CASE WHEN c.state = 'succeeded' THEN NULL ELSE statement_timestamp() END,
    removed_reason = CASE WHEN c.state = 'succeeded' THEN NULL ELSE 'restore_not_done' END
FROM agent_command c
WHERE c.command_id = x.command_id AND x.agent_id = $1
  AND ((x.removed_at IS NULL AND c.state IN ('failed', 'interrupted', 'expired', 'cancelled'))
    OR (x.removed_reason = 'restore_not_done' AND c.state = 'succeeded'));
-- Rồi tính lại danh sách như mục 6.2 và phát thông báo policy đổi.
```

Trang và API coi ngoại lệ của lệnh đã hỏng là không còn, ngay cả khi vòng quét chưa tới.

**Người dùng gỡ** một SHA-256 trên một bản cài thì có hiệu lực ngay, kể cả khi còn lệnh khôi phục của mã đó. Tệp vừa bị xác nhận là xấu mà phải đợi một lệnh cũ xong thì có thể đợi nhiều ngày, vì lệnh đã gửi không huỷ được. Trong một giao dịch, sau khi khoá bản cài và thấy còn ít nhất một dòng đang hiệu lực (không thì `NOT_FOUND`):

```sql
-- Lệnh chưa gửi thì huỷ luôn: đi tiếp cũng chỉ để Agent báo Lỗi. Mỗi lệnh có một dòng kiểm toán agent_command.cancel.
UPDATE agent_command SET state = 'cancelled', ended_at = $3, cancel_reason = 'user', cancelled_by = $4, cancelled_by_name = $5
WHERE state = 'pending' AND command_id IN (
  SELECT command_id FROM agent_file_exception WHERE agent_id = $1 AND sha256 = $2 AND removed_at IS NULL);

-- Gồm cả dòng vòng quét đã gỡ, để kết quả tới muộn không bật lại một mã mà người dùng vừa cấm.
UPDATE agent_file_exception
SET removed_at = COALESCE(removed_at, statement_timestamp()), removed_reason = 'user', removed_by_name = $3
WHERE agent_id = $1 AND sha256 = $2 AND (removed_at IS NULL OR removed_reason = 'restore_not_done');
```

Rồi ghi kiểm toán, tính lại danh sách và phát thông báo. Lệnh Agent đã nhận thì tự nó báo Lỗi `EXCEPTION_MISSING` (mục 7 bước 6); nếu nó kịp trả tệp trước khi nhận danh sách mới thì lần quét sau cách ly lại. Tệp đã ở trên Máy không bị cách ly ngay, mà ở lần quét sau hoặc khi có người mở nó.

## 7. Quy tắc phía Agent

Hợp đồng cho Agent thật; Agent giả lập làm đúng như vậy. Nhận policy theo LLD 9.3 mục 24 bước 1–5, sổ lệnh theo mục 7 của LLD đó. Danh sách trong ba mục mới phải tăng dần theo byte và không trùng; sai thì Agent báo `INVALID_CONTENT` như lịch quét sai.

**Khu cách ly.** Mỗi mục có `item_id` là UUID, không dùng lại. Sổ cách ly nằm trên đĩa của Agent, cùng tệp với hàng đợi gửi, và **ghi trước khi đụng tới tệp**: tệp đã chuyển mà sổ chưa có gì thì không còn ai biết chỗ cũ của nó.

| Trạng thái trong sổ | Nghĩa | Khởi động lại, hoặc ghi đĩa lỗi giữa chừng, mà thấy |
| --- | --- | --- |
| Đang chuyển vào | Đã ghi đường dẫn thật, mã băm, lý do, chủ sở hữu và quyền của tệp; chưa chắc đã chuyển xong | Khu cách ly chưa có gì, hoặc mới có bản chép dở mà chỗ cũ còn **chính tệp đó** (so mã tệp của Windows, không chỉ so tên): xoá bản chép dở và bỏ dòng, lần kiểm sau cách ly lại. Chép xong mà chỗ cũ còn chính tệp đó thì cũng vậy. Mọi ca khác, kể cả khi chỗ cũ đã có một tệp khác cùng tên: giữ bản trong khu cách ly, tính lại mã băm từ chính nó, sang Đang giữ và xếp sự kiện. Không bao giờ xoá bản duy nhất còn lại |
| Đang giữ | Tệp nằm trong khu cách ly | Để nguyên |
| Đã trả | Tệp đã về chỗ cũ, còn bản trong khu cách ly chưa xoá, hoặc còn nợ sự kiện | Xoá bản đó; sự kiện đã vào hàng đợi thì bỏ dòng |

Không chờ tới lần khởi động lại mới làm tiếp: đĩa đầy một lúc rồi hết là chuyện thường. Agent xem lại các mục dở ở mỗi nhịp, và luôn xem **trước khi cách ly một tệp mới**. Bỏ bước này thì tệp đã chuyển đi mà không ai được báo, hoặc mỗi lần quét lại ghi thêm một mục cho cùng một tệp còn ở chỗ cũ.

1. **Cách ly:** kiểm ngoại lệ và loại trừ, ghi sổ Đang chuyển vào, chuyển tệp qua chính tệp đang mở chứ không mở lại bằng tên, **tính lại mã băm từ bản trong khu cách ly**, xét lại ngoại lệ và loại trừ theo mã đó trước khi xoá chỗ cũ (được phép thì để tệp yên), rồi trong một giao dịch đổi sang Đang giữ và xếp sự kiện. Chương trình khác có thể ghi thêm vào tệp ngay trước khi nó bị chuyển; giữ mã cũ thì tệp đó không bao giờ khôi phục được. Tệp bị khoá nên lúc đầu chưa tính được mã thì tới đây cũng có mã.
2. **Bản kê** gửi khi khởi động (sau khi mở được phiên đầu tiên), mỗi 24 giờ, và khi tạo hàng đợi mới. Trong một giao dịch: đọc các mục Đang giữ, xếp theo byte của `item_id`, chia phần tối đa 200 KiB, xếp mọi phần vào hàng đợi. Chỉ xếp khi `HelloResult` của phiên gần nhất có `accepts_quarantine_inventory`; chưa có thì bỏ lần đó, vì bản kê là ảnh chụp, lần sau vẫn đủ. Bản kê trước còn nằm trong hàng đợi thì chờ nó được nhận rồi mới chụp bản mới: Máy mất mạng ba tháng không cần gửi chín mươi ảnh chụp, và chúng chiếm chỗ của sự kiện thật. Bản kê đi trong lô riêng có `payload_version` là 2, không chung lô với sự kiện khác (mục 8.1).
3. **Hàng đợi đầy** thì vẫn ghi sổ và nợ sự kiện, như sổ lệnh ở LLD 9.3 mục 7. Có chỗ thì xếp phần còn nợ theo đúng thứ tự, trước mọi bản kê mới.
4. Mọi trường chữ gửi lên phải là UTF-8 hợp lệ; ký tự không đổi được thì thay bằng U+FFFD. Sai một byte là Gateway từ chối cả lô và luồng SCAN dừng. Khôi phục dùng đường dẫn trong sổ của Agent, không dùng bản server có.

**Khôi phục**

5. Xếp lệnh vào sổ lệnh như mọi lệnh. Không phải chờ lần quét đang chạy.
6. Kiểm mục đang ở Đang giữ, mã băm khớp với lệnh, và mã đó có trong danh sách ngoại lệ đang dùng. Sai thì báo Lỗi với lý do tương ứng. Lệnh đã quá hạn trước khi bắt đầu thì báo `EXPIRED_BEFORE_START`, như lệnh quét.
7. **Kiểm chỗ cũ chưa bị tráo.** Mở thư mục gần nhất còn tồn tại trên đường dẫn cũ và lấy tên thật. Khác với đường dẫn trong sổ thì báo `PATH_CHANGED`, không ghi gì. Từ thư mục đang giữ mở, tạo và mở **từng tầng** còn thiếu mà không đi theo liên kết, giữ mọi thư mục đó mở tới khi đổi tên xong ở bước 8, và ghi tệp qua thư mục cuối cùng. Thư mục đang được giữ mở thì không ai xoá hay thay bằng liên kết được. Agent chạy với quyền cao nhất của Máy, nên thiếu bước này thì một nhân viên có thể để tệp cho Agent cách ly, đổi thư mục cũ thành liên kết tới `C:\Windows\System32`, rồi xin khôi phục để ghi được tệp vào đó.
8. Chép tệp vào tên tạm cạnh chỗ cũ, trả lại chủ sở hữu và quyền cũ, rồi đổi sang tên cũ theo cách **không ghi đè**. Đã có tệp khác ở đó, hoặc một thư mục trên đường dẫn nay là tệp, thì xoá bản tạm và báo `PATH_OCCUPIED` (Đ6). Tên tạm bị người khác đặt sẵn thì cũng báo như vậy, không đụng vào thứ đang ở đó.
9. Trong một giao dịch: đổi mục sang Đã trả, xếp sự kiện khôi phục có `operation_id` là mã lệnh, ghi kết quả lệnh. Rồi xoá bản trong khu cách ly và bỏ dòng sổ.
10. Agent dừng giữa chừng thì khởi động lại **làm tiếp**, khác với quét (Q11). Trước hết xoá bản tạm dở. Chỗ cũ đã có đúng nội dung đó thì sang thẳng bước 9, kể cả khi ngoại lệ vừa bị gỡ, vì tệp đã về rồi và hồ sơ phải ghi như vậy. Chưa có thì làm lại từ bước 6.

**Chặn ứng dụng**

11. Xét lúc tạo tiến trình: so đường dẫn thật, rồi so SHA-256 của tệp. Mã băm nhớ lại được theo mã tệp, cỡ và giờ sửa; khoá này đổi thì tính lại.
12. Tệp ở danh sách không bao giờ chặn (mục 3.2), hoặc không đọc được để tính mã, thì cho chạy.
13. Chặn thì gửi sự kiện tiến trình `LAUNCH_BLOCKED`, có PID, ngay ở lần đầu với `attempts` là 1. Trong 1 phút kế tiếp, các lần thử cùng đường dẫn chỉ được đếm; hết phút mà có lần nào thì gửi một sự kiện, mang giờ và PID của lần cuối và số lần vừa đếm. Agent dừng giữa phút thì chỉ mất số đếm của phút đó.

## 8. Hợp đồng

### 8.1 Agent và server

Khối Protobuf nằm ở [06.4](04-luoc-do-su-kien.md) (`scan.proto`) và [06.1](01-giao-tiep-agent-server.md) (`uplink.proto`). Phần thêm cho Đợt 3:

| Tệp | Phần thêm |
| --- | --- |
| `scan.proto` | `ScanItemV1.quarantine_inventory` = 13; `QuarantineEvent` thêm `path`, `sha256`, `detection_type`, `size` (6–9); `QuarantineItemV1`, `QuarantineInventoryV1` |
| `uplink.proto`, khai báo | `HelloResult.accepts_quarantine_inventory` = 5; `CommandKind` `RESTORE` = 2; `PolicySection` `SCAN_EXCLUSIONS` = 2, `APP_BLOCKS` = 3, `FILE_EXCEPTIONS` = 4 |
| `uplink.proto`, gửi xuống | `Command.restore` = 11 (`RestoreCommand`); nội dung ba mục policy: `ScanExclusionsV1`, `AppBlocksV1`, `FileExceptionsV1` |
| `uplink.proto`, gửi lên | `ProcessActivityV1.Operation` `LAUNCH_BLOCKED` = 3 cùng `app_block` = 11 (`AppBlockMatchV1`); `EndpointAlertV1.quarantine_item_id` = 7; `CommandResultReason` `ITEM_NOT_FOUND`, `PATH_OCCUPIED`, `CONTENT_MISMATCH`, `EXCEPTION_MISSING`, `STORAGE`, `PATH_CHANGED` (6–11) |

Lô `payload_version` 2 trên luồng SCAN vẫn là `ScanBatchV1`, chỉ chứa `quarantine_inventory`. Ba nơi phải nhận thêm số này: Agent Gateway, `event-normalize.vrl` và consumer `agent.scan`. Công cụ DLQ phát lại nguyên số phiên bản cũ nên không phải sửa.

**Bên cũ gặp bên mới:**

| Tình huống | Kết quả |
| --- | --- |
| Agent cũ, server mới | Không khai mục hay loại lệnh mới nên không bao giờ nhận chúng. Sự kiện cách ly thiếu trường mới vẫn hiện, ghi rõ thiếu gì |
| Agent mới, Agent Gateway cũ | Gateway cũ không hiểu bản kê. Gửi nó trong lô `payload_version` 1 thì bị từ chối `INVALID_BATCH` và luồng SCAN dừng hẳn, mất cả sự kiện cách ly lẫn báo cáo quét. Vì vậy có hai lớp. Agent chỉ xếp bản kê khi Gateway nói nhận được, nên lùi Gateway không làm đứng luồng SCAN. Bản kê đã nằm sẵn trong hàng đợi lúc lùi thì mang `payload_version` 2 và bị từ chối `UNSUPPORTED_VERSION`; Agent giữ bản ghi và thử lại ở phiên sau, như luồng kết quả lệnh. Riêng những Máy này, mọi bản ghi SCAN xếp sau phải chờ Gateway lên lại, **kể cả sự kiện can thiệp Agent**, nên cảnh báo đó tới muộn |
| Agent mới, Event normalize cũ | Bản kê và `LAUNCH_BLOCKED` vào DLQ, phát lại được sau khi nâng. Vì vậy Agent nâng sau cùng |
| Agent mới, Agent Management cũ | Mục lạ trong `Hello` bị bỏ qua. Lô bản kê bị consumer cũ đếm rồi bỏ, không kéo theo báo cáo quét vì đi lô riêng; bản kê hôm sau bù |
| Agent Management cũ nhận lý do mới | Lưu là `other` |

### 8.2 Chuẩn hoá sang OCSF

Mỗi bản ghi SCAN vẫn thành đúng một sự kiện trong kho, kể cả bản kê: bước đối soát sau khôi phục cần thấy mọi số thứ tự ([06.1](01-giao-tiep-agent-server.md), Q50).

| Bản ghi | Sự kiện |
| --- | --- |
| `QuarantineEvent` | 7002 như hiện nay, thêm `file.path`, `file.hashes`, `file.size`, `edr.detection_type` khi có. Mã băm sai dạng thì vào DLQ |
| `QuarantineInventoryV1` | Device Inventory Info 5001, Collect 2. Chỉ giữ `edr.inventory.uid`, `part`, `part_count`, `num_items`; **không** chép danh sách tệp, vì trạng thái hiện tại nằm ở Agent Management |
| `LAUNCH_BLOCKED` | Process Activity 1007, Launch 1, `status_id` 2 (thất bại), profile `security_control` với `action_id` 2, `disposition_id` 2 (Blocked), `edr.app_block.kind`, `value`, `attempts` |
| `EndpointAlertV1` có `quarantine_item_id` | 2004 như hiện nay, thêm `edr.item_id` |

Bản kê thiếu mã, hoặc `part` ngoài 1–`part_count`, vào DLQ với `INVALID_SCAN_EVENT`. Lần chạy bị chặn mà thiếu PID hay thiếu `app_block` vào DLQ với `INVALID_EVENT_FIELD`.

**Ba bên đọc phải sửa cùng lúc**, nếu không trường mới có trong kho mà người dùng không thấy:

- Danh sách trường được trả ra ở `internal/eventsearch/ocsf.go`: thêm `edr.detection_type`, `edr.inventory`, `edr.app_block`.
- Tên loại sự kiện của Console (`class-labels.ts`): 5001 là "Bản kê cách ly".
- **Cây tiến trình** ([LLD 9.9 mục 9](09-09-tra-cuu-nang-cao.md)): lần chạy bị chặn cũng là 1007 Launch, nên cây sẽ hiện nó như một chương trình đang chạy, và có thể nhận nó làm cha của một tiến trình khác dùng lại PID đó. Câu đọc thêm `status_id`; nút có `bool blocked = 13` của `ProcessNode`; nút bị chặn không bao giờ được chọn làm cha và không tìm con. Nó còn cho biết PID đã đổi chủ từ lúc đó, nên cây ghi là thiếu chứ không nối sang tiến trình cũ hơn cùng PID. Trang ghi "đã bị chặn, không chạy".

**Đối chiếu IoC** (Đ11). Bên đối chiếu tự lấy mọi `hashes` của tệp trong sự kiện, nên sự kiện cách ly, khôi phục và lần chạy bị chặn nay cũng khớp được. Cùng IoC, cùng Máy, cùng ngày thì vào một cảnh báo, và phát hiện của bộ quét thường đã mở cảnh báo đó từ trước. Không phải sửa mã đối chiếu.

SOC tìm lần chạy bị chặn bằng `class_uid=1007 disposition_id=2`. Luật đang có trên tiến trình, như `certutil`, vẫn khớp cả lần chạy bị chặn: có người thử chạy cũng là điều cần biết.

### 8.3 Agent Management

Khối của `agent_policy.proto` và `agent_command.proto` nằm ở LLD 9.3 [mục 23.2](09-03-gui-xuong-agent.md#232-grpc-của-agent-management) và [6.3](09-03-gui-xuong-agent.md#63-agent-gateway-và-agent-management). Phần thêm cho Đợt 3:

| Message | Phần thêm |
| --- | --- |
| `ReportPolicyResponse` | `commands_waiting` = 1 |
| `FetchCommandsResponse` | `more` = 2 |
| `SaveGroupPolicyRequest` | `scan_exclusions` = 7, `app_blocks` = 8 (`PolicyListSetting`). Vắng là giữ nguyên |
| `GetGroupPolicyResponse` | Phần của nhóm (6, 7), phần đang có hiệu lực (8, 9, `EffectiveList`), `lists_over_limit` = 10 |
| `PolicyLoss` | `lists` = 4 (`PolicyListLoss`): mục, số mục sẽ mất, có mất khoá không |
| `GetPolicyVersionResponse` | Hai danh sách của phiên bản này (4, 5) và của phiên bản gần nhất trước đó **có** danh sách (6, 7). Bản cũ lưu xen giữa không có dòng danh sách; so với nó thì trang báo nhầm là vừa thêm mọi mục |
| `AgentCommand` | `restore` = 27 (`RestoreTarget`) |
| `ListCommandsRequest` | `kinds` = 12. Rỗng là chỉ lệnh quét, để API Gateway bản cũ không nhận loại lệnh nó không biết |

Danh sách phương thức theo danh tính dịch vụ (`internal/agentmanagement/enroll.go`) thêm bốn phương thức dưới đây, chỉ cho API Gateway. Dịch vụ mới `AgentQuarantineService` trong tệp `agent_quarantine.proto`, LLD này giữ bản chép:

```proto
// Tệp cách ly, khôi phục và ngoại lệ tệp (LLD 9.4).
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "google/protobuf/timestamp.proto";

// Chỉ dành cho API Gateway. Agent Management kiểm lại vai trò và phạm vi nhóm của actor. Bản cài ngoài phạm vi
// trả NOT_FOUND như không có.
service AgentQuarantineService {
  // Một trang tệp đang cách ly của một bản cài, mới cách ly trước.
  rpc ListQuarantineItems(ListQuarantineItemsRequest) returns (ListQuarantineItemsResponse);
  // Tạo lệnh khôi phục và ngoại lệ. FAILED_PRECONDITION: AGENT_ENDED, AGENT_UNSUPPORTED, RESTORE_NO_HASH,
  // FILE_EXCEPTION_LIMIT. ALREADY_EXISTS khi batch_id thuộc yêu cầu khác.
  rpc RestoreQuarantineItem(RestoreQuarantineItemRequest) returns (RestoreQuarantineItemResponse);
  // Một trang ngoại lệ còn hiệu lực của một bản cài.
  rpc ListFileExceptions(ListFileExceptionsRequest) returns (ListFileExceptionsResponse);
  // Gỡ một ngoại lệ, có hiệu lực ngay. Lệnh khôi phục Chờ gửi của cùng nội dung bị huỷ theo.
  rpc RemoveFileException(RemoveFileExceptionRequest) returns (RemoveFileExceptionResponse);
}

message ListQuarantineItemsRequest {
  AdminActor actor = 1; // Ba vai trò.
  string agent_id = 2; // Bản cài cần xem.
  string item_id = 3; // Chỉ lấy đúng mục này; rỗng là mọi mục.
  int32 limit = 4; // 0 dùng 50, tối đa 100.
  string cursor = 5; // Từ trang trước.
}

message ListQuarantineItemsResponse {
  repeated QuarantineItem items = 1;
  string next_cursor = 2; // Rỗng khi hết.
  google.protobuf.Timestamp inventory_at = 3; // Bản kê đủ gần nhất; vắng khi chưa có, khi đó danh sách có thể thiếu.
  bool incomplete = 4; // Có mục bị bỏ từ bản kê gần nhất: quá trần hoặc sai dạng (mục 5.3).
  bool can_restore = 5; // Bản cài còn hoạt động và có hỗ trợ khôi phục.
}

// Một tệp đang cách ly. Tên và đường dẫn do Agent gửi, chỉ hiện như chữ thường.
message QuarantineItem {
  string item_id = 1; // Mã mục do Agent cấp.
  string file_name = 2; // Tên tệp.
  string path = 3; // Chỗ cũ; rỗng khi Agent không gửi.
  bytes sha256 = 4; // 32 byte; rỗng khi không có, khi đó không khôi phục được.
  string detection_type = 5; // Vì sao bị cách ly; rỗng khi không biết.
  optional int64 size = 6; // Cỡ tệp; vắng khi không biết.
  google.protobuf.Timestamp quarantined_at = 7; // Giờ cách ly theo Máy.
  string command_id = 8; // Lệnh khôi phục gần nhất của mục; rỗng khi chưa có.
  string command_state = 9; // Trạng thái của lệnh đó.
  bool gone = 10; // Tệp đã rời khu cách ly. Chỉ gặp khi hỏi đúng một item_id.
}

message RestoreQuarantineItemRequest {
  AdminActor actor = 1; // Administrator hoặc SOC Analyst.
  string batch_id = 2; // UUID của yêu cầu, giữ nguyên khi gửi lại.
  string agent_id = 3; // Bản cài đang giữ tệp.
  string item_id = 4; // Mục cần khôi phục.
  int64 expires_in_seconds = 5; // 3600–604800.
  bytes alert_id = 6; // 32 byte của cảnh báo dẫn tới lệnh; rỗng khi tạo từ trang Máy.
}

message RestoreQuarantineItemResponse {
  string command_id = 1; // Lệnh vừa tạo, hoặc lệnh đang mở của mục này.
  bool existing = 2; // true khi trả lại lệnh đang mở.
}

message ListFileExceptionsRequest {
  AdminActor actor = 1; // Ba vai trò.
  string agent_id = 2; // Bản cài cần xem.
  int32 limit = 3; // 0 dùng 50, tối đa 100.
  string cursor = 4; // Từ trang trước.
}

message ListFileExceptionsResponse {
  repeated FileException items = 1; // Mới nhất trước.
  string next_cursor = 2; // Rỗng khi hết.
}

// Một nội dung tệp được phép trên một bản cài. Nhiều lần khôi phục cùng nội dung gộp làm một dòng.
message FileException {
  bytes sha256 = 1; // 32 byte.
  string file_name = 2; // Tên tệp của lần khôi phục gần nhất.
  string path = 3; // Chỗ cũ của tệp đó.
  google.protobuf.Timestamp created_at = 4; // Lần khôi phục gần nhất.
  string created_by_name = 5; // Người khôi phục.
  string command_id = 6; // Lệnh khôi phục gần nhất.
  string command_state = 7; // Trạng thái của lệnh; rỗng khi lệnh đã xoá theo hạn lưu.
}

message RemoveFileExceptionRequest {
  AdminActor actor = 1; // Administrator hoặc SOC Analyst.
  string agent_id = 2; // Bản cài.
  bytes sha256 = 3; // Nội dung thôi được phép.
}

message RemoveFileExceptionResponse {}
```

`EventItem` của Event Search thêm `string quarantine_item_id = 11`, đọc từ `edr.item_id`, để trang cảnh báo biết sự kiện mẫu nào có tệp khôi phục được. Trường này chỉ có khi đọc theo ID, không có ở danh sách và kết quả tìm, vì lấy nó phải mở JSON của mọi dòng ứng viên.

### 8.4 REST

| Tuyến | Quyền | Việc |
| --- | --- | --- |
| `GET /api/v1/quarantine?agent_id=&item_id=&limit=&cursor=` | `quarantine.read` | Tệp đang cách ly của một bản cài |
| `POST /api/v1/quarantine/restore` | `quarantine.write` | Gửi `{ batch_id, agent_id, item_id, expires_in_seconds, alert_id }`, nhận `{ command_id, existing }` |
| `GET /api/v1/file-exceptions?agent_id=&limit=&cursor=` | `quarantine.read` | Ngoại lệ còn hiệu lực |
| `POST /api/v1/file-exceptions/remove` | `quarantine.write` | Gửi `{ agent_id, sha256 }`, nhận 204 |
| `GET`, `PUT /api/v1/agent-groups/{group_id}/policy` | Như hiện nay | Thêm `scan_exclusions`, `app_blocks`, `effective_exclusions`, `effective_blocks`. Thân của `PUT` tối đa 2 MiB |
| `GET /api/v1/agent-groups` | Như hiện nay | `has_own_policy` tính cả hai danh sách |
| `GET /api/v1/commands` | Như hiện nay | Có cả lệnh khôi phục: `kind` là `restore`, thêm `restore: { file_name, path, sha256 }` |
| `GET /api/v1/alerts/{alert_id}/events` | Như hiện nay | Mỗi sự kiện thêm `quarantine_item_id`, `null` khi không có |

```json
{
  "expected_version": 4,
  "scan_exclusions": { "entries": [ { "kind": "folder", "value": "D:\\SaoLuu", "note": "sao lưu đêm làm máy chậm" } ], "locked": false },
  "dry_run": true
}
```

**Khuôn JSON.** `null` nghĩa là không có hoặc không biết; mảng không bao giờ là `null`.

| Chỗ | Trường thêm |
| --- | --- |
| `GET …/policy` | `scan_exclusions`, `app_blocks`: `{ entries: [{ kind, value, note }], locked }`. `effective_exclusions`, `effective_blocks`: `{ entries: [{ kind, value, note, source }], locked_by }`, `source` và `locked_by` cùng khuôn nhóm đang có; `note` là `null` khi nguồn ngoài phạm vi. `lists_over_limit` |
| `PUT …/policy` | `scan_exclusions`, `app_blocks`: `{ entries, locked }`; vắng cả mục là giữ nguyên, có mục thì phải đủ hai trường |
| `impact.losses[]` | `lists: [{ section, entries, locked }]`; `scan_schedule` là `null` khi nhóm đó không mất lịch |
| `GET …/policy/versions/{version}` | `scan_exclusions`, `app_blocks`, `previous_scan_exclusions`, `previous_app_blocks`: `{ entries, locked }` hoặc `null` khi phiên bản không nói gì về danh sách |
| `GET /quarantine` | `{ items: [{ item_id, file_name, path, sha256, detection_type, size, quarantined_at, command_id, command_state, gone }], next_cursor, inventory_at, incomplete, can_restore }` |
| `GET /file-exceptions` | `{ items: [{ sha256, file_name, path, created_at, created_by_name, command_id, command_state }], next_cursor }` |
| Lệnh ở `GET /commands`, `/commands/{id}` | `kind` là `scan` hoặc `restore`; `scan_mode` là `null` với lệnh khôi phục; `restore: { item_id, file_name, path, sha256 }`, `null` với lệnh quét |
| `GET /events/{id}/process-tree` | Mỗi nút thêm `blocked` |
| `GET /alerts/{id}/events` | Mỗi sự kiện thêm `quarantine_item_id` |

SHA-256 luôn là 64 ký tự hex thường. Agent Management trả chi tiết lỗi trong `ErrorInfo.metadata`: `entries` và `groups` là chuỗi JSON đúng khuôn ở bảng dưới.

Mã lỗi mới. Các mã cũ của lệnh và policy giữ nguyên nghĩa:

| HTTP | Mã | Khi nào |
| --- | --- | --- |
| 400 | `POLICY_ENTRY_INVALID` | Có mục sai. Thân lỗi thêm `entries: [{ section, index, reason }]`, tối đa 50 mục, `reason` theo bảng ở mục 3.1 |
| 404 | `NOT_FOUND` | Bản cài không có hoặc ngoài phạm vi; tệp không còn trong khu cách ly; ngoại lệ không có |
| 409 | `POLICY_TOO_MANY_ENTRIES` | Có nhóm quá 500 mục, hoặc cả cây quá 10.000. Thân lỗi thêm `groups: [{ group_id, name, entries }]`, tối đa 20 nhóm |
| 409 | `POLICY_TOO_LARGE` | Nội dung gửi xuống của cả cây quá 32 MiB |
| 409 | `AGENT_ENDED`, `AGENT_UNSUPPORTED` | Bản cài đã kết thúc; Agent chưa hỗ trợ khôi phục |
| 409 | `RESTORE_NO_HASH` | Tệp không có mã băm |
| 409 | `FILE_EXCEPTION_LIMIT` | Bản cài đã có 1.000 ngoại lệ |

## 9. Quyền và kiểm toán

| Hành động | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| `quarantine.read` | Có | Có | Có |
| `quarantine.write` | Có | Có | Không |
| `policies.write` cho hai danh sách | Có, cần phạm vi toàn bộ | Không | Không |

Mọi đường đọc và ghi lọc theo **nhóm hiện tại** của bản cài, như lệnh. Huỷ lệnh khôi phục dùng `commands.write`, cùng hai vai trò. Mục của nhóm ngoài phạm vi vẫn hiện vì nó quyết định Máy của người xem chạy thế nào, nhưng không lộ tên nhóm và ghi chú.

| Thao tác | Bản ghi kiểm toán |
| --- | --- |
| Khôi phục | `quarantine.restore`, đối tượng là mã lệnh; `details` có bản cài, mục, SHA-256, đường dẫn, hạn, cảnh báo. Trả lại lệnh đang mở mà phải bật lại ngoại lệ thì ghi thêm `existing`; không đổi gì thì không ghi |
| Khôi phục bị từ chối | Cùng hành động, thất bại, lý do là mã lỗi |
| Gỡ ngoại lệ | `file_exception.remove`, đối tượng là SHA-256; `details` có bản cài, tên tệp và số lệnh bị huỷ theo. Mỗi lệnh bị huỷ có thêm dòng `agent_command.cancel` |
| Xem bản cài ngoài phạm vi | `quarantine.read` thất bại, lý do `NOT_FOUND`. Không ghi được thì 503 |
| Lưu danh sách | `agent_policy.save` như hiện nay; `details.lists` có số mục thêm, số mục bớt, và tối đa 100 giá trị của mỗi loại. Nội dung đủ nằm ở lịch sử policy. Ghi cả danh sách thì bản ghi có thể vượt trần 1 MiB của topic `audit` |
| Nhóm bên dưới mất danh sách | `agent_policy.clear` như hiện nay; `details.lost_lists` có số mục đã mất |
| Hệ thống gỡ ngoại lệ của lệnh hỏng | Không ghi; lý do và giờ nằm trên chính dòng ngoại lệ |

## 10. Trang

**Trang Nhóm** có thêm hai phần cạnh **Lịch quét**: **Loại trừ quét** và **Chặn ứng dụng**.

- Mỗi phần có hai bảng: **Của nhóm này**, thêm, sửa và xoá được, và **Kế thừa**, chỉ đọc, có cột nhóm nguồn. Phía trên ghi "12/500 mục đang có hiệu lực, tính chung hai danh sách".
- Thêm mục: chọn loại, nhập giá trị, nhập ghi chú. Dán đường dẫn có dấu nháy từ Windows thì trang bỏ nháy. Mục sai được chỉ ngay tại dòng, bằng câu nói cách sửa, ví dụ "Ghi đường dẫn đầy đủ, như `C:\CongCu\psexec.exe`, hoặc chặn bằng SHA-256". Chỉ server kiểm đường dẫn; trang chỉ bắt ô trống và ghi chú dài, để quy tắc ở mục 3.1 có một nhà.
- Thư mục rất rộng (`C:\Windows`, `C:\Users`, `C:\ProgramData`, `C:\Program Files` và `(x86)`) vẫn lưu được, nhưng trang cảnh báo mọi tệp bên trong sẽ không được kiểm.
- Dưới ô SHA-256 của loại trừ ghi "Không làm quét nhanh hơn". Dưới phần chặn ghi các tệp không bao giờ bị chặn.
- Lưu, khoá, xác nhận, hai người cùng sửa, lịch sử và quay về dùng chung với lịch quét. Lịch sử hiện mục thêm và mục bớt. Lịch sử và hộp xác nhận cũng nói khi chỉ đổi cách viết hoa của một đường dẫn, vì Máy vẫn phải nhận lại danh sách. Người khác vừa lưu một mục khác của cùng nhóm thì phần đang nhập vẫn giữ và lưu tiếp được. Người đó đổi đúng mục đang sửa dở thì chữ vừa gõ cũng được giữ, và trang hỏi.

**Trang Máy**, ngăn chi tiết:

- **Tệp cách ly**: tên, chỗ cũ, lý do, giờ, SHA-256, trạng thái lệnh khôi phục nếu có, nút **Khôi phục**. Trên đầu ghi "Bản kê gần nhất 08:02 hôm nay", hoặc "Chưa có bản kê: có thể thiếu tệp cách ly từ trước".
- Không khôi phục được thì nút tắt và ghi lý do: không có mã băm, Agent chưa hỗ trợ, bản cài đã kết thúc.
- **Hộp khôi phục**: "`hoadon.dll` sẽ về `C:\KeToan\bin` và **được phép trên KT-05** từ nay, kể cả khi bộ quét coi nó là mã độc. Máy khác không bị ảnh hưởng." Hạn chọn như hộp Quét máy, cùng mặc định. Tệp đang bị chặn ứng dụng trên Máy đó thì thêm "Tệp vẫn không chạy được vì đang bị chặn ở nhóm Toàn tổ chức".
- **Ngoại lệ tệp**: tên, SHA-256, người khôi phục, giờ, nút **Gỡ**, có hộp xác nhận nói lệnh khôi phục đang chờ của tệp đó cũng bị huỷ. Lệnh ở Không rõ kết quả thì ghi "Chưa biết tệp đã về chỗ cũ hay chưa".
- **Policy**: thêm số mục loại trừ và chặn đang có hiệu lực, trạng thái của từng mục policy.

**Trang chi tiết cảnh báo.** Sự kiện mẫu có tệp bị cách ly thì có nút **Khôi phục tệp**, mở cùng hộp thoại. Read-only thấy liên kết sang trang Máy thay cho nút. Tệp đã rời khu cách ly thì hộp nói vậy. Server chưa thấy mục đó thì **không** nói tệp không còn, mà nói "Chưa thấy tệp này trong danh sách cách ly của KT-05", kèm giờ bản kê gần nhất và câu danh sách chưa đủ nếu có: cảnh báo thường tới trước sự kiện cách ly vài giây. Sự kiện đã quá một giờ thì trang không khuyên đợi nữa, mà nói tệp có thể đã được khôi phục hoặc bị xoá, vì dấu của tệp đã rời chỉ giữ 30 ngày. Agent bản cũ không gửi mã mục thì thay bằng liên kết "Xem tệp cách ly của KT-05".

**Trang Lệnh.** Lệnh khôi phục hiện tên tệp thay cho kiểu quét. Lệnh hết hạn hoặc bị huỷ thì ghi tệp vẫn trong khu cách ly; riêng lệnh bị đóng vì khôi phục database hay vì Agent đã bị thay thì ghi chưa biết tệp đang ở đâu. Lý do lỗi có câu riêng, ví dụ "Chỗ cũ đã có tệp khác", hay "Thư mục cũ nay dẫn tới chỗ khác nên không khôi phục. Kiểm tra Máy trước khi thử lại".

Read-only thấy đủ nội dung, không có nút sửa nào. Lỗi máy chủ thì giữ dữ liệu đã tải và có nút **Thử lại**.

## 11. Hành vi khi lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy gì |
| --- | --- | --- |
| Agent Management dừng sau commit lúc khôi phục, chưa phát thông báo | Lần đối chiếu 60 giây thấy danh sách ngoại lệ lệch | Lệnh Chờ gửi lâu hơn khoảng một phút |
| Mất báo cáo "đã áp ngoại lệ" | Server gửi lại danh sách, Agent luôn trả lời | Như trên |
| Agent dừng giữa lúc khôi phục | Mở lại thì làm tiếp (mục 7 bước 10) | Đang chạy, rồi Xong |
| Agent dừng sau khi chép tệp, trước khi xoá khỏi sổ | Mở lại thấy chỗ cũ đã có đúng nội dung thì chỉ ghi sổ và báo kết quả | Xong, đúng một tệp |
| Đĩa của Máy đầy | Danh sách ngoại lệ báo lỗi `STORAGE`, lệnh không được gửi; hoặc lệnh báo Lỗi `STORAGE` | Mục policy Lỗi, hoặc lệnh Lỗi. Tệp vẫn trong khu cách ly |
| Mất một sự kiện cách ly hoặc khôi phục | Bản kê kế tiếp sửa | Danh sách sai tối đa một ngày |
| Mất một phần bản kê | Khoảng đó giữ nguyên tới hôm sau | "Bản kê gần nhất" vẫn ghi lần đủ trước đó |
| Tin SCAN bị phát lại từ DLQ, hoặc group mất vị trí | Vị trí cũ hơn nên không đổi gì | Không thấy gì |
| Một Agent gửi dồn luồng SCAN | Gateway hẹn lại phần quá 600 bản ghi mỗi phút (mục 5.4) | Danh sách và lần quét gần nhất của chính Máy đó tới chậm; Máy khác không đổi |
| Agent cứ cách ly rồi khôi phục bằng mã mới | Mục mới bị bỏ khi bản cài có 20.000 dòng, được đếm | Danh sách thiếu tệp mới, trang ghi "Danh sách chưa đủ" |
| Đồng hồ PostgreSQL lùi | Tin mới có vị trí nhỏ hơn và bị bỏ, kể cả bản kê | Danh sách đứng yên tới khi giờ thật vượt mốc cũ, như lần quét gần nhất. "Bản kê gần nhất" cũng đứng yên nên người xem thấy nó cũ |
| PostgreSQL của Agent Management dừng | Consumer thử lại, thưa dần tới 30 giây; không bỏ tin | 503. Agent vẫn chạy danh sách trên đĩa |
| Redpanda dừng | Sự kiện nằm ở hàng đợi của Agent. Lưu và khôi phục vẫn commit | Danh sách cách ly đứng yên |
| Agent Gateway dừng | Lệnh và policy chờ | Chờ gửi, Đang chờ |
| Agent Gateway bị lùi về bản cũ | Agent thôi gửi bản kê; sự kiện cách ly vẫn đi. Máy có bản kê đang nằm trong hàng đợi lúc đó thì giữ cả luồng SCAN, thử lại mỗi phiên | "Bản kê gần nhất" đứng yên. Ở số ít Máy kia, danh sách cách ly, lần quét gần nhất và cảnh báo can thiệp Agent tới muộn, không mất |
| Event normalize, ClickHouse dừng | Không ảnh hưởng danh sách và khôi phục | Chỉ lịch sử bảo vệ chậm |
| Event Search dừng | Trang cảnh báo không đọc được sự kiện mẫu nên không có nút khôi phục | Khôi phục từ trang Máy vẫn được |
| Identity & Access dừng | Như các trang khác | Như các trang khác |
| Kiểm toán không ghi được | Không khôi phục, không gỡ, không lưu | 503 |
| Nhân viên đổi thư mục cũ thành liên kết rồi xin khôi phục | Agent thấy tên thật khác sổ, không ghi (mục 7 bước 7) | Lệnh Lỗi, trang nói thư mục cũ nay dẫn tới chỗ khác |
| Hai người cùng khôi phục một tệp | Index duy nhất; người sau nhận lệnh đang có | Cùng dẫn tới một lệnh |
| Khôi phục đua với gỡ ngoại lệ cùng mã | Cả hai khoá bản cài nên chạy lần lượt | Gỡ trước thì khôi phục tạo lại. Khôi phục trước thì gỡ huỷ luôn lệnh nếu chưa gửi |

**Khôi phục database** theo quy trình ở LLD 9.3 mục 10.3, không thêm bước:

- Danh sách, ngoại lệ và policy về bản sao. Consumer `agent.scan` đọc lại 72 giờ, phần cũ hơn do bản kê sửa trong một ngày.
- Ngoại lệ tạo sau lúc sao lưu biến mất: Agent nhận danh sách cũ, và lần quét sau cách ly lại tệp đó. Ngoại lệ đã gỡ sau lúc sao lưu thì sống lại. Người vận hành lọc trang Kiểm toán theo `quarantine.restore` và `file_exception.remove` từ giờ sao lưu để làm lại.
- Lệnh khôi phục đang chờ theo lựa chọn `keep` hay `cancel` như lệnh quét. Agent thật ra đã làm xong lệnh sau lúc sao lưu thì kết quả đọc lại đưa lệnh về Xong, và vòng quét bật lại ngoại lệ.
- Agent nhận lại đúng một lệnh nó đã làm xong thì chỉ báo lại kết quả cũ.

## 12. Cấu hình, số đo, triển khai

**Cấu hình.** Không có biến môi trường mới. Hằng số có tên trong mã: 500 mục mỗi Máy, 10.000 mục và 32 MiB nội dung cả cây, 1.024 byte một đường dẫn, 10.000 tệp cách ly, 20.000 dòng và 1.000 ngoại lệ mỗi bản cài, 600 bản ghi SCAN mỗi phút mỗi Agent, 16 phần bản kê mỗi lô, 20 lệnh một lần lấy, 30 ngày giữ dấu tệp đã rời khu cách ly.

| Số đo của Agent Management | Ý nghĩa | Cần chú ý khi |
| --- | --- | --- |
| `edr_agent_policy_failed_sections{section}` | Số Máy đang báo lỗi ở từng mục | Lớn hơn 0 |
| `edr_agent_quarantine_skipped_total{reason}` | Mục hoặc phần bản kê bị bỏ: thiếu mã, khoảng sai, quá trần, quá 16 phần trong một lô | Tăng liên tục |
| `edr_agent_quarantine_stale_inventory` | Số Agent online có khai mục ngoại lệ tệp mà bản kê đủ gần nhất quá 48 giờ; chưa từng có bản kê nào thì tính từ lúc đăng ký | Lớn hơn 0 kéo dài |

Agent Gateway thêm `edr_agent_gateway_scan_throttled_total`: số lô SCAN bị trả `RETRY_LATER` vì quá trần của một Agent. Đọc như số của kết quả lệnh ở LLD 9.3 mục 11.

Agent khai mục ngoại lệ tệp là Agent phải gửi bản kê; không có cờ riêng. `deploy/prometheus/prometheus.yaml` chỉ giữ các số đo có tên trong bộ lọc, nên thêm `edr_agent_quarantine_*`.

**Thứ tự nâng cấp:**

1. Event normalize, để hiểu bản kê và `LAUNCH_BLOCKED` trước khi Agent gửi.
2. Agent Management (migration `00026`), Identity & Access, Event Search.
3. Agent Gateway.
4. API Gateway và Console.
5. Agent.

**Đường lùi**, ngược lại:

| Lùi | Hệ quả |
| --- | --- |
| API Gateway, Console | Không sửa danh sách, không khôi phục. Trang Lệnh chỉ hiện lệnh quét |
| Agent Gateway | Lệnh khôi phục tới chậm hơn, tối đa 60 giây. Không có bản kê mới. Máy nào có bản kê chưa kịp gửi lúc lùi thì luồng SCAN đứng, **gồm cả cảnh báo can thiệp Agent**, và tự chạy tiếp khi Gateway lên lại (mục 8.1) |
| Agent Management | Agent giữ danh sách và ngoại lệ trên đĩa. Lệnh khôi phục đang chờ thành Hết hạn. Trang Lệnh ghi lệnh khôi phục là "Quét nhanh". Lưu lịch trong lúc lùi không mất danh sách khi nâng lại (mục 4.4). **Nâng lại xong phải khởi động lại Agent Gateway**: bản cũ ghi mọi mục nó không biết là chưa hỗ trợ, và chỉ phiên mới mới khai lại |
| Event normalize | Bản kê và lần chạy bị chặn vào DLQ, phát lại sau |
| Migration `00026` | Mất danh sách, ngoại lệ và lịch sử của chúng, cùng lịch sử lệnh khôi phục |

Muốn bỏ hết chặn trước khi lùi thì xoá danh sách ở nhóm gốc, khoá lại, chờ mọi Máy Đã áp dụng.

## 13. Kiểm thử

Seam 1 là lab Compose, seam 2 là dịch vụ thật với kho thật trong `test/integration`, như LLD 9.3.

| Seam | Kịch bản | Dấu hiệu đúng |
| --- | --- | --- |
| Unit | Từng dòng bảng ở mục 3.1, mỗi dòng có ca hợp lệ sát ranh giới, và đúng mã lý do chứ không chỉ "sai": `C:\`, `C:\*`, `/`, nháy, `%TEMP%`, `PROGRA~1`, `\\may\chung`, `\\?\C:\a`, 1.024 và 1.025 byte | Đúng giá trị đã chuẩn hoá hoặc đúng mã lý do |
| Unit | Agent so đường dẫn: hoa thường, thư mục con, `SaoLuu` và `SaoLuu2`, tệp đi qua liên kết, "Kế toán" dạng dựng sẵn và dạng tổ hợp | Khớp đúng như mục 3.1 |
| Unit | Bảng ưu tiên ở mục 3.2, mọi tổ hợp chặn, ngoại lệ, loại trừ; quét theo lệnh, theo lịch và lúc mở tệp (Đ3) | Chặn luôn thắng; ngoại lệ không vượt chặn (Q28); loại trừ có tác dụng ở cả ba |
| Unit | Chặn `lsass.exe` bằng đường dẫn và bằng SHA-256; tệp không đọc được (Đ4) | Server từ chối; Agent bỏ qua mục đó, áp mục khác; cho chạy |
| Unit | Cộng dồn trên cây 5 tầng, trùng giữa hai nhóm, khoá ở từng tầng; cây ngẫu nhiên lưu, khoá, dời nhiều lần | Tính lại từ đầu ra đúng dòng đã lưu; cùng danh sách ra cùng chuỗi băm |
| Unit | Sự kiện và bản kê theo mọi thứ tự, có trùng, có mất từng phần | Cùng một danh sách; mất một phần chỉ ảnh hưởng khoảng của nó |
| Unit | Agent chết ở từng bước cách ly và khôi phục; hàng đợi đầy ở từng bước | Tệp ở đúng một chỗ, còn đủ đường dẫn cũ; tệp đã trả không hiện lại; kết quả cuối là Xong |
| Unit | Tệp đổi nội dung ngay trước khi bị chuyển, hoặc không tính được mã băm, có và không có Agent chết giữa chừng | Luôn còn đúng một bản của tệp; mã trong sổ khớp bản đang giữ, và khôi phục được |
| Unit | Thư mục cũ thành liên kết tới chỗ khác, trước lúc khôi phục và giữa lúc đang ghi; thư mục vừa được tạo lại bị thay bằng liên kết | `PATH_CHANGED`; không tệp nào xuất hiện ở đích của liên kết |
| 2 | Lưu làm một nhóm có 501 mục, tính chung hai danh sách (Đ2); dời nhóm làm vượt; cả cây quá 10.000; 1.000 nhóm với 490 đường dẫn dài ở nhóm gốc | `POLICY_TOO_MANY_ENTRIES`, nêu đúng nhóm; ca cuối là `POLICY_TOO_LARGE`; không gì đổi |
| 2 | Khoá khi hai nhóm con có danh sách riêng; mở khoá | Mất danh sách trong cùng giao dịch, lịch sử còn; không tự trở lại |
| 2 | Khoá riêng từng mục trong ba mục khi nhóm con có đủ cả ba; dời nhóm làm mất hai mục vì hai nhóm khoá khác nhau | Chỉ mất đúng mục bị khoá, hai mục kia còn nguyên |
| 2 | Quay về bản có trước Đợt 3 | Chỉ lịch đổi, danh sách giữ nguyên |
| 2 | Bản cũ lưu lịch cho nhóm đang có danh sách, trước và sau khi bản mới khởi động; bản cũ xoá lịch sử quá 365 ngày; bản cũ tạo, dời, xoá nhóm (mục 4.4) | Danh sách còn nguyên ở mọi ca; policy đích được tính lại đúng; lịch sử không báo nhầm mục thêm |
| 2 | Bản cũ dời hai nhóm 300 mục vào dưới hai nhóm 300 mục, rồi khởi động bản mới | Các nhóm khác được sửa; hai nhóm vượt trần giữ policy đích cũ, Máy ở đó là Đang chờ và trang nói rõ; sửa nhóm thứ ba được; bớt mục ở nhóm vượt được |
| 2 | Nhóm chưa có dòng policy đích | Máy ở đó là Đang chờ, không phải Đã áp dụng |
| 2 | Agent Đợt 2 với hai danh sách trống, rồi có mục (Đ8) | Đã áp dụng; rồi Agent chưa hỗ trợ |
| 2 | Xem trước khi mọi Agent còn bản Đợt 2; một mục kẹt 40 phút còn mục khác vừa đổi | Đếm đủ Máy chưa hỗ trợ; Máy bị tính là chậm |
| 2 | Agent báo lỗi một trong ba mục | Hai mục kia lên bản mới; Máy hiện Lỗi, chỉ đúng mục |
| 2 | Khôi phục khi Agent online | Agent nhận danh sách ngoại lệ trước, lệnh sau; không lúc nào ngược lại |
| 2 | Khôi phục khi Agent báo lỗi `STORAGE` ở danh sách ngoại lệ | Lệnh đứng ở Chờ gửi, hết hạn, ngoại lệ bị gỡ |
| 2 | Lệnh khôi phục kết thúc theo từng trạng thái; kết quả muộn sau Không rõ kết quả (Đ7) | Ngoại lệ đúng bảng ở mục 6.3 |
| 2 | Hai tệp cùng nội dung: khôi phục một tệp Xong, một tệp Lỗi | SHA-256 vẫn được phép |
| 2 | Gỡ ngoại lệ khi lệnh cùng mã đang Chờ gửi, Đã gửi trên Máy mất mạng, Đang chạy | Gỡ được ngay ở cả ba; lệnh Chờ gửi bị huỷ; hai lệnh kia thành Lỗi hoặc tệp bị cách ly lại; lệnh về Xong muộn không bật lại ngoại lệ |
| 2 | Lệnh thứ nhất Không rõ kết quả, lệnh thứ hai cho cùng tệp báo Lỗi | Không còn ngoại lệ nào của tệp đó; lệnh thứ nhất về Xong muộn, kể cả sau 40 ngày, thì có lại |
| 2 | Bấm Khôi phục khi Agent chưa nhận danh sách ngoại lệ | Gateway hỏi lệnh đúng một lần rồi chờ báo cáo, không quay vòng |
| 2 | Khôi phục 45 tệp trên một Máy đang tắt, rồi Máy nối lại | Lệnh đi theo lượt tối đa 20, đủ 45, mỗi lệnh chạy một lần |
| 2 | Tệp không có mã băm; bản cài đã kết thúc; Agent chưa hỗ trợ; ngoại lệ thứ 1.001 | `RESTORE_NO_HASH`, `AGENT_ENDED`, `AGENT_UNSUPPORTED`, `FILE_EXCEPTION_LIMIT`; không gì đổi |
| 2 | Hai người cùng khôi phục; khôi phục đua với gỡ, với huỷ, với thu hồi chứng chỉ | Một lệnh; không deadlock; danh sách gửi Agent luôn khớp bảng ngoại lệ |
| 2 | Agent Management dừng ngay sau commit của khôi phục; mất báo cáo đã áp ngoại lệ; mất thông báo `agent.downlink` | Lần đối chiếu kế tiếp gửi bù; lệnh chạy đúng một lần |
| 2 | PostgreSQL dừng khi consumer `agent.scan` đang đọc; Redpanda dừng khi khôi phục | Consumer đợi rồi ghi đủ; khôi phục vẫn commit và tới Agent sau |
| 2 | Event Search dừng khi mở trang cảnh báo | Trang vẫn mở, không có nút khôi phục; trang Máy khôi phục được |
| 2 | Chuyển Máy sang nhóm khác; cài lại Agent | Ngoại lệ còn; bản cài mới không có ngoại lệ nào |
| 2 | Lô SCAN có `item_id` 200 ký tự, tên có byte NUL, mã băm sai, giờ năm 2099, bản kê khoảng ngược, bản kê có một mã lặp hai lần, hai mã chỉ khác nhau ở ký tự điều khiển, mục đang có nay thiếu tên, cỡ âm, 10.001 mục | Phần hợp lệ được ghi, lần quét gần nhất vẫn cập nhật, phần sai được đếm, consumer đọc tiếp lô sau |
| 2 | Agent cách ly rồi khôi phục 20.001 lần, mỗi lần một mã mới (Đ9) | Dừng ở 20.000 dòng; mục đã có vẫn cập nhật; trang nói danh sách chưa đủ, tới bản kê sau |
| Unit | Một Agent gửi 768 bản ghi SCAN trong một phút; Agent khác và luồng khác gửi cùng lúc | Lô thứ ba nhận `RETRY_LATER` 60 giây, phiên vẫn mở; hai bên kia không bị hẹn |
| 2 | Một lô có 20 bản kê, mỗi bản một phần | Bốn bản đầu bị bỏ và bị đếm; danh sách đúng bản cuối, không có dấu thiếu |
| 2 | Bỏ cả một phần bản kê; bỏ một mục rồi mất phần cuối; hôm sau có bản kê đủ và sạch | Trang nói danh sách chưa đủ ở hai ca đầu, hết nói ở ca cuối |
| 2 | Agent mới nối vào Agent Gateway bản cũ, tới giờ gửi bản kê, rồi bị can thiệp; lặp lại với một bản kê đã nằm sẵn trong hàng đợi, rồi Gateway lên lại | Ca đầu: không xếp bản kê, cảnh báo can thiệp tới ngay. Ca sau: luồng SCAN không dừng hẳn, mọi bản ghi tới đủ, đúng thứ tự |
| 2 | Bản kê cũ phát lại khi bản kê mới mới tới một nửa | "Bản kê gần nhất" vẫn thành bản mới khi đủ phần |
| 2 | Bản cài ngoài phạm vi, Read-only gọi thẳng gRPC và REST, ở cả bốn tuyến | 404 có kiểm toán; 403 |
| 2 | Kiểm toán hỏng lúc khôi phục, gỡ, lưu danh sách | 503, không gì đổi |
| 2 | Tệp cách ly, khôi phục và chương trình bị chặn có mã nằm trong danh sách IoC (Đ11) | Vào một cảnh báo IoC của Máy đó trong ngày |
| 2 | Lệnh khôi phục báo Lỗi `STORAGE`; đồng hồ PostgreSQL lùi 3 ngày | Ngoại lệ bị gỡ; danh sách đứng yên rồi tự đúng khi giờ vượt mốc cũ |
| 2 | Agent Gateway, Event normalize, ClickHouse, Identity & Access lần lượt dừng lúc khôi phục | Đúng cột "Người dùng thấy gì" ở mục 11 |
| 2 | Chỗ cũ đã có tệp khác (Đ6); thư mục cha đã mất | Lỗi `PATH_OCCUPIED`, tệp kia nguyên vẹn; tạo lại thư mục và Xong |
| 2 | `vector test`: sự kiện cách ly đủ trường và thiếu trường, bản kê, lần chạy bị chặn, cảnh báo có mã mục | Đúng class và trường ở mục 8.2; mỗi bản ghi một sự kiện |
| 2 | Đọc qua Event Search: sự kiện cách ly, bản kê, lần chạy bị chặn; cây tiến trình có một lần chạy bị chặn và một tiến trình sau đó dùng lại PID ấy | Trường mới có trong chi tiết; nút ghi đã bị chặn, không có con, không thành cha |
| 1 | `lab-smoke`: quét, cách ly, khôi phục, quét lại; KT-09 cùng nhóm quét cùng tệp | Tệp còn nguyên trên KT-05, bị cách ly trên KT-09 |
| 1 | `lab-smoke`: chương trình bị chặn chạy 5 lần trong một phút (Đ5) | Hai sự kiện, `attempts` là 1 và 4, không có cảnh báo |
| 1 | `lab-smoke`: khôi phục database về trước khi tạo ngoại lệ; về lúc lệnh khôi phục còn Chờ gửi mà Agent đã làm xong, với `keep` và `cancel` | Danh sách và ngoại lệ đúng như mục 11; ca sau lệnh về Xong và ngoại lệ còn |
| 1 | `lab-console`: mục sai định dạng, chặn ứng dụng, khôi phục từ cảnh báo, gỡ ngoại lệ, Read-only, bàn phím; mở hộp khôi phục khi sự kiện cách ly chưa tới | Đạt; ca cuối không nói tệp đã mất |
| 1 | `lab-upgrade`: nâng từ Đợt 2 đang có lịch quét, Agent bản cũ gửi sự kiện cách ly, lùi rồi nâng lại | Lịch không đổi, không Máy nào đổi trạng thái, danh sách còn nguyên |

## 14. Tài liệu sửa sau khi duyệt

- [04.3](../03-kien-truc-backend.md): mục 9.4 bước 1 và 5 (bản kê chia theo khoảng, bỏ trùng theo vị trí thay cho `event_id`), 9.3 bước 8 (lệnh khôi phục chờ ngoại lệ), 11.3 dòng Policy, Lệnh, Tệp cách ly, 12.2, 18. Dòng Hiện trạng sửa ở ticket 33.
- [06.1](01-giao-tiep-agent-server.md), [06.4](04-luoc-do-su-kien.md): khối Protobuf, `payload_version` 2 của luồng SCAN và cách Agent xử lý `UNSUPPORTED_VERSION` trên luồng đó, bảng ánh xạ ở 06.4 mục 3, việc mở 5 của 06.4. Đổi cùng mã.
- [LLD 9.3](09-03-gui-xuong-agent.md): mục 4.3 (thứ tự khoá), 5.4 (lệnh gửi được, 20 lệnh một lần), 20.2 (bước tự sửa), 21 (trạng thái chung), khối ở 6.3 và 23.2; đánh dấu việc mở 3 và 5.
- [06.23](23-danh-tinh-va-quan-tri.md): mục 1.2 chốt tên hai quyền, mục 3 thêm bốn tuyến, OpenAPI nháp.
- [06.19](19-alert-management.md) mục 10 và khối Event Search ở 06.23: mã mục cách ly của sự kiện mẫu.
- [06.17](17-ioc.md): ba loại sự kiện nay có mã băm (Đ11).
- [LLD 9.9](09-09-tra-cuu-nang-cao.md) mục 9: lần chạy bị chặn trong cây tiến trình, câu SQL thêm `status_id`.
- [Kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md): cột "Ghi ở" của Q1, Q5, Q15, Q20, Q21, Q26, Q28, Q31.
- `GLOSSARY.md`: **Loại trừ quét** thêm "kể cả lúc tệp được mở"; **Chặn ứng dụng** thêm các tệp không bao giờ chặn; **Bản kê cách ly** thêm chia theo khoảng.
- `CODING_STANDARDS.md`: ngoại lệ thứ bảy thêm `21000` vào nhóm lỗi vĩnh viễn của consumer `agent.scan`.
- `scripts/proto-sync.sh`: thêm `agent_quarantine.proto`, bản chép ở LLD này.
- [Spec Phase 4](../../.scratch/phase-4-policy-lenh/spec.md): điểm (c) ở Further Notes đã chốt. Bốn chỗ LLD làm khác chữ của spec và ticket, sửa chữ theo LLD: bản kê sửa theo từng khoảng thay cho thay trọn danh sách, nên thiếu một phần thì chỉ khoảng đó đứng yên (ticket 30); bỏ trùng theo vị trí thay cho `event_id` (ticket 29); chuyển Máy không thể vượt trần nên không có ca từ chối (ticket 27); lệnh khôi phục chờ Agent nhận ngoại lệ trước (ticket 31).

## 15. Thứ tự làm

| Bước | Kết quả | Ticket |
| --- | --- | --- |
| 1 | Migration, kiểm và cộng dồn hai danh sách, trạng thái bốn mục, phần Loại trừ quét ở trang Nhóm, Agent giả lập bỏ qua tệp loại trừ | 27 |
| 2 | Chặn ứng dụng, sự kiện bị chặn, ca một trong ba mục lỗi | 28 |
| 3 | Trường mới của sự kiện cách ly, danh sách ở trang Máy | 29 |
| 4 | Bản kê | 30 |
| 5 | Ngoại lệ tệp, lệnh khôi phục, khôi phục từ trang Máy và từ cảnh báo | 31 |
| 6 | Xem và gỡ ngoại lệ | 32 |
| 7 | Nghiệm thu đợt | 33 |

Bước 1–2 và bước 3–4 không phụ thuộc nhau, làm song song được. Bước 5 cần cả hai.

## 16. Việc còn mở

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Mười một điểm cần duyệt** ở mục 1.2. **Đã chốt** (người dùng, 26/12/2026): duyệt cả | Mục 1.2 | Người dùng | Trước ticket 27 |
| 2 | **Agent thật làm được đúng mục 7 không**: lấy tên thật của tệp, chặn lúc tạo tiến trình, đổi tên không ghi đè, danh sách tệp không bao giờ chặn đã đủ chưa. Agent giả lập chỉ thử được hợp đồng | Mục 3, 7 | Đội Agent | Khi có Agent thật |
| 3 | **Cài lại Agent thì khu cách ly cũ ra sao.** Bản kê của bản cài mới kể những tệp nó thấy. Bộ cài thật giữ hay xoá khu cũ thì chưa biết | Mục 5 | Đội Agent | Khi có bộ cài thật |
| 4 | **Danh sách dài ở nhóm gốc khi có rất nhiều Máy.** Gateway gửi cho mọi phiên cùng lúc, mỗi phiên một bản. Danh sách thường gặp thì không đáng kể. Danh sách 500 đường dẫn dài thì cần đo rồi mới biết có phải gửi theo nhịp không. **Đã chốt** bằng số đo (26/12/2026): không cần gửi theo nhịp. Nhóm gốc có 500 đường dẫn dài, 488 KB cho mỗi Agent, 100 Agent qua hai Gateway: năm lần đổi, lần nào Agent cuối cũng áp xong trong 1,2 giây, và `Ack` của sự kiện lúc đó không chậm hơn lúc không đổi (p95 106 ms so với 168 ms). Nhiều Agent hơn hẳn thì đo lại | Mục 4.2 | Người viết | Ticket 33, `lab-load policy` với 500 mục |
| 5 | **Trần luồng SCAN của một Agent** (Đ12): đã có trong mã. **Đã chốt** (người dùng, 26/12/2026): giữ | Mục 5.4 | Người dùng | Khi xem PR Đợt 3 |

## 17. Kiểm tra bản nháp

**Đã chạy với mã thật (26/12/2026)**, ở [ticket 33](../../.scratch/phase-4-policy-lenh/issues/33-nghiem-thu-dot-3.md): các dòng của mục 13, và danh sách dài ở nhóm gốc đo bằng `lab-load policy` (việc mở 4). Chưa có bài riêng cho dòng "Agent Gateway, Event normalize, ClickHouse, Identity & Access lần lượt dừng lúc khôi phục": các phần dừng được bài khác kiểm từng cái, chưa kiểm đúng lúc đang khôi phục tệp. Phần dưới đây là lần kiểm trước khi viết mã.

**Đã chạy (26/12/2026)**, SQL và Protobuf trích thẳng từ tài liệu này, trên container dùng một lần:

- **Migration**, PostgreSQL 16.16 đã có `00001`–`00025` cùng một lệnh quét và một phiên bản policy: lên, xuống, lên bằng role migration. Câu tạo phiên bản policy của bản cũ vẫn chạy. Bản cũ lưu lịch rồi xoá mọi phiên bản quá hạn: danh sách hiện hành còn nguyên, danh sách của phiên bản đã xoá được dọn. Role runtime không sửa được lịch sử danh sách và mã băm của ngoại lệ. Lệnh khôi phục thứ hai cho cùng tệp, danh sách 501 mục và nội dung sai chuỗi băm đều bị từ chối.
- **Danh sách cách ly** (mục 5): 200 chuỗi tin ngẫu nhiên gồm sự kiện và bản kê chia phần, xáo thứ tự và lặp một phần tư, lần nào cũng ra đúng khu cách ly cuối. Bỏ một nửa số tin trước bản kê cuối cũng ra đúng. Bản kê cũ phát lại không làm mất dấu của bản đang nhận dở. Dấu "đang thiếu" chỉ mất khi có một bản kê đủ phần mà không bỏ mục nào; mất phần, bỏ cả phần hay phát lại phần cũ đều không xoá được nó.
- **Một mã lặp hai lần** trong câu ghi theo lô: PostgreSQL trả `21000`. Vì vậy có bước kiểm tăng dần ở mục 5.3.
- **Trạng thái áp dụng** (mục 4.3): Agent Đợt 2 với hai danh sách trống là Đã áp dụng, có mục thì thành Agent chưa hỗ trợ; một mục lỗi thì cả Máy là Lỗi; Agent còn giữ ngoại lệ mà database không có dòng nào thì là Đang chờ; một mục kẹt 40 phút không bị che bởi mục vừa đổi; nhóm thiếu dòng policy đích hoặc vượt trần thì là Đang chờ.
- **Khôi phục và ngoại lệ** (mục 6): 10 luồng trong 8 giây, hơn 10.000 giao dịch khôi phục, kết thúc lệnh, kết quả tới muộn, gỡ, vòng quét và Agent báo cáo. Không deadlock. Danh sách gửi Agent luôn khớp bảng ngoại lệ, và không lúc nào có lệnh Chờ gửi mà ngoại lệ của nó đã gỡ. Hết việc thì mọi ngoại lệ đúng bảng ở mục 6.3. Lệnh về Xong sau 40 ngày vẫn bật lại được ngoại lệ. Lệnh chỉ gửi được sau khi Agent báo đúng danh sách mới nhất; 45 lệnh được lấy đủ trong ba lượt, mỗi lượt tối đa 20.
- **Cỡ lớn nhất**: 1.000 nhóm cùng một nội dung 498 KiB, ghi policy đích hết 0,1 giây; 1.000 nội dung khác nhau tổng 32 MiB hết 0,8 giây. Tính trạng thái của 10.000 Máy: 20–60 ms. Database nằm trong bộ nhớ, nên trên đĩa thật sẽ lâu hơn.
- **Protobuf** ghép vào bản chép của `proto/`: buf `lint`, `build` và `breaking` đạt.
- **VRL**: nhánh mới của `event-normalize.vrl` và `event-normalize-scan.vrl` viết thử trên bản chép, `vector test` bằng Vector 0.54.0 đạt 17 ca đang có và 4 ca mới cho mục 8.1 và 8.2, gồm lô SCAN `payload_version` 2.
- **Lùi bản**: mã của Đợt 2 chạy trên lược đồ đã có `00026`: 95 bài tích hợp về lệnh, policy, nhóm, Máy và lần quét gần nhất đều đạt.

Lần đó chưa chạy được phần cộng dồn, kiểm đường dẫn, Agent giả lập và trang vì chưa có mã; nay đã có ở trên. Cỡ `PolicyUpdate` dưới 600 KiB là tính tay: 500 × 1.027 byte cộng 1.000 × 34 byte, khoảng 535 KiB. Lớp OCSF 5001 đã đối chiếu với từ điển v1.4.0.

# Phần hai · Tình trạng lớp bảo vệ

Mục 18 tới 29 là phần hai của LLD này, viết cho [ticket 15](../../.scratch/phase-6-cap-nhat-bao-cao/issues/15-lld-bo-nhan-dien-va-lop-bao-ve.md) của Phase 6. **Trạng thái: đã duyệt (tự duyệt, 30/12/2026, sau ba vòng review độc lập), chưa có mã; làm theo mục 28.** Mục 1 tới 17 không đổi.

## 18. Tình trạng lớp bảo vệ: mục tiêu và ranh giới

Hôm nay một Máy "online" chỉ có nghĩa là Agent còn nối. Lớp bảo vệ, tức công cụ quét tệp mới và phần chặn tệp độc, có thể đã bị tắt mà trang vẫn xanh. Xong phần này:

- Trang Máy ghi lớp bảo vệ **Đang bật**, **Bị tắt**, **Lỗi** kèm lý do, hoặc **Chưa biết** khi Agent không báo.
- Tắt hoặc lỗi đủ 15 phút thì SOC có một cảnh báo mức Cao. Cả phòng cùng tắt thì là một cảnh báo chung.
- Lọc được trang Máy theo tình trạng này, và Máy không đạt đọc được nó.

**Phần dễ sai nhất** là phân biệt "kẻ tấn công tắt lớp bảo vệ rồi cắt mạng" với "nhân viên tắt máy về nhà". Trên đường truyền, hai việc đó có thể giống hệt nhau: một tin "bị tắt", rồi im lặng. Coi nhầm việc sau là việc trước thì chiều nào cũng có một cảnh báo chứa cả tổ chức. Phần khó thứ hai là đếm 15 phút khi Agent khởi động lại, `Status` tới thưa, đồng hồ nhảy, hay tin tới muộn.

**Ngoài phần này:** bật lại lớp bảo vệ từ xa; báo khi Agent bị giết lúc lớp bảo vệ còn đang bật, vì khi đó Máy là offline và đã có tiêu chí kết nối; biết một Agent đã bị chiếm đang nói dối.

Phần này nằm ở đây chứ không ở [06.20](20-update-service.md#20-mục-tiêu-và-ranh-giới) vì nó là kết quả bảo vệ tại Máy, thuộc luồng 9.4. Nó chỉ đọc một điều của phần bộ nhận diện: server có bản nào để giao cho Máy này không (mục 20). Vì vậy bước 4 của ticket 20 đợi ticket 16; ba bước kia làm song song được với ticket 16 tới 19.

### 18.1 Quyết định đã chốt

**Đã chốt** (người dùng, 29/12/2026; Q40–Q43 ngày 30/12/2026).

| Q | Nội dung dùng ở đây | Mục |
| --- | --- | --- |
| 9 | Agent gửi thêm một trường tuỳ chọn: đang bật, bị tắt, hoặc lỗi kèm lý do. Agent bản cũ không gửi thì "Chưa biết" | 21, 24 |
| 13 | Ba vai trò cùng xem | 24 |
| 24 | Lớp bảo vệ bị tắt hoặc lỗi là một tiêu chí của Máy không đạt | 24 |
| 28 | Tắt hoặc lỗi quá 15 phút: cảnh báo mức Cao, mỗi Máy một cảnh báo. Quá 20 Máy trong một giờ thì gộp thành một | 20, 22 |
| 40 | Tắt lớp bảo vệ rồi mất kết nối vẫn cảnh báo, khi Máy đã báo đang tắt được khoảng 1 phút | 20, 20.1 |
| 41 | Hơn 20 Máy tắt bảo vệ rải rác trong một giờ: cảnh báo riêng đã gửi thì giữ, thêm một cảnh báo chung | 22.1 |
| 42 | 15 phút tắt bảo vệ được cộng dồn; bật lại liền đủ 5 phút mới tính từ đầu | 20 |
| 43 | Máy mới cài đã nối server mà sau 4 giờ chưa có bộ nhận diện nào thì cảnh báo | 18.3, 20 |

### 18.2 Các điểm duyệt cùng phần này

**Đã chốt** (tự duyệt, 30/12/2026): Đ13, Đ16, Đ18 tới Đ22 theo đề xuất, sau ba vòng review độc lập (mục 29). Đ14, Đ15, Đ17 và con số 4 giờ của Đ19 do người dùng quyết định, ghi ngay tại dòng đó. Không điểm nào làm khác điều người dùng đã chốt.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ13 | Agent chỉ nói trạng thái lúc này. **Server** cộng 15 phút, theo giờ nhận của các `Status` (mục 20) | Để Agent đếm thì kẻ tấn công lùi đồng hồ của Máy là không bao giờ đủ 15 phút |
| Đ14 | **Đã chốt** (người dùng, 30/12/2026, Q40): Máy đã báo tắt được khoảng 1 phút rồi im lặng thì vẫn báo khi đủ 15 phút (mục 20.1) | |
| Đ15 | **Đã chốt** (người dùng, 30/12/2026, Q42): 15 phút là cộng dồn; bật liền đủ 5 phút mới tính lại từ đầu (mục 20) | |
| Đ16 | **Không gộp** với cảnh báo "Can thiệp Agent" đang có; hai cảnh báo dẫn tới nhau qua trang Máy (mục 22.3). Đây là câu trả lời cho điểm (f) của spec | Gộp thì một trong hai tin bị mất: "có người vừa đụng vào Agent" và "đã 15 phút không được bảo vệ" cần hai việc khác nhau |
| Đ17 | **Đã chốt** (người dùng, 30/12/2026, Q41): cảnh báo riêng đã gửi thì giữ nguyên, và cảnh báo chung mở sau đó có đủ mọi Máy (mục 22.1) | |
| Đ18 | "Trong một giờ" của Q28 là một giờ **ngay trước** lúc Máy đó đủ 15 phút. Còn quá 20 Máy thì vào cảnh báo chung, không thì cảnh báo riêng. Một cảnh báo chung chỉ nhận Máy trong **một giờ** kể từ lúc mở; sau đó có quá 20 Máy nữa thì là cảnh báo chung mới. Máy được chép vào cảnh báo chung vẫn đếm theo giờ của chính nó (mục 22.1) | SOC đóng cảnh báo chung là báo động giả, rồi mọi đợt sau trong ngày rơi vào cảnh báo đã đóng đó: không email, không ai biết |
| Đ19 | Thiếu bộ nhận diện mà bản cài **đã từng** báo đang bật: đếm như mọi lỗi khác. Chưa từng bật: đếm riêng, và chỉ khi server có bản để giao cho Máy đó; đủ 4 giờ thì báo. Con số 4 giờ: **Đã chốt** (người dùng, 30/12/2026, Q43; mục 18.3) | Đếm 15 phút như nhau thì lần phát hành đầu tiên đưa cả tổ chức vào một cảnh báo. Không đếm thì Máy tải hỏng mãi không bao giờ có cảnh báo, trái với Q28 |
| Đ20 | Cảnh báo chung đợi 90 giây rồi mới gửi, để bản tin đầu có đủ Máy (mục 22.4) | Email chụp danh sách ở bản tin đầu tiên và không gửi lại: 200 Máy cùng tắt mà email chỉ nêu một Máy |
| Đ21 | "Đã báo đang tắt được khoảng 1 phút" của Q40 là: nói vậy ít nhất 45 giây trong cùng một phiên, hoặc ở ba phiên liền nhau, mà chưa lần nào nói bật. Hai phiên liền nhau rồi lại im lặng 3 phút cũng tính. Chưa được vậy thì gọi là **chưa chắc**, và quãng im lặng sau đó không được tính. Quãng mất kết nối thì đợi phiên sau nói tắt đủ 45 giây mới tính, kể cả khi đã chắc (mục 20) | Không có luật này thì server phải tin rằng Agent nào cũng im lặng đúng cách lúc tắt máy. Một bản Agent làm sai là mỗi chiều một cảnh báo chung chứa gần hết số PC. Tin ngay lời đầu của phiên sau thì một lời cũ còn trong hàng đợi của Agent cũng thành báo động giả |
| Đ22 | Windows đang tắt, đang khởi động lại, sắp ngủ, hoặc Agent đang được dừng: Agent giữ trạng thái trước đó, không báo `OFF` hay `ERROR`. Vừa thức dậy thì như vừa khởi động: để trống tới khi công cụ quét chạy (mục 21.1) | Chỉ còn lưới ở server: trang vẫn đúng, nhưng Máy tắt chậm hơn 45 giây, hoặc Máy tự thức vài lần trong đêm, thì thành báo động giả |

### 18.3 Máy chưa từng có bộ nhận diện, và những lúc không có cảnh báo

**Đã chốt** (người dùng, 30/12/2026, Q43): Máy nối với server đủ **4 giờ** mà vẫn chưa có bộ nhận diện nào thì có cảnh báo.

Bộ nhận diện là danh sách dấu hiệu để công cụ quét nhận ra tệp độc. Chưa có nó thì Agent vẫn chạy mà không bắt được gì. Máy mới cài phải tải trọn bộ về, khoảng 300 MB; lần phát hành đầu tiên thì mọi Máy cùng tải. Áp đúng 15 phút của Q28 vào đây thì Máy nào tải chậm cũng thành cảnh báo mức Cao, nên trường hợp này có mốc riêng. Máy đã từng có bộ nhận diện rồi mất thì vẫn theo 15 phút.

Hệ quả, đã nói với người dùng:

- Máy tải hỏng mãi được báo ngay trong ngày làm việc đầu tiên. Trong 4 giờ đó chỉ thấy ở trang Máy và danh sách Máy không đạt.
- Tổ chức trên khoảng **6.000 Máy** có thể có thêm một cảnh báo chung ở lần phát hành đầu tiên, vì tải chưa xong. Con số này tính ra, chưa đo: 1.000 Máy tải 300 MB là 300 GB, mất khoảng 40 phút trên đường 1 Gbit/giây; 6.000 Máy là 4 giờ. Cộng tối đa 5 phút chờ ngẫu nhiên và 5 phút giữa hai lần hỏi ([06.20 mục 24.3, 24.4](20-update-service.md#243-tải)).

Chỉ đếm lúc Máy đang nối, nên laptop gập cả tuần không bị đếm. Chưa phát hành bộ nhận diện nào, hoặc bản duy nhất đang tạm dừng, thì cũng không đếm.

**Những lúc không có cảnh báo,** dù lớp bảo vệ có lúc không chạy. Đây là cái giá của các câu đã chốt, không cần trả lời.

| Lúc nào | Vì sao | SOC còn thấy gì |
| --- | --- | --- |
| Tắt lớp bảo vệ, rồi trong khoảng một phút (45 tới 105 giây) cắt mạng, tắt máy hay giết Agent | Q40. Một Máy tắt nguồn bình thường gửi tin y như vậy | Trang Máy ghi giờ mất kết nối và "Vài giây cuối Agent báo bị tắt" (mục 24). Agent nhận ra có tiến trình tắt nó thì có cảnh báo [Can thiệp Agent](16-detection-engine-va-luat.md#34-luật-đi-kèm-server), nếu tin đi kịp trước khi mất mạng, không thì khi Máy nối lại |
| Cắt mạng, hoặc giết hẳn Agent, **trước** khi tắt lớp bảo vệ | Không tin nào tới được server | Máy mất kết nối. Nối lại mà vẫn tắt thì đếm từ lúc đó. Đã bật lại rồi mới nối thì chỉ còn cảnh báo Can thiệp Agent, nếu Agent nhận ra |
| Cứ tắt 14 phút rồi bật đủ 5 phút, lặp cả ngày | Q42: bật đủ 5 phút là tính lại từ đầu | Chỉ thấy khi mở trang Máy đúng lúc đang tắt. Bịt được bằng một luật nữa, ví dụ tắt tổng cộng 60 phút trong 24 giờ; chưa có trong thiết kế này |
| Tắt rồi mất kết nối vào lúc không Máy nào khác báo về, ví dụ đêm ở một tổ chức nhỏ, và bật lại trước khi các Máy khác nối được 5 phút | Vòng quét phải đứng yên khi không chắc đường báo về còn thông (mục 20.1) | "Đang bật từ" trên trang Máy là giờ sáng nay |

Cảnh báo Can thiệp Agent dựa vào Agent thật nhận ra được việc đó; phần này chưa kiểm được vì repo chưa có Agent thật (việc mở 6). Luật của nó cũng tạm dừng được.

## 19. Ví dụ xuyên suốt và trạng thái

Ngày 14/01, giờ Việt Nam.

1. 10:05 trên KT-11, có người tắt lớp bảo vệ trong phần cài đặt của Windows. Agent gửi `Status` ngay: `OFF`, `TURNED_OFF`. Trang Máy đổi sang "Bị tắt" trong vài giây. 10:06 tin thứ hai vẫn nói vậy: server coi là chắc.
2. 10:12 người đó gập máy đi họp. Đã cộng được 7 phút.
3. 10:20 KT-11 vẫn im lặng, và tính từ 10:05 đã đủ 15 phút. SOC có một cảnh báo mức Cao.
4. 11:30 mở máy lại, vẫn tắt. Không có cảnh báo thứ hai cho cùng đợt.
5. 11:45 người trực gọi, KT-11 bật lại. 11:50 đợt này kết thúc.
6. 14:00 một bản cập nhật driver làm 30 Máy phòng Kinh doanh cùng `ERROR`, `DRIVER`. 14:15 Máy đầu tiên đủ 15 phút. Lúc đó server thấy 30 Máy đều đã lỗi từ 5 phút trở lên, nên mở luôn **một** cảnh báo chung. 14:17 cảnh báo tới SOC với đủ 30 Máy.
7. 17:30 cả tổ chức tắt máy về. Trên vài Máy, dịch vụ quét dừng trước Agent mấy giây và Agent bản đó vẫn gửi `OFF`. Tin này đứng một mình nên chưa chắc: không cảnh báo nào, và số liệu ghi lúc 03:00 vẫn tính các Máy này là đang bật.

| Trạng thái hiện | Trong database | Khi nào |
| --- | --- | --- |
| Đang bật | `state = 'on'` | `Status` gần nhất nói vậy |
| Bị tắt | `state = 'off'` | Có người tắt |
| Lỗi | `state = 'error'` | Không ai tắt mà không chạy được |
| Chưa biết | Không có dòng | Agent bản cũ, chưa từng báo trường này |
| Chưa biết | `blank = true` | `Status` gần nhất không có trường này: Agent vừa khởi động, hoặc vừa lùi về bản cũ. `state` vẫn nhớ trạng thái đã biết trước đó |
| Chưa biết | Trạng thái bất kỳ | Máy **đang nối** mà quá 3 phút không có `Status` nào (mục 24) |
| Như trước lúc đó | `off` hoặc `error`, chưa chắc | Máy **đã mất kết nối** ngay sau khi vừa nói tắt: thường là tắt nguồn. Từng bật thì hiện "Đang bật", chưa từng thì "Chưa biết" (mục 24) |

`Status` nào cũng mang cả trạng thái, nên tin sau thay tin trước; `Status` cũ hơn hay trùng thì `applyStatus` đã bỏ.

Một `Status` **không** có trường này đổi trang sang "Chưa biết", nhưng không đụng tới trạng thái đã biết, bộ đếm 15 phút và dấu đã cảnh báo. Xoá chúng thì mỗi lần Agent khởi động lại là một lần đếm lại từ đầu: khởi động lại mỗi 14 phút là không bao giờ bị báo, còn khởi động lại mỗi sáng thì sáng nào cũng có cảnh báo mới cho cùng một lần tắt.

| Từ → sang | Ai chuyển | Trong giao dịch nào |
| --- | --- | --- |
| Bất kỳ → Bất kỳ | `Status` mới hơn của Máy đó | Giao dịch của `applyStatus`, đã khoá dòng `agent` |
| Đợt mới mở | `Status` đầu tiên báo tắt hoặc lỗi sau khi đợt trước kết thúc | Như trên |
| Chưa chắc → đã chắc | Nói tắt đủ 45 giây trong một phiên, hoặc ở phiên thứ ba liền nhau | Như trên |
| Đã chắc → chưa chắc | Một `Status` nói đang bật. Số phút đã cộng vẫn còn | Như trên |
| Đợt đã cảnh báo | Cộng đủ 15 phút | Như trên, cùng dòng `agent_protection_alert` |
| Đợt đã cảnh báo | Máy đã chắc là đang tắt, im lặng tới khi đủ 15 phút (Đ14) | Giao dịch của vòng quét ở mục 20.1, khoá cùng dòng `agent` |
| Đợt kết thúc | Bật đủ 5 phút | Giao dịch của `applyStatus` |
| Đợt chưa cảnh báo → bị quên, trang ghi "Chưa biết" | `command restored` sau khi khôi phục database (mục 20) | Giao dịch của lệnh đó, khi dịch vụ còn dừng |

## 20. Cộng dồn 15 phút

Agent gửi `Status` mỗi phút, và gửi ngay khi trạng thái đổi. Server cộng quãng giữa hai `Status` liền nhau cho trạng thái ở **đầu** quãng.

Từ ticket 26, cuối `applyStatus` có thêm một việc không liên quan tới 15 phút: bộ nhận diện hoặc dấu của nó khác lần trước thì chạy câu 4 rồi câu 3 ở [LLD 9.14 mục 3.6](09-14-dashboard-va-so-lieu-theo-ngay.md#36-ghi-mốc), để Máy vừa đi kịp hết bị đếm hạn ngay.

```sql
-- $1 agent_id; $2 trạng thái: on, off, error, hoặc unknown khi Status không có trường này; $3 lý do; $4 lời của Agent;
-- $5 giờ nhận Status; $6 mã phiên đã nhận nó; $7 server có bản nhận diện để giao cho Máy này không (câu thứ hai), chỉ cần hỏi khi lý do là no_content.
-- Dòng agent đã bị giao dịch này khoá, nên hai Status của một Máy không chạy cùng lúc.
WITH heard AS ( -- Phiên đã thật sự nhận lời này. Giờ nhận sớm hơn lúc phiên mở: Status đã giữ chỗ ở phiên trước rồi phiên này mới gửi nốt, nên coi là một phiên riêng.
  SELECT CASE WHEN (SELECT date_trunc('milliseconds', opened_at) FROM agent_session WHERE session_id = $6::uuid) > $5::timestamptz THEN gen_random_uuid() ELSE $6::uuid END AS sid -- Giờ nhận đã cắt về mili giây.
), old AS ( -- Đầu quãng là Status trước, cuối quãng là Status này. Chưa có dòng thì mọi cột của p là NULL.
  SELECT p.*, heard.sid, extract(epoch FROM $5::timestamptz - p.reported_at) * 1000 AS ms, p.session_id = heard.sid AS same,
    p.counted AND NOT p.blank AS bad, -- Đầu quãng nói đang tắt hoặc lỗi.
    $2 IN ('off', 'error') AND ($3 IS DISTINCT FROM 'no_content' OR COALESCE(p.was_on, false)) AS still -- Cuối quãng nói vậy.
  FROM heard LEFT JOIN agent_protection p ON p.agent_id = $1
), gaps AS (
  SELECT *, (CASE
      WHEN ms <= 0 THEN 0 -- Đồng hồ vừa lùi.
      WHEN same THEN LEAST(ms, 180000) -- Máy vẫn nối, chỉ báo thưa. Tối đa 3 phút, để đồng hồ nhảy không thành báo động.
      WHEN bad AND still THEN ms -- Mất kết nối ở giữa, mà cả hai đầu đều nói đang tắt.
      WHEN bad AND NOT sure THEN 0 -- Một lần báo tắt chưa chắc rồi mất kết nối: thường là tắt máy bình thường.
      WHEN ms <= 180000 THEN ms
      ELSE 0 END)::bigint AS gap,
    CASE WHEN same AND bad_from IS NOT NULL AND (still OR $2 = 'unknown') THEN bad_from WHEN still THEN $5::timestamptz END AS from_now,
    COALESCE(bad AND still AND NOT same, false) AS back -- Vừa nối lại mà vẫn nói tắt. Có thể là lời cũ còn nằm trong hàng đợi của Agent.
  FROM old
), facts AS (
  SELECT *, COALESCE(still AND $5::timestamptz - from_now >= interval '45 seconds', false) AS held FROM gaps -- Phiên này nói tắt đủ 45 giây: không phải lời cũ.
), sums AS (
  SELECT *, COALESCE($2 <> 'on' AND (sure OR held OR back AND away_ms > 0), false) AS sure_now, -- Vế cuối: phiên thứ ba liền nhau nói tắt.
    CASE WHEN blank THEN good_ms WHEN state = 'on' THEN good_ms + gap ELSE 0 END AS good, -- Đầu quãng là "chưa biết" thì không cộng cho bên nào.
    bad_ms + CASE WHEN bad AND NOT back THEN gap ELSE 0 END
      + CASE WHEN back OR held AND sure THEN away_ms ELSE 0 END AS bad_sum, -- Phiên sau nữa vẫn nói tắt, hoặc phiên này đã nói đủ 45 giây: quãng tạm giữ là tắt thật.
    missing_ms + CASE WHEN $7 AND same AND NOT blank AND NOT was_on AND reason = 'no_content' AND $3 = 'no_content' THEN gap ELSE 0 END AS missing_sum
  FROM facts
)
INSERT INTO agent_protection AS p (agent_id, state, blank, reason, detail, state_since, was_on, good_ms, bad_ms, missing_ms, bad_from, sure, away_ms, alerted_at, reported_at, session_id)
SELECT $1, CASE WHEN $2 = 'unknown' THEN state ELSE $2 END, $2 = 'unknown', -- Tin trống không xoá trạng thái đã biết.
  CASE WHEN $2 = 'unknown' THEN reason WHEN $2 IN ('off', 'error') THEN COALESCE($3, 'other') END, -- Đang bật mà kèm lý do thì bỏ lý do, không bỏ cả Status.
  CASE WHEN $2 = 'unknown' THEN detail WHEN $2 IN ('off', 'error') THEN left($4, 1000) END,
  CASE WHEN $2 IN ('unknown', state) THEN state_since ELSE $5 END, COALESCE(was_on, false) OR $2 = 'on', COALESCE(good, 0),
  CASE WHEN good >= 300000 THEN 0 ELSE COALESCE(bad_sum, 0) END, CASE WHEN good >= 300000 THEN 0 ELSE COALESCE(missing_sum, 0) END, -- Bật đủ 5 phút: đợt cũ kết thúc.
  from_now, sure_now, CASE WHEN $2 = 'on' OR held THEN 0 WHEN back THEN gap ELSE COALESCE(away_ms, 0) END,
  CASE WHEN good >= 300000 THEN NULL ELSE alerted_at END, $5, sid -- Chỉ đợt đã kết thúc mới được báo lại.
FROM sums WHERE $2 <> 'unknown' OR agent_id IS NOT NULL -- Agent chưa từng báo trường này: không tạo dòng.
ON CONFLICT (agent_id) DO UPDATE SET
  state = EXCLUDED.state, blank = EXCLUDED.blank, reason = EXCLUDED.reason, detail = EXCLUDED.detail, state_since = EXCLUDED.state_since, was_on = EXCLUDED.was_on,
  good_ms = EXCLUDED.good_ms, bad_ms = EXCLUDED.bad_ms, missing_ms = EXCLUDED.missing_ms, bad_from = EXCLUDED.bad_from, sure = EXCLUDED.sure, away_ms = EXCLUDED.away_ms,
  alerted_at = EXCLUDED.alerted_at, reported_at = EXCLUDED.reported_at, session_id = EXCLUDED.session_id
RETURNING alerted_at IS NULL AND (bad_ms >= 900000 OR missing_ms >= 14400000) AS crossed, -- true: phải cảnh báo, kể cả khi Status này đã báo bật lại.
  (SELECT state FROM sums) AS bad_state, (SELECT reason FROM sums) AS bad_reason, -- Trạng thái của quãng làm đủ giờ, để ghi vào cảnh báo.
  CASE WHEN bad_ms >= 900000 THEN bad_ms ELSE missing_ms END AS lasted_ms
```

Câu trả `crossed = true` đúng một lần cho mỗi đợt; khi đó cùng giao dịch chạy tiếp mục 22.1. Không trả dòng nào nghĩa là Agent chưa từng báo trường này.

**Khi nào đã chắc là đang tắt.** Tắt máy bình thường cũng có thể sinh một tin "bị tắt", vì dịch vụ quét dừng trước Agent vài giây. Nên server chỉ coi là chắc khi có một trong hai điều, và từ lúc đó chưa tin nào nói đang bật:

- Trong cùng một phiên, hai tin nói tắt cách nhau ít nhất **45 giây**. Hai tin liền nhau của một Máy đang chạy cách nhau một phút; 45 giây chừa chỗ cho tin tới sớm hơn vài giây. Tin gửi ngay lúc đổi có thể rơi vào giữa hai nhịp, nên thực tế mất 45 tới 105 giây: đúng "khoảng 1 phút" của Q40.
- Ở **ba phiên liền nhau** Máy nối vào là nói tắt, dù mỗi phiên chỉ vài giây. Mới hai phiên mà Máy lại im lặng 3 phút thì vòng quét ở mục 20.1 cũng tính. Không có luật này thì cứ nối chốc lát rồi cắt là không bao giờ bị báo.

Đo bằng thời gian chứ không đếm "hai `Status`": lúc tắt máy Agent có thể gửi `OFF` rồi `ERROR` cách nhau 10 giây, là hai tin mà vẫn chỉ là một lần tắt máy.

**Mỗi quãng được cộng bao nhiêu:**

| Quãng giữa hai `Status` | Cộng |
| --- | --- |
| Cùng một phiên | Đủ quãng đó, tối đa 3 phút. Phiên không đứt nghĩa là Máy vẫn nối, chỉ báo thưa |
| Khác phiên, hai đầu đều nói tắt | **Tạm giữ** ở `away_ms`, dài bao nhiêu cũng vậy, tới khi biết lời đầu của phiên này là thật (đoạn dưới) |
| Khác phiên, đầu quãng nói tắt nhưng chưa chắc, cuối quãng không nói tắt | 0. Gần như chắc là vừa tắt máy và bật lại |
| Khác phiên, các trường hợp còn lại | Đủ quãng đó nếu tới 3 phút, dài hơn thì 0; mục 20.1 lo phần im lặng |
| Âm | 0. Đồng hồ vừa lùi |

**Vì sao chưa tin lời đầu của phiên mới.** Agent giữ `Status` chưa được Ack rồi gửi lại ở phiên sau, y nguyên nội dung. Ví dụ KT-11 nói tắt hai lần rồi đứt mạng khi tin thứ ba chưa được Ack; người trực bật lại; 30 phút sau có mạng, tin cũ "bị tắt" tới trước, vài giây sau mới có tin "đang bật". Cộng ngay 30 phút là báo nhầm, và cả phòng mất mạng vì bảo trì thì thành một cảnh báo chung. Vì vậy quãng tạm giữ chỉ được quyết khi có thêm bằng chứng:

| Sau đó | Quãng tạm giữ |
| --- | --- |
| Một tin nói đang bật | Bỏ |
| Phiên này nói tắt đủ 45 giây, trước khi đứt đã chắc | Cộng đủ: mất mạng rồi nối lại mà vẫn tắt thì ở giữa cũng tắt |
| Phiên này nói tắt đủ 45 giây, trước khi đứt chưa chắc | Bỏ: từ lúc này đã đếm trực tiếp được |
| Lại đứt, và phiên kế tiếp vẫn nói tắt | Cộng đủ, rồi tạm giữ quãng mới |
| Im lặng 3 phút | Vòng quét ở mục 20.1 tính cả quãng này |

Cái giá: Máy tắt suốt mà mất mạng rồi nối lại thì cảnh báo tới muộn hơn 45 tới 105 giây.

Phiên lấy từ `AgentStatus.session`, là phiên Gateway đang giữ **lúc ghi bus**. Còn giờ nhận là lúc giữ chỗ lần đầu ([06.1](01-giao-tiep-agent-server.md)). Đứt mạng đúng giữa hai việc đó thì tin của tối qua mang mã phiên sáng nay. Câu trên nhận ra vì giờ nhận sớm hơn lúc phiên đó mở, và coi nó là một phiên riêng. Hai giờ này cùng do PostgreSQL cấp nên so được với nhau.

**Máy chưa từng có bộ nhận diện** (Đ19) đếm riêng ở `missing_ms`: chỉ cộng quãng trong cùng một phiên, khi server có bản để giao, và báo khi đủ 4 giờ. Tham số `$7` lấy bằng câu dưới, dùng nguyên phép nối ở [06.20 mục 23.2](20-update-service.md#232-máy-này-phải-dùng-bản-nào):

```sql
-- $1 agent_id. Chỉ chạy khi Status báo no_content: server đang có bản nhận diện để giao cho Máy này không.
SELECT c.version IS NOT NULL FROM agent a -- Không xét nội dung có rỗng không: không có bản nào để giao thì nội dung vẫn mang các lệnh rút.
/* 06.20 mục 23.2 */
WHERE a.agent_id = $1
```

| Tình huống | Kết quả |
| --- | --- |
| Agent khởi động lại, `Status` đầu chưa có trường này | Quãng trước đó vẫn được cộng cho trạng thái tắt nếu đã chắc; quãng "Chưa biết" không cộng cho bên nào. Bộ đếm và dấu đã cảnh báo còn nguyên |
| Máy tắt nguồn, ngủ, mất mạng khi đã chắc là đang tắt | Mục 20.1 báo khi đủ 15 phút. Vòng quét đang bị giữ mà Máy nối lại vẫn tắt thì báo sau lúc nối 45 tới 105 giây. Nối lại đã bật thì quãng đó không cộng |
| Tin "bị tắt" cũ còn trong hàng đợi, nối lại mới gửi được, mà lớp bảo vệ đã bật lại | Không báo: tin "đang bật" tới ngay sau nó, quãng tạm giữ bị bỏ |
| Lời "bị tắt" lúc tắt máy tối qua đã giữ chỗ, sáng nay mới lên bus; rồi một tin báo lỗi và mất kết nối | Vẫn chưa chắc, không báo. Coi hai tin là cùng một phiên thì chúng cách nhau 14 giờ, và một tin lẻ thành "đã chắc" |
| Tối tắt máy có gửi `OFF`, sáng tin đầu để trống rồi bật | Không cộng gì |
| Như trên, nhưng tin đầu buổi sáng là `ERROR` vì công cụ quét chưa chạy kịp, vài giây hay một phút sau mới bật | Không báo, dù Agent đã làm sai mục 21.1 hai lần |
| `bad_ms` không tự hết hạn | Hôm nay 10 phút, mai thêm 5 phút là đủ, miễn ở giữa không bật đủ 5 phút |
| Phiên vẫn sống mà `Status` cách nhau 181 giây | Vẫn cảnh báo ở phút 15. Mỗi 10 phút một `Status` thì bộ đếm cần 50 phút; có vòng quét ở mục 20.1 thì báo ở phút 29 |
| Cứ 14 phút nối 10 giây rồi mất, lần nào cũng nói tắt | Báo ở phút 17: hai phiên liền nhau nói tắt, rồi im lặng 3 phút. Cứ 2 phút 50 giây nối một lần thì vòng quét không kịp thấy 3 phút im lặng, bộ đếm báo ở phút 19 |
| Bật rồi tắt liên tục | Chỉ quãng tắt được cộng; đã báo rồi thì không báo nữa tới khi bật đủ 5 phút |
| `Status` làm đủ 15 phút lại nói "đã bật" | Vẫn cảnh báo, vì Máy đã thật sự hở 15 phút. Cảnh báo ghi trạng thái và lý do của lúc tắt |
| Đang bật mà Agent vẫn gửi lý do; tắt mà không gửi lý do | Bỏ lý do; ghi `other`. Không bao giờ bỏ cả `Status`, vì trong đó còn tên Máy và số đo hàng đợi |
| Agent Management, Gateway hay Redpanda dừng 10 phút | Agent giữ `Status` rồi gửi lại. Phiên không đứt thì quãng đó cộng nhiều nhất 3 phút. Phiên đứt mà phiên sau vẫn nói tắt đủ 45 giây thì cộng đủ, và đúng là Máy đã tắt suốt lúc đó |
| Đọc bù một giờ tin tồn trong Redpanda | Cộng đúng, vì tính theo giờ nhận chứ không theo giờ đọc |
| Đồng hồ PostgreSQL lùi, hoặc nhảy tới trong lúc phiên còn sống | Lùi thì không cộng. Nhảy tới thì quãng đó cộng 3 phút thay vì 1, nên cảnh báo sớm nhiều nhất 2 phút cho mỗi lần nhảy |
| Đồng hồ PostgreSQL lùi quá lúc phiên đang nối được mở | Mỗi `Status` bị coi là một phiên riêng, vì giờ nhận đều sớm hơn lúc mở. Máy đang tắt vẫn được báo, ở phút 16; Máy đang bật không bị gì |
| Đồng hồ PostgreSQL nhảy tới đúng lúc Máy đang tắt đổi phiên | Báo sau lúc nối 45 tới 105 giây, sớm nhiều nhất 15 phút, và số phút ghi trong cảnh báo sai. Chỉ xảy ra với Máy đang tắt thật ở cả hai đầu; Máy đang bật hay vừa tắt nguồn thì không |
| Khôi phục database về bản sao cũ | Đợt chưa cảnh báo trong bản sao bị quên (câu dưới). Máy nối lại mà vẫn tắt thì đếm từ đầu và báo sau 15 phút, kể cả khi đợt đó đã báo sau lúc sao lưu. Cảnh báo riêng vào lại đúng cảnh báo cũ nếu còn trong ngày gộp; cảnh báo chung thì là một cảnh báo mới, vì `burst_id` của đợt trước đã mất |
| Máy cài lại Agent | Bản cài mới có dòng mới, đếm từ đầu |

Không đọc ngược lịch sử `Status`: server chỉ giữ bản gần nhất, nên bộ đếm phải nằm sẵn trong dòng.

**Sau khi khôi phục database**, `command restored` ([06.20 mục 27.3](20-update-service.md#273-khôi-phục-database)) chạy thêm câu này trong cùng giao dịch, bằng role runtime:

```sql
-- command restored chạy thêm câu này khi dịch vụ còn dừng. Đợt đang dở trong bản sao đã kết thúc từ lâu: hoặc đã cảnh báo rồi, hoặc Máy đã bật lại.
-- Quên bộ đếm và ghi "Chưa biết"; Máy nối lại mà vẫn tắt thì đếm từ đầu.
UPDATE agent_protection SET blank = true, sure = false, bad_from = NULL, away_ms = 0, bad_ms = 0, missing_ms = 0
WHERE state IN ('off', 'error') AND alerted_at IS NULL
```

Bản sao chụp lúc 02:00 còn ghi một Máy đang tắt được 10 phút. Khôi phục lúc 09:00 thì đợt đó đã xong từ lâu, nhưng vòng quét chỉ thấy Máy im lặng bảy giờ và báo ngay một việc không còn thật. Câu này không đụng Máy đang bật và đợt đã có dấu cảnh báo.

### 20.1 Máy im lặng khi đang tắt

Phần này làm theo Q40 (Đ14).

Một vòng quét mỗi phút tìm Máy có **trạng thái đã biết gần nhất** là tắt hoặc lỗi, đã chắc, chưa cảnh báo, im lặng từ 3 phút, và thời gian đã cộng thêm thời gian im lặng đủ 15 phút. Mỗi Máy một giao dịch, tối đa 1.000 Máy mỗi lượt.

```sql
-- $1 giờ PostgreSQL. Một Máy đã chắc là đang tắt hoặc lỗi, rồi im lặng cho tới khi đủ 15 phút. Còn dòng thì làm tiếp mục 22.1 với $2 = giờ này, $5 = NULL.
SELECT p.agent_id, p.state, p.reason FROM agent a JOIN agent_protection p USING (agent_id)
WHERE p.counted AND (p.sure OR p.away_ms > 0) -- Chưa chắc thì bỏ qua: Máy tắt nguồn bình thường cũng có thể gửi một tin "bị tắt" lúc dừng.
  AND p.alerted_at IS NULL AND p.state IN ('off', 'error') AND a.lifecycle IN ('active', 'lost')
  AND p.reported_at <= $1::timestamptz - interval '3 minutes' AND p.bad_ms + p.away_ms + extract(epoch FROM $1::timestamptz - p.reported_at) * 1000 >= 900000
ORDER BY p.reported_at LIMIT 1
FOR NO KEY UPDATE OF a, p SKIP LOCKED -- Đang có Status của Máy này: bỏ qua, lượt sau xét lại. Khoá cả p để đọc đúng bản mới nhất của nó.
```

- **Máy vừa tắt nguồn bình thường không bị quét.** Agent làm đúng mục 21.1 thì không gửi "bị tắt" lúc dừng. Agent làm sai thì tin đó đứng một mình, nên chưa chắc. Server không phải tin riêng một lớp nào.
- Tin cuối không có trường này thì vẫn xét theo trạng thái trước nó: tắt 10 phút, khởi động lại, gửi một tin trống rồi mất mạng hẳn thì vẫn báo.
- Bản cài tìm thấy đi tiếp vào mục 22.1, cùng cách gộp, với `$5` là NULL: Máy đang im lặng nên không ai biết nó đã tắt thật bao lâu, và cảnh báo không nêu số phút (mục 22.2). Cả phòng cùng tắt rồi cùng mất điện thì vẫn là một cảnh báo chung.
- Máy nối lại mà vẫn tắt thì không báo nữa, vì đợt đã có dấu.
- Máy **đang nối** mà Agent ngừng gửi `Status` cũng rơi vào đây: im lặng tính theo `Status`, không theo kết nối.
- **Chỉ quét khi đường báo về đã thông liền 5 phút.** Agent Management hay Redpanda vừa dừng 20 phút thì mọi Máy đều im lặng mà không Máy nào có lỗi. Vòng quét nhớ trong bộ nhớ đường đã thông từ lúc nào, và đặt lại mốc đó khi: tiến trình vừa chạy; hai lượt cách nhau quá 2 phút; đồng hồ lùi; hoặc không Máy nào của tổ chức có `Status` trong 3 phút gần nhất. Mỗi tiến trình tự nhớ; hai tiến trình cùng quét thì `SKIP LOCKED` tách chúng ra.
- Ban đêm cả tổ chức tắt máy thì đường không thông, nên cảnh báo dời tới sáng, 5 phút sau khi có Máy đầu tiên báo về. Lab chỉ có một Máy thì cần Máy thứ hai để thử mục này.

## 21. Hợp đồng

### 21.1 Với Agent: `uplink.proto`

Thêm vào [khối của 06.1](01-giao-tiep-agent-server.md). Số `StatusV1.content = 4` thuộc [06.20 mục 25.1](20-update-service.md#251-với-agent-uplinkproto).

```proto
// Thêm vào message StatusV1:
  // Lớp bảo vệ của Máy lúc lập Status. Vắng: Agent bản cũ, hoặc vừa khởi động nên chưa biết; server hiện "Chưa biết" nhưng vẫn nhớ trạng thái và bộ đếm trước đó.
  ProtectionStatus protection = 3;

// Các khai báo mới:

// Lớp bảo vệ: công cụ quét khi có tệp mới, và phần chặn tệp độc.
enum ProtectionState {
  PROTECTION_STATE_UNSPECIFIED = 0; // Không hợp lệ: server coi như không khai.
  PROTECTION_STATE_ON = 1; // Đang chạy.
  PROTECTION_STATE_OFF = 2; // Có người tắt.
  PROTECTION_STATE_ERROR = 3; // Không ai tắt mà không chạy được.
}

// Vì sao lớp bảo vệ không chạy.
enum ProtectionReason {
  PROTECTION_REASON_UNSPECIFIED = 0; // Đang chạy, hoặc không rõ.
  PROTECTION_REASON_TURNED_OFF = 1; // Tắt trong phần cài đặt của Agent hoặc của Windows.
  PROTECTION_REASON_SERVICE_STOPPED = 2; // Dịch vụ quét bị dừng.
  PROTECTION_REASON_ENGINE = 3; // Công cụ quét báo lỗi.
  PROTECTION_REASON_NO_CONTENT = 4; // Chưa có bộ nhận diện nào dùng được.
  PROTECTION_REASON_DRIVER = 5; // Driver không nạp được hoặc bị gỡ.
}

// Đi kèm mỗi Status, và Agent gửi ngay một Status khi trạng thái đổi. Lúc Windows đang tắt hay sắp ngủ, hoặc Agent đang dừng, thì giữ trạng thái trước đó, nhiều nhất 5 phút.
message ProtectionStatus {
  ProtectionState state = 1; // Đang bật, bị tắt hay lỗi.
  ProtectionReason reason = 2; // Chỉ có khi không bật; đang bật mà vẫn gửi thì server bỏ qua.
  bytes detail = 3; // Lời giải thích UTF-8, tối đa 1.000 ký tự; server làm sạch và cắt.
}
```

Agent phải làm:

- Gửi `Status` **mỗi phút** kể cả khi không có gì đổi. Hôm nay chỉ `agent-sim` tự làm vậy, chưa tài liệu nào đòi. Quá 3 phút không gửi thì trang ghi "Chưa biết" (mục 24).
- **Không để `Status` xếp sau telemetry.** Nối lại với một hàng đợi đầy thì gửi `Status` trước, rồi cứ mỗi phút chen một `Status` vào giữa các lô sự kiện. Mỗi luồng có dãy số và mốc riêng nên giao thức đã cho phép. Hôm nay `agent-sim` gửi hết sự kiện rồi mới gửi `Status` (`internal/agentsim/reconnect.go`), nên Máy gửi bù một giờ là một giờ "Chưa biết"; ticket 20 sửa chỗ này.
- **Đang bật** là cả hai phần cùng chạy: quét tệp vừa được tạo hay mở, và chặn được tệp độc. Một phần không chạy là `OFF` hoặc `ERROR`.
- Phân biệt được thì nói rõ: có người tắt là `OFF`; tự hỏng là `ERROR`. Không chắc thì `ERROR`, `PROTECTION_REASON_UNSPECIFIED` và để lời giải thích ở `detail`. Server ghi lý do này là `other`.
- Chưa có bộ nhận diện nào dùng được là `ERROR`, `NO_CONTENT` ([06.20 mục 24.4](20-update-service.md#244-xin-phép-thay-và-tự-về-bản-cũ)).
- Lúc mới khởi động mà công cụ quét chưa kịp chạy thì để trống trường này, tối đa 1 phút.
- **Lúc dừng thì giữ trạng thái trước đó (Đ22).** Windows đang tắt hay khởi động lại, hoặc Agent được yêu cầu dừng để nâng cấp hay gỡ, thì các phần của Agent dừng lần lượt: có vài giây công cụ quét đã dừng mà Agent vẫn gửi được. `Status` trong quãng đó mang trạng thái ngay trước khi bắt đầu dừng. Quãng này bắt đầu từ lúc Agent ghi dấu dừng sạch vào sổ của nó ([06.20 mục 24.4](20-update-service.md#244-xin-phép-thay-và-tự-về-bản-cũ)), và dài nhiều nhất 5 phút. Quá 5 phút mà Agent còn chạy, ví dụ có người bấm huỷ tắt máy, thì báo đúng trạng thái lúc đó.
- **Ngủ xử như dừng, thức dậy xử như khởi động (Đ22).** Windows báo sắp ngủ thì giữ trạng thái trước đó như trên. Vừa thức dậy thì để trống trường này tới khi công cụ quét chạy, tối đa 1 phút. Windows có thể tự thức vài lần mỗi đêm, mỗi lần vài chục giây; lần nào cũng báo lỗi vì công cụ quét chưa kịp chạy thì server thấy cả đêm Máy không được bảo vệ.
- **Mỗi lúc nhiều nhất một `Status` chưa được Ack.** Đang mất kết nối thì không lập `Status` mới. Nối lại thì gửi nốt cái cũ, rồi lập **ngay** một cái mới theo trạng thái lúc đó. Server không dựa vào luật này để tránh báo nhầm (mục 20), nhưng thiếu nó thì trang hiện lời cũ lâu hơn vài giây.
- Trạng thái đổi thì gửi `Status` ngay, nhưng không dày hơn 10 giây một lần.

`agent-sim` thêm lệnh đặt trạng thái và lý do khi đang chạy, một cờ để không gửi trường này như Agent bản cũ, một cờ đổi nhịp `Status`, một cờ gửi `OFF` lúc dừng như một Agent làm sai Đ22, và lệnh ngủ rồi thức dậy, làm đúng hoặc làm sai.

### 21.2 Nội bộ Agent Management

Thêm vào `agent_administration.proto`:

```proto
// Các khai báo mới:

// Lớp bảo vệ của một Máy.
message MachineProtection {
  string state = 1; // Lúc này: on, off, error, hoặc unknown khi Agent không báo. Máy đã mất kết nối thì là trạng thái cuối đã chắc: vừa nói tắt vài giây rồi mất kết nối vẫn là on.
  string reason = 2; // Của last_state: turned_off, service_stopped, engine, no_content, driver hoặc other; rỗng khi last_state là on.
  string detail = 3; // Lời của Agent, đã làm sạch.
  google.protobuf.Timestamp since = 4; // Giờ nhận Status đầu tiên mang last_state; Agent khởi động lại không làm nó tính lại. Vắng khi Agent chưa từng báo.
  google.protobuf.Timestamp reported_at = 5; // Giờ nhận Status gần nhất, để trang nói Agent ngừng báo từ lúc nào.
  string last_state = 6; // Lần cuối Agent có báo thì nói gì: on, off hoặc error; rỗng khi chưa từng báo. Khác state khi không còn tin được lời đó: đã ngừng báo, hoặc là lời vài giây trước khi tắt máy.
}

// Thêm vào message Machine:
  MachineProtection protection = 14; // Vắng khi Máy chỉ còn lịch sử.

// Thêm vào message ListMachinesRequest:
  string protection_state = 12; // on, off, error, unknown, hoặc not_on (tắt hoặc lỗi); rỗng là không lọc.
```

### 21.3 REST, và bản cũ gặp bản mới

`GET /machines` và `GET /machines/{id}` thêm `protection`; `GET /machines` thêm bộ lọc `protection_state`, giá trị lạ thì 400. Không có tuyến mới.

| Tình huống | Kết quả |
| --- | --- |
| Agent cũ, server mới | Trường vắng: "Chưa biết", không cảnh báo, không tạo dòng |
| Agent mới lùi về bản không biết trường này | "Chưa biết". Bộ đếm đứng yên; lên lại bản mới thì đếm tiếp. Đang tắt (đã chắc) mà lùi, rồi mất kết nối hẳn thì có một cảnh báo khi đủ 15 phút: server chỉ còn biết lần báo cuối là đang tắt |
| Agent mới, Gateway hoặc Agent Management cũ | Gateway giữ nguyên trường lạ khi chép `Status` lên topic. Agent Management cũ bỏ qua, phần còn lại của `Status` vẫn được áp |
| Gateway chưa nhận luồng `STATUS` | Agent bỏ `Status` mà phiên vẫn sống. Trang ghi "Chưa biết" sau 3 phút |
| Trạng thái hoặc lý do mà server chưa biết, từ Agent mới hơn | Trạng thái lạ thì coi như không gửi: "Chưa biết", bộ đếm đứng yên. Lý do lạ thì ghi `other`. Cả hai tăng số đo |
| Agent Management lùi rồi nâng lại | Lúc lùi, dòng đứng yên ở trạng thái cũ và bản cũ không hiện nó. Nâng lại thì `Status` kế tiếp ghi đè. Quãng ở giữa cộng nhiều nhất 3 phút; riêng Máy đã đổi phiên mà phiên sau vẫn nói tắt đủ 45 giây thì cộng đủ |

Trước khi chạy câu ở mục 20, mã đổi trạng thái và lý do sang đúng các giá trị ở mục 23, làm sạch `detail` (bỏ byte không phải UTF-8 và ký tự điều khiển, gồm cả NUL), rồi cắt còn 1.000 ký tự. Phần này không được làm hỏng giao dịch: PostgreSQL từ chối một giá trị là mất cả `Status` đó.

## 22. Cảnh báo

### 22.1 Riêng hay chung

Đúng một câu hỏi của Q28: tính cả Máy này, trong một giờ vừa qua có quá 20 Máy không. Cách xử lý các Máy đã có cảnh báo riêng theo Q41 (Đ17).

```sql
-- $1 agent_id của Máy phải cảnh báo; $2 giờ nhận của Status đó, không phải giờ hiện tại: lúc đọc bù thì hai giờ cách xa nhau;
-- $3 trạng thái, $4 lý do, $5 số mili giây lấy từ câu trên, NULL khi Máy im lặng (mục 20.1). Trước câu này, cùng giao dịch:
--   SELECT pg_advisory_xact_lock(hashtextextended('agent_protection_burst', 0)) -- Mỗi lúc một Máy được xét gộp.
-- Trả đợt mà Máy này vào; NULL là cảnh báo riêng.
WITH me AS (
  SELECT agent_id, machine_id, group_id, hostname FROM agent WHERE agent_id = $1
), recent AS ( -- Đã có cảnh báo trong một giờ qua. Xa hơn 10 phút ở tương lai là của lúc đồng hồ chạy nhanh.
  SELECT machine_id FROM agent_protection_alert WHERE occurred_at > $2::timestamptz - interval '1 hour' AND occurred_at <= $2::timestamptz + interval '10 minutes'
  LIMIT 300 -- Chỉ cần biết có quá 20 Máy không. Một Máy có vài dòng mỗi giờ là cùng, nên 300 dòng luôn đủ thấy 21 Máy.
), near AS ( -- Chưa cảnh báo nhưng còn không quá 10 phút nữa là tới lượt. Tính trước để 21 Máy tắt cùng lúc ra đúng một cảnh báo.
  SELECT a.machine_id FROM agent_protection p JOIN agent a USING (agent_id)
  WHERE p.alerted_at IS NULL AND p.state IN ('off', 'error') AND a.lifecycle IN ('active', 'lost') AND (
    p.counted AND (p.sure OR p.away_ms > 0 AND p.reported_at <= $2::timestamptz - interval '3 minutes') -- Cùng điều kiện với vòng quét, không thì Máy tắt nguồn tối qua bị đếm vào sáng nay.
      AND (NOT p.blank OR p.reported_at <= $2::timestamptz - interval '3 minutes') -- Đang nối mà không báo trường này thì chưa ai biết nó còn tắt không.
      AND p.bad_ms + p.away_ms + extract(epoch FROM $2::timestamptz - p.reported_at) * 1000 >= 300000
    OR p.missing_ms >= 13800000 AND p.reported_at > $2::timestamptz - interval '3 minutes') -- Thiếu bộ nhận diện từ lúc cài: chỉ đếm lúc còn nối.
  LIMIT 21
), crowd AS ( -- Quá 20 Máy trong một giờ (Q28). Đếm theo Máy: cài lại Agent vẫn là một Máy.
  SELECT count(*) > 20 AS yes FROM (SELECT machine_id FROM recent UNION SELECT machine_id FROM near UNION SELECT machine_id FROM me) m
), joined AS ( -- Đợt đang nhận Máy: mở chưa quá một giờ. Không đủ đông thì không vào, dù đợt vừa mới có.
  SELECT b.burst_id FROM agent_protection_burst b CROSS JOIN crowd
  WHERE crowd.yes AND b.started_at > $2::timestamptz - interval '1 hour' AND b.started_at <= $2::timestamptz + interval '10 minutes'
  ORDER BY b.started_at DESC LIMIT 1
), made AS (
  INSERT INTO agent_protection_burst (started_at) SELECT $2 FROM crowd WHERE yes AND NOT EXISTS (SELECT 1 FROM joined) RETURNING burst_id
), target AS (
  SELECT burst_id FROM joined UNION ALL SELECT burst_id FROM made
), earlier AS ( -- Máy đã có cảnh báo riêng trong giờ qua cũng vào danh sách của cảnh báo chung (Q41).
  INSERT INTO agent_protection_alert (agent_id, machine_id, group_id, hostname, state, reason, bad_ms, burst_id, occurred_at)
  SELECT DISTINCT ON (r.machine_id) r.agent_id, r.machine_id, r.group_id, r.hostname, r.state, r.reason, r.bad_ms, target.burst_id, r.occurred_at -- Giữ giờ của Máy đó. Ghi giờ này thì nó bị đếm thêm một giờ nữa, và kéo Máy lẻ sau đó vào đợt.
  FROM agent_protection_alert r CROSS JOIN target
  WHERE r.burst_id IS NULL AND r.occurred_at > $2::timestamptz - interval '1 hour' AND r.occurred_at <= $2::timestamptz + interval '10 minutes'
    AND r.machine_id <> (SELECT machine_id FROM me)
    AND NOT EXISTS (SELECT 1 FROM agent_protection_alert x WHERE x.burst_id = target.burst_id AND x.machine_id = r.machine_id)
  ORDER BY r.machine_id, r.occurred_at DESC
), marked AS (
  UPDATE agent_protection SET alerted_at = $2 WHERE agent_id = $1
)
INSERT INTO agent_protection_alert (agent_id, machine_id, group_id, hostname, state, reason, bad_ms, burst_id, occurred_at, batch_id)
SELECT me.agent_id, me.machine_id, me.group_id, me.hostname, $3::text, $4::text, $5::bigint, target.burst_id, $2, -- Ép kiểu: PostgreSQL không suy kiểu tham số từ cột đích của INSERT.
       CASE WHEN target.burst_id IS NULL THEN gen_random_uuid() END -- Cảnh báo riêng: tự nó là một lô, gửi ngay.
FROM me LEFT JOIN target ON true
RETURNING burst_id
```

- **21 Máy tắt cùng lúc:** Máy đầu tiên đủ 15 phút đã thấy 20 Máy kia tắt từ 5 phút trở lên, nên mở đợt chung ngay. Không cảnh báo riêng nào. 20 Máy kia phải **đã chắc** là đang tắt, cùng điều kiện với mục 20.1: thiếu nó thì mọi Máy tắt nguồn tối qua đều bị đếm vào sáng nay. Máy mới nối lại và còn chưa chắc thì cũng chưa đếm. Chúng có thể đã mất kết nối từ lâu, nên không đòi tin mới.
- **21 Máy rải trong một giờ:** các Máy đầu có cảnh báo riêng, vì lúc đó chưa ai biết sẽ có thêm. Khi tổng số Máy quá 20 thì mở cảnh báo chung và chép các Máy trước vào. Thử với 21 Máy cách nhau 2,5 phút: 16 cảnh báo riêng, rồi một cảnh báo chung có đủ 21 Máy.
- **Dòng chép giữ giờ của chính Máy đó.** Ghi giờ mở đợt thì Máy ấy bị đếm lâu hơn một giờ. Thử thêm Máy thứ 22, đủ giờ sau Máy cuối 40 phút: trong một giờ đó chỉ có 10 Máy, nên nó có cảnh báo riêng. Ghi giờ mở đợt thì nó bị hút vào cảnh báo cũ, và không ai được báo riêng về nó.
- **Đợt đã nguội không hút Máy lẻ.** 21 Máy cùng tắt, rồi cứ 50 phút lại có thêm một Máy: Máy ở phút 50 vào cảnh báo chung, vì trong một giờ đó có 22 Máy. 35 Máy sau đều có cảnh báo riêng.
- **Một đợt chỉ nhận Máy trong một giờ kể từ lúc mở** (Đ18). Sau đó mà một giờ vừa qua vẫn quá 20 Máy thì mở đợt mới. Sự cố lan suốt buổi là mỗi giờ một cảnh báo chung, mỗi cảnh báo có email riêng. Thử với 150 Máy cách nhau 2 phút: 15 cảnh báo riêng và 5 cảnh báo chung; không Máy nào sót, không Máy nào nằm ở hai đợt.
- Đúng 20 Máy thì vẫn là 20 cảnh báo riêng: Q28 nói **quá** 20. Đếm theo Máy, nên cài lại Agent không làm một Máy thành hai.
- Máy đã cảnh báo từ hôm trước mà vẫn tắt không được đếm: nó không phải sự cố của giờ này.
- Khoá tư vấn chỉ giữ tới hết giao dịch, sau khi đã khoá dòng `agent`. Câu này không chờ dòng `agent` nào khác, nên không khoá chéo được.

### 22.2 Nội dung

| Loại | Tên | Mức, điểm | Gộp theo |
| --- | --- | --- | --- |
| `agent.protection_off` | Lớp bảo vệ bị tắt hoặc lỗi quá 15 phút | Cao, 70 | Máy (`edr.machine_id`), trong ngày |
| `agent.protection_off_many` | Nhiều Máy cùng mất lớp bảo vệ | Cao, 70 | Đợt (`edr.protection_burst`) |

Mô tả gồm một câu dữ kiện của lần này, rồi việc cần làm:

| Loại | Câu dữ kiện | Việc cần làm |
| --- | --- | --- |
| Riêng | "Bị tắt: tắt trong phần cài đặt. Đã 15 phút không được bảo vệ." | "Mở trang Máy để xem lúc này ra sao. Có cảnh báo Can thiệp Agent của cùng Máy thì xem nó trước." |
| Riêng, lý do là chưa có bộ nhận diện (cả mốc 4 giờ lẫn mốc 15 phút) | "Lỗi: chưa có bộ nhận diện nào dùng được. Đã 4 giờ không được bảo vệ." | "Mở trang Máy, xem phần Bộ nhận diện để biết Máy có tải được không." |
| Riêng, Máy im lặng (mục 20.1) | "Bị tắt: tắt trong phần cài đặt. Agent báo vậy rồi mất liên lạc." | Như trên, thêm "Hỏi người đang giữ Máy." |
| Chung | "Bản tin đầu có 30 Máy: 28 lỗi vì driver không nạp được, 2 bị tắt trong phần cài đặt." | "Nhiều Máy cùng lúc thường là do một bản cập nhật hoặc một thiết đặt chung. Xem lý do ở vài Máy trong danh sách." |

- Câu dữ kiện dựng từ `state`, `reason`, `bad_ms` của dòng chờ gửi. `bad_ms` trống nghĩa là Máy im lặng (mục 20.1): không nêu số phút, vì số đã cộng có thể gồm cả lúc Máy không nối. Từ lúc nào thì xem ở trang Máy. Hai câu đầu là một mẫu.
- Không câu nào chép `detail`: lời của Agent có thể do kẻ tấn công viết, mà mô tả thì đi tiếp ra email và SIEM.
- Alert Management giữ mô tả của bản tin đầu tiên trong một cảnh báo. Lần tắt thứ hai trong ngày chỉ tăng số lần; tình trạng lúc này luôn xem ở trang Máy.
- `SystemAlert` thêm năm trường. `Facts` là câu dữ kiện. `Action` thay câu việc cần làm của luật khi lần này cần câu khác (Máy im lặng). `Agents` là danh sách Máy của loại chung. `BurstID` và `GroupAt` là khoá gộp và giờ dùng để tính cửa sổ gộp: `GroupAt` lấy bằng `started_at` của đợt, để trống thì dùng `OccurredAt` như nay. `OccurredAt` của cảnh báo chung là giờ muộn nhất trong lô, vì dòng chép mang giờ sớm hơn lúc mở đợt. Không có `GroupAt` thì một đợt mở lúc 23:40 sẽ tách làm hai cảnh báo khi sang ngày mới.
- Trang Cảnh báo thêm nhãn cho trường gộp `edr.protection_burst`: "Đợt mất bảo vệ", giá trị hiện là giờ thấy đầu tiên của cảnh báo thay cho mã. Thiếu nó thì trang hiện nguyên tên trường và một UUID.
- Người chỉ có phạm vi một nhóm thấy cảnh báo chung khi có Máy của nhóm mình trong đó, chỉ thấy tên các Máy ấy, và thấy dòng "còn Máy ngoài phạm vi". Đó là luật đang có của trang Cảnh báo. Hai loại này mang tên Máy nên **không** vào `GlobalRuleIDs()`.
- SOC đóng cảnh báo riêng là **Đã xử lý** rồi Máy lại tắt trong cùng ngày thì cảnh báo đó hiện "còn tiếp diễn". Đóng là **Báo động giả** thì không: đó là luật đang có cho mọi cảnh báo.

### 22.3 Quan hệ với cảnh báo can thiệp

| | Can thiệp Agent (đang có) | Lớp bảo vệ (mới) |
| --- | --- | --- |
| Nói gì | Có tiến trình vừa đụng vào Agent | Máy đã không được bảo vệ 15 phút |
| Từ đâu | Sự kiện `TamperEvent`, Detection engine, luật có thể tạm dừng | `Status`, Agent Management, luôn chạy |
| Khi nào | Ngay lúc đó; Máy đã mất mạng thì khi nối lại | Sau 15 phút, kể cả khi Máy đã mất mạng (Q40) |
| Việc của SOC | Tìm tiến trình, xét Máy có bị xâm nhập không | Đưa lớp bảo vệ chạy lại |

Kẻ tấn công tắt lớp bảo vệ thì có cả hai, cách nhau 15 phút. Người trong nhà tắt để cài phần mềm thì chỉ có cái sau. Can thiệp bị chặn, lớp bảo vệ vẫn chạy, thì chỉ có cái trước. Gộp làm một thì mất phân biệt đó, và SOC đóng cảnh báo can thiệp xong sẽ không biết Máy vẫn đang trần.

### 22.4 Gửi

`agent_protection_alert` là hàng đợi gửi. Một **lô** là một bản tin. Cảnh báo riêng tự nó là một lô và được gửi ngay, kể cả khi trước nó còn một cảnh báo chung đang đợi 90 giây. Máy của cảnh báo chung được gom thành lô, mỗi lượt gửi gọi câu này trước:

```sql
-- $1 mã lô mới. Gom các Máy chưa vào lô nào của một đợt thành một lô, tối đa 1.000 Máy. Đứng riêng một giao dịch và commit trước khi gửi:
-- bị giết giữa chừng thì lần gửi lại có đúng mã đó và đúng các Máy đó.
UPDATE agent_protection_alert SET batch_id = $1 WHERE occurrence_id IN (
  SELECT occurrence_id FROM agent_protection_alert WHERE batch_id IS NULL AND burst_id = (
    SELECT burst_id FROM agent_protection_alert WHERE batch_id IS NULL GROUP BY burst_id
    -- Đợi 90 giây kể từ Máy đầu tiên còn chờ, vì mỗi Máy báo một phút một lần. Giờ ở tương lai: đồng hồ vừa lùi, gửi luôn.
    HAVING min(created_at) NOT BETWEEN clock_timestamp() - interval '90 seconds' AND clock_timestamp()
    ORDER BY min(created_at) LIMIT 1)
  ORDER BY occurred_at, occurrence_id LIMIT 1000 FOR UPDATE SKIP LOCKED)
```

Rồi lấy lô cũ nhất, dựng một bản tin, đợi broker nhận, và điền `published_at` cho cả lô:

```sql
-- $1 các lô không dựng được bản tin mà vòng gửi đã bỏ qua. Trả mọi Máy của lô cũ nhất chưa gửi. Trước câu này, cùng giao dịch:
--   SELECT pg_try_advisory_xact_lock(hashtextextended('agent_protection_send', 0)) -- false: tiến trình khác đang gửi, thôi lượt này.
SELECT r.batch_id, r.burst_id, b.started_at, r.agent_id, r.machine_id, r.group_id, r.hostname, r.state, r.reason, r.bad_ms, r.occurred_at
FROM agent_protection_alert r LEFT JOIN agent_protection_burst b USING (burst_id)
WHERE r.batch_id = (SELECT batch_id FROM agent_protection_alert
  WHERE published_at IS NULL AND batch_id IS NOT NULL -- Dòng còn đợi 90 giây thì chưa có lô. So nó với danh sách rỗng ở dòng dưới ra đúng, và nó sẽ chắn các cảnh báo đứng sau.
    AND batch_id <> ALL ($1::uuid[])
  ORDER BY occurred_at, batch_id LIMIT 1)
ORDER BY r.occurred_at, r.occurrence_id
```

- **`batch_id` là `occurrence_id` của bản tin**, nên gửi lại thì Alert Management bỏ trùng. Mã được commit **trước** khi gửi: bị giết rồi gửi lại vẫn đúng mã đó và đúng các Máy đó, dù trong lúc ấy có thêm Máy.
- 1.000 Máy là trần `MaxAgents` của hợp đồng cảnh báo, ước tính dài khoảng 200 KB. 3.000 Máy là ba bản tin vào cùng một cảnh báo.
- Mỗi bản tin hệ thống tính là **một lần** (`Count` luôn là 1, `internal/contract/alertcontract/system.go`), dù trong đó có 1 hay 1.000 Máy. "Số lần" của cảnh báo chung vì vậy là số bản tin, không phải số Máy.
- 90 giây đủ cho một vòng `Status` của mọi Máy. Email và SIEM nhận bản tin đầu tiên với đủ Máy của một sự cố xảy ra cùng lúc.
- Lô không dựng được bản tin thì ghi log, tăng `edr_agent_management_unsendable_alerts_total` và bỏ qua, như outbox đang có. Không để một dòng hỏng chặn mọi cảnh báo sau nó.
- Nhóm và tên Máy lấy từ dòng, đã chép lúc quyết định. Máy đổi nhóm sau đó không làm cảnh báo đổi người được xem.

## 23. Dữ liệu

Một tệp goose, số kế tiếp lúc viết mã.

```sql
-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

-- Lớp bảo vệ của từng bản cài, theo Status gần nhất. Không có dòng: Agent chưa từng báo, trang hiện "Chưa biết".
CREATE TABLE agent_protection (
  agent_id    uuid PRIMARY KEY REFERENCES agent(agent_id), -- Bản cài.
  state       text NOT NULL CHECK (state IN ('on', 'off', 'error')), -- Trạng thái đã biết gần nhất.
  blank       boolean NOT NULL DEFAULT false, -- Status gần nhất không có trường này: trang hiện "Chưa biết", nhưng server vẫn nhớ trạng thái ở trên.
  reason      text CHECK (reason IN ('turned_off', 'service_stopped', 'engine', 'no_content', 'driver', 'other')), -- Chỉ có khi tắt hoặc lỗi.
  detail      text CHECK (char_length(detail) <= 1000), -- Lời của Agent, đã làm sạch.
  state_since timestamptz NOT NULL, -- Giờ nhận Status đầu tiên mang trạng thái này.
  was_on      boolean NOT NULL DEFAULT false, -- Bản cài này từng báo đang bật. Chưa từng thì thiếu bộ nhận diện được đếm riêng, ở missing_ms.
  counted     boolean NOT NULL GENERATED ALWAYS AS (state IN ('off', 'error') AND (reason <> 'no_content' OR was_on)) STORED, -- Trạng thái này có tính vào 15 phút không.
  bad_ms      bigint NOT NULL DEFAULT 0 CHECK (bad_ms >= 0), -- Đã tắt hoặc lỗi bao lâu trong đợt này.
  missing_ms  bigint NOT NULL DEFAULT 0 CHECK (missing_ms >= 0), -- Chưa từng bật, server có bản để giao, mà nối bao lâu rồi vẫn thiếu bộ nhận diện.
  good_ms     bigint NOT NULL DEFAULT 0 CHECK (good_ms >= 0), -- Đã bật bao lâu kể từ lần tắt gần nhất; đủ 5 phút thì đợt kết thúc.
  bad_from    timestamptz, -- Status đầu tiên nói tắt trong phiên này, kể từ lần bật gần nhất; NULL là không có.
  sure        boolean NOT NULL DEFAULT false, -- Đã chắc là đang tắt: nói vậy đủ 45 giây trong một phiên, hoặc ở ba phiên liền nhau, mà chưa lần nào nói bật.
  away_ms     bigint NOT NULL DEFAULT 0 CHECK (away_ms >= 0), -- Quãng mất kết nối ngay trước phiên này, còn tạm giữ: hai đầu đều nói tắt, nhưng lời sau có thể là lời cũ gửi lại.
  alerted_at  timestamptz, -- Đã cảnh báo cho đợt này; NULL là chưa.
  reported_at timestamptz NOT NULL, -- Giờ nhận của Status gần nhất, để tính quãng kế tiếp.
  session_id  uuid NOT NULL, -- Phiên đã nhận Status đó, theo câu ở mục 20. Hai Status cùng phiên nghĩa là Máy vẫn nối suốt quãng giữa.
  CHECK ((state IN ('off', 'error')) = (reason IS NOT NULL))
);
-- Máy đang tắt mà chưa cảnh báo. Không đưa reported_at vào chỉ mục: cột đó đổi mỗi phút, và PostgreSQL chỉ ghi tại chỗ được khi không cột nào
-- có mặt trong chỉ mục bị đổi.
CREATE INDEX agent_protection_waiting ON agent_protection (agent_id) WHERE state IN ('off', 'error') AND alerted_at IS NULL;

-- Một đợt nhiều Máy cùng tắt lớp bảo vệ: mọi Máy của đợt nằm trong một cảnh báo.
CREATE TABLE agent_protection_burst (
  burst_id   uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Khoá gộp của cảnh báo chung.
  started_at timestamptz NOT NULL -- Giờ gộp của cảnh báo chung, để qua mốc đổi ngày vẫn là một cảnh báo.
);

-- Cảnh báo chờ gửi, và là lịch sử để đếm Máy trong một giờ. Một dòng là một Máy trong một cảnh báo.
CREATE TABLE agent_protection_alert (
  occurrence_id uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Mã của dòng.
  agent_id      uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài.
  -- Bốn cột dưới chép từ hồ sơ Agent lúc quyết định: đổi nhóm hay đổi tên sau đó không đổi người được xem cảnh báo.
  machine_id    uuid NOT NULL, -- Máy. Đếm theo cột này, vì cài lại Agent vẫn là một Máy.
  group_id      uuid NOT NULL, -- Người của nhóm này thấy được cảnh báo.
  hostname      text NOT NULL, -- Tên Máy.
  state         text NOT NULL CHECK (state IN ('off', 'error')), -- Bị tắt hay lỗi.
  reason        text NOT NULL, -- Vì sao, cùng các giá trị với agent_protection.
  bad_ms        bigint, -- Đã tắt, lỗi hoặc thiếu bộ nhận diện bao lâu. NULL: Máy im lặng, không ai biết đúng bao lâu (mục 20.1).
  burst_id      uuid REFERENCES agent_protection_burst(burst_id), -- NULL: cảnh báo riêng của Máy.
  occurred_at   timestamptz NOT NULL, -- Lúc đủ 15 phút.
  created_at    timestamptz NOT NULL DEFAULT clock_timestamp(), -- Lúc ghi dòng, để đợi 90 giây rồi mới gom lô.
  batch_id      uuid, -- Mã của bản tin chứa dòng này. Alert Management loại trùng theo mã này. NULL: chưa vào lô nào.
  published_at  timestamptz, -- Broker đã nhận; NULL là còn phải gửi.
  CHECK (burst_id IS NOT NULL OR batch_id IS NOT NULL) -- Cảnh báo riêng luôn có lô của nó.
);
CREATE INDEX agent_protection_alert_unsent ON agent_protection_alert (occurred_at) WHERE published_at IS NULL;
CREATE INDEX agent_protection_alert_batch ON agent_protection_alert (batch_id); -- Đọc cả lô để gửi.
CREATE INDEX agent_protection_alert_burst ON agent_protection_alert (burst_id, machine_id); -- Máy này đã ở trong đợt chưa, và mọi Máy của một đợt.
CREATE INDEX agent_protection_alert_alone ON agent_protection_alert (occurred_at) WHERE burst_id IS NULL; -- Cảnh báo riêng trong một giờ, để chép vào đợt.
CREATE INDEX agent_protection_alert_recent ON agent_protection_alert (occurred_at); -- Đếm Máy trong một giờ, và dọn.

GRANT SELECT, INSERT, UPDATE, DELETE ON agent_protection, agent_protection_burst, agent_protection_alert TO agent_management_runtime;

-- +goose Down
DROP TABLE agent_protection_alert, agent_protection_burst, agent_protection; -- Mất trạng thái; Status kế tiếp ghi lại khi nâng cấp lần nữa.
```

- Ba bảng mới, trống lúc nâng cấp. Khoá ngoại tới `agent` cần khoá ngắn trên bảng đó; quá 5 giây không lấy được thì migration dừng, chạy lại.
- Mỗi `Status` ghi đè một dòng, không cột nào có mặt trong chỉ mục bị đổi khi trạng thái giữ nguyên, nên PostgreSQL ghi tại chỗ (đo được 94–99% số lần).
- Lượt dọn mỗi giờ xoá dòng `agent_protection_alert` đã gửi quá 30 ngày, đợt không còn dòng nào, và `agent_protection` của bản cài đã kết thúc, mỗi lượt 1.000 dòng. Lịch sử lâu hơn nằm ở trang Cảnh báo.
- `blank`, `sure`, `away_ms`, `missing_ms` mỗi cột chặn một lỗi đã gặp khi thử; bỏ cột nào thì ca nào ở mục 27 hỏng: `blank` là ca 43, `sure` là ca 34, `away_ms` là ca 37, `missing_ms` là ca 44.

## 24. Trang, bộ lọc, quyền, Máy không đạt

Mọi nơi đọc tình trạng lớp bảo vệ dùng chung một phép nối. Không chỗ nào đọc thẳng cột `state` của bảng.

```sql
-- Nối tiếp sau machineConnectionJoin của trang Máy. Định nghĩa duy nhất của "lớp bảo vệ của Máy này ra sao".
LEFT JOIN agent_protection p ON p.agent_id = a.agent_id
CROSS JOIN LATERAL (SELECT CASE
  WHEN p.agent_id IS NULL OR p.blank THEN 'unknown' -- Agent không báo trường này.
  WHEN state.connection = 'online' AND p.reported_at NOT BETWEEN presence_clock.as_of - presence_clock.silence
    AND presence_clock.as_of + presence_clock.silence THEN 'unknown' -- Đang nối mà quá 3 phút không báo: không ai biết lúc này ra sao.
  WHEN state.connection <> 'online' AND p.counted AND NOT p.sure AND p.away_ms = 0 -- Nói tắt chưa đủ 45 giây rồi mất kết nối: thường là tắt máy.
    THEN CASE WHEN p.was_on THEN 'on' ELSE 'unknown' END -- Giữ trạng thái trước đó. Từng bật thì trước đó là đang bật.
  ELSE p.state END AS state -- Máy đã mất kết nối thì giữ trạng thái cuối cùng.
) AS protection
```

- 3 phút là `SilenceTimeout`, cùng ngưỡng mà trang Máy dùng để coi một Máy là offline. Vừa nối lại mà `Status` đầu chưa tới thì cũng là "Chưa biết" trong vài giây.
- Máy đã mất kết nối ngay sau khi vừa nói tắt, chưa chắc theo mục 20, thì hiện trạng thái trước đó. Thiếu nhánh này thì số liệu 03:00 của ticket 25 ghi gần cả tổ chức là "không được bảo vệ", chỉ vì chiều qua mọi người tắt máy.

**Trang Máy, ngăn chi tiết**, khối Lớp bảo vệ:

| Tình huống | Chữ trên trang |
| --- | --- |
| Đang bật | "Đang bật từ 09:12 14/01" |
| Bị tắt | "Bị tắt từ 10:05: tắt trong phần cài đặt" |
| Lỗi | "Lỗi từ 14:00: driver không nạp được", kèm lời của Agent |
| Thiếu bộ nhận diện | "Lỗi từ 14:00: chưa có bộ nhận diện nào dùng được" |
| Máy đã mất kết nối | "Trước khi mất kết nối lúc 10:12: bị tắt". Không nói gì về lúc này |
| Máy đã mất kết nối, `state` là `on` mà `last_state` là `off` hoặc `error` | "Trước khi mất kết nối lúc 17:30: đang bật. Vài giây cuối Agent báo dịch vụ quét dừng, thường là do tắt máy" |
| Đang nối mà quá 3 phút không báo | "Chưa biết. Agent không báo từ 10:12 14/01. Lần cuối có báo: bị tắt" |
| Chưa biết trong các trường hợp khác mà từng báo: vừa khởi động, đã lùi về bản cũ | "Chưa biết. Lần cuối có báo: bị tắt" |
| Agent chưa từng báo | "Chưa biết. Agent bản này không báo tình trạng lớp bảo vệ" |

Bị tắt hoặc Lỗi thì có đường dẫn tới cảnh báo của Máy này, đã có sẵn trên trang, trong đó gồm cả cảnh báo can thiệp. `since` là lúc bắt đầu trạng thái, không phải tổng thời gian đã tắt; Agent khởi động lại, hay gửi một `Status` không có trường này, thì `since` vẫn là lúc đầu.

**Danh sách Máy** thêm cột **Lớp bảo vệ** và bộ lọc: Đang bật, Bị tắt, Lỗi, Tắt hoặc lỗi, Chưa biết. Bộ lọc dùng `protection.state` ở trên, nên cột và bộ lọc luôn khớp nhau, cùng điều kiện phạm vi nhóm với mọi bộ lọc khác. Trạng thái luôn có chữ, không chỉ có màu.

**Máy không đạt** (ticket 26) và dashboard (ticket 27) đọc cùng phép nối này. Câu chấm điểm nằm ở [LLD 9.14 mục 3.4](09-14-dashboard-va-so-lieu-theo-ngay.md#34-sáu-tiêu-chí); hai nơi lệch nhau thì LLD 9.14 đúng:

| `protection.state` | Tiêu chí lớp bảo vệ |
| --- | --- |
| `on` | Đạt. Gồm Máy đã tắt nguồn bình thường mà Agent có gửi `OFF` lúc dừng |
| `error` với lý do `no_content`, và `content.state = 'none'` ở [06.20 mục 28](20-update-service.md#28-bộ-nhận-diện-của-từng-máy-và-phần-cho-dashboard) | Đạt (không áp dụng): tổ chức chưa phát hành bộ nhận diện nào, đúng như spec nói cho tiêu chí này |
| `off`, `error` còn lại | Vi phạm. Máy đang nối: ngay từ `Status` đầu tiên, không đợi 15 phút. Máy đã mất kết nối: khi đã chắc là đang tắt (mục 20) |
| `unknown` | Chưa biết |

Máy mất kết nối còn có tiêu chí kết nối riêng.

**Quyền.** Xem bằng `machines.read`, cả ba vai trò, trong phạm vi nhóm. Không thêm thao tác ghi nào nên không có bản ghi kiểm toán nào. Trạng thái do Máy báo không phải việc của người quản trị; lịch sử của nó là cảnh báo.

## 25. Hành vi khi lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy |
| --- | --- | --- |
| Agent Management dừng | Không cộng và không quét. Chạy lại thì đếm tiếp; vòng quét đợi đường thông 5 phút | Trang lỗi; cảnh báo tới muộn hơn |
| Bị giết giữa lúc áp `Status` | Giao dịch lùi cả; tin được đọc lại. Không có "đã cảnh báo" mà thiếu dòng cảnh báo | Không khác |
| Bị giết sau khi gửi, trước khi điền `published_at` | Gửi lại cùng `batch_id`, Alert Management bỏ trùng | Một cảnh báo, số lần không tăng |
| Hai bản Agent Management | `agent.status` có một partition nên một bản đọc. Vòng quét ở bản kia và việc gộp đi qua khoá, nên không mở hai đợt | Không khác |
| Máy chủ của một bản mất điện khi đang giữ khoá tư vấn | PostgreSQL nhả khoá khi đóng kết nối, chậm nhất 30 giây | Cảnh báo chậm 30 giây |
| PostgreSQL dừng | Như Agent Management dừng | Trang lỗi |
| Redpanda dừng | `Status` ở lại trên Agent; cảnh báo chờ trong bảng. Vòng quét dừng vì đường không thông | "Chưa biết" ở mọi Máy đang nối sau 3 phút, rồi tự hết |
| Bên đọc `agent.status` tồn tin quá 3 phút | Cộng vẫn đúng theo giờ nhận | "Chưa biết" cho tới khi đọc kịp |
| Gateway dừng | Mọi Máy là offline, vòng quét đứng yên. Nối lại: Máy đang bật không bị cộng; Máy đã chắc là đang tắt, phiên sau vẫn nói tắt đủ 45 giây, thì cộng đủ quãng đó | "Trước khi mất kết nối…" |
| Alert Management dừng, hoặc còn bản cũ | Bản tin chờ trong Redpanda. Bản cũ vẫn dựng được cảnh báo, vì tên và mức nằm sẵn trong bản tin | Cảnh báo tới muộn |
| Detection engine dừng, hoặc luật Can thiệp Agent bị tạm dừng | Cảnh báo ở đây vẫn chạy: nó không đi qua Detection engine | Chỉ còn một trong hai cảnh báo |
| Agent bị giết hẳn lúc lớp bảo vệ đang bật | Không có `Status` | Máy offline, không phải "Bị tắt" |
| Update Service dừng, hay bản nhận diện đang phát hành bị tạm dừng | Không hỏi Update Service: "có bản để giao" đọc từ bảng của Agent Management. Đang tạm dừng mà không có bản trước thì `missing_ms` đứng yên | Không khác |
| Một Agent gửi `Status` bật tắt dồn dập | Một cảnh báo cho mỗi đợt, tất cả vào một dòng trong ngày | Một cảnh báo "còn tiếp diễn" |

### 25.1 Giới hạn chấp nhận

Các điểm review nêu mà bản này **không** sửa, kèm lý do. Những lúc không có cảnh báo nằm ở mục 18.3.

| Giới hạn | Vì sao chấp nhận |
| --- | --- |
| Cảnh báo chung có thể chỉ có một Máy. Ví dụ KT-11 tắt từ 14:00; 20 Máy khác lỗi từ 14:09, tới 14:15 thì KT-11 mở cảnh báo chung, còn 20 Máy kia tự khỏi trước phút 15 | Lúc 14:15 đúng là có 21 Máy cùng không được bảo vệ. Muốn tránh thì phải đợi lâu hơn 5 phút mới tính một Máy là "sắp tới lượt"; khi đó một sự cố lan trong 10 phút sinh thêm nhiều cảnh báo riêng, ngược ý Q28. Đợt này không hút Máy lẻ sau đó, vì chỉ có một Máy thật |
| SOC Analyst của một nhóm đóng được cảnh báo chung của nhiều nhóm | Luật quyền đang có của trang Cảnh báo cho mọi cảnh báo nhiều Máy. Người dùng đã quyết giữ (Q44, việc mở 8) |
| Câu dữ kiện của cảnh báo chung cho người phạm vi hẹp biết số Máy của bản tin đầu, tính cả nhóm khác, và lý do chung | Không lộ tên Máy hay nhóm nào, và người đó cần biết sự cố rộng hơn nhóm mình. "Số lần" thì không lộ gì: nó là số bản tin (mục 22.4), nên cũng đừng đọc nó như số Máy |
| SOC đóng cảnh báo riêng khi Máy còn tắt thì không có nhắc lại | Q28: mỗi Máy một cảnh báo. Máy vẫn hiện ở bộ lọc và ở Máy không đạt cho tới khi bật lại |
| Email và SIEM chỉ có Máy của bản tin đầu | Email chụp số liệu lúc khớp lần đầu, là luật đang có. Sau 90 giây thì bản tin đầu đã có mọi Máy hỏng cùng lúc; Máy lan ra sau thì xem trên trang |
| Khôi phục database: đợt đã báo sau lúc sao lưu mà tới giờ vẫn tắt thì được báo lại một lần, 15 phút sau khi Máy nối lại | Lúc đó Máy đang tắt thật. Bản sao không biết đợt này đã báo |
| Quên chạy `command restored`: mỗi Máy đang có đợt dở trong bản sao mà không nối lại thì có một cảnh báo thừa | Lệnh này vốn đã là bước bắt buộc. Bỏ sót nó còn sai việc nặng hơn: có Máy tự hạ phiên bản Agent ([LLD 9.3 mục 10.3](09-03-gui-xuong-agent.md#103-khôi-phục-database)) |
| Bản sao còn dấu đã cảnh báo của một đợt cũ, mà ngoài thực tế Máy đã sang đợt khác: đợt đó không được báo tới khi Máy bật đủ 5 phút | Bản sao không cho biết đã có đợt mới. Xoá mọi dấu thì mọi Máy đang tắt đều báo lại một lần. Máy vẫn hiện "Bị tắt" ở trang, bộ lọc và Máy không đạt |
| Có hai Gateway, một cái kẹt đường ghi Redpanda mà vẫn giữ kết nối. Máy ở đó đã tắt được 4 phút rồi bật lại, nhưng tin bật lại nằm kẹt: vòng quét thấy im lặng và báo ở phút 15 | Vòng quét chỉ biết đường báo về của cả tổ chức còn thông, không biết từng Gateway. Báo nhầm cho các Máy vừa tắt vài phút trước lúc kẹt, thường là không có Máy nào. Tin tới thì trang ghi đang bật. Theo dõi riêng từng Gateway cần thêm một luồng tin mới, chưa đáng |
| SOC đóng cảnh báo chung rồi có Máy vào thêm trong giờ đó: Máy ấy nằm trong cảnh báo đã đóng, không có email mới | Kéo dài nhiều nhất một giờ; Máy sau đó có cảnh báo mới. Đóng là Đã xử lý thì cảnh báo hiện "còn tiếp diễn", đóng là Báo động giả thì không (mục 22.2) |
| Agent làm sai **cả hai** luật ở mục 21.1: tối gửi `OFF` lúc tắt máy, sáng gửi `ERROR` trước khi công cụ quét chạy, rồi Máy tắt tiếp trong vòng 45 giây | Server thấy hai phiên liền nhau đều nói tắt rồi im lặng, giống hệt người tắt lớp bảo vệ và nối chốc lát. Chọn báo. Sáng đó Máy chạy bình thường thì không báo (ca 35). Cũng vậy với Agent báo lỗi mỗi lần Windows tự thức trong đêm: hai lần liền nhau là đủ (ca 52) |

## 26. Cấu hình, số đo, triển khai

Không thêm biến nào. Các số 15 phút, 5 phút, 3 phút, 45 giây, 90 giây, 4 giờ, 20 Máy, một giờ nằm trong mã.

| Số đo | Cần chú ý khi |
| --- | --- |
| `edr_agent_management_protection_machines{state}` | `off`, `error` tăng; `silent` tăng: Máy đang nối mà không báo. Đếm mỗi phút, bằng phép nối ở mục 24 |
| `edr_agent_management_protection_alerts_total{kind}` | `many` tăng |
| `edr_agent_management_protection_alert_unsent_age_seconds` | Quá 300: SOC đang không nhận được cảnh báo |
| `edr_agent_management_protection_ignored_total{reason}` | `state`, `reason` tăng: Agent mới hơn server |
| `edr_agent_management_protection_sweep_held` | Bằng 1 lâu trong giờ làm việc: vòng quét ở mục 20.1 đang bị giữ vì đường báo về không thông |

**Tải.** 10.000 Máy là 167 `Status` mỗi giây, tất cả đi qua **một** partition nên chỉ một kết nối áp. Số đo ở mục 29: ngày thường đường này áp được 670–1.290 `Status` mỗi giây, ít nhất gấp bốn mức cần. Lúc tệ nhất là cả 10.000 Máy cùng đủ 15 phút trong một phút: 136–340 mỗi giây; một lần đo ở vòng 2, lúc máy bận nhất, chỉ được 102. Với 102 thì phút ấy đọc xong trễ khoảng 40 giây. Cảnh báo không sai, vì đếm theo giờ nhận; chưa tới 3 phút nên trang cũng không chuyển sang "Chưa biết".

**Thứ tự nâng cấp.** Alert Management → Agent Management → API Gateway và Console → Agent. Gateway không phải nâng cho phần này. **Đường lùi:** trả về theo chiều ngược lại, ba bảng để nguyên.

## 27. Kiểm thử

"Tích hợp" là Agent Management với PostgreSQL thật và giờ nhận tự đặt. Ca 34 tới 47 là của review vòng 2, ca 48 trở đi của vòng 3.

| # | Ca | Dấu hiệu đúng | Cách thử |
| --- | --- | --- | --- |
| 1 | Agent không gửi trường này; gửi rồi lùi về bản cũ, rồi lên lại | "Chưa biết" cả hai; không có dòng; `blank` bật lên, trạng thái và bộ đếm còn nguyên, rồi đếm tiếp | Tích hợp, `lab-upgrade` |
| 2 | Tắt 14 phút; 16 phút; tắt tiếp hai giờ; `Status` làm đủ 15 phút lại báo đã bật | Không; một; vẫn một; vẫn có một, ghi lý do lúc tắt | Tích hợp, `lab-smoke` với giờ tiêm vào |
| 3 | Bật tắt mỗi vài phút suốt 200 phút; tắt 8, bật 4, tắt tiếp; bật đủ 5 phút rồi lỗi thêm 15 phút; tắt 14 phút rồi bật 6 phút, lặp cả ngày (Đ15) | Một cảnh báo; báo ở phút 19; thêm một lần báo mới; không cảnh báo, đúng giới hạn ở mục 18.3 | Tích hợp |
| 4 | Tắt 10 phút, mất kết nối 10 giờ, nối lại vẫn tắt, trong lúc vòng quét bị giữ (Đ14) | Báo ở `Status` thứ hai sau khi nối lại, một lần; `since` vẫn là lúc đầu | Tích hợp, `agent-sim` |
| 5 | Đồng hồ của Máy lùi một ngày khi đang tắt (Đ13) | Vẫn báo đúng phút 15 | `agent-sim` |
| 6 | Đồng hồ PostgreSQL nhanh một ngày rồi được chỉnh lại, phiên vẫn sống; nhảy lúc đang có đợt chung mở | Báo sớm nhiều nhất 2 phút; 21 Máy tắt sau đó mở đợt mới | Tích hợp |
| 7 | 20 Máy cùng tắt; 21 Máy cùng tắt; 21 Máy rải 50 phút; 30 Máy đủ giờ trên 30 kết nối cùng lúc (Đ17) | 20 riêng; một chung, không riêng; một chung có đủ 21 Máy; một đợt | Tích hợp |
| 8 | Như ca 21 Máy cùng tắt, nhưng mọi `Status` được đọc bù sau một giờ; và giả sử sau này topic có ba partition lệch nhau 9 phút | Một chung, không riêng | Tích hợp |
| 9 | Đợt chung kéo qua mốc đổi ngày; Máy vào sau khi đợt mở quá một giờ | Một cảnh báo; cảnh báo chung thứ hai nếu giờ đó vẫn quá 20 Máy, không thì cảnh báo riêng | Tích hợp |
| 10 | Can thiệp rồi tắt; can thiệp bị chặn; tắt mà không có can thiệp; luật can thiệp đang tạm dừng (Đ16) | Hai; chỉ can thiệp; chỉ lớp bảo vệ; chỉ lớp bảo vệ | `lab-smoke` |
| 11 | Khôi phục database về trước lúc cảnh báo, Máy vẫn tắt; về trước lúc bật lại; với cảnh báo riêng và cảnh báo chung | Báo lại 15 phút sau khi nối. Riêng: vào lại cảnh báo cũ nếu cùng ngày gộp. Chung: thêm đúng một cảnh báo. Đã bật lại thì không báo, `Status` kế tiếp sửa trạng thái | Tích hợp, `lab-restore` |
| 12 | Bị giết giữa mỗi hai lần ghi; broker nhận hai lần, trong lúc đó đợt có thêm Máy; Redpanda dừng 20 phút | Một cảnh báo, đúng số lần; tới muộn | Tích hợp |
| 13 | Từng dịch vụ ở mục 25 dừng khi một Máy đang tắt | Như bảng | Tích hợp, `lab-smoke` |
| 14 | Trạng thái lạ, lý do lạ; `detail` 5.000 ký tự, có NUL, có byte không phải UTF-8 | "Chưa biết", bộ đếm đứng yên; `other`; cắt và làm sạch; phần còn lại của `Status` vẫn được áp | Tích hợp |
| 15 | Bộ lọc với năm giá trị; Máy ngoài phạm vi; Máy chỉ còn lịch sử; cảnh báo chung với tài khoản một nhóm | Đúng, và khớp với cột; không lộ; không hiện khối; chỉ tên Máy của nhóm, có "ngoài phạm vi" | Tích hợp |
| 16 | Trang: mọi dòng ở mục 24; nhãn của `edr.protection_burst`; bàn phím | Đúng chữ | vitest, `lab-console` |
| 17 | 10.000 Máy, mỗi phút một `Status`, trên một kết nối; cả 10.000 Máy cùng đủ 15 phút trong một phút | Ngày thường áp kịp 167 `Status` mỗi giây. Phút tệ nhất đọc xong trong 2 phút, ra đúng một cảnh báo chung | Tích hợp |
| 18 | Dọn sau 30 ngày | Dòng cũ mất, đợt còn mở không bị đụng | Tích hợp |
| 19 | Tắt 10 phút rồi mất kết nối; tắt 2 phút rồi mất kết nối; nối lại vẫn tắt; 21 Máy cùng như vậy (Đ14) | Báo ở phút 15; báo ở phút 15; không báo lần hai; một cảnh báo chung | Tích hợp |
| 20 | Agent Management dừng 25 phút; Redpanda dừng 25 phút; đồng hồ nhảy tới một ngày, khi một Máy đang tắt được 4 phút và chưa kịp báo là đã bật | Vòng quét không báo gì trong cả ba | Tích hợp |
| 21 | Lỗi suốt 300 phút, Agent khởi động lại mỗi 14 phút, phút đầu không có trường này | Một cảnh báo, ở phút 17 | Tích hợp, `agent-sim` |
| 22 | Tắt 5 ngày, mỗi ngày khởi động lại một lần | Một cảnh báo cho cả 5 ngày | Tích hợp |
| 23 | Cùng một phiên, `Status` cách nhau 181 giây suốt 5 giờ | Một cảnh báo, ở giây 905 | Tích hợp, `agent-sim` |
| 24 | Máy đang nối, `Status` cuối nói "đang bật" hoặc "bị tắt" cách đây 181 giây; giờ nhận ở tương lai một ngày | "Chưa biết" ở trang, bộ lọc và Máy không đạt | Tích hợp |
| 25 | Nối lại với hàng đợi sự kiện một giờ | `Status` tới trong vài giây, rồi mỗi phút một lần; trang không ở "Chưa biết" | `agent-sim`, `lab-smoke` |
| 26 | 21 Máy cùng tắt, rồi cứ 50 phút thêm một Máy, tổng 36 Máy lẻ (Đ18); đợt chung chỉ có một Máy thật như ở mục 25.1, rồi thêm một Máy lẻ | Một Máy vào cảnh báo chung, 35 cảnh báo riêng; Máy lẻ có cảnh báo riêng | Tích hợp |
| 27 | 20 Máy đã cảnh báo từ 3 ngày trước, vẫn tắt; hôm nay thêm một Máy | Một cảnh báo riêng | Tích hợp |
| 28 | 200 Máy cùng tắt, có quy tắc email; 2.500 Máy; hai tiến trình cùng gom (Đ20) | Bản tin đầu và email có đủ 200 Máy; ba bản tin; không Máy nào vào hai lô | Tích hợp |
| 29 | Chưa phát hành bộ nhận diện nào, 21 Máy báo `NO_CONTENT` hơn 4 giờ; Máy đã có rồi mất (Đ19) | Không cảnh báo, tiêu chí đạt; cảnh báo ở phút 15 | Tích hợp |
| 30 | `ON` kèm lý do; `OFF` không có lý do | Lưu "đang bật" không lý do; `other`; tên Máy trong cùng `Status` vẫn được đổi | Tích hợp |
| 31 | 19 Máy khác vừa cảnh báo, một Máy cảnh báo rồi cài lại Agent và lại đủ 15 phút | 20 Máy: vẫn là cảnh báo riêng | Tích hợp |
| 32 | Máy đổi nhóm, đổi tên sau khi cảnh báo mà chưa gửi; một lô hỏng ở đầu hàng | Cảnh báo theo nhóm và tên cũ; lô sau vẫn đi, số đo tăng | Tích hợp |
| 33 | Mô tả của bốn loại ở mục 22.2; `detail` có nội dung giả mạo | Đúng trạng thái, lý do, số phút; Máy im lặng thì không nêu số phút nào; không có chữ nào của `detail` | Đơn vị |
| 34 | 3.000 Máy tan ca, Máy nào cũng gửi `OFF` vài giây trước khi mất kết nối; một ngày của 1.000 Máy như vậy, trong đó bốn Máy bị tắt lớp bảo vệ thật (Đ21) | Không cảnh báo nào, số liệu 03:00 không có Máy nào "không được bảo vệ"; đúng bốn cảnh báo riêng, không cảnh báo chung | Tích hợp |
| 35 | 30 Máy khởi động lại 22 phút để cập nhật Windows; hai lần liền, mỗi lần 9 phút; tối `OFF`, sáng `ERROR` vài giây hoặc một phút rồi bật, bốn ngày liền; như vậy nhưng tin sáng để trống | Không cảnh báo nào trong cả bốn | Tích hợp |
| 36 | `agent-sim` đang bật: tắt máy, nâng cấp, gỡ; tắt máy rồi huỷ, công cụ quét vẫn dừng; cờ làm sai (Đ22) | `Status` cuối vẫn là `ON`; sau 5 phút báo `ERROR`; `OFF` đứng một mình, trang vẫn "đang bật" | `agent-sim`, `lab-smoke` |
| 37 | Lớp bảo vệ tắt suốt; cứ 14 phút nối 10 giây rồi mất; cứ 2 phút 50 giây nối 10 giây rồi mất; hai lần nối ngắn cách nhau 6 phút, lần thứ ba thì ở lại | Một cảnh báo ở phút 17; ở phút 19; ở phút 15 | Tích hợp, `agent-sim` |
| 38 | Nói tắt 44 giây, 45 giây, 90 giây rồi cắt mạng; `OFF` rồi `ERROR` cách nhau 10 giây rồi tắt máy (Đ14, Đ21) | Không; phút 15; phút 15; không | Tích hợp |
| 39 | Máy ngủ 14 giờ khi đã chắc là đang tắt; đồng hồ PostgreSQL nhảy một ngày đúng lúc đổi phiên, với Máy đang bật và Máy vừa gửi `OFF` lúc tắt nguồn | Một cảnh báo, `since` là lúc đầu, vòng quét bị giữ thì báo ở `Status` thứ hai sau khi thức; không cảnh báo | Tích hợp |
| 40 | Một cảnh báo riêng đứng sau đợt chung còn đang đợi 90 giây | Cảnh báo riêng được gửi ngay | Tích hợp |
| 41 | 21 Máy tắt lớp bảo vệ hai phút rồi cả phòng mất điện, vòng quét bị giữ tới phút 40; 20 Máy tắt nguồn bình thường có gửi `OFF`, một Máy bị tắt thật | Một cảnh báo chung đủ 21 Máy; một cảnh báo riêng | Tích hợp |
| 42 | 150 Máy tắt cách nhau 2 phút; sáu đợt 25 Máy cách nhau 55 phút (Đ18) | 15 riêng, 5 chung, không Máy nào sót hay ở hai đợt; ba cảnh báo chung, mỗi cái 50 Máy | Tích hợp |
| 43 | Tắt 10 phút, khởi động lại, một `Status` không có trường này, rồi mất mạng hẳn; 20 Máy tắt 6 phút rồi lùi về bản cũ mà vẫn nối, một Máy bị tắt thật | Báo ở phút 15, trang ghi "Chưa biết"; một cảnh báo riêng | Tích hợp |
| 44 | Đã phát hành: Máy tải hỏng mãi; tải xong sau 3 giờ 50 phút; 21 Máy cùng tải hỏng; thiếu 10 phút, tắt máy ba ngày, vẫn thiếu; bản duy nhất đang tạm dừng (Đ19, Q43) | Một cảnh báo ở giờ thứ 4; không; một chung; không; không | Tích hợp |
| 45 | Một trong hai Gateway kẹt đường ghi khi một Máy ở đó vừa tắt 4 phút rồi bật lại (giới hạn ở mục 25.1) | Một cảnh báo; tin tới thì trang ghi "đang bật" | Tích hợp |
| 46 | "Số lần" của cảnh báo chung 21 Máy, 2.500 Máy; gửi lại một lô | 1; 3; không tăng | Tích hợp, `lab-smoke` |
| 47 | Trang: Máy tắt nguồn bình thường mà Agent có gửi `OFF`; bộ lọc và Máy không đạt của Máy đó | "đang bật. Vài giây cuối Agent báo…"; nằm ở "Đang bật", đạt | Tích hợp, vitest |
| 48 | Máy nói tắt hai lần, đứt mạng khi còn một `OFF` chưa được Ack (chưa giữ chỗ; đã giữ chỗ; đã lên bus), được bật lại trong lúc đứt, 30 phút sau nối lại. Đi qua hàng đợi của Agent và `applyStatus` thật, với 1 và 25 Máy. Như vậy nhưng vẫn tắt | Không cảnh báo nào; vẫn tắt thì một cảnh báo chung trong 2 phút sau khi nối | Tích hợp, `agent-sim` |
| 49 | `OFF` lúc tắt máy đã giữ chỗ, phiên đứt trước khi lên bus; sáng sau nó lên bus ở phiên mới, rồi một `ERROR` và mất kết nối. Phiên mở trong cùng mili giây với giờ nhận | Chưa chắc, không cảnh báo; vẫn tính là phiên đó | Tích hợp |
| 50 | 21 Máy rải trong 50 phút, Máy thứ 22 đủ giờ sau Máy cuối 40 phút (Đ18) | Máy thứ 22 có cảnh báo riêng; cảnh báo chung vẫn 21 Máy | Tích hợp |
| 51 | Sáng, 30 Máy của một Agent làm sai báo lỗi 40 giây lúc mở, đúng lúc một Máy bị tắt thật đủ 15 phút | Một cảnh báo riêng, không cảnh báo chung | Tích hợp |
| 52 | Máy đang bật, ngủ cả đêm, tự thức sáu lần, mỗi lần 20 giây: Agent làm đúng; Agent báo lỗi mỗi lần thức (giới hạn ở mục 25.1). Ngủ khi đang tắt (Đ22) | Không; một cảnh báo; như ca 39 | Tích hợp, `agent-sim` |
| 53 | Khôi phục database có một đợt dở: Máy không nối lại; Máy nối lại và vẫn tắt; quên chạy `command restored` | Không; báo 15 phút sau khi nối; một cảnh báo thừa | Tích hợp, `lab-restore` |
| 54 | Đồng hồ PostgreSQL lùi một ngày giữa phiên, với Máy đang tắt và Máy đang bật | Báo ở phút 16; không | Tích hợp |

## 28. Tài liệu sửa, thứ tự làm, việc còn mở

Các tài liệu dưới đây đã sửa ngày 30/12/2026, trừ các dòng ghi "cùng mã" và dòng Kế hoạch.

| Tài liệu sửa sau khi duyệt | Mục |
| --- | --- |
| [04.3](../03-kien-truc-backend.md) | v1.59. 9.4: bước 6 và dòng Hiện trạng. 11.3: dòng Tình trạng lớp bảo vệ. 12.2: `agent_protection_alert` 30 ngày. 16: việc thêm của `command restored`. 18: dòng LLD 9.4 |
| [06.1](01-giao-tiep-agent-server.md) | Dòng Thay đổi; khối `uplink.proto`, cùng mã; Agent phải gửi `Status` mỗi phút, không để nó xếp sau telemetry, nhiều nhất một cái chưa được Ack, lúc dừng hay ngủ thì giữ trạng thái trước đó |
| [LLD 9.3](09-03-gui-xuong-agent.md) | Mục 10.3 bước 4: `command restored` thêm câu ở mục 20 |
| [06.11](11-dang-ky-agent.md) | Khối `agent_administration.proto`, cùng mã |
| [06.19](19-alert-management.md) | Mục 3.2: hai loại mới; `Facts`, `Action`, `Agents`, `BurstID`, `GroupAt`; nhãn `edr.protection_burst`, cùng mã |
| [06.23](23-danh-tinh-va-quan-tri.md) | Bộ lọc `protection_state`, cùng mã |
| [Kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md) | Q43 đã ghi. Cột "Ghi ở" của Q9, Q28, Q40, Q41, Q42: **chưa sửa**, cùng lý do như ở [06.20 mục 37](20-update-service.md#37-tài-liệu-sửa-sau-khi-duyệt) |
| `GLOSSARY.md` | **Tình trạng lớp bảo vệ**: thêm "Agent không báo, hoặc đang nối mà đã ngừng báo, thì là chưa biết; Máy vừa tắt nguồn thì giữ trạng thái trước đó" |

**Thứ tự làm.** Tất cả ở [ticket 20](../../.scratch/phase-6-cap-nhat-bao-cao/issues/20-tinh-trang-lop-bao-ve.md), bốn bước chạy được riêng:

1. Hợp đồng, bảng, trang và bộ lọc, luật lúc dừng và lúc ngủ của `agent-sim`: ca 1, 14–16, 24, 25, 30, 36, 47.
2. Cộng dồn, vòng quét và cảnh báo riêng, câu của `command restored`: ca 2–6, 10–13, 18–23, 29, 32–35, 37–39, 43, 45, 48, 49, 52–54. `$7` ở mục 20 luôn là `false`.
3. Đợt chung: ca 7–9, 17, 26–28, 31, 40–42, 46, 50, 51, phần 21 Máy của ca 19 và phần 25 Máy của ca 48.
4. Thiếu bộ nhận diện từ lúc cài: câu `$7` và ca 44. Đợi [ticket 16](../../.scratch/phase-6-cap-nhat-bao-cao/issues/16-phat-hanh-bo-nhan-dien.md) vì đọc bảng `content_release`.

| # | Việc còn mở | Căn cứ | Ai quyết | Khi nào |
| --- | --- | --- | --- | --- |
| 6 | Agent Windows phân biệt được "có người tắt" với "tự hỏng" tới đâu, có biết ngay hay phải hỏi định kỳ, và có biết Windows đang tắt hay sắp ngủ **trước** khi dịch vụ quét dừng không (Đ22) | Agent thật chưa có trong repo | Người dùng | Việc 7.4 |
| 7 | Máy tắt lớp bảo vệ rồi mất kết nối, chưa đủ 15 phút: có cần báo không. **Đã chốt** (người dùng, 30/12/2026, Q40): có, khi Máy đã báo đang tắt được khoảng 1 phút. Là Đ14, mục 20.1 | Q28 chỉ nói quá 15 phút | Người dùng | Trước bước 2 của ticket 20 |
| 8 | SOC Analyst chỉ có một nhóm có được đóng một cảnh báo gồm Máy của nhiều nhóm không | **Đã chốt** (người dùng, 30/12/2026, Q44): được, giữ luật đang có của [06.19](19-alert-management.md). Cảnh báo chung làm trường hợp này gặp nhiều hơn; mỗi lần đóng có tên người và mở lại được | Người dùng | Trước khi nghiệm thu Phase 6 |
| 9 | Máy chưa bao giờ có bộ nhận diện thì sau bao lâu mới cảnh báo. **Đã chốt** (người dùng, 30/12/2026, Q43): 4 giờ Máy nối với server. Là Đ19, mục 18.3 | Q28 nói 15 phút cho mọi lỗi; tải lần đầu lâu hơn thế (mục 18.3) | Người dùng | Trước bước 4 của ticket 20 |

## 29. Kiểm tra bản nháp phần hai

Ngày 30/12/2026, sau review vòng 3. SQL và Protobuf trích thẳng từ tài liệu này, chạy trên container tạm. Vòng 3 không còn lỗi chặn nào nên không có vòng review thứ tư; phần sửa theo vòng 3 chỉ được kiểm bằng mô hình và SQL dưới đây.

- **Mô hình viết lại trước khi sửa luật,** ở cả vòng 2 và vòng 3: lần nào review cũng tìm ra lỗi mà mô hình cũ báo sạch. Vòng 3 thêm đường đi thật của một `Status`: hàng đợi trên Agent, giữ chỗ, ghi bus, xác nhận, Ack, rồi `applyStatus`. Mô hình có 36 kịch bản. Luật của vòng 2 sai ở sáu kịch bản, đúng các chỗ review nêu; luật ở đây đúng cả 36.
- **Đứt giữa chừng:** 27.900 cách. Một Máy nối ba lần; mỗi lần đứt ở một trong năm bước của đường trên, quãng đứt từ 1 phút tới 14 giờ, lớp bảo vệ bật lại sớm, muộn, không bao giờ, hoặc luôn bật mà Agent làm sai. Luật ở đây: không lần nào báo sớm hay báo nhầm, và tắt suốt thì luôn báo đúng một lần. Luật của vòng 2: 616 lần báo sớm, 324 lần coi một tin lẻ là đã chắc.
- **Vét cạn:** 102 triệu chuỗi bảy `Status`, gồm bật, tắt, không có trường; cách nhau 10 giây, 1 phút, 10 phút trong một phiên hoặc 1 phút, 14 phút, 14 giờ khi đổi phiên. Thêm 34 triệu chuỗi với các quãng sát ranh giới 45 giây và 3 phút. Mỗi chuỗi chạy có và không có vòng quét. Một phép soát viết riêng, không dùng chung mã với luật, không thấy vi phạm nào: không báo sớm hơn 15 phút thật, không báo hai lần cho một đợt, không báo khi chỉ có tin lúc tắt máy, đã chắc là tắt thì báo trong 21 phút (32 phút nếu `Status` tới thưa), Máy tắt nguồn vẫn hiện trạng thái trước đó. 21 phút là 15 phút, cộng một quãng dưới 3 phút còn tạm giữ, cộng 3 phút im lặng.
- **SQL, PostgreSQL 16.16.** Migration ở mục 23 chạy sau 29 migration đang có của Agent Management và migration ở 06.20 mục 32: lên, xuống, lên lại bằng role migration. Tám câu ở mục 20, 20.1, 22.1, 22.4 và 24 chạy bằng role runtime; câu ở mục 24 nối sau đúng đoạn SQL đang có trong `machines.go`.
- **SQL so với mô hình:** 36 kịch bản ra cùng kết quả (kịch bản 3.000 và 1.000 Máy rút còn vài chục Máy khi chạy trên SQL). 3.600 `Status` ngẫu nhiên, có đồng hồ lùi, đổi phiên, giờ nhận sớm hơn lúc mở phiên, tin trống, thiếu bộ nhận diện: khớp ở từng cột, từng chữ trạng thái trên trang và cả 86 cảnh báo.
- **Qua `applyStatus`:** 160 cách đứt chọn ngẫu nhiên, mỗi bản ghi trên bus đi qua đúng câu ghi `agent_status_report` đang có trong `status_consumer.go` rồi mới tới câu ở mục 20. Khớp mô hình ở mọi bản ghi; trong đó 57 bản ghi lại bị bỏ vì trùng số, 121 bản lên bus ở phiên sau phiên đã giữ chỗ.
- **Đối chứng:** tắt lần lượt 7 luật của vòng 3, 18 luật của vòng 2 và 10 luật của vòng 1. Cả 35 lần kịch bản tương ứng đều ra kết quả sai; ở 25 lần của vòng 2 và 3 đã kiểm là không do câu SQL lỗi. Nghĩa là không luật nào thừa, và bộ thử bắt được khi thiếu.
- **Gộp:** 20 Máy cùng tắt ra 20 cảnh báo riêng, 21 Máy ra một cảnh báo chung, kể cả khi đọc bù sau một giờ. 30 Máy đủ giờ trên 30 kết nối cùng lúc: một đợt. 150 Máy cách nhau 2 phút: 20 riêng, 5 chung. Tám lần thả 120 Máy ở giờ ngẫu nhiên, nhịp đổi liên tục giữa đông, sát 20 Máy một giờ và thưa: riêng hay chung khớp với phép đếm viết lại từ Q28 ở từng Máy. Cho dòng chép mang giờ mở đợt như vòng 2 thì sai 22 Máy.
- **Máy im lặng** (mục 20.1): 150 lần cho vòng quét đua với một `Status` báo bật, không lần nào quyết định theo dòng cũ. Đường báo về dừng 25 phút, Agent Management dừng 25 phút, đồng hồ nhảy một ngày: không báo giả; bỏ phần giữ vòng quét thì đều báo giả.
- **Gửi:** cảnh báo riêng đi ngay dù trước nó có đợt chung còn đợi 90 giây; câu của vòng 1 thì kẹt. 200 Máy vào một lô, gửi lại sau khi bị giết ra đúng lô cũ dù đợt đã có thêm Máy; 2.500 Máy trên tám kết nối gom cùng lúc không Máy nào vào hai lô.
- **Máy chưa từng có bộ nhận diện (mục 18.3):** 1 Máy tải mãi không xong thì có một cảnh báo ở giờ thứ 4; 21 Máy thì có một cảnh báo chung. Con số 4 giờ đã nằm sẵn trong hai câu lệnh từ trước khi người dùng chọn, nên chốt Q43 không đổi câu nào. Bộ thử của phần này chạy lại sau khi gộp mã của ticket 10: 127 bài đều đạt.
- **Tải, một kết nối, 10.000 Máy, commit bền.** Cần 6 ms mỗi tin trở xuống để kịp 167 `Status` mỗi giây. Mỗi Máy có 20 phiên trong `agent_session`, vì câu ở mục 20 nay tra bảng đó. Dòng cuối đo ở 2.000 Máy cuối, là đoạn chậm nhất, và **có lúc không** đạt mức đó khi máy bận. Ba lần đo, máy chung với việc khác (tải 10–38 trên 20 lõi) nên số dao động nhiều:

  | Mỗi `Status` mất | Lần 1 | Lần 2 | Lần 3 |
  | --- | --- | --- | --- |
  | Như hôm nay, chưa có phần này | 0,3 ms | 0,3 ms | 1,7 ms |
  | Có phần này, đang bật | 1,2 ms | 0,8 ms | 1,5 ms |
  | Có phần này, thiếu bộ nhận diện, chưa phát hành bản nào | 1,5 ms | 1,3 ms | 1,9 ms |
  | Có phần này, thiếu bộ nhận diện, đã có bản để giao | 1,7 ms | 4,7 ms | 1,6 ms |
  | Cả 10.000 Máy cùng đủ 15 phút | 3,4 ms | 7,4 ms | 2,9 ms |

- **Protobuf.** Hai khối ở mục 21 ghép cùng phần của 06.20 và 06.21 chưa có trong mã vào bản chép của `proto/`: `buf lint`, `buf build` và `buf breaking` so với `b8038ab6` đều đạt.

**Review vòng 3, từng dòng.** Không có lỗi mất dữ liệu, sai quyền hay kẹt:

| Dòng | Vấn đề | Xử lý | Ca |
| --- | --- | --- | --- |
| 1 | `Status` cũ còn trong hàng đợi bị coi là hiện tại: đã bật lại mà vẫn báo, hơn 20 Máy thì thành cảnh báo chung | Sửa: quãng mất kết nối luôn tạm giữ ở `away_ms`, tới khi phiên sau nói tắt đủ 45 giây (mục 20). Agent giữ nhiều nhất một `Status` chưa được Ack (mục 21.1). Đổi lại, cảnh báo sau khi nối lại muộn 45 tới 105 giây | 4, 37, 39, 48 |
| 2 | Dòng chép vào cảnh báo chung bị đếm thêm một giờ, hút Máy lẻ vào đợt cũ | Sửa khác đề xuất: không thêm cột `copied`; dòng chép giữ giờ của chính Máy đó (mục 22.1) | 42, 50 |
| 3 | `Status` giữ chỗ ở phiên cũ, lên bus ở phiên mới | Sửa khác đề xuất: so giờ nhận với lúc phiên mở, ngay trong câu ở mục 20. Không phải thêm cột vào `agent_receive_pending`, không đổi hợp đồng với Gateway | 49, 54 |
| 4 | Khôi phục database xong, vòng quét báo một đợt đã kết thúc | Sửa: `command restored` quên các đợt chưa cảnh báo (mục 20). Giới hạn còn lại ở mục 25.1 | 11, 53 |
| 5 | Số phút trong cảnh báo của vòng quét gồm cả lúc Máy không nối | Sửa khác đề xuất: để trống `bad_ms` thay cho một cột cờ, và câu dữ kiện không nêu số phút (mục 20.1, 22.2) | 33 |
| 6 | Chưa có luật cho lúc ngủ và thức dậy | Sửa: ngủ xử như dừng, thức dậy xử như khởi động (Đ22, mục 21.1) | 36, 52 |

**Tìm thêm khi sửa vòng 3:** phép đếm "quá 20 Máy" tính cả Máy mới nối lại còn chưa chắc. 30 Máy của một Agent làm sai cùng báo lỗi 40 giây lúc mở máy buổi sáng, đúng lúc một Máy bị tắt thật đủ giờ, thì ra một cảnh báo chung cho đúng một Máy. Sửa ở mục 22.1, ca 51.

**Review vòng 2, từng dòng.** Giữ nguyên chữ lúc đó; vòng 3 sửa tiếp dòng 2 (quãng đổi phiên nay luôn tạm giữ):

| Dòng | Vấn đề | Xử lý | Ca |
| --- | --- | --- | --- |
| 1 | Tắt máy bình thường có gửi `OFF`: chiều nào cũng có một cảnh báo chung cả tổ chức, số liệu 03:00 sai | Sửa hai phía. Agent giữ trạng thái trước đó lúc dừng (Đ22, mục 21.1). Server chỉ tính khi đã chắc (Đ21, mục 20), dùng chung ở vòng quét (mục 20.1), ở phép đếm Máy (mục 22.1), ở trang và Máy không đạt (mục 24) | 34, 35, 36, 38, 41, 47 |
| 2 | Nối chốc lát mỗi 14 phút thì không bao giờ bị báo | Sửa: đổi phiên mà hai đầu đều nói tắt thì cộng đủ quãng. Khi chưa chắc thì để riêng ở `away_ms` (mục 20) | 37, 39 |
| 3 | Cảnh báo riêng kẹt sau đợt chung còn đợi | Sửa câu lấy lô (mục 22.4). Câu gom không phải đổi: lựa chọn cần đổi nó đã bỏ theo Q41 | 40 |
| 4 | Phép đếm Máy bỏ sót Máy đã im lặng quá 15 phút | Sửa: bỏ điều kiện đó, thay bằng "đã chắc" (mục 22.1) | 41 |
| 5 | Đợt chung nhận Máy tới 24 giờ | Sửa: chỉ một giờ (Đ18, mục 22.1) | 9, 42 |
| 6 | Tin trống rồi mất mạng thì vòng quét bỏ qua | Sửa: `state` giữ trạng thái đã biết, thêm `blank` (mục 19, 20.1) | 43 |
| 7 | Máy chưa từng có bộ nhận diện không bao giờ được báo | Sửa: đếm riêng khi server có bản để giao (Đ19, mục 20). Bao lâu thì báo: chờ người dùng (nay là 4 giờ, Q43, mục 18.3) | 29, 44 |
| 8 | Một Gateway kẹt thì có thể báo nhầm | Giữ, ghi ở mục 25.1 | 45 |
| 9 | "Số lần" không phải số Máy | Sửa câu ở mục 22.4 và 25.1 | 46 |

**Mô hình tìm thêm khi sửa vòng 2:** cộng ngay quãng đổi phiên khi chưa chắc thì tối `OFF`, sáng `ERROR` một phút là cả tổ chức bị báo, nên mới có `away_ms`. Đếm "hai `Status`" thay vì 45 giây thì `OFF` rồi `ERROR` cách 10 giây lúc tắt máy cũng thành chắc. 20 Máy lùi về bản cũ mà vẫn nối bị đếm vào nhóm "quá 20 Máy", nên phép đếm bỏ Máy đang gửi tin trống.

**Review vòng 1, từng dòng.** Giữ nguyên chữ lúc đó; vòng 2 sửa tiếp dòng 1 (`unknown` nay là cột `blank`), dòng 3, 6 và 13:

| Dòng | Vấn đề | Xử lý | Ca |
| --- | --- | --- | --- |
| 1 | `Status` không có trường này xoá bộ đếm và dấu đã cảnh báo | Sửa: ghi `unknown`, giữ cả hai (mục 19, 20) | 1, 21, 22 |
| 2 | Máy đang nối mà ngừng báo vẫn hiện "Đang bật"; `Status` cách 181 giây không được cộng | Sửa: quá 3 phút là "Chưa biết" ở mọi nơi đọc (mục 24); cùng phiên thì cộng tối đa 3 phút (mục 20); Agent không để `Status` xếp sau telemetry (mục 21.1) | 23, 24, 25 |
| 3 | Đợt chung đã nguội hút Máy lẻ | Sửa: chỉ vào đợt khi một giờ vừa qua quá 20 Máy (mục 22.1). Sửa câu "còn tiếp diễn" (mục 22.2) | 26 |
| 4 | Máy đã cảnh báo từ lâu vẫn được đếm | Sửa (mục 22.1) | 27 |
| 5 | Email chỉ nêu một Máy cho đợt 200 Máy | Sửa: đợi 90 giây, gửi theo lô (mục 22.4) | 28 |
| 6 | `NO_CONTENT` khi chưa phát hành hoặc Máy mới cài | Sửa: chỉ đếm khi bản cài từng bật (mục 20); tiêu chí tính là đạt khi chưa phát hành gì (mục 24) | 29 |
| 7 | Cảnh báo không ghi trạng thái, lý do, số phút | Sửa: câu dữ kiện (mục 22.2) | 2, 33 |
| 8 | `ON` kèm lý do làm mất cả `Status` | Sửa ở câu SQL và ở bước làm sạch (mục 20, 21.3) | 14, 30 |
| 9 | SOC Analyst một nhóm đóng được cảnh báo chung | Giữ luật đang có, ghi ở mục 25.1 và việc mở 8 | 15 |
| 10 | Cảnh báo chung chỉ có một Máy | Giữ, ghi lý do ở mục 25.1 | 26 |
| 11 | Khôi phục database sinh cảnh báo chung thứ hai | Sửa câu ở mục 20 và ca 11 cho đúng; chấp nhận hành vi này | 11 |
| 12 | Chưa nói nhóm và tên lấy lúc nào, dòng hỏng, nhãn trên trang | Sửa (mục 22.2, 22.4, 23) | 16, 32 |
| 13 | "Số lần" cho biết tổng số Máy của mọi nhóm | Giữ, ghi ở mục 25.1 | 15 |
| 14 | Chưa đo tổng thông lượng qua một partition | Đã đo; sửa câu gộp và chỉ mục. Phút tệ nhất có thể trễ khoảng nửa phút (mục 26) | 17 |
| 15 | Máy cài lại Agent bị tính hai lần | Sửa: đếm theo Máy (mục 22.1) | 31 |
| 16 | SOC đóng cảnh báo khi Máy còn tắt thì không nhắc lại | Giữ, ghi ở mục 25.1 | 2 |

**Chưa thử:** Agent thật và `agent-sim` báo trường này, kể cả luật lúc dừng, lúc ngủ (Đ22) và luật một `Status` chưa được Ack; trang và bộ lọc; hai loại cảnh báo mới đi qua Alert Management và email; quan hệ với cảnh báo can thiệp trên lab; lệnh `command restored` thật, mới thử riêng câu SQL của nó. Cỡ bản tin 1.000 Máy và thời gian tải lần đầu là ước tính. Các ca này ở mục 27.
