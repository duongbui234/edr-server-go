# 06 – Thiết kế chi tiết EDR Server

Các LLD này chi tiết hoá [trang kiến trúc backend](../03-kien-truc-backend.md) (04.3). Ranh giới container trong mã theo [ADR 0001](../adr/0001-mot-go-module-ranh-gioi-container-do-linter-ep.md). "04.3 v0.N" trong các dòng thay đổi là phiên bản của trang trước, không nằm trong repo. Bộ tài liệu dưới đây phục vụ [kế hoạch backend và Web Console](../04-ke-hoach-trien-khai-backend-va-console.md). Trạng thái từng phần được ghi trong LLD.

**Thay đổi 19/12/2026** Người dùng duyệt bộ thiết kế cho Phase 1 theo 04.3 v0.8. Sửa theo: danh mục nền tảng, 06.23, phần bổ sung 06.1 và 06.11. Chưa sửa theo: LLD chính thức ngoài repo, hợp đồng với EDR Agent Windows và đối chiếu tiêu chuẩn.

**Thay đổi 19/12/2026** Theo xác nhận của người dùng về 04.3 v0.9 và [Q1–Q51](../04-ke-hoach-trien-khai-backend-va-console.md). Sửa theo: 06.1, 06.4, 06.23, LLD 9.1 và kiểm tra bản nháp. Chưa sửa theo: mã triển khai, schema chung với EDR Agent Windows, tài liệu chính thức ngoài repo và số đo R6/R7/R9.

**Thay đổi 19/12/2026** Theo yêu cầu của người dùng sau review Phase 2 (S1–S3, F1–F9), 04.3 v0.10. Sửa theo: phạm vi duyệt, kiểm mẫu và bốn LLD dưới đây. Chưa sửa theo: API và pipeline chạy thật, kết quả đo tải.

**Thay đổi 19/12/2026** Theo review lần 2 và lần 3 bộ LLD Phase 2 (người dùng, 19/12/2026: từ chối hàng đợi đã nghỉ; khôi phục PostgreSQL trong lab là bảo trì có kế hoạch; Event sink giữ thử lại không giới hạn), 04.3 v0.11. Sửa theo: 06.1, 06.4, 06.23, LLD 9.1, ADR 0010–0011, phạm vi duyệt, kiểm tra bản nháp và kết quả kiểm mẫu. Chưa sửa theo: proto trong repo, mã triển khai và hợp đồng với EDR Agent về hàng đợi đã nghỉ.

**Thay đổi 20/12/2026** Techlead đã duyệt bộ LLD Phase 2 (Techlead, theo người dùng, 20/12/2026; spec Phase 2, Further Notes). Sửa theo: phạm vi duyệt Phase 2; dòng trạng thái của 06.1, 06.4, 06.23 (phần Phase 2) và LLD 9.1. Chưa sửa theo: các đề xuất còn ghi “chưa chốt” trong từng LLD, chờ quyết định riêng.

**Thay đổi 20/12/2026** Lượt sửa cuối Phase 2, theo review tài liệu (trục E C8). Mục “Kiểm tra bản nháp” liệt kê đủ mười khối Protobuf mà `make proto-sync` đối chiếu, gồm khối SCAN của 06.4 và khối Event Search của 06.23; mục “Phạm vi duyệt Phase 2” ghi phiên bản 04.3 mà từng LLD ghim sau lần duyệt. Sửa theo: kiểm tra bản nháp, phạm vi duyệt Phase 2. Chưa sửa theo: không có.

**Thay đổi 22/12/2026** Thêm bản nháp 06.16 cho Phase 3. **Đã chốt** (người dùng, 22/12/2026): người dùng duyệt LLD của Phase 3, không cần Techlead. Sửa theo: danh mục tính năng, kiểm tra bản nháp. Chưa sửa theo: 04.3 và ADR theo bảy thay đổi ở 06.16 mục 1.3, chờ duyệt.

**Thay đổi 22/12/2026** **Đã chốt** (người dùng, 22/12/2026): duyệt 06.16 cùng bảy thay đổi 04.3. Sửa theo: danh mục tính năng, 04.3 v0.14, ADR 0001, 0011, 0013, 06.4. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên. Chưa sửa theo: các việc còn mở ở 06.16 mục 15.

**Thay đổi 22/12/2026** Thêm bản nháp 06.19 cho Phase 3, chờ người dùng duyệt. Sửa theo: danh mục tính năng, kiểm tra bản nháp, kết quả kiểm mẫu. Chưa sửa theo: 06.16, 06.23, 06.4, 04.3, ADR 0001 và 0005, GLOSSARY theo sáu thay đổi ở 06.19 mục 1.3, sửa sau khi duyệt.

**Thay đổi 22/12/2026** **Đã chốt** (người dùng, 22/12/2026): duyệt 06.19 cùng sáu thay đổi kèm theo. Sửa theo: danh mục tính năng, 04.3 v0.15, 06.16, 06.23, 06.4, ADR 0001 và 0005, GLOSSARY, `CODING_STANDARDS.md`. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên. Chưa sửa theo: các việc còn mở ở 06.19 mục 15 và những phần sửa cùng mã nêu trong từng LLD.

**Thay đổi 22/12/2026** Triển khai 06.19 bước 3. Sửa theo: 06.19 mục 3.4, 8, 11, 13, 14; kết quả kiểm mẫu 06.19. Chưa sửa theo: không có.

**Thay đổi 22/12/2026** Triển khai 06.16 bước 2 (`internal/eventread`). Sửa theo: 06.16 mục 9, 14. Chưa sửa theo: không có.

**Thay đổi 22/12/2026** Triển khai 06.16 bước 3 (migration `00002`, tài khoản `edr_detection`). Sửa theo: 06.16 mục 4.1, 4.3, 14; 06.4 mục 4. Chưa sửa theo: không có.

**Thay đổi 22/12/2026** Triển khai phần sổ khớp của 06.16 bước 4 (`internal/detectionengine/ledger`). Sửa theo: 06.16 mục 3.4, 4.2, 4.7, 6.1, 6.2, 6.3, 8.1, 9, 11, 13, 14. Chưa sửa theo: không có.

**Thay đổi 22/12/2026** Triển khai khung dịch vụ của 06.16, hết bước 4. Sửa theo: 06.16 mục 10, 12, 14, 15; 06.1, 06.11, 06.23, LLD 9.1. Chưa sửa theo: không có.

**Thay đổi 22/12/2026** Dự án thành edr-server-go, dự án cá nhân (người dùng, 22/12/2026). (1) Tên sản phẩm, tiền tố binary, biến môi trường, topic header, trường mở rộng và tiền tố băm đổi sang `edr`. (2) Ba trang kiến trúc 04.1–04.3 không thuộc repo này nên các liên kết tới chúng thành chữ thường. Sửa theo: mọi LLD, kế hoạch, ADR, hướng dẫn phase, mã và fixture. Chưa sửa theo: chưa có trang kiến trúc riêng thay cho 04.3.

