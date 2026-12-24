# 37: Nghiệm thu Đợt 5

**What to build:** Đợt 5 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Đợt 4. Xem [spec Phase 3](../spec.md), mục Testing Decisions, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 12, 13, 15.

**Blocked by:** [29 · Cột tìm kiếm trong kho sự kiện](29-cot-tim-kiem-trong-kho.md), [30 · Tìm sự kiện bằng câu truy vấn](30-tim-su-kien-bang-cau-truy-van.md), [31 · Đếm sự kiện bằng `stats count by`](31-dem-su-kien-bang-stats.md), [32 · Truy vấn đã lưu và chia sẻ](32-truy-van-da-luu.md), [33 · Xuất sự kiện ra CSV và JSON chạy nền](33-xuat-su-kien-chay-nen.md), [34 · Xuất tệp an toàn](34-xuat-tep-an-toan.md), [35 · Cây tiến trình](35-cay-tien-trinh.md), [36 · Nối cây tiến trình chắc chắn bằng giờ tạo của tiến trình cha](36-gio-tao-tien-trinh-cha.md)

**Status:** resolved

- [x] `make lab-smoke`: `certutil` trên Agent giả lập được thấy ở cả bốn chỗ: tìm, đếm, cây tiến trình, tệp xuất.
- [x] `make lab-console` có ca trang Sự kiện, truy vấn đã lưu, tệp xuất và cây tiến trình, gồm Read-only và người bị giới hạn nhóm Máy.
- [x] `make lab-upgrade` nâng từ Đợt 4: sự kiện cũ tìm được bằng câu mới, luật đang chạy không sót cảnh báo.
- [x] Số đo ở LLD 9.9 mục 3, 6 và 9 được đo lại trên lab; việc mở 4 cập nhật.
- [x] 04.3 mục 9.9 cập nhật dòng `Hiện trạng` và sơ đồ nếu có khung nét đứt thành thật.
- [x] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi rõ lý do.
- [x] `make check` đạt.

## Comments

**24/12/2026** Bằng chứng theo từng ô:

1. `make lab-smoke` đạt: `certutil` của Agent giả lập được thấy khi tìm, đếm, trong cây tiến trình và trong tệp JSON Lines; Prometheus giữ `edr_event_export_stored_bytes`.
2. `make lab-console` đạt 18/18. Ca 18 đi qua trang Sự kiện, cây tiến trình, tệp xuất, truy vấn đã lưu, Read-only và người bị giới hạn nhóm Máy.
3. `make lab-upgrade` đạt, thêm `scripts/lab-upgrade-phase3-dot4.sh` bắt đầu ở `241a594` (Đợt 4): sau nâng cấp, sự kiện chờ luật thành một cảnh báo số lần 3, cảnh báo cũ không bị đếm lại, sáu sự kiện cũ tìm được bằng `process.cmd_line`.
4. LLD 9.9 mục 3, 6, 9 và việc mở 4: đo lại trên 17,28 triệu sự kiện qua API của lab. Lượt đo phát hiện đếm mọi sự kiện của 24 giờ quá hạn 30 giây vì lát đếm cứ giãn ra rồi hết bộ nhớ; đã sửa, còn 17,3–17,8 giây.
5. 04.3 v1.5: mục 8.1, 9.9, 11.5. Không có khung nét đứt nào phải đổi.
6. Code review hai hướng (chuẩn và spec) trên toàn bộ Đợt 5. Đã sửa, có bài thử đỏ trước cho các lỗi hành vi:
   - Lượt tìm: câu thứ hai của một lô chỉ được phần giờ còn lại.
   - Cây: bản gửi lại không chiếm chỗ trong 1.000 ứng viên của một tầng; nút cha có giờ kết thúc.
   - Việc xuất: lượt dọn chạy riêng; việc không đọc lại được nhóm hay khoảng chặn thì hỏng ngay; nhả việc có hạn; yêu cầu tạo việc thứ hai bị từ chối trước khi hỏi kho.
   - Bảng đếm: mở một nhóm thì tìm đúng khoảng đã đếm (`EventCounts.from`, `to`).
   - Dòng kho đọc không được tính là lỗi vĩnh viễn.
   - Chữ trên Console nói trần và hạn giữ tệp là giá trị mặc định.
   - Gộp đoạn lặp, bổ sung chú thích.

   Giữ nguyên, có lý do: ba hook `useCanWriteRules`, `useCanSaveQueries`, `useCanExport` giống nhau nhưng là ba quyền riêng, đổi độc lập.
7. `make check` đạt.
