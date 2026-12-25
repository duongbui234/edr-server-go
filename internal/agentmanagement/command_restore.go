package agentmanagement

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const commandRestoredUsage = "dùng: edr-agent-management command restored keep|cancel"

// restoredCommand là một lệnh đang chờ trong bản sao vừa nạp.
type restoredCommand struct {
	id        uuid.UUID // Mã lệnh.
	agentID   uuid.UUID // Bản cài nhận lệnh.
	machineID uuid.UUID // Máy của bản cài.
	hostname  string    // Tên Máy, do Agent khai.
	author    string    // Tên đăng nhập của người tạo.
	createdAt time.Time // Giờ tạo.
	state     string    // Trạng thái sau lựa chọn.
}

// commandRestoredCommand: "command restored keep|cancel" xử lý các lệnh đang chờ
// của bản sao vừa nạp (LLD 9.3 mục 10.3 bước 4). scripts/lab-restore.sh chạy nó khi
// các dịch vụ còn dừng.
//
//   - cancel: Chờ gửi thành Đã huỷ; Đã gửi thành Không rõ kết quả, vì có thể Agent
//     đã quét. Tính cả lệnh quá hạn.
//   - keep: không đổi gì. Lệnh còn hạn sẽ được gửi tiếp, kể cả lệnh đã bị huỷ sau
//     lúc sao lưu; lệnh in chúng ra để người vận hành biết.
//
// Lệnh Agent đã nhận không thuộc cả hai: kết quả đọc lại từ topic sẽ kết thúc nó.
//
// Tham số:
//   - args:   phần sau "command restored" trên dòng lệnh.
//   - stdout: mỗi lệnh một dòng rồi một dòng tổng, in sau khi đã commit.
//
// Trả lỗi khi lựa chọn sai, Agent Management còn chạy, hoặc database hay kiểm toán
// không ghi được. Khi lỗi, không lệnh nào đổi.
func commandRestoredCommand(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) != 1 || (args[0] != "keep" && args[0] != "cancel") {
		return errors.New(commandRestoredUsage)
	}
	db, err := postgres.OpenFromEnv(ctx, "EDR_AGENT_MANAGEMENT_DATABASE_URL")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	// Lệnh dùng chính role runtime, nên chỉ giữ một kết nối để refuseWhileServing
	// không đếm nhầm kết nối thứ hai của nó.
	db.SetMaxOpenConns(1)
	if err := refuseWhileServing(ctx, db); err != nil {
		return err
	}
	commands, err := settleRestored(ctx, db, args[0] == "keep", operatorEvent(cliActorID()), time.Now())
	if err != nil {
		return err
	}
	var out bytes.Buffer
	for _, c := range commands {
		// %q: tên Máy do Agent khai, có thể chứa ký tự điều khiển của terminal.
		fmt.Fprintf(&out, "command_id=%s machine_id=%s hostname=%q created_by=%q created_at=%s state=%s\n",
			c.id, c.machineID, c.hostname, c.author, c.createdAt.UTC().Format(time.RFC3339), c.state)
	}
	fmt.Fprintf(&out, "command restored %s commands=%d\n", args[0], len(commands))
	_, err = stdout.Write(out.Bytes())
	return err
}

// settleRestored giữ hoặc kết thúc các lệnh đang chờ, kèm một dòng kiểm toán cho
// mỗi lệnh, trong một giao dịch.
//
// Tham số:
//   - keep:  true để giữ lệnh còn hạn; false để kết thúc mọi lệnh Chờ gửi, Đã gửi.
//   - event: người vận hành và ID yêu cầu, chung cho mọi dòng kiểm toán.
//   - now:   giờ kết thúc, và giờ để biết lệnh nào còn hạn.
//
// Trả các lệnh theo thứ tự tạo; lỗi thì giao dịch đã huỷ.
func settleRestored(ctx context.Context, db *sql.DB, keep bool, event audit.Event, now time.Time) ([]restoredCommand, error) {
	action, reason := contract.AuditCommandCancel, contract.CommandReasonDatabaseRestored
	query := `
		WITH ended AS (
			UPDATE agent_command
			SET state = CASE state WHEN 'pending' THEN 'cancelled' ELSE 'unknown' END, ended_at = $1,
			    cancel_reason = CASE state WHEN 'pending' THEN '` + contract.CommandReasonDatabaseRestored + `' END,
			    reason = CASE state WHEN 'pending' THEN NULL ELSE '` + contract.CommandReasonDatabaseRestored + `' END
			WHERE state IN ('pending', 'sent')
			RETURNING command_id, agent_id, created_by_name, created_at, state)
		SELECT cmd.command_id, a.agent_id, a.machine_id, a.hostname, cmd.created_by_name, cmd.created_at, cmd.state
		FROM ended cmd JOIN agent a USING (agent_id) ORDER BY cmd.created_at, cmd.command_id`
	if keep {
		action, reason = contract.AuditCommandRestoreKeep, ""
		query = `
		SELECT cmd.command_id, a.agent_id, a.machine_id, a.hostname, cmd.created_by_name, cmd.created_at, cmd.state
		FROM agent_command cmd JOIN agent a USING (agent_id)
		WHERE cmd.state IN ('pending', 'sent') AND cmd.expires_at > $1 ORDER BY cmd.created_at, cmd.command_id`
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, query, now)
	if err != nil {
		return nil, fmt.Errorf("đọc lệnh đang chờ: %w", err)
	}
	var commands []restoredCommand
	for rows.Next() {
		var c restoredCommand
		if err = rows.Scan(&c.id, &c.agentID, &c.machineID, &c.hostname, &c.author, &c.createdAt, &c.state); err != nil {
			break
		}
		commands = append(commands, c)
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("đọc lệnh đang chờ: %w", err)
	}
	recorder := audit.New(mtls.AgentManagement, slog.Default(), prometheus.NewRegistry())
	event.OccurredAt = now
	for _, c := range commands {
		e := operationEvent(event, action, contract.AuditCommandObject, c.id.String())
		if e.Details, err = json.Marshal(commandAuditDetails{AgentID: c.agentID.String(), State: c.state, Reason: reason}); err != nil {
			return nil, fmt.Errorf("đóng gói bằng chứng kiểm toán: %w", err)
		}
		if err := recorder.Write(ctx, tx, e); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit lựa chọn sau khôi phục: %w", err)
	}
	return commands, nil
}
