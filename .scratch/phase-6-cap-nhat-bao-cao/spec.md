# Spec Phase 6 — Cập nhật, dashboard và báo cáo

Status: ready-for-agent

Phạm vi đã thống nhất ngày 29/12/2026 qua ba vòng hỏi, ghi thành Q1–Q35 trong [kế hoạch triển khai, Phase 6](../../docs/04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-6). Số Q bên dưới là câu hỏi của Phase 6, không trùng nghĩa với Q cùng số của các phase trước. Dùng [thuật ngữ EDR Server](../../GLOSSARY.md). Phần không có số Q là đề xuất của người viết, gồm cả các seam kiểm thử, chờ người dùng duyệt cùng spec này.

**Thiết kế nguồn.** [04.3](../../docs/03-kien-truc-backend.md) v1.41 mục 9.5, 9.6, 9.10 bước 1–3, 11.5, 11.6, 12.2; [ADR 0018](../../docs/adr/0018-khoa-ky-goi-nam-ngoai-server.md) cho khoá ký; [ADR 0019](../../docs/adr/0019-ban-cap-nhat-di-qua-duong-policy.md) cho đường gửi xuống Agent; [ADR 0020](../../docs/adr/0020-bao-cao-o-report-service-dashboard-khong-service-rieng.md) cho chỗ đặt dashboard và báo cáo; [LLD 9.3](../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) cho policy; [06.16](../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) cho luật; [06.19](../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) cho cảnh báo. Khi spec và thiết kế lệch nhau, thiết kế đúng.

**Sẵn sàng tới đâu.** Phạm vi và hành vi đã chốt. Chưa có LLD nào. Phase làm **một đợt duy nhất** (Q34), nhưng mỗi LLD vẫn phải được duyệt trước khi viết mã của phần nó mô tả. Thứ tự làm ở mục Further Notes.

## Problem Statement

EDR Server phát hiện, cảnh báo và ra lệnh được cho Agent, nhưng không nâng cấp được chính Agent. Vá một lỗi của Agent nghĩa là cài lại bằng tay trên từng Máy. Dữ liệu nhận ra mã độc trên Máy cũng vậy: server không biết Máy nào đang dùng bản cũ, và không có đường nào đưa bản mới xuống trong mạng không có Internet.

Luật phát hiện thì chỉ có ba luật mẫu và những luật SOC tự gõ. Nhận một bộ luật từ bên khác phải chép tay từng luật.

Người quản lý hỏi "bao nhiêu máy đang được bảo vệ" thì không ai trả lời ngay được. Con số nằm rải ở trang Máy, trang Cảnh báo và trang Lệnh. Trạng thái của tháng trước thì đã mất, vì server chỉ giữ tình trạng lúc này. Server cũng không biết phần bảo vệ trên Máy có đang bật hay không.

## Solution

Administrator nhập **gói cập nhật** có ký bằng tệp ở trang **Gói cập nhật**. Có ba loại:

- **Gói Agent**: đặt **phiên bản Agent đích** cho một nhóm Máy, Agent tự tải, kiểm và nâng cấp. Bản lỗi thì Agent tự quay về bản cũ, và quá nhiều Máy lỗi thì server tự ngừng.
- **Bộ nhận diện mã độc**: bản mới tới **nhóm thử** trước, ổn thì tự ra mọi Máy. Quay lại bản trước được bất cứ lúc nào.
- **Gói luật**: xem trước luật nào thêm, đổi, bỏ rồi mới áp dụng. Luật mới chạy thử trước khi tạo cảnh báo.

Trang **Dashboard** trả lời bốn câu hỏi trong một màn hình: Máy nào không đạt, Agent đang ở phiên bản nào, đối tượng nào nguy hại nhất, cảnh báo xử lý tới đâu. Bấm vào số nào thì mở đúng danh sách đứng sau số đó. Trang **Báo cáo** tạo một trong năm mẫu báo cáo, giữ nguyên số liệu lúc tạo, tải về PDF hoặc CSV.

## User Stories

### Gói cập nhật

1. Là Administrator, tôi muốn nhập một gói bằng tệp trên Console, để cập nhật được cả khi mạng không có Internet.
2. Là Administrator, tôi muốn gói bị sửa, ký bằng khoá lạ hoặc sai loại bị từ chối kèm lý do, để không đưa nhầm gói giả vào kho.
3. Là Administrator, tôi muốn thấy loại gói, phiên bản, ngày phát hành, cỡ và người nhập, để chắc mình nhập đúng gói.
4. Là Administrator, tôi muốn gói đòi server mới hơn bị từ chối với lời nhắc nâng cấp server trước, để Agent mới không gặp server cũ.
5. Là Administrator, tôi muốn thấy tiến độ tải tệp lớn lên và huỷ được giữa chừng, để không phải đoán nó có đang chạy không.
6. Là Administrator, tôi muốn nhập lại đúng gói đã có thì được báo là đã có, để bấm hai lần không sinh hai bản.
7. Là Administrator, tôi muốn xoá gói Agent không dùng nữa, và bị chặn khi còn nhóm đang nhắm bản đó, để giải phóng chỗ mà không làm hỏng việc nâng cấp.
8. Là Administrator, tôi muốn đủ 10 phiên bản Agent thì được nhắc xoá bớt, để kho không phình mãi.
9. Là người vận hành, tôi muốn đặt khoá công khai bằng tệp trên máy chủ và nhận nhiều khoá cùng lúc, để đổi khoá dần mà không gián đoạn.
10. Là người vận hành, tôi muốn gỡ một khoá bị lộ thì gói ký bằng khoá đó không nhập được nữa, để chặn gói giả.
11. Là người vận hành, tôi muốn Administrator không thêm được khoá trên Console, để tài khoản quản trị bị chiếm không đẩy được phần mềm lạ xuống Máy.
12. Là người phát triển, tôi muốn một công cụ dòng lệnh sinh khoá, đóng gói và ký, để thử mọi loại gói trong lab.
13. Là người dùng Read-only, tôi muốn xem các gói và bản đang phát hành, để biết hệ thống đang dùng gì.
14. Là Administrator, tôi muốn mọi lần nhập, xoá, phát hành và tạm dừng có bản ghi kiểm toán, để biết ai đã đưa gì xuống Máy.

