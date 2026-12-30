package agentmanagement

// Xác nhận hạ phiên bản (06.21 mục 6.1 bước 4 và mục 10). Agent chỉ hạ khi server gửi dấu xác nhận và nó chưa dùng dấu đó.
// Dấu nằm ở dòng đích của nhóm (agent_group_version_target.downgrade_confirmed_at và mảnh downgrade_content), và chỉ áp
// dụng cho Agent đã ở trong nhóm trước giờ của dấu (agentVersionJoin). Mọi giờ do PostgreSQL ghi và so.

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// downgradeConfirm là phần xác nhận hạ của một yêu cầu lưu hoặc quay về. Giá trị rỗng là không xác nhận.
type downgradeConfirm struct {
	asked bool // Người dùng đánh dấu "Hạ các Máy này" (confirm_downgrade).
	// Tổng số Máy của các nhóm nhận đích mà người dùng đã thấy ở bản xem trước (confirm_downgrade_machines). Chỉ xét lúc lưu thật.
	machines uint32
}

// downgradeNotAllowed là lỗi của yêu cầu xác nhận hạ mà không chọn một số phiên bản: INVALID_ARGUMENT
// CONFIRM_DOWNGRADE_NOT_ALLOWED. Không có phiên bản nào thì dấu không gắn được vào đâu.
func downgradeNotAllowed() error {
	return rpcerr.New(codes.InvalidArgument, contract.Domain, contract.ConfirmDowngradeNotAllowed, "Chỉ xác nhận hạ khi chọn một số phiên bản.")
}

// receivingGroups trả các nhóm lấy đích từ nhóm saved sau thay đổi, theo thứ tự ID. Đó là nơi một lần xác nhận hạ có hiệu
// lực: chính nhóm đang lưu và các nhóm bên dưới không tự đặt riêng, kể cả nhóm vừa mất giá trị riêng vì ổ khoá của chính lần
// lưu này. Số Máy của chúng là UpgradeImpact.machines mà người dùng được xem.
func (p policyPlan) receivingGroups(saved uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for _, id := range p.tree.sortedIDs() {
		if decision := p.versions[id]; decision.source == saved && decision.target != "" {
			out = append(out, id)
		}
	}
	return out
}

// holdReceivingGroups giữ các nhóm nhận đích tới hết giao dịch rồi đếm Máy hiện hành của chúng (06.21 mục 6.1 bước 4).
//
// Chuyển Máy và đăng ký giữ FOR KEY SHARE trên nhóm đích (lockLiveGroup), nên FOR UPDATE ở đây chờ lần đang dở xong, và Máy của
// nó được đếm. Lần tới sau thì chờ giao dịch này commit, rồi ghi group_changed_at không sớm hơn dấu, nên Máy đó không hạ.
// Câu đếm phải là câu riêng chạy sau câu khoá, để thấy các lần vừa commit.
//
// Tham số:
//   - tx:     giao dịch đang giữ khoá cây nhóm.
//   - groups: kết quả của receivingGroups.
//   - shown:  tổng số Máy người dùng đã thấy.
//
// Trả DOWNGRADE_COUNT_CHANGED khi tổng đã lớn hơn shown, hoặc lỗi database, gồm cả khi chờ khoá quá hạn của lockGroupTree.
// So tổng chứ không so số Máy đang chạy bản cao hơn: Máy vốn trong nhóm vừa lên bản cao chính là Máy cần hạ.
func holdReceivingGroups(ctx context.Context, tx *sql.Tx, groups []uuid.UUID, shown uint32) error {
	// ORDER BY giữ một thứ tự khoá cố định giữa các giao dịch.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM agent_group WHERE group_id = ANY($1::uuid[]) ORDER BY group_id FOR UPDATE`,
		uuidStrings(groups)); err != nil {
		return fmt.Errorf("khoá các nhóm nhận đích: %w", err)
	}
	var machines uint32
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM agent WHERE group_id = ANY($1::uuid[]) AND lifecycle IN ('active', 'lost')`,
		uuidStrings(groups)).Scan(&machines); err != nil {
		return fmt.Errorf("đếm Máy của các nhóm nhận đích: %w", err)
	}
	if machines > shown {
		return groupRefused(contract.DowngradeCountChanged, "Nhóm vừa có thêm Máy, xem lại trước khi hạ.")
	}
	return nil
}

// stampDowngrade ghi dấu xác nhận hạ cho từng nhóm trong groups. Gọi sau khi writeVersions đã ghi đích và decided_at mới.
//
// Giá trị của mỗi nhóm là số lớn nhất trong giờ hiện tại, decided_at của nó, và dấu cũ của nó + 1 ms (06.21 mục 4.1): dấu mới
// không được trông cũ hơn quyết định đích đang có hay dấu trước, kể cả khi đồng hồ PostgreSQL vừa lùi, vì Agent bỏ qua dấu
// như vậy. Đồng hồ sai thì dấu nằm ở tương lai và chưa được gửi (agentVersionJoin): sai về phía không hạ.
//
// Trả lỗi database hoặc lỗi mã hoá; bên gọi rollback.
func stampDowngrade(ctx context.Context, tx *sql.Tx, groups []uuid.UUID) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT group_id, decided_at, downgrade_confirmed_at, statement_timestamp()
		FROM agent_group_version_target WHERE group_id = ANY($1::uuid[])`, uuidStrings(groups))
	if err != nil {
		return fmt.Errorf("đọc dòng đích của các nhóm nhận: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var (
		ids   []uuid.UUID
		marks []time.Time
		parts [][]byte
	)
	for rows.Next() {
		var id uuid.UUID
		var decided, old sql.NullTime
		var now time.Time
		if err := rows.Scan(&id, &decided, &old, &now); err != nil {
			return fmt.Errorf("đọc một dòng đích: %w", err)
		}
		// Cắt tới mili giây vì Agent so theo mili giây.
		mark := now.Truncate(time.Millisecond)
		if floor := decided.Time.Truncate(time.Millisecond); decided.Valid && mark.Before(floor) {
			mark = floor
		}
		if floor := old.Time.Truncate(time.Millisecond).Add(time.Millisecond); old.Valid && mark.Before(floor) {
			mark = floor
		}
		part, err := marshalFragment(&uplink.AgentVersionV1{DowngradeConfirmedAtUnixMs: mark.UnixMilli()})
		if err != nil {
			return err
		}
		ids, marks, parts = append(ids, id), append(marks, mark), append(parts, part)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("duyệt dòng đích: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_group_version_target AS t SET downgrade_confirmed_at = n.confirmed_at, downgrade_content = n.content
		FROM unnest($1::uuid[], $2::timestamptz[], $3::bytea[]) AS n(group_id, confirmed_at, content)
		WHERE t.group_id = n.group_id`, uuidStrings(ids), marks, parts); err != nil {
		return fmt.Errorf("ghi dấu xác nhận hạ: %w", err)
	}
	return nil
}
