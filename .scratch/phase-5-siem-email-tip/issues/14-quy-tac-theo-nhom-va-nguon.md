# 14: Quy tắc theo nhóm và nguồn cảnh báo

**What to build:** Administrator đặt quy tắc riêng cho nhóm Kế toán, gồm cả nhóm con. Cảnh báo bắt đầu ở Kho rồi lan sang Kế toán thì đội Kế toán được báo đúng lúc đó. Xem [spec Phase 5](../spec.md), nhu cầu 24, 25, 27, mục Email.

**Blocked by:** [13 · Email ngay khi có cảnh báo Nghiêm trọng](13-email-ngay-khi-nghiem-trong.md)

**Status:** ready-for-agent

- [ ] Quy tắc chọn được một nhóm hoặc "Mọi nhóm", và chọn được nguồn cảnh báo.
- [ ] Nhóm con tạo sau khi lưu quy tắc cũng khớp. Nhóm bị dời thì xét theo cây lúc nhận bản tin.
- [ ] Cảnh báo Nghiêm trọng ở Kho rồi lan sang Kế toán: quy tắc của mỗi nhóm có đúng một email, vào lúc nó khớp.
- [ ] Cảnh báo không gắn Máy chỉ khớp "Mọi nhóm".
- [ ] Agent Management dừng: Alert Management vẫn nhận cảnh báo, quy tắc theo nhóm chạy theo cách LLD đã chốt.
- [ ] Nhóm mà quy tắc đang dùng bị xoá thì Console cho thấy, và quy tắc xử lý theo LLD.
- [ ] Sửa, tắt và xoá được quy tắc. Sửa quy tắc không xét lại cảnh báo cũ cho tới khi có bản tin mới (Q34).
- [ ] Hai Administrator cùng sửa: người lưu sau, dựa trên dữ liệu đã cũ, bị từ chối. Mỗi thay đổi có kiểm toán.
