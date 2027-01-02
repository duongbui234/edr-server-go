# LLD luồng 9.14 · Dashboard, Máy không đạt và số liệu theo ngày

**Trạng thái** Đã duyệt (tự duyệt, 02/01/2027), chưa có mã. Review độc lập năm vòng, mọi phát hiện đã sửa và chạy lại (mục 18.4 tới 18.8). HLD cha là [04.3 mục 9.14](../03-kien-truc-backend.md#914-dashboard-và-số-liệu-theo-ngày). Ticket 25 của [Phase 6](../../.scratch/phase-6-cap-nhat-bao-cao/spec.md), dùng cho ticket 26–29; báo cáo (ticket 30) đọc lại định nghĩa ở mục 3 và số liệu ở mục 5.

**Thay đổi 30/12/2026** Bản đầu, viết theo Q10, Q11, Q15, Q24, Q25, Q29, Q33, Q35 (người dùng, 29/12/2026) và [ADR 0020](../adr/0020-bao-cao-o-report-service-dashboard-khong-service-rieng.md). Sửa theo: tài liệu này, 04.3 v1.61, README của thư mục. Chưa sửa theo: các tài liệu ở mục 15, chờ duyệt.

**Thay đổi 30/12/2026** Sửa bản nháp theo review độc lập vòng 1 (7 dòng và 5 điểm nhẹ; bảng từng dòng ở mục 18.4). Không có quyết định mới của người dùng; mọi điểm vẫn là đề xuất của người viết, chưa chốt. (1) Số liệu theo ngày: chỉ xoá dòng cũ khi ghi lại được ngay, nên đồng hồ lùi không làm ngày nào mất số liệu. (2) "Mới chờ lâu nhất": mọi giao dịch đọc của Alert Management tắt kế hoạch dùng chung, và có thêm một index, nên Alert Management có một migration. (3) Đ3 mở rộng từ một thành ba tiêu chí và thành câu hỏi cho người dùng, với ba cách A, B, C; bản nháp quay về cách A, đúng chữ Q24. (4) Nhóm vượt trần không còn làm cả nhóm thành không đạt. (5) Xếp hạng đối tượng bỏ tài khoản hệ thống ở mọi cách viết. (6) Đánh giá của từng Máy có mốc `since`. Sửa theo: mục 1.2, 2, 3.1, 3.2, 3.4, 3.5, 4, 5.2, 5.3, 6, 6.2, 6.3, 6.4, 7, 9.1, 9.4, 13 tới 18; 04.3 mục 9.14. Chưa sửa theo: các tài liệu ở mục 15, chờ duyệt.

**Thay đổi 30/12/2026** Sửa bản nháp theo review độc lập vòng 2 (5 dòng; bảng ở mục 18.5). Không có quyết định mới của người dùng; mọi điểm vẫn là đề xuất của người viết, chưa chốt. (1) Số liệu theo ngày: mỗi lượt đánh dấu các ngày còn ở tương lai, nên đồng hồ nhảy qua nửa đêm rồi được sửa không để lại số của tối hôm trước; các giới hạn còn lại nêu ở một bảng. (2) Gói rời kho thì không Máy nào vi phạm vì nó, và gói có lại thì đếm hạn từ đầu, cho cả bộ nhận diện và phiên bản Agent; `package_catalog` thêm một cột. (3) Tiêu chí policy xét theo thứ tự lỗi hoặc quá hạn, chưa hỗ trợ, đạt, từ một mảnh nối riêng. (4) Đ3 nêu đúng giá của cách B và C. (5) "Mới chờ lâu nhất" có câu riêng khi chọn nhóm. Sửa theo: mục 1.2, 3.1, 3.2, 3.4, 3.5, 5.1, 5.2, 5.3, 6.3, 6.4, 7, 13 tới 18; 04.3 mục 9.14. Chưa sửa theo: các tài liệu ở mục 15, chờ duyệt.

**Thay đổi 30/12/2026** Theo Q45 (người dùng, 30/12/2026) và review độc lập vòng 3 (bảng ở mục 18.6). (1) **Đã chốt** cho Đ3: hạn của policy, bộ nhận diện và phiên bản Agent đếm từ lúc Máy bắt đầu đi sau, tới lần cuối server thấy Máy, không đếm lại khi có bản mới hơn. Dòng này giải quyết phần Đ3 của ba dòng trên. (2) Thêm bảng `agent_behind`, vòng quét mỗi phút, và câu ghi mốc ở ba chỗ Agent báo. "Còn nợ" xét theo tình trạng thật của Máy, không theo báo cáo "đã áp dụng". (3) Bỏ cột `package_catalog.available_since` của lần sửa trước: vòng quét đã thấy gói rời kho rồi có lại. (4) Bộ nhận diện của Máy dùng thẳng mã của ticket 16. (5) Số liệu theo ngày: một dòng ghi nhầm vào nhiều năm trước không còn làm mất số đúng; thêm giới hạn thứ năm. (6) Nói đúng mọi chỗ còn vượt 2 giây. Sửa theo: mục 1.1, 1.2, 3.1 tới 3.7, 5.2, 5.3, 5.4, 6.3, 7, 9.1, 9.4, 12 tới 18; 04.3 mục 9.14. Chưa sửa theo: các tài liệu ở mục 15, chờ duyệt.

**Thay đổi 30/12/2026** Sửa theo review độc lập vòng 4 (bảng ở mục 18.7). Không có quyết định mới của người dùng. (1) Sửa nhãn sai: Q45 chỉ chốt hai câu đầu ở mục 3.5; câu thứ ba, không đếm lúc server chặn Máy, là đề xuất của người viết. Dòng này sửa lại phần đó của dòng trên, và câu "hai cách ra như nhau" ở mục 18.6. (2) Hai câu hỏi cho người dùng, chưa chốt: bị chặn rồi mở lại, và chuyển nhóm (việc mở 7, 8). (3) Khôi phục, chuyển nhóm hay đăng ký lúc đồng hồ chạy sớm không còn làm Máy thoát việc đếm hạn: bỏ `fresh.at`, việc nào phải đếm lại thì tự xoá mốc (câu 5). Số liệu theo ngày có cùng lỗi với dấu khôi phục ở tương lai, đã sửa. (4) Hai đồng hồ lệch nhau thì vòng quét vẫn xoá mốc, chỉ không ghi mốc mới; vòng quét hỏng lâu có cách xử lý bằng tay. Sửa theo: mục 1.2, 3.2, 3.5 tới 3.7, 5.2, 5.3, 12 tới 18; 04.3 v1.61. Chưa sửa theo: các tài liệu ở mục 15, chờ duyệt.

**Thay đổi 02/01/2027** Theo Q47 và Q48 (người dùng, 02/01/2027). Dòng này giải quyết hai câu hỏi ở mục (2) của dòng trên. (1) **Đã chốt** (Q47): server chặn cập nhật thì hạn của món bị chặn đứng lại. Phần đã đếm được giữ, quãng bị chặn không đếm, và trong lúc đó Máy không hiện Không đạt vì món ấy. `agent_behind` thêm bốn cột, câu 1, 3 và 5 sửa theo; câu ở mục 3.4 không đổi. (2) **Đã chốt** (Q48): chuyển nhóm giữ mốc của món còn nợ. Bỏ câu 5 ở chỗ chuyển nhóm, câu 5 chỉ còn cho `command restored`. (3) Thêm cách xử lý khi vòng quét hỏng đúng lúc server bắt đầu chặn. (4) Một đề xuất mới, chưa chốt: Máy lên được bản trước trong lúc bản đang phát hành tạm dừng thì hạn đứng lại, chưa coi là đi kịp (việc mở 9). Sửa theo: mục 1.1, 1.2, 3.1, 3.2, 3.5 tới 3.7, 7, 9.1, 12 tới 18; 04.3 mục 9.14. Chưa sửa theo: các tài liệu ở mục 15, chờ duyệt.

**Thay đổi 02/01/2027** (tự duyệt, 02/01/2027) Sửa theo review độc lập vòng 5 (bảng ở mục 18.8). Không có quyết định mới của người dùng. (1) Lỗi nạp cũ chỉ còn tính khi Máy đang chạy bản **thấp hơn** bản để so. Lỗi này nằm trong mã của ticket 16, không chỉ ở tài liệu: hôm nay trang Máy có thể ghi sai "Không nạp được bản mới". Ticket 26 sửa mã. (2) Máy thử vẫn được giao bản đang thử trong lúc bản phát hành tạm dừng thì hạn vẫn chạy. (3) Máy được Thử lại riêng trong lúc phiên bản đang ngừng, rồi hỏng lần nữa, thì lại đứng chờ như các Máy hỏng khác. (4) Câu chạy tay cho quãng bị chặn trừ cả phần đã giữ, và nhận thêm một tham số. (5) Mọi câu chạy tay khoá Máy trước, nên chạy được khi vòng quét đang hoạt động. (6) Việc mở 9 đã chốt: Máy lên được bản trước thì hạn đứng lại rồi đếm tiếp; dòng này giải quyết mục (4) của dòng trên. Sửa theo: mục 3.2, 3.3, 3.5, 3.7, 13, 14, 16, 17, 18; [06.20 mục 28](20-update-service.md#28-bộ-nhận-diện-của-từng-máy-và-phần-cho-dashboard). Chưa sửa theo: mã của `contentStateJoin` (ticket 26), các tài liệu ở mục 15.

**Thay đổi 02/01/2027** (tự duyệt, 02/01/2027) **Duyệt LLD.** Đ1, Đ2, Đ4 tới Đ11 thành `Đã chốt`; Đ3 người dùng đã chốt từ trước (Q45). Dòng này giải quyết "chờ duyệt" của các dòng trên. Sửa theo: mục 1.2, 15, 16, và các tài liệu ở mục 15. Chưa sửa theo: phần phải đi cùng mã, mục 15 ghi ticket nào sửa.

## 1. Mục tiêu và ranh giới

Người quản lý mở một trang và trả lời được ngay: bao nhiêu Máy đang được bảo vệ đúng quy định, Máy nào chưa và vì sao, thứ gì đang lan, việc nào bị bỏ quên.

| Phần | Người dùng làm được gì | Mục | Ticket |
| --- | --- | --- | --- |
| Máy đạt, không đạt, chưa biết | Lọc trang Máy theo từng tiêu chí, chỉnh mốc thời gian | 3, 8 | 26 |
| Khối Tình trạng bảo vệ, khối Cài đặt Agent | Đếm Máy, bấm vào số thì mở đúng danh sách | 4, 7 | 27 |
| Khối Đối tượng nguy hại, khối Tình hình xử lý | Thấy thứ gì ở nhiều Máy nhất, cảnh báo nào chờ lâu nhất | 6, 7 | 28 |
| Xu hướng | Xem 30 ngày qua tốt lên hay xấu đi | 5 | 29 |

Phần dễ sai nhất là **một Máy được đếm khác nhau ở hai chỗ**: dashboard nói 41 Máy không đạt mà danh sách mở ra 38. Vì vậy sáu tiêu chí chỉ viết một lần (mục 3), và mỗi con số có sẵn bộ lọc của nó (mục 7). Phần dễ sai thứ hai là số liệu 03:00: ghi hai lần, ghi nhầm ngày, hoặc hiện ngày thiếu thành số 0 (mục 5).

Không có container, topic hay kho mới. Ngoài phạm vi: mẫu báo cáo và tệp PDF, CSV (ticket 30–34); dashboard tự sắp xếp hay chọn khối; tính lại số liệu của ngày đã qua; gửi cảnh báo khi số Máy không đạt tăng.

### 1.1 Đã chốt

**Đã chốt** (người dùng, 29/12/2026; riêng Q45 ngày 30/12/2026, Q47 và Q48 ngày 02/01/2027).

| Q | Nội dung dùng ở đây | Mục |
| --- | --- | --- |
| 10 | Một dashboard chung cho ba vai trò, lọc theo nhóm và khoảng thời gian, bấm vào số thì mở danh sách đã lọc. Trang mở đầu vẫn là Cảnh báo | 7, 11 |
| 11 | Mỗi ngày ghi một lần số Máy theo từng tình trạng của mỗi nhóm, giữ 365 ngày | 5 |
| 15 | Mỗi service tự đếm phần của mình; không có service dashboard | 4, 6 |
| 24 | Sáu tiêu chí và mốc của chúng; Administrator chỉnh, dùng chung cả tổ chức; thiếu tin thì là chưa biết | 3, 8 |
| 25 | 10 đối tượng ở nhiều Máy nhất trong khoảng đang chọn, bỏ cảnh báo đã đánh dấu sai | 6.2 |
| 29 | Số liệu theo ngày tính theo cây nhóm của đúng ngày đó, dời hay xoá nhóm không đổi số cũ | 5 |
| 33 | Chỉ đếm Máy còn Agent hiện hành; ghi lúc 03:00; mặc định 24 giờ, chọn được 7 và 30 ngày; làm mới mỗi phút | 4, 5, 11 |
| 35 | 10.000 Máy, 1 triệu cảnh báo: p95 trong 2 giây; tắt một service chỉ mất khối của nó | 12, 18 |
| 45 | Hạn của policy, bộ nhận diện, phiên bản Agent đếm từ lúc Máy bắt đầu đi sau, tới lần cuối server thấy Máy; có bản mới hơn thì không đếm lại. Máy vừa nối lại sau lâu ngày thì không đạt tới khi cập nhật xong | 3.5 tới 3.7 |
| 47 | Server chặn cập nhật thì hạn của món bị chặn đứng lại: phần đã đếm được giữ, quãng bị chặn không đếm. Máy tạm không hiện Không đạt vì món đó, kể cả khi đã quá hạn từ trước; hết chặn thì hiện lại ngay | 3.5 tới 3.7 |
| 48 | Chuyển Máy sang nhóm khác: món còn nợ giữ nguyên mốc, chỉ món mới phát sinh đếm từ đầu | 3.5 tới 3.7 |

### 1.2 Các điểm duyệt cùng LLD

Đ1, Đ2 và Đ4 tới Đ11: **Đã chốt** (tự duyệt, 02/01/2027). Đ3 là câu hỏi cho người dùng: **Đã chốt** (người dùng, 30/12/2026, Q45).

| # | Quyết định | Nếu không theo |
| --- | --- | --- |
| Đ1 | Tính sáu tiêu chí ngay lúc đọc, từ một chuỗi phép nối SQL. Không lưu kết quả của từng Máy, không có bộ nhớ đệm (mục 3) | Lưu kết quả thì phải cập nhật khi thời gian trôi qua, không chỉ khi Máy có tin: Máy im lặng tới ngày thứ bảy không sinh sự kiện nào. Đổi một mốc phải ghi lại 10.000 dòng. Đo được 0,3 giây cho 10.000 Máy nên chưa cần đổi lấy hai rủi ro đó |
| Đ2 | Không chê Máy về việc server đang không cho nó làm. Lúc server **chặn cập nhật** thì hạn đứng lại, theo Q47 (người dùng, 02/01/2027): phiên bản Agent đang bị ngừng, bộ nhận diện đang tạm dừng, gói của một trong hai rời kho, đang khoá sau khi khôi phục (mục 3.5). Phần LLD này chốt thêm: nhóm vượt trần 500 mục thì server không giao danh sách mới, nên Máy chỉ bị so với danh sách server đang giữ cho nó | Administrator ngừng một bản lỗi thì bảy ngày sau cả tổ chức thành không đạt, vì một quyết định đúng |
| Đ3 | **Đã chốt** (người dùng, 30/12/2026, Q45). Có bản mới trong lúc Máy còn chưa lên được bản cũ thì hạn đếm tiếp từ lần đầu Máy đi sau, và chỉ đếm tới lần cuối server thấy Máy. Giá: một bảng, một vòng quét mỗi phút, và một câu ghi ở ba chỗ Agent báo (mục 3.6) | Đếm từ bản mới nhất thì Máy hỏng bộ cập nhật cả tháng vẫn "Đạt", nếu ngày nào server cũng giao bản mới |
| Đ4 | Lưu số **riêng** của từng nhóm kèm đường đi từ gốc tới nhóm trong đúng ngày đó; số gồm nhóm con được cộng lúc đọc (mục 5.1). Spec viết "cả số riêng và số gồm nhóm con"; cách này trả lời được cả hai | Lưu hai số thì người chỉ được cấp vài nhóm con vẫn không dùng được số gộp sẵn, vì số đó có cả nhóm họ không được xem |
| Đ5 | Đồng hồ sai làm sinh một dòng ở ngày tương lai thì trang không hiện nó, lượt ghi kế tiếp đánh dấu nó, và 03:00 của ngày ấy nó được thay. Chỉ xoá khi ghi lại được ngay, nên không ngày nào đã có số mà thành trống. Chỉ có một đồng hồ thì có lúc không phân biệt được dòng giả với dòng thật: khi đó số của ngày ấy lệch nhiều nhất bằng quãng đồng hồ sai (năm giới hạn ở mục 5.3). Không ai phải xoá tay | Đồng hồ nhảy tới một lần là một ngày trong tương lai mang số cũ mãi, hoặc phải có người xoá tay trong database |
| Đ6 | Bốn tuyến REST, trình duyệt gọi song song. Hai khối về Máy dùng chung một lần đếm (mục 9.3) | Một tuyến gom cả bốn thì khối chậm nhất giữ cả trang, hoặc phải trả nửa kết quả trong một phản hồi 200 |
| Đ7 | Hai khối về cảnh báo và trang Cảnh báo bung nhóm bằng bản chép cây nhóm có sẵn ở Alert Management, không hỏi Agent Management (mục 6.1). Nhóm vừa tạo hay vừa dời có hiệu lực ở đây sau tối đa 10 giây | Agent Management dừng thì hai khối này cũng mất khi đang chọn nhóm, trái Q35 |
| Đ8 | Xếp hạng đối tượng chỉ gồm mã băm, địa chỉ IP và tài khoản; bỏ tên tệp, đường dẫn, ba tài khoản hệ thống của Windows ở mọi cách viết, và địa chỉ chỉ chính máy đó như `127.0.0.1` (mục 6.2) | `svchost.exe`, `C:\Windows\System32\…` và `NT AUTHORITY\SYSTEM` luôn đứng đầu, vì Máy nào cũng có |
| Đ9 | Xếp hạng đọc tối đa 100.000 cảnh báo mới nhất trong khoảng. Nhiều hơn thì khối tự rút ngắn khoảng và ghi rõ "từ 14:20 ngày 12/01" (mục 6.2) | 541.000 cảnh báo trong 30 ngày thì câu đếm mất 5 giây rồi bị huỷ, đúng lúc tổ chức đang có chuyện |
| Đ10 | Danh sách "Mới chờ lâu nhất" không theo khoảng đang chọn, chỉ theo nhóm (mục 6.3) | Chọn 24 giờ thì cảnh báo bị quên 20 ngày biến mất khỏi đúng chỗ dùng để tìm nó |
| Đ11 | Mỗi service chạy tối đa hai câu đếm dashboard cùng lúc, còn lại xếp hàng (mục 13) | Mỗi service có 10 kết nối tới PostgreSQL. Mười người cùng mở dashboard là đủ chặn việc nhận tin của Agent |

## 2. Ví dụ xuyên suốt

Ngày 14/01, giờ Việt Nam. Tổ chức có nhóm "Kế toán" (20 Máy) với nhóm con "Kho" (6 Máy). Mốc đang dùng là mốc mặc định ở Q24.

1. 09:00 `quantri` mở **Dashboard**. Khối Tình trạng bảo vệ, số liệu lúc 09:00:12: 26 Máy, 21 đạt, 3 không đạt, 2 chưa biết.
2. Ba Máy không đạt: KT-05 bị tắt lớp bảo vệ từ 08:40; KT-07 không thấy từ 06/01, lần quét gần nhất là 05/12; KT-09 online mà lần quét gần nhất đã 35 ngày. KT-07 bị tính ở cả hai tiêu chí Kết nối và Quét: tổng của sáu số vi phạm có thể lớn hơn số Máy không đạt, và khối ghi rõ điều đó. Từ 01/01 server không giao policy, bộ nhận diện hay phiên bản nào mới; có giao thì xem mục 3.5.
3. `quantri` bấm vào số 2 ở dòng Quét. Trang Máy mở với bộ lọc "Không đạt: Quét", đúng hai dòng: KT-07, KT-09.
4. Hai Máy chưa biết là KHO-01 và KHO-02: Agent bản cũ, không báo lớp bảo vệ. Chúng không bị gọi là không đạt.
5. `quantri` mở **Mốc đánh giá Máy**, đổi "không thấy Agent quá" từ 7 thành 14 ngày. Lần làm mới sau, tiêu chí kết nối còn 0 Máy. KT-07 vẫn không đạt vì quá hạn quét.
6. `an` là SOC Analyst, chỉ được cấp nhóm "Kế toán", không được cấp "Kho". `an` thấy 20 Máy: 17 đạt, 3 không đạt. Không có gì cho `an` biết "Kho" có 6 Máy.
7. 11:00 người vận hành dừng Agent Management để nâng cấp. Hai khối về Máy và xu hướng ghi "Chưa đọc được. Thử lại sau". Hai khối về cảnh báo vẫn hiện, kể cả khi đang chọn nhóm "Kế toán".
8. Khối Đối tượng nguy hại, 7 ngày: mã băm `9f86…` ở 12 Máy, 40 cảnh báo. Bấm vào thì trang Cảnh báo mở đúng 40 cảnh báo đó.
9. 03:00 ngày 15/01 máy chủ đang tắt để bảo trì, 07:30 chạy lại. 07:31 số liệu của ngày 15/01 được ghi, biểu đồ nói rõ "ghi lúc 07:31". Ngày 11/01 máy chủ tắt cả ngày: cột ngày đó để trống, có chữ "Không có số liệu".
10. 10:00 ngày 16/01 nhóm "Kho" được dời sang "Hậu cần". Xu hướng của "Kế toán" từ 15/01 về trước vẫn gồm 6 Máy của "Kho".

## 3. Sáu tiêu chí

### 3.1 Bảng kết quả

Mỗi tiêu chí cho `ok` (đạt), `violated` (vi phạm) hoặc `unknown` (chưa biết). Máy là **không đạt** khi có một tiêu chí vi phạm; không có vi phạm mà có tiêu chí chưa biết thì là **chưa biết**; còn lại là **đạt**. Máy vừa vi phạm vừa chưa biết là không đạt, và vẫn được đếm ở cả hai dòng tiêu chí.

| Tiêu chí | Vi phạm khi | Chưa biết khi | Mốc, giới hạn chỉnh |
| --- | --- | --- | --- |
| `protection` Lớp bảo vệ | Bị tắt hoặc lỗi, theo bảng ở [LLD 9.4 mục 24](09-04-ket-qua-bao-ve-tai-may.md#24-trang-bộ-lọc-quyền-máy-không-đạt) | Agent không báo, hoặc đang nối mà quá 3 phút không báo | Không có |
| `connection` Kết nối | Không thấy Agent quá mốc. Chưa mở phiên nào thì đếm từ lúc đăng ký | Không bao giờ | 7 ngày, 1–90 |
| `policy` Policy | Áp dụng lỗi, hoặc còn mục chưa áp quá mốc (mục 3.5) | Agent chưa hỗ trợ một mục có nội dung, dù các mục khác ra sao | 24 giờ, 1–720 |
| `content` Bộ nhận diện | Chưa lên bản để so quá mốc (mục 3.5), gồm cả Máy nạp lỗi và Máy đang giữ bản đã bị rút | Agent chưa hỗ trợ hoặc chưa báo | 3 ngày, 1–30 |
| `agent_version` Phiên bản Agent | Dưới đích của nhóm quá mốc (mục 3.5), gồm cả Máy nâng cấp lỗi | Agent chưa hỗ trợ | 7 ngày, 1–90 |
| `scan` Quét | Lần quét gần nhất đã quá mốc. Chưa quét lần nào thì đếm từ lúc đăng ký | Agent chưa hỗ trợ lệnh quét và chưa từng báo lần quét nào | 30 ngày, 1–365 |

Không áp dụng thì là đạt: nhóm không đặt phiên bản đích, tổ chức chưa phát hành bộ nhận diện nào, Máy chạy phiên bản cao hơn đích, nhóm vượt trần mà Máy đã áp đúng danh sách server đang giữ cho nó. Lúc server đang chặn cập nhật thì bộ nhận diện hay phiên bản Agent cũng là đạt, dù Máy đã quá hạn từ trước (Q47, mục 3.5).

Ở mỗi tiêu chí, xét vi phạm trước, chưa biết sau, còn lại là đạt. Ví dụ Agent bản cũ không khai mục chặn ứng dụng, và lịch quét vừa đổi một giờ trước: chưa quá hạn mục nào, nhưng server không biết Máy có chặn được ứng dụng không, nên là chưa biết. Lịch quét quá 24 giờ mà chưa áp thì là vi phạm.

### 3.2 Một chuỗi phép nối cho mọi nơi dùng

Định nghĩa là một hằng SQL trong Agent Management, nối theo đúng thứ tự dưới đây. Dashboard, bộ lọc và cột của trang Máy, số liệu theo ngày, và danh sách Máy mà Report Service sẽ đọc đều ghép hằng này. Không nơi nào viết lại một tiêu chí bằng Go, TypeScript hay một câu SQL khác.

| Thứ tự | Mảnh | Nguồn |
| --- | --- | --- |
| 1 | `presence_clock`, phiên và chứng chỉ (`s`, `c`, `state`) | `machinePresenceClock`, `machineConnectionJoin` đang có |
| 2 | Policy (`ps`, `held`, `duty`) | `machinePolicyJoin` đang có, giữ nguyên; nối tiếp `policyDutyJoin` ở mục 3.4 |
| 3 | Phiên bản Agent (`vt`, `va`, `vp`, `vh`, `up`) | `upgradeStateJoin` đang có ([06.21 mục 5.2](21-nang-cap-agent.md#52-trạng-thái-hiện-trên-trang)) |
| 4 | Gói bộ nhận diện server đang giao (`cre`, `cpr`, `cpick`, `cc`) | `contentTargetJoin` của ticket 16 ([06.20 mục 23.2](20-update-service.md)) |
| 5 | Bộ nhận diện của Máy (`cs`, `cref`, `clag`, `cstate`) | `contentStateJoin` của ticket 16 (mục 3.3) |
| 6 | Việc Máy còn nợ và nợ từ lúc nào (`behind`, `seen`, `standing`, `thaw`, `owed`) | `owedJoin` ở mục 3.5 |
| 7 | Lớp bảo vệ (`p`, `protection`) | LLD 9.4 mục 24 |
| 8 | Sáu tiêu chí (`since`, `rule`, `verdict`) | Mục 3.4 |

Câu ghi mốc ở mục 3.6 chỉ nối mảnh 1 tới 6. Câu nào đọc `machineColumns` (danh sách và chi tiết Máy) thì nối thêm `upgradeRetryJoin` sau mảnh 3 (từ ticket 12, các cột đó đọc `vr.pending`) và phép nối `cf` ở cuối `contentMachineJoin` sau mảnh 5 (từ ticket 16, lỗi của gói đang giao). Câu đếm và câu ghi số liệu không cần chúng.

Hai quy tắc bắt buộc với mọi câu dùng chuỗi này:

- **Một mốc giờ.** Mọi phép so dùng `presence_clock.as_of`, là một giá trị truyền vào, không gọi `now()` ở từng tiêu chí. Khối trên trang ghi đúng giờ này.
- **Tắt JIT và kế hoạch dùng chung** trong giao dịch đọc: `SET LOCAL jit = off` và `SET LOCAL plan_cache_mode = force_custom_plan`. JIT là việc PostgreSQL dịch câu truy vấn ra mã máy trước khi chạy. Câu này có hàng trăm biểu thức, nên để JIT như mặc định thì mất 2,7 giây, tắt đi còn 0,3 giây (mục 18.2).

### 3.3 Đoạn bộ nhận diện: dùng mã của ticket 16

`content_target.go` của ticket 16 đã có hai mảnh cần dùng: `contentTargetJoin` (server đang giao cho Máy gói nào, [06.20 mục 23.2](20-update-service.md#232-máy-này-phải-dùng-bản-nào)) và `contentStateJoin` (bộ nhận diện của Máy ra sao, [06.20 mục 28](20-update-service.md#28-bộ-nhận-diện-của-từng-máy-và-phần-cho-dashboard)). Chuỗi ghép đúng hai hằng đó, không chép lại.

- `ListMachines` cũng đã nối chúng cho cột bộ nhận diện. Câu của trang Máy chỉ được nối **một lần**: bí danh `cs`, `cl`, `cc` có hai lần thì PostgreSQL báo trùng tên.
- Ticket 26 bỏ `clate.overdue` khỏi `contentStateJoin`. Đó là phép so 3 ngày đếm từ bản mới nhất, trái Q45. `MachineContent.overdue` lấy từ `rule.content = 'violated'` (mục 3.4), để cột trên trang và tiêu chí không nói khác nhau.
- **Ticket 26 sửa một lỗi có sẵn trong `contentStateJoin`**: dòng `failed` phải so phiên bản, như khối SQL ở [06.20 mục 28](20-update-service.md#28-bộ-nhận-diện-của-từng-máy-và-phần-cho-dashboard). Hôm nay mã coi mọi lỗi nạp của bản để so là `failed`, kể cả khi Máy đã chạy tốt một bản cao hơn. Ví dụ Máy hỏng 4.0.0, rồi chạy tốt 5.0.0. Tạm dừng 5.0.0 thì bản để so lùi về 4.0.0, và trang ghi "Không nạp được bản mới" cho một Máy khoẻ. Với tiêu chí ở đây, Máy đó còn thành không đạt sau 3 ngày. Mọi bài ở mục 18 chạy trên câu đã sửa.

### 3.4 Sáu tiêu chí

Tiêu chí policy không dùng được `ps` đang có, vì hai lý do:

- Nhóm **vượt trần** thì server giữ danh sách cũ, không giao danh sách mới, và mọi Máy của nhóm hiện "Đang chờ" dù đã áp đúng thứ được giao (LLD 9.4 mục 4.4). Đếm hạn theo trạng thái đó thì 24 giờ sau cả nhóm không đạt vì một việc Máy không làm được, trái Đ2.
- `ps.policy_state` là **một** chữ cho bốn mục, và "Đang chờ" đứng trước "Chưa hỗ trợ". Mục này đang chờ thì che mất việc Agent không hỗ trợ mục kia.

Vì vậy thêm một mảnh, nối ngay sau `machinePolicyJoin`. `machinePolicyJoin`, trạng thái policy và dấu "chậm" trên trang giữ nguyên:

```go
// policyDutyJoin trả lời "Máy đã làm theo policy tới đâu", so với đúng thứ server đang giữ cho Máy. Chỉ chuỗi ở mục 3.2 dùng nó.
//   - held: trạng thái của bốn mục, vẫn bằng sectionState đang có nhưng truyền "false" vào chỗ vượt trần. Nhờ vậy ở nhóm vượt trần vẫn biết Máy
//     đã áp, đang lỗi hay không hỗ trợ bản cũ mà server giữ.
//   - duty.failed: có mục áp dụng lỗi. duty.unsupported: có mục mà Agent không khai và mục đó có nội dung.
var policyDutyJoin = `
	CROSS JOIN LATERAL (SELECT ` + eachSource(", ", func(s policySource) string {
	return sectionState(`'`+s.section+`'`, s.digest, "false", "p_"+s.alias) + ` AS ` + s.alias
}) + ` OFFSET 0) AS held
	CROSS JOIN LATERAL (SELECT 'failed' IN (` + heldStates + `) AS failed, 'unsupported' IN (` + heldStates + `) AS unsupported) AS duty`

// heldStates liệt kê trạng thái của bốn mục trong held.
var heldStates = eachSource(", ", func(s policySource) string { return "held." + s.alias })
```

```sql
-- Nối cuối chuỗi. Định nghĩa duy nhất của Máy đạt, không đạt, chưa biết (Q24, Q45). k là các mốc đang dùng.
LEFT JOIN agent_last_scan ls ON ls.agent_id = a.agent_id -- Lần quét gần nhất Agent đã báo.
CROSS JOIN compliance_threshold k -- Bảng một dòng (mục 8). Lúc ghi số liệu theo ngày thì thay bằng dòng compliance_day vừa ghi (mục 5.2), cùng tên cột.
-- Mỗi tiêu chí đếm từ lúc nào. Trang Máy cũng hiện các mốc này.
CROSS JOIN LATERAL (SELECT
  p.state_since AS protection, -- Tiêu chí này không có hạn; mốc chỉ để trang ghi "bị tắt từ 08:40".
  COALESCE(s.last_seen_at, s.opened_at, a.enrolled_at) AS connection, -- Máy chưa mở phiên nào không có dòng s: đếm từ lúc đăng ký.
  -- Ba mốc dưới do owedJoin tính (mục 3.5); NULL là Máy không nợ gì, hoặc server đang chặn món đó. Policy lấy mục nợ lâu nhất trong bốn mục; LEAST bỏ qua NULL.
  LEAST(owed.scan_schedule, owed.scan_exclusions, owed.app_blocks, owed.file_exceptions) AS policy,
  owed.content AS content,
  owed.agent_version AS agent_version,
  GREATEST(ls.finished_at, a.enrolled_at) AS scan -- Chưa quét lần nào thì đếm từ lúc đăng ký.
  OFFSET 0 -- Rào, như ở rule bên dưới.
) AS since
CROSS JOIN LATERAL (SELECT
  CASE WHEN protection.state = 'on' THEN 'ok'
       WHEN protection.state = 'unknown' THEN 'unknown'
       WHEN protection.state = 'error' AND p.reason = 'no_content' AND cstate.state = 'none' THEN 'ok' -- Chưa phát hành bộ nhận diện nào: thiếu nó không phải lỗi của Máy.
       ELSE 'violated' END AS protection,
  CASE WHEN presence_clock.as_of > since.connection + make_interval(days => k.connection_days) THEN 'violated' ELSE 'ok' END AS connection,
  -- Ba tiêu chí dưới đếm tới owed.upto, lần cuối server thấy Máy. Không nợ thì since là NULL, phép so ra NULL và đi tiếp xuống dưới.
  CASE WHEN duty.failed OR owed.upto > since.policy + make_interval(hours => k.policy_hours) THEN 'violated'
       WHEN duty.unsupported THEN 'unknown' ELSE 'ok' END AS policy,
  CASE WHEN cstate.state IN ('unsupported', 'unknown') THEN 'unknown'
       WHEN owed.upto > since.content + make_interval(days => k.content_days) THEN 'violated' ELSE 'ok' END AS content,
  CASE WHEN up.state = 'unsupported' THEN 'unknown'
       WHEN owed.upto > since.agent_version + make_interval(days => k.agent_version_days) THEN 'violated' ELSE 'ok' END AS agent_version,
  CASE WHEN ls.agent_id IS NULL AND NOT 1 = ANY(a.supported_commands) THEN 'unknown' -- 1 là lệnh quét. Agent cũ không báo lần quét nào.
       WHEN presence_clock.as_of > since.scan + make_interval(days => k.scan_days) THEN 'violated' ELSE 'ok' END AS scan
  OFFSET 0 -- Rào: mỗi tiêu chí tính một lần cho mỗi Máy, dù bên ngoài đọc nó mười lần.
) AS rule
CROSS JOIN LATERAL (SELECT CASE
  WHEN 'violated' IN (rule.protection, rule.connection, rule.policy, rule.content, rule.agent_version, rule.scan) THEN 'violated'
  WHEN 'unknown' IN (rule.protection, rule.connection, rule.policy, rule.content, rule.agent_version, rule.scan) THEN 'unknown'
  ELSE 'ok' END AS result
) AS verdict
```

- **Bỏ `OFFSET 0` là câu đếm chậm bốn lần** mà không test đúng sai nào bắt được. Chú thích ở mã phải nói vậy, và bài đo ở mục 14 có trần thời gian.
- Máy chưa có bộ nhận diện nào mà gói lại không còn trong kho thì vẫn không đạt ở **Lớp bảo vệ** (`no_content`). Tiêu chí đó nói tình trạng thật của Máy lúc này, không đếm hạn: Máy đang không có gì để phát hiện mã độc, và người trực phải thấy.
- Quét dùng `finished_at` là giờ Máy, kẹp không vượt giờ server nhận. Đây cũng là giờ trang Máy đang hiện, nên hai chỗ không cãi nhau. Đồng hồ Máy chạy chậm 40 ngày thì tiêu chí quét sai; Máy đó đã có dấu lệch đồng hồ ở trang Tình trạng thu thập.

### 3.5 Máy nợ gì, từ lúc nào

Policy, bộ nhận diện và phiên bản Agent có cùng một dạng: server giao một thứ xuống, và Máy có hạn để lên. LLD này gọi thứ Máy chưa lên được là một **món nợ**. Máy có tối đa sáu món: bốn mục policy, bộ nhận diện, phiên bản Agent. Từ đây tới hết mục 3.7, **mốc** là giờ Máy bắt đầu nợ một món; 24 giờ, 3 ngày, 7 ngày gọi là **hạn**, và Administrator chỉnh chúng ở trang Mốc đánh giá Máy (mục 8). Hạn đếm theo ba câu, **đã chốt** (người dùng, 30/12/2026, Q45 cho hai câu đầu; 02/01/2027, Q47 cho câu 3):

1. **Từ lúc Máy bắt đầu đi sau.** Có bản mới hơn trong lúc đó thì không đếm lại.
2. **Tới lần cuối server thấy Máy**, không phải tới bây giờ. Máy đang bật mà kẹt thì bị tính; Máy tắt thì đồng hồ đứng lại.
3. **Đứng lại trong lúc server chặn cập nhật.** Bốn thứ chặn được: ngừng phiên bản Agent, khoá nâng cấp sau khi khôi phục, tạm dừng bộ nhận diện, gói rời kho. Phần đã đếm trước lúc chặn được giữ, quãng bị chặn không đếm. Trong lúc đó Máy không hiện Không đạt vì món bị chặn, kể cả khi nó đã quá hạn từ trước; hết chặn là hiện lại ngay. Câu này chỉ dùng cho bộ nhận diện và phiên bản Agent: policy không có lúc nào bị chặn.

| # | Tình huống, với hạn mặc định | Kết quả |
| --- | --- | --- |
| 1 | Máy online, bộ cập nhật hỏng; ngày nào cũng có bộ nhận diện mới | Không đạt sau 3 ngày |
| 2 | Máy online, 10 ngày chưa áp danh sách chặn; một giờ trước có người sửa danh sách | Không đạt |
| 3 | Máy online, nhận mọi phiên bản đích nhưng 30 ngày không nâng được; hôm qua đổi đích từ 1.0.1 thành 1.0.2 | Không đạt |
| 4 | Máy tắt 6 ngày vì nghỉ phép; ngày nào cũng có bộ nhận diện mới | Đạt |
| 5 | Máy đó vừa bật lại, đang tải | Không đạt tới khi tải xong, rồi đạt |
| 6 | Policy mới chiều thứ Sáu, Máy tắt từ trước đó tới sáng thứ Hai | Đạt; bật lên thì không đạt tới khi áp xong |
| 7 | Máy kẹt 5 ngày rồi tắt | Vẫn không đạt: lần cuối server thấy thì nó đã quá hạn |
| 8 | Máy online, kẹt dưới phiên bản đích 5 ngày; phiên bản bị ngừng 10 ngày rồi Chạy tiếp | Đạt trong 10 ngày đó; không đạt sau 2 ngày nữa |
| 9 | Máy kẹt 10 ngày, đang không đạt; phiên bản bị ngừng một giờ rồi Chạy tiếp | Đạt trong một giờ đó, rồi không đạt ngay |
| 10 | Máy kẹt 10 ngày rồi tắt; trong lúc tắt, phiên bản bị ngừng 10 ngày rồi Chạy tiếp | Vẫn không đạt: đã đếm được 10 ngày |
| 11 | Máy kẹt 5 ngày ở nhóm này rồi được chuyển sang nhóm khác, vẫn dưới đích của nhóm mới | Không đạt sau 2 ngày nữa (Q48) |

Dòng 5 và 6 là **hệ quả người dùng đã chấp nhận** cùng Q45: sáng đầu tuần có một nhịp không đạt ngắn khi các Máy bật lên và đang tải. Số liệu ghi lúc 03:00 ít khi dính nhịp này. Máy tắt lâu đã có tiêu chí Kết nối lo, sau 7 ngày.

Hai cách đã bỏ. Đếm từ bản **mới nhất** (đúng chữ Q24) thì mỗi lần giao bản mới, đồng hồ của mọi Máy chạy lại từ đầu, nên Máy online kẹt cập nhật cả tháng vẫn đạt. Đếm từ lúc đi sau **tới bây giờ** thì mỗi kỳ nghỉ là một đợt không đạt hàng loạt.

**Phải lưu mốc.** Database chỉ giữ lần giao **cuối** (`changed_at`, `decided_at`, `effective_from`), và `FetchPolicy` xoá `applied_digest` mỗi lần gửi. Có bản mới là không còn cách nào biết Máy đã đi sau từ trước đó. Vì vậy một vòng quét mỗi phút ghi vào bảng `agent_behind`: lượt đầu tiên thấy Máy nợ một món thì ghi giờ của lượt đó, và giữ tới khi Máy hết nợ. Mốc trễ nhiều nhất một phút, có lợi cho Máy. Chỉ một việc dời mốc: một quãng bị chặn vừa kết thúc.

**Hạn đứng lại như thế nào.** Mỗi món bị chặn được có thêm hai cột: `_blocked_at` là lúc vòng quét bắt đầu thấy server chặn, `_kept` là phần đã đếm tới lúc đó.

1. Lượt quét đầu tiên thấy món nợ đang bị chặn thì ghi `_blocked_at`. Từ đó tới khi hết chặn không phải ghi gì thêm.
2. Hết chặn thì mốc được dời tới sau đúng bằng quãng bị chặn, nên quãng đó không nằm trong số ngày đếm. Cùng lúc, `_kept` nhận phần đã đếm trước khi chặn.
3. Thời gian đã đếm là **số lớn hơn** trong hai số: từ mốc đã dời tới lần cuối thấy Máy, và `_kept`.

Cần bước 3 vì Máy có thể đang tắt. Ví dụ Máy bắt đầu đi sau ngày 1, tắt ngày 11, phiên bản bị ngừng từ ngày 20 tới ngày 30:

| Lúc đọc | Mốc đã lưu hoặc đã dời | Lần cuối thấy Máy | Từ mốc tới đó | `_kept` | Đã đếm |
| --- | --- | --- | --- | --- | --- |
| Ngày 15, chưa bị chặn | Ngày 1 | Ngày 11 | 10 ngày | — | 10 ngày |
| Ngày 25, đang bị chặn | Ngày 1 | Ngày 11 | — | — | Đứng lại, Đạt |
| Ngày 30, vừa hết chặn, Máy vẫn tắt | Ngày 11 | Ngày 11 | 0 | 10 ngày | 10 ngày |
| Ngày 32, Máy vừa bật | Ngày 11 | Ngày 32 | 21 ngày | 10 ngày | 21 ngày |

Chỉ dời mốc thì ở dòng thứ ba Máy thành nợ 0 ngày và đạt. Dòng cuối là 31 ngày kể từ ngày 1, trừ 10 ngày bị chặn; quãng Máy tắt được tính khi nó bật lại, như dòng 5 của bảng trên. Chỗ đọc tự tính bước 2 và 3, nên hết chặn là kết quả đổi ngay, không đợi lượt quét. Chặn nhiều lần thì các bước lặp lại.

**Bị chặn hay hết nợ.** Hai việc trông giống nhau, vì cả hai lúc server đều không giao gì. Hết nợ thì xoá cả ba cột ngay, kể cả trong lúc đang chặn. Phân biệt bằng cách so Máy với bản nó phải lên, không bằng việc server có giao hay không:

- **Phiên bản Agent.** Ngừng, khoá hay gói rời kho đều không đụng tới phiên bản đích của nhóm, nên luôn còn đích để so. Dưới đích là bị chặn. Bỏ đích, đổi đích về bản đang chạy, hay Máy đã lên tới đích là hết nợ.
- **Bộ nhận diện.** Bản đang phát hành vẫn còn trong `content_release` khi nó tạm dừng hay mất gói, nên vẫn còn bản để so. Có bản trước thì câu của ticket 16 so Máy với **bản trước** trong lúc tạm dừng. Vì vậy điều kiện bị chặn có thêm một vế so với chính bản đang phát hành. Máy thấp hơn cả bản trước thì vẫn nợ và vẫn bị đếm: server vẫn giao cho nó bản trước.
- **Máy thử trong lúc bản đang phát hành tạm dừng.** Nhóm thử vẫn được giao bản đang thử. Máy thử thấp hơn cả bản đang phát hành lẫn bản đang thử thì vẫn nợ và vẫn bị đếm, dù nó đang ở đúng bản trước. Máy thử đã chạy bản đang phát hành thì không nợ gì: chưa lên bản đang thử không phải là đi sau.
- **Máy lên được bản trước trong lúc tạm dừng** thì hạn đứng lại, không xoá phần đã đếm. **Đã chốt** (tự duyệt, 02/01/2027), theo hai câu người dùng đã trả lời: Q45 đếm từ lúc bắt đầu đi sau và không đếm lại, mà lên bản trước thì vẫn đi sau bản đang phát hành; Q47 giữ phần đã đếm trước lúc chặn. **Giá phải trả:** Máy khoẻ vừa tắt 5 ngày, bật lại và lên bản trước trong vài phút, thì vẫn mang 5 ngày đó. Chạy tiếp là nó không đạt ngay, tới khi lên bản mới. Cách kia là xoá mốc đúng lúc Máy vừa lên bản trước: Máy khoẻ không bị nhịp đó, nhưng Máy kẹt lâu ngày được thêm 3 ngày mỗi khi lên được một bản trước, và phải thêm một chỗ xoá mốc.

Bị chặn mà trước đó chưa nợ thì không ghi gì: hết chặn mới bắt đầu đếm. Đổi sang đích khác không bị chặn cũng là hết chặn: đếm tiếp phần cũ.

```sql
-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Khoá ngoại dưới đây khoá bảng agent một lúc: chờ lâu thì mọi lần mở phiên đứng theo. Quá 5 giây thì lỗi, chạy lại migration.
-- Vòng quét bắt đầu thấy mỗi Máy nợ từng món từ lúc nào (LLD 9.14 mục 3.5, Q45). NULL là không nợ. Không có dòng cũng là không nợ.
-- Một dòng một Máy, không phải một dòng một món: chuỗi đánh giá chỉ cần một phép nối, và mỗi lần ghi chỉ chạm một dòng.
CREATE TABLE agent_behind (
  agent_id uuid PRIMARY KEY REFERENCES agent (agent_id), -- Bản cài. Cài lại Máy là bản cài khác, nên bắt đầu không nợ gì.
  scan_schedule timestamptz, -- Bốn mục policy, cùng tên với agent_policy.section.
  scan_exclusions timestamptz,
  app_blocks timestamptz,
  file_exceptions timestamptz,
  content timestamptz, -- Bộ nhận diện. Hết một quãng bị chặn thì mốc này được dời tới sau đúng bằng quãng đó.
  content_blocked_at timestamptz, -- Vòng quét thấy server đang chặn món này từ lúc nào (Q47). NULL là không bị chặn.
  content_kept interval, -- Ít nhất chừng này thời gian đã được đếm trước lần chặn gần nhất. NULL là chưa bị chặn lần nào. Thiếu nó thì Máy đang tắt mất phần đã đếm khi mốc bị dời.
  agent_version timestamptz, -- Phiên bản Agent đích của nhóm, rồi hai cột như của bộ nhận diện.
  agent_version_blocked_at timestamptz,
  agent_version_kept interval,
  -- Hai cột phụ chỉ có nghĩa khi có mốc. Câu nào xoá mốc mà quên chúng thì hỏng ngay, không để số cũ tính cho món nợ sau.
  CHECK (content IS NOT NULL OR num_nonnulls(content_blocked_at, content_kept) = 0),
  CHECK (agent_version IS NOT NULL OR num_nonnulls(agent_version_blocked_at, agent_version_kept) = 0),
  CHECK (content_blocked_at >= content AND agent_version_blocked_at >= agent_version) -- Chặn trước khi nợ thì không có mốc nào để giữ. NULL thì coi là đúng.
);
GRANT SELECT, INSERT, UPDATE ON agent_behind TO agent_management_runtime; -- Không DELETE: hết nợ thì cột về NULL.

-- +goose Down
SET LOCAL lock_timeout = '5s'; -- Như phần Up: bỏ khoá ngoại cũng khoá bảng agent.
DROP TABLE agent_behind; -- Mất mốc: nâng lại thì mọi món nợ đếm từ lượt quét đầu tiên sau đó.
```

```go
// owedItem là một món Máy có thể nợ server.
type owedItem struct {
	column  string // Cột của agent_behind, cũng là tên cột của owed.
	owing   string // Điều kiện SQL: Máy còn nợ món này và server đang cho nó làm. Hạn chỉ chạy lúc này.
	blocked string // Điều kiện SQL, chỉ xét khi owing sai: Máy còn nợ mà server đang chặn, nên hạn đứng lại (Q47). Rỗng là món không bao giờ bị chặn.
}

// owedItems là sáu món, theo thứ tự cột của agent_behind. Câu đọc, câu tìm và câu ghi mốc đều dựng từ đây, nên không nơi nào quên một món.
var owedItems = append(policyItems(),
	owedItem{
		column: "content",
		// cc có dòng là server đang giao cho Máy một gói (contentTargetJoin). Bản duy nhất bị tạm dừng, gói mất tệp hay bị khoá vì gỡ khoá
		// công khai thì không có dòng.
		//
		// Vế cuối: bản đang phát hành (cre) tạm dừng thì cstate so Máy với bản trước, nên Máy ở bản trước là 'current'. Với Máy thử, server vẫn giao
		// bản đang thử lúc đó. Nó thấp hơn cả cre lẫn bản được giao thì nó vẫn kẹt, và hạn vẫn chạy.
		owing: `cc.version IS NOT NULL AND (cstate.state IN ('behind', 'withdrawn', 'failed')
			OR cstate.state IN ('current', 'ahead') AND string_to_array(cs.content_version, '.')::int[]
				< LEAST(string_to_array(cre.version, '.')::int[], string_to_array(cc.version, '.')::int[]))`,
		// Vế sau: cũng là Máy ở bản trước lúc cre tạm dừng, mà server không giao gì cao hơn. Nó vẫn chưa lên cre. Không có vế này thì mỗi lần bấm Tạm dừng là mọi Máy đang chờ cre mất phần đã đếm.
		blocked: `cstate.state IN ('behind', 'withdrawn', 'failed')
			OR cstate.state IN ('current', 'ahead') AND string_to_array(cs.content_version, '.')::int[] < string_to_array(cre.version, '.')::int[]`,
	},
	owedItem{
		column: "agent_version",
		// Xét phiên bản đang CHẠY, không xét báo cáo "đã áp dụng" của mục agent_version: báo cáo đó chỉ nói Agent đã lưu đích xuống đĩa
		// (06.21 mục 4.2). va.blocked: phiên bản đang ngừng, gói không còn trong kho, hoặc đang khoá sau khi khôi phục. Cả ba không đụng tới
		// vt.target, nên lúc bị chặn vẫn còn đích để so.
		//
		// Vế cuối: phiên bản đang ngừng (vh có dòng), Administrator cho riêng Máy này Thử lại rồi nó hỏng lần nữa. va.blocked vẫn NULL vì lần cho
		// phép đó còn hiệu lực, nhưng Agent không tự thử lại, nên Máy này cũng đang chờ như mọi Máy hỏng khác.
		owing: `up.state IN ('waiting', 'downloading', 'restarting', 'failed') AND va.blocked IS NULL
			AND NOT (up.state = 'failed' AND vh.halt_id IS NOT NULL)`,
		blocked: `up.state IN ('waiting', 'downloading', 'restarting', 'failed')`,
	})

// policyItems đổi bốn mục policy thành bốn món nợ. Mục áp dụng lỗi cũng là nợ: Máy chưa làm theo được. Mục Agent không khai thì không, và mục
// mà nhóm thiếu dòng (digest NULL) cũng không, vì server chưa có gì để giao. Không món nào bị chặn: nhóm vượt trần thì server vẫn giao danh sách nó đang giữ.
func policyItems() []owedItem {
	var items []owedItem
	for _, s := range policySources {
		items = append(items, owedItem{
			column: s.section,
			owing:  `held.` + s.alias + ` IN ('pending', 'failed') AND ` + s.digest + ` IS NOT NULL`,
		})
	}
	return items
}

// eachOwed ghép một mảnh SQL của từng món, cách nhau bằng dấu phẩy.
func eachOwed(part func(owedItem) string) string {
	parts := make([]string, len(owedItems))
	for i, item := range owedItems {
		parts[i] = part(item)
	}
	return strings.Join(parts, ", ")
}

// owedJoin là mảnh 6 ở mục 3.2, định nghĩa duy nhất của "Máy nợ gì, từ lúc nào". Cho ra:
//   - behind: các mốc đang lưu;
//   - seen.upto: đếm tới lúc này, tức lần cuối server thấy Máy. as_of chặn trên, phòng khi đồng hồ Gateway chạy nhanh;
//   - standing.<món>: 'owing' là còn nợ và hạn đang chạy, 'blocked' là còn nợ mà server đang chặn, NULL là không nợ;
//   - thaw.<món>: mốc nếu quãng bị chặn kết thúc ngay bây giờ. thaw.<món>_kept: phần đã đếm trước quãng đó. Không bị chặn thì là số đang lưu;
//   - owed.<món>: lúc món nợ bắt đầu, đã trừ mọi quãng bị chặn. NULL khi không nợ hoặc đang bị chặn. Vòng quét chưa kịp ghi mốc thì là bây giờ,
//     tức chưa quá hạn. owed.upto trừ đi nó là thời gian đã đếm;
//   - owed.upto: như seen.upto.
//
// Không so mốc với giờ đăng ký, giờ chuyển nhóm hay giờ khôi phục: một giờ như vậy ghi đúng lúc đồng hồ chạy sớm 60 ngày thì Máy không bị đếm hạn
// suốt 60 ngày. Việc nào phải đếm lại thì tự xoá mốc trong giao dịch của nó (câu 5 ở mục 3.6).
var owedJoin = `
	LEFT JOIN agent_behind behind ON behind.agent_id = a.agent_id
	CROSS JOIN LATERAL (SELECT LEAST(presence_clock.as_of, COALESCE(s.last_seen_at, s.opened_at, a.enrolled_at)) AS upto) AS seen
	CROSS JOIN LATERAL (SELECT ` + eachOwed(func(i owedItem) string {
	blocked := ""
	if i.blocked != "" {
		blocked = ` WHEN ` + i.blocked + ` THEN 'blocked'`
	}
	return `CASE WHEN ` + i.owing + ` THEN 'owing'` + blocked + ` END AS ` + i.column
}) + ` OFFSET 0) AS standing
	CROSS JOIN LATERAL (SELECT ` + eachOwed(func(i owedItem) string {
	if i.blocked == "" {
		return `behind.` + i.column
	}
	// GREATEST bỏ qua NULL nên không bị chặn thì dời 0. Giờ bắt đầu chặn nằm ở tương lai thì cũng dời 0, không kéo mốc lùi lại.
	return `behind.` + i.column + ` + GREATEST(presence_clock.as_of - behind.` + i.column + `_blocked_at, interval '0') AS ` + i.column + `,
		CASE WHEN behind.` + i.column + `_blocked_at IS NULL THEN behind.` + i.column + `_kept
		     ELSE GREATEST(interval '0', behind.` + i.column + `_kept, LEAST(seen.upto, behind.` + i.column + `_blocked_at) - behind.` + i.column + `) END AS ` + i.column + `_kept`
}) + `) AS thaw
	CROSS JOIN LATERAL (SELECT ` + eachOwed(func(i owedItem) string {
	start := `thaw.` + i.column
	if i.blocked != "" {
		start = `LEAST(` + start + `, seen.upto - thaw.` + i.column + `_kept)` // Không bao giờ đếm ít hơn phần đã giữ. LEAST bỏ qua NULL.
	}
	return `CASE WHEN standing.` + i.column + ` = 'owing' THEN COALESCE(` + start + `, presence_clock.as_of) END AS ` + i.column
}) + `, seen.upto AS upto
		OFFSET 0) AS owed`

// markJoin nối ngay sau owedJoin, chỉ ở câu 1 và câu 3 của mục 3.6. mark.<cột> là giá trị phải lưu. Hết nợ thì mọi cột của món là NULL. Còn nợ thì chỉ
// đổi khi presence_clock.may_start là true: biết Máy hết nợ không cần đồng hồ, còn ghi "nợ từ lúc nào", "bị chặn từ lúc nào" thì cần đồng hồ đúng.
var markJoin = `
	CROSS JOIN LATERAL (SELECT ` + eachOwed(func(i owedItem) string {
	mark := `CASE WHEN standing.` + i.column + ` = 'owing' AND presence_clock.may_start THEN COALESCE(thaw.` + i.column + `, presence_clock.as_of)
		     WHEN standing.` + i.column + ` IS NOT NULL THEN behind.` + i.column + ` END AS ` + i.column
	if i.blocked == "" {
		return mark
	}
	return mark + `,
		CASE WHEN standing.` + i.column + ` IS NULL THEN NULL
		     WHEN NOT presence_clock.may_start THEN behind.` + i.column + `_blocked_at
		     -- Lần đầu thấy bị chặn thì ghi giờ này, chưa có mốc thì không ghi gì. Mốc lỡ nằm ở tương lai thì lấy chính mốc.
		     WHEN standing.` + i.column + ` = 'blocked' AND behind.` + i.column + ` IS NOT NULL
		     THEN COALESCE(behind.` + i.column + `_blocked_at, GREATEST(presence_clock.as_of, behind.` + i.column + `)) END AS ` + i.column + `_blocked_at,
		CASE WHEN standing.` + i.column + ` = 'owing' AND presence_clock.may_start THEN thaw.` + i.column + `_kept
		     WHEN standing.` + i.column + ` IS NOT NULL THEN behind.` + i.column + `_kept END AS ` + i.column + `_kept`
}) + `) AS mark`
```

- **Vì sao không lấy lúc giao bản làm mốc.** Lần giao gần nhất không phải lúc Máy bắt đầu đi sau trong nhiều ca: Máy tự lùi về bộ nhận diện cũ vì bản mới làm nó chết, máy ảo được trả về bản chụp cũ, đợt thử bị bỏ nên Máy thử phải quay về, phiên bản được cho chạy tiếp, gói rời kho rồi có lại. Lấy lúc giao thì các Máy đó quá hạn ngay lập tức, hoặc phải kể riêng từng sự kiện và sẽ có ngày sót một cái. Vòng quét thấy tất cả như nhau: phút trước không nợ, phút này nợ.
- **Chuyển nhóm không đụng tới mốc** (Q48). Món nào còn nợ ở nhóm mới thì đếm tiếp; món nào nhóm mới không đòi nữa thì lượt quét kế tiếp xoá; món mới phát sinh đếm từ lượt quét đầu tiên thấy nó. Đích của hai nhóm khác nhau cũng là cùng một món "phiên bản Agent", như khi đổi đích trong một nhóm.
- **Nâng cấp hỏng mà phiên bản đích đang bị ngừng thì vẫn Đạt tiêu chí phiên bản** (Q47): server ngừng bản đó chính vì nó hỏng ở nhiều Máy. Khối Cài đặt Agent vẫn đếm Máy ấy ở "Nâng cấp lỗi". Cho chạy tiếp, hoặc đặt đích khác, thì đếm tiếp phần cũ. Administrator bấm Thử lại riêng cho một Máy thì hạn của nó chạy từ lúc đó; nó hỏng lần nữa thì lại đứng lại, vì Agent không tự thử tiếp.
- **Gói rời kho.** Update Service báo danh mục mỗi phút. Gói mất tệp, hoặc bị khoá vì gỡ khoá công khai, thì dòng của nó bị xoá và server thôi giao nó. Lúc đó hạn đứng lại. Gói có lại thì đếm tiếp, kể cả khi nội dung gói đã khác: Máy vẫn chưa lên được phiên bản đó.

### 3.6 Ghi mốc

Chỉ vòng quét ghi mốc mới, ghi lúc bắt đầu bị chặn, và dời mốc khi hết chặn. Hai nơi còn lại chỉ xoá:

| Nơi | Cho Máy nào | Để làm gì |
| --- | --- | --- |
| **Vòng quét**, mỗi tiến trình Agent Management một lượt mỗi phút | Mọi Máy có mốc đang lưu khác với mốc phải lưu | Ghi mốc của món nợ mới. Ghi lúc server bắt đầu chặn, rồi dời mốc khi hết chặn. Xoá mốc của món nợ hết vì một lý do không do Agent báo: bỏ đích, đích đổi về bản đang chạy, chuyển sang nhóm không đòi món đó |
| **Lúc Agent báo**, trong giao dịch đang giữ khoá Agent | Đúng Máy đó, và chỉ khi nó đang có mốc | Xoá mốc ngay lúc Máy đi kịp, kể cả khi món đó đang bị chặn. Để vòng quét làm thì mốc cũ còn đó tới một phút; có bản mới đúng phút ấy là Máy bị tính nợ từ lần trước. Món còn nợ thì giữ nguyên cả ba cột |
| **`command restored`**, trong giao dịch của lệnh ([LLD 9.3 mục 10.3](09-03-gui-xuong-agent.md#103-khôi-phục-database)) | Mọi Máy | Bản sao không biết Máy đã làm gì sau lúc sao lưu, nên mốc trong đó không dùng được |

"Lúc Agent báo" là ba chỗ: cuối `OpenSession`, sau khi phiên bản Agent, tình trạng policy và tiến độ nâng cấp đã ghi; cuối `ReportPolicy`, sau khi ghi mọi mục; và cuối `applyStatus`, chỉ khi bộ nhận diện hoặc dấu của nó khác lần trước. Cả ba chạy câu 4 rồi câu 3 với `$4 = false`: mỗi món hoặc bị xoá vì đã hết nợ, hoặc giữ nguyên cả mốc, `_blocked_at` và `_kept`. Món nợ mới, hay lúc bắt đầu và kết thúc chặn rơi đúng lúc đó, thì vòng quét ghi, chậm nhất một phút.

Chuyển nhóm **không** chạy câu nào ở đây (Q48).

```sql
-- Câu 1. Vòng quét tìm Máy có mốc phải ghi hoặc xoá. Không khoá gì. $1 giờ PostgreSQL vừa đọc; $2, $3 như mục 4; $4 false khi hai đồng hồ lệch nhau: chỉ xoá mốc của món đã hết nợ.
WITH presence_clock AS (
  SELECT $1::timestamptz AS as_of, make_interval(secs => $2) AS silence, make_interval(secs => $3) AS lost_after, $4::boolean AS may_start
)
SELECT a.agent_id FROM agent a
/* mảnh 1 tới 6 ở mục 3.2, rồi markJoin ở mục 3.5 */
WHERE a.lifecycle IN ('active', 'lost')
  -- So cả mười cột một lần. Máy không có dòng thì mười cột trái là NULL, bằng một Máy không nợ gì.
  AND (behind.scan_schedule, behind.scan_exclusions, behind.app_blocks, behind.file_exceptions, behind.content,
     behind.content_blocked_at, behind.content_kept, behind.agent_version, behind.agent_version_blocked_at, behind.agent_version_kept)
    IS DISTINCT FROM (mark.scan_schedule, mark.scan_exclusions, mark.app_blocks, mark.file_exceptions, mark.content,
     mark.content_blocked_at, mark.content_kept, mark.agent_version, mark.agent_version_blocked_at, mark.agent_version_kept)
ORDER BY a.agent_id;

-- Câu 2. Khoá một lô, nhiều nhất 200 Máy từ câu 1. Mọi chỗ ghi điều Agent báo đều giữ khoá này trước (LLD 9.3 mục 21), nên từ đây tới lúc commit
-- không ai đổi tình trạng của các Máy trong lô. Máy đang bị khoá thì bỏ qua, để lượt sau: vòng quét không bao giờ phải chờ ai, nên không khoá chéo.
-- $1 các agent_id.
SELECT agent_id FROM agent WHERE agent_id = ANY($1::uuid[]) AND lifecycle IN ('active', 'lost') ORDER BY agent_id FOR NO KEY UPDATE SKIP LOCKED;

-- Câu 3. Tính lại và ghi. Bên gọi PHẢI đang giữ khoá của mọi Máy trong $5. $1 tới $4 như câu 1; chỗ Agent báo luôn truyền $4 = false.
-- Tính lại chứ không dùng kết quả câu 1: giữa hai câu, Máy có thể vừa đi kịp, và ghi mốc cũ xuống lúc đó là chê oan nó ở lần đi sau kế tiếp.
WITH presence_clock AS (
  SELECT $1::timestamptz AS as_of, make_interval(secs => $2) AS silence, make_interval(secs => $3) AS lost_after, $4::boolean AS may_start
)
INSERT INTO agent_behind AS t (agent_id, scan_schedule, scan_exclusions, app_blocks, file_exceptions, content,
  content_blocked_at, content_kept, agent_version, agent_version_blocked_at, agent_version_kept)
SELECT a.agent_id, mark.scan_schedule, mark.scan_exclusions, mark.app_blocks, mark.file_exceptions, mark.content,
  mark.content_blocked_at, mark.content_kept, mark.agent_version, mark.agent_version_blocked_at, mark.agent_version_kept
FROM agent a
/* mảnh 1 tới 6 ở mục 3.2, rồi markJoin ở mục 3.5 */
WHERE a.agent_id = ANY($5::uuid[])
  AND (behind.scan_schedule, behind.scan_exclusions, behind.app_blocks, behind.file_exceptions, behind.content,
     behind.content_blocked_at, behind.content_kept, behind.agent_version, behind.agent_version_blocked_at, behind.agent_version_kept)
    IS DISTINCT FROM (mark.scan_schedule, mark.scan_exclusions, mark.app_blocks, mark.file_exceptions, mark.content,
     mark.content_blocked_at, mark.content_kept, mark.agent_version, mark.agent_version_blocked_at, mark.agent_version_kept)
ON CONFLICT (agent_id) DO UPDATE SET scan_schedule = EXCLUDED.scan_schedule, scan_exclusions = EXCLUDED.scan_exclusions, app_blocks = EXCLUDED.app_blocks, file_exceptions = EXCLUDED.file_exceptions,
  content = EXCLUDED.content, content_blocked_at = EXCLUDED.content_blocked_at, content_kept = EXCLUDED.content_kept,
  agent_version = EXCLUDED.agent_version, agent_version_blocked_at = EXCLUDED.agent_version_blocked_at, agent_version_kept = EXCLUDED.agent_version_kept;

-- Câu 4. Lúc Agent báo: Máy này có mốc nào không. Không có thì xong, không chạy câu 3. $1 agent_id.
SELECT EXISTS (SELECT 1 FROM agent_behind
               WHERE agent_id = $1 AND num_nonnulls(scan_schedule, scan_exclusions, app_blocks, file_exceptions, content, agent_version) > 0);

-- Câu 5. Bỏ mốc của mọi Máy để món nào còn nợ thì đếm lại từ lượt quét kế tiếp. Chạy trong giao dịch của "command restored", lúc dịch vụ còn dừng;
-- lệnh đó hỏng thì mốc còn nguyên.
UPDATE agent_behind SET scan_schedule = NULL, scan_exclusions = NULL, app_blocks = NULL, file_exceptions = NULL,
  content = NULL, content_blocked_at = NULL, content_kept = NULL,
  agent_version = NULL, agent_version_blocked_at = NULL, agent_version_kept = NULL
WHERE num_nonnulls(scan_schedule, scan_exclusions, app_blocks, file_exceptions, content, agent_version) > 0; -- Dòng đã trống thì khỏi ghi lại.
```

- Một lượt quét: đọc giờ PostgreSQL và so với đồng hồ của tiến trình như mục 5.2; chạy câu 1 trong một giao dịch chỉ đọc; rồi mỗi lô một giao dịch `READ COMMITTED` với câu 2 và câu 3, cùng `$1` và `$4`. Ở mức `REPEATABLE READ` thì câu 3 đọc ảnh chụp có từ đầu giao dịch, trước khi khoá, nên có thể ghi lại mốc cũ của Máy vừa đi kịp. Mỗi câu có `statement_timeout` 30 giây. Lô nào hỏng thì ghi log và làm lô kế tiếp.
- **Hai đồng hồ lệch quá 2 phút thì vẫn quét, chỉ không ghi giờ nào** (`$4 = false`): không mốc mới, không lúc bắt đầu chặn, không dời mốc. Bỏ hẳn lượt thì mốc của món đã hết nợ còn đó, và sống lại khi có món sau: bỏ đích, 20 ngày sau đặt đích khác, là Máy không đạt sau một giờ. Còn nợ, bị chặn hay hết nợ đều không đọc đồng hồ, nên xoá lúc này là an toàn.
- Vòng quét đặt `jit = off` và `plan_cache_mode = force_custom_plan` như mọi câu dùng chuỗi. Ở chỗ Agent báo thì ngược lại: `jit = off` và `plan_cache_mode = force_generic_plan`, đặt ngay trước câu 3. Câu 3 đứng cuối giao dịch nên hai dòng đó không ảnh hưởng câu nào khác. Kế hoạch dùng chung cho một Máy là đúng thứ cần: lập kế hoạch lại mỗi lần thì chậm gấp sáu lần (mục 18.2).
- Hai tiến trình cùng quét thì cùng ra một kết quả: câu 3 của tiến trình sau thấy mốc đã có nên giữ nguyên. Hai bên cùng thấy hết chặn thì mốc cũng chỉ được dời một lần: bên sau đọc lại sau khi khoá được Máy, lúc đó `_blocked_at` đã trống.
- Bản cài đã kết thúc không được quét nữa. Dòng của nó ở lại và không câu nào đọc tới; một dòng dưới 100 byte.
- Vòng quét chạy cùng nhịp với lượt ghi số liệu theo ngày (mục 5.2), trước nó. Việc này hỏng không chặn việc kia.
- **Vòng quét hỏng lâu mà không ai hay** thì không Máy nào mới thành không đạt ở ba tiêu chí này, mốc của món đã hết nợ có thể sống lại, và quãng chặn bắt đầu lúc đó bị đếm vào hạn. Vì vậy có số đo giờ của lượt trọn vẹn gần nhất, và cách xử lý sau đó (mục 13).

### 3.7 Các tình huống của mốc

| Tình huống | Mốc | Kết quả |
| --- | --- | --- |
| Có bản mới khi Máy còn đi sau | Giữ nguyên | Đếm tiếp từ lần đầu đi sau |
| Đổi phiên bản đích, Agent nhận và lưu đích mới nhưng không nâng được | Giữ nguyên | Như trên |
| Đổi đích thành bản Máy đang chạy, hoặc bỏ đích; kể cả trong lúc đích cũ đang bị chặn | Vòng quét xoá | Đạt ngay. Đặt đích khác thì đếm từ lúc đặt |
| Máy đi kịp, rồi có bản mới; kể cả khi đi kịp trong lúc bị chặn | Xoá ngay lúc Agent báo | Món nợ mới đếm từ bản mới |
| Máy áp được bản cũ hơn bản đang giao | Giữ nguyên | Vẫn nợ, vì chưa lúc nào Máy đi kịp |
| Máy nợ hai mục policy, xong một | Xoá mục đã xong | Đếm theo mục còn lại |
| Một mục áp dụng lỗi, rồi có bản mới | Giữ nguyên | Vi phạm ngay khi lỗi; bản mới tới thì đếm tiếp từ lần đầu, không được thêm 24 giờ |
| Máy đang đúng bản, tự lùi về bản cũ | Lượt quét kế tiếp ghi | Đếm từ lúc lùi, dù bản đang giao đã ra từ lâu |
| Bỏ đợt thử, hoặc rút bản lỗi | Lượt quét kế tiếp ghi | Máy đang giữ bản bị rút có đủ 3 ngày từ lúc rút |
| Chuyển Máy sang nhóm khác | Giữ nguyên. Món mà nhóm mới không đòi thì vòng quét xoá | Món còn nợ đếm tiếp, món mới đếm từ lúc chuyển (Q48). Chuyển qua lại mỗi 23 giờ không giúp Máy kẹt thoát hạn |
| Chuyển sang nhóm không đặt phiên bản đích, một phút sau chuyển về | Vòng quét xoá mốc của phiên bản Agent | Đếm lại từ đầu, như khi bỏ đích rồi đặt lại. Việc chuyển nhóm có kiểm toán |
| Chuyển nhóm trong lúc đang bị chặn | Giữ nguyên | Đích ở nhóm mới không bị chặn: hết chặn, đếm tiếp phần cũ. Cũng bị chặn: tiếp tục đứng lại |
| Dời cả nhóm sang nhóm cha khác | Giữ nguyên | Với Máy, đó chỉ là policy mới |
| Phiên bản bị ngừng, đang khoá nâng cấp, gói rời kho, bản duy nhất tạm dừng | Giữ nguyên, ghi thêm lúc bắt đầu chặn | Đạt trong lúc đó. Hết chặn thì đếm tiếp; đã quá hạn từ trước thì không đạt lại ngay (Q47) |
| Món chưa nợ lúc bắt đầu chặn, ví dụ đặt đích là một phiên bản đang ngừng | Không ghi gì | Đạt; đếm từ lúc hết chặn |
| Đổi sang đích khác trong lúc đích cũ bị chặn | Hết chặn: dời mốc | Đếm tiếp phần cũ |
| Máy đang tắt qua một hay nhiều lần chặn | Dời mốc, giữ phần đã đếm | Số ngày đã đếm không đổi. Bật lại thì tính tới lúc đó, trừ mọi quãng bị chặn |
| Máy tắt từ trước khi có món nợ, chỉ bật một giờ đúng lúc đang bị chặn, rồi tắt tiếp | Dời mốc khi hết chặn | Hết chặn là tính cả quãng từ lúc có món nợ tới lúc chặn, nên Máy có thể **không đạt ngay**, dù server chưa từng thấy nó trong lúc cho nâng. Đúng công thức của Q45 và Q47: một lần thấy Máy là tính tới lúc đó, chỉ trừ quãng bị chặn. Hết khi Máy bật lên và đi kịp |
| Hai thứ cùng chặn một món, ví dụ vừa ngừng vừa rời kho | Giữ nguyên | Một quãng chặn duy nhất, tới khi cả hai hết |
| Chặn rồi mở giữa hai lượt quét | Giữ nguyên, kể cả khi Máy mở phiên đúng lúc đang chặn | Lúc đang chặn vẫn đạt; mở ra thì đếm tiếp như chưa từng bị chặn. Đếm thừa nhiều nhất một phút |
| Lúc bắt đầu chặn rơi giữa hai lượt quét | Lượt kế tiếp ghi | Đếm thừa nhiều nhất một phút cho mỗi lần chặn |
| Agent thôi khai một mục policy, hoặc `Status` thiếu phần `content`, rồi khai lại; kể cả trong lúc bị chặn | Xoá ngay lúc Agent báo | Chưa biết trong lúc đó; khai lại thì đếm từ đầu. Agent chỉ đổi những gì nó khai khi đổi phiên bản, nên một Agent cứ khai rồi thôi là Agent lỗi, và nó không bao giờ quá hạn |
| Gói rời kho rồi có lại nhiều lần | Mỗi lần đứng lại rồi đếm tiếp | Chỉ đếm những lúc có gói. Máy kẹt vẫn quá hạn, chậm hơn đúng bằng tổng các quãng thiếu gói. Lỗi kho đó có cảnh báo riêng (06.20) |
| Bản đang phát hành tạm dừng, có bản trước, Máy chưa lên cả bản trước | Giữ nguyên | Vẫn nợ và vẫn đếm: server vẫn giao bản trước |
| Như trên, Máy đang ở bản trước, hoặc lên bản trước trong lúc tạm dừng | Giữ nguyên, ghi thêm lúc bắt đầu chặn | Đạt trong lúc đó; Chạy tiếp thì đếm tiếp, kể cả phần đã đếm trước khi Máy lên bản trước (việc mở 9) |
| Như trên, mà Máy thuộc nhóm thử và vẫn được giao bản đang thử | Giữ nguyên | Vẫn nợ và vẫn đếm tới khi lên bản đang phát hành hoặc bản đang thử. Giữ bản thử lại, hay bỏ nó, thì thành dòng trên |
| Máy từng nạp hỏng một bản, nay chạy tốt một bản cao hơn | Xoá khi lên bản cao hơn | Đạt. Bản để so sau đó lùi về đúng bản từng hỏng cũng vẫn đạt |
| Phiên bản đang ngừng, Administrator cho riêng một Máy Thử lại | Hết chặn: dời mốc | Hạn chạy tiếp. Nó hỏng lần nữa thì lại bị chặn, như các Máy hỏng khác |
| Tạm dừng rồi Quay lại bản trước | Vòng quét xoá mốc của Máy ở bản trước | Đạt: bản trước nay là bản đang phát hành |
| Cài lại Agent | Bản cài mới, chưa có dòng | Đếm từ lúc đăng ký |
| Máy đăng ký mà chưa mở phiên lần nào | Có mốc | Không bao giờ vi phạm ba tiêu chí này, vì server chưa thấy nó sau lúc đăng ký. Tiêu chí Kết nối bắt nó sau 7 ngày |
| **Nâng cấp server**, có Máy đang đi sau sẵn | Lượt quét đầu tiên ghi | Đếm từ lúc nâng cấp. Không Máy nào thành không đạt chỉ vì nâng cấp; Máy kẹt sẵn hiện ra sau 24 giờ, 3 ngày, 7 ngày |
| Đang nâng cấp, hai bản cùng chạy | Bản cũ không xoá mốc lúc Agent báo | Món hết nợ thì vòng quét của bản mới xoá, chậm nhất một phút. Việc chặn và mở do bản mới ghi, không cần bản cũ biết |
| Lùi mã về bản cũ, rồi nâng lại | Trong lúc đó không ai ghi hay xoá | Máy đi kịp rồi lại đi sau trong lúc chạy bản cũ thì bị tính từ mốc cũ, và quãng chặn bắt đầu lúc đó bị đếm. Vì vậy nâng lại thì xoá mốc trước (mục 13) |
| **Khôi phục database** | `command restored` xoá hết | Mọi món nợ đếm lại từ lượt quét đầu tiên sau khi mở dịch vụ: bản sao không biết Máy đã làm gì sau lúc sao lưu. Lệnh đó cũng khoá nâng cấp và tạm dừng bộ nhận diện, nên hai món này đếm từ lúc mở khoá và Chạy tiếp. Quên chạy lệnh thì mốc cũ còn hiệu lực tới khi Máy đi kịp |
| Hai đồng hồ lệch nhau quá 2 phút | Vẫn xoá, không ghi giờ nào | Món nợ sinh ra lúc đó đếm từ lượt quét đầu tiên sau khi hết lệch. Chặn bắt đầu lúc đó: Máy vẫn đạt trong lúc chặn, nhưng quãng trước khi hết lệch bị đếm vào hạn. Mở chặn lúc đó: hạn đứng lại tới khi hết lệch |
| **Vòng quét hỏng** vài giờ hay vài ngày: câu lỗi, hết giờ | Không ghi, không xoá. Máy đi kịp vẫn được xoá mốc lúc Agent báo | Món nợ sinh ra lúc đó đếm từ lượt quét kế tiếp. Trong quãng đó server làm một món nợ hết rồi giao món khác thì mốc cũ sống lại và Máy **bị chê oan**, tới khi nó đi kịp. Chặn bắt đầu lúc đó cũng bị đếm vào hạn. Cách xử lý cả hai ở mục 13. Mở chặn lúc đó thì hạn đứng lại tới lượt quét kế tiếp, có lợi cho Máy. Không ai đổi gì thì mốc cũ vẫn đúng |
| Agent Management tắt hẳn | Không ghi, không xoá | Mốc cũ vẫn đúng: lúc đó cũng không ai đổi được đích, policy hay danh mục gói ở server. Đang bị chặn thì vẫn là đang bị chặn, nên cả quãng tắt không bị đếm |

**Đồng hồ PostgreSQL sai.** Mốc đã có không tự đổi vì đồng hồ, kể cả khi nó đang nằm ở "tương lai". Đồng hồ sai chỉ có hại ở ba lúc: món nợ **bắt đầu**, server **bắt đầu chặn**, và **hết chặn**. Hại chỉ kéo dài tới khi Máy đi kịp một lần:

| Đồng hồ | Máy bắt đầu đi sau, hoặc món bị chặn hay hết chặn, đúng lúc đó |
| --- | --- |
| Chạy sớm rồi được sửa | Hạn dài thêm đúng quãng sai. Thường gặp nhất là 7 giờ, khi máy chủ khởi động với đồng hồ phần cứng đặt theo giờ Việt Nam |
| Chạy sớm nhiều tháng rồi được sửa | Mốc nằm ở tương lai xa nên Máy không bị tính. Có số đo đếm chúng. Xoá bằng câu ở mục 13; lượt quét kế tiếp ghi lại |
| Bị lùi lại rồi được sửa | Hạn ngắn đi đúng quãng sai, nên Máy có thể thành không đạt sớm |
| Lệch với đồng hồ của tiến trình quá 2 phút | Vòng quét chỉ xoá, không ghi mốc mới. Phép so này chỉ có ích khi hai bên ở hai máy chủ |
| Chạy sớm lúc **bắt đầu chặn** | Quãng chặn ngắn đi đúng quãng sai, phần đó bị đếm vào hạn |
| Bị lùi lại lúc **bắt đầu chặn** | Quãng chặn dài thêm đúng quãng sai, hạn dài thêm bấy nhiêu |
| Chạy sớm lúc **hết chặn** | Hạn dài thêm đúng quãng sai, nhưng phần đã đếm trước lúc chặn không mất |
| Bị lùi lại lúc **hết chặn** | Quãng chặn ngắn đi đúng quãng sai. Nhiều nhất là cả quãng chặn bị đếm, không hơn |
| Chạy sớm đúng lúc Máy đăng ký, lúc chuyển nhóm hay lúc khôi phục | Không ảnh hưởng: ba giờ đó không tham gia phép tính |

Không tự sửa mốc ở tương lai, vì "đồng hồ từng chạy sớm, nay đã đúng" và "đồng hồ vừa bị lùi" trông giống hệt nhau trong database. Sửa nhầm ở trường hợp sau là chê oan mọi Máy đang nợ.

Đồng hồ của Agent không tham gia. Đồng hồ Gateway có ở `last_seen_at`: chạy nhanh thì `as_of` chặn, chạy chậm vài phút thì hạn tính bằng giờ và ngày không đổi đáng kể.

## 4. Đếm Máy cho hai khối

Khối Tình trạng bảo vệ và khối Cài đặt Agent đọc từ **một** câu, trong một ảnh chụp của database, nên tổng của hai khối luôn bằng nhau. `GROUPING SETS` cho phép một lần quét trả nhiều cách nhóm: toàn bộ, theo phiên bản, theo kết nối, theo trạng thái nâng cấp, theo bộ nhận diện.

```sql
-- $1 giờ của số liệu; $2 180 giây im lặng thì coi là mất kết nối; $3 30 ngày thì coi là mất; $4 true khi người xem có mọi nhóm;
-- $5 các nhóm được cấp; $6 nhóm đang chọn, NULL khi không lọc hoặc khi chọn nhóm gốc.
WITH presence_clock AS (
  SELECT $1::timestamptz AS as_of, make_interval(secs => $2) AS silence, make_interval(secs => $3) AS lost_after
), classified AS MATERIALIZED ( -- Mỗi Máy một dòng, đã có đủ kết quả.
  SELECT a.agent_version AS version, state.connection AS link, COALESCE(up.state, 'none') AS upgrade_state, cstate.state AS content_state,
         verdict.result, rule.* -- Sáu cột cùng tên tiêu chí: protection, connection, policy, content, agent_version, scan.
  FROM agent a
  /* chuỗi phép nối ở mục 3.2 */
  WHERE a.lifecycle IN ('active', 'lost') -- Máy còn Agent hiện hành (Q33). Tối đa một dòng một Máy.
    AND ($4 OR a.group_id = ANY($5::uuid[])) -- Phạm vi của người xem, luôn có mặt.
    AND ($6::uuid IS NULL OR a.group_id IN (/* groupsUnder(6): nhóm đó và mọi nhóm bên dưới */))
)
SELECT GROUPING(version, link, upgrade_state, content_state) AS cut, -- 15: toàn bộ. 7: theo phiên bản. 11: theo kết nối. 13: theo nâng cấp. 14: theo bộ nhận diện.
  COALESCE(version, link, upgrade_state, content_state, '') AS value, -- Giá trị của cách nhóm đó; rỗng ở dòng toàn bộ.
  count(*) AS machines,
  count(*) FILTER (WHERE result = 'ok') AS ok, count(*) FILTER (WHERE result = 'violated') AS violated, count(*) FILTER (WHERE result = 'unknown') AS unknown,
  count(*) FILTER (WHERE protection = 'violated') AS protection_violated, count(*) FILTER (WHERE connection = 'violated') AS connection_violated,
  count(*) FILTER (WHERE policy = 'violated') AS policy_violated, count(*) FILTER (WHERE content = 'violated') AS content_violated,
  count(*) FILTER (WHERE agent_version = 'violated') AS agent_version_violated, count(*) FILTER (WHERE scan = 'violated') AS scan_violated,
  count(*) FILTER (WHERE protection = 'unknown') AS protection_unknown, count(*) FILTER (WHERE connection = 'unknown') AS connection_unknown,
  count(*) FILTER (WHERE policy = 'unknown') AS policy_unknown, count(*) FILTER (WHERE content = 'unknown') AS content_unknown,
  count(*) FILTER (WHERE agent_version = 'unknown') AS agent_version_unknown, count(*) FILTER (WHERE scan = 'unknown') AS scan_unknown
FROM classified
GROUP BY GROUPING SETS ((), (version), (link), (upgrade_state), (content_state))
```

- `$1` là đồng hồ của Agent Management, đúng giá trị mà danh sách Máy đang dùng (`presenceNow`).
- Không có Máy nào thì chỉ có dòng toàn bộ với mọi số bằng 0; trang ghi "Chưa có Máy nào trong nhóm này".
- Phiên bản Agent là chữ do Agent khai, nên có thể có rất nhiều giá trị. Service trả 50 phiên bản nhiều Máy nhất, phần còn lại gộp vào một số "phiên bản khác hoặc không khai". Agent không khai phiên bản thì cột này là chuỗi rỗng, và luôn nằm trong số gộp đó: gửi lên bộ lọc thì chuỗi rỗng nghĩa là không lọc, và danh sách ra mọi Máy. Đây là số duy nhất không bấm được.
- Trong khối Cài đặt Agent chỉ dùng cột `machines` của bốn cách nhóm.

## 5. Số liệu theo ngày

### 5.1 Hai bảng

```sql
-- +goose Up
-- Mỗi ngày một dòng: ngày đó đã có số liệu, ghi lúc nào, theo mốc nào (LLD 9.14 mục 5).
CREATE TABLE compliance_day (
  day date PRIMARY KEY, -- Ngày theo giờ Việt Nam. Khoá này là thứ giữ cho mỗi ngày chỉ có một bản, dù nhiều tiến trình cùng ghi.
  recorded_at timestamptz NOT NULL, -- Giờ PostgreSQL lúc ghi, cũng là mốc giờ mà mọi tiêu chí so với. Khác 03:00 khi phải ghi bù.
  seq bigint NOT NULL GENERATED ALWAYS AS IDENTITY, -- Thứ tự ghi thật, không phụ thuộc đồng hồ: nhờ nó nhận ra dòng do đồng hồ chạy sai sinh ra.
  clock_suspect boolean NOT NULL DEFAULT false, -- true khi đã có một lượt thấy ngày này còn ở tương lai: hoặc dòng này ghi lúc đồng hồ chạy sớm, hoặc đồng hồ từng lùi.
  -- Năm mốc đang dùng lúc đó, cùng tên cột với compliance_threshold: xu hướng nhảy vì đổi mốc thì biểu đồ nói được.
  connection_days smallint NOT NULL,
  policy_hours smallint NOT NULL,
  content_days smallint NOT NULL,
  agent_version_days smallint NOT NULL,
  scan_days smallint NOT NULL
);

-- Mỗi ngày mỗi nhóm một dòng, kể cả nhóm không có Máy. Số là số RIÊNG của nhóm, chưa gồm nhóm con.
CREATE TABLE compliance_day_group (
  day date NOT NULL REFERENCES compliance_day (day) ON DELETE CASCADE, -- Xoá một ngày là xoá cả phần của các nhóm.
  group_id uuid NOT NULL, -- Không có khoá ngoại tới agent_group: số cũ phải còn khi nhóm không còn.
  path uuid[] NOT NULL, -- Đường từ nhóm gốc tới chính nhóm này theo cây của đúng ngày đó (Q29).
  machines integer NOT NULL, -- Máy còn Agent hiện hành trong nhóm.
  ok integer NOT NULL,
  violated integer NOT NULL,
  unknown integer NOT NULL,
  -- Số Máy vi phạm, rồi số Máy chưa biết, của từng tiêu chí.
  protection_violated integer NOT NULL, connection_violated integer NOT NULL, policy_violated integer NOT NULL,
  content_violated integer NOT NULL, agent_version_violated integer NOT NULL, scan_violated integer NOT NULL,
  protection_unknown integer NOT NULL, connection_unknown integer NOT NULL, policy_unknown integer NOT NULL,
  content_unknown integer NOT NULL, agent_version_unknown integer NOT NULL, scan_unknown integer NOT NULL,
  PRIMARY KEY (day, group_id),
  CHECK (machines = ok + violated + unknown), -- Mỗi Máy thuộc đúng một trong ba kết quả.
  CHECK (path[cardinality(path)] = group_id) -- Đường đi phải kết thúc ở chính nhóm này, không thì phép cộng theo nhóm cha đếm sai.
);

-- UPDATE chỉ trên cột dấu nghi ngờ: số đã ghi không sửa được. DELETE chỉ trên bảng ngày; dòng của nhóm bị xoá theo.
GRANT SELECT, INSERT, DELETE, UPDATE (clock_suspect) ON compliance_day TO agent_management_runtime;
GRANT SELECT, INSERT ON compliance_day_group TO agent_management_runtime;

-- +goose Down
DROP TABLE compliance_day_group, compliance_day; -- Mất lịch sử; không dựng lại được.
```

Vì sao lưu số riêng cùng đường đi, thay vì lưu thêm số gộp (Đ4): người chỉ được cấp vài nhóm phải cộng đúng các nhóm đó. Số gộp sẵn của nhóm cha có cả nhóm họ không được xem, nên không dùng cho họ được. Có đường đi thì một câu cộng đúng cho cả hai loại người xem (mục 5.4). Cỡ dữ liệu: 1.000 nhóm trong 365 ngày là 365.000 dòng (đo ở mục 18.2).

### 5.2 Ghi

Mỗi tiến trình Agent Management chạy một lượt mỗi phút, suốt ngày. Một lượt là một giao dịch `READ COMMITTED`. Câu đầu tiên là `SELECT clock_timestamp()`; giá trị đó đi vào bốn câu dưới, để cả lượt dùng một giờ và để test đặt được giờ tuỳ ý. Phép so với đồng hồ của tiến trình, ở cuối mục này, đứng trước cả câu 0. Câu 2 không trả dòng nào thì commit luôn, không chạy câu 3. Câu 1 có cùng hai điều kiện với câu 2 (đã qua 03:00, không vừa khôi phục), nên **chỉ xoá khi ghi lại được ngay trong cùng giao dịch**: không ngày nào mất số cũ mà chưa có số mới.

```sql
-- $1 ở câu 0, 1 và 2: giờ PostgreSQL vừa đọc. Đặt trong giao dịch trước bốn câu: JIT và kế hoạch như mục 3.2; statement_timeout 60 giây; idle_in_transaction_session_timeout 60 giây,
-- để tiến trình mất điện giữa giao dịch không giữ ngày này mãi.

-- Câu 0. Đánh dấu các ngày còn ở tương lai. Chúng có vì đồng hồ từng nhảy tới rồi được sửa, hoặc vì đồng hồ vừa lùi; lúc này chưa biết là
-- đường nào, nên chỉ đánh dấu, và để câu 1 xử lý khi ngày đó tới. Đợi tới 03:00 của ngày đó mới xét thì muộn: dòng giả ghi lúc 03:00:25 trông
-- y như dòng đúng. Bình thường không có dòng nào.
UPDATE compliance_day SET clock_suspect = true
WHERE day > ($1::timestamptz AT TIME ZONE INTERVAL '+07:00')::date AND NOT clock_suspect;

-- Câu 1. Bỏ dòng của hôm nay nếu nó do một đồng hồ chạy sai sinh ra (Đ5), để câu 2 ghi lại. Hai dấu hiệu, mỗi cái đủ một mình.
DELETE FROM compliance_day t
WHERE t.day = ($1::timestamptz AT TIME ZONE INTERVAL '+07:00')::date
  -- Hai điều kiện của câu 2. Thiếu chúng thì đồng hồ lùi về 01:00 của ngày mới nhất làm mất số đúng của ngày đó: xoá lúc 01:00, và nếu giờ
  -- được sửa trước khi đồng hồ sai tới 03:00 thì không bao giờ có gì thay.
  AND ($1::timestamptz AT TIME ZONE INTERVAL '+07:00')::time >= '03:00'
  AND NOT EXISTS (SELECT 1 FROM agent_restore_mark WHERE restored_at > $1::timestamptz - interval '1 hour' AND restored_at <= $1::timestamptz)
  -- Một ngày trước hôm nay lại được ghi sau nó. Chỉ xét 365 ngày: pin đồng hồ chết thì có một dòng ở năm 2020 mang seq lớn hơn mọi ngày cũ,
  -- và không có chặn này thì từ đó mọi lần đồng hồ lùi đều làm mất số đúng của ngày nó lùi về.
  AND (EXISTS (SELECT 1 FROM compliance_day e WHERE e.day < t.day AND e.day >= t.day - 365 AND e.seq > t.seq)
    -- Từng bị thấy ở tương lai, hoặc giờ ghi lúc này vẫn còn ở tương lai; và chưa ngày nào sau nó được ghi sau nó. Vế sau để đồng hồ lùi về 05:00 của một ngày cũ, từng ghi bù lúc 07:31,
    -- không xoá số đúng của ngày đó: các ngày kế tiếp đã được ghi sau nó.
    -- 2 phút là dung sai, để đồng hồ lùi vài giây không ghi lại cho mất công.
    OR (t.clock_suspect OR t.recorded_at > $1::timestamptz + interval '2 minutes')
      AND NOT EXISTS (SELECT 1 FROM compliance_day e WHERE e.day > t.day AND e.seq > t.seq));

-- Câu 2. Giành ngày hôm nay. Không trả dòng nào thì dừng: chưa tới giờ, vừa khôi phục, hoặc đã có bản ghi.
INSERT INTO compliance_day (day, recorded_at, connection_days, policy_hours, content_days, agent_version_days, scan_days)
SELECT ($1::timestamptz AT TIME ZONE INTERVAL '+07:00')::date, $1::timestamptz,
       k.connection_days, k.policy_hours, k.content_days, k.agent_version_days, k.scan_days
FROM compliance_threshold k
WHERE ($1::timestamptz AT TIME ZONE INTERVAL '+07:00')::time >= '03:00' -- Q33. Sau 24:00 là ngày khác, nên hết ngày thì thôi, không ghi bù cho hôm qua.
  -- Vừa nạp lại một bản sao thì tình trạng của Máy là của lúc sao lưu. Đợi một giờ cho Agent nối lại và báo.
  -- Dấu ở tương lai là khôi phục đúng lúc đồng hồ chạy sớm: không tính nó, nếu không thì từ nay tới ngày đó không ngày nào được ghi.
  AND NOT EXISTS (SELECT 1 FROM agent_restore_mark WHERE restored_at > $1::timestamptz - interval '1 hour' AND restored_at <= $1::timestamptz)
ON CONFLICT (day) DO NOTHING -- Tiến trình khác đang ghi thì câu này chờ nó: nó commit thì bỏ qua, nó hỏng thì ghi thay.
RETURNING day, recorded_at;

-- Câu 3. Đếm và ghi mọi nhóm bằng một ảnh chụp. $1: recorded_at của câu 2; $2, $3 như mục 4; $4: day của câu 2.
INSERT INTO compliance_day_group (day, group_id, path, machines, ok, violated, unknown,
  protection_violated, connection_violated, policy_violated, content_violated, agent_version_violated, scan_violated,
  protection_unknown, connection_unknown, policy_unknown, content_unknown, agent_version_unknown, scan_unknown)
WITH RECURSIVE tree AS ( -- Đường đi của từng nhóm theo cây lúc này.
  SELECT group_id, ARRAY[group_id] AS path FROM agent_group WHERE group_id = '00000000-0000-4000-8000-000000000001' -- Nhóm gốc.
  UNION ALL
  SELECT g.group_id, t.path || g.group_id FROM agent_group g JOIN tree t ON g.parent_id = t.group_id
  WHERE NOT g.group_id = ANY(t.path) -- Dữ liệu hỏng có vòng thì vẫn dừng.
), presence_clock AS (
  SELECT $1::timestamptz AS as_of, make_interval(secs => $2) AS silence, make_interval(secs => $3) AS lost_after
), classified AS MATERIALIZED (
  SELECT a.group_id, verdict.result, rule.*
  FROM agent a
  /* chuỗi phép nối ở mục 3.2, với k là compliance_day của ngày $4 */
  WHERE a.lifecycle IN ('active', 'lost')
), counted AS (
  SELECT group_id, count(*) AS machines,
    count(*) FILTER (WHERE result = 'ok') AS ok, count(*) FILTER (WHERE result = 'violated') AS violated, count(*) FILTER (WHERE result = 'unknown') AS unknown,
    count(*) FILTER (WHERE protection = 'violated') AS pv, count(*) FILTER (WHERE connection = 'violated') AS cv, count(*) FILTER (WHERE policy = 'violated') AS lv,
    count(*) FILTER (WHERE content = 'violated') AS tv, count(*) FILTER (WHERE agent_version = 'violated') AS av, count(*) FILTER (WHERE scan = 'violated') AS sv,
    count(*) FILTER (WHERE protection = 'unknown') AS pu, count(*) FILTER (WHERE connection = 'unknown') AS cu, count(*) FILTER (WHERE policy = 'unknown') AS lu,
    count(*) FILTER (WHERE content = 'unknown') AS tu, count(*) FILTER (WHERE agent_version = 'unknown') AS au, count(*) FILTER (WHERE scan = 'unknown') AS su
  FROM classified GROUP BY group_id
)
SELECT $4::date, g.group_id,
  COALESCE(t.path, ARRAY['00000000-0000-4000-8000-000000000001'::uuid, g.group_id]), -- Nhóm không nối được tới gốc: đặt ngay dưới gốc, để tổng của cả tổ chức vẫn đủ.
  COALESCE(c.machines, 0), COALESCE(c.ok, 0), COALESCE(c.violated, 0), COALESCE(c.unknown, 0),
  COALESCE(c.pv, 0), COALESCE(c.cv, 0), COALESCE(c.lv, 0), COALESCE(c.tv, 0), COALESCE(c.av, 0), COALESCE(c.sv, 0),
  COALESCE(c.pu, 0), COALESCE(c.cu, 0), COALESCE(c.lu, 0), COALESCE(c.tu, 0), COALESCE(c.au, 0), COALESCE(c.su, 0)
FROM agent_group g LEFT JOIN tree t USING (group_id) LEFT JOIN counted c USING (group_id)
WHERE g.deleted_at IS NULL OR c.group_id IS NOT NULL; -- Nhóm đang dùng, và nhóm đã xoá mà vì lỗi nào đó còn Máy: không để Máy nào rơi khỏi tổng.
```

Giờ vừa đọc được so với đồng hồ của chính tiến trình. Lệch quá 2 phút thì huỷ giao dịch, bỏ lượt, ghi log và tăng số đo: một trong hai đồng hồ đang sai mà không biết cái nào, nên chưa ghi thì hơn. Lệch được sửa trong ngày thì vẫn ghi bù kịp.

### 5.3 Khi có nhiều tiến trình, khi dừng, khi đồng hồ sai

| Tình huống | Kết quả |
| --- | --- |
| Hai tiến trình cùng tới 03:00 | Câu 2 của tiến trình sau chờ khoá của khoá chính. Tiến trình trước commit thì câu sau không ghi gì. Mỗi ngày đúng một bản |
| Tiến trình chết sau câu 2, trước khi commit | Cả bốn câu mất. Tiến trình khác, hoặc chính nó phút sau, ghi lại từ đầu. Không có ngày nào chỉ có dòng ngày mà thiếu dòng nhóm |
| Máy chủ của tiến trình mất điện giữa giao dịch | PostgreSQL chưa biết bên kia đã mất. Sau 60 giây nó tự huỷ giao dịch, lượt kế tiếp ghi được |
| Service dừng lúc 03:00, chạy lại 07:30 | Ghi lúc 07:31 với `recorded_at` thật. Trang ghi "ghi lúc 07:31" |
| Service dừng hết ngày | Ngày đó không có dòng. Trang để trống (Q11 không yêu cầu dựng lại, và không có gì để dựng) |
| Lượt ghi bắt đầu 23:59:59, xong 00:00:03 | Vẫn là số của ngày cũ: `day`, `recorded_at` lấy từ câu 2 và câu 3 dùng lại |
| Đồng hồ PostgreSQL lùi về một ngày đã có số liệu | Khoá chính chặn, câu 1 không xoá vì các ngày kế tiếp đã được ghi sau nó. Số cũ giữ nguyên |
| Đồng hồ lùi về trước 03:00 của ngày mới nhất đã ghi, vẫn trong ngày đó | Không đánh dấu, không xoá gì. Số của ngày đó còn nguyên, dù giờ được sửa trước hay sau nửa đêm |
| Đồng hồ lùi về một ngày trước ngày mới nhất, rồi được sửa | Các ngày sau giờ sai bị đánh dấu. Hôm nay nằm trong số đó thì được ghi lại bằng số lúc này, vẫn là số của hôm nay. Ngày cũ mang dấu mãi mà không sao: chỉ hôm nay mới bị xét |
| Như trên, mà không ai sửa, đồng hồ chạy tiếp tới 03:00 của ngày mới nhất | Ngày đó bị thay bằng số lúc này. **Giới hạn 2** dưới bảng |
| Đồng hồ lùi về sau 03:00 của ngày mới nhất, mà ngày đó được ghi muộn hơn giờ ấy | Ngày đó bị thay bằng số lúc này. Lùi trong cùng một ngày thì vẫn là số của ngày đó; lùi từ hôm sau thì là **giới hạn 3** dưới bảng |
| Đồng hồ lùi về một ngày từng bị bỏ trống | Ngày đó nhận số của hôm nay. Phép so với đồng hồ của tiến trình chặn được khi hai bên ở hai máy; cùng một máy thì không. Giới hạn đã biết: cần đồng hồ sai trúng đúng một ngày trống |
| Đồng hồ nhảy tới rồi được sửa về | Có một hoặc nhiều dòng ở ngày tương lai. Trang không đọc ngày sau hôm nay nên không thấy chúng. 03:00 của từng ngày ấy tới thật thì câu 1 thấy hôm qua được ghi sau nó, xoá nó, và câu 2 ghi lại bằng số đúng |
| Đồng hồ nhảy tới vài giờ, qua nửa đêm, rồi được sửa về | Ví dụ 22:00 ngày 14 nhảy tới 5 giờ: ngày 15 có dòng ghi lúc "03:00:25", thật ra là số của tối 14. Sửa giờ xong, lượt kế tiếp đánh dấu nó. Sang ngày 15 trang không hiện nó, vì giờ ghi còn ở tương lai (mục 5.4). 03:00 câu 1 xoá và câu 2 ghi lại. Không lượt nào kịp đánh dấu thì là **giới hạn 1** dưới bảng |
| Khôi phục PostgreSQL từ bản sao | Các ngày sau lúc sao lưu mất, để trống. Hôm nay được ghi bù sau một giờ; trong giờ đó cũng không dòng nào bị xoá |
| Khôi phục đúng lúc đồng hồ chạy sớm, rồi giờ được sửa | Dấu khôi phục nằm ở tương lai nên không tính. Hôm nay được ghi bù ngay, không đợi một giờ, nên có thể thiếu tin của Agent chưa kịp nối lại |
| Đổi múi giờ của máy chủ | Không ảnh hưởng: ngày tính bằng khoảng `+07:00` ghi thẳng trong câu, không theo cấu hình |

**Các giới hạn đã biết.** Trong cả năm, ngày đó vẫn có số liệu, và số lệch nhiều nhất bằng quãng đồng hồ sai. Cả năm chỉ xảy ra khi PostgreSQL và tiến trình cùng một máy chủ: ở hai máy thì phép so hai đồng hồ ở mục 5.2 đã bỏ lượt.

| # | Khi nào | Cần mấy chuyện cùng lúc | Số của ngày đó |
| --- | --- | --- | --- |
| 1 | Đồng hồ chạy sớm, đi qua 03:00 của một ngày, mà trước 00:00 thật của ngày đó không lượt nào chạy với giờ đúng. Ghi muộn hơn 03:02 thì vẫn được thay | Hai: đồng hồ nhảy, và service dừng ngay sau đó tới qua nửa đêm. Hoặc một, khi giờ chỉ được sửa sau nửa đêm | Đo sớm hơn |
| 2 | Đồng hồ lùi ít nhất 21 giờ, rồi chạy sai tiếp ít nhất 3 giờ, tới 03:00 của ngày mới nhất | Một, nhưng lớn và nhiều giờ không ai sửa | Là số của hôm sau |
| 3 | Ngày mới nhất ghi bù lúc 07:31, hôm sau đồng hồ lùi về giữa 03:00 và 07:31 của ngày đó | Hai: service dừng lúc 03:00, rồi hôm sau đồng hồ lùi gần một ngày | Là số của hôm sau |
| 4 | Đồng hồ chạy sớm liền hơn 24 giờ, qua hai mốc 03:00 | Một, và cả ngày không ai sửa | Đo sớm hơn |
| 5 | Tối 14 đồng hồ nhảy qua 03:00 của ngày 15 rồi được sửa ngay, và service dừng **trọn** ngày 15. Dòng của ngày 15 đã bị đánh dấu, nhưng câu 1 chỉ xét hôm nay, nên từ ngày 16 trang hiện nó như số thật | Hai: đồng hồ nhảy, rồi service dừng cả ngày hôm sau | Là số của tối hôm trước. Đúng ra ngày đó phải trống |

Không đóng được bằng một đồng hồ, vì mỗi giới hạn có một anh em sinh đôi. Ở giới hạn 5, không thể giấu mọi dòng mang dấu: đồng hồ lùi một lần thì số đúng của các ngày gần đó cũng mang dấu. Ở giới hạn 3, "ghi lúc 07:31, rồi đồng hồ chỉ 05:00 cùng ngày" có thể là 07:31 đúng và đồng hồ vừa lùi, hoặc 07:31 sai do đồng hồ nhảy tới và nay đã được sửa. Mọi thứ database ghi lại ở hai trường hợp giống hệt nhau. Khi không phân biệt được thì chọn thay dòng, vì trường hợp sau có một nguyên nhân quen: máy chủ có đồng hồ phần cứng đặt theo giờ Việt Nam thì lúc khởi động chạy sớm 7 giờ, tới khi chỉnh được giờ qua mạng. Đóng thêm thì phải có nguồn giờ thứ hai; số liệu này không đáng giá đó.

### 5.4 Đọc xu hướng

```sql
-- $1 true khi người xem có mọi nhóm; $2 các nhóm được cấp; $3 nhóm đang chọn, NULL khi không lọc hoặc khi chọn nhóm gốc; $4 số ngày, 1 tới 365; $5 giờ PostgreSQL.
SELECT d.day::date AS day, c.recorded_at, c.connection_days, c.policy_hours, c.content_days, c.agent_version_days, c.scan_days,
  COALESCE(sum(g.machines), 0) AS machines, COALESCE(sum(g.ok), 0) AS ok, COALESCE(sum(g.violated), 0) AS violated, COALESCE(sum(g.unknown), 0) AS unknown,
  COALESCE(sum(g.protection_violated), 0) AS protection_violated, COALESCE(sum(g.connection_violated), 0) AS connection_violated,
  COALESCE(sum(g.policy_violated), 0) AS policy_violated, COALESCE(sum(g.content_violated), 0) AS content_violated,
  COALESCE(sum(g.agent_version_violated), 0) AS agent_version_violated, COALESCE(sum(g.scan_violated), 0) AS scan_violated
FROM generate_series(($5::timestamptz AT TIME ZONE INTERVAL '+07:00')::date - ($4::int - 1),
                     ($5::timestamptz AT TIME ZONE INTERVAL '+07:00')::date, interval '1 day') AS d(day)
LEFT JOIN compliance_day c ON c.day = d.day::date AND c.recorded_at <= $5::timestamptz + interval '2 minutes' -- recorded_at NULL là ngày không có số liệu.
LEFT JOIN compliance_day_group g ON g.day = c.day
  AND ($1 OR g.group_id = ANY($2::uuid[])) -- Phạm vi hiện tại của người xem, áp cho cả ngày cũ.
  AND ($3::uuid IS NULL OR g.path @> ARRAY[$3::uuid]) -- Nhóm đang chọn và nhóm con của nó trong đúng ngày đó.
GROUP BY d.day, c.day ORDER BY d.day
```

- `recorded_at` là `NULL` nghĩa là **không có số liệu**, khác với có số liệu mà nhóm có 0 Máy. Trang phải phân biệt hai trường hợp (nhu cầu 61).
- Dòng mang `clock_suspect` vẫn hiện như dòng thường. Giấu nó thì đồng hồ lùi một lần là mất hình cả một dãy ngày đúng; đổi lại là giới hạn 5 ở mục 5.3.
- Hôm nay trước lúc ghi thì cột cuối ghi "Chưa tới giờ ghi", không tính là ngày thiếu.
- Nhóm tạo sau ngày đó thì ngày đó có 0 Máy: đúng, vì nhóm chưa có.
- Quyền xét theo phạm vi **lúc xem**. Người vừa được cấp thêm nhóm thì thấy cả số cũ của nhóm đó.
- Report Service đọc cùng câu này với `$4` tới 365 (ticket 30).

### 5.5 Xoá sau 365 ngày

```sql
-- Mỗi giờ một lần. Tối đa 10 ngày một lượt để giao dịch ngắn. $1: giờ PostgreSQL.
DELETE FROM compliance_day WHERE day IN (
  SELECT t.day FROM compliance_day t
  WHERE t.day < ($1::timestamptz AT TIME ZONE INTERVAL '+07:00')::date - 365
    -- Chỉ xoá khi còn đủ 365 ngày mới hơn. Đồng hồ nhảy tới một năm thì mọi ngày đều "quá hạn", nhưng chỉ mất nhiều nhất bằng số ngày ghi sai.
    AND (SELECT count(*) FROM compliance_day newer WHERE newer.day > t.day) >= 365
  ORDER BY day LIMIT 10);
```

Trước câu này cũng có phép so hai đồng hồ như lượt ghi: lệch quá 2 phút thì bỏ lượt. Năm nào có 10 ngày trống thì 10 ngày cũ nhất được giữ thêm tới khi có số mới thay. Không ai thấy khác, vì trang và báo cáo chỉ đọc tới 365 ngày.

## 6. Hai khối về cảnh báo

Hai khối này do Alert Management đếm, từ database của nó. Không gọi service nào khác (Đ7).

**Mọi giao dịch đọc cảnh báo đặt `SET LOCAL plan_cache_mode = force_custom_plan`**, một dòng trong `inSnapshot`, nên trang Cảnh báo cũng được. Từ lượt thứ sáu trên cùng kết nối, PostgreSQL có thể thôi xét giá trị tham số và dùng một kế hoạch chung cho mọi người xem. Kế hoạch đó không biết người này được cấp 100 nhóm hay một nhóm: câu ở mục 6.3 từ 1 giây thành 8 giây (mục 18.2). Chạy thử tay không thấy, vì năm lượt đầu đều nhanh.

### 6.1 Nhóm đang chọn

Alert Management đã có bản chép cây nhóm cho quy tắc email: bảng `group_node`, đồng bộ mỗi 10 giây ([06.19 mục 22](19-alert-management.md)). Nhóm đã xoá và nhóm biến mất sau khi khôi phục Agent Management vẫn còn trong đó, nên cảnh báo cũ không rơi khỏi nhóm cha.

```sql
-- $1 nhóm đang chọn. Chạy đầu giao dịch đọc; kết quả đi vào Filter.Groups như danh sách mà API Gateway đang gửi.
WITH RECURSIVE under AS (
  SELECT $1::uuid AS group_id -- Luôn có chính nó, kể cả khi vừa tạo chưa kịp chép. Danh sách rỗng sẽ bị hiểu là không lọc.
  UNION -- Không phải UNION ALL: dữ liệu hỏng có vòng thì vẫn dừng.
  SELECT g.group_id FROM group_node g JOIN under u ON g.parent_id = u.group_id
) SELECT group_id FROM under ORDER BY group_id
```

- Chọn nhóm gốc là không lọc, như [LLD 9.3 mục 23.4](09-03-gui-xuong-agent.md#234-lọc-theo-nhóm-cha).
- Nhóm ngoài phạm vi thì từ chối và ghi kiểm toán `agent_group.read` thất bại, như Agent Management đang làm.
- Phạm vi của người xem vẫn áp riêng (`inScope`). Bản chép chỉ dùng để thu hẹp, không cấp quyền: bản chép cũ thì cùng lắm lọc theo cây của 10 giây trước, không để lộ nhóm nào.
- `group_sync.synced_at` là `NULL` (chưa chép được lần nào) thì trả `UNAVAILABLE` lý do `GROUP_TREE_NOT_READY`. Không chọn nhóm thì vẫn đọc được.

Trang Cảnh báo đổi sang cùng cách này. Để nguyên cách cũ thì Agent Management dừng là bấm vào số ở khối chỉ mở ra trang lỗi, và hai trang có thể bung cây ở hai thời điểm khác nhau.

### 6.2 Đối tượng nguy hại

**Đối tượng** là giá trị tìm được trong cảnh báo: mã băm của tệp, địa chỉ IP, tài khoản ([GLOSSARY](../../GLOSSARY.md)). Khối này trả lời "thứ gì đang lan", nên xếp theo **số Máy**, không theo số cảnh báo.

Đối tượng gắn với cả cảnh báo, không gắn với từng Máy trong đó. Một cảnh báo có 5 Máy và 2 mã băm thì mỗi mã băm được tính ở cả 5 Máy. Với luật gộp theo mã băm thì con số đúng; với luật gộp theo thứ khác thì nó là cận trên. Trang ghi "ở tối đa 12 Máy" khi rê chuột, và cột có tên "Máy trong cảnh báo".

```sql
-- Câu 1. Đầu khoảng thật. $1: đầu khoảng đang chọn. Cảnh báo thứ 100.001 tính từ mới nhất là mốc cắt; ít hơn thì GREATEST bỏ qua NULL.
-- Làm tròn lên một mili giây vì JSON chỉ mang tới mili giây: from trong danh sách phải đúng bằng from đã đếm.
SELECT GREATEST($1::timestamptz, date_trunc('milliseconds', (SELECT last_received_at FROM alert
  ORDER BY last_received_at DESC, alert_id DESC OFFSET 100000 LIMIT 1)) + interval '1 millisecond') AS from_at;

-- Câu 2. Chỉ chạy khi câu 1 có cắt mà người xem bị giới hạn nhóm hoặc đang chọn nhóm: cắt lại theo đúng phần của họ,
-- để cảnh báo dồn ở nhóm khác không rút ngắn khoảng của nhóm này. $2: các nhóm được đếm.
SELECT GREATEST($1::timestamptz, date_trunc('milliseconds', (SELECT a.last_received_at FROM alert a
  WHERE a.last_received_at >= $1 AND a.alert_id IN (SELECT m.alert_id FROM alert_agent m WHERE m.group_id = ANY ($2::uuid[]))
  ORDER BY a.last_received_at DESC, a.alert_id DESC OFFSET 100000 LIMIT 1)) + interval '1 millisecond') AS from_at;

-- Câu 3. Mười đối tượng. $1: true khi xem mọi nhóm và không chọn nhóm nào; $2: các nhóm được đếm, là giao của phạm vi và nhóm đang chọn;
-- $3: đầu khoảng của câu 1 hoặc 2; $4: giờ của số liệu, cũng là cuối khoảng.
SELECT o.type_id, lower(o.value) AS object, count(DISTINCT m.agent_id) AS machines, count(DISTINCT a.alert_id) AS alerts
FROM alert a
JOIN alert_observable o ON o.alert_id = a.alert_id AND o.type_id IN (2, 4, 8) -- 2: IP. 4: tài khoản. 8: mã băm (Đ8).
JOIN alert_agent m ON m.alert_id = a.alert_id AND ($1 OR m.group_id = ANY ($2::uuid[])) -- Chỉ đếm Máy người xem được thấy.
WHERE a.status <> 'false_positive' -- Q25.
  AND a.last_received_at >= $3 AND a.created_at < $4 -- Cùng nghĩa khoảng giờ với danh sách cảnh báo.
  -- Tài khoản có sẵn trên mọi máy Windows. Cùng một tài khoản có nhiều cách viết: SYSTEM, NT AUTHORITY\SYSTEM, LocalSystem. Chỉ bỏ đúng
  -- tên miền NT AUTHORITY: CORP\system là tài khoản do người tạo ra, và đặt tên giống tài khoản hệ thống là một cách ẩn mình.
  AND NOT (o.type_id = 4 AND replace(lower(o.value), 'nt authority\', '') IN
    ('system', 'localsystem', 'local service', 'localservice', 'network service', 'networkservice'))
  AND NOT (o.type_id = 2 AND o.value IN ('127.0.0.1', '::1', '0.0.0.0', '::')) -- Địa chỉ chỉ chính máy đó: máy nào cũng có, không nói gì về lây lan.
GROUP BY o.type_id, lower(o.value)
ORDER BY machines DESC, alerts DESC, o.type_id, object LIMIT 10 -- Bằng nhau thì theo thứ tự cố định, để mỗi phút làm mới không đảo chỗ.
```

- `100000` là hằng trong mã, không phải biến môi trường. 1 triệu cảnh báo rải đều một năm thì 30 ngày có khoảng 82.000, chưa chạm trần. Chạm trần thì khối ghi "Chỉ tính từ 14:20 ngày 12/01, vì có hơn 100.000 cảnh báo".
- Máy ở đây là **bản cài** (`agent_id`): cảnh báo chỉ mang bản cài. Máy cài lại Agent trong khoảng thì được đếm hai lần.
- Bấm vào một dòng thì mở trang Cảnh báo với bộ lọc `object_type` và `object` mới (mục 7). Bộ lọc đó khớp **đúng** loại và giá trị:

```sql
-- Thêm vào Filter.where khi có bộ lọc đối tượng. Nối alert_agent trong phạm vi: cảnh báo hệ thống không gắn Máy nào, ví dụ một tài khoản
-- Console đăng nhập sai nhiều lần, không được đếm ở khối nên không được hiện trong danh sách mở ra từ khối.
AND a.alert_id IN (SELECT o.alert_id FROM alert_observable o JOIN alert_agent m ON m.alert_id = o.alert_id
  WHERE lower(o.value) = lower($o) AND o.type_id = $t AND ($1::boolean OR m.group_id = ANY ($2::uuid[])))
```

Ô tìm đang có không dùng thay được: nó tìm cả trong tên cảnh báo, tên Máy và thực thể, nên ra nhiều hơn con số đã bấm.

### 6.3 Tình hình xử lý

Ba phần, đọc trong một ảnh chụp:

1. **Bảng mức độ × trạng thái** trong khoảng đang chọn, bằng đúng phép đếm của `CountAlerts`, thêm `from` và `to`.
2. **Đã xử lý mà còn tiếp diễn** trong khoảng đang chọn, cũng từ `CountAlerts`.
3. **Mới chờ lâu nhất**: năm cảnh báo `new` tạo sớm nhất, kèm chờ bao lâu. Không theo khoảng đang chọn (Đ10), và trang ghi rõ điều đó.

```sql
-- Khi không chọn nhóm. $1, $2: phạm vi như visibleAlert đang có.
SELECT a.alert_id, a.title, a.severity_id, a.created_at FROM alert a
WHERE /* visibleAlert */ AND a.status = 'new'
ORDER BY a.created_at, a.alert_id LIMIT 5
```

```sql
-- Khi có chọn nhóm. $1, $2: phạm vi, như trên; $3: nhóm đang chọn và mọi nhóm bên dưới (mục 6.1).
-- Không cần visibleAlert: cảnh báo nào vào được đây cũng có một Máy vừa thuộc nhóm đang chọn, vừa trong phạm vi của người xem.
WITH few AS MATERIALIZED ( -- Cảnh báo của các nhóm đang chọn. Đọc tới dòng thứ 10.001 thì thôi: chỉ cần biết là ít hay nhiều.
  SELECT m.alert_id FROM alert_agent m WHERE m.group_id = ANY ($3::uuid[]) AND ($1::boolean OR m.group_id = ANY ($2::uuid[])) LIMIT 10001
), small AS MATERIALIZED (SELECT count(*) <= 10000 AS yes FROM few)
SELECT alert_id, title, severity_id, created_at FROM (
  -- Ít: few có đủ mọi cảnh báo, nên lấy từ đó rồi xếp.
  SELECT a.alert_id, a.title, a.severity_id, a.created_at FROM alert a
  WHERE (SELECT yes FROM small) AND a.status = 'new' AND a.alert_id IN (SELECT alert_id FROM few)
  UNION ALL
  -- Nhiều: đi theo index từ cũ tới mới, gặp đủ năm dòng thì dừng. PostgreSQL xét yes trước khi đọc bảng, nên chỉ một trong hai vế chạy.
  (SELECT a.alert_id, a.title, a.severity_id, a.created_at FROM alert a
   WHERE NOT (SELECT yes FROM small) AND a.status = 'new'
     AND a.alert_id IN (SELECT m.alert_id FROM alert_agent m WHERE m.group_id = ANY ($3::uuid[]) AND ($1::boolean OR m.group_id = ANY ($2::uuid[])))
   ORDER BY a.created_at, a.alert_id LIMIT 5)
) AS oldest ORDER BY created_at, alert_id LIMIT 5
```

Chọn nhóm cần câu riêng vì trường hợp chậm nhất lại là trường hợp hay gặp nhất: nhóm **đã xử lý hết**, không còn cảnh báo Mới nào. Dùng câu thứ nhất thêm điều kiện nhóm thì PostgreSQL đoán là sẽ sớm gặp năm dòng, rồi đi hết 600.000 cảnh báo Mới của cả tổ chức mà không gặp dòng nào.

Cả hai câu cần một index mới. Cảnh báo **Mới** chất đống đúng lúc đội SOC quá tải, và không có index theo giờ tạo thì PostgreSQL đọc hết chúng rồi mới chọn năm dòng.

```sql
-- +goose NO TRANSACTION
-- Danh sách "Mới chờ lâu nhất" của dashboard (LLD 9.14 mục 6.3). Bảng alert đã có dữ liệu nên dựng bằng CONCURRENTLY, để không chặn việc
-- nhận cảnh báo; câu này không chạy được trong giao dịch, vì thế có dòng đầu và một tệp riêng.

-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS alert_new_oldest; -- Lần dựng trước bị ngắt giữa chừng để lại một index không dùng được.
CREATE INDEX CONCURRENTLY alert_new_oldest ON alert (created_at, alert_id) WHERE status = 'new'; -- Chỉ chứa cảnh báo Mới, đúng thứ tự cần đọc.

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS alert_new_oldest;
```

Câu thứ nhất cần **cả hai**, kế hoạch riêng và index. Chỉ có index thì người được cấp một nhóm không có cảnh báo Mới nào vẫn đợi 3 giây từ lượt thứ sáu.

**Còn một ca chậm**, ở cả hai câu: các nhóm người xem được cấp, hoặc đang chọn, có rất nhiều cảnh báo mà không còn cái nào Mới, trong khi nơi khác tồn đọng lớn. PostgreSQL đi hết các cảnh báo Mới của cả tổ chức để biết là không có dòng nào. Tồn 58.000 cảnh báo Mới thì mất 0,5–0,8 giây khi dữ liệu đã ở trong bộ nhớ, lượt đầu đọc từ đĩa mất 3,8 giây; tồn 600.000 thì 3,3–4,8 giây. Cả hai số sau quá 2 giây của Q35 nhưng còn trong hạn 5 giây (mục 18.2). Chưa sửa: cần 600.000 cảnh báo chưa ai xem ở đúng các nhóm khác. Cách sửa và lúc nào làm ở việc mở 5.

"Chờ" tính từ `created_at`, giờ server nhận bản tin đầu tiên, tới giờ của số liệu. Không dùng giờ phát sinh: cảnh báo về muộn vì Máy mất mạng thì đội SOC chưa có cơ hội xử lý nó.

### 6.4 Đếm cho người bị giới hạn nhóm

`visibleAlert` có dạng "`EXISTS` một Máy trong phạm vi, **hoặc** là cảnh báo chung không gắn Máy". Có chữ "hoặc" nên PostgreSQL phải dò `alert_agent` cho từng cảnh báo. Với danh sách 50 dòng thì đó là cách nhanh nhất; với phép đếm 541.000 cảnh báo thì mất 2 giây.

Hai vế không bao giờ trùng nhau: vế sau đòi cảnh báo **không có** dòng `alert_agent` nào. Vì vậy phép đếm cho người bị giới hạn nhóm tách thành hai vế rồi cộng lại:

```sql
-- $1: các nhóm được cấp; $2, $3: khoảng giờ. Các điều kiện khác của bộ lọc lặp lại ở cả hai vế.
SELECT status, severity_id, count(*) FROM (
  SELECT a.status, a.severity_id FROM alert a
  WHERE a.last_received_at >= $2 AND a.created_at < $3
    AND a.alert_id IN (SELECT m.alert_id FROM alert_agent m WHERE m.group_id = ANY ($1::uuid[])) -- Vế ownedAlert.
  UNION ALL
  SELECT a.status, a.severity_id FROM alert a
  WHERE a.last_received_at >= $2 AND a.created_at < $3
    AND a.source = 'system' AND a.rule_id IN (/* alertcontract.GlobalRuleIDs */) -- Vế globalAlert, nguyên văn điều kiện đang có.
    AND NOT EXISTS (SELECT 1 FROM alert_agent m WHERE m.alert_id = a.alert_id)
) AS visible GROUP BY status, severity_id ORDER BY status, severity_id
```

- Người có toàn bộ nhóm thì không có điều kiện phạm vi nào, như hiện nay `$1` là `true`.
- **Đừng gộp lại thành một câu có tham số bật tắt**, kiểu `$1 OR a.alert_id IN (…)`: đã thử, câu chạy quá 2 phút chưa xong. PostgreSQL xét chữ `OR` trước khi biết `$1` là gì, nên không đổi được `IN` thành phép nối. Mã phải chọn câu theo loại người xem.
- Câu đếm **còn tiếp diễn**, và câu **Mới chờ lâu nhất** khi không chọn nhóm, giữ `visibleAlert` như cũ. Mỗi câu có một index một phần chỉ chứa đúng các dòng nó cần: `alert_still_active` đang có, `alert_new_oldest` ở mục 6.3.
- Hai cách viết phải cho cùng kết quả; có bài so ở mục 14.

## 7. Mỗi con số dẫn tới danh sách nào

Quy tắc: danh sách mở ra dùng **cùng điều kiện SQL** với phép đếm, không phải một điều kiện tương đương. Mọi liên kết giữ `group_id` đang chọn. Dữ liệu đứng yên thì số dòng bằng đúng con số. Dữ liệu đang chạy thì có thể lệch vài Máy, vì danh sách tính lại ở giờ mở.

| Khối | Con số | Mở ra | Bộ lọc |
| --- | --- | --- | --- |
| Tình trạng bảo vệ | Tổng số Máy | Trang Máy | Chỉ nhóm |
| | Đạt, Không đạt, Chưa biết | Trang Máy | `compliance=ok`, `violated`, `unknown` |
| | Vi phạm từng tiêu chí | Trang Máy | `compliance=violated&rule=<tiêu chí>` |
| | Chưa biết ở từng tiêu chí | Trang Máy | `compliance=unknown&rule=<tiêu chí>` |
| | Một ngày của xu hướng | Không mở gì: server không giữ danh sách Máy của ngày cũ. Rê chuột hoặc xem bảng để đọc số | — |
| Cài đặt Agent | Đang kết nối, Mất kết nối, Chưa kết nối lần nào | Trang Máy | `connection=online`, `offline`, `awaiting_first_session` |
| | Từng phiên bản Agent | Trang Máy | `agent_version=1.4.0` |
| | Phiên bản khác hoặc không khai | Không mở gì, ghi rõ là số gộp | — |
| | Từng trạng thái nâng cấp | Trang Máy | `upgrade_state=<trạng thái>`; nhóm không đặt đích là `upgrade_state=none` |
| | Từng trạng thái bộ nhận diện | Trang Máy | `content_state=<trạng thái>` |
| Đối tượng nguy hại | Một đối tượng | Trang Cảnh báo | `object_type=hash&object=9f86…&status=new,in_progress,resolved&from=…&to=…`. Danh sách có đúng số **cảnh báo** ở dòng đó |
| Tình hình xử lý | Một ô của bảng | Trang Cảnh báo | `status=<trạng thái>&severity=<mức>&from=…&to=…` |
| | Tổng của một mức độ | Trang Cảnh báo | `status=all&severity=<mức>&from=…&to=…`. **Không được bỏ trống `status`**: địa chỉ không nói trạng thái thì trang Cảnh báo hiểu là "Mới, Đang xử lý" (`alertListPath`), và danh sách ít hơn con số |
| | Tổng của một trạng thái | Trang Cảnh báo | `status=<trạng thái>&from=…&to=…`. Bỏ trống `severity` là mọi mức |
| | Tổng cả bảng | Trang Cảnh báo | `status=all&from=…&to=…` |
| | Đã xử lý mà còn tiếp diễn | Trang Cảnh báo | `still_active=true&from=…&to=…` |
| | Một cảnh báo Mới chờ lâu nhất | Chi tiết cảnh báo | Theo ID |

- `from` là giờ mà khối trả về, không phải giờ trình duyệt tự tính: khối có thể đã rút ngắn khoảng (Đ9), và đồng hồ trình duyệt có thể lệch. `to` là giờ của số liệu.
- `compliance` không kèm `rule` là kết quả chung của Máy; kèm `rule` là kết quả của đúng tiêu chí đó. `rule` không kèm `compliance` thì 400.
- Trang Máy có thêm cột **Đánh giá** (Đạt, Không đạt, Chưa biết) và ngăn chi tiết ghi từng tiêu chí với lý do, ví dụ "Không thấy từ 06/01, quá 7 ngày". Lý do ghép từ ba thứ: mốc `since` của tiêu chí (mục 9.1), mốc đánh giá đang dùng (`GET /compliance-thresholds`), và trạng thái mà trang Máy đã có (policy lỗi vì sao, nâng cấp hỏng vì sao, lớp bảo vệ bị tắt cách nào).
- `since` chỉ có mặt ở tiêu chí đang vi phạm: `CASE WHEN rule.scan = 'violated' THEN since.scan END`, và năm tiêu chí kia cũng vậy. Cả sáu luôn có mốc khi vi phạm. Policy áp dụng lỗi thì mốc là lúc Máy bắt đầu nợ mục đó, có thể mới vài phút: trang ghi "áp dụng lỗi" từ trạng thái policy, không ghi "quá 24 giờ". Ở bộ nhận diện và phiên bản Agent, mốc đã trừ mọi quãng bị chặn nên có thể muộn hơn ngày Máy thật sự bắt đầu đi sau: trang ghi "đi sau quá 7 ngày, không kể lúc server tạm dừng", không ghi "từ ngày".
- Điều kiện thêm vào câu của `ListMachines`: `($c = '' OR NOT $ended AND CASE $r WHEN '' THEN verdict.result WHEN 'protection' THEN rule.protection … END = $c)`. Máy đã kết thúc không có đánh giá.

**Trang Máy chọn trang trước, đánh giá sau.** Đánh giá không có chỉ mục, nên ghép thẳng chuỗi mục 3.2 vào câu của `ListMachines` thì PostgreSQL đánh giá đủ 10.000 Máy rồi mới lấy 51 dòng: trang chậm từ 0,15 lên 0,62 giây ở mọi lượt mở, kể cả khi không ai lọc. Vì vậy khi bộ lọc không cần mảnh 5 tới 8 của chuỗi:

```sql
/* machinePresenceClock */, page AS MATERIALIZED ( -- 51 Máy của trang, bằng đúng câu đang có: cùng bộ lọc, cùng thứ tự, cùng mốc phân trang.
  SELECT a.agent_id FROM agent a JOIN machine m USING (machine_id)
  /* machineConnectionJoin, machinePolicyJoin, upgradeStateJoin, upgradeRetryJoin */
  WHERE /* điều kiện đang có */ ORDER BY lower(btrim(a.hostname)) COLLATE "C", m.machine_id LIMIT $15
)
SELECT /* machineColumns */, verdict.result, rule.*, /* sáu mốc since, như trên */ FROM page JOIN agent a USING (agent_id) JOIN machine m USING (machine_id)
/* chuỗi phép nối ở mục 3.2, có thêm upgradeRetryJoin và cf vì machineColumns đọc chúng */
ORDER BY lower(btrim(a.hostname)) COLLATE "C", m.machine_id -- Phép nối không giữ thứ tự của page.
```

Có lọc theo đánh giá, bộ nhận diện hoặc lớp bảo vệ thì buộc phải đánh giá trước, và dùng một câu (0,6 giây). Cả hai câu đều cần `SET LOCAL jit = off`; mã hiện nay chỉ đặt `plan_cache_mode`.

## 8. Mốc đánh giá Máy

```sql
-- +goose Up
-- Năm mốc của Máy không đạt (Q24), dùng chung cho cả tổ chức. Đúng một dòng.
CREATE TABLE compliance_threshold (
  only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row), -- Không cách nào có dòng thứ hai: hai dòng thì mọi Máy bị đếm hai lần.
  revision bigint NOT NULL DEFAULT 1, -- Tăng mỗi lần đổi. Người lưu gửi lại số đã xem để không đè lên người khác.
  connection_days smallint NOT NULL DEFAULT 7 CHECK (connection_days BETWEEN 1 AND 90), -- Không thấy Agent quá số ngày này.
  policy_hours smallint NOT NULL DEFAULT 24 CHECK (policy_hours BETWEEN 1 AND 720), -- Chờ áp dụng policy quá số giờ này.
  content_days smallint NOT NULL DEFAULT 3 CHECK (content_days BETWEEN 1 AND 30), -- Đi sau bộ nhận diện quá số ngày này.
  agent_version_days smallint NOT NULL DEFAULT 7 CHECK (agent_version_days BETWEEN 1 AND 90), -- Chưa lên phiên bản đích quá số ngày này.
  scan_days smallint NOT NULL DEFAULT 30 CHECK (scan_days BETWEEN 1 AND 365), -- Chưa quét quá số ngày này.
  updated_at timestamptz, -- NULL khi còn là mốc mặc định.
  updated_by uuid,
  updated_by_name text CHECK (length(updated_by_name) BETWEEN 1 AND 200) -- Tên lúc đổi, để trang ghi được mà không hỏi Identity & Access.
);
INSERT INTO compliance_threshold DEFAULT VALUES;
GRANT SELECT, UPDATE ON compliance_threshold TO agent_management_runtime; -- Không INSERT, không DELETE: mất dòng này thì mọi phép đếm ra 0 Máy.

-- +goose Down
DROP TABLE compliance_threshold;
```

```sql
-- Đổi mốc. $1 tới $5: năm mốc mới; $6: ID người đổi; $7: tên đăng nhập; $8: revision đã xem. Không trả dòng nào là đã có người đổi trước.
UPDATE compliance_threshold SET connection_days = $1, policy_hours = $2, content_days = $3, agent_version_days = $4, scan_days = $5,
  revision = revision + 1, updated_at = clock_timestamp(), updated_by = $6, updated_by_name = $7
WHERE revision = $8 RETURNING revision
```

- Đọc dòng cũ bằng `FOR UPDATE`, ghi dòng mới và bản ghi kiểm toán trong một giao dịch. Bản ghi có đủ mốc cũ và mới. Không ghi được kiểm toán thì không đổi.
- Lưu mà không khác gì thì trả bản đang có, không tăng `revision`, không ghi kiểm toán.
- Có hiệu lực ngay ở lần đọc kế tiếp của mọi nơi, vì không có gì được tính sẵn. Số liệu của ngày đã ghi không đổi.
- Tiêu chí lớp bảo vệ không có mốc: tắt là vi phạm ngay (Q24).
- Khôi phục từ bản sao thì `revision` lùi theo. Trang mở từ trước lúc khôi phục có thể trùng số và lưu đè lên mốc mới hơn. Chấp nhận, như `revision` của nhóm và của danh sách IoC: kiểm toán giữ đủ mốc cũ và mới, đổi lại được ngay.

## 9. Hợp đồng

### 9.1 Agent Management

Tệp mới `proto/edr/internal/agentmanagement/v1/machine_compliance.proto`; LLD này giữ bản gốc.

```proto
// LLD 9.14: Máy đạt, không đạt, chưa biết; số đếm cho dashboard; số liệu theo ngày; mốc đánh giá.
// Phân quyền theo danh tính mTLS của bên gọi như các dịch vụ khác của Agent Management.
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "google/protobuf/timestamp.proto";

service MachineComplianceService {
  // Đếm Máy trong phạm vi của người gọi, cho hai khối của dashboard. Lỗi: PERMISSION_DENIED khi vai trò sai hoặc nhóm ngoài phạm vi,
  // INVALID_ARGUMENT khi group_id sai dạng, RESOURCE_EXHAUSTED khi hàng chờ của các câu đếm đầy, DEADLINE_EXCEEDED khi quá 5 giây,
  // UNAVAILABLE khi không đọc được kho.
  rpc GetMachineSummary(GetMachineSummaryRequest) returns (GetMachineSummaryResponse);
  // Số liệu theo ngày. Lỗi như trên, thêm INVALID_ARGUMENT khi days ngoài 1–365.
  rpc GetComplianceTrend(GetComplianceTrendRequest) returns (GetComplianceTrendResponse);
  // Mốc đang dùng. Cả ba vai trò.
  rpc GetComplianceThresholds(GetComplianceThresholdsRequest) returns (GetComplianceThresholdsResponse);
  // Đổi mốc. Chỉ Administrator có phạm vi toàn bộ, không thì PERMISSION_DENIED. INVALID_ARGUMENT khi một mốc ngoài giới hạn.
  // ABORTED (COMPLIANCE_THRESHOLDS_CHANGED) khi revision đã cũ. UNAVAILABLE khi không ghi được kiểm toán.
  rpc UpdateComplianceThresholds(UpdateComplianceThresholdsRequest) returns (UpdateComplianceThresholdsResponse);
}

message GetMachineSummaryRequest {
  AdminActor actor = 1; // Danh tính và phạm vi từ Identity & Access.
  string group_id = 2; // Nhóm đang chọn, gồm nhóm con; rỗng là không lọc.
}

message GetMachineSummaryResponse {
  google.protobuf.Timestamp as_of = 1; // Giờ của số liệu: mọi tiêu chí so với đúng giờ này.
  ComplianceCounts counts = 2; // Toàn bộ Máy trong phạm vi.
  repeated ValueCount connections = 3; // online, offline, awaiting_first_session.
  repeated ValueCount versions = 4; // Tối đa 50, nhiều Máy trước.
  uint32 other_versions = 5; // Số Máy chạy các phiên bản không có trong versions, gồm cả Máy không khai phiên bản.
  repeated ValueCount upgrade_states = 6; // Như MachineUpgrade.state, thêm none khi nhóm không đặt đích.
  repeated ValueCount content_states = 7; // Như MachineContent.state.
}

// Một giá trị và số Máy mang nó. Giá trị không có Máy nào thì vắng mặt.
message ValueCount {
  string value = 1;
  uint32 machines = 2;
}

// Số Máy theo kết quả. machines = ok + violated + unknown.
message ComplianceCounts {
  uint32 machines = 1;
  uint32 ok = 2;
  uint32 violated = 3;
  uint32 unknown = 4;
  repeated RuleCount rules = 5; // Đủ sáu tiêu chí, theo thứ tự của bảng Q24. Tổng violated ở đây có thể lớn hơn violated ở trên.
}

message RuleCount {
  string rule = 1; // protection, connection, policy, content, agent_version hoặc scan.
  uint32 violated = 2;
  uint32 unknown = 3;
}

message GetComplianceTrendRequest {
  AdminActor actor = 1;
  string group_id = 2; // Như GetMachineSummaryRequest, nhưng theo cây của từng ngày.
  uint32 days = 3; // 1–365, tính cả hôm nay; 0 là 30.
}

message GetComplianceTrendResponse {
  repeated ComplianceDay days = 1; // Đủ mọi ngày của khoảng, cũ trước, kể cả ngày không có số liệu.
}

message ComplianceDay {
  string day = 1; // YYYY-MM-DD theo giờ Việt Nam.
  google.protobuf.Timestamp recorded_at = 2; // Vắng mặt: ngày này không có số liệu, và mọi trường dưới bỏ trống.
  ComplianceCounts counts = 3; // rules chỉ có violated khác 0 là có nghĩa; unknown theo tiêu chí không trả ở đây.
  ComplianceLimits limits = 4; // Mốc đang dùng lúc ghi.
}

// Năm mốc của Q24.
message ComplianceLimits {
  uint32 connection_days = 1; // 1–90.
  uint32 policy_hours = 2; // 1–720.
  uint32 content_days = 3; // 1–30.
  uint32 agent_version_days = 4; // 1–90.
  uint32 scan_days = 5; // 1–365.
}

message GetComplianceThresholdsRequest {
  AdminActor actor = 1;
}

message GetComplianceThresholdsResponse {
  ComplianceThresholds thresholds = 1;
}

message ComplianceThresholds {
  ComplianceLimits limits = 1;
  uint64 revision = 2; // Gửi lại khi lưu.
  google.protobuf.Timestamp updated_at = 3; // Vắng khi còn là mốc mặc định.
  string updated_by_name = 4;
}

message UpdateComplianceThresholdsRequest {
  AdminActor actor = 1;
  ComplianceLimits limits = 2; // Đủ cả năm mốc.
  uint64 revision = 3; // Số đã xem.
}

message UpdateComplianceThresholdsResponse {
  ComplianceThresholds thresholds = 1;
}
```

Thêm vào `agent_administration.proto` ([06.11](11-dang-ky-agent.md) giữ bản gốc). Đánh giá của một Máy nằm ở tệp này, không ở tệp mới, vì tệp mới đã `import` nó:

```proto
// Thêm vào message Machine:
  MachineCompliance compliance = 15; // Vắng khi Máy chỉ còn lịch sử.

// Thêm vào message ListMachinesRequest:
  string compliance = 13; // ok, violated hoặc unknown; rỗng là không lọc.
  string compliance_rule = 14; // Một tiêu chí: compliance áp cho đúng tiêu chí đó. Có mà thiếu compliance thì INVALID_ARGUMENT.
  string agent_version = 15; // Đúng bằng phiên bản Agent khai; rỗng là không lọc.

// Các khai báo mới:
// Đánh giá của một Máy.
message MachineCompliance {
  string result = 1; // ok, violated hoặc unknown.
  repeated MachineRule rules = 2; // Đủ sáu tiêu chí.
}

message MachineRule {
  string rule = 1; // Như RuleCount.rule.
  string result = 2; // ok, violated hoặc unknown.
  google.protobuf.Timestamp since = 3; // Vi phạm tính từ mốc này, để trang ghi "không thấy từ 06/01". Ở content và agent_version thì đã trừ quãng bị chặn (mục 3.5). Vắng khi không vi phạm.
}
```

`upgrade_state` nhận thêm giá trị `none`. Số 11 và 12 của `ListMachinesRequest`, 13 và 14 của `Machine` thuộc 06.20 và LLD 9.4.

### 9.2 Alert Management

Thêm vào `alert_management.proto` (06.19 giữ bản gốc):

```proto
// Thêm vào message AlertFilter:
  string under_group_id = 13; // Nhóm đang chọn, gồm nhóm con; Alert Management tự bung (LLD 9.14 mục 6.1). Có mặt thì group_id và group_ids bị bỏ qua. Ngoài phạm vi thì PERMISSION_DENIED.
  uint32 observable_type_id = 14; // 2 (IP), 4 (tài khoản) hoặc 8 (mã băm); 0 là không lọc.
  string observable_value = 15; // Khớp đúng, không phân biệt hoa thường. Phải đi cùng observable_type_id.

// Thêm vào service AlertManagementService:
  // Mười đối tượng ở nhiều Máy nhất. Lỗi như CountAlerts, thêm RESOURCE_EXHAUSTED khi hàng chờ của các câu đếm đầy, và UNAVAILABLE
  // (GROUP_TREE_NOT_READY) khi có under_group_id mà chưa chép được cây nhóm lần nào.
  rpc ListTopObservables(ListTopObservablesRequest) returns (ListTopObservablesResponse);
  // Bảng mức độ × trạng thái, số còn tiếp diễn và năm cảnh báo Mới chờ lâu nhất. Lỗi như trên.
  rpc GetHandlingSummary(GetHandlingSummaryRequest) returns (GetHandlingSummaryResponse);

// Các khai báo mới:
message ListTopObservablesRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string under_group_id = 2; // Như AlertFilter.under_group_id.
  uint32 hours = 3; // 24, 168 hoặc 720; giá trị khác thì INVALID_ARGUMENT.
}

message ListTopObservablesResponse {
  google.protobuf.Timestamp as_of = 1; // Giờ của số liệu, cũng là cuối khoảng.
  google.protobuf.Timestamp from = 2; // Đầu khoảng thật; muộn hơn as_of trừ hours khi bị cắt.
  bool truncated = 3; // true: có hơn 100.000 cảnh báo nên chỉ tính từ from.
  repeated TopObservable items = 4; // Tối đa 10.
}

message TopObservable {
  uint32 type_id = 1; // 2, 4 hoặc 8.
  string value = 2; // Chữ thường.
  uint32 machines = 3; // Số bản cài khác nhau trong các cảnh báo có đối tượng này, trong phạm vi.
  uint32 alerts = 4; // Số cảnh báo; bằng số dòng của danh sách mở ra.
}

message GetHandlingSummaryRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string under_group_id = 2; // Như AlertFilter.under_group_id.
  uint32 hours = 3; // Như ListTopObservablesRequest.
}

message GetHandlingSummaryResponse {
  google.protobuf.Timestamp as_of = 1; // Giờ của số liệu.
  google.protobuf.Timestamp from = 2; // Đầu khoảng của tallies và still_active.
  repeated AlertTally tallies = 3; // Chỉ các cặp có ít nhất một cảnh báo.
  uint64 still_active = 4; // Đã xử lý nhưng còn tiếp diễn.
  repeated WaitingAlert oldest_new = 5; // Tối đa 5, cũ trước. Không theo hours.
}

message WaitingAlert {
  string alert_id = 1; // Mở trang chi tiết.
  string title = 2;
  uint32 severity_id = 3;
  google.protobuf.Timestamp created_at = 4; // Bắt đầu chờ.
}
```

`as_of` ở đây là giờ PostgreSQL của Alert Management, làm tròn xuống mili giây: `created_at` và `last_received_at` do cùng đồng hồ đó ghi.

### 9.3 REST

| Tuyến | Gọi | Hành động phân quyền | Lỗi riêng |
| --- | --- | --- | --- |
| `GET /api/v1/dashboard/machines?group_id=` | `GetMachineSummary` | `machines.read` | — |
| `GET /api/v1/dashboard/trend?group_id=&days=` | `GetComplianceTrend` | `machines.read` | 400 khi `days` ngoài 1–365 |
| `GET /api/v1/dashboard/objects?group_id=&hours=` | `ListTopObservables` | `alerts.read` | 503 `GROUP_TREE_NOT_READY` |
| `GET /api/v1/dashboard/alerts?group_id=&hours=` | `GetHandlingSummary` | `alerts.read` | 503 `GROUP_TREE_NOT_READY` |
| `GET /api/v1/compliance-thresholds` | `GetComplianceThresholds` | `machines.read` | — |
| `PUT /api/v1/compliance-thresholds` | `UpdateComplianceThresholds` | `compliance_thresholds.write` (mới) | 409 `COMPLIANCE_THRESHOLDS_CHANGED`; 400 |

- `GET /machines` thêm `compliance`, `rule`, `agent_version` và giá trị `upgrade_state=none`; mỗi Máy thêm `compliance`.
- `GET /alerts` thêm `object_type` (`hash`, `ip`, `account`) và `object`. `group_id` gửi thẳng sang Alert Management thay vì hỏi Agent Management trước.
- Hàng chờ đầy, hoặc một người đã có bốn yêu cầu đang chạy hay đang chờ, thì 503 `DASHBOARD_BUSY`. Trang tự thử lại một lần sau 5 tới 10 giây chọn ngẫu nhiên, để các trình duyệt không cùng quay lại một lúc; vẫn bận thì đợi lượt làm mới kế tiếp.
- Mỗi tuyến một lời gọi gRPC, hạn 5 giây. Gateway không gộp, không giữ lại kết quả nào.
- 04.3 và ADR 0020 viết "API Gateway hỏi song song". Ở đây trình duyệt gọi song song bốn tuyến qua một kết nối HTTP/2, mỗi tuyến một service. Ý của quyết định giữ nguyên: mỗi service đếm phần của mình, một service dừng chỉ mất khối của nó (Đ6).

### 9.4 Bản cũ gặp bản mới

Thứ tự nâng cấp như mọi phase: Identity & Access, Agent Management, Alert Management, rồi API Gateway kèm Console.

| Tình huống | Kết quả |
| --- | --- |
| Gateway mới, Agent Management cũ | Tuyến mới nhận `UNIMPLEMENTED`, khối báo lỗi. `GET /machines` có `compliance` hoặc `agent_version` thì bản cũ **bỏ qua** trường lạ và trả mọi Máy trong phạm vi. Gateway chặn bằng cách so lại từng Máy với bộ lọc đã gửi: `compliance.result` (hoặc kết quả của đúng `rule`) và `agent_version`. Một Máy không khớp thì trả 503. `upgrade_state=none` thì bản cũ tự từ chối bằng 400 |
| Gateway mới, Alert Management cũ | Hai khối báo lỗi. `GET /alerts` có `under_group_id` hoặc bộ lọc đối tượng thì bản cũ bỏ qua và trả **mọi cảnh báo trong phạm vi**. Không lộ gì ngoài quyền, nhưng sai bộ lọc. Vì vậy phải nâng Alert Management trước; `make lab-upgrade` kiểm thứ tự này |
| Gateway cũ, service mới | `group_ids` cũ vẫn chạy như trước |
| Hai bản Agent Management cùng chạy | Bản cũ không ghi số liệu theo ngày. Bản mới ghi; khoá chính vẫn giữ mỗi ngày một bản. Bản cũ cũng không xoá mốc lúc Agent báo; vòng quét của bản mới xoá, chậm nhất một phút |
| Agent bản cũ sau khi nâng server | Không khai mục mới thì là "Chưa biết", không thành không đạt hàng loạt |
| Máy đang đi sau sẵn lúc nâng server | Đếm từ lượt quét đầu tiên sau khi nâng. Không Máy nào thành không đạt ở ba tiêu chí của Q45 chỉ vì nâng cấp; Máy kẹt sẵn hiện ra sau 24 giờ, 3 ngày, 7 ngày. Món đang bị chặn sẵn thì đếm từ lúc hết chặn. Riêng mục đang áp dụng lỗi thì không đạt ngay, vì tiêu chí đó không có hạn |

## 10. Quyền và kiểm toán

| Hành động | Administrator | SOC Analyst | Read-only | Phạm vi | Kiểm toán |
| --- | --- | --- | --- | --- | --- |
| Xem bốn khối, xu hướng, đánh giá của Máy | Có | Có | Có | Chỉ Máy và cảnh báo trong nhóm được cấp | Không ghi, như các trang danh sách |
| Chọn nhóm ngoài phạm vi | 403 | 403 | 403 | — | `agent_group.read`, thất bại, `FORBIDDEN` |
| Xem mốc đánh giá | Có | Có | Có | Không theo nhóm: mốc không chứa dữ liệu của nhóm nào | Không ghi |
| Đổi mốc đánh giá | Có, khi có phạm vi toàn bộ | 403 | 403 | Toàn bộ | `compliance_thresholds.update`, mốc cũ và mới. Bị từ chối cũng ghi |

- Các RPC mới vào danh sách danh tính được phép của hai service, chỉ cho API Gateway. Quên dòng này thì mọi lời gọi bị `PERMISSION_DENIED`. Report Service được thêm ở ticket 30.
- Mọi câu đếm luôn có điều kiện phạm vi, kể cả cho người có mọi nhóm: không có nhánh nào để quên.
- Người chỉ được cấp nhóm con thấy số của nhóm con, và trang không nói tổng của cả tổ chức. Tên nhóm cha hiện ở ô chọn nhóm theo quy tắc đang có của trang Nhóm.
- Trang tự làm mới 403 thì dừng hỏi lại, để không ghi một dòng kiểm toán mỗi phút.

## 11. Trang

Mục mới **Dashboard** ở thanh điều hướng, đường dẫn `/dashboard`, cho cả ba vai trò. Đăng nhập xong vẫn vào trang Cảnh báo (Q10). Đầu trang có ô chọn nhóm và khoảng thời gian; cả hai nằm trên đường dẫn, nên gửi liên kết cho đồng nghiệp là họ thấy đúng thứ mình đang xem, trong phạm vi của họ.

| Khối | Bình thường | Trống |
| --- | --- | --- |
| Tình trạng bảo vệ | Ba số lớn Đạt, Không đạt, Chưa biết. Dưới là sáu dòng tiêu chí với số vi phạm và số chưa biết, kèm câu "Một Máy có thể vi phạm nhiều tiêu chí". Dưới nữa là xu hướng 30 ngày | "Chưa có Máy nào trong nhóm này" |
| Cài đặt Agent | Kết nối, phiên bản, nâng cấp, bộ nhận diện: mỗi phần một danh sách thanh ngang có số | Như trên |
| Đối tượng nguy hại | Bảng 10 dòng: loại, giá trị, Máy trong cảnh báo, cảnh báo | "Không có đối tượng nào trong 24 giờ qua" |
| Tình hình xử lý | Bảng 4 mức × 4 trạng thái có tổng, số còn tiếp diễn, năm cảnh báo chờ lâu nhất | "Không có cảnh báo nào trong 24 giờ qua"; "Không còn cảnh báo Mới nào" |

- **Mỗi khối** ghi "Số liệu lúc 09:00:12" từ `as_of`. Khối theo khoảng thời gian ghi thêm khoảng của nó; ba khối còn lại không đổi khi đổi khoảng, và ghi "Lúc này".
- **Tự làm mới** mỗi 60 giây, chỉ khi thẻ đang hiện. Tuyến đọc không gia hạn phiên: chỉ thao tác của người dùng gửi `POST /auth/session/activity`. Người bỏ máy vẫn bị đăng xuất đúng hạn.
- **Lỗi một khối**: khối đó ghi "Chưa đọc được. Lần cuối đọc được lúc 09:00:12", giữ số cũ dưới lớp mờ kèm nút **Thử lại**; các khối khác không đổi. Lần đầu đã lỗi thì không có số nào để giữ.
- **Xu hướng**: mỗi ngày một cột chồng ba phần, mỗi phần có màu **và** hoạ tiết khác nhau, kèm chú giải bằng chữ. Ngày thiếu là khoảng trống có viền đứt và chữ "Không có số liệu"; ngày ghi muộn có dấu và chữ "ghi lúc 07:31". Ngày mốc đánh giá đổi có vạch đứng: "Đổi mốc kết nối từ 7 thành 14 ngày". Nút **Xem dạng bảng** đổi biểu đồ thành bảng có tiêu đề cột; trình đọc màn hình luôn đọc được bảng này. Vẽ bằng SVG trong Console, không thêm thư viện.
- **Mốc đánh giá Máy** mở từ khối đầu. Ai cũng xem được; chỉ Administrator có phạm vi toàn bộ thấy nút **Lưu**. Trước khi lưu, trang nhắc "Áp cho cả tổ chức, có hiệu lực ngay". Có người lưu trước thì hiện mốc mới của họ và để người dùng chọn lại.
- Không màu nào đứng một mình: mọi trạng thái có chữ. Số dùng phông chữ số đều bề rộng.

## 12. Hành vi khi lỗi

| Tình huống | Hệ thống | Người dùng thấy |
| --- | --- | --- |
| Agent Management dừng hoặc chậm quá 5 giây | Hai tuyến về Máy trả 503 | Khối Tình trạng bảo vệ, Cài đặt Agent và xu hướng báo lỗi. Hai khối cảnh báo và trang Cảnh báo chạy, kể cả khi đang chọn nhóm |
| Alert Management dừng | Hai tuyến về cảnh báo trả 503 | Hai khối cảnh báo báo lỗi; phần còn lại chạy |
| Identity & Access dừng | Mọi tuyến trả 503 vì không kiểm được phiên | Cả trang báo lỗi, như mọi trang khác |
| Update Service dừng | Không gọi tới: danh mục gói đã chép sang Agent Management | Không đổi |
| Redpanda hoặc Agent Gateway dừng lâu | Máy mất kết nối giữ trạng thái lớp bảo vệ cuối cùng (LLD 9.4 mục 24). Mốc kết nối tính bằng ngày | Số "Mất kết nối" tăng. Không thành không đạt hàng loạt trong 7 ngày đầu |
| ClickHouse dừng | Không dùng tới | Không đổi |
| PostgreSQL của một service dừng | Service đó trả 503. Số liệu theo ngày: lượt ghi hỏng, phút sau thử lại, ghi bù trong ngày | Như service đó dừng |
| Câu đếm quá 5 giây | PostgreSQL huỷ câu, trả `DEADLINE_EXCEEDED` | Khối đó báo lỗi, có **Thử lại** |
| Hơn hai câu đếm cùng lúc trên một service | Câu thứ ba xếp hàng trong hạn 5 giây; quá 20 câu đang chờ thì từ chối ngay | "Đang bận. Sẽ tự thử lại" |
| Nhóm đang chọn bị xoá | Đọc theo nhóm đã xoá: 0 Máy hiện tại, còn số liệu cũ và cảnh báo cũ | "Nhóm này đã bị xoá", vẫn xem được số cũ |
| Chưa chép được cây nhóm lần nào | 503 `GROUP_TREE_NOT_READY` khi có chọn nhóm | "Chưa đọc được cây nhóm. Bỏ chọn nhóm để xem toàn bộ" |
| Hai Administrator cùng đổi mốc | Người sau nhận 409 | Thấy mốc của người trước, chọn lại |
| Hai đồng hồ lệch quá 2 phút | Không ghi số liệu theo ngày. Vòng quét chỉ xoá mốc của món đã hết nợ, không ghi giờ nào; log và số đo | Ngày đó thành trống nếu không sửa kịp. Máy mới đi sau chưa bị đếm hạn |
| Administrator ngừng phiên bản hay tạm dừng bộ nhận diện; gói rời kho; đang khoá nâng cấp | Hạn của món đó đứng lại (Q47) | Số Không đạt giảm ngay, rồi tăng lại ngay khi hết chặn. Khối Cài đặt Agent vẫn đếm theo phiên bản Máy đang chạy |
| Vòng quét mốc hỏng lâu | Máy mới đi sau không có mốc nên không bao giờ quá hạn; Máy đã có mốc vẫn đếm, kể cả khi món cũ đã hết nợ và server đã giao món khác, hay khi server vừa bắt đầu chặn. Số đo ở mục 13 báo sau 10 phút | Số Không đạt đứng yên hoặc giảm dần, nên phải nhìn số đo. Vài Máy có thể bị chê oan sau quãng đó; cách xử lý ở mục 13 |
| Không ghi được mốc lúc Agent báo | Cả giao dịch hỏng, và đi theo cách xử lý lỗi database đang có của chỗ đó. Không bỏ qua lỗi: sau một câu hỏng thì PostgreSQL không cho giao dịch đó commit nữa | Trạng thái Máy cập nhật chậm hơn |
| Nhiều Máy bật lại cùng lúc sau kỳ nghỉ | Đếm tới lần cuối thấy Máy, và lần đó vừa thành bây giờ | Số Không đạt nhô lên rồi hạ xuống khi từng Máy tải xong. **Người dùng đã chấp nhận** (Q45) |
| Khôi phục PostgreSQL của Agent Management | Mốc đánh giá và số liệu theo ngày về lúc sao lưu. Chờ một giờ mới ghi bù hôm nay. Mọi món nợ đếm lại từ lúc mở dịch vụ, vì `command restored` xoá hết mốc (mục 3.7) | Các ngày sau lúc sao lưu trống. Kiểm toán cho biết mốc đã đổi thế nào. Máy kẹt sẵn đạt lại, rồi không đạt sau 24 giờ, 3 ngày, 7 ngày |
| Khôi phục PostgreSQL của Alert Management | Cảnh báo mất từ lúc sao lưu được nhận lại từ topic nếu còn trong hạn (06.19 mục 3.4) | Số tăng dần trở lại |

## 13. Cấu hình, số đo, triển khai

Không có biến môi trường mới. Một biến đang tuỳ chọn thành **bắt buộc**: `EDR_ALERT_MANAGEMENT_AGENT_MANAGEMENT_ADDR`, nơi Alert Management chép cây nhóm. Hiện nay để trống thì chỉ quy tắc email theo nhóm không chạy; sau LLD này thì cả trang Cảnh báo lẫn hai khối đều trả 503 mỗi khi chọn nhóm. Vì vậy để trống thì service không khởi động và lỗi nói đúng tên biến. Compose đã khai biến này. Giờ ghi 03:00, 365 ngày, 100.000 cảnh báo, hai câu cùng lúc và hàng chờ 20 là hằng trong mã, đổi thì phải đo lại.

**Giới hạn cùng lúc (Đ11).** Mỗi tiến trình có một bộ đếm hai chỗ cho các câu đếm của dashboard, riêng với danh sách và chi tiết. Nhóm kết nối tới PostgreSQL có 10 kết nối; hai chỗ để lại tám cho việc nhận tin của Agent. Yêu cầu xếp hàng **trước** khi lấy kết nối. Mỗi người chỉ được bốn yêu cầu đang chạy hoặc đang chờ trên một tiến trình, đủ cho hai trang cùng làm mới; người mở hai mươi thẻ không chiếm hết hàng chờ của người khác. Việc ghi 03:00 không qua bộ đếm này.

| Số đo | Loại, nhãn | Cần chú ý khi |
| --- | --- | --- |
| `edr_agent_management_dashboard_query_seconds` | Histogram, `query` = `summary`, `trend` | p95 quá 1 giây |
| `edr_alert_dashboard_query_seconds` | Histogram, `query` = `objects`, `handling` | p95 quá 2 giây (Q35) |
| `edr_agent_management_dashboard_rejected_total`, `edr_alert_dashboard_rejected_total` | Counter | Tăng đều: cần thêm tiến trình, không phải thêm chỗ |
| `edr_agent_management_compliance_day_recorded_timestamp_seconds` | Gauge, `recorded_at` của ngày mới nhất không ở tương lai | Quá 26 giờ: hôm nay chưa ghi được |
| `edr_agent_management_compliance_day_skipped_total` | Counter, `reason` = `clock_skew`, `error` | Khác 0 sau 03:10 |
| `edr_agent_management_compliance_day_replaced_total` | Counter | Khác 0: đồng hồ từng chạy sai, và câu 1 ở mục 5.2 đã thay một ngày |
| `edr_agent_management_behind_swept_timestamp_seconds` | Gauge, giờ của lượt quét mốc gần nhất mà mọi lô đều xong và được ghi mốc mới | Quá 10 phút: Máy mới đi sau không bị đếm hạn (mục 3.6). Log cho biết là hai đồng hồ lệch hay câu bị lỗi |
| `edr_agent_management_behind_sweep_seconds` | Histogram, thời gian một lượt quét mốc | p95 quá 10 giây |
| `edr_agent_management_behind_future_agents` | Gauge, số bản cài có mốc hoặc giờ bắt đầu chặn muộn hơn giờ của lượt quét quá 2 phút; đếm sau mỗi lượt | Khác 0 quá một ngày: đồng hồ PostgreSQL từng chạy sớm, các Máy đó không bị đếm hạn. Chạy câu cuối mục này |

**Triển khai.** Hai migration của Agent Management: ở ticket 26 là hai bảng `compliance_threshold` và `agent_behind`, ở ticket 29 là hai bảng `compliance_day*`. Không bảng nào đang có dữ liệu bị sửa. Khoá ngoại của `agent_behind` chặn ghi vào bảng `agent` trong lúc tạo bảng, vài mili giây khi không ai giữ khoá; quá 5 giây không lấy được khoá thì migration lỗi và chạy lại được. Một migration của Alert Management: index `alert_new_oldest` ở ticket 28, dựng không khoá bảng (0,6 giây và 39 MB với 600.000 cảnh báo Mới). Số tệp của cả ba lấy kế tiếp lúc viết mã: ticket khác cũng đang thêm migration.

Lượt quét đầu tiên sau khi nâng cấp ghi mốc cho mọi Máy đang đi sau. 10.000 Máy cùng cần mốc thì mất 5–10 giây, theo lô 200 Máy, và bỏ qua Máy đang bị khoá (mục 18.2).

**Đường lùi.** Lùi mã mà không lùi schema: bản cũ không biết các bảng mới, và không bị index mới cản. Số liệu các ngày chạy bản cũ sẽ trống. Chạy `Down` thì mất lịch sử.

Bản cũ không ghi và không xoá mốc, nên mốc trong `agent_behind` cũ dần, và lần chặn nào xảy ra lúc đó cũng không được ghi. **Trước khi nâng lại, xoá hết mốc** để không Máy nào bị tính từ một lần đi sau đã qua: dừng bản cũ, chạy bằng tay câu 5 ở mục 3.6, rồi bật bản mới. Lượt quét đầu tiên ghi mốc mới cho Máy còn nợ.

**Vòng quét từng hỏng nhiều giờ** (câu bị lỗi, không phải hai đồng hồ lệch nhau). Trong quãng đó, mốc của một món đã hết nợ có thể còn nằm lại và tính cho món sau, và một lần chặn có thể bị đếm vào hạn (mục 3.7). Không xoá hết mốc: làm vậy thì mọi Máy kẹt thật được đếm lại từ đầu. Khi vòng quét đã chạy lại, mở trang Kiểm toán, lọc theo quãng đó, và tìm hai loại việc:

| Trong quãng đó có ai, hay có gì | Món | Làm gì |
| --- | --- | --- |
| Bỏ phiên bản đích, hay đổi về bản các Máy đang chạy | `agent_version` | Xoá mốc, câu thứ nhất |
| Quay lại bản trước, bỏ đợt thử | `content` | Xoá mốc, câu thứ nhất |
| Sửa một mục policy rồi sửa lại như cũ | Đúng mục đó | Xoá mốc, câu thứ nhất, bỏ hai cột `_blocked_at` và `_kept` vì policy không có |
| **Bắt đầu** chặn: phiên bản bị ngừng, nâng cấp bị khoá; gói của nó rời kho | `agent_version` | Trừ quãng bị chặn, câu thứ hai |
| **Bắt đầu** chặn: tạm dừng bản đang phát hành; gói rời kho | `content` | Trừ quãng bị chặn, câu thứ hai |

Không có việc nào thì không phải làm gì: các mốc cũ vẫn đúng. Mở chặn trong quãng đó, mà vòng quét đã ghi lúc bắt đầu chặn từ trước khi hỏng, cũng không phải làm gì: hạn đứng lại tới lượt quét kế tiếp. Gói rời kho không có ở trang Kiểm toán mà ở cảnh báo của 06.20.

Ba câu chạy tay dưới đây đều chạy **trong một giao dịch mở đầu bằng câu khoá**, không phải dừng vòng quét. Thiếu câu khoá thì vòng quét đang chạy dở có thể ghi đè số cũ lên số vừa sửa:

```sql
BEGIN;
-- Khoá các Máy trước, theo đúng thứ tự của câu 2 ở mục 3.6. Vòng quét gặp Máy đang bị khoá thì bỏ qua; Agent báo và chuyển nhóm thì chờ. Câu này phải
-- đứng riêng, trước câu sửa: câu sửa nhìn database từ sau lúc khoá xong nên thấy mọi mốc vòng quét vừa ghi. $1: các nhóm bị ảnh hưởng, kể cả
-- nhóm con; NULL là mọi nhóm.
SELECT count(*) FROM (SELECT 1 FROM agent WHERE $1::uuid[] IS NULL OR group_id = ANY($1::uuid[]) ORDER BY agent_id FOR NO KEY UPDATE) AS locked;
-- Một trong ba câu dưới đây, rồi COMMIT ngay: Agent của các Máy đó không mở được phiên trong lúc này. Trên 10.000 Máy, cả giao dịch mất chừng 10 ms (mục 18.2).
```

```sql
-- Chạy sau khi vòng quét đã chạy lại. $1 như trên. $2: lúc vòng quét bắt đầu hỏng, là giá trị đứng yên của behind_swept_timestamp trong quãng đó.
-- Thay agent_version bằng món ở bảng trên. Máy còn nợ thì lượt quét kế tiếp ghi mốc mới.
UPDATE agent_behind b SET agent_version = NULL, agent_version_blocked_at = NULL, agent_version_kept = NULL FROM agent a
WHERE a.agent_id = b.agent_id AND ($1::uuid[] IS NULL OR a.group_id = ANY($1::uuid[])) AND b.agent_version <= $2;
```

```sql
-- Như trên, $2: lúc server bắt đầu chặn, đọc ở trang Kiểm toán hay ở cảnh báo; $3: lúc vòng quét chạy lại, hoặc lúc hết chặn nếu sớm hơn. Quãng từ $2
-- tới $3 đã bị đếm nhầm: trừ nó ở cả hai chỗ đang giữ thời gian, mốc và phần đã đếm. Chạy ĐÚNG MỘT LẦN cho mỗi lần chặn, vì chạy lại là trừ
-- thêm lần nữa. Đúng cho cả ba trường hợp: còn đang chặn, vừa mở, đã mở từ lâu.
UPDATE agent_behind b SET
  agent_version = LEAST(b.agent_version + ($3::timestamptz - $2::timestamptz), b.agent_version_blocked_at, now()), -- Mốc không được ở tương lai hay muộn hơn lúc bắt đầu chặn. LEAST bỏ qua NULL.
  agent_version_kept = CASE WHEN b.agent_version_kept IS NOT NULL THEN GREATEST(b.agent_version_kept - ($3::timestamptz - $2::timestamptz), interval '0') END
FROM agent a
WHERE a.agent_id = b.agent_id AND ($1::uuid[] IS NULL OR a.group_id = ANY($1::uuid[]))
  AND (b.agent_version <= $2 OR b.agent_version_kept IS NOT NULL); -- Vế sau: mốc đã được dời qua khỏi $2 lúc hết chặn thì vẫn phải trừ.
```

Cả hai câu có lợi cho Máy khi không biết chắc. Câu thứ nhất làm Máy kẹt thật ở các nhóm đó được đếm lại. Câu thứ hai trừ đúng cho Máy đang bật. Máy đã tắt từ trước lúc chặn thì tạm bị trừ thừa, nhiều nhất bằng quãng đó, nên có thể hiện Đạt trong lúc còn tắt; nó bật lại thì số đếm đúng trở lại. Để tự động thì phải lưu giờ quét cuối trong database và đoán món nào đã gián đoạn; việc này hiếm và đã có cảnh báo sau 10 phút, nên chưa làm.

**Đồng hồ PostgreSQL từng chạy sớm nhiều ngày.** Mốc hay giờ bắt đầu chặn ghi lúc đó nằm ở tương lai và không tự hết (mục 3.7); số đo `behind_future_agents` cho biết còn bao nhiêu. Khi đã chắc đồng hồ đúng, sửa riêng các giờ ấy:

```sql
-- Chạy bằng tay, sau khi đồng hồ đã đúng, cũng sau câu khoá với $1 là NULL. Chỉ đụng giờ còn ở tương lai. Mốc ở tương lai thì bỏ, và lượt quét kế tiếp ghi lại từ lúc đó; món từng bị chặn
-- thì không bỏ mà đếm tiếp từ phần đã giữ. Giờ bắt đầu chặn ở tương lai thì thành bây giờ. Mốc khác của cùng Máy giữ nguyên. Câu này đủ một mình: ngoài
-- agent_behind không còn giờ nào quyết định lúc món nợ bắt đầu (mục 3.5).
UPDATE agent_behind SET
  scan_schedule = CASE WHEN scan_schedule <= now() THEN scan_schedule END, scan_exclusions = CASE WHEN scan_exclusions <= now() THEN scan_exclusions END,
  app_blocks = CASE WHEN app_blocks <= now() THEN app_blocks END, file_exceptions = CASE WHEN file_exceptions <= now() THEN file_exceptions END,
  content = CASE WHEN content <= now() THEN content ELSE now() - content_kept END,
  content_blocked_at = CASE WHEN content <= now() OR content_kept IS NOT NULL THEN CASE WHEN content_blocked_at > now() THEN now() ELSE content_blocked_at END END,
  agent_version = CASE WHEN agent_version <= now() THEN agent_version ELSE now() - agent_version_kept END,
  agent_version_blocked_at = CASE WHEN agent_version <= now() OR agent_version_kept IS NOT NULL THEN CASE WHEN agent_version_blocked_at > now() THEN now() ELSE agent_version_blocked_at END END
WHERE GREATEST(scan_schedule, scan_exclusions, app_blocks, file_exceptions, content, content_blocked_at, agent_version, agent_version_blocked_at) > now(); -- GREATEST bỏ qua NULL.
```

## 14. Kiểm thử

Mọi bài SQL chạy trên PostgreSQL 16 thật, bằng role runtime. Cột "Đối chứng" là lỗi cố ý đưa vào để chắc rằng bài bắt được.

| # | Seam | Kịch bản | Dấu hiệu đúng | Đối chứng |
| --- | --- | --- | --- | --- |
| 1 | Chuỗi mục 3.2 | Mỗi tiêu chí: ngay trước mốc, đúng mốc, ngay sau mốc một giây | Đạt, đạt, vi phạm | Đổi `>` thành `>=`: ca đúng mốc phải đỏ |
| 2 | Như trên | Đủ mọi giá trị của `protection.state`, `held`, `cstate.state`, `up.state`, `va.blocked`. Policy: Agent không khai một mục, mà lịch quét đổi 2 giờ trước; đổi 25 giờ trước; mục khác áp dụng lỗi | Đúng bảng mục 3.1. Policy: chưa biết; vi phạm; vi phạm | Bỏ nhánh `no_content`; đọc `ps.policy_state` thay cho `duty.unsupported`; bỏ từng trạng thái khỏi `owing`; thêm `higher` vào `owing` |
| 3 | Như trên | Máy vừa vi phạm vừa chưa biết; chỉ chưa biết; không gì cả | Không đạt; chưa biết; đạt | Đổi thứ tự hai nhánh của `verdict` |
| 4 | Như trên | Agent Phase 1 không khai mục nào, đăng ký 200 ngày trước, vẫn online (mục 9.4) | Chưa biết, không phải không đạt | Bỏ nhánh `unknown` của quét |
| 5 | Như trên | Máy kẹt 5 ngày, phiên bản đích bị ngừng 10 ngày rồi mở; Máy đã quá hạn từ trước; Máy nâng cấp hỏng trong lúc ngừng (Đ2, Q47) | Không vi phạm lúc ngừng, kể cả Máy đã quá hạn hay đã hỏng. Mở ra: vi phạm đúng sau 2 ngày nữa; Máy đã quá hạn thì vi phạm ngay, trước cả lượt quét | Bỏ `va.blocked IS NULL`; không trừ quãng bị chặn; coi bị chặn là hết nợ |
| 6 | Như trên | Mười một dòng của bảng ở mục 3.5 (Đ3, Q45, Q47, Q48). Giờ đăng ký, giờ chuyển nhóm, giờ khôi phục nằm sau mốc, kể cả ở tương lai 60 ngày; `last_seen_at` ở tương lai | Đúng cột Kết quả; ba giờ đó không đổi kết quả ở món nào; không đếm quá `as_of` | Đếm tới bây giờ; bỏ mốc đã lưu, ở từng món; so mốc với từng giờ trong ba giờ đó; `GREATEST` thay cho `LEAST` ở policy |
| 7 | Mục 3.3 | `MachineContent.overdue` của mọi Máy ở trang Máy so với `rule.content`; có Máy tắt 6 ngày mà ngày nào cũng có bản mới. `cstate.state` tự nó đã có bài của ticket 16 | Bằng nhau; Máy đó không quá hạn | Giữ `clate.overdue` |
| 8 | Mục 4 so với `ListMachines` | Với mọi con số ở bảng mục 7 về Máy, đi hết các trang của danh sách | Số dòng bằng con số; `as_of` giữ cố định | Bỏ một điều kiện phạm vi |
| 9 | Mục 4, quyền | Người được cấp nhóm cha mà không được nhóm con; chọn nhóm ngoài phạm vi | Chỉ số của nhóm cha; 403 và một dòng kiểm toán | Bỏ `$5` |
| 10 | Mục 5.2 | 8 tiến trình cùng ghi; một tiến trình chết sau câu 2 (Đ4) | Một dòng ngày, đủ dòng nhóm; ngày vẫn được ghi | Bỏ `ON CONFLICT`; ghi câu 2 và 3 ở hai giao dịch |
| 11 | Như trên | Giờ truyền vào: 02:59, 03:00, 23:59, 00:01; lùi về 01:00 và 09:00 của ngày cũ; **lùi về 01:00 của ngày mới nhất, chưa có ngày nào sau**, rồi sửa giờ trước và sau nửa đêm; lùi về một ngày trống rồi chạy qua nửa đêm; tới 10 ngày rồi về, tới đúng các ngày đó; tới vài giờ qua nửa đêm; **22:00 nhảy tới 5 giờ, ghi "03:00:25" rồi sửa ngay**, sau đó 03:00 chạy đúng giờ, hoặc service tắt tới 07:00; lùi về hôm trước một lượt rồi sửa; năm giới hạn ở mục 5.3; **lùi về năm 2020 một lượt rồi sửa, sau đó lùi 3 ngày**; tám tiến trình cùng thay một dòng giả (Đ5) | Đúng hai bảng ở mục 5.3; không ngày nào đã có số mà thành trống | Bỏ câu 1: ngày đó giữ số cũ. Câu 1 chỉ xét giờ ghi: đồng hồ lùi xoá mất số đúng. Bỏ điều kiện 03:00, bỏ điều kiện khôi phục: ngày mới nhất trống. Bỏ câu 0: ngày 15 mang số của tối 14. Bỏ chặn 365 ngày: dòng năm 2020 làm mất số của ngày lùi về |
| 12 | Như trên | Tổng số riêng của mọi nhóm so với dòng toàn bộ ở mục 4, có nhóm mồ côi và nhóm đã xoá còn Máy | Bằng nhau | Đổi `LEFT JOIN tree` thành `JOIN` |
| 13 | Mục 5.4 | Dời "Kho" khỏi "Kế toán" rồi đọc lại; người chỉ có "Kế toán" | Số cũ không đổi; không gồm "Kho" | Dùng cây hiện tại thay cho `path` |
| 14 | Như trên | Ngày thiếu, ngày có nhóm 0 Máy, hôm nay trước 03:00 | Ba kết quả khác nhau | Đọc `recorded_at` NULL thành 0 |
| 15 | Mục 5.5 | Đồng hồ nhảy tới 400 ngày, đứng ở đó ba ngày và ghi ba dòng | Mất nhiều nhất ba ngày cũ nhất | Bỏ điều kiện 365 ngày mới hơn: mất cả năm |
| 16 | Mục 6.1 | Agent Management dừng, chọn nhóm cha (Đ7) | Hai khối và trang Cảnh báo đúng như lúc nó chạy | Gọi `ResolveGroupFilter` như cũ |
| 17 | Mục 6.2 | Đối tượng có ở cảnh báo sai, ở nhóm khác, ở cảnh báo hệ thống không gắn Máy, khác hoa thường; `SYSTEM`, `NT AUTHORITY\SYSTEM`, `LocalSystem`, `NT AUTHORITY\LocalService`, `CORP\system`, `127.0.0.1` (Đ8) | Đúng số Máy, số cảnh báo; danh sách mở ra bằng số cảnh báo; chỉ `CORP\system` còn trong xếp hạng | Bộ lọc không nối `alert_agent`; chỉ bỏ ba tên trần; bỏ mọi tên miền |
| 18 | Như trên | 100.000 và 100.001 cảnh báo trong khoảng; dồn ở nhóm khác (Đ9) | Không cắt; cắt và `truncated`; nhóm này không bị cắt | Bỏ câu 2 |
| 19 | Mục 6.3 | Cảnh báo Mới 20 ngày tuổi, chọn 24 giờ (Đ10) | Vẫn đứng đầu danh sách chờ | Thêm `from` vào câu |
| 20 | Mục 6.4 | So hai cách đếm trên dữ liệu ngẫu nhiên có cảnh báo chung | Bằng nhau từng ô | Bỏ vế thứ hai |
| 21 | Mục 8 | Hai người cùng đổi; giá trị ngoài giới hạn; Administrator một nhóm; kiểm toán hỏng | 409; 400; 403; không đổi | Bỏ `WHERE revision` |
| 22 | Mục 13 | 30 người cùng hỏi trong khi Agent đang gửi tin; một người gửi 30 yêu cầu (Đ11) | Nhiều nhất 2 câu chạy, 20 chờ, còn lại 503, việc nhận tin không chậm quá 20%; người thứ hai vẫn được phục vụ | Bỏ bộ đếm; bỏ trần theo người |
| 23 | Hiệu năng | 10.000 Máy, 1 triệu cảnh báo, 50 lượt mỗi tuyến (Đ1, Q35) | p95 dưới 2 giây; có trần 1 giây cho `summary` | Bỏ `OFFSET 0`, bật JIT |
| 24 | REST và Console | Dừng lần lượt từng service ở bảng mục 12 (Đ6) | Chỉ khối của nó báo lỗi | — |
| 25 | Console | Tự làm mới 40 phút không thao tác; thẻ ẩn | Phiên hết hạn đúng giờ; không gửi yêu cầu | — |
| 26 | Nâng cấp | Gateway mới với Agent Management cũ, có `compliance=`, rồi có `agent_version=` | 503, không phải mọi Máy | — |
| 27 | Mục 7, `ListMachines` | Đi hết các trang bằng câu chọn trang trước và bằng câu ghép thẳng, có 300 Máy trùng ba tên | Cùng dòng, cùng thứ tự, cùng đánh giá | Trang không xếp theo `machine_id`; bỏ `ORDER BY` ngoài cùng và tắt `enable_nestloop`, vì với kế hoạch mặc định thứ tự tình cờ còn đúng |
| 28 | Mục 3.4, `policyDutyJoin` | Nhóm vượt trần: Máy đã áp bản server đang giữ; chưa áp; áp dụng lỗi; còn nợ một mục khác; không khai mục đó (Đ2) | Đạt; không đạt sau 24 giờ; không đạt; không đạt; chưa biết | Đọc `ps.policy_state`; `held` xét cả vượt trần |
| 29 | Mục 6.3 | 600.000 cảnh báo Mới; người được cấp 1, 10, 100 nhóm và một nhóm không có cảnh báo; **người thấy mọi nhóm, chọn một nhóm không còn cảnh báo Mới**, chọn 8, 9 và 900 nhóm; tám lượt trên **cùng một kết nối** | Mỗi lượt dưới 1 giây, kể cả từ lượt thứ sáu. Câu khi chọn nhóm ra đúng năm dòng như câu thứ nhất thêm điều kiện nhóm | Bỏ `plan_cache_mode`; bỏ index; dùng một câu cho cả hai; `few` không đọc thừa một dòng |
| 30 | Console, mục 7 | Bấm từng ô, từng tổng của bảng Tình hình xử lý, khi có đủ bốn trạng thái | Số dòng bằng con số | Liên kết không có `status` |
| 31 | Mục 4, 7 | Agent không khai phiên bản | Nằm trong "Phiên bản khác hoặc không khai", không bấm được | — |
| 32 | Mục 13 | Alert Management khởi động khi `EDR_ALERT_MANAGEMENT_AGENT_MANAGEMENT_ADDR` trống | Không khởi động, lỗi nói đúng tên biến | — |
| 33 | Mục 3.5 | Gói của bản để so, rồi gói của phiên bản đích, rời kho lúc Máy đã quá hạn và lúc chưa; có lại; có lại với nội dung khác; gói chập chờn 14 ngày (Đ2, Q47) | Đạt ngay lúc rời; có lại thì đếm tiếp phần cũ. Chập chờn thì chỉ đếm những lúc có gói | Bỏ `cc.version IS NOT NULL`; bỏ `va.blocked IS NULL`; bỏ phép so `manifest_sha256` |
| 34 | Mục 3.7 | Mỗi dòng của bảng là một kịch bản chạy theo thời gian qua đúng các câu ở mục 3.6. Đọc kết quả trước và sau mỗi lượt quét ở cùng một giờ | Đúng cột Kết quả, ở đúng mốc và một giây sau. Lượt quét không bao giờ làm đổi kết quả đọc | Bỏ câu 3 ở chỗ Agent báo; lấy lúc giao bản thay cho lúc quét thấy; kéo mốc ở tương lai về bây giờ; `owing` của policy bỏ `failed`; và các đối chứng của ca 5, 6, 33, 50 tới 54 |
| 35 | Mục 3.5 | Đích đổi mỗi ngày; lần nào Agent cũng báo mục phiên bản "đã áp dụng" mà vẫn chạy bản cũ | Vi phạm 7 ngày sau lần đầu đi sau | Coi "đã áp dụng" là hết nợ |
| 36 | Mục 3.6 | Máy đi kịp giữa câu 1 và câu 2. Máy đi kịp giữa lúc giao dịch của lô mở và lúc câu 2 khoá được nó | Không ghi mốc | Ghi kết quả của câu 1; lô chạy `REPEATABLE READ` |
| 37 | Như trên | Hai tiến trình cùng quét; một Máy đang bị khoá; 15 giây trộn báo cáo, quét, chuyển 20 Máy một lần và đổi policy | Mỗi Máy một mốc. Vòng quét không chờ, chỉ bỏ qua Máy đó. Không khoá chéo, không lỗi; thêm một lượt thì không còn gì để ghi | Bỏ `SKIP LOCKED` |
| 38 | Như trên, mã Go | `OpenSession`, `ReportPolicy`, `applyStatus` của một Máy vừa đi kịp; của một Máy không có mốc | Mốc mất trong đúng giao dịch đó; không chạy câu 3 | Bỏ lời gọi ở từng chỗ, lần lượt |
| 39 | Như trên, hiệu năng | 10.000 Máy: lượt không có gì đổi; mọi Máy cùng cần mốc; câu 3 cho một Máy | Dưới 1 giây; mỗi lô dưới 0,5 giây; p95 dưới 50 ms | Câu 3 cho một Máy chạy với kế hoạch riêng |
| 40 | Mục 13 | Câu 5 rồi nâng lại. Câu sửa giờ ở tương lai, có Máy vừa có mốc đúng vừa có mốc tương lai, có món từng bị chặn, có giờ bắt đầu chặn ở tương lai | Lượt quét kế tiếp ghi lại; mốc đúng giữ nguyên; món từng bị chặn đếm tiếp từ phần đã giữ | Bỏ vế `now() - _kept`. Bỏ câu khoá: ca 59 |
| 41 | Mục 13 | Vòng quét lỗi ở một lô, rồi ở câu 1; đồng hồ lệch quá 2 phút; có mốc ở tương lai | Giờ của lượt trọn vẹn gần nhất không tiến; các lô khác vẫn được ghi; đếm đúng số mốc tương lai | Cập nhật số đo cả khi có lô lỗi |
| 42 | Mục 3.5 tới 3.7 | Khôi phục, chuyển nhóm, đăng ký đúng lúc đồng hồ chạy sớm 60 ngày, rồi giờ được sửa ngay | Khôi phục: đếm lại từ lượt quét kế tiếp. Chuyển nhóm: món còn nợ đếm tiếp. Quá hạn đúng sau 24 giờ; 60 ngày sau, khi giờ tới dấu đó, không có gì đổi | Bỏ câu 5 ở `command restored`; so mốc với từng giờ trong ba giờ đó |
| 43 | Mục 3.6 | Hai đồng hồ lệch nhau: bỏ đích, 17 ngày sau đặt đích khác; món nợ mới sinh ra; Agent báo xong một món khác | Mốc cũ bị xoá ngay lúc còn lệch; đích mới có đủ 7 ngày. Không mốc mới nào được ghi tới khi hết lệch, kể cả lúc Agent báo; mốc đúng còn nguyên | Bỏ hẳn lượt quét khi lệch; ghi mốc mới cả khi lệch |
| 44 | Mục 13 | Vòng quét hỏng 20 ngày. Một nhóm: đích bị bỏ rồi đặt đích khác. Nhóm khác: phiên bản bị ngừng, có khi đã Chạy tiếp trước lúc vòng quét chạy lại, có khi chưa. Mọi nơi khác không ai đổi gì. Rồi chạy đúng câu xử lý. Câu thứ hai chạy lúc còn chặn, vừa mở, và đã mở vài ngày | Trước khi xử lý thì chê oan. Sau đó món thứ nhất có đủ 7 ngày, món thứ hai đã trừ đúng quãng bị ngừng; mốc của món khác, của nhóm khác, và mốc ghi sau quãng hỏng còn nguyên | Bỏ `b.agent_version <= $2`; bỏ điều kiện nhóm; câu thứ hai không làm gì; và các đối chứng của ca 58 |
| 45 | Mục 3.7 | Agent thôi khai một mục policy rồi khai lại; `Status` thiếu phần `content` rồi có lại | Chưa biết trong lúc đó; khai lại thì có đủ hạn từ đầu | — |
| 46 | Mục 3.7 | Phiên bản bị ngừng rồi chạy tiếp giữa hai lượt quét: Máy không báo gì; Máy mở phiên đúng lúc đang ngừng. Máy mở phiên giữa một quãng chặn dài | Hai Máy đầu đếm tiếp như nhau. Máy thứ ba giữ đủ phần đã đếm và lúc bắt đầu chặn | Câu 3 lúc Agent báo coi bị chặn là hết nợ |
| 47 | Mục 5.2 | Dấu khôi phục ở tương lai 60 ngày; cùng lúc hôm nay có một dòng giả | 03:00 vẫn ghi, dòng giả vẫn được thay. Dấu mười phút trước thì vẫn đợi | Bỏ `restored_at <= $1` ở câu 1, ở câu 2 |
| 48 | Mục 3.6, mã Go | `command restored` thành công; hỏng ở câu cuối trước khi commit. Chuyển nhóm | Mốc mất cả mười cột trong đúng giao dịch đó; hỏng thì mốc còn nguyên. Chuyển nhóm không đổi dòng nào của `agent_behind` (Q48) | Bỏ lời gọi câu 5; câu 5 quên hai cột phụ; gọi câu 5 ở chỗ chuyển nhóm |
| 49 | Mục 3.5 tới 3.7 | **Mô phỏng ngẫu nhiên**: vài chục Máy, nhiều tuần, trộn ngẫu nhiên Máy tắt và bật, đi kịp, tự lùi, chuyển nhóm, đổi và bỏ đích, đổi policy, phát hành, **đợt thử (bắt đầu, giữ lại, cho đi tiếp, bỏ, ra mọi Máy), nạp hỏng, nâng hỏng, Thử lại từng Máy**, Quay lại, **mọi cách chặn và mở**, đổi hạn, lượt quét hỏng, lượt quét lúc lệch đồng hồ. So kết luận và thời gian đã đếm của từng Máy với một mô hình viết riêng từ lời Q45, Q47, Q48, không dùng lại SQL | Không lệch lần nào, tới từng micro giây; hạt giống của lần lệch được in ra để chạy lại | Từng đối chứng của ca 5, 46, 48, 50 tới 52, 55 tới 57. Trộn đều thì ít khi gặp đủ chuỗi việc của ca 55 và 57, nên một phần hạt giống phải dồn vào các việc đó, và bài in ra số lần gặp |
| 50 | Mục 3.5 | Máy kẹt 10 ngày, tắt, phiên bản bị ngừng 10 ngày rồi mở; ba lần chặn trong lúc Máy tắt; Máy bật lại giữa lúc chặn rồi tắt tiếp; hạn đổi thành 9 rồi 10 ngày | Luôn đếm đúng 10 ngày khi Máy còn tắt; bật lại thì trừ đúng các quãng bị chặn | Bỏ `_kept`; `_kept` không cắt ở lúc bắt đầu chặn; lần chặn sau quên `_kept` của lần trước |
| 51 | Như trên | Trong lúc bị chặn: bỏ đích, đích bằng bản đang chạy, Máy đi kịp, đổi sang đích khác. Đặt đích là một phiên bản đang ngừng | Ba việc đầu xoá mốc ngay. Đổi đích thì đếm tiếp. Món mới không có mốc cho tới khi mở | Hết nợ lúc bị chặn mà giữ mốc; bị chặn mà chưa nợ cũng ghi mốc |
| 52 | Như trên | Tạm dừng bộ nhận diện khi có bản trước: Máy ở bản trước, Máy thấp hơn, Máy lên bản trước trong lúc đó, Máy đã có bản mới. Rồi Chạy tiếp, hoặc Quay lại. Không có bản trước. Máy khoẻ tắt 5 ngày, lên bản trước lúc tạm dừng, rồi Chạy tiếp (việc mở 9) | Đúng các dòng của bảng mục 3.7; Máy cuối không đạt ngay, tới khi lên bản mới | Bỏ vế `cstate.state IN ('current', 'ahead')` |
| 53 | Mục 3.7 | Chặn và mở trong lúc hai đồng hồ lệch nhau; trong lúc đồng hồ PostgreSQL sai 7 giờ và 60 ngày, ở hai chiều | Lệch không quá quãng sai; phần đã giữ không mất | Ghi giờ cả khi lệch; giờ bắt đầu chặn ở tương lai kéo mốc lùi lại |
| 54 | Mục 3.6 | Hai vòng quét cùng thấy hết chặn trên 300 Máy, mười lần liền | Mốc chỉ dời một lần cho mỗi lần chặn | Không khoá Máy trước câu 3 |
| 55 | Mục 3.3, 3.5 | Máy hỏng 4.0.0 rồi chạy tốt 5.0.0; tạm dừng 5.0.0 hơn 3 ngày. Máy thử hỏng bản đang phát hành rồi chạy tốt bản đang thử. Cạnh đó một Máy hỏng 4.0.0 mà vẫn ở bản thấp hơn | Hai Máy đầu đạt và trang ghi "Cao hơn bản đang phát hành"; Máy thứ ba vẫn quá hạn và vẫn ghi "Không nạp được bản mới" | `failed` không so phiên bản |
| 56 | Mục 3.5 | Bản đang phát hành tạm dừng trong lúc có đợt thử: Máy thử ở bản trước, Máy thử thấp hơn, Máy ngoài nhóm thử, Máy thử đã có bản đang phát hành. Rồi giữ bản thử lại, cho đi tiếp | Hai Máy đầu quá hạn cùng lúc; hai Máy sau đạt. Giữ lại thì hạn đứng, cho đi tiếp thì chạy tiếp | Bỏ vế sau của `owing`; chỉ so với bản đang giao; chỉ so với bản đang phát hành |
| 57 | Mục 3.5 | Hai Máy nâng hỏng ở một phiên bản đang ngừng. Thử lại riêng một Máy, nó hỏng lần nữa, 9 ngày sau mới Chạy tiếp | Hạn của Máy đó chỉ chạy trong quãng được thử lại; sau đó cả hai cùng đạt, rồi cùng đếm tiếp | Bỏ vế `vh.halt_id IS NOT NULL` |
| 58 | Mục 13, câu thứ hai | Đi sau ngày 0, vòng quét hỏng ngày 3, chặn ngày 4, quét lại ngày 10, mở ngày 12 hoặc 25. Chạy câu lúc còn chặn, một giờ sau khi mở, vài ngày sau khi mở; một Máy bật, một Máy tắt từ ngày 2 | Mọi lúc chạy ra cùng một số: 4 ngày cộng quãng sau khi mở. Máy tắt không bao giờ bị đếm thừa, bật lại thì bằng Máy kia | Không hạ `_kept`; bỏ vế `_kept IS NOT NULL` ở điều kiện |
| 59 | Mục 13 | Ba câu chạy tay lặp lại trong lúc hai vòng quét, các báo cáo, việc chuyển nhóm và việc chặn rồi mở cùng chạy. Thêm hai thứ tự cố định: câu tay giữ khoá trước, vòng quét giữ khoá trước | Mốc vừa xoá không có lại; không khoá chéo; không báo cáo nào lỗi | Bỏ câu khoá: mốc cũ sống lại và PostgreSQL báo khoá chéo |

## 15. Tài liệu sửa sau khi duyệt

Cột "Đi cùng mã" là phần để lại cho ticket, vì sửa trước thì tài liệu trái với mã đang chạy, hoặc `make proto-sync` báo lệch.

| Tài liệu | Đã sửa (02/01/2027) | Đi cùng mã |
| --- | --- | --- |
| [06.20](20-update-service.md) | Mục 28: dòng `failed` so phiên bản, bỏ khối `late` và đoạn "3 ngày tính từ `effective_from`", ba dòng `behind`, `withdrawn`, `failed` trỏ về mục 3.5 ở đây. Mục 20.3, 26.5, chú thích cột `effective_from` ở mục 30, ca 67, việc mở 8: hạn đứng lại rồi đếm tiếp (Q45, Q47) | Ticket 26: mã của `contentStateJoin`; chú thích `overdue` trong `agent_administration.proto` và khối chép ở mục 25.2. Migration `00030` giữ nguyên chú thích cũ của `effective_from`: tệp migration đã phát hành thì không sửa |
| [06.21](21-nang-cap-agent.md) | Mục 5.2: cách đếm 7 ngày trỏ về mục 3.5 ở đây; giá trị lọc `none` | Ticket 26: chú thích `upgrade_state` trong tệp proto và khối chép ở mục 12.3 |
| [LLD 9.4](09-04-ket-qua-bao-ve-tai-may.md) | Mục 20: `applyStatus` chạy thêm câu 4 và câu 3. Mục 24: bảng tiêu chí do mục 3.4 ở đây giữ | — |
| [LLD 9.3](09-03-gui-xuong-agent.md) | Mục 10.3 bước 4: `command restored` xoá hết mốc. Mục 21: `policyDutyJoin`, câu 4 và câu 3 ở cuối `ReportPolicy` và `OpenSession`. Mục 23.4: trang Cảnh báo bung nhóm ở Alert Management, trang Sự kiện giữ cách cũ. Chuyển nhóm **không đổi** (Q48) | — |
| [06.11](11-dang-ky-agent.md) | Trước khối `agent_administration.proto`: nêu phần sẽ thêm | Ticket 26: chính khối đó, theo mục 9.1 |
| [06.19](19-alert-management.md) | Mục 6.2, 6.3, 9.1, 12, 20, 25: bộ lọc đối tượng, `under_group_id`, hai RPC mới, index `alert_new_oldest`, kế hoạch riêng, biến địa chỉ thành bắt buộc | Ticket 28: khối `alert_management.proto` ở mục 9.1 |
| [06.23](23-danh-tinh-va-quan-tri.md) | Mục 1.2: dashboard dùng `machines.read` và `alerts.read`, thay cho `dashboard.read` từng đề xuất; đổi mốc là `compliance_thresholds.write`. Mục 3: sáu tuyến mới, tham số mới của hai danh sách | Ticket 26 tới 29: OpenAPI nháp, mỗi ticket phần tuyến của nó |
| [04.3](../03-kien-truc-backend.md) | v1.69: mục 9.12 bước 1 và 2, 9.14, 11.5, 12.2, 18 | Ticket 26 tới 29: dòng Hiện trạng của mục 9.14 |
| [GLOSSARY](../../GLOSSARY.md) | Thêm **Mốc đánh giá Máy**, **Món nợ**; **Số liệu theo ngày** nói rõ số riêng và đường đi | — |
| `content_operate.go` | Chú thích của `ResumeContentRelease` | — |
| `scripts/proto-sync.sh` | — | Ticket 26: khối `machine_compliance.proto` của mục 9.1. Ticket đầu tiên tạo tệp thì thêm dòng này |
| Ticket 26–30 | Theo bảng thứ hai ở mục 16 | — |

## 16. Thứ tự làm

| Bước | Việc | Ticket |
| --- | --- | --- |
| 1 | Hai bảng của ticket 26, chuỗi mục 3.2, vòng quét và ba chỗ ghi mốc, cột và bộ lọc trang Máy, trang Mốc đánh giá. Chạy được khi chưa có dashboard. Vòng quét chạy sớm ngày nào thì Máy kẹt sẵn hiện ra sớm ngày đó | 26 |
| 2 | `GetMachineSummary`, trang Dashboard với hai khối về Máy, bộ đếm hai chỗ | 27 |
| 3 | `under_group_id`, bộ lọc đối tượng, cách đếm mục 6.4, hai khối về cảnh báo | 28 |
| 4 | Hai bảng số liệu, vòng ghi, xu hướng | 29 |

Bước 4 không phụ thuộc bước 3. Làm sớm thì có số liệu sớm: ngày nào chưa ghi là mất hẳn.

Yêu cầu của ticket đổi theo LLD này, đã sửa trong từng ticket (02/01/2027):

| Ticket | Đổi gì |
| --- | --- |
| 26 | Tiêu chí bộ nhận diện đọc hai hằng của ticket 16, nối một lần trong `ListMachines`; bỏ `clate` (mục 3.3). Tiêu chí policy đọc `policyDutyJoin`. **Thêm hẳn một phần việc cho Q45**: bảng `agent_behind`, `owedJoin`, vòng quét mỗi phút, lời gọi ở ba chỗ Agent báo, câu 5 ở `command restored`, ba số đo, và ca kiểm 5, 6, 33 tới 46, 48 tới 59. **Sửa lỗi có sẵn** ở dòng `failed` của `contentStateJoin` (mục 3.3, ca 55): nhãn "Không nạp được bản mới" trên trang Máy hôm nay sai vì nó. Hạn đứng lại lúc server chặn (Q47); chuyển nhóm không đụng tới mốc (Q48). **Phải có bài mô phỏng ngẫu nhiên** (ca 49): các kịch bản viết tay chỉ phủ tình huống người viết đã nghĩ tới. Ngăn chi tiết ghi lý do từ `since`. Thêm bộ lọc `compliance`, `rule`, `agent_version`, `upgrade_state=none`. Trang Máy chọn trang trước, đánh giá sau (mục 7). `SET LOCAL jit = off`. Hai điều kiện "mốc 3 ngày thay bằng mốc Administrator chỉnh" và "không có bản trước thì không Máy nào vi phạm" giữ nguyên, đếm theo mục 3.5. Cột `effective_from` giữ nguyên cùng mọi chỗ ghi nó, dù không câu nào còn đọc nó để tính hạn: bỏ cột thì thêm một migration mà không được gì. Các bài tích hợp đang dời `effective_from` để thử `overdue` (`content_operate_test.go`, `content_load_test.go`) chuyển sang dời mốc trong `agent_behind` |
| 27 | Thêm bộ đếm hai chỗ và trần theo người (mục 13), 503 `DASHBOARD_BUSY` |
| 28 | Thêm bộ lọc `object_type`, `object`; trang Cảnh báo bung nhóm ở Alert Management; trần 100.000 cảnh báo có ghi rõ trên khối. Hai câu "Mới chờ lâu nhất" (mục 6.3). Migration index `alert_new_oldest`, `plan_cache_mode` trong `inSnapshot`, biến địa chỉ Agent Management thành bắt buộc |
| 29 | "Ghi cả số riêng và số gồm nhóm con" thành "ghi số riêng kèm đường đi của nhóm; đọc ra được cả hai số" (Đ4). Thêm cột `clock_suspect`, câu 0, chặn 365 ngày ở câu 1, và các ca đồng hồ nhảy tới, lùi về (mục 5.2, 5.3), cả dấu khôi phục ở tương lai (ca 47) |
| 30 | Báo cáo đọc xu hướng bằng câu ở mục 5.4 và danh sách Máy bằng chuỗi mục 3.2; còn việc mở 4 |

## 17. Việc còn mở

| # | Việc | Căn cứ | Ai quyết | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | Policy, bộ nhận diện, phiên bản Agent: hạn đếm từ đâu khi có bản mới trong lúc Máy còn đi sau (Đ3). **Đã chốt** (người dùng, 30/12/2026, Q45): từ lúc Máy bắt đầu đi sau, tới lần cuối server thấy Máy; mục 3.5 tới 3.7 | Q24, 06.20 việc mở 8, review vòng 1 và 2 | Người dùng | Trước ticket 26 |
| 2 | Số Máy của một đối tượng là cận trên khi luật gộp nhiều thứ vào một cảnh báo (mục 6.2). Muốn chính xác thì bản tin trên topic `alert` phải ghi đối tượng theo từng bản cài | Hợp đồng topic `alert` | Người viết LLD | Khi có phản ánh thật |
| 3 | Tiêu chí quét không phân biệt quét nhanh và quét toàn bộ | Q24 chỉ viết "không có lần quét nào" | Người dùng | Khi có Agent thật |
| 4 | Report Service đọc danh sách Máy cùng đánh giá trong một ảnh chụp qua nhiều trang | Spec, điểm (g) | LLD ticket 30 | Trước ticket 31 |
| 5 | "Mới chờ lâu nhất" mất hơn 2 giây khi mọi nhóm của người xem đã xử lý hết mà nơi khác tồn 600.000 cảnh báo Mới, hoặc tồn 58.000 mà dữ liệu còn trên đĩa (mục 6.3). Cách sửa: chép trạng thái Mới sang `alert_agent` để có index theo nhóm; đổi lại, mỗi lần đổi trạng thái phải ghi thêm các dòng đó | Mục 18.2, Q35 | Người viết LLD | Khi ca kiểm 23 trên mã thật còn vượt 2 giây |
| 6 | Khối Đối tượng nguy hại mất 2,1–2,7 giây ở lượt đầu đọc từ đĩa, và khi hai người cùng xem 30 ngày (mục 18.2). Cách sửa: hạ trần từ 100.000 xuống 50.000 cảnh báo | Mục 18.2, Q35 | Người viết LLD | Khi ca kiểm 23 trên mã thật còn vượt 2 giây |
| 7 | Server chặn không cho Máy lên (phiên bản bị ngừng, gói rời kho, bản duy nhất tạm dừng, khoá sau khôi phục), rồi mở lại: phần Máy đã đi sau trước lúc bị chặn thì bỏ hay giữ; và Máy đã quá hạn từ trước có hiện Không đạt trong lúc bị chặn không. **Đã chốt** (người dùng, 02/01/2027, Q47): giữ phần đã đếm, không đếm quãng bị chặn; trong lúc bị chặn thì không hiện, hết chặn thì hiện lại ngay. Mục 3.5 tới 3.7 | Review vòng 3 dòng 2, vòng 4 điểm A | Người dùng | Trước ticket 26 |
| 8 | Chuyển Máy sang nhóm khác: đếm lại cả sáu món, hay giữ mốc của món vẫn còn nợ. **Đã chốt** (người dùng, 02/01/2027, Q48): giữ mốc của món còn nợ, chỉ món mới phát sinh đếm từ đầu. Mục 3.5 tới 3.7 | Review vòng 4 điểm B | Người dùng | Trước ticket 26 |
| 9 | Bản đang phát hành tạm dừng, server giao bản trước, và Máy lên được bản trước trong lúc đó. Coi là đã đi kịp (Chạy tiếp thì có lại đủ 3 ngày), hay chỉ đứng lại (Chạy tiếp thì đếm tiếp). **Đã chốt** (tự duyệt, 02/01/2027): đứng lại rồi đếm tiếp. Q45 và Q47 đã trả lời đủ: đếm từ lúc bắt đầu đi sau và không đếm lại, phần đã đếm trước lúc chặn được giữ. Giá phải trả và cách đã bỏ ở mục 3.5 | Q45, Q47, review vòng 5 | Người viết LLD | Trước ticket 26 |

## 18. Kiểm tra bản nháp

Ngày 30/12/2026. Phần Q47 và Q48 chạy ngày 02/01/2027, ghi riêng ở các dòng có ngày đó. SQL và Protobuf trích thẳng từ tài liệu này bằng một script rồi mới chạy, nên câu đã thử là đúng câu đang đọc. PostgreSQL 16.16 trong container tạm. Mọi câu đọc và ghi chạy bằng **role runtime**; migration chạy bằng role migration, sau 30 migration đang có của Agent Management và migration ở LLD 9.4 mục 23. Các hằng SQL của mã lấy bằng cách biên dịch `phase6/dot-1` (`e02853af`, đã có ticket 16) cùng hai đoạn Go ở mục 3.4 và 3.5, không chép tay. Sau review vòng 4, mọi bài về Máy và số liệu theo ngày chạy lại từ đầu trên bản này; các bài về cảnh báo và Protobuf giữ kết quả cũ, vì phần đó không đổi.

Ngày 02/01/2027, mảnh `owedJoin`, `markJoin`, câu 1, 3, 5 và ba câu chạy tay ở mục 13 đổi theo Q47, Q48. Các bài viết lại từ đầu bằng Go, chạy với mã ở `36e94b44` cùng 31 migration đang có (gồm cả LLD 9.4), cũng PostgreSQL 16.16 và role runtime. Khối Go ở mục 3.5 được biên dịch thẳng từ tài liệu. Dòng nào của bảng dưới không ghi ngày 02/01 là kết quả của bản trước và **chưa chạy lại**.

### 18.1 Đúng và sai

"Đối chứng" là số lần cố ý sửa câu cho sai rồi chạy lại; lần nào bài cũng phải báo hỏng.

| Phần | Đã chạy | Kết quả | Đối chứng |
| --- | --- | --- | --- |
| Migration mục 3.5, 5.1 và 8 | Lên, xuống, lên lại; 19 thao tác theo quyền của role runtime; 5 dòng dữ liệu sai ràng buộc và một dòng đúng. Index ở mục 6.3: lên, xuống, lên lại trên 1 triệu cảnh báo | Đạt. Role runtime không xoá được dòng mốc nào; chỉ sửa được dấu nghi ngờ, không sửa được số đã ghi | 1, bắt được |
| Sáu tiêu chí (3.4, 3.5) | 157 ca: ngay trước, đúng và ngay sau từng mốc; Agent Phase 1; ngừng, mở lại, khoá phiên bản; nâng cấp hỏng; gói rời kho và có lại; vượt trần, lỗi, không khai mục và các cách ghép của chúng; giờ đăng ký, chuyển nhóm, khôi phục nằm sau mốc và ở tương lai 60 ngày, ở từng món nợ; Máy tắt; giờ Gateway chạy nhanh; từng dòng của bảng ở mục 3.5 | Đạt | 29, bắt được cả |
| Mốc theo thời gian (3.6, 3.7) | 40 kịch bản chạy bằng đúng các câu ở mục 3.6, mỗi kịch bản vài phút tới 65 ngày, phủ mọi dòng của hai bảng ở mục 3.7 trừ dòng Agent Management tắt hẳn. Kết quả đọc trước và sau mỗi lượt quét so với nhau. Thêm: đích đổi mỗi ngày mà Agent luôn báo "đã áp dụng"; ba câu chạy tay ở mục 13 | Đạt. Lượt quét không làm đổi kết quả đọc lần nào | 16, bắt được cả |
| **02/01/2027** · Mốc theo thời gian, có chặn và chuyển nhóm (3.5 tới 3.7, 13) | 45 kịch bản, phủ các dòng của hai bảng ở mục 3.7 trừ lúc hai bản server cùng chạy và lúc Agent Management tắt hẳn; ca hai thứ cùng chặn một món chỉ có ở bài mô phỏng. Sau mỗi lượt quét: đọc trước và sau so với nhau, rồi quét lại ngay phải không còn gì để ghi | Đạt, đúng hạn tới từng giây | 23, bắt được cả |
| **02/01/2027** · Mô phỏng ngẫu nhiên (ca 49) | 60 hạt giống, mỗi hạt 24 Máy, 4 nhóm, trung bình 68 ngày; mọi việc ở ca 49. So với một mô hình viết riêng, cộng từng quãng mà không dùng phép tính nào của SQL | 3,2 triệu phép so, không lệch lần nào. Trong đó 1,5 triệu lần món đang nợ, 860.000 lần đang bị chặn, 1,2 triệu lần đã quá hạn, 270.000 lần Máy đang tắt và đã qua ít nhất một lần chặn | 19, bắt được 17. Hai cái sót là về đồng hồ sai, mô phỏng không có việc đó; kịch bản ở dòng trên bắt được cả hai |
| **02/01/2027** · Chạy cùng lúc | Máy đi kịp giữa câu 1 và câu 2; Máy đang bị khoá; hai vòng quét cùng thấy hết chặn trên 300 Máy, mười lần liền; 15 giây trộn 15.005 báo cáo, 2.616 lượt quét, 649 lần chuyển 20 Máy, 86 vòng chặn rồi mở | Mốc chỉ dời một lần cho mỗi lần chặn. Không lỗi, không khoá chéo, thêm một lượt thì không còn gì để ghi | 1, bắt được: không khoá Máy trước câu 3 |
| **02/01/2027** · Migration mục 3.5, 5.1 và 8 | Lên, xuống, lên lại, rồi so cột, ràng buộc và quyền với lần đầu; 14 thao tác thử ràng buộc và quyền, gồm 8 dòng dữ liệu sai ở hai cột phụ | Giống hệt lần đầu. Dữ liệu sai bị chặn; role runtime không xoá được dòng mốc nào | — |
| **02/01/2027** · Sau khi sửa theo vòng 5: mốc theo thời gian | 53 kịch bản: 45 kịch bản ở trên, thêm năm phát hiện (ca 55 tới 59), dòng "chỉ bật một giờ đúng lúc bị chặn", và việc mở 9. Kịch bản "vòng quét hỏng" đổi theo câu chạy tay mới | Đạt, đúng hạn tới từng giây | 31, bắt được cả: 23 cũ, 8 mới |
| **02/01/2027** · Như trên, mô phỏng ngẫu nhiên | Hai bài, hai mô hình viết độc lập, 25 ngày mỗi hạt. Bài của người viết: 60 hạt mới. Bài của người review, có đợt thử, nạp hỏng và Thử lại: 60 hạt, một phần ba dồn vào nâng hỏng và Thử lại, một phần ba dồn vào nạp hỏng và đợt thử | 1,2 triệu và 744.000 phép so, không lệch lần nào. Bài thứ hai gặp 291 lần Máy chạy bản cao hơn bản từng nạp hỏng. Ca Thử lại rồi hỏng nữa trong lúc đang ngừng chỉ gặp 8 lần ở 60 hạt này, 92 lần ở 172 hạt chạy trước đó trên cùng câu SQL, cũng không lệch | Bài thứ nhất: 17 trên 19, như trên. Bài thứ hai, bỏ từng chỗ sửa: báo lệch ở cả năm đối chứng của ca 55 tới 57 |
| **02/01/2027** · Như trên, câu chạy tay lúc vòng quét đang chạy (13) | 3.000 Máy, 25 giây: 277 lượt quét của hai tiến trình, 11.065 báo cáo, 1.877 lần chuyển 20 Máy, chặn rồi mở liên tục, 17 lần trừ quãng và 17 lần xoá trên mọi nhóm | 40.607 mốc bị xoá, không mốc nào có lại. Không lỗi, không khoá chéo | 1, bắt được: bỏ câu khoá thì 91 mốc sống lại và hai lần khoá chéo |
| **02/01/2027** · Như trên, các phần chỉ đọc (3.4, 4, 5, 7) | 58 ca của sáu tiêu chí. 172 con số, với 5 kiểu người xem. Trang Máy, 5 cách lọc. Số liệu theo ngày: 7 nhóm bài, 120 sự cố đồng hồ ngẫu nhiên, và số ghi lúc 03:00 so với câu đếm. Các bài này do người review viết lại, không phải 157 ca ở dòng thứ hai. 10.001 Máy | Đạt. Mọi con số bằng danh sách của nó; hai câu của trang Máy ra cùng dòng, cùng thứ tự; không ngày nào trống, 10 ngày lấy số ngoài ngày đó (giới hạn đã nêu ở mục 5.3) | Không chạy lại |
| **02/01/2027** · Như trên, chạy cùng lúc và migration | Hai bài ở hai dòng phía trên, chạy lại: 8.377 báo cáo, 1.262 lượt quét, 518 lần chuyển | Như trên | — |
| Chạy cùng lúc (3.6) | Máy đi kịp giữa câu 1 và câu 2; giữa lúc giao dịch mở và lúc khoá được; Máy bị khoá 2 giây; hai vòng quét trên 300 Máy; 15 giây trộn báo cáo, quét, chuyển 20 Máy một lần có câu 5, và đổi policy (8.230 báo cáo, 1.458 lượt quét, 257 lần chuyển) | Không mốc cũ nào bị ghi lại; vòng quét bỏ qua Máy bị khoá mà không chờ; đủ 300 mốc; không lỗi, không khoá chéo, thêm một lượt thì không còn gì để ghi | 3, bắt được cả: ghi kết quả của câu 1; `REPEATABLE READ`; bỏ `SKIP LOCKED` |
| Đoạn bộ nhận diện (3.3) | Dùng thẳng hai hằng của ticket 16, đúng sai của chúng đã có bài ở ticket đó. Ở đây chỉ kiểm việc ghép: biên dịch, và mọi bài ở trên chạy qua chúng | Đạt | — |
| Con số và danh sách về Máy (4, 7) | 34 con số × 4 người xem: toàn bộ, chọn nhóm lớn, chỉ được cấp nửa số nhóm con, cả hai; 10.000 Máy, có đủ ba kết quả ở cả ba tiêu chí của Q45 | Không lệch số nào | 2, bắt được cả |
| Trang Máy (7) | Câu chọn trang trước so với câu ghép thẳng, với `machineColumns` thật, đi hết 10.000 Máy; 300 Máy trùng ba tên vắt qua nhiều trang | Cùng dòng, cùng thứ tự, từng cột; mọi vi phạm có `since` | 3, bắt được cả: thiếu `upgradeRetryJoin` thì PostgreSQL báo thiếu bảng `vr`; bỏ `machine_id` khỏi thứ tự; bỏ `ORDER BY` ngoài cùng, chỉ đỏ khi tắt `enable_nestloop` |
| Số liệu theo ngày (5) | Mọi dòng của bảng 5.3 trừ mất điện; 8 tiến trình cùng ghi và cùng thay một dòng giả; đồng hồ lùi về ngày mới nhất, sửa trước và sau nửa đêm; đồng hồ nhảy qua nửa đêm rồi sửa ngay; đồng hồ về năm 2020 rồi sửa; giới hạn 1, 2, 3 và 5; dấu khôi phục ở tương lai; dời nhóm; người xem bị giới hạn; ngày thiếu; xoá sau 365 ngày | Đạt | 19, bắt được cả |
| Mọi sự cố đồng hồ đơn lẻ (5.3) | Mô hình của câu 0, 1, 2, khớp SQL ở 1.500 lượt giờ ngẫu nhiên, chạy lại sau vòng 4. 4.992 sự cố: lệch 1 giờ tới 10 ngày, kéo dài 10 phút tới 50 giờ. Thêm 1.056 sự cố dưới một giờ, xét từng phút | Không ngày nào trống khi đồng hồ có lúc chỉ vào khoảng 03:00–24:00 của ngày đó. Không ngày nào lệch quá quãng đồng hồ sai. Trong 1.056 sự cố ngắn chỉ 4 cái để lại số lệch, nhiều nhất 3 giờ, đều vì giờ được sửa sau nửa đêm | So với bản không có câu 0: sự cố ngắn để lại số lệch tới 20 giờ |
| Bung nhóm (6.1) | 41 nhóm, có nhóm đã xoá; nhóm chưa kịp chép; cây hỏng có vòng | Đạt | 2, bắt được cả |
| Đối tượng (6.2) và danh sách mở ra | 4.000 cảnh báo ngẫu nhiên, 3 bộ dữ liệu, có mọi cách viết tài khoản hệ thống; 7 người xem × 5 cách chọn nhóm × 4 khoảng; so với phép đếm viết lại bằng Python | Đúng mười đối tượng, đúng số Máy, đúng số cảnh báo | 9, bắt được cả |
| Trần 100.000 (6.2) | Trần thu nhỏ: thiếu một, vừa đủ, thừa một. Trên 1 triệu cảnh báo: trần thật giữ lại đúng 100.000, và 40 dòng xếp hạng đều bằng danh sách mở ra | Đạt | 3, bắt được cả |
| "Mới chờ lâu nhất" khi chọn nhóm (6.3) | Cùng 3 bộ dữ liệu và 7 người xem × 4 nhóm được chọn; trần của `few` đặt ở năm mức, có mức vừa đủ và thừa một | Đúng năm cảnh báo, đúng thứ tự | 4, bắt được cả |
| Đếm hai vế (6.4) so với `visibleAlert` | 6 người bị giới hạn × 5 × 4, trên cùng 3 bộ dữ liệu, có cảnh báo chung và bản tin không ghi nhóm | Trùng từng ô | 3, bắt được cả |
| Đổi mốc (8) | 12 người cùng lưu từ một `revision` | Đúng một người lưu được | 1: bỏ `WHERE revision` thì cả 12 lưu được |
| Protobuf (9) | Ghép vào bản chép của `proto/`: `buf lint`, `buf build`, `buf breaking` so với `b1bfb87a` | Đạt | 1, bắt được |

Ba lỗi do các bài này tìm ra trước khi review, đã sửa ở trên:

- Câu 1 của mục 5.2 lúc đầu chỉ so giờ ghi. Đồng hồ lùi về 09:00 của một ngày cũ thì nó xoá số đúng của ngày đó. Vì vậy có cột `seq`.
- Lệnh xoá ở mục 5.5 lúc đầu chỉ đòi hôm qua có số liệu. Đồng hồ sai quá một ngày thì điều kiện đó đúng, và cả năm bị xoá.
- Trang Máy ghép thẳng chuỗi đánh giá thì chậm gấp bốn ở mọi lượt mở (mục 7).

### 18.2 Số đo

**Điều kiện.** Máy phát triển i7-12700H, 20 luồng, 38 GB RAM, chạy chung với việc khác (tải 3–8 trong lúc đo). Container giới hạn 4 CPU và 4 GB RAM, cấu hình PostgreSQL mặc định (`shared_buffers` 128 MB, `work_mem` 4 MB), chỉ đổi `max_wal_size`. Agent Management: 10.000 Máy, thêm 1.500 bản cài đã kết thúc, 1.000 nhóm trong cây năm tầng, 400 lần phát hành bộ nhận diện. Alert Management: 1 triệu cảnh báo, **541.000 trong 30 ngày gần nhất**, nặng hơn nhiều so với rải đều một năm (82.000). Mỗi dòng là cả giao dịch đọc, 20 lượt ở phần Máy và 12 lượt ở phần cảnh báo.

| Câu | Trường hợp | p50 | p95 |
| --- | --- | --- | --- |
| Đếm Máy (mục 4) | Toàn bộ | 0,38 giây | 0,54 giây |
| | Toàn bộ, hai câu cùng lúc | 0,31 giây | 0,34 giây |
| | Chọn một nhóm có 100 nhóm con | 0,16 giây | 0,18 giây |
| | Ca xấu: mọi Máy ở bản cũ, 1.900 lần phát hành | 0,33 giây | 0,38 giây (chậm nhất) |
| Trang Máy, 51 dòng (mục 7) | Như đang có, chưa có đánh giá | 0,15 giây | 0,16 giây |
| | Chọn trang trước, có đánh giá | 0,16 giây | 0,26 giây |
| | Ghép thẳng, hoặc lọc Không đạt | 0,61–0,62 giây | 0,67 giây |
| Ghi một ngày (mục 5.2) | 1.000 nhóm | 0,24 giây | 0,28 giây (chậm nhất trong 5) |
| Xu hướng (mục 5.4) | 30 ngày, toàn bộ; chọn nhóm lớn | 0,03; 0,08 giây | 0,05; 0,09 giây |
| | 365 ngày, toàn bộ; chọn nhóm lớn | 0,10; 0,07 giây | 0,11; 0,08 giây |
| Đối tượng (mục 6.2) | 24 giờ, toàn bộ | 0,32 giây | 1,80 giây: lượt đầu đọc từ đĩa |
| | 7 ngày, toàn bộ | 1,17 giây | **2,64 giây**: lượt đầu đọc từ đĩa |
| | 30 ngày, toàn bộ | 1,19 giây | 1,42 giây |
| | 30 ngày, người được cấp 100 nhóm | 1,20 giây | 1,64 giây |
| | Như trên, hai câu cùng lúc | 1,79 giây | **2,13 giây** |
| | 30 ngày, người được cấp một nhóm nhỏ | 0,03 giây | 0,07 giây |
| Tình hình xử lý (mục 6.3) | 30 ngày, toàn bộ | 0,17 giây | 0,18 giây |
| | 30 ngày, người được cấp 100 nhóm | 0,84 giây | 0,92 giây |

Trong bảng trên, hai chỗ **vượt 2 giây** của Q35 đều ở khối Đối tượng: khi dữ liệu chưa có trong bộ nhớ, và khi hai người cùng xem khoảng rộng nhất (việc mở 6). Chỗ thứ ba ở "Mới chờ lâu nhất", đo ở hai bảng dưới (việc mở 5). Chưa sửa khối Đối tượng, vì bộ dữ liệu nặng gấp sáu lần mức rải đều và 128 MB bộ nhớ đệm là mức mặc định; khối vẫn xong trong hạn 5 giây. Ca kiểm 23 đo lại trên mã thật, với 50 lượt; vẫn vượt thì hạ trần xuống 50.000.

Các cách viết đã thử và bỏ, để người sau không thử lại (đo trước đó, lúc tải 4–20):

| Cách viết | Thời gian |
| --- | --- |
| Đếm Máy: ghép nguyên câu ở 06.20 mục 28, JIT mặc định | 10,5–19,6 giây |
| Như trên, tắt JIT; thêm `OFFSET 0` | 1,5–1,9; 0,45–0,6 giây. Ca xấu: 2,6–3,3 giây vì `EXISTS` |
| Đếm Máy: câu ở mục 3.3, để JIT mặc định | 2,7 giây |
| Đối tượng: không có trần, 30 ngày | 5,1–5,2 giây, quá hạn |
| Đối tượng: gộp tìm mốc cắt và xếp hạng vào một câu | 16–19 giây, vì PostgreSQL đoán sai số dòng |
| Đếm cảnh báo: `$1 OR a.alert_id IN (…)` | Quá 2 phút, phải dừng |
| Đếm cảnh báo: `visibleAlert` như đang có, 100 nhóm, 30 ngày | 2,0–2,1 giây; hai vế: 0,66 giây |

**Đo lại sau review vòng 1.** Máy lúc này bận hơn nhiều (tải 16–24, có lúc 100), nên số tuyệt đối cao hơn bảng trên. So câu cũ và câu mới chạy xen kẽ, 12 lượt mỗi câu, thì phép đếm Máy không chậm đi: p50 0,93 giây ở bản trước, 0,96–0,98 giây ở bản sửa. Ghi một ngày mất 0,48–0,63 giây.

"Mới chờ lâu nhất" (mục 6.3) đo riêng, vì bộ dữ liệu ở bảng trên chỉ có 10% cảnh báo Mới nên không cho thấy lỗi. Bộ mới có 1 triệu cảnh báo, **600.000 Mới**, 1.000 nhóm; tám lượt trên cùng một kết nối. Số là lượt chậm nhất:

| Người xem | Như bản trước, lượt 1–5 | Như bản trước, từ lượt 6 | Chỉ kế hoạch riêng | Chỉ index, từ lượt 6 | **Cả hai** |
| --- | --- | --- | --- | --- | --- |
| Mọi nhóm | 0,61 giây | 0,19 giây | 0,19 giây | 0,01 giây | 0,01 giây |
| 100 nhóm | 1,05 giây | **6,78 giây** | 0,98 giây | 0,01 giây | 0,11 giây |
| 10 nhóm | 1,15 giây | **8,42 giây** | 0,60 giây | 0,01 giây | 0,02 giây |
| Một nhóm, không có cảnh báo Mới | 1,54 giây | 1,41 giây | 0,58 giây | **3,11 giây** | 0,29 giây |

Có cả hai thì cả khối Tình hình xử lý, 30 ngày, chậm nhất 0,87 giây ở mọi kiểu người xem. Khối Đối tượng trên bộ này: 30 ngày, toàn bộ, p50 1,90 giây và chậm nhất 2,72 giây, vẫn là chỗ vượt 2 giây đã nêu ở trên; bộ lọc tài khoản mới không làm nó chậm đi (bản trước 2,49 giây).

**Đo lại sau review vòng 2**, cùng bộ 600.000 Mới, có index và kế hoạch riêng, tải máy 30–45. Mỗi lần đo là tám lượt trên một kết nối, có ô đo hai lần. Số là lượt chậm nhất của mọi lần đo:

| Người xem | Câu thứ nhất thêm điều kiện nhóm (bản trước) | Câu riêng khi chọn nhóm |
| --- | --- | --- |
| Mọi nhóm, chọn một nhóm đã xử lý hết | **1,14 giây** | 0,05 giây |
| Mọi nhóm, chọn một nhóm không có cảnh báo nào | **1,78 giây** | 0,02 giây |
| Mọi nhóm, chọn 8 nhóm, 10.000 cảnh báo, sát trần của `few` | 0,03 giây | 0,41 giây |
| Mọi nhóm, chọn 900 nhóm | 0,02 giây | 0,04 giây |
| 100 nhóm, chọn một nhóm đã xử lý hết | 0,05 giây | 0,04 giây |
| Mọi nhóm, chọn 350 nhóm đã xử lý hết, 380.000 cảnh báo | **4,75 giây** | **4,79 giây** |
| Chỉ được cấp 350 nhóm đó, không chọn nhóm | **3,73 giây** | Không dùng |

Hai dòng cuối là ca chậm còn lại ở mục 6.3. Trên bộ dữ liệu của bảng đầu, sau khi 350 nhóm xử lý hết và nơi khác còn 58.000 cảnh báo Mới, hai ca đó mất 0,55 và 0,82 giây; lượt đầu đọc từ đĩa mất 3,81 giây.

**Đo lại theo Q45**, trên 10.000 Máy, có 2.308 Máy đang nợ ít nhất một món, chạy hai lần: tải máy 12–25 và 21–33. Mỗi ô là khoảng p50 của hai lần; cột cuối là lượt chậm nhất của cả hai. Trang Máy và ghi một ngày chỉ đo lần đầu.

| Câu | Trường hợp | p50 | Chậm nhất |
| --- | --- | --- | --- |
| Câu 1: vòng quét tìm Máy | Không có gì đổi | 0,23–0,44 giây | 0,47 giây |
| | Lượt đầu sau nâng cấp: tìm ra 2.308 Máy | 0,39–0,43 giây | — |
| Câu 2 và 3: một lô 200 Máy | Lượt đầu sau nâng cấp | 0,13–0,19 giây | 0,23 giây |
| | Mọi Máy cùng cần mốc, cả lượt 5–10 giây | 0,09–0,20 giây | 0,21 giây |
| Câu 3 cho một Máy | Kế hoạch dùng chung, như ở chỗ Agent báo | 0,011–0,020 giây | 0,025 giây |
| | Kế hoạch riêng, đã bỏ | 0,07–0,13 giây | 0,14 giây |
| Câu 4 | Một Máy | 0,0002–0,0004 giây | — |
| Đếm Máy (mục 4) | Toàn bộ | 0,42–0,98 giây | 1,03 giây |
| Trang Máy (mục 7) | Chọn trang trước, có đánh giá; ghép thẳng | 0,14; 0,57 giây | 0,30; 0,60 (p95) |
| Ghi một ngày (mục 5.2) | 1.000 nhóm | 0,60 giây | 0,61 giây |

- Đo lại sau review vòng 4, tải máy 25–31: câu 1 p50 0,26 giây, một lô 0,12–0,16 giây (chậm nhất 0,25), câu 3 cho một Máy 0,012 giây, đếm Máy 0,46 giây. Cùng khoảng với bảng trên. Câu 5 mất 10 ms cho 2.308 Máy, 1 ms cho 20 Máy.
- Một lượt quét khi không có gì đổi chiếm chưa tới 1% của một phút. Hai tiến trình thì gấp đôi, vì mỗi bên tự quét.
- Mở phiên hay báo kết quả của Máy **đang có mốc** thêm 10–20 ms; Máy không có mốc thêm chưa tới 1 ms. Ca nặng nhất là cả 10.000 Máy cùng nối lại trong lúc đều đang nợ: thêm 100–200 giây CPU của PostgreSQL, chia cho 4 CPU là nửa phút tới một phút. Số này suy ra từ hai số trên, chưa đo bằng 10.000 phiên thật.
- Ca xấu của bảng đầu mục này, đo lại: 1.900 lần phát hành và mọi Máy ở bản cũ thì đếm Máy p50 0,83 giây, chậm nhất 1,15 giây, và câu 1 mất 0,46 giây. Thêm 200 lệnh rút mà mọi Máy đều dính thì đếm mất 0,93 giây, chậm nhất 1,05 giây.

Bảng `compliance_day_group` với 365 ngày × 1.000 nhóm có 365.000 dòng, 75 MB dữ liệu và 23 MB chỉ mục. Câu của Alert Management không cần tắt JIT: bật hay tắt đo như nhau.

**Đo lại theo Q47**, 02/01/2027, tải máy 10–15, container 4 CPU và 4 GB như trên. 10.000 Máy, 1.500 bản cài đã kết thúc, 1.000 nhóm, 400 lần phát hành; 2.500 Máy đang nợ. Sau hai ngày thì ngừng phiên bản và tạm dừng bộ nhận diện cùng lúc: 1.500 Máy có món bị chặn.

| Câu | Trường hợp | p50 | Chậm nhất |
| --- | --- | --- | --- |
| Câu 1 | Không có gì đổi: chưa chặn; đang chặn; đã hết chặn | 0,19; 0,19; 0,18 giây | 0,21 giây |
| Câu 2 và 3, một lô 200 Máy | Ghi mốc mới; bắt đầu chặn; hết chặn | 0,086; 0,089; 0,084 giây | 0,10 giây |
| Câu 3 cho một Máy | Kế hoạch dùng chung | 0,010 giây | 0,08 giây: lượt đầu lập kế hoạch |
| | Kế hoạch riêng, đã bỏ | 0,077 giây | 0,11 giây |
| Câu 4; câu 5 cho 2.500 Máy | — | 0,0001; 0,011 giây | 0,0005 giây; đo một lượt |
| Đếm Máy (mục 4) | Toàn bộ: đang chặn; vừa mở, chưa quét; đã quét | 0,28; 0,27; 0,30 giây | 0,37 giây |

Không chậm hơn bảng trên. Ngừng một phiên bản mà mọi Máy đều đang nợ thì lượt quét kế tiếp ghi 10.000 dòng, tức 50 lô, chừng 4–5 giây; số này suy ra từ một lô. Trong lúc đang chặn thì không lượt nào phải ghi.

**Đo lại sau review vòng 5**, 02/01/2027, trên câu đã sửa, tải máy 4,5–7,4, container 4 CPU và 4 GB. Container này tắt `fsync` (không đợi đĩa ghi xong), nên số của các câu **ghi** thấp hơn thật; câu đọc không bị ảnh hưởng. 10.000 Máy trộn mọi tình trạng, 1.500 bản cài đã kết thúc, 1.000 nhóm, 400 lần phát hành; 30–60 lượt mỗi dòng đầu.

| Câu | Trường hợp | p50 | p95 | Chậm nhất |
| --- | --- | --- | --- | --- |
| Đếm Máy (mục 4) | Toàn bộ | 0,34 giây | **0,37 giây** | 0,39 giây |
| | Toàn bộ, hai câu cùng lúc | 0,35 giây | 0,44 giây | 0,46 giây |
| | Chọn một nhóm lớn; được cấp nửa số nhóm | 0,21; 0,26 giây | 0,29; 0,31 giây | 0,29; 0,33 giây |
| | Ca xấu: 1.900 lần phát hành, mọi Máy ở bản cũ | 0,30 giây | 0,32 giây | 0,33 giây |
| | Ca xấu, thêm 200 lệnh rút mà Máy nào cũng dính | 0,31 giây | 0,33 giây | 0,37 giây |
| Trang Máy (mục 7) | Chọn trang trước; lọc Không đạt | 0,15; 0,57 giây | 0,16; 0,60 giây | 0,17; 0,70 giây |
| Câu 1 | Không có gì đổi; ở hai ca xấu | 0,22; 0,19–0,21 giây | — | 0,25; 0,24 giây |
| Câu 2 và 3, một lô 200 Máy | Ghi mốc mới; bắt đầu chặn; hết chặn | 0,097; 0,092; 0,096 giây | — | 0,11 giây |
| Câu 3 cho một Máy | Kế hoạch dùng chung | 0,009 giây | — | 0,07 giây: lượt đầu lập kế hoạch |
| Câu khoá và câu xoá ở mục 13 | Mọi Máy | 0,011 giây | — | 0,014 giây, trong 10 lượt |

Năm chỗ sửa không làm câu nào chậm đi.

### 18.3 Chưa chạy

- Mã Go, REST, Console: chưa có. Bộ đếm hai chỗ, trần theo người, phép so hai đồng hồ, kiểm toán và mọi chữ trên trang mới chỉ là thiết kế.
- Mất điện giữa giao dịch (60 giây rồi nhả khoá) và nâng cấp từ bản cũ (mục 9.4): cần lab.
- Dashboard ảnh hưởng thế nào tới việc nhận tin của Agent khi chạy cùng lúc (ca kiểm 22).
- Vòng quét mốc, ba chỗ Agent báo và `command restored`: mới chạy các câu SQL theo đúng thứ tự của mục 3.6, từ một script. Mã Go gọi chúng, ba số đo và phép so hai đồng hồ chưa có (ca kiểm 38, 41, 48).
- Bài mô phỏng ngẫu nhiên đã chạy trên SQL trích từ tài liệu này (mục 18.1). Nó không có đồng hồ sai, Agent thôi khai, hay `command restored`: ba việc đó chỉ có ở kịch bản. **Ticket 26 mang bài này** (ca kiểm 49), vì nó phải chạy trên câu SQL thật của mã.
- Trên bản đã sửa theo vòng 5: phần Alert Management (mục 6), Protobuf, và 157 ca đầu tiên của sáu tiêu chí không chạy lại. Phần cảnh báo và Protobuf không đổi. Sáu tiêu chí chạy bằng 58 ca người review viết lại. Ticket 26, 27 và 29 chạy đủ trên mã thật.
- 10.000 Máy cùng mở phiên trong lúc đều đang có mốc.
- Alert Management từ chối khởi động khi thiếu địa chỉ Agent Management (ca kiểm 32), và Gateway so lại từng Máy với bộ lọc (ca kiểm 26).
- Cây nhóm và kiểu người xem trong số đo là dữ liệu tự sinh, không phải của tổ chức thật.

### 18.4 Review độc lập vòng 1

30/12/2026. Người review chạy lại SQL trên database riêng. Mỗi dòng dưới đây được tái hiện hoặc đối chiếu với mã trước khi sửa; không dòng nào bị bác. Cột "Đã sửa" ghi cách sửa lúc đó: phần đếm hạn của policy, bộ nhận diện và phiên bản Agent nay theo mục 3.5 tới 3.7.

| # | Mức | Phát hiện | Kiểm lại | Đã sửa |
| --- | --- | --- | --- | --- |
| 1 | Nặng | Đồng hồ lùi về ngày mới nhất làm mất số liệu của ngày đó | Tái hiện được. Thấy thêm một ca cùng họ: vế thứ nhất của câu 1 cũng xoá dòng đúng trước 03:00, và trong giờ đầu sau khôi phục | Mục 5.2, 5.3, Đ5: cả hai vế chỉ xoá khi ghi lại được ngay. Ca hẹp "ghi bù 07:31 rồi lùi về 05:00" không đóng được bằng một đồng hồ, lý do ở dưới bảng 5.3 |
| 2 | Nặng | "Mới chờ lâu nhất" mất nhiều giây với người bị giới hạn nhóm | Tái hiện được: 6,8–8,4 giây từ lượt thứ sáu | Mục 6, 6.3, 6.4, 13: kế hoạch riêng và index |
| 3 | Vừa | Liên kết bỏ `status` ra ít dòng hơn con số | Đúng theo `alertListPath` | Mục 7: `status=all` |
| 4 | Vừa | `NT AUTHORITY\SYSTEM`, `LocalSystem` đứng đầu xếp hạng | Tái hiện được: 9.200 Máy | Mục 6.2, Đ8. Bỏ thêm địa chỉ chỉ chính máy đó (`127.0.0.1`, `::1`), cùng lý do |
| 5 | Hỏi người dùng | Sửa danh sách hay đổi đích làm Máy kẹt lâu thành đạt; không riêng bộ nhận diện | Đúng ở cả ba tiêu chí | Mục 3.5, Đ3, việc mở 1: ba cách A, B, C, chưa chốt |
| 6 | Vừa | Câu trang Máy thiếu bảng `vr` | Đúng với mã của `phase6/dot-1` | Mục 3.2, 7: thêm `upgradeRetryJoin` |
| 7 | Vừa | `MachineRule` không đủ để ghi lý do | Đúng | Mục 3.4, 7, 9.1: mốc `since` |
| 8 | Nhẹ | Nhóm vượt trần thì mọi Máy không đạt policy | Đúng theo `policy_list.go` và `policy_state.go` | Mục 3.4: `owed_since` |
| 9 | Nhẹ | Phiên bản đang ngừng thì Máy nâng hỏng cũng đạt | Đúng, là hệ quả của Đ2 | Giữ nguyên, ghi rõ ở mục 3.4 |
| 10 | Nhẹ | Agent Management cũ bỏ qua bộ lọc `agent_version` | Đúng | Mục 9.4: Gateway so lại từng Máy với bộ lọc |
| 11 | Nhẹ | Địa chỉ Agent Management của Alert Management đang tuỳ chọn | Đúng | Mục 13: thành bắt buộc |
| 12 | Nhẹ | Phiên bản rỗng làm liên kết thành không lọc | Đúng: cột không cấm chuỗi rỗng | Mục 4, 7: vào số gộp, không bấm được |

### 18.5 Review độc lập vòng 2

30/12/2026, trên commit `a91055ef`. Cả năm dòng được tái hiện hoặc đối chiếu với mã trước khi sửa; không dòng nào bị bác. Cột "Đã sửa" ghi cách sửa lúc đó, như ở mục 18.4: cột `available_since` và ba cách đếm hạn nay đã bỏ.

| # | Mức | Phát hiện | Kiểm lại | Đã sửa |
| --- | --- | --- | --- | --- |
| 1 | Nặng | 22:00 đồng hồ nhảy tới 5 giờ rồi sửa ngay: ngày hôm sau mang số của tối hôm trước | Tái hiện được | Mục 5.1, 5.2, 5.3, Đ5: cột `clock_suspect` và câu 0, theo cách người review đã thử. Đã so với cách đánh dấu theo giờ ghi thay vì theo ngày: đóng thêm được vài ca dưới 3 giờ, nhưng đồng hồ lùi về 01:00 của ngày mới nhất lại làm mất số đúng, nên không chọn. Bốn giới hạn còn lại, và cần mấy chuyện cùng lúc, ở mục 5.3 |
| 2 | Vừa | Gói bộ nhận diện rời kho thì cả tổ chức không đạt | Tái hiện được. `imported_at` không cho biết lúc có lại: nó giữ giờ vào kho lần đầu | Mục 3.4, Đ2: `cc.version IS NOT NULL`, cột `package_catalog.available_since` cho cả `content` và `agent_version`. So cả mã nội dung, như câu giao |
| 3 | Vừa | Agent không khai một mục thì ra `violated` hoặc `ok` thay vì `unknown` | Tái hiện được cả hai. Thấy thêm một ca: nhóm vượt trần mà bản đang giữ áp dụng **lỗi** thì là đạt trong 24 giờ đầu | Mục 3.1, 3.4: mảnh `policyDutyJoin`, xét lỗi hoặc quá hạn, chưa hỗ trợ, đạt |
| 4 | Nhẹ | Đ3 nói B và C "chỉ thay vài biểu thức" | Đúng, thiếu | Đ3, mục 3.5, 16, việc mở 1: nêu đúng giá, và ba điều phải giữ khi viết. `a.group_changed_at` đã đưa ra ngoài `COALESCE` ngay trong bảng ở mục 3.5 |
| 5 | Nhẹ | "Mới chờ lâu nhất" 1,8 giây khi chọn một nhóm không còn cảnh báo Mới | Tái hiện được: 1,1–1,8 giây. Thấy thêm một ca chậm hơn, ở cả câu không chọn nhóm: 3,3–4,8 giây | Mục 6.3: câu riêng khi chọn nhóm, 0,05 giây. Ca chậm hơn chưa sửa, ở việc mở 5 |

### 18.6 Review độc lập vòng 3

30/12/2026, trên commit `48b347c5`, trước khi có câu trả lời Q45. Phát hiện 1 là bản nháp còn viết theo cách cũ và chưa có câu ghi mốc: phần viết theo Q45 thay nó. Các dòng khác đã tái hiện hoặc đối chiếu với mã. Nhận cả, trừ một ý ở dòng 2, nay chờ người dùng.

| # | Mức | Phát hiện | Kiểm lại | Đã sửa |
| --- | --- | --- | --- | --- |
| 2 | Cao | Mốc của phiên bản Agent bị xoá khi Agent báo "đã áp dụng", mà báo cáo đó chỉ nói đích đã lưu xuống đĩa. Mỗi đích mới lại đếm từ đầu, trái Q45 | Tái hiện được. Đúng theo 06.21 mục 4.2 | Mục 3.5: còn nợ hay không xét theo `up.state`, tức phiên bản đang chạy. Ca kiểm 35 |
| 2 | — | Cùng dòng, đề nghị giữ mốc khi Máy bị chặn | **Chưa theo, đang hỏi người dùng** (việc mở 7). Ở vòng 3 người viết bác ý này với lý do "cho chạy tiếp thì hai cách ra như nhau". Lý do đó **sai**: Máy đang không đạt, phiên bản bị ngừng rồi Chạy tiếp cùng bản sau một giờ, thì xoá mốc làm Máy thành đạt, còn giữ mốc thì không | Chưa sửa. Bản nháp vẫn viết theo cách xoá mốc khi bị chặn. Ca kiểm 5, 33, 34 |
| 3 | Thấp | Bỏ đợt thử làm Máy thử đang tắt thành không đạt | Tái hiện được | Mục 3.5: mốc là lúc vòng quét thấy, nên đếm từ lúc bỏ, chênh nhiều nhất một phút. Không cần đọc `bad_at`. Cách này đóng luôn các ca cùng họ: Agent tự lùi bản, máy ảo về bản chụp cũ, phiên bản được chạy tiếp |
| 4 | Thấp | Đồng hồ nhảy rồi dịch vụ tắt trọn hôm sau: ngày đó mang số giả | Đúng | Mục 5.3: giới hạn 5; mục 5.4: vì sao vẫn hiện dòng đó |
| 5 | Thấp | Một dòng năm 2020 làm mất số của ngày mà đồng hồ lùi về | Tái hiện được | Mục 5.2, câu 1: chỉ xét dòng cũ trong vòng 365 ngày. Ca kiểm 11 |
| 6 | Thấp | Ghi sai chỗ nào còn vượt 2 giây | Đúng | Mục 6.3, 18.2, và việc mở 5, 6 |
| — | Ticket 26 | Nhánh ticket 16 đã có `contentStateJoin`; nối hai lần thì trùng bí danh | Đúng | Mục 3.2, 3.3: dùng thẳng hằng đó, nối một lần |

### 18.7 Review độc lập vòng 4

30/12/2026, trên commit `fea5858a`, về phần viết theo Q45. Người review kết luận SQL đúng với điều tài liệu mô tả, không thấy mất dữ liệu, khoá chéo hay mở rộng quyền xem, và **chưa duyệt được** vì hai câu A, B. Các dòng 1 tới 5 được tái hiện trước khi sửa; không dòng nào bị bác.

| # | Mức | Phát hiện | Kiểm lại | Đã sửa |
| --- | --- | --- | --- | --- |
| A | Người dùng quyết | Bị chặn rồi mở lại: bỏ hay giữ phần Máy đã đi sau trước đó | Tái hiện được | Chưa sửa, chờ trả lời: việc mở 7 |
| B | Người dùng quyết | Chuyển Máy đang kẹt qua lại mỗi 23 giờ thì nó không bao giờ vi phạm | Tái hiện được: 14 lần chuyển, 13 ngày, vẫn đạt | Chưa sửa, chờ trả lời: việc mở 8 |
| 1 | — | Mục 3.5 ghi cả ba câu là đã chốt ở Q45; câu "hai cách ra như nhau" ở mục 18.6 sai | Đúng cả hai: Q45 không nói tới lúc bị chặn | Mục 1.2, 3.5, 3.7, 18.6: tách nhãn, sửa câu |
| 2 | Vừa | Khôi phục lúc đồng hồ chạy sớm 60 ngày thì cả tổ chức không bị đếm hạn tới ngày đó, và câu sửa ở mục 13 không có tác dụng | Tái hiện được. Chuyển nhóm và đăng ký cũng vậy, cho từng Máy. Thấy thêm một chỗ cùng gốc: ở mục 5.2, dấu khôi phục ở tương lai làm **không ngày nào được ghi** tới ngày đó | Mục 3.5, 3.6: bỏ `fresh.at`; khôi phục và chuyển nhóm tự xoá mốc bằng câu 5. Mục 5.2: chỉ tính dấu không ở tương lai. Ca kiểm 6, 42, 47 |
| 3 | Vừa | Vòng quét không chạy vài giờ có thể chê oan | Tái hiện được, kể cả khi lý do là hai đồng hồ lệch nhau | Mục 3.6: lúc lệch đồng hồ vẫn xoá mốc, chỉ không ghi mốc mới. Mục 3.7, 12, 13: nói đúng hậu quả, và cách xử lý chỉ xoá đúng cột, đúng nhóm. Ca kiểm 43, 44 |
| 4 | Thấp | Agent thôi khai một mục, hay `Status` thiếu phần `content`, thì mốc bị xoá | Tái hiện được | Mục 3.7. Ca kiểm 45 |
| 5 | Thấp | "Chặn rồi mở trong một phút coi như chưa từng chặn" sai khi Máy mở phiên đúng lúc đó | Tái hiện được | Mục 3.7. Ca kiểm 46 |
| 6 | Thấp | Ticket 26 nên mang bài mô phỏng ngẫu nhiên | Đồng ý | Mục 16, 18.3, ca kiểm 49 |

**Vì sao không theo gợi ý ở dòng 2** (bỏ qua dấu lớn hơn `as_of`). Cách đó đếm lại được ngay, nhưng 60 ngày sau, khi giờ tới đúng dấu ấy, cả tổ chức được đếm lại thêm một lần. Và trong 60 ngày đó mốc lấy từ bản sao lại có hiệu lực, đúng thứ dấu khôi phục sinh ra để chặn. Xoá mốc ngay trong giao dịch thì không cần so giờ nào.

**Giá của việc bỏ `fresh.at`.** Trước đây nó còn chặn một ca khác: đồng hồ bị lùi nhiều ngày đúng lúc Máy bắt đầu đi sau, thì mốc không sớm hơn lúc Máy đăng ký hay vào nhóm. Nay không còn chặn, nên Máy vừa đăng ký cũng có thể thành không đạt sớm trong ca đó, như mọi Máy khác. Nó hết khi Máy đi kịp.

**Trả lời cho dòng A và B** (người dùng, 02/01/2027). A: đóng băng, giữ phần đã đếm, và Máy không hiện Không đạt trong lúc bị chặn (Q47). B: giữ mốc của món còn nợ (Q48). Cả dòng 2 thứ hai ở mục 18.6 cũng hết chờ. Hai ca trong bảng nay chạy ra đúng: Máy đang không đạt thì vẫn không đạt ngay sau khi Chạy tiếp; chuyển nhóm mỗi 23 giờ thì Máy kẹt quá hạn policy sau 24 giờ. Câu "khôi phục và chuyển nhóm tự xoá mốc" ở dòng 2 chỉ còn đúng cho khôi phục. Dòng 5 (mở phiên đúng lúc đang chặn) cũng không còn làm mất mốc.

### 18.8 Review độc lập vòng 5

02/01/2027, trên commit `de9b8fc6`, về phần viết theo Q47 và Q48. Người review tự chạy lại 45 kịch bản và 23 đối chứng, viết một bài mô phỏng riêng có đợt thử và nạp hỏng, và kết luận **chưa duyệt được** vì dòng 1. Không thấy mất dữ liệu, sai quyền hay khoá chéo trong luồng bình thường. Cả năm dòng được tái hiện trước khi sửa; không dòng nào bị bác.

| # | Mức | Phát hiện | Kiểm lại | Đã sửa |
| --- | --- | --- | --- | --- |
| 1 | Cao | Máy khoẻ bị chê oan. Máy từng nạp hỏng 4.0.0, nay chạy tốt 5.0.0: tạm dừng 5.0.0 thì sau 3 ngày nó không đạt, tới khi Chạy tiếp. Máy thử hỏng bản đang phát hành rồi chạy tốt bản đang thử cũng vậy | Tái hiện được cả hai. Lỗi nằm ở `contentStateJoin`, đang có trong mã của ticket 16: nhãn trên trang Máy cũng sai | Mục 3.3 và 06.20 mục 28: `failed` chỉ khi bản đang chạy thấp hơn bản để so. Mã sửa ở ticket 26. Ca 55 |
| 2 | Thấp | Máy kẹt mà đạt: bản đang phát hành tạm dừng, Máy thử ở bản trước vẫn được giao bản đang thử mà 30 ngày không lên | Tái hiện được | Mục 3.5: `owing` có thêm một vế. Ca 56 |
| 3 | Thấp | Phiên bản đang ngừng, Thử lại riêng một Máy, nó hỏng lần nữa: nó không đạt, Máy hỏng bên cạnh thì đạt | Tái hiện được | Mục 3.5: hỏng ở phiên bản đang ngừng là bị chặn. Ca 57 |
| 4 | Thấp | Câu chạy tay thứ hai ở mục 13: chạy sau khi đã mở chặn thì vẫn chê oan, vì phần đã giữ không được trừ | Tái hiện được. Thấy thêm hai chỗ: mốc đã dời qua khỏi lúc chặn thì câu bỏ qua, và chạy sau khi mở vài ngày thì ra số khác | Mục 13: trừ đúng quãng đếm nhầm ở cả mốc lẫn phần đã giữ. Ca 58 |
| 5 | Thấp | Câu chạy tay thứ nhất xen giữa một lượt quét: vòng quét ghi lại mốc vừa xoá | Tái hiện được. Thấy thêm: khi nhiều việc cùng chạy thì còn khoá chéo | Mục 13: khoá Máy trước, theo thứ tự của câu 2. Không phải dừng vòng quét. Ca 59 |
| — | Nên ghi | Máy chỉ bật một giờ đúng lúc bị chặn: Chạy tiếp là không đạt ngay | Đúng công thức của Q45 và Q47 | Mục 3.7, không đổi SQL |
| — | Việc mở 9 | Nên giữ cách đếm tiếp; câu "có thêm 3 ngày sau mỗi lần Tạm dừng rồi Chạy tiếp" chỉ đúng với một trong hai cách xoá mốc | Đúng | Mục 3.5, việc mở 9: đã chốt, ghi giá phải trả |

**Dòng 4 sửa khác gợi ý.** Người review thử cách hạ phần đã giữ xuống không quá quãng từ mốc tới lúc chặn. Cách đó đúng khi chạy ngay sau khi vòng quét ghi được lúc bắt đầu chặn. Khi chặn đã hết, mốc đã bị dời tới sau, nên phép trừ đó ra số quá nhỏ: ca ở báo cáo ra 48 giờ thay vì 96. Cách đã chọn trừ đúng một quãng biết trước, từ lúc bắt đầu chặn tới lúc vòng quét chạy lại, ở cả hai chỗ, nên chạy lúc nào cũng ra như nhau. Giá: câu cần thêm một tham số và chỉ được chạy một lần.

**Một thiết kế gọn hơn đã thử và bỏ.** Người review thử thay ba cột của mỗi món bằng hai cột: đầu quãng đang chạy và phần đã cộng. Bài mô phỏng cho thấy nó đếm thiếu với Máy đang tắt lúc bắt đầu chặn: khoảng 8% số phép so lúc đang nợ ra số nhỏ hơn, nhiều nhất thiếu 478 giờ. Giữ ba cột.
