# 06.17 · IoC: nhập, đối chiếu và cảnh báo

**Trạng thái** Đã duyệt (người dùng, 24/12/2026), đã có mã ở Đợt 6. HLD cha là [04.3 mục 9.10–9.11](../03-kien-truc-backend.md). Đối chiếu dùng lại đường quét của [06.16](16-detection-engine-va-luat.md); lý do không gắn nhãn lúc ghi ở [ADR 0013](../adr/0013-luat-phat-hien-quet-kho-khong-dung-view.md). Mục 16–32 (Đợt 3 của Phase 5): đã duyệt (tự duyệt, 28/12/2026) sau chín vòng review độc lập; Đ53 và mục 23 (thu hồi ở danh sách của nguồn) đã duyệt (người dùng, 29/12/2026), đã có mã ở ticket 24.

**Thay đổi 24/12/2026** Bản đầu, viết theo Q13, Q18 (người dùng, 23/12/2026) và Q33–Q37 (người dùng, 24/12/2026) cho Đợt 6 của Phase 3. Sửa theo: tài liệu này. Chưa sửa theo: các tài liệu ở mục 12, chờ duyệt.

**Thay đổi 24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt LLD này, gồm cả tám điểm Đ1–Đ8. Dòng này giải quyết phần "chờ duyệt" của dòng trên. Sửa theo: Trạng thái, mục 1.2, việc mở 1. Chưa sửa theo: các tài liệu ở mục 12, sửa ở ticket đầu của Đợt 6.

**Thay đổi 24/12/2026** Review độc lập trước khi viết mã (ticket 38), đối chiếu với mã của Detection engine. Một điểm đổi quyết định đã duyệt, chờ người dùng xem ở PR Đợt 6: (1) Đ8: kết quả đầu tiên của mỗi cảnh báo (IoC, bản cài, cửa sổ) không bao giờ bị bỏ, để trần ngày của cả luật không làm IoC khác im. Còn lại sửa lỗi của bản thảo: (2) tên ràng buộc CHECK cũ của `rule_version` và `lock_timeout` cho migration. (3) `eligible` phải chọn thêm `ioc_keys`. (4) Đổi chế độ và vòng quét rẽ theo ngôn ngữ `ioc`; luật IoC chỉ có Bật và Tạm dừng, không chiếm chỗ trong trần số luật. (5) Khoá loại trùng trong Go gồm cả `scope`, và các câu đọc sổ khớp nhận `alert:%`. (6) `ioc_retro` chỉ dùng cho khoảng lý do `ioc`; lọc phần vừa gỡ chặn; không ghi khoảng `expired`. (7) Sự kiện vào kho sau hạn của IoC không khớp. (8) IPv4 viết trong IPv6, IP có zone và khối `::/96`. (9) Đọc gọn không bao giờ báo quá nặng. (10) Trần số câu của `edr_detection` từ 12 lên 14. (11) Nhập lúc luật tạm dừng thì trang nói rõ đoạn chưa đối chiếu; không tự quét đoạn tạm dừng vì trái Q14. Sửa theo: mục 3.1–3.3, 5.1–5.4, 9, 10, 14 và các tài liệu ở mục 12 (Q33–Q37 đã có sẵn trong kế hoạch). Chưa sửa theo: khối Protobuf của 06.16 mục 10, thêm cùng mã.

**Thay đổi 24/12/2026** Ticket 39, thu hồi, loại trừ và xoá danh sách. **Đề xuất của người viết, chưa chốt**: (1) Bỏ loại trừ cũng bắt buộc ghi lý do, vì ticket đòi mọi thao tác có lý do trong kiểm toán; bản ghi giữ cả lý do của loại trừ vừa bỏ. (2) Thu hồi một giá trị không còn danh sách nào giữ ở dạng chưa thu hồi thì trả `IOC_NOT_FOUND`, không ghi một lý do chẳng gắn vào đâu. (3) `GET /ioc/exclusions` chia trang như `GET /ioc/entries`: 10.000 dòng kèm lý do không vừa một thông điệp gRPC. (4) `AddIocExclusion` trả `AddIocExclusionResponse` theo quy tắc đặt tên của buf. Sửa theo: mục 3.4, 7, 15 và khối Protobuf của 06.16 mục 10 (giải quyết phần "Chưa sửa theo" của dòng trên). Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 41, IoC quá ồn. **Đề xuất của người viết, chưa chốt**: (1) Đọc gọn của câu đối chiếu chọn sự kiện trước khi đọc `raw`, bằng cách gộp theo cặp (bộ khoá khớp, bản cài), thay cho `LIMIT 5 BY` ở bước cuối của bản thảo: giữ dù chỉ vài cột của từng sự kiện thì 500.000 sự kiện đã vượt trần bộ nhớ của `edr_detection`. (2) Lượt dọn mỗi giờ xoá cả dòng `rule_day` riêng của IoC cũ hơn hôm qua: chúng chỉ dùng trong ngày phát hiện và mỗi ngày có thể thêm tới 50.000 dòng. Sửa theo: mục 5.4, 9, 15. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 43, đi lại giữa cảnh báo và IoC. **Đề xuất của người viết, chưa chốt**: (1) "Lần khớp gần nhất" là giờ phát sinh của sự kiện, không phải giờ tìm ra. (2) `GET /ioc/entries` thêm bộ lọc `value` khớp đúng, vì `q` còn khớp phần đầu: đi từ cảnh báo IP `203.0.113.9` sẽ ra cả `203.0.113.90`. Sửa theo: mục 7, 8, 15; 06.16 mục 10; 06.19 mục 4, 6.4, 9.1. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Nghiệm thu Đợt 6 (ticket 44). Sửa theo: Trạng thái, mục 15. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** **Đã chốt** (người dùng, 25/12/2026), giữ nguyên như mã đang chạy: (1) Bổ sung cho Đ8: kết quả đầu tiên của mỗi cảnh báo không bao giờ bị bỏ. Giải quyết phần "chờ người dùng xem ở PR Đợt 6" của dòng ticket 38. (2) Cả bốn đề xuất của dòng ticket 39: lý do khi bỏ loại trừ, `IOC_NOT_FOUND` khi thu hồi giá trị không còn danh sách nào giữ, chia trang danh sách loại trừ, tên `AddIocExclusionResponse`. (3) Cả hai đề xuất của dòng ticket 41: đọc gọn chọn sự kiện theo cặp, dọn số đếm ngày của từng IoC. (4) Cả hai đề xuất của dòng ticket 43: "lần khớp gần nhất" là giờ phát sinh, bộ lọc `value`. Dòng này giải quyết phần "chưa chốt" của ba dòng đó. Sửa theo: mục 1.2, 5.4, 7, việc mở 3; [06.19](19-alert-management.md) (cách gộp tên danh sách). Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.4 Đ11](09-04-ket-qua-bao-ve-tai-may.md#12-các-điểm-duyệt-cùng-lld) đã duyệt (người dùng, 26/12/2026). (1) Ba loại sự kiện nay có mã băm nên cũng được đối chiếu: tệp bị cách ly, tệp được khôi phục và chương trình bị chặn. Mã đối chiếu, cột `ioc_keys` và cách gộp không đổi. Sửa theo: mục 4, 6, 11. Chưa sửa theo: không có.

**Thay đổi 27/12/2026** Theo vòng hỏi [Phase 5](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5) (người dùng, 27/12/2026; Q10–Q12, Q22–Q27); chưa có mã. (1) Thêm nguồn IoC kéo tự động, mỗi nguồn giữ một danh sách riêng, và nhập tệp STIX 2.1. (2) IoC đã thu hồi ở danh sách của nguồn chỉ sống lại khi nguồn phát hành phiên bản mới hơn; danh sách nhập từ tệp giữ quy tắc Đ5. (3) Trần cho nguồn. Sửa theo: mục 1, 3.4, việc mở 2. Chưa sửa theo: mục 3.1–3.3, 7, 8, 9 (tệp STIX, lược đồ, RPC, trang), viết ở LLD Đợt 3 của Phase 5.

**Thay đổi 28/12/2026** Ticket 19 của Phase 5: thêm mục 16–32 theo Q10–Q12, Q23–Q26 (người dùng, 27/12/2026). **Bản nháp**, chưa review, chưa duyệt; mục 1–15 không đổi. (1) Đề xuất của người viết, chưa chốt: Đ39, Đ40, Đ49–Đ54 ở mục 16.2; Đ53 đổi một phần Đ5. Sửa theo: mục 16–32, [06.22 mục 33–48](22-integration-service.md#33-nguồn-ioc-đợt-3-mục-tiêu-và-ranh-giới), [README](README.md). Chưa sửa theo: mục 3.4, 7, 8 (còn mô tả chỉ danh sách nhập từ tệp), [06.16](16-detection-engine-va-luat.md), [ADR 0001](../adr/0001-mot-go-module-ranh-gioi-container-do-linter-ep.md), [GLOSSARY](../../GLOSSARY.md), ticket 20–27; sửa sau khi duyệt.

**Thay đổi 28/12/2026** Sửa phần Đợt 3 theo review độc lập, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) tỉ lệ "mất quá nửa" chỉ tính trên IoC đã có trước khi bị giữ (cột `added_while_held`); (2) trần 50.000 không tính giá trị đã có ở danh sách khác; (3) hạn rút xuống dưới 7 ngày là "mất"; (4) đối tượng hỏng chỉ bị đếm, nhiều phiên bản cùng `id` lấy bản mới nhất; (5) hạn gọi 20 giây cho nhập tệp; (6) lệnh `ioc-source` gỡ danh sách mồ côi (mục 21.7). Sửa theo: mục 16.2, 18–21, 25.1, 27, 29, 30. Chưa sửa theo: như dòng trên.

**Thay đổi 28/12/2026** Theo review độc lập vòng 2, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) nền của chốt "mất quá nửa" chụp một lần lúc bắt đầu giữ; cột `held_base` thay `added_while_held` của dòng trên; lượt dọn bỏ qua dòng này; (2) lần giao bị giữ vẫn ghi phiên bản mới cho dòng để nguyên, nên thu hồi không sống lại. Sửa theo: mục 16.2, 20, 21.2, 21.3, 21.5, 24, 25.1, 29. Chưa sửa theo: như dòng trên.

**Thay đổi 28/12/2026** Theo review độc lập vòng 3, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) bỏ nền chụp và cột `held_base` của dòng trên; cờ `ioc_list.held`: đã giữ thì chỉ tự thả khi bản giao không gỡ giá trị nào đang đối chiếu; (2) lượt giao lại mang `restore_only`, chỉ thêm và gia hạn. Sửa theo: mục 16.2, 20, 21, 24, 25.1, 29. Chưa sửa theo: như các dòng trên.

**Thay đổi 28/12/2026** Theo review độc lập vòng 4, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) lượt `restore_only` đặt được cờ giữ (không thả) và không hồi sinh dòng hết hạn mang phiên bản mới hơn; (2) "dòng khác" gồm cả dấu thu hồi; (3) nêu đủ ba loại lượt giao. Sửa theo: mục 21.1, 21.2, 21.3, 21.4, 21.5, 25.1, 29. Chưa sửa theo: các mục đã nêu ở dòng Ticket 19.

**Thay đổi 28/12/2026** Theo review độc lập vòng 5, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) chỉ quên lần thu hồi khi giá trị còn hạn trong bản giao; (2) `mirror_at`: Detection engine từ chối lượt giao lại và xác nhận mang bản chép cũ hơn. Sửa theo: mục 20, 21.1, 21.2, 21.5, 23, 25.1, 29. Chưa sửa theo: các mục đã nêu ở dòng Ticket 19.

**Thay đổi 28/12/2026** Theo review độc lập vòng 6, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) số đếm `mirror_seq`, `base_seq` thay cho `mirror_at` của dòng trên; (2) `live_version` cho việc quên lần thu hồi. Sửa theo: mục 20, 21.1, 21.2, 21.5, 23, 25.1, 29. Chưa sửa theo: các mục đã nêu ở dòng Ticket 19.

**Thay đổi 28/12/2026** **Đã chốt** (tự duyệt, 28/12/2026): duyệt riêng phần tệp STIX để viết ticket 20, gồm Đ39, Đ49, Đ50, Đ51 và mục 18, 19, phần tệp của mục 25.1. Các vòng review 2 đến 6 không nêu lỗi nào ở phần này; phần này không đụng Đ40, Đ53 hay câu nào đang hỏi người dùng. Phần danh sách của nguồn (mục 20 đến 23) còn là bản nháp.

**Thay đổi 28/12/2026** Theo review độc lập vòng 7, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) bỏ `mirror_seq`, `base_seq`, `full_pull`, `outdated` của hai dòng trên: khôi phục Integration Service thì xoá bản chép; (2) lượt giao lại rỗng không làm gì. Sửa theo: mục 20, 21.1, 21.2, 21.5, 25.1, 29. Chưa sửa theo: các mục đã nêu ở dòng Ticket 19.

**Thay đổi 28/12/2026** Sau chín vòng review độc lập, **Đã chốt** (tự duyệt, 28/12/2026) Đ40, Đ52, Đ54 và mục 16–32, trừ Đ53 và mục 23 đang chờ người dùng. Sửa theo: Trạng thái, mục 16.2, 21.2, 31. Chưa sửa theo: các tài liệu ở mục 30, sửa cùng ticket viết mã của phần đó; mục 3.4, 7, 8.

