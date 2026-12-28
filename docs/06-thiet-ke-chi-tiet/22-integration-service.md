# 06.22 · Integration Service: kết nối ra ngoài và gửi SIEM

| Thuộc tính | Giá trị |
| --- | --- |
| Trạng thái | Đã duyệt (tự duyệt, 28/12/2026), Đợt 1 của Phase 5. Đã có mã: hàm dựng CEF (ticket 02); khung dịch vụ, database, tình trạng "chưa khai" và trang Tích hợp (ticket 03); cấu hình SIEM, bản thử và bộ nhận lab (ticket 04); từ chối sai chứng chỉ và chặn đường vào EDR (ticket 05); luồng gửi cảnh báo và công tắc Bật (ticket 06); đóng sạch theo nhịp, gửi lại khi đứt, nhận ra topic đổi và `lab-siem` (ticket 07); khoảng chưa gửi khi tắt và gửi lại bằng tay (ticket 08); biết SIEM đang hỏng và cảnh báo hệ thống (ticket 09); bài nghiệm thu của Đợt 1 trên lab, chờ CI chạy (ticket 10) |
| HLD cha | [04.3](../03-kien-truc-backend.md) v1.18, mục 8.1, 9.10 bước 14, 11.7, 12 |
| Căn cứ | [Spec Phase 5](../../.scratch/phase-5-siem-email-tip/spec.md), [ADR 0017](../adr/0017-gui-siem-bang-go-trong-integration-service.md), [kế hoạch, quyết định Q1–Q40 của Phase 5](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5) |
| Ticket | [01–10](../../.scratch/phase-5-siem-email-tip/issues/01-lld-integration-service-va-siem.md) |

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
