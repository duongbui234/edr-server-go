# 06.20 · Update Service: gói cập nhật

| Thuộc tính | Giá trị |
| --- | --- |
| Trạng thái | Đã duyệt (tự duyệt, 30/12/2026). Mã đang viết theo mục 17 |
| HLD cha | [04.3](../03-kien-truc-backend.md) v1.42, mục 8.1, 9.5 bước 1–3 và 7, 9.6 bước 1–2 và 5, 11.6, 12.2 |
| Căn cứ | [Spec Phase 6](../../.scratch/phase-6-cap-nhat-bao-cao/spec.md), [ADR 0018](../adr/0018-khoa-ky-goi-nam-ngoai-server.md), [ADR 0021](../adr/0021-dinh-dang-goi-va-thuat-toan-ky.md), [kế hoạch, quyết định Q1–Q35 của Phase 6](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-6) |

**Thay đổi 30/12/2026** (người dùng, 30/12/2026): chia lại ticket. (1) Phần Agent tải gói tách khỏi ticket 04 thành ticket 37; ticket 06 và 07 cần thêm ticket 37. (2) Ba tiêu chí của ticket 22 chuyển sang ticket 23 và 24, ca kiểm thử chia theo. Sửa theo: mục 17, các ticket. Chưa sửa theo: không.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 02): làm rõ những chỗ mà mã phải chọn. Không điểm nào đổi định dạng gói hay điều người dùng đã chốt. (1) Độ dài chữ ký số là big-endian; `package.manifest` đứng riêng thì không được thừa byte. (2) Hai luật phụ thuộc đồng hồ và phiên bản server tách khỏi các luật còn lại, vì nhận lại gói từ kho không xét chúng (mục 7.4). (3) `package.manifest` bị cấm làm tên tệp ở mọi cách viết hoa thường, và liệt kê đủ tên Windows giữ riêng. (4) `keygen` ghi loại gói vào `private.pem` để `build` và `sign` từ chối khoá của loại khác. (5) `build` không ghi đè gói đã có; `sign` kiểm nội dung nhưng không kiểm chữ ký số cũ, nên phải chạy `verify` trước; `verify` không xét phiên bản server tối thiểu. (6) Mã từ chối do bản thân gói quyết định nằm ở `packagecontract`. Sửa theo: mục 3, 4.1, 4.2, 4.5, 19, ADR 0001, AGENTS.md. Chưa sửa theo: `internal/updateservice` của ticket 03 còn hằng phiên bản server riêng, đổi sang `packagecontract.ServerVersion` khi gộp hai nhánh.

**Thay đổi 30/12/2026** Theo [06.16 mục 16 tới 31](16-detection-engine-va-luat.md#16-gói-luật-phase-6-mục-tiêu-và-ranh-giới) (tự duyệt, 30/12/2026; ticket 21). Hành vi của Update Service không đổi. (1) Bước 4 của thứ tự xét tình trạng gồm cả bản đã bị một bản khác thay. (2) Bộ xử lý hai RPC đã có thiết kế. Sửa theo: mục 8.3. Chưa sửa theo: không.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 03): container Update Service đã chạy trong lab, kho còn trống. (1) Khối Protobuf ở mục 9.2 tách làm hai: phần đã có trong mã, và phần của ticket 04, 07 chưa viết. Trường `rejected_files` ghi đường dẫn trong thư mục khoá, vì tên tệp không đủ để biết khoá nằm ở loại nào. Sửa theo: mục 9.2. (2) Bảng `package_upload` và `package_sync` vào migration của ticket 04 và 07; migration `00001` chỉ có bảng `package` và khối kiểm toán. Sửa theo: mục 11.1. (3) Hai biến địa chỉ của bên nhận và cặp chứng chỉ `client/` thêm cùng ticket có lời gọi đầu tiên (07, 22), vì khai biến bắt buộc mà không dùng thì chỉ làm khó người cài. Sửa theo: mục 3, 14. (4) Khi kho trống, câu trên trang không nhắc nút Nhập gói, vì nút đó tới ở ticket 04. Thanh điều hướng của Administrator bỏ icon để 13 mục vừa một dòng từ 1280px. Sửa theo: mục 12. (5) `lab-env.sh` không sinh lại khoá khi thư mục khoá đã có. Sửa theo: mục 14. (6) Dòng ở trên về hằng phiên bản server đã xong: Update Service trả `packagecontract.ServerVersion`. Sửa theo: 04.3 v1.44, 06.23, ADR 0001, mục 16. Chưa sửa theo: không.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 04): nhập gói theo phần, đưa vào kho và phần nhập của trang đã có mã. (1) Bốn RPC nhập gói chuyển sang khối Protobuf đang có trong mã; `PackageUpload` thêm `released_at` và `file_count`, bảng `package_upload` thêm hai cột cùng tên, vì trang phải hiện giờ phát hành và số tệp khi còn đang gửi. Sửa theo: mục 9.2, 11.1. (2) Gói bị từ chối trước khi vào kho không có `package_id`, nên bản ghi kiểm toán của nó mang ID của lượt tải lên. Sửa theo: mục 10. (3) Câu trên trang khi kho trống chỉ tới nút Nhập gói với Administrator; hai vai trò kia giữ câu cũ. Trang tự đọc lại khi có lượt mà tab này không gửi. Sửa theo: mục 2, 12. (4) Số đo bộ nhớ khi nhập gói 1 GiB, và cách chạy service `package-tool`. Sửa theo: mục 14. (5) Phần của mục 6 và 7 chưa có trong mã được liệt kê ở mục 17, để ticket 05 và 06 làm tiếp. Sửa theo: mục 17, 04.3 v1.46, 06.23, OpenAPI nháp. Chưa sửa theo: mũi tên từ kho gói tới Agent Gateway trong sơ đồ của 04.3 mục 1, làm khi Agent tải được gói từ kho (ticket 37).

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 05): soát kho và nhận lại gói đã có mã; giết dịch vụ ở từng bước, đĩa đầy và khôi phục database đã có bài thử. Không tuyến, thông điệp hay bảng nào đổi. (1) Bản thừa chỉ vào `.trash` khi đủ tệp; `.locked/<package_id>` còn thiếu tệp thì để yên, vì có thể đang được chép vào. Thư mục thừa khác nội dung vào `.locked` chứ không vào `.trash`. Sửa theo: mục 7.1, 7.4. (2) Thư mục do user khác sở hữu, ví dụ chép vào bằng root, không dời sang chỗ khác được, nên được giấu tại chỗ dưới tên `.<tên ngẫu nhiên>`. Sửa theo: mục 6.2, 7.4, 14. (3) Trong `.staging` và `.trash`, thứ không mang tên UUID không phải do dịch vụ đặt nên không bị xoá. Sửa theo: mục 7.4. (4) Trước khi mở cổng gRPC, dịch vụ chừa chỗ đích của lượt đang kiểm; việc xét khoá của lượt `receiving` chuyển sang ticket 06, vòng báo sang ticket 07 và 22. Sửa theo: mục 7.4, 17. (5) Chỗ đích đang có một gói hợp lệ mà database không biết thì gói đó được nhận lại trước, nên nhập nội dung khác cho cùng phiên bản bị từ chối. Sửa theo: mục 6.2. (6) Bốn việc ticket 04 để lại đã xong. Dòng này giải quyết điểm (5) của dòng trên cho phần của ticket 05. Sửa theo: mục 16, 17, 19, 04.3 v1.48. Chưa sửa theo: ca 27 chưa chạy trên lab.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 37): Agent Gateway đọc kho, Agent giả lập tải và kiểm gói đã nhập. (1) `If-Range` mang `released_at` đã ký, không phải `Last-Modified` mà Agent tự lưu. Sửa theo: mục 4.3, 06.1. (2) Ghi rõ những gì nhận 404 trên cổng Agent, và Gateway không đi theo liên kết mềm trong kho. Sửa theo: mục 3, 9.6. (3) Đường dẫn của gói trong kho lấy từ `packagecontract.StoreDir`. Hàm nhận phiên bản dạng chữ vì Update Service lưu phiên bản dạng chữ; `store.PackageDir` gọi lại hàm này. Sửa theo: mục 3. (4) Các loại lỗi của hàm tải gói, để ticket 10 dùng lại. Sửa theo: mục 4.3. (5) Biến của `agent-sim fetch-package`. Sửa theo: mục 14. (6) `lab-smoke` tự đóng, ký và nhập một gói 100 MB, gói lab giả bị xoá; cách smoke nhập gói được ở lần chạy sau, và cách nó giết Gateway giữa lúc tải. Sửa theo: mục 3, 14, `scripts/lab-smoke.sh`. (7) Mũi tên từ kho gói tới Agent Gateway trong sơ đồ của 04.3 mục 1 đã vẽ liền, là phần dòng của ticket 04 để lại. Sửa theo: 04.3 v1.47. Chưa sửa theo: bước xoá gói ở cuối `lab-smoke`, làm khi có thao tác xoá gói (ticket 07).

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 06): gỡ khoá đã có mã. Không tuyến, thông điệp hay bảng nào đổi; `package_admin.proto` chỉ sửa một chú thích. (1) Nhập lại một gói đang dùng được thì server luôn kiểm lại tệp trong kho rồi thêm chữ ký số tại chỗ, kể cả khi phần đầu tiên đã là cả tệp. Trước đây gói không quá 4 MiB được thay luôn: thư mục rời chỗ Agent tải trong vài mili giây, và bài thử đổi khoá êm có Agent nhận 404. Sửa theo: mục 6.3, 9.2. (2) Khi khoá một gói có nhiều bản, bản thừa vào `.locked` chứ không vào `.trash`; không dời được thư mục thì trạng thái giữ nguyên; gói mở khoá mà còn thiếu tệp thì thư mục ở lại `.locked/<package_id>`. Sửa theo: mục 7.1. (3) Lượt `verifying` của khoá đã gỡ được kết thúc trước khi mở cổng gRPC, vì gói của nó có thể đã ở chỗ Agent tải. Lượt chưa ghi xong phần đầu tiên thì chưa biết ký bằng khoá gì. Sửa theo: mục 7.3, 7.4. (4) Kiểm toán `package.lock`, `package.unlock` và câu ở chi tiết của gói bị khoá có mã, đúng như mục 10 và 12. (5) Hai việc ticket 05 để lại cho ticket 06 đã xong; chỗ ticket 22 đọc danh sách khoá đang tin. Sửa theo: mục 17, 19, 04.3 v1.49. Chưa sửa theo: ca 16a và việc gửi danh sách khoá đang tin sang Detection engine, làm ở ticket 22 và 23; phần "đích đang đặt" của ca 16, thử khi đặt được đích (ticket 07, 09).

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 07): danh mục ở Agent Management và xoá gói Agent, bộ nhận diện đã có mã. (1) RPC `RemovePackage` vào khối Protobuf đang có trong mã; `GET /packages` trả thêm gói đang được dùng vào việc gì, lý do lần xoá gần nhất không được, và giờ báo được gần nhất cho Agent Management. Sửa theo: mục 9.2, 9.5, 06.23, OpenAPI nháp. (2) Các lời gọi `RetirePackage` của một lượt chạy cùng lúc và chung một hạn 5 giây. Gọi lần lượt thì mười gói kẹt làm danh sách tới chậm 50 giây. Bấm Xoá lại một gói đang xoá thì server hỏi lại ngay và vẫn ghi người bấm đầu tiên. Sửa theo: mục 7.2, 8.4. (3) Bước xoá tìm thư mục ở cả chỗ Agent tải lẫn `.locked/<package_id>`, và ghi rõ thư mục nào được để lại. Sửa theo: mục 7.2. (4) Bộ nhận diện mà hệ thống tự xoá không được thì mốc một giờ tính lại từ đầu, để không thử lại và ghi kiểm toán mỗi phút. Sửa theo: mục 7.2. (5) Mốc "quá 5 phút" đo bằng đồng hồ của tiến trình; chưa báo được lần nào thì trang ghi "lần nào" thay cho giờ. Sửa theo: mục 8.4, 12. (6) Trang có cột "Đang dùng" và cột "Thao tác"; gói luật chưa có nút Xoá cho tới ticket 23. Sửa theo: mục 2, 12, 15. (7) Update Service đã có cặp chứng chỉ gọi, và `lab-smoke` xoá gói nó nhập. Phần này giải quyết điều dòng của ticket 37 để lại. Sửa theo: mục 3, 14, `scripts/lab-smoke.sh`. (8) Việc ticket 05 và 06 để lại cho ticket 07 đã xong; ghi việc để lại cho ticket 09, 22 và 23. Sửa theo: mục 16, 17, 19, 04.3 v1.50. Chưa sửa theo: phần "đích đang đặt" của ca 16 và 24c, thử khi nhóm đặt được đích (ticket 09); xoá gói luật (ticket 23); bước xoá của `lab-smoke` và của `lab-console` chưa chạy trên lab.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 22): vòng báo và giao gói luật cho Detection engine đã có mã. Không RPC hay bảng nào đổi so với thiết kế. (1) `GET /packages` trả thêm tình trạng của gói luật ở Detection engine, danh sách luật sai, và giờ báo được gần nhất cho bên đó. Sửa theo: mục 9.5, 06.23, OpenAPI nháp. (2) Lời gọi `SyncRulePackages` chờ kết nối nối lại trong hạn, như `RetirePackage`, để Detection engine vừa khởi động lại không làm người nhập chờ thêm một phút. Bỏ câu về `UNIMPLEMENTED`. Sửa theo: mục 8.3, 8.4. (3) Trang có dòng cảnh báo riêng cho Detection engine và tự đọc lại khi có gói luật đang chờ giao. Sửa theo: mục 12. (4) `EDR_UPDATE_SERVICE_DETECTION_ENGINE_ADDR` nay bắt buộc; số đo tuổi của lần báo có thêm nhãn `detection_engine`. Sửa theo: mục 14. (5) Hai việc ticket 06 và 07 để lại cho ticket 22 đã xong, gồm việc gửi danh sách khoá đang tin mà dòng của ticket 06 còn nợ; ghi việc để lại cho ticket 23 và 35. Sửa theo: mục 16, 17, 19, 04.3 v1.51, 06.16. Chưa sửa theo: việc tự xoá gói luật ở mục 7.2, 8.3 và 8.4, làm ở ticket 23.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, chạy lab cho ticket 37, 06 và 07): thiết kế và mã không đổi. (1) `lab-smoke` hai lần liền và `lab-console` đều đạt; ca 26, 27, 28 và 29 đã chạy trên container thật, cùng ca gỡ khoá của ca 16, ca khôi phục database của Update Service bằng `lab-restore.sh`, và volume kho do Gateway gắn trước. Dòng này giải quyết phần "chưa chạy trên lab" mà các dòng của ticket 05 và ticket 07 để lại. (2) Muốn thử gỡ khoá trên lab thì `agent-sim` phải có bản khoá công khai riêng. Sửa theo: mục 14, 17, 19. Chưa sửa theo: không.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 23): gói luật tự rời kho, và xoá được gói luật còn chờ Detection engine. Không RPC, bảng hay tuyến nào đổi. (1) Vòng báo làm theo câu trả lời `REMOVED` và làm nốt gói luật đang `removing`; hệ thống tự xoá cả gói `REJECTED` đã có bản mới hơn với khoá còn tin. Dòng này giải quyết phần "Chưa sửa theo" của dòng ticket 22 ở trên. Sửa theo: mục 7.2, 17, 19, 04.3 v1.53. (2) `DELETE` trên gói luật mà Detection engine đang giữ vẫn từ chối ngay; gói còn "Đang chờ Detection engine" thì nhận, và chỉ xoá thật khi lượt báo sau lúc bấm được trả `NEEDED` hoặc `REMOVED`. Câu chữ của `PACKAGE_REMOVE_UNSUPPORTED` trỏ sang trang Luật. Sửa theo: mục 7.2, OpenAPI nháp. (3) Ca 12c vẫn đặt dòng `removing` bằng tay, vì người dùng không xoá được gói luật đang dùng. Sửa theo: mục 16. Chưa sửa theo: không.

## 1. Mục tiêu và ranh giới

Xong phần này, người dùng làm được:

- Bên phát hành đóng gói và ký bằng một lệnh, giữ khoá bí mật ở máy của mình.
- Administrator nhập gói bằng tệp ở trang **Gói cập nhật**, thấy tiến độ, tải tiếp khi đứt, và biết vì sao một gói bị từ chối.
- Cả ba vai trò xem được kho đang có những gói nào.
- Agent tải được gói và tự kiểm, dù server có bị chiếm.
- Người vận hành gỡ khoá bị lộ thì gói ký bằng khoá đó ngừng được phát.

**Phần dễ sai nhất** là để một gói chưa kiểm xong lọt vào chỗ Agent tải được (mục 6), và để kho tệp, database của Update Service và danh mục ở Agent Management lệch nhau sau khi dừng giữa chừng hay khôi phục (mục 7, 8).

**Ngoài phần này:**

- Máy nào nhận bản nào, giới hạn lượt tải, tiến độ, tự ngừng: 06.21.
- Phát hành bộ nhận diện, nhóm thử, tạm dừng, quay lại bản trước, nhắc 7 ngày: viết nối vào LLD này.
- Định dạng luật trong gói, xem trước, áp dụng, gỡ: viết nối vào [06.16](16-detection-engine-va-luat.md).
- Tải gói tự động, nhiều hệ điều hành trong một gói, nhiều máy chủ dùng chung kho.

### 1.1 Quyết định đã chốt

**Đã chốt** (người dùng, 29/12/2026).

| Q | Nội dung dùng ở đây | Mục |
| --- | --- | --- |
| 2 | Gói chỉ vào bằng tệp | 6 |
| 3 | Khoá bí mật ngoài server; mỗi loại một cặp; server đọc khoá công khai từ tệp, nhận nhiều khoá; Agent tự kiểm lại; lab có công cụ dòng lệnh | 4, 5 |
| 4 | Bộ nhận diện là danh sách tệp kèm mã băm, Agent chỉ tải tệp đã đổi | 4.3 |
| 13 | Chỉ Administrator nhập và xoá; cả ba vai trò xem | 10 |
| 17 | Gói Agent tối đa 10 phiên bản, không xoá được bản đang là đích | 7, 8 |
| 23 | Gói luật có tên, nhập lại cùng tên phải mới hơn | 6.3 |
| 31 | Nhập chỉ là kiểm rồi cất vào kho | 6 |
| 33 | Gói Agent 500 MB, bộ nhận diện 1 GB, gói luật 20 MB | 4.2 |

### 1.2 Các điểm duyệt cùng LLD

**Đã chốt** (tự duyệt, 30/12/2026): cả mười hai điểm theo đề xuất, sau năm vòng review độc lập. Không điểm nào làm khác điều người dùng đã chốt.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ1 | Ký bằng ECDSA P-256 với SHA-256 ([ADR 0021](../adr/0021-dinh-dang-goi-va-thuat-toan-ky.md)). Một gói mang tối đa 4 chữ ký số, chỉ cần một chữ ký số đúng | Đổi khoá thì Agent còn giữ khoá cũ không cập nhật được nữa |
| Đ2 | Định dạng gói riêng: phần đầu có chữ ký số, rồi nội dung các tệp nối liền nhau. Không nén (mục 4.1) | Với zip hay tar, server phải đọc cấu trúc của tệp lạ trước khi biết ai ký |
| Đ3 | Trình duyệt gửi gói theo từng phần 4 MB. Đứt thì gửi tiếp trong 2 giờ. Cả hệ thống mỗi lúc một lượt tải lên (mục 6.1) | API Gateway chỉ chờ đọc một yêu cầu trong 30 giây; nới riêng cho tệp 1 GB thì đứt một lần là làm lại từ đầu |
| Đ4 | Số phiên bản gắn mãi với một nội dung. Đã xoá rồi nhập lại cùng số phiên bản mà nội dung khác thì từ chối (mục 6.3) | Hai Máy cùng báo "1.1.0" nhưng chạy hai bản khác nhau, không ai nhận ra |
| Đ5 | Update Service ghi vào một volume, Agent Gateway đọc volume đó (mục 3) | Gateway phải lấy từng byte qua Update Service; Update Service dừng thì không Máy nào tải được |
| Đ6 | Update Service báo danh sách gói cho Agent Management mỗi phút. Agent Management quyết có được xoá hay không (mục 8) | Hai bên gọi qua lại; đặt đích và xoá cùng lúc có thể đều thành công |
| Đ7 | Gỡ khoá công khai thì gói **đã ở trong kho** mà chỉ ký bằng khoá đó bị khoá lại, Agent không tải được nữa. Gói luật đang chờ xem trước cũng không áp dụng được nữa; luật đã áp dụng thì vẫn chạy (mục 7.3) | Khoá lộ, gỡ khoá rồi mà gói giả nhập trước đó vẫn được phát |
| Đ8 | Gói luật chuyển sang Detection engine ngay sau khi nhập. Bản cũ tự rời kho khi một bản mới hơn được áp dụng. Tối đa 20 tên, mỗi tên 5 phiên bản (mục 7.2, 8.3) | Kho giữ mãi các bản luật cũ mà không ai dùng, hoặc xoá mất bản đang dùng khi bản mới bị từ chối |
| Đ9 | Kho giữ tối đa 5 bản bộ nhận diện, gồm cả bản chưa phát hành. Bản đã bị thay thế tự xoá sau 1 giờ (mục 7.2) | Mỗi bản tới 1 GB, vài tháng là đầy đĩa |
| Đ10 | EDR Server có số phiên bản, bắt đầu từ `0.6.0` (mục 4.4) | Không kiểm được "phiên bản server tối thiểu", vì hiện server không có số nào |
| Đ11 | Nhập gói khi đĩa còn trống dưới 5 GB sau khi trừ cỡ gói thì từ chối (mục 6.1) | Đĩa đầy kéo PostgreSQL và Redpanda cùng máy dừng theo |
| Đ12 | Giữ tên quyền `packages.read` và `packages.write`; `packages.write` cần phạm vi toàn bộ nhóm (mục 10) | Administrator chỉ có phạm vi một nhóm vẫn đổi được kho dùng chung cho mọi nhóm |

## 2. Ví dụ xuyên suốt

Ngày 12/01, giờ Việt Nam.

