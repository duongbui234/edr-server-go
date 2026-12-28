package alertmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// ErrAlertNotFound báo cảnh báo không có, đã xoá theo hạn, hoặc ngoài phạm vi
// của người xem. Ba trường hợp không phân biệt được từ bên ngoài.
var ErrAlertNotFound = errors.New("không tìm thấy cảnh báo")

// ErrQueryTimeout báo PostgreSQL đã huỷ câu đọc vì quá contract.QueryTimeout.
var ErrQueryTimeout = errors.New("câu đọc cảnh báo quá hạn")

// Scope là phần dữ liệu người gọi được xem, do Identity & Access cấp (06.19 mục
// 6.1). Giá trị zero không thấy gì.
type Scope struct {
	All    bool        // true: thấy mọi cảnh báo, kể cả cảnh báo không gắn Máy nào.
	Groups []uuid.UUID // Khi All là false: thấy cảnh báo có ít nhất một bản cài thuộc các nhóm này.
}

// args trả hai tham số $1 và $2 mà inScope dùng. Mảng nhóm luôn khác nil: nil
// thành NULL ở PostgreSQL, và phép so với NULL không trả lời đúng hay sai.
func (s Scope) args() []any { return []any{s.All, append([]uuid.UUID{}, s.Groups...)} }

// inScope là điều kiện "dòng m của alert_agent thuộc phạm vi người xem". Mọi câu
// đọc ghép đúng chuỗi này, kể cả cho người có toàn bộ nhóm, nên không có nhánh nào
// để quên. Dòng thiếu nhóm (bản tin khuôn cũ) cho NULL, tức không khớp.
const inScope = `($1::boolean OR m.group_id = ANY ($2::uuid[]))`

// ownedAlert là điều kiện "cảnh báo a thuộc phạm vi người xem": quyền đổi trạng thái của
// nó. Vế $1 đứng ngoài EXISTS vì cảnh báo không gắn bản cài nào vẫn phải hiện với người có
// toàn bộ nhóm.
const ownedAlert = `($1::boolean OR EXISTS (
	SELECT 1 FROM alert_agent AS m WHERE m.alert_id = a.alert_id AND ` + inScope + `))`

// globalAlert là điều kiện "cảnh báo a là cảnh báo hệ thống mà mọi tài khoản xem được":
// cảnh báo tình trạng phát hiện (06.16 mục 8.3) và hai cảnh báo về kết nối SIEM (06.22
// mục 8), liệt kê ở alertcontract.GlobalRuleIDs (06.19 mục 6.1). Phép NOT EXISTS giữ ngoại
// lệ đúng với lý do của nó: chỉ cảnh báo không mang dữ liệu của Máy nào mới hiện cho người
// bị giới hạn nhóm. Danh sách là hằng trong mã, nên ghép thẳng vào câu truy vấn được.
var globalAlert = `(a.source = 'system' AND a.rule_id IN ('` + strings.Join(alertcontract.GlobalRuleIDs(), `', '`) + `')
	AND NOT EXISTS (SELECT 1 FROM alert_agent AS m WHERE m.alert_id = a.alert_id))`

// visibleAlert là điều kiện "người xem được thấy cảnh báo a": thuộc phạm vi của họ, hoặc
// là cảnh báo toàn cục, để người trực bị giới hạn nhóm vẫn biết luật đang lỗi hay chậm và
// cảnh báo không tới SIEM. Mọi vai trò xem được cảnh báo cũng xem được luật (rules.read) và
// trang Tích hợp, nên không xét quyền riêng.
var visibleAlert = `(` + ownedAlert + ` OR ` + globalAlert + `)`

// alertColumns là các cột của Alert, đúng thứ tự mà scanAlert đọc.
const alertColumns = `a.alert_id, a.source, a.rule_id, a.rule_version, a.title, to_json(a.attack), a.severity_id, a.risk_score,
	to_json(a.entity_fields), a.entity_value, a.event_count, a.partial, a.first_seen_at, a.last_seen_at, a.last_received_at,
	a.status, a.status_seq, a.event_count - a.events_at_close,
	-- DISTINCT vì một bản cài đổi nhóm giữa cửa sổ, hoặc có cả bản tin khuôn cũ, thì có hai dòng.
	(SELECT count(DISTINCT m.agent_id) FROM alert_agent AS m WHERE m.alert_id = a.alert_id AND ` + inScope + `),
	coalesce((SELECT m.hostname FROM alert_agent AS m WHERE m.alert_id = a.alert_id AND ` + inScope + `
		ORDER BY m.last_seen_at DESC, m.agent_id LIMIT 1), ''),
	-- Chỉ cảnh báo hệ thống gộp theo tài khoản: đối tượng user.name của nó chính là
	-- tài khoản đó. Luật khác có thể gộp nhiều tên vào một cảnh báo.
	CASE WHEN a.source = 'system' AND a.entity_fields = '{user.uid}' THEN
		coalesce((SELECT o.value FROM alert_observable AS o WHERE o.alert_id = a.alert_id AND o.name = 'user.name'
			ORDER BY o.value LIMIT 1), '')
	ELSE '' END,
	-- Đúng điều kiện của bộ lọc và phép đếm "còn tiếp diễn", để cờ, danh sách và con số không lệch nhau.
	(` + stillActive + `)`

