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
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// agentAlert là khuôn JSON cũ (Phase 1) của topic alert. Chỉ còn dùng cho dòng
// outbox do bản cũ ghi và chưa gửi lúc nâng cấp (06.19 mục 3.2).
type agentAlert struct {
	OccurrenceID uuid.UUID `json:"occurrence_id"` // ID lần phát sinh giữ nguyên khi gửi bù.
	Kind         string    `json:"kind"`          // Loại cảnh báo nghiệp vụ.
	MachineID    uuid.UUID `json:"machine_id"`    // ID Máy ổn định qua các bản cài.
	AgentID      uuid.UUID `json:"agent_id"`      // Bản cài cụ thể phát sinh cảnh báo.
	OccurredAt   time.Time `json:"occurred_at"`   // Giờ quyết định, cùng mọi lần gửi bù.
}

// enqueueAgentAlert thêm một lần phát sinh vào outbox trong giao dịch tx của
// quyết định. Nhóm và tên Máy được chép từ hồ sơ Agent ngay lúc này, vì đó là
// điều quyết định ai được xem cảnh báo.
//
// Tham số:
//   - kind: một trong các hằng alertcontract.Kind… của Agent Management.
//   - machineID, agentID: Máy và bản cài do server xác định. Hàng agent của
//     agentID phải đã có trong tx.
//   - now: giờ quyết định, lấy từ PostgreSQL.
//
// Trả lỗi khi ghi hỏng; bên gọi phải rollback cả nghiệp vụ. agentID không có
// trong bảng agent thì không dòng nào được ghi và hàm cũng trả lỗi.
func enqueueAgentAlert(ctx context.Context, tx *sql.Tx, kind string, machineID, agentID uuid.UUID, now time.Time) error {
	return enqueueAgentAlertAs(ctx, tx, uuid.New(), kind, machineID, agentID, now)
}

// enqueueAgentAlertAs như enqueueAgentAlert, với ID lần phát sinh occurrenceID do bên gọi chọn. Dùng cho quyết định có thể được
// ra lại từ cùng một bản tin sau khi khôi phục database: cùng ID thì Alert Management bỏ bản trùng.
func enqueueAgentAlertAs(ctx context.Context, tx *sql.Tx, occurrenceID uuid.UUID, kind string, machineID, agentID uuid.UUID, now time.Time) error {
	// Ép kiểu từng tham số: trong danh sách SELECT, PostgreSQL không suy kiểu
	// tham số từ cột đích của INSERT.
	res, err := tx.ExecContext(ctx, `
		INSERT INTO agent_alert_outbox (occurrence_id, kind, machine_id, agent_id, occurred_at, group_id, hostname)
		SELECT $1::uuid, $2::text, $3::uuid, a.agent_id, $5::timestamptz, a.group_id, a.hostname
		FROM agent AS a WHERE a.agent_id = $4::uuid`,
		occurrenceID, kind, machineID, agentID, now)
	if err != nil {
		return err
	}
	// Quyết định đã ghi mà cảnh báo không có dòng nào là mất cảnh báo trong im
	// lặng, nên coi là lỗi.
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return errors.New("không thấy hồ sơ Agent để ghi cảnh báo")
	}
	return nil
}

