# 12: Nghiệm thu Đợt 1

**What to build:** Đợt 1 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Phase 3. Xem [spec Phase 4](../spec.md), mục Testing Decisions và ngưỡng Q32.

**Blocked by:** [07 · Huỷ lệnh chưa gửi](07-huy-lenh-chua-gui.md), [10 · Quét từ cảnh báo](10-quet-tu-canh-bao.md), [11 · Khôi phục database không chạy lại lệnh cũ](11-khoi-phuc-database-khong-chay-lai-lenh.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke` có ca quét KT-05 từ lúc bấm tới lúc có kết quả.
- [ ] Từ lúc bấm tới khi Agent đang online nhận lệnh: p95 không quá 5 giây, có số đo. Mất thông báo: không quá 90 giây.
- [ ] `make lab-console` có ca quét từ trang Máy, từ cảnh báo, nhiều Máy, huỷ lệnh và Read-only.
- [ ] `make lab-upgrade` nâng từ cuối Phase 3 theo thứ tự ở LLD, có Agent bản cũ vẫn gửi sự kiện. Đã thử đường lùi.
- [ ] 04.3 mục 9.3 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật.
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [ ] `make check` đạt.