// Alert là một dòng danh sách, cũng là phần đầu của hồ sơ. Số lần là của cả cảnh
// báo; AgentCount và LatestHostname chỉ tính phần trong phạm vi người xem.
type Alert struct {
	ID               alertcontract.AlertID // Khoá của tuyến chi tiết.
	Source           string                // Nơi phát hiện, giá trị cột alert.source.
	RuleID           uuid.UUID             // Luật, hoặc luật hệ thống (06.19 mục 3.2).
	RuleVersion      uint32                // Phiên bản cao nhất đã góp vào.
	Title            string                // Tên luật.
	Attacks          []string              // Mã MITRE ATT&CK.
	Severity         uint32                // 2 tới 5 theo OCSF.
	RiskScore        uint32                // 0 tới 100.
	EntityFields     []string              // Trường dùng để gộp.
	EntityValue      string                // Giá trị của các trường đó.
	EventCount       uint64                // Số lần xuất hiện.
	Partial          bool                  // true: số lần thật có thể lớn hơn.
	FirstSeen        time.Time             // Giờ phát sinh sớm nhất, theo đồng hồ của Máy.
	LastSeen         time.Time             // Giờ phát sinh muộn nhất, theo đồng hồ của Máy.
	LastReceived     time.Time             // Giờ nhận bản tin gần nhất, theo đồng hồ PostgreSQL. Khoá sắp xếp.
	Status           string                // Giá trị cột alert.status.
	StatusSeq        int64                 // Tăng mỗi lần đổi trạng thái.
	EventsAfterClose *uint64               // Số lần thêm sau khi đóng, nil khi đang mở.
	AgentCount       uint32                // Số bản cài khác nhau trong phạm vi.
	LatestHostname   string                // Tên Máy thấy gần nhất trong phạm vi, rỗng khi không có hoặc chưa biết.
	AccountName      string                // Tên đăng nhập khi thực thể là một tài khoản, rỗng khi không phải hoặc chưa biết.
	StillActive      bool                  // true: đã xử lý mà còn bản tin mới, kể cả khi số lần không tăng (06.19 mục 5.3).
}

// Detail là hồ sơ đầy đủ của một cảnh báo.
type Detail struct {
	Alert
	Description  string                     // Mô tả luật cho người xử lý.
	IoC          *alertcontract.Indicator   // Chỉ dấu đã khớp; nil với cảnh báo không phải của IoC.
	Agents       []alertcontract.Agent      // Mỗi bản cài trong phạm vi một dòng, thấy gần nhất trước, tối đa contract.MaxAgents.
	OutsideScope bool                       // true: còn bản cài mà người xem không có quyền.
	Events       []alertcontract.Evidence   // Sự kiện mẫu trong phạm vi, theo giờ phát sinh; kho giữ tối đa 50 cho một cảnh báo. Disposition 0: không có thông tin.
	Observables  []alertcontract.Observable // Đối tượng của cả cảnh báo.
	Pulses       []Pulse                    // Các bản tin gần nhất, mới trước, tối đa contract.MaxPulses.
	History      []StatusEntry              // Các lần đổi trạng thái, mới trước, tối đa contract.MaxHistory.
}

// Pulse là một bản tin đã cộng vào cảnh báo, để vẽ nhịp xuất hiện.
type Pulse struct {
	ReceivedAt time.Time // Giờ nhận, theo đồng hồ PostgreSQL.
	EventCount uint64    // Số sự kiện mới. 0: tấn công còn tiếp diễn nhưng cảnh báo đã chạm trần.
}

