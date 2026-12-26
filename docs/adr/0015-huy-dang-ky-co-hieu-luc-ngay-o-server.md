# Huỷ đăng ký có hiệu lực ngay ở server, không chờ Agent trả lời

Status: accepted (người dùng, 25/12/2026, vòng 1 Phase 4, Q6)

04.3 mục 9.7 từng thiết kế huỷ đăng ký như một lệnh: server gửi `UNENROLL`, Agent dọn chứng chỉ rồi trả kết quả, lúc đó server mới đổi trạng thái. Máy đang tắt không trả lời được, nên phải đi đường khác là thu hồi chứng chỉ khẩn cấp. Hai đường cho cùng một ý định khiến người quản trị phải biết Máy đang online hay không trước khi bấm.

Từ Phase 4, huỷ đăng ký là quyết định của server. Trong một giao dịch, Agent Management đổi trạng thái Agent sang đã huỷ đăng ký, thu hồi chứng chỉ, ghi kiểm toán và cảnh báo. Sau đó Gateway đóng phiên bằng cơ chế thông báo và đối chiếu đã có. Agent dọn dẹp khi nhận lý do đóng phiên; Agent đang offline thì nhận ở lần nối lại. Không có loại lệnh `UNENROLL`.

## Considered Options

- **Gửi lệnh và chờ kết quả.** Agent kịp gửi nốt dữ liệu và server biết chắc nó đã dọn. Đổi lại, một Agent hỏng hoặc bị chiếm quyền không trả lời thì vẫn được coi là đang quản lý, và Máy offline phải đi đường riêng.
- **Gửi lệnh, hết hạn chờ thì tự thu hồi.** Có cả hai ưu điểm nhưng thêm một trạng thái trung gian và một mốc hết hạn, trong khi kết quả cuối giống nhau.

## Consequences

- Dữ liệu Agent chưa gửi lúc bị huỷ sẽ mất.
- Server không biết Agent đã dọn xong hay chưa. Console chỉ nói server đã huỷ, không nói Máy đã gỡ.
- Phần mềm Agent vẫn còn trên Máy và vẫn cần mã gỡ để gỡ. Vì vậy Agent giữ lại bí mật mã gỡ khi dọn chứng chỉ, và server vẫn cấp mã cho Agent đã kết thúc (Q23).
- Thu hồi chứng chỉ khẩn cấp vẫn tách riêng (Q22). Nó dành cho nghi lộ khoá: làm được cả khi kiểm toán hỏng, và Agent vẫn là Agent hiện hành nên lần cài lại phải chờ duyệt. Sau khi huỷ đăng ký thì cài lại không cần duyệt.
