# Agent hỏi trước khi nạp bộ nhận diện, và chỉ lùi theo dấu quay lại

Status: proposed (30/12/2026, cùng [LLD 06.20 mục 20 tới 40](../06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện))

Bộ nhận diện đi xuống qua đường policy ([ADR 0019](0019-ban-cap-nhat-di-qua-duong-policy.md)). Policy nói Máy phải dùng bản nào, nhưng không trả lời được hai câu:

1. Bản mới làm Agent chết ngay khi nạp thì ai biết? Policy đã giao xong, Agent không còn để báo lỗi.
2. Server giao một bản **thấp hơn** bản đang chạy. Đó là người dùng bấm Quay lại, hay là database vừa khôi phục về bản cũ? Trường hợp đầu Máy phải lùi, trường hợp sau thì không được.

**Hỏi trước khi nạp.** Agent tải đủ tệp, kiểm xong thì gửi `ContentLoadRequest`. Server ghi lại rồi mới cho phép. Giấy phép dùng trong 10 phút và chỉ trong tiến trình vừa nhận. Đây là cách của [ADR 0022](0022-agent-hoi-truoc-khi-nang-cap.md), rút còn một lần hỏi vì tải thừa vài tệp không hại gì. Giấy phép mất theo tiến trình: Agent khởi động lại khi bản mới chưa chạy ổn đủ 1 phút thì về bản trước và xin phép lại, để server còn chỗ từ chối một bản vừa bị dừng. Được phép rồi mà công cụ quét nạp quá 10 phút chưa xong thì Agent khởi động lại nó với bản cũ và báo lỗi: một Máy treo vẫn gửi tin đều, nên server không tự thấy được.

**Dấu quay lại.** Mỗi quyết định của người mang một dấu là giờ PostgreSQL, luôn tăng. Nội dung giao cho Agent kèm tối đa ba dấu quay lại, của bản đang phát hành, bản trước và bản đang thử; mỗi dấu nói "Máy ở bản cao hơn X phải rời". Agent nhớ dấu lớn nhất mà bản đang chạy đã theo, và chỉ lùi khi gặp một dấu lớn hơn. Khôi phục database chỉ đưa các dấu cũ trở lại, nên không Máy nào lùi. Agent cũng nhớ các bản nó đã rời, nên database cũ giao lại một bản trong đó thì nó từ chối.

**Các bản đang bị rút.** Nội dung giao cho mọi Máy còn kèm tối đa 16 phiên bản đang bị rút. Dấu quay lại chỉ nói Máy có phải rời bản **đang chạy** không; Máy tắt lúc bản 3 bị rút rồi lên thẳng bản 4 thì không gặp dấu nào về bản 3, và khi bản 4 hỏng nó sẽ tự về bản 3. Agent chép danh sách này vào sổ và không bao giờ tự về một bản trong đó.

**Tự về bản cũ.** Agent tự đếm số lần chết đột ngột trong 24 giờ sau khi nạp, bằng dấu dừng sạch của [06.21 mục 8.4](../06-thiet-ke-chi-tiet/21-nang-cap-agent.md#84-chạy-thử-bản-mới-quay-về-bản-cũ). Đủ ba lần thì về bản trước đó và báo lỗi, nhưng không bao giờ về một bản đã rời hay đang bị rút. Bản đã làm Máy chết ba lần thì Máy đó không thử lại, dù có quyết định mới.

Quyết định này khó đảo ngược: quy tắc nằm trong Agent đã cài, và Agent bản đầu tiên biết đổi bộ nhận diện phải làm đúng thì server mới gỡ được một bản xấu khỏi mọi Máy.

## Considered Options

- **Agent luôn theo đúng bản được giao, kể cả thấp hơn.** Đơn giản nhất, và là cách policy thường làm. Khôi phục database làm cả tổ chức mất bộ nhận diện mới mà không ai bấm gì; điểm (d) của spec cấm việc này.
- **Agent không bao giờ lùi.** An toàn khi khôi phục, nhưng không còn nút Quay lại, nhu cầu 40 của spec.
- **Một cờ "cho phép lùi" chung cho cả tổ chức.** Máy tắt suốt một lần quay lại, về sau bật lên khi cờ còn đó, sẽ lùi nhầm dù bản nó đang chạy không liên quan. Dấu phải gắn với "cao hơn bản nào".
- **Đánh số thứ tự cho quyết định.** Khôi phục database làm số lùi lại, một quyết định mới trùng số với quyết định cũ; lý do này đã ghi ở ADR 0022.
- **So bản trước trên đĩa với `returns` thay vì gửi danh sách bản bị rút.** Không thêm trường nào. Nhưng `returns` chỉ mang dấu của bản đang mở: sau hai lần phát hành nữa thì không còn dấu nào nhắc tới bản đã rút, và Máy tắt lâu vẫn tự về đúng bản đó.
- **Agent chạy tiếp bản mới sau khi khởi động lại, không xin phép lại.** Đỡ một lần nạp khi mất điện. Nhưng Máy đang chết đi sống lại thì không nút nào của người trực tới được nó.
- **Phát hiện bản làm chết Agent bằng việc Máy im lặng.** Không phân biệt được với Máy tắt, và không biết Máy im lặng vì nạp bản này hay vì lý do khác. Vẫn dùng nó làm lớp thứ hai ở nhóm thử, không làm lớp duy nhất.

## Consequences

- Agent Management dừng thì không Máy nào đổi bộ nhận diện. Chấp nhận được: Máy vẫn dùng bản đang chạy.
- Lùi server về bản chưa có phần này cũng dừng mọi việc đổi bộ nhận diện.
- Sau khi khôi phục phải chạy `command restored`. Quên chạy mà chưa Máy thử nào biết quyết định bỏ thì bản đang thử trong bản sao có thể tự ra mọi Máy; Máy đã rời bản đó vẫn từ chối nó.
- Sau `command restored`, bản đang thử bị giữ và bản đang phát hành tạm dừng tới khi Administrator xem. Người dùng đã chọn cùng nguyên tắc cho nâng cấp Agent (Q37, 30/12/2026).
- Máy đã chết ba lần vì một bản thì chỉ dùng được bản khác, kể cả khi ba lần đó là mất điện. Nhóm thử chỉ có Máy như vậy thì bản không tự ra được, phải bấm Phát hành ngay.
- Đăng ký lại với cùng server không xoá sổ. Agent nhận ra cùng server bằng CA gốc nhận lúc đăng ký.
- Mất điện đột ngột ba lần trong 24 giờ sau khi nạp cũng làm Máy về bản cũ, dù bản mới không có lỗi: từ trên Máy không phân biệt được với Windows sập.
- Agent phải giữ thêm một bản trên đĩa để tự về khi bản mới làm nó chết: tối đa ba lần cỡ một bộ nhận diện trong lúc dựng.
