# Dùng mTLS nội bộ cho danh tính và quản trị từ Phase 1

Status: accepted (người dùng, 19/12/2026, cho Phase 1). [04.3 v0.8 mục 5](../03-kien-truc-backend-ban-01-04.html) áp dụng mTLS nội bộ ngay trong lab một máy.

Trong [lab Phase 0](../../internal/agentgateway/agentgateway.go), Agent Gateway kết thúc TLS của Agent rồi mở kết nối gRPC không mã hoá đến Agent Management trên mạng riêng của Compose. Sang Phase 1, các lời gọi nội bộ còn mang mật khẩu đăng nhập, mã phiên và [bí mật mã gỡ](0006-cap-bi-mat-ma-go-qua-mtls.md). Nếu chỉ dựa vào mạng riêng, bên nhận không thể dùng chứng chỉ để phân biệt hai Gateway.

Dùng mTLS ngay trên một máy cho các đường gọi sau. Mỗi bên có chứng chỉ riêng. Hai đầu kiểm danh tính của nhau và bên nhận chỉ cho phép bên gọi thực hiện đúng nhóm thao tác.

| Bên gọi | Bên nhận | Thao tác |
| --- | --- | --- |
| API Gateway | Identity & Access | Đăng nhập, kiểm phiên, quản lý tài khoản và cấu hình bảo mật |
| API Gateway | Agent Management | Quản trị nhóm, token, duyệt đăng ký và xem Máy theo quyền người dùng |
| Agent Gateway | Agent Management | Đăng ký, phiên Agent, cấp bí mật cho Agent đã xác thực và lấy danh sách thu hồi |

Chứng chỉ của API Gateway xác nhận nơi chuyển yêu cầu. Identity & Access vẫn kiểm quyền người dùng và Agent Management vẫn kiểm phạm vi nhóm. Cách cấp, giữ khoá và thay chứng chỉ nội bộ từ Phase 1 được chốt ở [ADR 0008](0008-tach-ca-agent-va-ca-noi-bo.md).
