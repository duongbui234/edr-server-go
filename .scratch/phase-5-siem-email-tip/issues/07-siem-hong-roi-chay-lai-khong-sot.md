# 07: SIEM hỏng rồi chạy lại thì không sót

**What to build:** SIEM ngừng rồi chạy lại thì mọi cảnh báo trong lúc đó tự tới, kể cả những dòng đã ghi lên kết nối nhưng SIEM chưa kịp đọc. Không ai phải làm gì. Xem [spec Phase 5](../spec.md), nhu cầu 16–18, mục SIEM.

**Blocked by:** [06 · Cảnh báo của KT-05 hiện ở SIEM](06-canh-bao-hien-o-siem.md)

**Status:** ready-for-agent

- [x] Giết bộ nhận, rồi giết Integration Service, giữa 10.000 bản tin: tập ID ở bộ nhận bằng tập ID trên topic. Dòng trùng giữ nguyên ID.
- [x] Bộ nhận giữ kết nối nhưng ngừng đọc, rồi đứt: các dòng nằm trong bộ đệm được gửi lại.
- [x] Nối lại thì gửi lại mọi dòng của 5 phút trước lúc đứt, hoặc từ lần đóng sạch gần nhất nếu xa hơn, rồi mới gửi tiếp (Q15, 06.22 mục 6.3).
- [x] Bộ nhận ngừng tới khi tồn 10.000 bản tin: chạy lại thì hết tồn trong 5 phút.
- [x] Các lần nối lại giãn dần, không dội vào SIEM vừa khởi động.
- [x] Dừng Integration Service lúc bộ nhận đang treo thì nó vẫn thoát trong hạn.
- [x] Ca 10.000 bản tin chạy ở chỗ LLD đã chốt và in số đo.
- [x] Bộ nhận không đóng khi được yêu cầu, hoặc tự ngắt kết nối sớm: không mất ID nào và bản tin mới vẫn tới (06.22 mục 6.3).
- [x] Topic bị tạo lại, ngắn lại hay cắt theo hạn khi đang chạy được nhận ra; phần đã mất được ghi thành khoảng (06.22 mục 6.2).

**Kết quả (28/12/2026):** Đã viết đóng sạch theo nhịp, gửi lại khi đứt, `TCP_USER_TIMEOUT`, nhận ra topic bị tạo lại, ngắn lại hay cắt theo hạn, và `make lab-siem` (target, script, job CI). Các ô đã tick kiểm bằng test tích hợp `test/integration/integrationservice` (PostgreSQL, Redpanda và máy chủ TLS chạy trong test; ca giết dùng SIGKILL lên một tiến trình gửi riêng, không phải container) và so tập ID bộ nhận có với tập ID trên topic. Số đo ở máy viết mã, chạy lặp với `-race`: 10.000 bản tin tồn hết sau 3,2–4,6 giây; lúc giết, vị trí đã lưu 4.000–4.087 mà bộ nhận mới có 1.000–1.100 ID, chạy lại đủ 10.000 ID sau 3,2–4,3 giây, dòng trùng giữ nguyên ID; dừng khi đang kẹt ghi mất khoảng 0,5 giây với ngân sách 2 giây (sản phẩm: 10 giây trong `EDR_SHUTDOWN_TIMEOUT` 15 giây). CI chạy `make lab-siem` ở `a9d1db5` đạt: tồn 10.000 bản tin hết sau 14 giây (hạn 300 giây); giết cả bộ nhận lẫn service giữa lúc gửi, chạy lại 20 giây thì đủ, bộ nhận có đúng 20.000 ID trên 20.000 bản tin đã gửi (30.000 dòng kể cả trùng). Chỗ khác với 06.22 ghi ở dòng "Thay đổi" của nó.

**Còn mất được cảnh báo:** tắt SIEM khi còn dòng chưa được xác nhận, và bản tin phát lúc tắt (ticket 08); nâng mức tối thiểu trong lúc còn dòng chờ xác nhận; SIEM đọc vào bộ nhớ, đóng sạch rồi chết, với dòng cũ hơn 5 phút; topic mất phần đuôi rồi có bản mới vượt vị trí cũ trước khi kịp kiểm (06.22 việc mở 4). **Gửi trùng** là bình thường: sau mỗi lần đứt, nối hỏng hay khởi động lại, gửi lại phần chưa xác nhận và 5 phút gần nhất, cùng ID; dòng đã xác nhận mà bị gửi lại không bắt đầu lại cửa sổ 5 phút, nên đứt lặp không chặn cảnh báo mới; chỉ khi không kết nối nào đóng sạch được thì điểm gửi lại mới đứng yên (06.22 mục 6.3, việc mở 5). Cảnh báo `integration.siem_backlog` và khoảng `lost` mới nằm trong database; chưa lên topic và chưa hiện trên Console (ticket 08, 09).
