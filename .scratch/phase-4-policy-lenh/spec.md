# Spec Phase 4 — Policy, lệnh và vòng đời Agent

Status: ready-for-agent

**Phạm vi đã thống nhất ngày 25/12/2026** theo Q1–Q33 trong [kế hoạch triển khai, Phase 4](../../docs/04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-4). Số Q bên dưới là câu hỏi của Phase 4, không trùng nghĩa với Q cùng số của các phase trước. Dùng [thuật ngữ EDR Server](../../GLOSSARY.md).

**Thay đổi 25/12/2026** Theo [LLD 9.3](../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) phần lệnh đã duyệt (người dùng, 25/12/2026). (1) Số liệu quét nằm trong kết quả lệnh (Đ3). (2) Agent không quét lệnh đã nhận mà quá hạn (Đ4). (3) Khi nào gửi lại và khi nào thành Không rõ kết quả (Đ5, Đ10). (4) Lệnh đã gửi khi thu hồi hoặc thay bản cài. (5) Loại kết quả thứ năm cho từng Máy. (6) Bỏ `last_command_seq` (Đ2). Sửa theo: "Thiết kế nguồn", "Sẵn sàng tới đâu", Lệnh, Further Notes; ticket 03–12. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Theo [LLD 9.3 phần nhóm và policy](../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#phần-hai--nhóm-và-policy) đã duyệt (người dùng, 25/12/2026). (1) Phiên bản của policy đích là chuỗi băm của nội dung (Đ11); điểm (b) đã chốt. (2) Phạm vi nhóm không tự gồm nhóm con (Đ13). (3) Kỳ quét đã qua trước lúc Agent nhận lịch thì không quét bù (Đ14); lần quét bị ngắt vì Máy tắt thì quét lại một lần (Đ19). (4) Tên nhóm duy nhất trong cả cây (Đ15), khoá được giá trị kế thừa (Đ16), trần số nhóm (Đ18). (5) Khôi phục database thì mọi Máy về nhóm và policy của bản sao (Đ17). (6) Ô lọc theo nhóm ở trang Sự kiện là phần mới; bản trước ghi như đã có. (7) Chuyển Máy không có bước xem trước ở server. (8) Ca "một trong ba mục lỗi" chuyển sang Đợt 3, vì Đợt 2 chỉ có một mục. Sửa theo: "Thiết kế nguồn", "Sẵn sàng tới đâu", Nhóm và policy, Quyền, Ca bắt buộc, Further Notes; ticket 14–17, 20, 22, 23, 25, 26, 28. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.4](../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md) đã duyệt (người dùng, 26/12/2026). (1) Bản kê sửa danh sách theo từng khoảng mã, không thay trọn. (2) Tin trùng bỏ theo vị trí, không theo `event_id`. (3) Trần 500 mục xét ở mọi nhóm lúc lưu và dời, nên chuyển Máy không bao giờ vượt. (4) Lệnh khôi phục chỉ gửi sau khi Agent nhận ngoại lệ. (5) Điểm (c) ở Further Notes đã chốt. Sửa theo: mục Tệp cách ly, Testing Decisions, Further Notes, ticket 26, 27, 29–31. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.7](../../docs/06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md) đã duyệt (người dùng, 26/12/2026). (1) Server đối chiếu đúng mã đã dùng; mã cấp trước lần cấp lại bí mật là mã đã bị huỷ (Đ7). (2) Mức Trung bình trong 7 ngày sau khôi phục database (Đ8). (3) Lấy mã còn cần Agent biết kiểm mã. (4) Trong lúc chờ Agent nhận bí mật mới vẫn lấy được mã theo bí mật cũ (Đ6). (5) Điểm (d) ở Further Notes đã chốt. Sửa theo: "Sẵn sàng tới đâu", Vòng đời và mã gỡ, Further Notes, ticket 34, 36–39. Chưa sửa theo: không có.

**Thiết kế nguồn.** [04.3](../../docs/03-kien-truc-backend.md) v1.11 mục 9.3, 9.4, 9.7, 9.12 và 11.3; [LLD 9.3](../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) cho lệnh của Đợt 1, nhóm và policy của Đợt 2; [06.1](../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) cho phiên và luồng gửi lên; [06.11](../../docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md) cho đăng ký và thu hồi; [06.23](../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.2 cho quyền; [ADR 0005](../../docs/adr/0005-outbox-cho-canh-bao-quan-tri-va-dang-ky.md), [0006](../../docs/adr/0006-cap-bi-mat-ma-go-qua-mtls.md), [0015](../../docs/adr/0015-huy-dang-ky-co-hieu-luc-ngay-o-server.md), [0016](../../docs/adr/0016-ma-go-tu-mang-gio-het-han.md). Khi spec và thiết kế lệch nhau, thiết kế đúng.

**Sẵn sàng tới đâu.** Phạm vi và hành vi đã chốt cho cả bốn đợt. LLD của Đợt 1 ([LLD 9.3](../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md), phần lệnh) và của Đợt 2 ([phần nhóm và policy](../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#phần-hai--nhóm-và-policy)) đã duyệt (người dùng, 25/12/2026). LLD của Đợt 3 ([LLD 9.4](../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md)) đã duyệt (người dùng, 26/12/2026), LLD của Đợt 4 ([LLD 9.7](../../docs/06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md)) cũng vậy. Mỗi đợt cần LLD được người dùng duyệt trước khi viết mã (Q9), nên [40 ticket](issues/) của phase mở đầu mỗi đợt bằng một ticket viết LLD: 01, 13, 26, 34. LLD đổi yêu cầu nào thì sửa ticket của đợt đó.

## Problem Statement

Sau Phase 3, SOC Analyst thấy cảnh báo trên KT-05 trong vài giây, nhưng không làm gì được với Máy đó từ Console. Muốn quét lại, họ phải gọi người tới tận nơi. Agent cách ly nhầm một tệp kế toán thì server chỉ có một dòng lịch sử. Không ai biết tệp nào đang bị giữ và không có cách trả lại.

Mọi Máy chạy theo cấu hình cài sẵn. Administrator không đặt được lịch quét cho phòng Kế toán, không loại trừ được thư mục sao lưu đang làm chậm máy, và không biết Máy nào đang chạy cấu hình cũ. Nhóm của một Máy cố định từ lúc đăng ký; nhân viên chuyển phòng thì Máy vẫn nằm ở nhóm cũ.

Khi một Máy ngừng dùng, cách duy nhất để cắt nó là thu hồi chứng chỉ khẩn cấp, vốn dành cho nghi lộ khoá. Bí mật mã gỡ đã được cấp từ Phase 1 nhưng chưa có mã nào lấy ra được, nên Agent không gỡ được đúng cách.

## Solution

Người dùng bấm **Quét ngay** ở trang Máy, hoặc từ một cảnh báo, và theo dõi **lệnh** từ lúc chờ tới lúc có kết quả. Máy đang tắt thì lệnh chờ tới hạn. Trang **Lệnh** cho thấy mọi lệnh ở một chỗ.

Administrator xếp Máy vào một cây **nhóm Máy** và đặt **policy** cho từng nhóm: lịch quét, **loại trừ quét** và **chặn ứng dụng**. Nhóm con kế thừa nhóm cha. Console luôn cho biết Máy nào đã áp, đang chờ, lỗi hay chưa hỗ trợ.

SOC Analyst xem **tệp cách ly** trên từng Máy và khôi phục tệp báo nhầm. Tệp đó không bị cách ly lại nhờ **ngoại lệ tệp**. Administrator huỷ đăng ký một Agent trong một bước dù Máy đang tắt, và lấy **mã gỡ** để gỡ phần mềm kể cả khi Máy không có mạng.

Phase 4 giao theo bốn đợt, mỗi đợt dùng được ngay (Q33):

| Đợt | Người dùng làm được gì |
| --- | --- |
| 1 | Quét KT-05 từ trang Máy hoặc từ cảnh báo, xem kết quả |
| 2 | Đặt lịch quét cho cả nhóm và biết Máy nào chưa áp |
| 3 | Khôi phục tệp bị cách ly nhầm mà không bị cách ly lại; loại trừ quét và chặn ứng dụng |
| 4 | Cho một Máy ngừng quản lý và gỡ Agent đúng cách |

## User Stories

### Đợt 1 · Ra lệnh quét

1. Là SOC Analyst, tôi muốn bấm quét ngay từ trang chi tiết Máy, để kiểm Máy nghi nhiễm mà không cần tới tận nơi.
2. Là SOC Analyst, tôi muốn ra lệnh quét ngay từ một cảnh báo, để đi thẳng từ phát hiện tới hành động.
3. Là SOC Analyst, tôi muốn chọn quét nhanh hoặc quét toàn bộ, để cân giữa thời gian chờ và độ kỹ.
4. Là SOC Analyst, tôi muốn chọn tối đa 100 Máy và ra lệnh một lần, để xử lý một đợt nghi nhiễm.
5. Là SOC Analyst, tôi muốn mỗi Máy có lệnh riêng, để một Máy lỗi không ảnh hưởng các Máy khác.
6. Là SOC Analyst, tôi muốn Máy có Agent chưa hỗ trợ lệnh bị từ chối ngay và được nêu tên, để không chờ một kết quả không bao giờ tới.
7. Là SOC Analyst, tôi muốn các Máy còn lại vẫn được tạo lệnh khi vài Máy bị từ chối, để không phải chọn lại từ đầu.
8. Là SOC Analyst, tôi muốn bấm quét trên Máy đang có lệnh quét thì được dẫn tới lệnh đó, để không xếp chồng nhiều lần quét.
9. Là SOC Analyst, tôi muốn đặt hạn cho lệnh từ 1 giờ tới 7 ngày, mặc định 24 giờ, để lệnh cũ không chạy khi không còn ý nghĩa.
10. Là người dùng Read-only, tôi muốn xem lệnh mà không tạo được, để theo dõi đúng quyền của mình.
11. Là SOC Analyst chỉ có một nhóm, tôi muốn chỉ thấy và chỉ ra lệnh cho Máy của nhóm mình, để phân quyền theo nhóm vẫn đúng.

### Đợt 1 · Theo dõi lệnh

12. Là SOC Analyst, tôi muốn thấy lệnh đang chờ, đã gửi, đã nhận, đang chạy hay đã xong, để biết việc đang ở đâu.
13. Là SOC Analyst, tôi muốn thấy số tệp đã quét và số phát hiện khi lệnh xong, để quyết định bước tiếp theo.
14. Là SOC Analyst, tôi muốn trang Lệnh lọc được theo Máy, nhóm, trạng thái, người tạo và thời gian, để theo dõi cả đợt 100 Máy.
15. Là SOC Analyst, tôi muốn trang chi tiết Máy có lịch sử lệnh và lần quét gần nhất, để không phải tìm ở chỗ khác.
16. Là SOC Analyst, tôi muốn lệnh cho Máy đang tắt chờ tới khi Máy bật lại trong hạn, để không phải canh.
17. Là SOC Analyst, tôi muốn lệnh quá hạn ghi rõ là Hết hạn và không chạy khi Máy bật lại, để không có lần quét bất ngờ.
18. Là SOC Analyst, tôi muốn huỷ được lệnh chưa gửi đi, để sửa một lần bấm nhầm.
19. Là SOC Analyst, tôi muốn được báo khi không huỷ kịp vì lệnh đã gửi đi, để không tưởng là đã huỷ.
20. Là SOC Analyst, tôi muốn lệnh bị cắt ngang vì Máy khởi động lại được ghi là Bị gián đoạn, để tự quyết có quét lại hay không.
21. Là SOC Analyst, tôi muốn lệnh mà Agent đã nhận rồi im lặng 24 giờ được ghi là Không rõ kết quả, để không nhầm với Hết hạn.
22. Là SOC Analyst, tôi muốn kết quả tới muộn vẫn được ghi vào lệnh, để hồ sơ đúng với việc đã xảy ra.
23. Là Administrator, tôi muốn mọi lần tạo và huỷ lệnh có bản ghi kiểm toán, để biết ai đã làm gì.

### Đợt 1 · Đúng một lần

24. Là SOC Analyst, tôi muốn mất mạng giữa chừng không làm Máy quét hai lần, để không làm chậm người dùng vô ích.
25. Là người vận hành, tôi muốn khởi động lại Agent Gateway hoặc Agent Management mà không mất lệnh, để bảo trì được trong giờ làm.
26. Là người vận hành, tôi muốn mất một thông báo trên bus thì lệnh vẫn tới Agent trong 90 giây, để không phụ thuộc vào một bản tin.
27. Là người vận hành, tôi muốn Agent bản cũ vẫn gửi sự kiện bình thường khi server đã có lệnh và policy, để nâng cấp server trước.
28. Là người vận hành, tôi muốn khôi phục database của Agent Management từ bản sao mà lệnh cũ không chạy lại và lệnh mới vẫn chạy, để sự cố không gây việc lạ trên Máy.

### Đợt 2 · Cây nhóm

29. Là Administrator, tôi muốn xếp nhóm thành cây tối đa 5 tầng dưới một nhóm gốc, để cây phản ánh cơ cấu tổ chức.
30. Là Administrator, tôi muốn các nhóm hiện có tự nằm dưới nhóm gốc sau nâng cấp, để không phải tạo lại.
31. Là Administrator, tôi muốn chuyển một hoặc nhiều Máy sang nhóm khác, để theo kịp khi nhân viên đổi phòng.
32. Là Administrator, tôi muốn Máy vừa chuyển nhận policy của nhóm mới, để không phải làm thêm bước nào.
33. Là SOC Analyst, tôi muốn sự kiện và cảnh báo cũ giữ nhóm Máy lúc nhận, để lịch sử không đổi theo.
34. Là Administrator, tôi muốn đổi tên và dời nhóm sang nhánh khác, để sửa cây khi tổ chức thay đổi.
35. Là Administrator, tôi muốn thấy số nhóm và số Máy bị ảnh hưởng trước khi dời nhóm, để không đổi policy của hàng trăm Máy do nhầm.
36. Là Administrator, tôi muốn server từ chối khi dời nhóm vào chính nhánh của nó hoặc vượt 5 tầng, để cây luôn hợp lệ.
37. Là Administrator, tôi muốn chỉ xoá được nhóm không còn Máy, nhóm con và token còn hiệu lực, để không Máy nào bị bỏ rơi.
38. Là SOC Analyst, tôi muốn dữ liệu cũ của nhóm đã xoá vẫn hiện đúng tên nhóm, để đọc lại được một vụ việc cũ.
39. Là SOC Analyst, tôi muốn lọc theo nhóm cha thì thấy cả nhóm con ở trang Máy, Sự kiện, Cảnh báo và Lệnh, để không phải chọn từng nhóm.

### Đợt 2 · Policy

40. Là Administrator, tôi muốn đặt lịch quét cho một nhóm gồm loại quét, ngày trong tuần và giờ, để mọi Máy được quét đều.
41. Là Administrator, tôi muốn lịch chạy theo giờ địa phương của Máy, để không quét giữa giờ làm ở chi nhánh khác múi giờ.
42. Là Administrator, tôi muốn Máy tắt đúng giờ quét chạy một lần khi bật lại, để không Máy nào bị bỏ sót.
43. Là Administrator, tôi muốn nhóm con kế thừa lịch của nhóm cha và thay được bằng lịch riêng, để chỉ phải khai chỗ khác biệt.
44. Là Administrator, tôi muốn thấy từng giá trị đang có hiệu lực đến từ nhóm nào, để hiểu vì sao Máy chạy như vậy.
45. Là Administrator, tôi muốn khoá một mục ở nhóm cha, để nhóm con không đổi được.
46. Là Administrator, tôi muốn thấy danh sách nhóm con sẽ mất giá trị riêng trước khi khoá, để không xoá nhầm.
47. Là Administrator, tôi muốn thấy số nhóm và số Máy bị ảnh hưởng trước khi lưu, để biết mức độ của thay đổi.
48. Là Administrator, tôi muốn policy áp dụng ngay khi lưu, để không quên một bước phát hành.
49. Là Administrator, tôi muốn xem lịch sử phiên bản và quay về bản cũ, để sửa nhanh một thay đổi sai.
50. Là Administrator, tôi muốn được báo khi người khác vừa sửa policy tôi đang mở, để không ghi đè nhau.
51. Là Administrator, tôi muốn thấy mỗi Máy đang Đã áp dụng, Đang chờ, Lỗi hay Agent chưa hỗ trợ, và lọc theo trạng thái đó, để tìm Máy bị lệch.
52. Là Administrator, tôi muốn Máy online quá 5 phút chưa áp bản mới được đánh dấu chậm, để phân biệt với Máy đang tắt.
53. Là Administrator, tôi muốn một mục lỗi không chặn các mục khác, để loại trừ quét sai không làm Máy mất lịch quét.
54. Là Administrator, tôi muốn Máy tắt qua hai lần đổi policy nhận thẳng bản mới nhất, để không chạy qua bản trung gian.
55. Là người dùng Read-only, tôi muốn xem policy mà không sửa được, để trả lời câu hỏi kiểm tra.
56. Là Administrator, tôi muốn nhóm gốc bắt đầu với policy trống sau nâng cấp, để không Máy nào tự đổi hành vi.

### Đợt 3 · Loại trừ quét và chặn ứng dụng

57. Là Administrator, tôi muốn loại trừ một thư mục, một tệp hoặc một SHA-256 khỏi lần quét, để phần mềm nghiệp vụ không bị chậm.
58. Là Administrator, tôi muốn server từ chối loại trừ cả ổ đĩa hoặc có ký tự đại diện, để không tự mở lỗ hổng lớn.
59. Là Administrator, tôi muốn chặn một chương trình theo SHA-256 hoặc đường dẫn, để cấm công cụ không cho phép.
60. Là Administrator, tôi muốn mỗi mục có ghi chú lý do, để người sau biết có bỏ được không.
61. Là Administrator, tôi muốn danh sách của nhóm cha cộng với danh sách của nhóm con, để không phải chép lại.
62. Là Administrator, tôi muốn được báo khi tổng số mục của một Máy vượt 500, để sửa trước khi lưu.

### Đợt 3 · Tệp cách ly

63. Là SOC Analyst, tôi muốn xem các tệp đang bị cách ly trên một Máy kèm tên, đường dẫn, mã băm và giờ cách ly, để biết Agent đang giữ gì.
64. Là SOC Analyst, tôi muốn khôi phục một tệp bị cách ly nhầm từ trang Máy hoặc từ cảnh báo, để người dùng làm việc tiếp.
65. Là SOC Analyst, tôi muốn tệp vừa khôi phục không bị cách ly lại ở lần quét sau, để không phải làm lại mỗi ngày.
66. Là SOC Analyst, tôi muốn được nhắc rằng tệp sẽ được phép trên Máy đó trước khi xác nhận khôi phục, để không cho phép nhầm mã độc.
67. Là SOC Analyst, tôi muốn xem và gỡ ngoại lệ tệp của một Máy, để rút lại khi biết tệp là xấu.
68. Là Administrator, tôi muốn ngoại lệ tệp mất khi cài lại Agent, để Máy vừa qua sự cố bắt đầu sạch.
69. Là Administrator, tôi muốn tệp có ngoại lệ vẫn không chạy được nếu đang bị chặn ứng dụng, để ngoại lệ của một Máy không vượt policy.
70. Là SOC Analyst, tôi muốn danh sách tệp cách ly tự đúng lại sau tối đa một ngày dù mất vài sự kiện, để tin được danh sách.
71. Là SOC Analyst, tôi muốn thấy khôi phục thất bại kèm lý do, để biết tệp vẫn còn bị giữ.

### Đợt 4 · Huỷ đăng ký

72. Là Administrator, tôi muốn huỷ đăng ký một Agent trong một bước dù Máy đang tắt, để không phải biết trước tình trạng của nó.
73. Là Administrator, tôi muốn huỷ đăng ký bắt buộc ghi lý do và có kiểm toán, để giải thích được về sau.
74. Là Administrator, tôi muốn Agent đã huỷ bị từ chối khi nối lại, để Máy đã bán đi không gửi dữ liệu vào nữa.
75. Là Administrator, tôi muốn các lệnh đang chờ tự huỷ khi Agent kết thúc, để danh sách lệnh không còn việc treo.
76. Là Administrator, tôi muốn Console nói rõ server đã huỷ chứ không nói Máy đã gỡ, để không hiểu nhầm.
77. Là Administrator, tôi muốn cài lại trên Máy đã huỷ đăng ký bằng token mà không phải chờ duyệt, để dùng lại Máy cho nhân viên khác.
78. Là SOC Analyst, tôi muốn sự kiện và cảnh báo của Agent đã kết thúc vẫn tra được, để điều tra không bị đứt.
79. Là Administrator, tôi muốn thu hồi khẩn cấp vẫn tách riêng và vẫn chạy khi kiểm toán hỏng, để cắt được Agent nghi lộ khoá trong mọi lúc.

### Đợt 4 · Mã gỡ

80. Là Administrator, tôi muốn lấy mã gỡ cho một bản cài với hạn 1 giờ tới 7 ngày, để người ở tại Máy gỡ được khi không có mạng.
81. Là Administrator, tôi muốn mã chỉ hiện một lần và có kiểm toán kèm lý do, để giảm nguy cơ lộ mã.
82. Là Administrator, tôi muốn lấy mã cho Agent đã huỷ đăng ký, bị thu hồi hoặc bị thay thế, để gỡ nốt phần mềm còn lại trên Máy.
83. Là Administrator, tôi muốn được giải thích khi không cấp được mã vì Agent chưa từng lưu bí mật, để biết phải làm gì.
84. Là Administrator, tôi muốn cấp lại bí mật khi Agent báo mất, và chỉ thấy thành công sau khi Agent xác nhận đã lưu, để mã cấp sau đó dùng được.
85. Là Administrator, tôi muốn Máy chuyển sang Đã gỡ khi Agent báo gỡ đúng mã, để danh sách Máy đúng thực tế.
86. Là Administrator, tôi muốn Máy gỡ lúc mất mạng hiện "Đã cấp mã gỡ, chưa có xác nhận đã gỡ", để không có kết luận thiếu bằng chứng.
87. Là SOC Analyst, tôi muốn có cảnh báo mức Cao khi Agent báo đã gỡ mà server không có mã nào còn hạn, để phát hiện người dùng lại mã cũ.
88. Là SOC Analyst, tôi muốn huỷ đăng ký và gỡ đúng mã chỉ sinh cảnh báo mức Thấp, để việc thường ngày không che cảnh báo thật.

## Implementation Decisions

### Ranh giới

- **Agent Management** sở hữu cây nhóm, policy, lệnh, tệp cách ly, ngoại lệ tệp và mã gỡ, trong PostgreSQL của nó. Không thêm container.
- Thêm đúng một topic là `agent.cmdresult`, đã có chỗ trong 04.3 mục 12.1. Agent Management đọc thêm `agent.scan` bằng consumer group riêng.
- **Agent Gateway** không giữ trạng thái của lệnh hay policy. Nó nhận thông báo, hỏi Agent Management nội dung của đúng cặp Agent và phiên, rồi đẩy xuống. Vòng đối chiếu 60 giây đang có bù cho thông báo bị mất.
- Thông báo trên `agent.downlink` chỉ có `agent_id` và loại thay đổi, như hiện nay. Gateway bản cũ đã bỏ qua loại lạ.
- **API Gateway** kiểm phiên, quyền và phạm vi nhóm trước khi gọi. Agent Management kiểm lại nhóm trên dữ liệu thật trong giao dịch.

### Tương thích với Agent

- Agent khai khả năng nhận lệnh và policy trong `Hello`, theo cách đã dùng cho bí mật mã gỡ. Server chỉ gửi loại frame mà Agent đã khai, vì Agent bản cũ có thể lỗi khi nhận frame lạ.
- Server nhớ khả năng đã khai ở phiên gần nhất, để từ chối ngay lúc tạo lệnh cho Máy đang tắt (Q29).
- Frame mới dùng dải số trường 10–19 đã giữ chỗ ở cả hai chiều. Kết quả lệnh đi trên luồng `STREAM_COMMAND_RESULT` với cùng quy tắc giữ chỗ, mốc và `Ack` như các luồng khác.
- Thứ tự nâng cấp: Agent Management, Agent Gateway, API Gateway cùng Console, sau cùng là Agent.

### Lệnh

- Mỗi lệnh gắn với một bản cài Agent, có ID duy nhất, loại, tham số, hạn và người tạo. Hạn tính theo giờ server; đồng hồ của Máy không tham gia.
- Trạng thái: Chờ gửi, Đã gửi, Đã nhận, Đang chạy, rồi kết thúc ở Xong, Lỗi, Bị gián đoạn, Hết hạn, Đã huỷ hoặc Không rõ kết quả.
- Chỉ lệnh ở **Chờ gửi** mới huỷ được và mới thành Hết hạn. Khi đã giao cho Gateway, server coi như lệnh có thể đã tới Agent.
- Agent đã nhận mà quá hạn trước khi kịp quét (Máy tắt, hoặc phải chờ lần quét khác) thì không quét, báo Bị gián đoạn kèm lý do (LLD 9.3 Đ4).
- Lệnh Đã gửi mà chưa có xác nhận thì gửi lại **cùng ID** ở lần đối chiếu sau hoặc ở phiên sau, chỉ trong hạn. Khi đã quá hạn, lệnh thành Không rõ kết quả ngay lúc có người tạo lệnh mới cho Máy đó, hoặc sau 24 giờ im lặng. Trong lúc còn hạn thì nó không huỷ được và chặn lệnh mới, tối đa 7 ngày (LLD 9.3 Đ5).
- Lệnh Đã nhận hoặc Đang chạy thành Không rõ kết quả khi Agent im lặng 24 giờ, hoặc khi đã quá 7 ngày dù Agent vẫn báo tin (LLD 9.3 Đ10). Agent báo lại trạng thái mỗi 6 giờ, nên lần quét dài không bị coi là im lặng. Lúc server ngừng không tính là Agent im lặng.
- Kết quả tới muộn vẫn chuyển lệnh sang kết quả thật (Q11).
- Agent ghi ID lệnh xuống đĩa rồi mới xác nhận và chạy. Nhận lại ID đã có thì chỉ báo lại trạng thái. Lệnh đang chạy dở lúc khởi động lại thì báo Bị gián đoạn. Bộ quét đứng yên 1 giờ thì Agent dừng lần quét và báo Lỗi (LLD 9.3 Đ10).
- Mỗi bản cài có tối đa một lệnh quét chưa kết thúc. Tạo thêm thì server trả lệnh đang có (Q12). Lệnh ở Không rõ kết quả không chặn lệnh mới.
- Một yêu cầu tối đa 100 Máy. Kết quả trả về theo từng Máy: đã tạo, đã có lệnh, chưa hỗ trợ, không còn nhận lệnh, ngoài phạm vi (Q13, Q29). "Không còn nhận lệnh" là bản cài đã bị thay, đã huỷ đăng ký, đã gỡ, hoặc chứng chỉ đã bị thu hồi hay hết hạn; kết quả nêu rõ là trường hợp nào.
- Lệnh tạo từ một cảnh báo ghi lại cảnh báo đó, để từ lệnh mở ngược về được. **Đã chốt** (người dùng, 25/12/2026).
- Agent kết thúc vòng đời hoặc bị thu hồi thì lệnh ở Chờ gửi tự huỷ trong cùng giao dịch. Lệnh Đã gửi, Đã nhận hoặc Đang chạy thành Không rõ kết quả ngay, kèm lý do, vì Agent không báo về được nữa. Chuyển nhóm không đụng tới lệnh.
- Báo cáo quét mang nguồn (lệnh hay lịch) và mã lệnh nếu có. Số tệp và số phát hiện của lệnh nằm ngay trong kết quả lệnh, không ghép từ báo cáo quét (LLD 9.3 Đ3): hai thứ đi trên hai topic, tới theo thứ tự bất kỳ. Báo cáo quét chỉ dùng cho lần quét gần nhất và lịch sử.

### Nhóm và policy

- Một nhóm gốc "Toàn tổ chức", không xoá, không dời. Cây tối đa 5 tầng tính cả nhóm gốc. Migration đặt nhóm phẳng hiện có dưới nhóm gốc, với policy trống (Q3, Q31). Tối đa 1.000 nhóm đang dùng, 2.000 nếu tính cả nhóm xoá trong 460 ngày gần nhất (LLD 9.3 Đ18).
- Tên nhóm là duy nhất trong cả cây. Xoá nhóm rồi thì tên dùng lại được (LLD 9.3 Đ15).
- Policy gồm ba mục độc lập: lịch quét, loại trừ quét, chặn ứng dụng. Mỗi nhóm chỉ lưu phần của mình.
- **Policy đích** tính từ nhóm gốc xuống nhóm của Máy: lịch quét lấy giá trị của nhóm gần Máy nhất; hai danh sách thì cộng dồn. Gặp mục đã khoá thì các nhóm bên dưới không đóng góp vào mục đó (Q15). Phiên bản của policy đích là chuỗi băm của nội dung, không phải số đếm. Agent báo lại đúng chuỗi đó; khác thì server gửi lại (LLD 9.3 Đ11).
- Khoá một mục xoá giá trị riêng của nhóm bên dưới trong cùng giao dịch, và tạo phiên bản mới cho các nhóm bị xoá (Q16). Khoá được cả khi nhóm đó chưa đặt giá trị riêng: giá trị đang kế thừa được giữ. Nhóm bên dưới mất cả khoá riêng. Dời một nhóm vào dưới nhóm đang khoá cũng xử lý như vậy (LLD 9.3 Đ16).
- Nhóm con đặt được "không quét" cho mục lịch quét, khác với chưa đặt gì là kế thừa nhóm cha. **Đã chốt** (người dùng, 25/12/2026).
- Kỳ quét đã qua trước lúc Agent nhận lịch thì không quét bù (LLD 9.3 Đ14). Lần quét theo lịch bị ngắt vì Máy hoặc Agent tắt thì quét lại đúng một lần (LLD 9.3 Đ19). Khác với lệnh (Q11), vì lịch không có người theo dõi.
- Agent xét giờ quét bằng giờ server đổi sang múi giờ của Máy, nên đồng hồ Windows sai không làm quét dồn hay ngừng quét. Lệnh đang chờ một lần quét theo lịch thì trang Lệnh ghi rõ lý do.
- Lưu là áp dụng. Yêu cầu lưu mang số phiên bản đang xem; số cũ bị từ chối. Quay về bản cũ tạo phiên bản mới (Q14).
- Phép tính số nhóm và số Máy bị ảnh hưởng dùng chung cho lưu, khoá, quay về và dời nhóm. Chuyển Máy không có xem trước ở server: số Máy bị ảnh hưởng chính là số Máy đã chọn. Hộp thoại hiện lịch của nhóm đích (LLD 9.3 mục 22.4).
- Chuyển tối đa 100 Máy một lần, kết quả trả theo từng Máy. Máy đang có yêu cầu cài lại chờ duyệt thì lần duyệt đầu báo Máy vừa đổi nhóm, duyệt lại là được; từ chối được ngay (LLD 9.3 mục 22.4).
- Agent báo phiên bản đang áp và lỗi theo từng mục. Trạng thái áp dụng suy từ so sánh policy đích với policy đã áp dụng (Q18). Mục lỗi được gửi lại sau 1 giờ hoặc ở phiên sau. Mất một báo cáo thì hiện Đang chờ và server gửi lại, không lúc nào ghi Đã áp dụng sai.
- Lọc theo nhóm cha bung thành danh sách nhóm con trước khi hỏi các service khác, nên Event Search và Alert Management vẫn lọc theo nhóm Máy lúc nhận (Q19). Alert Management đã lọc được theo một nhóm. Trang Sự kiện chưa có ô lọc này, nên Đợt 2 thêm mới, gồm cả đếm và xuất tệp (LLD 9.3 mục 23.4).
- Nhóm đã xoá giữ lại ID và tên để hiện dữ liệu cũ (Q17), và vẫn nằm trong kết quả lọc theo nhóm cha trong 460 ngày.
- Được cấp phạm vi một nhóm không có nghĩa là được cấp nhóm con của nó. Lọc theo nhóm cha chỉ gồm những nhóm con mà người xem được cấp (LLD 9.3 Đ13).
- Server kiểm loại trừ quét và chặn ứng dụng lúc lưu: đúng dạng đường dẫn Windows tuyệt đối, không ký tự đại diện, không phải gốc ổ đĩa, có ghi chú, tổng không quá 500 mục cho mỗi Máy (Q26).

### Tệp cách ly

- Agent là nơi giữ bản gốc. Server dựng danh sách từ sự kiện cách ly, và mỗi phần của bản kê sửa đúng khoảng mã của nó khi có. Bản kê đi trên luồng SCAN nên có thứ tự rõ ràng với các sự kiện quanh nó (Q21).
- Bản ghi trên `agent.scan` được so theo vị trí (giờ nhận, số bản ghi): mỗi tệp giữ tin mới nhất, nên tin trùng hay tới ngược thứ tự không đổi gì.
- Lệnh khôi phục chỉ gửi xuống sau khi Agent báo đã dùng danh sách ngoại lệ có tệp đó.
- Sự kiện cách ly cần thêm đường dẫn, mã băm và lý do. Các trường này tuỳ chọn để Agent bản cũ vẫn gửi được.
- Lệnh khôi phục tạo ngoại lệ tệp theo SHA-256 cho bản cài đó, trong cùng giao dịch tạo lệnh. Tệp không có mã băm thì không khôi phục được. Lệnh khôi phục thất bại, hết hạn hoặc bị huỷ thì gỡ ngoại lệ.
- Ngoại lệ tệp gửi xuống cùng đường với policy và chỉ thuộc bản cài. Nó không tính vào policy của nhóm.

### Vòng đời và mã gỡ

- Huỷ đăng ký theo ADR 0015: đổi trạng thái, thu hồi chứng chỉ, huỷ lệnh chờ, kiểm toán và dòng outbox trong một giao dịch. Kiểm toán không ghi được thì không huỷ (Q22).
- Mã gỡ theo ADR 0016. Server lưu giờ cấp, hạn, người cấp và lý do, không lưu mã. Bí mật và mã không vào log.
- Cấp lại bí mật tăng phiên bản bí mật và đi lại đúng đường của ADR 0006. Chưa có xác nhận của Agent thì chưa lấy được mã theo bí mật mới, nhưng vẫn lấy được theo bí mật cũ. Agent xác nhận rồi thì mã cũ hết dùng được, dù còn hạn. **Đã chốt** (người dùng, 25/12/2026).
- Sự kiện gỡ là một loại bản ghi mới trên luồng SCAN. Tin mang giờ hết hạn của mã vừa dùng để server đối chiếu đúng mã đó. Mã hết hạn, đã bị huỷ hoặc không có hồ sơ thì sinh cảnh báo mức Cao (Q30, LLD 9.7 Đ7); không có hồ sơ trong 7 ngày sau khôi phục database thì mức Trung bình (Đ8).
- Cảnh báo mới dùng khuôn bản tin chung của 06.19 và đi qua outbox.

### Quyền

| Việc | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| Xem lệnh, policy, tình trạng áp dụng, tệp cách ly | Có | Có | Có |
| Ra lệnh quét, huỷ lệnh, khôi phục tệp, gỡ ngoại lệ tệp | Có | Có | Không |
| Sửa nhóm, policy; chuyển Máy | Có | Không | Không |
| Huỷ đăng ký, lấy mã gỡ, cấp lại bí mật | Có | Không | Không |

Tên hành động ở 06.23 mục 1.2. Mọi thao tác ghi có kiểm toán trong cùng giao dịch.

Sửa cây nhóm và policy cần tài khoản có phạm vi toàn bộ. Chuyển Máy cần có cả nhóm cũ lẫn nhóm mới (LLD 9.3 Đ13).

### Agent giả lập

- Hiện mỗi lần gửi thì Agent giả lập chờ đúng một trả lời. Phase 4 cần nó luôn nghe frame gửi xuống trong khi vẫn gửi dữ liệu, giữ phiên lâu dài.
- Nó lưu lệnh đã nhận, policy đã áp dụng, khu cách ly giả và bí mật vào tệp trạng thái, để thử được khởi động lại giữa chừng.
- Nó đóng được các vai lỗi: bản cũ không khai hỗ trợ, báo lỗi một mục policy, dừng giữa lúc quét, khôi phục thất bại, lùi đồng hồ khi gỡ.

## Testing Decisions

**Thế nào là test tốt.** Test quan sát hành vi qua interface công khai: frame mà Agent nhận, phản hồi API, bản tin trên bus, nội dung Web Console. Không đọc bảng nội bộ khi interface cho thấy được. Đồng hồ được tiêm vào, không `sleep` dài. PostgreSQL, Redpanda, Vector và ClickHouse là bản thật theo phiên bản ghim.

**Seam kiểm thử** (seam là chỗ test chạm vào hệ thống). **Đã chốt** (người dùng, 25/12/2026). Dùng lại hai seam đang có, không thêm seam mới.

1. **Biên lab: Agent giả lập vào, API Gateway và Web Console ra.** Seam chính, mọi ca nghiệm thu đi qua đây. Tiền lệ: `lab-smoke`, `lab-console`, `lab-upgrade`, `lab-load`.
2. **Biên phiên Agent: frame gRPC một đầu, gRPC quản trị đầu kia.** Agent Gateway và Agent Management thật với PostgreSQL và Redpanda thật. Dùng khi cần điều khiển đồng hồ hoặc dừng đúng một thời điểm: hết hạn, giết tiến trình giữa hai bước, mất thông báo, bản tin tới ngược thứ tự. Tiền lệ: test tích hợp về thay phiên, thu hồi, cấp bí mật mã gỡ và thông báo gửi xuống.

Quy tắc thuần có unit test riêng: tính policy đích, kiểm cây nhóm, kiểm đường dẫn loại trừ, tạo và kiểm mã gỡ (có fuzz), chuyển trạng thái lệnh.

**Ca bắt buộc**

| Đợt | Ca | Dấu hiệu đạt |
| --- | --- | --- |
| 1 | Bấm quét trên KT-05 đang online | Agent nhận trong 5 giây (p95), Console hiện số tệp và số phát hiện |
| 1 | Máy tắt, tạo lệnh hạn 1 giờ, bật lại sau 30 phút và sau 2 giờ | Lần đầu chạy, lần sau Hết hạn và không chạy |
| 1 | Giết Agent giả lập, Gateway, Agent Management ở từng bước từ lúc gửi tới lúc có kết quả | Đúng một lần quét, trạng thái cuối đúng |
| 1 | Bỏ thông báo trên `agent.downlink` | Agent vẫn nhận trong 90 giây |
| 1 | Huỷ đúng lúc Gateway đang lấy lệnh | Hoặc huỷ thành công và Agent không nhận, hoặc báo không huỷ kịp; không có trường hợp thứ ba |
| 1 | Chọn 100 Máy, có Máy bản cũ và Máy đang quét | Mỗi Máy một kết quả, các Máy hợp lệ đều có lệnh |
| 1 | Agent bản cũ nối vào server mới | Gửi sự kiện như trước, không nhận frame lạ |
| 1 | Khôi phục database Agent Management về trước lúc tạo lệnh | Lệnh đã chạy không chạy lại, lệnh tạo sau khôi phục chạy bình thường |
| 2 | Agent tắt qua hai lần đổi policy | Nối lại nhận thẳng bản mới nhất |
| 2 | Đổi policy nhóm gốc với 100 Agent online, hai Gateway | Mọi Agent báo đã áp dụng trong 60 giây |
| 2 | Khoá mục ở nhóm cha khi hai nhóm con đang ghi đè | Console liệt kê hai nhóm; sau khi khoá, Máy của chúng nhận giá trị của cha |
| 2 | Hai Administrator cùng dời nhóm sao cho tạo vòng | Một thao tác bị từ chối, cây vẫn hợp lệ |
| 2 | Chuyển Máy sang nhóm khác khi còn bản ghi giữ chỗ | Bản ghi cũ giữ nhóm cũ, policy theo nhóm mới |
| 2 | Máy tắt qua ba kỳ lịch quét | Chạy một lần khi bật lại |
| 2 | Khôi phục database Agent Management về trước lần lưu policy gần nhất | Agent đang giữ bản mới hơn về đúng policy của bản sao |
| 3 | Agent báo lỗi một trong ba mục (chuyển từ Đợt 2, vì Đợt 2 chỉ có lịch quét) | Hai mục kia lên bản mới, Console chỉ ra mục lỗi |
| 3 | Loại trừ `C:\`, `C:\*`, đường dẫn tương đối | Bị từ chối, policy giữ nguyên |
| 3 | Khôi phục tệp rồi quét lại | Tệp còn nguyên; Máy khác cùng nhóm vẫn cách ly tệp đó |
| 3 | Khôi phục thất bại | Tệp vẫn trong danh sách, ngoại lệ bị gỡ |
| 3 | Bỏ một sự kiện cách ly rồi gửi bản kê | Danh sách đúng lại |
| 4 | Huỷ đăng ký khi Máy tắt, rồi nối lại | Bị từ chối, Agent dọn chứng chỉ và giữ bí mật mã gỡ |
| 4 | Huỷ đăng ký khi kiểm toán hỏng; thu hồi khẩn cấp khi kiểm toán hỏng | Lần đầu không thực hiện, lần sau thực hiện và có bằng chứng dự phòng |
| 4 | Mã gỡ hết hạn, mã của Agent khác, mã bị sửa giờ | Agent từ chối cả ba |
| 4 | Lùi đồng hồ Máy, dùng mã đã hết hạn khi còn mạng | Gỡ được, SOC có cảnh báo mức Cao |
| 4 | Tìm bí mật và mã gỡ trong log, bus, kiểm toán | Không có |
| 1–4 | Read-only và SOC Analyst gọi thẳng API ngoài quyền | Bị từ chối, có bản ghi kiểm toán |
| 4 | Nâng cấp lab cuối Phase 3 có dữ liệu | Nhóm nằm dưới nhóm gốc, không Máy nào đổi hành vi, luật và cảnh báo vẫn chạy |

**Phân bổ.** `make check-fast` chạy unit test. `make test` chạy seam 2. `lab-smoke` có ca quét, policy và huỷ đăng ký; `lab-console` có các trang mới; `lab-upgrade` có nâng cấp từ cuối Phase 3. `lab-load` có bài đổi policy cho 100 Agent, chạy riêng.

## Out of Scope

- Cô lập máy, diệt tiến trình, cách ly một tệp theo yêu cầu từ xa (Q1).
- Quét theo đường dẫn; dừng một lần quét đang chạy; quét cả nhóm bằng một lệnh (Q10, Q12, Q13).
- Bước nháp và phê duyệt cho policy (Q14).
- Cảnh báo khi Máy lệch policy (Q18).
- Phiên bản Agent đích, lịch cập nhật chữ ký, `PackageNotice` (Phase 6).
- Gán phạm vi nhóm cho người dùng trên Console; nhãn cho Máy.
- Giấy phép và bật tắt tính năng theo gói (Q5).
- EDR Agent Windows thật và phần thực thi trên Windows.

## Further Notes

- **Đã có trên `main`:** thông báo `agent.downlink` và vòng đối chiếu phiên; cấp và xác nhận bí mật mã gỡ; trạng thái `unenrolled`, `uninstalled` trong lược đồ và Console, chưa đường nào ghi; dải số trường 10–19 trong frame; `last_command_seq` và phiên bản từng mục policy trong `Hello`, chưa ai dùng.
- **LLD cần viết**, mỗi đợt một bản, đề xuất của người viết: Đợt 1 mở LLD luồng 9.3 với phần lệnh (đã duyệt); Đợt 2 thêm phần nhóm và policy vào cùng tài liệu (đã duyệt); Đợt 3 là LLD luồng 9.4 (đã duyệt); Đợt 4 là LLD luồng 9.7 (đã duyệt).
- **Để LLD chốt:** (a) `last_command_seq` trong `Hello` có còn cần khi Agent bỏ trùng theo ID lệnh không: sau khi khôi phục database, dãy số của server có thể thấp hơn số Agent đã thấy, nên không dựa vào nó để bỏ trùng. **Đã chốt** (người dùng, 25/12/2026, [LLD 9.3 mục 1.2](../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#12-các-điểm-duyệt-cùng-lld) Đ2): không dùng nữa. (b) Phiên bản của policy đích phụ thuộc nhiều nhóm, mà `PolicySectionVersion` chỉ có một số. **Đã chốt** (người dùng, 25/12/2026, [LLD 9.3 mục 17.2](../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#172-các-điểm-duyệt-cùng-phần-này) Đ11): phiên bản là SHA-256 của nội dung; `policy_versions` trong `Hello` không dùng nữa. (c) Cỡ bản kê cách ly so với trần 256 KiB của một bản ghi. **Đã chốt** (người dùng, 26/12/2026, [LLD 9.4 mục 5.2](../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#52-bản-kê)): chia thành phần 200 KiB, mỗi phần kể đủ một khoảng mã; mất một phần thì chỉ khoảng đó đứng yên tới bản kê sau. (d) Độ dài mã gỡ để người ta gõ tay được. **Đã chốt** (người dùng, 26/12/2026, [LLD 9.7 mục 4](../../docs/06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md#4-mã-gỡ)): 16 ký tự.
- **Khôi phục PostgreSQL của Agent Management** giờ còn ảnh hưởng lệnh, policy và mã gỡ đã cấp. LLD của từng đợt phải nói rõ phần của mình trong quy trình bảo trì hiện có. Phần lệnh ở [LLD 9.3 mục 10.3](../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#103-khôi-phục-database). Phần nhóm và policy ở [mục 27.3](../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#273-khôi-phục-database): không thêm bước nào, mọi Máy về nhóm và policy của bản sao, thay đổi sau lúc sao lưu phải làm lại tay (Đ17).
- **Merge** (Q9): ticket gộp vào nhánh `phase4/dot-N`, CI chạy trên PR nháp, người dùng xem PR cuối đợt rồi mới vào `main`.
- Hợp đồng với Agent là hợp đồng lab. Khi có EDR Agent thật phải đối chiếu lại, nhất là cách kiểm mã gỡ và cách ghi ID lệnh trước khi chạy.
- Khi hoàn thành phase, viết `docs/phase/04-…` theo hướng dẫn phase guide và thêm liên kết vào README.
