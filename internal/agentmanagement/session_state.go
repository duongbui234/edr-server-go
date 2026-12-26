package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// maxObservationSkew là độ lệch đồng hồ tối đa được chấp nhận giữa Gateway,
// máy tạo giờ quan sát, và nơi kiểm giờ đó (đồng hồ Agent Management hoặc
// clock_timestamp() của PostgreSQL). Hai máy đồng bộ NTP chỉ lệch vài mili
// giây; 5 giây đủ cho máy vừa khởi động hay NTP chậm, mà vẫn bỏ giờ hỏng rõ.
// Không có dung sai này, Gateway chạy nhanh hơn 1 ms là mọi giờ Hello và
// heartbeat vừa tới đều bị bỏ.
const maxObservationSkew = 5 * time.Second

// observationTime đổi giờ quan sát unixMS (mili giây Unix, do Gateway đo) sang
// giờ lưu cho phiên, khi đối chiếu với now của bên đang ghi (Agent Management
// hoặc PostgreSQL). Giờ ở tương lai trong maxObservationSkew được kẹp về now,
// để lần thấy cuối không vượt giờ của bên ghi. Trả NULL cho giờ thiếu (≤ 0)
// hoặc lệch quá ngưỡng, và đếm vào rejected (nil thì không đếm) để theo dõi.
func observationTime(unixMS int64, now time.Time, rejected prometheus.Counter) sql.NullTime {
	if unixMS > 0 && unixMS <= now.Add(maxObservationSkew).UnixMilli() {
		at := time.UnixMilli(unixMS).UTC()
		if at.After(now) {
			at = now.UTC() // Gateway chạy nhanh hơn trong dung sai: coi như vừa thấy.
		}
		return sql.NullTime{Time: at, Valid: true}
	}
	if rejected != nil {
		rejected.Inc()
	}
	return sql.NullTime{}
}

// persistSession lưu phiên sau xác thực, khi tx đã khoá Agent và chứng chỉ.
// Giữ giờ thấy cũ nếu Hello mới thiếu giờ hợp lệ. Trả lỗi để bên gọi rollback
// cả cập nhật phiên cũ và lần mở mới.
// supports đến từ Hello đã đối chiếu; chỉ cấp quyền cho phiên vừa lưu.
// commandKinds là các loại lệnh Agent khai, đã qua storedCommandKinds; ghi đè khả
// năng cũ kể cả khi rỗng, để Agent lùi về bản cũ không còn bị gửi lệnh.
// codeVersion là phiên bản mã gỡ Agent khai, đã qua storedCodeVersion. NULL là Gateway bản cũ không chuyển trường này: bản cài
// giữ giá trị đang lưu, nếu không thì lùi Gateway là mọi Máy thôi lấy được mã; còn phiên ghi 0, để bí mật thay thế chờ tới khi
// có lại Gateway biết giao nó (LLD 9.7 mục 8.2, 12).
func persistSession(ctx context.Context, tx *sql.Tx, agentID, sessionID uuid.UUID, serial, gatewayID, agentVersion string, now time.Time, observed sql.NullTime, supports bool, commandKinds []int32, codeVersion sql.NullInt16) error {
	var lastSeen sql.NullTime
	err := tx.QueryRowContext(ctx, `
		UPDATE agent_session
		SET is_current = false, ended_at = COALESCE(ended_at, $2),
		    ended_reason = COALESCE(ended_reason, 'replaced')
		WHERE agent_id = $1 AND is_current
		RETURNING last_seen_at`, agentID, now).Scan(&lastSeen)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("kết thúc phiên cũ: %w", err)
	}

	// Chỉ Agent Gateway được chính sách mTLS của OpenSession cấp quyền.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_session
		    (session_id, agent_id, certificate_serial_hex, gateway_service, gateway_instance_id, opened_at, last_seen_at, supports_uninstall_secret, uninstall_code_version)
		VALUES ($1, $2, $3, $4, $5, $6, GREATEST($7::timestamptz, $8::timestamptz), $9, COALESCE($10::smallint, 0))`,
		sessionID, agentID, serial, mtls.AgentGateway, gatewayID, now, lastSeen, observed, supports, codeVersion); err != nil {
		return fmt.Errorf("lưu phiên hiện hành: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE agent SET lifecycle = 'active', agent_version = COALESCE(NULLIF($2, ''), agent_version),
		    uninstall_secret_supported = uninstall_secret_supported OR $3, supported_commands = $4::int[],
		    uninstall_code_version = COALESCE($5::smallint, uninstall_code_version)
		WHERE agent_id = $1 AND (lifecycle = 'lost' OR (NULLIF($2, '') IS NOT NULL AND agent_version <> $2)
		                       OR ($3 AND NOT uninstall_secret_supported) OR supported_commands <> $4::int[]
		                       OR uninstall_code_version <> $5::smallint)`, // So với NULL ra NULL: không khai thì không phải là một thay đổi.
		agentID, agentVersion, supports, commandKinds, codeVersion); err != nil {
		return fmt.Errorf("cập nhật Agent đã mở phiên: %w", err)
	}
	return nil
}

// maxCodeVersion là phiên bản mã gỡ lớn nhất lưu được: phiên bản nằm trong ký tự đầu của mã, chỉ có 5 bit (LLD 9.7 mục 4.1).
const maxCodeVersion = 31

// storedCodeVersion làm sạch phiên bản mã gỡ Agent tự khai trong Hello trước khi ghi. sent là trường của OpenSessionRequest: nil
// là Gateway bản cũ không chuyển, trả NULL. Số ngoài khoảng coi là 0 chứ không làm hỏng lần mở phiên, vì khi đó Agent nối lại
// mãi và không gửi được sự kiện.
func storedCodeVersion(sent *uint32) sql.NullInt16 {
	if sent == nil {
		return sql.NullInt16{}
	}
	if *sent > maxCodeVersion {
		return sql.NullInt16{Valid: true}
	}
	return sql.NullInt16{Int16: int16(*sent), Valid: true} // #nosec G115 -- Đã chặn trên ở maxCodeVersion.
}
