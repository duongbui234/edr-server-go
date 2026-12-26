# Mã gỡ tự mang giờ hết hạn

Status: accepted (người dùng, 25/12/2026, vòng 1 và 3 Phase 4, Q7 và Q30). Cách mã hoá và độ dài mã ở [LLD 9.7 mục 4](../06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md#4-mã-gỡ) (người dùng, 26/12/2026).

Agent phải tự kiểm mã gỡ, vì Máy cần gỡ thường không có mạng. 04.3 mục 9.7 từng tính mã từ bí mật riêng của Agent và một số đếm, đồng thời ghi mã có hạn 24 giờ. Hai điều này không đi cùng nhau: số đếm không cho Agent biết mã được cấp lúc nào, nên hạn chỉ có trên giấy.

Mã gỡ gồm giờ hết hạn và một phần xác thực tính từ giờ đó, định danh Agent và bí mật riêng của Agent. Agent so giờ hết hạn với đồng hồ của Máy. Sửa giờ trong mã thì phần xác thực sai.

## Considered Options

- **Số đếm, không có hạn ở Agent.** Mã lộ ra thì dùng được mãi cho tới khi bí mật được cấp lại.
- **Mã đổi theo khung giờ như ứng dụng xác thực hai bước.** Mã ngắn hơn, nhưng hạn bị buộc theo khung cố định nên không chọn được 1 giờ hay 7 ngày.
- **Agent hỏi server lúc gỡ.** Thu hồi được mã, nhưng không gỡ được Máy mất mạng, là lúc cần mã nhất.

## Consequences

- Người có quyền quản trị trên Máy chỉnh lùi đồng hồ thì dùng lại được mã cũ. Bù lại một phần: Agent báo đã gỡ mà server không có mã nào còn hạn thì sinh cảnh báo mức Cao, nếu Máy còn mạng lúc gỡ.
- Cấp mã mới không huỷ được mã cũ còn hạn. Muốn huỷ thì cấp lại bí mật, và Agent phải online để nhận.
- Đổi cách tính mã về sau phải hỗ trợ song song cả Agent đã cài, nên mã cần mang phiên bản.