1. Máy của bên phát hành chạy `edr-package build` rồi ký bằng khoá `3f9a1c…`, ra tệp `edr-agent-1.1.0.edrpkg` cỡ 96 MB gồm 3 tệp.
2. 09:00:00 `quantri` mở **Gói cập nhật**, chọn tệp. Phần 4 MB đầu tới nơi, server kiểm chữ ký số ngay và trang hiện "Gói Agent 1.1.0, phát hành 11/01/2027, 3 tệp, 96 MB". 09:00:09 đủ 24 phần. 09:00:10 mã băm khớp, gói vào kho.
3. 09:00:10 Update Service báo Agent Management. Từ lúc này `quantri` chọn được 1.1.0 làm phiên bản Agent đích (06.21).
4. 09:05 `quantri` chọn nhầm tệp 1.2.0 do đội khác ký. Sau phần đầu tiên, trang báo "Không khoá nào server tin đã ký gói này". 92 MB còn lại không phải gửi.
5. 09:10 `quantri` nhập bộ nhận diện `2026.112.1` cỡ 300 MB. Tới 120 MB thì mất mạng. 09:40 có mạng, chọn lại đúng tệp đó, trang gửi tiếp từ 120 MB.
6. 09:45 `quantri` nhập gói luật `windows-co-ban` 3.0.0. Detection engine đang dừng nên trang ghi "Đang chờ Detection engine". 09:50 nó chạy lại; chậm nhất một phút sau, gói chuyển sang "Chờ xem trước".
7. 10:00 `quantri` xoá gói Agent 1.0.0. Nhóm "Kho" vẫn nhắm bản này nên hộp xác nhận báo "Không xoá được: gói đang được dùng." Cột "Đang dùng" của gói ghi "Phiên bản đích".
8. 14:00 khoá cũ `77b0e2…` của bộ nhận diện bị lộ. Người vận hành xoá tệp khoá đó và khởi động lại Update Service. Bản `2026.105.1` chỉ ký bằng khoá này nên thành "Khoá đã gỡ"; Agent tải nó nhận 404.

## 3. Thành phần và ranh giới mã

Container mới `update-service`, một binary `edr-update-service`, database `edr_update_service`, role `update_service_migration` và `update_service_runtime`, danh tính mTLS và tài khoản SCRAM cùng tên `update-service`. Tài khoản bus chỉ được ghi topic `audit`.

| Gói | Việc |
| --- | --- |
| `cmd/edr-update-service` | Lệnh `migrate` và chạy dịch vụ |
| `internal/updateservice` | gRPC, kho PostgreSQL, nhận gói, vòng báo danh sách |
| `internal/updateservice/store` | Mọi thao tác trên thư mục kho: ghi phần, kiểm, đổi chỗ, xoá. Mở kho bằng `os.Root` nên không đường dẫn nào ra khỏi thư mục đó. Không chỗ nào khác được mở tệp của kho |
| `internal/contract/packagecontract` | Thêm định dạng gói: đọc phần đầu, kiểm chữ ký số, luật của manifest, dựng gói, và các mã từ chối mà chỉ cần nhìn gói là biết (từ `PACKAGE_FORMAT` tới `PACKAGE_SERVER_TOO_OLD`, và `PACKAGE_HASH_MISMATCH`, ở mục 9.5). Server, Agent giả lập và công cụ ký cùng dùng một mã |
| `internal/contract/updateservicecontract` | Đường dẫn REST, tên quyền, tên loại gói và tình trạng trong JSON, các mã lỗi còn lại |
| `cmd/edr-package`, `internal/packagetool` | Công cụ của bên phát hành: sinh khoá, đóng gói, ký, xem, kiểm. Không phải container, không chạy trên server |

`.golangci.yml` thêm hai luật `depguard`: `update-service` như các container khác; `packagetool` chỉ dùng `internal/contract/packagecontract` và `gen`.

Ai gọi ai:

| Bên gọi | Bên nhận | Để làm gì |
| --- | --- | --- |
| API Gateway | Update Service | Xem kho, nhập, xoá |
| Update Service | Agent Management | Báo danh sách gói, xin xoá (mục 8) |
| Update Service | Detection engine | Giao gói luật (mục 8.3) |

Không ai trong hai bên nhận gọi ngược lại Update Service, nên không có vòng. Update Service vừa nhận vừa gọi nên cần hai cặp chứng chỉ như Integration Service: cặp nhận ở gốc volume danh tính, cặp gọi ở `client/`. `internal-ca-init` cấp cả hai; volume đã có từ trước nhận thêm cặp gọi ở lần chạy kế tiếp.

**Kho gói** là volume `package-store`, gắn vào `/srv/edr/packages`: Update Service đọc ghi, Agent Gateway chỉ đọc. Đường dẫn của một gói trong kho lấy từ `packagecontract.StoreDir`, để bên ghi và bên đọc không lệch nhau.

```text
/srv/edr/packages/
├── agent/1.1.0/           Gateway phục vụ ở /pkg/agent/1.1.0/…
│   ├── package.manifest   phần đầu có chữ ký số của gói, chép nguyên
│   └── edr-agent.msi      từng tệp của gói
├── content/2026.112.1/    Gateway phục vụ ở /pkg/content/2026.112.1/…
├── rules/windows-co-ban/3.0.0/   không có tuyến nào phục vụ
├── .staging/<upload_id>/  gói đang nhận, chưa kiểm xong
├── .locked/<package_id>/  gói bị khoá vì khoá ký đã gỡ (mục 7.3)
└── .trash/<package_id>/   đang xoá
```

Gateway chỉ mở `agent/<phiên bản>/<tệp>` và `content/<phiên bản>/<tệp>`, và từ chối mọi tên bắt đầu bằng dấu chấm. Ba thư mục có dấu chấm vì vậy không bao giờ ra tới Agent. Gateway cũng không đi theo liên kết mềm: `os.Root` chỉ chặn liên kết trỏ ra ngoài kho, còn một liên kết trỏ sang `.locked` thì vẫn mở được. Kho vì vậy không được dùng liên kết mềm ở đường dẫn phục vụ. Chúng nằm cùng volume để đổi chỗ bằng một lần `rename`: hoặc xong hẳn, hoặc chưa làm gì.

Image của cả hai container có sẵn thư mục `/srv/edr/packages` thuộc user `nonroot`, vì Docker lấy quyền của volume mới từ image gắn đầu tiên.

## 4. Định dạng gói

### 4.1 Tệp `.edrpkg`

| Thứ tự | Phần | Cỡ | Ghi chú |
| --- | --- | --- | --- |
| 1 | `EDRPKG1\n` | 8 byte | Nhận ra tệp và phiên bản định dạng |
| 2 | Độ dài manifest | 4 byte, big-endian | 1 tới 262.144 |
| 3 | Manifest | Theo số trên | Protobuf `PackageManifest` (mục 9.1) |
| 4 | Số chữ ký số | 1 byte | 1 tới 4 |
| 5 | Mỗi chữ ký số | 8 + 2 + n byte | Mã khoá, độ dài (big-endian, 8 tới 80), chữ ký số ASN.1 DER |
| 6 | Nội dung các tệp | Theo manifest | Nối liền theo đúng thứ tự trong manifest, không có gì ở giữa hay ở cuối |

Phần 1 tới 5 gọi là **phần đầu**, dài nhất 262.517 byte, luôn nằm gọn trong 4 MB đầu tiên. Nó được chép nguyên thành tệp `package.manifest` trong kho để Agent tải và tự kiểm. Tệp đó thừa một byte ở cuối thì cũng bị từ chối với `PACKAGE_FORMAT`.

- **Thứ được ký** là SHA-256 của chuỗi `EDR-PACKAGE-MANIFEST-V1\n` nối với đúng các byte manifest. Chuỗi đứng trước để chữ ký số này không dùng lại được cho việc khác.
- **Mã khoá** là 8 byte đầu SHA-256 của khoá công khai dạng PKIX DER. Chữ ký số có mã khoá không nằm trong danh sách tin cậy thì bỏ qua.
- **Mã nội dung** của gói là SHA-256 của manifest. Hai gói cùng mã nội dung là cùng một gói, dù ký bằng khoá khác.

**Kiểm chữ ký số trước, đọc manifest sau.** Trước khi có một chữ ký số đúng, mã chỉ đọc các số độ dài ở bảng trên. Không có đường dẫn, giải nén hay cấu trúc lồng nhau nào của tệp lạ được đọc.

Loại gói lấy từ khoá: khoá đặt ở thư mục `agent` chỉ mở được gói Agent. Manifest ghi loại khác thì từ chối. Nhờ vậy khoá của gói luật không ký được gói Agent (ADR 0018).

### 4.2 Luật của manifest

Kiểm sau khi chữ ký số đúng. Sai một điều thì từ chối với `PACKAGE_MANIFEST`, trừ khi bảng ghi mã khác.

| Trường | Luật |
| --- | --- |
| `kind` | Đúng loại của khoá đã ký; khác thì `PACKAGE_WRONG_KEY` |
| `name` | Gói luật: `[a-z0-9][a-z0-9-]{0,63}`. Hai loại kia: rỗng |
| `title` | Gói luật: 1 tới 200 ký tự, không có ký tự điều khiển. Hai loại kia: rỗng |
| `version`, `min_server_version` | Ba số cách nhau bằng dấu chấm, mỗi số 0 tới 999.999, không có số 0 thừa ở đầu |
| `released_at_unix` | Từ 01/01/2020 tới giờ server cộng 1 ngày |
| `files` | 1 tới 1.000 tệp. Gói luật đúng một tệp tên `rules.json` |
| Tên tệp | `[A-Za-z0-9][A-Za-z0-9._-]{0,127}`, không kết thúc bằng dấu chấm, không trùng nhau kể cả khi khác hoa thường, không phải `package.manifest` (mọi cách viết hoa thường), không phải tên Windows giữ riêng (`CON`, `PRN`, `AUX`, `NUL`, `COM1`–`COM9`, `LPT1`–`LPT9`, kể cả có đuôi) |
| Cỡ tệp | Từ 1 byte. Tổng cả gói: Agent 500 MiB, bộ nhận diện 1 GiB, gói luật 20 MiB; vượt thì `PACKAGE_TOO_LARGE`. Q33 ghi MB và GB; ở đây tính theo MiB và GiB nên rộng hơn một chút |

Hai luật phụ thuộc nơi đang kiểm: giờ phát hành không quá giờ hiện tại cộng 1 ngày, và phiên bản server tối thiểu (mục 4.4). Mã kiểm hai luật này bằng hai hàm riêng. Nhập gói thì gọi cả hai; soát kho và Agent thì không, vì đồng hồ lùi hay server hạ phiên bản không được làm mất một gói đang có (mục 7.4).

Trường lạ trong manifest được bỏ qua, để công cụ ký bản mới dùng được với server cũ. Điều server **phải** hiểu thì đi kèm việc nâng `min_server_version`.

### 4.3 Agent kiểm gói thế nào

Đây là phần hợp đồng cho mọi Agent, kể cả Agent giả lập.

1. Tải `package.manifest` của phiên bản được giao, luôn từ đầu, không dùng `Range`: đây là tệp duy nhất có thể đổi, khi gói được thêm chữ ký số (mục 6.3).
2. Kiểm chữ ký số bằng khoá công khai có sẵn trong Agent, cho đúng loại gói. Kiểm loại, phiên bản và mã nội dung khớp với điều server yêu cầu. Sai thì tải lại một lần; vẫn sai thì dừng, báo lỗi, giữ bản đang chạy.
3. Kiểm lại các luật ở mục 4.2 về tên tệp trước khi ghi tệp nào ra đĩa.
4. Với bộ nhận diện, so SHA-256 từng tệp với bản đang có. Tệp giống thì chép lại từ bản cũ, tệp khác thì tải.
5. Tải xong tệp nào thì kiểm SHA-256 tệp đó. Sai thì xoá, tải lại từ đầu một lần; vẫn sai thì dừng và báo lỗi.
6. Đủ và đúng mọi tệp thì mới dùng.

Tệp nội dung của một phiên bản không bao giờ đổi (Đ4), nên tải tiếp bằng `Range` và `If-Range` theo `Last-Modified` như 06.1 là đủ. Update Service đặt giờ sửa của các tệp đó bằng `released_at`, nên `Last-Modified` giữ nguyên sau khi nhập lại hay chép kho sang máy khác. Agent vì vậy gửi chính `released_at` đã ký trong `If-Range`, không phải lưu `Last-Modified` của lần trước: bị giết giữa lúc ghi thì lần sau vẫn tải tiếp được. Phần đã có trên đĩa mà sai thì bước 5 lộ ra, và lần tải lại từ đầu của bước đó sửa được.

Tệp đang tải mang tên tạm bắt đầu bằng dấu chấm, chỉ đổi sang tên thật sau khi đúng mã băm. Agent nhận nhiều nhất hơn cỡ trong manifest một byte, và không đi theo chuyển hướng.

Agent giả lập làm các bước này ở `agentsim.FetchPackage`: một lượt, không chờ. Hàm phân biệt bốn loại lỗi để bên gọi biết làm gì tiếp:

| Lỗi | Khi nào | Bên gọi |
| --- | --- | --- |
| `ErrPackageInvalid` | Bước 2, 3 hoặc 5 sai cả hai lần | Dừng, báo lỗi, giữ bản đang chạy |
| `ErrPackageNotFound` | Gateway trả 404 | Gói đã bị xoá, bị khoá hoặc chưa nhập; tự quyết |
| `PackageUnavailableError` | Mạng đứt, 503 (kèm `Retry-After`), 5xx khác | Chờ rồi gọi lại; phần đã tải còn nguyên |
| `ErrCertRevoked` | Gateway trả 403 | Dừng hẳn |

`agentsim.DownloadPackage` gọi hàm đó tới khi xong theo lịch thử lại Q34 của Phase 2, dùng cho lệnh `fetch-package`. Ở bước 4, bên gọi chép sẵn tệp không đổi vào thư mục đích trước; tệp đã đúng mã băm thì `FetchPackage` không tải.

### 4.4 Phiên bản của EDR Server

Hiện server không có số phiên bản nào. Thêm hằng `packagecontract.ServerVersion`, bắt đầu từ `0.6.0`, cùng khuôn ba số. Số giữa tăng khi xong một phase, số cuối tăng khi phát hành bản sửa. Gói có `min_server_version` lớn hơn thì bị từ chối kèm cả hai số. Hằng nằm trong mã vì image được dựng thẳng từ mã nguồn, không có bước nào truyền số phiên bản vào.

### 4.5 Công cụ `edr-package`

| Lệnh | Việc |
| --- | --- |
| `keygen --kind agent --out <thư mục>` | Sinh một cặp khoá: `private.pem` quyền `0600`, và `<mã khoá>.pem` là khoá công khai để đặt lên server. Đã có tệp thì từ chối, không ghi đè. Dòng đầu của `private.pem` ghi loại gói; OpenSSL bỏ qua dòng này |
| `build --kind … --version … --min-server … [--released-at …] [--name … --title …] --key <khoá> [--key …] --out <gói> <tệp>…` | Đóng gói và ký. Không có `--released-at` thì lấy giờ hiện tại. Đã có tệp `<gói>` thì từ chối, không ghi đè |
| `sign --key <khoá> <gói>` | Thêm một chữ ký số vào gói đã có, khi đổi khoá. Kiểm nội dung từng tệp trong lúc ghi lại; hỏng giữa chừng thì gói cũ còn nguyên |
| `inspect <gói>` | In manifest và các mã khoá, kèm dòng "chưa kiểm chữ ký số" |
| `verify --keys <thư mục khoá công khai> <gói>` | Kiểm như server: chữ ký số, luật của manifest, mã băm từng tệp. Phiên bản server tối thiểu chỉ được in ra, vì công cụ không biết server đang chạy bản nào |

`build` chạy lại đúng các luật ở mục 4.2, nên lỗi lộ ra ở máy của bên phát hành chứ không phải lúc nhập. Dùng nhầm khoá của loại khác cũng bị từ chối ngay với `PACKAGE_WRONG_KEY`, dựa vào dòng loại gói trong `private.pem`. Khoá do OpenSSL sinh không có dòng đó thì công cụ vẫn ký và nhắc người ký tự kiểm. `build` và `sign` đọc khoá dạng PKCS #8 và SEC 1; khoá có mật khẩu thì từ chối.

**Chạy `verify` trước khi `sign` một gói cũ.** `sign` không có khoá công khai nên không biết các chữ ký số đang có là thật hay giả. Ký thêm cho một gói đã bị người khác thay là tự đưa gói đó qua cửa kiểm của server.

**Bên phát hành phải giữ tệp `.edrpkg` gốc.** Giờ phát hành nằm trong manifest, nên đóng lại cùng các tệp vào lúc khác thì ra mã nội dung khác, và server từ chối vì trùng số phiên bản. Mất tệp gốc thì đóng lại đúng thứ tự tệp với `--released-at` cũ; `edr-package inspect` và trang Gói cập nhật đều hiện giờ này.

## 5. Khoá công khai trên server

`EDR_UPDATE_SERVICE_TRUSTED_KEYS_DIR` có ba thư mục con `agent`, `content`, `rules`. Mỗi thư mục chứa tối đa 10 tệp `*.pem`, mỗi tệp đúng một khoá công khai P-256.

| Tình huống lúc khởi động | Dịch vụ làm gì |
| --- | --- |
| Không có thư mục gốc, hoặc không đọc được nó | Không khởi động, lỗi nêu đường dẫn |
| Một thư mục con trống, không có, hoặc không đọc được | Chạy. Loại đó không nhập được gói, gói cũ của loại đó bị khoá lại; trang ghi "Chưa có khoá công khai cho loại này" |
| Tệp hỏng, không đọc được, không phải P-256, hoặc chứa khoá bí mật | Chạy, nhưng không tin tệp đó. Log ghi lý do, trang ghi tên tệp |
| Một khoá nằm ở hai loại | Chạy, nhưng không tin khoá đó ở loại nào. Tin thì khoá gói luật ký được gói Agent |

**Vì sao tệp hỏng không chặn khởi động.** Lúc khoá cũ bị lộ, người vận hành gỡ nó và đặt khoá mới cùng lúc. Khoá mới đặt sai mà dịch vụ không chạy thì việc gỡ khoá cũ chưa có tác dụng: gói giả vẫn được phát. Bỏ qua riêng tệp sai thì khoá cũ mất hiệu lực ngay.

Khoá chỉ đọc một lần lúc khởi động; đổi khoá thì khởi động lại. Không tuyến REST hay RPC nào thêm được khoá. Trang Gói cập nhật hiện các mã khoá đang tin và các tệp bị bỏ qua, để người vận hành đối chiếu.

Update Service không chạy thì Agent vẫn tải gói bình thường, vì Gateway đọc thẳng volume. Mặt trái là việc gỡ khoá chỉ có hiệu lực khi dịch vụ chạy lại được (mục 7.3).

## 6. Nhập một gói

### 6.1 Gửi theo phần

| Bước | Ai | Việc |
| --- | --- | --- |
| 1 | Console → Update Service | Bắt đầu: tên tệp và cỡ. Đang có lượt khác, hoặc cỡ quá 1 GiB cộng phần đầu thì từ chối ngay |
| 2 | Console → Update Service | Gửi phần đầu tiên, 4 MiB hoặc cả tệp nếu nhỏ hơn |
| 3 | Update Service | Kiểm phần đầu của gói: chữ ký số, manifest, cỡ, và các luật ở mục 6.3. Sai thì lượt này hỏng ngay. Đúng thì kiểm chỗ trống trên đĩa |
| 4 | Console → Update Service | Gửi lần lượt các phần còn lại, mỗi phần đúng 4 MiB trừ phần cuối |
| 5 | Update Service | Phần cuối tới nơi thì tự chuyển sang kiểm mã băm. Console hỏi lại mỗi giây |
| 6 | Update Service | Đủ và đúng thì đưa vào kho (mục 6.2) |

- **Vì sao chia phần.** Mỗi phần là một yêu cầu bình thường: có kiểm phiên và quyền, xong trong hạn 30 giây của API Gateway trên đường từ khoảng 1,2 Mbit/s. API Gateway giữ nhiều nhất một phần trong bộ nhớ và không ghi gì ra đĩa.
- **Gửi lại vô hại.** Phần nào cũng mang vị trí bắt đầu. Vị trí bằng số byte đã nhận thì ghi vào đúng vị trí đó trong tệp, rồi mới commit số byte mới. Chết ở giữa thì lần gửi lại ghi đè cùng các byte ấy. Phần vừa nhận xong mà trình duyệt không thấy trả lời nên gửi lại: không ghi gì, trả tình trạng hiện tại, kể cả khi lượt đã sang bước kiểm. Vị trí khác thì 409 kèm số byte đã nhận, để Console gửi từ đó.
- **Hai yêu cầu cùng lúc** cho một lượt: khoá dòng `package_upload` trong lúc ghi, nên yêu cầu sau chờ rồi rơi vào trường hợp gửi lại.
- **Ghi thẳng vào từng tệp.** Manifest đã biết từ phần đầu tiên, nên mỗi phần được tách ngay vào đúng tệp trong `.staging`. Không có bản gói nguyên khối, nên không tốn gấp đôi đĩa.
- **Phiên đăng nhập.** Mỗi phần là một yêu cầu ghi nên dời hạn không hoạt động của phiên, như mọi thao tác ghi khác. Phiên chỉ hết giữa chừng khi tới hạn 12 giờ, hoặc mất mạng lâu. Đăng nhập lại rồi chọn lại đúng tệp (trùng tên và cỡ) thì gửi tiếp. Chọn nhầm tệp khác trùng tên và cỡ thì mã băm sai, gói bị từ chối.
- **Quá 2 giờ không có phần nào mới** thì lượt hết hạn và phần dở bị xoá. Administrator khác huỷ được lượt đang dở, nhưng chỉ người bắt đầu mới gửi tiếp được. Nhận `PACKAGE_UPLOAD_CLOSED` thì Console đọc lại lượt để hiện lý do.

Chỗ trống phải đủ: `còn trống − số byte còn phải nhận ≥ EDR_UPDATE_SERVICE_MIN_FREE_BYTES`. Kiểm trước khi ghi **mỗi phần**, vì một lượt kéo dài hàng giờ và PostgreSQL, Redpanda có thể ghi vào cùng đĩa trong lúc đó. Riêng gói đã có trong kho thì phần đầu tiên không bị kiểm: thường chỉ thêm chữ ký số, không tốn chỗ. Thiếu chỗ hay đĩa đầy thì phần đó nhận 409 `PACKAGE_STORE_FULL`; lượt còn nguyên, dọn đĩa xong thì gửi tiếp.

### 6.2 Kiểm và đưa vào kho

Một goroutine làm lần lượt, cũng là goroutine soát kho (mục 7.4), nên hai việc không bao giờ chen nhau. Nó xét lượt `verifying` khi được đánh thức, lúc khởi động và mỗi 30 giây.