### Nâng cấp Agent

15. Là Administrator, tôi muốn đặt phiên bản Agent đích cho một nhóm và nhóm con kế thừa, để không phải đặt từng Máy.
16. Là Administrator, tôi muốn thử bản mới ở một nhóm nhỏ trước khi đặt cho nhóm cha, để lỗi không lan ra cả tổ chức.
17. Là Administrator, tôi muốn khoá phiên bản đích ở nhóm cha, để nhóm con không tự đi lệch.
18. Là Administrator, tôi muốn thấy số Máy sẽ nâng cấp trước khi lưu, để biết ảnh hưởng.
19. Là Administrator, tôi muốn nhóm chưa đặt phiên bản đích thì Agent giữ nguyên, để không có gì tự đổi sau khi nâng cấp server.
20. Là người dùng Máy, tôi muốn các Máy tải rải ra trong 30 phút, để mạng của văn phòng không nghẽn.
21. Là SOC Analyst, tôi muốn sự kiện và cảnh báo vẫn về đều trong lúc cả nhóm tải gói, để không mất tầm nhìn đúng lúc hệ thống đang đổi.
22. Là Administrator, tôi muốn Agent mất mạng giữa lúc tải thì tải tiếp phần còn lại, để đường truyền yếu vẫn nâng cấp được.
23. Là Administrator, tôi muốn thấy mỗi Máy Đang chờ, Đang tải, Chờ khởi động lại, Đã lên hay Lỗi, để biết còn bao nhiêu Máy chưa xong.
24. Là Administrator, tôi muốn Agent lỗi khởi động thì tự quay về bản cũ và báo lý do, để Máy không mất bảo vệ.
25. Là Administrator, tôi muốn bấm Thử lại cho Máy bị lỗi, để không phải đổi phiên bản đích.
26. Là Administrator, tôi muốn server tự ngừng một phiên bản khi nhiều Máy lỗi, để một bản hỏng dừng lại lúc nửa đêm mà không cần ai trực.
27. Là Administrator, tôi muốn xem Máy nào lỗi vì sao rồi mới cho chạy tiếp, để quyết có căn cứ.
28. Là Administrator, tôi muốn hạ một nhóm về phiên bản cũ hơn sau khi xác nhận, để thoát khỏi một bản lỗi nhẹ nhưng vẫn khởi động được.
29. Là Administrator, tôi muốn Máy chuyển sang nhóm có phiên bản đích thấp hơn thì giữ nguyên bản đang chạy, để chuyển nhóm không thành hạ cấp ngoài ý muốn.
30. Là người vận hành, tôi muốn khôi phục database về hôm qua mà không Máy nào tự hạ phiên bản, để việc phục hồi không gây thêm sự cố.
31. Là Administrator, tôi muốn Agent bản cũ chưa biết tự nâng cấp hiện "Agent chưa hỗ trợ", để biết Máy nào phải cài tay.

### Bộ nhận diện mã độc

32. Là Administrator, tôi muốn nhập xong rồi mới bấm Phát hành, để chọn được thời điểm.
33. Là Administrator, tôi muốn chọn một nhóm thử nhận bản mới trước, để một bản nhận nhầm tệp hệ thống không làm hỏng mọi Máy.
34. Là Administrator, tôi muốn bản mới tự ra mọi Máy sau thời gian thử nếu không có gì bất thường, để không phải canh.
35. Là Administrator, tôi muốn thời gian thử chỉ tính khi đã có Máy thật sự nạp bản mới, để tối thứ Sáu cả nhóm tắt máy thì bản mới không tự ra.
36. Là Administrator, tôi muốn bản mới bị giữ lại khi có Máy nạp lỗi hoặc nhóm thử có quá nhiều tệp bị cách ly, để dấu hiệu xấu chặn được việc phát hành.
37. Là Administrator, tôi muốn được nhắc khi chưa chọn nhóm thử, để biết mình đang phát hành thẳng cho mọi Máy.
38. Là Administrator, tôi muốn phát hành ngay cho mọi Máy kèm lý do, để đối phó khi mã độc đang lan.
39. Là Administrator, tôi muốn tạm dừng một bản đang ra dở, để Máy chưa nhận thì thôi không nhận.
40. Là Administrator, tôi muốn đưa mọi Máy về bản trước, để dừng việc nhận nhầm.
41. Là SOC Analyst, tôi muốn biết Máy nào còn dùng bản cũ, để không tin nhầm vào kết quả quét của Máy đó.
42. Là SOC Analyst, tôi muốn được báo khi quá 7 ngày không ai nhập bản mới, để không quên việc này.
43. Là người dùng Máy, tôi muốn Agent chỉ tải những tệp đã đổi, để cập nhật nhanh và nhẹ mạng.

