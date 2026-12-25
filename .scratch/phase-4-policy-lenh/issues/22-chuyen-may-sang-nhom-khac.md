# 22: Chuyển Máy sang nhóm khác

**What to build:** Administrator chuyển một hoặc nhiều Máy sang nhóm khác. Máy nhận policy của nhóm mới, dữ liệu cũ giữ nguyên nhóm lúc nhận. Xem [spec Phase 4](../spec.md), nhu cầu 31–33. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 22.4, 23.3, 25, 26, và bước 9 ở mục 31.

**Blocked by:** [16 · Lịch quét tới Agent, trang Máy cho biết đã áp chưa](16-lich-toi-agent-va-trang-thai-ap-dung.md)

**Status:** ready-for-agent

- [ ] Trước khi chuyển, Console hiện số Máy, nhóm đích và lịch đang có hiệu lực ở nhóm đích. Không có bước xem trước ở server như bản đầu của spec, vì số Máy bị ảnh hưởng chính là số Máy đã chọn.
- [ ] Kết quả ghi theo từng Máy: đã chuyển, đã ở nhóm đích, người khác vừa chuyển, bản cài đã kết thúc, hoặc ngoài phạm vi. Máy ngoài phạm vi không lộ tên. Gửi lại cùng yêu cầu thì mọi Máy đã chuyển ra "đã ở nhóm đích" và không thêm kiểm toán.
- [ ] Một lần tối đa 100 Máy. Administrator giới hạn nhóm phải có cả nhóm cũ lẫn nhóm mới (Đ13).
- [ ] Máy đang online nhận policy của nhóm mới mà không phải nối lại.
- [ ] Bản ghi đã giữ chỗ trước khi chuyển giữ nhóm cũ. Bản ghi giữ chỗ sau đó mang nhóm mới.
- [ ] Lệnh đang chờ không bị huỷ.
- [ ] Máy đang có yêu cầu cài lại chờ duyệt: lần duyệt đầu báo Máy vừa được chuyển nhóm, duyệt lại là được; từ chối được ngay. Người chỉ có nhóm mới thấy, duyệt và từ chối được yêu cầu, và không thấy tên nhóm cũ.
- [ ] SOC Analyst chỉ có nhóm mới xem được Máy, nhưng không xem được sự kiện cũ thuộc nhóm cũ.
- [ ] Mỗi Máy được chuyển có bản ghi kiểm toán gồm nhóm cũ và nhóm mới. Không ghi được kiểm toán thì không Máy nào chuyển.
