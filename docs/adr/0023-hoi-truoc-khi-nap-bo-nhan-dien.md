# Agent hỏi trước khi nạp bộ nhận diện, và chỉ lùi theo lệnh rút

Status: accepted (tự duyệt, 30/12/2026, cùng [LLD 06.20 mục 20 tới 40](../06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện))

Bộ nhận diện đi xuống qua đường policy ([ADR 0019](0019-ban-cap-nhat-di-qua-duong-policy.md)). Policy nói Máy phải dùng bản nào, nhưng không trả lời được hai câu:

1. Bản mới làm Agent chết ngay khi nạp thì ai biết? Policy đã giao xong, Agent không còn để báo lỗi.
2. Server giao một bản **thấp hơn** bản đang chạy. Đó là người dùng bấm Quay lại, hay là database vừa khôi phục về bản cũ? Trường hợp đầu Máy phải lùi, trường hợp sau thì không được.

**Hỏi trước khi nạp.** Agent tải đủ tệp, kiểm xong thì gửi `ContentLoadRequest`. Server ghi lại rồi mới cho phép. Giấy phép dùng trong 10 phút và chỉ trong tiến trình vừa nhận. Đây là cách của [ADR 0022](0022-agent-hoi-truoc-khi-nang-cap.md), rút còn một lần hỏi vì tải thừa vài tệp không hại gì. Giấy phép mất theo tiến trình: lần nạp còn dở thì bỏ và xin lại. Bản đã đổi xong thì khởi động lại vẫn chạy tiếp, dù mới đổi vài giây. Được phép rồi mà công cụ quét nạp quá 10 phút chưa xong thì Agent khởi động lại nó với bản cũ và báo lỗi: một Máy treo vẫn gửi tin đều, nên server không tự thấy được.

**Lệnh rút.** Mỗi quyết định của người mang một dấu là giờ PostgreSQL, luôn tăng. Mỗi lần bấm Bỏ hay Quay lại sinh một lệnh: "mọi bản cao hơn X, dùng theo dấu cũ hơn M, thì thôi dùng". Nội dung giao cho mọi Máy kèm tối đa 16 lệnh còn hiệu lực; Agent chép vào sổ. Server và Agent dùng cùng một phép so cho cả ba câu hỏi: Máy có phải rời bản đang chạy không, có được tự về bản trước trên đĩa không, có được nạp bản đang được giao không. Khôi phục database chỉ đưa các lệnh cũ trở lại nên không Máy nào lùi; Máy còn nhớ lệnh rút thì từ chối bản mà database cũ giao lại. Phát hành lại một bản đã rút thì dấu mới lớn hơn lệnh, nên không phải xoá gì.

**Phải rời thì rời ngay.** Máy đang chạy một bản bị rút thì về bản trước trên đĩa luôn, không tải, không hỏi, kể cả khi mất mạng hay đĩa đầy. Không có bản trước dùng được thì nạp bản được giao, dù bản đó từng làm Máy này chết.

**Tự về bản cũ.** Agent tự đếm số lần chết đột ngột của từng gói, bằng một dấu dừng trong sổ của chính nó, tách khỏi sổ chạy thử mà bộ khởi động của 06.21 giữ; tắt máy bình thường không bao giờ tính. Đủ ba lần thì về bản trước đó và báo lỗi, nhưng không bao giờ về một bản bị rút. Gói chạy yên đủ 8 giờ cộng dồn thì thôi đếm. Bản đã làm Máy chết ba lần thì Máy đó không thử lại, dù có quyết định mới, trừ khi nó không còn bản nào dùng được: khi đó 24 giờ thử một lần.

**Nói ra số lần chết.** Mỗi `Status` mang số lần chết của bản đang chạy. Máy sập rồi bật lại trong vài phút trông giống hệt một Máy tốt, nên thiếu số này thì một bản làm sập cả nhóm thử vẫn tự ra mọi Máy. Số đó lớn hơn 0 thì Máy thử chưa được tính là ổn, tới khi bản đó chạy yên đủ 8 giờ trên nó.

Quyết định này khó đảo ngược: quy tắc nằm trong Agent đã cài, và Agent bản đầu tiên biết đổi bộ nhận diện phải làm đúng thì server mới gỡ được một bản xấu khỏi mọi Máy.

## Considered Options

