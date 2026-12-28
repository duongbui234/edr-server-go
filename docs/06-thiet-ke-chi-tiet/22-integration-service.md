# 06.22 · Integration Service: kết nối ra ngoài và gửi SIEM

| Thuộc tính | Giá trị |
| --- | --- |
| Trạng thái | Đã duyệt (tự duyệt, 28/12/2026), Đợt 1 của Phase 5. Đã có mã: hàm dựng CEF (ticket 02); khung dịch vụ, database, tình trạng "chưa khai" và trang Tích hợp (ticket 03); cấu hình SIEM, bản thử và bộ nhận lab (ticket 04); từ chối sai chứng chỉ và chặn đường vào EDR (ticket 05); luồng gửi cảnh báo và công tắc Bật (ticket 06); đóng sạch theo nhịp, gửi lại khi đứt, nhận ra topic đổi và `lab-siem` (ticket 07); khoảng chưa gửi khi tắt và gửi lại bằng tay (ticket 08); biết SIEM đang hỏng và cảnh báo hệ thống (ticket 09); bài nghiệm thu của Đợt 1 trên lab, chờ CI chạy (ticket 10). **Phần email (mục 19–32, Đợt 2) là bản nháp, đã review độc lập một lượt và sửa theo, chưa review lại, chưa duyệt.** |
| HLD cha | [04.3](../03-kien-truc-backend.md) v1.18, mục 8.1, 9.10 bước 14, 11.7, 12 |
| Căn cứ | [Spec Phase 5](../../.scratch/phase-5-siem-email-tip/spec.md), [ADR 0017](../adr/0017-gui-siem-bang-go-trong-integration-service.md), [kế hoạch, quyết định Q1–Q40 của Phase 5](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5) |
| Ticket | [01–10](../../.scratch/phase-5-siem-email-tip/issues/01-lld-integration-service-va-siem.md), [11–18](../../.scratch/phase-5-siem-email-tip/issues/11-lld-email.md) (email) |

**Thay đổi 28/12/2026** Bản đầu, cho Đợt 1 của Phase 5 (ticket 01). (1) **Đã chốt** (tự duyệt, 28/12/2026): mười hai điểm ở mục 1.2, sau ba vòng review độc lập (mục 18). Sửa theo: [danh mục](README.md), 04.3 v1.19 (mục 11.7, 12.1, 18), ADR 0017, 06.23 mục 1.2, ticket 04, 05, 07, 08, 09. Chưa sửa theo: 04.3 mục 8.1 và 12.2 (khi có mã), 06.19, `AGENTS.md`, `.golangci.yml`, `scripts/proto-sync.sh`, sửa cùng mã của ticket 02, 03, 09 và 10.

**Thay đổi 28/12/2026** Ticket 02: viết mã hàm dựng CEF (tự duyệt, 28/12/2026). (1) `cn1` đếm **bản cài** khác nhau: bản tin và hồ sơ cảnh báo không mang ID Máy, nên một Máy được cài lại giữa cửa sổ được đếm hai lần. Sửa theo: mục 7.2. (2) Số cũ "dưới 3.000 byte" sai: `fileHash` và `src`/`c6a2` không có độ dài cố định. Hàm cắt mỗi giá trị theo trần hợp đồng trước khi ghép; dòng dài nhất còn lại dưới 7.000 byte, trần 8.000 giữ nguyên. Sửa theo: mục 7.3. (3) 06.19 mục 7 đã sửa cùng mã, giải quyết phần của ticket 02 trong dòng trên. Sửa theo: 06.19 mục 7, 8. Chưa sửa theo: không có phần nào mới.

**Thay đổi 28/12/2026** Theo ticket 03, khung Integration Service và trang Tích hợp. (1) **Đã chốt** (tự duyệt, 28/12/2026): `GET /api/v1/integrations` đặt `SiemStatus` trong khoá `siem`, để Đợt 2 và 3 thêm kết nối khác mà không đổi phần đang có. Sửa theo: mục 9.2. (2) Khung chưa có phần ghi: `GetOverview` chỉ trả `NOT_CONFIGURED`; nếu đã có dòng `siem_config` mà bản này chưa dựng được tình trạng thì trả `UNIMPLEMENTED` thay vì báo chưa khai. Identity & Access mới có tuyến đọc, hai tuyến ghi thêm cùng ticket của chúng. Chưa có số đo `edr_integration_*`, chưa gửi lên topic `audit` nên chưa có ACL ghi topic đó, chưa có volume khoá và mạng `external`. Xong phần "Chưa sửa theo" của bản đầu: 04.3 mục 8.1 và 12.2, `.golangci.yml`, `scripts/proto-sync.sh`. Chưa sửa theo: 06.19, `AGENTS.md`, sửa cùng mã của ticket 02, 09 và 10.

**Thay đổi 28/12/2026** Theo ticket 04, khai SIEM và gửi bản thử (tự duyệt, 28/12/2026). (1) Chính sách địa chỉ mới có các dải cố định của mục 4.2. Mạng container EDR, máy chủ EDR, `EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS` và `POLICY_UNREADY` làm ở ticket 05; tới lúc đó Administrator còn gửi bản thử được vào địa chỉ nội bộ của EDR và đọc mã lỗi để dò cổng. Thiết kế ở mục 4.2 giữ nguyên. (2) `SaveSiemConfig` từ chối `enabled: true` (ô `enabled`, `NOT_SUPPORTED`) và Console chưa có công tắc Bật cho tới khi có luồng gửi (ticket 06); `GetOverview` trả `disabled` hoặc `secret_required` cho đích đã khai, các số liệu khác rỗng. Mục 11 giữ nguyên. (3) Ghi tên ô và mã lỗi ô; hạn chứng chỉ phía EDR so với dung sai 5 phút. Sửa theo: mục 9.1, 9.2. (4) Khoá riêng đã nằm trong message gRPC gửi đi thì API Gateway không sửa được nữa (`CODING_STANDARDS.md`), nên chỉ xoá thân yêu cầu; câu cũ ở mục 9.2 nói xoá cả hai. Ghi khuôn thân `GET` và `PUT …/siem`. Sửa theo: mục 9.2. (5) Lời lưu bị từ chối cũng được ghi kiểm toán; `test_result` thêm `written`. Sửa theo: mục 10. (6) Lab: mạng `external` không ra Internet, bộ nhận đòi chứng chỉ phía EDR, và `lab-smoke` kiểm bản thử. Sửa theo: mục 13, 14, 18. Chưa sửa theo: 06.19, `AGENTS.md`, sửa cùng mã của ticket 02, 09 và 10.

**Thay đổi 28/12/2026** Theo ticket 05, từ chối kết nối sai chứng chỉ hoặc đi vào EDR (tự duyệt, 28/12/2026). Chính sách địa chỉ đã đủ mục 4.2, xong phần mà dòng của ticket 04 ghi "làm ở ticket 05". (1) Không có vòng thử lại chạy nền: chưa nhận ra mạng EDR thì thử lại trước mỗi lần nối, nhận ra rồi thì giữ tới khi khởi động lại. Sửa theo: mục 4.2. (2) Gateway mặc định đọc từ bảng định tuyến trong `/proc/net`; các dải của EDR áp cả cho IPv4 lồng trong IPv6. Sửa theo: mục 4.2. (3) `EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS` không nhận IPv4 viết dạng IPv6; Compose ghép dải `ingress` vào trước giá trị của người vận hành; `EDR_API_GATEWAY_ORIGIN` rỗng thì bỏ qua, có mà không đọc được tên máy thì không khởi động. Sửa theo: mục 13. (4) `lab-smoke` kiểm đích bị chặn trên mạng Compose thật. Sửa theo: mục 13, 18. Chưa sửa theo: không có phần nào mới.

**Thay đổi 28/12/2026** Theo ticket 06, luồng gửi cảnh báo và công tắc Bật (tự duyệt, 28/12/2026). Thiết kế không đổi trừ (1) và (2); các mục còn lại ghi phần mục 6 chưa làm và hành vi tạm cho tới ticket làm nó. (1) Trước khi ghi một lô, luồng còn so vị trí trong database với vị trí đang đọc; khác thì bỏ lô và đọc lại từ database. Không so thì vị trí bị lùi (khôi phục PostgreSQL) làm lô đang cầm trông như phần đã bị xoá theo hạn, và các bản ghi ở giữa bị nhảy qua vĩnh viễn. Sửa theo: mục 6.2. (2) `SaveSiemConfig` nhận `enabled: true`; ô `enabled` và mã lỗi ô `NOT_SUPPORTED` không còn, giải quyết mục (2) của dòng trên. Sửa theo: mục 9.1. (3) **Chưa có đóng sạch theo nhịp, gửi lại khi đứt và `TCP_USER_TIMEOUT`** (mục 6.3, ticket 07). Vì vậy vị trí dời ngay khi ghi được: dòng còn trong bộ đệm lúc kết nối đứt, SIEM treo hay tiến trình chết là **mất**; SIEM nhận kết nối rồi ngừng đọc chỉ bị phát hiện khi bộ đệm đầy (hạn ghi 30 giây). Kết nối chỉ được đóng sạch khi tắt, đổi đích và dừng dịch vụ, và kết quả không đổi vị trí. `siem_sent` được ghi nhưng chưa ai đọc hay dọn, trừ lúc tắt và bật. Chưa sửa theo: mục 6.3 giữ nguyên, ticket 07. (4) **Topic bị cắt theo hạn:** đọc tiếp từ đầu topic, đếm `skipped_total{reason="expired"}` và ghi log lỗi; chưa có khoảng `lost` hay cảnh báo. **Topic bị tạo lại hay ngắn lại:** luồng ngừng đọc, ghi log lỗi và tình trạng thành "Không nối được" (không kèm mã lỗi) thay vì đặt lại vị trí; tắt rồi bật lại thì gửi tiếp, từ lúc bật. Chưa sửa theo: mục 6.2 giữ nguyên, ticket 07. (5) **Tắt chưa ghi khoảng chưa gửi** (ticket 08): bản tin lúc tắt không được gửi và không gửi lại được. Chưa có cảnh báo hệ thống `integration.siem_*`, `pending_messages`, `oldest_pending_at`, số đo `edr_integration_siem_pending_messages`, và `down_since` chỉ được xoá khi tắt (ticket 09). Trang Tích hợp chưa có số chờ, bản chờ cũ nhất và "từ lúc nào"; khi không nối được nó hiện giờ của lỗi gần nhất, và luôn ghi giờ cập nhật của số liệu thay vì chỉ khi cũ quá 1 phút. Chưa sửa theo: mục 11 và 13 giữ nguyên, ticket 09. (6) Lab: `provision.sh` đặt `LogAppendTime` cho `alert`; `lab-smoke` bật SIEM rồi kiểm dòng của cảnh báo KT-05 và của một cảnh báo hệ thống ở Filebeat, và dừng bộ nhận để kiểm Alert Management, Console vẫn chạy rồi dòng tới sau. Ca "trong 5 giây (p95)" và `lab-siem` chưa làm (ticket 10). Sửa theo: mục 18.

**Thay đổi 28/12/2026** Theo ticket 07, SIEM hỏng rồi chạy lại không sót dòng (tự duyệt, 28/12/2026). (1) Đã làm mục 6.3 (đóng sạch theo nhịp, cửa sổ chưa xác nhận, gửi lại khi đứt, `TCP_USER_TIMEOUT` 30 giây) và phần nhận ra topic đổi của mục 6.2, giải quyết (3) và (4) của dòng ticket 06. (2) Đóng sạch còn đòi mọi byte đã gửi được ACK: hàng đợi gửi của TCP rỗng (`SIOCOUTQ`) và socket không có lỗi (`SO_ERROR`), chờ trong cùng hạn 30 giây. Máy chủ đóng chiều ghi của nó trước khi đọc hết vẫn cho EDR thấy EOF và FIN trong khi dữ liệu còn nằm trong hàng đợi. Ngoài Linux không có phần này. Bản thử cũng theo. Sửa theo: mục 6.3. (3) Phiên bắt đầu từ `min(from_offset)` của **mọi** dòng `siem_sent` còn lại của luồng chính, không lọc `written_at` theo giờ đứt: câu dọn lúc đóng sạch đã giữ đúng cửa sổ, còn giờ đứt thì tiến trình chết không ghi lại được. Gửi lại nhiều hơn hoặc bằng. Sửa theo: mục 6.2. (4) Nối hỏng cũng bỏ chỗ đọc và tính lại từ database, thay cho "lô đang cầm giữ nguyên": SIEM chết ngay sau một lần đóng sạch mang theo phần còn trong bộ nhớ của nó, và lần nối hỏng có thể là dấu hiệu duy nhất. Đóng sạch được cũng đếm giãn lại từ đầu. Sửa theo: mục 6.2, 6.3. (5) Topic: luồng gửi kiểm mỗi 5 giây kể cả khi chưa nối được SIEM. Topic tạo lại thì ngoài việc đặt vị trí 0 còn ghi khoảng `lost` và cảnh báo (phần của topic cũ chưa xử lý); topic ngắn lại cũng ghi khoảng `lost`; topic cắt mà phần bị cắt chỉ gồm dòng đã xác nhận thì không khoảng, không cảnh báo; partition mới bắt đầu ở 0; cần đặt lại khi đang nối thì đóng sạch trước. Cảnh báo nằm trong `alert_outbox` tới ticket 09. Sửa theo: mục 6.2. (6) Khi dịch vụ dừng, ngân sách của luồng gửi chia bốn: ghi nốt dòng đang ghi, commit, đóng sạch, ghi nhận lần đóng. Sửa theo: mục 6.3. (7) `lab-siem`: bản tin dựng từ bản mẫu của hợp đồng, ghi bằng `rpk` với danh tính `detection-engine`. Ca giết `pause` bộ nhận trước khi ghi, để chắc chắn có dòng đã ghi mà chưa được đọc, rồi giết cả bộ nhận lẫn service. Sửa theo: mục 13, 14, 18, `AGENTS.md`. Chưa sửa theo: `down_since` chỉ được xoá khi tắt cho tới ticket 09, nên hai ca của mục 14 đòi "`down_since` được xoá" mới kiểm được phần nhịp và ID; khoảng `lost` chưa hiện trên trang Tích hợp (ticket 08); tắt khi còn dòng chưa xác nhận vẫn làm mất các dòng đó cho tới ticket 08 (mục 6.1).

**Thay đổi 28/12/2026** Theo review độc lập phần gửi của ticket 06 và 07, đứt lặp lại không còn chặn cảnh báo mới (tự duyệt, 28/12/2026). (1) Cửa sổ 5 phút của một dòng tính từ lần gửi mà nó được xác nhận: gửi lại một dòng đã xác nhận không ghi lại vào `siem_sent`. Trước đó mỗi lần gửi lại đều bắt đầu lại cửa sổ, nên đứt dày hơn 5 phút một lần làm điểm gửi lại đứng yên và cảnh báo mới không tới được SIEM (tái hiện bằng test). Chạm Q15, xem việc mở 5. Cùng câu ghi áp cho lần gửi lại bằng tay: đoạn gửi lại dài hơn khoảng giữa hai lần đứt thì trước đó nó có thể không xong (suy từ cùng câu ghi, chưa có test riêng). Sửa theo: mục 6.2, 6.3, 14, 17, ticket 07. (2) Còn lại: mọi kết nối đều đứt trước khi đóng sạch được thì điểm gửi lại vẫn không tiến. Sửa theo: mục 6.3.

**Thay đổi 28/12/2026** Theo ticket 08, tắt, bật lại và gửi lại một khoảng (tự duyệt, 28/12/2026). Đã làm mục 6.4 và phần khoảng chưa gửi của mục 6.1; giải quyết (5) của dòng ticket 06, và hai phần "Chưa sửa theo" của dòng ticket 07 về khoảng `lost` chưa hiện trên trang và dòng chưa xác nhận bị mất khi tắt. (1) Lần đóng sạch lúc tắt chỉ được tính khi phiên đã ghi lại hết phần phải gửi lại; đang gửi dở mà đóng được thì vẫn tính mọi dòng còn giữ. Sửa theo: mục 6.1. (2) Topic bị tạo lại trong lúc tắt: khoảng đang mở thành `lost`, và bản của topic mới có trước lúc bật thành một khoảng gửi lại được. Khoảng này không sinh cảnh báo hệ thống. Sửa theo: mục 6.1. (3) Theo giờ, lúc tạo mà topic đã xoá hết bản cũ hơn `from` thì đầu khoảng có thể thiếu: cột `truncated`, gửi phần còn lại rồi `failed` với `RANGE_EXPIRED`. Phép xét này đoán dè dặt: topic thưa gần hạn 7 ngày có thể báo hỏng dù không thiếu bản nào. `next_offsets` thành `NOT NULL`. Sửa theo: mục 5, 6.4. (4) Gửi lại một khoảng mà topic không còn bản nào của nó thì khoảng thành `lost`. Khoảng mới hết hạn một phần vẫn giữ nút "Gửi lại" và mỗi lần bấm đều hỏng; gửi lại theo giờ lấy được phần còn. Sửa theo: mục 6.4. (5) Reason `SIEM_RESEND_NOT_FOUND` cho `NOT_FOUND`; khuôn lỗi REST của hai tuyến gửi lại; lời tạo hay huỷ bị từ chối không ghi kiểm toán ở service. Sửa theo: mục 9.1, 9.2, 10. (6) Trang Tích hợp: thêm câu cho khoảng đang mở, khoảng đã gửi lại và lần gửi lại đã kết thúc, form theo giờ, nút khoá khi SIEM tắt hay đang gửi lại. Sửa theo: mục 11. (7) `lab-smoke` tắt, bật lại và gửi lại đúng khoảng; ca của `lab-console` ở ticket 10. Sửa theo: mục 14, 18, 04.3 v1.24. Chưa sửa theo: không có phần nào mới; `down_since`, cảnh báo hệ thống, số chờ và việc dọn khoảng, lần gửi lại cũ (mục 5) vẫn là ticket 09.

**Thay đổi 28/12/2026** Theo review độc lập ticket 08, hai đường mất cảnh báo sau sự cố (tự duyệt, 28/12/2026). (1) Luồng gửi lại so `next_offsets` trong database với giá trị đang giữ; không so thì khôi phục PostgreSQL lúc đang gửi lại làm lần đó báo `done` khi SIEM còn thiếu (tái hiện: thiếu 300/2000). Sửa theo: mục 6.4, 14. (2) Cuối topic lúc bật thấp hơn chỗ khoảng bắt đầu thì không coi khoảng là rỗng: xử lý như topic tạo lại, và khoảng thay thế bắt đầu ở bản cũ nhất còn trên topic. Sửa theo: mục 6.1, 14.

**Thay đổi 28/12/2026** Theo ticket 09, biết SIEM đang hỏng (tự duyệt, 28/12/2026). Đã làm mục 8 cùng số chờ, `down_since` và việc dọn của mục 5, 9, 11; giải quyết các phần "Chưa sửa theo" về chúng ở dòng của ticket 06, 07, 08. Khác bản trước ở các điểm sau. (1) Không xếp `siem_unreachable` khi SIEM đã đóng sạch sau lần lỗi gần nhất và đang nối, dù chưa đủ 5 phút để xoá `down_since`: quy tắc cũ báo cả đợt hỏng 14 phút đã nối lại. Đứt lại trước đủ 5 phút thì vẫn là đợt cũ. Sửa theo: mục 8. (2) Vòng theo dõi không chỉ tin lời luồng gửi: nhịp cũ quá 2 phút, còn bản chờ mà 2 phút không ghi thêm dòng nào và vị trí không dời, hay không đọc được topic, liền 30 giây thì là hỏng. Mã mới `SENDER_STALLED`, `TOPIC_UNREADABLE`; cột mới `siem_status.fault`; có `fault` thì tình trạng không còn là "Đang gửi". Sửa theo: mục 4.3, 5, 6.1, 8, 9.2, 12. (3) Cảnh báo lên topic ở **mọi** bản, ngoài khoá gửi, gửi và xoá từng dòng, thay cho "chỉ bản giữ khoá, xoá cả lô": khoá kẹt thì cảnh báo về chỗ kẹt vẫn phải đi. Bản trùng được Alert Management loại theo ID. Sửa theo: mục 3, 6.1, 8. (4) `SiemStatus` thêm `down_since` và `stale`; trang Tích hợp thêm "Không rõ tình trạng", "Không gửi được", "Đã nối lại, chưa ổn định", ghi lỗi gần nhất cả khi đã khoẻ, và một câu khi 0 bản chờ mà còn dòng chưa được xác nhận. Sửa theo: mục 9.1, 9.2, 11. (5) Có bản chờ mà không đọc được thì `oldest_pending_at` không bao giờ rỗng: lấy mốc cũ nhất đang biết, ít nhất là từ lúc thấy. Sửa theo: mục 8. (6) Topic bị tạo lại trong lúc SIEM tắt **không** sinh cảnh báo Cao, theo câu "SIEM đang tắt thì không xét" của mục 8; phần của topic cũ là khoảng `lost` ở trang Tích hợp. Chốt điểm ticket 08 để ngỏ, mã của ticket 08 không đổi. (7) Số đo thêm `alerts_dropped_total` và `watch_runs_total`. Điều kiện xem chung của Alert Management tên là `globalAlert`. Migration `00001` (chưa có trên `main`) được sửa tại chỗ, nên database đã chạy bản cũ phải tạo lại. Sửa theo: mục 5, 8, 13. Sửa theo chung: mục 14, 17, 18, 06.19 mục 3.2 và 6.1, 04.3 v1.25, ticket 09. Chưa sửa theo: không có phần nào mới; ca `lab-console` vẫn ở ticket 10.

**Thay đổi 28/12/2026** Theo review độc lập ticket 09, ba đường SIEM hỏng mà không có cảnh báo, đều đã tái hiện bằng test (tự duyệt, 28/12/2026). (1) Phiên gửi hỏng rồi dựng lại mãi nay thành `SENDER_STALLED`, và phiên bị bỏ ghi "chưa nối". Sửa theo: mục 8, 14. (2) Vòng đưa cảnh báo bỏ client ghi khi lỗi, nên topic `alert` tạo lại không làm cảnh báo nằm mãi trong hàng. Sửa theo: mục 8, 14. (3) Đợt hỏng chỉ được xoá khi thêm 5 phút không lỗi, không kẹt; thay cho "chỉ `up_since` đủ 5 phút". `down_since` ở tương lai được kéo về giờ hiện tại. Sửa theo: mục 8, 14, 17. Chưa sửa theo: cảnh báo gộp theo ngày là việc mở 12.

**Thay đổi 28/12/2026** Theo ticket 10, nghiệm thu Đợt 1 (tự duyệt, 28/12/2026). Thiết kế không đổi. (1) Ngưỡng Q40 p95 ≤ 5 giây được đo ở `lab-siem`, ca 0: 600 bản tin rải đều, từ giờ trên topic tới lúc Filebeat đọc (`lab.read_at_ms`); bản cuối mang tiếng Việt, gạch đứng, dấu bằng, gạch chéo ngược và xuống dòng. Tên luật không chứa được xuống dòng (Detection engine và hợp đồng cảnh báo đều từ chối), nên xuống dòng chỉ thử ở giá trị tìm được. Sửa theo: mục 14. (2) Khôi phục PostgreSQL (mục 6.6) làm bằng `scripts/lab-restore.sh` với `EDR_RESTORE_SERVICE=integration-service`, `lab-smoke` chạy nó; khoá mã hoá bí mật không nằm trong database nên bản sao cũ vẫn mở được bí mật. Sửa theo: mục 6.6, 14. (3) Nâng cấp từ cuối Phase 4 và đường lùi của mục 13 có bài riêng `scripts/lab-upgrade-phase5-dot1.sh`. Cách nó bắt Identity & Access cũ gặp bản ghi kiểm toán của service: đưa consumer group về đầu topic `audit`. Sửa theo: mục 14. Chưa sửa theo: không.

**Thay đổi 28/12/2026** Theo lượt soát code cả Đợt 1 của ticket 10, bốn đường sai (tự duyệt, 28/12/2026). (1) Đóng sạch giữa lúc đang gửi lại không còn bỏ dòng đã xác nhận mà lượt gửi lại chưa tới; trước đó tắt đúng lúc ấy làm đoạn này không được gửi lại và không nằm trong khoảng nào. Sửa theo: mục 6.3, 14. (2) Bật lần đầu rồi tắt, bật lại trước khi luồng áp thì gửi từ lần bật đầu. Sửa theo: mục 6.1, 14. (3) Đồng hồ lùi sau một lần lỗi không còn làm SIEM đã chạy lại bị coi là chưa xác nhận. Sửa theo: mục 8, 14. (4) Dừng service: hai kết nối SIEM dừng cùng lúc; việc nhận ra mạng EDR dừng được và không giữ kết quả làm dở. Sửa theo: mục 4.2, 6.3, 14.

**Thay đổi 28/12/2026** Theo log của `lab-upgrade`, dừng service không còn làm mất việc ghi lần đóng sạch (tự duyệt, 28/12/2026). (1) Trước đó mỗi lần dừng lúc đang nối đều đóng luôn kết nối giữ khoá, nên dòng đã gửi nằm lại ở trạng thái chưa xác nhận tới lần đóng sạch sau. Không mất dòng. Sửa theo: mục 6.3, 14.

