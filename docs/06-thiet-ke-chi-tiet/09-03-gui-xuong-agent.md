# LLD luồng 9.3 · Gửi xuống Agent

**Trạng thái** Đã duyệt (người dùng, 25/12/2026), đã có mã: phần **lệnh**, mục 1–16, cho Đợt 1 của Phase 4 ([ticket 01](../../.scratch/phase-4-policy-lenh/issues/01-lld-duong-gui-xuong-va-lenh.md)). **Đã duyệt** (người dùng, 25/12/2026), đã có mã: phần [nhóm và policy](#phần-hai--nhóm-và-policy), mục 17–33, cho Đợt 2 ([ticket 13](../../.scratch/phase-4-policy-lenh/issues/13-lld-nhom-va-policy.md)). HLD cha là [04.3 mục 9.3](../03-kien-truc-backend.md). Phiên Agent và luồng gửi lên nằm ở [06.1](01-giao-tiep-agent-server.md); bản này chỉ thêm quy tắc cho luồng kết quả lệnh.

**Thay đổi 25/12/2026** Bản đầu, viết theo Q1–Q13, Q25, Q27, Q29, Q32 của Phase 4 (người dùng, 25/12/2026). Sửa theo: tài liệu này. Chưa sửa theo: các tài liệu ở mục 13, chờ duyệt.

**Thay đổi 25/12/2026** **Đã chốt** (người dùng, 25/12/2026): duyệt LLD này, gồm cả mười điểm Đ1–Đ10 và ba điều nêu dưới bảng ở mục 1.2. Dòng này giải quyết phần "chờ duyệt" của dòng trên. Sửa theo: Trạng thái, mục 1.2, việc mở 1; các tài liệu ở mục 13. Chưa sửa theo: khối Protobuf ở 06.1, 06.4, 06.11, `lab/mtls/uplink.proto`, `buf.yaml` và `scripts/proto-sync.sh`, đổi cùng mã ở ticket 03 và 04; dòng Hiện trạng của 04.3 mục 9.3, ở ticket 12.

**Thay đổi 25/12/2026** Ticket 02 và 03, không đổi quyết định nào ở mục 1; các điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 1. (1) Các khối Protobuf chuyển sang 06.1, 06.4, 06.11; mục 6.1–6.3 giữ bảng tóm tắt và khối `agent_command.proto`. (2) Gửi lại cùng `batch_id` mà đổi thứ tự `agent_ids` thì coi là yêu cầu khác. (3) Agent Gateway tính trần 600 bản ghi cả với lô broker chưa xác nhận, nên số đo bị chặn cũng tăng khi Redpanda dừng. (4) Lọc theo nhóm ngoài phạm vi mà không ghi được kiểm toán thì trả 503, như mở một lệnh. (5) Trang Máy có thêm lý do tắt nút: Máy chưa có Agent hiện hành. Sửa theo: mục 6; 06.1, 06.4, 06.11, 06.23 mục 1.1, `lab/mtls/uplink.proto`, `buf.yaml`, `scripts/proto-sync.sh`. Chưa sửa theo: không có. Dòng này giải quyết phần Protobuf ở "Chưa sửa theo" của dòng trên.

**Thay đổi 25/12/2026** Ticket 04 và 06, không đổi quyết định nào ở mục 1. (1) "Lần quét gần nhất" đọc cả báo cáo do Agent bản cũ gửi, ghi nguồn là "Agent không báo nguồn". (2) Mốc hoạt động liền 1 giờ ở mục 5.3 còn đặt lại khi consumer `agent.cmdresult` phải vào lại group, ví dụ lúc topic bị tạo lại. (3) Số đo `edr_agent_command_ended_total` đếm cả lệnh cũ bị kết thúc lúc tạo lệnh mới. Sửa theo: tài liệu này. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Ticket 05, 07 và 08, không đổi quyết định nào ở mục 1. (1) Danh sách lệnh chỉ tự làm mới khi trang đang hiện lệnh chưa kết thúc, đúng mục 9; muốn thấy lệnh người khác vừa tạo thì bấm **Làm mới**. (2) "Của tôi" ghi tên đăng nhập lên địa chỉ, nên gửi địa chỉ cho người khác vẫn ra đúng các lệnh đó; phiên đăng nhập trả thêm `username` (06.23 mục 3). Sửa theo: mục 9. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Ticket 09, 10 và 11, không đổi quyết định nào ở mục 1. (1) Trang Máy giữ Máy đã chọn cả khi đổi bộ lọc, để gom Máy từ nhiều lần tìm. (2) `keep` chỉ in và ghi kiểm toán lệnh còn hạn; lệnh quá hạn thì bộ dọn kết thúc như thường. `cancel` tính cả lệnh quá hạn. (3) Bước đọc thử tệp và so tên database áp cho cả bản sao của Alert Management; cách nạp của Alert Management giữ nguyên. Sửa theo: mục 9, 10.3. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Sau review cả đợt (ticket 12), không đổi quyết định nào ở mục 1; các điểm dưới đây là đề xuất của người viết, chờ người dùng xem ở PR Đợt 1. (1) Agent gửi kết quả lệnh trước lô telemetry kế tiếp. (2) Mốc hoạt động liền 1 giờ đặt lại cả khi broker không trả lời lúc topic yên, và khi kết quả không áp được. (3) Huỷ một lệnh hệ thống vừa tự huỷ cũng trả thành công. (4) Hạn chứng chỉ lúc tạo lệnh so bằng đồng hồ PostgreSQL, như lúc kiểm phiên. (5) Nạp bản sao chỉ `COMMIT` khi `pg_restore` đọc xong tệp. Sửa theo: mục 5.3, 5.4, 7, 10.3, 12, 16. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Thêm phần nhóm và policy (ticket 13), viết theo Q3–Q5, Q8, Q14–Q19, Q25, Q27, Q31, Q32 của Phase 4 (người dùng, 25/12/2026). Chín điểm Đ11–Đ19 là đề xuất của người viết, chưa chốt. Sửa theo: mục 17–33. Chưa sửa theo: các tài liệu ở mục 30, chờ duyệt.

**Thay đổi 25/12/2026** **Đã chốt** (người dùng, 25/12/2026): duyệt phần nhóm và policy, gồm chín điểm Đ11–Đ19 và bốn điều nêu dưới bảng ở mục 17.2. Dòng này giải quyết phần "chưa chốt" của dòng trên. Sửa theo: Trạng thái, mục 17.2, việc mở 4; các tài liệu ở mục 30. Chưa sửa theo: các khối Protobuf và `scripts/proto-sync.sh`, đổi cùng mã ở ticket 14 và 16; dòng Hiện trạng của 04.3 mục 9.3, ở ticket 25.

**Thay đổi 26/12/2026** Ticket 14, 15, 19, 20 và 21, phần trang Nhóm của Console, không đổi quyết định nào ở mục 17; các điểm dưới đây là đề xuất của người viết, chờ người dùng xem ở PR Đợt 2. (1) Ở nhóm gốc, lựa chọn đầu của phần sửa lịch ghi "Chưa đặt lịch" thay cho "Kế thừa nhóm cha"; không có nó thì đặt lịch rồi không bỏ được. (2) **Xem bản mới** thay phần đang nhập bằng bản mới, và trang nói trước điều đó. Bấm lưu lại sau khi mất câu trả lời mà bản mới đúng bằng phần đang nhập thì trang báo đã có nội dung đó, không hỏi. (3) `GROUP_NOT_EMPTY` mang ba con số ở ngay thân lỗi, dạng số. (4) Trang Nhóm tự hỏi lại cả policy mỗi 30 giây, nên thấy thay đổi của người khác trước khi bấm lưu. (5) Administrator không thấy nhóm gốc là người giới hạn nhóm, nên không có nút sửa. Sửa theo: mục 23.3, 26. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Phần server của ticket 16 và 18, không đổi quyết định nào ở mục 17; các điểm dưới đây là đề xuất của người viết, chờ người dùng xem ở PR Đợt 2. (1) Trần 1.000 thông báo tính theo lượt phát: các lần lưu dồn dập gộp thành một lượt, Agent vừa chuyển nhóm được báo trước. (2) `edr_agent_policy_reports_skipped_total` có thêm lý do quá 16 phần tử. (3) `edr_agent_policy_apply_seconds` chỉ đo từ `PolicyReport`, không từ `Hello`: lúc mở phiên thì mốc muộn nhất chính là giờ mở phiên nên luôn ra gần 0. (4) Trang Máy chỉ hiện lý do và lời giải thích khi trạng thái là Lỗi. (5) Báo cáo có `update_seq` cũ bị bỏ mà không tính vào trần 60 lần. Sửa theo: mục 19, 21, 23.1, 28. Chưa sửa theo: dòng Hiện trạng của 04.3 mục 9.3, ở ticket 25.

**Thay đổi 26/12/2026** Ticket 23, phía server, không đổi quyết định nào ở mục 17; các điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 2. (1) Chọn một nhóm ngoài phạm vi ở `ResolveGroupFilter` ghi dòng `agent_group.read` thất bại; không ghi được kiểm toán thì 503, như lọc lệnh. (2) Nhóm không còn trong database (mất sau khi khôi phục) thì bung ra đúng ID đó, không ra danh sách rỗng, vì rỗng nghĩa là không lọc. (3) `GET /alerts/summary` nhận thêm `group_id`, để số đếm đầu trang khớp danh sách đang lọc. Xuất cảnh báo không có bộ lọc: tuyến đó nhận đúng các cảnh báo người dùng đã chọn. (4) Chọn nhóm ngoài phạm vi ở trang Cảnh báo trả 403; trước đó là trang rỗng. (5) Sửa một câu sai ở mục 27.2: Agent Management dừng thì tìm sự kiện dừng cả khi không lọc theo nhóm, vì lượt tìm nào cũng phải hỏi phạm vi bị chặn sau khôi phục. Sửa theo: mục 23.3, 25, 27.2; 06.19 mục 4, 6.2, 9.2, 12; LLD 9.9 mục 5.4, 8.2, 10. Chưa sửa theo: OpenAPI nháp, thêm `group_id` cho `GET /alerts/summary`.

**Thay đổi 26/12/2026** Ticket 22 và phần đăng ký của ticket 21, không đổi quyết định nào ở mục 17; các điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 2. (1) Token của nhóm đã xoá là `TOKEN_INVALID` kể cả khi token cũng hết hạn, vì nhóm được kiểm trước hạn. Sửa theo: mục 20.2. (2) Duyệt cài lại mà vừa lệch nhóm vừa hỏng token thì báo lỗi token, không báo lệch nhóm. Sửa theo: mục 22.4. (3) Kiểm toán `machine.move` có loại đối tượng `machine` và ID là Machine ID; sai vai trò hoặc nhóm đích ngoài phạm vi thì thêm dòng thất bại `FORBIDDEN`. Sửa theo: mục 25. (4) Thân `POST /machines/move` tối đa 64 KiB. Sửa theo: mục 23.3. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Ticket 16, 17, 18, 22 và 23, phần trang Máy, Lệnh, Cảnh báo, Sự kiện và Token đăng ký; không đổi quyết định nào ở mục 17. Các điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 2. (1) Trang Máy đưa nhóm, trạng thái policy và "Chỉ Máy chậm" lên địa chỉ để trang Nhóm dẫn sang được; ô tìm, kết nối và vòng đời vẫn không lên địa chỉ. (2) Chưa đọc được lịch của nhóm đích thì chưa cho chuyển Máy. Chuyển xong thì bỏ dấu chọn, trừ Máy vừa bị người khác chuyển. (3) Ngăn chi tiết Máy tính nhịp 3 giây từ lúc trang thấy Máy online đang chờ, vì trang không biết ai lưu policy lúc nào. (4) Máy chủ dùng chung một mã 503, nên trang Cảnh báo và Sự kiện tự đọc lại cây nhóm để biết có đúng là không bung được cây không. (5) Hai nhóm đã xoá trùng tên thì ô chọn nhóm ghi thêm ngày xoá. (6) Form cấp token không chọn sẵn nhóm nào, vì lựa chọn đầu tiên là nhóm gốc. (7) Lưu truy vấn khi đang lọc theo nhóm thì hộp thoại nói bộ lọc nhóm không được lưu cùng. Sửa theo: mục 26, 27.2. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Phần server của ticket 14, 15, 19, 20 và 21, không đổi quyết định nào ở mục 17; các điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 2. (1) Đổi tên thành đúng tên đang có, hoặc dời tới đúng chỗ đang nằm, thì thành công mà không ghi gì. Sửa theo: mục 22.1, 22.2. (2) Thân của ba tuyến đổi tên, dời, xoá, và ba con số của `GROUP_NOT_EMPTY` nằm ngay ở thân lỗi. Thiếu `value` hay `locked` khi lưu là 400, không được hiểu thành bỏ lịch. Sửa theo: mục 23.3, [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). (3) Tên các trường của `details`; xem nhóm ngoài phạm vi ghi là `agent_policy.read`, và không ghi được dấu thì trả 503 như khi mở một lệnh; xem trước mà bị từ chối cũng không ghi kiểm toán. Sửa theo: mục 25. (4) Số phiên bản mới lớn hơn cả bản nhóm đang trỏ tới, để nhóm khôi phục sau khi lịch sử đã xoá theo hạn không đếm lại từ 1. Câu đọc cây dùng `LEFT JOIN`, vì nhóm thiếu dòng policy đích vẫn phải có mặt để được sửa. Sửa theo: mục 20.3. (5) Bước tự sửa chạy trước khi mở cổng, tối đa 10 giây; lượt xoá lịch sử đầu tiên chạy ngay lúc khởi động. Sửa theo: mục 20.1, 20.2. (6) Bước tự sửa đã thử với mã thật, gồm ca nhóm cha cũng đã xoá và ca kiểm toán hỏng. Sửa theo: mục 33. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Ticket 16, 17 và 24, phần Agent giả lập và lý do chờ của lệnh; không đổi điểm Đ nào. Các điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 2: (1) Lệnh hết hạn hoặc im lặng thì xoá `reason`, để lệnh đang chờ lịch không còn ghi là đang chờ khi đã Không rõ kết quả. (2) Lệnh thôi chờ lịch mà phải chờ một lệnh khác thì Agent báo lại Đã nhận không kèm lý do. (3) Bộ quét báo lỗi thì xử lý như đứng yên 1 giờ: kỳ đó coi là xong, không quét lại, không có báo cáo. (4) Báo cáo của lần quét theo lịch lưu trên đĩa cùng lúc kỳ thành đã xong, nên hàng đợi đầy hay khởi động lại không làm mất. (5) Bài tải coi `Ack` là không xấu hơn khi p95 lúc đổi không vượt mức lớn hơn trong hai mức: 1,2 lần lúc không đổi, hoặc cao hơn 50 ms. Sửa theo: mục 5.2, 5.3, 6.1, 24, 29; `agent_command.proto`; OpenAPI nháp. Chưa sửa theo: không có; trang Lệnh hiện lý do chờ theo phần Console của ticket 17.

**Thay đổi 26/12/2026** Sau review cả đợt (ticket 25), không đổi quyết định nào ở mục 17; các điểm người viết chốt khi sửa, chờ người dùng xem ở PR Đợt 2. (1) Lọc trang Máy theo nhóm ngoài phạm vi cũng ghi một dòng `agent_group.read` thất bại, như ba trang kia. Sửa theo: mục 25. (2) **Tải thêm** ở trang Máy vẫn chạy khi Máy cuối trang vừa bị chuyển nhóm. (3) Khoá một mục ở nhóm lớn ghi cả danh sách trong ba câu thay vì từng nhóm. (4) Lọc theo nhóm cha có thể thiếu vài cảnh báo rất cũ của nhóm con đã xoá. Sửa theo: việc mở 7 (mới). (5) OpenAPI nháp đã có `group_id` ở `GET /alerts/summary`, nên dòng ticket 23 phía server ở trên không còn phần "Chưa sửa theo" nào về OpenAPI. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Sửa lỗi sau review phần Console của Đợt 2, không đổi quyết định nào ở mục 17; các điểm người viết chốt khi sửa, chờ người dùng xem ở PR Đợt 2. (1) Đang sửa dở lịch thì mọi liên kết trong Console đều hỏi trước, kể cả thanh điều hướng, và **Tạo nhóm con** cũng hỏi vì tạo xong là sang nhóm mới. Nút Quay lại của trình duyệt, tải lại và đóng tab thì chưa hỏi: chặn nút Quay lại cần đổi sang data router của React Router. (2) Quay về, đổi tên hoặc dời bị từ chối mà nhóm đã đúng như vừa yêu cầu thì coi là xong, kể cả khi thật ra người khác vừa làm đúng việc đó. Đọc lại lỗi thì trang nói chưa biết, không nói "chưa đổi". (3) Danh sách cảnh báo và mọi phần của trang Máy ngừng tự hỏi lại khi bị từ chối (4xx), vì mỗi lượt lọc nhóm ngoài phạm vi ghi một dòng kiểm toán; bấm **Thử lại** hoặc **Làm mới** thì hỏi lại. (4) Nhịp 3 giây của ngăn chi tiết Máy tính lại từ đầu ở mỗi lần Máy bắt đầu chờ. (5) Trang Token đăng ký ẩn nút **Tạo nhóm** với Administrator giới hạn nhóm. (6) Hai trang Nhóm và Máy dùng chung một bảng icon: "Agent chưa hỗ trợ" là vòng tròn gạch chéo, "chậm" là đồng hồ cát. Sửa theo: mục 26, 27.1. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** **Đã chốt** (người dùng, 26/12/2026): nhớ nhóm đã xoá 460 ngày thay cho 400 (việc mở 7), để lọc theo nhóm cha không thiếu cảnh báo sinh muộn của nhóm con đã xoá. Trần hạn lưu cảnh báo giữ 400 ngày. Đã có mã. Sửa theo: Đ18 ở mục 17.2, mục 23.2, 23.4, 26, 28, việc mở 7; 06.19 mục 6.2 và 12, 06.23 mục 3, LLD 9.9 mục 5.4, kế hoạch (Q3), spec, OpenAPI nháp, ticket 14, 23. Các dòng Thay đổi cũ còn ghi 400 ngày, giữ nguyên làm lịch sử. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.4](09-04-ket-qua-bao-ve-tai-may.md) (Đợt 3 của Phase 4), không đổi quyết định nào của tài liệu này. (1) Đường gửi lệnh và policy có thêm lệnh khôi phục tệp, hai danh sách policy và ngoại lệ tệp. Sửa theo: mục 4.3, 5.4, 20.2, 21; các khối Protobuf đã sửa cùng mã. (2) Bài `policy` của `lab-load` đổi cả lịch quét và một danh sách 500 mục ở mỗi lần. Sửa theo: mục 29. Chưa sửa theo: không có.

**Thay đổi 27/12/2026** **Đã chốt** (người dùng, 27/12/2026), giữ nguyên như mã đang chạy: mọi điểm ở các dòng trên còn ghi "chờ người dùng xem ở PR Đợt 1" hoặc "PR Đợt 2". Đợt 1 là hai dòng: ticket 02 và 03; sau review cả đợt (ticket 12). Đợt 2 là chín dòng ngày 26/12/2026, từ dòng phần trang Nhóm của Console tới dòng sửa lỗi sau review phần Console; riêng điểm (4) của dòng ticket 25 đã được quyết định 460 ngày ở trên thay. Dòng này giải quyết phần "chờ người dùng xem" của các dòng đó. Sửa theo: dòng cùng ngày ở [06.11](11-dang-ky-agent.md) và [06.19](19-alert-management.md), nơi ghi lại ba trong các điểm này. Chưa sửa theo: không có.

**Thay đổi 30/12/2026** Theo [06.21](21-nang-cap-agent.md) (tự duyệt, 30/12/2026; ticket 08 của Phase 6); chưa có mã. (1) Thêm mục policy thứ năm, phiên bản Agent đích. Nó đi qua đường gửi ở mục 22–24 nhưng không tham gia trạng thái policy chung của Máy. (2) Lệnh `command restored` làm thêm ba việc: xoá mọi dấu xác nhận hạ phiên bản, đưa các lần nâng cấp đang dở hay đã xong về "Đang chờ", và bỏ các kết quả nâng cấp cũ khỏi bộ đếm tự ngừng. (3) Chuyển Máy sang nhóm khác thì `group_changed_at` không sớm hơn lần xác nhận hạ của nhóm đích. Sửa theo: phần khôi phục database, bước 4. Chưa sửa theo: khối Protobuf ở mục 23.2 và danh sách mục policy ở mục 21, 22, 24, cùng câu ghi `group_changed_at` khi chuyển Máy, sửa cùng mã của ticket 09 và 14 của Phase 6.