- **Agent luôn theo đúng bản được giao, kể cả thấp hơn.** Đơn giản nhất, và là cách policy thường làm. Khôi phục database làm cả tổ chức mất bộ nhận diện mới mà không ai bấm gì; điểm (d) của spec cấm việc này.
- **Agent không bao giờ lùi.** An toàn khi khôi phục, nhưng không còn nút Quay lại, nhu cầu 40 của spec.
- **Một cờ "cho phép lùi" chung cho cả tổ chức.** Máy tắt suốt một lần quay lại, về sau bật lên khi cờ còn đó, sẽ lùi nhầm dù bản nó đang chạy không liên quan. Dấu phải gắn với "cao hơn bản nào".
- **Đánh số thứ tự cho quyết định.** Khôi phục database làm số lùi lại, một quyết định mới trùng số với quyết định cũ; lý do này đã ghi ở ADR 0022.
- **Hai danh sách: dấu quay lại gắn với ba bản đang mở, và danh sách phiên bản đang bị rút.** Bản nháp của vòng review 2. Mỗi danh sách trả lời một nửa câu hỏi "bản này còn dùng được không", nên có lúc không cái nào nhắc tới bản Máy đang chạy, và bản được phát hành lại vẫn nằm trong danh sách bị rút của Máy.
- **Khởi động lại khi bản mới chưa chạy đủ 1 phút thì về bản trước rồi xin phép lại.** Cũng của vòng 2, để người trực còn chặn được Máy đang chết đi sống lại. Tắt máy bình thường đúng phút đầu thì cũng về bản trước, mà bản trước có thể đã bị rút, và Máy mất bộ nhận diện. Bỏ luật này thì Máy chết quá nhanh không nhận được lệnh mới, nhưng sau tối đa ba lần chết nó tự rời bản đó.
- **Phải rời thì tải bản được giao trước, rồi mới tính tới bản trước trên đĩa.** Đỡ một lần đổi bản. Nhưng Máy đầy đĩa hay mất mạng ở lại bản xấu trong khi bản tốt nằm sẵn trên đĩa.
- **Server tự suy ra Máy có còn bản dùng được không**, thay vì để Agent nói. Sau khi khôi phục database, server quên lệnh rút mà Máy còn nhớ.
- **Server tự đoán Máy vừa chết từ một quãng vắng `Status`.** Không phân biệt được sập với tắt mở bình thường hay mất mạng vài phút. Agent thì biết chắc, vì nó đã ghi sổ.
- **Phát hiện bản làm chết Agent bằng việc Máy im lặng.** Không phân biệt được với Máy tắt, và không biết Máy im lặng vì nạp bản này hay vì lý do khác. Vẫn dùng nó làm lớp thứ hai ở nhóm thử, không làm lớp duy nhất.

## Consequences

- Agent Management dừng thì không Máy nào đổi bộ nhận diện. Chấp nhận được: Máy vẫn dùng bản đang chạy.
- Lùi server về bản chưa có phần này cũng dừng mọi việc đổi bộ nhận diện.
- Sau khi khôi phục phải chạy `command restored`. Quên thì Agent Management tự nhận ra lúc khởi động, vì bảng nạp lại từ bản đổ mang một số mới. Khôi phục theo thời điểm và chép ổ đĩa thì không nhận ra được: khi đó, nếu chưa Máy thử nào biết quyết định bỏ, bản đang thử trong bản sao có thể tự ra mọi Máy; Máy đã nhận lệnh rút vẫn từ chối nó.
- Sau `command restored`, bản đang thử bị giữ và bản đang phát hành tạm dừng tới khi Administrator xem. Người dùng đã chọn cùng nguyên tắc cho nâng cấp Agent (Q37, 30/12/2026).
- Máy đã chết ba lần vì một bản thì chỉ dùng bản khác khi còn bản khác, kể cả khi ba lần đó là mất điện. Nhóm thử chỉ có Máy như vậy thì bản không tự ra được, phải bấm Phát hành ngay.
- Máy thử tắt lúc tan ca là chưa ổn sau 5 phút, và Máy thử mất điện một lần là chưa ổn tới khi chạy yên đủ 8 giờ. Quá 20% nhóm thử như vậy thì bản tốt ra muộn hơn, thường là hôm sau.
- Gỡ, cài lại hay chuyển nhóm một Máy thử đang im lặng không làm bản đang thử tốt lên: nó vẫn được tính tới khi có người xem và bấm Cho đi tiếp.
- Đăng ký lại với cùng server không xoá sổ. Agent nhận ra cùng server bằng CA gốc nhận lúc đăng ký.
- Mất điện đột ngột ba lần trước khi bản mới chạy yên đủ 8 giờ cũng làm Máy về bản cũ, dù bản mới không có lỗi: từ trên Máy không phân biệt được với Windows sập.
- Agent phải giữ thêm một bản trên đĩa để tự về khi bản mới làm nó chết: tối đa ba lần cỡ một bộ nhận diện trong lúc dựng.
