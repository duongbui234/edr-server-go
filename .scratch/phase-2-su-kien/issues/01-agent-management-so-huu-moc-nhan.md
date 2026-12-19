# 01: Agent Management sở hữu mốc nhận

**What to build:** Chuyển quyền quyết định mốc nhận từ Agent Gateway sang Agent Management theo [ADR 0010](../../../docs/adr/0010-agent-management-so-huu-moc-nhan.md). KT-05 mở phiên, gửi lô và nhận `Ack` như Phase 1, nhưng mốc trong `HelloResult` và `Ack` do Agent Management quyết định trong cùng giao dịch kiểm phiên. Mỗi bản ghi chưa xác nhận được giữ chỗ kèm fingerprint, nhóm, tên Máy và giờ nhận lần đầu. Ticket này chưa ghi bus (ticket 02). Xem [spec Phase 2](../spec.md), nhu cầu 2, 4, 12, 56; Q2, Q3, Q11, Q14, Q41; [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) mục “Tiến độ nhận PostgreSQL” và “Trình tự ghi lô”.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

**Trước khi bắt đầu:** ghi xác nhận duyệt bộ LLD Phase 2 vào mục Further Notes của spec (04.3 mục 18).

- [ ] Thêm vào hợp đồng nội bộ: `OpenSession` nhận epoch và mốc Agent báo từng luồng, trả mốc từng luồng; RPC mới `ReserveUplink` và `CommitUplink`, theo bảng “Thay đổi hợp đồng Phase 2 chờ duyệt” của 06.1. Chỉ thêm trường và giá trị mới. Sinh lại mã và cập nhật khối proto trong LLD cùng lúc để `make proto-sync` khớp.
- [ ] Migration của Agent Management tạo bảng epoch, mốc và giữ chỗ theo DDL 06.1, giữ đủ chú thích, cấp quyền cho role runtime. Gateway thôi dùng bảng mốc của mình; giữ bảng cũ trong đợt nâng cấp đầu (Q14).
- [ ] Gateway tính fingerprint SHA-256 trên phiên bản payload (uint32 big-endian) nối byte gốc từng phần tử. Unit test cố định giá trị cho fixture KT-05.
- [ ] `ReserveUplink` khoá theo thứ tự của 06.1, kiểm phiên hiện hành, bỏ tiền tố đã xác nhận, trả mốc khi lô đã nhận trọn và `SEQ_GAP` kèm số cần nhận khi thiếu. Hàng mới chụp nhóm, tên Máy (chuỗi rỗng khi trống hoặc toàn khoảng trắng) và một giờ nhận chung. Trả các khoảng liên tiếp cùng nhóm, tên Máy và giờ nhận.
- [ ] `CommitUplink` kiểm lại phiên, epoch, luồng, khoảng nối tiếp và từng fingerprint, dời mốc và xoá đúng phần đã xác nhận trong cùng giao dịch. Chỉ lô sự kiện mới cập nhật lần nhận sự kiện cuối. Gateway trả `Ack` sau commit.
- [ ] Hai Gateway: B thay A giữa giữ chỗ và xác nhận thì A nhận `REPLACED`, mốc không tiến từ phiên A. Giữ 42–44, xác nhận 43, đổi nhóm và tên Máy, gửi lại 43–50: kết quả `ReserveUplink` cho 44 mang thông tin cũ, 45–50 mang thông tin mới.
- [ ] Các ca đổi epoch, mốc lùi và hàng đợi đã nghỉ thuộc ticket 03. Tới lúc đó giữ hành vi Phase 1 với các ca này và ghi rõ trong test.
- [ ] Nâng cấp Phase 1 lên 2 (Q14): dừng mọi Gateway cũ, sao lưu, chép mốc sang Agent Management, đối chiếu từng Agent, luồng, epoch và mốc trước khi mở Gateway mới. Chạy lại không ghi đè mốc đã tiến; khác dữ liệu thì dừng và giữ bản gốc. Không cấp quyền đọc chéo database (ADR 0002, ADR 0009). `make lab-upgrade` thêm ca Phase 1 lên 2 có dữ liệu, kể cả ngắt giữa chừng rồi chạy lại.
- [ ] Test KT-05, restart và smoke test đối chiếu `HelloResult` thay cho đọc mốc trực tiếp. `make check` xanh.
