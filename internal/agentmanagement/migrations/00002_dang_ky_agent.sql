-- Bảng đăng ký agent của Agent Management: nhóm máy, token đăng ký, agent,
-- chứng chỉ đã cấp, thứ tự thu hồi.
--
-- Nguồn: LLD 06.11 (docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md), mục "Dữ
-- liệu PostgreSQL", chép nguyên văn. Đổi lược đồ thì đổi 06.11 cùng lúc, và
-- thêm migration mới thay vì sửa tệp này (goose không chạy lại migration đã
-- chạy, nên sửa tệp cũ không tới được database đã có).

-- +goose Up
-- Nhóm máy. Bản Phase 0 chỉ có tên; cây nhóm, nhãn, policy theo nhóm thêm ở
-- LLD nhóm và policy (luồng 9.3; việc mở 8).
CREATE TABLE agent_group (
  -- Định danh nhóm; token và agent trỏ tới đây. Không dùng tên làm khoá để
  -- đổi tên nhóm không phải sửa các bảng khác.
  group_id   uuid PRIMARY KEY,
  -- Tên hiển thị trên console, duy nhất để Admin không nhầm hai nhóm.
  name       text NOT NULL UNIQUE CHECK (length(name) BETWEEN 1 AND 200),
  created_at timestamptz NOT NULL DEFAULT now()
);

-- Token đăng ký. Chỉ lưu hash; token nguyên văn hiện một lần lúc tạo.
CREATE TABLE enrollment_token (
  -- Định danh token cho console và kiểm toán, không phải bí mật.
  token_id    uuid PRIMARY KEY,
  -- SHA-256 của 32 byte ngẫu nhiên. Token có entropy 256 bit nên không cần
  -- hàm băm chậm như bcrypt (chỉ cần cho mật khẩu người đặt). Lưu token
  -- nguyên văn thì ai đọc được database cũng đăng ký được agent giả.
  token_hash  bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
  -- Nhóm agent sẽ vào khi đăng ký bằng token này.
  group_id    uuid NOT NULL REFERENCES agent_group,
  -- Số lần đăng ký tối đa. Giới hạn thiệt hại khi token bị lộ.
  max_uses    integer NOT NULL CHECK (max_uses > 0),
  -- Số lần đã dùng; tăng trong cùng giao dịch tạo agent.
  used_count  integer NOT NULL DEFAULT 0 CHECK (used_count >= 0),
  -- Sau thời điểm này token hết dùng được (TOKEN_EXPIRED).
  expires_at  timestamptz NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  -- Người tạo (tài khoản console); Phase 0 tạo bằng lệnh con, ghi "cli".
  created_by  text NOT NULL,
  -- Admin thu hồi token trước hạn; khác NULL thì TOKEN_INVALID.
  revoked_at  timestamptz,
  -- Chặn ở tầng database việc dùng quá số lượt, kể cả khi code sai.
  CHECK (used_count <= max_uses)
);

-- Trạng thái vòng đời của agent (04.3 mục 9.7, 11.3).
--   active:      đang hoạt động (online hoặc offline).
--   lost:        offline quá 30 ngày; nối lại thì về active.
--   unenrolled:  đã huỷ đăng ký (kết thúc).
--   uninstalled: đã gỡ bằng mã gỡ (kết thúc).
--   replaced:    máy cài lại, agent mới thay agent này (kết thúc).
CREATE TYPE agent_lifecycle AS ENUM
  ('active', 'lost', 'unenrolled', 'uninstalled', 'replaced');

