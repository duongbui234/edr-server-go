# 10: KT-05 tự lên phiên bản mới

**What to build:** KT-05 đang chạy 1.0 nhận đích 1.1, tự tải, kiểm, cài vào ngăn thứ hai, khởi động lại và báo 1.1. Trang Máy cho thấy từng bước. Xem [spec Phase 6](../spec.md), nhu cầu 20, 22, 23, ca bắt buộc "KT-05 từ 1.0 lên 1.1", và [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md) mục 7, 8, 12.

**Blocked by:** [09 · Đặt phiên bản Agent đích cho nhóm](09-dat-phien-ban-agent-dich.md)

**Status:** resolved

- [x] Trang Máy hiện Đang chờ, Đang tải, Chờ khởi động lại, Đã lên. "Đã lên" chỉ khi Agent mở phiên với đúng phiên bản đó.
- [x] Agent hỏi server ngay trước khi tải và ngay trước khi cài; không được trả lời hoặc bị từ chối thì giữ bản đang chạy. Server ghi trạng thái xuống database rồi mới cho phép. Giấy phép cài hết hạn sau 10 phút, hoặc khi Agent khởi động lại mà vẫn ở ngăn cũ.
- [x] Agent cũ với server mới, Agent mới với Gateway cũ, Gateway mới với Agent Management cũ: phiên vẫn mở, chỉ là không nâng cấp.
- [x] Bản cập nhật không chiếm chỗ của hàng đợi sự kiện: thiếu chỗ thì không tải, báo lỗi.
- [x] Báo cáo nâng cấp sai nội dung không bao giờ làm hỏng việc mở phiên.
- [x] Danh tính, hàng đợi gửi và mốc đã ACK giữ nguyên. Không mất sự kiện nào quanh lúc nâng cấp.
- [x] Agent chờ ngẫu nhiên trong khoảng server đưa xuống, lab chỉnh được.
- [x] Mất mạng hoặc giết Gateway giữa lúc tải: tải tiếp phần còn lại, mã băm đúng.
- [x] Tráo một tệp ngay trong kho: Agent từ chối, báo lỗi, bản đang chạy còn nguyên.
- [x] Gửi lại policy hay nối lại giữa chừng không đưa tiến độ về đầu.
- [x] Dời nhóm xuống dưới một nhóm có đích khác thì hộp xác nhận và kiểm toán nói số Máy sẽ nâng cấp, như lúc lưu hay quay về một phiên bản policy (06.21 việc mở 5).

**Kết quả (30/12/2026):** Agent giả lập tự lên phiên bản mới theo đích của nhóm, và trang Máy hiện từng bước. Phần server ở `internal/agentmanagement/agent_upgrade_report.go` và `internal/agentgateway/upgrade_report.go`; phần Agent ở `internal/agentsim/upgrade*.go`; thiết kế ở [06.21 mục 7, 8, 12](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md). Bài thử đầu-cuối ở `test/integration/agent_upgrade_lab_test.go`: PostgreSQL và Redpanda thật, giết Gateway giữa lúc tải, tráo tệp trong kho. Migration `00029` không phải sửa.

**Để lại cho [ticket 12](12-ban-loi-tu-quay-ve.md):** Agent giả lập chốt ngăn mới ngay khi mở được phiên và báo đã áp đích. Chưa có phần chạy thử đủ 10 phút, quay về bản cũ, xử lý Máy im lặng và nút Thử lại. Khuôn trên đĩa đã theo 06.21 mục 8.1.

**Chưa chạy trên lab:** bước "Nâng cấp Agent từ trang Nhóm" của `scripts/lab-smoke.sh` (06.21 mục 18, ca 9, 11 và 12) đã viết nhưng chưa chạy lần nào; job lab của CI trên PR chạy lần đầu.
