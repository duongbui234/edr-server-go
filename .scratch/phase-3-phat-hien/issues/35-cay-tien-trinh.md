# 35: Cây tiến trình

**What to build:** Từ một sự kiện hoặc từ cảnh báo, SOC Analyst thấy tiến trình nào sinh ra tiến trình lạ và nó sinh ra gì tiếp. Chỗ nào thiếu dữ liệu thì trang nói rõ là thiếu. Ở ticket này mọi liên kết suy theo PID và giờ, nên đều ghi là suy đoán. Xem [spec Phase 3](../spec.md), nhu cầu 74, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 9, 10, 11.

**Blocked by:** [29 · Cột tìm kiếm trong kho sự kiện](29-cot-tim-kiem-trong-kho.md)

**Status:** resolved

- [x] Mở được cây từ chi tiết sự kiện và từ sự kiện mẫu của cảnh báo; nút của sự kiện đang xem được đánh dấu bằng chữ.
- [x] Agent giả lập có chuỗi tiến trình cha con quanh `certutil`; lab thấy đủ chuỗi.
- [x] PID dùng lại, cha kết thúc trước khi con ra đời: không nối nhầm.
- [x] Không có sự kiện khởi chạy thì hiện một dòng nói thiếu PID nào và lý do có thể, không bỏ trống.
- [x] Lên tối đa 10 tầng cha, xuống 3 tầng con, 200 nút; quá thì ghi "Còn tiến trình con chưa hiện".
- [x] Hết 15 giây thì trả phần đã dựng, tầng chưa đọc ghi "chưa tìm".
- [x] Người bị giới hạn nhóm Máy và phần dữ liệu đang bị chặn: không lộ nút nào ngoài phạm vi.
- [x] Mỗi lượt xem ghi `events.process_tree` trước khi trả.
- [x] Đi được bằng phím mũi tên; trình đọc màn hình đọc được tầng và loại liên kết.

## Comments

Bằng chứng theo thứ tự các dòng ở trên (`test/integration/process_tree_test.go` là `TestProcessTree`, trừ chỗ ghi khác):

1. `events.spec` "mở cây tiến trình từ chi tiết sự kiện…", `alerts.spec` "sự kiện mẫu loại tiến trình mở thẳng được cây tiến trình".
2. Agent giả lập đã gửi chuỗi explorer → Word → cmd trước ba lần certutil (`TestCertutilParentsLeadToCertutil`); bài con "chuỗi cha con quanh certutil…" dựng đúng chuỗi. **Chưa chạy trên lab**, nên ô này để trống; kiểm ở ticket 37.
3. Bài con "PID dùng lại và cha kết thúc trước khi con ra đời…".
4. Bài con "sự kiện khác loại tiến trình…" và "chuỗi cha con quanh certutil…", `events.spec` như dòng 1.
5. Bài con "quá 10 tầng cha, 3 tầng con hay 200 nút…".
6. Bài con "hết giờ thì trả phần đã dựng…".
7. Bài con "ngoài nhóm và đang bị chặn thì không lộ".
8. Bài con "chuỗi cha con quanh certutil…" (đọc lại bản ghi kiểm toán), `TestProcessTreeRoute` (gateway).
9. `process-tree.test.ts` "đi bằng phím mũi tên…", `events.spec` như dòng 1 (`aria-level`, tên nút ghi loại liên kết). Chưa thử bằng trình đọc màn hình thật.

Đã chạy: `make check-fast`, `make console-check`, bài tích hợp của phần sự kiện và luật phát hiện.

**24/12/2026** (ticket 37) Ô "lab thấy đủ chuỗi": `make lab-smoke` đạt, cây của một sự kiện `certutil` có explorer → Word → cmd → certutil.
