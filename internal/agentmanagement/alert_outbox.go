package agentmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

// agentAlert là danh sách trường được phát lên alert. Không lấy dữ liệu tự
// khai hay bí mật từ Enroll, chỉ lấy các ID đã cấp và giờ quyết định.
type agentAlert struct {
	OccurrenceID uuid.UUID `json:"occurrence_id"` // ID lần phát sinh giữ nguyên khi gửi bù.
	Kind         string    `json:"kind"`          // Loại cảnh báo nghiệp vụ.
	MachineID    uuid.UUID `json:"machine_id"`    // ID Máy ổn định qua các bản cài.
	AgentID      uuid.UUID `json:"agent_id"`      // Bản cài cụ thể phát sinh cảnh báo.
	OccurredAt   time.Time `json:"occurred_at"`   // Giờ quyết định, cùng mọi lần gửi bù.
}

// enqueueAgentAlert thêm một lần phát sinh của kind, Máy và Agent do server
// chọn, tại now lấy từ DB. Lỗi ghi buộc bên gọi rollback cùng nghiệp vụ.
func enqueueAgentAlert(ctx context.Context, tx *sql.Tx, kind string, machineID, agentID uuid.UUID, now time.Time) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO agent_alert_outbox (occurrence_id, kind, machine_id, agent_id, occurred_at)
		VALUES ($1, $2, $3, $4, $5)`, uuid.New(), kind, machineID, agentID, now)
	return err
}

const (
	// cloneSuspectedKind là loại cảnh báo khi kết nối mang chứng chỉ hợp lệ
	// nhưng install_id hoặc GUID khác hồ sơ (nghi nhân bản).
	cloneSuspectedKind = "agent.clone_suspected"
	// cloneAlertWindow là cửa sổ loại trùng cảnh báo nghi nhân bản: mỗi Agent
	// có tối đa một cảnh báo trong một giờ (người dùng chốt, 19/12/2026). Bản
	// sao kết nối lại liên tục không làm ngập topic alert, mà SOC vẫn thấy
	// cảnh báo lặp lại mỗi giờ khi bản sao còn chạy.
	cloneAlertWindow = time.Hour
)

// enqueueCloneSuspectedAlert ghi cảnh báo nghi nhân bản cho Agent agentID của
// Máy machineID tại now (giờ lấy từ DB), trừ khi Agent đó đã có cảnh báo cùng
// loại trong cloneAlertWindow trước now. Một câu lệnh vừa kiểm vừa ghi; bên
// gọi phải giữ khoá hàng agent (FOR NO KEY UPDATE) để hai lần mở phiên đồng
// thời của cùng Agent không cùng ghi. Lỗi ghi buộc bên gọi rollback và báo
// bận, vì cảnh báo phải bền trước khi trả DUPLICATE_SESSION.
func enqueueCloneSuspectedAlert(ctx context.Context, tx *sql.Tx, machineID, agentID uuid.UUID, now time.Time) error {
	// Ép kiểu từng tham số: trong danh sách SELECT, PostgreSQL không suy kiểu
	// tham số từ cột đích của INSERT.
	_, err := tx.ExecContext(ctx, `
		INSERT INTO agent_alert_outbox (occurrence_id, kind, machine_id, agent_id, occurred_at)
		SELECT $1::uuid, $2::text, $3::uuid, $4::uuid, $5::timestamptz
		WHERE NOT EXISTS (
			SELECT 1 FROM agent_alert_outbox
			WHERE agent_id = $4::uuid AND kind = $2::text
			  AND occurred_at > $5::timestamptz - make_interval(secs => $6))`,
		uuid.New(), cloneSuspectedKind, machineID, agentID, now, cloneAlertWindow.Seconds())
	return err
}

// publishNextAgentAlert lấy một dòng đã commit từ db và gửi bằng producer.
// Trả true sau ACK và commit mốc đã gửi. Trả false nếu hết dòng hoặc lỗi.
func publishNextAgentAlert(ctx context.Context, db *sql.DB, producer *kgo.Client) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch gửi cảnh báo: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var alert agentAlert
	// Bản Agent Management khác có thể gửi dòng khác trong lúc chờ ACK.
	err = tx.QueryRowContext(ctx, `
		SELECT occurrence_id, kind, machine_id, agent_id, occurred_at
		FROM agent_alert_outbox WHERE published_at IS NULL
		ORDER BY occurred_at, occurrence_id LIMIT 1 FOR UPDATE SKIP LOCKED`).
		Scan(&alert.OccurrenceID, &alert.Kind, &alert.MachineID, &alert.AgentID, &alert.OccurredAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("đọc cảnh báo chờ gửi: %w", err)
	}
	alert.OccurredAt = alert.OccurredAt.UTC()
	payload, err := json.Marshal(alert)
	if err != nil {
		return false, fmt.Errorf("mã hoá cảnh báo: %w", err)
	}
	if err := producer.ProduceSync(ctx, &kgo.Record{
		Topic: "alert",                             // Topic được tạo trước theo ADR 0005.
		Key:   []byte(alert.OccurrenceID.String()), // Cùng khoá với mọi bản gửi lại.
		Value: payload,                             // Chỉ các trường được phép trong agentAlert.
	}).FirstErr(); err != nil {
		return false, fmt.Errorf("gửi cảnh báo lên Redpanda: %w", err)
	}
	// Nếu tiến trình dừng hoặc ghi mốc lỗi sau ACK, giao dịch rollback để
	// bản sau gửi lại cùng occurrence_id, không sinh cảnh báo mới.
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_alert_outbox SET published_at = clock_timestamp() WHERE occurrence_id = $1`, alert.OccurrenceID); err != nil {
		return false, fmt.Errorf("đánh dấu đã gửi cảnh báo: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit mốc đã gửi cảnh báo: %w", err)
	}
	return true, nil
}

// runAgentAlertPublisher gửi các dòng đã commit từ db lên Redpanda qua
// producer. log báo lỗi vận hành, ctx huỷ thì dừng và để lại dòng chưa đánh dấu.
func runAgentAlertPublisher(ctx context.Context, db *sql.DB, producer *kgo.Client, log *slog.Logger) {
	for ctx.Err() == nil {
		// Hạn này cũng giới hạn thời gian giữ khoá SQL khi broker chậm.
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		sent, err := publishNextAgentAlert(attempt, db, producer)
		cancel()
		if sent {
			continue
		}
		if err != nil && ctx.Err() == nil {
			log.ErrorContext(ctx, "chưa gửi xong cảnh báo", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
