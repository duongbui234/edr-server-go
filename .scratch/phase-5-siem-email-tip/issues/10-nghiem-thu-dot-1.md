# 10: Nghiệm thu Đợt 1

**What to build:** Đợt 1 chạy được trên lab từ đầu tới cuối và nâng cấp được từ cuối Phase 4. Xem [spec Phase 5](../spec.md), mục Testing Decisions và ngưỡng Q40.

**Blocked by:** [05 · Từ chối kết nối sai chứng chỉ hoặc trỏ vào EDR Server](05-tu-choi-ket-noi-sai-chung-chi-hoac-vao-edr.md), [08 · Tắt, bật lại và gửi lại một khoảng giờ](08-tat-bat-lai-va-gui-lai-khoang-gio.md), [09 · Biết SIEM đang hỏng](09-biet-siem-dang-hong.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke` có ca KT-05 gây cảnh báo và dòng CEF tới bộ nhận.
- [ ] `make lab-console` có ca khai SIEM, gửi thử, tắt và bật lại, gửi lại một khoảng, Read-only và bàn phím.
- [ ] `make lab-upgrade` nâng từ cuối Phase 4 có dữ liệu: SIEM ở trạng thái chưa khai, luật và cảnh báo cũ vẫn chạy. Đã thử đường lùi.
- [ ] Các ngưỡng Q40 về SIEM có số đo. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [ ] Mọi dòng của Đợt 1 ở bảng Ca bắt buộc trong spec có bằng chứng.
- [ ] Khôi phục PostgreSQL của Integration Service về bản cũ: cấu hình và việc gửi về đúng trạng thái LLD đã nêu.
- [ ] 04.3 mục 9.10 và 11.7 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. [Danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) và phần mô tả lab ở `AGENTS.md` sửa theo mã.
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [ ] `make check` đạt.