const (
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
		INSERT INTO agent_alert_outbox (occurrence_id, kind, machine_id, agent_id, occurred_at, group_id, hostname)
		SELECT $1::uuid, $2::text, $3::uuid, a.agent_id, $5::timestamptz, a.group_id, a.hostname
		FROM agent AS a
		WHERE a.agent_id = $4::uuid AND NOT EXISTS (
			SELECT 1 FROM agent_alert_outbox
			WHERE agent_id = $4::uuid AND kind = $2::text
			  AND occurred_at > $5::timestamptz - make_interval(secs => $6))`,
		uuid.New(), alertcontract.KindCloneSuspected, machineID, agentID, now, cloneAlertWindow.Seconds())
	return err
}

// publishNextAgentAlert lấy một dòng đã commit từ db và gửi bằng producer.
// skipped là ID các dòng không dựng được bản tin mà vòng gửi đã bỏ qua; phải khác
// nil, vì nil thành NULL trong SQL và "<> ALL(NULL)" không chọn dòng nào.
// Trả true sau ACK và commit mốc đã gửi. Trả false nếu hết dòng hoặc lỗi; dòng
// không dựng được bản tin thì lỗi là *alertcontract.UnsendableError.
func publishNextAgentAlert(ctx context.Context, db *sql.DB, producer *kgo.Client, skipped []string) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch gửi cảnh báo: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var (
		alert    agentAlert
		groupID  uuid.NullUUID  // NULL: dòng do bản cũ ghi, gửi theo khuôn cũ.
		hostname sql.NullString // Đi cùng group_id.
	)
	// Bản Agent Management khác có thể gửi dòng khác trong lúc chờ ACK.
	err = tx.QueryRowContext(ctx, `
		SELECT occurrence_id, kind, machine_id, agent_id, occurred_at, group_id, hostname
		FROM agent_alert_outbox WHERE published_at IS NULL AND occurrence_id <> ALL($1::uuid[])
		ORDER BY occurred_at, occurrence_id LIMIT 1 FOR UPDATE SKIP LOCKED`, skipped).
		Scan(&alert.OccurrenceID, &alert.Kind, &alert.MachineID, &alert.AgentID, &alert.OccurredAt, &groupID, &hostname)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("đọc cảnh báo chờ gửi: %w", err)
	}
	alert.OccurredAt = alert.OccurredAt.UTC()
	var record *kgo.Record
	if groupID.Valid {
		record, err = alertcontract.SystemAlert{
			Kind:         alert.Kind,         // Chọn tên, mức độ và cách gộp của luật hệ thống.
			OccurrenceID: alert.OccurrenceID, // Alert Management loại trùng theo ID này.
			OccurredAt:   alert.OccurredAt,   // Giờ quyết định, giống nhau ở mọi lần gửi lại.
			MachineID:    alert.MachineID,    // Thực thể gộp của "Agent bị thay".
			Agent: alertcontract.Agent{
				ID:       alert.AgentID,   // Bản cài phát sinh cảnh báo.
				GroupID:  groupID.UUID,    // Người của nhóm này thấy được cảnh báo.
				Hostname: hostname.String, // Tên Máy lúc ra quyết định.
			},
		}.Record()
	} else {
		record, err = legacyAgentAlertRecord(alert)
	}
	if err != nil {
		return false, err
	}
	if err := producer.ProduceSync(ctx, record).FirstErr(); err != nil {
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

// legacyAgentAlertRecord dựng bản ghi khuôn Phase 1 cho dòng do bản cũ ghi:
// không header, key là ID lần phát sinh. Alert Management vẫn đọc khuôn này.
//
// Trả lỗi khi không mã hoá được JSON.
func legacyAgentAlertRecord(alert agentAlert) (*kgo.Record, error) {
	payload, err := json.Marshal(alert)
	if err != nil {
		return nil, fmt.Errorf("mã hoá cảnh báo: %w", err)
	}
	return &kgo.Record{
		Topic: alertcontract.Topic,                 // Topic được tạo trước theo ADR 0005.
		Key:   []byte(alert.OccurrenceID.String()), // Cùng khoá với mọi bản gửi lại.
		Value: payload,                             // Chỉ các trường được phép trong agentAlert.
	}, nil
}

// runAgentAlertPublisher gửi các dòng đã commit từ db lên Redpanda qua
// producer. log báo lỗi vận hành, ctx huỷ thì dừng và để lại dòng chưa đánh dấu.
// Lỗi của DB hay broker thì thử lại; dòng không dựng được bản tin thì bỏ qua tới
// khi khởi động lại, giữ nguyên trong bảng, và cộng unsendable một lần.
func runAgentAlertPublisher(ctx context.Context, db *sql.DB, producer *kgo.Client, log *slog.Logger, unsendable prometheus.Counter) {
	skipped := []string{} // ID các dòng đã bỏ qua; chỉ goroutine này dùng.
	for ctx.Err() == nil {
		// Hạn này cũng giới hạn thời gian giữ khoá SQL khi broker chậm.
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		sent, err := publishNextAgentAlert(attempt, db, producer, skipped)
		cancel()
		if sent {
			continue
		}
		var bad *alertcontract.UnsendableError
		if errors.As(err, &bad) {
			skipped = append(skipped, bad.OccurrenceID.String())
			unsendable.Inc()
			log.ErrorContext(ctx, "bỏ qua cảnh báo không dựng được bản tin tới khi khởi động lại", "err", err)
			continue // Dòng này không còn được chọn, nên đi tiếp ngay không quay tại chỗ.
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