CREATE TABLE agent (
  -- Định danh agent, ghi trong chứng chỉ (urn:edr:agent:<agent_id>).
  agent_id               uuid PRIMARY KEY,
  -- install_id agent gửi lúc đăng ký. Không UNIQUE trên cả bảng: máy đăng
  -- ký lại sau huỷ có thể gửi lại install_id cũ (index bên dưới).
  install_id             uuid NOT NULL,
  -- SHA-256 của SubjectPublicKeyInfo trong CSR; so khi gọi lại cùng
  -- install_id để người chỉ biết install_id không lấy được kết quả (việc mở 1).
  public_key_sha256      bytea NOT NULL CHECK (length(public_key_sha256) = 32),
  -- Nhóm hiện tại; lúc đăng ký lấy từ token.
  group_id               uuid NOT NULL REFERENCES agent_group,
  -- Token đã dùng để đăng ký, để truy agent nào vào bằng token bị lộ.
  enrolled_with_token_id uuid NOT NULL REFERENCES enrollment_token,
  -- Thông tin máy agent tự khai (HostInfo); chỉ để hiển thị và nhận ra máy
  -- cài lại.
  machine_guid           text NOT NULL,
  hostname               text NOT NULL,
  os_version             text NOT NULL,
  agent_version          text NOT NULL,
  -- Trạng thái vòng đời; trạng thái kết thúc thì chứng chỉ đã hoặc sắp bị thu hồi.
  lifecycle              agent_lifecycle NOT NULL DEFAULT 'active',
  -- Agent mới thay agent này (cài lại cùng máy); NULL nếu chưa bị thay.
  replaced_by            uuid REFERENCES agent,
  -- EnrollResponse đã trả, tuần tự hoá protobuf, với uninstall_secret để
  -- trống. Trả lại nguyên văn khi gọi lại cùng install_id; thiếu thì lần
  -- gửi lại nhận chuỗi CA hay danh sách gateway khác lần đầu.
  enroll_response        bytea NOT NULL,
  -- Bí mật mã gỡ đã mã hoá (việc mở 7). NULL ở Phase 0. Tách khỏi
  -- enroll_response để không lưu bí mật ở dạng rõ.
  uninstall_secret_enc   bytea,
  enrolled_at            timestamptz NOT NULL DEFAULT now(),
  -- Bị thay thế thì phải biết agent nào thay, và ngược lại.
  CHECK ((lifecycle = 'replaced') = (replaced_by IS NOT NULL))
);

-- Mỗi install_id tối đa một agent chưa kết thúc. Lưới an toàn cho khoá
-- install_id của giao dịch đăng ký.
CREATE UNIQUE INDEX agent_install_id_live
  ON agent (install_id) WHERE lifecycle IN ('active', 'lost');

-- Tìm agent đang hoạt động cùng máy khi đăng ký (bước 7).
CREATE INDEX agent_active_machine ON agent (machine_guid) WHERE lifecycle = 'active';

-- Thứ tự thu hồi, cấp khi một chứng chỉ bị thu hồi. Gateway đọc tăng dần.
CREATE SEQUENCE certificate_revocation_seq;

CREATE TABLE agent_certificate (
  -- Hex thường, không số 0 đầu, để so khớp với chuỗi Gateway tính từ chứng
  -- chỉ. Server cấp 128 bit ngẫu nhiên (tối đa 32 ký tự); CHECK cho tới 40
  -- ký tự = 20 byte, giới hạn của RFC 5280.
  serial_hex      text PRIMARY KEY CHECK (serial_hex ~ '^[1-9a-f][0-9a-f]{0,39}$'),
  -- Agent sở hữu chứng chỉ.
  agent_id        uuid NOT NULL REFERENCES agent,
  -- Hiệu lực của chứng chỉ, để console hiển thị và tìm chứng chỉ sắp hết hạn.
  not_before      timestamptz NOT NULL,
  not_after       timestamptz NOT NULL,
  -- Thời điểm thu hồi; khác NULL thì Gateway từ chối chứng chỉ này.
  revoked_at      timestamptz,
  -- Thứ tự thu hồi lấy từ certificate_revocation_seq; Gateway dùng làm mốc
  -- để chỉ nạp phần mới.
  revocation_seq  bigint UNIQUE,
  CHECK (not_before < not_after),
  -- Đã thu hồi thì phải có thứ tự thu hồi và ngược lại; thiếu thứ tự thì
  -- Gateway không bao giờ thấy chứng chỉ này bị thu hồi.
  CHECK ((revoked_at IS NULL) = (revocation_seq IS NULL))
);

-- Mỗi agent tối đa một chứng chỉ chưa thu hồi (M1 không gia hạn, 04.3 mục 9.7).
CREATE UNIQUE INDEX agent_certificate_one_valid
  ON agent_certificate (agent_id) WHERE revoked_at IS NULL;

-- Gateway nạp danh sách thu hồi tăng dần theo revocation_seq.
CREATE INDEX agent_certificate_revoked
  ON agent_certificate (revocation_seq) WHERE revocation_seq IS NOT NULL;

-- +goose Down
-- Xoá theo thứ tự ngược với lúc tạo, vì bảng sau trỏ tới bảng trước.
DROP TABLE agent_certificate;
DROP SEQUENCE certificate_revocation_seq;
DROP TABLE agent;
DROP TYPE agent_lifecycle;
DROP TABLE enrollment_token;
DROP TABLE agent_group;
