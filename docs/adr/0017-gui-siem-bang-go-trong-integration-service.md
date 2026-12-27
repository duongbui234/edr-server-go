# Gửi cảnh báo sang SIEM bằng Go, trong Integration Service

Status: accepted (người dùng, 27/12/2026, vòng hỏi Phase 5, Q4; cách gửi lại ở Q15 và Q16)

04.3 từng đặt Alert sink là một container Vector riêng, đọc topic `alert` rồi gửi syslog qua TLS. Từ Phase 5, phần này là mã Go nằm trong Integration Service, đọc `alert` bằng consumer group riêng. Event normalize và Event sink vẫn là Vector.

Lý do chính là cảnh báo mất mà không ai biết. Theo mã nguồn của bản Vector đang ghim ([ADR 0012](0012-binary-vector-da-va-qua-ghcr-ghim-digest.md)), khi kết nối tới SIEM đứt, bản ghi đang chờ trong sink (tối đa khoảng 1.000) bị bỏ, có nhánh vẫn tính là đã giao, nên offset đi qua chúng. Đây là kết luận từ việc đọc mã, chưa dựng lại bằng thử nghiệm. Hai lý do nữa: Vector đọc cấu hình từ tệp trong khi đích SIEM được sửa trên Console, và nó không có sẵn kiểu đóng khung mà RFC 5425 mục 4.3 bắt buộc.

Syslog không có xác nhận ở tầng ứng dụng, nên viết bằng Go cũng không biết SIEM đã đọc tới dòng nào. Vì vậy khi nối lại, Integration Service gửi lại mọi dòng đã gửi trong 5 phút trước lúc đứt. Administrator gửi lại được một khoảng giờ bất kỳ trong 7 ngày topic còn giữ. Mỗi dòng mang ID của bản tin cảnh báo, giữ nguyên khi gửi lại.

## Considered Options

- **Vector, như 04.3 cũ.** Đỡ viết phần đọc bus và nối lại. Phải vá thêm sink, tự ghép độ dài khung bằng VRL, thêm cách nạp lại cấu hình, và giữ hai bộ dựng CEF bằng hai ngôn ngữ.
- **Go, container riêng.** SIEM hỏng nặng cũng không đụng tới email và việc kéo IoC. Đổi lại có thêm một nơi giữ bí mật kết nối, thêm một danh tính mTLS, một role database và một chỗ mở tường lửa.

## Consequences

- SIEM có thể nhận trùng và phải bỏ trùng theo ID bản tin. Không bỏ trùng thì cộng `cnt` ra số lớn hơn thật.
- Chỉ "5 phút trước lúc đứt" thì một SIEM treo lâu hơn 5 phút vẫn làm mất dòng trong bộ đệm. Vì vậy một dòng chỉ được coi là xong khi SIEM đã đóng sạch kết nối sau nó; EDR đóng và mở lại kết nối định kỳ để lấy tín hiệu đó ([06.22 mục 6.3](../06-thiet-ke-chi-tiet/22-integration-service.md#63-khi-nào-một-dòng-được-coi-là-xong), bổ sung ngày 28/12/2026).
- SIEM ngừng quá 7 ngày thì mất phần đã hết hạn trên topic. Cảnh báo vẫn còn ở Alert Management.
- Integration Service là nơi duy nhất gọi ra ngoài, nhưng chiếm được nó thì đọc được mọi cảnh báo và mọi bí mật kết nối.
- Ba việc của service dùng chung một tiến trình, nên một việc treo không được giữ hai việc kia.
- Bộ dựng CEF của Alert Management được dùng lại. Bộ mẫu ở `internal/contract/alertcontract/testdata/cef/` không còn phải kiểm bằng VRL.
