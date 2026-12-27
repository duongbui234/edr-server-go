# 06.17 · IoC: nhập, đối chiếu và cảnh báo

**Trạng thái** Đã duyệt (người dùng, 24/12/2026), đã có mã ở Đợt 6. HLD cha là [04.3 mục 9.10–9.11](../03-kien-truc-backend.md). Đối chiếu dùng lại đường quét của [06.16](16-detection-engine-va-luat.md); lý do không gắn nhãn lúc ghi ở [ADR 0013](../adr/0013-luat-phat-hien-quet-kho-khong-dung-view.md).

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
| Đ5 | **Thu hồi** có hiệu lực ở mọi danh sách, tới lần nhập kế tiếp có lại giá trị đó. **Loại trừ** là vĩnh viễn (mục 3.4) | Thu hồi từng danh sách một thì dễ tưởng đã tắt mà chưa |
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
| Thu hồi một IoC, kèm lý do (Đ5) | Đánh dấu ở **mọi** danh sách đang có giá trị đó | Không |
| Loại trừ, kèm lý do | Thêm vào `ioc_exclusion`. Danh sách không đổi | Không |
| Bỏ loại trừ, kèm lý do | Xoá khỏi `ioc_exclusion` | Giá trị đó, nếu nhờ vậy có hiệu lực |
| Xoá danh sách, kèm lý do (Đ7) | Xoá cả danh sách | Không |

**Thu hồi khác loại trừ ở chỗ nào.** Thu hồi nghĩa là "bản này sai"; tuần sau hãng gửi bản mới mà vẫn có nó thì nó sống lại, và kết quả kiểm nói rõ. Loại trừ nghĩa là "với chúng ta, giá trị này không bao giờ là dấu hiệu xấu". Hộp thoại đặt hai lựa chọn cạnh nhau với đúng hai câu này.

**Danh sách của nguồn IoC, từ Phase 5** (**đã chốt**, người dùng, 27/12/2026, Q10 Phase 5): nguồn tự kéo lại mỗi đêm và không có ai xem trước, nên thu hồi theo quy tắc trên sẽ mất tác dụng sau một đêm. Với danh sách này, IoC đã thu hồi chỉ có hiệu lực lại khi nguồn phát hành phiên bản mới hơn của chính IoC đó.

Cả hai chỉ dừng kết quả mới. Cảnh báo đã tạo giữ nguyên; người trực đóng chúng ở trang Cảnh báo.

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

| Tuyến sau `/api/v1` | Hành động | Dữ liệu và giới hạn |
| --- | --- | --- |
| `GET /ioc/lists` | `ioc.read` | Tên, số IoC theo tình trạng, người và giờ nhập, tiến độ đối chiếu lùi |
| `GET /ioc/entries` | `ioc.read` | Lọc `list_id`, `kind`, `state`, `q` (đúng giá trị hoặc phần đầu), `value` (đúng giá trị, dùng khi đi từ cảnh báo). Trang 50, tối đa 200. Kèm lần khớp gần nhất còn trong sổ (`last_match_at`) |
| `POST /ioc/imports?list=&file=&revision=&dry_run=` | `ioc.write`, có CSRF | Thân là tệp `text/csv`. `revision` là số đang thấy, 0 khi tạo danh sách mới; lệch thì 409 `IOC_LIST_CHANGED`. Tệp sai thì 422 `IOC_FILE_INVALID` kèm danh sách lỗi |
| `POST /ioc/revoke` | `ioc.write`, có CSRF | `value`, `reason` |
| `GET /ioc/exclusions` | `ioc.read` | Theo giá trị. Trang 50, tối đa 200 |
| `POST /ioc/exclusions`, `DELETE /ioc/exclusions/{value}` | `ioc.write`, có CSRF | Cả hai kèm `reason` trong thân JSON. Tối đa 10.000 |
| `DELETE /ioc/lists/{list_id}` | `ioc.write`, có CSRF | Kèm `revision` và `reason` |

| Hành động | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| `ioc.read` | Có | Có | Có |
| `ioc.write` | Có | Có | Không |

IoC áp cho mọi nhóm Máy như luật, nên danh sách không lọc theo nhóm. Cảnh báo sinh ra vẫn theo phạm vi nhóm của người xem. "Lần khớp gần nhất" chỉ tính các bản cài trong phạm vi của người gọi, cùng lý do với số đếm của luật (06.16 mục 10).

"Lần khớp gần nhất" là giờ phát sinh muộn nhất của các dòng sổ khớp (`rule_match`, `scope = 'alert:<giá trị>'`) còn giữ, không phải giờ EDR Server tìm ra: đối chiếu lùi tìm thấy sự kiện 6 ngày trước thì ô ghi 6 ngày trước (**đã chốt**: người dùng, 25/12/2026). Sổ khớp dọn theo hạn lưu của sự kiện, và dừng ghi phần vượt trần của mục 5.4, nên với IoC quá ồn giá trị này có thể cũ hơn lần khớp thật.

Kiểm toán: `ioc.import` (tên danh sách, tên và SHA-256 của tệp, số thêm, giữ, bỏ), `ioc.revoke`, `ioc.exclude`, `ioc.unexclude`, `ioc.delete_list`. Lần kiểm không ghi.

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

Trang `/ioc`, ba phần: **Danh sách**, **IoC**, **Loại trừ**. Read-only thấy cả ba, không có nút sửa.

- **Nhập tệp**: chọn danh sách có sẵn hoặc đặt tên mới, chọn tệp, bấm **Kiểm tệp**. Tệp sai thì hiện bảng lỗi theo số dòng của tệp. Tệp đúng thì hiện số thêm, giữ, bỏ và bấm **Nhập**. Bỏ quá nửa danh sách đang có thì phải gõ lại tên danh sách.
- **Đối chiếu lùi** hiện ngay ở danh sách: "Đang tìm trong 7 ngày qua: đã xong 3 ngày", xong thì "Đã tìm hết 7 ngày qua" kèm liên kết tới cảnh báo nguồn IoC. Còn đoạn đang chờ người quyết (thường là `overflow`) thì danh sách ghi "Có đoạn chờ quyết", dẫn sang trang luật, thay vì báo đã xong. `GET /ioc/lists` trả `retro_remaining_seconds` (phần còn lại của việc dài nhất còn phải tìm giá trị của danh sách) và `retro_incomplete`; trang đọc lại mỗi 5 giây khi còn việc đang làm. Đoạn đã bỏ qua là quyết định của người, không nhắc lại.
- Chi tiết cảnh báo nguồn IoC có phần **IoC đã khớp**: loại, giá trị, tên các danh sách có nó lúc khớp, lấy từ hồ sơ cảnh báo nên vẫn còn khi IoC đã bị xoá.
- Từ cảnh báo nguồn IoC mở được IoC tương ứng, và có nút **Thu hồi hoặc loại trừ** với hai lựa chọn của mục 3.4. Read-only không thấy nút. **Mở IoC** dẫn tới `/ioc?value=<giá trị>`, phần IoC lên đầu trang và chỉ hiện đúng giá trị đó; không còn dòng nào thì trang nói IoC không còn trong danh sách nào và vì sao có thể như vậy.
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
