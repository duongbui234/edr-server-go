package agentmanagement

// Gửi cảnh báo lớp bảo vệ từ bảng agent_protection_alert lên topic alert (LLD 9.4 mục 22.4). Một lô là một bản tin, và mã
// lô là occurrence_id của bản tin: gửi lại sau khi bị giết vẫn đúng mã đó và đúng các Máy đó, nên Alert Management bỏ
// trùng được.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// protectionSendLock giữ cho mỗi lúc chỉ một tiến trình gửi. false: tiến trình khác đang gửi.
const protectionSendLock = `SELECT pg_try_advisory_xact_lock(hashtextextended('agent_protection_send', 0))`

// protectionGroup là câu gom ở LLD 9.4 mục 22.4: gom các Máy chưa vào lô nào của một đợt thành một lô, tối đa 1.000 Máy
// (trần alertcontract.MaxAgents). Đứng riêng một giao dịch và commit trước khi gửi: bị giết giữa chừng thì lần gửi lại có
// đúng mã đó và đúng các Máy đó. $1 mã lô mới, cũng là occurrence_id của bản tin.
const protectionGroup = `
UPDATE agent_protection_alert SET batch_id = $1 WHERE occurrence_id IN (
  SELECT occurrence_id FROM agent_protection_alert WHERE batch_id IS NULL AND burst_id = (
    SELECT burst_id FROM agent_protection_alert WHERE batch_id IS NULL GROUP BY burst_id
    -- Đợi 90 giây kể từ Máy đầu tiên còn chờ, vì mỗi Máy báo một phút một lần. Giờ ở tương lai: đồng hồ vừa lùi, gửi luôn.
    HAVING min(created_at) NOT BETWEEN clock_timestamp() - interval '90 seconds' AND clock_timestamp()
    ORDER BY min(created_at) LIMIT 1)
  ORDER BY occurred_at, occurrence_id LIMIT 1000 FOR UPDATE SKIP LOCKED)`

// protectionOldestBatch là câu ở LLD 9.4 mục 22.4: trả mọi Máy của lô cũ nhất chưa gửi. $1 là các lô không dựng được bản
// tin mà vòng gửi đã bỏ qua.
const protectionOldestBatch = `
SELECT r.batch_id, r.burst_id, b.started_at, r.agent_id, r.machine_id, r.group_id, r.hostname, r.state, r.reason, r.bad_ms, r.occurred_at
FROM agent_protection_alert r LEFT JOIN agent_protection_burst b USING (burst_id)
WHERE r.batch_id = (SELECT batch_id FROM agent_protection_alert
  WHERE published_at IS NULL AND batch_id IS NOT NULL -- Dòng còn đợi 90 giây thì chưa có lô. So nó với danh sách rỗng ở dòng dưới ra đúng, và nó sẽ chắn các cảnh báo đứng sau.
    AND batch_id <> ALL ($1::uuid[])
  ORDER BY occurred_at, batch_id LIMIT 1)
ORDER BY r.occurred_at, r.occurrence_id`

// protectionRow là một dòng chờ gửi: một Máy trong một cảnh báo.
type protectionRow struct {
	batchID    uuid.UUID     // Mã bản tin.
	burstID    uuid.NullUUID // NULL: cảnh báo riêng.
	startedAt  sql.NullTime  // Giờ mở đợt, của cảnh báo chung.
	agentID    uuid.UUID     // Bản cài.
	machineID  uuid.UUID     // Máy.
	groupID    uuid.UUID     // Nhóm lúc quyết định.
	hostname   string        // Tên Máy lúc quyết định.
	state      string        // off hoặc error.
	reason     string        // Vì sao.
	badMs      sql.NullInt64 // Đã bao lâu; NULL là Máy im lặng.
	occurredAt time.Time     // Lúc đủ giờ.
}

