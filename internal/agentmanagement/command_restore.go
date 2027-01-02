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

// commandRestoredLockNotice là dòng nhắc người vận hành: từ lần khôi phục này không Máy nào đổi phiên bản Agent cho tới khi
// Administrator mở khoá trên trang (06.21 mục 10.1).
const commandRestoredLockNotice = "Việc nâng cấp Agent đang khoá: báo Administrator mở trang Gói cập nhật để xem lại và mở khoá.\n"

// restoredCommand là một lệnh đang chờ trong bản sao vừa nạp.
type restoredCommand struct {
	id        uuid.UUID // Mã lệnh.
	agentID   uuid.UUID // Bản cài nhận lệnh.
	machineID uuid.UUID // Máy của bản cài.
	hostname  string    // Tên Máy, do Agent khai.
	kind      string    // scan hoặc restore.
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
// Lệnh khôi phục tệp theo cùng lựa chọn; ngoại lệ của lệnh bị huỷ do QuarantineSweeper
// gỡ khi dịch vụ mở lại (LLD 9.4 mục 11).
//
// Cả hai lựa chọn đều ghi một dòng agent_restore_mark, để biết hồ sơ cấp mã gỡ có thể
// thiếu từ lúc nào (LLD 9.7 mục 11), khoá mọi việc nâng cấp Agent tới khi Administrator mở,
// đưa tiến độ nâng cấp về mức mà bản sao còn nói đúng được (06.21 mục 10), và quên đợt mất
// lớp bảo vệ chưa cảnh báo (LLD 9.4 mục 20), giữ bộ nhận diện đang thử và tạm dừng bản đang phát hành (06.20 mục 27.3).
//
// Tham số:
//   - args:   phần sau "command restored" trên dòng lệnh.
//   - stdout: mỗi lệnh một dòng, một dòng nhắc về khoá nâng cấp, rồi một dòng tổng, in sau khi đã commit.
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
		fmt.Fprintf(&out, "command_id=%s kind=%s machine_id=%s hostname=%q created_by=%q created_at=%s state=%s\n",
			c.id, c.kind, c.machineID, c.hostname, c.author, c.createdAt.UTC().Format(time.RFC3339), c.state)
	}
	out.WriteString(commandRestoredLockNotice)
	fmt.Fprintf(&out, "command restored %s commands=%d\n", args[0], len(commands))
	_, err = stdout.Write(out.Bytes())
	return err
}