### Tình trạng lớp bảo vệ

44. Là SOC Analyst, tôi muốn thấy lớp bảo vệ trên Máy đang bật, bị tắt hay lỗi kèm lý do, để biết Máy nào chỉ đang "online" mà không được bảo vệ.
45. Là SOC Analyst, tôi muốn được báo khi lớp bảo vệ của một Máy tắt quá 15 phút, để kiểm tra có phải kẻ tấn công tắt không.
46. Là SOC Analyst, tôi muốn sự cố làm tắt bảo vệ ở hàng trăm Máy thành một cảnh báo, để danh sách cảnh báo vẫn đọc được.
47. Là SOC Analyst, tôi muốn Agent bản cũ không báo tình trạng này thì hiện "Chưa biết", để không tưởng nhầm là đang bật.

### Gói luật

48. Là Administrator, tôi muốn nhập một gói luật và xem trước luật nào thêm, đổi, bỏ, để biết điều gì sắp xảy ra.
49. Là SOC Analyst, tôi muốn luật mới trong gói vào Chạy thử, để không bị ngập cảnh báo ngay sau khi nhập.
50. Là SOC Analyst, tôi muốn luật đang bật giữ nguyên chế độ khi gói có bản mới, để việc phát hiện không bị ngắt.
51. Là SOC Analyst, tôi muốn luật bị bỏ khỏi gói thì Tạm dừng chứ không biến mất, để vẫn mở được cảnh báo cũ của nó.
52. Là Administrator, tôi muốn gói lớn hơn số chỗ còn trống thì phần thừa vào Nháp và được nói rõ từ trước, để luật SOC đang chạy không bị đẩy ra.
53. Là Administrator, tôi muốn gói có một luật sai thì cả gói bị từ chối và được chỉ rõ luật nào sai, để không áp dụng nửa vời.
54. Là SOC Analyst, tôi muốn nhân bản một luật trong gói để sửa, để chỉnh theo môi trường của mình mà không mất ở lần nhập sau.
55. Là SOC Analyst, tôi muốn trang Luật ghi luật thuộc gói nào, phiên bản nào, và lọc được theo gói, để biết luật từ đâu ra.
56. Là Administrator, tôi muốn gỡ một gói luật thì mọi luật của nó Tạm dừng, để ngừng dùng cả gói bằng một thao tác.

### Dashboard

57. Là người dùng ở mọi vai trò, tôi muốn thấy bao nhiêu Máy đạt, không đạt và chưa biết, để trả lời ngay câu "có bao nhiêu máy đang được bảo vệ".
58. Là Administrator, tôi muốn thấy số Máy vi phạm từng tiêu chí và bấm vào là mở đúng danh sách, để xử lý từng nguyên nhân.
59. Là Administrator, tôi muốn chỉnh các mốc thời gian của tiêu chí, để khớp quy định của tổ chức.
60. Là người dùng, tôi muốn xem xu hướng tới 30 ngày, để biết tình hình đang tốt lên hay xấu đi.
61. Là người dùng, tôi muốn ngày thiếu số liệu hiện thành chỗ trống, để không đọc nhầm thành số 0.
62. Là người dùng, tôi muốn lọc dashboard theo nhóm Máy, để xem riêng đơn vị của mình.
63. Là người dùng, tôi muốn mỗi khối ghi số liệu lúc mấy giờ, để biết nó còn mới không.
64. Là người dùng, tôi muốn một khối lỗi thì các khối khác vẫn hiện, để không mất cả trang vì một dịch vụ.
65. Là SOC Analyst, tôi muốn thấy 10 đối tượng xuất hiện ở nhiều Máy nhất, để biết thứ gì đang lan.
66. Là SOC Analyst, tôi muốn thấy cảnh báo theo mức độ và trạng thái, cùng cảnh báo Mới chờ lâu nhất, để biết việc nào bị bỏ quên.
67. Là SOC Analyst, tôi muốn đăng nhập xong vẫn vào trang Cảnh báo, để làm việc ngay.

### Báo cáo