**Thay đổi 30/12/2026** Theo [06.21 mục 10.1](21-nang-cap-agent.md#101-khoá-nâng-cấp-sau-khi-khôi-phục-database) (có khoá: người dùng, 30/12/2026, Q37 của Phase 6; cách làm: tự duyệt, 30/12/2026); chưa có mã. Lệnh `command restored` làm thêm việc thứ tư: khoá mọi việc nâng cấp Agent tới khi Administrator mở. Sửa theo: phần khôi phục database, bước 4. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Ticket 09 của Phase 6, không đổi quyết định nào ở mục 1. (1) Mục phiên bản Agent đích đã có mã: các trường đọc, lưu, quay về, ảnh hưởng và cây nhóm trong `agent_policy.proto`, cùng nội dung gửi xuống ở [06.21 mục 4.2](21-nang-cap-agent.md#42-nội-dung-gửi-xuống). Mục này không tính vào trạng thái policy chung của Máy. Sửa theo: mục 21, 23.2; dòng này giải quyết phần "khối Protobuf ở mục 23.2 và danh sách mục policy ở mục 21, 22, 24" của dòng cùng ngày ở trên, trừ `confirm_downgrade`. Chưa sửa theo: `confirm_downgrade` ở mục 23.2 và câu ghi `group_changed_at` khi chuyển Máy, ở ticket 14 của Phase 6.

**Thay đổi 30/12/2026** Theo [06.20 mục 27.3](20-update-service.md#273-khôi-phục-database) và [LLD 9.4 mục 20](09-04-ket-qua-bao-ve-tai-may.md#20-cộng-dồn-15-phút) (tự duyệt, 30/12/2026; ticket 15 của Phase 6); chưa có mã. `command restored` làm thêm hai việc: giữ và tạm dừng việc phát hành bộ nhận diện, và quên các lần tắt lớp bảo vệ chưa cảnh báo. Sửa theo: mục 10.3 bước 4. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Ticket 14 của Phase 6, không đổi quyết định nào ở mục 1. (1) Đã có mã xác nhận hạ phiên bản: hai trường mới của lưu và quay về policy, và `group_changed_at` không sớm hơn lần xác nhận của nhóm đích. Sửa theo: mục 22.4, 23.2; dòng này giải quyết phần "Chưa sửa theo" của dòng ticket 09 cùng ngày ở trên. Chưa sửa theo: không.

**Thay đổi 02/01/2027** Theo [LLD 9.14](09-14-dashboard-va-so-lieu-theo-ngay.md) đã duyệt (tự duyệt, 02/01/2027). (1) Khôi phục database thì bỏ hết mốc "bắt đầu đi sau" của mọi Máy. (2) `ReportPolicy` và `OpenSession` xoá mốc của món Máy vừa đi kịp; tiêu chí policy có phép nối riêng. (3) Trang Cảnh báo sẽ bung cây nhóm bằng bản chép ở Alert Management, để không hỏng theo Agent Management. Chuyển nhóm không đổi gì (Q48, người dùng, 02/01/2027). Sửa theo: mục 10.3, 21, 23.4. Chưa sửa theo: không có; phần mã thuộc ticket 26 và 28.

## 1. Mục tiêu và ranh giới

SOC Analyst bấm **Quét ngay** trên Console, Agent quét đúng một lần, và lệnh luôn dừng ở một kết quả đọc hiểu được. LLD này thêm:

| Phần | Người dùng làm được gì | Mục |
| --- | --- | --- |
| Đường gửi xuống | Lệnh tới Agent đang online trong vài giây, tới Agent đang tắt khi nó bật lại | 3 |
| Vòng đời lệnh | Theo dõi mười trạng thái, huỷ lệnh chưa gửi | 5 |
| Kết quả | Thấy số tệp đã quét, số phát hiện, giờ bắt đầu và giờ xong | 6.1, 6.4 |
| Trang Lệnh | Tìm lại mọi lệnh, theo dõi cả đợt 100 Máy | 9 |

Phần dễ sai nhất là **đúng một lần quét** khi mạng, Agent hay server dừng giữa chừng. Cách làm: server gửi lại thoải mái, còn Agent bỏ trùng theo mã lệnh đã ghi xuống đĩa.

Không có container mới. Có một topic mới là `agent.cmdresult`, đã có chỗ ở 04.3 mục 12.1. Ngoài phạm vi: nhóm, policy và lịch quét (Đợt 2), lệnh khôi phục tệp cách ly (Đợt 3), dừng một lần quét đang chạy (Q12: lệnh đã gửi thì không huỷ được), huỷ cả đợt một lần.

**Để nắm nhanh**, đọc mục 1, 2, 5, 9 và 10. Mục 4 và 6 là SQL và hợp đồng đầy đủ cho người viết mã.

### 1.1 Đã chốt

**Đã chốt** (người dùng, 25/12/2026).

| Q | Quyết định |
| --- | --- |
| 1, 2 | Hai loại lệnh: quét và khôi phục tệp cách ly. Đợt 1 làm lệnh quét |
| 8 | Ba vai trò cùng xem. Administrator và SOC Analyst ra lệnh, huỷ. Read-only nhận 403 |
| 10 | Quét nhanh hoặc quét toàn bộ |
| 11 | Máy hoặc Agent dừng giữa lúc quét thì Bị gián đoạn, không tự chạy lại. Im lặng 24 giờ thì Không rõ kết quả; kết quả tới muộn vẫn được ghi |
| 12 | Chỉ huỷ được lệnh chưa giao cho Gateway. Mỗi bản cài có tối đa một lệnh quét chưa kết thúc; tạo thêm thì trả lệnh đang có |
| 13 | Tối đa 100 Máy một lần, mỗi Máy một lệnh. Có trang Lệnh |
| 25 | Hạn mặc định 24 giờ, chọn được từ 1 giờ tới 7 ngày, tính theo giờ server |
| 27 | Báo cáo quét ghi nguồn là lệnh hay lịch. Lệnh tới khi lịch đang chạy thì chờ |
| 29 | Agent chưa hỗ trợ thì bị từ chối ngay lúc tạo, các Máy khác vẫn có lệnh. Agent kết thúc vòng đời hoặc bị thu hồi thì lệnh đang chờ tự huỷ trong cùng giao dịch |
| 32 | Bấm quét tới lúc Agent online nhận: p95 không quá 5 giây. Mất thông báo: không quá 90 giây |

### 1.2 Các điểm duyệt cùng LLD

**Đã chốt** (người dùng, 25/12/2026) cả mười điểm, vốn là đề xuất của người viết.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ1 | Tên quyền là `commands.read` và `commands.write`, vai trò theo Q8. [06.23 mục 1.2](23-danh-tinh-va-quan-tri.md) đang ghi hai tên này là đề xuất | Đổi tên sau thì phải sửa Identity & Access, API Gateway và Console cùng lúc |
| Đ2 | Không dùng `last_command_seq` trong `Hello`. Agent bỏ trùng theo mã lệnh (mục 6.1). Đây là điểm (a) spec để lại | Dùng số thứ tự thì khôi phục database làm số lùi, và lệnh mới có thể bị Agent bỏ vì "đã qua số này" |
| Đ3 | Số tệp và số phát hiện nằm ngay trong kết quả lệnh. Spec ghi là ghép từ báo cáo quét theo mã lần quét | Hai topic tới lệch nhau nên có lúc lệnh đã Xong mà chưa có số. Mất báo cáo thì số thiếu mãi |
| Đ4 | Agent đã nhận lệnh nhưng quá hạn trước khi kịp quét (Máy tắt, hoặc phải chờ lần quét khác) thì không quét, báo Bị gián đoạn với lý do "Quá hạn trước khi chạy" | Máy bật lại sau ba ngày rồi bất ngờ quét, trái với nhu cầu 17 |
| Đ5 | Lệnh Đã gửi mà chưa có xác nhận: còn hạn thì gửi lại. Quá hạn thì có người tạo lệnh mới là thành Không rõ kết quả ngay; không ai tạo thì thành sau 24 giờ im lặng (mục 5.3). Đổi lại, trong lúc còn hạn thì không huỷ được lệnh này và không tạo được lệnh mới cho Máy đó, tối đa 7 ngày | Đúng chữ của spec: lệnh hạn 7 ngày mất kết nối ngay lúc gửi thì thành Không rõ kết quả sau 24 giờ và không được gửi lại, dù còn hạn 6 ngày |
| Đ6 | Quyền xem và ra lệnh tính theo nhóm **hiện tại của bản cài** nhận lệnh, giống lịch sử bản cài trên trang Máy. Chuyển nhóm thì lệnh cũ đi theo. Cài lại sang nhóm khác thì lệnh của bản cài cũ ở lại nhóm cũ. Đổi lại, người chỉ có nhóm cũ, kể cả người tạo lệnh, không còn xem hay huỷ được lệnh đó. Sự kiện và cảnh báo vẫn giữ nhóm lúc nhận (Q4) | Giữ nhóm lúc tạo lệnh thì sau khi chuyển nhóm, người của nhóm mới không thấy các lệnh trước đó |
| Đ7 | Lệnh giữ 365 ngày rồi xoá, bằng hạn của cảnh báo. Bản ghi kiểm toán giữ theo hạn riêng của nó | Bảng lớn dần không có điểm dừng |
| Đ8 | Hai consumer mới thử lại không giới hạn khi PostgreSQL tạm thời không ghi được. Đây là **ngoại lệ thứ bảy** của `CODING_STANDARDS.md` | Bỏ qua sau vài lần thử thì lệnh đã quét xong lại hiện Không rõ kết quả, còn "Lần quét gần nhất" đứng ở lần cũ |
| Đ9 | Khôi phục database thì lệnh **đã huỷ sau lúc sao lưu sẽ sống lại**. Người chạy khôi phục phải chọn trước: giữ hay huỷ mọi lệnh đang chờ trong bản sao (mục 10.3) | Lệnh đã huỷ được gửi đi mà không ai biết |
| Đ10 | Lệnh Đã nhận hoặc Đang chạy quá **7 ngày** thì thành Không rõ kết quả dù Agent vẫn báo tin. Agent tự dừng và báo Lỗi khi bộ quét đứng yên 1 giờ (mục 5.3, 7). Agent không tự dừng được thì trần 7 ngày chỉ đóng hồ sơ lệnh; lệnh mới vẫn không chạy tới khi Agent khởi động lại (việc mở 2) | Bộ quét treo thì lệnh Đang chạy mãi, Máy đó không quét lại được cho tới khi có người khởi động lại Agent tại chỗ |

**Đã chốt** (người dùng, 25/12/2026) cùng ba điều sau:

- Ai có `commands.write` thì huỷ được lệnh của người khác trong phạm vi của mình (mục 8).
- Kết quả từng Máy có năm loại, thêm "không còn nhận lệnh" so với bốn loại trong spec (mục 4.2).
- Thu hồi hoặc thay bản cài thì lệnh đã gửi, đã nhận hay đang chạy thành Không rõ kết quả ngay, kèm lý do. Spec chỉ nói lệnh Chờ gửi tự huỷ, còn lại chờ 24 giờ (mục 5.4).

## 2. Ví dụ xuyên suốt

Cảnh báo `certutil -urlcache` trên KT-05 lúc 14:32. Người trực `lan` chọn **Quét ngay**, quét nhanh, hạn 24 giờ.

```text
14:35:10.0  Console → API Gateway       POST /commands, một Máy, đợt 7f3a…
14:35:10.1  Agent Management            lưu lệnh c1… Chờ gửi và bản ghi kiểm toán, commit
14:35:10.1  → agent.downlink            "KT-05 có lệnh", không kèm nội dung
14:35:10.2  Agent Gateway → AM          FetchCommands cho đúng phiên của KT-05
14:35:10.2  Agent Management            c1 thành Đã gửi, commit rồi mới trả nội dung
14:35:10.3  Agent trên KT-05            ghi c1 xuống đĩa, báo Đã nhận, bắt đầu quét
14:35:13    Console                     Đang chạy (lượt hỏi lại sau 3 giây)
14:41:52    Agent                       báo Xong: 48.213 tệp, 1 phát hiện
14:42:10    Console                     Xong, kèm liên kết về cảnh báo (lượt hỏi lại 30 giây)
```

Cùng lúc đó Máy KT-09 đang tắt. Lệnh của nó ở Chờ gửi. KT-09 bật lại lúc 09:10 hôm sau, còn hạn, nên nhận lệnh ngay khi mở phiên. Nếu bật lại lúc 15:00 thì lệnh đã Hết hạn từ 14:35 và KT-09 không quét.

## 3. Đường đi của một lệnh

```text
Console ─ REST ─► API Gateway ─ gRPC ─► Agent Management ──► PostgreSQL
                                          │        ▲   ▲
                            agent.downlink│        │   │ agent.cmdresult, agent.scan
                                          ▼        │   │
                                       Agent Gateway ──┘
                                          ▲ │
                         kết quả (luồng 5)│ ▼ frame Command
                                         Agent
```

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | API Gateway | Kiểm phiên và quyền `commands.write`, gọi `CreateScanCommands` |
| 2 | Agent Management | Kiểm lại vai trò và từng Máy, lưu lệnh và kiểm toán trong một giao dịch (mục 4.2) |
| 3 | Agent Management | Sau commit, phát `agent.downlink` loại `COMMAND_PENDING` cho từng Agent. Đây chỉ là gợi ý: phát hỏng thì bước 4 vẫn xảy ra ở lần đối chiếu |
| 4 | Agent Gateway | Có thông báo, hoặc `OpenSession` hay `CheckSessions` trả `commands_waiting`, thì gọi `FetchCommands` cho phiên đó |
| 5 | Agent Management | Kiểm phiên còn hiện hành, chuyển lệnh sang Đã gửi, commit rồi mới trả nội dung |
| 6 | Agent Gateway | Đẩy từng frame `Command`. Không nhớ gì về lệnh |
| 7 | Agent | Ghi mã lệnh xuống đĩa rồi báo Đã nhận, Đang chạy và kết quả trên luồng `STREAM_COMMAND_RESULT` |
| 8 | Agent Gateway | Giữ chỗ, ghi `agent.cmdresult`, chốt mốc, trả `Ack`, đúng như luồng STATUS |
| 9 | Agent Management | Đọc `agent.cmdresult`, cập nhật lệnh (mục 5.2) |

**Lệnh gửi được** là lệnh ở Chờ gửi hoặc Đã gửi, còn hạn, và Agent có khai hỗ trợ loại đó. Ba chỗ dùng đúng một định nghĩa này: `commands_waiting` của `OpenSession`, của `CheckSessions`, và `FetchCommands`. Vì gồm cả Đã gửi nên một frame bị mất được đẩy lại ở lần đối chiếu 60 giây kế tiếp hoặc ở phiên sau, và Gateway không phải nhớ lệnh nào đã đẩy. Agent nhận trùng thì chỉ báo lại trạng thái.

**Trong vòng phiên của Gateway.** Thông báo loại này đánh thức thẳng phiên đang giữ, không gọi `CheckSessions` trước như hai loại cũ. Khi mở phiên, frame `Command` đi sau `HelloResult` và sau bí mật mã gỡ nếu có. Thông báo và kết quả đối chiếu đánh thức vòng `Connect`; chính vòng đó gọi `FetchCommands` (tối đa 5 giây) rồi gửi frame, nên không có hai goroutine cùng ghi một stream. Nhiều thông báo tới dồn thì gộp thành một lần gọi. `FetchCommands` lỗi thì chỉ ghi log và chờ lần đối chiếu sau; phiên và telemetry không bị ảnh hưởng.

Hạn đóng phiên 180 giây vẫn tính từ frame cuối của Agent. Đánh thức để lấy lệnh **không** đặt lại hạn này; `next()` hiện tạo timer mới mỗi lần gọi nên phải sửa theo. Không sửa thì một Agent treo có lệnh Đã gửi sẽ giữ phiên chết tới hết hạn lệnh.

## 4. Dữ liệu

Migration `00024_lenh.sql` của Agent Management. Mọi bảng đều mới, chỉ `agent` thêm một cột có giá trị mặc định cố định nên PostgreSQL không ghi lại bảng.

```sql
-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

ALTER TABLE agent
  -- Số của CommandKind mà Agent khai trong Hello của phiên gần nhất. Rỗng là chưa hỗ trợ lệnh nào.
  -- Lưu cả số server chưa biết, để nâng cấp server xong không phải chờ Agent khai lại.
  ADD COLUMN supported_commands int[] NOT NULL DEFAULT '{}'
    CONSTRAINT agent_supported_commands_size CHECK (cardinality(supported_commands) <= 32);

-- Một dòng cho mỗi yêu cầu tạo lệnh. Khoá chính chặn gửi lặp cùng yêu cầu.
CREATE TABLE agent_command_batch (
  batch_id       uuid PRIMARY KEY, -- Console sinh khi mở hộp thoại, giữ nguyên khi gửi lại.
  created_by     uuid NOT NULL, -- Người dùng, từ phiên Console đã xác thực.
  created_at     timestamptz NOT NULL, -- Giờ Agent Management.
  request_sha256 bytea NOT NULL CHECK (octet_length(request_sha256) = 32), -- Băm nội dung yêu cầu; cùng ID mà khác nội dung thì từ chối.
  results        jsonb NOT NULL DEFAULT '[]' -- Kết quả từng Máy đã trả, để lần gửi lại nhận đúng câu trả lời cũ.
);
CREATE INDEX agent_command_batch_age ON agent_command_batch (created_at); -- Xoá theo hạn lưu.

-- Mỗi dòng là một lệnh cho một bản cài.
CREATE TABLE agent_command (
  command_id        uuid PRIMARY KEY, -- Mã lệnh, cũng là khoá bỏ trùng trên Agent.
  batch_id          uuid NOT NULL, -- Đợt lệnh. Không đặt khoá ngoại để hai lượt xoá theo hạn không phụ thuộc nhau.
  agent_id          uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài nhận lệnh, không đổi.
  kind              text NOT NULL CHECK (kind IN ('scan')), -- Đợt 3 thêm loại khôi phục tệp.
  scan_mode         text NOT NULL CHECK (scan_mode IN ('quick', 'full')), -- Quét nhanh hay toàn bộ.
  alert_id          bytea CHECK (octet_length(alert_id) = 32), -- Cảnh báo đã dẫn tới lệnh; NULL khi tạo từ trang Máy.
  state             text NOT NULL DEFAULT 'pending' CHECK (state IN (
                      'pending', 'sent', 'received', 'running', -- Chưa kết thúc.
                      'succeeded', 'failed', 'interrupted', -- Kết quả thật do Agent báo.
                      'expired', 'cancelled', 'unknown')), -- Server tự kết luận.
  created_at        timestamptz NOT NULL, -- Giờ Agent Management.
  created_by        uuid NOT NULL, -- Người tạo.
  created_by_name   text NOT NULL, -- Tên đăng nhập lúc tạo, để danh sách không phải hỏi Identity & Access.
  agent_online      boolean NOT NULL, -- Agent có đang online lúc tạo không; chỉ dùng cho số đo ở mục 11.
  expires_at        timestamptz NOT NULL, -- Sau giờ này không gửi nữa.
  sent_at           timestamptz, -- Lần đầu giao cho Gateway.
  received_at       timestamptz, -- Server nhận tin đầu tiên của Agent về lệnh; mốc tính trần 7 ngày (Đ10).
  started_at        timestamptz, -- Giờ Agent bắt đầu quét, đã kẹp theo mục 5.2.
  finished_at       timestamptz, -- Giờ Agent quét xong hoặc dừng, đã kẹp.
  last_activity_at  timestamptz NOT NULL, -- Lần gần nhất gửi lệnh hoặc có tin của Agent; lúc tạo bằng created_at. Mốc tính im lặng 24 giờ.
  ended_at          timestamptz, -- Giờ server ghi trạng thái kết thúc.
  scan_id           text CHECK (char_length(scan_id) <= 128), -- Mã lần quét do Agent cấp, để tìm sự kiện của lần quét.
  num_files         bigint CHECK (num_files >= 0), -- Số tệp đã quét; NULL khi Agent không báo.
  num_detections    bigint CHECK (num_detections >= 0), -- Số phát hiện.
  reason            text, -- Mã lý do khi Lỗi, Bị gián đoạn, hoặc khi server kết luận Không rõ kết quả vì thu hồi, thay bản cài, khôi phục.
  detail            text CHECK (char_length(detail) <= 1000), -- Lời giải thích của Agent, đã cắt và bỏ ký tự điều khiển.
  cancel_reason     text CHECK (cancel_reason IN ('user', 'agent_replaced', 'certificate_revoked', 'database_restored')), -- Vì sao bị huỷ.
  cancelled_by      uuid, -- Người huỷ; NULL khi hệ thống tự huỷ.
  cancelled_by_name text, -- Tên đăng nhập của người huỷ.
  CHECK (expires_at > created_at), -- Hạn phải nằm sau lúc tạo.
  CHECK ((state IN ('pending', 'sent', 'received', 'running')) = (ended_at IS NULL)), -- Chưa kết thúc thì chưa có giờ kết thúc.
  CHECK (state <> 'cancelled' OR cancel_reason IS NOT NULL) -- Đã huỷ thì phải có lý do.
);
-- Tối đa một lệnh quét chưa kết thúc cho mỗi bản cài (Q12), kể cả khi mã có lỗi.
CREATE UNIQUE INDEX agent_command_one_open_scan ON agent_command (agent_id)
  WHERE kind = 'scan' AND state IN ('pending', 'sent', 'received', 'running');
CREATE INDEX agent_command_open ON agent_command (state, expires_at)
  WHERE state IN ('pending', 'sent', 'received', 'running'); -- Lượt quét hạn 30 giây một lần chỉ đọc lệnh chưa kết thúc.
CREATE INDEX agent_command_newest ON agent_command (created_at DESC, command_id DESC); -- Trang Lệnh và xoá theo hạn.
CREATE INDEX agent_command_by_agent ON agent_command (agent_id, created_at DESC, command_id DESC); -- Lịch sử lệnh trên trang Máy.
CREATE INDEX agent_command_by_batch ON agent_command (batch_id); -- Trang Lệnh lọc theo đợt vừa tạo.

-- Lần quét gần nhất của mỗi bản cài, lấy từ agent.scan. Gồm cả lần quét của Agent bản cũ và lần quét theo lịch.
CREATE TABLE agent_last_scan (
  agent_id       uuid PRIMARY KEY REFERENCES agent(agent_id), -- Một dòng mỗi bản cài.
  received_at    timestamptz NOT NULL, -- Giờ server giữ chỗ lô, so để biết báo cáo nào mới hơn.
  record_seq     bigint NOT NULL, -- Số bản ghi trên luồng SCAN, phân thứ tự trong cùng một lô.
  finished_at    timestamptz NOT NULL, -- Giờ quét xong theo Máy, kẹp không vượt received_at.
  num_files      bigint NOT NULL, -- Số tệp đã quét.
  num_detections bigint NOT NULL, -- Số phát hiện.
  source         text NOT NULL CHECK (source IN ('unknown', 'command', 'schedule')), -- Agent bản cũ là unknown.
  command_id     uuid -- Lệnh của chính bản cài này đã gây ra lần quét; không có khoá ngoại vì lệnh có thể đã bị xoá theo hạn.
);

GRANT SELECT, INSERT, DELETE ON agent_command, agent_command_batch TO agent_management_runtime;
GRANT UPDATE (state, sent_at, received_at, started_at, finished_at, last_activity_at, ended_at, scan_id,
              num_files, num_detections, reason, detail, cancel_reason, cancelled_by, cancelled_by_name)
  ON agent_command TO agent_management_runtime; -- Người tạo, Máy, loại và hạn không sửa được sau khi tạo.
GRANT UPDATE (results) ON agent_command_batch TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE ON agent_last_scan TO agent_management_runtime;
GRANT UPDATE (supported_commands) ON agent TO agent_management_runtime;

-- +goose Down
DROP TABLE agent_last_scan, agent_command, agent_command_batch; -- Mất lịch sử lệnh.
ALTER TABLE agent DROP COLUMN supported_commands; -- Phiên sau sẽ khai lại.
```

### 4.1 Xoá dữ liệu cũ

Mỗi giờ xoá lệnh **đã kết thúc** và đợt lệnh tạo quá 365 ngày (Đ7), 500 dòng một giao dịch, dùng `FOR UPDATE SKIP LOCKED`. `agent_last_scan` có một dòng mỗi bản cài nên không cần xoá.

### 4.2 Tạo lệnh

Một giao dịch `READ COMMITTED`, theo thứ tự sau. Giờ là đồng hồ của Agent Management, truyền vào làm tham số.

```sql
-- (1) Giữ chỗ yêu cầu. Yêu cầu trùng chạy cùng lúc sẽ chờ ở đây tới khi bên kia commit.
INSERT INTO agent_command_batch (batch_id, created_by, created_at, request_sha256)
VALUES ($1, $2, $3, $4) ON CONFLICT (batch_id) DO NOTHING;

-- (2) Khoá các bản cài theo thứ tự ID, để hai yêu cầu chung vài Máy không khoá chéo nhau.
SELECT agent_id FROM agent WHERE agent_id = ANY($1::uuid[]) ORDER BY agent_id FOR NO KEY UPDATE;

-- (3) Đọc tình trạng sau khi đã giữ khoá. Gộp vào câu (2) thì phần đọc bảng khác dùng ảnh chụp
-- trước lúc chờ khoá, và có thể tạo lệnh cho Agent vừa bị thu hồi.
SELECT a.agent_id, a.machine_id, a.hostname, a.group_id,
       CASE WHEN a.lifecycle NOT IN ('active', 'lost') THEN a.lifecycle::text -- replaced, unenrolled, uninstalled.
            WHEN c.serial_hex IS NULL THEN 'certificate_revoked'
            WHEN c.not_after <= $2 THEN 'certificate_expired'
       END AS ended_reason, -- NULL là còn nhận lệnh được.
       1 = ANY(a.supported_commands) AS supported -- 1 là COMMAND_KIND_SCAN.
FROM agent a
LEFT JOIN agent_certificate c ON c.agent_id = a.agent_id AND c.revoked_at IS NULL -- Nhiều nhất một dòng, nhờ chỉ mục agent_certificate_one_valid.
WHERE a.agent_id = ANY($1::uuid[]);

-- Từ đây $1 chỉ còn các Máy trong phạm vi người gọi, còn nhận lệnh được và có hỗ trợ.
-- Truyền cả danh sách ban đầu thì người gọi đổi được trạng thái lệnh của nhóm khác.

-- (4) Dọn lệnh đã quá hạn mà lượt quét 30 giây chưa tới, và lệnh Đã gửi quá hạn (Đ5).
UPDATE agent_command
SET state = CASE state WHEN 'pending' THEN 'expired' ELSE 'unknown' END, ended_at = $2
WHERE agent_id = ANY($1::uuid[]) AND kind = 'scan' AND state IN ('pending', 'sent') AND expires_at <= $2;

-- (5) Lệnh quét chưa kết thúc: Máy nào có thì trả lệnh đó.
SELECT agent_id, command_id FROM agent_command
WHERE agent_id = ANY($1::uuid[]) AND kind = 'scan' AND state IN ('pending', 'sent', 'received', 'running');
```

Sau đó thêm một dòng `agent_command` và một bản ghi kiểm toán cho mỗi Máy còn lại (`agent_online` dùng cùng phép tính online với trang Máy), ghi `results` rồi commit. Kiểm toán lỗi thì huỷ cả giao dịch và trả 503.

Câu (1) không thêm được dòng nào thì đọc đợt đang có. Cùng người, cùng `request_sha256` thì trả `results` cũ, không ghi gì. Khác một trong hai thì trả `COMMAND_BATCH_CONFLICT`.

**Kết quả từng Máy**, xét từ trên xuống:

| Kết quả | Khi nào |
| --- | --- |
| `out_of_scope` | Không có bản cài này, hoặc nhóm của nó ngoài phạm vi người gọi. Không nói rõ là trường hợp nào và không kèm tên Máy |
| `agent_ended` | Bản cài không nhận lệnh được nữa; kèm lý do `replaced`, `unenrolled`, `uninstalled`, `certificate_revoked` hoặc `certificate_expired`, và mã Máy để mở bản cài hiện hành |
| `unsupported` | Phiên gần nhất của Agent không khai hỗ trợ quét, hoặc Agent chưa từng mở phiên |
| `existing` | Đang có lệnh quét chưa kết thúc; kèm mã lệnh đó, dù kiểu quét khác với kiểu vừa chọn |
| `created` | Đã tạo lệnh mới; kèm mã lệnh |

`agent_ended` là loại thứ năm so với bốn loại trong spec, vì ticket 10 cần nói rõ vì sao Máy trong một cảnh báo cũ không quét được.

Hộp thoại gửi `agent_id`, không gửi `machine_id`: lệnh gắn với bản cài, và cảnh báo có thể trỏ tới một bản cài đã bị thay.

### 4.3 Thứ tự khoá

Mọi đường ghi khoá theo thứ tự: đợt lệnh, `agent`, chứng chỉ, `agent_command`. Consumer kết quả, huỷ lệnh và lượt quét hạn chỉ khoá `agent_command`, không khoá ngược lên trên, nên không có vòng chờ. Lượt quét hạn và lượt xoá dùng `SKIP LOCKED`. Ngoại lệ tệp đứng sau `agent_command`; đường nào đụng tới ngoại lệ thì khoá bản cài trước ([LLD 9.4 mục 6](09-04-ket-qua-bao-ve-tai-may.md#6-khôi-phục-và-ngoại-lệ-tệp)). Huỷ đăng ký và áp tin gỡ lấy khoá của Máy trước khi khoá `agent`, như đăng ký và duyệt cài lại ([LLD 9.7 mục 3.2](09-07-vong-doi-agent.md#32-giao-dịch-huỷ-đăng-ký)).

Role `agent_management_runtime` đặt `idle_in_transaction_session_timeout = '30s'` trong bước cấp quyền của database, cho **mọi** giao dịch chứ không riêng phần lệnh. Máy chạy Agent Management mất điện giữa giao dịch thì PostgreSQL nhả khoá sau 30 giây, thay vì chờ TCP báo chết hơn 2 giờ. Nếu chỉ đặt cho giao dịch mới thì một lần `OpenSession` bỏ dở vẫn khoá một Máy và làm cả yêu cầu 100 Máy nhận 503. Các vòng outbox giữ giao dịch lúc gửi Redpanda có hạn 5 và 10 giây mỗi lần nên không bị cắt nhầm.

## 5. Trạng thái

### 5.1 Bảng chuyển

| Từ | Sang | Ai chuyển | Trong giao dịch nào |
| --- | --- | --- | --- |
| (chưa có) | Chờ gửi | Người dùng | Tạo lệnh, cùng kiểm toán |
| Chờ gửi | Đã gửi | `FetchCommands` | Riêng, commit trước khi trả nội dung cho Gateway |
| Chờ gửi | Đã huỷ | Người dùng | Huỷ lệnh, cùng kiểm toán |
| Chờ gửi | Đã huỷ | Hệ thống | Cùng giao dịch thay bản cài hoặc thu hồi chứng chỉ |
| Đã gửi, Đã nhận, Đang chạy | Không rõ kết quả, kèm lý do | Hệ thống | Như dòng trên; Agent không báo kết quả được nữa |
| Chờ gửi | Hết hạn | Lượt quét hạn, hoặc lúc tạo lệnh mới | Riêng, hoặc của lệnh mới |
| Đã gửi | Đã gửi | `FetchCommands` gửi lại | Chỉ đổi `last_activity_at` |
| Chờ gửi, Đã gửi, Đã nhận | Đã nhận, Đang chạy | Consumer `agent.cmdresult` | Áp một bản ghi |
| Mọi trạng thái trừ ba kết quả thật | Xong, Lỗi, Bị gián đoạn | Consumer `agent.cmdresult` | Áp một bản ghi |
| Đã gửi | Không rõ kết quả | Lượt quét hạn | Quá hạn **và** `last_activity_at` quá 24 giờ |
| Đã gửi | Không rõ kết quả | Tạo lệnh mới | Quá hạn, của giao dịch tạo lệnh mới (Đ5) |
| Đã nhận, Đang chạy | Không rõ kết quả | Lượt quét hạn | `last_activity_at` quá 24 giờ, hoặc `received_at` quá 7 ngày (Đ10) |
| Chờ gửi / Đã gửi | Đã huỷ / Không rõ kết quả | Người vận hành chọn huỷ khi khôi phục (mục 10.3) | Riêng, cùng kiểm toán |

Consumer có thể thấy lệnh còn ở Chờ gửi mà Agent đã báo kết quả. Chuyện này chỉ xảy ra sau khi khôi phục database (mục 10.3).

### 5.2 Áp một bản ghi kết quả

Mỗi bản ghi của Agent là **ảnh chụp đầy đủ** của lệnh trên Máy lúc đó, không phải một thay đổi. Vì vậy bản tin trùng hay đảo thứ tự vẫn ra cùng trạng thái và số liệu cuối, miễn Agent chỉ báo một kết quả thật; các mốc giờ của server có thể khác. Consumer khoá dòng lệnh, tính trạng thái mới bằng một hàm thuần rồi ghi:

1. **Kết quả thật đầu tiên thắng.** Lệnh đã Xong, Lỗi hoặc Bị gián đoạn thì mọi bản ghi sau không đổi gì.
2. Bản ghi mang kết quả thật thắng mọi trạng thái còn lại, kể cả Hết hạn, Đã huỷ và Không rõ kết quả: việc đã xảy ra trên Máy thì hồ sơ phải ghi như vậy.
3. Đã nhận và Đang chạy chỉ đi tới, không đi lùi. Lệnh đang ở Hết hạn, Đã huỷ hoặc Không rõ kết quả thì chỉ ghi các mốc giờ, giữ nguyên trạng thái. Đưa nó về Đang chạy có thể đụng chỉ mục "một lệnh chưa kết thúc" khi người dùng đã tạo lệnh mới.
4. `last_activity_at` là giờ Agent Management **lúc áp bản ghi**. `received_at` là giờ giữ chỗ của bản ghi đầu tiên; giờ này do PostgreSQL ghi nên được kẹp trong khoảng từ `created_at` tới giờ Agent Management hiện tại.
5. `started_at`, `finished_at` theo đồng hồ của Máy, kẹp trong khoảng từ `created_at` tới `received_at` của bản ghi đó. Đồng hồ Máy sai thì giờ hiển thị có thể lệch, nhưng trạng thái không đổi.
6. Kết quả thật thay một kết luận của server thì `ended_at` lấy giờ mới và `reason` lấy theo Agent, kể cả để trống. Các cột huỷ giữ nguyên làm lịch sử; trang ghi "Đã huỷ, nhưng sau đó Agent báo kết quả".
7. Lỗi hoặc Bị gián đoạn mà Agent không nêu lý do thì lưu `other`.
8. **Lý do chờ.** Ảnh chụp Đã nhận kèm `WAITING_SCAN` ghi `reason = 'waiting_scan'`, nếu sau khi áp lệnh vẫn ở Đã nhận. Ảnh chụp Đã nhận sau đó mà không kèm lý do, hoặc lệnh sang Đang chạy, thì xoá. Lý do khác đi cùng Đã nhận hay Đang chạy bị bỏ. Lệnh đang ở Hết hạn, Đã huỷ hoặc Không rõ kết quả giữ lý do của server.

**Dữ liệu Agent gửi không tin được.** `scan_id` phải dài 1–128 ký tự ASCII in được, sai thì coi như vắng; trạng thái và số tệp vẫn được áp. `detail` được thay byte không phải UTF-8, bỏ ký tự điều khiển rồi cắt còn 1.000 ký tự. Thiếu các bước này thì một Agent bị chiếm quyền gửi vài chục `scan_id` dài 256 KiB là trang Lệnh của mọi người vượt trần 4 MiB của gRPC.

Bản ghi không áp được thì đếm và bỏ qua: `unknown_command` khi database không có lệnh đó, `wrong_agent` khi lệnh thuộc bản cài khác với chứng chỉ đã gửi, `invalid` khi sai khuôn. `wrong_agent` nghĩa là một Agent báo kết quả thay Agent khác, nên cần người vận hành xem. Log gộp mỗi phút một dòng cho mỗi Agent và loại, chỉ ghi mã lệnh khi nó là UUID.

### 5.3 Hạn và im lặng

Lượt quét hạn chạy 30 giây một lần, mỗi giao dịch 500 dòng, tới khi hết việc:

```sql
-- Chờ gửi quá hạn thành Hết hạn.
WITH due AS (
  SELECT command_id FROM agent_command WHERE state = 'pending' AND expires_at <= $1
  ORDER BY expires_at LIMIT 500 FOR UPDATE SKIP LOCKED)
UPDATE agent_command c SET state = 'expired', ended_at = $1, reason = NULL FROM due WHERE c.command_id = due.command_id;

-- Im lặng 24 giờ, hoặc Agent đã nhận quá 7 ngày, thành Không rõ kết quả.
-- Đã gửi mà còn hạn thì vẫn chờ, vì sẽ được gửi lại (Đ5).
WITH due AS (
  SELECT command_id FROM agent_command
  WHERE (state = 'sent' AND expires_at <= $1 AND last_activity_at <= $1::timestamptz - interval '24 hours')
     OR (state IN ('received', 'running')
         AND (last_activity_at <= $1::timestamptz - interval '24 hours' OR received_at <= $1::timestamptz - interval '7 days'))
  ORDER BY last_activity_at LIMIT 500 FOR UPDATE SKIP LOCKED)
-- Xoá reason: lệnh đang chờ lịch mà Agent im lặng thì không còn là đang chờ.
UPDATE agent_command c SET state = 'unknown', ended_at = $1, reason = NULL FROM due WHERE c.command_id = due.command_id;
```

**Không tính lúc Agent Management ngừng là Agent im lặng.** Câu thứ hai chỉ chạy khi Agent Management đã hoạt động liền 1 giờ. Mốc này đặt lại lúc tiến trình khởi động, khi một lượt quét hạn lỗi, và khi consumer `agent.cmdresult` không đọc được hoặc không áp được kết quả. Hết hạn chờ mà không có bản tin nào thì consumer hỏi broker: broker trả lời mới là topic yên, không trả lời là không đọc được, vì thư viện Kafka báo hai trường hợp giống nhau khi dịch vụ mở lên lúc Redpanda dừng. Lỗi của các consumer khác không tính, để một quyền đọc thiếu ở chỗ khác không làm lệnh kẹt. Không có mốc này thì Agent Management ngừng 25 giờ rồi mở lại sẽ ghi Không rõ kết quả cho mọi lệnh đang chạy, trước khi Agent kịp nối lại.

`FetchCommands` tự kiểm `expires_at`, nên lệnh quá hạn không được gửi dù lượt quét chưa kịp chạy. Server kiểm hạn chỉ bằng đồng hồ của Agent Management. Agent kiểm lại trước khi quét bằng giờ của Agent Gateway, có dung sai (mục 7). Đồng hồ Agent Management lùi thì hạn tới muộn hơn; nhảy tới thì hạn tới sớm, và lệnh đã Hết hạn không sống lại.

Lần quét toàn bộ có thể kéo dài hơn 24 giờ. Agent báo lại trạng thái mỗi 6 giờ khi lệnh chưa xong (mục 7), nên không bị ghi nhầm là im lặng. Trang chi tiết hiện giờ của tin cuối cùng, để người trực thấy Agent còn báo hay không.

### 5.4 Lấy lệnh và huỷ lệnh

```sql
-- FetchCommands, sau khi đã khoá agent và kiểm phiên hiện hành, chứng chỉ, Gateway như GetUninstallSecret.
-- Không xét supports_uninstall_secret: Agent không hỗ trợ mã gỡ vẫn nhận lệnh được.
UPDATE agent_command c
SET state = 'sent', sent_at = COALESCE(c.sent_at, $2), last_activity_at = $2
FROM agent a
WHERE a.agent_id = c.agent_id AND c.agent_id = $1 AND c.state IN ('pending', 'sent') AND c.expires_at > $2
  AND (c.kind = 'scan' AND 1 = ANY(a.supported_commands)) -- Agent bị lùi bản thì lệnh chờ tới Hết hạn.
RETURNING c.command_id, c.kind, c.scan_mode, c.expires_at;

-- Huỷ: khoá đúng một dòng, đọc nhóm hiện tại để kiểm phạm vi.
SELECT c.state, a.group_id FROM agent_command c JOIN agent a USING (agent_id)
WHERE c.command_id = $1 FOR UPDATE OF c;
UPDATE agent_command
SET state = 'cancelled', ended_at = $2, cancel_reason = 'user', cancelled_by = $3, cancelled_by_name = $4
WHERE command_id = $1 AND state = 'pending';
```

Từ Đợt 3 của Phase 4, câu lấy lệnh có thêm lệnh khôi phục tệp, chỉ khi Agent đã báo dùng danh sách ngoại lệ mới nhất, và mỗi lần lấy tối đa 20 lệnh kèm cờ còn nữa hay không ([LLD 9.4 mục 6.1](09-04-ket-qua-bao-ve-tai-may.md#61-đường-đi)).

Hai việc này khoá cùng một dòng nên chỉ có hai kết cục. Huỷ trước thì lệnh không còn gửi được và Agent không nhận. Gửi trước thì huỷ nhận `COMMAND_ALREADY_SENT`. Huỷ lại một lệnh đã huỷ, kể cả lệnh hệ thống vừa tự huỷ, trả thành công và không ghi thêm kiểm toán.

**Khi Agent không còn nhận lệnh được.** Ba nơi gọi `revokeAgentCertificates` (duyệt thay bản cài, thu hồi khẩn cấp, CLI `cert revoke`) kết thúc mọi lệnh chưa xong của bản cài ngay sau khi thu hồi, trong cùng giao dịch. Mỗi bản cài chỉ có một chứng chỉ còn hiệu lực, nên thu hồi xong là nó không nhận lệnh và không báo kết quả được nữa.

```sql
-- $3 là 'agent_replaced' hoặc 'certificate_revoked'. Lệnh Agent có thể đã nhận thì không gọi là huỷ.
UPDATE agent_command
SET state = CASE state WHEN 'pending' THEN 'cancelled' ELSE 'unknown' END, ended_at = $2,
    cancel_reason = CASE state WHEN 'pending' THEN $3::text END,
    reason = CASE state WHEN 'pending' THEN NULL ELSE $3::text END -- Để trang nói vì sao không có kết quả.
WHERE agent_id = $1 AND state IN ('pending', 'sent', 'received', 'running')
RETURNING command_id, state;
```

Kiểm toán hỏng thì ba nơi xử lý như sau:

| Nơi gọi | Kiểm toán hỏng |
| --- | --- |
| Duyệt thay bản cài | Huỷ cả giao dịch, như hiện nay |
| Thu hồi khẩn cấp | Vẫn thu hồi và huỷ lệnh. Câu SQL trên đứng trước `SAVEPOINT emergency_revocation_audit`, bản ghi kiểm toán đứng sau. Vòng phục hồi bằng chứng đang có ghi bù cả dòng kiểm toán của các lệnh có `cancel_reason = 'certificate_revoked'` của Agent đó |
| CLI `cert revoke` | Vẫn thu hồi và huỷ lệnh, cũng bằng `SAVEPOINT`, rồi in cảnh báo kèm mã các lệnh ra stderr. Hiện nay lệnh này không ghi kiểm toán, nên không được để nó hỏng theo kiểm toán |

## 6. Hợp đồng

### 6.1 Agent và Agent Gateway

Protobuf nằm ở [06.1, "Protobuf tối thiểu cho lab"](01-giao-tiep-agent-server.md#protobuf-tối-thiểu-cho-lab) (`uplink.proto`). Phần dành cho lệnh:

| Phần | Việc |
| --- | --- |
| `Hello.supported_commands` = 10 | Các loại lệnh Agent nhận được trong phiên, tối đa 32 giá trị khác nhau. Rỗng thì server không gửi `Command`. `last_command_seq` không dùng nữa (Đ2) |
| `GatewayFrame.command` = 10 | Một lệnh: mã, hạn theo giờ server, kiểu quét. Có thể tới nhiều lần với cùng mã |
| `CommandResultBatchV1` | Payload v1 của `STREAM_COMMAND_RESULT`. Mỗi bản ghi là ảnh chụp đầy đủ của một lệnh: trạng thái, giờ bắt đầu và xong theo đồng hồ Máy, lý do, chi tiết, kết quả quét (Đ3) |
| `CommandState` | `RECEIVED`, `RUNNING`, `SUCCEEDED`, `FAILED`, `INTERRUPTED` |
| `CommandResultReason` | `UNSUPPORTED`, `SCAN_ENGINE`, `AGENT_STOPPED`, `EXPIRED_BEFORE_START`. Server lưu tên viết thường; số lạ, hoặc thiếu lý do khi Lỗi hay Bị gián đoạn, lưu `other`. Từ Đợt 2 thêm `WAITING_SCAN`, chỉ đi cùng `RECEIVED` (mục 5.2 quy tắc 8, mục 23.1) |

`detail` có kiểu `bytes` chứ không phải `string`: một chuỗi sai UTF-8 làm Gateway không giải mã được cả lô, và Agent phải dừng luồng.

**Vì sao cần thêm một ngoại lệ trong `buf.yaml`.** Lấy số 10 ra khỏi dải `reserved 10 to 19` làm `buf breaking` báo quy tắc `RESERVED_MESSAGE_NO_DELETE`, dù dải này đặt ra chính là để dùng dần. Thêm `breaking.ignore_only` cho đúng quy tắc đó và đúng tệp `uplink.proto`. Các quy tắc cấm xoá trường, đổi số và đổi kiểu vẫn áp dụng cho tệp này.

**Bên cũ gặp bên mới:**

| Tình huống | Kết quả |
| --- | --- |
| Agent cũ, server mới | Không khai `supported_commands` nên không bao giờ nhận `Command`. Sự kiện gửi như trước |
| Agent mới, Gateway cũ | Gateway bỏ qua trường lạ, không lấy lệnh. Agent không có bản ghi nào trên luồng 5 |
| Gateway bị lùi bản khi Agent còn kết quả chưa gửi | Gateway cũ từ chối luồng 5 bằng `UNSUPPORTED_VERSION`. Agent giữ bản ghi, thử lại ở phiên sau (mục 7) |
| Gateway mới, Agent Management cũ | `FetchCommands` không được gọi vì `commands_waiting` luôn vắng |
| Agent báo loại lệnh server chưa biết | Lưu số, không dùng tới |

### 6.2 Báo cáo quét

Protobuf nằm ở [06.4, "Protobuf: lịch sử bảo vệ SCAN"](04-luoc-do-su-kien.md#protobuf-lịch-sử-bảo-vệ-scan). `ScanReport` thêm hai trường tuỳ chọn: `source` (không biết, lệnh, lịch) và `command_id`. Báo cáo của Agent bản cũ vẫn được nhận.

Event normalize đổi hai trường này sang OCSF Scan Activity: `scan.type_id` là 1 (Manual) khi nguồn là lệnh, 2 (Scheduled) khi là lịch, 0 như hiện nay khi không biết; `command_uid` là mã lệnh. Đoạn dưới thay phần dựng sự kiện của `scan_report` trong `event-normalize-scan.vrl`:

```coffee
    # Nguồn lần quét (LLD 9.3 mục 6.2). Thiếu nguồn (Agent bản cũ) thì type_id là 0, Unknown.
    scan_types = {"SCAN_SOURCE_COMMAND": 1, "SCAN_SOURCE_SCHEDULE": 2}
    source = string(item.scan_report.source) ?? ""
    event = {
      "category_uid": 6, "class_uid": 6007, "activity_id": 2, "status_id": 1,
      "scan": {"uid": scan_id, "type_id": int(get(scan_types, [source]) ?? 0) ?? 0},
      "num_files": int(item.scan_report.num_files) ?? 0,
      "num_detections": int(item.scan_report.num_detections) ?? 0,
    }
    # Mã lệnh chỉ có khi quét theo lệnh; bỏ trống thì không thêm trường.
    command_id = string(item.scan_report.command_id) ?? ""
    if command_id != "" { event.command_uid = command_id }
```

Sau này thêm một giá trị `ScanSource` thì phải nâng Event normalize **trước** Agent. Vector gặp số mà descriptor không biết sẽ coi cả lô là hỏng và đưa vào DLQ, kể cả sự kiện cách ly nằm chung lô. Đợt 1 đã khai sẵn cả ba giá trị nên chưa gặp.

### 6.3 Agent Gateway và Agent Management

Các trường thêm vào hợp đồng đang có, khối đầy đủ ở [06.11](11-dang-ky-agent.md) và [06.1](01-giao-tiep-agent-server.md):

| Trường | Việc |
| --- | --- |
| `OpenSessionRequest.supported_commands` = 11 | Chép từ `Hello`. Agent Management bỏ trùng, cắt còn 32 rồi ghi đè khả năng đã lưu |
| `OpenSessionResponse.commands_waiting` = 4 | Có lệnh gửi được; Gateway gọi `FetchCommands` sau `HelloResult` và bí mật mã gỡ nếu có |
| `SessionCheck.commands_waiting` = 3 | Chỉ có nghĩa khi phiên còn hiện hành; bù cho thông báo bị mất |
| `AGENT_DOWNLINK_KIND_COMMAND_PENDING` = 3 | Có lệnh mới; Gateway gọi `FetchCommands` nếu đang giữ Agent |
| `GetMachineResponse.supports_scan` = 8, `last_scan` = 9 | Khả năng Agent khai ở phiên gần nhất, không xét chứng chỉ; lần quét gần nhất |

Phần còn lại nằm ở tệp mới `agent_command.proto` với service riêng, chạy trên cùng cổng gRPC của Agent Management. LLD này giữ bản chép:

```protobuf
// Lệnh gửi xuống Agent và kết quả (LLD 9.3).
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "edr/internal/agentmanagement/v1/agent_presence.proto";
import "edr/lab/uplink/v1/uplink.proto";
import "google/protobuf/timestamp.proto";

// Đường lệnh. FetchCommands chỉ dành cho Agent Gateway. Bốn RPC sau chỉ dành cho API Gateway và kiểm lại
// vai trò của actor: sai vai trò thì PERMISSION_DENIED.
service AgentCommandService {
  // Lấy mọi lệnh gửi được của đúng cặp Agent và phiên, chuyển chúng sang Đã gửi rồi mới trả.
  // Phiên không còn hiện hành, chứng chỉ đã thu hồi hoặc sai Gateway: từ chối với cùng mã lỗi như
  // GetUninstallSecret, không lệnh nào đổi trạng thái. Gọi lại thì nhận lại các lệnh chưa có xác nhận.
  rpc FetchCommands(FetchCommandsRequest) returns (FetchCommandsResponse);
  // Tạo lệnh quét cho 1–100 bản cài. Lỗi: INVALID_ARGUMENT khi yêu cầu sai khuôn hoặc quá trần,
  // ALREADY_EXISTS khi batch_id thuộc yêu cầu khác, UNAVAILABLE khi kho hoặc kiểm toán không ghi được.
  rpc CreateScanCommands(CreateScanCommandsRequest) returns (CreateScanCommandsResponse);
  // Một trang lệnh trong phạm vi, mới nhất trước. Lọc theo nhóm ngoài phạm vi thì PERMISSION_DENIED.
  rpc ListCommands(ListCommandsRequest) returns (ListCommandsResponse);
  // Một lệnh. NOT_FOUND khi không có hoặc ngoài phạm vi, không nói rõ là trường hợp nào.
  rpc GetCommand(GetCommandRequest) returns (GetCommandResponse);
  // Huỷ lệnh ở Chờ gửi. FAILED_PRECONDITION với lý do COMMAND_ALREADY_SENT hoặc COMMAND_ENDED khi
  // không huỷ được; NOT_FOUND như GetCommand.
  rpc CancelCommand(CancelCommandRequest) returns (CancelCommandResponse);
}

// Gateway hỏi lệnh cho một phiên nó đang giữ.
message FetchCommandsRequest {
  string gateway_instance_id = 1; // Tiến trình đã mở phiên; khác thì bị từ chối.
  SessionRef session = 2; // Lấy từ ngữ cảnh stream, không từ frame của Agent.
}

// Các lệnh đã chuyển sang Đã gửi. Rỗng khi không còn lệnh nào gửi được.
message FetchCommandsResponse {
  repeated edr.lab.uplink.v1.Command commands = 1; // Gateway đẩy nguyên từng phần tử. Tối đa 20.
  bool more = 2; // Còn lệnh Chờ gửi mà gửi được; Gateway gửi xong thì hỏi tiếp (LLD 9.4 mục 6.1).
}

// Bản tin trên agent.cmdresult, key là agent_id. Cùng khuôn với AgentStatus.
message AgentCommandResult {
  string gateway_instance_id = 1; // Gateway đã giữ chỗ và ghi bus.
  SessionRef session = 2; // Agent từ chứng chỉ và phiên đã giữ chỗ.
  string install_id = 3; // Bản cài trong Hello của phiên.
  bytes queue_epoch = 4; // Hàng đợi của Hello, đúng 16 byte.
  int64 record_seq = 5; // Số gốc trên luồng COMMAND_RESULT, để đối chiếu khi điều tra.
  int64 received_at_unix_ms = 6; // Giờ giữ chỗ lần đầu, theo đồng hồ PostgreSQL của Agent Management.
  edr.lab.uplink.v1.CommandResultItemV1 result = 7; // Nội dung Agent gửi, chép nguyên.
}

// Yêu cầu tạo lệnh quét cho nhiều bản cài.
message CreateScanCommandsRequest {
  AdminActor actor = 1; // Danh tính và phạm vi từ Identity & Access.
  string batch_id = 2; // UUID của yêu cầu, giữ nguyên khi gửi lại.
  repeated string agent_ids = 3; // 1–100 bản cài khác nhau.
  edr.lab.uplink.v1.ScanMode scan_mode = 4; // Quét nhanh hoặc toàn bộ.
  int64 expires_in_seconds = 5; // 3600–604800.
  bytes alert_id = 6; // 32 byte của cảnh báo dẫn tới lệnh; rỗng khi tạo từ trang Máy.
}

message CreateScanCommandsResponse {
  repeated CommandTarget targets = 1; // Đúng một phần tử cho mỗi agent_id, theo thứ tự yêu cầu.
}

// Kết quả của một bản cài trong yêu cầu.
message CommandTarget {
  string agent_id = 1; // Bản cài đã yêu cầu.
  string hostname = 2; // Tên Máy; rỗng khi result là out_of_scope.
  string result = 3; // created, existing, unsupported, agent_ended hoặc out_of_scope (mục 4.2).
  string command_id = 4; // Có khi result là created hoặc existing.
  string machine_id = 5; // Máy của bản cài, để mở trang Máy; rỗng khi result là out_of_scope.
  string ended_reason = 6; // Vì sao không nhận lệnh được nữa; chỉ có khi result là agent_ended (mục 4.2).
}

// Hồ sơ một lệnh cho danh sách và trang chi tiết.
message AgentCommand {
  string command_id = 1; // Mã lệnh.
  string batch_id = 2; // Đợt lệnh.
  string kind = 3; // scan hoặc restore.
  string scan_mode = 4; // quick hoặc full; chỉ có nghĩa khi kind là scan.
  string state = 5; // Mười giá trị ở mục 4.
  string agent_id = 6; // Bản cài nhận lệnh.
  string machine_id = 7; // Máy của bản cài.
  string hostname = 8; // Tên Máy hiện tại.
  string group_id = 9; // Nhóm hiện tại của bản cài (Đ6).
  string created_by_name = 10; // Người tạo.
  google.protobuf.Timestamp created_at = 11; // Giờ tạo.
  google.protobuf.Timestamp expires_at = 12; // Hạn.
  google.protobuf.Timestamp sent_at = 13; // Lần đầu gửi; vắng khi chưa gửi.
  google.protobuf.Timestamp received_at = 14; // Agent xác nhận.
  google.protobuf.Timestamp started_at = 15; // Bắt đầu quét, giờ Máy đã kẹp.
  google.protobuf.Timestamp finished_at = 16; // Xong hoặc dừng, giờ Máy đã kẹp.
  google.protobuf.Timestamp ended_at = 17; // Server ghi trạng thái kết thúc.
  string scan_id = 18; // Mã lần quét; rỗng khi chưa có kết quả.
  optional uint64 num_files = 19; // Số tệp đã quét; vắng khác với 0.
  optional uint64 num_detections = 20; // Số phát hiện; vắng khác với 0.
  // Agent báo: unsupported, scan_engine, agent_stopped, expired_before_start, other; waiting_scan khi lệnh ở received và đang chờ lần quét theo lịch.
  // Server kết luận: agent_replaced, certificate_revoked, database_restored.
  string reason = 21;
  string detail = 22; // Lời giải thích của Agent, là văn bản thường.
  string cancel_reason = 23; // user, agent_replaced, certificate_revoked, database_restored.
  string cancelled_by_name = 24; // Người huỷ; rỗng khi hệ thống tự huỷ.
  bytes alert_id = 25; // Cảnh báo dẫn tới lệnh; rỗng khi không có.
  google.protobuf.Timestamp last_activity_at = 26; // Tin cuối của Agent hoặc lần gửi cuối.
  RestoreTarget restore = 27; // Chỉ có khi kind là restore.
}

// Lọc danh sách lệnh. Các ô trống không lọc; nhiều ô thì phải đạt cả.
message ListCommandsRequest {
  AdminActor actor = 1; // Danh tính và phạm vi.
  string machine_id = 2; // Mọi bản cài của Máy này, kể cả bản đã bị thay.
  string group_id = 3; // Nhóm hiện tại, gồm mọi nhóm bên dưới trong phạm vi; ngoài phạm vi thì FORBIDDEN như ListMachines.
  repeated string states = 4; // Một hoặc nhiều trạng thái.
  string created_by_name = 5; // Đúng tên đăng nhập, phân biệt hoa thường như lúc đăng nhập.
  google.protobuf.Timestamp created_from = 6; // Từ giờ này, gồm cả mốc.
  google.protobuf.Timestamp created_to = 7; // Trước giờ này.
  string batch_id = 8; // Các lệnh cùng một đợt.
  bytes alert_id = 9; // Các lệnh tạo từ một cảnh báo.
  int32 limit = 10; // 1–100, mặc định 50.
  string cursor = 11; // Từ trang trước; gắn với đúng bộ lọc.
  repeated string kinds = 12; // scan, restore. Rỗng là chỉ lệnh quét, để API Gateway bản cũ không nhận loại lệnh nó không biết.
}

message ListCommandsResponse {
  repeated AgentCommand items = 1; // Mới nhất trước.
  string next_cursor = 2; // Rỗng khi hết.
}

message GetCommandRequest {
  AdminActor actor = 1; // Danh tính và phạm vi.
  string command_id = 2; // Lệnh cần xem.
}

message GetCommandResponse {
  AgentCommand command = 1; // Hồ sơ đầy đủ.
}

message CancelCommandRequest {
  AdminActor actor = 1; // Người huỷ, ghi vào lệnh và kiểm toán.
  string command_id = 2; // Lệnh cần huỷ.
}

message CancelCommandResponse {
  AgentCommand command = 1; // Hồ sơ sau khi huỷ.
}

// Tệp của một lệnh khôi phục.
message RestoreTarget {
  string item_id = 1; // Mục cách ly.
  string file_name = 2; // Tên tệp lúc tạo lệnh.
  string path = 3; // Chỗ cũ; rỗng khi không biết.
  bytes sha256 = 4; // 32 byte.
}
```

Cả năm RPC phải có trong bảng quyền theo danh tính mTLS của Agent Management (`mtls.RPCPolicy`); thiếu thì mọi lời gọi bị từ chối.

### 6.4 Topic và hai consumer

| Việc | Giá trị |
| --- | --- |
| Topic mới | `agent.cmdresult`: 1 partition, key `agent_id`, giữ 7 ngày, segment 1 ngày |
| Header | `edr-type: command-result`, `edr-version: 1`; dùng chung bộ kiểm header với `agent.status` |
| Quyền ghi | `agent-gateway` |
| Quyền đọc | `agent-management`: topic `agent.cmdresult`, `agent.scan`; group `edr-agent-management-cmdresult-v1`, `edr-agent-management-scan-v1` |

**Consumer kết quả lệnh** áp từng bản tin theo mục 5.2, commit PostgreSQL rồi mới đánh dấu offset. Đọc lại sau khi chết không đổi trạng thái và số liệu.

**Consumer báo cáo quét** đọc `RawUplinkBatch` trên `agent.scan`, chỉ lấy `scan_report`, bỏ qua sự kiện cách ly và can thiệp. Nó cập nhật `agent_last_scan` khi cặp (`received_at`, `record_seq`) lớn hơn dòng đang có, nên bản trùng, bản muộn hay bản do DLQ phát lại không đổi gì. Lần chạy đầu đọc từ đầu topic, nên có ngay lần quét trong 72 giờ trước nâng cấp. `command_id` không phải UUID hoặc không phải lệnh của chính bản cài đó thì bỏ trống, vẫn ghi lần quét và không đếm là bị bỏ. Báo cáo thiếu giờ thì `finished_at` lấy `received_at`. Phạm vi chặn sau khôi phục không áp ở đây, vì consumer chỉ lấy vài con số của chính Agent đó và không dùng nhóm trong envelope.

Cả hai consumer:

- Lỗi tạm thời của PostgreSQL: thử lại không giới hạn, thưa dần từ 1 tới 30 giây (Đ8). Không bỏ bản tin.
- Bản tin sai header (chỉ xét ở `agent.cmdresult`; `agent.scan` không có header), sai Protobuf, sai key, hoặc PostgreSQL trả SQLSTATE lớp 22 hay 23: ghi log mã lỗi và toạ độ, đếm, bỏ qua. Bản tin hỏng không giữ hàng.
- Topic bị xoá rồi tạo lại (`UNKNOWN_TOPIC_ID`): đóng client và vào lại group, đọc từ đầu topic mới. Bản tin chưa đọc của topic cũ thì mất (mục 10.2).

Gateway chỉ kiểm cấu trúc lô: giải mã được và số phần tử bằng `count`. Mã lệnh sai dạng hay trạng thái lạ vẫn được nhận rồi bị bỏ ở consumer, vì từ chối lô ở Gateway sẽ làm Agent dừng cả luồng.

**Trần cho một Agent.** Gateway nhận tối đa 600 bản ghi luồng 5 mỗi phút cho mỗi Agent, quá thì trả `RETRY_LATER` kèm thời gian chờ. Mức này đủ cho 100 ảnh chụp lúc Agent tạo hàng đợi mới. Đếm theo `agent_id` chứ không theo phiên, để nối lại không xoá trần. Không có trần thì một Agent bị chiếm quyền gửi dồn vài chục giây là kết quả của mọi Máy trễ nhiều phút: review đo được Gateway ghi khoảng 8.000 bản ghi mỗi giây, consumer đọc khoảng 200–1.300.

### 6.5 REST

| Tuyến | Quyền | Trả về |
| --- | --- | --- |
| `POST /api/v1/commands` | `commands.write` | 200 với `batch_id` và `targets`; không tạo được lệnh nào vẫn là 200 |
| `GET /api/v1/commands` | `commands.read` | Trang lệnh; tham số như `ListCommandsRequest` |
| `GET /api/v1/commands/{command_id}` | `commands.read` | Một lệnh |
| `POST /api/v1/commands/{command_id}/cancel` | `commands.write` | Lệnh sau khi huỷ |

```json
{
  "batch_id": "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90",
  "kind": "scan",
  "agent_ids": ["0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05"],
  "scan_mode": "quick",
  "expires_in_seconds": 86400,
  "alert_id": "9d1c4e0b7a52f36c8e4410d9b7c25a6f03e18b94d7c6a5120f3e9b8d7c6a5e41"
}
```

`alert_id` là 64 ký tự hex như trong API cảnh báo, `null` khi tạo từ trang Máy. Thân yêu cầu có trần 64 KiB, để chọn nhầm vài trăm Máy vẫn nhận đúng `COMMAND_TOO_MANY_TARGETS` thay vì lỗi khuôn dạng.

Một lệnh trong danh sách và chi tiết; giá trị vắng là `null`:

```json
{
  "command_id": "c1a7e0d2-3b54-4f1e-9c86-5a2b7d9e4f10",
  "batch_id": "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90",
  "kind": "scan", "scan_mode": "quick", "state": "succeeded",
  "agent_id": "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05",
  "machine_id": "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17",
  "hostname": "KT-05", "group_id": "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11",
  "created_by_name": "lan",
  "created_at": "2026-12-25T07:35:10Z", "expires_at": "2026-12-26T07:35:10Z",
  "sent_at": "2026-12-25T07:35:10Z", "received_at": "2026-12-25T07:35:10Z",
  "started_at": "2026-12-25T07:35:10Z", "finished_at": "2026-12-25T07:41:52Z",
  "ended_at": "2026-12-25T07:41:52Z", "last_activity_at": "2026-12-25T07:41:52Z",
  "scan_id": "S-20261225-0001", "num_files": 48213, "num_detections": 1,
  "reason": null, "detail": null, "cancel_reason": null, "cancelled_by_name": null,
  "alert_id": "9d1c4e0b7a52f36c8e4410d9b7c25a6f03e18b94d7c6a5120f3e9b8d7c6a5e41"
}
```

Bộ lọc `states` nhận nhiều giá trị cách nhau bằng dấu phẩy, như trang Cảnh báo. `GET /machines/{machine_id}` thêm `supports_scan` và `last_scan`.

| HTTP | Mã | Khi nào |
| --- | --- | --- |
| 400 | `INVALID_REQUEST` | Thiếu trường, UUID sai, ID trùng nhau, hạn ngoài 1 giờ–7 ngày, bộ lọc hay cursor sai |
| 400 | `COMMAND_TOO_MANY_TARGETS` | Quá 100 bản cài. Không tạo lệnh nào |
| 403 | `FORBIDDEN` | Thiếu quyền, hoặc lọc theo nhóm ngoài phạm vi |
| 404 | `NOT_FOUND` | Không có lệnh, đã xoá theo hạn, hoặc Máy ngoài phạm vi. Không nói rõ là trường hợp nào |
| 409 | `COMMAND_BATCH_CONFLICT` | `batch_id` đã dùng cho một yêu cầu khác |
| 409 | `COMMAND_ALREADY_SENT` | Huỷ không kịp: lệnh đang ở Đã gửi, Đã nhận hoặc Đang chạy |
| 409 | `COMMAND_ENDED` | Huỷ một lệnh đã kết thúc theo cách khác |
| 503 | `TEMPORARILY_UNAVAILABLE` | Agent Management hoặc PostgreSQL dừng, hoặc không ghi được kiểm toán |

API Gateway không hỏi Alert Management xem `alert_id` có thật không: trường này chỉ để mở ngược về cảnh báo, và trang cảnh báo tự kiểm quyền khi mở.

## 7. Quy tắc phía Agent

Đây là hợp đồng cho Agent thật; Agent giả lập làm đúng như vậy.

**Sổ lệnh** trên đĩa của Agent là gốc; bản ghi trên hàng đợi chỉ là ảnh chụp của nó. Mỗi lần đổi trạng thái, Agent ghi sổ và xếp ảnh chụp trong một giao dịch. Hàng đợi đầy thì vẫn ghi sổ, rồi xếp ảnh chụp mới nhất khi có chỗ. Ảnh chụp giống hệt bản đang chờ gửi thì không xếp thêm.

Lệnh đã nhận mà ghi sổ lỗi (đĩa đầy) thì giữ trạng thái mới trong bộ nhớ, thử lại mỗi phút tới khi được, và trong lúc đó không báo lại trạng thái cũ. Chưa ghi được `RUNNING` thì chưa quét. Agent dừng trước khi ghi được thì theo bước 7.

1. **Nhận `Command` lạ.** Ghi mã lệnh, hạn, tham số vào sổ ở `RECEIVED`. Xong mới được quét. Ghi đĩa lỗi thì bỏ frame; server gửi lại sau.
2. **Nhận `Command` đã có mã.** Chỉ xếp lại ảnh chụp trạng thái đang giữ. Không quét lại, dù lần trước Lỗi hay Bị gián đoạn.
3. **Trước khi bắt đầu quét**, ghi `RUNNING`. Mỗi lúc chỉ một lần quét chạy; lệnh khác hoặc lịch đang chạy thì chờ.
4. **Quá hạn trước khi quét** thì báo `INTERRUPTED`, lý do `EXPIRED_BEFORE_START` (Đ4). Kiểm ngay trước khi bắt đầu, và cả lúc tới hạn khi lệnh còn đang chờ lượt. Giờ dùng để so là `HelloResult.server_time_unix_ms` cộng thời gian đã trôi theo đồng hồ đơn điệu, tính cả lúc Máy ngủ; đồng hồ Windows không tham gia. Sau khi khởi động lại thì chờ có phiên mới kiểm được. Giờ này là của Agent Gateway còn hạn là của Agent Management, nên chỉ coi là quá hạn khi vượt hơn 5 phút.
5. **Quét xong**, ghi kết quả vào sổ rồi xếp `ScanReport` và kết quả lệnh cùng nhau. Chưa xếp được thì giữ trong sổ và xếp lại cả hai.
6. **Bộ quét đứng yên** 1 giờ, không đọc thêm byte nào và không xong thêm tệp nào, thì dừng lần quét và báo `FAILED`, lý do `SCAN_ENGINE` (Đ10). Không dừng thì lệnh sau phải chờ tới quá hạn, dù server đã cho tạo. Không tính lúc Máy ngủ: Máy thức dậy thì đếm lại từ đầu, nếu không laptop gập máy qua đêm sẽ luôn báo Lỗi.
7. **Khởi động lại** mà lệnh đang `RUNNING` thì báo `INTERRUPTED`, lý do `AGENT_STOPPED`. Lệnh mới ở `RECEIVED` thì chưa quét lần nào, nên quét theo bước 3 và 4.
8. **Lệnh chưa xong** thì xếp lại ảnh chụp mỗi 6 giờ, để server biết Agent còn sống.
9. **Tạo hàng đợi mới** thì xếp lại ảnh chụp của 100 lệnh gần nhất, vì bản ghi chưa `Ack` của hàng đợi cũ đã mất.
10. **Giữ ít nhất 1.000 mã lệnh gần nhất**, không xoá theo giờ. Mỗi bản cài chỉ có một lệnh quét chưa kết thúc, nên 1.000 mã đủ cho nhiều năm.
11. Luồng `COMMAND_RESULT` bị từ chối `UNSUPPORTED_VERSION` thì giữ bản ghi và thử lại ở phiên sau. Các luồng khác giữ quy tắc cũ của 06.1.
12. **Kết quả lệnh không xếp sau telemetry.** Còn telemetry chưa gửi thì gửi kết quả lệnh trước lô telemetry kế tiếp. Máy vừa nối lại có thể còn dồn nhiều phút dữ liệu; chờ hết mới báo thì Console hiện Đã gửi dù Agent đang quét, và server gửi lại lệnh mỗi phút. Kết quả lệnh bị hẹn gửi lại thì telemetry vẫn đi.

## 8. Quyền và kiểm toán

| Hành động | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| `commands.read`: danh sách, chi tiết | Có | Có | Có |
| `commands.write`: tạo, huỷ | Có | Có | Không |

Agent Management kiểm lại vai trò ở cả bốn RPC cho API Gateway, không chỉ dựa vào `Check`. Ai có `commands.write` thì huỷ được lệnh của người khác, miễn Máy nằm trong phạm vi của mình.

**Phạm vi nhóm** (Đ6). Mọi đường đọc và ghi đều nối `agent_command` với `agent` và lọc theo `agent.group_id`: danh sách, chi tiết, huỷ, tạo. Ba bộ lọc `machine_id`, `batch_id`, `alert_id` không mở thêm quyền: lệnh ngoài phạm vi thì vắng mặt trong danh sách.

| Thao tác | Bản ghi kiểm toán |
| --- | --- |
| Tạo | Một dòng mỗi lệnh: `agent_command.create`, đối tượng là mã lệnh; `details` có `agent_id`, kiểu quét, hạn, đợt, cảnh báo |
| Tạo, có Máy ngoài phạm vi | Thêm một dòng thất bại cho cả yêu cầu, lý do `OUT_OF_SCOPE`, `details` có các `agent_id` đó |
| Huỷ | `agent_command.cancel`, đối tượng là mã lệnh |
| Huỷ bị từ chối | `agent_command.cancel` thất bại, lý do `NOT_FOUND`, `COMMAND_ALREADY_SENT` hoặc `COMMAND_ENDED`. Ghi bằng giao dịch riêng; ghi lỗi thì vẫn từ chối (06.23 mục 4) |
| Mở một lệnh không có hoặc ngoài phạm vi | `agent_command.read` thất bại, lý do `NOT_FOUND`. Không ghi được thì trả 503, như chi tiết cảnh báo |
| Lọc theo nhóm ngoài phạm vi | `agent_command.read` thất bại, lý do `FORBIDDEN` |
| Tự huỷ khi thu hồi hoặc thay bản cài | `agent_command.cancel` cho mỗi lệnh Chờ gửi, `details` có lý do. Người thực hiện là người đã thu hồi hoặc duyệt; với CLI là `operator`, `cli:<uid>`. Kiểm toán hỏng thì theo mục 5.4 |
| Chọn giữ hay huỷ lệnh khi khôi phục | Một dòng mỗi lệnh, người thực hiện là `operator`: `agent_command.restore_keep` hoặc `agent_command.cancel`, `details` có trạng thái mới |
| Hết hạn, Không rõ kết quả, kết quả từ Agent | Không ghi. Mốc giờ nằm trên chính lệnh |

Read-only gọi thẳng tuyến ghi thì API Gateway trả 403 và Identity & Access ghi kiểm toán, theo cơ chế đang có. Kết quả lệnh do Agent tự khai, nên `detail` luôn hiện như văn bản thường, không dựng thành HTML hay liên kết.

## 9. Trang

Người không có `commands.write` không thấy nút **Quét ngay**, ô chọn Máy và nút **Huỷ lệnh** ở mọi trang.

**Nhãn trạng thái.** Mỗi trạng thái có chữ và icon riêng, không chỉ khác màu: Chờ gửi, Đã gửi, Đã nhận, Đang chạy, Xong, Lỗi, Bị gián đoạn, Hết hạn, Đã huỷ, Không rõ kết quả.

**Hộp thoại Quét** dùng chung cho trang Máy và chi tiết cảnh báo. Có danh sách Máy với ô chọn từng dòng, bộ đếm "Đã chọn 12/100", kiểu quét (mặc định quét nhanh) và hạn (1 giờ, 24 giờ, 3 ngày, 7 ngày). Quá 100 thì nút **Quét** tắt và nêu trần, dù mở từ đâu.

`batch_id` sinh khi mở hộp thoại. Gửi lại **đúng nội dung cũ** sau lỗi mạng hoặc 503 thì giữ ID, nên không tạo thêm lệnh. Đổi Máy, kiểu quét hay hạn thì sinh ID mới. Nhận được kết quả rồi thì hộp thoại chỉ còn phần kết quả, không còn nút **Quét**; muốn quét nữa thì mở lại. Kết quả hiện như sau:

- Một Máy, đã tạo: mở lệnh đó. Đang có lệnh: cũng mở lệnh đó, kèm dòng "KT-05 đang có lệnh quét nhanh chưa kết thúc, chưa tạo lệnh mới".
- Nhiều Máy, mọi Máy đều được tạo lệnh: sang trang Lệnh lọc theo đợt.
- Có Máy bị từ chối (kể cả khi chỉ chọn một Máy), hoặc nhiều Máy mà có Máy đã có lệnh: hộp thoại ở lại, nêu tên từng Máy, lý do và liên kết sang lệnh đang có, kèm nút **Xem các lệnh đã tạo**. Bản cài đã bị thay thì có liên kết sang trang Máy để quét bản cài hiện hành; chứng chỉ bị thu hồi hoặc hết hạn thì chỉ nêu lý do.

**Trang Máy**

- Ngăn chi tiết có nút **Quét ngay**. Nút tắt kèm lý do: "Agent chưa hỗ trợ nhận lệnh" khi `supports_scan` là sai, "Chứng chỉ của Agent đã bị thu hồi" hoặc "đã hết hạn" dựa vào trường chứng chỉ đang có.
- `/machines?machine_id=<id>` mở thẳng ngăn chi tiết của Máy đó, để các trang khác dẫn tới được.
- "Lần quét gần nhất": giờ xong, số tệp, số phát hiện, nguồn. Chưa có thì ghi "Chưa có báo cáo quét".
- "Lịch sử lệnh": 10 lệnh mới nhất của Máy, kèm liên kết sang trang Lệnh đã lọc theo Máy.
- Danh sách Máy có ô chọn từng dòng, giữ lựa chọn khi sang trang và khi đổi bộ lọc.

**Trang Lệnh** (`/commands`, `/commands/{id}`)

- Bộ lọc: Máy, nhóm, trạng thái, người tạo (có nút "Của tôi"), khoảng giờ tạo. Bộ lọc nằm trên URL; "Của tôi" ghi tên đăng nhập của người xem lên đó. Lọc theo đợt thì tải 100 dòng một trang nên thấy trọn đợt, kèm dòng đếm theo trạng thái.
- Chi tiết: người tạo, hạn, từng mốc giờ, "Tin cuối của Agent" (chưa có xác nhận thì ghi "Lần gửi gần nhất", chưa gửi lần nào thì không hiện), kết quả hoặc lý do, liên kết sang Máy, sang cảnh báo và sang các lệnh cùng đợt. Lệnh ở Chờ gửi có nút **Huỷ lệnh**, hỏi lại một lần.
- Huỷ không kịp: "Lệnh đã được gửi tới Agent nên không huỷ được nữa", rồi tải lại trạng thái mới.
- Không rõ kết quả: thêm dòng "Kết quả tới sau vẫn được ghi vào lệnh này". Lý do là thu hồi hoặc thay bản cài thì ghi "Agent đã bị thu hồi" hoặc "đã bị thay, không báo kết quả được nữa"; lý do là khôi phục thì ghi "Lệnh bị đóng khi khôi phục database".
- Lệnh từng bị huỷ mà Agent vẫn báo kết quả: hiện kết quả, kèm dòng "Đã huỷ, nhưng sau đó Agent báo kết quả".
- Trống: "Chưa có lệnh nào" khi không lọc, "Không có lệnh nào khớp bộ lọc" khi có lọc.
- Lỗi: giữ dữ liệu đã tải, báo lỗi và nút **Thử lại**. Mở một mã không có thì "Không tìm thấy lệnh" và ngừng tự làm mới, để không sinh một dòng kiểm toán mỗi 3 giây.

**Tự làm mới.** Trang đang hiện lệnh chưa kết thúc thì hỏi lại mỗi 3 giây trong 2 phút đầu, sau đó 30 giây như trang Máy. Tab ẩn thì ngừng. Lượt tải nền là `GET` nên không kéo dài phiên đăng nhập (06.23 mục 2.3).

**Từ cảnh báo.** Nút **Quét ngay** mở hộp thoại với các bản cài của cảnh báo trong phạm vi người xem. Có tối đa 100 thì chọn sẵn tất cả; nhiều hơn thì không chọn sẵn Máy nào. Cảnh báo còn Máy ngoài phạm vi thì ghi "Còn Máy ngoài phạm vi của bạn", như trang chi tiết đang làm. Máy đã có lệnh từ trước thì lệnh đó không ghi thêm cảnh báo này.

## 10. Hành vi khi lỗi

### 10.1 Tiến trình dừng giữa chừng

| Dừng ở đâu | Lệnh đang ở | Ai làm tiếp |
| --- | --- | --- |
| Agent Management, trước commit lúc tạo | Không có lệnh | Console báo lỗi; **Thử lại** dùng cùng `batch_id` nên tạo đúng một lần |
| Agent Management, sau commit mà chưa trả lời hoặc chưa phát thông báo | Chờ gửi | Thử lại nhận kết quả cũ. Đối chiếu 60 giây tìm ra lệnh |
| Agent Management, sau commit của `FetchCommands` mà chưa trả lời | Đã gửi | Đối chiếu 60 giây hoặc phiên sau gửi lại cùng mã |
| Agent Gateway, trước hoặc sau khi đẩy frame | Đã gửi | Agent nối lại, phiên mới gửi lại. Agent đã có mã thì chỉ báo lại |
| Agent, trước khi ghi mã xuống đĩa | Đã gửi | Như trên; Agent chưa có mã nên quét lần đầu |
| Agent, đã ghi mã mà chưa quét | Đã nhận | Agent khởi động lại, còn hạn thì quét, quá hạn thì Bị gián đoạn |
| Agent, đang quét | Đang chạy | Agent khởi động lại, báo Bị gián đoạn |
| Agent, quét xong mà chưa ghi kết quả | Đang chạy | Bị gián đoạn. Phát hiện đã xếp hàng trong lúc quét vẫn được gửi |
| Agent Gateway, trước `Ack` của kết quả | Trạng thái cũ | Agent gửi lại lô, quy tắc giữ chỗ của 06.1 |
| Agent Management, đã ghi kết quả mà chưa báo offset | Đã đổi | Đọc lại bản tin, không đổi gì |
| Phiên bị thay giữa lúc gửi | Đã gửi | Phiên mới lấy lệnh. Phiên cũ gọi `FetchCommands` bị từ chối, và giữ chỗ uplink của nó cũng bị từ chối, nên không xác nhận thay được |

Agent chỉ quét hai lần cùng một mã khi Máy bị khôi phục về ảnh đĩa (máy ảo) chụp trước lúc bắt đầu quét, và lệnh còn hạn. Không chặn trường hợp này vì hậu quả chỉ là một lần quét thừa; trạng thái lệnh không đổi.

### 10.2 Phần phụ thuộc bị lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy gì |
| --- | --- | --- |
| PostgreSQL của Agent Management dừng | Không tạo, không huỷ, không lấy lệnh. Consumer chờ và thử lại; kết quả lệnh nằm trên topic tới 7 ngày, báo cáo quét 72 giờ | 503; lệnh đang chạy giữ trạng thái cũ, rồi tự cập nhật. Lúc server ngừng không tính là Agent im lặng (mục 5.3) |
| PostgreSQL dừng quá 7 ngày | Kết quả hết hạn lưu trên topic | Lệnh thành Không rõ kết quả |
| Redpanda dừng khi tạo lệnh | Lệnh đã lưu. Phát thông báo hỏng thì ghi log | Lệnh ở Chờ gửi, tới Agent ở lần đối chiếu kế tiếp, không quá 90 giây |
| Redpanda dừng khi Agent báo kết quả | Gateway trả `RETRY_LATER`, Agent giữ bản ghi | Trạng thái chậm cập nhật |
| Topic `agent.cmdresult` bị xoá rồi tạo lại | Consumer tự đọc topic mới. Bản tin chưa đọc thì mất | Lệnh thành Không rõ kết quả sau 24 giờ |
| Agent Gateway dừng | Agent nối lại Gateway khác hoặc chờ | Lệnh ở Chờ gửi hoặc Đã gửi. Dừng quá 24 giờ thì lệnh Đã nhận, Đang chạy hiện Không rõ kết quả; kết quả tới sau vẫn được ghi |
| Agent Management dừng | API trả lỗi; Gateway không đối chiếu được, phiên theo quy tắc 06.1 | 503 |
| Identity & Access dừng | Không kiểm được phiên | 503 hoặc đăng nhập lại, như các trang khác |
| Alert Management dừng | Không ảnh hưởng lệnh | Mở ngược về cảnh báo thì trang cảnh báo báo lỗi |
| Vector hoặc ClickHouse dừng | Không ảnh hưởng lệnh | Sự kiện quét tới muộn trong trang Sự kiện |
| Kiểm toán không ghi được | Không tạo, không huỷ. Thu hồi khẩn cấp và CLI `cert revoke` vẫn chạy (mục 5.4) | 503, không có lệnh nào |
| Đĩa của Agent đầy | Lúc nhận: Agent không ghi được mã nên không xác nhận. Lúc quét xong: Agent giữ kết quả trong bộ nhớ và ghi lại mỗi phút | Lệnh ở Đã gửi, gửi lại mỗi 60 giây tới hạn, rồi thành Không rõ kết quả sau thêm 24 giờ. Đã quét xong thì kết quả tới khi có chỗ |
| Hàng đợi của Agent đầy | Kết quả nằm trong sổ lệnh, xếp lại khi có chỗ (mục 7) | Trạng thái chậm cập nhật |
| Bộ quét của Agent treo | Agent dừng lần quét sau 1 giờ đứng yên. Agent không tự dừng được thì server kết thúc lệnh sau 7 ngày (Đ10) | Lỗi, lý do bộ quét; hoặc Không rõ kết quả |
| Một Agent gửi dồn kết quả | Gateway giữ ở 600 bản ghi mỗi phút (mục 6.4) | Máy khác không bị chậm |
| Agent gửi bản ghi hỏng hoặc giả mã của Máy khác | Đếm, ghi log, bỏ qua | Không đổi |

### 10.3 Khôi phục database

Người vận hành phải chọn trước cách xử lý lệnh đang chờ, bằng biến `EDR_RESTORE_COMMANDS` của `scripts/lab-restore.sh` (Đ9). Thiếu biến này thì script thoát ngay, chưa dừng dịch vụ nào. Biến chỉ bắt buộc khi khôi phục Agent Management; sao lưu và khôi phục Alert Management giữ nguyên cách hiện nay.

- `cancel`: Chờ gửi thành Đã huỷ, Đã gửi thành Không rõ kết quả vì có thể Agent đã quét, đều kèm lý do `database_restored`. Dùng khi không chắc; muốn quét thì tạo lại lệnh.
- `keep`: gửi tiếp mọi lệnh còn hạn, **kể cả lệnh đã bị huỷ sau lúc sao lưu**. Lệnh quá hạn không được giữ, bộ dọn kết thúc nó như thường (mục 5.3).

Chọn trước để script chạy một mạch tới cuối. Nếu dừng giữa chừng chờ người chọn thì trong lúc đó mọi Agent mất kết nối. Phần đổi so với quy trình đang có, theo thứ tự:

1. **Nạp bản sao.** Trước khi dừng dịch vụ, với cả bản sao của Alert Management, đọc thử hết tệp bằng `pg_restore -f /dev/null`, và so dòng `dbname` của `pg_restore -l` với database sẽ nạp để không nạp nhầm bản sao của dịch vụ khác. Sai một trong hai thì thoát, chưa đụng gì. Rồi trong một giao dịch `psql`: `DROP SCHEMA public CASCADE`, `CREATE SCHEMA public AUTHORIZATION pg_database_owner`, và nội dung do `pg_restore -f -` in ra. Lỗi SQL thì database giữ nguyên. Lệnh `COMMIT` chỉ được gửi sau khi `pg_restore` đọc xong tệp, nên nó chết giữa chừng thì cả giao dịch bị bỏ.
   - Đọc thử trước để tệp bị cụt bị phát hiện khi dịch vụ còn chạy.
   - Thiếu `AUTHORIZATION` thì role migration mất quyền trên schema.
   - Không dùng tiếp `pg_restore --clean` như hiện nay, vì nó không nạp được bản sao chụp trước migration `00024`: hai bảng mới có khoá ngoại tới `agent` mà bản sao không biết để xoá.
2. **Migration và phạm vi chặn** như hiện nay.
3. **Đưa hai group mới về đầu topic** bằng `rpk group seek <group> --to start --topics <topic> --allow-new-topics`, dùng danh tính của `redpanda-config`. Trước đó chờ group không còn thành viên, tối đa 60 giây. Sau đó đọc lại: mọi partition phải có CURRENT-OFFSET bằng LOG-START-OFFSET, sai thì dừng. Không dựa vào mã thoát, vì `rpk` thoát 0 cả khi từ chối.
4. **Xử lý lệnh đang chờ** bằng `edr-agent-management command restored keep|cancel` khi dịch vụ còn dừng. Lệnh in từng lệnh (mã, Máy, người tạo, giờ tạo, trạng thái mới) và ghi kiểm toán. Từ ticket 26, lệnh này cũng bỏ mốc "bắt đầu đi sau" của mọi Máy trong cùng giao dịch (câu 5, [LLD 9.14 mục 3.6](09-14-dashboard-va-so-lieu-theo-ngay.md#36-ghi-mốc)): bản sao không biết Máy đã làm gì sau lúc sao lưu. Từ Phase 6, lệnh này còn khoá mọi việc nâng cấp Agent tới khi Administrator mở, xoá mọi dấu xác nhận hạ phiên bản Agent, đưa các lần nâng cấp đang dở hay đã xong về "Đang chờ" và bỏ kết quả cũ khỏi bộ đếm tự ngừng ([06.21 mục 10](21-nang-cap-agent.md#10-hạ-phiên-bản-và-khôi-phục-database)); bỏ qua nó thì có Máy tự hạ, hoặc tự lên lại một bản vừa bị bỏ. Nó cũng giữ lại bản bộ nhận diện đang thử và tạm dừng bản đang phát hành tới khi Administrator xem ([06.20 mục 27.3](20-update-service.md#273-khôi-phục-database)), và quên những lần lớp bảo vệ bị tắt chưa kịp cảnh báo có trong bản sao ([LLD 9.4 mục 20](09-04-ket-qua-bao-ve-tai-may.md#20-cộng-dồn-15-phút)); hai việc này chưa có mã, làm ở ticket 19 và 20.
5. **Mở lại cả bốn dịch vụ.** Consumer đọc lại 7 ngày kết quả lệnh và 72 giờ báo cáo quét. Phần đã áp giữ nguyên trạng thái và số liệu, phần database đã quên được ghi lại.

| Lúc sao lưu, lệnh ở | Từ đó tới lúc sự cố | Sau khi khôi phục |
| --- | --- | --- |
| Chưa tạo | Agent đã quét | Kết quả đọc lại là `unknown_command`: đếm, ghi log. Agent không quét lần hai. Lệnh biến mất khỏi Console |
| Chưa tạo | Chưa gửi, Máy đang tắt | Lệnh mất, Máy không quét |
| Chờ gửi | Agent đã quét xong | Bước 5 đưa lệnh về Xong, dù đã chọn `keep` hay `cancel`. Quá 7 ngày thì kết quả không còn trên topic: `keep` ra Hết hạn, `cancel` giữ Đã huỷ |
| Chờ gửi | Đã bị người dùng huỷ | `cancel`: vẫn Đã huỷ. `keep`: sống lại và được gửi |
| Đang chạy | Agent đã quét xong | Bước 5 đưa lệnh về Xong. Quá 7 ngày thì thành Không rõ kết quả |
| Tạo sau khi khôi phục | | Mã mới, Agent chưa có, chạy bình thường |

Với `keep`, server có thể gửi lại một lệnh Agent đã quét trước khi consumer đọc tới kết quả. Agent đã có mã nên chỉ báo lại kết quả cũ.

Bản ghi kiểm toán của lệnh đã biến mất vẫn còn ở Identity & Access (ADR 0014), nên tra được ai đã tạo. Sau khi khôi phục, người vận hành lọc trang Kiểm toán theo `agent_command.create` và `agent_command.cancel` từ giờ sao lưu để biết lệnh nào cần tạo lại. Huỷ đăng ký, thu hồi, cấp lại bí mật và thu hồi token cũng phải làm lại: bảy hành động ở [LLD 9.7 mục 11](09-07-vong-doi-agent.md#11-hành-vi-khi-lỗi). `command restored` ghi thêm giờ khôi phục vào `agent_restore_mark` để đối chiếu mã gỡ.

Database trở về bản cũ khi dịch vụ **vẫn chạy** là trái quy trình ở ADR 0011. Khi đó không có bước 3 nên lệnh đang chạy trong bản sao thành Không rõ kết quả sau 24 giờ; Agent vẫn không quét lần hai.

## 11. Cấu hình, số đo, triển khai

**Cấu hình.** Các dịch vụ không có biến môi trường mới. `scripts/lab-restore.sh` có thêm biến bắt buộc `EDR_RESTORE_COMMANDS` khi khôi phục Agent Management (mục 10.3). Các ngưỡng là hằng số có tên trong mã: 100 bản cài một yêu cầu, hạn 1 giờ–7 ngày, im lặng 24 giờ, trần 7 ngày cho lệnh Agent đã nhận, lượt quét hạn 30 giây, 1 giờ hoạt động liền trước khi xét im lặng, 600 bản ghi luồng 5 mỗi phút mỗi Agent, lưu 365 ngày. Test đổi chúng qua tham số và đồng hồ tiêm vào.

| Số đo của Agent Management | Ý nghĩa | Cần chú ý khi |
| --- | --- | --- |
| `edr_agent_command_open{state}` | Số lệnh chưa kết thúc | |
| `edr_agent_command_receive_seconds` | Từ lúc tạo tới lúc Agent Management áp bản ghi đầu tiên, cùng một đồng hồ, có một mốc đúng 5 giây. Chỉ tính Agent đang online lúc tạo | p95 trên 5 giây |
| `edr_agent_command_ended_total{state}` | Số lần một lệnh vào trạng thái kết thúc; đổi từ Không rõ kết quả sang Xong thì đếm cả hai | `unknown` tăng |
| `edr_agent_command_records_skipped_total{topic,reason}` | Bản tin bị bỏ: `unknown_command`, `wrong_agent`, `invalid` và mã lỗi header | `wrong_agent` lớn hơn 0; loại khác tăng liên tục |
| `edr_agent_command_consumer_retries_total{topic}` | Số lần chờ PostgreSQL | Tăng liên tục |

Agent Gateway thêm `edr_agent_gateway_command_result_throttled_total`: số lô bị trả `RETRY_LATER` vì quá trần của một Agent.

Prometheus thêm các tên trên vào danh sách giữ lại của job tương ứng.

**Thứ tự nâng cấp:**

1. `redpanda-config`: topic `agent.cmdresult` và quyền. Bước cấp quyền PostgreSQL: hạn giao dịch 30 giây của role runtime (mục 4.3).
2. Agent Management (migration `00024`) và Event normalize. Gateway cũ không gửi khả năng nên mọi Agent còn là "chưa hỗ trợ".
3. Agent Gateway. Phiên mở lại, khả năng được lưu.
4. Identity & Access, API Gateway và Console.
5. Agent.

Event normalize cũ gặp hai trường mới của `ScanReport` thì bỏ qua và ghi `type_id` 0, nên thứ tự với Agent không quan trọng.

**Đường lùi**, theo thứ tự ngược lại:

| Lùi | Hệ quả |
| --- | --- |
| API Gateway, Console | Không tạo được lệnh mới; lệnh cũ vẫn chạy |
| Agent Gateway | Lệnh Chờ gửi không đi, thành Hết hạn. Agent giữ kết quả chưa gửi tới khi có Gateway mới |
| Agent Management | Bản cũ chạy được trên lược đồ mới. Không ai áp kết quả hay quét hạn; bản mới quay lại thì đọc tiếp từ offset cũ: kết quả lệnh trong 7 ngày, báo cáo quét trong 72 giờ, quá nữa thì "Lần quét gần nhất" có thể đứng ở lần cũ. Thu hồi trong lúc này không kết thúc lệnh, nhưng lệnh cũng không gửi được vì phiên bị từ chối, và sẽ Hết hạn hoặc Không rõ kết quả |
| Migration `00024` | Mất lịch sử lệnh. Agent còn mã cũ nên không quét lại |

## 12. Kiểm thử

Hai seam đã chốt ở spec: **(1)** lab, Agent giả lập vào, API Gateway và Console ra; **(2)** phiên Agent gRPC một đầu, gRPC quản trị đầu kia, PostgreSQL và Redpanda thật, đồng hồ tiêm vào.

| Seam | Kịch bản | Dấu hiệu đúng |
| --- | --- | --- |
| Unit | Hàm chuyển trạng thái (mục 5.2): mọi cặp trạng thái đang có × trạng thái Agent báo | Đúng bảng 5.1; áp lại một bản ghi không đổi trạng thái và số liệu; dãy có một kết quả thật thì mọi thứ tự ra cùng trạng thái và số liệu cuối |
| HTTP | API Gateway với Agent Management giả, theo mẫu `alerts_test.go`: từng dòng ở bảng lỗi mục 6.5, thân 64 KiB | Đúng mã HTTP và mã lỗi |
| 2 | Tạo lệnh cho Agent online | Agent nhận frame; trạng thái đi tới Xong với đúng số tệp ngay ở bản tin cuối (Đ3) |
| 2 | Dừng Agent Management, Gateway, Agent ở từng dòng của mục 10.1 | Đúng một lần quét, đúng trạng thái cuối |
| 2 | Bỏ thông báo `agent.downlink`; Redpanda dừng lúc tạo | Agent nhận trong 90 giây |
| 2 | Phiên bị thay giữa lúc lấy lệnh | Phiên cũ bị từ chối, phiên mới nhận lệnh |
| 2 | Huỷ và `FetchCommands` cùng chờ một khoá dòng, theo cả hai thứ tự | Huỷ tới trước: đã huỷ, Agent không nhận. Lấy lệnh tới trước: 409, Agent nhận |
| 2 | Bản ghi kết quả đảo thứ tự, trùng, tới sau Không rõ kết quả, Hết hạn, Đã huỷ | Kết quả thật đầu tiên thắng (mục 5.2) |
| 2 | Bản tin sai header, sai Protobuf, mã không có, mã của Agent khác, `detail` không phải UTF-8, có byte NUL và dài 5.000 ký tự, `scan_id` dài 200 KiB, `command_id` của báo cáo quét không phải UUID | Bản tin sau vẫn được đọc; số đo đúng loại; trạng thái và số tệp vẫn được áp; phiên và luồng không dừng |
| 2 | PostgreSQL dừng 5 phút khi có kết quả chờ (Đ8) | Không mất bản tin; tiếp tục khi có lại |
| 2 | Xoá rồi tạo lại `agent.cmdresult` | Consumer tự đọc topic mới |
| 2 | Redpanda dừng lúc Agent báo kết quả | `RETRY_LATER`; kết quả tới sau, không mất |
| 2 | Agent Management, PostgreSQL hoặc Redpanda ngừng 25 giờ khi có lệnh Đang chạy; consumer `agent.scan` lỗi quyền liên tục | Lệnh không thành Không rõ kết quả trong giờ đầu sau khi mở lại; lỗi của consumer kia không chặn lượt quét |
| 2 | Agent treo có lệnh Đã gửi, không gửi frame nào | Phiên vẫn đóng sau 180 giây |
| 2 | Một Agent gửi dồn 10.000 bản ghi luồng 5 | Bị `RETRY_LATER`, không dừng luồng; Agent khác vẫn nhận kết quả trong 5 giây |
| 2 | Bộ quét đứng yên 1 giờ; Máy ngủ 10 giờ giữa lúc quét; Agent báo Đang chạy đều quá 7 ngày (Đ10) | Lỗi, lý do bộ quét; quét tiếp và Xong; Không rõ kết quả và tạo được lệnh mới |
| 2 | Đĩa Agent đầy lúc nhận lệnh; đĩa đầy hoặc hàng đợi đầy lúc quét xong, rồi có chỗ | Không quét, lệnh ở Đã gửi; lệnh thành Xong |
| 2 | Agent tạo hàng đợi mới khi kết quả chưa được `Ack` | Kết quả vẫn tới |
| 2 | Agent khai 33 loại lệnh và không khai hỗ trợ mã gỡ | Phiên vẫn mở, lệnh vẫn tới |
| 2 | Hạn 1 giờ: bật lại sau 30 phút và sau 2 giờ; đồng hồ Máy lệch một ngày; đồng hồ Gateway nhanh 4 phút | Quét; Hết hạn; hai đồng hồ lệch không đổi kết quả |
| 2 | Agent đã nhận rồi dừng, mở lại sau khi quá hạn (Đ4) | Không quét, Bị gián đoạn, đúng lý do |
| 2 | Đã gửi mà không có xác nhận (Đ5): hạn 7 ngày, nối lại ngày thứ 3; hạn 1 giờ, tạo lệnh mới sau 2 giờ; hạn 1 giờ, không ai làm gì | Gửi lại cùng mã; tạo được lệnh mới, lệnh cũ là Không rõ kết quả; thành Không rõ kết quả sau 24 giờ im lặng |
| 2 | Quét kéo dài 30 giờ, Agent báo lại mỗi 6 giờ | Vẫn Đang chạy |
| 2 | Hai người tạo cùng lúc cho một Máy; hai yêu cầu chung 50 Máy ngược thứ tự | Một lệnh mỗi Máy; không deadlock |
| 2 | Gửi lại cùng `batch_id`; cùng ID khác nội dung; cùng ID khác người | Kết quả cũ; 409; 409 |
| 2 | 100 Máy có bản cũ, đang quét, đã thu hồi, đã thay bản cài, ngoài phạm vi; 101 và 300 Máy | Đủ năm loại kết quả, đúng lý do; `COMMAND_TOO_MANY_TARGETS` |
| 2 | Người nhóm A gửi `agent_id` của nhóm B đang có lệnh Đã gửi quá hạn | `out_of_scope`; lệnh của nhóm B không đổi |
| 2 | Thu hồi khẩn cấp, thay bản cài, CLI khi có lệnh Chờ gửi và lệnh Đang chạy; làm lại với kiểm toán hỏng | Đã huỷ và Không rõ kết quả kèm lý do, cùng giao dịch; chứng chỉ vẫn bị thu hồi ở hai đường khẩn cấp và CLI; kiểm toán của thu hồi khẩn cấp được ghi bù khi kho lành lại |
| 2 | Thu hồi chạy đua với tạo lệnh | Không còn lệnh Chờ gửi nào cho Agent đã thu hồi |
| 2 | Kiểm toán hỏng lúc tạo và lúc huỷ | 503, không có lệnh, không đổi trạng thái |
| 2 | Chuyển Agent sang nhóm khác bằng SQL (Đ6; chưa có API tới Đợt 2); cài lại Máy bằng token của nhóm khác | Lệnh cũ theo nhóm mới; lệnh của bản cài cũ ở lại nhóm cũ |
| 2 | Mở bằng ID, huỷ, lọc theo nhóm, theo Máy, theo đợt, theo cảnh báo với tài khoản giới hạn nhóm | Lệnh ngoài phạm vi không lộ ra ở đường nào; mở, huỷ và lọc theo nhóm có dòng kiểm toán thất bại |
| 2 | Gọi thẳng gRPC với vai trò Read-only | `PERMISSION_DENIED` ở hai RPC ghi |
| 2 | Trang danh sách khi có lệnh mới chen vào | Không lặp, không sót |
| 2 | Lệnh đủ 365 ngày; lệnh chưa kết thúc cũ hơn 365 ngày (Đ7) | Bị xoá; được giữ |
| 2 | Agent bản cũ; Gateway bản cũ nhận loại thông báo mới; luồng 5 bị `UNSUPPORTED_VERSION` rồi Gateway mới quay lại | Không có frame lạ; phiên không đóng; kết quả được gửi |
| Vector | `scan_report` có nguồn lệnh, nguồn lịch, không có nguồn | `type_id` 1, 2, 0; có `command_uid` ở ca đầu |
| 2 | Báo cáo quét trùng, muộn, thiếu giờ, của Agent bản cũ | `last_scan` là lần mới nhất, không có giờ năm 1970 |
| 2 | Cắt kết nối của một giao dịch đang giữ khoá mà không đóng TCP | Khoá nhả sau 30 giây, lệnh khác chạy tiếp |
| 1 | Khôi phục database (Đ9): từng dòng ở bảng mục 10.3 với `keep` và với `cancel`; thiếu `EDR_RESTORE_COMMANDS`; cắt `agent.cmdresult` bằng `rpk topic trim-prefix` trước khi khôi phục; group chưa từng đọc bản tin nào; group còn thành viên | Không quét lần hai; thoát ngay và dịch vụ còn chạy; server gửi lại, Agent chỉ báo lại kết quả cũ; chạy tới cuối; script dừng, không đi tiếp |
| 2 | Database lùi về lúc lệnh Đang chạy, kết quả không còn trên topic | Không rõ kết quả sau 24 giờ, tạo được lệnh mới |
| 1 | Bản sao chụp trước `00024` nạp vào database sau `00024`; bản sao bị cắt cụt; bản sao của Alert Management | Nạp được, migration chạy lại được; hai ca sau thì script thoát, dịch vụ còn chạy, database giữ nguyên |
| 1 | Dừng Alert Management, Vector và ClickHouse rồi quét; dừng Agent Management rồi mở trang Lệnh | Lệnh vẫn Xong; trang báo lỗi và giữ dữ liệu đã tải |
| 1 | `lab-smoke`: quét KT-05 từ đầu tới cuối | Xong, có số tệp; cảnh báo từ phát hiện vẫn có như Phase 3 |
| 1 | `lab-console`: trang Máy, cảnh báo, nhiều Máy có Máy đã có lệnh, đổi kiểu quét sau một lần gửi lỗi, huỷ, Read-only (Đ1), bàn phím | Đạt; Read-only gọi thẳng API nhận 403 |
| 1 | `lab-upgrade`: nâng từ cuối Phase 3 và lùi lại | Agent cũ gửi sự kiện suốt quá trình |
| 1 | 200 lần bấm quét với Agent online | p95 của `edr_agent_command_receive_seconds` không quá 5 giây |

Trường `last_command_seq` (Đ2) có một ca: Agent gửi số bất kỳ, server gửi lệnh như thường. Không thử riêng: database lùi về bản cũ khi dịch vụ vẫn chạy (trái quy trình của ADR 0011), PostgreSQL dừng quá 7 ngày (chỉ là hạn lưu của topic), Identity & Access dừng (cơ chế chung của mọi trang), Agent Gateway dừng (đã nằm trong ca dừng từng bước).

## 13. Tài liệu sửa sau khi duyệt

- [04.3](../03-kien-truc-backend.md): mục 9.3 bước 5, 8, 9, 10; mục 9.4 (Agent Management đọc `agent.scan`); mục 11.3; mục 12.1 (topic, group), 12.2 (hạn lưu 365 ngày), 12.3 (Gateway nhận luồng 5); mục 16 (quy trình khôi phục); mục 18. Dòng Hiện trạng sửa ở ticket 12.
- [06.1](01-giao-tiep-agent-server.md): khối `uplink.proto`, `agent_downlink.proto`; quy tắc `UNSUPPORTED_VERSION` và trần 600 bản ghi của luồng 5; `last_command_seq`; quy trình khôi phục (Q50). Cùng `lab/mtls/uplink.proto`.
- [06.4](04-luoc-do-su-kien.md): khối `scan.proto`, ánh xạ Scan Activity, bảng quyền trên bus ở mục 1.
- [06.11](11-dang-ky-agent.md): khối `agent_management.proto`, `agent_administration.proto`; kết thúc lệnh khi thu hồi và thay bản cài; CLI `cert revoke` ghi kiểm toán.
- [06.23](23-danh-tinh-va-quan-tri.md): mục 1.2 đổi "đề xuất" thành đã chốt và sửa "lệnh Agent chưa nhận" thành "lệnh chưa gửi"; mục 3 thêm bốn tuyến, cùng OpenAPI nháp `.scratch/phase-1-danh-tinh/06-23-openapi.yaml`.
- [Kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md): việc 4.2 còn ghi `command_seq` và nối lệnh qua `scan_id`; bảng quyết định của Phase 4 còn ghi "LLD chưa viết".
- `CODING_STANDARDS.md`: ngoại lệ thứ bảy (Đ8).
- `GLOSSARY.md`: thêm **Đợt lệnh** (các lệnh tạo trong một yêu cầu); **Lệnh** và **Bị gián đoạn** thêm trường hợp đã nhận mà quá hạn trước khi chạy (Đ4); **Không rõ kết quả** thành "lệnh đã gửi xuống mà server thôi chờ kết quả, vì Agent im lặng quá lâu, không báo được nữa, hoặc database được khôi phục".
- `buf.yaml`, `scripts/proto-sync.sh`: ngoại lệ `reserved`; bản chép của `agent_command.proto` ở tài liệu này.
- [Spec Phase 4](../../.scratch/phase-4-policy-lenh/spec.md): Đ3, Đ4, Đ5, Đ10, lệnh đã gửi khi thu hồi, và loại kết quả thứ năm.
- Ticket: 03 (nhận từ 04 việc tạo topic và consumer kết quả; trạng thái hiện ở trang chi tiết lệnh), 04 (nhận từ 08 lần quét gần nhất), 05 (Agent tự dừng bộ quét, trần 600 bản ghi mỗi phút), 06 (Đ4, Đ5, trần 7 ngày, xoá theo hạn lưu), 07 (lệnh đã gửi khi thu hồi), 09 và 10 (loại thứ năm, trần 100 ở hộp thoại, khi nào chuyển sang trang Lệnh), 11 (chọn `keep` hay `cancel`, bản sao cũ hơn migration). `scripts/lab-smoke.sh` và `scripts/lab-events.sh` phải truyền `EDR_RESTORE_COMMANDS`.

## 14. Thứ tự làm

| Bước | Kết quả | Ticket |
| --- | --- | --- |
| 1 | Agent giả lập nghe frame bất cứ lúc nào, giữ phiên lâu dài | 02 |
| 2 | Migration, tạo lệnh, `FetchCommands`, frame `Command`, bản ghi `RECEIVED`, nút Quét ngay, trang chi tiết lệnh tự làm mới, địa chỉ mở thẳng một Máy. Topic và consumer kết quả có từ bước này để hiện được Đã nhận | 03 |
| 3 | Đang chạy, Xong, Lỗi; `agent.scan` và lần quét gần nhất; VRL | 04 |
| 4 | Dừng từng bước, gửi lại, Bị gián đoạn, trần cho một Agent | 05 |
| 5 | Hạn, im lặng, trần 7 ngày, kết quả muộn, xoá theo hạn lưu | 06 |
| 6 | Huỷ, kết thúc lệnh khi thu hồi, nút Huỷ ở trang chi tiết | 07 |
| 7 | Danh sách lệnh và bộ lọc, lịch sử lệnh trên trang Máy | 08 |
| 8 | Nhiều Máy, gửi lại cùng yêu cầu | 09 |
| 9 | Từ cảnh báo | 10 |
| 10 | Khôi phục database | 11 |
| 11 | Nghiệm thu đợt | 12 |

## 15. Việc còn mở

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Mười điểm cần duyệt** ở mục 1.2. **Đã chốt** (người dùng, 25/12/2026): duyệt cả mười. | Mục 1.2 | Người dùng | Trước ticket 02 |
| 2 | **Agent thật có tính được giờ server qua đồng hồ đơn điệu, kể cả lúc Máy ngủ không.** Agent giả lập làm được. Không làm được thì Đ4 chỉ kiểm được ngay sau khi mở phiên. Cũng cần biết bộ quét có báo được tiến độ trong một tệp lớn và có dừng được khi treo không (Đ10). | Mục 7 | Đội Agent | Khi có Agent thật |
| 3 | **Trần số lệnh trong một lần `FetchCommands`.** Đợt 1 có nhiều nhất một lệnh mỗi bản cài. Lệnh khôi phục tệp có thể nhiều hơn. **Đã chốt** (người dùng, 26/12/2026, [LLD 9.4 mục 6.1](09-04-ket-qua-bao-ve-tai-may.md#61-đường-đi)): tối đa 20 lệnh mỗi lần, còn nữa thì Gateway hỏi tiếp. | Mục 6.3 | Người viết | LLD Đợt 3 (ticket 26) |

## 16. Kiểm tra bản nháp

**Đã chạy (25/12/2026)**, mọi khối trích thẳng từ tài liệu này sau khi sửa theo review, trên container dùng một lần:

- **SQL**, PostgreSQL 16.16 đã có migration `00001`–`00023`. Migration `00024` chạy lên, xuống, lên lại bằng role migration. Các câu ở mục 4.2, 5.3, 5.4 chạy bằng role `agent_management_runtime`:
  - Hai người tạo cùng lúc cho một Máy: 30 lượt, mỗi lượt một lệnh. Hai yêu cầu chung 50 Máy ngược thứ tự: 20 lượt, không deadlock. Bốn lần gửi cùng `batch_id` song song: cùng một kết quả.
  - Huỷ chạy đua với lấy lệnh: 200 lượt, 151 lượt huỷ được và không có lệnh nào được trả, 49 lượt đã gửi. Thu hồi chạy đua với tạo lệnh: 100 lượt, không sót lệnh nào chưa kết thúc.
  - Gộp câu (2) và (3) của mục 4.2 thì vẫn thấy chứng chỉ còn hiệu lực sau khi nó đã bị thu hồi. Vì vậy phải tách hai câu.
  - Chín ca hạn, im lặng và trần 7 ngày ra đúng trạng thái ở mục 5.1. Đủ năm loại kết quả từng Máy. Người ngoài nhóm không đổi được lệnh của nhóm khác. Thu hồi kết thúc cả bốn trạng thái chưa xong, kể cả khi dòng kiểm toán lỗi. Role runtime không sửa được hạn, người tạo và băm yêu cầu.
  - Với 201.347 lệnh và 2.815 Agent: hai câu quét hạn dưới 1 ms, trang danh sách trong trường hợp xấu nhất (nhóm không có lệnh nào) 0,7 giây. Với 141.625 lệnh, tính `commands_waiting` cho 256 phiên đều có hỗ trợ mất 19 ms.
- **Khôi phục**: bản sao chụp trước `00024` nạp vào database sau `00024` theo cách ở mục 10.3 bước 1. Lược đồ và quyền giống hệt bản gốc, migration `00024` chạy lại được, lỗi giữa chừng thì database giữ nguyên. Cách hiện nay báo lỗi khoá ngoại. Cắt cụt bản sao ở 24 chỗ thì bước đọc thử chặn cả 24.
- **Protobuf** ghép vào bản chép của `proto/`, buf 1.74.0: `buf lint` và `buf build` đạt. `buf breaking` chỉ báo `RESERVED_MESSAGE_NO_DELETE` trên `GatewayFrame`; thêm ngoại lệ ở mục 6.1 thì đạt. Có ngoại lệ rồi, thử xoá một trường và đổi kiểu một trường trong cùng tệp vẫn bị báo.
- **VRL** ghép vào bản chép của `event-normalize-scan.vrl`, Vector 0.54.0 với descriptor mới: một ca cho ba nguồn ở mục 6.2 và cả 16 ca đang có đều đạt. Descriptor cũ đọc được báo cáo có trường mới, ra `type_id` 0.
- **Redpanda** v26.3.1, do review chạy: `rpk group seek` trả mã 0 kể cả khi bị từ chối vì group còn thành viên; lệnh ở mục 10.3 bước 3 đặt được offset cho cả group chưa từng đọc; topic xoá rồi tạo lại thì group đọc từ đầu topic mới.

**Review độc lập (25/12/2026), ba vòng.** Vòng một: một agent soát cả tài liệu, rồi bốn agent soát theo bốn góc (sự cố và tranh chấp, khớp với mã, quyền và trần, đủ yêu cầu). Vòng hai, trên bản đã sửa: ba agent (thiết kế có đúng không, người viết mã, người duyệt). Vòng ba: hai agent chỉ tìm lỗi mất dữ liệu, sai quyền, kẹt và chỗ mâu thuẫn. Mỗi phát hiện của các agent chia góc được một agent khác kiểm lại. Không có lỗi nghiêm trọng. Đã sửa, mỗi lỗi có ca ở mục 12:

- Vòng một: lệnh kẹt khi bộ quét treo, đổi được lệnh của nhóm khác, dữ liệu của Agent không có trần, một Agent làm chậm mọi Agent, lúc server ngừng bị tính là im lặng, bản sao cũ không nạp được, script khôi phục dừng giữa chừng, thiếu kiểm toán khi từ chối.
- Vòng hai: bản sao bị cụt làm database bị ghi dở, group chưa từng đọc làm script dừng nhầm, lệnh kết thúc vì thu hồi không nói lý do, lỗi của consumer khác chặn lượt quét im lặng.
- Vòng ba: không còn lỗi mất dữ liệu, sai quyền hay kẹt ở mức vừa trở lên. Đã sửa: Máy ngủ khi đang quét bị báo Lỗi, đĩa đầy lúc quét xong, nạp nhầm bản sao của dịch vụ khác, và 12 chỗ chữ không khớp nhau.

**Đã chạy với mã thật (25/12/2026, ticket 05–12)**, trên lab Compose với Agent giả lập:

- **Thời gian** (Q32): 200 lệnh cho bốn Agent online, cả 200 tới Agent trong 5 giây. Chặn quyền ghi `agent.downlink` để mất thông báo: ba lần đo, Agent nhận sau tối đa 22, 18 và 18 giây, ngưỡng là 90.
- **Khôi phục** (mục 10.3): `keep` và `cancel`, mỗi lần có lệnh chờ gửi, đang chạy, đã huỷ và tạo sau lúc sao lưu. Không Máy nào quét lần hai. Script thoát khi thiếu lựa chọn, bản sao bị cụt hoặc của dịch vụ khác, và dừng khi group còn thành viên. Tắt đột ngột Agent Management thì script chờ group hết hạn phiên rồi đi tiếp.
- **Nâng cấp** (mục 11) từ cuối Phase 3: Agent bản cũ gửi sự kiện được sau từng bước, cả lúc nâng và lúc lùi. Bản sao chụp ở Phase 3 nạp được. Agent giữ kết quả qua lúc Gateway và Agent Management lùi về bản cũ.
- **Kho dừng**: Alert Management, Vector và ClickHouse dừng thì lệnh vẫn quét xong.

**Chưa chạy:** EDR Agent thật trên Windows (việc mở 2).

# Phần hai · Nhóm và policy

Từ đây là phần của Đợt 2 ([ticket 13](../../.scratch/phase-4-policy-lenh/issues/13-lld-nhom-va-policy.md)). **Đã duyệt** (người dùng, 25/12/2026). Số mục, số Đ và số việc mở chạy tiếp từ phần lệnh.

## 17. Mục tiêu và ranh giới của phần nhóm và policy

Administrator xếp Máy vào một cây nhóm, đặt lịch quét cho một nhóm, và biết Máy nào chưa theo. Phần này thêm:

| Phần | Người dùng làm được gì | Mục |
| --- | --- | --- |
| Cây nhóm | Tạo, đổi tên, dời, xoá nhóm; chuyển Máy sang nhóm khác | 22 |
| Policy | Đặt lịch quét, kế thừa, khoá, xem lịch sử, quay về bản cũ | 20 |
| Áp dụng | Thấy từng Máy Đã áp dụng, Đang chờ, Lỗi hay Agent chưa hỗ trợ | 21 |
| Lọc theo nhóm | Chọn nhóm cha thì thấy cả nhóm con, ở bốn trang | 23.4 |

Phần dễ sai nhất là **biết chắc Agent đang dùng đúng policy**. Policy của một Máy ghép từ nhiều nhóm, mỗi nhóm đổi lúc khác nhau, và database có thể lùi về bản sao cũ. Cách làm: server tính sẵn nội dung cuối cùng cho từng nhóm và lấy SHA-256 của nó làm phiên bản. Agent báo lại đúng chuỗi băm đó; khác thì gửi lại.

Không có container, topic hay luồng mới. Ngoài phạm vi: loại trừ quét, chặn ứng dụng, ngoại lệ tệp (Đợt 3, dùng lại khung ở đây), gán phạm vi nhóm cho người dùng trên Console, nhãn cho Máy, cảnh báo khi Máy lệch policy (Q18).

**Để nắm nhanh**, đọc mục 17, 18, 21, 24 và 26. Mục 20 và 23 là SQL và hợp đồng đầy đủ cho người viết mã.

### 17.1 Đã chốt

**Đã chốt** (người dùng, 25/12/2026).

| Q | Quyết định |
| --- | --- |
| 3, 31 | Một nhóm gốc "Toàn tổ chức", không xoá, không dời, bắt đầu với policy trống. Cây tối đa 5 tầng tính cả nhóm gốc. Nhóm phẳng hiện có thành con trực tiếp của nhóm gốc |
| 4 | Chuyển được một hoặc nhiều Máy. Máy nhận policy của nhóm mới, dữ liệu cũ giữ nhóm lúc nhận |
| 5 | Policy có ba mục. Đợt 2 làm lịch quét |
| 8 | Ba vai trò cùng xem. Chỉ Administrator sửa nhóm, policy và chuyển Máy |
| 14 | Lưu là áp dụng, sau khi xác nhận số nhóm và số Máy bị ảnh hưởng. Mỗi lần lưu là một phiên bản; quay về bản cũ tạo phiên bản mới |
| 15, 16 | Lịch quét của nhóm con thay trọn lịch của nhóm cha. Khoá một mục thì xoá giá trị riêng của các nhóm bên dưới, sau khi liệt kê và xác nhận |
| 17 | Chỉ xoá được nhóm không còn Máy, nhóm con và token còn hiệu lực. Tên nhóm đã xoá vẫn hiện ở dữ liệu cũ |
| 18, 25 | Bốn trạng thái áp dụng. Máy online quá 5 phút chưa áp bản mới thì đánh dấu chậm |
| 19 | Lọc theo nhóm cha gồm cả nhóm con |
| 27 | Lịch gồm kiểu quét, ngày trong tuần và giờ, theo giờ địa phương của Máy. Lịch bị lỡ thì chạy một lần khi Máy bật lại |
| 32 | Đổi policy nhóm gốc với 100 Agent online: tất cả báo đã áp dụng trong 60 giây. Mất thông báo: không quá 90 giây |

Spec còn chốt: nhóm con đặt được "không quét", khác với chưa đặt gì là kế thừa.

### 17.2 Các điểm duyệt cùng phần này

**Đã chốt** (người dùng, 25/12/2026) cả chín điểm, vốn là đề xuất của người viết.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ11 | Phiên bản của policy đích là **SHA-256 của nội dung**, không phải số đếm. Trường `policy_versions` có sẵn trong `Hello` bỏ không dùng. Đây là điểm (b) spec để lại | Dùng số đếm thì khôi phục database làm số lùi: Agent giữ "bản 9", server chỉ còn "bản 7" và không biết phải gửi lại. Policy ghép từ nhiều nhóm cũng không có một số đếm tự nhiên |
| Đ12 | Tên quyền: `groups.read`, `groups.write`, `policies.read`, `policies.write`, `machines.move`. `groups.read` mở thêm cho SOC Analyst và Read-only, hiện chỉ Administrator có | Hai vai trò kia không xem được trang Nhóm, trái với Q8 |
| Đ13 | Phạm vi nhóm của một người **không tự gồm nhóm con**: được cấp "Kế toán" thì chưa thấy "Kế toán kho". Sửa cây và policy cần tài khoản có phạm vi toàn bộ; chuyển Máy cần có cả nhóm cũ lẫn nhóm mới | Dời một nhóm vào dưới nhóm khác sẽ âm thầm cho thêm người xem dữ liệu của nó. Đổi lại, tạo nhóm con thì phải cấp quyền riêng cho nhóm đó |
| Đ14 | Kỳ quét đã qua **trước lúc Agent nhận lịch** thì không quét bù | Lưu lịch "12:30 hằng ngày" lúc 14:32 thì mọi Máy trong nhóm quét ngay giữa giờ làm. Đổi lại, Máy tắt từ trước lúc lưu tới sau giờ quét thì bỏ kỳ đầu, quét từ kỳ sau |
| Đ15 | Tên nhóm là duy nhất trong **cả cây**, như hiện nay. Xoá nhóm rồi thì tên dùng lại được; nhóm cũ hiện là "Kế toán (đã xoá)" | Chỉ cấm trùng giữa các nhóm cùng cha thì bảng Máy, token và cảnh báo có hai dòng "Kế toán" không phân biệt được |
| Đ16 | Khoá được một mục cả khi nhóm đó chưa đặt giá trị riêng: khoá giá trị đang có hiệu lực. Nhóm bên dưới mất cả giá trị riêng lẫn khoá riêng. Dời một nhóm vào dưới nhóm đang khoá cũng xử lý như vậy | Phải đặt lại đúng giá trị của nhóm cha rồi mới khoá được. Giữ khoá riêng ở dưới thì lúc mở khoá phía trên, nhóm con tự khoá lại mà không ai bấm |
| Đ17 | Khôi phục database thì mọi Máy về nhóm và policy của **bản sao** ngay khi dịch vụ mở lại, không hỏi người vận hành chọn. Thay đổi sau lúc sao lưu phải làm lại tay, tra từ trang Kiểm toán (mục 27.3) | Thêm bước chọn "tạm ngừng gửi policy" như Đ9: an toàn hơn, nhưng thêm một trạng thái cho cả hệ thống phải nhớ mở lại |
| Đ18 | Cây tối đa 1.000 nhóm đang dùng, và 2.000 nếu tính cả nhóm xoá trong 460 ngày gần nhất (sửa từ 400 ngày; người dùng, 26/12/2026, việc mở 7). Chạm trần 2.000 thì không tạo được nhóm mới tới khi nhóm xoá cũ nhất quá 460 ngày. Lịch sử policy giữ 365 ngày; bản hiện hành giữ mãi | Không trần thì trang Máy có thể vượt trần 4 MiB của gRPC, và lọc theo nhóm lỗi hẳn: ClickHouse từ chối danh sách trên khoảng 3.300 nhóm |
| Đ19 | Lần quét theo lịch bị ngắt vì Máy tắt thì quét lại **một** lần khi Máy bật lại; bị ngắt lần nữa thì bỏ kỳ đó. Khác với lệnh (Q11), vì lệnh có người theo dõi còn lịch thì không | Bỏ hẳn kỳ bị ngắt: Máy quét toàn bộ mỗi tuần mà khởi động lại giữa chừng thì cả tuần không được quét, không trang nào báo. Quét lại không giới hạn: Máy nào bị lần quét làm treo sẽ treo mãi |

**Đã chốt** (người dùng, 25/12/2026) cùng bốn điều sau, vì chúng thêm hoặc sửa hành vi ngoài spec:

- Trang Sự kiện **có thêm ô lọc nhóm**. Hiện trang này chưa lọc được theo nhóm, còn spec nói như đã có (mục 23.4).
- Chuyển một Máy đang chờ duyệt cài lại thì lần duyệt đầu báo "Máy vừa được chuyển nhóm" rồi tự cập nhật, xem lại và bấm duyệt lần nữa là được. Với mã hiện nay, yêu cầu đó không duyệt cũng không từ chối được tới khi hết hạn 24 giờ (mục 22.4).
- Agent xét giờ quét bằng **giờ server** đổi sang múi giờ của Máy, nên đồng hồ Windows sai không làm quét dồn hay ngừng quét (mục 24).
- Lệnh đang chờ một lần quét theo lịch thì trang Lệnh ghi rõ lý do (mục 23.1).

## 18. Ví dụ xuyên suốt của phần policy

```text
Toàn tổ chức            chưa đặt lịch
├── Kế toán             38 Máy, có KT-05 và KT-09
│   └── Kế toán kho     4 Máy
└── Nhân sự             12 Máy
```

Thứ Hai 28/12/2026, Administrator `hoa` đặt lịch cho nhóm Kế toán: quét nhanh, thứ Hai tới thứ Sáu, 12:30.

```text
14:32:00  hoa mở nhóm Kế toán           phiên bản 0, chưa đặt lịch
14:32:20  bấm Lưu, Console hỏi lại      2 nhóm, 42 Máy đổi lịch; 3 Máy có Agent chưa hỗ trợ
14:32:25  Agent Management              phiên bản 1; tính lại policy đích của hai nhóm, băm ra 9c1e…; ghi kiểm toán; commit
14:32:25  → agent.downlink              31 Agent đang online: "policy đổi", không kèm nội dung
14:32:26  Agent Gateway → AM            FetchPolicy cho phiên của KT-05, nhận nội dung và 9c1e…
14:32:26  Agent trên KT-05              ghi lịch xuống đĩa rồi báo "đang dùng 9c1e…"
14:32:28  Trang Nhóm                    31 Đã áp dụng, 8 Đang chờ (Máy tắt), 3 Agent chưa hỗ trợ
```

12:30 thứ Hai đã qua trước lúc KT-05 nhận lịch nên KT-05 không quét bù (Đ14). Thứ Ba 12:30, giờ của từng Máy, KT-05 quét và báo cáo ghi nguồn là lịch.

KT-09 cũng đã nhận lịch chiều thứ Hai rồi tắt. Nó lỡ kỳ thứ Ba và thứ Tư, bật lại 08:10 thứ Năm: quét **một** lần lúc 08:10, rồi quét kỳ thứ Năm lúc 12:30 như thường.

Tuần sau, Administrator khác đặt ở nhóm gốc "quét toàn bộ, Chủ nhật 02:00" và **khoá**. Console liệt kê "Kế toán sẽ mất lịch riêng: quét nhanh, thứ Hai–thứ Sáu, 12:30". Xác nhận xong, mọi Máy theo lịch Chủ nhật.

## 19. Đường đi của một thay đổi policy

```text
Console ─ REST ─► API Gateway ─ gRPC ─► Agent Management ──► PostgreSQL
                                          │      ▲      ▲      phiên bản của nhóm, policy đích của từng nhóm
                            agent.downlink│      │      │ ReportPolicy
                                          ▼      │      │
                                       Agent Gateway ───┘
                                          ▲ │ FetchPolicy
                             PolicyReport │ ▼ PolicyUpdate
                                         Agent
```

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Agent Management | Khoá cây, kiểm phiên bản, ghi phiên bản mới, tính lại **policy đích** của mọi nhóm bị ảnh hưởng, ghi kiểm toán. Một giao dịch (mục 20.3) |
| 2 | Agent Management | **Trả lời ngay sau commit.** Một goroutine nền phát `agent.downlink` loại `POLICY_CHANGED` cho tối đa 1.000 Agent đang online trong các nhóm đó, 100 Agent mỗi giây để không chiếm hết kết nối database của đường sự kiện. Agent còn lại nhận ở lần đối chiếu. Lần lưu tới trong lúc đang phát thì gộp vào lượt kế tiếp; Agent vừa chuyển nhóm (mục 22.4) đi cùng đường này và được báo trước. Phát trong RPC như lệnh thì 1.000 Agent mất 10 giây, vượt hạn 5 giây của API Gateway, và người dùng thấy lỗi dù đã lưu. Dịch vụ tắt thì bỏ phần chưa phát |
| 3 | Agent Gateway | Có thông báo, hoặc `OpenSession` hay `CheckSessions` trả `policy_waiting`, thì gọi `FetchPolicy` cho phiên đó |
| 4 | Agent Management | Kiểm phiên hiện hành, trả các mục mà chuỗi băm khác với bản Agent đang dùng. Trước khi trả, **xoá** báo cáo đang lưu của các mục đó (mục 21) |
| 5 | Agent Gateway | Đẩy một frame `PolicyUpdate` có số thứ tự trong stream |
| 6 | Agent | Ghi từng mục xuống đĩa, áp dụng, rồi báo `PolicyReport`: mỗi mục đang dùng bản nào, lỗi gì |
| 7 | Agent Gateway → Agent Management | `ReportPolicy`, chỉ cho báo cáo trả lời `PolicyUpdate` mới nhất của stream; báo cáo cũ hơn thì bỏ. Trạng thái áp dụng suy ra bằng phép so chuỗi băm (mục 21) |

Báo cáo đi bằng một frame riêng rồi một lời gọi RPC, như bí mật mã gỡ, không qua hàng đợi và bus như kết quả lệnh. Mất một báo cáo không cần gửi bù: server đã xoá báo cáo đang lưu từ bước 4 nên còn thấy lệch, lần đối chiếu sau gửi lại policy, và Agent luôn trả lời.

Ba nguồn đánh thức ở bước 3 dùng chung vòng `Connect` với lệnh (mục 3), nên không có hai goroutine cùng ghi một stream. Đánh thức để lấy policy không đặt lại hạn đóng phiên 180 giây.

**Policy cần gửi** là mục mà Agent có khai hỗ trợ và chuỗi băm đang dùng khác policy đích:

| Nơi hỏi | Tính cả mục Agent đã báo lỗi với đúng bản này không |
| --- | --- |
| `OpenSession` | Có. Máy vừa khởi động lại có thể đã hết lỗi |
| `CheckSessions` | Chỉ khi báo cáo gần nhất đã quá 1 giờ, để bản lỗi không bị gửi lại mỗi 60 giây |
| `FetchPolicy` | Có. Nó chỉ được gọi khi đã có lý do |

## 20. Dữ liệu của phần policy

### 20.1 Migration

Migration `00025_nhom_va_policy.sql` của Agent Management. Đổi lược đồ và dữ liệu nằm chung một tệp, vì ràng buộc "chỉ nhóm gốc không có cha" chỉ đúng sau khi mọi nhóm cũ đã có cha. Bảng nhóm chỉ có vài chục tới vài nghìn dòng.

```sql
-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

ALTER TABLE agent_group
  ADD COLUMN parent_id uuid REFERENCES agent_group(group_id), -- Nhóm cha; NULL chỉ ở nhóm gốc.
  ADD COLUMN revision integer NOT NULL DEFAULT 1, -- Tăng khi đổi tên hoặc dời, để người sửa sau biết dữ liệu đang xem đã cũ.
  ADD COLUMN policy_version integer NOT NULL DEFAULT 0, -- Phiên bản policy hiện hành của nhóm; 0 là chưa từng đặt gì.
  ADD COLUMN deleted_at timestamptz; -- Khác NULL là đã xoá. Giữ dòng để dữ liệu cũ còn tên nhóm.

-- Nhóm có sẵn trùng tên nhóm gốc thì thêm đuôi, để không phải gộp hai nhóm khác nhau.
UPDATE agent_group SET name = left(name, 180) || ' (' || left(group_id::text, 8) || ')'
WHERE name = 'Toàn tổ chức' AND group_id <> '00000000-0000-4000-8000-000000000001';
-- ID cố định: nạp một bản sao cũ hơn migration này rồi nâng cấp lại vẫn ra cùng nhóm gốc,
-- nên sự kiện của Máy nằm thẳng trong nhóm gốc không mất tên nhóm.
INSERT INTO agent_group (group_id, name, parent_id) VALUES ('00000000-0000-4000-8000-000000000001', 'Toàn tổ chức', NULL)
ON CONFLICT (group_id) DO NOTHING; -- Có sẵn khi chạy Up lại sau Down.
UPDATE agent_group SET parent_id = '00000000-0000-4000-8000-000000000001'
WHERE group_id <> '00000000-0000-4000-8000-000000000001';

ALTER TABLE agent_group
  ADD CONSTRAINT agent_group_one_root CHECK ((parent_id IS NULL) = (group_id = '00000000-0000-4000-8000-000000000001')),
  ADD CONSTRAINT agent_group_root_kept CHECK (group_id <> '00000000-0000-4000-8000-000000000001' OR deleted_at IS NULL),
  ADD CONSTRAINT agent_group_not_own_parent CHECK (parent_id <> group_id), -- Vòng dài hơn do khoá cây chặn (mục 20.2).
  DROP CONSTRAINT agent_group_name_key, -- UNIQUE cũ tính cả nhóm đã xoá.
  -- Câu thêm nhóm không nêu nhóm cha thì vào thẳng dưới nhóm gốc. Đặt sau khi đã có nhóm gốc, vì lúc
  -- thêm cột thì khoá ngoại chưa có gì để trỏ tới.
  ALTER COLUMN parent_id SET DEFAULT '00000000-0000-4000-8000-000000000001';
CREATE UNIQUE INDEX agent_group_live_name ON agent_group (name) WHERE deleted_at IS NULL; -- Đ15.
CREATE INDEX agent_group_children ON agent_group (parent_id); -- Tìm nhóm con khi lọc theo nhóm cha.

ALTER TABLE agent
  -- Giờ PostgreSQL lần chuyển nhóm gần nhất; NULL là chưa chuyển từ lúc đăng ký. Một mốc tính Máy chậm.
  ADD COLUMN group_changed_at timestamptz;

-- Mỗi lần lưu policy của một nhóm là một dòng, không sửa lại.
CREATE TABLE agent_group_policy (
  group_id        uuid NOT NULL REFERENCES agent_group(group_id), -- Nhóm sở hữu policy.
  version         integer NOT NULL CHECK (version >= 1), -- Đếm riêng cho từng nhóm. Agent không thấy số này (Đ11).
  scan_mode       text CHECK (scan_mode IN ('off', 'quick', 'full')), -- NULL: kế thừa nhóm cha. off: không quét.
  scan_days       smallint[], -- 1 là thứ Hai … 7 là Chủ nhật, tăng dần, không trùng.
  scan_minute     smallint CHECK (scan_minute BETWEEN 0 AND 1439), -- Phút trong ngày theo giờ của Máy.
  scan_locked     boolean NOT NULL DEFAULT false, -- true: nhóm bên dưới không đặt riêng được.
  origin          text NOT NULL CHECK (origin IN ('save', 'restore', 'parent_lock', 'group_move', 'group_delete')), -- Vì sao có bản này.
  restored_from   integer, -- Phiên bản được quay về; chỉ có khi origin là restore.
  cause_group_id  uuid REFERENCES agent_group(group_id), -- Nhóm đang khoá, khiến giá trị riêng bị xoá.
  created_at      timestamptz NOT NULL DEFAULT statement_timestamp(), -- Giờ lưu.
  created_by      uuid NOT NULL, -- Administrator đã bấm lưu, khoá hoặc dời.
  created_by_name text NOT NULL, -- Tên đăng nhập lúc đó, để trang lịch sử không phải hỏi Identity & Access.
  PRIMARY KEY (group_id, version),
  CHECK ((scan_mode IN ('quick', 'full')) IS TRUE = (scan_days IS NOT NULL)), -- Chỉ lịch thật mới có ngày.
  CHECK ((scan_days IS NULL) = (scan_minute IS NULL)), -- Ngày và giờ đi cùng nhau.
  CHECK (cardinality(scan_days) BETWEEN 1 AND 7 AND scan_days <@ ARRAY[1,2,3,4,5,6,7]::smallint[]),
  CHECK ((origin = 'restore') = (restored_from IS NOT NULL)),
  CHECK ((origin IN ('parent_lock', 'group_move')) = (cause_group_id IS NOT NULL))
);
CREATE INDEX agent_group_policy_age ON agent_group_policy (created_at); -- Xoá theo hạn lưu.

-- Policy đích đã tính sẵn: đúng một dòng cho mỗi nhóm đang dùng và mỗi mục.
CREATE TABLE agent_group_policy_target (
  group_id        uuid NOT NULL REFERENCES agent_group(group_id), -- Nhóm chứa Máy.
  section         text NOT NULL CHECK (section IN ('scan_schedule')), -- Đợt 3 thêm hai mục.
  content         bytea NOT NULL CHECK (octet_length(content) <= 1048576), -- Protobuf đẩy nguyên xuống Agent. Rỗng là không có lịch.
  digest          bytea NOT NULL GENERATED ALWAYS AS (sha256(content)) STORED, -- Phiên bản Agent báo lại (Đ11).
  source_group_id uuid REFERENCES agent_group(group_id), -- Nhóm đã đặt giá trị này; NULL khi chưa nhóm nào đặt.
  locked_by       uuid REFERENCES agent_group(group_id), -- Nhóm đang khoá mục này, có thể là chính nó; NULL khi không khoá.
  changed_at      timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lần gần nhất content đổi. Một mốc tính Máy chậm.
  PRIMARY KEY (group_id, section)
);
INSERT INTO agent_group_policy_target (group_id, section, content)
SELECT group_id, 'scan_schedule', '' FROM agent_group; -- Policy trống: không Máy nào đổi hành vi (Q31).

-- Mỗi mục policy trên mỗi bản cài, theo báo cáo gần nhất của Agent.
CREATE TABLE agent_policy (
  agent_id       uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài đã báo.
  section        text NOT NULL CHECK (section IN ('scan_schedule')),
  supported      boolean NOT NULL, -- Phiên gần nhất có khai mục này không.
  applied_digest bytea CHECK (octet_length(applied_digest) = 32), -- Bản Agent đang dùng; NULL khi chưa áp bản nào.
  failed_digest  bytea CHECK (octet_length(failed_digest) = 32), -- Bản áp không được gần nhất; NULL khi không lỗi.
  failure        text, -- Mã lỗi (mục 23.1).
  detail         text CHECK (char_length(detail) <= 1000), -- Lời giải thích của Agent, đã làm sạch như mục 5.2.
  reported_at    timestamptz NOT NULL, -- Giờ PostgreSQL lúc nhận báo cáo gần nhất.
  PRIMARY KEY (agent_id, section),
  CHECK ((failed_digest IS NULL) = (failure IS NULL))
);

GRANT UPDATE (name, parent_id, revision, policy_version, deleted_at) ON agent_group TO agent_management_runtime;
GRANT UPDATE (group_id, group_changed_at) ON agent TO agent_management_runtime;
GRANT UPDATE (target_group_id) ON enrollment_request TO agent_management_runtime; -- Mục 22.4.
GRANT SELECT, INSERT, DELETE ON agent_group_policy TO agent_management_runtime; -- Không UPDATE: lịch sử không sửa được.
GRANT SELECT, INSERT, DELETE ON agent_group_policy_target TO agent_management_runtime;
GRANT UPDATE (content, source_group_id, locked_by, changed_at) ON agent_group_policy_target TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE ON agent_policy TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE agent_policy, agent_group_policy_target, agent_group_policy; -- Mất policy và lịch sử. Agent giữ lịch cuối cùng.
REVOKE UPDATE (target_group_id) ON enrollment_request FROM agent_management_runtime;
REVOKE UPDATE (group_id, group_changed_at) ON agent FROM agent_management_runtime;
REVOKE UPDATE (name, parent_id, revision, policy_version, deleted_at) ON agent_group FROM agent_management_runtime;
ALTER TABLE agent DROP COLUMN group_changed_at;
-- Bản cũ không biết nhóm đã xoá: chúng trở lại thành nhóm thường, thêm đuôi để không trùng tên.
UPDATE agent_group SET name = left(name, 170) || ' (đã xoá ' || left(group_id::text, 8) || ')' WHERE deleted_at IS NOT NULL;
DROP INDEX agent_group_live_name, agent_group_children;
ALTER TABLE agent_group
  DROP CONSTRAINT agent_group_one_root, DROP CONSTRAINT agent_group_root_kept, DROP CONSTRAINT agent_group_not_own_parent,
  DROP COLUMN parent_id, DROP COLUMN revision, DROP COLUMN policy_version, DROP COLUMN deleted_at,
  ADD CONSTRAINT agent_group_name_key UNIQUE (name);
```

Mỗi giờ, lượt đầu ngay lúc khởi động, xoá phiên bản policy cũ hơn 365 ngày, trừ bản hiện hành của nhóm chưa xoá, 500 dòng một giao dịch (Đ18). Ba bảng còn lại không cần dọn: số dòng đi theo số nhóm và số bản cài.

### 20.2 Khoá

**Mọi thay đổi cây và policy xếp hàng sau một khoá**: dòng của nhóm gốc, chế độ `FOR NO KEY UPDATE`. Việc này hiếm và ngắn, còn tính đúng cây khi hai người cùng sửa thì khó. Hai Administrator cùng dời hai nhóm vào dưới nhau: người thứ hai chờ, đọc lại cây đã đổi, và bị từ chối vì tạo vòng.

Khoá này không chặn đăng ký, mở phiên và nhận sự kiện. Các đường đó chỉ cần `FOR KEY SHARE` trên dòng nhóm, do khoá ngoại tự lấy, và hai chế độ không đụng nhau.

Người chờ khoá quá 5 giây thì nhận 503. Trong một tiến trình, các yêu cầu sửa cây xếp hàng **trước khi** lấy kết nối, nên một loạt người chờ không giữ hết 10 kết nối dùng chung với đường sự kiện. Lượt xếp hàng này cũng chờ tối đa 5 giây và dừng khi yêu cầu bị huỷ, nên dùng một kênh có một chỗ, không dùng `sync.Mutex`.

| Thao tác | Khoá theo thứ tự |
| --- | --- |
| Tạo, đổi tên, dời nhóm; lưu, khoá, quay về policy | Nhóm gốc |
| Xoá nhóm | Nhóm gốc, rồi nhóm bị xoá bằng `FOR UPDATE` |
| Chuyển Máy | Nhóm đích `FOR KEY SHARE`, rồi các dòng `agent` theo thứ tự ID |
| Đăng ký, duyệt cài lại, tạo token | Như hiện nay, thêm nhóm đích `FOR KEY SHARE` ngay sau khi khoá token |

**Xoá nhóm đua với đăng ký.** Khoá ngoại không giúp được, vì dòng của nhóm đã xoá vẫn còn. Vì vậy đăng ký, duyệt cài lại, tạo token và chuyển Máy đều phải tự đọc nhóm bằng câu dưới. Không có dòng nào thì token bị coi là không hợp lệ, hoặc nhóm không tồn tại.

```sql
-- Chờ nếu nhóm đang bị xoá. Bên xoá commit thì PostgreSQL xét lại điều kiện và không trả dòng nào.
SELECT 1 FROM agent_group WHERE group_id = $1 AND deleted_at IS NULL FOR KEY SHARE;
```

Đăng ký tới trước thì bên xoá chờ, rồi đếm thấy Máy mới và từ chối. Bên xoá tới trước thì đăng ký nhận `TOKEN_INVALID`, kể cả khi token cũng vừa hết hạn: nhóm được kiểm ngay sau khi khoá token, rồi mới đọc giờ để xét hạn.

**Lúc khởi động**, trước khi mở cổng, Agent Management giữ khoá cây rồi tự sửa hai thứ mà bản cũ có thể để lại khi lùi bản:

1. Nhóm đã xoá mà lại có Máy hiện hành hoặc token còn hiệu lực thì khôi phục, đặt **thẳng dưới nhóm gốc**, trùng tên thì thêm đuôi như ở migration. Không trả về chỗ cũ, vì nhóm cha cũ có thể cũng đã xoá, hoặc nhánh đó nay đã đủ 5 tầng. Ghi kiểm toán `agent_group.restore`, người thực hiện là hệ thống.
2. Tính lại policy đích của cả cây và thêm dòng còn thiếu. Từ Đợt 3 của Phase 4 gồm cả hai danh sách; nhóm vượt trần thì giữ bản cũ và không chặn các nhóm khác ([LLD 9.4 mục 4.4](09-04-ket-qua-bao-ve-tai-may.md#44-lùi-bản-rồi-nâng-lại)).

Cây đang đúng thì không ghi gì. Bước này lỗi, hoặc quá 10 giây, thì ghi log và dịch vụ vẫn khởi động, vì phiên, sự kiện và lệnh không phụ thuộc nó; lần khởi động sau làm lại.

### 20.3 Lưu policy

Một giao dịch `READ COMMITTED`:

```sql
SET LOCAL lock_timeout = '5s'; -- Người trước giữ khoá lâu bất thường thì trả lỗi, không chờ mãi.

-- (1) Xếp hàng sau thay đổi cây hoặc policy đang chạy.
SELECT 1 FROM agent_group WHERE group_id = '00000000-0000-4000-8000-000000000001' FOR NO KEY UPDATE;

-- (2) Đọc cả cây cùng giá trị riêng hiện hành. Câu riêng, để thấy dữ liệu đã commit trong lúc chờ khoá.
SELECT g.group_id, g.parent_id, g.name, g.revision, g.policy_version,
       p.scan_mode, to_json(p.scan_days), p.scan_minute, COALESCE(p.scan_locked, false), t.digest
FROM agent_group g
LEFT JOIN agent_group_policy_target t ON t.group_id = g.group_id AND t.section = 'scan_schedule' -- LEFT: nhóm thiếu dòng vẫn phải có mặt để được sửa.
LEFT JOIN agent_group_policy p ON p.group_id = g.group_id AND p.version = g.policy_version
WHERE g.deleted_at IS NULL;

-- (3) Đếm Máy hiện hành ở các nhóm có policy đích đổi. Máy chưa mở phiên nào thì chưa biết có hỗ trợ
-- không, nên không tính là chưa hỗ trợ, đúng như bảng ở mục 21.
SELECT count(*), count(*) FILTER (WHERE s.session_id IS NOT NULL AND NOT COALESCE(p.supported, false))
FROM agent a
LEFT JOIN agent_policy p ON p.agent_id = a.agent_id AND p.section = 'scan_schedule'
LEFT JOIN agent_session s ON s.agent_id = a.agent_id AND s.is_current
WHERE a.group_id = ANY($1::uuid[]) AND a.lifecycle IN ('active', 'lost');

-- (4) Ghi phiên bản mới của nhóm đang sửa, và của từng nhóm bị xoá giá trị riêng.
INSERT INTO agent_group_policy (group_id, version, scan_mode, scan_days, scan_minute, scan_locked,
                                origin, restored_from, cause_group_id, created_by, created_by_name)
VALUES ($1, $2, $3, $4::smallint[], $5, $6, $7, $8, $9, $10, $11);
UPDATE agent_group SET policy_version = $2 WHERE group_id = $1;

-- (5) Ghi policy đích. changed_at chỉ đổi khi nội dung đổi, nên khoá hay đổi nguồn không làm Máy bị tính lại từ đầu.
UPDATE agent_group_policy_target
SET content = $3, source_group_id = $4, locked_by = $5,
    changed_at = CASE WHEN content = $3 THEN changed_at ELSE statement_timestamp() END
WHERE group_id = $1 AND section = $2
  AND (content, source_group_id, locked_by) IS DISTINCT FROM ($3::bytea, $4::uuid, $5::uuid);
```

Giữa câu (2) và (3), Agent Management tính policy đích bằng một hàm thuần, đi từ nhóm gốc xuống nhóm đang xét:

1. Nhóm có giá trị riêng thì lấy giá trị đó và ghi nhóm này là nguồn. "Không quét" cũng là một giá trị.
2. Nhóm khoá mục thì dừng ở đây, các nhóm bên dưới dùng đúng kết quả này.
3. Không nhóm nào đặt thì nội dung rỗng. "Không quét" cũng ra nội dung rỗng, vì Agent xử lý như nhau và không phải nhận lại.

Số phiên bản mới (`$2` ở câu 4) là 1 cộng số lớn hơn trong hai số: bản lớn nhất còn lưu và `policy_version` của nhóm. Nhóm được khôi phục sau khi lịch sử đã xoá theo hạn chỉ còn số thứ hai; đếm lại từ 1 thì người đang xem bản cũ lưu đè được mà không ai báo.

Bên dưới một nhóm đang khoá không bao giờ còn giá trị riêng hay khoá riêng (Đ16). Hàm cho ra danh sách nhóm sẽ mất giá trị; mỗi nhóm trong đó được thêm một phiên bản mới, giá trị cũ vẫn ở lịch sử.

**Xem trước và xác nhận.** Yêu cầu có `dry_run` chạy câu (2) và (3) trong một ảnh chụp chỉ đọc, không khoá, không ghi. Nó trả số nhóm, số Máy, danh sách nhóm mất giá trị và SHA-256 của danh sách đó. Lúc lưu thật, server tính lại; danh sách mất giá trị không rỗng mà băm khác với bản đã xác nhận thì từ chối bằng `POLICY_IMPACT_CHANGED`. Số Máy đổi giữa hai lần thì không từ chối, vì Máy đăng ký thêm lúc nào cũng có thể xảy ra.

**Hai người cùng sửa.** Yêu cầu mang `expected_version` là phiên bản đang xem. Khác phiên bản hiện hành thì từ chối bằng `POLICY_VERSION_CONFLICT`. Lưu mà nội dung không khác bản hiện hành thì trả thành công, không tạo phiên bản, không ghi kiểm toán.

**Quay về bản cũ** đi đúng đường này với nội dung của phiên bản cũ, gồm cả trạng thái khoá. Bản cũ có giá trị hoặc khoá ở một mục mà nhóm phía trên đang khoá thì bị từ chối bằng `POLICY_SECTION_LOCKED`.

Đếm Máy bằng câu (3) và hiện "số Máy có Agent chưa hỗ trợ" cạnh tổng, để Administrator biết bao nhiêu Máy sẽ không theo.

## 21. Trạng thái áp dụng

Mục này nói về **một** mục policy. Từ Đợt 3 của Phase 4, một Máy có bốn mục và mang trạng thái của mục xấu nhất; mục đang trống thì Agent chưa hỗ trợ cũng tính là Đã áp dụng ([LLD 9.4 mục 4.3](09-04-ket-qua-bao-ve-tai-may.md#43-trạng-thái-áp-dụng-của-một-máy)).

Trạng thái không lưu, luôn tính từ policy đích của nhóm và báo cáo gần nhất. Vì vậy đổi policy xong là trạng thái đúng ngay, không có bước cập nhật nào để quên. Xét từ trên xuống:

| Trạng thái | Khi nào |
| --- | --- |
| Đang chờ | Agent chưa mở phiên nào |
| Agent chưa hỗ trợ | Phiên gần nhất không khai mục này |
| Đã áp dụng | Bản đang dùng trùng policy đích |
| Lỗi | Bản áp không được trùng policy đích; Agent vẫn dùng bản trước đó |
| Đang chờ | Còn lại: chưa nhận, hoặc đang áp |

```sql
-- Phần chung của danh sách Máy, chi tiết Máy, trang Nhóm và số đo. a, s và state lấy từ phép tính online đang có.
SELECT a.agent_id, st.policy_state,
       -- Chậm: online liền 5 phút từ mốc muộn nhất trong ba mốc mà vẫn chưa áp. Cả bốn giờ đều của PostgreSQL.
       st.policy_state = 'pending' AND state.connection = 'online'
         AND statement_timestamp() > GREATEST(t.changed_at, a.group_changed_at, s.opened_at) + interval '5 minutes' AS policy_slow
FROM agent a
LEFT JOIN agent_group_policy_target t ON t.group_id = a.group_id AND t.section = 'scan_schedule' -- LEFT: thiếu dòng thì Máy hiện Đang chờ, không biến mất khỏi danh sách.
LEFT JOIN agent_policy p ON p.agent_id = a.agent_id AND p.section = 'scan_schedule'
LEFT JOIN agent_session s ON s.agent_id = a.agent_id AND s.is_current
CROSS JOIN LATERAL (SELECT $1::text AS connection) AS state -- Chỗ của phép tính online trong machines.go.
CROSS JOIN LATERAL (SELECT CASE
    WHEN s.session_id IS NULL THEN 'pending'
    WHEN NOT COALESCE(p.supported, false) THEN 'unsupported'
    WHEN p.applied_digest = t.digest THEN 'applied'
    WHEN p.failed_digest = t.digest THEN 'failed'
    ELSE 'pending' END AS policy_state) AS st
WHERE a.lifecycle IN ('active', 'lost');
```

Từ Đợt 3 một Máy có nhiều mục. Trạng thái chung của Máy khi đó là mục xấu nhất, theo thứ tự Lỗi, Đang chờ, Agent chưa hỗ trợ, Đã áp dụng; ngăn chi tiết vẫn hiện từng mục. Mục phiên bản Agent đích đi qua đường gửi ở dưới nhưng không nằm trong phép tính này: tiến độ nâng cấp có trạng thái riêng ([06.21 mục 4.3](21-nang-cap-agent.md#43-tách-khỏi-trạng-thái-policy-chung)).

**Điều phải luôn đúng:** `applied_digest` hay `failed_digest` khác NULL nghĩa là Agent đã báo như vậy, **và từ lúc ấy server chưa đẩy gì thêm**. Vì vậy `FetchPolicy` xoá cả hai trước khi trả nội dung, commit rồi mới trả, như lệnh chuyển sang Đã gửi. Thiếu bước này thì có lúc trang nói sai mà không ai biết: Agent vừa áp bản 2, báo cáo bị mất, Administrator quay về bản 1 trong vòng một phút; server còn nhớ "đang dùng bản 1" nên ghi Đã áp dụng và không gửi gì, còn Agent chạy bản 2 tới lần mở phiên sau.

```sql
-- policy_waiting của CheckSessions. OpenSession dùng câu này nhưng bỏ dòng cuối.
SELECT EXISTS (
  SELECT 1 FROM agent a
  JOIN agent_group_policy_target t ON t.group_id = a.group_id
  JOIN agent_policy p ON p.agent_id = a.agent_id AND p.section = t.section
  WHERE a.agent_id = $1 AND p.supported AND p.applied_digest IS DISTINCT FROM t.digest
    AND (p.failed_digest IS DISTINCT FROM t.digest OR p.reported_at <= statement_timestamp() - interval '1 hour'));

-- FetchPolicy, sau khi đã khoá Agent và kiểm phiên hiện hành như FetchCommands.
WITH due AS (
  SELECT p.section, t.digest, t.content
  FROM agent a
  JOIN agent_group_policy_target t ON t.group_id = a.group_id
  JOIN agent_policy p ON p.agent_id = a.agent_id AND p.section = t.section
  WHERE a.agent_id = $1 AND p.supported AND p.applied_digest IS DISTINCT FROM t.digest)
UPDATE agent_policy p SET applied_digest = NULL, failed_digest = NULL, failure = NULL, detail = NULL -- Chỉ báo cáo mới của Agent mới ghi lại được.
FROM due WHERE p.agent_id = $1 AND p.section = due.section
RETURNING due.section, due.digest, due.content;

-- ReportPolicy và OpenSession ghi từng mục Agent khai, sau khi đã làm sạch.
INSERT INTO agent_policy (agent_id, section, supported, applied_digest, failed_digest, failure, detail, reported_at)
VALUES ($1, $2, true, $3, $4, $5, $6, statement_timestamp())
ON CONFLICT (agent_id, section) DO UPDATE
SET supported = true, applied_digest = EXCLUDED.applied_digest, failed_digest = EXCLUDED.failed_digest,
    failure = EXCLUDED.failure, detail = EXCLUDED.detail, reported_at = EXCLUDED.reported_at;

-- Chỉ OpenSession: mục trước đây có khai mà Hello lần này không có.
UPDATE agent_policy SET supported = false WHERE agent_id = $1 AND supported AND section <> ALL ($2::text[]);
```

**Báo cáo nào được nhận.** Báo cáo từ phiên cũ bị `ReportPolicy` từ chối. Trong một phiên, Gateway chỉ chuyển báo cáo trả lời `PolicyUpdate` mới nhất, nên báo cáo về bản trước không ghi đè được phần vừa xoá.

**Dữ liệu Agent gửi không tin được**, và báo cáo trong `Hello` được ghi cùng giao dịch mở phiên, nên một giá trị lạ không được làm hỏng `OpenSession`: Agent sẽ nối lại mãi và không gửi được sự kiện. Làm sạch trước khi mở giao dịch:

- Quá 16 phần tử thì cắt; mục server chưa biết thì bỏ; mục lặp lại thì lấy phần tử cuối.
- Chuỗi băm khác 32 byte thì coi như rỗng.
- Có `failed_digest` mà lý do là 0 hoặc số lạ thì lưu `other`. Không có `failed_digest` thì bỏ lý do và lời giải thích.
- Lý do lưu là `invalid_content`, `storage`, `engine` hoặc `other`; `detail` làm sạch như mục 5.2.

Trang Máy chỉ hiện lý do và lời giải thích khi trạng thái là Lỗi: khi policy đích đã đổi, lỗi của bản cũ không nói gì về bản đang chờ.

Agent tự khai mình đang dùng bản nào, server không kiểm chứng được. Agent bị chiếm quyền có thể nói dối là đã áp dụng.

**Máy không đạt vì policy** (ticket 26) không suy từ trạng thái chung ở bảng trên: trạng thái chung chỉ nói mục xấu nhất, còn hạn 24 giờ thì đếm riêng từng mục. Tiêu chí đọc phép nối `policyDutyJoin` ở [LLD 9.14 mục 3.4](09-14-dashboard-va-so-lieu-theo-ngay.md#34-sáu-tiêu-chí). Cuối `ReportPolicy` và `OpenSession`, sau khi đã ghi mọi mục, chạy câu 4 rồi câu 3 ở [mục 3.6](09-14-dashboard-va-so-lieu-theo-ngay.md#36-ghi-mốc) của nó để xoá mốc của mục vừa đi kịp.

## 22. Thao tác trên cây nhóm

### 22.1 Tạo và đổi tên

Tạo nhóm cần nhóm cha; bỏ trống thì là nhóm gốc, để API Gateway bản cũ và lệnh CLI đang có vẫn chạy. Nhóm mới có ngay dòng policy đích, tính từ nhóm cha. Tạo ở tầng thứ 6 thì `GROUP_TOO_DEEP`, chạm một trong hai trần của Đ18 thì `GROUP_LIMIT`.

Tên bỏ khoảng trắng hai đầu, dài 1–200 ký tự, so đúng từng ký tự như hiện nay: "Kế toán" và "kế toán" là hai tên. Không gộp hoa thường, vì dữ liệu đang có có thể đã chứa cả hai và migration sẽ lỗi. Nhóm gốc không đổi tên được: Q31 đã đặt tên cho nó. Đổi thành đúng tên đang có thì thành công mà không tăng `revision`, không ghi kiểm toán.

Sự kiện, cảnh báo, token và lệnh chỉ lưu ID nhóm, nên đổi tên là mọi nơi hiện tên mới.

**Các đường đang đọc nhóm** phải bỏ nhóm đã xoá bằng `deleted_at IS NULL`, nếu không nhóm đã xoá vẫn chọn được và tra theo tên có thể ra hai dòng:

| Đường | Sửa |
| --- | --- |
| `ListAgentGroups` (`GET /agent-groups`) | Bỏ nhóm đã xoá; cho cả ba vai trò (Đ12), hiện chỉ nhận Administrator |
| `ListMachinesResponse.groups` | Bỏ nhóm đã xoá |
| CLI `token create --group` | Tra tên trong các nhóm đang dùng |
| CLI `group create`, `CreateAgentGroup` | `ON CONFLICT (name) WHERE deleted_at IS NULL`; đặt nhóm cha; thêm dòng policy đích |

### 22.2 Dời

Từ chối khi nhóm cha mới nằm trong chính nhánh đang dời (`GROUP_CYCLE`), hoặc nhánh sau khi dời sâu quá 5 tầng (`GROUP_TOO_DEEP`). Policy đích của cả nhánh được tính lại như lúc lưu policy, có xem trước và xác nhận. Dời vào dưới nhóm đang khoá thì giá trị riêng và khoá riêng ở mục đó bị xoá, và phải nằm trong danh sách đã xác nhận. Đã nằm đúng dưới nhóm cha đó thì thành công mà không ghi gì.

Dời nhóm không đổi ai được xem gì (Đ13), và không đụng tới lệnh.

### 22.3 Xoá

```sql
-- Sau khi khoá nhóm gốc.
SELECT revision FROM agent_group WHERE group_id = $1 AND deleted_at IS NULL FOR UPDATE; -- Chờ các lượt đăng ký đang chạy vào nhóm này.
-- Câu riêng, để thấy Máy vừa đăng ký xong trong lúc chờ.
SELECT (SELECT count(*) FROM agent WHERE group_id = $1 AND lifecycle IN ('active', 'lost')) AS machines,
       (SELECT count(*) FROM agent_group WHERE parent_id = $1 AND deleted_at IS NULL) AS children,
       (SELECT count(*) FROM enrollment_token WHERE group_id = $1 AND revoked_at IS NULL
          AND used_count < max_uses AND expires_at > statement_timestamp()) AS tokens;
```

Cả ba bằng 0 thì ghi `deleted_at` và xoá dòng policy đích của nhóm. Nhóm đang có giá trị riêng hoặc khoá thì thêm một phiên bản trống, `origin` là `group_delete`, để nhóm có được khôi phục về sau (mục 20.2) cũng không mang theo lịch cũ. Khác 0 thì `GROUP_NOT_EMPTY` kèm ba con số. Bản cài đã kết thúc không giữ nhóm lại; lệnh và lịch sử của nó vẫn trỏ tới nhóm đã xoá và hiện đúng tên.

### 22.4 Chuyển Máy

Tối đa 100 Máy một lần, trong một giao dịch. Mỗi Máy gửi `agent_id` kèm nhóm mà người dùng đang thấy:

```sql
SELECT 1 FROM agent_group WHERE group_id = $1 AND deleted_at IS NULL FOR KEY SHARE; -- Nhóm đích còn dùng.
SELECT agent_id FROM agent WHERE agent_id = ANY($1::uuid[]) ORDER BY agent_id FOR NO KEY UPDATE; -- Cùng thứ tự với tạo lệnh.
SELECT agent_id, machine_id, hostname, group_id, lifecycle FROM agent WHERE agent_id = ANY($1::uuid[]); -- Đọc sau khi đã giữ khoá.
UPDATE agent SET group_id = $1, group_changed_at = GREATEST(statement_timestamp(), -- Không sớm hơn lần xác nhận hạ của nhóm đích.
    (SELECT downgrade_confirmed_at FROM agent_group_version_target WHERE group_id = $1))
  WHERE agent_id = ANY($2::uuid[]);
```

Máy vào nhóm sau một lần xác nhận hạ phiên bản không được nhận dấu đó. Chỉ ghi giờ hiện tại thì chưa đủ, vì đồng hồ PostgreSQL có thể vừa lùi ([06.21 mục 4.1](21-nang-cap-agent.md#41-đích-của-nhóm)). Đăng ký vào nhóm chỉ ghi cột này khi dấu của nhóm muộn hơn `enrolled_at`.

| Kết quả từng Máy | Khi nào |
| --- | --- |
| `out_of_scope` | Không có bản cài này, hoặc nhóm hiện tại ngoài phạm vi. Không nói rõ là trường hợp nào và không kèm tên Máy |
| `ended` | Bản cài đã kết thúc vòng đời |
| `unchanged` | Đã ở nhóm đích. Gửi lại cùng yêu cầu sau lỗi mạng thì mọi Máy ra kết quả này |
| `conflict` | Nhóm hiện tại khác nhóm người dùng đang thấy: có người vừa chuyển |
| `moved` | Đã chuyển |

Kiểm toán lỗi thì không Máy nào chuyển. Sau commit phát `POLICY_CHANGED` cho Agent online.

- **Sự kiện.** Giữ chỗ và chuyển nhóm khoá cùng dòng `agent`, nên mỗi bản ghi mang đúng một nhóm: giữ chỗ trước lúc chuyển thì nhóm cũ, sau thì nhóm mới. Gửi lại bản ghi đã giữ chỗ vẫn giữ nhóm cũ. Gateway không nhớ nhóm nên không phải mở lại phiên.
- **Lệnh** đi theo Máy (Đ6), lệnh đang chờ không bị huỷ.
- **Bản cài cũ** của Máy ở lại nhóm của nó, như lúc cài lại sang nhóm khác.
- **Yêu cầu cài lại đang chờ duyệt.** Yêu cầu có lưu nhóm lúc tạo; duyệt và từ chối đều bị chặn khi nhóm đó khác nhóm hiện tại, nên sau khi chuyển Máy thì kẹt cả hai đường tới khi hết hạn. Sửa ba chỗ. Danh sách, chi tiết, duyệt và từ chối đều kiểm phạm vi theo **nhóm hiện tại của Máy** cùng nhóm của token như hiện nay, không theo nhóm lưu trong yêu cầu; nếu không, người chỉ có nhóm mới không thấy yêu cầu. Nhóm của bản cài cũ trong câu trả lời cũng là nhóm hiện tại, để không lộ tên nhóm cũ cho người ngoài phạm vi; nhóm lưu trong yêu cầu chỉ dùng để phát hiện lệch. Từ chối không so nhóm nữa. Duyệt mà chỉ lệch nhóm thì cập nhật nhóm trong yêu cầu, commit, rồi trả mã mới `APPROVAL_GROUP_CHANGED`; trang ghi "Máy vừa được chuyển sang nhóm Nhân sự. Kiểm lại rồi duyệt." và lần duyệt sau chạy được. Token cũng không dùng được thì trả lỗi token như thường: xem lại nhóm rồi vẫn không duyệt được. Không dùng lại `APPROVAL_STALE`, vì câu chữ của nó bảo người dùng cài lại từ đầu.

Không có bước xem trước ở server cho việc chuyển Máy, khác với chữ của spec: số Máy bị ảnh hưởng chính là số Máy đã chọn. Hộp thoại hiện lịch của nhóm đích để người dùng biết Máy sẽ theo lịch nào.

## 23. Hợp đồng của phần policy

### 23.1 Agent và Agent Gateway

Protobuf nằm ở [06.1, "Protobuf tối thiểu cho lab"](01-giao-tiep-agent-server.md#protobuf-tối-thiểu-cho-lab) (`uplink.proto`). Các message mới:

| Message | Việc |
| --- | --- |
| `PolicySection` | Các mục policy. Đợt 2 có `SCAN_SCHEDULE` = 1; số 2 và 3 dành cho Đợt 3 |
| `PolicySectionStatus` | Tình trạng một mục trên Máy: SHA-256 của bản đang dùng, của bản áp không được, lý do, lời giải thích. Có mặt trong `Hello` nghĩa là Agent hỗ trợ mục này |
| `PolicyFailure` | `INVALID_CONTENT`, `STORAGE`, `ENGINE` |
| `PolicyUpdate` | Các mục đang lệch, nội dung mới nhất, và `update_seq` đếm từ 1 trong mỗi stream |
| `PolicyReport` | Trả lời một `PolicyUpdate`: mọi mục Agent hỗ trợ, chép lại `update_seq` |
| `PolicySectionContent` | Mục, SHA-256 của nội dung, nội dung. Agent tính lại băm và báo lại đúng chuỗi đó |
| `ScanScheduleV1` | Kiểu quét, các ngày (1 là thứ Hai … 7 là Chủ nhật), phút trong ngày theo giờ địa phương. Nội dung rỗng là không quét theo lịch |

Bốn chỗ đổi trong message đang có:

| Chỗ | Đổi |
| --- | --- |
| `Hello` | Thêm `repeated PolicySectionStatus policy_sections = 11`, tối đa 16 phần tử. `policy_versions` ghi chú là không dùng (Đ11), giữ số trường |
| `AgentFrame` | Thêm `PolicyReport policy_report = 10`; dải giữ chỗ còn 11–19 |
| `GatewayFrame` | Thêm `PolicyUpdate policy_update = 11`; dải giữ chỗ còn 12–19 |
| `CommandResultReason` | Thêm `COMMAND_RESULT_REASON_WAITING_SCAN = 5`: đi cùng `RECEIVED`, lệnh đang chờ lần quét theo lịch chạy xong |

`WAITING_SCAN` bổ sung quy tắc cho mục 5.2: ảnh chụp chưa kết thúc cũng ghi `reason`, nhưng chỉ khi trạng thái sau khi áp là Đã nhận; sang Đang chạy thì xoá. Agent Management bản cũ bỏ qua lý do đi cùng `RECEIVED`, nên không cần nâng cấp trước.

**Bên cũ gặp bên mới:**

| Tình huống | Kết quả |
| --- | --- |
| Agent cũ, server mới | Không khai mục nào nên không bao giờ nhận `PolicyUpdate`. Trang ghi "Agent chưa hỗ trợ" |
| Agent mới, Gateway cũ | Gateway bỏ qua trường lạ trong `Hello`. Agent chỉ gửi `PolicyReport` trên stream đã nhận `PolicyUpdate`, nên Gateway cũ không gặp frame lạ và không đóng phiên |
| Gateway mới, Agent Management cũ | `policy_waiting` luôn vắng, `FetchPolicy` không được gọi |
| Agent khai mục server chưa biết | Bỏ qua. Nâng server xong thì bước khởi động lại Gateway làm Agent mở phiên và khai lại |

**Trần cho một Agent.** Gateway chuyển tối đa 60 `PolicyReport` mỗi phút cho mỗi Agent, đếm theo `agent_id` như luồng 5. Vượt thì bỏ báo cáo và đếm; còn lệch thì lần đối chiếu sau gửi lại policy và Agent báo lại. Báo cáo không trả lời `PolicyUpdate` mới nhất bị bỏ từ trước bước này nên không tính vào trần, và không làm đóng phiên.

### 23.2 gRPC của Agent Management

Các trường thêm vào hợp đồng đang có, khối đầy đủ ở [06.11](11-dang-ky-agent.md), [06.1](01-giao-tiep-agent-server.md), [06.19](19-alert-management.md) và [06.23](23-danh-tinh-va-quan-tri.md):

| Trường | Việc |
| --- | --- |
| `OpenSessionRequest.policy_sections` = 12 | Chép từ `Hello` |
| `OpenSessionResponse.policy_waiting` = 5 | Có policy cần gửi; Gateway gọi `FetchPolicy` sau `HelloResult` và bí mật mã gỡ nếu có |
| `SessionCheck.policy_waiting` = 4 | Như trên, bù cho thông báo bị mất; chỉ có nghĩa khi phiên còn hiện hành |
| `AGENT_DOWNLINK_KIND_POLICY_CHANGED` = 4 | Policy đích của Agent có thể đã đổi. Gateway bản cũ bỏ qua loại lạ |
| `AgentGroup`: `parent_id` = 4, `revision` = 5, `deleted_at` = 6 | `parent_id` là nhóm phía trên **gần nhất mà người xem được thấy**; rỗng khi không có. Người được cấp A và C trong nhánh A/B/C thì C nằm dưới A, nên tổng số Máy của A khớp với kết quả lọc theo A |
| `CreateAgentGroupRequest.parent_id` = 3 | Rỗng là nhóm gốc |
| `ListMachinesRequest`: `policy_state` = 8, `policy_slow` = 9 | Lọc theo trạng thái áp dụng. Cursor gắn với cả hai |
| `Machine`: `policy_state` = 10, `policy_slow` = 11 | Trạng thái chung của Máy |
| `GetMachineResponse.policy` = 10, kiểu `repeated MachinePolicySection` | Từng mục: trạng thái, lỗi, giờ báo cáo. Lịch có hiệu lực và nguồn thì Console đọc từ policy của nhóm |
| `AlertFilter.group_ids` = 12, `SearchEventsRequest.group_ids` = 12, `CreateExportRequest.group_ids` = 7 | Các nhóm đã bung (mục 23.4). Rỗng là không lọc. `AlertFilter.group_id` giữ cho API Gateway bản cũ |
| `SearchEventsRequest.group_id` = 13, `CreateExportRequest.group_id` = 8, `ExportJob.group_id` = 12 | Nhóm người dùng đã chọn: tính vào dấu vân tay của cursor, ghi kiểm toán, và để trang xuất ghi tên |

`MachinePolicySection` nằm ở `agent_administration.proto` ([06.11](11-dang-ky-agent.md)), không ở `agent_policy.proto`: tệp sau đã import tệp trước, để ngược lại thì hai tệp import vòng. Mỗi phần tử có mục, trạng thái, chậm hay không, lý do lỗi, lời giải thích và giờ báo cáo.

Phần còn lại ở tệp mới `agent_policy.proto`, chạy trên cùng cổng gRPC của Agent Management. LLD này giữ bản chép:

```protobuf
// Cây nhóm và policy (LLD 9.3 phần hai).
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "edr/internal/agentmanagement/v1/agent_presence.proto";
import "edr/lab/uplink/v1/uplink.proto";
import "google/protobuf/timestamp.proto";

// FetchPolicy và ReportPolicy chỉ dành cho Agent Gateway. Các RPC còn lại chỉ dành cho API Gateway và
// kiểm lại vai trò của actor: sai vai trò hoặc phạm vi thì PERMISSION_DENIED.
service AgentPolicyService {
  // Các mục đang lệch của đúng cặp Agent và phiên. Xoá báo cáo đang lưu của các mục đó, commit rồi
  // mới trả. Phiên không còn hiện hành thì từ chối với cùng mã lỗi như FetchCommands.
  rpc FetchPolicy(FetchPolicyRequest) returns (FetchPolicyResponse);
  // Ghi báo cáo của Agent. Kiểm phiên như FetchPolicy; mục sai khuôn bị bỏ riêng.
  rpc ReportPolicy(ReportPolicyRequest) returns (ReportPolicyResponse);

  // Mọi nhóm trong phạm vi, kèm số Máy theo trạng thái áp dụng, và tên các nhóm đã xoá.
  rpc GetGroupTree(GetGroupTreeRequest) returns (GetGroupTreeResponse);
  // Bung một nhóm thành nhóm đó cùng mọi nhóm bên dưới trong phạm vi, gồm cả nhóm đã xoá.
  rpc ResolveGroupFilter(ResolveGroupFilterRequest) returns (ResolveGroupFilterResponse);
  // Đổi tên. ALREADY_EXISTS khi trùng tên, FAILED_PRECONDITION GROUP_CHANGED khi revision cũ.
  rpc RenameAgentGroup(RenameAgentGroupRequest) returns (RenameAgentGroupResponse);
  // Dời cả nhánh. FAILED_PRECONDITION: GROUP_CYCLE, GROUP_TOO_DEEP, GROUP_CHANGED, POLICY_IMPACT_CHANGED.
  rpc MoveAgentGroup(MoveAgentGroupRequest) returns (MoveAgentGroupResponse);
  // Xoá nhóm trống. FAILED_PRECONDITION GROUP_NOT_EMPTY kèm ba con số trong metadata của ErrorInfo.
  rpc DeleteAgentGroup(DeleteAgentGroupRequest) returns (DeleteAgentGroupResponse);
  // Chuyển 1–100 Máy sang một nhóm.
  rpc MoveMachines(MoveMachinesRequest) returns (MoveMachinesResponse);

  // Policy riêng và policy đích của một nhóm.
  rpc GetGroupPolicy(GetGroupPolicyRequest) returns (GetGroupPolicyResponse);
  // Lưu hoặc xem trước. FAILED_PRECONDITION: POLICY_VERSION_CONFLICT, POLICY_SECTION_LOCKED, POLICY_IMPACT_CHANGED.
  rpc SaveGroupPolicy(SaveGroupPolicyRequest) returns (SaveGroupPolicyResponse);
  // Một trang lịch sử, mới nhất trước, không kèm nội dung.
  rpc ListPolicyVersions(ListPolicyVersionsRequest) returns (ListPolicyVersionsResponse);
  // Nội dung một phiên bản và của phiên bản ngay trước nó, để Console hiện phần khác nhau.
  rpc GetPolicyVersion(GetPolicyVersionRequest) returns (GetPolicyVersionResponse);
  // Quay về một phiên bản cũ. Cùng xem trước, xác nhận và mã lỗi với SaveGroupPolicy.
  rpc RestorePolicyVersion(RestorePolicyVersionRequest) returns (RestorePolicyVersionResponse);
}

// Gateway hỏi policy cho một phiên nó đang giữ.
message FetchPolicyRequest {
  string gateway_instance_id = 1; // Tiến trình đã mở phiên; khác thì bị từ chối.
  SessionRef session = 2; // Lấy từ ngữ cảnh stream, không từ frame của Agent.
}

message FetchPolicyResponse {
  repeated edr.lab.uplink.v1.PolicySectionContent sections = 1; // Gateway đẩy nguyên trong một PolicyUpdate; rỗng thì không đẩy.
}

// Gateway chuyển báo cáo của Agent.
message ReportPolicyRequest {
  string gateway_instance_id = 1; // Như FetchPolicyRequest.
  SessionRef session = 2; // Như FetchPolicyRequest.
  repeated edr.lab.uplink.v1.PolicySectionStatus sections = 3; // Chép nguyên từ PolicyReport.
}

message ReportPolicyResponse {
  bool commands_waiting = 1; // Có lệnh vừa gửi được nhờ báo cáo này; Gateway gọi FetchCommands ngay.
}

message GetGroupTreeRequest {
  AdminActor actor = 1; // Danh tính và phạm vi từ Identity & Access.
}

message GetGroupTreeResponse {
  repeated GroupNode groups = 1; // Nhóm đang dùng trong phạm vi, tối đa 1.000.
  repeated AgentGroup deleted = 2; // Nhóm xoá trong 460 ngày gần nhất, trong phạm vi. Hai danh sách cộng lại tối đa 2.000 (Đ18).
}

// Một nhóm trên cây. Các số chỉ đếm Máy nằm thẳng trong nhóm; Console tự cộng nhóm con.
message GroupNode {
  AgentGroup group = 1; // Tên, nhóm cha, revision.
  uint32 machines = 2; // Máy có Agent hiện hành.
  uint32 applied = 3; // Đã áp dụng.
  uint32 pending = 4; // Đang chờ, gồm cả chậm.
  uint32 slow = 5; // Chậm, đã nằm trong pending.
  uint32 failed = 6; // Lỗi.
  uint32 unsupported = 7; // Agent chưa hỗ trợ.
  bool has_own_policy = 8; // Nhóm có giá trị riêng hoặc đang khoá, để đánh dấu trên cây.
  UpgradeCounts upgrade = 9; // Máy nằm thẳng trong nhóm (06.21 mục 5.2).
}

message ResolveGroupFilterRequest {
  AdminActor actor = 1; // Danh tính và phạm vi.
  string group_id = 2; // Nhóm đã chọn; ngoài phạm vi thì PERMISSION_DENIED.
}

message ResolveGroupFilterResponse {
  bool everything = 1; // Đã chọn nhóm gốc: không lọc theo nhóm.
  repeated string group_ids = 2; // Các nhóm cần lọc khi everything là sai; luôn có ít nhất nhóm đã chọn.
}

message RenameAgentGroupRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ (Đ13).
  string group_id = 2; // Nhóm cần đổi tên.
  string name = 3; // Tên mới.
  int32 expected_revision = 4; // Revision đang xem.
}

message RenameAgentGroupResponse {
  AgentGroup group = 1; // Nhóm sau khi đổi.
}

message MoveAgentGroupRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string group_id = 2; // Gốc của nhánh cần dời.
  string new_parent_id = 3; // Nhóm cha mới.
  int32 expected_revision = 4; // Revision đang xem.
  bool dry_run = 5; // true: chỉ tính ảnh hưởng.
  string confirmed_losses = 6; // PolicyImpact.losses_digest đã xác nhận; bỏ trống khi không nhóm nào mất giá trị.
}

message MoveAgentGroupResponse {
  AgentGroup group = 1; // Nhóm sau khi dời; vắng khi dry_run.
  PolicyImpact impact = 2; // Ảnh hưởng của lần dời.
}

message DeleteAgentGroupRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string group_id = 2; // Nhóm cần xoá.
  int32 expected_revision = 3; // Revision đang xem.
}

message DeleteAgentGroupResponse {}

message MoveMachinesRequest {
  AdminActor actor = 1; // Administrator có cả nhóm cũ lẫn nhóm mới trong phạm vi.
  string target_group_id = 2; // Nhóm đích.
  repeated MachineToMove items = 3; // 1–100 bản cài khác nhau.
}

message MachineToMove {
  string agent_id = 1; // Bản cài hiện hành của Máy.
  string from_group_id = 2; // Nhóm người dùng đang thấy; khác nhóm thật thì kết quả là conflict.
}

message MoveMachinesResponse {
  repeated MovedMachine items = 1; // Đúng một phần tử cho mỗi Máy, theo thứ tự yêu cầu.
}

message MovedMachine {
  string agent_id = 1; // Bản cài đã yêu cầu.
  string hostname = 2; // Tên Máy; rỗng khi result là out_of_scope.
  string result = 3; // moved, unchanged, conflict, ended hoặc out_of_scope (mục 22.4).
  string group_id = 4; // Nhóm hiện tại sau thao tác; rỗng khi result là out_of_scope.
}

// Lịch quét của một nhóm. Vắng cả message là kế thừa nhóm cha.
message ScanSchedule {
  string mode = 1; // off, quick hoặc full.
  repeated uint32 iso_days = 2; // 1–7; rỗng khi mode là off.
  uint32 minute_of_day = 3; // 0–1439; 0 khi mode là off.
}

// Phần policy của riêng một nhóm ở mục lịch quét.
message ScanScheduleSetting {
  ScanSchedule value = 1; // Vắng là kế thừa.
  bool locked = 2; // Nhóm bên dưới không đặt riêng được.
}

message GetGroupPolicyRequest {
  AdminActor actor = 1; // Ba vai trò.
  string group_id = 2; // Nhóm cần xem.
}

message GetGroupPolicyResponse {
  int32 version = 1; // Phiên bản hiện hành; 0 là chưa từng đặt.
  ScanScheduleSetting scan_schedule = 2; // Phần của riêng nhóm này.
  EffectiveSchedule effective = 3; // Policy đích.
  google.protobuf.Timestamp saved_at = 4; // Lần lưu gần nhất; vắng khi version là 0.
  string saved_by_name = 5; // Người lưu gần nhất.
  PolicyListSetting scan_exclusions = 6; // Loại trừ quét của riêng nhóm này.
  PolicyListSetting app_blocks = 7; // Chặn ứng dụng của riêng nhóm này.
  EffectiveList effective_exclusions = 8; // Loại trừ quét đang có hiệu lực, gồm phần của các nhóm phía trên.
  EffectiveList effective_blocks = 9; // Chặn ứng dụng đang có hiệu lực.
  bool lists_over_limit = 10; // Nhóm vượt trần do bản cũ dời nhóm; Máy còn dùng danh sách cũ (LLD 9.4 mục 4.4).
  AgentVersionSetting agent_version = 11; // Phiên bản Agent đích của riêng nhóm này.
  EffectiveAgentVersion effective_agent_version = 12; // Đích đang có hiệu lực.
}

// Lịch đang có hiệu lực ở một nhóm và nguồn của nó.
message EffectiveSchedule {
  ScanSchedule value = 1; // Vắng khi chưa nhóm nào đặt.
  GroupRef source = 2; // Nhóm đã đặt; vắng khi chưa nhóm nào đặt.
  GroupRef locked_by = 3; // Nhóm đang khoá; vắng khi không khoá.
}

// Dẫn tới một nhóm mà người xem có thể không được thấy.
message GroupRef {
  string group_id = 1; // Rỗng khi outside_scope.
  string name = 2; // Rỗng khi outside_scope.
  bool outside_scope = 3; // Nhóm phía trên ngoài phạm vi người xem; không lộ tên.
}

message SaveGroupPolicyRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string group_id = 2; // Nhóm cần sửa.
  int32 expected_version = 3; // Phiên bản đang xem.
  ScanScheduleSetting scan_schedule = 4; // Vắng cả mục là giữ nguyên, để Console bản cũ không xoá nhầm mục nó chưa biết.
  bool dry_run = 5; // true: chỉ tính ảnh hưởng.
  string confirmed_losses = 6; // Như MoveAgentGroupRequest.
  PolicyListSetting scan_exclusions = 7; // Vắng là giữ nguyên.
  PolicyListSetting app_blocks = 8; // Vắng là giữ nguyên.
  AgentVersionSetting agent_version = 9; // Vắng là giữ nguyên.
  // Xác nhận hạ phiên bản cho mọi nhóm lấy đích từ nhóm này. Chỉ đi cùng agent_version ở mode VERSION, kể cả khi thiết đặt không
  // đổi; thiếu thì CONFIRM_DOWNGRADE_NOT_ALLOWED. Lưu đích thấp hơn mà không xác nhận thì không Máy nào hạ.
  bool confirm_downgrade = 10;
  // Tổng số Máy của các nhóm đó mà người dùng đã thấy ở bản xem trước, tức upgrade.machines. Chỉ xét khi confirm_downgrade và
  // không dry_run: tổng lúc lưu lớn hơn thì DOWNGRADE_COUNT_CHANGED. Vắng là 0.
  uint32 confirm_downgrade_machines = 11;
}

message SaveGroupPolicyResponse {
  int32 version = 1; // Phiên bản hiện hành sau thao tác.
  PolicyImpact impact = 2; // Ảnh hưởng của lần lưu.
}

// Ảnh hưởng của một thay đổi. Dùng chung cho lưu, khoá, quay về và dời nhóm.
message PolicyImpact {
  uint32 groups = 1; // Số nhóm có policy đích đổi.
  uint32 machines = 2; // Số Máy hiện hành trong các nhóm đó.
  uint32 unsupported_machines = 3; // Trong đó, số Máy đã mở phiên mà Agent chưa hỗ trợ.
  repeated PolicyLoss losses = 4; // Các nhóm bên dưới sẽ mất giá trị riêng hoặc khoá riêng, theo thứ tự ID.
  string losses_digest = 5; // SHA-256 hex của losses; rỗng khi losses rỗng. Gửi lại nguyên khi xác nhận.
  UpgradeImpact upgrade = 6; // Vắng khi lần lưu không đụng phiên bản Agent đích.
}

message PolicyLoss {
  string group_id = 1; // Nhóm mất giá trị.
  string name = 2; // Tên nhóm.
  ScanScheduleSetting scan_schedule = 3; // Giá trị sẽ mất.
  repeated PolicyListLoss lists = 4; // Hai danh sách sẽ mất; vắng mục nào là không mất mục đó.
  AgentVersionSetting agent_version = 5; // Giá trị sẽ mất; vắng khi không mất mục này.
}

message ListPolicyVersionsRequest {
  AdminActor actor = 1; // Ba vai trò.
  string group_id = 2; // Nhóm cần xem.
  int32 limit = 3; // 1–100, mặc định 50.
  int32 before_version = 4; // Chỉ trả phiên bản nhỏ hơn số này; 0 là từ bản mới nhất.
}

message ListPolicyVersionsResponse {
  repeated PolicyVersion items = 1; // Mới nhất trước.
  bool has_more = 2; // Còn bản cũ hơn.
}

message PolicyVersion {
  int32 version = 1; // Số phiên bản của nhóm.
  google.protobuf.Timestamp created_at = 2; // Giờ lưu.
  string created_by_name = 3; // Người lưu.
  string origin = 4; // save, restore, parent_lock, group_move hoặc group_delete.
  int32 restored_from = 5; // Phiên bản được quay về; 0 khi không phải restore.
  GroupRef cause = 6; // Nhóm đang khoá, khi origin là parent_lock hoặc group_move.
}

message GetPolicyVersionRequest {
  AdminActor actor = 1; // Ba vai trò.
  string group_id = 2; // Nhóm cần xem.
  int32 version = 3; // Phiên bản cần xem.
}

message GetPolicyVersionResponse {
  PolicyVersion version = 1; // Ai lưu, lúc nào, vì sao.
  ScanScheduleSetting scan_schedule = 2; // Nội dung của phiên bản này.
  ScanScheduleSetting previous_scan_schedule = 3; // Nội dung của bản ngay trước; vắng khi không có hoặc đã xoá theo hạn.
  // Hai danh sách; vắng khi phiên bản do Agent Management bản cũ lưu, vì bản đó không nói gì về danh sách.
  PolicyListSetting scan_exclusions = 4;
  PolicyListSetting app_blocks = 5;
  // Của phiên bản gần nhất trước đó CÓ danh sách, để so; vắng khi không có.
  PolicyListSetting previous_scan_exclusions = 6;
  PolicyListSetting previous_app_blocks = 7;
  AgentVersionSetting agent_version = 8; // Vắng khi phiên bản do bản cũ lưu.
  AgentVersionSetting previous_agent_version = 9; // Của phiên bản gần nhất trước đó có mục này.
}

message RestorePolicyVersionRequest {
  AdminActor actor = 1; // Administrator có phạm vi toàn bộ.
  string group_id = 2; // Nhóm cần sửa.
  int32 version = 3; // Phiên bản muốn quay về.
  int32 expected_version = 4; // Phiên bản đang xem.
  bool dry_run = 5; // true: chỉ tính ảnh hưởng.
  string confirmed_losses = 6; // Như MoveAgentGroupRequest.
  // Như SaveGroupPolicyRequest. Chỉ đi cùng includes_agent_version và một phiên bản cũ có đích là một số phiên bản; dấu
  // "đã xác nhận hạ" ghi ở phiên bản cũ không được mang theo (06.21 Đ7).
  bool confirm_downgrade = 7;
  // false (Console bản cũ): giữ nguyên thiết đặt đích hiện tại. true: bên gọi đã cho người dùng xem và quay về cả đích.
  bool includes_agent_version = 8;
  uint32 confirm_downgrade_machines = 9; // Như SaveGroupPolicyRequest.
}

message RestorePolicyVersionResponse {
  int32 version = 1; // Phiên bản hiện hành sau thao tác.
  PolicyImpact impact = 2; // Ảnh hưởng của lần quay về.
}

// Một mục của loại trừ quét hoặc chặn ứng dụng.
message PolicyEntry {
  string kind = 1; // folder, file hoặc sha256; chặn ứng dụng không nhận folder.
  string value = 2; // Đường dẫn đã chuẩn hoá, hoặc 64 ký tự hex thường.
  string note = 3; // Vì sao có mục này, 1–200 ký tự.
}

// Phần của riêng một nhóm ở một danh sách.
message PolicyListSetting {
  repeated PolicyEntry entries = 1; // Theo thứ tự người dùng nhập.
  bool locked = 2; // Nhóm bên dưới không thêm được.
}

// Danh sách đang có hiệu lực ở một nhóm.
message EffectiveList {
  repeated EffectiveEntry entries = 1; // Đã cộng dồn, tối đa 500; nhóm đang vượt trần thì trả đủ.
  GroupRef locked_by = 2; // Nhóm đang khoá; vắng khi không khoá.
}

message EffectiveEntry {
  PolicyEntry entry = 1; // note rỗng khi nguồn ngoài phạm vi người xem.
  GroupRef source = 2; // Nhóm đã thêm mục này.
}

// Danh sách một nhóm bên dưới sẽ mất.
message PolicyListLoss {
  string section = 1; // scan_exclusions hoặc app_blocks.
  uint32 entries = 2; // Số mục sẽ mất.
  bool locked = 3; // Mất cả khoá riêng.
}

// Nhóm nói gì về phiên bản Agent đích (06.21 mục 4.1).
enum AgentVersionMode {
  AGENT_VERSION_MODE_UNSPECIFIED = 0; // Không hợp lệ: INVALID_ARGUMENT.
  AGENT_VERSION_MODE_INHERIT = 1; // Theo nhóm cha.
  AGENT_VERSION_MODE_KEEP = 2; // Giữ nguyên bản đang chạy, dù nhóm cha có đích.
  AGENT_VERSION_MODE_VERSION = 3; // Đúng phiên bản ở trường version.
}

// Phần của riêng một nhóm.
message AgentVersionSetting {
  AgentVersionMode mode = 1; // Ba lựa chọn của 06.21 mục 4.1.
  string version = 2; // Chỉ có khi mode là VERSION.
  bool locked = 3; // Nhóm bên dưới không đặt riêng được.
  bool downgrade_confirmed = 4; // Chỉ chiều trả về: lần lưu đó có kèm xác nhận hạ. Server bỏ qua ở chiều gửi lên.
}

// Đích đang có hiệu lực ở một nhóm.
message EffectiveAgentVersion {
  string version = 1; // Rỗng là không có đích.
  GroupRef source = 2; // Nhóm đã đặt; vắng khi chưa nhóm nào đặt.
  GroupRef locked_by = 3; // Nhóm đang khoá; vắng khi không khoá.
  bool available = 4; // Gói còn trong danh mục. false thì trang nói Máy chưa nhận được.
  bool halted = 5; // Phiên bản đang ngừng.
  google.protobuf.Timestamp downgrade_confirmed_at = 6; // Lần xác nhận hạ còn hiệu lực; vắng khi không có.
}

// Số Máy theo trạng thái nâng cấp (06.21 mục 5.2). Máy của nhóm không có đích không nằm trong số nào.
message UpgradeCounts {
  uint32 on_target = 1; // Đã lên.
  uint32 waiting = 2; // Đang chờ.
  uint32 downloading = 3; // Đang tải.
  uint32 restarting = 4; // Chờ khởi động lại.
  uint32 failed = 5; // Lỗi.
  uint32 higher = 6; // Cao hơn đích.
  uint32 unsupported = 7; // Agent chưa hỗ trợ.
}

// Ảnh hưởng của một lần đặt đích, tính trên mọi nhóm lấy đích từ nhóm đang lưu (06.21 mục 6.2).
message UpgradeImpact {
  uint32 upgrade = 1; // Máy sẽ nâng cấp.
  uint32 downgrade = 2; // Máy đang chạy bản cao hơn; chỉ hạ khi có xác nhận.
  uint32 on_target = 3; // Máy đã ở đích.
  uint32 unsupported = 4; // Máy có Agent chưa hỗ trợ.
  int64 download_bytes = 5; // Lượng tải ước tính.
  uint32 machines = 6; // Tổng số Máy hiện hành của các nhóm đó.
}
```

Cả mười ba RPC phải có trong bảng quyền theo danh tính mTLS của Agent Management.

### 23.3 REST

| Tuyến | Quyền | Trả về |
| --- | --- | --- |
| `GET /api/v1/agent-groups/tree` | `groups.read` | Cây nhóm, số Máy theo trạng thái, tên nhóm đã xoá |
| `POST /api/v1/agent-groups` | `groups.write` | Như hiện nay, thêm `parent_id` tuỳ chọn |
| `POST /api/v1/agent-groups/{group_id}/rename`, `/move`, `/delete` | `groups.write` | Nhóm sau thao tác; `move` kèm `impact`; `delete` trả 204 |
| `GET /api/v1/agent-groups/{group_id}/policy` | `policies.read` | Giá trị riêng, giá trị có hiệu lực, phiên bản |
| `PUT /api/v1/agent-groups/{group_id}/policy` | `policies.write` | `version` và `impact`; `dry_run` thì chưa lưu |
| `GET /api/v1/agent-groups/{group_id}/policy/versions`, `/versions/{version}` | `policies.read` | Lịch sử; một phiên bản và bản ngay trước |
| `POST /api/v1/agent-groups/{group_id}/policy/versions/{version}/restore` | `policies.write` | Như `PUT` |
| `POST /api/v1/machines/move` | `machines.move` | 200 với kết quả từng Máy |
| `POST /api/v1/events/search`, `POST /api/v1/events/exports` | Như hiện nay | Thân nhận thêm `group_id` tuỳ chọn; việc xuất trả lại `group_id` |
| `GET /api/v1/alerts`, `GET /api/v1/alerts/summary` | `alerts.read` | `group_id` tuỳ chọn, gồm cả nhóm con |

```json
{
  "expected_version": 3,
  "scan_schedule": { "value": { "mode": "quick", "days": [1, 2, 3, 4, 5], "time": "12:30" }, "locked": false },
  "dry_run": false,
  "confirmed_losses": null
}
```

`value` là `null` khi kế thừa, `{"mode": "off"}` khi không quét. Thiếu hẳn `value` hoặc `locked` thì 400, để một thân viết thiếu không bỏ mất lịch. Vắng cả `scan_schedule` là giữ nguyên. Trả về:

```json
{
  "version": 4,
  "impact": { "groups": 2, "machines": 42, "unsupported_machines": 3, "losses": [], "losses_digest": null }
}
```

`GET /agent-groups/tree`. `parent_id` là `null` ở nhóm trên cùng; các số chỉ đếm Máy nằm thẳng trong nhóm:

```json
{
  "groups": [
    { "group_id": "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11", "name": "Kế toán", "parent_id": "00000000-0000-4000-8000-000000000001",
      "revision": 1, "created_at": "2026-12-25T07:35:10Z", "machines": 38,
      "policy": { "applied": 31, "pending": 4, "slow": 1, "failed": 0, "unsupported": 3 }, "has_own_policy": true }
  ],
  "deleted": [ { "group_id": "7a2e…", "name": "Kho cũ", "deleted_at": "2026-12-20T02:00:00Z" } ]
}
```

`GET /agent-groups/{group_id}/policy`. `saved_at` và `saved_by_name` là `null` khi `version` là 0. Nhóm nguồn ngoài phạm vi thì `group_id` và `name` là `null`, `outside_scope` là `true`:

```json
{
  "version": 3,
  "scan_schedule": { "value": null, "locked": false },
  "effective": { "value": { "mode": "quick", "days": [1, 2, 3, 4, 5], "time": "12:30" },
                 "source": { "group_id": "6f1d…", "name": "Kế toán", "outside_scope": false }, "locked_by": null },
  "saved_at": "2026-12-28T07:32:25Z", "saved_by_name": "hoa"
}
```

Các tuyến còn lại. Trường lạ trong thân thì 400:

| Tuyến | Khuôn |
| --- | --- |
| `POST …/rename` | Gửi `{ name, expected_revision }`, nhận `{ group }` |
| `POST …/move` | Gửi `{ new_parent_id, expected_revision, dry_run, confirmed_losses }`, nhận `{ group, impact }`. Hai trường cuối tuỳ chọn |
| `POST …/delete` | Gửi `{ expected_revision }`, nhận 204 |
| `POST …/versions/{version}/restore` | Gửi `{ expected_version, dry_run, confirmed_losses }`, nhận như `PUT …/policy` |
| Lưu, quay về, dời nhóm | `impact.losses` là mảng `{ group_id, name, scan_schedule }`. Dời nhóm và đổi tên trả `group` theo khuôn của `GET /agent-groups`; dời với `dry_run` thì `group` là `null` |
| `GET …/policy/versions?limit=&before_version=` | `{ items, has_more }`. Mỗi phần tử có `version`, `created_at`, `created_by_name`, `origin`, `restored_from`, `cause` (khuôn như `source`) |
| `GET …/policy/versions/{version}` | Một phần tử như trên, thêm `scan_schedule` và `previous_scan_schedule` (`null` khi không có bản trước) |
| `POST /machines/move` | Gửi `{ target_group_id, machines: [{ agent_id, from_group_id }] }`, nhận `{ items: [{ agent_id, hostname, result, group_id }] }`; `hostname` và `group_id` là `null` khi `out_of_scope`. Thân tối đa 64 KiB |
| `GET /machines/{machine_id}` | `policy` là mảng `{ section, state, slow, failure, detail, reported_at }` |

`GET /agent-groups`, và `groups` trong `GET /machines`, có thêm `parent_id` và `revision`.

`GET /machines` nhận thêm `policy_state` (`applied`, `pending`, `failed`, `unsupported`) và `policy_slow=true`; mỗi Máy có thêm hai trường đó. `GET /machines/{machine_id}` thêm `policy`.

| HTTP | Mã | Khi nào |
| --- | --- | --- |
| 400 | `INVALID_REQUEST` | Thiếu trường, tên rỗng hay quá dài, ngày hoặc giờ sai, quá 100 Máy, ID trùng |
| 403 | `FORBIDDEN` | Thiếu quyền; nhóm ngoài phạm vi; tài khoản giới hạn nhóm gọi thao tác sửa cây hoặc policy |
| 404 | `NOT_FOUND` | Nhóm không tồn tại hoặc đã xoá; phiên bản không có hoặc đã xoá theo hạn |
| 409 | `GROUP_NAME_CONFLICT` | Tên đang dùng ở nhóm khác |
| 409 | `GROUP_CHANGED` | Nhóm vừa được đổi tên hoặc dời |
| 409 | `GROUP_TOO_DEEP`, `GROUP_CYCLE`, `GROUP_LIMIT`, `GROUP_ROOT_FIXED` | Quá 5 tầng; dời vào chính nhánh của nó; quá trần nhóm (Đ18); đổi tên, dời hay xoá nhóm gốc |
| 409 | `GROUP_NOT_EMPTY` | Còn Máy, nhóm con hoặc token còn hiệu lực. Thân lỗi có thêm ba số nguyên `machines`, `children`, `tokens` cạnh `code` |
| 409 | `APPROVAL_GROUP_CHANGED` | Duyệt cài lại khi Máy vừa được chuyển nhóm (mục 22.4) |
| 409 | `POLICY_VERSION_CONFLICT` | Có người vừa lưu |
| 409 | `POLICY_SECTION_LOCKED` | Nhóm phía trên đang khoá mục này |
| 409 | `POLICY_IMPACT_CHANGED` | Danh sách nhóm mất giá trị khác với bản đã xác nhận, hoặc chưa xác nhận |
| 503 | `TEMPORARILY_UNAVAILABLE` | Agent Management hoặc PostgreSQL dừng, không ghi được kiểm toán |

### 23.4 Lọc theo nhóm cha

Bốn trang cùng một nghĩa: chọn một nhóm là chọn nhóm đó **và mọi nhóm bên dưới, trong phạm vi của người xem**.

```sql
WITH RECURSIVE under AS (
  SELECT group_id FROM agent_group WHERE group_id = $1
  UNION -- Không phải UNION ALL: dữ liệu hỏng có vòng thì vẫn dừng.
  SELECT g.group_id FROM agent_group g JOIN under u ON g.parent_id = u.group_id
  WHERE g.deleted_at IS NULL OR g.deleted_at > statement_timestamp() - interval '460 days') -- Nhóm xoá lâu hơn thì không còn dữ liệu.
SELECT group_id FROM under WHERE $2 OR group_id = ANY($3::uuid[]) -- Phạm vi của người xem.
ORDER BY group_id;
```

| Trang | Lọc theo nhóm nào | Ai bung cây |
| --- | --- | --- |
| Máy, Lệnh | Nhóm **hiện tại** của Máy | Agent Management, ngay trong câu đọc |
| Cảnh báo, Sự kiện | Nhóm **lúc nhận** | API Gateway gọi `ResolveGroupFilter`, rồi gửi danh sách ID. Từ ticket 28, riêng trang Cảnh báo do Alert Management tự bung bằng bản chép cây nhóm của nó ([LLD 9.14 mục 6.1](09-14-dashboard-va-so-lieu-theo-ngay.md#61-nhóm-đang-chọn)): Agent Management dừng thì trang này vẫn lọc được |

- Gồm cả nhóm xoá trong 460 ngày gần nhất, nên sự kiện cũ của một nhóm con đã xoá vẫn tìm được qua nhóm cha. Sự kiện giữ tối đa 90 ngày, quét lại một luật trên sự kiện cũ có thể sinh cảnh báo mới, và cảnh báo giữ 365 ngày. Cộng lại là 455 ngày, nên nhóm xoá lâu hơn không còn gì để tìm. Danh sách vì vậy không quá 2.000 nhóm.
- Chọn nhóm gốc là không lọc theo nhóm. Câu đọc giống hệt lúc không lọc nên không chậm thêm, và không bỏ sót dữ liệu của nhóm đã mất sau khi khôi phục database.
- Không gọi được `ResolveGroupFilter` thì trả 503. Không đoán, không trả kết quả thiếu.
- Mỗi trang kết quả bung lại một lần. Cây đổi giữa hai trang thì trang sau theo cây mới; dữ liệu không lặp vì vị trí trang không phụ thuộc nhóm. Cursor gắn với **nhóm đã chọn**, không gắn với danh sách đã bung, nên cây đổi không làm **Tải thêm** báo lỗi.

**Event Search** chưa có bộ lọc nhóm. Nó giao danh sách ID với phạm vi trong `actor` rồi dùng kết quả làm phạm vi đọc, nên câu ClickHouse giữ nguyên. Áp cho danh sách, đếm và xuất tệp. Kiểm toán `events.search` và `events.export` ghi `group_id` đã chọn, không ghi cả danh sách. Việc xuất lưu phạm vi đã thu hẹp cùng nhóm đã chọn, để trang xuất ghi rõ "Nhóm: Kế toán và nhóm con". Migration kế tiếp của Event Search:

```sql
-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE export_job ADD COLUMN filter_group_id uuid; -- Nhóm đã chọn lúc bấm Xuất, chỉ để hiện tên; NULL là không lọc. Quyền đọc vẫn theo all_groups và group_ids.
-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE export_job DROP COLUMN filter_group_id; -- Tệp đã xuất không đổi, chỉ mất dòng ghi nhóm.
```

**Alert Management** đổi điều kiện `group_id = …` thành `group_id = ANY (…)`, vẫn kèm điều kiện phạm vi.

## 24. Quy tắc phía Agent cho policy

Hợp đồng cho Agent thật; Agent giả lập làm đúng như vậy.

**Nhận policy**

1. **Luôn trả lời.** Mỗi `PolicyUpdate` được trả lời bằng một `PolicyReport` mang cùng `update_seq`, kể cả khi nội dung đã có sẵn. Server dựa vào đó để biết mục nào còn lệch.
2. **Mỗi mục độc lập.** Kiểm chuỗi băm, giải mã, ghi xuống đĩa rồi mới đổi sang bản mới. Mục lỗi thì giữ bản cũ và báo lỗi; các mục khác vẫn áp.
3. **Trọn bản cũ hoặc trọn bản mới.** Nội dung, chuỗi băm và ngày đã xử lý ghi trong một giao dịch. Agent dừng giữa chừng, mở lại thì dùng bản nào có trên đĩa. Trước khi gửi `Hello`, áp xong hoặc bỏ hẳn mọi `PolicyUpdate` của stream cũ, để `Hello` nói đúng bản đang dùng.
4. **Không so mới cũ.** Nhận nội dung nào thì dùng nội dung đó, kể cả khi trước đây đã từng dùng. Sau khi khôi phục database, server có thể gửi lại bản cũ.
5. Mất mạng thì tiếp tục dùng bản trên đĩa.

**Chạy lịch.** Một **kỳ** là một ngày địa phương có trong lịch. Agent nhớ trên đĩa **kỳ đã xử lý** gần nhất: ngày, đã bắt đầu quét mấy lần, đã xong chưa. Mỗi phút, lúc khởi động và lúc Máy thức dậy, Agent xét:

6. **Giờ dùng để xét là giờ server**, tính như mục 7 bước 4 rồi đổi sang múi giờ của Máy. Đồng hồ Windows bị chỉnh tới hay lùi nên không ảnh hưởng. Từ lúc khởi động mà chưa mở được phiên nào thì chờ 10 phút, rồi mới tạm dùng đồng hồ Máy, để Máy không có mạng vẫn được quét.
7. **Tới kỳ.** Tìm kỳ gần nhất có giờ hẹn không muộn hơn giờ hiện tại. Ngày của nó sau ngày đã xử lý thì ghi kỳ này xuống đĩa rồi xếp một lần quét. Lỡ ba kỳ thì chỉ kỳ gần nhất được quét.
8. **Nhận lịch có nội dung mới** thì ghi kỳ gần nhất đã qua là đã xử lý xong, không quét (Đ14). Nhận lại đúng nội dung đang dùng thì giữ nguyên.
9. **Ngày đã xử lý nằm ở tương lai.** Có giờ server mà thấy ngày đã xử lý muộn hơn hôm nay quá một ngày, thì đồng hồ Máy đã từng chạy nhanh lúc mất mạng: đặt lại như bước 8. Không có bước này thì Máy ngừng quét tới ngày đó.
10. **Mỗi lúc một lần quét.** Tới kỳ mà đang có lần quét khác thì chờ. Lệnh và lịch cùng chờ thì lệnh chạy trước. Lệnh phải chờ lịch thì báo `RECEIVED` kèm `WAITING_SCAN`; lịch xong mà còn phải chờ một lệnh khác thì báo lại `RECEIVED` không kèm lý do.
11. **Bị ngắt vì Agent hoặc Máy tắt** (Đ19). Khởi động lại mà kỳ gần nhất chưa xong và mới bắt đầu một lần thì quét lại; đã bắt đầu hai lần thì bỏ. Kỳ còn đang chờ, chưa bắt đầu, thì vẫn được quét. Đã tới kỳ mới thì chỉ quét kỳ mới.
12. **Bộ quét đứng yên 1 giờ** thì dừng như mục 7 bước 6, coi kỳ đó là xong, không quét lại. Bộ quét báo lỗi cũng vậy. Cả hai không có báo cáo quét.
13. **Đổi lịch khi đang quét** thì lần quét đó chạy tới hết.
14. **Giờ mùa hè.** Kỳ tính theo ngày nên giờ lặp lại không làm quét hai lần. Giờ hẹn không tồn tại trong ngày đổi giờ thì chạy khi giờ địa phương vượt qua nó.
15. Quét xong thì gửi `ScanReport` với `source` là lịch, không có `command_id`. Báo cáo ghi xuống đĩa cùng lúc kỳ thành đã xong; hàng đợi đầy thì xếp khi có chỗ.

## 25. Quyền và kiểm toán của phần policy

| Hành động | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| `groups.read`, `policies.read` | Có | Có | Có |
| `groups.write`, `policies.write` | Có, cần phạm vi toàn bộ | Không | Không |
| `machines.move` | Có, cần cả hai nhóm | Không | Không |

**Phạm vi nhóm** (Đ13). Người giới hạn nhóm chỉ thấy các nhóm được cấp. Nhóm được cấp mà nhóm cha không được cấp thì hiện dưới nhóm phía trên gần nhất họ thấy được, hoặc ở tầng trên cùng khi không có. Lịch lấy từ một nhóm ngoài phạm vi vẫn hiện giá trị, vì nó quyết định Máy của họ chạy thế nào, nhưng nguồn chỉ ghi "một nhóm phía trên ngoài phạm vi của bạn".

| Thao tác | Bản ghi kiểm toán |
| --- | --- |
| Tạo, đổi tên, dời, xoá nhóm | `agent_group.create`, `agent_group.rename`, `agent_group.move`, `agent_group.delete`, loại đối tượng `agent_group`; `details` có tên hoặc nhóm cha trước và sau, `move` thêm số nhóm và số Máy bị ảnh hưởng |
| Lưu policy, gồm khoá và mở khoá | `agent_policy.save`, đối tượng là nhóm nên loại cũng là `agent_group`; `details` có hai số phiên bản, giá trị trước và sau, số nhóm, số Máy |
| Tự khôi phục nhóm lúc khởi động (mục 20.2) | `agent_group.restore`, người thực hiện là hệ thống; `details` có nhóm cha cũ và tên cũ |
| Quay về bản cũ | `agent_policy.restore`, như trên, thêm phiên bản được quay về |
| Nhóm bên dưới mất giá trị riêng | Một dòng `agent_policy.clear` cho mỗi nhóm; `details` có giá trị đã mất và nhóm đang khoá |
| Chuyển Máy | Một dòng `machine.move` cho mỗi Máy đã chuyển, loại đối tượng `machine`, ID là Machine ID; `details` có bản cài, nhóm cũ và nhóm mới |
| Chuyển Máy, có Máy ngoài phạm vi | Một dòng `machine.move` thất bại cho cả yêu cầu, lý do `OUT_OF_SCOPE`; `details` có các bản cài đó và nhóm đích |
| Sửa cây, policy hoặc xem nhóm ngoài phạm vi; chuyển Máy mà sai vai trò hoặc nhóm đích ngoài phạm vi | Dòng thất bại, lý do `FORBIDDEN` |
| Lọc Máy, Cảnh báo hoặc Sự kiện theo nhóm ngoài phạm vi | Dòng `agent_group.read` thất bại, đối tượng là nhóm đã chọn, lý do `FORBIDDEN`. Lọc được thì Agent Management không ghi |
| Bị từ chối vì trùng tên, phiên bản cũ, nhóm đang khoá, cây sai | Dòng thất bại với mã lỗi, ghi bằng giao dịch riêng; ghi lỗi thì vẫn từ chối |
| Xem trước (`dry_run`), kể cả khi bị từ chối; Agent báo đã áp | Không ghi |

Xem policy hay lịch sử của nhóm ngoài phạm vi ghi hành động `agent_policy.read`, và không ghi được dòng đó thì trả 503, như khi mở một lệnh (mục 6.3). Sửa bị từ chối mà không ghi được thì vẫn từ chối.

Các trường của `details`; lịch viết như ở REST (`{ value, locked }`):

| Hành động | Trường |
| --- | --- |
| `agent_group.create`, `agent_group.delete` | `name`, `parent_id` |
| `agent_group.rename` | `name_before`, `name_after` |
| `agent_group.move` | `parent_before`, `parent_after`, `groups`, `machines` |
| `agent_group.restore` | `name_before`, `name_after`, `parent_before`, `parent_after` |
| `agent_policy.save`, `agent_policy.restore` | `version_before`, `version_after`, `before`, `after`, `groups`, `machines`; `restore` thêm `restored_from` |
| `agent_policy.clear` | `lost`, `locked_by` |

## 26. Trang của phần policy

Người không có quyền sửa thấy cùng nội dung nhưng không có nút sửa nào. Phiên đăng nhập không cho biết phạm vi nhóm, nên Administrator không thấy nhóm gốc trong cây được coi là người giới hạn nhóm (Đ13).

**Trang Nhóm** (`/groups`, `/groups/{id}`), thêm mục **Nhóm** trên thanh điều hướng cho cả ba vai trò.

- Bên trái là cây: tên, tổng số Máy gồm cả nhóm con, dấu cho nhóm có policy riêng, số Máy lỗi và chậm nếu có. Bấm một con số thì sang trang Máy đã lọc đúng nhóm và trạng thái đó.
- Bên phải là nhóm đang chọn, gồm phần **Lịch quét** và **Lịch sử**. Phần lịch luôn ghi lịch đang có hiệu lực và nguồn: "Quét nhanh, thứ Hai–thứ Sáu, 12:30, theo giờ của từng Máy. Kế thừa từ Kế toán."
- Sửa lịch có ba lựa chọn: **Kế thừa nhóm cha**, **Không quét theo lịch**, **Đặt lịch riêng**. Ô **Khoá cho các nhóm bên dưới** đi kèm. Ở nhóm gốc, lựa chọn đầu là **Chưa đặt lịch**, vì nó không có nhóm cha.
- Nhóm phía trên đang khoá thì phần sửa tắt, ghi "Toàn tổ chức đang khoá lịch quét".
- **Lưu** mở hộp xác nhận: "2 nhóm, 42 Máy sẽ đổi lịch. 3 Máy có Agent chưa hỗ trợ nên không đổi." Có nhóm mất giá trị thì liệt kê từng nhóm kèm lịch sẽ mất. Dời nhóm và quay về bản cũ dùng cùng hộp này.
- Có người vừa lưu: "`lan` vừa lưu phiên bản 4 lúc 14:32. Thay đổi của bạn chưa được lưu." Phần đang nhập còn nguyên, kèm nút **Xem bản mới**; bấm nút này thì bản mới thay phần đang nhập, còn đọc bản mới lỗi thì giữ phần đang nhập và nói chưa đọc được. Danh sách mất giá trị vừa đổi thì hộp xác nhận hiện danh sách mới và hỏi lại.
- Đang sửa dở lịch mà bấm một liên kết bất kỳ (nhóm khác, con số, thanh điều hướng) hoặc **Tạo nhóm con** thì hỏi trước: **Ở lại** hay **Bỏ và đi tiếp**. Giới hạn: nút Quay lại của trình duyệt, tải lại và đóng tab thì không hỏi.
- **Lịch sử**: phiên bản, người, giờ, lý do ("Quay về bản 2", "Bị xoá vì Toàn tổ chức khoá"). Mở một dòng thì thấy lịch trước và sau, kèm nút **Quay về bản này**.
- Phần **Tình trạng áp dụng** của nhóm đang chọn có số Máy ở từng trạng thái, gồm nhóm con; mỗi số dẫn sang trang Máy như ở cây.
- Xoá nhóm chưa trống: "Còn 4 Máy, 1 nhóm con và 2 token còn hiệu lực", mỗi phần có liên kết tới chỗ xử lý.
- Trống: chỉ có nhóm gốc thì hiện nút **Tạo nhóm**. Lỗi: giữ dữ liệu đã tải, báo lỗi và nút **Thử lại**.

**Trang Máy**

- Danh sách có cột **Policy**: chữ và icon cho bốn trạng thái, thêm "chậm" khi cần; icon của từng trạng thái giống trang Nhóm. Bộ lọc có thêm trạng thái policy và ô "Chỉ Máy chậm". Hai ô này và ô nhóm nằm trên địa chỉ (`group_id`, `policy_state`, `policy_slow`), để trang Nhóm dẫn sang đúng danh sách.
- Ô chọn Máy đang có dùng thêm cho nút **Chuyển nhóm**. Hộp thoại có danh sách Máy, ô chọn nhóm đích dạng cây, lịch đang có hiệu lực ở nhóm đích, và ghi "Sự kiện và cảnh báo cũ vẫn thuộc nhóm cũ". Chưa đọc được lịch của nhóm đích thì nút **Chuyển** còn tắt. Kết quả nêu từng Máy, Máy không chuyển được đứng trước kèm lý do. Sau đó chỉ Máy vừa bị người khác chuyển còn được đánh dấu, kèm nhóm mới của nó, để xem lại rồi chuyển tiếp.
- Ngăn chi tiết có phần **Policy**: lịch có hiệu lực, nhóm nguồn, trạng thái, giờ báo cáo gần nhất. Lỗi thì có lý do và lời giải thích của Agent, hiện như văn bản thường.
- "Lần quét gần nhất" đã ghi nguồn từ Đợt 1, nay có thêm "theo lịch".

**Ô chọn nhóm** ở bốn trang lọc, tạo token và chuyển Máy dùng chung một thành phần hiện theo cây. Dưới ô ở trang Máy và Lệnh ghi "Theo nhóm hiện tại của Máy, gồm nhóm con"; ở trang Cảnh báo và Sự kiện ghi "Theo nhóm lúc nhận, gồm nhóm con". Hai trang sau có thêm phần "Nhóm đã xoá" ở cuối; hai nhóm đã xoá trùng tên (Đ15) thì ghi thêm ngày xoá. Form cấp token không chọn sẵn nhóm nào, vì lựa chọn đầu tiên là nhóm gốc. Nút **Tạo nhóm** ở trang Token đăng ký chỉ hiện với người sửa được cây nhóm.

**Trang Sự kiện.** Truy vấn đã lưu là câu chữ nên không giữ được nhóm đang lọc; hộp thoại lưu nói rõ điều đó.

**Trang Lệnh.** Lệnh Đã nhận mà đang chờ lịch thì ghi "Đang chờ lần quét theo lịch chạy xong".

**Tên nhóm.** Các trang chỉ có ID nhóm lấy tên từ `GET /agent-groups/tree`. Nhóm đã xoá hiện "Kế toán (đã xoá)". Không có tên (nhóm tạo sau bản sao đã nạp lại, hoặc xoá đã quá 460 ngày) thì hiện ID.

**Tự làm mới.** Trang Nhóm và ngăn chi tiết Máy hỏi lại mỗi 3 giây trong 2 phút sau khi lưu nếu còn Máy đang chờ, rồi 30 giây. Tab ẩn thì ngừng. Ngăn chi tiết không biết lúc lưu, nên tính 2 phút từ lúc nó thấy Máy online đang chờ, và tính lại khi Máy sang nhóm khác hoặc khi hết chờ rồi lại chờ. Bị từ chối (4xx) thì trang Nhóm, trang Máy và danh sách cảnh báo ngừng tự hỏi lại, vì mỗi lần hỏi một nhóm ngoài phạm vi là một dòng kiểm toán.

## 27. Hành vi khi lỗi của phần policy

### 27.1 Tiến trình dừng giữa chừng

| Dừng ở đâu | Hậu quả | Ai làm tiếp |
| --- | --- | --- |
| Agent Management, trước commit lúc lưu | Không gì đổi | Console báo lỗi; bấm lưu lại |
| Agent Management, sau commit mà chưa trả lời | Đã lưu phiên bản mới | Bấm lưu lại nhận `POLICY_VERSION_CONFLICT`; trang hiện bản vừa lưu của chính mình. Quay về bản cũ cũng vậy; đổi tên và dời thì nhận `GROUP_CHANGED`, trang đọc lại cây và báo đã xong khi tên hoặc nhóm cha đã đúng; tạo nhóm thì nhận `GROUP_NAME_CONFLICT`, và trang mở nhóm trùng tên nằm đúng chỗ vừa tạo |
| Agent Management, sau commit mà chưa phát thông báo | Agent chưa biết | Đối chiếu 60 giây thấy lệch |
| Agent Gateway, trước hoặc sau khi đẩy `PolicyUpdate` | Agent có thể chưa nhận | Agent nối lại, `Hello` cho biết đang dùng bản nào |
| Agent, trước khi ghi xong | Dùng trọn bản cũ | `Hello` báo bản cũ, server gửi lại |
| Agent, đã ghi mà chưa báo | Dùng bản mới | `Hello` báo bản mới |
| Agent, đang quét theo lịch | Lần quét dở, không có báo cáo | Khởi động lại thì quét lại một lần (mục 24 bước 11) |
| Máy chạy Agent Management mất điện khi đang giữ khoá cây | Người sửa sau phải chờ | PostgreSQL nhả khoá sau 30 giây (mục 4.3) |
| Agent Management, sau commit của `FetchPolicy` mà chưa trả lời | Báo cáo của mục đó đã bị xoá | Hiện Đang chờ; đối chiếu gửi lại, Agent báo lại |
| `ReportPolicy` lỗi, hoặc báo cáo bị bỏ | Như dòng trên | Như dòng trên, kể cả khi policy vừa quay về bản cũ |

### 27.2 Phần phụ thuộc bị lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy gì |
| --- | --- | --- |
| PostgreSQL của Agent Management dừng | Không lưu, không gửi policy. Agent chạy lịch trên đĩa | 503; lịch quét vẫn chạy trên Máy |
| Redpanda dừng khi lưu | Đã lưu; phát thông báo hỏng thì ghi log | Agent nhận trong 90 giây |
| Agent Gateway hoặc Agent Management dừng | Agent dùng bản trên đĩa | Trạng thái Đang chờ cho tới khi mở lại |
| Agent Management dừng, lọc theo nhóm ở trang Cảnh báo hoặc Sự kiện | API Gateway không bung được cây | 503 và "Chưa đọc được cây nhóm". Mã lỗi giống mọi 503 khác, nên trang tự đọc lại cây: cây cũng lỗi thì mới nói câu này. Không lọc theo nhóm thì trang Cảnh báo và việc tạo tệp xuất vẫn chạy; tìm sự kiện vẫn 503 vì cần phạm vi bị chặn của Agent Management |
| Identity & Access dừng | Không kiểm được phiên | Như các trang khác |
| Alert Management, Event Search, ClickHouse dừng | Không ảnh hưởng nhóm và policy | Chỉ trang tương ứng lỗi |
| Kiểm toán không ghi được | Không đổi cây, không lưu policy, không chuyển Máy | 503 |
| Đĩa của Agent đầy | Mục báo lỗi `STORAGE`, giữ bản cũ. Server gửi lại sau 1 giờ, hoặc ở phiên sau | Lỗi, kèm lý do |
| Agent báo sai chuỗi băm liên tục | Server gửi lại mỗi 60 giây, quá 60 báo cáo mỗi phút thì bỏ | Đang chờ, rồi chậm |
| Hai người cùng lưu, cùng dời | Người sau bị từ chối | Mục 26 |
| Đồng hồ PostgreSQL lùi | Mốc 5 phút và 1 giờ tới muộn hơn | Máy bị đánh dấu chậm muộn hơn; bốn trạng thái không đổi vì không dựa vào giờ |
| Giữ khoá cây lâu vì PostgreSQL chậm | Lượt chờ khoá quá 5 giây thì trả lỗi; người chờ không giữ kết nối (mục 20.2) | 503; đăng ký và sự kiện không bị ảnh hưởng |

### 27.3 Khôi phục database

Quy trình ở mục 10.3 giữ nguyên, không thêm bước. Cây nhóm, nhóm của từng Máy và policy đều về bản sao (Đ17).

- **Agent đang giữ bản mới hơn** vẫn về đúng policy của server: cả bốn dịch vụ mở lại nên mọi Agent mở phiên mới, `Hello` cho biết chuỗi băm đang dùng, và lệch thì gửi. Không cần so bản nào mới hơn (Đ11).
- **Máy chuyển nhóm sau lúc sao lưu** về nhóm cũ, và dữ liệu nhận từ đó mang nhóm cũ.
- **Nhóm tạo sau lúc sao lưu** biến mất. Sự kiện và cảnh báo của nó còn, hiện ID thay cho tên, và vẫn thấy khi không lọc hoặc khi lọc theo nhóm gốc.
- **Nhóm xoá sau lúc sao lưu** sống lại, trống.
- **Bản sao chụp trước migration `00025`** nạp được: mọi nhóm thành phẳng dưới nhóm gốc, policy trống. Agent nhận lịch trống và ngừng quét theo lịch.

Sau khi mở lại, người vận hành lọc trang Kiểm toán hai lần từ giờ sao lưu để làm lại: loại đối tượng `agent_group` cho mọi thay đổi nhóm và policy, rồi hành động `machine.move`. Hai ô này so đúng cả chuỗi, nên gõ một phần tên hành động sẽ ra danh sách trống. Kiểm toán nằm ở Identity & Access nên không lùi theo.

Database lùi khi dịch vụ **vẫn chạy** là trái quy trình ở ADR 0011. Khi đó server có thể tin một báo cáo cũ và hiện Đã áp dụng sai cho tới khi Agent mở phiên mới.

## 28. Cấu hình, số đo, triển khai của phần policy

**Cấu hình.** Không có biến môi trường mới. Hằng số có tên trong mã: 5 tầng, 1.000 nhóm đang dùng, 2.000 tính cả nhóm xoá trong 460 ngày, 100 Máy một lần chuyển, 1.000 thông báo mỗi lần lưu với nhịp 100 mỗi giây, chậm sau 5 phút, gửi lại mục lỗi sau 1 giờ, 60 báo cáo mỗi phút mỗi Agent, giữ lịch sử 365 ngày.

Alert Management không khởi động khi `EDR_ALERT_MANAGEMENT_RETENTION` quá 400 ngày (mặc định 365). Giữ cảnh báo quá lâu so với mốc 460 ngày ở mục 23.4 thì lọc theo nhóm cha sẽ thiếu cảnh báo của nhóm con đã xoá mà không báo gì. Với mặc định thì không thiếu; đặt hạn lưu trên 370 ngày thì cảnh báo sinh muộn có thể sống lâu hơn mốc đó tối đa 30 ngày.

| Số đo của Agent Management | Ý nghĩa | Cần chú ý khi |
| --- | --- | --- |
| `edr_agent_policy_agents{state}` | Số Máy theo bốn trạng thái, tính lại mỗi 30 giây | `failed` lớn hơn 0 |
| `edr_agent_policy_slow_agents` | Số Máy chậm | Lớn hơn 0 kéo dài |
| `edr_agent_policy_apply_seconds` | Từ mốc muộn nhất trong ba mốc ở mục 21 tới lúc nhận `PolicyReport` nói đã áp; có mốc đúng 60 giây. Bản mà `Hello` nói đã áp thì không đo | Lớn hơn 60 giây |
| `edr_agent_policy_reports_skipped_total{reason}` | Phần của báo cáo bị bỏ: chuỗi băm sai độ dài, mục lạ, mục lặp, phần tử thứ 17 trở đi | Tăng liên tục |

Agent Gateway thêm `edr_agent_gateway_policy_report_throttled_total`: báo cáo bị bỏ vì quá trần. Prometheus thêm các tên trên vào danh sách giữ lại của job tương ứng.

**Thứ tự nâng cấp:**

1. Agent Management (migration `00025`). Mọi nhóm nằm dưới nhóm gốc, policy trống.
2. Alert Management, Event Search (migration thêm cột), Identity & Access. Kiểm `EDR_ALERT_MANAGEMENT_RETENTION` không quá 400 ngày **trước khi** nâng: đặt cao hơn thì Alert Management không lên và ngừng nhận cảnh báo. Ba dịch vụ này phải trước API Gateway: Alert Management cũ gặp `group_ids` thì bỏ qua và trả cảnh báo của **mọi** nhóm trong phạm vi, mà không ai biết là bộ lọc không chạy.
3. Agent Gateway. Phiên mở lại, Agent khai mục hỗ trợ.
4. API Gateway và Console.
5. Agent. Event normalize không đổi, vì nguồn "lịch" đã có từ Đợt 1.

**Đường lùi**, theo thứ tự ngược lại:

| Lùi | Hệ quả |
| --- | --- |
| API Gateway, Console | Không sửa được nhóm và policy. Lọc theo nhóm ở trang Máy và Lệnh vẫn gồm nhóm con, ở trang Cảnh báo thì không |
| Agent Gateway | Policy mới không tới Agent. Agent chạy lịch cuối cùng |
| Alert Management, Event Search, Identity & Access | Chỉ lùi **sau** API Gateway. Lùi Alert Management hoặc Event Search trước thì chọn nhóm mà vẫn thấy dữ liệu của mọi nhóm trong phạm vi, không có lỗi nào báo. Cột mới của việc xuất không cản Event Search bản cũ |
| Agent Management | Bản cũ chạy trên lược đồ mới: đăng ký, phiên, sự kiện và lệnh như thường. **Tạo nhóm thì lỗi 503**, vì bản cũ cần ràng buộc tên đã bỏ. Máy đăng ký thêm vẫn vào đúng nhóm. Bản cũ cũng hiện lại nhóm đã xoá; ai cấp token vào đó thì lần nâng sau tự khôi phục nhóm (mục 20.2) |
| Migration `00025` | Mất cây, policy và lịch sử. Nhóm thành phẳng, nhóm đã xoá hiện lại với tên có đuôi "(đã xoá …)" |

Agent giữ lịch cuối cùng khi server lùi bản. Muốn Máy ngừng quét theo lịch thì đặt "Không quét theo lịch" ở nhóm gốc, khoá lại, chờ mọi Máy Đã áp dụng rồi mới lùi.

## 29. Kiểm thử phần policy

Cùng hai seam như mục 12.

| Seam | Kịch bản | Dấu hiệu đúng |
| --- | --- | --- |
| Unit | Policy đích trên cây 5 tầng: không đặt, đặt ở từng tầng, "không quét", khoá ở từng tầng, khoá khi chưa đặt giá trị (Đ16) | Đúng giá trị, nguồn và nhóm khoá; "không quét" và chưa đặt gì ra cùng chuỗi băm |
| Unit | Cây ngẫu nhiên: lưu, khoá, dời, quay về nhiều lần | Dưới nhóm khoá không còn giá trị riêng; không vòng, không quá 5 tầng; tính lại từ đầu ra đúng các dòng đã lưu |
| Unit | Agent xét kỳ: lỡ ba kỳ, nhận lịch sau giờ hẹn (Đ14), nhận lại cùng lịch, hai ngày đổi giờ mùa hè, đổi múi giờ | Mỗi ngày nhiều nhất một lần |
| Unit | Đồng hồ Máy: lùi một ngày, nhảy tới năm 2030 rồi chỉnh lại, nhanh 20 ngày suốt 20 ngày; mỗi ca khi có phiên, khi mất mạng từ lúc khởi động, và khi nối lại | Có phiên thì không quét trùng kỳ; không khoảng nào dài hơn một kỳ sau khi có giờ server |
| Unit | Lần quét theo lịch bị ngắt một lần, hai lần (Đ19); tắt khi kỳ còn đang chờ lệnh quét xong; bộ quét treo | Quét lại một lần rồi bỏ; kỳ đang chờ vẫn được quét; không quét lại |
| HTTP | Từng dòng bảng lỗi mục 23.3 với Agent Management giả | Đúng mã HTTP và mã lỗi |
| 2 | Lưu lịch cho nhóm có Agent online | Agent nhận frame, báo lại, trạng thái Đã áp dụng |
| 2 | Agent tắt qua hai lần lưu | Nhận thẳng bản mới nhất, không nhận bản giữa |
| 2 | Dừng ở từng dòng của mục 27.1 | Trọn bản cũ hoặc trọn bản mới; cuối cùng Đã áp dụng |
| 2 | Bỏ thông báo `agent.downlink`; Redpanda dừng lúc lưu | Agent nhận trong 90 giây |
| 2 | Agent báo lỗi một mục; đĩa đầy rồi có chỗ | Lỗi kèm lý do; không bị gửi lại trong giờ đầu; gửi lại sau 1 giờ và ngay khi mở phiên mới |
| 2 | Bỏ báo cáo của bản 2 rồi quay về bản 1 trong vòng 60 giây; chuyển Máy đi rồi chuyển lại cũng vậy | Đang chờ, server gửi lại bản 1; không lúc nào ghi Đã áp dụng khi Agent còn chạy bản 2 |
| 2 | Báo cáo từ phiên cũ; báo cáo có `update_seq` cũ | Bị từ chối; Gateway bỏ, vẫn Đang chờ |
| 2 | `Hello` và báo cáo có chuỗi băm 5 byte, mục lạ, mục lặp, 40 phần tử, có `failed_digest` mà lý do là 0 hoặc 99, `detail` có byte NUL | Phiên vẫn mở, sự kiện vẫn gửi được; mục hợp lệ được ghi |
| 2 | 10.000 báo cáo dồn từ một Agent | Agent khác không bị chậm |
| 2 | Agent bản cũ; Agent mới nối vào Gateway bản cũ | Không có frame lạ, phiên không đóng, "Agent chưa hỗ trợ" |
| 2 | Online 4 phút và 6 phút chưa áp; Máy tắt; vừa chuyển nhóm; vừa mở phiên | Chỉ ca 6 phút là chậm |
| 2 | Hai người cùng lưu một nhóm; cùng dời hai nhóm vào dưới nhau | Người sau nhận `POLICY_VERSION_CONFLICT`; `GROUP_CYCLE`, cây vẫn hợp lệ |
| 2 | Khoá khi hai nhóm con đang có lịch riêng; thêm lịch ở nhóm thứ ba sau khi xem trước; gọi thẳng API không xác nhận | Hai nhóm mất giá trị trong cùng giao dịch, lịch sử còn; `POLICY_IMPACT_CHANGED` ở hai ca sau |
| 2 | Quay về bản có giá trị ở mục đang bị khoá phía trên; quay về khi có người vừa lưu | `POLICY_SECTION_LOCKED`; `POLICY_VERSION_CONFLICT` |
| 2 | Xoá nhóm đua với đăng ký, duyệt cài lại, tạo token và chuyển Máy, theo cả hai thứ tự | Không Máy hay token nào nằm trong nhóm đã xoá |
| 2 | Chuyển Máy giữa lúc có bản ghi đã giữ chỗ; gửi lại bản ghi đó | Bản ghi cũ giữ nhóm cũ, bản ghi sau mang nhóm mới; không phải nối lại |
| 2 | Chuyển Máy: ngoài phạm vi, đã kết thúc, đã ở đó, người khác vừa chuyển; gửi lại cùng yêu cầu | Đúng năm loại kết quả; lần hai là `unchanged`, không thêm kiểm toán |
| 2 | Chuyển Máy đang chờ duyệt cài lại, rồi duyệt hai lần; hoặc từ chối | Lần đầu `APPROVAL_GROUP_CHANGED`, lần sau duyệt được; từ chối được ngay |
| 2 | Nhóm đã xoá có tên được dùng lại: danh sách nhóm, danh sách Máy, CLI tạo token và tạo nhóm theo tên | Chỉ thấy nhóm đang dùng |
| 2 | Lùi Agent Management, cấp token vào nhóm đã xoá, đăng ký Máy, nâng lại; nhóm cha cũ cũng đã xoá, nhóm từng có lịch riêng; bước tự sửa gặp lỗi | Nhóm nằm dưới nhóm gốc, không có lịch riêng, Máy có trong danh sách và nhận policy; lỗi thì dịch vụ vẫn khởi động |
| 2 | Lưu policy khi có 1.000 Agent online; tắt dịch vụ giữa lúc đang phát | Trả lời ngay sau commit; Agent chưa được báo nhận ở lần đối chiếu |
| 2 | Administrator chỉ có nhóm mới của Máy vừa chuyển, có yêu cầu cài lại đang chờ | Thấy, duyệt và từ chối được yêu cầu; không thấy tên nhóm cũ |
| Unit | Alert Management với hạn lưu 400 ngày và 401 ngày | Khởi động; từ chối, nêu tên biến và trần |
| 2 | Chuyển Máy đang có lệnh chờ | Lệnh vẫn được gửi |
| 2 | Lệnh tới khi lịch đang chạy; lịch tới khi lệnh đang chạy; cả hai cùng chờ | Đã nhận kèm lý do chờ; lệnh chạy trước; mỗi lúc một lần quét |
| 2 | Người chỉ có "Kế toán" mở cây, policy, lọc theo "Kế toán" khi có nhóm con; người giới hạn nhóm sửa policy (Đ13) | Không thấy "Kế toán kho"; nguồn ngoài phạm vi không lộ tên; 403 |
| 2 | Lọc theo nhóm cha ở bốn trang, có nhóm con đã xoá; dừng Agent Management rồi lọc Cảnh báo | Cùng nghĩa ở cả bốn; 503, không có kết quả thiếu |
| 2 | Dời nhóm giữa hai trang kết quả Sự kiện; người được cấp A và A/B/C mà không có B; 2.000 nhóm | **Tải thêm** vẫn chạy; tổng số Máy của A khớp kết quả lọc; ClickHouse nhận được danh sách |
| 2 | Xuất sự kiện khi đang lọc theo nhóm | Tệp chỉ có nhóm đã chọn và nhóm con |
| 2 | Trùng tên; dùng lại tên của nhóm đã xoá (Đ15); chạm hai trần nhóm (Đ18) | 409; được; 409 |
| 2 | Kiểm toán hỏng lúc lưu, dời, chuyển Máy | 503, không gì đổi |
| 2 | Phiên bản cũ hơn 365 ngày, có và không phải bản hiện hành | Chỉ bản hiện hành còn |
| 2 | Vai trò Read-only và SOC Analyst gọi thẳng gRPC và REST (Đ12) | Đọc được, ghi thì bị từ chối và có kiểm toán |
| 1 | Khôi phục database về trước lần lưu, lần chuyển Máy và lần tạo nhóm gần nhất (Đ11, Đ17); nạp bản sao trước `00025` | Agent về policy của bản sao và báo Đã áp dụng |
| 1 | `lab-smoke`: đặt lịch, Máy báo đã áp, tới kỳ thì quét | "Lần quét gần nhất" ghi nguồn là lịch |
| 1 | `lab-console`: cây, kế thừa, khoá, quay về, chuyển Máy, hai người cùng sửa, Read-only, bàn phím; thanh điều hướng thêm một mục | Đạt; thanh vẫn một dòng từ màn 1280px |
| 1 | `lab-upgrade`: nâng từ Đợt 1 với nhiều nhóm phẳng, có nhóm trùng tên nhóm gốc; lùi lại | Không Máy nào đổi hành vi; sau khi lùi, Agent vẫn gửi sự kiện |
| 1 | `lab-load`, bài `policy`: 100 Agent, hai Gateway, đổi policy nhóm gốc ba lần; đổi hai lần sát nhau. Từ Đợt 3, mỗi lần đổi gồm lịch quét và danh sách loại trừ 500 mục | Mọi Agent báo đã áp trong 60 giây; dừng ở bản cuối; `Ack` p95 không chậm hơn lúc không đổi quá 20% hoặc 50 ms, lấy mức lớn hơn |

Ca bắt buộc của spec "Agent báo lỗi một trong ba mục, hai mục kia vẫn lên bản mới" chỉ thử được khi có từ hai mục trở lên, nên chuyển sang Đợt 3. Đợt 2 thử phần tương ứng bằng hàm thuần với mục giả.

Không thử riêng: database lùi khi dịch vụ vẫn chạy (trái quy trình của ADR 0011), Identity & Access dừng (cơ chế chung của mọi trang).

## 30. Tài liệu sửa sau khi duyệt phần policy

- [04.3](../03-kien-truc-backend.md): mục 9.3 bước 1, 4, 8, 9; mục 11.3 dòng Nhóm và Policy; mục 12.3; mục 18. Dòng Hiện trạng và sơ đồ sửa ở ticket 25.
- [06.1](01-giao-tiep-agent-server.md): khối `uplink.proto`, `agent_presence.proto`, `agent_downlink.proto`; `policy_versions` không dùng. Cùng `lab/mtls/uplink.proto`.
- [06.11](11-dang-ky-agent.md): kiểm nhóm đích lúc đăng ký và duyệt; yêu cầu chờ duyệt khi Máy chuyển nhóm; khối `agent_management.proto`, `agent_administration.proto`.
- [06.19](19-alert-management.md) và [LLD 9.9](09-09-tra-cuu-nang-cao.md): lọc theo danh sách nhóm; cột nhóm đã chọn của việc xuất; trần 400 ngày của hạn lưu cảnh báo.
- [06.23](23-danh-tinh-va-quan-tri.md): mục 1.2 chốt tên năm quyền, `groups.read` cho ba vai trò; mục 3 thêm các tuyến, cùng OpenAPI nháp.
- [Kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md): cột "Ghi ở" của Q3–Q5, Q14–Q19, Q25, Q27, Q31; việc 4.1 còn ghi Gateway gọi `Sync`.
- `GLOSSARY.md`: **Policy đích** thêm chuỗi băm; thêm **Kỳ quét**; **Lịch bị lỡ** thêm Đ14 và Đ19; **Khoá trường** thêm trường hợp khoá giá trị kế thừa (Đ16).
- `scripts/proto-sync.sh`: bản chép của `agent_policy.proto` ở tài liệu này.
- [Spec Phase 4](../../.scratch/phase-4-policy-lenh/spec.md): điểm (b) đã chốt; ô lọc nhóm ở trang Sự kiện là phần mới; Đ14, Đ19; chuyển Máy không có xem trước ở server.
- Ticket: 14 (hai trần nhóm, `groups.read`, bước tự sửa lúc khởi động), 15 (xem trước và xác nhận), 16 (chuỗi băm, gửi lại mục lỗi), 17 (Đ14, Đ19, xét kỳ bằng giờ server), 20 (Đ16), 22 (yêu cầu chờ duyệt, kết quả từng Máy, không có xem trước), 23 (thêm ô lọc và xuất tệp ở trang Sự kiện, thứ tự nâng cấp), 25 (`scripts/lab-upgrade.sh` so mọi dòng `agent_group` trước và sau khi nâng, phải bỏ nhóm gốc ra khỏi phép so). Ca "một trong ba mục lỗi" chuyển sang Đợt 3.

## 31. Thứ tự làm phần policy

| Bước | Kết quả | Ticket |
| --- | --- | --- |
| 1 | Migration, cây nhóm, tạo và đổi tên, trang Nhóm, ô chọn nhóm dạng cây | 14 |
| 2 | Hàm tính policy đích, lưu, xem trước, kế thừa, "không quét" | 15 |
| 3 | `FetchPolicy`, `ReportPolicy`, frame, trạng thái áp dụng ở trang Máy | 16 |
| 4 | Agent quét theo lịch, lý do lệnh đang chờ | 17 |
| 5 | Lọc theo trạng thái, đánh dấu chậm, số Máy ở trang Nhóm | 18 |
| 6 | Lịch sử và quay về | 19 |
| 7 | Khoá, danh sách mất giá trị | 20 |
| 8 | Dời và xoá nhóm | 21 |
| 9 | Chuyển Máy, sửa duyệt cài lại | 22 |
| 10 | Lọc theo nhóm cha ở bốn trang | 23 |
| 11 | Thử tải 100 Agent | 24 |
| 12 | Nghiệm thu đợt | 25 |

## 32. Việc còn mở của phần policy

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 4 | **Chín điểm cần duyệt** ở mục 17.2, cùng bốn điều nêu dưới bảng. **Đã chốt** (người dùng, 25/12/2026): duyệt cả. | Mục 17.2 | Người dùng | Trước ticket 14 |
| 5 | **Cỡ của `PolicyUpdate` khi có loại trừ quét và chặn ứng dụng.** 500 mục, mỗi mục một đường dẫn dài, có thể tới vài trăm KiB trong một frame. Đợt 2 chỉ có lịch, dưới 20 byte. **Đã chốt** (người dùng, 26/12/2026, [LLD 9.4 mục 4.2](09-04-ket-qua-bao-ve-tai-may.md#42-cộng-dồn)): xấu nhất dưới 600 KiB, đi trọn trong một frame. | Mục 20.1, 23.1 | Người viết | LLD Đợt 3 (ticket 26) |
| 6 | **Agent thật tính giờ server và nhận biết Máy thức dậy bằng cách nào.** Agent giả lập làm được cả hai. Cùng câu hỏi với việc mở 2. | Mục 24 | Đội Agent | Khi có Agent thật |
| 7 | **Mốc nhớ nhóm đã xoá so với hạn lưu cảnh báo.** Đ18 nhớ nhóm xoá 400 ngày, còn cảnh báo giữ 365 ngày từ bản tin gần nhất. Quét lại một luật trên phát hiện cũ của Agent (kho giữ 90 ngày) có thể sinh cảnh báo mới mang nhóm đã xoá tới 90 ngày trước, và cảnh báo đó sống tới ngày thứ 455. Từ ngày 400 trở đi, lọc theo nhóm cha thiếu nó mà không báo; lọc theo nhóm gốc vẫn thấy. **Đã chốt** (người dùng, 26/12/2026): nhớ nhóm 460 ngày, giữ nguyên trần hạn lưu cảnh báo 400 ngày. Đ18 và mục 23.4, 28 đã sửa theo. | Đ18, mục 23.4, 28 | Người dùng | PR Đợt 2 |

## 33. Kiểm tra bản nháp phần policy

**Đã chạy (25/12/2026)**, SQL và Protobuf trích thẳng từ tài liệu này, trên container dùng một lần:

- **Migration**, PostgreSQL 16.16 đã có `00001`–`00024`, bằng role migration: lên, xuống, lên, xuống, lên với ba nhóm phẳng, một nhóm trùng tên nhóm gốc. Lần nào cũng có đúng một nhóm gốc, các nhóm cũ là con trực tiếp.
- **Các câu ở mục 20–23**, bằng role `agent_management_runtime`. Phần tính policy đích và ghi là bản mẫu viết riêng cho bài thử:
  - Ví dụ ở mục 18 ra đúng 2 nhóm, 42 Máy, 3 chưa hỗ trợ. Khoá mà chưa xác nhận, hoặc danh sách mất giá trị đổi sau khi xem trước, đều bị từ chối. "Không quét" và chưa đặt gì ra cùng chuỗi băm.
  - Tám ca trạng thái áp dụng ở mục 21, gồm online 4 phút và 6 phút.
  - Agent áp bản 2, báo cáo bị mất, rồi policy quay về bản 1: hiện Đang chờ và bản 1 được gửi lại. Mục lỗi không bị gửi lại trong giờ đầu, được gửi lại sau 61 phút. Nhóm con được khôi phục khi nhóm cha cũng đã xoá: nằm dưới nhóm gốc, không mang theo lịch cũ. Nhóm thiếu dòng policy đích thì Máy vẫn có trong danh sách.
  - 60 lượt hai người cùng dời hai nhóm vào dưới nhau: lần nào cũng đúng một người thành công.
  - Tám luồng cùng tạo, xoá, dời, lưu, khoá trong 6 giây, khoảng 1.000 thao tác thành công: không deadlock. Một câu SQL viết độc lập tính lại toàn bộ cây suốt lúc đó luôn ra đúng các dòng policy đích đã lưu, không vòng, không quá 5 tầng.
  - Xoá nhóm đua với đăng ký, dựng từng bước theo cả hai thứ tự: không Máy nào lạc. Bỏ câu kiểm nhóm ở mục 20.2 thì có Máy nằm trong nhóm đã xoá, khoá ngoại không chặn.
  - Chuyển 60 Máy ngược thứ tự nhau, cùng lúc với khoá của tạo lệnh và giữ chỗ: không deadlock.
  - Role runtime không sửa được lịch sử policy, không xoá được dòng nhóm. Sáu lịch sai dạng đều bị ràng buộc từ chối.
- **Cỡ lớn nhất**: 1.000 nhóm trên 5 tầng, 10.000 Máy. Khoá ở nhóm gốc làm 999 nhóm mất giá trị: xem trước 13 ms, lưu 0,7 giây (chưa tính 999 dòng kiểm toán). Đếm trạng thái mọi Máy theo nhóm: 25 ms.
- **Protobuf** ghép vào bản chép của `proto/`, buf 1.74.0: `lint`, `build` và `breaking` đạt.
- **Quy tắc lịch** ở mục 24, mô phỏng theo phút (chưa gồm Đ19): ví dụ KT-09 ra đúng hai lần quét lúc 08:10 và 12:30 thứ Năm. Đồng hồ nhanh 20 ngày suốt 20 ngày, nhảy tới năm 2030, và 40 kịch bản nhảy ngẫu nhiên tới 9 ngày trên Máy tắt mỗi đêm: không trùng kỳ, không hai lần quét cách nhau dưới 12 giờ, không khoảng trống nào quá một ngày. Hai cách trước đó đều sai nên đã bỏ: nhớ một ngày theo đồng hồ Máy thì quét trùng kỳ, nhớ danh sách ngày thì ngừng quét 21 ngày sau khi đồng hồ được chỉnh đúng.
- **ClickHouse** 26.3, bảng rút gọn 10 triệu dòng: lọc theo 1, 50 và 1.000 nhóm mất khoảng 30, 32 và 40 ms. Một tham số nhận được 3.300 ID nhóm và từ chối 3.500, nên có trần 2.000 ở Đ18.
- **Migration của Event Search** ở mục 23.4: lên, xuống, lên trên PostgreSQL 16.16; role runtime ghi được cột mới.
- **Lùi bản**: câu tạo nhóm của Agent Management bản cũ lỗi trên lược đồ mới, đúng như bảng ở mục 28.

**Đã chạy với mã thật (26/12/2026)**, ở seam 2, trên PostgreSQL 16.16: các dòng của mục 29 về lưu, khoá, quay về, dời, xoá, hai trần, kiểm toán hỏng, 365 ngày, vai trò và phạm vi, bước tự sửa. Tám luồng ở hai tiến trình, 480 thao tác ngẫu nhiên, câu SQL viết độc lập ra đúng các dòng đã lưu. Khoá nhóm gốc làm 998 nhóm mất giá trị, kèm 998 dòng kiểm toán: xem trước 0,2 giây, lưu 3 giây trên máy đang tải nặng, còn trong hạn 5 giây của API Gateway. Cây 1.000 nhóm đang dùng và 1.000 nhóm vừa xoá, tên dài nhất: phản hồi 1,3 MiB.

**Đã chạy với mã thật (26/12/2026, ticket 24, 25)**, trên lab Compose với Agent giả lập:

- **100 Agent, hai Gateway**: đổi lịch nhóm gốc ba lần, rồi hai lần sát nhau. Lần nào Agent cuối cũng báo đã áp sau 1,1 giây (ngưỡng 60 giây), mọi Agent dừng ở bản cuối. `Ack` p95 là 107 ms trước lần đổi đầu tiên, 84 ms quanh các lần đổi.
- **Quét theo lịch**: Máy nhận lịch của nhóm, tới giờ thì tự quét, "Lần quét gần nhất" ghi nguồn là lịch.
- **Khôi phục database** về trước lần đổi lịch, lần tạo nhóm và lần chuyển Máy: Agent nhận lại đúng lịch của bản sao. Nạp được bản sao chụp ở Đợt 1, trước migration `00025`.
- **Nâng từ Đợt 1 rồi lùi lại**: Agent bản cũ gửi sự kiện sau từng bước, Agent đã nâng giữ lịch suốt đường lùi, nhóm đã xoá mà có Máy đăng ký thêm thì tự khôi phục.
- **Khoá nhóm gốc** làm 998 nhóm mất giá trị, sau khi ghi theo lô: lưu khoảng 0,4 giây.

**Chưa chạy:** EDR Agent thật trên Windows (việc mở 6).

**Review độc lập (25/12/2026).** Vòng một, một agent đối chiếu bản nháp với mã và chạy thử: một lỗi nghiêm trọng, bảy lỗi vừa, bảy lỗi nhỏ. Đã sửa hết, mỗi lỗi về hành vi có ca ở mục 29:

- Nghiêm trọng: mất một báo cáo rồi quay về bản cũ thì trang ghi Đã áp dụng trong khi Agent chạy lịch khác (mục 21).
- Vừa: giá trị lạ trong `Hello` làm hỏng cả lần mở phiên; đồng hồ chạy nhanh làm Máy ngừng quét; yêu cầu cài lại không từ chối được sau khi chuyển nhóm; chỉ dẫn lọc kiểm toán sau khôi phục ra danh sách trống; cursor của trang Sự kiện hỏng khi cây đổi, và thiếu migration cho việc xuất; các đường đọc nhóm đang có còn thấy nhóm đã xoá; lùi rồi nâng lại thì Máy biến mất khỏi danh sách.

Vòng hai, cùng agent đó soát bản đã sửa, chạy lại SQL và mô phỏng 800 lượt lịch quét: lỗi nghiêm trọng đã hết. Còn hai lỗi vừa do chính bản sửa sinh ra và bảy lỗi nhỏ, đã sửa hết. Hai lỗi vừa là bước tự khôi phục nhóm có thể tạo cây sai, và phát thông báo trong RPC làm lần lưu thành công báo lỗi khi có trên 500 Agent.

Vòng ba, chỉ trên phần vừa sửa: không còn lỗi mất dữ liệu, lộ dữ liệu, sai quyền hay kẹt ở mức vừa trở lên. Hai điểm nhỏ đã sửa: tên nhóm cũ lộ ra ở yêu cầu cài lại, và trần hạn lưu cảnh báo thiếu ở thứ tự nâng cấp.
