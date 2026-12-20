# Spec Phase 2 — Nhận, chuẩn hoá và lưu sự kiện

Status: ready-for-agent

**Phạm vi đã thống nhất ngày 19/12/2026** theo Q1–Q51 trong [kế hoạch triển khai, Phase 2, việc 2.1–2.4](../../docs/04-ke-hoach-trien-khai-backend-va-console.md) và ba vòng review bộ LLD Phase 2. Số Q bên dưới là câu hỏi của Phase 2, không trùng nghĩa với Q cùng số của Phase 1. Dùng [thuật ngữ EDR Server](../../GLOSSARY.md).

**Thiết kế nguồn.** [04.3 v0.11](../../docs/03-kien-truc-backend-ban-01-04.html) mục 8.1, 9.1, 9.4, 9.9, 11–12, 16 và 18; [06.1](../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) cho phiên, mốc nhận, giữ chỗ và khôi phục; [06.4](../../docs/06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) cho envelope, định danh, OCSF, ClickHouse và hợp đồng đọc; [06.23](../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) cho tuyến API, quyền và kiểm toán; [LLD 9.1](../../docs/06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md) cho Vector, hành vi khi lỗi, Web Console và ca kiểm chứng; [ADR 0010](../../docs/adr/0010-agent-management-so-huu-moc-nhan.md) và [ADR 0011](../../docs/adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md). Khi spec và LLD lệch nhau, LLD là nguồn chi tiết; sửa spec cho khớp.

## Problem Statement

Sau Phase 1, KT-05 đã đăng ký, mở phiên mTLS và gửi lô cho Agent Gateway. Gateway trả `Ack` nhưng dữ liệu không đi đâu tiếp: không có bus sự kiện, không chuẩn hoá, không kho, không tra cứu. SOC Analyst không xem được ba lần đăng nhập thất bại vừa xảy ra trên KT-05, và không ai biết dữ liệu đang tắc ở chặng nào.

Mốc nhận hiện nằm trong database của Gateway, tách khỏi phiên ở Agent Management. Hai Gateway thay phiên xen kẽ có thể để phiên cũ xác nhận dữ liệu. Nếu Gateway xác nhận trước khi dữ liệu bền trên bus, Agent xoá bản ghi và dữ liệu mất hẳn. Nếu Agent gửi lại sau khi Máy đổi nhóm hoặc đổi tên, cùng một sự kiện có thể mang nhóm mới và lộ cho nhóm khác. Khi hàng đợi Agent đầy, khi Agent tạo hàng đợi mới, khi Máy khôi phục ảnh đĩa cũ hay khi PostgreSQL được khôi phục, server cần phân biệt dữ liệu đã bỏ, dữ liệu cần đối soát và dữ liệu không được nhận lại.

## Solution

Agent giả lập gửi lô theo luồng; Agent Management giữ chỗ từng bản ghi cùng nhóm, tên Máy và giờ nhận lần đầu; Agent Gateway ghi lô lên Redpanda và chỉ trả `Ack` sau khi broker xác nhận đủ và Agent Management dời mốc trong cùng giao dịch kiểm phiên. Vector chuẩn hoá từng bản ghi sang OCSF v1.4.0, đưa bản ghi lỗi vào DLQ, rồi ghi ClickHouse. Event Search trả đúng một sự kiện logic cho mỗi định danh, theo nhóm lúc nhận, loại phần bị chặn sau khôi phục và dòng đã hết hạn lưu.

Trên Web Console, chi tiết **Máy** hiện lần thấy cuối, lần nhận sự kiện cuối, lần ghi kho cuối và các khoảng thiếu dữ liệu. Nút **Xem sự kiện** mở trang **Sự kiện** đã lọc theo bản cài. Trang **Tình trạng thu thập** cho biết tồn đọng, lỗi và trạng thái từng chặng. Mốc 2A hoàn thành đường đi của ba lần đăng nhập thất bại trên KT-05, gồm gửi lại, loại trùng và phục hồi. Mốc 2B thêm các loại telemetry, cảnh báo tại máy, thông tin Máy, lịch sử bảo vệ, hàng đợi đầy và thử tải. Phase 2 chỉ kết thúc khi nghiệm thu cả hai mốc (Q1).

## User Stories

### Nhận và xác nhận dữ liệu

1. Là SOC Analyst, tôi muốn ba lần đăng nhập thất bại trên KT-05 tra được ở Web Console sau khi Agent nhận `Ack`, để điều tra ngay hoạt động đáng ngờ.
2. Là người vận hành, tôi muốn Agent chỉ được xoá bản ghi khi server đã lưu bền trên bus, để sự cố Gateway hay broker không làm mất dữ liệu đã xác nhận.
3. Là người vận hành, tôi muốn broker dừng thì Agent giữ lô và nhận `RETRY_LATER` kèm thời gian chờ, để dữ liệu chờ ở Máy thay vì mất.
4. Là người vận hành, tôi muốn phiên bị thay thế không thể xác nhận dữ liệu nữa, kể cả khi lô đã lên bus, để hai Gateway không dời mốc chồng nhau.
5. Là người vận hành, tôi muốn mất phản hồi xác nhận thì phiên đóng và Agent đối chiếu lại mốc khi nối lại, để không gửi trùng phần đã xác nhận cũng không bỏ sót phần chưa xác nhận.
6. Là người vận hành, tôi muốn lô vượt 256 bản ghi hoặc 256 KiB payload bị từ chối trước khi giải mã, để một Agent lỗi không làm quá tải Gateway.
7. Là đội Agent, tôi muốn bản ghi đơn quá 256 KiB bị từ chối ngay tại Agent trước khi cấp số, để không tạo khoảng trống số thứ tự.
8. Là người vận hành, tôi muốn mỗi Agent gửi bù tối đa 100 bản ghi mỗi giây và mỗi Gateway xử lý tối đa 64 lô cùng lúc, để một nhóm Máy nối lại đồng loạt không chặn các Máy khác.
9. Là người vận hành, tôi muốn heartbeat và quản lý phiên vẫn chạy khi Gateway hết chỗ nhận lô, để Máy không bị coi là offline vì quá tải.

### Gửi lại và loại trùng

