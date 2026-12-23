# 15: Phát hiện của Agent thành cảnh báo

**What to build:** Mọi phát hiện và can thiệp mà Agent báo lên đều nằm trên trang Cảnh báo, kèm việc Agent đã làm. Xem [spec Phase 3](../spec.md), nhu cầu 53–56, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 3.4.

**Blocked by:** [03 · `certutil -urlcache` trên KT-05 thành một cảnh báo](03-certutil-thanh-canh-bao.md), [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md)

**Status:** resolved

- [x] 1.000 tệp cùng loại trên một Máy thành một cảnh báo số lần 1.000.
- [x] Chi tiết hiện Agent đã chặn, cách ly, xoá hay chỉ ghi nhận; chưa biết thì ghi là chưa biết.
- [x] Mức độ lấy từ sự kiện và đổi về bốn mức của cảnh báo.
- [x] Can thiệp vào Agent là cảnh báo mức Cao, gộp theo loại can thiệp.
- [x] Ba luật mẫu có trong lab. Giới hạn của kịch bản `mscfile` ghi ngay trong mô tả luật.

## Comments

**24/12/2026.** Detection engine tự tạo hai luật đi kèm server, "Cảnh báo tại máy" và "Can thiệp Agent", ngay khi kho sự kiện trả lời; `seed` tạo đủ ba luật mẫu. Chi tiết cảnh báo trả và hiện tối đa 50 sự kiện mẫu trong phạm vi người xem, kèm việc Agent đã làm. Không đổi lược đồ; `GetAlertResponse` thêm trường `events` (06.19 mục 9.1).

Bằng chứng:

| Tiêu chí | Bài kiểm |
| --- | --- |
| 1 · 1.000 tệp thành một cảnh báo số lần 1.000 | `TestForwardRulesTurnAgentReportsIntoAlerts` (PostgreSQL thật) |
| 2 · Agent đã làm gì, chưa biết thì ghi chưa biết | `TestGetAlertReturnsSampleEventsInScope`, `TestGetAlertJSON`, `contracts.test.ts`, `alerts.spec.ts` ("cảnh báo do Agent báo nói Agent đã làm gì…") |
| 3 · mức độ theo sự kiện, bốn mức | `TestForwardRulesTurnAgentReportsIntoAlerts`, `TestSeverityOf` (đã có) |
| 4 · can thiệp là mức Cao, gộp theo loại | `TestForwardRulesTurnAgentReportsIntoAlerts` |
| 5 · ba luật mẫu, giới hạn `mscfile` trong mô tả | `TestSampleRulesMatchTheirScenarios` (ClickHouse thật) |
| Kho chưa lên lúc khởi động | `TestForwardRulesWaitForStore`, `TestForwardRulesStopWithService` |

Đường từ Agent giả lập tới trang Cảnh báo (bước 9 của `make lab-events`) có thêm ba phép kiểm; chưa chạy tại máy trước khi ghi dòng này.

Giới hạn:

- Trang chỉ bày sự kiện mẫu (tối đa 50), không tổng hợp việc Agent đã làm trên mọi sự kiện. Xem tất cả và nội dung từng sự kiện thuộc ticket 18.
- Kịch bản 1.000 tệp kiểm ở sổ khớp với kết quả đọc dựng sẵn; không có ca gửi 1.000 phát hiện thật từ Agent giả lập.
- Trần 50.000 kết quả một ngày áp cho cả luật "Cảnh báo tại máy", tức chung cho mọi Máy. Vượt thì có khoảng trống phát hiện và cảnh báo tình trạng như mọi luật.

**Đề xuất của người viết, chưa chốt** (06.16 mục 3.4): engine tự tạo hai luật lúc khởi động với ID cố định; điểm rủi ro 60 và 70; mức độ và điểm của luật mẫu `schtasks` (Trung bình, 50) và `mscfile` (Cao, 75).