68. Là SOC Analyst, tôi muốn tạo báo cáo theo mẫu, nhóm và khoảng thời gian, để nộp cho quản lý mà không phải chép số.
69. Là SOC Analyst, tôi muốn báo cáo chạy nền và tôi được làm việc khác, để không phải đợi.
70. Là SOC Analyst, tôi muốn tải PDF để nộp và CSV để tính tiếp, để dùng đúng việc.
71. Là Administrator, tôi muốn số trong báo cáo đã tạo không đổi về sau, để hai người mở cùng một báo cáo thấy cùng số.
72. Là Administrator, tôi muốn báo cáo tháng 11 vẫn tính theo cây nhóm của tháng 11, để việc dời nhóm không làm sai số cũ.
73. Là quản lý đội SOC, tôi muốn thấy thời gian tới khi có người nhận và tới khi đóng cảnh báo, để biết đội phản ứng nhanh hay chậm.
74. Là người dùng Read-only, tôi muốn xem báo cáo trên màn hình, để theo dõi mà không cần quyền tải.
75. Là SOC Analyst, tôi muốn xoá báo cáo của mình, và Administrator xoá được của mọi người, để danh sách gọn.
76. Là Administrator, tôi muốn mỗi lần tạo, tải và xoá báo cáo có bản ghi kiểm toán, để biết số liệu đã đi đâu.

## Implementation Decisions

### Ranh giới

- Thêm hai container, viết bằng Go, mỗi container có database, role và danh tính mTLS riêng: **Update Service** và **Report Service**.
- **Update Service** kiểm chữ ký số và giữ gói. Nó không quyết định Máy nào nhận gói nào.
- **Agent Management** giữ mọi quyết định về Máy: phiên bản Agent đích, bản bộ nhận diện đang phát hành, nhóm thử, đồng hồ thử, việc tự ngừng, tiêu chí Máy không đạt và số liệu theo ngày. Chỉ nơi này biết nhóm và tình trạng của Máy.
- **Detection engine** giữ luật trong gói như mọi luật khác. Update Service giao nội dung đã kiểm sang; bản xem trước và việc áp dụng do Detection engine làm.
- **Report Service** chỉ gọi các service khác để đọc số, không đọc thẳng database hay kho sự kiện nào.
- **API Gateway** hỏi song song các service cho dashboard. Không có service dashboard (Q15, ADR 0020).
- Không service nào trong phase này gọi ra ngoài (Q2). Không có topic mới. Cảnh báo hệ thống đi qua outbox lên topic `alert` như hiện có.

### Gói và chữ ký số

- Ba loại gói: gói Agent, bộ nhận diện mã độc, gói luật. Mỗi gói có danh sách tệp kèm mã băm SHA-256, phiên bản, phiên bản server tối thiểu, giờ phát hành và một chữ ký số trên danh sách đó. Loại gói nằm trong phần được ký, để gói loại này không dùng được ở chỗ của loại kia.
- Mỗi loại một cặp khoá. Server đọc khoá công khai từ tệp trên máy chủ, mỗi loại nhận nhiều khoá. Loại nào không có khoá thì không nhập được gói loại đó, các loại khác vẫn chạy (Q3).
- Agent tự kiểm lại chữ ký số và mã băm bằng khoá công khai của nó, không tin kết quả kiểm của server.
- Trần: gói Agent 500 MB, bộ nhận diện 1 GB, gói luật 20 MB (Q33). Tệp đi qua API Gateway theo dòng chảy, không giữ trọn trong bộ nhớ và không ghi ra đĩa của Gateway.
- Gói chỉ xuất hiện trong kho sau khi đã nhận đủ và kiểm xong. Đứt giữa chừng thì không để lại gói dở.
- Agent tải bằng tuyến `GET /pkg/…` đang có, cùng điều kiện chứng chỉ và danh sách thu hồi. Gateway giới hạn số lượt tải cùng lúc trên cả tiến trình; quá thì trả 503 kèm `Retry-After` (Q19).

### Gửi xuống Agent

- Hai mục policy mới: phiên bản Agent đích và bộ nhận diện cần có. Agent khai trong `Hello` mục nào nó hỗ trợ (Q16, ADR 0019).
- Mục phiên bản Agent đích thuộc policy của nhóm: kế thừa, ghi đè, khoá, có phiên bản và lịch sử như lịch quét. Mục bộ nhận diện do server tự tính cho từng Agent, không thuộc policy của nhóm nào.
- Trạng thái của hai mục này tách khỏi trạng thái policy chung của Máy, và không kích hoạt cờ "chậm áp dụng" sau 5 phút (Q33).
- Hợp đồng Agent thêm trường tuỳ chọn về tình trạng lớp bảo vệ, tiến độ nâng cấp và lỗi nạp bộ nhận diện (Q9). Agent bản cũ không gửi thì server ghi chưa biết. Server mới phải nhận được Agent cũ, và Agent mới gặp server cũ thì vẫn chạy như trước.

### Nâng cấp Agent

