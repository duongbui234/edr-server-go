# 18: Nghiệm thu Đợt 2

**What to build:** Đợt 2 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Đợt 1. Xem [spec Phase 5](../spec.md), mục Testing Decisions và ngưỡng Q40.

**Blocked by:** [14 · Quy tắc theo nhóm và nguồn cảnh báo](14-quy-tac-theo-nhom-va-nguon.md), [17 · Lịch sử gửi 30 ngày](17-lich-su-gui-30-ngay.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke` có ca KT-05 gây cảnh báo Nghiêm trọng và thư tới hộp thư giả lập.
- [ ] `make lab-console` có ca khai SMTP, gửi thử, tạo và sửa quy tắc, lịch sử gửi, liên kết trong thư, và quyền của ba vai trò.
- [ ] Cảnh báo mức Trung bình ở Kho, sau đó lan sang Kế toán, sau đó tăng lên Cao: mỗi quy tắc đúng một email, vào lúc nó khớp.
- [ ] `make lab-upgrade` nâng từ Đợt 1: SIEM đang bật vẫn gửi, chưa có quy tắc email nào, cảnh báo cũ không sinh email. Đã thử đường lùi.
- [ ] Các ngưỡng Q40 về email có số đo. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [ ] Mọi dòng của Đợt 2 ở bảng Ca bắt buộc trong spec có bằng chứng.
- [ ] 04.3 mục 9.12 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) và [danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) sửa theo mã.
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [ ] `make check` đạt.

**Theo LLD đã duyệt (28/12/2026):**

- [ ] Lab có máy chủ thư giả nhận STARTTLS và TLS ngay, đứng ở mạng theo 06.22 mục 28.
- [ ] Đường lùi theo 06.19 mục 25 đã chạy thử: không chạy `goose down`.
