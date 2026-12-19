# 21: Xử lý mất liên lạc và bản tin đến muộn

**What to build:** Khi Gateway biến mất mà không báo ngắt, người dùng thấy KT-05 offline đúng hạn và phân biệt được trường hợp mất liên lạc lâu với mất kết nối tạm thời. Xem [spec Phase 1](../spec.md), nhu cầu 18–19, 22, Q16–Q17, Q26 và ca 5–6.

**Blocked by:** [20 · Hiển thị Máy online và offline](20-hien-thi-may-online-va-offline.md)

**Status:** resolved

- [x] Dùng đồng hồ điều khiển được khi dừng Gateway đột ngột. Kiểm ngay trước và tại 180 giây kể từ lần thấy cuối. Máy chưa từng mở phiên vẫn ở “Chờ phiên đầu tiên”.
- [x] Quá ngưỡng offline cấu hình, mặc định 30 ngày, Agent chuyển sang mất liên lạc lâu. Nối lại hợp lệ đưa Agent về online và đang hoạt động. Danh sách, bộ lọc và chi tiết cho kết quả nhất quán.
- [x] Thấy KT-05 lúc 09:00:00, chuyển offline lúc 09:03:00, nhận bản gộp lúc 09:03:10 có giờ quan sát 09:02:50. Nếu chỉ quá hạn, đúng phiên còn hiệu lực thì online lại với lần thấy cuối 09:02:50.
- [x] Bỏ qua quan sát cũ hơn hoặc bằng lần thấy cuối, tin đã cũ từ 180 giây, phiên khác, đã ngắt hợp lệ, bị thay hoặc chứng chỉ đã thu hồi. Kiểm phát lại không làm lùi giờ hay khôi phục sai phiên.
- [x] Kiểm bằng sự kiện qua agent.status, kết quả API và trạng thái console sau lần tải thành công tiếp theo.
- [x] Thử bản gộp đến muộn khi ngăn KT-05 đang mở. Sau khi tải lại, bảng và ngăn cùng hiển thị giờ quan sát hợp lệ, kể cả khi tin cũ bị bỏ qua.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestPresenceTimeoutLateObservation` (đồng hồ điều khiển được: còn online tại 180 giây trừ 1 ms, offline tại 180 giây, Máy chưa có phiên vẫn chờ phiên đầu; ví dụ 09:00:00/09:03:00/09:03:10/09:02:50 đưa Máy online lại với lần thấy cuối 09:02:50; bỏ qua tin cũ hơn hoặc bằng, tin cũ 180 giây, phiên khác, đã ngắt, bị thay, chứng chỉ đã thu hồi; phát lại không làm lùi giờ) và `TestPresenceConfiguredLostReconnect` (mất liên lạc lâu theo ngưỡng 30 ngày và ngưỡng cấu hình, nối lại hợp lệ về online và đang hoạt động) đạt. Kiểm qua `agent.status`, API quản trị và Console (`machines.spec.ts` với bản gộp đến muộn khi ngăn đang mở; `phase1.spec.ts` bước 05 dừng Gateway bằng SIGKILL trên lab thật).