- Trạng thái theo từng Máy: Đang chờ, Đang tải, Chờ khởi động lại, Đã lên, Lỗi; thêm "Cao hơn đích" và "Agent chưa hỗ trợ". **Đã lên** dựa trên phiên bản Agent thật sự khai khi mở phiên, không dựa trên việc đã nhận mục policy.
- Agent chờ ngẫu nhiên trong khoảng server đưa xuống, mặc định 30 phút, lab chỉnh được.
- Hạ phiên bản cần một dấu xác nhận nằm trong chính mục policy của nhóm, gắn với đúng phiên bản được xác nhận. Thiếu dấu đó thì Agent bỏ qua đích thấp hơn bản đang chạy (Q18, Q30).
- Lỗi thì Agent quay về bản cũ và nhớ phiên bản đã lỗi, không tự thử lại. Thử lại là thao tác của Administrator (Q20). Riêng khi chưa chắc do bản mới thì Máy được tự thử lại (Q36).
- Tự ngừng: tính theo phiên bản, trên mọi nhóm, trong cửa sổ 24 giờ, khi có từ 5 Máy lỗi **và** quá 20% số Máy đã có kết quả. Chạy tiếp thì bộ đếm tính lại từ đầu (Q20).
- Máy bắt đầu cài rồi không nối lại trong 30 phút được đếm là lỗi; không Máy nào khác nối mới vào được thì đợi tới 2 giờ (Q38). Một bản làm Máy không khởi động nổi thì không báo lỗi được, và đó là trường hợp cần ngừng nhất. Máy nối lại thì sửa theo kết quả thật.
- Sau khi khôi phục database, mọi việc nâng cấp bị khoá tới khi Administrator xác nhận (Q37).

### Bộ nhận diện

- Vòng đời một bản: trong kho → đang thử → đang phát hành → bản trước. Thêm hai trạng thái rẽ nhánh: bị giữ lại (chờ người quyết) và bị đánh dấu lỗi (đã quay lui, không tự phát hành).
- Thời gian thử tính từ lúc Máy đầu tiên của nhóm thử báo đã nạp, mặc định 4 giờ, chỉnh 1–72 giờ (Q21). Tính bằng đồng hồ của database, không bằng đồng hồ Máy.
- Bị giữ lại khi: 24 giờ sau phát hành chưa Máy nào nạp; có Máy báo nạp lỗi; nhóm thử có quá 10 tệp bị cách ly tính theo giờ nhận trong thời gian thử (Q21). Máy thử đã nạp rồi im lặng thì đợi thêm tối đa 24 giờ rồi cũng giữ lại (Q39).
- Nhóm thử gồm cả nhóm con. Phát hành bản mới khi bản khác đang thử thì bản mới thay chỗ và tính giờ lại (Q33).
- Quay lại bản trước đưa mọi Máy về bản đó, kể cả nhóm thử. Tệp bị cách ly nhầm không tự trả về (Q22).
- Phát hành ngay bỏ qua nhóm thử, bắt buộc có lý do (Q31).
- Agent so mã băm từng tệp với bản đang có và chỉ tải tệp khác. Bản mới chỉ thay bản cũ khi đã đủ tệp và kiểm xong.

### Gói luật

- Chỉ ngôn ngữ pipe (Q7). Mỗi luật trong gói có mã ổn định do bên phát hành đặt; tên gói cộng mã luật là danh tính của luật qua các phiên bản.
- Kiểm mọi luật như khi SOC lưu luật. Một luật sai thì từ chối cả gói và liệt kê từng lỗi, như cách đang làm với tệp CSV của IoC.
- Áp dụng trong một giao dịch, theo Q8 và Q23. Thứ tự cấp chỗ là thứ tự trong gói. Luật đang chạy lên phiên bản mới mà giữ nguyên loại thì không bị trần chặn, như quy tắc hiện có.
- Bản xem trước gắn với trạng thái luật lúc tính. Có người đổi luật trước khi bấm áp dụng thì phải xem lại.
- SOC Analyst đã Tạm dừng một luật trong gói thì lần nhập sau giữ Tạm dừng.

### Máy không đạt và số liệu theo ngày

- Sáu tiêu chí ở bảng Q24 của kế hoạch. Mỗi tiêu chí cho một trong ba kết quả: đạt, vi phạm, chưa biết. Máy là **không đạt** khi có tiêu chí vi phạm, **chưa biết** khi không vi phạm gì nhưng có tiêu chí chưa biết, còn lại là **đạt**.
- Tiêu chí không áp dụng thì tính là đạt: nhóm không đặt phiên bản đích, tổ chức chưa phát hành bộ nhận diện nào.
- Hạn của tiêu chí policy, bộ nhận diện và phiên bản Agent đếm từ lúc Máy bắt đầu đi sau, không đếm lại khi có bản mới, và chỉ tính tới lần cuối server thấy Máy (Q45).
- Server chặn cập nhật thì hạn của món bị chặn đứng lại, và Máy tạm không hiện Không đạt vì món đó; hết chặn thì đếm tiếp và hiện lại ngay (Q47). Chuyển nhóm không đếm lại món còn nợ (Q48).
- Một định nghĩa duy nhất, dùng cho dashboard, bộ lọc trang Máy, số liệu theo ngày và báo cáo.
- Chỉ đếm Máy còn Agent hiện hành, trong phạm vi nhóm của người xem.
- Số liệu theo ngày ghi lúc 03:00 giờ Việt Nam, cho từng nhóm, cả số riêng và số gồm nhóm con theo cây lúc đó (Q29). Service ngừng lúc 03:00 thì ghi bù khi chạy lại trong cùng ngày; hết ngày mà chưa ghi thì ngày đó để trống.

### Dashboard

