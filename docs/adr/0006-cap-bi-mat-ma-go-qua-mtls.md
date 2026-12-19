# Cấp bí mật mã gỡ qua mTLS sau khi đăng ký

Status: accepted (người dùng, 19/12/2026, cho backend và Agent giả lập Phase 1). Hợp đồng dùng chung qua cổng 8443 còn chờ Techlead và đội Agent đối chiếu.

[04.3 mục 9.2](../03-kien-truc-backend-ban-01-04.html) v0.7 và bản Phase 0 của [06.11](../06-thiet-ke-chi-tiet/11-dang-ky-agent.md) từng dự kiến trả bí mật mã gỡ trong kết quả đăng ký. Nếu KT-05 mất phản hồi sau khi dùng lượt token cuối, server phải cho phép lấy lại kết quả. Người có bản sao yêu cầu có thể gửi lại cả CSR và chữ ký cũ. So nguyên CSR hay so khoá công khai đều chưa chứng minh người đang gửi giữ khoá riêng.

Tách việc nhận chứng chỉ khỏi việc nhận bí mật. Cả lần đầu và lần gửi lại, `Enroll` trả định danh và chứng chỉ, để trống `uninstall_secret`. Agent dùng chứng chỉ và khoá riêng để xác thực qua mTLS. Chỉ khi đó server mới được cấp bí mật của chính Agent đã xác thực. Không dùng `agent_id` tự khai để chọn bí mật.

Chỉ gửi bí mật sau khi chấp nhận phiên mTLS và Agent báo trong `Hello` rằng có thể nhận và xác nhận đã lưu. Khi thiếu thông tin này, giữ luồng cũ. [Agent giả lập Phase 0](../../internal/agentsim/session.go) đang chờ kết quả của lô đã gửi và có thể báo lỗi nếu nhận một loại bản tin mới. Sau khi nâng cấp Agent, dùng phiên hợp lệ đầu tiên có hỗ trợ để cấp bổ sung.

Agent chỉ xác nhận sau khi đã lưu an toàn. Nếu mất kết nối trước khi server nhận xác nhận, gửi lại **cùng bí mật** ở phiên hợp lệ kế tiếp có hỗ trợ. Agent đã lưu thì xác nhận lại. Quá trình này không gọi lại `Enroll` và không trừ lượt token.

Nếu Agent báo mất bí mật **sau khi server đã nhận xác nhận**, dừng cấp tự động. Phase 1 hiển thị “Cần xử lý” trên console. Việc 4.3 cho phép Administrator khởi tạo lại có kiểm toán. Server tạo bí mật mới, chuyển qua mTLS và chờ Agent xác nhận đã lưu trước khi báo cấp lại thành công.

Trước khi đổi giao thức, cần thống nhất với đội Agent cách biểu diễn bản tin cấp và xác nhận trong [hợp đồng phiên](../../proto/edr/lab/uplink/v1/uplink.proto). [Hợp đồng đăng ký](../../proto/edr/lab/enroll/v1/enroll.proto) đã có trường số 4 dành cho `uninstall_secret`. Giữ số trường này cho đến khi duyệt thay đổi tương thích.
