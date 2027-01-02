# 36: Nghiệm thu và đóng Phase 6

**What to build:** Cả Phase 6 chạy được trên lab từ đầu tới cuối, có số đo cho mọi ngưỡng và có bản hướng dẫn đọc. Xem [spec Phase 6](../spec.md), mục Testing Decisions và ngưỡng Q35.

**Blocked by:** [11 · Cả nhóm cùng tải mà sự kiện vẫn về đều](11-ca-nhom-cung-tai.md), [18 · Giữ lại bản bất thường và nhắc khi quá lâu không có bản mới](18-giu-lai-ban-bat-thuong.md), [35 · Nâng cấp từ cuối Phase 5 và khôi phục database](35-nang-cap-va-khoi-phuc.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke` có một ca đầu cuối cho mỗi loại gói và một báo cáo.
- [ ] `make lab-console` có trang Gói cập nhật, phiên bản đích, bộ nhận diện, gói luật, Dashboard, Báo cáo, với ba vai trò và bàn phím.
- [ ] Mười ngưỡng Q35 đo lại trên bản cuối. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [ ] Ngưỡng `Ack` p95 khi 100 Agent cùng tải gói đo lại trên máy không chạy việc khác, và tìm lý do 10–17% số lô bị Gateway bảo gửi lại sau 1 giây khi chưa ai tải (Q46, ticket 11).
- [ ] Mọi dòng ở bảng Ca bắt buộc trong spec có bằng chứng.
- [ ] 04.3 mục 9.5, 9.6, 9.10, 11.5, 11.6 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. [Danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) và phần mô tả lab ở `AGENTS.md` sửa theo mã.
- [ ] Bộ cài Windows, bộ máy quét và bộ nhận diện thật ghi "chưa chứng minh" và chuyển sang việc 7.4 (Q1).
- [ ] Code review cả phase theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [ ] Có bản tóm tắt và hướng dẫn đọc Phase 6 theo `docs/agents/phase-guide.md`, liên kết từ `README.md`.
- [ ] Mô tả PR chỉ rõ thứ tự đọc (Q34). `make check` đạt.
- [ ] Cột "Ghi ở" của bảng quyết định Phase 6 trong [kế hoạch](../../../docs/04-ke-hoach-trien-khai-backend-va-console.md) dẫn tới đúng mục của LLD đã viết, thay cho tên chung như "LLD bộ nhận diện".
