package alertmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// transitions là các bước chuyển trạng thái được nhận (06.19 mục 5.1): khoá là
// trạng thái đang có. Không có đường về Mới, và Đã xử lý không đi thẳng sang Cảnh
// báo sai. Ràng buộc của bảng alert_status_change nêu cùng bảy cặp này.
var transitions = map[string][]string{
	contract.StatusNew:           {contract.StatusInProgress, contract.StatusResolved, contract.StatusFalsePositive},
	contract.StatusInProgress:    {contract.StatusResolved, contract.StatusFalsePositive},
	contract.StatusResolved:      {contract.StatusInProgress},
	contract.StatusFalsePositive: {contract.StatusInProgress},
}

// errRefused huỷ giao dịch đổi trạng thái khi có cảnh báo không đổi được, để cả
// yêu cầu không ghi gì. Không ra khỏi SetStatus.
var errRefused = errors.New("có cảnh báo không đổi được trạng thái")

// StatusTarget là một cảnh báo người dùng muốn đổi.
type StatusTarget struct {
	ID  alertcontract.AlertID // Cảnh báo cần đổi.
	Seq int64                 // status_seq người dùng đang nhìn thấy, để phát hiện hai người cùng sửa.
}

// StatusChange là một yêu cầu đổi trạng thái đã kiểm khuôn ở cổng gRPC.
type StatusChange struct {
	Targets []StatusTarget // 1 tới contract.MaxStatusBatch cảnh báo, không trùng ID.
	To      string         // Trạng thái mới, giá trị cột alert.status, khác "new".
	Reason  string         // Đã cắt khoảng trắng hai đầu; rỗng khi không ghi. Bắt buộc khi To là "false_positive".
	By      uuid.UUID      // User ID do Identity & Access xác nhận.
	ByName  string         // Tên đăng nhập lúc đổi, để lịch sử đọc được cả khi tài khoản đã xoá.
	IP      netip.Addr     // IP do API Gateway quan sát, ghi vào kiểm toán.
	Request uuid.UUID      // ID yêu cầu, nối các dòng kiểm toán của một lần bấm.
}

// StatusProblem là lý do một cảnh báo không đổi được.
type StatusProblem struct {
	ID     alertcontract.AlertID // Cảnh báo gặp vấn đề.
	Reason string                // contract.NotFoundReason, ViewOnlyReason, ChangedReason hoặc TransitionReason.
}

// StatusEntry là một lần đổi trạng thái đã ghi.
type StatusEntry struct {
	From      string    // Trạng thái cũ.
	To        string    // Trạng thái mới.
	Reason    string    // Lý do, có thể rỗng.
	ChangedBy string    // Tên đăng nhập lúc đổi.
	ChangedAt time.Time // Giờ đổi, theo đồng hồ PostgreSQL.
}