**Thay đổi 28/12/2026** Theo review độc lập bản nháp phần email, cấu hình tích hợp đòi phạm vi toàn bộ nhóm (tự duyệt, 28/12/2026). (1) **Đã chốt** (tự duyệt, 28/12/2026): `integrations.write` chỉ dùng được khi tài khoản có phạm vi toàn bộ, cùng luật `groups.write` ([LLD 9.3 Đ13](09-03-gui-xuong-agent.md#12-các-điểm-duyệt-cùng-lld), người dùng, 25/12/2026): SIEM nhận cảnh báo của mọi nhóm. Hiện mọi tài khoản đều có phạm vi toàn bộ trừ fixture của lab. Sửa theo: mục 10, 14, [06.23 mục 1.2](23-danh-tinh-va-quan-tri.md). (2) Vòng theo dõi không còn kéo lùi mốc hỏng mà luồng gửi vừa ghi trong lúc nó hỏi topic; lỗi có từ ticket 09, chỉ lệch vài mili giây. Sửa theo: mục 8.
**Thay đổi 28/12/2026** Ticket 11: thêm phần email vào cuối (mục 19–32), **bản nháp, chưa review, chưa duyệt**; mục 1–18 không đổi. (1) Đề xuất của người viết, chưa chốt: Đ20–Đ31 ở mục 19.2; Đ13–Đ19 ở [06.19 mục 16.2](19-alert-management.md#162-điểm-duyệt-của-phần-quy-tắc). Sửa theo: 06.19 mục 16–29. Chưa sửa theo: 04.3, 06.23 mục 1.2, README của thư mục, ticket 12–18 (chờ duyệt).

**Thay đổi 28/12/2026** Sửa phần email theo một lượt review độc lập, **bản nháp, chưa duyệt**; mục 1–18 không đổi. Đề xuất của người viết, chưa chốt: (1) Bỏ đóng băng: mỗi quy tắc một thư đang thử lại, nhớ ai đã nhận từng cảnh báo, `Message-ID` theo nội dung (Đ24). (2) Một goroutine giữ khoá gửi làm mọi việc ghi, lỗi kho thì bỏ phiên (Đ35). (3) Chờ 10 phút sau dấu chấm, tối đa 3 lượt không rõ (Đ34). (4) Bộ đếm quy tắc thay giờ, tuổi gửi kèm thay mốc hết hạn so hai đồng hồ (Đ32). (5) Bên gửi là nơi duy nhất quyết "đã có email"; dòng bỏ không chặn cặp (Đ33). (6) Cảnh báo hỏng vĩnh viễn bị từ chối riêng, lời gọi giới hạn 3 MiB. (7) Định nghĩa bộ lọc giá trị nhạy cảm; độ trễ tính từ lúc lên topic. Sửa theo: mục 19–32, [06.19](19-alert-management.md) mục 16–29. Chưa sửa theo: 04.3, 06.23, GLOSSARY, README của thư mục (mục 30).

Số Q trong tài liệu này là của Phase 5. Email (Đợt 2) và nguồn IoC (Đợt 3) sẽ thêm mục vào cuối tài liệu này; mục 4 (kết nối ra ngoài) dùng chung cho cả ba đợt.

## 1. Mục tiêu và ranh giới

Xong Đợt 1, người dùng làm được:

- Administrator khai SIEM ở trang **Tích hợp**, gửi một bản thử, rồi bật.
- Mỗi bản tin cảnh báo thành một dòng CEF ở SIEM sau vài giây.
- SIEM ngừng rồi chạy lại thì phần thiếu tự tới; Administrator gửi lại được một khoảng giờ trong 7 ngày.
- Mọi vai trò thấy kết nối đang thế nào; SIEM hỏng lâu thì có cảnh báo hệ thống.

**Phần dễ sai nhất** là không mất dòng khi giao thức không có xác nhận (mục 6), và không để tài khoản quản trị bị chiếm dùng service này dò kho nội bộ hay lấy bí mật (mục 4).

**Ngoài phạm vi:** email, nguồn IoC, tệp STIX; nhiều đích SIEM; lọc SIEM theo nhóm; gửi telemetry hay việc đổi trạng thái sang SIEM; proxy HTTP; LEEF. Không chứng minh được SIEM đã phân tích dòng nào: Console chỉ nói "đã gửi lên kết nối" (Q18).

### 1.1 Quyết định đã chốt

**Đã chốt** (người dùng, 27/12/2026). Bảng đầy đủ ở [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5).

| Q | Nội dung dùng ở đây | Mục |
| --- | --- | --- |
| 4 | Một container Integration Service viết bằng Go gửi SIEM, email và kéo IoC | 3 |
| 5 | Mỗi bản tin một dòng; chung `AlertID`; `cnt` là phần tăng thêm; có ID bản tin; không có trạng thái xử lý | 7 |
| 13 | Chỉ Administrator cấu hình; cả ba vai trò xem tình trạng; bí mật không xem lại được | 10 |
| 15, 16 | Nối lại thì gửi lại 5 phút trước lúc đứt; gửi lại tay một khoảng trong 7 ngày, giữ ID, có kiểm toán | 6 |
| 17 | Một đích; chỉ lọc theo mức độ tối thiểu | 5 |
| 18, 19 | Bản thử chỉ báo đã gửi kèm mã `EDR-TEST-…`; cảnh báo hệ thống khi hỏng quá 15 phút, mức Cao khi tồn quá 5 ngày | 8, 9 |
| 28, 29 | Bắt buộc TLS; nối được IP nội bộ; chặn loopback, link-local, mạng container EDR | 4 |
| 31, 32 | Dòng CEF có số Máy, tối đa 10 tên Máy, giá trị IoC, IP, tài khoản, đường dẫn, mã băm | 7 |
| 33 | Bật thì gửi từ lúc bật; phần lúc tắt không tự gửi; đổi địa chỉ thì phần đang chờ sang đích mới | 6 |
| 39 | Bí mật mã hoá bằng tệp khoá ngoài database; mất khoá thì nhập lại | 4.4 |
| 40 | Ngưỡng nghiệm thu lab | 14 |

### 1.2 Các điểm duyệt cùng LLD

**Đã chốt** (tự duyệt, 28/12/2026): cả mười hai điểm theo cột Đề xuất. Không điểm nào làm khác điều người dùng đã chốt. Đ2 gửi lại **nhiều hơn** mức Q15 đòi khi SIEM không xác nhận được, không bao giờ ít hơn.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ1 | Đổi địa chỉ, cổng hoặc CA thì phải nạp lại chứng chỉ và khoá phía EDR. SMTP và TAXII cũng vậy với mật khẩu và token (mục 4.4) | Người chiếm một tài khoản Administrator trỏ đích sang máy của họ và nhận được mật khẩu đã lưu |
| Đ2 | Một dòng chỉ được coi là xong khi SIEM đã đóng kết nối sạch sau dòng đó. EDR tự đóng và mở lại kết nối mỗi 45 giây, kể cả lúc rảnh; SIEM không đóng theo thì giãn dần tới 60 phút, SIEM tự ngắt sớm thì co lại tới 5 giây (mục 6.3). SIEM thấy khoảng 1.900 kết nối mới mỗi ngày | SIEM treo quá 5 phút rồi đứt thì mất các dòng nằm trong bộ đệm, không ai biết. SIEM hay bộ cân tải tự ngắt kết nối rảnh thì EDR gửi lại mãi |
| Đ3 | Dữ liệu không được ACK, cửa sổ nhận bằng 0, hoặc yêu cầu đóng không được đáp trong 30 giây thì coi là đứt. SIEM treo lúc ít cảnh báo được phát hiện trong khoảng 75 giây | Linux giữ một kết nối chết tới khoảng 15 phút |
| Đ4 | Dòng CEF tối đa 8.000 byte; vượt thì bỏ trường theo thứ tự ở mục 7.3. Số Máy và `AlertID` luôn còn | SIEM cắt cụt dòng ở giữa một trường |
| Đ5 | Số Máy và tên Máy ở dòng SIEM là của **bản tin** (phần mới, như `cnt`); ở tệp xuất là của **cả cảnh báo** trong phạm vi người xuất | Integration Service phải hỏi Alert Management cho mỗi bản tin, và Alert Management dừng thì SIEM dừng theo |
| Đ6 | Hai cảnh báo hệ thống (mục 8), mỗi loại gộp một cảnh báo một ngày; SIEM được coi là khoẻ lại sau 5 phút nối liền | SIEM chập chờn sinh một loạt cảnh báo |
| Đ7 | Gửi lại tay: mỗi lúc một lần, tối đa 500 dòng/giây, huỷ được, tự huỷ khi tắt SIEM | Gửi lại 7 ngày chiếm hết sức nhận của SIEM, cảnh báo mới bị chậm |
| Đ8 | Topic `alert` ghi **giờ broker nhận** (`LogAppendTime`) thay cho giờ của bên gửi | Chọn khoảng giờ gửi lại có thể sót bản tin ở hai đầu vì đồng hồ các bên gửi lệch nhau |
| Đ9 | Mạng EDR được nhận ra tự động (mục 4.2). IP LAN của máy chủ EDR nhận ra qua địa chỉ Web Console; địa chỉ khác của máy chủ thì khai thêm bằng biến | Phải khai tay dải mạng ở mọi nơi cài, khai thiếu là hở |
| Đ10 | Ba quyền giữ tên đề xuất ở 06.23: `integrations.read`, `integrations.write`, `email_rules.write` | Không có hậu quả ngoài việc đổi tên trước khi có mã |
| Đ11 | Khôi phục PostgreSQL của Integration Service thì SIEM nhận lại phần từ mốc sao lưu (trùng ID), nhiều nhất 7 ngày | Nhảy tới cuối topic thì mất cảnh báo chưa gửi lúc sao lưu |
| Đ12 | Bộ nhận lab là Filebeat bản đầy đủ (Elastic License 2.0, image khoảng 600 MB), ghim digest, chỉ dùng trong lab và CI | Bộ nhận tự viết thì kết quả phụ thuộc mã của ta, trái Q1 |

## 2. Ví dụ xuyên suốt

Ngày 27/12, giờ Việt Nam.

1. 09:00 `quantri` khai SIEM `siem.lab:6514`, nạp CA "Lab Org CA", mức tối thiểu Trung bình, lưu (đang tắt). 09:01 gửi bản thử, nhận mã `EDR-TEST-7K3Q9F2M` và tìm thấy ở SIEM. 09:02 bật.
2. 09:15:04 KT-05 chạy `certutil -urlcache`. 09:15:05 bản tin M1 (mức Cao, `AlertID` 7c0c…d7fe) lên topic `alert`. 09:15:06 SIEM có dòng `cs1=7c0c… externalId=M1 cnt=1 cs4=KT-05`.
3. 09:20 thêm 5 lần. Bản tin M2 thành dòng thứ hai cùng `AlertID`, `externalId=M2 cnt=5`.
4. Cứ 45 giây EDR đóng sạch rồi nối lại: M1 và M2 được xác nhận trong vòng một phút. Dòng đã xác nhận vẫn được nhớ đủ 5 phút để gửi lại nếu đứt (Q15).
5. 10:00:02 dòng cuối được ghi. SIEM treo: không đọc, không đóng. 10:00:30 tới nhịp đóng sạch, không thấy SIEM đóng lại trong 30 giây: 10:01:00 báo `PEER_NOT_CLOSING`, `down_since` là 10:01:00. Sẽ gửi lại mọi dòng chưa xác nhận và mọi dòng ghi từ 09:56:00.
6. 10:16:00 cảnh báo hệ thống "Không gửi được cảnh báo tới SIEM" (Trung bình). `an.ktv` (Read-only) mở trang Tích hợp: "Đang nối lại, lần gửi cuối 10:00:02, 37 bản tin chờ, bản cũ nhất 10:00:02".
7. 10:40 SIEM chạy lại. Lần nối kế tiếp (nhiều nhất 30 giây sau) gửi lại các dòng trên rồi 37 bản tin chờ.
8. 11:00 `quantri` tắt SIEM để bảo trì. 12:00 bật lại. Trang nêu "Chưa gửi: 11:00–12:00" kèm nút **Gửi lại**. Bấm nút: 14 bản tin của khoảng đó được gửi với đúng ID cũ, trong lúc cảnh báo mới vẫn đi ngay.

## 3. Thành phần và ranh giới mã

Container mới `integration-service`, một binary `edr-integration-service`, database `edr_integration_service`, role `integration_service_migration` và `integration_service_runtime`, danh tính mTLS và tài khoản SCRAM cùng tên `integration-service`, consumer group `edr-integration-service-siem-v1`.

| Gói | Việc |
| --- | --- |
| `cmd/edr-integration-service` | Lệnh `migrate` và chạy dịch vụ, như `cmd/edr-alert-management` |
| `internal/integrationservice` | gRPC, kho PostgreSQL, ghép các phần |
| `internal/integrationservice/outbound` | Nối TLS ra ngoài, chặn địa chỉ, mã lỗi (mục 4). Đợt 2, 3 dùng lại |
| `internal/integrationservice/siem` | Đóng khung syslog, luồng gửi, gửi lại, theo dõi sức khoẻ |
| `internal/platform/secretbox` | Mã hoá bằng tệp khoá, chuyển ra từ `internal/agentmanagement` (mục 4.4) |
| `internal/contract/alertcontract` | Thêm hàm dựng CEF (mục 7), chuyển ra từ `internal/alertmanagement`. Giải điểm (a) của spec: cả hai container được import `internal/contract` |
| `internal/contract/integrationservicecontract` | Đường dẫn REST, tên quyền, reason lỗi |

Trong tiến trình, gRPC, luồng gửi chính, luồng gửi lại, vòng theo dõi và vòng gửi outbox chạy ở goroutine riêng. Luồng gửi bị SIEM chặn thì gRPC vẫn trả lời; Đợt 2 và 3 thêm goroutine của mình, không đi qua luồng gửi SIEM.

Chỉ API Gateway gọi được gRPC của service. Đợt 1 service không gọi service nội bộ nào.

## 4. Kết nối ra ngoài

Dùng chung cho SIEM, SMTP và TAXII. Mọi kết nối ra ngoài đi qua `outbound.Dialer`; không chỗ nào gọi `net.Dial` hay `tls.Dial` trực tiếp.

### 4.1 TLS

| Thiết lập | Giá trị |
| --- | --- |
| Phiên bản tối thiểu | TLS 1.2 (RFC 5425 bắt buộc) |
| Kiểm chứng chỉ | Luôn kiểm chuỗi và tên máy. Không có tuỳ chọn bỏ kiểm, ở Console, API hay biến môi trường |
| CA tin cậy | Nạp CA nội bộ thì **chỉ** tin CA đó; không nạp thì dùng CA hệ thống của image |
| `ServerName` | Đúng `host` đã khai, kể cả khi là IP (khi đó chứng chỉ phải có IP SAN) |
| Chứng chỉ phía EDR | Nạp thì trình ra khi máy chủ hỏi |
| Sau bắt tay | Đọc thử 1 giây. Máy chủ TLS 1.3 từ chối chứng chỉ phía EDR bằng một cảnh báo TLS gửi sau bắt tay; không đọc thử thì lần ghi đầu vẫn "thành công" |

### 4.2 Địa chỉ bị chặn

Kiểm trên **địa chỉ IP thật ngay lúc nối**, trong `net.Dialer.Control`. Đây là một chỗ duy nhất: tên miền đổi IP sau lúc lưu vẫn bị chặn, tên miền trả nhiều IP thì chỉ thử IP được phép.

Địa chỉ IPv6 có vùng (`::1%lo`) lách được so dải: `netip.Prefix.Contains` trả false với địa chỉ có vùng. Vì vậy `host` chứa `%` bị từ chối lúc lưu, và `Control` từ chối (`ADDRESS_BLOCKED`) mọi địa chỉ không phân tích được hoặc có vùng.

| Nhóm | Dải |
| --- | --- |
| IPv4 cố định | `0.0.0.0/8`, `127.0.0.0/8`, `169.254.0.0/16`, `224.0.0.0/4`, `240.0.0.0/4` |
| IPv6 cố định | `::/128`, `::1/128`, `fe80::/10`, `ff00::/8`, `fd00:ec2::254/128` (metadata của máy ảo) |
| IPv4 lồng trong IPv6 | `::ffff:0:0/96`, `::/96`, `64:ff9b::/96`, `2002::/16`: lấy IPv4 bên trong rồi kiểm lại |
| Mạng container EDR | Mọi dải của card mạng mà trong đó có IP của PostgreSQL hoặc Redpanda |
| Máy chủ EDR | Địa chỉ `.1` của mỗi dải card mạng, gateway mặc định, địa chỉ của chính tiến trình, mọi IP mà host của `EDR_API_GATEWAY_ORIGIN` phân giải ra |
| Khai thêm | `EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS`; Compose đặt sẵn dải của mạng `ingress` |

Cách nhận ra mạng EDR: service phân giải host PostgreSQL và **từng** broker, đối chiếu với dải của từng card (`net.InterfaceAddrs`), lúc khởi động và, khi chưa được, lại trước mỗi lần nối ra ngoài (không có vòng chạy nền). Chỉ cần **một** kho chưa phân giải được, hoặc IP không nằm trong dải của card nào (trừ loopback, đã bị chặn sẵn), thì **từ chối mọi kết nối ra ngoài** với `POLICY_UNREADY`. Nhận ra được rồi thì giữ tới khi khởi động lại. Huỷ giữa lúc phân giải (dịch vụ đang dừng, lời gọi hết hạn) thì không giữ gì, lần sau làm lại, để phần chưa kịp phân giải không bị bỏ. Gateway mặc định đọc từ `/proc/net/route` và `/proc/net/ipv6_route`; không đọc được bảng IPv4 cũng là `POLICY_UNREADY`. Các dải của mạng EDR và máy chủ EDR áp cả cho IPv4 lồng trong IPv6. Host của `EDR_API_GATEWAY_ORIGIN` không phân giải được trong container thì bỏ qua phần đó và ghi log cảnh báo: tên miền nội bộ của Console thường không có trong DNS của Docker, chặn hết sẽ làm tích hợp không dùng được. Địa chỉ của máy chủ trên mạng Docker khác (ví dụ `172.17.0.1`) và IP LAN không tự nhận ra được (việc mở 2).

`outbound.Policy` là một interface nhận lúc dựng; test tiêm chính sách cho phép loopback để chạy máy chủ TLS trong tiến trình test. Không có biến môi trường nào nới được các dải cố định.

Lab: bộ nhận giả lập đứng ở mạng `external` riêng, không có PostgreSQL hay Redpanda, nên không rơi vào dải chặn nào. Không phải nới quy tắc (mục 13).

### 4.3 Mã lỗi kết nối

Console hiện câu tiếng Việt theo mã. Không hiện chuỗi lỗi gốc: nó có thể chứa địa chỉ hay tên trong chứng chỉ.

| Mã | Console ghi |
| --- | --- |
| `DNS_FAILED` | Không phân giải được tên máy |
| `ADDRESS_BLOCKED` | Địa chỉ bị chặn: loopback, link-local hoặc trỏ vào EDR Server |
| `POLICY_UNREADY` | Chưa nhận ra mạng nội bộ của EDR, chưa được nối ra ngoài |
| `CONNECT_FAILED` | Không nối được (bị từ chối hoặc quá hạn 10 giây) |
| `TLS_UNKNOWN_CA` | Chứng chỉ của máy chủ không do CA đã khai ký |
| `TLS_HOSTNAME_MISMATCH` | Chứng chỉ của máy chủ không khớp tên máy đã khai |
| `TLS_CERT_EXPIRED` | Chứng chỉ của máy chủ hết hạn hoặc chưa tới hạn |
| `TLS_CERT_INVALID` | Chứng chỉ của máy chủ không hợp lệ |
| `TLS_CLIENT_CERT_REQUIRED` | Máy chủ đòi chứng chỉ phía EDR |
| `TLS_CLIENT_CERT_REJECTED` | Máy chủ không chấp nhận chứng chỉ phía EDR |
| `TLS_HANDSHAKE_FAILED` | Bắt tay TLS thất bại |
| `CONNECTION_LOST` | Kết nối bị đứt |
| `PEER_NOT_CLOSING` | Máy chủ không đóng kết nối khi được yêu cầu, EDR sẽ gửi lại |
| `SECRET_UNREADABLE` | Không mở được khoá đã lưu, hãy nạp lại |
| `TOPIC_UNREADABLE` | Không đọc được hàng đợi cảnh báo |
| `SENDER_STALLED` | Luồng gửi bị kẹt, cảnh báo chưa tới SIEM |

Hai mã cuối không phải lỗi kết nối: vòng theo dõi ghi chúng (mục 8), khi kết nối có thể vẫn mở.

### 4.4 Bí mật

Đợt 1 có một bí mật: khoá riêng của chứng chỉ phía EDR. Đợt 2 thêm mật khẩu SMTP, Đợt 3 thêm mật khẩu và token TAXII.

- Mã hoá AES-256-GCM, khoá 32 byte trong tệp quyền `0600` ở volume riêng `integration-key`, job `integration-key-init` tạo nếu chưa có. Đây là cách của bí mật mã gỡ; phần đó chuyển sang `internal/platform/secretbox` **giữ nguyên khuôn dạng**, nên bí mật mã gỡ đã lưu vẫn mở được.
- AAD buộc bản mã vào đích của nó: `edr:integration:siem:client-key:<host>:<port>:<sha256 của CA PEM>`. Sửa đích thẳng trong database thì bản mã không mở được, nên quy tắc Đ1 không lách được bằng cách sửa dòng.
- **PEM dán nhầm:** `ca_pem` và `cert_pem` chỉ được chứa khối `CERTIFICATE`; có khối khác (nhất là khoá riêng) hay chữ thừa thì `VALIDATION_FAILED`. Lưu bản **mã hoá lại từ DER**, không lưu nguyên chuỗi nhập. `tls.X509KeyPair` bỏ qua khối lạ, nên không dựa vào nó: tệp gộp chứng chỉ và khoá dán vào ô chứng chỉ sẽ để khoá dạng rõ trong database.
- **Đổi host, cổng hoặc CA mà giữ bí mật cũ:** API trả `VALIDATION_FAILED` ở trường `client_certificate` với mã `SECRET_REQUIRED`. Không có đường nào gửi bí mật đã lưu tới đích mới (Đ1).
- **Mất tệp khoá** (volume bị xoá, init tạo khoá mới): service vẫn khởi động; mở bản mã lỗi thì tình trạng là `secret_required`, Console yêu cầu nạp lại chứng chỉ và khoá. Tệp khoá chưa có thì lưu bí mật trả 503.
- Bí mật dạng rõ được `clear` ở mọi nhánh thoát; không vào log, lỗi, kiểm toán, bus hay phản hồi API.

## 5. Dữ liệu

Database `edr_integration_service`, migration `00001`. Bảng mới, không đụng dữ liệu cũ.

```sql
-- Cấu hình đích SIEM, đúng một dòng. Chỉ API ghi; luồng gửi chỉ đọc.
CREATE TABLE siem_config (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1), -- Một đích SIEM (Q17); CHECK chặn dòng thứ hai.
  version bigint NOT NULL CHECK (version >= 1), -- Tăng mỗi lần lưu; người lưu dựa trên bản cũ bị từ chối.
  host text NOT NULL CHECK (char_length(host) BETWEEN 1 AND 253), -- Tên máy hoặc IP, không kèm cổng.
  port integer NOT NULL CHECK (port BETWEEN 1 AND 65535), -- Cổng syslog TLS; mặc định trên Console là 6514.
  min_severity smallint NOT NULL CHECK (min_severity BETWEEN 2 AND 5), -- Dưới mức này không gửi.
  ca_pem text, -- CA nội bộ của SIEM; NULL thì tin CA hệ thống.
  client_cert_pem text, -- Chứng chỉ phía EDR; công khai nên không mã hoá.
  client_key_sealed bytea, -- Khoá riêng của chứng chỉ trên, đã mã hoá (mục 4.4).
  key_version text, -- Tệp khoá đã dùng để mã hoá.
  enabled boolean NOT NULL DEFAULT false, -- true thì luồng gửi chạy.
  enable_seq bigint NOT NULL DEFAULT 0, -- Tăng mỗi lần bật; luồng gửi so để biết có lần bật mới.
  start_topic_id uuid, -- ID của topic alert lúc bật.
  start_offsets jsonb, -- {"0": 512}: offset đầu tiên được gửi của lần bật đó, theo partition.
  enabled_at timestamptz, -- Giờ bật gần nhất; điểm cuối của khoảng chưa gửi.
  disabled_at timestamptz, -- Giờ tắt gần nhất; dùng khi không có bản tin chờ lúc tắt.
  updated_at timestamptz NOT NULL,
  updated_by uuid NOT NULL, -- Người lưu lần cuối.
  CHECK ((client_cert_pem IS NULL) = (client_key_sealed IS NULL)), -- Chứng chỉ và khoá luôn đi cặp.
  CHECK ((client_key_sealed IS NULL) = (key_version IS NULL)),
  CHECK (NOT enabled OR (enable_seq > 0 AND start_topic_id IS NOT NULL AND start_offsets IS NOT NULL AND enabled_at IS NOT NULL))
);

-- Vị trí của luồng chính, mỗi partition một dòng. Chỉ luồng gửi ghi.
CREATE TABLE siem_position (
  partition integer PRIMARY KEY,
  topic_id uuid NOT NULL, -- Khác ID hiện tại của topic nghĩa là topic đã bị tạo lại.
  next_offset bigint NOT NULL CHECK (next_offset >= 0) -- Offset nhỏ nhất chưa từng ghi lên kết nối.
);

-- Dòng đã ghi lên kết nối mà còn có thể phải gửi lại (mục 6.3): SIEM chưa xác nhận
-- bằng cách đóng sạch, hoặc ghi chưa đủ 5 phút.
CREATE TABLE siem_sent (
  stream uuid NOT NULL, -- 00000000-0000-0000-0000-000000000000: luồng chính; còn lại: ID lần gửi lại.
  partition integer NOT NULL,
  written_at timestamptz NOT NULL, -- Giờ ghi, làm tròn xuống giây, nên mỗi luồng tối đa một dòng một giây.
  from_offset bigint NOT NULL CHECK (from_offset >= 0), -- Offset đầu tiên đã ghi trong giây đó.
  to_offset bigint NOT NULL, -- Offset ngay sau bản ghi cuối đã ghi trong giây đó.
  first_at timestamptz NOT NULL, -- Giờ trên topic của bản ghi ở from_offset: tuổi phần chờ, đầu khoảng chưa gửi.
  confirmed boolean NOT NULL DEFAULT false, -- true: một lần đóng sạch đã phủ tới to_offset.
  PRIMARY KEY (stream, partition, written_at),
  CHECK (to_offset > from_offset)
);

-- Tình trạng của luồng gửi, một dòng. Luồng gửi và vòng theo dõi ghi (mục 6.1), API đọc để hiện.
CREATE TABLE siem_status (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  applied_enable_seq bigint NOT NULL DEFAULT 0, -- Lần bật luồng đã áp dụng.
  active boolean NOT NULL DEFAULT false, -- true: luồng đang chạy, chưa làm xong việc tắt.
  connected boolean NOT NULL DEFAULT false, -- Đang có kết nối tới SIEM.
  up_since timestamptz, -- Nối liền không lỗi từ lúc nào; đóng sạch rồi nối lại không tính là đứt.
  down_since timestamptz, -- Hỏng từ lúc nào; NULL khi khoẻ.
  last_sent_at timestamptz, -- Lần gần nhất ghi được một dòng lên kết nối.
  last_clean_close_at timestamptz, -- Lần gần nhất đóng sạch được; so với last_error_at để biết đã khoẻ.
  last_error_code text, -- Mã ở mục 4.3; giữ lại sau khi đã khoẻ, kèm giờ.
  last_error_at timestamptz,
  pending_messages bigint NOT NULL DEFAULT 0, -- Số bản tin trên topic chưa xử lý.
  oldest_pending_at timestamptz, -- Giờ trên topic của bản tin chờ cũ nhất.
  alerted_unreachable boolean NOT NULL DEFAULT false, -- Đã báo "không gửi được" cho đợt hỏng này.
  alerted_backlog boolean NOT NULL DEFAULT false, -- Đã báo "sắp mất" cho đợt tồn này.
  fault text, -- Vòng theo dõi thấy kẹt dù kết nối còn mở (TOPIC_UNREADABLE, SENDER_STALLED); NULL: không.
  updated_at timestamptz NOT NULL
);

-- Khoảng không được gửi, theo offset: vì SIEM tắt (gửi lại được) hoặc vì topic đã xoá theo hạn (mất).
CREATE TABLE siem_gap (
  id uuid PRIMARY KEY,
  topic_id uuid NOT NULL, -- Topic của các offset; topic tạo lại thì khoảng không gửi lại được.
  from_offsets jsonb NOT NULL, -- {"0": 100}: offset đầu tiên không được gửi, theo partition.
  to_offsets jsonb, -- Offset ngay sau khoảng; NULL: SIEM còn đang tắt.
  from_time timestamptz NOT NULL, -- Chỉ để hiện: giờ trên topic của bản ghi đầu, hoặc giờ tắt.
  to_time timestamptz, -- Chỉ để hiện: giờ bật lại. Đồng hồ nhảy có thể làm nó nhỏ hơn from_time.
  lost boolean NOT NULL DEFAULT false, -- true: bản ghi đã bị topic xoá, không gửi lại được.
  resent boolean NOT NULL DEFAULT false -- true: một lần gửi lại đúng khoảng này đã xong.
);
CREATE UNIQUE INDEX siem_gap_open ON siem_gap ((true)) WHERE to_offsets IS NULL; -- Chỉ một khoảng đang mở.

-- Lần gửi lại bằng tay: theo khoảng giờ, hoặc đúng một khoảng chưa gửi.
CREATE TABLE siem_resend (
  id uuid PRIMARY KEY, -- Cũng là stream của siem_sent.
  gap_id uuid, -- Khoảng chưa gửi được gửi lại; NULL: theo khoảng giờ.
  topic_id uuid NOT NULL, -- Topic lúc tạo; khác đi thì offset bên dưới vô nghĩa.
  from_time timestamptz NOT NULL, -- Theo giờ: khoảng [from_time, to_time) trên topic. Theo gap: chỉ để hiện.
  to_time timestamptz NOT NULL,
  state text NOT NULL CHECK (state IN ('running', 'done', 'cancelled', 'failed')),
  error_code text, -- Vì sao cancelled hoặc failed.
  start_offsets jsonb NOT NULL, -- Offset bắt đầu đọc.
  end_offsets jsonb NOT NULL, -- Điểm dừng.
  next_offsets jsonb NOT NULL, -- Đã xử lý tới đâu; lúc tạo bằng start_offsets.
  -- true: theo giờ, lúc tạo topic đã xoá hết bản cũ hơn from_time, nên đầu khoảng có thể thiếu.
  -- Lần đó gửi phần còn lại rồi kết thúc failed, không bao giờ done.
  truncated boolean NOT NULL DEFAULT false,
  sent_count bigint NOT NULL DEFAULT 0, -- Số dòng đã ghi, hiện làm tiến độ.
  sent_until timestamptz, -- Giờ trên topic của bản tin cuối đã ghi.
  requested_by uuid NOT NULL,
  requested_at timestamptz NOT NULL,
  finished_at timestamptz,
  CHECK (gap_id IS NOT NULL OR to_time > from_time)
);
CREATE UNIQUE INDEX siem_resend_one_running ON siem_resend ((true)) WHERE state = 'running'; -- Đ7.

-- Cảnh báo hệ thống chờ gửi lên topic alert, ghi cùng giao dịch đổi tình trạng.
CREATE TABLE alert_outbox (
  id uuid PRIMARY KEY, -- OccurrenceID của bản tin; gửi lại giữ nguyên.
  kind text NOT NULL, -- Loại ở mục 8.
  connection text NOT NULL, -- "siem"; Đợt 2, 3 thêm "smtp" và nguồn IoC.
  occurred_at timestamptz NOT NULL
);

-- Kiểm toán, cùng khuôn với Alert Management (06.19 mục 4).
CREATE TABLE audit_events (
  id uuid PRIMARY KEY,
  occurred_at timestamptz(0) NOT NULL,
  service text NOT NULL, -- Luôn là integration-service.
  event_type text NOT NULL,
  actor_type text NOT NULL CHECK (actor_type IN ('user', 'operator', 'system', 'agent', 'anonymous')),
  actor_id text,
  actor_ip inet,
  agent_id uuid,
  action text NOT NULL,
  object_type text NOT NULL,
  object_id text,
  outcome text NOT NULL CHECK (outcome IN ('success', 'failure')),
  reason_code text,
  operation_reason text,
  request_id uuid NOT NULL,
  details jsonb,
  CHECK ((actor_type = 'anonymous') = (actor_id IS NULL)),
  CHECK ((actor_type = 'agent') = (agent_id IS NOT NULL)),
  CHECK ((outcome = 'failure') = (reason_code IS NOT NULL))
);

-- Hàng chờ gửi bản sao kiểm toán lên topic audit (06.23 mục 8.3).
CREATE TABLE audit_outbox (
  audit_id uuid PRIMARY KEY,
  record jsonb NOT NULL,
  queued_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX audit_outbox_queued_idx ON audit_outbox (queued_at, audit_id);

-- +goose StatementBegin
CREATE FUNCTION audit_enqueue() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
BEGIN
  INSERT INTO audit_outbox (audit_id, record) VALUES (NEW.id, to_jsonb(NEW));
  RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_events_enqueue AFTER INSERT ON audit_events
  FOR EACH ROW EXECUTE FUNCTION audit_enqueue();

GRANT SELECT, INSERT, UPDATE ON siem_config, siem_position, siem_status TO integration_service_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON siem_sent, siem_gap, siem_resend TO integration_service_runtime;
GRANT SELECT, INSERT, DELETE ON alert_outbox TO integration_service_runtime; -- Xoá dòng đã gửi.
REVOKE ALL ON audit_events FROM PUBLIC, integration_service_runtime;
GRANT INSERT ON audit_events TO integration_service_runtime; -- Chỉ thêm: chiếm được service cũng không xoá được dấu vết.
REVOKE ALL ON audit_outbox FROM PUBLIC, integration_service_runtime;
GRANT SELECT, DELETE, UPDATE (queued_at) ON audit_outbox TO integration_service_runtime;
```

Dọn: vòng theo dõi (mục 8) xoá khoảng đã đóng quá 7 ngày (topic không còn giữ) và lần gửi lại đã kết thúc quá 30 ngày. Kiểm toán không tự xoá, như các service khác.

## 6. Trạng thái

### 6.1 Ai ghi gì

API chỉ ghi `siem_config` và `siem_resend` (tạo, huỷ). Mọi thứ còn lại do luồng gửi ghi, trừ ba việc của mục 8: vòng theo dõi ghi `down_since`, `pending_messages`, `oldest_pending_at`, `fault`, hai cờ đã báo, `alert_outbox`, lỗi gần nhất khi nó thấy kẹt, và dọn khoảng, lần gửi lại cũ; vòng gửi outbox xoá `alert_outbox`. Hai người cùng ghi `siem_status` thì vòng theo dõi khoá dòng (`FOR UPDATE`) rồi mới quyết, và đọc công tắc sau khi khoá. Mọi điều quyết định một cảnh báo đều nằm trong database, nên khởi động lại chỉ cần đọc database.

| Từ | Sự kiện | Ai, trong giao dịch nào | Sang |
| --- | --- | --- | --- |
| Chưa khai | Lưu lần đầu | API: cấu hình và kiểm toán | Đang tắt |
| Đang tắt | Bật | API: hỏi broker ID topic và offset cuối, rồi một giao dịch: `enabled`, `enable_seq + 1`, `start_offsets`, `enabled_at`, kiểm toán. Không hỏi được thì 503, không bật. Đã bật trước đó mà luồng chưa áp lần nào (`applied_enable_seq` còn 0) thì giữ `start_topic_id` và `start_offsets` của lần bật đầu: chưa có khoảng chưa gửi nào ghi đoạn ở giữa | Bật, chưa áp |
| Bật, chưa áp (`enable_seq` > `applied_enable_seq`) | Luồng gửi thấy | Luồng: còn `active` của lần bật trước thì làm việc tắt trước (dòng dưới). Đặt `siem_position` = `start_offsets`, xoá `siem_sent` của luồng chính, đóng khoảng đang mở với `to_offsets = start_offsets`, `to_time = enabled_at` (khoảng rỗng thì xoá), `applied_enable_seq`, `active` | Đang nối |
| Đang nối | Nối xong (mục 4.1) | Luồng: `connected`, `up_since` nếu đang NULL | Đang gửi |
| Đang nối | Nối thất bại: phân giải, địa chỉ bị chặn, TCP, TLS, không mở được khoá | Luồng: `down_since` nếu đang NULL, mã lỗi và giờ | Đang nối, chờ giãn |
| Bất kỳ | Một bản giành được khoá gửi (khởi động) | Luồng: `connected = false`, `up_since = NULL`; `down_since` giữ nguyên | Đang nối |
| Đang gửi | Lỗi ghi, máy chủ đóng, đóng sạch thất bại | Luồng: `connected = false`, `down_since` nếu đang NULL, `up_since = NULL`, mã lỗi | Đang nối, lùi về mục 6.3 |
| Đang nối, đang gửi | Tắt | API: `enabled = false`, `disabled_at`, huỷ lần gửi lại đang chạy (`SIEM_DISABLED`), kiểm toán. Rồi báo luồng qua kênh trong tiến trình | Tắt, chưa áp |
| Tắt, chưa áp (`active` và không `enabled`) | Luồng gửi thấy | Luồng: đóng sạch nếu còn kết nối; một giao dịch: mở khoảng chưa gửi (đoạn dưới bảng), xoá `siem_sent`, `active = false`, xoá `down_since`, `fault` và hai cờ đã báo | Đang tắt |
| Đang nối, đang gửi | Đổi host, cổng, CA, chứng chỉ phía EDR | API lưu, cùng giao dịch huỷ lần gửi lại đang chạy (`DESTINATION_CHANGED`) để nó không gửi tiếp vào đích cũ. Luồng đóng kết nối rồi nối đích mới. Vị trí và `siem_sent` giữ nguyên, nên phần đang chờ sang đích mới | Đang nối |
| Bất kỳ | Đổi mức độ tối thiểu | Luồng áp từ lô kế tiếp, không đóng kết nối. Phần đã bỏ qua không tự gửi lại | Như cũ |

Khoảng chưa gửi ghi theo **offset**, nên lệch đồng hồ không làm sót dòng. Nó bắt đầu ở offset nhỏ nhất trong `siem_sent` mà chưa xác nhận, **kể cả khi đóng sạch cuối cùng thành công**; lúc tắt mà kết nối đã đứt hoặc đóng không sạch thì tính cả dòng ghi trong 5 phút cuối; không còn dòng nào thì từ `next_offset`. Lần đóng lúc tắt chỉ được tính là sạch khi phiên đã ghi lại hết phần phải gửi lại của nó: đang gửi dở sau một lần đứt mà đóng được thì các dòng chưa ghi lại vẫn chưa được xác nhận, nên tính như đóng không sạch. Luồng luôn áp lần bật chưa áp trước khi làm việc tắt, nên tắt rồi bật nhanh hơn luồng kịp thấy vẫn ra đúng khoảng. Topic bị tạo lại trong lúc tắt, hoặc cùng ID mà cuối topic lúc bật thấp hơn chỗ khoảng bắt đầu (mất phần đuôi): khoảng đang mở thành `lost`, và nếu topic đã có bản trước lúc bật thì thêm một khoảng gửi lại được từ bản cũ nhất còn trên topic (hỏi được thì lấy, không thì 0) tới `start_offsets`; topic tạo lại thì khoảng đã đóng của topic cũ cũng thành `lost`. Topic mất đuôi rồi nhận đủ bản mới để cuối vượt chỗ cũ trước lúc bật thì so offset không nhận ra (việc mở 4). `from_time` (giờ trên topic của bản ghi đầu, không có thì `disabled_at`) và `to_time` chỉ để hiện.

Luồng gửi đọc lại cấu hình **sau khi** lấy được lô, ngay trước khi ghi, và mỗi 5 giây. API báo luồng ngay sau khi commit, nên bản tin lên topic sau khi API đã trả lời lệnh tắt không được gửi.

### 6.2 Luồng gửi

Chỉ một bản gửi tại một thời điểm: luồng giữ `pg_try_advisory_lock` trên một kết nối PostgreSQL riêng; bản khác chờ.

Luồng đọc thẳng partition của `alert` từ offset trong database, và ghi offset đã gửi vào group `edr-integration-service-siem-v1` chỉ để xem độ trễ. Offset của group **không** quyết định bắt đầu từ đâu: Redpanda xoá offset của group không hoạt động sau 7 ngày, còn SIEM có thể tắt lâu hơn.

Mỗi vòng:

1. Chưa có kết nối thì nối, chờ giãn 1, 2, 4… tới 30 giây (có xê dịch ngẫu nhiên), đếm lại từ đầu khi một kết nối sống được quá 1 phút hoặc đóng sạch được. Đổi đích thì nối ngay. Nối hỏng hay đứt thì bỏ chỗ đang đọc và tính lại từ database (dưới đây), nên không giữ lô nào trong bộ nhớ qua một lần đứt.
2. Lấy một lô tối đa 100 bản ghi, chờ tối đa 5 giây hay tới nhịp đóng sạch. Bản ghi sai hợp đồng (`alertcontract.Decode` lỗi): ghi log, đếm, bỏ qua.
3. Ghi từng dòng đạt mức tối thiểu. Mỗi lần ghi hạn 30 giây.
4. Một giao dịch: thêm `siem_sent` (nếu lô có ghi dòng nào), dời `siem_position`, cập nhật `siem_status`.

Lượt đọc lại cấu hình sau khi lấy lô (cuối mục 6.1) đọc cả `siem_position`: khác vị trí luồng đang đọc thì bỏ lô và dựng lại chỗ đọc từ database. Không so thì vị trí bị lùi trong lúc chờ lô làm lô đang cầm trông như phần topic đã bị xoá theo hạn, và các bản ghi ở giữa không bao giờ được gửi.

```sql
-- Bước 4, phần dòng đã gửi: $1 luồng, $2 partition, $3 giờ ghi, $4 offset đầu của lô,
-- $5 offset ngay sau lô, $6 giờ trên topic của bản ghi đầu.
-- Phần của lô nằm trước to_offset lớn nhất của các dòng đã xác nhận thì không ghi lại (mục 6.3).
-- Hàm gộp không có GROUP BY luôn cho một dòng; HAVING bỏ dòng đó khi cả lô đã được xác nhận.
INSERT INTO siem_sent (stream, partition, written_at, from_offset, to_offset, first_at)
SELECT $1::uuid, $2::integer, date_trunc('second', $3::timestamptz),
  GREATEST($4::bigint, COALESCE(max(to_offset), 0)), $5::bigint, $6::timestamptz
FROM siem_sent WHERE stream = $1::uuid AND partition = $2::integer AND confirmed
HAVING GREATEST($4::bigint, COALESCE(max(to_offset), 0)) < $5::bigint
ON CONFLICT (stream, partition, written_at) DO UPDATE SET
  from_offset = LEAST(siem_sent.from_offset, EXCLUDED.from_offset),
  to_offset = GREATEST(siem_sent.to_offset, EXCLUDED.to_offset),
  first_at = LEAST(siem_sent.first_at, EXCLUDED.first_at),
  confirmed = false; -- Cùng giây mà ghi thêm sau lần đóng sạch thì dòng lại thành chưa xác nhận.

-- Bước 4, phần vị trí: chỉ dời khi giá trị trong kho đúng là giá trị luồng đang giữ ($3).
-- Không dòng nào đổi nghĩa là kho vừa được khôi phục hoặc có người khác ghi: bỏ phiên, đọc lại từ đầu.
UPDATE siem_position SET next_offset = GREATEST(next_offset, $2) WHERE partition = $1 AND next_offset = $3;
```

Chỗ bắt đầu đọc (khởi động, sau đứt, sau nối hỏng, sau khi bỏ phiên):

```sql
-- $1 luồng. Offset nhỏ nhất còn phải gửi lại của mỗi partition. Mọi dòng còn trong bảng đều tính:
-- câu dọn lúc đóng sạch (mục 6.3) chỉ bỏ dòng vừa đã xác nhận vừa cũ hơn cửa sổ 5 phút của Q15.
-- Partition không có dòng nào thì bắt đầu từ siem_position.next_offset.
SELECT partition, min(from_offset) FROM siem_sent WHERE stream = $1 GROUP BY partition;
```

Topic bị tạo lại hay bị cắt theo hạn phải được nhận ra **cả khi đang chạy**, ở luồng gửi, luồng gửi lại và vòng theo dõi: gặp `UnknownTopicID`, `OffsetOutOfRange`, offset đang đọc lớn hơn cuối topic, hoặc vòng theo dõi thấy ID topic khác thì bỏ phiên, dựng client mới và đọc lại ID (như consumer của Alert Management).

Luồng gửi hỏi ID, đầu và cuối topic mỗi 5 giây, kể cả khi chưa nối được SIEM, và trước khi đọc lại. Cần đặt lại khi đang có kết nối thì đóng sạch trước, rồi mọi việc của một lần đặt lại vào một giao dịch.

- **ID khác:** đặt vị trí 0, xoá `siem_sent` của luồng chính: mọi bản ghi của topic mới đều chưa gửi. Phần của topic cũ chưa được xử lý hay chưa được xác nhận đã mất: thêm `siem_gap` với `lost` và `alert_outbox` loại `integration.siem_backlog`.
- **ID như cũ nhưng `next_offset` lớn hơn cuối topic** (broker mất phần đuôi hay khôi phục từ bản cũ), dù chỗ sắp đọc (từ `siem_sent`) còn thấp hơn. Đọc `next_offset` **trước** khi hỏi cuối topic, để lần gửi chen giữa không gây báo nhầm. Một giao dịch đặt `next_offset` về đầu topic, xoá `siem_sent` của luồng chính, thêm `siem_gap` với `lost` và `alert_outbox` loại `integration.siem_backlog`. SIEM nhận trùng phần còn trên topic; không làm thì bản ghi mới nằm dưới vị trí cũ không bao giờ được gửi. Phải đặt thẳng giá trị, không qua câu `GREATEST` ở trên.
- **Chỗ phải đọc nhỏ hơn đầu topic** (bản ghi đã bị xoá theo hạn): một giao dịch nhảy tới đầu topic, xoá dòng `siem_sent` nằm hẳn trước đó, kẹp dòng vắt ngang. Phần bị cắt có bản chưa gửi hay chưa được xác nhận thì thêm `siem_gap` với `lost` và `alert_outbox` loại `integration.siem_backlog`, đếm số bản chưa từng gửi; chỉ gồm dòng đã xác nhận thì không mất gì, không khoảng, không cảnh báo.

Vòng nối lại SIEM là giữ kết nối, không phải thử lại một bản ghi: mỗi bản ghi chỉ chờ tối đa bằng hạn 7 ngày của topic, quá thì thành khoảng `lost` kèm cảnh báo. Vì vậy `CODING_STANDARDS.md` không cần thêm ngoại lệ. Lỗi ghi database cũng không để một bản hỏng giữ hàng: không nội dung nào của bản tin được ghi vào database, và bản tin sai hợp đồng bị bỏ ngay ở `alertcontract.Decode`.

### 6.3 Khi nào một dòng được coi là xong

Syslog không có xác nhận. Ghi được vào kết nối chỉ nghĩa là byte đã vào bộ đệm của máy này. Tín hiệu mạnh nhất có được là **đóng sạch**: EDR gửi `close_notify` và FIN, rồi chờ máy chủ đóng phía của nó. Máy chủ chỉ đọc tới FIN sau khi đã đọc mọi byte trước đó; còn dữ liệu chưa đọc mà đóng thì hệ điều hành gửi RST chứ không gửi FIN.

| Sau khi gửi `close_notify` và FIN | Kết luận |
| --- | --- |
| Đọc tới EOF của TLS, đọc tiếp socket TCP tới FIN, và mọi byte đã gửi được ACK | Sạch |
| Lỗi kết nối (RST, …) ở bất kỳ bước nào | Đứt: `CONNECTION_LOST` |
| Quá 30 giây không thấy FIN | Đứt: `PEER_NOT_CLOSING` |
| Có FIN nhưng hết hạn mà còn byte chưa được ACK | Đứt: `CONNECTION_LOST` |

`crypto/tls` trả EOF ngay khi đọc được `close_notify`, trước FIN; máy chủ còn dữ liệu chưa đọc có thể gửi `close_notify` rồi RST, nên phải đọc tiếp `NetConn()`. FIN của máy chủ cũng chưa đủ: máy chủ đóng chiều ghi trước khi đọc hết vẫn gửi FIN trong khi dữ liệu của EDR còn nằm trong hàng đợi gửi. Vì vậy sau FIN, EDR chờ hàng đợi đó rỗng (`ioctl SIOCOUTQ`) và socket không có lỗi (`SO_ERROR`), vẫn trong hạn 30 giây. Hai phép hỏi này chỉ có trên Linux.

Luồng đóng sạch khi kết nối đã mở đủ một **nhịp**, kể cả lúc không có gì để gửi (Đ2); trước khi tắt, trước khi đổi đích, khi lần gửi lại xong và khi dịch vụ dừng (hạn lấy từ ngân sách tắt máy). Đóng sạch xong thì nối lại ngay và đọc tiếp; `up_since` không đổi. Khi dịch vụ dừng, ngân sách của luồng gửi chia bốn phần bằng nhau: ghi nốt dòng đang ghi, commit, đóng sạch, ghi nhận lần đóng. Kết nối chính và kết nối gửi lại dừng cùng lúc, nên cả hai nằm trong một ngân sách. Lệnh dừng không huỷ ngay câu trên kết nối PostgreSQL đang giữ khoá gửi: câu đang chạy được thêm một phần tư ngân sách, và sau lệnh dừng không chạy câu mới nào ngoài việc ghi nhận. Không làm vậy thì thư viện PostgreSQL đóng luôn kết nối đó (context đã huỷ được báo là kết nối hỏng) và lần đóng sạch cuối không ghi được. Nhịp ban đầu 45 giây, rồi tự chỉnh:

| Sự kiện | Nhịp kế tiếp |
| --- | --- |
| Đóng sạch được | Đang trên 45 giây thì về 45; dưới 45 thì cộng 5 giây, tối đa 45 |
| `PEER_NOT_CLOSING` | Gấp đôi, tối đa 60 phút |
| Đứt vì lý do khác (máy chủ đóng trước, lỗi ghi hay đọc) | Nửa tuổi kết nối vừa đứt, kẹp trong 5–45 giây |

Trong lúc gửi lại sau khi đứt vẫn đóng theo nhịp, để dòng được xác nhận dần và điểm bắt đầu tiến lên. Riêng sau `PEER_NOT_CLOSING` thì chưa đóng cho tới khi ghi qua `next_offset` của lúc mở phiên, để mỗi phiên đều tới được bản tin mới. Nhờ vậy:

- SIEM không bao giờ đóng khi được yêu cầu vẫn nhận mọi dòng, kèm bản trùng thưa dần; tình trạng báo lỗi và có cảnh báo.
- SIEM hay bộ cân tải ngắt kết nối rảnh hoặc quá tuổi thì EDR học được và đóng trước khi bị ngắt; hạn dưới 10 giây thì lỗi còn lặp và có cảnh báo.

Đóng sạch khi đã ghi tới offset C, và việc dọn:

```sql
-- $1 luồng, $2 partition, $3 = C. Chỉ xác nhận dòng nằm hẳn trước C: dòng của kết nối trước
-- mà phiên này chưa gửi lại hết (to_offset > C) phải ở lại.
UPDATE siem_sent SET confirmed = true WHERE stream = $1 AND partition = $2 AND to_offset <= $3;
-- $3 = giờ hiện tại trừ 5 phút, $4 = C. Chỉ bỏ dòng vừa đã xác nhận, vừa cũ hơn cửa sổ của Q15,
-- vừa nằm hẳn trước C: dòng mà lượt gửi lại dở chưa tới còn phải gửi lại.
DELETE FROM siem_sent WHERE stream = $1 AND partition = $2 AND confirmed AND written_at < $3 AND to_offset <= $4;
```

Nhờ vậy: nối lại sau khi đứt thì gửi lại **mọi dòng từ lần đóng sạch gần nhất hoặc từ 5 phút trước, lấy mốc xa hơn**. Dòng trùng mang đúng ID cũ. Không có lần đóng sạch nào thì không dòng nào bị bỏ, nên máy ngủ hay đồng hồ nhảy không làm mất dòng.

**Cửa sổ 5 phút của một dòng tính từ lần gửi mà nó được xác nhận.** Gửi lại một dòng đã xác nhận không bắt đầu lại cửa sổ (câu `INSERT` ở mục 6.2). Nếu bắt đầu lại thì kết nối đứt dày hơn 5 phút một lần làm điểm gửi lại đứng yên: đoạn gửi lại dài dần cho tới khi gửi nó lâu hơn khoảng giữa hai lần đứt, và **cảnh báo mới không còn tới SIEM**. Dòng chưa từng được xác nhận thì gửi lại vẫn tính cửa sổ từ lần gửi sau cùng, nên một SIEM chết lâu rồi chạy lại vẫn được bảo vệ đủ 5 phút.

Kết nối chết được phát hiện bằng ba cách (Đ3): `TCP_USER_TIMEOUT` 30 giây (dữ liệu không được ACK, hoặc cửa sổ nhận bằng 0); một goroutine luôn đọc kết nối để thấy FIN hay cảnh báo TLS; và nhịp đóng sạch. Đầu nhận treo lúc ít cảnh báo vẫn ACK và đệm được hàng trăm KB, nên hai cách đầu không thấy; nhịp đóng sạch thấy sau nhiều nhất 45 + 30 giây.

Giới hạn còn lại: máy chủ đọc hết vào bộ nhớ rồi chết trước khi xử lý, và đóng sạch đã xong, thì dòng cũ hơn cửa sổ 5 phút mất; máy chủ đóng chiều ghi sớm mà hệ điều hành của nó vẫn ACK phần chưa đọc cũng qua được đóng sạch. Administrator gửi lại khoảng đó. Nâng mức tối thiểu trong lúc còn dòng chờ xác nhận thì lượt gửi lại không gửi các dòng dưới mức mới. Kết nối nào cũng đứt trước khi kịp đóng sạch (bị cắt sau một số byte, hay sống dưới 5 giây là sàn của nhịp) thì không dòng nào được xác nhận, điểm gửi lại không tiến và cảnh báo mới có thể không tới: không mất dòng cho tới hạn 7 ngày của topic, tình trạng báo lỗi và có cảnh báo sau 15 phút (mục 8).

### 6.4 Gửi lại bằng tay

Chạy ở goroutine riêng, kết nối TLS riêng, nên cảnh báo mới không chờ.

1. API kiểm: SIEM đang bật; không có lần nào đang chạy; và một trong hai:
   - **Theo giờ:** `from < to`; `from >= now - 7 ngày`. `to` lớn hơn `now` cộng 1 phút thì lấy `now` cộng 1 phút. Chỗ bắt đầu là offset đầu tiên có giờ ≥ `from - 10 phút` (ListOffsets theo giờ; 10 phút cho bản ghi cũ mang giờ của bên gửi), điểm dừng là cuối topic. Lúc đó topic đã xoá bản đầu (đầu partition lớn hơn 0 và không còn bản nào cũ hơn `from`) thì đầu khoảng có thể thiếu: ghi `truncated`.
   - **Theo khoảng chưa gửi (`gap_id`):** khoảng đã đóng, không `lost`, cùng `topic_id` hiện tại. Bắt đầu ở `from_offsets`, dừng ở `to_offsets`, không lọc giờ.
2. Một giao dịch: thêm `siem_resend` (`running`) và kiểm toán.
3. Luồng gửi lại đọc từ chỗ bắt đầu tới điểm dừng, gửi bản ghi đạt mức tối thiểu hiện tại (theo giờ thì thêm điều kiện giờ trong `[from, to)`), tối đa 500 dòng/giây. Sau mỗi lô: cùng giao dịch ở mục 6.2 với `stream = id`, cập nhật `next_offsets`, `sent_count`, `sent_until`. Nhịp đóng sạch như luồng chính. `next_offsets` trong database khác giá trị luồng đang giữ (PostgreSQL vừa khôi phục) thì bỏ chỗ đang đọc và tính lại từ database, như luồng chính ở mục 6.2.
4. Hết thì đóng sạch. Sạch và không còn dòng nào chưa xác nhận: `done`, theo `gap_id` thì đánh dấu `resent`, xoá dòng `siem_sent` của nó; riêng lần có `truncated` thì `failed` với `RANGE_EXPIRED`. Đứt: lùi theo mục 6.3 rồi gửi tiếp. Nối hỏng hay đứt ghi mã vào `error_code` cho trang hiện; đóng sạch được thì xoá.

Chỗ phải đọc nhỏ hơn đầu topic (hết hạn giữa chừng, kể cả sau nhiều ngày đứt), lớn hơn cuối topic, hoặc topic ID đổi: `failed` với `RANGE_EXPIRED`, không bao giờ `done`, khoảng không được đánh dấu `resent`. Theo `gap_id` mà topic không còn bản nào trước `to_offsets` thì khoảng thành `lost`. Dòng đã xác nhận mà topic xoá mất thì không tính: chúng đã tới.

Lần gửi lại kết thúc vì bất kỳ lý do gì (`done`, `cancelled`, `failed`) thì luồng gửi lại xoá dòng `siem_sent` của nó; khởi động lại thì xoá dòng của mọi lần không còn `running`.

Huỷ: API đặt `cancelled` và kiểm toán trong một giao dịch; luồng kiểm `state` sau khi lấy lô, trước khi ghi. Đổi đích cũng huỷ (mục 6.1).

### 6.5 Tiến trình chết giữa chừng

| Chết lúc | Vị trí | `siem_sent` | Gửi lại tay | Khởi động lại |
| --- | --- | --- | --- | --- |
| Trước khi ghi lên kết nối | Chưa dời | Không đổi | Theo `next_offsets` đã commit | Gửi từ chỗ cũ |
| Đã ghi, chưa commit | Chưa dời | Chưa có dòng cho lô này | Như trên | Gửi lại lô, trùng ID |
| Đã commit, dòng còn trong bộ đệm gửi (kernel gửi RST) | Đã dời | Còn | Còn | Lùi về `min(from_offset)`, gửi lại |
| Giữa đóng sạch và đánh dấu xác nhận | Đã dời | Chưa xác nhận | Như trên | Gửi lại thừa |
| API đã commit bật, luồng chưa áp | Cũ | Cũ | Không có | `enable_seq` mới hơn: áp như mục 6.1 |
| API đã commit tắt, luồng chưa áp | Cũ | Còn | Đã `cancelled` | `active` mà không `enabled`: mở khoảng như mục 6.1 |
| Đang gửi lại | — | Theo `stream` của lần đó | `running` | Chạy tiếp từ `min(from_offset)` hoặc `next_offsets` |

### 6.6 Khôi phục PostgreSQL về bản cũ

Vị trí và cửa sổ lùi theo bản sao, nên SIEM nhận lại phần từ lúc sao lưu, trùng ID, nhiều nhất 7 ngày (Đ11). Cấu hình cũng lùi: kiểm trang Tích hợp sau khi khôi phục, nhất là đích, trạng thái bật và mức tối thiểu. Lần gửi lại đang `running` trong bản sao chạy tiếp; muốn dừng thì huỷ. Khôi phục khi service đang chạy: câu dời vị trí ở mục 6.2 không đổi dòng nào, luồng bỏ phiên và đọc lại. Lab khôi phục bằng `scripts/lab-restore.sh` (`EDR_RESTORE_SERVICE=integration-service`): script dừng service, khôi phục rồi chạy migration trước khi bật lại.

## 7. Dòng gửi SIEM

### 7.1 Đóng khung

RFC 5425: `MSG-LEN SP SYSLOG-MSG`, `MSG-LEN` là số byte của `SYSLOG-MSG`. `SYSLOG-MSG` theo RFC 5424:

```text
<PRI>1 TIMESTAMP HOSTNAME edr-server - MSGID - CEF:0|…
```

| Phần | Giá trị |
| --- | --- |
| `PRI` | facility `local0` (16) × 8 + mức syslog: Thấp 5, Trung bình 4, Cao 3, Nghiêm trọng 2; bản thử 6 |
| `TIMESTAMP` | `CreatedAt` của bản tin, RFC 3339 UTC tới micro giây |
| `HOSTNAME` | `EDR_INTEGRATION_SERVICE_SYSLOG_HOSTNAME`, mặc định `edr-server` |
| `MSGID` | `alert` hoặc `test` |

### 7.2 Trường CEF

Một hàm trong `alertcontract` dựng dòng cho cả tệp xuất và SIEM. Phần đầu như hiện nay: `CEF:0|EDR Server|EDR Server|1.0|<RuleID>|<Title>|<mức>|`. Phần mở rộng, theo thứ tự; trường rỗng thì bỏ:

| Trường | SIEM | Tệp xuất |
| --- | --- | --- |
| `cs1Label=AlertID cs1=` | Có | Có |
| `externalId=` | ID bản tin (36 ký tự) | Không |
| `start`, `end`, `cnt` | Của bản tin | Của cảnh báo |
| `src` hoặc `c6a2`, `suser`, `fname`, `filePath`, `fileHash`, `dhost` | Từ bản tin; `dhost` là bản cài thấy muộn nhất có tên | Như hiện nay |
| `cn1Label=HostCount cn1=` | Số bản cài khác nhau trong bản tin (Đ5) | Số bản cài khác nhau người xuất được xem |
| `cs4Label=Hosts cs4=` | Tối đa 10 tên khác nhau, mới thấy trước, ngăn bằng dấu phẩy; dấu phẩy trong tên thành dấu cách | Như SIEM, trong phạm vi |
| `cs5Label=IoC cs5=` | Giá trị IoC đầy đủ, chỉ ở cảnh báo nguồn `ioc` | Có |
| `cat`, `act` | `act` lấy từ sự kiện mẫu muộn nhất có giá trị | Như hiện nay |
| `cs2Label=Status cs2=` | Không (Q5) | Có |
| `cs3Label=MITRE cs3=` | Có | Có |

Cảnh báo không gắn Máy (cảnh báo hệ thống) không có `cn1`, `cs4`, `dhost`, vẫn là một dòng đọc được. Thoát ký tự giữ nguyên quy tắc hiện nay (`cefHeader`, `cefValue`), nên tên luật, tên Máy, tên tệp không tạo thêm được trường hay dòng.

### 7.3 Trần

RFC 5425 buộc bên nhận đọc được 2.048 byte và khuyên 8.192. Trần của dòng CEF là **8.000 byte** (đầu syslog dưới 190 byte). Vượt thì bỏ lần lượt tới khi vừa:

1. Tên trong `cs4`, bớt từng tên từ cuối; hết tên thì bỏ cả `cs4`.
2. `cs3` (MITRE).
3. `filePath`.
4. `fname`.
5. `suser`.

Bỏ cả trường, không cắt giữa giá trị, nên không bao giờ đứt giữa một ký tự. Trước khi ghép, hàm cắt mỗi giá trị theo trần của hợp đồng ([06.19 mục 3.1](19-alert-management.md#31-hợp-đồng-bản-tin)); dữ liệu đúng hợp đồng không bị cắt gì. Nhờ vậy sau bước 5 phần còn lại lớn nhất (tên luật 200 ký tự, `dhost` 255, `src` hoặc `c6a2` và `fileHash` 512, tất cả ký tự bốn byte) dưới 7.000 byte, nên mọi đầu vào đều vừa. `c6a2` (địa chỉ kèm tên card mạng) và `fileHash` không có độ dài cố định vì hợp đồng không kiểm nội dung của đối tượng. Unit test và fuzz test giữ tính chất này.

### 7.4 Bản thử

`CEF:0|EDR Server|EDR Server|1.0|edr-test|Bản thử kết nối|1|externalId=EDR-TEST-7K3Q9F2M msg=Gửi từ trang Tích hợp`. Mã là `EDR-TEST-` cộng 8 ký tự base32 Crockford từ `crypto/rand`. Bản thử dùng cấu hình **đã lưu**, một kết nối riêng, không xét mức tối thiểu, chạy được khi đang tắt; ghi xong thì đóng sạch (hạn 10 giây). Ý định gửi được ghi kiểm toán **trước** khi nối (mục 10). Kết quả:

| Kết quả | Console ghi |
| --- | --- |
| Đóng sạch | "Đã gửi lên kết nối. Tìm mã `EDR-TEST-…` trên SIEM." |
| Ghi được, máy chủ không đóng | "Đã gửi lên kết nối, nhưng SIEM không đóng kết nối khi được yêu cầu; EDR sẽ gửi lặp." |
| Không ghi được | Câu của mã lỗi ở mục 4.3 |

## 8. Cảnh báo hệ thống

Vòng theo dõi chạy mỗi 10 giây bằng đồng hồ tiêm vào, ở goroutine riêng và **không cần khoá gửi**, nên luồng gửi kẹt lúc nối, lúc ghi hay lúc chờ khoá thì số liệu vẫn mới. SIEM đang tắt thì không xét: số chờ về 0, không có `fault`. Mỗi vòng nó tính số chờ (offset cuối trừ `next_offset` đã lưu, không thấp hơn đầu topic; topic tạo lại hay partition mới thì tính từ đầu) và `oldest_pending_at`: mốc cũ nhất giữa `first_at` của dòng chưa xác nhận **của luồng chính** và giờ trên topic của bản ghi ở `next_offset` (đọc một bản ghi). Dòng của lần gửi lại không tính: chúng cũ theo ý người bấm, không phải cảnh báo đang chờ. Dòng chưa xác nhận cũng là phần chờ: SIEM không xác nhận thì chúng cũng mất khi topic xoá. Số chờ đếm bản ghi trên topic, gồm cả bản dưới mức tối thiểu chưa được luồng đọc tới.

**SIEM đã xác nhận** nghĩa là: đang nối, không có `fault`, và đã đóng sạch sau cả `down_since` lẫn lần lỗi gần nhất. Mỗi lần đóng sạch của luồng chính kéo `last_error_at` đang ở tương lai (đồng hồ bị chỉnh lùi) về giờ đóng, nếu không SIEM đã chạy lại vẫn bị coi là chưa đóng sạch sau lỗi.

| Điều kiện | Việc |
| --- | --- |
| Đã xác nhận, `up_since` đủ 5 phút, và 5 phút không có lỗi hay chỗ kẹt nào (`last_error_at`) | Xoá `down_since`, `alerted_unreachable` |
| Thấy kẹt (đoạn dưới) mà `down_since` đang NULL | `down_since` = lúc bắt đầu kẹt |
| `down_since` cách đây ≥ 15 phút, chưa báo, và SIEM chưa xác nhận | Một giao dịch: `alert_outbox` loại `integration.siem_unreachable`, `alerted_unreachable` |
| `oldest_pending_at` cách đây ≥ 5 ngày, chưa báo | Một giao dịch: `alert_outbox` loại `integration.siem_backlog`, `alerted_backlog` |
| Bản chờ đã bị topic xoá (mục 6.2) | Ghi cùng giao dịch nhảy vị trí, dù đã báo hay chưa |
| Không còn bản tin chờ quá 1 ngày tuổi | Xoá `alerted_backlog` |

Đợt hỏng 14 phút đã nối lại thì không báo, kể cả khi `down_since` chưa được xoá. Đứt lại trước khi đủ 5 phút thì `down_since` vẫn là mốc cũ, nên đủ 15 phút là báo: SIEM chập chờn là một đợt hỏng. Mốc 5 phút tính cả từ lần lỗi hay kẹt gần nhất chứ không chỉ từ `up_since`: luồng kẹt trên một kết nối cũ không làm `up_since` đổi, nên nếu chỉ xét nó thì một lô lọt qua sau 13 phút kẹt xoá cả đợt, và kẹt tiếp không bao giờ thành cảnh báo. `down_since` muộn hơn giờ lúc vòng theo dõi đã khoá dòng tình trạng (đồng hồ máy khác, hay vừa bị chỉnh lùi) được kéo về giờ đó. So với giờ lúc khoá chứ không phải giờ lúc vòng bắt đầu: luồng gửi có thể ghi mốc trong lúc vòng còn hỏi topic.

**Kẹt mà không có lỗi kết nối.** Vòng theo dõi không chỉ tin lời tự khai của luồng gửi:

| Thấy | `fault` |
| --- | --- |
| Không hỏi được đầu và cuối topic, hoặc có bản chờ mà không đọc được nó trong 5 giây | `TOPIC_UNREADABLE` |
| Không có nhịp quá 2 phút (`updated_at`, hoặc `enabled_at` nếu muộn hơn): luồng treo ở kho hay broker, hoặc không bản nào giành được khoá gửi. Luồng đang chạy ghi nhịp mỗi lượt, kể cả lúc rảnh và lúc chờ nối lại | `SENDER_STALLED` |
| Đang nối, còn bản chờ, mà quá 2 phút `next_offset` và `last_sent_at` không đổi | `SENDER_STALLED` |
| Quá 2 phút chưa áp lần bật, hay chưa nối mà `down_since` đang NULL: phiên gửi hỏng ngay từ đầu rồi dựng lại mãi vẫn ghi nhịp đều và không lần nối nào hỏng | `SENDER_STALLED` |

Phiên gửi bị bỏ vì lỗi kho thì ghi `connected = false` trước khi nhả khoá: lần đóng sạch lúc bỏ phiên không tự làm việc đó, và để nguyên thì trang nói "Đang gửi" suốt lúc chờ phiên sau.

Trục trặc liền 30 giây mới kết luận, để một lần chậm không thành báo động; một lượt sạch, hay nhịp đổi, thì đếm lại. Trong lúc còn nghi thì chưa đổi `fault` và chưa xoá `down_since`. Kết luận rồi thì mã vào `fault`, `last_error_code` và `last_error_at`, còn `down_since` lấy lúc bắt đầu kẹt chứ không phải lúc kết luận, nên 15 phút tính từ khi cảnh báo thật sự ngừng đi. Có bản chờ mà không đọc được giờ của nó thì `oldest_pending_at` không bao giờ rỗng: lấy mốc cũ nhất đang biết, ít nhất là từ lúc thấy. Không hỏi được topic thì giữ số chờ cũ, và mốc cũ vẫn già đi.

Hai loại thêm vào `alertcontract.SystemAlert`:

| Loại | Rule ID | Tên | Mức, điểm | Gộp theo |
| --- | --- | --- | --- | --- |
| `integration.siem_unreachable` | `7ecaae7f-df4a-43cb-a468-6777ddcd695b` | Không gửi được cảnh báo tới SIEM | Trung bình, 50 | `edr.integration` = `siem`, mỗi ngày |
| `integration.siem_backlog` | `14ec2e9c-49ea-4e95-aea7-e3125c4e6a0a` | Bản tin chờ gửi SIEM sắp mất hoặc đã mất | Cao, 70 | `edr.integration` = `siem`, mỗi ngày |

Mô tả cảnh báo không nêu địa chỉ SIEM; người xem mở trang Tích hợp. Alert Management cho **mọi tài khoản** xem hai loại này như cảnh báo tình trạng phát hiện: điều kiện xem chung (`globalAlert`) so `rule_id` với danh sách `alertcontract.GlobalRuleIDs()` thay cho một ID. Người giới hạn nhóm chỉ xem, không đổi trạng thái được.

Vòng gửi outbox chạy ở **mọi** bản, không cần khoá gửi: khoá đang kẹt thì cảnh báo về việc đó vẫn phải đi. Nó không khoá dòng (`FOR UPDATE` đòi thêm quyền `UPDATE`): hai bản cùng lấy một dòng thì topic có hai bản tin cùng `OccurrenceID`, và Alert Management loại bản trùng. Mỗi dòng: ghi bản tin (`acks=all`, hạn 5 giây) rồi xoá dòng, nên service bị giết ở giữa thì lần sau gửi lại đúng ID đó. Lỗi tạm thời thì bỏ client ghi rồi thử lại, giãn tới 30 giây: client nhớ ID topic, nên topic `alert` bị tạo lại trong lúc chạy làm mọi lần ghi sau hỏng tới khi khởi động lại. dòng quá 7 ngày thì bỏ, ghi log và đếm, nên vòng có giới hạn thời gian. Dòng không dựng được bản tin thì ghi log, đếm và xoá ngay.

```sql
-- $1 = 100: số dòng mỗi lần đọc, cũ trước.
SELECT id, kind, connection, occurred_at FROM alert_outbox ORDER BY occurred_at, id LIMIT $1;
-- Sau khi broker xác nhận bản tin của dòng $1.
DELETE FROM alert_outbox WHERE id = $1;
```

## 9. Hợp đồng

### 9.1 gRPC

Tệp mới `proto/edr/internal/integrationservice/v1/integration_service.proto`, do LLD này giữ (`scripts/proto-sync.sh` thêm một cặp). Lỗi kèm `ErrorInfo` domain `integration-service.edr`; lỗi trường kèm `google.rpc.BadRequest`.

```proto
// Hợp đồng nội bộ API Gateway ↔ Integration Service (06.22 mục 9.1). API Gateway đã kiểm
// phiên và quyền qua Identity & Access; service kiểm lại vai trò của actor.
syntax = "proto3";

package edr.internal.integrationservice.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "google/protobuf/timestamp.proto";

service IntegrationService {
  // GetOverview trả tình trạng các kết nối cho mọi vai trò, không có địa chỉ hay cấu hình.
  // Lỗi: PERMISSION_DENIED khi actor thiếu hoặc sai, UNAVAILABLE khi không đọc được kho.
  rpc GetOverview(GetOverviewRequest) returns (GetOverviewResponse);
  // GetSiemConfig trả cấu hình, không có bí mật. Chỉ Administrator. Lỗi như GetOverview.
  rpc GetSiemConfig(GetSiemConfigRequest) returns (GetSiemConfigResponse);
  // SaveSiemConfig lưu cấu hình, bật hoặc tắt. Chỉ Administrator. Lỗi: INVALID_ARGUMENT
  // (trường sai, gồm SECRET_REQUIRED), ABORTED (VERSION_CONFLICT), UNAVAILABLE khi không
  // ghi được kho hay kiểm toán, không hỏi được broker lúc bật, hoặc chưa có tệp khoá.
  rpc SaveSiemConfig(SaveSiemConfigRequest) returns (SaveSiemConfigResponse);
  // TestSiem gửi một bản thử bằng cấu hình đã lưu. Chỉ Administrator. Kết nối thất bại
  // vẫn trả OK với error_code. Lỗi: FAILED_PRECONDITION (SIEM_NOT_CONFIGURED), UNAVAILABLE.
  rpc TestSiem(TestSiemRequest) returns (TestSiemResponse);
  // StartSiemResend tạo một lần gửi lại. Chỉ Administrator. Lỗi: INVALID_ARGUMENT (khoảng
  // sai hoặc quá 7 ngày, gap_id không gửi lại được), FAILED_PRECONDITION (SIEM_DISABLED,
  // SIEM_RESEND_RUNNING), UNAVAILABLE.
  rpc StartSiemResend(StartSiemResendRequest) returns (StartSiemResendResponse);
  // CancelSiemResend huỷ lần đang chạy. Chỉ Administrator. Lỗi: NOT_FOUND (SIEM_RESEND_NOT_FOUND,
  // gồm ID sai dạng), FAILED_PRECONDITION (SIEM_RESEND_NOT_RUNNING), UNAVAILABLE.
  rpc CancelSiemResend(CancelSiemResendRequest) returns (CancelSiemResendResponse);
}

message GetOverviewRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log với lượt HTTP.
}

message GetOverviewResponse {
  SiemStatus siem = 1; // Đợt 2 thêm smtp, Đợt 3 thêm nguồn IoC.
}

// Tình trạng mà người dùng thấy, suy từ cấu hình và siem_status.
enum ConnectionState {
  CONNECTION_STATE_UNSPECIFIED = 0; // Không có trong phản hồi.
  CONNECTION_STATE_NOT_CONFIGURED = 1; // Chưa khai.
  CONNECTION_STATE_DISABLED = 2; // Đang tắt.
  CONNECTION_STATE_CONNECTED = 3; // Đang gửi.
  CONNECTION_STATE_RECONNECTING = 4; // Bật nhưng chưa nối được.
  CONNECTION_STATE_SECRET_REQUIRED = 5; // Phải nạp lại chứng chỉ và khoá.
}

message SiemStatus {
  ConnectionState state = 1;
  optional google.protobuf.Timestamp last_sent_at = 2; // Lần gần nhất ghi được lên kết nối.
  string last_error_code = 3; // Mã ở mục 4.3; rỗng khi chưa lỗi lần nào.
  optional google.protobuf.Timestamp last_error_at = 4;
  uint64 pending_messages = 5; // Bản tin trên topic chưa xử lý.
  optional google.protobuf.Timestamp oldest_pending_at = 6;
  google.protobuf.Timestamp updated_at = 7; // Luồng gửi cập nhật lần cuối; cũ quá 1 phút thì Console nói số liệu cũ.
  repeated SiemGap gaps = 8; // Khoảng chưa gửi, mới trước, gồm cả khoảng đã gửi lại và đã mất.
  optional SiemResend resend = 9; // Lần gửi lại gần nhất.
  // Cảnh báo không tới SIEM đều đặn từ lúc nào (mục 8); vắng khi đang khoẻ. Vẫn có thể đi
  // cùng state = CONNECTED: đã nối lại nhưng chưa đủ lâu để coi là khoẻ.
  optional google.protobuf.Timestamp down_since = 10;
  // updated_at cũ quá 1 phút: các số trên đây không còn là hiện tại. Server so bằng đồng hồ
  // của nó, để trình duyệt chạy sai giờ không làm lời báo sai.
  bool stale = 11;
}

message SiemGap {
  google.protobuf.Timestamp from = 1;
  optional google.protobuf.Timestamp to = 2; // Vắng: SIEM còn đang tắt.
  bool resent = 3;
  string id = 4; // Để gửi lại đúng khoảng này.
  bool lost = 5; // true: topic đã xoá bản ghi, không gửi lại được.
}

message SiemResend {
  string id = 1;
  string state = 2; // running, done, cancelled hoặc failed.
  google.protobuf.Timestamp from = 3;
  google.protobuf.Timestamp to = 4;
  uint64 sent_count = 5;
  optional google.protobuf.Timestamp sent_until = 6; // Giờ trên topic của bản tin cuối đã gửi.
  string error_code = 7; // SIEM_DISABLED, DESTINATION_CHANGED, RANGE_EXPIRED, hoặc mã kết nối gần nhất khi đang thử lại.
}

message GetSiemConfigRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  string request_id = 2;
}

message CertificateInfo {
  string subject = 1; // Để người dùng nhận ra chứng chỉ đã nạp.
  google.protobuf.Timestamp not_after = 2; // Hạn dùng.
}

message GetSiemConfigResponse {
  uint64 version = 1; // 0: chưa khai.
  string host = 2;
  uint32 port = 3;
  uint32 min_severity = 4; // 2–5.
  bool enabled = 5;
  repeated CertificateInfo ca = 6; // Rỗng: dùng CA hệ thống.
  optional CertificateInfo client_certificate = 7; // Vắng: không dùng.
  bool secret_readable = 8; // false: phải nạp lại khoá.
}

message SaveSiemConfigRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  string request_id = 2;
  uint64 version = 3; // Bản người dùng đang sửa; 0 khi khai lần đầu.
  string host = 4;
  uint32 port = 5;
  uint32 min_severity = 6;
  bool enabled = 7;
  optional string ca_pem = 8; // Vắng: giữ; rỗng: dùng CA hệ thống; khác rỗng: thay.
  optional ClientCertificate client_certificate = 9; // Vắng: giữ.
}

message ClientCertificate {
  bool remove = 1; // true: bỏ chứng chỉ phía EDR; hai trường dưới phải rỗng.
  string cert_pem = 2; // Chứng chỉ kèm chuỗi trung gian.
  bytes key_pem = 3; // Khoá riêng dạng PEM, không mã hoá mật khẩu. bytes để hai bên xoá được sau khi dùng.
}

message SaveSiemConfigResponse {
  uint64 version = 1;
}

message TestSiemRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  string request_id = 2;
}

message TestSiemResponse {
  bool written = 1; // true: đã ghi lên kết nối; không nghĩa là SIEM đã đọc.
  string code = 2; // EDR-TEST-…, có khi written.
  string error_code = 3; // Mã ở mục 4.3; PEER_NOT_CLOSING có thể đi cùng written.
}

message StartSiemResendRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  string request_id = 2;
  google.protobuf.Timestamp from = 3; // Bỏ qua khi có gap_id.
  google.protobuf.Timestamp to = 4; // Bỏ qua khi có gap_id.
  string gap_id = 5; // Khác rỗng: gửi lại đúng khoảng chưa gửi này, theo offset.
}

message StartSiemResendResponse {
  string id = 1;
}

message CancelSiemResendRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  string request_id = 2;
  string id = 3;
}

message CancelSiemResendResponse {}
```

Trần: CA và chứng chỉ PEM tối đa 64 KiB mỗi trường; `gaps` tối đa 20; yêu cầu gRPC trong trần mặc định 4 MiB.

Kiểm khi lưu: `host` là tên DNS hoặc IP, không có lược đồ, cổng, dấu cách hay `%`, được lưu ở dạng chuẩn (tên viết thường, IP viết gọn); `ca_pem` và `cert_pem` chỉ gồm khối `CERTIFICATE` (mục 4.4), `ca_pem` có ít nhất một chứng chỉ CA; `key_pem` đúng một khối khoá riêng không đặt mật khẩu; chứng chỉ và khoá khớp nhau (`tls.X509KeyPair`) và chứng chỉ còn hạn, so với dung sai 5 phút vì đồng hồ máy cấp có thể lệch. Lưu không nối thử: bản thử là nút riêng.

Lỗi trường trả theo tên ô (`host`, `port`, `min_severity`, `ca_pem`, `client_certificate`, `client_certificate.cert_pem`, `client_certificate.key_pem`) kèm một mã: `REQUIRED`, `INVALID`, `OUT_OF_RANGE`, `TOO_LARGE`, `NOT_CERTIFICATE`, `NOT_CA`, `NOT_PRIVATE_KEY`, `KEY_ENCRYPTED`, `KEY_MISMATCH`, `CERTIFICATE_EXPIRED` hoặc `SECRET_REQUIRED`. Lỗi không mang theo giá trị người dùng gửi.

Yêu cầu gửi lại (mục 6.4) có ba ô. `from`, `to`: `REQUIRED` khi vắng, `INVALID` khi `to` không sau `from` hay mốc ngoài miền, `OUT_OF_RANGE` khi `from` cũ hơn 7 ngày hoặc cả khoảng ở tương lai. `gap_id`: `INVALID` khi sai dạng hay khoảng đó không gửi lại được.

### 9.2 REST

| Tuyến | Quyền | Trả | Lỗi riêng |
| --- | --- | --- | --- |
| `GET /api/v1/integrations` | `integrations.read` | `{siem}`: tình trạng (`SiemStatus`) | — |
| `GET /api/v1/integrations/siem` | `integrations.write` | Cấu hình | — |
| `PUT /api/v1/integrations/siem` | `integrations.write` | `{version}` | 409 `INTEGRATION_VERSION_CONFLICT`, 422 `VALIDATION_FAILED` kèm `fields` |
| `POST /api/v1/integrations/siem/test` | `integrations.write` | `{written, code, error_code}` | 409 `SIEM_NOT_CONFIGURED` |
| `POST /api/v1/integrations/siem/resends` (`{from, to}` hoặc `{gap_id}`) | `integrations.write` | 202 `{id}` | 422 (`from`, `to`, `gap_id`), 409 `SIEM_DISABLED`, `SIEM_RESEND_RUNNING` |
| `POST /api/v1/integrations/siem/resends/{resend_id}/cancel` | `integrations.write` | 200 | 404, 409 `SIEM_RESEND_NOT_RUNNING` |

Thân của `PUT …/siem` có ba PEM nên tuyến này đặt trần riêng 256 KiB (trần chung 8 KiB). `version`, `host`, `port`, `min_severity`, `enabled` bắt buộc; `ca_pem` và `client_certificate` (`{remove, cert_pem, key_pem}`) được vắng, nghĩa là giữ giá trị đang lưu; trường lạ là 400. API Gateway đọc thân vào một bộ đệm cấp sẵn, giải `key_pem` thẳng thành `[]byte` không qua `string` (chuỗi thoát `\uXXXX` trong ô này bị từ chối) và xoá mọi bản chép của thân. Bản đã đưa vào message gRPC gửi đi thì không sửa nữa (`CODING_STANDARDS.md`, "Bí mật trong bộ nhớ"); Integration Service xoá bản nó nhận.

Thân của `GET …/siem` là `{version, host, port, min_severity, enabled, ca, client_certificate, secret_readable}`; `ca` là danh sách và `client_certificate` là một `{subject, not_after}` hoặc `null`; không trả PEM nào. Chưa khai thì `version` là 0. Bản thử có hạn 45 giây ở API Gateway.

Thân của `GET /api/v1/integrations` là `{"siem": {...}}`: trường theo tên ở `SiemStatus`, `state` là `not_configured`, `disabled`, `connected`, `reconnecting` hoặc `secret_required`, mốc giờ chưa có là `null`, `gaps` rỗng là `[]`, `resend` chưa có là `null`. Có `fault` (mục 8) thì `state` là `reconnecting` kèm mã đó ở `last_error_code`, dù kết nối còn mở. SIEM đang tắt thì `down_since` và `oldest_pending_at` là `null`, `pending_messages` là 0, `stale` là `false`. `stale` là nhịp của luồng gửi (hoặc giờ bật, nếu muộn hơn) cũ quá 1 phút theo đồng hồ của service.

Hai tuyến gửi lại có hạn 10 giây ở API Gateway vì tạo lần gửi lại còn hỏi broker. Thân của `POST …/siem/resends` chỉ theo một trong hai dạng: có cả `gap_id` lẫn `from` hay `to`, thân sai khuôn hay trường lạ là 400; `from`, `to` theo RFC3339, mịn tới mili giây, không đọc được là 422 `INVALID`; `gap_id` rỗng cũng là 422. Huỷ không nhận thân: có thân hay `resend_id` không đúng dạng UUID là 400, ID không có là 404 `NOT_FOUND`, huỷ được trả 200 `{}`.

Mọi tuyến: 400 `INVALID_REQUEST`, 401, 403, 503 `TEMPORARILY_UNAVAILABLE` (Integration Service dừng, hoặc `EDR_API_GATEWAY_INTEGRATION_SERVICE_ADDR` rỗng).

## 10. Quyền và kiểm toán

| Quyền | Vai trò | Gồm |
| --- | --- | --- |
| `integrations.read` | Cả ba | Tình trạng, lỗi gần nhất, số chờ, khoảng chưa gửi, tiến độ gửi lại. Không có địa chỉ hay cấu hình |
| `integrations.write` | Administrator, cần phạm vi toàn bộ nhóm | Xem và sửa cấu hình, bản thử, gửi lại, huỷ gửi lại |
| `email_rules.write` | Administrator | Đợt 2 |

Identity & Access thêm các tuyến và quyền trên; lần bị từ chối được nó ghi kiểm toán như mọi tuyến khác. SIEM nhận mọi cảnh báo (Q17), nên không quyền nào lọc theo nhóm và người chỉ được cấp vài nhóm thì không cấu hình được: Integration Service trả `PERMISSION_DENIED`, Gateway trả 403.

| Hành động kiểm toán | `details` (không bao giờ có bí mật) | Ghi cùng giao dịch với |
| --- | --- | --- |
| `integration.siem.save` | Trường đã đổi, host, port, min_severity, enabled, CA (sha256), chứng chỉ phía EDR (sha256). Bị từ chối: `reason_code` là `validation_failed` (kèm tên ô và mã), `version_conflict` hoặc `secret_required` (kèm host, port định chuyển tới) | Cấu hình; lời bị từ chối ghi giao dịch riêng |
| `integration.siem.test` | Mã bản thử, host, port | Giao dịch riêng **trước** khi nối; không ghi được thì không gửi, trả 503 |
| `integration.siem.test_result` | Mã bản thử, `written`, `error_code`; `reason_code` là `error_code` viết thường | Sau khi gửi, bằng `context.WithoutCancel` nên người gọi huỷ yêu cầu không xoá được dấu vết |
| `integration.siem.resend` | `from`, `to`, `gap_id` | `siem_resend` |
| `integration.siem.resend_cancel` | ID lần gửi lại | `siem_resend` |

Lời tạo hay huỷ gửi lại mà service từ chối (ô sai, SIEM đang tắt, đang có lần khác, lần đó đã kết thúc) không đổi gì nên không ghi kiểm toán.

Bản ghi vào `audit_events` rồi `audit_outbox`, gửi lên topic `audit`. `auditcontract` thêm `integration-service` vào danh sách nơi gửi và nơi gửi mốc đầy đủ; Identity & Access nâng cấp trước.

## 11. Trang Tích hợp

Một mục mới **Tích hợp** trên thanh điều hướng, mọi vai trò. Một thẻ cho SIEM; Đợt 2, 3 thêm thẻ.

| Tình huống | Người dùng thấy |
| --- | --- |
| Chưa khai | "Chưa khai SIEM". Administrator thấy form |
| Đang tắt | "Đang tắt", các khoảng chưa gửi |
| Đang gửi | "Đang gửi", lần gửi cuối, số chờ; từng lỗi thì thêm giờ và câu của lỗi gần nhất |
| Đang nối lại | "Không nối được", mã lỗi thành câu, hỏng từ lúc nào, lỗi gần nhất, số chờ, bản chờ cũ nhất |
| Kẹt (`SENDER_STALLED`, `TOPIC_UNREADABLE`) | "Không gửi được", câu của mã, hỏng từ lúc nào, số chờ, bản chờ cũ nhất |
| Nối lại giữa một đợt hỏng (`down_since` còn) | "Đã nối lại, chưa ổn định", câu của lỗi, hỏng từ lúc nào |
| 0 bản chờ mà còn dòng chưa xác nhận | Giờ của dòng cũ nhất, kèm "Đã gửi, SIEM chưa xác nhận" |
| Phải nạp lại khoá | "Không mở được khoá đã lưu, hãy nạp lại chứng chỉ và khoá" |
| Đang gửi lại | "Đang gửi lại khoảng …, đã gửi N dòng, tới …", đang lỗi nối thì thêm "Đang thử lại: …"; nút Huỷ (Administrator) |
| Gửi lại đã kết thúc | "Đã gửi lại xong khoảng …: N dòng đã lên kết nối" (N bằng 0: "không có cảnh báo nào từ mức tối thiểu đang đặt"), "Đã huỷ … sau N dòng" hoặc "Không gửi lại được hết khoảng …" kèm lý do. Chỉ `done` được đọc là xong |
| Khoảng đang mở | "Chưa gửi: từ …, SIEM đang tắt", chưa có nút |
| Khoảng chưa gửi | "Chưa gửi: từ … đến …" và nút **Gửi lại** đúng khoảng đó (Administrator) |
| Khoảng đã gửi lại | "Đã gửi lại: từ … đến …" |
| Khoảng đã mất | "Đã mất: từ … đến …, quá hạn lưu, không gửi lại được" |
| Không lấy được tình trạng (503) | "Không lấy được tình trạng tích hợp", nút thử lại; các trang khác vẫn chạy |
| Số liệu cũ quá 1 phút (`stale`) | "Không rõ tình trạng", câu rằng cảnh báo có thể chưa tới SIEM, và các số của lần cập nhật cuối. Giờ cập nhật luôn hiện |
| Không phải Administrator | Chỉ thẻ tình trạng, không có form hay nút ghi |

Form (Administrator): địa chỉ, cổng (mặc định 6514), mức độ tối thiểu, CA (CA hệ thống, hoặc dán/chọn tệp PEM), chứng chỉ và khoá phía EDR (hiện "Đã lưu" kèm tên và hạn; không hiện lại khoá), công tắc Bật. Lỗi trường hiện tại ô. "Gửi bản thử" chỉ bấm được khi không còn thay đổi chưa lưu. Người khác đã lưu trong lúc đang sửa: báo xung đột, mời tải lại. Đổi địa chỉ, cổng hoặc CA thì form nói trước là phải nạp lại chứng chỉ và khoá. Không chữ nào nói "thành công" hay "SIEM đã nhận".

Dưới thẻ SIEM, Administrator có form **Gửi lại theo khoảng giờ** (hai ô `Từ`, `Đến` theo giờ của trình duyệt, chỉ trong 7 ngày gần nhất), trừ khi chưa khai. Đang tắt thì form và nút **Gửi lại** bị khoá kèm "Bật SIEM để gửi lại."; đang có một lần gửi lại thì cũng khoá. Thẻ tải lại mỗi 5 giây trong lúc gửi lại, trình đọc màn hình chỉ được báo lúc nó kết thúc.

## 12. Hành vi khi lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy |
| --- | --- | --- |
| SIEM ngừng | Bản tin chờ trên topic (tối đa 7 ngày), nối lại giãn tới 30 giây | Đang nối lại; sau 15 phút có cảnh báo |
| SIEM treo, không đọc | Cắt sau nhiều nhất 75 giây (Đ3), gửi lại | Như trên |
| SIEM không đóng kết nối theo yêu cầu | Coi là đứt, gửi lại, nhịp đóng giãn tới 60 phút; bản tin mới vẫn đi | `PEER_NOT_CLOSING`, sau 15 phút có cảnh báo; SIEM thấy bản trùng |
| SIEM hoặc bộ cân tải tự ngắt kết nối sớm | Gửi lại, co nhịp để đóng trước khi bị ngắt | `CONNECTION_LOST` một lúc; hạn dưới 10 giây thì có cảnh báo |
| Redpanda ngừng | Luồng chờ; không nối lại SIEM vì việc này; vòng theo dõi ghi `TOPIC_UNREADABLE` sau khoảng một phút | "Không gửi được"; quá 15 phút có cảnh báo, tới Alert Management khi Redpanda chạy lại |
| Luồng gửi kẹt (lời gọi kho hay broker treo, bản khác đang giữ khoá gửi) | Vòng theo dõi ghi `SENDER_STALLED` sau khoảng hai phút rưỡi | "Không rõ tình trạng" hoặc "Không gửi được"; sau 15 phút có cảnh báo |
| PostgreSQL ngừng | Luồng dừng sau lô đang ghi, thử lại commit; API trả 503; vòng theo dõi không ghi được | Trang báo không lấy được tình trạng; **không** có cảnh báo trong lúc đó (việc mở 6) |
| Integration Service ngừng | Alert Management không bị ảnh hưởng; khởi động lại gửi tiếp | Trang báo không lấy được tình trạng; **không** có cảnh báo (việc mở 6) |
| Alert Management ngừng | SIEM vẫn nhận (đọc topic riêng) | Trang Cảnh báo lỗi; SIEM vẫn có dòng |
| Identity & Access ngừng | Không kiểm được quyền, API trả 503; gửi SIEM vẫn chạy | Không vào được Console |
| Bản tin sai hợp đồng | Bỏ qua, đếm, log | Không có |
| Topic bị tạo lại | Gửi mọi bản ghi của topic mới | SIEM có thể nhận trùng |
| SIEM ngừng quá 7 ngày | Đọc từ bản cũ nhất còn lại, ghi khoảng đã mất | Cảnh báo Cao từ ngày thứ 5; khoảng đã mất ở trang Tích hợp |
| Mạng EDR chưa nhận ra | Không nối ra ngoài | `POLICY_UNREADY` |
| Đồng hồ máy chủ nhảy tới | Dòng chưa xác nhận không bị bỏ | Không có |

## 13. Cấu hình, số đo, triển khai

| Biến | Mặc định | Ghi chú |
| --- | --- | --- |
| `EDR_INTEGRATION_SERVICE_DATABASE_URL` | bắt buộc | Role runtime |
| `EDR_INTEGRATION_SERVICE_KAFKA_BROKERS` | bắt buộc | |
| `EDR_INTEGRATION_SERVICE_GRPC_ADDR` | `:8080` | |
| `EDR_INTEGRATION_SERVICE_INTERNAL_CA_FILE`, `_CERT_FILE`, `_KEY_FILE` | `/etc/edr/internal-tls/…` | mTLS server |
| `EDR_INTEGRATION_SERVICE_SECRET_KEY_DIR`, `_SECRET_KEY_VERSION` | `/etc/edr/integration-key`, `v1` | |
| `EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS` | rỗng | Danh sách CIDR cách nhau bằng dấu phẩy, IPv4 viết dạng IPv4; giá trị sai thì không khởi động. Compose ghép dải `ingress` vào trước giá trị của người vận hành |
| `EDR_INTEGRATION_SERVICE_SYSLOG_HOSTNAME` | `edr-server` | 1–255 ký tự ASCII in được |
| `EDR_API_GATEWAY_ORIGIN` | đã có | Chỉ để chặn địa chỉ của chính server. Rỗng thì bỏ qua; có mà không đọc được tên máy thì không khởi động |
| `EDR_API_GATEWAY_INTEGRATION_SERVICE_ADDR` | rỗng | Rỗng: các tuyến tích hợp trả 503 |

Cửa sổ 5 phút, nhịp đóng sạch 45 giây (giãn tới 60 phút), hạn ghi, hạn chờ đóng và `TCP_USER_TIMEOUT` 30 giây, nhịp theo dõi 10 giây, khoẻ lại 5 phút, ngưỡng 15 phút và 5 ngày, kẹt 2 phút và xác nhận kẹt 30 giây, số liệu cũ 1 phút, tốc độ gửi lại 500 dòng/giây là hằng trong mã; test tiêm đồng hồ, và giá trị ngắn cho các hạn ghi, hạn đóng, hạn dừng, giãn nối lại và nhịp theo dõi qua tuỳ chọn khi dựng.

Số đo: `edr_integration_siem_lines_total{stream}`, `edr_integration_siem_connected`, `edr_integration_siem_pending_messages`, `edr_integration_siem_connect_failures_total{code}`, `edr_integration_siem_skipped_total{reason}` (`severity`, `invalid`, `expired`), histogram `edr_integration_siem_send_delay_seconds` (từ giờ trên topic tới lúc ghi), `edr_integration_siem_alerts_dropped_total{reason}` (`expired`, `unsendable`), `edr_integration_siem_watch_runs_total` (đứng yên khi service còn chạy nghĩa là vòng theo dõi không đọc hay ghi được kho). Prometheus thu từ cổng quản trị như các service khác; có `/healthz`, `/readyz` (chưa sẵn sàng khi không đọc được PostgreSQL quá 1 phút).

**Lab (Compose).** Mạng mới `external` là "mạng của tổ chức". `integration-service` vào `backend`, `data`, `external`. Bộ nhận `siem-receiver` (Filebeat) chỉ vào `external`, có tên `siem.lab`. `scripts/lab-env.sh` sinh CA, chứng chỉ máy chủ `siem.lab` và một chứng chỉ phía EDR vào `deploy/compose/receiver-tls/`, như `store-tls`. Filebeat nhận bằng input `tcp` có `framing: rfc6587` và `ssl`, đọc đầu bằng processor `syslog` (`format: rfc5424`), đọc CEF bằng `decode_cef`, ghi JSON ra tệp trong volume. Mạng `external` đặt `internal: true` nên không ra Internet. Bộ nhận đòi chứng chỉ phía EDR, và đổi `message` thành `event.original` trước `decode_cef` vì processor này đọc trường đó. `make lab-smoke` khai SIEM, gửi thử khi thiếu rồi đủ chứng chỉ, đọc tệp sự kiện của Filebeat, rồi trỏ đích vào `postgres`, `redpanda`, `api-gateway`, loopback, địa chỉ siêu dữ liệu và `.1` của `ingress` và đòi `ADDRESS_BLOCKED`. Máy chủ email (Đợt 2) và nguồn TAXII (Đợt 3) giả lập cũng chỉ vào `external`, nên không ca nào phải nới quy tắc chặn. `lab-smoke` còn dừng bộ nhận để kiểm trang nói hỏng, lùi `down_since` bằng role migration để không phải chờ 15 phút, rồi đòi cảnh báo hệ thống ở Alert Management.

**Redpanda** (`provision.sh`): tài khoản `integration-service`, `idempotentwrite`, đọc `alert`, ghi `alert` và `audit`, đọc và ghi offset của group `edr-integration-service-siem-v1`; `rpk topic alter-config alert --set message.timestamp.type=LogAppendTime` (Đ8). PostgreSQL: `provision integration_service`. Internal CA: thêm cặp server cho `integration-service`.

**Thứ tự nâng cấp:** (1) job của PostgreSQL, Redpanda, Internal CA và khoá; (2) Identity & Access; (3) Alert Management; (4) Integration Service (chưa khai nên chưa gửi gì); (5) API Gateway và Console. `docker compose up` làm đúng thứ tự này bằng `depends_on`.

**Đường lùi:** dừng `integration-service`, hạ API Gateway và Console; database giữ lại. Identity & Access bản cũ đưa bản ghi kiểm toán của service vào `audit_archive_reject` (bản gốc còn trong database của service). Alert Management bản cũ chỉ cho người có toàn bộ nhóm xem hai cảnh báo tích hợp. `LogAppendTime` giữ được.

## 14. Kiểm thử

Seam theo spec: (1) lab, Filebeat ở đầu ra; (2) biên Integration Service: bản tin trên `alert` và gRPC một đầu, máy chủ TLS do test điều khiển đầu kia, PostgreSQL và Redpanda thật, đồng hồ tiêm.

| Seam | Kịch bản | Dấu hiệu đúng |
| --- | --- | --- |
| unit | Dòng CEF theo bộ mẫu ở `alertcontract/testdata/cef/` (tên Máy, số Máy, IoC, 15 Máy) | Đúng từng byte; 15 Máy ra 10 tên, `cn1=15` |
| unit, fuzz | Đầu vào bất kỳ, gồm xuống dòng, gạch đứng, dấu bằng, ký tự điều khiển, chuỗi 4 byte | Một dòng, UTF-8 hợp lệ, ≤ 8.000 byte, trường bỏ đúng thứ tự (Đ4) |
| unit | Chính sách địa chỉ với từng dải ở mục 4.2, gồm IPv4 lồng IPv6 và tên nhiều IP | IP bị chặn không bao giờ được nối; IP nội bộ tổ chức nối được |
| 2 | CA sai, tên sai, hết hạn, đòi chứng chỉ phía EDR | Đúng mã ở mục 4.3 |
| 2 | `127.0.0.1`, `169.254.169.254`, host PostgreSQL; tên đổi sang chúng sau khi lưu | Phía đích không thấy kết nối nào |
| 2 | Lưu với đích mới mà không nạp lại khoá; sửa host thẳng trong database | 422 `SECRET_REQUIRED`; bản mã không mở được (Đ1) |
| 2 | Xoá tệp khoá rồi khởi động lại | Service chạy, `secret_required`, nạp lại thì gửi được |
| 2 | Nạp bí mật mã gỡ đã lưu bằng gói mới | Mở được |
| 2 | Hai lần lưu cùng `version`; kiểm toán lỗi | Lần sau bị từ chối; cấu hình không đổi |
| 2 | Bật, gửi, tắt, gửi thêm, bật | Phần lúc tắt không tới; khoảng chưa gửi đúng; phần trước khi bật không tới |
| 2 | Máy chủ ngừng đọc, giữ kết nối quá 5 phút (đồng hồ tiêm), rồi đứt | Mọi dòng trong bộ đệm được gửi lại (Đ2) |
| 2 | Máy chủ ngừng đọc khi đang gửi nhiều (đầy bộ đệm) và khi chỉ có vài dòng | Cắt sau khoảng 30 giây, và sau nhiều nhất một nhịp cộng 30 giây (Đ3); dừng service lúc đó vẫn thoát trong hạn |
| 2 | Máy chủ không đóng sau FIN, chạy lâu với bản tin mới tới đều | Mọi ID tới ít nhất một lần; nhịp giãn dần; `down_since` không bị xoá; có một cảnh báo |
| 2 | Máy chủ tự ngắt kết nối rảnh sau 60 giây và sau 15 giây; ngắt mọi kết nối sau 10 phút, ngay sau một đợt treo hai giờ | 60 giây: không lần gửi lại nào. Hai ca kia: nhịp co, không mất ID, `down_since` được xoá |
| 2 | Máy chủ gửi `close_notify` rồi RST | Coi là đứt, gửi lại |
| 2 | Đứt lặp lại dày hơn 5 phút một lần (đồng hồ tiêm), giữa hai lần có đóng sạch | Dòng đã hết cửa sổ không được gửi lại nữa; cảnh báo mới vẫn tới |
| 2 | Dòng chưa xác nhận được gửi lại sau hơn 5 phút, đóng sạch rồi đứt | Vẫn được gửi lại thêm lần nữa |
| 2 | Tắt khi còn dòng chưa xác nhận, lúc đang gửi lại và lúc mất kết nối, rồi gửi lại khoảng | Đủ mọi ID |
| 2 | Tắt rồi bật nhanh khi luồng đang kẹt, PostgreSQL ngừng 2 phút; đồng hồ lùi | Không kẹt, khoảng đúng theo offset |
| 2 | Tạo lại topic khi đang chạy | Nhận ra trong một vòng theo dõi, gửi đủ bản mới |
| 2 | Khôi phục PostgreSQL về bản cũ khi một lần gửi lại đang chạy, rồi đứt | Lần đó `done` và SIEM đủ mọi ID |
| 2 | Topic mất đuôi trong lúc tắt, rồi bật | Khoảng cũ `lost`, một khoảng mới gửi lại được |
| 2 | Topic cắt phần đang chờ, và cắt giữa một lần gửi lại | Khoảng `lost` và cảnh báo Cao; lần gửi lại `failed` với `RANGE_EXPIRED` |
| 2 | Topic cùng ID nhưng ngắn lại (cắt đuôi), cả khi còn dòng `siem_sent` thấp hơn cuối mới, rồi có bản mới | Bản mới tới SIEM; có cảnh báo Cao |
| 2 | Huỷ một lần gửi lại khoảng 6 ngày trước khi còn dòng chưa xác nhận, rồi cho SIEM ngừng 5 ngày (đồng hồ tiêm) | Không cảnh báo tồn giả; đúng một cảnh báo Cao khi phần chờ thật đủ 5 ngày |
| 2 | SIEM không nối được ngay từ lúc bật; service bị giết khi đang nối | `down_since` đặt từ lần thất bại đầu; số chờ và tuổi vẫn tăng; có cảnh báo |
| 2 | Đứt giữa lúc đang gửi lại, broker ngừng 6 phút, khởi động lại | Không thiếu ID nào (dòng chỉ xác nhận tới `to_offset`) |
| 2 | Đổi đích khi đang gửi lại | Lần gửi lại `cancelled` với `DESTINATION_CHANGED`; đích cũ không nhận thêm |
| 2 | Bật lần đầu, tắt rồi bật lại trước khi luồng gửi áp lần nào | Gửi từ lần bật đầu |
| 2 | Đóng sạch giữa lúc đang gửi lại, dòng đã xác nhận cũ hơn 5 phút | Phần chưa gửi lại tới còn trong `siem_sent` |
| 2 | Đồng hồ bị chỉnh lùi sau một lần lỗi, rồi đóng sạch | `last_error_at` không còn ở tương lai |
| unit | Huỷ giữa lúc đang nhận ra mạng EDR | Không lưu; lần sau nhận ra đủ |
| 2 | Dán tệp gộp chứng chỉ và khoá vào ô chứng chỉ hoặc ô CA | 422; database không có khoá dạng rõ |
| unit | `host` là `::1%lo`, `::ffff:127.0.0.1%lo` | Từ chối lúc lưu và trong `Control` |
| 2 | Gửi bản thử rồi huỷ yêu cầu giữa chừng; kiểm toán lỗi | Có bản ghi ý định; không ghi được thì không nối |
| 2 | Giết service trước ghi, sau ghi trước commit, sau commit, giữa lần gửi lại (mục 6.5) | Đủ ID; dòng trùng giữ ID; lần gửi lại chạy tiếp |
| 2 | Khôi phục PostgreSQL (`pg_dump`) khi dừng và khi đang chạy; tạo lại topic | Không thiếu ID nào (Đ11) |
| 2 | Bản ghi hỏng xen giữa | Bản sau vẫn tới, số đo tăng |
| 2 | Gửi lại khoảng trong khi bản mới tới; khoảng 8 ngày trước; lần thứ hai; huỷ; tắt SIEM khi đang gửi lại | Bản mới không chậm hơn; bị từ chối đúng lý do; ≤ 500 dòng/giây (Đ7); một bản ghi kiểm toán mỗi lần |
| 2 | SIEM ngừng 14 rồi 16 phút; chập chờn 2 giờ; tồn 5 ngày; tắt SIEM đang hỏng (đồng hồ tiêm) | Không báo; một cảnh báo Trung bình; không thêm cảnh báo cùng ngày; một cảnh báo Cao (Đ6) |
| 2 | Giết service giữa đổi tình trạng và gửi outbox; ghi `alert_outbox` hỏng ngay trong giao dịch đổi cờ | Đúng một cảnh báo, không mất |
| 2 | Bản ghi đang chờ không đọc được; bảng `siem_sent` bị khoá làm luồng không commit được; bản khác giữ khoá gửi | Trang không còn nói đang gửi, `oldest_pending_at` không rỗng; sau 15 phút có cảnh báo Trung bình (đồng hồ tiêm) |
| 2 | Kho từ chối ghi `siem_position` ngay lúc bật, và ghi `siem_sent` sau khi đã nối | Trang không còn nói "Đang gửi" khi phiên bị bỏ; có `down_since`; sau 15 phút có cảnh báo Trung bình |
| 2 | Topic `alert` bị tạo lại sau khi service đã đưa một cảnh báo lên | Cảnh báo sau đó vẫn lên topic mới |
| 2 | Dừng service lúc đang nối, và lúc một câu trên kết nối giữ khoá còn đang chạy | Lần đóng sạch được ghi, không còn dòng chưa xác nhận |
| 2 | Administrator bị giới hạn nhóm xem, sửa cấu hình, gửi thử, gửi lại | Bị từ chối, cấu hình giữ nguyên; vẫn xem được tình trạng |
| unit | Một lô lọt qua sau chỗ kẹt; `down_since` ở tương lai; còn đang nghi | Đợt hỏng không bị xoá; mốc kéo về giờ hiện tại |
| 2 | SIEM không đóng theo, không có gì chờ trên topic, quá 5 ngày | Dòng chưa xác nhận đủ để báo Cao |
| 2 | Tạo lại topic trong lúc SIEM tắt, rồi để quá 5 ngày | Không cảnh báo nào; phần của topic cũ là khoảng đã mất |
| unit | Dòng outbox quá 7 ngày, loại lạ | Bị bỏ, đếm theo lý do, không chặn dòng sau |
| Alert Management | Người giới hạn nhóm mở danh sách | Thấy hai cảnh báo tích hợp, không đổi được trạng thái |
| 2 | SOC Analyst, Read-only gọi tuyến ghi; tìm PEM khoá trong log, bus, kiểm toán, phản hồi | Bị từ chối và có kiểm toán; không thấy |
| 1 | `lab-smoke`: KT-05 gây cảnh báo | Filebeat có đúng một dòng với đúng trường CEF, AlertID mở được cảnh báo ở Console |
| 1 | `lab-siem`, ca 0: 600 bản tin rải đều, bản cuối có tiếng Việt, gạch đứng, dấu bằng, gạch chéo ngược và xuống dòng trong tên tệp | Filebeat đọc đúng trường; p95 ≤ 5 giây từ giờ trên topic, in số đo |
| 1 | `lab-smoke`: khai, gửi thử khi thiếu rồi đủ chứng chỉ phía EDR; tắt, sinh một cảnh báo, bật lại và gửi lại đúng khoảng đó | Sự kiện của Filebeat có đúng trường CEF và đầu syslog; khoá không vào log; khoảng đóng khi bật, gửi lại `done`, cảnh báo của lúc tắt tới đúng một dòng. Dừng bộ nhận: trang nói hỏng kèm số chờ; lùi `down_since` 16 phút thì cảnh báo hệ thống tới Alert Management qua ACL thật; bộ nhận chạy lại thì số chờ về 0 |
| 1 | `lab-console`: khai, gửi thử, tắt, bật, gửi lại, Read-only, bàn phím | Đúng như mục 11 |
| 1 | `lab-upgrade` từ cuối Phase 4 có cảnh báo và danh sách IoC, rồi lùi và lên lại | SIEM chưa khai; luật, cảnh báo và IoC cũ chạy; bật thì chỉ cảnh báo mới tới; lùi thì hệ thống cũ chạy, bản ghi kiểm toán lạ vào `audit_archive_reject`; lên lại thì cấu hình còn và phần lúc lùi được gửi bù |
| 1 | `lab-siem` (mới): 10.000 bản tin tổng hợp do một công cụ lab gửi bằng danh tính `detection-engine`; giết Filebeat rồi Integration Service giữa chừng; Filebeat ngừng tới khi tồn 10.000 rồi chạy lại | Tập ID ở Filebeat bằng tập ID đã gửi; hết tồn ≤ 5 phút; in số đo |

Ca 10.000 bản tin chạy ở `make lab-siem`, project Compose tạm như `lab-events`, có trong `make check` và CI. Ngưỡng Q40 không đạt thì báo số thật cho người dùng, không tự nới. Bài có hai lô 10.000 bản: lô đầu cho ca tồn (bộ nhận dừng, ghi đủ, chạy lại, đo thời gian hết tồn); lô sau cho ca giết (`pause` bộ nhận, ghi, chờ vị trí đã lưu nhích, giết bộ nhận rồi service, chạy lại). Tích hợp cũng kiểm các ca đó với máy chủ TLS của test.

## 15. Tài liệu sửa sau khi duyệt

| Tài liệu | Sửa |
| --- | --- |
| [04.3](../03-kien-truc-backend.md) | 8.1 (Integration Service), 11.7 (dẫn LLD này, địa chỉ bị chặn, đóng sạch), 12.1 (`alert` dùng `LogAppendTime`), 12.2 (database mới), 18 (danh mục) |
| [ADR 0017](../adr/0017-gui-siem-bang-go-trong-integration-service.md) | Thêm hệ quả: đóng sạch định kỳ làm mức xác nhận |
| [06.23](23-danh-tinh-va-quan-tri.md) | 1.2: ba quyền hết là đề xuất |
| [06.19](19-alert-management.md) | 3.2 (hai loại cảnh báo), 6.1 (xem chung), 7 (trường CEF mới) |
| [Danh mục](README.md) | Một dòng cho LLD này |
| `AGENTS.md`, `.golangci.yml`, `scripts/proto-sync.sh` | Container mới, `lab-siem`, cặp proto |

## 16. Thứ tự làm

| Bước | Ticket | Nội dung |
| --- | --- | --- |
| 1 | [02](../../.scratch/phase-5-siem-email-tip/issues/02-dong-cef-co-ten-may-va-gia-tri-ioc.md) | Chuyển hàm CEF sang `alertcontract`, thêm trường và trần; sửa bộ mẫu |
| 2 | [03](../../.scratch/phase-5-siem-email-tip/issues/03-trang-tich-hop.md) | Khung service, database, danh tính, `GetOverview`, trang Tích hợp |
| 3 | [04](../../.scratch/phase-5-siem-email-tip/issues/04-khai-siem-va-gui-ban-thu.md) | `secretbox`, cấu hình, bản thử, Filebeat trong lab |
| 4 | [05](../../.scratch/phase-5-siem-email-tip/issues/05-tu-choi-ket-noi-sai-chung-chi-hoac-vao-edr.md) | Đủ mã lỗi TLS và chính sách địa chỉ |
| 5 | [06](../../.scratch/phase-5-siem-email-tip/issues/06-canh-bao-hien-o-siem.md) | Luồng gửi, bật |
| 6 | [07](../../.scratch/phase-5-siem-email-tip/issues/07-siem-hong-roi-chay-lai-khong-sot.md) | Cửa sổ chưa xác nhận, đóng sạch, `lab-siem` |
| 7 | [08](../../.scratch/phase-5-siem-email-tip/issues/08-tat-bat-lai-va-gui-lai-khoang-gio.md) | Tắt, khoảng chưa gửi, gửi lại |
| 8 | [09](../../.scratch/phase-5-siem-email-tip/issues/09-biet-siem-dang-hong.md) | Theo dõi, cảnh báo hệ thống |
| 9 | [10](../../.scratch/phase-5-siem-email-tip/issues/10-nghiem-thu-dot-1.md) | Nghiệm thu |

## 17. Việc còn mở

| # | Việc | Căn cứ | Ai quyết, khi nào |
| --- | --- | --- | --- |
| 1 | SIEM thật có đóng kết nối theo FIN, có hạn ngắt kết nối dưới 45 giây, nhận dòng 8.000 byte và đòi chứng chỉ phía EDR không | Mục 6.3, 7.3; việc 5.3 của kế hoạch | Người triển khai, khi có SIEM (việc 7.4) |
| 2 | Địa chỉ của máy chủ EDR ngoài địa chỉ Web Console (nhiều card mạng) phải khai bằng `EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS`; tài liệu cài đặt phải nói | Đ9 | Phase 7 |
| 3 | Nhiều bản Integration Service cùng chạy: chỉ một bản gửi nhờ khoá; chưa thử | Mục 6.2 | Khi làm bản nhiều máy |
| 4 | Topic `alert` mất phần đuôi rồi có bản mới vượt qua `next_offset` trước khi service kịp kiểm (service đang dừng lúc đó): so offset không nhận ra, các bản mới nằm dưới `next_offset` không được gửi. Lab một broker; cần nhiều bản sao thì phần đuôi không mất | Mục 6.2 | Khi làm kho bus nhiều máy (việc 7 của kế hoạch) |
| 5 | **Đã đưa vào bản nháp, chưa chốt:** Q15 ghi "kết nối đứt thì gửi lại mọi dòng đã gửi trong 5 phút trước đó". Dòng đã xác nhận mà vừa được gửi lại cũng là dòng "đã gửi trong 5 phút", nhưng tính vậy thì đứt liên tục làm cảnh báo mới không còn tới. Bản nháp tính cửa sổ từ lần gửi được xác nhận (mục 6.3). Cái giá: SIEM đọc dòng gửi lại vào bộ nhớ rồi chết, mà dòng đó đã qua cửa sổ, thì không nhận lại (lần xác nhận trước đó nó đã đóng sạch). Cách khác: gửi cảnh báo mới trên đường riêng, song song với phần gửi lại, mất thứ tự | Mục 6.3 | Người dùng, khi duyệt đợt 1 |
| 6 | Chính Integration Service hay PostgreSQL của nó ngừng: trang báo không lấy được tình trạng, còn **không cảnh báo nào** tới Alert Management, và thời gian đó không tính vào 15 phút. Cũng vậy khi PostgreSQL treo đúng lúc luồng gửi đang khoá dòng `siem_status`: vòng theo dõi chờ khoá; trang vẫn nói "Không rõ tình trạng". Cần giám sát từ ngoài (`edr_integration_siem_watch_runs_total` đứng yên) | Mục 8, 12 | Người dùng, khi thêm cảnh báo Prometheus |
| 7 | SIEM hỏng từng đợt dưới 15 phút, xen giữa là lúc khoẻ đủ 5 phút (đứt 14 phút, chạy 6 phút, lặp mãi): **không bao giờ có cảnh báo**, dù phần lớn thời gian không nhận gì. Không mất dòng, nhưng người trực không biết. Đang làm đúng ticket 09 (hỏng dưới 15 phút không báo). Cách khác: cộng thời gian hỏng trong một cửa sổ trượt | Mục 8 | Người dùng, khi duyệt đợt 1 |
| 8 | SIEM nhận, đóng sạch rồi bỏ dòng (không phân tích được, bộ lọc, đĩa đầy): syslog không xác nhận nên EDR không thấy được, trang nói "Đang gửi". Chỉ phía SIEM kiểm được, ví dụ báo khi nhiều giờ không có sự kiện EDR | Mục 6.3 | Người triển khai, khi có SIEM |
| 9 | SIEM chậm nhưng còn tiến: số chờ tăng dần mà trang nói "Đang gửi"; chỉ có cảnh báo Cao khi bản chờ đủ 5 ngày | Mục 8 | Khi có số đo của SIEM thật (việc mở 1) |
| 10 | Số chờ và cảnh báo tồn đếm cả bản dưới mức tối thiểu mà luồng chưa đọc tới: SIEM hỏng lâu có thể báo Cao dù không bản nào sẽ được gửi. Lệch về phía báo thừa | Mục 8 | Khi có số liệu thật |
| 11 | Nhiều bản trên nhiều máy: phát hiện kẹt so nhịp ghi bằng đồng hồ của máy này với máy khác; lệch quá khoảng 1 phút rưỡi thì báo nhầm hoặc báo chậm. Nhịp nằm ở tương lai thì luồng treo chỉ bị nhận ra khi có bản chờ | Mục 8 | Khi làm bản nhiều máy (việc mở 3) |
| 12 | **Đề xuất của người viết, chưa chốt:** cảnh báo SIEM gộp theo ngày (06.19 mục 5.3), nên đợt hỏng thứ hai trong ngày chỉ tăng số lần của cảnh báo cũ. Cảnh báo cũ đã đóng thì không có cảnh báo mới nào mở; đóng là "Cảnh báo sai" thì cũng không hiện ở bộ lọc "Đã xử lý nhưng còn tiếp diễn". Đề xuất: mỗi đợt hỏng một cảnh báo (ID theo `down_since` thay cho ngày) cho hai loại của SIEM. Phải sửa 06.19 | Mục 8 | Người dùng, khi duyệt đợt 1 |

## 18. Kiểm tra bản nháp

Ngày 28/12/2026.

- **Đã chạy, PostgreSQL 16.16** (container tạm không mạng, đã xoá): DDL mục 5 bằng role migration; bằng role runtime chạy các câu ở mục 6.2, 6.3, 8 và các ràng buộc. Hai lô trong một giây giữ offset nhỏ hơn; dời vị trí sai giá trị đang giữ không đổi dòng nào; phiên mới đóng sạch giữa chừng chỉ xác nhận dòng nằm hẳn trước chỗ đã ghi, dòng chưa gửi lại hết ở lại và phiên sau bắt đầu từ đó; dòng đã xác nhận còn trong 5 phút vẫn được gửi lại; ghi thêm cùng giây làm dòng thành chưa xác nhận; `alert_outbox` đọc và xoá được; khoá lẻ chứng chỉ, bật thiếu offset, khoảng mở thứ hai và lần gửi lại thứ hai bị từ chối; bản ghi kiểm toán tự vào hàng chờ, runtime không xoá được. Khoảng chưa gửi đóng được với giờ lùi; lần gửi lại theo khoảng nhận giờ ngược, theo giờ thì bị từ chối.
- **Đã chạy, buf** trên bản chép của `proto/` thêm khối ở mục 9.1: `lint`, `build`, `breaking` đạt.
- **Review độc lập:** ba vòng và một lượt kiểm lại phần sửa. Vòng một: 10 lỗi, nặng nhất là SIEM không đóng kết nối làm kẹt, SIEM hỏng mà không có cảnh báo, địa chỉ IPv6 có vùng lách chặn, khoá riêng lưu dạng rõ khi dán nhầm PEM. Vòng hai: 5 lỗi mất dữ liệu hoặc kẹt, không còn lỗi quyền (khoảng chưa gửi theo giờ, nhịp đóng chỉ giãn mà không co, topic tạo lại hay cắt lúc đang chạy). Vòng ba, chỉ phần máy trạng thái: 2 lỗi nhỏ. Lượt kiểm lại: 1 chỗ của lỗi offset vượt cuối topic, đã sửa đúng theo đề xuất. Mỗi lỗi đã sửa có ca ở mục 14.
- **Chưa chạy:** Filebeat (cấu hình input, `decode_cef` và tên trường đầu ra; kiểm ở ticket 04); `LogAppendTime` trên Redpanda (ticket 06); hành vi đóng kết nối và `TCP_USER_TIMEOUT` (test ở ticket 07); chưa có mã Go.
- **Sau khi viết khung (ticket 03, 28/12/2026):** DDL mục 5 nằm ở migration `00001` và chạy qua test tích hợp; khối Protobuf mục 9.1 khớp `proto/` qua `make proto-sync`.
- **Sau bản thử (ticket 04, 28/12/2026):** Filebeat 9.5.9 chạy trong container không mạng với cấu hình của lab và bộ gửi thật: thiếu chứng chỉ phía EDR thì `TLS_CLIENT_CERT_REQUIRED`, đủ thì đóng sạch, sự kiện ra tệp có `cef.name`, `cef.extensions.externalId`, `cef.extensions.message`, `cef.device.*`, `log.syslog.hostname`, `appname` và `msgid` (tệp đầu ra chậm khoảng 10 giây). Đường qua Compose (`lab-smoke`) chờ CI chạy.
- **Sau chính sách địa chỉ (ticket 05, 28/12/2026):** test đơn vị với card mạng và DNS giả, test tích hợp qua gRPC và qua cả dịch vụ đang chạy; các ca của mục 4.2 kiểm ở phía đích. Đọc card mạng và bảng định tuyến thật chỉ kiểm được trên máy chạy test; đường qua Compose (`lab-smoke` với `postgres`, `redpanda`) chờ CI chạy.
- **Sau luồng gửi (ticket 06, 28/12/2026):** test tích hợp chạy luồng gửi với PostgreSQL, Redpanda v26.3.1 và máy chủ TLS của test. `message.timestamp.type=LogAppendTime` đặt bằng `rpk topic alter-config` trên Redpanda v26.3.1: bản ghi mang giờ 1970 nhận giờ của broker. Filebeat 9.5.9 với processor của lab (container không mạng, không TLS) đọc đúng tên luật có tiếng Việt, gạch đứng, gạch chéo ngược và dấu bằng, tên tệp có xuống dòng, và cảnh báo hệ thống không gắn Máy; tên luật không tới được SIEM kèm xuống dòng vì hợp đồng đã đổi nó thành dấu cách. Phần mới của `lab-smoke` chờ CI chạy.
- **Sau phần gửi lại (ticket 07, 28/12/2026):** test tích hợp với PostgreSQL, Redpanda v26.3.1 và máy chủ TLS của test, chạy lặp với `-race` và trên 2 CPU: 10.000 bản tin tồn hết trong 3–5 giây; giết tiến trình gửi khi vị trí đã lưu khoảng 4.000 mà bộ nhận mới có khoảng 1.000 ID thì chạy lại đủ 10.000 ID; dừng khi đang kẹt ghi thoát sau khoảng một phần tư ngân sách. `TCP_USER_TIMEOUT` đọc lại được 30.000 ms trên socket, và với giá trị 1 giây thì đầu nhận ngừng đọc làm kết nối hỏng (`ETIMEDOUT`). `make lab-siem` chưa chạy ở máy viết mã, chờ CI; mới kiểm riêng khuôn bản tin của nó (`alertcontract.Decode` đọc được), cờ `-E` của Filebeat 9.5.9, cấu hình Compose sau khi ghép override, và `docker kill` giết được container đang `pause`.
- **Sau tắt, bật lại và gửi lại (ticket 08, 28/12/2026):** test tích hợp với PostgreSQL, Redpanda v26.3.1 và máy chủ TLS của test, xét theo ID tới bộ nhận: tắt lúc còn dòng chưa xác nhận rồi gửi lại khoảng thì đủ ID; theo giờ đúng mức tối thiểu; bản mới không chậm đi khi đang gửi lại; giết tiến trình thì chạy tiếp; topic hết hạn giữa chừng thì `failed`. Trang Tích hợp kiểm bằng vitest và Playwright với API giả. Phần mới của `lab-smoke` chỉ kiểm cú pháp và biểu thức `jq` ở máy viết mã, chờ CI chạy.
- **Sau biết SIEM hỏng (ticket 09, 28/12/2026):** test tích hợp với PostgreSQL, Redpanda v26.3.1 và máy chủ TLS của test, các mốc bằng đồng hồ tiêm: hỏng 14 phút không báo, quá 15 phút đúng một cảnh báo Trung bình; chập chờn không sinh loạt; SIEM không đóng theo vẫn có cảnh báo; SIEM tắt không báo, kể cả khi topic tạo lại lúc đó; tồn 5 ngày một cảnh báo Cao, dòng gửi lại không tính; bản ghi không đọc được, luồng chờ khoá gửi và luồng kẹt ở database đều không còn "Đang gửi"; giết service quanh lúc đưa outbox vẫn một cảnh báo. Tài khoản giới hạn nhóm xem được (test Alert Management). Trang Tích hợp kiểm bằng vitest và Playwright với API giả. Chưa thử: Redpanda ngừng hẳn (hành vi ở mục 12 suy từ mã). Phần mới của `lab-smoke` mới kiểm cú pháp, chờ CI chạy.
- **Nghiệm thu Đợt 1 (ticket 10, 28/12/2026):** thêm test tích hợp cho tên đổi sang địa chỉ bị chặn khi luồng đang gửi, khôi phục bản sao cũ (cấu hình và vị trí lùi, gửi lại trùng ID) và lần gửi lại còn `running` trong bản sao. Ca gõ bàn phím của `lab-console` chạy được với API giả ở máy phát triển. Cấu hình Filebeat với `lab.read_at_ms` và các hàm đo của `lab-siem` chạy được với Filebeat 9.5.9 trong container rời. **Chưa chạy trên lab Compose:** bước mới của `lab-smoke`, ca 0 của `lab-siem`, `phase5.spec.ts` và `lab-upgrade-phase5-dot1.sh`; chờ CI.

## 19. Email (Đợt 2): mục tiêu và ranh giới

Mục 19–32 là phía gửi của phần email, Đợt 2 của Phase 5 ([ticket 11](../../.scratch/phase-5-siem-email-tip/issues/11-lld-email.md)). Quy tắc và việc quyết định cảnh báo nào cần email ở [06.19 mục 16–29](19-alert-management.md#16-email-mục-tiêu-và-ranh-giới), kèm [ví dụ xuyên suốt](19-alert-management.md#17-email-ví-dụ-xuyên-suốt) dùng chung. **Bản nháp, đã review độc lập một lượt và sửa theo, chưa review lại, chưa duyệt.** Phần đã duyệt của tài liệu này (mục 1–18) không đổi.

Integration Service giữ cấu hình máy chủ email (SMTP), hàng chờ, việc gửi và lịch sử gửi. Nó không xét quy tắc và không đọc database của Alert Management.

**Phần dễ sai nhất** là gửi bằng một giao thức mà câu "đã nhận" có thể mất trên đường về (mục 22), và không để một cảnh báo nằm mãi trong hàng chờ mà không ai biết (mục 24).

Ngoài phạm vi: đọc thư trả lại (bounce), ký DKIM, đính kèm, thư HTML, OAuth2 (Q37).

### 19.1 Đã chốt

| Q (Phase 5) | Điều đã chốt | Ở đâu |
| --- | --- | --- |
| Q7 | Nghiêm trọng gửi ngay. Mức khác gom 5 phút (chỉnh 1–5) thành một email cho mỗi quy tắc. Quá 10 email gửi ngay trong 10 phút thì phần sau cũng gom | 22.1 |
| Q9 | Thư ghi tên luật, mức độ, Máy, nhóm, số lần, giờ và liên kết Console dựng từ `EDR_API_GATEWAY_ORIGIN`. Không ghi IP, tài khoản, đường dẫn, mã băm | 23 |
| Q19 | Cảnh báo hệ thống mức Trung bình khi SMTP hỏng quá 15 phút | 24 |
| Q21 | Máy chủ email hỏng thì thử lại 24 giờ, khi thông thì gộp phần chờ thành một email cho mỗi quy tắc; quá 24 giờ ghi "không gửi được"; lịch sử giữ 30 ngày | 22.3, 22.5 |
| Q28, Q29 | TLS bắt buộc; chặn loopback, link-local và mạng EDR | 21.1 |
| Q36 | Cảnh báo đã đóng trước lúc gửi thì bỏ khỏi email gom; email rỗng không gửi | 22.2 |
| Q37, Q39 | Tên và mật khẩu, hoặc không đăng nhập. Bí mật mã hoá bằng tệp khoá | 21.3 |
| Q40 | Lab: cảnh báo Nghiêm trọng tới máy chủ thư giả p95 ≤ 60 giây; giết Alert Management và Integration Service lúc đang gửi không mất thư, chỉ trùng khi dừng giữa lúc máy chủ nhận và lúc ghi "đã gửi" | 29 |

### 19.2 Điểm duyệt của phần gửi

Đề xuất của người viết, chưa chốt. Đ13–Đ19 ở [06.19 mục 16.2](19-alert-management.md#162-điểm-duyệt-của-phần-quy-tắc).

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ20 | TLS ngay (cổng 465) hoặc STARTTLS **bắt buộc** (587, 25). Máy chủ không nhận STARTTLS thì lỗi, không bao giờ gửi rõ. Không dùng chứng chỉ phía EDR cho SMTP | Kẻ đứng giữa gỡ STARTTLS là đọc được mật khẩu và nội dung cảnh báo |
| Đ21 | SMTP có công tắc Bật như SIEM. Chưa khai hay đang tắt thì email **xếp hàng chờ**, quá 24 giờ ghi "không gửi được", và chờ quá 15 phút thì có cảnh báo hệ thống | Bỏ ngay lúc chưa bật thì quy tắc đặt trước khi khai máy chủ mất cảnh báo trong im lặng |
| Đ22 | Trần 10 email gửi ngay trong 10 phút tính **cho mỗi quy tắc** | Tính chung cả hệ thống thì một quy tắc ồn đẩy cảnh báo Nghiêm trọng của đội khác vào email gom, chậm tới 5 phút. Cái giá: R quy tắc cùng khớp thì tối đa 10 × R thư trong 10 phút |
| Đ23 | Cửa sổ gom bắt đầu lúc Integration Service lưu cảnh báo đầu tiên của quy tắc mà chưa có cửa sổ đang mở. Một email liệt kê tối đa 100 cảnh báo, phần còn lại đếm theo mức độ. Đang bị giữ lại thì cảnh báo Nghiêm trọng kéo hạn cửa sổ về bây giờ | Tính từ lúc khớp thì hàng chờ bên Alert Management làm cửa sổ hết hạn ngay khi tới. Không trần thì một đợt 10.000 cảnh báo thành một thư vài MB, máy chủ thư từ chối và mất cả |
| Đ24 | Sau mỗi lượt gửi hỏng, mỗi quy tắc còn **một** thư đang thử lại: mọi phần chưa được xác nhận dồn vào đó, kể cả phần máy chủ có thể đã nhận, thử lại giãn 10 tới 60 giây. Mỗi cảnh báo trong thư nhớ địa chỉ nào đã nhận; mỗi lượt gửi chỉ mang phần người nhận còn thiếu. `Message-ID` theo nội dung. Thư chưa thử lần nào được gửi trước thư đang thử lại: ba trong bốn worker ưu tiên thư mới, và một quy tắc được gửi cùng lúc một thư mới với một thư đang thử lại | Giữ riêng từng thư có thể đã tới thì một người nhận lỗi tạm làm thư chất đống, cảnh báo Nghiêm trọng mới chờ sau chúng, và hết sự cố là một loạt thư (trái Q21, ticket 16). Gộp mà gửi cùng một nội dung cho mọi người nhận thì người đã nhận bị nhận lại cả đống nợ của người khác |
| Đ25 | Người nhận lấy theo quy tắc **lúc gửi**; người mới thêm nhận phần thư đang chờ còn nợ. Sửa, tắt hay xoá quy tắc không huỷ email đã xếp; muốn chặn một địa chỉ thì sửa danh sách trước | Chốt người nhận lúc khớp thì gỡ một địa chỉ sai không chặn được thư đang chờ |
| Đ26 | "Không gửi được" nghĩa là 15 phút không thư nào tới được ai, kể cả khi máy chủ từ chối mọi người nhận; thêm một lượt thăm dò 5 phút một lần. Tên cảnh báo "Không gửi được email" (rộng hơn câu chữ Q19) | Chỉ xét lỗi nối thì sai địa chỉ hay cấm chuyển tiếp làm mất thư mà không ai biết |
| Đ27 | Lịch sử thêm kết quả **"bỏ vì cảnh báo đã đóng"** và thư báo nhóm bị xoá (ticket 17 nêu năm kết quả). Thư chờ quá 24 giờ (Q21) ghi **"không gửi được"**, lý do `EXPIRED`; "bỏ vì quá cũ" chỉ dành cho bản tin đã quá 24 giờ lúc tới (Q35) | Cảnh báo bị lọc theo Q36 biến khỏi lịch sử, không trả lời được "vì sao tôi không nhận thư". Ghi thư hết hạn là "quá cũ" thì một lần máy chủ thư hỏng trông như dữ liệu cũ và không được đếm là lỗi |
| Đ28 | Khôi phục PostgreSQL của Integration Service: thư chờ trong bản sao lưu được đánh dấu "có thể trùng" rồi gửi; đối soát giao lại phần mất (mục 22.6) | Không đánh dấu thì thư trùng mà lịch sử nói "đã gửi"; bỏ hết thư chờ thì mất cảnh báo |
| Đ29 | Giờ trong thư theo `EDR_INTEGRATION_SERVICE_TIMEZONE`, mặc định `Asia/Ho_Chi_Minh` | Ghi UTC thì người trực đọc lệch 7 giờ |
| Đ30 | Cấu hình SMTP, quy tắc email và lịch sử gửi chỉ cho Administrator **có phạm vi toàn bộ nhóm**, như `groups.write` và `policies.write` ([9.3 Đ13](09-03-gui-xuong-agent.md), người dùng đã chốt) | Administrator bị giới hạn nhóm tự gửi được cảnh báo của nhóm khác tới hộp thư của mình |
| Đ31 | Mọi lỗi ở đường (nối, TLS, chào, đăng nhập, `MAIL FROM`) và lỗi người nhận mã `5.7.x` (cấm chuyển tiếp, chính sách) là **tạm thời**, thử lại tới 24 giờ | Cấu hình sai phía máy chủ thư biến mọi cảnh báo thành "không gửi được" vĩnh viễn trong vài phút, sửa xong không còn gì để gửi |
| Đ34 | Sau dấu chấm kết thúc chờ trả lời **10 phút** ([RFC 5321 mục 4.5.3.2.6](https://www.rfc-editor.org/rfc/rfc5321#section-4.5.3.2.6)). Một cảnh báo chịu nhiều nhất **3 lượt** không rõ đã tới chưa; sau đó không gửi nữa, lịch sử ghi `DELIVERY_UNKNOWN`. Lượt không rõ tính là hỏng, nên 15 phút không thư nào tới được ai thì có cảnh báo hệ thống | Hạn 2 phút với máy chủ luôn trả lời chậm thì mỗi phút một bản, gần 480 bản trong 24 giờ |
| Đ35 | Một goroutine giữ khoá gửi làm mọi việc ghi; lỗi kho tạm thì bỏ cả phiên, nhả khoá, giành lại. Lỗi kho vĩnh viễn của một thư kết thúc riêng thư đó | Giao dịch ghi kết quả hỏng một lần mà phiên còn sống thì thư kẹt `sending` mãi, không đi, không hết hạn, không cảnh báo |

## 20. Email: dữ liệu

Migration `internal/integrationservice/migrations/00002_email.sql`, chỉ thêm bảng. Mọi mốc giờ dùng để xét cửa sổ do code truyền vào từ đồng hồ tiêm (`CODING_STANDARDS.md`, "Đồng hồ tiêm vào").

Ba khái niệm mà cả mục 22 dựa vào:

- **Thư** (dòng `email`) là một gói cảnh báo của một quy tắc. Thư chưa xong có ba loại: gửi ngay chưa thử, **cửa sổ gom** (chưa thử, đang nhận thêm) và **thư đang thử lại**. Sau mỗi lượt gửi, mỗi quy tắc còn nhiều nhất một thư đang thử lại.
- **Nợ**: mỗi cảnh báo trong thư nhớ địa chỉ nào đã nhận (`got`) và địa chỉ nào bị từ chối hẳn (`refused`). Một người nhận hiện tại của quy tắc còn "nợ" cảnh báo khi không nằm ở cả hai. Mỗi lượt gửi chỉ mang phần còn nợ, nên gộp thư không làm ai nhận lại cái đã có.
- **Đã có email** (`holds`): dòng chặn cặp quy tắc và cảnh báo khỏi email thứ hai (Q6). Dòng ghi việc bỏ mà chưa ai nhận thì không chặn (Đ33).

```sql
-- Máy chủ email, đúng một dòng. Chỉ API ghi.
CREATE TABLE smtp_config (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1), -- Một máy chủ; CHECK chặn dòng thứ hai.
  version bigint NOT NULL CHECK (version >= 1), -- Tăng mỗi lần lưu; người lưu dựa trên bản cũ bị từ chối.
  host text NOT NULL CHECK (char_length(host) BETWEEN 1 AND 253), -- Tên máy hoặc IP; cũng là tên chứng chỉ phải khớp.
  port integer NOT NULL CHECK (port BETWEEN 1 AND 65535), -- Thường 465, 587 hay 25.
  tls_mode text NOT NULL CHECK (tls_mode IN ('implicit', 'starttls')), -- Cách lên TLS (Đ20).
  ca_pem text, -- CA nội bộ; NULL thì tin CA hệ thống.
  username text CHECK (char_length(username) BETWEEN 1 AND 254), -- NULL: không đăng nhập (Q37).
  password_sealed bytea, -- Mật khẩu đã mã hoá (mục 21.3).
  key_version text, -- Tệp khoá đã dùng.
  from_address text NOT NULL CHECK (char_length(from_address) BETWEEN 3 AND 254), -- Địa chỉ gửi và MAIL FROM.
  enabled boolean NOT NULL DEFAULT false, -- false: email xếp hàng chờ (Đ21).
  updated_at timestamptz NOT NULL, -- Lần lưu gần nhất.
  updated_by uuid NOT NULL, -- Người lưu.
  CHECK ((username IS NULL) = (password_sealed IS NULL)), -- Tên và mật khẩu đi cặp.
  CHECK ((password_sealed IS NULL) = (key_version IS NULL))
);

-- Tình trạng gửi, đúng một dòng. Luồng gửi, vòng theo dõi và API ghi.
CREATE TABLE smtp_status (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1), -- Một dòng.
  last_success_at timestamptz, -- Lần gần nhất máy chủ nhận một thư.
  last_probe_at timestamptz, -- Lần thăm dò gần nhất.
  link_failing_since timestamptz, -- Không nối hay đăng nhập được từ lúc nào; NULL: đường đang thông.
  delivery_failing_since timestamptz, -- Lần thử đầu tiên không tới được ai kể từ lần thành công gần nhất.
  healthy_since timestamptz, -- Không còn gì hỏng từ lúc nào.
  last_error_code text NOT NULL DEFAULT '', -- Mã ở mục 21.2; không bao giờ là câu của máy chủ.
  last_error_at timestamptz, -- Giờ của mã trên.
  alerted boolean NOT NULL DEFAULT false, -- true: đã xếp cảnh báo hệ thống cho đợt này.
  updated_at timestamptz NOT NULL DEFAULT clock_timestamp() -- Nhịp của vòng theo dõi; cũ quá 1 phút là "không rõ".
);
INSERT INTO smtp_status (id) VALUES (1);

-- Phiên bản quy tắc đang giữ, đúng một dòng (Đ32). Khoá nó đầu tiên trong mỗi lần nhận, nên hai lần nhận không chen nhau.
CREATE TABLE email_rules_seen (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1), -- Một dòng.
  version bigint NOT NULL DEFAULT 0 -- Bộ đếm của Alert Management ở lần áp gần nhất; danh sách nhỏ hơn bị bỏ.
);
INSERT INTO email_rules_seen (id) VALUES (1);

-- Bản chép phần của quy tắc mà việc gửi cần. Alert Management ghi đè qua mỗi lần giao.
CREATE TABLE email_rule_copy (
  rule_id uuid PRIMARY KEY, -- ID quy tắc; khoá dòng này tuần tự hoá mọi thay đổi thư của quy tắc.
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100), -- Tên để ghi trong thư.
  recipients text[] NOT NULL CHECK (cardinality(recipients) BETWEEN 1 AND 20), -- Người nhận hiện tại (Đ25).
  digest_minutes smallint NOT NULL CHECK (digest_minutes BETWEEN 1 AND 5) -- Độ dài cửa sổ gom.
);

-- Một thư, hoặc một dòng ghi vì sao không có thư. Đây cũng là lịch sử gửi.
CREATE TABLE email (
  email_id uuid PRIMARY KEY, -- Phần đầu của Message-ID (mục 23).
  rule_id uuid NOT NULL REFERENCES email_rule_copy, -- Quy tắc; bản chép không bao giờ xoá.
  rule_name text NOT NULL, -- Tên lúc tạo; đổi tên hay xoá quy tắc không đổi lịch sử.
  kind text NOT NULL CHECK (kind IN ('immediate', 'digest', 'notice', 'dropped')), -- Gửi ngay, gom, báo nhóm mất, ghi việc bỏ.
  state text NOT NULL -- Mục 22.4.
    CHECK (state IN ('waiting', 'sending', 'committing', 'sent', 'failed', 'too_old', 'closed')),
  notice_group text, -- Tên nhóm không còn; chỉ có ở thư báo.
  absorbing boolean NOT NULL DEFAULT false, -- true: cửa sổ gom đang mở, cảnh báo mới dồn vào.
  possibly_duplicate boolean NOT NULL DEFAULT false, -- true: có người có thể nhận hai lần.
  created_at timestamptz NOT NULL, -- Giờ tạo; thứ tự lịch sử và trần 10 thư trong 10 phút.
  due_at timestamptz NOT NULL, -- Sớm nhất được gửi: hết cửa sổ gom hay hết lúc giãn.
  claimed_at timestamptz, -- Lúc giành cho lượt đang gửi; để phát hiện thư kẹt.
  attempts integer NOT NULL DEFAULT 0, -- Số lượt đã giành để gửi; cũng là thẻ rào của lượt gửi.
  error_code text NOT NULL DEFAULT '', -- Lỗi của lượt gần nhất, hoặc lý do bỏ.
  finished_at timestamptz, -- Có khi và chỉ khi đã kết thúc; hạn lưu 30 ngày tính từ đây.
  CHECK ((state IN ('sent', 'failed', 'too_old', 'closed')) = (finished_at IS NOT NULL)),
  CHECK (NOT absorbing OR (state = 'waiting' AND attempts = 0)), -- Thư đã thử không còn là cửa sổ gom.
  CHECK ((kind = 'notice') = (notice_group IS NOT NULL)),
  CHECK (kind <> 'dropped' OR state IN ('failed', 'too_old', 'closed'))
);
CREATE UNIQUE INDEX email_absorbing ON email (rule_id) WHERE absorbing; -- Nhiều nhất một cửa sổ gom cho mỗi quy tắc.
CREATE INDEX email_due ON email (due_at) WHERE state = 'waiting'; -- Luồng gửi và đợt quét hạn.
CREATE INDEX email_open ON email (rule_id) WHERE state = 'waiting'; -- Tìm thư chờ của một quy tắc để gộp.
CREATE INDEX email_claimed ON email (claimed_at) WHERE state IN ('sending', 'committing'); -- Thư kẹt.
CREATE INDEX email_history ON email (created_at DESC, email_id DESC); -- Lịch sử, phân trang theo khoá.
CREATE INDEX email_rule_history ON email (rule_id, created_at DESC); -- Lọc theo quy tắc, đếm thư gửi ngay.
CREATE INDEX email_finished ON email (finished_at) WHERE finished_at IS NOT NULL; -- Dọn theo hạn.

-- Một cảnh báo đã khớp một quy tắc, nằm trong một thư.
CREATE TABLE email_item (
  item_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, -- Khoá riêng: một cặp có thể có thêm dòng bỏ cũ.
  email_id uuid NOT NULL REFERENCES email ON DELETE CASCADE, -- Thư (hay dòng bỏ) đang chứa nó.
  rule_id uuid NOT NULL, -- Quy tắc.
  alert_id bytea NOT NULL CHECK (octet_length(alert_id) = 32), -- ID cảnh báo 32 byte.
  holds boolean NOT NULL, -- true: cặp này "đã có email" (Q6); false: dòng bỏ chưa tới ai (Đ33).
  severity_id smallint NOT NULL CHECK (severity_id BETWEEN 2 AND 5), -- Mức, chỉ tăng.
  detection_name text NOT NULL CHECK (char_length(detection_name) BETWEEN 1 AND 200), -- Tên luật.
  machine_count integer NOT NULL CHECK (machine_count >= 0), -- Tổng số Máy lúc khớp.
  hostnames text[] NOT NULL CHECK (cardinality(hostnames) <= 10), -- Tên tối đa 10 Máy.
  group_names text[] NOT NULL CHECK (cardinality(group_names) <= 10), -- Tên nhóm của các Máy đó.
  event_count bigint NOT NULL, -- "Số lần" lúc khớp.
  first_seen_at timestamptz NOT NULL, -- Giờ phát sinh đầu.
  last_seen_at timestamptz NOT NULL, -- Giờ phát sinh cuối.
  matched_at timestamptz NOT NULL, -- Lúc khớp, đồng hồ của Alert Management; chỉ để hiển thị.
  expires_at timestamptz NOT NULL, -- Đồng hồ Integration Service: lúc nhận cộng 24 giờ trừ tuổi Alert Management gửi kèm.
  topic_at timestamptz, -- Giờ broker nhận bản tin, để đo độ trễ; NULL khi không qua topic.
  closed boolean NOT NULL, -- Cảnh báo đang đóng (Q36).
  got text[] NOT NULL DEFAULT '{}', -- Địa chỉ máy chủ đã nhận thư có cảnh báo này.
  refused text[] NOT NULL DEFAULT '{}', -- Địa chỉ bị từ chối hẳn cho cảnh báo này.
  unknown_count smallint NOT NULL DEFAULT 0, -- Số lượt không rõ đã tới chưa; 3 thì thôi (Đ34).
  in_attempt boolean NOT NULL DEFAULT false -- true: nằm trong nội dung của lượt đang gửi.
);
CREATE UNIQUE INDEX email_item_pair ON email_item (rule_id, alert_id) WHERE holds; -- Chốt cuối của Q6.
CREATE INDEX email_item_key ON email_item (rule_id, alert_id); -- Đối soát tính cả dòng bỏ.
CREATE INDEX email_item_email ON email_item (email_id); -- Dựng nội dung, gộp, xoá theo thư.

-- Người nhận của một thư và kết quả từng người.
CREATE TABLE email_recipient (
  email_id uuid NOT NULL REFERENCES email ON DELETE CASCADE, -- Thư.
  address text NOT NULL CHECK (char_length(address) BETWEEN 3 AND 254 AND address = lower(address)), -- Chữ thường.
  state text NOT NULL -- pending: còn nợ; accepted: đã nhận đủ; rejected: bị từ chối hẳn; removed: đã gỡ khỏi quy tắc khi còn nợ.
    CHECK (state IN ('pending', 'accepted', 'rejected', 'removed')),
  smtp_code integer, -- Mã ba chữ số của máy chủ; NULL khi chưa tới lượt.
  detail text NOT NULL DEFAULT '', -- Mã cố định ở mục 21.2.
  tried_at timestamptz, -- Lượt gần nhất gửi cho người này; chọn người chờ lâu nhất trước.
  PRIMARY KEY (email_id, address)
);
CREATE INDEX email_recipient_address ON email_recipient (address, email_id); -- Tìm lịch sử theo người nhận.

GRANT SELECT, INSERT, UPDATE ON smtp_config, email_rule_copy TO integration_service_runtime; -- Không xoá.
GRANT SELECT, UPDATE ON smtp_status, email_rules_seen TO integration_service_runtime; -- Dòng đã có từ migration.
GRANT SELECT, INSERT, UPDATE, DELETE ON email, email_item, email_recipient TO integration_service_runtime; -- Gộp và dọn cần xoá.
```

`Down` xoá bảy bảng theo thứ tự ngược. `alert_outbox` của `00001` nhận thêm `connection = 'smtp'`, không đổi lược đồ.

## 21. Email: kết nối tới máy chủ

### 21.1 TLS và đăng nhập

Đi qua `outbound.Dialer` như SIEM, nên địa chỉ bị chặn của mục 4.2 và `TCP_USER_TIMEOUT` áp nguyên. `Dialer` cần hai thay đổi:

- **Không đọc thử sau bắt tay.** Máy chủ SMTP chào trước; bước đọc thử của mục 4.1 sẽ nuốt mất lời chào. Với SMTP, lỗi bắt tay muộn tự lộ ở lần đọc đầu.
- **Nối TCP rõ** (`DialPlain`) cho STARTTLS, cùng kiểm địa chỉ.

Dùng `net/smtp` của thư viện chuẩn:

1. Chế độ `implicit`: bắt tay TLS rồi mới đọc lời chào. Chế độ `starttls`: đọc lời chào, `EHLO`, đòi phần mở rộng `STARTTLS` (không có thì `STARTTLS_UNAVAILABLE`), rồi `StartTLS`. Byte máy chủ gửi thêm trước bắt tay bị bỏ cùng bộ đệm cũ, nên không chèn được lệnh vào phiên đã mã hoá.
2. Cấu hình TLS như mục 4.1: từ TLS 1.2, `ServerName` là `host`, CA đã khai hoặc CA hệ thống, không có tuỳ chọn bỏ kiểm.
3. `EHLO` dùng tên máy của `EDR_API_GATEWAY_ORIGIN`.
4. Có `username` thì chỉ đăng nhập **sau** TLS, bằng `PLAIN`, không có thì `LOGIN`; máy chủ không nêu cơ chế nào trong hai thì `AUTH_UNSUPPORTED`, không gửi tiếp mà không đăng nhập. Cơ chế đăng nhập tự viết nhận mật khẩu là `[]byte` để `clear` được; `smtp.PlainAuth` đòi `string` nên không dùng.

Nối có hạn 10 giây; từ lúc nối tới lúc ghi xong dấu chấm kết thúc có hạn 2 phút đặt trên kết nối. Sau dấu chấm, hạn đặt lại **10 phút** chờ trả lời (Đ34): RFC 5321 mục 4.5.3.2.6 nêu mức đó vì hết giờ sớm ở bước này thường sinh nhiều bản. Huỷ ngữ cảnh thì đóng kết nối. Một phiên dài nhất khoảng 12 phút.

### 21.2 Mã lỗi

Không lưu, không hiện câu trả lời của máy chủ thư: nó thường chứa địa chỉ và IP. Lưu mã cố định và mã SMTP ba chữ số.

| Bước | Trả lời | Mã | Xử lý |
| --- | --- | --- | --- |
| Nối, TLS | lỗi | các mã của mục 4.3, thêm `STARTTLS_UNAVAILABLE` | Tạm thời, lỗi đường |
| Lời chào, `EHLO` | khác 2xx | `SMTP_GREETING_FAILED` | Tạm thời, lỗi đường |
| Đăng nhập | không có cơ chế; bị từ chối | `AUTH_UNSUPPORTED`; `AUTH_FAILED` | Tạm thời, lỗi đường |
| `MAIL FROM` | khác 2xx | `SENDER_REJECTED` | Tạm thời, lỗi đường (Đ31) |
| `RCPT TO` | 4xx, hoặc 552 | `SMTP_TEMPORARY` | Tạm thời cho người đó |
| `RCPT TO` | 5xx kèm `5.7.x` | `RELAY_DENIED` | Tạm thời cho người đó (Đ31) |
| `RCPT TO` | 5xx khác | `RECIPIENT_REJECTED` | Bỏ người đó |
| `DATA`, sau dấu chấm | 4xx | `SMTP_TEMPORARY` | Tạm thời; máy chủ chưa nhận |
| `DATA`, sau dấu chấm | 5xx | `MESSAGE_REJECTED` | Vĩnh viễn |
| Sau dấu chấm | đứt hay quá hạn | `CONNECTION_LOST` | Không biết: thử lại, có thể trùng, tối đa 3 lượt (Đ34) |

Mã ngoài phiên: `EXPIRED` (chờ quá 24 giờ), `DELIVERY_UNKNOWN` (ba lượt không rõ), `STORE_REJECTED` (kho từ chối vĩnh viễn việc ghi thư này), `NOT_CONFIGURED`, `DISABLED`, `SECRET_UNREADABLE`.

"Lỗi đường" đặt `link_failing_since`; các lỗi còn lại chứng tỏ đường đang thông.

### 21.3 Bí mật

Mật khẩu SMTP mã hoá như khoá phía EDR của mục 4.4, AAD `edr:integration:smtp:password:<host>:<port>:<sha256 CA>:<username>`. Đổi host, cổng, CA hay tên đăng nhập thì phải nhập lại mật khẩu (`SECRET_REQUIRED`, Đ1). Mật khẩu đi từ Console tới service dạng `bytes`, không qua `string` ở phía server, `clear` ở mọi nhánh, không vào log, kiểm toán hay phản hồi.

## 22. Email: hàng chờ và trạng thái

Mọi giao dịch đổi thư của một quy tắc khoá dòng `email_rule_copy` của quy tắc đó trước (`FOR UPDATE`, theo thứ tự `rule_id`), nên việc nhận từ Alert Management, việc gửi và việc quét hạn không chen nhau.

### 22.1 Nhận từ Alert Management

`DeliverEmailMatches` là **một** giao dịch; chỉ khi commit xong mới trả thành công.

1. Khoá `email_rules_seen`. `rules_version` của yêu cầu không nhỏ hơn số đang giữ thì áp danh sách quy tắc (`upsert_rule`) và lưu số mới; nhỏ hơn thì chỉ chèn quy tắc còn thiếu (`insert_rule_if_missing`), vì cảnh báo cần khoá ngoại. Phản hồi trả số đang giữ.
2. Khoá các quy tắc mà cảnh báo, cập nhật và thư báo đụng tới.
3. Mỗi cảnh báo, theo thứ tự trong yêu cầu (mức cao trước), trong một `SAVEPOINT`: cặp đã có email thì bỏ qua, chưa thì xếp chỗ.
4. Cập nhật mức và cờ đóng, rồi thư báo.

```sql
-- name: lock_rules_seen
SELECT version FROM email_rules_seen WHERE id = 1 FOR UPDATE;
```

```sql
-- name: set_rules_seen
UPDATE email_rules_seen SET version = $1 WHERE id = 1;
```

```sql
-- name: upsert_rule
-- $1: rule_id; $2: tên; $3: người nhận; $4: phút gom. Chỉ chạy khi danh sách không cũ hơn bản đang giữ.
INSERT INTO email_rule_copy (rule_id, name, recipients, digest_minutes)
VALUES ($1, $2, $3, $4)
ON CONFLICT (rule_id) DO UPDATE SET name = EXCLUDED.name, recipients = EXCLUDED.recipients,
  digest_minutes = EXCLUDED.digest_minutes;
```

```sql
-- name: insert_rule_if_missing
-- Danh sách cũ: không đè quy tắc đã có.
INSERT INTO email_rule_copy (rule_id, name, recipients, digest_minutes)
VALUES ($1, $2, $3, $4)
ON CONFLICT (rule_id) DO NOTHING;
```

```sql
-- name: lock_rules
-- $1: mọi quy tắc giao dịch đụng tới.
SELECT rule_id, name, recipients, digest_minutes FROM email_rule_copy
WHERE rule_id = ANY ($1::uuid[]) ORDER BY rule_id FOR UPDATE;
```

```sql
-- name: pair_held
-- $1: quy tắc; $2: cảnh báo. true: đã có email (đang chờ, đã gửi, bị từ chối, hay không rõ đã tới chưa).
SELECT EXISTS (SELECT FROM email_item WHERE rule_id = $1 AND alert_id = $2 AND holds);
```

```sql
-- name: missing_keys
-- Đối soát. $1, $2: khoá (rule_id, alert_id). Trả khoá không có dòng nào, kể cả dòng bỏ.
SELECT k.rule_id, k.alert_id
FROM unnest($1::uuid[], $2::bytea[]) AS k (rule_id, alert_id)
LEFT JOIN email_item i ON i.rule_id = k.rule_id AND i.alert_id = k.alert_id
WHERE i.item_id IS NULL;
```

Service không từ chối lô vì nội dung chuỗi: tên nào cũng được làm sạch và cắt theo trần của cột, để một tên lạ không làm cả hàng chờ kẹt. Khuôn sai của cả yêu cầu (UUID quy tắc) là `INVALID_ARGUMENT`. Một cảnh báo hay cập nhật hỏng vĩnh viễn (khuôn sai của riêng nó, hay SQLSTATE lớp `22`, `23`) thì huỷ về `SAVEPOINT` của nó, đưa khoá vào `rejected` hay `rejected_updates`, và phần còn lại vẫn được nhận. Mọi lỗi khác làm cả lời gọi thất bại `UNAVAILABLE`.

Cảnh báo chưa có email vào đúng một chỗ:

1. `too_old` → dòng `dropped`, trạng thái `too_old`, `holds = false`.
2. Tuổi từ 24 giờ trở lên → dòng `dropped`, `failed`, mã `EXPIRED`, `holds = false`.
3. Quy tắc đang bị **giữ lại** → thư đang thử lại, không có thì cửa sổ gom (chưa có thì tạo).
4. Mức Nghiêm trọng và quy tắc có dưới 10 thư gửi ngay trong 10 phút qua → thư `immediate` mới, hạn là bây giờ.
5. Còn lại → cửa sổ gom; chưa có thì tạo `digest` với hạn `bây giờ + digest_minutes` (Đ23).

Thư mới và thư nhận thêm mục đều chạy `sync_recipients`, rồi `refresh_recipients` (mục 22.3), để người còn nợ hiện là `pending`.

"Giữ lại" là: SMTP chưa khai hay đang tắt, hoặc đường đang lỗi. Cảnh báo Nghiêm trọng vào một cửa sổ gom đang bị giữ lại thì kéo hạn của cửa sổ về bây giờ, để nó được thử ngay, không chờ hết cửa sổ. Một thư đang thử lại vì **một người nhận** lỗi tạm không làm quy tắc bị giữ lại: cảnh báo mới vẫn đi ngay.

```sql
-- name: place_state
-- $1: quy tắc; $2: bây giờ trừ 10 phút; $3: bây giờ cộng 5 phút (thư "tạo ở tương lai" do đồng hồ lùi không chiếm trần mãi).
SELECT
  NOT coalesce((SELECT enabled FROM smtp_config WHERE id = 1), false)
    OR (SELECT link_failing_since IS NOT NULL FROM smtp_status WHERE id = 1) AS held,
  (SELECT count(*) FROM email WHERE rule_id = $1 AND kind = 'immediate' AND created_at > $2 AND created_at <= $3)
    AS recent_immediate,
  (SELECT email_id FROM email WHERE rule_id = $1 AND state = 'waiting' AND attempts > 0
   ORDER BY created_at, email_id LIMIT 1) AS retry_email, -- NULL: không có thư đang thử lại.
  (SELECT email_id FROM email WHERE rule_id = $1 AND absorbing) AS window_email; -- NULL: chưa mở cửa sổ gom.
```

```sql
-- name: new_email
-- $1: ID mới; $2: quy tắc; $3: tên quy tắc; $4: immediate hay digest; $5: là cửa sổ gom; $6: bây giờ; $7: hạn gửi.
INSERT INTO email (email_id, rule_id, rule_name, kind, state, absorbing, created_at, due_at)
VALUES ($1, $2, $3, $4, 'waiting', $5, $6, $7);
```

```sql
-- name: pull_due
-- Nghiêm trọng vào cửa sổ gom đang bị giữ lại. $1: thư; $2: bây giờ.
UPDATE email SET due_at = least(due_at, $2) WHERE email_id = $1 AND absorbing;
```

```sql
-- name: sync_recipients
-- $1: thư; $2: quy tắc. Thêm người nhận hiện tại; địa chỉ đã gỡ rồi thêm lại được nợ tiếp.
INSERT INTO email_recipient (email_id, address, state)
SELECT $1, a, 'pending' FROM email_rule_copy c, unnest(c.recipients) AS a WHERE c.rule_id = $2
ON CONFLICT (email_id, address) DO UPDATE SET state = 'pending' WHERE email_recipient.state = 'removed';
```

```sql
-- name: insert_item
-- $3: holds; $16: tuổi khớp tính bằng giây; $17: bây giờ.
INSERT INTO email_item (email_id, rule_id, holds, alert_id, severity_id, detection_name, machine_count, hostnames,
  group_names, event_count, first_seen_at, last_seen_at, matched_at, topic_at, closed, expires_at)
SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15,
  $17::timestamptz + interval '24 hours' - make_interval(secs => $16::bigint);
```

```sql
-- name: dropped_record
-- Gộp dòng bỏ theo quy tắc, lý do và giờ. $1: quy tắc; $2: too_old, failed hay closed; $3: mã lý do; $4: bây giờ trừ 1 giờ.
SELECT email_id FROM email
WHERE rule_id = $1 AND kind = 'dropped' AND state = $2 AND error_code = $3 AND created_at > $4
ORDER BY created_at DESC LIMIT 1;
```

```sql
-- name: new_record
-- $1: ID mới; $2: quy tắc; $3: tên; $4: trạng thái; $5: bây giờ; $6: mã lý do.
INSERT INTO email (email_id, rule_id, rule_name, kind, state, created_at, due_at, error_code, finished_at)
VALUES ($1, $2, $3, 'dropped', $4, $5, $5, $6, $5);
```

Dòng `dropped` mới cũng chạy `sync_recipients`, để tìm lịch sử theo người nhận thấy được cả thư đã không gửi. Mục có `redelivery` thì thư nhận nó được đánh dấu có thể trùng.

```sql
-- name: flag_duplicate
-- $1: thư.
UPDATE email SET possibly_duplicate = true WHERE email_id = $1;
```

Cập nhật trạng thái và mức độ chỉ sửa mục đang chặn, không bao giờ thêm. Các lời gọi đi tuần tự từ một bản Alert Management nên bản sau là bản mới:

```sql
-- name: apply_update
-- $1: quy tắc; $2: cảnh báo; $3: đang đóng; $4: mức.
UPDATE email_item SET closed = $3, severity_id = greatest(severity_id, $4)
WHERE rule_id = $1 AND alert_id = $2 AND holds
RETURNING item_id, email_id, severity_id;
```

Mục vừa lên mức 5 mà đang ở cửa sổ gom, quy tắc không bị giữ lại và còn trong trần thì chuyển sang một thư `immediate` mới (Đ19):

```sql
-- name: escalate_candidate
-- $1: thư đang chứa mục. Có dòng: được phép chuyển.
SELECT email_id FROM email
WHERE email_id = $1 AND kind = 'digest' AND state = 'waiting' AND absorbing;
```

```sql
-- name: move_item
-- $1: thư mới; $2: mục.
UPDATE email_item SET email_id = $1 WHERE item_id = $2;
```

```sql
-- name: delete_if_empty
-- $1: thư. Thư báo không có mục nên không xoá ở đây.
DELETE FROM email e WHERE e.email_id = $1 AND e.kind <> 'notice'
  AND NOT EXISTS (SELECT FROM email_item i WHERE i.email_id = e.email_id);
```

Thư báo nhóm không còn không có mục:

```sql
-- name: insert_notice
-- $1: notice_id; $2: quy tắc; $3: tên quy tắc; $4: tên nhóm; $5: bây giờ.
INSERT INTO email (email_id, rule_id, rule_name, kind, state, notice_group, created_at, due_at)
VALUES ($1, $2, $3, 'notice', 'waiting', $4, $5, $5)
ON CONFLICT (email_id) DO NOTHING; -- Giao lại không sinh thư thứ hai.
```

Commit xong thì đánh thức luồng gửi.

### 22.2 Gửi

Chỉ một bản Integration Service gửi email tại một thời điểm, nhờ `pg_try_advisory_lock` trên kết nối riêng, khoá khác khoá gửi SIEM. Trong bản đó:

- **Một goroutine điều phối** giữ kết nối khoá và làm **mọi** việc ghi của luồng gửi trên chính kết nối đó: dọn đầu phiên, giành thư, ghi `committing`, ghi kết quả, quét hạn, dọn lịch sử.
- **Bốn worker** chỉ nói chuyện với máy chủ thư. Trước dấu chấm kết thúc chúng xin điều phối ghi `committing` và chờ trả lời; xong phiên chúng gửi kết quả về. Ba worker lấy thư chưa thử trước, một worker lấy thư đang thử lại trước, nên cảnh báo mới không chờ sau thư đang thử lại và thư đang thử lại không bị bỏ đói.
- **Lỗi kho tạm ở bất kỳ bước nào** (mất kết nối, hết giờ, tranh chấp, hết chỗ): huỷ ngữ cảnh phiên (đóng mọi kết nối SMTP), chờ worker dừng, **bỏ kết nối khoá** (nhả khoá), giãn rồi giành lại, như luồng SIEM (mục 6). Kết quả chưa ghi được bị bỏ; bước dọn đầu phiên sau xử lý thư đó. Nhờ vậy không thư nào kẹt `sending` hay `committing` khi service còn sống.
- **Lỗi kho vĩnh viễn gắn với một thư** (SQLSTATE lớp `22`, `23`, hay lỗi quét kết quả): kết thúc thư đó `failed` mã `STORE_REJECTED` bằng một câu `UPDATE` tối thiểu, ghi log, tăng số đo, đi tiếp. Câu đó cũng lỗi thì bỏ phiên như trên.

Mỗi quy tắc gửi cùng lúc nhiều nhất một thư chưa thử và một thư đang thử lại, nên thư đang thử lại chờ trả lời tới 10 phút không chặn cảnh báo Nghiêm trọng mới của quy tắc đó. Không giữ giao dịch trong lúc nói chuyện với máy chủ thư. Luồng email tách hẳn luồng SIEM: máy chủ thư treo không làm SIEM chậm.

Vừa giành được khoá thì dọn phần lượt trước bỏ dở, trong một giao dịch, theo thứ tự:

```sql
-- name: recover_unknown
-- Chạy trước recover_committing. Lượt chết sau committing: không rõ đã tới chưa, tính một lần (Đ34).
UPDATE email_item i SET unknown_count = i.unknown_count + 1
FROM email e WHERE e.email_id = i.email_id AND e.state = 'committing' AND i.in_attempt;
```

```sql
-- name: recover_committing
-- Có thể đã ghi dấu chấm: gửi lại và ghi là có thể trùng. $1: bây giờ.
UPDATE email SET state = 'waiting', possibly_duplicate = true, due_at = $1 WHERE state = 'committing';
```

```sql
-- name: recover_sending
-- Chưa ghi dấu chấm kết thúc: máy chủ chưa có thư. $1: bây giờ.
UPDATE email SET state = 'waiting', due_at = $1 WHERE state = 'sending';
```

```sql
-- name: recover_flags
UPDATE email_item SET in_attempt = false WHERE in_attempt;
```

SMTP đang tắt, chưa khai hay không mở được mật khẩu thì không giành thư nào. Ngược lại:

```sql
-- name: next_due
-- $1: quy tắc đang có thư chưa thử được gửi; $2: bây giờ; $3: bây giờ cộng 10 phút, xa hơn mọi cửa sổ gom và lần giãn;
-- $4: true khi chọn cho worker ưu tiên thư đang thử lại; $5: quy tắc đang có thư thử lại được gửi.
SELECT e.email_id, e.rule_id FROM email e
WHERE e.state = 'waiting' AND (e.due_at <= $2 OR e.due_at > $3) -- Hạn quá xa chỉ có thể do đồng hồ bị lùi: gửi luôn.
  AND NOT (e.attempts = 0 AND e.rule_id = ANY ($1::uuid[])) -- Mỗi quy tắc một thư chưa thử đang bay.
  AND NOT (e.attempts > 0 AND e.rule_id = ANY ($5::uuid[])) -- Và một thư đang thử lại.
ORDER BY ((e.attempts > 0) <> $4), -- Loại worker này ưu tiên đứng trước.
  (e.kind <> 'immediate'), -- Rồi thư gửi ngay.
  (SELECT max(i.severity_id) FROM email_item i WHERE i.email_id = e.email_id) DESC NULLS LAST, -- Rồi mức cao.
  e.due_at
LIMIT 1;
```

Giành thư là một giao dịch: khoá quy tắc, khoá lại dòng thư, rồi:

1. Thư đã thử lần nào (`attempts > 0`) thì gộp vào nó mọi thư đang thử lại khác của quy tắc (mục 22.3).
2. Tách các mục **còn nợ** ra dòng riêng: quá `expires_at` sang `failed` mã `EXPIRED`; đã ba lượt không rõ sang `failed` mã `DELIVERY_UNKNOWN`; đang đóng sang `closed` (Q36), trừ thư gửi ngay chưa thử. Mục không còn ai nợ ở lại để lịch sử giữ. Không còn mục nào (trừ thư báo) thì xoá thư.
3. Người nhận, trừ thư báo: thêm người hiện tại của quy tắc (`sync_recipients`), tính lại trạng thái (`refresh_recipients`), rồi đánh dấu người đã gỡ mà còn nợ (`mark_removed`). Thư báo chỉ làm bước đầu và cuối.
4. Chọn nội dung: người nhận hiện tại chờ lâu nhất và mọi người **nợ đúng cùng tập mục** với họ. Phần lớn thư chỉ có một tập. Không ai còn nợ thì kết thúc thư.
5. Đánh dấu các mục của lượt, giờ thử của người nhận, đặt `sending`.

```sql
-- name: lock_email
-- $1: thư; $2: bây giờ; $3: bây giờ cộng 10 phút. Không dòng nào: thư đã đổi từ lúc chọn.
SELECT kind, attempts, rule_name, notice_group, possibly_duplicate, created_at FROM email
WHERE email_id = $1 AND state = 'waiting' AND (due_at <= $2 OR due_at > $3) FOR UPDATE;
```

```sql
-- name: owed_expired
-- $1: thư; $2: bây giờ. Mục quá 24 giờ mà còn người nợ.
SELECT i.item_id FROM email_item i JOIN email_rule_copy c ON c.rule_id = i.rule_id
WHERE i.email_id = $1 AND i.expires_at <= $2
  AND EXISTS (SELECT FROM unnest(c.recipients) AS a WHERE a <> ALL (i.got) AND a <> ALL (i.refused));
```

```sql
-- name: owed_unknown
-- $1: thư.
SELECT i.item_id FROM email_item i JOIN email_rule_copy c ON c.rule_id = i.rule_id
WHERE i.email_id = $1 AND i.unknown_count >= 3
  AND EXISTS (SELECT FROM unnest(c.recipients) AS a WHERE a <> ALL (i.got) AND a <> ALL (i.refused));
```

```sql
-- name: owed_closed
-- $1: thư.
SELECT i.item_id FROM email_item i JOIN email_rule_copy c ON c.rule_id = i.rule_id
WHERE i.email_id = $1 AND i.closed
  AND EXISTS (SELECT FROM unnest(c.recipients) AS a WHERE a <> ALL (i.got) AND a <> ALL (i.refused));
```

```sql
-- name: move_to_record
-- $1: dòng bỏ nhận; $2: các mục. Đã tới ai, hay có thể đã tới, thì cặp vẫn tính là đã có email.
UPDATE email_item SET email_id = $1, holds = (cardinality(got) > 0 OR unknown_count > 0)
WHERE item_id = ANY ($2::bigint[]);
```

Dòng bỏ nhận mục tìm bằng `dropped_record`, chưa có thì `new_record`; nó chép người nhận của thư cũ (`merge_recipients`) rồi `refresh_recipients`, nên xem được ai đã nhận cảnh báo đó trước khi nó hết hạn.

```sql
-- name: mark_removed
-- $1: thư; $2: quy tắc.
UPDATE email_recipient r SET state = 'removed' FROM email_rule_copy c
WHERE r.email_id = $1 AND c.rule_id = $2 AND r.state = 'pending' AND NOT (r.address = ANY (c.recipients));
```

```sql
-- name: owed
-- $1: thư; $2: quy tắc. Mỗi người nhận hiện tại còn nợ và đúng tập mục họ nợ; người chờ lâu nhất đứng đầu.
SELECT r.address, array_agg(i.item_id ORDER BY i.item_id) AS items
FROM email_recipient r
JOIN email_item i ON i.email_id = r.email_id AND r.address <> ALL (i.got) AND r.address <> ALL (i.refused)
WHERE r.email_id = $1 AND r.state <> 'removed'
  AND r.address IN (SELECT unnest(c.recipients) FROM email_rule_copy c WHERE c.rule_id = $2)
GROUP BY r.address, r.tried_at
ORDER BY r.tried_at NULLS FIRST, r.address;
```

Thư báo không có mục: người nhận của lượt là mọi địa chỉ `pending`.

```sql
-- name: notice_owed
-- $1: thư báo.
SELECT address FROM email_recipient WHERE email_id = $1 AND state = 'pending' ORDER BY address;
```

```sql
-- name: mark_attempt
-- $1: thư; $2: các mục của lượt này.
UPDATE email_item SET in_attempt = (item_id = ANY ($2::bigint[])) WHERE email_id = $1;
```

```sql
-- name: mark_tried
-- $1: thư; $2: người nhận của lượt; $3: bây giờ.
UPDATE email_recipient SET tried_at = $3 WHERE email_id = $1 AND address = ANY ($2::text[]);
```

```sql
-- name: start_sending
-- $1: thư; $2: bây giờ. Trả attempts: thẻ rào của lượt này.
UPDATE email SET state = 'sending', absorbing = false, attempts = attempts + 1, claimed_at = $2
WHERE email_id = $1 AND state = 'waiting'
RETURNING attempts;
```

Worker mở phiên, gửi `MAIL FROM`, `RCPT TO` cho từng người của lượt, `DATA` và nội dung. **Trước khi ghi dấu chấm kết thúc** (đóng luồng `DATA`) điều phối ghi:

```sql
-- name: mark_committing
-- $1: thư; $2: attempts của lượt này.
UPDATE email SET state = 'committing' WHERE email_id = $1 AND state = 'sending' AND attempts = $2;
```

Không đổi được dòng nào hay kho lỗi thì đóng kết nối, không ghi dấu chấm. Máy chủ không thể nhận một thư thiếu dấu chấm.

### 22.3 Kết quả và gộp

Một lượt gửi một nội dung nên có đúng một giao dịch kết quả: khoá quy tắc, rồi rào. Rào không trả dòng nào (lượt khác đã giành, hay thư đã được dọn) thì **bỏ toàn bộ kết quả**, kể cả phần người nhận.

```sql
-- name: fence_result
-- $1: thư; $2: attempts của lượt này.
SELECT kind FROM email WHERE email_id = $1 AND attempts = $2 AND state IN ('sending', 'committing') FOR UPDATE;
```

```sql
-- name: record_recipient
-- $1: thư; $2: địa chỉ; $3: accepted, rejected hay pending; $4: mã SMTP; $5: mã cố định.
UPDATE email_recipient SET state = $3, smtp_code = $4, detail = $5 WHERE email_id = $1 AND address = $2;
```

```sql
-- name: settle_got
-- $1: thư; $2: người máy chủ đã nhận thư (250 sau dấu chấm).
UPDATE email_item SET got = got || $2::text[] WHERE email_id = $1 AND in_attempt;
```

```sql
-- name: settle_refused
-- $1: thư; $2: người bị từ chối hẳn ở RCPT; thêm người đã qua RCPT khi DATA bị 5xx.
UPDATE email_item SET refused = refused || $2::text[] WHERE email_id = $1 AND in_attempt;
```

```sql
-- name: settle_unknown
-- $1: thư. Không nhận được trả lời sau dấu chấm.
UPDATE email_item SET unknown_count = unknown_count + 1 WHERE email_id = $1 AND in_attempt;
```

```sql
-- name: settle_done
UPDATE email_item SET in_attempt = false WHERE email_id = $1;
```

```sql
-- name: refresh_recipients
-- $1: thư. Tính lại trạng thái mỗi người từ các mục: còn nợ, từng bị từ chối, hay đã nhận đủ.
UPDATE email_recipient r SET state = CASE
    WHEN EXISTS (SELECT FROM email_item i WHERE i.email_id = r.email_id
                 AND r.address <> ALL (i.got) AND r.address <> ALL (i.refused)) THEN 'pending'
    WHEN EXISTS (SELECT FROM email_item i WHERE i.email_id = r.email_id AND r.address = ANY (i.refused)) THEN 'rejected'
    ELSE 'accepted' END
WHERE r.email_id = $1 AND r.state <> 'removed';
```

Thư báo không có mục nên bỏ qua `refresh_recipients`.

```sql
-- name: still_owed
SELECT count(*) FROM email_recipient WHERE email_id = $1 AND state = 'pending';
```

```sql
-- name: has_got
-- $1: thư. true: có cảnh báo đã tới ít nhất một người; thư báo (không có mục) thì có người đã nhận.
SELECT EXISTS (SELECT FROM email_item WHERE email_id = $1 AND cardinality(got) > 0)
  OR EXISTS (SELECT FROM email e JOIN email_recipient r USING (email_id)
             WHERE e.email_id = $1 AND e.kind = 'notice' AND r.state = 'accepted');
```

```sql
-- name: finish
-- $1: thư; $2: sent hay failed; $3: mã lỗi; $4: bây giờ.
UPDATE email SET state = $2, error_code = $3, finished_at = $4, absorbing = false WHERE email_id = $1;
```

```sql
-- name: retry
-- $1: thư; $2: có thể trùng; $3: hạn mới; $4: mã lỗi.
UPDATE email SET state = 'waiting', possibly_duplicate = possibly_duplicate OR $2, due_at = $3, error_code = $4
WHERE email_id = $1;
```

| Kết quả lượt | Mục của lượt | Người nhận của lượt |
| --- | --- | --- |
| Trả 250 sau dấu chấm | Người được `RCPT` nhận vào `got`; người bị 5xx vào `refused` | `accepted`, `rejected`; người lỗi tạm vẫn `pending` |
| Đã ghi dấu chấm, không nhận được trả lời | `unknown_count` tăng 1; người bị 5xx vào `refused` | `pending`, thư có thể trùng |
| Lỗi tạm trước khi máy chủ nhận | Không đổi | `pending` |
| Mọi người bị từ chối hẳn ở `RCPT` | Vào `refused` | `rejected` |
| `DATA` bị 5xx | Người đã qua `RCPT` vào `refused` | `rejected` |

Sau đó, `still_owed` bằng 0 thì kết thúc: `sent` nếu `has_got`, không thì `failed` với mã từ chối (`RECIPIENT_REJECTED`, `MESSAGE_REJECTED`). Còn nợ thì `retry`: lượt có người lỗi tạm hay không rõ thì giãn 10, 20, 40 rồi 60 giây theo `attempts`; lượt không có lỗi nào như vậy mà người nhận khác còn chờ tập khác thì hạn là bây giờ. Mọi lượt có lỗi đều giãn, nên hai người cùng lỗi không làm thư được thử liên tục.

**Gộp.** Sau `retry`, mọi thư đang thử lại khác của quy tắc dồn vào thư vừa gửi, rồi `refresh_recipients` cho thư nhận; lỗi đường thì dồn cả thư chưa thử lần nào, vì gửi chúng lúc này cũng hỏng. Thư báo và dòng bỏ không gộp. Kết quả là sau một sự cố, mỗi quy tắc còn một thư, và mỗi người nhận nhận một thư mang đúng phần họ còn thiếu.

```sql
-- name: merge_sources
-- $1: thư nhận; $2: quy tắc; $3: true khi gộp cả thư chưa thử lần nào.
SELECT email_id FROM email
WHERE rule_id = $2 AND email_id <> $1 AND state = 'waiting' AND kind IN ('immediate', 'digest')
  AND (attempts > 0 OR $3)
FOR UPDATE;
```

```sql
-- name: merge_recipients
-- $1: dòng nhận; $2: các thư nguồn. Giữ dấu người đã nhận để tìm lịch sử theo địa chỉ vẫn thấy.
INSERT INTO email_recipient (email_id, address, state, smtp_code, detail, tried_at)
SELECT $1, address, state, smtp_code, detail, tried_at FROM email_recipient WHERE email_id = ANY ($2::uuid[])
ON CONFLICT (email_id, address) DO NOTHING;
```

```sql
-- name: merge_items
-- $1: thư nhận; $2: các thư nguồn.
UPDATE email_item SET email_id = $1 WHERE email_id = ANY ($2::uuid[]);
```

```sql
-- name: merge_target
-- $1: thư nhận; $2: các thư nguồn. Giữ lần giãn sớm nhất của thư đã thử, số lượt lớn nhất và dấu có thể trùng.
UPDATE email e SET possibly_duplicate = e.possibly_duplicate OR s.dup, attempts = greatest(e.attempts, s.attempts),
  due_at = least(e.due_at, s.due_at), kind = 'digest', absorbing = false
FROM (SELECT bool_or(possibly_duplicate) AS dup, max(attempts) AS attempts,
             min(due_at) FILTER (WHERE attempts > 0) AS due_at
      FROM email WHERE email_id = ANY ($2::uuid[])) s
WHERE e.email_id = $1;
```

```sql
-- name: merge_delete
-- $1: các thư nguồn, đã hết mục.
DELETE FROM email WHERE email_id = ANY ($1::uuid[]);
```

Kết quả cũng cập nhật tình trạng. Có ít nhất một người được nhận thì tính là thành công, kể cả khi người khác bị từ chối; không ai nhận được thì tính là hỏng.

```sql
-- name: smtp_success
-- $1: bây giờ.
UPDATE smtp_status SET last_success_at = $1, link_failing_since = NULL, delivery_failing_since = NULL WHERE id = 1;
```

```sql
-- name: smtp_failure
-- $1: lỗi đường; $2: mã; $3: bây giờ.
UPDATE smtp_status SET
  link_failing_since = CASE WHEN $1 THEN coalesce(link_failing_since, $3) END, -- Tới được RCPT là đường thông.
  delivery_failing_since = coalesce(delivery_failing_since, $3),
  last_error_code = $2, last_error_at = $3
WHERE id = 1;
```

### 22.4 Bảng trạng thái của một email

| # | Chỗ tiến trình chết hoặc đứt | Còn lại | Sau khi chạy lại | Trùng được không |
| --- | --- | --- | --- | --- |
| 0 | Alert Management, trước khi commit giao dịch nhận | Không có gì | Bản tin được đọc và xét lại | Không |
| 1 | Alert Management, sau commit, trước khi giao | `email_match` chờ; có thể thêm `email_recheck` | Vòng giao lấy lại | Không |
| 2 | Integration Service, trước khi commit `DeliverEmailMatches` | Bên gửi chưa có gì; bên quy tắc còn chờ | Giao lại | Không |
| 3 | Sau khi Integration Service commit, trả lời mất hay Alert Management chết trước `mark_delivered` | Hai bên đều có | Giao lại, `pair_held` bỏ qua | Không |
| 4 | Một trong hai, khi thư đang đợi hết cửa sổ gom | `waiting`, `due_at` ở tương lai | Tới hạn thì gửi; chỉ Alert Management chết thì Integration Service vẫn gửi | Không |
| 5 | Integration Service, đang `sending`, trước `mark_committing` | `sending` | Về `waiting` (`recover_sending`) | Không |
| 6 | Sau `mark_committing`, chưa ghi dấu chấm | `committing` | Gửi lại, ghi "có thể trùng", tính một lượt không rõ | Không, nhưng lịch sử ghi có thể |
| 7 | Đã ghi dấu chấm, chưa nhận trả lời | `committing` | Như dòng 6 | Có thể |
| 8 | Đã nhận 250, chưa ghi kết quả | `committing` | Như dòng 6 | **Có**: đây là cửa sổ trùng thật |
| 9 | Đã ghi kết quả | `got` có người đã nhận | Không gửi lại cho họ | Không |
| 10 | Không chết, đứt mạng sau dấu chấm | `waiting` | Gửi lại, tính một lượt không rõ | Có thể |
| 11 | Lỗi tạm trước khi máy chủ nhận | `waiting`, đã gộp | Thử lại | Không |
| 12 | Lỗi vĩnh viễn | `refused` | Không thử cho người đó nữa | Không |
| 13 | Chờ quá 24 giờ | `failed` `EXPIRED` | | |
| 14 | Bản tin tạo quá 24 giờ trước | `too_old` | | |
| 15 | Cảnh báo đóng trước khi email gom đi | `closed` | | |
| 16 | Ba lượt liền không rõ đã tới chưa | `failed` `DELIVERY_UNKNOWN` | Không gửi nữa; lịch sử ghi "không rõ đã tới chưa" | Đã có tối đa ba bản |
| 17 | Kho lỗi khi điều phối ghi, service còn sống | Như dòng 5 tới 8 | Phiên bị bỏ, khoá nhả, phiên mới dọn như trên | Như dòng tương ứng |

Mỗi lần chết ở dòng 7, 8 hay 10 thêm nhiều nhất một bản, và mỗi cảnh báo chịu nhiều nhất ba lượt không rõ. Không dòng nào làm mất thư mà không để lại dòng lịch sử.

### 22.5 Hạn 24 giờ và 30 ngày

Mỗi phút, điều phối quét thư chờ có mục quá hạn còn người nợ, kể cả khi SMTP đang tắt:

```sql
-- name: overdue_emails
-- $1: bây giờ. $2: bây giờ trừ 24 giờ, cho thư báo.
SELECT e.email_id, e.rule_id FROM email e
WHERE e.state = 'waiting' AND (
  EXISTS (SELECT FROM email_item i JOIN email_rule_copy c ON c.rule_id = i.rule_id
          WHERE i.email_id = e.email_id AND i.expires_at <= $1
            AND EXISTS (SELECT FROM unnest(c.recipients) AS a WHERE a <> ALL (i.got) AND a <> ALL (i.refused)))
  OR (e.kind = 'notice' AND e.created_at < $2))
ORDER BY e.due_at LIMIT 500;
```

Mỗi thư xử lý như bước 2 của lúc giành, dưới khoá quy tắc; hết người nợ thì kết thúc. Thư báo quá hạn thành `failed` `EXPIRED`:

```sql
-- name: expire_notice
-- $1: thư; $2: bây giờ.
UPDATE email SET state = 'failed', error_code = 'EXPIRED', finished_at = $2
WHERE email_id = $1 AND kind = 'notice' AND state = 'waiting';
```

Mỗi giờ, dọn lịch sử quá 30 ngày, từng lô 1.000 dòng tới hết, mỗi lô một giao dịch nên không chặn việc gửi lâu:

```sql
-- name: purge_history
-- $1: bây giờ trừ 30 ngày. Mục và người nhận đi theo thư.
DELETE FROM email WHERE email_id IN (
  SELECT email_id FROM email WHERE finished_at < $1 ORDER BY finished_at LIMIT 1000);
```

Dọn làm mất khoá loại trùng của các mục đó. Cảnh báo còn tiếp diễn chỉ được hỏi lại sau 25 giờ (Đ33), nên một cặp đã gửi có thể được gửi lần nữa sau **30 ngày**; luật gộp cảnh báo tối đa 7 ngày nên không xảy ra.

### 22.6 Khôi phục PostgreSQL (điểm g)

`scripts/lab-restore.sh` và hướng dẫn vận hành chạy thêm một câu sau khi nạp bản sao lưu, trước khi bật service:

```sql
-- name: mark_restored
-- Mọi thư chưa xong trong bản sao lưu có thể đã được gửi sau lúc sao lưu.
UPDATE email SET possibly_duplicate = true WHERE state IN ('waiting', 'sending', 'committing');
```

- Thư chờ lúc sao lưu được gửi (lại), ghi "có thể trùng".
- Mục Integration Service mất được đối soát giao lại trong 5 phút, kèm `redelivery`, nên thư của chúng cũng ghi "có thể trùng". Chỉ phần khớp trong 24 giờ gần nhất.
- Lịch sử từ lúc sao lưu tới lúc khôi phục mất. Cấu hình SMTP lùi theo bản sao; mật khẩu vẫn mở được nếu tệp khoá còn. Bộ đếm quy tắc lùi nên danh sách hiện tại được áp ở lời gọi kế tiếp.

Khôi phục PostgreSQL của Alert Management ở [06.19 mục 21.2](19-alert-management.md#212-đối-soát-và-khôi-phục-điểm-g).

### 22.7 Ai chuyển trạng thái nào

| Từ | Sang | Ai, trong giao dịch nào | Tranh chấp |
| --- | --- | --- | --- |
| (chưa có) | `waiting` | `DeliverEmailMatches` | Khoá quy tắc; chỉ mục duy nhất `(rule_id, alert_id)` của dòng chặn |
| (chưa có) | `too_old`, `failed`, `closed` | `DeliverEmailMatches`, tách lúc giành, quét hạn | Khoá quy tắc |
| `waiting` | `sending` | Điều phối, giao dịch giành | `WHERE state = 'waiting'`; tăng `attempts` |
| `waiting` | (xoá) | Gộp, chuyển mục, thư rỗng | Khoá quy tắc |
| `waiting` | `sent`, `failed` | Điều phối: quét hạn, giao dịch giành khi hết người nợ, lỗi kho vĩnh viễn | Khoá quy tắc |
| `sending` | `committing` | Điều phối, ngay trước dấu chấm | Đúng `attempts`; không đổi được thì bỏ phiên |
| `sending`, `committing` | `sent`, `failed`, `waiting` | Điều phối, giao dịch kết quả | `fence_result`: lượt cũ thua |
| `sending`, `committing` | `waiting` | Điều phối, đầu phiên mới | Chỉ bản giữ khoá gửi |
| `sent`, `failed`, `too_old`, `closed` | (xoá) | Dọn quá 30 ngày | |

Trạng thái đã kết thúc không quay lại. Cập nhật mức hay trạng thái cảnh báo chỉ đổi `email_item`, không đổi trạng thái thư, trừ việc chuyển mục sang thư gửi ngay (Đ19).

## 23. Email: nội dung

Thư chữ thuần, UTF-8, thân mã hoá base64, tiêu đề mã hoá theo RFC 2047.

| Tiêu đề | Giá trị |
| --- | --- |
| `From` | `EDR Server <from_address>` |
| `To` | Người nhận của lượt gửi đó |
| `Subject` | Thư gửi ngay chỉ còn một mục: `[EDR] Nghiêm trọng: <tên luật>`. Nhiều mục: `[EDR] <N> cảnh báo, cao nhất <mức> (<quy tắc>)`. Báo: `[EDR] Quy tắc "<quy tắc>": nhóm không còn` |
| `Date` | Lúc tạo thư, nên thư gửi muộn lộ tuổi của nó |
| `Message-ID` | `<email_id.hash@tên máy Console>`, `hash` là 16 ký tự hex đầu của SHA-256 trên chủ đề và thân. Gửi lại cùng nội dung mang cùng ID; nội dung đổi (đã gộp, hay tập còn nợ khác) mang ID mới, để máy chủ loại trùng theo ID không bỏ mất cảnh báo mới |
| `Auto-Submitted` | `auto-generated` (RFC 3834), để hộp thư tự động không trả lời |

Thân thư gom:

```text
Quy tắc: Kho
Giờ theo múi Asia/Ho_Chi_Minh. Số liệu lấy lúc cảnh báo khớp quy tắc.

1. [Nghiêm trọng] certutil tải tệp từ Internet
   Máy: KT-05, KT-11 (tổng 2 máy)
   Nhóm: Kho, Kế toán 2
   Số lần: 6
   Lần đầu: 28/12/2026 22:40:00. Lần cuối: 28/12/2026 22:44:00
   Xem: https://edr.example.com/alerts/<64 ký tự hex>

Còn 90 cảnh báo không liệt kê: Nghiêm trọng 90.
Xem tất cả: https://edr.example.com/alerts

Thư này không ghi địa chỉ IP, tài khoản, đường dẫn hay mã băm. Mở liên kết và đăng nhập để xem chi tiết.
```

Thư chỉ gồm các mục người nhận của lượt đó còn thiếu (mục 22.2). Thứ tự liệt kê: mức cao trước, rồi mới khớp trước; tối đa 100 (Đ23), phần còn lại chỉ đếm và vẫn tính là đã gửi. Thư báo ghi tên quy tắc, tên nhóm không còn, câu "quy tắc không còn khớp cảnh báo mới" và liên kết `/email-rules`.

**Nội dung chỉ lấy từ cột của `email_item` và tên quy tắc.** Không có tiêu đề, mô tả, thực thể hay bằng chứng của cảnh báo trên đường này, nên lọt IP hay đường dẫn từ sự kiện là không thể về cấu trúc. Phần còn lại là chữ do Máy và người quản trị đặt. Tên luật, tên nhóm và tên quy tắc (cả khi nằm trong chủ đề) qua bộ lọc này, theo thứ tự:

1. Bỏ mọi ký tự nhóm Unicode `Cc`, `Cf`, `Zl`, `Zp` (xuống dòng, đảo chiều chữ, ký tự vô hình).
2. Thay bằng `[đã ẩn]` mỗi đoạn khớp một trong các mẫu dưới. "Đoạn không trắng" là chuỗi ký tự liền nhau giữa hai khoảng trắng.

| Loại | Khớp | Ví dụ bị ẩn |
| --- | --- | --- |
| URL | `[A-Za-z][A-Za-z0-9+.-]*://` cùng phần không trắng theo sau | `http://203.0.113.9/a.ps1` |
| Đường dẫn Windows, UNC, `MIỀN\tài khoản` | Đoạn không trắng có `\` | `C:\Users\an\x.exe`, `CORP\an` |
| Đường dẫn Unix | `/` đứng đầu đoạn (hay sau `"`, `'`, `(`, `=`, `:`), theo sau là ít nhất một `/` nữa | `/home/an/.ssh` |
| Địa chỉ email | Đoạn không trắng có `@` và ký tự ở cả hai bên | `an@corp.test` |
| IPv4 | Bốn nhóm 1–3 chữ số cách bằng dấu chấm, **ở bất kỳ đâu** trong chuỗi | `203.0.113.9:443` thành `[đã ẩn]:443` |
| IPv6 | Chuỗi liền các ký tự hex, `:`, `.`, `%` và tên giao diện, đứng tách khỏi chữ và số khác, có `::` hoặc ít nhất 4 dấu `:` và ít nhất một chữ số hex | `[2001:db8::1]:443`, `fe80::1%eth0` |
| Mã băm | Từ 32 ký tự hex liền | SHA-256 |

3. Tên Máy do Agent tự khai: nếu bước 1 hay 2 đã đổi nó, hoặc nó có ký tự ngoài chữ, số, `-`, `_`, `.`, thì thay **cả tên** bằng `(tên Máy đã ẩn)`.

Luật IPv4 ẩn cả số phiên bản bốn nhóm (`10.0.19045.3803`): chấp nhận. Bộ lọc không nhận ra tên tài khoản đứng một mình do người viết luật gõ vào tên luật (mục 31).

**Địa chỉ email** (người nhận, `from_address`, địa chỉ thử): một địa chỉ ASCII trần theo `net/mail`, không tên hiển thị, không xuống dòng, tối đa 254 ký tự; lưu chữ thường và bỏ trùng. Kiểm ở dịch vụ nhận đầu vào.

## 24. Email: thăm dò và cảnh báo hệ thống

**Thăm dò.** SMTP đã bật thì 5 phút một lần (và ngay sau khi lưu): nối, TLS, đăng nhập, `MAIL FROM`, `RSET`, `QUIT`. Nhờ vậy máy chủ hỏng được biết trước khi có cảnh báo Nghiêm trọng cần gửi.

```sql
-- name: probe_ok
-- $1: bây giờ. Đã báo mà không còn gì chờ thì lượt thăm dò tốt cũng xoá dấu "không tới ai", để đợt sau báo lại được.
UPDATE smtp_status SET last_probe_at = $1, link_failing_since = NULL,
  delivery_failing_since = CASE WHEN alerted AND NOT EXISTS
    (SELECT FROM email WHERE state IN ('waiting', 'sending', 'committing'))
    THEN NULL ELSE delivery_failing_since END
WHERE id = 1;
```

Thăm dò hỏng chỉ đặt `link_failing_since`, không đặt `delivery_failing_since`: chưa thư nào hỏng.

```sql
-- name: probe_failed
-- $1: mã; $2: bây giờ.
UPDATE smtp_status SET last_probe_at = $2, link_failing_since = coalesce(link_failing_since, $2),
  last_error_code = $1, last_error_at = $2
WHERE id = 1;
```

**Theo dõi.** Mỗi 10 giây, ở mọi bản, không cần khoá gửi:

```sql
-- name: unsendable_since
-- $1: bây giờ trừ 1 phút: thư tới hạn mà quá một phút chưa ai giành. $2: bây giờ trừ 15 phút: thư đang gửi quá lâu. NULL: đang khoẻ.
SELECT CASE
  WHEN NOT coalesce((SELECT enabled FROM smtp_config WHERE id = 1), false)
    THEN (SELECT min(created_at) FROM email WHERE state = 'waiting') -- Tắt chỉ đáng báo khi có thư kẹt.
  ELSE (SELECT least(s.link_failing_since, s.delivery_failing_since,
          (SELECT min(due_at) FROM email WHERE state = 'waiting' AND due_at < $1), -- Luồng gửi kẹt hay chết.
          (SELECT min(claimed_at) FROM email WHERE state IN ('sending', 'committing') AND claimed_at < $2)) -- Phiên dài nhất 12 phút.
        FROM smtp_status s WHERE s.id = 1) -- least bỏ qua NULL.
END;
```

`unsendable_since` cách đây từ 15 phút và chưa báo thì, trong một giao dịch:

```sql
-- name: claim_alert
UPDATE smtp_status SET alerted = true WHERE id = 1 AND NOT alerted; -- Không đổi dòng nào: bản khác đã báo.
```

```sql
-- name: queue_alert
-- $1: ID bản tin; $2: bây giờ.
INSERT INTO alert_outbox (id, kind, connection, occurred_at) VALUES ($1, 'integration.smtp_unreachable', 'smtp', $2);
```

```sql
-- name: mark_health
-- $1: đang khoẻ; $2: bây giờ; $3: bây giờ trừ 5 phút. Khoẻ liền 5 phút mới cho báo lại.
UPDATE smtp_status SET
  healthy_since = CASE WHEN $1 THEN coalesce(healthy_since, $2) END,
  alerted = alerted AND NOT ($1 AND coalesce(healthy_since < $3, false)),
  link_failing_since = CASE WHEN link_failing_since > $2 THEN $2 ELSE link_failing_since END, -- Đồng hồ lùi: kéo về bây giờ.
  delivery_failing_since = CASE WHEN delivery_failing_since > $2 THEN $2 ELSE delivery_failing_since END,
  updated_at = $2
WHERE id = 1;
```

Cảnh báo đi qua `alert_outbox` như cảnh báo SIEM (mục 8):

| Loại | Rule ID | Tên | Mức, điểm | Gộp theo |
| --- | --- | --- | --- | --- |
| `integration.smtp_unreachable` | `96b9bfe6-3519-4daf-b932-67735ae9d157` | Không gửi được email | Trung bình, 50 | `edr.integration` = `smtp`, mỗi ngày |

Mô tả không nêu địa chỉ máy chủ. Quy tắc email lấy nguồn `system` cũng khớp nó; thư đó đi khi máy chủ chạy lại.

## 25. Email: hợp đồng

### 25.1 Phần thêm vào `integration_service.proto`

Khi viết mã, chép phần này vào khối của mục 9.1 và xoá ở đây: tệp chỉ có một bản chép.

```proto
// Thêm vào GetOverviewResponse:  SmtpStatus smtp = 2; // Tình trạng máy chủ email.

// Tình trạng gửi email mà mọi vai trò thấy; không có địa chỉ hay cấu hình.
message SmtpStatus {
  ConnectionState state = 1; // CONNECTED: đang gửi được; RECONNECTING: đang không gửi được.
  optional google.protobuf.Timestamp last_success_at = 2; // Lần gần nhất máy chủ nhận một thư.
  string last_error_code = 3; // Mã ở mục 21.2.
  optional google.protobuf.Timestamp last_error_at = 4; // Giờ của mã trên.
  optional google.protobuf.Timestamp failing_since = 5; // Vắng khi đang khoẻ.
  uint64 waiting_emails = 6; // Thư chưa xong.
  optional google.protobuf.Timestamp oldest_waiting_at = 7; // Lúc tạo thư chờ cũ nhất.
  uint64 failed_24h = 8; // Thư kết thúc "không gửi được" trong 24 giờ.
  bool stale = 9; // Vòng theo dõi không ghi nhịp quá 1 phút: số trên đã cũ.
}
```

### 25.2 gRPC: `email.proto`

Tệp mới `proto/edr/internal/integrationservice/v1/email.proto`; `scripts/proto-sync.sh` thêm một dòng cho mục này. `EmailDeliveryService` chỉ nhận danh tính `alert-management`, `EmailAdminService` chỉ nhận `api-gateway`.

```proto
syntax = "proto3";

package edr.internal.integrationservice.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "edr/internal/integrationservice/v1/integration_service.proto";
import "google/protobuf/duration.proto";
import "google/protobuf/timestamp.proto";

// Alert Management giao cảnh báo đã khớp quy tắc (06.19 mục 21).
service EmailDeliveryService {
  // DeliverEmailMatches ghi cả lô trong một giao dịch; trả OK là đã lưu bền, trừ các khoá trong rejected. Giao lại an toàn.
  // Lỗi: INVALID_ARGUMENT (khuôn sai của cả yêu cầu), PERMISSION_DENIED, UNAVAILABLE (thử lại).
  rpc DeliverEmailMatches(DeliverEmailMatchesRequest) returns (DeliverEmailMatchesResponse);
  // ReconcileEmailMatches trả các khoá chưa có, tối đa 1.000 khoá một lần. Lỗi như trên.
  rpc ReconcileEmailMatches(ReconcileEmailMatchesRequest) returns (ReconcileEmailMatchesResponse);
}

// Phần của quy tắc mà việc gửi cần.
message EmailRuleSnapshot {
  string rule_id = 1; // ID quy tắc.
  string name = 2; // Tên.
  repeated string recipients = 3; // 1–20 địa chỉ chữ thường.
  uint32 digest_minutes = 4; // 1–5.
}

// Một cảnh báo đã khớp một quy tắc.
message EmailMatch {
  string rule_id = 1; // Quy tắc; phải có trong rules của cùng yêu cầu.
  bytes alert_id = 2; // 32 byte.
  google.protobuf.Timestamp matched_at = 3; // Lúc khớp, để hiển thị.
  string detection_name = 4; // Tên luật, không phải tiêu đề cảnh báo.
  uint32 severity_id = 5; // 2–5.
  uint32 machine_count = 6; // Tổng số Máy lúc khớp.
  repeated string hostnames = 7; // Tối đa 10.
  repeated string group_names = 8; // Tối đa 10.
  uint64 event_count = 9; // "Số lần".
  google.protobuf.Timestamp first_seen_at = 10; // Giờ phát sinh đầu.
  google.protobuf.Timestamp last_seen_at = 11; // Giờ phát sinh cuối.
  bool closed = 12; // Cảnh báo đang đóng.
  google.protobuf.Duration age = 13; // Tuổi của lần khớp lúc gửi, theo một đồng hồ của Alert Management; hạn 24 giờ tính từ đó.
  bool too_old = 14; // Chỉ ghi "bỏ vì quá cũ".
  bool redelivery = 15; // Giao lại sau đối soát: thư có thể trùng.
  optional google.protobuf.Timestamp topic_at = 16; // Giờ broker nhận bản tin, để đo độ trễ; vắng khi không qua topic.
}

// Đổi mức hay trạng thái của một cảnh báo đã giao.
message EmailMatchUpdate {
  string rule_id = 1; // Quy tắc.
  bytes alert_id = 2; // Cảnh báo.
  bool closed = 3; // Đang đóng.
  uint32 severity_id = 4; // Mức hiện tại.
}

// Báo cho người nhận rằng nhóm của quy tắc đã bị xoá.
message EmailRuleNotice {
  string notice_id = 1; // UUID v5 của rule_id, group_id và lúc thấy nhóm mất; loại trùng.
  string rule_id = 2; // Quy tắc.
  string group_name = 3; // Tên nhóm không còn.
}

// Khoá của một cảnh báo đã khớp.
message EmailMatchKey {
  string rule_id = 1; // Quy tắc.
  bytes alert_id = 2; // Cảnh báo.
}

message DeliverEmailMatchesRequest {
  uint64 rules_version = 1; // Bộ đếm quy tắc của Alert Management lúc đọc rules.
  repeated EmailRuleSnapshot rules = 2; // Quy tắc còn dùng hay xoá trong 25 giờ (tối đa 200 một lời), và quy tắc của mọi mục trong lô.
  repeated EmailMatch matches = 3; // Tối đa 200 và lời gọi tối đa 3 MiB.
  repeated EmailMatchUpdate updates = 4; // Tối đa 200.
  repeated EmailRuleNotice notices = 5; // Thư báo đang chờ.
}

message DeliverEmailMatchesResponse {
  uint64 rules_version = 1; // Số Integration Service đang giữ; lớn hơn số gửi là Alert Management vừa khôi phục.
  repeated EmailMatchKey rejected = 2; // Cảnh báo bị từ chối hẳn; gửi lại cũng vậy.
  repeated EmailMatchKey rejected_updates = 3; // Cập nhật bị từ chối hẳn.
}

message ReconcileEmailMatchesRequest {
  repeated EmailMatchKey keys = 1; // Tối đa 1.000.
}

message ReconcileEmailMatchesResponse {
  repeated EmailMatchKey missing = 1; // Khoá Integration Service không có.
}

// Cấu hình máy chủ email và lịch sử gửi. API Gateway đã kiểm phiên và quyền; service kiểm lại.
service EmailAdminService {
  // GetSmtpConfig trả cấu hình, không có mật khẩu. Lỗi: PERMISSION_DENIED, UNAVAILABLE.
  rpc GetSmtpConfig(GetSmtpConfigRequest) returns (GetSmtpConfigResponse);
  // SaveSmtpConfig lưu, bật hoặc tắt. Lỗi: INVALID_ARGUMENT (trường sai, gồm SECRET_REQUIRED),
  // ABORTED (VERSION_CONFLICT), PERMISSION_DENIED, UNAVAILABLE.
  rpc SaveSmtpConfig(SaveSmtpConfigRequest) returns (SaveSmtpConfigResponse);
  // TestSmtp gửi một thư thử bằng cấu hình đã lưu. Máy chủ từ chối vẫn trả OK kèm error_code.
  // Lỗi: INVALID_ARGUMENT (địa chỉ), FAILED_PRECONDITION (SMTP_NOT_CONFIGURED), UNAVAILABLE.
  rpc TestSmtp(TestSmtpRequest) returns (TestSmtpResponse);
  // SearchEmailHistory trả một trang lịch sử, mới trước. Lỗi: INVALID_ARGUMENT (page_token), PERMISSION_DENIED.
  rpc SearchEmailHistory(SearchEmailHistoryRequest) returns (SearchEmailHistoryResponse);
  // GetEmailHistoryItem trả một dòng kèm người nhận và cảnh báo. Lỗi: NOT_FOUND, PERMISSION_DENIED.
  rpc GetEmailHistoryItem(GetEmailHistoryItemRequest) returns (GetEmailHistoryItemResponse);
  // GetEmailRuleHealth trả tình trạng gửi theo quy tắc cho trang Quy tắc email.
  rpc GetEmailRuleHealth(GetEmailRuleHealthRequest) returns (GetEmailRuleHealthResponse);
}

enum SmtpTlsMode {
  SMTP_TLS_MODE_UNSPECIFIED = 0; // Không hợp lệ khi lưu.
  SMTP_TLS_MODE_IMPLICIT = 1; // TLS ngay.
  SMTP_TLS_MODE_STARTTLS = 2; // STARTTLS bắt buộc.
}

enum EmailResult {
  EMAIL_RESULT_UNSPECIFIED = 0; // Khi lọc: mọi kết quả.
  EMAIL_RESULT_WAITING = 1; // Đang chờ.
  EMAIL_RESULT_SENT = 2; // Đã gửi: máy chủ đã nhận.
  EMAIL_RESULT_POSSIBLY_DUPLICATE = 3; // Đã gửi, có thể trùng.
  EMAIL_RESULT_FAILED = 4; // Không gửi được, kèm error_code.
  EMAIL_RESULT_TOO_OLD = 5; // Bỏ vì quá cũ.
  EMAIL_RESULT_CLOSED = 6; // Bỏ vì cảnh báo đã đóng.
}

enum EmailKind {
  EMAIL_KIND_UNSPECIFIED = 0; // Không có trong phản hồi.
  EMAIL_KIND_IMMEDIATE = 1; // Gửi ngay.
  EMAIL_KIND_DIGEST = 2; // Gom.
  EMAIL_KIND_NOTICE = 3; // Báo nhóm bị xoá.
  EMAIL_KIND_DROPPED = 4; // Dòng ghi việc không gửi.
}

message GetSmtpConfigRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log.
}

message GetSmtpConfigResponse {
  uint64 version = 1; // 0: chưa khai.
  string host = 2; // Máy chủ.
  uint32 port = 3; // Cổng.
  SmtpTlsMode tls_mode = 4; // Cách lên TLS.
  repeated CertificateInfo ca = 5; // Rỗng: CA hệ thống.
  string username = 6; // Rỗng: không đăng nhập.
  bool has_password = 7; // Đã lưu mật khẩu.
  bool secret_readable = 8; // false: phải nhập lại.
  string from_address = 9; // Địa chỉ gửi.
  bool enabled = 10; // Đang bật.
}

message SaveSmtpConfigRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log.
  uint64 version = 3; // Bản đang sửa; 0 khi khai lần đầu.
  string host = 4; // Máy chủ.
  uint32 port = 5; // Cổng.
  SmtpTlsMode tls_mode = 6; // Cách lên TLS.
  optional string ca_pem = 7; // Vắng: giữ; rỗng: CA hệ thống.
  string username = 8; // Rỗng: không đăng nhập, bỏ mật khẩu đã lưu.
  optional bytes password = 9; // Vắng: giữ. bytes để xoá được sau khi dùng.
  string from_address = 10; // Địa chỉ gửi.
  bool enabled = 11; // Bật hay tắt.
}

message SaveSmtpConfigResponse {
  uint64 version = 1; // Bản vừa lưu.
}

message TestSmtpRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log.
  string recipient = 3; // Địa chỉ nhận thư thử.
}

message TestSmtpResponse {
  bool accepted = 1; // true: máy chủ đã nhận; không nghĩa là thư tới hộp thư.
  string code = 2; // EDR-TEST-… ghi trong thư.
  string error_code = 3; // Mã ở mục 21.2.
}

message SearchEmailHistoryRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log.
  string recipient = 3; // Địa chỉ đầy đủ; rỗng: mọi.
  string rule_id = 4; // Rỗng: mọi quy tắc.
  EmailResult result = 5; // UNSPECIFIED: mọi.
  uint32 page_size = 6; // 1–100.
  string page_token = 7; // Rỗng ở trang đầu.
}

message EmailHistoryEntry {
  string email_id = 1; // ID dòng.
  google.protobuf.Timestamp created_at = 2; // Lúc tạo.
  string rule_id = 3; // Quy tắc.
  string rule_name = 4; // Tên lúc tạo.
  repeated string recipients = 5; // Người nhận.
  uint32 alert_count = 6; // Số cảnh báo.
  EmailResult result = 7; // Kết quả.
  EmailKind kind = 8; // Loại.
  string error_code = 9; // Lý do, khi có.
  optional google.protobuf.Timestamp finished_at = 10; // Vắng khi đang chờ.
  uint32 top_severity = 11; // Mức cao nhất; 0 khi không có mục.
}

message SearchEmailHistoryResponse {
  repeated EmailHistoryEntry entries = 1; // Mới trước.
  string next_page_token = 2; // Rỗng: hết.
}

message GetEmailHistoryItemRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log.
  string email_id = 3; // Dòng cần xem.
  string page_token = 4; // Trang cảnh báo, 100 một trang.
}

message EmailRecipientResult {
  string address = 1; // Địa chỉ.
  string state = 2; // pending, accepted, rejected hay removed.
  uint32 smtp_code = 3; // 0 khi chưa có.
  string detail = 4; // Mã ở mục 21.2.
}

message EmailHistoryAlert {
  bytes alert_id = 1; // Để dựng liên kết.
  string detection_name = 2; // Tên luật.
  uint32 severity_id = 3; // Mức.
  repeated string hostnames = 4; // Máy.
  bool closed = 5; // Đã đóng.
  google.protobuf.Timestamp matched_at = 6; // Lúc khớp.
  repeated string delivered_to = 7; // Địa chỉ đã nhận cảnh báo này.
  repeated string rejected_for = 8; // Địa chỉ bị từ chối hẳn cho cảnh báo này.
  uint32 unknown_attempts = 9; // Số lượt không rõ đã tới chưa.
}

message GetEmailHistoryItemResponse {
  EmailHistoryEntry entry = 1; // Dòng.
  repeated EmailRecipientResult recipients = 2; // Kết quả từng người.
  repeated EmailHistoryAlert alerts = 3; // Một trang cảnh báo.
  string next_page_token = 4; // Rỗng: hết.
  uint32 attempts = 5; // Số lần đã thử.
}

message GetEmailRuleHealthRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log.
}

message EmailRuleHealth {
  string rule_id = 1; // Quy tắc.
  uint32 waiting = 2; // Thư chưa xong.
  uint32 failed_24h = 3; // Thư không gửi được.
  uint32 rejected_recipients_24h = 4; // Địa chỉ bị từ chối.
  optional google.protobuf.Timestamp last_sent_at = 5; // Lần gửi được gần nhất.
}

message GetEmailRuleHealthResponse {
  repeated EmailRuleHealth rules = 1; // Quy tắc có hoạt động trong 30 ngày.
}
```

### 25.3 REST

| Tuyến | RPC | Quyền |
| --- | --- | --- |
| `GET /api/v1/integrations` (thêm khoá `smtp`) | `GetOverview` | `integrations.read` |
| `GET`, `PUT /api/v1/integrations/smtp` | `GetSmtpConfig`, `SaveSmtpConfig` | `integrations.write` |
| `POST /api/v1/integrations/smtp/test` | `TestSmtp` | `integrations.write` |
| `POST /api/v1/email-history/search` | `SearchEmailHistory` | `email_rules.write` |
| `GET /api/v1/email-history/{email_id}` | `GetEmailHistoryItem` | `email_rules.write` |
| `GET /api/v1/email-history/rule-health` | `GetEmailRuleHealth` | `email_rules.write` |

Tìm lịch sử dùng `POST` để địa chỉ người nhận không nằm trong URL và log truy cập. `PUT` SMTP đặt trần thân 128 KiB; mật khẩu đọc thẳng thành `[]byte` như khoá của SIEM. Trang 50 dòng, phân trang theo khoá `(created_at, email_id)`, nên dòng mới tới không xô lệch trang sau. Các mã lỗi chung như mục 9.2.

```sql
-- name: search_history
-- $1, $2: khoá dòng cuối trang trước (NULL ở trang đầu); $3: địa chỉ (rỗng: mọi); $4: quy tắc (NULL: mọi);
-- $5: kết quả (rỗng: mọi); $6: cỡ trang cộng 1.
SELECT e.email_id, e.created_at, e.rule_id, e.rule_name, e.kind, e.state, e.possibly_duplicate, e.error_code,
  e.finished_at,
  (SELECT count(*) FROM email_item i WHERE i.email_id = e.email_id) AS alert_count,
  (SELECT coalesce(max(i.severity_id), 0) FROM email_item i WHERE i.email_id = e.email_id) AS top_severity,
  ARRAY(SELECT r.address FROM email_recipient r WHERE r.email_id = e.email_id ORDER BY r.address) AS recipients
FROM email e
WHERE ($1::timestamptz IS NULL OR (e.created_at, e.email_id) < ($1, $2::uuid))
  AND ($3::text = '' OR EXISTS (SELECT FROM email_recipient r WHERE r.email_id = e.email_id AND r.address = $3))
  AND ($4::uuid IS NULL OR e.rule_id = $4)
  AND CASE $5::text
        WHEN '' THEN true
        WHEN 'waiting' THEN e.state IN ('waiting', 'sending', 'committing')
        WHEN 'sent' THEN e.state = 'sent' AND NOT e.possibly_duplicate
        WHEN 'possibly_duplicate' THEN e.state = 'sent' AND e.possibly_duplicate
        ELSE e.state = $5 -- failed, too_old, closed.
      END
ORDER BY e.created_at DESC, e.email_id DESC
LIMIT $6;
```

## 26. Email: quyền, kiểm toán và trang

| Quyền | Vai trò | Gồm |
| --- | --- | --- |
| `integrations.read` | Cả ba | Tình trạng gửi email, không có địa chỉ |
| `integrations.write` | Administrator | Cấu hình SMTP, thư thử |
| `email_rules.write` | Administrator | Quy tắc, lịch sử gửi, tình trạng theo quy tắc |

Cấu hình SMTP và lịch sử còn đòi `actor.all_groups` (Đ30); service tự kiểm, không chỉ dựa vào API Gateway.

| Hành động kiểm toán | `details` (không bao giờ có mật khẩu) | Ghi cùng giao dịch với |
| --- | --- | --- |
| `integration.smtp.save` | Trường đã đổi, host, port, tls_mode, from_address, username, CA (sha256), enabled; bị từ chối: `reason_code` | Cấu hình; lời bị từ chối ghi giao dịch riêng |
| `integration.smtp.test` | Địa chỉ thử, host, port | Giao dịch riêng **trước** khi nối |
| `integration.smtp.test_result` | `accepted`, `error_code` | Sau khi gửi, `context.WithoutCancel` |

Xem lịch sử không ghi kiểm toán, như xem cảnh báo.

**Trang Tích hợp** thêm thẻ "Email":

| Tình huống | Người dùng thấy |
| --- | --- |
| Chưa khai | "Chưa khai máy chủ email"; có thư chờ thì thêm số và "sẽ bỏ sau 24 giờ" |
| Đang tắt | "Đang tắt", số thư chờ |
| Đang gửi được | Lần gửi gần nhất, số chờ, số "không gửi được" trong 24 giờ |
| Không gửi được | Câu của mã lỗi, từ lúc nào, số chờ, thư chờ cũ nhất |
| Phải nhập lại mật khẩu | "Không mở được mật khẩu đã lưu, hãy nhập lại" |
| Số liệu cũ | "Không rõ tình trạng" và giờ cập nhật cuối |

Form (Administrator): địa chỉ, cổng, chế độ TLS (chọn chế độ thì gợi ý cổng 465 hay 587), CA, tên đăng nhập, mật khẩu (hiện "Đã lưu", không hiện lại), địa chỉ gửi, công tắc Bật, ô "Gửi thử tới" và nút gửi thử (chỉ khi không còn thay đổi chưa lưu). Kết quả thử ghi "Máy chủ đã nhận thư mã EDR-TEST-…, kiểm hộp thư", không ghi "thành công".

**Trang Lịch sử email** (`/email-history`, trong `adminRoutes`): bảng gồm giờ, quy tắc, người nhận, số cảnh báo, mức cao nhất, kết quả; lọc theo người nhận (địa chỉ đầy đủ), quy tắc và kết quả; "Tải thêm". Mở một dòng thấy từng người nhận (đã nhận đủ, còn thiếu, bị từ chối kèm lý do, đã gỡ), số lần thử và danh sách cảnh báo có liên kết, mỗi cảnh báo ghi ai đã nhận. Một dòng là một thư của hàng chờ: sau khi gộp, nó có thể đã đi thành nhiều thư thật. Dùng được bằng bàn phím. Trống: "Chưa có email nào trong 30 ngày".

## 27. Email: hành vi khi lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy |
| --- | --- | --- |
| Máy chủ email ngừng hay không nối được | Phần chưa gửi của mỗi quy tắc dồn vào một thư, thử giãn tới 60 giây, tối đa 24 giờ | "Không gửi được"; sau 15 phút có cảnh báo hệ thống; chạy lại thì mỗi quy tắc một thư gộp |
| Máy chủ treo, không trả lời | Trước dấu chấm: phiên bị cắt sau 2 phút. Sau dấu chấm: chờ 10 phút, tính một lượt không rõ. SIEM không ảnh hưởng | Như trên |
| Sai mật khẩu, máy chủ từ chối địa chỉ gửi, cấm chuyển tiếp | Tạm thời, thử tới 24 giờ | Mã tương ứng; sau 15 phút có cảnh báo |
| Một người nhận bị từ chối hẳn | Những người khác vẫn nhận | Lịch sử ghi người bị từ chối |
| Một người nhận lỗi tạm (`5.7.x`, hộp thư đầy) | Người khác nhận ngay; phần người đó thiếu dồn vào một thư chờ, thử tới 24 giờ; cảnh báo mới không chờ sau thư đó | Người đó "còn thiếu"; quá 24 giờ "không gửi được" |
| Mọi người nhận bị từ chối hẳn | `failed`, không thử lại | Lịch sử "không gửi được"; sau 15 phút không thư nào đi được thì có cảnh báo |
| Máy chủ nhận thư rồi đứt | Gửi lại, tối đa 3 lượt cho mỗi cảnh báo (Đ34) | "Có thể gửi trùng"; lượt thứ ba vẫn không rõ thì "không gửi được", lý do `DELIVERY_UNKNOWN`; không thư nào khác đi được trong 15 phút thì có cảnh báo hệ thống |
| PostgreSQL của Integration Service ngừng | Không nhận, không gửi; luồng gửi bỏ phiên, không ghi dấu chấm | Trang báo không lấy được tình trạng. Cảnh báo tới từ Alert Management sau 15 phút ([06.19 mục 21.3](19-alert-management.md#213-cảnh-báo-hệ-thống-của-alert-management)) |
| Một lần ghi của luồng gửi hỏng rồi kho chạy lại | Bỏ phiên, nhả khoá, giành lại, dọn thư dở; không thư nào kẹt | Thư đã gửi dở ghi "có thể trùng" |
| Kho từ chối vĩnh viễn việc ghi một thư | Thư đó `failed` `STORE_REJECTED`, các thư khác đi tiếp | Lịch sử "không gửi được" |
| Integration Service ngừng | Dòng khớp chờ ở Alert Management; thư đang chờ nằm trong database | Như trên |
| Alert Management ngừng | Thư đã nhận vẫn gửi đúng hạn | |
| Redpanda ngừng | Email chạy bình thường; cảnh báo hệ thống của nó chờ trong `alert_outbox` | Cảnh báo SMTP tới sau khi Redpanda chạy lại |
| Mất tệp khoá | Không giành thư nào | "Phải nhập lại mật khẩu"; sau 15 phút có cảnh báo |
| Mạng EDR chưa nhận ra | Không nối ra ngoài | `POLICY_UNREADY` |
| Đồng hồ máy chủ nhảy tới hơn 24 giờ | Thư chờ bị coi là quá hạn, có dòng lịch sử cho từng thư | "Không gửi được" |

Khoá quy tắc và khoá gửi được PostgreSQL nhả khi kết nối đứt. Triển khai một máy thì PostgreSQL và service cùng mất điện. Khi tách máy, máy của service mất điện thì PostgreSQL chỉ nhả khoá lúc TCP keepalive của nó phát hiện (mặc định Linux hơn 2 giờ); trong lúc đó bản khác không gửi được, và sau 15 phút có cảnh báo vì thư quá hạn gửi (mục 24). Đặt `tcp_keepalives_idle` là việc của hướng dẫn triển khai.

Đồng hồ bị chỉnh lùi không làm thư nằm chờ: thư có hạn quá xa được gửi ngay, mốc hỏng ở tương lai kéo về bây giờ, trần 10 thư bỏ qua thư "tạo ở tương lai". Hạn 24 giờ tính bằng tuổi mà Alert Management đo rồi cộng vào đồng hồ của Integration Service, nên hai máy lệch giờ không làm thư hết hạn sớm hay muộn.

## 28. Email: cấu hình, số đo, triển khai

| Biến | Mặc định | Ghi chú |
| --- | --- | --- |
| `EDR_INTEGRATION_SERVICE_TIMEZONE` | `Asia/Ho_Chi_Minh` | Tên múi giờ IANA cho giờ trong thư; sai thì không khởi động. Nhúng `time/tzdata` |
| `EDR_API_GATEWAY_ORIGIN` | đã có | Nay còn dựng liên kết, `EHLO` và `Message-ID`. Compose đã đòi biến này; rỗng thì không cho bật SMTP (`CONSOLE_ORIGIN_REQUIRED`) |

Bốn worker (một ưu tiên thư thử lại), 2 phút trước dấu chấm và 10 phút sau, 3 lượt không rõ, giãn 10–60 giây, 10 thư trong 10 phút, liệt kê 100, 24 giờ, 30 ngày, thăm dò 5 phút, theo dõi 10 giây, ngưỡng 15 phút, khoẻ lại 5 phút, số liệu cũ 1 phút là hằng trong mã. Hạn dừng: thôi giành thư, chờ lượt đang gửi trong phần drain của `EDR_SHUTDOWN_TIMEOUT`; hết hạn thì đóng kết nối, lần sau theo bảng 22.4.

Số đo: `edr_integration_email_total{state}` (thư kết thúc), `edr_integration_email_attempts_total{result}`, `edr_integration_email_waiting`, `edr_integration_email_oldest_waiting_seconds`, `edr_integration_email_sender_restarts_total` (phiên gửi bị bỏ vì lỗi kho), `edr_integration_email_store_rejected_total`, histogram `edr_integration_email_latency_seconds` (mỗi cảnh báo một lần: từ `topic_at`, giờ broker nhận bản tin, tới lúc máy chủ thư nhận cho người đầu tiên; âm do lệch đồng hồ thì ghi 0; cảnh báo không qua topic không tính).

**Lab.** Máy chủ thư giả `mail.lab` chỉ ở mạng `external`, có STARTTLS, TLS ngay và đăng nhập, chứng chỉ do `scripts/lab-env.sh` sinh; đề xuất Mailpit ghim digest (chưa kiểm, mục 31). Test đọc thư qua API của nó từ trong mạng `external`.

**Nâng cấp và đường lùi**: thứ tự ở [06.19 mục 25](19-alert-management.md#25-email-cấu-hình-số-đo-triển-khai). Integration Service mới nhận thêm chứng chỉ client `alert-management`, chính sách mTLS theo từng RPC. Lùi Integration Service: thư chờ nằm lại trong database, gửi khi nâng lại nếu còn trong hạn; dòng khớp mới chờ ở Alert Management. Không chạy `goose down`.

## 29. Email: kiểm thử

Seam: biên Integration Service. Một đầu là `DeliverEmailMatches`; đầu kia là máy chủ SMTP do test điều khiển (STARTTLS và TLS ngay; trả mã bất kỳ theo bước; treo; đứt ở từng điểm). PostgreSQL thật, đồng hồ tiêm.

| Seam | Kịch bản | Dấu hiệu đúng | Phủ |
| --- | --- | --- | --- |
| unit | Dựng thư từ mục có IP, mã băm, ký tự đảo chiều, xuống dòng trong tên Máy, luật, nhóm, quy tắc | Thư giải mã ra không còn giá trị đã gieo; một `Subject`; liên kết đúng | Q9, mục 23 |
| unit, fuzz | Tên bất kỳ | Không thêm được tiêu đề thư; UTF-8 hợp lệ | mục 23 |
| 2 | Máy chủ không nêu STARTTLS; chèn dữ liệu trước bắt tay; CA sai; chỉ có cơ chế lạ | Đúng mã; máy chủ không nhận mật khẩu hay nội dung | Đ20 |
| 2 | Địa chỉ bị chặn; đổi host mà giữ mật khẩu | Không kết nối; `SECRET_REQUIRED` | Đ1 |
| 2 | Chưa khai, khai nhưng tắt, rồi bật sau 20 phút và sau 25 giờ | Chờ; một cảnh báo; bật thì một thư mỗi quy tắc; quá hạn thành `EXPIRED` | Đ21, Q21 |
| 2 | 200 Nghiêm trọng trong một phút, hai quy tắc | Mỗi quy tắc 10 gửi ngay và một thư gom đủ 190: liệt kê 100, đếm 90 | Đ22, Đ23, Q7 |
| 2 | Cảnh báo đóng giữa cửa sổ; đóng hết; mở lại | Bị bỏ có dòng `closed`; thư rỗng không gửi | Q36, Đ27 |
| 2 | Tăng lên Nghiêm trọng khi đang chờ gom | Gửi ngay, đúng một lần | Đ19 |
| 2 | Máy chủ ngừng 23 giờ; 25 giờ | Một thư gộp mỗi quy tắc, mỗi người nhận đúng một thư; phần quá hạn `EXPIRED` | Đ24, Q21 |
| 2 | 4xx, rồi nhận; một người 550, một người 450, một người 5.7.1 | Người 550 bỏ; người khác nhận đúng một lần; `RELAY_DENIED` thử tiếp | Đ31 |
| 2 | Đứt ở từng điểm của bảng 22.4; giết tiến trình ở 5–9 | Đúng cột "Sau khi chạy lại"; chỉ 7, 8, 10 và 16 có thể trùng | Q40 |
| 2 | Đứt sau dấu chấm rồi có cảnh báo mới của quy tắc | Một thư mang cả hai, `Message-ID` mới, lịch sử ghi có thể trùng; không mất cảnh báo nào | Đ24 |
| 2 | Làm giao dịch ghi kết quả, rồi câu `mark_committing`, hỏng một lần trong khi kết nối khoá còn sống | Phiên bị bỏ, khoá nhả rồi giành lại; không thư nào còn `sending` hay `committing`; thư đi | Đ35, phát hiện 1 |
| 2 | Một thư có dữ liệu làm câu ghi lỗi SQLSTATE `23` | Chỉ thư đó `failed` `STORE_REJECTED`; thư sau vẫn đi; không lặp | Đ35, phát hiện 1 |
| 2 | Một người nhận trả `450 5.7.1` suốt 3 giờ, 1.000 cảnh báo đã tồn, rồi một cảnh báo Nghiêm trọng mới; sau đó người đó nhận được | Nhiều nhất một thư đang thử lại cho quy tắc; cảnh báo mới tới người khác trong 60 giây; người kia nhận một thư; không ai nhận lại cái đã có | Đ24, Q40, phát hiện 2 |
| 2 | Một người lỗi tạm, rồi máy chủ ngừng, rồi chạy lại | Người đã nhận chỉ nhận phần mới; người lỗi nhận phần còn thiếu | Đ24, phát hiện 2 |
| 2 | Cảnh báo đã có dòng `too_old`, rồi được giao lại với tuổi mới; dòng `EXPIRED` chưa tới ai; dòng đã có người nhận | Hai ca đầu sinh thư; ca ba bị bỏ qua | Đ33, phát hiện 4 |
| 2 | Lời giao có `rules_version` cũ hơn; rồi khôi phục Alert Management (số nhỏ hơn hẳn) | Danh sách cũ không đè; phản hồi trả số đang giữ; sau khi bên kia vượt qua, danh sách được áp | Đ32, phát hiện 5 |
| 2 | Một cảnh báo trong lô làm câu `insert_item` lỗi `23` | Khoá đó ở `rejected`; phần còn lại được nhận | phát hiện 8 |
| 2 | Máy chủ trả lời sau dấu chấm sau 5 phút; luôn trả lời sau 11 phút | Ca đầu: một bản, `sent`. Ca sau: đúng 3 bản rồi `DELIVERY_UNKNOWN`, lịch sử có dòng, có cảnh báo hệ thống | Đ34, phát hiện 9 |
| 2 | Thư đang thử lại của một quy tắc treo ở bước chờ trả lời; quy tắc đó có cảnh báo Nghiêm trọng mới | Thư mới đi ngay, không chờ thư treo | Đ24, Q40 |
| unit | Tên luật, nhóm, quy tắc, Máy có `203.0.113.9:443`, URL, `[2001:db8::1]:443`, `CORP\\an`, `/home/an/x/y`; `std::string`, giờ `22:40:00` | Giá trị nhạy cảm bị ẩn; hai chuỗi cuối còn nguyên | Q9, phát hiện 10 |
| 2 | Thư báo nhóm không còn được máy chủ nhận; hai người nhận cùng lỗi tạm mà tập nợ khác nhau | Thư báo `sent`; lượt thử giãn đúng 10–60 giây, không chạy liên tục | 22.3 |
| 2 | Kết quả của một lượt cũ (sai `attempts`) tới sau lượt mới; một người nhận được, một người bị từ chối | Không đổi người nhận nào; ca sau tính là thành công (`smtp_success`) | phát hiện 13 |
| 2 | Bản tin vào topic thật, máy chủ thư nhận sau 5 giây | Histogram ghi khoảng 5 giây tính từ `topic_at`; đồng hồ lệch âm thì 0 | ticket 13, phát hiện 14 |
| 2 | Hai bản cùng chạy, bản giữ khoá mất kết nối giữa lúc gửi | Lượt cũ không ghi dấu chấm; nhiều nhất một thư trùng | 22.2 |
| 2 | Giao lại cùng lô; lô đến ngược thứ tự; cập nhật cũ tới sau | Không thêm thư; mức và danh sách người nhận không lùi | Đ14 |
| 2 | Sửa người nhận khi thư đang chờ lần đầu, khi đang thử lại; gỡ rồi thêm lại | Người bị gỡ không nhận, lịch sử ghi đã gỡ; thêm lại thì nhận phần còn nợ | Đ25 |
| 2 | Mọi người nhận bị từ chối, không có thư khác | Sau 15 phút một cảnh báo; thăm dò tốt xoá dấu | Đ26 |
| 2 | SMTP hỏng 14 rồi 16 phút; không có thư nào chờ | 14: không báo; 16: một cảnh báo (nhờ thăm dò) | Q19 |
| 2 | Máy chủ thư treo trong khi SIEM đang gửi | Độ trễ dòng SIEM không đổi | ticket 16 |
| 2 | Khôi phục PostgreSQL về bản cũ, chạy `mark_restored`, đối soát | Không thiếu; thư lặp ghi "có thể trùng" | Đ28 |
| 2 | Lịch sử 30 và 31 ngày; phân trang khi có dòng mới; tìm theo người nhận, quy tắc, kết quả | Dọn đúng; trang không lặp, không sót | ticket 17 |
| 2 | Múi giờ; biến sai | Giờ đúng múi; không khởi động | Đ29 |
| 2 | Đồng hồ tiêm lùi 1 giờ khi có thư chờ, đang lỗi đường và đã đủ 10 thư | Thư vẫn đi; cảnh báo vẫn báo đúng hạn; trần không kẹt | mục 27 |
| 2 | Tên luật, nhóm, Máy dài quá trần hay có ký tự điều khiển trong một lô | Cả lô được nhận; chuỗi được cắt và làm sạch | 22.1 |
| 2 | Read-only, SOC Analyst, Administrator bị giới hạn nhóm gọi mọi tuyến ghi và lịch sử | 403 kèm kiểm toán; mật khẩu không có trong log, kiểm toán, phản hồi | Đ30 |
| 1 | `lab-smoke`: KT-05 gây cảnh báo Nghiêm trọng | Thư tới máy chủ giả, đúng liên kết; tìm mọi IP, tài khoản, đường dẫn, mã băm đã gieo trong thư: không có | Q9, Q40 |
| 1 | `lab-console`: khai, gửi thử, tạo quy tắc, mở liên kết khi chưa đăng nhập | Đăng nhập xong về đúng cảnh báo | ticket 13 |
| 1 | `lab-siem` hoặc bài tải email: đo độ trễ từ lúc bản tin lên topic tới lúc thư vào máy chủ giả; giết Alert Management rồi Integration Service giữa cửa sổ gom | p95 ≤ 60 giây cho Nghiêm trọng; không mất | Q40, ticket 13 |
| 1 | `lab-upgrade` từ cuối Đợt 1, lùi rồi lên lại | Cảnh báo cũ không sinh thư; SIEM không đổi | ticket 18 |

## 30. Email: tài liệu sửa sau khi duyệt và thứ tự làm

| Tài liệu | Sửa |
| --- | --- |
| [04.3](../03-kien-truc-backend.md) | 8.1, 9.12 (email chạy thật, đối soát, lời gọi Alert Management → Agent Management), 11.7, 12.2 (bảng mới), sơ đồ. Sửa trước khi viết mã phần chép cây |
| [06.23](23-danh-tinh-va-quan-tri.md) | 1.2 (tuyến mới, `all_groups`) |
| [06.19](19-alert-management.md) | Theo mục 27 của nó |
| `scripts/proto-sync.sh`, `.golangci.yml` | Ba tệp proto mới |
| [GLOSSARY](../../GLOSSARY.md), [README](README.md) | Thuật ngữ; trạng thái LLD |

Đề xuất sửa ticket theo thiết kế:

| Bước | Ticket | Nội dung, gồm phần thêm so với ticket hiện tại |
| --- | --- | --- |
| 1 | [12](../../.scratch/phase-5-siem-email-tip/issues/12-khai-may-chu-email-va-gui-thu.md) | Cấu hình, hai chế độ TLS, thăm dò, tình trạng, thư thử, thay đổi ở `outbound` |
| 2 | [13](../../.scratch/phase-5-siem-email-tip/issues/13-email-ngay-khi-nghiem-trong.md) | Quy tắc, `email_match`, hai RPC giao, đối soát, chứng chỉ client, gửi ngay, đường về sau đăng nhập |
| 3 | [14](../../.scratch/phase-5-siem-email-tip/issues/14-quy-tac-theo-nhom-va-nguon.md) | RPC cây nhóm ở Agent Management, bản chép, xét lại, thư báo nhóm bị xoá, cảnh báo đồng bộ |
| 4 | [15](../../.scratch/phase-5-siem-email-tip/issues/15-gom-email.md) | Gom, trần theo quy tắc, liệt kê 100, lọc đã đóng, tăng mức |
| 5 | [16](../../.scratch/phase-5-siem-email-tip/issues/16-may-chu-email-hong-khong-sot.md) | Gộp theo phần còn nợ, 24 giờ, trần 3 lượt không rõ, cảnh báo hệ thống của cả hai service, sửa script khôi phục, test giết tiến trình và test lỗi kho |
| 6 | [17](../../.scratch/phase-5-siem-email-tip/issues/17-lich-su-gui-30-ngay.md) | Lịch sử, thêm "bỏ vì cảnh báo đã đóng" và thư báo, dọn; thư chờ quá 24 giờ hiện "không gửi được" (Đ27) |
| 7 | [18](../../.scratch/phase-5-siem-email-tip/issues/18-nghiem-thu-dot-2.md) | Máy chủ thư giả ở lab, đo Q40, nâng cấp và lùi |

## 31. Email: việc còn mở

| # | Việc | Căn cứ | Ai quyết, khi nào |
| --- | --- | --- | --- |
| 1 | Không đọc thư trả lại: "đã gửi" chỉ nghĩa là máy chủ nhận. Đề xuất `from_address` là hộp thư có người xem | Mục 22 | Người triển khai |
| 2 | Cả Integration Service lẫn PostgreSQL của nó ngừng: chỉ còn cảnh báo trên Console, không email, không SIEM. Cần giám sát từ ngoài | Mục 27, [việc mở 6](#17-việc-còn-mở) | Người dùng, khi thêm cảnh báo Prometheus |
| 3 | Lưu cấu hình SIEM (Đợt 1) chưa đòi `all_groups`; sẽ theo cùng luật với Đ30, sửa ở nhánh khác | Mục 10 | Nhánh sửa SIEM |
| 4 | Mailpit làm máy chủ thư giả chưa được kiểm (STARTTLS bắt buộc, đăng nhập, API đọc thư) | Mục 28 | Người làm ticket 12 |
| 5 | Cảnh báo "Không gửi được email" gộp theo ngày: đợt hỏng thứ hai trong ngày không sinh cảnh báo mới | Mục 24, [việc mở 12](#17-việc-còn-mở) | Người duyệt |
| 6 | Người nhận của một quy tắc thấy địa chỉ của nhau ở `To` | Mục 23 | Người duyệt |
| 7 | Tên tài khoản đứng một mình (không kèm miền, không nằm trong đường dẫn) do người đặt gõ vào tên luật, tên nhóm hay tên quy tắc lọt qua bộ lọc | Mục 23, Q9 | Người duyệt |
| 8 | Máy chủ thư giới hạn tốc độ bằng 4xx thì thư dồn lại và thử giãn tới 60 giây; chưa có nút chỉnh tốc độ gửi | Mục 22.3 | Khi có máy chủ thư thật |
| 9 | Cảnh báo bị mọi người nhận từ chối hẳn vẫn tính là đã có email: sửa địa chỉ sai rồi, cảnh báo đang tiếp diễn đó không được gửi lại (chỉ cảnh báo mới). Đề xuất giữ vậy, vì gửi lại theo mỗi bản tin sinh một dòng "không gửi được" mỗi lần | Mục 22.1, Đ33 | Người duyệt |

## 32. Email: kiểm tra bản nháp

Ngày 28/12/2026, sau lượt sửa theo review độc lập. Các khối được trích thẳng từ mục 19–31.

- **Đã chạy, PostgreSQL 16.16** (container tạm không mạng, đã xoá): migration `00001` rồi DDL mục 20 bằng role migration; bằng role runtime `PREPARE` cả 66 câu SQL có tên ở mục 22, 24 và 25, rồi một kịch bản chạy tay các bước của chúng. Đúng kỳ vọng: chưa khai SMTP thì quy tắc bị giữ lại; một người nhận lỗi tạm thì người khác xong, cảnh báo mới đi thư riêng và thư cũ gộp vào, chỉ người lỗi còn nợ ba cảnh báo; đường lỗi rồi có cảnh báo mới thì hai tập nợ khác nhau, mỗi người chỉ nợ phần thiếu; dọn đầu phiên sau `committing` tính một lượt không rõ và ghi có thể trùng; mục ba lượt không rõ, mục đóng, mục quá hạn được chọn đúng; mục hết hạn đã tới hai người vẫn chặn cặp và dòng ghi ai chưa nhận; người đã gỡ rời lượt gửi, thêm lại thì nợ tiếp; dòng `too_old` không chặn cặp, dòng giữ thì chặn, chèn trùng bị từ chối; thư kẹt `committing` 20 phút hiện ở `unsendable_since`; thư báo không sinh hai lần; lịch sử lọc đúng; dọn quá 30 ngày; runtime không xoá được cấu hình và bộ đếm.
- **Đã đo** (cùng container, máy 20 lõi, dữ liệu sinh): 101.000 thư, mỗi thư 2 cảnh báo và 3 người nhận: tìm lịch sử theo các kiểu lọc 1–34 ms (chậm nhất là theo người nhận); `next_due` với 1.000 thư chờ 9–15 ms; `overdue_emails` 17 ms; `missing_keys` 1.000 khoá 7 ms; dọn một lô 1.000 thư 41 ms.
- **Đã đo cỡ thông điệp** bằng `buf convert` từ `DeliverEmailMatchesRequest` ở trần, chữ 4 byte: 200 cảnh báo cùng 100 quy tắc là 4.401.604 byte, **vượt trần 4 MiB** của gRPC, nên lời gọi phải chia theo cỡ (3 MiB, [06.19 mục 21.1](19-alert-management.md#211-hàng-chờ-và-lời-gọi)); một cảnh báo ở trần 19.217 byte; 200 quy tắc ở trần 1.117.204 byte.
- **Đã chạy, buf:** như [06.19 mục 29](19-alert-management.md#29-email-kiểm-tra-bản-nháp), gồm phần mục 25.1 ghép vào `integration_service.proto` và tệp `email.proto`.
- **Đã đọc nguồn:** RFC 5321 mục 4.5.3.2.6 nêu 10 phút chờ trả lời sau dấu chấm kết thúc.
- **Đã xem trong mã thư viện chuẩn Go** (lượt viết đầu): `net/smtp` đọc bằng bộ đệm mới sau `StartTLS`, và dấu chấm kết thúc chỉ được ghi khi đóng luồng `DATA`.
- **Chưa chạy:** mã Go (chưa có), gồm goroutine điều phối, việc bỏ phiên khi kho lỗi, chọn nhóm người nhận và `SAVEPOINT` từng mục; hội thoại SMTP (STARTTLS, đăng nhập, mã lỗi, chờ 10 phút) với bất kỳ máy chủ nào; Mailpit; bảng 22.4 khi giết tiến trình thật; khôi phục bằng `scripts/lab-restore.sh` kèm `mark_restored`; bộ lọc nội dung thư.
- **Chưa làm:** review lại sau lượt sửa này và tự duyệt (bước 5).
