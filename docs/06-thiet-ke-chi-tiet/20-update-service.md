# 06.20 · Update Service: gói cập nhật

| Thuộc tính | Giá trị |
| --- | --- |
| Trạng thái | Mục 1 tới 19, gói cập nhật: đã duyệt (tự duyệt, 30/12/2026), mã đang viết theo mục 17. Mục 20 tới 40, phát hành bộ nhận diện: đã duyệt (tự duyệt, 30/12/2026, sau bốn vòng review độc lập), làm theo mục 38: phần của ticket 16 tới 19 đã có mã |
| HLD cha | [04.3](../03-kien-truc-backend.md) v1.42, mục 8.1, 9.5 bước 1–3 và 7, 9.6 bước 1–2 và 5, 11.6, 12.2. Mục 20 tới 40: v1.59, mục 9.6, 11.3, 12.2, 12.3, 16 |
| Căn cứ | [Spec Phase 6](../../.scratch/phase-6-cap-nhat-bao-cao/spec.md), [ADR 0018](../adr/0018-khoa-ky-goi-nam-ngoai-server.md), [ADR 0021](../adr/0021-dinh-dang-goi-va-thuat-toan-ky.md), [ADR 0023](../adr/0023-hoi-truoc-khi-nap-bo-nhan-dien.md), [kế hoạch, quyết định Q1–Q39 của Phase 6](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-6) |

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

**Thay đổi 30/12/2026** Thêm **bản nháp** phần phát hành bộ nhận diện, theo Q2, Q4, Q6, Q13, Q16, Q17, Q21, Q22, Q24, Q28, Q31, Q33, Q35 (người dùng, 29/12/2026); ticket 15. Mục 1 tới 19 giữ nguyên. (1) Mục 20 tới 40, gồm mười lăm điểm Đ13–Đ27, đều là đề xuất của người viết, chưa chốt. (2) Một điểm chờ người dùng trả lời: Máy thử im lặng sau khi báo đã nạp (mục 20.3). (3) Tình trạng lớp bảo vệ tách sang [LLD 9.4 mục 18 tới 29](09-04-ket-qua-bao-ve-tai-may.md#18-tình-trạng-lớp-bảo-vệ-mục-tiêu-và-ranh-giới). Sửa theo: tài liệu này, LLD 9.4, [ADR 0023](../adr/0023-hoi-truoc-khi-nap-bo-nhan-dien.md), [danh mục LLD](README.md), ticket 15–20, 25, 26, 35. Chưa sửa theo: các tài liệu ở mục 37, chờ duyệt.

**Thay đổi 30/12/2026** Sửa bản nháp mục 20 tới 40 theo review độc lập vòng 1 (22 dòng, 5 dòng chặn; bảng từng dòng ở mục 40) và theo Q37, Q39 (người dùng, 30/12/2026). (1) Câu trả lời Q39: Máy thử im lặng sau khi nạp thì bản đó không tự ra mọi Máy, đợi thêm tối đa 24 giờ rồi giữ lại. Điểm chờ ở mục 20.3 và việc mở 5 đã chốt, phương án kia đã bỏ. (2) "Im lặng" thành **chưa ổn**, xét lúc này chứ không xét từng báo hay chưa; bản mới chỉ tự ra khi có Máy báo đều 10 phút, thay cho 10 phút đợi đường báo về thông. Sửa theo: mục 26.2, 26.4. (3) Bản đang bị tạm dừng không bao giờ thành bản trước (Đ28). Sửa theo: mục 22, 26.5, 27.2. (4) Agent có hạn nạp 10 phút, đếm lần chết bằng dấu dừng sạch, nhớ 16 bản đã rời, không tự về bản đã rời, báo lỗi xong mới xin nạp tiếp (Đ22, Đ29, Đ31). Sửa theo: mục 24, ADR 0023. (5) `Status` mang thêm số tệp Agent tự đếm đã cách ly. Sửa theo: mục 25.1, 26.2, 26.3. (6) Cho đi tiếp gửi kèm số lỗi và số tệp đang xem (Đ30). Sửa theo: mục 25.2, 25.3, 26.5. (7) Chín chỗ nói rõ hơn chữ của người dùng được tự duyệt kèm lý do; câu "luôn quay lại được bản trước" sửa lại cho đúng. Sửa theo: mục 20, 20.3, 27.2, 33. (8) Thêm Đ28–Đ32 và ca 79–98. Sửa theo: mục 20.2, 36, 38, ticket 16–19, 35. Chưa sửa theo: các tài liệu ở mục 37, chờ duyệt; dòng của tài liệu này ở [danh mục LLD](README.md) còn ghi chưa review.

**Thay đổi 30/12/2026** Sửa bản nháp mục 20 tới 40 theo review độc lập vòng 2 (15 dòng, 2 dòng kẹt; bảng từng dòng ở mục 40). Không có quyết định mới của người dùng; mọi điểm vẫn là đề xuất của người viết, chưa chốt. (1) Phát hành ngay chính bản đang thử ghi cả cột `mark`; mọi đường phát hành có câu lệnh viết sẵn, kèm bảng thứ tự. Sửa theo: mục 22, 23.2, 26.5, 27.1, 27.2. (2) "Chưa ai cho qua" chỉ còn một câu định nghĩa, dùng chung cho trang, kết luận và Cho đi tiếp; Máy đã gỡ vẫn tính (Đ39). Sửa theo: mục 26.3, 26.4, 34. (3) Lỗi vì lý do khác, hoặc hỏng sau khi đã chạy được, là lỗi mới (Đ33). Sửa theo: mục 26.1, 26.2. (4) Khôi phục database xong thì thử lại đủ giờ (Đ38). Sửa theo: mục 26.4, 27.3. (5) Nội dung kèm danh sách bản đang bị rút, trường `withdrawn` mới (Đ35). Sửa theo: mục 23.2, 23.3, 24.1, 24.2, 25.1, ADR 0023. (6) Khởi động lại khi bản mới chưa ổn thì về bản trước và xin phép lại (Đ36); sổ của Agent tách "lần nạp đang làm" khỏi "lần đổi gần nhất"; đăng ký lại với cùng server thì giữ sổ (Đ37). Câu "Bật lại thì chạy tiếp bản mới và đếm" của bản trước chỉ còn đúng khi bản mới đã chạy ổn 1 phút. Sửa theo: mục 24.1, 24.4, 24.5, 34. (7) Máy đã chết ba lần vì một bản thì không thử lại bản đó dù có dấu mới (Đ34). Sửa theo: mục 24.2, 25.2, 26.1, 26.5, 27.2, 33. (8) Bản đang phát hành bị tạm dừng mà không có bản trước thì không còn là `none`. Sửa theo: mục 23.2, 28, LLD 9.4 mục 20. (9) `quarantined` có trần 100.000. Sửa theo: mục 26.2, 32. (10) Hai giới hạn ghi rõ: bản trước giữ dấu cũ, nhóm thử bị bản cũ xoá. Sửa theo: mục 23.2, 23.3, 25.4. (11) Thêm Đ33–Đ39 và ca 99–113; sửa ca 38, 49, 63, 94. Sửa theo: mục 20.2, 36, 38, ticket 16–19, 26, 35, [danh mục LLD](README.md). Chưa sửa theo: các tài liệu ở mục 37, chờ duyệt.

**Thay đổi 30/12/2026** Sửa bản nháp mục 20 tới 40 theo review độc lập vòng 3 (9 dòng, 3 dòng chặn; bảng từng dòng ở mục 40). Không có quyết định mới của người dùng; mọi điểm vẫn là đề xuất của người viết, chưa chốt. Phía Agent viết lại thành ba bảng thay vì thêm luật: sổ, thứ tự ưu tiên, định nghĩa lần chết. (1) Dấu quay lại (`returns`), danh sách bản bị rút (`withdrawn`) và sổ "các bản đã rời" gộp thành **lệnh rút**, một phép so cho mọi câu hỏi. Dòng này thay điểm (5) của dòng vòng 2, và bỏ được giới hạn "bản trước giữ dấu cũ" ở điểm (10) của dòng đó. Sửa theo: mục 22, 23.1 tới 23.3, 25.1, 27.1, 27.2, 28, 32, LLD 9.4 mục 20, ADR 0023. (2) Phải rời thì về bản trước trên đĩa ngay; bản đích từng làm Máy chết vẫn tới được (Đ34, Đ40). Sửa theo: mục 24.2. (3) Tắt máy bình thường không bao giờ là một lần chết, `run_id` chỉ đổi sau một lần chết (Đ22, Đ41); khởi động lại thì chạy tiếp bản đang chạy (Đ36, thay điểm (6) của dòng vòng 2). Sửa theo: mục 24.1, 24.4, 26.1, 34. (4) Gói đã hỏng được thử lại 24 giờ một lần khi Agent nói nó không còn bản nào dùng được, trường `no_usable` (Đ42). Sửa theo: mục 24.4, 25.1, 25.2, 26.1. (5) Máy thử im lặng rồi bị gỡ, cài lại hay rời nhóm vẫn là chưa ổn tới khi có người cho qua; Cho đi tiếp gửi kèm số Máy đó (Đ39, Đ43). Sửa theo: mục 20.3, 25.2, 25.3, 26.3 tới 26.5, 33. (6) Lỗi mới xét theo cột `ran_since_failure`. Sửa theo: mục 26.1, 26.2, 32. (7) `Status` mang thêm `seen_mark`, dấu lớn nhất Máy từng thấy. Sửa theo: mục 23.1, 25.1, 26.4, 27.3, 32. (8) Mốc nằm ở tương lai, và đồng hồ thử sau khi đồng hồ nhảy hay database vừa khôi phục. Sửa theo: mục 26.4, 27.3, 27.4. (9) Thêm mục 20.4, bốn điều phải luôn đúng; Đ40–Đ43 và ca 114–128; sửa Đ14, Đ17, Đ22, Đ23, Đ29, Đ32, Đ34, Đ35, Đ36, Đ39 và ca 32, 49, 62, 63, 87, 94, 100, 103–106, 112. Sửa theo: mục 20.2, 36, 38, ticket 16–19, 35, [danh mục LLD](README.md). Chưa sửa theo: các tài liệu ở mục 37, chờ duyệt.

**Thay đổi 30/12/2026** Sửa bản nháp mục 20 tới 40 theo review độc lập vòng 4 (8 dòng, 3 dòng chặn; bảng từng dòng ở mục 40). Không có quyết định mới của người dùng; mọi điểm vẫn là đề xuất của người viết, chưa chốt. (1) Agent báo trong `Status` số lần chết của bản đang chạy; lớn hơn 0 thì Máy là chưa ổn (Đ44). Sửa theo: mục 24.4, 25.1, 26.2, 26.4, 32, 33. (2) 5 phút không có tin là chưa ổn, thay cho 30 phút; và mọi Máy phải báo đều 10 phút mới hết chưa ổn (Đ19, Đ32). Sửa theo: mục 20.3, 26.3, 26.4, 33, 34. (3) `command restored` không đụng tới dòng của từng Máy (Đ45). Sửa theo: mục 27.3. (4) Quên lệnh đó thì lúc khởi động Agent Management tự nhận ra bảng vừa được dựng lại (Đ46); hai kiểu khôi phục chưa nhận ra được là việc mở 9 và 10. Sửa theo: mục 27.3, 32, 35, 39. (5) Hạn nạp không tính lúc Máy ngủ; dấu dừng của Agent ghi từ lúc Windows báo sắp tắt, và tách khỏi sổ của bộ khởi động; tệp chừa chỗ để ghi sổ khi đĩa đầy; hàm thuần đủ năm việc (Đ22, Đ23, Đ41). Sửa theo: mục 24.1, 24.2, 24.4, 24.5. (6) Chạy tiếp và Cho đi tiếp kiểm đúng trạng thái ngay trong SQL. Sửa theo: mục 26.5, 27.1. (7) Mục 20.4 thành năm điều; thêm ca 129–139; sửa ca 79, 109, 118. Sửa theo: mục 20.4, 36, 38, ticket 16–19, 35, ADR 0023. Chưa sửa theo: các tài liệu ở mục 37, chờ duyệt.

**Thay đổi 30/12/2026** **Đã chốt** (tự duyệt, 30/12/2026): mục 20 tới 40, sau bốn vòng review độc lập; ticket 15. Chưa có mã. (1) Cả ba mươi bốn điểm Đ13–Đ46 theo đề xuất; không điểm nào làm khác điều người dùng đã chốt. Sửa theo: Trạng thái, mục 1, 8.1, 14, 16, 20, 20.2. (2) Dòng này giải quyết phần "Chưa sửa theo: các tài liệu ở mục 37, chờ duyệt" của năm dòng trên, trừ những chỗ kể ở cuối dòng. Sửa theo: 04.3 v1.59, 06.1, 06.21, LLD 9.3, [ADR 0023](../adr/0023-hoi-truoc-khi-nap-bo-nhan-dien.md), `GLOSSARY.md`, [danh mục LLD](README.md), ticket 15–19 và 35. (3) Mục 37 ghi lại đúng mục của 04.3: thời hạn giữ ở 12.2, hai tin mới ở 12.3, việc sau khôi phục ở 9.6 và 16. Sửa theo: mục 37. (4) SQL và Protobuf chạy lại trên nhánh đã gộp ticket 10. Sửa theo: mục 40. Chưa sửa theo: các chỗ "cùng mã" ở mục 37 (khối proto của 06.1 và 06.11, 06.19, 06.23, `scripts/proto-sync.sh`, `scripts/lab-restore.sh`, `AGENTS.md`), làm ở ticket 16–19; cột "Ghi ở" của [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md), sửa lúc gộp vào `phase6/dot-1`.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 16): phát hành bộ nhận diện khi chưa có nhóm thử đã có mã ở Agent Management, Agent Gateway, API Gateway, `agent-sim`, trang Gói cập nhật và trang Máy. Không điểm nào đổi điều người dùng đã chốt. (1) Câu SQL trạng thái từng Máy tính lệnh rút một lần cho cả truy vấn thay vì hỏi từng Máy, và đổi bí danh để nối được vào truy vấn trang Máy. Cấu trúc lấy theo khối thay thế ở LLD 9.14 mục 3.3 (ticket 25, chưa review), không lấy phần đánh giá đạt/không đạt và cột `since` của nó. Đã so trên 10.000 Máy: hai câu cho cùng trạng thái; khi có 1.900 lệnh rút không trúng Máy nào thì đếm cả đội từ 5,4–7,0 giây còn 0,14–0,33 giây, đổi lại hỏi một Máy tăng từ khoảng 2 ms lên khoảng 10 ms. Sửa theo: mục 28. Chưa sửa theo: LLD 9.14 (chưa vào nhánh này). (2) Gateway chặn lời xin nạp theo **Agent**, 6 lần trong một phút, đếm qua cả lần nối lại, thay cho "một lời gọi mỗi 10 giây cho một phiên": đếm theo phiên thì nối lại là được đếm từ đầu. Thêm số đo `edr_agent_gateway_content_load_throttled_total`. Sửa theo: mục 25.2, 35. (3) Bảng số lần chết đầy thì ngoài R và P cũng không bỏ gói vừa được đếm: gói có phiên bản thấp nhất mà bị bỏ ngay thì không bao giờ đếm tới ba. Sửa theo: mục 24.1. (4) Gói đã đủ trên đĩa thì Agent không chờ `jitter_seconds`, vì không có lượt tải nào để giãn. Sửa theo: mục 24.3. (5) Phát hành ngay bản đang thử mà danh mục đã đổi nội dung của phiên bản đó thì trả `CONTENT_UNAVAILABLE`: mảnh mới sẽ không được gửi cho Máy nào. Sửa theo: mục 26.5. (6) Đo ở 10.000 Máy (ca 76): mục `content` làm việc xử lý một `Status` tăng từ 2,5 ms lên 3,9 ms (4,4 ms khi mang lỗi); 167 tin mỗi giây chiếm khoảng 65% thời gian của một bên đọc tuần tự. Sửa theo: mục 39 việc 11. (7) `agent-sim` thêm lệnh `content-state` và hai biến. Sửa theo: mục 24.5. (8) Các dòng "cùng mã" của mục 37 thuộc ticket 16 đã sửa: 06.1, 06.11, 06.21, 06.23, `scripts/proto-sync.sh`, `AGENTS.md`, và 04.3 v1.60. Chưa sửa theo: 06.19 (ticket 18), LLD 9.3 và `scripts/lab-restore.sh` cho phần bộ nhận diện của `command restored` (ticket 19). (9) Chưa có trong mã: các RPC Chọn nhóm thử, Tạm dừng, Chạy tiếp, Cho đi tiếp, Bỏ, Quay lại (ticket 17 tới 19); các trường `silent`, `quarantined_files`, `waiting_for`, `unreviewed_*`, `newest_*`, `import_overdue` đã có trong Protobuf nhưng chưa có giá trị và chưa vào JSON (ticket 17, 18). Mốc "100 Agent trong 10 phút" chưa đo, cần một bài ở `lab-load`. Sửa theo: mục 24.3.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi gộp ticket 12 vào ticket 16): hai luật đếm lần chết chạy cùng nhau. (1) Mốc chờ trước khi khởi động lại để nâng cấp Agent đổi từ "R nạp đủ 1 phút" thành "R chưa tin được phải chạy yên đủ 10 phút, bằng thời gian chạy thử", vì mốc cũ để bộ nhận diện chết sau hai phút làm bản Agent mới bị ghi là hỏng. Sửa theo: mục 24.4, 36 (ca 94), 37, [06.21 mục 8.3](21-nang-cap-agent.md#83-tải-và-cài). (2) Nói rõ Agent tự khởi động lại để nâng cấp là dừng sạch. Sửa theo: mục 24.4. (3) Thêm ca 140. Sửa theo: mục 36. Chưa sửa theo: không.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 17 của Phase 6): nhóm thử, đồng hồ thử và tự ra mọi Máy đã có mã. (1) Câu "chưa ổn" bọc trong `COALESCE(…, true)`: thiếu một mốc để so thì Máy là chưa ổn, không rơi ra ngoài phép đếm. Sửa theo: mục 26.4. (2) Trước ticket 18, lượt quét chỉ làm theo kết luận `release`; mọi lý do giữ đều để bản đứng chờ. Trang nói "không tự ra được" khi có Máy nạp lỗi hay quá 10 tệp bị cách ly, chưa hứa giờ giữ lại và chưa có nhãn "nhóm thử" ở trang Nhóm, con số "N Máy" ở hộp Phát hành, hai bộ lọc chưa ổn ở danh sách Máy hay số đo `content_held`. Sửa theo: không. Chưa sửa theo: mục 25.2, 33, 35 (ticket 18). (3) Hai nút phát hành của Console gửi tới `/content-releases` và `/content-releases/release-now`, không đúng tuyến của mục 25.3, nên bấm không được; đã sửa mã theo tài liệu. Sửa theo: không cần.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 18 của Phase 6): giữ lại, Cho đi tiếp, Bỏ, hai loại cảnh báo và lượt dọn đã có mã. Không bảng nào đổi. (1) `ContentRollout` thêm `trial_group_machines` cho câu "Vào nhóm thử CNTT, 10 Máy"; `ContentRelease` thêm `hold_due_at`, vì trang không tự tính được hạn giữ lại: Cho đi tiếp và lần dịch vụ chạy lại dời mốc. Sửa theo: mục 25.2, 33. (2) `ContentLoad` thêm `unsure_reason` và `reported_at`; dòng chưa ổn luôn có `state` là `silent`. Sửa theo: mục 25.2. (3) `quarantined_files` là số hiện tại, kể cả phần đã cho qua, chỉ có ở bản đang thử, không dừng lại lúc giữ; số đã làm bản bị giữ là `unreviewed_files`. Sửa theo: mục 25.2. (4) Trang không ghi giờ ở câu "Vừa nối lại": `reported_at` là giờ của `Status` gần nhất, không phải giờ nối lại. Sửa theo: mục 33. (5) Máy đang bị giữ lại vẫn được đếm đủ ở dòng của bản thử (số Máy, đã nạp, lỗi, không thử lại), dù server không giao bản đó thêm cho ai. Sửa theo: không cần. (6) Cho đi tiếp một bản mà gói đã rời kho thì được; không Máy nào nhận thêm, và 24 giờ sau bản bị giữ lại nếu gói vẫn thiếu. Sửa theo: không cần. Phần "Chưa sửa theo" của dòng ticket 17 (mục 25.2, 33, 35) đã giải quyết.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 19 của Phase 6): Tạm dừng, Chạy tiếp, Quay lại và việc giữ lại sau khôi phục đã có mã. Không bảng nào đổi. (1) Tạm dừng một bản đã tạm dừng nhận `RELEASE_ENDED`; bản đang bị giữ vẫn tạm dừng được. Sửa theo: không cần. (2) Bản đang phát hành bị tạm dừng vẫn đếm Máy, đã nạp, lỗi và không thử lại: tính mọi Máy đang quản lý trừ Máy đang được giao bản thử. Sửa theo: không cần. (3) Lúc khôi phục, kiểm toán ghi `content.hold` khi bản đang thử mới bị giữ và `content.pause` với lý do `restored`. Câu kiểm lúc khởi động mà lỗi thì Agent Management không khởi động, để không giao bản từ một bản sao chưa được giữ. Sửa theo: không cần. (4) Trang: nút Tạm dừng và Chạy tiếp kèm số phiên bản, không hỏi lại; bản bị giữ không có nút Chạy tiếp; bản đang thử bị tạm dừng có câu riêng; nút Quay lại cũng tắt khi gói của bản trước không còn trong kho; đường tới trang Sự kiện lọc `class_uid` 7002 (Khắc phục tệp, gồm cả khôi phục và xoá) vì trang chưa lọc được riêng việc cách ly. Sửa theo: không. Chưa sửa theo: mục 33.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, đo cho ticket 16 của Phase 6): mốc "100 Agent lên bản mới trong 10 phút" của Q35 đã đo, đạt ở 300,5 giây. (1) Thay ước lượng bằng số đo và nêu phần bài đó không đo. Sửa theo: mục 24.3, 40.

**Thay đổi 02/01/2027** Theo review độc lập vòng 5 của [LLD 9.14](09-14-dashboard-va-so-lieu-theo-ngay.md#188-review-độc-lập-vòng-5) (tự duyệt, 02/01/2027): sửa một lỗi ở mục 28. Máy từng nạp hỏng một bản rồi chạy tốt một bản **cao hơn** không còn là `failed` khi bản để so lùi về đúng bản từng hỏng. Mã `contentStateJoin` của ticket 16 đang mang lỗi này, nên trang Máy có thể ghi sai "Không nạp được bản mới". Sửa theo: mục 28. Chưa sửa theo: mã, và một ca kiểm trên mã thật (ticket 26).

**Thay đổi 02/01/2027** Theo [LLD 9.14](09-14-dashboard-va-so-lieu-theo-ngay.md#35-máy-nợ-gì-từ-lúc-nào) đã duyệt (tự duyệt, 02/01/2027), từ Q45 (người dùng, 30/12/2026) và Q47 (người dùng, 02/01/2027). Hạn 3 ngày của bộ nhận diện đếm từ lúc Máy bắt đầu đi sau, không phải từ `effective_from`. Tạm dừng thì hạn đứng lại, Chạy tiếp thì **đếm tiếp**, không tính lại từ đầu. Sửa theo: mục 20.2 (dòng Q24), 20.3, 26.5, 28, 30, ca 67, việc mở 8. Chưa sửa theo: mã (`clate` trong `contentStateJoin`) và chú thích `overdue` ở khối Protobuf mục 25.2, ticket 26 sửa cùng lúc; tới khi đó mã còn tính lại 3 ngày sau mỗi lần Chạy tiếp.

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
- Phát hành bộ nhận diện, nhóm thử, tạm dừng, quay lại bản trước, nhắc 7 ngày: [phần hai](#phần-hai--phát-hành-bộ-nhận-diện) của LLD này, từ mục 20.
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
- Agent Management trả lời mỗi gói đang được dùng vào việc gì: đang là đích, đang phát hành, đang thử, là bản trước. Phần này viết ở 06.21, và ở [mục 29](#29-trả-lời-update-service) cho bộ nhận diện; trước đó nó luôn trả lời là không dùng. Câu trả lời gồm cả phiên bản đang được dùng mà không có trong danh sách, để trang ghi được "Thiếu tệp, đang là phiên bản đích". Update Service lưu câu trả lời cuối để hiện trên trang; gói không có trong câu trả lời là không ai dùng.
- Phiên bản đang là đích mà không còn trong danh mục thì Agent Management không giao mục đó cho Agent và Console nói rõ; chi tiết ở 06.21.
- Lời nhắc 7 ngày (Q28) cần giờ của lần nhập bộ nhận diện gần nhất. Phần bộ nhận diện lấy giờ này từ `imported_at` của danh mục rồi giữ một mốc riêng ([mục 30](#30-cảnh-báo)), vì dòng danh mục mất khi gói bị xoá.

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

**Thứ tự nâng cấp.** Identity & Access (nhận `service` mới của kiểm toán và hai quyền) → `postgres-provision`, `redpanda-config`, `internal-ca-init` (cấp database, tài khoản, chứng chỉ) → Agent Management → Detection engine → Agent Gateway (volume mới, tuyến `/pkg/content/`) → Update Service → API Gateway. Sai thứ tự thì bên nhận bản cũ từ chối kết nối của Update Service, vòng báo ghi log và thử lại sau một phút. Phần phát hành bộ nhận diện có thứ tự riêng, ở [mục 35](#35-cấu-hình-số-đo-triển-khai).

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

Đã sửa ngày 30/12/2026, trừ các dòng ghi "cùng mã". Bảng này là của mục 1 tới 19; của phần phát hành bộ nhận diện ở mục 37.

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

# Phần hai · Phát hành bộ nhận diện

Mục 20 tới 40 là phần hai của LLD này, viết cho [ticket 15](../../.scratch/phase-6-cap-nhat-bao-cao/issues/15-lld-bo-nhan-dien-va-lop-bao-ve.md). **Trạng thái: đã duyệt (tự duyệt, 30/12/2026, sau bốn vòng review độc lập), chưa có mã; làm theo mục 38.** Mục 1 tới 19 chỉ thêm các chỗ dẫn tới phần này.

## 20. Mục tiêu và ranh giới

Xong phần này, người dùng làm được:

- Administrator bấm Phát hành, bản mới tới nhóm thử trước. Ổn thì sau 4 giờ tự ra mọi Máy.
- Bản làm hỏng Máy thử hay bắt nhầm hàng loạt thì đứng lại ở nhóm thử, và SOC có một cảnh báo.
- Tạm dừng một bản, đưa mọi Máy về bản trước **khi còn bản trước** (mục 27.2 ghi những lúc không còn), hoặc phát hành ngay kèm lý do.
- Trang Máy nói rõ Máy đang chạy bản nào, và lọc được Máy còn dùng bản cũ.
- Máy chỉ tải những tệp đã đổi. Không Máy nào tự lùi về bản cũ sau khi khôi phục database.

**Phần dễ sai nhất** là hai câu hỏi: khi nào một bản được tự ra mọi Máy (mục 26.4), và khi nào một Máy được lùi (mục 23.3, 24.2). Sai câu đầu thì bản hỏng lan ra cả tổ chức mà không ai bấm gì. Sai câu sau thì Máy mất bộ nhận diện mới, hoặc không rời được bản xấu.

**Ngoài phần này:**

- Lớp bảo vệ đang bật hay tắt: [LLD 9.4 mục 18 trở đi](09-04-ket-qua-bao-ve-tai-may.md#18-tình-trạng-lớp-bảo-vệ-mục-tiêu-và-ranh-giới). Tách ra vì đó là kết quả bảo vệ tại Máy, thuộc luồng 9.4 đã có LLD, và ticket 20 làm song song được.
- Bốn khối dashboard, sáu tiêu chí Máy không đạt: LLD của ticket 25. Dữ liệu chúng đọc ở mục 28.
- Tự ngừng một bản **sau khi** đã ra mọi Máy: spec không có. Q20 chỉ nói về phần mềm Agent. Từ lúc đó người trực thấy lỗi ở trang và bấm Tạm dừng hoặc Quay lại.
- Tải bộ nhận diện từ Internet: Q2 không chọn.

### 20.1 Quyết định đã chốt

**Đã chốt** (người dùng, 29/12/2026; Q37 và Q39 ngày 30/12/2026).

| Q | Nội dung dùng ở đây | Mục |
| --- | --- | --- |
| 2, 31 | Chỉ nhập bằng tệp. Nhập là cất vào kho; **Phát hành** mới bắt đầu thử; **Phát hành ngay** bỏ qua nhóm thử và phải có lý do | 27.1 |
| 4 | Agent chỉ tải tệp đã đổi | 24.3 |
| 6 | Nhóm thử trước, sau thời gian thử thì tự ra mọi Máy. Chưa chọn nhóm thử thì ra thẳng và Console nhắc | 26, 27.1 |
| 13 | Chỉ Administrator thao tác, ba vai trò cùng xem, mọi thao tác vào kiểm toán | 31 |
| 16 | Đi qua đường policy. Agent không khai thì là "Agent chưa hỗ trợ" | 23, 25.4 |
| 17 | Kho giữ bản đang phát hành, bản trước và bản đang thử | 29 |
| 21 | Giờ thử tính từ lúc Máy đầu tiên của nhóm thử báo đã nạp, mặc định 4 giờ, chỉnh 1–72 giờ. Giữ lại kèm cảnh báo khi sau 24 giờ chưa Máy nào nạp, có Máy nạp lỗi, hoặc có quá 10 tệp bị cách ly trong thời gian thử | 26 |
| 22 | Tạm dừng: Máy chưa nhận thì thôi, Máy đã nhận vẫn dùng. Quay lại bản trước: mọi Máy về bản trước, bản lỗi bị đánh dấu và không tự phát hành lại | 27 |
| 24 | Máy không đạt khi sau 3 ngày chưa lên bản đang phát hành. Đếm thế nào: Q45, Q47 và [LLD 9.14 mục 3.5](09-14-dashboard-va-so-lieu-theo-ngay.md#35-máy-nợ-gì-từ-lúc-nào) | 28 |
| 28 | Quá 7 ngày không nhập bộ nhận diện mới thì cảnh báo mức Trung bình | 30 |
| 33 | Nhóm thử gồm nhóm con. Phát hành bản khác lúc đang thử thì bản mới thay chỗ và tính giờ lại. Chỉ nhắc 7 ngày sau lần nhập đầu tiên | 26, 27.1, 30 |
| 35 | 300 MB, đổi 2 trong 100 tệp, 100 Agent: xong trong 10 phút | 24.3 |
| 37 | Sau khi khôi phục database thì khoá mọi việc nâng cấp Agent tới khi Administrator xác nhận. Câu hỏi là về phần mềm Agent; bộ nhận diện theo cùng nguyên tắc (Đ20) | 27.3 |
| 39 | Máy thử nạp bản mới rồi im lặng thì bản đó không tự ra mọi Máy: đợi thêm tối đa 24 giờ rồi giữ lại và báo | 20.3, 26.4 |

### 20.2 Các điểm duyệt cùng phần này

**Đã chốt** (tự duyệt, 30/12/2026): cả ba mươi bốn điểm theo đề xuất, sau bốn vòng review độc lập (mục 40). Không điểm nào làm khác điều người dùng đã chốt. Đ39 là cách làm của Q39 (người dùng, 30/12/2026); Đ20 theo cùng nguyên tắc với Q37.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ13 | Agent tải xong thì hỏi server ngay trước khi thay bản đang chạy. Server ghi lại rồi mới cho (mục 24.4, [ADR 0023](../adr/0023-hoi-truoc-khi-nap-bo-nhan-dien.md)) | Bản làm Agent chết ngay khi nạp không để lại dấu vết nào. Máy đã nhận policy vẫn nạp bản vừa bị tạm dừng |
| Đ14 | Agent chỉ rời một bản khi có **lệnh rút** mới hơn dấu của bản đó: "mọi bản cao hơn X, dùng theo dấu cũ hơn M, thì thôi dùng" (mục 23.3) | Khôi phục database là mọi Máy lùi theo. Hoặc Máy tắt lúc bỏ một bản xấu thì ở lại bản đó mãi |
| Đ15 | Agent báo bản đang chạy và lỗi gần nhất trong mỗi `Status`, không dùng kết quả áp policy (mục 25.1) | Mỗi lần nội dung mục này được gửi lại, server quên Máy đang chạy bản nào |
| Đ16 | Tạm dừng bản đang phát hành thì Máy chưa có nó nhận **bản trước** (mục 23.2) | Máy cài mới lúc đang tạm dừng không có bộ nhận diện nào |
| Đ17 | **Bỏ bản này** ở bản đang thử là đánh dấu lỗi và sinh một lệnh rút: Máy thử đã nạp thì rời, về bản trước trên đĩa hoặc bản đang phát hành (mục 23.3, 27.1) | Bỏ rồi mà Máy thử vẫn chạy bản xấu, không có nút nào đưa chúng về |
| Đ18 | Đồng hồ thử chỉ chạy khi bản đang được thử thật: không tính quãng trước lần bấm, quãng bị giữ, quãng tạm dừng. Một Máy lỗi chỉ giữ một bản lại một lần (mục 26.4, 26.5) | Bị giữ quá 4 giờ rồi bấm Cho đi tiếp là ra mọi Máy ngay. Hoặc bấm Cho đi tiếp xong lại bị giữ vì đúng lỗi vừa xem |
| Đ19 | Đồng hồ PostgreSQL nhảy thì thử lại từ đầu (mục 27.4). Máy thử chưa **báo đều 10 phút** tới tận lúc đó thì là chưa ổn, và phải có ít nhất một Máy khoẻ thì bản mới tự ra (mục 26.4) | Đồng hồ nhanh một ngày là bản mới ra mọi Máy sau vài phút thử. Redpanda dừng qua lúc hết giờ thử, hay Máy thử vừa nối lại mạng, thì tin báo lỗi còn nằm chờ mà bản vẫn ra |
| Đ20 | `command restored` giữ bản đang thử và tạm dừng bản đang phát hành, chờ người xem (mục 27.3), cùng nguyên tắc với Q37 | Bản đã bị bỏ sau lúc sao lưu tự ra mọi Máy lần nữa |
| Đ21 | Đếm **sự kiện** cách ly nhận được từ lúc Máy đầu tiên được phép nạp, và số Agent tự đếm trong `Status`; mỗi Máy lấy số lớn hơn. Không đếm bản kê (mục 26.3) | Đếm bản kê thì 200 tệp cách ly từ tháng trước làm bản mới bị giữ oan. Chỉ đếm sự kiện thì đường sự kiện kẹt là bản bắt nhầm hàng loạt vẫn ra |
| Đ22 | Agent giữ hai bản trên đĩa. Windows, Agent hay công cụ quét chết đột ngột ba lần trước khi bản đó chạy yên đủ **8 giờ cộng dồn** thì tự về bản cũ và báo lỗi. Tắt máy bình thường không bao giờ tính, kể cả khi Windows tắt công cụ quét trước Agent. Nạp quá 10 phút chưa xong cũng là lỗi, không tính lúc Máy ngủ (mục 24.4) | Một bản hỏng làm Máy mất bảo vệ cho tới khi có người tới tận nơi. Đếm cả lần tắt bình thường, hay đếm mãi, thì bản tốt bị đuổi oan |
| Đ23 | Ba **quãng chạy** đã xin nạp cùng một quyết định mà không quãng nào có kết quả thì server thôi cho phép và ghi lỗi. Quãng chạy đổi sau mỗi lần chết, và chỉ khi đó (Đ41). Máy không còn bản nào thì vẫn được thử lại 24 giờ một lần (mục 26.1) | Máy chết quá sớm để tự đếm thì nạp lại bản hỏng mãi, và server không biết |
| Đ24 | Lúc ra mọi Máy, Agent chờ ngẫu nhiên tối đa 5 phút. Nhóm thử và quay lại thì không chờ (mục 23.2) | Cả tổ chức cùng nạp một lúc. Hoặc chờ cả khi đang gấp |
| Đ25 | Nhóm thử không được là nhóm gốc. Nhóm đang dùng để thử thì không xoá được (mục 27.1) | Thử trên mọi Máy cùng lúc thì không còn là thử |
| Đ26 | Bản bị giữ lại là cảnh báo mức Trung bình. Lời nhắc 7 ngày lặp tối đa mỗi 7 ngày (mục 30) | Mức Cao cho việc chưa lan ra ngoài nhóm thử. Hoặc nhắc một lần rồi im cả năm |
| Đ27 | Dòng theo từng Máy giữ 30 ngày sau khi lần phát hành kết thúc; lần phát hành giữ mãi (mục 32) | Mỗi bản thêm một dòng cho mỗi Máy, một năm hàng triệu dòng |
| Đ28 | Bản mới ra mọi Máy lúc bản đang phát hành **đang bị tạm dừng** thì bản bị dừng kết thúc, bản trước cũ vẫn là bản trước (mục 26.5) | Tạm dừng bản mới hay bấm Quay lại là mọi Máy được giao đúng bản mà người ta đã dừng vì nghi hỏng |
| Đ29 | Tự về bản cũ thì không bao giờ về một bản **bị rút**. Không còn bản nào để về thì chạy không có bộ nhận diện, và thử lại bản được giao 24 giờ một lần (mục 24.2) | Máy tự quay về đúng bản xấu mà người dùng vừa bảo mọi Máy rời |
| Đ30 | Cho đi tiếp gửi kèm số lỗi và số tệp người bấm đang thấy. Tình hình đã xấu hơn thì phải xem lại (mục 26.5) | Người bấm xem 1 lỗi, trong lúc đó thêm 5 Máy lỗi, và một lần bấm cho qua cả 6 |
| Đ31 | Agent chưa báo được một lần lỗi cho server thì chưa xin nạp gì thêm (mục 24.2) | Máy lỗi lúc mất mạng, nối lại thì nạp ngay bản mới và lỗi cũ bị xoá trước khi ai biết |
| Đ32 | Máy đã được phép nạp mà vẫn chạy bản khác thì không được tính là ổn (mục 26.4). Vừa được phép hay vừa nạp chưa đủ nửa giờ, 5 phút nay không có tin, và vừa nối lại chưa báo đều đủ 10 phút, cũng vậy | Công cụ quét treo lúc nạp ở 9 trên 10 Máy thử, Agent vẫn báo về đều, và bản treo ra mọi Máy. Hoặc chín Máy chết 20 phút trước khi hết giờ thử, và bản ra đúng giờ |
| Đ33 | Người đã cho qua một lỗi của một Máy, rồi Máy đó hỏng **vì lý do khác**, hoặc chạy được rồi mới hỏng: đó là lỗi mới, bản bị giữ lần nữa (mục 26.2) | Máy được cho qua vì hết đĩa, sau đó chết ba lần vì chính bản này, mà bản vẫn ra mọi Máy |
| Đ34 | Bản đã làm một Máy chết ba lần thì Máy đó không thử lại, dù có dấu mới. Riêng Máy **không còn bản nào dùng được** (không có bản đang chạy, hoặc bản đang chạy đã bị rút mà không có bản trước dùng được) thì thử lại 24 giờ một lần (mục 24.2, 26.1) | Mỗi lần có người bấm Cho đi tiếp là các Máy đó chết thêm ba lần |
| Đ35 | Nội dung giao cho **mọi** Máy kèm tối đa 16 lệnh rút còn hiệu lực. Agent chép vào sổ và dùng một phép so cho cả ba câu hỏi: phải rời không, được tự về không, được nạp không (mục 23.3, 24.2) | Máy tắt lúc bản 3 bị rút, bật lên thì lên thẳng bản 4. Bản 4 hỏng là nó tự về bản 3 |
| Đ36 | Agent khởi động lại thì **chạy tiếp bản đang chạy**, kể cả khi bản đó vừa nạp vài giây trước. Lần nạp còn dở thì bỏ và xin phép lại (mục 24.4). Đổi ở vòng 3; trước đó bản chưa chạy đủ 1 phút thì về bản trước | Tắt máy đúng phút đầu là về bản trước, mà bản trước có thể đã bị rút: Máy mất bộ nhận diện chỉ vì tắt máy |
| Đ37 | Đăng ký lại với **cùng server** thì Agent giữ nguyên sổ (mục 24.1) | Sổ mất dấu đã theo, nên một lệnh quay lại cũ làm Máy hạ bản lần nữa |
| Đ38 | Sau khi khôi phục database, Cho đi tiếp là thử lại **đủ giờ** (mục 27.3) | Bản sao lấy 11 giờ trước thì 11 giờ đó được tính là đã thử, và bản ra mọi Máy sau 10 phút |
| Đ39 | Máy báo lỗi, cách ly tệp, hay **im lặng** sau khi nạp rồi mới bị gỡ, cài lại hoặc rời nhóm thử thì **vẫn tính**, tới khi có người xem số đó và bấm Cho đi tiếp (mục 26.3, 26.4) | Máy hỏng được cài lại là bằng chứng biến mất, và bản tự ra mà không ai xem |
| Đ40 | Máy phải rời bản đang chạy thì về bản trước trên đĩa **ngay**, không tải, không hỏi. Không có bản trước dùng được thì nạp bản được giao, kể cả khi bản đó từng làm Máy này chết (mục 24.2) | Quay lại và Bỏ không tới được đúng những Máy cần nó nhất: Máy mất mạng, đĩa đầy, hay từng chết vì bản đích |
| Đ41 | `run_id` đổi sau **mọi** lần chết ghi vào sổ, và chỉ khi đó; dừng sạch thì giữ nguyên (mục 24.1) | Tắt máy bình thường ba lần lúc đang nạp là server coi như Máy chết lặng, và từ chối mãi |
| Đ42 | Agent tự nói trong `ContentLoadRequest` là nó không còn bản nào dùng được (`no_usable`), server không tự suy ra (mục 24.4, 26.1) | Sau khi khôi phục database, server quên lệnh rút mà Máy còn nhớ, nên từ chối đúng Máy đang cần thử lại |
| Đ43 | Hết giờ thử, một Máy thử đang tốt phải là bản cài **còn dùng**. Máy đã gỡ không được tính là bằng chứng tốt (mục 26.4) | Máy tốt duy nhất đã bị gỡ vài phút trước mà bản vẫn ra nhờ nó |
| Đ44 | Agent báo trong mỗi `Status` **số lần chết** của bản đang chạy. Lớn hơn 0 thì Máy là chưa ổn, tới khi bản đó chạy yên đủ 8 giờ. Cho đi tiếp không xoá số đó (mục 25.1, 26.4) | Bản làm cả nhóm thử sập một lần, Máy tự bật lại, và server thấy mười Máy tốt: bản tự ra mọi Máy rồi mới làm chúng sập |
| Đ45 | `command restored` không đụng tới dòng nào của từng Máy (mục 27.3) | Chín Máy đã chết lúc nạp bị xoá khỏi phép tính, và chạy đúng lệnh lại tệ hơn quên lệnh |
| Đ46 | Lúc khởi động, Agent Management nhận ra bảng của nó vừa được dựng lại từ một bản sao mà chưa ai chạy `command restored`, và tự chạy phần của lệnh đó dành cho bộ nhận diện (mục 27.3) | Quên một lệnh là một bản đã bị bỏ có thể tự ra mọi Máy |

### 20.3 Máy thử im lặng, và các chỗ làm rõ quyết định của người dùng

**Đã chốt** (người dùng, 30/12/2026, Q39): Máy thử nạp bản mới rồi im lặng thì bản đó không tự ra mọi Máy. Hết giờ thử thì đợi thêm tối đa 24 giờ; vẫn vậy thì giữ lại và báo. Q21 có ba lý do giữ lại, đây là lý do thứ tư. Gỡ, cài lại hay chuyển nhóm một Máy đang im không làm nó thôi được tính: chỉ một người bấm **Cho đi tiếp** sau khi thấy con số đó mới bỏ qua được (Đ39).

Cách làm ở mục 26.4: hết giờ thử, phải có ít nhất một Máy thử đang chạy bản mới và báo đều, và số Máy **chưa ổn** không quá 20%. Dưới 2 Máy chưa ổn thì bỏ qua, vì một Máy tắt là chuyện hằng ngày. Người dùng nên biết năm hệ quả:

- Máy thử tắt vì tan làm thì **5 phút sau** là chưa ổn, vì server không phân biệt được với Máy chết. Từ 2 Máy thử trở lên và quá 20% đang tắt lúc hết giờ thử thì bản mới ra muộn hơn, thường là sáng hôm sau. Bấm Phát hành chiều thứ Sáu thì tối thứ Bảy bản đó bị giữ lại, vì cả cuối tuần Máy thử đều tắt. Muốn nhanh thì bấm Phát hành ngay.
- Máy thử sập hay mất điện một lần rồi bật lại thì vẫn là chưa ổn, tới khi bản mới chạy yên đủ 8 giờ trên Máy đó. Từ 2 Máy trở lên và quá 20% cùng bị như vậy thì bản ra muộn hơn khoảng một ngày làm việc.
- Nhóm thử lúc nào cũng có hơn 20% số Máy tắt thì bản tốt vẫn bị giữ lại sau 24 giờ. Nên chọn nhóm gồm các Máy bật đều.
- Chết đúng 1 Máy, hay chết từ 20% trở xuống, thì bản **vẫn ra** mọi Máy. Các Máy chết trong 5 phút cuối cùng của giờ thử cũng không chặn được bản, vì server chưa kịp biết.
- Cài lại từ 2 Máy thử trở lên và quá 20%, dù chúng khoẻ, thì bản cũng bị giữ sau 24 giờ. Server không phân biệt được cài lại vì hỏng với cài lại vì chuyện khác. Người trực xem rồi bấm Cho đi tiếp.

**Chín chỗ phần này nói rõ hơn chữ của người dùng.** **Đã chốt (tự duyệt, 30/12/2026):** không chỗ nào lấy đi điều đã hứa, nên không phải hỏi lại.

| Q | Chỗ làm rõ | Vì sao không đổi điều đã hứa |
| --- | --- | --- |
| 21 | Thêm hai lý do giữ `package_missing` và `restored`; đồng hồ thử đứng lại khi bản bị giữ hay tạm dừng (Đ18) | Chỉ làm bản mới ra muộn hơn và có người xem, không bao giờ sớm hơn 4 giờ |
| 22 | Tạm dừng thì Máy chưa nhận được giao **bản trước** (Đ16) | Máy đó vẫn không nhận bản đang dừng, đúng "Máy chưa nhận thì thôi"; nó chỉ không bị bỏ trống |
| 6 | "Luôn quay lại được bản trước" có bốn lúc **không** làm được: chưa từng có bản trước; vừa Quay lại xong một lần; bản đầu tiên bị dừng rồi bị thay; gói của bản trước không còn trong kho vì mất tệp hay gỡ khoá công khai | Đó là hệ quả của Q17: kho chỉ giữ bản đang phát hành, bản trước và bản đang thử. Trang nói rõ trước khi bấm (mục 33) |
| 22 | Bỏ bản đang thử khi chưa phát hành bản nào thì Máy thử ở lại bản đó, tới lần phát hành hay lần thử sau (Đ17) | Không có bản nào để về. Có bản mới là chúng rời ngay (mục 24.2 dòng 5) |
| 22, 37 | Sau khi khôi phục database, bản đang thử bị giữ và bản đang phát hành tạm dừng tới khi có người bấm (Đ20) | Cùng nguyên tắc người dùng đã chọn cho phần mềm Agent ở Q37 |
| 33 | Nhóm thử không được là nhóm gốc (Đ25) | Nhóm gốc là mọi Máy. Muốn ra thẳng thì bỏ chọn nhóm thử, như Q6 đã cho |
| 28, 33 | "Bộ nhận diện mới" ở lời nhắc 7 ngày là phiên bản **cao hơn**; nhắc lại tối đa mỗi 7 ngày (Đ26) | Nhập lại bản cũ không làm Máy nào được bảo vệ tốt hơn |
| 24 | Bản đang phát hành bị tạm dừng thì so Máy với bản trước, và hạn 3 ngày đứng lại; Chạy tiếp thì đếm tiếp (Q47, mục 28) | Server đang không cho Máy lên bản đó, nên không chê Máy vì việc đó. Phần đã đếm trước lúc tạm dừng vẫn giữ, nên Máy kẹt không thoát hạn nhờ một lần Tạm dừng |
| 22 | Sau Quay lại, trang dẫn tới Máy có tệp bị cách ly bằng hai đường: danh sách Máy của lần thử, và trang Sự kiện đã lọc (mục 33) | Chưa có trang danh sách cách ly cho cả tổ chức; hai đường này tới được đủ Máy |

Phần này không còn câu nào chờ người dùng.

### 20.4 Năm điều phải luôn đúng

Mọi luật ở mục 23 tới 27 phục vụ năm điều này. Sửa một luật thì kiểm lại cả năm; mô hình ở mục 40 soát chúng ở mọi trạng thái nó đi qua.

| Điều phải đúng | Nhờ đâu | Ca |
| --- | --- | --- |
| Máy đã nhận lệnh rút không ở lại bản bị rút khi có một bản khác dùng được | Một phép so ở mục 23.3; dòng 4 tới 6 của bảng ở mục 24.2 | 103, 112, 114, 120, 123, 127, 136 |
| Tắt máy bình thường bao nhiêu lần cũng không làm Máy mất bộ nhận diện, không bị tính là lỗi, không bị từ chối mãi | Một định nghĩa lần chết và một dấu dừng ở mục 24.4; `run_id` theo quãng chạy; hạn nạp không tính lúc ngủ | 115, 119, 121, 133, 134 |
| Gỡ, cài lại hay chuyển nhóm một Máy không làm bản đang bị giữ, hay chưa đủ điều kiện, tự ra mọi Máy | Một câu cho từng Máy thử ở mục 26.4; chỉ nút Cho đi tiếp mới bỏ qua được | 49, 100, 117, 118, 124 |
| Bản đã làm chết từ 2 Máy thử trở lên và quá 20% thì không tự ra mọi Máy, **dù các Máy đó đã bật lại**, và dù database vừa được khôi phục | Số lần chết Agent báo, và 5 phút không có tin là chưa ổn (mục 26.4). Hai chỗ hở đã biết, ghi ở mục 26.4: chết trong 5 phút cuối, và chết sau khi bản đã chạy yên đủ 8 giờ | 129, 130, 131, 132, 139 |
| Trạng thái nào cũng có đường ra, bằng thời gian hoặc bằng một nút trên trang | Các hạn 24 giờ ở mục 26.1 và 26.4; các nút ở mục 27; lời nhắc sau khi khôi phục ở mục 33 | 43, 48, 78, 84, 87, 116, 130, 137, 138 |

## 21. Ví dụ xuyên suốt và thành phần

Ngày 14/01, giờ Việt Nam. Đang phát hành `2026.107.1`, bản trước là `2026.105.1`. Nhóm thử là "CNTT" có 10 Máy tính cả nhóm con, thời gian thử 4 giờ. Tổ chức có 1.000 Máy.

1. 08:50 `quantri` nhập `2026.112.1`, 300 MB gồm 100 tệp. Trang ghi **Trong kho**. Không Máy nào nhận gì.
2. 09:10 `quantri` bấm **Phát hành**. Hộp xác nhận ghi "Vào nhóm thử CNTT, 10 Máy. Ổn thì tự ra mọi Máy sau 4 giờ tính từ lúc Máy đầu tiên nạp xong". Trạng thái là **Đang thử**.
3. IT-01 nhận mục policy, so 100 mã băm: 98 tệp chép từ bản đang có, 2 tệp phải tải, 6 MB. 09:12 đủ tệp, IT-01 hỏi "tôi nạp được không". Server ghi lại rồi trả lời được. IT-01 thay bản, báo đang chạy `2026.112.1`. Đồng hồ thử chạy từ 09:12, sớm nhất 13:12 thì ra mọi Máy.
4. 10:00 nhóm thử đã cách ly 11 tệp kể từ 09:12. Lượt quét kế tiếp giữ bản này lại: 8 Máy đã nạp vẫn dùng, 2 Máy chưa nạp thì thôi. SOC có một cảnh báo mức Trung bình.
5. 10:40 `quantri` xem 11 tệp, đều là mã độc thật, rồi bấm **Cho đi tiếp**. Đồng hồ thử đã đứng 40 phút nên giờ sớm nhất dời tới 13:52.
6. 13:52 cả 10 Máy thử đang chạy bản mới và báo về đều. `2026.112.1` thành **Đang phát hành**, `2026.107.1` thành **Bản trước**, `2026.105.1` không còn ai cần và rời kho sau một giờ. Mỗi Máy còn lại chờ ngẫu nhiên tối đa 5 phút rồi tải 2 tệp.
7. 14:00 có 300 Máy đã nhận. Phòng Kế toán báo phần mềm của họ bị cách ly. `quantri` bấm **Tạm dừng**: 690 Máy còn lại không nhận nữa, 300 Máy kia vẫn dùng.
8. 14:05 `quantri` bấm **Quay lại bản trước**, ghi lý do. `2026.107.1` lại là Đang phát hành, `2026.112.1` thành **Đã đánh dấu lỗi**. Máy còn giữ bản trước trên đĩa nên đổi ngay, không tải gì. Tệp đã cách ly nhầm thì `quantri` khôi phục ở trang từng Máy.
9. KT-20 tắt máy từ 13:58 khi đang chạy `2026.112.1`. Sáng hôm sau bật lên, nó nhận lệnh rút "mọi bản cao hơn `2026.107.1`" có dấu mới hơn dấu của bản nó đang chạy, nên về `2026.107.1` ngay, không phải tải.

Không thêm container, topic hay kho.

| Bên | Phần thêm |
| --- | --- |
| Agent Management | Các bảng ở mục 32, mục policy `content`, lượt quét 15 giây, `AgentContentService`, câu trả lời cho Update Service, một câu lúc mở phiên, một câu lúc xoá nhóm và một câu lúc khởi động |
| Agent Gateway | Chuyển tiếp `ContentLoadRequest`, chép cờ `accepts_content_load`. Đường tải `/pkg/content/` đã có ở mục 9.6 |
| Alert Management | Hai loại cảnh báo hệ thống mới (mục 30) |
| API Gateway, Console | Các tuyến ở mục 25.3, trang ở mục 33 |
| `agent-sim` | Tải theo tệp đổi, hai bản trên đĩa, `behavior.json` trong gói lab (mục 24.5) |

Update Service không đổi gì ngoài việc lần đầu nhận được câu trả lời thật ở mục 8.1.

## 22. Trạng thái

Mỗi lần phát hành là một dòng ở `content_release`. Trạng thái của một **phiên bản** đọc từ các dòng đó:

| Trạng thái trên trang | Trong database | Máy nào nhận |
| --- | --- | --- |
| Trong kho | Có trong danh mục, không có dòng nào chưa kết thúc | Không Máy nào |
| Đang thử | `stage = 'trial'` | Máy trong nhóm thử |
| Bị giữ lại | `stage = 'trial'` và có `held_at` | Không Máy nào nhận thêm; Máy đã nạp vẫn dùng |
| Đang phát hành | `stage = 'released'` | Mọi Máy khác |
| Bản trước | `stage = 'previous'` | Máy chưa có bản đang phát hành, chỉ khi bản đó đang tạm dừng |
| Đã đánh dấu lỗi | `stage = 'ended'` và có `bad_at` ở lần gần nhất | Không Máy nào; Máy đang chạy nó phải rời |

"Đang tạm dừng" là một cờ của bản đang thử hoặc đang phát hành, không phải trạng thái riêng. Mỗi trạng thái đang mở có tối đa một bản; database ép bằng chỉ mục.

| Từ → sang | Ai chuyển, khi nào | Trong giao dịch nào |
| --- | --- | --- |
| Trong kho → Đang thử | Administrator bấm **Phát hành** | Khoá `content_rollout`, khoá dòng danh mục `FOR SHARE`, cấp dấu, thêm dòng, kết thúc bản đang thử cũ (`superseded`) |
| Trong kho, Đang thử, Bị giữ lại → Đang phát hành | Administrator bấm **Phát hành ngay**, hoặc bấm Phát hành khi chưa chọn nhóm thử | Khoá và cấp dấu như trên, rồi các câu theo bảng ở mục 26.5 |
| Đang thử → Đang phát hành | Lượt quét, khi đủ giờ và đủ điều kiện ở mục 26.4 | Một lượt quét, đã khoá `content_rollout` |
| Đang thử → Bị giữ lại | Lượt quét; `command restored`, hoặc Agent Management lúc khởi động khi nó thấy bảng vừa được dựng lại (mục 27.3) | Cùng dòng cảnh báo và kiểm toán |
| Bị giữ lại → Đang thử | Administrator bấm **Cho đi tiếp** | Cấp dấu mới, ghi nhận đúng những lỗi và tệp người bấm đã thấy |
| Đang phát hành → Bản trước | Có bản mới thành Đang phát hành | Cùng giao dịch đó; bản trước cũ thành `ended`, `replaced` |
| Đang phát hành, đang tạm dừng → Kết thúc | Như trên | Bản bị dừng thành `ended`, `replaced`; bản trước cũ giữ nguyên chỗ (Đ28) |
| Đang thử, Bị giữ lại → Đã đánh dấu lỗi | Administrator bấm **Bỏ bản này** | Cấp dấu, ghi lệnh rút vào dòng này (mục 23.3) |
| Đang phát hành → Đã đánh dấu lỗi | Administrator bấm **Quay lại bản trước**, chỉ khi còn bản trước | Như trên; bản trước được phát hành bằng một dòng mới; bản đang thử thành `stopped`, trở lại kho. Lệnh rút phủ luôn nó, vì nó cũng cao hơn bản trước |
| Bản trước → Đang phát hành | Cùng thao tác vừa nêu | Cùng giao dịch |

**Một khoá cho mọi quyết định.** Bảng `content_rollout` có đúng một dòng. Mọi nút bấm và lượt quét khoá dòng đó `FOR UPDATE` trước khi đọc gì, nên chúng chạy lần lượt: hai tiến trình Agent Management cùng thấy hết giờ thử thì tiến trình sau không còn bản nào đang thử để chuyển. Người bấm **Bỏ** đúng lúc hết giờ thì ai lấy được khoá trước thắng; mỗi lần trạng thái, nhóm thử hay số giờ thử đổi, `revision` tăng, nên người bấm sau nhận `ROLLOUT_CHANGED` và trang tải lại. `revision` lấy theo giờ (mục 23.1), nên trang mở từ trước lúc khôi phục database cũng không bấm được nữa. Riêng **Tạm dừng** không xét `revision`: lúc gấp thì phải bấm được. Bản vừa bị giữ vừa bị tạm dừng thì chỉ nhận **Cho đi tiếp**, **Bỏ** và **Phát hành ngay**; Cho đi tiếp bỏ cả hai.

**Một đồng hồ.** Mọi mốc ở đây là giờ PostgreSQL. Một quyết định thì đọc `clock_timestamp()` **sau khi** đã có khoá, rồi dùng một giá trị cho cả giao dịch. Tin của Máy thì dùng giờ nhận `Status`, cũng do PostgreSQL ghi. Giờ của Agent không tham gia phép so nào.

Thứ tự khoá: `content_rollout` → dòng nhóm (`FOR KEY SHARE`) → dòng danh mục (`FOR SHARE`) → `agent_status_report` → `content_load` → `content_trial_file`.

- Đường xin nạp và `Status` không khoá `content_rollout`; chúng khoá dòng `agent` như nay rồi mới ghi dòng của Máy đó.
- Đường ghi cách ly (bên đọc `agent.scan`) **không** khoá dòng `agent`, và nó chỉ thêm dòng vào `content_trial_file`.
- `SyncPackages` và `RetirePackage` chỉ đọc `content_release`, không khoá.

## 23. Nội dung giao cho từng Agent

### 23.1 Dấu quyết định

Mỗi quyết định của người (phát hành, cho đi tiếp, chạy tiếp, bỏ, quay lại) nhận một **dấu**: một số nguyên bằng giờ PostgreSQL tính theo mili giây, nhưng luôn lớn hơn dấu trước ít nhất 1. Nhờ vậy dấu vẫn tăng khi đồng hồ lùi, và vẫn tăng sau khi khôi phục database, điều mà số đếm thường không làm được ([ADR 0022](../adr/0022-agent-hoi-truoc-khi-nang-cap.md)).

```sql
-- Mọi lần cấp dấu chạy câu này, trong giao dịch đã khoá content_rollout. $1: giờ PostgreSQL vừa đọc. Trả dấu mới.
UPDATE content_rollout SET last_mark = GREATEST(
  (extract(epoch FROM $1::timestamptz) * 1000)::bigint, -- Giờ hiện tại, mili giây.
  last_mark + 1, -- Đồng hồ lùi thì vẫn lớn hơn dấu trước.
  COALESCE((SELECT max(content_seen) + 1 FROM agent_status_report), 0) -- Database vừa về bản cũ: phải lớn hơn mọi dấu Máy từng thấy, nếu không lệnh rút cũ thắng quyết định này.
) RETURNING last_mark
```

Vế thứ ba có vì database vừa khôi phục mà quên chạy `command restored`: Máy đã thấy một dấu cấp sau bản sao, có thể là dấu của một lệnh rút, và nút người bấm lúc này phải thắng nó. So với dấu lớn nhất Máy **từng thấy**, không phải dấu của bản nó đang chạy: Máy nhớ lệnh rút mà không đổi bản thì hai số đó khác nhau. Chỗ không bù được: Máy **tắt suốt** từ trước lúc khôi phục tới sau lần bấm thì server chưa biết dấu của nó. Dấu đó chỉ lớn hơn khi đồng hồ của máy chủ mới chậm hơn; lần bấm sau thì Máy theo.

Dấu chỉ dùng để so quyết định nào mới hơn, không bao giờ dùng để tính một khoảng thời gian.

`content_rollout.revision` thì để trang biết tình hình đã đổi. Nó cũng lấy theo giờ, không đếm 1, 2, 3. Đếm thì sau khi khôi phục database, số cũ có thể trùng lại, và nút trên một trang mở từ hôm trước áp vào một bản khác:

```sql
-- Câu cuối của mọi giao dịch làm trạng thái, nhóm thử hay số giờ thử đổi. $1: giờ PostgreSQL.
-- $2: các ContentWithdrawal đã mã hoá, theo câu ở mục 23.3.
UPDATE content_rollout SET withdrawals_content = $2,
  revision = GREATEST(revision + 1, (extract(epoch FROM $1::timestamptz) * 1000)::bigint) -- Số đếm thuần thì trùng lại sau khi khôi phục database, và nút trên trang mở từ trước lại có hiệu lực.
```

Bản **tự** ra mọi Máy sau khi thử thì giữ dấu của lần thử, vì không ai quyết định thêm gì. Nhờ đó Máy đã rời bản này theo lệnh rút thì vẫn nhận ra đây là quyết định cũ và không nạp lại, kể cả khi database bị khôi phục.

### 23.2 Máy này phải dùng bản nào

Mục policy mới `POLICY_SECTION_CONTENT = 6`, nội dung là `ContentTargetV1` (mục 25.1). Server ghép nội dung ngay trong câu SQL từ các mảnh Protobuf đã mã hoá sẵn, như [06.21 mục 4.2](21-nang-cap-agent.md#42-nội-dung-gửi-xuống).

```sql
-- Nối sau agent a (có agent_id, group_id). Định nghĩa duy nhất của "Agent này phải nạp bản nào": gửi policy, cho phép nạp và
-- mọi trang đều dùng nó.
LEFT JOIN content_release tr ON tr.stage = 'trial' -- Mỗi phép nối này ra tối đa một dòng (content_release_open).
LEFT JOIN content_release re ON re.stage = 'released'
LEFT JOIN content_release pr ON pr.stage = 'previous'
LEFT JOIN (
  -- Nhóm thử và mọi nhóm con đang dùng, tính theo cây lúc này. Không có bản nào đang thử thì rỗng.
  WITH RECURSIVE sub AS (
    SELECT g.group_id FROM content_release r JOIN agent_group g ON g.group_id = r.trial_group_id
    WHERE r.stage = 'trial' AND g.deleted_at IS NULL
    UNION ALL
    SELECT g.group_id FROM agent_group g JOIN sub ON g.parent_id = sub.group_id WHERE g.deleted_at IS NULL
  ) SELECT group_id FROM sub
) tg ON tg.group_id = a.group_id -- Có dòng khi Máy đang trong nhóm thử.
LEFT JOIN content_release pick ON pick.release_id = CASE
  WHEN tg.group_id IS NOT NULL AND tr.held_at IS NULL AND tr.paused_at IS NULL THEN tr.release_id -- Máy thử nhận bản đang thử.
  WHEN re.paused_at IS NULL THEN re.release_id -- Mọi Máy khác nhận bản đang phát hành.
  ELSE pr.release_id END -- Bản đang phát hành bị tạm dừng: Máy chưa có nó nhận bản trước.
LEFT JOIN package_catalog c ON c.kind = 'content' AND c.version = pick.version AND c.manifest_sha256 = pick.manifest_sha256
CROSS JOIN LATERAL (SELECT CASE
  WHEN c.version IS NULL THEN ''::bytea -- Không có bản nào để nạp, hoặc gói không còn trong danh mục: Agent giữ nguyên bản đang chạy.
  ELSE pick.content END || (SELECT withdrawals_content FROM content_rollout) AS content -- Lệnh rút thì luôn gửi, kể cả khi không có bản nào để giao.
) AS want
```

- `content_release.content` là mảnh gồm phiên bản, mã nội dung, dấu và khoảng chờ ngẫu nhiên. Dấu trong mảnh luôn bằng cột `mark` của dòng: Máy xin nạp bằng dấu trong mảnh, và server so nó với cột (mục 26.1). Lệch nhau thì mọi lần xin đều bị từ chối.
- `content_rollout.withdrawals_content` là mảnh gồm các lệnh rút còn hiệu lực, tối đa 16 (mục 23.3), ghi lại trong mọi giao dịch làm trạng thái đổi.
- Không có bản nào để giao thì `version` rỗng, nhưng các lệnh rút **vẫn được gửi**. Ví dụ bản đang phát hành bị tạm dừng mà không có bản trước, hoặc gói mất khỏi kho: Máy vẫn phải biết bản nào đã bị rút, để rời nó hoặc không tự về nó.
- Khoảng chờ là 0 lúc thử và lúc quay lại, 300 giây lúc ra mọi Máy.
- Máy ra khỏi nhóm thử giữa chừng thì từ đó được giao bản đang phát hành. Nó đã nạp bản đang thử thì ở yên đó, vì không có lệnh rút nào (mục 24.2). Quay lại nhóm thì lại được giao bản đang thử.
- Nhóm thử bị một Agent Management bản cũ xoá giữa lúc thử: phép nối ra rỗng, nên không Máy nào **nhận thêm** bản đang thử. Chưa Máy nào nạp thì sau 24 giờ bản đó bị giữ lại. Đã có Máy nạp thì các Máy đó vẫn được xét, và bản vẫn tự ra khi đủ điều kiện ở mục 26.4. Đây là giới hạn đã biết, chỉ có trong lúc hai bản Agent Management cùng chạy.

Mục này chỉ vào **danh sách gửi** của [06.21 mục 4.3](21-nang-cap-agent.md#43-tách-khỏi-trạng-thái-policy-chung), tức `sendSources` của `policy_state.go`, không vào `policySources` là danh sách tính trạng thái policy chung. Máy chưa lên bộ nhận diện mới vì vậy không bị coi là "Đang chờ áp dụng" policy.

Trạng thái đổi thì phát `POLICY_CHANGED` cho mọi Agent sau khi commit, theo nhịp đang có của `policy_notice.go`; mất thông báo thì lượt đối chiếu 60 giây bù.

### 23.3 Lệnh rút

Agent không bao giờ rời một bản chỉ vì server giao bản thấp hơn. Nó cần một **lệnh rút**: "mọi bản cao hơn X mà Máy dùng theo dấu cũ hơn M thì thôi dùng". Mỗi lần bấm Bỏ hay Quay lại sinh đúng một lệnh:

| Nút | X | M |
| --- | --- | --- |
| Bỏ bản đang thử | Bản đang phát hành; chưa phát hành bản nào thì rỗng, tức là mọi bản | Dấu của lần bấm |
| Quay lại bản trước | Bản trước | Dấu của lần bấm |

Lệnh nằm ở dòng của bản bị rời (`withdraw_above`, `withdraw_mark`). Bản đang thử thì có người bấm Quay lại cũng cao hơn X, nên cùng lệnh đó phủ luôn nó, dù nó không bị chê.

**Một phép so cho mọi câu hỏi.** Server và Agent dùng cùng một phép:

> Bản B, dùng theo dấu D, là **bị rút** khi có một lệnh mà B cao hơn X của lệnh và M của lệnh lớn hơn D.

| Câu hỏi | B và D là |
| --- | --- |
| Máy có phải rời bản đang chạy không | Bản đang chạy và dấu của nó |
| Máy có được tự về bản trước trên đĩa không | Bản trước và dấu của nó |
| Máy có được nạp bản đang được giao không | Bản được giao và `mark` trong nội dung |

Ví dụ KT-20 đang chạy bản 4 thì tắt. Bản 4 bị bỏ lúc đang phát hành bản 2: lệnh là "cao hơn 2, dấu 900". Bản 3 ra mọi Máy với dấu 1.200. KT-20 bật lên: bản 4 có dấu 700, nhỏ hơn 900, nên phải rời; bản 3 có dấu 1.200 nên nạp được. Máy khác vẫn ở bản 2 suốt lúc đó thì không lệnh nào đụng tới nó, vì 2 không cao hơn 2.

Phát hành lại một bản từng bị rút thì không phải xoá gì: dấu mới lớn hơn dấu của lệnh, nên bản đó lại dùng được. Máy đang chạy sẵn bản đó thì nâng dấu của nó lên (mục 24.2), không phải nạp lại.

Nội dung của **mọi** Máy kèm các lệnh còn hiệu lực:

```sql
-- Các lệnh rút phải gửi cho mọi Máy, mỗi dòng là một ContentWithdrawal: mọi bản cao hơn above_version mà Máy dùng theo dấu cũ hơn mark
-- thì phải rời. Chỉ nút Bỏ và nút Quay lại sinh lệnh rút. above_version = '' là mọi bản.
WITH w AS (
  SELECT COALESCE(withdraw_above, '') AS above_version, max(withdraw_mark) AS mark
  FROM content_release WHERE withdraw_mark IS NOT NULL GROUP BY 1
)
SELECT above_version, mark FROM (
  SELECT *, string_to_array(above_version, '.')::int[] AS above_key, -- So từng số, không so chữ. '' thành mảng rỗng, thấp hơn mọi phiên bản.
         min(string_to_array(above_version, '.')::int[]) OVER (ORDER BY mark DESC ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) AS newer
  FROM w
) x
WHERE newer IS NULL OR above_key < newer -- Một lệnh mới hơn rút từ thấp hơn đã nói hết ý lệnh này.
ORDER BY mark DESC LIMIT 16 -- Máy tắt qua hơn mười sáu lệnh còn hiệu lực mới thiếu lệnh cũ nhất (giới hạn, mục 23.3).
```

- Câu này chạy trước câu tăng `revision` ở mục 23.1, là câu ghi mảnh vào `withdrawals_content`.
- Lệnh cũ thôi gửi khi có một lệnh mới hơn rút từ X thấp hơn hoặc bằng: Máy nào phải làm theo lệnh cũ thì cũng phải làm theo lệnh mới.
- **Giới hạn 16 lệnh.** Muốn có hơn 16 lệnh cùng hiệu lực thì phải bỏ 17 bản, mỗi bản lúc đang phát hành một bản cao hơn lần trước. Khi đó lệnh cũ nhất thôi được gửi. Máy tắt suốt từ trước lệnh đó thường vẫn không sai: bản nó đang chạy cao hơn X của một lệnh còn gửi thì lệnh đó phủ luôn; không cao hơn thì bản đang phát hành đã cao hơn nó, và nó lên bản mới như thường. Nó chỉ ở lại bản xấu khi đúng lúc ấy bản đang phát hành cũng không dùng được trên Máy này. Nó cũng còn có thể tự **về** bản xấu đó: lên bản mới rồi thì bản xấu là P, không lệnh nào trong sổ nhắc tới nó, nên bản mới hỏng là Máy về nó.

Trước vòng 3, phần này là hai danh sách: "dấu quay lại" gắn với bản đang mở, và "các bản đang bị rút" theo từng phiên bản. Hai danh sách trả lời hai nửa của cùng một câu hỏi, nên có lúc không cái nào nhắc tới bản Máy đang chạy. Một lệnh rút thay cả hai.

## 24. Agent phải làm gì

Phần này là hợp đồng cho EDR Agent thật và là việc của `agent-sim`. Mọi quyết định nằm ở ba bảng: sổ (mục 24.1), bảng ưu tiên (mục 24.2) và định nghĩa lần chết (mục 24.4). Mã làm đúng ba bảng đó là đủ; phần chữ chỉ giải thích vì sao.

Viết tắt trong mục này:

| Chữ | Là gì |
| --- | --- |
| **R** | Bản đang chạy |
| **P** | Bản trước, còn trên đĩa |
| **T** | Bản đang được giao: `version` trong nội dung gần nhất. Có thể rỗng |
| **Bị rút** | Phép so ở mục 23.3, với các lệnh trong sổ |
| **Hỏng**, nói về T | Gói đã làm Máy này chết ba lần (mục 24.4); hoặc lần lỗi trong sổ là `ENGINE`, đúng phiên bản và mã nội dung của T, với dấu **lớn hơn hoặc bằng** dấu của T. Cùng phép so với câu ở mục 26.1 |
| **P dùng được** | P còn trên đĩa, không bị rút, chưa chết ba lần |

### 24.1 Trên đĩa

Bộ nhận diện nằm **ngoài** hai ngăn chương trình của [06.21 mục 8.1](21-nang-cap-agent.md#81-ghi-trên-đĩa), để nâng cấp Agent không làm mất nó. Có tối đa ba thư mục: R, P và bản đang dựng. Thư mục chỉ dịch vụ Agent ghi được.

Sổ là một tệp: ghi tệp tạm, `fsync`, rồi đổi tên. Mọi thay đổi do một sự việc gây ra nằm trong **một lần ghi**, và ghi sổ xong mới làm việc đó.

Đĩa đầy thì vẫn phải ghi được sổ, nếu không Máy không rời được bản xấu. Vì vậy cạnh sổ có sẵn một **tệp chừa chỗ** 64 KB, ghi đầy từ lúc cài. Ghi tệp tạm mà hết chỗ thì xoá tệp chừa chỗ, ghi lại sổ, và tạo lại nó khi đĩa có chỗ. Vẫn không ghi được thì chưa đổi gì, và thử lại mỗi phút.

| Mục trong sổ | Ghi khi nào | Xoá đúng một lúc |
| --- | --- | --- |
| **R**: phiên bản, mã nội dung, dấu | Công cụ quét nhận bản mới, hoặc về P. Dấu còn được nâng ở mục 24.2 | R hỏng mà P không dùng được: từ đó chạy không có bộ nhận diện |
| **P**: như trên | Nạp xong bản mới: R cũ thành P, kèm dấu của nó. R cũ bị rút hay hỏng thì **giữ P đang có** | R đổi mà không phải do nạp bản mới (dòng 2 hoặc 4), hoặc P chính là bản vừa nạp |
| **Các lệnh rút**, tối đa 16 | Mỗi lần nhận nội dung thì gộp thêm, kể cả khi `version` rỗng | Có lệnh mới hơn với X thấp hơn hoặc bằng. Đầy thì bỏ lệnh có dấu nhỏ nhất |
| **Dấu lớn nhất từng thấy** | Mỗi lần nhận nội dung, tính cả dấu của các lệnh | Không xoá; chỉ tăng |
| **Số lần chết theo gói** (phiên bản, mã nội dung), tối đa 32 gói. Số của R đi trong mỗi `Status` (`crashes`, mục 25.1) | Mục 24.4, trước khi mở công cụ quét | Gói đó đã chạy yên đủ 8 giờ. Đầy thì bỏ gói có phiên bản thấp nhất, trừ R, P và gói vừa đếm |
| **Giờ chạy yên** của R, một số duy nhất | Mỗi phút khi R chạy yên | Về 0 khi R đổi, và khi R chết một lần |
| Cờ **tin được**, của R và của P | R đủ 8 giờ chạy yên | Gói không còn trên đĩa |
| **Lần lỗi gần nhất**: phiên bản, dấu, lý do, đã có `Status` nào mang nó được Ack chưa | Tải, kiểm hay nạp hỏng; đủ ba lần chết; dòng 7 của mục 24.2 | Được phép nạp một bản |
| **Lần nạp đang làm**: phiên bản, mã nội dung, `mark`, và dấu lớn nhất trong nội dung **lúc được phép** | Ngay trước khi bảo công cụ quét nạp | Có kết quả, hoặc Agent khởi động lại |
| **`run_id`**, 16 byte ngẫu nhiên | Sổ chưa có; và trong lần ghi của **mọi** lần chết ở mục 24.4, kể cả khi chỉ công cụ quét chết còn Agent vẫn chạy | Không xoá; chỉ thay. **Dừng sạch thì giữ nguyên** (Đ41) |
| **Dấu dừng**: `đang chạy`, `dừng sạch` hoặc `đang chạy thử bản Agent mới` | Lúc khởi động và lúc nhận yêu cầu dừng, theo bảng ở mục 24.4 | Không xoá; chỉ thay |
| **Số tệp đã cách ly** từ lúc nạp R | Mỗi tệp cách ly | Về 0 khi R đổi, và khi đăng ký lại |
| SHA-256 của chứng chỉ CA gốc | Lúc đăng ký | Không xoá; chỉ thay |

**Đăng ký lại với cùng server thì giữ nguyên sổ** (Đ37), trừ số tệp đã cách ly. Dấu vẫn do server đó cấp nên vẫn so được. Xoá đi thì dấu của R về 0, và một lệnh rút Máy đã làm theo từ tháng trước lại trông như mới. Cùng server là khi chứng chỉ cuối của `EnrollResponse.ca_chain_der`, tức CA gốc, giống lần đăng ký trước. Khác thì xoá mọi dấu, các lệnh rút và lần lỗi; giữ bộ nhận diện và số lần chết, vì chúng nói về gói và về Máy, không nói về server. Hai giới hạn:

- Đổi CA gốc đúng lúc đăng ký lại thì Agent coi là server khác.
- Server coi lần đăng ký lại là một Máy mới. Máy mang theo một lỗi đã được cho qua, đúng lúc bản đó đang thử, thì bản bị giữ thêm một lần.

### 24.2 Có phải đổi không

Xét lại **mỗi phút**, cùng nhịp với `Status`, và ngay khi: nhận nội dung mới, khởi động xong, hay **một lần nạp vừa có kết quả**. Lý do cuối bắt buộc phải có: nội dung có thể đã đổi trong lúc công cụ quét đang nạp, và không có tin nào tới nữa để nhắc.

Trước **mỗi** lần xét, chép nội dung đang giữ vào sổ: gộp các lệnh rút, nâng dấu lớn nhất từng thấy. T chính là R (cùng phiên bản và mã nội dung) thì **nâng dấu của R** lên dấu lớn nhất trong nội dung: server vừa xác nhận Máy nên dùng bản này. Chỉ làm lúc nhận nội dung thì sót: nội dung có thể tới khi bản này còn đang nạp, lúc đó T chưa phải là R, và nạp xong Máy lại rời đúng bản đang được giao.

Rồi đi từ trên xuống, **dòng nào đúng trước thì làm dòng đó**:

| # | Khi | Làm |
| --- | --- | --- |
| 1 | Đang có lần nạp chưa xong | Chờ. Có kết quả thì xét lại từ đầu |
| 2 | R **vừa** hỏng trên Máy này: lần chết thứ ba, hoặc công cụ quét vừa thôi nhận R | P dùng được thì về P, không hỏi ai. Không thì chạy không có bộ nhận diện |
| 3 | T là R | Giữ |
| 4 | R bị rút, và P dùng được | Về P ngay, không hỏi ai |
| 5 | T không rỗng, không bị rút, không hỏng; và (không có R, hoặc R bị rút, hoặc T cao hơn R, hoặc cùng số mà khác nội dung) | Tải (mục 24.3), xin phép, nạp T |
| 6 | Không có R, hoặc R bị rút; và T không rỗng, không bị rút, chỉ vướng vì đã hỏng | Như dòng 5. Server cho 24 giờ một lần (mục 26.1) |
| 7 | Còn lại | Giữ R |

- **Dòng 2 là một sự việc, không phải một trạng thái.** Nó chỉ đúng trong chính lần ghi sổ tăng số đếm lên ba. Viết thành "số lần chết đã đủ ba" thì bản vừa được thử lại theo dòng 6, đang chạy tốt, bị đuổi ngay.
- **Dòng 4 đứng trên dòng 5: rời bản xấu là việc phải làm ngay, và không cần gì ngoài Máy** (Đ40). Về P chỉ là đổi thư mục, nên làm được cả khi mất mạng, server đang dừng, đĩa đầy hay gói chưa tải xong. Để dòng 5 lên trước thì các Máy đó ở lại bản xấu dù bản tốt nằm sẵn trên đĩa. Phần lớn trường hợp P chính là T. Không phải thì phút sau dòng 5 nạp T như một lần lên bản thường.
- **Dòng 4, 5 và 6 cộng lại là chỗ Quay lại và Bỏ tới được mọi Máy.** Không có P thì nạp bản đích; bản đích từng làm Máy này chết thì vẫn xin thử lại nó, vì ở lại bản xấu hay chạy không có gì đều tệ hơn.
- **`no_usable`** ở dòng 5 và 6 là `true` khi không có R, hoặc R bị rút theo sổ; còn lại là `false`. Không xét P: P còn trên đĩa mà cũng bị rút hay hỏng thì câu trả lời vẫn là `true`, còn P dùng được thì dòng 4 đã về nó rồi.
- **Dòng 7 khi T đã làm Máy chết ba lần:** nếu lần lỗi trong sổ chưa nói về T với dấu này thì ghi lại `CRASH` với dấu mới và báo, để trang không hiện Máy này là "đang nạp". Lần lỗi trước đó phải được báo xong đã.
- `STORAGE`, `PACKAGE_INVALID` không phải là hỏng: dòng 5 vẫn đúng, chỉ là lần tải kế tiếp cách lần lỗi ít nhất một giờ, vì đĩa có thể đã dọn, gói có thể đã được nhập lại. Khởi động lại thì thử ngay.
- `ENGINE` là hỏng cho tới khi T mang một dấu **lớn hơn** dấu của lần lỗi. Bằng nhau thì vẫn là hỏng.

**Chưa báo thì chưa nạp** (Đ31). Còn một lần lỗi chưa nằm trong `Status` nào được Ack thì Agent tải được nhưng chưa gửi `ContentLoadRequest`. Thiếu luật này thì Máy lỗi lúc mất mạng, nối lại là nạp ngay một bản khác, lần lỗi bị xoá và server không bao giờ biết.

**Dấu của R sau khi nạp** là dấu lớn nhất trong nội dung **lúc được phép**, lấy từ "lần nạp đang làm". Hai cách khác đều sai:

- Lấy dấu lúc nạp **xong**: bản đang thử bị bỏ đúng lúc Máy cầm giấy phép, Máy nạp xong với một dấu đã lớn hơn lệnh rút, và ở lại bản xấu.
- Lấy dấu lớn nhất **từng thấy**: sau khi khôi phục database, Máy nhớ một lệnh rút mà nội dung lúc này không có. Nạp theo nội dung cũ mà ghi dấu của lệnh đó thì lệnh hết tác dụng với Máy này.

| Tình huống | Dòng nào | Kết quả |
| --- | --- | --- |
| Khôi phục database về lúc bản phát hành còn cũ | 7 | Máy ở bản cao hơn, không có lệnh rút nào mới: giữ nguyên (điểm (d) của spec) |
| Khôi phục về trước lúc quay lại, bản xấu lại là bản đang phát hành | 7 | Máy đã rời còn nhớ lệnh rút, dấu của lệnh lớn hơn dấu được giao: không nạp lại, dù sau đó nó đã qua mấy bản khác |
| Người chủ động phát hành lại bản từng bị rút | 3 hoặc 5 | Dấu mới lớn hơn mọi lệnh: nạp. Máy đang chạy sẵn bản đó thì nâng dấu |
| Phát hành lại bản đã làm Máy này chết ba lần | 7 | Không nạp, báo `CRASH`. Ở lại bản đang chạy |
| Bấm Quay lại, mà bản đích từng làm Máy này chết | 4 hoặc 6 | Về P; không có P thì xin thử lại bản đích |
| Bấm Quay lại, mà Máy đang mất mạng hay đĩa đầy | 4 | Đã nhận lệnh thì về P ngay, không chờ mạng |
| Đang nạp v3 đang thử, thì có người Quay lại từ v2 về v1 | 1, rồi 4 | Nạp xong v3 thì v2 đã bị rút nên P vẫn là v1. Lệnh đó rút cả v3: về v1 ngay |
| Máy tắt lúc bản 3 bị rút, bật lên thì lên thẳng bản 4; bản 4 hỏng | 2 | Bản 3 bị rút nên không về. Chạy không có bộ nhận diện, rồi dòng 6 |
| Lệnh rút tới giữa lúc đang nạp bản đó | 1, rồi 4, 5 hoặc 6 | Nạp xong thì xét lại ngay và rời |
| Có người bấm phát hành bản cao hơn giữa lúc Máy đang nạp bản thấp hơn vì lệnh rút | 1, rồi 5 | Máy dùng bản thấp hơn vài phút rồi lên bản mới. Chấp nhận: ngắt công cụ quét giữa lúc nạp thì rủi ro hơn |
| Đĩa của Máy về trạng thái cũ sau mỗi lần bật | 5 | Sổ và bộ nhận diện cùng cũ, nên Máy tải lại và nạp như lần đầu. Không báo lỗi, không làm bản nào bị giữ |

### 24.3 Tải

1. Chờ ngẫu nhiên trong `jitter_seconds`. Máy vừa ngủ dậy mà giờ hẹn đã qua thì chờ lại, như [06.21 mục 8.2](21-nang-cap-agent.md#82-quyết-định).
2. Còn giữ đúng bản đó trên đĩa thì chỉ băm lại, không tải, và không chờ ở bước 1.
3. Không thì làm sáu bước của mục 4.3: 98 trong 100 tệp có SHA-256 giống bản đang có thì **chép** sang thư mục đang dựng rồi băm lại, 2 tệp kia thì tải. Phải chép, không dùng chung tệp: hỏng một tệp thì không được hỏng cả hai bản.
4. Mất mạng, 404, 503: thử lại như 06.21 mục 8.3 bước 2, không bao giờ thành lỗi. Đủ chỗ trống thì mới tải; không đủ là `STORAGE`. Kiểm không qua sau lần tải lại là `PACKAGE_INVALID`. Cả hai được báo ngay, dù chưa hề xin nạp.

100 Agent, mỗi Agent 2 tệp cỡ 3 MB, là 600 MB qua Gateway, cộng tối đa 5 phút chờ ngẫu nhiên: dưới 10 phút của Q35 ngay cả ở 10 MB mỗi giây. **Đã đo** 30/12/2026 bằng bài `content` của `lab-load`: Agent thứ 100 nạp xong sau 300,5 giây kể từ lúc bấm Phát hành, gần hết là 5 phút chờ ngẫu nhiên; mỗi Agent tải đúng 2 tệp. Bài này không đo thời gian mỗi Máy chép 98 tệp không đổi, vì 100 Máy giả chung một đĩa.

### 24.4 Xin phép, thay, và tự về bản cũ

Cách hỏi giống [06.21 mục 7.1](21-nang-cap-agent.md#71-agent-hỏi-trước-khi-làm), nhưng chỉ hỏi **một lần**, ngay trước khi thay. Lúc bắt đầu tải thì không hỏi: tải thừa vài tệp không hại gì, và Gateway đã giới hạn lượt tải.

1. Đủ tệp và kiểm xong thì gửi `ContentLoadRequest`. `no_usable` là câu trả lời của chính Agent cho "tôi có đang không còn bản nào dùng được không", theo đúng định nghĩa ở mục 24.2: không có R, hoặc R bị rút theo sổ. Server không tự suy ra được, vì sau khi khôi phục database nó có thể đã quên lệnh rút mà Máy còn nhớ (Đ42).
2. Không có trả lời trong 30 giây, hoặc bị từ chối: giữ R, hỏi lại sau 1, 2, rồi mỗi 5 phút, và hỏi ngay khi có nội dung mới.
3. Giấy phép dùng được trong 10 phút, **tính cả lúc Máy ngủ**, trong tiến trình vừa nhận nó. Máy gập lại ngay sau khi được phép, sáng hôm sau mở ra, thì phải hỏi lại: bản đó có thể đã bị tạm dừng. Nhận nội dung mới không còn giao bản đó thì bỏ giấy phép chưa dùng.
4. Ghi "lần nạp đang làm" vào sổ **trước**, rồi mới bảo công cụ quét nạp thư mục mới. R vẫn chạy cho tới khi công cụ quét nhận bản mới.
5. **Công cụ quét nhận:** một lần ghi sổ đổi R, P, số tệp đã cách ly và bỏ "lần nạp đang làm". Gửi `Status` ngay, rồi xét lại mục 24.2.
6. **Công cụ quét từ chối, tự chết, hoặc quá 10 phút chưa trả lời:** là `ENGINE`. Mười phút này đo bằng đồng hồ **không** tính lúc Máy ngủ (Windows: `QueryUnbiasedInterruptTime`): gập máy giữa lúc nạp thì sáng ra nạp tiếp, không phải là công cụ quét treo. Agent khởi động lại nó với R. Không có hạn này thì Máy bị treo mà Agent vẫn báo về đều, như không có gì xảy ra. Một lần ghi sổ bỏ "lần nạp đang làm" và ghi lần lỗi, rồi xét lại mục 24.2.

**Lần chết: một định nghĩa** (Đ22). Chỉ hai việc sau là một lần chết:

- Agent khởi động mà **dấu dừng** trong sổ còn là `đang chạy`. Tiến trình Agent chết, Windows sập, hay mất điện.
- Công cụ quét tự chết khi Agent còn sống, dấu dừng đang là `đang chạy`, và không có lần nạp nào đang làm. Có dòng này vì bộ nhận diện có thể chỉ làm chết công cụ quét khi gặp một loại tệp, vài chục phút sau khi nạp.

**Dừng sạch không bao giờ là một lần chết**, dù ở giữa lúc nạp hay trong phút đầu. Nó chỉ bỏ "lần nạp đang làm"; bật lên thì chạy R và xét lại mục 24.2. Tắt mở máy bình thường bao nhiêu lần cũng không đổi gì khác trong sổ.

**Dấu dừng: ai ghi, lúc nào.** Chỉ Agent đọc và ghi nó. Bộ khởi động của [06.21 mục 8.4](21-nang-cap-agent.md#84-chạy-thử-bản-mới-quay-về-bản-cũ) có sổ chạy thử riêng để đếm lần chết của bản **Agent** mới; hai bên không ghi vào tệp của nhau. Dùng chung một dấu thì bên khởi động trước xoá nó đi, và bên kia thấy lần tắt nào cũng là một lần chết.

| Lúc | Đang thấy | Ghi trong một lần |
| --- | --- | --- |
| Khởi động, trước khi mở công cụ quét | `dừng sạch`, hoặc chưa có sổ | Đặt dấu mới. Không tính gì |
| Như trên | `đang chạy` | Ghi lần chết theo bảng dưới, **cùng lần ghi** đó đặt dấu mới. Tách làm hai lần thì mất điện ở giữa là một lần chết bị đếm hai lần |
| Như trên | `đang chạy thử bản Agent mới` | Đặt dấu mới. Không tính, kể cả khi bộ khởi động đã quay về ngăn cũ: lần chết đó thuộc về bản Agent mới. Vẫn bỏ "lần nạp đang làm" nếu có |
| Nhận yêu cầu dừng | Bất kỳ | `dừng sạch`, **trước mọi việc khác**. Từ đó công cụ quét dừng không phải là một lần chết |
| Bản Agent mới chạy thử xong, được giữ | `đang chạy thử bản Agent mới` | `đang chạy` |

"Dấu mới" là `đang chạy thử bản Agent mới` khi tệp `active` của 06.21 mục 8.1 còn mã lần chạy thử, còn lại là `đang chạy`.

Trên Windows, Agent đăng ký nhận báo trước khi tắt máy (`SERVICE_CONTROL_PRESHUTDOWN`), vì báo đó tới trước khi Windows dừng các tiến trình khác. Chỉ chờ lệnh dừng thường thì công cụ quét có thể bị dừng trước vài giây, Agent tưởng nó tự chết, và ba lần tắt máy bình thường là mất một bản tốt.

| Lần chết xảy ra | Tính cho gói | Ghi trong một lần, **trước khi** mở công cụ quét |
| --- | --- | --- |
| Đang có "lần nạp đang làm" | Gói đang nạp | Tăng số lần chết của gói đó, bỏ "lần nạp đang làm", đổi `run_id`. Rồi chạy R và xét lại |
| Không có, và R chưa "tin được" | R | Tăng số lần chết của R, đặt giờ chạy yên về 0, đổi `run_id`. Đủ ba thì dòng 2 của mục 24.2 nằm trong cùng lần ghi này |
| Không có, và R đã "tin được" | Không gói nào | Chỉ đổi `run_id` |

- Đủ ba lần thì ghi lần lỗi `CRASH`, kèm dấu của R hoặc dấu của "lần nạp đang làm".
- **Báo cho server ngay từ `Status` đầu tiên sau khi bật lại** (`crashes`, mục 25.1). Không báo thì server chỉ thấy một Máy vắng vài phút rồi trở lại tốt.
- **Tin được:** gói chạy yên tổng cộng **8 giờ** không có lần chết nào. Cộng dồn qua các lần dừng sạch, đo bằng đồng hồ đơn điệu, không tính lúc Máy ngủ. Đạt rồi thì xoá số lần chết của gói và thôi đếm: từ đó Máy chết là vì chuyện khác. Đo theo lịch thì laptop đóng nắp cả ngày cũng "qua 24 giờ" mà bộ nhận diện chưa chạy được mười phút.
- Số lần chết **không** về 0 khi nạp được. Nạp được rồi chết sau hai phút là kiểu bản xấu hay gặp nhất, và nó sẽ lặp mãi.
- Gói đã chết ba lần mà được thử lại theo dòng 6 thì chết thêm **một** lần là thua ngay.
- Khởi động lại thì **chạy tiếp R**, kể cả khi R vừa nạp vài giây trước (Đ36). Có người bấm Tạm dừng hay Bỏ đúng lúc đó thì nội dung mới tới trong một phút; Máy chết quá nhanh không kịp nhận thì sau tối đa hai lần chết nữa nó tự rời bản đó.

Mất điện ba lần khi gói chưa chạy yên đủ 8 giờ vì vậy cũng bị tính, dù bản mới không có lỗi: từ trên Máy không phân biệt được với Windows sập. Chấp nhận, vì hai cái sai không ngang nhau. Đếm nhầm thì một Máy dùng bản cũ thêm ít lâu, và ở nhóm thử thì người trực thấy đúng một Máy lỗi rồi bấm Cho đi tiếp. Riêng **Máy mới cài**, chưa có bản nào tin được, thì không có bản cũ để dùng: ba lần mất điện là nó không còn bộ nhận diện nào, và 24 giờ sau mới được thử lại. Reviewer vòng 4 mô phỏng 400 Máy như vậy, mỗi Máy mất điện một lần mỗi ngày: trong 90 ngày có 78 Máy từng rơi vào cảnh đó, tính chung là 0,5% số giờ bật máy. Bỏ sót thì bản làm Windows sập lặp lại ra mọi Máy. Máy lúc nào cũng tắt bằng nút nguồn thì không bao giờ đủ 8 giờ yên, nên cứ ba lần tắt là rời một bản mới.

Công cụ quét đang chạy R mà báo lỗi do bộ nhận diện thì R hỏng ngay: dòng 2, lý do `ENGINE`.

**Không còn bản nào.** Máy chạy **không có bộ nhận diện**, lớp bảo vệ báo `NO_CONTENT`, và dòng 6 thử lại bản được giao mỗi 24 giờ. Việc này hiếm nhưng có thật: vừa Quay lại xong mà chính bản được quay lại cũng làm chết Máy.

**Giới hạn: sổ không sống qua lần bật.** Máy có đĩa về trạng thái cũ mỗi lần bật thì không đếm tới ba được. Bản làm Windows sập trên loại Máy này chỉ lộ ra khi Máy thôi báo về, theo điều kiện "chưa ổn" ở mục 26.4. Nếu ảnh đĩa của nó không có bộ nhận diện nào thì `no_usable` là `true` mỗi lần bật, và bản hỏng được thử lại 24 giờ một lần.

**Cùng lúc với nâng cấp Agent.** Bản Agent mới đang chạy thử (06.21 mục 8.4) thì không đổi bộ nhận diện, và lần chết lúc đó, của Agent hay của công cụ quét, tính cho bản Agent mới, không tính vào sổ này. Chiều ngược lại, lần chết vì bộ nhận diện không được rơi vào lúc chạy thử: còn "lần nạp đang làm", hoặc R chưa tin được mà chưa chạy yên đủ **10 phút** kể từ lần nạp hay lần chết gần nhất, thì không khởi động lại để nâng cấp. Mười phút là thời gian chạy thử, đo cộng dồn như 8 giờ của "tin được". Hai thứ đổi cùng lúc thì không biết thứ nào làm chết Agent. Mốc 1 phút của bản trước để lọt đúng kiểu bản xấu hay gặp, chết hai phút sau khi nạp: nâng cấp lọt vào giữa, ba lần chết tính cho bản Agent mới, và bản tốt bị ghi là hỏng. Còn lọt: bộ nhận diện chết thưa hơn 10 phút một lần, hay chỉ chết khi gặp một loại tệp, mà rơi đúng lúc chạy thử; từ trên Máy không phân biệt được, chấp nhận.

Agent tự khởi động lại để nâng cấp cũng là **dừng sạch**: ghi dấu trước khi giao cho bộ khởi động. Thiếu nó thì bản Agent mới chết trước khi kịp đặt dấu của mình để lại dấu `đang chạy`, và lần chết đó bị tính cho bộ nhận diện.

### 24.5 `agent-sim`

- R, P, sổ và các thư mục nằm cạnh hàng đợi. "Khởi động lại" như 06.21 mục 8.5, có hai kiểu: dừng sạch và chết.
- Bảng ở mục 24.2 là **một hàm thuần**, chạy sau khi đã chép nội dung vào sổ. Test đi hết các dòng của bảng bằng dữ liệu, không cần chạy Agent.
  - **Đầu vào:** sổ; T gồm phiên bản, mã nội dung và dấu, có thể rỗng; và sự việc vừa xảy ra, là `không có` hoặc `R vừa hỏng`. Thiếu sự việc thì dòng 2 không viết được, vì nó không phải là một trạng thái trong sổ.
  - **Kết quả** là đúng một trong năm việc dưới đây.

  | Việc | Dòng | Kèm theo |
  | --- | --- | --- |
  | Chờ | 1 | |
  | Giữ như đang có (có R thì giữ R, không có thì vẫn không có) | 3, 7 | Cờ "ghi lại `CRASH` với dấu của T", chỉ ở dòng 7 khi T đã làm Máy chết ba lần mà lần lỗi trong sổ chưa nói vậy |
  | Tải, xin phép, nạp T | 5, 6 | `no_usable` |
  | Về P | 2, 4 | |
  | Chạy không có bộ nhận diện | 2 | |
- Đếm số tệp và số byte đã tải, để ca 2 trong 100 tệp kiểm được bằng con số. Tiêm được hai đồng hồ: một tính cả lúc ngủ (hạn giấy phép), một không (hạn nạp, giờ chạy yên).
- Lệnh `session` nhận và nạp bộ nhận diện; `EDR_AGENT_SIM_SUPPORTS_CONTENT=false` đóng vai Agent bản cũ, `EDR_AGENT_SIM_CONTENT_LOAD_TIME` (mặc định `1s`) là thời gian công cụ quét giả nạp một bản. Lệnh `content-state` in sổ và các bản trên đĩa thành một dòng JSON.
- Gói lab chứa `behavior.json`: `ok`; `engine` (từ chối nạp); `hang` (nạp không bao giờ xong, vẫn báo bản cũ); `crash` (chết ngay khi nạp, sổ còn "lần nạp đang làm"); `early_crash` (chết trong phút đầu sau khi nạp xong); `late_crash` (chết ba lần, một phút rưỡi sau mỗi lần khởi động); `crash_once` (như trên nhưng chỉ một lần, rồi chạy bình thường); `silent` (báo đã nạp rồi thôi nối); `silent_early` (tắt hẳn trước khi báo); `quarantine:N` (báo cách ly N tệp sau khi nạp, và tăng số tự đếm).

## 25. Hợp đồng

### 25.1 Với Agent: `uplink.proto`

Thêm vào [khối của 06.1](01-giao-tiep-agent-server.md), sau phần của [06.21 mục 12.1](21-nang-cap-agent.md#121-với-agent-uplinkproto). Số `StatusV1.protection = 3` thuộc [LLD 9.4 mục 21.1](09-04-ket-qua-bao-ve-tai-may.md#211-với-agent-uplinkproto).

```proto
// Thêm vào message HelloResult:
  // Server trả lời được ContentLoadRequest trong phiên này. Vắng thì Agent không gửi và giữ nguyên bộ nhận diện đang dùng.
  bool accepts_content_load = 8;

// Thêm vào enum PolicySection:
  POLICY_SECTION_CONTENT = 6; // Bộ nhận diện phải dùng, nội dung là ContentTargetV1.

// Thêm vào oneof body của AgentFrame; dòng reserved đổi thành 13 to 19:
    // Xin nạp một bộ nhận diện đã tải đủ. Chỉ gửi khi HelloResult.accepts_content_load.
    ContentLoadRequest content_load_request = 12;

// Thêm vào oneof body của GatewayFrame; dòng reserved đổi thành 15 to 19:
    // Trả lời một ContentLoadRequest của chính stream này.
    ContentLoadAnswer content_load_answer = 14;

// Thêm vào message StatusV1:
  // Bộ nhận diện đang chạy và lần nạp lỗi gần nhất. Vắng hẳn: Agent bản cũ, server hiện "Chưa biết".
  ContentStatus content = 4;

// Các khai báo mới:

// Nội dung của POLICY_SECTION_CONTENT. version rỗng: không có bản nào để nạp; withdrawals thì vẫn phải chép vào sổ và làm theo.
message ContentTargetV1 {
  string version = 1; // Phiên bản phải dùng, ba số "1.2.0".
  bytes manifest_sha256 = 2; // Mã nội dung của gói (06.20 mục 4.1), 32 byte.
  int64 mark = 3; // Dấu của quyết định này (06.20 mục 23.1). Số lớn hơn là quyết định mới hơn. Không phải giờ để tính khoảng.
  uint32 jitter_seconds = 4; // Agent chọn giờ bắt đầu tải ngẫu nhiên trong khoảng này; 0 là bắt đầu ngay.
  repeated ContentWithdrawal withdrawals = 5; // Các lệnh rút còn hiệu lực, tối đa 16, mới nhất trước. Agent chép vào sổ và so mọi bản với chúng.
}

// Một lệnh rút, do một lần bấm Bỏ hoặc Quay lại sinh ra. Bản B mà Máy dùng theo dấu D là bị rút khi B cao hơn above_version và mark
// lớn hơn D: không được chạy tiếp, không được tự về, không được nạp (06.20 mục 23.3).
message ContentWithdrawal {
  string above_version = 1; // Mọi bản cao hơn bản này; rỗng là mọi bản.
  int64 mark = 2; // Dấu của lần bấm.
}

// Vì sao một bộ nhận diện không dùng được. Lỗi mạng không nằm ở đây: Agent tự tải lại.
enum ContentFailure {
  CONTENT_FAILURE_UNSPECIFIED = 0; // Không lỗi.
  CONTENT_FAILURE_PACKAGE_INVALID = 1; // Sai chữ ký số, sai mã băm hoặc không khớp manifest_sha256.
  CONTENT_FAILURE_STORAGE = 2; // Hết chỗ hoặc không ghi được đĩa.
  CONTENT_FAILURE_ENGINE = 3; // Công cụ quét từ chối tệp mẫu, hoặc nạp quá 10 phút chưa xong.
  CONTENT_FAILURE_CRASH = 4; // Windows, Agent hay công cụ quét chết đột ngột ba lần vì gói này trước khi nó chạy yên đủ 8 giờ (06.20 mục 24.4). Tắt máy bình thường không tính.
}

// Bộ nhận diện của Máy, đi kèm mỗi Status. Mỗi lần gửi là cả trạng thái, nên mất một tin thì tin sau sửa lại.
message ContentStatus {
  string loaded_version = 1; // Bản đang chạy thật; rỗng là chưa có bản nào.
  int64 acted_mark = 2; // Dấu của bản đang chạy: dấu lớn nhất trong nội dung lúc được phép nạp nó, hoặc lúc được giao lại đúng nó; 0 là chưa có.
  string failed_version = 3; // Bản không dùng được gần nhất; rỗng khi không có. Được phép nạp một bản thì xoá. Chưa có Status nào mang lỗi này được Ack thì Agent chưa xin nạp gì thêm.
  int64 failed_mark = 4; // ContentTargetV1.mark lúc đó, để server nhận ra lỗi của lần trước. Bản đã làm Máy chết mà được giao lại thì là mark mới, dù Agent không thử.
  ContentFailure failure = 5; // Lý do.
  bytes detail = 6; // Lời giải thích UTF-8, tối đa 1.000 ký tự; server làm sạch và cắt. Kiểu bytes: chuỗi sai UTF-8 không được làm hỏng cả Status.
  uint32 quarantined = 7; // Số tệp Agent đã cách ly từ lúc nạp bản đang chạy. Sống qua khởi động lại; đổi bản hay đăng ký lại thì về 0.
  int64 seen_mark = 8; // Dấu lớn nhất Agent từng nhận trong một nội dung, kể cả dấu của lệnh rút. Không bao giờ giảm. Server thấy nó lớn hơn mọi dấu đã cấp thì biết database vừa về bản cũ.
  uint32 crashes = 9; // Số lần chết trong sổ của đúng loaded_version, đọc từ sổ lúc dựng Status. Về 0 khi bản đó đã tin được (06.20 mục 24.1), không về 0 khi nạp lại. Lớn hơn 0 thì Máy chưa ổn (mục 26.4).
}

// Agent đã tải đủ và kiểm xong, xin thay bản đang chạy. Mỗi lúc chỉ có một tin chờ trả lời.
message ContentLoadRequest {
  uint32 seq = 1; // Agent đếm từ 1 trong mỗi stream.
  string version = 2; // Chép từ ContentTargetV1.
  int64 mark = 3; // Chép từ ContentTargetV1.
  bytes run_id = 4; // 16 byte ngẫu nhiên, giữ trong sổ. Đổi sau mọi lần chết ghi vào sổ, kể cả khi chỉ công cụ quét chết còn Agent vẫn chạy; tắt máy bình thường thì giữ nguyên. Server đếm số run_id đã xin mà không có kết quả.
  bool no_usable = 5; // Agent không có bản đang chạy, hoặc bản đang chạy đã bị rút theo sổ. Bản trước có trên đĩa mà cũng bị rút hay hỏng thì vẫn là true: bản trước còn dùng được thì Agent đã về nó (dòng 4 của bảng ở 06.20 mục 24.2) chứ không xin. Chỉ khi đó gói từng làm Máy này chết mới được thử lại, 24 giờ một lần.
}

// Server đã ghi lần xin này. Vắng tin này thì Agent coi như chưa được phép.
message ContentLoadAnswer {
  uint32 seq = 1; // Chép từ ContentLoadRequest đang trả lời.
  bool proceed = 2; // true: được nạp, trong 10 phút và chỉ trong lần chạy này.
}
```

`ContentStatus` đi trong mỗi `Status`, một phút một lần và ngay khi có đổi. Nhịp một phút từ nay là điều **bắt buộc** của hợp đồng: hôm nay chỉ `agent-sim` tự làm vậy (`holdStatusEvery`), chưa tài liệu nào đòi. Agent gửi thưa hơn 5 phút một lần thì không bao giờ được coi là báo đều, và bản đang thử không tự ra được (mục 26.4). Mỗi lần là cả trạng thái, nên mất một tin hay gửi trùng đều vô hại. Không dùng `applied_digest` của mục policy để biết Máy chạy bản nào: mỗi lần nội dung được giao lại, trường đó bị xoá (điểm (c) của spec), và nó nói Agent đã nhận nội dung chứ không nói công cụ quét đang chạy gì.

`Hello.content_version` có sẵn từ Phase 1, chưa Agent nào điền và server không đọc. Để nguyên như vậy.

Hai dấu trả lời hai câu khác nhau. `acted_mark` nói Máy đang dùng bản của nó theo quyết định nào: so với lệnh rút thì biết nó còn phải rời không (mục 23.3, 28). `seen_mark` nói Máy đã **biết** tới quyết định nào, kể cả khi chưa làm gì theo: nó lớn hơn mọi dấu server đã cấp thì database vừa về bản cũ (mục 27.3).

`crashes` là số lần chết của bản đang chạy, đọc từ sổ (mục 24.4). Thiếu nó thì server không biết gì: Máy sập rồi bật lại trong ba phút trông giống hệt một Máy tốt, và một bản làm sập cả nhóm thử một lần vẫn tự ra mọi Máy (Đ44). Mọi `Status` đều mang nó, **kể cả tin đầu tiên sau khi bật lại**: số được ghi vào sổ trước khi mở công cụ quét nên lúc đó đã có.

`quarantined` là số Agent **tự đếm** từ lúc nạp bản đang chạy, giữ trong sổ (mục 24.1). Server cần nó vì sự kiện cách ly đi đường khác với `Status`: đường kia kẹt hay bỏ một lô thì server vẫn biết Máy đã cách ly bao nhiêu tệp.

### 25.2 Nội bộ Agent Management

Thêm vào `agent_management.proto`:

```proto
// Thêm vào message OpenSessionResponse:
  bool accepts_content_load = 7; // Gateway chép vào HelloResult. Bản cũ không có trường này nên Agent không đổi bộ nhận diện.
```

#### Tệp mới `agent_content.proto`

Hợp đồng chỉ giữ lời gọi đã có mã. Khối này là phần ticket 16 và 17 đã làm:

```proto
// 06.20 mục 20 trở đi: phát hành bộ nhận diện mã độc.
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "edr/internal/agentmanagement/v1/agent_policy.proto";
import "edr/internal/agentmanagement/v1/agent_presence.proto";
import "google/protobuf/timestamp.proto";

// RequestContentLoad chỉ cho Agent Gateway; phần còn lại chỉ cho API Gateway. Mọi thao tác ghi đòi Administrator có phạm vi
// toàn bộ, trả tình hình mới, và có lỗi chung FAILED_PRECONDITION (ROLLOUT_CHANGED) khi revision không còn đúng.
service AgentContentService {
  // Ghi việc Agent xin nạp và trả lời được hay không (mục 25.1). Lỗi: như ReportPolicy.
  rpc RequestContentLoad(RequestContentLoadRequest) returns (RequestContentLoadResponse);
  // Tình hình hiện tại. Cả ba vai trò.
  rpc GetContentRollout(GetContentRolloutRequest) returns (GetContentRolloutResponse);
  // Các lần phát hành, mới nhất trước. Cả ba vai trò.
  rpc ListContentReleases(ListContentReleasesRequest) returns (ListContentReleasesResponse);
  // Máy đã được phép nạp một lần phát hành. Cả ba vai trò, chỉ Máy trong phạm vi.
  rpc ListContentLoads(ListContentLoadsRequest) returns (ListContentLoadsResponse);
  // Nút Phát hành: vào nhóm thử, hoặc ra mọi Máy khi chưa chọn nhóm thử. Lỗi: FAILED_PRECONDITION (CONTENT_UNAVAILABLE,
  // RELEASE_NOT_NEWER, RELEASE_MARKED_BAD, TRIAL_GROUP_GONE).
  rpc StartContentRelease(StartContentReleaseRequest) returns (StartContentReleaseResponse);
  // Nút Phát hành ngay: bỏ qua nhóm thử, bắt buộc có lý do. Lỗi: như trên, và INVALID_ARGUMENT khi lý do không đủ 10–500 ký tự.
  rpc ReleaseContentNow(ReleaseContentNowRequest) returns (ReleaseContentNowResponse);
  // Nhóm thử và thời gian thử cho lần phát hành kế tiếp; bản đang thử giữ nguyên nhóm và số giờ lúc bấm (mục 27.1). Lỗi:
  // INVALID_ARGUMENT khi chọn nhóm gốc hoặc giờ ngoài 1–72, NOT_FOUND khi không có nhóm.
  rpc SetContentTrial(SetContentTrialRequest) returns (SetContentTrialResponse);
  // Nút Cho đi tiếp, sau khi bản đang thử bị giữ lại. ROLLOUT_CHANGED cả khi có lỗi hay nhiều tệp cách ly hơn lúc người bấm xem.
  // Bản không bị giữ thì FAILED_PRECONDITION (RELEASE_ENDED).
  rpc ContinueContentTrial(ContinueContentTrialRequest) returns (ContinueContentTrialResponse);
  // Nút Bỏ bản này: chỉ với bản đang thử. Bản bị đánh dấu lỗi, Máy đã nạp quay về bản đang phát hành.
  rpc DropContentTrial(DropContentTrialRequest) returns (DropContentTrialResponse);
  // Nút Tạm dừng. Không xét revision: bấm gấp thì phải được. Lỗi: FAILED_PRECONDITION (RELEASE_ENDED).
  rpc PauseContentRelease(PauseContentReleaseRequest) returns (PauseContentReleaseResponse);
  // Nút Chạy tiếp, sau khi tạm dừng. Bản đang thử mà bị giữ lại thì chỉ Cho đi tiếp mới gỡ được. Lỗi: FAILED_PRECONDITION (RELEASE_ENDED).
  rpc ResumeContentRelease(ResumeContentReleaseRequest) returns (ResumeContentReleaseResponse);
  // Nút Quay lại bản trước. Lỗi: FAILED_PRECONDITION (NO_PREVIOUS_CONTENT, CONTENT_UNAVAILABLE).
  rpc ReturnToPreviousContent(ReturnToPreviousContentRequest) returns (ReturnToPreviousContentResponse);
}

message SetContentTrialRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string group_id = 2; // Nhóm thử, gồm cả nhóm con; rỗng là không thử, bản mới ra thẳng mọi Máy.
  uint32 hours = 3; // 1–72.
  int64 revision = 4; // ContentRollout.revision đang xem.
}

message SetContentTrialResponse {
  ContentRollout rollout = 1; // Tình hình mới.
}

message ContinueContentTrialRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string release_id = 2; // Bản đang bị giữ lại.
  int64 revision = 3; // Như trên.
  uint32 failures_seen = 4; // ContentRelease.unreviewed_failures đang xem.
  uint32 files_seen = 5; // ContentRelease.unreviewed_files đang xem.
  uint32 lost_seen = 6; // ContentRelease.unreviewed_lost đang xem.
}

message ContinueContentTrialResponse {
  ContentRollout rollout = 1; // Tình hình mới.
}

message DropContentTrialRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string release_id = 2; // Bản đang thử, kể cả đang bị giữ hoặc tạm dừng.
  int64 revision = 3; // Như trên.
  string reason = 4; // Không bắt buộc, tối đa 500 ký tự.
}

message DropContentTrialResponse {
  ContentRollout rollout = 1; // Tình hình mới.
}

message RequestContentLoadRequest {
  string gateway_instance_id = 1; // Như ReportPolicyRequest.
  SessionRef session = 2; // Phiên đã nhận ContentLoadRequest.
  string version = 3; // Chép từ ContentLoadRequest.
  int64 mark = 4; // Như trên.
  bytes run_id = 5; // Như trên.
  bool no_usable = 6; // Như trên.
}

message RequestContentLoadResponse {
  bool proceed = 1; // Chép vào ContentLoadAnswer.
}

// Tình hình phát hành, đủ để vẽ trang.
message ContentRollout {
  int64 revision = 1; // Gửi lại ở mọi thao tác ghi trừ Tạm dừng.
  ContentRelease trial = 2; // Đang thử, kể cả đang bị giữ; vắng khi không có.
  ContentRelease released = 3; // Đang phát hành; vắng khi chưa phát hành lần nào.
  ContentRelease previous = 4; // Bản trước; vắng khi chưa có hoặc vừa quay lại.
  GroupRef trial_group = 5; // Nhóm thử cho lần kế tiếp; vắng khi chưa chọn. Ngoài phạm vi người xem thì có mà không có mã lẫn tên.
  uint32 trial_hours = 6; // Thời gian thử cho lần kế tiếp, 1–72.
  string newest_version = 7; // Phiên bản cao nhất còn dùng được; rỗng khi chưa nhập lần nào.
  google.protobuf.Timestamp newest_imported_at = 8; // Lần nhập gần nhất làm phiên bản đó cao lên; vắng khi chưa nhập lần nào.
  bool import_overdue = 9; // Đã quá 7 ngày kể từ mốc trên.
  uint32 trial_group_machines = 10; // Số Máy của nhóm thử đã chọn, gồm cả nhóm con; 0 khi chưa chọn.
}

// Một lần phát hành.
message ContentRelease {
  string release_id = 1; // Khoá của lần phát hành.
  string version = 2; // Ba số.
  string origin = 3; // release, release_now hoặc return.
  string stage = 4; // trial, released, previous hoặc ended.
  bool available = 5; // Gói còn trong danh mục. false thì không Máy nào nhận thêm.
  google.protobuf.Timestamp started_at = 6; // Lúc bấm. Phát hành ngay chính bản đang thử thì là lần bấm Phát hành ngay.
  string started_by_name = 7; // Người bấm lần đó.
  string reason = 8; // Lý do của lần bấm đó: Phát hành ngay hoặc Quay lại; rỗng khi bấm Phát hành.
  GroupRef trial_group = 9; // Nhóm thử lúc bấm; vắng khi không thử. Ngoài phạm vi thì như trên.
  uint32 trial_hours = 10; // Thời gian thử lúc bấm.
  google.protobuf.Timestamp clock_from = 11; // Mốc tính giờ thử; vắng khi chưa Máy nào nạp.
  google.protobuf.Timestamp release_due_at = 12; // Lúc sớm nhất tự ra mọi Máy; vắng khi đồng hồ thử chưa chạy hoặc đang đứng.
  string held_reason = 13; // not_loaded, load_failed, quarantine, silent, package_missing hoặc restored; rỗng khi không bị giữ.
  google.protobuf.Timestamp held_at = 14; // Lúc bị giữ lại.
  string paused_reason = 15; // manual hoặc restored; rỗng khi không tạm dừng.
  google.protobuf.Timestamp paused_at = 16; // Lúc tạm dừng.
  google.protobuf.Timestamp released_at = 17; // Lúc ra mọi Máy; vắng khi chưa.
  string ended_reason = 18; // replaced, superseded, dropped, returned hoặc stopped; rỗng khi chưa kết thúc.
  google.protobuf.Timestamp ended_at = 19; // Lúc kết thúc.
  bool bad = 20; // Bị đánh dấu lỗi.
  uint32 machines = 21; // Số Máy đang được giao bản này.
  uint32 loaded = 22; // Trong đó đã báo đang chạy.
  uint32 failed = 23; // Trong đó báo không nạp được.
  uint32 silent = 24; // Trong đó chưa ổn (mục 26.4), kể cả Máy đã gỡ, cài lại hay rời nhóm thử, trừ Máy đã có người cho qua.
  uint32 quarantined_files = 25; // Tệp bị cách ly trên Máy thử trong lúc thử, kể cả phần đã cho qua; chỉ có ở bản đang thử; dừng đếm ở 1.000.
  // Đủ giờ thử mà chưa ra thì đang chờ gì: machines (chưa đủ Máy thử ổn) hoặc package (gói không còn trong kho). Rỗng khi chưa đủ
  // giờ, hoặc không đang thử.
  string waiting_for = 26;
  uint32 unreviewed_failures = 27; // Số Máy nạp lỗi mà chưa ai cho qua, từ câu cuối mục 26.3. Gửi lại nguyên ở Cho đi tiếp.
  uint32 unreviewed_files = 28; // Số tệp cách ly chưa ai cho qua, từ cùng câu đó. Gửi lại nguyên ở Cho đi tiếp.
  string ended_note = 29; // Lời người bấm Bỏ hoặc Quay lại để lại khi kết thúc bản này; rỗng khi không ghi.
  uint32 not_retrying = 30; // Trong failed: số Máy có lý do crash hoặc no_answer. Chúng không thử lại bản này dù có người bấm Cho đi tiếp.
  uint32 unreviewed_lost = 31; // Số Máy thử chưa ổn đã gỡ, cài lại hay rời nhóm mà chưa ai cho qua, từ cùng câu với hai số trên. Gửi lại nguyên ở Cho đi tiếp.
  google.protobuf.Timestamp hold_due_at = 32; // Qua giờ này mà vẫn chưa nạp hay chưa ổn thì bản đang thử bị giữ lại; vắng khi đã bị giữ, đang tạm dừng hay không thử.
}

message GetContentRolloutRequest {
  AdminActor actor = 1; // Danh tính.
}

message GetContentRolloutResponse {
  ContentRollout rollout = 1; // Tình hình hiện tại.
}

message ListContentReleasesRequest {
  AdminActor actor = 1; // Danh tính.
  int32 limit = 2; // 1–100, mặc định 50.
  string cursor = 3; // Chép từ next_cursor của trang trước; rỗng là trang đầu.
}

message ListContentReleasesResponse {
  repeated ContentRelease items = 1; // Mới nhất trước.
  string next_cursor = 2; // Rỗng khi hết.
}

message ListContentLoadsRequest {
  AdminActor actor = 1; // Danh tính và phạm vi.
  string release_id = 2; // Lần phát hành cần xem.
  string state = 3; // loading, loaded, failed, silent (chưa ổn), lost (chưa ổn mà đã gỡ, cài lại hay rời nhóm, và chưa ai cho qua), hoặc quarantined (có tệp bị cách ly trong lúc thử); rỗng là tất cả.
  int32 limit = 4; // 1–100, mặc định 50.
  string cursor = 5; // Chép từ next_cursor của trang trước.
}

message ListContentLoadsResponse {
  repeated ContentLoad items = 1; // Theo tên Máy.
  string next_cursor = 2; // Rỗng khi hết.
  uint32 outside_scope = 3; // Số Máy cùng loại ngoài phạm vi người xem; chỉ có số, không có tên.
}

// Một Máy với một lần phát hành.
message ContentLoad {
  string machine_id = 1; // Để mở trang Máy.
  string hostname = 2; // Tên Máy.
  GroupRef group = 3; // Nhóm hiện tại.
  string state = 4; // loading, loaded, failed hoặc silent; rỗng khi chưa được phép lần nào mà chỉ có tệp bị cách ly.
  string failure = 5; // package_invalid, storage, engine, crash, no_answer hoặc other; rỗng khi không lỗi.
  string detail = 6; // Lời của Agent, đã làm sạch.
  google.protobuf.Timestamp changed_at = 7; // Lúc nạp, lỗi, hoặc được phép; vắng khi Máy chưa được phép lần nào.
  uint32 quarantined_files = 8; // Tệp của Máy này đã tính vào giới hạn 10 tệp: số lớn hơn giữa sự kiện nhận được và số Agent tự đếm.
  bool gone = 9; // Bản cài này đã gỡ, đã được cài lại, hoặc đã rời nhóm thử.
  uint32 crashes = 10; // ContentStatus.crashes khi Máy đang chạy đúng bản này; 0 khi đang chạy bản khác. Lớn hơn 0 thì trang ghi "vừa chết đột ngột".
  // Vì sao Máy thử này chưa ổn (mục 26.4): silent, crashed, not_running, reconnected hoặc just_allowed; rỗng khi state khác silent.
  string unsure_reason = 11;
  google.protobuf.Timestamp reported_at = 12; // Giờ nhận của Status gần nhất; chỉ điền cùng unsure_reason, vắng khi Máy chưa từng báo.
}

message StartContentReleaseRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string version = 2; // Phiên bản trong kho.
  int64 revision = 3; // ContentRollout.revision đang xem.
  bool confirm_bad = 4; // Người bấm biết bản này từng bị đánh dấu lỗi.
}

message StartContentReleaseResponse {
  ContentRollout rollout = 1; // Tình hình mới.
}

message ReleaseContentNowRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string version = 2; // Trong kho, đang thử hoặc đang bị giữ.
  int64 revision = 3; // Như trên.
  string reason = 4; // 10–500 ký tự, vào kiểm toán.
  bool confirm_bad = 5; // Như trên.
}

message ReleaseContentNowResponse {
  ContentRollout rollout = 1; // Tình hình mới.
}

message PauseContentReleaseRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string release_id = 2; // Bản đang thử hoặc đang phát hành.
}

message PauseContentReleaseResponse {
  ContentRollout rollout = 1; // Tình hình mới.
}

message ResumeContentReleaseRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string release_id = 2; // Bản đang tạm dừng.
  int64 revision = 3; // Như trên.
}

message ResumeContentReleaseResponse {
  ContentRollout rollout = 1; // Tình hình mới.
}

message ReturnToPreviousContentRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string release_id = 2; // Bản đang phát hành mà người bấm muốn rời.
  int64 revision = 3; // Như trên.
  string reason = 4; // 10–500 ký tự.
}

message ReturnToPreviousContentResponse {
  ContentRollout rollout = 1; // Tình hình mới.
}
```

Thêm vào `agent_administration.proto`:

```proto
// Các khai báo mới:

// Bộ nhận diện của một Máy.
message MachineContent {
  string version = 1; // Bản đang chạy theo Status gần nhất; rỗng khi chưa có hoặc chưa biết.
  string state = 2; // none, current, ahead, behind, withdrawn, failed, unsupported hoặc unknown (mục 28).
  string expected = 3; // Bản để so; rỗng khi chưa phát hành bản nào.
  string failure = 4; // Như ContentLoad.failure, của bản đang giao cho Máy; rỗng khi không lỗi.
  string detail = 5; // Lời của Agent, đã làm sạch.
  bool overdue = 6; // Quá 3 ngày chưa lên bản để so: Máy không đạt (Q24).
  bool in_trial = 7; // Máy đang được giao bản đang thử.
  google.protobuf.Timestamp reported_at = 8; // Giờ nhận Status gần nhất; vắng khi chưa có.
}

// Thêm vào message Machine:
  MachineContent content = 13; // Vắng khi Máy chỉ còn lịch sử.

// Thêm vào message ListMachinesRequest:
  string content_state = 11; // Lọc theo MachineContent.state; rỗng là không lọc.
```

`RequestContentLoad` chỉ nhận danh tính `agent-gateway`, phần còn lại chỉ nhận `api-gateway`; cả hai thêm vào danh sách lời gọi được phép của Agent Management. Mỗi phiên một lời gọi mỗi lúc, và mỗi Agent tối đa 6 lời gọi trong một phút, đếm qua cả lần nối lại; Gateway bỏ phần thừa và đếm vào `edr_agent_gateway_content_load_throttled_total`: Agent đúng luật không bao giờ chạm tới.

### 25.3 REST

| Tuyến | Quyền | Lỗi riêng |
| --- | --- | --- |
| `GET /api/v1/content-rollout` | `packages.read` | — |
| `GET /api/v1/content-releases` | `packages.read` | — |
| `GET /api/v1/content-releases/{release_id}/machines?state=` | `packages.read` | 404 |
| `POST /api/v1/content-rollout/release` `{version, revision, confirm_bad}` | `packages.write` | 409 `CONTENT_UNAVAILABLE`, `RELEASE_NOT_NEWER`, `RELEASE_MARKED_BAD`, `TRIAL_GROUP_GONE` |
| `POST /api/v1/content-rollout/release-now` `{version, revision, reason, confirm_bad}` | `packages.write` | Như trên; 400 khi lý do không đủ 10–500 ký tự |
| `POST /api/v1/content-releases/{release_id}/pause` | `packages.write` | 409 `RELEASE_ENDED` |
| `POST /api/v1/content-releases/{release_id}/resume` `{revision}`, `/drop` `{revision, reason}` | `packages.write` | 409 `RELEASE_ENDED` |
| `POST /api/v1/content-releases/{release_id}/continue` `{revision, failures_seen, files_seen, lost_seen}` | `packages.write` | 409 `RELEASE_ENDED`; `ROLLOUT_CHANGED` cả khi tình hình đã xấu hơn lúc xem (mục 26.5) |
| `POST /api/v1/content-releases/{release_id}/return` `{revision, reason}` | `packages.write` | 409 `NO_PREVIOUS_CONTENT`, `CONTENT_UNAVAILABLE`, `RELEASE_ENDED` |
| `PUT /api/v1/content-rollout/trial` `{group_id, hours, revision}` | `packages.write` | 400, 404 |

Mọi thao tác ghi trừ `pause` trả 409 `ROLLOUT_CHANGED` khi `revision` đã cũ. `RELEASE_ENDED` là bản đó không còn ở trạng thái mà nút này áp dụng; bấm Chạy tiếp một bản đang **bị giữ** cũng nhận mã này, vì chỉ Cho đi tiếp mới gỡ được. Xoá nhóm (`DELETE /agent-groups/{id}`) thêm 409 `TRIAL_GROUP_IN_USE`.

`GET /machines` và `GET /machines/{id}` thêm `content`; `GET /machines` thêm bộ lọc `content_state`, là một trong các giá trị ở mục 28.

### 25.4 Bản cũ gặp bản mới

| Tình huống | Kết quả |
| --- | --- |
| Agent cũ, server mới | Không khai mục 6: "Agent chưa hỗ trợ". Chưa mở phiên nào từ khi nâng server, hoặc khai mục 6 mà `Status` chưa có `content`: "Chưa biết". Mọi thứ khác như trước |
| Agent mới, Gateway cũ | `HelloResult` không có cờ. Agent vẫn tải được nếu Gateway có tuyến `/pkg/content/`, nhưng không hỏi và không đổi bản đang chạy. Không gửi tin lạ nên không bị đóng phiên |
| Agent mới, Gateway mới, Agent Management cũ | `OpenSessionResponse` không có cờ, Gateway truyền nguyên là không. `ContentStatus` trong `Status` là trường lạ, bản cũ bỏ qua |
| Agent Management vừa lùi rồi nâng lại | Lúc lùi không ai trả lời xin nạp nên không Máy nào đổi. Nâng lại thì phải khởi động lại Gateway, như 06.21 mục 17: phiên mở qua bản cũ không có cờ |
| Agent Management cũ và mới cùng chạy | Bản cũ xoá được nhóm đang thử: bản đang thử không tới thêm Máy nào; chưa Máy nào nạp thì bị giữ sau 24 giờ, đã có Máy nạp thì vẫn tự ra được khi các Máy đó ổn (mục 23.2). Bản cũ đọc `Status` thì mất phần `content` của tin đó, tin sau bù. Nó vẫn cập nhật `received_at`, nên lượt quét xét `content_at`, cột mà bản cũ không đụng tới: Máy đã tự về bản cũ không được coi là còn chạy bản mới |
| Console cũ, API Gateway mới | Không thấy phần này; các trang cũ như trước |

`openPolicySections` hôm nay chỉ sửa dòng `agent_policy` đang có. Agent cũ chưa từng khai mục 6 thì không có dòng nào, và trang sẽ ghi "Chưa biết" mãi thay vì "Agent chưa hỗ trợ". Lúc mở phiên mà `Hello` không khai mục 6 thì chạy thêm:

```sql
-- $1 agent_id. Chạy lúc mở phiên khi Hello không khai mục 6, sau câu bỏ các mục thôi khai.
INSERT INTO agent_policy AS p (agent_id, section, supported, reported_at) VALUES ($1, 'content', false, statement_timestamp())
ON CONFLICT (agent_id, section) DO UPDATE SET supported = false WHERE p.supported
```

## 26. Nhóm thử

### 26.1 Cho phép nạp

`RequestContentLoad` kiểm phiên như `ReportPolicy`, khoá dòng `agent`, rồi chạy một câu. `/* mục 23.2 */` là chỗ chép nguyên các phép nối của mục đó.

```sql
-- $1 agent_id, $2 version, $3 dấu quyết định, $4 run_id: chép từ ContentLoadRequest. $5: giờ PostgreSQL đọc đầu giao dịch.
-- $6: ContentLoadRequest.no_usable, Agent nói nó không còn bản nào dùng được.
-- Trả một dòng: true là được nạp. Không có dòng nào: chưa được, Agent giữ nguyên và một phút sau xét lại.
INSERT INTO content_load AS l (release_id, agent_id, state, mark, run_id, attempts, first_asked_at, asked_at, failure, failed_at)
SELECT pick.release_id, a.agent_id, CASE WHEN n.tries > 3 THEN 'failed' ELSE 'loading' END, pick.mark, $4, n.tries, $5, $5,
       CASE WHEN n.tries > 3 THEN 'no_answer' END, CASE WHEN n.tries > 3 THEN $5::timestamptz END
FROM agent a
/* mục 23.2 */
LEFT JOIN content_load o ON o.release_id = pick.release_id AND o.agent_id = a.agent_id -- Lần cho phép trước.
CROSS JOIN LATERAL (SELECT o.state IS NOT DISTINCT FROM 'failed'
  AND (o.failure IN ('crash', 'no_answer') OR (o.failure = 'engine' AND o.mark >= pick.mark)) AS broken) b -- Gói này đã hỏng trên Máy này. Dấu mới không xoá chuyện đó, trừ khi công cụ quét chỉ từ chối nạp.
CROSS JOIN LATERAL (SELECT CASE
  WHEN b.broken THEN 3 -- Thử lại đúng một lần: chết lần nữa là thôi.
  WHEN o.mark IS DISTINCT FROM pick.mark OR o.attempts = 0 THEN 1 -- Lần đầu, quyết định mới, hoặc lần trước đã có kết quả: đếm lại từ đầu.
  WHEN o.run_id = $4 THEN o.attempts -- Cùng một quãng chạy: hỏi lại vì mất câu trả lời, hay vì Máy vừa tắt bình thường.
  ELSE LEAST(o.attempts + 1, 4) END AS tries) n -- Ba quãng chạy liền chết mà không báo được gì thì thôi cho phép.
WHERE a.agent_id = $1 AND a.lifecycle IN ('active', 'lost') AND c.version = $2 AND pick.mark = $3
  -- Gói đã hỏng thì chỉ Máy không còn đường nào khác mới được thử lại, 24 giờ một lần. Mốc cũ nằm ở tương lai (đồng hồ vừa được chỉnh lùi) thì cho luôn.
  AND (NOT b.broken OR ($6 AND NOT ($5::timestamptz >= o.asked_at AND $5::timestamptz < o.asked_at + interval '24 hours')))
ON CONFLICT (release_id, agent_id) DO UPDATE SET
  state = EXCLUDED.state, mark = EXCLUDED.mark, run_id = EXCLUDED.run_id, attempts = EXCLUDED.attempts, asked_at = EXCLUDED.asked_at,
  failure = COALESCE(EXCLUDED.failure, l.failure), -- Lỗi cũ còn đó tới khi có người cho qua.
  -- Chết lặng mà trước đó chưa lỗi, lỗi vì lý do khác, hay đã chạy được rồi: là lỗi mới, dù lỗi cũ đã được cho qua.
  failed_at = CASE WHEN EXCLUDED.failure IS DISTINCT FROM l.failure OR l.ran_since_failure THEN COALESCE(EXCLUDED.failed_at, l.failed_at) ELSE l.failed_at END,
  acknowledged = l.acknowledged AND (EXCLUDED.failure IS NULL OR (EXCLUDED.failure IS NOT DISTINCT FROM l.failure AND NOT l.ran_since_failure)),
  ran_since_failure = l.ran_since_failure AND EXCLUDED.failure IS NULL
RETURNING state = 'loading'
```

Đếm theo `run_id`, tức là theo **quãng chạy**, không theo số lần hỏi: câu trả lời bị mất thì Agent hỏi lại, và đó vẫn là một quãng. Máy xin nạp, chết, rồi bật lại là một quãng mới, và công cụ quét tự chết cũng mở một quãng mới; quãng thứ tư thì bị từ chối và bản này có một Máy lỗi `no_answer`. Đây là lớp thứ hai cho trường hợp Agent chết sớm tới mức không tự đếm được. Tắt máy bình thường thì `run_id` giữ nguyên (Đ41), nên tắt mở bao nhiêu lần lúc đang nạp cũng vẫn là một quãng.

**Gói đã hỏng trên Máy này** là khi dòng của Máy đang `failed` vì `crash`, `no_answer`, hoặc vì `engine` với dấu lớn hơn hoặc bằng dấu lúc này (cùng phép so với chữ "Hỏng" ở đầu mục 24). Khi đó Máy không được phép nữa, **dù có dấu mới** (Đ34): Cho đi tiếp là cho những Máy khác thử tiếp, không phải bắt Máy này chết thêm ba lần. Nó chờ bản khác, và trang nói rõ (mục 26.5). `engine` thì dấu mới là được thử lại, vì công cụ quét từ chối không làm hại Máy.

Một ngoại lệ, và chỉ một: Agent nói nó **không còn bản nào dùng được** (`no_usable`). Khi đó câu trên cho nạp lại, 24 giờ một lần tính từ lần cho phép trước, và chết thêm một quãng là thôi tới 24 giờ sau. Nhờ vậy mọi lời từ chối đều có đường ra bằng thời gian. Máy còn bản dùng được thì ở yên với bản đó, nên không cần ngoại lệ. Server tin lời Agent ở đây được: nói dối thì Máy chỉ tự nạp lại một gói đã ký, đúng bản đang được giao cho nó.

Với Máy chưa tới mức đó, bộ đếm về 0 khi có dấu quyết định mới, và khi Máy báo được **bất kỳ** kết quả nào: đã nạp, hoặc lỗi. Báo được thì không còn là trường hợp chết lặng, và từ đó Agent tự đếm (mục 24.4). Phải là ngay khi báo, không đợi nó sống thêm nửa giờ: Máy có đĩa về trạng thái cũ mỗi lần bật, mỗi lần chỉ bật vài phút, sẽ bị chặn ở lần thứ tư và làm một bản tốt bị giữ.

Câu này không khoá `content_rollout`. Có người bấm Tạm dừng đúng lúc đó thì hoặc Máy bị từ chối, hoặc Máy được phép ngay trước lần bấm và nạp nốt, như Máy đã nhận từ trước.

### 26.2 Máy báo đã nạp hoặc lỗi

`applyStatus` đang khoá dòng `agent` và chỉ ghi khi `Status` mới hơn. Trong cùng giao dịch, nó chạy câu dưới; vắng `content` thì truyền NULL. Mọi mốc ở mục này lấy theo giờ nhận của `Status`.

```sql
-- Chạy ngay sau khi Status được nhận là mới hơn, trong giao dịch đã khoá dòng agent.
-- $1 agent_id; $2 bản đang chạy, '' là chưa có, NULL là Status không có phần content; $3 content_mark: dấu của bản đang chạy; $4 quarantined;
-- $5 giờ nhận của Status; $6 seen_mark: dấu lớn nhất Máy từng thấy; $7 crashes: số lần chết của bản đang chạy.
-- Trả số tệp cách ly thêm từ Status trước, để chuyển cho câu kế tiếp.
WITH cu AS MATERIALIZED ( -- Trạng thái ngay trước câu này.
  SELECT content_version, content_quarantined, content_at, content_steady_from,
         (CASE WHEN $4::bigint > 100000 THEN 100000 ELSE $4::bigint END)::int AS quarantined -- Agent gửi uint32, cột là integer: số lớn hơn thì ghi 100.000, không để câu này lỗi và chặn cả bên đọc agent.status.
  FROM agent_status_report WHERE agent_id = $1
)
UPDATE agent_status_report s SET content_version = $2, content_mark = $3, content_seen = $6, content_quarantined = cu.quarantined,
  content_crashes = (CASE WHEN $7::bigint > 100 THEN 100 ELSE $7::bigint END)::int, -- Chỉ cần biết có lớn hơn 0 không. Cắt vì cùng lý do với quarantined.
  content_at = CASE WHEN $2::text IS NOT NULL THEN $5::timestamptz END,
  content_steady_from = CASE
    WHEN $2::text IS NULL THEN NULL
    WHEN cu.content_version = $2 AND $5::timestamptz - cu.content_at BETWEEN interval '0' AND interval '5 minutes' THEN cu.content_steady_from -- Vẫn cùng bản, không hụt tin: quãng báo đều kéo dài thêm.
    ELSE $5 END -- Đổi bản, vừa mất mạng, hay đồng hồ vừa lùi: tính lại từ đầu.
FROM cu WHERE s.agent_id = $1
RETURNING COALESCE(CASE
  WHEN cu.content_version = $2 AND cu.quarantined >= cu.content_quarantined THEN cu.quarantined - cu.content_quarantined
  ELSE cu.quarantined END, 0) -- Số nhỏ đi hoặc bản khác: Agent đã đếm lại từ 0, nên cả số này là mới.
```

`quarantined` của Agent là `uint32`, cột là `integer`. Câu trên cắt ở 100.000: một số quá lớn làm câu lệnh lỗi thì bên đọc `agent.status` sẽ thử lại mãi và chặn mọi Máy đứng sau. Trần này không làm sai kết luận nào, vì giới hạn là 10 tệp. `crashes` cắt ở 100 vì cùng lý do; ở đây chỉ cần biết nó có lớn hơn 0 không.

`content_steady_from` là đầu của quãng Máy **báo đều cùng một bản**: không lần nào cách nhau quá 5 phút, không đổi bản. Mục 26.4 dùng nó để biết một tin tốt có phải là tin của lúc này không. Có `content` thì chạy tiếp hai câu:

```sql
-- $1 agent_id, $2 bộ nhận diện đang chạy, $3 giờ nhận của Status (received_at), không phải giờ xử lý, $4 số câu trước vừa trả.
INSERT INTO content_load AS l (release_id, agent_id, state, mark, first_asked_at, asked_at, loaded_at, ran_since_failure, quarantined)
SELECT r.release_id, a.agent_id, 'loaded', r.mark, $3, $3, $3, true, $4
FROM agent a
/* mục 23.2 */
JOIN content_release r ON r.stage <> 'ended' AND r.version = $2
WHERE a.agent_id = $1
  -- Máy ngoài nhóm thử mà có sẵn bản này thì không làm đồng hồ thử chạy. Máy đã được phép thì luôn tính, kể cả khi vừa rời nhóm.
  AND (r.stage <> 'trial' OR tg.group_id IS NOT NULL
       OR EXISTS (SELECT 1 FROM content_load x WHERE x.release_id = r.release_id AND x.agent_id = a.agent_id))
ON CONFLICT (release_id, agent_id) DO UPDATE SET
  state = 'loaded', loaded_at = COALESCE(l.loaded_at, EXCLUDED.loaded_at),
  attempts = 0, -- Đã có kết quả nên lần chạy này không phải chết lặng. Chết sau đó thì Agent tự đếm (mục 24.4).
  ran_since_failure = true, -- Từ đây, hỏng lần nữa là một lỗi mới (câu sau).
  quarantined = LEAST(l.quarantined + EXCLUDED.quarantined, 100000) -- Cộng dồn, nên Agent đếm lại từ 0 thì số cũ không mất. Trần để cộng mãi cũng không tràn integer.
WHERE l.state <> 'loaded' OR NOT l.ran_since_failure OR l.attempts > 0 OR EXCLUDED.quarantined > 0 -- Không đổi gì thì không ghi.
```

```sql
-- $1 agent_id, $2 bản không nạp được, $3 dấu quyết định lúc đó, $4 lý do, $5 lời của Agent, $6 giờ nhận của Status.
-- Nhận mọi lỗi của lần phát hành này, kể cả lỗi mang dấu trước lần bấm Chạy tiếp gần nhất: Máy lỗi lúc mất mạng chỉ báo được khi
-- nối lại. Lỗi của lần phát hành khác thì bỏ qua, dù Máy vẫn báo lại mỗi phút. Chưa có dòng thì thêm: tải hỏng hay sai chữ ký xảy
-- ra trước khi xin phép nạp.
INSERT INTO content_load AS l (release_id, agent_id, state, mark, first_asked_at, asked_at, failed_at, failure, detail)
SELECT r.release_id, a.agent_id, 'failed', LEAST($3, r.mark), $6, $6, $6, $4, $5 -- Dấu lớn hơn dấu đang có là của một quyết định mà database đã quên (mục 27.3).
FROM agent a
/* mục 23.2 */
JOIN content_release r ON r.stage <> 'ended' AND r.version = $2 AND $3 >= r.first_mark
WHERE a.agent_id = $1
  AND (r.stage <> 'trial' OR tg.group_id IS NOT NULL
       OR EXISTS (SELECT 1 FROM content_load x WHERE x.release_id = r.release_id AND x.agent_id = a.agent_id))
ON CONFLICT (release_id, agent_id) DO UPDATE SET
  -- l.mark lớn hơn nghĩa là Máy đã xin nạp lại theo quyết định mới: giữ lần thử đó, chỉ ghi thêm rằng nó từng lỗi.
  state = CASE WHEN l.mark > EXCLUDED.mark THEN l.state ELSE 'failed' END,
  mark = GREATEST(l.mark, EXCLUDED.mark),
  attempts = CASE WHEN l.mark > EXCLUDED.mark THEN l.attempts ELSE 0 END, -- Máy còn nói được thì không phải trường hợp chết lặng.
  failure = EXCLUDED.failure, detail = EXCLUDED.detail,
  -- Lỗi mới: trước đó chưa lỗi, hoặc lỗi vì lý do khác, hoặc đã báo chạy được bản này sau lần lỗi trước. Lỗi mới thì chưa ai cho
  -- qua, dù lỗi cũ của Máy này đã được cho qua. Không nhìn state: Máy xin nạp lại là state thôi loaded (review vòng 3, dòng 7).
  acknowledged = l.acknowledged AND NOT l.ran_since_failure AND l.failure IS NOT DISTINCT FROM EXCLUDED.failure,
  failed_at = CASE WHEN l.ran_since_failure OR l.failure IS DISTINCT FROM EXCLUDED.failure THEN EXCLUDED.failed_at ELSE l.failed_at END,
  ran_since_failure = false
WHERE l.failure IS DISTINCT FROM EXCLUDED.failure OR l.mark < EXCLUDED.mark OR (l.mark = EXCLUDED.mark AND l.state <> 'failed') -- Đã ghi rồi thì thôi.
```

**Khi nào là lỗi mới** (Đ33). Máy báo lại cùng một lỗi mỗi phút, nên câu trên phải phân biệt lỗi đã xem với lỗi mới. Là lỗi mới, chưa ai cho qua, khi:

- Máy chưa từng lỗi trong lần phát hành này; hoặc
- lý do khác lần trước: người trực cho qua `storage`, sau đó Máy báo `crash`; hoặc
- Máy đã chạy được bản này rồi mới hỏng, dù cùng lý do với lần trước.

Cùng lý do mà từ lúc đó Máy chưa lần nào chạy được bản này thì vẫn là lỗi người ta đã xem (Đ18). Giới hạn: một Máy báo `storage` và `package_invalid` luân phiên thì mỗi lần đổi là một lỗi mới, và bản bị giữ lại mỗi lần; người trực sửa Máy đó, hoặc bấm Phát hành ngay. "Đã chạy được" là một cột riêng, `ran_since_failure`: bật khi Máy báo đang chạy bản này, tắt khi ghi một lỗi. Không đọc nó từ `state`: Máy xin nạp lại thì `state` đã thành `loading`, và lỗi sau đó trông như chưa từng chạy được. Lỗi `no_answer` do server tự ghi ở mục 26.1 theo cùng luật.

Lỗi mang dấu lớn hơn dấu đang có vẫn được nhận, và ghi theo dấu đang có. Dấu đó là của một quyết định cấp sau bản sao database, và lỗi thì vẫn là lỗi của đúng gói này.

Phiên bản sai khuôn, lý do lạ thì không ghi phần đó và tăng số đo; phần còn lại của `Status` vẫn được áp. Lý do lạ của Agent mới hơn thì ghi `other`. `detail` làm sạch và cắt như `detail` của policy. `acted_mark` hay `seen_mark` lớn hơn cả giờ server cộng 2 ngày lẫn `last_mark` thì ghi NULL cho cột đó và tăng số đo: đó là Agent hỏng, và nhận nó thì dấu kế tiếp bị đẩy xa vào tương lai. Phải so với `last_mark` nữa, vì dấu cấp lúc đồng hồ PostgreSQL chạy nhanh là dấu thật của server; bỏ nó thì mất dấu hiệu database cũ ở mục 27.3.

### 26.3 Đếm tệp bị cách ly

Có hai nguồn. **Sự kiện** cho biết tệp nào, Máy nào. **Số Agent tự đếm** trong `Status` thì chỉ là một con số, nhưng vẫn tới khi đường sự kiện kẹt, khi một lô bị loại, hay khi Agent đã bỏ bớt sự kiện vì hàng đợi đầy.

Bên đọc `agent.scan` chạy câu này trong cùng giao dịch ghi danh sách cách ly, với các mục **vừa chuyển sang** đang cách ly trong lô, chỉ khi có bản đang thử. Bản kê thì không đếm: nó liệt kê cả tệp cách ly từ trước.

```sql
-- $1 agent_id, $2 các mã mục vừa cách ly trong lô, $3 giờ nhận của lô.
INSERT INTO content_trial_file (release_id, agent_id, item_id, received_at)
SELECT tr.release_id, a.agent_id, i.item_id, $3
FROM agent a
/* mục 23.2 */
CROSS JOIN unnest($2::text[]) AS i(item_id)
WHERE a.agent_id = $1 AND tr.release_id IS NOT NULL
  AND (tg.group_id IS NOT NULL OR EXISTS (SELECT 1 FROM content_load l WHERE l.release_id = tr.release_id AND l.agent_id = a.agent_id))
  -- Chỉ tính từ lúc Máy đầu tiên được phép nạp: trước đó thì tệp do bản cũ bắt.
  AND $3 >= (SELECT min(first_asked_at) FROM content_load WHERE release_id = tr.release_id)
  -- Một Máy cách ly 10.000 tệp thì không cần đếm hết: quá 10 là đã giữ lại.
  AND (SELECT count(*) FROM content_trial_file WHERE release_id = tr.release_id AND NOT acknowledged) < 1000
ON CONFLICT DO NOTHING -- Tin trùng, hoặc cùng tệp được báo lại.
```

Giờ dùng để xét là giờ server nhận lô, không phải giờ Agent ghi. Máy offline gửi bù sự kiện cách ly của tuần trước trong lúc thử thì vẫn bị tính, và bản có thể bị giữ oan. Chấp nhận: người xem thấy ngay tệp nào, Máy nào, rồi bấm Cho đi tiếp; dùng giờ của Agent thì một Máy sai giờ làm bản xấu lọt qua.

Số Agent tự đếm thì câu ở mục 26.2 cộng dồn **phần tăng thêm** của mỗi `Status` vào `content_load.quarantined`. Cộng dồn chứ không ghi đè: Agent đếm lại từ 0 sau khi nạp lại, và số đã báo trước đó không được mất. Phần chưa ai cho qua của mỗi Máy:

```sql
-- Những gì chưa ai cho qua ở bản đang thử, mỗi Máy một dòng. Câu kết luận, con số trên trang và nút Cho đi tiếp đều đọc từ đây, nên
-- luôn đếm như nhau. Không lọc theo vòng đời: Máy đã báo lỗi rồi mới bị gỡ hay cài lại thì lỗi đó vẫn là chuyện của bản này.
SELECT agent_id,
       l.failed_at IS NOT NULL AND NOT l.acknowledged AS new_failure, l.failed_at,
       -- Tệp bị cách ly có hai nguồn: sự kiện cách ly, và số Agent tự đếm trong Status. Lấy nguồn lớn hơn chứ không cộng: cùng một
       -- tệp có thể nằm ở cả hai. GREATEST bỏ qua NULL của phép nối.
       GREATEST(0, GREATEST(f.n, l.quarantined) - GREATEST(f.ok, l.quarantined_ok)) AS new_files, l.quarantined
FROM (SELECT agent_id, count(*) AS n, count(*) FILTER (WHERE acknowledged) AS ok FROM content_trial_file
      WHERE release_id = (SELECT release_id FROM content_release WHERE stage = 'trial') GROUP BY agent_id) f
FULL JOIN (SELECT agent_id, failed_at, acknowledged, quarantined, quarantined_ok FROM content_load
      WHERE release_id = (SELECT release_id FROM content_release WHERE stage = 'trial')) l USING (agent_id)
```

Câu này là **định nghĩa duy nhất** của "chưa ai cho qua", mỗi Máy một dòng. Ba chỗ dùng nó: kết luận ở mục 26.4, nút Cho đi tiếp ở mục 26.5, và ba con số trên trang. Số thứ ba là các Máy **chưa ổn mà không chờ được tin gì nữa**, theo mục 26.4:

```sql
-- ContentRelease.unreviewed_failures, unreviewed_files và unreviewed_lost của bản đang thử. $1: giờ PostgreSQL. Trang hiện ba số này
-- và gửi lại nguyên ở Cho đi tiếp.
SELECT n.failures, n.files, t.lost FROM (
  SELECT count(*) FILTER (WHERE new_failure) AS failures, COALESCE(sum(new_files), 0) AS files FROM (
/* mục 26.3 */
  ) x
) n CROSS JOIN (
  SELECT count(*) AS lost FROM (
/* mục 26.4, từng Máy thử */
  ) y WHERE y.lost AND NOT y.written_off
) t
```

Trang gửi lại ba số này khi bấm Cho đi tiếp. Mỗi chỗ tự đếm một kiểu thì có lúc trang hiện 1 lỗi mà server đếm 2, và nút đó luôn trả `ROLLOUT_CHANGED`, bấm bao nhiêu lần cũng vậy. Số thứ ba có thể tăng rồi lại giảm trong khoảng mười phút, khi một Máy đã rời nhóm thử rớt mạng rồi nối lại: bấm trúng lúc đó thì trang tải lại, và lần bấm sau là được.

Không lọc theo vòng đời của Máy (Đ39). Máy hỏng rồi được cài lại là chuyện hay gặp nhất sau một bản xấu; lỗi của nó mà biến mất thì bản đó tự ra và không ai xem.

Máy có sẵn bản này từ lần thử trước thì số đang có chỉ là mốc, không tính vào lần thử này; tệp cách ly thêm từ đó mới tính.

### 26.4 Lượt quét và câu kết luận

Lượt quét chạy mỗi 15 giây trong một giao dịch đã khoá `content_rollout`:

1. Đọc giờ, rồi sửa các mốc nằm ở tương lai:

   ```sql
   -- Bước 1 của lượt quét. $1: giờ PostgreSQL. Giờ nhận nằm ở tương lai là ghi lúc đồng hồ PostgreSQL nhanh. Không biết thật ra Máy báo lúc nào,
   -- nên coi như nửa giờ nay chưa nghe gì: để yên, hay kéo về đúng lúc này, thì một Máy đã chết trông như vừa báo. Máy còn sống báo lại trong vài phút.
   UPDATE agent_status_report SET content_at = $1::timestamptz - interval '31 minutes',
     content_steady_from = CASE WHEN content_steady_from > $1 THEN $1::timestamptz - interval '31 minutes' ELSE content_steady_from END -- Status kế tiếp cách quá 5 phút nên quãng báo đều tự tính lại.
   WHERE content_at > $1::timestamptz + interval '1 minute';
   -- Đồng hồ nhảy tới rồi về ngay giữa hai lượt quét thì mục 27.4 không thấy, mà Máy xin nạp đúng lúc đó trông như "vừa được phép" cả ngày.
   UPDATE content_load SET asked_at = LEAST(asked_at, $1),
     loaded_at = CASE WHEN loaded_at > $1 THEN $1 ELSE loaded_at END, written_off_at = CASE WHEN written_off_at > $1 THEN $1 ELSE written_off_at END
   WHERE release_id = (SELECT release_id FROM content_release WHERE stage = 'trial')
     AND GREATEST(asked_at, loaded_at, written_off_at) > $1::timestamptz + interval '1 minute';
   ```

2. Xét đồng hồ nhảy và dịch vụ vừa dừng lâu (mục 27.4). Phải sau bước 1: đường áp `Status` ghi `agent_status_report` rồi mới ghi `content_load`, nên lượt quét cũng phải theo thứ tự đó. Làm ngược thì khoá chéo.
3. Đồng hồ thử chưa chạy thì xét có Máy nào làm nó chạy được không:

   ```sql
   -- Bước 3 của lượt quét. Không dùng tham số nào.
   UPDATE content_release r SET clock_from = GREATEST(x.first_loaded, r.waiting_since) -- Nạp xong trước lần bấm gần nhất thì tính từ lần bấm.
   FROM (
     SELECT min(GREATEST(l.loaded_at, s.content_steady_from)) AS first_loaded -- Báo đã nạp rồi mất mạng: tính từ lúc báo lại.
     FROM content_release t
     JOIN content_load l ON l.release_id = t.release_id AND l.loaded_at IS NOT NULL
     JOIN agent_status_report s ON s.agent_id = l.agent_id
     WHERE t.stage = 'trial' AND s.content_version = t.version
       AND s.content_mark >= t.first_mark -- Dấu nhỏ hơn: tin ghi lúc mất mạng, khi Máy còn dùng bản này theo một lần phát hành trước.
       AND s.content_at >= t.waiting_since -- Status server nhận trước lần bấm mà nay mới đọc tới thì chưa chứng minh Máy còn chạy bản này.
   ) x
   WHERE r.stage = 'trial' AND r.clock_from IS NULL AND x.first_loaded IS NOT NULL
     AND r.held_at IS NULL AND r.paused_at IS NULL -- Đang bị giữ hay tạm dừng thì đồng hồ thử chưa được chạy.
   ```

4. Hỏi kết luận bằng câu dưới. `release` thì làm mục 26.5. Một lý do thì giữ lại bằng câu này, rồi ghi `content_alert` và kiểm toán:

   ```sql
   -- Giữ bản đang thử lại. $1 giờ PostgreSQL, $2 lý do câu kết luận vừa trả.
   UPDATE content_release SET held_at = $1, held_reason = $2,
     -- Lý do restored: không biết đã thử thật bao lâu, nên Cho đi tiếp là thử lại từ đầu, tính từ lúc có Máy báo đang chạy bản này, như
     -- mục 27.4. Để nguyên thì cả quãng từ lúc sao lưu tới giờ được tính là đã thử. waiting_since thì Cho đi tiếp tự đặt lại.
     clock_from = CASE WHEN $2 = 'restored' THEN NULL ELSE clock_from END
   WHERE stage = 'trial'
   ```

5. Xét phiên bản mới nhất và lời nhắc 7 ngày (mục 30).
6. Ghi `last_sweep_at`.

Kết luận dựa trên **một câu hỏi cho từng Máy thử**: đã nói được gì tốt về nó chưa. Câu này là định nghĩa duy nhất; con số trên trang và nút Cho đi tiếp cũng đọc từ nó:

```sql
-- Mỗi dòng là một Máy đã được phép nạp bản đang thử và chưa báo lỗi, kèm một câu trả lời duy nhất: đã nói được gì tốt về nó chưa.
-- $1: giờ PostgreSQL. Câu kết luận, con số trên trang và nút Cho đi tiếp đều đọc từ đây. Không lọc theo vòng đời: gỡ hay cài lại một
-- Máy đã chết lặng không làm bản này tốt lên.
SELECT x.agent_id, x.unsure, x.unsure AND x.gone AS lost, -- lost: chưa ổn, mà cũng không chờ được tin gì nữa.
       x.gone AND x.written_off_at IS NOT NULL AND NOT (x.running AND x.content_at > x.written_off_at) AS written_off, -- Người đã biết và cho qua. Sau đó nó lại báo đang chạy bản này thì xét lại.
       NOT x.unsure AND x.present AS healthy -- Không vướng điều nào dưới đây, và là bản cài còn dùng.
FROM (
  SELECT l.agent_id, l.written_off_at, s.content_at,
         s.content_version IS NOT DISTINCT FROM tr.version AS running,
         a.lifecycle IN ('active', 'lost') AS present, -- Bản cài còn dùng.
         a.lifecycle NOT IN ('active', 'lost') OR tg.group_id IS NULL AS gone, -- Đã gỡ, đã cài lại, hoặc đã rời nhóm thử.
         COALESCE( -- Thiếu một mốc để so thì coi là chưa ổn: không chắc thì không được tự ra.
         s.content_at < $1::timestamptz - interval '5 minutes' -- Chưa ổn: 5 phút nay không có tin nào, tức là hụt ít nhất bốn Status liền,
           -- hoặc chưa báo đều đủ 10 phút: Máy vừa nối lại thì tin tốt cũ tới trước, tin báo lỗi hay báo đã chết nằm ngay sau nó,
           OR s.content_at < s.content_steady_from + interval '10 minutes'
           OR $1 < GREATEST(l.asked_at, l.loaded_at) + interval '30 minutes' -- hoặc vừa được phép hay vừa nạp,
           OR s.content_version IS DISTINCT FROM tr.version -- hoặc được phép nạp mà không chạy bản này, kể cả khi chưa từng báo gì (NULL),
           OR s.content_crashes > 0, true) AS unsure -- hoặc đã chết đột ngột vì nó rồi bật lại, và từ đó chưa chạy yên đủ 8 giờ.
  FROM agent a
/* mục 23.2 */
  JOIN content_load l ON l.release_id = tr.release_id AND l.agent_id = a.agent_id AND l.state IN ('loading', 'loaded')
  LEFT JOIN agent_status_report s ON s.agent_id = a.agent_id
) x
```

Câu kết luận:

```sql
-- $1 giờ PostgreSQL vừa đọc sau khi khoá content_rollout.
-- Trả một dòng khi có bản đang thử, không bị giữ và không tạm dừng: release, một lý do giữ lại, hoặc NULL là chờ tiếp.
WITH cur AS (
  SELECT r.*, r.clock_from + make_interval(hours => r.trial_hours) AS deadline FROM content_release r
  WHERE r.stage = 'trial' AND r.held_at IS NULL AND r.paused_at IS NULL
), facts AS (
  SELECT count(*) AS total, count(*) FILTER (WHERE unsure) AS unsure, count(*) FILTER (WHERE healthy) AS healthy FROM (
/* mục 26.4, từng Máy thử */
  ) t WHERE NOT (lost AND written_off) -- Người đã biết Máy này không còn xét được.
), fresh AS ( -- Chưa ai cho qua: cùng câu với hai con số trên trang.
  SELECT count(*) FILTER (WHERE new_failure) AS failures, COALESCE(sum(new_files), 0) AS files FROM (
/* mục 26.3 */
  ) n
)
SELECT CASE
  -- Máy thử đã thấy một dấu mà database không có: database vừa quay về bản cũ (mục 27.3). Đã thấy, không cần đã làm theo.
  WHEN EXISTS (SELECT 1 FROM agent a
/* mục 23.2 */
               JOIN agent_status_report s ON s.agent_id = a.agent_id
               WHERE s.content_seen > ro.last_mark AND a.lifecycle IN ('active', 'lost')
                 AND (tg.group_id IS NOT NULL OR EXISTS (SELECT 1 FROM content_load l WHERE l.release_id = tr.release_id AND l.agent_id = a.agent_id))) THEN 'restored'
  WHEN fresh.failures > 0 THEN 'load_failed'
  WHEN fresh.files > 10 THEN 'quarantine'
  WHEN cur.clock_from IS NULL THEN CASE WHEN $1 >= cur.waiting_since + interval '24 hours'
    AND $1 >= ro.resumed_at + interval '1 hour' THEN 'not_loaded' END -- Dịch vụ vừa chạy lại thì cho Máy một giờ để nối và nạp.
  WHEN $1 < cur.deadline THEN NULL
  WHEN f.healthy > 0 AND NOT (f.unsure >= 2 AND f.unsure * 5 > f.total) AND k.version IS NOT NULL THEN 'release'
  WHEN $1 >= GREATEST(cur.deadline, ro.resumed_at, cur.waiting_since) + interval '24 hours'
    THEN CASE WHEN k.version IS NULL THEN 'package_missing' ELSE 'silent' END
END AS verdict
FROM cur CROSS JOIN facts f CROSS JOIN fresh CROSS JOIN content_rollout ro
LEFT JOIN package_catalog k ON k.kind = 'content' AND k.version = cur.version AND k.manifest_sha256 = cur.manifest_sha256
```

**Điều kiện để tự ra**, xét khi đã hết giờ thử, cả ba phải đúng:

1. Có ít nhất một Máy thử **khoẻ**: không vướng điều nào ở danh sách "chưa ổn" dưới đây, và là bản cài còn dùng. Máy đã gỡ vài phút trước không chứng minh được gì (Đ43).
2. Số Máy **chưa ổn** dưới 2, hoặc không quá 20% số Máy đã được phép nạp.
3. Gói còn trong kho.

**Chưa ổn** là một trong năm điều, với mọi Máy đã được phép nạp mà chưa báo lỗi, **dù nay nó ở nhóm nào và bản cài còn hay không**:

- **5 phút** nay không có `Status` nào. Agent gửi mỗi phút, nên đó là hụt ít nhất bốn tin liền. Xét **lúc này**, không xét "từng báo sau khi nạp": bản xấu có thể chỉ làm chết Máy sau vài giờ, và chín Máy báo đều rồi cùng chết thì không được coi là chín Máy tốt.
- Vừa nối lại: chưa **báo đều đủ 10 phút** tới tin gần nhất. Tin đang có có thể là tin cũ Máy ghi lúc mất mạng.
- Vừa được phép hay vừa nạp, chưa đủ 30 phút. Hai Máy nạp sát giờ hết thử rồi chết ngay cũng chưa ai biết gì về chúng.
- Đã được phép nạp, mà vẫn chạy bản khác. Công cụ quét treo lúc nạp thì trông đúng như vậy.
- Đã **chết đột ngột** vì bản này rồi bật lại được, và từ đó chưa chạy yên đủ 8 giờ (`crashes` lớn hơn 0, Đ44).

**Gỡ, cài lại hay chuyển nhóm một Máy không làm bản này tốt lên** (Đ39). Ví dụ: 10 Máy thử, 9 Máy chết lặng sau khi nạp. Bộ phận hỗ trợ cài lại cả 9. Chín bản cài cũ chuyển sang đã gỡ; nếu bỏ chúng ra khỏi phép tính thì còn 1 Máy tốt trên 1 Máy, và bản làm chết 9 Máy tự ra cả tổ chức. Vì vậy chúng vẫn là chưa ổn. Chỉ có một cách bỏ qua: bản bị giữ sau 24 giờ, người trực thấy "9 Máy đã gỡ hoặc rời nhóm lúc chưa ổn" và bấm **Cho đi tiếp**. Lần bấm ghi `written_off_at` cho đúng 9 Máy đó. Về sau một Máy trong số ấy lại báo đang chạy bản này thì nó được xét như mọi Máy khác.

**Vì sao đòi báo đều 10 phút, với mọi Máy.** Lỗi của một Máy có thể đã xảy ra mà server chưa biết: nằm chờ trong Redpanda, hoặc còn trên Máy vì mất mạng. Lúc mọi thứ chạy lại, tin tốt cũ tới trước tin báo lỗi hay báo đã chết, và một lượt quét chen vào giữa sẽ cho bản xấu ra. Ví dụ: ba Máy thử, hai Máy hỏng lúc mất mạng rồi cùng nối lại. Giữa tin tốt cũ và tin báo hỏng, cả hai trông như Máy tốt; chỉ đòi Máy thứ ba báo đều thì bản ra ngay lúc đó. Agent gửi `Status` theo đúng thứ tự, và topic `agent.status` có một partition. Vì vậy một Máy đã báo đều 10 phút tới tận lúc này thì mọi tin cũ hơn của nó, và của các Máy khác đã tới server trước đó, đều đã được đọc. Sau này tăng số partition của topic đó thì phải xét lại chỗ này.

**Vì sao 5 phút, mà không lâu hơn cho đỡ oan.** Trước vòng 4 ngưỡng này là 30 phút. Lịch quét làm chín trên mười Máy chết 23 phút trước khi hết giờ thử: chín Máy đó chưa phải là chưa ổn, cũng không phải là khoẻ, nên không ai tính tới chúng. Còn một Máy khoẻ là bản ra mọi Máy. Hai câu hỏi "khoẻ" và "chưa ổn" vì vậy phải dùng cùng một ngưỡng, để không Máy nào lọt vào giữa. Riêng "vừa được phép, vừa nạp" vẫn là 30 phút: lúc đó cần thời gian để biết Máy ra sao, không phải để biết nó còn sống không.

**Hai chỗ hở còn lại**, chấp nhận:

- Máy chết trong **5 phút cuối** của giờ thử thì server chưa kịp biết, và bản vẫn ra. Chờ thêm bao lâu cũng có một quãng cuối như vậy.
- Máy chết **sau khi** bản đã chạy yên đủ 8 giờ trên nó, chỉ có thể xảy ra khi giờ thử đặt dài hơn 8 giờ. Lúc nó im thì vẫn là chưa ổn; bật lại rồi thì không còn dấu vết, vì Agent đã thôi đếm (mục 24.4).

**Bản tốt có bị kẹt không.** Không; có thể ra muộn hơn, và quá 24 giờ thì có người được báo.

| Máy thử | Bản tốt ra lúc nào |
| --- | --- |
| Một Máy tắt, hoặc không quá 20% đang tắt | Đúng giờ |
| Từ 2 Máy trở lên và quá 20% vừa bật hay vừa nối lại mạng | Muộn hơn 10 phút, tính từ lúc nối lại |
| Tan ca, từ 2 Máy trở lên và quá 20% đang tắt | Sáng hôm sau, khi đủ Máy bật lại và có một Máy báo đều 10 phút. Hết giờ thử tối thứ Sáu thì tối thứ Bảy bị giữ `silent`, thứ Hai có người bấm Cho đi tiếp |
| 4 trên 10 Máy mất điện một lần cùng lúc | Khi đủ Máy trong số đó đã chạy yên 8 giờ, khoảng một ngày làm việc. Quá 24 giờ sau giờ thử thì bị giữ; Cho đi tiếp cho chúng thêm 24 giờ |
| Máy thử duy nhất mất mạng 3 phút trong mỗi 12 phút | Trong 20 phút sau khi hết giờ thử |
| Máy thử duy nhất không bao giờ báo đều nổi 10 phút | Không tự ra; bị giữ sau 24 giờ kèm cảnh báo |

**Cho đi tiếp không xoá số lần chết.** Máy đã chết vì bản này mà còn trong nhóm thử thì vẫn là chưa ổn sau khi bấm: người bấm đã xem lỗi, chứ Máy chưa chứng minh được gì. Đường ra là một trong bốn: nó chạy yên đủ 8 giờ; nó chết đủ ba lần và thành một lỗi để xem; nó rời nhóm hay bị gỡ rồi được cho qua; hoặc bấm **Phát hành ngay**. Máy đã rời nhóm và đã được cho qua mà lại báo đang chạy bản này với `crashes` lớn hơn 0 thì được xét lại, như mọi Máy sống lại.

**Đồng hồ thử** chạy từ lúc Máy đầu tiên báo đã nạp (Q21), và chỉ tin một Máy đang chạy bản đó, có tin nhận **sau** lần bấm, và mang dấu của lần phát hành này. Bấm thử lại một bản mà vài Máy đang chạy sẵn thì có hai loại tin cũ:

- Tin cuối của một Máy đã tắt, còn nằm chờ trong Redpanda: giờ nhận trước lần bấm.
- Tin Máy ghi lúc mất mạng, tới server sau lần bấm: dấu vẫn là dấu của lần thử trước, vì Máy chưa biết quyết định mới.

Đọc một trong hai mà cho đồng hồ chạy thì bản có thể ra khi chưa Máy nào thật sự chạy đủ giờ.

`content_at` là giờ PostgreSQL lúc server **nhận** `Status` lần đầu (`ReserveUplink`), không phải lúc Agent Management đọc nó. Vì vậy tin cũ của một Máy đã chết, đọc bù sau khi dịch vụ chạy lại, không làm Máy đó trông như còn sống. Tin nhận lúc đồng hồ PostgreSQL chạy nhanh thì mang một giờ ở tương lai; bước 1 coi như nửa giờ nay chưa nghe gì từ Máy đó, không coi là vừa báo.

| Lý do giữ | Câu trên trang |
| --- | --- |
| `load_failed` | 2 Máy thử không nạp được bản này |
| `quarantine` | 11 tệp bị cách ly trên Máy thử trong lúc thử |
| `not_loaded` | Sau 24 giờ chưa Máy thử nào nạp bản này |
| `silent` | Đã đợi thêm 24 giờ sau giờ thử mà 9 trên 10 Máy thử chưa ổn: không báo về, vừa chết đột ngột, hoặc chưa chạy được bản này |
| `package_missing` | Gói không còn trong kho nên không ra mọi Máy được |
| `restored` | Database vừa được khôi phục, bản này có thể đã bị bỏ sau đó |

Bản làm chết mọi Máy thử **trước** khi chúng kịp báo thì `clock_from` không bao giờ có, và bản bị giữ sau 24 giờ. Bản làm chết chúng **sau** khi báo thì rơi vào `silent`, dù chúng có bật lại hay không; chết đủ ba lần thì là `load_failed`. Đường nào cũng không ra khỏi nhóm thử.

### 26.5 Ra mọi Máy, và cho đi tiếp

Mỗi đường phát hành là một chuỗi câu dựng sẵn, trong một giao dịch đã khoá `content_rollout`. Thứ tự là bắt buộc, vì database chỉ cho mỗi trạng thái và mỗi phiên bản một dòng chưa kết thúc, xét ở **từng câu**:

| Đường | Các câu, đúng thứ tự | Dấu |
| --- | --- | --- |
| Phát hành, có nhóm thử | (a), (b) | Cấp mới |
| Phát hành khi chưa chọn nhóm thử; Phát hành ngay một bản trong kho | (a), (c), (d) | Cấp mới |
| Phát hành ngay **chính bản đang thử**, kể cả đang bị giữ hay tạm dừng | (c), (e), (f) | Cấp mới |
| Lượt quét thấy `release` | (c), (f) | Dấu dòng đó đang có |
| Quay lại bản trước | Câu ở mục 27.2, rồi (d) với `origin = 'return'` | Cấp mới |
| Chạy tiếp bản đang phát hành | (g) | Cấp mới |
| Cho đi tiếp, và Chạy tiếp bản đang thử | Câu ở cuối mục này | Cấp mới |

Đường nào cũng kết thúc bằng câu ở mục 23.3 rồi câu tăng `revision` ở mục 23.1.

(a) Bản đang thử thôi thử:

```sql
-- Bản đang thử nhường chỗ cho bản vừa bấm phát hành. $1 giờ PostgreSQL. Không có bản nào đang thử thì không đổi dòng nào.
UPDATE content_release SET stage = 'ended', ended_at = $1, ended_reason = 'superseded',
  held_at = NULL, held_reason = NULL, paused_at = NULL, paused_reason = NULL -- Chỉ bản đang thử mới được có held_at.
WHERE stage = 'trial'
```

(b) Vào nhóm thử:

```sql
-- Vào nhóm thử. $1 phiên bản, $2 manifest_sha256 của dòng danh mục đã khoá, $3 dấu mới, $4 mảnh nội dung mang dấu đó, khoảng chờ 0,
-- $5 giờ PostgreSQL, $6 và $7 người bấm, $8 nhóm thử, $9 số giờ thử.
INSERT INTO content_release (version, manifest_sha256, origin, stage, first_mark, mark, content, started_at, started_by, started_by_name,
  trial_group_id, trial_hours, waiting_since)
VALUES ($1, $2, 'release', 'trial', $3, $3, $4, $5, $6, $7, $8, $9, $5)
```

(c) Nhường chỗ:

```sql
-- Nhường chỗ "đang phát hành" cho một bản khác. $1 giờ PostgreSQL. Hai câu riêng, đúng thứ tự này: chỉ mục content_release_open không
-- cho hai bản cùng một trạng thái, dù chỉ trong giao dịch.
-- Bản đang phát hành mà đang bị tạm dừng thì có người đã nghi ngờ nó: nó kết thúc, và bản trước cũ giữ nguyên chỗ. Không thì bản trước cũ kết thúc như thường.
UPDATE content_release SET stage = 'ended', ended_at = $1, ended_reason = 'replaced'
WHERE stage = CASE WHEN EXISTS (SELECT 1 FROM content_release WHERE stage = 'released' AND paused_at IS NOT NULL) THEN 'released' ELSE 'previous' END;
UPDATE content_release SET stage = 'previous' WHERE stage = 'released'; -- Không đổi dòng nào khi câu trên đã kết thúc nó.
```

(d) Ra thẳng mọi Máy:

```sql
-- Dòng mới ra thẳng mọi Máy. $1 tới $7 như câu vào nhóm thử, riêng mảnh nội dung có khoảng chờ của lúc ra mọi Máy (Quay lại: 0);
-- $8 nút đã bấm: release, release_now hoặc return; $9 lý do, NULL khi bấm Phát hành.
INSERT INTO content_release (version, manifest_sha256, origin, stage, first_mark, mark, content, started_at, started_by, started_by_name,
  reason, released_at, effective_from)
VALUES ($1, $2, $8, 'released', $3, $3, $4, $5, $6, $7, $9, $5, $5)
```

Phát hành ngay chính bản đang thử cũng phải giữ được dòng danh mục của đúng nội dung đã bấm cho thử (mục 29). Danh mục đã đổi nội dung của phiên bản đó thì trả `CONTENT_UNAVAILABLE`, vì mảnh mới sẽ không được gửi cho Máy nào.

(e) Ghi người bấm Phát hành ngay:

```sql
-- Chỉ khi có người bấm Phát hành ngay ở bản đang thử: từ nay dòng này là do lần bấm đó. Ai bấm cho thử, lúc nào thì còn trong kiểm
-- toán. $1 giờ PostgreSQL, $2 lý do, $3 và $4 người bấm. Chạy trước câu (f), lúc dòng còn là trial.
UPDATE content_release SET origin = 'release_now', reason = $2, started_at = $1, started_by = $3, started_by_name = $4
WHERE stage = 'trial'
```

(f) Bản đang thử ra mọi Máy:

```sql
-- Bản đang thử ra mọi Máy. $1 giờ PostgreSQL, $2 mảnh nội dung mới (khoảng chờ ngẫu nhiên của lúc ra mọi Máy), $3 dấu nằm trong mảnh
-- đó: lượt quét thì là dấu dòng này đang có, Phát hành ngay thì là dấu vừa cấp.
UPDATE content_release SET stage = 'released', content = $2, released_at = $1, effective_from = $1,
  mark = $3, -- Phải là đúng dấu trong mảnh: Máy xin nạp bằng dấu của mảnh, và mục 26.1 so nó với cột này. first_mark thì giữ, để lỗi của lúc thử vẫn được ghi.
  held_at = NULL, held_reason = NULL, paused_at = NULL, paused_reason = NULL
WHERE stage = 'trial'
```

(g) Chạy tiếp:

```sql
-- Chạy tiếp bản đang phát hành. $1 giờ PostgreSQL, $2 dấu mới, $3 mảnh nội dung mang dấu đó, khoảng chờ của lúc ra mọi Máy.
UPDATE content_release SET mark = $2, content = $3, effective_from = $1, paused_at = NULL, paused_reason = NULL
WHERE stage = 'released' AND paused_at IS NOT NULL -- Không đổi dòng nào thì trả RELEASE_ENDED.
```

Câu (c) là chỗ duy nhất quyết định bản nào thành bản trước. Hạn 3 ngày của Máy không đạt không đếm từ `effective_from`: nó đếm từ lúc Máy bắt đầu đi sau, đứng lại khi tạm dừng và đếm tiếp khi Chạy tiếp ([LLD 9.14 mục 3.5](09-14-dashboard-va-so-lieu-theo-ngay.md#35-máy-nợ-gì-từ-lúc-nào), Q45, Q47).

**Dấu trong mảnh và cột `mark` phải đi cùng nhau.** Cấp dấu mới, ghép nó vào mảnh mà quên cột `mark` thì server từ chối mọi lần xin nạp của bản đang phát hành, và bỏ qua cả lỗi Máy báo về, vì dấu Máy gửi lớn hơn dấu của dòng. Tạm dừng rồi Chạy tiếp cũng không gỡ được nếu câu (g) quên theo; chỉ còn cách phát hành một bản khác hoặc Quay lại.

Ví dụ của Đ28: bản 2 đang phát hành, bản 1 là bản trước. Bắt nhầm, nên `quantri` tạm dừng bản 2, rồi bản 3 ra mọi Máy. Bản 2 kết thúc, bản 1 **vẫn** là bản trước. Tạm dừng bản 3, hay bấm Quay lại, thì Máy được giao bản 1, không phải bản 2. Bản 2 không bị đánh dấu lỗi: tạm dừng chưa phải là chê. Muốn chê thì bấm Quay lại hoặc Bỏ.

**Cho đi tiếp**, trong một giao dịch:

1. Ghi nhận đúng những gì người bấm đã thấy. Trang gửi kèm số lỗi, số tệp, và số Máy đã gỡ hoặc rời nhóm lúc chưa ổn:

   ```sql
   -- Nút Cho đi tiếp, sau khi đã khoá content_rollout. $1 giờ PostgreSQL; $2, $3, $4: unreviewed_failures, unreviewed_files và
   -- unreviewed_lost mà trang đang hiện.
   -- Trả ok và ba số lúc này. ok = false thì chưa ghi gì: tình hình đã xấu hơn, giao dịch dừng với ROLLOUT_CHANGED.
   WITH x AS MATERIALIZED ( -- Ảnh chụp. Chỉ ghi nhận đúng những gì đếm được ở đây: lỗi tới sau đó vẫn giữ bản lại.
   /* mục 26.3 */
   ), y AS MATERIALIZED (
     SELECT agent_id FROM (
   /* mục 26.4, từng Máy thử */
     ) t WHERE t.lost AND NOT t.written_off
   ), n AS MATERIALIZED (
     SELECT f.failures, f.files, g.lost,
            f.failures <= $2::bigint AND g.lost <= $4::bigint
              AND f.files <= $3::bigint + 10 AS ok -- Máy thử vẫn chạy bản này nên số tệp nhích lên từng chút; thêm tới 10 tệp thì không bắt xem lại.
     FROM (SELECT count(*) FILTER (WHERE new_failure) AS failures, COALESCE(sum(new_files), 0) AS files FROM x) f
     CROSS JOIN (SELECT count(*) AS lost FROM y) g
   ), loads AS (
     UPDATE content_load l SET quarantined_ok = GREATEST(l.quarantined_ok, x.quarantined),
       acknowledged = l.acknowledged OR (x.new_failure AND l.failed_at = x.failed_at), -- Lỗi mới vừa thay lỗi trong ảnh chụp thì chưa ai thấy.
       written_off_at = CASE WHEN y.agent_id IS NOT NULL THEN $1::timestamptz ELSE l.written_off_at END
     FROM x LEFT JOIN y USING (agent_id) CROSS JOIN n
     WHERE n.ok AND l.agent_id = x.agent_id AND l.release_id = (SELECT release_id FROM content_release WHERE stage = 'trial')
       AND (x.new_failure OR x.quarantined > l.quarantined_ok OR y.agent_id IS NOT NULL)
   ), files AS (
     UPDATE content_trial_file q SET acknowledged = true
     FROM n WHERE n.ok AND NOT q.acknowledged AND q.release_id = (SELECT release_id FROM content_release WHERE stage = 'trial')
   )
   SELECT ok, failures, files, lost FROM n
   ```

   `ok = false` thì dừng với `ROLLOUT_CHANGED`, trang tải lại và hiện con số mới. Ghi nhận bằng cờ chứ không so giờ lỗi với giờ bấm: lỗi ghi lúc đồng hồ nhanh một ngày sẽ giữ bản lại mãi.
2. Cấp dấu mới (mục 23.1), rồi cho đồng hồ thử chạy tiếp từ chỗ đã đứng. Câu này không đổi dòng nào thì cả giao dịch dừng với `RELEASE_ENDED`:

   ```sql
   -- Cho đi tiếp và Chạy tiếp một bản đang thử dùng chung câu này. $1 giờ PostgreSQL, $2 dấu mới, $3 mảnh nội dung mới,
   -- $4: true là Cho đi tiếp, false là Chạy tiếp. Không đổi dòng nào thì cả giao dịch dừng với RELEASE_ENDED.
   UPDATE content_release SET mark = $2, content = $3,
     waiting_since = $1, -- Hai hạn 24 giờ của mục 26.4 tính lại từ lần bấm.
     -- Dời mốc đúng bằng quãng đã đứng. GREATEST: mốc dừng lỡ nằm ở tương lai thì quãng đứng là 0, không phải số âm, nếu không giờ thử bị rút ngắn.
     clock_from = CASE WHEN clock_from IS NOT NULL THEN LEAST($1, clock_from + GREATEST($1::timestamptz - LEAST(held_at, paused_at), interval '0')) END,
     held_at = NULL, held_reason = NULL, paused_at = NULL, paused_reason = NULL
   WHERE stage = 'trial'
     AND CASE WHEN $4 THEN held_at IS NOT NULL -- Chỉ Cho đi tiếp mới gỡ được việc giữ lại, vì chỉ nó hỏi người bấm đã thấy những lỗi nào.
       ELSE held_at IS NULL AND paused_at IS NOT NULL END
   ```

3. Chạy câu ở mục 23.3 và câu tăng `revision`.

**Máy nào thử lại.** Dấu mới cho Máy bị `engine`, `storage`, `package_invalid` thử lại. Máy đã chết ba lần (`crash`) hoặc không trả lời ba lần (`no_answer`) thì **không** (Đ34). `ContentRelease.not_retrying` là số Máy đó: dòng `content_load` của bản này có `state = 'failed'` và `failure` là một trong hai lý do ấy. Trang ghi ở hộp xác nhận (mục 33). Nhóm thử chỉ có toàn Máy như vậy thì không còn Máy nào chạy bản này, nên bản không tự ra được và sẽ bị giữ lần nữa: `silent` khi quá giờ thử 24 giờ, hoặc `not_loaded` khi sau 24 giờ đồng hồ thử vẫn chưa chạy. Người trực đã xem và vẫn muốn ra thì bấm **Phát hành ngay**.

**Chạy tiếp** một bản đang thử chỉ làm bước 2, với `$4` là `false`, và bước 3: nó không cho qua lỗi nào. Bản vừa bị giữ vừa bị tạm dừng thì Chạy tiếp bị từ chối; điều kiện đó nằm trong câu lệnh, để quên kiểm trong mã cũng không gỡ nhầm việc giữ. Máy khác lỗi, hoặc thêm hơn 10 tệp mới, thì bản bị giữ lần nữa.

## 27. Các thao tác

### 27.1 Phát hành, bỏ, chọn nhóm thử

| Nút | Điều kiện | Server làm |
| --- | --- | --- |
| **Phát hành** | Phiên bản có trong danh mục (`FOR SHARE`), cao hơn bản đang phát hành và cao hơn bản đang thử | Có nhóm thử: thành Đang thử, chép nhóm và số giờ lúc đó vào dòng; bản đang thử cũ thành `superseded`. Không có nhóm thử: ra mọi Máy, trang đã nhắc trước khi bấm |
| **Phát hành ngay** | Như trên, và nhận cả chính bản đang thử hay đang bị giữ. Lý do 10–500 ký tự | Ra mọi Máy với dấu mới. Là chính bản đang thử thì dòng đó ghi lại nút, lý do, giờ và người của lần bấm này; ai bấm cho thử thì còn trong kiểm toán |
| **Cho đi tiếp** | Bản đang bị giữ | Mục 26.5 |
| **Bỏ bản này** | Bản đang thử, kể cả đang bị giữ hay tạm dừng | Đánh dấu lỗi. Lệnh rút của lần bấm làm Máy thử đã nạp phải rời (mục 24.2). Chưa phát hành bản nào, và trên đĩa không có bản trước, thì chúng ở lại bản này tới lần phát hành hay lần thử sau. Lời người bấm để lại nằm ở `ended_note`, không đè lý do của lần phát hành. Câu lệnh ở dưới bảng |
| **Nhóm thử, thời gian thử** | Nhóm đang dùng, không phải nhóm gốc; 1–72 giờ | Áp dụng từ lần phát hành kế tiếp. Bản đang thử giữ nhóm và số giờ của nó. `revision` cũng tăng, nên người đang mở hộp Phát hành thấy nhóm thử mới trước khi bấm |

Phát hành và Phát hành ngay chạy các câu theo bảng ở mục 26.5. Bỏ thì cấp dấu, chạy câu này, rồi câu ở mục 23.3 và câu tăng `revision`:

```sql
-- Bỏ bản đang thử. $1 giờ PostgreSQL, $2 dấu vừa cấp, $3 lời người bấm, NULL khi không ghi.
UPDATE content_release SET stage = 'ended', ended_at = $1, ended_reason = 'dropped', bad_at = $1, ended_note = $3,
  withdraw_mark = $2, withdraw_above = (SELECT version FROM content_release WHERE stage = 'released'), -- Lệnh rút: rời mọi bản cao hơn bản đang phát hành. Chưa phát hành bản nào thì NULL: rời mọi bản.
  held_at = NULL, held_reason = NULL, paused_at = NULL, paused_reason = NULL
WHERE stage = 'trial' -- Không đổi dòng nào thì trả RELEASE_ENDED.
```

- Bản từng bị đánh dấu lỗi không tự phát hành lại. Người bấm Phát hành nó thì server trả `RELEASE_MARKED_BAD`, trang hỏi lại, và lần gửi sau có `confirm_bad`.
- Muốn thấp hơn bản đang phát hành thì dùng **Quay lại**, không dùng Phát hành: Máy không tự lùi, nên phát hành bản thấp hơn sẽ không có tác dụng mà trang vẫn ghi là đang phát hành.
- Nhóm thử đã bị xoá thì `TRIAL_GROUP_GONE`, không lặng lẽ ra thẳng.
- Xoá nhóm: sau khi khoá dòng nhóm `FOR UPDATE` như nay thì chạy câu dưới; `true` thì trả `TRIAL_GROUP_IN_USE`. Bản đã ra mọi Máy thì không cần nhóm thử của nó nữa. Chọn nhóm và phát hành giữ `FOR KEY SHARE` trên dòng nhóm, nên hai bên chờ nhau. Dời nhóm hay chuyển Máy thì được, và có tác dụng ngay với bản đang thử.

```sql
-- $1 nhóm sắp xoá, sau khi đã khoá dòng nhóm FOR UPDATE. Trả true thì từ chối với TRIAL_GROUP_IN_USE.
SELECT EXISTS (SELECT 1 FROM content_rollout WHERE trial_group_id = $1) -- Nhóm thử đã chọn cho lần kế tiếp.
    OR EXISTS (SELECT 1 FROM content_release WHERE stage = 'trial' AND trial_group_id = $1) -- Nhóm đang thử. Bản đã ra mọi Máy thì không cần nhóm đó nữa.
```

### 27.2 Tạm dừng, chạy tiếp, quay lại

**Tạm dừng** bản đang thử hoặc đang phát hành: mọi lần xin nạp từ lúc đó bị từ chối. Máy đã nạp vẫn dùng. Tạm dừng bản đang phát hành thì Máy chưa có nó được giao bản trước (Đ16); bản đang thử không bị ảnh hưởng.

**Chạy tiếp**: bản đang phát hành thì chạy câu (g) ở mục 26.5, với dấu mới và `effective_from` là lúc này; bản đang thử thì như cuối mục 26.5, và chỉ khi nó không bị giữ. Máy từng lỗi với bản này được thử lại, trừ Máy đã chết ba lần hoặc không trả lời ba lần vì nó (Đ34).

**Quay lại bản trước**, trong một giao dịch:

1. Khoá dòng danh mục của bản trước. Không còn thì `CONTENT_UNAVAILABLE`; không có bản trước thì `NO_PREVIOUS_CONTENT`.
2. Cấp dấu M. Bản đang phát hành kết thúc với `returned`, `bad_at`, và mang lệnh rút "mọi bản cao hơn bản trước, dấu M". Dòng của bản trước kết thúc với `replaced`. Bản đang thử kết thúc với `stopped`, không có `bad_at`, và trở lại kho; nó cao hơn bản trước nên lệnh rút đó phủ luôn nó.

   ```sql
   -- Rời bản đang phát hành để quay lại bản trước. $1 giờ PostgreSQL, $2 dấu vừa cấp, $3 lý do. Kết thúc cả ba dòng đang mở, kể cả
   -- dòng của bản trước: nó được phát hành lại bằng một dòng mới, và một phiên bản không được có hai dòng chưa kết thúc.
   UPDATE content_release SET stage = 'ended', ended_at = $1,
     ended_reason = CASE stage WHEN 'released' THEN 'returned' WHEN 'previous' THEN 'replaced' ELSE 'stopped' END,
     bad_at = CASE WHEN stage = 'released' THEN $1::timestamptz END, -- Chỉ bản đang phát hành bị chê; bản đang thử chỉ dừng lại.
     ended_note = CASE WHEN stage = 'released' THEN $3::text END,
     withdraw_mark = CASE WHEN stage = 'released' THEN $2::bigint END, -- Lệnh rút: rời mọi bản cao hơn bản trước, kể cả bản đang thử vừa dừng.
     withdraw_above = CASE WHEN stage = 'released' THEN (SELECT version FROM content_release WHERE stage = 'previous') END,
     held_at = NULL, held_reason = NULL, paused_at = NULL, paused_reason = NULL
   WHERE stage <> 'ended'
   ```

3. Thêm dòng mới cho phiên bản của bản trước bằng câu (d) ở mục 26.5, `origin = 'return'`, dấu M, khoảng chờ 0. Từ đây không còn bản trước nào, cho tới lần phát hành sau. Lý do của người bấm nằm ở `reason` của dòng này, và ở `ended_note` của bản vừa rời.
4. Chạy câu ở mục 23.3 và câu tăng `revision`.

Máy chưa từng nhận bản xấu thì đang ở đúng bản này, không phải làm gì. Máy đang chạy bản xấu thì rời nó, **kể cả khi bản đích từng làm Máy này chết**: về bản trước trên đĩa, không có thì thử lại bản đích (Đ40). Bấm quay lại hai lần liền thì lần sau bị từ chối vì không còn bản trước.

**Lúc không quay lại được.** Kho chỉ giữ bản đang phát hành, bản trước và bản đang thử (Q17), nên nút này tắt khi: mới phát hành bản đầu tiên; vừa Quay lại xong; bản đầu tiên bị dừng rồi bị thay (mục 26.5); hoặc gói của bản trước không còn trong kho. Ba lúc đầu thì chỉ còn cách phát hành một bản cao hơn. Lúc cuối thì nhập lại đúng tệp đó rồi bấm. Trong khi chờ, **Tạm dừng** vẫn chặn được Máy chưa nhận.

Tệp đã cách ly nhầm **không** tự trở về: tệp nào cũng có thể là mã độc thật mà bản kia bắt đúng. Trang nói rõ và dẫn tới các Máy có tệp bị cách ly (mục 33).

### 27.3 Khôi phục database

Quy trình như nay: dừng dịch vụ, nạp bản sao, chạy `command restored`, mở lại. Lệnh đó làm thêm trong cùng giao dịch:

```sql
-- command restored chạy khối này khi dịch vụ còn dừng. Agent Management cũng tự chạy nó lúc khởi động khi thấy bảng đã bị dựng lại.
-- $1: giờ PostgreSQL. Không đụng tới content_load: lỗi, số tệp cách ly và lần xin chưa có kết quả đều là bằng chứng về bản đang thử.
UPDATE content_rollout SET resumed_at = $1,
  database_ref = (SELECT system_identifier FROM pg_control_system()) || '/' || tableoid, -- Nhận bản database này: lần khởi động sau không làm lại.
  revision = GREATEST(revision + 1, (extract(epoch FROM $1::timestamptz) * 1000)::bigint), -- Trang mở từ trước lúc khôi phục không bấm được nữa.
  last_mark = GREATEST(last_mark, (extract(epoch FROM $1::timestamptz) * 1000)::bigint) + 3600000; -- Vượt mọi dấu đã cấp sau bản sao, kể cả khi máy chủ mới chậm hơn một giờ.
UPDATE content_release SET held_at = COALESCE(held_at, $1), held_reason = COALESCE(held_reason, 'restored'), -- Có thể đã bị bỏ sau lúc sao lưu.
  -- Không biết đã thử thật bao lâu, nên Cho đi tiếp là thử lại từ đầu, như mục 27.4. Bản đã bị giữ sẵn trong bản sao cũng vậy.
  clock_from = NULL
WHERE stage = 'trial';
UPDATE content_release SET paused_at = $1, paused_reason = 'restored' WHERE stage = 'released' AND paused_at IS NULL; -- Có thể đã bị quay lại sau lúc sao lưu.
```

**Không đụng tới dòng của từng Máy** (Đ45). Trước vòng 4 khối này còn xoá các lần xin nạp dở, để Máy được xin lại từ đầu. Nhưng chín Máy đã chết lúc nạp cũng chính là chín lần xin nạp dở: xoá đi thì trang ghi 0 lỗi, 0 Máy mất, người trực bấm Cho đi tiếp và bản xấu ra mọi Máy. Để nguyên thì Máy vẫn xin lại được: sau khôi phục phải bấm Cho đi tiếp hoặc Chạy tiếp, và dấu mới làm bộ đếm ở mục 26.1 về 0.

**Quên chạy lệnh thì server tự nhận ra trong phần lớn trường hợp** (Đ46). Nạp bản sao là xoá bảng rồi tạo lại, nên PostgreSQL cấp cho bảng một số mới, còn cột `database_ref` chép từ bản sao vẫn mang số cũ. Lúc khởi động, Agent Management so hai số đó:

```sql
-- Lúc khởi động, trước khi mở cổng gRPC, trước bên đọc Kafka và lượt quét, trong một giao dịch. true: vẫn là database lần trước.
-- false: bảng này vừa được dựng lại từ một bản sao mà chưa ai chạy command restored, nên chạy tiếp khối của lệnh đó rồi mới commit.
-- FOR UPDATE: hai tiến trình khởi động cùng lúc thì tiến trình sau thấy số đã ghi, và không giữ bản lại lần nữa.
SELECT database_ref = (SELECT system_identifier FROM pg_control_system()) || '/' || tableoid FROM content_rollout FOR UPDATE
```

`false` thì nó chạy đúng khối ở trên, ghi `content_alert` như lệnh, rồi ghi log mức lỗi và tăng số đo. Không có luật mới nào: trang, các nút và cảnh báo giống hệt lúc có chạy lệnh. Vẫn **phải** chạy `command restored` sau đó, vì phần tự nhận ra chỉ lo bộ nhận diện, chưa lo các lệnh đang chờ và việc nâng cấp Agent.

| Việc làm với PostgreSQL | Server có tự nhận ra không |
| --- | --- |
| Nạp lại bản sao như `scripts/lab-restore.sh`, vào cùng cụm hay cụm khác | Có |
| Nâng PostgreSQL lên bản chính mới, bằng cách đổ ra rồi nạp lại. `pg_upgrade` cũng dựng một cụm mới nên phải như vậy, chưa thử | Có, dù không mất gì. Chấp nhận: bản đang phát hành tạm dừng tới khi có người bấm Chạy tiếp |
| Khởi động lại, dọn bảng (`VACUUM FULL`), chuyển sang máy dự phòng | Không, và đúng là không cần |
| Khôi phục theo thời điểm từ bản sao cả cụm; chép ổ đĩa hay ảnh máy ảo cũ | **Không.** Mọi số đều như cũ. Khi đó `command restored` là bước bắt buộc, và quên nó thì có cột cuối của bảng dưới |

| Tình huống | Có chạy lệnh, hoặc server tự nhận ra | Quên chạy lệnh, và server không tự nhận ra |
| --- | --- | --- |
| Bản sao cũ hơn: sau đó đã phát hành bản 3 | Bản 2 tạm dừng. Máy ở bản 3 giữ nguyên, trang ghi "Cao hơn bản đang phát hành". Administrator phát hành lại bản 3 | Như bên trái, nhưng Máy còn ở bản 1 tiếp tục lên bản 2 |
| Sau bản sao đã quay lại từ bản 3 về bản 2 | Bản 3 tạm dừng, người xem rồi bấm Quay lại lần nữa | Bản 3 lại được giao. Máy **đã rời** bản 3 thì không nạp lại. Máy chưa từng có bản 3 thì nạp: đó là quyết định mới nhất mà cả server và Máy đó biết |
| Sau bản sao đã bỏ bản 3 đang thử | Bị giữ lại, lý do `restored` | Máy thử nào đã **nhận** quyết định bỏ thì báo `seen_mark` lớn hơn mọi dấu server đã cấp, dù nó chưa kịp làm theo; lượt quét thấy và giữ lại. Chưa Máy thử nào biết quyết định đó thì bản 3 **có thể tự ra mọi Máy** |
| Sau bản sao đã rút bản 4; một Máy đã nhận lệnh, chưa rời được vì không còn bản trước trên đĩa | Bản 2 tạm dừng. Bấm Chạy tiếp thì nó mang dấu mới hơn lệnh rút, và Máy lên được bản 2 | Server giao bản 2 với dấu cũ hơn lệnh rút mà Máy nhớ, nên Máy không nhận: nó **ở lại bản 4** tới khi có người chạy lệnh, hoặc bấm một nút có cấp dấu |
| Sau bản sao có Máy nạp bản đang thử | Bị giữ lại; bấm Cho đi tiếp thì thử lại đủ giờ | Máy đó báo lại trong một phút |
| Bản sao lấy lúc chín Máy thử đã chết lặng | Bị giữ lại, và chín Máy đó **vẫn là chưa ổn**: Cho đi tiếp cũng không làm bản ra được | Chín Máy vẫn là chưa ổn |
| Một Máy thử bị gỡ sau bản sao | Database coi như nó còn, nên nó là một Máy im lặng, và không nằm trong số "đã gỡ" để cho qua được. Gỡ lại ở trang Máy rồi Cho đi tiếp, hoặc Phát hành ngay | Như bên trái |
| Máy tiến xa hơn rồi bản sao mới hơn được nạp lại | Dấu trong bản sao mới hơn lớn hơn dấu Máy đang theo thì Máy theo; không thì giữ nguyên | Như bên trái |

**Giờ thử tính lại từ đầu** (Đ38). Bản sao lấy lúc 09:00, sau khi thử được 1 giờ; khôi phục lúc 20:00. Mốc `clock_from` trong bản sao nói bản này đã thử từ 08:00, tức là đã 12 giờ, trong khi không ai biết sau 09:00 chuyện gì đã xảy ra. Lệnh **xoá** `clock_from`, nên Cho đi tiếp là thử đủ giờ lại, tính từ lúc có Máy báo đang chạy bản này. Áp dụng cả cho bản đã bị giữ sẵn trong bản sao, vì lý do cũ của nó cũng có thể đã được xem rồi bị bỏ. Quên chạy lệnh mà lượt quét tự thấy (`restored` ở mục 26.4) thì câu giữ lại cũng xoá mốc như vậy.

**Nhắc sau khi khôi phục.** Bản đang phát hành bị tạm dừng tới khi có người bấm Chạy tiếp, và không có hạn nào tự mở nó. Trang Gói cập nhật vì vậy ghi rõ "Đang tạm dừng vì database vừa được khôi phục. Xem rồi bấm Chạy tiếp" (mục 33), và Máy cài mới trong lúc đó nhận bản trước.

Chỉ dấu của **Máy thử** mới giữ được bản đang thử. Máy ngoài nhóm thử báo dấu lớn thì chỉ có log và số đo: nếu không, một Máy bị chiếm quyền ở đâu đó chặn được mọi lần phát hành.

Khối này giữ nguyên mọi lỗi, số tệp cách ly và lần xin nạp dở có trong bản sao. Nó cũng không xoá lệnh rút nào: Máy đã rời thì không có gì phải làm nữa, còn Máy chưa rời thì vẫn phải rời bản xấu.

Người dùng đã chọn cùng nguyên tắc cho **nâng cấp Agent** (Q37, 30/12/2026): khôi phục xong thì khoá, chờ Administrator xác nhận. Hai việc xác nhận đặt cạnh nhau ở trang Gói cập nhật.

### 27.4 Đồng hồ

Mỗi tiến trình so hai đồng hồ: giờ PostgreSQL trôi bao nhiêu và đồng hồ đơn điệu của chính nó trôi bao nhiêu giữa hai lượt quét. Mốc đầu tiên lấy **lúc tiến trình khởi động**, không phải ở lượt quét đầu, nếu không lần nhảy ở giữa bị bỏ sót.

| Thấy gì | Làm gì |
| --- | --- |
| Hai bên lệch quá 2 phút, hoặc một mốc của bản đang thử nằm quá 5 phút ở tương lai | Đồng hồ đã nhảy: chạy các câu dưới, tăng số đo |
| Quá 2 phút từ lượt quét trước, không lệch | Dịch vụ vừa dừng: `resumed_at` là lúc này |

```sql
-- Lượt quét chạy các câu này khi thấy đồng hồ PostgreSQL nhảy (mục 27.4). $1: giờ PostgreSQL lúc này.
UPDATE content_rollout SET resumed_at = $1;
UPDATE content_release SET waiting_since = $1, clock_from = NULL -- Không biết đã thử thật bao lâu, nên thử lại từ đầu, tính từ lúc có Máy báo đang chạy bản này.
WHERE stage = 'trial';
UPDATE content_release SET -- Mốc ở tương lai thì kéo về lúc này. Không dùng LEAST: nó đổi NULL thành $1.
  held_at = CASE WHEN held_at > $1 THEN $1 ELSE held_at END,
  paused_at = CASE WHEN paused_at > $1 THEN $1 ELSE paused_at END,
  released_at = CASE WHEN released_at > $1 THEN $1 ELSE released_at END,
  effective_from = CASE WHEN effective_from > $1 THEN $1 ELSE effective_from END -- Để yên thì Máy còn dùng bản cũ được tính quá hạn muộn một ngày.
WHERE stage <> 'ended';
UPDATE content_load SET asked_at = $1, loaded_at = CASE WHEN loaded_at IS NOT NULL THEN $1::timestamptz END,
  written_off_at = CASE WHEN written_off_at > $1 THEN $1 ELSE written_off_at END,
  first_asked_at = LEAST(first_asked_at, $1::timestamptz) -- Mốc đếm tệp cách ly chỉ được kéo về, không đẩy tới: đẩy tới là bỏ sót tệp.
WHERE release_id = (SELECT release_id FROM content_release WHERE stage = 'trial');
```

`clock_from` bị xoá chứ không dời: đồng hồ thử chạy lại từ tin đầu tiên của một Máy **sau** lúc nhảy, để một Máy đã chết trước đó không làm nó chạy.

Mọi mốc nằm ở tương lai đều được kéo về, gồm cả lúc bị giữ và lúc tạm dừng. Thiếu một mốc thì công thức ở mục 26.5 cho ra một quãng đứng **âm**, và Cho đi tiếp rút ngắn giờ thử thay vì dời nó. `GREATEST(…, 0)` ở câu đó là lớp chặn thứ hai, cho lúc chưa lượt quét nào kịp chạy.

`resumed_at` tính lại hai mốc giữ lại: `not_loaded` đợi thêm một giờ, `silent` đợi lại đủ 24 giờ, để dịch vụ dừng lâu không làm một bản bị giữ oan ngay khi chạy lại. Đồng hồ nhanh một ngày rồi được chỉnh lại thì thử lại từ đầu hai lần, tức là ra mọi Máy muộn hơn chứ không bao giờ sớm hơn.

**Không phát hiện được:** đồng hồ PostgreSQL nhảy tới đúng lúc không tiến trình Agent Management nào chạy. Khi đó thời gian thử có thể ngắn hơn đã đặt. Vẫn phải có một Máy thử báo đều 10 phút, và số Máy chưa ổn dưới 2 hoặc không quá 20%. Đồng hồ nhảy tới rồi về ngay giữa hai lượt quét thì lượt quét cũng không thấy, nhưng mốc nó để lại thì có: bước 1 của mục 26.4 kéo giờ của mọi `Status` và mọi lần xin nạp nằm ở tương lai về.

## 28. Bộ nhận diện của từng Máy, và phần cho dashboard

```sql
-- Nối tiếp sau phép nối của mục 23.2. $1: giờ PostgreSQL. Định nghĩa duy nhất của "bộ nhận diện của Máy này ra sao".
-- Bí danh có chữ c đứng đầu: câu của trang Máy đã dùng s cho phiên.
LEFT JOIN agent_status_report cs ON cs.agent_id = a.agent_id -- Bản Máy đang chạy, theo Status gần nhất.
LEFT JOIN agent_policy cp ON cp.agent_id = a.agent_id AND cp.section = 'content' -- Agent có hỗ trợ mục này không.
-- Bản để so: bản đang phát hành; nó đang tạm dừng thì so với bản trước, vì server không cho Máy lên nó. Không có bản trước thì vẫn so với nó.
LEFT JOIN content_release ref ON ref.release_id = CASE WHEN re.paused_at IS NOT NULL AND pr.release_id IS NOT NULL THEN pr.release_id ELSE re.release_id END
LEFT JOIN content_load cl ON cl.release_id = ref.release_id AND cl.agent_id = a.agent_id AND cl.state = 'failed' -- Kể cả lỗi mang dấu trước: Máy đã chết vì bản này thì không thử lại chỉ vì có dấu mới.
LEFT JOIN ( -- Các cặp (bản, dấu) đang chạy còn một lệnh rút chưa làm theo. Tính một lần cho cả câu, không lại cho từng Máy.
  WITH releases AS MATERIALIZED ( -- Gộp theo mức rút: chỉ dấu mới nhất của mỗi mức quyết định kết quả.
    SELECT string_to_array(withdraw_above, '.')::int[] AS above, max(withdraw_mark) AS mark
    FROM content_release WHERE withdraw_mark IS NOT NULL GROUP BY 1
  ), running AS MATERIALIZED (
    SELECT DISTINCT content_version, COALESCE(content_mark, 0) AS mark, string_to_array(content_version, '.')::int[] AS version
    FROM agent_status_report WHERE content_version <> '' -- Máy chưa có bộ nhận diện thì không có gì để rút.
  )
  SELECT v.content_version, v.mark, true AS withdrawn FROM running v
  WHERE EXISTS (SELECT 1 FROM releases r WHERE r.mark > v.mark AND (r.above IS NULL OR v.version > r.above))
) lag ON lag.content_version = cs.content_version AND lag.mark = COALESCE(cs.content_mark, 0)
CROSS JOIN LATERAL (SELECT CASE
  WHEN ref.release_id IS NULL THEN 'none' -- Chưa phát hành bản nào: không áp dụng.
  WHEN cs.content_version IS NULL THEN CASE WHEN cp.supported IS FALSE THEN 'unsupported' ELSE 'unknown' END
  WHEN cs.content_version = ref.version THEN 'current'
  WHEN lag.withdrawn THEN 'withdrawn' -- Có lệnh rút mà Máy chưa làm theo. Xét trước 'failed': Máy ở bản xấu là chuyện gấp hơn chuyện nó từng nạp hỏng bản khác.
  -- Nạp bản này bị lỗi, vẫn dùng bản THẤP HƠN. Phải so phiên bản: Máy từng hỏng bản này rồi chạy tốt một bản cao hơn thì không còn gì để chê,
  -- và lỗi cũ đó lại được đọc mỗi khi bản để so lùi về bản trước lúc tạm dừng. Bản rỗng thành mảng rỗng, thấp hơn mọi phiên bản.
  WHEN cl.agent_id IS NOT NULL AND string_to_array(cs.content_version, '.')::int[] < string_to_array(ref.version, '.')::int[] THEN 'failed'
  WHEN cs.content_version = '' OR string_to_array(cs.content_version, '.')::int[] < string_to_array(ref.version, '.')::int[] THEN 'behind'
  ELSE 'ahead' END AS state -- Cao hơn mà không ai bảo rời: đang thử, hoặc vừa rời nhóm thử.
  OFFSET 0 -- Rào: không có nó, PostgreSQL chép cả biểu thức vào mọi chỗ đọc content.state và tính lại từng chỗ.
) AS content; -- Quá hạn hay chưa thì xét ở LLD 9.14 mục 3.5, không ở đây.
```

| `content.state` | Chữ trên trang | Tiêu chí "bộ nhận diện" của Máy không đạt |
| --- | --- | --- |
| `none` | Chưa phát hành bộ nhận diện nào. Chỉ có nghĩa đó: bản đang phát hành bị tạm dừng thì không phải `none` | Đạt (tiêu chí không áp dụng) |
| `current` | Đang dùng bản đang phát hành | Đạt |
| `ahead` | Cao hơn bản đang phát hành | Đạt |
| `behind` | Bản cũ | Vi phạm khi quá hạn theo [LLD 9.14 mục 3.5](09-14-dashboard-va-so-lieu-theo-ngay.md#35-máy-nợ-gì-từ-lúc-nào), còn lại là đạt |
| `withdrawn` | Đang dùng bản đã bị rút | Như trên |
| `failed` | Không nạp được bản mới | Như trên |
| `unsupported` | Agent chưa hỗ trợ | Chưa biết |
| `unknown` | Chưa biết | Chưa biết |

- Bản để so là bản đang phát hành. Nó đang tạm dừng thì so với bản trước, vì server không cho Máy lên nó: không ai bị chê vì một việc họ không làm được. Không có bản trước thì vẫn so với bản đang tạm dừng để trang nói đúng Máy nào đã có nó, và không Máy nào bị tính là quá hạn.
- Hạn 3 ngày đếm từ lúc Máy bắt đầu đi sau tới lần cuối server thấy Máy (Q45). Có bản mới hơn trong lúc đó thì không đếm lại. Bản đang phát hành bị tạm dừng, hay gói rời kho, thì hạn đứng lại rồi đếm tiếp (Q47). `effective_from` không tham gia.
- **Đã bị rút** theo đúng phép so ở mục 23.3, với bản và dấu Máy báo lần cuối: còn một lệnh rút mà nó chưa làm theo. Máy sẽ tự rời khi nối được; trang ghi vậy thay vì "Cao hơn bản đang phát hành", nghe như không có việc gì. Xét **trước** `failed`: Máy đang chạy bản xấu là chuyện gấp hơn chuyện nó từng nạp hỏng bản khác.
- `failed` tính cả lỗi mang dấu trước lần bấm gần nhất: Máy đã chết vì bản này không thử lại khi có dấu mới (Đ34), nên trang phải nói nó lỗi, không nói nó đang dùng bản cũ chờ nâng. Chỉ khi Máy đang chạy bản **thấp hơn** bản để so: nó đã lên một bản cao hơn thì lỗi cũ không còn nghĩa gì, kể cả khi bản để so lùi về đúng bản từng hỏng vì bản đang phát hành bị tạm dừng.
- Máy đang thử mà bản thử tốt là `ahead`. Trang ghi thêm "Đang thử `2026.112.1`" từ `in_trial`.

Ticket 26 dùng đúng câu này cho tiêu chí thứ tư, với hạn do Administrator chỉnh. `MachineContent.overdue` khi đó lấy từ tiêu chí, để cột trên trang và tiêu chí không nói khác nhau. Ticket 25 đếm bằng `GROUP BY` trên nó và dẫn tới `GET /machines?content_state=…`. Không chỗ nào viết lại phép so.

## 29. Trả lời Update Service

Đây là câu trả lời cho mục 7.2 và 8.1.

| Phiên bản | `RetirePackage` | `SyncPackages` |
| --- | --- | --- |
| Đang phát hành, Bản trước, Đang thử, Bị giữ lại | `PACKAGE_IN_USE` | `RELEASED`, `PREVIOUS`, `TRIAL` (hai trạng thái sau cùng là `TRIAL`) |
| Chưa phát hành lần nào | OK | Không dùng, `superseded = false` |
| Từng phát hành, mọi dòng đã kết thúc | OK | Không dùng, `superseded = true` |
| Như trên, nhưng lần gần nhất kết thúc vì `stopped` | OK | Không dùng, `superseded = false`: người quay lại bản trước chưa hề chê bản này, nên nó ở lại kho. Khi có bản cao hơn nó ra mọi Máy thì `superseded = true`, nếu không kho giữ nó mãi |

```sql
-- $1: mọi phiên bản bộ nhận diện trong danh sách vừa nhận. Thêm cả phiên bản đang dùng mà kho không còn.
SELECT v.version, last.stage IS NOT NULL AND last.stage <> 'ended' AS in_use, last.stage, -- trial, released, previous: ba giá trị của CatalogPackageUse.
       COALESCE(last.stage = 'ended' AND (last.ended_reason <> 'stopped' -- Chưa phát hành lần nào, hay mới bị dừng giữa chừng: còn dùng được,
         OR string_to_array(v.version, '.')::int[] < (SELECT string_to_array(r.version, '.')::int[] FROM content_release r WHERE r.stage = 'released')), false) AS superseded -- trừ khi đã thấp hơn bản đang phát hành.
FROM (SELECT unnest($1::text[]) AS version UNION SELECT version FROM content_release WHERE stage <> 'ended') v
LEFT JOIN LATERAL ( -- Lần phát hành gần nhất. Một phiên bản có tối đa một dòng chưa kết thúc, và dòng đó luôn là dòng gần nhất.
  SELECT r.stage, r.ended_reason FROM content_release r WHERE r.version = v.version ORDER BY r.stage = 'ended', r.mark DESC LIMIT 1
) last ON true
ORDER BY v.version
```

`RetirePackage` xét một phiên bản có dòng nào chưa kết thúc không, bằng câu riêng sau khi đã khoá dòng danh mục như mục 8.2. Phát hành, Phát hành ngay và Quay lại khoá dòng đó `FOR SHARE`, nên phát hành đua với xoá thì đúng một bên thắng. Chạy tiếp và Cho đi tiếp không cần khoá: bản đó đang có dòng chưa kết thúc nên vốn không xoá được.

Bản bị đánh dấu lỗi vì vậy tự rời kho sau một giờ. Muốn phát hành lại thì nhập lại tệp; dấu lỗi vẫn còn và trang vẫn hỏi lại.

Gói đang phát hành mà bị khoá vì gỡ khoá công khai, hay mất tệp: dòng danh mục mất, `version` thành rỗng, Máy đứng yên với bản đang chạy. Dòng danh mục trở lại đúng mã nội dung thì tự chạy tiếp.

## 30. Cảnh báo

| Loại | Khi nào | Mức, điểm | Gộp theo |
| --- | --- | --- | --- |
| `content.trial_held` | Bản đang thử bị giữ lại, mỗi lần giữ một cảnh báo | Trung bình, 50 | Phiên bản kèm giờ bị giữ |
| `content.import_overdue` | Quá 7 ngày chưa nhập bản nào cao hơn bản cao nhất **còn dùng được** | Trung bình, 50 | Phiên bản kèm giờ nhắc |

Cả hai do Agent Management gửi từ `content_alert`, dùng outbox như `agent_version_halt`: dòng ghi cùng giao dịch với quyết định, `occurrence_id` là khoá của dòng, gửi lại không sinh cảnh báo mới. Không gắn Máy nào nên nằm trong `GlobalRuleIDs()`: tài khoản chỉ có phạm vi một nhóm vẫn thấy. `SystemAlert` thêm trường `Content` là phiên bản; trường gộp là `edr.content_release`. Vì có giờ trong trường gộp nên hai lần giữ cùng một bản trong một ngày là hai cảnh báo.

`command restored` giữ bản lại thì cũng ghi `content_alert`, gửi khi dịch vụ mở lại. Agent Management tự nhận ra lúc khởi động (mục 27.3) thì cũng vậy.

```sql
-- Hai câu của lượt quét, đã khoá content_rollout. $1: giờ PostgreSQL.
-- Phiên bản cao nhất còn dùng được: trong danh mục, hoặc từng phát hành mà gói đã rời kho. Bản bị đánh dấu lỗi thì không tính.
UPDATE content_rollout SET newest_version = c.version,
  newest_imported_at = LEAST($1, CASE WHEN c.version = newest_version THEN newest_imported_at -- Mốc ở tương lai thì kéo về, nếu không lời nhắc tới muộn.
    ELSE GREATEST(newest_imported_at, c.at) END) -- Gỡ một gói nhập nhầm thì phiên bản thấp xuống, nhưng lần nhập gần nhất không lùi.
FROM (SELECT x.version, x.at
      FROM (SELECT version, imported_at AS at FROM package_catalog WHERE kind = 'content'
            UNION ALL SELECT version, max(started_at) FROM content_release GROUP BY version) x
      WHERE NOT EXISTS (SELECT 1 FROM content_release b WHERE b.version = x.version AND b.bad_at IS NOT NULL
                        AND b.mark = (SELECT max(mark) FROM content_release WHERE version = x.version)) -- Lần phát hành gần nhất bị đánh dấu lỗi.
      ORDER BY string_to_array(x.version, '.')::int[] DESC, x.at LIMIT 1) c;
-- Quá 7 ngày chưa có bản cao hơn: một cảnh báo, rồi tối đa mỗi 7 ngày một lần. Chưa nhập lần nào thì không nhắc.
WITH due AS (
  UPDATE content_rollout SET reminded_at = $1
  WHERE $1 > newest_imported_at + interval '7 days'
    AND (reminded_at IS NULL OR reminded_at <= $1::timestamptz - interval '7 days' OR reminded_at > $1::timestamptz + interval '5 minutes') -- Vế cuối: đồng hồ vừa được chỉnh lùi.
  RETURNING newest_version
) INSERT INTO content_alert (kind, version, occurred_at) SELECT 'stale', newest_version, $1 FROM due;
```

"Bản mới" là phiên bản **cao hơn**. Nhập lại bản cũ thì không tính, và gói tự rời kho không làm mất mốc. Bản cao nhất tính lại ở mỗi lượt quét, không chỉ tăng: nhập nhầm bản `9999.1.1` rồi xoá đi, hay phát hành rồi đánh dấu lỗi nó, thì nó không còn được tính. Nếu cứ giữ nó làm mốc thì mọi bản thật nhập sau đó đều bị coi là không mới, và lời nhắc kêu mỗi 7 ngày mãi mãi. Lab hay tổ chức chưa dùng bộ nhận diện thì không bị nhắc.

## 31. Quyền và kiểm toán

| Việc | Quyền | Ai |
| --- | --- | --- |
| Xem tình hình, lịch sử phát hành | `packages.read` | Cả ba vai trò |
| Xem Máy của một lần phát hành | `packages.read` | Cả ba. Tên Máy chỉ trong phạm vi; ngoài phạm vi chỉ có số |
| Mọi nút ở mục 27 | `packages.write` | Administrator, phạm vi toàn bộ |
| Bộ nhận diện của một Máy | `machines.read` | Cả ba, trong phạm vi |

Tên nhóm thử chỉ hiện cho người có nhóm đó trong phạm vi; người khác thấy "một nhóm ngoài phạm vi của bạn". Không thêm thao tác quyền nào.

| Kiểm toán | Ghi gì |
| --- | --- |
| `content.release`, `content.release_now` | Phiên bản, mã nội dung, nhóm thử, số giờ, lý do, `confirm_bad`, bản bị thay |
| `content.pause`, `content.resume`, `content.continue`, `content.drop` | Lần phát hành, phiên bản, lời để lại nếu có; với `continue` thêm số lỗi, số tệp và số Máy đã gỡ hay rời nhóm đã được cho qua |
| `content.return` | Rời bản nào, về bản nào, lý do |
| `content.trial_settings` | Nhóm và số giờ trước, sau |
| `content.hold`, `content.auto_release` | Do hệ thống; lý do giữ, số Máy đã nạp, lỗi, chưa ổn. Agent Management tự nhận ra database vừa khôi phục thì là `content.hold` với lý do `restored` |

Bị từ chối vì thiếu phạm vi hay vì trạng thái đã đổi thì cũng có bản ghi kèm mã. Việc từng Máy nạp bản nào không vào kiểm toán.

## 32. Dữ liệu

Một tệp goose, số kế tiếp lúc viết mã, sau migration của 06.21.

```sql
-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

-- Trạng thái chung của việc phát hành bộ nhận diện: đúng một dòng. Mọi nút bấm và lượt quét khoá dòng này trước.
CREATE TABLE content_rollout (
  only_row           boolean PRIMARY KEY DEFAULT true CHECK (only_row), -- Khoá chính chỉ có một giá trị, nên bảng chỉ có một dòng.
  revision           bigint NOT NULL DEFAULT 0, -- Tăng khi trạng thái đổi (mục 23.1). Trang gửi lại số này để không bấm trên dữ liệu cũ.
  last_mark          bigint NOT NULL DEFAULT 0, -- Dấu quyết định lớn nhất đã cấp (mục 23.1).
  withdrawals_content bytea NOT NULL DEFAULT '', -- Mảnh ContentTargetV1.withdrawals, nối vào nội dung của mọi Máy (mục 23.2).
  trial_group_id     uuid REFERENCES agent_group(group_id), -- Nhóm thử cho lần phát hành kế tiếp; NULL là chưa chọn.
  trial_hours        integer NOT NULL DEFAULT 4 CHECK (trial_hours BETWEEN 1 AND 72), -- Thời gian thử cho lần kế tiếp (Q21).
  newest_version     text, -- Phiên bản cao nhất còn dùng được (mục 30); NULL là chưa nhập lần nào.
  newest_imported_at timestamptz, -- Lần nhập gần nhất làm phiên bản đó cao lên; mốc của lời nhắc 7 ngày.
  reminded_at        timestamptz, -- Lần nhắc gần nhất; NULL là chưa nhắc.
  last_sweep_at      timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lượt quét gần nhất, để biết dịch vụ vừa dừng lâu.
  resumed_at         timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lúc quét lại sau một quãng dừng hay đồng hồ nhảy.
  database_ref       text NOT NULL, -- Mã của cụm PostgreSQL và OID của chính bảng này. Nạp bản sao là dựng lại bảng, nên hai số đó khác đi (mục 27.3).
  CHECK ((newest_version IS NULL) = (newest_imported_at IS NULL))
);
INSERT INTO content_rollout (database_ref) SELECT system_identifier || '/' || 'content_rollout'::regclass::oid FROM pg_control_system();

-- Mỗi lần phát hành một phiên bản là một dòng. Phiên bản không có dòng nào chưa kết thúc là "trong kho".
CREATE TABLE content_release (
  release_id      uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Lần phát hành.
  version         text NOT NULL CHECK (version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Ba số, như package_catalog.
  manifest_sha256 bytea NOT NULL CHECK (octet_length(manifest_sha256) = 32), -- Nội dung lúc bấm. Danh mục đổi nội dung thì không gửi nữa.
  origin          text NOT NULL CHECK (origin IN ('release', 'release_now', 'return')), -- Nút đã sinh ra dòng này. Phát hành ngay ở bản đang thử thì ghi lại cột này, reason và ba cột started_ theo lần bấm đó.
  stage           text NOT NULL CHECK (stage IN ('trial', 'released', 'previous', 'ended')), -- Trạng thái (mục 22).
  first_mark      bigint NOT NULL CHECK (first_mark > 0), -- Dấu lúc bấm phát hành, không đổi nữa. Lỗi mang dấu từ đây tới mark đều là lỗi của lần này.
  mark            bigint NOT NULL CHECK (mark >= first_mark), -- Dấu của quyết định đang có hiệu lực với bản này, luôn bằng dấu trong content. Cho đi tiếp, Chạy tiếp và Phát hành ngay cấp dấu mới.
  -- Lệnh rút do lần bấm Bỏ hay Quay lại ở dòng này sinh ra (mục 23.3): mọi bản cao hơn withdraw_above mà Máy dùng theo dấu cũ hơn
  -- withdraw_mark thì phải rời. withdraw_above NULL là mọi bản.
  withdraw_mark   bigint CHECK (withdraw_mark > 0),
  withdraw_above  text,
  content         bytea NOT NULL, -- Mảnh ContentTargetV1: version, manifest_sha256, mark, jitter_seconds.
  trial_group_id  uuid REFERENCES agent_group(group_id), -- Nhóm thử lúc bấm; NULL là không thử.
  trial_hours     integer CHECK (trial_hours BETWEEN 1 AND 72), -- Thời gian thử lúc bấm.
  started_at      timestamptz NOT NULL, -- Lúc bấm.
  started_by      uuid NOT NULL, -- Administrator đã bấm.
  started_by_name text NOT NULL, -- Tên đăng nhập lúc đó.
  reason          text CHECK (char_length(reason) BETWEEN 10 AND 500), -- Lý do của Phát hành ngay hoặc Quay lại, tức là lý do sinh ra dòng này.
  waiting_since   timestamptz, -- Lần bấm gần nhất cho bản này được thử; mốc của "24 giờ chưa Máy nào nạp". Chỉ khi có nhóm thử.
  clock_from      timestamptz, -- Lúc Máy đầu tiên báo đã nạp, dời tới sau mỗi quãng bị giữ hay tạm dừng; NULL là đồng hồ thử chưa chạy.
  held_at         timestamptz, -- Lúc bị giữ lại; NULL là không bị giữ.
  held_reason     text CHECK (held_reason IN ('not_loaded', 'load_failed', 'quarantine', 'silent', 'package_missing', 'restored')),
  paused_at       timestamptz, -- Lúc tạm dừng; NULL là đang chạy.
  paused_reason   text CHECK (paused_reason IN ('manual', 'restored')), -- Người bấm, hoặc database vừa khôi phục.
  released_at     timestamptz, -- Lúc ra mọi Máy; NULL là chưa.
  effective_from  timestamptz, -- Lúc ra mọi Máy hoặc lần chạy tiếp gần nhất. Từ ticket 26 không còn quyết định hạn của Máy (LLD 9.14 mục 3.5).
  bad_at          timestamptz, -- Lúc bị đánh dấu lỗi; NULL là không.
  ended_at        timestamptz, -- Lúc kết thúc.
  ended_reason    text CHECK (ended_reason IN ('replaced', 'superseded', 'dropped', 'returned', 'stopped')),
  ended_note      text CHECK (char_length(ended_note) <= 500), -- Lời người bấm Bỏ hay Quay lại để lại; NULL là không ghi. Cột riêng, vì reason đang giữ lý do của Phát hành ngay.
  CHECK ((held_at IS NULL) = (held_reason IS NULL)),
  CHECK ((paused_at IS NULL) = (paused_reason IS NULL)),
  CHECK (held_at IS NULL OR stage = 'trial'), -- Chỉ bản đang thử mới bị giữ.
  CHECK (stage <> 'trial' OR (trial_group_id IS NOT NULL AND trial_hours IS NOT NULL AND waiting_since IS NOT NULL)),
  CHECK (stage NOT IN ('released', 'previous') OR released_at IS NOT NULL),
  CHECK ((released_at IS NULL) = (effective_from IS NULL)),
  CHECK ((stage = 'ended') = (ended_at IS NOT NULL) AND (stage = 'ended') = (ended_reason IS NOT NULL)),
  CHECK (bad_at IS NULL OR stage = 'ended'), -- Bản còn mở thì chưa bị đánh dấu lỗi.
  CHECK ((bad_at IS NULL) = (withdraw_mark IS NULL)), -- Đánh dấu lỗi một bản là phải rút nó, và không có đường rút nào khác.
  CHECK (withdraw_above IS NULL OR withdraw_mark IS NOT NULL)
);
CREATE UNIQUE INDEX content_release_open ON content_release (stage) WHERE stage <> 'ended'; -- Mỗi trạng thái đang mở có tối đa một bản.
CREATE UNIQUE INDEX content_release_open_version ON content_release (version) WHERE stage <> 'ended'; -- Một phiên bản không ở hai trạng thái.
CREATE INDEX content_release_version ON content_release (version, mark DESC); -- Lần gần nhất của một phiên bản.
CREATE INDEX content_release_withdraw ON content_release (withdraw_mark) WHERE withdraw_mark IS NOT NULL; -- Trạng thái của 10.000 Máy hỏi từng Máy một: có lệnh rút nào mới hơn dấu của nó không.

-- Một bản cài với một lần phát hành. Có dòng khi server đã cho phép nạp, hoặc Máy trong nhóm thử báo đang chạy bản này.
CREATE TABLE content_load (
  release_id     uuid NOT NULL REFERENCES content_release(release_id) ON DELETE CASCADE, -- Lần phát hành.
  agent_id       uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài.
  state          text NOT NULL CHECK (state IN ('loading', 'loaded', 'failed')),
  mark           bigint NOT NULL, -- Dấu quyết định của lần cho phép gần nhất. Dấu mới thì attempts đếm lại.
  run_id         bytea CHECK (octet_length(run_id) = 16), -- Quãng chạy của Agent đã xin phép (mục 24.1); NULL khi Máy có sẵn bản này.
  attempts       smallint NOT NULL DEFAULT 0, -- Số quãng chạy khác nhau đã xin phép với cùng dấu mà không có kết quả nào.
  first_asked_at timestamptz NOT NULL, -- Lần cho phép đầu tiên; mốc bắt đầu đếm tệp cách ly.
  asked_at       timestamptz NOT NULL, -- Lần cho phép gần nhất.
  loaded_at      timestamptz, -- Lần đầu Máy báo đang chạy bản này.
  failed_at      timestamptz, -- Lúc có lỗi đang ghi ở failure. Lỗi mới (mục 26.2) thì là giờ mới.
  failure        text CHECK (failure IN ('package_invalid', 'storage', 'engine', 'crash', 'no_answer', 'other')),
  detail         text CHECK (char_length(detail) <= 1000), -- Lời của Agent, đã làm sạch.
  acknowledged   boolean NOT NULL DEFAULT false, -- Người đã cho đi tiếp sau lỗi này, nên nó không giữ bản lại lần nữa. Lỗi mới thì về false.
  ran_since_failure boolean NOT NULL DEFAULT false, -- Máy đã báo chạy được bản này sau lần lỗi đang ghi, nên hỏng lần nữa là lỗi mới.
  written_off_at timestamptz, -- Lần bấm Cho đi tiếp gần nhất mà người bấm đã thấy Máy này đã gỡ, cài lại hay rời nhóm lúc chưa ổn (mục 26.4).
  quarantined    integer NOT NULL DEFAULT 0 CHECK (quarantined >= 0), -- Cộng dồn số tệp Agent báo đã cách ly khi chạy bản này, trong lần phát hành này; dừng ở 100.000.
  quarantined_ok integer NOT NULL DEFAULT 0 CHECK (quarantined_ok >= 0), -- Phần đã có người cho đi tiếp.
  PRIMARY KEY (release_id, agent_id),
  CHECK (state <> 'loaded' OR loaded_at IS NOT NULL),
  CHECK (state <> 'failed' OR (failed_at IS NOT NULL AND failure IS NOT NULL))
);
CREATE INDEX content_load_agent ON content_load (agent_id); -- Tìm theo Máy: trang Máy, và lần nạp gần nhất của nó.

-- Tệp bị cách ly trên Máy thử trong thời gian thử. Mỗi tệp của mỗi Máy tính một lần.
CREATE TABLE content_trial_file (
  release_id   uuid NOT NULL REFERENCES content_release(release_id) ON DELETE CASCADE, -- Bản đang thử lúc nhận tin.
  agent_id     uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài đã cách ly.
  item_id      text NOT NULL, -- Mã mục cách ly, như agent_quarantine_item.
  received_at  timestamptz NOT NULL, -- Giờ nhận của lô.
  acknowledged boolean NOT NULL DEFAULT false, -- Người đã cho đi tiếp sau khi thấy tệp này.
  PRIMARY KEY (release_id, agent_id, item_id)
);

-- Cảnh báo chờ gửi. Ghi cùng giao dịch với việc sinh ra nó.
CREATE TABLE content_alert (
  occurrence_id uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Alert Management loại trùng theo mã này.
  kind          text NOT NULL CHECK (kind IN ('held', 'stale')), -- Bản bị giữ lại, hoặc quá 7 ngày chưa nhập bản mới.
  version       text NOT NULL, -- Bản bị giữ, hoặc bản mới nhất trong kho.
  occurred_at   timestamptz NOT NULL, -- Lúc giữ lại hoặc lúc nhắc.
  published_at  timestamptz -- Broker đã nhận; NULL là còn phải gửi.
);
CREATE INDEX content_alert_unsent ON content_alert (occurred_at) WHERE published_at IS NULL;

ALTER TABLE agent_status_report
  ADD COLUMN content_version text CHECK (content_version = '' OR content_version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Bộ nhận diện đang chạy. '' là chưa có; NULL là Agent không báo.
  ADD COLUMN content_mark bigint, -- Dấu mà Máy dùng bản đang chạy theo: so với lệnh rút thì biết nó còn phải rời không.
  ADD COLUMN content_seen bigint, -- Dấu lớn nhất Máy từng thấy trong nội dung. Lớn hơn last_mark nghĩa là database đã cũ.
  ADD COLUMN content_quarantined integer CHECK (content_quarantined >= 0), -- Số tệp Agent đã cách ly từ lúc nạp bản đang chạy.
  ADD COLUMN content_crashes integer CHECK (content_crashes >= 0), -- Số lần chết đột ngột của bản đang chạy, theo sổ của Agent. Lớn hơn 0 thì Máy thử chưa ổn (mục 26.4).
  ADD COLUMN content_at timestamptz, -- Giờ nhận của Status gần nhất có phần này. Tách khỏi received_at: Agent Management bản cũ chỉ cập nhật received_at.
  ADD COLUMN content_steady_from timestamptz; -- Từ lúc này Máy báo đều cùng một bản, không lần nào cách quá 5 phút.

ALTER TABLE agent_policy
  DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check
    CHECK (section IN ('scan_schedule', 'scan_exclusions', 'app_blocks', 'file_exceptions', 'agent_version', 'content'));

GRANT SELECT, UPDATE ON content_rollout TO agent_management_runtime; -- Không INSERT, DELETE: luôn đúng một dòng.
GRANT SELECT, INSERT, UPDATE, DELETE ON content_load, content_trial_file, content_alert TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE ON content_release TO agent_management_runtime; -- Không DELETE: lịch sử phát hành giữ lại.
GRANT UPDATE (content_version, content_mark, content_seen, content_quarantined, content_crashes, content_at, content_steady_from) ON agent_status_report TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DELETE FROM agent_policy WHERE section = 'content'; -- Phiên sau Agent khai lại.
ALTER TABLE agent_policy DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check CHECK (section IN ('scan_schedule', 'scan_exclusions', 'app_blocks', 'file_exceptions', 'agent_version'));
ALTER TABLE agent_status_report DROP COLUMN content_version, DROP COLUMN content_mark, DROP COLUMN content_seen, DROP COLUMN content_quarantined, DROP COLUMN content_crashes,
  DROP COLUMN content_at, DROP COLUMN content_steady_from;
DROP TABLE content_alert, content_trial_file, content_load, content_release, content_rollout; -- Mất lịch sử phát hành. Agent giữ bản đang chạy.
```

- Bảng mới đều trống lúc nâng cấp, trừ một dòng của `content_rollout`. Không bản nào được phát hành sẵn.
- `content_rollout.database_ref` ghi ngay trong migration, nên lần khởi động đầu tiên sau khi nâng cấp không tưởng là vừa khôi phục. Đọc `pg_control_system()` thì role nào cũng được, không cần cấp quyền.
- Bảy cột mới của `agent_status_report` cho phép NULL nên không ghi lại bảng. `ADD CONSTRAINT` ở `agent_policy` quét bảng đó một lần; bảng có vài dòng cho mỗi Agent.
- Câu nào so hai phiên bản cũng đổi chúng thành mảng số trước: `2026.9.1` thấp hơn `2026.112.1`, còn so chữ thì ngược lại.
- Lượt dọn mỗi giờ, giao dịch riêng, xoá `content_load`, `content_trial_file` của lần phát hành đã kết thúc quá 30 ngày và `content_alert` đã gửi quá 30 ngày, mỗi lượt 1.000 dòng. Bản đang phát hành chưa kết thúc nên không bị dọn.
- Bản cài đã gỡ vẫn còn dòng `agent`, nên khoá ngoại không cản gì.

## 33. Trang

**Gói cập nhật**, bảng Bộ nhận diện. Trên bảng là một khối tình hình:

- **Bình thường:** "Đang phát hành `2026.112.1` từ 13:52 14/01. 940 trên 1.000 Máy đã nạp, 2 Máy lỗi." Kèm bản trước.
- **Đang thử:** "Đang thử `2026.112.1` ở nhóm CNTT, 8 trên 10 Máy đã nạp. Sớm nhất 13:12 thì ra mọi Máy." Chưa Máy nào nạp thì ghi "Đồng hồ thử chạy khi Máy đầu tiên nạp xong. Quá 09:10 ngày mai mà chưa có thì bản này bị giữ lại." Quá giờ mà chưa ra thì nói đang chờ gì, theo `waiting_for`: "Đủ 4 giờ, đang chờ Máy thử: 3 trên 10 Máy chưa ổn, có thể vì đang tắt. Quá 13:12 ngày mai mà vẫn vậy thì bản này bị giữ lại", hoặc "… gói không còn trong kho, nhập lại tệp".
- **Bị giữ lại:** dải cảnh báo với lý do ở mục 26.4, đường dẫn tới danh sách Máy đúng loại, số Máy đã gỡ hoặc rời nhóm lúc chưa ổn nếu có, ba nút **Cho đi tiếp**, **Bỏ bản này**, **Phát hành ngay**. Bấm Cho đi tiếp mà tình hình đã xấu hơn lúc xem thì trang hiện con số mới: "Vừa có thêm 5 Máy lỗi. Xem lại rồi bấm".
- **Đang tạm dừng:** "`2026.112.1` đang tạm dừng: 690 Máy chưa nhận được giao `2026.107.1`." Lý do là `restored` thì ghi "Database vừa được khôi phục. Kiểm tra bản này có đúng là bản nên dùng không, rồi bấm Chạy tiếp." Câu này đứng ở đầu trang tới khi có người bấm: không có hạn nào tự mở bản đó.
- **Đang tạm dừng mà không có bản trước:** "`2026.112.1` đang tạm dừng: 690 Máy chưa nhận thì giữ nguyên bản đang chạy. Không có bản trước để giao."
- **Trống:** "Chưa phát hành bộ nhận diện nào. Máy chưa có bộ nhận diện thì lớp bảo vệ báo lỗi."
- **Chưa chọn nhóm thử:** "Chưa chọn nhóm thử nên bản mới sẽ ra thẳng mọi Máy", kèm nút **Chọn nhóm thử** cho Administrator. Hộp xác nhận Phát hành nhắc lại câu này.

Mỗi dòng của bảng thêm cột trạng thái (mục 22), số Máy đã nạp, số lỗi, và các nút áp dụng được. Hai vai trò kia thấy mọi con số, không thấy nút.

Các hộp xác nhận:

- **Cho đi tiếp:** "1 Máy lỗi và 11 tệp bị cách ly sẽ được cho qua. Các Máy thử còn lại chạy tiếp." Khi `unreviewed_lost` lớn hơn 0 thì thêm: "9 Máy đã bị gỡ, cài lại hoặc rời nhóm thử khi chưa ổn. Có thể chính bản này làm hỏng chúng. Bấm tiếp là bỏ qua 9 Máy đó." Kèm đường dẫn tới danh sách. Khi `not_retrying` lớn hơn 0 thì thêm: "2 Máy đã chết hoặc không trả lời ba lần vì bản này: chúng không thử lại, dùng bản cũ tới khi có bản khác." Mọi Máy thử đều như vậy thì thêm: "Không còn Máy thử nào chạy bản này nên nó không tự ra được. Muốn ra thì bấm Phát hành ngay."
- **Phát hành ngay:** ô lý do bắt buộc, và "Bản này chưa qua nhóm thử" hoặc "Bản này đang bị giữ lại vì 11 tệp bị cách ly".
- **Bỏ bản này:** "8 Máy thử đang dùng bản này sẽ rời nó, về bản trước còn trên đĩa của từng Máy hoặc `2026.107.1`."
- **Quay lại bản trước:** nút tắt khi không còn bản trước, kèm lý do ở mục 27.2: "Chưa có bản trước. Muốn chặn Máy chưa nhận thì bấm Tạm dừng". Hộp có ô lý do, và "Mọi Máy về `2026.107.1`. Tệp đã bị cách ly nhầm **không** tự trở về: mở từng Máy để khôi phục." Kèm hai đường dẫn: **Máy có tệp bị cách ly trong lúc thử**, và trang Sự kiện đã lọc hoạt động cách ly từ lúc bản này ra mọi Máy. Không có trang danh sách cách ly cho cả tổ chức, nên phải dẫn tới hai chỗ này.
- **Bản từng bị đánh dấu lỗi:** "`2026.112.1` từng bị đánh dấu lỗi lúc 14:05 14/01: bắt nhầm phần mềm kế toán. Vẫn phát hành?"

**Mở một dòng** thì có lịch sử các lần phát hành và danh sách Máy lọc theo: đã nạp, lỗi, chưa ổn, chưa ổn mà đã gỡ hoặc rời nhóm, đang nạp, có tệp bị cách ly. Dòng lỗi có lý do và lời của Agent. Dòng chưa ổn nói vì sao: "Không báo về từ 13:40", "Vừa nối lại, chờ báo đều 10 phút", "Vừa được phép nạp", "Chưa chạy được bản này", hoặc, khi `crashes` lớn hơn 0, "Vừa chết đột ngột 1 lần khi chạy bản này, chờ chạy yên đủ 8 giờ". Cuối danh sách: "và 3 Máy ngoài phạm vi của bạn". Mọi con số ở đây đếm được từ câu lệnh, không lấy từ độ dài của trang đang hiện.

| `failure` | Chữ trên trang |
| --- | --- |
| `package_invalid` | Gói không qua được kiểm tra trên Máy |
| `storage` | Máy hết chỗ hoặc không ghi được đĩa |
| `engine` | Công cụ quét không nhận bộ nhận diện này, hoặc nạp quá 10 phút chưa xong; Máy vẫn dùng bản cũ |
| `crash` | Windows, Agent hoặc công cụ quét chết đột ngột ba lần vì bản này; Máy đã rời nó và không thử lại khi còn bản khác dùng được |
| `no_answer` | Máy đã chết ba lần trong lúc nạp mà không lần nào báo được kết quả; server không cho nó nạp bản này nữa khi còn bản khác dùng được |
| `other` | Agent báo một lỗi mà server chưa biết |

**Máy.** Danh sách thêm cột **Bộ nhận diện** và bộ lọc theo mục 28. Ngăn chi tiết hiện bản đang chạy, bản để so, trạng thái, lý do lỗi, giờ báo gần nhất.

**Nhóm.** Nhóm đang là nhóm thử có nhãn. Bấm Xoá thì trang ghi "Nhóm này đang dùng để thử bộ nhận diện. Chọn nhóm thử khác trước."

Trạng thái luôn có chữ, không chỉ có màu. Lỗi tải trang và 503 như các trang khác. `ROLLOUT_CHANGED` thì trang tải lại và ghi "Tình hình vừa đổi, xem lại rồi bấm".

## 34. Hành vi khi lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy |
| --- | --- | --- |
| Agent Management dừng | Không ai cho phép nên không Máy nào đổi bản. Chạy lại thì Máy thử nào cũng phải báo đều lại đủ 10 phút mới hết chưa ổn, rồi bản mới ra mọi Máy; đúng một lần | Trang lỗi; đồng hồ thử vẫn tính theo giờ PostgreSQL |
| Hai tiến trình Agent Management | Chạy lần lượt sau một khoá; việc chuyển trạng thái xảy ra một lần | Không khác |
| Tiến trình bị giết giữa lượt quét | Giao dịch lùi cả: không có bản đã ra mọi Máy mà thiếu kiểm toán, không có bản bị giữ mà thiếu cảnh báo. Máy chủ mất điện thì PostgreSQL nhả khoá sau 30 giây | Không khác |
| Bị giết sau commit, trước khi phát thông báo | Lượt đối chiếu 60 giây bù thông báo, vòng gửi bù cảnh báo | Chậm tối đa một phút |
| PostgreSQL dừng | Như Agent Management dừng | Như trên |
| Redpanda dừng, hoặc bên đọc không theo kịp | `Status` và sự kiện cách ly nằm chờ. Tin gần nhất của mọi Máy cũ dần, nên không Máy nào khoẻ và không bản nào tự ra (mục 26.4). Chạy lại thì tin báo lỗi nằm chờ được đọc trước khi một Máy báo đều đủ 10 phút | "Đủ 4 giờ, đang chờ Máy thử" |
| Gateway dừng | Máy đang tải thì tải tiếp khi có lại. Xin nạp hỏi lại sau 1, 2, 5 phút. Không có `Status` nên không bản nào tự ra | Đang tải; như dòng trên |
| Update Service dừng | Không ảnh hưởng: danh mục ở Agent Management, tệp ở volume của Gateway. Không nhập được bản mới | Không đổi |
| Alert Management dừng, hoặc còn bản cũ | Cảnh báo chờ trong Redpanda. Bản cũ nhận nhưng tài khoản chỉ có một nhóm không thấy, nên nâng nó trước (mục 35) | Cảnh báo tới muộn |
| Identity & Access dừng | Không bấm được nút nào. Bản đang thử vẫn tự ra hoặc tự bị giữ | Trang báo lỗi như mọi trang |
| Gói biến mất khi đang thử | Máy đứng yên. Hết giờ thử thì đợi 24 giờ rồi giữ lại, `package_missing` | Lý do ở trên, nhập lại tệp thì tiếp tục được |
| Tệp trong kho bị tráo hay hỏng | Agent từ chối, `PACKAGE_INVALID`; Máy thử đầu tiên báo là bản bị giữ | "Máy thử không nạp được bản này" |
| Bản làm mọi Máy thử chết, ngay lúc nạp hay vài giờ sau | Mục 26.4: không tự ra ngoài nhóm thử | Bị giữ, `not_loaded` hoặc `silent` |
| Chỉ đường sự kiện cách ly hỏng, `Status` vẫn tới | Số Agent tự đếm trong `Status` thay cho sự kiện: quá 10 tệp vẫn giữ lại. Danh sách từng tệp thì thiếu | Bị giữ, `quarantine`; Máy có số tệp mà không có tên tệp |
| Công cụ quét treo lúc nạp | Quá 10 phút thì Agent khởi động lại nó với bản cũ, báo `ENGINE`. Agent không giữ hạn đó thì Máy vẫn là chưa ổn, và bản không ra | Lỗi, hoặc chưa ổn |
| Windows sập lặp lại sau khi nạp | Lần thứ ba trước khi bản đó chạy yên đủ 8 giờ thì Agent về bản cũ, báo `CRASH`; Windows sập sớm tới mức Agent không chạy được thì Máy im lặng | Lỗi, hoặc chưa ổn |
| Bản làm hỏng đường gửi `Status` mà Agent vẫn chạy | Như im lặng. Agent không báo được thì server coi là không tốt | Như trên |
| Đĩa của Máy đầy | `STORAGE`, giữ bản cũ, mỗi giờ thử lại. Ở nhóm thử thì bản bị giữ lại một lần | Lỗi, kèm lý do |
| Máy mất điện, hay Agent chết, lúc đang nạp | Sổ ghi trước khi nạp. Bật lại thì chạy bản cũ, tính một lần chết cho gói đang nạp, và xin phép lại; có người đã bấm Tạm dừng hay Bỏ thì bị từ chối. Ba lần thì thôi, báo `CRASH` (mục 24.4) | Đang nạp, rồi Đã nạp hoặc Lỗi |
| Máy mất điện khi đã đổi sang bản mới, dù mới vài giây | Chạy tiếp bản mới và đếm; ba lần trước khi nó chạy yên đủ 8 giờ thì về bản trước. Có người đã bấm Bỏ thì nối lại là rời | Đã nạp, hoặc Lỗi |
| Máy thử sập hay mất điện một, hai lần rồi bật lại, bản mới vẫn chạy tiếp | `Status` đầu tiên sau khi bật mang số lần chết. Máy là chưa ổn tới khi bản đó chạy yên đủ 8 giờ (Đ44) | "Vừa chết đột ngột 1 lần khi chạy bản này" |
| Người dùng tắt máy bình thường, ở bất kỳ lúc nào, kể cả khi Windows dừng công cụ quét trước Agent | Không tính là chết, không đổi `run_id`. Lần nạp dở thì bỏ, bật lên xin lại; server cho như lần đầu (Đ41) | Đang nạp, rồi Đã nạp |
| Máy bị huỷ đăng ký, cài lại hay chuyển nhóm giữa lúc thử | Lỗi, tệp cách ly và việc nó im lặng đều vẫn tính, tới khi có người bấm Cho đi tiếp (Đ39) | "9 Máy đã bị gỡ, cài lại hoặc rời nhóm thử khi chưa ổn" |
| Máy ngủ giữa lúc nạp, hay ngay sau khi được phép | Thức dậy thì nạp tiếp, giờ ngủ không tính vào hạn 10 phút. Giấy phép chưa dùng thì hết hạn, phải hỏi lại (mục 24.4) | Đang nạp, rồi Đã nạp |
| Bản vừa bị rút mà Máy mất mạng, đĩa đầy, hay server đang dừng | Đã nhận lệnh rút thì về bản trước trên đĩa ngay, không cần mạng; đĩa hết sạch chỗ thì dùng tệp chừa chỗ để ghi sổ (mục 24.1). Chưa nhận thì nối lại là rời (Đ40) | "Đang dùng bản đã bị rút" tới khi Máy báo lại |
| Bản đang phát hành bị tạm dừng mà không có bản trước | Máy chưa có nó thì giữ nguyên bản đang chạy, và vẫn nhận các lệnh rút | "Không có bản trước để giao" |
| Khôi phục database | Mục 27.3. Quên `command restored` thì server tự nhận ra lúc khởi động, trừ khi khôi phục theo thời điểm hay chép ổ đĩa (Đ46) | Bản đang phát hành tạm dừng, bản đang thử bị giữ, chờ bấm |
| Kho không còn bản trước | Không quay lại được; các lúc khác cũng vậy ở mục 27.2 | "`2026.107.1` không còn trong kho. Nhập lại tệp rồi bấm lần nữa" |

## 35. Cấu hình, số đo, triển khai

| Biến | Mặc định | Ý nghĩa |
| --- | --- | --- |
| `EDR_AGENT_MANAGEMENT_CONTENT_JITTER` | `5m` | Khoảng chờ ngẫu nhiên lúc ra mọi Máy, 0 tới 24 giờ; ngoài khoảng thì không khởi động. Áp dụng từ lần ra mọi Máy kế tiếp. Lab đặt `5s` |

Các con số của Q21, Q24, Q28 và các khoảng 30 phút, 10 phút nằm trong mã, không thành biến. Mọi mốc giờ vào câu SQL bằng tham số, nên test thay đồng hồ được mà không cần biến cho lab.

| Số đo | Cần chú ý khi |
| --- | --- |
| `edr_agent_gateway_content_load_throttled_total` | Tăng: có Agent xin nạp dồn dập, ngoài luật của mục 24.4 |
| `edr_agent_management_content_sweep_age_seconds` | Quá 120: không bản nào được ra hay bị giữ |
| `edr_agent_management_content_held` | Bằng 1 |
| `edr_agent_management_content_unsure_machines` | Số Máy thử chưa ổn. Trên 20% số Máy đã được phép nạp mà đã hết giờ thử: bản không tự ra được |
| `edr_agent_management_content_machines{state}` | `failed`, `withdrawn` tăng; đếm mỗi phút bằng câu ở mục 28 |
| `edr_agent_management_content_loads_refused_total{reason}` | `no_answer` tăng: có Máy chết mỗi lần nạp |
| `edr_agent_management_content_reports_ignored_total{reason}` | `future_mark`, `newer_mark` tăng: đồng hồ sai, hoặc database vừa khôi phục mà quên chạy lệnh |
| `edr_agent_management_content_restore_detected_total` | Khác 0: database vừa được dựng lại từ bản sao mà chưa ai chạy `command restored`. Chạy lệnh đó cho các phần còn lại (mục 27.3) |
| `edr_agent_management_clock_jumps_total` | Khác 0 |

Không số đo nào có nhãn phiên bản hay Agent.

**Thứ tự nâng cấp.** Identity & Access (tên các hành động kiểm toán mới) → Alert Management (hai rule ID mới trong `GlobalRuleIDs`) → Agent Management (migration) → Agent Gateway → API Gateway và Console → Agent. Sai thứ tự giữa Gateway và Agent Management thì cờ `accepts_content_load` vắng, và chỉ là chưa Agent nào đổi bộ nhận diện.

**Đường lùi.** Trả từng bản về theo chiều ngược lại; bảng mới giữ nguyên. Từ lúc Agent Management lùi, không Agent nào đổi bản, và danh mục trả lời "không ai dùng" cho mọi bộ nhận diện. Vì vậy dừng Update Service trong lúc Agent Management lùi, nếu không người ta xoá được bản đang phát hành. Tự xoá thì không xảy ra: bản cũ luôn trả `superseded = false`. Nâng lại thì khởi động lại Gateway (mục 25.4).

Chạy `goose down` thì mất lịch sử phát hành và lệnh rút; Agent giữ bản đang chạy và nhớ các lệnh đã nhận. Sau đó phát hành lại thì dấu mới vẫn lớn hơn, vì dấu lấy theo giờ.

**Khôi phục database.** `scripts/lab-restore.sh` đã chạy `command restored`. Khôi phục bằng tay thì lệnh đó là bước **bắt buộc**: server tự nhận ra được phần lớn trường hợp quên, nhưng không phải tất cả, và chỉ lo phần bộ nhận diện (mục 27.3). Sau khi mở lại, Administrator vào Gói cập nhật xem **cả hai**: bản đang tạm dừng và bản bị giữ. Chỉ cho bản đang thử đi tiếp mà quên bấm Chạy tiếp bản kia thì khi bản thử ra mọi Máy, bản trước là bản cũ hơn nữa (Đ28).

**Lab.** `lab-smoke` đóng gói hai bản bộ nhận diện cỡ nhỏ, phát hành ngay bản đầu, rồi phát hành bản sau qua nhóm thử với `behavior.json` là `quarantine:11` để thấy nó bị giữ. Đợi đủ giờ thử thì không làm được ở lab (tối thiểu 1 giờ), nên phần đó ở test tích hợp.

## 36. Kiểm thử

Số ca nối tiếp mục 15. "Tích hợp" là service với PostgreSQL thật và đồng hồ tiêm vào.

| # | Ca | Dấu hiệu đúng | Cách thử |
| --- | --- | --- | --- |
| 31 | Nhập xong, chưa bấm Phát hành; Phát hành ngay với lý do 9 ký tự, rồi 10 ký tự | Không Agent nào nhận mục 6 có `version`; 400; ra mọi Máy, lý do nằm trong kiểm toán | Tích hợp |
| 32 | Các mảnh nối trong SQL, với 0, 1, 2 và 16 lệnh rút | Giải mã giống hệt mã hoá một lần | Go |
| 33 | Bản 100 tệp đổi 2 tệp; tải đứt giữa chừng; Gateway bị giết | Tải đúng 2 tệp; tải tiếp được; bản cũ chạy tới khi đủ và kiểm xong | `agent-sim`, `lab-smoke` |
| 34 | 100 Agent, bản 300 MB đổi 2 tệp | Đều nạp xong trong 10 phút | `lab-load` |
| 35 | Máy ở nhóm thử, ở nhóm con, ở nhóm khác | Chỉ hai Máy đầu được giao bản đang thử | Tích hợp |
| 36 | Máy rời nhóm thử giữa chừng khi chưa nạp, khi đang giữ giấy phép, khi đã nạp; quay lại nhóm; bị chuyển lúc offline rồi bản bị bỏ | Chưa nạp thì nhận bản đang phát hành; đã nạp thì giữ, không tự lùi, hiện `ahead`; quay lại thì được giao lại; bị bỏ thì nối lại là rời bản xấu | Tích hợp, `agent-sim` |
| 37 | Nhóm thử bị xoá khi đang thử; khi đã chọn mà chưa phát hành; chọn nhóm đua với xoá nhóm, 200 lượt; chọn nhóm gốc (Đ25) | `TRIAL_GROUP_IN_USE` cả hai; đúng một bên thắng; bị từ chối | Tích hợp |
| 38 | Agent Management bản cũ xoá nhóm đang thử, khi chưa Máy nào nạp | Không Máy nào nhận; bị giữ sau 24 giờ. Đã có Máy nạp thì là ca 113 | Tích hợp |
| 39 | Đổi nhóm thử và số giờ khi đang thử | Bản đang thử giữ thiết đặt cũ; lần sau dùng thiết đặt mới | Tích hợp |
| 40 | Đủ 4 giờ, có Máy còn báo về; 8 tiến trình cùng quét | Ra mọi Máy đúng một lần, một kiểm toán, đúng bản trước | Tích hợp |
| 41 | Hết giờ thử đúng lúc có người bấm Bỏ, Tạm dừng, Phát hành bản khác, 200 lượt mỗi loại | Luôn đúng một kết cục; người thua nhận `ROLLOUT_CHANGED` hoặc `RELEASE_ENDED` | Tích hợp |
| 42 | Phát hành bản khác lúc đang thử (Q33) | Bản cũ `superseded`, giờ thử tính lại; Máy thử lên bản mới hơn | Tích hợp |
| 43 | 24 giờ chưa Máy nào nạp; vừa đủ 24 giờ thì dịch vụ mới chạy lại | Giữ lại, `not_loaded`; đợi thêm một giờ rồi mới giữ | Tích hợp |
| 44 | Một Máy nạp lỗi; lỗi tải trước khi xin phép; Máy báo đã nạp rồi chết ba lần và về bản cũ | Giữ lại, `load_failed`, ở cả ba | Tích hợp |
| 45 | 10 tệp; tệp thứ 11; cùng tệp báo hai lần; tệp của Máy ngoài nhóm; tệp nhận trước lần cho phép đầu tiên; bản kê 200 tệp cũ; một Máy báo 5.000 tệp (Đ21) | Chỉ tệp thứ 11 làm bản bị giữ; ca cuối bảng dừng ở 1.000 dòng | Tích hợp |
| 46 | Cho đi tiếp, rồi: lỗi cũ được báo lại mỗi phút; Máy khác lỗi; thêm 11 tệp mới, theo sự kiện và theo số Agent tự đếm (Đ18, Đ21) | Không bị giữ; bị giữ; bị giữ ở cả hai. Mỗi lần giữ một cảnh báo | Tích hợp |
| 47 | Bị giữ 5 giờ khi mới thử được 1 giờ, rồi Cho đi tiếp; tạm dừng 5 giờ rồi Chạy tiếp (Đ18) | Còn phải thử 3 giờ | Tích hợp |
| 48 | Bản làm mọi Máy thử chết trước khi báo; ngay sau khi báo; hai giờ sau khi báo; 2 trên 3 Máy chết; 1 trên 10 Máy tắt; Agent còn chạy nhưng `Status` hỏng; mọi Máy của tổ chức đều tắt (Q39) | `not_loaded`; ba ca kế tiếp là `silent` sau thêm 24 giờ; ra bình thường; hai ca cuối là `silent`, không ca nào kẹt | Tích hợp, `agent-sim` |
| 49 | Máy im lặng rồi rời nhóm; Máy im lặng rồi bị huỷ đăng ký; Máy rời nhóm lúc còn giấy phép dở mà vẫn báo về với bản khác | Cả ba vẫn là chưa ổn, tới khi có người cho qua (ca 117) | Tích hợp |
| 50 | Agent Management, Redpanda hay Gateway dừng qua lúc hết giờ thử, khi một Máy thử đã lỗi mà chưa báo được; lúc chạy lại, tin của Máy tốt tới trước. Như vậy khi không Máy nào lỗi. Tin tồn là của Máy đã chết (Đ19) | Không ra, đọc xong lỗi thì giữ lại; ra sau khi có Máy báo đều 10 phút; không ra | Tích hợp |
| 51 | Đồng hồ PostgreSQL nhanh một ngày lúc đang thử, rồi được chỉnh lại; nhảy ngay sau khi Máy báo đã nạp; nhảy giữa lúc khởi động và lượt quét đầu; lỗi ghi lúc đồng hồ nhanh; Máy thử duy nhất chết trước khi đồng hồ được chỉnh lại, xét cả đúng một ngày sau; đồng hồ được chỉnh giữa lúc 40 Máy đang gửi `Status` | Không lần nào ra sớm hơn 4 giờ thật; bản không kẹt; Cho đi tiếp vẫn bỏ qua được lỗi đó; Máy đã chết không được coi là còn sống; không khoá chéo | Tích hợp |
| 52 | Tiến trình bị giết giữa mỗi hai lần ghi của lượt quét, của từng nút, và sau commit trước khi phát thông báo | Hoặc xong cả, hoặc chưa làm gì; thông báo và cảnh báo được bù | Tích hợp |
| 53 | Xin nạp: Máy ngoài nhóm thử, dấu cũ, bản đang tạm dừng; hỏi lại vì mất trả lời 5 lần; 4 lần chạy khác nhau (Đ13, Đ23) | Từ chối; được, vẫn một lần; lần thứ tư bị từ chối, lỗi `no_answer` | Tích hợp |
| 54 | Đĩa đầy, thử lại mỗi giờ suốt một ngày | Không bao giờ thành `no_answer` | Tích hợp, `agent-sim` |
| 55 | Tạm dừng khi một nửa số Máy đã nhận; Máy cài mới lúc đó (Đ16) | Nửa kia nhận bản trước, nửa đã nhận giữ nguyên; Máy mới có bản trước | Tích hợp |
| 56 | Quay lại khi có Máy ở bản mới, Máy ở bản cũ, Máy đang thử bản thứ ba, Máy đang tắt. Máy thử bản thứ ba tắt tới khi hai bản khác, thấp hơn bản đó, đã ra mọi Máy | Mọi Máy về bản trước, Máy tắt về khi nối lại; bản thứ ba trở lại kho, không bị đánh dấu; Máy thử tắt lâu về đúng bản đang phát hành | Tích hợp, `agent-sim` |
| 57 | Bỏ bản đang thử; Máy đang giữ giấy phép nạp đúng lúc đó (Đ17) | Mọi Máy thử về bản đang phát hành, kể cả Máy vừa nạp xong sau lúc bỏ | `agent-sim` |
| 58 | Bản 4 bị bỏ, rồi bản 3 ra mọi Máy, khi một Máy ở bản 4 đang tắt; như vậy khi chưa phát hành bản nào (Đ14) | Nối lại thì Máy về bản 3 | Tích hợp, `agent-sim` |
| 59 | Máy ở bản 2 tắt suốt lúc bản 3 bị bỏ; nối lại đúng lúc bản 2 tạm dừng | Ở lại bản 2 | `agent-sim` |
| 60 | Phát hành lại bản đã đánh dấu lỗi, không và có `confirm_bad`; bản thấp hơn bản đang phát hành | `RELEASE_MARKED_BAD`; Máy đã rời nạp lại được; `RELEASE_NOT_NEWER` | Tích hợp |
| 61 | Khôi phục về trước lúc phát hành, trước lúc bỏ, trước lúc quay lại, và lúc có Máy đang xin nạp; rồi nạp lại bản sao mới hơn. Mỗi ca có và không chạy `command restored` (Đ20) | Đúng bảng ở mục 27.3. Không Máy nào tự lùi | Tích hợp, `agent-sim`, `lab-restore` |
| 62 | Một Máy ngoài nhóm thử báo `acted_mark`, `seen_mark` lớn; một Máy báo dấu của năm sau | Không bản nào bị giữ; dấu không được lưu | Tích hợp |
| 63 | Agent chết ba lần trước khi bản mới chạy yên đủ 8 giờ; công cụ quét chết ba lần sau 20 phút; mất điện giữa mỗi hai lần ghi sổ (Đ22) | Về bản cũ, `CRASH`; như vậy; luôn mở lại được một bản đủ tệp | `agent-sim` |
| 64 | Đổi bộ nhận diện trong lúc nâng cấp Agent, theo hai thứ tự | Việc sau đợi việc trước xong | `agent-sim` |
| 65 | Mục 6 không làm Máy thành "Đang chờ áp dụng" policy; nội dung được giao lại không làm trang quên bản đang chạy (Đ15) | Trạng thái policy chung không đổi; bản đang chạy còn nguyên | Tích hợp |
| 66 | Từng dòng ở mục 25.4 | Như bảng | Tích hợp, `lab-upgrade` |
| 67 | Tám trạng thái ở mục 28; đang tạm dừng; Máy từng nạp hỏng bản để so mà đang chạy bản cao hơn. Hạn 3 ngày kiểm ở LLD 9.14 mục 14 | Như bảng; so với bản trước; `ahead`, không phải `failed` | Tích hợp |
| 68 | Xoá và báo danh mục cho mỗi trạng thái ở mục 29; phát hành đua với xoá, 200 lượt; bộ nhận diện bị thay thế 1 giờ | Như bảng; đúng một bên thắng; tự rời kho | Tích hợp |
| 69 | Chưa nhập lần nào; đúng 7 ngày; 7 ngày 1 giờ; 20 giờ kế tiếp; ngày thứ 15; nhập bản thấp hơn; gói rời kho; nhập lúc đồng hồ nhanh; nhập nhầm `9999.1.1` rồi xoá; phát hành rồi đánh dấu lỗi bản cao nhất, sau đó nhập một bản thật (Đ26) | Không; không; một cảnh báo; không thêm; thêm một; không tính là mới; vẫn nhắc; mốc được kéo về; hai ca cuối: bản thật được tính là mới, mốc không lùi | Tích hợp |
| 70 | Cảnh báo giữ lại khi Redpanda dừng, khi gửi hai lần; hai lần giữ trong một ngày; tài khoản chỉ có một nhóm | Gửi bù; một cảnh báo; hai cảnh báo; thấy được | Tích hợp |
| 71 | Ba vai trò, phạm vi toàn bộ và một nhóm, với từng RPC và tuyến; tên Máy và tên nhóm ngoài phạm vi | Đúng mục 31; không lộ tên; mỗi thao tác một bản ghi kiểm toán | Tích hợp |
| 72 | Trang: mọi trạng thái, lý do, hộp xác nhận, trống, lỗi tải, `ROLLOUT_CHANGED`; bàn phím và nhãn | Đúng mục 33 | vitest, `lab-console` |
| 73 | Danh sách 3.000 Máy của một lần phát hành; ngoài phạm vi | Có `next_cursor`, con số tổng đúng, `outside_scope` đúng | Tích hợp |
| 74 | Dọn sau 30 ngày (Đ27) | Lần phát hành còn, dòng theo Máy mất; bản đang phát hành không bị đụng | Tích hợp |
| 75 | Dừng lần lượt từng dịch vụ và kho ở mục 34 lúc đang thử | Như bảng | Tích hợp, `lab-smoke` |
| 76 | Mỗi câu ở mục 23, 26, 28 với 10.000 Máy | Dưới 1 giây | Tích hợp |
| 77 | Khoảng chờ lúc thử, lúc quay lại, lúc 100 Agent cùng nhận bản ra mọi Máy; Máy ngủ qua giờ hẹn (Đ24) | Bắt đầu ngay ở hai ca đầu; trải đều trong 5 phút; chọn lại giờ | `agent-sim` |
| 78 | Gói rời danh mục khi đang thử, khi đang phát hành, rồi nhập lại đúng tệp; quay lại khi bản trước không còn trong kho, khi không có bản trước | Máy đứng yên; bản đang thử bị giữ sau 24 giờ, `package_missing`; nhập lại thì tự chạy tiếp; `CONTENT_UNAVAILABLE`; `NO_PREVIOUS_CONTENT` | Tích hợp |
| 79 | 10 Máy thử nạp lúc 09:12 và báo đều. Lúc 10:00 chín Máy cùng chết. Như vậy với 1 Máy chết. Hai Máy nạp lúc 13:05 rồi chết ngay. Hai trên ba Máy nạp lúc 12:52 và báo đều | 13:12 không ra, hôm sau 13:12 bị giữ `silent`; ra đúng 13:12; không ra trước khi biết hai Máy đó ra sao; ra lúc 13:22, đủ 30 phút sau khi nạp | Tích hợp |
| 80 | Bản 2 đang phát hành thì tạm dừng, rồi bản 3 ra mọi Máy, rồi bản 3 cũng tạm dừng; hoặc bấm Quay lại. Như vậy khi bản 2 là bản đầu tiên (Đ28) | Máy được giao bản 1 ở cả hai, không Máy nào nhận bản 2; Quay lại bị từ chối `NO_PREVIOUS_CONTENT` | Tích hợp |
| 81 | Bị giữ lúc đồng hồ PostgreSQL nhanh một ngày; đồng hồ được chỉnh lại; bấm Cho đi tiếp trước và sau một lượt quét | Giờ thử không ngắn đi ở cả hai | Tích hợp |
| 82 | Công cụ quét treo lúc nạp ở 9 trên 10 Máy. Agent giữ hạn 10 phút; Agent không giữ hạn, vẫn báo bản cũ đều đặn (Đ32) | `load_failed`; không ra, 24 giờ sau thì `silent` | Tích hợp, `agent-sim` (`hang`) |
| 83 | Windows sập ba lần, mỗi lần Agent chạy được vài phút; sập hai lần và công cụ quét chết một lần; tắt mở bình thường 10 lần; mất điện ba lần; chết ba lần lúc đang chạy thử bản Agent mới (Đ22) | Về bản cũ, `CRASH`; như vậy; giữ bản mới; về bản cũ (chấp nhận); không đếm vào sổ bộ nhận diện | `agent-sim` |
| 84 | Máy thử duy nhất mất mạng, trong lúc đó lỗi; nối lại thì tin tốt cũ tới trước. Máy thử duy nhất mất mạng 3 phút mỗi 12 phút mà bản tốt. Máy thử duy nhất không bao giờ báo đều nổi 10 phút | Không ra, rồi giữ `load_failed`; ra trong 20 phút sau giờ thử; giữ `silent` sau 24 giờ, không kẹt | Tích hợp |
| 85 | Đường sự kiện cách ly dừng, Agent cách ly 11 tệp. Sự kiện và số tự đếm cùng tới. Agent đếm lại từ 0 sau khi nạp lại. Lô `agent.scan` quá trần bị loại. Máy có sẵn bản này với 40 tệp từ lần thử trước (Đ21) | Bị giữ `quarantine`; không cộng trùng; số cũ không mất; bị giữ; 40 tệp đó không tính | Tích hợp |
| 86 | Máy có đĩa về trạng thái cũ mỗi lần bật, bật 8 lần, mỗi lần 5 phút (Đ23) | Vẫn được phép ở lần thứ 8, không làm bản nào bị giữ | Tích hợp, `agent-sim` |
| 87 | Vừa rời bản 3 về bản 2 theo Quay lại, rồi bản 2 chết ba lần; bản đầu tiên chết ba lần (Đ29) | Không tự về bản 3; chạy không có bộ nhận diện, `NO_CONTENT`, báo `CRASH`; cứ 24 giờ thử lại một lần, chết một lần là thôi tới lần sau | `agent-sim` |
| 88 | Chưa phát hành bản nào: thử bản 4, bỏ, thử bản 3 (Đ14) | Máy thử đang chạy bản 4 về bản 3 | Tích hợp, `agent-sim` |
| 89 | Xoá nhóm từng là nhóm thử của bản **đã ra mọi Máy**; nhóm đang thử; nhóm đã chọn cho lần sau | Được; `TRIAL_GROUP_IN_USE`; như vậy | Tích hợp |
| 90 | Phát hành ngay một bản với lý do A, rồi Quay lại với lý do B; Bỏ một bản đang thử kèm lời để lại | Lịch sử còn cả A và B, đúng chỗ; lời để lại ở `ended_note` | Tích hợp |
| 91 | Đổi nhóm thử khi người khác đang mở hộp Phát hành. Trang mở từ trước lúc khôi phục database, bấm sau đó. Máy báo dấu lớn hơn giờ server mà chưa chạy `command restored`, rồi có người bấm một nút | `ROLLOUT_CHANGED` ở cả hai ca đầu; dấu mới lớn hơn dấu của Máy, Máy theo | Tích hợp |
| 92 | Agent cũ chưa từng khai mục 6 mở phiên; Agent mới khai mục 6; Agent mới lùi về bản cũ | "Agent chưa hỗ trợ"; "Chưa biết" tới `Status` đầu tiên; "Agent chưa hỗ trợ" | Tích hợp |
| 93 | Agent Management bản cũ và mới cùng đọc `Status`, đúng lúc Máy thử duy nhất tự về bản cũ | Không ra: `content_at` cũ dần dù `received_at` mới | Tích hợp |
| 94 | Agent rời bản 3, rồi bản 4, rồi database quay về lúc bản 3 còn phát hành; 33 gói khác nhau từng làm một Máy chết. Có lịch nâng cấp Agent khi bộ nhận diện vừa đổi 20 giây; khi đã đổi 2 phút; khi đã chạy yên 11 phút mà chưa đủ 8 giờ | Không nạp lại bản 3; bỏ gói có phiên bản thấp nhất, trừ R và P; nâng cấp đợi; đợi; nâng cấp chạy | `agent-sim` |
| 95 | Máy nạp xong lúc bản đang tạm dừng, 6 giờ sau mới Chạy tiếp. Bấm thử lại một bản khi tin cuối của một Máy đã tắt còn nằm chờ. Máy có sẵn bản đó nối lại 3 giờ sau lần bấm (Đ18) | Vẫn phải thử đủ 4 giờ từ lúc Chạy tiếp; đồng hồ thử không chạy vì tin đó; tính từ lúc nối lại | Tích hợp |
| 96 | Máy lỗi lúc mất mạng, có người bấm Tạm dừng rồi Chạy tiếp, Máy mới nối lại; Máy đó còn giữ một nội dung mới hơn lúc nối (Đ31) | Lỗi mang dấu cũ vẫn giữ bản lại; Agent báo lỗi xong mới xin nạp | Tích hợp, `agent-sim` |
| 97 | Bấm Cho đi tiếp khi vừa có thêm một Máy lỗi; thêm 10 tệp; thêm 11 tệp; lỗi mới đua với lần bấm, 40 lượt (Đ30) | `ROLLOUT_CHANGED`; được; `ROLLOUT_CHANGED`; mỗi lượt chỉ ghi nhận đúng lỗi đã thấy | Tích hợp |
| 98 | Bản 3 dừng thử vì Quay lại, rồi bản 4 ra mọi Máy; Máy đang chạy bản đã dừng thử đó | Bản 3 là `superseded`, tự rời kho sau một giờ; trang ghi "Đang dùng bản đã bị rút" | Tích hợp |
| 99 | Phát hành ngay chính bản đang thử: lúc bình thường, lúc đang bị giữ, lúc đang tạm dừng. Rồi Tạm dừng, Chạy tiếp. Bản tự ra mọi Máy. Sau mỗi bước, một Máy mới xin nạp và một Máy báo lỗi | Dấu trong mảnh luôn bằng cột `mark`; Máy được phép; lỗi được ghi; dòng ghi đúng người và lý do của lần bấm Phát hành ngay | Tích hợp |
| 100 | Bản đang thử có một Máy lỗi rồi bị gỡ, một Máy cách ly 11 tệp rồi được cài lại, một Máy im lặng rồi rời nhóm, một Máy lỗi còn chạy. Đọc ba con số trên trang rồi bấm Cho đi tiếp với đúng ba số đó (Đ39) | Trang, kết luận và nút đếm như nhau; bấm một lần là được | Tích hợp |
| 101 | Máy được cho qua vì `storage`, nạp lại được rồi `crash`; được cho qua rồi lỗi đúng lý do cũ khi chưa lần nào chạy được, và khi đã chạy được; được cho qua rồi chết lặng ba lần; lỗi mới ghi dở đúng lúc bấm Cho đi tiếp (Đ33) | Bị giữ lần nữa; không giữ, và bị giữ; bị giữ; lỗi mới không bị cho qua theo | Tích hợp |
| 102 | Thử được 1 giờ thì sao lưu, 11 giờ sau khôi phục, chạy `command restored`, Cho đi tiếp. Như vậy khi quên lệnh và lượt quét tự thấy; khi bản trong bản sao đã bị giữ sẵn; khi chưa Máy nào nạp (Đ38) | Thử đủ 4 giờ nữa mới ra, ở cả ba ca đầu; hạn 24 giờ tính lại từ lần bấm | Tích hợp, `lab-restore` |
| 103 | Máy chạy bản 3 rồi tắt; bản 3 bị rút; bản 4, 5, 6 ra. Máy bật lên, lên thẳng bản 6, bản 6 chết ba lần. Như vậy khi bản 3 được phát hành lại và Máy đã nạp lại nó; khi database quay về lúc bản 3 còn bị rút (Đ35) | Không về bản 3, chạy không có bộ nhận diện, báo `CRASH`; hai ca sau thì về được bản 3. Nội dung nào cũng kèm các lệnh rút, kể cả khi `version` rỗng; tối đa 16 lệnh | Tích hợp, `agent-sim` |
| 104 | Mất điện lúc đang nạp; trong phút đầu sau khi thay; cả hai, đúng lúc có người bấm Tạm dừng hoặc Bỏ; ba lần liền (Đ36) | Chạy bản cũ, xin lại với `run_id` mới, không tải lại; chạy tiếp bản mới, tính một lần chết; Tạm dừng thì lần xin bị từ chối, còn Máy đã đổi vẫn dùng, Bỏ thì nối lại là rời; `CRASH` ở lần thứ ba | `agent-sim` (`crash`, `early_crash`) |
| 105 | Nội dung đổi giữa lúc công cụ quét đang nạp: bản đang nạp vừa bị bỏ, nên dấu của lệnh rút lớn hơn dấu của giấy phép | `acted_mark` là dấu lớn nhất trong nội dung **lúc được phép**, nên nạp xong là Máy rời bản đó ngay | `agent-sim` |
| 106 | Máy đã `crash` rồi có người bấm Cho đi tiếp; nạp tốt bản khác rồi lại được giao bản cũ đó theo dấu mới; gói khác cùng phiên bản. Máy `no_answer` khi có dấu mới (Đ34) | Không thử, báo `CRASH` với dấu mới, trang vẫn hiện lỗi; như vậy; thử. Server từ chối khi Máy còn bản dùng được (không còn thì là ca 116) | Tích hợp, `agent-sim` |
| 107 | Bản đầu tiên ra mọi Máy rồi bị tạm dừng: Máy đã có nó, Máy chưa có gì, sau 4 ngày; dashboard và câu xét `no_content` của LLD 9.4 | `current`; `behind`, không quá hạn; không ca nào là `none`; server biết là mình không có bản nào để giao | Tích hợp |
| 108 | Bản đang phát hành bị tạm dừng, Máy ở bản đó đăng ký lại với cùng server; với server có CA gốc khác (Đ37) | Ở nguyên bản đang chạy; xoá dấu, giữ bộ nhận diện | `agent-sim` |
| 109 | `quarantined` và `crashes` là 4.294.967.295 trong ba `Status` liền, rồi tới `Status` của Máy khác; `Status` không có `content` | Ghi 100.000 và 100, không lỗi, tin của Máy kia được đọc ngay; cả hai cột về NULL | Tích hợp |
| 110 | Công cụ quét từ chối bản mới, hoặc quá hạn 10 phút, khi có lịch nâng cấp Agent | Sổ hết "lần nạp đang làm"; nâng cấp chạy được ngay | `agent-sim` (`engine`, `hang`) |
| 111 | Mỗi đường ở bảng của mục 26.5, từ mỗi tình hình: trống, đang phát hành, đang thử, đang bị giữ, bản đang phát hành bị tạm dừng | Không vướng ràng buộc nào của database; đúng bản trước; `RELEASE_ENDED` khi Chạy tiếp một bản không tạm dừng | Tích hợp |
| 112 | Bản 4 bị bỏ khi một Máy thử tắt, bản 2 bị tạm dừng, bản 5 ra rồi cũng bị tạm dừng, Máy nối lại. Máy khác vẫn ở bản 2 suốt lúc đó. Trước vòng 3 đây là một giới hạn | Máy ở bản 4 về bản 1 ngay khi nối lại; Máy ở bản 2 không bị kéo xuống | Tích hợp, `agent-sim` |
| 113 | Agent Management bản cũ xoá nhóm đang thử khi hai Máy đã nạp và chạy tốt (giới hạn, mục 23.2) | Không Máy nào nhận thêm; bản vẫn tự ra khi đủ giờ | Tích hợp |
| 114 | Máy từng chết ba lần vì bản 2, đang chạy bản 3. Bấm Quay lại từ bản 3 về bản 2. Như vậy với Bỏ bản 3 đang thử. Mỗi ca khi trên đĩa còn bản 1, và khi không còn bản nào khác (Đ40) | Rời bản 3 ở cả bốn: về bản 1 ngay; không còn thì xin thử lại bản 2 với `no_usable`, server cho. Trang ghi "Đang dùng bản đã bị rút" tới lúc đó | Tích hợp, `agent-sim` |
| 115 | Tắt máy bình thường 12 lần, lần nào cũng đúng lúc đang nạp (Đ41) | Vẫn được phép, `attempts` là 1, không thành `no_answer`, không giữ bản nào | Tích hợp, `agent-sim` |
| 116 | Máy chết lặng ở ba quãng chạy; xin tiếp khi còn bản dùng được; khi `no_usable`, sau 23 giờ 59 phút và sau 24 giờ; mất câu trả lời rồi hỏi lại; chết lần nữa. Máy bị `engine`, với cùng dấu và với dấu mới (Đ23, Đ34, Đ42) | Từ chối; từ chối; được; được; từ chối tới 24 giờ sau; từ chối rồi được | Tích hợp, `agent-sim` |
| 117 | Bốn Máy nạp, hai Máy chết lặng, rồi hai Máy đó bị gỡ; được cài lại; bị chuyển sang nhóm khác. Đọc số đang hiện rồi bấm Cho đi tiếp với số cũ hơn, rồi với số đúng (Đ39) | Không ca nào tự ra; sau 24 giờ giữ `silent`; `ROLLOUT_CHANGED`; được, và bản ra khi đủ điều kiện với hai Máy còn lại | Tích hợp |
| 118 | Máy đã được cho qua ở ca 117 lại báo đang chạy bản này, rồi lại im | Được xét lại như Máy thường: chưa ổn trong 10 phút đầu, tốt khi đã báo đều, rồi lại chưa ổn | Tích hợp |
| 119 | Vừa đổi sang bản mới được 10 giây thì tắt máy bình thường, năm lần; như vậy khi bản trước đã bị rút (Đ36) | Bật lên chạy tiếp bản mới, không lần nào bị tính, không lúc nào mất bộ nhận diện | `agent-sim` |
| 120 | Bỏ bản 3, rồi phát hành lại nó. Một Máy đang chạy bản 3 nối suốt, một Máy tắt từ trước lúc bỏ, một Máy đã rời. Sau đó bản 4 ra và chết ba lần ở cả ba | Máy đầu nâng dấu, không nạp lại, không bị ghi là "đã bị rút"; hai Máy kia nạp được. Cả ba tự về được bản 3 | Tích hợp, `agent-sim` |
| 121 | Chết hai lần, chạy yên 7 giờ, chết lần nữa; chạy yên 8 giờ gồm ba quãng cách nhau bởi dừng sạch, rồi chết ba lần; Máy ngủ 10 giờ; đồng hồ của Máy nhảy một ngày (Đ22) | `CRASH`; không tính lần nào; giờ ngủ không được cộng; không khác | `agent-sim` |
| 122 | Lỗi được cho qua, nạp được, rồi xin nạp lại và hỏng đúng lý do cũ; như vậy với chết lặng (Đ33) | Bị giữ lần nữa ở cả hai; báo lại mỗi phút thì giờ lỗi không đổi | Tích hợp |
| 123 | Nội dung mới tới giữa lúc nạp: giao bản khác; rút bản đang nạp; bỏ rồi phát hành lại đúng bản đang nạp. Sau đó không có tin nào nữa | Nạp xong thì xét lại ngay: lên bản khác; rời; ở lại, không rời rồi nạp lại | `agent-sim` |
| 124 | Máy thử tốt duy nhất bị gỡ ngay trước lúc hết giờ thử (Đ43) | Không ra. Máy đó chỉ bị đánh dấu mất mà vẫn báo về thì vẫn tính | Tích hợp |
| 125 | Đồng hồ PostgreSQL nhảy tới 40 giờ rồi về ngay giữa hai lượt quét, đúng lúc có Máy xin nạp và báo đã nạp; `Status` ghi lúc đó nằm chờ trong Redpanda tới khi hết giờ thử, lúc Máy đã chết | Mốc nào ở tương lai cũng được kéo về; Máy đã chết không trông như vừa báo; đồng hồ thử chờ một tin thật | Tích hợp |
| 126 | Quên `command restored`: Máy thử đã nhận lệnh rút mà chưa làm theo; Máy báo lỗi mang dấu mới hơn database | Giữ `restored` nhờ `seen_mark`; lỗi được ghi theo dấu đang có và giữ bản lại; dấu cấp kế tiếp lớn hơn mọi dấu Máy từng thấy | Tích hợp |
| 127 | Bấm Quay lại khi Máy đầy đĩa, khi gói đích không còn trên Gateway, khi Máy nhận lệnh rồi mất mạng ngay (Đ40) | Về bản trước trên đĩa trong một phút ở cả ba | `agent-sim` |
| 128 | Bỏ bản 3 rồi bấm thử lại, khi một Máy đang chạy nó mất mạng; Máy nối lại, tin ghi lúc mất mạng tới trước | Đồng hồ thử chưa chạy vì tin đó; chạy khi Máy báo với dấu mới | Tích hợp |
| 129 | Mười Máy thử nạp bản mới, ba giờ sau cả mười sập **một lần**, tự bật lại sau ba phút và báo về đều. Hết giờ thử; 24 giờ nữa; bấm Cho đi tiếp; rồi chạy yên đủ 8 giờ. Như vậy khi chỉ công cụ quét chết (Đ44) | Không ra; giữ `silent`; vẫn chưa ra, số lần chết còn nguyên; ra. `Status` đầu tiên sau khi bật lại đã mang `crashes` | Tích hợp, `agent-sim` (`crash_once`) |
| 130 | Bản tốt, 4 trên 10 Máy thử bị cắt điện một lần lúc đang thử; như vậy với 1 trên 10 | Ra, muộn hơn, khi đủ Máy đã chạy yên 8 giờ; ra đúng giờ | Tích hợp |
| 131 | Chín trên mười Máy thử chết 29, 23, 6 và 4 phút trước khi hết giờ thử. Máy rời nhóm thử lúc còn tốt, rồi mới im (Đ32) | Ba ca đầu không ra; ca 4 phút thì ra (chỗ hở đã ghi ở mục 26.4). Máy đã rời nhóm vẫn thành chưa ổn sau 5 phút | Tích hợp |
| 132 | Chín Máy thử chết lúc đang nạp, sao lưu, khôi phục, `command restored`, bấm Cho đi tiếp. Như vậy khi chín Máy đó từng báo lỗi và đã được cho qua trước khi chết lặng (Đ45) | Chín Máy vẫn là chưa ổn, số trên trang không về 0; không ra ở cả hai | Tích hợp, `lab-restore` |
| 133 | Gập máy 8 giờ giữa lúc công cụ quét đang nạp; gập máy ngay sau khi được phép, chưa kịp nạp | Mở ra thì nạp nốt, không báo `ENGINE`; hỏi lại server trước khi nạp | `agent-sim` |
| 134 | Ba lần tắt máy bình thường mà công cụ quét bị dừng trước Agent vài giây; mất điện đúng lúc giữa hai lần ghi sổ khi khởi động; Agent mới đang chạy thử chết hai lần rồi bộ khởi động về ngăn cũ (mục 24.4) | Không tính lần nào; tính đúng một lần; không tính vào sổ bộ nhận diện | `agent-sim` |
| 135 | Quên `command restored`: bảng dựng lại từ bản đổ, trong cùng cụm và ở cụm khác mà số của bảng trùng; hai tiến trình khởi động cùng lúc; khởi động lại lần nữa; đã chạy lệnh rồi mới khởi động; vừa nâng cấp lên bản có mục này; chép ổ đĩa (Đ46) | Bản đang thử bị giữ, bản đang phát hành tạm dừng, đúng một cảnh báo ở hai ca đầu; một lần; không làm lại; không làm gì; không làm gì; không nhận ra (giới hạn) | Tích hợp, `lab-restore` |
| 136 | Đĩa hết sạch chỗ, tới từng byte, đúng lúc nhận lệnh rút bản đang chạy (mục 24.1) | Xoá tệp chừa chỗ, ghi được sổ, về bản trước; có chỗ lại thì tệp đó được tạo lại | `agent-sim` |
| 137 | Bấm Chạy tiếp một bản đang bị giữ, kể cả khi nó vừa bị giữ vừa bị tạm dừng; bấm Cho đi tiếp một bản chỉ bị tạm dừng | `RELEASE_ENDED` ở cả hai, không dòng nào đổi | Tích hợp |
| 138 | Bản đang chạy bị rút, bản trước trên đĩa **cũng** bị rút, bản được giao từng làm Máy này chết ba lần | `no_usable` là `true`, server cho thử lại 24 giờ một lần; không bị từ chối mãi | Tích hợp, `agent-sim` |
| 139 | Ba Máy thử: hai Máy hỏng lúc mất mạng rồi cùng nối lại, một lượt quét chen vào giữa tin tốt cũ và tin báo hỏng của chúng; Máy thứ ba báo đều. Như vậy khi hai Máy đó không hỏng gì | Không ra, rồi giữ `load_failed`; ra đúng 10 phút sau khi nối lại | Tích hợp |
| 140 | Bộ nhận diện làm Agent chết 90 giây sau mỗi lần bật, có lịch nâng cấp Agent ở giữa; bản Agent mới chết ba lần lúc chạy thử trong khi bộ nhận diện chưa tin được; bản Agent mới được chốt rồi Máy chết | Nâng cấp đợi tới khi bộ nhận diện bị bỏ và bản trước chạy yên; về ngăn cũ mà sổ bộ nhận diện không tính lần nào; tính cho bộ nhận diện | `agent-sim` |

## 37. Tài liệu sửa sau khi duyệt

Đã sửa ngày 30/12/2026, trừ các dòng ghi "cùng mã" và dòng Kế hoạch.

| Tài liệu | Mục |
| --- | --- |
| [04.3](../03-kien-truc-backend.md) | v1.59. 9.6: bước 3 (Q39 và các lý do giữ khác, Cho đi tiếp, Bỏ), bước 4 và 6–7 (xin phép trước khi nạp, hạn nạp, giữ hai bản), bước 8 (báo trong `Status`), bước 9 mới cho lệnh rút, đoạn về khôi phục database. 11.3: dòng Phát hành bộ nhận diện. 12.2: thời hạn giữ. 12.3: hai tin mới. 16: việc cần làm sau khôi phục. 18: dòng 06.20, và câu "Chưa viết" |
| Tài liệu này | Đầu trang; mục 1 "Ngoài phần này"; mục 8.1 gạch đầu dòng thứ ba và cuối; mục 14 thứ tự nâng cấp; mục 16 |
| [06.1](01-giao-tiep-agent-server.md) | Dòng Thay đổi; đoạn "Nhịp `Status`": Agent phải gửi mỗi phút, và `Hello.content_version` không dùng. Khối `uplink.proto`, gồm chú thích của trường đó: cùng mã |
| [LLD 9.3](09-03-gui-xuong-agent.md) | Mục 10.3 bước 4: việc thêm của `command restored` |
| [06.11](11-dang-ky-agent.md) | Khối `agent_management.proto` và `agent_administration.proto`, cùng mã |
| [06.21](21-nang-cap-agent.md) | Mục 4.3: câu "Bộ nhận diện sau này vào danh sách thứ nhất"; mục 8.3 bước 4: không khởi động lại khi sổ bộ nhận diện còn "lần nạp đang làm" hoặc bản đang chạy chưa tin được mà chưa chạy yên đủ 10 phút; mục 8.1: bộ nhận diện và sổ của nó cũng nằm ngoài hai ngăn; mục 8.4: bộ khởi động và phần này giữ hai sổ riêng, không dùng chung dấu dừng nào |
| [06.19](19-alert-management.md) | Hai loại cảnh báo mới, cùng mã |
| [06.23](23-danh-tinh-va-quan-tri.md) | Các tuyến ở mục 25.3, tên hành động kiểm toán, cùng mã |
| [ADR 0023](../adr/0023-hoi-truoc-khi-nap-bo-nhan-dien.md) | Đổi sang accepted |
| [Kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md) | Cột "Ghi ở" của Q4, Q6, Q21, Q22, Q28, Q31, Q33, Q39: **chưa sửa**, vì ticket 11 và 12 có thể đang sửa cùng bảng. Sửa lúc gộp vào `phase6/dot-1` |
| `GLOSSARY.md` | Thêm **Lệnh rút**, **Bị giữ lại**, **Bản bị rút**. **Nhóm thử**: thêm "không phải nhóm gốc" |
| README của thư mục | Dòng 06.20 |
| `scripts/proto-sync.sh`, `AGENTS.md`, `scripts/lab-restore.sh` | Cùng mã |

## 38. Thứ tự làm

| [Ticket](../../.scratch/phase-6-cap-nhat-bao-cao/issues/) | Phần | Ca kiểm thử |
| --- | --- | --- |
| 16 | Migration; mục policy 6; Phát hành (chưa có nhóm thử nên ra thẳng) và Phát hành ngay; Agent tải, xin nạp, báo trong `Status`; trạng thái từng Máy; câu trả lời cho Update Service; phần bảng của trang | 31–34, 40 (đúng bản trước), 53, 54, 60 (`RELEASE_NOT_NEWER`), 63–68, 71–73 (phần có), 76, 77, 83, 86, 87, 92, 94 (nâng cấp Agent), 99 (bản trong kho), 104, 105, 106 (Agent), 108–111, 115, 116, 119, 121, 123, 127, 133, 134, 136, 138 |
| 17 | Chọn nhóm thử, đồng hồ thử, điều kiện để tự ra (mục 26.4, gồm Q39), lượt quét, `ROLLOUT_CHANGED`, xoá nhóm | 35–42, 48 (chưa ra), 49–52, 71, 72, 79, 82, 84, 89, 91 (trang), 93, 95, 99 (chính bản đang thử), 111 (nhóm thử), 113, 117 (chưa ra), 124, 125, 128, 129–131, 139 (chưa ra) |
| 18 | Giữ lại, gồm `silent` sau 24 giờ (Q39), đếm tệp từ hai nguồn, Cho đi tiếp, Bỏ, hai loại cảnh báo, dọn | 43–48, 57, 58, 69, 70, 74, 75, 78 (bị giữ), 79, 82, 84 (bị giữ), 81, 85, 88, 90 (Bỏ), 96, 97, 99 (đang bị giữ), 100, 101, 106 (Cho đi tiếp), 114 (Bỏ), 117 (cho qua), 118, 122, 129 (bị giữ, Cho đi tiếp), 137, 139 (bị giữ) |
| 19 | Tạm dừng, Chạy tiếp, Quay lại, `command restored`, phát hành lại bản lỗi | 47 (tạm dừng), 55, 56, 59–62, 78 (quay lại), 80, 90, 91 (khôi phục), 94 (rời nhiều bản), 98, 99 (Tạm dừng, Chạy tiếp), 102, 103, 107, 111 (Quay lại), 112, 114 (Quay lại), 120, 126, 132, 135 |
| 35 | Nâng cấp và khôi phục ở lab | 61, 66, 102, 126, 132, 135 |

Ticket 16 đã phải viết `withdrawals` và **cả bảng ở mục 24.2** ở cả hai đầu, dù danh sách còn rỗng tới ticket 18: Agent bản đầu tiên không hiểu lệnh rút thì về sau không sửa được từ server. `crashes`, dấu dừng và tệp chừa chỗ (mục 24.1, 24.4) cũng thuộc ticket 16, dù ticket 17 mới là bên đầu tiên đọc `crashes`. `agent-sim` thử các dòng 4 và 6 bằng nội dung dựng sẵn. Ticket 18 và 19 cùng sinh lệnh rút (câu Bỏ, câu Quay lại), nên làm lần lượt. Trước ticket 18 chưa có lý do giữ nào ngoài việc không đủ điều kiện để ra: ticket 17 để bản đứng chờ, trang nói đang chờ bao nhiêu Máy, và nút Phát hành ngay là đường đi tiếp.

## 39. Việc còn mở

| # | Việc | Căn cứ | Ai quyết | Khi nào |
| --- | --- | --- | --- | --- |
| 5 | **Đã chốt** (người dùng, 30/12/2026, Q39): Máy thử im lặng sau khi báo đã nạp thì bản đó không tự ra mọi Máy; đợi thêm tối đa 24 giờ rồi giữ lại và báo (mục 20.3, 26.4) | Q21 chỉ có ba lý do giữ | Người dùng | Đã chốt |
| 6 | Có tự ngừng một bản **sau khi** đã ra mọi Máy không, khi nhiều Máy báo lỗi. Hiện không: người trực thấy số lỗi trên trang | Q20 chỉ nói phần mềm Agent | Người dùng | Khi có số liệu thật |
| 7 | Đối chiếu mục 24 với EDR Agent Windows: công cụ quét có giữ được bản cũ trong lúc nạp bản mới không, có biết lỗi là do bộ nhận diện không, có ghi được số lần chết vào sổ **trước** khi mở công cụ quét lúc khởi động không, có đo được giờ chạy yên và hạn nạp bằng đồng hồ không tính lúc ngủ không, có nhận được báo trước khi tắt máy để ghi dấu dừng trước khi công cụ quét bị dừng không (mục 24.4), nạp bản lớn nhất trên Máy yếu nhất có xong trong 10 phút không | Agent thật chưa có trong repo | Người dùng | Việc 7.4 |
| 8 | Phát hành mỗi ngày thì mốc 3 ngày dời mỗi ngày (mục 28). **Đã chốt** (người dùng, 30/12/2026, Q45; 02/01/2027, Q47): đếm từ lúc Máy bắt đầu đi sau, không dời theo bản mới, đứng lại lúc tạm dừng ([LLD 9.14 mục 3.5](09-14-dashboard-va-so-lieu-theo-ngay.md#35-máy-nợ-gì-từ-lúc-nào)) | Q24 | Ticket 25 | LLD dashboard |
| 9 | Nhận ra hai kiểu khôi phục mà mục 27.3 còn bỏ sót khi quên `command restored`. Khôi phục theo thời điểm: timeline của PostgreSQL đổi. Chép ổ đĩa: từ 3 Máy trở lên **ngoài** nhóm thử báo `seen_mark` lớn hơn mọi dấu đã cấp; đòi nhiều Máy để một Máy bị chiếm quyền không tự chặn được mọi lần phát hành | Review vòng 4 đề xuất, chưa thử. Đ46 đã lo kiểu hay gặp nhất | Ticket 35 | Lúc làm phần khôi phục ở lab |
| 10 | Cho phần tự nhận ra khôi phục ở mục 27.3 lo luôn các lệnh đang chờ (LLD 9.7) và khoá nâng cấp Agent (Q37). Hiện hai phần đó vẫn cần người chạy lệnh | Đ46 | Ticket 35 | Như trên |
| 11 | Một bên đọc tuần tự của `Status` bận khoảng 65% ở 10.000 Máy sau khi thêm mục `content` (đầu trang, ticket 16). Đề xuất của người viết, chưa chốt: đo lại bằng bài tải, rồi chia partition và chạy nhiều bên đọc trước khi quá 80% | Đo ở ca 76 | Người viết LLD | Bài tải 10.000 Agent |

## 40. Kiểm tra bản nháp

Ngày 30/12/2026. SQL và Protobuf trích thẳng từ tài liệu này, chạy trên container tạm. **Đã qua bốn vòng review độc lập** (22, 15, 9 và 8 dòng), bốn bảng ở cuối mục này. Reviewer vòng 4 không đòi vòng 5: sửa xong thì chạy lại đúng các kịch bản của họ, và phần đó đã làm.

**Dựng database để chạy lại.** Migration 00018 và 00019 cấp quyền cho các role có sẵn, nên phải tạo role trước khi chạy migration đầu tiên. Bằng tài khoản quản trị của container tạm:

```text
CREATE ROLE agent_management_migration LOGIN PASSWORD '<tự đặt>';
CREATE ROLE agent_management_runtime LOGIN PASSWORD '<tự đặt>';
CREATE ROLE agent_management_restore;
CREATE DATABASE <tên> OWNER agent_management_migration;
\c <tên>
GRANT USAGE ON SCHEMA public TO agent_management_runtime, agent_management_restore;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
```

Rồi chạy migration bằng `agent_management_migration`, và chạy các câu của tài liệu này bằng `agent_management_runtime`.

- **Mô hình trạng thái** (Go, viết theo câu chữ của mục 22 tới 27; chưa phải mã thật, không chạy SQL). Hai Máy thử và một Máy ngoài, năm phiên bản, một database có bản sao.
  - **Vì sao vòng 1 còn lọt lỗi.** Mô hình cũ thiếu năm chuyện: Máy chết sau khi đã báo tốt, công cụ quét treo lúc nạp, Windows sập lặp lại, bản mới ra lúc bản đang phát hành bị dừng, và mốc bị giữ nằm ở tương lai. Đã thêm cả năm, cùng với hai người bấm trên trang mở từ trước, sự kiện cách ly kẹt và Máy hay rớt mạng. Chạy trên luật cũ thì mô hình bắt được từng lỗi, rồi mới sửa luật.
  - **Vì sao vòng 2 còn lọt lỗi.** Mô hình bỏ qua sáu chuyện: dấu trong mảnh nội dung và dấu của dòng là hai chỗ riêng; lý do của lỗi; Máy hỏng lại sau khi đã được cho qua; đứt giữa lúc nạp hay trong phút đầu; Máy đăng ký lại; bản trước trên đĩa bị rút lúc Máy tắt. Đã thêm cả sáu, thấy lỗi trên luật cũ, rồi mới sửa luật.
  - **Vì sao vòng 3 còn lọt lỗi.** Hai lý do. Mô hình chưa có: dừng sạch lúc đang nạp, gỡ và cài lại Máy, nội dung mới tới giữa lúc nạp, phát hành lại một bản đã rút, luật 24 giờ, và Quay lại về một bản từng làm Máy chết. Và mỗi lần sửa ở vòng 2 thêm một luật riêng ở phía Agent: hai danh sách bản bị rút, hai định nghĩa lần chết, hai lúc về bản trước. Các luật đó đá nhau ở đúng những chỗ mô hình không đi qua. Vòng 3 vì vậy viết lại phía Agent thành ba bảng (mục 24) trước, rồi mới thêm các tình huống trên vào mô hình.
  - **Vì sao vòng 4 còn lọt lỗi.** Mô hình có Máy chết rồi bật lại, nhưng phần soát chỉ coi Máy chết hẳn là hỏng, nên không thấy bản đã làm cả nhóm sập một lần. Nó dùng một ngưỡng im lặng thô hơn tài liệu, nên không có quãng "không khoẻ, cũng không chưa ổn". Và sau khi khôi phục database thì nó thôi soát điều thứ tư ở mục 20.4. Đã sửa cả ba, thêm chuyện ngủ giữa lúc nạp, công cụ quét bị tắt trước Agent, chết lúc đang nạp, và lượt quét rơi vào giữa hai tin.
  - Mô hình nay soát năm điều ở mục 20.4 ở **mọi** trạng thái đi qua, và soát lại một lần nữa sau khi để yên cho mọi thứ chạy hết hạn.
  - 147 kịch bản viết tay đều đúng. Vét cạn 4.347.649 trạng thái: **mọi chuỗi tới 4 thao tác từ cả 18 điểm xuất phát**. Dài hơn thì không gian không vừa trần bộ nhớ 6 GB, nên chỉ thử ngẫu nhiên: 119.896 chuỗi dài 10–69 thao tác, trong đó 20.252 lần bản đang thử tự ra mọi Máy.
  - Còn đúng một loại vi phạm, là giới hạn đã ghi ở mục 27.3: khôi phục theo cách server không tự nhận ra, quên `command restored`, và chưa Máy thử nào biết quyết định bỏ.
  - 80 lần chạy đối chứng, mỗi lần tắt một luật của thiết kế. Lần nào kịch bản tương ứng cũng sai. Riêng việc kéo một giờ nhận ở tương lai về thì nay có hai luật cùng chặn, phải tắt cả hai mới thấy lỗi. Sáu luật mới của vòng 4 thì vét cạn hoặc chuỗi ngẫu nhiên cũng tự thấy, không cần kịch bản viết sẵn.
  - Chưa có trong mô hình: trần 16 lệnh rút và trần 32 gói (mô hình chỉ có năm phiên bản). SQL thì đã thử trần 16.
- **SQL, PostgreSQL 16.16.** 29 migration đang có của Agent Management (gồm migration ở mục 11.2 và của 06.21), rồi migration của mục 32 và của LLD 9.4 mục 23: lên, hai tệp cuối xuống rồi lên lại, bằng role migration. Mọi câu ở mục 23 và 25 tới 30 chạy bằng role runtime và đạt, gồm 35 bài của câu kết luận ở mục 26.4 và 13 bài của vòng 4. Mọi đường phát hành ở mục 26.5 và 27 chạy đúng các khối của tài liệu, không viết lại trong bài thử. Sau mỗi giao dịch, bài thử so dấu trong mảnh nội dung với cột `mark`. 124 lần chạy đối chứng, mỗi lần bỏ một điều kiện trong câu lệnh: lần nào ca tương ứng cũng đỏ.
- **Bộ thử của reviewer vòng 4** (Agent giả viết theo mục 24, chạy trên SQL trích từ tài liệu này). Bảy kịch bản: sáu kịch bản bản xấu không ra khỏi nhóm thử; bản tốt có 4 trên 10 Máy mất điện một lần thì tự ra khoảng 9 giờ sau giờ thử. Gỡ từng cách sửa thì bản xấu lại tự ra. 219 chuỗi ngẫu nhiên có Máy chết và có khôi phục database, 191 lần tự ra, không vi phạm điều nào ở mục 20.4. Đua thật: 33.318 thao tác, không lỗi, không lệch dấu. Chuỗi ngẫu nhiên của bộ này ít khi tự chạm đúng lỗi 2 và 3, nên hai lỗi đó dựa vào kịch bản viết sẵn và vào mô hình.
- **Kịch bản của reviewer vòng 1 trên câu lệnh cũ:** đúng như báo cáo. Dòng 1, 4 và 6 cho ra mọi Máy; dòng 2 giao lại bản đang bị dừng; dòng 8 từ chối ở lần bật thứ tư; dòng 10 không có dấu quay lại nào. Trên câu lệnh mới thì cả sáu đều đúng.
- **Kịch bản của reviewer vòng 2:** dòng 1, 3, 4, 9 và 11 chạy trên câu lệnh cũ cũng ra đúng lỗi đã báo; nay là ca 99, 101, 102, 107, 109 và đều đạt.
- **Đua:** phát hành với xoá gói, 60 lượt, luôn đúng một bên thắng. Hết giờ thử với 7 lượt quét và 1 người bấm Bỏ, 30 lượt, lượt nào cũng đúng một kết cục. Cho đi tiếp với lỗi mới, 40 lượt: tuỳ lần chạy có 1 tới 21 lượt bấm được, còn lại phải xem lại; không lượt nào cho qua một lỗi chưa hiện.
- **Khoá chéo.** Xin nạp, `Status`, sự kiện cách ly và lượt quét chạy cùng lúc 4 giây, 11.000 tới 38.000 thao tác tuỳ máy đang bận ra sao: không lần nào.
- **10.000 Máy, khoảng 1.000 nhóm, 3.000 Máy thử,** máy đang bận: mã băm nội dung của mọi Máy 19 tới 36 ms; trạng thái của mọi Máy 77 tới 149 ms; kết luận của một lượt quét 16 tới 23 ms; ba con số trên trang 9 tới 13 ms; bắt đầu đồng hồ thử 8 tới 13 ms; nội dung hay giấy phép của một Máy dưới 2 ms. Danh sách lệnh rút khi đã có 5.000 lần phát hành: dưới 15 ms, chỉ chạy khi có người bấm hay bản tự ra.
- **Protobuf.** Các khối ở mục 25 và ở LLD 9.4 mục 21 ghép vào bản chép của `proto/`, sau phần của 06.21 chưa có trong mã: `buf lint`, `buf build` và `buf breaking` so với `b8038ab6` (đã có mã của ticket 10) đều đạt.

**Review vòng 1, từng dòng.** Dòng 1 tới 5 là lỗi chặn.

| Dòng | Lỗi | Sửa ở | Ca |
| --- | --- | --- | --- |
| 1 | Máy thử chết sau khi đã báo tốt vẫn được coi là tốt | 20.3, 26.4 | 79 |
| 2 | Bản mới ra lúc bản đang phát hành bị dừng: Máy được giao lại bản bị dừng | 22, 26.5 (Đ28) | 80 |
| 3 | Đồng hồ chỉnh lùi rồi bấm Cho đi tiếp thì giờ thử ngắn đi | 26.5, 27.4 | 81 |
| 4 | Công cụ quét treo lúc nạp mà Agent vẫn sống | 24.4, 26.4 (Đ22, Đ32) | 82 |
| 5 | Bản làm Windows sập lặp lại không bị đếm | 24.4 (Đ22) | 83 |
| 6 | Tin tốt cũ tới trước tin báo lỗi khi Máy vừa nối lại | 26.2, 26.4 (Đ19) | 84 |
| 7 | Đường sự kiện cách ly kẹt thì bản bắt nhầm vẫn ra | 25.1, 26.2, 26.3 (Đ21) | 85 |
| 8 | Bộ đếm lần xin nạp chặn nhầm Máy có đĩa về trạng thái cũ | 26.1, 26.2 | 86 |
| 9 | Máy tự về đúng bản đã được bảo rời | 24.4 (Đ29) | 87 |
| 10 | Chưa phát hành bản nào thì Máy thử không rời được bản đã bỏ | 23.2, 23.3 | 88 |
| 11 | Nhập nhầm một số phiên bản lớn làm lời nhắc 7 ngày sai mãi | 30 | 69 |
| 12 | Nhóm thử của bản đã ra mọi Máy vẫn không xoá được | 27.1 | 89 |
| 13 | Agent cũ hiện "Chưa biết" thay vì "Agent chưa hỗ trợ" | 25.4 | 92 |
| 14 | Lời người bấm Bỏ đè lý do của Phát hành ngay | 25.2, 27, 32 | 90 |
| 15 | Agent chỉ nhớ một bản đã rời | 24.1 | 94 |
| 16 | "Lần đổi đang dở" xoá sau 1 phút mà cần tới 24 giờ | 24.1, 24.4 | 83, 94 |
| 17 | Dấu và `revision` sau khi khôi phục database | 23.1, 26.2 | 91 |
| 18 | Agent Management bản cũ làm Máy trông như còn chạy bản mới | 25.4, 26.2 | 93 |
| 19 | Bản dừng thử rồi bị vượt qua nằm lại kho mãi | 29 | 98 |
| 20 | Câu về khoá của đường cách ly không đúng với mã; lô bị loại thì mất số đếm | 22, 26.3 | 85 |
| 21 | Đổi nhóm thử không tăng `revision` | 22, 27.1 | 91 |
| 22 | Máy chạy bản đã dừng thử hiện "Cao hơn bản đang phát hành" | 28 | 98 |

Dòng 7 sửa khác cách reviewer gợi ý. Gợi ý là so mốc đọc gần nhất của hai bên đọc. Cách đó không phân biệt được "đường kẹt" với "không có tin nào để đọc": một ngày yên ắng thì bản tốt cũng không ra được. Số Agent tự đếm đi cùng `Status` không có chỗ mù đó.

Lúc sửa vòng 1, mô hình tìm thêm các lỗi mà reviewer chưa nêu. Tất cả đã sửa:

| Lỗi | Sửa ở | Ca |
| --- | --- | --- |
| Máy nạp xong lúc bản đang tạm dừng thì cả quãng tạm dừng được tính là đã thử | 26.4 | 95 |
| Tin nhận trước lần bấm, đọc sau lần bấm, làm đồng hồ thử chạy khi chưa Máy nào chạy bản này | 26.4 | 95 |
| Nút trên trang mở từ trước lúc khôi phục database có hiệu lực lại với một bản khác | 23.1 | 91 |
| Cho đi tiếp cho qua cả lỗi tới sau lúc người bấm xem trang | 26.5 (Đ30) | 97 |
| Lỗi xảy ra lúc mất mạng mang dấu cũ nên bị bỏ qua sau khi có người bấm Chạy tiếp | 26.2 | 96 |
| Máy nạp bản khác trước khi kịp báo lần lỗi | 24.2 (Đ31) | 96 |

**Review vòng 2, từng dòng.** Dòng 1 và 2 là lỗi kẹt.

| Dòng | Lỗi | Sửa ở | Ca |
| --- | --- | --- | --- |
| 1 | Phát hành ngay chính bản đang thử: cột `mark` không đổi theo dấu trong mảnh, nên không Máy nào nạp được nữa | 23.2, 26.5 | 99 |
| 2 | Con số trang gửi kèm Cho đi tiếp không có câu lệnh trong tài liệu | 26.3 (Đ39) | 100 |
| 3 | Máy đã được cho qua rồi hỏng lần mới thì không được tính | 26.1, 26.2 (Đ33) | 101 |
| 4 | Khôi phục database rồi Cho đi tiếp thì cả quãng từ lúc sao lưu được tính là đã thử | 26.4, 27.3 (Đ38) | 102 |
| 5 | Máy tự về đúng bản đã bị rút lúc nó tắt | 23.3, 24.2, 25.1 (Đ35) | 103 |
| 6 | Đứt giữa lúc thay thì chạy tiếp bản mới mà không xin phép lại | 24.1, 24.4, 34 (Đ36) | 104 |
| 7 | Sổ thiếu dấu lớn nhất lúc được phép | 24.1, 24.4 | 105 |
| 8 | Cho đi tiếp làm Máy đã chết ba lần thử lại đúng bản đó | 24.2, 26.1, 26.5, 33 (Đ34) | 106 |
| 9 | Bản đang phát hành bị tạm dừng mà không có bản trước: Máy nhận nội dung rỗng, trạng thái thành `none` | 23.2, 28 | 107 |
| 10 | Đăng ký lại xoá `acted_mark` nên lệnh quay lại cũ có tác dụng lần nữa | 24.1 (Đ37) | 108 |
| 11 | `quarantined` quá lớn làm câu lệnh lỗi và chặn bên đọc | 26.2 | 109 |
| 12 | Nạp hỏng kiểu `ENGINE` không nói trả sổ, chặn nâng cấp Agent | 24.4 | 110 |
| 13 | Hai đường phát hành không có câu lệnh viết sẵn | 26.5, 27 | 111 |
| 14 | Bản trước giữ dấu quay lại cũ | Vòng 2 ghi là giới hạn. **Vòng 3 bỏ được giới hạn này** bằng lệnh rút (23.3) | 112 |
| 15 | Câu "nhóm thử bị xoá thì bị giữ sau 24 giờ" không đúng khi đã có Máy nạp | Chỉnh chữ và ghi giới hạn ở 23.2, 25.4 | 113 |

Ba dòng sửa khác cách reviewer gợi ý:

- **Dòng 3.** Gợi ý là mọi lần hỏng mới đều phải xem lại. Máy đầy đĩa báo `STORAGE` mỗi giờ thì bản tốt bị giữ mỗi giờ, trái Đ18. Vì vậy chỉ tính là mới khi lý do khác, hoặc Máy đã chạy được bản này rồi mới hỏng.
- **Dòng 5.** Gợi ý là đối chiếu `returns`. Sau hai lần phát hành nữa thì `returns` không còn nhắc tới bản đã rút, nên phải gửi thẳng danh sách bản bị rút.
- **Dòng 8.** Gợi ý chọn một trong hai: không thử lại, hoặc nêu số Máy và đòi xác nhận. Bản này làm cả hai, và áp dụng cả cho `no_answer`.

Lúc sửa vòng 2, mô hình tìm thêm hai lỗi, đều đã sửa:

| Lỗi | Sửa ở | Ca |
| --- | --- | --- |
| Máy chết ba lần vì bản 3, nạp tốt bản 2, rồi được giao lại bản 3: nó đã quên và chết thêm ba lần | 24.1, 24.2 | 106 |
| Bản trước trên đĩa bị rút lúc Máy tắt, rồi bản đang chạy ra mọi Máy nên không còn dấu nào: Máy tự về bản đã rút | 23.3, 24.2 | 103 |

**Review vòng 3, từng dòng.** Dòng 1 tới 3 là lỗi chặn duyệt. Cả tám dòng đầu đều có thật: mô hình chạy trên luật cũ ra đúng lỗi, rồi mới sửa.

| Dòng | Lỗi | Sửa ở | Ca |
| --- | --- | --- | --- |
| 1 | Quay lại hay Bỏ không tới được Máy từng chết vì bản đích | 24.2 dòng 4 tới 6 (Đ34, Đ40) | 114, 127 |
| 2 | Tắt máy bình thường ba lần lúc đang nạp thì bị từ chối mãi; câu lệnh thiếu nhánh 24 giờ | 24.1 (`run_id`, Đ41), 24.4, 26.1 (`no_usable`, Đ42) | 115, 116 |
| 3 | Gỡ, cài lại hay chuyển nhóm Máy thử đã chết lặng thì bản xấu tự ra | 26.3, 26.4, 26.5, 33 (Đ39) | 49, 100, 117, 118 |
| 4 | Tắt bình thường trong phút đầu thì về bản trước, dù bản đó đã bị rút | 24.4: khởi động lại thì chạy tiếp bản đang chạy (Đ36 viết lại) | 104, 119 |
| 5 | Bản được phát hành lại vẫn nằm trong danh sách "không được về" | 23.3, 24.2: so theo dấu, và nâng dấu khi được giao đúng bản đang chạy | 120 |
| 6 | Hai mục tả cách đếm lần chết khác nhau; bản đã ổn vẫn bị đếm; đo 24 giờ theo lịch | 24.4: một định nghĩa, 8 giờ chạy yên cộng dồn (Đ22 viết lại) | 121 |
| 7 | Nạp được, xin nạp lại rồi hỏng thì bị coi là lỗi đã cho qua | 26.1, 26.2: cột `ran_since_failure` | 122 |
| 8 | Nội dung đổi giữa lúc nạp không được xét lại | 24.2: xét lại khi có kết quả nạp, và chép nội dung trước mỗi lần xét | 123 |
| 9 | Sáu điểm nhỏ | Bốn điểm sửa: số tệp về 0 khi đăng ký lại (24.1); lỗi mang dấu mới hơn được ghi và cắt dấu (26.2, 27.3); `seen_mark` (25.1, 26.4); lời nhắc Chạy tiếp sau khi khôi phục (27.3, 33, 35). Trần 32 gói không còn lẫn với lệnh rút (24.1). Ba điểm là giới hạn: 16 lệnh rút (23.3), 32 gói, `STORAGE` và `PACKAGE_INVALID` luân phiên (26.2) | 94, 103, 126 |

**Review vòng 4, từng dòng.** Dòng 1 tới 3 là lỗi chặn duyệt, cả ba cho một bản xấu tự ra mọi Máy. Chạy trên SQL cũ ra đúng lỗi, rồi mới sửa.

| Dòng | Lỗi | Sửa ở | Ca |
| --- | --- | --- | --- |
| 1 | Máy thử chết một, hai lần rồi bật lại thì server không biết | 24.4, 25.1, 26.2, 26.4 (Đ44) | 129, 130 |
| 2 | Máy thử chết trong 25 phút cuối giờ thử không được tính là tốt, cũng không là chưa ổn | 26.4 (Đ32) | 131 |
| 3 | `command restored` xoá dòng của chín Máy đã chết lặng | 27.3 (Đ45) | 132 |
| 4 | Gập máy giữa lúc nạp thành lỗi `ENGINE` | 24.4: hạn nạp không tính lúc ngủ (Đ22) | 133 |
| 5 | Windows tắt công cụ quét trước Agent vài giây thì thành một lần chết | 24.4: dấu dừng ghi từ lúc Windows báo sắp tắt | 134 |
| 6 | Câu "chỉ dùng bản cũ thêm ít lâu" sai với Máy mới cài | 24.4: sửa câu, kèm con số reviewer mô phỏng | Không cần |
| 7 | Quên `command restored` có thể tránh được | 27.3 (Đ46): dấu hiệu thứ nhất. Hai dấu hiệu còn lại là việc mở 9 | 135 |
| 8 | Tám chỗ hiểu được hai cách | Bảng dưới | 134, 136, 137, 138 |

| Chỗ hiểu được hai cách | Nay |
| --- | --- |
| `no_usable` ở Protobuf và ở mục 24.4 nói khác nhau | Một định nghĩa: không có bản đang chạy, hoặc bản đó bị rút mà bản trước trên đĩa cũng không dùng được (25.1) |
| Ai xoá dấu dừng sạch | Chỉ Agent ghi và đọc, có bảng nói lúc nào; bộ khởi động của 06.21 không đụng tới (24.4) |
| Hàm thuần thiếu hai việc và một đầu vào | Năm việc, ba đầu vào (24.5) |
| "Hỏng cho tới khi có dấu mới" so thế nào | So `>=` (24.1) |
| `run_id` đổi khi nào | Sau mọi lần chết, của Agent hay của công cụ quét (24.1, 24.4) |
| "Làm được cả khi đĩa đầy" mà vẫn phải ghi sổ | Tệp chừa chỗ 64 KB (24.1) |
| Chạy tiếp dùng chung câu với Cho đi tiếp mà không kiểm đang bị giữ | Điều kiện nằm trong SQL, sai thì `RELEASE_ENDED` (26.5) |
| Ca 114 ở hai ticket | Ticket 18 thử nút Bỏ, ticket 19 thử nút Quay lại (38) |

Hai dòng làm nhiều hơn reviewer gợi ý:

- **Dòng 1.** Cho đi tiếp không xoá số lần chết. Xoá thì một lần bấm biến cả nhóm vừa sập thành nhóm tốt.
- **Dòng 2.** Ngưỡng 5 phút đặt ở câu "từng Máy thử" như gợi ý, và cùng lúc mọi Máy phải báo đều 10 phút mới hết chưa ổn. Chỉ có ngưỡng 5 phút thì còn ca 139.

Lúc sửa vòng 4 tìm thêm hai lỗi mà reviewer chưa nêu, đều đã sửa:

| Lỗi | Sửa ở | Ca |
| --- | --- | --- |
| Hai trên ba Máy hỏng lúc mất mạng rồi cùng nối lại: giữa tin tốt cũ và tin báo hỏng, chúng trông như Máy tốt | 26.4: báo đều 10 phút áp cho mọi Máy, không riêng Máy làm bằng chứng tốt | 139 |
| `Status` không có `content` làm số tệp cách ly thành 100.000, vì `LEAST` của PostgreSQL bỏ qua NULL | 26.2 | 109 |

**Luật đã gộp hay bỏ ở phía Agent.** Trước vòng 3 các luật nằm rải ở ba mục và có chỗ nói khác nhau; nay là một bảng bảy dòng, một định nghĩa lần chết và một bảng sổ mà mỗi mục có đúng một lúc bị xoá.

| Trước | Nay |
| --- | --- |
| `returns` (dấu quay lại của ba bản đang mở), `withdrawn` (danh sách bản bị rút), và sổ "các bản đã rời" | Một danh sách lệnh rút, một phép so cho ba câu hỏi (23.3) |
| Về bản trước khi bản mới chưa chạy đủ 1 phút, kèm cờ "đã ổn" | Bỏ. Khởi động lại thì chạy tiếp bản đang chạy |
| Cửa sổ 24 giờ sau khi nạp để đếm lần chết, đo theo lịch | 8 giờ chạy yên cộng dồn; đủ thì thôi đếm |
| Hai luật thử lại: "không có bản nào thì sau 24 giờ" ở Agent, "`no_answer` thì không bao giờ" ở server | Một luật ở server: gói đã hỏng thì cần `no_usable`, 24 giờ một lần |
| Máy đã rời nhóm hay đã gỡ được miễn xét "chưa ổn" | Bỏ. Mọi Máy đã được phép nạp đều được xét, tới khi có người cho qua |

Lúc sửa vòng 3, mô hình tìm thêm chín lỗi mà reviewer chưa nêu, phần lớn nằm ở chính các luật vừa viết. Đều đã sửa:

| Lỗi | Sửa ở | Ca |
| --- | --- | --- |
| Coi "đã chết ba lần" là một trạng thái thì bản vừa được thử lại, đang chạy tốt, bị đuổi ngay | 24.2: dòng 2 là một sự việc | 87 |
| Tải và xin bản được giao trước, rồi mới tính tới bản trước trên đĩa: Máy đầy đĩa hay mất mạng ở lại bản xấu | 24.2: dòng 4 đứng trên dòng 5 | 127 |
| Chỉ nâng dấu lúc nhận nội dung: nội dung tới khi bản đó còn đang nạp thì nạp xong Máy rời đúng bản đang được giao | 24.2 | 123 |
| Server tự suy ra Máy còn bản dùng được không: sai sau khi khôi phục database | 24.4, 26.1 (Đ42) | 116 |
| Máy đã được cho qua rồi sống lại, rồi chết: không được xét lại | 26.4: `written_off_at` là một mốc, không phải một cờ | 118 |
| Máy tốt duy nhất đã bị gỡ vẫn là bằng chứng tốt | 26.4 (Đ43) | 124 |
| Đồng hồ nhảy, hay database vừa khôi phục: một Máy đã chết từ trước làm đồng hồ thử chạy | 26.4, 27.3, 27.4: xoá `clock_from`, không dời | 102, 125 |
| Giờ nhận ở tương lai kéo về đúng lúc này thì Máy đã chết trông như vừa báo | 26.4 bước 1 | 125 |
| Tin ghi lúc mất mạng, theo lần thử trước, làm đồng hồ của lần thử sau chạy | 26.4 bước 3: so dấu | 128 |

**Chưa thử:** mọi hành vi thật của Agent (mục 24), tải tệp, trang, khôi phục database bằng lệnh thật, từng dịch vụ dừng ở mục 34, và lab. Các ca này ở mục 36. Mốc 10 phút của Q35 lúc review mới là ước lượng; đã đo ngày 30/12/2026 (mục 24.3).
