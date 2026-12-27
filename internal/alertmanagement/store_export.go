package alertmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/netip"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// maxExportMachines là số Máy tối đa của một cảnh báo đi vào tệp xuất, lấy những
// Máy thấy gần nhất (06.19 mục 7). Cảnh báo lớn có hàng nghìn Máy, và 100 cảnh
// báo như vậy sẽ vượt cỡ tệp cho phép.
const maxExportMachines = 100

// Export đọc đủ hồ sơ để xuất các cảnh báo ids, theo đúng thứ tự của ids. Đây là
// bước đọc của luồng xuất (06.19 mục 7). Mọi câu đọc chung một ảnh chụp kho.
//
// Tham số:
//   - ctx:   hạn và tín hiệu huỷ của lời gọi.
//   - scope: phạm vi đã kiểm của người xuất. Giới hạn cả cảnh báo, tên Máy lẫn sự
//     kiện mẫu bên trong nó.
//   - ids:   cảnh báo đã chọn, không trùng.
//
// Trả ErrAlertNotFound khi có bất kỳ cảnh báo nào không có hoặc ngoài phạm vi: tệp
// thiếu vài cảnh báo mà không báo gì thì người nhận tưởng là đủ. Trả
// ErrQueryTimeout khi một câu đọc quá hạn; lỗi khác là PostgreSQL không đọc được.
func (s *Store) Export(ctx context.Context, scope Scope, ids []alertcontract.AlertID) ([]exportRecord, error) {
	keys := make([][]byte, len(ids)) // Driver gửi thành một mảng bytea.
	for i := range ids {
		keys[i] = ids[i][:]
	}
	args := append(scope.args(), keys) // $1, $2: phạm vi. $3: các cảnh báo.
	found := map[alertcontract.AlertID]*exportRecord{}
	err := s.inSnapshot(ctx, func(tx *sql.Tx) error {
		// Câu đầu kiểm phạm vi: chỉ cảnh báo người này xem được mới vào found, và
		// các câu sau chỉ ghép thêm vào đó.
		if err := eachRow(ctx, tx,
			// Chỉ dấu IoC là của cả cảnh báo, ai xem được cảnh báo cũng thấy nó ở trang chi tiết.
			"SELECT "+alertColumns+", a.created_at, a.status_changed_at, coalesce(a.ioc_value, '') FROM alert AS a WHERE "+visibleAlert+" AND a.alert_id = ANY ($3::bytea[])",
			args, func(rows *sql.Rows) error {
				var r exportRecord
				var changed sql.NullTime // NULL: chưa ai đổi trạng thái.
				var err error
				r.Alert, err = scanAlert(rows, &r.CreatedAt, &changed, &r.IoC) // IoC rỗng: không phải cảnh báo IoC.
				r.StatusChangedAt = changed.Time
				found[r.ID] = &r
				return err
			}); err != nil {
			return fmt.Errorf("tóm tắt: %w", err)
		}
		if len(found) != len(ids) {
			return ErrAlertNotFound
		}
		// Từ đây mọi alert_id trả về đều có trong found.
		var id []byte // 32 byte, ràng buộc của bảng.
		record := func() *exportRecord { return found[alertcontract.AlertID(id)] }
		if err := eachRow(ctx, tx, `
			SELECT alert_id, agent_id, group_id, hostname, last_seen_at FROM (
				SELECT *, row_number() OVER (PARTITION BY alert_id ORDER BY last_seen_at DESC, agent_id) AS position FROM (
					-- Bản cài đổi nhóm giữa cửa sổ có hai dòng: giữ dòng thấy muộn nhất trong phạm vi.
					SELECT DISTINCT ON (m.alert_id, m.agent_id) m.alert_id, m.agent_id, m.group_id, m.hostname, m.last_seen_at
					FROM alert_agent AS m WHERE m.alert_id = ANY ($3::bytea[]) AND `+inScope+`
					ORDER BY m.alert_id, m.agent_id, m.last_seen_at DESC, m.group_id NULLS LAST) AS latest) AS ranked
			WHERE position <= $4 ORDER BY alert_id, position`, append(scope.args(), keys, maxExportMachines),
			func(rows *sql.Rows) error {
				var a alertcontract.Agent
				var group uuid.NullUUID // NULL: bản tin khuôn cũ không ghi nhóm.
				if err := rows.Scan(&id, &a.ID, &group, &a.Hostname, &a.LastSeen); err != nil {
					return err
				}
				a.GroupID = group.UUID
				record().Agents = append(record().Agents, a)
				return nil
			}); err != nil {
			return fmt.Errorf("danh sách Máy: %w", err)
		}
		// Đối tượng là của cả cảnh báo, giống trang chi tiết.
		if err := eachRow(ctx, tx, `SELECT alert_id, name, type_id, value FROM alert_observable WHERE alert_id = ANY ($1::bytea[])`,
			[]any{keys}, func(rows *sql.Rows) error {
				var o alertcontract.Observable
				if err := rows.Scan(&id, &o.Name, &o.Type, &o.Value); err != nil {
					return err
				}
				record().Observables = append(record().Observables, o)
				return nil
			}); err != nil {
			return fmt.Errorf("đối tượng: %w", err)
		}
		if err := eachRow(ctx, tx, `
			SELECT DISTINCT ON (m.alert_id) m.alert_id, m.disposition_id FROM alert_event AS m
			WHERE m.alert_id = ANY ($3::bytea[]) AND m.disposition_id IS NOT NULL AND `+inScope+`
			ORDER BY m.alert_id, m.event_time DESC, m.event_id`, args, func(rows *sql.Rows) error {
			var disposition int
			if err := rows.Scan(&id, &disposition); err != nil {
				return err
			}
			record().Disposition = disposition
			return nil
		}); err != nil {
			return fmt.Errorf("kết quả xử lý tại máy: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc cảnh báo để xuất: %w", err)
	}
	records := make([]exportRecord, len(ids))
	for i, id := range ids {
		records[i] = *found[id]
	}
	return records, nil
}

// exportDetails là bằng chứng của một lần xuất trong dòng kiểm toán.
type exportDetails struct {
	Format   string   `json:"format"`    // cef hoặc stix.
	Count    int      `json:"count"`     // Số cảnh báo được yêu cầu.
	AlertIDs []string `json:"alert_ids"` // Cảnh báo nào, theo thứ tự yêu cầu.
}

// RecordExport ghi một dòng kiểm toán cho một lần xuất, kể cả khi bị từ chối
// (06.19 mục 9.2). Tệp xuất là dữ liệu rời khỏi hệ thống, nên ai lấy gì phải tra
// lại được.
//
// Tham số:
//   - ctx:     hạn của lần ghi.
//   - user:    User ID đã được Identity & Access xác nhận.
//   - ip:      IP của người dùng do API Gateway quan sát.
//   - request: ID yêu cầu.
//   - code:    mã lý do khi bị từ chối, rỗng khi xuất được.
//   - details: khuôn và danh sách cảnh báo; nil khi yêu cầu sai khuôn.
//
// Trả audit.ErrWrite khi không ghi được.
func (s *Store) RecordExport(ctx context.Context, user uuid.UUID, ip netip.Addr, request uuid.UUID, code string, details *exportDetails) error {
	event := audit.Event{
		EventType:  "alert_export", // Nhóm việc xuất cảnh báo.
		ActorType:  "user",         // Người dùng Web Console.
		ActorID:    user.String(),  // Ai xuất.
		ActorIP:    ip,             // Từ đâu.
		Action:     "alert.export", // Việc đã làm hoặc đã thử.
		ObjectType: "alert",        // Một dòng cho cả yêu cầu nên không có ObjectID.
		Outcome:    "success",      // Đổi lại bên dưới khi bị từ chối.
		ReasonCode: code,           // Vì sao bị từ chối.
		RequestID:  request,        // Do API Gateway cấp.
	}
	if code != "" {
		event.Outcome = "failure"
	}
	if details != nil {
		// Chỉ gồm chuỗi và số nên không thể mã hoá lỗi.
		event.Details, _ = json.Marshal(details)
	}
	return s.recorder.Record(ctx, s.db, event)
}
