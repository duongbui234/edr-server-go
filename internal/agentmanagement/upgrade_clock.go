package agentmanagement

// Sửa các mốc giờ của phần nâng cấp nằm quá xa ở tương lai (06.21 mục 10, "Đồng hồ"). Đồng hồ PostgreSQL từng chạy trước rồi
// được chỉnh lại thì để lại các mốc như vậy. Để nguyên thì chúng tự có hiệu lực khi giờ thật tới nơi, hoặc chặn mọi lần xác
// nhận hạ sau đó. Chạy ở ba nơi, luôn trong giao dịch đang giữ khoá cây nhóm: vòng quét, lần tính lại lúc khởi động, và mọi
// thao tác trên cây nhóm trước khi ghi (hai nơi sau đi qua editGroupTree).

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// upgradeClockSlack là một mốc được nằm trước giờ PostgreSQL bao lâu mà chưa bị coi là sai (06.21 mục 10).
const upgradeClockSlack = 5 * time.Minute

// futureTimesExist báo còn mốc nào repairFutureTimes phải sửa. $1 là upgradeClockSlack tính bằng giây. GREATEST bỏ qua NULL,
// nên dòng chưa có kết quả vẫn được xét.
const futureTimesExist = `
	SELECT EXISTS (SELECT 1 FROM agent_group_version_target
	               WHERE GREATEST(downgrade_confirmed_at, decided_at) > statement_timestamp() + make_interval(secs => $1))
	    OR EXISTS (SELECT 1 FROM agent
	               WHERE COALESCE(group_changed_at, enrolled_at) > statement_timestamp() + make_interval(secs => $1))
	    OR EXISTS (SELECT 1 FROM agent_upgrade
	               WHERE GREATEST(reported_at, finished_at, changed_at) > statement_timestamp() + make_interval(secs => $1))`

// repairFutureTimes sửa từng mốc nằm quá upgradeClockSlack ở tương lai, mỗi mốc xét riêng:
//   - dấu xác nhận hạ: xoá;
//   - decided_at: kéo về hiện tại, kể cả khi không có dấu, vì lần xác nhận kế tiếp lấy giờ theo nó;
//   - group_changed_at: kéo về GREATEST(hiện tại, dấu còn lại của nhóm), để Máy đó nhận được lần xác nhận kế tiếp. Máy đăng ký
//     bởi bản cũ chưa có cột này thì xét enrolled_at, vì câu gửi policy dùng mốc đó thay;
//   - reported_at, finished_at, changed_at của agent_upgrade: kéo về hiện tại.
//
// "Hiện tại" là một now() chung cho cả giao dịch, cắt tới mili giây: các mốc từng cùng ở tương lai bằng nhau sau khi sửa, nên
// mục 7.3 bước 3 so "muộn hơn" không ghi Lỗi oan.
//
// Tham số tx là giao dịch đang giữ khoá cây nhóm. Trả số dòng đã sửa, hoặc lỗi database hay lỗi mã hoá.
func repairFutureTimes(ctx context.Context, tx *sql.Tx) (int64, error) {
	var needed bool
	// Ca thường không có gì để sửa: một câu đọc thay cho năm câu ghi.
	if err := tx.QueryRowContext(ctx, futureTimesExist, upgradeClockSlack.Seconds()).Scan(&needed); err != nil {
		return 0, fmt.Errorf("tìm mốc giờ nằm ở tương lai: %w", err)
	}
	if !needed {
		return 0, nil
	}
	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT date_trunc('milliseconds', now())`).Scan(&now); err != nil {
		return 0, fmt.Errorf("đọc giờ sửa mốc: %w", err)
	}
	limit := now.Add(upgradeClockSlack)
	decided, err := marshalFragment(&uplink.AgentVersionV1{DecidedAtUnixMs: now.UnixMilli()})
	if err != nil {
		return 0, err
	}
	var repaired int64
	// Dấu xác nhận trước, vì group_changed_at kéo về dấu còn lại của nhóm.
	for _, step := range []struct {
		doing, query string
		args         []any
	}{
		{"xoá dấu xác nhận hạ ở tương lai", `
			UPDATE agent_group_version_target SET downgrade_confirmed_at = NULL, downgrade_content = ''
			WHERE downgrade_confirmed_at > $1`, []any{limit}},
		{"kéo giờ quyết định đích về hiện tại", `
			UPDATE agent_group_version_target SET decided_at = $2, decided_content = $3
			WHERE decided_at > $1`, []any{limit, now, decided}},
		{"kéo giờ vào nhóm về hiện tại", `
			UPDATE agent a SET group_changed_at = GREATEST($2::timestamptz,
			    (SELECT v.downgrade_confirmed_at FROM agent_group_version_target v WHERE v.group_id = a.group_id))
			WHERE COALESCE(a.group_changed_at, a.enrolled_at) > $1`, []any{limit, now}},
		{"kéo giờ tiến độ nâng cấp về hiện tại", `
			UPDATE agent_upgrade SET
			    reported_at = CASE WHEN reported_at > $1 THEN $2 ELSE reported_at END,
			    finished_at = CASE WHEN finished_at > $1 THEN $2 ELSE finished_at END,
			    changed_at = CASE WHEN changed_at > $1 THEN $2 ELSE changed_at END
			WHERE GREATEST(reported_at, finished_at, changed_at) > $1`, []any{limit, now}},
	} {
		result, err := tx.ExecContext(ctx, step.query, step.args...)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", step.doing, err)
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("%s: %w", step.doing, err)
		}
		repaired += rows
	}
	return repaired, nil
}
