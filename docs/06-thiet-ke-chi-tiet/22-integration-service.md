# 06.22 · Integration Service: kết nối ra ngoài và gửi SIEM

| Thuộc tính | Giá trị |
| --- | --- |
| Trạng thái | Đã duyệt (tự duyệt, 28/12/2026), Đợt 1 của Phase 5. Đã có mã: hàm dựng CEF (ticket 02); khung dịch vụ, database, tình trạng "chưa khai" và trang Tích hợp (ticket 03); cấu hình SIEM, bản thử và bộ nhận lab (ticket 04); từ chối sai chứng chỉ và chặn đường vào EDR (ticket 05); luồng gửi cảnh báo và công tắc Bật (ticket 06); đóng sạch theo nhịp, gửi lại khi đứt, nhận ra topic đổi và `lab-siem` (ticket 07); khoảng chưa gửi khi tắt và gửi lại bằng tay (ticket 08); biết SIEM đang hỏng và cảnh báo hệ thống (ticket 09); bài nghiệm thu của Đợt 1 trên lab, chờ CI chạy (ticket 10). **Phần email (mục 19–32, Đợt 2): đã duyệt (tự duyệt, 28/12/2026) sau bốn lượt review độc lập. Đã có mã: máy chủ thư, thư thử, thăm dò, tình trạng và cảnh báo hệ thống (ticket 12); nhận cảnh báo, hàng chờ, gửi ngay và gom, thử lại, hạn 24 giờ, nội dung thư và số đo (ticket 13, gồm phần gửi của ticket 15 và 16). Lịch sử gửi, tình trạng theo quy tắc, việc dọn 30 ngày và phần Console của chúng (ticket 17). Đã kiểm trên lab (ticket 18, mục 32).** Phần nguồn IoC (mục 33–48, Đợt 3): đã duyệt (tự duyệt, 28/12/2026) sau chín vòng review độc lập. Đã có mã: khai và sửa nguồn, client TAXII 2.1, kéo thử, bật, tắt, mục trên trang Tích hợp và server TAXII giả lập (ticket 21). Vòng kéo, bản chép, giao sang Detection engine và số đo (ticket 22); kéo đêm, bản chờ xác nhận và cảnh báo của nó (ticket 23); trần và số bỏ (ticket 25); xoá, xoá lại và cảnh báo nguồn đang hỏng (ticket 26). |
| HLD cha | [04.3](../03-kien-truc-backend.md) v1.18, mục 8.1, 9.10 bước 14, 11.7, 12 |
| Căn cứ | [Spec Phase 5](../../.scratch/phase-5-siem-email-tip/spec.md), [ADR 0017](../adr/0017-gui-siem-bang-go-trong-integration-service.md), [kế hoạch, quyết định Q1–Q40 của Phase 5](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5) |
| Ticket | [01–10](../../.scratch/phase-5-siem-email-tip/issues/01-lld-integration-service-va-siem.md), [11–18](../../.scratch/phase-5-siem-email-tip/issues/11-lld-email.md) (email), [19–27](../../.scratch/phase-5-siem-email-tip/issues/19-lld-nguon-ioc-va-tep-stix.md) (nguồn IoC) |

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

**Thay đổi 28/12/2026** Viết lại phần gửi email theo mô hình gọn hơn và sửa lỗi của lượt review thứ hai, **bản nháp, chưa duyệt**; mục 1–18 không đổi. (1) **Đã chốt** (tự duyệt, 28/12/2026): hàng chờ giữ một mục cho mỗi (quy tắc, cảnh báo, người nhận); thư dựng lúc gửi, từ các mục đến hạn của một cặp (quy tắc, người nhận); thử lại theo cặp, lượt không rõ đếm theo mục; trần Q7 đếm theo quy tắc; thư báo nhóm không còn tách riêng; bên gửi không so phiên bản quy tắc. Đ22–Đ25, Đ27 và Đ34 ghi lại theo đó, Đ35 bỏ trống. Thay các mục (1), (2) và phần bộ đếm ở mục (4) của dòng trên. Sửa theo: mục 19–32, [06.19](19-alert-management.md) mục 16–29. (2) Đề xuất của người viết, chưa chốt: lỗi kho của riêng một cặp (Đ36); lỗi `5.7.x` sau dấu chấm là tạm (Đ31); `GetEmailRuleHealth` đòi phạm vi toàn bộ (mục 26). Sửa theo: mục 19–32. Chưa sửa theo: 04.3, 06.23 mục 1.2, GLOSSARY, README của thư mục, ticket 12–18 (mục 30).

**Thay đổi 28/12/2026** Sửa phần email theo lượt review độc lập thứ ba, **bản nháp, chưa duyệt**; mục 1–18 không đổi. (1) **Đã chốt** (tự duyệt, 28/12/2026): trần Q7 đếm thư gửi ngay cho mỗi (quy tắc, người nhận), thay câu "trần Q7 đếm theo quy tắc" của dòng trên (Đ22, Đ23; `immediate_at` dời sang `email_pair`, bỏ `grant_immediate`); thư ghi mọi Máy và nhóm của cảnh báo (Đ37). (2) Hai lỗi mức chặn: lượt bỏ dở được nhả định kỳ từng cặp, không chỉ lúc giành khoá; đối soát so cả `matched_at`. (3) Quét hạn từng cặp khi một dòng hỏng; quên lượt hỏng của đợt đã đóng; lưu cấu hình xoá mốc hỏng; đổi nhóm không chép mục sang người mới; bỏ lượt sau `DATA` chỉ đóng kết nối; lệnh `AUTH` tự viết; thêm SQL tình trạng theo quy tắc. Sửa theo: mục 19–32, [06.19](19-alert-management.md) mục 16–29. Chưa sửa theo: 04.3, 06.23 mục 1.2, README của thư mục, ticket 12–18 (chờ duyệt).

**Thay đổi 28/12/2026** Theo lượt review độc lập thứ tư của phần email (không còn lỗi mức chặn) rồi tự duyệt; mục 1–18 không đổi. (1) **Đã chốt** (tự duyệt, 28/12/2026): `failing_since` tính cả cặp đang thử lại mà quá giờ không ai thử; quy tắc đổi sang "Mọi nhóm" thì người mới nhận mọi mục đang chờ; `insert_pairs` không so trước sau giữa giờ của hai bản; tham số mảng NULL được coi là rỗng; lượt có mốc quá 1 phút trong tương lai được nhả. Sửa theo: mục 20, 22.1, 22.2, 24, 29, 31, 32. (2) Duyệt mục 19–32: mọi điểm Đ có nhãn. Sửa theo: đầu trang, mục 19, [README](README.md), 04.3 v1.27, [06.23](23-danh-tinh-va-quan-tri.md) mục 1.2, GLOSSARY, ticket 11–18. Chưa sửa theo: `scripts/proto-sync.sh`, `.golangci.yml`, sửa cùng mã.

**Thay đổi 28/12/2026** Ticket 12: hợp đồng email của 06.22 và 06.19 vào `proto/` (tự duyệt, 28/12/2026). (1) Trường `smtp` và `SmtpStatus` chuyển từ khối mục 25.1 sang khối mục 9.1, không đổi nội dung. Sửa theo: mục 9.1, 25.1, `scripts/proto-sync.sh`, `gen/`. Chưa sửa theo: `.golangci.yml`, sửa cùng mã nếu cần luật mới.

**Thay đổi 28/12/2026** Theo ticket 12, khai máy chủ email và gửi thư thử (tự duyệt, 28/12/2026). Đã làm mục 20 (migration `00002`), 21, 24, phần mục 26 về cấu hình, thư thử và thẻ "Email", cùng gói mới `email`. Hàng gửi, `DeliverEmailMatches`, lịch sử và số đo `edr_integration_email_*` chưa có mã. Khác bản đã duyệt: (1) Thư thử dùng hạn riêng: 25 giây cả phiên và 8 giây chờ trả lời sau dấu chấm, không phải 2 phút và 10 phút của mục 21.1, vì API Gateway chỉ chờ 45 giây; máy chủ trả lời chậm hơn thì thư thử báo `CONNECTION_LOST` dù thư có thể vẫn tới. Sửa theo: mục 21.1. (2) Chưa khai máy chủ thì `stale` luôn sai và không có giờ của số liệu. Sửa theo: mục 9.1. (3) `SmtpStatus` thêm `updated_at` (trường 10): mục 26 đòi "giờ cập nhật cuối" khi số liệu cũ mà hợp đồng không có trường nào mang nó. Sửa theo: mục 9.1, `proto/`, `gen/`. (4) Kết quả thăm dò chỉ được ghi khi cấu hình còn đúng bản đã thăm dò (`probe_ok`, `probe_failed` thêm điều kiện theo `smtp_config.version`): không thì lượt thăm dò máy chủ cũ, xong sau khi Administrator lưu máy chủ mới, ghi đè tình trạng của máy chủ mới. Hai câu đã sửa chạy bằng test tích hợp với role runtime. Sửa theo: mục 24. (5) Lab có hai máy chủ thư giả vì một Mailpit chỉ nghe một chế độ: `mail.lab:587` (STARTTLS) và `smtps.lab:465` (TLS ngay). Mailpit v1.35.1 đã thử, giải quyết việc mở 4. Sửa theo: mục 28, 31. Chưa sửa theo: sơ đồ của 04.3 mục 1 và 9.12, vẽ liền khi email cảnh báo gửi được; bài lab khai máy chủ và gửi thử trên `lab-console`, `lab-smoke` thêm cùng hàng gửi (mục 29); số đo của mục 28.

**Thay đổi 28/12/2026** Theo ticket 13, Integration Service nhận cảnh báo và gửi thư (tự duyệt, 28/12/2026). Đã làm mục 22, 23, phần gửi của mục 27 và 28, trừ việc dọn lịch sử. (1) Mục 22.2: `close_closed` thêm `$7` (notice). Câu cũ cho lượt của cặp thư báo đóng luôn mục cảnh báo đã đóng của cùng quy tắc và người nhận, mà lượt đó không khoá cặp cảnh báo. (2) Mục 23: luật IPv4 ẩn bốn nhóm chữ số dài bao nhiêu cũng được; giới hạn "1–3 chữ số" mâu thuẫn với câu ẩn cả `10.0.19045.3803`. (3) Ghi rõ ba điều mã cần: tên quy tắc rỗng thành "(không tên)" (mục 22.1); `pick_pair` trả thêm tên quy tắc để dựng thư (mục 22.2); lần ghi kết quả đầu tiên không theo việc huỷ phiên (mục 22.3). Sửa theo: mục 22.1, 22.2, 22.3, 23, 32, 04.3 v1.31, danh mục LLD. Chưa sửa theo: `scripts/lab-restore.sh` chưa chạy `mark_restored` cho database của Integration Service (ticket 16, làm cùng bài lab của ticket 18).

**Thay đổi 28/12/2026** Theo ticket 17, lịch sử gửi, tình trạng theo quy tắc và dọn 30 ngày (tự duyệt, 28/12/2026). Thiết kế không đổi trừ: (1) Một đợt quét hạn đóng cả thư báo lẫn thư cảnh báo của một người bằng cùng một `send_id` và giờ, mà hai loại không bao giờ chung thư (Đ15), nên loại thư nằm trong khoá nhóm và khoá phân trang; `rule_health` và số "không gửi được" 24 giờ của thẻ Email cũng đếm theo nó. Sửa theo: mục 25.2, 25.3. (2) `SearchEmailHistory` trả `INVALID_ARGUMENT` theo từng ô cho `recipient`, `rule_id`, `result`, `page_size` như cho `page_token`; mã dòng không còn mục nào là `NOT_FOUND` với lý do `EMAIL_HISTORY_NOT_FOUND`, REST trả 404. Sửa theo: mục 25.2, 25.3 và `email.proto` (chỉ chú thích). (3) Lời đọc lịch sử hay `rule-health` mà Integration Service từ chối (Administrator bị giới hạn nhóm) được ghi kiểm toán; lời bị từ chối theo vai trò thì Identity & Access đã ghi. Đọc được thì vẫn không ghi. Sửa theo: mục 26. (4) Lời từ chối quyền của Integration Service mang lý do `FORBIDDEN`, nên API Gateway trả 403 thay vì 503 cho Administrator bị giới hạn nhóm, ở cả tuyến SIEM và máy chủ email. Sửa theo: mục 26. Chưa sửa theo: bài lab và đo tải của lịch sử (ticket 18).

**Thay đổi 28/12/2026** Theo lượt soát code cả Đợt 2 (tự duyệt, 28/12/2026). (1) Lần ghi kết quả một lượt gửi không còn thử mãi: nhiều nhất 15 lần, rồi bỏ kết quả, tăng `edr_integration_email_unrecorded_total`; thay câu "ghi lại tới khi được" của Đ36 (`CODING_STANDARDS.md`, "Thử lại có giới hạn"). Sửa theo: mục 19.2, 22.3, 28. (2) Lần khớp còn sống ngắn hơn cửa sổ gom đến hạn sớm, không hết hạn khi chưa được thử lần nào. Sửa theo: mục 22.1. (3) Hạn ghi kết quả khi đang dừng suy từ phần drain của `EDR_SHUTDOWN_TIMEOUT`, bỏ sàn 1 giây. Sửa theo: mục 22.3, 28. (4) Bộ lọc ẩn cả IPv6 đứng sau `nhãn:`. Sửa theo: mục 23. (5) Câu trả lời không đọc được của máy chủ thư không còn vào log ở bất kỳ bước nào. Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Ticket 18, nghiệm thu Đợt 2 (tự duyệt, 28/12/2026). Thiết kế không đổi. (1) Độ trễ của thư Nghiêm trọng đo ở `lab-smoke`, không phải `lab-siem` hay bài tải email như mục 29 ghi; ca giết tiến trình chạy ở test tích hợp. Sửa theo: dòng Trạng thái, mục 32. (2) `scripts/lab-restore.sh` đã chạy `mark_restored` cho database của Integration Service, giải quyết phần “Chưa sửa theo” của dòng ticket 13 ở trên. Sửa theo: mã đã có. Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Theo lượt soát riêng ticket 18 (tự duyệt, 28/12/2026). (1) Bảng kiểm thử ghi đúng nơi đo độ trễ và nơi chạy ca giết tiến trình. (2) Việc còn mở 3 của phần email đã chốt. Sửa theo: mục 29, 31. Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Ticket 19: thêm phần nguồn IoC vào cuối (mục 33–48) theo Q13, Q22–Q29, Q37–Q40 (người dùng, 27/12/2026). **Bản nháp**, chưa review, chưa duyệt; mục 1–32 không đổi. (1) Đề xuất của người viết, chưa chốt: Đ38, Đ41–Đ48, Đ55 ở mục 33.2; Đ39, Đ40, Đ49–Đ54 ở [06.17 mục 16.2](17-ioc.md#162-các-điểm-duyệt-cùng-lld). Sửa theo: mục 33–48, [06.17 mục 16–32](17-ioc.md#16-tệp-stix-và-danh-sách-của-nguồn-đợt-3-của-phase-5-mục-tiêu-và-ranh-giới), [README](README.md). Chưa sửa theo: mục 3, 9.1, 9.2, [04.3](../03-kien-truc-backend.md) mục 9.11, 11.7 và hình container, [06.19](19-alert-management.md), [06.23](23-danh-tinh-va-quan-tri.md), [GLOSSARY](../../GLOSSARY.md), `scripts/proto-sync.sh`, ticket 20–27; sửa sau khi duyệt.

**Thay đổi 28/12/2026** Sửa phần nguồn IoC theo review độc lập, **bản nháp, chưa duyệt**; mục 1–32 không đổi. Đề xuất của người viết, chưa chốt: (1) giao dịch giao kiểm lại nguồn còn bật; (2) xoá nguồn ghi việc xoá trước rồi mới gọi Detection engine, gọi tới khi được; (3) `Retry-After` không làm gọi dồn; (4) cắt lần giao ở 100.000 giá trị; (5) cảnh báo khi nguồn không còn IoC nào còn hạn. Sửa theo: mục 33.2, 35–40, 41.2, 43–48. Chưa sửa theo: [04.3](../03-kien-truc-backend.md), ticket 20–27; sửa sau khi duyệt.

**Thay đổi 28/12/2026** Theo review độc lập vòng 2 của phần nguồn IoC, **bản nháp, chưa duyệt**; mục 1–32 không đổi. Đề xuất của người viết, chưa chốt: (1) giao lại mọi bản chép mỗi ngày, kể cả nguồn tắt; (2) `Retry-After` không thay được phần giãn dần; (3) mốc kéo có chốt kiểm; (4) đối tượng lồng quá sâu chỉ bị đếm. Sửa theo: mục 35, 37.4, 38.2, 39.2, 39.4, 39.6, 44.3, 45. Chưa sửa theo: như dòng trên.

**Thay đổi 28/12/2026** Theo review độc lập vòng 3 của phần nguồn IoC, **bản nháp, chưa duyệt**; mục 1–32 không đổi. Đề xuất của người viết, chưa chốt: (1) lượt giao lại chỉ khôi phục, không gỡ; (2) đọc trang TAXII theo token. Sửa theo: mục 37.4, 39.4, 39.5, 44.3, 45. Chưa sửa theo: như các dòng trên.

**Thay đổi 28/12/2026** Theo review độc lập vòng 4, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) cột `held_stale` và câu nhận việc cho lượt xác nhận, để số cũ không áp lên bản chép mới; (2) `held_*` đổi theo mọi lần giao có `restore_only = false`. Sửa theo: mục 34, 36, 39.4, 39.5, 45. Chưa sửa theo: các mục đã nêu ở dòng Ticket 19.

**Thay đổi 28/12/2026** Theo review độc lập vòng 5, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) cột `mirror_at`, `held_mirror_at` thay cho `held_stale` của dòng trên; (2) thời hạn giữ việc và việc nhả việc của hai lượt không kéo. Sửa theo: mục 36, 38.2, 39.4, 39.5, 44.3, 45. Chưa sửa theo: các mục đã nêu ở dòng Ticket 19.

**Thay đổi 28/12/2026** Theo review độc lập vòng 6, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) `mirror_seq`, `acked_seq`, `held_seq` thay cho `mirror_at`, `held_mirror_at` của dòng trên; (2) xử lý `outdated` bằng một lượt kéo toàn bộ. Sửa theo: mục 36, 38.2, 39.3, 39.4, 39.5, 44.3, 45. Chưa sửa theo: các mục đã nêu ở dòng Ticket 19.

**Thay đổi 28/12/2026** Theo review độc lập vòng 7, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) bỏ `mirror_seq`, `acked_seq`, `held_seq` và câu `outdated` của hai dòng trên, dùng lại `held_stale`; (2) câu `mark_ioc_restored` trong thủ tục khôi phục. Sửa theo: mục 36, 38.2, 39.3, 39.4, 39.5, 44.3, 45, 46. Chưa sửa theo: các mục đã nêu ở dòng Ticket 19.

**Thay đổi 28/12/2026** Theo review độc lập vòng 8, **bản nháp, chưa duyệt**. Đề xuất của người viết, chưa chốt: (1) `mark_ioc_restored` không xoá bản chép mà bỏ `full_id`, và lượt giao lại đòi `full_id`; (2) nói đúng điều xảy ra khi quên câu khôi phục. Sửa theo: mục 39.4, 44.3, 45.