| Khối | Nội dung | Theo khoảng thời gian |
| --- | --- | --- |
| Tình trạng bảo vệ | Số Máy đạt, không đạt, chưa biết; số vi phạm từng tiêu chí; xu hướng | Chỉ phần xu hướng |
| Cài đặt Agent | Đang kết nối, mất kết nối; phân bố phiên bản; tiến độ nâng cấp và bộ nhận diện | Không |
| Đối tượng nguy hại | 10 đối tượng ở nhiều Máy nhất, bỏ cảnh báo sai (Q25) | Có |
| Tình hình xử lý | Số cảnh báo theo mức độ và trạng thái, số còn tiếp diễn, cảnh báo Mới chờ lâu nhất | Có |

- Khoảng 24 giờ, 7 ngày, 30 ngày; tự làm mới mỗi phút (Q33). Mỗi khối ghi giờ của số liệu, có hạn chờ riêng và tự báo lỗi.
- Mỗi con số dẫn tới danh sách với đúng bộ lọc. Trang Máy và trang Cảnh báo phải lọc được theo mọi thứ dashboard đếm.

### Báo cáo

- Năm mẫu ở Q26. Mẫu tình trạng bảo vệ và mẫu phát hiện chọn khoảng tối đa 365 ngày; ba mẫu còn lại là số liệu lúc tạo.
- Tạo chạy nền, có trạng thái chờ, đang tạo, xong, lỗi. Tối đa hai báo cáo tạo cùng lúc, phần còn lại xếp hàng.
- Report Service lưu số liệu đã gom, không chỉ lưu tệp. Màn hình, PDF và CSV cùng dựng từ một bản số liệu, nên không lệch nhau.
- Báo cáo ghi rõ nhóm, khoảng thời gian, giờ tạo, người tạo và tiêu chí đang áp dụng lúc đó.
- Báo cáo mang phạm vi nhóm của nó. Người xem phải có phạm vi chứa nhóm đó; kiểm ở mọi lần mở và tải.
- Thời gian xử lý theo Q32, tính từ lịch sử trạng thái của cảnh báo.
- CSV vô hiệu hoá ô bắt đầu bằng ký tự công thức, như tệp xuất đang có. PDF hiện đúng tiếng Việt và không tải gì từ mạng.

### Cảnh báo hệ thống

| Tình huống | Mức |
| --- | --- |
| Lớp bảo vệ của một Máy tắt hoặc lỗi quá 15 phút (Q28) | Cao |
| Quá 20 Máy tắt bảo vệ trong một giờ: một cảnh báo chung thay cho từng Máy; cảnh báo riêng đã gửi thì giữ (Q28, Q41) | Cao |
| Server tự ngừng một phiên bản Agent (Q20) | Cao |
| Bản bộ nhận diện bị giữ lại (Q21) | Trung bình |
| Quá 7 ngày không nhập bộ nhận diện mới, tính từ lần nhập đầu tiên (Q28, Q33) | Trung bình |

15 phút được cộng dồn, và chỉ tính lại từ đầu khi lớp bảo vệ bật liền đủ 5 phút (Q42). Máy mất kết nối sau khi đã báo đang tắt được khoảng 1 phút vẫn bị cảnh báo (Q40).

Mức của "bản bị giữ lại" là đề xuất của người viết. Các cảnh báo này tự đi tới SIEM và email theo quy tắc của Phase 5.

### Quyền

| Việc | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| Xem gói, bản đang phát hành, tiến độ, dashboard, tiêu chí | Có | Có | Có |
| Nhập, xoá gói; phát hành, tạm dừng, quay lại; nhóm thử; áp dụng gói luật; phiên bản đích; tiêu chí | Có | Không | Không |
| Đổi chế độ, nhân bản luật trong gói | Có | Có | Không |
| Xem báo cáo trên màn hình | Có | Có | Có |
| Tạo và tải báo cáo, xoá báo cáo của mình | Có, xoá được của mọi người | Có | Không |

Tên hành động đề xuất ở 06.23 mục 1.2. Mọi thao tác ghi có kiểm toán trong cùng giao dịch.

## Testing Decisions

**Thế nào là test tốt.** Test quan sát hành vi qua interface công khai: phiên bản Agent giả lập đang chạy, tệp nó đã tải, phản hồi API, nội dung Web Console, tệp PDF và CSV tải về, cảnh báo trên topic. Không đọc bảng nội bộ khi interface cho thấy được. Đồng hồ được tiêm vào, không `sleep` dài. PostgreSQL và Redpanda là bản thật theo phiên bản ghim.

**Seam kiểm thử** (seam là chỗ test chạm vào hệ thống). Dùng lại hai seam của các phase trước, không thêm seam mới. Đề xuất của người viết, chưa chốt.

1. **Biên lab: gói do công cụ ký tạo ra, Agent giả lập và Web Console vào; trạng thái Agent, Console, tệp báo cáo và topic `alert` ra.** Seam chính, mọi ca nghiệm thu đi qua đây. Agent giả lập phải làm thật các bước tải tiếp, kiểm chữ ký số, hai ngăn cài, khởi động lỗi và so tệp của bộ nhận diện. Tiền lệ: các bài `lab-smoke`, `lab-console`, `lab-ioc` và ca policy của Phase 4.
2. **Biên từng service: gRPC và bản tin trên bus vào, gRPC và outbox ra**, với PostgreSQL và Redpanda thật. Dùng khi cần điều khiển giờ (thời gian thử, cửa sổ 24 giờ, 03:00), dựng 10.000 Máy, hay giết service đúng một bước. Tiền lệ: test tích hợp của Agent Management, Detection engine và Integration Service.

