# 06.16 – Detection engine và luật phát hiện

**HLD cha** 04.3 v0.15, mục 8.1, 9.1, 9.4 bước 4, 9.8–9.10, 12, 15–18<br>
**Mã** 06.16<br>
**Trạng thái** Đã duyệt (người dùng, 22/12/2026). Phase 3 do người dùng duyệt, không cần Techlead. Việc còn mở ở mục 15 vẫn chờ quyết định riêng. Các đoạn SQL, DDL và Protobuf đã chạy thử riêng lẻ. Đã có mã của bước 1 tới 6 ở mục 14: luật lọc và luật đếm chạy trọn tới topic `alert`. Của bước 7 đã có phần xem, phần viết và phần đổi chế độ: trang Luật cho xem, tạo, sửa, nhân bản luật, và chạy thử trên sự kiện mới, bật, tạm dừng, chạy lại. Của bước 8 đã có chạy thử trên dữ liệu cũ, khoảng trống phát hiện (quét bù, bỏ qua, quét lại), dọn dữ liệu cũ và đọc gọn khi lát quá nặng, và cảnh báo hệ thống của mục 8.3. Của bước 9 đã có hai luật chuyển thẳng, ba luật mẫu và phần đo tải (mục 4.7). Phần gói luật của Phase 6 (mục 16 tới 31) đã duyệt (tự duyệt, 30/12/2026); đã có mã của bước 1, 2 và 4 ở mục 29: nhận gói, xem trước, áp dụng, gỡ, thẻ Gói luật, và trang Luật phân trang, lọc theo gói, tìm theo tên.

**Thay đổi 22/12/2026** Bản đầu, cho việc 3.1 và phần luật của việc 3.4 trong [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md). Đã sửa theo hai vòng review độc lập cùng ngày; các ca do review nêu nằm trong mục 13. Mọi lựa chọn trong tài liệu là **đề xuất của người viết, chưa chốt**, trừ chỗ ghi nguồn khác. Sửa theo: README của thư mục. Chưa sửa theo: 04.3 (bảy thay đổi ở mục 1.3), ADR 0011, 06.4 việc mở 2, 4 và 11, GLOSSARY. Các chỗ này sửa sau khi bản nháp được duyệt.

**Thay đổi 22/12/2026** **Đã chốt** (người dùng, 22/12/2026): duyệt LLD này cùng bảy thay đổi 04.3 ở mục 1.3. (1) Kịch bản `mscfile`: lab chấp nhận giới hạn, bản nghiệm thu xin đội Agent thu thêm nhóm khoá registry này. (2) Cửa sổ gộp bắt đầu lúc 03:00 giờ Việt Nam thay cho 00:00 UTC. (3) Ngưỡng của luật đếm tối đa 500. (4) Lỗi danh sách sự kiện ở việc mở 2 sửa trong PR riêng, trước khi viết mã Phase 3. Sửa theo: mục 1.3, 3.4, 8.1, 12–14, việc mở 1, 2, 6, 10; 04.3 v0.14, ADR 0001, 0011, 0013, 06.4, GLOSSARY, kế hoạch và README của thư mục. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên. Chưa sửa theo: 04.2 mục 11 (chờ đội Agent); 06.1, LLD 9.1 và `scripts/lab-restore.sh` về việc dừng Detection engine khi khôi phục (bước 4 của mục 14).

**Thay đổi 22/12/2026** Theo LLD [06.19](19-alert-management.md) đã duyệt (người dùng, 22/12/2026), 04.3 v0.15. (1) Bản tin `alert` thêm danh sách bản cài, đối tượng tìm được, mô tả luật; `edr.source` đổi nghĩa thành nơi phát hiện. (2) Sổ khớp lưu nhóm lúc nhận, `ListMatches` chỉ trả dòng thuộc phạm vi người gọi. (3) Bản cài mới vẫn được báo khi cảnh báo đã chạm trần 1.000 kết quả. Sửa theo: mục 4.2, 4.4, 5, 6.2, 8.1, 8.2, 10, 13, 14, việc mở 7, 8 và 11. Chưa sửa theo: câu lọc và câu đếm ở mục 4.4, 4.5 chưa trả đối tượng và `disposition_id`, sửa cùng mã ở bước 5 (việc mở 11).

**Thay đổi 22/12/2026** Theo hợp đồng bản tin vừa viết ([06.19 mục 3.1](19-alert-management.md)). (1) Bảng tên trường của thực thể: luật không khai trường nào thì bản tin vẫn phải ghi `edr.agent_id`. (2) `pending_agents` đầy thì giữ bản cài mới nhất của mỗi nhóm trước. Sửa theo: mục 5, 8.1, 14. Chưa sửa theo: không có.

**Thay đổi 22/12/2026** Triển khai bước 2 của mục 14: `internal/eventread`, Event Search đọc kho qua gói này. (1) `ByID` nhận ID dạng chuỗi như hợp đồng Event Search đang dùng, không có kiểu riêng. (2) Thêm hai lỗi có tên: `ErrNotFound` và `ErrQueryTimeout`. (3) `Open` cũng từ chối phạm vi có giờ lấy nằm sau giờ của lượt đọc, vì đồng hồ máy vừa lùi thì không biết phạm vi cũ hay mới. Sửa theo: dòng trạng thái, mục 9, 14; hướng dẫn đọc Phase 2. Chưa sửa theo: `Slice`, `Scan`, `Horizon` làm ở bước 3–5.

**Thay đổi 22/12/2026** Triển khai bước 3 của mục 14: migration `00002_phat_hien.sql` và tài khoản `edr_detection`, không đổi thiết kế. (1) Đo lại lúc kho đặt `ingest_time`, với lô một khối như Event sink gửi: sau khi nhận hết thân yêu cầu, lúc bắt đầu xử lý khối dữ liệu. Client gửi chậm không tạo ra dòng hiện muộn; kho ghi chậm thì có. (2) View tính `horizon` từ `store_now` thay vì gọi `now64` lần nữa: hai lần gọi trong một câu lệch nhau 1 ms ở 168 trên 4.000 lần đọc thử, khi đó mốc muộn hơn giờ kho. (3) `internal/eventread.Horizon` chuyển sang bước 4, làm cùng mã đầu tiên dùng tới nó. Sửa theo: dòng trạng thái, mục 4.1, 4.3, 14; 06.4 mục 4. Chưa sửa theo: `Slice`, `Scan`, `Horizon` làm ở bước 4–5.

**Thay đổi 22/12/2026** Triển khai sổ khớp, phần đầu bước 4 của mục 14: `internal/detectionengine/ledger` và migration PostgreSQL `00001_luat_va_so_khop.sql`. (1) Giờ gửi đã hẹn không bị tính lại khi có kết quả mới; tính lại mỗi lần thì khi đồng hồ PostgreSQL vừa lùi, cuộc tấn công có kết quả mỗi giây đẩy giờ gửi đi mãi. (2) Luật đã chạm trần cuối của ngày thì mọi lát sau đó, kể cả lát không có kết quả, vào cùng một khoảng trống `overflow`. (3) Mức độ OCSF ngoài 0–6, gồm 99, thành trung bình. (4) Bằng chứng lấy một sự kiện của mỗi bản cài trước. (5) Lát rỗng không xoá số lần lỗi. (6) `ledger` có thêm `Lot.Slice`, `Transient` và lỗi `ErrStoreClockBack`. (7) Giao dịch im lặng quá 30 giây thì PostgreSQL tự huỷ: review độc lập chỉ ra máy mất điện giữa giao dịch giữ khoá hơn 2 giờ, không phải 2 phút. (8) Mốc an toàn phải hỏi sau khi nhận lô. Sửa theo: dòng trạng thái, mục 3.4, 4.2, 4.7, 6.1, 6.2, 6.3, 8.1, 9, 11, 13, 14. Chưa sửa theo: khung dịch vụ và phần dừng khi khôi phục của bước 4.

**Thay đổi 22/12/2026** Triển khai khung dịch vụ, phần cuối bước 4 của mục 14: `cmd/edr-detection-engine`, danh tính nội bộ, service trong lab, `scripts/lab-restore.sh` dừng Detection engine cùng ba dịch vụ kia. (1) `/readyz` kiểm PostgreSQL, mốc đọc của kho và `GetUplinkHolds`: thiếu một trong ba thì không luật nào chạy được. (2) Tên trong chứng chỉ là `detection-engine`, cùng kiểu với các dịch vụ khác, thay cho `edr-detection-engine`. (3) Bảng biến thêm `…_CLICKHOUSE_CA_FILE` và ba biến `…_INTERNAL_*`. Sửa theo: dòng trạng thái, mục 10, 12, 14, 15 (việc mở 12); 06.1, 06.11, 06.23, LLD 9.1 và hướng dẫn đọc Phase 2 về danh sách dừng và bên gọi `GetUplinkHolds`. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên, và phần còn lại về `scripts/lab-restore.sh` của dòng duyệt LLD. Chưa sửa theo: `…_MAX_MATCHES` và các số đo khác của mục 12 làm cùng câu đọc kho ở bước 5; 04.2 mục 11 (chờ đội Agent).

**Thay đổi 23/12/2026** Theo grill Phase 3 (người dùng, 23/12/2026; bảng Q1–Q22 ở [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md)). **Đã chốt:** (1) "Ngày" của hai trần theo ngày bắt đầu 03:00 giờ Việt Nam như cửa sổ gộp, thay cho ngày UTC (Q12). Sửa theo: mục 4.2, 5, 10, 12, 13. (2) Bật một luật chưa từng chạy thử phải xác nhận (Q9). Sửa theo: mục 3.2, 5, 10, 13. (3) Chạy lại luật đang tạm dừng thì hỏi ngay có quét bù không; chưa trả lời thì khoảng trống vẫn hiện (Q14). Sửa theo: mục 3.2. (4) IoC đối chiếu bằng lượt quét, đối chiếu lùi tối đa 7 ngày, tạo cảnh báo thật (Q13, Q18). Sửa theo: mục 1.2, 7, việc mở 5. (5) Ba kịch bản tức thời là luật mẫu, không phải điều kiện nghiệm thu; luật SQL của gói có ký chờ Phase 6 (Q6). Sửa theo: mục 3.4, 14, việc mở 4. (6) Ca lab của bước 5 dùng luật `certutil`, vì bước này chưa có luật đếm (Q1). Sửa theo: mục 13, 14. Cách làm của (1) và (2) **đã chốt** (người dùng, 23/12/2026, khi duyệt PR #5). Chưa sửa theo: mã trên nhánh `phase3/detection-engine` còn tính ngày UTC và chưa có cột `trialled_at`.

**Thay đổi 23/12/2026** Sổ khớp tính trần ngày theo ngày phát hiện bắt đầu 03:00 giờ Việt Nam, bảng `rule` có cột `trialled_at`; không đổi thiết kế. Sửa migration `00001_luat_va_so_khop.sql` tại chỗ, vì tệp này chưa có trên `main`. Ca kiểm: `TestDailyLimitsResetAtGroupStart`. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên. Chưa sửa theo: chưa có mã nào ghi `trialled_at`, làm ở bước 7 và 8.

**Thay đổi 23/12/2026** Triển khai phần đọc kho của bước 5 ở mục 14: `internal/pipe` phần điều kiện và `eventread.Scan` cho luật lọc. (1) Mục 3.3 ghi rõ thứ tự ưu tiên của `NOT`, `AND`, `OR`, cách viết dấu nháy và khác biệt giữa `!=` với `NOT`. (2) `Compile` nhận danh sách trường thực thể; tham số `use` thêm vào ở bước 6, khi có luật đếm. `Scan` nhận trần M làm tham số. (3) Câu lọc trả `disposition_id` và đối tượng theo từng lớp sự kiện, chốt bảng trường nguồn của việc mở 11. (4) Luật vượt M chỉ gửi về một dòng. Trước đó, khi đo lại, 5.001 dòng của một luật quá rộng đã vượt 4 MiB và làm cả lô bị coi là quá nặng. Sửa theo: dòng trạng thái, mục 3.3, 4.4, 4.7, 9, 14, việc mở 11; ví dụ ở 06.19 mục 3.1; spec Phase 3. Chưa sửa theo: câu đếm ở mục 4.5 chưa trả đối tượng và `disposition_id`, sửa cùng mã ở bước 6.

**Thay đổi 23/12/2026** **Đã chốt** (người dùng, 23/12/2026): Detection engine dùng hai cặp khoá nội bộ riêng, một để gọi service khác và một để nhận lời gọi. Sửa theo: việc mở 12. Chưa sửa theo: mục 10 và 12, sửa cùng mã ở bước 7.

**Thay đổi 23/12/2026** Triển khai phần (b) của bước 5 ở mục 14: vòng chạy luật lọc, gửi outbox, luật `certutil` và fixture của Agent giả lập; không đổi thiết kế. Các lựa chọn nhỏ mà bản trước chưa nói: (1) Luật mẫu do lệnh `seed` tạo, chạy bằng một job của Compose sau migration, vì mốc đầu của luật theo đồng hồ của kho. Luật đã có thì giữ nguyên. Sửa theo: mục 3.4, 12. (2) Mọi lỗi của `Parse` và `Compile` mang `pipe.ErrInvalid`, sổ khớp xếp vào lỗi của luật. Sửa theo: mục 6.3, 9. (3) `ledger` có thêm `Publish`, `Backlog`, `Seed`, `Collectors`, `FaultCode` và `Backoff`. Sửa theo: mục 9. (4) Vòng chạy hỏi việc lại sau 200 ms khi rảnh, mỗi lượt tối đa 90 giây. Sửa theo: mục 9. (5) Redpanda không nằm trong `/readyz`. Số đo trạng thái được tính lúc Prometheus hỏi. Sửa theo: mục 12. (6) Ca lab 1–3 nằm ở `make lab-smoke`. Sửa theo: mục 13, 14. (7) Dọn dẹp mỗi giờ ở mục 5 chưa thuộc bước nào của mục 14. Sửa theo: việc mở 13. Chưa sửa theo: goroutine cho luật đếm, quét bù và chạy thử ở mục 9, số đo `edr_detection_compact_reads_total` ở mục 12, làm ở bước 6 và 8.

**Thay đổi 23/12/2026** Tìm được khi điều tra bài test mô hình của sổ khớp (`TestModel`): test lùi đồng hồ kho giả mà không xét có lượt quét nào thấy được, nên hỏng ngẫu nhiên; lỗi ở test, không đổi mã sản phẩm và không đổi thiết kế. (1) Mục 4.1 ghi thêm trường hợp thứ tư mà bước lùi đồng hồ không tự xử lý đủ. Sửa theo: mục 4.1, việc mở 15. Chưa sửa theo: cách phát hiện đồng hồ lùi, chờ quyết ở việc mở 15.

**Thay đổi 23/12/2026** **Đã chốt** (người dùng, 23/12/2026), khi duyệt đợt 1. (1) Dọn dẹp mỗi giờ làm trong đợt 2 (ticket 12). Sửa theo: việc mở 13. Chưa sửa theo: mục 9 và 14, sửa cùng mã. (2) Vòng gửi outbox được thử lại không giới hạn với lỗi tạm thời. Sửa theo: việc mở 14, `CODING_STANDARDS.md`. (3) Đồng hồ kho lùi mà không luật nào đang quét thấy được sửa trước khi có nút tạm dừng (ticket 10). Sửa theo: việc mở 15. Chưa sửa theo: mục 4.1, 6.1 và 6.4, sửa cùng mã.

**Thay đổi 23/12/2026** Sửa lỗi tìm được khi review nhánh tích hợp của đợt 1: bản tin mà Redpanda không bao giờ nhận được (quá lớn, bị broker coi là sai) giữ đầu outbox và được thử lại mãi. (1) Bản tin như vậy được ghi log, đếm và bỏ qua tới khi Detection engine khởi động lại; dòng outbox không bị xoá hay đánh dấu. Không đổi lược đồ, **đề xuất của người viết, chưa chốt**. Sửa theo: mục 9, 11, 12, việc mở 14. Chưa sửa theo: ngoại lệ ở `CODING_STANDARDS.md` cho vòng thử lại của lỗi tạm thời, chờ quyết ở việc mở 14.

**Thay đổi 23/12/2026** Triển khai bước 6 của mục 14, luật đếm (người dùng, 23/12/2026, giao ticket 07 của đợt 2): phần `stats count by` của `internal/pipe`, câu đếm trong `eventread.Scan`, goroutine cho làn luật đếm. Những chỗ khác bản đã duyệt là **đề xuất của người viết, chưa chốt**. (1) `Compile` nhận cửa sổ thay cho tham số chọn loại luật; cửa sổ 0 là luật lọc. Luật đếm phải có cửa sổ, đúng một đoạn `stats`, và trường thực thể đúng là trường sau `by`. Sửa theo: mục 3.3, 9. (2) Câu đếm gộp theo đúng biểu thức thực thể của `pipe` (chữ thường, địa chỉ bỏ tiền tố `::ffff:`), không theo cột thô. Sự kiện được trả mang đối tượng và `disposition_id` như câu lọc, đọc ở bước riêng sau khi đã chọn. Trần ngữ cảnh khi đọc gọn tính theo số sự kiện ít nhất làm luật khớp, tức N + 1. Sửa theo: mục 4.4, 4.5, 4.7, việc mở 11. (3) Một lô chỉ có một luật đếm. Sửa theo: mục 9. (4) Ca lab 6 chèn luật bằng SQL, vì chưa có API tạo luật. Sửa theo: mục 13. Sửa theo thêm: dòng trạng thái, mục 4.2, 14; README của thư mục; 04.3 mục 1, 8.1, 9.10 và sơ đồ luồng phát hiện. Chưa sửa theo: sổ khớp chưa đặt `Slice.Compact` nên vòng chạy chưa đọc gọn (bước 8); quét bù khoảng trống của luật đếm làm ở bước 8.

**Thay đổi 23/12/2026** Triển khai phần xem của bước 7 ở mục 14 (ticket 08 của đợt 2, trong phạm vi Phase 3 đã thống nhất: người dùng, 23/12/2026, Q1–Q22 ở [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md)): RPC `ListRules` và `GetRule`, tuyến `/api/v1/rules`, trang Luật chỉ đọc, cặp khoá nội bộ thứ hai. Các lựa chọn dưới đây là **đề xuất của người viết, chưa chốt**: (1) `RuleHealth` thêm `behind = 6`, do Detection engine tính bằng đồng hồ kho, vì trình duyệt không có đồng hồ đó. Sửa theo: mục 10. (2) Cặp khoá nhận lời gọi nằm ở thư mục con `server/` của cùng volume, nên volume đang chạy nhận được khi `internal-ca-init` chạy lại, không phải thêm volume. Sửa theo: mục 12. (3) Trang cảnh báo chỉ mở luật từ cảnh báo có nơi phát hiện là luật hoặc lớp bảo vệ trên máy. Sửa theo: mục 10, việc mở 16. Khối Protobuf của mục 10 tách làm hai: khối đầu chép từ `proto/` và được `make proto-sync` đối chiếu, khối sau giữ phần chưa làm. Dòng này giải quyết phần "Chưa sửa theo: mục 10 và 12" của dòng chốt hai cặp khoá. Sửa theo: dòng trạng thái, mục 10, 12–14, việc mở 12 và 16; 04.3, 06.23, README của thư mục. Chưa sửa theo: các RPC ghi và kiểm toán của mục 10 (ticket 09, 10); lý do và đoạn giờ của từng khoảng trống trên trang Luật ở mục 7 (ticket 12).

**Thay đổi 23/12/2026** Triển khai phần viết của bước 7 ở mục 14 (người dùng, 23/12/2026, giao ticket 09): RPC `CreateRule`, `AddRuleVersion`, `CheckQuery`, ba tuyến ghi ở API Gateway và trang soạn luật; không đổi lược đồ. Những chỗ bản đã duyệt chưa nói là **đề xuất của người viết, chưa chốt**: (1) Nội dung sai trả `QUERY_INVALID` hoặc `CONTENT_INVALID` kèm mọi chỗ sai một lượt; truy vấn quá 8.192 ký tự cũng là một chỗ sai (`QUERY_TOO_LONG`). Sửa theo: mục 10. (2) Ba tuyến REST và mã HTTP của từng lỗi. Sửa theo: mục 10. (3) Mọi yêu cầu ghi bị từ chối có một dòng kiểm toán kèm lý do, `CheckQuery` thì không. Sửa theo: mục 10. (4) Luật đếm không nhận "mỗi sự kiện một cảnh báo", nên không lưu được `group_by = 'event'`; trường thực thể để trống thì server điền trường sau `by`. Sửa theo: mục 10. (5) Sửa luật đặt lại `failures` và `last_error`, để bản sửa chạy ngay chứ không chờ giờ thử lại. Sửa theo: mục 3.2. (6) Giá trị mặc định của luật mới trên Console. Sửa theo: mục 10. Khối Protobuf đầu của mục 10 chép lại từ `proto/`. Sửa theo thêm: dòng trạng thái, mục 13, 14; 04.3 mục 1, 8.1, 9.10 và 11. Chưa sửa theo: đổi chế độ (ticket 10); `DeleteRule` chưa thuộc ticket nào; quét bù phần đã lỗi sau khi sửa luật (ticket 12).

**Thay đổi 23/12/2026** Triển khai phần đổi chế độ của bước 7 ở mục 14 (người dùng, 23/12/2026, giao ticket 10 của đợt 2): RPC `SetRuleMode`, tuyến `POST /api/v1/rules/{rule_id}/mode`, nút đổi chế độ ở trang chi tiết luật; không đổi lược đồ. Phát hiện đồng hồ kho lùi bằng mốc cao nhất của mọi luật làm theo việc mở 15 **đã chốt**. Những chỗ bản đã duyệt chưa nói là **đề xuất của người viết, chưa chốt**: (1) Các bước đổi chế độ được làm; chạy lại đặt `failures`, `last_error` về rỗng; không có khoảng trống khi mốc an toàn chưa qua mốc cũ. Sửa theo: mục 3.2. (2) Ngoài lúc nhận việc, so mốc cả ở một vòng canh mỗi giây (cho lúc không lô nào được nhận) và trước khi bật hay chạy lại luật; lùi mốc xong thì trả việc của lô. Sửa theo: mục 4.1, 6.1, 6.4, 9, việc mở 15. (3) Luật nào chiếm chỗ trong trần, kiểm lúc nào, xếp hàng bằng khoá gì. Sửa theo: mục 4.7, 11. (4) Mã lỗi và hành động kiểm toán của việc đổi chế độ; hạn 3 giây khi đọc mốc an toàn; `Rule` thêm `resume_mode = 9`. Sửa theo: mục 10, 11. Sửa theo thêm: dòng trạng thái, mục 13, 14; 04.3 mục 9.10. Chưa sửa theo: chạy thử trên dữ liệu cũ (ticket 11); quét bù và việc console hỏi ngay có quét bù không khi chạy lại (mục 3.2, ticket 12); xoá luật; ca lab 6 ở mục 13 vẫn chèn luật bằng SQL.

**Thay đổi 23/12/2026** Triển khai phần chạy thử trên dữ liệu cũ của bước 8 ở mục 14 (người dùng, 23/12/2026, giao ticket 11 của đợt 2): RPC `StartPreview`, `ListScans` và `ListMatches` (mới theo `scan_id`), làn chạy thử, bốn tuyến ở API Gateway, mục "Thử trên dữ liệu cũ" ở trang chi tiết luật, migration `00002_chay_thu.sql`. Những chỗ bản đã duyệt chưa nói là **đề xuất của người viết, chưa chốt**: (1) Khoảng thử, phiên bản và chế độ được thử, một lượt mỗi luật, cách đếm cảnh báo dự kiến. Sửa theo: mục 3.2. (2) RPC `CancelPreview`; khi nào lượt bị cắt, bị bỏ hay bị huỷ, và lượt nào tính là đã thử. Sửa theo: mục 3.2, 10, 11. (3) `scan_task` thêm `range_from` và `alerts`, `Scan` thêm ba trường 11–13; lượt thử ghi ID cảnh báo dự kiến vào `rule_match.alert_id`. Sửa theo: mục 5, 10. (4) Một goroutine riêng cho chạy thử, quét bù ở bước 8 dùng chung; số đo thời gian đọc thêm nhãn `type="preview"`. Sửa theo: mục 9, 12. Khối Protobuf đầu của mục 10 chép lại từ `proto/`. Sửa theo thêm: dòng trạng thái, mục 6.1, 13, 14; 04.3 mục 9.10. Chưa sửa theo: lát chạy thử đọc gọn (mục 4.2) làm cùng đọc gọn ở bước 8, hiện lát quá nặng ở mức 1 giây thì cắt lượt; `ListMatches` theo ba cách còn lại và phân trang; dọn kết quả và lượt thử cũ (ticket 12); 06.23 mục 3 và OpenAPI nháp chưa ghi bốn tuyến mới.

**Thay đổi 23/12/2026** Triển khai khoảng trống phát hiện, quét lại và dọn dữ liệu cũ của bước 8 ở mục 14 (người dùng, 23/12/2026, giao ticket 12 của đợt 2): RPC `ResolveGap` và `StartRescan`, hai tuyến ở API Gateway, mục "Khoảng trống phát hiện" và hộp hỏi quét bù trên Console, quét bù chạy chung goroutine với chạy thử, việc dọn mỗi giờ; không đổi lược đồ. Dọn mỗi giờ theo việc mở 13 **đã chốt**. Những chỗ bản đã duyệt chưa nói là **đề xuất của người viết, chưa chốt**: (1) `RuleHealth` thêm `unscanned_seconds = 7` cho câu "còn 3 giờ chưa quét". Sửa theo: mục 7, 10. (2) Chỉ đoạn `waiting` quyết được; lý do bỏ qua tối đa 500 ký tự; quét lại chỉ cho luật Chạy thử và Bật, trong thời hạn lưu và trước mốc; mã lỗi, hành động kiểm toán. Sửa theo: mục 7, 10, 11. (3) Sửa luật thì khoảng trống đang chờ thử lại được chạy ngay. Sửa theo: mục 3.2. (4) Cách ghi `expired` và khi nào đoạn chờ thành `lost`. Sửa theo: mục 7. (5) Dọn lúc khởi động rồi mỗi giờ, mỗi lúc một tiến trình; lỗi thì thử lại sau 5 phút. Sửa theo: mục 5, 9. Khối Protobuf đầu của mục 10 chép lại từ `proto/`. Sửa theo thêm: dòng trạng thái, mục 12–14, việc mở 13; 04.3 mục 9.10. Dòng này giải quyết các phần "Chưa sửa theo" ghi ticket 12 của những dòng trên, phần quét bù khoảng trống của luật đếm, và phần dọn dẹp ở mục 9 và 14 của dòng duyệt đợt 1. Chưa sửa theo: quét bù phải đọc gọn thì tạo dòng `overflow` mới (mục 7), làm cùng đọc gọn; `DeleteRule`; 06.23 mục 3 và OpenAPI nháp chưa ghi hai tuyến mới.

**Thay đổi 23/12/2026** Triển khai đọc gọn của bước 8 ở mục 14 và kiểm các trần khi bị tấn công dồn dập (người dùng, 23/12/2026, giao ticket 13 của đợt 2): đọc gọn cho luật đang chạy, quét bù và chạy thử, số đo `edr_detection_compact_reads_total`; không đổi lược đồ. Những chỗ bản đã duyệt chưa nói là **đề xuất của người viết, chưa chốt**: (1) Khi nào đọc gọn, áp cho loại việc nào, đoạn đọc kéo tới đâu, khi nào tính lỗi; sau đọc gọn `slice_seconds` còn 1, và luật ở lát 1 giây chạy riêng. Sửa theo: mục 3.2, 4.2, 6.1, 7. (2) Câu lọc đọc gọn lấy 5 sự kiện mới nhất của mỗi thực thể, không lấy theo `event_id`. Sửa theo: mục 4.4. (3) Nhãn `type` của số đo đọc gọn là làn. Sửa theo: mục 12. (4) Lát đọc gọn nối vào khoảng trống `overflow` kết thúc trước nó không quá 1 phút. Sửa theo: mục 6.2. Sửa theo thêm: dòng trạng thái, mục 14; 04.3 mục 9.10. Dòng này giải quyết hai phần "Chưa sửa theo" còn lại: lát chạy thử đọc gọn (dòng ticket 11) và quét bù phải đọc gọn thì tạo dòng `overflow` mới (dòng ticket 12). Chưa sửa theo: cảnh báo hệ thống "chưa phủ hết" khi đọc gọn (mục 8.3), làm ở ticket 14.

**Thay đổi 23/12/2026** Triển khai cảnh báo hệ thống của bước 8 ở mục 14 (người dùng, 23/12/2026, giao ticket 14 của đợt 2): luật "Tình trạng phát hiện", sáu tình huống của mục 8.3 và liên kết từ cảnh báo tới luật đang gặp sự cố; không đổi lược đồ, hợp đồng bản tin hay RPC. Những chỗ bản đã duyệt chưa nói là **đề xuất của người viết, chưa chốt**: (1) Detection engine tự tạo luật lúc khởi động với ID cố định; tên, điểm rủi ro, hành động kiểm toán. Sửa theo: mục 3.4. (2) Mỗi cặp tình huống và đối tượng là một cảnh báo trong một cửa sổ gộp. Sửa theo: mục 8.1. (3) Lần thấy sự cố rơi vào giờ cooldown thì bỏ, không hẹn gửi sau. Sửa theo: mục 8.3. (4) Điều kiện để từng tình huống được coi là đang xảy ra, kể cả những việc người dùng tự làm không tính. Sửa theo: mục 8.3. (5) Console mở luật đang gặp sự cố từ thực thể `edr.rule_id` (việc mở 16, phần (b): **đã đưa vào bản nháp, chưa chốt**). Sửa theo: mục 10, việc mở 16. Sửa theo thêm: dòng trạng thái, mục 11, 13, 14; 04.3 mục 9.10. Dòng này giải quyết phần "Chưa sửa theo" của dòng đọc gọn ở trên (cảnh báo "chưa phủ hết"). Chưa sửa theo: ca lab cho cảnh báo hệ thống ở mục 13.

**Thay đổi 23/12/2026** Sửa theo review code và review đối chiếu spec của đợt 2. Người dùng chưa duyệt dòng này: các lựa chọn dưới đây đều là **đề xuất của người viết, chưa chốt**. (1) Đọc gọn không còn báo lỗi khi quá nhiều thực thể: mỗi luật được trả tối đa M kết quả, chia đều giữa các thực thể, mỗi thực thể tối đa 5, trong phần phản hồi của luật; đoạn đó vẫn thành khoảng trống `overflow`. Sửa theo: mục 3.2, 4.2, 4.4, 4.5. (2) Cảnh báo gộp theo cửa sổ của giờ phát sinh từng sự kiện, để một lát đọc qua ranh giới 03:00 không dồn hai cửa sổ vào một cảnh báo. Sửa theo: mục 8.1. (3) Phần của đoạn chưa quét đã quá thời hạn lưu ngắn nhất được ghi là đã mất và báo cảnh báo tình trạng; cảnh báo đang gộp giữ 90 ngày tính từ lần gửi cuối; một bước dọn lỗi không chặn các bước sau. Sửa theo: mục 5, 7, 8.3. (4) Quét bù hay bỏ qua một khoảng trống phải gửi kèm đoạn người quyết đang thấy, đoạn đã đổi thì bị từ chối; danh sách việc quét bị cắt ở 200 dòng thì báo. Sửa theo: mục 10. (5) Mỗi bản chỉ hỏi mốc an toàn một câu một lúc, câu đó chạy không quá 5 giây; trần truy vấn đồng thời của `edr_detection` từ 8 lên 12, vì một bản đã có thể vượt 8 khi Console cùng hỏi. Sửa theo: mục 4.3. (6) Khoảng trống được quét khi luật đang Chạy thử vẫn không sinh cảnh báo, như mục 7; câu chữ ở Console sửa cho đúng và đề xuất cách khác ghi ở việc mở 17. Số đếm trên mọi nhóm Máy và việc tài khoản bị giới hạn nhóm không thấy cảnh báo tình trạng giữ nguyên, ghi ở việc mở 18 và 19. Sửa theo: mục 15. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** **Đã chốt** (người dùng, 24/12/2026), khi duyệt đợt 2. (1) Khoảng trống sinh ra lúc luật đang bật cảnh báo chỉ được quét khi luật đang bật cảnh báo. Sửa theo: mục 5, 7, 10, việc mở 17. (2) Luật đếm vừa bật vẫn đếm cả sự kiện trước lúc bật còn trong cửa sổ đếm, giữ như bản đang chạy. Sửa theo: mục 3.2; [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md), Q10 của Phase 3. (3) `matches_today`, `matches` và `alerts` chỉ tính nhóm Máy người gọi được xem. Sửa theo: mục 5, 6.2, 10, việc mở 18. (4) Tài khoản bị giới hạn nhóm xem được cảnh báo tình trạng nhưng không đổi được trạng thái. Sửa theo: mục 8.3, 10, việc mở 19; [06.19](19-alert-management.md) mục 5.2, 6.1. (5) Các lựa chọn khác của đợt 2 còn ghi là đề xuất được giữ, và được đánh dấu lại tại chỗ; dòng này giải quyết phần "Người dùng chưa duyệt" của dòng trên. Chưa sửa theo: không có. Việc còn lại ghi ở việc mở 20.

**Thay đổi 24/12/2026** Ticket 15 của đợt 3, phần đầu bước 9 (người dùng, 24/12/2026: giao các ticket còn lại của đợt và duyệt trước thay đổi LLD đi kèm). (1) Engine tự tạo hai luật chuyển thẳng; các giá trị bản trước chưa nói là **đề xuất của người viết, chưa chốt**. (2) `seed` tạo đủ ba luật mẫu; mô tả luật `mscfile` ghi giới hạn chỉ bắt được một phần. (3) Nơi phát hiện `endpoint` gắn với đúng luật "Cảnh báo tại máy", không còn với mọi luật `system` có truy vấn. Sửa theo: mục 3.4, 14; 06.19 mục 6.4, 9.1; 04.3 mục 9.10, 9.12. Chưa sửa theo: đo tải.

**Thay đổi 24/12/2026** Ticket 18 của đợt 3 (người dùng, 24/12/2026: giao các ticket còn lại của đợt và duyệt trước thay đổi LLD đi kèm). (1) `ListMatches` nhận thêm `alert_id` (có phân trang) và `event_id`; `Match` thêm `rule_name`, `event_expires_at`. Sửa theo: mục 10; 06.19 mục 6.4, 06.23 mục 3, 04.3 mục 9.12. Chưa sửa theo: đo tải.

**Thay đổi 24/12/2026** Ticket 20 của đợt 3, phần đo tải của bước 9 (người dùng, 24/12/2026: giao các ticket còn lại của đợt và duyệt trước thay đổi LLD đi kèm). (1) Đo tải qua cả đường thật bằng bài `detection` của `make lab-load`: 50 luật lọc và 10 luật đếm, và đúng trần 200 và 50. (2) Trần số luật giữ nguyên, nay có số đo ở đúng trần. (3) Ghi nhận Vector ở bản đang ghim gửi lại HTTP 408; đặt giới hạn cho INSERT của Event sink là **đề xuất của người viết, chưa chốt**. Dòng này giải quyết phần “Chưa sửa theo: đo tải” của hai dòng ticket 15 và 18. Sửa theo: mục 4.7, 12, 14, 15 (việc mở 3, 9). Chưa sửa theo: LLD 9.1 (chờ quyết việc mở 3).

**Thay đổi 24/12/2026** Sửa lỗi tìm được khi review nhánh tích hợp của đợt 3 (người dùng, 24/12/2026: giao các ticket còn lại của đợt và duyệt trước thay đổi LLD đi kèm). (1) Hai luật chuyển thẳng được tạo độc lập, luật này lỗi không chặn luật kia. Sửa theo: mục 3.4. (2) Thêm việc mở 21. Sửa theo: mục 3.4, 15. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** **Đã chốt** (người dùng, 24/12/2026), khi đóng đợt 3. (1) Vòng tạo hai luật chuyển thẳng được thử lại không giới hạn. Sửa theo: mục 3.4, việc mở 21, `CODING_STANDARDS.md`. (2) `Ack` p95 chưa đạt ngưỡng của Phase 2 được ghi nhận cho Đợt 3. Sửa theo: mục 4.7. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 23 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md), theo [06.23 mục 8](23-danh-tinh-va-quan-tri.md#8-kiểm-toán-gom-phase-3-đợt-4) đã duyệt (người dùng, 24/12/2026): Detection engine gửi bản sao bản ghi kiểm toán của nó lên topic `audit`. Sửa theo: mục 12. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 29 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md): văn phạm đầy đủ của `internal/pipe` nay ở [LLD 9.9](09-09-tra-cuu-nang-cao.md) đã duyệt (người dùng, 24/12/2026). (1) Mục 3.3 dẫn sang đó. (2) Mục 4.4: bí danh đối tượng mang tiền tố `obs_` vì migration kho `00003` thêm cột `file_path`. Sửa theo: mục 3.3, 4.4. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Theo [LLD 17](17-ioc.md) đã duyệt (người dùng, 24/12/2026), Đợt 6 của Phase 3. (1) Thêm luật đi kèm "Đối chiếu IoC" với ngôn ngữ `ioc`, chạy trên làn riêng. (2) Khoảng trống lý do `ioc` chạy ngay và không ghi `expired`. (3) Đóng việc mở 5. Sửa theo: mục 3.4, 4.2, 5, 6.1, 7, việc mở 5. Chưa sửa theo: DDL ở mục 5 không chép lại phần của migration `00006_ioc.sql` (ở 17 mục 3.3); ba RPC IoC đầu tiên đã vào khối Protobuf ở mục 10 (ticket 38); RPC thu hồi, loại trừ, xoá danh sách thêm ở ticket 39.

**Thay đổi 24/12/2026** Ticket 39. (1) Năm RPC thu hồi, loại trừ và xoá danh sách IoC. Sửa theo: khối Protobuf ở mục 10, giải quyết phần "thêm ở ticket 39" của dòng trên. Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Ticket 20 của Phase 5 (tự duyệt, 28/12/2026): khối Protobuf ở mục 10 thêm phần tệp STIX của [06.17 mục 25.1](17-ioc.md#251-phần-thêm-vào-detection_engineproto): `IocFileFormat`, `ImportIocListRequest.format`, `skipped_examples`, ba trường mới của `IocImportSummary` và `IocSkipCount`. Sửa theo: mục 10. Chưa sửa theo: không.

**Thay đổi 28/12/2026** Theo ticket 22 của Phase 5 (tự duyệt, 28/12/2026; [LLD IoC mục 20–22](17-ioc.md#20-dữ-liệu)): hai RPC của danh sách nguồn, `IocList.source_id`, gộp việc đối chiếu lùi và chạy lần lượt. Sửa theo: mục 6.1, 7, 10. Chưa sửa theo: không.

**Thay đổi 29/12/2026** Theo ticket 24 của Phase 5 ([Đ53 của LLD IoC](17-ioc.md#23-thu-hồi-ở-danh-sách-của-nguồn-q10-đ53), người dùng, 29/12/2026): `RevokeIocRequest.list_id` để thu hồi riêng ở danh sách của nguồn, `IocEntry.source_id` (tự duyệt, 29/12/2026). Chú thích của `DeleteSourceIocList` chép lại theo `.proto`: `actor` vắng là lượt gọi lại (ticket 26). Sửa theo: mục 10. Chưa sửa theo: không.

**Thay đổi 29/12/2026** Theo vòng hỏi Phase 6 (người dùng, 29/12/2026, Q7 Phase 6): gói luật có ký chỉ dùng ngôn ngữ pipe, bỏ luật SQL và hộp cát. Sửa theo: mục 1.2, việc mở 4. Chưa sửa theo: giá trị `sql` ở cột `language` của `rule_version`, phần nhập gói luật; viết ở phần bổ sung của LLD này trong Phase 6.

**Thay đổi 30/12/2026** Theo [06.20 mục 8.3 và 9.4](20-update-service.md#83-gói-luật-sang-detection-engine) (tự duyệt, 30/12/2026): Detection engine nhận gói luật qua `RulePackageService`, và trần nhận thông điệp gRPC tăng từ 17 MiB lên 21 MiB. Chưa sửa theo: bộ xử lý hai RPC, thứ tự xét tình trạng của gói, và chú thích "server nhận 17 MiB" ở mục 10; viết ở phần gói luật của LLD này (ticket 21) và sửa cùng mã của ticket 22.

**Thay đổi 30/12/2026** Thêm phần gói luật (tự duyệt, 30/12/2026, sau ba vòng review độc lập; ticket 21 của [Phase 6](../../.scratch/phase-6-cap-nhat-bao-cao/spec.md)); chưa có mã. (1) Khuôn `rules.json`, bản xem trước, áp dụng và gỡ gói; bảy điểm Đ ở mục 16.2. (2) Migration `00008` bỏ giá trị `sql` khỏi `rule_version` (Q7). (3) Trang Luật phân trang. Sửa theo: mục 1.2, 3.2, 5, 16–31; 04.3 v1.43, 06.20, 06.23, README của thư mục, ticket 22, 23, 24, 35. Dòng này giải quyết phần "Chưa sửa theo" của hai dòng 29/12 và 30/12 ở trên về giá trị `sql`, phần nhập gói, bộ xử lý hai RPC và thứ tự xét tình trạng. Chưa sửa theo: chú thích "server nhận 17 MiB" và khối Protobuf đầu ở mục 10, sửa cùng mã của ticket 22–24.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 22 của Phase 6): nhận gói, xem trước, áp dụng và thẻ Gói luật đã có mã. Không câu SQL, thông điệp hay bước nào của mục 18–22 phải đổi. (1) `blocked` trong JSON có thêm giá trị `unknown`, để API Gateway bản cũ không coi một lý do chặn mới là áp dụng được. Sửa theo: mục 24.3. (2) Chữ trên trang: chế độ ghi "Bật cảnh báo" như trang Luật; lời của `RULE_PACKAGE_CHANGED`; cách xử lý khi chưa biết đã áp dụng xong chưa, có nút **Kiểm tra lại**. Phần nào của bảng mục 25 thuộc ticket 23 và 24 được ghi rõ. Sửa theo: mục 25. (3) Số đo trên mã thật và những ca đã chạy. Sửa theo: mục 31. (4) Việc để lại cho ticket 23, 24 và 35. Sửa theo: mục 29; 04.3 v1.51, 06.20, 06.23, OpenAPI nháp, README của thư mục. (5) Chú thích "server nhận 17 MiB" thành 21 MiB. Sửa theo: mục 10, 06.17 mục 19. Điểm này, cùng hai RPC nhận gói, giải quyết phần "Chưa sửa theo" của hai dòng 30/12/2026 ở trên, trừ khối Protobuf đầu ở mục 10. Chưa sửa theo: khối đó và mục 24.2, sửa cùng mã của ticket 23 và 24.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 23 của Phase 6): đã kiểm việc lên phiên bản. Không câu SQL, thông điệp hay bước nào của mục 18–24 phải đổi; mọi hành vi đã có từ ticket 22. (1) Các ca G8, G9, G10, G12, phần áp dụng của G14 đã chạy trên mã thật; G10 và G14 còn phần gỡ. Sửa theo: mục 28, 31. (2) Cột nguồn, các nhãn ở trang Luật, `RulePackageLink` và `RuleVersion.package_version` chuyển từ ticket 23 sang ticket 24, vì cùng sửa trang Luật. Sửa theo: phần đầu mục 16, mục 24.2, 25, 29. Chưa sửa theo: không.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 24 của Phase 6): gỡ gói và trang Luật đã có mã. Không câu SQL, thông điệp hay bước nào của mục 23 và 24 phải đổi. (1) `RulePackageLink`, `RuleVersion.package_version` và các nhãn gói ở trang Luật, chuyển sang từ ticket 23 như dòng trên, đã có mã. (2) Bộ lọc và chuỗi tìm nằm trên URL; danh sách đang hiện luật Nháp bị ẩn có nút **Ẩn**. (3) Hộp **Gỡ** giữ tình trạng người dùng thấy lúc bấm, và bấm lại được khi mất câu trả lời. (4) Tệp của gói đã gỡ rời kho theo cơ chế tự xoá của ticket 23; phần gỡ của G10, G14 và của ca 22d ở 06.20 mục 15 đã chạy. Sửa theo: mục 10, 16, 24.2, 25, 29, 31; 06.20 mục 15; 06.23 mục 3, [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml), 04.3 mục 9.10. Chưa sửa theo: không.

## 1. Mục tiêu và ranh giới

Detection engine đọc sự kiện đã lưu trong ClickHouse, so với các luật đang bật và gửi cảnh báo lên topic `alert`. Alert Management nhận topic đó, lưu và cho SOC xử lý (06.19).

Việc khó không nằm ở câu so khớp. Nó nằm ở chỗ **không bỏ sót và không đếm lặp** khi Agent gửi bù, kho ghi chậm, tiến trình dừng giữa chừng hoặc ai đó sửa luật đúng lúc nó đang chạy. Một EDR lặng lẽ bỏ sót thì nguy hiểm hơn một EDR báo lỗi, vì SOC tưởng là không có gì.

### 1.1 Cam kết

| # | Cam kết | Nhờ đâu | Kiểm bằng |
| --- | --- | --- | --- |
| C1 | Sự kiện vào kho muộn vẫn được xét, dù Agent mất mạng nhiều ngày. | Quét theo giờ ghi kho, không theo giờ phát sinh (mục 4.2). | Ca gửi bù, mục 13 |
| C2 | Sự kiện do một lần ghi chậm không lọt sau mốc. | Mốc đọc an toàn lấy từ chính kho (mục 4.1). | Ca ghi kho chậm |
| C3 | Một sự kiện chỉ được tính một lần cho mỗi luật, kể cả khi lượt quét chạy lại. | Khoá chính của sổ khớp, ghi cùng giao dịch với việc dời mốc (mục 6.2). | Ca dừng trước commit, ca tranh chấp |
| C4 | Phần chưa quét được luôn hiện ra cho người dùng. | Bảng việc quét có dòng cho từng khoảng trống (mục 7). | Ca luật lỗi lặp |
| C5 | Cooldown chỉ hoãn cảnh báo, không làm mất. | Phần chờ gửi có giờ gửi bắt buộc trong PostgreSQL (mục 8.1). | Ca hết cooldown |
| C6 | Sự kiện đang bị chặn sau khôi phục không sinh cảnh báo. Gỡ chặn thì được xét lại. | Mỗi lần ghi so số thứ tự của phạm vi chặn (mục 4.6). | Ca gỡ chặn giữa lượt đọc |
| C7 | Luật không làm chậm hay chặn đường ghi sự kiện. | Luật chỉ đọc. Không có luật nào chạy bên trong lần INSERT (mục 1.3, dòng 1). | Ca luật lỗi khi đang ghi |

### 1.2 Phạm vi

| Trong 06.16 | Ngoài 06.16 |
| --- | --- |
| Luật lọc, luật đếm theo cửa sổ, chế độ, phiên bản, chạy thử | Văn phạm pipe đầy đủ, `sort`, `timechart`, truy vấn đã lưu: LLD 9.9 |
| Chuyển thẳng cảnh báo tại máy và `TamperEvent` | Nhập và đối chiếu IoC: 06.17, cũng trong Phase 3. IoC đi cùng đường quét với luật lọc; mục 7 chừa sẵn chỗ cho đối chiếu lùi |
| Gộp, cooldown, bản tin trên topic `alert` | Lưu cảnh báo, trạng thái, email, STIX/CEF: 06.19. Luật chuỗi "việc A rồi tới việc B trên cùng một Máy": chưa làm ở Phase 3 (Q3) |
| gRPC cho trang Luật | Luật SQL: đã bỏ, gói luật có ký chỉ dùng pipe (việc mở 4) |
| Nhận, xem trước, áp dụng và gỡ gói luật có ký (Phase 6, mục 16 trở đi) | Ký, nhập và cất gói: [06.20](20-update-service.md) |

### 1.3 Thay đổi 04.3 đi kèm

04.3 mục 18 yêu cầu sửa HLD trước khi LLD làm khác. Bảy thay đổi dưới đây **đã chốt** cùng LLD (người dùng, 22/12/2026) và đã đưa vào 04.3 v0.14.

| # | 04.3 v0.13 ghi | Từ v0.14 | Lý do |
| --- | --- | --- | --- |
| 1 | 9.10 phần B, 8.1, 12.2: mỗi luật tức thời là một materialized view trên `events`, ghi sang `signals`. | Bỏ view và `signals`. Luật tức thời là luật lọc quét mỗi giây bằng cùng đường đọc với luật theo lịch. | Thử trên ClickHouse 26.3: view luật gặp dữ liệu không ép kiểu được thì **INSERT của Event sink trả HTTP 400** dù dòng đã vào `events`, tức một luật sai làm tắc cả đường ghi. Thiết lập bỏ qua lỗi áp cho mọi view, kể cả view ghi chính. View cũng chạy trước khi loại bản sao và phạm vi chặn, nên vẫn phải đọc lại kho. Một lượt quét của 50 luật mất khoảng 0,1 giây (mục 4.7). |
| 2 | 9.10 bước 12, 12.2: ghi kết quả khớp vào `events`. | Kết quả khớp chỉ nằm trong PostgreSQL của Detection engine. Console lấy ID từ đây rồi mở nội dung ở Event Search. | Bỏ trùng cần khoá duy nhất và giao dịch, ClickHouse không có. Ghi thêm bản thứ hai thì phải giữ hai nơi khớp nhau và cấp quyền ghi kho cho Detection engine. Giải quyết 06.4 việc mở 2. |
| 3 | 9.10 bước 12: ghi topic `alert` xong mới đánh dấu đã khớp. | Ghi sổ khớp, cảnh báo và mốc trong một giao dịch, rồi gửi qua outbox. | Dừng giữa lúc ghi topic và lúc đánh dấu thì lượt sau đếm lặp. Outbox là cách ADR 0005 đã dùng ở Phase 1. |
| 4 | 9.10 bước 8: đọc tới "hiện tại trừ vài giây". | Đọc tới mốc an toàn do kho trả về. | Khoảng lùi đoán trước sẽ sai khi kho quá tải. Giải quyết 06.4 việc mở 4. |
| 5 | 9.10 bước 9: vượt M kết quả thì lấy mỗi thực thể một đại diện. | Vượt M thì giảm nửa lát trước. Lát ngắn nhất vẫn vượt thì đọc gọn, đánh dấu cảnh báo "chưa đủ" và để lại khoảng trống phát hiện (mục 4.2). | Sau khi dịch vụ dừng lâu, lát đầu dài nên dễ vượt M dù không có gì bất thường. |
| 6 | 12.3 và ADR 0011: khôi phục PostgreSQL của Agent Management thì dừng Agent Gateway, Agent Management và Event Search. | Thêm Detection engine vào danh sách dừng. | Phạm vi chặn được lập trong lúc dừng. Detection engine còn chạy sẽ kịp cảnh báo trên phần đáng lẽ bị chặn. |
| 7 | 9.10 bước 15: bảng khoảng trống phát hiện cho cửa sổ không xử lý được. | Giữ bảng này, dùng cho mọi phần chưa quét đủ: luật lỗi, đọc gọn, vừa gỡ chặn, tạm dừng, quét lại bằng tay, chạy thử. | Một cơ chế quét bù thay cho nhiều nhánh riêng (mục 7). |

Topic, container và ranh giới giữa các container giữ nguyên.

## 2. Ví dụ xuyên suốt

Hai luật chạy trên dữ liệu của máy KT-05 và một máy khác. Các mục sau dẫn lại ví dụ này.

**Luật lọc**, tức thời: `certutil` tải tệp từ mạng.

```text
class_uid=1007 activity_id=1 process.cmd_line="*certutil*" process.cmd_line="*urlcache*"
```

**Luật đếm**, chạy mỗi 60 giây: một IP đăng nhập sai quá 10 lần trong 10 phút.

```text
class_uid=3002 activity_id=1 status_id=2 | stats count by src_endpoint.ip | where count > 10
```

IP `192.0.2.10` dò mật khẩu từ 09:00. KT-05 ghi nhận 10 lần sai và gửi ngay. Máy KT-07 ghi nhận 1 lần sai lúc 09:01:10 nhưng đang mất mạng, tới 09:07 mới gửi được.

| Giờ ghi kho | Trong kho | Luật đếm làm gì |
| --- | --- | --- |
| 09:05 | 10 lần sai của KT-05 | Cửa sổ có 10 sự kiện, chưa vượt 10. Không khớp. Mốc dời lên 09:05. |
| 09:07 | Thêm 1 lần sai của KT-07, giờ phát sinh 09:01:10 | Sự kiện này mới với kho, nên luật xét lại 10 phút quanh 09:01:10. Cửa sổ có 11. Khớp, trả cả 11 sự kiện. |
| 09:07 | | Ghi 11 dòng sổ khớp, tạo một cảnh báo của thực thể `192.0.2.10`, số lần 11. |
| 09:08 | Bản sao của sự kiện KT-07 do Event sink phát lại | Bản ghi đầu có giờ ghi kho 09:07, nằm ngoài lát này. Không tính lại. |
| 09:10 | 2 lần sai mới | Cửa sổ vẫn vượt ngưỡng. Chỉ 2 sự kiện mới được trả về, số lần lên 13. Cooldown 5 phút chưa hết nên chờ tới 09:12 mới gửi bản tin thứ hai. |

Nếu quét theo giờ phát sinh, lượt chạy lúc 09:07 chỉ nhìn sự kiện phát sinh sau 09:05 và **bỏ sót cuộc dò mật khẩu này**.

## 3. Luật

### 3.1 Hai loại luật

| | Luật lọc | Luật đếm |
| --- | --- | --- |
| Trả lời câu hỏi | Sự kiện này có đáng ngờ không? | Có quá nhiều sự kiện giống nhau trong một khoảng thời gian không? |
| Truy vấn | Chỉ có phần điều kiện | Điều kiện, rồi `stats count by <trường>`, rồi `where count > N` |
| Chu kỳ | Từ 1 giây. Chu kỳ 1 giây gọi là **tức thời** | Từ 5 giây, mặc định 60 giây |
| Cách chạy | Mọi luật lọc cùng mốc chạy chung một câu SQL | Mỗi luật một câu SQL |
| Kết quả | Từng sự kiện khớp | Mọi sự kiện nằm trong cửa sổ vượt ngưỡng |

Cửa sổ của luật đếm trượt theo **giờ phát sinh**, vì câu hỏi là kẻ tấn công thử bao nhiêu lần trong 10 phút thật, không phải kho nhận bao nhiêu dòng trong 10 phút.

### 3.2 Chế độ và phiên bản

```text
          sửa: tạo phiên bản mới, dùng ngay từ lát kế tiếp
                 ┌────────┐
                 ▼        │
 Nháp ──► Chạy thử ◄──► Bật cảnh báo
             │  ▲          │  ▲
             ▼  │          ▼  │
             Tạm dừng (nhớ chế độ trước)
```

| Chế độ | Quét kho | Ghi sổ khớp | Gửi cảnh báo |
| --- | --- | --- | --- |
| Nháp | Không, trừ khi bấm chạy thử trên dữ liệu cũ | Chỉ kết quả chạy thử | Không |
| Chạy thử | Có | Có, chế độ `trial` | Không |
| Bật cảnh báo | Có | Có, chế độ `alert` | Có |
| Tạm dừng | Không | Không | Phần đang chờ cooldown vẫn được gửi nốt |

Mỗi luật giữ một **mốc**: mọi sự kiện ghi kho trước mốc đã được xét (mục 4.2). Thao tác trên luật ảnh hưởng tới mốc như sau:

| Thao tác | Mốc | Phần khác |
| --- | --- | --- |
| Nháp → Chạy thử, Nháp → Bật | Mốc an toàn hiện tại, nên sự kiện cũ không sinh cảnh báo hàng loạt | Tạo dòng `live`; `live_since` và `version_since` bằng mốc. Bật luật chưa từng chạy thử thì phải xác nhận. Luật đếm còn đếm sự kiện trước mốc đang nằm trong cửa sổ đếm (mục 4.5), nên cảnh báo đầu có thể gồm vài sự kiện trước lúc bật (**đã chốt**, người dùng, 24/12/2026) |
| Chạy thử ↔ Bật | Giữ nguyên | `version_since` bằng mốc. Mỗi chế độ có sổ khớp riêng |
| Sửa luật | Giữ nguyên, nên không có đoạn nào bị bỏ khi chuyển phiên bản | `version_since` bằng mốc. Sự kiện đã khớp ở phiên bản cũ không báo lại. `failures` và `last_error` về rỗng; khoảng trống đang chờ thử lại được chạy ngay (**đã chốt**, người dùng, 24/12/2026) |
| Tạm dừng | Đứng yên | Dòng `live` chuyển `stopped`. Khoảng trống của luật nằm chờ, không quét |
| Chạy lại | Mốc an toàn hiện tại | Đoạn đã bỏ qua thành khoảng trống chờ người quyết (mục 7). Console hỏi ngay có quét bù không; chưa trả lời thì trang Luật vẫn hiện "còn 3 giờ chưa quét". `version_since` bằng mốc mới, `live_since` giữ nguyên. `failures` và `last_error` về rỗng; mốc an toàn chưa qua mốc cũ thì mốc đứng yên và không có khoảng trống (**đã chốt**, người dùng, 24/12/2026) |
| Xoá luật SOC | Dừng hẳn | Dòng `live` chuyển `stopped`, khoảng trống chưa xong chuyển `skipped` |

- Mọi thao tác tăng `change_seq`, đặt giờ chạy kế tiếp bằng hiện tại và ghi kiểm toán trong cùng giao dịch. Kết quả của lượt đang chạy bằng nội dung cũ bị bỏ (mục 6.2).
- **Bước đổi chế độ được làm** (**đã chốt**, người dùng, 24/12/2026): Nháp → Chạy thử hoặc Bật; Chạy thử ↔ Bật; Chạy thử, Bật → Tạm dừng; Tạm dừng → Chạy thử hoặc Bật, console mặc định về chế độ trước. Đổi sang chế độ đang có, đưa về Nháp, tạm dừng luật Nháp, hay đổi chế độ luật `language = 'none'` đều bị từ chối.
- **Bật luật chưa từng chạy thử** (Q9) không bị cấm, vì lúc đang bị tấn công cần bật ngay. Server trả `FAILED_PRECONDITION` (`RULE_NOT_TRIALLED`) cho tới khi yêu cầu có `confirm_untrialled`; console hỏi lại rồi mới gửi cờ này. Đặt ở server để lời gọi API trực tiếp cũng phải xác nhận. Cột `trialled_at` ghi lần đầu luật vào Chạy thử hoặc có một lượt chạy thử trên dữ liệu cũ xong; sửa luật không xoá cột này. Chỉ bước Nháp → Bật mới hỏi, chạy lại sau tạm dừng thì không.
- Bật luật và chạy lại cần đọc mốc an toàn từ kho. ClickHouse đang dừng thì hai thao tác này trả `UNAVAILABLE`.
- **Chạy thử trên dữ liệu cũ** (1 đến 7 ngày) dùng cùng mã với chạy thật, ghi vào sổ riêng `preview:<mã lượt>` và dừng ở 10.000 kết quả. Kết quả giữ 7 ngày.
- **Một lượt thử** (**đã chốt**, người dùng, 24/12/2026):
  - Khoảng thử theo giờ ghi kho, dài đúng số ngày đã chọn, kết thúc ở mốc an toàn lúc tạo, cắt xuống giây chẵn.
  - Phiên bản nào cũng thử được, kể cả bản chưa chạy; lượt giữ đúng phiên bản đó, sửa luật giữa chừng không đổi lượt đang chạy. Luật ở chế độ nào cũng thử được. Thử không đổi chế độ, mốc, số đếm trong ngày hay sổ khớp của luật đang chạy.
  - Mỗi luật một lượt chưa xong.
  - **Cảnh báo dự kiến** là số `alert_id` khác nhau, tính như cảnh báo thật trừ hai chỗ: mã lượt thay cho mã luật, nên không trùng cảnh báo nào; cửa sổ gộp theo giờ phát sinh của chính sự kiện, vì lát chạy thử dài tới 6 giờ còn luật đang chạy đọc từng giây. Lượt thử không áp trần mỗi cảnh báo hay trần ngày, không ghi cảnh báo, outbox, `rule_day` hay khoảng trống, và không cộng vào `edr_detection_matches_total`.
  - Lượt **xong** khi đọc hết khoảng hoặc chạm 10.000 kết quả. Lát đã ngắn 1 giây mà vẫn quá nặng thì đọc gọn (mục 4.2) rồi chạy tiếp, lượt đánh dấu `partial`. Chạm trần hay dừng sớm cũng đánh dấu `partial`. Lượt xong, kể cả không khớp gì, ghi `trialled_at`.
  - Lượt **bị bỏ** (`skipped`) khi người dùng huỷ, hoặc khi luật lỗi 10 lần liên tiếp (chờ tăng dần, tối đa 5 phút); trường hợp sau giữ `last_error`. Cả hai không ghi `trialled_at`. Lỗi hạ tầng chỉ trả việc, lượt chạy tiếp từ lát đang dở.
  - Xoá luật thì lượt thử của nó không được nhận nữa.
- Luật nguồn `system` và `vendor` chỉ đổi được chế độ. Muốn sửa thì nhân bản thành luật SOC (04.3 mục 9.10 bước 3). Áp dụng hay gỡ gói luật cũng đổi chế độ luật `vendor`: mục 21.2 và 23.

### 3.3 Phần pipe luật được dùng

`internal/pipe` là bộ phân tích và dịch chung với Event Search. Văn phạm đầy đủ ở [LLD 9.9 mục 4](09-09-tra-cuu-nang-cao.md#4-câu-truy-vấn-trên-trang-sự-kiện). Luật chỉ nhận phần sau:

| Phần | Nhận | Từ chối khi lưu |
| --- | --- | --- |
| Điều kiện | `=`, `!=`, `>`, `<`, `>=`, `<=`, `IN (…)`, `AND`, `OR`, `NOT`, `*` trong chuỗi, CIDR cho trường IP. Tối đa 64 điều kiện | Từ khoá trần tìm trên mọi trường, vì phải đọc toàn bộ JSON của mọi sự kiện |
| Sau điều kiện | Không có gì, hoặc đúng cặp `stats count by <một trường>` và `where count > N` (hoặc `>=`), N từ 1 tới 500 | Mọi lệnh khác |

- **Chuỗi so khớp không phân biệt hoa thường.** Windows không phân biệt hoa thường trong tên tệp và lệnh, nên `CertUtil` và `certutil` phải khớp như nhau. `*` dịch thành `%` của `ILIKE`; `%`, `_` và `\` do người dùng gõ được thoát.
- **Luật đếm là luật có cửa sổ.** `window_seconds` bằng 0 là luật lọc và câu không được có `stats`. Khác 0 là luật đếm: câu phải có đúng một đoạn `stats`, và `entity_fields` đúng một phần tử là trường sau `by`, vì thứ được đếm cũng là thứ cảnh báo gộp theo (mục 8.1). Sai một trong hai thì `Compile` trả lỗi.
- **N tối đa 500**, bằng nửa trần 1.000 kết quả của một cảnh báo (mục 4.2). Câu đếm trả mọi sự kiện của cửa sổ, nên ngưỡng lớn hơn thì cảnh báo nào cũng chạm trần ngay lần đầu.
- **Trường gộp kiểu chữ đổi về chữ thường ngay trong SQL**, ở mọi bước của câu đếm. Đổi sau khi đếm thì kẻ tấn công xen kẽ `Admin` và `ADMIN` để mỗi nhóm nằm dưới ngưỡng.
- **Trường vắng mặt thì mọi so sánh đều sai, kể cả `!=`.** Nếu không, luật `process.name!="svchost.exe"` khớp cả sự kiện đăng nhập, vốn không có tiến trình. `NOT` thì đảo kết quả của phép so, nên `NOT process.name="svchost.exe"` khớp cả sự kiện không có trường này. Splunk cũng phân biệt hai cách viết như vậy.
- **`NOT` chặt hơn `AND`, `AND` chặt hơn `OR`.** Hai điều kiện viết liền nhau là `AND`. Ba từ khoá này và `IN` chỉ nhận chữ hoa, để `and` hay `in` trong giá trị không thành phép nối.
- **Giá trị có dấu cách hoặc ký tự riêng thì đặt trong dấu nháy kép.** Trong nháy, `\` là ký tự thường, vì đường dẫn Windows đầy dấu này; muốn viết dấu nháy thì gõ hai lần: `""`. `*` luôn là ký tự đại diện, kể cả trong nháy. Ngoặc và `NOT` lồng nhau tối đa 32 tầng.
- **Giá trị luôn đi bằng tham số**, không ghép vào SQL. Tên cột và đường dẫn JSON lấy từ danh mục trường trong mã. Riêng độ dài cửa sổ phải ghép thẳng, vì ClickHouse không nhận tham số trong khung `RANGE`; Go ghép số nguyên đã kiểm từ cột `window_seconds`.
- Trường có cột riêng thì đọc cột (`class_uid`, `src_endpoint.ip`, `user.name`…). Trường khác đọc từ `raw` bằng `JSONExtract`. Danh mục trường có thêm `edr.stream` cho cột `stream`.

### 3.4 Luật đi kèm server

| Luật | Truy vấn | Gộp theo | Mức độ |
| --- | --- | --- | --- |
| Cảnh báo tại máy | `class_uid=2004 edr.stream="ALERT"` | Bản cài và `finding_info.types` | Lấy từ sự kiện |
| Can thiệp Agent | `class_uid=2004 edr.stream="SCAN"` | Bản cài và `edr.tamper_type` | Cao |
| Tình trạng phát hiện | Không có truy vấn (`language = 'none'`). Dùng cho cảnh báo do chính Detection engine tạo (mục 8.3). Không có mốc, không tạm dừng được | Đối tượng gặp lỗi | Trung bình |

**Luật "Tình trạng phát hiện"** (**đã chốt**, người dùng, 24/12/2026) do chính Detection engine tạo lúc khởi động, không qua `seed` hay migration, vì thiếu nó thì mọi cảnh báo tình trạng bị bỏ. ID cố định `d6582ac4-34d3-48de-a001-b429bc0fdf1b`, nguồn `system`, chế độ Bật, điểm rủi ro 40, kiểm toán `rule.seed`. Nguồn `system` làm server từ chối sửa, `language = 'none'` làm server từ chối đổi chế độ, chạy thử và quét lại; chưa có RPC xoá luật, và khi có thì luật đi kèm không xoá được. Trang Luật hiện "Không quét", "Theo đối tượng gặp lỗi".

Chuyển thẳng cảnh báo tại máy cũng là một luật lọc, nên có sẵn bỏ trùng, gộp và cooldown. Một máy nhiễm mã độc báo 1.000 tệp cùng loại sẽ thành một cảnh báo số lần 1.000. Mức độ OCSF 0–1 đổi thành 2 và 6 đổi thành 5, để khớp bốn mức độ của cảnh báo. Giá trị khác, gồm 99 ("khác"), đổi thành 3 (trung bình): không biết nặng hay nhẹ thì không được xếp xuống cuối danh sách.

**Hai luật chuyển thẳng** do Detection engine tự tạo sau khi khởi động, ngay khi kho sự kiện trả lời lần đầu, không qua `seed`: chúng là phần của server, không phải dữ liệu mẫu. ID cố định `896b78b8-55da-4fc1-8227-80b163c876aa` ("Cảnh báo tại máy") và `2936248d-3caf-4a03-a53f-209002431695` ("Can thiệp Agent"), nguồn `system`, chế độ Bật, cửa sổ gộp 24 giờ, cooldown 5 phút, điểm rủi ro 60 và 70, mốc đầu là mốc an toàn của kho lúc tạo, kiểm toán `rule.seed` (**đề xuất của người viết, chưa chốt**). Kho chưa lên thì engine thử lại, thưa dần tới 30 giây một lần; các luật khác không chờ. Mỗi luật một giao dịch, luật này không tạo được không chặn luật kia. Vòng này thử lại không giới hạn, là ngoại lệ **đã chốt** (người dùng, 24/12/2026; việc mở 21). Người dùng tạm dừng, chạy lại và nhân bản được; không sửa được. Cảnh báo của "Cảnh báo tại máy" mang nơi phát hiện `endpoint`, của "Can thiệp Agent" mang `system` (06.19 mục 3.3). Mức "Cao" của can thiệp do luật đặt, vì Vector ghi can thiệp ở mức thông tin; phát hiện quét và cách ly trong luồng lịch sử bảo vệ không mang lớp 2004 nên không vào luật này.

**Luật "Đối chiếu IoC"** do lệnh `seed` tạo: nguồn `system`, ngôn ngữ `ioc`, không có câu truy vấn, chu kỳ 1 giây, chế độ Bật. Chỉ đổi được giữa Bật cảnh báo và Tạm dừng; không chạy thử, không nhân bản, không chiếm chỗ trong trần số luật. Danh sách giá trị của nó nằm ở bảng riêng ([LLD 17 mục 5.1](17-ioc.md#51-một-luật-hệ-thống)).

**Luật mẫu** do lệnh `edr-detection-engine seed` tạo. Lab chạy lệnh này sau migration; nó tạo ba luật của bảng dưới. Luật mẫu mang nguồn `soc` như luật người dùng tạo, nên sửa và xoá được. ID cố định trong mã, và luật đã có thì giữ nguyên, kể cả khi đang tạm dừng hoặc đã xoá: chạy lại lệnh không bật lại thứ người dùng đã tắt. Mốc đầu là mốc an toàn của kho lúc tạo, nên sự kiện cũ hơn không được xét.

Mức độ và điểm rủi ro của ba luật mẫu: `certutil` Cao 70; `schtasks` Trung bình 50, vì quản trị viên cũng tạo tác vụ; `mscfile` Cao 75 (hai luật sau là **đề xuất của người viết, chưa chốt**). Cả ba gộp theo bản cài.

**Ba kịch bản tức thời** là luật mẫu đi kèm lab, không phải điều kiện nghiệm thu (người dùng, 23/12/2026, Q6; [kế hoạch, việc mở 4](../04-ke-hoach-trien-khai-backend-va-console.md)):

| Kịch bản | Truy vấn đề xuất | Tình trạng |
| --- | --- | --- |
| `certutil -urlcache` | `class_uid=1007 activity_id=1 process.cmd_line="*certutil*" process.cmd_line="*urlcache*"` | Làm được. Không so dấu `-`, vì `certutil /urlcache` chạy như nhau. |
| `schtasks /create` | `class_uid=1007 activity_id=1 process.cmd_line="*schtasks*" process.cmd_line="*/create*"` | Làm được. Sự kiện 4698 (class 1006) bắt thêm trường hợp tạo tác vụ không qua `schtasks`. |
| Ghi khoá `mscfile\shell\open\command` | `class_uid=1007 activity_id=1 process.cmd_line="*mscfile*shell*open*command*"` | **Chỉ bắt được một phần.** Agent không thu registry ở bản 01/04 (04.2 mục 11), nên chỉ thấy khi khoá được ghi bằng dòng lệnh như `reg add`. Mã độc gọi thẳng API registry thì không thấy. Lab chấp nhận giới hạn này (việc mở 1). |

## 4. Đọc kho sự kiện

Mọi lượt đọc theo hợp đồng [06.4 mục 5](04-luoc-do-su-kien.md): bỏ phạm vi bị chặn, bỏ dòng hết hạn, tìm ứng viên, chọn lần ghi đầu trên mọi nhóm, rồi áp lại điều kiện. Quy tắc này nằm trong một module dùng chung với Event Search (mục 9).

### 4.1 Mốc đọc an toàn

`ingest_time` được đặt lúc view ghi chạy, còn dòng chỉ đọc được khi cả lần INSERT xong. Một INSERT chạy 4 giây tạo ra các dòng có giờ ghi kho 4 giây trước lúc chúng hiện ra. Nếu lượt quét đã đi qua giờ đó thì các dòng này mất với mọi luật, và không có lỗi nào báo.

Kho biết INSERT nào đang chạy và chạy từ lúc nào. View `ingest_horizon` trả **giờ bắt đầu của INSERT cũ nhất còn chạy**, hoặc giờ hiện tại của kho khi không có INSERT. Mọi dòng có giờ ghi kho nhỏ hơn mốc này đều đã đọc được.

```text
giờ kho  10:00:00        10:00:03   10:00:04
             │ INSERT chậm bắt đầu │          │ xong, dòng hiện ra
             ▼                     ▼          ▼
mốc      10:00:00 ── đứng yên ── 10:00:00 ─► 10:00:04
```

- Mốc và `ingest_time` cùng lấy đồng hồ ClickHouse, nên không cần dung sai lệch giờ giữa hai máy.
- Mốc an toàn chưa qua mốc của luật thì lượt đó không đọc gì.
- Kho đặt `ingest_time` lúc bắt đầu xử lý khối dữ liệu, tức sau khi đã nhận xong khối đó. Event sink gửi chậm thì giờ ghi kho cũng muộn theo nên không gây bỏ sót. Phần nguy hiểm là lúc kho ghi chậm sau khi đã đặt giờ.
- INSERT bị treo giữ mốc đứng yên. Mốc chậm quá mức thì có cảnh báo hệ thống (mục 8.3).
- **Đồng hồ kho bị chỉnh lùi** thì dòng mới mang giờ ghi kho nhỏ hơn mốc của luật và sẽ bị bỏ sót. Dấu hiệu là mốc an toàn nhỏ hơn **mốc cao nhất của mọi luật** quá 1 giây, vì bình thường mốc an toàn chỉ tiến. Mốc cao nhất gồm cả luật đang tạm dừng và luật còn bị một tiến trình đã chết giữ, vốn không lượt quét nào đọc (**đã chốt**, người dùng, 23/12/2026, việc mở 15). Mốc được so ở ba chỗ: lúc nhận việc; mỗi giây một lần bởi vòng canh đồng hồ, cho lúc không có việc nào nhận được; và trước khi bật hay chạy lại một luật. Hai chỗ sau **đã chốt** (người dùng, 24/12/2026). Thấy dấu hiệu thì Detection engine đưa mốc của **mọi** luật về trước chỗ đồng hồ lùi tới (mục 6.4), đọc lại từ đó và báo cảnh báo hệ thống. Luật chu kỳ dài không tự thấy được: đồng hồ lùi 30 giây thì 60 giây sau mốc an toàn đã vượt mốc của nó. Phần đọc lại không bị tính hai lần nhờ sổ khớp.
- Có ba trường hợp không tự xử lý đủ: bước lùi ngắn hơn một chu kỳ quét của luật chạy dày nhất; đồng hồ lùi rồi đuổi kịp trong lúc Detection engine đang dừng; và đồng hồ kho cùng đồng hồ PostgreSQL lùi một lượt (hai kho chung máy) rồi hơn 1 giờ sau mới đọc lại được kho. Máy chủ kho cần cấu hình NTP chỉnh dần thay vì nhảy. Biết đồng hồ đã nhảy thì quét lại đoạn đó bằng tay (mục 7).

### 4.2 Lát quét

Một lượt đọc **lát** từ mốc của luật tới mốc an toàn **cắt xuống giây chẵn**, dài tối đa 5 phút, rồi dời mốc tới cuối lát.

- **Vì sao cắt xuống giây chẵn.** Các luật lọc cùng mốc chạy chung một câu truy vấn. Mốc an toàn lẻ tới mili giây, nên không cắt thì hai luật bật lệch nhau không bao giờ có cùng mốc. Khi thử, 6 luật bật lệch nhau nhập chung một lô ngay sau vòng đầu; không cắt thì cả 6 đi riêng mãi.
- Luật "Đối chiếu IoC" không vào lô của luật lọc và có goroutine riêng ([LLD 17 mục 5](17-ioc.md#5-đối-chiếu)). Đọc gọn của nó không bao giờ báo quá nặng.
- Bình thường lát dài đúng một chu kỳ. Dịch vụ dừng 2 giờ thì khi chạy lại đọc 24 lát 5 phút nối nhau, không chờ chu kỳ.
- Kết quả của một lát không phụ thuộc lúc chạy, vì luật chỉ đọc dòng có giờ ghi kho trước cuối lát. Chạy lại cho cùng kết quả.

**Khi lát quá nặng**, tức quá 30 giây, quá bộ nhớ, hoặc một luật khớp quá **M = 5.000** sự kiện:

1. Đặt `slice_seconds` bằng nửa độ dài lát vừa đọc, ngắn nhất 1 giây, rồi trả việc. Giá trị nằm trong PostgreSQL nên lần nhận sau không dò lại từ đầu. Đọc xong dưới 5 giây thì tăng đôi trở lại. Trong một lô, chỉ luật vượt M ở lại; các luật khác vẫn ghi kết quả và dời mốc. Lô lấy `slice_seconds` nhỏ nhất của các luật. Lát 1 giây còn chung lô mà luật vẫn vượt M thì luật tính một lần lỗi, mã `TOO_MANY` (mục 6.3), rồi chạy riêng và đọc gọn (bước 2; **đã chốt**, người dùng, 24/12/2026).
2. Lát 1 giây vẫn quá nặng thì **đọc gọn** cả đoạn còn lại, tối đa 5 phút. Luật lọc lấy tối đa 5 sự kiện mỗi thực thể. Luật đếm chỉ xét `max(200, 4 × (N + 1))` sự kiện ghi kho gần nhất của mỗi thực thể, rồi trả tối đa 5 sự kiện mỗi thực thể vượt ngưỡng. Cả hai trả nhiều nhất M sự kiện, mỗi thực thể một sự kiện trước khi thực thể nào được sự kiện thứ hai.
3. Đọc gọn vẫn báo được cuộc tấn công lớn nhưng không còn chắc là đủ. Vì vậy cảnh báo được đánh dấu "chưa đủ", và đoạn vừa đọc thành khoảng trống `overflow` chờ người quyết (mục 7).

**Đọc gọn khi nào và ra sao** (ticket 13; **đã chốt**, người dùng, 24/12/2026):

- "Lát 1 giây vẫn quá nặng" gồm cả hai dạng: kho không đọc nổi (quá giờ, quá bộ nhớ, quá 4 MiB), và một luật khớp quá M. Câu đọc gọn chạy ngay trong lần giữ việc đó, sau câu thường, đúng hai câu như mục 6.1.
- Áp cho cả ba loại việc: luật đang chạy và quét bù thì ghi khoảng trống `overflow`, chạy thử thì chỉ đánh dấu `partial` (mục 7).
- Đọc gọn chỉ cho lô một luật. Lô nhiều luật quá nặng ở 1 giây thì tính một lần lỗi cho từng luật (mục 6.3), rồi từng luật chạy riêng và đọc gọn nếu còn quá nặng.
- Đoạn đọc gọn kéo tới mốc an toàn, tối đa 5 phút (quét bù: tới hết khoảng trống). Luật đang chạy vì vậy bắt kịp ngay; đọc kịp mốc an toàn thì chờ chu kỳ kế tiếp, không chạy lại liên tục.
- Sau khi đọc gọn, `slice_seconds` còn 1 và luật chạy riêng, không chung lô, cho tới khi một lát 1 giây đọc thường được. Lúc đó lát tăng đôi trở lại. Nhờ vậy lát đầy đủ quá nặng của một luật không kéo cả lô lỗi theo.
- Vì mỗi luật chỉ giữ 5 sự kiện mỗi thực thể, một Máy mới xuất hiện giữa đợt dò có thể không vào cảnh báo trong lúc đọc gọn. Khoảng trống `overflow` phủ đoạn đó, quét lại sau khi thu hẹp luật thì thấy đủ.
- **Đọc gọn không bao giờ báo luật vượt M**, vì sau nó không còn cách đọc nào khác, và một đợt tấn công lớn phải có cảnh báo ngay (Q15). Kết quả của mỗi luật bị cắt ở M dòng và ở phần phản hồi dành cho luật: ba phần tư của 4 MiB, chia đều cho các luật, đo bằng độ dài JSON của các chuỗi cộng 512 byte mỗi dòng. Thứ tự giữ: theo lượt giữa các thực thể, trong cùng lượt thì sự kiện mới nhất trước. Nhiều thực thể hơn số dòng giữ được thì một số thực thể không có cảnh báo trong đoạn đó; khoảng trống `overflow` phủ cả đoạn nên phần chưa xét vẫn hiện ra.

Thiếu bước 2 thì kẻ tấn công càng dò nhanh, luật càng dễ im lặng. Khi thử, một IP dò 1.000 lần mỗi giây làm câu đếm đầy đủ vượt trần 512 MiB; đọc gọn cần 141 MiB và 0,27 giây.

**Trần lưu kết quả** giữ cho một luật viết quá rộng không làm đầy PostgreSQL:

| Trần | Khi chạm |
| --- | --- |
| 1.000 kết quả một cảnh báo | Không lưu thêm cho cảnh báo này. Nó hiện "từ 1.000 lần trở lên" và vẫn nhận giờ cuối mới cùng bản cài mới khi tấn công còn tiếp diễn |
| 50.000 kết quả một luật một **ngày phát hiện** | Trần mỗi cảnh báo hạ còn 20. Thực thể mới vẫn có cảnh báo, nên gây ồn ở một máy không làm luật mù với các máy khác |
| 100.000 kết quả một luật một ngày phát hiện | Không lưu thêm. Lát chạm trần và mọi lát sau, kể cả lát không có kết quả, nối thành một khoảng trống `overflow`, kèm cảnh báo hệ thống |

- **Ngày phát hiện** bắt đầu 03:00 giờ Việt Nam, cùng giờ với cửa sổ gộp và cùng cấu hình `EDR_DETECTION_ENGINE_GROUP_START` (người dùng, 23/12/2026, Q12). Tính theo giờ PostgreSQL lúc ghi, không theo giờ phát sinh: `((now() AT TIME ZONE 'UTC') - giờ bắt đầu)::date`. 02:59 ngày 21/12 còn thuộc ngày cũ, 03:00 sang ngày mới và số đếm về 0.
- Chế độ Chạy thử không tạo cảnh báo nên chỉ có trần cuối.
- Hai trần theo ngày chỉ tính kết quả của luật đang chạy (`rule_day`). Quét bù có số đếm riêng cho từng khoảng trống (`scan_task.matches`) với cùng hai mức. Đếm chung thì quét lại một đoạn nhiều kết quả sẽ làm luật im lặng tới hết ngày.
- Sự kiện đã có trong sổ khớp được loại trước khi tính trần, để dòng cũ không chiếm chỗ của dòng mới.

### 4.3 Migration và tài khoản

Migration `deploy/clickhouse/migrations/00002_phat_hien.sql`:

```sql
-- Chuẩn bị kho sự kiện cho Detection engine (06.16 mục 4.3).
-- Chỉ mục giúp một lượt quét chỉ mở phần kho vừa ghi, thay vì đọc cả thời hạn lưu.
ALTER TABLE events ADD INDEX IF NOT EXISTS ix_ingest ingest_time TYPE minmax GRANULARITY 1;
-- Dựng chỉ mục cho phần đã có. Chạy nền, không chặn ghi; chưa xong thì lượt quét chậm hơn nhưng vẫn đúng.
ALTER TABLE events MATERIALIZE INDEX ix_ingest;

-- Mốc đọc an toàn: mọi dòng có ingest_time nhỏ hơn horizon đều đã đọc được.
-- ingest_time là lúc view ghi chạy, còn dòng chỉ hiện khi cả INSERT xong. INSERT cũ nhất còn chạy
-- bắt đầu từ lúc nào thì mốc dừng ở lúc đó.
CREATE VIEW IF NOT EXISTS ingest_horizon
DEFINER = CURRENT_USER SQL SECURITY DEFINER -- Đọc system.processes và event_retention bằng quyền của tài khoản migration; bên gọi không cần hai quyền đó.
AS SELECT
  now64(3, 'UTC') AS store_now, -- Giờ ClickHouse, để đo mốc đang lùi bao xa.
  count() AS running_inserts, -- Số INSERT đang chạy.
  store_now - toIntervalMillisecond(toInt64(ceil(maxOrDefault(elapsed) * 1000))) AS horizon,
  (SELECT min(retention_seconds) FROM event_retention) AS shortest_retention, -- Mốc cũ hơn số giây này thì có thể đã mất một phần dữ liệu (mục 7).
  (SELECT max(retention_seconds) FROM event_retention) AS longest_retention -- Cũ hơn số giây này thì chắc chắn không còn gì để quét.
FROM system.processes
WHERE query_kind = 'Insert' AND user = 'edr_event_sink'; -- Chỉ Event sink ghi sự kiện. Thêm đường ghi mới thì phải thêm tài khoản ở đây.
```

Bản chạy thật có thêm chú thích, các câu lệnh giống hệt. Không có chỉ mục này, một lát 1 giây phải đọc cả 7 ngày dữ liệu và mất khoảng 7 giây. `events` sắp theo nhóm rồi giờ phát sinh, nên không tự biết dòng nào mới ghi.

`edr_migration` cần thêm quyền đọc ba cột của `system.processes`. Quyền này không cho xem nội dung câu truy vấn của tài khoản khác. Thêm vào `deploy/clickhouse/users.d/edr-users.xml`:

```xml
<!-- Trong <profiles>: giới hạn của mọi truy vấn do Detection engine gửi. -->
<edr_detection>
  <!-- 1: chỉ đọc và không đổi được thiết lập, phòng khi quyền bị nới nhầm. -->
  <readonly>1</readonly>
  <!-- Quá 30 giây thì kho tự dừng truy vấn; Detection engine chia nhỏ lát. -->
  <max_execution_time>30</max_execution_time>
  <!-- Báo lỗi khi quá hạn. "break" sẽ trả kết quả thiếu như thể đủ, tức bỏ sót. -->
  <timeout_overflow_mode>throw</timeout_overflow_mode>
  <!-- Hai luồng mỗi truy vấn, chừa CPU cho việc ghi kho. -->
  <max_threads>2</max_threads>
  <!-- 512 MiB. Cuộc dò mật khẩu 300 lần mỗi giây cần 267 MiB. Vượt trần thì đọc gọn (mục 4.2). -->
  <max_memory_usage>536870912</max_memory_usage>
  <!-- Mỗi bản nhiều nhất sáu câu cùng lúc: năm goroutine quét (mục 9, gồm đối chiếu IoC của 06.17) và một câu hỏi mốc an toàn. 14 đủ cho hai bản. -->
  <max_concurrent_queries_for_user>14</max_concurrent_queries_for_user>
</edr_detection>

<!-- Trong <users>: tài khoản đọc của Detection engine. -->
<edr_detection>
  <!-- Mật khẩu riêng, lấy từ biến môi trường của clickhouse-server. -->
  <password from_env="EDR_CLICKHOUSE_DETECTION_PASSWORD"/>
  <!-- Mọi địa chỉ, vì cổng ClickHouse chỉ mở trong mạng data. -->
  <networks><ip>::/0</ip></networks>
  <profile>edr_detection</profile>
  <quota>default</quota>
  <grants>
    <query>GRANT SELECT ON edr.events</query>
    <query>GRANT SELECT ON edr.ingest_horizon</query>
  </grants>
</edr_detection>

<!-- Thêm vào <grants> của edr_migration: ba cột mà view ingest_horizon đọc. -->
<query>GRANT SELECT(query_kind, elapsed, user) ON system.processes</query>
```

**Câu hỏi mốc an toàn** không chỉ đến từ vòng quét: vòng canh mốc, health check, số đo, việc dọn và mỗi lời gọi của Console cũng hỏi. Trong một tiến trình mỗi lúc chỉ một câu hỏi mốc chạy ở kho; bên gọi khác chờ tới lượt, trong hạn của chính nó, rồi hỏi câu của mình; câu đã tới lượt chạy không quá 5 giây, để một kết nối treo không giữ lượt theo hạn 10 phút của việc dọn. Nhờ vậy một bản dùng nhiều nhất năm truy vấn đồng thời dù Console gọi bao nhiêu (**Đã chốt**, người dùng, 24/12/2026).

Tài khoản `edr_detection` chỉ đọc được `events` và `ingest_horizon`. Đã thử: đọc `events_raw`, `event_retention`, `system.processes`, ghi `events`, đổi thiết lập và gọi `url()` đều bị từ chối.

### 4.4 Câu lọc

Một câu chạy cho cả lô luật lọc có cùng mốc. Ví dụ lô gồm luật `certutil` và luật chuyển thẳng cảnh báo tại máy:

```sql
WITH
-- Phạm vi bị chặn của lượt đọc, gom theo Agent và luồng (06.4 mục 5 bước 1).
held AS (
  SELECT h.1 AS agent_id, h.2 AS stream, groupArray((h.3, h.4, h.5)) AS ranges
  FROM (SELECT arrayJoin({holds:Array(Tuple(UUID, UInt8, String, Int64, Int64))}) AS h)
  GROUP BY agent_id, stream
),
-- Dòng được phép đọc: không bị chặn và còn hạn (bước 1 và 2).
eligible AS (
  SELECT e.*
  FROM edr.events AS e
  LEFT JOIN held ON e.agent_id = held.agent_id AND toUInt8(e.stream) = held.stream
  WHERE NOT arrayExists(r -> (r.1 = '' OR r.1 = e.queue_epoch)
      AND e.record_seq BETWEEN r.2 AND r.3, held.ranges)
    AND e.expires_at > {now:DateTime64(3, 'UTC')} + toIntervalMillisecond({skew_ms:Int64})
),
-- Ứng viên: mọi bản ghi kho trong lát (bước 3). ix_ingest giúp chỉ mở phần kho vừa ghi.
-- Lát dài của quét bù và chạy thử (một luật) thêm điều kiện của luật vào đây; lô nhiều luật thì không.
cand AS (
  SELECT event_id, time
  FROM eligible
  WHERE ingest_time >= {from:DateTime64(3, 'UTC')} AND ingest_time < {to:DateTime64(3, 'UTC')}
),
-- Lần ghi đầu trên mọi nhóm (bước 4). Các bản sao của một sự kiện có cùng giờ phát sinh,
-- nên chỉ cần tìm trong những ô 10 phút có ứng viên thay vì cả thời hạn lưu.
winner AS (
  SELECT event_id, argMin(
      tuple(agent_id, group_id, hostname, stream, class_uid, activity_id, status_id, severity_id,
        user_name, src_ip, time, ingest_time, expires_at, raw),
      tuple(received_at, ingest_time, ingest_attempt_id)) AS w
  FROM eligible
  WHERE toStartOfTenMinutes(time) IN (SELECT toStartOfTenMinutes(time) FROM cand)
    AND event_id IN (SELECT event_id FROM cand)
  GROUP BY event_id
),
-- Trả lại tên cột cũ, để một điều kiện của bộ dịch pipe chạy được ở cả cand lẫn matched.
chosen AS (
  SELECT event_id, w.1 AS agent_id, w.2 AS group_id, w.3 AS hostname, w.4 AS stream, w.5 AS class_uid,
    w.6 AS activity_id, w.7 AS status_id, w.8 AS severity_id, w.9 AS user_name, w.10 AS src_ip,
    w.11 AS time, w.12 AS ingest_time, w.13 AS expires_at, w.14 AS raw
  FROM winner
),
matched AS (
  SELECT *,
    -- Bộ dịch pipe sinh một phần tử cho mỗi luật trong lô: số thứ tự luật khi khớp, 0 khi không.
    -- arrayJoin tách mỗi luật đã khớp thành một dòng. ifNull: trường vắng mặt thì phép so là sai.
    arrayJoin(arrayFilter(r -> r > 0, [
      if((ifNull(class_uid = {p1:Int64}, 0) AND ifNull(activity_id = {p2:Int64}, 0)
          AND ifNull(JSONExtract(raw, 'process', 'cmd_line', 'Nullable(String)') ILIKE {p3:String}, 0)
          AND ifNull(JSONExtract(raw, 'process', 'cmd_line', 'Nullable(String)') ILIKE {p4:String}, 0)), 1, 0),
      if((ifNull(class_uid = {p5:Int64}, 0) AND ifNull(toString(stream) ILIKE {p6:String}, 0)), 2, 0)
    ])) AS rule_no
  FROM chosen
  -- Áp lại phạm vi nhóm và lát trên bản được chọn: bản gửi lại của sự kiện cũ không thành sự kiện mới.
  WHERE ({all_groups:Bool} OR group_id IN {groups:Array(UUID)})
    AND ingest_time >= {from:DateTime64(3, 'UTC')} AND ingest_time < {to:DateTime64(3, 'UTC')}
),
described AS (
  SELECT rule_no, event_id, toString(agent_id) AS agent, toString(group_id) AS agent_group,
    leftUTF8(hostname, 255) AS host,
    toUnixTimestamp64Milli(time) AS time_ms, toUnixTimestamp64Milli(expires_at) AS expires_ms,
    severity_id AS severity, JSONExtractInt(raw, 'disposition_id') AS disposition,
    -- Các giá trị tạo nên thực thể, chỉ tính cho dòng đã khớp. Các luật cùng cách gộp dùng chung một nhánh.
    multiIf(
      rule_no IN (1), [ifNull(lowerUTF8(toString(agent_id)), '')],
      rule_no IN (2), [ifNull(lowerUTF8(toString(agent_id)), ''),
        ifNull(lowerUTF8(JSONExtract(raw, 'finding_info', 'types', 1, 'Nullable(String)')), '')],
      []) AS entity,
    -- Đối tượng theo bảng bên dưới; hash, tài khoản và hai địa chỉ IP làm tương tự.
    multiIf(
      class_uid = 1007, JSONExtractRaw(raw, 'process', 'file'),
      class_uid = 1005, JSONExtractRaw(raw, 'module', 'file'),
      class_uid = 1006, JSONExtractRaw(raw, 'job', 'file'),
      class_uid = 2004, JSONExtractRaw(raw, 'evidences', 1, 'file'),
      JSONExtractRaw(raw, 'file')) AS file,
    leftUTF8(JSONExtractString(file, 'path'), 512) AS obs_file_path -- Tiền tố obs_: bí danh trùng tên cột sẽ che cột (LLD 9.9 mục 3).
  -- Cắt trước khi đọc JSON lấy đối tượng. {max} là M + 1, để phân biệt "đúng M" với "bị cắt".
  FROM (SELECT * FROM matched LIMIT {max:UInt32} BY rule_no)
)
SELECT * EXCEPT (file), count() OVER (PARTITION BY rule_no) AS total
FROM (SELECT * FROM described ORDER BY rule_no, event_id LIMIT {max:UInt32} BY rule_no)
-- Luật vượt M chỉ gửi một dòng để báo, vì kết quả của nó đằng nào cũng bỏ.
QUALIFY total < {max:UInt32} OR row_number() OVER (PARTITION BY rule_no ORDER BY event_id) = 1
ORDER BY rule_no, event_id
FORMAT JSONEachRow
```

- **Vì sao tìm theo ô 10 phút.** `events` sắp theo nhóm rồi giờ phát sinh, nên tìm theo `event_id` thì phải đọc cả kho. Bản sao của một sự kiện giữ nguyên giờ phát sinh, nên chỉ cần mở các ô có ứng viên. Không giới hạn theo giờ nhận, vì 06.4 mục 5 yêu cầu xét mọi bản sao kể cả khi giờ nhận khác nhau.
- Lô nhiều luật không thêm điều kiện vào `cand`: 50 điều kiện chạy hai lần tốn hơn phần tiết kiệm được (225 ms so với 95 ms khi thử lát 1 giây). Việc quét bù và chạy thử chỉ có một luật và lát dài, nên thêm điều kiện vào `cand`.
- Thực thể tính ở bước cuối, chỉ cho dòng đã khớp. Tính ngay trong vòng của từng luật làm lô 50 luật chậm gấp ba (330 ms so với 105 ms).
- **Vì sao luật vượt M chỉ gửi một dòng.** 5.001 dòng của một luật quá rộng đủ làm phản hồi vượt 4 MiB. Khi đó cả lô bị coi là quá nặng và phải đọc lại lát ngắn hơn, dù chỉ một luật có lỗi (mục 4.2).
- Đọc gọn thay `LIMIT` trong `described` bằng `ORDER BY rule_no, entity, time DESC, event_id LIMIT 5 BY rule_no, entity`, và thay phần cắt bên ngoài bằng phần cắt theo lượt ở mục 4.2, không dòng nào bị báo vượt trần. Lấy 5 sự kiện **mới nhất** của mỗi thực thể, để "giờ cuối" của cảnh báo theo sát cuộc tấn công; xếp theo `event_id` (bản đã duyệt) thì giờ cuối là giờ của một sự kiện bất kỳ trong đoạn (**đã chốt**, người dùng, 24/12/2026).
- Giá trị của `edr.observables` lấy ở chỗ khác nhau tuỳ lớp OCSF, theo ánh xạ của [06.4 mục 3](04-luoc-do-su-kien.md). Tên trong cảnh báo luôn như cột đầu của bảng, để SOC tìm một tệp hay một tài khoản không phải biết lớp sự kiện. Chuỗi cắt ở 512 ký tự ngay tại kho. Câu đếm ở mục 4.5 trả cùng phần này.

| Tên trong cảnh báo | Lớp sự kiện | Đọc từ |
| --- | --- | --- |
| `file.name`, `file.path`, `file.hash.sha256` | 1007 tiến trình | `process.file` |
| | 1005 nạp DLL | `module.file` |
| | 1006 tác vụ hẹn giờ | `job.file` |
| | 2004 cảnh báo tại máy | `evidences[0].file` |
| | Lớp khác, gồm 1001 tạo tệp và 7002 cách ly | `file` |
| `user.name` | 1007 tiến trình | `process.user.name` |
| | 1006 tác vụ hẹn giờ | `job.user.name` |
| | 201004 dịch vụ Windows | `win_service.service_start_name` |
| | Lớp khác, gồm 3002 đăng nhập | Cột `user_name` |
| `src_endpoint.ip` | Mọi lớp | Cột `src_ip` |
| `dst_endpoint.ip` | Mọi lớp | `dst_endpoint.ip` |

SHA-256 là phần tử của `hashes` có `algorithm_id` bằng 3.

### 4.5 Câu đếm

Câu này trả các sự kiện **vừa trở thành** một phần của cửa sổ vượt ngưỡng. Sự kiện đã trả ở lát trước thường không trả lại, nên một cuộc dò mật khẩu kéo dài không làm kết quả phình ra. Ví dụ là luật ở mục 2, cửa sổ 10 phút (600.000 mili giây).

```sql
WITH
held AS (
  SELECT h.1 AS agent_id, h.2 AS stream, groupArray((h.3, h.4, h.5)) AS ranges
  FROM (SELECT arrayJoin({holds:Array(Tuple(UUID, UInt8, String, Int64, Int64))}) AS h)
  GROUP BY agent_id, stream
),
eligible AS (
  SELECT e.*,
    -- Thực thể, là trường sau "by": địa chỉ về dạng thường, chữ về chữ thường, thiếu thì
    -- chuỗi rỗng. Mã ghép biểu thức này ở từng chỗ dùng; ở đây đặt tên cho gọn.
    ifNull(replaceRegexpOne(toString(e.src_ip), '^::ffff:([0-9.]+)$', '\\1'), '') AS ip_key
  FROM edr.events AS e
  LEFT JOIN held ON e.agent_id = held.agent_id AND toUInt8(e.stream) = held.stream
  WHERE NOT arrayExists(r -> (r.1 = '' OR r.1 = e.queue_epoch)
      AND e.record_seq BETWEEN r.2 AND r.3, held.ranges)
    AND e.expires_at > {now:DateTime64(3, 'UTC')} + toIntervalMillisecond({skew_ms:Int64})
),
-- Sự kiện mới khớp bộ lọc: cho biết thực thể nào và khoảng giờ nào cần xét lại.
fresh AS (
  SELECT event_id, ip_key AS entity, time
  FROM eligible
  WHERE ingest_time >= {from:DateTime64(3, 'UTC')} AND ingest_time < {to:DateTime64(3, 'UTC')}
    AND class_uid = 3002 AND activity_id = 1 AND status_id = 2 AND ip_key != ''
    -- Quét bù sau gỡ chặn thêm điều kiện ở mục 4.6 vào đây.
),
-- Mọi ô 10 phút cách sự kiện mới không quá một cửa sổ, về cả hai phía.
slots AS (
  SELECT DISTINCT arrayJoin(arrayMap(i -> slot + toIntervalMinute(10 * i),
      range(-{reach:Int32}, {reach:Int32} + 1))) AS s
  FROM (SELECT DISTINCT toStartOfTenMinutes(time) AS slot FROM fresh)
),
-- Ứng viên: sự kiện mới cộng ngữ cảnh. ingest_time < until: chưa tính phần của lát sau.
near AS (
  SELECT event_id
  FROM eligible
  WHERE toStartOfTenMinutes(time) IN (SELECT s FROM slots)
    AND ingest_time < {until:DateTime64(3, 'UTC')}
    AND class_uid = 3002 AND activity_id = 1 AND status_id = 2
    AND ip_key IN (SELECT entity FROM fresh)
  -- Đọc gọn thêm trần ngữ cảnh vào đây (xem dưới).
),
-- Lần ghi đầu của từng ứng viên trên mọi nhóm. Bộ lọc và thực thể được tính trên từng
-- bản ghi rồi mới gộp, để JSON của cả cửa sổ không nằm trong bộ nhớ.
winner AS (
  SELECT event_id, argMin(
      tuple(class_uid = 3002 AND activity_id = 1 AND status_id = 2, ip_key, group_id, time, ingest_time),
      tuple(received_at, ingest_time, ingest_attempt_id)) AS w
  FROM eligible
  WHERE toStartOfTenMinutes(time) IN (SELECT s FROM slots)
    AND event_id IN (SELECT event_id FROM near)
  GROUP BY event_id
),
counted AS (
  SELECT event_id, w.1 AS matches, w.2 AS entity, w.3 AS group_id, w.4 AS time, w.5 AS ingest_time
  FROM winner
),
-- Với mỗi sự kiện, xét cửa sổ kết thúc ở nó: n sự kiện, trong đó new_n là mới và
-- seen_n thuộc các lát trước mà phiên bản luật này đã quét (từ version_since).
scored AS (
  SELECT event_id, entity, toUnixTimestamp64Milli(time) AS time_ms,
    ingest_time >= {from:DateTime64(3, 'UTC')} AND ingest_time < {to:DateTime64(3, 'UTC')}
      AND event_id IN (SELECT event_id FROM fresh) AS is_new,
    count() OVER back AS n,
    countIf(is_new) OVER back AS new_n,
    countIf(ingest_time >= {since:DateTime64(3, 'UTC')} AND ingest_time < {from:DateTime64(3, 'UTC')}) OVER back AS seen_n
  FROM counted
  -- Áp lại bộ lọc của luật và phạm vi nhóm trên lần ghi đầu.
  WHERE matches AND entity != '' AND ({all_groups:Bool} OR group_id IN {groups:Array(UUID)})
  WINDOW back AS (PARTITION BY entity ORDER BY time_ms RANGE BETWEEN 600000 PRECEDING AND CURRENT ROW)
),
-- hit: sự kiện nằm trong ít nhất một cửa sổ vượt ngưỡng có sự kiện mới.
-- hit_before: cửa sổ đã vượt ngưỡng ở lát trước, tức sự kiện đã được trả về rồi.
marked AS (
  SELECT *,
    max(n > {threshold:UInt64} AND new_n > 0) OVER fwd AS hit,
    max(n - new_n > {threshold:UInt64} AND seen_n > 0) OVER fwd AS hit_before
  FROM scored
  WINDOW fwd AS (PARTITION BY entity ORDER BY time_ms RANGE BETWEEN CURRENT ROW AND 600000 FOLLOWING)
),
picked AS (
  SELECT event_id FROM marked
  WHERE hit AND (is_new OR NOT hit_before)
  ORDER BY entity, time_ms, event_id
  LIMIT {max:UInt32} -- M + 1.
),
-- Chỉ sự kiện được trả mới đọc đủ cột, từ cùng lần ghi đầu.
chosen AS (
  SELECT event_id, argMin(
      tuple(agent_id, group_id, hostname, ip_key, time, expires_at, severity_id, raw),
      tuple(received_at, ingest_time, ingest_attempt_id)) AS w
  FROM eligible
  WHERE toStartOfTenMinutes(time) IN (SELECT s FROM slots)
    AND event_id IN (SELECT event_id FROM picked)
  GROUP BY event_id
)
-- Mã nối phần cuối của câu lọc (mục 4.4) vào sau chosen để trả đối tượng và báo luật vượt M.
SELECT event_id, w.1 AS agent_id, w.2 AS group_id, w.3 AS hostname, w.4 AS entity,
  toUnixTimestamp64Milli(w.5) AS time_ms, toUnixTimestamp64Milli(w.6) AS expires_ms,
  w.7 AS severity_id, JSONExtractInt(w.8, 'disposition_id') AS disposition_id
FROM chosen
ORDER BY entity, time_ms, event_id
FORMAT JSONEachRow
```

- **Vì sao không sót.** Xét một cửa sổ có hơn N sự kiện. Trong đó có một sự kiện ghi kho sau cùng. Ở lát chứa sự kiện này, các sự kiện còn lại đã đọc được, nên `new_n > 0` và `n > N` cùng đúng.
- **Ô 10 phút thay cho một khoảng giờ.** Một máy sai đồng hồ gửi sự kiện ghi năm 2020 kéo khoảng `min`–`max` dài ra 6 năm. Khi thử, chỉ 10 dòng như vậy làm câu đếm chậm từ 88 ms lên 12,4 giây. Tìm theo từng ô có sự kiện mới thì vẫn khoảng 0,14 giây.
- `reach` là số ô ở mỗi phía, bằng độ dài cửa sổ chia 10 phút, làm tròn lên. Phải lấy **mọi** ô ở giữa: chỉ lấy ô ở hai đầu thì cửa sổ 6 giờ có 12 lần sai cách nhau 30 phút sẽ không bao giờ khớp.
- `until` là cận ngữ cảnh, bằng `to` khi quét thường. Khoảng trống có `context_to` thì dùng giá trị đó (mục 4.6).
- `since` là `version_since` của luật. Cửa sổ đã vượt ngưỡng trước khi phiên bản này chạy thì chưa ai được báo, nên vẫn trả đủ. Quét bù đặt `since = from` để trả hết; sổ khớp loại phần đã ghi.
- Sự kiện ở rìa ngữ cảnh đôi khi được trả lại, vì câu truy vấn không thấy hết cửa sổ cũ của nó. Sổ khớp loại các dòng này.
- Sự kiện thiếu trường gộp không được đếm.
- Thực thể của luật đếm là biểu thức mà câu lọc cũng dùng, nên `::ffff:192.0.2.10` và `192.0.2.10` là một, và cảnh báo mang đúng thực thể đã đếm. Kết quả mang đối tượng và `disposition_id` như câu lọc. Ba chỗ này và bước `chosen` **đã chốt** (người dùng, 24/12/2026).

Đọc gọn (mục 4.2) đổi hai chỗ:

```sql
-- Trong near: mỗi thực thể chỉ giữ sự kiện của lát này trước, rồi tới phần ghi kho gần nhất.
ORDER BY ip_key, (ingest_time >= {from:DateTime64(3, 'UTC')} AND ingest_time < {to:DateTime64(3, 'UTC')}) DESC, ingest_time DESC
LIMIT {context:UInt32} BY ip_key
-- Trong picked: tối đa năm sự kiện mới nhất của mỗi thực thể vượt ngưỡng, nhiều nhất M dòng.
-- turn = row_number() OVER (PARTITION BY entity ORDER BY time_ms DESC, event_id)
WHERE turn <= 5
ORDER BY turn, time_ms DESC, event_id
LIMIT {keep:UInt32}
```

### 4.6 Phạm vi bị chặn

Trước mỗi lượt đọc, Detection engine gọi `GetUplinkHolds` của Agent Management qua mTLS ([06.23 mục 3](23-danh-tinh-va-quan-tri.md)), rồi so với ảnh chụp đang lưu ở bảng `hold_snapshot`:

1. **Giống nhau.** Đọc kho bằng ảnh chụp này và nhớ `seq`.
2. **Khác nhau.** Khoá dòng `hold_snapshot`, gọi lại RPC khi đang giữ khoá rồi so lần nữa. Nhờ gọi lại sau khi có khoá, hai bản chạy song song không ghi đè nhau bằng ảnh chụp cũ.
3. **Có khoảng bị gỡ.** Với mỗi luật chưa xoá đã từng chạy, kể cả đang tạm dừng, ghi một khoảng trống `released` từ `live_since` tới mốc hiện tại, kèm danh sách khoảng vừa gỡ và `context_to` bằng mốc hiện tại. Đầu đoạn không sớm hơn thời hạn lưu dài nhất. Tăng `seq`.
4. **Lúc ghi kết quả**, so `seq` với giá trị đã nhớ. Khác thì bỏ kết quả và đọc lại, vì phạm vi đã đổi giữa chừng.

Không có bước 4 thì có một kẽ hở: lượt đọc dùng phạm vi cũ, phạm vi được gỡ, rồi lượt đọc mới ghi xong và dời mốc. Phần vừa gỡ nằm giữa hai mốc và không ai quét.

**Quét bù phần vừa gỡ.** Chỉ dòng thuộc các khoảng vừa gỡ được coi là sự kiện mới. Điều kiện thêm vào `cand` (câu lọc) hoặc `fresh` (câu đếm):

```sql
AND arrayExists(h -> h.1 = agent_id AND h.2 = toUInt8(stream) AND (h.3 = '' OR h.3 = queue_epoch)
  AND record_seq BETWEEN h.4 AND h.5, {only:Array(Tuple(UUID, UInt8, String, Int64, Int64))})
```

Luật đếm còn phải đặt `until` bằng **cuối khoảng trống** (`context_to`), không phải cuối lát. Ví dụ KT-05 có 6 lần sai bị chặn, ghi kho 09:00; KT-07 có 5 lần sai cùng IP, ghi kho 09:07. Khi gỡ chặn, lát 09:00 chỉ thấy 6 lần nếu ngữ cảnh dừng ở cuối lát, còn lát 09:05 không có dòng nào vừa gỡ. Cả hai lát đều im lặng dù cửa sổ có 11 lần. Đặt `until` ở cuối khoảng trống thì lát 09:00 thấy đủ 11.

Không lấy được phạm vi thì không đọc kho và giữ mốc. Phạm vi chỉ thu hẹp khi đang phục vụ; mở rộng chỉ xảy ra khi khôi phục, lúc Detection engine đã dừng (mục 1.3 dòng 6).

### 4.7 Số đo

Đo ngày 22/12/2026 trên máy phát triển, ClickHouse 26.3.77.6, 2 luồng mỗi truy vấn, `events` 117 triệu dòng tổng hợp của 7 ngày ở 200 sự kiện mỗi giây. Đây là số của máy phát triển, chưa phải máy lab của R7.

| Phép đo | Kết quả |
| --- | --- |
| Lát 1 giây, chưa có chỉ mục và giới hạn giờ | khoảng 7 giây |
| Một luật lọc: lát 1 giây / 5 phút (60.000 sự kiện, JSON trung bình 862 byte) | 70 ms / 165 ms, 156 MiB |
| Lô 50 luật lọc đọc JSON: lát 1 giây / 5 phút | 105 ms / 575 ms, 158 MiB |
| Bản triển khai (23/12/2026), 1,44 triệu dòng, lô 50 luật có trả đối tượng: lát 1 giây / 5 phút | 76 ms / 1,0 giây |
| Như trên, câu không trả đối tượng và chưa cắt sớm: lát 1 giây / 5 phút | 65 ms / 1,1 giây |
| Bản triển khai, một luật khớp cả 60.000 sự kiện của lát 5 phút | 0,18 giây, tối đa 162 MiB |
| Luật đếm cửa sổ 10 phút: lát 5 giây / 5 phút | 145 ms / 185 ms, 31 MiB |
| Luật đếm lát 60 giây, cửa sổ 1 giờ / 6 giờ / 24 giờ | 0,19 / 0,45 / 1,4 giây, tối đa 138 MiB |
| Một IP dò 300 lần mỗi giây, cửa sổ có 180.000 sự kiện | 750 ms, 267 MiB, trả 1.500 sự kiện mới |
| Bản triển khai (23/12/2026), cùng ca: lát 5 giây / đọc gọn 5 phút | 0,71 giây, 239 MiB, trả 1.500 sự kiện mới / 0,25 giây, 55 MiB |
| Một IP dò 1.000 lần mỗi giây: câu đầy đủ / đọc gọn 5 phút | vượt 512 MiB / 270 ms, 141 MiB |
| 400 IP cùng dò, tổng 1.000 lần mỗi giây, đọc gọn 5 phút | 380 ms, 181 MiB, trả 2.000 sự kiện |
| Thêm 1.024 khoảng chặn: luật lọc lát 1 giây / luật đếm lát 5 giây | 85 ms / 260 ms |
| Quét bù sau gỡ chặn, lát 6 giờ: luật lọc / luật đếm | 0,52 / 0,27 giây |
| Một vòng nhận việc và dời mốc của 50 luật trên PostgreSQL | 5 ms |
| Ghi 1.000 kết quả của 1.000 thực thể khác nhau | 0,3–0,8 giây |
| Bản triển khai: ghi 5.000 kết quả của 5.000 thực thể / gửi cooldown 5.000 cảnh báo | 0,3–0,5 / 0,5 giây |
| Bản triển khai: lô 100 luật, mỗi luật 1.000 kết quả của 1.000 thực thể / 5.000 kết quả (mức M) | 10 / 26 giây, dưới 2 phút giữ việc |

Gỡ chặn một Agent thì mỗi luật quét lại tối đa 7 ngày telemetry, tức 28 lát 6 giờ. Với 200 luật lọc và 50 luật đếm, việc này mất khoảng một giờ và chạy sau luật thường.

Từ số này, trần đề xuất cho M1 là 200 luật lọc và 50 luật đếm đang chạy, trong đó tối đa 10 luật đếm có chu kỳ dưới 60 giây. Vượt trần thì từ chối bật thêm luật. Đo lại ở R7 trên máy lab.

**Cách giữ trần** (**đã chốt**, người dùng, 24/12/2026): luật Chạy thử và Bật cùng chiếm chỗ; luật tạm dừng, luật đã xoá và luật `language = 'none'` không. Trần được kiểm khi bật, chạy lại, và khi sửa một luật đang chạy làm nó chiếm thêm loại chỗ (luật lọc thành luật đếm, luật đếm thành chạy dày). Sửa một luật vẫn giữ nguyên loại thì không bị chặn, dù trần đã đầy. Mọi lần bật và sửa xếp hàng bằng một khoá advisory theo giao dịch, để hai người không cùng chiếm chỗ cuối. Lệnh `seed` không kiểm.

**Đo tải qua cả đường thật** (24/12/2026, ticket 20). `make lab-load` với bài `steady` làm mốc so sánh và bài `detection`: 100 Agent giả lập gửi 200 sự kiện mỗi giây trong 15 phút (180.000 sự kiện), mọi container trên một máy 20 CPU, 39 GiB RAM đang chạy cả việc khác. Năm luật lọc trong số được thêm khớp đều với tải, các luật còn lại không khớp gì. Mười luật đếm chạy mỗi 5 giây, cửa sổ 10 phút, phần lớn vượt ngưỡng như đang có đợt dò mật khẩu; ở cột trần có thêm 40 luật đếm chạy mỗi 60 giây. Số luật đang chạy gồm cả 5 luật đi kèm server.

| Phép đo | Mốc so sánh: 5 luật | 55 luật lọc, 10 luật đếm | Đúng trần: 200 lọc, 50 đếm |
| --- | --- | --- | --- |
| Độ trễ lịch của luật chậm nhất, p50 / p95 / lớn nhất | không đo | 0,0 / 1,1 / 3,6 giây | 0,2 / 6,7 / 9,97 giây |
| Vào kho tới ghi khớp, luật tức thời, p95 | không đo | 1,2 giây | 1,2 giây |
| Kết quả khớp đã ghi | không đo | 142.573 | 374.141 |
| Khoảng trống, lượt lỗi, đọc gọn | không đo | 0 / 0 / 0 | 0 / 0 / 0 |
| CPU ClickHouse, trung bình / lớn nhất (100% là một lõi) | 27% / 56% | 64% / 150% | 96% / 182% |
| CPU PostgreSQL, trung bình / lớn nhất | 31% / 56% | 35% / 60% | 41% / 75% |
| CPU Detection engine, trung bình / lớn nhất | 2% / 7% | 5% / 15% | 8% / 25% |
| `Ack` p95 / p99, từ lần gửi đầu | 1.075 / 1.193 ms | 1.063 / 1.191 ms | 1.060 / 1.185 ms |
| Phát sinh tới tra được, p95 | 2,7 giây | 3,1 giây | 2,7 giây |

- Yêu cầu của bước 9, luật chậm nhất trễ dưới 10 giây với 50 luật lọc và 10 luật đếm, đạt: lớn nhất 3,6 giây.
- **Trần 200 luật lọc và 50 luật đếm giữ nguyên, không nâng.** Ở đúng trần, luật chậm nhất trễ tới 9,97 giây, sát mức 10 giây của bài thử và còn xa ngưỡng cảnh báo vận hành 60 giây (mục 12). Máy yếu hơn thì phải đo lại.
- `Ack` p95 vượt ngưỡng 500 ms của Phase 2 ở cả ba cột, bằng nhau: đây là lệch đã duyệt của Phase 2 (kế hoạch việc mở 29), bộ phát hiện không làm nó xấu thêm. **Đã chốt** (người dùng, 24/12/2026): Đợt 3 ghi nhận cùng lệch này.
- Bài thử chỉ có 15 phút dữ liệu. Nó không nói gì về kho đầy 7 ngày như bảng đo ở trên, cũng không về máy lab của R7.

## 5. PostgreSQL

Database riêng `edr_detection_engine`, role migration `detection_engine_migration` và role runtime `detection_engine_runtime` theo ADR 0002 và 0009.

Bảng của IoC (`ioc_list`, `ioc_entry`, `ioc_exclusion`, `ioc_retro`), cột `alert_group.ioc` và ngôn ngữ `ioc` của `rule_version` nằm ở migration `00006_ioc.sql` ([LLD 17 mục 3.3](17-ioc.md#33-lược-đồ)). Bảng, cột của gói luật và việc bỏ ngôn ngữ `sql` nằm ở migration `00008_goi_luat.sql` (mục 19).

```sql
-- Luật: phần thay đổi được. Nội dung nằm ở rule_version, không sửa sau khi tạo.
CREATE TABLE rule (
  rule_id uuid PRIMARY KEY, -- ID ổn định, giữ nguyên qua mọi phiên bản. Là thành phần của khoá bỏ trùng và alert_id.
  source text NOT NULL CHECK (source IN ('system', 'vendor', 'soc')), -- system: đi kèm server; vendor: gói luật đã ký; soc: tạo trên console.
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 200), -- Tên hiện ở danh sách luật và trong cảnh báo.
  mode text NOT NULL CHECK (mode IN ('draft', 'trial', 'alert', 'paused')), -- Nháp, Chạy thử, Bật cảnh báo, Tạm dừng.
  resume_mode text CHECK (resume_mode IN ('trial', 'alert')), -- Chế độ quay về khi hết tạm dừng.
  version integer NOT NULL CHECK (version > 0), -- Phiên bản đang chạy.
  change_seq bigint NOT NULL DEFAULT 1, -- Tăng mỗi lần đổi chế độ hoặc phiên bản. Lượt chạy mang số cũ thì bị bỏ kết quả.
  created_at timestamptz NOT NULL DEFAULT now(),
  trialled_at timestamptz, -- Lần đầu vào Chạy thử, hoặc xong một lượt chạy thử trên dữ liệu cũ. NULL: chưa từng thử, bật phải xác nhận (mục 3.2).
  deleted_at timestamptz, -- Xoá mềm, để cảnh báo cũ vẫn tra được tên luật. Luật đã xoá không được nhận việc nữa.
  CHECK ((mode = 'paused') = (resume_mode IS NOT NULL)) -- Tạm dừng mà không nhớ chế độ cũ thì không biết quay về đâu.
);

-- Nội dung của một phiên bản luật. Chỉ thêm, không sửa: cảnh báo cũ dẫn về đúng nội dung đã sinh ra nó.
CREATE TABLE rule_version (
  rule_id uuid NOT NULL REFERENCES rule,
  version integer NOT NULL CHECK (version > 0),
  language text NOT NULL CHECK (language IN ('pipe', 'sql', 'none')), -- sql: chỉ cho nguồn vendor (việc mở 4). none: luật "Tình trạng phát hiện", không quét kho.
  query text NOT NULL CHECK (length(query) <= 8192), -- Văn bản người dùng gõ. Mỗi lần chạy dịch lại từ đây.
  every_seconds integer NOT NULL CHECK (every_seconds = 1 OR every_seconds BETWEEN 5 AND 86400), -- 1: tức thời. Từ 5: theo lịch.
  window_seconds integer NOT NULL CHECK (window_seconds BETWEEN 0 AND 86400), -- Cửa sổ đếm theo giờ phát sinh. 0: luật lọc.
  group_by text NOT NULL CHECK (group_by IN ('entity', 'event')), -- Gộp theo thực thể, hay mỗi sự kiện một cảnh báo.
  entity_fields text[] NOT NULL DEFAULT '{}', -- Trường tạo nên thực thể. Rỗng: bản cài gửi sự kiện.
  group_seconds integer NOT NULL CHECK (group_seconds BETWEEN 3600 AND 604800), -- Độ dài cửa sổ gộp.
  cooldown_seconds integer NOT NULL CHECK (cooldown_seconds BETWEEN 0 AND 86400), -- Khoảng cách tối thiểu giữa hai bản tin của một cảnh báo.
  severity_id smallint CHECK (severity_id BETWEEN 2 AND 5), -- OCSF: 2 thấp, 3 trung bình, 4 cao, 5 nghiêm trọng. NULL: lấy từ sự kiện.
  risk_score smallint NOT NULL CHECK (risk_score BETWEEN 0 AND 100), -- Điểm rủi ro.
  attack text[] NOT NULL DEFAULT '{}', -- Mã kỹ thuật MITRE ATT&CK, ví dụ T1110.
  description text NOT NULL DEFAULT '' CHECK (length(description) <= 2000), -- Giải thích cho người xử lý cảnh báo. Trần bằng trần của finding_info.desc (06.19 mục 3.1).
  created_by text NOT NULL, -- user_id người tạo phiên bản, hoặc 'system'.
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (rule_id, version),
  CHECK ((language = 'none') = (query = '')), -- Luật có quét kho thì phải có truy vấn.
  CHECK (window_seconds = 0 OR severity_id IS NOT NULL), -- Luật đếm gộp nhiều sự kiện nên không có mức độ của sự kiện để lấy.
  CHECK (window_seconds = 0 OR every_seconds >= 5) -- Luật đếm đọc nhiều hơn, không chạy mỗi giây.
);

-- Phạm vi bị chặn của lượt đọc gần nhất. Có đúng một dòng. Mọi lượt ghi kết quả so seq để không ghi kết quả đọc bằng phạm vi cũ.
CREATE TABLE hold_snapshot (
  only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row), -- Khoá chính chỉ nhận true, nên bảng không thể có dòng thứ hai.
  seq bigint NOT NULL, -- Tăng khi phạm vi đổi.
  ranges jsonb NOT NULL, -- Danh sách khoảng đã sắp thứ tự, để so hai ảnh chụp bằng phép bằng.
  changed_at timestamptz NOT NULL DEFAULT now()
);

-- Việc quét. live: mốc của luật đang chạy. gap: khoảng trống phát hiện. preview: chạy thử trên dữ liệu cũ.
-- Dòng live bị cập nhật mỗi giây. fillfactor chừa chỗ trong trang để cập nhật tại chỗ, và không cột nào thay đổi mỗi lượt có chỉ mục.
CREATE TABLE scan_task (
  task_id uuid PRIMARY KEY,
  rule_id uuid NOT NULL REFERENCES rule,
  kind text NOT NULL CHECK (kind IN ('live', 'gap', 'preview')),
  reason text CHECK (reason IN ('failed', 'overflow', 'released', 'paused', 'expired', 'manual', 'ioc')), -- Chỉ gap: vì sao có khoảng trống (mục 7).
  state text NOT NULL CHECK (state IN ('active', 'stopped', 'waiting', 'done', 'skipped', 'lost')), -- stopped: luật tạm dừng. waiting: chờ người quyết. skipped: người dùng chọn bỏ qua. lost: dữ liệu đã hết hạn lưu.
  scan_from timestamptz NOT NULL, -- Đầu phần chưa quét, theo ingest_time (đồng hồ ClickHouse). Với live đây là mốc.
  scan_to timestamptz, -- Cuối phần cần quét. NULL với live: đọc tới mốc an toàn hiện tại.
  live_since timestamptz, -- Chỉ live: mốc lúc luật rời Nháp lần đầu. Giữ nguyên khi tạm dừng rồi chạy lại. Gỡ chặn thì xét lại từ đây.
  version_since timestamptz, -- Chỉ live: mốc lúc phiên bản và chế độ hiện tại bắt đầu chạy. Câu đếm dùng để biết cửa sổ nào đã được trả về.
  only_ranges jsonb, -- Có giá trị: chỉ dòng thuộc các khoảng vừa gỡ chặn được coi là mới (mục 4.6).
  context_to timestamptz, -- Đi cùng only_ranges: cận ngữ cảnh của luật đếm. NULL: cuối lát.
  matches bigint NOT NULL DEFAULT 0 CHECK (matches >= 0), -- Chỉ gap và preview: số kết quả mới đã ghi, để so với trần mà không ăn vào trần ngày của luật.
  partial boolean NOT NULL DEFAULT false, -- Chỉ preview: kết quả chưa đủ (đọc gọn, chạm trần 10.000, lát quá nặng hoặc bỏ dở vì lỗi).
  alert_only boolean NOT NULL DEFAULT false, -- Chỉ gap: sinh ra lúc luật đang bật cảnh báo, nên chỉ quét khi luật đang bật (mục 7). Migration 00003.
  rule_version integer, -- Chỉ preview: phiên bản được thử, chốt lúc tạo lượt.
  range_from timestamptz, -- Chỉ preview: đầu khoảng đã chọn. Cùng scan_from và scan_to cho biết tiến độ. Migration 00002.
  alerts bigint NOT NULL DEFAULT 0 CHECK (alerts >= 0), -- Chỉ preview: số cảnh báo dự kiến. Migration 00002.
  slice_seconds integer NOT NULL DEFAULT 300 CHECK (slice_seconds BETWEEN 1 AND 21600), -- Độ dài lát kế tiếp. Lát quá nặng thì giảm nửa, đọc nhanh thì tăng đôi. Lưu lại để lần nhận việc sau không dò lại từ đầu.
  next_run_at timestamptz NOT NULL DEFAULT now(), -- Giờ đến hạn (đồng hồ PostgreSQL).
  claim_id uuid, -- Thẻ của lần nhận việc hiện tại. Mỗi lần nhận sinh thẻ mới.
  claimed_until timestamptz, -- Quá giờ này bản khác được nhận lại việc.
  failures integer NOT NULL DEFAULT 0, -- Số lần lỗi liên tiếp, chỉ về 0 khi đọc thành công. Khác 0 thì luật chạy riêng, không vào lô.
  last_error text, -- Mã lỗi, không có nội dung sự kiện.
  last_ok_at timestamptz, -- Lần chạy xong gần nhất.
  created_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz,
  CHECK ((kind = 'gap') = (reason IS NOT NULL)),
  CHECK ((kind = 'preview') = (range_from IS NOT NULL)), -- Migration 00002.
  CHECK ((kind = 'live') = (scan_to IS NULL)),
  CHECK ((kind = 'live') = (live_since IS NOT NULL)),
  CHECK ((kind = 'live') = (version_since IS NOT NULL)),
  CHECK (scan_to IS NULL OR scan_from <= scan_to),
  CHECK ((only_ranges IS NULL) = (context_to IS NULL)),
  CHECK ((claim_id IS NULL) = (claimed_until IS NULL))
) WITH (fillfactor = 50);
CREATE UNIQUE INDEX scan_task_one_live ON scan_task (rule_id) WHERE kind = 'live'; -- Một luật chỉ có một mốc.

-- Sổ khớp: khoá chính bảo đảm một sự kiện chỉ được tính một lần cho mỗi luật và chế độ.
CREATE TABLE rule_match (
  rule_id uuid NOT NULL REFERENCES rule,
  scope text NOT NULL, -- 'alert', 'trial' hoặc 'preview:<task_id>'.
  event_id bytea NOT NULL CHECK (octet_length(event_id) = 32), -- SHA-256 của 06.4 mục 2, lưu dạng byte thay vì 64 ký tự hex.
  rule_version integer NOT NULL, -- Phiên bản đã khớp. Không nằm trong khoá: sửa luật không báo lại sự kiện cũ.
  entity text NOT NULL,
  agent_id uuid NOT NULL,
  group_id uuid NOT NULL, -- Nhóm lúc nhận sự kiện. ListMatches lọc theo cột này để người của nhóm A không thấy bản cài của nhóm B.
  event_time timestamptz NOT NULL, -- Giờ phát sinh.
  alert_id bytea CHECK (octet_length(alert_id) = 32), -- Cảnh báo chứa sự kiện này. NULL ở chế độ Chạy thử; lượt thử dữ liệu cũ ghi ID cảnh báo dự kiến (mục 3.2).
  matched_at timestamptz NOT NULL DEFAULT now(),
  event_expires_at timestamptz NOT NULL, -- Hạn lưu của sự kiện. Quá hạn thì sự kiện không đọc được nữa nên dòng này xoá được.
  PRIMARY KEY (rule_id, scope, event_id)
);
CREATE INDEX rule_match_recent ON rule_match (rule_id, scope, matched_at DESC); -- Trang "Kết quả khớp" của luật.
CREATE INDEX rule_match_event ON rule_match (event_id); -- Chi tiết sự kiện: những luật nào đã khớp.
CREATE INDEX rule_match_alert ON rule_match (alert_id) WHERE alert_id IS NOT NULL; -- Mọi sự kiện của một cảnh báo.
CREATE INDEX rule_match_expiry ON rule_match (event_expires_at); -- Việc dọn dẹp.

-- Số kết quả theo ngày của luật đang chạy, không gồm quét bù: hiện trên danh sách luật và tính trần ngày.
CREATE TABLE rule_day (
  rule_id uuid NOT NULL REFERENCES rule,
  scope text NOT NULL,
  day date NOT NULL, -- Ngày phát hiện của lúc khớp, ghi bằng ngày UTC mà nó bắt đầu (mục 4.2).
  matches bigint NOT NULL CHECK (matches >= 0),
  PRIMARY KEY (rule_id, scope, day)
);

-- Số kết quả theo ngày của từng nhóm Máy, để "Khớp hôm nay" chỉ đếm nhóm người gọi được xem (mục 10). Migration 00003.
-- Cộng cùng giao dịch với rule_day. rule_day giữ nguyên để lùi bản dịch vụ vẫn ghi được.
CREATE TABLE rule_day_group (
  rule_id uuid NOT NULL REFERENCES rule,
  scope text NOT NULL,
  day date NOT NULL, -- Ngày phát hiện, tính như rule_day.
  group_id uuid NOT NULL, -- Nhóm Máy lúc nhận sự kiện, như rule_match.group_id.
  matches bigint NOT NULL CHECK (matches >= 0),
  PRIMARY KEY (rule_id, scope, day, group_id)
);

-- Cảnh báo đang gộp: phần đã khớp nhưng chưa gửi vì còn cooldown.
CREATE TABLE alert_group (
  alert_id bytea PRIMARY KEY CHECK (octet_length(alert_id) = 32), -- SHA-256 của (luật, thực thể, đầu cửa sổ gộp).
  rule_id uuid NOT NULL REFERENCES rule,
  rule_version integer NOT NULL, -- Phiên bản của lần khớp mới nhất. Bản tin lấy tên, mức độ, MITRE từ đây.
  entity text NOT NULL,
  window_start timestamptz NOT NULL, -- Đầu cửa sổ gộp.
  stored_count bigint NOT NULL DEFAULT 0 CHECK (stored_count >= 0), -- Số dòng sổ khớp của cảnh báo, để so với trần mỗi cảnh báo.
  partial boolean NOT NULL DEFAULT false, -- true: số lần thật có thể lớn hơn (chạm trần, hoặc có lát đọc gọn).
  pending_count bigint NOT NULL DEFAULT 0 CHECK (pending_count >= 0), -- Số sự kiện khớp chưa gửi. Bằng 0 khi chỉ báo cuộc tấn công còn tiếp diễn.
  pending_first timestamptz, -- Giờ phát sinh nhỏ nhất của phần chưa gửi.
  pending_last timestamptz, -- Giờ phát sinh lớn nhất của phần chưa gửi. NULL: không còn gì chờ.
  pending_severity smallint, -- Mức độ cao nhất của phần chưa gửi.
  pending_evidence jsonb[] NOT NULL DEFAULT '{}', -- Tối đa 20 sự kiện làm bằng chứng.
  pending_agents jsonb[] NOT NULL DEFAULT '{}', -- Tối đa 1.000 bản cài có kết quả chưa gửi, kèm nhóm, tên Máy và giờ muộn nhất. Đầy thì giữ bản cài mới nhất của mỗi nhóm trước, theo 06.19 mục 3.1. Vẫn cộng khi cảnh báo đã chạm trần, để Máy mới bị tấn công vẫn hiện ra.
  pending_observables jsonb[] NOT NULL DEFAULT '{}', -- Tối đa 50 đối tượng của phần chưa gửi: IP, tài khoản, tệp, hash.
  last_sent_at timestamptz, -- Lần gửi gần nhất, mốc tính cooldown.
  send_after timestamptz, -- Giờ được gửi. NULL: không còn gì chờ.
  CHECK (pending_count = 0 OR pending_last IS NOT NULL),
  CHECK ((pending_last IS NULL) = (send_after IS NULL)) -- Có phần chờ thì phải có giờ gửi, nên không thể bị quên.
);
CREATE INDEX alert_group_due ON alert_group (send_after) WHERE send_after IS NOT NULL;

-- Outbox (ADR 0005). payload giữ nguyên byte để lần gửi lại giống hệt lần đầu.
CREATE TABLE alert_outbox (
  occurrence_id uuid PRIMARY KEY, -- ID của bản tin. Alert Management bỏ bản tin có ID đã thấy.
  alert_id bytea NOT NULL, -- Khoá Kafka, để các bản tin của một cảnh báo vào cùng partition.
  payload bytea NOT NULL, -- JSON OCSF 2004 (mục 8).
  created_at timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz -- NULL: chưa có ACK của Redpanda.
);
CREATE INDEX alert_outbox_waiting ON alert_outbox (created_at) WHERE published_at IS NULL;
```

Quyền của role runtime:

```sql
GRANT USAGE ON SCHEMA public TO detection_engine_runtime;
GRANT SELECT, INSERT, UPDATE ON rule, scan_task, hold_snapshot, rule_day, alert_group TO detection_engine_runtime;
GRANT SELECT, INSERT ON rule_version TO detection_engine_runtime; -- Không UPDATE: phiên bản đã tạo thì không sửa.
GRANT SELECT, INSERT, DELETE ON rule_match TO detection_engine_runtime; -- Không UPDATE: đã khớp là sự thật đã ghi.
GRANT SELECT, INSERT, DELETE, UPDATE (published_at) ON alert_outbox TO detection_engine_runtime; -- Không sửa được payload đã lưu.
GRANT DELETE ON alert_group, rule_day, scan_task TO detection_engine_runtime; -- Dọn cửa sổ gộp cũ, thống kê cũ và việc đã xong.
GRANT SELECT, INSERT, UPDATE, DELETE ON rule_day_group TO detection_engine_runtime; -- Cộng dồn số theo nhóm và dọn dòng cũ.
```

Bảng `audit_events` và quyền chỉ thêm của nó theo thư viện kiểm toán chung (06.23).

Dọn dẹp mỗi giờ, 5.000 dòng một giao dịch: `rule_match` khi `event_expires_at` đã qua 1 ngày (chạy thử: 7 ngày sau khi khớp), `alert_outbox` 7 ngày sau khi gửi, `alert_group` khi không còn phần chờ và bản tin cuối đã gửi quá 90 ngày, chưa gửi lần nào thì tính từ khi hết cửa sổ gộp (mốc theo giờ PostgreSQL vì đầu cửa sổ là giờ của Máy; **đã chốt**, người dùng, 24/12/2026), `scan_task` đã `done`, `skipped` hoặc `lost` quá 90 ngày, `rule_day` và `rule_day_group` quá 365 ngày. Xoá `rule_match` theo hạn lưu của sự kiện là an toàn: sự kiện hết hạn không đọc được nữa nên không thể khớp lại. **Đã chốt** (người dùng, 24/12/2026): tiến trình dọn một lượt lúc khởi động rồi mỗi giờ, lượt lỗi thì thử lại sau 5 phút. Một khoá tư vấn (advisory lock) của PostgreSQL để hai tiến trình không dọn cùng lúc. Lượt dọn cũng chuyển khoảng trống chờ quyết đã cũ hơn thời hạn lưu dài nhất thành `lost` (mục 7); kho không trả lời thì bỏ riêng bước này, phần xoá vẫn chạy. Lượt dọn cũng ghi phần quá hạn của đoạn chưa quét thành `expired` (mục 7). Một bước lỗi không chặn các bước sau. Tuổi của một việc quét tính từ `finished_at`, không có thì từ `created_at`.

## 6. Một lượt chạy

```text
 1. nhận lô việc đến hạn ──► PostgreSQL (giữ việc 2 phút)
 2. lấy phạm vi bị chặn ───► Agent Management, so với hold_snapshot
 3. lấy mốc an toàn ───────► ClickHouse
 4. đọc lát ───────────────► ClickHouse
 5. ghi kết quả ───────────► PostgreSQL, một giao dịch:
        sổ khớp + cảnh báo đang gộp + outbox + dời mốc
 6. gửi outbox ────────────► topic alert ──► Alert Management
```

Bước 1 đến 5 do một goroutine làm trọn. Dừng ở bất kỳ đâu trước khi giao dịch bước 5 commit thì không có gì được ghi, và lượt sau đọc lại đúng lát đó.

### 6.1 Nhận việc

Nhiều bản Detection engine chạy cùng lúc được. Mỗi lần nhận sinh một **thẻ** (`claim_id`) và giữ việc 2 phút. Bản bị chết thì hết 2 phút bản khác nhận lại. Mọi giờ dùng để so hạn đều lấy từ PostgreSQL.

Làn quét bù có thêm một điều kiện cho việc `ioc`: chỉ việc cũ nhất còn chạy được của luật "Đối chiếu IoC" được nhận ([LLD 9.10–9.11 mục 22](17-ioc.md#22-đối-chiếu-lùi-khi-danh-sách-đổi-liên-tục-đ52-further-notes-f)).

```sql
-- lead: việc đến hạn sớm nhất của làn mà chưa bản nào giữ. SKIP LOCKED bỏ qua dòng bản khác đang nhận.
-- "Chưa đến hạn" chỉ đúng khi next_run_at nằm trong khoảng chờ hợp lệ. Xa hơn thế nghĩa là đồng hồ
-- PostgreSQL vừa bị chỉnh lùi; coi như đến hạn, nếu không mọi luật đứng yên. Hạn giữ việc cũng vậy.
WITH lead AS (
  SELECT t.task_id, t.scan_from, t.slice_seconds, t.failures, v.window_seconds
  FROM scan_task t JOIN rule r USING (rule_id) JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
  WHERE t.kind = 'live' AND t.state = 'active' AND r.deleted_at IS NULL AND (v.window_seconds > 0) = $4
    AND NOT t.next_run_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => greatest(v.every_seconds, 300))
    AND (t.claimed_until IS NULL OR NOT t.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $3))
  ORDER BY t.next_run_at, t.task_id LIMIT 1 FOR UPDATE OF t SKIP LOCKED
),
-- lot: chính việc đó, cộng mọi luật lọc khác đến hạn và có cùng mốc. Luật đếm và luật đang lỗi luôn đi một mình.
lot AS (
  SELECT t.task_id
  FROM scan_task t JOIN rule r USING (rule_id) JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version JOIN lead ON true
  WHERE t.task_id = lead.task_id OR (lead.window_seconds = 0 AND v.window_seconds = 0 AND lead.failures = 0 AND t.failures = 0
    AND lead.slice_seconds > 1 AND t.slice_seconds > 1
    AND t.scan_from = lead.scan_from AND t.kind = 'live' AND t.state = 'active' AND r.deleted_at IS NULL
    AND NOT t.next_run_at BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => greatest(v.every_seconds, 300))
    AND (t.claimed_until IS NULL OR NOT t.claimed_until BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => $3)))
  ORDER BY t.task_id LIMIT $1 FOR UPDATE OF t SKIP LOCKED
)
-- Đóng thẻ mới lên cả lô. change_seq và mode trả về để lúc ghi biết luật có bị sửa giữa chừng không.
UPDATE scan_task t SET claim_id = $2, claimed_until = clock_timestamp() + make_interval(secs => $3)
FROM lot, rule r WHERE t.task_id = lot.task_id AND r.rule_id = t.rule_id
RETURNING t.task_id, r.rule_id, r.change_seq, r.mode, t.scan_from, t.slice_seconds,
  -- Mốc cao nhất của mọi luật, để thấy đồng hồ kho lùi (mục 6.4). Câu con không phụ thuộc dòng ngoài.
  coalesce((SELECT max(m.scan_from) FROM scan_task m WHERE m.kind = 'live'), t.scan_from)
```

`$1` là số luật tối đa của lô (100), `$2` là thẻ mới, `$3` là số giây giữ việc (120), `$4` là làn: `false` cho luật lọc, `true` cho luật đếm. Hai làn có goroutine riêng, để 50 luật đếm cùng đến hạn ở đầu phút không làm luật tức thời trễ theo. Luật IoC là làn thứ ba: hai làn kia bỏ `language = 'ioc'` ở cả việc dẫn đầu lẫn phần còn lại của lô ([LLD 17 mục 5.1](17-ioc.md#51-một-luật-hệ-thống)).

- Các luật lọc cùng mốc tự gộp thành một lô. Luật vừa bật có mốc khác nên chạy riêng một lượt, rồi nhập lô nhờ mốc được cắt xuống giây chẵn (mục 4.2).
- Luật đang lỗi (`failures > 0`) chạy riêng cho tới khi đọc thành công, để không kéo cả lô lỗi theo. Luật có lát đã ngắn nhất (`slice_seconds = 1`) cũng chạy riêng, vì đó là luật vừa làm lát quá nặng hoặc vừa đọc gọn (mục 4.2; **đã chốt**, người dùng, 24/12/2026).
- **Mỗi lần giữ việc đọc kho tối đa hai câu** (một câu thường, một câu đọc gọn), mỗi câu tối đa 30 giây. Cộng thời gian lấy phạm vi chặn và ghi kết quả vẫn dưới 2 phút, nên thẻ không hết hạn giữa chừng.
- **Mốc an toàn hỏi sau khi nhận lô**, rồi so với mốc cao nhất đọc lúc nhận. Dùng mốc an toàn hỏi từ trước thì bản khác có thể đã dời mốc của một luật qua nó, trông giống đồng hồ kho vừa lùi (mục 6.4), và mọi luật bị đưa về trước ít nhất một giờ.
- **Máy mất điện giữa giao dịch.** PostgreSQL vẫn thấy kết nối còn mở và giữ khoá tới khi TCP báo chết, mặc định hơn 2 giờ. Trong lúc đó `SKIP LOCKED` bỏ qua các việc ấy dù thẻ đã hết hạn. Vì vậy mỗi giao dịch của `ledger` đặt `idle_in_transaction_session_timeout` 30 giây. Hạn chờ của `GetUplinkHolds` phải ngắn hơn số này, vì có lúc nó được gọi trong giao dịch (mục 4.6).

Việc quét bù và chạy thử dùng câu tương tự, mỗi lần một việc. Quét bù chỉ nhận khoảng trống của luật đang ở chế độ Chạy thử hoặc Bật cảnh báo, riêng khoảng `alert_only` chỉ nhận khi luật đang Bật cảnh báo (mục 7); chạy thử nhận lượt của luật chưa xoá ở mọi chế độ.

### 6.2 Ghi kết quả

Một giao dịch cho cả lô, khoá theo thứ tự cố định để hai bản không khoá chéo nhau:

| Bước | Việc | Không đạt thì |
| --- | --- | --- |
| 1 | `rule`: khoá `FOR SHARE` theo `rule_id`, so `change_seq` với lúc nhận việc. | Luật vừa bị sửa hoặc đổi chế độ. Bỏ kết quả của riêng luật đó, giữ mốc, chạy lại bằng nội dung mới. |
| 2 | `hold_snapshot`: khoá `FOR SHARE`, so `seq`. | Bỏ cả lô và đọc lại (mục 4.6). |
| 3 | `scan_task`: khoá `FOR UPDATE` theo `task_id`, so `claim_id`. | Đã quá hạn giữ và bản khác nhận mất. Bỏ kết quả của việc đó. |
| 4 | Loại sự kiện đã có trong sổ khớp, rồi đọc số đã lưu và bỏ phần vượt trần (mục 4.2). Đọc không khoá, nên hai bản cùng ghi có thể vượt trần một chút. | |
| 5 | `rule_match`: `INSERT … ON CONFLICT DO NOTHING RETURNING`. Chỉ dòng được trả về là kết quả mới. | |
| 6 | Cộng số kết quả mới vào `rule_day` và, theo nhóm Máy của từng kết quả, vào `rule_day_group`; khi quét bù và chạy thử thì cộng vào `scan_task.matches`. | |
| 7 | `alert_group`: với luật Bật cảnh báo, cộng kết quả mới vào cảnh báo, theo thứ tự `alert_id`. Phần vượt trần chỉ cập nhật giờ cuối, bản cài, mức độ và đánh dấu "chưa đủ". | |
| 8 | `alert_outbox`: cảnh báo đã tới giờ gửi thì tạo bản tin. | |
| 9 | `scan_task`: dời mốc, trả thẻ, đặt giờ chạy kế tiếp, xoá số lần lỗi nếu lát có đọc kho (lát rỗng chưa chứng minh luật đọc được). Quét bù tới `scan_to` đọc dưới khoá ở bước 3 thì chuyển `done`. Lát đọc gọn hoặc chạm trần cuối thì ghi thêm khoảng trống `overflow`. | |

Bước 5 và bước 9 nằm chung giao dịch là điểm mấu chốt. Mốc chỉ dời khi kết quả đã được lưu, và kết quả chỉ được lưu một lần.

**Nối khoảng trống.** Các lát liền nhau có cùng lý do thì kéo dài một dòng thay vì sinh nhiều dòng. Chỉ nối vào dòng cùng lý do, cùng trạng thái, cùng `only_ranges` và `context_to`, kết thúc đúng ở đầu lát, và **không có bản nào đang giữ**. Không có dòng như vậy thì tạo dòng mới. Bỏ điều kiện cuối thì quét bù có thể báo xong một đoạn vừa được kéo dài.

Riêng lát đọc gọn còn nối vào dòng kết thúc trước đầu lát **không quá 1 phút** (ticket 13; **đã chốt**, người dùng, 24/12/2026). Agent gửi theo lô, nên trong một đợt dò, giữa hai lần đọc gọn thường có vài giây chưa có sự kiện mới và đọc thường được; đòi liền nhau thì gần như chu kỳ nào cũng thêm một dòng cho người dùng phải quyết. Dòng được nối phủ luôn mấy giây đã đọc đủ đó; quét bù đọc lại chúng và sổ khớp bỏ phần đã báo.

Còn phần chưa đọc thì chạy tiếp ngay. Hết việc thì hẹn **giờ tròn chu kỳ** kế tiếp: luật 60 giây chạy ở đầu mỗi phút, luật tức thời ở đầu mỗi giây. Các luật cùng chu kỳ nhờ vậy đến hạn cùng lúc và vào chung lô.

Sửa luật khoá `rule` bằng `FOR NO KEY UPDATE`, tăng `change_seq`, đặt lại `version_since` bằng mốc hiện tại của `scan_task`, đặt `next_run_at` bằng hiện tại (chu kỳ cũ có thể còn cả ngày) và ghi kiểm toán trong cùng giao dịch.

### 6.3 Phân loại lỗi

| Lỗi | Ví dụ | Xử lý |
| --- | --- | --- |
| Hạ tầng | Không nối được ClickHouse, PostgreSQL, Agent Management; kho báo quá nhiều truy vấn | Giữ mốc, trả thẻ, thử lại sau 1, 2, 4… tới 30 giây có jitter. Không tính là lỗi của luật, không bỏ lát nào. Vòng chạy giữ thời gian chờ này, vì việc nào nhận tiếp cũng lỗi như nhau. |
| Lát quá nặng | `TIMEOUT_EXCEEDED`, `MEMORY_LIMIT_EXCEEDED` của riêng truy vấn, phản hồi quá 4 MiB, vượt M | Giảm nửa lát, tới 1 giây thì đọc gọn (mục 4.2). Đọc gọn vẫn lỗi thì tính là lỗi của luật. |
| Cả lô | Câu gộp nhiều luật lỗi, chưa biết do luật nào; hoặc cả lô quá nặng ở lát 1 giây | Tăng `failures` của mọi luật trong lô. Lần sau từng luật chạy riêng: luật tốt đọc xong thì về 0 và nhập lại lô, luật hỏng lộ ra. |
| Luật | Lỗi kiểu dữ liệu, trường không còn trong danh mục, câu truy vấn không dịch được (`pipe.ErrInvalid`) | Thử lại 10 lần, chờ tăng dần tới 5 phút. Vẫn lỗi thì ghi khoảng trống `failed` cho lát đó rồi mới dời mốc, và gửi cảnh báo hệ thống. `failures` không về 0, nên các lát lỗi sau đó nối vào cùng khoảng trống ngay lần lỗi đầu. |
| Ghi không hợp lệ | SQLSTATE lớp 22, 23 | Lỗi lập trình. Xử lý như lỗi của luật, ghi log mã lỗi, không ghi nội dung sự kiện. |

Số lần thử có giới hạn ở mức luật để một luật hỏng không giữ mốc mãi. Lỗi hạ tầng thì không giới hạn số lần, vì bỏ qua lát khi kho đang dừng chính là bỏ sót; thay vào đó mốc đứng lâu thì có cảnh báo hệ thống (mục 8.3). Lỗi lạ được xếp vào hạ tầng, nên `eventread.Scan` phải nhận ra đủ hai loại lỗi "lát quá nặng" và "luật": xếp nhầm thì luật đứng yên ở một lát mà không có khoảng trống nào.

### 6.4 Đồng hồ bị chỉnh lùi

**Đồng hồ kho.** Khi mốc an toàn nhỏ hơn mốc cao nhất của mọi luật quá 1 giây (mục 4.1), mọi luật được đưa mốc về trước, kể cả luật đang tạm dừng:

```sql
-- Đồng hồ kho vừa bị chỉnh lùi. $1: thẻ của lô vừa thấy dấu hiệu, NULL khi người thấy không cầm lô nào
-- (vòng canh, đổi chế độ). $2: mốc an toàn vừa đọc. $3: số giây lệch được coi là bình thường (1).
-- live khoá mọi dòng live theo thứ tự cố định. back tính chung cho mọi luật: không biết đồng hồ lùi lúc nào
-- kể từ lượt chạy tốt gần nhất, nên lùi thêm đúng khoảng đó, ít nhất một giờ.
WITH live AS (
  SELECT task_id, last_ok_at, claim_id, scan_from FROM scan_task WHERE kind = 'live' ORDER BY task_id FOR UPDATE
),
target AS (
  SELECT $2::timestamptz - greatest(interval '1 hour', clock_timestamp() - max(last_ok_at)) AS back
  FROM live
  -- Không còn mốc nào vượt đồng hồ, hoặc thẻ không còn, thì bản khác đã xử lý: không lùi lần nữa.
  HAVING max(scan_from) > $2::timestamptz + make_interval(secs => $3) AND ($1::uuid IS NULL OR bool_or(claim_id = $1))
)
-- Trả mọi thẻ, để lượt đang đọc bằng mốc cũ không ghi được và không kéo mốc lên lại.
UPDATE scan_task t SET scan_from = target.back, live_since = least(t.live_since, target.back),
  claim_id = NULL, claimed_until = NULL, next_run_at = clock_timestamp()
FROM target, live
WHERE t.task_id = live.task_id AND t.scan_from > target.back
```

Mốc cao nhất có thể thuộc về một luật ngoài lô, khi đó mốc của lô đã đủ cũ và câu trên không đụng tới việc của nó; cùng giao dịch, việc của lô được trả để khỏi chờ hết hạn giữ.

Mốc về trước nên luật tiếp tục chạy ngay, không phải chờ đồng hồ kho đuổi kịp mốc cũ. Luật đếm có thể khớp muộn tới bằng khoảng lùi, vì nó chỉ tính phần ghi kho trước cuối lát.

**Đồng hồ PostgreSQL.** `next_run_at` và `claimed_until` lưu giờ tuyệt đối. Đồng hồ lùi 1 giờ thì mọi việc trông như còn 1 giờ nữa mới đến hạn, và mọi luật đứng yên. Câu nhận việc chặn điều này: giờ hẹn xa hơn mức chờ hợp lệ thì coi như đã đến hạn. Cooldown của cảnh báo theo cùng quy tắc (mục 8.1).

Người dùng bật hay cho luật chạy lại đúng lúc mốc an toàn còn nhỏ hơn mốc cao nhất thì đưa mốc về trước như trên, trong cùng giao dịch, rồi mới đặt mốc đầu hay tạo khoảng trống `paused`.

## 7. Khoảng trống phát hiện

**Khoảng trống phát hiện** là một đoạn giờ ghi kho mà một luật chưa quét, hoặc quét chưa đủ. Mỗi khoảng là một dòng `scan_task` loại `gap`.

| Lý do | Khi nào có | Trạng thái đầu | Quét gì |
| --- | --- | --- | --- |
| `failed` | Luật lỗi 10 lần ở một lát | `active` | Cả đoạn, thử lại thưa dần tới 1 giờ một lần |
| `overflow` | Lát phải đọc gọn, hoặc luật chạm 100.000 kết quả trong ngày | `waiting` | Cả đoạn. Nên thu hẹp luật trước rồi mới quét lại |
| `released` | Vừa gỡ chặn sau khôi phục | `active` | Các dòng vừa gỡ, cùng ngữ cảnh của chúng (mục 4.6) |
| `paused` | Luật chạy lại sau tạm dừng | `waiting` | Cả đoạn, nếu người dùng chọn quét bù |
| `manual` | Người dùng yêu cầu quét lại (`StartRescan`) | `active` | Đoạn được chọn |
| `ioc` | IoC mới cần đối chiếu lùi | `active` | 7 ngày trước lúc IoC có hiệu lực, chỉ với các giá trị mới. Kết quả tạo cảnh báo thật (Q18). Không ghi `expired` cho phần quá hạn lưu và không tính vào "chưa quét" ([LLD 17 mục 5.1](17-ioc.md#51-một-luật-hệ-thống)) Giá trị mới tới khi còn việc đang chờ thì gộp vào việc đó ([mục 22 của LLD IoC](17-ioc.md#22-đối-chiếu-lùi-khi-danh-sách-đổi-liên-tục-đ52-further-notes-f)). |
| `expired` | Lát vừa đọc cũ hơn thời hạn lưu ngắn nhất | `lost` | Không quét được phần đã hết hạn. Chỉ để người dùng biết |

- Quét bù dùng cùng câu truy vấn, cùng bước ghi và cùng sổ khớp với quét thường, nên không báo lặp thứ đã báo.
- Goroutine quét bù chạy riêng, mỗi lúc một việc, để không chiếm chỗ của luật đang chạy. Lát bắt đầu ở 5 phút, tăng đôi khi đọc dưới 5 giây, tối đa 6 giờ.
- Phạm vi chặn lại đổi khi đang quét bù thì khoảng trống cũ vẫn đúng: câu truy vấn luôn loại phần đang bị chặn, và phần gỡ thêm có khoảng trống riêng.
- Quét bù phải đọc gọn thì đoạn đó thành một dòng `overflow` mới, mang theo `only_ranges` và `context_to`; phần còn lại quét tiếp. Chạy thử phải đọc gọn thì chỉ đánh dấu `partial`.
- Kết quả ghi theo chế độ của luật **lúc quét bù**: đang Bật thì có cảnh báo, đang Chạy thử thì không. Luật tạm dừng thì khoảng trống nằm chờ tới khi luật chạy lại.
- **Khoảng trống của lúc luật bật cảnh báo** (`alert_only`; **đã chốt**, người dùng, 24/12/2026) chỉ được quét khi luật đang Bật; lúc luật Chạy thử nó nằm chờ và vẫn tính vào "chưa quét". Nhờ vậy chuyển luật sang Chạy thử để sửa không làm đoạn đó được quét mà không sinh cảnh báo. Cờ đặt lúc khoảng trống sinh ra: luật đang Bật, hoặc, với đoạn `paused` và `released` của luật đang tạm dừng, chế độ trước khi tạm dừng là Bật; đoạn `manual` theo chế độ lúc người dùng yêu cầu. Đoạn `lost` không quét nên không mang cờ. Hai đoạn chỉ được nối khi cùng cờ. Đoạn đang chờ vẫn quyết (quét bù hay bỏ qua) được; quét bù thì chạy khi luật Bật. Dòng có từ trước migration `00003` giữ `false`.
- **Hết hạn lưu.** Thời hạn khác nhau theo luồng (telemetry 7 ngày, cảnh báo tại máy 90 ngày). View `ingest_horizon` trả thời hạn ngắn nhất và dài nhất. Lát nào cũ hơn thời hạn ngắn nhất thì vẫn quét, vì luồng giữ lâu hơn còn đọc được, và ghi thêm một dòng `expired` cho đoạn đó. Quy tắc này áp cho cả quét bù: khoảng trống `failed` sửa xong sau 8 ngày không được kết thúc như thể đã quét đủ. Riêng `released` không ghi, vì đoạn này tính từ lúc bật luật nên phần đầu thường quá hạn mà không chứa dòng nào vừa gỡ. Đoạn chưa ai quét (đang chờ quyết, đợi thử lại, hay của luật tạm dừng) mà đã quá thời hạn ngắn nhất thì lượt dọn mỗi giờ ghi phần đó là `expired`, không đợi tới lúc có lượt đọc. Khoảng trống chờ quyết cũ hơn thời hạn dài nhất thì tự chuyển thành `lost`.
- Trang Luật hiện số khoảng trống chưa xong của từng luật, lý do và đoạn giờ. Bỏ qua một khoảng trống thì nó chuyển `skipped`, phải ghi lý do và vào kiểm toán.

**Phần khoảng trống đã làm** (ticket 12). Các lựa chọn dưới đây **đã chốt** (người dùng, 24/12/2026):

- **Thời gian chưa quét.** `unscanned_seconds` là tổng độ dài phần còn lại của các khoảng `active` và `waiting`, gộp phần chồng nhau. Không tính `manual` (đoạn đó đã quét một lần), phần đã bỏ qua và phần đã mất. Trang Luật hiện "Còn 3 giờ chưa quét" cạnh số đoạn, làm tròn tới phút.
- **Quyết một đoạn.** Chỉ đoạn `waiting` quyết được. Quét bù chuyển nó sang `active`, chạy ngay. Bỏ qua phải có lý do tối đa 500 ký tự; lý do nằm ở cột lý do của dòng kiểm toán. Quét bù không đòi lý do.
- **Hỏi khi chạy lại.** Đổi chế độ xong, console đọc lại danh sách việc quét; có đoạn `paused` đang chờ thì mở hộp hỏi cho đoạn mới nhất, với "Để sau" đứng đầu.
- **Quét lại** (`manual`) chỉ cho luật Chạy thử hoặc Bật. Đoạn phải có `from` trước `to`, `to` không sau mốc của luật, `from` còn trong thời hạn lưu dài nhất. Không giới hạn số việc quét lại cùng lúc: chúng xếp hàng ở một goroutine nên không thêm tải cho kho.
- **Sửa luật** thì khoảng trống `active` đang chờ giờ thử lại được chạy ngay, số lỗi về 0.
- **Lát quét bù quá nặng**: chia đôi như luật đang chạy; lát 1 giây vẫn quá thì đọc gọn đoạn còn lại tối đa 5 phút, đoạn đó thành dòng `overflow` mới và quét bù chạy tiếp (mục 4.2). Đọc gọn mà kho vẫn không đọc nổi (quá giờ, quá bộ nhớ) thì đoạn đó thử lại thưa dần (tối đa 1 giờ một lần) và giữ nguyên ở `active` cho tới khi luật được thu hẹp (ticket 13).
- **Hết hạn lưu.** Lát đọc cũ hơn thời hạn lưu ngắn nhất ghi thêm dòng `expired` ở trạng thái `lost`, kể cả lát quét bù và quét lại. Mốc so là giờ kho trừ thời hạn ngắn nhất, theo giờ ghi kho; `ingest_horizon` tính hạn theo giờ nhận, nên một dòng nhận sớm hơn giờ ghi kho nhiều có thể hết hạn trước mốc này.
- **Đoạn chưa quét** (`waiting`, hoặc `active` không có bản nào đang giữ; trừ `manual` và `released`): lượt dọn mỗi giờ (mục 5) ghi phần cũ hơn thời hạn lưu ngắn nhất thành dòng `expired` và báo cảnh báo tình trạng. Đoạn gốc giữ nguyên trạng thái, vì luồng giữ lâu hơn còn đọc được. Phần đã ghi là mất thì lượt đọc sau không ghi lại. Đoạn `waiting` thành `lost` khi cả đoạn đã cũ hơn thời hạn lưu dài nhất.

## 8. Cảnh báo

### 8.1 Gộp và cooldown

**Thực thể** là thứ mà các kết quả khớp có chung: một bản cài, một IP, một tài khoản. Mặc định là bản cài gửi sự kiện. Luật đếm luôn dùng trường sau `by`. Nhiều trường thì ghép thành mảng JSON theo thứ tự khai báo. IPv4 ghi dạng thường (`192.0.2.10`), tên tài khoản và tên tệp đổi về chữ thường, để cùng một thứ không thành hai thực thể.

```text
alert_id = SHA-256("edr-alert-v1" \n rule_id \n đầu cửa sổ gộp (mili giây) \n thực thể)
```

Thực thể đứng cuối vì nó là phần duy nhất có thể chứa ký tự xuống dòng. Cảnh báo tình trạng về một luật dùng `tình huống \n ID luật` ở chỗ thực thể trong công thức, để "đã bỏ qua dữ liệu" và "chưa phủ hết" của cùng một luật là hai cảnh báo có tiêu đề riêng; bản tin vẫn ghi thực thể là ID luật (**đã chốt**, người dùng, 24/12/2026). **Cửa sổ gộp** mặc định 24 giờ, tính từ **03:00 giờ Việt Nam** (20:00 UTC hôm trước), theo giờ phát sinh của chính sự kiện. Một lần ghi ôm nhiều cửa sổ (lát quét bù dài tới 6 giờ) vì vậy sinh một cảnh báo cho mỗi luật, thực thể và cửa sổ (**Đã chốt**, người dùng, 24/12/2026). Cuộc tấn công kéo dài qua ranh giới này thành hai cảnh báo, nên ranh giới đặt vào giờ ít việc, không phải giờ vào ca.

```text
gốc        = 1970-01-01 20:00 UTC          giờ trong ngày lấy từ EDR_DETECTION_ENGINE_GROUP_START
đầu cửa sổ = gốc + floor((giờ phát sinh − gốc) / group_seconds) × group_seconds

02:59 ngày 21/12 giờ Việt Nam  ──►  cửa sổ bắt đầu 03:00 ngày 20/12
03:00 ngày 21/12 giờ Việt Nam  ──►  cửa sổ bắt đầu 03:00 ngày 21/12, cảnh báo mới
```

Đầu cửa sổ nằm trong `alert_id`. Đổi cấu hình này khi hệ thống đang chạy thì cảnh báo đang gộp dở tách thành hai một lần, không mất kết quả nào.

**Cooldown** mặc định 5 phút. Bản tin đầu tiên của một cảnh báo gửi ngay. Kết quả tới sau được cộng vào `alert_group` và chờ tới `last_sent_at + cooldown`, nhưng không bao giờ xa hơn hiện tại cộng cooldown. Giờ đã hẹn thì giữ nguyên khi có thêm kết quả, trừ khi nó xa hơn mức đó: tính lại mỗi lần cộng thì khi đồng hồ PostgreSQL vừa lùi, cuộc tấn công có kết quả mỗi giây đẩy giờ gửi đi mãi và không bản tin nào ra. Một goroutine gửi các cảnh báo tới giờ mỗi giây; giờ gửi xa hơn mức đó nghĩa là đồng hồ PostgreSQL vừa lùi, nên cũng coi như tới giờ. Ràng buộc trong bảng bắt phần chờ nào cũng phải có giờ gửi, nên không thể bị quên, kể cả khi luật bị tạm dừng hoặc xoá.

Cảnh báo đã chạm trần 1.000 kết quả (mục 4.2) thì không cộng thêm nữa, nhưng tấn công còn tiếp diễn thì mỗi cooldown vẫn có một bản tin với `count = 0`, giờ cuối mới và các bản cài vừa bị chạm tới. Thiếu bản tin này, SOC sẽ tưởng cuộc tấn công đã dừng từ lúc chạm trần.

Bản tin mang tối đa 20 sự kiện làm bằng chứng: mỗi bản cài một sự kiện trước, sớm nhất trước, còn chỗ mới lấy thêm. Lấy theo thứ tự tới thì một Máy ồn chiếm hết chỗ và người phụ trách Máy khác không có sự kiện nào để mở.

Mỗi sự kiện một cảnh báo (`group_by = 'event'`) thì thực thể là `event_id`.

Bản tin phải ghi tên trường của thực thể, kể cả khi luật không khai trường nào:

| Thực thể | `edr.entity.fields` |
| --- | --- |
| Luật khai `entity_fields`, luật đếm | Đúng các trường đã khai, hoặc trường sau `by` |
| Mặc định (`entity_fields` rỗng) | `edr.agent_id` |
| Mỗi sự kiện một cảnh báo | `edr.event_id` |
| Tình trạng phát hiện, về một luật (mục 8.3) | `edr.rule_id` |
| Tình trạng phát hiện, `horizon`, `clock`, `holds` (mục 8.3) | `edr.check` |

### 8.2 Bản tin trên topic `alert`

Key Kafka là `alert_id` dạng hex. Header `edr-type: ocsf-2004` và `edr-version: 1`, cùng cách đặt tên với `agent.status`. Agent Management và Identity & Access chuyển sang cùng khuôn này; bản tin Phase 1 không có header thì bên nhận đọc theo khuôn cũ ([06.19 mục 3.2](19-alert-management.md)). Hợp đồng nằm ở `internal/contract/alertcontract`. Giới hạn độ dài và số phần tử của từng trường, và cách cắt khi vượt, ở [06.19 mục 3.1](19-alert-management.md).

```json
{
  "class_uid": 2004, "category_uid": 2, "type_uid": 200401,
  "activity_id": 1, "is_alert": true, "severity_id": 4, "risk_score": 60,
  "time": 1797757622000, "start_time": 1797757200000, "end_time": 1797757470000,
  "count": 11,
  "finding_info": {
    "uid": "5f0c…",
    "title": "IP đăng nhập sai quá 10 lần",
    "desc": "Một địa chỉ IP dò mật khẩu trên một hoặc nhiều Máy.",
    "analytic": {"uid": "0190f3c2-…", "name": "IP đăng nhập sai quá 10 lần", "type_id": 1, "version": "3"},
    "attacks": [{"technique": {"uid": "T1110"}}],
    "related_events": [{"uid": "017f60fb…"}]
  },
  "observables": [{"name": "src_endpoint.ip", "type_id": 2, "value": "192.0.2.10"}],
  "metadata": {"uid": "9b1d…", "version": "1.4.0", "product": {"name": "EDR Server", "vendor_name": "EDR Server"}},
  "edr": {
    "source": "rule",
    "entity": {"fields": ["src_endpoint.ip"], "value": "192.0.2.10"},
    "partial": false,
    "agents": [{"agent_id": "…", "group_id": "…", "hostname": "KT-05", "last_seen": 1797757470000}],
    "evidence": [{"event_id": "017f60fb…", "agent_id": "…", "group_id": "…", "time": 1797757200000, "expires_at": 1798362000000}]
  }
}
```

| Trường | Nghĩa |
| --- | --- |
| `metadata.uid` | ID của **bản tin** (`occurrence_id`). Bên nhận bỏ bản tin có ID đã thấy. |
| `finding_info.uid` | ID của **cảnh báo** (`alert_id`). Nhiều bản tin của một cảnh báo có chung giá trị này. |
| `activity_id` | 1 ở bản tin đầu, 2 ở các bản tin sau. `type_uid` đổi theo. |
| `count` | Số sự kiện **mới** của bản tin này. Bên nhận cộng dồn. Bằng 0 khi chỉ báo cuộc tấn công còn tiếp diễn; khi đó `start_time` bằng `end_time`. |
| `start_time`, `end_time` | Giờ phát sinh nhỏ nhất và lớn nhất của phần mới. Bên nhận lấy nhỏ nhất và lớn nhất. |
| `edr.source` | Nơi phát hiện: `rule`, `ioc`, `endpoint` hoặc `system`. Luật của SOC và của gói luật có ký đều là `rule`. |
| `edr.agents` | Mọi bản cài có kết quả mới, kể cả kết quả vượt trần, kèm nhóm và tên Máy lúc nhận. Bên nhận dùng để phân quyền và lọc theo Máy. |
| `observables` | Tối đa 50 đối tượng của phần mới: IP, tài khoản, tệp, SHA-256. Dùng để tìm và gửi SIEM. |
| `edr.evidence` | Tối đa 20 sự kiện mẫu, kèm hạn lưu; mỗi bản cài một sự kiện trước. Danh sách đủ lấy qua `ListMatches`. |
| `edr.partial` | Cảnh báo đã chạm trần, hoặc có lát đọc gọn. Đã là `true` thì giữ `true`. Console hiện "từ N lần trở lên". |

Các phép cộng, nhỏ nhất, lớn nhất và "đã từng `true`" không phụ thuộc thứ tự, nên bản tin tới sai thứ tự vẫn cho cùng kết quả. Bản tin không chứa dòng lệnh hay nội dung sự kiện, vì topic `alert` còn đi tới SIEM bên ngoài.

### 8.3 Cảnh báo hệ thống

Luật "Tình trạng phát hiện" không quét kho và luôn bật. Nó tạo cảnh báo khi:

| Tình huống | Thực thể |
| --- | --- |
| Một luật lỗi tới mức phải bỏ lát | Luật đó |
| Một luật phải đọc gọn, hoặc chạm trần 50.000 hay 100.000 kết quả trong ngày ("chưa phủ hết") | Luật đó |
| Mốc của luật đang chạy chậm hơn giờ kho quá một chu kỳ của nó cộng 60 giây | `horizon` |
| Đồng hồ kho bị chỉnh lùi (mục 6.4) | `clock` |
| Không lấy được phạm vi bị chặn quá 5 phút | `holds` |
| Có dữ liệu hết hạn trước khi được quét | Luật đó |

Ai được xem cảnh báo đều thấy các cảnh báo này, kể cả tài khoản bị giới hạn nhóm Máy, vì chúng không mang dữ liệu của Máy nào; tài khoản bị giới hạn không đổi được trạng thái ([06.19 mục 6.1](19-alert-management.md); **đã chốt**, người dùng, 24/12/2026).

Các cảnh báo này đi qua `alert_group` và outbox như mọi cảnh báo khác, nên có sẵn gộp và cooldown. Cooldown của luật này là 1 giờ. PostgreSQL dừng thì không gửi được; trường hợp đó chỉ thấy qua health check và metric.

**Cách làm** (**đã chốt**, người dùng, 24/12/2026):

- Sự cố của một luật được ghi trong cùng giao dịch với việc gây ra nó (bỏ lát, ghi khoảng trống, dời mốc), nên không có khoảng trống nào thiếu cảnh báo do dừng giữa chừng. Dòng cảnh báo tình trạng khoá sau cùng và theo `alert_id` tăng dần để không khoá chéo.
- Cooldown ở đây bỏ hẳn lần thấy sau: trong một giờ không có bản tin nào, hết giờ mà sự cố còn thì lần thấy kế tiếp mới gửi. Khác cảnh báo do luật (mục 8.1), nơi kết quả được cộng dồn và gửi muộn. Nhờ vậy sự cố đã hết thì không có bản tin nào nữa. Mỗi bản tin có `count = 1`, nên số lần của cảnh báo là số bản tin đã gửi.
- **Bỏ lát:** luật lỗi 10 lần liên tiếp và lát bị ghi thành khoảng trống `failed`. Quét bù và chạy thử không bỏ lát của luật đang chạy nên không tính.
- **Chưa phủ hết:** lát đọc gọn; lát ghi khoảng trống `overflow` vì trần cuối của ngày (mỗi lát một lần thấy, tới hết ngày); hoặc luật đang Bật có kết quả mới khi đã chạm trần thứ nhất của ngày. Luật chạy thử chỉ tính hai trường hợp đầu.
- **Mất dữ liệu:** lát có phần đã quá hạn lưu trước khi được xét, hoặc lượt dọn chuyển khoảng chờ quyết sang `lost` hay ghi phần quá hạn của đoạn chưa quét, kể cả khoảng của luật đang tạm dừng. Đoạn người dùng xin quét lại (`manual`) đã được xét một lần, và đoạn `released` thường bắt đầu trước hạn lưu từ đầu, nên cả hai không tính.
- **Chậm:** `giờ kho − mốc > chu kỳ + 60 giây` với một luật đang chạy và chưa xoá, xét ở vòng canh mỗi giây và ở lượt quét có mốc đã cũ hơn 60 giây (để thấy trước khi đọc bù dời mốc đi). Nhịp vừa đưa mốc về trước thì không xét. Luật tạm dừng không tính.
- **Đồng hồ kho lùi:** có mốc được đưa về trước theo mục 6.4, ở bất cứ đường nào phát hiện ra: lượt quét, vòng canh hay lúc bật luật.
- **Phạm vi chặn:** mọi lần hỏi `GetUplinkHolds` đều lỗi liền trong 5 phút. Khi không làn nào hỏi thì vòng canh riêng tự hỏi sau 30 giây im lặng. Số phút nằm trong bộ nhớ, nên khởi động lại thì đo lại từ đầu.

Bản thân luật này không quét kho, không ghi sổ khớp và không chịu trần ngày, nên không tự sinh sự cố cho chính nó.

## 9. Module Go

```text
cmd/edr-detection-engine/        khởi động, đọc cấu hình, tắt êm
internal/detectionengine/        vòng chạy, RPC, gửi outbox, dọn dẹp
internal/detectionengine/ledger/ mọi SQL trên scan_task, rule_match, alert_group, alert_outbox
internal/eventread/              đọc kho theo 06.4 mục 5, dùng chung với Event Search (đã có phần của Event Search)
internal/pipe/                   phân tích và dịch pipe, dùng chung với Event Search
internal/contract/alertcontract/ bản tin topic alert, dùng chung với Alert Management
```

Hai module dùng chung cần một dòng cho phép trong `depguard` của Event Search và Detection engine, và một đoạn bổ sung ADR 0001: `internal/eventread` và `internal/pipe` là thư viện chỉ đọc, không phải container. Chép quy tắc đọc sang hai nơi thì sửa một bên sẽ quên bên kia, và lỗi loại đó làm lộ dữ liệu đang bị chặn.

**`eventread`** giấu bốn bước của hợp đồng đọc, việc chọn lần ghi đầu và cách giới hạn chỗ tìm. Bên gọi không tự viết SQL lên `events`.

```go
// NewStore giữ địa chỉ kho và tài khoản chỉ đọc của container; chưa mở kết nối. client
// chứa cấu hình TLS và không được đi theo chuyển hướng.
func NewStore(endpoint url.URL, user, password string, client *http.Client, skew time.Duration) *Store

// NewHolds dựng phạm vi bị chặn từ phản hồi GetUplinkHolds lấy lúc takenAt.
// Lỗi khi phản hồi thiếu dấu hoàn tất, có khoảng sai khuôn hoặc quá 1.024 khoảng:
// đọc kho với phạm vi thiếu sẽ lộ dữ liệu lẽ ra phải ẩn.
func NewHolds(resp *am.GetUplinkHoldsResponse, takenAt time.Time) (Holds, error)

// Open mở một lượt đọc với giờ now và phạm vi holds cố định cho mọi truy vấn của lượt.
// scope là nhóm được xem; Detection engine đọc mọi nhóm. Lỗi khi holds lấy quá 30 giây
// trước hoặc nằm sau now, để bên gọi không giữ lại phạm vi cũ.
func Open(store *Store, holds Holds, scope Scope, now time.Time) (*View, error)

// Page, ByID và LastIngest phục vụ Event Search (06.23 mục 3). Cursor rỗng là hết trang;
// ByID trả ErrNotFound khi không đọc được; LastIngest trả giờ rỗng khi chưa có sự kiện.
// Kho dừng truy vấn vì quá hạn thì cả ba trả ErrQueryTimeout.
func (v *View) Page(ctx context.Context, f Filter, after Cursor, limit int) ([]Event, Cursor, error)
func (v *View) ByID(ctx context.Context, id string) (Event, error)
func (v *View) LastIngest(ctx context.Context, agent uuid.UUID) (time.Time, error)

// Slice là một lát đọc theo giờ ghi kho, gồm From và không gồm To.
type Slice struct {
	From, To time.Time
	Until    time.Time // Cận ngữ cảnh của luật đếm. Bằng To, trừ khoảng trống có context_to: đặt bằng To ở đó thì bỏ sót (mục 4.6).
	Since    time.Time // Luật đếm coi phần từ Since tới From là đã quét, nên không trả lại.
	Only     Holds     // Khác rỗng: chỉ dòng thuộc các khoảng vừa gỡ chặn được coi là mới.
	Compact  bool      // Đọc gọn (mục 4.2): không hết bộ nhớ, nhưng kết quả có thể thiếu.
}

// Scan chạy một lô chương trình trên slice. limit là M của mục 4.2. Kết quả gồm các sự
// kiện khớp và danh sách chương trình vượt M; chương trình vượt M không có kết quả nào.
// ErrTooHeavy khi quá thời gian, bộ nhớ hoặc 4 MiB phản hồi, *ProgramError khi câu truy
// vấn hỏng, lỗi khác là lỗi hạ tầng.
func (v *View) Scan(ctx context.Context, programs []pipe.Program, slice Slice, limit int) (Result, error)

// Horizon trả mốc đọc an toàn, giờ hiện tại của kho, thời hạn lưu ngắn nhất và dài nhất (mục 4.3).
func (s *Store) Horizon(ctx context.Context) (Horizon, error)
```

**`ledger`** giữ mọi bất biến của mục 6 và 7. Vòng chạy không thấy SQL, thẻ hay thứ tự khoá.

```go
// Claim nhận một lô việc đến hạn của làn: luật lọc, luật đếm, quét bù hoặc chạy thử.
// Trả nil khi không có việc. Lot.Rules mang văn bản truy vấn của phiên bản lúc nhận.
func (l *Ledger) Claim(ctx context.Context, lane Lane) (*Lot, error)

// Slice trả lát kế tiếp của lô theo mốc an toàn h (mục 4.2). Lát rỗng: bỏ qua việc đọc
// kho nhưng vẫn gọi Commit để trả việc. ErrStoreClockBack khi h nhỏ hơn mốc cao nhất
// của mọi luật lúc Claim: gọi Rewind (mục 6.4).
func (l *Lot) Slice(h eventread.Horizon) (eventread.Slice, error)

// SyncHolds so phạm vi vừa lấy với bản đã lưu, ghi khoảng trống cho phần vừa gỡ
// (mục 4.6) và trả phạm vi kèm số thứ tự để dùng ở Commit. fetch gọi GetUplinkHolds và
// phải có hạn chờ riêng: thấy phạm vi đổi thì nó được gọi lần hai khi đang giữ khoá.
func (l *Ledger) SyncHolds(ctx context.Context, fetch FetchHolds) (eventread.Holds, HoldSeq, error)

// Commit ghi kết quả đọc slice của lô và dời mốc tới slice.To, trong một giao dịch (mục 6.2).
// Tự áp các trần, và ghi khoảng trống overflow khi slice là lát đọc gọn. Phần của luật vừa
// bị sửa, mất thẻ hoặc vượt M thì bỏ và giữ mốc. ErrHoldsChanged khi phạm vi đã đổi.
func (l *Ledger) Commit(ctx context.Context, lot *Lot, seq HoldSeq, slice eventread.Slice, res eventread.Result) error

// Fail ghi một lượt lỗi và tự quyết bước kế tiếp: giảm nửa lát, tách lô, thử lại, hay
// ghi khoảng trống rồi đi tiếp (mục 6.3). Gọi cho mọi lỗi sau Claim, trừ ErrStoreClockBack.
func (l *Ledger) Fail(ctx context.Context, lot *Lot, slice eventread.Slice, cause error) error

// Transient cho biết lỗi là của hạ tầng, để vòng chạy chờ một lúc rồi mới nhận việc tiếp.
func Transient(cause error) bool

// Rewind đưa mốc của mọi luật về trước khi lô này thấy đồng hồ kho bị chỉnh lùi (mục 6.4).
func (l *Ledger) Rewind(ctx context.Context, lot *Lot, horizon time.Time) error

// RewindIfBehind so mốc an toàn với mốc cao nhất của mọi luật và lùi mốc như Rewind,
// cho vòng canh đồng hồ: lúc đó không lô nào được nhận. Trả mốc an toàn đã đọc và true
// khi có mốc được lùi.
func (l *Ledger) RewindIfBehind(ctx context.Context, horizon func(context.Context) (eventread.Horizon, error)) (time.Time, bool, error)

// SetMode đổi chế độ luật cùng kiểm toán trong một giao dịch (mục 3.2): kiểm change_seq,
// bước đổi, truy vấn (runnable), trần số luật và xác nhận bật luật chưa thử; tạo, dừng
// hay chạy lại việc quét. Trả true khi phải lùi mốc vì đồng hồ kho.
func (l *Ledger) SetMode(ctx context.Context, rec *audit.Recorder, by Author, change ModeChange,
	runnable func(Rule) error, horizon func(context.Context) (eventread.Horizon, error)) (RuleStatus, bool, error)

// StartPreview tạo lượt chạy thử của một phiên bản trên req.Range sự kiện đã lưu (mục 3.2),
// cùng kiểm toán trong một giao dịch. Trả ID lượt.
func (l *Ledger) StartPreview(ctx context.Context, rec *audit.Recorder, by Author, req PreviewRequest,
	runnable func(Rule) error, horizon func(context.Context) (eventread.Horizon, error)) (uuid.UUID, error)

// CancelPreview huỷ một lượt chạy thử đang chạy. Trả ID luật của lượt.
func (l *Ledger) CancelPreview(ctx context.Context, rec *audit.Recorder, by Author, scan uuid.UUID) (uuid.UUID, error)

// Scans trả lượt chạy thử và khoảng trống của một luật, hoặc của mọi luật. PreviewMatches
// trả vài kết quả mẫu của một lượt, chỉ gồm dòng thuộc phạm vi nhóm viewer.
func (l *Ledger) Scans(ctx context.Context, rule uuid.NullUUID) ([]Scan, error)
func (l *Ledger) PreviewMatches(ctx context.Context, scan uuid.UUID, viewer eventread.Scope, limit int) ([]Match, error)

// FlushDue chuyển các cảnh báo hết cooldown sang outbox. Trả số cảnh báo đã chuyển; lỗi có
// thể đi cùng số khác 0 khi vài bản tin không mã hoá được, và phần chờ của chúng còn nguyên.
func (l *Ledger) FlushDue(ctx context.Context) (int, error)

// Publish gửi tối đa 20 bản tin cũ nhất của outbox và chỉ đánh dấu bản được Redpanda xác
// nhận. Trả số bản đã xác nhận, có thể đi cùng lỗi của các bản sẽ thử lại. Bản tin mà
// Redpanda không bao giờ nhận được thì báo qua reject rồi bỏ qua tới khi khởi động lại.
// Nhiều bản gọi cùng lúc được: mỗi bản khoá phần của mình.
func (l *Ledger) Publish(ctx context.Context, produce Produce, reject func(Rejected)) (int, error)

// Backlog trả luật chậm nhất, số khoảng trống theo lý do và trạng thái, số bản tin chờ gửi
// và tuổi của bản cũ nhất, cho số đo ở mục 12.
func (l *Ledger) Backlog(ctx context.Context) (Backlog, error)

// Seed tạo luật mẫu r từ mốc from kèm dòng kiểm toán, trong một giao dịch. Trả false khi
// luật đã có.
func (l *Ledger) Seed(ctx context.Context, r SampleRule, from time.Time, rec *audit.Recorder) (bool, error)

// Collectors trả bộ đếm kết quả khớp và bộ đếm lỗi của luật: chỉ giao dịch ghi mới biết
// kết quả nào thật sự mới.
func (l *Ledger) Collectors() []prometheus.Collector

// FaultCode trả mã lỗi ngắn cho log và nhãn code của số đo, không chứa nội dung sự kiện.
func FaultCode(cause error) string

// Backoff trả thời gian chờ tăng dần có jitter sau failures lần lỗi, không quá limit.
func Backoff(failures int, limit time.Duration) time.Duration
```

**`pipe`** có ba hàm: `Parse(text)` trả cây truy vấn hoặc danh sách lỗi có vị trí; `Compile(query, entityFields, window)` trả `Program`, hoặc lỗi khi trường thực thể không có trong danh mục, hay khi câu không hợp với loại luật (mục 3.3); `Fields()` trả tên mọi trường. Lỗi của `Parse` và `Compile` đều nhận ra được bằng `errors.Is(err, pipe.ErrInvalid)`. `Program.Counting()` trả cửa sổ và ngưỡng; cửa sổ 0 là luật lọc. `Program.Where(bind)` sinh đoạn điều kiện SQL: mỗi giá trị đi qua hàm `bind` của `eventread`, hàm này giữ giá trị làm tham số và trả chỗ đặt `{pN:Kiểu}`, nên không giá trị nào nằm trong câu SQL.

**Bản tin gửi không được.** Lỗi tạm thời (Redpanda dừng, thiếu quyền, sai topic, chính sách của broker) được thử lại mãi, chờ tăng dần tới 30 giây, vì bỏ một bản tin là mất một cảnh báo và người vận hành sửa được lỗi (việc mở 14). Hai lỗi của đúng những byte đã gửi, `MESSAGE_TOO_LARGE` và `INVALID_RECORD`, thì khác: thử lại không giúp gì mà bản tin giữ đầu hàng. Broker nhận hoặc từ chối cả lô ghi vào một partition, nên gặp hai lỗi này thì engine gửi riêng từng bản của lô để biết đúng bản hỏng. Bản đó được ghi một dòng log, đếm ở `edr_detection_outbox_rejected_total` và không được gửi nữa trong tiến trình này. Dòng `alert_outbox` còn nguyên: khởi động lại là thử lại, và `edr_detection_outbox_oldest_seconds` tiếp tục tăng cho tới khi nó đi được. Sửa cấu hình broker để nhận được bản tin đó thì cũng phải khởi động lại engine.

Mỗi tiến trình có 2 goroutine cho luật lọc, 1 cho luật đếm, 1 cho quét bù và chạy thử, 1 gửi cooldown, 1 gửi outbox, 1 canh đồng hồ kho (mỗi giây, mục 4.1), 1 dọn dẹp. Goroutine gửi outbox được đánh thức ngay sau mỗi lần ghi, và tự kiểm mỗi giây phòng khi lỡ tín hiệu. Tất cả dừng theo context của `app.Run`; lượt đang đọc bị huỷ thì mốc giữ nguyên.

Đã có đủ các goroutine đó. Quét bù và chạy thử dùng chung một goroutine, lần lượt nhận mỗi làn một việc nên bên này không chặn bên kia, và mỗi tiến trình vẫn đọc kho nhiều nhất 4 câu cùng lúc (**đã chốt**, người dùng, 24/12/2026). Làn luật đếm nhận mỗi lượt một luật, và `Scan` từ chối lô trộn luật đếm với luật khác, vì mỗi luật đếm đọc ngữ cảnh theo thực thể của riêng nó. Goroutine luật lọc và luật đếm hết việc thì hỏi lại sau 200 ms. Cả lượt có hạn 90 giây, cộng tối đa 10 giây để trả việc khi lỗi, nên luôn xong trước khi hết 2 phút giữ việc.

## 10. Hợp đồng gRPC, quyền và kiểm toán

API Gateway gọi Detection engine qua mTLS nội bộ. Hợp đồng đang chạy, chép từ `proto/edr/internal/detectionengine/v1/detection_engine.proto`. `make proto-sync` so khối này với tệp đó.

```proto
// Hợp đồng nội bộ API Gateway ↔ Detection engine (06.16 mục 10). API Gateway
// đã kiểm phiên và quyền qua Identity & Access rồi gọi qua mTLS nội bộ. Lỗi
// trả kèm ErrorInfo domain "detection-engine.edr" và các reason ở
// internal/contract/detectionenginecontract.
//
// Tệp này có phần đọc của trang Luật, phần tạo, sửa luật, phần đổi chế độ, phần
// chạy thử trên dữ liệu cũ, và phần quyết khoảng trống cùng quét lại. RPC xoá luật
// thêm sau, theo đúng tên và số trường đã ghi ở 06.16 mục 10.
syntax = "proto3";

package edr.internal.detectionengine.v1;

import "google/protobuf/timestamp.proto";
import "edr/internal/agentmanagement/v1/agent_administration.proto";

// Luật chạy trên mọi nhóm máy, nên danh sách luật không lọc theo phạm vi nhóm
// của actor.
service DetectionEngineService {
  // ListRules trả các luật chưa xoá kèm tình trạng chạy, cho trang Luật. page_size 0
  // trả mọi luật, sắp theo tên; page_size 1 đến 100 trả một trang, sắp luật lỗi trước,
  // rồi luật chậm, rồi theo tên (06.16 mục 24.2). Lỗi: PERMISSION_DENIED khi actor
  // thiếu hoặc sai; INVALID_ARGUMENT khi page_size quá 100, page_token không phải do
  // next_page_token trả, hoặc name_contains quá 200 ký tự; UNAVAILABLE khi PostgreSQL
  // không trả lời.
  rpc ListRules(ListRulesRequest) returns (ListRulesResponse);
  // GetRule trả một luật với mọi phiên bản. Lỗi như ListRules, thêm
  // INVALID_ARGUMENT khi rule_id không phải UUID và NOT_FOUND (RULE_NOT_FOUND)
  // khi không có hoặc đã xoá.
  rpc GetRule(GetRuleRequest) returns (GetRuleResponse);
  // CreateRule tạo luật SOC ở chế độ Nháp với phiên bản 1. Chỉ Administrator và
  // SOC Analyst. Lỗi: PERMISSION_DENIED khi actor không được ghi; INVALID_ARGUMENT
  // (QUERY_INVALID kèm một detail QueryProblem cho mỗi chỗ sai, hoặc
  // CONTENT_INVALID kèm BadRequest nêu trường ngoài miền); UNAVAILABLE khi không
  // ghi được luật hoặc kiểm toán, khi đó không có gì được lưu.
  rpc CreateRule(CreateRuleRequest) returns (CreateRuleResponse);
  // AddRuleVersion thêm phiên bản cho luật SOC và dùng ngay, giữ chế độ. Lỗi như
  // CreateRule, thêm NOT_FOUND (RULE_NOT_FOUND); PERMISSION_DENIED
  // (RULE_NOT_EDITABLE) khi luật không phải của SOC; ABORTED (RULE_CHANGED) khi
  // người khác vừa sửa; FAILED_PRECONDITION (các reason RULE_LIMIT_*) khi bản sửa
  // đổi loại hay chu kỳ của luật đang chạy làm vượt trần số luật.
  rpc AddRuleVersion(AddRuleVersionRequest) returns (AddRuleVersionResponse);
  // CheckQuery kiểm một nội dung đang soạn, không lưu gì. Lỗi: PERMISSION_DENIED
  // khi actor không được ghi. Truy vấn sai không phải lỗi gRPC: chỗ sai nằm trong
  // problems.
  rpc CheckQuery(CheckQueryRequest) returns (CheckQueryResponse);
  // SetRuleMode đổi chế độ, dùng được cho luật mọi nguồn. Chỉ Administrator và
  // SOC Analyst. Các bước được làm: Nháp sang Chạy thử hoặc Bật; Chạy thử và Bật
  // đổi qua lại; hai chế độ đó sang Tạm dừng; Tạm dừng sang Chạy thử hoặc Bật.
  // Lỗi: PERMISSION_DENIED khi actor không được ghi; INVALID_ARGUMENT khi rule_id
  // không phải UUID hoặc mode không phải Chạy thử, Bật hay Tạm dừng; NOT_FOUND
  // (RULE_NOT_FOUND); ABORTED (RULE_CHANGED) khi người khác vừa đổi;
  // FAILED_PRECONDITION khi bước đổi không được làm (RULE_MODE_NOT_ALLOWED), truy
  // vấn không dịch được (RULE_NOT_RUNNABLE), vượt trần số luật đang chạy
  // (RULE_LIMIT_FILTER, RULE_LIMIT_COUNTING, RULE_LIMIT_FREQUENT_COUNTING), hoặc
  // bật luật chưa từng chạy thử mà thiếu confirm_untrialled (RULE_NOT_TRIALLED);
  // UNAVAILABLE khi không đọc được mốc an toàn của kho, hoặc không ghi được luật
  // hay kiểm toán. Lỗi nào thì chế độ cũng giữ nguyên.
  rpc SetRuleMode(SetRuleModeRequest) returns (SetRuleModeResponse);
  // StartPreview chạy thử một phiên bản trên dữ liệu cũ. Trả ngay; xem tiến độ
  // bằng ListScans. Luật ở chế độ nào cũng chạy thử được. Chỉ Administrator và SOC
  // Analyst. Lỗi: PERMISSION_DENIED khi actor không được ghi; INVALID_ARGUMENT khi
  // rule_id không phải UUID hoặc days ngoài 1 đến 7; NOT_FOUND (RULE_NOT_FOUND)
  // khi không có luật hoặc phiên bản đó; FAILED_PRECONDITION (RULE_NOT_RUNNABLE)
  // khi phiên bản không quét kho hoặc truy vấn không dịch được; RESOURCE_EXHAUSTED
  // (PREVIEW_RUNNING) khi luật đang có lượt chạy thử; UNAVAILABLE khi không đọc
  // được mốc an toàn của kho, hoặc không ghi được lượt thử hay kiểm toán.
  rpc StartPreview(StartPreviewRequest) returns (StartPreviewResponse);
  // ListScans trả khoảng trống phát hiện và lượt chạy thử. Lỗi như ListRules, thêm
  // INVALID_ARGUMENT khi rule_id không rỗng mà không phải UUID.
  rpc ListScans(ListScansRequest) returns (ListScansResponse);
  // ListMatches trả kết quả khớp theo luật, theo cảnh báo hoặc theo sự kiện. Chỉ
  // có ID và giờ; nội dung sự kiện lấy ở Event Search. Chỉ trả dòng thuộc phạm vi
  // nhóm của actor. Bản này mới nhận scan_id, chưa phân trang. Lỗi như ListRules,
  // thêm INVALID_ARGUMENT khi scan_id không phải UUID, limit quá 200 hoặc có
  // cursor; NOT_FOUND (SCAN_NOT_FOUND) khi không có lượt chạy thử đó;
  // UNIMPLEMENTED với ba cách lọc còn lại.
  rpc ListMatches(ListMatchesRequest) returns (ListMatchesResponse);
  // Đã chốt (người dùng, 24/12/2026). CancelPreview huỷ một lượt chạy thử đang
  // chạy. Chỉ Administrator và SOC Analyst. Lỗi: PERMISSION_DENIED khi actor không
  // được ghi; INVALID_ARGUMENT khi scan_id không phải UUID; NOT_FOUND
  // (SCAN_NOT_FOUND); FAILED_PRECONDITION (PREVIEW_NOT_RUNNING) khi lượt đã xong
  // hoặc đã huỷ; UNAVAILABLE khi không ghi được.
  rpc CancelPreview(CancelPreviewRequest) returns (CancelPreviewResponse);
  // ResolveGap quyết một khoảng trống đang chờ: quét bù hoặc bỏ qua. Chỉ
  // Administrator và SOC Analyst. Lỗi: PERMISSION_DENIED khi actor không được ghi;
  // INVALID_ARGUMENT khi scan_id không phải UUID, note quá 500 ký tự, hoặc bỏ qua
  // mà thiếu lý do (GAP_NOTE_REQUIRED); NOT_FOUND (GAP_NOT_FOUND) khi không có
  // khoảng trống đó; FAILED_PRECONDITION (GAP_NOT_WAITING) khi khoảng trống không
  // còn chờ quyết; UNAVAILABLE khi không ghi được khoảng trống hay kiểm toán.
  rpc ResolveGap(ResolveGapRequest) returns (ResolveGapResponse);
  // StartRescan quét lại một đoạn đã qua bằng phiên bản đang chạy, ví dụ sau khi
  // đồng hồ kho nhảy. Sự kiện đã khớp không báo lại. Chỉ Administrator và SOC
  // Analyst. Lỗi: PERMISSION_DENIED khi actor không được ghi; INVALID_ARGUMENT khi
  // rule_id không phải UUID, hoặc đoạn không dùng được (RESCAN_RANGE_INVALID: rỗng,
  // cuối đoạn sau mốc hiện tại của luật, hoặc đầu đoạn cũ hơn thời hạn lưu dài
  // nhất); NOT_FOUND (RULE_NOT_FOUND); FAILED_PRECONDITION (RULE_NOT_RUNNING) khi
  // luật đang Nháp hoặc tạm dừng; UNAVAILABLE khi không đọc được mốc an toàn của
  // kho, hoặc không ghi được.
  rpc StartRescan(StartRescanRequest) returns (StartRescanResponse);
  // ImportIocList kiểm (dry_run) hoặc nhập một tệp CSV hay STIX 2.1 thành nội dung mới
  // của một danh sách IoC (06.17 mục 3, 7, 19). Chỉ Administrator và SOC Analyst. Tệp sai
  // không phải lỗi gRPC: phản hồi mang danh sách lỗi và committed = false. Lỗi:
  // PERMISSION_DENIED khi actor không được ghi; INVALID_ARGUMENT khi thiếu tên
  // danh sách, tên hay revision sai khuôn, format lạ; RESOURCE_EXHAUSTED (IOC_IMPORT_BUSY)
  // khi bản này đang đọc một tệp STIX khác; ABORTED (IOC_LIST_CHANGED) khi người khác vừa
  // nhập; FAILED_PRECONDITION (IOC_LIMIT) khi quá trần IoC đang hiệu lực; UNAVAILABLE
  // (IOC_NOT_READY) khi chưa có luật Đối chiếu IoC, hoặc không ghi được. Lỗi nào thì danh
  // sách cũ còn nguyên.
  rpc ImportIocList(ImportIocListRequest) returns (ImportIocListResponse);
  // ListIocLists trả mọi danh sách kèm số giá trị theo tình trạng. Lỗi như
  // ListRules.
  rpc ListIocLists(ListIocListsRequest) returns (ListIocListsResponse);
  // ListIocEntries trả một trang IoC theo (value, list_id). Lỗi như ListRules, thêm
  // INVALID_ARGUMENT khi bộ lọc hay cursor sai khuôn, limit quá 200.
  rpc ListIocEntries(ListIocEntriesRequest) returns (ListIocEntriesResponse);
  // RevokeIoc thu hồi một giá trị. list_id là danh sách của một nguồn thì chỉ thu hồi ở
  // danh sách đó; list_id rỗng hay là danh sách nhập từ tệp thì thu hồi ở mọi danh sách
  // đang có giá trị (06.17 mục 3.4, 23). Danh sách tệp: tới lần nhập kế tiếp có lại giá
  // trị. Danh sách nguồn: tới khi nguồn phát hành phiên bản mới hơn. Chỉ Administrator và
  // SOC Analyst. Lỗi: PERMISSION_DENIED khi actor không được ghi; INVALID_ARGUMENT khi
  // value không phải mã băm hay IP, list_id không phải UUID, hoặc thiếu lý do; NOT_FOUND
  // (IOC_LIST_NOT_FOUND) khi không còn danh sách list_id, (IOC_NOT_FOUND) khi trong phạm
  // vi đó không còn giá trị này ở dạng chưa thu hồi; UNAVAILABLE (IOC_NOT_READY) khi chưa
  // có luật Đối chiếu IoC, hoặc không ghi được.
  rpc RevokeIoc(RevokeIocRequest) returns (RevokeIocResponse);
  // ListIocExclusions trả một trang danh sách loại trừ theo value. Lỗi như
  // ListRules, thêm INVALID_ARGUMENT khi cursor sai khuôn hoặc limit quá 200.
  rpc ListIocExclusions(ListIocExclusionsRequest) returns (ListIocExclusionsResponse);
  // AddIocExclusion loại trừ vĩnh viễn một giá trị: không danh sách nào làm nó có
  // hiệu lực được. Chỉ Administrator và SOC Analyst. Lỗi như RevokeIoc, không có
  // NOT_FOUND (giá trị chưa có trong danh sách nào vẫn loại trừ được), thêm
  // ALREADY_EXISTS (IOC_ALREADY_EXCLUDED) và FAILED_PRECONDITION
  // (IOC_EXCLUSION_LIMIT) khi đã đủ số loại trừ.
  rpc AddIocExclusion(AddIocExclusionRequest) returns (AddIocExclusionResponse);
  // RemoveIocExclusion bỏ loại trừ. Giá trị nhờ vậy có hiệu lực lại thì được đối
  // chiếu lùi. Chỉ Administrator và SOC Analyst. Lỗi như RevokeIoc, trừ phần list_id;
  // IOC_NOT_FOUND khi giá trị không nằm trong danh sách loại trừ.
  rpc RemoveIocExclusion(RemoveIocExclusionRequest) returns (RemoveIocExclusionResponse);
  // DeleteIocList xoá cả một danh sách; giá trị còn ở danh sách khác vẫn có hiệu
  // lực. Chỉ Administrator và SOC Analyst. Lỗi: PERMISSION_DENIED khi actor không
  // được ghi; INVALID_ARGUMENT khi list_id không phải UUID hoặc thiếu lý do;
  // NOT_FOUND (IOC_LIST_NOT_FOUND); ABORTED (IOC_LIST_CHANGED) khi người khác vừa
  // nhập lại danh sách này; UNAVAILABLE (IOC_NOT_READY) khi chưa có luật Đối chiếu
  // IoC, hoặc không ghi được.
  rpc DeleteIocList(DeleteIocListRequest) returns (DeleteIocListResponse);
  // ApplySourceIocList nhận cả danh sách IoC của một nguồn tin, do Integration Service giao (06.17 mục 21, Đ38). Luồng
  // gồm một tin header đứng đầu rồi các tin chunk; tổng số giá trị phải đúng header.value_count. Detection engine so với
  // danh sách của nguồn trong một giao dịch, giữ lại khi một nửa giá trị đang đối chiếu sẽ mất, rồi giao việc đối chiếu
  // lùi cho giá trị mới có hiệu lực. Chỉ danh tính mTLS integration-service được gọi. Lỗi: INVALID_ARGUMENT khi header
  // thiếu hay sai, thiếu hay thừa giá trị, hoặc một giá trị sai khuôn (cả lần giao bị từ chối, không ghi gì);
  // FAILED_PRECONDITION (IOC_SOURCE_DELETED) khi nguồn đã bị xoá; ALREADY_EXISTS (IOC_LIST_NAME_TAKEN) khi một danh sách
  // khác đã mang tên nguồn; UNAVAILABLE (IOC_NOT_READY) khi chưa có luật Đối chiếu IoC hoặc không ghi được.
  rpc ApplySourceIocList(stream ApplySourceIocListRequest) returns (ApplySourceIocListResponse);
  // DeleteSourceIocList xoá danh sách của một nguồn và ghi bia mộ, để lần giao đến muộn của nguồn đã xoá bị từ chối.
  // Gọi lại cho nguồn đã xoá trả OK với removed = 0 và không ghi gì. Chỉ danh tính mTLS integration-service được gọi.
  // actor vắng là lượt Integration Service gọi lại (06.22 mục 39.6), kiểm toán ghi là system/integration-service.
  // Lỗi: INVALID_ARGUMENT khi source_id không phải UUID; PERMISSION_DENIED khi có actor mà vai trò không được đổi
  // danh sách IoC hay thiếu địa chỉ; UNAVAILABLE khi không ghi được.
  rpc DeleteSourceIocList(DeleteSourceIocListRequest) returns (DeleteSourceIocListResponse);
}

// Chế độ luật, cùng nghĩa với cột rule.mode.
enum RuleMode {
  RULE_MODE_UNSPECIFIED = 0; // Không hợp lệ khi ghi.
  RULE_MODE_DRAFT = 1; // Nháp: không chạy.
  RULE_MODE_TRIAL = 2; // Chạy thử: ghi kết quả khớp, không tạo cảnh báo.
  RULE_MODE_ALERT = 3; // Bật cảnh báo.
  RULE_MODE_PAUSED = 4; // Tạm dừng, nhớ chế độ trước.
}

// Nội dung một phiên bản luật, tương ứng bảng rule_version.
message RuleContent {
  string query = 1; // Ngôn ngữ pipe, tối đa 8.192 ký tự. Rỗng với luật không quét kho.
  uint32 every_seconds = 2; // 1 là tức thời, từ 5 là theo lịch.
  uint32 window_seconds = 3; // Cửa sổ đếm; 0 với luật lọc.
  bool alert_per_event = 4; // true: mỗi sự kiện một cảnh báo; false: gộp theo thực thể.
  repeated string entity_fields = 5; // Trường tạo nên thực thể; rỗng là bản cài gửi sự kiện.
  uint32 group_seconds = 6; // Độ dài cửa sổ gộp.
  uint32 cooldown_seconds = 7; // Khoảng cách tối thiểu giữa hai bản tin của một cảnh báo.
  uint32 severity_id = 8; // 2 đến 5 theo OCSF; 0 là lấy từ sự kiện.
  uint32 risk_score = 9; // 0 đến 100.
  repeated string attack = 10; // Mã MITRE ATT&CK.
  string name = 11; // Tên luật.
  string description = 12; // Giải thích cho người xử lý cảnh báo.
}

// Một luật và tình trạng chạy của nó.
message Rule {
  string rule_id = 1; // UUID ổn định qua mọi phiên bản.
  string source = 2; // system, vendor hoặc soc.
  RuleMode mode = 3; // Chế độ hiện tại.
  uint32 version = 4; // Phiên bản đang chạy.
  int64 change_seq = 5; // Gửi lại khi sửa, để phát hiện hai người cùng sửa.
  RuleContent content = 6; // Nội dung của phiên bản đang chạy.
  RuleHealth health = 7; // Vắng mặt với luật Nháp và luật không quét kho.
  uint64 matches_today = 8; // Số lần khớp trong ngày phát hiện, theo chế độ hiện tại, không gồm quét bù, chỉ tính nhóm người gọi được xem.
  // Đã chốt (người dùng, 24/12/2026): chế độ trước khi tạm dừng (Chạy thử hoặc
  // Bật), để console biết "Chạy lại" đưa luật về đâu. UNSPECIFIED khi luật không
  // tạm dừng.
  RuleMode resume_mode = 9;
  RulePackageLink package = 10; // Vắng mặt với luật không thuộc gói nào.
}

// Gói mà một luật thuộc về, đọc cho trang Luật (06.16 mục 24.2).
message RulePackageLink {
  string name = 1; // Tên gói.
  string rule_key = 2; // Mã của luật trong gói.
  string version = 3; // Số của bản gói cuối cùng chứa luật.
  bool present = 4; // Bản đang dùng còn chứa luật.
  bool key_removed = 5; // Gói đang dùng nhưng khoá ký đã bị gỡ; luật vẫn chạy.
  // Gói tạm dừng luật và chưa ai đổi từ đó: vì hết chỗ khi present, vì luật không còn trong gói khi không.
  bool paused_by_package = 6;
}

// Tình trạng chạy để console phân biệt chạy tốt, chậm lịch và lỗi.
message RuleHealth {
  google.protobuf.Timestamp last_ok_at = 1; // Lần chạy xong gần nhất; vắng mặt khi chưa chạy lần nào.
  google.protobuf.Timestamp scanned_to = 2; // Đã xét hết sự kiện ghi kho trước giờ này.
  uint32 failures = 3; // Số lần lỗi liên tiếp.
  string last_error = 4; // Mã lỗi, không có nội dung sự kiện.
  uint32 open_gaps = 5; // Số khoảng trống chưa quét xong.
  // Đã chốt (người dùng, 24/12/2026): mốc trễ hơn đồng hồ kho quá một chu kỳ
  // cộng 60 giây (cùng ngưỡng với cảnh báo vận hành ở mục 12). Dịch vụ tính
  // sẵn vì trình duyệt không có đồng hồ kho để tự so. Luôn false khi tạm dừng.
  bool behind = 6;
  // Đã chốt (người dùng, 24/12/2026): tổng số giây giờ ghi kho mà luật chưa xét,
  // gộp các khoảng trống chồng nhau. Không tính quét lại bằng tay (đoạn đó đã xét
  // một lần) và phần đã bỏ qua hay đã mất.
  uint64 unscanned_seconds = 7;
}

// Yêu cầu danh sách luật. Các trường từ 2 trở đi do trang Luật gửi (06.16 mục 24.2); để trống cả là đọc như bản
// API Gateway cũ: mọi luật trong một lượt.
message ListRulesRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  uint32 page_size = 2; // Số luật một trang, 1 đến 100. 0 là mọi luật.
  string page_token = 3; // next_page_token của trang trước; rỗng là trang đầu.
  string package_name = 4; // Chỉ luật của gói này, kể cả gói đã gỡ. Rỗng là không lọc.
  string name_contains = 5; // Đoạn chữ có trong tên luật, không phân biệt hoa thường, tối đa 200 ký tự.
  // Liệt kê cả luật Nháp không còn trong gói. Không xét khi package_name có giá trị hoặc page_size bằng 0: khi đó
  // chúng luôn được liệt kê.
  bool with_dropped_drafts = 6;
}

// Danh sách luật.
message ListRulesResponse {
  repeated Rule rules = 1; // page_size 0: sắp theo tên. Có trang: luật lỗi, luật chậm, rồi theo tên.
  string next_page_token = 2; // Rỗng ở trang cuối.
  uint32 total = 3; // Số luật của cả bộ lọc, qua mọi trang.
  uint32 failing = 4; // Số luật đang lỗi trong đó; luật tạm dừng không tính.
  uint32 behind = 5; // Số luật đang chậm trong đó; luật đã tính là lỗi không tính thêm.
  repeated string package_names = 6; // Mọi tên gói đang có luật, kể cả gói đã gỡ, để chọn bộ lọc.
  uint32 dropped_drafts = 7; // Số luật Nháp không còn trong gói đang không được liệt kê.
}

// Yêu cầu chi tiết một luật.
message GetRuleRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string rule_id = 2; // Luật cần xem.
}

// Chi tiết một luật.
message GetRuleResponse {
  Rule rule = 1; // Trạng thái hiện tại.
  repeated RuleVersion versions = 2; // Mới nhất trước.
}

// Một phiên bản trong lịch sử.
message RuleVersion {
  uint32 version = 1; // Tăng từ 1.
  RuleContent content = 2; // Không đổi sau khi tạo.
  string created_by = 3; // user_id, hoặc system.
  google.protobuf.Timestamp created_at = 4; // Giờ tạo.
  string package_version = 5; // Bản gói đem phiên bản này tới; rỗng với luật không thuộc gói.
}

// Tạo luật SOC.
message CreateRuleRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người tạo, ghi vào kiểm toán.
  RuleContent content = 2; // Nội dung phiên bản 1.
}

// Kết quả tạo luật.
message CreateRuleResponse {
  Rule rule = 1; // Luật vừa tạo.
}

// Thêm phiên bản cho luật SOC.
message AddRuleVersionRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người sửa, ghi vào kiểm toán.
  string rule_id = 2; // Luật SOC.
  int64 expected_change_seq = 3; // Giá trị người sửa đang nhìn thấy.
  RuleContent content = 4; // Nội dung mới.
}

// Kết quả thêm phiên bản.
message AddRuleVersionResponse {
  Rule rule = 1; // Luật sau khi sửa.
}

// Kiểm truy vấn đang soạn.
message CheckQueryRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người đang soạn.
  RuleContent content = 2; // Nội dung chưa lưu.
}

// Kết quả kiểm truy vấn.
message CheckQueryResponse {
  repeated QueryProblem problems = 1; // Rỗng khi hợp lệ.
}

// Một lỗi trong truy vấn.
message QueryProblem {
  string reason = 1; // Mã ổn định, ví dụ FIELD_UNKNOWN.
  uint32 offset = 2; // Vị trí byte trong query, để console tô đỏ.
  uint32 length = 3; // Số byte của đoạn sai; 0 khi thiếu thứ gì đó ở cuối câu.
  string message = 4; // Câu giải thích tiếng Việt.
}

// Đổi chế độ luật.
message SetRuleModeRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người đổi, ghi vào kiểm toán.
  string rule_id = 2; // Luật cần đổi.
  int64 expected_change_seq = 3; // Giá trị người đổi đang nhìn thấy.
  RuleMode mode = 4; // Chế độ mới.
  bool confirm_untrialled = 5; // Người dùng đã xác nhận bật luật chưa từng chạy thử. Bị bỏ qua ở mọi trường hợp khác.
}

// Kết quả đổi chế độ.
message SetRuleModeResponse {
  Rule rule = 1; // Luật sau khi đổi.
}

// Chạy thử trên dữ liệu cũ.
message StartPreviewRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người chạy, ghi vào kiểm toán.
  string rule_id = 2; // Luật cần thử.
  uint32 version = 3; // Phiên bản cần thử, kể cả phiên bản chưa chạy. Đã chốt (người dùng, 24/12/2026): 0 là phiên bản đang chạy.
  uint32 days = 4; // Số ngày dữ liệu cũ, 1 đến 7.
}

// Kết quả tạo lượt chạy thử.
message StartPreviewResponse {
  string scan_id = 1; // Dùng với ListScans và ListMatches.
}

// Yêu cầu danh sách việc quét.
message ListScansRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string rule_id = 2; // Rỗng là mọi luật.
}

// Danh sách việc quét.
message ListScansResponse {
  repeated Scan scans = 1; // Chưa xong trước, rồi mới nhất trước. Tối đa 200.
  bool truncated = 2; // true: còn việc quét không nằm trong danh sách vì quá 200.
}

// Một khoảng trống phát hiện hoặc một lượt chạy thử (bảng scan_task).
message Scan {
  string scan_id = 1; // task_id.
  string rule_id = 2; // Luật sở hữu.
  string kind = 3; // gap hoặc preview.
  string reason = 4; // Lý do của khoảng trống; rỗng với preview.
  string state = 5; // active, waiting, done, skipped hoặc lost.
  google.protobuf.Timestamp from = 6; // Đầu phần chưa quét, theo giờ ghi kho.
  google.protobuf.Timestamp to = 7; // Cuối khoảng.
  uint64 matches = 8; // Số kết quả khớp mới đã ghi.
  bool partial = 9; // Chỉ preview: có lát đọc gọn, hoặc dừng vì chạm trần 10.000 kết quả.
  string last_error = 10; // Mã lỗi gần nhất.
  // Ba trường sau đã chốt (người dùng, 24/12/2026). Chỉ preview.
  google.protobuf.Timestamp range_from = 11; // Đầu khoảng đã chọn. Cùng from và to cho biết tiến độ.
  uint64 alerts = 12; // Số cảnh báo dự kiến trong phần đã quét.
  uint32 rule_version = 13; // Phiên bản được thử.
  bool alert_only = 14; // Chỉ gap: sinh ra lúc luật đang Bật, nên chỉ quét khi luật đang Bật.
  bool scoped = 15; // true: matches, alerts chỉ tính các nhóm Máy người gọi được xem.
  bool counts_hidden = 16; // Không tính được số theo nhóm, nên matches, alerts bằng 0 và không có nghĩa.
}

// Yêu cầu kết quả khớp.
message ListMatchesRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  oneof by {
    string rule_id = 2; // Kết quả khớp của chế độ hiện tại.
    string scan_id = 3; // Kết quả của một lượt chạy thử.
    string alert_id = 4; // 64 ký tự hex: mọi sự kiện của một cảnh báo.
    string event_id = 5; // 64 ký tự hex: các luật đã khớp một sự kiện.
  }
  uint32 limit = 6; // 0 dùng 50, tối đa 200.
  string cursor = 7; // Mốc phân trang mờ.
}

// Một trang kết quả khớp.
message ListMatchesResponse {
  repeated Match matches = 1; // Mới khớp trước, chỉ gồm dòng thuộc phạm vi nhóm của người gọi.
  string next_cursor = 2; // Rỗng khi hết trang.
}

// Một dòng sổ khớp.
message Match {
  string rule_id = 1; // Luật đã khớp.
  uint32 rule_version = 2; // Phiên bản lúc khớp.
  string event_id = 3; // Mở chi tiết ở Event Search.
  string agent_id = 4; // Bản cài gửi sự kiện.
  string entity = 5; // Thực thể dùng để gộp.
  google.protobuf.Timestamp event_time = 6; // Giờ phát sinh.
  google.protobuf.Timestamp matched_at = 7; // Giờ luật khớp.
  string alert_id = 8; // Rỗng khi chạy thử.
  string rule_name = 9; // Tên hiện tại của luật, để hiện mà không phải hỏi thêm.
  google.protobuf.Timestamp event_expires_at = 10; // Hạn lưu của sự kiện trong kho.
}

// Huỷ một lượt chạy thử.
message CancelPreviewRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người huỷ, ghi vào kiểm toán.
  string scan_id = 2; // Lượt chạy thử đang chạy.
}

// Huỷ xong không có dữ liệu trả về.
message CancelPreviewResponse {}

// Quyết định cho một khoảng trống đang chờ.
message ResolveGapRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người quyết, ghi vào kiểm toán.
  string scan_id = 2; // Khoảng trống ở trạng thái waiting.
  bool scan = 3; // true: quét bù; false: bỏ qua, ghi lý do vào kiểm toán.
  string note = 4; // Lý do, bắt buộc khi bỏ qua.
  // Đoạn người quyết đang thấy. Bắt buộc; đoạn đã đổi thì từ chối (GAP_CHANGED).
  google.protobuf.Timestamp from = 5;
  google.protobuf.Timestamp to = 6;
}

// Kết quả quyết định.
message ResolveGapResponse {
  Scan scan = 1; // Trạng thái mới.
}

// Quét lại một đoạn đã qua.
message StartRescanRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người yêu cầu, ghi vào kiểm toán.
  string rule_id = 2; // Luật đang Chạy thử hoặc Bật cảnh báo.
  google.protobuf.Timestamp from = 3; // Đầu đoạn, theo giờ ghi kho.
  google.protobuf.Timestamp to = 4; // Cuối đoạn, không sau mốc hiện tại của luật.
}

// Kết quả tạo việc quét lại.
message StartRescanResponse {
  Scan scan = 1; // Khoảng trống với lý do manual.
}

// Định dạng tệp nhập. Bản cũ không gửi trường này, tức CSV.
enum IocFileFormat {
  IOC_FILE_FORMAT_UNSPECIFIED = 0; // CSV.
  IOC_FILE_FORMAT_STIX = 1; // Bundle STIX 2.1.
}

// Một lần kiểm hoặc nhập tệp IoC.
message ImportIocListRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người nhập, ghi vào danh sách và kiểm toán.
  string request_id = 2; // Nối bản ghi kiểm toán với lượt HTTP.
  string list_name = 3; // 1 đến 100 ký tự; không phân biệt hoa thường.
  string file_name = 4; // Tối đa 255 ký tự.
  bytes content = 5; // Nguyên tệp: CSV tối đa 3 MiB, STIX tối đa 16 MiB (server nhận 21 MiB).
  int32 expected_revision = 6; // Số của danh sách người nhập đang thấy; 0 là danh sách mới.
  bool dry_run = 7; // true: chỉ kiểm, không ghi gì.
  IocFileFormat format = 8; // Cách đọc content.
}

// Tệp sai không phải lỗi gRPC: phản hồi mang danh sách lỗi và committed = false.
message ImportIocListResponse {
  bool committed = 1; // true: danh sách đã được thay.
  repeated IocFileError errors = 2; // Tối đa 100.
  int32 error_count = 3; // Tổng số lỗi.
  IocImportSummary summary = 4; // Vắng khi tệp có lỗi.
  string list_id = 5; // Rỗng khi kiểm một danh sách chưa có.
  string scan_id = 6; // Việc đối chiếu lùi; rỗng khi không có giá trị mới.
  // Tối đa 100 chỗ bị bỏ đầu tiên của tệp STIX: line là thứ tự đối tượng trong objects (từ
  // 1), value là pattern cắt 64 ký tự, column rỗng. CSV không bỏ qua gì.
  repeated IocFileError skipped_examples = 7;
}

// Một chỗ sai của tệp.
message IocFileError {
  int32 line = 1; // CSV: số dòng trong tệp, tính cả tiêu đề; 0 là lỗi của cả tệp.
  string column = 2; // Tên cột; rỗng khi lỗi không thuộc cột nào.
  string code = 3; // Mã cố định, console đổi ra câu.
  string value = 4; // Ô sai, cắt ở 64 ký tự.
}

// Điều lần nhập làm, hoặc sẽ làm.
message IocImportSummary {
  int32 added = 1; // Giá trị mới so với bản đang có của danh sách.
  int32 kept = 2; // Giá trị có ở cả hai bản.
  int32 removed = 3; // Giá trị tệp không còn.
  int32 revived = 4; // Đã thu hồi, sẽ có hiệu lực lại.
  int32 duplicated = 5; // Dòng (CSV) hay giá trị (STIX) trùng đã gộp.
  int32 expired = 6; // Giá trị đã hết hạn, không có hiệu lực.
  int32 excluded = 7; // Giá trị đang bị loại trừ.
  int32 active_total = 8; // Số giá trị đang hiệu lực trên mọi danh sách sau khi nhập.
  repeated string ignored_columns = 9; // Cột lạ đã bỏ qua.
  int32 indicators = 10; // Tệp STIX: số chỉ dấu đã xét. 0 với CSV.
  int32 other_objects = 11; // Tệp STIX: số đối tượng không phải chỉ dấu.
  repeated IocSkipCount skipped = 12; // Tệp STIX: số bỏ qua theo từng lý do.
}

// Số bỏ qua của một lý do ở 06.17 mục 18.2.
message IocSkipCount {
  string code = 1; // Mã lý do.
  uint32 count = 2; // Số chỉ dấu hay giá trị bị bỏ vì lý do đó.
}

// Đọc mọi danh sách IoC.
message ListIocListsRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
}

// Các danh sách, theo tên.
message ListIocListsResponse {
  repeated IocList lists = 1;
}

// Một danh sách IoC.
message IocList {
  string list_id = 1;
  string name = 2;
  int32 revision = 3; // Gửi lại khi nhập tiếp.
  string file_name = 4; // Tệp của lần nhập gần nhất.
  string imported_by = 5; // Tên đăng nhập người nhập gần nhất.
  google.protobuf.Timestamp imported_at = 6;
  int32 active = 7; // Đang được đối chiếu.
  int32 expired = 8;
  int32 revoked = 9;
  int32 excluded = 10;
  // Đối chiếu lùi của các giá trị đang có trong danh sách (06.17 mục 8).
  int64 retro_remaining_seconds = 11; // Đoạn còn phải tìm của việc lùi chậm nhất; 0 khi không còn việc đang chạy.
  bool retro_incomplete = 12; // Có đoạn lùi quá nhiều kết quả đang chờ người quyết.
  // UUID nguồn tin khi danh sách do một nguồn giao (06.17 mục 20); rỗng với danh sách nhập từ tệp. Console dựa vào đó để
  // không cho nhập đè và không hiện nút xoá.
  string source_id = 13;
}

// Tình trạng của một giá trị trong một danh sách; một giá trị chỉ có một tình trạng,
// theo thứ tự thu hồi, loại trừ, hết hạn, đang hiệu lực.
enum IocState {
  IOC_STATE_UNSPECIFIED = 0; // Không lọc.
  IOC_STATE_ACTIVE = 1;
  IOC_STATE_EXPIRED = 2;
  IOC_STATE_REVOKED = 3;
  IOC_STATE_EXCLUDED = 4;
}

// Bộ lọc trang IoC. Trường rỗng là không lọc.
message ListIocEntriesRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  string list_id = 2; // UUID một danh sách.
  string kind = 3; // sha256, sha1, md5 hoặc ip.
  IocState state = 4;
  string q = 5; // Đúng giá trị hoặc phần đầu, tối đa 64 ký tự.
  int32 limit = 6; // 1 đến 200; 0 là 50.
  string cursor = 7; // next_cursor của trang trước.
  string value = 8; // Đúng một giá trị, để đi từ cảnh báo tới IoC của nó; rỗng là không lọc.
}

// Một trang IoC.
message ListIocEntriesResponse {
  repeated IocEntry entries = 1;
  string next_cursor = 2; // Rỗng khi hết.
}

// Một giá trị trong một danh sách.
message IocEntry {
  string list_id = 1;
  string list_name = 2;
  string value = 3; // Hex thường hoặc IP dạng chuẩn.
  string kind = 4;
  int32 severity_id = 5; // 2 đến 5 theo OCSF.
  string description = 6;
  google.protobuf.Timestamp expires_at = 7;
  google.protobuf.Timestamp added_at = 8;
  IocState state = 9;
  string revoked_by = 10; // Rỗng khi chưa thu hồi.
  string revoke_reason = 11;
  google.protobuf.Timestamp revoked_at = 12; // Vắng khi chưa thu hồi.
  // Giờ phát sinh của sự kiện khớp gần nhất còn trong sổ khớp, chỉ tính bản cài thuộc nhóm người gọi được xem;
  // vắng khi chưa có.
  google.protobuf.Timestamp last_match_at = 13;
  // UUID nguồn tin giữ danh sách của dòng này; rỗng với danh sách nhập từ tệp. Console dựa vào đó để nói đúng thu hồi ở
  // dòng này có tác dụng tới đâu (06.17 mục 23).
  string source_id = 14;
}

// Thu hồi một IoC.
message RevokeIocRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người thu hồi, ghi vào dòng IoC và kiểm toán.
  string request_id = 2; // Nối bản ghi kiểm toán với lượt HTTP.
  string value = 3; // Mã băm hay IP; server chuẩn hoá như khi nhập tệp.
  string reason = 4; // Bắt buộc, 1 đến 500 ký tự, không xuống dòng.
  // UUID danh sách của dòng người dùng bấm; rỗng khi bấm từ một cảnh báo. Server tự xem danh
  // sách đó có phải của nguồn không: chỉ khi phải thì phạm vi mới thu về một danh sách.
  string list_id = 5;
}

// Kết quả thu hồi.
message RevokeIocResponse {
  int32 lists = 1; // Số danh sách vừa bị đánh dấu.
}

// Đọc danh sách loại trừ.
message ListIocExclusionsRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  int32 limit = 2; // 1 đến 200; 0 là 50.
  string cursor = 3; // next_cursor của trang trước.
}

// Một trang danh sách loại trừ.
message ListIocExclusionsResponse {
  repeated IocExclusion exclusions = 1;
  string next_cursor = 2; // Rỗng khi hết.
}

// Một giá trị bị loại trừ.
message IocExclusion {
  string value = 1; // Hex thường hoặc IP dạng chuẩn.
  string kind = 2; // sha256, sha1, md5 hoặc ip.
  string reason = 3; // Vì sao nó bị bỏ qua.
  string created_by = 4; // Tên đăng nhập người loại trừ.
  google.protobuf.Timestamp created_at = 5;
}

// Loại trừ một giá trị.
message AddIocExclusionRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  string request_id = 2;
  string value = 3; // Mã băm hay IP; server chuẩn hoá như khi nhập tệp.
  string reason = 4; // Bắt buộc, 1 đến 500 ký tự, không xuống dòng.
}

// Kết quả loại trừ.
message AddIocExclusionResponse {
  IocExclusion exclusion = 1; // Giá trị ở dạng đã chuẩn hoá.
}

// Bỏ loại trừ một giá trị.
message RemoveIocExclusionRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  string request_id = 2;
  string value = 3;
  string reason = 4; // Bắt buộc: vì sao giá trị này được đối chiếu lại.
}

// Kết quả bỏ loại trừ.
message RemoveIocExclusionResponse {
  string scan_id = 1; // Việc đối chiếu lùi; rỗng khi giá trị không vì vậy mà có hiệu lực.
}

// Xoá một danh sách.
message DeleteIocListRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  string request_id = 2;
  string list_id = 3; // UUID danh sách.
  int32 expected_revision = 4; // Số của danh sách người xoá đang thấy.
  string reason = 5; // Bắt buộc, 1 đến 500 ký tự, không xuống dòng.
}

// Kết quả xoá danh sách.
message DeleteIocListResponse {}

// Một mảnh của lần giao danh sách nguồn: tin đầu là header, các tin sau là chunk.
message ApplySourceIocListRequest {
  oneof part {
    SourceIocHeader header = 1; // Đúng một, đứng đầu luồng.
    SourceIocChunk chunk = 2; // Mỗi tin nhiều nhất 2.000 giá trị.
  }
}

// Phần đầu của một lần giao danh sách nguồn.
message SourceIocHeader {
  string source_id = 1; // UUID nguồn ở Integration Service.
  string source_name = 2; // Tên danh sách, 1 đến 100 ký tự; đổi tên nguồn thì danh sách đổi theo.
  uint32 max_iocs = 3; // Trần của nguồn, 1 đến 40.000.
  uint32 value_count = 4; // Tổng số giá trị ở các chunk, 0 đến 100.000.
  uint32 accept_removal_up_to = 5; // Số giá trị Administrator đã đồng ý cho mất khi xác nhận bản chờ; 0 khi không xác nhận.
  // Người làm, ghi vào kiểm toán: người xác nhận, hoặc actor rỗng khi là vòng kéo (ghi là system/integration-service).
  edr.internal.agentmanagement.v1.AdminActor actor = 6;
  string request_id = 7; // Nối bản ghi kiểm toán với lượt chạy.
  // true: giao lại bản chép để khôi phục; không xoá, không rút hạn, không xoá trí nhớ thu hồi (06.17 mục 21.2).
  bool restore_only = 8;
}

// Một chunk giá trị.
message SourceIocChunk {
  repeated SourceIoc values = 1;
}

// Một giá trị của danh sách nguồn.
message SourceIoc {
  string value = 1; // Hex thường hoặc IP dạng chuẩn; Detection engine chuẩn hoá lại và từ chối khi khác.
  string kind = 2; // sha256, sha1, md5 hoặc ip; phải đúng loại của value.
  int32 severity_id = 3; // 2 đến 5 theo OCSF.
  string description = 4; // Tối đa 500 ký tự, một dòng.
  google.protobuf.Timestamp expires_at = 5; // Lúc giá trị hết hạn; bắt buộc.
  google.protobuf.Timestamp source_version = 6; // modified mới nhất của đối tượng mang giá trị; bắt buộc.
  // modified mới nhất trong các đối tượng còn hạn mang giá trị; vắng khi không còn đối tượng nào còn hạn. Trí nhớ thu
  // hồi bị xoá khi giá trị này mới hơn phiên bản đã thu hồi.
  google.protobuf.Timestamp live_version = 7;
}

// Kết quả của một lần giao.
message ApplySourceIocListResponse {
  bool held = 1; // Danh sách đang bị giữ: hơn một nửa giá trị sẽ mất nên không xoá gì (06.17 mục 21.3).
  uint32 current = 2; // Số giá trị đang đối chiếu trước lần giao.
  uint32 would_remove = 3; // Số giá trị đang đối chiếu mà lần giao này làm mất.
  uint32 in_list = 4; // Số giá trị còn hạn của danh sách sau lần giao.
  uint32 added = 5; // Số dòng mới.
  uint32 removed = 6; // Số dòng bị xoá.
  uint32 dropped = 7; // Số giá trị còn hạn được giao mà không vào danh sách vì hết chỗ.
  string scan_id = 8; // Việc đối chiếu lùi của các giá trị mới có hiệu lực; rỗng khi không có.
}

// Xoá danh sách của một nguồn.
message DeleteSourceIocListRequest {
  string source_id = 1; // UUID nguồn.
  edr.internal.agentmanagement.v1.AdminActor actor = 2; // Người xoá nguồn; vắng ở lượt gọi lại.
  string request_id = 3; // Nối kiểm toán của hai service; rỗng thì Detection engine tự sinh.
}

// Kết quả xoá danh sách nguồn.
message DeleteSourceIocListResponse {
  uint32 removed = 1; // Số dòng đã xoá; 0 khi nguồn chưa từng giao hay đã xoá trước đó.
}
```

Phần chưa có trong `proto/`, thêm cùng mã của từng việc với đúng tên và số trường dưới đây. Lúc thêm thì chuyển sang khối trên.

```proto
// Các RPC thêm vào service đang có.
service DetectionEngineService {
  // DeleteRule xoá mềm luật SOC. Kết quả khớp và cảnh báo cũ giữ nguyên.
  rpc DeleteRule(DeleteRuleRequest) returns (DeleteRuleResponse);
}

// Xoá mềm luật SOC.
message DeleteRuleRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người xoá, ghi vào kiểm toán.
  string rule_id = 2; // Luật SOC.
  int64 expected_change_seq = 3; // Giá trị người xoá đang nhìn thấy.
}

// Xoá xong không có dữ liệu trả về.
message DeleteRuleResponse {}

```

| Thao tác | Administrator | SOC Analyst | Read-only | Kiểm toán |
| --- | --- | --- | --- | --- |
| Xem luật, phiên bản, khoảng trống, kết quả khớp (`rules.read`) | Có | Có | Có | Không |
| Tạo, sửa, xoá luật SOC, đổi chế độ, chạy thử (`rules.write`) | Có | Có | Không | Có |
| Quyết khoảng trống, quét lại bằng tay (`rules.write`) | Có | Có | Không | Có, kèm lý do khi bỏ qua |

- Kiểm toán ghi `rule_id`, phiên bản và chế độ trước, sau, cùng giao dịch với thay đổi. Nội dung truy vấn nằm ở `rule_version`, không chép vào kiểm toán.
- Luật chạy trên mọi nhóm. `ListMatches` chỉ trả dòng có `rule_match.group_id` thuộc phạm vi người gọi. Nội dung sự kiện vẫn do Event Search kiểm phạm vi lần nữa. Ở bản 01/04 mọi tài khoản thấy toàn bộ (04.3 mục 15).
- **Số đếm theo phạm vi** (**đã chốt**, người dùng, 24/12/2026). Người bị giới hạn nhóm không đọc được số của nhóm khác: `matches_today` cộng từ `rule_day_group` của các nhóm được xem; `matches` và `alerts` của lượt thử tính lại từ `rule_match` của các nhóm đó; `matches`, `alerts` của khoảng trống không trả. `Scan.scoped` báo số đã bị thu hẹp. Sổ khớp của lượt thử bị dọn dần (1 ngày sau khi sự kiện hết hạn lưu, hoặc 7 ngày sau khi khớp); thiếu dù một dòng thì số tính lại thấp hơn thật, nên trả `counts_hidden` và không trả số nào. Người được xem mọi nhóm thấy số như trước. Còn lộ: `partial` và khoảng trống `overflow` vẫn tính trên mọi nhóm, vì trần áp cho cả luật.
- **Danh tính mới** `detection-engine` trong Internal CA. Agent Management nhận danh tính này cho đúng một RPC là `GetUplinkHolds`, từ chối mọi RPC quản trị khác. Tài khoản bus `detection-engine` chỉ có quyền ghi topic `alert`.
- **Hai cặp khoá** (việc mở 12). Cặp gọi đi có mục đích client. Cặp nhận lời gọi có mục đích server, cùng tên `detection-engine`, nên lộ khoá này thì không gọi được Agent Management. Trên cổng nhận, mọi RPC đang có chỉ cho danh tính `api-gateway`; RPC chưa có trong chính sách thì bị từ chối, và một unit test fail khi service descriptor có RPC mà chính sách thiếu.

**Phần xem đã làm** (ticket 08):

- API Gateway mở `GET /api/v1/rules` (một trang 100 luật, luật lỗi và luật chậm lịch đứng đầu rồi theo tên; tham số `package`, `name`, `dropped_drafts`, `page_token`) và `GET /api/v1/rules/{rule_id}` (kèm mọi phiên bản, mới nhất trước), cả hai đòi `rules.read`. Chưa cấu hình địa chỉ Detection engine hoặc Detection engine không trả lời thì 503.
- `matches_today` đếm sổ khớp của chế độ hiện tại, luật tạm dừng thì của chế độ trước khi dừng, và chỉ các nhóm người gọi được xem. `open_gaps` đếm việc khoảng trống đang chạy hoặc đang chờ.
- Trang Luật đưa luật đang lỗi (`failures > 0` hoặc có `last_error`) lên đầu, rồi luật chậm lịch (`behind`), mỗi loại có nhãn riêng. Luật tạm dừng không tính là lỗi hay chậm.
- Chi tiết cảnh báo có liên kết tới luật khi nơi phát hiện là luật hoặc lớp bảo vệ trên máy. Cảnh báo "Hệ thống" không có liên kết theo ID luật: các loại của Agent Management và Identity & Access mang ID cố định trong mã, không có dòng trong bảng `rule`. Riêng cảnh báo tình trạng về một luật có liên kết theo thực thể (việc mở 16):

**Phần cảnh báo tình trạng đã làm** (ticket 14). **Đã chốt** (người dùng, 24/12/2026):

- Chi tiết cảnh báo có nguồn `system` và trường thực thể `edr.rule_id` hiện liên kết "Mở luật đang gặp sự cố" tới `/rules/{thực thể}`. Không thêm trường vào bản tin. Trường `edr.check` hiện bằng lời: Nhịp quét, Đồng hồ của kho sự kiện, Phạm vi chặn.
- Cảnh báo tình trạng không có Máy và không có sự kiện nguồn. Khác mọi cảnh báo "Hệ thống" còn lại, ai xem được cảnh báo đều thấy; tài khoản bị giới hạn nhóm chỉ xem (**đã chốt**, người dùng, 24/12/2026; [06.19 mục 6.1](19-alert-management.md)). Alert Management nhận ra chúng bằng nguồn `system`, không có bản cài và `rule_id` là `alertcontract.HealthRuleID`, ID cố định của luật ở mục 3.4.

**Phần viết đã làm** (ticket 09). Các lựa chọn dưới đây **đã chốt** (người dùng, 24/12/2026):

- API Gateway mở `POST /api/v1/rules` (tạo, trả 201), `POST /api/v1/rules/{rule_id}/versions` (sửa; thân là nội dung mới kèm `change_seq` người sửa đang thấy) và `POST /api/v1/rules/check` (kiểm, không lưu), cả ba đòi `rules.write`, Origin và CSRF. Thân tối đa 64 KiB, trường lạ bị từ chối.
- Lỗi ra trình duyệt: 400 `QUERY_INVALID` hoặc `CONTENT_INVALID`, thân có `fields` (tên trường sang mã lỗi) và `problems` (vị trí tính bằng byte UTF-8 của đúng chuỗi đã gửi); 403 `RULE_NOT_EDITABLE`; 404 `RULE_NOT_FOUND`; 409 `RULE_CHANGED`; lỗi còn lại của Detection engine là 503.
- Trần nội dung bằng trần của database và của bản tin: tên 1–200 ký tự trên một dòng; mô tả tối đa 2.000; chu kỳ 1 giây hoặc 5 giây tới 24 giờ; cửa sổ đếm tối đa 24 giờ; cửa sổ gộp 1 giờ tới 7 ngày; giãn cách 0 tới 24 giờ; mức độ 0 (lấy từ sự kiện) hoặc 2–5; điểm rủi ro 0–100; tối đa 20 mã ATT&CK và 8 trường thực thể, không lặp, trường thực thể phải có trong danh mục của `pipe`. Luật lọc không có cửa sổ đếm; chọn "mỗi sự kiện một cảnh báo" thì không khai trường gộp. Luật đếm bắt buộc có cửa sổ đếm và mức độ, chu kỳ từ 5 giây, không chọn được "mỗi sự kiện một cảnh báo", và chỉ gộp theo trường sau `by`.
- Tên nằm ở bảng `rule`, không theo phiên bản: đổi tên thì phiên bản cũ hiện dưới tên mới.
- Kiểm toán: `rule.create`, `rule.update` với `details` gồm phiên bản và chế độ trước, sau. Yêu cầu bị từ chối ghi cùng `action`, kết quả `failure` và một trong các lý do `forbidden`, `rule_not_found`, `not_editable`, `rule_changed`, `query_invalid`, `content_invalid`. Lần lưu thành công mà không ghi được kiểm toán thì không lưu gì. Read-only bị Identity & Access chặn trước, ghi `access_denied` ở đó.
- Yêu cầu ghi phải kèm user_id, vai trò được ghi và IP người dùng hợp lệ; Detection engine kiểm lại, không dựa vào việc API Gateway đã kiểm.
- Console kiểm truy vấn khi người dùng ngừng gõ 0,5 giây và gạch chân chỗ sai bằng một lớp chữ chồng lên ô nhập. Người khác vừa sửa thì chữ đang gõ được giữ nguyên, kèm nút tải bản mới. Nhân bản đặt tên "<tên> (bản sao)". Luật mới mặc định chạy mỗi phút, gộp 1 ngày, giãn cách 5 phút, mức Trung bình, điểm 50.

**Phần đổi chế độ đã làm** (ticket 10). Các lựa chọn dưới đây **đã chốt** (người dùng, 24/12/2026):

- API Gateway mở `POST /api/v1/rules/{rule_id}/mode`, đòi `rules.write`, Origin và CSRF. Thân là `{"change_seq", "mode", "confirm_untrialled"}` với `mode` bằng `trial`, `alert` hoặc `paused`; trả luật sau khi đổi. `Rule` thêm `resume_mode`: luật tạm dừng sẽ chạy lại ở chế độ nào.
- Lỗi ra trình duyệt: 400 khi thân sai hay `mode` là Nháp; 404 `RULE_NOT_FOUND`; 409 với `RULE_CHANGED`, `RULE_MODE_NOT_ALLOWED`, `RULE_NOT_TRIALLED`, `RULE_NOT_RUNNABLE`, `RULE_LIMIT_FILTER`, `RULE_LIMIT_COUNTING` hoặc `RULE_LIMIT_FREQUENT_COUNTING`; 503 khi không đọc được mốc an toàn của kho hay PostgreSQL. Sửa luật đang chạy làm vượt trần trả cùng ba mã `RULE_LIMIT_*`.
- Thứ tự kiểm: `change_seq`, bước đổi, truy vấn dịch được, trần, rồi mới tới xác nhận, để người dùng không xác nhận xong rồi bị từ chối. Tạm dừng không kiểm truy vấn hay trần.
- Kiểm toán: `rule.trial`, `rule.enable`, `rule.pause` theo chế độ đích; chạy lại là `rule.trial` hay `rule.enable` với `mode_before` là `paused`. `details` có `confirmed_untrialled: true` khi việc xác nhận đã cho qua. Bị từ chối thì ghi cùng `action`, kết quả `failure`, lý do `forbidden`, `rule_not_found`, `rule_changed`, `mode_not_allowed`, `mode_invalid` (chế độ đích không đặt được, `action` là `rule.set_mode`), `query_invalid`, `limit_filter`, `limit_counting`, `limit_frequent_counting`, `not_trialled` hoặc `store_unavailable`.
- Đọc mốc an toàn trong giao dịch có hạn 3 giây, ngắn hơn hạn 5 giây API Gateway chờ Detection engine.
- Trang chi tiết luật hiện nút theo chế độ cho Administrator và SOC Analyst, với mọi luật có truy vấn: Nháp có "Chạy thử", "Bật cảnh báo"; Chạy thử có "Bật cảnh báo", "Tạm dừng"; Bật có "Chuyển sang chạy thử", "Tạm dừng"; Tạm dừng có "Chạy lại (chế độ trước)". Hộp xác nhận chỉ mở khi server trả `RULE_NOT_TRIALLED`.

**Phần chạy thử đã làm** (ticket 11). Các lựa chọn dưới đây **đã chốt** (người dùng, 24/12/2026):

- API Gateway mở bốn tuyến. `POST /api/v1/rules/{rule_id}/previews` (`rules.write`; thân `{"days", "version"}`, `version` vắng mặt hay 0 là bản đang chạy; trả 201 `{"scan_id"}`). `GET /api/v1/rules/{rule_id}/scans` (`rules.read`). `GET /api/v1/scans/{scan_id}/matches` (`rules.read`; tối đa 20 kết quả mẫu, không tham số). `POST /api/v1/scans/{scan_id}/cancel` (`rules.write`; không có thân, trả 204).
- Lỗi ra trình duyệt: 400 khi thân sai hay `days` ngoài 1 đến 7; 404 `RULE_NOT_FOUND` hoặc `SCAN_NOT_FOUND`; 409 `PREVIEW_RUNNING`, `PREVIEW_NOT_RUNNING` hoặc `RULE_NOT_RUNNABLE`; 503 khi không đọc được mốc an toàn của kho hay PostgreSQL.
- Kiểm toán: `rule.preview`, `rule.preview_cancel`, `details` gồm `scan_id`, phiên bản và số ngày (huỷ không có số ngày). Bị từ chối thì ghi cùng `action`, kết quả `failure`, lý do `forbidden`, `days_invalid`, `rule_not_found`, `version_not_found`, `query_invalid`, `preview_running`, `scan_not_found`, `preview_not_running` hoặc `store_unavailable`.
- `ListScans` trả tối đa 200 việc, chưa xong trước rồi mới nhất trước. `ListMatches` mới nhận `scan_id` và chưa phân trang.
- Số đếm của lượt thử (`matches`, `alerts`) và kết quả mẫu của `ListMatches` chỉ tính các nhóm Máy người gọi được xem, như mục quyền ở trên (**đã chốt**, người dùng, 24/12/2026). Console nói rõ khi số đã bị thu hẹp hoặc không còn xem được.
- Trang chi tiết luật có mục "Thử trên dữ liệu cũ" cho luật có truy vấn: chọn 1 đến 7 ngày và phiên bản, thấy tiến độ, số cảnh báo dự kiến, số lần khớp, kết quả mẫu và nút huỷ. Trang hỏi lại mỗi 2 giây khi lượt đang chạy. Read-only chỉ xem.

**Phần khoảng trống đã làm** (ticket 12). Các lựa chọn dưới đây **đã chốt** (người dùng, 24/12/2026):

- API Gateway mở `POST /api/v1/scans/{scan_id}/resolve` (thân `{"scan", "note"}`, `scan` bắt buộc; trả 200 việc quét sau khi đổi) và `POST /api/v1/rules/{rule_id}/rescans` (thân `{"from", "to"}` theo RFC 3339; trả 201 việc quét vừa tạo), cả hai đòi `rules.write`, Origin và CSRF. Danh sách khoảng trống đi cùng `GET /api/v1/rules/{rule_id}/scans`.
- Lỗi ra trình duyệt: 400 khi thân sai, `GAP_NOTE_REQUIRED` hoặc `RESCAN_RANGE_INVALID`; 404 `GAP_NOT_FOUND` hoặc `RULE_NOT_FOUND`; 409 `GAP_NOT_WAITING` hoặc `RULE_NOT_RUNNING`; 503 khi không đọc được mốc an toàn của kho hay PostgreSQL.
- Kiểm toán: `rule.gap_scan`, `rule.gap_skip`, `rule.rescan`, `details` gồm `scan_id`, `from`, `to`. Bị từ chối thì ghi cùng `action`, kết quả `failure`, lý do `forbidden`, `note_required`, `note_invalid`, `gap_not_found`, `gap_not_waiting`, `rule_not_found`, `rule_not_running`, `range_invalid` hoặc `store_unavailable`.

**Phần đọc sổ khớp cho cảnh báo và sự kiện đã làm** (ticket 18). Các lựa chọn dưới đây là **đề xuất của người viết, chưa chốt**:

- `ListMatches` theo `alert_id` trả mọi sự kiện của một cảnh báo, sắp giảm dần theo giờ khớp, giờ phát sinh, `event_id`, mỗi trang tối đa 200 dòng; cursor là vị trí của dòng cuối, không cấp quyền. Theo `event_id` trả một trang các lần khớp của luật đang chạy (Bật và Chạy thử), không lấy sổ của lượt thử. Cả hai chỉ lấy dòng có `group_id` thuộc phạm vi người gọi. `Match` thêm `rule_name` (tên hiện tại) và `event_expires_at`. Lọc theo `rule_id` chưa làm.
- Hai cách lọc không ghi kiểm toán: chúng chỉ trả ID, giờ và tên luật, còn lượt đọc nội dung đã do Event Search ghi.
- API Gateway dùng cách đầu cho "Xem tất cả" ở chi tiết cảnh báo ([06.19 mục 6.4](19-alert-management.md)) và cách sau cho mục "Luật đã khớp" ở chi tiết sự kiện, với hạn 2 giây và tối đa 200 lần khớp.

## 11. Hành vi khi lỗi

| Tình huống | Hành vi | Người dùng thấy |
| --- | --- | --- |
| Detection engine dừng 2 giờ | Chạy lại từ mốc, đọc bù khoảng 24 lát | Cảnh báo tới muộn, giờ phát sinh đúng |
| Dừng giữa lúc ghi | Giao dịch không commit, lượt sau đọc lại lát | Không có gì khác |
| Máy mất điện hoặc mất mạng giữa lúc ghi | PostgreSQL huỷ giao dịch sau 30 giây im lặng, bản khác nhận lại khi hết 2 phút giữ việc | Cảnh báo của vài luật muộn khoảng 2 phút |
| Dừng sau khi ghi, trước khi gửi topic | Outbox gửi khi chạy lại | Cảnh báo muộn |
| Redpanda dừng | Outbox giữ bản tin, luật vẫn chạy | Cảnh báo muộn |
| Redpanda không bao giờ nhận một bản tin (quá lớn, bản ghi bị coi là sai) | Ghi log, đếm, bỏ qua tới khi khởi động lại; các bản tin khác vẫn đi (mục 9) | Cảnh báo đó chưa hiện; người vận hành thấy số đo |
| ClickHouse dừng | Giữ mốc, thử lại. Không ghi khoảng trống | Trang Luật hiện "chậm lịch" |
| Agent Management dừng | Không đọc kho vì thiếu phạm vi chặn. Giữ mốc | Cảnh báo hệ thống sau 5 phút |
| Quá 1.024 khoảng chặn | `GetUplinkHolds` trả lỗi, như trên (06.1 việc mở 17) | Như trên |
| Tấn công dồn dập làm lát quá nặng | Giảm nửa lát, rồi đọc gọn. Ghi khoảng trống `overflow` | Có cảnh báo "từ N lần trở lên", kèm cảnh báo "chưa phủ hết" |
| Đồng hồ kho hoặc PostgreSQL bị chỉnh lùi | Mục 6.4 | Cảnh báo có thể tới muộn; đồng hồ kho lùi thì có thêm cảnh báo hệ thống |
| Một luật hỏng | Tách khỏi lô, thử 10 lần, ghi khoảng trống | Luật hiện "đang lỗi", các luật khác bình thường; cảnh báo hệ thống khi lát bị bỏ |
| Dừng giữa lượt chạy thử | Lát dở không commit; chạy lại thì đọc tiếp từ đó | Lượt thử làm tiếp |
| Luật được sửa sau khi để lại khoảng trống `failed` | Khoảng trống được quét lại ngay bằng phiên bản mới | Đoạn chuyển "Đã quét" |
| Khoảng trống chờ quyết quá thời hạn lưu | Lượt dọn chuyển thành `lost` | "Đã mất, không quét được nữa" |
| Hai người cùng quyết một đoạn | Người sau nhận `GAP_NOT_WAITING` | "Đoạn này không còn chờ quyết" |
| Lượt chạy thử lỗi 10 lần liên tiếp | Bỏ lượt, giữ mã lỗi, không tính là đã thử | "Dừng vì lỗi", số hiện có ghi chưa đủ |
| Hai người cùng sửa một luật | Người sau nhận `ABORTED` | "Luật vừa được người khác sửa, tải lại để xem" |
| Bật hay chạy lại luật khi ClickHouse đang dừng | Không đổi gì, trả `UNAVAILABLE`; kiểm toán ghi `store_unavailable`. Tạm dừng vẫn làm được | "Chưa thể kết nối với EDR Server" |
| Bật, chạy lại hay sửa làm vượt trần số luật | Không đổi gì, trả `FAILED_PRECONDITION` với mã `RULE_LIMIT_*` | Lời báo nêu trần đã đầy và cách lấy chỗ |
| Khôi phục PostgreSQL của Detection engine từ bản sao cũ | Mốc và sổ khớp cùng lùi, nên các lát sau bản sao được quét lại | Không mất cảnh báo. Số lần có thể bị cộng thêm, vì Alert Management đã đếm trước đó |
| Máy sai đồng hồ | Sự kiện vẫn được xét vì quét theo giờ ghi kho. Luật đếm gom nó theo giờ sai | Cảnh báo có giờ phát sinh sai, kèm giờ nhận |

## 12. Cấu hình, số đo và vận hành

| Biến | Mặc định | Nghĩa |
| --- | --- | --- |
| `EDR_DETECTION_ENGINE_DATABASE_URL` | bắt buộc | PostgreSQL của Detection engine, role runtime |
| `EDR_DETECTION_ENGINE_CLICKHOUSE_URL`, `…_CLICKHOUSE_PASSWORD`, `…_CLICKHOUSE_CA_FILE` | bắt buộc | Kho sự kiện qua https, tài khoản `edr_detection`, CA ký chứng chỉ của kho |
| `EDR_DETECTION_ENGINE_AGENT_MANAGEMENT_ADDR` | bắt buộc | Nơi gọi `GetUplinkHolds` |
| `EDR_DETECTION_ENGINE_KAFKA_BROKERS` | bắt buộc | Redpanda, nơi gửi topic `alert` |
| `EDR_KAFKA_USER`, `EDR_KAFKA_PASSWORD`, `EDR_KAFKA_CA_FILE` | bắt buộc | Danh tính SCRAM `detection-engine`, chỉ ghi được topic `alert` và `audit`, và CA của Redpanda. Tên biến chung cho mọi service Go |
| `EDR_DETECTION_ENGINE_INTERNAL_CA_FILE`, `…_INTERNAL_CERT_FILE`, `…_INTERNAL_KEY_FILE` | trong `/etc/edr/internal-tls/` | Internal CA và cặp khoá trình ra khi gọi Agent Management |
| `EDR_DETECTION_ENGINE_INTERNAL_SERVER_CERT_FILE`, `…_INTERNAL_SERVER_KEY_FILE` | `/etc/edr/internal-tls/server/tls.crt`, `tls.key` | Cặp khoá trình ra khi nhận lời gọi của API Gateway (việc mở 12) |
| `EDR_DETECTION_ENGINE_GRPC_ADDR` | `:8080` | Nơi nghe gRPC cho API Gateway. API Gateway trỏ tới bằng `EDR_API_GATEWAY_DETECTION_ENGINE_ADDR`; bỏ trống thì các tuyến luật trả 503 |
| `EDR_DETECTION_ENGINE_MAX_SLICE` | `5m` | Lát dài nhất của luật đang chạy, từ 1 giây tới 15 phút |
| `EDR_DETECTION_ENGINE_MAX_MATCHES` | `5000` | M của mục 4.2, phải dương |
| `EDR_DETECTION_ENGINE_ALERT_MATCHES` | `1000` | Trần kết quả của một cảnh báo, ít nhất 1.000 (hai lần N lớn nhất, mục 3.3) |
| `EDR_DETECTION_ENGINE_DAILY_MATCHES` | `50000` | Trần kết quả của một luật một ngày, phải dương. Trần cuối bằng hai lần số này |
| `EDR_DETECTION_ENGINE_GROUP_START` | `20:00` | Giờ UTC bắt đầu cửa sổ gộp (mục 8.1) và ngày phát hiện của hai trần theo ngày (mục 4.2), dạng `HH:MM`. Mặc định là 03:00 giờ Việt Nam. Sai khuôn thì dịch vụ không khởi động |

Lệnh `migrate` chỉ cần địa chỉ PostgreSQL, chạy bằng role migration. Lệnh `seed` (mục 3.4) cần hai dòng đầu của bảng, chạy bằng role runtime.

`/readyz` kiểm PostgreSQL, mốc đọc của kho và `GetUplinkHolds`. Redpanda không nằm trong đó: Redpanda dừng thì luật vẫn chạy và bản tin nằm trong outbox, nhìn thấy qua `edr_detection_outbox_oldest_seconds`.

| Metric | Cảnh báo vận hành khi |
| --- | --- |
| `edr_detection_scan_lag_seconds` (giờ kho trừ mốc và trừ chu kỳ, lấy luật chậm nhất) | trên 60 giây |
| `edr_detection_horizon_lag_seconds` (giờ kho trừ mốc an toàn) | trên 30 giây, dấu hiệu INSERT bị treo |
| `edr_detection_scan_duration_seconds` theo loại luật; `type="preview"` là lượt chạy thử, `type="backfill"` là quét bù và quét lại | p95 trên 1 giây, không tính `preview` và `backfill` |
| `edr_detection_rule_failures_total` theo mã lỗi | tăng liên tục |
| `edr_detection_compact_reads_total` theo làn (`type`: `filter`, `count`, `backfill`, `preview`) | khác 0 ở làn `filter` hay `count`: đang có tấn công lớn hoặc luật quá rộng |
| `edr_detection_gaps` theo lý do và trạng thái | `failed` hoặc `lost` khác 0 |
| `edr_detection_matches_total` theo chế độ | |
| `edr_detection_outbox_waiting`, `edr_detection_outbox_oldest_seconds` | cũ hơn 60 giây |
| `edr_detection_outbox_rejected_total` theo mã lỗi Kafka | khác 0 |

Metric không có nhãn `rule_id`: số luật thay đổi theo người dùng và làm phình Prometheus. Tình trạng từng luật xem ở trang Luật.

Hai số đo `…_lag_seconds`, `edr_detection_gaps` và hai số đo outbox được tính lúc Prometheus hỏi, từ kho và PostgreSQL, nên vẫn đúng khi vòng chạy đứng. Kho hoặc PostgreSQL không trả lời trong 2 giây thì số đo của bên đó vắng mặt, không về 0.

**Độ trễ dự kiến** của luật tức thời: tối đa 1 giây chờ lượt quét, tối đa 1 giây do cắt mốc xuống giây chẵn khi đồng hồ kho và PostgreSQL lệch nhau, 0,1 giây đọc, rồi gửi topic ngay sau khi ghi. Mục tiêu nghiệm thu là p95 dưới 3 giây từ lúc vào kho tới lúc lên topic. Đo ngày 24/12/2026: p95 1,2 giây từ lúc vào kho tới lúc ghi kết quả khớp, bản tin lên topic ngay sau giao dịch đó (mục 4.7).

## 13. Kiểm thử và điều kiện hoàn thành

Test chạy trên ClickHouse, PostgreSQL và Redpanda thật như `test/integration` hiện có. Đồng hồ được tiêm vào.

| Nhóm | Ca |
| --- | --- |
| Đọc kho | Bản sao cùng nhóm và khác nhóm; bản gửi lại ở lát sau; hết hạn trong dung sai; chặn theo epoch và mọi epoch; nội dung theo lần ghi đầu; trần M tính riêng từng luật |
| Luật đếm | Đúng ngưỡng và quá một; đủ ngưỡng nhờ sự kiện đến muộn; hai đầu cách đúng độ dài cửa sổ; cửa sổ vắt qua hai ô giờ; **cửa sổ 6 giờ với 12 lần cách nhau 30 phút**; gửi bù 3 giờ không cộng dồn; máy sai đồng hồ; luật bật giữa cuộc tấn công |
| **Đối chiếu ngẫu nhiên** | Sinh ngẫu nhiên sự kiện gửi muộn và bản sao. Hợp kết quả của nhiều lát nhỏ, kết quả của một lát lớn và kết quả tính tay bằng Go phải bằng nhau. Làm lại với một phần sự kiện bị chặn rồi gỡ, cửa sổ 10, 90 và 180 phút: quét thường hợp với quét bù phải bằng tính tay |
| Gỡ chặn | Cửa sổ gồm phần vừa gỡ và phần ghi kho sau đó; gỡ khi luật đang tạm dừng; 8 bản cùng thấy phạm vi đổi chỉ sinh một khoảng trống |
| Lát quá nặng | Một IP dò 1.000 lần mỗi giây trong 10 phút: vẫn có cảnh báo, có khoảng trống `overflow`, các luật khác không trễ. 5 lát đọc gọn liền nhau chỉ sinh một khoảng trống |
| Cửa sổ gộp | Hai sự kiện cùng thực thể lúc 02:59 và 03:00 giờ Việt Nam thành hai cảnh báo; lúc 03:00 và 02:59 hôm sau thành một; cửa sổ 1 giờ và 7 ngày; chạy lại cho cùng `alert_id` |
| Trần lưu | Chạm trần mỗi cảnh báo thì có bản tin `count = 0` với giờ cuối mới; hết 50.000 thì thực thể mới vẫn có cảnh báo; hết 100.000 thì ghi `overflow`; số đếm về 0 lúc 03:00 giờ Việt Nam, không phải 07:00; bản cài mới xuất hiện sau khi chạm trần vẫn có trong `edr.agents`; quét bù không ăn vào trần ngày; dòng đã có trong sổ không chiếm chỗ của dòng mới |
| Đồng hồ | INSERT kéo dài 4 giây trong khi luật chạy mỗi giây, không sót sự kiện nào; đồng hồ kho lùi 30 giây thì luật 60 giây và luật đang tạm dừng cũng được lùi mốc; đồng hồ kho lùi khi luật mang mốc cao nhất đang tạm dừng hoặc bị tiến trình đã chết giữ thì lượt nhận việc và vòng canh vẫn thấy; đồng hồ PostgreSQL lùi 5 giờ thì luật vẫn chạy và cooldown vẫn gửi |
| Bật luật | Luật chưa từng chạy thử: thiếu xác nhận thì bị từ chối và chế độ giữ nguyên, có xác nhận thì bật và kiểm toán ghi rõ; luật đã chạy thử trên dữ liệu cũ mà không khớp gì vẫn tính là đã thử; chạy thử đếm mà không tạo cảnh báo; luật vừa bật không xét sự kiện cũ; đổi chế độ giữa lượt quét không mất, không đếm lặp; tạm dừng rồi chạy lại để lại khoảng trống chờ; mỗi trần ở đúng biên và quá một, hai người cùng bật khi còn một chỗ |
| Gộp lô | 6 luật bật lệch nhau nhập một lô sau tối đa hai vòng; luật đang lỗi chạy riêng, luật còn lại vẫn chung lô |
| Sổ khớp | Dừng trước commit; mất thẻ; luật bị sửa giữa lượt; phạm vi chặn đổi giữa lượt; luật đã xoá không được nhận việc; quyền runtime không sửa được sổ khớp; `ListMatches` của người chỉ có một nhóm không trả bản cài của nhóm khác |
| **Tranh chấp** | 8 bản chạy, 12 luật, có người sửa luật, đổi phạm vi chặn và gửi cooldown cùng lúc. Tổng số lần đã gửi bằng số dòng sổ khớp, không có deadlock. Bài mô phỏng `TestModel` chạy 10 bản trên ba làn cùng kho ghi chậm, đồng hồ lùi, thẻ hết hạn, luật tạm dừng và luật hỏng, rồi đối chiếu từng sự kiện với từng luật |
| Khoảng trống | Luật lỗi 10 lần rồi được sửa: khoảng trống tự quét xong và có đủ cảnh báo. Dịch vụ dừng, hoặc khoảng trống `failed` nằm chờ, quá thời hạn lưu ngắn nhất: có dòng `expired` và luồng 90 ngày vẫn được quét. Khoảng trống đang được quét thì lát lỗi mới tạo dòng riêng |
| Pipe | Fuzz `Parse`; mọi giá trị người dùng đi bằng tham số; chuỗi chứa `%`, `_`, `\`, `'` khớp đúng nghĩa đen |
| Chạy thử dữ liệu cũ | Không khớp gì vẫn tính là đã thử; đếm số lần và cảnh báo dự kiến, không có outbox; kết quả mẫu theo nhóm được xem; cắt ở 10.000 và ở lát 1 giây quá nặng; huỷ; một lượt mỗi luật; luật đang chạy không bị đụng; giữ phiên bản đã chọn; dừng engine giữa lượt rồi chạy lại chỉ đọc phần còn thiếu; Read-only không bắt đầu được |
| Đường ghi | Bật một luật hỏng trong khi Event sink ghi. Event sink không có lỗi nào |
| Xem luật | Chỉ API Gateway gọi được `ListRules`, `GetRule`; cặp khoá nhận lời gọi không gọi được Agent Management; cả ba vai trò xem được; luật lỗi, chậm lịch, tạm dừng và Nháp trả đúng tình trạng |
| Cảnh báo tình trạng | Mỗi tình huống của mục 8.3 sinh đúng một bản tin, thấy lại trong giờ cooldown không thêm, hết sự cố không có bản tin mới; luật tạm dừng, đoạn `manual` và `released` không tính; luật tình trạng không tạm dừng, sửa, chạy thử, quét lại được và không làn nào nhận; từ cảnh báo mở được luật |
| Viết, sửa luật | Chỗ sai của truy vấn đúng vị trí với chữ có dấu, dấu tách rời và emoji; mỗi trần nội dung ở đúng biên và quá một; mỗi lần sửa một phiên bản, cảnh báo ghi phiên bản đã khớp; hai người cùng sửa thì một người nhận `RULE_CHANGED`; luật đi kèm không sửa được, nhân bản được; Read-only bị từ chối; mọi thay đổi và lần từ chối có trong kiểm toán; không ghi được kiểm toán thì không lưu |

**Nghiệm thu trong lab** (ca 1–3 ở `make lab-smoke`, các ca sau thêm vào `make lab-events`):

1. Agent giả lập gửi ba sự kiện tiến trình `certutil -urlcache` trong một lô (`edr-agent-sim certutil`), kèm ba sự kiện khởi chạy chuỗi cha explorer → Word → cmd cho cây tiến trình (không khớp luật); luật `certutil` đang bật. Topic `alert` có đúng một bản tin số lần 3.
2. Phát lại cùng fixture. Không có bản tin mới. Lab ghi lại đúng envelope đó lên `agent.events.raw`; chạy lại lệnh `certutil` thì không phải phát lại, vì Agent đánh số mới cho ba sự kiện.
3. Dừng Detection engine, gửi thêm sự kiện, chạy lại. Đủ cảnh báo. Lab dùng một bản cài khác, để bản tin không phải chờ cooldown của ca 1.
4. Ngắt một Agent 5 phút, cho nối lại. Sự kiện gửi bù sinh cảnh báo.
5. Tải 100 Agent, 200 sự kiện mỗi giây, 50 luật lọc và 10 luật đếm trong 15 phút: `scan_lag` dưới 10 giây, `Ack` và tra cứu vẫn đạt ngưỡng Phase 2 (kế hoạch, Q31).
6. Chạy fixture KT-05 với luật đếm "từ 3 lần đăng nhập sai". Topic `alert` có đúng một bản tin số lần 3. Lab chèn luật bằng SQL cho tới khi bật được luật qua API (ticket 10).

Ba ca đầu là điều kiện hoàn thành của việc 3.1 trong kế hoạch.

## 14. Thứ tự làm

| Bước | Việc | Xong khi |
| --- | --- | --- |
| 1 | Sửa 04.3 lên v0.14, ADR 0001, ADR 0011, thêm ADR 0013 về bỏ view luật, GLOSSARY, 06.4 | **Đã xong** (22/12/2026) |
| 2 | `internal/eventread`: chuyển đường đọc của Event Search sang, giữ cách đọc danh sách theo cửa sổ khoá của việc mở 2 | **Đã xong** (22/12/2026). Test Phase 2 giữ nguyên và xanh; mã cũ và mã mới gửi cùng câu truy vấn, trả cùng kết quả trên 60 truy vấn đối chiếu |
| 3 | Migration `00002`, tài khoản `edr_detection` | **Đã xong** (22/12/2026). `test/integration/detection_store_test.go` kiểm quyền, mốc đứng yên khi có INSERT chậm, không dòng nào hiện ra dưới mốc đã công bố khi 6 INSERT chạy chồng nhau, và chỉ mục trên dữ liệu đã có |
| 4 | Khung dịch vụ, DDL, `ledger`; `scripts/lab-restore.sh`, 06.1 và LLD 9.1 thêm Detection engine vào danh sách dừng | Nhóm ca sổ khớp và tranh chấp đạt; `make lab-smoke` khôi phục được khi Detection engine đang chạy. **Đã xong** (22/12/2026). `test/integration/detectionengine` kiểm hai nhóm ca đó; `make lab-smoke` kiểm dịch vụ sẵn sàng, khôi phục rồi chạy lại |
| 5 | Luật lọc chạy trọn tới topic `alert`, luật `certutil` tạo bằng seed. Hợp đồng bản tin `alertcontract` đã có, làm ở [06.19 bước 2](19-alert-management.md). Chia hai PR: (a) điều kiện pipe và `eventread.Scan`; (b) vòng chạy, gửi outbox, seed, fixture `certutil` | (a) **Đã xong** (23/12/2026): `test/integration/detection_scan_test.go` kiểm nhóm ca đọc kho và pipe trên ClickHouse thật. (b) **Đã xong** (23/12/2026): `test/integration/detection_engine_test.go` kiểm đường đi từ lô thô tới topic `alert`, sự kiện tới muộn, ranh giới 03:00, kho dừng rồi chạy lại, luật hỏng, phạm vi chặn; `test/integration/detectionengine` kiểm outbox và seed. Ca lab 1–3 nằm ở `make lab-smoke` và đã đạt trong CI. **Hết việc 3.1** |
| 6 | Luật đếm: phần `stats count by` của `internal/pipe`, câu đếm trong `eventread.Scan` | Đối chiếu ngẫu nhiên và ca lab 6 đạt. **Đã có mã** (23/12/2026): `test/integration/detection_count_test.go` và `detection_engine_count_test.go` đạt trên ClickHouse, PostgreSQL và Redpanda thật; ca lab 6 nằm ở `make lab-events`, CI xác nhận |
| 7 | gRPC, quyền, kiểm toán, trang Luật tối thiểu | Ca quyền đạt. **Đã xong phần xem** (23/12/2026, ticket 08): `test/integration/detectionengine/rules_test.go`, `test/integration/identityaccess/rule_routes_test.go`, `web/console/tests/rules.spec.ts`. **Đã có mã phần viết** (23/12/2026, ticket 09): `test/integration/detectionengine/write_test.go`, `internal/apigateway/rules_test.go`, `web/console/tests/rules.spec.ts`; ca `make lab-console` nằm ở `web/console/tests/phase3.spec.ts`, CI xác nhận. **Đã có mã đổi chế độ** (23/12/2026, ticket 10): `test/integration/detectionengine/mode_test.go`, `internal/apigateway/rules_test.go`, `web/console/tests/rules.spec.ts`; ca `make lab-console` nằm ở `web/console/tests/phase3.spec.ts`, CI xác nhận |
| 8 | Đọc gọn, trần lưu, khoảng trống, chạy thử, cảnh báo hệ thống | Các nhóm ca lát quá nặng, trần lưu, khoảng trống đạt. **Đã có mã chạy thử dữ liệu cũ** (23/12/2026, ticket 11): `test/integration/detectionengine/preview_test.go`, `test/integration/detection_engine_preview_test.go`, `internal/apigateway/rules_preview_test.go`, `web/console/tests/rules.spec.ts`. **Đã có mã khoảng trống và dọn dẹp** (23/12/2026, ticket 12): `test/integration/detectionengine/gap_test.go` và `cleanup_test.go`, `test/integration/detection_engine_gap_test.go`, `internal/apigateway/rules_gap_test.go`, `web/console/tests/rules.spec.ts`. **Đã có mã đọc gọn và các ca dồn dập** (23/12/2026, ticket 13): `test/integration/detection_engine_flood_test.go`, `test/integration/detection_scan_test.go`, `test/integration/detectionengine/claim_test.go` và `commit_test.go`. **Đã có mã cảnh báo hệ thống** (23/12/2026, ticket 14): `test/integration/detectionengine/health_test.go`, `internal/detectionengine/health_test.go`, `test/integration/detection_engine_test.go`, `web/console/tests/alerts.spec.ts` |
| 9 | Luật chuyển thẳng, ba luật mẫu, đo tải | Ca lab 4–5 đạt. **Đã có mã luật chuyển thẳng và ba luật mẫu** (24/12/2026, ticket 15): `test/integration/detectionengine/builtin_test.go`, `test/integration/detection_scan_test.go`, `internal/detectionengine/detectionengine_test.go`; ca ở `make lab-events`, CI xác nhận. **Đã đo tải** (24/12/2026, ticket 20): ca 5 bằng bài `detection` của `make lab-load`, số đo ở mục 4.7. Ca 4 được kiểm bằng `TestEngineMissesNoEventThatArrivesLate` ở `test/integration/`, chưa có trong lab |

Mỗi bước là một hoặc vài ticket, merge riêng khi CI xanh. [06.19 mục 14](19-alert-management.md) có thứ tự của Alert Management; hai bên làm song song sau bước hợp đồng. Phase 3 ghép các bước này thành sáu đợt ở [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md); đợt 1 gồm bước 4–5.

## 15. Việc còn mở

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Kịch bản ghi khoá `mscfile`.** Agent không thu registry nên luật ở mục 3.4 chỉ bắt được khi khoá ghi bằng dòng lệnh. Ba hướng: (a) chấp nhận và công bố giới hạn; (b) nhờ đội Agent thu riêng nhóm khoá này; (c) bắt dấu hiệu kế tiếp là `eventvwr.exe` sinh tiến trình lạ, cần Agent gửi tên tiến trình cha, hiện chỉ có PID. **Đã chốt** (người dùng, 22/12/2026): (a) cho lab, giới hạn ghi ở 04.3 mục 15; xin (b) cho bản nghiệm thu. Còn mở: đội Agent trả lời về (b). | [Kế hoạch, việc mở 4](../04-ke-hoach-trien-khai-backend-va-console.md) · 04.2 mục 11 | PO, đội Agent | Trước bước 9 |
| 2 | **Danh sách sự kiện hết bộ nhớ khi không lọc Agent.** Lỗi có từ Phase 2, tìm thấy khi đo cho LLD này. `readStore` chọn lần ghi đầu cho mọi sự kiện trong khoảng giờ rồi mới phân trang. 120.000 sự kiện dùng 157 MiB; 180.000 sự kiện vượt trần 256 MiB và console báo "chưa đọc được kho sự kiện". Mặc định 24 giờ thì chỉ cần hơn 2 sự kiện mỗi giây. Cách sửa đã đo: lấy trước số ứng viên vừa đủ một trang, 57 MiB và 1,1 giây trên 17 triệu dòng, kết quả giống hệt. **Đã chốt** (người dùng, 22/12/2026): sửa riêng ở PR #5, không chờ bước 2. | `internal/eventsearch/clickhouse.go`, hàm `readStore` | Dev backend | Bước 2, hoặc sửa riêng sớm hơn |
| 3 | **Giới hạn thời gian INSERT của Event sink.** INSERT treo giữ mốc của mọi luật. `max_execution_time` dừng được INSERT và trả HTTP 408, nhưng chưa biết Vector coi 408 là lỗi tạm hay bỏ lô. Hiện chỉ cảnh báo khi mốc chậm. **Đo ngày 24/12/2026** (ticket 20): mốc đọc an toàn không chậm lúc nào trong ba lượt tải ở mục 4.7. Câu hỏi về 408 đã có câu trả lời: Vector 0.54.0 ở commit đang ghim gửi lại lô khi nhận 408 (`HttpRetryLogic`), và sink giữ số lần thử lại không giới hạn, nên lô không mất. **Đề xuất của người viết, chưa chốt:** đặt `max_execution_time` 30 giây cho profile `edr_event_sink`, sau khi có test cho ca INSERT bị dừng rồi gửi lại. Rủi ro phải xét: lô nào luôn chạy quá 30 giây thì bị gửi lại mãi. | Mục 4.1 · [LLD 9.1 mục 3.2](09-01-xu-ly-su-kien.md) | Dev backend | Bước 9 |
| 4 | **Luật SQL của gói luật có ký.** Đã thử hướng hộp cát: Detection engine đọc sự kiện hợp lệ trước, đưa vào ClickHouse dạng bảng ngoài, rồi chạy SQL của luật bằng tài khoản không có quyền trên bảng nào. Tài khoản đó không đọc được `edr.events`, `system.query_log`, `url()`, `file()`. Cần gói luật và cách ký trước. **Đã chốt** (người dùng, 23/12/2026, Q6): để tới Phase 6. **Đã chốt** (người dùng, 29/12/2026, Q7 Phase 6): bỏ luật SQL, gói luật chỉ dùng pipe; hộp cát không làm. | 04.3 mục 9.10, mục 17 việc mở 4 | Dev backend, PO | Khi có Update Service (06.20) |
| 5 | **Đối chiếu lùi IoC.** Mục 7 có chỗ cho lý do `ioc`. Quét 500 IP trên 6 giờ dữ liệu mất 0,23 giây khi lọc theo cột `src_ip`. Hash và IP đích hiện chỉ có trong `raw`; 06.17 cần tách cột riêng trước khi quét lùi 7 ngày. **Đã chốt** (người dùng, 23/12/2026, Q13, Q18): đối chiếu bằng lượt quét, lùi tối đa 7 ngày, tạo cảnh báo thật. **Đã chốt** (người dùng, 24/12/2026, [LLD 17](17-ioc.md) Đ1, Đ2): cột `ioc_keys` trong kho, danh sách ở PostgreSQL và đi kèm câu truy vấn. | 04.3 mục 9.10–9.11 | Dev backend | Khi viết 06.17 |
| 6 | **Ranh giới cửa sổ gộp.** Cửa sổ cố định bắt đầu 00:00 UTC, tức 07:00 giờ Việt Nam, ngay giờ vào ca. Cuộc tấn công qua giờ này thành hai cảnh báo. Có thể dời đầu cửa sổ sang giờ ít việc hơn, ví dụ 03:00 giờ Việt Nam, bằng một cấu hình của server. **Đã chốt** (người dùng, 22/12/2026): 03:00 giờ Việt Nam, đặt được bằng `EDR_DETECTION_ENGINE_GROUP_START`. | Mục 8.1 | Người dùng | Trước bước 5 |
| 7 | **Trường OCSF của bản tin.** `finding_info.analytic`, `attacks`, `related_events` và `risk_score` lấy theo trí nhớ về Detection Finding, chưa đối chiếu schema v1.4.0. Làm cùng 06.4 việc mở 14. **Đã giải quyết** (22/12/2026): 06.19 đã đối chiếu tên trường với `detection_finding`, `finding_info` và `observable` của OCSF v1.4.0, không phải đổi tên trường nào. `related_events` lặp lại ID của `edr.evidence` cho bên chỉ đọc OCSF. Kiểm bằng JSON Schema trong CI vẫn thuộc 06.4 việc mở 14. | Mục 8.2 | Dev backend | Bước 5 |
| 8 | **Bản cài và Máy.** Thực thể mặc định là bản cài, vì sự kiện chỉ có `agent_id`. Máy cài lại Agent trong ngày sẽ có hai cảnh báo. Alert Management có thể nối hai bản cài về một Máy khi hiển thị. **Đã giải quyết** (người dùng, 22/12/2026, khi duyệt 06.19): vẫn là hai cảnh báo; bộ lọc theo Máy của trang Cảnh báo hiện cả hai (06.19 mục 6.2). | Mục 8.1 | Dev backend | Khi viết 06.19 |
| 9 | **Trần số luật và kích thước thật.** Các trần ở mục 4.2 và 4.7 suy từ máy phát triển và dữ liệu tổng hợp. **Đo ngày 24/12/2026** (ticket 20, mục 4.7): trần 200 và 50 đã đo qua cả đường thật trên máy phát triển và giữ nguyên. Còn mở: đo trên máy lab của R7 với kho đầy 7 ngày, và các trần kết quả của mục 4.2 vì tải thử chưa chạm trần ngày. | R7 (03c) | Dev backend | Bước 9 |
| 10 | **Ngưỡng đếm trên 500.** Câu đếm trả và lưu từng sự kiện của cửa sổ, nên N bị giới hạn ở 500. Luật cần ngưỡng hàng nghìn, ví dụ quét cổng, phải có cách đếm không lưu từng sự kiện. **Đã chốt** (người dùng, 22/12/2026): giữ trần 500 cho Phase 3. Còn mở: cách đếm cho ngưỡng lớn hơn. | Mục 3.3, 4.2 | Dev backend | Khi có luật cần tới |
| 11 | **Đối tượng theo từng lớp sự kiện.** Câu lọc và câu đếm phải trả đối tượng (`observables`) và `disposition_id`. Cần bảng trường nguồn của từng lớp OCSF, ví dụ tệp nằm ở `file` hay `process.file`, rồi đo lại thời gian của lô 50 luật. **Đã giải quyết** (23/12/2026) cho câu lọc: bảng ở mục 4.4, số đo ở mục 4.7. Câu đếm dùng chung bảng này (23/12/2026, bước 6). | Mục 4.4, 4.5, 8.2 | Dev backend | Bước 5 |
| 12 | **Chứng chỉ nội bộ hai chiều.** Từ bước 7, Detection engine vừa gọi Agent Management vừa nhận lời gọi của API Gateway. `internal/platform/mtls` chỉ nhận chứng chỉ có một mục đích: client hoặc server. **Đề xuất của người viết, chưa chốt:** cấp hai cặp khoá trong hai thư mục, giữ quy tắc một mục đích, để lộ khoá của phía nhận không dùng được để gọi Agent Management. **Đã chốt** (người dùng, 23/12/2026): theo đề xuất này. Đã có mã (ticket 08). | Mục 10 · [ADR 0008](../adr/0008-tach-ca-agent-va-ca-noi-bo.md) | Dev backend | Bước 7 |
| 13 | **Dọn dẹp mỗi giờ chưa thuộc bước nào.** Mục 5 quy định xoá `rule_match`, `alert_outbox`, `alert_group`, `scan_task` và `rule_day` theo hạn, nhưng mục 14 và các ticket Phase 3 không giao việc này cho ai. Chưa có nó thì năm bảng chỉ tăng. **Đề xuất của người viết, chưa chốt:** làm ở bước 8, cùng khoảng trống và chạy thử, vì hạn xoá của `scan_task` và của kết quả chạy thử phụ thuộc hai phần đó. **Đã chốt** (người dùng, 23/12/2026): làm trong đợt 2, ở ticket 12. Đã có mã (23/12/2026, ticket 12): `cleanup_test.go`. | Mục 5, 9, 14 | Người dùng | Trước khi chạy lab dài ngày |
| 14 | **Vòng gửi outbox thử lại không giới hạn.** Với lỗi tạm thời, engine thử lại mãi vì bỏ một bản tin là mất một cảnh báo. `CODING_STANDARDS.md` mục "Thử lại và consumer" yêu cầu mỗi vòng thử lại có giới hạn, trừ các ngoại lệ đã chốt. **Đề xuất của người viết, chưa chốt:** thêm vòng này vào danh sách ngoại lệ đã chốt của `CODING_STANDARDS.md`, với điều kiện bản ghi không bao giờ gửi được đã tách ra trước vòng (mục 9). **Đã chốt** (người dùng, 23/12/2026): theo đề xuất, đã thêm vào `CODING_STANDARDS.md`. | Mục 9 | Người dùng | Khi review đợt 1 |
| 15 | **Đồng hồ kho lùi mà không luật nào đang quét thấy.** Mỗi lượt chỉ so mốc an toàn với mốc của lô mình nhận. Luật đang tạm dừng, hoặc còn bị tiến trình đã chết giữ, có mốc cao hơn các luật đang chạy thì bước lùi trôi qua mà không ai lùi mốc, và luật đó bỏ sót sự kiện ghi trong khoảng ấy. **Đề xuất của người viết, chưa chốt:** khi nhận việc, so mốc an toàn với mốc cao nhất của mọi luật, không chỉ mốc của lô. **Đã chốt** (người dùng, 23/12/2026): theo đề xuất, sửa trước khi làm nút tạm dừng, ở ticket 10. Đã sửa (23/12/2026, ticket 10): `TestRewindSeesTheHighestMark`. Vòng canh đồng hồ và phép so trước khi bật hay chạy lại **đã chốt** (người dùng, 24/12/2026). | Mục 4.1, 6.1, 6.4 | Người dùng | Trước khi có nút tạm dừng luật |
| 16 | **Cảnh báo không mở được luật.** Hai trường hợp: (a) luật SOC đã xoá không còn trong `ListRules`, `GetRule` trả `NOT_FOUND`, nên cảnh báo cũ của nó mở ra báo không tìm thấy; (b) cảnh báo "Hệ thống" không có liên kết, gồm cả cảnh báo của luật "Tình trạng phát hiện" khi có ở ticket 14. **Đề xuất của người viết, chưa chốt:** (a) `GetRule` trả cả luật đã xoá kèm dấu đã xoá, vì cảnh báo cũ cần truy vấn đã sinh ra nó; (b) ticket 14 cho bản tin một cách phân biệt cảnh báo có luật trong Detection engine. Phần (b) **Đã chốt** (người dùng, 24/12/2026), ticket 14: cảnh báo tình trạng về một luật ghi thực thể `edr.rule_id` và Console mở luật theo thực thể đó. | Mục 3.2, 10 | Người dùng | (a) trước ticket 09; (b) ticket 14 |
| 17 | **Khoảng trống được quét khi luật đang Chạy thử thì không sinh cảnh báo.** Kết quả ghi theo chế độ lúc quét (mục 7). Luật đang Bật để lại khoảng `failed`, người trực chuyển nó sang Chạy thử để sửa cho an toàn, sửa xong thì đoạn được quét lại ngay, kết quả chỉ vào sổ chạy thử và đoạn thành "Đã quét". Bật lại thì không còn cảnh báo lẫn khoảng trống. Khoảng `released` cũng vậy. Console đã nói đúng việc này. Đề xuất: khoảng trống sinh ra khi luật đang Bật thì chỉ quét khi luật đang Bật; lúc luật Chạy thử nó nằm chờ và vẫn tính vào "chưa quét". **Đã chốt** (người dùng, 24/12/2026): làm theo đề xuất; mục 7, cột `alert_only`. | Mục 7 · review đợt 2 | Người dùng | Trước khi bật luật thật |
| 18 | **Số đếm không lọc theo phạm vi nhóm.** `matches`, `alerts` của lượt thử và "Khớp hôm nay" tính trên mọi nhóm Máy (mục 11), nên tài khoản chỉ được xem một số nhóm đoán được sự kiện của nhóm khác bằng cách thử truy vấn hẹp rồi đọc số đếm. Nay chỉ tài khoản lab bị giới hạn nhóm. Đề xuất: lọc số đếm theo phạm vi người gọi trước khi mở giới hạn nhóm cho tài khoản thật. **Đã chốt** (người dùng, 24/12/2026): lọc ngay trong đợt 2; mục 10. | Mục 11 · review đợt 2 | Người dùng | Trước khi giới hạn nhóm cho tài khoản thật |
| 19 | **Tài khoản bị giới hạn nhóm không thấy cảnh báo tình trạng.** Cảnh báo tình trạng không có Máy, nên theo phạm vi của cảnh báo "Hệ thống" chỉ tài khoản xem mọi nhóm thấy. Người trực bị giới hạn nhóm không biết luật đang lỗi hay chậm. Đề xuất: tài khoản có `rules.read` xem được cảnh báo tình trạng, vì chúng không mang dữ liệu của Máy nào. **Đã chốt** (người dùng, 24/12/2026): xem được, không đổi được trạng thái; mục 8.3. | Mục 8.3 · [06.19](19-alert-management.md) · review đợt 2 | Người dùng | Trước khi giới hạn nhóm cho tài khoản thật |
| 20 | **Đổi sang Chạy thử lúc còn phần chưa đọc.** Khoảng trống `failed` chỉ có sau 10 lần lỗi liên tiếp (chừng 4 đến 8 phút). Người trực chuyển luật đang lỗi, hoặc đang chậm lịch, từ Bật sang Chạy thử trước lúc đó thì phần chưa đọc được đọc ở chế độ Chạy thử: không có cảnh báo, không có khoảng trống. **Đề xuất của người viết, chưa chốt:** lúc đổi Bật sang Chạy thử mà mốc của luật còn chậm hơn mốc an toàn quá một chu kỳ cộng 60 giây thì ghi phần đó thành khoảng trống `alert_only` rồi đưa mốc tới hiện tại. | Mục 7 · khi làm việc mở 17 | Người dùng | Trước khi bật luật thật |
| 21 | **Vòng tạo hai luật chuyển thẳng thử lại không giới hạn.** `CODING_STANDARDS.md` đòi vòng thử lại có giới hạn, trừ các ngoại lệ đã chốt. Dừng vòng này thì tới lần khởi động sau không phát hiện nào của Agent thành cảnh báo, và nó không xử lý bản ghi nào để một bản hỏng chặn lại. Đề xuất: ghi thành ngoại lệ thứ năm. **Đã chốt** (người dùng, 24/12/2026): theo đề xuất, đã thêm vào `CODING_STANDARDS.md`. | Mục 3.4 · review đợt 3 | Người dùng | Khi duyệt đợt 3 |

## 16. Gói luật (Phase 6): mục tiêu và ranh giới

**Trạng thái của mục 16–31:** đã duyệt (tự duyệt, 30/12/2026). Đã có mã của ticket 22 (mục 18–22, phần xem trước và áp dụng của mục 24 và 25) và ticket 24 (mục 23, phần gỡ và trang Luật của mục 24 và 25); ticket 23 đã kiểm việc lên phiên bản. Phần cần lab làm ở ticket 35 của [Phase 6](../../.scratch/phase-6-cap-nhat-bao-cao/spec.md).

Gói luật là một tệp do bên phát hành ký, chứa nhiều luật. Update Service nhận, kiểm chữ ký số và cất tệp ([06.20](20-update-service.md)). Từ mục này là phần của Detection engine:

- Administrator xem trước luật nào thêm, đổi, bỏ, rồi mới bấm **Áp dụng**.
- Lên phiên bản mới thì luật đang chạy vẫn chạy, không hở đoạn nào.
- Gỡ cả gói bằng một thao tác. SOC Analyst nhân bản luật trong gói để sửa.

**Phần dễ sai nhất** là áp dụng khi người khác cũng đang đổi luật (mục 21, 22), và biết ai đã tạm dừng một luật để lần nhập sau xử lý đúng (mục 21.2).

**Ngoài phần này:** ký và nhập gói, xoá gói Detection engine chưa giữ (06.20); chuyển cả loạt luật từ Chạy thử sang Bật (việc mở ở mục 30).

### 16.1 Quyết định đã chốt

**Đã chốt** (người dùng, 29/12/2026).

| Q | Nội dung dùng ở đây | Mục |
| --- | --- | --- |
| 7 | Gói chỉ dùng ngôn ngữ pipe, không có luật SQL | 18, 19 |
| 8 | Luật mới vào Chạy thử, luật có sẵn giữ chế độ, luật bị bỏ thì Tạm dừng. Xem trước ba danh sách rồi mới áp dụng | 21 |
| 13 | Chỉ Administrator nhập và áp dụng. SOC Analyst vẫn đổi chế độ luật trong gói. Cả ba vai trò xem được | 24 |
| 23 | Nhiều gói, mỗi gói có tên. Luật mới lấy chỗ theo thứ tự trong gói, hết chỗ thì vào Nháp, bản xem trước nói rõ số này | 21 |
| 33 | Gói luật tối đa 20 MB. Gỡ gói thì mọi luật của gói Tạm dừng | 18, 23 |
| 35 | Áp dụng 200 luật trong 1 phút, luật đang chạy không hở đoạn nào | 22 |

### 16.2 Các điểm duyệt cùng LLD

**Đã chốt** (tự duyệt, 30/12/2026): cả bảy điểm, theo cột Đề xuất.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ1 | Luật **mới** là luật không có trong phiên bản đang áp dụng. Luật từng bị bỏ nay trở lại, hay luật của gói đã gỡ rồi nhập lại, cũng vào Chạy thử như luật mới, và đoạn lúc nó nằm ngoài gói ghi là đã bỏ qua. Riêng luật do SOC tạm dừng thì vẫn Tạm dừng (mục 21.2) | Gỡ rồi nhập lại thì cả gói nằm im ở Tạm dừng, SOC phải chạy lại từng luật. Để đoạn đó chờ người quyết thì gói 250 luật nhập lại sau một tuần sinh 250 cảnh báo "dữ liệu hết hạn" mỗi ngày (mục 7) |
| Đ2 | Luật **Nháp** không còn trong gói thì vẫn là Nháp: nó chưa từng chạy và không tạm dừng được (mục 3.2). Trang Luật mặc định không liệt kê các luật này, mà ghi có bao nhiêu luật như vậy kèm nút hiện ra (mục 24.2) | Mỗi gói bị gỡ để lại tới hàng nghìn luật Nháp, lẫn vào luật đang dùng trên trang Luật |
| Đ3 | Luật đang chạy mà bản mới đổi loại (lọc thành đếm) khi loại mới đã hết chỗ thì Tạm dừng, và tự về chế độ cũ ở lần áp dụng có chỗ, nếu từ đó vẫn ở trong gói. Bản xem trước nêu tên từng luật như vậy | Hoặc vượt trần và mọi luật cùng trễ, hoặc cả gói không áp dụng được |
| Đ4 | Luật có nội dung không đổi thì không thêm phiên bản và không bị đụng tới | Mỗi lần nhập làm mọi luật đọc lại lát đang dở, và lịch sử phiên bản đầy bản giống nhau |
| Đ5 | Bất kỳ luật nào có câu truy vấn được thêm hay đổi thì bản xem trước thành cũ. Danh sách IoC đổi thì không tính | Nguồn IoC cập nhật liên tục, nên bản xem trước luôn cũ và không bao giờ áp dụng được |
| Đ6 | Mỗi gói tối đa 2.000 luật. Trang Luật chuyển sang phân trang, 100 luật mỗi trang (mục 24.2) | `ListRules` đang trả mọi luật trong một phản hồi. Khoảng 2.700 luật cỡ thường là vượt 4 MiB của gRPC và cả trang không mở được |
| Đ7 | Mỗi lần áp dụng hay gỡ ghi **một** dòng kiểm toán, kèm danh sách luật đã bắt đầu chạy và luật bị dừng (mục 24.3) | Một lần nhập ghi tới 2.000 dòng, che mọi việc khác trên trang Kiểm toán |

## 17. Ví dụ xuyên suốt của gói luật

Ngày 12/01, giờ Việt Nam, nối tiếp ví dụ của [06.20 mục 2](20-update-service.md#2-ví-dụ-xuyên-suốt). Đang chạy 150 luật lọc và 10 luật đếm của SOC.

1. 09:50 Detection engine nhận gói `windows-co-ban` 3.0.0 gồm 200 luật lọc. Trang ghi "Chờ xem trước".
2. 09:55 `quantri` bấm **Xem trước**: thêm 200 luật, trong đó 50 luật đầu Chạy thử và 150 luật Nháp vì chỉ còn 50 chỗ.
3. 09:58 `phantich` bật một luật SOC. `quantri` bấm **Áp dụng** thì trang báo "Luật đã đổi từ lúc xem" và tải lại bản xem trước: nay 49 Chạy thử, 151 Nháp.
4. 10:00 `quantri` bấm **Áp dụng**. Vài giây sau trang ghi "Đang dùng".
5. Hai tuần sau, `phantich` đã bật 30 luật, tạm dừng luật `rdp-lien-tuc`, và nhân bản `certutil-tai-tep` ra một luật SOC.
6. 10:00 ngày 26/01, 3.1.0 tới: thêm 5 luật, đổi 12, bỏ 3. Luật đang Bật vẫn Bật, `rdp-lien-tuc` vẫn Tạm dừng dù nội dung mới, 3 luật bị bỏ thành Tạm dừng, bản nhân bản không đổi. 3.0.0 tự rời kho.
7. Tháng 3, `quantri` gỡ gói. Mọi luật của gói đang chạy thành Tạm dừng, cảnh báo cũ vẫn mở được luật.

## 18. Tệp `rules.json` và danh tính của luật

```json
{
  "format": 1,
  "rules": [
    {
      "key": "certutil-tai-tep",
      "name": "Tải tệp bằng certutil",
      "description": "Xem dòng lệnh và tiến trình cha.",
      "query": "class_uid=1007 activity_id=1 process.cmd_line=\"*certutil*\" process.cmd_line=\"*urlcache*\"",
      "every_seconds": 1,
      "window_seconds": 0,
      "alert_per_event": false,
      "entity_fields": [],
      "group_seconds": 86400,
      "cooldown_seconds": 300,
      "severity_id": 4,
      "risk_score": 70,
      "attack": ["T1105"]
    }
  ]
}
```

- `key` là mã luật do bên phát hành đặt, dạng `[a-z0-9][a-z0-9-]{0,63}`, không trùng trong tệp. **Tên gói cộng mã luật là danh tính của luật qua mọi phiên bản**: đổi `key` là bỏ luật cũ và thêm luật mới.
- Mười hai trường còn lại cùng tên và cùng luật kiểm với thân REST tạo luật (mục 10), nên đi qua đúng hàm `checkContent`. **Phải có đủ cả mười ba trường**: thiếu một số mà server tự điền thì luật chạy khác ý bên phát hành.
- Thứ tự trong `rules` là thứ tự lấy chỗ (mục 21.3).
- Khuôn đổi thì tăng `format`. Server cũ gặp số lạ thì từ chối cả gói, không đoán.

**`rule_id`** là UUIDv5 của chuỗi `<tên gói>/<key>`, với namespace là một hằng số trong mã. Vì vậy khôi phục database, hay gỡ rồi nhập lại, vẫn cho cùng ID, và cảnh báo cũ vẫn mở đúng luật. Tên gói không chứa `/` nên hai cặp khác nhau không ra cùng một chuỗi.

**Cách đọc tệp**

1. Kiểm toàn tệp là UTF-8, rồi đọc lướt một lượt lấy `format`, nằm trước hay sau `rules` đều được. Ngoài hai trường này, tệp không được có trường nào khác ở ngoài cùng.
2. Đọc mảng `rules` từng phần tử một và dừng ở phần tử thứ 2.001. Đọc cả mảng một lần thì tệp 20 MiB toàn `{}` thành hàng triệu luật trong RAM.
3. Mỗi luật đọc từng cặp tên và giá trị. Bộ đọc JSON của Go vào struct thì coi `Query` và `query` là một, còn vào map thì lặng lẽ lấy giá trị sau cùng của trường viết hai lần. `null` cũng phải bắt riêng: Go coi nó là giá trị rỗng, nên `"severity_id": null` sẽ thành "lấy mức độ từ sự kiện".

Một luật sai thì **từ chối cả gói**, nhưng vẫn kiểm hết các luật để liệt kê đủ lỗi:

| `code` | `rule_key` | Khi nào |
| --- | --- | --- |
| `RULES_FILE_INVALID` | rỗng | Không phải UTF-8 hay JSON, thiếu, thừa hoặc trùng trường ở ngoài cùng, sai kiểu, có chữ thừa ở cuối |
| `RULES_FORMAT_UNSUPPORTED` | rỗng | `format` khác 1 |
| `RULES_EMPTY`, `RULES_TOO_MANY` | rỗng | Không có luật nào; quá 2.000 luật (Đ6) |
| `KEY_INVALID` | rỗng, `detail` ghi "luật thứ 17" | Thiếu `key` hoặc sai khuôn |
| `KEY_DUPLICATE` | mã luật | Mã đã có ở một luật đứng trước |
| `FIELD_UNKNOWN`, `FIELD_DUPLICATE`, `FIELD_TYPE` | mã luật | Có trường lạ; một trường viết hai lần; giá trị sai kiểu, `null`, số âm, số lẻ hoặc số quá 32 bit |
| `REQUIRED`, `TOO_LONG`, `OUT_OF_RANGE`… | mã luật | Mã của `checkContent`, `detail` bắt đầu bằng tên trường |
| Mã của `pipe`, ví dụ `CHARACTER_INVALID` | mã luật | Câu truy vấn sai, `detail` ghi vị trí |

`problem_count` đếm **số luật sai**, không đếm số lỗi. Lỗi của cả tệp (bốn mã có `rule_key` rỗng ở ba dòng đầu) thì chỉ trả đúng một dòng đó, `problem_count` là 1 và `rule_count` là 0. Danh sách cắt theo 06.20: 100 dòng, 32 KiB, `detail` 200 ký tự. `detail` có thể nhắc tên trường lạ trong tệp, nên ký tự điều khiển được thay bằng `?`: PostgreSQL không lưu được ký tự NUL.

## 19. Dữ liệu của gói luật

Migration `00008_goi_luat.sql`.

```sql
-- Gói luật có ký của Phase 6 (LLD 06.16 mục 16 tới 31): gói đang giữ, khoá đang tin, và luật nào thuộc gói nào.
-- +goose Up
-- ALTER chờ khoá độc quyền; quá 5 giây thì bỏ, không chặn các lượt quét đang xếp hàng sau.
SET LOCAL lock_timeout = '5s';

-- Gói luật Detection engine đang giữ. Một dòng cho mỗi nội dung: tên, phiên bản và mã nội dung cùng định danh.
CREATE TABLE rule_package (
  name             text NOT NULL CHECK (name ~ '^[a-z0-9][a-z0-9-]{0,63}$'), -- Tên gói, ví dụ windows-co-ban.
  version          integer[] NOT NULL CHECK (cardinality(version) = 3 AND 0 <= ALL (version) AND 999999 >= ALL (version)), -- Ba số. Dạng mảng thì PostgreSQL so 3.10.0 lớn hơn 3.9.0; dạng chữ thì ngược lại.
  manifest_sha256  bytea NOT NULL CHECK (octet_length(manifest_sha256) = 32), -- Mã nội dung.
  package_id       uuid NOT NULL UNIQUE, -- Lần nhập gần nhất ở Update Service. Đổi khi gói được nhập lại, nên không làm khoá chính.
  key_ids          text[] NOT NULL CHECK (cardinality(key_ids) > 0), -- Mã khoá đã ký gói, theo lần báo gần nhất.
  title            text NOT NULL, -- Tên cho người đọc.
  released_at      timestamptz NOT NULL, -- Giờ phát hành trong manifest.
  imported_by_name text NOT NULL, -- Người nhập ở lần giao nội dung; rỗng khi Update Service nhận lại gói từ kho.
  received_at      timestamptz NOT NULL DEFAULT now(), -- Lúc Detection engine nhận nội dung.
  state            text NOT NULL CHECK (state IN ('pending', 'rejected', 'applied')), -- Chờ xem trước, bị từ chối, đang dùng.
  rules_json       bytea, -- Nguyên tệp rules.json. Chỉ giữ khi chờ xem trước: áp dụng xong thì nội dung nằm ở rule_version.
  rule_count       integer NOT NULL CHECK (rule_count >= 0), -- Số luật trong tệp; 0 khi không đọc được tệp.
  problems         jsonb NOT NULL DEFAULT '[]', -- Mảng {rule_key, code, detail} của các luật sai, đã cắt ở 100 dòng và 32 KiB.
  problem_count    integer NOT NULL DEFAULT 0, -- Tổng số luật sai trước khi cắt.
  applied_at       timestamptz, -- Lúc áp dụng.
  applied_by_name  text, -- Người áp dụng, để hiện trên trang. ID người đó nằm ở kiểm toán.
  PRIMARY KEY (name, version, manifest_sha256),
  CHECK ((state = 'pending') = (rules_json IS NOT NULL)),
  CHECK ((state = 'rejected') = (problem_count > 0)),
  CHECK ((state = 'applied') = (applied_at IS NOT NULL)),
  CHECK ((applied_at IS NULL) = (applied_by_name IS NULL))
);
-- Mỗi tên nhiều nhất một phiên bản đang dùng.
CREATE UNIQUE INDEX rule_package_one_applied ON rule_package (name) WHERE state = 'applied';

-- Các lần nhập đã bị gỡ hoặc bị bản khác thay. Update Service hỏi tới thì trả REMOVED để nó xoá tệp.
CREATE TABLE rule_package_removed (
  package_id uuid PRIMARY KEY, -- Nhập lại là một mã mới. Mã cũ vẫn có thể tới lần nữa khi database Update Service bị lùi, nên mọi câu ghi vào đây dùng ON CONFLICT DO NOTHING.
  removed_at timestamptz NOT NULL DEFAULT now()
);

-- Các khoá gói luật đang tin, theo lần báo gần nhất. Đúng một dòng. Mọi giao dịch ghi về gói luật khoá dòng này,
-- nên nhận, áp dụng, gỡ và báo tình trạng không chạy chồng nhau.
CREATE TABLE rule_package_trust (
  only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row), -- Khoá chính chỉ nhận true, nên không có dòng thứ hai.
  key_ids  text[] NOT NULL DEFAULT '{}' -- Rỗng: chưa lần báo nào, hoặc server không còn khoá nào. Cả hai đều không cho áp dụng.
);
INSERT INTO rule_package_trust DEFAULT VALUES;

ALTER TABLE rule
  ADD COLUMN package_name      text, -- Gói sinh ra luật; NULL với luật SOC và luật hệ thống. Giữ nguyên khi gói bị gỡ.
  ADD COLUMN package_key       text, -- Mã luật trong gói.
  ADD COLUMN package_version   text, -- Phiên bản gói gần nhất có luật này.
  ADD COLUMN package_present   boolean NOT NULL DEFAULT false, -- Phiên bản đang áp dụng còn luật này. false: đã bị bỏ, hoặc gói đã gỡ.
  ADD COLUMN package_pause     text CHECK (package_pause IN ('no_slot', 'left')), -- Vì sao hệ thống tạm dừng luật. no_slot: đổi loại mà hết chỗ. left: bị bỏ khỏi gói, hoặc gói bị gỡ.
  ADD COLUMN package_pause_seq bigint, -- change_seq ngay sau lần tạm dừng đó. Còn bằng change_seq nghĩa là từ đó chưa ai đổi luật.
  ADD CONSTRAINT rule_package_columns_check CHECK (
    (package_name IS NULL) = (package_key IS NULL) AND (package_name IS NULL) = (package_version IS NULL)
    AND (package_name IS NULL OR source = 'vendor') AND (package_name IS NOT NULL OR NOT package_present)
    AND (package_pause IS NULL) = (package_pause_seq IS NULL));
-- Đọc mọi luật của một gói, và lọc trang Luật theo gói.
CREATE UNIQUE INDEX rule_in_package ON rule (package_name, package_key) WHERE package_name IS NOT NULL;

-- Trang Luật đếm khoảng trống của từng luật. Không có chỉ mục này thì mỗi luật đọc cả bảng: 10.000 luật mất hơn 2 giây.
CREATE INDEX scan_task_gaps ON scan_task (rule_id) WHERE kind = 'gap';

-- Phiên bản gói đã mang nội dung này tới; NULL với phiên bản do SOC tạo.
ALTER TABLE rule_version ADD COLUMN package_version text;
-- Bỏ giá trị sql (Q7). Chưa mã nào từng ghi giá trị này.
ALTER TABLE rule_version DROP CONSTRAINT rule_version_language_check;
ALTER TABLE rule_version ADD CONSTRAINT rule_version_language_check CHECK (language IN ('pipe', 'none', 'ioc'));

REVOKE ALL ON rule_package, rule_package_removed, rule_package_trust FROM PUBLIC, detection_engine_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON rule_package TO detection_engine_runtime;
GRANT SELECT, INSERT ON rule_package_removed TO detection_engine_runtime; -- Không sửa, không xoá: quên một lần gỡ thì gói đã gỡ quay lại.
GRANT SELECT, UPDATE ON rule_package_trust TO detection_engine_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE rule_version DROP CONSTRAINT rule_version_language_check;
ALTER TABLE rule_version ADD CONSTRAINT rule_version_language_check CHECK (language IN ('pipe', 'sql', 'none', 'ioc'));
ALTER TABLE rule_version DROP COLUMN package_version;
-- Luật của gói ở lại như luật vendor thường và vẫn chạy. Nâng lại rồi áp dụng gói thì chúng được nhận ra theo rule_id.
-- Phải áp dụng lại đúng phiên bản đã dùng trước, rồi mới lên bản mới: luật mà bản mới đã bỏ thì không còn gì cho biết nó
-- từng thuộc gói, nên sẽ chạy mãi. Dấu "hệ thống tạm dừng" cũng mất: luật như vậy đứng Tạm dừng tới khi SOC chạy lại,
-- còn luật Nháp thì vào Chạy thử nếu có chỗ, như luật mới. Vì vậy lùi bản thật thì không chạy Down (mục 27).
ALTER TABLE rule DROP CONSTRAINT rule_package_columns_check;
DROP INDEX rule_in_package;
ALTER TABLE rule DROP COLUMN package_name, DROP COLUMN package_key, DROP COLUMN package_version,
  DROP COLUMN package_present, DROP COLUMN package_pause, DROP COLUMN package_pause_seq;
DROP INDEX scan_task_gaps;
DROP TABLE rule_package_trust, rule_package_removed, rule_package;
```

- **Ai đã tạm dừng luật.** "Hệ thống tạm dừng" nghĩa là `mode = 'paused'` và `package_pause_seq = change_seq`; `package_pause` nói lý do. Mọi lần đổi luật đều tăng `change_seq`, nên SOC đụng vào luật là dấu này tự hết hiệu lực. `SetMode` không phải sửa, và bản Detection engine cũ cũng không làm sai dấu.
- **Dọn dữ liệu.** Áp dụng thì xoá các bản cũ hơn của cùng tên (mục 22). `rule_package_removed` giữ mãi, mỗi năm vài trăm dòng. Luật của gói không bao giờ bị xoá.
- Cột mới có giá trị mặc định hằng số nên PostgreSQL không ghi lại bảng. Các `CHECK` mới và chỉ mục mới quét `rule`, `rule_version` và `scan_task`, mỗi bảng chỉ vài nghìn dòng, nên không cần tệp `CONCURRENTLY` riêng.

## 20. Nhận gói từ Update Service

Hai RPC và thông điệp nằm ở [06.20 mục 9.4](20-update-service.md#94-update-service--detection-engine-rule_packageproto). Cả hai kiểm yêu cầu trước: UUID, tên, ba số, mã nội dung 32 byte, mỗi gói có 1 tới 4 mã khoá dạng 16 ký tự hex, trùng tên và phiên bản, trùng `package_id`, quá 200 gói; `PutRulePackage` kiểm thêm `title`, `released_at`, `rules_json` rỗng hay quá 20 MiB. Sai, hoặc PostgreSQL trả lỗi lớp 22 hay 23, thì trả `INVALID_ARGUMENT` và không ghi gì: gửi lại cũng vô ích.

**`SyncRulePackages`** chạy bốn câu trong một giao dịch. `$1` là danh sách gói dạng JSON, `$2` là các mã khoá đang tin. Cả hai đều có thể rỗng: kho chưa có gói, hoặc khoá cuối cùng vừa bị gỡ. Go nhận danh sách rỗng thành `nil`, tức `null` của JSON và `NULL` của SQL; các câu dưới đây chịu được cả hai. Nếu lỗi ở đây thì khoá đã lộ vẫn được tin.

```sql
-- Khoá cửa chung của mọi giao dịch về gói luật.
SELECT key_ids FROM rule_package_trust FOR UPDATE;

-- Lưu danh sách khoá đang tin; giống bản đang có thì không ghi, vì câu này chạy mỗi phút.
UPDATE rule_package_trust SET key_ids = coalesce($2::text[], '{}') WHERE key_ids IS DISTINCT FROM coalesce($2::text[], '{}');

-- Gói đang giữ nhận mã lần nhập và mã khoá mới nhất. Nhờ vậy nút Gỡ gắn đúng lần nhập hiện tại, và gói được ký thêm
-- bằng khoá mới lại áp dụng được. Gói vắng trong danh sách thì không đổi.
UPDATE rule_package p SET package_id = s.package_id, key_ids = s.key_ids
FROM jsonb_to_recordset(coalesce(NULLIF($1::jsonb, 'null'), '[]')) AS s(package_id uuid, name text, version integer[], manifest_sha256 text, key_ids text[])
WHERE p.name = s.name AND p.version = s.version AND p.manifest_sha256 = decode(s.manifest_sha256, 'hex')
  AND (p.package_id, p.key_ids) IS DISTINCT FROM (s.package_id, s.key_ids);

-- Tình trạng từng gói. Thứ tự các nhánh WHEN đúng bằng năm bước ở 06.20 mục 8.3; đổi thứ tự là xoá nhầm gói.
SELECT s.package_id,
  CASE
    WHEN held.state = 'applied' THEN 'applied'                                        -- Bước 1: đang dùng đúng nội dung này.
    WHEN used.version > s.version AND used.key_ids && trust.key_ids THEN 'removed'     -- Bước 2: đã có bản mới hơn, khoá còn tin.
    WHEN held.state IS NOT NULL THEN held.state                                        -- Bước 3: pending hoặc rejected.
    WHEN gone.package_id IS NOT NULL THEN 'removed'                                    -- Bước 4: lần nhập này đã bị gỡ hay bị thay.
    ELSE 'needed'                                                                      -- Bước 5: chưa có nội dung.
  END AS state,
  coalesce(held.problems, '[]') AS problems, coalesce(held.problem_count, 0) AS problem_count
FROM jsonb_to_recordset(coalesce(NULLIF($1::jsonb, 'null'), '[]')) AS s(package_id uuid, name text, version integer[], manifest_sha256 text)
CROSS JOIN rule_package_trust trust
LEFT JOIN rule_package held ON held.name = s.name AND held.version = s.version AND held.manifest_sha256 = decode(s.manifest_sha256, 'hex')
LEFT JOIN rule_package used ON used.name = s.name AND used.state = 'applied'
LEFT JOIN rule_package_removed gone ON gone.package_id = s.package_id;
```

**`PutRulePackage`**

1. Đọc và kiểm tệp (mục 18) ngoài giao dịch.
2. Mở giao dịch, khoá `rule_package_trust`, rồi chạy câu nhận mã lần nhập và câu tình trạng ở trên cho riêng gói này. Khác `needed` thì trả luôn tình trạng đó và không ghi. Nhờ vậy gửi lại cho cùng kết quả, và lần gửi tới muộn không làm sống lại gói vừa bị gỡ.
3. Xoá các bản **bị từ chối** cũ hơn của cùng tên, và ghi `package_id` của chúng vào `rule_package_removed` (`ON CONFLICT DO NOTHING`). Không ai dùng được chúng nữa, giữ lại thì danh sách dài mãi; không ghi thì lượt báo sau chúng lại được giao tới.
4. Thêm dòng `pending` kèm `rules_json`, hoặc dòng `rejected` kèm danh sách luật sai.

Bị từ chối thì các bản khác của cùng tên, kể cả bản đang dùng, không đổi.

Đọc tệp là việc tốn RAM nhất, nên mỗi tiến trình chỉ có **hai chỗ đọc tệp**: một cho xem trước, một chung cho `PutRulePackage` và áp dụng. Tách ra để người chỉ được xem không làm chậm việc áp dụng. Lấy chỗ rồi mới đọc `rules_json`; lượt sau chờ tới hết hạn của chính nó rồi nhận `UNAVAILABLE`. Mỗi người chỉ có một lượt xem trước đang chạy hay đang chờ, lượt thứ hai nhận `RULE_PACKAGE_PREVIEW_BUSY`: không thì một người bấm liên tục là không ai khác xem trước được, mà không xem trước thì không áp dụng được.

## 21. Xem trước

Xem trước và áp dụng dùng chung **một hàm thuần** `planPackage`: vào là các luật trong gói và trạng thái luật hiện có, ra là việc sẽ làm với từng luật. Hàm không đọc database, nên hai bên không thể tính lệch nhau và so được bằng unit test.

### 21.1 Đọc trạng thái luật

Xem trước đọc trong một giao dịch chỉ đọc `REPEATABLE READ`, để luật, nội dung và gói đang dùng thuộc cùng một thời điểm. Áp dụng đọc sau khi đã khoá (mục 22) nên không cần.

```sql
-- Mọi luật có câu truy vấn. $1: tên gói; $2: rule_id tính từ các luật trong tệp.
-- Luật "Đối chiếu IoC" và luật không quét kho không có câu truy vấn: chúng không chiếm chỗ, và change_seq của luật IoC
-- tăng mỗi lần danh sách IoC đổi (Đ5).
SELECT r.rule_id, r.change_seq, r.mode, r.resume_mode,
  r.rule_id = ANY ($2::uuid[]) OR r.package_name IS NOT DISTINCT FROM $1 AS ours,          -- Luật của gói này, còn hay đã bỏ.
  r.package_present,                                                                       -- Có trong phiên bản đang áp dụng.
  CASE WHEN r.mode = 'paused' AND r.package_pause_seq = r.change_seq THEN r.package_pause END AS system_paused, -- Lý do hệ thống tạm dừng; NULL: không phải hệ thống, hoặc SOC đã đụng vào.
  v.window_seconds, v.every_seconds                                                        -- Loại luật, để tính chỗ.
FROM rule r JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
-- Luật Nháp của gói mà người vận hành giấu khi lùi bản (mục 27) vẫn được tính, nếu không lần áp dụng sau thêm trùng rule_id.
WHERE v.language = 'pipe' AND (r.deleted_at IS NULL OR r.package_name = $1 OR r.rule_id = ANY ($2::uuid[]))
ORDER BY r.rule_id;
```

Nội dung hiện tại của các luật `ours` đọc bằng `r.name` và `contentColumns` như trang Luật, để biết nội dung có đổi không. "Đổi" là khác một trong mười hai trường ở mục 18, sau khi chuẩn hoá.

### 21.2 Mỗi luật ra sao

"Có chỗ" nghĩa là còn dưới các trần ở mục 4.7: 200 luật lọc, 50 luật đếm, trong đó 10 luật đếm chạy dày.

| # | Luật | Sau khi áp dụng |
| --- | --- | --- |
| 1 | Có trong bản mới; chưa có dòng nào, hoặc đang Nháp mà bản đang dùng không có | Có chỗ: **Chạy thử**. Hết chỗ: **Nháp** |
| 2 | Có trong cả hai bản, đang Nháp | Giữ Nháp, kể cả khi nay còn chỗ; nội dung mới |
| 3 | Có trong bản mới, đang Chạy thử hoặc Bật, cùng loại | Giữ chế độ, nội dung mới. Không xin chỗ nên trần không chặn |
| 4 | Như dòng 3 nhưng cần một loại chỗ mà nó chưa giữ (lọc ↔ đếm, hoặc thành đếm chạy dày) | Có chỗ: giữ chế độ. Hết chỗ: hệ thống **Tạm dừng**, lý do `no_slot` (Đ3) |
| 5 | Có trong bản mới, SOC đã Tạm dừng | Giữ Tạm dừng, nội dung mới |
| 6 | Có trong bản mới, hệ thống đã tạm dừng với lý do `no_slot` | Có chỗ: chạy lại ở chế độ trước khi dừng (`resume_mode`), vì luật có sẵn thì giữ chế độ (Q8). Hết chỗ: vẫn Tạm dừng |
| 7 | Có trong bản mới, hệ thống đã tạm dừng với lý do `left` | Như luật mới (Đ1). Có chỗ: **Chạy thử**. Hết chỗ: vẫn Tạm dừng và giữ lý do `left`, nên lần sau có chỗ cũng theo dòng này |
| 8 | Có trong bản mới, nội dung không đổi | Chế độ theo dòng 1–7; không thêm phiên bản luật (Đ4) |
| 9 | Có trong bản đang dùng, không có trong bản mới, đang Chạy thử hoặc Bật | Hệ thống **Tạm dừng**, lý do `left` |
| 10 | Như dòng 9, đang Tạm dừng | Giữ nguyên. Nếu là hệ thống tạm dừng thì lý do thành `left` |
| 11 | Như dòng 9, đang Nháp | Giữ Nháp; trang Luật mặc định không liệt kê (Đ2) |
| 12 | Đã bị bỏ ở một bản trước rồi SOC cho chạy lại, bản mới vẫn không có | Không đụng tới |
| 13 | Luật SOC nhân bản từ luật trong gói | Không đụng tới: nó là luật nguồn `soc`, không mang tên gói |

- Luật bị bỏ vẫn mở được từ cảnh báo cũ, và SOC vẫn cho chạy lại được như mọi luật Tạm dừng. Trang ghi "Không còn trong gói".
- Dòng 6 chạy lại thì đoạn đã nghỉ thành khoảng trống chờ người quyết, như khi SOC bấm Chạy lại (mục 3.2, cam kết C4). Dòng 7 thì đoạn đó ghi thẳng là khoảng trống đã bỏ qua: Administrator đã chủ động ngừng dùng luật. Người trực vẫn thấy nó ở danh sách việc quét của luật và quét lại được bằng tay (mục 7). Luật từng hết chỗ rồi mới bị bỏ thì cả đoạn từ lúc hết chỗ cũng ghi như vậy; bản xem trước lần đó đã nêu tên nó.

### 21.3 Lấy chỗ

1. Đếm chỗ đang bị chiếm bởi mọi luật đang chạy, trừ luật ở dòng 9. Luật đang chạy có trong tệp chỉ trả loại chỗ mà nội dung mới không cần nữa: lọc thành đếm thì trả chỗ lọc, đếm chạy dày thành thưa thì trả chỗ chạy dày và vẫn giữ chỗ đếm.
2. Luật ở dòng 4 xin loại chỗ còn thiếu, theo thứ tự trong gói. Luật đếm thành chạy dày xét trước luật đổi loại, vì nếu bị dừng thì nó trả thêm một chỗ đếm. Luật không được chỗ thì trả mọi chỗ đang giữ.
3. Luật ở dòng 1, 6, 7 lấy chỗ sau cùng, theo thứ tự trong gói: luật đang chạy không nên mất chỗ vào tay luật mới. Luật nào hết chỗ thì bỏ qua và xét tiếp luật sau: hết chỗ luật lọc thì luật đếm đứng sau vẫn vào được.

Đang chạy nhiều hơn trần (sau khi trần bị hạ) thì coi như còn 0 chỗ, không tạm dừng luật nào để bù.

### 21.4 Mã bản xem trước

`preview_token` là SHA-256 của các dòng sau, nối bằng ký tự xuống dòng: tên, phiên bản và mã nội dung của gói; phiên bản, mã nội dung và tình trạng của mọi bản cùng tên đang giữ; rồi `rule_id` và `change_seq` của mọi dòng mà câu ở mục 21.1 trả, theo đúng thứ tự.

Áp dụng tính lại mã này trong giao dịch và so. Khác nghĩa là từ lúc xem có người thêm, sửa hay đổi chế độ một luật, áp dụng hay gỡ một gói, hoặc một phiên bản khác của gói này vừa tới; trang tải lại bản xem trước. Không lưu bản xem trước nào, nên nó không hết hạn và không phải dọn. Mã không phải bí mật: ai được xem gói đều nhận nó, còn quyền áp dụng xét riêng.

## 22. Áp dụng

Một giao dịch, tất cả hoặc không gì cả:

1. **Ngoài giao dịch:** đọc `rules_json` theo `package_id` rồi đọc tệp như mục 18. Bản server mới hơn có thể không nhận một luật mà bản cũ đã nhận; khi đó trả `RULE_PACKAGE_INVALID`.
2. Lấy khoá trần (`lockCaps`, mục 4.7), rồi khoá `rule_package_trust`. Từ đây không ai đổi chế độ, sửa luật, nhận gói hay gỡ gói được.
3. Đọc lại gói theo `package_id`. Phải còn `pending`, có ít nhất một khoá đang tin, và mới hơn bản đang dùng. **Bản đang dùng mà không khoá nào còn tin thì bỏ qua khi so**, để gói giả `999999.0.0` không chặn gói thật.
4. Đọc trạng thái luật, chạy `planPackage`, so `preview_token`. Rồi thêm ngay các dòng chưa ai đọc tới: `rule` mới (Nháp) và `rule_version` của mọi nội dung mới. Phần này chiếm gần hết thời gian và không chặn lượt quét nào, nên phải xong **trước** bước 5.
5. Khoá theo `rule_id` (`FOR NO KEY UPDATE`) **mọi** dòng `rule` có trong tệp hoặc bị bỏ, kể cả luật chỉ ghi lại `package_version`.
6. Có luật bắt đầu hay chạy lại (dòng 1, 6, 7) thì đọc mốc an toàn bằng `safeMark`, hạn 3 giây. Mọi luật dùng chung một mốc, nên chúng vào cùng một lô quét. Đồng hồ kho đã lùi thì xử lý và báo như khi đổi chế độ (mục 6.4). Không có luật nào như vậy thì không cần ClickHouse.
7. Khoá bằng **một câu**, theo `task_id`, dòng `live` và các khoảng trống `active`, `waiting` của mọi luật ở bước 5. Khoá dần từng luật thì khoá chéo với `rewind` và lượt đổi phạm vi chặn. Không khoá dòng đã đóng, vì lượt dọn xoá chúng không theo thứ tự nào. Rồi ghi theo bảng dưới; hai việc "Nội dung mới" và "Mọi luật trong tệp" mỗi việc một câu cho tất cả luật.
8. Xoá bản đang dùng cũ và mọi bản nhỏ hơn của cùng tên, ghi `package_id` của chúng vào `rule_package_removed` (`ON CONFLICT DO NOTHING`). Đổi gói này sang `applied`, bỏ `rules_json`.
9. Ghi kiểm toán, commit.

| Việc | `rule` | `scan_task` |
| --- | --- | --- |
| Luật chưa có dòng | Thêm dòng nguồn `vendor`, Nháp, phiên bản 1 kèm nội dung và `package_version` | Không có |
| Nội dung mới | Thêm `rule_version` kèm `package_version`; đổi `name`, `version` | Như `AddVersion`: `version_since` bằng mốc, đến hạn ngay, xoá số lần lỗi; khoảng trống đang quét cũng vậy |
| Bắt đầu chạy (dòng 1) | `mode = 'trial'`, `trialled_at` | Như `startRule`: thêm dòng `live` từ mốc an toàn |
| Chạy lại (dòng 6, 7) | Dòng 6: `mode = resume_mode`. Dòng 7: `mode = 'trial'` | Như `resumeRule`: mốc mới. Đoạn đã nghỉ thành khoảng trống `paused`: `waiting` ở dòng 6; ở dòng 7 là một dòng mới `skipped` kèm `finished_at`, không nối vào khoảng có sẵn. `extendGap` nay chỉ ghi `finished_at` cho `lost`, nên phải sửa |
| Tạm dừng (dòng 4, 9) | Như `pauseRule` | `stopped`, mốc đứng yên |
| Dòng 10 bởi hệ thống | `package_pause = 'left'` | |
| Mọi luật trong tệp | `package_name`, `package_key`, `package_version`, `package_present = true`, `deleted_at = NULL` | |
| Luật không còn trong tệp | `package_present = false`, `deleted_at = NULL` | |

"Nội dung mới", "Bắt đầu chạy", "Chạy lại" và "Tạm dừng" tăng `change_seq` như khi người dùng làm; các dòng khác thì không. Cuối cùng, mọi luật mà hệ thống đang tạm dừng theo kế hoạch được ghi lại `package_pause` và `package_pause_seq = change_seq`.

**Vì sao không hở đoạn nào.** Luật đang chạy lên phiên bản mới thì `scan_from` đứng yên. Lượt quét đang đọc bằng nội dung cũ không ghi được vì `change_seq` đã đổi (mục 6.2), nên lát đó được đọc lại bằng nội dung mới. Luật không đổi nội dung thì không bị đụng.

**Thứ tự khoá** nối tiếp thứ tự đang có: khoá trần → `rule_package_trust` → `rule` → `hold_snapshot` → `scan_task`. Bước 5 phải khoá đủ: khoá thêm một dòng `rule` sau khi đã giữ `scan_task` thì khoá chéo với lần ghi kết quả quét và lần đổi phạm vi chặn (mục 4.6, 6.2); bản mẫu bỏ sót chỗ này đã gặp lỗi đó. `safeMark` có thể lùi mốc của mọi luật, tức khoá mọi dòng `live`, nên phải chạy trước bước 7.

Trong lúc áp dụng, việc đổi chế độ và sửa luật phải chờ vài giây. **Từ bước 5 tới commit thì gần như mọi luật ngừng ghi kết quả**, kể cả luật SOC: mỗi lô quét trộn luật của nhiều nguồn, và chỉ có ba lượt quét chạy cùng lúc. Vì vậy phải ghi phần nặng ở bước 4. Đo với 2.000 luật đổi nội dung, trong đó 200 luật đang chạy: đoạn này dưới 0,1 giây. Mốc không mất nên chỉ là cảnh báo tới chậm hơn.

API Gateway chờ RPC này 45 giây. Quá hạn thì giao dịch bị huỷ, trừ khi nó vừa kịp commit; trang ghi "Chưa biết đã áp dụng xong chưa" rồi tải lại tình trạng gói.

## 23. Gỡ gói

| Gói đang | Gỡ ở đâu | Làm gì |
| --- | --- | --- |
| Chưa tới Detection engine | Trang Gói cập nhật (06.20 mục 7.2) | Detection engine không giữ gì để gỡ |
| `pending`, `rejected` | Trang Gói luật | Xoá dòng. Không luật nào đổi |
| `applied` | Trang Gói luật | Xoá dòng, và **mọi** luật mang tên gói: đang chạy thì hệ thống Tạm dừng với lý do `left`; đang Tạm dừng và Nháp thì giữ nguyên, như dòng 10 và 11 ở mục 21.2. `package_present = false` |

- Cả ba trường hợp ghi `package_id` vào `rule_package_removed` (`ON CONFLICT DO NOTHING`) trong cùng giao dịch, và khoá theo thứ tự ở mục 22. Lượt báo kế tiếp, Update Service nhận `REMOVED` và tự xoá tệp.
- "Mọi luật" gồm cả luật ở dòng 12 của mục 21.2: người bấm muốn ngừng dùng cả gói (Q33).
- Yêu cầu kèm tình trạng người bấm đang thấy. Khác thì trả `RULE_PACKAGE_CHANGED`: không để người định bỏ một gói "Chờ xem trước" lại dừng cả bộ luật mà người khác vừa áp dụng.
- Phiên bản khác của cùng tên đang chờ thì vẫn chờ, và áp dụng được như lần đầu.
- Gói được gỡ rồi nhập lại có `package_id` mới, nên không nằm trong bảng đã gỡ và được xem trước lại từ đầu. Áp dụng thì luật chạy lại theo dòng 7.
- Khoá ký đã bị gỡ không cản việc gỡ gói.

## 24. Gói luật: hợp đồng, quyền và kiểm toán

### 24.1 gRPC cho API Gateway: `rule_package_admin.proto`

Tệp mới `proto/edr/internal/detectionengine/v1/rule_package_admin.proto`, tách khỏi `rule_package.proto` vì bên gọi khác nhau. LLD này giữ bản chép.

```proto
// Hợp đồng nội bộ API Gateway → Detection engine về gói luật ở trang Luật (06.16 mục 24). Chỉ danh tính api-gateway
// được gọi.
syntax = "proto3";

package edr.internal.detectionengine.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "edr/internal/detectionengine/v1/detection_engine.proto";
import "edr/internal/detectionengine/v1/rule_package.proto";
import "google/protobuf/timestamp.proto";

service RulePackageAdminService {
  // ListRulePackages trả mọi gói Detection engine đang giữ, sắp theo tên rồi phiên bản mới trước. Lỗi: PERMISSION_DENIED,
  // UNAVAILABLE.
  rpc ListRulePackages(ListRulePackagesRequest) returns (ListRulePackagesResponse);
  // PreviewRulePackage tính việc sẽ làm nếu áp dụng ngay bây giờ. Không ghi gì. Lỗi: NOT_FOUND, ABORTED
  // (RULE_PACKAGE_CHANGED), FAILED_PRECONDITION (RULE_PACKAGE_INVALID), RESOURCE_EXHAUSTED (RULE_PACKAGE_PREVIEW_BUSY),
  // UNAVAILABLE.
  rpc PreviewRulePackage(PreviewRulePackageRequest) returns (PreviewRulePackageResponse);
  // ApplyRulePackage áp dụng đúng bản đã xem trước, tất cả hoặc không gì cả. Lỗi: PERMISSION_DENIED, NOT_FOUND, ABORTED
  // (RULE_PACKAGE_CHANGED, RULE_PACKAGE_PREVIEW_STALE), FAILED_PRECONDITION (RULE_PACKAGE_KEY_REMOVED,
  // RULE_PACKAGE_NOT_NEWER, RULE_PACKAGE_INVALID), UNAVAILABLE.
  rpc ApplyRulePackage(ApplyRulePackageRequest) returns (ApplyRulePackageResponse);
  // RemoveRulePackage gỡ một gói ở tình trạng bất kỳ. Lỗi: PERMISSION_DENIED, NOT_FOUND, ABORTED (RULE_PACKAGE_CHANGED),
  // UNAVAILABLE.
  rpc RemoveRulePackage(RemoveRulePackageRequest) returns (RemoveRulePackageResponse);
}

// Vì sao gói không áp dụng được lúc này.
enum RulePackageBlock {
  RULE_PACKAGE_BLOCK_UNSPECIFIED = 0; // Không bị chặn.
  RULE_PACKAGE_BLOCK_KEY_REMOVED = 1; // Không khoá nào của gói còn được tin. Với gói đang dùng: luật vẫn chạy, trang ghi rõ.
  RULE_PACKAGE_BLOCK_NOT_NEWER = 2; // Đang dùng một phiên bản bằng hoặc mới hơn, khoá còn tin.
}

message RulePackage {
  string package_id = 1; // Lần nhập hiện tại; dùng để xem trước, áp dụng và gỡ.
  string name = 2; // Tên gói.
  string title = 3; // Tên cho người đọc.
  string version = 4; // Ba số.
  google.protobuf.Timestamp released_at = 5; // Giờ phát hành.
  string imported_by_name = 6; // Người nhập; rỗng khi nhận lại từ kho.
  google.protobuf.Timestamp received_at = 7; // Lúc Detection engine nhận nội dung.
  RulePackageState state = 8; // PENDING_REVIEW, REJECTED hoặc APPLIED.
  uint32 rule_count = 9; // Số luật trong tệp.
  RulePackageBlock blocked = 10; // Vì sao không áp dụng được; bên gọi cũ gặp giá trị lạ thì coi là bị chặn.
  repeated RuleProblem problems = 11; // Khi REJECTED; tối đa 100 dòng và 32 KiB.
  uint32 problem_count = 12; // Tổng số luật sai.
  google.protobuf.Timestamp applied_at = 13; // Khi APPLIED.
  string applied_by_name = 14; // Khi APPLIED.
  uint32 running_count = 15; // Khi APPLIED: số luật mang tên gói đang chạy, tức số luật sẽ Tạm dừng nếu gỡ.
}

message ListRulePackagesRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
}

message ListRulePackagesResponse {
  repeated RulePackage packages = 1; // Mọi gói đang giữ.
}

message PreviewRulePackageRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string package_id = 2; // Gói đang chờ xem trước.
}

message PreviewRulePackageResponse {
  RulePackage package = 1; // Gói đang xem.
  string preview_token = 2; // 64 chữ số hex; gửi lại khi áp dụng.
  string replaces_version = 3; // Phiên bản đang dùng sẽ bị thay; rỗng khi áp dụng lần đầu.
  repeated RuleChange changes = 4; // Theo thứ tự trong gói, rồi tới luật bị bỏ theo mã luật.
  uint32 unchanged = 5; // Số luật còn lại: có trong bản đang dùng, không đổi nội dung lẫn chế độ, không thiếu chỗ.
  repeated string drops_versions = 6; // Các phiên bản nhỏ hơn đang chờ hay bị từ chối, sẽ rời kho cùng lúc.
}

enum RuleChangeKind {
  RULE_CHANGE_KIND_UNSPECIFIED = 0; // Không dùng.
  RULE_CHANGE_KIND_ADDED = 1; // Bản đang dùng không có, kể cả luật từng bị bỏ nay trở lại.
  RULE_CHANGE_KIND_CHANGED = 2; // Có trong cả hai bản: đổi nội dung, đổi chế độ, hoặc vẫn Tạm dừng vì hết chỗ.
  RULE_CHANGE_KIND_DROPPED = 3; // Có trong bản đang dùng, bản mới không có.
}

message RuleChange {
  RuleChangeKind kind = 1; // Danh sách mà luật này nằm trong.
  string rule_key = 2; // Mã luật trong gói.
  string rule_id = 3; // Để mở luật đang có; với luật mới là ID nó sẽ có.
  string name = 4; // Tên trong bản mới; luật bị bỏ thì tên hiện tại.
  bool counting = 5; // true: luật đếm.
  RuleMode mode_before = 6; // UNSPECIFIED khi luật chưa có.
  RuleMode mode_after = 7; // Chế độ sau khi áp dụng.
  bool no_slot = 8; // Hết chỗ nên vào Nháp, bị Tạm dừng, hoặc không chạy lại được.
  RuleMode mode_remembered = 9; // Khi mode_before là PAUSED: chế độ trước lúc tạm dừng.
  bool rest_skipped = 10; // Luật chạy lại và đoạn đã nghỉ ghi là đã bỏ qua (dòng 7 mục 21.2). Chạy lại mà false: đoạn đó chờ người quyết.
}

message ApplyRulePackageRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người áp dụng, ghi vào kiểm toán.
  string package_id = 2; // Gói đã xem trước.
  string preview_token = 3; // Mã của bản xem trước người dùng vừa đọc.
}

message ApplyRulePackageResponse {
  RulePackage package = 1; // Gói sau khi áp dụng.
}

message RemoveRulePackageRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gỡ, ghi vào kiểm toán.
  string package_id = 2; // Gói cần gỡ.
  RulePackageState expected_state = 3; // Tình trạng người gỡ đang thấy (mục 23).
}

message RemoveRulePackageResponse {
  uint32 paused = 1; // Số luật vừa bị Tạm dừng.
}
```

### 24.2 Thêm vào `detection_engine.proto`

Đã nằm ở khối đầu của mục 10 (ticket 24): `Rule.package` với `RulePackageLink`, `RuleVersion.package_version`, và các trường phân trang, lọc, đếm của `ListRules`. `page_size` 0 trả mọi luật sắp theo tên như trước, cho API Gateway bản cũ.

Thứ tự khi phân trang vẫn như trang Luật hiện nay: đang lỗi, rồi chậm lịch, rồi theo tên và `rule_id`. `page_token` giữ khoá của dòng cuối cùng giờ kho của trang đầu, để "chậm lịch" tính như nhau ở mọi trang. Luật đổi tình trạng giữa hai trang có thể hiện lặp hoặc vắng; ba số đếm luôn tính trên toàn bộ bộ lọc.

### 24.3 REST, quyền và kiểm toán

| Tuyến | Quyền | Trả | Lỗi riêng |
| --- | --- | --- | --- |
| `GET /api/v1/rule-packages` | `packages.read` | `{packages}` | — |
| `GET /api/v1/rule-packages/{package_id}/preview` | `packages.read` | Như `PreviewRulePackageResponse` | 404, 409 `RULE_PACKAGE_CHANGED`, `RULE_PACKAGE_INVALID`, 429 `RULE_PACKAGE_PREVIEW_BUSY` |
| `POST /api/v1/rule-packages/{package_id}/apply` (`{preview_token}`) | `packages.write` | `{package}` | 404, 409 `RULE_PACKAGE_PREVIEW_STALE`, `RULE_PACKAGE_CHANGED`, `RULE_PACKAGE_KEY_REMOVED`, `RULE_PACKAGE_NOT_NEWER`, `RULE_PACKAGE_INVALID` |
| `POST /api/v1/rule-packages/{package_id}/remove` (`{expected_state}`), ticket 24 | `packages.write` | `{paused}` | 404, 409 `RULE_PACKAGE_CHANGED` |
| `GET /api/v1/rules?package=&name=&dropped_drafts=&page_token=` | `rules.read` | Thêm các trường ở mục 24.2; luôn 100 luật mỗi trang | 400 khi tham số sai |

Tên trường JSON như trong proto. `state` và `expected_state` là `pending`, `rejected`, `applied`; `blocked` là `none`, `key_removed`, `not_newer`, hoặc `unknown` khi Detection engine bản mới trả một lý do mà API Gateway chưa biết; `kind` là `added`, `changed`, `dropped`; chế độ như tuyến luật hiện có.

404 là `RULE_PACKAGE_NOT_FOUND`: gói đã bị gỡ, bị thay, hoặc vừa được nhập lại nên đổi mã. Trang tải lại danh sách. Hai tuyến ghi đòi Origin và CSRF như mọi tuyến ghi.

| Thao tác | Administrator | SOC Analyst | Read-only | Kiểm toán |
| --- | --- | --- | --- | --- |
| Xem gói, xem trước (`packages.read`) | Có | Có | Có | Không |
| Áp dụng, gỡ (`packages.write`, cần phạm vi toàn bộ nhóm) | Có | Không | Không | Có |
| Đổi chế độ luật trong gói, chạy thử, nhân bản (`rules.write`) | Có | Có | Không | Như mục 10 |
| Sửa thẳng luật trong gói | Không | Không | Không | `not_editable`, như mục 10 |

- Hai quyền `packages.*` khai ở [06.23 mục 1.2](23-danh-tinh-va-quan-tri.md). Detection engine kiểm lại vai trò Administrator, `all_groups` và IP, không dựa vào việc API Gateway đã kiểm. Luật chạy trên mọi nhóm, nên Administrator chỉ có một nhóm không được áp dụng.
- Kiểm toán: `rule_package.apply` và `rule_package.remove`, `event_type` là `rule_change`, `object_type` là `package`, `object_id` là `package_id`, để tìm theo mã này thấy cả dòng `package.import` của Update Service.
- `details` của áp dụng gồm `name`, `version`, `replaced_version`, `manifest_sha256`, bốn số `added`, `changed`, `dropped`, `unchanged`, và hai danh sách `rule_id`: `started` (bắt đầu hoặc chạy lại), `paused`. Của gỡ gồm `name`, `version`, `state`, `paused`. Mỗi danh sách nhiều nhất 250 phần tử vì trần luật đang chạy là 250, nên một dòng dưới 25 KB. Luật chỉ đổi nội dung thì tra ở `rule_version`: người áp dụng, giờ và `package_version`.
- Bị từ chối thì ghi cùng `action`, kết quả `failure`, lý do `forbidden`, `package_not_found`, `package_changed`, `preview_stale`, `key_removed`, `not_newer`, `package_invalid` hoặc `store_unavailable`.
- Detection engine nhận thêm danh tính `update-service`, chỉ cho hai RPC của `RulePackageService`. Bốn RPC ở mục 24.1 chỉ cho `api-gateway`.

## 25. Trang Gói luật và trang Luật

Trang Luật có hai thẻ: **Luật** (`/rules`) và **Gói luật** (`/rules/packages`). Thẻ Gói luật và trang Xem trước có mã từ ticket 22; nút Gỡ, và cột nguồn, các nhãn, bộ lọc, tìm tên, phân trang của trang Luật, từ ticket 24.

| Phần | Nội dung |
| --- | --- |
| Gói luật | Theo tên gói: phiên bản đang dùng, áp dụng lúc nào, bởi ai; dưới đó là phiên bản đang chờ hoặc bị từ chối. Nút **Xem trước** ở gói chờ (mọi vai trò), nút **Gỡ** ở mọi gói (chỉ Administrator) |
| Xem trước (`/rules/packages/{package_id}`) | Một dòng tóm tắt: "Thêm 200 luật: 50 Chạy thử, 150 Nháp vì hết chỗ. Đổi 0. Bỏ 0". Ba danh sách Thêm, Đổi, Bỏ; mỗi luật ghi tên, loại, chế độ trước và sau ("Tạm dừng, trước đây Bật cảnh báo → Chạy thử"), và đoạn đã nghỉ được bỏ qua hay chờ quyết. Phiên bản nhỏ hơn đang chờ thì ghi "3.0.1 đang chờ cũng sẽ rời kho". Luật hết chỗ hoặc sẽ bị Tạm dừng có nhãn riêng và đứng đầu danh sách. Nút **Áp dụng** |
| Trang Luật | Cột nguồn ghi tên gói và phiên bản; nhãn "Không còn trong gói", "Gói tạm dừng vì hết chỗ", "Khoá ký đã gỡ". Cuối trang ghi "1.800 luật Nháp không còn trong gói đang ẩn" kèm nút **Hiện**. Bộ lọc theo gói, ô tìm theo tên, nút **Xem thêm** |
| Chi tiết luật trong gói | Không có nút Sửa; có **Nhân bản** và các nút chế độ như luật hệ thống. Lịch sử phiên bản ghi phiên bản gói |

- **Trống:** "Chưa có gói luật nào. Administrator nhập gói ở trang Gói cập nhật", kèm liên kết.
- **Gói bị chặn:** nút Áp dụng tắt, kèm lý do "Khoá ký gói này đã bị gỡ khỏi server" hoặc "Đang dùng phiên bản bằng hoặc mới hơn". Lý do trang chưa biết thì ghi "Server đang chặn gói này vì một lý do trang chưa biết".
- **Gói đang dùng có khoá đã gỡ:** "Khoá ký đã bị gỡ. Luật vẫn chạy. Gỡ gói nếu không còn tin bên phát hành".
- **Bị từ chối:** số luật sai và danh sách theo bảng mã ở mục 18; danh sách đủ 100 dòng hoặc ít hơn số luật sai thì ghi "Danh sách chỉ hiện các lỗi đầu tiên". Kèm câu "Nếu server vừa nâng cấp, hãy gỡ rồi nhập lại để kiểm lại": kết quả kiểm không tự tính lại.
- **`RULE_PACKAGE_PREVIEW_STALE`:** trang tự tải lại bản xem trước và ghi "Luật đã đổi từ lúc bạn xem. Hãy xem lại rồi áp dụng". Không tự áp dụng.
- **`RULE_PACKAGE_INVALID`:** "Bản server này không nhận một luật trong gói. Gỡ gói rồi nhập lại để xem luật nào".
- **`RULE_PACKAGE_CHANGED`:** "Gói này không còn chờ áp dụng. Xem tình trạng ở thẻ Gói luật".
- **Đang áp dụng:** nút tắt và ghi "Đang áp dụng, có thể mất tới một phút". Mất kết nối hay quá hạn thì trang tự tải lại tình trạng gói, không ghi là đã hỏng. Thấy gói đang dùng thì báo đã áp dụng. Chưa thấy thì ghi "Chưa biết đã áp dụng xong chưa. Chờ ít giây rồi bấm Kiểm tra lại", vì server có thể vẫn đang làm; nút **Áp dụng** nhường chỗ cho **Kiểm tra lại**. Kiểm tra lại mà gói vẫn chờ thì ghi "Gói vẫn đang chờ áp dụng" và nút **Áp dụng** trở lại.
- **`RULE_PACKAGE_PREVIEW_BUSY`:** "Bạn đang có một lượt xem trước khác. Chờ nó xong rồi thử lại".
- **Gỡ:** hộp xác nhận của gói đang dùng nêu số luật sẽ Tạm dừng và câu "Muốn dùng lại phải nhập lại tệp"; của gói chờ hay bị từ chối ghi "Không luật nào thay đổi". Hộp giữ tình trạng người dùng thấy lúc bấm: gói vừa đổi thì ghi "Tình trạng của gói vừa đổi" và không gửi lại. Mất câu trả lời thì bấm lại được, vì gói đã gỡ trả `RULE_PACKAGE_NOT_FOUND` và trang coi là xong. Gỡ xong, thẻ ghi số luật vừa Tạm dừng.
- **Bộ lọc của trang Luật:** nằm trên URL bằng đúng tên tham số của `GET /rules`. Đang hiện luật Nháp bị ẩn thì có nút **Ẩn**.
- **Nhân bản một luật đang chạy:** nhắc "Luật gốc vẫn chạy. Tạm dừng nó nếu không muốn hai cảnh báo cho cùng một việc".
- **Không đủ quyền:** SOC Analyst và Read-only không thấy nút Áp dụng và Gỡ; gọi thẳng thì 403. Phiên ở trình duyệt chỉ có vai trò, không có phạm vi nhóm, nên Administrator chỉ có một nhóm vẫn thấy nút và nhận câu "Bạn không có quyền thực hiện thao tác này" như ở trang Tích hợp.

## 26. Gói luật: hành vi khi lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy |
| --- | --- | --- |
| Update Service dừng | Xem trước, áp dụng, gỡ gói đã nhận vẫn được, theo danh sách khoá của lần báo cuối | Không thấy gì. Tệp của gói đã gỡ rời kho khi nó chạy lại |
| Detection engine dừng lúc nhập gói | Update Service giữ gói, giao lại sau khi nó chạy | "Đang chờ Detection engine", rồi "Chờ xem trước" |
| Detection engine chết khi đang áp dụng | Giao dịch không commit: không luật nào đổi, gói vẫn chờ. Mất điện thì PostgreSQL huỷ sau 30 giây | Trang báo lỗi; tải lại rồi áp dụng lại |
| Áp dụng xong nhưng câu trả lời bị mất, hay quá hạn đúng lúc commit | Đã commit. Bấm lại nhận `RULE_PACKAGE_CHANGED` | Trang tự tải lại, thấy "Đang dùng" |
| PostgreSQL dừng | Mọi thao tác trả `UNAVAILABLE` | "Chưa thể kết nối với EDR Server" |
| ClickHouse dừng | Áp dụng cần cho luật bắt đầu chạy thì không đổi gì, trả `UNAVAILABLE`. Áp dụng không có luật nào bắt đầu chạy, xem trước và gỡ vẫn được | Như trên |
| Redpanda dừng | Bản sao kiểm toán nằm chờ trong database | Không thấy gì |
| Identity & Access dừng | Không yêu cầu nào qua được; luật vẫn chạy | Trang báo lỗi như mọi trang |
| Hai Administrator cùng áp dụng | Người sau nhận `RULE_PACKAGE_CHANGED`, hoặc `RULE_PACKAGE_PREVIEW_STALE` khi là hai gói khác nhau | Trang tải lại |
| SOC Analyst đổi chế độ một luật lúc đang áp dụng | Chờ áp dụng xong. Luật vừa bị gói đổi thì nhận `RULE_CHANGED`, luật khác thì đổi được; quá 5 giây thì lỗi hết hạn | "Luật vừa được người khác sửa" |
| Khoá bị gỡ khi gói đang chờ | Từ lần báo kế tiếp thì không áp dụng được. Đặt lại khoá, hoặc ký thêm rồi nhập lại, thì áp dụng được | "Khoá ký gói này đã bị gỡ khỏi server" |
| Khoá cuối cùng bị gỡ | Danh sách khoá thành rỗng ở lần báo kế tiếp: không gói nào áp dụng được | Mọi gói đang chờ ghi "Khoá ký gói này đã bị gỡ khỏi server" |
| Khoá bị gỡ khi gói đang dùng | Luật vẫn chạy. Bản thật có số nhỏ hơn vẫn áp dụng được | Nhãn "Khoá ký đã gỡ" |
| Nhập lại gói đã gỡ từ lâu | Luật vào Chạy thử từ lúc áp dụng; đoạn đã nghỉ ghi là đã bỏ qua nên không sinh cảnh báo dữ liệu hết hạn. Khoảng trống có từ trước lúc gỡ thì vẫn theo mục 7 | Danh sách việc quét của luật có dòng "Đã bỏ qua" |
| Khôi phục database Update Service về trước lúc gỡ rồi nhập lại | Gói đang dùng nhận lại mã lần nhập cũ, là mã đã nằm trong bảng đã gỡ. Gỡ và thay phiên bản vẫn được | Không thấy gì |
| Gói bị từ chối | Không luật nào đổi, bản đang dùng còn nguyên | Danh sách luật sai ở cả hai trang |
| Khôi phục database về trước lúc nhận gói | Trả `NEEDED`, Update Service giao lại | "Chờ xem trước" sau một phút |
| Khôi phục database về trước lúc áp dụng | Luật và gói cùng lùi. Gói mới lại chờ xem trước; bản cũ hơn lại là bản đang dùng dù tệp đã rời kho. `rule_id` không đổi nên cảnh báo cũ vẫn mở đúng luật; số phiên bản luật có thể bị dùng lại, như luật SOC | Áp dụng lại |
| Khôi phục database về trước lúc gỡ | Gói lại đang dùng, luật lại chạy | Gỡ lại |
| Khôi phục database về trước lúc một khoá bị gỡ | Danh sách khoá cũ có hiệu lực tới lần báo kế tiếp, thường dưới một phút | Quy trình khôi phục nhắc: chờ Update Service báo xong rồi mới áp dụng |

## 27. Gói luật: cấu hình, số đo, triển khai

Không có biến môi trường mới. Các giới hạn là hằng số ở `detectionenginecontract`:

| Giới hạn | Giá trị |
| --- | --- |
| Trần nhận thông điệp gRPC của Detection engine | 21 MiB (06.20 mục 9.4) |
| Trần API Gateway nhận ở `ListRules`, `ListRulePackages`, `PreviewRulePackage` | 8 MiB. Một trang 100 luật dài hết cỡ khoảng 4 MiB, 100 gói bị từ chối khoảng 3,2 MiB |
| Nội dung gói chờ trong PostgreSQL | Tối đa 100 gói (20 tên, 5 phiên bản) × 20 MiB, khoảng 2 GB, và ngần ấy trong mỗi bản sao lưu. Gói 200 luật chỉ khoảng 0,2 MB. Áp dụng hay gỡ thì phần này mất |
| Hạn RPC ở API Gateway | Áp dụng 45 giây, xem trước và gỡ 15 giây, còn lại 5 giây. Đều ngắn hơn `WriteTimeout` 60 giây |

| Số đo | Cần chú ý khi |
| --- | --- |
| `edr_detection_rule_packages{state}` | `rejected` khác 0 |
| `edr_detection_rule_packages_untrusted` | Khác 0: có gói đang dùng mà khoá đã gỡ |
| `edr_detection_rule_package_apply_seconds` | Quá 30 giây |

**Thứ tự nâng cấp** theo [06.20 mục 14](20-update-service.md#14-cấu-hình-số-đo-triển-khai): Detection engine trước Update Service và API Gateway. Migration chỉ thêm bảng, cột và siết một `CHECK`. Bản cũ của Detection engine chạy được trên lược đồ mới. Thẻ trình duyệt mở từ trước khi nâng cấp chỉ hiện 100 luật đầu cho tới khi tải lại.

**Đường lùi.** Trả Detection engine về bản cũ mà không chạy `Down`: luật của gói vẫn chạy và vẫn đổi chế độ được, vì chúng là luật `vendor` như thiết kế cũ. Bản cũ từ chối kết nối của Update Service, nên các gói đứng ở "Đang chờ Detection engine" và được giao lại sau khi nâng ([06.20 mục 14](20-update-service.md#14-cấu-hình-số-đo-triển-khai)). Lùi API Gateway và Web Console trước, rồi mới lùi Detection engine: trang mới đọc số luật lỗi từ các trường mà bản cũ không gửi, nên sẽ báo nhầm là không luật nào lỗi.

Trang Luật bản cũ đọc mọi luật một lần, nên quá khoảng 2.700 luật thì không mở được; luật vẫn chạy. Gỡ gói không làm bớt dòng. Người vận hành giấu tạm luật Nháp của gói, rồi bỏ giấu sau khi nâng lại. Quên thì các luật đó vắng trên trang Luật tới lần áp dụng hay gỡ kế tiếp của gói; khi đó chúng tự hiện lại (mục 21.1, 22).

```sql
-- Trước khi lùi: giấu luật Nháp của gói. Chúng chưa từng chạy nên không mất cảnh báo nào.
UPDATE rule SET deleted_at = now() WHERE package_name IS NOT NULL AND mode = 'draft' AND deleted_at IS NULL;
-- Sau khi nâng lại: bỏ giấu. Luật của gói không bao giờ bị xoá theo cách khác, nên câu này không làm sống lại nhầm luật nào.
UPDATE rule SET deleted_at = NULL WHERE package_name IS NOT NULL AND deleted_at IS NOT NULL;
```

## 28. Gói luật: kiểm thử

Seam: **1** unit test hàm thuần; **2** `internal/detectionengine/ledger` trên PostgreSQL thật; **3** service thật qua gRPC và API Gateway; **4** lab; **5** test của Web Console.

| # | Seam | Kịch bản | Dấu hiệu đúng | Ticket |
| --- | --- | --- | --- | --- |
| G1 | 1 | Mỗi mã lỗi ở mục 18 một tệp; tệp có luật thứ 3 và 17 cùng sai; trường `Query` viết hoa, trường viết hai lần, tên trường có NUL; giá trị `null`, số âm, số lẻ; `format` nằm sau `rules`; chữ thừa sau `}`; `rules` có 2.001 luật; tệp 20 MiB toàn `{}` | Đúng mã, đúng luật, liệt kê đủ; lỗi của cả tệp chỉ một dòng. Tệp cuối chỉ đọc tới phần tử 2.001, RAM không quá vài lần cỡ tệp | 22 |
| G2 | 1 | `rule_id` của một cặp tên gói và `key` cho trước | Đúng một hằng số ghi trong test, để không ai đổi cách tính | 22 |
| G3 | 1 | Mười ba dòng ở mục 21.2; lấy chỗ ở mục 21.3 với cả ba trần, kể cả đang chạy vượt trần; đủ 50 luật đếm mà bản mới đổi R1 từ lọc thành đếm và R2 từ đếm thưa thành đếm dày | Đúng bảng. Luật đếm đứng sau vẫn vào được khi luật lọc hết chỗ. R2 giữ chế độ khi còn chỗ chạy dày, R1 Tạm dừng | 22, 23 |
| G4 | 2 | 150 luật lọc đang chạy, áp dụng gói 200 luật lọc | 50 luật đầu Chạy thử, 150 Nháp, khớp bản xem trước từng luật, dưới 1 phút | 22 |
| G5 | 2 | Năm bước ở 06.20 mục 8.3; danh sách gói rỗng (`nil`) kèm gỡ khoá cuối cùng khi một gói đang chờ; 3.10.0 so với 3.9.0; database Update Service lùi về mã đã gỡ | Đúng tình trạng. Lưu được danh sách khoá rỗng và gói đang chờ bị chặn. Bản sau lớn hơn bản trước | 22 |
| G6 | 2 | Sau khi xem trước: tạo, sửa, đổi chế độ một luật; áp dụng gói khác; bản nhỏ hơn của gói này vừa tới; danh sách IoC đổi (Đ5) | Mọi việc trừ IoC cho `RULE_PACKAGE_PREVIEW_STALE`; IoC thì vẫn áp dụng được | 22 |
| G7 | 2 | Phiên PostgreSQL bị giết sau khi đã ghi hết luật, trước commit; gọi áp dụng lần hai sau khi lần một đã commit | Không luật nào đổi, gói vẫn chờ, áp dụng lại được. Lần hai nhận `RULE_PACKAGE_CHANGED` | 22 |
| G8 | 2 | Lên phiên bản có luật giữ nguyên, đổi, bỏ, thêm; SOC đã Bật, Tạm dừng, cho luật bị bỏ chạy lại; luật bị bỏ trở lại (Đ1, Đ4) | Đúng mục 21.2. Luật không đổi nội dung giữ `change_seq`; mốc quét của luật đang chạy đứng yên | 23 |
| G9 | 2 | Luật Nháp bị bỏ, rồi trở lại khi hết chỗ và khi còn chỗ (Đ2); luật đang Bật đổi loại khi loại mới hết chỗ, rồi có chỗ (Đ3); luật từng Bật của gói đã gỡ, nhập lại khi hết chỗ, rồi có chỗ; luật hết chỗ rồi bị bỏ rồi trở lại | Vẫn Nháp, rồi Chạy thử; Tạm dừng rồi về Bật, khoảng trống `waiting`; hai ca cuối vào Chạy thử, khoảng trống `skipped`. Bản xem trước luôn liệt kê luật thiếu chỗ | 23 |
| G10 | 2 | Mô phỏng như `TestModel`: áp dụng, bỏ luật, gỡ, nhập lại, xen với nhiều tiến trình quét, sửa, tạm dừng, chạy lại, đổi phạm vi chặn và lùi đồng hồ kho | Mỗi luật có đủ mọi sự kiện đúng một lần sau khi quét bù. Không lỗi khoá chéo nào | 23, phần gỡ 24 |
| G11 | 2 | Gỡ gói chờ, bị từ chối, đang dùng; `expected_state` sai; gỡ rồi `PutRulePackage` cũ tới muộn; gỡ rồi nhập lại ngay; nhập lại sau 10 ngày rồi chạy lượt dọn mỗi giờ; gỡ, nhập lại, áp dụng, database Update Service lùi về mã cũ, rồi gỡ hoặc lên phiên bản | Đúng mục 23. Lần gửi muộn nhận `REMOVED`; bản nhập lại chờ xem trước, áp dụng thì luật chạy lại. Không có cảnh báo dữ liệu hết hạn cho đoạn đã nghỉ. Hai việc cuối đều được | 24 |
| G12 | 2 | Gói giả `999999.0.0` được áp dụng, rồi gỡ khoá, rồi nhập 3.1.0; bản mới bị từ chối khi bản cũ đang dùng; khoá bị gỡ khi gói đang chờ rồi ký thêm khoá khác | 3.1.0 áp dụng được; bản cũ vẫn `APPLIED`; bị chặn rồi áp dụng được | 23 |
| G13 | 2 | Migration: `Up`, `Down`, `Up` lại khi luật của gói đang chạy, rồi áp dụng lại đúng bản cũ và lên bản mới có bỏ luật; role runtime sửa `rule_package_removed` | Luật vẫn chạy; áp dụng lại nhận ra luật cũ, không tạo luật trùng; luật bị bỏ thì Tạm dừng. Bị từ chối | 22 |
| G14 | 2 | Gói 2.000 luật, mỗi luật mô tả 1.500 ký tự: áp dụng lần đầu, đổi cả 2.000, gỡ (Đ6); cùng lúc một luật SOC nằm chung lô với luật của gói đang ghi kết quả quét | Mỗi lần dưới 30 giây. Luật SOC không chờ quá 2 giây | 23, phần gỡ 24 |
| G15 | 3 | Ba vai trò và Administrator chỉ có một nhóm gọi từng tuyến ở mục 24.3; danh tính `api-gateway` gọi `RulePackageService` và ngược lại | Đúng bảng quyền; từ chối có dòng kiểm toán. Một dòng kiểm toán cho mỗi lần áp dụng, có đủ hai danh sách (Đ7) | 22, 24 |
| G16 | 3 | Dừng PostgreSQL, ClickHouse, Redpanda, Identity & Access, Update Service khi xem trước, áp dụng, gỡ; mất câu trả lời sau commit; hai Administrator cùng áp dụng; SOC Analyst đổi luật khác lúc đang áp dụng; người chỉ được xem bấm xem trước liên tục | Đúng bảng ở mục 26. Việc áp dụng và lượt xem trước của người khác không bị chậm; người bấm nhận 429 | 22, phần gỡ 24 |
| G17 | 3 | `ListRules` với 10.000 luật dài hết cỡ và 3.500 khoảng trống, trong đó 1.800 luật Nháp không còn trong gói (Đ2); lật trang khi có luật lỗi và chậm lịch; lọc gói, tìm tên; gọi kiểu cũ `page_size = 0` | Mỗi trang dưới 2 giây, không lặp không sót khi luật đứng yên, số đếm đúng cả bộ lọc. 1.800 luật kia chỉ hiện khi bấm Hiện hoặc lọc theo gói | 24 |
| G18 | 3 | Khôi phục database Detection engine về trước lúc nhận, lúc áp dụng, lúc gỡ, lúc gỡ khoá; lùi bản rồi nâng lại theo mục 27 khi có 3.000 luật, có và không bỏ giấu | Đúng bốn dòng cuối ở mục 26; cảnh báo cũ vẫn mở đúng luật; trang Luật bản cũ mở được; quên bỏ giấu thì lần áp dụng sau vẫn được | 35 |
| G19 | 4 | Nhập, xem trước, áp dụng 3.0.0 rồi 3.1.0 trong lúc sự kiện vẫn về; dừng Detection engine lúc nhập | Không có khoảng trống phát hiện mới; tệp 3.0.0 rời kho; gói chờ rồi tự tới | 22, 23 |
| G20 | 5 | Các trạng thái ở mục 25: trống, bị chặn, bị từ chối, bản xem trước cũ, quá hạn khi áp dụng, không đủ quyền | Đúng chữ, không có nút thừa | 22, 24 |

## 29. Gói luật: tài liệu sửa sau khi duyệt và thứ tự làm

| Tài liệu | Sửa gì |
| --- | --- |
| Tệp này | Mục 1.2, 3.2, 5, 10: bỏ `sql`, trỏ sang mục 16 trở đi |
| [06.20](20-update-service.md) mục 8.3 | Bước 4 gồm cả bản đã bị thay; trỏ sang mục 20, 22, 23 |
| [06.23](23-danh-tinh-va-quan-tri.md) mục 1.2 | Hai quyền `packages.*` dùng thêm cho bốn tuyến ở mục 24.3 |
| 06.23 mục 3 và OpenAPI nháp | Bốn tuyến mới và tham số mới của `GET /rules`; sửa cùng mã của ticket 22 và 24. Tuyến thiếu trong `internal/identityaccess/routes.go` thì mọi lượt gọi nhận 503 |
| [04.3](../03-kien-truc-backend.md) mục 9.10, 18 | Phần gói luật đã có thiết kế |
| [README của thư mục](README.md) | Dòng 06.16 và cách chạy lại phần kiểm |
| Ticket 22, 23, 24, 35 | Các yêu cầu do LLD này thêm. Ticket 35 ghi thêm câu "chờ Update Service báo xong rồi mới áp dụng" vào quy trình khôi phục |

| Bước | Làm gì | Ticket |
| --- | --- | --- |
| 1 | Migration, `rule_package.proto`, bộ đọc tệp, hai RPC nhận gói | 22, đã xong |
| 2 | `planPackage`, xem trước, áp dụng (viết đủ mười ba dòng ngay từ đầu), thẻ Gói luật | 22, đã xong |
| 3 | Kiểm lên phiên bản: G8, G9, G10, G12 | 23, đã xong |
| 4 | Gỡ gói; tên gói, phiên bản, khoá bị gỡ và lý do Tạm dừng, phân trang, lọc theo gói, tìm theo tên trên trang Luật | 24, đã xong |

`rules.json` được `edr-package` (ticket 02) đóng vào gói mà không kiểm nội dung: bộ kiểm nằm ở Detection engine và đi theo phiên bản server.

**Ticket 22 để lại.** Hàm `planPackage` ở `internal/detectionengine/ledger/packageplan.go`, việc ghi ở `packageapply.go`, bộ đọc tệp ở `internal/detectionengine/rulesfile.go`, các RPC ở `server_rulepackage.go`.

- Ticket 23, đã xong: các ca G8, G9, G10, G12 và phần áp dụng của G14 ở `test/integration/detectionengine/packageapply_test.go`, `packageapply_model_test.go`, `rulepackage_test.go`.
- Ticket 24: đã làm (30/12/2026). Gỡ gói ở `internal/detectionengine/ledger/packageremove.go`, trang luật ở `rulepage.go` và `server_rulelist.go`. Gói chờ cùng số với bản đang dùng (khôi phục database Update Service rồi dùng lại số phiên bản) nay gỡ được bằng nút **Gỡ**; áp dụng vẫn chỉ tự dọn các bản nhỏ hơn.
- Ticket 35: ca G19, và bước nhập gói luật trong `lab-smoke`, `lab-console`, `lab-upgrade` đều chưa có.

**Ticket 23 để lại, ticket 24 đã làm (30/12/2026).** Trang Luật ghi gói, phiên bản, lý do Tạm dừng và khoá đã gỡ; phần gỡ của G10 ở `TestModelWithRulePackages`, của G14 ở `TestApplyDoesNotHoldUpOtherRules`.

- Mô phỏng đổi luật bằng SQL thẳng thì phải lấy khoá trần như `model.change` ở `model_test.go`. Thiếu khoá đó, một lần tạm dừng chen vào giữa lúc áp dụng đọc và ghi, và PostgreSQL từ chối cả lần áp dụng.

## 30. Gói luật: việc còn mở

| # | Việc | Căn cứ | Ai quyết | Khi nào |
| --- | --- | --- | --- | --- |
| 22 | **Bật nhiều luật một lúc.** Sau khi thử, SOC phải bật từng luật; gói 200 luật là 200 lần bấm. Đề xuất: chọn nhiều luật rồi đổi chế độ, sau khi có người dùng thật | Mục 16 · nhu cầu 49 | Người dùng | Sau Phase 6 |
| 23 | **Không giữ tắt được luật mà hệ thống đã tạm dừng.** SOC không bấm Tạm dừng được trên luật đang Tạm dừng, nên lần áp dụng sau luật vẫn chạy lại; bản xem trước có nêu. Muốn giữ tắt thì cho chạy lại rồi Tạm dừng. Đề xuất: thêm nút "Giữ tạm dừng" chỉ tăng `change_seq` | Mục 21.2 dòng 6, 7 | Người dùng | Khi có người gặp |

## 31. Gói luật: kiểm tra bản nháp

Ngày 30/12/2026, trích thẳng từ tài liệu rồi chạy:

| Phần | Cách chạy | Kết quả |
| --- | --- | --- |
| Migration, mục 19 | goose trên `postgres:16.16-alpine` bằng role migration của lab, mọi câu sau đó chạy bằng `detection_engine_runtime` | `Up`, `Down`, `Up` lại đều đạt khi luật của gói đang chạy; áp dụng lại nhận ra luật cũ. Role runtime không xoá được `rule_package_removed` |
| SQL, mục 20 và 21.1 | Bản mẫu Go tạm gọi nguyên văn các câu trong tài liệu | Đúng năm bước của 06.20 mục 8.3; 3.10.0 lớn hơn 3.9.0; gói giả `999999.0.0` không chặn bản thật khi khoá đã gỡ. Danh sách gói và danh sách khoá đều `nil`: lưu được, gói đang chờ bị chặn |
| Áp dụng, gỡ; mục 21–23 | Cùng bản mẫu, trên `ledger` thật | Mười hai dòng đầu của mục 21.2, hai lý do tạm dừng, cả ba trần, luật Nháp bị giấu, bị giết trước commit: đúng. Dòng 13 không cần chạy: câu ở mục 21.1 không coi luật SOC là luật của gói |
| Tranh chấp (G10) | `TestModel` chép ra, thêm áp dụng, bỏ luật, gỡ và nhập lại | Lần đầu gặp khoá chéo vì khoá thiếu dòng `rule`; mục 22 bước 5 đã sửa. Bản cuối đạt 20 lượt liên tiếp (460 lần áp dụng, 39 lần gỡ), và một lượt gây rối dài gấp ba: không khoá chéo, không sót và không lặp sự kiện nào. Một lượt gây rối 1 phút thì không kết luận được: phần quét bù chưa xong sau 25 phút, vì đồng hồ giả của bộ thử chạy quá thời hạn lưu; lượt đối chứng không có gói cũng không xong |
| Tốc độ (G14, G17) | 2.000 luật, mô tả 1.500 ký tự, máy đang bận việc khác, `fsync` tắt | Xem trước 0,1 giây; áp dụng lần đầu khoảng 3 giây, đổi cả 2.000 luật 2 giây, gỡ 0,2 giây. Lượt quét của luật khác chờ nhiều nhất 0,12 giây. Câu đọc trang Luật với 10.000 luật và 3.500 khoảng trống: dưới 1 giây, bỏ chỉ mục `scan_task_gaps` thì 10 đến 13 giây |
| Protobuf, mục 24.1 và 24.2 | Ghép vào bản chép của `proto/` cùng `rule_package.proto` của 06.20 | `buf lint`, `buf build`, `buf breaking` so với `main` đều đạt |

**Review độc lập:** ba vòng. Vòng 1 có một lỗi chặn (gỡ gói hỏng sau khi khôi phục database Update Service) và 5 lỗi lớn; vòng 2 có 4 lỗi lớn; vòng 3 không còn lỗi mất dữ liệu, sai quyền hay kẹt, còn 2 lỗi lớn. Mọi điểm đã sửa và có ca ở mục 28. Phần sửa sau vòng 3 (thứ tự ghi ở mục 22, luật Nháp bị giấu, mã bản xem trước) chỉ kiểm bằng bản mẫu, không có vòng review nữa.

**Trên mã thật (ticket 22, 30/12/2026).** PostgreSQL 16 trong container với `fsync` tắt, máy đang chạy nhiều việc khác. Ba phép đo đầu và lượt quét gọi thẳng `ledger`; phép đo cuối đi qua gRPC. Kho sự kiện là bản giả: một mốc an toàn đặt sẵn, không có ClickHouse. Số đầu là khi bật bộ dò đua dữ liệu của Go, số trong ngoặc là khi tắt.

| Phép đo | Kết quả |
| --- | --- |
| Gói 200 luật khi còn 50 chỗ (G4) | Xem trước 11–13 ms (8 ms), áp dụng 90–100 ms (65 ms); ngưỡng là 1 phút |
| Gói 2.000 luật, lần đầu | Áp dụng 0,61–0,64 giây (0,30 giây) |
| Gói 2.000 luật, đổi cả 2.000 | Áp dụng 0,42–0,43 giây (0,21 giây) |
| Lượt quét của một luật SOC trong lúc áp dụng hai gói trên | Chờ lâu nhất 100 ms (22 ms); ngưỡng là 2 giây |
| Một người bấm xem trước liên tục gói 2.000 luật, 1.031 lần nhận 429 | Người khác xem trước xong trong 4,1 giây, áp dụng xong trong 2,8 giây |

Các ca đã chạy của mục 28: G1, G2, G4, G5, G6, G7, G13, và phần của ticket 22 trong G3, G15, G16, G20. Ở G16, Redpanda, Identity & Access và Update Service thử ở `TestWaitingPackageAppliesWithoutOtherServices`, còn lại ở `test/integration/detectionengine/rulepackage_api_test.go`. Tệp 20 MiB đi được qua cổng gRPC tới bộ đọc, và tệp 20 MiB toàn `{}` dừng ở phần tử 2.001.

**Ticket 23 (30/12/2026).** Đã chạy trên PostgreSQL thật, bật bộ dò đua dữ liệu của Go: G8, G9, G12, và G10 trừ gỡ, nhập lại (phần đó ở đoạn của ticket 24). G10 lấy 10 tiến trình quét cùng việc sửa, tạm dừng, chạy lại, đổi phạm vi chặn, lùi đồng hồ, trong lúc gói liên tục lên phiên bản (tới 22 phiên bản trong 4 giây), có ca luật bị bỏ rồi trả lại: không khoá chéo, mỗi luật có đủ mọi sự kiện đúng một lần sau khi quét bù.

**Trên mã thật (ticket 24, 30/12/2026).** PostgreSQL 16 trong container với `fsync` tắt, đi qua gRPC, không bật bộ dò đua dữ liệu. `ListRules` với 10.000 luật dài gần hết cỡ (8.200 luật được liệt kê, 1.800 luật Nháp bị ẩn) và 3.500 khoảng trống: trang chậm nhất khoảng 0,12 giây; ngưỡng là 2 giây (G17, `TestRulesPageStaysFastWithTenThousandRules`).

Các ca đã chạy của ticket 24: G11, G17, và phần gỡ của G10, G14, G15, G16, G20. G10 gỡ cả gói sau mỗi phiên bản rồi nhập lại, ở chế độ Chạy thử vì luật trở lại sau khi gỡ luôn vào Chạy thử (mục 21.2): sáu lượt liên tiếp đều đạt, không khoá chéo, mỗi luật có đủ mọi sự kiện đúng một lần sau khi quét bù. G14, bật bộ dò đua dữ liệu: gỡ gói 2.000 luật khoảng 0,17 giây, lượt quét của luật SOC chờ từng ấy. Ở G16, phần gỡ thử PostgreSQL, ClickHouse và đường ghi kiểm toán; Redpanda, Identity & Access và Update Service không thử riêng cho lượt gỡ.

**Chưa chạy:** G18, G19 và mọi bước cần lab; ClickHouse thật trong lúc áp dụng và gỡ gói; các ca của ticket 35.