**Thay đổi 28/12/2026** Review độc lập vòng 9 không còn lỗi chặn; **Đã chốt** (tự duyệt, 28/12/2026) Đ38, Đ41–Đ48, Đ55 và phần nguồn IoC (mục 33–48). (1) Giới hạn của bản tốt khi khôi phục, số ngày hiệu lực lùi theo bản sao, câu khôi phục là bước bắt buộc của thủ tục. Sửa theo: Trạng thái, mục 33.2, 44.3, 45, 47, 48, [06.17 mục 21.2](17-ioc.md#212-kế-hoạch-ghi). Chưa sửa theo: các tài liệu ở mục 46, sửa cùng ticket viết mã của phần đó. Còn chờ người dùng: việc mở 1.
**Thay đổi 28/12/2026** Theo ticket 21, khai nguồn TAXII 2.1 và kéo thử (tự duyệt, 28/12/2026). Đã có mã: migration `00003` (mục 36), client TAXII (mục 37), RPC và tuyến liệt kê, khai, sửa, kéo thử, bật, tắt, mục "Nguồn IoC" của trang (mục 42, trừ chờ xác nhận và xoá), `cmd/edr-taxii-sim` cho lab. Vòng kéo, bản chép, giao sang Detection engine, hai cảnh báo, số đo, xác nhận và xoá thuộc các ticket sau. Khác bản trước hoặc chốt thêm: (1) `secret_key_version` là `text`, tên phiên bản của tệp khoá, không phải số. Sửa theo: mục 36. (2) Lúc lưu chỉ từ chối `ADDRESS_BLOCKED` khi mọi địa chỉ phân giải được đều bị chặn; phân giải hỏng hay quá 2 giây thì vẫn lưu, kéo thử sẽ báo. Sửa theo: mục 37.1. (3) Mật khẩu hay token tối đa 4.096 byte, token chỉ gồm ký tự ASCII in được, tên đăng nhập không chứa `:`, tên nguồn theo luật tên danh sách IoC. Sửa theo: mục 37.2. (4) Client có thêm hai trần: `next` dài quá 8 KiB là `TAXII_PAGINATION`; bộ dấu "đối tượng đã gặp" được xoá khi quá hai lần trần đối tượng. Sửa theo: mục 37.4. (5) Kéo thử đọc được trang đầu rồi hỏng ở trang sau thì vẫn tính là được, `partial = true`, mã lỗi vào kiểm toán; một tiến trình chạy tối đa 2 lượt kéo thử cùng lúc. Sửa theo: mục 39.7. (6) Bật nguồn đang bật hay tắt nguồn đang tắt không đổi gì và không ghi kiểm toán. Sửa theo: mục 38.1. (7) Thân REST của một nguồn phẳng, không lồng `settings`; tạo trả 201. Sửa theo: mục 41.3. (8) Thứ tự nâng cấp có thêm Identity & Access trước API Gateway, vì bảng tuyến của nó nhận sáu tuyến mới. Sửa theo: mục 44.2. Sửa theo cho phần đã có mã ở mục 46: mục 3, 9.1, 9.2, 44.1, 04.3 mục 9.11, [06.23 mục 7](23-danh-tinh-va-quan-tri.md), `.golangci.yml`, `scripts/proto-sync.sh`. Chưa sửa theo: hình container của 04.3 (mục 9.11, 11.7) và mục "Bản chép nguồn" của `GLOSSARY.md`, sửa cùng vòng kéo.

**Thay đổi 28/12/2026** Theo review độc lập ticket 21 (tự duyệt, 28/12/2026). (1) Server TAXII hay thiết bị đứng giữa làm mật khẩu, token rơi vào log của Integration Service được, bằng cách chép header `Authorization` vào một phản hồi hỏng (đã tái hiện bằng test). Lỗi của client giờ chỉ ghi kiểu lỗi, mỗi yêu cầu một kết nối. Sửa theo: mục 44.1. (2) Thêm trần 100.000 phần tử một trang. Sửa theo: mục 37.4. (3) Trường `secret` của `SaveIocSourceRequest` là `bytes` để hai bên xoá được khỏi bộ nhớ; hợp đồng này chưa phát hành. Sửa theo: mục 41.2. (4) Form sửa nguồn gặp `INTEGRATION_VERSION_CONFLICT` thì tải lại cấu hình, để mở lại form thấy bản mới.
**Thay đổi 28/12/2026** Theo ticket 22, kéo theo lịch và giao sang bộ phát hiện (tự duyệt, 28/12/2026). Đã có mã: bản chép (mục 36), vòng kéo, mốc, giao và giao lại (mục 38, 39.1–39.4), `mark_ioc_restored` trong `scripts/lab-restore.sh` (mục 44.3), số đo và cấu hình (mục 44), hai RPC của bộ phát hiện ([06.17 mục 20–22](17-ioc.md#20-dữ-liệu)). Chạy sớm vì ticket 22 cần mới đúng: (1) câu nhận việc ở mục 39.1 đã đòi kéo toàn bộ theo đêm (ticket 23). (2) Chốt chặn mất quá nửa và trần nằm trong lần giao (ticket 23, 25): Integration Service ghi `held_*`, số đo và log, nhưng trang chưa hiện, chưa có Áp bản kéo hay Bỏ, chưa có cảnh báo. (3) Thu hồi ở trang IoC ghi trí nhớ thu hồi của danh sách nguồn (một phần ticket 24). Khác bản trước hoặc chốt thêm: (4) lỗi kho trong lượt kéo mang mã `STORE_REJECTED` để được giãn như mọi lỗi. Sửa theo: mục 37.5. (5) Đối tượng lồng quá sâu đọc được `id` vẫn tính là đã thấy. Sửa theo: mục 37.4. Sửa theo cho phần đã có mã ở mục 46: mục 3, 9.1, 04.3 mục 7, 8, 9.11, 11.7, `GLOSSARY.md` ("Bản chép nguồn"); việc này giải quyết phần Chưa sửa theo của dòng ticket 21. Chưa sửa theo: [06.19](19-alert-management.md) (hai luật cảnh báo hệ thống, ticket 26).

**Thay đổi 29/12/2026** Theo review độc lập ticket 22 (tự duyệt, 29/12/2026); mỗi lỗi đã tái hiện bằng test. (1) Lưu cấu hình trong lúc một lượt đang chạy bị lượt đó ghi đè giờ hẹn, nên cấu hình vừa sửa có thể đợi cả chu kỳ. Sửa theo: mục 38.2. (2) Trần 100.000 giá trị áp ngay lúc đọc và trong bản chép, không chỉ ở lần giao. Sửa theo: mục 36, 37.4, 39.4. (3) Đổi URL thì lượt toàn bộ đầu tiên ghi đè bản chép cũ, cột `mirror_version` trong `00003` (chưa phát hành nên sửa tại chỗ). Sửa theo: mục 36, 39.4. (4) Giao lại hỏng vì lỗi tạm thời thì thử lại sau 5 phút, không đợi một ngày. (5) Việc ghi của vòng kéo lúc dừng nằm trong ngân sách dừng. Sửa theo: mục 39.4. (6) Bộ phát hiện ghi kiểm toán khi phần gỡ bắt đầu hay thôi bị giữ. Sửa theo: [06.17 mục 21.1](17-ioc.md#211-một-lần-giao). Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo ticket 23, kéo đêm và bản kéo chờ xác nhận (tự duyệt, 29/12/2026). Đã có mã: RPC `DecideIocPull` và tuyến `POST …/{id}/pull` (mục 39.5, 41), `held` ở `GET /integrations` và hai nút trên trang (mục 42), cảnh báo `integration.ioc_pull_held` (mục 40). Kéo đêm, chốt quá nửa và trần đã có từ ticket 22; phần "trang chưa hiện, chưa có Áp bản kéo hay Bỏ, chưa có cảnh báo" của dòng đó đã xong. Khác bản trước hoặc chốt thêm: (1) Bỏ chỉ đòi khớp `full_id`, không đòi khớp số sẽ mất; nguồn đang bị một lượt giữ thì Bỏ cũng trả `SOURCE_BUSY`. Sửa theo: mục 39.5. (2) `alerted_held` hạ ở mọi chỗ xoá `held_*`, kể cả câu `mark_ioc_restored`, để đợt chờ sau được báo lại. Sửa theo: mục 39.5, 44.3, 48, `scripts/lab-restore.sh`. (3) Xác nhận không phải một lượt kéo: mốc, giờ hẹn, tình trạng kéo và số bỏ giữ nguyên. Sửa theo: mục 39.5. (4) Khi `held_stale` đúng mà bản chép hiện có không còn gỡ gì, danh sách nhận bản đó và hết chờ, nhưng vẫn trả `PULL_CHANGED` và không ghi `ioc_source.pull_accept`. Sửa theo: mục 39.5. (5) Detection engine không trả lời lúc xác nhận thì trả `UNAVAILABLE` và kiểm toán thất bại `detection_unavailable`. Sửa theo: mục 43. Sửa theo cho phần đã có mã ở mục 46: [06.19 mục 3.2 và 6.1](19-alert-management.md), [06.23](23-danh-tinh-va-quan-tri.md) (bảng tuyến), 04.3 mục 9.11. Chưa sửa theo: luật `integration.ioc_source_failing` ở 06.19 (ticket 26). Việc mở 1 vẫn chưa chốt; mã làm đúng Q23.

**Thay đổi 29/12/2026** Theo review độc lập ticket 23 (tự duyệt, 29/12/2026). (1) Sau "Bỏ", đợt giữ mới trong cùng lần kéo toàn bộ không hiện cho tới lần kéo toàn bộ kế; `discarded_full_id` nay được xoá khi đợt giữ hết (đã tái hiện bằng test). Sửa theo: mục 39.5. (2) Lượt xác nhận chưa nằm trong ngân sách dừng. Sửa theo: mục 39.5. (3) Kiểm toán lời từ chối ghi `pull_id` và `would_remove`. Sửa theo: mục 39.5. (4) Áp bản kéo hỏi lại bằng hộp thoại, và câu trên trang ghi giờ bắt đầu chờ. Sửa theo: mục 42. (5) Ghi rõ người bấm đồng ý một số chứ không phải một tập, và hạ trần trong lúc chờ. Sửa theo: mục 39.5. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo ticket 25 của Phase 5 (tự duyệt, 29/12/2026). (1) Lần giao bị trần bộ nhớ, trần bản chép hay trần một lần giao cắt bớt thì header mang `truncated`, để Detection engine không coi phần bị cắt là nguồn đã gỡ ([06.17 mục 21.3](17-ioc.md#213-chốt-mất-quá-nửa-đ40)). Sửa theo: mục 37.4, 39.4. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Khi gộp ticket 25 (tự duyệt, 29/12/2026): trần giá trị của bản chép, thêm sau review ticket 22, cắt bản chép mà không bật `truncated`, nên nguồn chỉ thêm chỉ dấu vẫn bị giữ (test của ticket 25 tái hiện). Thêm cột `mirror_cut` trong `00003`, chưa phát hành nên sửa tại chỗ. Sửa theo: mục 36, 37.4, 39.4. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo review độc lập ticket 25 (tự duyệt, 29/12/2026): luật `truncated` của hai dòng trên để nguồn trên 100.000 giá trị gỡ hay thay IoC đang ở danh sách mà không bị giữ (đã tái hiện từ đầu tới cuối). Bỏ `truncated` và cột `mirror_cut`; thay bằng cột `listed_values`, giá trị danh sách đang giữ luôn được giao lại và không bị trần bản chép cắt. Sửa theo: mục 36, 37.4, 39.4; [06.17 mục 21.2, 21.3, 25.1, 29](17-ioc.md#213-chốt-mất-quá-nửa-đ40); 06.16 mục 10. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo lượt review độc lập thứ hai của ticket 25 (tự duyệt, 29/12/2026): dòng trên còn để lọt bốn đường. (1) Trần của lượt đọc gỡ IoC đang ở danh sách mà không bị giữ; nguồn phát lại giá trị bằng `id` mới cũng bị trần giá trị cắt. (2) Bản chép giữ mãi phiên bản cũ của đối tượng mà phiên bản mới nằm ngoài trần. (3) Lần giao bị giữ và lượt giao lại không ghi giá trị chúng thêm vào danh sách, trái với câu "danh sách còn nội dung cũ" của bản trước. (4) Hạn hết giữa thân phản hồi TAXII đôi khi bị báo `TAXII_NOT_SUPPORTED`; nay luôn là `TAXII_TIMEOUT`, không đổi bảng ở mục 37.4. Sửa theo: mục 37.4, 39.4. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Đo lại điều lượt review trên ghi nhận (tự duyệt, 29/12/2026): truy vấn bản chép chạy nhiều phút khi thống kê của PostgreSQL chưa biết nguồn vừa ghi, kể cả khi autovacuum bật. Sửa theo: mục 39.4. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo lượt review độc lập thứ ba của ticket 25 (tự duyệt, 29/12/2026): bản sửa của lượt hai còn năm đường làm danh sách sai mà không báo. (1) Lần giao bị giữ và lượt giao lại quên giá trị Detection engine còn giữ, vì `listed_values` bị lấy giao với nội dung vừa giao. (2) Phiên bản thu hồi nằm ngoài trần đọc thì phiên bản cũ bị ghim. (3) Trần đọc vẫn cắt giá trị được phát lại bằng `id` mới. (4) Mỗi giá trị chỉ một đối tượng giữ, nên thu hồi đối tượng đó ở lượt kéo giờ làm mất giá trị. (5) Gộp hai bản cùng `id` làm rơi giá trị. Sửa theo: mục 37.4, 39.4. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo ticket 26 của Phase 5: tắt, xoá, xoá lại và cảnh báo nguồn đang hỏng (tự duyệt, 29/12/2026). Tắt và bật đã có từ ticket 21, 22. Đã có mã: RPC `DeleteIocSource` và tuyến `DELETE …/{id}`, hai nhịp xoá lại (mục 39.6), nút Xoá và hộp hỏi lại (mục 42), cảnh báo `integration.ioc_source_failing` (mục 40); phần "xoá thuộc các ticket sau" và "chưa có cảnh báo" của các dòng trước đã xong. Khác bản trước hoặc chốt thêm: (1) Nhánh "danh sách không còn IoC" đòi đã giao được từ lần bật này (`last_ok_at` không cũ hơn `enabled_at`), để nguồn vừa bật lại không bị báo vì danh sách của đợt trước; lượt báo khoá `FOR SHARE` dòng cấu hình, nên nguồn đang được tắt hay xoá không bị báo. Sửa theo: mục 40. (2) `mark_ioc_restored` đặt `enabled_at` về lúc khôi phục và xoá `failing_since`, nếu không mọi nguồn đang bật bị báo hỏng ngay sau khôi phục. Sửa theo: mục 44.3, `scripts/lab-restore.sh`, chú thích cột trong `00003`. (3) Lượt xoá lại không mang `actor` như 06.17 đã ghi, nhưng Detection engine từ chối lời gọi đó; nay nó nhận và kiểm toán là `system`. Sửa theo: mục 39.6, `detection_engine.proto`. (4) Lúc khởi động và mỗi ngày, gỡ lại chạy trước giao lại, còn việc chưa xong thì làm lại sau 5 phút. Sửa theo: mục 39.6. (5) Kiểm toán `ioc_source.delete` ghi thêm số IoC trong danh sách lúc xoá. Sửa theo: mục 42. Sửa theo cho phần đã có mã ở mục 46: [06.19 mục 3.2 và 6.1](19-alert-management.md), [06.23](23-danh-tinh-va-quan-tri.md) (bảng tuyến), 04.3 mục 9.11; giải quyết phần Chưa sửa theo của dòng ticket 23. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo review độc lập ticket 26 (tự duyệt, 29/12/2026): (1) Vòng xoá lại chừa nguồn xoá chưa quá 15 giây, và `deleted_at` lấy giờ ghi dòng. (2) Thêm số đo `edr_ioc_source_pending_removals`. Sửa theo: mục 36, 39.6, 44.1. Chưa sửa theo: không có.

Số Q trong tài liệu này là của Phase 5. Email (Đợt 2, mục 19–32) và nguồn IoC (Đợt 3, mục 33–48) nằm ở cuối tài liệu này; mục 4 (kết nối ra ngoài) dùng chung cho cả ba đợt.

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
| `internal/integrationservice/email` | Phiên SMTP (TLS, `AUTH`, mã lỗi) và dựng thư (mục 21, 23). Máy chủ thư giả cho test ở `email/smtptest` |
| `internal/platform/secretbox` | Mã hoá bằng tệp khoá, chuyển ra từ `internal/agentmanagement` (mục 4.4) |
| `internal/integrationservice/taxii`, `internal/iocread` | Client TAXII 2.1 và bộ đọc đối tượng STIX của nguồn IoC (mục 35, 37) |
| `cmd/edr-taxii-sim`, `internal/taxiisim` | Server TAXII giả lập của lab, không phải thành phần của EDR (mục 44.1) |
| `internal/contract/alertcontract` | Thêm hàm dựng CEF (mục 7), chuyển ra từ `internal/alertmanagement`. Giải điểm (a) của spec: cả hai container được import `internal/contract` |
| `internal/contract/integrationservicecontract` | Đường dẫn REST, tên quyền, reason lỗi |

Trong tiến trình, gRPC, luồng gửi chính, luồng gửi lại, vòng theo dõi và vòng gửi outbox chạy ở goroutine riêng. Luồng gửi bị SIEM chặn thì gRPC vẫn trả lời; Đợt 2 và 3 thêm goroutine của mình, không đi qua luồng gửi SIEM.

Chỉ API Gateway gọi được gRPC của service. Đợt 1 service không gọi service nội bộ nào. Từ Đợt 3 nó gọi Detection engine để giao danh sách IoC của nguồn (mục 39.4), bằng cặp chứng chỉ client riêng (mục 44).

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

Tệp mới `proto/edr/internal/integrationservice/v1/integration_service.proto`, do LLD này giữ (`scripts/proto-sync.sh` thêm một cặp). RPC của nguồn IoC nằm ở tệp riêng `ioc_source.proto` (mục 41.2). Lỗi kèm `ErrorInfo` domain `integration-service.edr`; lỗi trường kèm `google.rpc.BadRequest`.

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
  SiemStatus siem = 1; // Tình trạng kết nối SIEM.
  SmtpStatus smtp = 2; // Tình trạng máy chủ email.
  repeated IocSourceStatus ioc_sources = 3; // Mọi nguồn IoC, theo tên; không có URL hay tài khoản.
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

// Tình trạng gửi email mà mọi vai trò thấy; không có địa chỉ hay cấu hình. state lấy theo thứ tự: chưa khai là
// NOT_CONFIGURED, công tắc tắt là DISABLED, không mở được mật khẩu là SECRET_REQUIRED, có failing_since là
// RECONNECTING, còn lại CONNECTED.
message SmtpStatus {
  ConnectionState state = 1; // Như trên.
  optional google.protobuf.Timestamp last_success_at = 2; // smtp_status.last_success_at.
  string last_error_code = 3; // Mã ở mục 21.2.
  optional google.protobuf.Timestamp last_error_at = 4; // Giờ của mã trên.
  optional google.protobuf.Timestamp failing_since = 5; // smtp_status.failing_since; vắng khi đang khoẻ.
  uint64 waiting_emails = 6; // Số thư đang chờ: số cặp còn mục pending.
  optional google.protobuf.Timestamp oldest_waiting_at = 7; // Mục pending cũ nhất.
  uint64 failed_24h = 8; // Thư "không gửi được" trong 24 giờ.
  bool stale = 9; // smtp_status.updated_at cũ quá 1 phút: số trên đã cũ. Chưa khai thì luôn false.
  optional google.protobuf.Timestamp updated_at = 10; // smtp_status.updated_at: giờ của các số trên; vắng khi chưa khai.
}

// Trạng thái của một nguồn (mục 38.1).
enum IocSourceState {
  IOC_SOURCE_STATE_UNSPECIFIED = 0; // Không có trong phản hồi.
  IOC_SOURCE_STATE_DECLARED = 1; // Vừa khai, chưa kéo thử.
  IOC_SOURCE_STATE_TESTED = 2; // Đã kéo thử, chưa bật lần nào.
  IOC_SOURCE_STATE_ENABLED = 3; // Đang bật.
  IOC_SOURCE_STATE_DISABLED = 4; // Đang tắt; IoC đã có còn hiệu lực tới hạn.
}

message IocSourceStatus {
  string source_id = 1; // Để mở cấu hình và nối với danh sách ở trang IoC.
  string name = 2;
  IocSourceState state = 3;
  optional google.protobuf.Timestamp last_ok_at = 4; // Lần gần nhất bộ phát hiện đã nhận; vắng khi chưa lần nào.
  optional google.protobuf.Timestamp last_attempt_at = 5;
  string last_error_code = 6; // Mã ở mục 37.5; rỗng khi lượt gần nhất ổn.
  optional google.protobuf.Timestamp last_error_at = 7;
  optional google.protobuf.Timestamp failing_since = 8; // Vắng khi đang khoẻ.
  uint32 indicators = 9; // Số chỉ dấu nguồn đang có.
  uint32 accepted = 10; // Số giá trị chưa hết hạn đã nhận.
  uint32 in_list = 11; // Số đang nằm trong danh sách.
  uint32 dropped = 12; // Bị bỏ vì trần.
  repeated IocSkipped skipped = 13; // Số bỏ qua theo lý do (06.17 mục 18.2).
  optional IocHeldPull held = 14; // Vắng khi không có bản chờ.
}

// Số bỏ qua của một lý do.
message IocSkipped {
  string code = 1; // Mã lý do ở 06.17 mục 18.2, hoặc EXPIRED.
  uint32 count = 2; // Số chỉ dấu hay giá trị bị bỏ.
}

// Bản kéo đang chờ xác nhận (mục 39.5).
message IocHeldPull {
  string pull_id = 1; // Gửi lại khi xác nhận hay bỏ.
  uint32 current = 2; // Số đang được đối chiếu lúc bị giữ.
  uint32 would_remove = 3; // Số sẽ mất nếu xác nhận.
  google.protobuf.Timestamp since = 4; // Lúc bắt đầu chờ.
}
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

`GET /api/v1/integrations` trả `{siem, smtp, ioc_sources}`; các tuyến của nguồn IoC ở mục 41.3.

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

Mục 19–32 là phía gửi của phần email, Đợt 2 của Phase 5 ([ticket 11](../../.scratch/phase-5-siem-email-tip/issues/11-lld-email.md)). Quy tắc và việc quyết định cảnh báo nào cần email ở [06.19 mục 16–29](19-alert-management.md#16-email-mục-tiêu-và-ranh-giới), kèm [ví dụ xuyên suốt](19-alert-management.md#17-email-ví-dụ-xuyên-suốt) dùng chung. **Đã duyệt (tự duyệt, 28/12/2026).** Phần này không đổi mục 1–18.

Integration Service giữ cấu hình máy chủ email (SMTP), hàng chờ, việc gửi và lịch sử gửi. Nó không xét quy tắc và không đọc database của Alert Management.

Cả phần gửi đứng trên một ý: **hàng chờ lưu việc còn nợ, không lưu thư.** Mỗi cảnh báo nợ mỗi người nhận một mục. Tới hạn, mọi mục đến hạn của một cặp (quy tắc, người nhận) được dựng thành đúng một thư cho đúng người đó. Máy chủ email hỏng thì mục dồn lại, và lượt gửi được kế tiếp mang hết. Cách gom này giống `group_by` của Prometheus Alertmanager: nhóm là đơn vị gửi và thử lại, cảnh báo là đơn vị trạng thái.

**Phần dễ sai nhất** là gửi bằng một giao thức mà câu "đã nhận" có thể mất trên đường về (mục 22.3), và không để một cảnh báo nằm mãi trong hàng chờ mà không ai biết (mục 24).

Ngoài phạm vi: đọc thư trả lại (bounce), ký DKIM, đính kèm, thư HTML, OAuth2 (Q37).

### 19.1 Đã chốt

| Q (Phase 5) | Điều đã chốt | Ở đâu |
| --- | --- | --- |
| Q7 | Nghiêm trọng gửi ngay. Mức khác gom 5 phút (chỉnh 1–5) thành một email cho mỗi quy tắc. Quá 10 email gửi ngay trong 10 phút thì phần sau cũng gom | 22.2 |
| Q9 | Thư ghi tên luật, mức độ, Máy, nhóm, số lần, giờ và liên kết Console dựng từ `EDR_API_GATEWAY_ORIGIN`. Không ghi IP, tài khoản, đường dẫn, mã băm | 23 |
| Q19 | Cảnh báo hệ thống mức Trung bình khi SMTP hỏng quá 15 phút | 24 |
| Q21 | Máy chủ email hỏng thì thử lại 24 giờ, khi thông thì gộp phần chờ thành một email cho mỗi quy tắc; quá 24 giờ ghi "không gửi được"; lịch sử giữ 30 ngày | 22.2, 22.5 |
| Q28, Q29 | TLS bắt buộc; chặn loopback, link-local và mạng EDR | 21.1 |
| Q36 | Cảnh báo đã đóng trước lúc gửi thì bỏ khỏi email gom; email rỗng không gửi | 22.2 |
| Q37, Q39 | Tên và mật khẩu, hoặc không đăng nhập. Bí mật mã hoá bằng tệp khoá | 21.3 |
| Q40 | Lab: cảnh báo Nghiêm trọng tới máy chủ thư giả p95 ≤ 60 giây; giết Alert Management và Integration Service lúc đang gửi không mất thư, chỉ trùng khi dừng giữa lúc máy chủ nhận và lúc ghi "đã gửi" | 29 |

### 19.2 Điểm duyệt của phần gửi

Người viết chốt mọi điểm khi tự duyệt (28/12/2026). Đ13–Đ19, Đ32 và Đ33 ở [06.19 mục 16.2](19-alert-management.md#162-điểm-duyệt-của-phần-quy-tắc).

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ20 | **Đã chốt (tự duyệt, 28/12/2026).** TLS ngay (cổng 465) hoặc STARTTLS **bắt buộc** (587, 25). Máy chủ không nhận STARTTLS thì lỗi, không bao giờ gửi rõ. Không dùng chứng chỉ phía EDR cho SMTP | Kẻ đứng giữa gỡ STARTTLS là đọc được mật khẩu và nội dung cảnh báo |
| Đ21 | **Đã chốt (tự duyệt, 28/12/2026).** SMTP có công tắc Bật như SIEM. Chưa khai hay đang tắt thì mục **xếp hàng chờ**, quá 24 giờ ghi "không gửi được", và chờ quá 15 phút thì có cảnh báo hệ thống | Bỏ ngay lúc chưa bật thì quy tắc đặt trước khi khai máy chủ mất cảnh báo trong im lặng |
| Đ22 | **Đã chốt (tự duyệt, 28/12/2026).** Trần Q7 đếm **thư gửi ngay cho mỗi (quy tắc, người nhận)**: trong 10 phút, nhiều nhất 10 thư đi trước cửa sổ gom vì có cảnh báo Nghiêm trọng, ghi ở `email_pair.immediate_at`. Hết trần thì cảnh báo Nghiêm trọng chờ cửa sổ như mức khác. Các cảnh báo đang cùng chờ đi chung một thư và chỉ tốn một lượt; lượt đầu hỏng vẫn tốn một lượt | Đếm cảnh báo được hẹn gửi ngay thì 10 cảnh báo tới cùng lúc đi chung một thư mà tốn cả trần, cảnh báo Nghiêm trọng kế đó phải chờ. Đếm chung cả hệ thống thì một quy tắc ồn đẩy cảnh báo của đội khác vào thư gom. Cái giá: R quy tắc cùng khớp thì một người tối đa 10 × R thư gửi ngay trong 10 phút |
| Đ23 | **Đã chốt (tự duyệt, 28/12/2026):** cảnh báo Nghiêm trọng đi ngay khi cặp còn dưới trần Đ22; còn lại gom theo cửa sổ 5 phút (chỉnh 1–5), tính từ lúc Integration Service lưu mục đầu tiên của cặp khi chưa có cửa sổ mở. Cũng chốt: một thư liệt kê tối đa 100 cảnh báo, phần còn lại đếm theo mức | Tính từ lúc khớp thì hàng chờ bên Alert Management làm cửa sổ hết hạn ngay khi tới. Không trần liệt kê thì một đợt 10.000 cảnh báo thành thư vài MB, máy chủ thư từ chối và mất cả |
| Đ24 | **Đã chốt (tự duyệt, 28/12/2026).** Một mục chờ cho mỗi (quy tắc, cảnh báo, người nhận). Thư dựng ngay lúc gửi, một người nhận một thư. Cặp đã hỏng một lượt thì lượt kế mang **mọi** mục đang chờ của nó, thử giãn 10 tới 60 giây. `Message-ID` theo người nhận và tập mục | Tạo thư trước khi gửi thì mỗi lượt hỏng phải gộp, tách và chia lại người nhận, mỗi bước là một chỗ mất hay lặp cảnh báo. Gửi một thư cho nhiều người thì một người lỗi kéo cả nhóm |
| Đ25 | **Đã chốt (tự duyệt, 28/12/2026).** Người nhận theo danh sách **hiện tại** của quy tắc: người bị gỡ thì mục đang chờ của họ đóng với lý do, còn trong lịch sử; người mới thêm nhận phần đang chờ của quy tắc. Sửa, tắt hay xoá quy tắc không huỷ mục đã xếp; muốn chặn một địa chỉ thì gỡ nó | Chốt người nhận lúc khớp thì gỡ một địa chỉ sai không chặn được thư đang chờ |
| Đ26 | **Đã chốt (tự duyệt, 28/12/2026).** "Không gửi được" nghĩa là 15 phút không thư nào tới được ai, kể cả khi máy chủ từ chối mọi người nhận; thêm một lượt thăm dò 5 phút một lần. Tên cảnh báo "Không gửi được email" (rộng hơn câu chữ Q19) | Chỉ xét lỗi nối thì sai địa chỉ hay cấm chuyển tiếp làm mất thư mà không ai biết |
| Đ27 | **Đã chốt (tự duyệt, 28/12/2026):** lịch sử dựng từ các mục: một dòng là một thư (các mục được cùng một lượt đóng), mục đang chờ hiện theo (quy tắc, người nhận). Cũng chốt: ngoài năm kết quả của ticket 17 có thêm "bỏ vì cảnh báo đã đóng" và "đã gỡ người nhận"; mục chờ quá 24 giờ (Q21) ghi **"không gửi được"**, lý do `EXPIRED`, còn "bỏ vì quá cũ" chỉ cho bản tin đã quá 24 giờ lúc tới (Q35) | Cảnh báo bị lọc theo Q36 biến khỏi lịch sử, không trả lời được "vì sao tôi không nhận thư". Ghi mục hết hạn là "quá cũ" thì một lần máy chủ thư hỏng trông như dữ liệu cũ |
| Đ28 | **Đã chốt (tự duyệt, 28/12/2026).** Khôi phục PostgreSQL của Integration Service: mục chờ trong bản sao lưu được đánh dấu "có thể trùng" rồi gửi; đối soát giao lại phần mất (mục 22.6) | Không đánh dấu thì thư trùng mà lịch sử nói "đã gửi"; bỏ hết mục chờ thì mất cảnh báo |
| Đ29 | **Đã chốt (tự duyệt, 28/12/2026).** Giờ trong thư theo `EDR_INTEGRATION_SERVICE_TIMEZONE`, mặc định `Asia/Ho_Chi_Minh` | Ghi UTC thì người trực đọc lệch 7 giờ |
| Đ30 | **Đã chốt (tự duyệt, 28/12/2026).** Cấu hình SMTP, quy tắc email và lịch sử gửi chỉ cho Administrator **có phạm vi toàn bộ nhóm**, như `groups.write` và `policies.write` ([9.3 Đ13](09-03-gui-xuong-agent.md), người dùng đã chốt) | Administrator bị giới hạn nhóm tự gửi được cảnh báo của nhóm khác tới hộp thư của mình |
| Đ31 | **Đã chốt (tự duyệt, 28/12/2026).** Mọi lỗi ở đường (nối, TLS, chào, đăng nhập, `MAIL FROM`) và lỗi mã `5.7.x` (cấm chuyển tiếp, chính sách), ở `RCPT` hay sau dấu chấm, là **tạm thời**, thử lại tới 24 giờ | Cấu hình sai phía máy chủ thư biến mọi cảnh báo thành "không gửi được" vĩnh viễn trong vài phút, sửa xong không còn gì để gửi |
| Đ34 | **Đã chốt (tự duyệt, 28/12/2026):** số lượt "không rõ máy chủ đã nhận chưa" đếm trên từng mục; đủ 3 lượt thì đóng mục đó `DELIVERY_UNKNOWN`, không gửi lượt thứ tư. Giữ như trước: sau dấu chấm kết thúc chờ trả lời **10 phút** ([RFC 5321 mục 4.5.3.2.6](https://www.rfc-editor.org/rfc/rfc5321#section-4.5.3.2.6)) | Hạn 2 phút với máy chủ luôn trả lời chậm thì mỗi phút một bản, gần 480 bản trong 24 giờ |
| Đ35 | (số bỏ trống) | |
| Đ36 | **Đã chốt (tự duyệt, 28/12/2026).** Lỗi kho tạm khi ghi kết quả: worker giữ kết quả và ghi lại, nhiều nhất 15 lần. Lỗi kho vĩnh viễn gắn với một cặp: cặp đó nghỉ 5 phút với mã `STORE_REJECTED`, cặp khác đi tiếp. Lượt chưa rõ được đếm **trước** dấu chấm, nên dù không ghi được kết quả thì một mục cũng không đi quá 3 lần | Bỏ kết quả rồi gửi lại thì một lần kho chớp sinh bản trùng. Đếm sau khi mất trả lời thì kho từ chối ghi là thư được gửi lại không giới hạn |
| Đ37 | **Đã chốt (tự duyệt, 28/12/2026).** Thư liệt kê mọi Máy và nhóm của cảnh báo, kể cả Máy ngoài nhóm của quy tắc, dù Console ẩn chúng với tài khoản bị giới hạn nhóm. Người nhận chỉ do Administrator có phạm vi toàn bộ nhóm đặt (Đ30) | Lọc theo nhóm của quy tắc thì người trực không biết sự cố đã lan sang đâu, và hai quy tắc của cùng cảnh báo ghi hai con số Máy khác nhau |

## 20. Email: dữ liệu

Migration `internal/integrationservice/migrations/00002_email.sql`, chỉ thêm bảng. Mọi mốc giờ dùng để xét hạn do code truyền vào từ đồng hồ tiêm (`CODING_STANDARDS.md`, "Đồng hồ tiêm vào").

Ba khái niệm mà cả mục 22 dựa vào:

- **Mục** (`email_item`): một cảnh báo còn nợ một người nhận theo một quy tắc, hay một thư báo "nhóm không còn" nợ một người nhận. Nó đang `pending`, rồi kết thúc đúng một lần và nằm lại làm lịch sử.
- **Cặp** (`email_pair`): quy tắc và người nhận, cờ `notice` tách thư báo khỏi thư cảnh báo. Nó giữ trạng thái thử lại và lượt đang gửi.
- **Thư**: không có bảng. Một thư là tập mục mà một lượt gửi mang đi.

Một cặp quy tắc và cảnh báo **đã có email** (`holds`, Q6) khi có mục đang chờ, đã gửi, có thể đã tới, hay bị từ chối hẳn. Mục đã bỏ mà chắc chắn chưa tới ai thì không chặn (Đ33).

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
  enabled boolean NOT NULL DEFAULT false, -- false: mục xếp hàng chờ (Đ21).
  updated_at timestamptz NOT NULL, -- Lần lưu gần nhất.
  updated_by uuid NOT NULL, -- Người lưu.
  CHECK ((username IS NULL) = (password_sealed IS NULL)), -- Tên và mật khẩu đi cặp.
  CHECK ((password_sealed IS NULL) = (key_version IS NULL)) -- Có bản mã thì phải biết khoá nào mở nó.
);

-- Tình trạng gửi, đúng một dòng. Worker, vòng theo dõi và API ghi.
CREATE TABLE smtp_status (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1), -- Một dòng.
  last_success_at timestamptz, -- Lần gần nhất máy chủ nhận một thư.
  last_probe_at timestamptz, -- Lần thăm dò gần nhất; NULL: thăm dò ngay.
  link_failing_since timestamptz, -- Không nối hay đăng nhập được từ lúc nào; NULL: đường đang thông.
  delivery_failing_since timestamptz, -- Lần hỏng đầu tiên kể từ lần gửi được gần nhất.
  failing_since timestamptz, -- Vòng theo dõi tính (mục 24): "gửi đang hỏng" từ lúc nào; NULL: đang khoẻ.
  healthy_since timestamptz, -- Khoẻ liên tục từ lúc nào.
  last_error_code text NOT NULL DEFAULT '', -- Mã ở mục 21.2; không bao giờ là câu của máy chủ.
  last_error_at timestamptz, -- Giờ của mã trên.
  alerted boolean NOT NULL DEFAULT false, -- true: đã xếp cảnh báo hệ thống cho đợt hỏng này.
  updated_at timestamptz NOT NULL DEFAULT clock_timestamp() -- Nhịp của vòng theo dõi; cũ quá 1 phút là "không rõ".
);
INSERT INTO smtp_status (id) VALUES (1);

-- Phần của quy tắc mà việc gửi cần. Mỗi lần giao của Alert Management ghi đè theo ảnh mới nhất (Đ32).
CREATE TABLE email_rule (
  rule_id uuid PRIMARY KEY, -- ID quy tắc; dòng không bao giờ xoá.
  name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100), -- Tên để ghi trong thư.
  recipients text[] NOT NULL CHECK (cardinality(recipients) BETWEEN 1 AND 20), -- Người nhận hiện tại (Đ25).
  digest_minutes smallint NOT NULL CHECK (digest_minutes BETWEEN 1 AND 5), -- Độ dài cửa sổ gom.
  group_id uuid -- Nhóm của quy tắc ở ảnh mới nhất; NULL: "Mọi nhóm". Để người mới thêm không nhận mục của nhóm cũ.
);

-- Trạng thái gửi của một cặp. Dòng không bao giờ xoá; nhiều nhất số quy tắc × số địa chỉ từng dùng × 2.
CREATE TABLE email_pair (
  rule_id uuid NOT NULL REFERENCES email_rule, -- Quy tắc.
  address text NOT NULL CHECK (char_length(address) BETWEEN 3 AND 254 AND address = lower(address)), -- Người nhận, chữ thường.
  notice boolean NOT NULL, -- true: thư báo nhóm không còn; false: thư cảnh báo. Hai loại không bao giờ chung thư.
  attempts integer NOT NULL DEFAULT 0, -- Số lượt hỏng liền nhau; khác 0 thì lượt kế mang mọi mục đang chờ.
  next_try_at timestamptz, -- Sớm nhất được thử lại; NULL: không phải chờ.
  send_id uuid, -- Lượt đang gửi; cũng là thẻ rào khi ghi kết quả. NULL: cặp đang rảnh.
  claimed bigint[], -- ID các mục nằm trong thư của lượt đang gửi.
  committed boolean NOT NULL DEFAULT false, -- true: có thể đã ghi dấu chấm kết thúc.
  started_at timestamptz, -- Lúc giành lượt; phát hiện lượt kẹt.
  error_code text NOT NULL DEFAULT '', -- Lỗi của lượt gần nhất.
  store_broken_since timestamptz, -- Kho từ chối vĩnh viễn việc ghi cặp này từ lúc nào (Đ36).
  immediate_at timestamptz[] NOT NULL DEFAULT '{}', -- Giờ các thư đi trước cửa sổ gom trong 10 phút qua (trần Q7, Đ22).
  PRIMARY KEY (rule_id, address, notice),
  CHECK ((send_id IS NULL) = (claimed IS NULL)), -- Ba cột của lượt đang gửi đi cùng nhau.
  CHECK ((send_id IS NULL) = (started_at IS NULL)),
  CHECK (send_id IS NOT NULL OR NOT committed)
);

-- Một mục chờ, và sau khi đóng là lịch sử gửi.
CREATE TABLE email_item (
  item_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, -- Khoá riêng: một cặp có thể có thêm mục đã bỏ.
  rule_id uuid NOT NULL REFERENCES email_rule, -- Quy tắc.
  rule_name text NOT NULL, -- Tên lúc tạo; đổi tên hay xoá quy tắc không đổi lịch sử.
  rule_group_id uuid, -- Nhóm của quy tắc lúc tạo mục; NULL: "Mọi nhóm". Quy tắc đổi nhóm thì quyết người mới có được chép.
  subject_id bytea NOT NULL CHECK (octet_length(subject_id) IN (16, 32)), -- alert_id (32 byte) hay notice_id (16 byte).
  address text NOT NULL CHECK (char_length(address) BETWEEN 3 AND 254 AND address = lower(address)), -- Người nhận.
  notice_group text, -- Tên nhóm không còn; khác NULL thì mục là thư báo.
  severity_id smallint NOT NULL DEFAULT 0 CHECK (severity_id = 0 OR severity_id BETWEEN 2 AND 5), -- 0: thư báo.
  detection_name text NOT NULL DEFAULT '' CHECK (char_length(detection_name) <= 200), -- Tên luật.
  machine_count integer NOT NULL DEFAULT 0 CHECK (machine_count >= 0), -- Tổng số Máy lúc khớp.
  hostnames text[] NOT NULL DEFAULT '{}' CHECK (cardinality(hostnames) <= 10), -- Tên tối đa 10 Máy.
  group_names text[] NOT NULL DEFAULT '{}' CHECK (cardinality(group_names) <= 10), -- Tên nhóm của các Máy đó.
  event_count bigint NOT NULL DEFAULT 0, -- "Số lần" lúc khớp.
  first_seen_at timestamptz, -- Giờ phát sinh đầu; NULL ở thư báo.
  last_seen_at timestamptz, -- Giờ phát sinh cuối; NULL ở thư báo.
  matched_at timestamptz, -- Lúc khớp, đồng hồ Alert Management; để hiển thị và sinh Message-ID.
  topic_at timestamptz, -- Giờ broker nhận bản tin, để đo độ trễ; NULL khi không qua topic.
  closed boolean NOT NULL DEFAULT false, -- Cảnh báo đang đóng (Q36).
  immediate boolean NOT NULL DEFAULT false, -- true: cảnh báo Nghiêm trọng, được đi trước hạn khi cặp còn dưới trần (Đ22).
  state text NOT NULL -- Mục 22.7.
    CHECK (state IN ('pending', 'sent', 'failed', 'too_old', 'closed', 'removed')),
  created_at timestamptz NOT NULL, -- Lúc Integration Service lưu mục.
  due_at timestamptz NOT NULL, -- Đến hạn gửi: ngay, hay cuối cửa sổ gom.
  expires_at timestamptz NOT NULL, -- Đồng hồ Integration Service: lúc nhận cộng 24 giờ trừ tuổi Alert Management gửi kèm.
  possibly_duplicate boolean NOT NULL DEFAULT false, -- true: mục được giao lại sau đối soát hay khôi phục.
  unknown_count smallint NOT NULL DEFAULT 0 CHECK (unknown_count >= 0), -- Số lượt đã tới dấu chấm mà chưa có trả lời rõ (Đ34).
  send_id uuid, -- Lượt (hay đợt bỏ) đã đóng mục; NULL khi còn chờ.
  error_code text NOT NULL DEFAULT '', -- Lý do không gửi.
  smtp_code integer, -- Mã ba chữ số của máy chủ khi có.
  finished_at timestamptz, -- Lúc đóng; hạn lưu 30 ngày tính từ đây.
  holds boolean NOT NULL GENERATED ALWAYS AS ( -- true: cặp quy tắc và cảnh báo này đã có email (Q6).
    state IN ('pending', 'sent') OR unknown_count > 0 OR error_code IN ('RECIPIENT_REJECTED', 'MESSAGE_REJECTED')
  ) STORED,
  CHECK ((state = 'pending') = (finished_at IS NULL)),
  CHECK ((state = 'pending') = (send_id IS NULL)),
  CHECK ((notice_group IS NULL) = (severity_id > 0))
);
CREATE UNIQUE INDEX email_item_holds ON email_item (rule_id, subject_id, address) WHERE holds; -- Chốt cuối của Q6.
CREATE INDEX email_item_subject ON email_item (rule_id, subject_id); -- Giao lại, cập nhật, đối soát.
CREATE INDEX email_item_pending ON email_item (rule_id, address) WHERE state = 'pending'; -- Việc còn nợ của một cặp.
CREATE INDEX email_item_history ON email_item (finished_at, send_id, rule_id, address) WHERE state <> 'pending'; -- Lịch sử, dọn.
CREATE INDEX email_item_address ON email_item (address, finished_at) WHERE state <> 'pending'; -- Tìm theo người nhận.

GRANT SELECT, INSERT, UPDATE ON smtp_config, email_rule, email_pair TO integration_service_runtime; -- Không xoá.
GRANT SELECT, UPDATE ON smtp_status TO integration_service_runtime; -- Dòng đã có từ migration.
GRANT SELECT, INSERT, UPDATE, DELETE ON email_item TO integration_service_runtime; -- Dọn lịch sử cần xoá.
```

`Down` xoá năm bảng theo thứ tự ngược. `alert_outbox` của `00001` nhận thêm `connection = 'smtp'`, không đổi lược đồ.

## 21. Email: kết nối tới máy chủ

### 21.1 TLS và đăng nhập

Đi qua `outbound.Dialer` như SIEM, nên địa chỉ bị chặn của mục 4.2 và `TCP_USER_TIMEOUT` áp nguyên. `Dialer` cần hai thay đổi:

- **Không đọc thử sau bắt tay.** Máy chủ SMTP chào trước; bước đọc thử của mục 4.1 sẽ nuốt mất lời chào. Với SMTP, lỗi bắt tay muộn tự lộ ở lần đọc đầu.
- **Nối TCP rõ** (`DialPlain`) cho STARTTLS, cùng kiểm địa chỉ.

Dùng `net/smtp` của thư viện chuẩn:

1. Chế độ `implicit`: bắt tay TLS rồi mới đọc lời chào. Chế độ `starttls`: đọc lời chào, `EHLO`, đòi phần mở rộng `STARTTLS` (không có thì `STARTTLS_UNAVAILABLE`), rồi `StartTLS`. Byte máy chủ gửi thêm trước bắt tay bị bỏ cùng bộ đệm cũ, nên không chèn được lệnh vào phiên đã mã hoá.
2. Cấu hình TLS như mục 4.1: từ TLS 1.2, `ServerName` là `host`, CA đã khai hoặc CA hệ thống, không có tuỳ chọn bỏ kiểm.
3. `EHLO` dùng tên máy của `EDR_API_GATEWAY_ORIGIN`.
4. Có `username` thì chỉ đăng nhập **sau** TLS, bằng `PLAIN`, không có thì `LOGIN`; máy chủ không nêu cơ chế nào trong hai thì `AUTH_UNSUPPORTED`, không gửi tiếp mà không đăng nhập. Lệnh `AUTH` tự viết qua `c.Text` từ `[]byte` rồi `clear` (`CODING_STANDARDS.md`, "Bí mật trong bộ nhớ"). Không dùng `smtp.PlainAuth` (đòi `string`) hay `smtp.Client.Auth` (ghép mật khẩu đã mã base64 vào một `string` không xoá được). Bản sao còn trong bộ đệm của `bufio` và TLS thì chấp nhận.

Nối có hạn 10 giây; từ lúc nối tới lúc ghi xong dấu chấm kết thúc có hạn 2 phút đặt trên kết nối. Sau dấu chấm, hạn đặt lại **10 phút** chờ trả lời (Đ34): RFC 5321 mục 4.5.3.2.6 nêu mức đó vì hết giờ sớm ở bước này thường sinh nhiều bản. Huỷ ngữ cảnh thì đóng kết nối. Một phiên dài nhất khoảng 12 phút.

Thư thử (mục 26) là ngoại lệ vì có người đang chờ và API Gateway chỉ chờ 45 giây: cả phiên 25 giây, chờ trả lời sau dấu chấm 8 giây.

### 21.2 Mã lỗi

Không lưu, không hiện câu trả lời của máy chủ thư: nó thường chứa địa chỉ và IP. Lưu mã cố định và mã SMTP ba chữ số.

| Bước | Trả lời | Mã | Xử lý |
| --- | --- | --- | --- |
| Nối, TLS | lỗi | các mã của mục 4.3, thêm `STARTTLS_UNAVAILABLE` | Tạm thời, lỗi đường |
| Lời chào, `EHLO` | khác 2xx | `SMTP_GREETING_FAILED` | Tạm thời, lỗi đường |
| Đăng nhập | không có cơ chế; bị từ chối | `AUTH_UNSUPPORTED`; `AUTH_FAILED` | Tạm thời, lỗi đường |
| `MAIL FROM` | khác 2xx | `SENDER_REJECTED` | Tạm thời, lỗi đường (Đ31) |
| `RCPT TO` | 4xx, hoặc 552 | `SMTP_TEMPORARY` | Tạm thời |
| `RCPT TO` | 5xx kèm `5.7.x` | `RELAY_DENIED` | Tạm thời (Đ31) |
| `RCPT TO` | 5xx khác | `RECIPIENT_REJECTED` | Vĩnh viễn |
| Lệnh `DATA`, trước nội dung | khác 354 | `SMTP_TEMPORARY` | Tạm thời; chưa có nội dung nào đi |
| Sau dấu chấm | 4xx | `SMTP_TEMPORARY` | Tạm thời; máy chủ chưa nhận |
| Sau dấu chấm | 5xx kèm `5.7.x` | `RELAY_DENIED` | Tạm thời (Đ31) |
| Sau dấu chấm | 5xx khác | `MESSAGE_REJECTED` | Vĩnh viễn |
| Trước dấu chấm | đứt hay quá hạn giữa phiên | `CONNECTION_LOST` | Tạm thời, lỗi đường |
| Sau dấu chấm | đứt, quá hạn, hay trả lời không đọc được | `CONNECTION_LOST` | **Không rõ** đã tới chưa (Đ34) |

Mã ngoài phiên: `EXPIRED` (chờ quá 24 giờ), `DELIVERY_UNKNOWN` (ba lượt không rõ), `ALERT_CLOSED`, `RECIPIENT_REMOVED`, `STORE_REJECTED` (chỉ ở cặp, Đ36), `NOT_CONFIGURED`, `DISABLED`, `SECRET_UNREADABLE`.

"Lỗi đường" đặt `link_failing_since`; các lỗi còn lại chứng tỏ đường đang thông.

### 21.3 Bí mật

Mật khẩu SMTP mã hoá như khoá phía EDR của mục 4.4, AAD `edr:integration:smtp:password:<host>:<port>:<sha256 CA>:<username>`. Đổi host, cổng, CA hay tên đăng nhập thì phải nhập lại mật khẩu (`SECRET_REQUIRED`, Đ1). Mật khẩu đi từ Console tới service dạng `bytes`, không qua `string` ở phía server, `clear` ở mọi nhánh, không vào log, kiểm toán hay phản hồi.

## 22. Email: hàng chờ và trạng thái

Ba luật giữ cho các việc chạy song song không làm hỏng nhau:

- **Chỉ việc nhận tạo mục**, và các lần nhận xếp hàng bằng một khoá, nên không có hai bên cùng chèn một cặp.
- **Mục chỉ đổi từ `pending` sang một trạng thái kết thúc.** Mọi câu đóng mục đều có `state = 'pending'`, nên bên đến sau không ghi đè.
- **Một cặp đang gửi thì chỉ lượt đó đóng mục của nó.** Việc giành và việc quét hạn đều khoá dòng cặp trước.

Hai việc đụng khoá dòng nhau thì PostgreSQL huỷ một bên (`40P01`), là lỗi tạm và bên đó làm lại.

### 22.1 Nhận từ Alert Management

`DeliverEmailMatches` là **một** giao dịch, chỉ gồm câu theo tập hợp: số câu không tăng theo số cảnh báo, để lô nằm gọn trong hạn 10 giây của bên gọi. Chỉ khi commit xong mới trả thành công.

Trước giao dịch, service kiểm khuôn (`INVALID_ARGUMENT`): UUID, `alert_id` 32 byte, mức 2–5, quy tắc 1–20 địa chỉ và cửa sổ 1–5, không quy tắc nào lặp, quy tắc của mọi cảnh báo và thư báo có trong `rules`, và các trần số phần tử. Chuỗi thì không bao giờ làm hỏng lô: tên nào cũng được bỏ ký tự điều khiển và cắt theo trần của cột; tên quy tắc rỗng sau đó thành "(không tên)", vì cột đòi ít nhất 1 ký tự.

Các bước, theo thứ tự:

```sql
-- name: lock_intake
-- Xếp hàng mọi lần nhận, kể cả lần trước đã quá hạn mà còn đang chạy. Khoá tự nhả khi giao dịch kết thúc.
SELECT pg_advisory_xact_lock(hashtextextended('edr:integration:email:intake', 0));
```

```sql
-- name: upsert_rules
-- Ghi đè quy tắc theo ảnh mới nhất (Đ32), rồi chép phần đang chờ cho người mới thêm (Đ25). Chỉ chép mục tạo khi quy tắc
-- còn cùng nhóm, hay mọi mục khi quy tắc thành "Mọi nhóm": đổi sang nhóm khác rồi thì mục đã có ở đây không đi sang
-- người mới. Cảnh báo còn chờ ở Alert Management thì theo quy tắc hiện tại (việc mở 11).
-- $1: mảng JSON, mỗi phần tử có rule_id, name, recipients (mảng địa chỉ chữ thường), digest_minutes, group_id (null:
-- "Mọi nhóm"). $2: bây giờ.
WITH x AS (
  SELECT * FROM jsonb_to_recordset($1::jsonb)
    AS x (rule_id uuid, name text, recipients text[], digest_minutes smallint, group_id uuid)
), up AS (
  INSERT INTO email_rule (rule_id, name, recipients, digest_minutes, group_id)
  SELECT rule_id, name, recipients, digest_minutes, group_id FROM x
  ON CONFLICT (rule_id) DO UPDATE SET name = EXCLUDED.name, recipients = EXCLUDED.recipients,
    digest_minutes = EXCLUDED.digest_minutes, group_id = EXCLUDED.group_id
)
INSERT INTO email_item (rule_id, rule_name, rule_group_id, subject_id, address, notice_group, severity_id, detection_name,
  machine_count, hostnames, group_names, event_count, first_seen_at, last_seen_at, matched_at, closed, immediate, state,
  created_at, due_at, expires_at) -- topic_at để NULL: độ trễ của người thêm sau không phải độ trễ của hệ thống.
SELECT DISTINCT ON (i.rule_id, i.subject_id, a.address)
  i.rule_id, i.rule_name, i.rule_group_id, i.subject_id, a.address, i.notice_group, i.severity_id, i.detection_name,
  i.machine_count, i.hostnames, i.group_names, i.event_count, i.first_seen_at, i.last_seen_at, i.matched_at, i.closed,
  i.immediate, 'pending', $2, i.due_at, i.expires_at
FROM x
JOIN email_rule r ON r.rule_id = x.rule_id -- Đọc danh sách CŨ: phần này của câu thấy bảng như trước khi câu chạy.
CROSS JOIN LATERAL unnest(x.recipients) AS a (address)
JOIN email_item i ON i.rule_id = x.rule_id AND i.state = 'pending'
WHERE NOT a.address = ANY (r.recipients) -- Chỉ địa chỉ mới thêm.
  -- "Mọi nhóm" (NULL) phủ mọi mục; không thì mục của nhóm cũ không đi sang người mới.
  AND (x.group_id IS NULL OR i.rule_group_id IS NOT DISTINCT FROM x.group_id)
ORDER BY i.rule_id, i.subject_id, a.address, i.item_id -- Một bản cho mỗi cảnh báo, lấy mục cũ nhất.
ON CONFLICT DO NOTHING; -- Người này đã có email của cảnh báo đó.
```

Cảnh báo mới thành một mục cho mỗi người nhận hiện tại của quy tắc. Cả cặp quy tắc và cảnh báo bị bỏ qua khi còn mục `holds` (đã có email), hay đã có mục của đúng lần khớp đó, tức trùng `matched_at` (giao lại không sinh dòng lịch sử thứ hai). Cả hai giá trị do Alert Management ghi nên so bằng không lệ thuộc đồng hồ của máy nào:

- `too_old` (Q35) thì mục đóng ngay là `too_old`; tuổi từ 24 giờ trở lên thì `failed` `EXPIRED`. Cả hai không chặn cặp.
- Còn lại thì `pending`, đến hạn ở cuối cửa sổ gom đang mở của (quy tắc, người nhận), chưa có cửa sổ thì sau `digest_minutes`. Cảnh báo Nghiêm trọng mang cờ `immediate`: việc giành (mục 22.2) được lấy nó trước hạn khi cặp còn dưới trần. Lần khớp còn sống ngắn hơn cửa sổ thì đến hạn sớm hơn hạn 24 giờ một phút, hay ngay, để còn lượt thử.

```sql
-- name: insert_matches
-- $1: mảng JSON theo thứ tự yêu cầu; ord là số thứ tự, alert_id viết hex, age_seconds là tuổi của lần khớp,
-- các khoá còn lại là trường cùng tên của EmailMatch. $2: bây giờ; $3: bây giờ cộng 5 phút (cửa sổ dài nhất);
-- $4, $5: send_id của đợt bỏ vì quá cũ và đợt bỏ vì hết hạn ở lần nhận này.
WITH m AS (
  SELECT x.*, decode(x.alert_id, 'hex') AS subject_id, r.name AS rule_name, r.group_id AS rule_group_id, r.recipients,
    r.digest_minutes
  FROM jsonb_to_recordset($1::jsonb) AS x (ord integer, rule_id uuid, alert_id text, severity_id smallint,
    detection_name text, machine_count integer, hostnames text[], group_names text[], event_count bigint,
    first_seen_at timestamptz, last_seen_at timestamptz, matched_at timestamptz, topic_at timestamptz,
    closed boolean, too_old boolean, age_seconds double precision, redelivery boolean)
  JOIN email_rule r ON r.rule_id = x.rule_id
  WHERE NOT EXISTS (SELECT FROM email_item i -- Đã có email (Q6), hay lần khớp này đã tới đây: bỏ qua cả cặp.
    WHERE i.rule_id = x.rule_id AND i.subject_id = decode(x.alert_id, 'hex')
      AND (i.holds OR i.matched_at = x.matched_at))
)
INSERT INTO email_item (rule_id, rule_name, rule_group_id, subject_id, address, severity_id, detection_name, machine_count,
  hostnames, group_names, event_count, first_seen_at, last_seen_at, matched_at, topic_at, closed, immediate,
  possibly_duplicate, state, created_at, due_at, expires_at, send_id, error_code, finished_at)
SELECT m.rule_id, m.rule_name, m.rule_group_id, m.subject_id, a.address, m.severity_id, m.detection_name, m.machine_count,
  m.hostnames, m.group_names, m.event_count, m.first_seen_at, m.last_seen_at, m.matched_at, m.topic_at, m.closed,
  m.severity_id = 5, m.redelivery,
  CASE WHEN m.too_old THEN 'too_old' WHEN m.age_seconds >= 86400 THEN 'failed' ELSE 'pending' END,
  $2,
  -- Đến hạn gửi không sau hạn 24 giờ trừ một phút: lần khớp giao muộn còn sống ngắn hơn cửa sổ gom thì đi sớm,
  -- không hết hạn khi chưa được thử lần nào.
  greatest($2::timestamptz, least(
    coalesce((SELECT min(i.due_at) FROM email_item i -- Cửa sổ gom đang mở của cặp.
        WHERE i.rule_id = m.rule_id AND i.address = a.address AND i.state = 'pending' AND i.notice_group IS NULL
          AND i.due_at > $2 AND i.due_at <= $3),
      $2::timestamptz + make_interval(mins => m.digest_minutes)),
    $2::timestamptz + interval '24 hours' - make_interval(secs => m.age_seconds) - interval '1 minute')),
  $2::timestamptz + interval '24 hours' - make_interval(secs => m.age_seconds),
  CASE WHEN m.too_old THEN $4::uuid WHEN m.age_seconds >= 86400 THEN $5::uuid END,
  CASE WHEN NOT m.too_old AND m.age_seconds >= 86400 THEN 'EXPIRED' ELSE '' END,
  CASE WHEN m.too_old OR m.age_seconds >= 86400 THEN $2::timestamptz END
FROM m CROSS JOIN LATERAL unnest(m.recipients) AS a (address)
ORDER BY m.ord
ON CONFLICT DO NOTHING;
```

Cập nhật mức và cờ đóng chỉ sửa mục đang chờ. Mức chỉ tăng; lên Nghiêm trọng thì mục mang cờ `immediate` (Đ19):

```sql
-- name: apply_updates
-- $1: mảng JSON, mỗi phần tử có rule_id, alert_id (hex), closed, severity_id.
UPDATE email_item i SET closed = u.closed, severity_id = greatest(i.severity_id, u.severity_id),
  immediate = i.immediate OR u.severity_id = 5
FROM (SELECT x.rule_id, decode(x.alert_id, 'hex') AS subject_id, x.closed, x.severity_id
      FROM jsonb_to_recordset($1::jsonb) AS x (rule_id uuid, alert_id text, closed boolean, severity_id smallint)) u
WHERE i.rule_id = u.rule_id AND i.subject_id = u.subject_id AND i.state = 'pending';
```

Thư báo "nhóm không còn" là mục riêng với cặp riêng (`notice`), đến hạn ngay. Cảnh báo không bao giờ nhập vào nó, và nó không bao giờ tính là đã có email của một cảnh báo.

```sql
-- name: insert_notices
-- $1: mảng JSON, mỗi phần tử có notice_id, rule_id, group_name. $2: bây giờ.
INSERT INTO email_item (rule_id, rule_name, rule_group_id, subject_id, address, notice_group, state, created_at, due_at,
  expires_at)
SELECT n.rule_id, r.name, r.group_id, uuid_send(n.notice_id), a.address, n.group_name, 'pending', $2, $2,
  $2::timestamptz + interval '24 hours'
FROM jsonb_to_recordset($1::jsonb) AS n (notice_id uuid, rule_id uuid, group_name text)
JOIN email_rule r ON r.rule_id = n.rule_id
CROSS JOIN LATERAL unnest(r.recipients) AS a (address)
WHERE NOT EXISTS (SELECT FROM email_item i -- Giao lại cùng một thư báo không sinh thư thứ hai.
  WHERE i.rule_id = n.rule_id AND i.subject_id = uuid_send(n.notice_id))
ON CONFLICT DO NOTHING;
```

```sql
-- name: insert_pairs
-- Mọi mục đang chờ phải có dòng cặp, không thì không worker nào thấy nó. Cặp không còn mục cũ nào đang chờ thì quên các
-- lượt hỏng trước: số đó thuộc đợt đã đóng, giữ lại thì thư mới bỏ qua cửa sổ gom và không được gửi ngay. Cặp đang nghỉ
-- vì kho từ chối (Đ36) giữ nguyên.
-- $1: ID các quy tắc trong yêu cầu; $2: bây giờ, đúng giá trị đã ghi vào created_at của mục mới. "Mục cũ" là mục không do
-- lần nhận này tạo, nên so khác chứ không so trước sau: bản khác hay đồng hồ vừa lùi có thể đã ghi giờ lớn hơn.
INSERT INTO email_pair (rule_id, address, notice)
SELECT DISTINCT i.rule_id, i.address, i.notice_group IS NOT NULL FROM email_item i
WHERE i.rule_id = ANY ($1::uuid[]) AND i.state = 'pending'
ON CONFLICT (rule_id, address, notice) DO UPDATE SET attempts = 0, next_try_at = NULL, error_code = ''
WHERE email_pair.attempts > 0 AND email_pair.send_id IS NULL AND email_pair.store_broken_since IS NULL
  AND NOT EXISTS (SELECT FROM email_item o WHERE o.rule_id = email_pair.rule_id AND o.address = email_pair.address
    AND (o.notice_group IS NOT NULL) = email_pair.notice AND o.state = 'pending' AND o.created_at <> $2);
```

Lỗi của cả lời gọi: kho lỗi tạm (mất kết nối, hết giờ, SQLSTATE `08`, `40`, `53`, `57`, `58`, `55P03`) là `UNAVAILABLE`; ngữ cảnh của lời gọi bị huỷ hay quá hạn là `CANCELLED` hay `DEADLINE_EXCEEDED`; **mọi lỗi khác** (dữ liệu bị kho từ chối, lỗi của mã) là `INTERNAL`, để Alert Management biết gửi lại nguyên vẹn là vô ích và tách lô ([06.19 mục 21.1](19-alert-management.md#211-hàng-chờ-và-lời-gọi)). Commit xong thì đánh thức worker.

### 22.2 Gửi

Chỉ một bản Integration Service gửi email tại một thời điểm, nhờ `pg_try_advisory_lock` trên kết nối riêng, khoá khác khoá gửi SIEM. Trong bản đó có **bốn worker**, mỗi worker tự giành một cặp, nói chuyện với máy chủ thư rồi ghi kết quả. Ba worker chọn cặp chưa hỏng trước, một worker chọn cặp đang thử lại trước, nên cảnh báo mới không chờ sau cặp hỏng và cặp hỏng không bị bỏ đói. Worker rảnh hỏi việc mỗi 1 giây, và được đánh thức ngay khi chính bản đó vừa nhận lô; lô do bản khác nhận đợi tối đa 1 giây. Không giữ giao dịch trong lúc nói chuyện với máy chủ thư. Luồng email tách hẳn luồng SIEM.

SMTP chưa khai, đang tắt hay không mở được mật khẩu thì không giành gì.

**Giữ khoá.** Mỗi 5 giây goroutine giữ khoá chạy `SELECT 1` trên đúng kết nối giữ khoá, hạn 5 giây; lỗi là mất khoá (mục 22.3).

**Nhả lượt bỏ dở.** Mỗi lượt có một `send_id`. Worker ghi nó vào tập "đang giữ" của tiến trình **trước** `claim_pair`, và bỏ ra khi đã ghi xong kết quả hay bỏ lượt. Goroutine giữ khoá trả về rảnh mọi cặp mang lượt ngoài tập đó: ngay khi vừa giành được khoá (tập rỗng, mọi lượt đều của phiên trước), rồi mỗi 10 giây, để một lỗi kho tạm sau khi giành không làm cặp kẹt mãi. Nhả nhầm một lượt đang chạy chỉ làm hỏng lượt đó: `mark_committing` và `fence_result` đều đòi đúng `send_id`.

```sql
-- name: stuck_pairs
-- $1: send_id các worker đang giữ; $2: true khi vừa giành khoá (không xét tuổi); $3: bây giờ. Lượt mới giành dưới 30 giây
-- được để yên vì tập $1 đọc trước câu này; mốc quá 1 phút trong tương lai là do đồng hồ lùi. coalesce: pgx gửi slice nil
-- thành NULL, mà "<> ALL (NULL)" không trả dòng nào.
SELECT rule_id, address, notice, send_id FROM email_pair
WHERE send_id IS NOT NULL AND send_id <> ALL (coalesce($1::uuid[], '{}'))
  AND ($2::boolean OR started_at <= $3::timestamptz - interval '30 seconds'
    OR started_at > $3::timestamptz + interval '1 minute');
```

```sql
-- name: recover_pair
-- Trả một cặp về rảnh. Mỗi cặp một giao dịch, để dòng kho từ chối ghi không chặn việc nhả cặp khác. Lượt đã tới
-- mark_committing tính là một lượt hỏng. $1: quy tắc; $2: địa chỉ; $3: notice; $4: send_id vừa đọc.
UPDATE email_pair SET attempts = attempts + committed::integer, next_try_at = NULL, send_id = NULL, claimed = NULL,
  committed = false, started_at = NULL
WHERE rule_id = $1 AND address = $2 AND notice = $3 AND send_id = $4;
```

**Giành** là một giao dịch: chọn và khoá một cặp, đóng phần đã đóng, lấy mục, ghi lượt. Mục của một cặp được lấy khi đã đến hạn; cặp đã hỏng một lượt thì lấy mọi mục đang chờ (Q21); hạn xa hơn 10 phút chỉ do đồng hồ bị lùi nên lấy luôn. Cảnh báo Nghiêm trọng (`immediate`) còn được lấy **trước hạn** khi cặp chưa hỏng lượt nào và trong 10 phút qua mới có dưới 10 thư đi sớm của cặp (trần Q7, Đ22); giờ ghi ở tương lai quá 5 phút chỉ do đồng hồ bị lùi nên không tính.

```sql
-- name: pick_pair
-- $1: bây giờ; $2: bây giờ cộng 10 phút; $3: true ở worker ưu tiên cặp đang thử lại;
-- $4: khoá "quy_tắc địa_chỉ notice" của các cặp tiến trình này đang cho nghỉ (Đ36); slice nil cũng là tập rỗng.
-- free: cặp còn được lấy mục trước hạn; claim_items dùng tiếp.
SELECT p.rule_id, p.address, p.notice, p.attempts, q.free, r.name -- Tên để dựng thư.
FROM email_pair p
JOIN email_rule r ON r.rule_id = p.rule_id AND p.address = ANY (r.recipients) -- Người đã gỡ thì không gửi.
CROSS JOIN LATERAL ( -- Trần Q7 của cặp.
  SELECT p.attempts = 0 AND (SELECT count(*) FROM unnest(p.immediate_at) AS t
    WHERE t > $1::timestamptz - interval '10 minutes' AND t <= $1::timestamptz + interval '5 minutes') < 10 AS free
) q
CROSS JOIN LATERAL (
  SELECT min(i.due_at) AS due_at, max(i.severity_id) AS severity_id, bool_or(i.immediate AND q.free) AS immediate
  FROM email_item i
  WHERE i.rule_id = p.rule_id AND i.address = p.address AND i.state = 'pending'
    AND (i.notice_group IS NOT NULL) = p.notice AND i.expires_at > $1 AND i.unknown_count < 3
    AND (i.due_at <= $1 OR i.due_at > $2 OR p.attempts > 0 OR (i.immediate AND q.free))
) d
WHERE p.send_id IS NULL AND d.due_at IS NOT NULL
  AND (p.next_try_at IS NULL OR p.next_try_at <= $1 OR p.next_try_at > $2)
  AND (p.rule_id::text || ' ' || p.address || ' ' || p.notice::text) <> ALL (coalesce($4::text[], '{}'))
ORDER BY ((p.attempts > 0) <> $3), -- Loại cặp worker này ưu tiên.
  p.next_try_at NULLS FIRST, -- Giữa các cặp đang thử lại: cặp chờ lâu nhất trước, để không cặp nào bị bỏ đói.
  p.notice, NOT d.immediate, d.severity_id DESC, d.due_at -- Cảnh báo trước thư báo; đi sớm, mức cao, chờ lâu trước.
LIMIT 1
FOR UPDATE OF p SKIP LOCKED; -- Worker khác bỏ qua cặp này thay vì đứng chờ.
```

Cảnh báo đã đóng bị bỏ lúc giành khi nó đã đến hạn (Q36). Cảnh báo Nghiêm trọng đi sớm thì chưa đến hạn nên được tha; sau một lượt hỏng nó đi trong thư gom như mọi cảnh báo.

```sql
-- name: close_closed
-- $1: quy tắc; $2: địa chỉ; $3: bây giờ; $4: bây giờ cộng 10 phút; $5: cặp đã hỏng một lượt; $6: send_id của đợt bỏ;
-- $7: notice của cặp đang giành. Lượt thư báo không đụng mục cảnh báo: nó không khoá cặp cảnh báo.
UPDATE email_item SET state = 'closed', error_code = 'ALERT_CLOSED', send_id = $6, finished_at = $3
WHERE rule_id = $1 AND address = $2 AND state = 'pending' AND notice_group IS NULL AND closed
  AND (due_at <= $3 OR due_at > $4 OR $5) AND NOT $7;
```

```sql
-- name: claim_items
-- $1: quy tắc; $2: địa chỉ; $3: notice; $4: bây giờ; $5: bây giờ cộng 10 phút; $6: cặp đã hỏng một lượt; $7: free của
-- pick_pair. Kết quả là toàn bộ nội dung của thư, theo thứ tự liệt kê; early: mục đi trước hạn nhờ trần còn chỗ.
SELECT item_id, subject_id, notice_group, severity_id, detection_name, machine_count, hostnames, group_names,
  event_count, first_seen_at, last_seen_at, matched_at, topic_at, $7::boolean AND immediate AND due_at > $4 AS early
FROM email_item
WHERE rule_id = $1 AND address = $2 AND state = 'pending' AND (notice_group IS NOT NULL) = $3 AND expires_at > $4
  AND unknown_count < 3 -- Mục đủ 3 lượt không rõ để quét hạn đóng.
  AND (due_at <= $4 OR due_at > $5 OR $6 OR (immediate AND $7))
ORDER BY severity_id DESC, matched_at DESC, item_id;
```

Không còn mục nào (cả loạt vừa đóng) thì commit và không gửi: thư rỗng không tồn tại. Có mục thì:

```sql
-- name: claim_pair
-- $1: quy tắc; $2: địa chỉ; $3: notice; $4: send_id mới; $5: item_id của đúng các mục vừa đọc; $6: bây giờ;
-- $7: true khi có mục early: lượt này tính một thư đi sớm, kể cả khi sau đó hỏng.
UPDATE email_pair SET send_id = $4, claimed = $5, committed = false, started_at = $6,
  immediate_at = CASE WHEN $7::boolean -- Bỏ giờ đã quá 10 phút rồi thêm giờ của lượt này.
    THEN ARRAY(SELECT t FROM unnest(immediate_at) AS t WHERE t > $6::timestamptz - interval '10 minutes') || $6::timestamptz
    ELSE immediate_at END
WHERE rule_id = $1 AND address = $2 AND notice = $3;
```

Thư được dựng từ đúng các dòng `claim_items` trả về, và kết quả chỉ đóng các `item_id` trong `claimed`: mục được đóng bởi một lượt gửi luôn là mục nằm trong thư đó.

Worker mở phiên, gửi `MAIL FROM`, `RCPT TO` cho một địa chỉ, `DATA` và nội dung. **Trước khi ghi dấu chấm kết thúc** (đóng luồng `DATA`) nó ghi:

```sql
-- name: mark_committing
-- Đếm lượt chưa rõ TRƯỚC khi nó xảy ra, nên chết hay không ghi được kết quả thì vẫn đã đếm. $1: quy tắc; $2: địa chỉ;
-- $3: notice; $4: send_id của lượt. Trả 0: lượt đã bị phiên khác dọn.
WITH p AS (
  UPDATE email_pair SET committed = true WHERE rule_id = $1 AND address = $2 AND notice = $3 AND send_id = $4
  RETURNING claimed
), c AS (
  UPDATE email_item i SET unknown_count = i.unknown_count + 1 FROM p
  WHERE i.item_id = ANY (p.claimed) AND i.state = 'pending'
)
SELECT count(*) FROM p;
```

Không đổi được dòng nào hay kho lỗi thì đóng kết nối (`Close()`), không ghi dấu chấm. Máy chủ không thể nhận một thư thiếu dấu chấm. **Khi luồng `DATA` còn mở, không gọi `Quit` hay `Reset`:** `textproto.Writer.PrintfLine` đóng luồng trước khi ghi lệnh, tức là tự ghi dấu chấm và máy chủ nhận thư. Mọi đường bỏ lượt sau lệnh `DATA` chỉ đóng kết nối.

### 22.3 Kết quả một lượt gửi

Một lượt một người nhận nên có đúng một kết quả. Một giao dịch: rào, đóng hay trừ lại mục, trả cặp, ghi tình trạng.

```sql
-- name: fence_result
-- $1: quy tắc; $2: địa chỉ; $3: notice; $4: send_id. Không dòng nào: phiên khác đã dọn lượt này, bỏ cả kết quả.
SELECT claimed, committed FROM email_pair
WHERE rule_id = $1 AND address = $2 AND notice = $3 AND send_id = $4 FOR UPDATE;
```

| Kết quả | Mục của lượt | Cặp | Tình trạng |
| --- | --- | --- | --- |
| Trả 250 sau dấu chấm | `settle_items` thành `sent`, trừ lại lượt đã đếm | `attempts` về 0 | `smtp_success` |
| Từ chối hẳn (`RECIPIENT_REJECTED`, `MESSAGE_REJECTED`) | `settle_items` thành `failed`, trừ lại nếu `committed` | `attempts` về 0 | `smtp_failure`, không phải lỗi đường |
| Lỗi tạm trước dấu chấm | Không đổi | Giãn 10, 20, 40 rồi 60 giây | `smtp_failure` |
| Lỗi tạm sau dấu chấm (máy chủ nói chưa nhận) | `uncount_attempt` | Như trên | `smtp_failure` |
| Đã ghi dấu chấm, không có trả lời rõ | Không đổi: lượt đã đếm. Đủ 3 lượt thì quét hạn đóng `DELIVERY_UNKNOWN` | Như trên | `smtp_failure` |

```sql
-- name: settle_items
-- $1: claimed; $2: sent hay failed; $3: send_id; $4: bây giờ; $5: mã lỗi ('' khi sent); $6: mã SMTP;
-- $7: 1 nếu lượt đã qua mark_committing, không thì 0.
UPDATE email_item SET state = $2, send_id = $3, finished_at = $4, error_code = $5, smtp_code = $6,
  unknown_count = unknown_count - $7
WHERE item_id = ANY ($1::bigint[]) AND state = 'pending';
```

```sql
-- name: uncount_attempt
-- $1: claimed.
UPDATE email_item SET unknown_count = unknown_count - 1 WHERE item_id = ANY ($1::bigint[]) AND state = 'pending';
```

```sql
-- name: release_pair
-- $1: quy tắc; $2: địa chỉ; $3: notice; $4: attempts mới (0 khi lượt xong); $5: next_try_at (NULL: không phải chờ);
-- $6: mã lỗi; $7: bây giờ khi kho từ chối ghi cặp này (Đ36), không thì NULL; store_broken_since giữ mốc đầu.
-- $8: send_id của lượt. Cặp đã bị lượt khác giành thì không đụng; send_id NULL là chính việc giành đã lỗi.
UPDATE email_pair SET attempts = $4, next_try_at = $5, error_code = $6,
  store_broken_since = CASE WHEN $7::timestamptz IS NOT NULL THEN coalesce(store_broken_since, $7) END,
  send_id = NULL, claimed = NULL, committed = false, started_at = NULL
WHERE rule_id = $1 AND address = $2 AND notice = $3 AND (send_id IS NULL OR send_id = $8);
```

Tình trạng: máy chủ nhận thì là thành công, mọi kết quả khác là một lần hỏng.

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

**Lỗi kho** (Đ36). Lần ghi kết quả đầu tiên không theo việc huỷ phiên, có hạn riêng (5 giây; phiên đã bị huỷ thì một phần tư phần drain của `EDR_SHUTDOWN_TIMEOUT`): máy chủ vừa nhận thư mà dịch vụ đang dừng thì vẫn ghi "đã gửi".

- **Tạm** (mất kết nối, hết giờ, tranh chấp, hết chỗ) khi ghi kết quả: worker giữ kết quả trong bộ nhớ và ghi lại, giãn 1 tới 30 giây, tới khi được, tới khi phiên gửi bị huỷ, hay đủ 15 lần (cộng chừng 5 phút chờ). Đủ 15 lần thì bỏ kết quả, ghi log và tăng `edr_integration_email_unrecorded_total`; cặp còn mang `send_id` không worker nào giữ nên bước nhả lượt trả nó về rảnh, lượt đã qua dấu chấm tính là không rõ (Đ34). Khi giành hay trước dấu chấm: bỏ lượt, giãn rồi làm lại; cặp còn mang `send_id` thì bước nhả lượt (mục 22.2) trả nó về rảnh sau 30 giây.
- **Vĩnh viễn** (SQLSTATE khác, lỗi quét kết quả) ở việc giành, `mark_committing` hay ghi kết quả của một cặp: giao dịch đó đã huỷ; chạy `release_pair` ở giao dịch riêng với `attempts` cộng 1, hẹn 5 phút, mã `STORE_REJECTED` và `$7`; ghi log, tăng số đo, và tiến trình nhớ cặp đó 5 phút để `pick_pair` bỏ qua kể cả khi câu này cũng hỏng. Mục vẫn `pending`: đã qua dấu chấm thì đã được đếm, chưa qua thì hết hạn không chặn cảnh báo sinh lại. `release_pair` cũng hỏng thì bước nhả lượt thử lại từng cặp, nên cặp hỏng không giữ cặp khác.

Mất kết nối giữ khoá gửi (câu hỏi 5 giây lỗi) thì huỷ ngữ cảnh phiên (đóng mọi kết nối SMTP), chờ worker dừng, giãn rồi giành lại. Kết quả của một lượt cũ tới muộn không qua được `fence_result`, vì phiên mới đã xoá `send_id` khi nhả lượt.

### 22.4 Bảng trạng thái của một email

| # | Chỗ tiến trình chết hoặc đứt | Còn lại | Sau khi chạy lại | Trùng được không |
| --- | --- | --- | --- | --- |
| 0 | Alert Management, trước khi commit giao dịch nhận | Không có gì | Bản tin được đọc và xét lại | Không |
| 1 | Alert Management, sau commit, trước khi giao | `email_match` chờ; có thể thêm `email_recheck` | Vòng giao lấy lại | Không |
| 2 | Integration Service, trước khi commit `DeliverEmailMatches` | Bên gửi chưa có gì; bên quy tắc còn chờ | Giao lại | Không |
| 3 | Sau khi Integration Service commit, trả lời mất hay Alert Management chết trước `mark_delivered` | Hai bên đều có | Giao lại, cặp đã có email nên bỏ qua | Không |
| 4 | Một trong hai, khi mục đang đợi hết cửa sổ gom | `pending`, `due_at` ở tương lai | Tới hạn thì gửi; chỉ Alert Management chết thì Integration Service vẫn gửi | Không |
| 5 | Integration Service, đã giành, trước `mark_committing` | Cặp có `send_id` | Nhả lượt (`recover_pair`) | Không |
| 6 | Sau `mark_committing`, chưa ghi dấu chấm | Cặp còn `send_id`, mục đã đếm một lượt | Nhả lượt, gửi lại | Không, nhưng lịch sử ghi "có thể trùng" |
| 7 | Đã ghi dấu chấm, chưa nhận trả lời | Như dòng 6 | Như dòng 6 | Có thể |
| 8 | Đã nhận 250, chưa ghi kết quả | Như dòng 6 | Như dòng 6 | **Có**: đây là cửa sổ trùng thật |
| 9 | Đã ghi kết quả | `sent` | Không gửi lại | Không |
| 10 | Không chết, đứt mạng sau dấu chấm | `pending`, đã đếm | Thử lại | Có thể |
| 11 | Lỗi tạm trước khi máy chủ nhận | `pending` | Thử lại, mang mọi mục đang chờ | Không |
| 12 | Từ chối hẳn | `failed` | Không thử nữa | Không |
| 13 | Chờ quá 24 giờ | `failed` `EXPIRED` | | |
| 14 | Bản tin tạo quá 24 giờ trước | `too_old` | | |
| 15 | Cảnh báo đóng trước khi thư gom đi | `closed` | | |
| 16 | Ba lượt không rõ đã tới chưa | `failed` `DELIVERY_UNKNOWN` | Không gửi nữa | Đã có tối đa ba bản |
| 17 | Kho lỗi tạm khi ghi kết quả, service còn sống | Worker giữ kết quả | Ghi được khi kho trở lại | Không |
| 18 | Kho từ chối vĩnh viễn việc ghi một cặp | Cặp nghỉ 5 phút một lần | Mục chờ tới khi hết hạn hay kho được sửa | Tối đa ba bản |
| 19 | Kho lỗi tạm khi giành hay ở `mark_committing`, service còn sống | Cặp còn `send_id` | Bước nhả lượt trả nó sau 30 giây | Không |

Không dòng nào làm mất mục mà không để lại dòng lịch sử.

### 22.5 Hạn 24 giờ và 30 ngày

Mỗi 10 giây, ở mọi bản, kể cả khi SMTP đang tắt, đóng mục quá hạn, mục đã đủ ba lượt không rõ và mục của người đã gỡ; lặp tới khi một lần đóng dưới 1.000 mục. Cặp đang gửi để lại cho lần sau. Một dòng kho từ chối ghi làm cả câu hỏng, nên gặp lỗi vĩnh viễn thì service quét lại **từng cặp** (`sweep_pairs`, rồi `sweep_items` với cặp đó), ghi log và đếm cặp hỏng.

```sql
-- name: sweep_items
-- $1: bây giờ; $2: send_id của đợt bỏ; $3, $4: chỉ một cặp quy tắc và địa chỉ (NULL: mọi cặp).
WITH x AS (
  SELECT i.item_id,
    CASE WHEN i.address = ANY (r.recipients) THEN 'failed' ELSE 'removed' END AS state,
    CASE WHEN NOT i.address = ANY (r.recipients) THEN 'RECIPIENT_REMOVED'
         WHEN i.unknown_count >= 3 THEN 'DELIVERY_UNKNOWN' ELSE 'EXPIRED' END AS error_code
  FROM email_item i
  JOIN email_rule r ON r.rule_id = i.rule_id
  JOIN email_pair p ON p.rule_id = i.rule_id AND p.address = i.address AND p.notice = (i.notice_group IS NOT NULL)
  WHERE i.state = 'pending' AND p.send_id IS NULL
    AND (i.expires_at <= $1 OR i.unknown_count >= 3 OR NOT i.address = ANY (r.recipients))
    AND ($3::uuid IS NULL OR (i.rule_id = $3 AND i.address = $4))
  LIMIT 1000
  FOR UPDATE OF i, p SKIP LOCKED -- Không chen vào việc giành đang khoá cặp.
)
UPDATE email_item i SET state = x.state, error_code = x.error_code, send_id = $2, finished_at = $1
FROM x WHERE i.item_id = x.item_id;
```

```sql
-- name: sweep_pairs
-- Chỉ dùng khi sweep_items gặp lỗi vĩnh viễn: các cặp đang có mục cần đóng. $1: bây giờ.
SELECT DISTINCT i.rule_id, i.address FROM email_item i JOIN email_rule r ON r.rule_id = i.rule_id
WHERE i.state = 'pending' AND (i.expires_at <= $1 OR i.unknown_count >= 3 OR NOT i.address = ANY (r.recipients));
```

Mỗi giờ, dọn lịch sử quá 30 ngày, từng lô 1.000 dòng tới hết, mỗi lô một giao dịch:

```sql
-- name: purge_history
-- $1: bây giờ trừ 30 ngày.
DELETE FROM email_item WHERE item_id IN (
  SELECT item_id FROM email_item WHERE state <> 'pending' AND finished_at < $1 ORDER BY finished_at LIMIT 1000);
```

Dọn làm mất khoá loại trùng của các mục đó. Cảnh báo còn tiếp diễn chỉ được hỏi lại sau 25 giờ (Đ33), nên một cặp đã gửi có thể được gửi lần nữa sau **30 ngày**; luật gộp cảnh báo tối đa 7 ngày nên không xảy ra.

### 22.6 Khôi phục PostgreSQL (điểm g)

`scripts/lab-restore.sh` và hướng dẫn vận hành chạy thêm một câu sau khi nạp bản sao lưu, trước khi bật service:

```sql
-- name: mark_restored
-- Mọi mục còn chờ trong bản sao lưu có thể đã được gửi sau lúc sao lưu.
UPDATE email_item SET possibly_duplicate = true WHERE state = 'pending';
```

- Mục chờ lúc sao lưu được gửi (lại), ghi "có thể trùng". Cặp đang gửi dở trong bản sao được bước nhả lượt dọn như sau một lần chết.
- Mục Integration Service mất được đối soát giao lại trong 5 phút, kèm `redelivery`, nên cũng ghi "có thể trùng". Chỉ phần khớp trong 24 giờ gần nhất. Đối soát so cả `matched_at`, nên mục đóng của một lần khớp cũ không che lần khớp mới đã mất.
- Lịch sử từ lúc sao lưu tới lúc khôi phục mất. Cấu hình SMTP lùi theo bản sao; mật khẩu vẫn mở được nếu tệp khoá còn. Danh sách quy tắc được ghi đè ở lần giao kế tiếp, chậm nhất 1 phút. Trần gửi ngay (`immediate_at`) lùi theo bản sao nên có thể rộng hơn trong 10 phút.
- Tới khi lần giao kế tiếp ghi đè quy tắc (chậm nhất 1 phút), mục đang chờ đi theo danh sách người nhận **của bản sao lưu**: người bị gỡ sau lúc sao lưu còn có thể nhận. Không chấp nhận được thì đặt `smtp_config.enabled = false` cùng lúc chạy `mark_restored`, rồi bật lại trên Console sau 1 phút.

Khôi phục PostgreSQL của Alert Management ở [06.19 mục 21.2](19-alert-management.md#212-đối-soát-và-khôi-phục-điểm-g).

### 22.7 Ai chuyển trạng thái nào

| Từ | Sang | Ai | Tranh chấp |
| --- | --- | --- | --- |
| (chưa có) | `pending`, `too_old`, `failed` | Việc nhận | Khoá nhận; chỉ mục duy nhất của `holds` |
| `pending` | `closed` | Giao dịch giành | Khoá dòng cặp |
| `pending` | `sent`, `failed` | Giao dịch kết quả | `fence_result`: lượt cũ thua |
| `pending` | `failed`, `removed` | Quét hạn | Bỏ qua cặp đang gửi hay đang khoá |
| Đã kết thúc | (xoá) | Dọn quá 30 ngày | |

Trạng thái đã kết thúc không quay lại.

## 23. Email: nội dung

Thư chữ thuần, UTF-8, thân mã hoá base64, tiêu đề mã hoá theo RFC 2047.

| Tiêu đề | Giá trị |
| --- | --- |
| `From` | `EDR Server <from_address>` |
| `To` | Đúng một người nhận |
| `Subject` | Đúng một cảnh báo Nghiêm trọng: `[EDR] Nghiêm trọng: <tên luật>`. Thư cảnh báo khác: `[EDR] <N> cảnh báo, cao nhất <mức> (<quy tắc>)`. Thư báo: `[EDR] Quy tắc "<quy tắc>": nhóm không còn` |
| `Date` | Lúc dựng thư |
| `Message-ID` | `<hash@tên máy Console>`, `hash` là 32 ký tự hex đầu của SHA-256 trên địa chỉ, `rule_id` và bộ (`subject_id`, `matched_at`, mức) của các mục, xếp theo `subject_id`. Gửi lại cùng tập mang cùng ID, kể cả sau khi khôi phục; tập đổi thì ID đổi, để máy chủ loại trùng theo ID không bỏ mất cảnh báo mới |
| `Auto-Submitted` | `auto-generated` (RFC 3834), để hộp thư tự động không trả lời |

Thân thư:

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

Thứ tự liệt kê: mức cao trước, rồi mới khớp trước; tối đa 100 (Đ23), phần còn lại chỉ đếm và vẫn tính là đã gửi. Dòng `Máy` và `Nhóm` gồm mọi Máy của cảnh báo, kể cả ngoài nhóm của quy tắc (Đ37). Thư báo ghi tên quy tắc, tên các nhóm không còn, câu "quy tắc không còn khớp cảnh báo mới" và liên kết `/email-rules`.

**Nội dung chỉ lấy từ cột của `email_item` và tên quy tắc.** Không có tiêu đề, mô tả, thực thể hay bằng chứng của cảnh báo trên đường này, nên lọt IP hay đường dẫn từ sự kiện là không thể về cấu trúc. Phần còn lại là chữ do Máy và người quản trị đặt. Tên luật, tên nhóm và tên quy tắc (cả khi nằm trong chủ đề) qua bộ lọc này, theo thứ tự:

1. Bỏ mọi ký tự nhóm Unicode `Cc`, `Cf`, `Zl`, `Zp` (xuống dòng, đảo chiều chữ, ký tự vô hình).
2. Thay bằng `[đã ẩn]` mỗi đoạn khớp một trong các mẫu dưới. "Đoạn không trắng" là chuỗi ký tự liền nhau giữa hai khoảng trắng.

| Loại | Khớp | Ví dụ bị ẩn |
| --- | --- | --- |
| URL | `[A-Za-z][A-Za-z0-9+.-]*://` cùng phần không trắng theo sau | `http://203.0.113.9/a.ps1` |
| Đường dẫn Windows, UNC, `MIỀN\tài khoản` | Đoạn không trắng có `\` | `C:\Users\an\x.exe`, `CORP\an` |
| Đường dẫn Unix | `/` đứng đầu đoạn (hay sau `"`, `'`, `(`, `=`, `:`), theo sau là ít nhất một `/` nữa | `/home/an/.ssh` |
| Địa chỉ email | Đoạn không trắng có `@` và ký tự ở cả hai bên | `an@corp.test` |
| IPv4 | Bốn nhóm chữ số cách bằng dấu chấm, **ở bất kỳ đâu** trong chuỗi | `203.0.113.9:443` thành `[đã ẩn]:443` |
| IPv6 | Chuỗi liền các ký tự hex, `:`, `.`, `%` và tên giao diện, đứng tách khỏi chữ và số khác, có `::` hoặc ít nhất 4 dấu `:` và ít nhất một chữ số hex. Một dấu `:` đơn ở đầu hay cuối chuỗi là của chữ xung quanh nên không tính (`server:2001:db8::1`) | `[2001:db8::1]:443`, `fe80::1%eth0` |
| Mã băm | Từ 32 ký tự hex liền | SHA-256 |

3. Tên Máy do Agent tự khai: nếu bước 1 hay 2 đã đổi nó, hoặc nó có ký tự ngoài chữ, số, `-`, `_`, `.`, thì thay **cả tên** bằng `(tên Máy đã ẩn)`.

Luật IPv4 ẩn cả số phiên bản bốn nhóm (`10.0.19045.3803`): chấp nhận. Bộ lọc không nhận ra tên tài khoản đứng một mình do người viết luật gõ vào tên luật (mục 31).

**Địa chỉ email** (người nhận, `from_address`, địa chỉ thử): một địa chỉ ASCII trần theo `net/mail`, không tên hiển thị, không xuống dòng, tối đa 254 ký tự; lưu chữ thường và bỏ trùng. Kiểm ở dịch vụ nhận đầu vào.

## 24. Email: thăm dò và cảnh báo hệ thống

**Thăm dò.** SMTP đã bật thì 5 phút một lần, và ngay sau khi lưu cấu hình (`last_probe_at` về NULL): nối, TLS, đăng nhập, `MAIL FROM`, `RSET`, `QUIT`. Một goroutine riêng ở mỗi bản chạy việc này, không cần khoá gửi; bản nào giành được lượt thì thăm dò.

**Lưu cấu hình** chạy thêm câu sau trong cùng giao dịch:

```sql
-- name: smtp_reconfigured
-- Mốc hỏng thuộc cấu hình cũ, giữ lại thì tắt rồi bật lại là báo "hỏng" oan. last_probe_at NULL: thăm dò ngay.
UPDATE smtp_status SET link_failing_since = NULL, delivery_failing_since = NULL, last_probe_at = NULL WHERE id = 1;
```

```sql
-- name: claim_probe
-- $1: bây giờ. Một dòng đổi: lượt này của mình. Mốc ở tương lai do đồng hồ lùi không chặn thăm dò.
UPDATE smtp_status SET last_probe_at = $1
WHERE id = 1 AND (last_probe_at IS NULL OR last_probe_at <= $1::timestamptz - interval '5 minutes'
  OR last_probe_at > $1::timestamptz + interval '5 minutes');
```

```sql
-- name: probe_ok
-- $1: bản cấu hình đã thăm dò; đã lưu bản khác thì kết quả này nói về đích cũ nên không ghi.
-- Đã báo mà không còn gì chờ thì lượt thăm dò tốt cũng xoá dấu "không tới ai", để đợt sau báo lại được.
UPDATE smtp_status SET link_failing_since = NULL,
  delivery_failing_since = CASE WHEN alerted AND NOT EXISTS (SELECT FROM email_item WHERE state = 'pending')
    THEN NULL ELSE delivery_failing_since END
WHERE id = 1 AND EXISTS (SELECT FROM smtp_config WHERE id = 1 AND version = $1);
```

Thăm dò hỏng chỉ đặt `link_failing_since`, không đặt `delivery_failing_since`: chưa thư nào hỏng.

```sql
-- name: probe_failed
-- $1: bản cấu hình đã thăm dò, như probe_ok; $2: mã; $3: bây giờ.
UPDATE smtp_status SET link_failing_since = coalesce(link_failing_since, $3), last_error_code = $2, last_error_at = $3
WHERE id = 1 AND EXISTS (SELECT FROM smtp_config WHERE id = 1 AND version = $1);
```

**Theo dõi.** Mỗi 10 giây, ở mọi bản, không cần khoá gửi, tính "gửi đang hỏng" từ lúc nào:

```sql
-- name: failing_since
-- $1: bây giờ trừ 1 phút; $2: bây giờ trừ 15 phút. NULL: đang khoẻ.
SELECT CASE
  WHEN NOT coalesce((SELECT enabled FROM smtp_config WHERE id = 1), false)
    -- Tắt chỉ đáng báo khi có mục kẹt, và tính từ lúc tắt. greatest bỏ qua NULL: chưa khai thì lấy created_at.
    THEN (SELECT min(greatest(i.created_at, (SELECT updated_at FROM smtp_config WHERE id = 1)))
            FROM email_item i WHERE i.state = 'pending')
  ELSE (SELECT least( -- least bỏ qua NULL.
      s.link_failing_since,
      s.delivery_failing_since,
      -- Mục đến lượt mà không ai thử: luồng gửi kẹt hay chết. "Đến lượt" là muộn nhất của hạn mục, lần lưu cấu hình gần
      -- nhất (để bật lại không báo oan) và, với cặp đang thử lại, giờ thử lại. greatest bỏ qua NULL.
      (SELECT min(greatest(i.due_at, c.updated_at, p.next_try_at)) FROM email_item i
         JOIN email_pair p ON p.rule_id = i.rule_id AND p.address = i.address AND p.notice = (i.notice_group IS NOT NULL)
         CROSS JOIN smtp_config c
         WHERE i.state = 'pending' AND greatest(i.due_at, c.updated_at, p.next_try_at) < $1 AND p.send_id IS NULL),
      (SELECT min(started_at) FROM email_pair WHERE started_at < $2), -- Phiên dài nhất 12 phút.
      -- Kho từ chối ghi (Đ36). Xét theo lần nghỉ gần đây, không theo mục còn chờ: ba lượt đã qua dấu chấm thì mục
      -- đóng hết trước mốc 15 phút mà lỗi vẫn còn đó.
      (SELECT min(store_broken_since) FROM email_pair WHERE next_try_at > $2))
    FROM smtp_status s WHERE s.id = 1)
END;
```

```sql
-- name: mark_health
-- $1: kết quả failing_since; $2: bây giờ; $3: bây giờ trừ 5 phút. Khoẻ liền 5 phút mới cho báo lại.
UPDATE smtp_status SET
  failing_since = $1,
  healthy_since = CASE WHEN $1::timestamptz IS NULL THEN least(healthy_since, $2) END, -- least bỏ NULL; mốc tương lai về $2.
  alerted = alerted AND NOT ($1::timestamptz IS NULL AND coalesce(healthy_since < $3, false)),
  link_failing_since = CASE WHEN link_failing_since > $2 THEN $2 ELSE link_failing_since END, -- Đồng hồ lùi: kéo về bây giờ.
  delivery_failing_since = CASE WHEN delivery_failing_since > $2 THEN $2 ELSE delivery_failing_since END,
  updated_at = $2
WHERE id = 1
RETURNING alerted; -- Đã báo rồi thì không giành claim_alert nữa.
```

`failing_since` cách đây từ 15 phút và chưa báo thì, trong một giao dịch:

```sql
-- name: claim_alert
UPDATE smtp_status SET alerted = true WHERE id = 1 AND NOT alerted; -- Không đổi dòng nào: bản khác đã báo.
```

```sql
-- name: queue_alert
-- $1: ID bản tin; $2: bây giờ.
INSERT INTO alert_outbox (id, kind, connection, occurred_at) VALUES ($1, 'integration.smtp_unreachable', 'smtp', $2);
```

Cảnh báo đi qua `alert_outbox` như cảnh báo SIEM (mục 8):

| Loại | Rule ID | Tên | Mức, điểm | Gộp theo |
| --- | --- | --- | --- | --- |
| `integration.smtp_unreachable` | `96b9bfe6-3519-4daf-b932-67735ae9d157` | Không gửi được email | Trung bình, 50 | `edr.integration` = `smtp`, mỗi ngày |

Mô tả không nêu địa chỉ máy chủ. Quy tắc email lấy nguồn `system` cũng khớp nó; thư đó đi khi máy chủ chạy lại.

## 25. Email: hợp đồng

### 25.1 Phần thêm vào `integration_service.proto`

Trường `smtp` của `GetOverviewResponse` và `SmtpStatus` đã chép vào khối của [mục 9.1](#91-grpc): tệp chỉ có một bản chép.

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
  // DeliverEmailMatches ghi cả yêu cầu trong một giao dịch; OK là đã lưu bền. Giao lại an toàn.
  // Lỗi: INVALID_ARGUMENT (khuôn sai), INTERNAL (kho hay mã từ chối; gửi nguyên lại cũng vậy), PERMISSION_DENIED,
  // UNAVAILABLE (thử lại).
  rpc DeliverEmailMatches(DeliverEmailMatchesRequest) returns (DeliverEmailMatchesResponse);
  // ReconcileEmailMatches trả các khoá chưa có, tối đa 1.000 khoá một lần. Lỗi như trên.
  rpc ReconcileEmailMatches(ReconcileEmailMatchesRequest) returns (ReconcileEmailMatchesResponse);
}

// Phần của quy tắc mà việc gửi cần; ghi đè bản đang giữ.
message EmailRuleSnapshot {
  string rule_id = 1; // ID quy tắc.
  string name = 2; // Tên.
  repeated string recipients = 3; // 1–20 địa chỉ chữ thường.
  uint32 digest_minutes = 4; // 1–5.
  string group_id = 5; // Nhóm của quy tắc; rỗng: "Mọi nhóm". Quyết người mới thêm được chép mục đang chờ nào (Đ25).
}

// Một cảnh báo đã khớp một quy tắc.
message EmailMatch {
  string rule_id = 1; // Quy tắc; phải có trong rules của cùng yêu cầu.
  bytes alert_id = 2; // 32 byte.
  google.protobuf.Timestamp matched_at = 3; // Lúc khớp, để hiển thị và sinh Message-ID.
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
  string rule_id = 2; // Quy tắc; phải có trong rules.
  string group_name = 3; // Tên nhóm không còn.
}

// Khoá của một cảnh báo đã khớp.
message EmailMatchKey {
  string rule_id = 1; // Quy tắc.
  bytes alert_id = 2; // Cảnh báo.
  google.protobuf.Timestamp matched_at = 3; // Lần khớp đang hỏi; mục đã đóng của lần khớp khác không tính là có.
}

message DeliverEmailMatchesRequest {
  repeated EmailRuleSnapshot rules = 1; // Tối đa 200; gồm quy tắc của mọi cảnh báo và thư báo trong yêu cầu.
  repeated EmailMatch matches = 2; // Tối đa 200, và cả yêu cầu tối đa 3 MiB.
  repeated EmailMatchUpdate updates = 3; // Tối đa 200.
  repeated EmailRuleNotice notices = 4; // Tối đa 100.
}

message DeliverEmailMatchesResponse {}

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
  // ABORTED (VERSION_CONFLICT), FAILED_PRECONDITION (CONSOLE_ORIGIN_REQUIRED: bật mà thiếu EDR_API_GATEWAY_ORIGIN),
  // PERMISSION_DENIED, UNAVAILABLE.
  rpc SaveSmtpConfig(SaveSmtpConfigRequest) returns (SaveSmtpConfigResponse);
  // TestSmtp gửi một thư thử bằng cấu hình đã lưu. Máy chủ từ chối vẫn trả OK kèm error_code.
  // Lỗi: INVALID_ARGUMENT (địa chỉ), FAILED_PRECONDITION (SMTP_NOT_CONFIGURED), PERMISSION_DENIED, UNAVAILABLE.
  rpc TestSmtp(TestSmtpRequest) returns (TestSmtpResponse);
  // SearchEmailHistory trả một trang lịch sử, mới trước. Lỗi: INVALID_ARGUMENT (recipient, rule_id, result,
  // page_size, page_token), PERMISSION_DENIED, UNAVAILABLE.
  rpc SearchEmailHistory(SearchEmailHistoryRequest) returns (SearchEmailHistoryResponse);
  // GetEmailHistoryItem trả một dòng kèm các cảnh báo của nó. Lỗi: INVALID_ARGUMENT (page_token),
  // NOT_FOUND (EMAIL_HISTORY_NOT_FOUND), PERMISSION_DENIED, UNAVAILABLE.
  rpc GetEmailHistoryItem(GetEmailHistoryItemRequest) returns (GetEmailHistoryItemResponse);
  // GetEmailRuleHealth trả tình trạng gửi theo quy tắc cho trang Quy tắc email. Lỗi: PERMISSION_DENIED, UNAVAILABLE.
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
  EMAIL_RESULT_REMOVED = 7; // Bỏ vì người nhận đã bị gỡ khỏi quy tắc.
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
  uint32 page_size = 6; // 1–100, tính trên dòng đã kết thúc.
  string page_token = 7; // Rỗng ở trang đầu.
}

message EmailHistoryEntry {
  int64 entry_id = 1; // Mã dòng: item_id nhỏ nhất của nhóm.
  google.protobuf.Timestamp created_at = 2; // Mục cũ nhất của dòng được lưu lúc nào.
  string rule_id = 3; // Quy tắc.
  string rule_name = 4; // Tên lúc tạo.
  string recipient = 5; // Người nhận.
  uint32 alert_count = 6; // Số cảnh báo; 0 ở thư báo.
  EmailResult result = 7; // Kết quả.
  bool notice = 8; // Thư báo nhóm không còn.
  string error_code = 9; // Lý do, khi có; dòng đang chờ mang lỗi của lượt gần nhất.
  optional google.protobuf.Timestamp finished_at = 10; // Vắng khi đang chờ.
  uint32 top_severity = 11; // Mức cao nhất; 0 ở thư báo.
}

message SearchEmailHistoryResponse {
  repeated EmailHistoryEntry entries = 1; // Trang đầu: dòng đang chờ, rồi dòng đã kết thúc; mới trước.
  string next_page_token = 2; // Rỗng: hết.
  bool waiting_truncated = 3; // true: còn dòng đang chờ ngoài 500 dòng đã trả.
}

message GetEmailHistoryItemRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log.
  int64 entry_id = 3; // Dòng cần xem.
  string page_token = 4; // Trang cảnh báo, 100 một trang.
}

message EmailHistoryAlert {
  bytes alert_id = 1; // Để dựng liên kết; rỗng ở thư báo.
  string detection_name = 2; // Tên luật.
  uint32 severity_id = 3; // Mức.
  repeated string hostnames = 4; // Máy.
  bool closed = 5; // Đã đóng.
  google.protobuf.Timestamp matched_at = 6; // Lúc khớp.
  uint32 unknown_attempts = 7; // Số lượt không rõ đã tới chưa.
  string error_code = 8; // Lý do không gửi của mục này.
  string notice_group = 9; // Tên nhóm không còn, ở thư báo.
}

message GetEmailHistoryItemResponse {
  EmailHistoryEntry entry = 1; // Dòng.
  repeated EmailHistoryAlert alerts = 2; // Một trang cảnh báo.
  string next_page_token = 3; // Rỗng: hết.
  uint32 smtp_code = 4; // Mã của máy chủ khi có.
  uint32 attempts = 5; // Dòng đang chờ: số lượt hỏng liền nhau.
}

message GetEmailRuleHealthRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log.
}

message EmailRuleHealth {
  string rule_id = 1; // Quy tắc.
  uint32 waiting = 2; // Thư đang chờ.
  uint32 failed_24h = 3; // Thư không gửi được.
  uint32 rejected_recipients_24h = 4; // Địa chỉ bị từ chối.
  optional google.protobuf.Timestamp last_sent_at = 5; // Lần gửi được gần nhất.
}

message GetEmailRuleHealthResponse {
  repeated EmailRuleHealth rules = 1; // Quy tắc có hoạt động trong 30 ngày.
}
```

Câu cho đối soát và trang:

```sql
-- name: missing_keys
-- $1, $2, $3: mảng song song (rule_id, alert_id, matched_at). Khoá được coi là có khi còn mục holds, hay có mục của
-- đúng lần khớp đó. Cùng điều kiện với insert_matches, nên khoá đã giao lại một lần thì không bị báo thiếu nữa.
SELECT k.rule_id, k.alert_id, k.matched_at
FROM unnest($1::uuid[], $2::bytea[], $3::timestamptz[]) AS k (rule_id, alert_id, matched_at)
WHERE NOT EXISTS (SELECT FROM email_item i WHERE i.rule_id = k.rule_id AND i.subject_id = k.alert_id
  AND (i.holds OR i.matched_at = k.matched_at));
```

```sql
-- name: waiting_overview
-- Cho GetOverview: số THƯ đang chờ (cặp còn mục pending) và mục cũ nhất.
SELECT count(DISTINCT (rule_id, address, notice_group IS NOT NULL)) AS waiting_emails, min(created_at) AS oldest_waiting_at
FROM email_item WHERE state = 'pending';
```

```sql
-- name: failed_24h
-- Cho GetOverview. $1: bây giờ trừ 24 giờ. Đếm THƯ, đúng như dòng lịch sử, không đếm cảnh báo.
SELECT count(*) FROM (SELECT FROM email_item WHERE state = 'failed' AND finished_at >= $1
  GROUP BY finished_at, send_id, rule_id, address, notice_group IS NOT NULL) AS f;
```

```sql
-- name: rule_health
-- Cho GetEmailRuleHealth. $1: bây giờ trừ 24 giờ. waiting và failed_24h đếm THƯ. Quy tắc không còn dòng nào (quá 30
-- ngày) thì không có trong kết quả.
SELECT rule_id,
  count(DISTINCT (address, notice_group IS NOT NULL)) FILTER (WHERE state = 'pending') AS waiting,
  count(DISTINCT (finished_at, send_id, address, notice_group IS NOT NULL))
    FILTER (WHERE state = 'failed' AND finished_at >= $1) AS failed_24h,
  count(DISTINCT address) FILTER (WHERE error_code = 'RECIPIENT_REJECTED' AND finished_at >= $1) AS rejected_recipients_24h,
  max(finished_at) FILTER (WHERE state = 'sent') AS last_sent_at
FROM email_item GROUP BY rule_id;
```

### 25.3 REST

| Tuyến | RPC | Quyền |
| --- | --- | --- |
| `GET /api/v1/integrations` (thêm khoá `smtp`) | `GetOverview` | `integrations.read` |
| `GET`, `PUT /api/v1/integrations/smtp` | `GetSmtpConfig`, `SaveSmtpConfig` | `integrations.write` |
| `POST /api/v1/integrations/smtp/test` | `TestSmtp` | `integrations.write` |
| `POST /api/v1/email-history/search` | `SearchEmailHistory` | `email_rules.write` |
| `GET /api/v1/email-history/{entry_id}` | `GetEmailHistoryItem` | `email_rules.write` |
| `GET /api/v1/email-history/rule-health` | `GetEmailRuleHealth` | `email_rules.write` |

Tìm lịch sử dùng `POST` để địa chỉ người nhận không nằm trong URL và log truy cập; thân gồm `recipient`, `rule_id`, `result`, `page_size`, `page_token`, đều bỏ trống được. `PUT` SMTP đặt trần thân 128 KiB; mật khẩu đọc thẳng thành `[]byte` như khoá của SIEM. Các mã lỗi chung như mục 9.2.

Lịch sử có hai phần. Trang đầu kèm mọi dòng đang chờ (tối đa 500), rồi 50 dòng đã kết thúc; trang sau chỉ có dòng đã kết thúc, phân trang theo khoá `(finished_at, send_id, rule_id, address, loại thư)`, với loại thư là `notice_group IS NOT NULL`. Mã trang là khoá đó ở dạng JSON mã base64url; mã trang của một dòng là số `item_id` cuối trang. Lọc theo kết quả: "đang chờ" chỉ chạy `search_waiting`, kết quả khác chỉ chạy `search_history`, không lọc thì cả hai.

```sql
-- name: search_waiting
-- $1: địa chỉ (rỗng: mọi); $2: quy tắc (NULL: mọi); $3: 501, dòng thừa đặt waiting_truncated.
SELECT min(i.item_id) AS entry_id, i.rule_id, i.address, p.notice, min(i.rule_name) AS rule_name,
  min(i.created_at) AS created_at, count(*) FILTER (WHERE NOT p.notice) AS alert_count,
  max(i.severity_id) AS top_severity, min(p.error_code) AS error_code
FROM email_item i
JOIN email_pair p ON p.rule_id = i.rule_id AND p.address = i.address AND p.notice = (i.notice_group IS NOT NULL)
WHERE i.state = 'pending' AND ($1::text = '' OR i.address = $1) AND ($2::uuid IS NULL OR i.rule_id = $2)
GROUP BY i.rule_id, i.address, p.notice
ORDER BY min(i.created_at) DESC, min(i.item_id) DESC
LIMIT $3;
```

```sql
-- name: search_history
-- $1–$5: khoá dòng cuối trang trước (NULL ở trang đầu); $6: địa chỉ (rỗng: mọi); $7: quy tắc (NULL: mọi);
-- $8: kết quả (rỗng: mọi); $9: cỡ trang cộng 1.
SELECT min(item_id) AS entry_id, rule_id, address, notice_group IS NOT NULL AS notice, min(rule_name) AS rule_name,
  min(created_at) AS created_at, finished_at, send_id,
  count(*) FILTER (WHERE notice_group IS NULL) AS alert_count, max(severity_id) AS top_severity,
  min(state) AS state, min(error_code) AS error_code,
  bool_or(possibly_duplicate OR unknown_count > 0) AS possibly_duplicate
FROM email_item
WHERE state <> 'pending'
  AND ($1::timestamptz IS NULL
    OR (finished_at, send_id, rule_id, address, notice_group IS NOT NULL) < ($1, $2::uuid, $3::uuid, $4::text, $5::boolean))
  AND ($6::text = '' OR address = $6)
  AND ($7::uuid IS NULL OR rule_id = $7)
GROUP BY finished_at, send_id, rule_id, address, notice_group IS NOT NULL
HAVING CASE $8::text
    WHEN '' THEN true
    WHEN 'sent' THEN bool_and(state = 'sent') AND NOT bool_or(possibly_duplicate OR unknown_count > 0)
    WHEN 'possibly_duplicate' THEN bool_and(state = 'sent') AND bool_or(possibly_duplicate OR unknown_count > 0)
    ELSE bool_or(state = $8) -- failed, too_old, closed, removed.
  END
ORDER BY finished_at DESC, send_id DESC, rule_id DESC, address DESC, (notice_group IS NOT NULL) DESC
LIMIT $9;
```

`GetEmailHistoryItem` đọc mục `entry_id` rồi trả mọi mục cùng nhóm với nó: cùng (`finished_at`, `send_id`, `rule_id`, `address`, loại thư), hay với mục đang chờ là mọi mục `pending` cùng cặp; 100 mục một trang theo `item_id`. Mục đã đổi trạng thái từ lúc liệt kê thì mở nhóm hiện tại của nó. `GetEmailRuleHealth` dùng câu `rule_health` ở mục 25.2.

## 26. Email: quyền, kiểm toán và trang

| Quyền | Vai trò | Gồm |
| --- | --- | --- |
| `integrations.read` | Cả ba | Tình trạng gửi email, không có địa chỉ |
| `integrations.write` | Administrator | Cấu hình SMTP, thư thử |
| `email_rules.write` | Administrator | Quy tắc, lịch sử gửi, tình trạng theo quy tắc |

Cấu hình SMTP, lịch sử và tình trạng theo quy tắc (`GetEmailRuleHealth`) còn đòi `actor.all_groups` (Đ30); service tự kiểm, không chỉ dựa vào API Gateway.

| Hành động kiểm toán | `details` (không bao giờ có mật khẩu) | Ghi cùng giao dịch với |
| --- | --- | --- |
| `integration.smtp.save` | Trường đã đổi, host, port, tls_mode, from_address, username, CA (sha256), enabled; bị từ chối: `reason_code` | Cấu hình; lời bị từ chối ghi giao dịch riêng |
| `integration.smtp.test` | Địa chỉ thử, host, port | Giao dịch riêng **trước** khi nối |
| `integration.smtp.test_result` | `accepted`, `error_code` | Sau khi gửi, `context.WithoutCancel` |

Xem lịch sử không ghi kiểm toán, như xem cảnh báo. Lời đọc bị Integration Service từ chối vì người gọi bị giới hạn nhóm thì ghi `integration.email_history.search`, `.get` hay `.rule_health` (`object_type` `email_history`, `outcome` failure, `reason_code` `forbidden`); lời bị từ chối theo vai trò do Identity & Access ghi. Mọi lời từ chối quyền mang lý do `FORBIDDEN`, để API Gateway trả 403.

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

**Trang Lịch sử email** (`/email-history`, trong `adminRoutes`): bảng gồm giờ, quy tắc, người nhận, số cảnh báo, mức cao nhất, kết quả; lọc theo người nhận (địa chỉ đầy đủ), quy tắc và kết quả; "Tải thêm". Một dòng là một thư tới một người. Mở một dòng thấy danh sách cảnh báo có liên kết, lý do không gửi và số lượt không rõ. Dùng được bằng bàn phím. Trống: "Chưa có email nào trong 30 ngày". Bộ lọc không lên URL, để địa chỉ người nhận không nằm trong lịch sử trình duyệt. Trang mở từ trang Tích hợp và trang Quy tắc email.

## 27. Email: hành vi khi lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy |
| --- | --- | --- |
| Máy chủ email ngừng hay không nối được | Mục dồn lại; mỗi cặp thử giãn tới 60 giây, mỗi lượt mang hết, tối đa 24 giờ | "Không gửi được"; sau 15 phút có cảnh báo hệ thống; chạy lại thì mỗi người một thư gộp cho mỗi quy tắc |
| Máy chủ treo, không trả lời | Trước dấu chấm: phiên bị cắt sau 2 phút. Sau dấu chấm: chờ 10 phút, tính một lượt không rõ. SIEM không ảnh hưởng | Như trên |
| Máy chủ nhận hết nội dung rồi treo ở cả bốn worker | Không thư nào khác đi được tới 10 phút, kể cả cảnh báo Nghiêm trọng: Q40 không giữ trong lúc này (mục 31) | Sau 15 phút không thư nào đi được thì có cảnh báo |
| Sai mật khẩu, máy chủ từ chối địa chỉ gửi, cấm chuyển tiếp | Tạm thời, thử tới 24 giờ | Mã tương ứng; sau 15 phút có cảnh báo |
| Một người nhận bị từ chối hẳn | Những người khác vẫn nhận | Lịch sử ghi người bị từ chối |
| Một người nhận lỗi tạm (`5.7.x`, hộp thư đầy) | Chỉ cặp của người đó chờ; người khác không bị ảnh hưởng | Người đó có dòng đang chờ; quá 24 giờ "không gửi được" |
| Máy chủ nhận thư rồi đứt | Gửi lại, tối đa 3 lượt cho mỗi mục (Đ34) | "Có thể gửi trùng"; lượt thứ ba vẫn không rõ thì "không gửi được", `DELIVERY_UNKNOWN` |
| PostgreSQL của Integration Service ngừng | Không nhận, không giành, không ghi dấu chấm; kết quả đang giữ được ghi khi kho trở lại | Trang báo không lấy được tình trạng. Cảnh báo tới từ Alert Management sau 15 phút ([06.19 mục 21.3](19-alert-management.md#213-cảnh-báo-hệ-thống-của-alert-management)) |
| Kho từ chối vĩnh viễn việc ghi một cặp | Cặp đó nghỉ 5 phút một lần, cặp khác đi tiếp; mục không đi quá 3 lần | Dòng chờ ghi `STORE_REJECTED`; sau 15 phút có cảnh báo |
| Integration Service ngừng | Dòng khớp chờ ở Alert Management; mục đang chờ nằm trong database | Như trên |
| Alert Management ngừng | Mục đã nhận vẫn gửi đúng hạn | |
| Redpanda ngừng | Email chạy bình thường; cảnh báo hệ thống của nó chờ trong `alert_outbox` | Cảnh báo SMTP tới sau khi Redpanda chạy lại |
| Mất tệp khoá | Không giành gì | "Phải nhập lại mật khẩu"; sau 15 phút có cảnh báo |
| Mạng EDR chưa nhận ra | Không nối ra ngoài | `POLICY_UNREADY` |
| Đồng hồ máy chủ nhảy tới hơn 24 giờ | Mục chờ bị coi là quá hạn, có dòng lịch sử cho từng thư | "Không gửi được" |

Khoá dòng và khoá gửi được PostgreSQL nhả khi kết nối đứt. Triển khai một máy thì PostgreSQL và service cùng mất điện. Khi tách máy, máy của service mất điện thì PostgreSQL chỉ nhả khoá lúc TCP keepalive của nó phát hiện (mặc định Linux hơn 2 giờ); trong lúc đó bản khác không gửi được, và sau 15 phút có cảnh báo vì mục đến hạn chưa ai thử (mục 24). Đặt `tcp_keepalives_idle` là việc của hướng dẫn triển khai.

Đồng hồ bị chỉnh lùi không làm mục nằm chờ: hạn quá xa được gửi ngay, mốc hỏng ở tương lai kéo về bây giờ, trần gửi ngay bỏ qua lượt ghi ở tương lai. Hạn 24 giờ tính bằng tuổi mà Alert Management đo rồi cộng vào đồng hồ của Integration Service, nên hai máy lệch giờ không làm mục hết hạn sớm hay muộn.

## 28. Email: cấu hình, số đo, triển khai

| Biến | Mặc định | Ghi chú |
| --- | --- | --- |
| `EDR_INTEGRATION_SERVICE_TIMEZONE` | `Asia/Ho_Chi_Minh` | Tên múi giờ IANA cho giờ trong thư; sai thì không khởi động. Nhúng `time/tzdata` |
| `EDR_API_GATEWAY_ORIGIN` | đã có | Nay còn dựng liên kết, `EHLO` và `Message-ID`. Compose đã đòi biến này; rỗng thì không cho bật SMTP (`CONSOLE_ORIGIN_REQUIRED`) |

Là hằng trong mã: bốn worker (một ưu tiên cặp đang thử lại), hỏi việc mỗi 1 giây, 2 phút trước dấu chấm và 10 phút sau, 3 lượt không rõ, giãn 10–60 giây, nghỉ 5 phút khi kho từ chối, hỏi khoá gửi mỗi 5 giây, nhả lượt bỏ dở mỗi 10 giây (lượt trên 30 giây), 10 thư gửi ngay mỗi 10 phút cho mỗi (quy tắc, người nhận), liệt kê 100, 24 giờ, 30 ngày, thăm dò 5 phút, theo dõi và quét hạn 10 giây, ngưỡng 15 phút, khoẻ lại 5 phút, số liệu cũ 1 phút. Hạn dừng: thôi giành, chờ lượt đang gửi trong phần drain của `EDR_SHUTDOWN_TIMEOUT` (ba phần tư cho việc gửi, một phần tư cho việc ghi kết quả); hết hạn thì đóng kết nối, lần sau theo bảng 22.4. Lần ghi kết quả có hạn 5 giây khi phiên gửi còn sống; phiên bị huỷ thì chỉ còn một phần tư phần drain.

Số đo: `edr_integration_email_total{result}` (lượt gửi), `edr_integration_email_items_total{state}` (mục kết thúc), `edr_integration_email_waiting`, `edr_integration_email_oldest_waiting_seconds`, `edr_integration_email_sender_restarts_total` (mất khoá gửi), `edr_integration_email_store_rejected_total`, `edr_integration_email_unrecorded_total` (bỏ kết quả sau 15 lần ghi), histogram `edr_integration_email_latency_seconds` (mỗi mục được gửi một lần: từ `topic_at`, giờ broker nhận bản tin, tới lúc máy chủ thư nhận; âm do lệch đồng hồ thì ghi 0; mục không qua topic không tính).

**Lab.** Hai máy chủ thư giả chỉ ở mạng `external`, đều đòi đăng nhập: `mail.lab:587` bắt STARTTLS, `smtps.lab:465` TLS ngay. Cả hai là Mailpit ghim digest; `scripts/lab-env.sh` sinh chứng chỉ và tài khoản vào `deploy/compose/mail-tls/`. `test/integration/integrationservice/smtp_mailpit_test.go` chạy đúng image và các cờ đó rồi gửi thư thử qua. Trên lab, test đọc thư qua API cổng 8025 từ trong mạng `external`.

**Nâng cấp và đường lùi**: thứ tự ở [06.19 mục 25](19-alert-management.md#25-email-cấu-hình-số-đo-triển-khai). Integration Service mới nhận thêm chứng chỉ client `alert-management`, chính sách mTLS theo từng RPC. Lùi Integration Service: mục chờ nằm lại trong database, gửi khi nâng lại nếu còn trong hạn; dòng khớp mới chờ ở Alert Management. Không chạy `goose down`.

## 29. Email: kiểm thử

Seam: biên Integration Service. Một đầu là `DeliverEmailMatches`; đầu kia là máy chủ SMTP do test điều khiển (STARTTLS và TLS ngay; trả mã bất kỳ theo bước; treo; đứt ở từng điểm). PostgreSQL thật, đồng hồ tiêm.

| Seam | Kịch bản | Dấu hiệu đúng | Phủ |
| --- | --- | --- | --- |
| unit | Dựng thư từ mục có IP, mã băm, ký tự đảo chiều, xuống dòng trong tên Máy, luật, nhóm, quy tắc; `203.0.113.9:443`, URL, `[2001:db8::1]:443`, `CORP\\an`, `/home/an/x/y`, `std::string`, `22:40:00` | Giá trị nhạy cảm bị ẩn, hai chuỗi cuối còn nguyên; một `Subject`; liên kết đúng | Q9, mục 23 |
| unit, fuzz | Tên bất kỳ | Không thêm được tiêu đề thư; UTF-8 hợp lệ | mục 23 |
| 2 | Máy chủ không nêu STARTTLS; chèn dữ liệu trước bắt tay; CA sai; chỉ có cơ chế lạ | Đúng mã; máy chủ không nhận mật khẩu hay nội dung | Đ20 |
| 2 | Địa chỉ bị chặn; đổi host mà giữ mật khẩu | Không kết nối; `SECRET_REQUIRED` | Đ1 |
| 2 | Chưa khai, khai nhưng tắt, rồi bật sau 20 phút và sau 25 giờ | Chờ; một cảnh báo; bật thì một thư mỗi người mỗi quy tắc; quá hạn `EXPIRED` | Đ21, Q21 |
| 2 | 200 Nghiêm trọng tới lần lượt trong một phút, hai quy tắc | Mỗi người đúng 10 thư gửi ngay của mỗi quy tắc, rồi một thư gom đủ phần còn lại: liệt kê 100, đếm số còn lại | Đ22, Đ23, Q7 |
| 2 | 12 Nghiêm trọng trong cùng một lần nhận | Một thư mang cả 12, tốn một lượt của trần | Đ22 |
| 2 | 40 Nghiêm trọng khi một trong hai người nhận trả `450`; sau đó người đó nhận được | Người kia: không quá 10 thư gửi ngay và một thư gom. Người lỗi: tốn một lượt của trần rồi thử giãn; nhận được thì một thư 40 cảnh báo | Đ22, Đ24 |
| 2 | Máy chủ ngừng 23 giờ; 25 giờ | Một thư gộp mỗi người mỗi quy tắc; phần quá hạn `EXPIRED` | Đ24, Q21 |
| 2 | Cảnh báo đóng giữa cửa sổ; đóng hết; thư gửi ngay chưa thử rồi đóng | Bỏ có dòng `closed`; thư rỗng không gửi; thư gửi ngay vẫn đi | Q36, Đ27 |
| 2 | Tăng lên Nghiêm trọng khi đang chờ gom, rồi cập nhật lại cùng mức | Gửi ngay đúng một thư, tốn một lượt của trần | Đ19 |
| 2 | `RCPT` trả 550, 450, 5.7.1 cho ba người; sau dấu chấm trả 5.7.1; lệnh `DATA` trả 554 | 550 bỏ hẳn; hai mã `5.7.x` thử tiếp; 554 trước nội dung thử tiếp | Đ31 |
| 2 | Đứt ở từng điểm của bảng 22.4; giết tiến trình ở 5–9 | Đúng cột "Sau khi chạy lại"; chỉ 7, 8, 10, 16 và 18 có thể trùng | Q40 |
| 2 | Trả lời sau dấu chấm sau 5 phút; luôn sau 11 phút | Ca đầu một bản, `sent`. Ca sau đúng 3 bản rồi `DELIVERY_UNKNOWN`, có cảnh báo hệ thống | Đ34 |
| 2 | Kho ngừng ngay sau khi máy chủ trả 250, chạy lại sau 30 giây, khoá gửi còn | Kết quả được ghi, không bản thứ hai, không cặp nào kẹt `send_id` | Đ36 |
| 2 | Trigger làm câu ghi **mục** của một cặp lỗi `23514`: ở `mark_committing`; chỉ ở lúc đóng mục | Ca đầu không thư nào đi; ca sau đúng 3 bản rồi thôi. Cặp khác vẫn đi; 15 phút có cảnh báo; không vòng lặp liên tục; mục chưa qua dấu chấm không chặn cảnh báo sinh lại | Đ36 |
| 2 | Thư báo đang thử lại, rồi cảnh báo mới cùng quy tắc và người nhận | Hai thư riêng; thư báo không mang cảnh báo nào; lịch sử không ghi "đã gửi" cho cảnh báo chưa đi | Đ15 |
| 2 | Gỡ người nhận khi mục đang chờ lần đầu, khi đang thử lại; gỡ rồi thêm lại; thêm người mới | Người bị gỡ không nhận, lịch sử ghi đã gỡ; người mới nhận phần đang chờ | Đ25 |
| 2 | Giao lại cùng lô; lô đến ngược thứ tự | Không thêm mục; mức không lùi | Đ14 |
| 2 | Cảnh báo đã có mục `too_old`, giao lại với tuổi mới; mục `EXPIRED` chưa tới ai; mục đã gửi | Hai ca đầu xếp chờ; ca ba bị bỏ qua | Đ33 |
| 2 | Hai yêu cầu với hai ảnh quy tắc chạy chồng; rồi khôi phục Alert Management về bản cũ | Ảnh tới sau thắng; ảnh kế tiếp ghi đè, không bộ đếm nào chặn | Đ32 |
| 2 | 200 cảnh báo, mỗi quy tắc 20 người nhận, mọi chuỗi ở trần | Một giao dịch xong dưới 10 giây | 22.1 |
| 2 | Dữ liệu làm câu chèn lỗi `23`; kho ngừng; tên dài và có ký tự điều khiển | `INTERNAL` và không ghi gì; `UNAVAILABLE`; cả lô được nhận với chuỗi đã cắt | 22.1 |
| 2 | Hai bản cùng chạy, bản giữ khoá mất kết nối giữa lúc gửi | Lượt cũ không ghi được dấu chấm hay kết quả; nhiều nhất một thư trùng | 22.2 |
| 2 | Mọi người nhận bị từ chối, không có thư khác | Sau 15 phút một cảnh báo; thăm dò tốt xoá dấu | Đ26 |
| 2 | SMTP hỏng 14 rồi 16 phút, không có thư chờ | 14: không báo; 16: một cảnh báo, nhờ thăm dò | Q19 |
| 2 | Máy chủ thư treo trong khi SIEM đang gửi | Độ trễ dòng SIEM không đổi | ticket 16 |
| 2 | Khôi phục PostgreSQL về bản cũ, chạy `mark_restored`, đối soát | Không thiếu; thư lặp ghi "có thể trùng" | Đ28 |
| 2 | Lịch sử 30 và 31 ngày; phân trang khi có dòng mới; tìm theo người nhận, quy tắc, kết quả | Dọn đúng; trang không lặp, không sót | Đ27, ticket 17 |
| 2 | Bản tin vào topic thật, máy chủ thư nhận sau 5 giây; đồng hồ lệch âm | Histogram khoảng 5 giây tính từ `topic_at`; âm thì 0 | ticket 13 |
| 2 | Múi giờ; biến sai | Giờ đúng múi; không khởi động | Đ29 |
| 2 | Đồng hồ tiêm lùi 1 giờ khi có mục chờ, đang lỗi đường và đã hết trần | Thư vẫn đi; cảnh báo vẫn báo đúng hạn; trần không kẹt | mục 27 |
| 2 | Kho lỗi tạm giữa `claim_pair` và `mark_committing`, service chạy tiếp | Trong 40 giây cặp được nhả và thư đi; không cặp nào kẹt `send_id` | 22.2 |
| 2 | Trigger ở `mark_committing` khi luồng `DATA` đang mở | Máy chủ không nhận được thư nào | 22.2 |
| 2 | Một mục làm câu quét hạn lỗi `23514` | Cặp khác vẫn hết hạn; số đo tăng | 22.5 |
| 2 | Khôi phục PostgreSQL khi cặp còn mục đóng của lần khớp cũ và mất lần khớp mới | Đối soát giao lại lần khớp mới | Đ28 |
| 2 | Một lần lưu đổi cả nhóm và người nhận khi đang có mục chờ: sang nhóm khác; sang "Mọi nhóm" | Người mới không nhận mục của nhóm cũ; sang "Mọi nhóm" thì nhận | Đ25 |
| 2 | Cặp đang thử lại, lưu cấu hình SMTP, rồi luồng gửi ngừng trong khi thăm dò vẫn tốt | Sau 16 phút có cảnh báo "Không gửi được email" | mục 24 |
| 2 | Cặp đang hỏng có mục mang `created_at` muộn hơn lần nhận kế (đồng hồ lùi, hay bản khác nhanh giờ) | Giữ số lượt hỏng và giờ thử lại | 22.1 |
| 2 | Tập lượt đang giữ và tập cặp đang nghỉ đều là slice nil | Lượt bỏ dở được nhả; cặp được chọn | 22.2 |
| 2 | Đồng hồ lùi 5 phút khi có lượt bỏ dở | Được nhả trong vòng 10 giây, không chờ hết 5 phút | 22.2 |
| 2 | Cặp đã hỏng, mục đóng hết, rồi cảnh báo mới | Cảnh báo mới theo cửa sổ gom và trần như cặp chưa hỏng | 22.1 |
| 2 | Tắt SMTP một giờ khi có mục chờ rồi bật; lưu cấu hình đúng sau một đợt hỏng | Không cảnh báo mới ngay sau khi bật hay lưu | mục 24 |
| 2 | Read-only, SOC Analyst, Administrator bị giới hạn nhóm gọi mọi tuyến ghi, lịch sử và `rule-health` | 403 kèm kiểm toán; mật khẩu không có trong log, kiểm toán, phản hồi | Đ30 |
| 1 | `lab-smoke`: KT-05 gây cảnh báo Nghiêm trọng | Thư tới máy chủ giả, đúng liên kết; tìm mọi IP, tài khoản, đường dẫn, mã băm đã gieo trong thư: không có | Q9, Q40 |
| 1 | `lab-console`: khai, gửi thử, tạo quy tắc, mở liên kết khi chưa đăng nhập | Đăng nhập xong về đúng cảnh báo | ticket 13 |
| 1 | `lab-smoke`: đo độ trễ từ lúc bản tin lên topic tới lúc thư vào máy chủ giả. Test tích hợp bằng tiến trình thật: giết Alert Management rồi Integration Service giữa cửa sổ gom | p95 ≤ 60 giây cho Nghiêm trọng; không mất | Q40 |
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
| 2 | [13](../../.scratch/phase-5-siem-email-tip/issues/13-email-ngay-khi-nghiem-trong.md) | Quy tắc, `email_match`, hai RPC giao, đối soát, chứng chỉ client, mục và cặp, gửi ngay, đường về sau đăng nhập |
| 3 | [14](../../.scratch/phase-5-siem-email-tip/issues/14-quy-tac-theo-nhom-va-nguon.md) | RPC cây nhóm ở Agent Management, bản chép, xét lại, thư báo nhóm bị xoá, cảnh báo đồng bộ |
| 4 | [15](../../.scratch/phase-5-siem-email-tip/issues/15-gom-email.md) | Cửa sổ gom, trần theo (quy tắc, người nhận), liệt kê 100, lọc đã đóng, tăng mức |
| 5 | [16](../../.scratch/phase-5-siem-email-tip/issues/16-may-chu-email-hong-khong-sot.md) | Thử lại theo cặp, 24 giờ, trần 3 lượt không rõ, lỗi kho, cảnh báo hệ thống của cả hai service, sửa script khôi phục, test giết tiến trình và test lỗi kho |
| 6 | [17](../../.scratch/phase-5-siem-email-tip/issues/17-lich-su-gui-30-ngay.md) | Lịch sử từ các mục, thêm "bỏ vì cảnh báo đã đóng", "đã gỡ người nhận" và thư báo, dọn |
| 7 | [18](../../.scratch/phase-5-siem-email-tip/issues/18-nghiem-thu-dot-2.md) | Máy chủ thư giả ở lab, đo Q40, nâng cấp và lùi |

## 31. Email: việc còn mở

| # | Việc | Căn cứ | Ai quyết, khi nào |
| --- | --- | --- | --- |
| 1 | Không đọc thư trả lại: "đã gửi" chỉ nghĩa là máy chủ nhận. Đề xuất `from_address` là hộp thư có người xem | Mục 22 | Người triển khai |
| 2 | Cả Integration Service lẫn PostgreSQL của nó ngừng: chỉ còn cảnh báo trên Console, không email, không SIEM. Cần giám sát từ ngoài | Mục 27, [việc mở 6](#17-việc-còn-mở) | Người dùng, khi thêm cảnh báo Prometheus |
| 3 | Lưu cấu hình SIEM (Đợt 1) chưa đòi `all_groups`; sẽ theo cùng luật với Đ30, sửa ở nhánh khác. **Đã chốt** (tự duyệt, 28/12/2026): đã sửa, mọi cấu hình tích hợp đòi phạm vi toàn bộ nhóm (mã `40c47ac`) | Mục 10 | |
| 4 | Mailpit làm máy chủ thư giả chưa được kiểm (STARTTLS bắt buộc, đăng nhập, API đọc thư). **Đã chốt** (tự duyệt, 28/12/2026): dùng được; v1.35.1 trả 5xx cho `AUTH` và `MAIL` trước STARTTLS, nhận TLS ngay ở chế độ riêng và cho đọc thư qua API (`smtp_mailpit_test.go`) | Mục 28 | |
| 5 | Cảnh báo "Không gửi được email" gộp theo ngày: đợt hỏng thứ hai trong ngày không sinh cảnh báo mới. **Đã chốt** (tự duyệt, 28/12/2026): giữ giống cảnh báo SIEM đang chạy; người dùng chốt việc mở 12 thì đổi cả hai cùng lúc | Mục 24, [việc mở 12](#17-việc-còn-mở) | |
| 6 | Người nhận của một quy tắc thấy địa chỉ của nhau ở `To`. **Đã chốt** (tự duyệt, 28/12/2026): mỗi thư một người nhận (Đ24) | Mục 23 | |
| 7 | Tên tài khoản đứng một mình (không kèm miền, không nằm trong đường dẫn) do người đặt gõ vào tên luật, tên nhóm hay tên quy tắc lọt qua bộ lọc. **Đã chốt** (tự duyệt, 28/12/2026): giữ; không danh sách nào cho biết từ nào là tên tài khoản, và chữ đó do người có quyền đặt tên gõ | Mục 23, Q9 | |
| 8 | Máy chủ thư giới hạn tốc độ bằng 4xx thì mục dồn lại và thử giãn tới 60 giây; chưa có nút chỉnh tốc độ gửi. Mỗi người nhận một thư nên số thư bằng số người, không phải một thư cho cả nhóm | Mục 22.3 | Khi có máy chủ thư thật |
| 9 | Cảnh báo bị từ chối hẳn vẫn tính là đã có email: sửa địa chỉ sai rồi, cảnh báo đang tiếp diễn đó không được gửi lại (chỉ cảnh báo mới). **Đã chốt** (tự duyệt, 28/12/2026): giữ vậy, vì gửi lại theo mỗi bản tin sinh một dòng "không gửi được" mỗi lần | Mục 22.1, Đ33 | |
| 10 | Máy chủ nhận hết nội dung rồi không trả lời ở cả bốn worker thì không thư nào khác đi được tới 10 phút, quá mốc 60 giây của Q40 (Q40 đo ở lab với máy chủ thư có trả lời). **Đã chốt** (tự duyệt, 28/12/2026): giữ, vì chờ ngắn hơn sinh bản trùng (Đ34), thêm worker chỉ dời ngưỡng | Mục 27 | |
| 11 | Đổi nhóm của quy tắc khi đang có cảnh báo chờ. (a) Đổi sang nhóm khác, kể cả nhóm cha, rồi thay hết người nhận trong một lần lưu: mục đang chờ không sang ai, dù cảnh báo có thể vẫn trong phạm vi mới; lịch sử ghi "đã gỡ người nhận". (b) Cảnh báo còn chờ ở Alert Management (Integration Service ngừng) đi theo quy tắc hiện tại, nên người mới có thể nhận cảnh báo đã khớp theo nhóm cũ. **Đã chốt** (tự duyệt, 28/12/2026): giữ, vì chỉ Administrator toàn bộ nhóm sửa được quy tắc (Đ30) và chính người đó chọn người nhận mới | Mục 22.1, Đ25 | |

## 32. Email: kiểm tra bản nháp

Ngày 28/12/2026, sau lượt sửa theo review thứ tư. Các khối được trích thẳng từ mục 20–31.

- **Đã chạy, PostgreSQL 16.16** (container tạm không mạng, đã xoá): migration `00001` rồi DDL mục 20 bằng role migration; bằng role runtime `PREPARE` cả 37 câu SQL có tên ở mục 22, 24 và 25, rồi chạy các bước của chúng theo kịch bản, kiểm bằng assert. Đúng kỳ vọng:
  - 200 cảnh báo Nghiêm trọng tới lần lượt, hai người nhận: mỗi người đúng 10 thư gửi ngay rồi một thư gom 190. 12 cảnh báo cùng một lần nhận: một thư, một lượt của trần.
  - Một người nhận lỗi tạm khi có 40 cảnh báo: người kia nhận 10 thư và một thư gom 30; người lỗi sau đó nhận một thư 40.
  - Tăng lên Nghiêm trọng khi chờ gom rồi cập nhật lại: một thư gửi ngay. Cảnh báo đóng bị bỏ khỏi thư gom; cảnh báo Nghiêm trọng đã đóng đi sớm vẫn được gửi.
  - Cặp đã hỏng và mục đóng hết: cảnh báo mới theo cửa sổ gom. Còn mục cũ chờ thì giữ số lượt hỏng.
  - `missing_keys` và giao lại: lần khớp mới đã mất được báo thiếu dù còn mục đóng cũ; giao lại cùng lần khớp không sinh dòng thứ hai; đồng hồ lùi không chặn lần khớp mới.
  - Đổi nhóm và người nhận, một lần hay hai lần lưu: người mới không nhận mục của nhóm cũ; đổi sang "Mọi nhóm" thì nhận.
  - Nhả lượt bỏ dở: lượt mới giành được để yên; lượt đã nhả không ghi được dấu chấm; `release_pair` không đụng lượt khác.
  - Trigger làm một mục lỗi `23514`: quét chung lỗi, quét từng cặp vẫn đóng được cặp khác.
  - Tắt rồi bật, lưu cấu hình, đồng hồ lùi: không báo hỏng oan, cờ đã báo không kẹt. Cặp đang thử lại được chọn theo `next_try_at`, và được tính là hỏng khi quá giờ thử lại mà không ai thử. Các câu cho trang chạy và đếm theo thư.
  - Đồng hồ lùi không đặt lại số lượt hỏng của cặp; lùi 5 phút vẫn nhả được lượt bỏ dở. Tham số mảng là NULL (slice nil của Go) không làm `stuck_pairs` và `pick_pair` trả rỗng.
- **Đã đo** (cùng container, máy 20 lõi, dữ liệu sinh: 100 quy tắc × 20 người nhận, 200.000 mục đã kết thúc, 12.000 mục chờ, 2.000 cặp): `upsert_rules` 100 quy tắc 0,1–0,3 giây qua các lần đo; `insert_matches` 200 cảnh báo × 20 người nhận (4.000 mục, chuỗi ở trần) 0,2–0,5 giây, trong hạn 10 giây của bên gọi; `apply_updates` 200 cập nhật 13 ms; `pick_pair` 32 ms; `failing_since` 18 ms; `missing_keys` 1.000 khoá 13 ms; quét một đợt 24 ms; `waiting_overview` 50 ms; `rule_health` 0,24 giây; lịch sử 2 ms (lọc theo kết quả hiếm 0,14 giây).
- **Cỡ thông điệp** (đo ở lượt trước bằng `buf convert`; lượt này thêm `group_id` và `matched_at`, vài chục byte mỗi phần tử): 200 cảnh báo cùng 100 quy tắc, chữ 4 byte, là 4.401.604 byte, vượt trần 4 MiB của gRPC, nên lời gọi phải chia theo cỡ (3 MiB, [06.19 mục 21.1](19-alert-management.md#211-hàng-chờ-và-lời-gọi)).
- **Đã chạy, buf:** như [06.19 mục 29](19-alert-management.md#29-email-kiểm-tra-bản-nháp), gồm phần mục 25.1 ghép vào `integration_service.proto` và tệp `email.proto`.
- **Đã đọc nguồn:** RFC 5321 mục 4.5.3.2.6 nêu 10 phút chờ trả lời sau dấu chấm kết thúc (lượt trước).
- **Đã xem trong mã thư viện chuẩn Go:** `net/smtp` đọc bằng bộ đệm mới sau `StartTLS`, và dấu chấm kết thúc được ghi khi đóng luồng `DATA`; `textproto.Writer.PrintfLine` tự đóng luồng đó trước khi ghi lệnh.
- **Chưa chạy:** mã Go (chưa có), gồm khoá gửi và bốn worker, tập lượt đang giữ, việc giữ kết quả khi kho lỗi, lệnh `AUTH` tự viết, phân loại mã lỗi SMTP; hội thoại SMTP (STARTTLS, đăng nhập, mã lỗi, chờ 10 phút) với bất kỳ máy chủ nào; Mailpit; bảng 22.4 khi giết tiến trình thật; khôi phục bằng `scripts/lab-restore.sh` kèm `mark_restored`; bộ lọc nội dung thư. Về đồng thời mới chạy hai lần nhận chồng nhau (lượt trước); quét, nhận, nhả lượt và gửi chạy chồng nhau mới xét trên giấy.
- **Review độc lập:** bốn lượt, mỗi lượt một agent mới. Số lỗi mức chặn: 3, 1, 2 rồi 0. Lượt 4 thêm ba điểm nên sửa và hai điểm nhỏ, đều đã sửa, mỗi điểm một ca ở mục 29; lượt đó cũng chạy 60 giây bốn worker, một luồng nhận, quét và nhả lượt chồng nhau trên PostgreSQL 16.16: không lỗi SQL, không deadlock, không cặp nào kẹt. Chỗ sửa sau lượt 4 chỉ được người viết chạy kịch bản.

**Ticket 13 (28/12/2026).** Mã Go của việc nhận và gửi đã có. Các ca seam 2 của mục 29 cho hai việc đó chạy với PostgreSQL thật và máy chủ SMTP giả ở `test/integration/integrationservice/email_*_test.go`, gồm giết tiến trình ở dòng 5–9 của bảng 22.4 và hai bản cùng chạy; một ca đi từ bản tin ở Alert Management tới hộp thư ở `test/integration/alertmanagement/email_end_to_end_test.go`. Chưa chạy: chờ thật 5 và 11 phút sau dấu chấm (test rút `ReplyTimeout`), bài lab (seam 1), khôi phục bằng `scripts/lab-restore.sh`, lịch sử và `rule-health` (ticket 17).

**Ticket 17 (28/12/2026).** Lịch sử, `rule-health` và việc dọn đã có mã; `search_waiting`, `search_history`, `rule_health` và `purge_history` chạy trên PostgreSQL thật ở `test/integration/integrationservice/email_history_test.go` và `rest_email_history_test.go`, gồm ca dọn khi một dòng cũ đang bị khoá mà thư vẫn đi. Chưa đo lại thời gian của các câu này sau khi thêm loại thư vào khoá.

**Ticket 18 (28/12/2026).** Đã chạy trên lab Compose: `lab-smoke` (STARTTLS và TLS ngay, CA sai, sai tên máy, địa chỉ bị chặn, thư của KT-05, mật khẩu không có trong log, bus, kiểm toán, phản hồi API), `lab-console` (khai máy chủ, gửi thử, quy tắc, liên kết trong thư, lịch sử, ba vai trò) và `scripts/lab-upgrade-phase5-dot2.sh`. **Đã đo** (một máy 20 lõi đang chạy cả việc khác): 50 thư Nghiêm trọng của 10 cảnh báo ghi thẳng lên topic `alert`, từ giờ broker tới lúc hộp thư giả nhận, p50 31 ms, p95 62 ms, lớn nhất 76 ms (ngưỡng Q40: p95 ≤ 60 giây). Số này chỉ đúng khi mỗi (quy tắc, người nhận) còn trong trần 10 thư gửi ngay mỗi 10 phút; phần vượt trần chờ cửa sổ gom của quy tắc (1–5 phút), nên có thể quá 60 giây. Chưa đo dưới tải. `lab-smoke` chạy `lab-restore.sh` cho Integration Service khi hàng chờ email còn trống, nên `mark_restored` trên hàng chờ có thư chỉ được kiểm ở test tích hợp. Chờ thật 5 và 11 phút sau dấu chấm vẫn chưa chạy.

## 33. Nguồn IoC (Đợt 3): mục tiêu và ranh giới

Phần này (mục 33–48) là **bản nháp**, ticket 19. Nó thiết kế việc kéo **IoC** từ server TAXII 2.1: khai nguồn, kéo thử, bật, kéo theo giờ và theo đêm, giữ lại bản kéo đáng ngờ, tắt, xoá và cảnh báo. Đọc mẫu STIX, lược đồ danh sách, trần, thu hồi và đối chiếu lùi nằm ở [06.17 mục 16–32](17-ioc.md#16-tệp-stix-và-danh-sách-của-nguồn-đợt-3-của-phase-5-mục-tiêu-và-ranh-giới). Mục 4 (kết nối ra ngoài) và mục 8 (cảnh báo hệ thống) được dùng lại.

**Từ cần biết.** **TAXII 2.1** là giao thức HTTP để lấy tin tình báo từ một server. Server chia dữ liệu thành các **collection**; mỗi collection trả các đối tượng **STIX** (JSON). Lấy theo trang: server trả một phần cùng `more: true` khi còn, và báo giờ nó nhận đối tượng cuối cùng trong header `X-TAXII-Date-Added-Last`. **Mốc kéo** là giờ đó; lần sau chỉ xin đối tượng thêm sau mốc (`added_after`).

**Người dùng làm được:** Administrator khai một collection, kéo thử để xem nhận và bỏ gì, rồi bật; IoC mới của nguồn được canh trong khoảng một giờ và được tìm lùi 7 ngày; cả ba vai trò thấy nguồn đang khoẻ hay hỏng.

**Khó nhất:** danh sách được thay mà không ai xem trước, từ một server ngoài có thể chậm, hỏng, trả rỗng, trả quá lớn hay bị chiếm. Không lỗi nào trong số đó được âm thầm làm mất phát hiện.

**Ngoài phạm vi:** dò `taxii2/` để liệt kê collection (Administrator dán URL của collection), ghi lên server TAXII, TAXII 2.0, proxy HTTP (Q38), đăng nhập bằng chứng chỉ client (Q37 chỉ Basic, Bearer, không có).

| Nhu cầu (spec Phase 5) và điểm phải quyết | Mục |
| --- | --- |
| 38, 39: khai, kéo thử, số bỏ qua theo lý do | 39.7, 42 |
| 40, 41: IoC mới hiệu lực trong khoảng một giờ, đối chiếu lùi 7 ngày | 39.2, 39.4; [06.17 mục 22](17-ioc.md#22-đối-chiếu-lùi-khi-danh-sách-đổi-liên-tục-đ52-further-notes-f) |
| 42: IoC bị nguồn gỡ thì thôi trong ngày | 39.3 |
| 43: thu hồi không sống lại | [06.17 mục 23](17-ioc.md#23-thu-hồi-ở-danh-sách-của-nguồn-q10-đ53) |
| 44: mức độ và số ngày hiệu lực theo nguồn | 36, 42 |
| 45: nguồn trả gần rỗng thì giữ và hỏi | 39.5 |
| 46: nguồn quá lớn | 37.4; [06.17 mục 21.4](17-ioc.md#214-trần-q24-đ54) |
| 47: tắt hoặc xoá nguồn | 38.1, 39.6 |
| 48: cảnh báo nguồn hỏng quá 24 giờ | 40 |
| Further Notes (g): mốc kéo khi khôi phục PostgreSQL | 44.3 |
| Further Notes (e), (f) | [06.17 mục 19 và 22](17-ioc.md#19-nhập-tệp-stix) |

### 33.1 Đã chốt

| Q | Quyết định |
| --- | --- |
| 22 | Kéo phần mới mỗi giờ (chỉnh 15 phút–24 giờ). Mỗi đêm kéo lại toàn bộ để thấy IoC nguồn đã xoá |
| 23 | Lần kéo đêm cũng chỉ lấy phần nguồn thêm trong số ngày hiệu lực |
| 25 | Lần kéo làm mất quá nửa danh sách thì chờ Administrator xác nhận |
| 27 | Nguồn mới phải kéo thử rồi mới bật; bật thì đối chiếu lùi 7 ngày. Tắt thì IoC giữ tới hạn. Xoá nguồn thì xoá danh sách |
| 28, 29 | Bắt buộc TLS, kiểm chuỗi và tên, nạp được CA riêng. Được nối IP nội bộ; chặn loopback, link-local, mạng container của EDR, theo IP thật lúc nối |
| 37, 38 | TAXII đăng nhập Basic, token Bearer hoặc không. Không qua proxy HTTP |
| 39 | Bí mật mã hoá bằng khoá ngoài database, không lộ ra log, lỗi, kiểm toán, API |
| 13, 40 | Chỉ Administrator cấu hình; cả ba vai trò xem tình trạng. Nguồn 20.000 IoC có hiệu lực trong 5 phút |

### 33.2 Các điểm duyệt cùng LLD

Mọi điểm dưới đây đã chốt sau chín vòng review độc lập. Đ39, Đ40, Đ49–Đ54 nằm ở [06.17 mục 16.2](17-ioc.md#162-các-điểm-duyệt-cùng-lld).

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ38 | **Đã chốt (tự duyệt, 28/12/2026).** Integration Service giữ **bản chép** các đối tượng nguồn đang có; mỗi lần giao gửi **trọn** danh sách cho Detection engine (mục 39.4) | Detection engine phải giữ đối tượng STIX và nhận phần thay đổi: luật của TAXII lan sang service phát hiện, lệch một lần là lệch mãi |
| Đ41 | **Đã chốt (tự duyệt, 28/12/2026).** Không theo bất kỳ chuyển hướng HTTP nào (mục 37.1) | Phải tự kiểm địa chỉ mới và quyết có gửi mật khẩu theo không |
| Đ42 | **Đã chốt (tự duyệt, 28/12/2026).** Đổi URL thì nguồn tắt và phải kéo thử lại. Đổi máy chủ, cổng, CA, kiểu đăng nhập hay tên đăng nhập thì nhập lại bí mật. Đổi riêng bí mật hay cấu hình khác thì không (mục 38.1) | Đổi URL là đổi nguồn mà chưa ai xem nó đưa gì |
| Đ43 | **Đã chốt (tự duyệt, 28/12/2026).** Mốc kéo chỉ ghi sau khi Detection engine nhận; lần sau xin lùi 5 phút trước mốc (mục 39.2) | Ghi mốc sớm mà giao hỏng thì phải dựa vào bản chép; không lùi thì đối tượng server ghi trễ bị sót tới đêm |
| Đ44 | **Đã chốt (tự duyệt, 28/12/2026).** Trần với server TAXII ở mục 37.4; vượt trần là hỏng cả lượt, không nạp một phần | Nạp một phần thì lần kéo đêm coi phần chưa đọc là đã bị xoá |
| Đ45 | **Đã chốt (tự duyệt, 28/12/2026).** Xoá nguồn: Integration Service xoá và ghi việc phải gỡ danh sách **trước**, rồi gọi Detection engine tới khi được; Detection engine ghi dấu đã xoá; mỗi ngày gọi lại (mục 39.6) | Khôi phục một trong hai database để lại danh sách mồ côi còn được đối chiếu mà không ai xoá được |
| Đ46 | **Đã chốt (tự duyệt, 28/12/2026).** Hai luật cảnh báo hệ thống; "không kéo được" gồm cả không giao được cho Detection engine, vòng kéo đứng, kéo đêm không xong quá 48 giờ, và nguồn không còn IoC nào còn hạn (mục 40) | Kéo đêm hỏng mãi mà kéo giờ vẫn chạy thì IoC bị nguồn xoá còn mãi, không ai biết |
| Đ47 | **Đã chốt (tự duyệt, 28/12/2026).** Kéo thử đọc tối đa 10 trang, 30 giây; nói rõ khi số liệu chỉ là một phần (mục 39.7) | Kéo thử cả nguồn lớn vượt hạn trả lời của cổng HTTPS |
| Đ48 | **Đã chốt (tự duyệt, 28/12/2026).** Tối đa 20 nguồn; mỗi bản kéo tối đa 2 nguồn cùng lúc | Không có trần cho bộ nhớ và số kết nối ra |
| Đ55 | **Đã chốt (tự duyệt, 28/12/2026).** Lần kéo đầu sau khi bật hay bật lại là kéo toàn bộ. Kéo đêm lúc 01:00 theo `EDR_INTEGRATION_SERVICE_TIMEZONE`, mỗi nguồn lệch một đoạn cố định dưới 60 phút | Bật lại sau một tháng mà chỉ kéo phần mới thì phần nguồn đã xoá còn mãi tới đêm |

## 34. Nguồn IoC: ví dụ xuyên suốt

```text
09:50  quantri khai nguồn "CERT-A": https://taxii.cert-a.example/api/collections/9c1e/,
       Bearer token, CA của CERT-A, mức và hạn mặc định. Bấm Kéo thử.
09:51  "1.201 chỉ dấu, nhận 1.180 giá trị, bỏ 14 chỉ dấu (9 có thêm điều kiện, 5 đã thu hồi)."
10:00  quantri bấm Bật. Lần kéo đầu (toàn bộ, 90 ngày) giao 1.180 giá trị; danh sách "CERT-A"
       có hiệu lực lúc 10:00; việc đối chiếu lùi 7 ngày chạy.
10:01  Cảnh báo mức Cao: KT-05 đã chạy tệp có mã băm của nguồn hôm 22/12.
11:00  Kéo giờ: added_after = mốc − 5 phút. 12 giá trị mới.
02:00  Kéo đêm: server trả 3 đối tượng. Danh sách giữ nguyên, phần gỡ bị hoãn.
02:01  Cảnh báo Trung bình "Nguồn IoC có bản kéo chờ xác nhận", thực thể ioc:CERT-A.
08:00  quantri hỏi CERT-A, biết server của họ lỗi. Bấm Bỏ bản kéo.
02:00  (hôm sau) Server đã sửa, không bỏ IoC nào đang dùng: bản kéo được áp, hết giữ.
```

## 35. Thành phần và ranh giới mã

Không thêm container, topic hay kho. 04.3 mục 9.11 đã có luồng Integration Service gọi Detection engine bằng gRPC.

```text
server TAXII ◄── HTTPS ── Integration Service ── gRPC/mTLS ──► Detection engine
                            │  vòng kéo, vòng theo dõi              danh sách, đối chiếu
                            ▼
                          PostgreSQL: cấu hình, mốc, bản chép nguồn
```

| Phần | Việc |
| --- | --- |
| `internal/integrationservice/taxii` | Client HTTP: nối qua `outbound.Dialer`, đọc trang, trần, mã lỗi. Không chạm database |
| `internal/integrationservice` (tệp `ioc_source_*.go`) | RPC cấu hình, kho, vòng kéo, vòng theo dõi, gọi Detection engine |
| `internal/iocread` | Đọc đối tượng STIX (06.17 mục 18) |

Ba goroutine mới, mỗi cái có context riêng và dừng theo `EDR_SHUTDOWN_TIMEOUT`: **vòng kéo** (5 giây một lần, tối đa 2 lượt đang chạy), **vòng theo dõi** (60 giây một lần), **vòng bảo trì** (60 giây một lần cho việc gỡ danh sách chưa xong; lúc khởi động và mỗi 24 giờ thì giao lại mọi bản chép và gọi xoá lại mọi nguồn đã xoá). Không cái nào dùng chung khoá hay hàng chờ với gửi SIEM và email, và không giữ kết nối PostgreSQL trong lúc chờ server TAXII: nguồn treo không làm chậm hai phần kia. Lần giao (mục 39.4) thì có giữ một kết nối, nên tối đa 2 trong 10 kết nối của pool. Mọi giao dịch của phần này đặt `idle_in_transaction_session_timeout` (30 giây; giao dịch giao 90 giây), để máy mất điện không giữ khoá mãi.

## 36. Nguồn IoC: dữ liệu

Migration `00003_nguon_ioc.sql` của Integration Service.

```sql
-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Cấu hình một nguồn. Chỉ API của Administrator ghi.
CREATE TABLE ioc_source (
  source_id          uuid PRIMARY KEY,                                        -- Cũng là khoá của danh sách ở Detection engine.
  name               text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),    -- Tên trên trang và tên danh sách IoC.
  url                text NOT NULL CHECK (length(url) BETWEEN 10 AND 2048),   -- URL collection, https, kết thúc bằng "/".
  auth_kind          text NOT NULL CHECK (auth_kind IN ('none', 'basic', 'bearer')),
  username           text NOT NULL DEFAULT '' CHECK (length(username) <= 256),-- Chỉ với basic.
  secret_sealed      bytea,                                                   -- Mật khẩu hoặc token, AES-256-GCM (mục 37.2).
  secret_key_version text,                                                    -- Tệp khoá đã mã hoá, ví dụ "v1".
  ca_pem             text NOT NULL DEFAULT '',                                -- Rỗng: CA của hệ điều hành.
  interval_seconds   integer NOT NULL DEFAULT 3600 CHECK (interval_seconds BETWEEN 900 AND 86400),
  validity_days      integer NOT NULL DEFAULT 90 CHECK (validity_days BETWEEN 1 AND 365),
  severity_sha256    smallint NOT NULL DEFAULT 4 CHECK (severity_sha256 BETWEEN 2 AND 5),
  severity_sha1      smallint NOT NULL DEFAULT 4 CHECK (severity_sha1 BETWEEN 2 AND 5),
  severity_md5       smallint NOT NULL DEFAULT 4 CHECK (severity_md5 BETWEEN 2 AND 5),
  severity_ip        smallint NOT NULL DEFAULT 3 CHECK (severity_ip BETWEEN 2 AND 5),
  max_iocs           integer NOT NULL DEFAULT 20000 CHECK (max_iocs BETWEEN 1 AND 40000),
  enabled            boolean NOT NULL DEFAULT false,
  content_version    integer NOT NULL DEFAULT 1,  -- Tăng khi URL đổi: kéo thử cũ không còn nói về nguồn này.
  tested_version     integer,                     -- content_version của lần kéo thử thành công gần nhất.
  version            bigint NOT NULL DEFAULT 1,   -- Khoá lạc quan: hai người sửa thì người sau nhận xung đột.
  updated_at         timestamptz NOT NULL DEFAULT now(),
  CHECK ((auth_kind = 'none') = (secret_sealed IS NULL)),
  CHECK ((secret_sealed IS NULL) = (secret_key_version IS NULL)),
  -- IS NOT DISTINCT FROM: tested_version NULL phải làm điều kiện sai, không thành "không rõ" rồi lọt.
  CHECK (NOT enabled OR tested_version IS NOT DISTINCT FROM content_version)
);
CREATE UNIQUE INDEX ioc_source_name ON ioc_source (lower(name));

-- Tình trạng kéo, một dòng mỗi nguồn. Vòng kéo và vòng theo dõi ghi.
CREATE TABLE ioc_source_state (
  source_id         uuid PRIMARY KEY REFERENCES ioc_source ON DELETE CASCADE,
  enabled_at        timestamptz,                        -- Lần bật gần nhất; mốc cho cảnh báo khi chưa kéo được lần nào.
  next_pull_at      timestamptz NOT NULL DEFAULT now(), -- Đến hạn kéo phần mới.
  next_full_at      timestamptz NOT NULL DEFAULT now(), -- Đến hạn kéo toàn bộ.
  claim_id          uuid,                               -- Bản Integration Service đang kéo nguồn này.
  claimed_until     timestamptz,                        -- Quá giờ này bản khác được nhận.
  added_mark        text NOT NULL DEFAULT '' CHECK (length(added_mark) <= 64), -- X-TAXII-Date-Added-Last, nguyên văn.
  full_id           uuid,                               -- ID của lần kéo toàn bộ gần nhất đã vào bản chép.
  mirror_version    integer,                            -- content_version của lần đó: khác thì bản chép thuộc URL cũ.
  listed_values     text[] NOT NULL DEFAULT '{}',       -- Giá trị danh sách có thể đang giữ: luôn giao lại khi nguồn còn có.
  last_attempt_at   timestamptz,
  last_ok_at        timestamptz,                        -- Lần gần nhất Detection engine đã nhận.
  last_full_ok_at   timestamptz,                        -- Như trên, với lần kéo toàn bộ.
  failing_since     timestamptz,                        -- Lần hỏng đầu tiên sau lần ổn gần nhất.
  failures          integer NOT NULL DEFAULT 0,         -- Số lần hỏng liền, để giãn lần thử.
  last_error_code   text NOT NULL DEFAULT '',           -- Mã ở mục 37.5, không có nội dung server trả.
  last_error_at     timestamptz,
  indicators        integer NOT NULL DEFAULT 0,         -- Số chỉ dấu trong bản chép.
  accepted          integer NOT NULL DEFAULT 0,         -- Số giá trị chưa hết hạn đã giao.
  in_list           integer NOT NULL DEFAULT 0,         -- Số dòng chưa hết hạn của danh sách sau lần giao.
  dropped           integer NOT NULL DEFAULT 0,         -- Bị bỏ vì trần.
  bad_objects       integer NOT NULL DEFAULT 0,         -- Đối tượng hỏng: kéo toàn bộ đặt lại, kéo phần mới chỉ nâng.
  skipped           jsonb NOT NULL DEFAULT '{}',        -- Mã lý do → số.
  held_since        timestamptz,                        -- Có giá trị: đang chờ xác nhận.
  held_current      integer,                            -- Số đang được đối chiếu lúc bị giữ.
  held_removing     integer,                            -- Số sẽ mất nếu xác nhận.
  held_full_id      uuid,                               -- full_id lúc bị giữ.
  held_stale        boolean NOT NULL DEFAULT false,     -- Bản chép đã áp thêm sau lần tính held_* mà chưa giao được.
  discarded_full_id uuid,                               -- Administrator đã bỏ bản của lần kéo toàn bộ này.
  alerted_failing   boolean NOT NULL DEFAULT false,
  alerted_held      boolean NOT NULL DEFAULT false,
  CHECK ((claim_id IS NULL) = (claimed_until IS NULL)),
  CHECK ((held_since IS NULL) = (held_removing IS NULL) AND (held_since IS NULL) = (held_current IS NULL))
);

-- Bản chép: mỗi đối tượng indicator nguồn đang có, đã đọc bằng internal/iocread. Không giữ
-- chuỗi pattern hay JSON gốc.
CREATE TABLE ioc_source_object (
  source_id     uuid NOT NULL REFERENCES ioc_source ON DELETE CASCADE,
  object_id     text NOT NULL CHECK (length(object_id) BETWEEN 1 AND 100), -- id của STIX.
  modified      timestamptz NOT NULL,                  -- Phiên bản của đối tượng, giờ của nguồn.
  first_seen_at timestamptz NOT NULL DEFAULT now(),    -- Lần đầu thấy phiên bản này; chặn modified ở tương lai.
  revoked       boolean NOT NULL DEFAULT false,        -- Nguồn đã thu hồi: không góp giá trị nào.
  valid_until   timestamptz,
  vals          text[] NOT NULL DEFAULT '{}' CHECK (cardinality(vals) <= 1000), -- Giá trị đã chuẩn hoá.
  skipped       text[] NOT NULL DEFAULT '{}',          -- Một mã cho mỗi chỉ dấu hay giá trị bị bỏ.
  description   text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
  PRIMARY KEY (source_id, object_id)
);

-- Nguồn đã xoá, để gọi Detection engine gỡ danh sách (Đ45). Không xoá dòng nào.
CREATE TABLE ioc_source_deleted (
  source_id    uuid PRIMARY KEY,
  -- Giờ ghi dòng chứ không phải giờ mở giao dịch: lời xoá có thể đã đợi khoá nguồn tới 30 giây.
  deleted_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
  confirmed_at timestamptz                  -- Lần Detection engine trả lời đã gỡ; NULL: còn phải gọi.
);

REVOKE ALL ON ioc_source, ioc_source_state, ioc_source_object, ioc_source_deleted FROM PUBLIC, integration_service_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON ioc_source, ioc_source_state, ioc_source_object TO integration_service_runtime;
GRANT SELECT, INSERT ON ioc_source_deleted TO integration_service_runtime;
GRANT UPDATE (confirmed_at) ON ioc_source_deleted TO integration_service_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE ioc_source_deleted, ioc_source_object, ioc_source_state, ioc_source;
```

Dữ liệu sẵn có: bốn bảng mới, không backfill. Ai xoá: bản chép đi theo nguồn; đối tượng không còn ở lần kéo toàn bộ bị xoá (mục 39.4); `ioc_source_deleted` giữ mãi. Bản chép giữ tối đa 100.000 đối tượng và 100.000 giá trị mỗi nguồn, từ đối tượng mới nhất theo `modified`.

`alert_outbox` không đổi lược đồ: cột `connection` nhận `ioc:<tên nguồn>`.

## 37. Kết nối tới server TAXII

### 37.1 URL và TLS

- URL của collection phải là `https://`, không có tên đăng nhập, chuỗi truy vấn hay `#`; thiếu `/` cuối thì thêm.
- `http.Transport` dùng `DialTLSContext` gọi `outbound.Dialer.DialTLS` (mục 4): kiểm chính sách địa chỉ trên **IP thật lúc nối**, TLS 1.2 trở lên, kiểm chuỗi và tên bằng CA đã nạp hoặc CA hệ điều hành. `Proxy` là `nil`, nên biến `HTTP_PROXY` không có tác dụng (Q38). HTTP/1.1.
- `CheckRedirect` trả `http.ErrUseLastResponse` (Đ41): phản hồi 3xx là lỗi `TAXII_REDIRECT`. Chuyển hướng tới địa chỉ bị chặn vì vậy không bao giờ được nối, và mật khẩu không đi theo sang máy khác.
- Lúc lưu, service phân giải tên (hạn 2 giây) và từ chối `ADDRESS_BLOCKED` ở ô `url` khi **mọi** địa chỉ đều bị chặn, để người khai thấy sớm. Không phân giải được thì vẫn lưu. Chốt thật vẫn là lúc nối.

### 37.2 Đăng nhập và bí mật

`auth_kind` là `none`, `basic` (header `Authorization: Basic`) hoặc `bearer`. Mật khẩu hay token tối đa 4.096 byte và không chứa ký tự điều khiển; token chỉ gồm ký tự ASCII in được vì nằm trần trong header; tên đăng nhập không chứa `:`. Tên nguồn bỏ khoảng trắng hai đầu và theo luật tên danh sách IoC, vì nó thành tên danh sách. Bí mật mã hoá bằng `secretbox` với dữ liệu kèm (AAD):

```text
edr:integration:ioc-source:<source_id>:<auth_kind>:<host>:<port>:<sha256 của CA>:<username>
```

AAD gắn bí mật với đúng nguồn và đúng đích: chép dòng mã hoá sang nguồn khác, hay đổi máy chủ rồi dùng lại bí mật cũ, thì giải mã hỏng. Đổi một trong các phần đó mà không nhập lại bí mật thì trả `SECRET_REQUIRED` (Đ42, như Đ1). Mất tệp khoá thì nguồn hiện `SECRET_REQUIRED` tới khi nhập lại. Bản rõ được xoá khỏi bộ nhớ sau khi dựng header, ở mọi đường thoát; chuỗi header do thư viện HTTP giữ thì không xoá được, nên không bao giờ ghi vào log.

### 37.3 Yêu cầu

```text
GET {url}                       # collection còn đó và đọc được (can_read)
GET {url}objects/?match[type]=indicator&match[version]=last&match[spec_version]=2.1&limit=1000
                 &added_after=<giờ>            # mọi lượt kéo
                 [&next=<giá trị của server>]  # trang sau
Accept: application/taxii+json;version=2.1
Authorization: Basic … | Bearer …
```

- Trang kế: `more: true` có `next` thì gửi lại cùng bộ lọc kèm `next`; không có `next` thì dùng `X-TAXII-Date-Added-Last` của trang đó làm `added_after`.
- Server có thể bỏ qua bộ lọc nó không hiểu, nên client vẫn tự lọc loại; nhiều phiên bản cùng `id` trong một lượt được gom như [06.17 mục 18.2](17-ioc.md#182-đối-tượng-indicator).
- `Content-Type` phải là `application/taxii+json`; khác thì `TAXII_NOT_SUPPORTED`.

### 37.4 Trần với server xấu (Đ44, Đ48)

| Trần | Giá trị | Vượt thì |
| --- | --- | --- |
| Header của phản hồi | 64 KiB | `TAXII_NOT_SUPPORTED` |
| Một trang, sau khi giải nén gzip | 10 MiB | `TAXII_TOO_LARGE` |
| Số phần tử của một trang (10 MiB toàn `{}` là hàng triệu phần tử trong bộ nhớ) | 100.000 | `TAXII_TOO_LARGE` |
| Một yêu cầu | 60 giây | `TAXII_TIMEOUT` |
| Cả lượt kéo | 10 phút | `TAXII_TIMEOUT` |
| Số trang một lượt | 2.000 | `TAXII_PAGINATION` |
| Tổng byte một lượt | 512 MiB | `TAXII_TOO_LARGE` |
| `next` lặp lại; không `next` mà mốc không tiến; 3 trang liền không có đối tượng mới mà vẫn `more` | — | `TAXII_PAGINATION` |
| Một đối tượng lồng JSON quá 32 tầng | — | Đối tượng đó đếm `BAD_OBJECT`, lượt không hỏng. Trang được đọc theo token (`json.Decoder`) và đo độ sâu từng đối tượng trước khi giải mã: giải mã cả trang thì `encoding/json` từ chối luôn trang khi một đối tượng lồng quá 10.000 tầng. Đọc được `id` thì đối tượng vẫn tính là đã thấy, nên lượt kéo toàn bộ không gỡ bản tốt đang giữ |
| Đối tượng và giá trị giữ trong bộ nhớ | 100.000 mỗi loại, giữ `modified` mới nhất; thêm tối đa 200.000 đối tượng mà bản chép đang có hay mang giá trị danh sách đang giữ, và các giá trị đang giữ đó | Phần cũ hơn đếm vào `dropped`, lượt không hỏng |
| Giá trị giữ trong bản chép một nguồn | 100.000, từ đối tượng mới nhất theo `modified`; đối tượng không có giá trị không bị trần này cắt; giá trị danh sách đang giữ ở lại dù vượt trần | Phần cũ hơn không được giữ, đếm vào `dropped` |
| Giá trị trong một lần giao | 100.000: còn hạn, rồi giá trị danh sách đang giữ, rồi mới nhất (mục 39.4) | Phần còn lại đếm vào `dropped`, lần giao vẫn chạy |

Ba trần cuối (bộ nhớ, bản chép, lần giao) cắt trước khi tới Detection engine. Không trần nào được biến giá trị danh sách đang giữ (`listed_values`, mục 39.4) thành "nguồn đã gỡ", để vắng mặt ở bản giao chỉ còn một nghĩa ([06.17 mục 21.3](17-ioc.md#213-chốt-mất-quá-nửa-đ40)):

- Trần đối tượng của lượt đọc chừa đối tượng mà bản chép đang có và đối tượng mang giá trị đang giữ. Vì đối tượng đang có luôn được đọc, phiên bản mới của nó (kể cả thu hồi hay sửa hạn) được áp; vì đối tượng mang giá trị đang giữ luôn được đọc, nguồn phát lại giá trị bằng `id` mới không làm mất nó.
- Trần giá trị của lượt đọc chừa giá trị đang giữ: mỗi giá trị ít nhất một đối tượng mang, các đối tượng khác cũng mang cho tới khi phần lặp tới trần giá trị. Đối tượng bị cắt như vậy đã có trong bản chép thì luôn được ghi đè, kể cả khi không còn mang giá trị nào: phiên bản cũ không được ở lại thay phiên bản nguồn đã sửa.
- Trần của bản chép và của lần giao xếp giá trị đang giữ trước (mục 39.4).

Client còn coi `next` dài quá 8 KiB là `TAXII_PAGINATION`, và xoá bộ dấu "đối tượng đã gặp" khi nó quá hai lần trần đối tượng, để server trả vô số đối tượng nhỏ không làm bộ nhớ lớn mãi.

Lượt hỏng vì trần thì không áp gì: bản chép, danh sách và mốc giữ nguyên. Body đọc qua bộ đếm byte nên bom gzip bị cắt ở trần trang.

### 37.5 Mã lỗi

Mã kết nối của mục 4.3 (`DNS_FAILED`, `CONNECT_FAILED`, `TLS_*`, `ADDRESS_BLOCKED`, `POLICY_UNREADY`, `SECRET_REQUIRED`) dùng nguyên. Thêm:

| Mã | Khi | Câu trên trang |
| --- | --- | --- |
| `TAXII_AUTH_FAILED` | 401 | Sai tài khoản hoặc token |
| `TAXII_FORBIDDEN` | 403, hoặc `can_read: false` | Tài khoản không được đọc collection này |
| `TAXII_COLLECTION_NOT_FOUND` | 404 ở URL collection | Không có collection ở URL này |
| `TAXII_NOT_SUPPORTED` | 406, sai `Content-Type`, JSON không đúng khuôn | Máy chủ không nói TAXII 2.1 |
| `TAXII_REDIRECT` | 3xx | Máy chủ chuyển hướng; hãy khai đúng URL cuối |
| `TAXII_RATE_LIMITED` | 429 | Máy chủ yêu cầu giãn; thử lại theo `Retry-After`, tối đa 1 giờ |
| `TAXII_SERVER_ERROR` | 5xx, mã 4xx khác | Máy chủ báo lỗi |
| `TAXII_TOO_LARGE`, `TAXII_PAGINATION`, `TAXII_TIMEOUT` | Mục 37.4 | Máy chủ trả quá lớn, phân trang lỗi, quá chậm |
| `DETECTION_UNAVAILABLE` | Không giao được cho Detection engine | Không nạp được vào bộ phát hiện |
| `DETECTION_REJECTED` | Detection engine trả `INVALID_ARGUMENT`: lỗi phần mềm | Bộ phát hiện từ chối bản giao; xem log |
| `IOC_LIST_NAME_TAKEN`, `IOC_SOURCE_DELETED` | Detection engine từ chối | Trùng tên danh sách; nguồn đã bị xoá |
| `STORE_REJECTED` | Kho của Integration Service không ghi được trong lượt kéo | Không ghi được kết quả kéo vào kho |

Thân phản hồi lỗi của server không được ghi vào database, log hay API: nó do bên ngoài viết.

## 38. Trạng thái của nguồn và của một lượt kéo

### 38.1 Nguồn

Bốn trạng thái suy từ `enabled`, `tested_version`, `content_version`, `enabled_at`:

| Trạng thái | Nghĩa |
| --- | --- |
| Vừa khai | `tested_version` khác `content_version`, chưa bật |
| Đã kéo thử | Bằng nhau, chưa bật lần nào |
| Đang bật | `enabled` |
| Đang tắt | Đã từng bật, nay tắt |

| Từ | Sang | Ai, giao dịch nào | Ghi chú |
| --- | --- | --- | --- |
| — | Vừa khai | Administrator tạo; một giao dịch cùng kiểm toán | |
| Vừa khai | Đã kéo thử | Kéo thử thành công: `tested_version = <bản đã thử>` `WHERE content_version` còn đúng bản đó | Người khác đổi URL giữa chừng thì không có tác dụng |
| Đã kéo thử, Đang tắt | Đang bật | Administrator; đòi `tested_version = content_version` và giải mã được bí mật | Đặt `next_full_at = now()`, `enabled_at`, xoá số hỏng |
| Đang bật | Đang tắt | Administrator; khoá `FOR UPDATE` dòng `ioc_source`, đợi lượt giao đang chạy tối đa 30 giây | Xoá trạng thái chờ xác nhận và cờ cảnh báo. IoC giữ tới hạn |
| Bất kỳ | Vừa khai | Administrator đổi URL (Đ42): `content_version + 1`, `enabled = false`, `added_mark = ''` | Trang nói trước khi lưu |
| Bất kỳ | Không còn | Administrator xoá (mục 39.6) | Danh sách IoC bị xoá |

Đổi cấu hình khác thì có tác dụng ở lượt kéo kế; lưu xong đặt `next_pull_at = now()`. Lưu cấu hình chỉ có 5 giây ở API Gateway, nên chờ khoá dòng nguồn tối đa 3 giây rồi trả `SOURCE_BUSY`.

Bật nguồn đang bật hay tắt nguồn đang tắt trả bản hiện có, không đổi gì và không ghi kiểm toán.

`SECRET_REQUIRED`, chờ xác nhận và hỏng là **tình trạng kèm theo**, không phải trạng thái riêng.

### 38.2 Một lượt kéo

| Bước | Đã ghi gì | Chết ở đây thì | Danh sách và mốc |
| --- | --- | --- | --- |
| 1. Nhận việc (giao dịch ngắn) | `claim_id`, `claimed_until`, `last_attempt_at` | Hết 15 phút bản khác nhận lại | Nguyên |
| 2. Đọc các trang | Không gì; giữ trong bộ nhớ | Như trên; lượt sau đọc lại từ mốc cũ | Nguyên |
| 3. Áp vào bản chép (một giao dịch) | Đối tượng, số bỏ qua, `full_id`, `held_stale` | Trước commit: không gì. Sau commit: lượt sau đọc lại từ mốc cũ, áp lại không đổi gì | Nguyên; bản chép đi trước |
| 4. Giao cho Detection engine | Phía kia: trọn một giao dịch | Trước commit: danh sách cũ. Sau commit mà chưa ghi bước 5: lần sau giao lại, không đổi gì | Cũ hoặc mới trọn vẹn; mốc nguyên |
| 5. Ghi kết quả (một giao dịch) | `added_mark`, `last_ok_at`, số liệu, `next_*`, nhả việc | — | Mới; mốc dời |

Mọi lượt hỏng ở bước 2–4 ghi mã lỗi, `failing_since` (nếu đang trống), `failures + 1`, `next_pull_at = now() + min(5 phút × 2^(failures−1), chu kỳ)`, và nhả việc. Lượt kéo **toàn bộ** hỏng còn đặt `next_full_at = now() + 1 giờ`, để trong một giờ đó kéo phần mới vẫn chạy: một lần kéo đêm luôn hỏng không được chặn IoC mới. Server trả 429 có `Retry-After` thì `next_pull_at = now() + max(giãn dần, min(Retry-After, 1 giờ))` và `next_full_at` không sớm hơn mốc đó; `Retry-After: 0` hay một ngày đã qua vì vậy không làm gọi dồn.

Lưu cấu hình trong lúc một lượt đang chạy thì kết quả giờ hẹn của lượt đó bị bỏ: lượt hỏng chỉ nhả việc, không ghi mã lỗi hay giãn lần thử; lượt được thì ghi số liệu và mốc nhưng không dời `next_pull_at`, `next_full_at`. Lời lưu đặt `failures = 0`. Nhờ vậy cấu hình vừa sửa được thử ngay, không phải đợi hết một chu kỳ tính từ lượt của cấu hình cũ.

## 39. Lượt kéo

### 39.1 Nhận việc

```sql
-- $1 = claim mới, $2 = số giây giữ việc (900). Mỗi lần nhận một nguồn đến hạn.
UPDATE ioc_source_state AS s SET claim_id = $1, claimed_until = clock_timestamp() + make_interval(secs => $2),
  last_attempt_at = clock_timestamp()
WHERE s.source_id = (
  SELECT t.source_id FROM ioc_source_state AS t JOIN ioc_source AS c USING (source_id)
  WHERE c.enabled
    -- Không ai giữ. Hạn giữ xa hơn $2 giây nghĩa là đồng hồ PostgreSQL vừa bị chỉnh lùi.
    AND (t.claimed_until IS NULL OR NOT t.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $2))
    -- Đến hạn kéo giờ hay kéo đêm. Giờ hẹn xa hơn mọi giờ service này đặt được là đồng hồ lùi.
    -- greatest: Retry-After tới 1 giờ dài hơn chu kỳ 15 phút; lấy chu kỳ thì nguồn bị gọi dồn.
    AND (NOT t.next_pull_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => greatest(c.interval_seconds, 3600) + 300)
      OR NOT t.next_full_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(hours => 26))
  ORDER BY least(t.next_pull_at, t.next_full_at), t.source_id LIMIT 1 FOR UPDATE OF t SKIP LOCKED)
-- full_pull phải cùng điều kiện với phần chọn việc: next_full_at xa bất thường mà chỉ kéo phần
-- mới thì nó không bao giờ được đặt lại, và nguồn bị nhận liên tục.
RETURNING s.source_id, s.added_mark,
  s.added_mark = '' OR NOT s.next_full_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(hours => 26) AS full_pull;
```

Hạn giữ 15 phút dài hơn hạn lượt kéo (10 phút) cộng hạn giao (60 giây), nên một nguồn chỉ có một bản ghi tại một thời điểm. Một tiến trình bị treo lâu hơn hạn rồi mới giao thì có thể đè bản cũ hơn; lần giao kế sửa lại, trong một chu kỳ.

### 39.2 Kéo phần mới

`added_after = added_mark − 5 phút` (Đ43). Lùi để bắt đối tượng server ghi trễ; đọc lại không đổi gì. Mốc mới là `X-TAXII-Date-Added-Last` lớn nhất đã thấy; server không gửi header này thì mốc giữ nguyên. Mọi giờ của mốc là giờ của server TAXII. Ngoại lệ là chốt kiểm: chỉ nhận giá trị đọc được theo RFC 3339 và dài không quá 64 ký tự (khác thì giữ mốc cũ); giá trị muộn hơn giờ EDR quá 5 phút thì ghi giờ EDR trừ 1 giờ, để một header ghi năm 2100 không làm kéo giờ rỗng cho tới đêm. Lượt kéo toàn bộ ghi đè mốc, kể cả khi mốc lùi.

### 39.3 Kéo toàn bộ

Dùng khi `added_mark` rỗng (lần đầu, hay sau khôi phục ở mục 44.3), sau khi bật (Đ55) và mỗi đêm. `added_after = now() − validity_days − 1 giờ` (Q23; một giờ dư cho đồng hồ hai máy lệch nhau). Khác kéo phần mới ở một chỗ: đối tượng có trong bản chép mà lượt này không thấy thì **bị xoá khỏi bản chép**, rồi khỏi danh sách ở lần giao. "Thấy" gồm cả đối tượng đọc được `id` nhưng hỏng (`BAD_OBJECT`): bản tốt đang giữ được để nguyên. Đối tượng nguồn thêm trước cửa sổ đó cũng rơi theo, kể cả khi `valid_until` còn xa: xem việc còn mở 1.

Xong thì `next_full_at` là 01:00 đêm kế theo giờ `EDR_INTEGRATION_SERVICE_TIMEZONE`, cộng một đoạn cố định của nguồn dưới 60 phút, tính từ `source_id` (Đ55).

### 39.4 Áp vào bản chép và giao

Giao dịch áp bản chép khoá `FOR SHARE` dòng `ioc_source`, kiểm `enabled`, `content_version` và `claim_id` còn đúng; sai thì bỏ cả lượt. Đối tượng `BAD_OBJECT` không được ghi: bản tốt cũ, nếu có, ở lại; số đối tượng hỏng ghi vào `bad_objects`. "`id` đọc được" là `id` đạt kiểm ở [06.17 mục 18.2](17-ioc.md#182-đối-tượng-indicator) bước 1; `id` có NUL không được vào mảng đã thấy, vì PostgreSQL sẽ từ chối cả lượt.

```sql
-- $1 nguồn, $2 mảng JSON tối đa 5.000 đối tượng, id không trùng nhau. Phiên bản cũ hơn bản đang
-- giữ thì không đè. first_seen_at chỉ đổi khi phiên bản đổi.
INSERT INTO ioc_source_object AS o (source_id, object_id, modified, revoked, valid_until, vals, skipped, description)
SELECT $1, i.object_id, i.modified, i.revoked, i.valid_until, i.vals, i.skipped, i.description
FROM jsonb_to_recordset($2::jsonb)
       AS i(object_id text, modified timestamptz, revoked boolean, valid_until timestamptz,
            vals text[], skipped text[], description text, capped boolean)
-- capped: lượt đọc đã bỏ bớt giá trị của đối tượng vì trần. Không thêm mới đối tượng không còn giá trị nào.
WHERE NOT i.capped OR cardinality(i.vals) > 0
   OR EXISTS (SELECT 1 FROM ioc_source_object AS x WHERE x.source_id = $1 AND x.object_id = i.object_id)
ON CONFLICT (source_id, object_id) DO UPDATE SET
  modified = EXCLUDED.modified, revoked = EXCLUDED.revoked, valid_until = EXCLUDED.valid_until,
  vals = EXCLUDED.vals, skipped = EXCLUDED.skipped, description = EXCLUDED.description,
  first_seen_at = CASE WHEN o.modified = EXCLUDED.modified THEN o.first_seen_at ELSE now() END
-- $3 = đúng khi lượt kéo toàn bộ gặp mirror_version khác content_version: URL đã đổi, hai
-- collection dùng chung id được và bản của collection mới đè bất kể modified.
WHERE $3::boolean OR EXCLUDED.modified >= o.modified;

-- Chỉ ở lần kéo toàn bộ: bỏ đối tượng không còn thấy. $2 = mọi object_id đọc được của lượt
-- này, gồm cả đối tượng hỏng và đối tượng bị bỏ vì lồng quá sâu.
DELETE FROM ioc_source_object AS o WHERE o.source_id = $1
  AND NOT EXISTS (SELECT 1 FROM unnest($2::text[]) AS seen(id) WHERE seen.id = o.object_id);

-- Trần bản chép, từ đối tượng mới nhất: $2 = 100.000 đối tượng, $3 = 100.000 giá trị, $4 = validity_days.
-- Đối tượng không có giá trị (đã thu hồi, mẫu không nhận) không bị trần giá trị cắt. Giá trị danh sách
-- đang giữ (listed_values) cũng không: mỗi giá trị có ít nhất một đối tượng giữ (hạn muộn nhất trước), các
-- đối tượng khác cũng mang nó được giữ cho tới khi phần giữ tới trần giá trị, để một đối tượng bị thu hồi
-- ở lượt kéo giờ không lấy giá trị đi trong khi đối tượng khác vẫn phát hành. Đối tượng giữ nằm ngoài trần
-- thì ở lại nhưng chỉ mang các giá trị nó giữ. Kết quả là số bị bỏ, đếm vào dropped.
WITH listed AS (
  SELECT unnest(listed_values) AS value FROM ioc_source_state WHERE source_id = $1
), carrier AS (
  SELECT v.value, o.object_id, row_number() OVER (PARTITION BY v.value
           ORDER BY coalesce(o.valid_until, least(o.modified, o.first_seen_at) + make_interval(days => $4)) DESC,
                    o.modified DESC, o.object_id) AS nth
  FROM ioc_source_object AS o CROSS JOIN LATERAL unnest(o.vals) AS v(value) JOIN listed AS l ON l.value = v.value
  WHERE o.source_id = $1
), holder AS (
  SELECT value, object_id FROM (
    SELECT value, object_id, nth, row_number() OVER (ORDER BY nth, value, object_id) AS place FROM carrier
  ) AS c WHERE nth = 1 OR place <= $3
), kept AS (
  SELECT object_id, array_agg(value ORDER BY value) AS vals FROM holder GROUP BY object_id
), ranked AS (
  SELECT object_id, cardinality(vals) AS n, row_number() OVER w AS place, sum(cardinality(vals)) OVER w AS total
  FROM ioc_source_object WHERE source_id = $1 WINDOW w AS (ORDER BY modified DESC, object_id)
), beyond AS (
  SELECT r.object_id, r.n, k.vals AS keep FROM ranked AS r LEFT JOIN kept AS k ON k.object_id = r.object_id
  WHERE r.place > $2 OR (r.total > $3 AND r.n > 0)
), gone AS (
  DELETE FROM ioc_source_object AS o USING beyond AS b
  WHERE o.source_id = $1 AND o.object_id = b.object_id AND b.keep IS NULL
  RETURNING b.n
), narrowed AS (
  UPDATE ioc_source_object AS o SET vals = b.keep FROM beyond AS b
  WHERE o.source_id = $1 AND o.object_id = b.object_id AND b.keep IS NOT NULL AND o.vals IS DISTINCT FROM b.keep
  RETURNING b.n - cardinality(b.keep) AS n
) SELECT (SELECT coalesce(sum(greatest(n, 1)), 0) FROM gone) + (SELECT coalesce(sum(n), 0) FROM narrowed);

-- Chỉ ở lần kéo toàn bộ: nhớ bản chép thuộc content_version nào ($2).
UPDATE ioc_source_state SET mirror_version = $2 WHERE source_id = $1;

-- Cùng giao dịch: đang chờ xác nhận thì số đã hiện cho Administrator có thể không còn đúng với bản
-- chép. Lần giao ghi lại held_* đặt cờ này về sai.
UPDATE ioc_source_state SET held_stale = true WHERE source_id = $1 AND held_since IS NOT NULL;
```

Giao dịch áp bản chép và giao dịch giao đặt `SET LOCAL enable_nestloop = off`. Nguồn vừa ghi mà autovacuum chưa phân tích thì PostgreSQL tưởng nguồn chỉ có một dòng và ghép lồng: với một nguồn khác đã có thống kê, 100.000 đối tượng và 40.000 giá trị đang giữ, câu cắt và câu đọc nội dung giao đều chạy quá 150 giây trong lúc dòng nguồn bị khoá; tắt ghép lồng thì 1,2 và 0,7 giây. Role runtime không được `ANALYZE`. **Đã chốt** (tự duyệt, 29/12/2026).

Nội dung giao đọc từ bản chép, không từ lượt kéo, nên một lần giao luôn trọn:

```sql
-- $1 nguồn, $2 validity_days. Mỗi giá trị một dòng: hạn muộn nhất, phiên bản lớn nhất, mô tả của
-- phiên bản đó. least(...) chặn modified ở tương lai làm hạn dài thêm. Một đối tượng mang tới
-- 1.000 giá trị, nên trần đối tượng không chặn được số giá trị: cắt ở đây, bản còn hạn và mới
-- nhất trước. total là số giá trị trước khi cắt; phần dôi ra cộng vào `dropped`.
SELECT v.value,
       max(coalesce(o.valid_until, least(o.modified, o.first_seen_at) + make_interval(days => $2))) AS expires_at,
       max(o.modified) AS version,
       -- Như version nhưng chỉ của đối tượng còn hạn; NULL khi giá trị đã hết hạn (06.17 mục 21.1).
       max(o.modified) FILTER (WHERE coalesce(o.valid_until, least(o.modified, o.first_seen_at) + make_interval(days => $2)) > now()) AS live_version,
       (array_agg(o.description ORDER BY o.modified DESC, o.object_id))[1] AS description,
       count(*) OVER () AS total
FROM ioc_source_object AS o CROSS JOIN LATERAL unnest(o.vals) AS v(value)
LEFT JOIN (SELECT unnest(listed_values) AS value FROM ioc_source_state WHERE source_id = $1) AS l ON l.value = v.value
WHERE o.source_id = $1 AND NOT o.revoked
GROUP BY v.value
ORDER BY max(coalesce(o.valid_until, least(o.modified, o.first_seen_at) + make_interval(days => $2))) > now() DESC,
         bool_or(l.value IS NOT NULL) DESC, max(o.modified) DESC, v.value
LIMIT 100000;
```

Mỗi lần giao ghi `listed_values`, là giá trị danh sách **có thể** đang giữ. "Giá trị chọn được" là giá trị còn hạn vừa giao, theo phiên bản mới trước rồi theo giá trị (đúng thứ tự [06.17 mục 21.4](17-ioc.md#214-trần-q24-đ54) chọn), tối đa trần của nguồn.

| Lần giao | `listed_values` mới |
| --- | --- |
| Sau lượt kéo hay xác nhận, không bị giữ | Đúng giá trị chọn được |
| Sau lượt kéo hay xác nhận, bị giữ (phần gỡ giữ lại, phần thêm vẫn áp) | Mọi giá trị đang ghi, cộng giá trị chọn được; tối đa 80.000, phần cũ ở lại trước |
| Giao lại `restore_only` (chỉ thêm) | Như dòng bị giữ |

```sql
-- Dòng "bị giữ" và "giao lại". $2 = giá trị chọn được, $3 = 80.000 (gấp đôi trần danh sách).
-- Không bỏ giá trị nào chỉ vì lần giao không mang: hai loại lượt này không gỡ gì, nên nó vẫn ở danh sách.
UPDATE ioc_source_state SET listed_values =
    (listed_values || ARRAY(SELECT unnest($2::text[]) EXCEPT SELECT unnest(listed_values)))[1:$3::int]
  WHERE source_id = $1;
```

Nhờ cột này, giá trị đang ở danh sách luôn có trong bản giao kế khi nguồn còn phát hành, nên một trần không làm nguồn bị giữ oan, và giá trị nguồn thật sự gỡ vẫn vắng mặt. Một kẽ còn lại: Detection engine đã commit mà Integration Service không ghi được (chết hay mất PostgreSQL đúng lúc đó) thì cột thiếu giá trị vừa thêm cho tới lần giao kế. Chỉ có hại khi ngay lượt đó nguồn đẩy chính các giá trị mới nhất ấy ra ngoài trần 100.000, nên không thêm một lần ghi trước mỗi lần giao. **Đã chốt** (tự duyệt, 29/12/2026).

Loại suy từ giá trị (`iocread`), mức lấy theo loại từ cấu hình nguồn. Lần giao chạy trong một giao dịch của Integration Service giữ khoá `FOR SHARE` dòng `ioc_source` suốt lời gọi (hạn 60 giây; `idle_in_transaction_session_timeout` 90 giây), rồi ghi bước 5 và commit. Lấy khoá xong, giao dịch **kiểm lại** `enabled`, `content_version` và `claim_id` trước khi gọi: nguồn có thể vừa bị tắt hay đổi URL sau bước 3. Tắt, đổi cấu hình và xoá lấy khoá xung đột với `FOR SHARE` nên **đợi lần giao đang chạy xong** hoặc trả `SOURCE_BUSY`; sau khi chúng trả lời OK thì không còn gì mới của nguồn được ghi. Lượt giao lại `restore_only` là ngoại lệ: nó chỉ thêm lại thứ bản chép đã có.

Sau **mỗi** lượt kéo thành công đều giao, kể cả khi bản chép không đổi: Detection engine vừa khôi phục được nạp lại, và lần giao không đổi gì thì không tốn gì.

**Giao lại hằng ngày.** Lúc khởi động và mỗi 24 giờ (còn nguồn giao hỏng vì lỗi tạm thời, như Detection engine chưa lên, thì sau 5 phút), vòng bảo trì giao bản chép của mọi nguồn đã từng giao được, **kể cả nguồn đang tắt hay đang hỏng**: nếu chỉ giao sau lượt kéo thành công thì Detection engine khôi phục về bản cũ không lấy lại được IoC của những nguồn đó. Lượt này mang `restore_only`: Detection engine chỉ thêm giá trị thiếu và gia hạn, không gỡ, không rút hạn, và đặt cờ giữ nếu bản chép làm mất quá nửa; lượt kéo kế mới ghi `held_*` ([06.17 mục 21.2](17-ioc.md#212-kế-hoạch-ghi)), vì bản chép có thể chứa phần gỡ chưa được giao. Trước khi gọi chỉ kiểm `content_version` và `claim_id`; không đổi mốc, `last_ok_at`, `failing_since` hay `held_*`. Nhận việc bằng câu riêng:

```sql
-- Nhận một nguồn cho lượt giao lại. $1 claim, $2 số giây giữ (900 như lượt kéo, không phải hạn lời
-- gọi), $3 nguồn. Không đòi enabled; nguồn đang có lượt khác giữ thì bỏ qua, lần sau giao lại.
-- full_id NULL: chưa lượt kéo toàn bộ nào áp vào bản chép, hay vừa khôi phục (mục 44.3).
UPDATE ioc_source_state SET claim_id = $1, claimed_until = clock_timestamp() + make_interval(secs => $2)
WHERE source_id = $3 AND full_id IS NOT NULL AND (claimed_until IS NULL
  OR NOT claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $2))
RETURNING source_id;
```

Lượt giao lại và lượt xác nhận nhả việc (`claim_id`, `claimed_until` về NULL) khi xong, kể cả khi hỏng; không nhả thì nguồn bị chiếm tới 15 phút.

**Lúc service dừng.** Lời gọi TAXII và Detection engine đang chạy bị cắt. Giao dịch ghi kết quả được thêm một nửa, lần nhả việc một phần tư ngân sách dừng của vòng kéo (bằng phần drain của `EDR_SHUTDOWN_TIMEOUT`), rồi bị huỷ.

### 39.5 Bản kéo chờ xác nhận

Detection engine trả `held = true` khi lần giao bị chốt giữ (06.17 mục 21.3): lần đầu là mất quá nửa, sau đó là còn mất bất cứ giá trị nào. Integration Service ghi `held_*` (giữ `held_since` cũ nếu đang chờ, `held_stale` về sai), trừ khi `full_id` bằng `discarded_full_id`. Phần mới đã vào danh sách nên mốc vẫn dời và lượt này tính là thành công. Lần giao có `restore_only = false` (sau một lượt kéo, hay xác nhận) trả `held = false` thì xoá `held_*` và `discarded_full_id`, kể cả khi phản hồi của lần áp trước bị mất: "Bỏ" chỉ nói về đợt giữ đang có, nên đợt giữ mới trong cùng lần kéo toàn bộ vẫn hiện ra.

| Trong lúc chờ | Xảy ra |
| --- | --- |
| Kéo giờ | Vẫn chạy và giao; phần thêm có hiệu lực, không gỡ gì |
| Kéo đêm kế | Thay bản chép bằng kết quả mới. Không còn gỡ giá trị nào đang được đối chiếu thì áp và hết chờ; còn thì số được cập nhật. Không bao giờ áp bản của đêm cũ |
| Xác nhận | Administrator gửi `full_id` và số sẽ mất đã thấy. Nhận việc bằng câu dưới. `held_stale` đúng thì giao với `accept_removal_up_to = 0` để tính lại trên bản chép hiện có, ghi `held_*` rồi trả `PULL_CHANGED`. Còn lại thì giao với số đó (hạn 40 giây); Detection engine tính ra số lớn hơn thì vẫn giữ và trả `PULL_CHANGED` |
| Bỏ | `discarded_full_id = held_full_id`, xoá `held_*`. Detection engine vẫn giữ các lần giao sau (06.17 mục 21.3) nên danh sách không mất gì; đợt giữ này không hỏi lại cho tới lần kéo toàn bộ kế. Kéo toàn bộ cứ hỏng sau đó thì danh sách giữ mà chưa có nút xác nhận; cảnh báo "đang hỏng" sau 48 giờ là lối báo, sửa nguồn là lối ra |

Nguồn đang bị vòng kéo giữ thì xác nhận trả `SOURCE_BUSY`; thử lại sau.

Xác nhận không phải một lượt kéo: nó chỉ ghi `accepted`, `in_list` và `held_*`, không đụng mốc, giờ hẹn hay tình trạng kéo. `held_stale` đúng mà bản chép hiện có không còn gỡ gì thì danh sách nhận bản đó và hết chờ, vẫn trả `PULL_CHANGED` và không ghi bản ghi thành công `ioc_source.pull_accept`, vì người bấm chưa thấy thứ vừa được áp. Lời từ chối nào của lượt xác nhận hay Bỏ cũng được ghi kiểm toán thất bại kèm `pull_id` và `would_remove` người bấm gửi lên.

**Người bấm đồng ý một số, không phải một tập.** `would_remove` và `held_full_id` chặn số đã đổi và bản toàn bộ đã đổi; một lượt kéo giờ đổi tập sẽ mất mà giữ đúng số thì không bị chặn. Chấp nhận: trang chỉ hiện số, và hợp đồng không mang dấu vân tay của tập. Hạ trần của nguồn trong lúc chờ thì Áp còn cắt thêm phần vượt trần mới, không tính vào số đã thấy ([06.17 mục 21.4](17-ioc.md#214-trần-q24-đ54)).

**Service dừng giữa lượt xác nhận.** Việc áp được thêm một nửa ngân sách dừng rồi bị huỷ, lần nhả việc một phần tư. Người bấm nhận `UNAVAILABLE`, bản chờ còn nguyên.

Bỏ chỉ đòi khớp `full_id`: bỏ không gỡ gì, nên số sẽ mất đã đổi vẫn an toàn. Nguồn đang bị một lượt giữ thì Bỏ cũng trả `SOURCE_BUSY`.

Mọi chỗ xoá `held_*` (lần giao không giữ, Áp, Bỏ, tắt, đổi URL, `mark_ioc_restored`) hạ luôn `alerted_held`, nên đợt chờ sau được báo lại (mục 40).

```sql
-- Nhận một nguồn cho lượt xác nhận. $1 claim, $2 số giây giữ (900), $3 nguồn, $4 full_id và $5 số
-- sẽ mất người bấm đã thấy. Không trả dòng nào: số đã đổi (PULL_CHANGED) hoặc nguồn đang được giữ
-- (SOURCE_BUSY); đọc lại dòng trạng thái để biết cái nào.
UPDATE ioc_source_state AS s SET claim_id = $1, claimed_until = clock_timestamp() + make_interval(secs => $2)
FROM ioc_source AS c
WHERE s.source_id = $3 AND c.source_id = s.source_id AND c.enabled
  AND s.held_full_id = $4 AND s.held_removing = $5
  AND (s.claimed_until IS NULL
    OR NOT s.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $2))
RETURNING s.full_id, s.held_stale;
```

`held_stale` chặn một trường hợp mà hai số người bấm thấy vẫn khớp: một lượt kéo đã thay bản chép rồi giao hỏng, nên bản sắp giao là bản khác và có thể bỏ một tập giá trị chưa ai thấy. Server TAXII chết cũng không kẹt: chính lần bấm tính lại số, lần bấm sau áp được.

### 39.6 Tắt, xoá và xoá lại

**Tắt:** đổi `enabled` sau khi khoá `FOR UPDATE` (hạn chờ khoá 30 giây). Không gọi Detection engine. Bản chép giữ nguyên và vẫn được giao lại hằng ngày (mục 39.4).

**Xoá (Đ45)** đi hai bước:

1. Một giao dịch: khoá `FOR UPDATE` (hạn chờ 30 giây) → ghi `ioc_source_deleted` với `confirmed_at` rỗng, xoá `ioc_source` (bản chép đi theo), kiểm toán → commit. Từ đây nguồn không còn và không lượt nào giao nữa.
2. Gọi `DeleteSourceIocList` (hạn 10 giây); được thì ghi `confirmed_at`. Không được thì RPC vẫn trả OK với `list_removal_pending = true`, trang nói "Đã xoá nguồn. Danh sách IoC sẽ được gỡ khi bộ phát hiện trả lời.", và vòng xoá lại gọi tiếp.

Ghi việc xoá trước để trạng thái trên trang không nói dối: nếu gọi trước rồi mới commit thì mất phản hồi làm danh sách đã bị gỡ trong khi trang báo không đổi gì. Khai lại cùng tên trong lúc chờ thì lần giao đầu nhận `IOC_LIST_NAME_TAKEN`, và tự hết khi danh sách cũ được gỡ.

**Xoá lại:** 60 giây một lần với ID chưa xác nhận; lúc khởi động và mỗi ngày với mọi ID trong `ioc_source_deleted`. Cả hai chừa nguồn xoá chưa quá 15 giây (hạn 10 giây của lời gọi ở bước 2, cộng lề), để không chen vào lời gọi của người bấm: chen vào thì trang báo gỡ 0 IoC và lần gỡ được kiểm toán là `system`. Số nguồn còn chờ gỡ ra ở `edr_ioc_source_pending_removals`, vì nguồn đã xoá không còn trên trang mà danh sách của nó vẫn đang đối chiếu. Gọi lặp không đổi gì và không ghi kiểm toán; nó dọn danh sách mà bản Detection engine vừa khôi phục đưa trở lại. Lượt gọi lại không mang `actor`, nên lần gỡ được ở lượt đó được Detection engine kiểm toán là `system`. Lúc khởi động và mỗi ngày, gỡ lại chạy trước giao lại, vì nguồn khai lại cùng tên bị từ chối chừng nào danh sách cũ còn; còn việc chưa xong thì làm lại sau 5 phút.

### 39.7 Kéo thử

Đồng bộ trong RPC, hạn 40 giây (ngắn hơn 45 giây của API Gateway). Kiểm collection, rồi đọc tối đa 10 trang trong 30 giây với cùng cửa sổ, bộ lọc, trần và `iocread` như kéo thật. Không ghi bản chép, không gọi Detection engine. Trả: số chỉ dấu, số giá trị nhận, số bỏ qua theo lý do, 20 ví dụ (ID đối tượng và mã), và `partial = true` khi còn trang chưa đọc (Đ47).

Thành công (nối được, đăng nhập được, đúng TAXII 2.1, đọc được trang đầu) thì ghi `tested_version` và kiểm toán. Nguồn đang được vòng kéo giữ thì trả `SOURCE_BUSY`, nên mỗi nguồn chỉ có một kết nối đang chạy.

Đọc được trang đầu rồi hỏng ở trang sau (kể cả hết 30 giây hay phân trang lỗi) vẫn là thành công với `partial = true`; mã lỗi vào kiểm toán. Một tiến trình chạy tối đa 2 lượt kéo thử cùng lúc, lượt nữa nhận `SOURCE_BUSY`: mỗi lượt giữ cả trăm nghìn giá trị trong bộ nhớ.

## 40. Nguồn IoC: cảnh báo hệ thống

Vòng theo dõi 60 giây một lần, cùng cách của mục 8: điều kiện đúng và cờ chưa bật thì ghi `alert_outbox` và bật cờ trong một giao dịch.

| Loại | Rule ID | Tên | Mức, điểm | Điều kiện |
| --- | --- | --- | --- | --- |
| `integration.ioc_source_failing` | `7cb91f4e-b4ed-48e9-be10-e9efb18cb49a` | Nguồn IoC đang hỏng | Trung bình, 50 | Nguồn đang bật và: hỏng liền 24 giờ; hoặc quá 24 giờ cộng một chu kỳ không có lần nào xong; hoặc quá 48 giờ không có lần kéo toàn bộ nào xong; hoặc đã giao được từ lần bật này mà danh sách không còn IoC nào còn hạn |
| `integration.ioc_pull_held` | `e9dfecf3-5680-4874-b00d-5572d16deb33` | Nguồn IoC có bản kéo chờ xác nhận | Trung bình, 50 | `held_since` có giá trị |

Thực thể `edr.integration` = `ioc:<tên nguồn>`: hai nguồn hỏng là hai cảnh báo. Mô tả không nêu URL. Hai Rule ID vào `alertcontract.GlobalRuleIDs()`, nên mọi tài khoản xem được.

```sql
-- Chạy đầu mỗi vòng. Đồng hồ PostgreSQL vừa bị chỉnh lùi thì mốc nằm ở tương lai; kéo về hiện
-- tại, nếu không cảnh báo bị hoãn đúng bằng khoảng lùi. CASE để mốc NULL vẫn là NULL.
UPDATE ioc_source_state SET
  failing_since = CASE WHEN failing_since > clock_timestamp() THEN clock_timestamp() ELSE failing_since END,
  last_ok_at = CASE WHEN last_ok_at > clock_timestamp() THEN clock_timestamp() ELSE last_ok_at END,
  last_full_ok_at = CASE WHEN last_full_ok_at > clock_timestamp() THEN clock_timestamp() ELSE last_full_ok_at END,
  enabled_at = CASE WHEN enabled_at > clock_timestamp() THEN clock_timestamp() ELSE enabled_at END
WHERE greatest(failing_since, last_ok_at, last_full_ok_at, enabled_at) > clock_timestamp();

-- Hạ cờ của nguồn đã tắt hay khi mọi nhánh đều sai. coalesce là bắt buộc: mốc còn NULL làm cả
-- biểu thức thành NULL, NOT của NULL vẫn là NULL, và cờ đã bật sẽ không bao giờ được hạ.
UPDATE ioc_source_state AS s SET alerted_failing = false
FROM ioc_source AS c
WHERE c.source_id = s.source_id AND s.alerted_failing AND NOT (c.enabled AND coalesce(
     s.failing_since <= clock_timestamp() - interval '24 hours'
  OR greatest(s.last_ok_at, s.enabled_at) <= clock_timestamp() - interval '24 hours' - make_interval(secs => c.interval_seconds)
  OR greatest(s.last_full_ok_at, s.enabled_at) <= clock_timestamp() - interval '48 hours'
  -- Kéo vẫn xong mà không còn gì để canh: hạn sai, nguồn trả toàn đồ hết hạn hay toàn loại
  -- chưa hỗ trợ. Chốt "mất quá nửa" không bắt được hết những trường hợp này.
  OR (s.last_ok_at >= s.enabled_at AND s.in_list = 0), false));

-- Báo nguồn "đang hỏng": bật cờ và xếp cảnh báo trong một câu. Giờ đều lấy từ PostgreSQL.
-- greatest(...) với enabled_at để nguồn chưa kéo được lần nào tính từ lúc bật, và nguồn vừa bật
-- lại sau một tháng không bị báo ngay vì lần kéo được cuối đã cũ. FOR SHARE OF c: nguồn đang được
-- tắt hay xoá thì bỏ qua.
WITH target AS (
  SELECT s.source_id, c.name FROM ioc_source AS c JOIN ioc_source_state AS s USING (source_id)
  WHERE c.enabled AND NOT s.alerted_failing AND coalesce(
     s.failing_since <= clock_timestamp() - interval '24 hours'
  OR greatest(s.last_ok_at, s.enabled_at) <= clock_timestamp() - interval '24 hours' - make_interval(secs => c.interval_seconds)
  OR greatest(s.last_full_ok_at, s.enabled_at) <= clock_timestamp() - interval '48 hours'
  -- Kéo vẫn xong mà không còn gì để canh: hạn sai, nguồn trả toàn đồ hết hạn hay toàn loại
  -- chưa hỗ trợ. Chốt "mất quá nửa" không bắt được hết những trường hợp này.
  OR (s.last_ok_at >= s.enabled_at AND s.in_list = 0), false)
  FOR SHARE OF c SKIP LOCKED FOR UPDATE OF s SKIP LOCKED),
flagged AS (
  UPDATE ioc_source_state AS s SET alerted_failing = true FROM target
  WHERE s.source_id = target.source_id
  RETURNING target.name)
INSERT INTO alert_outbox (id, kind, connection, occurred_at)
SELECT gen_random_uuid(), 'integration.ioc_source_failing', 'ioc:' || name, clock_timestamp() FROM flagged;
```

Cờ `alerted_failing` chỉ hạ khi mọi điều kiện đều sai hay nguồn đã tắt, để một lần kéo giờ thành công giữa lúc kéo đêm vẫn hỏng không làm báo lại mỗi phút. **Đã chốt** (tự duyệt, 29/12/2026): nhánh "không còn IoC" đòi `last_ok_at` không cũ hơn `enabled_at`, vì `in_list` của đợt bật trước không nói gì về đợt này.

**Ảnh hưởng của việc mở 12 (mục 17), chưa quyết.** Cảnh báo gộp theo (luật, thực thể, ngày). Một nguồn hỏng, được sửa, rồi hỏng lại trong cùng ngày chỉ làm tăng số lần của cảnh báo cũ; cảnh báo cũ đã đóng thì không có cảnh báo mới. Phần này đi theo cách đang chạy; người dùng đổi ở việc mở 12 thì ID của hai loại mới đổi theo cùng lúc.

## 41. Hợp đồng

### 41.1 Phần thêm vào `integration_service.proto`

Như `SmtpStatus`, tình trạng nguồn nằm ở khối 9.1 vì `GetOverviewResponse` dùng nó. Ticket 21 thêm vào khối 9.1 cùng commit với `proto/`.

```proto
// Thêm vào message GetOverviewResponse:
//   repeated IocSourceStatus ioc_sources = 3; // Mọi nguồn IoC, theo tên; không có URL hay tài khoản.

// Trạng thái của một nguồn (mục 38.1).
enum IocSourceState {
  IOC_SOURCE_STATE_UNSPECIFIED = 0; // Không có trong phản hồi.
  IOC_SOURCE_STATE_DECLARED = 1; // Vừa khai, chưa kéo thử.
  IOC_SOURCE_STATE_TESTED = 2; // Đã kéo thử, chưa bật lần nào.
  IOC_SOURCE_STATE_ENABLED = 3; // Đang bật.
  IOC_SOURCE_STATE_DISABLED = 4; // Đang tắt; IoC đã có còn hiệu lực tới hạn.
}

message IocSourceStatus {
  string source_id = 1; // Để mở cấu hình và nối với danh sách ở trang IoC.
  string name = 2;
  IocSourceState state = 3;
  optional google.protobuf.Timestamp last_ok_at = 4; // Lần gần nhất bộ phát hiện đã nhận; vắng khi chưa lần nào.
  optional google.protobuf.Timestamp last_attempt_at = 5;
  string last_error_code = 6; // Mã ở mục 37.5; rỗng khi lượt gần nhất ổn.
  optional google.protobuf.Timestamp last_error_at = 7;
  optional google.protobuf.Timestamp failing_since = 8; // Vắng khi đang khoẻ.
  uint32 indicators = 9; // Số chỉ dấu nguồn đang có.
  uint32 accepted = 10; // Số giá trị chưa hết hạn đã nhận.
  uint32 in_list = 11; // Số đang nằm trong danh sách.
  uint32 dropped = 12; // Bị bỏ vì trần.
  repeated IocSkipped skipped = 13; // Số bỏ qua theo lý do (06.17 mục 18.2).
  optional IocHeldPull held = 14; // Vắng khi không có bản chờ.
}

// Số bỏ qua của một lý do.
message IocSkipped {
  string code = 1; // Mã lý do ở 06.17 mục 18.2, hoặc EXPIRED.
  uint32 count = 2; // Số chỉ dấu hay giá trị bị bỏ.
}

// Bản kéo đang chờ xác nhận (mục 39.5).
message IocHeldPull {
  string pull_id = 1; // Gửi lại khi xác nhận hay bỏ.
  uint32 current = 2; // Số đang được đối chiếu lúc bị giữ.
  uint32 would_remove = 3; // Số sẽ mất nếu xác nhận.
  google.protobuf.Timestamp since = 4; // Lúc bắt đầu chờ.
}
```

### 41.2 gRPC: `ioc_source.proto`

```proto
// Cấu hình nguồn IoC, API Gateway ↔ Integration Service (06.22 mục 41). API Gateway đã kiểm
// phiên và quyền; service kiểm lại actor là Administrator.
syntax = "proto3";

package edr.internal.integrationservice.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "edr/internal/integrationservice/v1/integration_service.proto";

// Lỗi chung: PERMISSION_DENIED khi actor thiếu hoặc sai vai trò; UNAVAILABLE khi không ghi được
// kho hay kiểm toán; NOT_FOUND (IOC_SOURCE_NOT_FOUND).
service IocSourceService {
  // ListIocSources trả cấu hình mọi nguồn, không có bí mật.
  rpc ListIocSources(ListIocSourcesRequest) returns (ListIocSourcesResponse);
  // SaveIocSource tạo (source_id rỗng) hoặc sửa một nguồn. Lỗi: INVALID_ARGUMENT (trường sai,
  // gồm SECRET_REQUIRED, ADDRESS_BLOCKED), ABORTED (VERSION_CONFLICT, SOURCE_BUSY), ALREADY_EXISTS (IOC_SOURCE_NAME_TAKEN),
  // FAILED_PRECONDITION (IOC_SOURCE_LIMIT) khi đã đủ 20 nguồn.
  rpc SaveIocSource(SaveIocSourceRequest) returns (SaveIocSourceResponse);
  // TestIocSource kéo thử bằng cấu hình đã lưu. Server TAXII lỗi vẫn trả OK với error_code.
  // Lỗi: ABORTED (SOURCE_BUSY).
  rpc TestIocSource(TestIocSourceRequest) returns (TestIocSourceResponse);
  // SetIocSourceEnabled bật hoặc tắt. Lỗi: FAILED_PRECONDITION (IOC_SOURCE_NOT_TESTED,
  // SECRET_REQUIRED), ABORTED (SOURCE_BUSY) khi chờ lượt giao quá 30 giây.
  rpc SetIocSourceEnabled(SetIocSourceEnabledRequest) returns (SetIocSourceEnabledResponse);
  // DeleteIocSource xoá nguồn và danh sách của nó. Detection engine không trả lời thì vẫn OK,
  // với list_removal_pending. Lỗi: ABORTED (SOURCE_BUSY, VERSION_CONFLICT).
  rpc DeleteIocSource(DeleteIocSourceRequest) returns (DeleteIocSourceResponse);
  // DecideIocPull xác nhận hoặc bỏ bản kéo đang chờ. Lỗi: ABORTED (PULL_CHANGED, SOURCE_BUSY),
  // UNAVAILABLE khi Detection engine không trả lời.
  rpc DecideIocPull(DecideIocPullRequest) returns (DecideIocPullResponse);
}

enum IocAuthKind {
  IOC_AUTH_KIND_UNSPECIFIED = 0; // Không hợp lệ khi lưu.
  IOC_AUTH_KIND_NONE = 1;
  IOC_AUTH_KIND_BASIC = 2;
  IOC_AUTH_KIND_BEARER = 3;
}

// Phần người dùng đặt của một nguồn.
message IocSourceSettings {
  string name = 1; // 1 đến 100 ký tự.
  string url = 2; // URL https của collection.
  IocAuthKind auth_kind = 3; // Cách đăng nhập server (Q37).
  string username = 4; // Chỉ với BASIC.
  uint32 interval_seconds = 5; // 900 đến 86400.
  uint32 validity_days = 6; // 1 đến 365.
  uint32 severity_sha256 = 7; // 2 đến 5, cho cả bốn trường mức.
  uint32 severity_sha1 = 8;
  uint32 severity_md5 = 9;
  uint32 severity_ip = 10;
  uint32 max_iocs = 11; // 1 đến 40000.
}

// Cấu hình một nguồn như Administrator đọc được.
message IocSourceConfig {
  string source_id = 1; // UUID do service sinh.
  uint64 version = 2; // Gửi lại khi lưu.
  IocSourceSettings settings = 3; // Phần người dùng đặt.
  repeated CertificateInfo ca = 4; // Rỗng: dùng CA hệ thống.
  bool has_secret = 5; // true: đã lưu mật khẩu hoặc token.
  bool secret_readable = 6; // false: phải nhập lại.
}

message ListIocSourcesRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối kiểm toán với lượt HTTP.
}

message ListIocSourcesResponse {
  repeated IocSourceConfig sources = 1; // Theo tên, tối đa 20.
}

// Tạo hay sửa một nguồn.
message SaveIocSourceRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối kiểm toán với lượt HTTP.
  string source_id = 3; // Rỗng: tạo mới.
  uint64 version = 4; // Bản đang sửa; 0 khi tạo.
  IocSourceSettings settings = 5; // Toàn bộ cấu hình mới, không sửa từng phần.
  optional bytes secret = 6; // Mật khẩu hoặc token, dạng byte để hai bên xoá được. Vắng: giữ.
  optional string ca_pem = 7; // Vắng: giữ; rỗng: CA hệ thống.
}

message SaveIocSourceResponse {
  IocSourceConfig source = 1; // Bản vừa lưu.
  bool disabled_by_change = 2; // true: URL đổi nên nguồn vừa bị tắt.
}

message TestIocSourceRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối kiểm toán với lượt HTTP.
  string source_id = 3; // Nguồn bị thao tác.
}

message TestIocSourceResponse {
  string error_code = 1; // Rỗng khi kéo thử thành công.
  uint32 indicators = 2; // Số chỉ dấu đã đọc.
  uint32 accepted = 3; // Số giá trị sẽ nhận.
  repeated IocSkipped skipped = 4; // Số bỏ qua theo lý do.
  bool partial = 5; // true: mới đọc một phần của nguồn.
  repeated IocSkippedExample examples = 6; // Tối đa 20.
}

// Một ví dụ bị bỏ qua.
message IocSkippedExample {
  string object_id = 1; // id STIX của chỉ dấu.
  string code = 2; // Mã lý do.
}

message SetIocSourceEnabledRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối kiểm toán với lượt HTTP.
  string source_id = 3; // Nguồn bị thao tác.
  bool enabled = 4; // true: bật; false: tắt.
  uint64 version = 5; // Bản người bấm đang thấy.
}

message SetIocSourceEnabledResponse {
  uint64 version = 1; // Bản sau khi đổi.
}

message DeleteIocSourceRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối kiểm toán với lượt HTTP.
  string source_id = 3; // Nguồn bị thao tác.
  uint64 version = 4; // Bản người bấm đang thấy.
}

message DeleteIocSourceResponse {
  uint32 removed_values = 1; // Số dòng IoC đã xoá ở bộ phát hiện; 0 khi chưa gỡ được.
  bool list_removal_pending = 2; // true: bộ phát hiện chưa trả lời, service gọi tiếp (mục 39.6).
}

message DecideIocPullRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối kiểm toán với lượt HTTP.
  string source_id = 3; // Nguồn bị thao tác.
  string pull_id = 4; // Của IocHeldPull người bấm đang thấy.
  uint32 would_remove = 5; // Số người bấm đã thấy.
  bool accept = 6; // true: áp; false: bỏ.
}

message DecideIocPullResponse {
  uint32 removed_values = 1; // 0 khi bỏ.
}
```

### 41.3 REST

| Tuyến | Hành động | Ghi chú |
| --- | --- | --- |
| `GET /api/v1/integrations` | `integrations.read` | Thêm `ioc_sources` |
| `GET /api/v1/integrations/ioc-sources` | `integrations.write` | Cấu hình |
| `POST /api/v1/integrations/ioc-sources`, `PUT …/{id}` | `integrations.write` | 409 `INTEGRATION_VERSION_CONFLICT`, 422 theo trường |
| `POST …/{id}/test`, `…/{id}/enable`, `…/{id}/disable` | `integrations.write` | 409 `IOC_SOURCE_NOT_TESTED`, `IOC_SOURCE_BUSY` |
| `DELETE …/{id}?version=` | `integrations.write` | |
| `POST …/{id}/pull` | `integrations.write` | Thân `{"pull_id","would_remove","accept"}`; 409 `IOC_PULL_CHANGED` |

Mọi tuyến ghi đòi Origin và CSRF như các tuyến tích hợp đang có. Hạn gọi của API Gateway: kéo thử, bật, tắt, xoá, quyết bản kéo 45 giây; còn lại 5 giây.

Thân của một nguồn là `{name, url, auth_kind, username, interval_seconds, validity_days, severity_sha256, severity_sha1, severity_md5, severity_ip, max_iocs}`, phẳng. `POST` và `PUT` kèm `secret`, `ca_pem` (vắng là giữ; `ca_pem` rỗng là về CA hệ thống), `PUT` kèm `version`; trả `{source_id, version, disabled_by_change}`, `POST` trả 201. `GET` trả `{sources: [...]}`, mỗi nguồn thêm `source_id`, `version`, `ca`, `has_secret`, `secret_readable`; không trả bí mật hay PEM. Trần thân 128 KiB. `…/test` không nhận thân và trả `{error_code, indicators, accepted, skipped, partial, examples}`; kéo thử hỏng là 200 kèm `error_code`. `…/enable` và `…/disable` nhận và trả `{version}`. 409 còn gồm `IOC_SOURCE_NAME_TAKEN`, `IOC_SOURCE_LIMIT` và `SECRET_REQUIRED`.

## 42. Nguồn IoC: quyền, kiểm toán và trang

Không có hành động mới ở 06.23: `integrations.read` cho cả ba vai trò, `integrations.write` cho Administrator có phạm vi mọi nhóm. `rpcPolicy` của Integration Service thêm sáu RPC của `IocSourceService`, chỉ cho API Gateway. Kiểm toán cùng giao dịch: `ioc_source.create`, `.update`, `.test`, `.enable`, `.disable`, `.delete`, `.pull_accept`, `.pull_discard`; chi tiết có tên, host, cổng, các số, không có bí mật hay URL đầy đủ. `.delete` ghi thêm `in_list`, số IoC trong danh sách lúc xoá.

| Trang Tích hợp, mục "Nguồn IoC" | Hiện |
| --- | --- |
| Chưa khai | "Chưa có nguồn IoC." Administrator thấy nút Thêm nguồn |
| Mỗi nguồn (ba vai trò) | Tên, trạng thái, lần kéo được gần nhất, số nhận, số trong danh sách, số bỏ vì trần, số bỏ qua theo lý do, lỗi gần nhất |
| Kéo thử | "Đang kéo thử…", rồi số nhận và bỏ; `partial` thì "Mới đọc phần đầu của nguồn" |
| Chờ xác nhận | "Chờ xác nhận từ lúc 02:00: bản kéo sẽ làm mất 1.188 trong 1.191 IoC. Danh sách cũ vẫn được dùng." (giờ là lúc bắt đầu chờ). Administrator: Áp bản kéo, Bỏ; Áp mở hộp thoại nêu lại hai số, nút đồng ý ghi số sẽ gỡ, tiêu điểm ở Huỷ; Bỏ không hỏi lại. Vai trò khác: chỉ thấy dòng này |
| Đổi URL | Trước khi lưu: "Nguồn sẽ tắt; IoC đang có vẫn dùng tới hạn. Kéo thử rồi bật lại." |
| Xoá | Hộp thoại nêu số IoC trong danh sách sẽ không còn được đối chiếu (trừ giá trị còn ở danh sách khác) và "Cảnh báo đã tạo vẫn còn"; tiêu điểm ở Huỷ. Xong thì câu báo ghi số đã gỡ, hoặc câu chờ của mục 39.6 |
| Lỗi tải, không có quyền | Như các mục khác của trang |

## 43. Nguồn IoC: hành vi khi lỗi

| Lỗi | Hành vi |
| --- | --- |
| Server TAXII dừng, chậm, 401, 404, 5xx | Lượt hỏng với mã; danh sách giữ; giãn thử lại; 24 giờ thì cảnh báo |
| Server trả rỗng hay gần rỗng | Kéo giờ: không gỡ gì (chỉ kéo phần mới). Kéo đêm: bị giữ, hỏi Administrator |
| Server trả quá lớn, phân trang vô tận, chuyển hướng | Lượt hỏng (mục 37.4, 37.5); không nạp một phần |
| Đứt giữa hai trang | Không ghi gì; mốc nguyên; lượt sau kéo lại |
| Một đối tượng hỏng | Đếm, giữ bản tốt cũ; lượt vẫn xong |
| Xoá nguồn lúc Detection engine dừng | Nguồn mất ngay, danh sách được gỡ khi Detection engine trả lời |
| CA sai, sai tên, hết hạn | `TLS_*` như SIEM |
| PostgreSQL của Integration Service dừng | Vòng kéo đứng, thử lại; danh sách ở Detection engine không đổi |
| Detection engine dừng hay chậm | `DETECTION_UNAVAILABLE`; mốc nguyên; lượt sau kéo và giao lại; quá 24 giờ thì cảnh báo |
| Detection engine không trả lời lúc xác nhận bản chờ | `UNAVAILABLE`, kiểm toán thất bại `detection_unavailable`, bản chờ còn nguyên. Nó đã commit mà mất phản hồi: bấm lại gỡ 0 và hết chờ |
| Redpanda dừng | Vòng kéo không dùng bus. Cảnh báo hệ thống chờ trong outbox |
| Identity & Access dừng | Không cấu hình được; vòng kéo vẫn chạy |
| Mất tệp khoá | `SECRET_REQUIRED` ở mọi nguồn có bí mật |
| Đồng hồ PostgreSQL lùi | Giờ hẹn xa bất thường được coi là đến hạn (mục 39.1) |
| Nhiều bản Integration Service | `claim_id` cho một nguồn một bản; bản chết thì 15 phút sau bản khác nhận |
| Integration Service dừng hẳn | IoC đang có vẫn được đối chiếu tới hạn; không có cảnh báo từ chính nó (như việc mở 6) |

## 44. Nguồn IoC: cấu hình, số đo, triển khai

### 44.1 Cấu hình và số đo

| Biến mới | Ý nghĩa |
| --- | --- |
| `EDR_INTEGRATION_SERVICE_DETECTION_ENGINE_ADDR` | Địa chỉ gRPC của Detection engine |
| `EDR_INTEGRATION_SERVICE_INTERNAL_CLIENT_CERT_FILE`, `…_KEY_FILE` | Cặp chứng chỉ **client** của integration-service do Internal CA cấp. Cặp đang có chỉ mang mục đích server, nên job cấp khoá phải cấp thêm |

Detection engine cho phép danh tính `integration-service` bắt tay, và chỉ hai RPC của nguồn.

Lab: service `taxii-server` (`cmd/edr-taxii-sim`) nằm trên mạng `external`, tên `taxii.lab:443`, chứng chỉ do `make lab-env` sinh ở `deploy/compose/taxii-tls/`. Lúc khởi động nó phục vụ collection `https://taxii.lab/api/collections/91a7b528-80eb-42ed-a74d-c6fbd5a26116/` không đòi đăng nhập. Đổi nội dung, phân trang, tài khoản và lỗi khi đang chạy: `scripts/compose.sh exec -T taxii-server /app/edr-taxii-sim set < kich-ban.json` (khuôn ở `internal/taxiisim.Scenario`).

| Số đo | Nhãn |
| --- | --- |
| `edr_ioc_source_pulls_total` | `kind` = `test`, `incremental`, `full`; `result` = `ok`, `held`, `error` |
| `edr_ioc_source_pull_seconds`, `edr_ioc_source_effective_seconds` | `kind`. Số sau tính từ lúc bắt đầu kéo tới khi Detection engine commit; ngưỡng Q40 là 5 phút cho 20.000 IoC |
| `edr_ioc_source_last_success_age_seconds`, `edr_ioc_source_values`, `edr_ioc_source_held` | `source` = `source_id` (tối đa 20); `values` thêm `state` = `accepted`, `in_list`, `dropped` |
| `edr_ioc_source_pending_removals` | Không nhãn. Số nguồn đã xoá mà Detection engine chưa xác nhận đã gỡ danh sách |

Log của một lượt ghi ID nguồn, loại, số trang, số đối tượng, thời gian và mã lỗi; không ghi URL đầy đủ, header hay giá trị IoC.

Lỗi của client TAXII không mang chữ nào server viết: `net/http` chép dòng header hay dòng trạng thái hỏng vào câu lỗi, và server (hay thiết bị đứng giữa) chép được header `Authorization` của yêu cầu vào đó. Client chỉ ghi kiểu lỗi, và mỗi yêu cầu dùng một kết nối, vì byte đến trên kết nối rỗi bị `net/http` ghi vào log chuẩn.

### 44.2 Thứ tự nâng cấp và đường lùi

Alert Management (hai Rule ID toàn cục) → Detection engine (migration `00007`, hai RPC) → job cấp chứng chỉ client → Integration Service (migration `00003`) → Identity & Access (bảng tuyến nhận các tuyến nguồn IoC) → API Gateway cùng Console. Sai thứ tự thì lỗi thấy được: API Gateway mới gặp Identity & Access cũ thì các tuyến nguồn IoC bị từ chối; Integration Service mới gặp Detection engine cũ nhận `UNIMPLEMENTED`; API Gateway mới gặp Detection engine cũ: tệp STIX bị đọc như CSV và bị từ chối; `list_id` của thu hồi bị bỏ qua nên thu hồi ở mọi danh sách, vì vậy Detection engine phải lên trước.

**Đường lùi.** Tắt mọi nguồn trước. Lùi Integration Service: bảng mới để lại, không kéo nữa, IoC dùng tới hạn. Lùi Detection engine: **không** chạy migration Down; bản cũ coi danh sách nguồn là danh sách thường, nên cho nhập đè và xoá, và thu hồi của nó không ghi trí nhớ, tức IoC thu hồi trong lúc lùi sống lại ở lần giao sau khi nâng cấp lại. Báo SOC không thu hồi IoC của nguồn trong lúc đó.

### 44.3 Khôi phục PostgreSQL (điểm g)

| Khôi phục | Chuyện gì xảy ra |
| --- | --- |
| Integration Service về bản cũ | Thủ tục khôi phục chạy `mark_ioc_restored` (dưới) trước khi bật service: bản chép cũ không được giao cho tới khi một lượt kéo toàn bộ áp lên nó. Mỗi nguồn đang bật đọc lại trọn từ server, và lần giao sau lượt đó đưa danh sách về đúng nguồn. Lượt kéo toàn bộ còn hỏng thì danh sách giữ như Detection engine đang có và chưa nhận IoC mới; cảnh báo "Nguồn IoC đang hỏng" báo. Nguồn tắt giữ nguyên danh sách. Nguồn khai sau bản sao lưu mất cấu hình, danh sách của nó còn tới hạn: người vận hành gỡ bằng `edr-detection-engine ioc-source delete` ([06.17 mục 21.7](17-ioc.md#217-danh-sách-mồ-côi)) trước khi khai lại cùng tên. Nguồn xoá sau bản sao lưu sống lại nhưng mọi lần giao bị từ chối `IOC_SOURCE_DELETED` |
| Detection engine về bản cũ | Nguồn đang chạy: lần giao kế (tối đa một chu kỳ) nạp lại. Nguồn tắt hay đang hỏng: lượt giao lại hằng ngày, trừ khi Integration Service cũng vừa khôi phục; lúc đó phải chờ một lượt kéo toàn bộ (nguồn tắt thì bật lại). Nguồn xoá sau bản sao lưu được xoá lại trong một ngày. Lần thu hồi sau bản sao lưu bị mất như mọi thao tác khác |

```sql
-- name: mark_ioc_restored
-- scripts/lab-restore.sh và hướng dẫn vận hành chạy sau mark_restored (mục 22.6), trước khi bật
-- service. Bản chép lùi theo bản sao lưu nên có thể còn thứ nguồn đã gỡ hay thu hồi sau đó, không
-- được giao cho tới khi một lượt kéo toàn bộ áp lên nó: mốc rỗng buộc kéo toàn bộ, full_id bỏ trống
-- chặn lượt giao lại (mục 39.4), bỏ bản chờ chặn nút Áp. Không xoá bản chép, vì đối tượng đang hỏng
-- ở server chỉ còn bản tốt ở đó. Nhả việc đang giữ để khỏi chờ 15 phút. Chạy lại lần nữa vẫn đúng.
UPDATE ioc_source_state SET added_mark = '', full_id = NULL, next_pull_at = clock_timestamp(),
  next_full_at = clock_timestamp(), held_since = NULL, held_current = NULL, held_removing = NULL,
  held_full_id = NULL, held_stale = false, alerted_held = false, claim_id = NULL, claimed_until = NULL,
  -- Cảnh báo "đang hỏng" (mục 40) tính lại từ lúc khôi phục; giữ mốc của bản sao thì mọi nguồn đang
  -- bật bị báo ngay, trước lượt kéo đầu. CASE giữ nguồn chưa bật lần nào là NULL.
  enabled_at = CASE WHEN enabled_at IS NOT NULL THEN clock_timestamp() END, failing_since = NULL;
```

Quên chạy câu trên thì thường chỉ thừa IoC (lượt giao lại thêm lại thứ nguồn đã gỡ, danh sách bị giữ). Nhưng nếu lượt kéo toàn bộ sau đó chưa được, kéo phần mới trên bản chép cũ hay nút Áp trên bản chờ cũ **có thể gỡ IoC** nguồn vẫn đang có, nên câu này là bước bắt buộc của thủ tục khôi phục; `scripts/lab-restore.sh` chạy sẵn cho lab. Đã cân nhắc để Detection engine tự nhận ra bản chép cũ, bằng giờ rồi bằng số đếm. Mỗi cách mở thêm một đường làm nguồn kẹt hay IoC sống lại khi mất phản hồi hay khôi phục hai lần, trong khi khôi phục vốn là thao tác tay theo thủ tục.

Giới hạn: bản tốt chỉ giữ được khi đã có trong bản sao lưu. Đối tượng thêm hay đổi sau bản sao lưu mà bản mới nhất ở server đang hỏng thì lượt kéo toàn bộ sau khôi phục không lấy lại được bản tốt của nó: giá trị thêm sau bản sao bị gỡ (không hỏi nếu mất không quá nửa), giá trị mà bản đổi đã bỏ thì trở lại. Cần đủ ba điều một lúc; muốn lấy lại thì Detection engine phải giữ đối tượng STIX, điều Đ38 đã loại.

Sau khi khôi phục Integration Service, Administrator xem trang Tích hợp: nguồn đã tắt sau bản sao lưu đang bật lại; trần và số ngày hiệu lực của từng nguồn cũng lùi theo bản sao, trần thấp hơn thì lần giao kế cắt bớt không hỏi, và số ngày hiệu lực thấp hơn làm lượt kéo toàn bộ bỏ IoC cũ. Sửa lại cấu hình rồi tắt và bật nguồn để kéo toàn bộ ngay.

## 45. Nguồn IoC: kiểm thử

| Seam | Kịch bản | Dấu hiệu đúng |
| --- | --- | --- |
| Integration Service (server TLS của test, PostgreSQL thật) | Basic, Bearer, không đăng nhập, CA riêng; 401, 403, 404, sai `Content-Type`, chuyển hướng tới địa chỉ bị chặn (Đ41) | Đúng mã; không kết nối nào tới đích chuyển hướng |
| Cùng seam | Trang quá lớn, bom gzip, `next` lặp, `more` mãi không có đối tượng, server treo (Đ44, Đ48) | Lượt hỏng trong trần; bộ nhớ có giới hạn; SIEM và email vẫn đi |
| Cùng seam | Cắt kết nối sau mỗi trang; giết tiến trình ở từng bước của mục 38.2 (Đ38, Đ43) | Danh sách cũ còn nguyên, mốc không dời; lượt sau xong |
| Cùng seam | Kéo đêm trả rỗng, đúng nửa, quá nửa; rồi kéo giờ, kéo đêm, xác nhận, bỏ, xác nhận số cũ (Đ40) | Theo mục 39.5 |
| Cùng seam | Đang chờ xác nhận, một lượt kéo đổi bản chép rồi giao hỏng; server TAXII chết; bấm Áp hai lần | Lần một `PULL_CHANGED` và không gỡ gì; lần hai áp đúng số mới |
| Cùng seam | Kéo thử nguồn 50 trang (Đ47) | Trả trong 40 giây, `partial` |
| Cùng seam | Đổi URL, đổi máy chủ không kèm bí mật, đổi token (Đ42) | Tắt và đòi kéo thử; `SECRET_REQUIRED`; không đòi kéo thử |
| Cùng seam | Tắt, xoá giữa lúc đang giao; khôi phục từng database (Đ45, Đ55) | Sau khi lệnh trả lời không còn ghi; không có danh sách mồ côi |
| Cùng seam, đồng hồ PostgreSQL chỉnh bằng dữ liệu test | Hỏng 23 giờ và 25 giờ; kéo đêm hỏng 49 giờ trong khi kéo giờ ổn; hai nguồn; nguồn tắt (Đ46) | Đúng số cảnh báo, đúng loại, không lặp mỗi phút |
| Cùng seam | Hai bản cùng chạy | Mỗi nguồn một lượt tại một thời điểm |
| Cùng seam | 429 với `Retry-After` 3600 khi chu kỳ 900 giây | Một yêu cầu, rồi chờ đúng hạn |
| Cùng seam | Tắt, đổi URL giữa lúc ghi bản chép và lúc giao | Không lời gọi nào tới Detection engine |
| Cùng seam | Xoá nguồn khi Detection engine dừng; rồi bật lại Detection engine | OK với `list_removal_pending`; danh sách được gỡ trong một phút |
| Cùng seam | Một đối tượng có NUL hay năm 0000; bản mới của một đối tượng bị hỏng, rồi kéo toàn bộ | Lượt xong; giá trị của bản tốt cũ còn |
| Cùng seam | Bản chép có hơn 100.000 giá trị | Vẫn giao được; `dropped` đúng |
| Cùng seam | Mọi chỉ dấu hết hạn hoặc chỉ toàn tên miền | Cảnh báo "Nguồn IoC đang hỏng" một lần |
| Cùng seam | 429 với `Retry-After: 0` và một ngày đã qua | Giãn dần như lỗi thường |
| Cùng seam | Header mốc ghi năm 2100, header dài 100 ký tự, một đối tượng lồng 40 tầng, một đối tượng lồng 20.000 tầng | Mốc không nhảy tới tương lai, lượt vẫn xong |
| Cùng seam | Khôi phục Integration Service về bản sao lưu cũ rồi chạy `mark_ioc_restored`, với server TAXII sống và đang chết; tắt nguồn sau một lượt kéo đêm giao hỏng | Không lần giao nào đưa lại IoC nguồn đã gỡ hay thu hồi, không bật cờ giữ oan; lượt giao lại của nguồn tắt không gỡ IoC nào; server sống thì danh sách về đúng nguồn |
| Cùng seam | Phiên bản mới nhất của 200 trong 1.180 chỉ dấu đang hỏng ở server (bản tốt có trước bản sao lưu), rồi khôi phục theo thủ tục | 200 giá trị của bản tốt cũ còn trong danh sách |
| Cùng seam | Chỉ dấu thêm sau bản sao lưu đã được giao, bản mới của nó hỏng, rồi khôi phục | Giá trị bị gỡ: giới hạn ở mục 44.3 |
| Cùng seam | Khôi phục đưa số ngày hiệu lực từ 90 về 30, Administrator sửa lại 90 rồi tắt và bật nguồn | IoC cũ trở lại mà không chờ lượt đêm |
| Cùng seam | Mất phản hồi của một lần giao | Lần kế giao bình thường; kéo phần mới và nút Áp vẫn chạy |
| Cùng seam | Khôi phục Detection engine khi nguồn đang tắt và khi server TAXII đang chết | IoC trở lại sau lượt giao lại |
| Cùng seam, các dòng còn lại của mục 43 | CA sai, sai tên, hết hạn; dừng PostgreSQL của Integration Service, Detection engine, Redpanda, Identity & Access; mất tệp khoá; giờ hẹn xa vì đồng hồ lùi; Integration Service dừng hẳn | Đúng mã và đúng hành vi ở mục 43; IoC đang có vẫn ra cảnh báo |
| Biên lab | Server TAXII giả lập: khai, kéo thử, bật, sự kiện 6 ngày trước, thêm IoC ở lượt kế, gỡ ở lượt đêm, xác nhận, tắt, xoá; ba vai trò | Cảnh báo KT-05; Read-only và SOC bị từ chối, có kiểm toán |
| Biên lab | Nguồn 20.000 IoC, đo `edr_ioc_source_effective_seconds` và độ trễ đối chiếu sự kiện mới | ≤ 5 phút; ngưỡng phát hiện cũ giữ |
| Biên lab | Quét log, topic, kiểm toán, phản hồi API tìm mật khẩu và token đã khai | Không có |

## 46. Nguồn IoC: tài liệu sửa sau khi duyệt và thứ tự làm

| Tài liệu | Sửa gì |
| --- | --- |
| [04.3](../03-kien-truc-backend.md) mục 9.11, 11.7 và hình container | Bước 4: phần mới vẫn vào khi bản kéo bị giữ; dòng `Hiện trạng`; đường Integration Service → Detection engine |
| Mục 3, 9.1, 9.2 của LLD này | Thêm thành phần, khối proto, tuyến REST |
| [06.23](23-danh-tinh-va-quan-tri.md) mục 1.2 | Tuyến mới của `integrations.write` |
| [06.19](19-alert-management.md) | Hai luật cảnh báo hệ thống |
| [GLOSSARY](../../GLOSSARY.md) | "Bản chép nguồn" |
| `scripts/proto-sync.sh` | Dòng trích khối `ioc_source.proto` |

| Ticket | Phần |
| --- | --- |
| 20 | `internal/iocread`, nhập tệp STIX, hạn gọi riêng của API Gateway (06.17 mục 18, 19) |
| 21 | Migration `00003`, client TAXII, cấu hình, kéo thử, trang (mục 36, 37, 39.7, 41, 42) |
| 22 | Vòng kéo, bản chép, giao, RPC của Detection engine, migration `00007`, đối chiếu lùi, chứng chỉ client, lệnh `ioc-source`, câu `mark_ioc_restored` trong `scripts/lab-restore.sh` (mục 38, 39.1–39.4, 44.3; 06.17 mục 20–22) |
| 23 | Kéo toàn bộ theo đêm, bản chờ (mục 39.3, 39.5) |
| 24 | Thu hồi (06.17 mục 23) |
| 25 | Trần và số bỏ (06.17 mục 21.4) |
| 26 | Tắt, xoá, xoá lại, cảnh báo (mục 39.6, 40) |
| 27 | Nghiệm thu, bước gỡ danh sách mồ côi trong thủ tục khôi phục (mục 45, 44) |

## 47. Nguồn IoC: việc còn mở

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **IoC có `valid_until` còn xa bị gỡ ở lần kéo đêm** khi server đã thêm nó quá `validity_days` ngày, và lần kéo đầu không lấy loại này. Đề xuất: giữ đối tượng đã thấy, có `valid_until` còn hạn và `first_seen_at` trước cửa sổ, vì kéo đêm không nhìn tới nó nên không biết nó bị xoá hay chưa. **Đề xuất của người viết, chưa chốt**; bản nháp làm đúng Q23. | Q22, Q23 | Người dùng | Trước ticket 23 |
| 2 | **Đã chốt** (tự duyệt, 28/12/2026): các điểm duyệt ở mục 33.2 | Mục 33.2 | Người viết LLD, sau review độc lập | Trước ticket 20 |
| 3 | Khôi phục Integration Service làm mất cấu hình nguồn khai sau bản sao lưu, để lại danh sách mồ côi. **Đã chốt** (tự duyệt, 28/12/2026): người vận hành gỡ bằng lệnh `ioc-source delete` ([06.17 mục 21.7](17-ioc.md#217-danh-sách-mồ-côi)) | Mục 44.3 | Người viết LLD | Trước ticket 22 |
| 4 | Một lượt kéo đang chạy giữ khoá dòng nguồn suốt lời gọi Detection engine, tối đa 60 giây; tắt hay xoá đợi 30 giây, lưu cấu hình đợi 3 giây, rồi trả `SOURCE_BUSY` | Mục 39.4 | Người viết | Đo ở ticket 27 |
| 5 | Chưa đo với server TAXII thật (MISP, OpenCTI…): cách họ phân trang và gắn `match[…]` có thể khác | Mục 37.3 | Người dùng | Khi có nguồn thật |

## 48. Nguồn IoC: kiểm tra bản nháp

Chạy ngày 28/12/2026, chung cho mục 33–48 và [06.17 mục 16–32](17-ioc.md#16-tệp-stix-và-danh-sách-của-nguồn-đợt-3-của-phase-5-mục-tiêu-và-ranh-giới).

| Khối | Cách chạy | Kết quả |
| --- | --- | --- |
| Migration `00007` và `00003` | PostgreSQL 16.16 (`postgres:16.16-alpine`), container tạm không mạng, database và role tạo bằng `deploy/compose/postgres/service.sql`; role migration chạy mọi migration đang có rồi bản mới | Up, Down, Up đạt. Down của Detection engine chạy được khi đã có danh sách của nguồn |
| Câu lệnh mục 39.1, 39.4, 40 và 06.17 mục 21.5, 22, 23 | `PREPARE` rồi `EXECUTE` bằng role runtime, không khai kiểu tham số. Điều kiện của mục 22 ghép vào `claimGapSQL` đang chạy | Đạt các ca: thu hồi một và mọi danh sách; giao lại cùng phiên bản, bỏ rồi đưa lại, phiên bản mới; gộp và xếp hàng việc đối chiếu lùi; nhận nguồn đến hạn và đồng hồ lùi; bản chép và nội dung giao; các điều kiện của cảnh báo "không kéo được"; quyền của role runtime |
| Thời gian ở cỡ trần | Cùng container, máy phát triển, một kết nối, chưa `ANALYZE` | Ghi 20.000 giá trị 0,54 giây; tạo việc đối chiếu lùi 20.000 giá trị 0,41 giây; đọc 20.000 dòng 21 ms; chỗ đã chiếm với 40.000 dòng 32 ms; một khối 5.000 đối tượng 70 ms; nội dung giao từ 100.000 đối tượng 0,32 giây; xoá đối tượng không còn thấy 74 ms |
| Khối Protobuf mục 41 và 06.17 mục 25.1 | Ghép vào bản chép của `proto/`, buf 1.74.0 | `buf lint`, `buf build` đạt; `buf breaking` so với `proto/` của nhánh đạt |
| Sau review độc lập: câu đã sửa ở mục 36, 39.1, 39.4, 40 và 06.17 mục 20, 21.5 | PostgreSQL 16.16, container tạm không mạng, role runtime; migration Up, Down, Up | Đạt: cờ `held`, thu hồi trong lúc giữ không sống lại, nhận nguồn tắt cho lượt giao lại; `Retry-After` 1 giờ với chu kỳ 15 phút không bị gọi dồn; nội dung giao xếp phần còn hạn trước; danh sách rỗng thì báo; runtime chỉ sửa được `confirmed_at` |
| Mã giả `planSourceApply` (06.17 mục 21.2) | Mô phỏng bằng Python, chỉ phần chốt, trần và `restore_only` | Đang giữ: thêm dần, trả rỗng, trả bản cũ, hạn hết dần, loại trừ đều không gỡ giá trị đang đối chiếu; 240.000 lần giao ngẫu nhiên không lần nào mất giá trị khi đang giữ, và giao lại không đổi trạng thái; `restore_only` không gỡ, không rút hạn, đặt được cờ giữ mà không thả; 240.000 lần giao ngẫu nhiên có xen `restore_only` không gỡ gì ở lượt đó, không lùi phiên bản, không làm hỏng chốt của lần giao kế; nguồn trùng nhau không mất giá trị vì trần |
| Sau review vòng 4: câu mới ở mục 36, 39.4, 39.5 | PostgreSQL 16.16, container tạm không mạng, role runtime; migration Up, Down, Up | Đạt: lượt xác nhận chỉ nhận được việc khi `full_id` và số khớp; `held_stale` bật khi bản chép đổi lúc đang chờ; nguồn tắt không xác nhận được |
| Sau review vòng 5: câu mới ở mục 36, 39.4, 39.5 và 06.17 mục 20, 21.5; khối Protobuf 06.17 mục 25.1 | PostgreSQL 16.16 như trên; mô phỏng Python; buf trên bản chép `proto/` | Đạt: `mirror_at` thay `held_stale`; đang giữ thì phiên bản mới đã hết hạn không gỡ dấu thu hồi; bản chép cũ bị từ chối; 280.000 lần giao ngẫu nhiên có thu hồi không lần nào làm giá trị đã thu hồi sống lại (bỏ bản sửa thì bài này đỏ); `buf lint`, `build`, `breaking` đạt |
| Sau review vòng 6: `mirror_seq`, `acked_seq`, `full_pull`, `live_version`, câu `outdated` | PostgreSQL 16.16 như trên; mô phỏng cả giao thức hai service; buf trên bản chép `proto/` | Đạt: xử lý `outdated` chỉ của lượt đang giữ việc; 20.000 chuỗi 60 bước gồm lần giao hỏng, mất phản hồi, khôi phục từng database: IoC nguồn đã gỡ hay kết thúc không quay lại (bỏ rào thì bài này đỏ); `buf lint`, `build`, `breaking` đạt |
| Sau review vòng 7: `held_stale`, câu `mark_ioc_restored`, khối Protobuf bỏ bốn trường | PostgreSQL 16.16 như trên; mô phỏng cả giao thức; buf trên bản chép `proto/` | Đạt: câu khôi phục chạy lại được; 20.000 chuỗi 60 bước gồm khôi phục Integration Service nhiều lần về bản bất kỳ: IoC đã gỡ không quay lại và không chuỗi nào kẹt (bỏ câu khôi phục thì bài này đỏ); `buf lint`, `build`, `breaking` đạt |
| Sau review vòng 8: `mark_ioc_restored` giữ bản chép, câu nhận việc giao lại đòi `full_id` | PostgreSQL 16.16 như trên; mô phỏng cả giao thức. Review vòng 9 chạy lại SQL trên container riêng | Đạt: câu khôi phục chạy hai lần còn nguyên bản chép; chưa có lượt kéo toàn bộ thì không giao lại; 20.000 chuỗi 60 bước, 45.401 lần khôi phục: IoC đã gỡ không quay lại, không chuỗi nào kẹt (bỏ câu khôi phục thì bài này đỏ) |
| Sau ticket 23: `mark_ioc_restored` hạ thêm `alerted_held` (29/12/2026) | `TestIocLoopPullsEverythingAfterARestore` chạy câu đọc từ `scripts/lab-restore.sh` trên PostgreSQL thật của test | Đạt |
| Sau ticket 26: câu hạ cờ và câu báo ở mục 40, `mark_ioc_restored` đặt lại `enabled_at` (29/12/2026) | Các test `TestIocFailing…`, `TestIocDelete…` chạy câu trong mã trên PostgreSQL thật; `TestIocFailingClocksRestartAfterARestore` đọc câu khôi phục từ `scripts/lab-restore.sh` | Đạt |

**Chưa chạy:**

- Không có mã Go: `planSourceApply`, `internal/iocread`, client TAXII, ba goroutine và các hạn thời gian chỉ là thiết kế.
- Chưa thử hai giao dịch tranh nhau thật (thu hồi với lần giao, hai bản cùng nhận một nguồn, tắt với lần giao).
- Chưa chạy lab Compose, chưa có server TAXII giả lập hay thật.
- Chưa đo: trọn đường kéo tới lúc có hiệu lực (ngưỡng 5 phút của Q40), bộ nhớ khi đọc tệp STIX 16 MiB, độ trễ đối chiếu sự kiện mới trong lúc nạp.
