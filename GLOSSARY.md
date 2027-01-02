# EDR Server

EDR Server quản lý các bản cài EDR Agent, phân tích dữ liệu từ máy được bảo vệ và hỗ trợ đội SOC xử lý cảnh báo.

## Thuật ngữ

**Máy**
Thiết bị được EDR Server bảo vệ. Một **Máy** có thể có nhiều bản cài **Agent** kế tiếp nhau trong lịch sử.

**Agent**
Một bản cài EDR Agent trên **Máy**, có định danh riêng sau khi đăng ký. Khi cài lại trên cùng **Máy**, bản cài mới có định danh mới.

**Phiên Agent**
Khoảng thời gian một **Agent** duy trì kết nối đã xác thực với EDR Server. Cùng một **Agent** có thể mở nhiều phiên kế tiếp nhau.

**Phiên người dùng**
Khoảng thời gian EDR Server công nhận lần đăng nhập của người dùng Web Console. Phiên này độc lập với **phiên Agent** trên các **Máy** mà người dùng quản lý.

**Token đăng ký**
Bí mật cho phép đăng ký **Agent** vào một nhóm **Máy** xác định, trong thời hạn và số lượt được cấp.

**Xung đột đăng ký**
Tình huống một bản cài mới khai thông tin nhận dạng trùng với **Máy** đã có và cần xác minh trước khi thay thế **Agent** cũ.

**Yêu cầu đăng ký chờ duyệt**
Đề nghị thay thế một **Agent hiện hành** cụ thể, đang chờ Administrator xử lý vì có **xung đột đăng ký**. Trong thời gian chờ, bản cài mới chưa được cấp danh tính và chưa chiếm lượt của **token đăng ký**.

**Yêu cầu đăng ký lỗi thời**
Yêu cầu thay thế một **Agent** đã thôi là **Agent hiện hành** của **Máy**. Administrator không thể dùng yêu cầu này để thay thế bản cài kế tiếp.

**Agent hiện hành**
Bản cài **Agent** đang được quản lý trên **Máy**, kể cả khi đang offline hoặc mất liên lạc lâu. Bản cài đã bị thay thế, đã gỡ hoặc đã huỷ đăng ký chỉ còn trong lịch sử.

**Tình trạng kết nối**
Cho biết **Agent** đang chờ phiên đầu tiên, đang kết nối (online) hay đã mất kết nối (offline).

**Trạng thái vòng đời Agent**
Cho biết bản cài **Agent** đang hoạt động, mất liên lạc lâu, đã huỷ đăng ký, đã gỡ hay đã bị thay thế. Một **Agent** đang hoạt động có thể tạm thời offline.

**Mã gỡ**
Mã mang sẵn giờ hết hạn mà người quản trị tại **Máy** nhập để được phép gỡ một bản cài **Agent** cụ thể. Cấp mã mới không làm mã cũ còn hạn mất hiệu lực; chỉ cấp lại **bí mật mã gỡ** mới huỷ được mã cũ.

**Bí mật mã gỡ**
Bí mật riêng của từng **Agent** mà EDR Server dùng để tạo **mã gỡ** và **Agent** dùng để kiểm tra mã đó. Administrator cấp lại được khi **Agent** báo mất hoặc khi nghi đã lộ; bí mật mới chỉ có hiệu lực sau khi **Agent** xác nhận đã lưu.

**Thu hồi chứng chỉ khẩn cấp**
Thao tác của Administrator nhằm vô hiệu hoá ngay chứng chỉ của một **Agent** khi có nguy cơ lộ khoá riêng. Người thực hiện phải nêu lý do và để lại bằng chứng cho kiểm toán.

**Telemetry**
Dữ liệu quan sát mà **agent** thu từ **máy**, như hoạt động tiến trình, tệp và kết nối mạng.

**Hàng đợi gửi**
Nơi **Agent** giữ dữ liệu chờ gửi lên EDR Server, chia thành nhiều luồng. Khi **Agent** tạo hàng đợi mới, số thứ tự bắt đầu lại từ đầu và hàng đợi cũ trở thành **hàng đợi đã nghỉ**.