// SetStatus đổi trạng thái các cảnh báo trong một giao dịch: đổi hết hoặc không
// đổi cái nào (06.19 mục 5.2). Trạng thái, lịch sử và kiểm toán ghi cùng nhau.
//
// Tham số:
//   - ctx:    hạn và tín hiệu huỷ của lời gọi.
//   - scope:  phạm vi đã kiểm của người gọi. Cảnh báo ngoài phạm vi coi như không có.
//   - change: yêu cầu đã kiểm khuôn.
//
// Trả về một trong hai:
//   - alerts theo đúng thứ tự yêu cầu, giá trị sau khi đổi. Cảnh báo đang ở sẵn
//     trạng thái mới giữ nguyên và không có dòng lịch sử.
//   - problems khác rỗng: không ghi gì, ngoài một dòng kiểm toán thất bại.
//
// Trả audit.ErrWrite khi không ghi được kiểm toán của lần đổi; lỗi khác là
// PostgreSQL không ghi được. Cả hai đều không đổi gì.
func (s *Store) SetStatus(ctx context.Context, scope Scope, change StatusChange) ([]Alert, []StatusProblem, error) {
	ids := make([][]byte, len(change.Targets))
	for i, target := range change.Targets {
		ids[i] = target.ID[:]
	}
	args := append(scope.args(), ids) // $1, $2: phạm vi. $3: các cảnh báo.
	var alerts []Alert
	var problems []StatusProblem
	var matchesChanged int64 // Số dòng khớp quy tắc email đổi cờ đóng, để đánh thức vòng giao sau commit.
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		// (1) Khoá các dòng theo alert_id tăng dần, để hai yêu cầu chồng nhau không
		// khoá chéo. FOR NO KEY UPDATE vẫn cho giao dịch nhận bản tin thêm dòng ở các
		// bảng con. Đợi xong khoá thì PostgreSQL đọc lại bản mới nhất của dòng.
		type row struct {
			status string
			seq    int64
			owned  bool // false: người đổi chỉ được xem cảnh báo này.
		}
		current := map[alertcontract.AlertID]row{}
		if err := eachRow(ctx, tx, `
			SELECT a.alert_id, a.status, a.status_seq, `+ownedAlert+` FROM alert AS a
			WHERE `+visibleAlert+` AND a.alert_id = ANY ($3::bytea[])
			ORDER BY a.alert_id
			FOR NO KEY UPDATE OF a`, args, func(rows *sql.Rows) error {
			var id []byte
			var r row
			if err := rows.Scan(&id, &r.status, &r.seq, &r.owned); err != nil {
				return err
			}
			current[alertcontract.AlertID(id)] = r
			return nil
		}); err != nil {
			return fmt.Errorf("khoá cảnh báo: %w", err)
		}

		// Kiểm từng cảnh báo theo thứ tự của 06.19 mục 5.2. status_seq đứng trước
		// phép so trạng thái: hai người cùng bấm "Đang xử lý" thì người sau phải biết
		// việc đã có người nhận.
		var changed [][]byte // alert_id sẽ đổi.
		var seqs []int64     // status_seq mới, cùng thứ tự với changed.
		var from []string    // Trạng thái cũ, cùng thứ tự với changed.
		for _, target := range change.Targets {
			now, found := current[target.ID]
			switch {
			case !found:
				problems = append(problems, StatusProblem{ID: target.ID, Reason: contract.NotFoundReason})
			case !now.owned: // Xem được nhưng ngoài phạm vi: cảnh báo toàn cục (tình trạng, SIEM).
				problems = append(problems, StatusProblem{ID: target.ID, Reason: contract.ViewOnlyReason})
			case now.seq != target.Seq:
				problems = append(problems, StatusProblem{ID: target.ID, Reason: contract.ChangedReason})
			case now.status == change.To: // Đã ở trạng thái đó: bỏ qua, không phải lỗi.
			case !slices.Contains(transitions[now.status], change.To):
				problems = append(problems, StatusProblem{ID: target.ID, Reason: contract.TransitionReason})
			default:
				changed = append(changed, target.ID[:])
				seqs = append(seqs, now.seq+1) // Dòng đang bị khoá nên không ai khác tăng được.
				from = append(from, now.status)
			}
		}
		if len(problems) > 0 {
			return errRefused
		}

		if len(changed) > 0 {
			// (2) Đóng thì chép số lần và số bản tin lúc này, để biết cảnh báo còn tiếp
			// diễn (mục 5.3). Mở lại thì xoá hai số đó.
			if _, err := tx.ExecContext(ctx, `
				UPDATE alert SET
					status = $2, status_seq = status_seq + 1, status_changed_at = now(),
					events_at_close = CASE WHEN $2 IN ('resolved', 'false_positive') THEN event_count END,
					messages_at_close = CASE WHEN $2 IN ('resolved', 'false_positive') THEN message_count END
				WHERE alert_id = ANY ($1::bytea[])`, changed, change.To); err != nil {
				return fmt.Errorf("đổi trạng thái: %w", err)
			}
			// (3) Lịch sử. now() giống nhau trong một giao dịch nên trùng status_changed_at.
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO alert_status_change (alert_id, status_seq, from_status, to_status, reason, changed_by, changed_by_name, changed_at)
				SELECT c.alert_id, c.status_seq, c.from_status, $4, $5, $6, $7, now()
				FROM unnest($1::bytea[], $2::bigint[], $3::text[]) AS c(alert_id, status_seq, from_status)`,
				changed, seqs, from, change.To, change.Reason, change.By, change.ByName); err != nil {
				return fmt.Errorf("ghi lịch sử trạng thái: %w", err)
			}
			// Dòng khớp quy tắc email đổi cờ đóng theo (06.19 mục 19.3, Q36): email gom bỏ cảnh báo đã đóng; mở lại thì
			// bản tin kế tiếp được hỏi lại bên gửi (Đ33). Khoá alert trước email_match, cùng thứ tự với đường nhận.
			// -- name: set_closed
			closed := change.To == contract.StatusResolved || change.To == contract.StatusFalsePositive
			result, err := tx.ExecContext(ctx, `
				UPDATE email_match SET closed = $2, change_seq = change_seq + 1, dirty = true, reopened = NOT $2
				WHERE alert_id = ANY ($1::bytea[]) AND closed <> $2`, changed, closed)
			if err != nil {
				return fmt.Errorf("đổi cờ đóng của dòng khớp: %w", err)
			}
			if matchesChanged, err = result.RowsAffected(); err != nil {
				return fmt.Errorf("đổi cờ đóng của dòng khớp: %w", err)
			}
			// (4) Một dòng kiểm toán cho mỗi cảnh báo đã đổi. Lỗi thì huỷ cả giao dịch.
			for i, id := range changed {
				if err := s.auditChange(ctx, tx, change, alertcontract.AlertID(id), from[i], seqs[i]); err != nil {
					return err
				}
			}
		}

		// Đọc lại trong cùng giao dịch để trả đúng giá trị sẽ được commit.
		byID := map[alertcontract.AlertID]Alert{}
		if err := eachRow(ctx, tx, "SELECT "+alertColumns+" FROM alert AS a WHERE "+visibleAlert+" AND a.alert_id = ANY ($3::bytea[])",
			args, func(rows *sql.Rows) error {
				a, err := scanAlert(rows)
				byID[a.ID] = a
				return err
			}); err != nil {
			return fmt.Errorf("đọc lại cảnh báo: %w", err)
		}
		for _, target := range change.Targets {
			alerts = append(alerts, byID[target.ID])
		}
		return nil
	})
	if errors.Is(err, errRefused) {
		s.recordRefusal(ctx, change, problems) // Giao dịch trên đã huỷ nên ghi bằng giao dịch riêng.
		return nil, problems, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("đổi trạng thái cảnh báo: %w", err)
	}
	if matchesChanged > 0 {
		s.wakeDelivery()
	}
	return alerts, nil, nil
}

// auditChange ghi trong tx một dòng kiểm toán cho một cảnh báo đã đổi. Lý do người
// dùng gõ chỉ nằm ở lịch sử trạng thái, không chép vào đây (06.23 mục 4).
//
// Tham số: change là yêu cầu đang làm; id là cảnh báo đã đổi; from là trạng thái
// cũ; seq là status_seq sau khi đổi. Trả audit.ErrWrite khi không ghi được.
func (s *Store) auditChange(ctx context.Context, tx *sql.Tx, change StatusChange, id alertcontract.AlertID, from string, seq int64) error {
	details, err := json.Marshal(struct {
		From      string `json:"from"`       // Trạng thái trước.
		To        string `json:"to"`         // Trạng thái sau.
		StatusSeq int64  `json:"status_seq"` // Số thứ tự sau khi đổi, khớp với dòng lịch sử.
	}{From: from, To: change.To, StatusSeq: seq})
	if err != nil {
		return fmt.Errorf("dựng bằng chứng đổi trạng thái: %w", err)
	}
	return s.recorder.Write(ctx, tx, audit.Event{
		EventType:  "alert_status",     // Nhóm việc xử lý cảnh báo.
		ActorType:  "user",             // Người dùng Web Console.
		ActorID:    change.By.String(), // Ai đổi.
		ActorIP:    change.IP,          // Từ đâu.
		Action:     "alert.set_status", // Đổi trạng thái.
		ObjectType: "alert",            // Đối tượng là một cảnh báo.
		ObjectID:   id.String(),        // Cảnh báo nào.
		Outcome:    "success",          // Giao dịch lỗi thì dòng này cũng bị huỷ.
		Details:    details,            // Đổi từ gì sang gì.
		RequestID:  change.Request,     // Chung cho mọi cảnh báo của một lần bấm.
	})
}

// recordRefusal ghi một dòng kiểm toán cho yêu cầu đổi trạng thái không thành,
// kèm mã của từng cảnh báo. Người dò cảnh báo của nhóm khác để lại dấu ở đây.
// Không ghi được thì yêu cầu vẫn bị từ chối (06.23 mục 4): Recorder đã ghi log và
// số đo nên không trả lỗi.
func (s *Store) recordRefusal(ctx context.Context, change StatusChange, problems []StatusProblem) {
	codes := map[string]string{}
	for _, p := range problems {
		codes[p.ID.String()] = p.Reason
	}
	details, err := json.Marshal(codes)
	if err != nil { // Không xảy ra với map chuỗi; vẫn ghi dòng kiểm toán, chỉ thiếu chi tiết.
		details = nil
	}
	_ = s.RecordDenied(ctx, change.By, change.IP, change.Request, contract.NotUpdatedCode, details) // Đã báo qua log và số đo.
}

// RecordDenied ghi một dòng kiểm toán cho yêu cầu đổi trạng thái bị từ chối cả
// gói, bằng giao dịch riêng.
//
// Tham số:
//   - ctx:     hạn của lần ghi.
//   - user:    User ID đã được Identity & Access xác nhận.
//   - ip:      IP do API Gateway quan sát.
//   - request: ID yêu cầu.
//   - code:    mã lý do cố định phía server.
//   - details: bằng chứng JSON thêm, nil khi không có.
//
// Trả audit.ErrWrite khi không ghi được.
func (s *Store) RecordDenied(ctx context.Context, user uuid.UUID, ip netip.Addr, request uuid.UUID, code string, details json.RawMessage) error {
	return s.recorder.Record(ctx, s.db, audit.Event{
		EventType:  "alert_status",     // Nhóm việc xử lý cảnh báo.
		ActorType:  "user",             // Người dùng Web Console.
		ActorID:    user.String(),      // Ai thử.
		ActorIP:    ip,                 // Từ đâu.
		Action:     "alert.set_status", // Việc bị từ chối.
		ObjectType: "alert",            // Một dòng cho cả yêu cầu nên không có ObjectID.
		Outcome:    "failure",          // Không cảnh báo nào được đổi.
		ReasonCode: code,               // Vì sao.
		Details:    details,            // Cảnh báo nào, mã gì.
		RequestID:  request,            // Do API Gateway cấp.
	})
}
