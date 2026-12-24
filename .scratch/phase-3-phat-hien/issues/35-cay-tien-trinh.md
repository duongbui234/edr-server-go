# 35: Cây tiến trình

**What to build:** Từ một sự kiện hoặc từ cảnh báo, SOC Analyst thấy tiến trình nào sinh ra tiến trình lạ và nó sinh ra gì tiếp. Chỗ nào thiếu dữ liệu thì trang nói rõ là thiếu. Ở ticket này mọi liên kết suy theo PID và giờ, nên đều ghi là suy đoán. Xem [spec Phase 3](../spec.md), nhu cầu 74, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 9, 10, 11.

**Blocked by:** [29 · Cột tìm kiếm trong kho sự kiện](29-cot-tim-kiem-trong-kho.md)

**Status:** ready-for-agent

- [ ] Mở được cây từ chi tiết sự kiện và từ sự kiện mẫu của cảnh báo; nút của sự kiện đang xem được đánh dấu bằng chữ.
- [ ] Agent giả lập có chuỗi tiến trình cha con quanh `certutil`; lab thấy đủ chuỗi.
- [ ] PID dùng lại, cha kết thúc trước khi con ra đời: không nối nhầm.
- [ ] Không có sự kiện khởi chạy thì hiện một dòng nói thiếu PID nào và lý do có thể, không bỏ trống.
- [ ] Lên tối đa 10 tầng cha, xuống 3 tầng con, 200 nút; quá thì ghi "Còn tiến trình con chưa hiện".
- [ ] Hết 15 giây thì trả phần đã dựng, tầng chưa đọc ghi "chưa tìm".
- [ ] Người bị giới hạn nhóm Máy và phần dữ liệu đang bị chặn: không lộ nút nào ngoài phạm vi.
- [ ] Mỗi lượt xem ghi `events.process_tree` trước khi trả.
- [ ] Đi được bằng phím mũi tên; trình đọc màn hình đọc được tầng và loại liên kết.
