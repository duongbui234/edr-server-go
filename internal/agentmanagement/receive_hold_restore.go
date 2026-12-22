package agentmanagement

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// RestoreResult là kết quả lệnh lập phạm vi chặn, lệnh CLI in ra để người vận
// hành kiểm trước khi mở dịch vụ.
type RestoreResult struct {
	Agents             int // Agent có bản ghi trong ít nhất một kho.
	Absent             int // Agent có trong kho nhưng không có trong bản sao: không lập khoảng theo epoch, cần đăng ký lại.
	Unreadable         int // Agent có bản ghi không đọc được: chặn mọi epoch từ 1 đến MaxInt64.
	Unattributed       int // Bản ghi không gắn được với Agent nào; báo vận hành, không chặn được.
	UndeterminedEpochs int // Epoch thêm ở trạng thái chưa xác định.
	RetiredEpochs      int // Epoch thêm ở trạng thái đã nghỉ.
	Holds              int // Khoảng chặn lập mới; khoảng đã có sẵn trong bản sao không đếm.
}

// recoveryLockKey là khoá advisory của PostgreSQL mà lệnh lập phạm vi và lệnh
// đối soát giữ trong mỗi giao dịch, để hai lần chạy (do hai người vận hành
// hay chạy lại khi lần trước chưa xong) không cùng ghi một Agent.
const recoveryLockKey = "edr-agent-management:receive-hold"

// holdRange là một khoảng chặn: luồng, epoch (nil là mọi epoch) và hai cận
// đóng.
type holdRange struct {
	stream uplink.Stream // Luồng bị chặn (telemetry, alert, scan…).
	epoch  []byte        // queue_epoch 16 byte; nil chặn mọi epoch (Agent không đọc được kho).
	first  int64         // Cận dưới, tính cả số này.
	last   int64         // Cận trên, tính cả số này.
}

// covers cho biết khoảng h có chứa trọn khoảng other không: cùng luồng, epoch
// của h là NULL hoặc bằng epoch của other, và hai cận bao other.
func (h holdRange) covers(other holdRange) bool {
	return h.stream == other.stream && (h.epoch == nil || bytes.Equal(h.epoch, other.epoch)) &&
		h.first <= other.first && h.last >= other.last
}

// holdDetail là một khoảng trong bằng chứng kiểm toán. QueueEpoch nil (JSON
// null) là khoảng chặn mọi epoch.
type holdDetail struct {
	Stream     int32   `json:"stream"`      // Giá trị enum Stream của luồng.
	QueueEpoch *string `json:"queue_epoch"` // Hex thường của epoch; nil (null) là mọi epoch.
	FirstSeq   int64   `json:"first_seq"`   // Cận dưới, tính cả số này.
	LastSeq    int64   `json:"last_seq"`    // Cận trên, tính cả số này.
}

// detail đổi khoảng sang dạng ghi vào audit_events.details.
func (h holdRange) detail() holdDetail {
	out := holdDetail{Stream: int32(h.stream), FirstSeq: h.first, LastSeq: h.last}
	if h.epoch != nil {
		epoch := hex.EncodeToString(h.epoch)
		out.QueueEpoch = &epoch
	}
	return out
}

// epochDetail là một epoch lệnh lập phạm vi đã thêm, trong bằng chứng kiểm toán.
type epochDetail struct {
	QueueEpoch string `json:"queue_epoch"` // Epoch dạng hex.
	State      string `json:"state"`       // "undetermined" hoặc "retired".
}

// restoreDetails là audit_events.details của một Agent sau lệnh lập phạm vi.
// Chỉ chứa Agent, luồng, epoch và số; không chứa nội dung sự kiện.
type restoreDetails struct {
	Holds  []holdDetail  `json:"holds,omitempty"`
	Epochs []epochDetail `json:"epochs,omitempty"`
}

// lockRecovery giữ khoá advisory recoveryLockKey tới hết giao dịch tx, để
// lệnh lập phạm vi và lệnh đối soát (kể cả hai lần chạy chen nhau) không
// cùng ghi một Agent.
//
// Tham số:
//   - ctx: hạn của lệnh.
//   - tx:  giao dịch vừa mở, trước mọi khoá hàng.
//
// Trả lỗi khi câu lệnh SQL lỗi.
func lockRecovery(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, recoveryLockKey); err != nil {
		return fmt.Errorf("khoá lệnh phục hồi: %w", err)
	}
	return nil
}

