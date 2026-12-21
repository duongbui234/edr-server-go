# Đề xuất cập nhật 04.3 cho Phase 2

**Trạng thái** Người dùng đã chốt Q1–Q51 cho [kế hoạch Phase 2](../../docs/04-ke-hoach-trien-khai-backend-va-console.md) ngày 19/12/2026. Người dùng đã đồng ý cập nhật kiến trúc ngày 19/12/2026. Đã đưa vào [04.3 v0.9 mục 18](../../docs/03-kien-truc-backend-ban-01-04.html). Phạm vi là lab và Agent giả lập.

**Thay đổi 19/12/2026** Sau review Phase 2 theo yêu cầu người dùng. Sửa theo: [04.3 v0.10](../../docs/03-kien-truc-backend-ban-01-04.html) mục 9.1, 9.9, 11.3, 12.1–12.3 và các LLD. Chưa sửa theo: triển khai và thử phục hồi trong lab.

**Thay đổi 19/12/2026** Sau review lần 2 và lần 3 bộ LLD Phase 2 (người dùng, 19/12/2026). Sửa theo: [04.3 v0.11](../../docs/03-kien-truc-backend-ban-01-04.html) mục 9.1, 9.9, 11.3, 12.1, 12.3, 16 và các LLD. Chưa sửa theo: 04.2, hợp đồng với EDR Agent và thử phục hồi trong lab.

## Bổ sung sau review

Agent Management giữ phạm vi bị chặn dù mốc hai bên bằng nhau. API Gateway lấy phạm vi qua mTLS cho mỗi lượt đọc sự kiện, Event Search loại cả phần bị chặn và dữ liệu quá hạn trước khi lọc nhóm. Khi mốc cũ đạt giới hạn, đổi epoch không tạo khoảng loại 2 rỗng. Lỗi ghi ngắn thuộc trạng thái Chậm nếu số đo còn mới và chưa có điều kiện Suy giảm. Các mục dưới đây ghi lại phạm vi v0.9.

## Bổ sung sau review lần 2

Người dùng chọn từ chối hàng đợi đã nghỉ (19/12/2026). Đã đưa vào [04.3 v0.11](../../docs/03-kien-truc-backend-ban-01-04.html) mục 9.1, 9.9, 11.3, 12.1, 12.3 và 16, [ADR 0010](../../docs/adr/0010-agent-management-so-huu-moc-nhan.md) và [ADR 0011](../../docs/adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md).

- Agent Management giữ mọi epoch đã thấy. `Hello` mang epoch đã nghỉ bị đóng phiên với `QUEUE_EPOCH_RETIRED`, Agent tạo hàng đợi mới. Không giữ chỗ lại số của hàng đợi cũ.
- Sau khôi phục PostgreSQL, phạm vi chặn dừng ở số lớn nhất còn trên bus, DLQ hoặc ClickHouse. Bản review lần 2 còn đề xuất cờ bảo trì ngoài database, chụp bằng chứng và cách ly phần thiếu bằng chứng; review lần 3 hoãn các phần này (mục dưới).
- Event Search chọn lần ghi đầu của mỗi ID trên mọi nhóm rồi mới lọc nhóm, lọc hạn lưu theo đồng hồ của chính nó.
- Công cụ đối soát khôi phục có danh tính chỉ đọc riêng trên Redpanda và ClickHouse.

## Bổ sung sau review lần 3

Người dùng chốt ngày 19/12/2026. Đã đưa vào [04.3 v0.11](../../docs/03-kien-truc-backend-ban-01-04.html) mục 9.9, 12.3 và 16, [ADR 0011](../../docs/adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md) và các LLD.