10. Là SOC Analyst, tôi muốn mỗi sự kiện chỉ hiện một lần dù Agent gửi lại hoặc kho ghi trùng, để số đếm lần đăng nhập sai là đúng.
11. Là đội Agent, tôi muốn được ghép lô khác khi gửi lại miễn giữ nguyên số và nội dung từng bản ghi, để Agent linh hoạt khi nối lại.
12. Là SOC Analyst, tôi muốn sự kiện giữ nhóm, tên Máy và giờ nhận của lần nhận đầu, kể cả khi Máy đổi nhóm hay đổi tên trước lúc gửi lại, để quyền xem và ngữ cảnh điều tra không đổi theo thời gian.
13. Là người vận hành, tôi muốn bản ghi đang giữ chỗ mà đổi nội dung thì cả lô bị từ chối với `SEQ_CONFLICT` trước khi ghi bus, để không có hai nội dung khác nhau cùng một định danh.
14. Là SOC Analyst, tôi muốn một sự kiện không bao giờ hiện ở hai nhóm, kể cả khi kho có bản sao mang nhóm khác, để phân quyền theo nhóm không bị lộ.

### Hàng đợi, khoảng mất và đổi hàng đợi

15. Là SOC Analyst, tôi muốn thấy khoảng dữ liệu Agent đã bỏ vì hàng đợi đầy, gồm thời điểm, luồng, số bản ghi và lý do, để biết giai đoạn nào không có dữ liệu.
16. Là đội Agent, tôi muốn hàng đợi đầy thì bỏ telemetry cũ nhất trước và giữ cảnh báo tại máy cùng lịch sử bảo vệ, để dữ liệu quan trọng nhất còn lại.
17. Là người vận hành, tôi muốn Agent khai báo khoảng đã bỏ và server dời mốc qua khoảng đó, để luồng không kẹt ở `SEQ_GAP`.
18. Là SOC Analyst, tôi muốn phân biệt “dữ liệu đã bị bỏ”, “tạo lại hàng đợi, số mất chưa biết” và “cần đối soát vì dữ liệu có thể còn trong kho”, để đánh giá đúng mức độ thiếu dữ liệu.
19. Là người vận hành, tôi muốn Agent tạo lại hàng đợi thì bản ghi mới có định danh khác bản ghi cũ cùng số, để không bị loại trùng nhầm.
20. Là SOC Analyst, tôi muốn server từ chối hàng đợi đã nghỉ, kể cả khi Máy khôi phục ảnh đĩa cũ, để bản ghi đã lên bus với nhóm cũ không bị nhận lại với nhóm mới.
21. Là đội Agent, tôi muốn biết rõ lý do đóng phiên `QUEUE_EPOCH_RETIRED` và lịch nối lại sau đó, để Agent tạo hàng đợi mới mà không tranh nhau với bản sao ảnh đĩa.

### Khôi phục PostgreSQL

22. Là người vận hành, tôi muốn sau khi khôi phục PostgreSQL, server chặn nhận lại và tra cứu phần có thể đã mất thông tin lúc nhận, để không gán nhóm hiện tại cho dữ liệu cũ.
23. Là người vận hành, tôi muốn quy trình khôi phục trong lab là bảo trì có kế hoạch với lệnh phục hồi chạy khi dịch vụ đã dừng, để phạm vi chặn được lập trước khi nhận dữ liệu.
24. Là người vận hành, tôi muốn phạm vi chặn chỉ tới số lớn nhất còn trên bus, DLQ hoặc ClickHouse, để không ẩn lịch sử đã xác nhận và không chặn dữ liệu mới.
25. Là người vận hành, tôi muốn phần thiếu bằng chứng giữ chặn qua khởi động lại và hiện ở số đo vận hành, để không ai vô tình mở dữ liệu chưa xác minh.
26. Là người vận hành, tôi muốn mốc server lùi so với mốc Agent báo thì server ghi khoảng cần đối soát và nhận tiếp từ mốc Agent, để Agent không gửi lại dữ liệu đã xoá.

### Chuẩn hoá và DLQ

27. Là SOC Analyst, tôi muốn sự kiện theo OCSF v1.4.0 với trường riêng dưới `edr.*`, để luật và tra cứu dùng chung một lược đồ.
28. Là người vận hành, tôi muốn một bản ghi sai trong lô không chặn các bản ghi hợp lệ, để lỗi ánh xạ không làm tắc luồng.
29. Là người vận hành, tôi muốn bản ghi lỗi trong DLQ giữ đủ nội dung, toạ độ nguồn và thông tin dựng lại định danh, nhóm, tên Máy và giờ nhận, để phát lại đúng sau khi sửa ánh xạ, kể cả khi topic nguồn đã hết hạn.
30. Là người vận hành, tôi muốn công cụ dòng lệnh thống kê, xem từng lỗi, chạy thử và phát lại có kiểm toán, để xử lý DLQ mà không tự phát lại vòng lặp.
31. Là người vận hành, tôi muốn offset nguồn không bao giờ được xác nhận qua bản ghi chưa tới đích bền, để không mất dữ liệu ở giữa pipeline.
32. Là SOC Analyst, tôi muốn sự kiện tạo tác vụ theo lịch tách người tạo khỏi tài khoản chạy, để điều tra đúng người chịu trách nhiệm.

### Ghi kho và thời hạn lưu

33. Là người vận hành, tôi muốn ClickHouse dừng thì Event sink chờ và ghi tiếp khi kho trở lại, không bỏ dữ liệu, để sự cố kho trong thời hạn lưu bus không mất sự kiện.
34. Là người vận hành, tôi muốn ClickHouse từ chối vì sai schema hoặc thiếu quyền thì partition dừng và báo lỗi, để sửa cấu hình rồi đọc tiếp mà không đẩy dữ liệu hợp lệ vào DLQ.
35. Là người vận hành, tôi muốn telemetry giữ 7 ngày, lịch sử bảo vệ và cảnh báo tại máy giữ 90 ngày, tính từ giờ nhận lần đầu, để phát lại không kéo dài thời hạn.
36. Là SOC Analyst, tôi muốn dòng đã hết hạn không hiện nữa dù chưa bị dọn vật lý, để kết quả tra cứu đúng chính sách lưu.

### Tra cứu sự kiện