// recoveryAudit ghi bằng chứng kiểm toán của công cụ phục hồi trong giao
// dịch đang đổi phạm vi chặn, dùng chung cho ba hành động (lập phạm vi,
// thay khoảng NULL, đối soát) để mọi dòng cùng khuôn.
type recoveryAudit struct {
	recorder  *audit.Recorder // Ghi vào audit_events cùng giao dịch.
	requestID uuid.UUID       // Nối mọi bằng chứng của cùng một lần chạy lệnh.
	actor     string          // UID hiệu dụng của tiến trình CLI ("cli:1000").
}

// newRecoveryAudit tạo bộ ghi kiểm toán của một lần chạy lệnh phục hồi, với
// registry riêng: lệnh là tiến trình ngắn, không phục vụ /metrics.
//
// Tham số:
//   - log:   log vận hành của lệnh.
//   - actor: actor_id kiểm toán (RecoveryOptions.Actor).
func newRecoveryAudit(log *slog.Logger, actor string) recoveryAudit {
	return recoveryAudit{
		recorder:  audit.New(mtls.AgentManagement, log, prometheus.NewRegistry()),
		requestID: uuid.New(),
		actor:     actor,
	}
}

// write ghi một dòng kiểm toán receive_hold cho Agent trong tx.
//
// Tham số:
//   - ctx:     hạn của lệnh.
//   - tx:      giao dịch sẽ commit cùng thay đổi phạm vi chặn.
//   - action:  "receive_hold.restore", "receive_hold.replace" hoặc
//     "receive_hold.reconcile".
//   - agent:   Agent có tiến độ nhận bị đổi.
//   - now:     giờ quyết định của lần chạy.
//   - details: bằng chứng (khoảng, epoch); chỉ số, không có nội dung sự kiện.
//
// Trả lỗi khi mã hoá details hay ghi kiểm toán lỗi (phía gọi rollback).
func (a recoveryAudit) write(ctx context.Context, tx *sql.Tx, action string, agent uuid.UUID, now time.Time, details any) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return a.recorder.Write(ctx, tx, audit.Event{
		OccurredAt: now,            // Giờ quyết định của lần chạy.
		EventType:  "receive_hold", // Nhóm sự kiện phạm vi chặn sau khôi phục.
		ActorType:  "operator",     // Người vận hành chạy CLI, không phải Agent.
		ActorID:    a.actor,        // UID hiệu dụng của tiến trình CLI.
		Action:     action,         // Bước của 06.1 Q50 đã làm.
		ObjectType: "agent",        // Đối tượng là tiến độ nhận của Agent.
		ObjectID:   agent.String(), // Agent có phạm vi chặn bị đổi.
		Outcome:    "success",      // Chỉ ghi khi giao dịch sẽ commit.
		Details:    raw,            // Khoảng và epoch, không có nội dung sự kiện.
		RequestID:  a.requestID,    // Nối bằng chứng của cùng một lần chạy lệnh.
	})
}

// logger trả log của lệnh, mặc định slog.Default().
func (o RecoveryOptions) logger() *slog.Logger {
	if o.Log != nil {
		return o.Log
	}
	return slog.Default()
}

