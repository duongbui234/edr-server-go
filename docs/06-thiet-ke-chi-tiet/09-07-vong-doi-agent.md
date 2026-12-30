# LLD luồng 9.7 · Huỷ đăng ký và mã gỡ

**Trạng thái** Đã duyệt (người dùng, 26/12/2026) cho Đợt 4 của Phase 4, đã có mã ([ticket 34](../../.scratch/phase-4-policy-lenh/issues/34-lld-huy-dang-ky-va-ma-go.md)). HLD cha là [04.3 mục 9.7](../03-kien-truc-backend.md). Thu hồi khẩn cấp, danh sách thu hồi và đăng ký đã có ở [06.11](11-dang-ky-agent.md); đường cấp bí mật mã gỡ đã có theo [ADR 0006](../adr/0006-cap-bi-mat-ma-go-qua-mtls.md). Bản này chỉ thêm phần còn thiếu.

**Thay đổi 26/12/2026** Bản đầu, viết theo Q6, Q7, Q8, Q22, Q23, Q24, Q25, Q30 của Phase 4 (người dùng, 25/12/2026), [ADR 0015](../adr/0015-huy-dang-ky-co-hieu-luc-ngay-o-server.md) và [ADR 0016](../adr/0016-ma-go-tu-mang-gio-het-han.md). Mười hai điểm Đ1–Đ12 là đề xuất của người viết, chưa chốt. Sửa theo: tài liệu này, [danh mục LLD](README.md). Chưa sửa theo: các tài liệu ở mục 14, chờ duyệt.

**Thay đổi 26/12/2026** **Đã chốt** (người dùng, 26/12/2026): duyệt cả mười hai điểm Đ1–Đ12. Sửa theo: mục 1.2, việc mở 1, [04.3](../03-kien-truc-backend.md) v1.16, [06.11](11-dang-ky-agent.md) việc mở 7, [06.23](23-danh-tinh-va-quan-tri.md) mục 1.2, [LLD 9.3](09-03-gui-xuong-agent.md) mục 4.3 và 10.3, ADR 0016, kế hoạch, `GLOSSARY.md`, `CODING_STANDARDS.md`, spec và ticket 34, 36–39 của Phase 4. Chưa sửa theo: các mục còn lại ở mục 14, đổi cùng mã.

**Thay đổi 26/12/2026** Ticket 35–40, viết mã và review cả đợt. Không đổi điểm nào trong Đ1–Đ12. Các điểm dưới đây là **đề xuất của người viết, chưa chốt**, chờ người dùng xem ở PR Đợt 4. (1) Trang nói được mã đã dùng hết hạn từ lúc nào và lần khôi phục nào làm mất hồ sơ, như mục 10 đòi: thêm `used_code_expires_at`, `unverified_restored_at`. Sửa theo: mục 8.3. (2) Danh sách Máy đã kết thúc để trống cả `agent_id`, để trang không cho quét hay chuyển nhóm. Sửa theo: mục 8.4. (3) Bí mật đang chờ mà server không mở được nữa thì lần Cấp lại sau thay nó; mất khoá mã hoá thì Cấp lại vẫn chạy và là lối ra. Sửa theo: mục 11. (4) Gateway hỏi lại mỗi 60 giây cả khi lần lấy bí mật giữa phiên lỗi. Sửa theo: mục 6.2 bước 3. (5) Agent: trần 4 bí mật không bỏ cái vừa nhận; bí mật trùng số mà khác nội dung thì giữ cái cũ; đĩa không ghi được thì vẫn gỡ; mỗi lúc một tiến trình gỡ. Sửa theo: mục 5.1, 6.1. (6) Khoá 15 phút tính theo từng lần khoá, nên mở sẵn nhiều lệnh gỡ không thêm lượt gõ. Sửa theo: mục 4.3. (7) Báo `STORED` cho bí mật đã báo mất thì bị từ chối. Sửa theo: mục 6.2 bước 4. (8) Áp tin gỡ không phát thông báo thu hồi, để Agent còn nhận được `Ack`. Sửa theo: mục 5.2. (9) Hai câu ở mục 10 đổi cho đúng hơn khi Máy đã có bản cài mới, và khi mã vừa bị huỷ vừa quá hạn. Sửa theo: mục 10. Các mục của tài liệu khác nêu ở mục 14 đã sửa cùng mã. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** **Đã chốt** (người dùng, 26/12/2026), khi xem PR Đợt 4: cả chín điểm (1)–(9) của dòng trên, giữ nguyên như mã đang chạy. Dòng này giải quyết phần "chưa chốt" của dòng đó. Sửa theo: Trạng thái. Chưa sửa theo: không có.