Unit test cho quy tắc thuần: đọc và kiểm gói (có fuzz, vì tệp đến từ ngoài), tính kết quả sáu tiêu chí, so hai phiên bản gói luật, trung vị và mức 95%.

**Ca bắt buộc**

| Phần | Ca | Dấu hiệu đạt |
| --- | --- | --- |
| Gói | Sửa một byte ở từng phần của gói; ký bằng khoá lạ, khoá của loại gói khác, khoá đã gỡ | Từ chối, nêu đúng lý do, có kiểm toán, kho không đổi |
| Gói | Tráo tệp ngay trong kho sau khi nhập | Agent từ chối và báo lỗi, bản đang chạy còn nguyên |
| Gói | Đứt giữa lúc tải lên; đĩa đầy; giết Update Service | Không có gói dở, nhập lại được |
| Gói | Xoá phiên bản đang là đích, cùng lúc với việc đặt nó làm đích | Đúng một việc thành công |
| Agent | KT-05 từ 1.0 lên 1.1 | Đủ các trạng thái, danh tính và hàng đợi gửi giữ nguyên, không mất sự kiện |
| Agent | 100 Agent cùng tải gói 100 MB | Xong trong 10 phút; `Ack` p95 không chậm hơn bài tải đều quá 20% |
| Agent | Giết Gateway giữa lúc tải | Tải tiếp phần còn lại, mã băm đúng |
| Agent | Bản mới không khởi động được; bản mới làm Máy im lặng luôn | Quay về bản cũ và báo lỗi; tính là lỗi sau 30 phút, hoặc 2 giờ khi không Máy nào khác nối được (Q38) |
| Agent | 20 Máy, 5 Máy lỗi | Ngừng trong 1 phút, Máy chưa nâng không nhận, có cảnh báo; chạy tiếp được |
| Agent | Chuyển Máy đang chạy 1.1 về nhóm có đích 1.0; khôi phục database về lúc đích còn là 1.0 | Không hạ, hiện "Cao hơn đích", vẫn đạt |
| Agent | Xác nhận hạ một nhóm về 1.0 | Nhóm đó về 1.0, nhóm khác không đổi |
| Bộ nhận diện | Bản 300 MB, đổi 2 trong 100 tệp, 100 Agent | Chỉ tải 2 tệp, xong trong 10 phút |
| Bộ nhận diện | Cả nhóm thử tắt máy 24 giờ; một Máy nạp lỗi; 11 tệp bị cách ly | Giữ lại, có cảnh báo, không Máy nào ngoài nhóm thử nhận |
| Bộ nhận diện | Tạm dừng khi một nửa số Máy đã nhận; quay lại bản trước; phát hành ngay | Đúng tập Máy ở mỗi bản; lý do có trong kiểm toán |
| Lớp bảo vệ | Tắt 14 phút, 16 phút; 21 Máy tắt trong một giờ | Không cảnh báo; một cảnh báo; một cảnh báo chung |
| Gói luật | Gói 200 luật khi còn 50 chỗ | 50 luật Chạy thử, 150 luật Nháp, đúng như bản xem trước, trong 1 phút |
| Gói luật | Nhập phiên bản mới có thêm, đổi, bỏ luật, trong lúc sự kiện vẫn về | Chế độ giữ nguyên, không có khoảng trống phát hiện mới |
| Dashboard | 10.000 Máy, 1 triệu cảnh báo | p95 trong 2 giây |
| Dashboard | Dừng lần lượt Agent Management, Alert Management | Chỉ khối của service đó báo lỗi |
| Dashboard | Bấm vào từng con số | Số dòng của danh sách bằng con số |
| Số liệu | Dời nhóm rồi xem lại tháng trước; service ngừng lúc 03:00 | Số cũ không đổi; ghi bù trong ngày, quá ngày thì để trống |
| Báo cáo | 10.000 Máy | Trong 60 giây; số trên màn hình, PDF và CSV bằng nhau |
| Báo cáo | Giết Report Service ở từng bước | Không có báo cáo dở; chạy lại hoặc báo lỗi |
| Báo cáo | Read-only gọi thẳng tuyến tạo và tải; người ngoài phạm vi mở bằng ID | Bị từ chối, có kiểm toán |
| Báo cáo | Tên Máy và tên luật có tiếng Việt, dấu `=` ở đầu, ký tự điều khiển | PDF hiện đúng, CSV không chạy công thức |
| Chung | SOC Analyst và Read-only gọi thẳng API ngoài quyền | Bị từ chối, có kiểm toán |
| Chung | Nâng cấp lab cuối Phase 5 có dữ liệu, với Agent bản cũ đang nối | Mọi thứ cũ vẫn chạy; Agent cũ hiện "Agent chưa hỗ trợ" và "Chưa biết" |
| Chung | Khôi phục database của từng service mới | Kho gói và database khớp lại, không Máy nào tự hạ phiên bản |

