# 06.11 · Bổ sung thiết kế đăng ký Agent cho Phase 1

**Trạng thái. Đã chốt cho triển khai backend và Agent giả lập Phase 1 (người dùng, 19/12/2026).** Đây là phần bổ sung áp dụng cho [06.11](../../docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md) theo 04.3 v0.8, mục 9.2, 10.2 và 18. Xem [kế hoạch Phase 1, việc 1.2–1.3](../../docs/04-ke-hoach-trien-khai-backend-va-console.md), [spec](spec.md) và [ticket 03](issues/03-lld-06-11-dang-ky-agent.md).

**Thay đổi 19/12/2026** — **Sửa theo:** bổ sung bản nháp cho Q5, Q13–Q15, Q18–Q24, Q28–Q30, Q39–Q41 và Q43. **Chưa sửa theo:** [06.11 hiện hành](../../docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md), [06.1 hiện hành](../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md), 04.3 và các hợp đồng chạy Phase 0. Trước khi viết mã, Techlead duyệt [đề xuất thay đổi 04.3](de-xuat-thay-doi-04-3.md), rồi duyệt 06.11 và [06.23](ban-nhap-06-23-danh-tinh-va-quan-tri.md). Phần giao thức qua cổng 8443 cần đội Agent đồng thuận. Xem [ticket 02](issues/02-lld-06-23-danh-tinh-va-quan-tri.md) và [ticket 04](issues/04-lld-06-1-phien-agent.md).

**Thay đổi 19/12/2026** Theo phê duyệt của người dùng cho backend và Agent giả lập Phase 1. Sửa theo: thiết kế ở mục 1–7 và liên kết từ 06.11. Chưa sửa theo: 04.2, lược đồ Protobuf dùng chung và đối chiếu vận hành Agent CA. Mẫu lab sẽ vào Protobuf đang chạy khi triển khai các đầu việc đăng ký Agent.

**Thay đổi 20/12/2026** Ticket 10 của [Phase 2](../phase-2-su-kien/spec.md). Sửa theo: mục 4 bổ sung hai mốc và khoảng thiếu trên từng bản cài. Chưa sửa theo: kết quả thử khai báo khoảng loại 1 thuộc ticket 15.