**Thay đổi 22/12/2026** Thêm [trang kiến trúc backend](../03-kien-truc-backend.md) (04.3 v1.0) viết lại cho repo này, giữ số mục và số bước của trang trước. Sửa theo: đoạn mở đầu, README, AGENTS.md. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên. Chưa sửa theo: dòng `HLD cha` của từng LLD còn ghim phiên bản của trang trước; đổi khi LLD đó được sửa lần tới.

**Thay đổi 22/12/2026** Bỏ mã yêu cầu `TS-…`, tên tiêu chuẩn và tên bộ máy quét của dự án trước khỏi tài liệu (người dùng, 22/12/2026); lý do được viết thẳng tại chỗ. Không đổi thiết kế. Sửa theo: 06.1, 06.4, LLD 9.1, 06.11, 06.16, 06.19, 06.23, kế hoạch, ADR 0011, 04.3 phụ lục, bản nháp trong `.scratch/`, chú thích Go. Chưa sửa theo: chú thích trong năm tệp migration đã có trên `main`, vì migration đã phát hành thì không sửa.

**Thay đổi 23/12/2026** Triển khai phần đọc kho của 06.16 bước 5 (`internal/pipe`, `eventread.Scan`). Sửa theo: 06.16 mục 3.3, 4.4, 4.7, 9, 14, việc mở 11; ví dụ ở 06.19 mục 3.1. Chưa sửa theo: không có.

**Thay đổi 23/12/2026** Triển khai phần xem của 06.19 bước 4 (danh sách, chi tiết, trang Cảnh báo). Sửa theo: 06.19 mục 6.1, 6.4, 8, 9, 10, 12, 13, 14; 06.23 mục 3; cách kiểm khối Protobuf của 06.19 ở dưới. Chưa sửa theo: không có.

**Thay đổi 23/12/2026** Triển khai 06.16 bước 6 (luật đếm). Sửa theo: 06.16 mục 3.3, 4.2, 4.4, 4.5, 4.7, 9, 13, 14, việc mở 11. Chưa sửa theo: không có.