**Phân bổ.** `make check-fast` chạy unit test. `make test` chạy seam 2. `lab-smoke` có một ca đầu cuối cho mỗi loại gói và một báo cáo; `lab-console` có các trang mới; `lab-upgrade` có nâng cấp từ cuối Phase 5. Ca 100 Agent chạy cùng `lab-load`, ngoài `make check`.

## Out of Scope

- Tải gói tự động từ Internet; mirror giữa nhiều server (Q2).
- Bộ cài Windows, bộ máy quét và bộ nhận diện thật (Q1, Q4); chuyển sang việc 7.4.
- Nâng cấp theo phần trăm số Máy; khung giờ bảo trì theo nhóm (Q5, Q19).
- Luật SQL và hộp cát (Q7); sửa trực tiếp luật trong gói.
- Dashboard riêng theo vai trò hoặc tự sắp xếp (Q10); đổi trang mở đầu.
- Báo cáo theo lịch, gửi báo cáo qua email (Q12); mẫu tự thiết kế; Excel (Q26).
- Tự khôi phục hàng loạt tệp bị cách ly nhầm (Q22).
- Nâng cấp chính EDR Server; giảm độ trễ `Ack` p95 (kế hoạch việc mở 29). Cả hai ở Phase 7.

## Further Notes

- **Đã có trên `main`:** tuyến `GET /pkg/…` có tải tiếp và kiểm thu hồi; khung policy có kế thừa, khoá, lịch sử, báo cáo áp dụng, và mục tính riêng cho từng Agent (ngoại lệ tệp); cột nguồn `vendor` của luật; đếm cảnh báo theo mức độ và trạng thái; bảng đối tượng của cảnh báo có index; việc xuất tệp chạy nền của Event Search để tham khảo; trường `content_version` trong `Hello` mà server chưa đọc.
- **LLD cần viết:** 06.20 (Update Service, dạng gói, bộ nhận diện), 06.21 (nâng cấp Agent), phần gói luật nối vào 06.16, dashboard cùng tiêu chí và số liệu theo ngày, báo cáo.
- **Thứ tự làm trong một đợt**, theo phụ thuộc:
  1. Dạng gói, công cụ ký, khung Update Service, trang Gói cập nhật.
  2. Nâng cấp Agent.
  3. Bộ nhận diện và tình trạng lớp bảo vệ, sau 1; dùng chung đường gửi xuống với 2.
  4. Gói luật, chỉ cần 1. Làm song song với 2 và 3 được.
  5. Tiêu chí, số liệu theo ngày và dashboard, sau 2 và 3.
  6. Report Service và năm mẫu, sau 5.
  7. Nghiệm thu, hướng dẫn đọc phase.
- **Để LLD chốt:**
  - (a) Agent Management cần biết phiên bản có trong kho khi đặt đích, còn Update Service cần biết phiên bản có đang được nhắm khi xoá. Hai lời gọi ngược chiều phải không tạo vòng và không để lọt trường hợp tranh chấp.
  - (b) Kho tệp dùng chung giữa Update Service (ghi) và Gateway (chỉ đọc): ổ đĩa chung hay lời gọi nội bộ, cách đưa tệp vào nguyên vẹn, và chừa đường cho nhiều máy chủ.
  - (c) `FetchPolicy` xoá bản đã áp dụng trước khi gửi. Với hai mục cập nhật, trạng thái phải dựa trên phiên bản thật để không mất tiến độ khi gửi lại.
  - (d) Khôi phục database về lúc bản phát hành còn cũ hơn: bộ nhận diện trên Máy có lùi theo không. Đề xuất: không, trừ khi có dấu "quay lại bản trước".
  - (e) Tải tệp 1 GB qua API Gateway: hạn phiên, hạn chờ của HTTP, kiểm chỗ trống trên đĩa trước khi nhận.
  - (f) Lớp bảo vệ bị kẻ tấn công tắt có thể sinh cả cảnh báo can thiệp đang có lẫn cảnh báo mới. Quyết có gộp không.
  - (g) Đọc trọn danh sách 10.000 Máy cho một báo cáo trong cùng một ảnh chụp database, qua nhiều trang gRPC.
  - (h) Thư viện dựng PDF bằng Go: giấy phép, phông tiếng Việt nhúng sẵn, bộ nhớ với danh sách dài.
  - (i) Con số giới hạn lượt tải cùng lúc của Gateway, lấy từ phép đo chứ không đoán.
  - (j) Nhiều bản Agent Management chạy cùng lúc: đồng hồ thử, việc tự ngừng và lần ghi 03:00 chỉ được chạy một lần.
- **Merge** (Q34): ticket gộp vào nhánh `phase6/dot-1`, CI chạy trên PR nháp, người dùng xem một PR ở cuối phase rồi mới vào `main`. PR này sẽ lớn hơn hẳn PR của từng đợt trước, nên mỗi ticket phải tự đứng được và mô tả PR phải chỉ thứ tự đọc.
- Khi hoàn thành phase, viết hướng dẫn đọc theo phase guide và thêm liên kết vào README.