37. Là SOC Analyst, tôi muốn mở **Xem sự kiện** từ chi tiết Máy với đúng bản cài đã chọn, để không lẫn dữ liệu của bản cài trước.
38. Là SOC Analyst, tôi muốn lọc theo Máy, bản cài, loại dữ liệu và khoảng giờ, mặc định 24 giờ theo giờ phát sinh, để tìm nhanh hoạt động gần đây.
39. Là SOC Analyst, tôi muốn chuyển sang lọc theo giờ nhận, để thấy dữ liệu cũ vừa được gửi bù.
40. Là SOC Analyst, tôi muốn thấy giờ phát sinh, giờ nhận và giờ ghi kho cùng tên Máy lúc nhận, để phân biệt gửi bù với chậm ghi.
41. Là SOC Analyst, tôi muốn xem JSON OCSF đã chuẩn hoá của một sự kiện, kể cả khi mở trực tiếp bằng ID, để xem đủ trường khi điều tra.
42. Là SOC Analyst, tôi muốn phân trang ổn định khi nhiều sự kiện cùng giờ, để không sót hay lặp dòng giữa các trang.
43. Là SOC Analyst, tôi muốn biết lý do khi truy vấn vượt 30 ngày, 30 giây hay giới hạn đồng thời, để thu hẹp phạm vi hoặc thử lại.
44. Là SOC Analyst, tôi muốn phân biệt đang tải, không có kết quả, lỗi truy vấn và dữ liệu đến chậm, để không kết luận sai từ trang rỗng.
45. Là Administrator, tôi muốn khi bật kiểm toán, mọi lượt xem danh sách và chi tiết sự kiện được ghi trước khi trả dữ liệu, để truy vết ai đã xem gì.
46. Là người dùng giới hạn nhóm, tôi chỉ thấy sự kiện của nhóm lúc nhận được phép, kể cả khi biết ID, để quyền theo nhóm có hiệu lực ở mọi đường đọc.
47. Là người dùng Read-only, tôi xem được danh sách, chi tiết và Tình trạng thu thập nhưng không bao giờ đọc được protobuf gốc hay nội dung DLQ, để dữ liệu thô chỉ dành cho công cụ vận hành.

### Chi tiết Máy và Tình trạng thu thập

48. Là SOC Analyst, tôi muốn chi tiết Máy hiện lần thấy cuối, lần nhận sự kiện cuối và lần ghi kho cuối, để biết Máy còn kết nối nhưng dữ liệu đang tắc ở đâu.
49. Là SOC Analyst, tôi muốn heartbeat, khai báo khoảng hay khôi phục mốc không làm mới lần nhận sự kiện, để mốc này phản ánh dữ liệu thật.
50. Là SOC Analyst, tôi muốn kho dừng thì chỉ phần phụ thuộc kho báo lỗi, để vẫn xem được hồ sơ và tình trạng kết nối của Máy.
51. Là người vận hành, tôi muốn xem tồn đọng từng chặng theo đúng đơn vị của chặng, tuổi bản ghi chờ lâu nhất, số lỗi theo nguyên nhân và trạng thái ghi kho, để biết chặng nào đang chậm.
52. Là người vận hành, tôi muốn mỗi chặng ở một trong bốn trạng thái Bình thường, Chậm, Suy giảm, Chưa có số liệu theo ngưỡng cố định, để mọi người hiểu cùng một nghĩa.
53. Là người vận hành, tôi muốn Prometheus dừng thì chỉ màn hình số liệu báo “Chưa có số liệu”, còn nhận, ghi và tra cứu sự kiện vẫn chạy.
54. Là người dùng giới hạn nhóm, tôi chỉ nhận số liệu chặng Agent và khoảng thiếu của nhóm mình; số chung của bus, kho và DLQ bị bỏ khỏi phản hồi, để số tổng không tiết lộ dữ liệu ngoài phạm vi.

### Bảo mật, nâng cấp và thử tải

55. Là người vận hành, tôi muốn mọi kết nối tới Redpanda và ClickHouse dùng TLS và danh tính riêng của từng service với quyền tối thiểu, để một service bị chiếm không đọc hay ghi được topic và bảng khác.
56. Là người vận hành, tôi muốn nâng cấp lab từ Phase 1 lên Phase 2 chuyển mốc nhận sang Agent Management mà không mất hay ghi đè mốc đã tiến, kể cả khi chạy lại sau gián đoạn.
57. Là người vận hành, tôi muốn tin `Status` mới và tin kết nối Phase 1 cùng đi trên `agent.status` mà tin cũ không làm phiên đã đóng thành online.
58. Là Techlead, tôi muốn số đo thời gian `Ack`, độ trễ tới khi tra được, tốc độ bắt kịp và tài nguyên với 100 Agent, để quyết định ngân sách tài nguyên sản phẩm.
59. Là đội Agent, tôi muốn Agent giả lập thể hiện đúng hành vi hợp đồng (chia lô, thử lại, khai báo khoảng, hàng đợi đã nghỉ), để có bản tham chiếu khi làm EDR Agent thật.

## Implementation Decisions

### Ranh giới, quyền sở hữu và hợp đồng

- **Agent Management sở hữu mốc nhận** và phần giữ chỗ (Q3, ADR 0010). Gateway không giữ bản sao có quyền quyết định mốc. Mỗi lần giữ chỗ, dời mốc hay khai báo khoảng đều kiểm phiên hiện hành trong cùng giao dịch PostgreSQL, khoá theo thứ tự cố định ở 06.1.
- **Hợp đồng nội bộ qua mTLS** giữa Gateway và Agent Management: `OpenSession` nhận thêm epoch và mốc Agent báo, trả mốc từng luồng hoặc kết quả “hàng đợi đã nghỉ”; RPC mới `ReserveUplink`, `CommitUplink`, `DeclareGap` cho Gateway; `GetUplinkHolds` cho API Gateway. Thêm `QUEUE_EPOCH_RETIRED` vào lý do đóng phiên của hợp đồng Agent. Tên trường và số enum theo bảng “Thay đổi hợp đồng Phase 2 chờ duyệt” của 06.1; chỉ thêm, không đổi số đã có. Sinh lại mã từ hợp đồng và giữ khớp bản sao hợp đồng trong LLD.
- **Định danh bản ghi** là `(agent_id, queue_epoch, stream, record_seq)` (Q2). `event_id` tính theo công thức 06.4 mục 2 từ bộ này, không phụ thuộc cách chia lô.
- **Container mới `edr-event-search`** (Q7), có quy tắc ranh giới riêng trong linter theo ADR 0001. Prometheus nội bộ thêm vào Compose và bộ cài offline (Q9, Q18), không công bố cổng.

### 2.1 · Nhận lô và phát `Ack`

