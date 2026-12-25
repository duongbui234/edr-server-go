# 18: Tìm Máy chậm hoặc lỗi áp policy

**What to build:** Administrator lọc trang Máy để thấy những Máy chưa áp policy, tách Máy đang tắt với Máy online mà chậm. Xem [spec Phase 4](../spec.md), nhu cầu 51, 52.

**Blocked by:** [16 · Lịch quét tới Agent, trang Máy cho biết đã áp chưa](16-lich-toi-agent-va-trang-thai-ap-dung.md)

**Status:** ready-for-agent

- [ ] Lọc được theo bốn trạng thái áp dụng và theo chậm, kết hợp với các bộ lọc đang có.
- [ ] Máy online quá 5 phút mà chưa áp bản mới thì đánh dấu chậm. Máy đang tắt thì không.
- [ ] Mốc 5 phút tính bằng giờ server từ mốc muộn nhất trong ba mốc: policy đích đổi, Máy chuyển nhóm, Máy mở phiên (LLD 9.3 mục 21).
- [ ] Agent báo lỗi thì hiện mục lỗi và lý do. Không sinh cảnh báo.
- [ ] Số Máy ở trang nhóm khớp với kết quả lọc.