1. Đọc lại từng tệp trong `.staging` từ đĩa, tính SHA-256 và so với manifest. Sai thì hỏng với `PACKAGE_HASH_MISMATCH` kèm tên tệp. Lượt có `already_stored` thì băm tệp **trong kho** (mục 6.3).
2. Đặt giờ sửa bằng `released_at`, quyền `0644`, `fsync` từng tệp rồi thư mục.
3. Mở giao dịch. Lấy **khoá kho** (`pg_advisory_xact_lock`). Đọc lại lượt bằng `FOR UPDATE`; không còn `verifying` thì thôi.
4. Kiểm lại chữ ký số của `package.manifest` bằng khoá **đang tin lúc này**, rồi các luật ở mục 6.3. Lượt có thể đã mở trước khi một khoá bị gỡ.
5. Lượt này thay một gói đang có (dòng "Nhận" đầu tiên của bảng ở mục 6.3) thì chuyển thư mục cũ của gói đó vào `.trash/<package_id cũ>`. Chỗ đích có một thư mục không thuộc dòng nào (chưa kịp nhận lại sau khi khôi phục database) thì huỷ giao dịch, xử lý thư mục đó theo mục 7.4 đúng một lần, rồi làm lại từ bước 3. Lần này chỗ đích vẫn bị chiếm thì đổi tên thư mục đó sang `.locked/<tên ngẫu nhiên>` mà không đọc gì, rồi đi tiếp. Thư mục do user khác sở hữu thì giấu tại chỗ (mục 7.4). Không băm tệp trong khi giữ khoá kho. Đổi chỗ `.staging/<upload_id>` thành `<loại>/<phiên bản>`, `fsync` các thư mục cha.
6. Ghi dòng `package`, kiểm toán và `done` của lượt, rồi commit.

Gói chỉ nằm ở chỗ Agent tải được từ bước 5, khi mọi tệp đã kiểm và đã xuống đĩa.

Thư mục ở chỗ đích được nhận lại thành công thì nó là một gói đang có trong kho, và lần làm lại xét theo bảng ở mục 6.3 như mọi gói khác: cùng nội dung thì thay, khác nội dung thì `PACKAGE_VERSION_REUSED`.

| Dừng ở đâu | Lần khởi động sau |
| --- | --- |
| Đang nhận phần | Lượt còn `receiving`, Console gửi tiếp. Mất điện có thể làm mất phần chưa kịp xuống đĩa; khi đó mã băm sai và phải nhập lại |
| Bước 1 tới 4, hoặc giữa hai lần đổi chỗ ở bước 5 | Còn `.staging/<upload_id>`: làm lại từ bước 1 |
| Sau bước 5, trước commit | Không còn `.staging/<upload_id>` và thư mục đích có cùng mã nội dung: băm lại thư mục đích như bước 1, rồi làm bước 3, 4 và 6. Bước 6 vẫn thay dòng cũ, nếu có, như khi chưa bị dừng |
| Mất cả `.staging/<upload_id>` lẫn thư mục đích (mất volume) | Lượt `verifying` hỏng ngay với `PACKAGE_STORE_FAILED`. Lượt `receiving` cũng vậy khi nhận phần kế tiếp |
| Sau commit | Xong |

Lỗi đọc ghi đĩa thì thử lại 3 lần, cách nhau 5 giây, mỗi lần theo đúng bảng trên. Vẫn lỗi, hoặc PostgreSQL từ chối dữ liệu (SQLSTATE lớp 22, 23), thì ghi `PACKAGE_STORE_FAILED`. Dù hỏng vì lý do gì, kể cả bị từ chối ở bước 4 của lần làm lại, thư mục của lượt được chuyển vào `.trash` dưới một tên ngẫu nhiên trước khi ghi `failed`, để một lượt đã báo hỏng không để lại gói ở chỗ Agent tải. Thư mục đã ở chỗ đích mà một dòng còn sống có cùng mã nội dung thì để yên, vì lượt soát đã giao nó cho dòng đó; tệp nào vừa băm thấy sai thì dời riêng tệp đó và gói thành `missing`, như mục 6.3. Thư mục cũ đã dời đi ở bước 5 thì được trả lại, vì dòng của nó vẫn còn sống. Riêng thư mục đã ở chỗ đích mà hỏng vì khoá bị gỡ thì vào `.locked/<tên ngẫu nhiên>`, theo nguyên tắc ở mục 7.4. PostgreSQL không trả lời thì lượt còn `verifying` và được xét lại 30 giây sau.

Một trường hợp ghi thiếu lý do: chết sau khi thư mục của lượt hỏng đã vào `.trash` mà chưa commit `failed`. Lần khởi động sau không còn thư mục nào để kiểm, nên lượt hỏng với `PACKAGE_STORE_FAILED` thay cho lý do đầu tiên. Vẫn đúng một bản ghi kiểm toán, và kho không có gói.

Lượt kết thúc, bị huỷ hay hết hạn thì xoá `.staging/<upload_id>` ngay sau commit. Chết đúng lúc đó thì lượt soát sau xoá nốt.

### 6.3 Luật nhận gói

Kiểm hai lần: khi có phần đầu, và trong giao dịch cuối. Xét từ trên xuống, dòng đầu tiên khớp là kết quả.

| Kho đang có | Kết quả |
| --- | --- |
| Cùng loại, tên, phiên bản, cùng mã nội dung, đang xoá | `PACKAGE_REMOVING`, thử lại sau |
| Gói Agent hoặc bộ nhận diện: cùng phiên bản, **cùng** mã nội dung, đang dùng được, xét khi có phần đầu | Kiểm lại tệp trong kho. Còn tốt thì lượt `done`, trang ghi "Gói này đã có trong kho", không phải gửi phần còn lại (xem dưới bảng) |
| Cùng loại, tên, phiên bản, **cùng** mã nội dung, nhưng thiếu tệp, khoá đã gỡ, đã tới lần xét cuối, hoặc là gói luật | Nhận. Trong giao dịch cuối, dòng cũ thành `removed` và dòng mới có `package_id` mới. Đây là cách cứu gói sau khi mất kho, hoặc sau khi ký lại bằng khoá mới. Gói luật luôn đi đường này, kể cả khi đang dùng được (xem dưới bảng) |
| Cùng loại, tên, phiên bản, **khác** mã nội dung, kể cả bản đã xoá | `PACKAGE_VERSION_REUSED` (Đ4) |
| Gói luật có phiên bản nhỏ hơn bản lớn nhất từng nhập của cùng tên, tính cả bản đã xoá nhưng bỏ qua bản mà khoá ký đã gỡ hết | `PACKAGE_NOT_NEWER` |
| Đã đủ 10 gói Agent, 5 bộ nhận diện, 20 tên gói luật, hoặc 5 phiên bản của tên đó, kể cả gói không dùng được | `PACKAGE_LIMIT`, nhắc xoá bớt |
| Còn lại, gồm cả đúng gói đã xoá trước đây | Nhận, `package_id` mới |

Bỏ qua bản có khoá đã gỡ, vì gói giả ký bằng khoá lộ có thể mang số `999999.0.0`. Tính cả nó thì tên gói đó không bao giờ nhập được bản mới nữa.

**Gói luật luôn được nhận lại trọn vẹn**, vì nó chỉ tới 20 MiB và mỗi lần nhập phải là một lần nhập mới. Nếu giữ nguyên dòng cũ thì nhập lại ngay sau khi gỡ ở trang Luật sẽ gặp dòng cũ chưa kịp dọn, và lượt báo kế tiếp xoá luôn gói vừa nhập.

**Kiểm lại trước khi nói "đã có".** Tệp trong kho có thể hỏng hay bị tráo mà cỡ không đổi, và lượt soát kho không băm lại. Nếu chỉ trả "đã có" thì Administrator không có cách nào sửa một gói đang là phiên bản đích. Phần đầu tiên được ghi trọn vào `.staging`, lượt chuyển sang `verifying` với `already_stored`, và server băm lại tệp trong kho (khoảng 1 giây mỗi GiB trên NVMe). Gói không quá 4 MiB cũng vậy, dù phần đầu tiên đã là cả tệp: thay thư mục cần hai lần đổi tên, và Agent hỏi đúng lúc ở giữa thì nhận 404.

- Khớp thì thêm chữ ký số mới nếu có, `done`, xoá `.staging`. Thư mục của gói không đổi chỗ nên Agent đang tải không thấy gì.
- Sai, hoặc đọc lỗi đủ 3 lần, thì tệp đó được chuyển vào `.trash` và gói thành `missing`. Phải dời tệp đi, vì lượt soát sau chỉ nhìn cỡ và sẽ tính gói thành dùng được trở lại; đổi tên không cần đọc nên sector hỏng cũng dời được. Lượt bỏ `already_stored` và được xử lý như một gói mới.
- Trong lúc băm mà gói đổi trạng thái (có người xoá, khoá bị gỡ) thì cũng bỏ `already_stored` và xử lý như một gói mới.

"Xử lý như một gói mới" là: chưa nhận đủ byte thì về `receiving`, Console thấy vậy thì gửi tiếp các phần còn lại; đã đủ byte thì ở lại `verifying` và kiểm `.staging`. **Không lượt nào được đưa `.staging` vào kho khi chưa nhận đủ byte.**

**Đã nhận đủ byte và `.staging` đúng mã băm thì lần kiểm cuối luôn thay gói trong kho**, kể cả khi gói đó đang dùng được (nó có thể vừa trở về từ `removing`, hoặc vừa được nhận lại từ kho). Lý do là lúc này chỉ `.staging` là chắc chắn đúng và có đủ chữ ký số mới; tệp trong kho thì chưa ai băm lại. Gói cũ đang dùng được thì lượt `done` kèm `already_stored`, trang ghi "Gói này đã có trong kho, đã nhập lại".

Mọi lượt `done` trên một dòng có sẵn đều đặt lại `was_used` và `superseded_since` của dòng đó, để bộ nhận diện vừa nhập lại không bị tự xoá (mục 7.2).

**Thêm chữ ký số.** Muốn đổi khoá êm, bên phát hành ký thêm gói cũ bằng khoá mới rồi nhập lại khi khoá cũ còn tin. Server chỉ lấy từ gói vừa gửi những chữ ký số **đã kiểm đúng** mà bản trong kho chưa có, nên một chữ ký số hỏng không đè lên chữ ký số đang tốt. Vượt 4 thì bỏ chữ ký số của khoá không còn tin; vẫn vượt thì từ chối với `PACKAGE_SIGNATURE_LIMIT`. Tệp `package.manifest` mới gồm đúng các byte manifest cũ, được ghi cạnh tệp cũ, `fsync`, rồi `rename` đè lên trong khi giữ khoá kho. Agent đang đọc tệp cũ vẫn đọc hết tệp cũ. Khi thay cả gói thì cũng gộp chữ ký số như vậy vào `.staging` trước khi đổi chỗ, để nhập lại tệp gốc không làm mất chữ ký số đã ký thêm.

Gói Agent và bộ nhận diện cũ hơn bản đang có vẫn nhập được: Administrator cần chúng để hạ phiên bản (Q18).

## 7. Vòng đời của gói trong kho

### 7.1 Trạng thái

Ba trạng thái đầu là **kết quả tính lại**, không phải lịch sử: mỗi lần soát, server nhìn khoá đang tin và tệp trong thư mục rồi ghi trạng thái đúng. Xét từ trên xuống.

| Trạng thái | Khi nào | Thư mục ở đâu | Agent tải được |
| --- | --- | --- | --- |
| `locked` | Không khoá đang tin nào **của đúng loại gói** đã ký gói này. Xét chữ ký số trong `package.manifest`; tệp đó mất, không đọc được hay khác mã nội dung thì xét các mã khoá đã kiểm đúng lưu trong dòng | `.locked/<package_id>` | Không |
| `missing` | Mất hoặc hỏng `package.manifest`, mã nội dung của nó khác dòng, thiếu tệp hay sai cỡ | Chỗ Agent tải, có thể trống | Không trọn vẹn |
| `available` | Còn lại | Chỗ Agent tải | Có |
| `removing` | Đang chờ bên nhận (Agent Management, hay Detection engine với gói luật) cho xoá. `state_before` giữ một trong ba trạng thái trên và vẫn được soát lại | Theo `state_before` | Theo `state_before` |
| `removed` | Đã xoá, hoặc đã được bản nhập lại thay | Không còn | Không |

| Chuyển | Ai, khi nào | Trong giao dịch nào |
| --- | --- | --- |
| Vào `available` | Nhập xong (mục 6.2) hoặc nhận lại từ kho (mục 7.4) | Cùng kiểm toán `package.import` hoặc `package.adopt` |
| Giữa `available`, `locked`, `missing` | Lượt soát (mục 7.4), hoặc băm lại thấy sai (mục 6.3, 8.3) | Đổi chỗ thư mục trước, commit sau, cùng kiểm toán |
| Ba trạng thái đó sang `removing` | Administrator bấm Xoá, hoặc hệ thống tự xoá (mục 7.2) | Ghi ai xoá, trước khi hỏi bên nhận |
| `removing` về `state_before` | Bên nhận nói đang dùng | Cùng kiểm toán thất bại, mã ở `remove_error` |
| `removing` sang `removed` | Bên nhận đồng ý | Cùng kiểm toán `package.remove`, sau khi đổi chỗ sang `.trash` |

Dòng `removed` giữ mãi, vì Đ4 cần biết phiên bản nào đã dùng. Mỗi dòng dưới 1 KB, một năm khoảng 400 dòng.

**Mọi lần đổi trạng thái đều giữ khoá kho và đọc lại dòng bằng `FOR UPDATE`.** Đổi chỗ thư mục luôn kèm `fsync` hai thư mục cha trước khi commit, nên mất điện sau commit không làm thư mục hiện lại ở chỗ cũ. Chết trước commit thì thư mục nằm ở chỗ của trạng thái kế tiếp, nên mọi bước tìm thư mục của một gói chưa `removed` đều xem cả ba chỗ: chỗ Agent tải, `.locked/<package_id>`, `.trash/<package_id>`.

**Hai chỗ cùng có thư mục** (volume được chép đè từ bản cũ) thì giữ thư mục đúng mã nội dung và đủ tệp. Nhiều thư mục đều đủ thì ưu tiên thư mục có chữ ký số của khoá đang tin, rồi tới bản ở `.locked`, vì nó dời đi sau. Thư mục được giữ thì đặt lại giờ sửa và quyền như bước 2 của mục 6.2 trước khi về chỗ Agent tải. Thư mục kia có cùng nội dung thì vào `.trash` dưới một tên ngẫu nhiên; khác nội dung hay không đọc được phần đầu thì vào `.locked/<tên ngẫu nhiên>`, vì không biết nó là của ai. Không chỗ nào đủ tệp thì để yên cả hai, gói là `missing`: có thể người vận hành đang chép dở. `.locked/<package_id>` chưa đủ tệp cũng không bị dời chỗ, trừ khi phải khoá gói; trong lúc gói vẫn dùng được từ chỗ khác thì nó được đếm vào `edr_update_unowned_dirs`. Thư mục chưa đủ tệp ở chỗ Agent tải thì phải nhường chỗ khi một chỗ khác có đủ. Không bao giờ `rename` lên một thư mục đang có: Linux từ chối và gói sẽ kẹt ở chỗ cũ.

**Khi phải khoá gói** thì chưa bản nào đang dùng được, nên không bản nào bị xoá. Bản tốt nhất về `.locked/<package_id>`: đủ tệp trước, rồi tới bản có phần đầu đúng mã nội dung. Các bản kia vào `.locked/<tên ngẫu nhiên>` dù cùng nội dung, vì mỗi bản có thể mang chữ ký số khác nhau; mở khoá rồi thì lượt soát xoá bản thừa đủ tệp. Không dời được thư mục khỏi chỗ Agent tải (đĩa lỗi) thì trạng thái giữ nguyên và lượt soát sau làm lại: trang không được ghi "Khoá đã gỡ" khi Agent còn tải được. Gói được mở khoá mà thiếu tệp thì thành `missing`, và thư mục ở lại `.locked/<package_id>` vì đưa về cũng chưa dùng được.

### 7.2 Xoá

1. Giao dịch 1: khoá kho, đổi sang `removing`, ghi người xoá và mã yêu cầu. Đánh thức vòng báo (mục 8.4). Gói đang `removing` sẵn thì giữ người bấm đầu tiên, và chỉ đánh thức vòng báo để hỏi lại ngay.
2. Vòng báo hỏi bên nhận: `RetirePackage` của Agent Management, hoặc với gói luật là câu trả lời của `SyncRulePackages` (mục 8.4).
3. Đồng ý: giao dịch 2 đổi chỗ thư mục sang `.trash`, ghi `removed` và kiểm toán. Thư mục được tìm ở cả chỗ Agent tải lẫn `.locked/<package_id>`, vì khoá có thể bị gỡ trong lúc gói đang xoá. Agent mở tệp từ lúc này nhận 404; Agent đang tải dở vẫn đọc hết được tệp đang mở.
4. Xoá hẳn `.trash/<package_id>`.

Yêu cầu HTTP chờ kết quả tối đa 5 giây, quá thì trả 202 và trang ghi "Đang xoá". Về sau mới biết là không xoá được thì lý do lưu trong `remove_error` và hiện ở dòng của gói. **Không có câu trả lời thì gói đứng ở `removing`, không quay về**, và vòng báo hỏi lại mỗi phút. Hai lời gọi này lặp lại vẫn vô hại, và chỉ vòng báo gọi chúng, nên tiến trình chết ở bước nào cũng làm nốt được. Bên nhận trả "đang dùng" khi thư mục đã ở `.trash` (chết giữa bước 3) thì thư mục được chuyển về chỗ cũ.

Gói trở về đúng trạng thái trước lúc bấm: gói đang bị khoá thì về `.locked`, không bao giờ ra chỗ Agent tải.

**Bước 3 để lại ba thứ, không xoá theo gói:**

- Thư mục ở chỗ Agent tải mà phần đầu cho thấy là nội dung khác. Với gói đang bị khoá thì cả thư mục không đọc được phần đầu, vì gói bị khoá không có gì ở chỗ đó. Lượt soát xét chúng theo mục 7.4.
- Các bản thừa `.locked/<tên ngẫu nhiên>` của một gói bị khoá (mục 7.1). Chúng được đếm vào `edr_update_unowned_dirs` để người vận hành xoá tay. Không xoá tay mà gắn lại khoá thì lượt soát nhận lại gói đó như một thư mục không có dòng.
- Thư mục do user khác sở hữu. Dịch vụ chỉ giấu được nó tại chỗ, nên Agent nhận 404 nhưng chỗ trên đĩa chưa được trả lại; log ghi đường dẫn.

**Hệ thống tự xoá**, đi qua các bước trên:

| Gói | Điều kiện tự xoá | Xét ở đâu |
| --- | --- | --- |
| Bộ nhận diện | Agent Management báo đã bị thay thế liên tục 1 giờ, **và** chính lần nhập này từng được thấy là đang dùng | Vòng báo Agent Management, ngay sau câu trả lời của `SyncPackages` |
| Gói luật | Detection engine trả `REMOVED`: đã bị gỡ, hoặc đã bị bản mới hơn thay (mục 8.3) | Vòng báo Detection engine, dựa trên chính câu trả lời vừa nhận |
| Gói luật | Bị `REJECTED` và kho đã có phiên bản mới hơn mà khoá không bị gỡ | Như trên |

- Một giờ là để Máy đang tải dở kịp nhận yêu cầu mới. Điều kiện thứ hai giữ cho bản cũ vừa được nhập lại để phát hành lần nữa không tự biến mất.
- "Liên tục" nghĩa là lượt báo nào cũng thấy. Hai lượt báo được cách nhau quá 5 phút, hoặc mốc bắt đầu nằm ở tương lai, thì tính lại từ đầu. Nhờ vậy dịch vụ dừng lâu hay đồng hồ nhảy không làm xoá sớm.
- Agent Management từ chối một lần tự xoá thì mốc một giờ tính lại từ đầu. Không có luật này thì cùng một lần từ chối được ghi kiểm toán mỗi phút.
- Chỉ Detection engine biết bản luật nào đang dùng, nên nó quyết bản nào đã bị thay. Update Service không tự so phiên bản với bản đang dùng, và không dựa vào tình trạng lưu từ lượt trước.

**Gói luật mà Detection engine đang giữ** thì gỡ ở trang Luật (Q33), và phần gói luật của 06.16 phải cho gỡ cả gói bị từ chối và gói chưa từng áp dụng. Trang Gói cập nhật chỉ có nút Xoá khi gói luật còn "Đang chờ Detection engine"; với gói Detection engine đang giữ, server trả `PACKAGE_REMOVE_UNSUPPORTED` ngay, không hỏi lại. Không có nút này thì gói bị khoá hay thiếu tệp trước khi giao sẽ chiếm chỗ mãi: Detection engine không có gì để gỡ. Chữ "Đang chờ" trên trang có thể đã cũ, ví dụ khi giao xong mà câu trả lời bị mất. Vì vậy gói chỉ bị xoá khi lượt báo **sau lúc bấm** được trả `NEEDED` hoặc `REMOVED`; tình trạng khác thì gói trở về với lý do `PACKAGE_REMOVE_UNSUPPORTED`.

### 7.3 Gỡ một khoá

Người vận hành xoá tệp khoá rồi khởi động lại Update Service. Trước khi mở cổng gRPC, dịch vụ kiểm lại chữ ký số của mọi gói chưa `removed`, kể cả gói `missing` và `removing`, và của lượt đang nhận hay đang kiểm. Việc này chỉ đọc phần đầu của gói, không băm tệp:

- Gói không còn khoá đang tin nào của đúng loại thành `locked`, kể cả gói mất `package.manifest`. Lượt báo kế tiếp không còn gói đó, nên Agent Management ngừng giao nó.
- Lượt đang nhận hỏng với `PACKAGE_SIGNATURE`. Lượt chưa ghi xong phần đầu tiên thì server chưa biết gói ký bằng khoá gì; nó bị từ chối khi phần đó được gửi lại.
- Lượt đang kiểm cũng hỏng với `PACKAGE_SIGNATURE`. Nếu dịch vụ dừng giữa lúc đổi chỗ và commit (mục 6.2) thì gói của lượt đang ở chỗ Agent tải, nên phải dời đi trước khi mở cổng chứ không chờ tới lượt nó được kiểm.
- Danh sách khoá đang tin của gói luật được gửi sang Detection engine ở mọi lượt báo. Detection engine lưu danh sách đó và mã khoá của từng gói nó giữ, nên chặn được việc áp dụng cả gói đã rời kho của Update Service. Luật đã áp dụng thì vẫn chạy và trang Luật ghi rõ khoá đã gỡ; luật chỉ đọc sự kiện ở server, và tự tắt cả bộ luật sẽ làm hở việc phát hiện.

**Gỡ xong là khi trang ghi "Khoá đã gỡ" ở các gói đó, không phải khi xoá tệp.** Update Service không chạy lại được (ví dụ PostgreSQL đang dừng) thì gói vẫn đang được phát. Cần chặn ngay thì người vận hành tự dời thư mục của gói ra khỏi volume; dịch vụ chạy lại vẫn ghi "Khoá đã gỡ", theo mã khoá lưu trong dòng.

Agent không biết khoá đã bị gỡ và vẫn tin chữ ký số của nó, nên chỉ ngừng nhập là chưa đủ: phải làm cho Agent không tải được nữa. Máy đã cài rồi thì không tự gỡ; đó là việc của bản Agent kế tiếp.