// settleRestored giữ hoặc kết thúc các lệnh đang chờ, kèm một dòng kiểm toán cho
// mỗi lệnh, dấu khôi phục, khoá nâng cấp Agent và đợt mất lớp bảo vệ đang dở, trong một giao dịch.
//
// Tham số:
//   - keep:  true để giữ lệnh còn hạn; false để kết thúc mọi lệnh Chờ gửi, Đã gửi.
//   - event: người vận hành và ID yêu cầu, chung cho mọi dòng kiểm toán.
//   - now:   giờ kết thúc, và giờ để biết lệnh nào còn hạn.
//
// Trả các lệnh theo thứ tự tạo; lỗi thì giao dịch đã huỷ.
func settleRestored(ctx context.Context, db *sql.DB, keep bool, event audit.Event, now time.Time) ([]restoredCommand, error) {
	action, reason := contract.AuditCommandCancel, contract.CommandReasonDatabaseRestored
	args := []any{now, reason}
	query := `
		WITH ended AS (
			UPDATE agent_command SET ` + endUnfinished + `
			WHERE state IN ('pending', 'sent')
			RETURNING command_id, agent_id, created_by_name, created_at, state, kind)
		SELECT cmd.command_id, a.agent_id, a.machine_id, a.hostname, cmd.created_by_name, cmd.created_at, cmd.state, cmd.kind
		FROM ended cmd JOIN agent a USING (agent_id) ORDER BY cmd.created_at, cmd.command_id`
	if keep {
		action, reason = contract.AuditCommandRestoreKeep, ""
		args = []any{now}
		query = `
		SELECT cmd.command_id, a.agent_id, a.machine_id, a.hostname, cmd.created_by_name, cmd.created_at, cmd.state, cmd.kind
		FROM agent_command cmd JOIN agent a USING (agent_id)
		WHERE cmd.state IN ('pending', 'sent') AND cmd.expires_at > $1 ORDER BY cmd.created_at, cmd.command_id`
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("đọc lệnh đang chờ: %w", err)
	}
	var commands []restoredCommand
	for rows.Next() {
		var c restoredCommand
		if err = rows.Scan(&c.id, &c.agentID, &c.machineID, &c.hostname, &c.author, &c.createdAt, &c.state, &c.kind); err != nil {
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
	// Dấu khôi phục, dù giữ hay huỷ lệnh: hồ sơ cấp mã gỡ sau lúc sao lưu đã mất theo bản cũ, nên tin gỡ bằng các mã đó không đối
	// chiếu được chứ không phải là đáng ngờ (LLD 9.7 Đ8). Giờ của PostgreSQL, cùng đồng hồ với các mốc sẽ so với nó.
	if _, err := tx.ExecContext(ctx, `INSERT INTO agent_restore_mark (restored_at) VALUES (clock_timestamp())`); err != nil {
		return nil, fmt.Errorf("ghi dấu khôi phục: %w", err)
	}
	// Sau khi có dấu, để khoá đánh dấu luôn cả dấu vừa ghi. Cùng giao dịch: lệnh lỗi giữa chừng thì không có gì đổi.
	if err := lockRestoredUpgrades(ctx, tx, recorder, event, sql.NullTime{}); err != nil {
		return nil, err
	}
	if err := forgetRestoredProtection(ctx, tx); err != nil {
		return nil, err
	}
	// Bộ nhận diện: giữ bản đang thử, tạm dừng bản đang phát hành (06.20 mục 27.3).
	if err := lockRestoredContent(ctx, tx, recorder, event); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit lựa chọn sau khôi phục: %w", err)
	}
	return commands, nil
}

// forgetRestoredUpgrades sửa agent_upgrade của bản sao vừa nạp (06.21 mục 10), trong giao dịch tx. Bản sao không biết điều gì
// đã xảy ra sau lúc sao lưu:
//
//   - lần tải hay lần cài đang dở về "đang chờ", để Máy đang tắt không bị tính là im lặng;
//   - "đã lên" cũng về "đang chờ": Máy có thể đã bị hạ sau đó, và để nguyên thì lần nối lại tới tưởng đĩa của Máy bị trả về
//     rồi ghi Lỗi. Máy vẫn chạy bản đó thì phiên kế tiếp ghi "đã lên" lại, không đếm;
//   - không kết quả nào còn được đếm vào việc tự ngừng, vì tỉ lệ lỗi trong bản sao thiếu các Máy đã lên sau đó.
//
// Máy lỗi giữ nguyên lý do, nên nút Thử lại vẫn dùng được. Trả số dòng về "đang chờ" cho kiểm toán của khoá, hoặc lỗi database.
func forgetRestoredUpgrades(ctx context.Context, tx *sql.Tx) (waiting int64, err error) {
	returned, err := tx.ExecContext(ctx, `
		UPDATE agent_upgrade SET state = 'waiting', finished_at = NULL, counted = false, changed_at = statement_timestamp()
		WHERE state IN ('downloading', 'restarting', 'upgraded')`)
	if err != nil {
		return 0, fmt.Errorf("đưa các lần nâng cấp về đang chờ: %w", err)
	}
	if waiting, err = returned.RowsAffected(); err != nil {
		return 0, fmt.Errorf("đếm lần nâng cấp vừa về đang chờ: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_upgrade SET counted = false WHERE counted`); err != nil {
		return 0, fmt.Errorf("thôi đếm kết quả nâng cấp của bản sao: %w", err)
	}
	return waiting, nil
}