// Cursor là khoá sắp xếp của dòng cuối trang trước. Không mang bộ lọc hay phạm
// vi: hai thứ đó lấy lại từ yêu cầu ở mọi trang. Giá trị zero là trang đầu.
type Cursor struct {
	LastReceived time.Time             // last_received_at của dòng cuối trang trước; trang sau bắt đầu ngay sau mốc này.
	ID           alertcontract.AlertID // alert_id của dòng đó, để phân biệt các cảnh báo trùng giờ nhận mà không sót hay lặp.
}

// List đọc một trang cảnh báo trong phạm vi, mới nhận trước (06.19 mục 6.2).
//
// Tham số:
//   - ctx:    hạn và tín hiệu huỷ của lời gọi.
//   - scope:  phạm vi đã kiểm của người gọi.
//   - filter: bộ lọc đã kiểm, zero là không lọc.
//   - after:  dòng cuối của trang trước, zero cho trang đầu.
//   - limit:  số dòng của trang, từ 1.
//
// Trả các dòng và mốc của trang sau, mốc zero khi đã hết. Trả ErrQueryTimeout khi
// câu đọc quá hạn; lỗi khác là PostgreSQL không đọc được.
func (s *Store) List(ctx context.Context, scope Scope, filter Filter, after Cursor, limit int) ([]Alert, Cursor, error) {
	where, args := filter.where(scope)
	if after != (Cursor{}) {
		args = append(args, after.LastReceived, after.ID[:])
		where += fmt.Sprintf(" AND (a.last_received_at, a.alert_id) < ($%d::timestamptz, $%d::bytea)", len(args)-1, len(args))
	}
	args = append(args, limit+1) // Đọc dư một dòng để biết còn trang sau.
	// #nosec G202 -- chỉ ghép hằng của gói này và số thứ tự tham số, không ghép giá trị nào.
	query := "SELECT " + alertColumns + " FROM alert AS a WHERE " + where +
		fmt.Sprintf(" ORDER BY a.last_received_at DESC, a.alert_id DESC LIMIT $%d", len(args))

	var alerts []Alert
	err := s.inSnapshot(ctx, func(tx *sql.Tx) error {
		return eachRow(ctx, tx, query, args, func(rows *sql.Rows) error {
			a, err := scanAlert(rows)
			alerts = append(alerts, a)
			return err
		})
	})
	if err != nil {
		return nil, Cursor{}, fmt.Errorf("đọc danh sách cảnh báo: %w", err)
	}
	if len(alerts) <= limit {
		return alerts, Cursor{}, nil
	}
	alerts = alerts[:limit]
	last := alerts[limit-1]
	return alerts, Cursor{LastReceived: last.LastReceived, ID: last.ID}, nil
}