**Hàng đợi đã nghỉ**
**Hàng đợi gửi** đã được thay bằng hàng đợi mới. EDR Server không nhận dữ liệu của hàng đợi này nữa, kể cả khi **Máy** được khôi phục ảnh đĩa cũ; bản ghi chưa được xác nhận trong đó được tính là mất.

**Bản ghi nguồn**
Một mục dữ liệu được **Agent** đánh số trong một luồng của **hàng đợi gửi**. Bản ghi giữ nguyên số và nội dung khi **Agent** gửi lại, kể cả khi ghép vào lô khác.

**Lô**
Tập hợp các **bản ghi nguồn** có số thứ tự liên tiếp trên cùng một luồng mà **Agent** gửi trong một lần.

**Mốc nhận**
Số thứ tự cao nhất mà EDR Server đã xác nhận liên tục cho một luồng trong hàng đợi của **Agent**, kể cả các khoảng đã ghi nhận để đối soát. Mốc này cho biết **Agent** có thể gửi tiếp từ đâu.

**Khoảng mất**
Một đoạn số liên tiếp của một luồng trong **hàng đợi gửi** mà EDR Server ghi nhận là không nhận được: **Agent** khai báo đã bỏ khi hàng đợi đầy, hàng đợi bị thay bằng **hàng đợi đã nghỉ**, hoặc **mốc nhận** của server thấp hơn mốc **Agent** báo (khi đó gọi là **khoảng cần đối soát**). Không dùng "khoảng thiếu" cho khái niệm này.

**Khoảng cần đối soát**
Dải số thứ tự mà EDR Server từng xác nhận với **Agent** nhưng **mốc nhận** sau khi khôi phục không còn bao quát. Dữ liệu trong khoảng này có thể vẫn còn trong kho.

**Phạm vi bị chặn sau khôi phục**
Các **bản ghi nguồn** có thể đã được tiếp nhận nhưng EDR Server mất thông tin lúc nhận sau khi khôi phục dữ liệu. Trong lúc đối soát, server chặn cả nhận lại lẫn tra cứu cho đến khi xác minh xong. Ngay cả khi **mốc nhận** của hai bên khớp nhau, phạm vi này vẫn có thể tồn tại.

**Lịch sử bảo vệ**
Các **sự kiện** ghi lại kết quả từng lần quét, thao tác cách ly, khôi phục hoặc xoá tệp và hành vi can thiệp **Agent**.

**Sự kiện**
Dữ liệu đã chuẩn hoá trong kho sự kiện, có thể đến từ **telemetry**, hoạt động bảo vệ trên **Máy** hoặc **cảnh báo tại máy**. Các bản sao của cùng một **bản ghi nguồn** chỉ tính là một **sự kiện** khi tra cứu và phát hiện.

**Nhóm Máy lúc nhận**
Nhóm của **Agent** khi EDR Server tiếp nhận **bản ghi nguồn** lần đầu. **Sự kiện** giữ nguyên nhóm này khi **Agent** chuyển nhóm hoặc gửi lại dữ liệu.

**Tên Máy lúc nhận**
Tên **Máy** trong hồ sơ **Agent** khi EDR Server tiếp nhận **bản ghi nguồn** lần đầu. Tên trống được ghi nhận là chưa biết. Đổi tên **Máy** sau đó không đổi tên hiển thị trên **sự kiện** cũ, kể cả khi gửi lại.

**Giờ phát sinh**
Thời điểm hoạt động xảy ra trên **Máy**, do **Agent** ghi nhận.

**Giờ nhận**
Thời điểm EDR Server tiếp nhận **bản ghi nguồn** lần đầu. Gửi lại cùng bản ghi không làm thay đổi giờ này.

**Giờ ghi kho**
Thời điểm kho ghi một bản của **sự kiện**. Các bản sao của cùng một **sự kiện** có thể có giờ ghi kho khác nhau.

**Cảnh báo tại máy**
Phát hiện do lớp bảo vệ trên **máy** báo lên. EDR Server tiếp nhận phát hiện này như một **sự kiện**.