Đặt lại khoá rồi khởi động thì gói tự trở về. Ký thêm bằng khoá mới (`edr-package sign`) rồi nhập lại cũng được: gói bị khoá được thay bằng bản vừa gửi. Nhóm đang nhắm phiên bản đó không phải đặt lại đích, vì Agent Management nhận ra gói theo phiên bản và nội dung (mục 8.1).

**Mất cả ba loại khoá cùng lúc** thường là gắn nhầm thư mục, vì Docker tự tạo thư mục trống khi đường dẫn trên máy chủ không có. Dịch vụ vẫn chạy và khoá mọi gói: tạm ngừng phát nhẹ hơn nhiều so với phát tiếp một gói ký bằng khoá đã lộ, và gắn lại đúng thư mục rồi khởi động là mọi gói trở về. Trang hiện một dòng cảnh báo riêng cho ca này. Compose gắn thư mục khoá với `create_host_path: false` để lỗi lộ ra ngay lúc khởi động.

### 7.4 Soát kho

Chạy lúc khởi động rồi **mỗi 60 giây, ngay trước lượt báo cho Agent Management**. Nhờ vậy khôi phục database hay mất volume trong lúc dịch vụ đang chạy cũng không đưa một danh sách sai sang bên kia. Lượt soát thường chỉ đọc phần đầu và cỡ tệp; chỉ băm khi sắp nhận một thư mục về.

Thứ tự lúc khởi động:

1. Tính lại trạng thái của mọi gói, trừ gói ở chỗ đích của lượt đang `verifying`: chỗ đó có thể vừa đổi mà chưa commit, nên để chính lượt đó làm nốt. Riêng việc khoá thì xét cả gói đó. Lượt `receiving` hay `verifying` không còn khoá đang tin thì kết thúc (mục 7.3). Đọc phần đầu của mọi thư mục không có dòng để dời ngay thư mục mà không khoá nào đang tin đã ký.
2. Mở cổng gRPC, bắt đầu vòng báo Detection engine (danh sách khoá đang tin không nên chờ).
3. Làm nốt lượt `verifying`, rồi nhận lại thư mục không có dòng. Có thể phải băm nhiều GB, nên việc này không giữ dịch vụ ở trạng thái chưa sẵn sàng.
4. Bắt đầu vòng báo Agent Management, để danh sách đầu tiên không thiếu gói.

PostgreSQL chưa trả lời ở bước 1 thì dịch vụ vẫn mở cổng, `/readyz` báo 503, và bước 1 được làm lại cùng lượt soát kế tiếp.

Mỗi thư mục một giao dịch có khoá kho; phần băm tệp làm ngoài giao dịch. Lượt báo chờ lượt soát chạy xong, dù trong đó có thư mục chưa xử lý được vì lỗi đĩa.

| Thấy gì | Làm gì |
| --- | --- |
| Gói chưa `removed` | Tính lại trạng thái theo bảng ở mục 7.1, đặt thư mục về đúng chỗ, ghi kiểm toán khi có đổi. Không tính lại mã băm, vì đọc hết 10 GB mỗi lượt quá tốn và Agent tự kiểm |
| Chữ ký số trong `package.manifest` khác `key_ids` của dòng | Ghi lại `key_ids`: các khoá có chữ ký số trong tệp mà vừa kiểm đúng, hoặc đã có trong dòng từ trước. Không còn khoá nào như vậy, hay tệp mất hoặc hỏng, thì giữ nguyên dòng |
| Lỗi đọc đĩa (khác với "không có tệp") | Giữ nguyên trạng thái, ghi log, lượt sau xét lại. Riêng việc khoá gói không chờ: không đọc được `package.manifest` thì xét theo `key_ids` của dòng như mục 7.1 |
| Thư mục không có dòng nào đang sống, ở chỗ Agent tải hoặc trong `.locked` | Theo bảng dưới |
| `.staging` không còn lượt `receiving` hay `verifying` nào | Xoá, nếu tên là UUID. Liệt kê thư mục trước rồi mới đọc dòng: lượt mới commit dòng trước khi tạo thư mục, nên làm ngược lại sẽ xoá nhầm lượt vừa mở |
| `.trash` mà tên là UUID nhưng không phải `package_id` của dòng đang sống | Xoá |
| Tên không phải UUID trong `.staging` hay `.trash` | Để yên, ghi log và đếm vào số đo: dịch vụ không đặt tên như vậy |
| Lượt `receiving` quá 2 giờ không có phần mới | `expired`, rồi xoá phần dở. Mở một lượt mới cũng xét điều này trước |
| Lượt đã kết thúc quá 30 ngày | Xoá dòng của lượt. Dòng của gói giữ mãi |

| Thư mục không có dòng, xét từ trên xuống | Làm gì |
| --- | --- |
| Cùng mã nội dung với một gói đang sống | Gói kia dùng được: chuyển thư mục thừa vào `.trash` khi nó đủ tệp, để yên khi chưa đủ. Gói kia thiếu tệp hoặc bị khoá, còn thư mục này có chữ ký số của khoá đang tin, đủ tệp, đúng mã băm: đặt nó vào cho gói kia. Không rơi vào hai ca này thì xét tiếp các dòng dưới |
| Phần đầu đọc được nhưng không khoá nào đang tin đã ký | Chuyển vào `.locked/<tên ngẫu nhiên>`: có thể khoá chưa được gắn lại. Khoá trở lại thì lượt soát sau nhận lại |
| Có chữ ký số của khoá đang tin, nhưng phiên bản đó đang có gói khác nội dung | Chuyển vào `.locked/<tên ngẫu nhiên>`, không băm |
| Có chữ ký số của khoá đang tin, đủ tệp, đúng mã băm | Nhận lại: thêm dòng, người nhập là hệ thống, kiểm toán `package.adopt`, đặt giờ sửa và quyền như bước 2 của mục 6.2, đặt vào chỗ Agent tải. **Không** kiểm giờ phát hành và phiên bản server, vì đồng hồ lùi hay server hạ phiên bản không được làm mất gói. Không tính trần số gói |
| Còn lại: phần đầu mất hoặc hỏng, thiếu tệp, sai cỡ, sai mã băm, đọc lỗi | Để nguyên tại chỗ: có thể người vận hành đang chép volume vào |

**Thư mục do user khác sở hữu.** Người vận hành chép gói vào volume bằng root thì Update Service (user 65532) đọc được mà không ghi được. Đủ tệp và đúng mã băm thì gói vẫn được nhận lại: không đổi được giờ sửa và quyền thì bỏ qua, miễn là mọi user đọc được tệp. Khi phải dời một thư mục như vậy, Linux chỉ cho đổi tên trong cùng thư mục cha, nên nó thành `<thư mục cha>/.<tên ngẫu nhiên>`. Gateway không phục vụ tên bắt đầu bằng dấu chấm, và nó được đếm vào số đo cho tới khi người vận hành xoá.

Thư mục ở chỗ Agent tải được xét trước thư mục trong `.locked`. Thư mục nào còn lại sau lượt soát thì được ghi log một lần kèm đường dẫn và đếm vào số đo `edr_update_unowned_dirs`. Server **không tự xoá** chúng; người vận hành xem log rồi xoá tay. Để nguyên tại chỗ là an toàn: không danh mục nào có nó, Agent tự kiểm gói, và nhập một gói cùng phiên bản thì bước 5 của mục 6.2 dời nó đi. Thư mục đã băm mà sai thì chỉ băm lại khi giờ đổi (`ctime`) của một tệp khác lần trước.

Thư mục không có dòng xuất hiện khi database được khôi phục về trước lúc nhập. Nhận lại là an toàn vì nội dung vẫn phải có chữ ký số đúng. Nguyên tắc chung của mục này: **chỉ tự xoá thứ đã có người hay có quy tắc cho xoá, hoặc còn một bản y hệt đang dùng được**.

**Đồng hồ.** Mọi mốc giờ của dịch vụ này (hạn 2 giờ, chờ 1 giờ) ghi và so bằng đồng hồ của chính Update Service, tiêm vào để test điều khiển được. Hiệu âm tính là 0. Đồng hồ nhảy tới thì tệ nhất là phải nhập lại một lượt dở; nhảy lùi thì lượt dở hết hạn muộn hơn, và Administrator vẫn huỷ được bằng tay.

## 8. Báo cho Agent Management và Detection engine

### 8.1 Danh mục ở Agent Management

Agent Management cần biết phiên bản nào có thật khi Administrator đặt đích, và cần biết ngay cả khi Update Service đang dừng. Vì vậy nó giữ một danh mục riêng, bảng `package_catalog`.

**Danh mục luôn bằng đúng danh sách gửi tới gần nhất.** Update Service gửi toàn bộ gói Agent và bộ nhận diện dùng được, mỗi 60 giây và ngay sau mỗi thay đổi; Agent Management xoá dòng không có trong danh sách, thêm hoặc sửa dòng có trong danh sách. Một gói được nhận ra bằng loại, phiên bản và mã nội dung, không bằng mã của lần nhập. Nhờ vậy khôi phục database ở bất kỳ bên nào, hay mất một lượt báo, đều tự khớp lại sau một lượt, không cần dấu vết gì về gói đã xoá.

- Danh sách gồm gói `available` và gói `removing` có `state_before` là `available`, vì gói đó có thể còn quay về. Thường nhiều nhất 15 gói; nhận lại từ kho có thể làm nhiều hơn, trần của lời gọi là 200.
- Dòng đang có cùng loại, phiên bản và mã nội dung thì giữ `imported_at` cũ, để gói được nhận lại từ kho không bị tính là vừa nhập (lời nhắc 7 ngày, Q28). Cùng loại và phiên bản mà mã nội dung khác thì dòng được thay và ghi log cảnh báo. Chỉ xảy ra khi database của Update Service mất lịch sử.
- Agent Management trả lời mỗi gói đang được dùng vào việc gì: đang là đích, đang phát hành, đang thử, là bản trước. Phần này viết ở 06.21 và phần bộ nhận diện; trước đó nó luôn trả lời là không dùng. Câu trả lời gồm cả phiên bản đang được dùng mà không có trong danh sách, để trang ghi được "Thiếu tệp, đang là phiên bản đích". Update Service lưu câu trả lời cuối để hiện trên trang; gói không có trong câu trả lời là không ai dùng.
- Phiên bản đang là đích mà không còn trong danh mục thì Agent Management không giao mục đó cho Agent và Console nói rõ; chi tiết ở 06.21.
- Lời nhắc 7 ngày (Q28) cần giờ của lần nhập bộ nhận diện gần nhất. Phần bộ nhận diện lấy giờ này từ `imported_at` của danh mục rồi giữ một mốc riêng, vì dòng danh mục mất khi gói bị xoá.

### 8.2 Xoá đua với đặt đích

`package_catalog` nằm trong database của Agent Management, cùng chỗ với policy, nên hai việc xếp hàng trên cùng một dòng.

```sql
-- Đặt đích (06.21), sau khi đã giữ khoá cây nhóm: không có dòng nào thì từ chối.
-- Khoá chia sẻ: nhiều người cùng đặt đích thì không chờ nhau, nhưng việc xoá dòng thì phải chờ.
SELECT manifest_sha256 FROM package_catalog
WHERE kind = $1 AND version = $2
FOR SHARE;
```

```sql
-- RetirePackage, bước 1: giữ dòng của gói. Chờ mọi lượt đặt đích đang chạy commit xong.
-- Không có dòng nào thì vẫn sang bước 2, vì phiên bản có thể đang là đích dù gói thiếu tệp.
SELECT version FROM package_catalog
WHERE kind = $1 AND version = $2
FOR UPDATE;
```

Bước 2 là một câu **riêng**, xem có ai đang dùng phiên bản này không; tách riêng để nó thấy dữ liệu vừa commit trong lúc bước 1 chờ. Đang dùng thì từ chối. Bước 3 xoá dòng.

Đặt đích tới trước thì việc xoá chờ, rồi thấy đích mới và từ chối. Xoá tới trước thì lượt đặt đích chờ, rồi không còn thấy dòng và từ chối.

`SyncPackages` và `RetirePackage` cùng lấy một khoá (`pg_advisory_xact_lock`) trước khi đụng tới dòng nào, nên chúng chạy lần lượt và không khoá chéo nhau. Đặt đích không lấy khoá này; nó khoá cây nhóm trước, một dòng danh mục sau, còn hai RPC kia không bao giờ khoá cây nhóm. Chỗ nào về sau cần khoá nhiều dòng danh mục thì khoá theo thứ tự loại, phiên bản.

Hai điều 06.21 phải theo, và phần bộ nhận diện cũng vậy khi phát hành hay quay lại bản trước: bản xem trước của policy chạy trong giao dịch chỉ đọc nên đọc danh mục không có `FOR SHARE`; và khôi phục một phiên bản policy cũ cũng là đặt đích, nên phải khoá dòng danh mục như trên.

### 8.3 Gói luật sang Detection engine

Cùng nhịp 60 giây và ngay sau khi nhập:

1. `SyncRulePackages`: gửi mọi gói luật chưa `removed` (nhiều nhất 5 phiên bản mỗi tên, trừ gói nhận lại từ kho) và danh sách mã khoá đang tin. Mỗi gói chỉ gồm mã lần nhập, tên, phiên bản, mã nội dung và mã khoá. Detection engine trả tình trạng từng gói. Gói vắng trong danh sách không làm Detection engine đổi gì.
2. Gói nào nó trả `NEEDED` thì băm lại `rules.json` so với manifest rồi gửi trọn nội dung bằng `PutRulePackage`. Sai mã băm thì chuyển tệp sai vào `.trash` và gói thành `missing`: gói luật không có Agent nào kiểm lại phía sau. Detection engine kiểm mọi luật như khi SOC lưu luật, rồi cất vào database của mình.

| Tình trạng Detection engine trả | Trang Gói cập nhật ghi |
| --- | --- |
| `NEEDED` | Đang chờ Detection engine, kèm nút Xoá. Gói thiếu tệp thì ghi "Thiếu tệp, hãy nhập lại"; gói bị khoá thì không gửi nội dung |
| `PENDING_REVIEW` | Chờ xem trước, kèm liên kết tới trang Luật |
| `REJECTED` | Bị từ chối, kèm các luật sai |
| `APPLIED` | Đang dùng |
| `REMOVED` | Tự xoá khỏi kho (mục 7.2) |

Detection engine nhận ra gói theo tên, phiên bản và mã nội dung, và xét tình trạng theo đúng thứ tự này:

1. Đang áp dụng chính nội dung này: `APPLIED`.
2. Đang áp dụng một phiên bản mới hơn của cùng tên, mà khoá của bản đó còn tin: `REMOVED`, vì bản này đã bị thay.
3. Đang giữ nội dung này: `PENDING_REVIEW` hoặc `REJECTED`.
4. Mã lần nhập này đã bị gỡ ở trang Luật, hoặc đã bị một bản khác của cùng tên thay ([06.16 mục 20, 22](16-detection-engine-va-luat.md#22-áp-dụng)): `REMOVED`.
5. Còn lại: `NEEDED`.

- Gói được nhận lại từ kho hay nhập lại có mã lần nhập mới mà vẫn giữ tình trạng cũ. Gỡ rồi nhập lại thì là lần nhập mới và được xem trước lại từ đầu. Bước 1 và 3 đứng trước bước 4 để database của Update Service lùi về mã lần nhập đã gỡ cũng không làm mất gói đang áp dụng.
- Bước 2 bỏ qua bản có khoá đã gỡ, vì gói giả `999999.0.0` từng được áp dụng sẽ làm mọi bản thật bị coi là cũ. Khi xét bản nào được phép áp dụng, Detection engine cũng bỏ qua bản như vậy.
- Mỗi lượt báo, Detection engine ghi lại mã lần nhập và mã khoá của gói nó đang giữ theo danh sách vừa nhận. Nhờ vậy ký thêm khoá mới rồi nhập lại là áp dụng được, và nút gỡ ở trang Luật gắn với đúng lần nhập hiện tại.

Gói bị `REJECTED` vẫn chiếm số phiên bản của nó. Bên phát hành sửa thì phải ra phiên bản mới, vì một phiên bản chỉ có một nội dung (Đ4). Danh sách luật sai cắt ở 100 dòng và 32 KiB cho mỗi gói, kèm tổng số luật sai; không cắt thì 20 gói bị từ chối đủ làm phản hồi vượt trần 4 MiB của gRPC và cả trang không mở được.

`PutRulePackage` trả `INVALID_ARGUMENT` nghĩa là gửi lại cũng vô ích: gói vẫn là "Đang chờ", trang ghi "Detection engine không nhận gói này" (`RULE_PACKAGE_INVALID`), và Update Service không gửi lại nội dung cho tới khi nó khởi động lại. Administrator xoá được gói.

Từ lúc Detection engine giữ nội dung, việc xem trước và áp dụng không cần Update Service nữa. Nó chặn áp dụng gói mà không mã khoá nào của gói nằm trong danh sách đang tin nhận gần nhất. Bộ xử lý của hai RPC này ở [06.16 mục 20](16-detection-engine-va-luat.md#20-nhận-gói-từ-update-service).

### 8.4 Vòng báo

Mỗi bên nhận một goroutine, nên Detection engine treo không làm chậm Agent Management. Mỗi lời gọi có hạn 5 giây, `PutRulePackage` 30 giây, và không lời gọi nào chạy khi đang mở giao dịch.

Lượt của Agent Management gọi `RetirePackage` cho từng gói Agent và bộ nhận diện đang `removing`, ghi kết quả, chờ lượt soát kho (mục 7.4), rồi đọc lại danh sách từ database, gọi `SyncPackages` và xét việc tự xoá. Các lời gọi `RetirePackage` của một lượt chạy cùng lúc và chung một hạn 5 giây, nên có bao nhiêu gói kẹt thì danh sách cũng chỉ tới chậm chừng đó. Trong hạn đó lời gọi chờ kết nối nối lại thay vì lỗi ngay, để Agent Management vừa khởi động lại không làm người bấm Xoá chờ thêm một phút. Lượt của Detection engine gọi `SyncRulePackages`, dựa vào câu trả lời để làm nốt gói luật đang `removing` và tự xoá gói cần xoá (ticket 23), rồi mới giao những gói còn được hỏi. Lời gọi này cũng chờ kết nối nối lại trong hạn 5 giây.

| Agent Management trả cho `RetirePackage` | Update Service làm |
| --- | --- |
| OK | Xoá nốt (mục 7.2 bước 3) |
| `PACKAGE_IN_USE` | Trở về `state_before`, kiểm toán thất bại |
| `INVALID_ARGUMENT` | Như trên, mã `CATALOG_REJECTED`, thêm log lỗi: gọi lại cũng vô ích |
| Lỗi khác, hoặc quá hạn | Để nguyên `removing`, lượt sau hỏi lại |

Với gói luật đang `removing`, `NEEDED` và `REMOVED` có nghĩa như OK; ba tình trạng kia thì gói trở về với mã `PACKAGE_REMOVE_UNSUPPORTED`, trừ gói hệ thống tự xoá vì bị `REJECTED` và đã có bản mới hơn. Chỉ tính câu trả lời của lời gọi bắt đầu sau khi gói sang `removing`.

**Đánh thức.** `ImporterOptions.Changed` được gọi sau mỗi commit có đổi dòng `package`, và không bao giờ chờ. Mỗi vòng báo có tín hiệu riêng, và nhiều lần gọi gộp thành một lượt. Vòng báo ghi câu trả lời của bên nhận ngoài đường này, nếu không mỗi lượt lại đánh thức lượt kế tiếp.

Lỗi của một gói không chặn gói khác và không chặn `SyncPackages`. Lỗi của `SyncPackages` thì ghi log và chờ lượt sau; không có hàng đợi nào dồn lại, vì lượt sau gửi lại toàn bộ. Bản này chạy một tiến trình.

Quá 5 phút chưa báo được bên nào, tính từ lần báo được gần nhất hoặc từ lúc dịch vụ khởi động, thì trang hiện một dòng cảnh báo. Khoảng này đo bằng đồng hồ của tiến trình, nên chỉnh giờ máy chủ không làm cảnh báo hiện sai. Giờ hiện trên trang lấy từ `package_sync`.

## 9. Hợp đồng

### 9.1 Manifest: `update_package.proto`

Tệp mới `proto/edr/lab/updatepackage/v1/update_package.proto`. Agent và công cụ ký cùng dùng.

```proto
// Manifest của một gói cập nhật (06.20 mục 4): phần được ký của tệp .edrpkg. Agent và
// EDR Server chỉ đọc message này sau khi chữ ký số trên đúng các byte của nó đã đúng.
syntax = "proto3";

package edr.lab.updatepackage.v1;

// Loại gói. Mỗi loại có cặp khoá ký riêng (ADR 0018).
enum PackageKind {
  PACKAGE_KIND_UNSPECIFIED = 0; // Không hợp lệ; gói mang giá trị này bị từ chối.
  PACKAGE_KIND_AGENT = 1; // Phần mềm EDR Agent.
  PACKAGE_KIND_CONTENT = 2; // Bộ nhận diện mã độc.
  PACKAGE_KIND_RULES = 3; // Luật phát hiện; chỉ dùng ở server, không xuống Agent.
}

// Nội dung được ký.
message PackageManifest {
  PackageKind kind = 1; // Phải trùng loại của khoá đã ký.
  string name = 2; // Tên gói luật, ví dụ windows-co-ban. Rỗng ở hai loại kia.
  string title = 3; // Tên gói luật cho người đọc. Rỗng ở hai loại kia.
  string version = 4; // Ba số, ví dụ 1.1.0 hay 2026.112.1. Gắn mãi với một nội dung.
  string min_server_version = 5; // EDR Server cũ hơn số này thì không nhận gói.
  int64 released_at_unix = 6; // Giờ phát hành, giây Unix. Cũng là giờ sửa của tệp trong kho.
  repeated PackageFile files = 7; // Theo đúng thứ tự nội dung nối trong tệp .edrpkg.
}

// Một tệp trong gói.
message PackageFile {
  string name = 1; // Tên một đoạn, không có thư mục.
  uint64 size_bytes = 2; // Cỡ tệp, để tách nội dung và biết khi nào tải đủ.
  bytes sha256 = 3; // 32 byte. Agent dùng để biết tệp nào đã đổi và tệp tải về có đúng không.
}
```

### 9.2 API Gateway ↔ Update Service: `package_admin.proto`

Tệp mới `proto/edr/internal/updateservice/v1/package_admin.proto`.

```proto
// Hợp đồng nội bộ API Gateway ↔ Update Service (06.20 mục 9.2). API Gateway đã kiểm phiên và
// quyền qua Identity & Access; Update Service kiểm lại vai trò và phạm vi của actor.
syntax = "proto3";

package edr.internal.updateservice.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "google/protobuf/timestamp.proto";

service PackageAdminService {
  // ListPackages trả kho gói, lượt tải lên gần đây, khoá đang tin và chỗ trống. Cả ba vai trò.
  // Lỗi: PERMISSION_DENIED khi actor thiếu hoặc sai, UNAVAILABLE khi không đọc được kho.
  rpc ListPackages(ListPackagesRequest) returns (ListPackagesResponse);
  // BeginUpload mở một lượt tải lên. Administrator có phạm vi toàn bộ. Lỗi: INVALID_ARGUMENT
  // (tên tệp hay cỡ sai; quá cỡ thì reason PACKAGE_TOO_LARGE), FAILED_PRECONDITION
  // (PACKAGE_UPLOAD_ACTIVE).
  rpc BeginUpload(BeginUploadRequest) returns (BeginUploadResponse);
  // AppendUpload ghi một phần. Gói bị từ chối vẫn trả OK với state FAILED và error_code. Lỗi:
  // NOT_FOUND, INVALID_ARGUMENT (PACKAGE_PART_SIZE), ABORTED (PACKAGE_UPLOAD_OFFSET, số byte
  // đã nhận nằm ở metadata received_bytes của ErrorInfo), FAILED_PRECONDITION
  // (PACKAGE_UPLOAD_CLOSED, PACKAGE_STORE_FULL), PERMISSION_DENIED khi không phải người bắt đầu.
  rpc AppendUpload(AppendUploadRequest) returns (AppendUploadResponse);
  // GetUpload trả tiến độ một lượt. Administrator có phạm vi toàn bộ. Lỗi: NOT_FOUND.
  rpc GetUpload(GetUploadRequest) returns (GetUploadResponse);
  // CancelUpload huỷ lượt đang nhận. Mọi Administrator có phạm vi toàn bộ. Lỗi: NOT_FOUND,
  // FAILED_PRECONDITION (PACKAGE_UPLOAD_CLOSED: đã kết thúc hoặc đang kiểm).
  rpc CancelUpload(CancelUploadRequest) returns (CancelUploadResponse);
  // RemovePackage xoá một gói Agent hoặc bộ nhận diện, và chờ kết quả tối đa 5 giây. Administrator có
  // phạm vi toàn bộ. Gọi lại khi đang xoá thì chờ tiếp. Lỗi: NOT_FOUND, FAILED_PRECONDITION
  // (PACKAGE_IN_USE, CATALOG_REJECTED, PACKAGE_REMOVE_UNSUPPORTED với gói luật).
  rpc RemovePackage(RemovePackageRequest) returns (RemovePackageResponse);
}

// Loại gói, cùng nghĩa với edr.lab.updatepackage.v1.PackageKind.
enum StoredPackageKind {
  STORED_PACKAGE_KIND_UNSPECIFIED = 0; // Không dùng.
  STORED_PACKAGE_KIND_AGENT = 1; // Gói Agent.
  STORED_PACKAGE_KIND_CONTENT = 2; // Bộ nhận diện mã độc.
  STORED_PACKAGE_KIND_RULES = 3; // Gói luật.
}

// Tình trạng của gói trong kho (mục 7.1). Gói đã xoá không được trả.
enum PackageState {
  PACKAGE_STATE_UNSPECIFIED = 0; // Không dùng.
  PACKAGE_STATE_AVAILABLE = 1; // Dùng được.
  PACKAGE_STATE_MISSING = 2; // Thiếu tệp trong kho.
  PACKAGE_STATE_LOCKED = 3; // Khoá ký đã bị gỡ khỏi server.
  PACKAGE_STATE_REMOVING = 4; // Đang xoá, chờ Agent Management; gói luật thì chờ Detection engine.
}

// Tình trạng của lượt tải lên (mục 6).
enum UploadState {
  UPLOAD_STATE_UNSPECIFIED = 0; // Không dùng.
  UPLOAD_STATE_RECEIVING = 1; // Đang chờ phần kế tiếp.
  UPLOAD_STATE_VERIFYING = 2; // Đang kiểm mã băm. Với gói đã có sẵn mà tệp trong kho hỏng thì trở về RECEIVING.
  UPLOAD_STATE_DONE = 3; // Gói đã ở trong kho.
  UPLOAD_STATE_FAILED = 4; // Bị từ chối; error_code nói vì sao.
  UPLOAD_STATE_CANCELLED = 5; // Có người huỷ.
  UPLOAD_STATE_EXPIRED = 6; // Quá 2 giờ không có phần mới.
}

// Gói đang được Agent Management dùng vào việc gì.
enum PackageUseKind {
  PACKAGE_USE_KIND_UNSPECIFIED = 0; // Việc mà bản này chưa biết.
  PACKAGE_USE_KIND_TARGET = 1; // Phiên bản Agent đích của ít nhất một nhóm.
  PACKAGE_USE_KIND_RELEASED = 2; // Bộ nhận diện đang phát hành.
  PACKAGE_USE_KIND_TRIAL = 3; // Đang thử ở nhóm thử, hoặc đang bị giữ lại chờ quyết.
  PACKAGE_USE_KIND_PREVIOUS = 4; // Bản trước, để quay lại.
}

// Tình trạng gói luật ở Detection engine (mục 8.3).
enum RulePackageReview {
  RULE_PACKAGE_REVIEW_UNSPECIFIED = 0; // Không phải gói luật.
  RULE_PACKAGE_REVIEW_WAITING = 1; // Chưa giao được cho Detection engine.
  RULE_PACKAGE_REVIEW_PENDING = 2; // Đã giao, chờ người xem trước.
  RULE_PACKAGE_REVIEW_REJECTED = 3; // Có luật sai, không dùng được.
  RULE_PACKAGE_REVIEW_APPLIED = 4; // Đang dùng.
}

// Một gói trong kho.
message StoredPackage {
  string package_id = 1; // UUID của lần nhập.
  StoredPackageKind kind = 2; // Loại gói.
  string name = 3; // Tên gói luật; rỗng ở hai loại kia.
  string title = 4; // Tên gói luật cho người đọc.
  string version = 5; // Ba số.
  string min_server_version = 6; // Phiên bản server tối thiểu.
  google.protobuf.Timestamp released_at = 7; // Giờ phát hành ghi trong manifest.
  uint32 file_count = 8; // Số tệp.
  uint64 total_bytes = 9; // Tổng cỡ các tệp.
  string manifest_sha256 = 10; // Mã nội dung, 64 ký tự hex, để đối chiếu với bên phát hành.
  repeated string key_ids = 11; // Mã khoá của các chữ ký số đã kiểm đúng, 16 ký tự hex.
  string imported_by_name = 12; // Người nhập; "Hệ thống" khi nhận lại từ kho.
  google.protobuf.Timestamp imported_at = 13; // Giờ vào kho.
  PackageState state = 14; // Tình trạng trong kho.
  repeated PackageUseKind uses = 15; // Theo lần báo gần nhất; rỗng là không ai dùng.
  RulePackageReview rule_review = 16; // Chỉ có ở gói luật.
  repeated RulePackageProblem rule_problems = 17; // Khi bị từ chối; tối đa 100 dòng và 32 KiB. Đi cùng WAITING là Detection engine không nhận gói.
  uint32 rule_problem_count = 18; // Tổng số luật sai, kể cả phần bị cắt ở trên.
  string remove_error = 19; // Vì sao lần xoá gần nhất không được: PACKAGE_IN_USE, CATALOG_REJECTED hoặc PACKAGE_REMOVE_UNSUPPORTED. Rỗng khi chưa có.
}

// Một luật sai trong gói luật.
message RulePackageProblem {
  string rule_key = 1; // Mã luật trong gói; rỗng là cả gói.
  string code = 2; // Mã lỗi ổn định, Console đổi thành câu.
  string detail = 3; // Chi tiết đã làm sạch, tối đa 200 ký tự.
}

// Một lượt tải lên.
message PackageUpload {
  string upload_id = 1; // UUID.
  string file_name = 2; // Tên tệp người dùng chọn; để nhận ra khi gửi tiếp.
  uint64 size_bytes = 3; // Cỡ cả tệp.
  uint64 received_bytes = 4; // Đã nhận tới đâu; phần kế tiếp bắt đầu ở đây.
  UploadState state = 5; // Tình trạng.
  string error_code = 6; // Mã ở mục 9.5 khi FAILED.
  string error_detail = 7; // Tên tệp sai, phiên bản server cần có… tuỳ mã.
  string created_by = 8; // UUID người bắt đầu; chỉ người này gửi tiếp được.
  string created_by_name = 9; // Tên đăng nhập của người đó.
  google.protobuf.Timestamp created_at = 10; // Giờ bắt đầu.
  google.protobuf.Timestamp updated_at = 11; // Lần nhận gần nhất.
  StoredPackageKind kind = 12; // Biết sau phần đầu tiên.
  string name = 13; // Như trên; chỉ gói luật.
  string version = 14; // Như trên.
  string package_id = 15; // Gói trong kho khi DONE.
  bool already_stored = 16; // Lúc DONE: kho đã có sẵn đúng gói này. received_bytes bằng size_bytes thì server đã nhận trọn gói: tệp trong kho vừa được kiểm lại là tốt, hoặc gói cũ đã được thay bằng bản vừa gửi.
  bool signatures_added = 17; // Đi cùng already_stored: đã thêm chữ ký số mới vào gói trong kho.
  google.protobuf.Timestamp released_at = 18; // Giờ phát hành trong manifest; vắng tới khi phần đầu tiên được kiểm.
  uint32 file_count = 19; // Số tệp trong gói; 0 tới khi phần đầu tiên được kiểm.
}

// Khoá công khai server đang tin cho một loại gói.
message TrustedKeys {
  StoredPackageKind kind = 1; // Loại gói.
  repeated string key_ids = 2; // Rỗng là chưa nhập được gói loại này.
  repeated string rejected_files = 3; // Tệp khoá bị bỏ qua vì hỏng hoặc nằm ở hai loại (mục 5): đường dẫn trong thư mục khoá, ví dụ agent/K2.pem. Chỉ có tên loại là cả thư mục con không đọc được.
}

message ListPackagesRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log với lượt HTTP.
}

message ListPackagesResponse {
  repeated StoredPackage packages = 1; // Mọi gói chưa xoá; theo loại, tên, rồi phiên bản mới trước.
  repeated PackageUpload uploads = 2; // Lượt đang chạy, rồi 10 lượt kết thúc gần nhất. Rỗng khi actor không có packages.write với phạm vi toàn bộ.
  repeated TrustedKeys trusted_keys = 3; // Đủ ba loại.
  uint64 free_bytes = 4; // Chỗ trống của volume.
  uint64 min_free_bytes = 5; // Phải còn trống ít nhất chừng này sau khi nhập.
  google.protobuf.Timestamp catalog_synced_at = 6; // Lần gần nhất Agent Management nhận danh sách; vắng là chưa lần nào.
  google.protobuf.Timestamp rules_synced_at = 7; // Như trên, với Detection engine.
  string server_version = 8; // Để người dùng đối chiếu với min_server_version.
  bool catalog_overdue = 9; // Quá 5 phút chưa báo được Agent Management (mục 8.4).
  bool rules_overdue = 10; // Như trên, với Detection engine.
}

message BeginUploadRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Administrator.
  string request_id = 2; // Nối kiểm toán với lượt HTTP.
  string file_name = 3; // 1 tới 255 ký tự, chỉ để hiện.
  uint64 size_bytes = 4; // Cỡ cả tệp.
}

message BeginUploadResponse {
  PackageUpload upload = 1; // Lượt vừa mở.
  uint32 part_bytes = 2; // Cỡ mỗi phần; phần cuối được nhỏ hơn.
}

message AppendUploadRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người đã bắt đầu lượt.
  string request_id = 2; // Nối kiểm toán với lượt HTTP.
  string upload_id = 3; // Lượt đang nhận.
  uint64 offset = 4; // Vị trí của byte đầu trong cả tệp.
  bytes data = 5; // Đúng part_bytes, trừ phần cuối.
}

message AppendUploadResponse {
  PackageUpload upload = 1; // Sau khi ghi.
}

message GetUploadRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Administrator.
  string request_id = 2; // Nối log với lượt HTTP.
  string upload_id = 3; // Lượt cần xem.
}

message GetUploadResponse {
  PackageUpload upload = 1; // Tiến độ hiện tại.
}

message CancelUploadRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Administrator bất kỳ.
  string request_id = 2; // Nối kiểm toán với lượt HTTP.
  string upload_id = 3; // Lượt cần huỷ.
}

message CancelUploadResponse {
  PackageUpload upload = 1; // Đã CANCELLED.
}

message RemovePackageRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Administrator.
  string request_id = 2; // Nối kiểm toán với lượt HTTP.
  string package_id = 3; // Gói cần xoá.
}

message RemovePackageResponse {
  bool pending = 1; // true: bên nhận chưa trả lời, việc xoá tự làm tiếp.
}
```

`make proto-sync` so khối này từng trường với tệp trong mã.

### 9.3 Update Service → Agent Management: `package_catalog.proto`

Tệp mới `proto/edr/internal/agentmanagement/v1/package_catalog.proto`.

```proto
// Hợp đồng nội bộ Update Service → Agent Management (06.20 mục 8.1, 8.2). Chỉ danh tính
// update-service được gọi.
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "google/protobuf/timestamp.proto";

service PackageCatalogService {
  // SyncPackages thay cả danh mục bằng danh sách gửi tới. Gọi lại nhiều lần vô hại. Lỗi:
  // INVALID_ARGUMENT khi trùng loại và phiên bản hoặc quá 200 gói, UNAVAILABLE.
  rpc SyncPackages(SyncPackagesRequest) returns (SyncPackagesResponse);
  // RetirePackage xin xoá một phiên bản. OK là không ai đang dùng và từ nay không ai chọn được
  // nó nữa; gọi lại vẫn OK. Lỗi: FAILED_PRECONDITION (PACKAGE_IN_USE), INVALID_ARGUMENT,
  // UNAVAILABLE.
  rpc RetirePackage(RetirePackageRequest) returns (RetirePackageResponse);
}

// Loại gói mà Agent tải. Gói luật không vào danh mục này.
enum CatalogPackageKind {
  CATALOG_PACKAGE_KIND_UNSPECIFIED = 0; // Không hợp lệ.
  CATALOG_PACKAGE_KIND_AGENT = 1; // Gói Agent.
  CATALOG_PACKAGE_KIND_CONTENT = 2; // Bộ nhận diện mã độc.
}

// Gói đang được dùng vào việc gì.
enum CatalogPackageUse {
  CATALOG_PACKAGE_USE_UNSPECIFIED = 0; // Không dùng.
  CATALOG_PACKAGE_USE_TARGET = 1; // Phiên bản Agent đích của ít nhất một nhóm.
  CATALOG_PACKAGE_USE_RELEASED = 2; // Bộ nhận diện đang phát hành.
  CATALOG_PACKAGE_USE_TRIAL = 3; // Đang thử hoặc đang bị giữ lại.
  CATALOG_PACKAGE_USE_PREVIOUS = 4; // Bản trước.
}

// Một gói dùng được trong kho.
message CatalogPackage {
  CatalogPackageKind kind = 1; // Loại gói; cùng version tạo thành khoá.
  string version = 2; // Ba số.
  bytes manifest_sha256 = 3; // Mã nội dung, 32 byte; Agent Management gửi kèm xuống Agent.
  uint64 total_bytes = 4; // Tổng cỡ, để Console ước lượng lượng tải.
  google.protobuf.Timestamp released_at = 5; // Giờ phát hành.
  google.protobuf.Timestamp imported_at = 6; // Giờ vào kho; phần bộ nhận diện dùng để cập nhật mốc của lời nhắc 7 ngày (Q28).
}

message SyncPackagesRequest {
  repeated CatalogPackage packages = 1; // Toàn bộ gói dùng được. Rỗng là kho không có gói nào.
}

message SyncPackagesResponse {
  repeated CatalogPackageStatus statuses = 1; // Một phần tử cho mỗi gói đã gửi, và cho mỗi phiên bản đang được dùng mà không có trong danh sách (gói thiếu tệp hay bị khoá). Tối đa 400.
}

message CatalogPackageStatus {
  CatalogPackageKind kind = 1; // Loại gói.
  string version = 2; // Như trên.
  repeated CatalogPackageUse uses = 3; // Rỗng là không ai dùng.
  bool superseded = 4; // Bộ nhận diện từng phát hành mà nay không còn ai cần: được tự xoá.
}

message RetirePackageRequest {
  CatalogPackageKind kind = 1; // Gói cần xoá.
  string version = 2; // Như trên.
}

message RetirePackageResponse {}
```

### 9.4 Update Service → Detection engine: `rule_package.proto`

Tệp mới `proto/edr/internal/detectionengine/v1/rule_package.proto`.

```proto
// Hợp đồng nội bộ Update Service → Detection engine về gói luật (06.20 mục 8.3). Chỉ danh tính
// update-service được gọi.
syntax = "proto3";

package edr.internal.detectionengine.v1;

import "google/protobuf/timestamp.proto";

service RulePackageService {
  // SyncRulePackages gửi mọi gói luật còn trong kho và nhận tình trạng của chúng. Lỗi:
  // INVALID_ARGUMENT khi trùng tên và phiên bản hoặc quá 200 gói, UNAVAILABLE.
  rpc SyncRulePackages(SyncRulePackagesRequest) returns (SyncRulePackagesResponse);
  // PutRulePackage giao trọn nội dung một gói. Gói có luật sai vẫn trả OK với tình trạng REJECTED.
  // Gửi lại cùng gói cho cùng kết quả. Lỗi: INVALID_ARGUMENT, UNAVAILABLE.
  rpc PutRulePackage(PutRulePackageRequest) returns (PutRulePackageResponse);
}

// Tình trạng của gói luật ở Detection engine.
enum RulePackageState {
  RULE_PACKAGE_STATE_UNSPECIFIED = 0; // Không dùng.
  RULE_PACKAGE_STATE_NEEDED = 1; // Chưa có nội dung, hãy gửi.
  RULE_PACKAGE_STATE_PENDING_REVIEW = 2; // Đã kiểm mọi luật, chờ người xem trước và áp dụng.
  RULE_PACKAGE_STATE_REJECTED = 3; // Có luật sai; không áp dụng được.
  RULE_PACKAGE_STATE_APPLIED = 4; // Đang dùng.
  RULE_PACKAGE_STATE_REMOVED = 5; // Lần nhập này đã bị gỡ, hoặc đã bị bản mới hơn thay (mục 8.3); Update Service xoá khỏi kho.
}

message RulePackageRef {
  string package_id = 1; // UUID của lần nhập; chỉ dùng để biết lần nhập nào đã bị gỡ. Detection engine lưu mã mới nhất.
  string name = 2; // Tên gói. Tên, phiên bản và mã nội dung cùng định danh một gói.
  string version = 3; // Ba số.
  bytes manifest_sha256 = 4; // Mã nội dung, 32 byte.
  repeated string key_ids = 5; // Mã khoá của các chữ ký số đã kiểm đúng; Detection engine lưu cùng gói.
}

message SyncRulePackagesRequest {
  repeated RulePackageRef packages = 1; // Mọi gói luật còn trong kho.
  repeated string trusted_key_ids = 2; // Mọi khoá gói luật đang tin. Detection engine lưu lại, và chặn áp dụng gói không có key_ids nào ở đây, kể cả gói đã rời kho.
}

message SyncRulePackagesResponse {
  repeated RulePackageStatus statuses = 1; // Một phần tử cho mỗi gói đã gửi.
}

message RulePackageStatus {
  string package_id = 1; // Gói đang nói tới.
  RulePackageState state = 2; // Tình trạng.
  repeated RuleProblem problems = 3; // Khi REJECTED; tối đa 100 dòng và 32 KiB.
  uint32 problem_count = 4; // Tổng số luật sai, kể cả phần bị cắt.
}

message RuleProblem {
  string rule_key = 1; // Mã luật trong gói; rỗng là cả gói.
  string code = 2; // Mã lỗi ổn định.
  string detail = 3; // Tối đa 200 ký tự.
}

message PutRulePackageRequest {
  RulePackageRef package = 1; // Gói đang giao.
  string title = 2; // Tên cho người đọc.
  google.protobuf.Timestamp released_at = 3; // Giờ phát hành.
  string imported_by = 4; // UUID người nhập; rỗng khi nhận lại từ kho.
  string imported_by_name = 5; // Tên người nhập.
  bytes rules_json = 6; // Nguyên tệp rules.json, tối đa 20 MiB.
}

message PutRulePackageResponse {
  RulePackageStatus status = 1; // Kết quả kiểm.
}
```

Hai bên nhận thêm `update-service` vào danh sách client của mTLS và vào bảng quyền gọi RPC, chỉ cho các RPC trên. Detection engine nâng trần nhận thông điệp từ 17 MiB lên 21 MiB.

### 9.5 REST

| Tuyến | Quyền | Trả | Lỗi riêng |
| --- | --- | --- | --- |
| `GET /api/v1/packages` | `packages.read` | Kho, lượt gần đây, khoá đang tin, chỗ trống | — |
| `POST /api/v1/package-uploads` (`{file_name, size_bytes}`) | `packages.write` | 201 `{upload, part_bytes}` | 400 khi tên tệp hay cỡ sai, 409 `PACKAGE_UPLOAD_ACTIVE`, 413 `PACKAGE_TOO_LARGE` khi quá cỡ lớn nhất của mọi loại |
| `PUT /api/v1/package-uploads/{upload_id}/content?offset=N` | `packages.write` | `{upload}` | 400 `PACKAGE_PART_SIZE` khi phần không đúng cỡ, 403 khi không phải người bắt đầu, 404, 409 `PACKAGE_UPLOAD_OFFSET` (kèm `received_bytes`), `PACKAGE_UPLOAD_CLOSED`, `PACKAGE_STORE_FULL`, 413, 429 `PACKAGE_UPLOAD_BUSY` |
| `GET /api/v1/package-uploads/{upload_id}` | `packages.write` | `{upload}` | 404 |
| `POST /api/v1/package-uploads/{upload_id}/cancel` | `packages.write` | `{upload}` | 404, 409 `PACKAGE_UPLOAD_CLOSED` |
| `DELETE /api/v1/packages/{package_id}` | `packages.write` | 204, hoặc 202 khi còn chờ Agent Management hay Detection engine | 404, 409 `PACKAGE_IN_USE`, `CATALOG_REJECTED`, `PACKAGE_REMOVE_UNSUPPORTED` |

`PUT …/content` nhận `application/octet-stream`, trần 4 MiB. Update Service đặt trần nhận 4 MiB cộng 64 KiB, vì mặc định của gRPC là đúng 4 MiB và không còn chỗ cho phần vỏ. API Gateway cho một phần chạy mỗi lúc, phần thứ hai nhận 429 trước khi đọc thân. Hạn RPC là 20 giây cho một phần, 8 giây cho `DELETE` (Update Service tự trả lời sau 5 giây), và như các dịch vụ khác cho phần còn lại.

Update Service không trả lời thì mọi tuyến trên trả 503, các trang khác vẫn chạy.

`GET /packages` có các trường sau cho việc xoá, việc báo danh sách và gói luật:

| Trường | Ở đâu | Nghĩa |
| --- | --- | --- |
| `uses` | Mỗi gói | Đang được dùng vào việc gì: `target`, `released`, `trial`, `previous`, hoặc `unknown` khi Agent Management trả một việc mà bản này chưa biết. Rỗng là không ai dùng; gói luật luôn rỗng |
| `remove_error` | Mỗi gói | Mã lý do lần xoá gần nhất không được, rỗng khi không có. Bấm Xoá lại thì mã cũ mất |
| `catalog_synced_at` | Kho | Giờ Agent Management nhận danh sách gần nhất; `null` khi chưa lần nào |
| `catalog_overdue` | Kho | Đã quá 5 phút chưa báo được (mục 8.4) |
| `rule_review` | Mỗi gói | Gói luật đang ở đâu bên Detection engine: `waiting`, `pending`, `rejected`, `applied`. Rỗng ở hai loại kia |
| `rule_problems`, `rule_problem_count` | Mỗi gói | Các luật sai `{rule_key, code, detail}`, đã cắt như mục 8.3, và tổng số luật sai |
| `rules_synced_at`, `rules_overdue` | Kho | Như hai trường `catalog_*`, với Detection engine |

202 của `DELETE` có thân `{"state":"removing"}`. Tuyến này không nhận tham số nào.

Mã từ chối gói, ở `error_code` của lượt:

| Mã | Console ghi |
| --- | --- |
| `PACKAGE_FORMAT` | Tệp này không phải gói cập nhật, hoặc bị hỏng ở phần đầu |
| `PACKAGE_SIGNATURE` | Không khoá nào server tin đã ký gói này |
| `PACKAGE_WRONG_KEY` | Gói ký bằng khoá của loại gói khác |
| `PACKAGE_MANIFEST` | Thông tin trong gói không hợp lệ, kèm trường sai |
| `PACKAGE_SIZE_MISMATCH` | Cỡ tệp không khớp thông tin trong gói, tệp có thể bị cắt |
| `PACKAGE_TOO_LARGE` | Gói vượt cỡ cho phép của loại này |
| `PACKAGE_SERVER_TOO_OLD` | Gói cần EDR Server từ phiên bản X, server đang là Y. Hãy nâng cấp server trước |
| `PACKAGE_VERSION_REUSED` | Phiên bản này đã dùng cho một nội dung khác. Bên phát hành cần đặt số phiên bản mới |
| `PACKAGE_NOT_NEWER` | Gói luật phải mới hơn phiên bản đã nhập |
| `PACKAGE_LIMIT` | Kho đã đủ số gói loại này. Xoá bớt rồi nhập lại. Với gói luật: gỡ bớt gói ở trang Luật |
| `PACKAGE_SIGNATURE_LIMIT` | Gói đã có đủ 4 chữ ký số của các khoá đang tin, không thêm được nữa |
| `PACKAGE_REMOVING` | Phiên bản này đang được xoá. Thử lại sau ít phút |
| `PACKAGE_HASH_MISMATCH` | Tệp X trong gói không đúng mã băm |
| `PACKAGE_STORE_FAILED` | Server không ghi được vào kho gói |

### 9.6 Tải gói trên cổng Agent

`packagecontract` thêm `/pkg/content/{version}/{file}` cạnh `/pkg/agent/{version}/{file}`, cùng điều kiện chứng chỉ, danh sách thu hồi, `Range` và mã trả ở 06.1. Tên tệp `package.manifest` là phần đầu của gói. Gateway không có tuyến cho gói luật.

Mọi thứ khác dưới `/pkg/` nhận 404, không phân biệt lý do: loại gói không có tuyến, phiên bản không đúng dạng ba số (`01.1.0` cũng vậy, để mỗi gói có đúng một URL), thư mục, liên kết mềm, và đường dẫn chưa gọn (`..`, `//`). Loại cuối `http.ServeMux` vốn trả lời bằng một chuyển hướng; Gateway chặn trước đó.

Gói bị khoá hay bị xoá giữa lúc một Agent đang tải tệp nào thì tệp đó vẫn tải xong, vì Gateway giữ tệp đang mở; request sau nhận 404.

Gateway bản cũ trả 404 cho `/pkg/content/…`, nên nâng cấp Gateway trước khi phát hành bộ nhận diện.

## 10. Quyền và kiểm toán

| Quyền | Vai trò | Gồm |
| --- | --- | --- |
| `packages.read` | Cả ba | Danh sách gói, tình trạng, mã khoá, chỗ trống. Không có lượt tải lên |
| `packages.write` | Administrator, cần phạm vi toàn bộ nhóm | Nhập, gửi tiếp, huỷ, xoá |

Phạm vi kiểm ở Update Service như `integrations.write` ([06.22 mục 10](22-integration-service.md#10-quyền-và-kiểm-toán)). Kho không gắn với nhóm nào, và trang chỉ ghi "đang dùng" chứ không nêu tên nhóm, nên `packages.read` không cần lọc theo phạm vi.

| Hành động kiểm toán | Khi nào |
| --- | --- |
| `package.import` | Gói vào kho, gói đã có sẵn (`already_stored`, `signatures_added`), bị từ chối (kèm mã lý do), hoặc quá 2 giờ (`UPLOAD_EXPIRED`) |
| `package.upload_cancel` | Huỷ lượt |
| `package.remove` | Đã xoá, hoặc không xoá được (kèm mã lý do) |
| `package.adopt`, `package.missing`, `package.recover`, `package.lock`, `package.unlock` | Hệ thống tự làm khi soát kho; `package.recover` là gói thiếu tệp nay đủ lại |

Chi tiết gồm loại, tên, phiên bản, mã nội dung, mã khoá, tên tệp, cỡ. Đối tượng của bản ghi là gói (`package`, ID là `package_id`) khi gói ở trong kho, và là lượt tải lên (`package_upload`, ID là `upload_id`) khi bị từ chối hay bị huỷ, vì lúc đó chưa có gói nào. Từng phần gửi lên không có bản ghi riêng. Thiếu quyền thì Identity & Access ghi như mọi tuyến khác; đủ quyền mà thiếu phạm vi toàn bộ thì chính Update Service ghi, hành động của việc bị từ chối kèm mã `FORBIDDEN`, như Agent Management.

Gói vào kho và gói bị xoá có thể xong sau khi yêu cầu HTTP đã kết thúc. Vì vậy mã yêu cầu, người làm và IP của họ được lưu ở dòng của lượt và của gói.

## 11. Dữ liệu

### 11.1 Update Service

Bảng `package` nằm ở migration `00001_goi_cap_nhat.sql` (ticket 03). `package_upload` thêm ở ticket 04, `package_sync` ở ticket 07, mỗi bảng một migration kế tiếp cùng dòng `GRANT` của nó: migration đã vào `main` thì không sửa được nữa, nên bảng chỉ vào cùng mã đọc và ghi nó. Ba thứ `audit_events`, `audit_outbox` và hàm `audit_enqueue` chép nguyên khối kiểm toán của `internal/integrationservice/migrations/00001_tich_hop.sql`, đổi tên role.

```sql
-- Một dòng cho mỗi lần nhập. Dòng đã xoá giữ lại để biết phiên bản nào đã dùng cho nội dung nào.
CREATE TABLE package (
  package_id         uuid PRIMARY KEY, -- Sinh ở mỗi lần nhập, cũng là tên thư mục trong .locked và .trash. Agent Management không biết mã này.
  kind               text NOT NULL CHECK (kind IN ('agent', 'content', 'rules')), -- Loại gói, cũng là tên thư mục trong kho.
  name               text NOT NULL, -- Tên gói luật; rỗng ở hai loại kia.
  title              text NOT NULL, -- Tên gói luật cho người đọc; rỗng ở hai loại kia.
  version            text NOT NULL CHECK (version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Ba số.
  manifest_sha256    bytea NOT NULL CHECK (octet_length(manifest_sha256) = 32), -- Mã nội dung.
  key_ids            text[] NOT NULL CHECK (cardinality(key_ids) BETWEEN 1 AND 4), -- Mã khoá của các chữ ký số đã kiểm đúng. Giữ cả khi khoá bị gỡ, để biết gói cần khoá nào khi mất package.manifest.
  min_server_version text NOT NULL, -- Để hiện trên trang.
  released_at        timestamptz NOT NULL, -- Giờ phát hành trong manifest.
  file_count         integer NOT NULL CHECK (file_count BETWEEN 1 AND 1000),
  total_bytes        bigint NOT NULL CHECK (total_bytes > 0), -- Tổng cỡ các tệp, không tính phần đầu.
  file_name          text NOT NULL, -- Tên tệp người dùng chọn; rỗng khi nhận lại từ kho.
  imported_by        uuid, -- NULL: dịch vụ nhận lại từ kho.
  imported_by_name   text NOT NULL, -- Tên lúc nhập, để trang không phải hỏi Identity & Access.
  imported_at        timestamptz NOT NULL, -- Giờ Update Service lúc vào kho.
  state              text NOT NULL CHECK (state IN ('available', 'missing', 'locked', 'removing', 'removed')),
  state_before       text CHECK (state_before IN ('available', 'missing', 'locked')), -- Trạng thái trở về khi không xoá được.
  removed_by         uuid, -- Người bấm Xoá, hoặc người nhập bản thay nó; NULL khi hệ thống tự xoá.
  removed_by_ip      inet, -- IP của người đó, cho kiểm toán ghi sau khi yêu cầu HTTP đã xong.
  remove_request_id  uuid, -- Nối kiểm toán của việc xoá với lượt HTTP, kể cả khi làm nốt sau khởi động lại.
  remove_error       text CHECK (remove_error IN ('PACKAGE_IN_USE', 'CATALOG_REJECTED', 'PACKAGE_REMOVE_UNSUPPORTED')), -- Vì sao lần xoá gần nhất không được; bấm Xoá lại thì về NULL.
  uses               text[] NOT NULL DEFAULT '{}', -- Agent Management đang dùng vào việc gì, theo lần báo gần nhất.
  was_used           boolean NOT NULL DEFAULT false, -- Lần nhập này từng được báo là đang dùng; chưa từng thì không tự xoá.
  superseded_since   timestamptz, -- Bộ nhận diện bị thay thế liên tục từ lúc nào; đủ 1 giờ thì tự xoá.
  rule_review        text CHECK (rule_review IN ('waiting', 'pending', 'rejected', 'applied')), -- Chỉ có ở gói luật.
  rule_problems      jsonb, -- Các luật sai khi bị từ chối, đã cắt ở 100 dòng và 32 KiB. Có khi rule_review là waiting nếu Detection engine không nhận gói.
  rule_problem_count integer NOT NULL DEFAULT 0, -- Tổng số luật sai trước khi cắt.
  CHECK ((kind = 'rules') = (name <> '')),
  CHECK ((kind = 'rules') = (rule_review IS NOT NULL)),
  CHECK ((state = 'removing') = (state_before IS NOT NULL)),
  CHECK (state NOT IN ('removing', 'removed') OR remove_request_id IS NOT NULL)
);
-- Mỗi phiên bản nhiều nhất một gói đang sống, vì nó là tên thư mục trong kho.
CREATE UNIQUE INDEX package_live ON package (kind, name, version) WHERE state <> 'removed';
CREATE INDEX package_version_seen ON package (kind, name, version); -- Tìm cả bản đã xoá (Đ4).

-- Một lượt tải lên.
CREATE TABLE package_upload (
  upload_id       uuid PRIMARY KEY, -- Cũng là tên thư mục trong .staging.
  file_name       text NOT NULL CHECK (char_length(file_name) BETWEEN 1 AND 255), -- Chỉ để hiện và nhận ra khi gửi tiếp.
  size_bytes      bigint NOT NULL CHECK (size_bytes BETWEEN 1 AND 1074004341), -- 1 GiB cộng phần đầu dài nhất.
  received_bytes  bigint NOT NULL DEFAULT 0, -- Phần kế tiếp bắt đầu ở đây.
  state           text NOT NULL CHECK (state IN ('receiving', 'verifying', 'done', 'failed', 'cancelled', 'expired')),
  kind            text CHECK (kind IN ('agent', 'content', 'rules')), -- Sáu cột này có sau khi chữ ký số và manifest ở phần đầu tiên đã kiểm đúng.
  name            text,
  version         text,
  manifest_sha256 bytea CHECK (octet_length(manifest_sha256) = 32),
  released_at     timestamptz, -- Để trang hiện giờ phát hành khi còn đang gửi.
  file_count      integer,
  package_id      uuid REFERENCES package(package_id), -- Gói trong kho khi done.
  already_stored  boolean NOT NULL DEFAULT false, -- Đang verifying: băm lại tệp trong kho thay vì .staging. Khi done: kho đã có sẵn đúng gói này.
  signatures_added boolean NOT NULL DEFAULT false, -- Gói có sẵn được thêm chữ ký số mới.
  error_code      text, -- Mã ở mục 9.5 khi failed.
  error_detail    text NOT NULL DEFAULT '', -- Tên tệp sai, phiên bản cần có…
  created_by      uuid NOT NULL, -- Chỉ người này gửi tiếp được.
  created_by_name text NOT NULL,
  created_by_ip   inet, -- IP của người đó, cho kiểm toán ghi lúc gói vào kho.
  request_id      uuid NOT NULL, -- Yêu cầu HTTP đã mở lượt; nối kiểm toán.
  created_at      timestamptz NOT NULL, -- Giờ Update Service, như mọi mốc của bảng này.
  updated_at      timestamptz NOT NULL, -- Lần nhận gần nhất; quá 2 giờ thì hết hạn.
  CHECK (received_bytes BETWEEN 0 AND size_bytes),
  CHECK (state <> 'verifying' OR received_bytes = size_bytes OR already_stored), -- Kiểm lại gói đã có thì không cần nhận đủ.
  CHECK ((state = 'failed') = (error_code IS NOT NULL)),
  CHECK ((state = 'done') = (package_id IS NOT NULL)),
  CHECK (state <> 'done' OR received_bytes = size_bytes OR already_stored), -- Không gói nào vào kho khi chưa nhận đủ.
  CHECK (already_stored OR NOT signatures_added)
);
-- Cả hệ thống mỗi lúc một lượt (Đ3); lượt thứ hai vi phạm index này và nhận PACKAGE_UPLOAD_ACTIVE.
CREATE UNIQUE INDEX package_upload_one_active ON package_upload ((true)) WHERE state IN ('receiving', 'verifying');
CREATE INDEX package_upload_recent ON package_upload (created_at DESC); -- 10 lượt gần nhất trên trang.

-- Lần gần nhất báo được cho từng bên nhận. Thêm sẵn hai dòng để vòng báo chỉ cần UPDATE.
CREATE TABLE package_sync (
  receiver  text PRIMARY KEY CHECK (receiver IN ('agent_management', 'detection_engine')),
  synced_at timestamptz -- NULL: chưa lần nào.
);
INSERT INTO package_sync (receiver) VALUES ('agent_management'), ('detection_engine');

GRANT SELECT, INSERT, UPDATE ON package TO update_service_runtime; -- Không DELETE: dòng đã xoá giữ mãi.
GRANT SELECT, INSERT, UPDATE, DELETE ON package_upload TO update_service_runtime;
GRANT SELECT, UPDATE (synced_at) ON package_sync TO update_service_runtime;
```

Lượt đã kết thúc quá 30 ngày thì lượt soát kho xoá dòng; bằng chứng lâu dài nằm ở kiểm toán. Role runtime có `idle_in_transaction_session_timeout = 30s` như Agent Management: máy mất điện khi đang giữ khoá kho thì khoá tự nhả sau 30 giây.

### 11.2 Agent Management

Migration kế tiếp của Agent Management, `danh_muc_goi.sql`. Chỉ thêm bảng, không đụng bảng đang có.

```sql
-- Danh mục gói Agent và bộ nhận diện dùng được: đúng bằng danh sách Update Service gửi gần nhất.
CREATE TABLE package_catalog (
  kind            text NOT NULL CHECK (kind IN ('agent', 'content')), -- Loại gói mà Agent tải.
  version         text NOT NULL CHECK (version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Ba số.
  manifest_sha256 bytea NOT NULL CHECK (octet_length(manifest_sha256) = 32), -- Gửi kèm xuống Agent để đối chiếu.
  total_bytes     bigint NOT NULL CHECK (total_bytes > 0), -- Để Console ước lượng lượng tải.
  released_at     timestamptz NOT NULL, -- Giờ phát hành.
  imported_at     timestamptz NOT NULL, -- Giờ vào kho lần đầu của đúng nội dung này; phần bộ nhận diện dùng để cập nhật mốc của lời nhắc 7 ngày.
  PRIMARY KEY (kind, version) -- Mỗi phiên bản một gói chọn được.
);

GRANT SELECT, INSERT, UPDATE, DELETE ON package_catalog TO agent_management_runtime;
```

## 12. Trang Gói cập nhật

Mục mới **Gói cập nhật** ở menu, đường dẫn `/packages`, cả ba vai trò thấy.

| Phần | Nội dung |
| --- | --- |
| Đầu trang | Phiên bản EDR Server, chỗ trống của kho, số gói trên trần của từng loại ("Gói Agent 10/10, hãy xoá bớt trước khi nhập"), nút **Nhập gói** (chỉ `packages.write`) |
| Lượt đang chạy | Tên tệp, thanh tiến độ theo byte, thông tin gói sau phần đầu tiên, nút **Huỷ**. Đang kiểm mã băm thì ghi "Đang kiểm" |
| Lượt dở | "Còn dở ở 40%, do bạn bắt đầu lúc 09:10. Chọn lại đúng tệp để gửi tiếp". Của người khác thì ghi tên người đó và chỉ có nút **Huỷ** |
| Gói Agent, Bộ nhận diện, Gói luật | Ba bảng: phiên bản, giờ phát hành, cỡ, người nhập, giờ nhập, tình trạng, cột "Đang dùng" (Phiên bản đích, Đang phát hành, Đang thử, Bản trước), và cột "Thao tác" với nút **Xem** và **Xoá** (chỉ Administrator). Gói luật không có cột "Đang dùng"; bảng của nó thêm tên và tình trạng ở Detection engine, và chỉ có nút Xoá khi còn chờ Detection engine (ticket 22, 23) |
| Chi tiết một dòng | Mã nội dung, mã khoá (gói bị khoá mà có mã khoá đang tin thì ghi "tệp trong kho thiếu chữ ký số này, hãy nhập lại"), số tệp, phiên bản server tối thiểu, danh sách luật sai nếu có |
| Lượt gần đây | 10 lượt kết thúc gần nhất, kèm lý do bị từ chối. Chỉ Administrator |

- **Trống:** Administrator thấy "Chưa có gói nào. Bấm Nhập gói rồi chọn tệp .edrpkg do bên phát hành ký." Hai vai trò kia thấy "Chưa có gói nào. Chỉ Administrator nhập được gói do bên phát hành ký."
- **Administrator bị giới hạn nhóm** vẫn thấy nút Nhập gói, vì Console không biết phạm vi của tài khoản. Bấm vào thì server từ chối và trang ghi lý do.
- **Lượt do tab khác hay người khác gửi:** trang tự đọc lại mỗi 5 giây, mỗi giây khi server đang kiểm, tới khi lượt đó kết thúc.
- **Rời trang khi đang gửi:** việc gửi dừng, lượt thành lượt dở. Đóng tab thì trình duyệt hỏi lại trước.
- **Không còn khoá nào:** "Server không đọc được khoá công khai nào nên đã khoá mọi gói. Kiểm tra thư mục khoá trên máy chủ rồi khởi động lại Update Service". Kho còn trống thì ghi "nên chưa nhập được gói nào", vì chưa có gói nào để khoá.
- **Loại chưa có khoá:** một dòng ở đầu bảng của loại đó, ghi tên thư mục người vận hành cần đặt khoá vào.
- **Có tệp khoá bị bỏ qua:** "Không dùng được tệp khoá `agent/K2.pem`. Xem log của Update Service".
- **Chưa báo được quá 5 phút:** "Agent Management chưa nhận danh sách gói từ 10:05 12/1/27. Gói mới nhập chưa chọn được." Chưa báo được lần nào thì "từ …" thay bằng "lần nào". Với Detection engine: "Detection engine chưa nhận danh sách gói luật từ 10:05 12/1/27. Gói luật mới nhập chưa xem trước được."
- **Gói luật đang chờ giao:** trang tự đọc lại mỗi 5 giây để thấy lúc gói tới nơi; đã quá 5 phút chưa báo được thì 30 giây một lần.
- **Lỗi tải trang:** như các trang khác, có nút Thử lại.
- **Thanh điều hướng:** Administrator có 13 mục. Từ 640px trở lên, thanh của vai trò này bỏ icon cạnh chữ; chữ hiệu "EDR" ẩn ở màn hẹp hơn 1400px (trình đọc màn hình vẫn đọc được) và tên vai trò hiện từ 1500px. Hai vai trò kia giữ như cũ. Trang Báo cáo thêm mục thứ 14 thì cách này không còn đủ chỗ ở 1280px, phải gom nhóm mục.
- **Xoá:** hộp xác nhận nêu loại, phiên bản, số byte lấy lại được và câu "Muốn dùng lại phải nhập lại tệp". Bị từ chối thì hộp giữ nguyên và ghi lý do. Bên nhận chưa trả lời thì hộp đóng, dòng ghi "Đang xoá, chờ Agent Management" (với gói luật là "chờ Detection engine"), và trang tự đọc lại mỗi 5 giây. Về sau mới bị từ chối thì dòng ghi "Lần xoá gần nhất không được: gói đang được dùng."
- **Mất liên lạc lúc bấm Xoá:** trang không nói là chưa xoá, vì server có thể đã nhận yêu cầu: "Mất liên lạc với EDR Server nên chưa biết gói đã được xoá chưa." Bấm lại là an toàn; gói đã xoá xong thì trang ghi "không còn trong kho".
- Một phần gửi hỏng vì mạng, 429 hay 503 thì Console tự gửi lại sau 1, 2, 4, 8, 16, 30 giây, rồi dừng và hiện nút **Gửi tiếp**. Tổng hơn 60 giây, đủ để API Gateway nhả một phần bị đứt giữa chừng (30 giây).
- Tiến độ đọc được bằng trình đọc màn hình: `role="progressbar"` kèm phần trăm, và thông báo khi xong hoặc lỗi.

## 13. Hành vi khi lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy |
| --- | --- | --- |
| Update Service dừng | Agent vẫn tải gói; đặt đích vẫn được; không nhập, không xoá được | Trang Gói cập nhật báo tạm thời không dùng được |
| PostgreSQL dừng | `/readyz` báo 503. Lượt đang kiểm thì chờ | Như trên |
| Redpanda dừng | Bản sao kiểm toán nằm chờ trong database | Không thấy gì |
| Agent Management dừng | Nhập vẫn được. Gói đang xoá đứng chờ và Agent vẫn tải được nó; Agent Management chạy lại thì tự xoá nốt, hoặc trở về nếu đang có nhóm dùng | "Đang xoá, chờ Agent Management"; quá 5 phút thì có dòng cảnh báo |
| Detection engine dừng | Gói luật chờ, các loại khác không ảnh hưởng | "Đang chờ Detection engine" |
| Identity & Access dừng | Không yêu cầu nào qua được; lượt dở còn nguyên | Trang báo lỗi như mọi trang |
| Đĩa đầy giữa lúc gửi | Phần đó không được ghi nhận, lượt còn nguyên | "Kho gói hết chỗ", dọn xong thì gửi tiếp |
| Khôi phục database lúc khoá chưa gắn lại đủ | Gói không khoá nào tin được giữ trong `.locked`, không xoá | Đặt lại khoá rồi khởi động thì gói trở về |
| Volume mất hoặc trống | Trong một phút, lượt soát ghi `missing` cho mọi gói; Agent Management ngừng giao | "Thiếu tệp, hãy nhập lại"; nhập lại đúng tệp cũ, hoặc gắn lại volume, thì trở lại như trước |
| Tệp trong kho hỏng, không đọc được, hay bị tráo mà cỡ không đổi | Lượt soát không thấy; Agent từ chối và báo lỗi (06.21) | Nhập lại đúng tệp cũ: server băm lại kho, thấy sai và thay, kể cả khi bản đó đang là đích |
| Tệp khoá công khai hỏng | Bỏ qua tệp đó, các khoá khác vẫn dùng. Gói chỉ ký bằng khoá đó bị khoá lại | Trang ghi tên tệp bị bỏ qua |
| Gỡ khoá lộ nhưng Update Service không chạy lại được | Gói giả vẫn được phát cho tới khi dịch vụ chạy | Trang không mở được, chưa thấy "Khoá đã gỡ". Dời tay thư mục của gói khỏi volume thì Agent tải nhận 404 ngay (mục 7.3) |
| Khôi phục database Update Service về trước khi nhập gói | Thư mục còn, không có dòng: kiểm lại rồi nhận lại. Danh mục ở Agent Management không đổi, vì cùng phiên bản và nội dung | Người nhập ghi "Hệ thống". Gói hiện lại sau một phút, cộng thời gian băm |
| Khôi phục database Update Service về trước khi xoá gói | Dòng trở lại nhưng tệp đã mất: `missing`, không vào danh mục | "Thiếu tệp". Xoá lại, hoặc nhập lại tệp cũ. Gói luật thì bản cũ tự rời kho khi bản mới hơn đang áp dụng |
| Bản sao lưu chụp đúng lúc một gói đang xoá, về sau gói đó được nhập lại, rồi khôi phục | Việc xoá cũ được làm nốt, nếu không nhóm nào dùng gói | Phải nhập lại lần nữa |
| Khôi phục database Update Service khi có phiên bản được nhập rồi xoá sau lúc sao lưu | Server không còn nhớ phiên bản đó, nên không chặn được một nội dung khác dùng lại số ấy (Đ4) | Không thấy gì. Bên phát hành vẫn không được dùng lại số phiên bản |
| Khôi phục database Agent Management | Danh sách kế tiếp khớp lại sau nhiều nhất 60 giây | Trong khoảng đó có thể chọn được một gói đã xoá; sau đó Console báo phiên bản đích không còn trong kho |
| Trong kho có thư mục hỏng hay lạ, không thuộc gói nào | Không tự xoá, không chặn việc nhập gói cùng phiên bản | Console không hiện gì; log và số đo `edr_update_unowned_dirs` báo cho người vận hành |
| Khôi phục database Detection engine | Nó trả `NEEDED` cho gói nó chưa có, Update Service giao lại | Gói áp dụng sau lúc sao lưu trở về "Chờ xem trước". Không bản nào bị tự xoá trong lúc này |
| Volume khôi phục về bản cũ hơn, kể cả chép vào khi dịch vụ đang chạy | Thư mục đang chép dở được để yên tới khi đủ tệp. Gói đã xoá mà tệp hiện lại thì được nhận lại; gói mới thiếu tệp thì `missing` | Xoá lại, hoặc nhập lại. Gói luật như dòng khôi phục database ở trên |

## 14. Cấu hình, số đo, triển khai

| Biến | Mặc định | Ý nghĩa |
| --- | --- | --- |
| `EDR_UPDATE_SERVICE_DATABASE_URL` | bắt buộc | Kết nối bằng role runtime |
| `EDR_UPDATE_SERVICE_KAFKA_BROKERS` | bắt buộc | Gửi bản sao kiểm toán |
| `EDR_UPDATE_SERVICE_GRPC_ADDR` | `:8080` | Cổng cho API Gateway |
| `EDR_UPDATE_SERVICE_INTERNAL_*` | như Integration Service | Hai cặp chứng chỉ: cặp nhận của cổng gRPC, và cặp gọi sang Agent Management, Detection engine ở `INTERNAL_CLIENT_CERT_FILE`, `INTERNAL_CLIENT_KEY_FILE` (mặc định `/etc/edr/internal-tls/client/`) |
| `EDR_UPDATE_SERVICE_AGENT_MANAGEMENT_ADDR` | bắt buộc | Báo danh sách và xin xoá. Agent Management chưa chạy thì Update Service vẫn khởi động |
| `EDR_UPDATE_SERVICE_DETECTION_ENGINE_ADDR` | bắt buộc | Giao gói luật. Detection engine chưa chạy thì Update Service vẫn khởi động |
| `EDR_UPDATE_SERVICE_STORE_DIR` | `/srv/edr/packages` | Gốc của kho; không ghi được thì không khởi động |
| `EDR_UPDATE_SERVICE_TRUSTED_KEYS_DIR` | `/etc/edr/package-keys` | Khoá công khai (mục 5) |
| `EDR_UPDATE_SERVICE_MIN_FREE_BYTES` | `5368709120` | Chỗ phải còn trống sau khi nhập; phải dương. Lab đặt 1 GiB |
| `EDR_API_GATEWAY_UPDATE_SERVICE_ADDR` | rỗng | Rỗng thì các tuyến trả 503 |

`EDR_AGENT_GATEWAY_PACKAGE_DIR` giữ nguyên tên và giá trị; chỉ thứ gắn vào đó đổi từ thư mục của repo sang volume.

Lệnh `agent-sim fetch-package` có ba biến: `EDR_AGENT_SIM_PACKAGE_KIND` (mặc định `agent`), `EDR_AGENT_SIM_PACKAGE_VERSION` (bắt buộc với lệnh này) và `EDR_AGENT_SIM_PACKAGE_KEYS_DIR` (mặc định `/etc/edr/package-keys`). `EDR_AGENT_SIM_PACKAGE_FILE` bỏ, vì danh sách tệp lấy từ manifest. Gói tải về nằm ở `<EDR_AGENT_SIM_DOWNLOAD_DIR>/<loại>/<phiên bản>/`.

| Số đo | Cần chú ý khi |
| --- | --- |
| `edr_update_imports_total{kind,result}` | `result` khác `done` tăng liên tục |
| `edr_update_packages{kind,state}` | Có gói `missing` hoặc `locked` |
| `edr_update_store_free_bytes` | Dưới 10 GB |
| `edr_update_unowned_dirs` | Khác 0 quá một giờ: có thư mục không thuộc gói nào (mục 7.4). Log ghi đường dẫn; xem rồi xoá tay |
| `edr_update_sync_age_seconds{receiver}` | Quá 300. `receiver` là `agent_management` hoặc `detection_engine` |
| `edr_update_verify_seconds` | Quá 30 giây: đĩa chậm |

**Bộ nhớ khi nhập gói 1 GiB.** Đo ngày 30/12/2026 trên lab: hai container vừa khởi động, một bộ nhận diện 1.073.741.997 byte do `package-tool` ký, gửi đủ 257 phần qua cổng HTTPS của API Gateway. Lượt gửi mất 6,3 giây, kiểm mã băm 0,8 giây.

| Container | RSS lúc nghỉ | RSS cao nhất, gói 1 GiB | RSS cao nhất, gói 300 MiB | Ghi ra đĩa, gói 1 GiB |
| --- | --- | --- | --- | --- |
| API Gateway | 21,5 MiB | 68,0 MiB | 60,7 MiB | 0 byte |
| Update Service | 27,6 MiB | 90,0 MiB | 86,4 MiB | 1,0 GiB, đúng bằng gói |

Gói lớn gấp hơn ba lần mà bộ nhớ gần như không đổi, nên API Gateway không giữ trọn tệp. RSS lấy từ `/proc/<pid>/status` mỗi 50 mili giây trong lúc nhập, lượng ghi lấy từ `io.stat` của cgroup. API Gateway còn chạy với hệ thống tệp chỉ đọc và không có `tmpfs`, nên không có chỗ để ghi.

**Mạng.** Update Service vào mạng `backend` (PostgreSQL, API Gateway, các bên nhận) và `data` (topic `audit`), không vào `ingress` hay `external`.

**Thứ tự nâng cấp.** Identity & Access (nhận `service` mới của kiểm toán và hai quyền) → `postgres-provision`, `redpanda-config`, `internal-ca-init` (cấp database, tài khoản, chứng chỉ) → Agent Management → Detection engine → Agent Gateway (volume mới, tuyến `/pkg/content/`) → Update Service → API Gateway. Sai thứ tự thì bên nhận bản cũ từ chối kết nối của Update Service, vòng báo ghi log và thử lại sau một phút.

Từ lúc Identity & Access lên bản mới tới khi Update Service chạy lần đầu, trang Kiểm toán ghi "Đầy đủ tới: chưa xác định", vì mốc này lấy theo nơi gửi chậm nhất.

**Đường lùi.** Dừng Update Service và trả API Gateway về bản cũ. Trang Kiểm toán sẽ ghi Update Service đang trễ cho tới khi nâng lại hoặc Identity & Access cũng lùi. Bảng `package_catalog` không bên nào khác đọc. Volume giữ nguyên nên nâng lại thì dùng tiếp. Gateway bản cũ đọc thư mục gói giả nằm trong mã của bản đó, không đọc volume này.

**Sao lưu.** Kho gói không cần sao lưu nếu còn giữ các tệp `.edrpkg` gốc: nhập lại là đủ. Database thì cần, vì nó giữ lịch sử phiên bản. Chép volume vào khi dịch vụ đang chạy cũng không mất gì, nhưng dừng dịch vụ trước thì gói trở lại nhanh hơn. Chép bằng đúng user của dịch vụ (`--user 65532:65532`, hoặc `chown -R 65532:65532` sau khi chép): thư mục `agent/`, `content/` hay `rules/` thành của root thì gói bên trong vẫn tải được, nhưng không nhập thêm hay xoá được gói nào ở đó.

**Lab.** `scripts/lab-env.sh` sinh ba cặp khoá P-256 bằng OpenSSL vào `package-keys/` cạnh `store-tls/`, không commit: khoá bí mật ở `private/<loại>.key`, khoá công khai ở `public/<loại>/<mã khoá>.pem`. Thư mục đã có thì script để nguyên, vì khoá mới sẽ khoá lại mọi gói đang ở trong kho; muốn đổi khoá thì xoá thư mục trước. Đường gắn đi theo `EDR_STORE_TLS_DIR` như `receiver-tls`, để bài lab nào dời thư mục chứng chỉ thì khoá dời theo. Script đặt `umask 077`, nên phải cho riêng thư mục khoá công khai quyền `0755` và tệp `0444`; container chạy bằng user khác và cần đọc cả thư mục. Dùng OpenSSL vì nhiều bài lab chép riêng script này sang thư mục tạm, ở đó không có mã Go; một bài unit test giữ cho khoá của OpenSSL và của `edr-package keygen` đọc được như nhau. Update Service và `agent-sim` chỉ gắn phần công khai; phần bí mật chỉ gắn vào service `package-tool` (profile `tools`), nơi chạy `edr-package` trong lab. Service này không có mạng; thư mục chứa tệp vào và gói ra gắn vào `/work` bằng `-v`, khoá nằm ở `/keys/<loại>.key`, và phải chạy bằng `-u "$(id -u):$(id -g)"` để ghi được vào thư mục đó. Lệnh mẫu ở đầu service trong `compose.yaml`. `lab-smoke` tự đóng một gói 100 MB với số phiên bản lấy từ giờ chạy, nhập qua API, cho Agent giả lập tải, rồi xoá gói đó, để chạy lại nhiều lần trên cùng một lab không trùng phiên bản và không đầy kho. Bước xoá nằm ở cuối bài và thử luôn đường khó: smoke dừng Agent Management, bấm Xoá, thấy 202 và "Đang xoá", chạy lại Agent Management, chờ gói tự biến mất, rồi kiểm rằng kho không còn tệp nào của gói, kể cả trong `.trash`, và Agent tải nhận 404. Smoke hỏng giữa chừng thì gói còn lại; xoá nó ở trang Gói cập nhật. Nhập gói cần một phiên Administrator, nên mật khẩu của `edr-smoke-admin` suy ra bằng SHA-256 từ mật khẩu PostgreSQL trong `.env` thay vì sinh ngẫu nhiên mỗi lần; lab có Administrator do người dùng tạo thì smoke bỏ qua phần này. Để giết Gateway đúng lúc đang tải (ca 28), smoke hãm CPU của container Gateway còn 1%, cho lượt tải kéo dài gần 10 giây thay vì 0,1 giây, chờ Agent ghi được 1 MB rồi mới giết. `agent-sim fetch-package` tải và kiểm như mục 4.3. Nó gắn chung thư mục khoá công khai với server, nên gỡ một tệp khoá thì nó tự từ chối gói trước khi hỏi Gateway; muốn thấy 404 của Gateway như Agent thật thì gắn cho nó một bản chép của thư mục khoá và trỏ `EDR_AGENT_SIM_PACKAGE_KEYS_DIR` vào đó. Thêm `update-service` vào `scripts/lab-restore.sh` và một job trong `deploy/prometheus/prometheus.yaml`.

## 15. Kiểm thử

Seam 1 là lab, seam 2 là biên của từng service với PostgreSQL và Redpanda thật (spec, mục Testing Decisions).

| # | Seam | Kịch bản | Dấu hiệu đúng |
| --- | --- | --- | --- |
| 1 | Unit | Sửa từng bit của phần đầu; cắt cụt ở mọi độ dài; fuzz bộ đọc (Đ2) | Không bản nào được nhận, không panic |
| 2 | Unit | Khoá lạ; khoá loại khác; hai chữ ký số có một khoá tin cậy (Đ1) | `PACKAGE_SIGNATURE`; `PACKAGE_WRONG_KEY`; nhận |
| 3 | Unit | Từng luật ở mục 4.2, gồm `CON.txt`, `A.dll` cùng `a.dll`, `../x`, tệp 0 byte | `PACKAGE_MANIFEST` |
| 4 | 2 | Nhập gói Agent 96 MB theo phần | Đủ tệp trong kho, `Last-Modified` bằng giờ phát hành, một bản ghi kiểm toán |
| 5 | 2 | Sửa một byte trong nội dung tệp thứ hai | `PACKAGE_HASH_MISMATCH` kèm tên tệp, kho không đổi, có kiểm toán |
| 5a | 2 | Một tệp trong kho hỏng mà cỡ không đổi, hoặc đọc luôn báo lỗi, bản đó đang là đích, rồi nhập lại đúng gói; như vậy khi kho vừa mất cả thư mục | Được nhận và thay; đích không đổi. Dừng giữa lúc đang gửi lại thì gói vẫn là "Thiếu tệp" sau lượt soát. Gói 300 KB cũng tự xong, không đứng ở 100% |
| 6 | 2 | Tệp thừa hoặc thiếu một byte ở cuối | `PACKAGE_SIZE_MISMATCH` ngay sau phần đầu |
| 7 | 2 | Gửi lại phần vừa nhận; gửi nhảy cóc; hai yêu cầu cùng vị trí chạy đồng thời (Đ3) | Không ghi hai lần; 409 kèm số byte; gói cuối cùng đúng mã băm |
| 8 | 2 | Hai Administrator cùng bắt đầu; người thứ hai gửi phần vào lượt của người đầu | Một lượt được mở; bị từ chối quyền |
| 9 | 2 | Giết Update Service khi đang nhận, khi đang băm, sau đổi chỗ trước commit (kèm một tệp bị hỏng trong lúc dừng), và giữa hai lần đổi chỗ khi thay bản thiếu tệp | Gửi tiếp được; tự làm nốt; đúng một gói đủ tệp và một bản ghi `package.import`; tệp bị hỏng thì lượt hỏng, gói không ở chỗ Agent tải |
| 10 | 2 | Lượt đứng yên 2 giờ, theo đồng hồ tiêm vào | `expired`, phần dở bị xoá, có kiểm toán `UPLOAD_EXPIRED`, mở được lượt mới |
| 11 | 2 | Cùng phiên bản khác nội dung, khi bản cũ còn và khi đã xoá (Đ4); nhập lại đúng gói đã xoá; gói luật cũ hơn bản đã xoá; gói luật cũ hơn bản `999999.0.0` mà khoá ký đã gỡ | `PACKAGE_VERSION_REUSED` cả hai lần; nhận với `package_id` mới; `PACKAGE_NOT_NEWER`; nhận |
| 12 | 2 | Nhập lại đúng gói đang có; nhập lại khi đã ký thêm bằng khoá mới, trong lúc Agent đang tải `package.manifest` | `done` sau phần đầu tiên, có kiểm toán; `signatures_added`, cả hai khoá đều kiểm được, Agent không lỗi |
| 12a | 2 | Ký thêm khi chữ ký số cũ trong gói gửi lên bị hỏng; khi đã đủ 4 khoá đang tin; khi đĩa gần đầy | Chữ ký số cũ trong kho còn nguyên; `PACKAGE_SIGNATURE_LIMIT`; vẫn thêm được |
| 12b | 2 | Nhập lại gói 96 MB đang có; trong lúc server băm lại thì gói bị xoá, hoặc bị khoá vì dịch vụ khởi động lại với khoá đã gỡ, hoặc có người bấm Xoá rồi Agent Management từ chối (kho đang có tệp hỏng, gói gửi lên có thêm chữ ký số) | Không đưa phần dở vào kho; gửi tiếp cho đủ rồi mới nhận, hoặc hỏng với `PACKAGE_SIGNATURE`; ca cuối: kho có bản vừa gửi, đủ cả hai chữ ký số |
| 12c | 2 | Nhập lại gói luật đang dùng, chết sau khi đổi chỗ, chạy lại thì bấm Xoá trước khi lượt làm nốt. Như vậy với gói Agent đang thiếu tệp. Bài thử tự đặt dòng `removing`, vì người dùng không xoá được gói luật đang dùng | Gói đang đủ tệp thì vẫn đủ tệp, không thành "Thiếu tệp" |
| 13 | 2 | Gói Agent thứ 11; bộ nhận diện thứ 6; tên gói luật thứ 21; phiên bản thứ 6 của một tên (Đ8, Đ9) | `PACKAGE_LIMIT` |
| 14 | 2 | `min_server_version` bằng, nhỏ hơn, lớn hơn phiên bản server (Đ10) | Nhận, nhận, `PACKAGE_SERVER_TOO_OLD` kèm hai số |
| 15 | 2 | Đĩa còn ít hơn mức phải trống ở phần đầu tiên; đĩa bị dịch vụ khác lấp dần giữa lúc gửi (Đ11) | 409 ở đúng phần đó, lượt còn nguyên, dọn đĩa rồi gửi tiếp được |
| 16 | 2 | Gỡ khoá rồi khởi động lại, với gói đang `available`, `missing`, `removing` và một lượt đang nhận dở; đặt lại khoá; ký thêm khoá mới rồi nhập lại (Đ7) | Mọi gói thành `locked`, Gateway trả 404, trang vẫn ghi gói nào đang là đích, lượt dở hỏng với `PACKAGE_SIGNATURE`; trở lại; trở lại, đích đang đặt vẫn đúng, `.locked` trống |
| 16a | 2 | Gỡ khoá khi gói luật đang chờ xem trước, khi đã áp dụng, và khi bản đó đã rời kho | Bên nhận giả nhận đúng danh sách khoá đang tin ở cả ba trường hợp |
| 16b | 2 | Khôi phục database về trước lúc nhập trong khi thư mục khoá trống; rồi gắn lại khoá | Không gói nào bị xoá; mọi gói trở về |
| 16c | 2 | Thư mục không có dòng: sai chữ ký số, sai mã băm, phần đầu hỏng; cùng gói ở cả chỗ Agent tải lẫn `.locked`; hai thư mục cùng phiên bản khác nội dung; nhập một gói khi chỗ đích có thư mục chưa nhận lại (gói gửi lên có thêm chữ ký số), hoặc có thư mục không đọc được | Đúng bảng ở mục 7.4; không thư mục nào bị xoá trừ bản thừa; lượt nhập vẫn xong; Gateway không phục vụ gói bị khoá |
| 16d | 2 | Chép một gói vào volume từng tệp một trong khi soát kho chạy sau mỗi tệp, theo hai thứ tự: `package.manifest` trước và sau cùng; như vậy với gói đang có dòng `missing`, chép vào `.locked/<package_id>` | Không tệp nào bị dời hay xoá; đủ tệp thì gói được nhận lại |
| 16e | 2 | `package.manifest` trong kho bị thay bằng bản chỉ có chữ ký số của khoá đã gỡ, hoặc bị hỏng phần đầu; dời hẳn thư mục của gói bị khoá khỏi volume khi dịch vụ dừng | "Khoá đã gỡ"; "Thiếu tệp"; "Khoá đã gỡ". Lượt soát không lỗi, dòng vẫn giữ mã khoá |
| 17 | 2 | Không có thư mục gốc; tệp khoá hỏng; một khoá ở hai loại; một thư mục con trống; gỡ khoá cũ và đặt khoá mới bị hỏng khi kho đang có gói; cả ba trống | Không khởi động, log nêu đường dẫn. Các ca sau đều chạy: không tin tệp hỏng hay khoá trùng, trang ghi tên tệp; loại không có khoá thì không nhập được; gói ký bằng khoá cũ bị khoá ngay; cả ba trống thì khoá mọi gói, có khoá lại thì trở về đủ |
| 18 | 2 | Xoá đua với giao dịch đặt đích và với `SyncPackages`, 200 lần (Đ6) | Mỗi lần đúng một bên thành công, không kẹt |
| 19 | 2 | `RetirePackage` của một gói luôn trả `INVALID_ARGUMENT` hoặc luôn quá hạn, trong lúc có gói mới nhập | Gói mới vẫn vào danh mục; gói kia trở về, hoặc đứng ở "Đang xoá" |
| 20 | 2 | Agent Management dừng khi bấm Xoá; đồng ý nhưng câu trả lời bị mất; Update Service chết sau khi được đồng ý | 202 rồi tự xoá nốt, cả ba trường hợp; đang có nhóm dùng thì gói trở về, có kiểm toán |
| 21 | 2 | Khôi phục từng database về trước lúc nhập, trước lúc xoá, và trước một lần xoá rồi nhập lại đúng gói đó khi nó đang là đích; dùng lại số phiên bản mà database đã quên; nhận lại gói khi đồng hồ server lùi 1 năm; khôi phục volume cũ. Thêm ca bản sao lưu chụp đúng lúc một gói đang xoá rồi gói đó được nhập lại. Mỗi ca chạy hai lần: dịch vụ đang dừng, và đang chạy | Như các dòng về khôi phục ở mục 13. Không lượt báo nào mang gói thiếu tệp hay thiếu gói còn tệp, không gói nào bị xoá mà không ai yêu cầu |
| 22 | 2 | Detection engine trả lần lượt năm tình trạng; dừng rồi chạy lại; quên hết gói trong khi kho có bản đang dùng và một bản mới hơn từng bị từ chối; `rules.json` trong kho bị sửa mà cùng cỡ (bên nhận giả theo hợp đồng) | Đúng chữ trên trang; giao lại cả hai; không giao nội dung sai, gói thành "Thiếu tệp" và vẫn vậy sau lượt soát kế tiếp |
| 22a | 2 | Phiên bản luật mới bị từ chối, rồi một bản mới hơn được áp dụng (Đ8) | Bản đang áp dụng còn trong kho tới lúc bị thay, sau đó tự xoá. Bản vừa được áp dụng ngay trước khi nhập bản mới hơn không bị xoá |
| 22b | 2 | 20 gói luật đều bị từ chối với 2.000 luật sai mỗi gói | Trang vẫn mở được, ghi đủ tổng số luật sai |
| 22c | 2 | Gói luật bị khoá hoặc thiếu tệp khi Detection engine chưa từng giữ nó; `PutRulePackage` luôn trả `INVALID_ARGUMENT` | Xoá được từ trang; trang nói Detection engine không nhận, nội dung chỉ được gửi một lần. Detection engine đã giữ gói mà câu trả lời bị mất thì xoá không được, gói trở về với lý do |
| 22d | 2 | Gỡ gói luật ở trang Luật rồi nhập lại trước lượt báo kế tiếp; nhập 3.1.0 khi bản giả `999999.0.0` đang áp dụng mà khoá đã gỡ; gỡ, nhập lại, áp dụng, rồi khôi phục database Update Service về trước lúc gỡ | Cả ba gói đều còn trong kho và áp dụng được |
| 23 | 2 | Bộ nhận diện bị thay thế 59 phút, 62 phút; nhập lại một bản đã bị thay thế, khi nó đã bị xoá, khi còn trong kho, và khi còn trong kho mà dịch vụ dừng giữa chừng, rồi để 3 giờ; Update Service dừng 3 giờ; đồng hồ lùi và nhảy tới 1 ngày | Còn, đã xoá; còn nguyên cả ba; không xoá sớm ở mọi ca còn lại |
| 24 | 2 | SOC Analyst, Read-only, Administrator chỉ có một nhóm gọi thẳng từng tuyến ghi (Đ12); Administrator khác huỷ lượt; xoá gói luật Detection engine đang giữ; nhập lại gói đang xoá | Bị từ chối, có kiểm toán; huỷ được; `PACKAGE_REMOVE_UNSUPPORTED`; `PACKAGE_REMOVING` |
| 24a | 2 | Phần sai cỡ, phần quá 4 MiB, hai phần cùng lúc, lượt quá 1 GiB; hết phiên giữa chừng rồi đăng nhập lại | 400, 413, 429, 413; gửi tiếp được |
| 24b | 2 | Đĩa lỗi hoặc PostgreSQL từ chối dữ liệu sau khi đã đổi chỗ | Lượt hỏng, gói không ở chỗ Agent tải và không được nhận lại |
| 24c | 2 | Dừng lần lượt PostgreSQL, Redpanda, Identity & Access; Agent Management dừng quá 5 phút; Update Service dừng lúc đặt đích | Như mục 13: dịch vụ báo chưa sẵn sàng, kiểm toán gửi bù, lượt dở còn nguyên, có dòng cảnh báo, vẫn đặt đích được |
| 25 | 2 | Bảng quyền gọi RPC: từng danh tính gọi từng RPC mới | Chỉ bên ở mục 3 được nhận |
| 26 | 1 | `lab-smoke` chạy hai lần liền: đóng gói, ký, nhập qua API, Agent giả lập tải và kiểm; dừng Update Service rồi tải lại (Đ5); gọi thẳng `.staging`, `.trash`, `.locked`, `rules/…` trên cổng Agent | Mã băm đúng mọi lần; 404 |
| 27 | 1 | Tráo một tệp trong volume, giữ nguyên cỡ; gỡ hẳn volume rồi gắn lại | Agent giả lập từ chối; gói thành "Thiếu tệp" rồi trở lại |
| 28 | 1 | Gateway bị giết khi Agent đang tải gói 100 MB | Tải tiếp phần còn lại, mã băm đúng |
| 29 | 1 | `lab-console`: nhập gói tốt, gói sai khoá, ngắt mạng rồi gửi tiếp, xoá; xem bằng Read-only | Đúng mục 12 |
| 30 | 1 | `lab-upgrade` từ cuối Phase 5 theo thứ tự ở mục 14, rồi lùi lại | Mọi thứ cũ vẫn chạy ở từng bước |

## 16. Tài liệu sửa sau khi duyệt

Đã sửa ngày 30/12/2026, trừ các dòng ghi "cùng mã".

| Tài liệu | Mục |
| --- | --- |
| [04.3](../03-kien-truc-backend.md) | 8.1, 9.5 bước 1, 3 và 7, 9.6 bước 5, 11.6, 12.2, 18. Mục 8, 10.3 và 16 sửa cùng mã của ticket 03. Sơ đồ của mục 1: khối S7 sửa ở ticket 04, mũi tên tới S1 ở ticket 37 |
| [06.1](01-giao-tiep-agent-server.md) | Mục "Một cổng cho đăng ký, phiên và tải gói"; việc mở 11 |
| [06.23](23-danh-tinh-va-quan-tri.md) | 1.2: chốt tên `packages.read`, `packages.write`. Mục 3, 8 và OpenAPI nháp: `GET /packages` và nơi gửi kiểm toán đã sửa ở ticket 03, các tuyến nhập ở ticket 04, tuyến xoá ở ticket 07 |
| [06.16](16-detection-engine-va-luat.md) | Dòng Thay đổi. Trần nhận thông điệp và `RulePackageService`: viết cùng phần gói luật, có mã từ ticket 22 |
| [ADR 0021](../adr/0021-dinh-dang-goi-va-thuat-toan-ky.md) | Đổi sang accepted |
| README của thư mục | Thêm dòng 06.20 |
| `scripts/proto-sync.sh`, `buf.gen.yaml` | Bốn khối Protobuf ở mục 9 do LLD này giữ, và đường dẫn Go của `edr.internal.updateservice.v1`, thêm cùng mã |
| `AGENTS.md` | Cùng mã: tiền tố và cách dùng `edr-package`; `update-service` trong `lab-restore.sh` (đã sửa ở ticket 05) |

## 17. Thứ tự làm

| [Ticket](../../.scratch/phase-6-cap-nhat-bao-cao/issues/) | Phần | Ca kiểm thử |
| --- | --- | --- |
| 02 | `packagecontract`: định dạng, kiểm chữ ký số, luật của manifest; công cụ `edr-package` | 1–3 |
| 03 | Khung container: database, danh tính, tài khoản bus, Compose, `depguard`, đọc khoá, trang trống | 17 (trừ hai ca cuối), 25 |
| 04 | Nhận gói theo phần, đưa vào kho; phần nhập của trang; service `package-tool` | 4–6, 8, 11 (trừ khoá đã gỡ và bản đã xoá), 12–14, 12a, 24 (trừ phần xoá), 24a, 29 (phần nhập) |
| 37 | Gateway đọc volume mới, tuyến `/pkg/content/`; `agent-sim fetch-package` kiểm gói; `lab-smoke` dùng gói tự ký | 26, 28 |
| 05 | Tải tiếp, dừng giữa chừng, soát kho, `lab-restore` | 5a, 7, 9, 10, 15, 16d, 21, 24b, 24c, 27 |
| 06 | Gỡ khoá | 11 (khoá đã gỡ), 16 (trừ gói đang xoá), 16b, 16c, 16e, 17 (hai ca cuối) |
| 07 | Danh mục ở Agent Management, xoá gói | 11 (bản đã xoá), 12b, 12c, 16 (gói đang xoá), 18–20, 21 (phần danh mục), 23, 24 (phần xoá), 29 (phần xoá) |
| 22 | Giao gói luật, cùng bộ xử lý ở Detection engine | 22, 22b |
| 23 | Phiên bản mới của gói luật; khoá đã gỡ ở phía luật; giữ và bỏ bản cũ | 16a, 22a, 22c, 22d (trừ phần gỡ) |
| 24 | Gỡ gói luật ở trang Luật rồi nhập lại | 22d (phần gỡ) |
| 35 | `lab-upgrade` | 30 |

**Ticket 04 để lại cho ticket 05: đã xong cả bốn việc** (30/12/2026). Hạn 2 giờ và việc xoá lượt cũ quá 30 ngày; nhận lại thư mục ở chỗ đích trước khi phải dời nó đi; dọn phần sót trong `.staging` và `.trash`; bài thử giết tiến trình ở từng bước (ca 9).

**Ticket 05 để lại: phần của ticket 06 và 07 đã xong** (30/12/2026). Cả phần soát kho nằm ở `internal/updateservice/sweep.go` và `adopt.go`.

- Ticket 06, đã xong: `settlePackage` tính cả `locked`; lượt `receiving` mất khoá hỏng ngay lúc khởi động.
- Ticket 07, đã xong: vòng báo gọi `Importer.Sweep` trước mỗi lượt và chỉ báo khi hàm trả `nil`; phần của ca 21 về danh mục ở Agent Management.
- Ca 27, đã xong: chạy trên lab ngày 30/12/2026. Phần mất volume rồi gắn lại cũng có ở seam 2 (`TestLostVolumeComesBack`).

**Ticket 06 để lại: đã xong cả hai phần** (30/12/2026).

- Ticket 07, đã xong: bước 3 của mục 7.2 tìm thư mục ở cả chỗ Agent tải lẫn `.locked/<package_id>`; ca "gói đang xoá" của ca 16 thử bằng một lần bấm Xoá thật.
- Ticket 22, đã xong: `Importer.TrustedRuleKeys` trả các mã khoá gói luật đang tin, để điền `trusted_key_ids` của `SyncRulePackages`. Danh sách rỗng cũng phải gửi: nó nghĩa là không khoá nào còn được tin.

**Ticket 07 để lại.** Việc xoá nằm ở `internal/updateservice/removal.go`, vòng báo ở `catalog_sync.go`, danh mục ở `internal/agentmanagement/package_catalog.go`.

- Ticket 09 và 16: Agent Management chưa biết gói nào đang được dùng, nên `noPackageUses` luôn trả "không ai dùng". Thay nó bằng một hàm `PackageUses` đọc bảng đích của nhóm, rồi thêm phần bộ nhận diện. Hàm phải đọc bằng câu lệnh riêng của nó trong giao dịch được đưa vào, vì bước 2 của mục 8.2 phải thấy dữ liệu vừa commit. Trang đã hiện được cả bốn việc dùng gói và lời từ chối `PACKAGE_IN_USE`.
- Ticket 09: đặt đích khoá dòng danh mục bằng `FOR SHARE` như mục 8.2. Ca 18 đã thử bằng một bảng đích của riêng bài thử; chạy lại với bảng thật.
- Ticket 22, đã xong: vòng báo thứ hai nằm trong hàm mà `updateservice.Run` đưa cho `ImporterOptions.Changed`. Không cần migration mới: `00003_lan_bao_gan_nhat.sql` đã thêm sẵn dòng `detection_engine` của bảng `package_sync`.
- Ticket 23, đã xong: `Importer.remove` chỉ từ chối gói luật Detection engine đang giữ, trang vẽ nút Xoá cho gói còn chờ, và vòng báo gói luật dùng lại `settleRemoval`.

**Ticket 22 để lại.** Vòng báo gói luật nằm ở `internal/updateservice/rule_sync.go`; đồng hồ "quá 5 phút" dùng chung với vòng kia ở `catalog_sync.go`.

- Ticket 23, đã xong: việc tự xoá và làm nốt gói luật đang `removing` nằm ở `RuleSync.removePackages`, chạy sau `record` và trước khi giao; `removalVerdict` quyết theo từng câu trả lời.
- Ticket 23: `TestReportNamesEveryRulePackageAndKey` và `TestRemovedRuleKeyBlocksWaitingPackages` đã kiểm danh sách khoá đang tin sau khi gỡ khoá, với gói còn trong kho. Ca 16a còn thiếu bản đã rời kho; ca 22c đã có phần `INVALID_ARGUMENT` (`TestPackageDetectionEngineCannotTake`). Ticket 23 đã làm cả hai phần còn thiếu (`TestTrustedKeysReachTheEngine`, `TestPackageTheEngineNeverHeldCanBeDeleted`, `TestPackageTheEngineAlreadyHoldsStays`).
- Ticket 35: Detection engine phải nâng trước Update Service (mục 14). Nâng ngược thì vòng báo chỉ ghi log và thử lại mỗi phút.

Ticket 05 và 37 cần 04. Ticket 06 và 07 cần 05 và 37, vì cả hai dùng phần soát kho và đường tải của Agent; hai ticket này làm song song được.

## 18. Việc còn mở

| # | Việc | Căn cứ | Ai quyết | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | Kho gói khi có nhiều máy chủ: chép thư mục sang từng máy hay kho đối tượng. Thư mục của một phiên bản không đổi nên chép theo kiểu nào cũng được | Spec, điểm (b) | Người viết | Khi có nhiều máy chủ |
| 2 | Gói cho nhiều hệ điều hành hoặc kiến trúc CPU | Chỉ có Agent Windows x64 | Người dùng | Khi có Agent thứ hai |
| 3 | Đối chiếu định dạng, thuật toán ký và mục 4.3 với EDR Agent Windows | Agent thật chưa có trong repo | Người dùng | Việc 7.4 |
| 4 | Số giới hạn lượt tải cùng lúc của Gateway. **Đã chốt** (tự duyệt, 30/12/2026, [06.21 mục 11](21-nang-cap-agent.md#11-giới-hạn-lượt-tải-của-gateway)): 32; ticket 11 đo lại bằng `lab-load` | Q19 | Người viết | LLD 06.21 |

## 19. Kiểm tra bản nháp

Ngày 29 và 30/12/2026, bằng container tạm, SQL và Protobuf trích thẳng từ tài liệu này.

- **SQL, PostgreSQL 16.16.** Migration ở mục 11.1 (ghép khối kiểm toán) và 11.2 chạy bằng role migration. 53 ca ràng buộc và quyền chạy bằng role runtime đều đạt: phiên bản sai khuôn, hai gói sống cùng phiên bản, hai lượt tải lên cùng lúc, chuyển trạng thái thiếu dữ liệu, xoá dòng `package`, đọc kiểm toán.
- **Đua giữa xoá, đặt đích và báo danh sách.** Hai câu ở mục 8.2 trích nguyên văn, phần còn lại là bản mẫu. 800 lượt, một nửa bắt đầu khi danh mục chưa có dòng: luôn đúng một bên thắng, không kẹt, danh mục cuối cùng luôn bằng kho. Bỏ `FOR SHARE` thì cả hai cùng thắng ở 334 trên 400 lượt.
- **Khôi phục.** Xoá 1.1.0, nhập lại, đặt làm đích, rồi báo lại từ database đã lùi: 1.1.0 vẫn chọn được và vẫn không xoá được. Kho mất tệp của bản đang là đích thì vẫn không xoá được.
- **Protobuf.** Bốn tệp ghép vào bản chép của `proto/`: `buf lint`, `buf build` và `buf breaking` so với `main` đều đạt.
- **Định dạng gói, bản mẫu Go** (manifest là JSON, chưa phải Protobuf): 1.200 bản sửa một bit và mọi bản cắt cụt của phần đầu đều bị từ chối; gói hai chữ ký số có một khoá tin cậy được nhận. Ticket 02 thay bản mẫu bằng mã thật ở `packagecontract`: test sửa từng bit và cắt ở mọi độ dài đều đạt, bộ đọc phần đầu chạy fuzz 14 triệu lượt không lỗi, và OpenSSL 3.0 tự kiểm được chữ ký số mà `edr-package` ghi.
- **Tốc độ, volume Docker trên NVMe của máy phát triển:** ghi 1 GiB theo phần 4 MiB tách ra 100 tệp hết 0,4 giây, phần chậm nhất 16 ms; băm lại và `fsync` hết 1,1 giây; đổi chỗ thư mục dưới 0,1 ms. Người đang đọc tệp lúc thư mục bị chuyển đi vẫn đọc hết.
- **Quyền của volume Docker:** volume mới lấy chủ sở hữu từ thư mục có sẵn trong image; Gateway gắn chỉ đọc trước thì Update Service vẫn ghi được.
- **Mô hình ngẫu nhiên của mục 6, 7, 8** (Python, viết theo câu chữ của LLD, chưa phải mã thật): năm vòng review độc lập, hai vòng cuối và lần kiểm sau khi sửa chạy khoảng 1,9 triệu chuỗi thao tác xen kẽ dừng giữa chừng, khôi phục và gỡ khoá. Vòng cuối không còn lỗi mất dữ liệu, sai quyền hay kẹt; mỗi lỗi tìm ra có một ca ở mục 15.

- **Dừng giữa chừng, bằng mã thật (ticket 05).** Một tiến trình con chạy việc nhập với PostgreSQL thật và bị `SIGKILL` trước từng thao tác ghi đĩa, trước từng câu sửa database và trước, sau từng commit, trong bảy tình huống. Lần nào chạy lại cũng ra kết quả như khi không bị giết: đúng một bản ghi kiểm toán, và đúng một gói đủ tệp, hoặc không gói nào khi gói sai hay lượt bị huỷ. Cắt kết nối trước và sau từng commit cũng vậy. Băm tệp không đổi gì trên đĩa hay trong database, nên giết giữa lúc băm giống giết ngay trước đó.
- **Đĩa đầy (ticket 05).** Binary thật chạy bằng user 65532 trên một `tmpfs` nhỏ: bị từ chối giữa hai phần khi chạm `MIN_FREE`, rồi khi đĩa hết chỗ thật; dọn xong thì gửi tiếp tới cùng.
- **Gỡ khoá (ticket 06).** Mọi bài hỏi thẳng một Agent Gateway thật đang đọc cùng thư mục kho. Giết dịch vụ ở từng bước của một lượt nhập rồi gỡ khoá, và giết ở từng bước của lúc khoá gói và lúc mở khoá: lần chạy sau vừa mở cổng là gói chỉ ký bằng khoá đã gỡ trả 404, không tệp nào của gói đã nhập bị mất. Đổi khoá êm: bốn Agent hỏi liên tục trong lúc gói được nhập lại 10 lần và dịch vụ khởi động lại, không lần nào khác 200. Trước khi sửa mục 6.3, gói vừa một phần nhận 404 ở 157 trên 3.871 lần hỏi.
- **Xoá đua với đặt đích, bằng mã thật (ticket 07).** 200 lượt với PostgreSQL thật, trong lúc các lượt `SyncPackages` vẫn chạy: lần nào cũng đúng một bên thắng, không lần nào kẹt. Thứ tự khó, đích được đặt trước mà chưa commit, có bài thử dựng sẵn cho cả hai chiều.
- **Xoá dở dang (ticket 07).** Bốn tình huống thêm vào bài giết tiến trình của ticket 05: xoá gói Agent và xoá gói bị khoá, mỗi loại khi không ai dùng và khi đang là phiên bản đích. Dịch vụ bị `SIGKILL` trước từng thao tác ghi đĩa, trước từng câu sửa database, trước và sau từng commit; lần khác thì kết nối bị cắt ở từng commit. Chạy lại thì gói được xoá nốt, hoặc trở về khi đang là đích, với đúng một bản ghi kiểm toán. Câu trả lời của Agent Management bị mất sau khi nó đã commit: gói đứng ở "Đang xoá", trở lại danh mục, và lượt sau xoá nốt, hoặc trở về khi đã có nhóm chọn nó.
- **Khôi phục (ticket 07).** Ca 21 chạy lại với danh mục thật của Agent Management: khôi phục từng bên về trước lúc nhập, trước lúc xoá, và trong lúc đang xoá. Lượt báo sau là danh mục bằng đúng kho.
- **Giao gói luật (ticket 22).** Ca 22 và 22b chạy với Detection engine thật, database riêng và mTLS thật: dừng nó lúc nhập thì gói chờ, chạy lại thì gói tới; khôi phục database của nó thì gói được giao lại. Gỡ khoá rồi khởi động lại Update Service thì gói đang chờ ở Detection engine không áp dụng được, đặt lại khoá thì được. 20 gói, mỗi gói 2.000 luật sai: trang vẫn mở được và ghi đủ tổng số.
- **Phiên bản mới của gói luật (ticket 23).** Ca 16a, 22a, 22c và 22d (trừ phần gỡ) chạy ở `test/integration/updateservice/rule_sync_removal_test.go`, với PostgreSQL thật và bên nhận giả theo hợp đồng. Bản gói bị thay ở Detection engine thật được thử ở `test/integration/detectionengine/packageapply_test.go`.
- **Gỡ gói luật (ticket 24).** Phần gỡ của ca 22d chạy ở cùng tệp `rule_sync_removal_test.go`, với Detection engine thật: gỡ gói đang dùng, đang chờ hay bị từ chối thì tệp rời kho ở lượt báo sau (`TestRemovedPackageFilesLeaveTheStore`); gỡ rồi nhập lại trước lượt báo thì gói còn, và sau đó database Update Service lùi về trước lúc gỡ cũng không xoá gói (`TestReimportedRulePackageStaysAfterRemoval`, `TestReimportDuringTheReportKeepsThePackage`).

- **Trên lab (ticket 37, 06, 07), 30/12/2026.** `lab-smoke` hai lần liền trên cùng một lab: 574 rồi 286 kiểm đạt. `lab-console`: 28 ca đạt. Một script tạm chạy thêm trên lab dựng từ trống: Gateway gắn volume kho trước Update Service; gỡ rồi đặt lại khoá; tráo bốn byte trong kho mà giữ nguyên cỡ thì Agent từ chối với `PACKAGE_HASH_MISMATCH`, nhập lại thì kho được sửa; xoá hẳn volume rồi chép dữ liệu cũ vào thì gói thành "Thiếu tệp" rồi trở lại; khôi phục database bằng `lab-restore.sh` thì gói nhập sau lúc sao lưu được nhận lại.

Chưa thử: đĩa chậm, và `lab-upgrade` với các thay đổi này (ca 30, ticket 35).
