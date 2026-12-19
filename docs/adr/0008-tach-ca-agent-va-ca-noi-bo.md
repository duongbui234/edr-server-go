# Tách Agent CA và Internal CA

Status: accepted (19/12/2026, vòng 4 Phase 1, Q32–Q33)

[Agent Gateway](../04-ke-hoach-trien-khai-backend-va-console.md) vừa nhận kết nối từ EDR Agent vừa gọi Agent Management. Dùng chung một CA sẽ giảm số khoá ký phải quản lý, nhưng khi đó cả hai đường đều tin chứng chỉ từ cùng một nguồn cấp. Chọn hai CA độc lập để giữ nguyên danh tính Agent khi bổ sung [mTLS nội bộ](0007-mtls-noi-bo-cho-danh-tinh-va-quan-tri.md).

| CA | Chứng chỉ được cấp | Nơi giữ khoá ký |
| --- | --- | --- |
| Agent CA của Phase 0 | EDR Agent và đầu nhận kết nối trên cổng 8443 của Agent Gateway | Giữ cách cấp của [06.11](../06-thiet-ke-chi-tiet/11-dang-ky-agent.md). Agent Management cần khoá này để ký khi đăng ký. |
| Internal CA | Danh tính nội bộ của API Gateway, Identity & Access, Agent Gateway và Agent Management | Chỉ bước cấp và thay chứng chỉ nội bộ được dùng khoá ký này. |

Agent Gateway có hai cặp khoá và chứng chỉ riêng. Trên đường nội bộ, mỗi tiến trình chỉ nhận khoá riêng của mình, chứng chỉ tương ứng và chứng chỉ CA cần tin cậy. Kiểm cả danh tính của bên gọi lẫn quyền gọi từng thao tác theo ADR 0007.

Chứng chỉ nội bộ của lab có hạn một năm. Khi khởi động lab, cấp lại trước khi chạy các tiến trình nếu chứng chỉ còn dưới 30 ngày, đã hết hạn hoặc do sai CA ký. Với lab chạy liên tục, báo trước khi hết hạn để vận hành chủ động thay. Kiểm tra lúc khởi động không bảo đảm tự thay chứng chỉ khi tiến trình đang chạy.
