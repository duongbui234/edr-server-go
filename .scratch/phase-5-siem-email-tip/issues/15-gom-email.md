# 15: Gom email

**What to build:** Cảnh báo dưới mức Nghiêm trọng được gom thành một email cho mỗi quy tắc. Một đợt mã độc trên 200 Máy cũng không thành 200 thư. Xem [spec Phase 5](../spec.md), nhu cầu 30, 31, 34, mục Email.

**Blocked by:** [13 · Email ngay khi có cảnh báo Nghiêm trọng](13-email-ngay-khi-nghiem-trong.md)

**Status:** ready-for-agent

- [ ] Cảnh báo dưới mức Nghiêm trọng gom 5 phút cho mỗi quy tắc. Chỉnh được từ 1 tới 5 phút.
- [ ] 200 cảnh báo Nghiêm trọng trong một phút: 10 email gửi ngay, phần còn lại nằm trong email gom. Cộng lại đủ 200 cảnh báo.
- [ ] Cảnh báo đã đóng trước lúc gửi thì không nằm trong email gom. Không còn cảnh báo nào thì không gửi.
- [ ] Mỗi cảnh báo trong email gom có liên kết riêng. Quá giới hạn số cảnh báo thì phần còn lại hiện theo LLD.
- [ ] Email gom theo cùng quy tắc nội dung ở ticket 13: không IP, tài khoản, đường dẫn, mã băm.
- [ ] Giết Alert Management, rồi Integration Service, giữa cửa sổ gom: không sót cảnh báo nào.
