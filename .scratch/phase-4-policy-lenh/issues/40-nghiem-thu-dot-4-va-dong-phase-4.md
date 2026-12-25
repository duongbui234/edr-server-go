# 40: Nghiệm thu Đợt 4 và đóng Phase 4

**What to build:** Cả Phase 4 chạy được trên lab từ đầu tới cuối, nâng cấp được từ cuối Phase 3, và có bản hướng dẫn đọc. Xem [spec Phase 4](../spec.md), mục Testing Decisions và ngưỡng Q32.

**Blocked by:** [33 · Nghiệm thu Đợt 3](33-nghiem-thu-dot-3.md), [36 · Cài lại trên Máy đã huỷ đăng ký](36-cai-lai-tren-may-da-huy-dang-ky.md), [38 · Biết Máy đã gỡ hay chưa](38-biet-may-da-go-hay-chua.md), [39 · Cấp lại bí mật mã gỡ](39-cap-lai-bi-mat-ma-go.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke` có ca huỷ đăng ký, lấy mã gỡ và gỡ.
- [ ] `make lab-console` có ca huỷ đăng ký, mã gỡ chỉ hiện một lần, cấp lại bí mật, và quyền của ba vai trò.
- [ ] `make lab-upgrade` nâng thẳng từ cuối Phase 3 có dữ liệu: nhóm nằm dưới nhóm gốc, không Máy nào đổi hành vi, luật và cảnh báo vẫn chạy.
- [ ] Bốn ngưỡng Q32 đo lại trên bản cuối và đều đạt.
- [ ] Mọi dòng ở bảng Ca bắt buộc của spec có bằng chứng.
- [ ] Đã chạy quy trình khôi phục PostgreSQL của Agent Management với đủ lệnh, policy, ngoại lệ và mã gỡ.
- [ ] 04.3 mục 9.3, 9.4, 9.7 và 9.12 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. 06.11 việc mở 7 và 8 đã đóng.
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [ ] Có bản tóm tắt và hướng dẫn đọc Phase 4 theo `docs/agents/phase-guide.md`, liên kết từ `README.md`.
- [ ] `make check` đạt.
