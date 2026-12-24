# 37: Nghiệm thu Đợt 5

**What to build:** Đợt 5 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Đợt 4. Xem [spec Phase 3](../spec.md), mục Testing Decisions, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 12, 13, 15.

**Blocked by:** [29 · Cột tìm kiếm trong kho sự kiện](29-cot-tim-kiem-trong-kho.md), [30 · Tìm sự kiện bằng câu truy vấn](30-tim-su-kien-bang-cau-truy-van.md), [31 · Đếm sự kiện bằng `stats count by`](31-dem-su-kien-bang-stats.md), [32 · Truy vấn đã lưu và chia sẻ](32-truy-van-da-luu.md), [33 · Xuất sự kiện ra CSV và JSON chạy nền](33-xuat-su-kien-chay-nen.md), [34 · Xuất tệp an toàn](34-xuat-tep-an-toan.md), [35 · Cây tiến trình](35-cay-tien-trinh.md), [36 · Nối cây tiến trình chắc chắn bằng giờ tạo của tiến trình cha](36-gio-tao-tien-trinh-cha.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke`: `certutil` trên Agent giả lập được thấy ở cả bốn chỗ: tìm, đếm, cây tiến trình, tệp xuất.
- [ ] `make lab-console` có ca trang Sự kiện, truy vấn đã lưu, tệp xuất và cây tiến trình, gồm Read-only và người bị giới hạn nhóm Máy.
- [ ] `make lab-upgrade` nâng từ Đợt 4: sự kiện cũ tìm được bằng câu mới, luật đang chạy không sót cảnh báo.
- [ ] Số đo ở LLD 9.9 mục 3, 6 và 9 được đo lại trên lab; việc mở 4 cập nhật.
- [ ] 04.3 mục 9.9 cập nhật dòng `Hiện trạng` và sơ đồ nếu có khung nét đứt thành thật.
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi rõ lý do.
- [ ] `make check` đạt.