// alone dựng cảnh báo riêng của một Máy.
func (r protectionRow) alone() alertcontract.SystemAlert {
	facts, action := protectionText(r.state, r.reason, r.badMs)
	return alertcontract.SystemAlert{
		Kind:         alertcontract.KindAgentProtectionOff, // Gộp theo Máy trong ngày.
		OccurrenceID: r.batchID,                            // Alert Management loại trùng theo ID này.
		OccurredAt:   r.occurredAt.UTC(),                   // Giờ quyết định, giống nhau ở mọi lần gửi lại.
		MachineID:    r.machineID,                          // Thực thể gộp.
		Agent: alertcontract.Agent{
			ID:       r.agentID,  // Bản cài.
			GroupID:  r.groupID,  // Người của nhóm này thấy được cảnh báo.
			Hostname: r.hostname, // Tên Máy lúc ra quyết định.
		},
		Facts:  facts,  // Bị tắt hay lỗi, vì sao, bao lâu.
		Action: action, // Khác câu của luật khi Máy im lặng.
	}
}

// protectionMany dựng cảnh báo chung của một lô (LLD 9.4 mục 22.2).
//
// Tham số:
//   - batch: các dòng của một lô thuộc cùng một đợt, sắp theo giờ đủ 15 phút; không rỗng.
func protectionMany(batch []protectionRow) alertcontract.SystemAlert {
	agents := make([]alertcontract.Agent, len(batch))
	for i, r := range batch {
		agents[i] = alertcontract.Agent{
			ID:       r.agentID,          // Bản cài.
			GroupID:  r.groupID,          // Người của nhóm này thấy được Máy trong cảnh báo.
			Hostname: r.hostname,         // Tên Máy lúc ra quyết định.
			LastSeen: r.occurredAt.UTC(), // Lúc Máy này đủ 15 phút.
		}
	}
	return alertcontract.SystemAlert{
		Kind:         alertcontract.KindAgentProtectionOffMany, // Gộp theo đợt.
		OccurrenceID: batch[0].batchID,                         // Alert Management loại trùng theo ID này.
		// Giờ muộn nhất trong lô: dòng chép từ cảnh báo riêng mang giờ sớm hơn lúc mở đợt.
		OccurredAt: batch[len(batch)-1].occurredAt.UTC(),
		BurstID:    batch[0].burstID.UUID,         // Mọi lô của đợt vào cùng một cảnh báo.
		GroupAt:    batch[0].startedAt.Time.UTC(), // Giờ mở đợt quyết định cửa sổ gộp.
		Agents:     agents,                        // Quyết định ai được xem cảnh báo.
		Facts:      protectionManyText(batch),     // Bao nhiêu Máy, vì sao.
	}
}

