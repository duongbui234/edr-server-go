# Tách quyền migration và quyền chạy ứng dụng trong từng database

Status: accepted (19/12/2026, vòng 4 Phase 1, Q35)

Giữ database riêng và quy tắc cấm đọc chéo của [ADR 0002](0002-database-va-role-rieng-cho-tung-service.md). Từ Phase 1, thay phần dùng một role vừa sở hữu bảng vừa chạy ứng dụng. Nếu tiến trình có quyền sở hữu bảng kiểm toán thì giới hạn chỉ được thêm bản ghi theo [04.3 mục 9.8](../03-kien-truc-backend-ban-01-04.html) không có hiệu lực lâu dài.

Mỗi database có hai role riêng. Ví dụ, `agent_management_migration` sở hữu đối tượng, thay đổi schema và cấp quyền. `agent_management_runtime` có quyền nghiệp vụ cần thiết, chỉ được `INSERT` trên bảng kiểm toán, không sở hữu bảng và không thể chuyển sang role migration.

Mỗi nơi vẫn giữ migration trong mã của mình. Tách bước chạy migration khỏi tiến trình phục vụ để tiến trình này không nhận mật khẩu migration. Áp dụng cả với các đường [khởi động Agent Management](../../internal/agentmanagement/agentmanagement.go), [lệnh quản trị](../../internal/agentmanagement/cli.go) và [khởi động Agent Gateway](../../internal/agentgateway/agentgateway.go) đang tự gọi `Migrate` ở Phase 0.

Khi nâng cấp volume cũ, kiểm lại quyền sở hữu cả các bảng có sẵn. Thử bằng chính role runtime để xác nhận ghi nghiệp vụ và thêm bản ghi kiểm toán thành công, còn đọc, sửa, xoá, làm trống hoặc đổi cấu trúc bảng kiểm toán đều bị từ chối. Quyền tra cứu và xoá kiểm toán của Identity & Access còn cần thiết kế riêng trước việc 3.5.