- Module nhận lô ở Agent Gateway giữ seam hiện có: vòng đọc stream đưa phiên đã xác thực và lô vào, nhận lại `Ack`, `Reject` hoặc lý do đóng phiên (Q12). Kiểm hai giới hạn trước khi giải mã, rồi phiên bản, số phần tử và khoảng số không tràn. Sai cấu trúc từ chối cả lô.
- Gateway tính fingerprint SHA-256 từng phần tử trên phiên bản payload nối byte gốc (06.1). Agent Management lưu fingerprint, nhóm, tên Máy và giờ nhận lần đầu cho từng bản ghi chưa xác nhận (Q11, Q41). Tên trống hoặc toàn khoảng trắng lưu là chuỗi rỗng, hiển thị “Chưa biết”.
- Ghi giữa hai giao dịch (Q10): giữ chỗ, ghi bus ngoài giao dịch với `acks=all`, rồi xác nhận. Mỗi khoảng liên tiếp cùng nhóm, tên Máy và giờ nhận thành một envelope riêng (Q5). Chỉ xác nhận khi broker nhận đủ mọi phần. Broker hết hạn chờ thì trả `RETRY_LATER`; mất phản hồi xác nhận thì đóng phiên với `SERVER_UNAVAILABLE`.
- Lược đồ PostgreSQL của Agent Management: bảng epoch theo Agent với ba trạng thái (hiện hành, đã nghỉ, chưa xác định sau khôi phục) và tối đa một epoch hiện hành; mốc theo luồng; giữ chỗ theo bản ghi chỉ cho epoch đang nằm trong mốc; khoảng mất ba loại (1 Agent khai báo, 2 đổi epoch, 3 mốc server lùi), loại nào cũng gắn phiên; phạm vi bị chặn sau khôi phục theo một epoch hoặc mọi epoch. DDL và chú thích chuẩn ở 06.1 mục “Tiến độ nhận PostgreSQL”.
- Đối chiếu mốc khi mở phiên theo bảng 06.1 mục “Mở phiên và đối chiếu mốc”, gồm Q6, Q13, Q49 và từ chối hàng đợi đã nghỉ trước khi thay phiên.
- Agent giả lập: chia lô ≤ 256 bản ghi và ≤ 256 KiB; từ chối bản ghi đơn quá lớn trước khi cấp số (Q47); thử lại từ 1 giây, gấp đôi, jitter ±20%, trần 60 giây, tôn trọng `retry_after_ms`, sau 10 lần thất bại nghỉ 5 phút (Q34); tín hiệu mạng phục hồi có thể đánh thức sớm nhưng vẫn có jitter (Q46); dừng luồng khi `SEQ_CONFLICT` hoặc `INVALID_BATCH`; nhận `QUEUE_EPOCH_RETIRED` thì tạo hàng đợi mới, đánh số từ 1 và nối lại theo lịch Q34.
- Nâng cấp từ Phase 1 (Q14): trong bảo trì, dừng mọi Gateway cũ, sao lưu, chép tiến độ sang Agent Management, đối chiếu từng Agent, luồng, epoch và mốc. Chạy lại không ghi đè mốc đã tiến; khác dữ liệu thì dừng nâng cấp. Không cấp quyền đọc chéo database (ADR 0002, ADR 0009).

### Khôi phục PostgreSQL (Q50, ADR 0011)

- Trong lab, khôi phục là bảo trì có kế hoạch: dừng Agent Gateway, Agent Management và Event Search trước khi restore. Lệnh phục hồi của Agent Management chạy khi dịch vụ còn dừng, bằng quyền phục hồi riêng.
- Lệnh phục hồi liệt kê epoch của từng Agent trong topic nguồn, DLQ và ClickHouse qua danh tính chỉ đọc riêng; epoch nhận muộn nhất mà bản sao không có thành “chưa xác định”, các epoch khác thành “đã nghỉ”. Với epoch hiện hành và chưa xác định, lập khoảng chặn từ mốc trong bản sao + 1 tới số lớn nhất còn thấy trong ba kho. Không đọc được kho cho một Agent thì chặn mọi epoch của Agent đó; không đọc được cả một kho thì chưa mở dịch vụ.
- Khi phục vụ: giữ chỗ, xác nhận và khai báo khoảng giao với phạm vi chặn thì rollback và trả `RETRY_LATER`; mỗi lượt đọc sự kiện lấy phạm vi chặn đầy đủ. Phạm vi chỉ được thu hẹp khi đang phục vụ, sau đối soát đủ bằng chứng. Phần thiếu bằng chứng giữ chặn; số khoảng đang chặn và tuổi khoảng lâu nhất là số đo vận hành.

### 2.2 · Chuẩn hoá bằng Vector

- Event normalize đọc `agent.events.raw` và `agent.scan` bằng consumer group ổn định, giải mã envelope bằng descriptor set sinh từ hợp đồng lab, tách phần tử, lấy `record_seq = first_seq + index`, ánh xạ sang OCSF v1.4.0 (Q43) và ghi `events.norm` với key `agent_id`. Cảnh báo tại máy dùng class 2004. `Status` không đi qua OCSF.
- Bản ghi lỗi đi DLQ theo nguồn, giữ byte phần tử lỗi, toạ độ nguồn, phiên bản, mã lỗi và thông tin dựng lại định danh, nhóm, tên Máy, giờ nhận (Q23–Q24). Envelope không giải mã được giữ nguyên byte với key `<topic>:<partition>:<offset>`. Không ghi nội dung vào log. Tên DLQ và Kafka key DLQ là đề xuất trong 06.4.
- Chỉ xác nhận offset nguồn khi mọi phần tử đã tới đích bền; DLQ ghi lỗi thì giữ offset.
- Công cụ dòng lệnh DLQ cho vận hành: thống kê, xem theo toạ độ, chạy thử, phát lại phạm vi đã chọn có kiểm toán, không tự phát lại.

### 2.3 · Ghi kho và Event Search