- Khôi phục PostgreSQL trong lab là bảo trì có kế hoạch: dừng Agent Gateway, Agent Management và Event Search trước khi restore. Phần thiếu bằng chứng giữ chặn. Cờ bảo trì ngoài database, phát hiện restore tự động, chụp bằng chứng và cách ly để Phase 7, vì khôi phục là chỉ tiêu B+ (TS-REL-08) chưa xếp Mốc.
- Event Search chọn lần ghi đầu theo `received_at` trước `ingest_time`, vì hai bản sao trong cùng khối INSERT có cùng `ingest_time`.
- Event sink giữ thử lại không giới hạn mặc định của Vector khi cả ClickHouse lỗi tạm thời, ghi là ngoại lệ với CODING_STANDARDS. Bản ghi sai lược đồ tách sang DLQ trước khi ghi kho.

## Bổ sung Prometheus cho màn hình Tình trạng thu thập

04.3 v0.8 chưa giao việc thu số liệu vận hành cho container nào. [Vector trong lab](../../deploy/compose/vector/vector.yaml) đang bỏ số đo nội bộ. [Các tiến trình Go](../../internal/platform/app/app.go) đã có đường `/metrics`. 04.3 v0.9 thêm Prometheus vào sơ đồ triển khai, danh mục container và bộ cài offline từ Phase 2 (Q9, Q18).

- Prometheus thu số đo trong mạng nội bộ mỗi 15 giây, giữ 7 ngày. Đường ghi sự kiện hoạt động độc lập khi Prometheus dừng (Q38). Giữ kín cổng truy vấn của Prometheus và cổng quản trị của Vector.
- Web Console đi qua API Gateway đến Event Search. Event Search chỉ chạy truy vấn Prometheus định sẵn, kiểm phạm vi nhóm và loại bỏ số liệu tổng có thể tiết lộ dữ liệu ngoài phạm vi (Q28).
- Cả ba vai trò xem tốc độ nhận và chuẩn hoá, số lỗi theo nguyên nhân, tồn đọng và tuổi bản ghi chờ lâu nhất, trạng thái ghi ClickHouse và số khoảng thiếu do Agent báo. Màn hình làm mới mỗi 30 giây khi tab hiển thị, không gia hạn phiên. Phân biệt lô chờ chuẩn hoá với sự kiện chờ ghi kho. Lỗi ghi liên tục từ 60 giây đưa đích ghi vào trạng thái “Suy giảm”. Khi thiếu số đo hoặc số đo cũ hơn 90 giây, hiện “Chưa có số liệu” (Q29, Q37–Q38).
- Phase 2 chưa cần Grafana hay Alertmanager. Phát cảnh báo vận hành thuộc Phase 7.

## Các mục đã đồng bộ trong 04.3 v0.9

