# Spec Phase 5 — SIEM, email và nguồn IoC

Status: ready-for-agent

**Đã chốt** (người dùng, 27/12/2026): duyệt spec này. Phạm vi đã thống nhất ngày 27/12/2026 theo Q1–Q40 trong [kế hoạch triển khai, Phase 5](../../docs/04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5). Số Q bên dưới là câu hỏi của Phase 5, không trùng nghĩa với Q cùng số của các phase trước. Dùng [thuật ngữ EDR Server](../../GLOSSARY.md). Phần không có số Q là đề xuất của người viết, đã chốt cùng lần duyệt này, trừ các điểm ở mục Để LLD chốt.

**Thiết kế nguồn.** [04.3](../../docs/03-kien-truc-backend.md) v1.18 mục 9.10 bước 14, 9.11, 9.12 bước 8–9, 11.7; [ADR 0017](../../docs/adr/0017-gui-siem-bang-go-trong-integration-service.md) cho việc gửi SIEM; [06.17](../../docs/06-thiet-ke-chi-tiet/17-ioc.md) cho danh sách IoC; [06.19](../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) cho bản tin cảnh báo và CEF; [06.23](../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.2 cho quyền; [ADR 0005](../../docs/adr/0005-outbox-cho-canh-bao-quan-tri-va-dang-ky.md) cho outbox. Khi spec và thiết kế lệch nhau, thiết kế đúng.

**Sẵn sàng tới đâu.** Phạm vi và hành vi đã chốt cho cả ba đợt. Chưa có LLD nào. Mỗi đợt cần LLD được duyệt trước khi viết mã (Q14), nên [27 ticket](issues/) của phase mở đầu mỗi đợt bằng một ticket viết LLD: 01, 11, 19. LLD đổi yêu cầu nào thì sửa ticket của đợt đó. Đợt 2 và Đợt 3 không chờ nhau. Ticket 20 (nhập tệp STIX) chỉ chờ LLD của nó, không chờ Đợt 1.

## Problem Statement

EDR Server phát hiện được tấn công trên KT-05 trong vài giây, nhưng chỉ người đang mở Web Console mới biết. Ban đêm không ai mở Console thì một cảnh báo Nghiêm trọng nằm im tới sáng.

Tổ chức đã có SIEM gom log của tường lửa, máy chủ và ứng dụng. Cảnh báo của EDR không vào đó, nên người trực phải mở hai hệ thống và tự nối chúng bằng mắt. Muốn đưa sang, họ xuất tệp CEF từng đợt bằng tay.

IoC thì phải có người tải tệp CSV về rồi nhập. Nguồn công bố mã băm mới mỗi giờ mà danh sách trong EDR chỉ mới bằng lần nhập gần nhất, có khi cách một tuần. Nhiều nguồn chỉ phát STIX, dạng EDR chưa đọc được.

## Solution

Administrator khai SIEM, máy chủ email và nguồn IoC ở trang **Tích hợp**. Trang này cho mọi vai trò thấy kết nối nào đang chạy, lỗi gần nhất là gì và còn bao nhiêu bản tin chờ.

Mỗi **bản tin cảnh báo** thành một dòng CEF ở SIEM trong vài giây. SIEM ngừng rồi chạy lại thì phần thiếu được gửi bù. **Quy tắc email** quyết định cảnh báo nào báo cho ai: mức Nghiêm trọng tới trong một phút, mức khác gom lại. **Nguồn IoC** tự kéo mỗi giờ và nạp vào danh sách của riêng nó. Nơi không có Internet thì nhập tệp STIX bằng tay. Kết nối hỏng thì có **cảnh báo hệ thống**.

Phase 5 giao theo ba đợt, mỗi đợt dùng được ngay (Q30):

| Đợt | Người dùng làm được gì |
| --- | --- |
| 1 | Thấy cảnh báo của KT-05 ở bộ nhận SIEM, gửi lại được khi SIEM thiếu |
| 2 | Nhận email về cảnh báo Nghiêm trọng mà không cần mở Console |
| 3 | IoC từ nguồn ngoài tự về mỗi giờ và khớp với sự kiện; nhập được tệp STIX |

## User Stories

### Đợt 1 · Khai và thử kết nối SIEM

1. Là Administrator, tôi muốn khai địa chỉ, cổng, CA tin cậy và mức độ tối thiểu của SIEM trên Console, để không phải sửa tệp trên máy chủ.
2. Là Administrator, tôi muốn gửi một bản thử có mã `EDR-TEST-…`, để tìm nó trên SIEM và biết đường đi đã thông.
3. Là Administrator, tôi muốn Console nói "đã gửi lên kết nối" chứ không nói "thành công", để không tưởng SIEM đã đọc được.
4. Là Administrator, tôi muốn kết nối bị từ chối khi chứng chỉ của SIEM sai CA, sai tên hoặc hết hạn, và thấy đúng lý do, để sửa đúng chỗ.
5. Là Administrator, tôi muốn nạp chứng chỉ và khoá phía EDR khi SIEM đòi, để SIEM biết ai đang gửi.
6. Là Administrator, tôi muốn khoá và mật khẩu đã lưu không xem lại được, để người mượn máy không lấy được.
7. Là Administrator, tôi muốn mọi lần đổi cấu hình có bản ghi kiểm toán, để biết ai đã đổi đích gửi.
8. Là người vận hành, tôi muốn địa chỉ trỏ vào chính EDR Server bị từ chối, để tài khoản quản trị bị chiếm không dò được database.

### Đợt 1 · Nhận cảnh báo ở SIEM

9. Là SOC Analyst, tôi muốn mỗi bản tin của một cảnh báo thành một dòng ở SIEM, để thấy cuộc tấn công còn tiếp diễn.
10. Là SOC Analyst, tôi muốn mọi dòng của một cảnh báo mang cùng `AlertID`, để gom chúng lại và mở đúng cảnh báo trên Console.
11. Là SOC Analyst, tôi muốn mỗi dòng có ID bản tin, để SIEM bỏ được dòng trùng.
12. Là SOC Analyst, tôi muốn dòng có số Máy và tối đa 10 tên Máy, để tìm theo tên Máy nào trong số đó cũng ra.
13. Là SOC Analyst, tôi muốn cảnh báo IoC mang giá trị IoC đầy đủ, để nối với log tường lửa.
14. Là SOC Analyst, tôi muốn tên luật tiếng Việt và ký tự lạ hiện đúng ở SIEM, để không ai chèn được dòng giả.
15. Là Administrator, tôi muốn đặt mức độ tối thiểu, để SIEM không nhận cảnh báo mức Thấp.

### Đợt 1 · Khi SIEM hỏng

16. Là SOC Analyst, tôi muốn vẫn xem được cảnh báo trong EDR khi SIEM ngừng, để việc trực không bị đứt.
17. Là Administrator, tôi muốn bản tin chờ và tự gửi tiếp khi SIEM chạy lại, để không phải làm gì thêm.
18. Là Administrator, tôi muốn phần có thể đã mất lúc đứt kết nối được gửi lại, để SIEM không thiếu cảnh báo.
19. Là Administrator, tôi muốn gửi lại một khoảng giờ trong 7 ngày gần nhất, để bù khi SIEM mất dữ liệu.
20. Là SOC Analyst, tôi muốn có cảnh báo khi SIEM hỏng quá 15 phút, và mức Cao khi tồn quá 5 ngày, để xử lý trước khi mất bản tin.
21. Là người dùng Read-only, tôi muốn xem tình trạng kết nối, để trả lời được vì sao SIEM thiếu cảnh báo.
22. Là Administrator, tôi muốn bật SIEM thì chỉ gửi từ lúc bật và được chỉ khoảng nào chưa gửi, để tự quyết có gửi lại không.

### Đợt 2 · Quy tắc email

23. Là Administrator, tôi muốn khai máy chủ SMTP và gửi thử tới một địa chỉ, để chắc là thư đi được.
24. Là Administrator, tôi muốn đặt quy tắc theo mức độ, nhóm và nguồn, kèm tối đa 20 địa chỉ nhận, để mỗi đội nhận đúng phần của mình.
25. Là Administrator, tôi muốn chọn một nhóm là gồm cả nhóm con, kể cả nhóm con tạo sau, để không phải sửa quy tắc khi cây đổi.
26. Là SOC Analyst, tôi muốn được báo khi cảnh báo cũ tăng lên mức khớp quy tắc, để không bỏ lỡ lúc nó thành nghiêm trọng.
27. Là SOC Analyst, tôi muốn được báo khi cảnh báo lan sang nhóm của tôi, để biết phòng mình bắt đầu bị ảnh hưởng.
28. Là SOC Analyst, tôi muốn cảnh báo chỉ tăng số lần thì không gửi thêm email, để hộp thư không đầy.

### Đợt 2 · Nhận email

29. Là SOC Analyst, tôi muốn cảnh báo Nghiêm trọng tới hộp thư trong một phút, để xử lý ngoài giờ.
30. Là SOC Analyst, tôi muốn cảnh báo mức khác được gom thành một email, để đọc một lần.
31. Là SOC Analyst, tôi muốn một đợt mã độc trên 200 Máy không thành 200 email, để không bỏ sót giữa đống thư.
32. Là SOC Analyst, tôi muốn bấm liên kết trong email là mở đúng cảnh báo, để không phải tìm lại.
33. Là Administrator, tôi muốn email không chứa IP, tài khoản, đường dẫn hay mã băm, để thư bị chuyển tiếp cũng ít lộ thông tin.
34. Là SOC Analyst, tôi muốn cảnh báo đã đóng trước lúc gửi không nằm trong email gom, để không đọc lại việc đã xong.
35. Là Administrator, tôi muốn xem lịch sử gửi 30 ngày kèm email không gửi được, để trả lời "vì sao tôi không nhận được thư".
36. Là SOC Analyst, tôi muốn máy chủ email hỏng rồi chạy lại thì phần chờ gộp thành một email, để không nhận dồn dập.
37. Là người vận hành, tôi muốn khôi phục PostgreSQL mà không gửi lại email của cả tuần, để không gây báo động nhầm.

### Đợt 3 · Nguồn IoC

38. Là Administrator, tôi muốn khai một collection TAXII và kéo thử, để thấy nhận được gì trước khi nó tạo cảnh báo.
39. Là Administrator, tôi muốn thấy số IoC bị bỏ qua theo từng lý do, để biết nguồn này có hợp không.
40. Là SOC Analyst, tôi muốn IoC mới có hiệu lực trong khoảng một giờ mà không ai phải nhập, để bắt kịp chiến dịch đang diễn ra.
41. Là SOC Analyst, tôi muốn IoC mới của nguồn được đối chiếu lùi 7 ngày, để biết đã có Máy nào dính chưa.
42. Là SOC Analyst, tôi muốn IoC bị nguồn gỡ thì thôi hiệu lực trong ngày, để không báo nhầm mãi.
43. Là SOC Analyst, tôi muốn IoC tôi thu hồi không sống lại ở lần kéo sau, trừ khi nguồn phát hành phiên bản mới hơn, để không phải thu hồi mỗi ngày.
44. Là Administrator, tôi muốn đặt mức độ và số ngày hiệu lực cho từng nguồn, để nguồn kém tin cậy không tạo cảnh báo mức Cao.
45. Là Administrator, tôi muốn nguồn trả về gần như rỗng thì danh sách cũ được giữ và tôi được hỏi, để lỗi của nguồn không tắt việc phát hiện.
46. Là SOC Analyst, tôi muốn một nguồn quá lớn không chiếm hết chỗ của danh sách tôi nhập tay, để vẫn thêm được IoC khẩn cấp.
47. Là Administrator, tôi muốn tắt nguồn mà giữ IoC tới hết hạn, hoặc xoá nguồn cùng danh sách của nó, để ngừng dùng đúng cách.
48. Là SOC Analyst, tôi muốn có cảnh báo khi nguồn không kéo được quá 24 giờ, để không tưởng danh sách vẫn mới.

### Đợt 3 · Tệp STIX

49. Là SOC Analyst ở nơi không có Internet, tôi muốn nhập tệp STIX 2.1 bằng tay, để dùng được IoC mà đơn vị bạn gửi.
50. Là SOC Analyst, tôi muốn thấy số nhận và số bỏ qua trước khi bấm Nhập, để không nhầm là cả tệp đã vào.
51. Là SOC Analyst, tôi muốn IoC có thêm điều kiện (như IP kèm cổng) bị bỏ qua thay vì nhập phần IP, để không báo nhầm.

## Implementation Decisions

### Ranh giới

- Thêm đúng một container là **Integration Service**, viết bằng Go, có database, role, danh tính mTLS và tài khoản bus riêng. Nó gửi SIEM, gửi email và kéo IoC (Q4, ADR 0017).
- Ba việc chạy độc lập trong tiến trình: một việc treo hay hỏng không giữ hai việc kia.
- **Alert Management** giữ quy tắc email và quyết định cảnh báo nào cần email. Integration Service giữ cấu hình SMTP và việc gửi.
- **Detection engine** vẫn giữ mọi danh sách IoC. Integration Service giữ cấu hình nguồn, mốc kéo và lịch sử kéo, không giữ IoC.
- **API Gateway** kiểm phiên và quyền trước khi gọi. Không service nào khác gọi ra ngoài.
- Integration Service đọc và ghi topic `alert`: đọc để gửi SIEM, ghi cảnh báo hệ thống qua outbox. Không có topic mới.

### Kết nối ra ngoài

- Bắt buộc TLS với cả ba, kiểm chuỗi chứng chỉ và tên máy, không có lựa chọn bỏ kiểm. Dùng CA hệ thống, hoặc CA nội bộ do Administrator nạp (Q28).
- Được nối tới IP nội bộ của tổ chức. Chặn loopback, link-local và mạng container của EDR. Kiểm trên địa chỉ IP thật ngay lúc nối, không chỉ trên tên máy lúc lưu, để tên miền đổi địa chỉ sau đó cũng không lọt (Q29).
- Bí mật mã hoá bằng tệp khoá riêng nằm ngoài database, theo cách của bí mật mã gỡ. Mất khoá thì Console báo phải nhập lại. Bí mật không có trong log, lỗi, kiểm toán hay phản hồi API (Q39).
- SMTP nhận tên và mật khẩu hoặc không đăng nhập. TAXII nhận Basic, token Bearer hoặc không đăng nhập (Q37). Không hỗ trợ proxy HTTP (Q38).

### SIEM

- Một đích, CEF qua syslog TLS, đóng khung theo RFC 5425 (độ dài đứng trước mỗi bản tin). Lọc theo mức độ tối thiểu, mặc định gửi hết (Q3, Q17).
- Mỗi bản tin cảnh báo một dòng. `cnt` là phần tăng thêm của bản tin đó, không phải tổng. Dòng mang ID bản tin, không mang trạng thái xử lý (Q5).
- Dòng CEF thêm số Máy, tối đa 10 tên Máy và giá trị IoC đầy đủ. Tệp xuất ở trang Cảnh báo có cùng các trường này, vì dùng chung một hàm dựng (Q31).
- Thứ tự gửi theo thứ tự trên topic. Offset chỉ dời sau khi dòng đã ghi lên kết nối. Kết nối đứt thì gửi lại mọi dòng đã gửi trong 5 phút trước đó rồi mới gửi tiếp (Q15).
- Gửi lại bằng tay chạy riêng với luồng chính: cảnh báo mới không phải chờ nó xong. Khoảng giờ tính theo giờ bản tin lên topic (Q16).
- Bật thì gửi từ lúc bật. Tắt thì bản tin mới không được gửi và không tự gửi bù. Đổi địa chỉ thì phần đang chờ sang đích mới (Q33).

### Email

- Quy tắc gồm tên, mức độ tối thiểu, nhóm (hoặc "Mọi nhóm"), nguồn cảnh báo và 1–20 địa chỉ nhận (Q8).
- Xét ở **mọi** bản tin, trong cùng giao dịch nhận bản tin. Cặp quy tắc và cảnh báo đã có email thì không xét nữa (Q6). Sửa quy tắc không xét lại cảnh báo cũ cho tới khi có bản tin mới (Q34).
- Nhóm khớp khi có ít nhất một Máy của bản tin nằm trong nhóm đó hoặc nhóm con, theo cây nhóm lúc nhận. Cảnh báo không gắn Máy chỉ khớp "Mọi nhóm" (Q20).
- Nghiêm trọng gửi ngay. Mức khác gom 5 phút cho mỗi quy tắc. Quá 10 email gửi ngay trong 10 phút thì phần sau vào email gom (Q7).
- Bản tin tạo quá 24 giờ trước thì không sinh email. Email chờ quá 24 giờ thì bỏ. Cả hai có dòng trong lịch sử gửi (Q21, Q35).
- Cảnh báo đã đóng trước lúc gửi thì bỏ khỏi email gom (Q36).
- Email ghi **tên luật**, không ghi tiêu đề cảnh báo. Tiêu đề của cảnh báo IoC chứa IP hoặc mã băm (`Phát hiện IoC 203.0.113.9`), nên dùng tiêu đề là trái Q9. Email về IoC vì vậy ghi "Đối chiếu IoC" kèm tên Máy, giá trị xem trên Console.
- Email chỉ có chữ thường, không HTML: tên luật và tên Máy có thể do kẻ tấn công đặt.

### Nguồn IoC và STIX

- Một nguồn là một collection TAXII 2.1, giữ đúng một danh sách IoC. Danh sách này không nhập đè bằng tệp được; SOC Analyst vẫn thu hồi và loại trừ được từng IoC (Q11, Q13).
- Vòng đời: vừa khai → đã kéo thử → đang bật → đang tắt. Bật lần đầu thì đối chiếu lùi 7 ngày (Q27).
- Mỗi giờ kéo phần mới từ mốc đã lưu. Mỗi đêm kéo lại toàn bộ trong khoảng số ngày hiệu lực của nguồn, rồi bỏ IoC không còn thấy (Q22, Q23).
- Danh sách mới chỉ thay danh sách cũ sau khi đã nhận trọn và kiểm xong, trong một giao dịch. Mốc kéo chỉ dời sau đó.
- Nhận mẫu STIX có một phép so bằng, hoặc nhiều phép nối bằng "hoặc", trên SHA-256, SHA-1, MD5, IPv4 và IPv6 đơn. Mẫu khác thì bỏ qua và đếm theo lý do (Q26). Riêng khuôn hai vế mà MISP ghi một IP được tính là một IP (người dùng, 29/12/2026; 06.17 mục 18.3). Giá trị không bao giờ hợp lệ của 06.17 (IP nội bộ, mã băm tệp rỗng) cũng bỏ qua và đếm.
- Mức độ theo loại IoC, sửa được cho từng nguồn. Không suy mức độ từ `confidence` của STIX. Đối tượng có `revoked: true` thì gỡ khỏi danh sách.
- Hạn là `valid_until`; thiếu thì `modified` cộng số ngày hiệu lực của nguồn, mặc định 90 (Q23).
- Thu hồi ghi kèm phiên bản (`modified`) lúc thu hồi. Chỉ phiên bản muộn hơn mới làm IoC có hiệu lực lại (Q10). Thu hồi ở dòng của danh sách nguồn chỉ có tác dụng ở danh sách đó (người dùng, 29/12/2026; Đ53 của 06.17).
- Mỗi nguồn mặc định 20.000 IoC, tổng trần các nguồn 40.000. Vượt thì giữ phần có `modified` mới nhất, Console ghi số đã bỏ (Q24).
- Lần kéo đêm làm mất quá nửa danh sách thì thành **bản kéo chờ xác nhận**. Trong lúc chờ, danh sách cũ vẫn được đối chiếu (Q25).
- Tệp STIX nhập tay đi cùng đường với tệp CSV: có bước kiểm trước, vào một danh sách có tên, theo quy tắc thu hồi của tệp. Khác CSV ở chỗ IoC không hỗ trợ được bỏ qua thay vì từ chối cả tệp (Q12, Q26).

### Cảnh báo hệ thống

| Tình huống | Mức |
| --- | --- |
| SIEM không gửi được quá 15 phút | Trung bình |
| Bản tin chờ gửi SIEM cũ quá 5 ngày | Cao |
| Máy chủ email không gửi được quá 15 phút | Trung bình |
| Nguồn IoC không kéo được quá 24 giờ, hoặc có bản kéo chờ xác nhận | Trung bình |

Mỗi kết nối là một thực thể, nên mỗi kết nối hỏng một cảnh báo. Mọi tài khoản thấy các cảnh báo này, vì chúng không mang dữ liệu của Máy nào.

### Quyền

| Việc | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| Xem tình trạng và lỗi gần nhất của ba loại kết nối | Có | Có | Có |
| Cấu hình SIEM, SMTP, nguồn IoC; bản thử, gửi lại, kéo thử, xác nhận bản kéo | Có | Không | Không |
| Quy tắc email, người nhận, lịch sử gửi | Có | Không | Không |
| Nhập tệp STIX, thu hồi, loại trừ IoC | Có | Có | Không |

Tên hành động ở 06.23 mục 1.2. Mọi thao tác ghi có kiểm toán trong cùng giao dịch.

## Testing Decisions

**Thế nào là test tốt.** Test quan sát hành vi qua interface công khai: dòng mà bộ nhận SIEM đọc được, thư trong hộp thư giả lập, IoC có hiệu lực, phản hồi API, nội dung Web Console. Không đọc bảng nội bộ khi interface cho thấy được. Đồng hồ được tiêm vào, không `sleep` dài. PostgreSQL và Redpanda là bản thật theo phiên bản ghim.

**Seam kiểm thử** (seam là chỗ test chạm vào hệ thống). **Đã chốt** (người dùng, 27/12/2026).

1. **Biên lab: Agent giả lập và Web Console vào; Filebeat, máy chủ SMTP giả lập và máy chủ TAXII giả lập ra.** Seam chính, mọi ca nghiệm thu đi qua đây. Filebeat tự đọc CEF nên kết quả không phụ thuộc mã của ta.
2. **Biên Integration Service: bản tin trên topic `alert` và gRPC một đầu, máy chủ TLS do test điều khiển đầu kia.** Service thật với PostgreSQL và Redpanda thật. Dùng khi cần ngắt kết nối đúng một thời điểm, nhận chậm, trả lỗi SMTP từng mã, hay ngắt giữa hai trang TAXII.

Quy tắc email được thử ở biên đang có của Alert Management: bản tin vào, hàng chờ email ra. Quy tắc thuần có unit test riêng: đọc mẫu STIX (có fuzz), dựng dòng CEF theo bộ mẫu, kiểm địa chỉ đích.

**Ca bắt buộc**

| Đợt | Ca | Dấu hiệu đạt |
| --- | --- | --- |
| 1 | Agent giả lập gây cảnh báo, tên luật có tiếng Việt, gạch đứng và xuống dòng | Bộ nhận đọc đúng mọi trường, trong 5 giây (p95) |
| 1 | Giết bộ nhận, rồi giết Integration Service, giữa 10.000 bản tin | Tập ID ở bộ nhận bằng tập ID trên topic; dòng trùng giữ nguyên ID |
| 1 | Bộ nhận giữ kết nối nhưng ngừng đọc, rồi đứt | Các dòng nằm trong bộ đệm được gửi lại |
| 1 | Bộ nhận ngừng tới khi tồn 10.000 bản tin | Hết tồn trong 5 phút; cảnh báo hệ thống có sau 15 phút |
| 1 | CA sai, tên máy sai, chứng chỉ hết hạn (lặp lại cho SMTP ở Đợt 2, TAXII ở Đợt 3) | Từ chối, Console nêu đúng lý do |
| 1 | Địa chỉ trỏ tới `127.0.0.1`, `169.254.169.254`, `postgres`, và tên miền đổi sang các IP đó sau khi lưu | Không có kết nối nào tới đó |
| 1 | Gửi lại một khoảng giờ trong khi cảnh báo mới vẫn tới | Cảnh báo mới không chậm hơn; kiểm toán có một bản ghi |
| 1 | Tắt SIEM một giờ rồi bật lại | Không tự gửi phần của giờ đó; Console nêu đúng khoảng |
| 2 | Cảnh báo Nghiêm trọng | Thư tới trong 60 giây (p95) |
| 2 | Cảnh báo mức Trung bình ở nhóm Kho, sau đó lan sang Kế toán, sau đó tăng lên Cao | Mỗi quy tắc đúng một email, đúng lúc nó khớp |
| 2 | 200 cảnh báo Nghiêm trọng trong một phút | 10 email gửi ngay, phần còn lại nằm trong email gom |
| 2 | SMTP trả lỗi tạm, lỗi hẳn, đứt sau khi đã nhận thư | Gửi lại; ghi không gửi được; ghi có thể trùng |
| 2 | SMTP hỏng 23 giờ và 25 giờ | Lần đầu một email gộp, lần sau bỏ và ghi lịch sử |
| 2 | Giết Alert Management, rồi Integration Service, ở từng bước | Không sót email |
| 2 | Khôi phục PostgreSQL của Alert Management về ba ngày trước | Không có email cho bản tin quá 24 giờ |
| 2 | Tìm IP, tài khoản, đường dẫn, mã băm trong mọi thư, kể cả thư về cảnh báo IoC | Không có |
| 3 | Nguồn 20.000 IoC | Có hiệu lực trong 5 phút; sự kiện 6 ngày trước ra cảnh báo |
| 3 | Ngắt ở từng trang của lần kéo; giết Integration Service giữa lần kéo | Danh sách cũ còn nguyên, lần sau kéo xong |
| 3 | Thu hồi, rồi kéo đêm; sau đó nguồn phát hành phiên bản mới | Vẫn thu hồi; sau đó có hiệu lực lại |
| 3 | Nguồn trả về rỗng, và trả về đúng một nửa | Giữ bản cũ và chờ xác nhận; áp dụng bình thường |
| 3 | Nguồn 37.000 IoC, danh sách tay 9.000 | Giữ 20.000 mới nhất, Console ghi đã bỏ 17.000; nhập tay vẫn được |
| 3 | Mẫu STIX có "và", có tên miền, có IP nội bộ, sai cú pháp | Bỏ qua và đếm đúng lý do, phần còn lại vẫn vào |
| 1–3 | SOC Analyst và Read-only gọi thẳng API ngoài quyền | Bị từ chối, có bản ghi kiểm toán |
| 1–3 | Tìm bí mật kết nối trong log, bus, kiểm toán, phản hồi API | Không có |
| 3 | Nâng cấp lab cuối Phase 4 có dữ liệu | Mọi tích hợp tắt, luật, cảnh báo và danh sách IoC cũ vẫn chạy |

**Phân bổ.** `make check-fast` chạy unit test. `make test` chạy seam 2. `lab-smoke` có một ca đầu cuối cho mỗi loại kết nối; `lab-console` có trang Tích hợp và quy tắc email; `lab-upgrade` có nâng cấp từ cuối Phase 4. Ca 10.000 bản tin chạy cùng `lab-events` hoặc riêng, chốt ở LLD Đợt 1.

## Out of Scope

- Gửi telemetry sang SIEM (Q2); LEEF (Q3); nhiều đích SIEM; lọc SIEM theo nhóm (Q17).
- Gửi việc đổi trạng thái xử lý sang SIEM (Q5).
- Địa chỉ email trong tài khoản người dùng; mẫu email tuỳ chỉnh; nhắn tin, webhook, SOAR.
- OAuth2 cho SMTP và TAXII (Q37); proxy HTTP (Q38); kết nối không TLS (Q28).
- IoC là tên miền, URL, dải IP; IoC nhiều điều kiện (Q11, Q26); đẩy IoC xuống Agent.
- Đưa IoC hoặc cảnh báo của EDR lên TIP.
- Kiểm với SIEM, máy chủ email và TIP thật (việc 5.3, 7.4).

## Further Notes

- **Đã có trên `main`:** topic `alert` một partition, giữ 7 ngày; hàm dựng CEF và bộ mẫu ở `internal/contract/alertcontract/testdata/cef/`; đường nhập IoC một giao dịch, đối chiếu lùi, thu hồi, loại trừ; cách mã hoá bằng tệp khoá của bí mật mã gỡ; `EDR_API_GATEWAY_ORIGIN` làm địa chỉ Console.
- **LLD cần viết**, mỗi đợt một bản: Đợt 1 là LLD của container Integration Service, gồm phần kết nối chung và gửi SIEM; Đợt 2 thêm phần email vào đó và phần quy tắc vào 06.19; Đợt 3 thêm phần nguồn vào đó, phần tệp STIX và danh sách của nguồn vào 06.17.
- **Để LLD chốt:**
  - (a) Hàm dựng CEF nằm trong `internal/alertmanagement`, mà linter cấm container này dùng mã của container kia (ADR 0001). Phải chuyển sang gói dùng chung.
  - (b) Cỡ dòng CEF. RFC 5425 chỉ buộc bên nhận đọc được 2.048 byte, và khuyên 8.192. Dòng có 10 tên Máy và đường dẫn dài có thể vượt mức đầu; cần trần và thứ tự bỏ trường.
  - (c) Alert Management lấy cây nhóm ở đâu để xét quy tắc ngay trong giao dịch nhận bản tin. Cây do Agent Management giữ; Agent Management dừng thì việc nhận cảnh báo không được dừng theo.
  - (d) Yêu cầu gửi email đi từ Alert Management sang Integration Service bằng lời gọi nào, và lần gọi lại không sinh hai email.
  - (e) Trần của tệp STIX. 10.000 IoC dạng STIX lớn hơn nhiều so với 3 MiB của CSV và trần 4 MiB mặc định của gRPC.
  - (f) Mỗi lần kéo có IoC mới tạo một việc đối chiếu lùi 7 ngày. Nhiều nguồn kéo mỗi giờ có thể xếp chồng các việc này.
  - (g) Khôi phục PostgreSQL của Integration Service về bản cũ: mốc kéo lùi, lịch sử gửi mất, còn offset trên bus thì không lùi.
  - (h) Giấy phép và cỡ image của Filebeat trong CI. Nó chỉ dùng trong lab, không đóng gói vào sản phẩm.
- Bản Vector đang ghim có biên dịch sẵn sink socket mà nay không dùng tới. Giữ nguyên; bỏ ra phải dựng lại image và đổi digest.
- **Merge** (Q14): ticket gộp vào nhánh `phase5/dot-N`, CI chạy trên PR nháp, người dùng xem PR cuối đợt rồi mới vào `main`.
- Khi hoàn thành phase, viết `docs/phase/05-…` theo hướng dẫn phase guide và thêm liên kết vào README.
