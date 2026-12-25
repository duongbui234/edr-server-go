# Spec Phase 3 — Phát hiện, cảnh báo và điều tra

Status: ready-for-agent

**Phạm vi đã thống nhất ngày 23/12/2026** theo Q1–Q22 trong [kế hoạch triển khai, Phase 3](../../docs/04-ke-hoach-trien-khai-backend-va-console.md). Số Q bên dưới là câu hỏi của Phase 3, không trùng nghĩa với Q cùng số của Phase 1 và Phase 2. Dùng [thuật ngữ EDR Server](../../GLOSSARY.md).

**Thiết kế nguồn.** [04.3](../../docs/03-kien-truc-backend.md) v1.1 mục 9.8–9.12; [06.16](../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) cho luật, lượt quét và khoảng trống; [06.19](../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) cho cảnh báo; [06.23](../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) cho quyền và kiểm toán; [06.4](../../docs/06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) mục 5 cho hợp đồng đọc; [ADR 0005](../../docs/adr/0005-outbox-cho-canh-bao-quan-tri-va-dang-ky.md), [0013](../../docs/adr/0013-luat-phat-hien-quet-kho-khong-dung-view.md), [0014](../../docs/adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md). Khi spec và thiết kế lệch nhau, thiết kế đúng.

**Sẵn sàng tới đâu.** Đợt 1–3 đủ thiết kế để chia ticket. Đợt 4 (kiểm toán) đã qua vòng hỏi ngày 24/12/2026 và có thiết kế đã duyệt ở [06.23 mục 8](../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md#8-kiểm-toán-gom-phase-3-đợt-4); ticket 21–28 đã chia (người dùng duyệt, 24/12/2026). Đợt 5–6 (tra cứu nâng cao, IoC) đã qua vòng hỏi ngày 24/12/2026 (Q27–Q37); thiết kế ở [LLD 9.9](../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) và [06.17](../../docs/06-thiet-ke-chi-tiet/17-ioc.md) đã duyệt (người dùng, 24/12/2026); ticket 29–37 (Đợt 5) và 38–44 (Đợt 6) đã chia (người dùng duyệt, 24/12/2026).

## Problem Statement

Sau Phase 2, sự kiện của mọi Máy nằm trong kho và tra được, nhưng không ai được báo khi có chuyện xấu. Kẻ tấn công chạy `certutil -urlcache` để tải mã độc trên KT-05 thì SOC Analyst chỉ biết nếu tình cờ mở đúng Máy, đúng khoảng giờ. EDR Agent có phát hiện tại máy, server cũng chỉ lưu lại như một sự kiện thường.

Cảnh báo tài khoản bị khoá, Agent bị thay hay bị nhân bản đã lên topic `alert` từ Phase 1, nhưng chưa có trang nào hiện chúng. SOC không có chỗ ghi "tôi đang xử lý việc này" hay "đây là báo nhầm", nên hai người có thể cùng làm một việc, hoặc không ai làm.

Khi cần hỏi "người này đã làm gì hôm qua", Administrator phải đọc bảng kiểm toán trong database của từng service. Khi nhận được danh sách mã băm của một chiến dịch mới, không có cách nào biết mã đó đã từng chạy trên Máy nào.

## Solution

Detection engine quét kho mỗi giây bằng các **luật phát hiện**. Kết quả khớp được gộp thành **cảnh báo** và gửi lên topic `alert`; Alert Management lưu lại cùng cảnh báo của Agent và cảnh báo quản trị. SOC Analyst mở trang **Cảnh báo**, thấy việc mới trong vài giây, nhận xử lý, mở sự kiện gốc, rồi đóng lại hoặc đánh dấu báo nhầm kèm lý do.

SOC tự viết luật trên trang **Luật**, thử trên dữ liệu của 1–7 ngày qua, rồi bật. Phần nào chưa quét được luôn hiện ra. Administrator tra mọi thao tác ở trang **Kiểm toán**. Trang **Sự kiện** có ngôn ngữ tìm kiếm, truy vấn đã lưu, xuất tệp và cây tiến trình. SOC nhập danh sách IoC từ tệp và được báo cho cả sự kiện đã lưu tới 7 ngày trước.

Phase 3 giao theo sáu đợt, mỗi đợt dùng được ngay:

| Đợt | Người dùng làm được gì |
| --- | --- |
| 1 | Thấy cảnh báo của luật `certutil` tạo sẵn và đổi trạng thái |
| 2 | Viết, thử, bật, tạm dừng luật; dùng luật đếm |
| 3 | Thấy phát hiện của Agent; mở sự kiện gốc; xuất STIX và CEF |
| 4 | Tra và xuất kiểm toán của mọi service |
| 5 | Tìm sự kiện bằng ngôn ngữ pipe, lưu truy vấn, xuất tệp, xem cây tiến trình |
| 6 | Nhập IoC từ tệp, đối chiếu với sự kiện mới và cũ |

## User Stories

### Đợt 1 · Từ sự kiện tới cảnh báo

1. Là SOC Analyst, tôi muốn được báo khi một Máy chạy `certutil -urlcache`, để biết ngay có người đang tải tệp lạ về.
2. Là SOC Analyst, tôi muốn cảnh báo xuất hiện trong vài giây sau khi sự kiện vào kho, để kịp phản ứng khi cuộc tấn công còn diễn ra.
3. Là SOC Analyst, tôi muốn nhiều lần khớp của cùng một luật trên cùng một Máy trong ngày gộp thành một cảnh báo có số lần, để danh sách không bị ngập.
4. Là SOC Analyst, tôi muốn ngày gộp bắt đầu lúc 03:00 giờ Việt Nam, để một cuộc tấn công trong giờ làm không bị tách thành hai cảnh báo.
5. Là SOC Analyst, tôi muốn sự kiện Agent gửi lại không làm tăng số lần, để con số phản ánh đúng việc đã xảy ra.
6. Là SOC Analyst, tôi muốn sự kiện đến muộn vì Máy mất mạng vẫn sinh cảnh báo, để kẻ tấn công không né được bằng cách ngắt mạng.
7. Là người vận hành, tôi muốn Detection engine dừng rồi chạy lại thì quét tiếp từ chỗ dở, để không mất cảnh báo trong lúc bảo trì.
8. Là người vận hành, tôi muốn kho sự kiện hoặc Redpanda dừng thì Detection engine chờ và làm tiếp, để không phải can thiệp bằng tay.
9. Là người vận hành, tôi muốn một luật lỗi không làm chậm hay chặn việc ghi sự kiện, để phát hiện không gây mất dữ liệu.
10. Là người vận hành, tôi muốn sự kiện đang bị chặn sau khôi phục không sinh cảnh báo cho tới khi được gỡ, để không báo dựa trên dữ liệu chưa xác minh.

### Đợt 1 · Xử lý cảnh báo

11. Là SOC Analyst, tôi muốn mở trang Cảnh báo và thấy cảnh báo mới nhất trước, để bắt đầu ca làm việc từ đó.
12. Là SOC Analyst, tôi muốn lọc cảnh báo theo thời gian, mức độ, trạng thái, nguồn, Máy và nhóm, để chỉ xem phần việc của mình.
13. Là SOC Analyst, tôi muốn tìm cảnh báo theo tên luật, tên Máy, mã băm và IP, để trả lời nhanh một câu hỏi cụ thể.
14. Là SOC Analyst, tôi muốn chuyển cảnh báo sang Đang xử lý, để đồng nghiệp biết đã có người nhận.
15. Là SOC Analyst, tôi muốn đổi trạng thái tối đa 100 cảnh báo cùng lúc, được cả hoặc không cái nào, để dọn nhanh một đợt báo nhầm mà không sót.
16. Là SOC Analyst, tôi muốn hệ thống bắt tôi ghi lý do khi chọn Cảnh báo sai, để người viết luật biết cần sửa gì.
17. Là SOC Analyst, tôi muốn được để trống lý do khi chọn Đã xử lý, để không phải gõ chữ cho có.
18. Là SOC Analyst, tôi muốn được báo khi người khác vừa đổi cảnh báo tôi đang sửa, để không ghi đè quyết định của họ.
19. Là SOC Analyst, tôi muốn xem ai đã đổi trạng thái, lúc nào và vì sao, để hiểu lịch sử xử lý.
20. Là SOC Analyst, tôi muốn cảnh báo đã đóng không tự mở lại khi có thêm lần khớp, để danh sách việc không xáo trộn.
21. Là SOC Analyst, tôi muốn cảnh báo đã đóng hiện "còn N lần sau khi đóng", để biết việc tưởng đã xong vẫn đang tiếp diễn.
22. Là SOC Analyst, tôi muốn số cảnh báo như vậy luôn ở đầu trang dù đang lọc gì, để không bỏ sót.
23. Là SOC Analyst, tôi muốn cảnh báo tài khoản quản trị bị khoá, Agent bị nhân bản, bị thay và mới đăng ký nằm cùng trang, để có một chỗ duy nhất để theo dõi.
24. Là người dùng Read-only, tôi muốn xem cảnh báo mà không đổi được trạng thái, để theo dõi tình hình đúng quyền của mình.
25. Là SOC Analyst chỉ có một nhóm, tôi muốn chỉ thấy cảnh báo chạm tới Máy của nhóm mình, để phân quyền theo nhóm vẫn đúng ở trang mới.
26. Là người vận hành, tôi muốn khôi phục database cảnh báo từ bản sao mà cảnh báo tạo sau đó tự quay lại từ topic, để sự cố không làm mất việc của SOC.

### Đợt 2 · Viết và bật luật

27. Là SOC Analyst, tôi muốn xem mọi luật kèm chế độ, lần chạy cuối, số lần khớp và lỗi, để biết hệ thống đang canh những gì.
28. Là SOC Analyst, tôi muốn viết luật lọc bằng ngôn ngữ pipe, để phát hiện một hành vi chỉ cần một sự kiện là đủ.
29. Là SOC Analyst, tôi muốn viết luật đếm như "một IP đăng nhập sai quá 10 lần trong 10 phút", để phát hiện việc dò mật khẩu.
30. Là SOC Analyst, tôi muốn luật đếm gộp cảnh báo theo thứ được đếm, để một IP dò nhiều Máy chỉ thành một cảnh báo.
31. Là SOC Analyst, tôi muốn được chỉ đúng chỗ sai khi viết truy vấn, để sửa nhanh.
32. Là SOC Analyst, tôi muốn chạy thử luật trên 1–7 ngày dữ liệu cũ, để biết nó sẽ báo bao nhiêu lần trước khi làm phiền cả đội.
33. Là SOC Analyst, tôi muốn đặt luật ở Chạy thử trên dữ liệu mới mà không tạo cảnh báo, để theo dõi độ ồn vài ngày.
34. Là SOC Analyst, tôi muốn được hỏi lại khi bật luật chưa từng chạy thử, để tránh bật nhầm mà vẫn bật ngay được lúc khẩn cấp.
35. Là SOC Analyst, tôi muốn luật vừa bật chỉ xét sự kiện từ lúc đó, để không nhận hàng loạt cảnh báo về chuyện cũ.
36. Là SOC Analyst, tôi muốn sửa luật thành phiên bản mới và cảnh báo ghi phiên bản đã khớp, để giải thích được vì sao có cảnh báo.
37. Là SOC Analyst, tôi muốn được báo khi người khác vừa sửa cùng luật, để không ghi đè nhau.
38. Là SOC Analyst, tôi muốn chỉnh cửa sổ gộp từ 1 giờ tới 7 ngày cho từng luật, để hợp với từng kiểu tấn công.
39. Là SOC Analyst, tôi muốn chỉnh thời gian chờ giữa hai lần báo từ 0 tới 24 giờ, để luật ồn không báo dồn dập.
40. Là SOC Analyst, tôi muốn nhân bản luật đi kèm server để sửa, để giữ nguyên bản gốc.
41. Là Administrator, tôi muốn mọi thay đổi luật có trong kiểm toán, để biết ai đã tắt một luật quan trọng.
42. Là người dùng Read-only, tôi muốn xem luật mà không sửa được, để hiểu hệ thống đang phát hiện gì.

### Đợt 2 · Khoảng trống, quá tải và lỗi

43. Là SOC Analyst, tôi muốn thấy đoạn giờ nào một luật chưa quét và vì sao, để không tin nhầm rằng "không có cảnh báo" là "không có gì".
44. Là SOC Analyst, tôi muốn khi chạy lại luật đang tạm dừng thì được hỏi có quét bù không, để tự quyết có cần xem phần đã bỏ qua.
45. Là SOC Analyst, tôi muốn câu hỏi chưa trả lời vẫn hiện "còn 3 giờ chưa quét", để không quên.
46. Là SOC Analyst, tôi muốn bỏ qua một khoảng trống kèm lý do, để danh sách chỉ còn việc cần làm.
47. Là SOC Analyst, tôi muốn được báo khi một luật lỗi 10 lần liên tiếp, để sửa luật thay vì tưởng nó còn chạy.
48. Là SOC Analyst, tôi muốn luật sửa xong thì tự quét lại phần đã lỗi, để không mất cảnh báo của đoạn đó.
49. Là SOC Analyst, tôi muốn được báo ngay "từ N lần trở lên" khi bị tấn công dồn dập, để không phải chờ đếm xong mới biết.
50. Là SOC Analyst, tôi muốn một cảnh báo dừng ở 1.000 kết quả nhưng vẫn cập nhật giờ cuối và Máy mới, để biết cuộc tấn công còn tiếp diễn.
51. Là SOC Analyst, tôi muốn được báo khi một luật chạm 50.000 kết quả trong ngày mà Máy mới vẫn có cảnh báo, để kẻ tấn công không gây ồn ở một Máy để che Máy khác.
52. Là người vận hành, tôi muốn luật chạm 100.000 kết quả thì ngừng tới hết ngày và ghi lại phần còn lại, để một luật viết sai không làm đầy database.

### Đợt 3 · Phát hiện của Agent, điều tra và xuất

53. Là SOC Analyst, tôi muốn mọi phát hiện của Agent thành cảnh báo, để không phải theo dõi hai nơi.
54. Là SOC Analyst, tôi muốn thấy Agent đã chặn, cách ly hay chỉ ghi nhận, để biết còn phải làm gì.
55. Là SOC Analyst, tôi muốn 1.000 tệp cùng loại trên một Máy thành một cảnh báo, để thấy đây là một vụ chứ không phải 1.000 vụ.
56. Là SOC Analyst, tôi muốn việc can thiệp vào Agent là cảnh báo mức Cao, vì kẻ tấn công thường tắt bảo vệ trước.
57. Là SOC Analyst, tôi muốn mở sự kiện gốc từ cảnh báo, để tự kiểm chứng.
58. Là SOC Analyst, tôi muốn phân biệt "sự kiện đã quá hạn lưu", "không có" và "đọc lỗi", để không kết luận sai.
59. Là SOC Analyst, tôi muốn thấy Máy, nhóm, IP của Máy, luật, phiên bản và mã MITRE trong chi tiết, để hiểu bối cảnh mà không mở nhiều trang.
60. Là SOC Analyst, tôi muốn xuất tối đa 100 cảnh báo ra STIX 2.1 hoặc CEF, để chia sẻ với đội khác hoặc nạp vào hệ thống khác.
61. Là SOC Analyst, tôi muốn xuất hai lần cho cùng định danh, để nơi nhận không tạo bản trùng.
62. Là Administrator, tôi muốn việc xuất cảnh báo có trong kiểm toán, để biết dữ liệu nào đã rời hệ thống.
63. Là người vận hành, tôi muốn 200 sự kiện mỗi giây cùng 60 luật vẫn giữ ngưỡng nhận và tra cứu của Phase 2, để phát hiện không làm chậm phần đã có.

### Đợt 4 · Kiểm toán

64. Là Administrator, tôi muốn tìm mọi thao tác của một người ở mọi service trên một trang, để điều tra nội bộ.
65. Là Administrator, tôi muốn lọc theo người, hành động, đối tượng, thời gian và kết quả, để thu hẹp nhanh.
66. Là Administrator, tôi muốn thấy cả thao tác bị từ chối kèm lý do, để phát hiện người thử vượt quyền.
67. Là Administrator, tôi muốn xuất kết quả ra tệp và việc xuất cũng được ghi lại, để nộp cho đợt kiểm tra.
68. Là Administrator, tôi muốn biết trang đang có dữ liệu tới lúc nào, để không hiểu "chưa tới" là "không có".
69. Là người vận hành, tôi muốn thao tác vẫn thành công khi topic dừng và bản ghi tới sau, để kiểm toán không làm dừng công việc.
70. Là SOC Analyst, tôi muốn bị từ chối rõ ràng khi mở trang Kiểm toán, để biết đây là giới hạn quyền chứ không phải lỗi.

### Đợt 5 · Tra cứu nâng cao

71. Là SOC Analyst, tôi muốn tìm sự kiện bằng cùng ngôn ngữ với luật, để một truy vấn tốt trở thành luật mà không phải viết lại.
72. Là SOC Analyst, tôi muốn lưu truy vấn hay dùng, để không gõ lại mỗi ngày.
73. Là SOC Analyst, tôi muốn xuất kết quả ra CSV hoặc JSON, để phân tích ngoài hệ thống.
74. Là SOC Analyst, tôi muốn xem cây tiến trình quanh một sự kiện, để biết ai đã sinh ra tiến trình lạ và nó sinh ra gì tiếp.
75. Là người vận hành, tôi muốn truy vấn nặng bị giới hạn, để một người không làm chậm cả hệ thống.

### Đợt 6 · IoC

76. Là SOC Analyst, tôi muốn nhập danh sách mã băm và IP từ tệp, để dùng ngay thông tin vừa nhận.
77. Là SOC Analyst, tôi muốn biết dòng nào trong tệp sai và vì sao, để sửa rồi nhập lại.
78. Là SOC Analyst, tôi muốn danh sách nhập dở không có hiệu lực, để không đối chiếu với nửa danh sách.
79. Là SOC Analyst, tôi muốn được báo khi sự kiện mới khớp một IoC, để phản ứng trong vài giây.
80. Là SOC Analyst, tôi muốn IoC mới được so với 7 ngày sự kiện đã lưu và tạo cảnh báo thật, vì chỉ dấu thường được công bố sau khi cuộc tấn công đã xảy ra.
81. Là SOC Analyst, tôi muốn thu hồi một IoC hoặc loại trừ giá trị của chính tổ chức, để hết báo nhầm.
82. Là SOC Analyst, tôi muốn IoC hết hạn tự thôi đối chiếu, để danh sách không già đi.

## Implementation Decisions

### Ranh giới và hợp đồng

- **Detection engine** sở hữu luật, mốc quét, sổ khớp và khoảng trống trong PostgreSQL riêng, và chỉ đọc kho sự kiện. **Alert Management** sở hữu cảnh báo và trạng thái. Hai bên chỉ nói chuyện qua topic `alert`.
- **Bản tin `alert`** theo khuôn OCSF 2004 chung cho cả ba nguồn: Detection engine, Agent Management, Identity & Access. Mỗi bản tin có một ID ổn định; mọi bản tin đi qua outbox.
- **Đường đọc kho** dùng chung một thư viện với Event Search, nên mọi lượt quét áp cùng hợp đồng đọc: loại phần bị chặn, loại dòng hết hạn, chọn lần ghi đầu trên mọi nhóm.
- **Bộ phân tích pipe** cũng dùng chung: Đợt 1 làm phần điều kiện cho luật lọc, Đợt 2 thêm phần đếm, Đợt 5 mở rộng cho tra cứu.
- **Hợp đồng gRPC mới** của Detection engine và Alert Management theo 06.16 mục 10 và 06.19 mục 9. API Gateway kiểm phiên, quyền và nhóm trước khi gọi.

### Quét và gộp

- Luật quét kho theo giờ ghi kho, mỗi giây với luật lọc (Q2, ADR 0013). Không có gì của luật nằm trong đường ghi sự kiện.
- Mốc chỉ dời tới giờ mà kho bảo đảm không còn lần ghi chậm nào phía trước. Kết quả khớp và mốc ghi cùng một giao dịch.
- Mỗi luật, thực thể và cửa sổ gộp cho một cảnh báo. Mặc định thực thể là bản cài và cửa sổ là một **ngày phát hiện** từ 03:00 giờ Việt Nam; luật đếm dùng thứ được đếm (Q4). Cooldown mặc định 5 phút (Q7).
- Ba trần theo Q12. "Ngày" của trần dùng cùng giờ bắt đầu với cửa sổ gộp. Mã trên nhánh `phase3/detection-engine` còn tính ngày UTC và phải đổi (Q21).
- Luật lỗi 10 lần thì ghi khoảng trống và đi tiếp. Kho hoặc database dừng là lỗi hạ tầng: giữ mốc và chờ, không ghi khoảng trống (Q5).
- Lát quá nặng thì đọc gọn: có cảnh báo ngay, đánh dấu "từ N lần trở lên", ghi đoạn đó thành khoảng trống (Q15).

### Vòng đời luật

- Bốn chế độ: Nháp, Chạy thử, Bật cảnh báo, Tạm dừng. Mỗi lần sửa tạo phiên bản mới; bản cũ giữ lại.
- Bật luật chưa từng chạy thử cần cờ xác nhận trong yêu cầu; server từ chối khi thiếu (Q9). Server giữ giờ chạy thử đầu tiên của luật. Tên cờ, tên cột và mã lỗi theo 06.16 mục 3.2, 5 và 10, **đã chốt** (người dùng, 23/12/2026, khi duyệt PR #5).
- Luật mới bật bắt đầu từ mốc hiện tại (Q10). Luật chạy lại sau tạm dừng để lại một khoảng trống chờ người quyết (Q14).
- Luật đi kèm server và luật từ gói chỉ đổi được chế độ. Nguồn "gói có ký" có chỗ trong lược đồ nhưng chưa dùng tới Phase 6 (Q6).

### Xử lý cảnh báo

- Bốn trạng thái: Mới, Đang xử lý, Đã xử lý, Cảnh báo sai. Mỗi cảnh báo có số thứ tự trạng thái; yêu cầu mang số cũ bị từ chối cả lô.
- Chuyển sang Cảnh báo sai phải có lý do khác khoảng trắng, kiểm ở server và ở ràng buộc của bảng (Q16). Lịch sử, trạng thái và kiểm toán ghi cùng giao dịch.
- Lần khớp mới chỉ tăng số đếm của cảnh báo đã đóng (Q8).
- Cảnh báo chạm nhiều nhóm thì người của bất kỳ nhóm nào trong đó đều thấy.
- Agent Management và Identity & Access chuyển sang khuôn bản tin chung ở Đợt 3; bên đọc nâng cấp trước và đọc được cả khuôn cũ.

### Quyền

| Việc | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| Xem cảnh báo, luật, khoảng trống | Có | Có | Có |
| Đổi trạng thái, xuất cảnh báo | Có | Có | Không |
| Viết, sửa, bật, tạm dừng luật, quét bù | Có | Có | Không |
| Xem và xuất kiểm toán | Có | Không | Không |

Quyền của tra cứu nâng cao và IoC chốt ở vòng hỏi của từng đợt.

### Kiểm toán gom (Đợt 4)

- Theo ADR 0014: bản gốc giữ tại chỗ, bản sao đi qua outbox và một topic mới, Identity & Access loại bản gửi lại theo ID. Kho gom chỉ cho thêm và đọc.
- **Đã chốt** (người dùng, 24/12/2026, Q23–Q26): chép cả bản ghi có trước nâng cấp; chưa xoá theo hạn 365 ngày; có lượt dọn nền ghi `session.expire` cho phiên hết hạn; xuất CSV.
- Khuôn bản tin, cách công cụ DLQ gửi bản sao và mốc dữ liệu đầy đủ ở [06.23 mục 8](../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md#8-kiểm-toán-gom-phase-3-đợt-4).

### Tra cứu nâng cao (Đợt 5) và IoC (Đợt 6)

- Tra cứu mở rộng Event Search, không thêm container.
- IoC đối chiếu bằng cùng đường quét với luật lọc (Q13) và dùng lại cơ chế khoảng trống cho đối chiếu lùi tối đa 7 ngày (Q18).
- **Đã chốt** (người dùng, 23/12/2026, khi duyệt PR #5): Phase 3 nhập tệp đi thẳng từ API Gateway tới Detection engine; Integration Service chỉ xuất hiện ở Phase 5 khi cần gọi ra ngoài.
- Còn phải chốt ở 06.17: nơi giữ danh sách, cách tách mã băm và IP đích thành cột riêng để quét lùi đủ nhanh.

## Testing Decisions

**Thế nào là test tốt.** Test quan sát hành vi qua interface công khai: bản tin trên `alert`, phản hồi API, nội dung Web Console. Không đọc bảng nội bộ khi interface cho thấy được. Đồng hồ được tiêm vào, không `sleep` dài. PostgreSQL, Redpanda, Vector và ClickHouse là bản thật theo phiên bản ghim.

**Seam kiểm thử** (seam là chỗ test chạm vào hệ thống). **Đã chốt** (người dùng, 23/12/2026). Ba seam đầu đã có hoặc nối từ seam của Phase 2; seam 4 đã có trên nhánh `phase3/detection-engine`.

1. **Biên lab: Agent giả lập vào, API Gateway và Web Console ra.** Seam chính. Mọi ca nghiệm thu đi qua đây: `certutil` thành cảnh báo, phát lại không tăng số, dừng rồi chạy lại, đổi trạng thái theo vai trò, khôi phục, nâng cấp từ Phase 2. Tiền lệ: `lab-events`, `lab-console`, `lab-upgrade`.
2. **Biên của từng service: topic `alert` và gRPC.** Với Detection engine: đặt sự kiện vào kho thật, đọc bản tin trên `alert`. Với Alert Management: đưa bản tin vào `alert`, đọc qua gRPC. Dùng khi cần điều khiển đồng hồ hoặc dừng đúng một thời điểm: ranh giới 02:59 và 03:00, cooldown, ba trần, xáo thứ tự bản tin, dừng sau commit. Tiền lệ: test tích hợp của Alert Management.
3. **Biên đọc kho: thư viện đọc trên ClickHouse thật, với giờ và phạm vi chặn truyền vào.** Dùng cho câu lọc và câu đếm. Ca chính là đối chiếu ngẫu nhiên: nhiều lát nhỏ, một lát lớn và kết quả tính tay bằng Go phải bằng nhau. Tiền lệ: seam 3 của Phase 2.
4. **Biên sổ khớp trên PostgreSQL thật.** Chỉ cho ca không canh được thời điểm từ ngoài: 8 bản cùng nhận việc, mất thẻ giữa lượt, luật bị sửa trong lúc đang quét. Bất biến kiểm được: tổng số lần đã gửi bằng số dòng sổ khớp.

Quy tắc thuần có unit test riêng: phân tích pipe (có fuzz), mã hoá và giải mã bản tin, dựng CEF và STIX, công thức `alert_id`, tính ngày phát hiện.

**Ca bắt buộc.** Danh sách đầy đủ ở 06.16 mục 13 và 06.19 mục 13. Các ca dễ bị bỏ sót:

| Đợt | Ca | Dấu hiệu đạt |
| --- | --- | --- |
| 1 | Ba lần `certutil -urlcache` trong một lô, rồi phát lại | Một cảnh báo số lần 3, phát lại vẫn 3 |
| 1 | Dừng Detection engine, gửi thêm sự kiện, chạy lại | Đủ cảnh báo, đúng số lần |
| 1 | INSERT vào kho kéo dài 4 giây trong khi luật chạy mỗi giây | Không sót sự kiện nào |
| 1 | Kết quả khớp lúc 02:59 và 03:00 giờ Việt Nam | Hai cảnh báo; trần ngày về 0 lúc 03:00, không phải 07:00 |
| 1 | Cảnh báo sai với lý do chỉ có khoảng trắng | Bị từ chối, trạng thái giữ nguyên |
| 1 | Hai SOC cùng đổi một cảnh báo; 1 trong 100 cảnh báo vừa bị đổi | Người sau nhận xung đột; không cảnh báo nào trong lô bị đổi |
| 1 | Khôi phục database cảnh báo khi dịch vụ đang chạy | Cảnh báo tạo sau bản sao quay lại |
| 2 | Bật luật chưa chạy thử, thiếu rồi có xác nhận | Lần đầu bị từ chối, lần sau bật và có kiểm toán |
| 2 | Tạm dừng 3 giờ, chạy lại, chưa trả lời | Trang Luật hiện 3 giờ chưa quét; chọn quét bù thì có đủ cảnh báo |
| 2 | Luật hỏng trong khi sự kiện đang được ghi | Đường ghi không có lỗi, các luật khác chạy bình thường |
| 2 | Một IP dò 1.000 lần mỗi giây trong 10 phút | Có cảnh báo "từ N lần trở lên" và một khoảng trống |
| 3 | Sự kiện của cảnh báo đã quá hạn lưu | Trang ghi "đã quá hạn lưu", không ghi "không có" |
| 3 | Tên luật chứa dấu gạch đứng và xuống dòng khi xuất CEF | Vẫn một dòng CEF, khớp bộ mẫu chung |
| 3 | 100 Agent, 200 sự kiện mỗi giây, 50 luật lọc và 10 luật đếm trong 15 phút | Luật chậm nhất trễ dưới 10 giây, giữ ngưỡng Phase 2 |
| 4 | Dừng Redpanda, thao tác, bật lại | Thao tác thành công ngay, bản sao tới sau, không trùng |
| 6 | Nhập IoC khớp một sự kiện của 5 ngày trước | Có một cảnh báo thật; nhập lại cùng tệp không thêm |

**Phân bổ.** `make check-fast` chạy unit test. `make test` chạy seam 2–4. `lab-events` có các ca từ Agent tới cảnh báo, `lab-console` có các trang mới, `lab-upgrade` có nâng cấp từ Phase 2. `lab-load` có bài thử tải của Đợt 3, chạy riêng.

## Out of Scope

- Luật chuỗi "việc A rồi tới việc B" (Q3); ngưỡng đếm trên 500.
- Luật SQL và gói luật có ký (Phase 6).
- Kéo IoC từ TIP hoặc TAXII, gửi email, gửi cảnh báo sang SIEM (Phase 5).
- Ra lệnh cho Máy từ cảnh báo: quét, cách ly, khôi phục tệp (Phase 4).
- Giao cảnh báo cho một người, ghi chú trao đổi, ghép nhiều cảnh báo thành một vụ việc.
- Thu sự kiện registry. Kịch bản `mscfile` chỉ bắt được khi khoá ghi bằng dòng lệnh.
- Kiểm bản tin bằng JSON Schema của OCSF trong CI (06.4 việc mở 14).
- EDR Agent Windows thật.

## Further Notes

- **Đã có trên `main`:** đường đọc kho dùng chung, mốc đọc an toàn của kho, hợp đồng bản tin `alert`, Alert Management nhận và lưu cảnh báo. Chưa có API hay trang nào hiện cảnh báo.
- **Nhánh `phase3/detection-engine`** có khung dịch vụ và sổ khớp (06.16 bước 4), chưa merge. Đợt 1 bắt đầu từ nhánh này: đổi ngày sang 03:00, xử lý xung đột ở 06.16, chạy lại test và lab (Q21).
- **Agent giả lập chưa có sự kiện `certutil`.** Đợt 1 phải thêm. Đã thêm ở ticket 03 (23/12/2026): lệnh `edr-agent-sim certutil`.
- **Ràng buộc lý do** cần một migration mới của Alert Management, vì migration đầu đã nằm trên `main`. Chưa API nào ghi lịch sử trạng thái nên không có dữ liệu cũ vi phạm.
- **Phụ thuộc đội Agent:** thu nhóm khoá registry của kịch bản `mscfile` (06.16 việc mở 1). Không chặn Phase 3. IP của Máy do Agent Gateway ghi từ kết nối, không cần đội Agent; phải sửa 06.1 trước Đợt 3 (06.19 việc mở 9).
- **Merge** (người dùng, 23/12/2026, thay Q22): ticket gộp vào nhánh chung `phase3/dot-N` của đợt, không chờ CI. CI chạy nền trên PR nháp của nhánh đó. Cuối mỗi đợt người dùng xem PR rồi mới vào `main`.
- **Ticket** của Đợt 1–6 nằm ở [`issues/`](issues/). Đợt 6 bắt đầu sau khi người dùng xem PR của Đợt 5.
- Khi hoàn thành phase, viết `docs/phase/03-…` theo hướng dẫn phase guide và thêm liên kết vào README.