**Mốc đọc an toàn**
Giờ ghi kho mà mọi **sự kiện** ghi trước đó đều đã đọc được. Việc phát hiện chỉ đọc tới mốc này để không bỏ sót **sự kiện** của một lần ghi chậm. Khác với **mốc nhận**, vốn đếm **bản ghi nguồn** của từng **Agent**.

**Luật phát hiện**
Điều kiện mà EDR Server so với các **sự kiện** đã lưu. Luật lọc xét từng **sự kiện**. Luật đếm xét số **sự kiện** có chung một **thực thể** trong một khoảng thời gian.

**Chế độ luật**
Cho biết **luật phát hiện** đang ở mức nào: Nháp (không chạy), Chạy thử (có **kết quả khớp luật** nhưng không tạo **cảnh báo**), Bật cảnh báo, hoặc Tạm dừng.

**Gói luật**
**Gói cập nhật** chứa nhiều **luật phát hiện** do bên phát hành soạn. EDR Server dùng gói này, không gửi xuống **Agent**. Người dùng chỉ đổi được **chế độ luật** của luật trong gói; muốn sửa nội dung thì nhân bản thành luật của mình.

**Kết quả khớp luật**
Lần một hoặc nhiều **sự kiện** thỏa điều kiện của **luật phát hiện**. Luật ở chế độ Chạy thử vẫn có thể tạo kết quả khớp.

**Khoảng trống phát hiện**
Một đoạn thời gian ghi kho mà một **luật phát hiện** chưa quét, hoặc quét chưa đủ. Dữ liệu vẫn có thể còn trong kho, khác với **khoảng mất** là dữ liệu chưa từng tới server.

**Quét bù**
Việc cho một **luật phát hiện** đọc lại một **khoảng trống phát hiện**. **Sự kiện** đã khớp trước đó không bị tính lần nữa.

**Thực thể**
Thứ mà các **kết quả khớp luật** trong một **cảnh báo** có chung, như một bản cài **Agent**, một địa chỉ IP hoặc một tài khoản.

**Cửa sổ gộp**
Khoảng thời gian mà các **kết quả khớp luật** của cùng một luật và cùng một **thực thể** được gộp vào một **cảnh báo**. Sang cửa sổ mới thì có **cảnh báo** mới. Mặc định dài một **ngày phát hiện**.

**Ngày phát hiện**
Khoảng 24 giờ bắt đầu lúc 03:00 giờ Việt Nam. Dùng cho **cửa sổ gộp** mặc định và cho các trần kết quả trong ngày của một **luật phát hiện**.

**Cooldown**
Khoảng cách tối thiểu giữa hai lần cập nhật của cùng một **cảnh báo**. Kết quả tới trong lúc chờ được cộng dồn, không bị bỏ.

**Cảnh báo**
Hồ sơ về một phát hiện mà đội SOC có thể xem và xử lý trên console. Một cảnh báo có thể gộp nhiều **kết quả khớp luật**, có số lần xuất hiện và trạng thái xử lý.

**Bản tin cảnh báo**
Một lần cập nhật của **cảnh báo** gửi từ nơi phát hiện tới nơi lưu **cảnh báo**. Bản tin đầu tạo **cảnh báo**, các bản tin sau cộng thêm số lần. Gửi lại cùng một bản tin không làm số lần tăng.

**Cảnh báo hệ thống**
**Cảnh báo** do chính EDR Server sinh ra về Agent, tài khoản quản trị, tình trạng phát hiện hoặc kết nối tới SIEM, máy chủ email và **nguồn IoC**, không phải từ việc so **sự kiện** với **luật phát hiện** của đội SOC.

**Đối tượng**
Giá trị cụ thể có trong **cảnh báo** mà đội SOC tìm được, như địa chỉ IP, tài khoản, tên tệp hoặc hash. Khác với **thực thể**, vốn là thứ dùng để gộp.

**Trạng thái xử lý**
Mới, Đang xử lý, Đã xử lý hoặc Cảnh báo sai. **Cảnh báo** đã đóng mà còn nhận **bản tin cảnh báo** thì giữ nguyên trạng thái và hiện là còn tiếp diễn.

**Gửi lại sang SIEM**
Việc gửi thêm lần nữa các **bản tin cảnh báo** đã gửi sang SIEM, giữ nguyên ID của chúng. Xảy ra tự động khi kết nối bị đứt, hoặc theo khoảng giờ Administrator chọn. Khác với **quét bù**, vốn đọc lại **sự kiện**.

