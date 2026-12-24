# 44: Nghiệm thu Đợt 6 và đóng Phase 3

**What to build:** Đợt 6 chạy được trên lab từ đầu tới cuối, nâng cấp được từ Đợt 5, và có bản hướng dẫn đọc cho cả Phase 3. Xem [spec Phase 3](../spec.md), mục Testing Decisions, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 10, 11, 13.

**Blocked by:** [38 · Nhập danh sách IoC từ tệp CSV](38-nhap-danh-sach-ioc.md), [39 · Thu hồi, loại trừ IoC và xoá danh sách](39-thu-hoi-loai-tru-ioc.md), [40 · Sự kiện mới khớp IoC thành cảnh báo](40-su-kien-moi-khop-ioc-thanh-canh-bao.md), [41 · Một IoC ồn không làm im các IoC khác](41-ioc-on-khong-lam-im-ioc-khac.md), [42 · Đối chiếu IoC mới với 7 ngày đã qua](42-doi-chieu-lui-7-ngay.md), [43 · Đi lại giữa cảnh báo và IoC](43-di-lai-giua-canh-bao-va-ioc.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke`: Agent giả lập chạy một tệp, sau đó nhập mã băm của tệp; có cảnh báo cho sự kiện cũ, rồi cho sự kiện mới.
- [ ] `make lab-console` có ca nhập tệp đúng, nhập tệp sai, thu hồi, loại trừ và Read-only; nhập được chỉ bằng bàn phím.
- [ ] `make lab-upgrade` nâng từ Đợt 5 theo thứ tự triển khai ở 06.17 mục 10; luật đang chạy không có khoảng trống mới.
- [ ] Đã thử đường lùi ở 06.17 mục 10: tạm dừng luật "Đối chiếu IoC", lùi Detection engine, luật của SOC vẫn chạy.
- [ ] 04.3 mục 9.10 và 9.11 cập nhật dòng `Hiện trạng` và sơ đồ nếu có khung nét đứt thành thật.
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi rõ lý do.
- [ ] Có bản tóm tắt và hướng dẫn đọc Phase 3 theo `docs/agents/phase-guide.md`, liên kết từ `README.md`.
- [ ] `make check` đạt.
