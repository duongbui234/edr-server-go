-- Gửi email của Integration Service (LLD 06.22 mục 20): máy chủ SMTP, tình trạng gửi, phần
-- quy tắc email mà việc gửi cần, trạng thái từng cặp (quy tắc, người nhận) và các mục chờ
-- kiêm lịch sử. Chỉ thêm bảng, không đổi bảng nào của 00001; cảnh báo hệ thống về SMTP đi
-- qua alert_outbox với connection = 'smtp' mà không đổi lược đồ. Cả mục 20 có ngay trong một
-- tệp: cấu hình và thăm dò dùng trước (ticket 12), hàng chờ và việc gửi dùng sau (ticket 13).

-- +goose Up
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

-- +goose Down
-- Lùi phiên bản không chạy goose down (mục 28): bảng cũ bị bỏ qua, mục chờ nằm lại. Down chỉ
-- dùng ở test và lab. Thứ tự ngược với thứ tự tạo vì khoá ngoại.
DROP TABLE email_item;
DROP TABLE email_pair;
DROP TABLE email_rule;
DROP TABLE smtp_status;
DROP TABLE smtp_config;