**Quy tắc email**
Điều kiện chọn **cảnh báo** cần báo qua email, kèm danh sách người nhận. Mỗi **cảnh báo** sinh tối đa một email cho mỗi quy tắc, vào lần đầu nó khớp, kể cả khi khớp muộn vì tăng mức độ hoặc lan sang **nhóm Máy** khác.

**Thư gửi ngay và thư gom**
**Cảnh báo** mức Nghiêm trọng đi ngay bằng thư gửi ngay, mỗi **quy tắc email** và người nhận tối đa 10 thư trong 10 phút. Phần còn lại dồn trong một cửa sổ 1–5 phút rồi đi chung một thư gom.

**IoC**
Chỉ dấu về nguy cơ xâm nhập, như hash tệp hoặc địa chỉ IP, dùng để đối chiếu với **sự kiện**.

**Danh sách IoC**
Tập **IoC** có tên, nhập từ một tệp hoặc do một **nguồn IoC** cung cấp. Nhập lại tệp cùng tên thì thay trọn nội dung; danh sách của nguồn thì không nhập đè bằng tệp được.

**Nguồn IoC**
Nơi bên ngoài công bố **IoC** mà EDR Server tự kéo về theo lịch. Mỗi nguồn giữ đúng một **danh sách IoC** riêng.

**Bản chép nguồn**
Các đối tượng STIX đã đọc của một **nguồn IoC**, do Integration Service giữ. Mỗi lần giao dựng **danh sách IoC** của nguồn từ bản chép, nên một lượt kéo đứt giữa chừng không làm mất **IoC** nào.

**Kéo thử**
Lần kéo đầu của một **nguồn IoC**, cho Administrator xem nhận được gì và bỏ qua gì trước khi bật nguồn. Chưa **IoC** nào có hiệu lực. Khác với **luật phát hiện** ở chế độ Chạy thử.

**Bản kéo chờ xác nhận**
Kết quả kéo làm mất quá nửa **danh sách IoC** của nguồn. EDR Server giữ danh sách cũ cho tới khi Administrator xác nhận; Administrator bỏ bản đó thì danh sách cũ ở lại.

**Thu hồi IoC**
Đánh dấu một **IoC** là sai. Thu hồi ở danh sách của một **nguồn IoC** chỉ có tác dụng ở danh sách đó; thu hồi ở danh sách nhập từ tệp, hay từ một cảnh báo, có tác dụng ở mọi **danh sách IoC** đang có nó. Ở danh sách nhập từ tệp, lần nhập sau có lại giá trị đó thì nó có hiệu lực trở lại. Ở danh sách của **nguồn IoC**, chỉ khi nguồn phát hành phiên bản mới hơn của chính IoC đó; kéo lại phiên bản cũ thì vẫn là đã thu hồi.

**Loại trừ**
Khai rằng một giá trị không bao giờ là dấu hiệu xấu với tổ chức, kể cả khi **danh sách IoC** nhập hoặc kéo về sau có nó.

**Truy vấn đã lưu**
Một câu truy vấn trên trang Sự kiện được đặt tên để chạy lại, của một người dùng hoặc chia sẻ cho cả đội. Chạy truy vấn được chia sẻ vẫn chỉ thấy **sự kiện** trong phạm vi nhóm của người chạy.

**Cây tiến trình**
Các tiến trình cha và con quanh một **sự kiện**, dựng lại từ các **sự kiện** đã lưu. Chỗ thiếu **sự kiện** khởi chạy được hiện ra chứ không đoán.

**Đối chiếu lùi**
Việc so một **IoC** vừa nhập với các **sự kiện** đã lưu từ trước. Kết quả khớp tạo **cảnh báo** thật. **Luật phát hiện** mới bật thì không xét lại dữ liệu cũ theo cách này.

**Bản ghi kiểm toán**
Bằng chứng về một thao tác: ai làm, làm gì, lên đối tượng nào, lúc nào, kết quả ra sao. Bản gốc nằm ở nơi thực hiện thao tác. **Bản gom kiểm toán** là bản sao của mọi nơi đặt chung một chỗ để tra cứu; chỗ giữ bản gom là **kho gom kiểm toán**.

