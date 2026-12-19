# Agent Management sở hữu mốc nhận từ Phase 2

Status: accepted (người dùng, 19/12/2026, vòng 1 Phase 2, Q3; bổ sung Q10–Q11, Q14, Q41, Q49 và review lần 2 bộ LLD Phase 2)

Ở Phase 1, [Agent Gateway lưu mốc nhận](../../internal/agentgateway/cursor.go) còn [Agent Management quản lý phiên](../../internal/agentmanagement/session.go). Nếu Gateway A vừa kiểm tra phiên thì Gateway B mở phiên thay thế, A vẫn có thể dời mốc trong database của mình. Kiểm tra lại qua RPC ngay trước khi ghi vẫn để hở khoảng thời gian giữa hai thao tác.

Từ [việc 2.1](../04-ke-hoach-trien-khai-backend-va-console.md), Agent Management sở hữu mốc nhận và phần đang giữ chỗ. Mỗi lần giữ chỗ hoặc dời mốc đều kiểm phiên hiện hành trong cùng giao dịch PostgreSQL. Agent Gateway ghi lô vào Redpanda giữa hai giao dịch. Với dữ liệu mới, Gateway chỉ trả `Ack` sau khi broker xác nhận ghi và Agent Management lưu xong mốc.

Mỗi lô mới cần hai lần gọi nội bộ và hai giao dịch ngắn. Cách này tránh giữ khoá PostgreSQL trong lúc chờ broker. Một lô đã lên bus vẫn có thể được gửi lại nếu phiên bị thay thế hoặc Gateway dừng trước khi lưu mốc. Việc tra cứu và phát hiện phải loại trùng theo định danh từng bản ghi (Q2, Q4).

## Giữ chỗ từng bản ghi (vòng 2, Q10–Q11, Q14; vòng 5, Q41)

Agent có thể ghép lại lô khi gửi bù, nên một fingerprint chung cho cả lô không phát hiện được bản ghi đổi nội dung. Agent Management lưu fingerprint, nhóm, tên Máy và giờ nhận lần đầu theo từng bản ghi chưa xác nhận. Gateway bỏ phần đã xác nhận, tách phần còn lại theo bộ ba nhóm, tên Máy và giờ nhận, rồi chờ broker xác nhận đủ các phần trước khi yêu cầu lưu mốc. Bản ghi gửi lại sau khi Máy đổi tên hoặc đổi nhóm vẫn mang thông tin lúc nhận, kể cả khi đi qua Gateway khác. Đổi lại, PostgreSQL tốn thêm chỗ cho tới khi giải phóng từng bản ghi.

Để tránh hai nơi cùng dời mốc, dừng các Gateway cũ trong thời gian bảo trì, sao lưu, chuyển và đối chiếu tiến độ trước khi mở Gateway mới. Giữ bảng cũ trong đợt nâng cấp đầu (Q14). Giữ nguyên quy tắc cách ly database của [ADR 0002](0002-database-va-role-rieng-cho-tung-service.md) và tách quyền chuyển dữ liệu khỏi quyền chạy ứng dụng theo [ADR 0009](0009-tach-role-migration-va-runtime.md).

## Đổi hàng đợi và hàng đợi đã nghỉ (vòng 6, Q49; review lần 2, người dùng, 19/12/2026)

Khi Agent chuyển sang hàng đợi mới, Agent Management ghi khoảng mất cho hàng đợi cũ nếu mốc cũ còn số kế tiếp, rồi đối chiếu mốc Agent đã xác thực báo trên hàng đợi mới. Hàng đợi cũ nghỉ vĩnh viễn. Agent Management lưu mọi epoch đã thấy, và `Hello` mang epoch đã nghỉ bị đóng phiên với `QUEUE_EPOCH_RETIRED` để Agent tạo hàng đợi mới ([06.1](../06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md)).

Lý do là mốc nhận không cho biết bản ghi thuộc nhóm nào. Ví dụ, hàng đợi A có mốc 43, bản ghi 44 đã lên bus với nhóm Kế toán, rồi Agent chuyển sang B. Máy được chuyển sang nhóm Nhân sự và khôi phục ảnh đĩa cũ nên gửi lại A. Nếu nhận A như một hàng đợi mới, 44 được giữ chỗ lại với nhóm Nhân sự và cùng một sự kiện thuộc hai nhóm. Với ảnh đĩa có mốc 30, server còn nhận lại 31–43 đã xác nhận.

**Phương án đã cân nhắc.** Chỉ dựa vào bước loại trùng trên mọi nhóm khi đọc ([06.4 mục 5](../06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md)): vẫn ghi thêm bản sao với nhóm mới vào bus và kho, và mọi đường đọc sau này (Detection engine, xuất dữ liệu) đều phải áp đúng quy tắc đó. Bỏ phương án này vì từ chối ở cửa nhận rẻ hơn và không để dữ liệu sai vào hệ thống.

**Hệ quả.** Bản ghi chưa xác nhận của hàng đợi đã nghỉ bị bỏ và đã được tính trong khoảng mất lúc nghỉ. EDR Agent phải xử lý `QUEUE_EPOCH_RETIRED`; hợp đồng này còn phải chốt với đội Agent. Sau khi khôi phục PostgreSQL, danh sách epoch đã nghỉ có thể mất, nên công cụ phục hồi dựng lại danh sách từ bus, DLQ và ClickHouse theo [ADR 0011](0011-chan-nhan-va-doc-sau-khoi-phuc.md).