**Thay đổi 23/12/2026** Triển khai phần xem của 06.16 bước 7 (trang Luật). `make proto-sync` so thêm khối Protobuf đầu của 06.16 mục 10, khối sau giữ phần chưa làm. Sửa theo: kiểm tra bản nháp; `scripts/proto-sync.sh`; 06.16 mục 10. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Thêm bản nháp kiểm toán gom của Phase 3 vào [06.23 mục 8](23-danh-tinh-va-quan-tri.md#8-kiểm-toán-gom-phase-3-đợt-4), chờ người dùng duyệt. Sửa theo: danh mục, kiểm tra bản nháp. Chưa sửa theo: 04.3, 06.4, ADR 0014, `CODING_STANDARDS.md`, GLOSSARY; sửa sau khi duyệt (06.23 mục 8.11).

**Thay đổi 24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8. Sửa theo: 04.3 mục 9.8 và 12.1, 06.4 mục 1, ADR 0014, `CODING_STANDARDS.md`, GLOSSARY, danh mục. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên.

**Thay đổi 24/12/2026** Thêm [LLD 9.9](09-09-tra-cuu-nang-cao.md) và [06.17](17-ioc.md) cho Đợt 5 và Đợt 6 của Phase 3. **Đã chốt** (người dùng, 24/12/2026): duyệt cả hai. Sửa theo: danh mục, kiểm tra bản nháp. Chưa sửa theo: các tài liệu ở LLD 9.9 mục 14 và 06.17 mục 12, sửa ở ticket đầu của mỗi đợt.
**Thay đổi 25/12/2026** Đóng Phase 3 (ticket 44): trạng thái của LLD 9.9 và 06.17 theo mã đã có. Sửa theo: danh mục tính năng, kiểm tra bản nháp, 06.17. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** **Đã chốt** (người dùng, 25/12/2026): người dùng duyệt LLD từng đợt của Phase 4 trước khi viết mã (Q9 ở [kế hoạch triển khai](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-4)). Quy định viết LLD gom về [một hướng dẫn](../agents/lld-guide.md). Sửa theo: đoạn về cách duyệt LLD, `AGENTS.md`. Chưa sửa theo: danh mục tính năng, thêm dòng khi có LLD của Đợt 1.

**Thay đổi 25/12/2026** Thêm bản nháp [LLD luồng 9.3](09-03-gui-xuong-agent.md) cho Đợt 1 của Phase 4 (ticket 01), chờ người dùng duyệt. Sửa theo: danh mục tính năng, kiểm tra bản nháp. Chưa sửa theo: các tài liệu ở mục 13 của bản nháp, sửa sau khi duyệt.

**Thay đổi 25/12/2026** **Đã chốt** (người dùng, 25/12/2026): duyệt LLD luồng 9.3 phần lệnh, gồm mười điểm Đ1–Đ10. Sửa theo: danh mục tính năng. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên, trừ các khối Protobuf đổi cùng mã.

**Thay đổi 25/12/2026** Thêm bản nháp phần nhóm và policy vào [LLD luồng 9.3](09-03-gui-xuong-agent.md#phần-hai--nhóm-và-policy) cho Đợt 2 của Phase 4 (ticket 13), chờ người dùng duyệt. Sửa theo: danh mục tính năng, kiểm tra bản nháp. Chưa sửa theo: các tài liệu ở mục 30 của bản nháp, sửa sau khi duyệt.

**Thay đổi 25/12/2026** **Đã chốt** (người dùng, 25/12/2026): duyệt phần nhóm và policy của LLD luồng 9.3, gồm chín điểm Đ11–Đ19. Sửa theo: danh mục tính năng. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên.

**Thay đổi 26/12/2026** Thêm bản nháp [LLD luồng 9.4](09-04-ket-qua-bao-ve-tai-may.md) cho Đợt 3 của Phase 4 (ticket 26), chờ người dùng duyệt. Sửa theo: danh mục tính năng, kiểm tra bản nháp. Chưa sửa theo: các tài liệu ở mục 14 của bản nháp, sửa sau khi duyệt.

**Thay đổi 26/12/2026** **Đã chốt** (người dùng, 26/12/2026): duyệt LLD luồng 9.4, gồm mười một điểm Đ1–Đ11. Sửa theo: danh mục tính năng. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên, trừ các tài liệu đổi cùng mã.

**Thay đổi 26/12/2026** Nghiệm thu Đợt 3 của Phase 4 (ticket 33): LLD luồng 9.4 đã có mã. Sửa theo: danh mục tính năng. Dòng này giải quyết phần "trừ các tài liệu đổi cùng mã" của dòng trên. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Thêm bản nháp [LLD luồng 9.7](09-07-vong-doi-agent.md) cho Đợt 4 của Phase 4 (ticket 34), chờ người dùng duyệt. Sửa theo: danh mục tính năng, kiểm tra bản nháp. Chưa sửa theo: các tài liệu ở mục 14 của bản nháp, sửa sau khi duyệt.

**Thay đổi 26/12/2026** **Đã chốt** (người dùng, 26/12/2026): duyệt LLD luồng 9.7, gồm mười hai điểm Đ1–Đ12. Sửa theo: danh mục tính năng. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên, trừ các tài liệu đổi cùng mã.

**Thay đổi 26/12/2026** Nghiệm thu Đợt 4 của Phase 4 (ticket 40): LLD luồng 9.7 đã có mã. **Đã chốt** (người dùng, 26/12/2026) chín điểm phát sinh khi viết mã. Sửa theo: danh mục tính năng. Dòng này giải quyết phần "trừ các tài liệu đổi cùng mã" của dòng trên. Chưa sửa theo: không có.

**Thay đổi 27/12/2026** Theo ba vòng hỏi [Phase 5](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5) (người dùng, 27/12/2026). Sửa theo: 06.4 mục 1, 06.17 mục 1, 3.4 và việc mở 2, 06.19 mục 7 và việc mở 7, 06.23 mục 1.2. Chưa sửa theo: ba LLD của Phase 5 (Integration Service và gửi SIEM, email, nguồn IoC) chưa viết, mỗi đợt một bản.

**Thay đổi 28/12/2026** Thêm 06.22 cho Đợt 1 của Phase 5. **Đã chốt** (tự duyệt, 28/12/2026): mười hai điểm ở mục 1.2 của LLD. Sửa theo: danh mục tính năng, kiểm tra bản nháp. Chưa sửa theo: các tài liệu ở 06.22 mục 15, sửa cùng mã.

**Thay đổi 28/12/2026** Duyệt phần email của Đợt 2 trong 06.19 và 06.22 (tự duyệt, 28/12/2026, sau bốn lượt review độc lập). Sửa theo: danh mục tính năng, kiểm tra bản nháp, 04.3 v1.27, 06.23 mục 1.2, GLOSSARY, ticket 11–18. Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Thêm bản nháp phần nguồn IoC của Đợt 3 của Phase 5 vào [06.22 mục 33–48](22-integration-service.md#33-nguồn-ioc-đợt-3-mục-tiêu-và-ranh-giới) và [06.17 mục 16–32](17-ioc.md#16-tệp-stix-và-danh-sách-của-nguồn-đợt-3-của-phase-5-mục-tiêu-và-ranh-giới) (ticket 19), chưa review, chưa duyệt. Sửa theo: danh mục tính năng, kiểm tra bản nháp. Chưa sửa theo: các tài liệu ở 06.22 mục 46 và 06.17 mục 30, sửa sau khi duyệt.

**Thay đổi 28/12/2026** Duyệt phần nguồn IoC của Đợt 3 trong 06.17 và 06.22 (tự duyệt, 28/12/2026, sau chín vòng review độc lập), trừ Đ53 đang chờ người dùng. Sửa theo: danh mục tính năng. Chưa sửa theo: các tài liệu ở 06.22 mục 46 và 06.17 mục 30, sửa cùng ticket viết mã.

**Thay đổi 29/12/2026** Chốt Đ53 của 06.17 (người dùng, 29/12/2026): thu hồi ở danh sách của nguồn chỉ có tác dụng ở danh sách đó. Sửa theo: danh mục tính năng. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Đóng Phase 5 (ticket 27): trạng thái của 06.17 và 06.22 theo mã đã có. Sửa theo: danh mục tính năng. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo vòng hỏi Phase 6 (người dùng, 29/12/2026): phạm vi của mã 06.20 và 06.21. Sửa theo: đoạn dưới danh mục, 06.1, 06.16, 06.23. Chưa sửa theo: các LLD của Phase 6 chưa viết.

**Thay đổi 30/12/2026** Thêm và duyệt [06.20](20-update-service.md) cho phần gói cập nhật (tự duyệt, 30/12/2026, sau năm vòng review độc lập). Sửa theo: danh mục tính năng, kiểm tra bản nháp, 04.3 v1.42, 06.1, 06.16, 06.23, ADR 0021. Chưa sửa theo: phần bộ nhận diện của 06.20 và các LLD khác của Phase 6 chưa viết.

**Thay đổi 30/12/2026** Thêm và duyệt phần gói luật của [06.16](16-detection-engine-va-luat.md#16-gói-luật-phase-6-mục-tiêu-và-ranh-giới), mục 16 tới 31 (tự duyệt, 30/12/2026, sau ba vòng review độc lập; ticket 21). Sửa theo: danh mục tính năng, kiểm tra bản nháp, 04.3 v1.43, 06.20, 06.23. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Thêm và duyệt [06.21](21-nang-cap-agent.md) (tự duyệt, 30/12/2026, sau năm vòng review độc lập; ticket 08 của Phase 6), trừ bốn chỗ đang chờ người dùng trả lời: phần 2 giờ của Đ4, Đ10, lỗi vì im lặng ở mục 7.2, việc mở 2. Sửa theo: danh mục tính năng, đoạn dưới danh mục, kiểm tra bản nháp, 04.3 v1.45, 06.1, 06.20, 06.23, LLD 9.3, ADR 0022. Chưa sửa theo: 06.19, các khối Protobuf của 06.1 và LLD 9.3, sửa cùng mã của ticket 09, 10 và 13.

**Thay đổi 30/12/2026** [06.21](21-nang-cap-agent.md): bốn chỗ ở dòng trên đã có trả lời (người dùng, 30/12/2026, Q36–Q38 của Phase 6), đều theo đề xuất; thêm mục 10.1, khoá nâng cấp sau khi khôi phục database (tự duyệt, 30/12/2026, sau review độc lập). Sửa theo: danh mục tính năng, 04.3 v1.52, 06.23, LLD 9.3, LLD 9.7. Chưa sửa theo: tuyến REST ở 06.23, sửa cùng mã của ticket 13.

**Thay đổi 30/12/2026** Ticket 09 và 10 của Phase 6: khối Protobuf của 06.1 và LLD 9.3 đã theo [06.21](21-nang-cap-agent.md), trừ `confirm_downgrade` (ticket 14); dòng này giải quyết phần đó của dòng thêm 06.21 ở trên. Sửa theo: danh mục tính năng, 04.3 v1.56, 06.1, 06.11, 06.23. Chưa sửa theo: 06.19, ở ticket 13.

**Thay đổi 30/12/2026** Thêm **bản nháp**, chưa review độc lập, chưa duyệt: phần phát hành bộ nhận diện của [06.20](20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện), mục 20 tới 40, và phần tình trạng lớp bảo vệ của [LLD 9.4](09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ), mục 18 tới 29 (ticket 15 của Phase 6). Sửa theo: danh mục tính năng, đoạn dưới danh mục, kiểm tra bản nháp. Chưa sửa theo: các tài liệu ở 06.20 mục 37 và LLD 9.4 mục 28, chờ duyệt.

**Thay đổi 30/12/2026** Hai bản nháp của ticket 15 đã qua review độc lập: phần bộ nhận diện của 06.20 một vòng, phần tình trạng lớp bảo vệ của LLD 9.4 ba vòng. Cả hai vẫn chưa duyệt, và mục 18.3 của LLD 9.4 còn chờ người dùng. Dòng này thay chữ "chưa review độc lập" của dòng trên, là điều hai LLD còn ghi ở phần "Chưa sửa theo". Sửa theo: danh mục tính năng. Chưa sửa theo: như dòng trên.

**Thay đổi 30/12/2026** Phần bộ nhận diện của 06.20 đã qua review độc lập vòng 2 và đã sửa, vẫn chưa duyệt. Sửa theo: danh mục tính năng. Chưa sửa theo: như dòng trên.

**Thay đổi 30/12/2026** Phần bộ nhận diện của 06.20 đã qua review độc lập vòng 3 và đã sửa, vẫn chưa duyệt. Sửa theo: danh mục tính năng. Chưa sửa theo: như dòng trên.

**Thay đổi 30/12/2026** Duyệt phần phát hành bộ nhận diện của [06.20](20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện), mục 20 tới 40 (tự duyệt, 30/12/2026, sau bốn vòng review độc lập; ticket 15). Dòng này giải quyết phần của 06.20 ở "Chưa sửa theo" của bốn dòng trên. Sửa theo: danh mục tính năng, đoạn dưới danh mục, 04.3 v1.59, 06.1, 06.21, ADR 0023, GLOSSARY. Chưa sửa theo: 06.19, 06.23, các khối Protobuf của 06.1 và 06.11, sửa cùng mã của ticket 16–19.

**Thay đổi 30/12/2026** Duyệt phần tình trạng lớp bảo vệ của [LLD 9.4](09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ), mục 18 tới 29 (tự duyệt, 30/12/2026, sau ba vòng review độc lập; ticket 15). Câu ở mục 18.3 đã có trả lời (người dùng, 30/12/2026, Q43): 4 giờ. Dòng này giải quyết phần của LLD 9.4 ở "Chưa sửa theo" của các dòng thêm bản nháp ở trên. Sửa theo: danh mục tính năng, đoạn dưới danh mục, 04.3 v1.59, 06.1, LLD 9.3, GLOSSARY. Chưa sửa theo: 06.19, 06.23, các khối Protobuf của 06.1 và 06.11, sửa cùng mã của ticket 20.

**Thay đổi 30/12/2026** Thêm **bản nháp**, đã sửa theo review độc lập vòng 1 tới 4 và Q45 (người dùng, 30/12/2026), chưa duyệt vì còn hai câu chờ người dùng: [LLD 9.14](09-14-dashboard-va-so-lieu-theo-ngay.md), dashboard, Máy không đạt và số liệu theo ngày (ticket 25 của Phase 6). Sửa theo: danh mục tính năng, kiểm tra bản nháp, 04.3 v1.61. Chưa sửa theo: các tài liệu ở [mục 15](09-14-dashboard-va-so-lieu-theo-ngay.md#15-tài-liệu-sửa-sau-khi-duyệt) của nó.

**Thay đổi 02/01/2027** [LLD 9.14](09-14-dashboard-va-so-lieu-theo-ngay.md) sửa theo Q47 và Q48 (người dùng, 02/01/2027). Dòng này giải quyết "còn hai câu chờ người dùng" của dòng trên; LLD vẫn là bản nháp, chờ review độc lập vòng 5. Sửa theo: danh mục tính năng. Chưa sửa theo: các tài liệu ở mục 15 của nó.

**Thay đổi 02/01/2027** Duyệt [LLD 9.14](09-14-dashboard-va-so-lieu-theo-ngay.md) (tự duyệt, 02/01/2027, sau năm vòng review độc lập; ticket 25). Dòng này giải quyết "vẫn là bản nháp" và "Chưa sửa theo" của hai dòng trên. Sửa theo: danh mục tính năng, 04.3 v1.69, GLOSSARY, 06.11, 06.19, 06.20, 06.21, 06.23, LLD 9.3, LLD 9.4. Chưa sửa theo: các khối Protobuf và phần mã, [mục 15](09-14-dashboard-va-so-lieu-theo-ngay.md#15-tài-liệu-sửa-sau-khi-duyệt) của nó ghi ticket nào sửa.

**Thay đổi 30/12/2026** Ticket 12 của Phase 6: đã có mã phần quay về bản cũ, Máy im lặng và Thử lại của [06.21](21-nang-cap-agent.md). Sửa theo: danh mục tính năng, 04.3 v1.58, 06.23. Chưa sửa theo: 06.19, ở ticket 13.

## Phạm vi duyệt Phase 2

Bộ LLD được duyệt theo 04.3 v0.11. Sau đó 06.1, 06.4 và LLD 9.1 ghim v0.13 (v0.12: Vector #24543 ở mục 9.1; v0.13: DLQ và lùi offset ở mục 12.1). Techlead duyệt phần thay đổi dưới đây trước khi viết mã. **Đã duyệt** (Techlead, theo người dùng, 20/12/2026). Phần Phase 1 đã duyệt vẫn áp dụng cho đăng ký, cấp chứng chỉ và quản trị.

| Đọc theo thứ tự | Phần cần duyệt |
| --- | --- |
| [06.1](01-giao-tiep-agent-server.md) | Phiên, chuyển mốc về Agent Management, giữ chỗ theo bản ghi, gửi lại, khai báo khoảng, khôi phục cả khi hai mốc bằng nhau và phân loại tin trên `agent.status`. |
| [06.4](04-luoc-do-su-kien.md) | Envelope, ID, OCSF v1.4.0, ACL, DLQ khi envelope hỏng, lọc hạn và phạm vi bị chặn trước khi loại trùng, fixture 2B gồm Windows 4698. |
| [06.23](23-danh-tinh-va-quan-tri.md) | Quyền của ba vai trò, chuyển phạm vi chặn qua mTLS, hợp đồng danh sách và chi tiết, kiểm toán và tải nền. |
| [LLD 9.1](09-01-xu-ly-su-kien.md) | Từ KT-05 tới Console, kiểm offset, đồng hồ và các ngưỡng của Tình trạng thu thập, thử tải. Mục 5 gồm tra cứu tối thiểu. Pipe và xuất dữ liệu thuộc LLD 9.9 ở Phase 3. |

## Nền tảng

| Tài liệu | Nội dung trong bản nháp |
| --- | --- |
| [06.1 · Giao tiếp agent ↔ server](01-giao-tiep-agent-server.md) | Hợp đồng uplink cho lab, danh tính mTLS, framing, số thứ tự, `Ack`, bảng tiến độ PostgreSQL và reconnect. [Bổ sung Phase 1](../../.scratch/phase-1-danh-tinh/ban-nhap-06-1-phien-agent.md) quy định phiên Agent, trạng thái Máy, bí mật mã gỡ và proxy. |
| [06.4 · Lược đồ sự kiện](04-luoc-do-su-kien.md) | Envelope trên bus, OCSF và trường `edr`, định danh sự kiện, schema ClickHouse và hợp đồng đọc. |
| [06.11 · Đăng ký agent](11-dang-ky-agent.md) | Hợp đồng `Enroll` và hợp đồng nội bộ Gateway ↔ Agent Management, token, bảng agent và chứng chỉ, hồ sơ chứng chỉ của CA, mã lỗi, phạm vi Phase 0. [Bổ sung Phase 1](../../.scratch/phase-1-danh-tinh/ban-nhap-06-11-dang-ky-agent.md) quy định lấy lại kết quả đăng ký và duyệt thay thế. |
| [06.23 · Danh tính và quản trị](23-danh-tinh-va-quan-tri.md) | HTTPS, quyền, phiên người dùng, quản lý tài khoản, cấu hình, kiểm toán và outbox của Phase 1, bổ sung quyền tra cứu Phase 2, kiểm toán gom Phase 3 (mục 8). |

## Tính năng

| Tài liệu | Nội dung trong bản nháp |
| --- | --- |
| [LLD luồng 9.1 · Xử lý sự kiện](09-01-xu-ly-su-kien.md) | Luồng hoàn chỉnh từ phiên agent đã xác thực đến kho sự kiện, module Go, Vector/VRL, lỗi, quan sát, cài đặt và hợp đồng với console. Mã 06.x của luồng 9.1 cần đối chiếu với danh mục 06 của dự án. |
| [LLD luồng 9.3 · Gửi xuống Agent](09-03-gui-xuong-agent.md) | Đã duyệt (người dùng, 25/12/2026) phần lệnh cho Đợt 1 của Phase 4, đã có mã. Đường gửi xuống, lệnh quét và mười trạng thái của nó, topic `agent.cmdresult`, trang Lệnh, khôi phục database. Đã duyệt (người dùng, 25/12/2026), đã có mã: mục 17–33 cho Đợt 2, gồm cây nhóm, policy lịch quét, trạng thái áp dụng, chuyển Máy và lọc theo nhóm cha. |
| [LLD luồng 9.4 · Loại trừ quét, chặn ứng dụng và tệp cách ly](09-04-ket-qua-bao-ve-tai-may.md) | Đã duyệt (người dùng, 26/12/2026) cho Đợt 3 của Phase 4, đã có mã. Hai danh sách policy cộng dồn theo cây nhóm, danh sách tệp cách ly từ sự kiện và bản kê, khôi phục tệp cùng ngoại lệ trên từng Máy. Mục 18 tới 29 cho Phase 6 đã duyệt (tự duyệt, 30/12/2026), chưa có mã: Agent báo lớp bảo vệ đang bật, bị tắt hay lỗi, cộng dồn 15 phút, cảnh báo riêng và cảnh báo chung khi quá 20 Máy |
| [LLD luồng 9.7 · Huỷ đăng ký và mã gỡ](09-07-vong-doi-agent.md) | Đã duyệt (người dùng, 26/12/2026) cho Đợt 4 của Phase 4, đã có mã. Huỷ đăng ký trong một bước, mã gỡ 16 ký tự kiểm được khi không có mạng, tin gỡ và cảnh báo khi dùng mã hết hạn, cấp lại bí mật mã gỡ |
| [06.16 · Detection engine và luật phát hiện](16-detection-engine-va-luat.md) | Đã duyệt (người dùng, 22/12/2026). Luật lọc và luật đếm, mốc đọc an toàn, sổ khớp, khoảng trống phát hiện, bản tin trên topic `alert`, gRPC cho trang Luật và bảy thay đổi đã đưa vào 04.3 v0.14. Phần gói luật có ký (mục 16 tới 31): đã duyệt (tự duyệt, 30/12/2026); đã có mã nhận gói, xem trước, áp dụng, lên phiên bản, gỡ gói và trang Luật theo gói; còn các ca cần lab. |
| [06.19 · Alert Management: lưu và xử lý cảnh báo](19-alert-management.md) | Đã duyệt (người dùng, 22/12/2026). Nhận và loại trùng bản tin, vị trí đọc, bốn trạng thái, danh sách và tìm, sự kiện của cảnh báo, xuất STIX và CEF, sáu thay đổi đã đưa vào 04.3 v0.15 và các LLD liên quan. Phần email (mục 16–29, Đợt 2 của Phase 5) đã duyệt (tự duyệt, 28/12/2026), đã có mã và đã kiểm trên lab: quy tắc email, bản chép cây nhóm, xét quy tắc trong giao dịch nhận, giao cho Integration Service và đối soát. |
| [06.20 · Update Service: gói cập nhật](20-update-service.md) | Đã duyệt (tự duyệt, 30/12/2026), mã đang viết. Định dạng gói và chữ ký số, công cụ `edr-package`, nhập theo phần và tải tiếp khi đứt, kho gói tự khớp với database, gỡ khoá bị lộ, danh mục ở Agent Management, giao gói luật cho Detection engine. Mục 20 tới 40 đã duyệt (tự duyệt, 30/12/2026), chưa có mã: phát hành bộ nhận diện qua nhóm thử, tự ra mọi Máy, giữ lại, tạm dừng, quay lại bản trước, Agent hỏi trước khi nạp. |
| [06.21 · Nâng cấp Agent](21-nang-cap-agent.md) | Đã duyệt (tự duyệt, 30/12/2026); đã có mã phần đặt đích, Máy tự lên bản mới, giới hạn lượt tải, tự quay về bản cũ và Thử lại (ticket 09, 10, 11, 12). Phiên bản Agent đích là mục policy của nhóm, Agent xin phép trước khi tải và trước khi cài, tiến độ từng Máy, quay về bản cũ, tự ngừng một phiên bản lỗi, thử lại, hạ phiên bản có xác nhận, khoá nâng cấp sau khi khôi phục database, giới hạn lượt tải của Gateway. |
| [06.22 · Integration Service: kết nối ra ngoài và gửi SIEM](22-integration-service.md) | Đã duyệt (tự duyệt, 28/12/2026) cho Đợt 1 của Phase 5. Mã của Đợt 1 đã đủ: hàm dựng CEF, dịch vụ, trang Tích hợp, khai SIEM, bản thử, chặn đường vào EDR, luồng gửi cảnh báo, gửi lại khi đứt, khoảng chưa gửi, gửi lại tay và cảnh báo hệ thống khi SIEM hỏng; bài nghiệm thu trên lab ở mục 14. Container Integration Service, TLS và địa chỉ bị chặn, bí mật, gửi CEF qua syslog TLS không mất dòng, tắt bật và gửi lại, cảnh báo hệ thống, trang Tích hợp. Phần email (mục 19–32, Đợt 2) đã duyệt (tự duyệt, 28/12/2026), đã có mã: cấu hình SMTP, hàng chờ theo cảnh báo và người nhận, thư gửi ngay và thư gom, thử lại 24 giờ, lịch sử 30 ngày. Lab đã kiểm cấu hình, gửi thư và lịch sử; thử lại suốt 24 giờ và dọn sau 30 ngày chỉ kiểm bằng test tích hợp. Phần nguồn IoC (mục 33–48, Đợt 3) đã duyệt (tự duyệt, 28/12/2026). Đã có mã (ticket 21–26): khai nguồn TAXII 2.1, kéo thử, bật, tắt, kéo theo giờ và theo đêm, giữ bản kéo đáng ngờ, trần, cảnh báo nguồn hỏng, xoá. Lab đã kiểm ba loại kết nối với bản giả lập; SIEM, máy chủ thư và server TIP thật chưa chứng minh. |
| [LLD luồng 9.9 · Tra cứu nâng cao](09-09-tra-cuu-nang-cao.md) | Đã duyệt (người dùng, 24/12/2026), đã có mã ở Đợt 5. Tìm và đếm bằng pipe, cột tách riêng trong kho, truy vấn đã lưu, xuất tệp chạy nền, cây tiến trình. |
| [LLD luồng 9.14 · Dashboard và số liệu theo ngày](09-14-dashboard-va-so-lieu-theo-ngay.md) | Đã duyệt (tự duyệt, 02/01/2027), chưa có mã. Sáu tiêu chí đạt, không đạt, chưa biết ở một chỗ; bốn khối dashboard và danh sách mà mỗi con số mở ra; số liệu ghi lúc 03:00, xu hướng; mốc đánh giá Máy |
| [06.17 · IoC](17-ioc.md) | Đã duyệt (người dùng, 24/12/2026), đã có mã ở Đợt 6. Nhập CSV vào danh sách có tên, thu hồi và loại trừ, đối chiếu bằng lượt quét, đối chiếu lùi 7 ngày, cảnh báo nguồn `ioc`. Mục 16–32 (Đợt 3 của Phase 5) đã duyệt (tự duyệt, 28/12/2026; thu hồi ở danh sách của nguồn, Đ53: người dùng, 29/12/2026): đọc STIX, nhập tệp STIX, danh sách của nguồn, chốt mất quá nửa, trần, thu hồi; đã có mã (ticket 20, 22–26). |

Báo cáo của Phase 6 chưa có LLD. Mã của những tài liệu còn lại lấy từ danh mục 06 khi có bản gốc.

Người dùng duyệt LLD trước khi viết mã. Cách viết, chạy thử, review và đưa duyệt: [hướng dẫn viết LLD](../agents/lld-guide.md). Nếu một lựa chọn đòi hỏi đổi trách nhiệm container, topic hoặc luồng đã quy định, ghi đề xuất thay đổi HLD để duyệt trước khi cập nhật LLD. Bằng chứng từ agent giả lập và bằng chứng tích hợp agent thật được lưu với môi trường tương ứng. 04.3, mục 17–18

## Kiểm tra bản nháp

- Biên dịch hai mẫu Protobuf thành descriptor. Đặt khối Protobuf đầu tiên của 06.1 ở `edr/lab/uplink/v1/uplink.proto` và của 06.4 ở `edr/lab/raw/v1/raw.proto` dưới cùng một thư mục gốc, như trong `proto/` của repo, giữ imports khi sinh descriptor. `make proto-sync` (`scripts/proto-sync.sh`) so mười khối Protobuf với `proto/`: ba khối của 06.1 (Protobuf tối thiểu cho lab, trạng thái kết nối Agent, thông báo thay đổi và đối chiếu phiên), hai khối của 06.4 (envelope ở mục 2, lịch sử bảo vệ SCAN), ba khối của 06.11 và hai khối của 06.23. Thử DDL PostgreSQL 16 với cập nhật mốc, ba loại khoảng và dữ liệu giữ chỗ thiếu fingerprint. Kiểm tên rỗng sau chuẩn hoá, tên có tab hoặc NBSP ở hai đầu, mốc 43 còn hàng 44, rollback khi mở chặn 44 và hai mốc sát giới hạn Int64. Kiểm mỗi Agent chỉ có một epoch hiện hành, khoảng nào cũng có phiên, chỗ giữ chỉ gắn với epoch đang nằm trong mốc và khoảng chặn dùng được cho một epoch hoặc mọi epoch.
- Chạy DDL và materialized view trên ClickHouse 26.3 với hai dòng vật lý có cùng ID, class 201004 và cả ba loại SCAN. Kiểm hạn 7 và 90 ngày từ `received_at`. Phát lại telemetry nhận 8 ngày trước rồi đếm với điều kiện ở 06.4 mục 5, truyền `{now}` làm tham số và thử hạn đúng bằng `now + maxClockSkew`. Chặn 44 có hai bản sao khác nhóm, kiểm 45 còn đọc được. Bỏ chặn, kiểm hai bản sao 44 khác nhóm chỉ hiện ở nhóm có `received_at` sớm hơn, kể cả khi hai bản sao cùng một khối INSERT. Kiểm mặc định thử lại của sink ClickHouse bằng `vector generate` và cú pháp mảnh YAML ở LLD 9.1 mục 3.2. Thử mẫu giải mã VRL trên Vector 0.54.0 với envelope hợp lệ và byte protobuf lỗi.
- Kiểm tra pipeline từ simulator qua Redpanda, Vector và ClickHouse, gồm ca offset bị nhảy khi sink từ chối bản ghi, thuộc bước hiện thực và kiểm thử luồng 9.1.
- 06.11: `make proto-sync` so ba khối Protobuf (agent ↔ Agent Gateway, Agent Gateway ↔ Agent Management, quản trị Agent) với `proto/` của repo; DDL chạy qua migration của Agent Management trong test integration (`make test`).
- 06.23: `make proto-sync` so hai khối Protobuf (API Gateway ↔ Identity & Access, API Gateway ↔ Event Search) với `proto/`; kiểm OpenAPI 3.1, DDL và cấp quyền PostgreSQL 16 theo [mục 7](23-danh-tinh-va-quan-tri.md#7-kiểm-tra-bản-nháp-19122026). Với mục 8: chạy các khối SQL trên PostgreSQL 16 bằng role runtime và ghép khối Protobuf vào bản chép của `auth.proto` rồi chạy `buf lint`, `buf build`, `buf breaking` ([mục 8.12](23-danh-tinh-va-quan-tri.md#812-kiểm-tra-bản-nháp-24122026)).
- 06.16: chạy migration `00001` rồi hai lần migration ở mục 4.3 trên ClickHouse 26.3 với `edr-users.xml` đã thêm tài khoản; thử quyền của `edr_detection`; chạy câu lọc và câu đếm trên các ca của mục 13, gồm đối chiếu ngẫu nhiên với kết quả tính tay. Chạy DDL và quyền ở mục 5, câu nhận việc ở mục 6.1 trên PostgreSQL 16 với một bản mẫu của giao dịch ở mục 6.2, gồm ca dừng trước commit và ca tranh chấp. `make proto-sync` so khối Protobuf đầu của mục 10 với `proto/`; gộp khối thứ hai vào tệp đó, các RPC vào `service` đang có, rồi chạy `buf lint` và `buf build`.
- 06.16, phần gói luật: chạy migration ở mục 19 sau các migration `00001`–`00007` bằng role migration của lab, gồm `Up`, `Down`, `Up` lại. Chạy các câu ở mục 20 và 21.1 bằng `detection_engine_runtime`. Ghép khối ở mục 24.1 và `rule_package.proto` của 06.20 mục 9.4 vào một bản chép của `proto/`, rồi chạy `buf lint`, `buf build` và `buf breaking` so với `main`. Kết quả ở mục 31.
- 06.19: chạy DDL và quyền ở mục 4, sáu câu nhận ở mục 3.3, câu vị trí ở mục 3.4, hai câu ở mục 5.2 và câu danh sách ở mục 6.2 trên PostgreSQL 16 bằng role runtime. Thử cách chọn vị trí bắt đầu với Redpanda thật, gồm ca khôi phục PostgreSQL khi consumer đang chạy. `make proto-sync` so khối Protobuf đầu của mục 9.1 với `proto/`; ghép khối thứ hai vào tệp đó rồi chạy `buf lint` và `buf build`.
- LLD 9.9 và 06.17: phần đã chạy và chưa chạy ghi ở [LLD 9.9 mục 17](09-09-tra-cuu-nang-cao.md#17-kiểm-tra-bản-nháp) và [06.17 mục 15](17-ioc.md#15-kiểm-tra-bản-nháp). SQL của PostgreSQL trong hai bản này đã chạy trong migration và test tích hợp khi viết mã.
- LLD luồng 9.3: phần đã chạy và chưa chạy ghi ở [mục 16](09-03-gui-xuong-agent.md#16-kiểm-tra-bản-nháp) cho lệnh và [mục 33](09-03-gui-xuong-agent.md#33-kiểm-tra-bản-nháp-phần-policy) cho nhóm và policy.
- LLD luồng 9.4: phần đã chạy và chưa chạy ghi ở [mục 17](09-04-ket-qua-bao-ve-tai-may.md#17-kiểm-tra-bản-nháp); phần tình trạng lớp bảo vệ ở [mục 29](09-04-ket-qua-bao-ve-tai-may.md#29-kiểm-tra-bản-nháp-phần-hai).
- LLD luồng 9.7: phần đã chạy và chưa chạy ghi ở [mục 17](09-07-vong-doi-agent.md#17-kiểm-tra-bản-nháp).
- LLD luồng 9.14: phần đã chạy, số đo và phần chưa chạy ghi ở [mục 18](09-14-dashboard-va-so-lieu-theo-ngay.md#18-kiểm-tra-bản-nháp).
- 06.20: phần đã chạy và chưa chạy ghi ở [mục 19](20-update-service.md#19-kiểm-tra-bản-nháp); phần bộ nhận diện ở [mục 40](20-update-service.md#40-kiểm-tra-bản-nháp).
- 06.21: phần đã chạy và chưa chạy ghi ở [mục 22](21-nang-cap-agent.md#22-kiểm-tra-bản-nháp).
- 06.22: phần đã chạy và chưa chạy, cùng kết quả review, ghi ở [mục 18](22-integration-service.md#18-kiểm-tra-bản-nháp); phần email ở [mục 32](22-integration-service.md#32-email-kiểm-tra-bản-nháp) và [06.19 mục 29](19-alert-management.md#29-email-kiểm-tra-bản-nháp).
- 06.22 mục 33–48 và 06.17 mục 16–32: phần đã chạy và chưa chạy ghi ở [mục 48](22-integration-service.md#48-nguồn-ioc-kiểm-tra-bản-nháp).

**Kết quả kiểm mẫu Phase 2 sau review (19/12/2026).** `make proto-sync` khớp hợp đồng hiện hành. Hai mẫu uplink và envelope biên dịch được, ba ID KT-05 khớp. Vector 0.54.0 giải mã được envelope KT-05 và báo `INVALID_RAW_ENVELOPE` cho byte lỗi.

- PostgreSQL 16.16 chấp nhận ba loại khoảng, giữ bản ghi 44 sau khi mốc lên 43 và từ chối fingerprint thiếu hoặc sai độ dài. Tên rỗng sau chuẩn hoá lưu được. Rollback giữ dấu chặn 44. Khi thử tạo khoảng loại 2 với điều kiện `acked_seq < 9223372036854775807`, mốc tối đa không sinh hàng, mốc ngay trước đó sinh đúng số cuối.
- ClickHouse 26.3 ghi 7 dòng vật lý, 6 ID, tính đúng 3 hạn 7 ngày và 4 hạn 90 ngày. Ở ca riêng, truy vấn loại telemetry đã quá hạn dù còn một dòng vật lý. Khi chặn 44, hai bản sao khác nhóm đều bị loại, chỉ còn 45 trong khoảng thử. Chưa đo thời gian dọn vật lý.
- OpenAPI 3.1 với 15 thao tác và quyền thêm audit trên hai database mẫu của 06.23 thuộc Phase 1. Các ca trên kiểm mẫu riêng lẻ. Phục hồi xuyên dịch vụ, hợp đồng API Phase 2, offset khi gặp lỗi 4xx và tải 2B cần kiểm khi triển khai.

**Kết quả kiểm mẫu sau review lần 2 và lần 3 (19/12/2026).** `make proto-sync` vẫn khớp vì thay đổi hợp đồng Phase 2 chỉ ghi ở bảng chờ duyệt của 06.1. `git diff --check` sạch, liên kết tương đối và 76 bảng Markdown đạt; năm liên kết tới bốn đích thiếu trong 04.3 trỏ sang thư mục anh em ngoài snapshot như trước.

- PostgreSQL 16.16 chạy được DDL 06.1. Epoch hiện hành thứ hai của cùng Agent bị chỉ mục duy nhất từ chối. Nghỉ A rồi đặt B hiện hành trong một giao dịch thành công. Hàng đã nghỉ thiếu giờ nghỉ và hàng chưa xác định có giờ nghỉ bị từ chối. Tên Máy có tab, NBSP hoặc dấu cách toàn khổ ở hai đầu bị từ chối, tên rỗng và tên có dấu cách ở giữa được nhận. Chỗ giữ cho epoch không nằm trong mốc bị khoá ngoại từ chối. Khoảng loại 1–3 có phiên được nhận; loại 4, khoảng thiếu phiên, loại 3 thiếu số cuối và loại 1 thiếu lý do bị từ chối. Khoảng chặn 44–47 giao lô 46–50, không giao lô 48–50; khoảng chặn mọi epoch 1..MaxInt64 lưu được.
- ClickHouse 26.3 với `now = 2026-12-21 10:00:00.000` và dung sai 5 giây: nhóm Kế toán thấy 44 (KT-05) và 48, không thấy 47 có hạn đúng `now + 5 s` và 49 nhận 8 ngày trước. Khi chặn 46, nhóm Nhân sự chỉ thấy 45: bản sao 44 của nhóm này nhận sau bản Kế toán. Hai bản sao của một ID khác nhóm trong cùng một khối INSERT có cùng `ingest_time`; chọn theo `received_at` trước thì 30 lần chạy, nhóm gốc thấy cả 30, nhóm kia không lần nào thấy. Trước khi sửa, nhóm kia thấy 13/30 lần.
- Vector 0.54.0 sinh cấu hình mặc định với `request.retry_attempts` bằng MaxInt64, khoảng chờ khởi đầu 1 giây, trần 30 giây, jitter `Full`. Mảnh YAML có chú thích ở LLD 9.1 mục 3.2 phân tích được.
- Container tạm chạy không mạng và đã xoá. Không dùng project Compose `edr-lab`.

**Kết quả kiểm mẫu 06.16 (22/12/2026).**

- ClickHouse 26.3.77.6: migration chạy lại được. `edr_detection` đọc được `events` và `ingest_horizon`, bị từ chối ở `events_raw`, `event_retention`, `system.processes`, ghi `events`, đổi thiết lập và `url()`. INSERT kéo dài 3 giây giữ mốc ở lúc INSERT bắt đầu. Các phép thử này chạy trước khi view có thêm hai cột thời hạn lưu; bản cuối của migration đã chạy lại hai lần bằng một tài khoản có đúng quyền của `edr_migration`. 39 ca ngữ nghĩa của câu lọc và câu đếm đạt, trích thẳng từ tài liệu. Trong đó có 12 bộ dữ liệu ngẫu nhiên so với phép tính tay, 6 bộ có chặn rồi gỡ với cửa sổ 10, 90 và 180 phút. Số đo hiệu năng ở 06.16 mục 4.7.
- PostgreSQL 16: 38 ca đạt, gồm đồng hồ kho và đồng hồ PostgreSQL lùi, trần lưu kết quả, trần riêng của quét bù, nối khoảng trống, gộp lô, gỡ chặn khi luật tạm dừng. Câu nhận việc, câu lùi mốc, DDL và quyền trích thẳng từ tài liệu; phần còn lại của giao dịch ghi là bản mẫu. Ca tranh chấp có 8 bản chạy, 12 luật, có bên sửa luật, đổi phạm vi chặn và gửi cooldown cùng lúc; số lần đã gửi bằng số dòng sổ khớp ở mọi luật, không có deadlock.
- Hai vòng review độc lập. Vòng một tìm thấy 11 lỗi thiết kế, nặng nhất là luật đếm bỏ sót khi cửa sổ dài hơn 1 giờ và khi gỡ chặn. Vòng hai không còn lỗi nghiêm trọng, thêm 6 lỗi mức vừa về đồng hồ lùi, hết hạn lưu và trần của quét bù. Các lỗi đã sửa; ca thử tương ứng ở 06.16 mục 13. Phần ghi dòng `expired` chưa có bản mẫu, thử khi viết mã.
- Protobuf đạt `buf lint` và biên dịch được. Chưa có mã Go, chưa thử với Redpanda, Event sink và Agent Management thật. Dữ liệu đo là dữ liệu tổng hợp.
- DDL và quyền ở mục 5 chạy lại trên PostgreSQL 16 sau khi thêm nhóm vào sổ khớp và hai cột chờ gửi theo 06.19: không lỗi.

**Kết quả kiểm mẫu 06.19 (22/12/2026).**

- PostgreSQL 16.16, SQL trích thẳng từ tài liệu, chạy bằng role runtime: 36 ca đạt. Gồm 8 bản cùng nhận một bản tin, 40 lần xáo thứ tự 12 bản tin, đủ 16 cặp trạng thái, một trong 100 cảnh báo xung đột, kiểm toán lỗi, phạm vi nhóm và tìm kiếm. Ca tranh chấp 8 giây có 4 bên nhận, 4 bên đổi trạng thái và việc xoá theo hạn trên 20 cảnh báo: không có deadlock, số lần luôn bằng tổng sổ bản tin.
- Redpanda v26.3.1 với franz-go v1.22.4: 8 ca chọn vị trí bắt đầu đạt, gồm group bị xoá, topic tạo lại, vị trí đã hết hạn và PostgreSQL dừng 14 giây lúc chọn vị trí. Khôi phục PostgreSQL khi consumer đang chạy: ghi đè vị trí thì còn 35 trên 85 bản tin, cách ở mục 3.4 giữ đủ 85.
- Một vòng review độc lập tìm thấy 2 lỗi nghiêm trọng (mất cảnh báo khi khôi phục mà dịch vụ vẫn chạy; dữ liệu dài làm nghẽn hàng chờ gửi), 12 lỗi mức vừa và 6 lỗi nhỏ. Tất cả đã sửa trong bản nháp hoặc ghi vào việc còn mở; ca thử tương ứng ở 06.19 mục 13.
- Mã của bước 3 chạy các nhóm loại trùng, thứ tự, gộp, vị trí đọc, bản ghi hỏng, quyền database trong `test/integration/alertmanagement`. Khôi phục bằng `pg_dump` và `pg_restore` thật, ba trường hợp: dịch vụ dừng, đang chạy có bản tin mới, đang chạy mà topic yên.
- Protobuf đạt `buf lint` và `buf build`. Chưa thử: xuất CEF và STIX, đọc sự kiện qua ba dịch vụ. Dữ liệu đo là dữ liệu tổng hợp.