**Mốc đầy đủ**
Thời điểm mà mọi **bản ghi kiểm toán** ghi trước đó đã rời nơi ghi để vào **kho gom kiểm toán**. Không thấy bản ghi sau mốc này chưa có nghĩa là không có.

**Nhóm Máy**
Nơi xếp các **Máy** dùng chung **policy**. Các nhóm tạo thành một cây có một **nhóm gốc**; mỗi **Máy** thuộc đúng một nhóm.

**Nhóm gốc**
**Nhóm Máy** trên cùng của cây, tên là "Toàn tổ chức". Mọi nhóm khác đều nằm dưới nó; nhóm này không xoá và không dời được.

**Policy**
Cấu hình bảo vệ gắn với một **nhóm Máy**, gồm lịch quét, **loại trừ quét**, **chặn ứng dụng** và **phiên bản Agent đích**. Nhóm con kế thừa lịch quét và phiên bản Agent đích nếu không **ghi đè**; hai danh sách còn lại thì cộng dồn từ nhóm cha xuống.

**Ghi đè**
Giá trị mà một **nhóm Máy** tự đặt thay cho giá trị kế thừa từ nhóm cha. Chỉ áp dụng cho giá trị đơn như lịch quét; với danh sách, nhóm con chỉ thêm được mục.

**Khoá trường**
Việc một **nhóm Máy** giữ cố định một phần **policy**, để các nhóm bên dưới không **ghi đè** hay thêm mục được. Nhóm chưa **ghi đè** cũng khoá được; khi đó phần được giữ là giá trị nó đang kế thừa. Giá trị riêng và khoá riêng mà nhóm bên dưới đã đặt sẽ bị xoá, và không tự trở lại khi mở khoá.

**Loại trừ quét**
Tệp hoặc thư mục mà **Agent** được bỏ qua khi quét và cả lúc tệp được mở, khai trong **policy** bằng đường dẫn hoặc nội dung tệp. Danh sách của nhóm con cộng thêm vào danh sách của nhóm cha. Khác với **loại trừ**, vốn áp dụng cho **IoC** ở phía server.

**Chặn ứng dụng**
Phần **policy** nêu những chương trình **Agent** không cho chạy trên **Máy**. Các chương trình Windows cần để khởi động và chính **Agent** thì không bao giờ bị chặn.

**Phiên bản Agent đích**
Phần **policy** nêu phiên bản EDR Agent mà các **Máy** trong **nhóm Máy** cần chạy. Không đặt thì **Agent** giữ nguyên phiên bản đang có. Khác với **policy đích**, là toàn bộ cấu hình server tính ra cho một **Agent**.

**Khoá nâng cấp**
Trạng thái ngay sau khi khôi phục database của Agent Management: không **Agent** nào được nâng hay hạ phiên bản cho tới khi Administrator xem lại các **phiên bản Agent đích** và mở khoá. Khác với **khoá trường**, là việc giữ cố định một phần **policy**.

**Policy đích**
**Policy** mà server tính ra cho một **Agent** từ **nhóm Máy** của nó và các nhóm phía trên, sau khi áp kế thừa, **ghi đè** và **khoá trường**. Mỗi bản được nhận ra bằng chuỗi băm của chính nội dung, không bằng số đếm: cùng nội dung là cùng một bản.

**Policy đã áp dụng**
**Policy** mà **Agent** báo đang dùng. So sánh với **policy đích** cho biết **Agent** đã đồng bộ, còn lệch hay gặp lỗi áp dụng.

**Lệnh**
Yêu cầu làm một việc một lần mà người dùng gửi xuống một **Agent**: **quét Máy**, hoặc khôi phục **tệp cách ly**. Lệnh có thời hạn; quá hạn mà chưa gửi đi được thì không chạy nữa. **Agent** đã nhận mà quá hạn trước khi kịp bắt đầu thì cũng không chạy, và lệnh ghi là **Bị gián đoạn**. Nhận lại cùng một lệnh không làm việc đó chạy lần hai.

