# 15: LLD bộ nhận diện và tình trạng lớp bảo vệ

**What to build:** Phần thiết kế nối vào 06.20: vòng đời một bản bộ nhận diện từ lúc phát hành tới lúc bị thay, và cách Agent báo lớp bảo vệ có đang bật không. LLD được duyệt trước khi viết mã của ticket 16–20. Xem [spec Phase 6](../spec.md), nhu cầu 32–47, mục Bộ nhận diện, Cảnh báo hệ thống.

**Blocked by:** [08 · LLD nâng cấp Agent](08-lld-nang-cap-agent.md)

**Status:** resolved

- [x] Có bảng trạng thái: trong kho, đang thử, đang phát hành, bản trước, bị giữ lại, bị đánh dấu lỗi. Ai chuyển, theo đồng hồ nào.
- [x] Có hợp đồng Agent cho bản đang nạp, lỗi nạp và tình trạng lớp bảo vệ, kèm cách xử lý Agent cũ.
- [x] Chốt điểm (d), (f) và phần bộ nhận diện của điểm (j) ở mục Further Notes của spec.
- [x] Nêu khi nào Agent Management trả lời một gói đang được dùng hoặc đã bị thay, cho việc xoá ở 06.20 mục 7.2 và 8.1.
- [x] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [x] LLD đã duyệt. Ticket 16–20 sửa lại nếu LLD đổi yêu cầu.

**Kết quả (30/12/2026):** hai LLD tự duyệt. [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện) mục 20 tới 40 cho bộ nhận diện, ba mươi bốn điểm Đ13–Đ46, sau bốn vòng review độc lập, cùng [ADR 0023](../../../docs/adr/0023-hoi-truoc-khi-nap-bo-nhan-dien.md). [LLD 9.4](../../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ) mục 18 tới 29 cho lớp bảo vệ, mười điểm Đ13–Đ22, sau ba vòng. Sửa theo LLD: ticket 16–20, 25, 26, 35.

- Điểm (d) ở 06.20 mục 24.2 và 27.3, điểm (f) ở LLD 9.4 mục 22.3, điểm (j) ở 06.20 mục 22, 26.4 và 27.4.
- Năm câu hỏi lại đã có trả lời (người dùng, 30/12/2026): Q39 cho Máy thử im lặng (06.20 mục 20.3), Q40–Q42 cho lớp bảo vệ, Q43 cho Máy chưa từng có bộ nhận diện (LLD 9.4 mục 18.3).
- Đã chạy thử: migration, SQL và các ca tranh chấp trên PostgreSQL 16.16; Protobuf; mô hình của cả hai phần. Chưa chạy bằng mã thật: hành vi của Agent, trang, khôi phục database.
- Reviewer vòng 4 của 06.20 không đòi vòng sau; các kịch bản của vòng đó đã chạy lại trên bản sửa. Phần sửa theo vòng 3 của LLD 9.4 chỉ được kiểm bằng mô hình và SQL.
- Còn nợ: cột "Ghi ở" của các dòng Q ở kế hoạch, sửa lúc gộp vào `phase6/dot-1` (06.20 mục 37, LLD 9.4 mục 28).