**Thay đổi 30/12/2026** Theo [06.21 mục 10.1 và 14](21-nang-cap-agent.md#101-khoá-nâng-cấp-sau-khi-khôi-phục-database) (tự duyệt, 30/12/2026); chưa có mã. Bảng `agent_restore_mark` có thêm cột `upgrades_locked`, để biết lần khôi phục nào đã khoá việc nâng cấp Agent. Cách tài liệu này dùng bảng đó không đổi. Sửa theo: không mục nào ở đây; migration và quyền nằm ở 06.21. Chưa sửa theo: không.

## 1. Mục tiêu và ranh giới

Trước Đợt 4, cách duy nhất để cắt một Máy là thu hồi chứng chỉ khẩn cấp, vốn dành cho nghi lộ khoá. Phần mềm trên Máy thì không gỡ được đúng cách: bí mật mã gỡ đã cấp từ Phase 1 nhưng không có mã nào lấy ra được. LLD này thêm bốn thứ:

| Phần | Người dùng làm được gì | Mục |
| --- | --- | --- |
| Huỷ đăng ký | Ngừng quản lý một Máy trong một bước, dù nó đang bật hay tắt; cài lại sau đó không phải chờ duyệt | 3 |
| Mã gỡ | Lấy một mã 16 ký tự, đọc qua điện thoại được, để người ở tại Máy gỡ Agent kể cả khi không có mạng | 4 |
| Xác nhận đã gỡ | Biết Máy đã gỡ hay chưa, và được báo khi Agent bị gỡ bằng mã đã hết hạn | 5 |
| Cấp lại bí mật | Làm mọi mã cũ của một Máy hết dùng được | 6 |

**Phần dễ sai nhất là cấp lại bí mật.** Server và Agent phải luôn thống nhất bí mật nào đang dùng, dù mất mạng ở bất kỳ bước nào. Lệch nhau thì server vẫn đưa ra mã mà Agent từ chối, và không còn cách nào gỡ Máy đó. Cách làm: Agent giữ cả bí mật cũ lẫn mới cho tới khi server nói đã ghi nhận (mục 6.1).

Không có container hay topic mới. Ngoài phạm vi: huỷ đăng ký nhiều Máy một lần, gỡ Agent từ xa bằng một lệnh, huỷ riêng một mã đã cấp, nhận tin gỡ từ Agent không còn chứng chỉ (Đ3), bộ gỡ thật trên Windows.

**Để nắm nhanh**, đọc mục 1, 2, 4.1, 5.3 và 10.

### 1.1 Đã chốt

**Đã chốt** (người dùng, 25/12/2026).

| Q | Quyết định |
| --- | --- |
| 6 | Huỷ đăng ký có hiệu lực ngay ở server. Không có lệnh `UNENROLL` |
| 7 | Mã gỡ tự mang giờ hết hạn, bảo vệ bằng bí mật riêng của Agent. Chấp nhận: lùi đồng hồ Máy thì dùng lại được mã cũ; cấp mã mới không huỷ mã cũ còn hạn |
| 8 | Chỉ Administrator huỷ đăng ký, lấy mã gỡ, cấp lại bí mật |
| 22 | Giữ cả huỷ đăng ký và thu hồi khẩn cấp. Huỷ đăng ký phải có lý do và ghi được kiểm toán. Sau đó cài lại không phải chờ duyệt |
| 23 | Cấp được mã cho Agent đã huỷ đăng ký, bị thu hồi hoặc bị thay thế, nếu nó từng xác nhận đã lưu bí mật |
| 24 | Không nhận được tin gỡ thì không suy ra là đã gỡ. Hiện giờ cấp mã và ghi chưa có xác nhận |
| 25 | Hạn mã gỡ 24 giờ, chọn được 1 giờ–7 ngày |
| 30 | Lấy mã phải ghi lý do, có kiểm toán, không sinh cảnh báo. Huỷ đăng ký và gỡ đúng mã: mức Thấp. Gỡ mà server không có mã còn hạn: mức Cao |

Bí mật mới chỉ có hiệu lực sau khi Agent xác nhận đã lưu; từ đó mã cũ hết dùng được dù còn hạn (người dùng, 25/12/2026, [spec](../../.scratch/phase-4-policy-lenh/spec.md)).

### 1.2 Các điểm duyệt cùng LLD

**Đã chốt** (người dùng, 26/12/2026): cả mười hai điểm.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ1 | Mã gỡ là **16 ký tự**, viết `10G7-0RD7-XVR3-5Z0Y`, chỉ gồm chữ số và chữ cái không dễ nhầm (không có I, L, O, U). Gõ thường, gõ thiếu gạch, gõ O thay 0 đều được. Gõ sai 5 lần thì Agent khoá 15 phút; khởi động lại Máy không xoá được khoá (mục 4) | Ngắn hơn, 12 ký tự, dễ đọc hơn, nhưng ai vượt được bước khoá thì dò ra trong vài ngày. Dài hơn thì an toàn không tăng đáng kể mà dễ gõ sai |
| Đ2 | Lý do huỷ đăng ký, lấy mã và cấp lại bí mật là một dòng chữ tự nhập, 1–500 ký tự, như lý do ở trang IoC. Nó nằm trong kiểm toán và hiện trên trang Máy cho cả ba vai trò | Chọn từ danh sách cố định thì gọn, nhưng không ghi được "bán cho công ty X, biên bản 12/2027" |
| Đ3 | Agent đã huỷ đăng ký hoặc bị thu hồi mà sau đó mới gỡ thì **không báo về được**, vì không còn chứng chỉ. Trang ghi "Đã cấp mã gỡ lúc…, chưa có xác nhận đã gỡ" mãi mãi. Muốn có xác nhận thì gỡ trước bằng mã; gỡ xong Máy tự thành Đã gỡ, không cần huỷ đăng ký nữa. Hộp huỷ đăng ký nhắc điều này | Phải mở thêm một cổng nhận tin từ Máy không có chứng chỉ, kèm giới hạn tần suất và cách kiểm riêng, chỉ để có dòng xác nhận cho Máy đã ngừng quản lý |
| Đ4 | Máy đang có yêu cầu cài lại chờ duyệt mà bị huỷ đăng ký: yêu cầu đó đóng lại, và bản cài đang chờ tự đăng ký lại một lần. Token còn dùng được thì nó **vào thẳng, không cần ai duyệt**. Hộp huỷ đăng ký cảnh báo khi có yêu cầu như vậy | Yêu cầu treo tới hết hạn 24 giờ. Hoặc người ở tại Máy phải chạy lại bộ cài |
| Đ5 | Trang Máy mặc định chỉ hiện Máy đang quản lý, như hiện nay. Máy đã huỷ đăng ký hoặc đã gỡ xem ở bộ lọc **Đã kết thúc** | Hôm nay các Máy đó biến mất hẳn khỏi danh sách. Để lẫn vào danh sách mặc định thì sau một năm nó đầy Máy đã thanh lý |
| Đ6 | Trong lúc chờ Agent nhận bí mật mới, vẫn lấy được mã theo bí mật **cũ** | Bấm Cấp lại cho một Máy đang mất mạng là từ đó không lấy được mã nào cho nó nữa, đúng lúc cần gỡ nhất |
| Đ7 | Server đối chiếu **đúng mã vừa dùng**, nhờ tin gỡ mang giờ hết hạn của nó, và cho lệch 5 phút. Dùng mã đã hết hạn, hoặc mã cấp **trước** lần Cấp lại bí mật gần nhất, thì mức Cao, kể cả khi Máy đó đang có một mã khác còn hạn. Chặt hơn Q30 một chút | Chỉ hỏi "có mã nào còn hạn không" thì ai giữ mã cũ chỉ cần chờ lúc có mã mới là gỡ mà không ai hay. Mã đã bị huỷ vì lộ mà dùng kịp trước khi Agent nhận bí mật mới cũng lọt |
| Đ8 | Trong 7 ngày sau một lần khôi phục database, gỡ bằng mã còn hạn mà server không có hồ sơ thì cảnh báo mức **Trung bình**, ghi rõ là không đối chiếu được | Mức Cao thì mọi lần gỡ đúng quy trình bằng mã cấp trong khoảng từ lúc sao lưu tới lúc khôi phục đều thành báo động giả. Mức Thấp thì che mất một lần gỡ thật sự đáng ngờ |
| Đ9 | Gỡ Agent thì **xoá luôn các tệp trong khu cách ly**, và chỉ chờ tối đa 30 giây để báo về server; sự kiện chưa gửi thì bỏ. Hộp lấy mã nói Máy đang giữ bao nhiêu tệp cách ly | Để lại thì mã độc nằm trên Máy mà không còn ai canh. Trả về chỗ cũ thì tệ hơn |
| Đ10 | Agent chỉ được xoá danh tính khi server **có bằng chứng** là bản cài đã kết thúc hoặc chứng chỉ đã bị thu hồi. Server không có hồ sơ của nó, hoặc thấy chứng chỉ ngoài thời hạn, thì chỉ bảo nối lại sau 5 phút, Agent giữ nguyên khoá và hàng đợi | Từ Đợt 4 Agent xoá khoá và hàng đợi khi nghe "đã huỷ đăng ký". Hôm nay server trả đúng câu đó trong cả hai ca kia. Một lần nạp nhầm bản sao cũ, hoặc đồng hồ máy chủ lùi vài giờ, là hàng loạt Máy mất danh tính và phải cài lại từng cái |
| Đ11 | Chốt tên hai quyền đang là đề xuất ở 06.23: `agents.unenroll` và `uninstall_codes.write` | Phải đặt tên khác trước khi viết mã |
| Đ12 | Kiểm toán hỏng đúng lúc áp một tin gỡ thì **vẫn ghi Đã gỡ và vẫn gửi cảnh báo**, chỉ thiếu dòng kiểm toán; việc đó được đếm và báo vận hành | Agent đã gỡ rồi, từ chối không làm nó quay lại. Chờ kiểm toán chạy lại thì một tin giữ hàng nghìn Máy cùng partition: lần quét gần nhất và danh sách cách ly của chúng đứng yên |

## 2. Ví dụ xuyên suốt

Thứ Hai 04/01/2027. Phòng Kế toán thanh lý KT-09 và chuyển KT-12 cho phòng Kinh doanh.

```text
09:00  hoa (Administrator) lấy mã gỡ cho KT-09   lý do "thanh lý, biên bản 12", hạn 24 giờ
                                                 mã 10G7-0RD7-XVR3-5Z0Y hiện một lần, dùng tới 09:00 thứ Ba
09:12  An ở tại KT-09 gõ mã vào bộ gỡ            Agent kiểm mã, báo server, chờ Ack, rồi tự gỡ
09:12  Console                                   KT-09 "Đã gỡ lúc 09:12", vào bộ lọc Đã kết thúc; cảnh báo mức Thấp
09:20  hoa huỷ đăng ký KT-12, đang tắt           lý do "chuyển phòng Kinh doanh"; lệnh quét đang chờ bị huỷ theo
10:05  KT-12 bật lên                             nối tới server, bị đóng phiên với lý do đã huỷ đăng ký
                                                 Agent xoá khoá và chứng chỉ, giữ bí mật mã gỡ, thôi nối lại
10:30  Bình cài lại KT-12 bằng token Kinh doanh  vào thẳng, không chờ duyệt; lịch sử cũ của KT-12 còn nguyên
```

Thứ Hai tuần sau, Cường còn giữ một mã cấp cho KT-03 đã hết hạn bốn ngày. Cường lùi đồng hồ của KT-03 rồi gõ mã đó. Agent chỉ biết giờ của Máy nên chấp nhận và gỡ. Tin gỡ tới server, server so với giờ của mình: SOC có một cảnh báo mức **Cao** cho KT-03.

## 3. Huỷ đăng ký

### 3.1 Vòng đời của một bản cài

Đang hoạt động và mất liên lạc lâu là một trạng thái trong database (`active`); "mất liên lạc lâu" được tính lúc đọc.

| Đang ở | Sang | Ai làm, khi nào | Cài lại trên Máy đó thì |
| --- | --- | --- | --- |
| Đang hoạt động | Đã huỷ đăng ký | Administrator bấm Huỷ đăng ký (mục 3.2) | Vào thẳng, theo nhóm của token |
| Đang hoạt động | Đã gỡ | Agent báo đã gỡ (mục 5.2) | Vào thẳng |
| Đang hoạt động | Bị thay thế | Administrator duyệt cài lại (đã có) | Bản mới là Agent hiện hành, lần cài sau lại phải duyệt |
| Đang hoạt động | Đang hoạt động, chứng chỉ đã thu hồi | Thu hồi khẩn cấp (đã có) | Phải chờ duyệt, vì bản cài này vẫn là Agent hiện hành |
| Đang hoạt động, chứng chỉ đã thu hồi | Đã huỷ đăng ký | Administrator huỷ đăng ký sau khi đã thu hồi | Vào thẳng |
| Đã huỷ đăng ký | Đã gỡ | Tin gỡ đã tới server trước lúc huỷ, nhưng được đọc sau | Vào thẳng |
| Bị thay thế | Bị thay thế, có giờ gỡ | Như dòng trên | Không đổi |
| Đã gỡ | | Không đi đâu nữa | |

Bản ghi của bản cài đã kết thúc không bao giờ bị xoá, nên sự kiện, cảnh báo và lịch sử lệnh cũ vẫn tra được.

Đăng ký, duyệt cài lại, huỷ đăng ký và áp tin gỡ đều lấy **khoá của Máy** trước, nên chạy lần lượt. Huỷ đăng ký đua với một lần cài lại thì chỉ có hai kết quả: huỷ trước rồi bản mới vào thẳng, hoặc bản mới xin duyệt trước rồi yêu cầu đó bị đóng (Đ4).

### 3.2 Giao dịch huỷ đăng ký

Tất cả nằm trong một giao dịch. Bước nào hỏng, kể cả kiểm toán, thì không có gì thay đổi và người bấm nhận 503.

```sql
-- $1 là Máy, $2 là bản cài. Cùng khoá với đăng ký và duyệt cài lại (06.11).
SELECT pg_advisory_xact_lock(hashtextextended('machine-id:' || $1::text, 0));

-- Khoá bản cài như mở phiên, thu hồi và tạo lệnh. Không có dòng thì NOT_FOUND; nhóm ngoài phạm vi thì FORBIDDEN.
SELECT group_id, lifecycle::text FROM agent
WHERE agent_id = $2::uuid AND machine_id = $1::uuid FOR NO KEY UPDATE;

-- Câu riêng: đặt chung với câu khoá thì PostgreSQL lấy giờ trước khi chờ khoá.
SELECT clock_timestamp();
```

- `unenrolled` rồi thì trả lại kết quả cũ, không ghi gì thêm. Hai người cùng bấm, hoặc bấm lại vì mất mạng, chỉ ra một lần huỷ.
- `replaced` hoặc `uninstalled` thì trả `AGENT_ENDED`: bản cài này đã kết thúc theo cách khác.
- Còn lại thì làm tiếp:

```sql
UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1;

-- Yêu cầu cài lại đang nhắm tới bản cài này: không còn gì để thay, nên không cần duyệt nữa (mục 3.4).
UPDATE enrollment_request SET status = CASE WHEN expires_at <= $2 THEN 'expired' ELSE 'stale' END, decided_at = $2
WHERE machine_id = $3 AND target_agent_id = $1 AND status = 'pending'; -- Có machine_id để dùng index đang có.

-- $6 là số yêu cầu câu trên vừa đóng, lưu lại để lần bấm lại sau khi mất phản hồi vẫn báo được.
INSERT INTO agent_unenrollment (agent_id, unenrolled_at, reason, unenrolled_by, unenrolled_by_name, closed_requests)
VALUES ($1, $2, $3, $4, $5, $6);
```

**Bí mật đang chờ giao** (mục 6) phải bị xoá ở mọi đường thu hồi chứng chỉ, vì từ đó không giao được nữa: huỷ đăng ký, gỡ, duyệt cài lại, thu hồi khẩn cấp và CLI. Đặt câu này trong `revokeAgentCertificates`, hàm mà cả năm đường cùng gọi. Mã theo bí mật hiện tại vẫn lấy được.

```sql
DELETE FROM agent_secret_rotation WHERE agent_id = $1;
```

Trong cùng giao dịch, theo thứ tự khoá đang có ([LLD 9.3 mục 4.3](09-03-gui-xuong-agent.md#43-thứ-tự-khoá)): thu hồi chứng chỉ bằng `revokeAgentCertificates`, kết thúc lệnh bằng `endAgentCommands` với lý do mới `agent_unenrolled`, ghi kiểm toán, thêm dòng cảnh báo vào outbox. Chứng chỉ đã thu hồi khẩn cấp từ trước thì bước thu hồi không đổi gì, và lần thu hồi cũ giữ nguyên lý do.

Commit xong mới phát `CERTIFICATE_REVOKED` lên `agent.downlink`. Mất thông báo thì Gateway vẫn thấy ở lần hỏi 10 giây một lần (06.11).

**Thu hồi khẩn cấp** chỉ thêm việc xoá bí mật đang chờ. Nó vẫn chạy được khi kiểm toán hỏng, có bằng chứng dự phòng, và bản cài vẫn là Agent hiện hành.

### 3.3 Agent nghe gì và dọn gì

Hôm nay Gateway đóng phiên với `CERT_REVOKED` cho mọi chứng chỉ bị thu hồi. Bản này phân biệt, và chỉ nói "đã kết thúc" khi có bằng chứng (Đ10). Năm chỗ cùng theo bảng dưới, xét **vòng đời trước, thu hồi sau**: danh sách thu hồi, `OpenSession`, `CheckSessions`, và hai hàm kiểm phiên `lockCurrentSession`, `lockUplink`. Hôm nay cả năm xét thu hồi trước. Bốn chỗ sau trả `UNENROLLED` khi chứng chỉ ngoài thời hạn, và trừ `CheckSessions` thì cả khi không có hồ sơ.

| Bản cài | Agent nhận |
| --- | --- |
| Đã huỷ đăng ký, đã gỡ, bị thay thế | `UNENROLLED` |
| Còn là Agent hiện hành, chứng chỉ bị thu hồi khẩn cấp | `CERT_REVOKED` |
| Server không có hồ sơ của bản cài hoặc chứng chỉ, dù Agent CA đã ký nó | `SERVER_UNAVAILABLE`, chờ 5 phút |
| Chứng chỉ ngoài thời hạn theo đồng hồ PostgreSQL | `SERVER_UNAVAILABLE`, chờ 5 phút. Chứng chỉ mới cấp chỉ lùi 1 giờ, nên đồng hồ máy chủ lùi vài giờ là nó thành "chưa có hiệu lực" |

Với `UNENROLLED` và `CERT_REVOKED` Agent làm như nhau, chỉ khác câu hiện cho người dùng Máy. **Trừ khi đang gỡ**: đã qua bước 1 ở mục 5.1 thì mọi lý do đóng phiên đều không dừng được việc gỡ. Chỉ dọn khi `agent_id` của phiên vừa bị đóng trùng với danh tính đang lưu: lý do đóng tới trễ từ một phiên của bản cài cũ không được xoá danh tính vừa đăng ký lại.

1. Trong một giao dịch của tệp trạng thái: ghi "đã kết thúc", xoá khoá riêng, chứng chỉ, hàng đợi gửi và sổ lệnh. Mất điện trước khi xong thì lần bật sau làm lại từ đầu, vì server vẫn trả đúng lý do đó.
2. Thôi nối lại. Khởi động lại cũng không nối.
3. **Giữ** `agent_id`, bí mật mã gỡ, số lần gõ sai, khu cách ly, policy và ngoại lệ tệp cuối cùng. Phần bảo vệ tại Máy vẫn chạy theo policy đó, nhưng không nhận chữ ký mới vì tải gói cũng cần chứng chỉ. Agent giả lập không có phần bảo vệ chạy riêng, nên lệnh `session` của nó dừng hẳn ở bước 2.

### 3.4 Cài lại

**Bản cài đã kết thúc** đăng ký lại bằng token ngay trên phần mềm đang có, không cần gỡ trước. Agent sinh `install_id` và khoá mới; dùng `install_id` cũ thì server trả `ENROLLMENT_AGENT_TERMINATED` như hiện nay. Bí mật của bản cài cũ được giữ cho tới khi bí mật mới đã lưu xong, để lúc nào cũng có một mã gỡ dùng được. Trong khoảng ngắn đó, mã khớp với bí mật của bản cài cũ thì Agent gỡ mà không gửi tin: tin sẽ mang `agent_id` mới, server không có mã nào của nó và báo mức Cao sai.

**Bản cài mà server không có hồ sơ** (sau khi khôi phục database) tự nó không làm gì ngoài thử lại. Người ở tại Máy chạy lại bộ cài với một token để đăng ký mới. Agent chỉ bỏ danh tính và hàng đợi cũ **sau khi đã lưu chứng chỉ mới**: yêu cầu bị từ chối thì vẫn còn đường nối lại khi server nạp lại bản sao mới hơn. Máy còn Agent hiện hành trong bản sao thì yêu cầu đó phải chờ duyệt. Phải đăng ký lại xong mới lấy được mã gỡ, vì server không có bí mật của bản cài cũ.

**Bản cài đang chờ duyệt** thì lần hỏi kế tiếp nhận `APPROVAL_STALE`. Agent tự sinh `install_id` và khoá mới rồi đăng ký lại bằng đúng token đó, **một lần**. Máy không còn Agent hiện hành nên nó vào thẳng, nếu token vẫn còn hạn và còn lượt. Lần thứ hai còn nhận `APPROVAL_STALE` thì Agent dừng và báo, để không lặp mãi khi có người cứ thay Agent cũ.

Bản cài mới có `agent_id` mới, nên tự nó không thấy lệnh, ngoại lệ tệp hay bí mật của bản cài cũ: mọi thứ đó gắn với `agent_id`.

## 4. Mã gỡ

### 4.1 Khuôn của mã

16 ký tự base32 kiểu Crockford (`0123456789ABCDEFGHJKMNPQRSTVWXYZ`, mỗi ký tự 5 bit), viết thành bốn nhóm:

| Ký tự | Bit | Nội dung |
| --- | --- | --- |
| 1 | 5 | Phiên bản của cách tính. Hiện là `1` |
| 2–6 | 25 | Giờ hết hạn, là số phút từ 00:00 UTC ngày 01/01/2026. Đủ tới năm 2089 |
| 7–16 | 50 | Phần xác thực: 50 bit đầu của HMAC-SHA-256 |

HMAC dùng khoá là 32 byte bí mật mã gỡ, và nội dung là chuỗi chữ sau, không có xuống dòng:

```text
edr:uninstall-code:1:<agent_id chữ thường>:<số phút, viết thập phân>
```

Mỗi phần của chuỗi có một việc: tên và số phiên bản để không ai dùng bí mật này cho việc khác mà ra cùng kết quả; `agent_id` để mã của Agent khác sai; số phút để sửa giờ là sai.

**50 bit có đủ không.** Người dò phải thử trực tiếp trên Máy, và mỗi 15 phút chỉ được 5 lần: hàng tỉ năm. Ai vượt được cả bước khoá, thử nghìn lần mỗi giây, vẫn mất hàng chục nghìn năm. Người đủ quyền để thử nhanh hơn nữa thì đã đọc được bí mật, lúc đó mã dài bao nhiêu cũng như nhau.

Giờ hết hạn làm tròn **lên** phút kế tiếp. Hai người cùng lấy mã trong một phút với cùng hạn thì nhận cùng một mã; mỗi người vẫn có một dòng hồ sơ.

### 4.2 Ví dụ kiểm bằng tay

Bí mật là 32 byte `00 01 02 … 1f`, chỉ để thử. Bản cài `3f2b8c1e-5d47-4a90-9c1b-7e6a2d4f8b05`, hết hạn 09:00 giờ Việt Nam ngày 05/01/2027, tức 02:00 UTC, là phút thứ 531.480.

```bash
printf 'edr:uninstall-code:1:3f2b8c1e-5d47-4a90-9c1b-7e6a2d4f8b05:531480' |
  openssl dgst -sha256 -mac HMAC -macopt hexkey:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f
# 69fbbc0cbf078c2e119c1f75467b6688c2f031835e5f9a893c2ff452f8d68395
```

50 bit đầu viết bằng base32 là `D7XVR35Z0Y`. Số 531.480 viết bằng 5 ký tự là `0G70R`. Ghép với phiên bản: `1` `0G70R` `D7XVR35Z0Y`, chia bốn nhóm thành `10G7-0RD7-XVR3-5Z0Y`.

### 4.3 Agent kiểm mã

Làm theo thứ tự, dừng ở bước đầu tiên không đạt:

1. **Đang bị khoá** thì từ chối, nói còn bao lâu. Không kiểm gì thêm.
2. **Dọn chữ gõ vào:** đổi thành chữ hoa, bỏ dấu cách và gạch, `O` thành `0`, `I` và `L` thành `1`. Không đủ 16 ký tự hoặc có ký tự lạ thì báo "Mã phải có 16 ký tự, xem lại mã vừa gõ". Ký tự đầu là phiên bản Agent không biết thì báo "Xem lại ký tự đầu của mã; nếu đúng thì Agent này cũ quá, cần nâng cấp". Cả hai không tính là một lần sai, vì chưa so với bí mật nào.
3. **Ghi trước lần thử này xuống đĩa**, rồi mới tính và so phần xác thực, trong thời gian không đổi. Agent đang giữ hai bí mật (mục 6.1) thì so với cả hai, không dừng ở cái đầu khớp. Không ghi được đĩa thì từ chối: nếu không thì chỉ cần làm đầy đĩa là dò mã được mãi.
4. **Không khớp** thì báo "Mã không đúng cho Máy này" và giữ lần sai vừa ghi. Lần thứ năm liên tiếp thì khoá 15 phút.
5. **Khớp mà đã hết hạn** theo giờ của Máy thì báo "Mã đã hết hạn lúc…; giờ của Máy này đang là…", để người ở đó nhận ra đồng hồ Máy sai. Bỏ lần sai vừa ghi, vì mã đúng là mã thật.
6. **Khớp và còn hạn** thì gỡ (mục 5.1).

15 phút khoá đo bằng thời gian Agent chạy, không bằng đồng hồ của Máy, nên chỉnh giờ không rút ngắn được. Agent khởi động lại khi đang khoá thì khoá lại đủ 15 phút. Hết khoá thì đếm lại từ đầu. Nhiều tiến trình cùng nhận mã thì dùng chung số lần sai trên đĩa, và mỗi bên chỉ mở được đúng lần khoá nó đã đo đủ 15 phút: thiếu điều này thì mở sẵn mười cửa sổ gỡ là có thêm mười lần năm lượt gõ.

Agent chỉ xét đồng hồ của Máy, kể cả khi đang có mạng (ADR 0016). Dùng giờ server khi có mạng không chặn thêm được ai: người muốn dùng mã cũ chỉ cần rút dây mạng.

### 4.4 Server cấp mã

Một giao dịch, sau khi khoá bản cài và kiểm quyền, phạm vi nhóm. Giờ cấp đọc bằng câu riêng **sau khi có khoá**, như mục 3.2: đọc trước thì mã cấp ngay sau một lần Cấp lại lại mang giờ sớm hơn mốc huỷ, và gỡ đúng quy trình thành cảnh báo mức Cao.

| Bản cài | Trả về |
| --- | --- |
| Agent chưa từng khai biết kiểm mã (bản cũ) | `AGENT_UNSUPPORTED` |
| Chưa từng xác nhận đã lưu bí mật | `UNINSTALL_SECRET_NOT_STORED` |
| Đã báo mất bí mật | `UNINSTALL_SECRET_LOST` |
| Còn lại, dù đang hoạt động hay đã kết thúc | Mã |

```sql
-- $3 là giờ hết hạn đã làm tròn lên phút, $4 là phiên bản bí mật vừa dùng để tính mã. Không có cột nào giữ mã.
INSERT INTO agent_uninstall_code (code_id, agent_id, issued_at, expires_at, secret_version, reason, issued_by, issued_by_name)
VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7);
```

Đang chờ Agent nhận bí mật mới thì mã vẫn tính theo bí mật cũ (Đ6), và hộp nói mã này hết dùng được khi Máy nhận bí mật mới.

Mã được tính **trước** khi commit và chỉ trả **sau** khi commit. Kiểm toán hỏng, hay không giải mã được bí mật, thì không ai nhận được mã. Phản hồi bị mất trên đường thì lấy mã mới; hồ sơ có hai dòng.

Bí mật dạng rõ được xoá khỏi bộ nhớ ở mọi nhánh thoát. Mã và bí mật không vào log, bus, kiểm toán hay thông điệp lỗi.

## 5. Gỡ và báo về

### 5.1 Agent gỡ

Mã đúng thì Agent làm lần lượt:

1. Ghi "đang gỡ" kèm giờ hết hạn của mã. Từ đây không gì dừng được việc gỡ, và Máy khởi động lại thì Agent làm tiếp, không hỏi mã lần nữa. Rồi xếp **tin gỡ** vào hàng đợi luồng SCAN, bỏ bớt telemetry cũ nếu đầy. Vẫn không có chỗ, đĩa không ghi được, không còn chứng chỉ, hoặc Gateway cũ chưa nhận tin này (mục 8.1), thì bỏ tin và đi thẳng sang bước 3: mã đúng thì phải gỡ được.
2. Gửi luồng SCAN, **tối đa 30 giây**, kể cả thời gian nối lại nếu đang mất kết nối. Dừng chờ khi có một trong ba thứ:
   - `Ack` của tin gỡ.
   - Phiên bị đóng với `UNENROLLED` hoặc `CERT_REVOKED`. Đây là chuyện thường: server có thể áp tin gỡ và thu hồi chứng chỉ **trước khi** Gateway kịp trả `Ack`. Agent không dọn theo mục 3.3 mà gỡ tiếp.
   - Hết 30 giây. Người ngồi trước Máy không chờ được lâu hơn, và Máy không có mạng là chuyện thường.

   Máy tắt giữa lúc này mà bật lại khi mã đã hết hạn theo giờ của Máy thì bỏ tin, gỡ luôn. Gửi đi thì server thấy một mã hết hạn và báo mức Cao cho một lần gỡ đúng quy trình.
3. Dừng phần bảo vệ, xoá khu cách ly, khoá, chứng chỉ, bí mật, hàng đợi, rồi phần mềm. Tệp trạng thái xoá sau cùng, để mất điện giữa chừng thì còn biết mà làm tiếp.

Mỗi lúc chỉ một tiến trình làm ba bước trên. Bên tới sau, như dịch vụ được bật lại đúng lúc người ở Máy đang gỡ, thì chờ, rồi dừng khi thấy bên trước đã gỡ xong. Hai bên cùng mở phiên thì phiên sau thay phiên trước và tin gỡ có thể mất; bên về sau còn có thể xoá nhầm bản cài mới vừa đăng ký.

Sự kiện chưa gửi thì mất. Chờ gửi hết hàng đợi có thể mất hàng giờ.

### 5.2 Agent Management áp tin gỡ

Consumer `agent.scan` đang có áp phần quét và cách ly của lô như cũ, rồi áp tin gỡ trong **một giao dịch riêng**, vì giao dịch này cần khoá của Máy còn phần kia thì không. Phần kia bị bỏ vì dữ liệu hỏng thì tin gỡ **vẫn được áp**; hôm nay hàm áp lô trả về ngay ở chỗ đó.

1. Khoá Máy, rồi khoá bản cài, như mục 3.2.
2. Tính kết luận về mã (mục 5.3) và ghi:

```sql
INSERT INTO agent_uninstall (agent_id, received_at, code_expires_at, verdict)
VALUES ($1, $2, $3, $4) ON CONFLICT (agent_id) DO NOTHING;
```

3. Không thêm được dòng nào là tin đã áp rồi: dừng, không đổi gì, không có cảnh báo thứ hai.
4. Thêm được thì đổi vòng đời, trừ bản cài đã bị thay thế; rồi thu hồi chứng chỉ, kết thúc lệnh với lý do `agent_uninstalled` và đóng yêu cầu cài lại đang chờ như mục 3.2:

```sql
UPDATE agent SET lifecycle = 'uninstalled' WHERE agent_id = $1 AND lifecycle IN ('active', 'lost', 'unenrolled');
```

5. Thêm dòng cảnh báo theo kết luận. ID lần phát sinh của cảnh báo tính từ `agent_id` (UUIDv5), không sinh ngẫu nhiên: khôi phục database rồi đọc lại đúng tin này thì Alert Management nhận ra đã có và bỏ.
6. Đặt `SAVEPOINT`, rồi ghi kiểm toán: một dòng `agent.uninstall` và một dòng `agent_command.cancel` cho mỗi lệnh bị huỷ, người thực hiện đều là chính Agent, kèm `agent_id` (bảng kiểm toán bắt buộc, còn hàm ghi kiểm toán của lệnh hôm nay không chép trường này). Hỏng thì quay về `SAVEPOINT`, ghi log, đếm, và vẫn commit phần còn lại (Đ12). Hồ sơ `agent_uninstall` không sửa được và cảnh báo là bằng chứng thay thế.

PostgreSQL lỗi tạm thời thì thử lại như mọi tin của consumer này. Bản cài không có trong database thì đếm và bỏ.

Áp xong thì **không** phát thông báo thu hồi: Gateway mà đóng phiên ngay thì Agent mất `Ack` của chính tin này (mục 5.1 bước 2). Gateway thấy ở lần hỏi 10 giây một lần, còn Agent thì đang tự gỡ. Giờ phát sinh của cảnh báo là giờ nhận tin, không phải giờ áp, để đọc lại sau khôi phục vẫn ra đúng cảnh báo cũ.

Gỡ bằng mã sai hạn vẫn đưa Máy sang Đã gỡ: Agent thật sự không còn trên Máy. Cảnh báo mức Cao nói phần còn lại.

### 5.3 Đối chiếu mã đã dùng

`received_at` là giờ server giữ chỗ bản ghi lần đầu, không phải lúc consumer đọc tới, nên consumer chậm không làm mã thành hết hạn.

```sql
-- $1 bản cài, $2 giờ hết hạn ghi trong tin gỡ (NULL khi vô lý, xem dưới), $3 giờ nhận.
SELECT CASE
  WHEN $2::timestamptz IS NULL THEN 'unknown'
  WHEN $3::timestamptz > $2 + interval '5 minutes' THEN 'expired' -- Dung sai lệch giờ giữa Máy và server.
  WHEN EXISTS (SELECT 1 FROM agent_uninstall_code c JOIN agent a USING (agent_id) WHERE a.agent_id = $1 AND c.expires_at = $2
    AND c.issued_at >= COALESCE(a.uninstall_codes_valid_from, '-infinity')) THEN 'valid'
  WHEN EXISTS (SELECT 1 FROM agent_uninstall_code WHERE agent_id = $1 AND expires_at = $2) THEN 'voided' -- Cấp trước lần Cấp lại gần nhất.
  -- Mã cấp trước lần khôi phục gần đây: hồ sơ có thể đã mất theo bản sao. Mã sống tối đa 7 ngày và làm tròn lên một phút.
  WHEN EXISTS (SELECT 1 FROM agent_restore_mark WHERE restored_at >= $2 - interval '7 days 1 minute') THEN 'unverified'
  ELSE 'unknown'
END;
```

| Kết luận | Nghĩa | Cảnh báo |
| --- | --- | --- |
| `valid` | Đúng mã server đã cấp, còn hạn | Thấp |
| `expired` | Mã đã hết hạn quá 5 phút lúc server nhận tin | Cao |
| `voided` | Mã đã bị huỷ bằng Cấp lại bí mật, nhưng Agent chưa kịp nhận bí mật mới | Cao |
| `unknown` | Server chưa từng cấp mã này | Cao |
| `unverified` | Không có hồ sơ, nhưng database vừa khôi phục nên hồ sơ có thể đã mất (Đ8) | Trung bình |

**Giờ hết hạn vô lý** là: vắng, không dương, lẻ phút, hoặc xa hơn giờ nhận quá 7 ngày 6 phút. Coi như không có, nên ra `unknown`. Thiếu chặn trên thì trong tuần sau khi khôi phục, một Agent bị chiếm quyền khai đại một giờ tương lai là hạ được cảnh báo từ Cao xuống Trung bình.

`expired` xét trước mọi thứ khác và không cần hồ sơ, nên khôi phục database không làm lọt một mã hết hạn. `unverified` chỉ có thể xảy ra trong 7 ngày sau lần khôi phục; mã cấp sau đó luôn có hồ sơ.

Tin gỡ do chính Agent khai. Agent bị chiếm quyền có thể khai đại một giờ, nhưng muốn ra `valid` thì phải biết đúng phút hết hạn của một mã đã cấp. Lùi đồng hồ quá xa thì Agent thấy chứng chỉ của Gateway chưa có hiệu lực nên không nối được, và lần gỡ đó không có tin, như gỡ lúc mất mạng.

### 5.4 Cảnh báo

Bốn loại mới, thêm vào bảng ở [06.19 mục 3.2](19-alert-management.md). Khuôn bản tin không đổi, nên Alert Management không phải nâng trước.

| `kind` | Tên hiện cho SOC | Mức độ, điểm | Gộp theo | `rule_id` |
| --- | --- | --- | --- | --- |
| `agent.unenrolled` | Agent đã bị huỷ đăng ký | Thấp, 10 | **Nhóm** | `cb87146e-4eac-433e-9298-47c1fd406b5c` |
| `agent.uninstalled` | Agent đã gỡ bằng mã | Thấp, 10 | **Nhóm** | `193b13e7-a502-4d54-b0a3-f6f211a94d79` |
| `agent.uninstalled_without_code` | Agent bị gỡ mà không có mã còn hạn | Cao, 70 | Máy | `886f83e7-1a1f-4f3f-a7a2-e58f0d52c3fd` |
| `agent.uninstalled_unverified` | Agent đã gỡ, chưa đối chiếu được mã | Trung bình, 40 | Máy | `67637743-5f72-4202-b3a7-e5ac748a3f29` |

Hai loại mức Thấp gộp theo nhóm như "Agent mới đăng ký": thanh lý 30 Máy trong một ngày là một dòng, mở ra có danh sách Máy. Mô tả của mức Cao nói việc cần xem: "Agent báo đã gỡ bằng một mã đã hết hạn, đã bị huỷ, hoặc server chưa từng cấp. Có thể ai đó dùng lại mã cũ sau khi lùi đồng hồ, hoặc đồng hồ của Máy chạy sai. Trang Máy ghi là trường hợp nào. Hỏi người đang giữ Máy."

### 5.5 Khi không có tin gỡ

Server **không bao giờ** tự suy ra là đã gỡ. Bản cài giữ trạng thái đang có, và trang ghi "Đã cấp mã gỡ lúc 09:00, chưa có xác nhận đã gỡ". Có hai trường hợp:

- **Gỡ lúc mất mạng.** Bản cài vẫn là Agent hiện hành, sau 30 ngày thành mất liên lạc lâu, và cài lại phải chờ duyệt. Trang gợi ý huỷ đăng ký khi đã biết chắc Máy gỡ rồi.
- **Đã huỷ đăng ký hoặc bị thu hồi rồi mới gỡ.** Agent không còn chứng chỉ nên không báo được (Đ3). Trang nói thẳng là sẽ không có xác nhận.

## 6. Cấp lại bí mật

Dùng khi Agent báo mất bí mật, hoặc khi nghi bí mật hay mã đã lộ. Đây cũng là cách duy nhất làm một mã còn hạn hết dùng được.

### 6.1 Hai bí mật cùng lúc

Server giữ bí mật **hiện tại** và, khi có người bấm Cấp lại, thêm một bí mật **chờ giao**. Mã luôn tính theo bí mật hiện tại. Agent giữ bí mật cũ cho tới khi biết server đã ghi nhận bí mật mới.

Mọi tin về bí mật gửi xuống đều nói server **đang dùng phiên bản nào** (`current_version`). Agent chỉ có một quy tắc xoá: bỏ các bí mật có số nhỏ hơn phiên bản đó, và chỉ khi nó đang giữ chính phiên bản đó. Nó không bao giờ bỏ một bí mật chỉ vì vừa nhận cái mới hơn. Thiếu quy tắc này thì mất một tin `ACKNOWLEDGED` rồi cấp lại lần nữa là Agent bỏ đúng bí mật server đang dùng. Bình thường Agent giữ một hoặc hai cái. Trần là 4, chỉ chạm tới khi khôi phục database nhiều lần; đầy thì bỏ cái có số nhỏ nhất, trừ cái server đang dùng và cái vừa nhận. Nhận một bí mật trùng số với cái đang giữ mà khác nội dung thì Agent giữ cái cũ, ghi log và không báo gì: báo đã lưu là nói sai.

| Bước | Server tính mã theo | Agent nhận mã theo |
| --- | --- | --- |
| Trước khi cấp lại | 1 | 1 |
| Đã bấm Cấp lại, Agent chưa nhận | 1 | 1 |
| Agent đã lưu bí mật 2, server chưa biết | 1 | 1 và 2 |
| Server đã ghi nhận, Agent chưa nghe | 2 | 1 và 2 |
| Agent nghe server ghi nhận | 2 | 2 |

Ở dòng nào thì bí mật server đang dùng cũng nằm trong những cái Agent nhận. Mất mạng ở bước nào thì hai bên dừng ở dòng đó và vẫn khớp nhau.

Mã cũ hết dùng được khi Agent nghe server ghi nhận, thường là ngay sau khi nó lưu. Trước lúc đó mã cũ vẫn gỡ được Máy, nên server ghi mốc `uninstall_codes_valid_from` ngay lúc bấm Cấp lại: gỡ bằng mã cấp trước mốc này là mức Cao (mục 5.3), dù Agent chấp nhận nó.

### 6.2 Đường đi

1. **Administrator bấm Cấp lại.** Trong một giao dịch: khoá bản cài, sinh bí mật mới, mã hoá, lưu vào `agent_secret_rotation`, đặt `uninstall_codes_valid_from` là giờ đọc sau khi có khoá (mục 3.2), ghi kiểm toán. Đang có một lần chờ thì giữ nguyên bí mật đang chờ, nhưng **vẫn dời mốc và ghi kiểm toán**: người bấm lần hai muốn huỷ cả những mã vừa lấy trong lúc chờ.

   Số phiên bản mới là số lớn hơn giữa "phiên bản hiện tại cộng 1" và giờ PostgreSQL tính bằng mili giây. Chỉ cộng 1 thì sau một lần khôi phục, server cấp lại đúng số đã dùng cho một bí mật khác. Agent chỉ so số khi mở phiên, nên hai bên giữ hai bí mật khác nhau mà không ai biết.

| Bản cài | Trả về |
| --- | --- |
| Đã kết thúc, hoặc chứng chỉ bị thu hồi hay hết hạn | `AGENT_ENDED` kèm `ended_reason` nêu đúng trường hợp nào: không còn đường nào đưa bí mật mới xuống |
| Agent chưa khai biết kiểm mã | `AGENT_UNSUPPORTED` |
| Chưa từng xác nhận bí mật đầu tiên | `UNINSTALL_SECRET_NOT_STORED`: chưa có gì để thay |

2. **Báo Gateway** bằng loại thông báo mới `UNINSTALL_SECRET_CHANGED`. Máy đang tắt thì bí mật chờ tới lần nối sau, không có hạn. Mất thông báo thì lần đối chiếu 60 giây bù (`uninstall_secret_waiting`). Phiên đã được giao **đúng phiên bản này** trong vòng một giờ thì cờ đó tắt: Máy đầy đĩa không lưu được mà cứ giao lại mỗi phút là 1.440 dòng kiểm toán một ngày.
3. **Gateway** gọi `GetUninstallSecret` như lúc mở phiên. Có bí mật chờ giao và phiên khai biết kiểm mã thì Agent Management trả nó với trạng thái `PENDING` và phiên bản mới, sau khi ghi kiểm toán. Gateway đẩy `UninstallSecretOffer` giữa phiên, và thay trạng thái bí mật nó đang giữ cho phiên đó bằng trạng thái mới. Chưa lấy được, lúc mở phiên (`DEFERRED`) hay giữa phiên, thì giữ trạng thái cũ và hỏi lại mỗi 60 giây tới khi được. Agent Management có thể đã ghi là giao rồi mới mất câu trả lời, và khi đó cờ đối chiếu tắt một giờ.
4. **Agent** lưu cạnh bí mật cũ rồi báo `STORED`, và báo lại mỗi 60 giây, tối đa 5 lần, tới khi nghe `ACKNOWLEDGED`. Agent không giữ phiên bản `current_version` mà server vừa nói thì báo mất phiên bản đó, và cũng báo lại như vậy tới khi nghe trạng thái `LOST`. Thiếu bước báo lại thì một lần gọi nội bộ quá hạn, dù đã ghi xong, để Agent nhận cả mã cũ suốt phiên đó. Không lưu được thì không báo gì; server giao lại sau một giờ hoặc ở phiên sau. Báo `STORED` cho một bí mật đã báo mất thì bị từ chối (`SECRET_LOST`): hai báo cáo trái nhau thì tin cái làm trang đòi xử lý. Nhận lại đúng bí mật đang có thì chỉ báo lại. Agent chỉ báo về bí mật mà phiên này đã nhắc tới. Với phiên khai `uninstall_code_version` từ 1, Gateway chuyển mọi báo cáo cho Agent Management xét, không đóng `PROTOCOL_ERROR` khi phiên bản nó đang giữ là 0 như hiện nay: Agent coi lý do đó là lỗi vĩnh viễn và ngừng hẳn.
5. **Agent Management** đưa bí mật mới lên làm hiện tại:

```sql
-- $1 bản cài, $2 phiên bản Agent báo đã lưu, $3 giờ. Phiên này phải đã được giao đúng phiên bản đó.
WITH ready AS (
  DELETE FROM agent_secret_rotation WHERE agent_id = $1 AND secret_version = $2
  RETURNING secret_version, secret_enc, key_version
)
UPDATE agent SET uninstall_secret_version = ready.secret_version, uninstall_secret_enc = ready.secret_enc,
  uninstall_secret_key_version = ready.key_version, uninstall_secret_stored_at = $3, uninstall_secret_lost_at = NULL
FROM ready WHERE agent.agent_id = $1;
```

6. **Gateway** gửi `UninstallSecretSession` với trạng thái mới, `ACKNOWLEDGED` hoặc `LOST`, sau mỗi báo cáo được nhận, kể cả báo cáo lặp, **chỉ trên phiên khai `uninstall_code_version` từ 1**. Agent bản cũ gặp loại tin này thì coi là trả lời sai cho lô nó vừa gửi và ngừng gửi hẳn, ngay ở lần nhận bí mật đầu tiên. Agent xoá bí mật cũ theo quy tắc ở mục 6.1. Mất tin này thì `current_version` trong `HelloResult` của phiên sau, hoặc trong lần giao kế tiếp, nói lại đúng điều đó.

Agent báo **mất** bí mật thì trang hiện "Cần xử lý" như hiện nay, và không lấy được mã cho tới khi cấp lại xong. Agent đã kết thúc mà mất bí mật thì không cấp lại được nữa. Cách còn lại là đăng ký lại bằng token rồi lấy mã của bản cài mới, và trang nói vậy.

## 7. Dữ liệu

Migration `00027_vong_doi_va_ma_go.sql`. Bốn cột thêm vào hai bảng đang có đều có mặc định cố định hoặc để trống, nên không phải ghi lại bảng; phần còn lại là bảng mới. Không có việc chép dữ liệu cũ.

```sql
-- +goose Up
-- Huỷ đăng ký, mã gỡ và cấp lại bí mật (LLD 9.7 mục 7).
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá bảng agent lâu hơn 5 giây; lỗi thì chạy lại migration.

ALTER TABLE agent
  -- Phiên bản mã gỡ Agent khai biết kiểm ở phiên gần nhất. 0 là chưa biết, server không cấp mã. Gateway bản cũ không
  -- chuyển trường này: khi đó giữ giá trị cũ, nếu không thì lùi Gateway là mọi Máy thôi lấy được mã.
  ADD COLUMN uninstall_code_version smallint NOT NULL DEFAULT 0
    CONSTRAINT agent_uninstall_code_version_range CHECK (uninstall_code_version BETWEEN 0 AND 31),
  -- Lúc bấm Cấp lại gần nhất, kể cả khi đang có một lần chờ. Mã cấp trước giờ này là đã bị huỷ, dù Agent có thể chưa biết. NULL là chưa cấp lại lần nào.
  ADD COLUMN uninstall_codes_valid_from timestamptz;
ALTER TABLE agent_session
  -- Khai trong Hello của chính phiên này: chỉ phiên biết kiểm mã mới được giao bí mật thay thế.
  ADD COLUMN uninstall_code_version smallint NOT NULL DEFAULT 0
    CONSTRAINT agent_session_uninstall_code_version_range CHECK (uninstall_code_version BETWEEN 0 AND 31),
  ADD COLUMN uninstall_secret_offered_at timestamptz; -- Đi cùng uninstall_secret_offered_version: quá một giờ chưa lưu thì giao lại.

-- Hai lý do mới khi lệnh bị huỷ theo bản cài.
ALTER TABLE agent_command DROP CONSTRAINT agent_command_cancel_reason_check,
  ADD CONSTRAINT agent_command_cancel_reason_check CHECK (cancel_reason IN
    ('user', 'agent_replaced', 'certificate_revoked', 'database_restored', 'agent_unenrolled', 'agent_uninstalled'));

-- Một dòng cho mỗi bản cài đã huỷ đăng ký.
CREATE TABLE agent_unenrollment (
  agent_id           uuid PRIMARY KEY REFERENCES agent, -- Mỗi bản cài chỉ huỷ được một lần.
  unenrolled_at      timestamptz NOT NULL, -- Giờ PostgreSQL trong giao dịch huỷ.
  reason             text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500), -- Một dòng do Administrator nhập.
  unenrolled_by      uuid NOT NULL, -- Người huỷ.
  unenrolled_by_name text NOT NULL, -- Tên đăng nhập lúc huỷ, để trang không phải hỏi Identity & Access.
  closed_requests    int NOT NULL CHECK (closed_requests >= 0) -- Số yêu cầu cài lại bị đóng theo.
);

-- Mỗi lần lấy mã là một dòng. Không có cột nào chứa mã hay phần xác thực của nó.
CREATE TABLE agent_uninstall_code (
  code_id        uuid PRIMARY KEY, -- Hai người lấy mã trong cùng một phút có cùng mã nhưng khác dòng.
  agent_id       uuid NOT NULL REFERENCES agent, -- Bản cài mà mã dùng được.
  issued_at      timestamptz NOT NULL, -- Giờ PostgreSQL.
  expires_at     timestamptz NOT NULL CHECK (date_trunc('minute', expires_at) = expires_at), -- Đúng giờ ghi trong mã, chẵn phút.
  secret_version bigint NOT NULL CHECK (secret_version > 0), -- Bí mật đã dùng; nhỏ hơn bí mật hiện tại là mã không còn dùng được.
  reason         text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500), -- Một dòng do Administrator nhập.
  issued_by      uuid NOT NULL, -- Người lấy mã.
  issued_by_name text NOT NULL, -- Tên đăng nhập lúc lấy mã.
  CHECK (expires_at > issued_at AND expires_at <= issued_at + interval '7 days 1 minute') -- Dài nhất 7 ngày, làm tròn lên phút.
);
-- Trang Máy đọc lần cấp mới nhất; bước đối chiếu mã tìm theo bản cài rồi so giờ hết hạn.
CREATE INDEX agent_uninstall_code_by_agent ON agent_uninstall_code (agent_id, issued_at DESC, code_id);

-- Bí mật mới đang chờ Agent nhận, tối đa một cho mỗi bản cài.
CREATE TABLE agent_secret_rotation (
  agent_id          uuid PRIMARY KEY REFERENCES agent, -- Bản cài được cấp lại.
  secret_version    bigint NOT NULL CHECK (secret_version > 1), -- Lớn hơn phiên bản hiện tại, không dùng lại số cũ (mục 6.2).
  secret_enc        bytea NOT NULL, -- Mã hoá như agent.uninstall_secret_enc.
  key_version       text NOT NULL, -- Khoá đã mã hoá secret_enc.
  reason            text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500), -- Một dòng do Administrator nhập.
  requested_at      timestamptz NOT NULL, -- Giờ PostgreSQL.
  requested_by      uuid NOT NULL, -- Người yêu cầu.
  requested_by_name text NOT NULL -- Tên đăng nhập lúc yêu cầu.
);

-- Tin gỡ đầu tiên của mỗi bản cài. Khoá chính cũng là chỗ loại trùng.
CREATE TABLE agent_uninstall (
  agent_id        uuid PRIMARY KEY REFERENCES agent, -- Bản cài đã gỡ.
  received_at     timestamptz NOT NULL, -- Giờ server nhận bản ghi lần đầu.
  code_expires_at timestamptz, -- Giờ hết hạn của mã Agent nói đã dùng; NULL khi vắng hoặc vô lý.
  verdict         text NOT NULL CHECK (verdict IN ('valid', 'expired', 'voided', 'unknown', 'unverified')) -- Mục 5.3.
);

-- Mỗi lần khôi phục database là một dòng, để biết hồ sơ cấp mã có thể thiếu từ lúc nào.
CREATE TABLE agent_restore_mark (
  restored_at timestamptz PRIMARY KEY -- Lúc lệnh "command restored" chạy, khi dịch vụ còn dừng.
);

-- Danh sách Máy đã kết thúc tìm bản cài mới nhất của từng Máy.
CREATE INDEX agent_ended ON agent (machine_id) WHERE lifecycle IN ('unenrolled', 'uninstalled');

-- Hồ sơ huỷ, cấp mã, gỡ và khôi phục chỉ được thêm, runtime không sửa và không xoá được.
GRANT SELECT, INSERT ON agent_unenrollment, agent_uninstall_code, agent_uninstall, agent_restore_mark TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_secret_rotation TO agent_management_runtime;
GRANT UPDATE (uninstall_secret_version, uninstall_code_version, uninstall_codes_valid_from) ON agent TO agent_management_runtime;
GRANT UPDATE (uninstall_secret_offered_at) ON agent_session TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP INDEX agent_ended;
DROP TABLE agent_restore_mark, agent_uninstall, agent_secret_rotation, agent_uninstall_code, agent_unenrollment;
-- Ràng buộc cũ không biết hai lý do mới. Đổi sang lý do gần nhất: chứng chỉ của các bản cài này đúng là đã bị thu hồi.
UPDATE agent_command SET cancel_reason = 'certificate_revoked' WHERE cancel_reason IN ('agent_unenrolled', 'agent_uninstalled');
ALTER TABLE agent_command DROP CONSTRAINT agent_command_cancel_reason_check,
  ADD CONSTRAINT agent_command_cancel_reason_check CHECK (cancel_reason IN ('user', 'agent_replaced', 'certificate_revoked', 'database_restored'));
REVOKE UPDATE (uninstall_secret_version) ON agent FROM agent_management_runtime;
ALTER TABLE agent_session DROP COLUMN uninstall_secret_offered_at, DROP COLUMN uninstall_code_version;
ALTER TABLE agent DROP COLUMN uninstall_codes_valid_from, DROP COLUMN uninstall_code_version;
```

**Xoá dữ liệu cũ:** không xoá. Mỗi dòng là một thao tác tay hoặc một lần gỡ, và "Đã cấp mã gỡ lúc…" phải còn sau nhiều năm.

**Danh sách Máy đã kết thúc** (Đ5) lấy bản cài mới nhất của mỗi Máy, chỉ khi Máy không còn Agent hiện hành:

```sql
SELECT a.machine_id, a.agent_id, a.hostname, a.lifecycle::text
FROM agent a
WHERE a.lifecycle IN ('unenrolled', 'uninstalled')
  AND NOT EXISTS (SELECT 1 FROM agent newer WHERE newer.machine_id = a.machine_id
    AND (newer.lifecycle IN ('active', 'lost') OR newer.enrolled_at > a.enrolled_at
      OR newer.enrolled_at = a.enrolled_at AND newer.agent_id < a.agent_id)) -- Cùng cách chọn với trang chi tiết Máy.
ORDER BY lower(btrim(a.hostname)) COLLATE "C", a.machine_id;
```

Câu thật dùng chung phần lọc nhóm, tìm tên và phân trang với danh sách đang có.

## 8. Hợp đồng

### 8.1 Agent và server

Khối Protobuf nằm ở [06.1](01-giao-tiep-agent-server.md) (`uplink.proto`), [06.4](04-luoc-do-su-kien.md) (`scan.proto`) và [06.11](11-dang-ky-agent.md). Phần thêm:

| Tệp | Phần thêm |
| --- | --- |
| `uplink.proto` | `Hello.uninstall_code_version` = 12 (`uint32`, 0 hoặc vắng là chưa biết kiểm mã; khai từ 1 thì cũng nhận được bí mật giữa phiên). `HelloResult.accepts_uninstall_event` = 6 (`bool`). `GatewayFrame.uninstall_secret_session` = 12, dùng lại message `UninstallSecretSession`, chỉ gửi cho phiên khai `uninstall_code_version` từ 1; dải giữ chỗ còn 13–19. `UninstallSecretSession` và `UninstallSecretOffer` thêm `current_version` = 3 (`uint64`): phiên bản server đang dùng để tính mã; 0 là chưa có cái nào được xác nhận |
| `scan.proto` | `ScanItemV1.uninstall_event` = 14, message `UninstallEvent` có `code_expires_at_unix_ms` = 1 (`int64`) và `code_version` = 2 (`uint32`) |

**Bên cũ gặp bên mới:**

| Tình huống | Kết quả |
| --- | --- |
| Agent cũ, server mới | Không khai phiên bản mã nên không lấy được mã và không bao giờ nhận bí mật giữa phiên. Huỷ đăng ký vẫn cắt nó ngay. Đang chờ duyệt mà yêu cầu bị đóng (Đ4) thì nó dừng: người ở Máy phải chạy lại bộ cài |
| Agent mới, Gateway cũ | Không có `accepts_uninstall_event` nên Agent gỡ mà không báo, và báo `STORED` một lần thay vì lặp. Bỏ cờ này mà cứ gửi thì Gateway cũ trả `INVALID_BATCH` |
| Agent mới, Event normalize cũ | Tin gỡ vào DLQ với `UNSUPPORTED_EVENT`, phát lại được sau khi nâng |
| Agent mới, Agent Management cũ | Consumer cũ bỏ qua tin gỡ và đi tiếp; Máy hiện offline. Vì vậy Agent nâng sau cùng |

### 8.2 Agent Gateway và Agent Management

| Message | Phần thêm |
| --- | --- |
| `OpenSessionRequest` | `optional uint32 uninstall_code_version` = 13, chép từ `Hello`; ngoài 0–31 thì coi là 0. **Vắng** là Gateway cũ: giữ giá trị đang lưu của bản cài. **Có mặt, bằng 0** là Agent đã lùi về bản không biết kiểm mã: ghi đè, để không cấp mã mà nó không hiểu |
| `OpenSessionErrorReason` | `NOT_RECOGNIZED` = 5: không có hồ sơ, hoặc chứng chỉ ngoài thời hạn theo giờ server (Đ10). Gateway đóng phiên `SERVER_UNAVAILABLE` với `retry_after_ms` 5 phút. Gateway cũ không biết lý do này thì cũng trả `SERVER_UNAVAILABLE`, chờ ngắn hơn |
| `CheckSessions`, `UplinkErrorReason`, lỗi phiên của ba RPC giao hàng | Không thêm giá trị nào, vì Gateway cũ gặp giá trị lạ ở `SessionStanding` thì bỏ kết quả của cả lô 256 phiên. Hai ca của Đ10 trả giá trị "phiên đã đóng" đang có; Agent nối lại và nhận `NOT_RECOGNIZED` ở lần mở phiên |
| `OpenSessionResponse` | Không đổi: lúc mở phiên Gateway luôn gọi `GetUninstallSecret` |
| `RevokedCertificate` | `agent_ended` = 3 (`bool`): bản cài đã kết thúc, Gateway đóng bằng `UNENROLLED`. Tính lúc đọc, nên huỷ đăng ký sau khi thu hồi khẩn cấp thì tới lần nạp lại 5 phút mới đổi |
| `SessionCheck` | `uninstall_secret_waiting` = 5: có bí mật chờ giao, phiên này biết kiểm mã, và phiên này chưa được giao đúng phiên bản đó trong một giờ qua |
| `AgentDownlinkKind` | `UNINSTALL_SECRET_CHANGED` = 5. Gateway cũ bỏ qua loại lạ |
| `GetUninstallSecret`, `ReportUninstallSecret` | Không đổi khuôn, chỉ có thêm `current_version` nằm trong `UninstallSecretSession`. `PENDING` nay còn nghĩa là có bí mật thay thế |

`agent_administration.proto` (06.11) thêm vào `MachineInstallation`: `unenrollment` = 12 và `uninstall` = 13, là hai message ở mục 8.3. `ListMachinesRequest.lifecycle` nhận thêm `ended`.

### 8.3 Dịch vụ mới

Ba thao tác ghi nằm trong dịch vụ riêng `AgentLifecycleService`, tệp mới `agent_lifecycle.proto`. LLD này giữ bản chép. Danh sách phương thức theo danh tính dịch vụ chỉ cho API Gateway gọi.

```proto
// Huỷ đăng ký, mã gỡ và cấp lại bí mật mã gỡ (LLD 9.7).
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";

// Chỉ dành cho API Gateway. Agent Management kiểm lại vai trò và phạm vi nhóm của actor. Sai vai trò hoặc ngoài
// phạm vi trả PERMISSION_DENIED; không có cặp Máy và bản cài trả NOT_FOUND; lỗi kho hoặc kiểm toán trả UNAVAILABLE.
service AgentLifecycleService {
  // Huỷ đăng ký một bản cài. Đã huỷ từ trước thì trả lại lần huỷ đó. FAILED_PRECONDITION AGENT_ENDED khi bản cài đã
  // gỡ hoặc đã bị thay thế.
  rpc UnenrollAgent(UnenrollAgentRequest) returns (UnenrollAgentResponse);
  // Cấp một mã gỡ, chỉ trả sau khi hồ sơ và kiểm toán đã commit. FAILED_PRECONDITION: AGENT_UNSUPPORTED,
  // UNINSTALL_SECRET_NOT_STORED, UNINSTALL_SECRET_LOST.
  rpc IssueUninstallCode(IssueUninstallCodeRequest) returns (IssueUninstallCodeResponse);
  // Sinh bí mật mới chờ Agent nhận và huỷ mọi mã đã cấp; đang có một lần chờ thì giữ bí mật đó. FAILED_PRECONDITION: AGENT_ENDED (kèm
  // ended_reason trong metadata của lỗi), AGENT_UNSUPPORTED, UNINSTALL_SECRET_NOT_STORED.
  rpc RotateUninstallSecret(RotateUninstallSecretRequest) returns (RotateUninstallSecretResponse);
}

message UnenrollAgentRequest {
  AdminActor actor = 1; // Danh tính và phạm vi từ Identity & Access.
  string machine_id = 2; // Máy từ đường dẫn, phải khớp với bản cài.
  string agent_id = 3; // Bản cài cần huỷ.
  string reason = 4; // Một dòng 1–500 ký tự, đã cắt khoảng trắng hai đầu.
}

message UnenrollAgentResponse {
  AgentUnenrollment unenrollment = 1; // Lần huỷ có hiệu lực.
  bool existing = 2; // true khi bản cài đã huỷ từ trước và lần gọi này không đổi gì.
  int32 closed_requests = 3; // Số yêu cầu cài lại lần huỷ đã đóng, gồm cả yêu cầu tới sau khi người bấm mở hộp.
}

message IssueUninstallCodeRequest {
  AdminActor actor = 1; // Danh tính và phạm vi từ Identity & Access.
  string machine_id = 2; // Máy từ đường dẫn, phải khớp với bản cài.
  string agent_id = 3; // Bản cài cần gỡ, kể cả bản đã kết thúc.
  string reason = 4; // Một dòng 1–500 ký tự.
  int64 expires_in_seconds = 5; // 3600–604800.
}

message IssueUninstallCodeResponse {
  string code = 1; // 16 ký tự chia bốn nhóm. Bí mật có hạn: không ghi log, không lưu đệm.
  UninstallCodeRecord record = 2; // Hồ sơ của lần cấp này.
}

message RotateUninstallSecretRequest {
  AdminActor actor = 1; // Danh tính và phạm vi từ Identity & Access.
  string machine_id = 2; // Máy từ đường dẫn, phải khớp với bản cài.
  string agent_id = 3; // Agent hiện hành.
  string reason = 4; // Một dòng 1–500 ký tự.
}

message RotateUninstallSecretResponse {
  SecretRotation rotation = 1; // Lần cấp lại đang chờ Agent.
  bool existing = 2; // true khi giữ lại bí mật đang chờ; các mã đã cấp vẫn vừa bị huỷ.
}
```

Bốn message dùng chung với phần đọc nằm ở `agent_administration.proto`:

```proto
// Một lần huỷ đăng ký.
message AgentUnenrollment {
  google.protobuf.Timestamp unenrolled_at = 1; // Giờ server huỷ.
  string unenrolled_by_name = 2; // Tên đăng nhập của người huỷ.
  string reason = 3; // Lý do người đó nhập, là văn bản thường.
}

// Hồ sơ một lần cấp mã gỡ. Không bao giờ chứa mã.
message UninstallCodeRecord {
  google.protobuf.Timestamp issued_at = 1; // Giờ cấp.
  google.protobuf.Timestamp expires_at = 2; // Giờ hết hạn ghi trong mã.
  string issued_by_name = 3; // Tên đăng nhập của người lấy mã.
  string reason = 4; // Lý do người đó nhập.
  // Xét theo thứ tự: superseded (Máy đã nhận bí mật mới, mã không còn đúng), voided (đã bấm Cấp lại sau lúc cấp mã
  // nhưng Máy chưa nhận bí mật mới), expired, usable.
  string status = 5;
  google.protobuf.Timestamp voided_at = 6; // Lần Cấp lại gần nhất đã huỷ mã này; vắng khi mã chưa bị huỷ.
}

// Bí mật mới đang chờ Agent nhận.
message SecretRotation {
  google.protobuf.Timestamp requested_at = 1; // Giờ yêu cầu.
  string requested_by_name = 2; // Tên đăng nhập của người yêu cầu.
  string reason = 3; // Lý do người đó nhập.
}

// Mọi điều về việc gỡ một bản cài.
message InstallationUninstall {
  string code_availability = 1; // available, unsupported, not_stored hoặc lost: lấy được mã không, và vì sao không.
  // Vắng khi không có lần cấp lại nào đang chờ, hoặc bản cài không nối về được nữa: Agent Management bản cũ thu hồi mà
  // không xoá dòng chờ, nên phần đọc phải tự xét vòng đời và chứng chỉ.
  SecretRotation rotation = 2;
  UninstallCodeRecord last_code = 3; // Lần cấp mã gần nhất; vắng khi chưa cấp.
  int32 usable_codes = 4; // Số lần cấp có status là usable, để hộp Cấp lại nói sẽ huỷ bao nhiêu mã.
  google.protobuf.Timestamp uninstalled_at = 5; // Giờ nhận tin gỡ; vắng khi chưa có xác nhận.
  string verdict = 6; // valid, expired, voided, unknown hoặc unverified (mục 5.3); rỗng khi chưa có tin gỡ.
  // Giờ khôi phục database gần nhất, chỉ có khi từ đó bản cài chưa có phiên nào kéo dài quá 10 phút, đủ để hai bên đối
  // chiếu: bí mật server đang giữ có thể cũ hơn bí mật trên Máy, và mã sẽ sai. Vắng với bản cài đăng ký sau lần khôi phục đó
  // hoặc đã bị thu hồi từ trước: bí mật của chúng không thể đã đổi.
  google.protobuf.Timestamp secret_doubtful_since = 7;
  int32 quarantined_files = 8; // Số tệp server biết đang nằm trong khu cách ly của bản cài.
  bool quarantine_incomplete = 9; // Danh sách tệp cách ly chưa đủ (LLD 9.4 mục 5), nên số trên có thể thiếu.
  // Giờ hết hạn ghi trong mã đã dùng để gỡ, theo tin gỡ. Vắng khi chưa có tin gỡ, hoặc tin không nói giờ dùng được.
  google.protobuf.Timestamp used_code_expires_at = 10;
  // Lần khôi phục database làm verdict thành unverified; vắng với kết luận khác. Khác secret_doubtful_since, giờ này không mất
  // khi Máy nối lại.
  google.protobuf.Timestamp unverified_restored_at = 11;
}
```

### 8.4 REST

Ba tuyến ghi, đều `POST`, có CSRF, thân tối đa 4 KiB:

| Tuyến sau `/api/v1` | Quyền | Thân và kết quả |
| --- | --- | --- |
| `/machines/{machine_id}/agents/{agent_id}/unenroll` | `agents.unenroll` | `{"reason"}`. Trả 200 với `unenrolled_at`, `unenrolled_by`, `reason`, `existing`, `closed_requests` |
| `/machines/{machine_id}/agents/{agent_id}/uninstall-codes` | `uninstall_codes.write` | `{"reason", "expires_in_seconds"}`, hạn 3.600–604.800. Trả 201 với `code`, `issued_at`, `expires_at` |
| `/machines/{machine_id}/agents/{agent_id}/uninstall-secret/rotate` | `uninstall_codes.write` | `{"reason"}`. Trả 202 với `requested_at`, `requested_by`, `existing` |

`GET /machines` nhận thêm `lifecycle=ended`; với bộ lọc này `agent_id`, `connection` và `policy_state` là `null`. `GET /machines/{machine_id}`: mỗi bản cài thêm `unenrollment` và `uninstall`; `lifecycle` của Máy là của bản cài mới nhất, không còn là `null` khi Máy chỉ còn lịch sử.

| Mã lỗi | HTTP | Khi nào |
| --- | --- | --- |
| `INVALID_REQUEST` | 400 | Lý do trống, quá 500 ký tự hoặc có xuống dòng; hạn ngoài khoảng |
| `AGENT_ENDED` | 409 | Huỷ đăng ký bản cài đã gỡ hoặc đã bị thay; cấp lại bí mật cho Agent không nối về được nữa. Thân lỗi thêm `ended_reason`: `replaced`, `unenrolled`, `uninstalled`, `certificate_revoked` hoặc `certificate_expired`, cùng giá trị với kết quả tạo lệnh |
| `AGENT_UNSUPPORTED` | 409 | Agent chưa biết kiểm mã |
| `UNINSTALL_SECRET_NOT_STORED` | 409 | Agent chưa từng xác nhận đã lưu bí mật |
| `UNINSTALL_SECRET_LOST` | 409 | Agent đã báo mất bí mật |

Phản hồi chứa mã có `Cache-Control: no-store` như mọi phản hồi API. API Gateway không ghi thân yêu cầu và phản hồi vào log.

### 8.5 Chuẩn hoá sang OCSF

Tin gỡ thành Application Lifecycle 6002, Remove 2, với `app.name` là "EDR Agent" và `edr.uninstall.code_expires_at`. Như mọi bản ghi SCAN khác, nó phải thành đúng một sự kiện trong kho, để bước đối soát sau khôi phục thấy đủ số thứ tự. Lớp này có thêm tên "Vòng đời Agent" ở `class-labels.ts` và trường mới ở danh sách trường được trả ra của Event Search.

## 9. Quyền và kiểm toán

| Hành động | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| Xem trạng thái huỷ đăng ký, lần cấp mã, tin gỡ (`machines.read`) | Có | Có | Có |
| `agents.unenroll` | Có | Không | Không |
| `uninstall_codes.write` | Có | Không | Không |

Phạm vi nhóm xét theo nhóm hiện tại của **chính bản cài đó**, như thu hồi khẩn cấp. SOC Analyst xem được ai đã lấy mã, lúc nào, vì sao, để xử lý cảnh báo mức Cao; không ai xem lại được mã.

| Thao tác | Bản ghi kiểm toán |
| --- | --- |
| Huỷ đăng ký | `agent.unenroll`, đối tượng là bản cài; `details` có Máy, lý do, số lệnh bị huỷ, số yêu cầu cài lại bị đóng. Mỗi lệnh bị huỷ có thêm dòng `agent_command.cancel`. Gọi lại khi đã huỷ thì không ghi |
| Lấy mã | `agent.uninstall_code.issue`; `details` có lý do, giờ hết hạn. Không có mã |
| Cấp lại bí mật | `agent.uninstall_secret.rotate`; `details` có lý do, phiên bản mới. Bấm lại khi đang chờ cũng ghi, vì nó huỷ các mã vừa cấp. Lúc giao và lúc Agent lưu dùng `agent.uninstall_secret.offer` và `.stored` đang có |
| Agent báo gỡ | `agent.uninstall`, người thực hiện là Agent; `details` có kết luận về mã và giờ hết hạn. Đây là thao tác duy nhất của bản này không bị chặn khi kiểm toán hỏng (Đ12) |
| Bị từ chối | Cùng hành động, thất bại, lý do là mã lỗi |

## 10. Trang

**Trang Máy, danh sách.** Ô lọc Vòng đời thêm **Đã kết thúc**, gồm đã huỷ đăng ký và đã gỡ. Mặc định vẫn chỉ có Máy đang quản lý. Huỷ đăng ký xong thì dòng rời danh sách, ngăn chi tiết vẫn mở với kết quả.

**Trang Máy, ngăn chi tiết.** Mục "Trạng thái mã gỡ" đổi thành **Huỷ đăng ký và gỡ**:

| Bản cài | Trang ghi |
| --- | --- |
| Đang hoạt động, chưa lấy mã | "Có thể lấy mã gỡ", hoặc vì sao chưa: "Agent bản này chưa gỡ được bằng mã, hãy nâng cấp Agent"; "Agent chưa xác nhận đã lưu bí mật, chờ nó nối vào"; "Agent báo mất bí mật, hãy cấp lại" |
| Đã lấy mã, chưa có tin | "Đã cấp mã gỡ lúc 09:00 04/01, dùng tới 09:00 05/01, chưa có xác nhận đã gỡ". Kèm người cấp và lý do. Mã đã bị huỷ thì thêm một trong ba câu: "Mã đã bị huỷ lúc 10:00, nhưng vẫn gỡ được Máy cho tới khi Máy nhận bí mật mới"; bản cài không nối về được nữa thì "Mã đã bị huỷ lúc 10:00, nhưng Máy sẽ không nhận được bí mật mới, nên mã vẫn gỡ được Máy tới hết hạn"; Máy đã nhận bí mật mới thì "Mã không dùng được nữa: Máy đã nhận bí mật mới", và khi mã còn hạn thì thêm "trừ khi Máy mất kết nối đúng lúc đổi". Mã đã bị huỷ mà cũng quá hạn thì chỉ ghi "Mã đã bị huỷ lúc 10:00", vì Agent từ chối nó rồi |
| Đã kết thúc hoặc bị thu hồi mà không lấy được mã | "Không gỡ được bằng mã: Agent chưa từng xác nhận đã lưu bí mật" (hoặc "Agent bản này chưa biết kiểm mã", "Agent đã báo mất bí mật"). "Đăng ký lại Máy bằng token rồi lấy mã của bản cài mới." Máy đã có bản cài mới hơn thì câu sau là "Hãy lấy mã của bản cài mới." Không khuyên nâng cấp hay cấp lại, vì bản cài này không nối về được nữa |
| Đã gỡ | "Đã gỡ lúc 09:12 04/01", rồi theo kết luận: "bằng mã server đã cấp"; "bằng mã đã hết hạn từ 09:00 07/01"; "bằng mã đã bị huỷ"; "bằng mã server không có hồ sơ"; "chưa đối chiếu được mã, vì database vừa khôi phục lúc 14:00 03/01" |
| Đã huỷ đăng ký | "Đã huỷ đăng ký ở server lúc 09:20 bởi hoa: chuyển phòng Kinh doanh. Việc này không gỡ phần mềm khỏi Máy: chưa ai gỡ thì nó vẫn còn đó, và khi gỡ xong Máy không báo về được." Đã cấp mã thì có thêm dòng ở trên |
| Bị thu hồi khẩn cấp, bị thay thế | Như dòng trên, đổi câu đầu: "Chứng chỉ đã bị thu hồi lúc…" hoặc "Đã bị thay bằng bản cài mới lúc…". Bản cài bị thu hồi có thêm nút **Huỷ đăng ký** |
| Đang chờ bí mật mới | "Đang chờ Agent nhận bí mật mới từ 10:00. Trong lúc chờ, mã gỡ vẫn theo bí mật cũ." |

Lịch sử bản cài có cùng phần này cho từng bản cài cũ, kèm nút **Lấy mã gỡ** (Q23).

**Hộp Huỷ đăng ký** ghi tên Máy, ô lý do, và các điều sau:

- "KT-12 sẽ thôi gửi dữ liệu và không nhận lệnh, policy nữa. Dữ liệu cũ vẫn tra được."
- "Việc này không gỡ phần mềm khỏi Máy. Nếu định gỡ, hãy lấy mã gỡ và gỡ trước: sau khi huỷ, Máy không báo về được là đã gỡ."
- Chỉ khi có yêu cầu cài lại đang chờ: "Có một bản cài đang chờ duyệt trên Máy này. Huỷ xong nó có thể tự vào thẳng mà không cần ai duyệt, nếu token của nó còn dùng được. Nếu không nhận ra nó, hãy từ chối yêu cầu trước." Có liên kết tới yêu cầu. Yêu cầu tới sau khi hộp đã mở thì kết quả nói "Đã đóng 1 yêu cầu cài lại".
- Chỉ khi không lấy được mã: "KT-12 hiện chưa gỡ được bằng mã, vì Agent bản này chưa biết kiểm mã. Huỷ xong thì muốn gỡ phải đăng ký lại Máy bằng token." Ngay sau khi nâng server, mọi Agent chưa nâng đều ở ca này.

**Hộp Lấy mã gỡ** có lý do và hạn (1, 4, 24 giờ, 3 ngày, 7 ngày; mặc định 24 giờ), và "KT-09 đang giữ 3 tệp cách ly. Gỡ Agent sẽ xoá chúng." Danh sách chưa đủ thì viết "ít nhất 3 tệp". Sau khi cấp, hộp hiện mã cỡ chữ lớn, nút Chép, "Chỉ dùng được trên KT-09, tới 09:00 05/01 theo giờ của Máy", và "Đóng hộp này là không xem lại được mã". Database đã khôi phục mà Máy chưa nối lại từ đó thì hộp nói trước: "Database được khôi phục lúc 14:00 03/01 và KT-05 chưa nối lại từ đó. Nếu bí mật của Máy đã được cấp lại sau bản sao lưu thì mã này sẽ không đúng." Mã chỉ nằm trong bộ nhớ của hộp: không vào địa chỉ, bộ đệm truy vấn hay kho của trình duyệt.

**Hộp Cấp lại bí mật** có lý do và "2 mã còn hạn của KT-05 bị huỷ. Tới khi Máy nhận bí mật mới, chúng vẫn có thể gỡ được Máy, và SOC sẽ có cảnh báo mức Cao."

SOC Analyst và Read-only thấy đủ phần chữ, không có ba nút. Trang Lệnh thêm hai lý do "Agent đã bị huỷ đăng ký" và "Agent đã được gỡ", và với cả hai thì không hứa kết quả sẽ tới sau. Lệnh khôi phục tệp bị huỷ vì Agent đã gỡ ghi "Tệp đã bị xoá cùng khu cách ly khi gỡ Agent", không ghi "Tệp vẫn nằm trong khu cách ly" như hiện nay. Mục Tệp cách ly của Máy không còn Agent hiện hành ghi "Server không theo dõi khu cách ly của Máy này nữa", thay cho "Không còn bản cài nào giữ tệp cách ly". Lỗi máy chủ thì hộp giữ chữ đã gõ và cho bấm lại.

## 11. Hành vi khi lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy gì |
| --- | --- | --- |
| Agent Management dừng sau commit, chưa phát thông báo thu hồi | Gateway hỏi danh sách thu hồi mỗi 10 giây | Máy offline chậm hơn vài giây |
| Agent Management dừng giữa lúc áp tin gỡ | Giao dịch quay lui, đọc lại tin | Đã gỡ, đúng một cảnh báo |
| Server áp tin gỡ xong trước khi Agent nhận `Ack` | Phiên bị đóng với `UNENROLLED`; Agent coi như xong và gỡ tiếp | Đã gỡ |
| Bản ghi cách ly hỏng nằm cùng lô với tin gỡ | Bỏ phần cách ly, vẫn áp tin gỡ | Đã gỡ |
| Hàng đợi của Agent đầy, không còn telemetry để bỏ | Gỡ mà không báo | "Đã cấp mã gỡ, chưa có xác nhận đã gỡ" |
| Luồng SCAN của Máy đang bị chặn sau khôi phục database | Gateway hẹn 60 giây, quá 30 giây chờ của Agent | Như trên, kể cả khi đáng lẽ là mức Cao |
| Tin gỡ tới hai lần, hoặc DLQ phát lại | Khoá chính của `agent_uninstall` chặn | Không thấy gì |
| Tin gỡ tới sau khi đã huỷ đăng ký | Đã huỷ đăng ký thành Đã gỡ | Trang có cả hai mốc |
| Gỡ bằng mã vừa hết hạn vài phút, vì giờ Máy chậm | Dung sai 5 phút | Trong 5 phút là mức Thấp, quá là mức Cao |
| Đồng hồ Máy nhanh nhiều giờ | Agent nói mã hết hạn, kèm giờ Máy đang có | Người ở đó sửa giờ rồi gõ lại; chỉ tính là mã đúng |
| Agent mất điện khi đang gỡ | Bật lại thì gỡ tiếp, không hỏi mã. Mã đã hết hạn trong lúc tắt thì không gửi tin nữa | Có thể Đã gỡ trước khi phần mềm thật sự hết; hoặc chưa có xác nhận |
| Agent mất điện khi đang dọn sau huỷ đăng ký | Bật lại, nối tới server, nghe cùng lý do, dọn lại | Không thấy gì |
| Luồng SCAN còn tồn nhiều bản ghi lúc gỡ | Hết 30 giây thì gỡ luôn | "Đã cấp mã gỡ, chưa có xác nhận đã gỡ" |
| Mất mạng giữa lúc giao bí mật mới | Hai bên dừng ở một dòng của bảng mục 6.1 | "Đang chờ Agent nhận bí mật mới" |
| Agent không lưu được bí mật mới vì đầy đĩa | Giao lại sau một giờ hoặc ở phiên sau | Như trên. Số đo báo sau 5 phút |
| Khoá mã hoá của server bị thiếu | Không mở được bí mật nên không cấp mã. Cấp lại vẫn được, vì bí mật mới mã hoá bằng khoá hiện hành; bí mật đang chờ mà không mở được thì bị thay luôn, với số phiên bản lớn hơn | Lấy mã trả 503. Cấp lại là lối ra. Huỷ đăng ký vẫn chạy |
| Bấm Cấp lại đúng lúc tin gỡ đã tới bus mà consumer chưa áp | Mã thành đã bị huỷ trước khi được đối chiếu | Đã gỡ, nhưng cảnh báo là mức Cao |
| Đồng hồ PostgreSQL lùi | Chứng chỉ mới cấp thành "chưa có hiệu lực": Agent thử lại mỗi 5 phút và giữ danh tính (Đ10). Mã cấp lúc đó hết hạn sớm hơn mong muốn. Tin gỡ bằng mã cũ có thể bị coi là còn hạn | Các Máy mới cài hiện offline tới khi sửa giờ. Lấy mã khác |
| PostgreSQL của Agent Management dừng | Consumer chờ; ba thao tác lỗi | 503. Agent kiểm mã tại Máy vẫn được |
| Redpanda dừng | Ba thao tác vẫn commit. Agent không nhận được `Ack` nên gỡ sau 30 giây mà không có xác nhận | Đúng như gỡ lúc mất mạng |
| Agent Gateway dừng | Như trên | Như trên. Huỷ đăng ký vẫn được, Máy bị từ chối khi Gateway lên lại |
| Event normalize, ClickHouse dừng | Không ảnh hưởng | Chỉ lịch sử bảo vệ chậm |
| Alert Management dừng | Outbox và topic giữ cảnh báo | Cảnh báo tới muộn |
| Identity & Access dừng | Như các trang khác | Như các trang khác |
| Kiểm toán không ghi được | Không huỷ đăng ký, không cấp mã, không cấp lại. Thu hồi khẩn cấp và việc áp tin gỡ vẫn chạy (Đ12) | 503 ở ba thao tác đầu. Đã gỡ và cảnh báo vẫn tới, thiếu dòng kiểm toán |

**Khôi phục database** theo quy trình ở [LLD 9.3 mục 10.3](09-03-gui-xuong-agent.md#103-khôi-phục-database). Lệnh `command restored` ghi thêm một dòng `agent_restore_mark`; người vận hành không phải làm bước nào mới trước khi mở lại.

- **Máy huỷ đăng ký sau lúc sao lưu** trở lại Đang hoạt động, và chứng chỉ của nó lại hợp lệ. Máy nào chưa kịp nghe tin huỷ thì **nối lại được**. Phải huỷ lại bằng tay ngay sau khi mở. Thu hồi khẩn cấp cũng vậy. Máy **đã nghe** tin huỷ thì mất khoá rồi, nên nằm offline ở trạng thái Đang hoạt động, và cài lại phải chờ duyệt cho tới khi được huỷ lại.
- **Máy gỡ sau lúc sao lưu:** consumer đọc lại 72 giờ của `agent.scan` nên tự về Đã gỡ, không sinh cảnh báo thứ hai. Gỡ trước đó nữa thì Máy hiện offline; huỷ đăng ký bằng tay.
- **Mã cấp sau lúc sao lưu** vẫn dùng được trên Máy, chỉ thiếu hồ sơ: mức Trung bình (Đ8).
- **Bí mật cấp lại sau lúc sao lưu:** server quay về bí mật cũ mà Agent đã xoá. Agent nối vào thì báo mất, trang hiện "Cần xử lý", cấp lại lần nữa là xong. Máy chưa nối lại từ lúc khôi phục thì mã lấy ra có thể **sai**; hộp lấy mã nói trước điều này (mục 10).
- **Máy đăng ký sau lúc sao lưu** không có hồ sơ. Agent giữ hàng đợi và thử lại mỗi 5 phút (Đ10). Nạp lại bản sao mới hơn thì nó tự vào; không thì đăng ký lại bằng token rồi mới lấy được mã gỡ (mục 3.4).

Sau khi mở lại, người vận hành lọc trang Kiểm toán từ giờ sao lưu theo bảy hành động, làm dòng đầu trước khi cho ai đăng ký lại:

| Hành động | Làm lại |
| --- | --- |
| `enrollment_token.revoke` | Thu hồi lại token. Token lộ đã bị thu hồi sau lúc sao lưu thì nay lại dùng được, và Máy vừa huỷ đăng ký thì không cần ai duyệt |
| `agent.unenroll` | Huỷ đăng ký lại |
| `certificates.emergency_revoke` | Thu hồi lại |
| `agent.uninstall` | Máy gỡ quá 72 giờ trước lúc mở lại thì huỷ đăng ký bằng tay |
| `agent.uninstall_secret.rotate` | Cấp lại bí mật lần nữa |
| `agent.enroll` | Bản cài này không còn hồ sơ; đăng ký lại bằng token |
| `enrollment_request.approve` | Như dòng trên. Ngoài ra bản cài cũ sống lại với chứng chỉ hợp lệ: huỷ đăng ký nó |

Lệnh `cert revoke` ở dòng lệnh không ghi kiểm toán cho chính việc thu hồi (06.11), nên người vận hành phải tự nhớ các lần dùng nó. Kiểm toán nằm ở Identity & Access nên không lùi theo.

Database lùi khi dịch vụ **vẫn chạy** là trái quy trình ở ADR 0011. Khi đó không có dấu khôi phục, nên gỡ bằng mã đã mất hồ sơ là cảnh báo mức Cao.

## 12. Cấu hình, số đo, triển khai

**Cấu hình.** Không có biến môi trường mới. Hằng số có tên trong mã: hạn mã 1 giờ–7 ngày, dung sai 5 phút, sai 5 lần, khoá 15 phút, chờ báo gỡ 30 giây, 5 phút cho Agent server không nhận ra, giao lại bí mật sau 1 giờ, báo lại trạng thái bí mật mỗi 60 giây tối đa 5 lần, 4 bí mật trên một Agent, 10 phút nối lại thì tắt cảnh báo sau khôi phục, lý do 500 ký tự.

| Số đo của Agent Management | Ý nghĩa | Cần chú ý khi |
| --- | --- | --- |
| `edr_agent_uninstall_reports_total{verdict}` | Tin gỡ đã áp, theo kết luận | `expired`, `voided` hoặc `unknown` lớn hơn 0 |
| `edr_agent_uninstall_unaudited_total` | Tin gỡ đã áp mà không ghi được kiểm toán (Đ12) | Lớn hơn 0 |
| `edr_agent_secret_rotations_waiting` | Số Agent **đang online** mà bí mật mới chờ quá 5 phút, tính từ mốc muộn hơn giữa lúc bấm Cấp lại và lúc mở phiên | Lớn hơn 0 kéo dài |
| `edr_agent_unrecognized_sessions_total{reason}` | Lần mở phiên bị từ chối vì không có hồ sơ (`no_record`) hoặc chứng chỉ ngoài thời hạn (`out_of_validity`) | Tăng: database vừa lùi về bản sao cũ, hoặc đồng hồ máy chủ sai |

`deploy/prometheus/prometheus.yaml` chỉ giữ số đo có tên trong bộ lọc, nên thêm bốn tên này.

**Thứ tự nâng cấp:**

1. Event normalize, để hiểu tin gỡ trước khi Agent gửi.
2. Agent Management (migration `00027`), Identity & Access (hai quyền mới), Event Search.
3. Agent Gateway.
4. API Gateway và Console.
5. Agent.

**Đường lùi**, ngược lại:

| Lùi | Hệ quả |
| --- | --- |
| Agent | Khai lại phiên bản mã là 0 nên server thôi cấp mã cho nó. Bí mật đang chờ thì chờ tiếp. Máy nào đang gỡ dở thì phải lên lại bản mới hoặc gỡ bằng tay |
| API Gateway, Console | Không huỷ đăng ký, không lấy mã, không cấp lại được. Máy đã kết thúc biến khỏi danh sách |
| Agent Gateway | Agent bị huỷ nghe `CERT_REVOKED` thay cho `UNENROLLED`, dọn như nhau. Agent gỡ mà không báo. Bí mật mới chờ tới khi Gateway lên lại. Vẫn lấy được mã |
| Identity & Access | Không biết hai quyền mới nên ba tuyến trả 503. Lùi API Gateway và Console trước |
| Event Search | Tin gỡ vẫn trong kho, chỉ thiếu giờ hết hạn của mã và tên lớp khi xem |
| Agent Management | Bản cài đã huỷ vẫn bị từ chối, vì bản cũ đã biết trạng thái này. Tin gỡ tới trong lúc lùi bị **bỏ qua**: nâng lại thì Máy đó hiện offline, phải huỷ đăng ký bằng tay. Cảnh báo loại mới còn trong outbox và đi tiếp khi nâng lại. Agent không có hồ sơ, hoặc có chứng chỉ ngoài thời hạn, lại nghe `UNENROLLED` và **xoá danh tính**: đừng lùi khi database vừa khôi phục hay đồng hồ máy chủ đang sai |
| Event normalize | Tin gỡ vào DLQ, phát lại sau |
| Migration `00027` | Mất lý do huỷ, hồ sơ cấp mã, giờ gỡ và bí mật đang chờ. Vòng đời giữ nguyên |

## 13. Kiểm thử

Hai seam của spec: biên lab, và biên phiên Agent với PostgreSQL, Redpanda thật. Quy tắc thuần có unit test.

| Seam | Kịch bản | Dấu hiệu đúng |
| --- | --- | --- |
| Unit | Ví dụ ở mục 4.2, đối chiếu với `openssl` (Đ1) | Đúng `10G7-0RD7-XVR3-5Z0Y` |
| Unit, fuzz | Đổi một ký tự bất kỳ; mã của Agent khác; mã sửa giờ; chữ thường, thiếu gạch, O và 0; chuỗi rác | Chỉ đúng mã đó được nhận, không panic |
| Unit | Hạn đúng 1 giờ, đúng 7 ngày, giây lẻ | Làm tròn lên phút, không vượt ràng buộc |
| Agent giả lập | Sai 5 lần, khởi động lại, chỉnh giờ tới; đĩa đầy lúc ghi lần thử (Đ1) | Vẫn khoá đủ 15 phút; không ghi được thì từ chối |
| Agent giả lập | Sai khuôn 10 lần; mã đúng đã hết hạn 10 lần | Không khoá |
| Agent giả lập | Hàng đợi đầy toàn cảnh báo và SCAN, gõ mã đúng | Gỡ được, không báo |
| Agent giả lập | Gỡ khi đang giữ 3 tệp cách ly (Đ9) | Khu cách ly không còn tệp nào, không tệp nào về chỗ cũ |
| Agent giả lập | Dừng ở từng bước lúc gỡ và lúc dọn; bật lại khi mã đã hết hạn | Bật lại làm tiếp, không hỏi mã lần hai; mã đã hết hạn thì không gửi tin |
| Phiên | Huỷ khi đang online, lúc đang gửi lô, khi đang tắt rồi nối lại | `UNENROLLED` ở cả ba; Agent hết khoá và chứng chỉ, còn bí mật; mã lấy sau đó gỡ được |
| Phiên | Huỷ trước rồi mới gỡ bằng mã (Đ3) | Server không đổi trạng thái, trang ghi chưa có xác nhận |
| Phiên | Đồng hồ PostgreSQL lùi 7 giờ khi Máy vừa cài đang online; xoá hồ sơ bản cài khi phiên đang mở (Đ10) | Agent còn khoá và hàng đợi; giờ đúng lại hoặc hồ sơ trở lại thì nối được và gửi nốt |
| Phiên | Thu hồi khẩn cấp rồi huỷ đăng ký | `CERT_REVOKED` rồi vẫn huỷ được; một cảnh báo |
| Phiên | Hai người cùng huỷ; huỷ bản cài đã bị thay | Một dòng, một cảnh báo, một kiểm toán; `AGENT_ENDED` |
| Phiên | Huỷ đua với đăng ký mới, 50 lượt | Mỗi Máy đúng một Agent hiện hành hoặc không có, không yêu cầu nào treo |
| Phiên | Huỷ khi có yêu cầu cài lại đang chờ, và khi yêu cầu tới sau lúc mở hộp (Đ4) | Agent chờ nhận `APPROVAL_STALE`, tự vào thẳng; lần thứ hai thì dừng; kết quả nói số yêu cầu đã đóng |
| Phiên | Đăng ký lại bị từ chối khi server không có hồ sơ; lý do đóng của phiên cũ tới sau khi đã đăng ký lại; gỡ bằng mã của bản cài cũ trước khi bí mật mới lưu xong | Danh tính cũ còn nguyên; danh tính mới còn nguyên; gỡ được, không có cảnh báo mức Cao |
| Phiên | Kiểm toán hỏng: huỷ, lấy mã, cấp lại, thu hồi khẩn cấp, áp tin gỡ của Máy có lệnh Chờ gửi (Đ12) | Ba cái đầu 503 và không đổi gì; thu hồi vẫn chạy; tin gỡ vẫn được áp, tin của Máy khác cùng partition không phải chờ |
| Phiên | Lấy mã cho bản cài đang chạy, đã huỷ, bị thu hồi, bị thay; cho Agent cũ, chưa lưu, báo mất | Bốn cái đầu ra mã gỡ được; ba cái sau đúng mã lỗi |
| Phiên | Cấp lại khi online, khi tắt; cắt mạng ở từng dòng của bảng mục 6.1 (Đ6); lần ghi nhận bị quá hạn chờ ở Gateway | Lúc nào mã server đưa ra cũng gỡ được; sau dòng cuối mã cũ bị từ chối; Agent báo lại và nghe được `ACKNOWLEDGED` trong cùng phiên |
| Phiên | Agent không lưu được bí mật mới, chờ 3 giờ | Giao lại tối đa mỗi giờ một lần |
| Phiên | Thu hồi khẩn cấp, duyệt cài lại khi có bí mật đang chờ | Trang không còn ghi đang chờ |
| Phiên | Bỏ thông báo cấp lại, ngay sau khi phiên vừa nhận bí mật đầu tiên | Agent nhận trong 90 giây |
| Phiên | Agent cuối Phase 3 đăng ký mới qua Gateway mới rồi gửi telemetry; Agent cũ khi có bí mật thay thế | Không nhận frame lạ nào, gửi sự kiện như thường |
| Phiên | Đường bí mật lỗi lúc mở phiên (`DEFERRED`) rồi cấp lại giữa phiên; lỗi ở lần giao giữa phiên; Agent còn nợ báo cáo từ phiên trước | Agent báo đã lưu, phiên không bị đóng; phiên `DEFERRED` tự hỏi lại trong 90 giây |
| Phiên | Mất `ACKNOWLEDGED`, cấp lại lần nữa, cắt mạng trước khi báo `STORED`, rồi huỷ đăng ký | Mã lấy ra vẫn gỡ được |
| Unit, ngẫu nhiên | Bước cấp lại với tin mất, lặp, tới trễ, cấp lại chồng nhau, khôi phục bản cũ và bản mới | Ngoài lúc trang đang cảnh báo sau khôi phục, bí mật server dùng luôn nằm trong những cái Agent giữ |
| Phiên | Cấp lại, lấy mã trong lúc chờ, cấp lại lần nữa, gỡ bằng mã đó | Mức Cao |
| Phiên | Khôi phục về bản cũ, cấp lại, rồi khôi phục về bản mới hơn; token đã thu hồi sau lúc sao lưu | Agent báo mất, trang hiện Cần xử lý; không lấy ra được mã sai mà không cảnh báo; token được nêu ở bước làm lại |
| Phiên | Gỡ bằng mã còn hạn; hết hạn 4 và 6 phút; mã server không biết; mã cũ khi có mã khác còn hạn; mã cấp trước lần Cấp lại, và mã cấp trong lúc chờ (Đ7) | Thấp; Thấp và Cao; Cao; Cao; Cao và Thấp |
| Phiên | Gỡ khi Máy có lệnh quét và lệnh khôi phục Chờ gửi | Lệnh Đã huỷ kèm lý do mới, đủ dòng kiểm toán, consumer không đứng |
| Phiên | Giữ `CommitUplink` lại tới khi consumer áp xong tin gỡ | Agent vẫn gỡ, không nằm lại ở trạng thái đã dọn |
| Phiên | Tin gỡ cùng lô với một sự kiện cách ly hỏng | Đã gỡ, có cảnh báo |
| Phiên | Tin gỡ lặp; tới sau khi huỷ; tới sau khi bị thay | Một cảnh báo; Đã gỡ; vẫn Bị thay thế và có giờ gỡ |
| Phiên | Gỡ khi mất mạng; khi còn 5.000 bản ghi SCAN chờ (Đ9) | Gỡ trong 30 giây, server không đổi trạng thái |
| Phiên | Khôi phục database: mất hồ sơ mã; mất lần huỷ; mất lần cấp lại; mất cả bản cài; luồng SCAN đang bị chặn (Đ8, Đ10) | Trung bình, và mã hết hạn vẫn Cao; giờ hết hạn vô lý vẫn Cao; Agent không có hồ sơ giữ khoá và hàng đợi, nạp lại bản sao mới thì nối được; hộp lấy mã cảnh báo Máy chưa nối lại |
| Phiên | Từng dịch vụ và kho ở mục 11 lần lượt dừng: Redpanda, PostgreSQL, Agent Gateway, Agent Management (cả giữa lúc áp tin gỡ và ngay sau commit), Alert Management, Event normalize, ClickHouse, Identity & Access; thiếu khoá mã hoá | Như bảng mục 11 |
| API | SOC Analyst, Read-only, Administrator ngoài phạm vi nhóm gọi thẳng ba tuyến | 403, có kiểm toán |
| API | Lý do trống, 501 ký tự, có xuống dòng (Đ2); hạn 59 phút và 7 ngày 1 giây | 400 |
| Console | Ba hộp thoại; mã chỉ hiện một lần, tải lại không thấy; bộ lọc Đã kết thúc (Đ5); câu chữ của từng dòng mục 10; lý do hiện cho cả ba vai trò (Đ2); axe, bàn phím | Đạt |
| Lab | `lab-smoke`: huỷ, lấy mã, gỡ, quét log và mọi topic tìm bí mật và mã | Không có trong log, bus, kiểm toán |
| Lab | `lab-upgrade` từ cuối Phase 3 và từ cuối Đợt 3; lùi từng dịch vụ | Như mục 12 |

## 14. Tài liệu sửa sau khi duyệt

- [04.3](../03-kien-truc-backend.md): mục 9.7 bước 3 (giữ gì, xoá gì), 5–7 (khuôn mã, đối chiếu đúng mã, `unverified`), 8 (`UNENROLLED` khác `CERT_REVOKED`, và chỉ khi có bằng chứng), 11.3 dòng Mã gỡ, 16 (khôi phục), 18. Dòng Hiện trạng và [sơ đồ vòng đời](../images/kien-truc/06-vong-doi.svg) sửa ở ticket 40.
- [06.11](11-dang-ky-agent.md): việc mở 7 đóng; `APPROVAL_STALE` cho Agent tự đăng ký lại một lần; danh sách thu hồi có `agent_ended`; `NOT_RECOGNIZED`; khối Protobuf đổi cùng mã.
- [06.1](01-giao-tiep-agent-server.md), [06.4](04-luoc-do-su-kien.md): khối Protobuf, bảng lý do đóng phiên, bảng ánh xạ, việc mở 5 của 06.4. Đổi cùng mã.
- [06.19](19-alert-management.md) mục 3.2: bốn loại cảnh báo.
- [06.23](23-danh-tinh-va-quan-tri.md): mục 1.2 chốt tên hai quyền, mục 3 thêm ba tuyến, mục 4 thêm đường áp tin gỡ (Đ12), OpenAPI nháp.
- [LLD 9.3](09-03-gui-xuong-agent.md): mục 4.3 (khoá Máy đứng trước bản cài), 5.4 (hai lý do mới), 10.3 (`agent_restore_mark` và bảy hành động phải xem lại).
- [ADR 0016](../adr/0016-ma-go-tu-mang-gio-het-han.md): dẫn tới mục 4.1. [Kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md): cột "Ghi ở" của Q7, Q23, Q24, Q25.
- `GLOSSARY.md`: **Bí mật mã gỡ** thêm "cấp lại".
- `CODING_STANDARDS.md`: ngoại lệ thứ bảy thêm tin gỡ vào việc của consumer `agent.scan`, và lỗi kiểm toán không được giữ partition (Đ12).
- `scripts/proto-sync.sh`: thêm `agent_lifecycle.proto`, bản chép ở LLD này.
- [Spec Phase 4](../../.scratch/phase-4-policy-lenh/spec.md) và ticket. Năm chỗ LLD khác chữ của spec: đối chiếu đúng mã đã dùng, không phải "có mã nào còn hạn" (nhu cầu 87, ticket 38); mã cấp trước lần Cấp lại bí mật là mã đã bị huỷ (ticket 38, 39); thêm mức Trung bình sau khôi phục (ticket 38); lấy mã còn cần Agent biết kiểm mã (ticket 37); trong lúc chờ cấp lại vẫn lấy được mã theo bí mật cũ (ticket 39). Điểm (d) ở Further Notes đã chốt.

## 15. Thứ tự làm

| Bước | Kết quả | Ticket |
| --- | --- | --- |
| 1 | Migration, huỷ đăng ký, `UNENROLLED`, Agent giả lập dọn và giữ bí mật, hộp Huỷ đăng ký, bộ lọc Đã kết thúc, `NOT_RECOGNIZED` | 35 |
| 2 | Cài lại sau khi huỷ, Agent tự đăng ký lại khi yêu cầu bị đóng | 36 |
| 3 | Tạo và kiểm mã, bước khoá, lấy mã, gỡ khi không có mạng | 37 |
| 4 | Tin gỡ, đối chiếu, bốn cảnh báo, `agent_restore_mark` | 38 |
| 5 | Cấp lại bí mật | 39 |
| 6 | Nghiệm thu đợt và cả Phase 4 | 40 |

Bước 2 và 3 đều cần bước 1 và làm song song được. Bước 4 và 5 cần bước 3, và cũng song song được.

## 16. Việc còn mở

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Mười hai điểm cần duyệt** ở mục 1.2. **Đã chốt** (người dùng, 26/12/2026): duyệt cả | Mục 1.2 | Người dùng | Trước ticket 35 |
| 2 | **Agent thật giữ bí mật và số lần gõ sai ở đâu** để người có quyền quản trị trên Máy không đọc hay xoá được. Agent giả lập chỉ thử được hợp đồng | Mục 4.3 | Đội Agent | Khi có Agent thật |
| 3 | **Bộ gỡ của Windows hỏi mã thế nào**, gồm gỡ im lặng bằng dòng lệnh, và ai được gọi nó | Mục 5.1 | Đội Agent | Khi có bộ cài thật |
| 4 | **Nhận tin gỡ từ Agent không còn chứng chỉ** (Đ3). Làm được bằng cách ký tin bằng chính bí mật mã gỡ, qua cổng đăng ký. Chỉ nên làm nếu nhiều nơi huỷ đăng ký trước rồi mới gỡ | Mục 5.5 | Người dùng | Sau khi dùng thật |

## 17. Kiểm tra bản nháp

**Đã chạy với mã thật (26/12/2026)**, ở [ticket 40](../../.scratch/phase-4-policy-lenh/issues/40-nghiem-thu-dot-4-va-dong-phase-4.md): các dòng của mục 13. Chưa có bài riêng cho hai dòng: giữ `CommitUplink` lại tới khi consumer áp xong tin gỡ (mới thử từng phía, với cổng giả và với consumer thật), và từng dịch vụ ở mục 11 dừng đúng lúc đang gỡ. EDR Agent thật chưa có (việc mở 2, 3). Phần dưới đây là lần kiểm trước khi viết mã.

**Đã chạy (26/12/2026)**, SQL và Protobuf trích thẳng từ tài liệu này, trên container dùng một lần:

- **Mã gỡ** (mục 4), bản mẫu bằng Go: ví dụ ở mục 4.2 ra đúng `10G7-0RD7-XVR3-5Z0Y`, và phần HMAC khớp với `openssl`. Đổi một ký tự bất kỳ của mã, 496 biến thể, lần nào cũng bị từ chối; mã của Agent khác và mã đúng giờ hết hạn cũng vậy. Fuzz 20 giây, 7,5 triệu chuỗi: không panic, không nhận chuỗi nào ngoài đúng mã đó.
- **Migration**, PostgreSQL 16.16 đã có `00001`–`00026`: lên, huỷ đăng ký một bản cài có lệnh đang chờ, xuống, lên lại. Role runtime không sửa, không xoá được hồ sơ huỷ, cấp mã và gỡ. Hạn lẻ giây, quá 7 ngày, trong quá khứ, lý do trống hoặc 501 ký tự đều bị từ chối.
- **Đối chiếu mã** (mục 5.3): đúng 5 phút là `valid`, quá một mili giây là `expired`; mã của bản cài khác và tin không có giờ là `unknown`. Dấu khôi phục ở đúng mốc sớm nhất cho `unverified`, sớm hơn một giây thì `unknown`; mã hết hạn vẫn là `expired` khi có dấu.
- **Tranh chấp:** 12 luồng trong 8 giây trên 6 Máy, hơn 3.000 giao dịch mỗi lượt, gồm huỷ, áp tin gỡ, đăng ký, xin duyệt, thu hồi và tạo lệnh, dùng đúng hàm thu hồi và kết thúc lệnh đang có. Không deadlock, không Máy nào có hai Agent hiện hành, không yêu cầu nào treo, không bản cài kết thúc nào còn chứng chỉ hay lệnh mở.
- **Cấp lại bí mật** (mục 6.2 bước 5): báo phiên bản cũ hoặc báo lặp không đổi gì; báo đúng thì bí mật mới thay cũ và dấu báo mất được xoá.
- **Bước cấp lại** (mục 6), mô phỏng ngẫu nhiên với tin mất, lặp, tới trễ, đứt mạng, đầy đĩa, cấp lại chồng nhau, huỷ đăng ký, khôi phục bản sao cũ rồi bản sao mới: 340.000 chuỗi, 1,1 triệu lần cấp lại. Không lần nào server dùng một bí mật Agent không giữ, trừ lúc trang đang cảnh báo sau khôi phục hoặc Agent đã báo mất. Cùng bài đó bắt được ba quy tắc sai: Agent xoá bí mật cũ ngay khi lưu cái mới; Agent thay cái đang chờ; server chỉ cộng 1 vào số phiên bản.
- **Danh sách đã kết thúc** (mục 7): 150 Máy ngẫu nhiên, có bản cài trùng giờ đăng ký, khớp với kết quả tính riêng.
- **Người thực hiện là Agent:** thêm dòng kiểm toán có người thực hiện là Agent mà thiếu `agent_id` thì PostgreSQL trả `23514`. Vì vậy mục 5.2 bước 6 nêu rõ trường này.
- **Protobuf** ghép vào bản chép của `proto/`, gồm cả các trường ở mục 8.1 và 8.2: buf `lint`, `build` và `breaking` đạt.
- **VRL**: nhánh mới của `event-normalize-scan.vrl` viết thử trên bản chép, `vector test` bằng Vector 0.54.0 đạt với một ca mới và mọi ca đang có. Lớp OCSF 6002 đã đối chiếu với từ điển v1.4.0.
- **Lùi bản:** mã hiện tại (cuối Đợt 3) chạy trên lược đồ đã có `00027`: 134 bài tích hợp về đăng ký, duyệt, thu hồi, bí mật mã gỡ, lệnh, tệp cách ly, chuyển Máy và danh sách Máy đều đạt. Một bài phải chạy lại vì dịch vụ chưa kịp mở cổng khi máy đang bận; chạy riêng ba lần đều đạt.

**Review độc lập** hai vòng, đối chiếu với mã. Vòng một: 3 lỗi nặng, 11 vừa, 10 nhẹ. Vòng hai kiểm lại các chỗ sửa và thêm 1 nặng, 5 vừa, 9 nhẹ. Vòng ba chỉ kiểm phần sửa cuối: không còn lỗi nặng, 3 vừa, 5 nhẹ. Tất cả đã sửa trong bản này; phần sửa sau vòng ba chưa có ai review lại, mới kiểm bằng mô phỏng và các bài SQL ở trên. Bốn lỗi nặng: `UNENROLLED` hôm nay tới cả Agent chưa kết thúc (nay là Đ10); tin gỡ làm mất `Ack` của chính nó (mục 5.1 bước 2); kiểm toán lỗi giữ cả partition (nay là Đ12); Gateway mới gửi tin lạ cho Agent bản cũ (mục 6.2 bước 6). Ca kiểm của từng điểm nằm ở mục 13.