// RestoreReceiveHolds là bước 1 của 06.1 "Mất dữ liệu giữ chỗ sau khôi phục
// (Q50)": chạy sau khi restore PostgreSQL, khi Agent Gateway, Agent
// Management, Event Search và Detection engine còn dừng, bằng role phục hồi
// riêng agent_management_restore.
//
// Lệnh đọc ba kho bằng danh tính chỉ đọc (topic nguồn và DLQ đọc thẳng
// partition, ClickHouse bằng edr_restore), rồi trong một giao dịch:
//   - thêm vào agent_queue_epoch epoch kho có mà bản sao không có: epoch nhận
//     muộn nhất ở trạng thái chưa xác định, các epoch còn lại đã nghỉ;
//   - lập khoảng chặn cho epoch hiện hành và chưa xác định của từng luồng sự
//     kiện, từ mốc của epoch đó trong bản sao + 1 (1 khi bản sao không có mốc
//     của epoch này) tới số lớn nhất còn thấy trong ba kho;
//   - Agent có bản ghi không đọc được: chặn mọi epoch từ 1 tới MaxInt64;
//   - ghi kiểm toán cho mỗi Agent có thay đổi.
//
// Sau khi commit, lệnh đọc lại bảng chặn để kiểm mọi khoảng đã lập; chỉ khi
// kiểm xong người vận hành mới khởi động lại dịch vụ. Chạy lại lệnh không lập
// trùng khoảng đã có.
//
// Tham số:
//   - ctx:  huỷ thì dừng; giao dịch chưa commit được rollback.
//   - db:   pool PostgreSQL của database Agent Management, đăng nhập bằng
//     role agent_management_restore.
//   - opts: kho cần đọc và actor kiểm toán.
//
// Trả kết quả để in; lỗi khi một kho không đọc được (chưa ghi gì, không được
// mở dịch vụ), khi giao dịch hay kiểm toán lỗi (đã rollback), hoặc khi kiểm
// lại không thấy khoảng đã lập.
func RestoreReceiveHolds(ctx context.Context, db *sql.DB, opts RecoveryOptions) (RestoreResult, error) {
	log := opts.logger()
	if opts.Actor == "" {
		return RestoreResult{}, errors.New("thiếu actor kiểm toán của lệnh phục hồi")
	}
	summary, err := summarizeStores(ctx, opts)
	if err != nil {
		return RestoreResult{}, err
	}
	agents := summary.agents()
	result := RestoreResult{Agents: len(agents), Unattributed: summary.unattributed}
	if summary.unattributed > 0 {
		// Không biết Agent nên không chặn được; người vận hành xem kho bằng tay.
		log.WarnContext(ctx, "kho có bản ghi không gắn được với Agent", "records", summary.unattributed)
	}
	evidence := newRecoveryAudit(log, opts.Actor)
	now := time.Now().UTC()
	planned := map[uuid.UUID][]holdRange{}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return RestoreResult{}, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockRecovery(ctx, tx); err != nil {
		return RestoreResult{}, err
	}
	for _, agent := range agents {
		plan, err := restoreAgent(ctx, tx, agent, summary, now)
		if err != nil {
			return RestoreResult{}, fmt.Errorf("lập phạm vi chặn cho Agent %s: %w", agent, err)
		}
		if plan.absent {
			result.Absent++
			log.WarnContext(ctx, "kho có Agent không có trong bản sao", "agent_id", agent)
		}
		if summary.unreadable[agent] {
			result.Unreadable++
			log.WarnContext(ctx, "không đọc được kho cho Agent, chặn mọi epoch", "agent_id", agent)
		}
		result.Holds += len(plan.written)
		planned[agent] = plan.wanted
		details := restoreDetails{}
		for _, h := range plan.written {
			details.Holds = append(details.Holds, h.detail())
		}
		for _, e := range plan.epochs {
			details.Epochs = append(details.Epochs, e)
			if e.State == "undetermined" {
				result.UndeterminedEpochs++
			} else {
				result.RetiredEpochs++
			}
		}
		if len(details.Holds) == 0 && len(details.Epochs) == 0 {
			continue // Không thay đổi gì: không cần bằng chứng.
		}
		if err := evidence.write(ctx, tx, "receive_hold.restore", agent, now, details); err != nil {
			return RestoreResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return RestoreResult{}, fmt.Errorf("commit phạm vi chặn: %w", err)
	}
	if err := verifyHolds(ctx, db, planned); err != nil {
		return RestoreResult{}, err
	}
	log.InfoContext(ctx, "đã lập phạm vi chặn sau khôi phục", "agents", result.Agents, "holds", result.Holds,
		"absent", result.Absent, "unreadable", result.Unreadable, "unattributed", result.Unattributed,
		"undetermined_epochs", result.UndeterminedEpochs, "retired_epochs", result.RetiredEpochs)
	return result, nil
}

// agentRestorePlan là những gì lệnh lập phạm vi làm cho một Agent.
type agentRestorePlan struct {
	absent  bool          // Bản sao không có Agent.
	wanted  []holdRange   // Mọi khoảng phải có sau lệnh, kể cả khoảng đã có sẵn; dùng khi kiểm lại.
	written []holdRange   // Khoảng lập mới trong lần chạy này.
	epochs  []epochDetail // Epoch đã thêm.
}

// restoreAgent lập phạm vi chặn cho một Agent trong giao dịch tx, theo thứ
// tự khoá của 06.1: các hàng epoch của Agent, rồi mốc, rồi hàng chặn.
//
// Tham số:
//   - ctx:     hạn của các câu lệnh.
//   - tx:      giao dịch của lệnh, đã giữ khoá advisory.
//   - agent:   Agent có trong kho.
//   - summary: bản tóm tắt ba kho.
//   - now:     giờ chạy lệnh, làm retired_at của epoch thêm ở trạng thái đã nghỉ.
//
// Trả kế hoạch đã ghi; lỗi khi câu lệnh SQL lỗi.
func restoreAgent(ctx context.Context, tx *sql.Tx, agent uuid.UUID, summary *storeSummary, now time.Time) (agentRestorePlan, error) {
	var plan agentRestorePlan
	if summary.unreadable[agent] {
		// Không biết kho còn giữ số nào của Agent: chặn mọi epoch, mọi số.
		for _, stream := range eventStreams {
			plan.wanted = append(plan.wanted, holdRange{stream: stream, first: 1, last: math.MaxInt64})
		}
	}
	var present bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM agent WHERE agent_id = $1)`, agent).Scan(&present); err != nil {
		return plan, fmt.Errorf("đọc Agent: %w", err)
	}
	plan.absent = !present
	if present {
		if err := restoreEpochs(ctx, tx, agent, summary, now, time.Time{}, &plan); err != nil {
			return plan, err
		}
	}
	existing, err := lockHolds(ctx, tx, agent)
	if err != nil {
		return plan, err
	}
	for _, want := range plan.wanted {
		covered := func(h holdRange) bool { return h.covers(want) }
		if slices.ContainsFunc(existing, covered) || slices.ContainsFunc(plan.written, covered) {
			// Bản sao đã có khoảng này (chạy lại lệnh, hay sao lưu khi đang
			// chặn), hoặc khoảng NULL vừa ghi đã bao nó: không ghi hàng thừa,
			// vì mỗi hàng tính vào trần MaxUplinkHolds của lượt đọc.
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_receive_hold (agent_id, stream, queue_epoch, first_seq, last_seq)
			VALUES ($1, $2, $3, $4, $5)`, agent, int32(want.stream), want.epoch, want.first, want.last); err != nil {
			return plan, fmt.Errorf("ghi khoảng chặn: %w", err)
		}
		plan.written = append(plan.written, want)
	}
	return plan, nil
}