// Get đọc hồ sơ một cảnh báo trong phạm vi (06.19 mục 6.4).
//
// Tham số:
//   - ctx:   hạn và tín hiệu huỷ của lời gọi.
//   - scope: phạm vi đã kiểm của người gọi. Giới hạn cả cảnh báo lẫn danh sách
//     Máy bên trong nó.
//   - id:    cảnh báo cần đọc.
//
// Trả ErrAlertNotFound khi không có hoặc ngoài phạm vi, ErrQueryTimeout khi một
// câu đọc quá hạn; lỗi khác là PostgreSQL không đọc được.
func (s *Store) Get(ctx context.Context, scope Scope, id alertcontract.AlertID) (Detail, error) {
	var d Detail
	args := append(scope.args(), id[:]) // $1, $2: phạm vi. $3: cảnh báo.
	err := s.inSnapshot(ctx, func(tx *sql.Tx) error {
		var err error
		// Câu đầu kiểm phạm vi. Không có dòng thì dừng, không đọc gì thêm.
		var (
			iocKind, iocValue sql.NullString // NULL cả hai với cảnh báo không phải của IoC.
			iocLists          textArray
		)
		d.Alert, err = scanAlert(tx.QueryRowContext(ctx,
			"SELECT "+alertColumns+", a.description, a.ioc_kind, a.ioc_value, to_json(coalesce(a.ioc_lists, '{}')) FROM alert AS a WHERE "+
				visibleAlert+" AND a.alert_id = $3", args...), &d.Description, &iocKind, &iocValue, &iocLists)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAlertNotFound
		}
		if err != nil {
			return fmt.Errorf("tóm tắt: %w", err)
		}
		if iocKind.Valid {
			d.IoC = &alertcontract.Indicator{Kind: iocKind.String, Value: iocValue.String, Lists: iocLists}
		}
		if err := eachRow(ctx, tx, `
			SELECT agent_id, group_id, hostname, last_seen_at FROM (
				-- Bản cài đổi nhóm giữa cửa sổ có hai dòng: giữ dòng thấy muộn nhất trong phạm vi.
				SELECT DISTINCT ON (m.agent_id) m.agent_id, m.group_id, m.hostname, m.last_seen_at
				FROM alert_agent AS m WHERE m.alert_id = $3 AND `+inScope+`
				ORDER BY m.agent_id, m.last_seen_at DESC, m.group_id NULLS LAST) AS latest
			ORDER BY last_seen_at DESC, agent_id LIMIT $4`, append(slices.Clone(args), contract.MaxAgents), func(rows *sql.Rows) error {
			var a alertcontract.Agent
			var group uuid.NullUUID // NULL: bản tin khuôn cũ không ghi nhóm.
			if err := rows.Scan(&a.ID, &group, &a.Hostname, &a.LastSeen); err != nil {
				return err
			}
			a.GroupID = group.UUID
			d.Agents = append(d.Agents, a)
			return nil
		}); err != nil {
			return fmt.Errorf("danh sách Máy: %w", err)
		}
		// Bản cài ngoài phạm vi là bản cài không có dòng nào thuộc phạm vi. coalesce
		// vì dòng thiếu nhóm cho NULL, mà bool_or bỏ qua NULL.
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM alert_agent AS m WHERE m.alert_id = $3
				GROUP BY m.agent_id HAVING NOT bool_or(coalesce(`+inScope+`, false)))`, args...).Scan(&d.OutsideScope); err != nil {
			return fmt.Errorf("đếm Máy ngoài phạm vi: %w", err)
		}
		if err := eachRow(ctx, tx, `
			SELECT m.event_id, m.agent_id, m.group_id, m.event_time, m.expires_at, coalesce(m.disposition_id, 0)
			FROM alert_event AS m WHERE m.alert_id = $3 AND `+inScope+`
			ORDER BY m.event_time, m.event_id`, args, func(rows *sql.Rows) error {
			var e alertcontract.Evidence
			var id []byte // 32 byte, ràng buộc của bảng.
			if err := rows.Scan(&id, &e.AgentID, &e.GroupID, &e.Time, &e.ExpiresAt, &e.Disposition); err != nil {
				return err
			}
			copy(e.EventID[:], id)
			d.Events = append(d.Events, e)
			return nil
		}); err != nil {
			return fmt.Errorf("sự kiện mẫu: %w", err)
		}
		if err := eachRow(ctx, tx, `
			SELECT name, type_id, value FROM alert_observable WHERE alert_id = $1 ORDER BY type_id, name, value`, []any{id[:]}, func(rows *sql.Rows) error {
			var o alertcontract.Observable
			if err := rows.Scan(&o.Name, &o.Type, &o.Value); err != nil {
				return err
			}
			d.Observables = append(d.Observables, o)
			return nil
		}); err != nil {
			return fmt.Errorf("đối tượng: %w", err)
		}
		if err := eachRow(ctx, tx, `
			SELECT received_at, event_count FROM alert_occurrence WHERE alert_id = $1
			ORDER BY received_at DESC, occurrence_id DESC LIMIT $2`, []any{id[:], contract.MaxPulses}, func(rows *sql.Rows) error {
			var p Pulse
			if err := rows.Scan(&p.ReceivedAt, &p.EventCount); err != nil {
				return err
			}
			d.Pulses = append(d.Pulses, p)
			return nil
		}); err != nil {
			return fmt.Errorf("nhịp xuất hiện: %w", err)
		}
		if err := eachRow(ctx, tx, `
			SELECT from_status, to_status, reason, changed_by_name, changed_at FROM alert_status_change
			WHERE alert_id = $1 ORDER BY status_seq DESC LIMIT $2`, []any{id[:], contract.MaxHistory}, func(rows *sql.Rows) error {
			var h StatusEntry
			if err := rows.Scan(&h.From, &h.To, &h.Reason, &h.ChangedBy, &h.ChangedAt); err != nil {
				return err
			}
			d.History = append(d.History, h)
			return nil
		}); err != nil {
			return fmt.Errorf("lịch sử trạng thái: %w", err)
		}
		return nil
	})
	if err != nil {
		return Detail{}, fmt.Errorf("đọc hồ sơ cảnh báo: %w", err)
	}
	return d, nil
}

// RecordMissing ghi một dòng kiểm toán khi người dùng mở cảnh báo không có hoặc
// ngoài phạm vi (06.19 mục 9.2). Người dò cảnh báo của nhóm khác để lại dấu ở đây.
//
// Tham số:
//   - ctx:     hạn của lần ghi.
//   - user:    User ID đã được Identity & Access xác nhận.
//   - ip:      IP của người dùng do API Gateway quan sát.
//   - request: ID yêu cầu, nối dòng này với log của các dịch vụ khác.
//   - id:      cảnh báo đã hỏi.
//
// Trả audit.ErrWrite khi không ghi được; bên gọi không được trả lời "không có".
func (s *Store) RecordMissing(ctx context.Context, user uuid.UUID, ip netip.Addr, request uuid.UUID, id alertcontract.AlertID) error {
	return s.recorder.Record(ctx, s.db, audit.Event{
		EventType:  "alert_read",            // Nhóm việc đọc cảnh báo.
		ActorType:  "user",                  // Người dùng Web Console.
		ActorID:    user.String(),           // Ai hỏi.
		ActorIP:    ip,                      // Từ đâu.
		Action:     "alert.read",            // Mở hồ sơ.
		ObjectType: "alert",                 // Đối tượng là một cảnh báo.
		ObjectID:   id.String(),             // Kể cả khi ID không có thật.
		Outcome:    "failure",               // Chỉ lần không thấy mới ghi.
		ReasonCode: contract.NotFoundReason, // Cùng mã cho mọi lý do không thấy.
		RequestID:  request,                 // Do API Gateway cấp.
	})
}

// inSnapshot chạy work trong một giao dịch chỉ đọc. Mọi câu của work thấy cùng
// một thời điểm của kho (REPEATABLE READ), nên hồ sơ không bị lệch giữa phần tóm
// tắt và danh sách Máy khi có bản tin tới giữa chừng. Mỗi câu bị PostgreSQL huỷ
// sau contract.QueryTimeout; khi đó trả lỗi bọc ErrQueryTimeout.
func (s *Store) inSnapshot(ctx context.Context, work func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return fmt.Errorf("mở giao dịch đọc: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Giao dịch chỉ đọc, không có gì để commit.
	// SET LOCAL chỉ có hiệu lực trong giao dịch này, nên không giới hạn nhầm lần
	// ghi của vòng đọc topic khi kết nối quay lại pool. SET không nhận tham số $1.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("SET LOCAL statement_timeout = %d", contract.QueryTimeout.Milliseconds())); err != nil {
		return fmt.Errorf("đặt hạn câu đọc: %w", err)
	}
	err = work(tx)
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "57014" { // query_canceled
		return fmt.Errorf("%w: %w", ErrQueryTimeout, err)
	}
	return err
}

// querier là thứ chạy được một câu đọc: giao dịch (*sql.Tx) hay kết nối riêng
// (*sql.Conn) của vòng giao email.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// eachRow chạy query trên q và gọi scan cho từng dòng. Dừng ở lỗi đầu tiên của
// scan hoặc của kết nối.
func eachRow(ctx context.Context, q querier, query string, args []any, scan func(*sql.Rows) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }() // rows.Err bên dưới đã báo mọi lỗi đọc.
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// scanAlert đọc một dòng có các cột alertColumns. extra là nơi nhận các cột đứng
// sau chúng, nếu câu đọc có thêm. Trả lỗi khi dòng không đúng kiểu.
func scanAlert(row interface{ Scan(dest ...any) error }, extra ...any) (Alert, error) {
	var a Alert
	var id []byte
	dest := []any{
		&id, &a.Source, &a.RuleID, &a.RuleVersion, &a.Title, (*textArray)(&a.Attacks), &a.Severity, &a.RiskScore,
		(*textArray)(&a.EntityFields), &a.EntityValue, &a.EventCount, &a.Partial, &a.FirstSeen, &a.LastSeen, &a.LastReceived,
		&a.Status, &a.StatusSeq, &a.EventsAfterClose, &a.AgentCount, &a.LatestHostname, &a.AccountName, &a.StillActive,
	}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return Alert{}, err
	}
	copy(a.ID[:], id) // Ràng buộc của bảng bảo đảm đúng 32 byte.
	return a, nil
}

// textArray đọc một cột text[] đã được câu SQL đổi bằng to_json. database/sql
// không tự đổi mảng PostgreSQL sang slice.
type textArray []string

// Scan nhận JSON từ driver, dạng chữ hoặc byte. Trả lỗi khi cột không phải mảng chữ.
func (a *textArray) Scan(src any) error {
	switch raw := src.(type) {
	case []byte:
		return json.Unmarshal(raw, (*[]string)(a))
	case string:
		return json.Unmarshal([]byte(raw), (*[]string)(a))
	default:
		return fmt.Errorf("mảng chữ từ PostgreSQL có kiểu %T", src)
	}
}