**Đợt lệnh**
Các **lệnh** được tạo trong cùng một yêu cầu, mỗi **Máy** một lệnh. Mỗi lệnh chạy và kết thúc riêng.

**Quét Máy**
Việc **Agent** kiểm các tệp trên **Máy** để tìm mã độc, theo **lệnh** hoặc theo lịch trong **policy**. Có quét nhanh (các chỗ mã độc hay nằm) và quét toàn bộ. Khác với việc **luật phát hiện** đọc **sự kiện** đã lưu ở server, và khác với **quét bù**.

**Kỳ quét**
Một lần tới giờ hẹn của lịch quét trong **policy**, tính theo ngày ở giờ địa phương của **Máy**. Lịch thứ Hai tới thứ Sáu có năm kỳ mỗi tuần.

**Lịch bị lỡ**
**Kỳ quét** không chạy được vì **Máy** đang tắt. **Agent** quét một lần khi **Máy** bật lại, dù đã lỡ bao nhiêu kỳ. Kỳ đã qua trước lúc **Agent** nhận lịch thì không tính là lỡ và không được quét. Lần quét theo lịch bị ngắt vì **Máy** hoặc **Agent** tắt cũng được làm lại, đúng một lần; bị ngắt lần nữa thì bỏ kỳ đó. Không gọi là **quét bù**.

**Bị gián đoạn**
Kết quả của một **lệnh** đang chạy dở thì **Máy** hoặc **Agent** dừng, hoặc đã nhận mà quá hạn trước khi kịp chạy. Lệnh không tự chạy lại.

**Không rõ kết quả**
Tình trạng của một **lệnh** đã gửi xuống mà server thôi chờ kết quả, vì **Agent** im lặng quá lâu, không báo được nữa, hoặc database được khôi phục. Khác với hết hạn, là khi lệnh chưa hề được gửi. Kết quả tới muộn vẫn được ghi nhận.

**Tệp cách ly**
Tệp mà **Agent** đã chuyển khỏi chỗ cũ vào khu riêng trên **Máy** để không chạy được. Tệp nằm trên **Máy**, EDR Server chỉ biết thông tin về nó.

**Bản kê cách ly**
Danh sách đầy đủ các **tệp cách ly** đang có trên **Máy**, do **Agent** gửi định kỳ để EDR Server sửa lại những chỗ đã bỏ sót. Bản kê dài thì chia thành nhiều phần, mỗi phần kể đủ một khoảng.

**Ngoại lệ tệp**
Quyết định rằng một nội dung tệp cụ thể được phép tồn tại trên một **Máy**, sinh ra khi khôi phục **tệp cách ly**. Hẹp hơn **loại trừ quét**, vốn áp dụng cho cả **nhóm Máy**. Giữ nguyên khi **Máy** chuyển nhóm, mất khi cài lại **Agent**. Không cho phép chạy một tệp đang bị **chặn ứng dụng**.

**Huỷ đăng ký**
Quyết định của Administrator chấm dứt việc quản lý một **Agent**. Có hiệu lực ngay ở EDR Server, kể cả khi **Agent** đang offline. Phần mềm **Agent** vẫn còn trên **Máy** cho tới khi được gỡ. Dùng khi ngừng quản lý **Máy**; nghi lộ khoá riêng thì dùng **thu hồi chứng chỉ khẩn cấp**.

**Gói cập nhật**
Tệp do bên phát hành ký, được Administrator nhập vào EDR Server để cập nhật phần mềm **Agent**, **bộ nhận diện mã độc** trên **Máy** hoặc **luật phát hiện** ở server. Gói không kiểm được chữ ký số thì bị từ chối.

**Bộ nhận diện mã độc**
Dữ liệu mà bộ máy quét trên **Máy** dùng để nhận ra mã độc, gọi tắt là bộ nhận diện. Trước đây tài liệu gọi là "chữ ký"; nay chữ ký số chỉ còn nghĩa là bằng chứng một **gói cập nhật** do đúng bên phát hành tạo ra.

**Khoá ký gói**
Cặp khoá của bên phát hành, mỗi loại **gói cập nhật** một cặp riêng. Phần bí mật không bao giờ nằm trên EDR Server; EDR Server và **Agent** chỉ có phần công khai để kiểm chữ ký số.

