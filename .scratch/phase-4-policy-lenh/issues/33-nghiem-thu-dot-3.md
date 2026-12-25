# 33: Nghiệm thu Đợt 3

**What to build:** Đợt 3 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Đợt 2. Xem [spec Phase 4](../spec.md), mục Testing Decisions.

**Blocked by:** [30 · Bản kê tự sửa danh sách tệp cách ly](30-ban-ke-tu-sua-danh-sach.md), [32 · Xem và gỡ ngoại lệ tệp](32-xem-va-go-ngoai-le-tep.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke` có ca cách ly, khôi phục và quét lại.
- [ ] `make lab-console` có ca loại trừ sai định dạng, chặn ứng dụng, khôi phục từ cảnh báo, gỡ ngoại lệ và Read-only.
- [ ] `make lab-upgrade` nâng từ Đợt 2: lịch quét đang có không đổi, Agent bản cũ vẫn gửi được sự kiện cách ly. Đã thử đường lùi.
- [ ] Khôi phục database về trước khi tạo ngoại lệ: danh sách và ngoại lệ về đúng theo LLD.
- [ ] 04.3 mục 9.4 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật.
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [ ] `make check` đạt.