**Thay đổi 28/12/2026** Ticket 20 của Phase 5 (tự duyệt, 28/12/2026): mã của phần tệp STIX. Viết rõ thêm những điểm thiết kế chưa nói: (1) `format=stix` đòi `Content-Type: application/json`, CSV vẫn đòi `text/csv`. (2) Đường dẫn có chỉ số mảng và vế phải không phải chuỗi vẫn đọc được, rồi đếm theo giá trị (`VALUE_TYPE_UNSUPPORTED` hay `VALUE_INVALID`), không làm cả mẫu thành `PATTERN_SYNTAX`. (3) Tệp bị từ chối cả tệp, kể cả `STIX_NO_VALUES`, không kèm số bỏ qua hay ví dụ. (4) Kiểm toán `ioc.import` ghi `format` và `skipped` theo mã. Sửa theo: mục 7, 8, 18.3, 19, 25.2; [06.16 mục 10](16-detection-engine-va-luat.md#10-hợp-đồng-grpc-quyền-và-kiểm-toán), [06.23](23-danh-tinh-va-quan-tri.md) (danh sách tuyến IoC), [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml), [ADR 0001](../adr/0001-mot-go-module-ranh-gioi-container-do-linter-ep.md), [04.3 mục 9.11](../03-kien-truc-backend.md#911-nhập-ioc). Chưa sửa theo: không; phần danh sách của nguồn chưa có mã.

**Thay đổi 28/12/2026** Theo review mã của ticket 20 (tự duyệt, 28/12/2026): (1) hai chỉ dấu chung `id` và `modified` mà khác mẫu đều được xét; (2) chú thích trong mẫu được bỏ qua; (3) `STIX_NO_VALUES` kèm các chỗ bị bỏ; (4) API Gateway giữ thân một tệp STIX một lúc; (5) thêm việc mở 5 về mẫu IP của MISP. Sửa theo: mục 18.2, 18.3, 19, 29, 31. Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Theo ticket 22 của Phase 5 (tự duyệt, 28/12/2026): mã của mục 20–22 (migration `00007`, `ApplySourceIocList`, `DeleteSourceIocList`, lệnh `ioc-source`, `source_id`) và của mục 26 trừ hộp thoại thu hồi ở dòng của nguồn (ticket 24). Làm sớm một phần mục 23: thu hồi ở trang IoC ghi trí nhớ thu hồi của danh sách nguồn; Đ53 chưa làm, thu hồi vẫn ở mọi danh sách. Chốt thêm: (1) `ioc-source delete` từ chối ID không có danh sách, để gõ nhầm không để lại dấu đã xoá. Sửa theo: mục 21.7 (hành vi của lệnh). (2) Lời của nút Thu hồi nói danh sách nguồn chỉ có hiệu lực lại khi nguồn phát hành bản mới hơn. Sửa theo: không, mục 26 chưa tả lời này. Sửa theo cho phần đã có mã ở mục 30: mục 3.4, 7, 8, [06.16 mục 6.1, 7, 10](16-detection-engine-va-luat.md). Chưa sửa theo: `GLOSSARY.md` "Thu hồi IoC" theo Đ53 (ticket 24).

**Thay đổi 29/12/2026** Theo review độc lập ticket 22 (tự duyệt, 29/12/2026): lần giao bắt đầu hay thôi giữ phần gỡ mà không đổi dòng nào trước đó không để lại kiểm toán, dù mục 25.3 kể số giữ lại trong `ioc.source_apply`. Sửa theo: mục 21.1. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo ticket 25 của Phase 5 (tự duyệt, 29/12/2026). (1) **Sửa lỗi:** trần của một lần giao, của bản chép và của lượt đọc cắt giá trị trước khi tới Detection engine, và phần bị cắt bị tính là mất: nguồn chỉ thêm chỉ dấu cũng bị giữ. Header của lần giao thêm `truncated`; phần bị cắt không còn tính là mất khi phần được giao đủ lấp trần của nguồn. Sửa theo: mục 21.2, 21.3, 25.1, 29; 06.16 mục 10; 06.22 mục 37.4, 39.4. (2) Đo độ trễ đối chiếu trong lúc giao 20.000 giá trị; máy quá tải thì có lượt vượt 10 giây, ghi thành việc mở 6, ngưỡng không đổi. Sửa theo: mục 31. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo review độc lập ticket 25 (tự duyệt, 29/12/2026): (1) của dòng trên bỏ. Luật `truncated` để nguồn lớn gỡ hay thay IoC đang ở danh sách mà không bị giữ (đã tái hiện), khi nhiều đối tượng cùng `modified` hay nguồn đóng dấu giờ mới mỗi lần xuất. Thay bằng việc Integration Service luôn giao giá trị danh sách đang giữ; Detection engine trở lại như trước ticket 25. Sửa theo: mục 21.2, 21.3, 25.1, 29; 06.16 mục 10; [06.22 mục 36, 37.4, 39.4](22-integration-service.md#394-áp-vào-bản-chép-và-giao). Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo lượt review độc lập thứ tư của ticket 25 (tự duyệt, 29/12/2026): việc Integration Service nhớ và giao lại giá trị danh sách đang giữ, ghi ở dòng trên, bỏ. Lượt kéo vượt trần giờ hỏng cả lượt nên lần giao không bao giờ thiếu vì trần; Detection engine không đổi. Sửa theo: mục 21.3; [06.22 mục 37.4, 39.4](22-integration-service.md#374-trần-với-server-xấu-đ44-đ48). Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo review độc lập bản bỏ cắt bớt của Integration Service (tự duyệt, 29/12/2026): đối tượng gộp từ nhiều bản cùng `id` quá 1.000 giá trị từng bị cắt không báo, nay hỏng cả lượt. Sửa theo: mục 18.2. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** **Đã chốt** Đ53 (người dùng, 29/12/2026): thu hồi ở dòng của danh sách nguồn chỉ có tác dụng ở danh sách đó. Mã ở ticket 24 của Phase 5. Dòng này giải quyết phần Đ53 còn chờ ở các dòng 28/12/2026. Chốt thêm khi viết mã (tự duyệt, 29/12/2026): (1) Detection engine tự xem `list_id` có phải của nguồn không; danh sách không còn thì trả `IOC_LIST_NOT_FOUND`, không mở rộng ra mọi danh sách. (2) `IocEntry` thêm `source_id`, để hộp thoại nói đúng phạm vi kể cả khi Detection engine còn bản cũ. (3) Kiểm toán `ioc.revoke` ở một danh sách nguồn ghi thêm ID và tên danh sách. (4) Bấm từ một cảnh báo thì không có dòng nào được chọn, nên thu hồi ở mọi danh sách như Đ5. (5) Nói rõ ở mục 23: thu hồi trùng lúc với lần giao mang phiên bản **mới hơn** thì kết quả theo thứ tự hai giao dịch, đúng Q10; câu cũ nói mọi thứ tự đều ra đã thu hồi, chỉ đúng khi phiên bản không mới hơn. (6) Hộp thoại của mục 26 nói thêm khi không danh sách nào khác có giá trị hay chưa đọc được; dòng của nguồn đã thu hồi thì chỉ mời Loại trừ. Sửa theo: Trạng thái, mục 1.2 (Đ5), 3.4, 7, 8, 16, 16.2, 23, 25, 26, 31; [06.16 mục 10](16-detection-engine-va-luat.md#10-hợp-đồng-grpc-quyền-và-kiểm-toán), [GLOSSARY](../../GLOSSARY.md), Q10 của [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5), [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). Chưa sửa theo: không có.

**Thay đổi 29/12/2026** **Đã chốt** (người dùng, 29/12/2026), việc mở 5: đổi Q26 để nhận khuôn IP của MISP. (1) Cặp `type` và `value` của cùng một đầu kết nối `network-traffic` tính là một IP; mọi `AND` khác vẫn bỏ cả mẫu. Sửa theo: mục 18.2, 18.3, 31; Q26 của [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5), [spec Phase 5](../../.scratch/phase-5-siem-email-tip/spec.md), [hướng dẫn Phase 5](../phase/05-siem-email-va-nguon-ioc.md). Chưa sửa theo: không có. (2) Đọc lại `misp_to_stix2.py`: `ip-src` xuất thành `src_ref`, không phải `dst_ref` như việc mở 5 đã ghi; nhận cả hai (tự duyệt, 29/12/2026). Sửa theo: mục 18.3, 31. Chưa sửa theo: không có.

**Thay đổi 30/12/2026** Theo [06.16 mục 27](16-detection-engine-va-luat.md#27-gói-luật-cấu-hình-số-đo-triển-khai) (tự duyệt, 30/12/2026; ticket 22 của Phase 6): trần nhận thông điệp gRPC của Detection engine là 21 MiB. Giới hạn của tệp IoC không đổi. Sửa theo: mục 19. Chưa sửa theo: không.

## 1. Mục tiêu và ranh giới

**IoC** (Indicator of Compromise, dấu hiệu xâm nhập) là một giá trị đã biết là xấu: mã băm của một tệp mã độc, hay IP của máy điều khiển. SOC nhận chúng từ hãng bảo mật hoặc đơn vị bạn, dạng tệp vài trăm tới vài nghìn dòng. LLD này trả lời hai câu hỏi: từ giờ có Máy nào đụng tới chúng không, và **7 ngày qua đã có Máy nào đụng tới chưa**. Câu thứ hai quan trọng vì IoC thường được công bố sau khi cuộc tấn công đã xảy ra.

Phase 5 thêm việc kéo từ nguồn TAXII và nhập tệp STIX, nạp vào cùng đường nhập này. Ngoài phạm vi: tên miền, URL, dải IP (Q33), nhập tay từng IoC, đẩy IoC xuống Agent để chặn.

### 1.1 Đã chốt

| Q | Quyết định |
| --- | --- |
| 13, 18 | Đối chiếu bằng lượt quét. IoC mới đối chiếu lùi tối đa 7 ngày và tạo cảnh báo thật |
| 33 | Nhận SHA-256, SHA-1, MD5 và IP đơn |
| 34 | Chỉ nhập CSV. Tệp có dòng sai thì từ chối cả tệp và chỉ ra từng dòng |
| 35 | Mỗi tệp vào một danh sách có tên; nhập lại cùng tên thì thay trọn danh sách. Thu hồi được từng IoC. Có danh sách loại trừ. Tối đa 10.000 dòng một tệp, 50.000 IoC đang hiệu lực |
| 36 | Một cảnh báo cho mỗi IoC, mỗi Máy, mỗi ngày (từ 03:00). Mã băm mức Cao, IP mức Trung bình, tệp ghi đè được. Không ghi hạn thì hết hạn sau 90 ngày |
| 37 | Administrator và SOC Analyst nhập và thu hồi. Read-only chỉ xem |

### 1.2 Các điểm duyệt cùng LLD

**Đã chốt** (người dùng, 24/12/2026) cả tám điểm, vốn là đề xuất của người viết.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ1 | Danh sách nằm ở PostgreSQL của Detection engine và đi kèm câu truy vấn (04.3 việc mở 17) | Đặt ở ClickHouse thì Detection engine cần quyền ghi vào kho; hiện nó chỉ đọc |
| Đ2 | Thêm một cột vào kho cho việc đối chiếu, kho lớn thêm 4,8% (mục 4) | Đối chiếu lùi 7 ngày phải đọc JSON, chậm hơn nhiều lần |
| Đ3 | Tệp có cả ba mã băm trong danh sách thì một sự kiện chỉ tính cho một: SHA-256, rồi SHA-1, rồi MD5 (mục 5.3) | Một tệp sinh ba cảnh báo giống nhau |
| Đ4 | Dòng là IP nội bộ hoặc mã băm của tệp rỗng thì coi là dòng sai (mục 3.2) | Một dòng như vậy khớp hầu như mọi Máy |
| Đ5 | **Thu hồi** có hiệu lực ở mọi danh sách, tới lần nhập kế tiếp có lại giá trị đó. **Loại trừ** là vĩnh viễn (mục 3.4). Từ Phase 5, thu hồi ở dòng của danh sách nguồn theo Đ53 (mục 23) | Thu hồi từng danh sách một thì dễ tưởng đã tắt mà chưa |
| Đ6 | Dòng đã hết hạn và dòng trùng không làm từ chối tệp; kết quả nhập nói có bao nhiêu (mục 3.2) | Nhiều danh sách của hãng không nhập được |
| Đ7 | Xoá được cả danh sách (mục 3.4) | Muốn bỏ một danh sách phải thu hồi từng IoC |
| Đ8 | Một IoC khớp quá 5.000 lần trong ngày thì giảm số kết quả lưu của riêng nó (mục 5.4). **Bổ sung** (người dùng, 25/12/2026): kết quả đầu tiên của mỗi cảnh báo không bao giờ bị bỏ | Một IoC ồn chiếm hết trần 100.000 của ngày, làm các IoC khác im lặng |

## 2. Ví dụ xuyên suốt

```text
09:00  SOC nhập "chien-dich-X.csv", 1.200 dòng, vào danh sách "Chiến dịch X".
       Trang kiểm trước: 1.180 mới, 15 đã có ở danh sách khác, 5 đã hết hạn. Bấm Nhập.
09:00  Từ giây kế tiếp, sự kiện mới được đối chiếu với cả 1.200 IoC.
09:00  Việc đối chiếu lùi bắt đầu: 1.180 IoC mới với sự kiện của 7 ngày qua.
09:01  Cảnh báo mức Cao: KT-05 đã chạy tệp có mã băm này hôm 21/12.
09:20  Một IoC là IP của dịch vụ công cộng, báo nhầm. SOC chọn "Loại trừ", ghi lý do.
```

## 3. Danh sách IoC

### 3.1 Tệp CSV

Dòng đầu là tên cột. UTF-8, có hoặc không có BOM; dấu tách `,` hoặc `;` (Excel tiếng Việt), nhận ra từ dòng đầu. Tối đa 3 MiB và 10.000 dòng dữ liệu.

| Cột | Bắt buộc | Nhận |
| --- | --- | --- |
| `value` | Có | Mã băm hex 64, 40 hoặc 32 ký tự; IPv4 hoặc IPv6. Bỏ khoảng trắng hai đầu, mã băm đổi về chữ thường, IP về dạng chuẩn; IPv4 viết trong IPv6 (`::ffff:203.0.113.9`) đổi về IPv4 trước khi kiểm và lưu, đúng như cột ở mục 4 |
| `type` | Không | `sha256`, `sha1`, `md5`, `ip`. Trống thì suy từ `value`; có mà không khớp với `value` là dòng sai |
| `severity` | Không | `low`, `medium`, `high`, `critical`. Trống thì mã băm là `high`, IP là `medium` |
| `expires_at` | Không | `2027-03-31` (hết ngày đó, giờ Việt Nam) hoặc giờ RFC 3339. Trống thì 90 ngày từ lúc nhập |
| `description` | Không | Tối đa 500 ký tự, hiện trong cảnh báo |

Cột khác được bỏ qua và **liệt kê trong kết quả kiểm**, để gõ nhầm `expire_at` không thành "hết hạn sau 90 ngày" mà không ai biết.

### 3.2 Kiểm tệp

Nhập có hai bước trên cùng một RPC: **kiểm** (`dry_run`) không ghi gì, **nhập** kiểm lại từ đầu rồi ghi.

| Trường hợp | Xử lý |
| --- | --- |
| Có dòng sai | Không nhập dòng nào. Trả 100 lỗi đầu (số dòng, cột, lý do) và tổng số lỗi |
| IP nội bộ, loopback, link-local, multicast, `0.0.0.0`; mã băm của tệp rỗng (Đ4) | Dòng sai |
| CIDR, tên miền, URL | Dòng sai, lý do "chưa hỗ trợ loại này" |
| IPv6 có zone (`fe80::1%eth0`) hay thuộc khối `::/96` | Dòng sai: không sự kiện nào mang dạng đó |
| Hai dòng cùng `value` sau chuẩn hoá (Đ6) | Gộp: mức độ cao nhất, hạn xa nhất, mô tả của dòng đầu. Đếm trong kết quả |
| Dòng đã hết hạn (Đ6) | Nhận nhưng không có hiệu lực. Đếm trong kết quả |
| Giá trị nằm trong danh sách loại trừ | Nhận nhưng không có hiệu lực. Đếm trong kết quả |
| Tệp không có dòng nào | Từ chối. Muốn bỏ danh sách thì xoá nó |
| Nhập xong thì quá 50.000 giá trị đang hiệu lực | Từ chối, `IOC_LIMIT`, kèm số hiện có và số sẽ thêm |

Kết quả kiểm còn cho biết so với bản hiện tại: thêm, giữ, **bỏ** bao nhiêu, và bao nhiêu IoC đã thu hồi sẽ có hiệu lực lại. Nhập nhầm một tệp ngắn vào danh sách lớn vì vậy hiện ra trước khi bấm.

### 3.3 Lược đồ

Migration `00006_ioc.sql` của Detection engine:

```sql
-- Một danh sách có tên. Nhập lại cùng tên thì thay trọn nội dung.
CREATE TABLE ioc_list (
  list_id          uuid PRIMARY KEY,
  name             text NOT NULL CHECK (length(name) BETWEEN 1 AND 100), -- Tên người dùng đặt, hiện trong cảnh báo.
  revision         integer NOT NULL CHECK (revision > 0),                -- Tăng mỗi lần nhập. Nhập kèm số cũ thì bị từ chối, để hai người không đè nhau.
  file_name        text NOT NULL CHECK (length(file_name) <= 255),       -- Tên tệp của lần nhập gần nhất.
  file_sha256      bytea NOT NULL CHECK (octet_length(file_sha256) = 32),-- Để biết tệp đang dùng là tệp nào.
  imported_by      uuid NOT NULL,                                        -- User ID người nhập gần nhất.
  imported_by_name text NOT NULL,                                        -- Tên đăng nhập lúc nhập.
  imported_at      timestamptz NOT NULL DEFAULT now(),
  created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ioc_list_name ON ioc_list (lower(name));             -- "Chiến dịch X" và "chiến dịch x" là một.

-- Một giá trị trong một danh sách. Độ dài và khuôn đủ để phân biệt loại, nên value một mình là khoá.
CREATE TABLE ioc_entry (
  list_id       uuid NOT NULL REFERENCES ioc_list ON DELETE CASCADE,
  value         text NOT NULL CHECK (length(value) BETWEEN 2 AND 64),    -- Đã chuẩn hoá: hex thường, hoặc IP dạng chuẩn.
  kind          text NOT NULL CHECK (kind IN ('sha256', 'sha1', 'md5', 'ip')),
  severity_id   smallint NOT NULL CHECK (severity_id BETWEEN 2 AND 5),   -- Mức độ cảnh báo, theo OCSF.
  description   text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
  expires_at    timestamptz NOT NULL,                                    -- Sự kiện vào kho sau giờ này không được đối chiếu nữa.
  added_at      timestamptz NOT NULL DEFAULT now(),                      -- Lần đầu có trong danh sách này.
  revoked_at    timestamptz,                                             -- Có giá trị: đã thu hồi.
  revoked_by    text,                                                    -- Tên đăng nhập người thu hồi.
  revoke_reason text CHECK (length(revoke_reason) BETWEEN 1 AND 500),
  PRIMARY KEY (list_id, value),
  CHECK ((revoked_at IS NULL) = (revoked_by IS NULL) AND (revoked_at IS NULL) = (revoke_reason IS NULL))
);
CREATE INDEX ioc_entry_value ON ioc_entry (value);                       -- Tìm và thu hồi theo giá trị trên mọi danh sách.
CREATE INDEX ioc_entry_expiry ON ioc_entry (expires_at);                 -- Lượt dọn.

-- Giá trị không bao giờ được đối chiếu, dù danh sách nào có nó.
CREATE TABLE ioc_exclusion (
  value           text PRIMARY KEY CHECK (length(value) BETWEEN 2 AND 64),
  kind            text NOT NULL CHECK (kind IN ('sha256', 'sha1', 'md5', 'ip')),
  reason          text NOT NULL CHECK (length(reason) BETWEEN 1 AND 500), -- Bắt buộc: người sau cần biết vì sao nó bị bỏ qua.
  created_by      uuid NOT NULL,
  created_by_name text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now()
);

-- Các giá trị mà một việc đối chiếu lùi phải tìm.
CREATE TABLE ioc_retro (
  task_id uuid NOT NULL REFERENCES scan_task ON DELETE CASCADE,          -- Việc loại gap, lý do ioc (06.16 mục 7).
  value   text NOT NULL,
  PRIMARY KEY (task_id, value)
);

-- Tên, mô tả và nguồn của IoC trong cảnh báo đang gộp. IoC có thể đã bị xoá khi
-- tới giờ gửi bản tin, nên chép lại lúc khớp. NULL với cảnh báo của luật thường.
ALTER TABLE alert_group ADD COLUMN ioc jsonb;

-- Luật hệ thống "Đối chiếu IoC" có ngôn ngữ riêng và không có câu truy vấn.
-- NOT VALID rồi VALIDATE: không giữ khoá chặn ghi trong lúc kiểm dòng cũ. Tên ràng
-- buộc cũ là tên thật trên PostgreSQL: tên rule_version_check đã thuộc CHECK cột
-- version của bảng rule, nên CHECK "language = 'none'" của rule_version mang hậu tố 1.
SET LOCAL lock_timeout = '5s';
ALTER TABLE rule_version DROP CONSTRAINT rule_version_language_check;
ALTER TABLE rule_version ADD CONSTRAINT rule_version_language_check CHECK (language IN ('pipe', 'sql', 'none', 'ioc')) NOT VALID;
ALTER TABLE rule_version VALIDATE CONSTRAINT rule_version_language_check;
ALTER TABLE rule_version DROP CONSTRAINT rule_version_check1;
ALTER TABLE rule_version ADD CONSTRAINT rule_version_language_query_check CHECK ((language IN ('none', 'ioc')) = (query = '')) NOT VALID;
ALTER TABLE rule_version VALIDATE CONSTRAINT rule_version_language_query_check;

REVOKE ALL ON ioc_list, ioc_entry, ioc_exclusion, ioc_retro FROM PUBLIC, detection_engine_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON ioc_list, ioc_entry, ioc_exclusion TO detection_engine_runtime;
GRANT SELECT, INSERT, DELETE ON ioc_retro TO detection_engine_runtime;
```

Một IoC **đang hiệu lực** khi có ít nhất một dòng chưa thu hồi, chưa hết hạn, và giá trị không bị loại trừ. Nằm trong nhiều danh sách thì lấy mức độ cao nhất và hạn xa nhất:

```sql
-- $1: cận dưới của hạn. Trả mỗi giá trị một dòng.
SELECT e.value, e.kind, max(e.severity_id) AS severity_id, max(e.expires_at) AS expires_at,
       (array_agg(l.name ORDER BY e.severity_id DESC, l.name))[1:5] AS lists,        -- Tối đa 5 tên danh sách cho cảnh báo.
       (array_agg(e.description ORDER BY e.severity_id DESC, l.name))[1] AS description
FROM ioc_entry AS e JOIN ioc_list AS l USING (list_id)
WHERE e.revoked_at IS NULL AND e.expires_at > $1
  AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value)
GROUP BY e.value, e.kind;
```

### 3.4 Các thao tác

Mọi thao tác là **một giao dịch**, mở đầu bằng khoá `FOR NO KEY UPDATE` trên dòng `rule` của luật "Đối chiếu IoC" và kết thúc bằng tăng `rule.change_seq` cùng ghi kiểm toán. Nhờ khoá này các thao tác xếp hàng, và lượt quét đang chạy bằng danh sách cũ bị bỏ kết quả rồi đọc lại (06.16 mục 6.2). Đứt giữa chừng thì danh sách cũ còn nguyên (04.3 mục 9.11 bước 4).

| Thao tác | Danh sách | Đối chiếu lùi |
| --- | --- | --- |
| Nhập | Bỏ giá trị không còn trong tệp, thêm và cập nhật phần còn lại, xoá dấu thu hồi | Các giá trị trước đó không hiệu lực, nay có |
| Thu hồi một IoC, kèm lý do (Đ5) | Đánh dấu ở **mọi** danh sách đang có giá trị đó. Bấm ở dòng của danh sách nguồn thì chỉ danh sách đó (Đ53, [mục 23](#23-thu-hồi-ở-danh-sách-của-nguồn-q10-đ53)) | Không |
| Loại trừ, kèm lý do | Thêm vào `ioc_exclusion`. Danh sách không đổi | Không |
| Bỏ loại trừ, kèm lý do | Xoá khỏi `ioc_exclusion` | Giá trị đó, nếu nhờ vậy có hiệu lực |
| Xoá danh sách, kèm lý do (Đ7) | Xoá cả danh sách | Không |

**Thu hồi khác loại trừ ở chỗ nào.** Thu hồi nghĩa là "bản này sai"; tuần sau hãng gửi bản mới mà vẫn có nó thì nó sống lại, và kết quả kiểm nói rõ. Loại trừ nghĩa là "với chúng ta, giá trị này không bao giờ là dấu hiệu xấu". Hộp thoại đặt hai lựa chọn cạnh nhau với đúng hai câu này.

**Danh sách của nguồn IoC, từ Phase 5** (**đã chốt**, người dùng, 27/12/2026, Q10 Phase 5): nguồn tự kéo lại mỗi đêm và không có ai xem trước, nên thu hồi theo quy tắc trên sẽ mất tác dụng sau một đêm. Với danh sách này, IoC đã thu hồi chỉ có hiệu lực lại khi nguồn phát hành phiên bản mới hơn của chính IoC đó. Thu hồi ở dòng của danh sách nguồn chỉ có tác dụng ở danh sách đó (**đã chốt**, người dùng, 29/12/2026, Đ53).

Cả hai chỉ dừng kết quả mới. Cảnh báo đã tạo giữ nguyên; người trực đóng chúng ở trang Cảnh báo.

Danh sách của nguồn IoC không nhập đè hay xoá được bằng các thao tác ở bảng trên; nó đổi theo lần giao của Integration Service (mục [21](#21-danh-sách-của-nguồn-nạp-chốt-chặn-và-trần)).

Tạo việc đối chiếu lùi nằm trong cùng giao dịch, sau khi tính các giá trị mới có hiệu lực (gọi là `fresh`) và trước khi ghi đè danh sách:

```sql
-- $1 rule_id của "Đối chiếu IoC", $2 task_id mới, $3 mảng fresh.
-- Mốc của luật đứng yên vì lượt ghi kết quả cần khoá FOR SHARE trên rule. Danh sách
-- mới có hiệu lực từ đúng mốc đó, việc lùi phủ 7 ngày ngay trước nó: không hở, không chồng.
WITH task AS (
  INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, alert_only)
  SELECT $2, t.rule_id, 'gap', 'ioc', 'active', t.scan_from - interval '7 days', t.scan_from,
         coalesce(r.resume_mode, r.mode) = 'alert'                       -- Luật đang Bật, hoặc tạm dừng từ lúc đang Bật.
  FROM scan_task AS t JOIN rule AS r USING (rule_id)
  WHERE t.rule_id = $1 AND t.kind = 'live' AND cardinality($3::text[]) > 0
  RETURNING task_id)
INSERT INTO ioc_retro (task_id, value) SELECT task.task_id, v FROM task, unnest($3::text[]) AS v;
```

## 4. Cột đối chiếu trong kho

Mã băm và IP đích chỉ có trong JSON. Migration ClickHouse `00004_doi_chieu_ioc.sql` thêm một cột chứa **khoá 64 bit** của mọi giá trị có thể là IoC trong sự kiện:

```sql
-- halfMD5 là 8 byte đầu của MD5, Go tính được y hệt bằng thư viện chuẩn. Khoá chỉ
-- để tìm nhanh; giá trị đầy đủ được so lại (mục 5.2), nên hai giá trị trùng khoá
-- không sinh cảnh báo sai. Lưu nguyên mã băm tốn 32% dung lượng kho, khoá tốn 4,8%.
-- Nơi có mã băm: process.file (1007), module.file (1005), job.file (1006), file (1001
-- và loại khác), evidences[1].file (2004). Mảng SQL đếm từ 1.
ALTER TABLE edr.events
  ADD COLUMN IF NOT EXISTS ioc_keys Array(UInt64) MATERIALIZED arrayMap(v -> halfMD5(v), arrayDistinct(arrayFilter(v -> v != '', arrayConcat(
    arrayMap(h -> lower(JSONExtractString(h, 'value')), arrayFlatten(arrayMap(f -> JSONExtractArrayRaw(f, 'hashes'), [
      JSONExtractRaw(raw, 'process', 'file'), JSONExtractRaw(raw, 'module', 'file'), JSONExtractRaw(raw, 'job', 'file'),
      JSONExtractRaw(raw, 'file'), JSONExtractRaw(raw, 'evidences', 1, 'file')]))),
    [ifNull(replaceRegexpOne(toString(src_ip), '^::ffff:([0-9.]+)$', '\\1'), ''),
     ifNull(replaceRegexpOne(toString(toIPv6OrNull(JSONExtractString(raw, 'dst_endpoint', 'ip'))), '^::ffff:([0-9.]+)$', '\\1'), '')]))));
```

Từ Đợt 3 của Phase 4, ba loại sự kiện nữa mang mã băm ([LLD 9.4 mục 8.2](09-04-ket-qua-bao-ve-tai-may.md#82-chuẩn-hoá-sang-ocsf)): tệp bị cách ly và tệp được khôi phục ở `file` (7002), chương trình bị chặn ở `process.file` (1007). Cả hai chỗ đã nằm trong biểu thức trên nên cột không đổi. Bản kê cách ly (5001) không mang mã băm vào kho, nên một tệp nằm lâu trong khu cách ly không sinh thêm lần khớp nào mỗi ngày.

Đo trên 1 triệu sự kiện: mỗi sự kiện tốn thêm khoảng 5,5 micro giây lúc ghi. `events_raw`, view, VRL và Event sink không đổi. Sự kiện ghi trước migration được tính lại từ JSON khi đọc, nên lượt đối chiếu lùi trong tuần đầu sau nâng cấp chậm hơn; lát tự ngắn lại theo 06.16 mục 4.2.

Cột `ioc_ids` có sẵn trong bảng dành cho cách gắn nhãn lúc ghi, đã bỏ theo ADR 0013. Cột luôn rỗng, để lại không dùng.

## 5. Đối chiếu

### 5.1 Một luật hệ thống

Lệnh `seed` tạo luật **"Đối chiếu IoC"**: nguồn `system`, ngôn ngữ `ioc`, chu kỳ 1 giây, chế độ Bật, gộp 24 giờ, cooldown 5 phút. Nhờ là một luật, nó có sẵn mốc, giữ việc, sổ khớp, khoảng trống, gỡ chặn sau khôi phục, đồng hồ lùi, outbox và cảnh báo tình trạng của 06.16.

| Phần của 06.16 | Với luật IoC |
| --- | --- |
| Làn chạy | Goroutine riêng. Làn luật lọc và luật đếm bỏ `language = 'ioc'` ở cả việc dẫn đầu lẫn phần còn lại của lô, để IoC và luật SOC không kéo chậm nhau |
| Danh sách | Nạp từ PostgreSQL khi `change_seq` đổi, giữ trong bộ nhớ (50.000 IoC khoảng 10 MB). Đọc `change_seq` trước rồi mới đọc danh sách: danh sách đổi ở giữa thì `change_seq` lệch lúc ghi và lát được đọc lại |
| IoC nào áp cho lát | Nạp mọi IoC chưa thu hồi, chưa bị loại trừ, kể cả đã hết hạn. Lát dùng IoC có `expires_at` sau đầu lát, và mỗi kết quả còn đòi `ingest_time` của sự kiện trước `expires_at`. Dịch vụ dừng 2 giờ thì IoC hết hạn trong lúc đó vẫn được đối chiếu với sự kiện trước hạn, không khớp sự kiện sau hạn |
| Danh sách rỗng | Không hỏi kho, chỉ dời mốc |
| Chế độ | Chỉ Bật cảnh báo và Tạm dừng. Không Chạy thử, không chạy thử trên dữ liệu cũ, không nhân bản. Đổi chế độ, quét mới và quét bù rẽ theo ngôn ngữ: luật không có câu truy vấn để dịch, không rẽ thì tạm dừng xong không bật lại được |
| Trần số luật | Không chiếm chỗ trong trần luật lọc đang chạy |
| Quá hạn lưu | Không ghi khoảng `expired` cho luật này, ở vòng quét lẫn lượt dọn |
| Gỡ chặn sau khôi phục | Khoảng `released` của luật IoC bắt đầu từ 7 ngày trước, không từ lúc bật luật: việc đối chiếu lùi đã xét cả phần trước đó |
| Đối chiếu lùi | Việc `gap` lý do `ioc`, chạy ở goroutine quét bù, chỉ với các giá trị trong `ioc_retro` còn hiệu lực. Khoảng trống lý do khác của luật này (lỗi, quá trần, gỡ chặn, tạm dừng, quét lại) dùng cả danh sách đang hiệu lực. Khoảng `overflow` sinh ra từ việc đối chiếu lùi chép các dòng `ioc_retro` của việc mẹ, và chỉ gộp với khoảng có cùng tập giá trị, không thì giá trị này bị tìm ở đoạn của giá trị kia hay không được tìm. Không ghi `expired` cho phần quá hạn lưu, vì 7 ngày là mức tối đa chứ không phải cam kết đủ 7 ngày. Không tính vào "còn X giờ chưa quét" |

Số câu một instance chạy cùng lúc ở kho tăng từ 5 lên 6, nên trần của `edr_detection` tăng từ 12 lên 14 để hai instance còn chỗ cho lệnh `seed` và câu bị bỏ dở.

### 5.2 Câu đối chiếu

```sql
-- ioc là bảng tạm đi kèm yêu cầu HTTP (external data), một cột k UInt64, dạng
-- RowBinary: 50.000 khoá là 400 KB. Không dùng tham số được, vì ClickHouse từ chối
-- giá trị tham số dài cỡ này. Tài khoản chỉ đọc vẫn gửi được bảng tạm.
, cand AS (
  SELECT event_id, time FROM eligible
  WHERE ingest_time >= {from:DateTime64(3, 'UTC')} AND ingest_time < {to:DateTime64(3, 'UTC')}
    AND arrayExists(k -> k IN ioc, ioc_keys)
), winner AS (
  -- Lần ghi đầu trên mọi nhóm, như câu lọc ở 06.16 mục 4.4.
  SELECT event_id, argMin(tuple(agent_id, group_id, hostname, time, ingest_time, expires_at, src_ip, raw, ioc_keys),
                          tuple(received_at, ingest_time, ingest_attempt_id)) AS w
  FROM eligible
  WHERE toStartOfTenMinutes(time) IN (SELECT toStartOfTenMinutes(time) FROM cand)
    AND event_id IN (SELECT event_id FROM cand)
  GROUP BY event_id
), hit AS (
  SELECT event_id, w.1 AS agent_id, w.2 AS group_id, w.3 AS hostname, w.4 AS time, w.6 AS expires_at, w.7 AS src_ip, w.8 AS raw,
         arrayJoin(arrayFilter(k -> k IN ioc, w.9)) AS key                -- Một dòng cho mỗi khoá khớp.
  FROM winner
  WHERE ({all_groups:Bool} OR w.2 IN {groups:Array(UUID)})
    AND w.5 >= {from:DateTime64(3, 'UTC')} AND w.5 < {to:DateTime64(3, 'UTC')} -- Bản gửi lại của sự kiện cũ không thành sự kiện mới.
)
SELECT event_id, agent_id, group_id, hostname, time, expires_at, key
FROM hit
LIMIT {max:UInt32} -- 5.001: dư một dòng để biết vượt trần.
```

`eligible` của `internal/eventread` chọn `e.*`, không gồm cột `MATERIALIZED`, nên câu này phải thêm `ioc_keys` vào danh sách cột chọn riêng. Lượt quét bù phần vừa gỡ chặn lọc thêm đúng các khoảng đó, như câu lọc của 06.16 mục 4.6.

Kết quả kèm thêm **các giá trị đầy đủ** lấy lại từ `raw` bằng đúng biểu thức ở mục 4 trước bước `halfMD5`, và các đối tượng như 06.16 mục 4.4. Detection engine so từng giá trị với danh sách trong bộ nhớ; chỉ giá trị trùng nguyên văn mới là khớp.

Đo trên dữ liệu tổng hợp, 50.000 IoC:

| Trường hợp | Thời gian |
| --- | --- |
| Lát 1 giây (200 sự kiện) | 0,09 giây |
| 83 phút (1 triệu sự kiện) | 0,15 giây |
| 5 phút, có một IoC khớp 3.227 lần | 0,12 giây |
| 24 giờ (17,28 triệu sự kiện), bản thử ban đầu của cột | 0,73 giây |
| 1 giờ, không có cột, 10.000 IoC | 1,8 giây |

Đối chiếu lùi 7 ngày vì vậy mất chừng vài chục giây, phần lớn là ghi kết quả.

### 5.3 Một kết quả khớp

Một cặp **(sự kiện, IoC)** là một kết quả. Một sự kiện kết nối có thể khớp cả IP nguồn lẫn IP đích: hai kết quả.

Riêng mã băm, mỗi sự kiện chỉ tính **một** kết quả, ưu tiên SHA-256, SHA-1, MD5 (Đ3). Danh sách của hãng thường ghi cả ba mã băm của cùng một tệp; tính cả ba thì mỗi tệp thành ba cảnh báo.

**Bỏ trùng phải theo cả IoC.** Sổ khớp của 06.16 có khoá (luật, scope, sự kiện). Mọi IoC chung một luật, nên giữ nguyên khoá đó thì một sự kiện đã báo vì IP xấu sẽ không bao giờ báo được mã băm xấu nhập sau. Luật IoC vì vậy ghi `scope` là `alert:<giá trị>` hoặc `trial:<giá trị>` thay cho `alert`, `trial`. Bảng không đổi; những câu của `ledger` nhận một `scope` cho cả lô phải nhận `scope` theo từng dòng. Khoá loại trùng trong Go cũng phải gồm `scope` (câu chèn trả lại `scope`), và các câu đọc sổ khớp đang lọc `scope IN ('alert', 'trial')` phải nhận thêm `alert:%`.

### 5.4 Giới hạn khi một IoC quá ồn

Trần của 06.16 mục 4.2 (1.000 một cảnh báo, 50.000 và 100.000 một luật một ngày) giữ nguyên, nhưng cả nghìn IoC chung một luật nên cần thêm hai mức:

- **Một IoC quá 5.000 kết quả trong một ngày phát hiện thì mỗi cảnh báo của nó chỉ giữ thêm tới 20 kết quả** (Đ8). Máy mới đụng tới IoC đó vẫn có cảnh báo.
- **Kết quả đầu tiên của mỗi cảnh báo (IoC, bản cài, cửa sổ) không bao giờ bị bỏ**, ở quét mới lẫn quét lùi, kể cả khi luật đã qua trần ngày. Không có mức này thì một IoC rất ồn ăn hết trần 100.000 chung và mọi IoC khác im tới hết ngày. **Đã chốt** (người dùng, 25/12/2026), bổ sung cho Đ8.

- Số đếm riêng từng IoC là dòng `rule_day` có `scope = 'alert:<giá trị>'`. Dòng `scope = 'alert'` ở `rule_day` và `rule_day_group` vẫn là số của cả luật, nên trang Luật không đổi. Quét bù cũng cộng vào số riêng của IoC, vì mức này chỉ giảm chi tiết chứ không làm im lặng.
- Lát quá nặng thì chia đôi như 06.16. Lát 1 giây vẫn quá thì đọc gọn: gộp ứng viên theo cặp (bộ khoá khớp, bản cài) trước khi đọc `raw`, giữ 5 sự kiện phát sinh mới nhất mỗi cặp, tối đa 5.000 sự kiện và ba phần tư trần phản hồi, mỗi cặp một sự kiện trước khi cặp nào được sự kiện thứ hai. Vượt trần thì cắt, không báo quá nặng: đọc gọn là mức cuối, báo lỗi thì luật đứng yên ở đó. Đoạn đã đọc gọn thành khoảng trống `overflow` chờ người quyết (06.16 mục 7).
  - Nhiều hơn 5.000 cặp trong một lần đọc gọn thì có cặp không được báo; khoảng trống `overflow` phủ phần đó.
  - Bộ nhớ theo số cặp, không theo số sự kiện (số đo ở mục 15).
  - Chọn trước khi lấy lần ghi đầu, nên bản gửi lại của sự kiện cũ có thể chiếm chỗ trong năm sự kiện của cặp. Bản gốc của nó đã được đối chiếu ở lát trước, hoặc nằm trong đoạn đối chiếu lùi.

## 6. Cảnh báo

Thực thể là cặp IoC và bản cài, cửa sổ 24 giờ từ 03:00 theo giờ phát sinh, đúng Q36. Đối chiếu lùi vì vậy tạo một cảnh báo cho mỗi ngày mà Máy có đụng tới IoC, tối đa 8 cửa sổ cho 7 ngày.

Một tệp nằm trong danh sách IoC mà bộ quét của Agent bắt được thì phát hiện, lần cách ly, lần khôi phục và mọi lần chạy bị chặn trong ngày cùng vào **một** cảnh báo. Khôi phục tệp đó sang ngày khác thì mở một cảnh báo mới: có người vừa cho phép một tệp đã biết là xấu, SOC cần thấy.

| Trường của bản tin | Giá trị |
| --- | --- |
| `edr.source` | `ioc` |
| `finding_info.title` | `Phát hiện IoC 203.0.113.9`; mã băm rút gọn: `Phát hiện IoC SHA-256 9f86d081…b0f00a08` |
| `finding_info.desc` | Mô tả trong tệp, kèm tên danh sách |
| `finding_info.analytic` | Luật "Đối chiếu IoC" |
| `severity_id` | Mức độ của IoC lúc khớp |
| `edr.entity` | `fields`: `edr.ioc`, `edr.agent_id` |
| `observables` | Giá trị IoC đứng đầu, rồi các đối tượng khác của sự kiện. Nhờ vậy tìm mã băm hay IP ở trang Cảnh báo ra cảnh báo này |
| `edr.ioc` (mới, tuỳ chọn) | `kind`, `value`, `lists` (tối đa 5 tên). Alert Management lưu và hiện "Có trong danh sách: Chiến dịch X" (06.19 việc mở 6) |

Alert Management bản cũ bỏ qua trường lạ, nên thứ tự nâng cấp không làm mất bản tin.

## 7. Hợp đồng, quyền và kiểm toán

RPC và lỗi của danh sách nguồn ở mục [21](#21-danh-sách-của-nguồn-nạp-chốt-chặn-và-trần) và [25](#25-hợp-đồng-quyền-và-kiểm-toán); `GET /ioc/lists` và `GET /ioc/entries` trả thêm `source_id`.

| Tuyến sau `/api/v1` | Hành động | Dữ liệu và giới hạn |
| --- | --- | --- |
| `GET /ioc/lists` | `ioc.read` | Tên, số IoC theo tình trạng, người và giờ nhập, tiến độ đối chiếu lùi |
| `GET /ioc/entries` | `ioc.read` | Lọc `list_id`, `kind`, `state`, `q` (đúng giá trị hoặc phần đầu), `value` (đúng giá trị, dùng khi đi từ cảnh báo). Trang 50, tối đa 200. Kèm lần khớp gần nhất còn trong sổ (`last_match_at`) |
| `POST /ioc/imports?list=&file=&revision=&dry_run=&format=` | `ioc.write`, có CSRF | Thân là tệp `text/csv`; từ Phase 5 thêm tệp STIX ([mục 19](#19-nhập-tệp-stix), [25.2](#252-rest)). `revision` là số đang thấy, 0 khi tạo danh sách mới; lệch thì 409 `IOC_LIST_CHANGED`. Tệp sai thì 422 `IOC_FILE_INVALID` kèm danh sách lỗi |
| `POST /ioc/revoke` | `ioc.write`, có CSRF | `value`, `reason`; từ Phase 5 thêm `list_id` của dòng được bấm ([mục 23](#23-thu-hồi-ở-danh-sách-của-nguồn-q10-đ53)) |
| `GET /ioc/exclusions` | `ioc.read` | Theo giá trị. Trang 50, tối đa 200 |
| `POST /ioc/exclusions`, `DELETE /ioc/exclusions/{value}` | `ioc.write`, có CSRF | Cả hai kèm `reason` trong thân JSON. Tối đa 10.000 |
| `DELETE /ioc/lists/{list_id}` | `ioc.write`, có CSRF | Kèm `revision` và `reason` |

| Hành động | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| `ioc.read` | Có | Có | Có |
| `ioc.write` | Có | Có | Không |

IoC áp cho mọi nhóm Máy như luật, nên danh sách không lọc theo nhóm. Cảnh báo sinh ra vẫn theo phạm vi nhóm của người xem. "Lần khớp gần nhất" chỉ tính các bản cài trong phạm vi của người gọi, cùng lý do với số đếm của luật (06.16 mục 10).

"Lần khớp gần nhất" là giờ phát sinh muộn nhất của các dòng sổ khớp (`rule_match`, `scope = 'alert:<giá trị>'`) còn giữ, không phải giờ EDR Server tìm ra: đối chiếu lùi tìm thấy sự kiện 6 ngày trước thì ô ghi 6 ngày trước (**đã chốt**: người dùng, 25/12/2026). Sổ khớp dọn theo hạn lưu của sự kiện, và dừng ghi phần vượt trần của mục 5.4, nên với IoC quá ồn giá trị này có thể cũ hơn lần khớp thật.

Kiểm toán: `ioc.import` (tên danh sách, tên và SHA-256 của tệp, số thêm, giữ, bỏ; từ Phase 5 thêm định dạng và số bỏ qua), `ioc.revoke` (lý do, số danh sách; thu hồi ở một danh sách nguồn thì thêm ID và tên danh sách đó), `ioc.exclude`, `ioc.unexclude`, `ioc.delete_list`. Lần kiểm không ghi.

Khối dưới là hợp đồng của Phase 3; trường Phase 5 thêm vào nằm ở [mục 25.1](#251-phần-thêm-vào-detection_engineproto).

```text
// Thêm vào DetectionEngineService (detection_engine.proto).
rpc ImportIocList(ImportIocListRequest) returns (ImportIocListResponse);
rpc ListIocLists(ListIocListsRequest) returns (ListIocListsResponse);
rpc ListIocEntries(ListIocEntriesRequest) returns (ListIocEntriesResponse);
rpc RevokeIoc(RevokeIocRequest) returns (RevokeIocResponse);
rpc ListIocExclusions(ListIocExclusionsRequest) returns (ListIocExclusionsResponse);
rpc AddIocExclusion(AddIocExclusionRequest) returns (AddIocExclusionResponse);
rpc RemoveIocExclusion(RemoveIocExclusionRequest) returns (RemoveIocExclusionResponse);
rpc DeleteIocList(DeleteIocListRequest) returns (DeleteIocListResponse);

message ImportIocListRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  string request_id = 2;       // Nối bản ghi kiểm toán với lượt HTTP.
  string list_name = 3;
  string file_name = 4;
  bytes content = 5;           // Nguyên tệp CSV, tối đa 3 MiB: vừa giới hạn 4 MiB mặc định của gRPC.
  int32 expected_revision = 6; // 0: danh sách mới.
  bool dry_run = 7;            // true: chỉ kiểm.
}
// Tệp sai không phải lỗi gRPC: phản hồi mang danh sách lỗi và committed = false.
message ImportIocListResponse {
  bool committed = 1;
  repeated IocFileError errors = 2; // Tối đa 100.
  int32 error_count = 3;            // Tổng số lỗi.
  IocImportSummary summary = 4;     // Vắng khi tệp có lỗi.
  string list_id = 5;
  string scan_id = 6;               // Việc đối chiếu lùi; rỗng khi không có giá trị mới.
}
message IocFileError { int32 line = 1; string column = 2; string code = 3; string value = 4; } // value cắt ở 64 ký tự.
message IocImportSummary {
  int32 added = 1;
  int32 kept = 2;
  int32 removed = 3;
  int32 revived = 4;                // Đã thu hồi, sẽ có hiệu lực lại.
  int32 duplicated = 5;
  int32 expired = 6;
  int32 excluded = 7;
  int32 active_total = 8;           // Số giá trị đang hiệu lực sau khi nhập.
  repeated string ignored_columns = 9;
}
```

## 8. Trang IoC

Trang `/ioc`, ba phần: **Danh sách**, **IoC**, **Loại trừ**. Read-only thấy cả ba, không có nút sửa. Danh sách của nguồn IoC hiện khác ở mục [26](#26-trang-ioc).

- **Nhập tệp**: chọn danh sách có sẵn hoặc đặt tên mới, chọn tệp, bấm **Kiểm tệp**. Tệp sai thì hiện bảng lỗi theo số dòng của tệp. Tệp đúng thì hiện số thêm, giữ, bỏ và bấm **Nhập**. Bỏ quá nửa danh sách đang có thì phải gõ lại tên danh sách. Từ Phase 5 chọn được cả tệp STIX, thêm số bỏ qua ([mục 26](#26-trang-ioc)).
- **Đối chiếu lùi** hiện ngay ở danh sách: "Đang tìm trong 7 ngày qua: đã xong 3 ngày", xong thì "Đã tìm hết 7 ngày qua" kèm liên kết tới cảnh báo nguồn IoC. Còn đoạn đang chờ người quyết (thường là `overflow`) thì danh sách ghi "Có đoạn chờ quyết", dẫn sang trang luật, thay vì báo đã xong. `GET /ioc/lists` trả `retro_remaining_seconds` (phần còn lại của việc dài nhất còn phải tìm giá trị của danh sách) và `retro_incomplete`; trang đọc lại mỗi 5 giây khi còn việc đang làm. Đoạn đã bỏ qua là quyết định của người, không nhắc lại.
- Chi tiết cảnh báo nguồn IoC có phần **IoC đã khớp**: loại, giá trị, tên các danh sách có nó lúc khớp, lấy từ hồ sơ cảnh báo nên vẫn còn khi IoC đã bị xoá.
- Từ cảnh báo nguồn IoC mở được IoC tương ứng, và có nút **Thu hồi hoặc loại trừ** với hai lựa chọn của mục 3.4. Ở đây không có dòng nào được chọn, nên thu hồi có tác dụng ở mọi danh sách, kể cả danh sách của nguồn. Read-only không thấy nút. **Mở IoC** dẫn tới `/ioc?value=<giá trị>`, phần IoC lên đầu trang và chỉ hiện đúng giá trị đó; không còn dòng nào thì trang nói IoC không còn trong danh sách nào và vì sao có thể như vậy.
- Bảng IoC có cột **Khớp gần nhất**, chưa có lần nào thì ghi "Chưa thấy".
- Luật "Đối chiếu IoC" hiện ở trang Luật như luật hệ thống, có liên kết sang trang IoC thay cho câu truy vấn.

## 9. Hành vi khi lỗi

| Lỗi | Hành vi |
| --- | --- |
| Hai người cùng nhập một danh sách | Người sau nhận 409, trang tải lại và so sánh lại |
| Mất kết nối sau khi bấm Nhập | Giao dịch đã commit hoặc không có gì. Bấm lại với `revision` cũ thì 409, nên không nhập hai lần |
| Lệnh `seed` chưa chạy nên chưa có luật "Đối chiếu IoC" | Từ chối nhập, 503 `IOC_NOT_READY`. Nhập được mà không ai đối chiếu thì SOC tưởng đã được canh |
| ClickHouse dừng lúc nhập | Vẫn nhập được: nhập không hỏi kho. Đối chiếu tiếp khi kho chạy lại |
| Detection engine dừng giữa đối chiếu lùi | Bản khác nhận lại sau 2 phút, tiếp từ lát dở; sổ khớp bỏ phần đã báo |
| Luật "Đối chiếu IoC" đang tạm dừng | Vẫn nhập được. Trang IoC cảnh báo rõ là IoC chưa được đối chiếu. Đối chiếu lùi chờ tới khi luật chạy lại. Đoạn tạm dừng thành khoảng trống `paused` chờ người quyết có quét bù không (Q14), và trang IoC nói rõ đoạn đó chưa đối chiếu |
| Thu hồi khi đối chiếu lùi đang chạy | Lát đang đọc bị bỏ và đọc lại không có giá trị đó |

Lượt dọn mỗi giờ xoá dòng `ioc_entry` hết hạn quá 30 ngày, và dòng `rule_day` riêng của từng IoC (`alert:<giá trị>`) cũ hơn hôm qua. Danh sách rỗng vẫn giữ. `ioc_retro` xoá theo việc quét.

## 10. Cấu hình, số đo, triển khai

Không có biến môi trường mới; các trần là hằng trong hợp đồng, như trần số luật. Số đo: `edr_ioc_active{kind}`, `edr_ioc_matches_total{kind}`, `edr_ioc_retro_remaining_seconds`, cùng các số đo quét có sẵn với nhãn làn `ioc`. Không số đo nào mang giá trị IoC làm nhãn.

**Thứ tự triển khai:** Alert Management; nạp `users.d` mới của ClickHouse (trần 14 câu); migration ClickHouse `00004`; migration PostgreSQL `00006`; mọi bản Detection engine; lệnh `seed` tạo luật; Identity & Access; API Gateway cùng Console. `seed` phải chạy sau khi không còn bản Detection engine cũ: bản cũ không hiểu ngôn ngữ `ioc`, sẽ tính luật là lỗi và tạo khoảng trống.

**Đường lùi:** tạm dừng luật "Đối chiếu IoC" trước, rồi mới lùi Detection engine. Bảng, cột để lại không ảnh hưởng bản cũ.

## 11. Kiểm thử

| Seam | Kịch bản | Dấu hiệu đúng |
| --- | --- | --- |
| Bộ đọc CSV | Hai dấu tách, BOM, ô có nháy, cột thừa, từng loại dòng sai, tệp 10.001 dòng, fuzz | Đúng số dòng và mã lỗi; không treo |
| Khoá đối chiếu | `halfMD5` của ClickHouse so với Go trên mọi loại giá trị | Bằng nhau |
| `eventread` + ClickHouse | Mã băm ở cả năm chỗ, IP nguồn và đích, hex viết hoa, IPv4 trong IPv6; bản sao khác nhóm, bị chặn, hết hạn | Khớp đúng, đúng một lần |
| Như trên | Hai giá trị khác nhau cùng khoá (chèn khoá giả) | Không có kết quả |
| PostgreSQL thật | Nhập lại, thu hồi rồi nhập lại, loại trừ, bỏ loại trừ, xoá danh sách; giá trị ở hai danh sách | Tập đang hiệu lực đúng sau từng bước |
| Như trên | Nhập trong lúc quét đang chạy; hai người nhập cùng lúc | Không sự kiện nào lọt giữa danh sách cũ và mới; một người nhận 409 |
| Như trên | Giao dịch lỗi ở từng bước | Danh sách cũ còn nguyên |
| Sổ khớp | Sự kiện đã báo vì IoC A, sau đó nhập IoC B cũng khớp sự kiện đó | Có cảnh báo cho B |
| Sổ khớp | Nhập lại cùng tệp | Không có cảnh báo lặp |
| Sổ khớp | Tệp có ba mã băm của một tệp | Một cảnh báo mỗi Máy mỗi ngày |
| Vector, kho và Detection engine thật | Phát hiện, cách ly, khôi phục và lần chạy bị chặn của cùng một mã băm trong danh sách, trong một ngày | Một cảnh báo của Máy đó, đủ bốn sự kiện |
| Trần | Một IoC khớp 200.000 lần cùng một IoC khớp 1 lần | IoC thứ hai có cảnh báo |
| Lùi | Sự kiện 6 ngày và 8 ngày trước | Có cảnh báo; không có |
| Quyền | Read-only gọi từng tuyến ghi; SOC giới hạn nhóm xem lần khớp | 403; chỉ thấy nhóm mình |
| Console | Nhập bằng bàn phím, bảng lỗi đọc được bằng trình đọc màn hình | Đạt |
| `make lab-smoke` | Agent giả lập chạy tệp, sau đó nhập mã băm của tệp | Cảnh báo cho sự kiện cũ, rồi cho sự kiện mới |

## 12. Tài liệu sửa sau khi duyệt

- 04.3: mục 9.10 bước 10, mục 9.11 (Hiện trạng, bước 4, 8, 9), việc mở 11 và 17, mục 18. [ADR 0013](../adr/0013-luat-phat-hien-quet-kho-khong-dung-view.md): thêm nơi giữ danh sách.
- [06.4](04-luoc-do-su-kien.md): cột `ioc_keys`, tình trạng của `ioc_ids`. [LLD 9.1](09-01-xu-ly-su-kien.md) việc mở 1 (dictionary IoC): đóng vì không còn dùng.
- [06.16](16-detection-engine-va-luat.md): mục 3.4, 4.2, 5, 6.1, 7 và việc mở 5.
- [06.19](19-alert-management.md): trường `edr.ioc` và việc mở 6. [06.23](23-danh-tinh-va-quan-tri.md) mục 1.2 và 3: hai hành động và các tuyến mới.
- [Kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md): Q33–Q37; `GLOSSARY.md`: danh sách IoC, thu hồi, loại trừ.

## 13. Thứ tự làm

| Bước | Kết quả |
| --- | --- |
| 1 | Nhập tệp, xem danh sách, thu hồi, loại trừ; chưa đối chiếu |
| 2 | Cột trong kho, đối chiếu sự kiện mới, cảnh báo |
| 3 | Đối chiếu lùi 7 ngày |
| 4 | Nguồn của IoC trong chi tiết cảnh báo, đi từ cảnh báo tới IoC |
| 5 | Nghiệm thu đợt và hướng dẫn đọc Phase 3 |

## 14. Việc còn mở

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Tám điểm cần duyệt** ở mục 1.2. **Đã chốt** (người dùng, 24/12/2026): duyệt cả tám. | Mục 1.2 | Người dùng | Trước khi chia ticket |
| 2 | **Danh sách thật lớn cỡ nào.** Trần 50.000 IoC là quyết định, chưa phải số đo từ nguồn thật. Mỗi giây gửi 400 KB khoá tới kho khi danh sách đầy. **Đã chốt một phần** (người dùng, 27/12/2026, Q24 Phase 5): giữ trần 50.000; mỗi nguồn mặc định 20.000, tổng các nguồn 40.000, vượt thì giữ phần mới nhất. Chưa có nguồn thật để đo. | 04.3 việc mở 11 | Người dùng | Khi có nguồn thật |
| 3 | **Không bỏ kết quả đầu của mỗi cảnh báo IoC** (mục 5.4). **Đã chốt** (người dùng, 25/12/2026): giữ mức này, bổ sung cho Đ8. | Review trước khi viết mã (ticket 38) | Người dùng | Khi duyệt PR Đợt 6 |

## 15. Kiểm tra bản nháp

**Đã chạy (24/12/2026)**, trên ClickHouse 26.3.77.6 dùng một lần:

- `ALTER TABLE` ở mục 4 chạy hai lần không lỗi trên một bảng chép từ `events`. `halfMD5('203.0.113.9')` bằng giá trị tính ngoài ClickHouse từ MD5.
- Bản nháp của câu đối chiếu, cùng cấu trúc với mục 5.2, chạy với 50.000 khoá gửi dạng bảng tạm. Tài khoản `edr_detection` (chỉ đọc) gửi được bảng tạm; số đo 83 phút trở xuống ở mục 5.2 lấy bằng tài khoản quản trị, không có trần 2 luồng. Đọc gọn 83 phút với một IoC ồn dùng 459 MiB ở tài khoản quản trị, sát trần 512 MiB; phải đo lại bằng `edr_detection`.

**Đã chạy ở ticket 38 (24/12/2026)**, bằng test tích hợp của Detection engine trên PostgreSQL 16:

- Lược đồ ở mục 3.3 (migration `00006_ioc.sql`). Hai ràng buộc cũ của `rule_version` tên là `rule_version_language_check` và `rule_version_check1`.
- Thao tác nhập ở mục 3.4, gồm việc đối chiếu lùi; Protobuf của ba RPC đọc và nhập (khối ở 06.16 mục 10).

**Đã chạy ở ticket 39 (24/12/2026)**, cùng môi trường: thu hồi, loại trừ, bỏ loại trừ, xoá danh sách và lượt dọn IoC hết hạn quá 30 ngày; Protobuf của mọi RPC ở mục 7.

**Đã chạy ở ticket 40 (24/12/2026)**, trên ClickHouse và PostgreSQL thật bằng test tích hợp:

- Cột `ioc_keys` (migration `00004_doi_chieu_ioc.sql`). Khoá Go gửi đi bằng khoá kho tính trên mọi loại giá trị; hai giá trị khác nhau cùng khoá không thành kết quả.
- Câu đối chiếu thật ở `internal/eventread/ioc.go`. Khác bản nháp mục 5.2: kho trả một dòng cho mỗi sự kiện kèm mảng giá trị khớp, Go tách thành từng cặp (sự kiện, IoC) thay cho `arrayJoin`; trần kết quả tính trên cả số sự kiện và số cặp.
- Với 50.000 IoC đang hiệu lực, luật SOC và cảnh báo IoC đều ra trong 10 giây.

**Đã chạy ở ticket 42 (24/12/2026)**, trên ClickHouse 26.3.77.6 và PostgreSQL 16 bằng test tích hợp, cùng Playwright cho trang IoC:

- Đối chiếu lùi của mục 3.4 và 5.1: sự kiện 6 ngày trước ra cảnh báo, 8 ngày trước thì không; chỉ giá trị mới có hiệu lực được tìm; thu hồi giữa chừng; luật tạm dừng thì chờ; nhập khi sự kiện đang tới không sót, không lặp; Detection engine khởi động lại thì làm tiếp.
- Khoảng `released` của luật IoC bắt đầu từ 7 ngày trước; khoảng `overflow` của việc lùi giữ đúng tập giá trị.

**Đã chạy ở ticket 43 (24/12/2026)**, trên PostgreSQL 16 và ClickHouse 26.3.77.6 bằng test tích hợp, cùng Playwright cho chi tiết cảnh báo và trang IoC:

- Migration `00005` của Alert Management; chi tiết cảnh báo trả loại, giá trị, tên danh sách, gộp nhiều bản tin và giữ trần 5 tên.
- `GET /ioc/entries` lọc đúng giá trị; lần khớp gần nhất chỉ tính các nhóm trong phạm vi người xem.
- Thu hồi rồi Máy chạm lại: không có cảnh báo mới, cảnh báo đã tạo giữ nguyên.

**Đã chạy ở ticket 41 (24/12/2026)**, trên ClickHouse 26.3.77.6 và PostgreSQL 16 bằng test tích hợp:

- Sổ khớp: IoC quá 5.000 kết quả trong ngày chỉ giữ thêm 20 kết quả mỗi cảnh báo; kết quả đầu của mỗi cảnh báo qua được trần ngày; lượt dọn xoá số đếm cũ của từng IoC.
- Đầu cuối: một IoC khớp 200.000 sự kiện và một IoC khớp một sự kiện trong cùng một lát, cả hai có cảnh báo, phần bị cắt thành khoảng trống `overflow`.
- Đọc gọn bằng đúng tài khoản `edr_detection` (trần 512 MiB, 2 luồng), 50.000 IoC:

| Sự kiện khớp trong lát | Bộ nhớ | Thời gian |
| --- | --- | --- |
| 200.000 sự kiện 4 KB, một cặp ồn và một cặp ít gặp | 25 MiB | 0,13 giây |
| 1.000.000 sự kiện 4 KB, cùng hai cặp | 25 MiB | 0,20 giây |
| 200.000 sự kiện 0,5 KB, mỗi sự kiện một Máy | 94 MiB | 0,29 giây |
| 1.000.000 sự kiện 0,5 KB, mỗi sự kiện một Máy | 398 MiB | 0,87 giây |

Trần 512 MiB vì vậy ứng với hơn một triệu cặp (IoC, bản cài) trong một lần đọc gọn, tức một đoạn tối đa 5 phút.

**Đã chạy ở ticket 44 (25/12/2026)**, trên lab Compose: `make lab-smoke` (cảnh báo cho sự kiện trước và sau khi nhập), `make lab-console` (ca IoC, nhập bằng bàn phím) và `scripts/lab-upgrade-phase3-dot5.sh` (thứ tự triển khai và đường lùi ở mục 10). Lượt này chạy phần còn thiếu của mục 11: đối chiếu qua agent giả lập và Vector.

## 16. Tệp STIX và danh sách của nguồn (Đợt 3 của Phase 5): mục tiêu và ranh giới

Phần này (mục 16–32) viết ở ticket 19, đã duyệt. Phần kéo từ server TAXII nằm ở [06.22 mục 33–48](22-integration-service.md#33-nguồn-ioc-đợt-3-mục-tiêu-và-ranh-giới). Ở đây là ba việc của Detection engine: đọc STIX, giữ danh sách của nguồn, và đối chiếu lùi khi danh sách đổi liên tục. Chỗ nào mục 1–15 nói khác về danh sách của nguồn thì mục này thắng.

**Người dùng làm được:** Administrator và SOC Analyst nhập tệp STIX 2.1, thấy số nhận và số bỏ qua theo lý do rồi mới bấm Nhập; thấy danh sách của mỗi nguồn trên trang IoC; thu hồi một IoC báo nhầm mà lần kéo sau không đưa nó trở lại.

**Khó nhất:** danh sách của nguồn được thay hằng giờ, không ai xem trước. Một lần thay sai (nguồn trả rỗng, bản kéo dở, giá trị đã thu hồi sống lại) làm mất hoặc làm nhiễu phát hiện mà không ai biết. Vì vậy các chốt nằm ở Detection engine, nơi giữ danh sách đang được đối chiếu.

**Ngoài phạm vi:** tên miền, URL, dải IP (vẫn như Q33); mẫu STIX có điều kiện đi kèm; quan hệ (`relationship`), lần thấy (`sighting`); suy mức độ từ `confidence`.

| Nhu cầu (spec Phase 5) và điểm phải quyết | Mục |
| --- | --- |
| 43: IoC đã thu hồi không sống lại | 23 |
| 45: nguồn trả gần rỗng thì giữ danh sách cũ | 21.3 |
| 46: nguồn quá lớn không chiếm chỗ của danh sách nhập tay | 21.4 |
| 49, 50, 51: nhập tệp STIX, thấy số bỏ qua, bỏ IoC có điều kiện | 18, 19 |
| Further Notes (e): trần tệp STIX | 19 |
| Further Notes (f): việc đối chiếu lùi chồng nhau | 22 |

### 16.1 Đã chốt

| Q | Quyết định |
| --- | --- |
| 10 | IoC đã thu hồi ở danh sách của nguồn chỉ có hiệu lực lại khi nguồn phát hành phiên bản mới hơn. Danh sách nhập từ tệp giữ quy tắc cũ |
| 11 | Mỗi nguồn giữ một danh sách riêng, không nhập đè bằng tệp được |
| 12 | Nhập được tệp STIX 2.1 bằng tay |
| 23 | Mã băm mức Cao, IP mức Trung bình. Hạn là `valid_until`, thiếu thì `modified` cộng số ngày hiệu lực (mặc định 90) |
| 24 | Mỗi nguồn mặc định tối đa 20.000 IoC, tổng các nguồn 40.000, trong trần chung 50.000. Vượt thì giữ phần mới nhất và ghi rõ đã bỏ bao nhiêu |
| 25 | Lần kéo làm mất quá nửa danh sách thì chờ Administrator xác nhận; trong lúc chờ, danh sách cũ vẫn được đối chiếu |
| 26 | IoC có nhiều điều kiện nối bằng "và" thì bỏ qua và đếm. Chỉ nhận một giá trị, hoặc nhiều giá trị nối bằng "hoặc" |

### 16.2 Các điểm duyệt cùng LLD

Điểm nào chưa ghi **Đã chốt** thì là **đề xuất của người viết, chưa chốt**. Số điểm nối tiếp [06.22 mục 33.2](22-integration-service.md#332-các-điểm-duyệt-cùng-lld) (Đ38, Đ41–Đ48).

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ39 | **Đã chốt (tự duyệt, 28/12/2026).** Đọc STIX và chuẩn hoá giá trị nằm ở thư viện chung `internal/iocread`, Detection engine và Integration Service cùng dùng (mục 18.1) | Chép quy tắc sang hai nơi; sửa một bên thì "kéo thử" nói khác "nạp thật" |
| Đ40 | **Đã chốt (tự duyệt, 28/12/2026).** Chốt "mất quá nửa" nằm ở Detection engine và áp cho **mọi** lần giao, không riêng kéo đêm. "Mất" gồm cả giá trị bị rút hạn xuống dưới 7 ngày. Khi giữ lại, IoC mới của bản đó **vẫn được thêm**; chỉ việc gỡ và rút hạn bị hoãn, và danh sách đã bị giữ chỉ tự thả khi bản mới không gỡ gì (mục 21.3) | Nguồn hỏng gỡ hàng loạt trong lần kéo giờ thì không bị chặn. Hoãn cả phần mới thì IoC mới nhất không được canh tới khi có người bấm |
| Đ49 | **Đã chốt (tự duyệt, 28/12/2026).** Tệp STIX tối đa 16 MiB, 20.000 đối tượng, 10.000 giá trị; mỗi bản Detection engine đọc một tệp STIX một lúc (mục 19) | Giữ 3 MiB thì tệp 10.000 IoC không vào được |
| Đ50 | **Đã chốt (tự duyệt, 28/12/2026).** Mẫu STIX: `IN (…)` coi như nhiều phép bằng nối "hoặc"; IPv4 `/32` và IPv6 `/128` là một IP; khoá băm không phân biệt hoa thường và dấu gạch; trong mẫu nối "hoặc", nhánh loại chưa hỗ trợ bị bỏ còn nhánh kia vẫn nhận (mục 18.3) | Nhiều nguồn thật bị bỏ gần hết |
| Đ51 | **Đã chốt (tự duyệt, 28/12/2026).** Không dùng `valid_from`: IoC có hiệu lực ngay khi vào danh sách | IoC công bố trước giờ `valid_from` không được canh trong khoảng đó |
| Đ52 | **Đã chốt (tự duyệt, 28/12/2026).** Giá trị mới gộp vào việc đối chiếu lùi còn phủ đủ 7 ngày; mỗi lúc chỉ chạy một việc `ioc` (mục 22) | Mỗi lần giao một việc 7 ngày; nhiều nguồn làm việc dồn và chậm quét bù của luật khác |
| Đ53 | **Đã chốt** (người dùng, 29/12/2026). Thu hồi từ một dòng của danh sách nguồn chỉ thu hồi ở danh sách đó; thu hồi từ dòng của danh sách tệp giữ Đ5 (mọi danh sách) (mục 23). **Đổi một phần Đ5 đã chốt**, theo ticket 24 | Giữ nguyên Đ5: một lần bấm tắt ở mọi nơi, và tiêu chí của ticket 24 phải sửa |
| Đ54 | **Đã chốt (tự duyệt, 28/12/2026).** Trần tổng 40.000 chia theo đến trước: nguồn đã có không mất chỗ vì nguồn khác lớn lên (mục 21.4) | Chia đều thì thêm một nguồn làm IoC của nguồn cũ rơi khỏi danh sách |

## 17. Ví dụ xuyên suốt của Đợt 3 (phần danh sách)

Cùng tổ chức và giờ với [06.22 mục 34](22-integration-service.md#34-nguồn-ioc-ví-dụ-xuyên-suốt).

```text
10:00  quantri bật nguồn "CERT-A". Lần kéo đầu giao 1.180 giá trị. Detection engine tạo
       danh sách "CERT-A", cả 1.180 là mới: tạo việc đối chiếu lùi R1 (7 ngày).
10:01  R1 ra cảnh báo mức Cao: KT-05 đã chạy tệp có mã băm này hôm 22/12.
11:00  Lần kéo giờ: 12 giá trị mới. R1 đã xong, tạo việc R2 cho 12 giá trị.
11:30  an.ktv thu hồi IP 203.0.113.9 ở dòng của "CERT-A": báo nhầm. Ghi phiên bản 08:12.
12:00  Lần kéo giờ: nguồn vẫn đưa IP đó, phiên bản 08:12. Nó vẫn là đã thu hồi.
02:00  Kéo đêm: server của CERT-A trả 3 đối tượng. Danh sách đang đối chiếu 1.191 giá trị
       (1.180 + 12 − 1 đã thu hồi), bản mới mất 1.188. Detection engine thêm phần mới,
       không gỡ gì, trả "giữ lại". Administrator được hỏi.
```

## 18. Đọc STIX và chuẩn hoá giá trị

Một quy tắc dùng chung cho tệp nhập tay và cho nguồn (Q26). Nguồn chỉ khác ở chỗ đối tượng tới từ server thay vì từ tệp.

### 18.1 Thư viện `internal/iocread` (Đ39)

`internal/iocread` là thư viện thuần (không giữ dữ liệu, không gọi mạng), theo cách `internal/pipe` và `internal/eventread` của [ADR 0001](../adr/0001-mot-go-module-ranh-gioi-container-do-linter-ep.md). Nó gồm ba phần:

| Phần | Việc | Ai gọi |
| --- | --- | --- |
| Giá trị | Chuẩn hoá và kiểm một mã băm hay IP theo mục 3.2 (chuyển nguyên từ `normalizeIoc` của `internal/detectionengine/iocfile.go`), trả loại hoặc mã lý do | Nhập CSV, thu hồi, loại trừ, STIX, nguồn |
| Đối tượng | Đọc một đối tượng `indicator` thành: ID, `modified`, đã thu hồi, `valid_until`, tên, danh sách giá trị, danh sách lý do bỏ qua; gom các phiên bản cùng ID (mục 18.2) | Nhập tệp STIX (Detection engine), kéo và kéo thử (Integration Service) |
| Mẫu | Phân tích chuỗi `pattern` (mục 18.3) | Phần đối tượng |

`.golangci.yml` thêm dòng cho phép `internal/iocread` cho Detection engine và Integration Service; thư viện không import container nào.

### 18.2 Đối tượng `indicator`

**STIX** là khuôn JSON để trao đổi tin tình báo về mối đe doạ. Một **chỉ dấu** (`indicator`) mang một `pattern`, tức câu điều kiện mô tả thứ cần tìm. Đối tượng loại khác (`identity`, `marking-definition`, `relationship`…) không phải IoC: đếm vào "đối tượng khác", không đếm là bỏ qua.

**Nhiều phiên bản.** Trong một tệp, cũng như trong một lượt kéo, các đối tượng cùng `id` gom lại và chỉ bản có `modified` lớn nhất được xét; cùng `modified` thì bản `revoked` thắng. Bản cũ hơn bỏ, không đếm. Cùng `modified`, cùng trạng thái thu hồi mà khác mẫu (tệp chép khối quên đổi `id`) thì xét cả hai, không lặng lẽ bỏ một; bản giống hệt tính một. Nếu không, tệp mang cả bản mới đã thu hồi lẫn bản cũ sẽ nạp lại chính IoC đã thu hồi. Ở lượt kéo, các bản đó gộp thành một đối tượng; gộp lại quá 1.000 giá trị thì hỏng cả lượt ([06.22 mục 37.4](22-integration-service.md#374-trần-với-server-xấu-đ44-đ48)).

Xét theo đúng thứ tự dưới đây; gặp lý do đầu tiên thì dừng với đối tượng đó.

| Thứ tự | Điều kiện | Mã lý do | Đếm theo |
| --- | --- | --- | --- |
| 1 | Sai kiểu JSON; thiếu `id`, `id` có ký tự ngoài ASCII in được hay dài quá 100 ký tự; thiếu `modified`, hay `modified` không đọc được theo RFC 3339 hoặc năm (theo UTC) ngoài 1970–9999 | `BAD_OBJECT` | Chỉ dấu |
| 2 | `revoked: true` | `REVOKED` | Chỉ dấu |
| 3 | `spec_version` khác `"2.1"` | `NOT_STIX_21` | Chỉ dấu |
| 4 | `pattern_type` khác `"stix"` | `PATTERN_TYPE` | Chỉ dấu |
| 5 | Thiếu `pattern`, hoặc có `valid_until` mà không đọc được hay năm ngoài 1970–9999 | `BAD_OBJECT` | Chỉ dấu |
| 6 | `pattern` dài quá 65.536 byte, hơn 1.000 giá trị, hoặc ngoặc lồng quá 16 tầng | `PATTERN_TOO_LONG` | Chỉ dấu |
| 7 | Có ký hiệu không đọc được | `PATTERN_SYNTAX` | Chỉ dấu |
| 8 | Có `AND`, `FOLLOWEDBY`, `NOT`, `EXISTS`, `!=`, `<`, `>`, `<=`, `>=`, `LIKE`, `MATCHES`, `ISSUBSET`, `ISSUPERSET`, hay bộ định ngữ `WITHIN`, `REPEATS`, `START`, `STOP`. Riêng `AND` của khuôn IP MISP ở mục 18.3 không tính | `PATTERN_CONDITION` | Chỉ dấu |
| 9 | Không khớp ngữ pháp ở mục 18.3 | `PATTERN_SYNTAX` | Chỉ dấu |
| 10 | Một nhánh có đường dẫn không thuộc mục 18.3 (tên miền, URL, SHA-512…) | `VALUE_TYPE_UNSUPPORTED` | Giá trị |
| 11 | Mã băm sai độ dài hay ký tự, IP sai, dải CIDR, IPv6 ghi dưới `ipv4-addr` hay ngược lại | `VALUE_INVALID` | Giá trị |
| 12 | IP nội bộ, IP không đối chiếu được, mã băm của tệp rỗng (mục 3.2) | `IP_INTERNAL`, `IP_UNMATCHABLE`, `HASH_EMPTY_FILE` | Giá trị |

Kết quả đọc nói hai số tách nhau: số **chỉ dấu** bị bỏ cả đối tượng, và số **giá trị** bị bỏ trong những đối tượng được nhận. Bước 8 đứng trước bước 9 để mẫu đúng cú pháp nhưng có điều kiện không bị báo là "sai cú pháp". Bước 2 đứng trước mọi kiểm về mẫu, để một bản thu hồi thiếu `pattern` vẫn là thu hồi.

Bước 1 và 5 chặn mọi thứ PostgreSQL không lưu được (NUL trong chuỗi, năm ngoài khoảng), như cách đọc CSV đang làm. Giá trị là hex hay IP đã chuẩn hoá và mô tả đổi ký tự điều khiển thành dấu cách, nên một đối tượng xấu chỉ bị đếm, không làm cả giao dịch hỏng lượt này qua lượt khác.

`valid_from` không dùng (Đ51). Trường lạ bỏ qua.

### 18.3 Mẫu được nhận

```text
mẫu        = quan-sát { "OR" quan-sát }
quan-sát   = "[" so-sánh "]" | "(" mẫu ")"
so-sánh    = mục { "OR" mục }
mục        = đường-dẫn "=" chuỗi
           | đường-dẫn "IN" "(" chuỗi { "," chuỗi } ")"
           | "(" so-sánh ")"
           | ip-MISP
ip-MISP    = "network-traffic:" đầu ".type" "=" họ "AND" "network-traffic:" đầu ".value" "=" chuỗi
đầu        = "src_ref" | "dst_ref"              (cùng một đầu ở cả hai vế)
họ         = "'ipv4-addr'" | "'ipv6-addr'"
```

**Khuôn IP của MISP** (**Đã chốt**, người dùng, 29/12/2026). MISP, phần mềm chia sẻ tin tình báo, xuất qua `misp-stix` thuộc tính `ip-dst` thành `[network-traffic:dst_ref.type = 'ipv4-addr' AND network-traffic:dst_ref.value = '203.0.113.9']`, còn `ip-src` thành cùng khuôn với `src_ref` (đọc `misp_to_stix2.py`, 29/12/2026). Vế `type` chỉ nói địa chỉ thuộc họ nào, không thu hẹp dấu hiệu, nên cả cặp tính là một phép so `ipv4-addr:value` hay `ipv6-addr:value` và đi qua cùng phép kiểm IP. Mọi `AND` khác vẫn là điều kiện: kèm cổng (`ip-dst|port`), đủ cả hai đầu của một kết nối, hai vế khác đầu, `value` viết trước `type`, hay `type` là `domain-name` đều bị bỏ với `PATTERN_CONDITION`. Một cặp tính hai chuỗi trong trần 1.000 giá trị của bước 6.

| Đường dẫn được nhận | Giá trị |
| --- | --- |
| `file:hashes.'SHA-256'`, `file:hashes.'SHA-1'`, `file:hashes.MD5` | 64, 40, 32 ký tự hex đúng với khoá. Khoá so không phân biệt hoa thường, bỏ dấu gạch, có nháy hay không (Đ50) |
| `ipv4-addr:value`, `ipv6-addr:value` | Một IP đúng họ; đuôi `/32` (IPv4) và `/128` (IPv6) được cắt (Đ50) |

Đường dẫn có chỉ số mảng (`to_refs[0].value`) và vế phải không phải chuỗi (số, `true`, `h'…'`) vẫn đúng cú pháp: chúng được đọc rồi đếm theo giá trị ở bước 10 và 11, không làm cả mẫu thành sai cú pháp. Chuỗi nằm trong nháy đơn, `\'` và `\\` là ký tự thoát. Từ khoá viết hoa theo STIX. Chú thích `/* … */` và `// …` ngoài chuỗi được bỏ qua như ngữ pháp mẫu của STIX cho phép; `/*` không đóng là sai cú pháp. "Hoặc" nghĩa là mỗi nhánh tự nó đã là dấu hiệu, nên nhận riêng từng nhánh được; "và" nghĩa là một mình nhánh đó chưa đủ, nên nhập nó sẽ báo nhầm (nhu cầu 51). Bộ phân tích đệ quy có giới hạn tầng, không cấp bộ nhớ theo độ sâu của dữ liệu vào, và có fuzz.

### 18.4 Mức độ, hạn và mô tả

| Trường của IoC | Tệp STIX nhập tay | Nguồn |
| --- | --- | --- |
| Mức độ | Theo loại: mã băm Cao (4), IP Trung bình (3), như CSV không ghi cột `severity` | Theo loại, Administrator sửa cho từng nguồn |
| Hạn | `valid_until`; thiếu thì `modified` cộng 90 ngày. `modified` ở tương lai thì lấy giờ nhập | `valid_until`; thiếu thì `modified` cộng số ngày của nguồn. `modified` muộn hơn lần đầu thấy phiên bản đó thì lấy lần đầu thấy, để hạn không trôi mỗi lần kéo |
| Mô tả | `name`, thiếu thì `description`; ký tự điều khiển thành dấu cách; cắt 500 ký tự | Như trái |
| Trùng giá trị | Gộp: hạn muộn nhất, mô tả của `modified` mới nhất | Như trái; phiên bản của giá trị là `modified` lớn nhất |

Đã hết hạn: tệp vẫn nhập như dòng CSV hết hạn (Đ6) và tóm tắt nói có bao nhiêu. Nguồn không thêm mới giá trị đã hết hạn, để chúng không chiếm trần; kéo thử và trang Tích hợp đếm chúng dưới mã `EXPIRED`.

## 19. Nhập tệp STIX

Đi cùng đường với CSV (Q12): kiểm trước (`dry_run`), so với bản đang có của danh sách, gõ lại tên khi bỏ quá nửa, thay trọn danh sách trong một giao dịch, kiểm toán, đối chiếu lùi, quy tắc thu hồi của tệp. Khác hai điểm: IoC không hỗ trợ bị **bỏ qua** thay vì làm hỏng cả tệp, và trần lớn hơn (Further Notes (e), Đ49).

| Trần | Giá trị | Vì sao |
| --- | --- | --- |
| Kích thước tệp | 16 MiB | Ước lượng, chưa đo: một chỉ dấu STIX khoảng 0,5–1,5 KB, nên 10.000 IoC là 5–15 MB |
| Đối tượng trong `objects` | 20.000 | Tệp có cả đối tượng không phải chỉ dấu |
| Giá trị nhận | 10.000 | Cùng trần dòng của CSV (Q35) |
| JSON lồng nhau | 32 tầng | Chặn tệp dựng để ăn bộ nhớ; STIX thật rất nông |
| Số tệp đang đọc | 1 mỗi bản Detection engine | Giữ bộ nhớ có trần; lượt thứ hai nhận `IOC_IMPORT_BUSY` |

API Gateway cũng chỉ giữ thân một tệp STIX một lúc: lượt thứ hai nhận 429 `IOC_IMPORT_BUSY` trước khi thân được đọc, vì Detection engine chỉ từ chối được sau khi đã nhận trọn thông điệp.

Server gRPC của Detection engine nâng `MaxRecvMsgSize` lên 17 MiB (mặc định 4 MiB); từ Phase 6 là 21 MiB để vừa cả gói luật ([06.16 mục 27](16-detection-engine-va-luat.md#27-gói-luật-cấu-hình-số-đo-triển-khai)). API Gateway giới hạn thân yêu cầu theo `format`: 3 MiB cho CSV, 16 MiB cho STIX. `ReadTimeout` 30 giây của cổng HTTPS giữ nguyên, nên tải 16 MiB cần đường ≥ 4,3 Mbit/s.

API Gateway đặt hạn 5 giây cho mọi RPC tới Detection engine (`ruleRPCTimeout`), và context con không nới được hạn đó. Riêng `ImportIocList` được **20 giây**, chọn theo tên method trong interceptor của kết nối. Lỗi 413 nêu trần theo `format`.

**Cả tệp bị từ chối** khi:

| Mã | Khi |
| --- | --- |
| `STIX_NOT_JSON` | Không phải JSON UTF-8 |
| `STIX_NOT_BUNDLE` | Không phải đối tượng `{"type":"bundle","objects":[…]}` |
| `STIX_VERSION` | Bundle có `spec_version` khác `"2.1"` (tức STIX 2.0) |
| `STIX_TOO_DEEP`, `STIX_TOO_MANY_OBJECTS`, `STIX_TOO_MANY_VALUES` | Vượt trần ở trên |
| `STIX_NO_VALUES` | Không còn giá trị nào được nhận. Nhập một danh sách rỗng là xoá nó mà không nói |

Tệp quá kích thước thì API Gateway trả 413 như CSV. Các mã còn lại đi trong `IocFileError` với `line = 0`, giống lỗi "cả tệp" của CSV. Tệp bị từ chối cả tệp không kèm số bỏ qua. Riêng `STIX_NO_VALUES` kèm tối đa 99 chỗ bị bỏ đầu tiên (thứ tự đối tượng, mã lý do, mẫu) sau lỗi của cả tệp, để người nhập biết vì sao không còn gì.

**Kết quả kiểm** thêm vào `IocImportSummary`: số chỉ dấu, số đối tượng khác, số bỏ qua theo từng mã, và 100 ví dụ đầu (`line` là thứ tự đối tượng trong `objects`, `value` là `pattern` cắt 64 ký tự).

## 20. Dữ liệu

Migration `00007_ioc_nguon.sql` của Detection engine. Nằm trọn trong ticket 22, gồm cả bảng thu hồi, vì migration đã phát hành thì không sửa.

```sql
-- +goose Up
-- ALTER chờ khoá độc quyền; quá 5 giây thì bỏ, không chặn các lượt quét đang xếp hàng sau.
SET LOCAL lock_timeout = '5s';

-- source_id: nguồn IoC sở hữu danh sách, do Integration Service sinh. NULL: danh sách nhập từ tệp.
-- Không có khoá ngoại: nguồn nằm ở database của service khác.
ALTER TABLE ioc_list ADD COLUMN source_id uuid;
-- Mỗi nguồn đúng một danh sách (Q11). Chỉ mục một phần để danh sách tệp (NULL) không bị tính.
CREATE UNIQUE INDEX ioc_list_source ON ioc_list (source_id) WHERE source_id IS NOT NULL;

-- source_version: `modified` lớn nhất của các đối tượng STIX mang giá trị này, do nguồn đặt.
-- NULL với danh sách tệp. Dùng để biết một lần giao sau có phải phiên bản mới hơn lúc thu hồi.
ALTER TABLE ioc_entry ADD COLUMN source_version timestamptz;

-- held: danh sách đang bị chốt "mất quá nửa" giữ (mục 21.3). Đã giữ thì chỉ thả khi bản giao
-- không gỡ giá trị nào đang được đối chiếu, hoặc Administrator xác nhận. DEFAULT hằng số nên
-- PostgreSQL không ghi lại bảng.
ALTER TABLE ioc_list ADD COLUMN held boolean NOT NULL DEFAULT false;

-- Trí nhớ thu hồi của danh sách nguồn (Q10). Tách khỏi ioc_entry vì lần kéo đêm có thể bỏ
-- giá trị rồi đêm sau đưa lại: dấu thu hồi phải còn đó.
CREATE TABLE ioc_source_revocation (
  list_id         uuid NOT NULL REFERENCES ioc_list ON DELETE CASCADE,          -- Danh sách của nguồn.
  value           text NOT NULL CHECK (length(value) BETWEEN 2 AND 64),         -- Giá trị đã chuẩn hoá.
  revoked_version timestamptz NOT NULL,                                         -- source_version lúc thu hồi.
  revoked_at      timestamptz NOT NULL,                                         -- Để chép lại vào dòng khi giá trị được thêm lại.
  revoked_by      text NOT NULL,                                                -- Tên đăng nhập người thu hồi.
  revoke_reason   text NOT NULL CHECK (length(revoke_reason) BETWEEN 1 AND 500),
  PRIMARY KEY (list_id, value)
);

-- Nguồn đã xoá. Một lần giao cũ tới muộn, hay Integration Service khôi phục về bản cũ, không
-- được tạo lại danh sách mà không ai còn quản.
CREATE TABLE ioc_source_tombstone (
  source_id  uuid PRIMARY KEY,                    -- ID nguồn không bao giờ dùng lại.
  deleted_at timestamptz NOT NULL DEFAULT now()
);

REVOKE ALL ON ioc_source_revocation, ioc_source_tombstone FROM PUBLIC, detection_engine_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON ioc_source_revocation TO detection_engine_runtime;
GRANT SELECT, INSERT ON ioc_source_tombstone TO detection_engine_runtime; -- Không sửa, không xoá.

-- +goose Down
SET LOCAL lock_timeout = '5s';
-- Danh sách của nguồn thành danh sách thường thì SOC xoá được nhưng không ai cập nhật: xoá luôn.
DELETE FROM ioc_list WHERE source_id IS NOT NULL;
DROP TABLE ioc_source_tombstone, ioc_source_revocation;
ALTER TABLE ioc_entry DROP COLUMN source_version;
ALTER TABLE ioc_list DROP COLUMN held, DROP COLUMN source_id;
```

Dữ liệu sẵn có: hai cột thêm vào đều cho phép NULL, không backfill. `ioc_list` chỉ vài chục dòng nên tạo chỉ mục trong giao dịch là đủ nhanh.

Danh sách của nguồn điền giá trị giữ chỗ cho các cột của tệp (`file_name` rỗng, `file_sha256` 32 byte 0, `imported_by` là UUID toàn 0, `imported_by_name` = `integration-service`), để bản cũ vẫn đọc được khi lùi phiên bản.

Ai xoá: dòng hết hạn quá 30 ngày do lượt dọn sẵn có (mục 9); `ioc_source_revocation` đi theo danh sách; `ioc_source_tombstone` giữ mãi (vài dòng mỗi lần xoá nguồn).

## 21. Danh sách của nguồn: nạp, chốt chặn và trần

### 21.1 Một lần giao

Integration Service giao **trọn nội dung** nguồn đang có, không giao phần thay đổi (Đ38). Giao lại cùng nội dung không đổi gì, kể cả khi bản trước bị giữ lại (mục 21.3), nên mất phản hồi hay gửi lại là vô hại. Detection engine khôi phục về bản cũ thì lấy lại phần thêm ở lần giao kế; phần gỡ chỉ áp ở lần giao sau một lượt kéo hay lượt xác nhận.

`ApplySourceIocList` là stream từ client (mục 25.1): một thông điệp đầu (ID, tên, trần, số giá trị), rồi các khối tối đa 2.000 giá trị, tổng tối đa 100.000. Detection engine nhận đủ, kiểm số đếm khớp đầu stream và kiểm lại từng giá trị bằng `iocread`, **trước khi** mở giao dịch. Sai số đếm hay một giá trị không đúng dạng chuẩn thì từ chối cả lần giao: đó là lỗi phần mềm, phải thấy được.

Trong một giao dịch:

1. Khoá dòng luật "Đối chiếu IoC" (`lockIocRule`, mục 3.4). Thu hồi, loại trừ và nhập tệp xếp hàng cùng khoá này.
2. Nguồn có trong `ioc_source_tombstone` thì trả `IOC_SOURCE_DELETED`.
3. Tìm danh sách theo `source_id`; chưa có thì tạo. Tên danh sách là tên nguồn, đổi tên nguồn thì đổi theo; trùng tên danh sách khác thì trả `IOC_LIST_NAME_TAKEN`.
4. Đọc các dòng của danh sách, giá trị được giao đang được đối chiếu ở đâu, các loại trừ, trí nhớ thu hồi.
5. Xoá trí nhớ của giá trị có `live_version` mới hơn lúc thu hồi (mục 23), trừ lượt `restore_only`. `live_version` là `modified` lớn nhất của riêng các đối tượng **còn hạn** mang giá trị; giá trị đã hết hạn thì không có. Dùng `source_version` (mọi đối tượng) thì một chỉ dấu được nguồn kết thúc bằng phiên bản mới, cùng một chỉ dấu cũ còn hạn mang đúng giá trị đó, ghép lại thành "phiên bản mới, còn hạn" và làm giá trị đã thu hồi sống lại.
6. Tính kế hoạch trong Go (mục 21.2): giữ gì, thêm gì, sửa gì, gỡ gì.
7. Ghi đúng phần thay đổi; tạo hay nối việc đối chiếu lùi (mục 22).
8. Có thay đổi về thứ được đối chiếu thì tăng `rule.change_seq`, tăng `revision` và ghi kiểm toán `ioc.source_apply`. Phần gỡ bắt đầu hay thôi bị giữ mà không dòng nào đổi thì chỉ ghi kiểm toán. Ngoài ra không ghi gì: lượt quét đang chạy không bị bỏ.

Khoá ở bước 1 làm lượt ghi kết quả của đối chiếu phải chờ. Đo ở [06.22 mục 48](22-integration-service.md#48-nguồn-ioc-kiểm-tra-bản-nháp): đọc 20.000 dòng mất vài chục mili-giây, lần đầu ghi 20.000 giá trị cùng việc đối chiếu lùi mất khoảng 1 giây. Chờ không làm mất phát hiện: lát đang đọc được đọc lại bằng danh sách mới.

### 21.2 Kế hoạch ghi

Hàm thuần `planSourceApply`, có test theo bảng. Ký hiệu:

- `E⁺`: dòng chưa hết hạn của danh sách. `M`: phần của `E⁺` **đang được đối chiếu** (chưa thu hồi, không bị loại trừ).
- `held`: cờ `ioc_list.held`, danh sách đang bị chốt giữ.
- `I`: mọi giá trị được giao; `I⁺`: phần chưa hết hạn.
- `O`: giá trị đang được đối chiếu ở danh sách **khác**.
- `fill(X, chỗ, ngân sách)`: lấy từ `X` theo phiên bản mới trước rồi theo giá trị, tối đa `chỗ` phần tử, tốn không quá `ngân sách` giá trị chưa có ở đâu khác; `cap` là trần của nguồn (mục 21.4).

```text
lost = {v ∈ M : v ∉ I, hoặc hạn mới sớm hơn hạn đang giữ và còn dưới 7 ngày}     # mục 21.3
giữ  = |lost| > accept_removal_up_to  và  (held  hoặc  2·|lost| > |M|)

nếu restore_only và I rỗng: dừng, không đổi gì   # bản rỗng không thêm được gì mà còn bật cờ giữ
nếu restore_only:                             # lượt giao lại, không đi sau một lượt kéo
    held  = held hoặc giữ                     # tính trên M trước khi thêm; chỉ bật, không thả
    cũ    = {v ∈ I⁺ : danh sách có dòng v, kể cả đã hết hạn, mang phiên bản mới hơn bản được giao}
    thêm  = fill(I⁺ − E⁺ − cũ, max(0, cap − |E⁺|), max(0, 50.000 − |O ∪ M|))
    gia hạn = dòng của (I⁺ ∩ E⁺) − cũ có hạn mới muộn hơn
    không xoá, không rút hạn, không xoá trí nhớ thu hồi
ngược lại, nếu giữ:
    held = đúng
    K = (I⁺ ∩ E⁺) − lost                      # có ở cả hai: cập nhật
    R = E⁺ − K                                # nguồn bỏ, báo hết hạn hay rút hạn: không ghi hạn
    N = I⁺ − E⁺
    đích = K ∪ R ∪ fill(N, max(0, cap − |E⁺|), max(0, 50.000 − |O ∪ M|))
    không xoá gì, không rút hạn dòng nào của R
    ghi = dòng mới, và dòng của K có khác
    dòng đang có ngoài K mà I nhắc tới: ghi phiên bản và dấu thu hồi theo trí nhớ, không đụng hạn
ngược lại:
    held = sai
    đích = fill(I⁺, cap, max(0, 50.000 − |O|))
    xoá  = E⁺ − đích − (I − I⁺)               # nguồn báo hạn đã qua thì sửa hạn, không xoá
    ghi  = dòng mới hoặc khác trong đích, cùng giá trị của (I − I⁺) đang có dòng (sửa hạn)
dropped = |I⁺| − |I⁺ ∩ đích|                  # số bị bỏ vì trần, hiện ở trang Tích hợp
```

**Khác** là lệch một trong loại, mức, mô tả, hạn, phiên bản, hay dấu thu hồi của dòng so với trí nhớ thu hồi sau bước 5. Bỏ dấu thu hồi ra khỏi phép so thì giá trị nguồn đã phát hành lại vẫn bị thu hồi (trái Q10): một lượt `restore_only` có thể đã ghi phiên bản mới mà giữ dấu cũ.

| Lượt giao | `restore_only` | `accept_removal_up_to` | Được gỡ | Integration Service đụng `held_*` |
| --- | --- | --- | --- | --- |
| Sau một lượt kéo | sai | 0 | Khi không bị giữ | Có |
| Xác nhận | sai | Số người bấm đã thấy | Khi số mất không lớn hơn số đó | Có |
| Giao lại lúc khởi động và hằng ngày | đúng | 0 | Không bao giờ | Không |

`restore_only` tồn tại vì bản chép được giao lại có thể chứa phần gỡ chưa từng được giao (một lượt kéo giao hỏng rồi nguồn bị tắt). Bản chép **cũ hơn** danh sách chỉ có khi Integration Service vừa khôi phục; thủ tục khôi phục bỏ mốc và `full_id`, nên bản chép cũ không được giao trước khi một lượt kéo toàn bộ áp lên nó ([06.22 mục 44.3](22-integration-service.md#443-khôi-phục-postgresql-điểm-g)), nên Detection engine không phải tự nhận ra điều đó. Nó vẫn đặt `held` khi bản chép làm mất quá nửa: nếu chỉ thêm mà không đặt, phần thêm làm mẫu số lớn lên và lần giao kế gỡ sạch giá trị cũ mà không ai xác nhận. Đặt cờ không gây kẹt, vì khi không còn gì để mất thì lần giao thường tự thả.

### 21.3 Chốt "mất quá nửa" (Đ40)

- Khi chưa giữ, đúng một nửa thì áp như thường. Danh sách đang rỗng thì không có gì để giữ.
- Bản rỗng từ nguồn mất 100% nên luôn bị giữ.
- Bị trần cắt **không** phải là mất: `lost` tính trên mọi giá trị được giao, kể cả phần không vào được danh sách.
- **Trần cắt trước khi tới Detection engine thì sao.** Không có lần cắt nào như vậy: Detection engine không phân biệt được "bị cắt" với "nguồn đã gỡ", nên Integration Service làm hỏng cả lượt kéo khi nguồn vượt trần thay vì giao một phần ([06.22 mục 37.4](22-integration-service.md#374-trần-với-server-xấu-đ44-đ48)). Vắng mặt trong bản giao vì vậy chỉ còn một nghĩa. **Đã chốt** (tự duyệt, 29/12/2026).
- Nguồn sửa hạn về quá khứ, hay rút xuống còn dưới 7 ngày, cũng là mất: một server ghi sai `valid_until` không được tắt cả danh sách mà không ai biết. Hạ số ngày hiệu lực của nguồn vì vậy cũng có thể bị giữ lại, và Administrator xác nhận.
- Chốt này không chặn được mọi lỗi về hạn: server đặt `valid_until` còn hơn 7 ngày thì vẫn được áp, và danh sách hết hạn sau đó. Lưới cuối là cảnh báo khi nguồn không còn IoC nào còn hạn ([06.22 mục 40](22-integration-service.md#40-nguồn-ioc-cảnh-báo-hệ-thống)).
- **Đã giữ thì chỉ tự thả khi không mất gì:** bản giao chứa đủ mọi giá trị đang được đối chiếu và không rút hạn giá trị nào, hoặc Administrator xác nhận. Không tính lại tỉ lệ trong lúc giữ, vì tỉ lệ tính lại nào cũng tự mở được: giá trị thêm trong lúc giữ làm mẫu số lớn lên, giá trị đã mất hết hạn dần làm cả tử lẫn mẫu nhỏ đi, một lượt loại trừ của SOC cũng vậy. Đổi lại, sau một lần giữ, nguồn bỏ dù một giá trị còn hạn cũng cần Administrator bấm Áp. Q25 chốt lúc nào bắt đầu chờ (mất quá nửa) và danh sách cũ vẫn được đối chiếu trong lúc chờ; lúc nào hết chờ thì Q25 chưa nói, luật này trả lời.
- Không kẹt: giá trị đã mất hết hạn tự nhiên thì rời `M`, nên khi không còn gì để mất, bản giao kế tự áp.
- Administrator bấm "Bỏ" không đổi `held`: các lần giao sau vẫn không gỡ gì.
- Dòng để nguyên mà bản giao vẫn nhắc tới được ghi phiên bản mới, chỉ không ghi hạn. Nếu không, SOC thu hồi trong lúc giữ sẽ ghi nhớ phiên bản cũ, lần giao kế thấy "phiên bản mới hơn" và làm IoC đó sống lại (trái Q10).
- IoC đã hết hạn tự nhiên không nằm trong `M`, nên nguồn bỏ chỉ dấu cũ không làm giữ lại.
- `accept_removal_up_to` bằng 0 ở mọi lần giao thường. Khi Administrator xác nhận, nó bằng đúng số người đó đã thấy; lúc áp mà số mất lớn hơn thì vẫn giữ lại và người đó được xem số mới.

Kết quả trả về có `held`, `current` (= `|M|`) và `would_remove` (= `|lost|`). Trạng thái chờ và nút xác nhận nằm ở Integration Service ([06.22 mục 39.5](22-integration-service.md#395-bản-kéo-chờ-xác-nhận)).

### 21.4 Trần (Q24, Đ54)

```text
cap = min( trần của nguồn, max(0, 40.000 − số dòng chưa hết hạn của các danh sách nguồn khác) )

fill(X, chỗ, ngân sách):     # đi X theo phiên bản mới trước, rồi theo giá trị; dừng khi đủ chỗ
    v ∈ O, hoặc v không được đối chiếu (đã thu hồi, bị loại trừ): lấy, không tốn ngân sách
    còn lại: ngân sách > 0 thì lấy và trừ 1; hết thì bỏ qua v, xét phần tử kế
```

Trần chung 50.000 tính theo **giá trị khác nhau**, nên giá trị đã được đối chiếu ở danh sách khác không chiếm thêm chỗ. Nếu trừ cả phần trùng thì với nguồn A 20.000 giá trị, nguồn B 20.000 trùng A 15.000 và danh sách tay 15.000 (tổng khác nhau 40.000), A mất 5.000 giá trị một cách oan, mà chốt không thấy vì cắt trần không tính là mất. Trần 40.000 của các nguồn tính theo dòng.

Ví dụ: nguồn đưa 37.000 giá trị, trần 20.000, danh sách nhập tay đang có 9.000 giá trị khác. `cap = 20.000`, ngân sách 41.000: giữ 20.000 mới nhất, bỏ 17.000. Danh sách nhập tay vẫn nhập thêm được vì tổng các nguồn không quá 40.000. Nhập tệp vẫn kiểm trần 50.000 như mục 3.4.

Hạ trần của nguồn thì lần giao thường kế tiếp cắt bớt, không qua chốt: đó là ý của Administrator. Danh sách đang bị giữ thì chưa cắt, vì lúc giữ không gỡ gì. Đang chờ xác nhận mà danh sách đã đầy thì giá trị mới không vào được (đếm vào `dropped`): trần của Q24 vẫn giữ, xem việc còn mở 2 ở mục 31.

### 21.5 Câu lệnh

```sql
-- Dòng đang có của danh sách $1, kèm hai điều kế hoạch cần biết về mỗi dòng.
SELECT e.value, e.kind, e.severity_id, e.description, e.expires_at, e.source_version,
       e.revoked_at IS NOT NULL AS revoked,
       EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value) AS excluded,
       e.expires_at > now() AS unexpired
FROM ioc_entry AS e WHERE e.list_id = $1;

-- Đang giữ không. Khoá luật đã xếp hàng mọi lần ghi danh sách, nên không cần khoá dòng.
SELECT held FROM ioc_list WHERE list_id = $1;

-- Chỗ đã bị chiếm. $1: danh sách của nguồn này, NULL khi chưa có. Số đầu là dòng của nguồn
-- khác (cho cap); số sau là |O|, giá trị khác nhau đang được đối chiếu ở danh sách khác.
SELECT
  (SELECT count(*) FROM ioc_entry AS e JOIN ioc_list AS l USING (list_id)
    WHERE l.source_id IS NOT NULL AND e.list_id IS DISTINCT FROM $1 AND e.expires_at > now()),
  (SELECT count(DISTINCT e.value) FROM ioc_entry AS e
    WHERE e.list_id IS DISTINCT FROM $1 AND e.revoked_at IS NULL AND e.expires_at > now()
      AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value));

-- Giá trị nào trong $1 đang được đối chiếu, hỏi TRƯỚC khi ghi để biết cái nào là mới.
-- elsewhere: có ở danh sách khác $2 (danh sách của nguồn này, NULL khi chưa có), tức thuộc O.
SELECT e.value, bool_or(e.list_id IS DISTINCT FROM $2) AS elsewhere FROM ioc_entry AS e
WHERE e.value = ANY($1::text[]) AND e.revoked_at IS NULL AND e.expires_at > now()
  AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value)
GROUP BY e.value;

-- Giá trị trong $1 đang bị loại trừ: fill lấy mà không tốn ngân sách.
SELECT value FROM ioc_exclusion WHERE value = ANY($1::text[]);

-- Gỡ các giá trị $2 (phần xoá của kế hoạch) khỏi danh sách $1.
DELETE FROM ioc_entry WHERE list_id = $1 AND value = ANY($2::text[]);

-- Ghi phần thêm và sửa. $1: danh sách; $2..$7: sáu mảng cùng thứ tự. Dấu thu hồi lấy từ trí
-- nhớ, nên giá trị từng bị bỏ rồi quay lại vẫn là đã thu hồi. Trả mỗi dòng đã ghi và việc nó
-- có đang được đối chiếu không.
INSERT INTO ioc_entry (list_id, value, kind, severity_id, description, expires_at, source_version,
                       revoked_at, revoked_by, revoke_reason)
SELECT $1, i.value, i.kind, i.severity_id, i.description, i.expires_at, i.version,
       m.revoked_at, m.revoked_by, m.revoke_reason
FROM unnest($2::text[], $3::text[], $4::smallint[], $5::text[], $6::timestamptz[], $7::timestamptz[])
       AS i(value, kind, severity_id, description, expires_at, version)
LEFT JOIN ioc_source_revocation AS m ON m.list_id = $1 AND m.value = i.value
ON CONFLICT (list_id, value) DO UPDATE SET
  kind = EXCLUDED.kind, severity_id = EXCLUDED.severity_id, description = EXCLUDED.description,
  expires_at = EXCLUDED.expires_at, source_version = EXCLUDED.source_version,
  revoked_at = EXCLUDED.revoked_at, revoked_by = EXCLUDED.revoked_by, revoke_reason = EXCLUDED.revoke_reason
RETURNING value,
  revoked_at IS NULL AND expires_at > now()
    AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = ioc_entry.value) AS active;

-- Lần giao bị giữ: dòng để nguyên mà bản giao vẫn nhắc tới. Ghi phiên bản và dấu thu hồi theo
-- trí nhớ, không đụng hạn. $2 giá trị[], $3 phiên bản[].
UPDATE ioc_entry AS e SET source_version = i.version,
  revoked_at = m.revoked_at, revoked_by = m.revoked_by, revoke_reason = m.revoke_reason
FROM unnest($2::text[], $3::timestamptz[]) AS i(value, version)
LEFT JOIN ioc_source_revocation AS m ON m.list_id = $1 AND m.value = i.value
WHERE e.list_id = $1 AND e.value = i.value
  AND (e.source_version IS DISTINCT FROM i.version OR e.revoked_at IS DISTINCT FROM m.revoked_at)
RETURNING e.value,
  e.revoked_at IS NULL AND e.expires_at > now()
    AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value) AS active;

-- Ghi trạng thái giữ sau mỗi lần giao; lượt restore_only chỉ bật, không tắt (mục 21.2). Không đổi
-- thứ được đối chiếu.
UPDATE ioc_list SET held = $2 WHERE list_id = $1 AND held IS DISTINCT FROM $2;

-- DeleteSourceIocList, cùng khoá luật, change_seq và kiểm toán như mọi thao tác danh sách.
-- Không có gì để xoá thì không tăng change_seq và không ghi kiểm toán.
-- Đếm trước để trả số dòng đã xoá.
SELECT count(*) FROM ioc_entry AS e JOIN ioc_list AS l USING (list_id) WHERE l.source_id = $1;
-- Xoá danh sách của nguồn $1 và để lại dấu. Gọi lại không lỗi.
WITH stone AS (INSERT INTO ioc_source_tombstone (source_id) VALUES ($1) ON CONFLICT DO NOTHING)
DELETE FROM ioc_list WHERE source_id = $1;
```

Giá trị **mới được đối chiếu** (cần đối chiếu lùi) là dòng trả về có `active` và không nằm trong kết quả của câu "đang được đối chiếu".

### 21.6 Thao tác cũ với danh sách của nguồn

| Thao tác | Với danh sách của nguồn |
| --- | --- |
| Nhập tệp vào danh sách đó | Từ chối, `IOC_LIST_FROM_SOURCE` (Q11) |
| Xoá danh sách từ trang IoC | Từ chối, `IOC_LIST_FROM_SOURCE`; xoá nguồn ở trang Tích hợp |
| Thu hồi | Được (mục 23) |
| Loại trừ, bỏ loại trừ | Được, như mọi giá trị |

### 21.7 Danh sách mồ côi

Khôi phục Integration Service về bản cũ làm mất nguồn khai sau bản sao lưu, còn danh sách của nó vẫn ở đây: trang IoC không cho xoá (`IOC_LIST_FROM_SOURCE`), khai lại cùng tên thì nhận `IOC_LIST_NAME_TAKEN`, và nó chiếm trần 40.000 tới khi hết hạn. Người vận hành dọn bằng lệnh một lần của Detection engine, đi cùng đường xoá, dấu đã xoá và kiểm toán của `DeleteSourceIocList`:

```text
edr-detection-engine ioc-source list                  # source_id, tên, số dòng của mọi danh sách nguồn
edr-detection-engine ioc-source delete <source_id>    # xoá danh sách và để lại dấu
```

Lệnh `delete` từ chối một ID không có danh sách. Đây là lệnh của người vận hành, không phải nút trên trang: chỉ cần sau khi khôi phục, và phải đối chiếu tên với trang Tích hợp trước khi xoá. Bước này nằm trong thủ tục khôi phục (ticket 27).

## 22. Đối chiếu lùi khi danh sách đổi liên tục (Đ52, Further Notes (f))

Một việc đối chiếu lùi quét 7 ngày dữ liệu. Số đo ở mục 5 cho thấy 7 ngày mất chừng vài chục giây với 50.000 IoC, phần lớn theo lượng dữ liệu và kết quả phải ghi, nên gộp các giá trị rẻ hơn nhiều so với tạo nhiều việc. Ba nguồn kéo hằng giờ có thể tạo ba việc mỗi giờ, cùng xếp chung goroutine quét bù với khoảng trống của mọi luật khác.

**Gộp.** Lần giao (và nhập tệp, bỏ loại trừ) có giá trị mới thì nối vào một việc `ioc` chưa ai giữ mà **phần còn lại của nó còn phủ đủ 7 ngày** (`scan_from <= mốc − 7 ngày`): kéo `scan_to` tới mốc hiện tại và thêm giá trị vào `ioc_retro`. Không có việc như vậy thì tạo việc mới. Điều kiện này không hở: mọi giá trị trong việc đều được tìm trong `[mốc − 7 ngày, mốc]`; phần quét thừa do sổ khớp loại.

**Xếp hàng.** Việc quét bù chỉ nhận việc `ioc` **cũ nhất** đang chạy được. Việc đang lỗi (`failures > 0`) không chặn việc sau. Vì vậy thường có tối đa hai việc `ioc`: một đang chạy, một đang gom, và khoảng trống của luật khác vẫn được chia lượt như trước. Giá trị mới chờ tối đa bằng thời gian của việc đang chạy.

```sql
-- Thay cho retroTaskSQL của mục 3.4. $1: rule_id của "Đối chiếu IoC", $2: task_id mới, $3: mảng giá trị mới.
WITH live AS (
  SELECT t.scan_from AS mark, coalesce(r.resume_mode, r.mode) = 'alert' AS alerting -- Luật đang Bật, hoặc tạm dừng từ lúc đang Bật.
  FROM scan_task AS t JOIN rule AS r USING (rule_id)
  WHERE t.rule_id = $1 AND t.kind = 'live' AND cardinality($3::text[]) > 0),
waiting AS (
  -- claim_id IS NULL: không bản nào đang đọc lát của nó; lát đang đọc dùng tập giá trị cũ, nối vào
  -- lúc đó thì giá trị mới bị nhảy qua. FOR UPDATE chặn lượt nhận việc chen vào giữa.
  SELECT g.task_id FROM scan_task AS g, live
  WHERE g.rule_id = $1 AND g.kind = 'gap' AND g.reason = 'ioc' AND g.state = 'active' AND g.failures = 0
    AND g.claim_id IS NULL AND g.only_ranges IS NULL AND g.alert_only = live.alerting
    AND g.scan_from <= live.mark - interval '7 days'
  ORDER BY g.created_at DESC, g.task_id LIMIT 1 FOR UPDATE OF g SKIP LOCKED),
grown AS (
  -- greatest: mốc của luật có thể vừa bị kéo lùi (06.16 mục 6.4); không được thu hẹp đoạn đã hứa quét.
  UPDATE scan_task AS t SET scan_to = greatest(t.scan_to, live.mark) FROM waiting, live WHERE t.task_id = waiting.task_id
  RETURNING t.task_id),
made AS (
  INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, alert_only)
  SELECT $2, $1, 'gap', 'ioc', 'active', live.mark - interval '7 days', live.mark, live.alerting
  FROM live WHERE NOT EXISTS (SELECT 1 FROM waiting)
  RETURNING task_id),
task AS (SELECT task_id FROM grown UNION ALL SELECT task_id FROM made),
added AS (
  INSERT INTO ioc_retro (task_id, value) SELECT task.task_id, v FROM task, unnest($3::text[]) AS v
  ON CONFLICT DO NOTHING)
SELECT task_id FROM task;
```

`claimGapSQL` ([06.16 mục 6.1](16-detection-engine-va-luat.md#61-nhận-việc)) thêm một điều kiện vào câu chọn việc:

```sql
    AND (g.reason IS DISTINCT FROM 'ioc' OR NOT EXISTS (
      -- Còn việc ioc cũ hơn đang chạy được thì việc này đợi.
      SELECT 1 FROM scan_task AS o
      WHERE o.rule_id = g.rule_id AND o.kind = 'gap' AND o.reason = 'ioc' AND o.state = 'active' AND o.failures = 0
        AND (NOT o.alert_only OR q.mode = 'alert')
        AND (o.created_at, o.task_id) < (g.created_at, g.task_id)))
```

Đối chiếu với sự kiện mới chạy ở làn riêng (mục 5.1) nên không chờ việc nào ở đây.

## 23. Thu hồi ở danh sách của nguồn (Q10, Đ53)

**Đã chốt** (người dùng, 29/12/2026): một nguồn báo nhầm không được làm mất giá trị mà SOC tự nhập hay nguồn khác đang phát hành. Muốn tắt ở mọi nơi thì dùng Loại trừ.

`RevokeIoc` nhận thêm `list_id` (mục 25.1). Console gửi `list_id` của dòng đang bấm; bấm từ một cảnh báo thì không có dòng nào nên để rỗng. Detection engine tự xem danh sách đó có phải của nguồn không, trong giao dịch đã khoá luật.

| `list_id` | Đánh dấu ở | Trí nhớ thu hồi |
| --- | --- | --- |
| Danh sách của nguồn | Chỉ danh sách đó (Đ53) | Ghi |
| Danh sách tệp, hoặc rỗng | Mọi danh sách đang có giá trị (Đ5) | Ghi cho từng danh sách nguồn bị đánh dấu |
| Không còn, ví dụ nguồn vừa bị xoá ở trang khác | Không đánh dấu gì, trả `IOC_LIST_NOT_FOUND`: không còn danh sách thì không biết nó của nguồn hay của tệp, và mở rộng ra mọi danh sách có thể tắt nhiều hơn điều hộp thoại vừa nói. Danh sách tệp vừa bị xoá cũng vậy: người dùng tải lại trang rồi thu hồi ở dòng khác | Không |

```sql
-- $1 giá trị, $2 tên người thu hồi, $3 lý do, $4: NULL = mọi danh sách; một list_id = chỉ danh sách nguồn đó.
WITH hit AS (
  UPDATE ioc_entry AS e SET revoked_at = now(), revoked_by = $2, revoke_reason = $3
  WHERE e.value = $1 AND e.revoked_at IS NULL AND ($4::uuid IS NULL OR e.list_id = $4::uuid)
  RETURNING e.list_id, e.value, e.source_version, e.revoked_at),
memory AS (
  INSERT INTO ioc_source_revocation (list_id, value, revoked_version, revoked_at, revoked_by, revoke_reason)
  SELECT h.list_id, h.value, coalesce(h.source_version, h.revoked_at), h.revoked_at, $2, $3
  FROM hit AS h JOIN ioc_list AS l USING (list_id) WHERE l.source_id IS NOT NULL
  ON CONFLICT (list_id, value) DO UPDATE SET revoked_version = EXCLUDED.revoked_version,
    revoked_at = EXCLUDED.revoked_at, revoked_by = EXCLUDED.revoked_by, revoke_reason = EXCLUDED.revoke_reason)
SELECT count(*) FROM hit;

-- Lần giao mang phiên bản còn hạn mới hơn thì quên lần thu hồi. $1 danh sách, $2 giá trị[],
-- $3 live_version[] cùng thứ tự; chỉ giá trị có live_version (mục 21.1 bước 5).
DELETE FROM ioc_source_revocation AS m USING unnest($2::text[], $3::timestamptz[]) AS i(value, version)
WHERE m.list_id = $1 AND m.value = i.value AND i.version > m.revoked_version;
```

Hệ quả:

- Phiên bản là `modified` lớn nhất trong mọi đối tượng cùng mang giá trị, nên hai đối tượng cùng giá trị bị thu hồi cùng lúc, và chỉ một phiên bản mới hơn **tất cả** mới làm nó sống lại. `modified` là giờ của nguồn, so với chính nó, không so với đồng hồ của EDR.
- Nguồn đưa lại phiên bản cũ hay đúng phiên bản đã thu hồi: vẫn là đã thu hồi, kể cả khi giá trị từng bị bỏ khỏi danh sách rồi quay lại.
- Thu hồi đúng lúc một lần giao đang ghi: hai giao dịch xếp hàng ở khoá luật; chạy trước hay sau thì kết quả cuối đều là đã thu hồi. Riêng lần giao mang phiên bản mới hơn mà chạy sau thì giá trị sống lại, đúng Q10, như khi nguồn phát hành bản đó một phút sau.
- Thu hồi ở danh sách nguồn mà danh sách khác còn giá trị thì giá trị vẫn được đối chiếu và vẫn sinh cảnh báo; mức độ và tên danh sách của cảnh báo lấy từ các danh sách còn lại.
- Nguồn phát hành phiên bản mới nhưng đã hết hạn thì giá trị vẫn là đã thu hồi.
- Trí nhớ chỉ ghi ở lần thu hồi thật sự đánh dấu dòng của nguồn. Dòng đã thu hồi từ trước mà bị thu hồi lần nữa ở phạm vi mọi danh sách thì giữ phiên bản của lần đầu, nên phiên bản mới hơn lần đầu vẫn làm nó sống lại.
- Danh sách tệp giữ nguyên quy tắc cũ: lần nhập sau có lại giá trị thì sống lại.

## 24. Trạng thái của một dòng trong danh sách của nguồn

Bốn tình trạng xem được vẫn là của mục 7 (đang hiệu lực, hết hạn, thu hồi, loại trừ). Bảng này nói ai chuyển.

| Từ | Sang | Ai, giao dịch nào | Thắng khi tranh |
| --- | --- | --- | --- |
| Chưa có | Đang hiệu lực, hoặc đã thu hồi nếu có trí nhớ | Lần giao | Xếp hàng ở khoá luật |
| Đang hiệu lực | Đã thu hồi | `RevokeIoc` | Thu hồi giữ nguyên qua mọi lần giao cùng phiên bản |
| Đã thu hồi | Đang hiệu lực | Lần giao có phiên bản mới hơn | — |
| Bất kỳ | Bị loại trừ, rồi ngược lại | `AddIocExclusion`, `RemoveIocExclusion` | Loại trừ thắng mọi danh sách |
| Đang hiệu lực | Hết hạn | Thời gian; lần giao đổi hạn | — |
| Bất kỳ | Không còn dòng | Lần giao (nguồn bỏ, hoặc trần cắt); xoá nguồn; lượt dọn 30 ngày | Lần giao bị giữ lại thì không xoá |

## 25. Hợp đồng, quyền và kiểm toán

### 25.1 Phần thêm vào `detection_engine.proto`

Thêm vào khối Protobuf của [06.16 mục 10](16-detection-engine-va-luat.md#10-hợp-đồng-grpc-quyền-và-kiểm-toán) cùng commit sửa `proto/`: ticket 20 (định dạng tệp, số bỏ qua), ticket 22 (hai RPC của nguồn, `source_id`), ticket 24 (`RevokeIocRequest.list_id`, `IocEntry.source_id`). Chỉ thêm trường và RPC, nên `buf breaking` qua.

```proto
// Thêm vào service DetectionEngineService. Hai RPC đầu chỉ nhận danh tính integration-service.

  // ApplySourceIocList thay nội dung danh sách của một nguồn IoC bằng trọn nội dung được giao
  // (06.17 mục 21). Lỗi: INVALID_ARGUMENT (thiếu đầu stream, số giá trị không khớp, giá trị sai
  // dạng, quá 100.000); FAILED_PRECONDITION (IOC_SOURCE_DELETED, IOC_LIST_NAME_TAKEN);
  // UNAVAILABLE (IOC_NOT_READY) khi chưa có luật Đối chiếu IoC hoặc không ghi được. Lỗi nào thì
  // danh sách giữ nguyên. Bản bị chốt giữ (mục 21.3) không phải lỗi: OK với held = true.
  rpc ApplySourceIocList(stream ApplySourceIocListRequest) returns (ApplySourceIocListResponse);
  // DeleteSourceIocList xoá danh sách của một nguồn và không cho tạo lại. Gọi lại vẫn OK; không
  // còn gì để xoá thì không ghi kiểm toán, không đổi change_seq.
  // Lỗi: INVALID_ARGUMENT khi source_id không phải UUID; UNAVAILABLE khi không ghi được.
  rpc DeleteSourceIocList(DeleteSourceIocListRequest) returns (DeleteSourceIocListResponse);

// Một thông điệp của stream giao: đúng một header ở đầu, rồi các khối giá trị.
message ApplySourceIocListRequest {
  oneof part {
    SourceIocHeader header = 1; // Thông điệp đầu tiên.
    SourceIocChunk chunk = 2; // Mỗi khối tối đa 2.000 giá trị, để thông điệp dưới 4 MiB.
  }
}

message SourceIocHeader {
  string source_id = 1; // UUID do Integration Service sinh; khoá của danh sách.
  string source_name = 2; // 1 đến 100 ký tự, thành tên danh sách.
  uint32 max_iocs = 3; // Trần của nguồn, 1 đến 40.000.
  uint32 value_count = 4; // Tổng số giá trị các khối sẽ mang; lệch thì từ chối cả lần giao.
  // accept_removal_up_to: 0 ở lần giao thường. Khi Administrator xác nhận bản đang chờ, là số giá
  // trị sẽ mất mà người đó đã thấy.
  uint32 accept_removal_up_to = 5;
  // actor: Administrator đã xác nhận, ghi vào kiểm toán; vắng với lần giao tự động.
  edr.internal.agentmanagement.v1.AdminActor actor = 6;
  string request_id = 7; // Nối kiểm toán với lượt HTTP; ID của lượt kéo khi tự động.
  // restore_only: lượt giao lại lúc khởi động và hằng ngày. Chỉ thêm và gia hạn, không gỡ, không
  // thả cờ giữ (mục 21.2). Sai ở lượt giao sau một lượt kéo và ở lượt xác nhận.
  bool restore_only = 8;
}

// Một khối giá trị của stream giao.
message SourceIocChunk {
  repeated SourceIoc values = 1; // 1 đến 2.000 giá trị.
}

// Một giá trị nguồn đang có.
message SourceIoc {
  string value = 1; // Đã chuẩn hoá bằng internal/iocread, không trùng trong một lần giao.
  string kind = 2; // sha256, sha1, md5 hoặc ip.
  int32 severity_id = 3; // 2 đến 5, theo mức của nguồn cho loại này.
  string description = 4; // Tối đa 500 ký tự.
  google.protobuf.Timestamp expires_at = 5; // Có thể đã qua: nghĩa là nguồn còn nhắc tới nhưng hết hạn.
  google.protobuf.Timestamp source_version = 6; // modified lớn nhất của các đối tượng mang giá trị.
  // live_version: như trên nhưng chỉ tính đối tượng còn hạn; vắng khi giá trị đã hết hạn.
  google.protobuf.Timestamp live_version = 7;
}

// Kết quả một lần giao; bản giữ lại cũng trả ở đây.
message ApplySourceIocListResponse {
  bool held = 1; // true: danh sách đang bị chốt giữ (mục 21.3), lần giao này không gỡ gì.
  uint32 current = 2; // Số giá trị đang được đối chiếu trước lần giao.
  uint32 would_remove = 3; // Trong số đó, số mà bản được giao bỏ hay rút hạn (mục 21.3).
  uint32 in_list = 4; // Số dòng chưa hết hạn của danh sách sau lần giao.
  uint32 added = 5; // Số dòng mới.
  uint32 removed = 6; // Số dòng đã gỡ; 0 khi giữ lại.
  uint32 dropped = 7; // Bị bỏ vì trần.
  string scan_id = 8; // Việc đối chiếu lùi; rỗng khi không có giá trị mới.
}

// Xoá danh sách của một nguồn.
message DeleteSourceIocListRequest {
  string source_id = 1; // UUID của nguồn.
  edr.internal.agentmanagement.v1.AdminActor actor = 2; // Vắng khi là lượt xoá lại (06.22 mục 39.6).
  string request_id = 3; // Nối kiểm toán với lượt HTTP; ID của lượt xoá lại khi tự động.
}

// Kết quả xoá.
message DeleteSourceIocListResponse {
  uint32 removed = 1; // Số dòng đã xoá; 0 khi danh sách không còn.
}
```

Thêm trường vào message đã có:

| Message | Trường thêm |
| --- | --- |
| `ImportIocListRequest` | `IocFileFormat format = 8;` |
| `ImportIocListResponse` | `repeated IocFileError skipped_examples = 7;` (tối đa 100) |
| `IocImportSummary` | `int32 indicators = 10; int32 other_objects = 11; repeated IocSkipCount skipped = 12;` |
| `RevokeIocRequest` | `string list_id = 5;` |
| `IocEntry` | `string source_id = 14;` |
| `IocList` | `string source_id = 13;` |

```proto
// Định dạng tệp nhập. Bản cũ không gửi trường này, tức CSV.
enum IocFileFormat {
  IOC_FILE_FORMAT_UNSPECIFIED = 0; // CSV.
  IOC_FILE_FORMAT_STIX = 1; // Bundle STIX 2.1.
}

// Số bỏ qua của một lý do ở mục 18.2.
message IocSkipCount {
  string code = 1; // Mã lý do ở mục 18.2.
  uint32 count = 2; // Số chỉ dấu hay giá trị bị bỏ vì lý do đó.
}
```

### 25.2 REST

| Tuyến | Thay đổi |
| --- | --- |
| `POST /ioc/imports?list=&file=&revision=&dry_run=&format=` | `format` là `csv` (mặc định) hoặc `stix`. Thân là tệp, `Content-Type` là `text/csv` với CSV và `application/json` với STIX; lệch thì 400. Phản hồi thêm `indicators`, `other_objects`, `skipped`, `skipped_examples` |
| `POST /ioc/revoke` | Thân thêm `list_id` (tuỳ chọn); không phải UUID thì 400, danh sách không còn thì 404 `IOC_LIST_NOT_FOUND` |
| `GET /ioc/lists`, `GET /ioc/entries` | Mỗi danh sách, mỗi dòng thêm `source_id` (rỗng với danh sách tệp) |

Lỗi mới: 409 `IOC_LIST_FROM_SOURCE`, 429 `IOC_IMPORT_BUSY`.

### 25.3 Quyền và kiểm toán

Không có hành động mới: nhập STIX là `ioc.write` (Administrator, SOC Analyst), xem là `ioc.read`. `ApplySourceIocList` và `DeleteSourceIocList` không đi qua API Gateway; chỉ danh tính mTLS `integration-service` gọi được, và integration-service không gọi được RPC nào khác của Detection engine.

Kiểm toán của Detection engine: `ioc.import` (thêm định dạng và số bỏ qua), `ioc.source_apply` (chỉ khi có thay đổi: số thêm, gỡ, bỏ vì trần, giữ lại; người thực hiện là `system`/`integration-service`, hoặc Administrator đã xác nhận), `ioc.source_delete`.

## 26. Trang IoC

| Trạng thái | Trang hiện |
| --- | --- |
| Danh sách của nguồn | Nhãn "Nguồn TAXII" và liên kết sang trang Tích hợp. Không có trong ô "Nhập vào danh sách", không có nút Xoá danh sách |
| Ô chọn tệp | Nhận `.csv` và `.json`; đuôi quyết định `format`. Dòng trợ giúp nêu trần của từng loại |
| Kiểm một tệp STIX | "Nhận 1.180 giá trị từ 1.201 chỉ dấu. Bỏ 14 chỉ dấu: 9 có thêm điều kiện, 5 đã bị thu hồi. Bỏ 7 giá trị: 7 là IP nội bộ." rồi bảng ví dụ, rồi nút Nhập |
| Thu hồi ở dòng của nguồn | Hộp thoại nói "chỉ thu hồi ở danh sách CERT-A, tới khi nguồn phát hành bản mới hơn" và "Giá trị còn hiệu lực ở: Chiến dịch X. Không bao giờ muốn đối chiếu nó thì chọn Loại trừ." Không danh sách nào khác có, hay chưa đọc được, thì nói đúng như vậy; chưa đọc được vẫn thu hồi được |
| Dòng của nguồn đã bị thu hồi | Nút là **Loại trừ**; hộp thoại nói đã thu hồi ở danh sách đó, giá trị còn hiệu lực ở đâu, và chỉ mời Loại trừ: thu hồi ở đây chỉ nhắm chính dòng này |
| Thu hồi ở dòng của danh sách tệp, hay từ một cảnh báo | Hộp thoại nói "thu hồi ở mọi danh sách đang có nó" |
| Không có quyền ghi | Như cũ: không có ô nhập, không có nút |
| Lỗi tải, chưa có danh sách nào | Như cũ |

## 27. Hành vi khi lỗi

| Lỗi | Hành vi |
| --- | --- |
| PostgreSQL của Detection engine dừng giữa lần giao | Giao dịch không commit, danh sách cũ còn nguyên; Integration Service giao lại |
| Detection engine chết giữa stream | Chưa mở giao dịch, không ghi gì; giao lại |
| Mất phản hồi sau khi commit | Giao lại: không có thay đổi, trả cùng kết quả |
| Chưa chạy `seed` nên chưa có luật IoC | `IOC_NOT_READY`; nguồn hiện lỗi, quá 24 giờ thì cảnh báo |
| Tên nguồn trùng tên một danh sách tệp | `IOC_LIST_NAME_TAKEN`; đổi tên nguồn hoặc danh sách |
| Luật "Đối chiếu IoC" đang tạm dừng | Vẫn nạp được, như nhập tệp (mục 9) |
| Tệp STIX dựng để ăn bộ nhớ | Trần ở mục 19 chặn trước khi dựng cấu trúc |
| Một đối tượng hỏng (NUL, năm ngoài khoảng) trong tệp hay trong nguồn | Đếm `BAD_OBJECT`; phần còn lại vẫn vào |
| Khôi phục PostgreSQL của Detection engine về bản cũ | Lần giao kế nạp lại danh sách nguồn. Thu hồi sau bản sao lưu bị mất như mọi thao tác khác. Nguồn đã xoá sau bản sao lưu: Integration Service gọi xoá lại trong một ngày (06.22 mục 39.6) |

## 28. Cấu hình, số đo, triển khai

Không biến môi trường mới ở Detection engine. Số đo thêm: `edr_ioc_retro_tasks` (số việc `ioc` đang chờ hay chạy), `edr_ioc_source_apply_seconds` (từ lúc mở tới lúc commit giao dịch giao). Thứ tự nâng cấp và đường lùi chung của Đợt 3 ở [06.22 mục 44](22-integration-service.md#44-nguồn-ioc-cấu-hình-số-đo-triển-khai).

## 29. Kiểm thử

| Seam | Kịch bản | Dấu hiệu đúng |
| --- | --- | --- |
| Unit + fuzz `internal/iocread` | Mỗi lý do ở mục 18.2; NUL trong `id`, năm 0000 và 10000; hai phiên bản cùng `id` mà bản mới đã thu hồi; bản thu hồi không có `pattern`; mẫu "và", "hoặc" hai tầng, `IN`, `/32`, khoá `sha256`; mẫu 65 KB, ngoặc 1.000 tầng; hai chỉ dấu chung `id` và `modified` mà khác mẫu; chú thích trong mẫu (Đ39, Đ50, Đ51) | Đúng mã; không panic, không quá trần bộ nhớ |
| Unit `planSourceApply` | Mất đúng nửa và quá nửa; rỗng; trần cắt không tính là mất; mọi giá trị giao lại với hạn đã qua, hạn còn 1 giờ, hạn không đổi mà sắp hết; `accept_removal_up_to` thấp hơn số mất; giao hai lần cùng một nội dung khác hẳn, rồi "Bỏ" và thêm dần: vẫn giữ; cả danh sách rút hạn còn 25 giờ: giữ; đang giữ: thêm dần rồi nguồn trả rỗng hay trả lại bản cũ, hạn hết dần, SOC loại trừ hay thu hồi: không gỡ giá trị đang đối chiếu nào khi chưa xác nhận; `restore_only` với bản chép cũ hơn: không gỡ, không rút hạn; thu hồi trong lúc giữ không sống lại ở lần giao cùng phiên bản; `restore_only` với bản chép bỏ quá nửa: đặt cờ giữ, lần giao thường kế tiếp không gỡ gì; thu hồi rồi phiên bản mới chỉ tới bằng `restore_only`: lần giao thường bỏ dấu thu hồi; nguồn đã cho hết hạn rồi giao lại bản chép cũ: không sống lại; đang giữ: thu hồi rồi nguồn phát hành bản mới đã hết hạn: vẫn thu hồi; `restore_only` không mang giá trị nào: không đổi gì, không bật cờ giữ; hai chỉ dấu cùng giá trị, chỉ dấu mới hơn được kết thúc, chỉ dấu cũ còn hạn: vẫn thu hồi; A 20.000, B trùng A 15.000, tay 15.000: A giữ đủ (Đ40, Đ54) | Đúng tập đích, tập xoá, `dropped` |
| Tích hợp Detection engine | Nhập tệp STIX: tệp 2.0, JSON hỏng, quá trần, không còn giá trị (Đ49) | Từ chối cả tệp đúng mã; CSV cũ không đổi |
| Tích hợp Detection engine | 37.000 giá trị giao, 9.000 nhập tay; thêm nguồn thứ hai và thứ ba | Giữ 20.000 mới nhất, `dropped` = 17.000; nhập tay vẫn được; tổng nguồn ≤ 40.000 |
| Tích hợp Detection engine | Thu hồi, giao lại cùng phiên bản, phiên bản cũ, bỏ rồi đưa lại, phiên bản mới; hai đối tượng cùng giá trị; thu hồi song song lần giao (Đ53) | Theo mục 23 |
| Tích hợp Detection engine | Ba lần giao liên tiếp khi việc lùi đầu đang chạy; khoảng trống của luật khác đang chờ (Đ52) | Tối đa hai việc `ioc`; sự kiện 6 ngày trước ra cảnh báo cho giá trị của lần giao thứ ba; luật khác vẫn tiến |
| Tích hợp Detection engine | Giao 20.000 giá trị trong lúc sự kiện mới đang tới | Không sự kiện nào bị sót; độ trễ đối chiếu trong ngưỡng 10 giây của Phase 3 |
| Tích hợp vòng kéo | Bản chép đầy trần: nguồn chỉ thêm; nguồn gỡ giá trị đang ở danh sách; nguồn thay hết bằng giá trị mang giờ mới | Chỉ ca đầu không bị giữ (mục 21.3) |
| Tích hợp Detection engine và API Gateway | Nhập tệp STIX 16 MiB qua cổng HTTPS | Không quá hạn gọi; không tuyến nào khác đổi hạn |
| Tích hợp Detection engine | Đối tượng có NUL hay năm 0000 lẫn trong một lần nhập; `ioc-source delete` trên danh sách mồ côi; `DeleteSourceIocList` lần hai | Phần còn lại vào; xoá có kiểm toán và không tạo lại được; lần hai không ghi gì |
| Tích hợp Detection engine | Gọi `ApplySourceIocList` bằng danh tính `apigateway`; integration-service gọi `ImportIocList` | `PERMISSION_DENIED` |
| Lỗi mục 27 | Dừng PostgreSQL giữa giao dịch giao; cắt stream; giao lại sau khi mất phản hồi; khôi phục database; chưa chạy `seed`; tên nguồn trùng danh sách tệp; luật đang tạm dừng | Theo bảng mục 27: danh sách cũ còn nguyên, lần sau tự lành |

## 30. Tài liệu sửa sau khi duyệt và thứ tự làm

| Tài liệu | Sửa gì |
| --- | --- |
| Mục 3.4, 7, 8 của LLD này | Trỏ sang mục 21–26 |
| [06.16](16-detection-engine-va-luat.md) mục 6.1, 7, 10 | Điều kiện nhận việc `ioc`, gộp việc đối chiếu lùi, khối Protobuf |
| [ADR 0001](../adr/0001-mot-go-module-ranh-gioi-container-do-linter-ep.md) | Thêm thư viện `internal/iocread` |
| [GLOSSARY](../../GLOSSARY.md) | "Thu hồi IoC" theo Đ53 |

Thứ tự làm: ticket 20 (mục 18, 19, phần tệp của 25), ticket 22 (mục 20, 21 gồm lệnh ở 21.7, 22), ticket 24 (mục 23), ticket 25 (mục 21.4). Phần phía Integration Service ở 06.22 mục 46.

## 31. Việc còn mở

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Đã chốt** (tự duyệt, 28/12/2026): các điểm duyệt ở mục 16.2, trừ Đ53 (việc mở 3) | Mục 16.2 | Người viết LLD, sau review độc lập | Trước ticket 20 |
| 2 | **Danh sách đầy và đang chờ xác nhận thì IoC mới không vào.** Cho tạm vượt trần của nguồn (vẫn dưới tổng 40.000) thì không mất, nhưng khác Q24. **Đã đưa vào bản nháp, chưa chốt**: giữ trần. | Q24, Q25 | Người dùng | Khi duyệt LLD |
| 3 | **Đã chốt** (người dùng, 29/12/2026): theo Đ53, thu hồi ở dòng của danh sách nguồn chỉ ở danh sách đó. **Đ53 đổi một phần Đ5 đã chốt** (thu hồi mọi danh sách) theo tiêu chí của ticket 24. | Đ5, ticket 24 | Người dùng | Trước ticket 24 |
| 4 | Tổng trần hết thì nguồn mới không nhận được giá trị nào; chỉ trang Tích hợp nói, không có cảnh báo hệ thống | Mục 21.4 | Người dùng | Khi có nguồn thật |
| 5 | **Đã chốt** (người dùng, 29/12/2026): đúng khuôn hai vế của MISP tính là một IP (mục 18.3). Câu hỏi khi còn mở: **IP từ MISP bị bỏ hết.** `misp-stix` xuất `ip-src`, `ip-dst` thành `[network-traffic:dst_ref.type = 'ipv4-addr' AND network-traffic:dst_ref.value = '…']` (đọc `misp_to_stix2.py`, 28/12/2026), và mẫu này bị bỏ vì có thêm điều kiện. Đề xuất: nhận riêng đúng khuôn hai vế này là một IP; kèm cổng hay điều kiện khác vẫn bỏ. Câu trên sai một chỗ: `ip-src` xuất thành `src_ref`, không phải `dst_ref`; cả hai được nhận. | Q26 | Người dùng | Trước ticket 27 |
| 6 | **Máy quá tải thì IoC đang có khớp trễ hơn 10 giây trong lúc giao nguồn lớn.** Giao dịch giao giữ khoá của luật IoC, nên trễ đối chiếu IoC xấp xỉ thời gian giao dịch đó cộng một vòng. Đo khi giao 20.000 giá trị trên máy 20 nhân dùng chung với test của việc khác: ba lượt tải dưới 30, giao mất 1,3 tới 2,4 giây và sự kiện mới trễ nhiều nhất 3,7 giây; năm lượt tải 30 tới 80, giao mất tới 9,7 giây và ba lượt vượt ngưỡng (IoC nhập tay tới 12,3 giây, luật SOC tới 12,1 giây). Đề xuất: giữ nguyên, đo lại trên lab ở ticket 27 rồi mới quyết có chia nhỏ giao dịch giao hay không. **Đề xuất của người viết, chưa chốt.** | Mục 21.1, 29; ticket 25 | Người dùng | Sau số đo của ticket 27 |

## 32. Kiểm tra bản nháp

Ghi ở [06.22 mục 48](22-integration-service.md#48-nguồn-ioc-kiểm-tra-bản-nháp), chạy chung cho cả hai phần.
