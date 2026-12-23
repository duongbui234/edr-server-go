# 07: Luật đếm: dò mật khẩu trên KT-05 thành một cảnh báo

**What to build:** Luật đếm như "một IP đăng nhập sai từ 3 lần trong 10 phút" sinh một cảnh báo theo thứ được đếm. Xem [spec Phase 3](../spec.md), nhu cầu 29–30, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 3.3, 4.5, 4.6, 13, 14 (bước 6).

**Blocked by:** [03 · `certutil -urlcache` trên KT-05 thành một cảnh báo](03-certutil-thanh-canh-bao.md)

**Status:** resolved

- [x] Fixture KT-05 với luật đếm từ 3 lần: topic `alert` có đúng một bản tin số lần 3.
- [x] Đối chiếu ngẫu nhiên: nhiều lát nhỏ, một lát lớn và kết quả tính tay bằng Go bằng nhau, kể cả khi có sự kiện gửi muộn, bản sao, và phần bị chặn rồi gỡ.
- [x] Đúng ngưỡng và quá một; cửa sổ vắt qua hai ô giờ; cửa sổ 6 giờ với các lần cách nhau 30 phút; gửi bù không cộng dồn.
- [x] Một IP dò nhiều Máy thành một cảnh báo. `Admin` và `ADMIN` được đếm chung.
- [x] Ngưỡng trên 500 bị từ chối lúc phân tích câu.
- [x] Kết quả của luật đếm mang đối tượng và kết quả xử lý tại máy như luật lọc.

## Comments

**23/12/2026.** Luật đếm chạy từ kho sự kiện tới topic `alert` trên làn riêng của Detection engine. Mọi tiêu chí có bài kiểm, đạt với `-race`; các bài `TestScan…` chạy trên ClickHouse thật, các bài engine chạy thêm PostgreSQL và Redpanda thật:

| Tiêu chí | Bài kiểm |
| --- | --- |
| 1 | `TestPasswordGuessingOnKT05BecomesOneAlert`: bản ghi KT-05 của Agent giả lập qua chuẩn hoá, kho, engine tới topic; đúng một bản tin số lần 3 |
| 2 | `TestScanCountsTheSameInManySlicesAsInOne`: bốn bộ ngẫu nhiên có sự kiện gửi muộn và bản sao, gồm phần bị chặn rồi quét bù sau khi gỡ |
| 3 | `TestScanCountsUpToTheThresholdWithinTheWindow`, `TestScanCountsAPasswordGuessingRun`, `TestScanCountsWindowsTheRuleVersionNeverReported` |
| 4 | `TestScanCountsOneEntityAcrossSpellingsAndHosts`, `TestCountRuleAlertsOnWhatItCounts` |
| 5 | Ca "ngưỡng quá 500" và "từ 501 lần" trong `internal/pipe/pipe_test.go`, cùng `FuzzParse` |
| 6 | `TestScanCountsOneEntityAcrossSpellingsAndHosts` (đối tượng, `disposition_id`, mức độ), `TestPasswordGuessingOnKT05BecomesOneAlert` (bản tin trên topic) |

Đọc gọn và trần kết quả có `TestScanCountsUnderTheResultLimit`. Làm hỏng có chủ đích bốn chỗ của câu đếm (làm tròn số ô xuống, chỉ đọc một ô mỗi phía, chỉ trả sự kiện mới, bỏ điều kiện `seen_n > 0`) thì lần nào cũng có bài báo đỏ.

**Chờ CI xác nhận:** ca 6 của 06.16 mục 13 trong `make lab-events`. Ca này không nằm trong tiêu chí của ticket; SQL chèn luật của nó đã chạy thử trên PostgreSQL thật.

**Giới hạn:**

- Chưa có API tạo luật. Ticket 09 khi lưu luật đếm phải đặt `window_seconds`, `entity_fields` bằng đúng trường sau `by` (`pipe.Query.GroupBy`) và `group_by = 'entity'`; engine chưa từ chối `group_by = 'event'` ở luật đếm.
- Thư viện đọc đã đọc gọn được cho luật đếm, nhưng sổ khớp chưa đặt `Slice.Compact`: ticket 13.
- Khoảng trống của luật đếm chỉ được quét lại khi có làn quét bù: ticket 12.