| Mục của 04.3 | Nội dung thay đổi |
| --- | --- |
| 5, 8.1 và sơ đồ triển khai | Thêm Prometheus và đường đọc số liệu nội bộ. Giữ hai cổng công bố của lab. |
| 5, 12.1 và 16 | Dùng TLS cho Redpanda và ClickHouse. Cấp danh tính và quyền theo bảng ở việc 2.1, gồm cả các bên dùng bus từ Phase 1. Tách quyền migration, ghi và đọc ClickHouse. Giữ kín cổng hai kho (Q44–Q45). |
| 9.1, 9.4 và 9.9 | Gắn tên Máy lúc nhận cùng nhóm và giờ nhận lần đầu, giữ nguyên khi gửi lại hoặc phát lại từ DLQ. Ánh xạ theo OCSF v1.4.0, gồm lịch sử `ScanReport`, `QuarantineEvent` và `TamperEvent` ở 2B. Giữ luồng cảnh báo ở Phase 3 và trạng thái hiện hành ở Phase 4 (Q41–Q43). |
| 9.3 và 12.3 | Simulator có thể nối lại sớm khi mạng phục hồi, thêm jitter và tuân thủ `retry_after_ms`. Từ chối bản ghi quá lớn trước khi cấp số. Đối chiếu giới hạn từng trường với đội Agent (Q46–Q47). |
| 9.1, 9.3, 11.2 và 12.3 | [Agent Management sở hữu mốc nhận](../../docs/adr/0010-agent-management-so-huu-moc-nhan.md). Gateway có thể ghi nhiều phần từ một lô, chờ xác nhận đủ và lưu mốc trước khi trả `Ack`. Khi mở phiên, đối chiếu cả trường hợp khôi phục mất dòng tiến độ (Q2–Q6, Q10–Q14). Nếu epoch khác, ghi khoảng loại 2 cho epoch cũ. Với mốc dương do Agent đã xác thực báo, ghi khoảng loại 3 từ 1 đến mốc đó trên epoch mới và nhận tiếp từ số kế tiếp (Q49). |
| 9.1, 9.9 và 12.3 | Nếu khôi phục làm mất phần giữ chỗ, tạm ngừng nhận lại và tra cứu phần bị ảnh hưởng. Đối soát nhóm, tên Máy và giờ nhận đầu tiên trước khi mở lại. Giữ riêng phần thiếu bằng chứng và báo vận hành (Q50). |
| 9.1, 9.4 và 12.1 | Giữ định danh theo bản ghi để loại trùng khi phát lại. Kiểm offset ở cả nhánh DLQ và ghi kho. Khi sai schema kho hoặc quyền ghi, dừng partition bị ảnh hưởng và tiếp tục từ offset chưa hoàn thành sau khi sửa (Q35). Phân biệt thông tin Máy với trạng thái kết nối trên `agent.status` (Q15, Q19). |
| 9.1, 11.4, 12.1 và 16 | DLQ giữ nội dung phần tử lỗi để có thể phát lại sau khi topic nguồn hết hạn. Chỉ công cụ vận hành có quyền riêng được đọc và phát lại. Giữ định danh nguồn và kiểm toán thao tác (Q23–Q24). |
| 9.8, 9.9 và 11.5 | Event Search chạy riêng. Kiểm phạm vi nhóm và ghi bằng chứng trước khi trả kết quả nếu kiểm toán đang bật. Console chỉ hiển thị sự kiện đã chuẩn hoá. Giới hạn truy vấn và lọc theo giờ phát sinh hoặc giờ nhận (Q7–Q8, Q17, Q25–Q26). Bổ sung đường đọc số liệu qua Event Search (Q28–Q29). |
| 11.3, 11.5 | Chi tiết Máy lấy lần thấy cuối và lần nhận sự kiện cuối từ Agent Management, lần ghi kho cuối từ Event Search. Bổ sung trang Sự kiện và Tình trạng thu thập. Lỗi kho không làm mất thông tin phiên (Q39–Q40). |
| 12.2, 15 và 17 | Tính TTL từ lần nhận đầu, giữ nguyên hạn khi phát lại (Q16, Q27, Q36). Trong lab, giữ lịch sử `ScanReport`, `QuarantineEvent` và `TamperEvent` trong ClickHouse 90 ngày (Q51). Đối chiếu dung lượng hàng đợi, giới hạn gửi bù, cơ chế thử lại và ngưỡng nghiệm thu lab với R6/R7/R9 (Q20–Q22, Q30–Q34). |

## Phạm vi trình duyệt sau khi 04.3 được cập nhật

- [06.1](../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) quy định phiên, mốc nhận, giữ chỗ, giới hạn lô và phục hồi.
- [06.4](../../docs/06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) quy định envelope, ánh xạ OCSF, định danh, DLQ, TTL và cách đọc sự kiện.
- [LLD 9.1](../../docs/06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md) mô tả đường ghi, xử lý offset, giám sát, nâng cấp và các bài kiểm thử theo Q48. Mục 5 bao gồm tra cứu tối thiểu cho Phase 2.
- Đối chiếu quyền và kiểm toán với [06.23](../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md). Giữ phần mở rộng tra cứu ở LLD 9.9 cho Phase 3.
