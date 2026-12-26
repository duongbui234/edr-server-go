# 08: Trang Lệnh

**What to build:** Một trang liệt kê mọi lệnh, lọc theo Máy, nhóm, trạng thái, người tạo và thời gian. Bấm vào một lệnh thì thấy từng mốc của nó. Trang Máy có lịch sử lệnh và lần quét gần nhất. Xem [spec Phase 4](../spec.md), nhu cầu 10, 11, 14, 15.

**Blocked by:** [04 · Kết quả quét hiện trên Console](04-ket-qua-quet-tren-console.md)

**Status:** ready-for-agent

- [ ] Bộ lọc nằm trong địa chỉ trang: tải lại hoặc gửi cho người khác thì ra cùng kết quả. Trang sau không lặp và không sót dòng khi có lệnh mới chen vào.
- [ ] Mười trạng thái đều có nhãn tiếng Việt và phân biệt được không chỉ bằng màu.
- [ ] Chi tiết lệnh có người tạo, hạn, giờ của từng mốc và kết quả.
- [ ] SOC Analyst giới hạn nhóm chỉ thấy lệnh của Máy trong nhóm mình, kể cả khi mở thẳng bằng ID.
- [ ] Dùng được trọn trang bằng bàn phím.
