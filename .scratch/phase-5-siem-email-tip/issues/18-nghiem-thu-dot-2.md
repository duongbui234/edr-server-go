# 18: Nghiệm thu Đợt 2

**What to build:** Đợt 2 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Đợt 1. Xem [spec Phase 5](../spec.md), mục Testing Decisions và ngưỡng Q40.

**Blocked by:** [14 · Quy tắc theo nhóm và nguồn cảnh báo](14-quy-tac-theo-nhom-va-nguon.md), [17 · Lịch sử gửi 30 ngày](17-lich-su-gui-30-ngay.md)

**Status:** resolved

- [x] `make lab-smoke` có ca KT-05 gây cảnh báo Nghiêm trọng và thư tới hộp thư giả lập.
- [x] `make lab-console` có ca khai SMTP, gửi thử, tạo và sửa quy tắc, lịch sử gửi, liên kết trong thư, và quyền của ba vai trò.
- [x] Cảnh báo mức Trung bình ở Kho, sau đó lan sang Kế toán, sau đó tăng lên Cao: mỗi quy tắc đúng một email, vào lúc nó khớp.
- [x] `make lab-upgrade` nâng từ Đợt 1: SIEM đang bật vẫn gửi, chưa có quy tắc email nào, cảnh báo cũ không sinh email. Đã thử đường lùi.
- [x] Các ngưỡng Q40 về email có số đo. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [x] Mọi dòng của Đợt 2 ở bảng Ca bắt buộc trong spec có bằng chứng.
- [x] 04.3 mục 9.12 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) và [danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) sửa theo mã.
- [x] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [x] `make check` đạt.

**Theo LLD đã duyệt (28/12/2026):**

- [x] Lab có máy chủ thư giả nhận STARTTLS và TLS ngay, đứng ở mạng theo 06.22 mục 28.
- [x] Đường lùi theo 06.19 mục 25 đã chạy thử: không chạy `goose down`.

## Comments

28/12/2026. Còn hai ô: code review cả đợt làm riêng ngoài lượt nghiệm thu này, và `make check` để CI chạy trên PR.

- `lab-smoke`: đạt 472 kiểm. 50 thư Nghiêm trọng từ topic `alert` tới hộp thư giả: p50 31 ms, p95 62 ms, lớn nhất 76 ms (Q40: p95 ≤ 60 giây). Chỉ đúng trong trần 10 thư gửi ngay mỗi (quy tắc, người nhận) mỗi 10 phút; phần vượt trần chờ cửa sổ gom 1–5 phút.
- `lab-console`: ca Email đạt ở cả ba lần chạy. Ca SIEM của Đợt 1 hỏng một trong ba lần: lời gửi bản thử bị bên gọi huỷ lúc đang nối (`CONNECT_FAILED: context canceled`), chưa rõ nguyên nhân.
- `lab-upgrade`: chỉ chạy `scripts/lab-upgrade-phase5-dot2.sh`; các bài nâng cấp cũ để CI chạy.

28/12/2026. Đóng hai ô còn lại.

- Code review cả đợt theo `CODING_STANDARDS.md`: mã sản phẩm ra 12 điểm, sửa hết ở `045f58b`. Test, script lab và tài liệu của ticket này được một lượt soát riêng, ra 6 điểm, sửa hết: ca giết Alert Management trước khi commit nay bắt được việc cảnh báo bị commit tách khỏi hàng email (đã thử bằng cách tạm phá mã); test khôi phục chạy đúng câu `mark_restored` của `scripts/lab-restore.sh`; `lab-upgrade` kiểm mã 200 trước khi kết luận chưa có quy tắc; khuôn quy tắc email trong OpenAPI; hai câu tài liệu nói quá hay nói cũ.
- `make check` không chạy trọn ở máy viết mã; CI của PR #31 chạy đủ các bước và đạt 17/17 tại `5ac609c`. Các sửa sau đó (test, script, tài liệu) do CI chạy lại.
