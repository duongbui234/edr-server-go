# 22: Chuyển Máy sang nhóm khác

**What to build:** Administrator chuyển một hoặc nhiều Máy sang nhóm khác. Máy nhận policy của nhóm mới, dữ liệu cũ giữ nguyên nhóm lúc nhận. Xem [spec Phase 4](../spec.md), nhu cầu 31–33.

**Blocked by:** [16 · Lịch quét tới Agent, trang Máy cho biết đã áp chưa](16-lich-toi-agent-va-trang-thai-ap-dung.md)

**Status:** ready-for-agent

- [ ] Trước khi chuyển, Console hiện số Máy và nhóm đích. Kết quả ghi theo từng Máy.
- [ ] Máy đang online nhận policy của nhóm mới mà không phải nối lại.
- [ ] Bản ghi đã giữ chỗ trước khi chuyển giữ nhóm cũ. Bản ghi giữ chỗ sau đó mang nhóm mới.
- [ ] Lệnh đang chờ không bị huỷ.
- [ ] SOC Analyst chỉ có nhóm mới xem được Máy, nhưng không xem được sự kiện cũ thuộc nhóm cũ.
- [ ] Mỗi Máy được chuyển có bản ghi kiểm toán gồm nhóm cũ và nhóm mới.