**Thay đổi 26/12/2026** Đợt 4 của [Phase 4](../phase-4-policy-lenh/spec.md), theo [LLD 9.7 mục 8.4](../../docs/06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md#84-rest) đã duyệt (người dùng, 26/12/2026): danh sách Máy lọc được Máy đã kết thúc, và chi tiết của Máy chỉ còn lịch sử có vòng đời của bản cài mới nhất. Sửa theo: bảng kiểu dữ liệu và đoạn về GET chi tiết ở mục 4. Chưa sửa theo: không có.

## 1. Phạm vi đã thống nhất

| Quyết định trong kế hoạch | Hành vi phải giữ |
| --- | --- |
| Q5, Q13, Q29 | Một dòng cho mỗi Máy với Agent hiện hành và danh sách bản cài trong lịch sử. Hai Máy cùng hostname có thể độc lập. Nhóm phẳng, token chọn một nhóm đã tồn tại. Đăng ký mới cần GUID. |
| Q14, Q19–Q23, Q28, Q30 | Nhận diện gửi lại theo `install_id`, khoá công khai và token ban đầu trước khi kiểm lượt. Trùng GUID với Agent hiện hành phải chờ duyệt dù cùng nhóm hoặc đang offline. Chờ duyệt không giữ lượt. Duyệt chỉ thay đúng Agent đã xem. |
| Q15, Q18, Q24, Q37, Q41, Q43 | Giữ danh tính cũ khi nâng cấp. Cả kết quả lưu lẫn phản hồi `Enroll` đều để trống trường 4. Chỉ cấp bí mật sau khi mở phiên mTLS hợp lệ có hỗ trợ. Hồ sơ cũ thiếu hoặc trùng GUID cần xác minh. |
| Q8–Q9, Q25, Q32–Q35, Q44 | Kiểm toán và cảnh báo chờ gửi trong ranh giới Agent Management. Dùng mTLS nội bộ với Internal CA riêng. Tách role PostgreSQL. Duyệt thay thế luôn cần kiểm toán. |
| Q39–Q40 | Hạn mặc định 24 giờ. Lượt hỏi đúng hồ sơ chờ tuân nhịp riêng và giới hạn tổng thể. Đăng ký mới giới hạn 60/phút/IP trên từng bản Gateway lab. Đo lại ngưỡng ở R9. |

Cấu trúc bảng, tên lỗi và RPC, hình dạng JSON, ngưỡng bảo vệ tổng thể và cách giữ khoá dưới đây là **đề xuất của người viết, chưa chốt**.

## 2. Dữ liệu của Agent Management

| Hồ sơ | Định danh và quy tắc |
| --- | --- |
| Máy | `machine_id` ổn định để Console giữ dòng được chọn. GUID dùng để tìm Máy khi cài lại, sau khi bỏ khoảng trắng đầu cuối và chuyển về chữ thường. Hiển thị hostname từ bản cài, có thể trùng. Máy ở trạng thái cần xác minh được nhận ra qua nhãn riêng. |
| Bản cài Agent | Giữ `agent_id`, `install_id`, dấu SHA-256 của khoá công khai DER SubjectPublicKeyInfo, nhóm, token ban đầu, thông tin Máy Agent khai và lịch sử chứng chỉ. `active` và `lost` là Agent hiện hành. `replaced`, `unenrolled`, `uninstalled` nằm trong lịch sử. Mỗi Máy có tối đa một Agent hiện hành. |
| Nhóm Máy | Tạo và liệt kê nhóm phẳng. Giữ nhóm của từng bản cài để truy nguyên khi lần cài thay thế dùng token của nhóm khác. Nhóm của Máy đang quản lý lấy từ Agent hiện hành. |
| Token đăng ký | Giữ `enrollment_token.token_id` và `agent.enrolled_with_token_id` làm liên kết truy nguyên. Dùng hợp đồng Phase 0, bí mật là `edrenr_` cộng 32 byte ngẫu nhiên mã hoá base64url không đệm. Chỉ lưu SHA-256 của 32 byte gốc. Thu hồi theo ID, giữ hồ sơ token. |
| Yêu cầu chờ duyệt | Giữ `request_id`, `machine_id`, `target_agent_id`, nhóm cũ, nhóm đích, ID token, `install_id`, dấu khoá công khai, thông tin bản cài mới, lý do và giờ tạo/hết hạn. Giữ khoá công khai DER để ký khi duyệt, cùng quyết định và Agent ID kết quả để tra lại. CSR đã được kiểm khi tạo, Subject/SAN tự khai không được đưa vào chứng chỉ. |
| Kiểm toán và outbox | Mỗi lần phát sinh cảnh báo trong `alert` có ID duy nhất, ổn định khi gửi lại. Bảng kiểm toán, bảng chờ gửi và hồ sơ dự phòng thu hồi khẩn cấp cùng thuộc database này. Dùng hình dạng kiểm toán trong 06.23 và [ADR 0005](../../docs/adr/0005-outbox-cho-canh-bao-quan-tri-va-dang-ky.md). |
| Phiên và bí mật mã gỡ | Agent Management giữ phiên hiệu lực và trạng thái bí mật theo Agent. Quy tắc cập nhật và hợp đồng chuyển bí mật thuộc 06.1. Đọc hai trạng thái kết nối và vòng đời từ cùng cách tính cho danh sách và chi tiết Máy. |

### Nâng cấp dữ liệu Phase 0

1. Dừng tiến trình ghi Phase 0 trước khi chạy migration. Chạy trên volume mới hoặc volume đang có dữ liệu, giữ nguyên Agent CA, chứng chỉ, token, số lượt, nhóm và bản ghi Agent. Ticket 05 lo tách quyền và bước khởi động theo [ADR 0009](../../docs/adr/0009-tach-role-migration-va-runtime.md). Role runtime chỉ được thêm vào bảng kiểm toán.
2. Tạo một Máy cho mỗi bản cài Phase 0, lấy chính Agent ID làm Machine ID ban đầu để có phép gán xác định. Nhận diện GUID trùng trong toàn bộ hồ sơ Phase 0. Hồ sơ thiếu GUID giữ trống và hiện “Thiếu thông tin định danh Máy”. Mỗi bản cài cũ trong tập GUID trùng giữ Máy và chứng chỉ riêng, hiện “Cần xác minh định danh Máy”. Nếu một đăng ký mới khai GUID đang cần xác minh, trả `MACHINE_IDENTITY_REVIEW_REQUIRED`, giữ nguyên dữ liệu, báo người cài liên hệ Administrator.
3. Chỉ hồ sơ cũ đã đánh dấu thiếu GUID mới áp dụng ngoại lệ Q43 ở `OpenSession`. Vẫn kiểm chứng chỉ, số sê-ri, vòng đời, thu hồi và `install_id`. Bản tin Agent tự khai chỉ cung cấp dữ liệu để Administrator xác minh. Hợp đồng cập nhật sau khi xác minh, và xử lý một tập GUID trùng đã được xác minh, cần Techlead chốt trước khi cho phép thay đổi dữ liệu định danh.
4. Hồ sơ Phase 0 đã lưu kết quả `Enroll` với trường 4 rỗng. Luồng đọc giải mã rồi xoá trường 4 trước khi trả hoặc ghi lại. Hồ sơ có `uninstall_secret_enc` NULL chỉ sinh bổ sung khi mở phiên đầu tiên có hỗ trợ, cùng giao dịch kiểm toán. Giữ Agent ID và lượt đã dùng.

Mẫu chạy sau hai migration Phase 0. Migration thực tế bổ sung chỉ mục tra cứu, quyền, các bảng kiểm toán/outbox theo 06.23 và dữ liệu phiên theo 06.1. [Migration 00002](../../internal/agentmanagement/migrations/00002_dang_ky_agent.sql) · [Ticket 05](issues/05-tach-quyen-postgresql-va-nang-cap-du-lieu.md)

```sql
CREATE TABLE machine (
  machine_id uuid PRIMARY KEY, -- Định danh ổn định cho dòng Máy và lịch sử.
  guid_key text, -- GUID đã chuẩn hoá, NULL cho hồ sơ cũ thiếu GUID.
  identity_status text NOT NULL, -- Trạng thái dẫn đường khi dò xung đột.
  CHECK (identity_status IN ('verified', 'legacy_missing_guid', 'legacy_duplicate_guid')),
  CHECK ((guid_key IS NULL) = (identity_status = 'legacy_missing_guid')),
  CHECK (guid_key <> '')
);
-- Cho phép giữ các bản ghi cũ trùng GUID để xác minh từng Máy.
CREATE UNIQUE INDEX machine_verified_guid ON machine (guid_key)
  WHERE identity_status = 'verified';

-- Duy trì một Máy riêng cho từng bản cài cũ. Tính trùng sau khi chuẩn hoá.
WITH legacy AS (
  SELECT agent_id, NULLIF(lower(btrim(machine_guid, E' \t\r\n\f\013')), '') AS guid_key
  FROM agent
), classified AS (
  SELECT agent_id, guid_key, count(*) OVER (PARTITION BY guid_key) AS guid_count
  FROM legacy
)
INSERT INTO machine (machine_id, guid_key, identity_status)
SELECT agent_id, guid_key, CASE
  WHEN guid_key IS NULL THEN 'legacy_missing_guid'
  WHEN guid_count > 1 THEN 'legacy_duplicate_guid'
  ELSE 'verified'
END
FROM classified;

ALTER TABLE agent ADD COLUMN machine_id uuid REFERENCES machine;
-- Agent ID là Machine ID đã dùng trong lượt điền dữ liệu cũ bên trên.
UPDATE agent SET machine_id = agent_id;
ALTER TABLE agent ALTER COLUMN machine_id SET NOT NULL;
CREATE UNIQUE INDEX agent_one_current_per_machine ON agent (machine_id)
  WHERE lifecycle IN ('active', 'lost');
-- Duyệt thay thế đánh dấu bản cũ trước khi chèn bản mới vào chỉ mục trên.
ALTER TABLE agent ALTER CONSTRAINT agent_replaced_by_fkey DEFERRABLE;
-- Phase 0 để cột bí mật NULL. Khi cấp bí mật, phải ghi phiên bản khoá cùng blob.
ALTER TABLE agent ADD COLUMN uninstall_secret_key_version text,
  ADD CHECK ((uninstall_secret_enc IS NULL) = (uninstall_secret_key_version IS NULL));

CREATE TABLE enrollment_request (
  request_id uuid PRIMARY KEY, -- ID cho Console và nhịp hỏi.
  machine_id uuid NOT NULL REFERENCES machine, -- Máy mà hai bản cài thuộc về.
  target_agent_id uuid NOT NULL REFERENCES agent, -- Chính xác bản cài được xem để thay.
  target_group_id uuid NOT NULL REFERENCES agent_group, -- Nhóm cũ tại lúc tạo yêu cầu.
  incoming_group_id uuid NOT NULL REFERENCES agent_group, -- Nhóm đích từ token.
  token_id uuid NOT NULL REFERENCES enrollment_token, -- Nguồn kiểm token ban đầu.
  install_id uuid NOT NULL, -- Agent giữ qua các lần hỏi.
  public_key_sha256 bytea NOT NULL CHECK (length(public_key_sha256) = 32), -- So khoá khi hỏi lại.
  public_key_der bytea NOT NULL, -- Khoá công khai đã kiểm, dùng khi ký chứng chỉ.
  hostname text NOT NULL, -- Tên do bản cài mới khai.
  os_version text NOT NULL, -- Thông tin OS hiển thị cho người duyệt.
  agent_version text NOT NULL, -- Phiên bản bản cài mới hiển thị cho người duyệt.
  status text NOT NULL DEFAULT 'pending', -- Kết quả quyết định để Agent tra lại.
  created_at timestamptz NOT NULL, -- Giờ database, gốc tính nhịp hỏi.
  expires_at timestamptz NOT NULL, -- Hạn do server đặt đúng một lần.
  next_poll_at timestamptz NOT NULL, -- Mốc cho lượt hỏi hợp lệ ở bất kỳ Gateway nào.
  decided_at timestamptz, -- Giờ ra quyết định, kể cả hết hạn hay lỗi thời.
  decided_by uuid, -- ID Administrator, NULL khi do hệ thống.
  issued_agent_id uuid REFERENCES agent, -- Bản cài đã cấp nếu duyệt thành công.
  token_failure_reason text, -- Lý do token mất hiệu lực khi duyệt.
  UNIQUE (install_id, public_key_sha256, token_id),
  CHECK (expires_at > created_at),
  CHECK (status IN ('pending', 'approved', 'rejected', 'expired', 'stale', 'token_unusable')),
  CHECK ((status = 'approved') = (issued_agent_id IS NOT NULL)),
  CHECK ((status = 'pending') = (decided_at IS NULL)),
  CHECK ((status = 'token_unusable') = (token_failure_reason IS NOT NULL)),
  CHECK (token_failure_reason IN ('TOKEN_INVALID', 'TOKEN_EXPIRED', 'TOKEN_EXHAUSTED'))
);
-- Một install_id chỉ có một hồ sơ chờ tại một thời điểm.
CREATE UNIQUE INDEX enrollment_request_one_pending ON enrollment_request (install_id)
  WHERE status = 'pending';

-- Hàng đếm duy nhất cho thu hồi trong Phase 1, có khoá đến khi commit.
CREATE TABLE certificate_revocation_clock (
  singleton boolean PRIMARY KEY CHECK (singleton), -- Chỉ có thể có một hàng.
  last_seq bigint NOT NULL CHECK (last_seq >= 0) -- Số lớn nhất đã cấp trong transaction commit.
);
INSERT INTO certificate_revocation_clock (singleton, last_seq)
SELECT true, COALESCE(max(revocation_seq), 0) FROM agent_certificate;
```

## 3. Quyết định Enroll và giao dịch

### Thứ tự kiểm

1. Agent sinh và lưu khoá riêng ECDSA P-384 và `install_id` trước lần gọi đầu. Gateway xác thực TLS theo [06.11 hiện hành](../../docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md), chặn kết nối mang chứng chỉ đã thu hồi, lấy IP từ kết nối tin cậy và kiểm kích thước/khuôn dạng. Agent Management đọc và kiểm chữ ký CSR, loại khoá P-384 và tính dấu khoá công khai trước giao dịch. Một CSR hợp lệ có thể bị sao chép và phát lại.
2. Khoá theo `install_id` đã chuẩn hoá. Tìm Agent hiện hành, hồ sơ yêu cầu và bản cài đã kết thúc theo cùng `install_id`. So dấu khoá công khai và hash token nguyên bản với token liên kết. Xử lý kết quả đã cấp hoặc quyết định chờ trước khi xét số lượt. Khi đọc lại kết quả đã cấp, khoá Máy và chứng chỉ để đồng bộ với thay thế và thu hồi. Kiểm lại Agent còn hiện hành và chứng chỉ còn hiệu lực. Nếu `install_id` chỉ có trong lịch sử, vẫn chặn cấp mới và yêu cầu người cài dùng `install_id` mới.
3. Khi xác định là đăng ký mới, kiểm GUID hợp lệ theo quy tắc ở mục 2, rồi khoá GUID, Máy nếu đã có và dòng token. Lấy giờ database sau khi có khoá. Kiểm token tồn tại và chưa bị thu hồi, hạn còn ở tương lai, số lượt còn lại và nhóm tồn tại. Đọc lại Agent hiện hành và tình trạng GUID dưới khoá. Nếu GUID đã xác minh và Máy chưa có Agent hiện hành, cấp Agent mới vào cùng Máy. Nếu đã có Agent hiện hành thì tạo hồ sơ chờ, lý do `MACHINE_GUID_CONFLICT`. Có thể ghi các lý do dẫn xuất như cùng hay khác nhóm để Console giải thích.
4. Cấp mới thành công trong cùng giao dịch PostgreSQL gồm trừ đúng một lượt, tạo Máy nếu cần, cấp Agent ID, ký chứng chỉ với Agent CA, sinh và mã hoá bí mật, lưu `EnrollResponse` đã bỏ bí mật, ghi kiểm toán thành công và thêm outbox `agent.enrolled`. Chỉ trả sau commit. Agent mới hiện “Chờ phiên đầu tiên” và chưa có lần thấy cuối. Khi chỉ tạo hồ sơ chờ, commit hồ sơ và kiểm toán, chưa cấp Agent ID, chưa dùng lượt.
5. Duyệt hoặc từ chối sau khi xác thực quyền và phạm vi trên cả hai nhóm thực. Trong giao dịch, khoá Máy để tuần tự hoá các quyết định, rồi khoá hồ sơ. Kiểm `expected_agent_id` trùng `target_agent_id`, hồ sơ còn chờ, còn hạn, Agent hiện hành đúng ID, nhóm cũ và nhóm token đúng theo hồ sơ. Duyệt kiểm lại token dưới khoá và chỉ dùng CSR đã xác minh qua mẫu khoá công khai lưu trong hồ sơ. Từ chối ghi trạng thái và kiểm toán. Khi token không dùng được lúc duyệt, lưu `token_unusable` và mã token, kiểm toán kết quả, trả lỗi yêu cầu token mới.
6. Khi duyệt thành công, đặt tạm khoá ngoại `agent_replaced_by_fkey` ở chế độ kiểm lúc commit, đánh dấu bản cài cũ `replaced`, ghi Agent ID mới vào `replaced_by` và thực hiện cấp mới như trên với outbox `agent.replaced` cho một lần phát sinh thay thế. Thu hồi chứng chỉ cũ chưa bị thu hồi, cập nhật trạng thái phiên cũ và đánh dấu các hồ sơ chưa kết thúc cùng nhắm Agent cũ là `stale` nếu còn hạn hoặc `expired` nếu đã hết hạn. Ghi quyết định và kiểm toán trước commit. 06.1 xác định cách Gateway biết và đóng đúng phiên.
7. Giữ thứ tự khoá cho các đường ghi khi có nhiều đối tượng. `Enroll` và quyết định quản trị lấy khoá theo `install_id`, GUID/Máy, rồi hồ sơ, token và chứng chỉ khi thao tác cần các khoá tương ứng. Bước duyệt lấy khoá `install_id` của ứng viên từ lần đọc sơ bộ hồ sơ, rồi đọc lại dưới khoá. Khi đánh dấu các hồ sơ khác, chỉ lấy khoá dòng hồ sơ qua khoá Máy đã giữ, không lấy khoá `install_id` của ứng viên khác. Dùng advisory lock cấp giao dịch riêng cho từng loại khoá `install_id` và GUID, kể cả khi dòng Máy chưa tồn tại. Khoá token để tranh lượt và để tuần tự hoá thu hồi token với duyệt. Đường chỉ sửa dòng token như thu hồi lấy khoá token. Dùng một bộ đếm thu hồi khoá dòng lấy sau các khoá nghiệp vụ và chứng chỉ, rồi cập nhật số và chứng chỉ trong giao dịch. Số thu hồi commit theo thứ tự để đọc `after_seq` không bỏ qua giao dịch commit muộn.
8. Lỗi hạ tầng, ký, ghi kiểm toán hoặc ghi outbox làm rollback toàn bộ phần nghiệp vụ. Ghi lý do trong giao dịch kiểm toán riêng khi thích hợp, báo lỗi vận hành nếu kiểm toán lỗi. Thu hồi khẩn cấp có đường bằng chứng riêng cần duyệt ở 06.23, không dùng cho thay thế Agent. Sau commit, worker gửi `alert` độc lập, chỉ đánh dấu đã gửi khi Redpanda xác nhận. Nếu tiến trình dừng giữa hai bước thì phát lại cùng ID lần phát sinh. Bản ghi kiểm toán, thông báo và log chỉ dùng trường cho phép, bỏ token, CSR, khoá, bí mật mã gỡ và protobuf gốc.

### Bảng quyết định quan sát được

| Tình huống | Kết quả và tác động |
| --- | --- |
| CSR hỏng hoặc khoá sai loại | `INVALID_CSR`. Không lấy khoá token, không mất lượt. |
| Cùng install ID, khoá công khai và token ban đầu, CSR mới hợp lệ | Nếu đang chờ, tra một hồ sơ. Nếu đã cấp và chứng chỉ còn hợp lệ, trả đúng Agent ID, chứng chỉ và chuỗi CA đã lưu, kể cả token đã hết lượt, hết hạn hoặc bị thu hồi sau commit. Mọi lần trả để trống trường 4. |
| Install ID của Agent hiện hành hoặc hồ sơ chờ trùng nhưng khoá khác | `INSTALL_ID_CONFLICT`. Không trả kết quả hay trạng thái cũ. |
| Đúng install ID và khoá, sai token ban đầu | `TOKEN_INVALID`. Không trả lại chứng chỉ, không nhận diện là lượt hỏi và không tạo yêu cầu thay thế. |
| Đúng bộ thông tin gửi lại nhưng chứng chỉ hết hạn, bị thu hồi hoặc bản cài đã kết thúc | Lần lượt `ENROLLMENT_CERT_EXPIRED`, `CERT_REVOKED` hoặc `ENROLLMENT_AGENT_TERMINATED` nếu vòng đời đã kết thúc. Khi nhiều điều kiện đồng thời, xét Agent đã kết thúc rồi thu hồi rồi hạn. Không rơi xuống nhánh cấp mới. Một lần đăng ký mới phải dùng install ID mới theo đề xuất để phân biệt rõ với gửi lại. |
| Đăng ký mới thiếu GUID hoặc GUID cũ đang cần xác minh | `MACHINE_GUID_REQUIRED` hoặc `MACHINE_IDENTITY_REVIEW_REQUIRED`. Không tạo Agent, hồ sơ chờ hay mất lượt. |
| Token mới sai/bị thu hồi, quá hạn, hoặc hết lượt | `TOKEN_INVALID`, `TOKEN_EXPIRED` hoặc `TOKEN_EXHAUSTED` theo thứ tự kiểm. |
| Hai bản cài khác nhau tranh lượt cuối | Một thành công, bản còn lại nhận `TOKEN_EXHAUSTED`. Hai yêu cầu đồng thời của cùng bản cài chỉ phát sinh một lần cấp. |
| GUID trùng Agent hiện hành, cả cùng nhóm offline hoặc mất liên lạc lâu | `APPROVAL_PENDING`. Một hồ sơ, còn nguyên chứng chỉ cũ và lượt token. |
| Đang chờ rồi bị từ chối, hết hạn hoặc lỗi thời | `APPROVAL_REJECTED`, `APPROVAL_EXPIRED` hoặc `APPROVAL_STALE`. Dừng hỏi, không mất lượt. Agent báo kết quả cho người cài. Hết hạn hoặc lỗi thời cần đăng ký mới. |
| Administrator duyệt, token đã mất hiệu lực | Trả mã tương ứng cho cả Console và lần hỏi sau, báo cần token mới. Agent hiện hành và chứng chỉ cũ giữ nguyên. |
| Hai Administrator duyệt hai hồ sơ B và C cùng thay A | Người lấy khoá Máy và commit trước thành công. Hồ sơ còn lại lỗi thời, không thể thay người thắng. Hai lần duyệt cùng một hồ sơ và cùng Agent ID dự kiến đọc lại quyết định đã duyệt, giữ một lần trừ lượt và một cảnh báo. |

Lần hỏi nhận chứng chỉ đã duyệt qua `Enroll`. `APPROVAL_PENDING` mang `RetryInfo` và giờ hết hạn trong `ErrorInfo.metadata.expires_at` dạng UTC RFC 3339. Nếu lần hỏi đã hết hạn, xử lý hết hạn trước nhịp chờ. Sau từ chối, hết hạn, lỗi thời hay token mất hiệu lực, lần hỏi lặp cùng hồ sơ giữ kết quả. Không tạo hồ sơ mới hay dời hạn bằng cách phát lại yêu cầu cũ.

### Nhịp hỏi và hạn mức Gateway

- Kiểm mức tổng thể của bản Agent Gateway trước khi thực hiện kiểm CSR hoặc truy vấn. Dùng đề xuất lab 600 yêu cầu/phút mỗi bản Gateway và 60 đăng ký mới/phút/IP mỗi bản Gateway, đều cấu hình được. Dùng cửa sổ trượt mỗi 60 giây, bộ đếm cục bộ có TTL và giới hạn số mục. Source IP là IP từ kết nối đã xác thực nguồn, cùng IP proxy cho các Máy sau proxy.
- Đề xuất thêm RPC chỉ đọc `ClassifyEnrollment`. Agent Management đối chiếu CSR có chữ ký hợp lệ và bộ `install_id`, dấu khoá công khai, token ban đầu. Chỉ trả ID nội bộ khi đúng hồ sơ còn chờ và còn hạn. Trường hợp khác qua hạn mức theo IP, gồm gửi lại sau commit, token sai, khác khoá và install ID không khớp. Bước phân loại không cập nhật lượt, không tính là một lần hỏi và không gửi ID hồ sơ ra ngoài. Lỗi phân loại do hạ tầng trả lỗi tạm thời, không tự cho qua hạn mức.
- Gateway miễn lượt trong hạn mức theo IP cho lần gọi đã phân loại đúng hồ sơ chờ, chuyển ID hồ sơ trong lời gọi `Enroll` nội bộ. Agent Management kiểm lại bộ thông tin và ID, chuyển lần gọi đó sang đọc quyết định của chính hồ sơ nếu trạng thái vừa thay đổi. Nhánh này không thể cấp mới hoặc tạo hồ sơ. `next_poll_at` cập nhật dưới khoá dòng để hai bản Gateway không cho hỏi cùng lúc. Gọi sớm trả `RATE_LIMITED` và thời gian còn thiếu, không lùi mốc.
- Tính nhịp từ giờ tạo yêu cầu theo đồng hồ database. Trước phút 1 chờ 10 giây, từ phút 1 đến trước phút 5 chờ 30 giây, từ phút 5 chờ 60 giây. Agent cộng khoảng ngẫu nhiên nhỏ và dừng khi có kết quả cuối hoặc tới hạn. Mức tổng thể và mức theo IP trả `RATE_LIMITED` với `RetryInfo` chỉ thời gian tới lượt tiếp theo.
- R9 cần đo số Máy chung IP proxy, tải CPU kiểm chữ ký và chi phí truy vấn phân loại, tỷ lệ giới hạn nhầm, độ trễ p95 khi hỏi/đăng ký và hành vi khi tăng số Gateway. Kết quả một Gateway lab chỉ xác nhận hành vi với cấu hình thử. R9 và 04.3 mục 17 việc mở 1 · [Ticket 18](issues/18-gioi-han-tan-suat-dang-ky.md)

## 4. API quản trị và hợp đồng nội bộ

API Gateway phục vụ OpenAPI qua HTTPS trên 443. Cookie phiên và `X-CSRF-Token` theo 06.23. Mỗi cặp phương thức và mẫu đường dẫn có quyền gắn cố định ở server. API Gateway hỏi Identity & Access rồi truyền `user_id`, vai trò, phạm vi nhóm và IP đã kiểm qua mTLS. Agent Management chỉ chấp nhận RPC quản trị từ danh tính API Gateway, rồi kiểm quyền và nhóm thực của đối tượng. Khi duyệt, quyền phải bao trùm cả nhóm bản cài cũ và nhóm token. Q4 cấp phạm vi toàn bộ nhóm trong M1. Cả ba vai trò có `machines.read`. Các quyền còn lại trong bảng dành cho Administrator. Mọi đường ghi đều cần CSRF hợp lệ. Tải danh sách tự động luôn qua kiểm phiên và quyền, không cập nhật giờ hoạt động của người dùng.

| Phương thức và đường dẫn | Quyền | Yêu cầu và phản hồi thành công | RPC Agent Management |
| --- | --- | --- | --- |
| `GET /api/v1/agent-groups` | `groups.read` | Bộ tham số phân trang, trả trang `Group`. | `ListAgentGroups` |
| `POST /api/v1/agent-groups` | `groups.write` | Chỉ nhận `name` đã bỏ khoảng trắng đầu cuối, dài 1–200 ký tự. Trả `201 Group`. | `CreateAgentGroup` |
| `GET /api/v1/enrollment-tokens` | `tokens.read` | Phân trang, lọc `group_id`, `status`. Trả trang `Token`. | `ListEnrollmentTokens` |
| `POST /api/v1/enrollment-tokens` | `tokens.write` | `{group_id, expires_at, max_uses}`. Hạn phải ở tương lai theo giờ database, số lượt là số nguyên dương. Trả `201` gồm `{token: Token, enrollment_token: string}`, header `Cache-Control: no-store`. | `CreateEnrollmentToken` |
| `POST /api/v1/enrollment-tokens/{token_id}/revoke` | `tokens.write` | Không cần body. Trả `200 Token`, giữ nguyên kết quả nếu đã thu hồi. | `RevokeEnrollmentToken` |
| `GET /api/v1/machines` | `machines.read` | Phân trang, `q`, `group_id`, `connection`, `lifecycle`. Trả trang `Machine` kèm `groups: Group[]` theo quyền để lọc. | `ListMachines` |
| `GET /api/v1/machines/{machine_id}` | `machines.read` | `200 MachineDetail`, lịch sử mỗi bản cài chỉ hiện khi nhóm bản đó thuộc phạm vi tài khoản. | `GetMachine` |
| `GET /api/v1/enrollment-requests` | `enrollment.read` | Phân trang, `machine_id`, `status` (mặc định `pending`). Trả trang `EnrollmentRequest`, lọc theo quyền trên cả hai nhóm. | `ListEnrollmentRequests` |
| `GET /api/v1/enrollment-requests/{request_id}` | `enrollment.read` | Trả `200 EnrollmentRequest` như hồ sơ ở danh sách. | `GetEnrollmentRequest` |
| `POST /api/v1/enrollment-requests/{request_id}/approve` | `enrollment.decide` | `{expected_agent_id}` lấy từ Agent cũ vừa xem. `200 EnrollmentRequest` với `status: approved` và `issued_agent_id`. | `ApproveEnrollmentRequest` |
| `POST /api/v1/enrollment-requests/{request_id}/reject` | `enrollment.decide` | `{expected_agent_id}`. `200 EnrollmentRequest` với `status: rejected`, giữ quyết định khi gửi lại. | `RejectEnrollmentRequest` |
| `POST /api/v1/machines/{machine_id}/agents/{agent_id}/certificates/{serial_hex}/revoke` | `certificates.emergency_revoke` | `{reason}` với `suspected_key_exposure`, `confirmed_key_exposure` hoặc `other_security_incident`. `204` khi đã thu hồi đúng chứng chỉ, giữ kết quả khi gửi lại. | `EmergencyRevokeCertificate` |

**Kiểu dữ liệu dùng trong OpenAPI.** Các ID là UUID và giờ là UTC RFC 3339. Đường danh sách nhận `limit` 1–100, mặc định 50 và `cursor` mờ. Phản hồi có `items` và `next_cursor` (null khi hết). Sắp theo `created_at DESC, id` với nhóm, token và yêu cầu. Máy sắp theo hostname đã chuẩn hoá, sau đó theo `machine_id`. `q` tìm theo hostname hoặc ID Máy, phân biệt kết quả bằng ID. Cursor giữ khoá sắp xếp và điều kiện lọc, kiểm lại quyền khi dùng. Nếu dữ liệu vừa đổi sang trang khác, tải lại từ trang đầu để lấy danh sách mới.

| Schema | Trường JSON |
| --- | --- |
| `Group` | `group_id, name, created_at`. Tạo token bằng CLI cũng cần nhóm đã có, người thực hiện ghi từ ngữ cảnh CLI có kiểm toán. |
| `Token` | `token_id, group_id, created_at, created_by, expires_at, max_uses, used_count, revoked_at, status`. `status` là `revoked`, `expired`, `exhausted` hay `active` theo thứ tự ưu tiên đó. |
| `Machine` | `machine_id, identity_status, hostname, group_id, agent_id, agent_version, connection, lifecycle, last_seen_at`. Danh sách mặc định chỉ có Máy còn Agent hiện hành; `lifecycle=ended` cho các Máy đã huỷ đăng ký hoặc đã gỡ, khi đó `agent_id`, `connection` và `policy_state` là null. `connection` là `awaiting_first_session`, `online` hoặc `offline`. `last_seen_at` null trước phiên hợp lệ đầu tiên. |
| `MachineDetail` | Các trường `Machine`, thêm `os_version, session_opened_at, certificate, uninstall_secret_status, installations`. `certificate` gồm `serial_hex, not_before, not_after, revoked_at`. Mỗi phần tử `installations` gồm `agent_id, install_id, group_id, enrolled_at, agent_version, lifecycle, replaced_by, certificate`, mới nhất trước. `uninstall_secret_status` nhận `unsupported`, `pending_confirmation`, `stored`, `needs_attention`. Dùng null cho giờ, chứng chỉ hoặc trạng thái mã gỡ chưa có. |
| `EnrollmentRequest` | `request_id, machine_id, status, created_at, expires_at, decided_at, conflict_reason, previous, incoming, issued_agent_id, token_failure_reason`. `previous` gồm `agent_id, install_id, hostname, os_version, agent_version, lifecycle, group`. `incoming` gồm `install_id, hostname, os_version, agent_version, group, token_id`. Hai trường `group` có hình dạng `Group`. `status` theo mẫu SQL, lấy `expired` khi đồng hồ đã qua hạn dù chưa có lượt hỏi đến ghi trạng thái. |

Phase 2 thêm `last_seen_at`, `last_event_received_at` và `receive_gaps` vào từng phần tử `installations`. Hai mốc dùng UTC RFC 3339 hoặc null trước khi có quan sát phiên hoặc commit sự kiện. `receive_gaps` là mảng tối đa 50 khoảng bắt đầu từ khoảng ghi gần nhất, gồm `kind`, `stream`, `recorded_at`, `agent_reason` và `record_count`. `kind` và `stream` dùng giá trị enum nội bộ của 06.11 và 06.1. `agent_reason` dùng giá trị enum của 06.1 hoặc null khi không có. `record_count` là số bản ghi đã bỏ ở loại 1 hoặc cần đối soát ở loại 3, dùng chuỗi thập phân để giữ chính xác số nguyên 64 bit. Khi chưa biết số bản ghi, trường này là null. Lần ghi kho cuối có [tuyến riêng theo 06.23](../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md).

GET chi tiết cho Máy đã hết Agent hiện hành vẫn đọc được lịch sử được cấp quyền trong phạm vi nhóm của bản cài gần nhất. Khi đó `agent_id`, `connection`, `session_opened_at`, `certificate` và `uninstall_secret_status` của Agent hiện hành đều là null, còn `lifecycle` và `last_seen_at` là của bản cài mới nhất. API quản trị của Máy và yêu cầu chỉ trả thông tin định danh và trạng thái. Khoá công khai DER, CSR và bí mật nằm ngoài các biểu diễn JSON.

**Lỗi HTTP.** Body có `{code, message, request_id, fields?}`, `fields` ánh xạ tên trường sang mã lỗi ổn định. Trả `400 INVALID_REQUEST` khi sai đầu vào, `401` khi hết phiên, `403` khi thiếu quyền/CSRF/phạm vi, `404 NOT_FOUND` khi đối tượng không tồn tại và `503 SERVICE_UNAVAILABLE` khi phần phụ thuộc tạm lỗi. Các xung đột trả `409`, gồm `GROUP_NAME_CONFLICT`, `APPROVAL_STALE`, `APPROVAL_EXPIRED`, `APPROVAL_REJECTED`, `APPROVAL_ALREADY_DECIDED`, `TOKEN_INVALID`, `TOKEN_EXPIRED` hoặc `TOKEN_EXHAUSTED`. Gửi lại phê duyệt hoặc từ chối theo đúng quyết định đã lưu chỉ đọc kết quả. Tạo token không tự gọi lại nếu mất phản hồi. Administrator đối chiếu ID và giờ tạo trên danh sách rồi thu hồi token chưa sao chép nếu cần cấp token khác.

Mẫu OpenAPI 3.1 cho thao tác duyệt. Phản hồi thành công còn có các trường của `EnrollmentRequest` theo bảng.

```yaml
openapi: 3.1.0
info:
  title: EDR Server Agent Management
  version: 1.0.0-draft
paths:
  /api/v1/enrollment-requests/{request_id}/approve:
    post:
      operationId: approveEnrollmentRequest
      x-edr-action: enrollment.decide
      x-internal-rpc: ApproveEnrollmentRequest
      security:
        - sessionCookie: []
      parameters:
        - name: request_id
          in: path
          required: true
          schema: {type: string, format: uuid}
        - name: X-CSRF-Token
          in: header
          required: true
          schema: {type: string}
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              additionalProperties: false
              required: [expected_agent_id]
              properties:
                expected_agent_id: {type: string, format: uuid}
      responses:
        '200':
          description: Quyết định đã commit và bản cài thay thế.
          content:
            application/json:
              schema:
                type: object
                required: [request_id, status, issued_agent_id]
                properties:
                  request_id: {type: string, format: uuid}
                  status: {const: approved}
                  issued_agent_id: {type: string, format: uuid}
        default:
          description: Lỗi theo các mã HTTP đã mô tả ở trên.
          content:
            application/json:
              schema:
                type: object
                required: [code, message, request_id]
                properties:
                  code: {type: string}
                  message: {type: string}
                  request_id: {type: string}
                  fields:
                    type: object
                    additionalProperties: {type: string}
components:
  securitySchemes:
    sessionCookie:
      type: apiKey
      in: cookie
      name: __Host-edr_session
```

Mỗi RPC trong bảng dùng package `edr.internal.agentmanagement.v1`, service đề xuất `AgentAdministrationService`. Tên message có hậu tố `Request`/`Response` theo tên RPC. Request đánh số trường `1` cho `actor`, các trường đường dẫn, body và query từ `2`. `actor` gồm `user_id`, vai trò, phạm vi nhóm rõ ràng (toàn bộ hoặc danh sách ID) và IP. Response mang đối tượng hoặc trang theo bảng. Chỉ `CreateEnrollmentTokenResponse` có trường bí mật token. RPC thu hồi khẩn cấp trả message rỗng khi thành công. Lỗi nghiệp vụ dùng gRPC status với `google.rpc.ErrorInfo` và domain `agentmanagement.edr` để Gateway ánh xạ mã tương ứng. Định danh gRPC của service và số trường do Techlead duyệt trước khi cập nhật `buf.gen.yaml` và `proto/`. [ADR 0003](../../docs/adr/0003-hop-dong-lab-trong-buf-module-rieng.md) · [ADR 0007](../../docs/adr/0007-mtls-noi-bo-cho-danh-tinh-va-quan-tri.md)

## 5. Phần bổ sung Protobuf cho Enroll

Giữ request, response, package và tên service Phase 0. Sửa chú thích trường `uninstall_secret = 4` để yêu cầu server luôn để trống, Agent cũ vẫn đọc được phản hồi. Giữ giá trị enum đã có và thêm các giá trị sau vào `EnrollErrorReason`.

```proto
  // Bản cài đụng GUID của Agent hiện hành, đợi theo RetryInfo.
  ENROLL_ERROR_REASON_APPROVAL_PENDING = 9;
  // Administrator đã từ chối đúng hồ sơ của lần cài.
  ENROLL_ERROR_REASON_APPROVAL_REJECTED = 10;
  // Hạn của hồ sơ đã qua. Agent báo cần lần đăng ký mới.
  ENROLL_ERROR_REASON_APPROVAL_EXPIRED = 11;
  // Agent mà hồ sơ định thay không còn hiện hành.
  ENROLL_ERROR_REASON_APPROVAL_STALE = 12;
  // Agent của kết quả cũ đã kết thúc vòng đời.
  ENROLL_ERROR_REASON_ENROLLMENT_AGENT_TERMINATED = 13;
  // Chứng chỉ cũ đã hết hạn. Giấy cấp cũ không còn dùng cho mTLS.
  ENROLL_ERROR_REASON_ENROLLMENT_CERT_EXPIRED = 14;
  // Lần cài mới không gửi định danh Máy.
  ENROLL_ERROR_REASON_MACHINE_GUID_REQUIRED = 15;
  // Hồ sơ cũ cùng GUID phải được xác minh trước khi đăng ký.
  ENROLL_ERROR_REASON_MACHINE_IDENTITY_REVIEW_REQUIRED = 16;
```

`INVALID_CSR` và `MACHINE_GUID_REQUIRED` trả `INVALID_ARGUMENT`. `APPROVAL_PENDING`, `APPROVAL_EXPIRED`, `APPROVAL_STALE`, `ENROLLMENT_AGENT_TERMINATED`, `ENROLLMENT_CERT_EXPIRED` và `MACHINE_IDENTITY_REVIEW_REQUIRED` trả `FAILED_PRECONDITION`. `APPROVAL_REJECTED` trả `PERMISSION_DENIED`. Các mã Phase 0 giữ nguyên status, domain `enroll.edr` và hành vi cho lỗi cũ. Chỉ `APPROVAL_PENDING`, `RATE_LIMITED` và `SERVER_UNAVAILABLE` kèm `RetryInfo` để thử lại. Agent mới dựa trên status và mã lý do, tránh suy ra từ nội dung thông báo. Đội Agent cần duyệt hành vi với mã mới trước khi áp dụng lên bộ cài thật.

Mẫu dưới đây thêm vào [`agent_management.proto`](../../proto/edr/internal/agentmanagement/v1/agent_management.proto). Import hợp đồng Enroll đã có trong tệp. RPC chỉ dành cho Agent Gateway.

```proto
// Agent Gateway chuyển yêu cầu nguyên vẹn để tra có phải lượt hỏi chờ duyệt.
message ClassifyEnrollmentRequest {
  // Có CSR, install_id và token để Agent Management đối chiếu đúng hồ sơ.
  edr.lab.enroll.v1.EnrollRequest request = 1;
}

// Kết quả phân loại chỉ dùng cho hạn mức. Enroll vẫn kiểm lại trạng thái.
message ClassifyEnrollmentResponse {
  // ID hồ sơ chờ khớp đúng ba dữ kiện. Rỗng thì áp hạn mức đăng ký theo IP.
  string pending_request_id = 1;
}
```

Trong `AgentManagementService` thêm `rpc ClassifyEnrollment(ClassifyEnrollmentRequest) returns (ClassifyEnrollmentResponse);`. Trong `EnrollRequest` nội bộ thêm `string pending_request_id = 3;` để ràng buộc lượt hỏi được miễn hạn mức IP vào hồ sơ đã phân loại. Mã gọi qua mTLS giữ thời hạn cho toàn bộ thao tác, gồm phân loại và Enroll. Gateway giữ cách trả `SERVER_UNAVAILABLE` với `RetryInfo` khi lỗi hạ tầng.

## 6. Bí mật mã gỡ và bàn giao 06.1

- Sinh 32 byte bằng `crypto/rand` riêng cho mỗi Agent được cấp. Đề xuất mã hoá AES-256-GCM với nonce ngẫu nhiên 96 bit, lưu `agent.uninstall_secret_key_version` và blob chứa nonce ghép với ciphertext và thẻ xác thực trong `agent.uninstall_secret_enc`. Dữ liệu xác thực bổ sung gồm ngữ cảnh bí mật mã gỡ, Agent ID và phiên bản khoá theo định dạng nhất quán. Dùng API chuẩn Go `cipher.NewGCMWithRandomNonce`, giữ số lần ghi dưới giới hạn 2³² lần với mỗi khoá trên toàn bộ bản Agent Management. Khi gửi lại giải mã cùng blob. Phép sinh, mã hoá hay ghi kiểm toán thất bại làm huỷ giao dịch cấp.
- Chỉ tiến trình Agent Management cần khoá mã hoá. Lab đọc tệp bí mật được mount chỉ đọc, với quyền riêng cho tiến trình và bản lưu bảo vệ ngoài PostgreSQL. Giữ khoá bền qua restart, riêng với khoá ký Agent CA, Internal CA và mật khẩu PostgreSQL. Cấu hình phiên bản đang dùng để ghi mới và giữ các bản cũ cho đến khi dữ liệu và bản sao lưu hết tham chiếu. Mất khoá hoặc sai phiên bản làm chặn cấp bí mật và báo vận hành. Bản sản phẩm cần duyệt quy trình thay khoá và khôi phục trước khi vận hành.
- Agent Management giữ trạng thái hỗ trợ, thời điểm lưu được xác nhận và thời điểm báo mất theo Agent ID. `OpenSession` và thao tác bí mật kiểm Agent ID từ chứng chỉ mTLS, phiên hiện hành, Gateway giữ phiên, chứng chỉ và khả năng đã thương lượng trong `Hello`. Phiên bản của mỗi lần cấp đi qua phiên để ràng buộc xác nhận, độc lập với `uninstall_secret_key_version` dùng mã hoá ở server. Khi chưa xác nhận, phiên hợp lệ có hỗ trợ kế tiếp nhận **cùng bí mật**. Khi Agent đã xác nhận rồi báo mất, hiển thị “Cần xử lý”, việc 4.3 xử lý cấp lại và sinh mã gỡ.
- 06.1 đặc tả bản tin khả năng trong `Hello`, bản tin cấp, lưu an toàn ở Agent, xác nhận riêng, xác minh cặp Agent và phiên, đường nội bộ chuyển giá trị qua mTLS và đóng phiên khi thay hoặc thu hồi. Agent Phase 0 vẫn gửi telemetry và nhận `Ack` khi chưa báo khả năng. Console, `Enroll`, kiểm toán, outbox và log chỉ có trạng thái hoặc định danh. [Bản bổ sung 06.1, mục 4](ban-nhap-06-1-phien-agent.md#4-chuyển-bí-mật-mã-gỡ-trong-phiên-có-hỗ-trợ) · [ADR 0006](../../docs/adr/0006-cap-bi-mat-ma-go-qua-mtls.md) · [ADR 0008](../../docs/adr/0008-tach-ca-agent-va-ca-noi-bo.md) · [Ticket 23](issues/23-cap-va-xac-nhan-bi-mat-ma-go.md)

## 7. Ca nghiệm thu

| Đường kiểm | Dấu hiệu đạt khi triển khai |
| --- | --- |
| OpenAPI, hai Gateway nội bộ | Administrator tạo nhóm, cấp token một lượt, tải lại chỉ thấy metadata, thu hồi theo ID. CLI chọn nhóm đã có. Read-only, thiếu CSRF, giả header định danh và gọi RPC quản trị bằng chứng chỉ Agent Gateway đều bị chặn. Quyền nhóm kiểm cả nhóm bản cài cũ và nhóm token. |
| Enroll và PostgreSQL | Hai yêu cầu cùng bộ dữ liệu, CSR mới cùng khoá và mất phản hồi sau commit đều nhận kết quả cũ. Thử sau khi hết lượt, hết hạn, thu hồi token, chứng chỉ hết hạn và vòng đời kết thúc. Hai bản cài khác nhau tranh lượt cuối chỉ có một người thắng. |
| Xung đột và duyệt | KT-05 offline cùng nhóm hoặc mất liên lạc lâu vẫn chờ. Từ chối, quá 24 giờ và token mất lượt lúc duyệt giữ Agent cũ. Duyệt cạnh tranh B và C chỉ có một quyết định cấp mới. Ba bản cài của KT-05 vẫn có một Máy và ba Agent ID. Một Máy khác trùng hostname giữ dòng riêng. |
| Tần suất gọi | Một IP gửi 61 đăng ký mới trong một phút và xen lượt hỏi hợp lệ. Lần mới thứ 61 trả `RATE_LIMITED`. Lượt hỏi tuân 10/30/60 giây, không dời hạn. Sai một yếu tố định danh không miễn hạn mức IP. Dùng đồng hồ điều khiển để thử đúng biên và hai Gateway hỏi đồng thời. |
| Giao dịch và outbox | Gây lỗi ghi kiểm toán khi tạo token, đăng ký mới, duyệt và cấp bí mật cho Agent cũ. Không có thay đổi nghiệp vụ một phần. Dừng trước khi gửi và sau khi Redpanda xác nhận, rồi kiểm gửi bù cùng ID lần phát sinh. Mô phỏng hai thu hồi commit lệch nhau để kiểm Gateway đọc tăng dần không bỏ dòng. |
| Kiểm cả cài mới lẫn nâng cấp | Hai migration Phase 0 và migration mới giữ Agent ID, chứng chỉ, token và lượt trên volume cũ. Hồ sơ không GUID và hồ sơ trùng GUID có nhãn cần xác minh, vẫn giữ lịch sử và danh tính. Lab cũ có thể mở phiên và nhận `Ack` sau khi server nâng cấp. |
| 06.1, mTLS và bí mật mã gỡ | Phát lại CSR không dùng được bí mật. Xác nhận sau khi lưu, mất xác nhận thì nhận lại cùng bí mật. Báo mất sau xác nhận chỉ hiện “Cần xử lý”. Thử qua hai Gateway và kiểm cổng tải gói sau khi chứng chỉ cũ bị thu hồi. |

**Kết quả kiểm tra bản nháp.** SQL chạy trên PostgreSQL 16 với database mới và database tạm có dữ liệu Phase 0. Kiểm hồ sơ thiếu/trùng GUID, giữ Agent ID, chứng chỉ và lượt token, ràng buộc một Agent hiện hành mỗi Máy và yêu cầu không thể duyệt thiếu Agent ID kết quả. Protobuf biên dịch thành descriptor, qua Buf lint và kiểm tương thích FILE so với Phase 0 trên bản sao tạm. `make proto` xác nhận hợp đồng Phase 0 vẫn đồng bộ. Mẫu OpenAPI 3.1 qua trình xác thực và ca JSON hợp lệ/sai kiểu cho thao tác duyệt. Kiểm đủ cột bảng Markdown và đích liên kết nội bộ. Bảng ca phía trên dùng cho nghiệm thu sau khi triển khai.

## 8. Việc còn mở

Giữ các số gốc trong [06.11 hiện hành, Việc còn mở](../../docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md#việc-còn-mở). Các hàng dưới đây ghi phần liên quan Phase 1, với quyết định áp dụng cho lab và phần cần đối chiếu.

| Việc mở 06.11 | Nội dung trong bản bổ sung và điều kiện chốt |
| --- | --- |
| 1, 11 | **Đã chốt** (người dùng, 19/12/2026) Q23, Q30 và thứ tự xác thực, khoá, giao dịch cho lab trong mục 3. |
| 2, 10, 14 | **Đã chốt** (người dùng, 19/12/2026) Q39–Q40 cùng hợp đồng RPC lab trong mục 4–5. Còn kiểm `ErrorInfo`/`RetryInfo` với đội Agent, ngưỡng tổng thể của sản phẩm và R9. |
| 3, 12 | **Đã chốt** (người dùng, 19/12/2026) dãy số cấp trong giao dịch, đối chiếu trạng thái phiên và thu hồi theo bổ sung 06.1. |
| 4, 5, 9 | Giữ các câu hỏi về vị trí giao thức, `RenewCert` và tên service để đối chiếu với hợp đồng chính thức của đội Agent. |
| 6, 8 | **Đã chốt** (người dùng, 19/12/2026) nhóm phẳng Q13, lược đồ, API lab trong mục 2–4 và hành vi hồ sơ thiếu GUID theo Q43. Cây nhóm, nhãn và chuyển nhóm theo policy tiếp tục ở việc 4.1. |
| 7 | **Đã chốt** (người dùng, 19/12/2026) giữ trường 4 rỗng, bảo vệ khoá theo mục 6, cấp qua phiên mTLS của Agent có hỗ trợ (Q15, Q24, Q37, Q41). Còn đối chiếu giao thức lưu, gửi lại và xác nhận với đội Agent. |
| 13 | ADR 0008 đã chốt tách Agent CA và Internal CA ở cấp kế hoạch. Quy trình thay chứng chỉ Gateway Agent vẫn cần duyệt với vận hành. |