- Event sink đọc `events.norm`, kiểm từng bản ghi theo 06.4 ở bước trước sink và route bản sai sang DLQ, rồi INSERT đồng bộ vào bảng đầu vào ClickHouse bằng tài khoản chỉ ghi, với acknowledgements bật.
- **Thử lại của Event sink** (người dùng, 19/12/2026, sau review lần 3): giữ thử lại không giới hạn mặc định của Vector cho lỗi tạm thời của cả đích, ghi là ngoại lệ có chủ đích với quy tắc thử lại có giới hạn của CODING_STANDARDS; lỗi kéo dài hiện Suy giảm. 4xx (sai schema, thiếu quyền) là lỗi cấu hình: dừng partition (Q35). **Đổi (người dùng, 20/12/2026):** Vector chưa dừng được partition khi đích từ chối hẳn (#24543); xem gạch đầu dòng “Vector #24543” ở Further Notes.
- Lược đồ ClickHouse theo 06.4 mục 4: bảng đầu vào Null, materialized view sang bảng lịch sử sắp theo nhóm, giờ, Agent và ID; view đặt giờ ghi kho, mã lần ghi và hạn lưu tính từ giờ nhận lần đầu (telemetry 7 ngày, lịch sử bảo vệ và cảnh báo tại máy 90 ngày; Q16, Q27, Q36, Q51). TTL vật lý làm tròn lên giây.
- **Hợp đồng đọc** (Q4, 06.4 mục 5), áp cho danh sách, số đếm, chi tiết theo ID và lần ghi kho cuối, trước khi đếm và phân trang: (1) loại phạm vi bị chặn sau khôi phục; (2) loại dòng có hạn lưu không lớn hơn `now + maxClockSkew`, với `now` lấy từ đồng hồ tiêm vào Event Search và truyền làm tham số truy vấn; (3) tìm ID ứng viên; (4) với mỗi ID chọn lần ghi đầu theo `(received_at, ingest_time, ingest_attempt_id)` trên mọi nhóm rồi mới lọc nhóm. `maxClockSkew = 5s` là đề xuất chưa chốt (LLD 9.1 việc mở 4).
- API (06.23): `GET /api/v1/events` lọc theo bản cài, loại và khoảng giờ (giờ phát sinh hoặc giờ nhận), phân trang bằng cursor theo giờ đã chọn và `event_id`; `GET /api/v1/events/{event_id}` trả chi tiết và JSON đã lọc. API Gateway kiểm phiên, quyền và nhóm, gọi `GetUplinkHolds` mỗi lượt đọc; thiếu dấu hoàn tất hoặc lỗi thì 503. Giới hạn: 30 ngày, trang 50 (tối đa 200), 30 giây, 2 truy vấn đồng thời mỗi người và 8 toàn lab (Q25–Q26). Khi bật kiểm toán, ghi bằng chứng trước khi trả dữ liệu, lỗi ghi thì trả lỗi tạm thời (Q17). Ba vai trò xem được trong phạm vi nhóm; không vai trò nào đọc protobuf gốc hay DLQ (Q8).

### 2.4 · Hàng đợi đầy, khoảng mất và loại dữ liệu mới

- Agent giả lập giới hạn 64 MiB payload chờ gửi mỗi Agent, cảnh báo 80%, nghiêm trọng 95%; ca thử dùng 64 KiB (Q20). Đầy thì bỏ telemetry cũ nhất, giữ dữ liệu ưu tiên; chỉ còn dữ liệu ưu tiên thì từ chối bản ghi mới (Q21). Khoảng bỏ được ghi bền cùng giao dịch xoá và khai báo bằng `GapNotice` trước khi gửi phần còn lại.
- `DeclareGap` kiểm lý do, điểm đầu, điểm cuối và số lượng, ghi khoảng loại 1 và dời mốc cùng giao dịch; sai điểm đầu trả `INVALID_GAP` kèm số cần nhận.
- Mỗi luồng chỉ chờ xác nhận một lô hoặc một `GapNotice` tại một thời điểm; giới hạn gửi bù 100 bản ghi/giây mỗi Agent, 64 lô đồng thời mỗi Gateway, quá tải trả `RETRY_LATER` tối thiểu 1 giây (Q22).
- Thêm fixture, phiên bản payload và ánh xạ cho tiến trình, DLL, mạng, tệp, tạo dịch vụ Windows (7045), tác vụ theo lịch (4698, tách người tạo khỏi tài khoản chạy) và cảnh báo tại máy. Lịch sử bảo vệ gồm `ScanReport`, `QuarantineEvent`, `TamperEvent` trên `agent.scan` (Q42).
- Thông tin Máy qua `Status` trên `agent.status`, phân loại bằng hai header loại và phiên bản; thiếu cả hai là tin kết nối Phase 1. Nâng bên đọc trước bên phát (Q19).

### Web Console và Tình trạng thu thập (Q37–Q40)

- **Máy**: chi tiết bản cài hiện ba mốc (Agent Management trả lần thấy cuối và lần nhận sự kiện cuối, Event Search trả lần ghi kho cuối), khoảng thiếu dữ liệu ba loại và liên kết **Xem sự kiện**.
- **Sự kiện**: mở trực tiếp hoặc từ chi tiết Máy; bộ lọc, danh sách phân trang và chi tiết JSON như mục 2.3; tách trạng thái đang tải, rỗng, lỗi và chậm.
- **Tình trạng thu thập**: Prometheus thu 15 giây, giữ 7 ngày; Event Search chỉ chạy truy vấn định sẵn, từ chối PromQL từ trình duyệt; Console làm mới 30 giây khi tab hiển thị, tải nền không gia hạn phiên. Đơn vị theo chặng không cộng dồn. Bốn trạng thái và thứ tự xét theo LLD 9.1 mục 5.2; tuổi số đo chặng Agent tính từ giờ Agent Management nhận `Status`.
- Tài khoản giới hạn nhóm chỉ nhận chặng Agent và khoảng thiếu của nhóm mình (Q28).

### Kho và bảo mật trong lab (Q44–Q45)

- TLS và xác thực từng bên với Redpanda và ClickHouse, cổng giữ kín trong mạng lab. Mỗi service một danh tính Redpanda, quyền theo topic và consumer group, kể cả các đường Phase 1. ClickHouse có tài khoản riêng cho migration, ghi và đọc; công cụ đối soát khôi phục dùng tài khoản và danh tính chỉ đọc riêng, không vào consumer group.
- Topic và thời hạn: `agent.events.raw`, `agent.scan`, `events.norm` 72 giờ; `*.dlq` 7 ngày. Bảng quyền và cấu hình ở 06.4 mục 1.

## Testing Decisions

**Thế nào là test tốt.** Test chỉ quan sát hành vi qua interface công khai: bản tin Agent nhận được, envelope trên bus, phản hồi API, nội dung Web Console, offset đã commit đọc từ broker. Không đọc bảng nội bộ để chứng minh hành vi khi interface cho thấy được (thay việc đọc mốc trực tiếp bằng `HelloResult` và dữ liệu trên bus). Thời gian dùng đồng hồ tiêm vào, không `sleep` dài. Dùng PostgreSQL, Redpanda, Vector và ClickHouse thật theo phiên bản ghim; Compose dùng project tạm và cổng riêng, không đụng lab làm việc.

**Seam kiểm thử** (ưu tiên seam có sẵn, ít seam nhất; người dùng đồng ý ngày 20/12/2026):

1. **Biên lab: Agent giả lập vào, API Gateway và Web Console ra.** Đây là seam chính: KT-05 gửi qua mTLS, kết quả quan sát ở `GET /api/v1/events`, chi tiết Máy và Tình trạng thu thập. Dùng cho mọi ca nghiệm thu đầu-cuối, gồm loại trùng, nhóm lúc nhận, TTL, khôi phục và hàng đợi đã nghỉ. Tiền lệ: bộ Playwright Phase 1 và smoke test của lab.
2. **Biên uplink: Agent giả lập ↔ Agent Gateway qua gRPC mTLS, quan sát thêm envelope trên `agent.events.raw`.** Dùng khi cần điều khiển thời điểm lỗi mà seam 1 không chạm tới: broker dừng trước hoặc sau khi nhận, mất phản hồi xác nhận, hai Gateway thay phiên giữa giữ chỗ và xác nhận, giới hạn lô, `SEQ_CONFLICT`, `SEQ_GAP`, `INVALID_GAP`, đổi epoch, lệnh phục hồi. Tiền lệ: bộ test tích hợp hiện có dựng lab trong tiến trình với PostgreSQL thật và Agent giả lập. Seam mới duy nhất đề xuất là adapter ghi bus thay được trong Gateway, để dừng đúng trước hoặc sau khi broker xác nhận; test tích hợp vẫn đọc lại key và envelope từ Redpanda thật.
3. **Biên đọc của Event Search trên ClickHouse thật, với đồng hồ và phạm vi chặn truyền vào.** Dùng cho tổ hợp hạn lưu, dung sai lệch giờ, phạm vi chặn, bản sao khác nhóm và phân trang, vốn khó dựng qua seam 1. Ca mẫu đã chạy được ở 06.4 mục 6.

Các quy tắc thuần (công thức `event_id` với fixture vàng, phân loại bốn trạng thái theo ngưỡng, tính fingerprint) có unit test riêng trong module sở hữu.

**Phân bổ (Q48).** `make check` thêm unit, hợp đồng và tích hợp Phase 2, đưa `lab-events` vào cùng các bài Console và nâng cấp. `make lab-events` (mới): KT-05, mất `Ack`, chia lại lô, DLQ, phục hồi kho, hàng đợi đã nghỉ, hai ca khôi phục PostgreSQL, TTL lịch sử bảo vệ. `make lab-console`: giữ 12 ca Phase 1, thêm ca Phase 2. `make lab-upgrade`: thêm Phase 1 lên 2 có dữ liệu, chuyển mốc, bật TLS và phân quyền. `make lab-load` (mới): ba bài thử tải, chạy riêng trước nghiệm thu 2B.

**Ca bắt buộc.** Danh sách đầy đủ nằm ở mục “Nghiệm thu Phase 2” của kế hoạch, mục 4 của kế hoạch, ca kiểm thử của 06.1, 06.4 mục 6 và LLD 9.1 mục 6. Các ca dễ bị bỏ sót:

| Ca | Dấu hiệu đạt |
| --- | --- |
| KT-05 gửi 1–41, ba lần đăng nhập sai 42–44, sáu sự kiện khác 45–50; phát lại qua nửa đêm UTC | Đúng ba lần sai trong chín sự kiện của dải 42–50, ID khớp fixture, phân trang ổn định khi trùng giờ. |
| Giữ chỗ 42–44, xác nhận 43, Máy đổi tên và nhóm, gửi lại 44–50 | 44 mang nhóm và tên cũ, 45–50 mang nhóm và tên mới, hai envelope riêng. |
| Offset 100 và 102 thành công, 101 lỗi (ClickHouse 4xx, DLQ bị từ chối) | Offset commit kế tiếp không vượt 101. Không đạt thì chưa nghiệm thu (Q15, Vector #24543). **Đổi (người dùng, 20/12/2026):** Vector 0.54–0.64 vẫn commit vượt 101 (ticket 06 đo được). Nghiệm thu thay bằng: lỗi 101 được cảnh báo kèm toạ độ, lùi offset consumer group về 101 bằng công cụ vận hành thì 101 được xử lý lại và tra cứu thấy đúng một lần (ticket 21). |
| ClickHouse dừng lâu rồi trở lại trong thời hạn lưu bus | Event sink ghi đủ mà không cần khởi động lại, Tình trạng thu thập qua Suy giảm rồi về Bình thường. |
| Ảnh đĩa gửi lại hàng đợi A đã nghỉ với mốc 43 và 30 sau khi Máy đổi nhóm | `QUEUE_EPOCH_RETIRED`, không có chỗ giữ mới, 44 chỉ thấy ở nhóm gốc, simulator tạo hàng đợi mới. |
| Khôi phục bản sao có mốc 43 khi kho có 44–47 | Phạm vi chặn lập trước khi mở dịch vụ; gửi lại 44 nhận `RETRY_LATER`; không nhóm nào thấy 44–47; thiếu bằng chứng thì giữ chặn qua khởi động lại. |
| Hai bản sao của 44 khác nhóm trong cùng một khối INSERT | Nhóm có giờ nhận sớm hơn luôn thấy 44, nhóm kia không lần nào thấy. |
| Telemetry nhận 8 ngày trước được phát lại | Đếm, danh sách, lần ghi kho cuối và chi tiết đều loại dòng; ẩn tại `expires_at − maxClockSkew`. |
| Bật kiểm toán, gây lỗi ghi kiểm toán | Danh sách và chi tiết không trả dữ liệu. |
| Dừng Prometheus | “Chưa có số liệu”, vẫn gửi và tra được sự kiện mới. |

**Thử tải 2B (Q30–Q33).** 100 Agent, 2 sự kiện/giây mỗi Agent: tải đều 15 phút; ngắt mạng 99 Agent 5 phút; dừng ClickHouse 5 phút. Ngưỡng: `Ack` p95 ≤ 500 ms, p99 ≤ 2 giây; phát sinh tới tra được p95 ≤ 10 giây; trang 50 dòng trong 24 giờ p95 ≤ 3 giây; bắt kịp trong 5 phút; Máy gửi đều nhận hai `Ack` liên tiếp cách nhau tối đa 5 giây; không mất sự kiện hợp lệ khi còn dung lượng.

## Out of Scope

- Detection engine, luật theo lịch, IoC và đối chiếu lùi (Phase 3). Các đường đọc Phase 3 phải dùng cùng hợp đồng đọc (06.4 việc mở 11).
- Ngôn ngữ pipe, tác vụ xuất và cây tiến trình (việc 3.3); chuyển sự kiện can thiệp thành cảnh báo (việc 3.4).
- Agent Management đọc `agent.scan`, danh sách tệp đang cách ly, lần quét gần nhất và sự kiện gỡ cài đặt (Phase 4).
- Phát hiện restore tự động, cờ bảo trì ngoài PostgreSQL, chụp bằng chứng trước khi topic nguồn hết hạn và cách ly phần thiếu bằng chứng (Phase 7, ADR 0011).
- Giám sát toàn hệ thống, phát cảnh báo vận hành, Grafana và Alertmanager (Phase 7).
- Thời hạn lưu theo gói EPP/EDR cho sản phẩm (04.3 mục 12.2, 06.4 việc mở 1); lab chỉ dùng thời hạn Q16, Q27, Q36, Q51.
- EDR Agent Windows thật và hợp đồng sản phẩm với đội Agent; nhánh SIEM; LLD đóng gói M1.

## Further Notes

- **Duyệt LLD trước khi viết mã.** 04.3 mục 18 yêu cầu Techlead duyệt LLD trước khi code. 06.1, 06.4, 06.23 (phần Phase 2) và LLD 9.1 đang ghi “chờ Techlead duyệt”. Spec gắn `ready-for-agent` theo yêu cầu của người dùng ngày 19/12/2026; ghi lại xác nhận duyệt ở đây trước khi chạy ticket đầu tiên. **20/12/2026:** người dùng yêu cầu bắt đầu triển khai theo spec này (lệnh `/implement-spec`), trên nhánh tích hợp `phase2/integration`. **Đã chốt (người dùng, 20/12/2026): Techlead đã duyệt bộ LLD Phase 2** (06.1, 06.4, 06.23 phần Phase 2, LLD 9.1). Các dòng “chờ Techlead duyệt” trong LLD đã sửa theo ở lượt sửa cuối (20/12/2026). Mục đề xuất chưa chốt nêu ở gạch đầu dòng sau vẫn mở cho tới khi được chốt riêng.
- **Đề xuất còn mở, triển khai theo bản nháp và đánh dấu khi chốt:** tên trường và số enum của hợp đồng Phase 2 (06.1 việc mở 15); `maxClockSkew = 5s` (LLD 9.1 việc mở 4); tên DLQ, Kafka key DLQ và cấu hình topic (06.4 việc mở 9); ánh xạ ngoài Authentication (06.4 việc mở 10); nguồn số đo của Tình trạng thu thập (LLD 9.1 việc mở 6); nơi thu số liệu vận hành (LLD 9.1 việc mở 2).
- **Vector #24543. Đã chốt (người dùng, 20/12/2026): chấp nhận có kiểm soát.** Ticket 06 đo được Vector 0.54 (và 0.64) vẫn commit offset vượt bản ghi mà đích từ chối hẳn (DLQ từ chối, ClickHouse 4xx), trái Q15/Q35. Giữ Vector cho Event normalize và Event sink. Bù bằng: chặn nguyên nhân cấu hình (kích thước tối đa của DLQ và đích không nhỏ hơn nguồn; kiểm topic, ACL, schema khi khởi động và trong smoke); cảnh báo ngay khi có bản ghi bị từ chối, kèm topic, partition, offset; công cụ vận hành lùi offset consumer group về bản ghi bị từ chối, có kiểm toán, để xử lý lại trong hạn giữ của topic nguồn (72 giờ). Bản ghi xử lý lại trùng `event_id` được loại trùng khi đọc (06.4 mục 5). Q15 đổi từ “không commit vượt” thành “không mất im lặng: phát hiện và xử lý lại được”. Theo dõi bản sửa upstream để nâng Vector và bỏ phần bù. Phương án đã loại: vá và build Vector từ mã nguồn (giữ bản vá riêng); viết lại Event normalize, Event sink bằng Go (đổi 04.3). Việc làm ở [ticket 21](issues/21-kiem-soat-vector-24543.md).
- **Vector #24543. Chốt bổ sung (người dùng, 20/12/2026): “Giữ tọa độ chính xác, cho phép vá nhỏ Vector ở bước xác nhận Kafka”.** Quyết định loại bản vá riêng ở trên được thay thế trong phạm vi bước xác nhận của Kafka source trên phiên bản ghim Vector 0.54. Khi Kafka source nhận kết quả xác nhận chuyển giao thất bại, bản vá ghi log `topic`, `partition`, `offset` nguồn chính xác của bản ghi, không ghi nội dung bản ghi. Áp dụng cho cả Event normalize khi DLQ từ chối và Event sink khi ClickHouse trả 4xx. Test phải kiểm các tọa độ do bước xác nhận thực tế ghi ra. Offset biết sẵn từ dữ liệu test không đủ để nghiệm thu. Giữ sink sẵn có của Vector, kiểm cấu hình trước khi chạy, cảnh báo và lệnh lùi offset thủ công có kiểm toán. Khi bản upstream được kiểm chứng đáp ứng cùng tiêu chí ở cả hai sink, nâng phiên bản và bỏ bản vá riêng.
- **Quyết định sau code review toàn nhánh (người dùng, 20/12/2026).** Code review hai trục trên `phase2/integration` nêu ba điểm cần chốt. Lượt sửa cuối làm theo.
  - **Thử lại khi Vector ghi Kafka. Đã chốt: ngoại lệ có kiểm soát với CODING_STANDARDS “Thử lại có giới hạn”.** Cả ba sink Kafka của Vector (`events.norm`, `events.raw.dlq`, `agent.scan.dlq`) thử lại không giới hạn để giữ partition và không mất dữ liệu (US 31). Đi kèm số đo và cảnh báo khi pipeline đứng quá ngưỡng. Ghi là ngoại lệ đã chốt giống sink ClickHouse (LLD 9.1 việc mở 5).
  - **Khoảng chặn khi không đọc được kho. Đã chốt: làm ở Phase 2, không dời sang Phase 7.** Agent không đọc được kho lúc khôi phục bị chặn 1..MaxInt64. `receive-hold reconcile` đọc lại kho cho Agent đó khi đang phục vụ. Đọc được thì thay bằng các khoảng theo epoch, trong cùng giao dịch có khoá và ghi kiểm toán.
  - **Chặng Agent của Tình trạng thu thập. Đã chốt: bỏ khỏi tổng nhưng báo số.** Bản cài ngừng gửi `Status` quá 90 giây ra khỏi tổng của nhóm. Agent Management xuất thêm số bản cài bị bỏ để Console hiện. Agent Management và Event Search tính tuổi cùng một cách, để chặng không nhảy qua lại “Chưa có số liệu”. Quy tắc này thay câu “quá 90 giây là Chưa có số liệu” của ticket 16 ở mức cả chặng.
  - **CI trên GitHub. Đã chốt:** sau lượt sửa cuối và `make check` xanh, đẩy `phase2/integration` lên `origin` và mở PR nháp vào `main` để chạy CI, không merge.
- **Quyết định sau lượt CI đầu tiên trên GitHub (người dùng, 21/12/2026).** PR nháp #1 (run 50664850875) đỏ ở `test`, `console` và `lab-smoke` vì mỗi job tự biên dịch Vector đã vá của ticket 21 (hết hạn, hết đĩa).
  - **Binary Vector đã vá. Đã chốt: build một lần, đẩy lên GHCR private, ghim digest.** Workflow `vector-image` build công thức ghim (commit Vector, SHA-256 archive, bản vá, image Rust) ra ảnh chỉ chứa binary; `service.Dockerfile`, CI và lab kéo ảnh theo digest thay vì biên dịch. Mỗi dev `docker login ghcr.io` một lần; không có quyền thì build ở máy bằng `make vector-bin`. Xem [ADR 0012](../../docs/adr/0012-binary-vector-da-va-qua-ghcr-ghim-digest.md).
  - **Ảnh Vector build ở máy. Đã chốt: “Chờ 01/01, đẩy ảnh build ở máy”.** Lượt đầu của workflow `vector-image` (run 50669140585) không chạy được: GitHub Actions của tài khoản bị chặn tới 01/01/2027 vì tháng 12 đã dùng hết phút miễn phí và hạn chi tiêu là 0. Ảnh ghim là bản build ở máy dev ngày 21/12/2026 bằng cùng công thức, tag riêng `0.54.0-ee2ddf238640-local-20261220` để không chiếm tag chuẩn của workflow. Từ 01/01/2027: cấp quyền Actions của repo trên package, chạy `vector-image`, ghim lại digest do CI build, chạy CI trên PR #1 tới khi xanh (kế hoạch việc mở 30, ticket 20).
  - **`Ack` p95 (ticket 19). Đã chốt: ghi chưa đạt, làm sau.** Bài tải đều đo 1.061 ms so với ngưỡng 500 ms (Q31); ngưỡng giữ nguyên. Ticket 19 đóng với lệch đã duyệt; việc tinh chỉnh trần 64 lô đồng thời và backoff `RETRY_LATER` chuyển sang đợt tối ưu hiệu năng: kế hoạch việc mở 29, R9 ở việc mở 23, [ticket 22](issues/22-giam-do-tre-ack-p95.md).
  - **`make check` đầy đủ. Đã chốt (20–21/12/2026): CI GitHub chạy, không chạy lại ở máy.** Implementer chạy test của phần mình đụng tới; mọi job của `ci.yml` trên PR là bằng chứng `make check`.
  - **Repo và package public. Đã chốt (người dùng, 21/12/2026).** Người dùng, tác giả LLD và mã, mở public repo `duongbui234/edr-server-go` (20:18Z ngày 20/12, tức 21/12 giờ Việt Nam) sau khi quét gitleaks toàn lịch sử, đổi package `edr-vector-bin` sang public và cấp repo vai trò Write ở *Manage Actions access* của package. Runner GitHub chuẩn không tính phút với repo public, nên không chờ 01/01/2027: run 50673923068 của workflow `vector-image` build ảnh tag chuẩn, đã ghim thay bản build ở máy. Quyết định này thay phần “mỗi dev `docker login ghcr.io` một lần” của gạch đầu dòng “Binary Vector đã vá”: kéo ảnh không cần đăng nhập; `ci.yml` bỏ bước đăng nhập và quyền `packages: read`. Xem [ADR 0012](../../docs/adr/0012-binary-vector-da-va-qua-ghcr-ghim-digest.md), kế hoạch việc mở 30.
- **Rủi ro cần kiểm sớm:** offset Kafka source của Vector có thể vượt bản ghi bị sink từ chối (Vector #24543, LLD 9.1 việc mở 5); chi phí truy vấn khi loại trùng trên mọi nhóm (R7); dung lượng bus đủ giữ backlog khi ClickHouse dừng (R6). Nếu phải đổi container, topic hay cam kết ghi, trình thay đổi 04.3 trước.
- **Phụ thuộc đội Agent:** cách EDR Agent phát hiện ảnh đĩa cũ và xử lý hàng đợi đã nghỉ (kế hoạch việc mở 27, 06.1 việc mở 16); ba trường hàng đợi trong `Status`; chính sách bỏ dữ liệu khi đầy.
- **Ticket** (chia ngày 20/12/2026, theo [quy ước issue tracker](../../docs/agents/issue-tracker.md)). Mốc 2A: [01](issues/01-agent-management-so-huu-moc-nhan.md)–[04](issues/04-gioi-han-lo-thu-lai-va-qua-tai.md) cho việc 2.1, [05](issues/05-chuan-hoa-kt05-sang-ocsf.md)–[07](issues/07-cong-cu-van-hanh-dlq.md) cho 2.2, [08](issues/08-ghi-kho-clickhouse-bang-event-sink.md)–[10](issues/10-web-console-may-va-su-kien.md) cho 2.3 và Web Console, [11](issues/11-tinh-trang-thu-thap.md) Tình trạng thu thập, [12](issues/12-tls-va-phan-quyen-kho.md) bảo mật kho, [13](issues/13-khoi-phuc-postgresql-co-ke-hoach.md) khôi phục, [14](issues/14-nghiem-thu-2a.md) nghiệm thu 2A. Mốc 2B: [15](issues/15-hang-doi-day-va-khai-bao-khoang.md)–[18](issues/18-lich-su-bao-ve-qua-agent-scan.md) cho việc 2.4, [19](issues/19-thu-tai-2b.md) thử tải, [20](issues/20-nghiem-thu-phase-2.md) nghiệm thu Phase 2. Thêm ngày 20/12/2026: [21](issues/21-kiem-soat-vector-24543.md) kiểm soát rủi ro Vector #24543, thuộc mốc 2A. Thêm ngày 21/12/2026: [22](issues/22-giam-do-tre-ack-p95.md) theo dõi `Ack` p95, ngoài Phase 2 (đợt tối ưu hiệu năng).
- Khi hoàn thành phase, tạo `docs/phase/02-…` theo hướng dẫn phase guide và thêm liên kết vào README.