**Nhóm thử**
**Nhóm Máy**, gồm cả nhóm con, nhận bản **bộ nhận diện mã độc** mới trước mọi **Máy** khác, để lỗi lộ ra ở ít **Máy** nhất. Không được là nhóm gốc, vì nhóm gốc là mọi **Máy**.

**Tình trạng lớp bảo vệ**
**Agent** báo phần bảo vệ trên **Máy** đang bật, bị tắt hay gặp lỗi. **Agent** không báo, hoặc đang nối mà đã ngừng báo, thì là chưa biết, không được coi là đang bật. **Máy** vừa tắt nguồn thì giữ trạng thái trước đó.

**Máy không đạt**
**Máy** vi phạm ít nhất một tiêu chí bảo vệ của tổ chức về lớp bảo vệ, kết nối, **policy**, **bộ nhận diện mã độc**, phiên bản **Agent** hoặc lần quét gần nhất. Tiêu chí nào **Agent** không báo thì **Máy** là chưa biết, không phải không đạt. Ba tiêu chí về **policy**, **bộ nhận diện mã độc** và phiên bản **Agent** chỉ vi phạm khi **món nợ** quá hạn.

**Mốc đánh giá Máy**
Năm con số Administrator đặt cho cả tổ chức: không thấy **Agent** bao lâu, đi sau bao lâu, chưa quét bao lâu thì **Máy** thành **không đạt**. Đổi là có hiệu lực ngay; số liệu của ngày đã ghi giữ nguyên.

**Món nợ**
Thứ **Máy** phải cập nhật mà chưa xong: một mục **policy**, **bộ nhận diện mã độc** hoặc phiên bản **Agent**. Hạn đếm từ lúc **Máy** bắt đầu đi sau, có bản mới hơn cũng không đếm lại, và chỉ tính tới lần cuối server thấy **Máy**. Server đang chặn cập nhật thì hạn đứng lại, hết chặn thì đếm tiếp.

**Tạm dừng phát hành**
Ngừng đưa một bản **bộ nhận diện mã độc** tới những **Máy** chưa nhận. **Máy** đã nhận vẫn dùng bản đó. Khác với quay lại bản trước, là đưa mọi **Máy** về bản trước đó.

**Bị giữ lại**
Tình trạng của một bản **bộ nhận diện mã độc** đang ở **nhóm thử** mà có dấu hiệu bất thường: nó không tự ra mọi **Máy** cho tới khi Administrator xem rồi cho đi tiếp hoặc bỏ. EDR Server tự giữ; **tạm dừng phát hành** thì do người bấm.

**Lệnh rút**
Quyết định gửi tới mọi **Agent** khi Administrator bỏ một bản đang thử hay quay lại bản trước: mọi bản **bộ nhận diện mã độc** cao hơn một phiên bản, được giao trước lúc đó, thì thôi dùng. Không có lệnh rút thì **Agent** không lùi theo server, kể cả khi database vừa được khôi phục. Không phải một **lệnh** gửi tới từng **Máy**.

**Bản bị rút**
Bản **bộ nhận diện mã độc** mà một **lệnh rút** bảo **Agent** thôi dùng. **Agent** rời bản đó khi có bản khác dùng được, không tự quay về nó, và chỉ nạp lại khi Administrator phát hành lại.

**Số liệu theo ngày**
Số **Máy** của mỗi **nhóm Máy** theo từng tình trạng, EDR Server ghi lại mỗi ngày một lần để xem được xu hướng. Mỗi nhóm ghi số riêng của nó, không gồm nhóm con, kèm đường đi từ nhóm gốc xuống nhóm đó trong chính ngày ấy. Số gồm nhóm con cộng lại theo đường đi đã ghi, nên dời nhóm về sau không đổi số cũ. Phần của ngày đã qua mà chưa ghi thì không dựng lại được.

**Báo cáo**
Bản tổng hợp số liệu theo một mẫu, một **nhóm Máy** và một khoảng thời gian, do người dùng bấm tạo. Số liệu trong báo cáo giữ nguyên như lúc tạo.