// readProtectionBatch đọc lô cũ nhất chưa gửi. Trả slice rỗng khi không còn gì; lỗi database trả nguyên.
func readProtectionBatch(ctx context.Context, tx *sql.Tx, skipped []string) ([]protectionRow, error) {
	rows, err := tx.QueryContext(ctx, protectionOldestBatch, skipped)
	if err != nil {
		return nil, fmt.Errorf("đọc cảnh báo lớp bảo vệ chờ gửi: %w", err)
	}
	defer func() { _ = rows.Close() }() // Lỗi đọc thật đã có ở rows.Err bên dưới.
	var batch []protectionRow
	for rows.Next() {
		var r protectionRow
		if err := rows.Scan(&r.batchID, &r.burstID, &r.startedAt, &r.agentID, &r.machineID, &r.groupID, &r.hostname,
			&r.state, &r.reason, &r.badMs, &r.occurredAt); err != nil {
			return nil, fmt.Errorf("đọc cảnh báo lớp bảo vệ chờ gửi: %w", err)
		}
		batch = append(batch, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc cảnh báo lớp bảo vệ chờ gửi: %w", err)
	}
	return batch, nil
}

// publishNextProtectionAlert gom một lô của đợt chung đã đủ 90 giây, rồi gửi lô cũ nhất đã commit và điền published_at
// cho cả lô, trong một giao dịch.
//
// Tham số:
//   - db:       pool role runtime.
//   - producer: producer chung của Agent Management.
//   - skipped:  mã các lô không dựng được bản tin mà vòng gửi đã bỏ qua; phải khác nil, vì nil thành NULL trong SQL và
//     "<> ALL(NULL)" không chọn dòng nào.
//
// Trả kind của bản tin đã gửi, rỗng khi không có gì để gửi hoặc tiến trình khác đang gửi. Lô không dựng được bản tin thì
// lỗi là *alertcontract.UnsendableError; lỗi database hay broker thì lô ở lại để gửi sau.
func publishNextProtectionAlert(ctx context.Context, db *sql.DB, producer *kgo.Client, skipped []string) (string, error) {
	// Tự commit, trước giao dịch gửi: mã lô phải bền trước khi bản tin rời đi.
	if _, err := db.ExecContext(ctx, protectionGroup, uuid.New()); err != nil {
		return "", fmt.Errorf("gom lô cảnh báo chung lớp bảo vệ: %w", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("mở giao dịch gửi cảnh báo lớp bảo vệ: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var locked bool
	if err := tx.QueryRowContext(ctx, protectionSendLock).Scan(&locked); err != nil {
		return "", fmt.Errorf("lấy khoá gửi cảnh báo lớp bảo vệ: %w", err)
	}
	if !locked {
		return "", nil
	}
	batch, err := readProtectionBatch(ctx, tx, skipped)
	if err != nil || len(batch) == 0 {
		return "", err
	}
	alert := batch[0].alone() // Cảnh báo riêng: lô chỉ có một dòng.
	if batch[0].burstID.Valid {
		alert = protectionMany(batch)
	}
	record, err := alert.Record()
	if err != nil {
		return "", err
	}
	if err := producer.ProduceSync(ctx, record).FirstErr(); err != nil {
		return "", fmt.Errorf("gửi cảnh báo lớp bảo vệ lên Redpanda: %w", err)
	}
	// Dừng hay lỗi sau ACK thì giao dịch rollback, lần sau gửi lại cùng batch_id.
	if _, err := tx.ExecContext(ctx, `UPDATE agent_protection_alert SET published_at = clock_timestamp() WHERE batch_id = $1`,
		batch[0].batchID); err != nil {
		return "", fmt.Errorf("đánh dấu đã gửi cảnh báo lớp bảo vệ: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit mốc đã gửi cảnh báo lớp bảo vệ: %w", err)
	}
	return alert.Kind, nil
}

// RunProtectionAlertPublisher gửi các cảnh báo lớp bảo vệ đã commit, cho tới khi ctx huỷ. Lỗi của database hay broker thì
// thử lại sau một giây; lô không dựng được bản tin thì bỏ qua tới khi khởi động lại, giữ nguyên trong bảng, và cộng
// unsendable một lần, để một dòng hỏng không chặn mọi cảnh báo sau nó.
//
// Tham số:
//   - db, producer: như publishNextProtectionAlert.
//   - log:          log vận hành.
//   - unsendable:   bộ đếm chung của outbox cảnh báo; nil thì không đếm.
//   - metrics:      đếm cảnh báo đã gửi; nil thì không đếm.
func RunProtectionAlertPublisher(ctx context.Context, db *sql.DB, producer *kgo.Client, log *slog.Logger,
	unsendable prometheus.Counter, metrics *ProtectionMetrics) {
	skipped := []string{} // Mã các lô đã bỏ qua; chỉ goroutine này dùng.
	for ctx.Err() == nil {
		// Hạn này cũng giới hạn thời gian giữ khoá SQL khi broker chậm.
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		kind, err := publishNextProtectionAlert(attempt, db, producer, skipped)
		cancel()
		if err == nil && kind != "" {
			metrics.published(kind)
			continue // Còn lô nữa thì gửi ngay.
		}
		var bad *alertcontract.UnsendableError
		if errors.As(err, &bad) {
			skipped = append(skipped, bad.OccurrenceID.String())
			if unsendable != nil {
				unsendable.Inc()
			}
			log.ErrorContext(ctx, "bỏ qua cảnh báo lớp bảo vệ không dựng được bản tin tới khi khởi động lại", "err", err)
			continue
		}
		if err != nil && ctx.Err() == nil {
			log.ErrorContext(ctx, "chưa gửi xong cảnh báo lớp bảo vệ", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
