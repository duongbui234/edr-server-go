# 23: Lọc nhóm cha gồm cả nhóm con

**What to build:** Chọn một nhóm cha ở bộ lọc thì thấy cả dữ liệu của các nhóm con, trên trang Máy, Sự kiện, Cảnh báo và Lệnh. Trang Sự kiện hiện chưa lọc được theo nhóm, nên ticket này thêm cả ô lọc và phần xuất tệp. Xem [spec Phase 4](../spec.md), nhu cầu 39. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 23.4, 26, 28, và bước 10 ở mục 31.

**Blocked by:** [14 · Cây nhóm](14-cay-nhom.md)

**Status:** ready-for-agent

- [ ] Bốn trang cho cùng nghĩa của bộ lọc. Bộ lọc hiện nhóm theo cây.
- [ ] Trang Sự kiện có ô lọc theo nhóm, áp cho cả danh sách, đếm và xuất tệp. Tệp xuất chỉ có nhóm đã chọn và nhóm con; trang Tệp xuất ghi tên nhóm đã chọn.
- [ ] Nhóm con xoá trong 400 ngày gần nhất vẫn được tính, nên sự kiện và cảnh báo cũ của nó tìm được qua nhóm cha.
- [ ] Cây đổi giữa hai trang kết quả thì **Tải thêm** vẫn chạy. Lọc với 2.000 nhóm vẫn ra kết quả.
- [ ] Sự kiện và cảnh báo lọc theo nhóm lúc nhận; Máy và Lệnh lọc theo nhóm hiện tại. Console nói rõ điều này.
- [ ] Lọc theo nhóm cha không cho SOC Analyst thấy thêm nhóm con ngoài phạm vi của mình.
- [ ] Không lấy được cây nhóm thì báo lỗi, không trả kết quả thiếu mà không nói.
- [ ] Lọc theo nhóm gốc trên trang Sự kiện không chậm hơn đáng kể so với không lọc, có số đo. Chọn nhóm gốc là không lọc theo nhóm, nên cũng thấy dữ liệu của nhóm đã mất sau khi khôi phục database.
- [ ] Alert Management không khởi động khi `EDR_ALERT_MANAGEMENT_RETENTION` quá 400 ngày, và nêu tên biến cùng trần.
- [ ] Thứ tự nâng cấp ghi rõ và thử được: Alert Management và Event Search lên trước API Gateway, lùi thì sau. Sai thứ tự thì bản cũ bỏ qua bộ lọc và trả dữ liệu của mọi nhóm trong phạm vi mà không báo gì.
- [ ] Đổi cùng mã: các khối Protobuf ở [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md), [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md), [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) và OpenAPI nháp.
