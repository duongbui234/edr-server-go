# 31: Khôi phục tệp bị cách ly nhầm

**What to build:** SOC Analyst khôi phục một tệp báo nhầm từ trang Máy hoặc từ cảnh báo. Tệp trở về chỗ cũ và lần quét sau không cách ly lại, nhờ ngoại lệ tệp theo SHA-256 trên đúng Máy đó. Xem [spec Phase 4](../spec.md), nhu cầu 64–66, 71.

**Blocked by:** [29 · Xem tệp cách ly trên trang Máy](29-xem-tep-cach-ly.md)

**Status:** resolved

- [x] Trước khi xác nhận, Console nói tệp sẽ được phép trên Máy này.
- [x] Khôi phục rồi quét lại: tệp còn nguyên. Máy khác cùng nhóm vẫn cách ly tệp đó.
- [x] Agent nhận danh sách ngoại lệ trước rồi mới nhận lệnh; không lúc nào ngược lại (LLD 9.4 mục 6.1).
- [x] Lệnh khôi phục và ngoại lệ được tạo trong một giao dịch, và theo cùng quy tắc hạn, huỷ, đúng một lần như lệnh quét.
- [x] Khôi phục thất bại, hết hạn hoặc bị huỷ thì tệp vẫn trong danh sách, Console hiện lý do, và ngoại lệ bị gỡ.
- [x] Tệp không có mã băm thì không khôi phục được và Console nói vì sao.
- [x] Hai người cùng khôi phục một tệp chỉ tạo một lệnh.
- [x] Read-only không khôi phục được. Mỗi lần khôi phục có bản ghi kiểm toán.