// restoreEpochs thêm epoch kho có mà bản sao không có, rồi tính khoảng chặn
// cho epoch hiện hành và chưa xác định của Agent có trong bản sao.
//
// Tham số: như restoreAgent, thêm:
//   - since: giờ lập khoảng NULL khi lệnh đối soát thay khoảng đó (zero khi
//     lập phạm vi). Từ lúc đó mọi lô sự kiện của Agent bị chặn, nên mốc chỉ
//     dời được bằng Hello (khoảng loại 3, "mốc server lùi"); cận dưới lùi về
//     số đầu của các khoảng loại 3 ghi từ since, để khoảng tính ra bằng khoảng
//     lệnh lập phạm vi đã tính nếu lúc đó đọc được kho.
//   - plan:  nhận khoảng cần có và epoch đã thêm.
//
// Trả lỗi khi câu lệnh SQL lỗi.
func restoreEpochs(ctx context.Context, tx *sql.Tx, agent uuid.UUID, summary *storeSummary, now, since time.Time, plan *agentRestorePlan) error {
	// Khoá các hàng epoch trước mốc, như mọi giao dịch tiến độ (06.1).
	states, err := lockEpochStates(ctx, tx, agent)
	if err != nil {
		return err
	}
	// Epoch kho có mà bản sao không có, muộn nhất trước; cùng giờ nhận thì
	// so byte epoch để mọi lần chạy chọn như nhau.
	var unknown []storeEpoch
	for key := range summary.epochs {
		if _, known := states[key.epoch]; key.agent == agent && !known {
			unknown = append(unknown, key)
		}
	}
	slices.SortFunc(unknown, func(a, b storeEpoch) int {
		if c := summary.epochs[b].lastReceived - summary.epochs[a].lastReceived; c != 0 {
			if c > 0 {
				return 1
			}
			return -1
		}
		return bytes.Compare(b.epoch[:], a.epoch[:])
	})
	for i, key := range unknown {
		state, retiredAt, name := epochUndetermined, sql.NullTime{}, "undetermined"
		if i > 0 {
			// Chỉ epoch nhận muộn nhất có thể là hàng đợi hiện tại của Agent;
			// epoch trung gian nghỉ ngay để ảnh đĩa cũ không giành quyền.
			state, retiredAt, name = epochRetired, sql.NullTime{Time: now, Valid: true}, "retired"
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_queue_epoch (agent_id, queue_epoch, state, first_seen_at, retired_at)
			VALUES ($1, $2, $3, $4, $5)`,
			agent, key.epoch[:], state, time.UnixMilli(summary.epochs[key].firstReceived).UTC(), retiredAt); err != nil {
			return fmt.Errorf("thêm epoch: %w", err)
		}
		states[key.epoch] = state
		plan.epochs = append(plan.epochs, epochDetail{QueueEpoch: key.epoch.hex(), State: name})
	}
	cursors, err := readReceiveCursors(ctx, tx, agent, false)
	if err != nil {
		return err
	}
	// Khoảng chặn theo thứ tự epoch rồi luồng, để bằng chứng ổn định.
	epochs := make([]queueEpoch, 0, len(states))
	for epoch := range states {
		epochs = append(epochs, epoch)
	}
	slices.SortFunc(epochs, func(a, b queueEpoch) int { return bytes.Compare(a[:], b[:]) })
	for _, epoch := range epochs {
		seen := summary.epochs[storeEpoch{agent: agent, epoch: epoch}]
		if seen == nil || (states[epoch] != epochCurrent && states[epoch] != epochUndetermined) {
			// Kho không có epoch này, hoặc epoch đã nghỉ: OpenSession từ chối
			// nên số của nó không thể được giữ chỗ lại.
			continue
		}
		for _, stream := range eventStreams {
			from := int64(1)
			if cursor, ok := cursors[stream]; ok && bytes.Equal(cursor.epoch, epoch[:]) {
				// Số tới mốc đã xác nhận trước khi sao lưu, không thể bị giữ
				// chỗ lại.
				from = cursor.acked + 1
				if !since.IsZero() {
					behind, err := serverBehindSince(ctx, tx, agent, stream, epoch, since)
					if err != nil {
						return err
					}
					if behind.Valid {
						from = min(from, behind.Int64)
					}
				}
			}
			if to := seen.maxSeq[stream]; to >= from {
				plan.wanted = append(plan.wanted, holdRange{stream: stream, epoch: bytes.Clone(epoch[:]), first: from, last: to})
			}
		}
	}
	return nil
}

// serverBehindSince trả số đầu nhỏ nhất của các khoảng loại 3 ("mốc server
// lùi", 06.1) Hello ghi cho luồng và epoch từ since: phần mốc đã dời lên mà
// không qua giữ chỗ trong lúc Agent bị chặn.
//
// Tham số:
//   - ctx:    hạn của lệnh.
//   - tx:     giao dịch đã khoá epoch của Agent.
//   - agent:  Agent cần đọc.
//   - stream: luồng sự kiện.
//   - epoch:  hàng đợi của mốc.
//   - since:  giờ lập khoảng NULL, theo đồng hồ PostgreSQL như recorded_at.
//
// Trả số đầu (Valid false khi không có khoảng nào); lỗi khi câu lệnh SQL lỗi.
func serverBehindSince(ctx context.Context, tx *sql.Tx, agent uuid.UUID, stream uplink.Stream, epoch queueEpoch, since time.Time) (sql.NullInt64, error) {
	var first sql.NullInt64
	err := tx.QueryRowContext(ctx, `
		SELECT min(first_seq) FROM agent_receive_gap
		WHERE agent_id = $1 AND stream = $2 AND queue_epoch = $3 AND kind = $4 AND recorded_at >= $5`,
		agent, int32(stream), epoch[:], int16(gapServerBehind), since).Scan(&first)
	if err != nil {
		return first, fmt.Errorf("đọc khoảng mốc server lùi: %w", err)
	}
	return first, nil
}

// storedHold là một hàng agent_receive_hold đọc dưới khoá.
type storedHold struct {
	id        int64     // hold_id, định danh khi tách hay xoá.
	createdAt time.Time // Giờ lập; phần còn lại khi tách giữ giờ này.
	holdRange
}

// lockHolds khoá các hàng chặn của Agent theo hold_id, bước cuối của thứ tự
// khoá 06.1, và trả chúng dạng khoảng (bỏ hold_id và giờ lập).
//
// Tham số:
//   - ctx:   hạn của lệnh.
//   - tx:    giao dịch đã khoá epoch và đọc mốc của Agent.
//   - agent: Agent cần khoá.
//
// Trả các khoảng theo hold_id; lỗi khi câu lệnh SQL lỗi.
func lockHolds(ctx context.Context, tx *sql.Tx, agent uuid.UUID) ([]holdRange, error) {
	stored, err := lockStoredHolds(ctx, tx, agent)
	if err != nil {
		return nil, err
	}
	out := make([]holdRange, len(stored))
	for i, h := range stored {
		out[i] = h.holdRange
	}
	return out, nil
}

// lockStoredHolds khoá và đọc mọi hàng chặn của Agent theo hold_id (bước cuối
// của thứ tự khoá 06.1), kèm hold_id và giờ lập để lệnh đối soát tách hay xoá
// đúng hàng.
//
// Tham số:
//   - ctx:   hạn của lệnh.
//   - tx:    giao dịch đã khoá epoch và đọc mốc của Agent.
//   - agent: Agent cần khoá.
//
// Trả các hàng theo hold_id; lỗi khi câu lệnh SQL lỗi.
func lockStoredHolds(ctx context.Context, tx *sql.Tx, agent uuid.UUID) ([]storedHold, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT hold_id, created_at, stream, queue_epoch, first_seq, last_seq FROM agent_receive_hold
		WHERE agent_id = $1 ORDER BY hold_id FOR UPDATE`, agent)
	if err != nil {
		return nil, fmt.Errorf("khoá khoảng chặn: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []storedHold
	for rows.Next() {
		var h storedHold
		var stream int16
		if err := rows.Scan(&h.id, &h.createdAt, &stream, &h.epoch, &h.first, &h.last); err != nil {
			return nil, fmt.Errorf("đọc khoảng chặn: %w", err)
		}
		h.stream = uplink.Stream(stream)
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc khoảng chặn: %w", err)
	}
	return out, nil
}

// verifyHolds đọc lại bảng chặn sau commit và kiểm mỗi khoảng đã lập vẫn
// nằm trọn trong một hàng chặn (06.1 Q50 bước 1: "kiểm lại rồi mới khởi động
// dịch vụ").
//
// Tham số:
//   - ctx:     hạn của lệnh.
//   - db:      pool của lệnh (agent_management_restore), đọc sau commit.
//   - planned: mọi khoảng phải có sau lệnh, theo Agent (agentRestorePlan.wanted).
//
// Trả nil khi mọi khoảng đã lập nằm trọn trong một hàng chặn; lỗi nêu Agent
// và luồng khi thiếu khoảng, hoặc khi đọc lỗi.
func verifyHolds(ctx context.Context, db *sql.DB, planned map[uuid.UUID][]holdRange) error {
	for agent, wanted := range planned {
		if len(wanted) == 0 {
			continue
		}
		rows, err := db.QueryContext(ctx, `
			SELECT stream, queue_epoch, first_seq, last_seq FROM agent_receive_hold WHERE agent_id = $1`, agent)
		if err != nil {
			return fmt.Errorf("kiểm lại khoảng chặn: %w", err)
		}
		var stored []holdRange
		for rows.Next() {
			var h holdRange
			var stream int16
			if err := rows.Scan(&stream, &h.epoch, &h.first, &h.last); err != nil {
				_ = rows.Close()
				return fmt.Errorf("kiểm lại khoảng chặn: %w", err)
			}
			h.stream = uplink.Stream(stream)
			stored = append(stored, h)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return fmt.Errorf("kiểm lại khoảng chặn: %w", err)
		}
		for _, want := range wanted {
			if !slices.ContainsFunc(stored, func(h holdRange) bool { return h.covers(want) }) {
				return fmt.Errorf("kiểm lại: thiếu khoảng chặn của Agent %s luồng %d từ %d tới %d", agent, want.stream, want.first, want.last)
			}
		}
	}
	return nil
}
