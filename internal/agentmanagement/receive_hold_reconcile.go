package agentmanagement

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
)

// ReconcileResult là kết quả lệnh đối soát, lệnh CLI in ra cho người vận hành.
type ReconcileResult struct {
	Agents int // Agent có khoảng chặn đã xét.
	// Replaced: số khoảng NULL (Agent không đọc được kho lúc lập phạm vi) đã
	// thay bằng khoảng theo epoch vì kho nay đọc được cho Agent đó.
	Replaced int
	Released int // Số đã gỡ chặn.
	Pending  int // Hàng chỗ giữ đã dựng lại.
	Kept     int // Khoảng còn chặn sau lệnh (số hàng agent_receive_hold của các Agent đã xét).
	Failed   int // Agent có giao dịch lỗi: khoảng giữ nguyên, lệnh trả lỗi.
}

// reconcileMaxSpan là số số tối đa của một khoảng chặn theo epoch mà một lần
// đối soát xét từng số (cửa sổ của khoảng, evidenceWindow). Lệnh restore có
// thể lập khoảng rất dài (Agent telemetry dày, bản sao lưu cũ); mỗi lần chạy
// xét phần đầu dài tối đa chừng này số, phần sau giữ chặn tới lần chạy kế
// tiếp. Nhờ vậy bộ nhớ và thời gian của một lần chạy có trần, mà khoảng dài
// vẫn thu hẹp dần được khi đủ bằng chứng (06.1 Q50 bước 4).
const reconcileMaxSpan = 1 << 20

// evidenceWindow trả phần của khoảng h mà một lần đối soát xét: cả khoảng khi
// nó không dài quá reconcileMaxSpan số, ngược lại reconcileMaxSpan số đầu.
// Không tràn: khoảng dài hơn trần có h.first + reconcileMaxSpan − 1 < h.last.
func evidenceWindow(h holdRange) holdRange {
	if h.last-h.first >= reconcileMaxSpan {
		h.last = h.first + reconcileMaxSpan - 1
	}
	return h
}

// seqKey là một số gốc của một Agent: epoch, luồng và số.
type seqKey struct {
	agent  uuid.UUID     // Agent gửi số này.
	epoch  queueEpoch    // Hàng đợi của số.
	stream uplink.Stream // Luồng của số.
	seq    int64         // Số thứ tự trong luồng.
}

// holdKey là (Agent, epoch, luồng) của một khoảng chặn theo epoch.
type holdKey struct {
	agent  uuid.UUID     // Agent bị chặn.
	epoch  queueEpoch    // Hàng đợi bị chặn.
	stream uplink.Stream // Luồng bị chặn.
}

// seqCopy là một bản của một số gốc thấy ở một kho hoặc ở chỗ giữ trong bản
// sao: các trường phải khớp giữa mọi bản (06.1 Q50 bước 4).
type seqCopy struct {
	group       uuid.UUID // Nhóm lúc giữ chỗ lần đầu.
	hostname    string    // Tên Máy lúc giữ chỗ; "" là giá trị chưa biết đã ghi nhận.
	received    int64     // Giờ nhận đầu, mili giây UTC.
	fingerprint []byte    // SHA-256 của phần tử; nil khi bản không mang byte gốc (ClickHouse).
}

// same cho biết hai bản có cùng nhóm, tên Máy, giờ nhận và, khi cả hai có,
// cùng fingerprint.
func (c seqCopy) same(other seqCopy) bool {
	return c.group == other.group && c.hostname == other.hostname && c.received == other.received &&
		(c.fingerprint == nil || other.fingerprint == nil || bytes.Equal(c.fingerprint, other.fingerprint))
}

// reconcileEvidence là bằng chứng đọc từ ba kho cho các khoảng chặn theo epoch.
type reconcileEvidence struct {
	copies   map[seqKey][]seqCopy    // Bản của từng số đang chặn.
	broken   map[uuid.UUID]bool      // Agent có bản ghi không đọc được: không thu hẹp.
	complete map[uplink.Stream]bool  // Topic nguồn của luồng còn giữ từ offset 0.
	ranges   map[holdKey][]holdRange // Khoảng chặn theo epoch cần bằng chứng.
}

// add ghi bản c cho mọi số của khoảng [first, last] nằm trong một khoảng chặn
// của key.
func (e *reconcileEvidence) add(key holdKey, first, last int64, c func(seq int64) seqCopy) {
	for _, held := range e.ranges[key] {
		for seq := max(first, held.first); seq <= min(last, held.last); seq++ {
			k := seqKey{agent: key.agent, epoch: key.epoch, stream: key.stream, seq: seq}
			e.copies[k] = append(e.copies[k], c(seq))
		}
	}
}

// ReconcileReceiveHolds là bước 4–5 của 06.1 "Mất dữ liệu giữ chỗ sau khôi
// phục (Q50)": đối chiếu mọi bản của các số đang chặn rồi gỡ đúng phần đã
// xác minh. Chạy bằng role agent_management_restore, được phép khi dịch vụ
// đang phục vụ vì chỉ thu hẹp phạm vi.
//
// Với mỗi số trong khoảng chặn theo epoch, lệnh gom bản ở topic nguồn, DLQ,
// ClickHouse và chỗ giữ trong bản sao, kiểm nhóm, tên Máy, giờ nhận đầu và
// fingerprint. Mỗi Agent một giao dịch, theo thứ tự khoá của 06.1 (epoch,
// mốc, hàng chặn theo hold_id):
//   - epoch đã nghỉ: gỡ khi các bản khớp, hoặc khi không có bản nào và topic
//     nguồn đầy đủ (số chưa từng nhận);
//   - epoch hiện hành có mốc của luồng: số tới mốc gỡ như epoch đã nghỉ; số
//     sau mốc cần fingerprint, từ chỗ giữ có sẵn hoặc tính từ byte gốc của
//     envelope, rồi dựng lại chỗ giữ trước khi gỡ;
//   - epoch chưa xác định, epoch hiện hành chưa có mốc của luồng, bản mâu
//     thuẫn, thiếu byte gốc: giữ chặn.
//
// Trước đó, Agent có khoảng NULL (không đọc được kho lúc lập phạm vi) được
// đọc lại kho. Kho đọc được cho Agent thì khoảng NULL được thay bằng khoảng
// theo epoch tính như bước lập phạm vi (replaceUnboundedHolds), rồi khoảng
// mới được đối soát ngay trong cùng lần chạy; kho vẫn có bản hỏng thì giữ
// khoảng NULL (quyết định của người dùng 20/12/2026).
//
// Tham số:
//   - ctx:  huỷ thì dừng; giao dịch chưa commit được rollback.
//   - db:   pool PostgreSQL đăng nhập bằng agent_management_restore.
//   - opts: kho cần đọc và actor kiểm toán.
//
// Trả kết quả; lỗi khi một kho không đọc được (chưa đổi gì), hoặc khi giao
// dịch của một Agent lỗi (khoảng của Agent đó giữ nguyên, các Agent khác vẫn
// được xét; Failed đếm số Agent lỗi).
func ReconcileReceiveHolds(ctx context.Context, db *sql.DB, opts RecoveryOptions) (ReconcileResult, error) {
	log := opts.logger()
	if opts.Actor == "" {
		return ReconcileResult{}, errors.New("thiếu actor kiểm toán của lệnh phục hồi")
	}
	holds, err := readAllHolds(ctx, db, opts.Agents)
	if err != nil {
		return ReconcileResult{}, err
	}
	if len(holds) == 0 {
		return ReconcileResult{}, nil
	}
	evidenceAudit := newRecoveryAudit(log, opts.Actor)
	replaced, failures, err := replaceUnboundedHolds(ctx, db, opts, evidenceAudit, holds)
	if err != nil {
		return ReconcileResult{}, err
	}
	if replaced > 0 {
		// Đọc lại để bước đối soát thấy khoảng theo epoch vừa lập.
		if holds, err = readAllHolds(ctx, db, opts.Agents); err != nil {
			return ReconcileResult{Replaced: replaced}, err
		}
	}
	if len(holds) == 0 {
		return ReconcileResult{Replaced: replaced, Failed: len(failures)}, errors.Join(failures...)
	}
	evidence, err := collectEvidence(ctx, opts, holds)
	if err != nil {
		return ReconcileResult{}, err
	}
	agents := make([]uuid.UUID, 0, len(holds))
	for agent := range holds {
		agents = append(agents, agent)
	}
	slices.SortFunc(agents, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	result := ReconcileResult{Agents: len(agents), Replaced: replaced, Failed: len(failures)}
	for _, agent := range agents {
		outcome, err := reconcileAgent(ctx, db, evidenceAudit, agent, evidence)
		if err != nil {
			// Giao dịch đã rollback: khoảng của Agent giữ nguyên.
			result.Failed++
			result.Kept += len(holds[agent])
			failures = append(failures, fmt.Errorf("đối soát Agent %s: %w", agent, err))
			log.ErrorContext(ctx, "đối soát lỗi, giữ chặn", "agent_id", agent, "err", err)
			continue
		}
		result.Released += outcome.released
		result.Pending += outcome.pending
		result.Kept += outcome.kept
		if outcome.kept > 0 {
			log.WarnContext(ctx, "còn khoảng chặn sau đối soát", "agent_id", agent, "holds", outcome.kept)
		}
	}
	log.InfoContext(ctx, "đã đối soát phạm vi chặn", "agents", result.Agents, "replaced", result.Replaced, "released", result.Released,
		"pending", result.Pending, "kept", result.Kept, "failed", result.Failed)
	return result, errors.Join(failures...)
}

// replaceDetails là audit_events.details của một Agent khi lệnh đối soát
// thay khoảng NULL bằng khoảng theo epoch.
type replaceDetails struct {
	Replaced []holdDetail  `json:"replaced"`         // Khoảng NULL đã xoá.
	Holds    []holdDetail  `json:"holds,omitempty"`  // Khoảng theo epoch đã lập thay.
	Epochs   []epochDetail `json:"epochs,omitempty"` // Epoch kho có mà bản sao chưa có, đã thêm.
}

// replaceUnboundedHolds là bước đầu của lệnh đối soát cho Agent có khoảng
// NULL (quyết định của người dùng 20/12/2026; 06.1 Q50 "Cận chặn"): đọc lại
// ba kho; Agent nào nay đọc được thì thay khoảng NULL bằng khoảng theo epoch
// (replaceAgentUnboundedHolds). Agent vẫn có bản hỏng giữ nguyên khoảng NULL.
//
// Tham số:
//   - ctx, db:       như ReconcileReceiveHolds.
//   - opts:          cấu hình kho, actor và log.
//   - evidenceAudit: ghi kiểm toán, cùng request_id với cả lần chạy.
//   - holds:         khoảng chặn đọc không khoá (readAllHolds).
//
// Trả số khoảng NULL đã thay, lỗi của từng Agent có giao dịch lỗi (khoảng
// của Agent đó giữ nguyên), và lỗi khi một kho không đọc được (chưa đổi gì).
func replaceUnboundedHolds(ctx context.Context, db *sql.DB, opts RecoveryOptions, evidenceAudit recoveryAudit,
	holds map[uuid.UUID][]holdRange) (int, []error, error) {
	log := opts.logger()
	var agents []uuid.UUID
	for agent, ranges := range holds {
		if slices.ContainsFunc(ranges, func(h holdRange) bool { return h.epoch == nil }) {
			agents = append(agents, agent)
		}
	}
	if len(agents) == 0 {
		return 0, nil, nil
	}
	slices.SortFunc(agents, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	summary, err := summarizeStores(ctx, opts)
	if err != nil {
		return 0, nil, err
	}
	replaced := 0
	var failures []error
	for _, agent := range agents {
		if summary.unreadable[agent] {
			log.WarnContext(ctx, "kho vẫn có bản ghi không đọc được, giữ khoảng chặn mọi epoch", "agent_id", agent)
			continue
		}
		n, err := replaceAgentUnboundedHolds(ctx, db, evidenceAudit, agent, summary)
		if err != nil {
			failures = append(failures, fmt.Errorf("thay khoảng chặn mọi epoch của Agent %s: %w", agent, err))
			log.ErrorContext(ctx, "không thay được khoảng chặn mọi epoch, giữ chặn", "agent_id", agent, "err", err)
			continue
		}
		replaced += n
	}
	return replaced, failures, nil
}

// replaceAgentUnboundedHolds thay khoảng NULL của một Agent bằng khoảng theo
// epoch trong một giao dịch, theo thứ tự khoá của 06.1: khoá advisory, các
// hàng epoch (thêm epoch kho có mà bản sao chưa có, như bước lập phạm vi),
// mốc, rồi hàng chặn theo hold_id. Khoảng theo epoch tính như bước lập phạm
// vi (restoreEpochs với since là giờ lập khoảng NULL) và mang giờ lập đó,
// để số đo tuổi phạm vi chặn không bị đặt lại. Ghi kiểm toán
// "receive_hold.replace" trong cùng giao dịch.
//
// Tham số:
//   - ctx, db:       như ReconcileReceiveHolds.
//   - evidenceAudit: ghi kiểm toán, cùng request_id với cả lần chạy.
//   - agent:         Agent có khoảng NULL, kho đọc được cho Agent này.
//   - summary:       bản tóm tắt ba kho vừa đọc lại.
//
// Trả số khoảng NULL đã xoá (0 khi lần chạy khác đã thay trước); lỗi khi SQL
// hay kiểm toán lỗi (đã rollback, khoảng NULL giữ nguyên).
func replaceAgentUnboundedHolds(ctx context.Context, db *sql.DB, evidenceAudit recoveryAudit, agent uuid.UUID,
	summary *storeSummary) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockRecovery(ctx, tx); err != nil {
		return 0, err
	}
	// Giờ lập khoảng NULL, theo đồng hồ PostgreSQL. Đọc không khoá trước khi
	// khoá epoch: chỉ lệnh phục hồi tạo hay xoá hàng chặn và khoá advisory đã
	// xếp hàng các lệnh đó.
	var since sql.NullTime
	if err := tx.QueryRowContext(ctx, `
		SELECT min(created_at) FROM agent_receive_hold WHERE agent_id = $1 AND queue_epoch IS NULL`, agent).Scan(&since); err != nil {
		return 0, fmt.Errorf("đọc khoảng chặn mọi epoch: %w", err)
	}
	if !since.Valid {
		return 0, nil // Lần chạy khác đã thay.
	}
	now := time.Now().UTC()
	var plan agentRestorePlan
	var present bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM agent WHERE agent_id = $1)`, agent).Scan(&present); err != nil {
		return 0, fmt.Errorf("đọc Agent: %w", err)
	}
	if present {
		// Khoá epoch, thêm epoch kho có mà bản sao chưa có, đọc mốc và tính
		// khoảng như bước lập phạm vi.
		if err := restoreEpochs(ctx, tx, agent, summary, now, since.Time, &plan); err != nil {
			return 0, err
		}
	}
	stored, err := lockStoredHolds(ctx, tx, agent)
	if err != nil {
		return 0, err
	}
	details := replaceDetails{Epochs: plan.epochs}
	var kept []holdRange // Khoảng theo epoch đã có sẵn, giữ nguyên.
	for _, h := range stored {
		if h.epoch != nil {
			kept = append(kept, h.holdRange)
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM agent_receive_hold WHERE hold_id = $1`, h.id); err != nil {
			return 0, fmt.Errorf("xoá khoảng chặn mọi epoch: %w", err)
		}
		details.Replaced = append(details.Replaced, h.detail())
	}
	if len(details.Replaced) == 0 {
		return 0, nil
	}
	for _, want := range plan.wanted {
		if slices.ContainsFunc(kept, func(h holdRange) bool { return h.covers(want) }) {
			continue // Đã có khoảng theo epoch bao khoảng này.
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_receive_hold (agent_id, stream, queue_epoch, first_seq, last_seq, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)`, agent, int32(want.stream), want.epoch, want.first, want.last, since.Time); err != nil {
			return 0, fmt.Errorf("ghi khoảng chặn theo epoch: %w", err)
		}
		details.Holds = append(details.Holds, want.detail())
	}
	if err := evidenceAudit.write(ctx, tx, "receive_hold.replace", agent, now, details); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit thay khoảng chặn: %w", err)
	}
	return len(details.Replaced), nil
}

// readAllHolds đọc các khoảng chặn (không khoá) để biết cần bằng chứng gì.
// Giao dịch của từng Agent khoá và đọc lại trước khi đổi.
//
// Tham số:
//   - ctx, db: như ReconcileReceiveHolds.
//   - agents:  chỉ đọc khoảng của các Agent này; rỗng là mọi Agent.
//
// Trả map Agent → khoảng; lỗi khi đọc lỗi.
func readAllHolds(ctx context.Context, db *sql.DB, agents []uuid.UUID) (map[uuid.UUID][]holdRange, error) {
	only := make([]string, len(agents)) // Mảng chuỗi để driver gửi dạng text[] rồi ép sang uuid[].
	for i, agent := range agents {
		only[i] = agent.String()
	}
	rows, err := db.QueryContext(ctx, `
		SELECT agent_id, stream, queue_epoch, first_seq, last_seq FROM agent_receive_hold
		WHERE cardinality($1::uuid[]) = 0 OR agent_id = ANY ($1::uuid[])
		ORDER BY agent_id, hold_id`, only)
	if err != nil {
		return nil, fmt.Errorf("đọc khoảng chặn: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[uuid.UUID][]holdRange{}
	for rows.Next() {
		var agent uuid.UUID
		var h holdRange
		var stream int16
		if err := rows.Scan(&agent, &stream, &h.epoch, &h.first, &h.last); err != nil {
			return nil, fmt.Errorf("đọc khoảng chặn: %w", err)
		}
		h.stream = uplink.Stream(stream)
		out[agent] = append(out[agent], h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc khoảng chặn: %w", err)
	}
	return out, nil
}

// evidenceSQL đọc các bản trong ClickHouse của một khoảng chặn: nhóm, tên Máy
// và giờ nhận của từng số. Kho không giữ byte gốc nên không có fingerprint.
const evidenceSQL = `
SELECT toString(record_seq) AS seq, toString(group_id) AS group_id, hostname,
       toString(toUnixTimestamp64Milli(received_at)) AS received
FROM ` + eventstorecontract.Database + `.` + eventstorecontract.Table + `
WHERE agent_id = {agent:UUID} AND queue_epoch = {epoch:String} AND toUInt8(stream) = {stream:UInt8}
  AND record_seq BETWEEN {first:Int64} AND {last:Int64}
FORMAT JSONEachRow`

// collectEvidence đọc ba kho và gom bản của mọi số nằm trong cửa sổ của khoảng
// chặn theo epoch (06.1 Q50 bước 4; evidenceWindow). Khoảng NULL không cần
// bằng chứng vì không được thu hẹp.
//
// Tham số:
//   - ctx:   huỷ thì dừng đọc kho.
//   - opts:  cấu hình kho (Redpanda, ClickHouse) và log.
//   - holds: khoảng chặn đọc không khoá, theo Agent (readAllHolds).
//
// Trả bằng chứng: bản của từng số, Agent có bản hỏng, luồng có topic nguồn
// đầy đủ; lỗi khi Redpanda hay ClickHouse không đọc được (chưa đổi gì).
func collectEvidence(ctx context.Context, opts RecoveryOptions, holds map[uuid.UUID][]holdRange) (*reconcileEvidence, error) {
	evidence := &reconcileEvidence{
		copies: map[seqKey][]seqCopy{}, broken: map[uuid.UUID]bool{},
		complete: map[uplink.Stream]bool{}, ranges: map[holdKey][]holdRange{},
	}
	for agent, ranges := range holds {
		for _, h := range ranges {
			if h.epoch == nil {
				continue
			}
			key := holdKey{agent: agent, stream: h.stream}
			copy(key.epoch[:], h.epoch)
			// Chỉ cửa sổ của khoảng: truy vấn ClickHouse và map bản theo số có trần.
			evidence.ranges[key] = append(evidence.ranges[key], evidenceWindow(h))
		}
	}
	complete, err := scanBus(ctx, opts, recoveryTopics, func(_ string, env *busEnvelope, unreadable uuid.UUID) error {
		if unreadable != uuid.Nil {
			evidence.broken[unreadable] = true
			return nil
		}
		if env == nil {
			return nil
		}
		key := holdKey{agent: env.agent, epoch: env.epoch, stream: env.stream}
		if len(evidence.ranges[key]) == 0 {
			return nil
		}
		prints, ok := env.fingerprints()
		evidence.add(key, env.first, env.last, func(seq int64) seqCopy {
			c := seqCopy{group: env.group, hostname: env.hostname, received: env.received}
			if ok {
				c.fingerprint = prints[seq-env.first]
			}
			return c
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("không đọc được Redpanda: %w", err)
	}
	for _, stream := range eventStreams {
		// Topic nguồn của luồng: mọi bản ghi Gateway từng ghi của luồng đều
		// qua topic này trước khi tới DLQ hay ClickHouse.
		topic, _ := rawcontract.TopicFor(stream)
		evidence.complete[stream] = complete[topic]
	}
	for key, ranges := range evidence.ranges {
		for _, h := range ranges {
			params := map[string]string{
				"agent": key.agent.String(), "epoch": key.epoch.hex(), "stream": strconv.Itoa(int(key.stream)),
				"first": strconv.FormatInt(h.first, 10), "last": strconv.FormatInt(h.last, 10),
			}
			err := clickhouseRows(ctx, opts, evidenceSQL, params, func(row map[string]string) error {
				seq, seqErr := strconv.ParseInt(row["seq"], 10, 64)
				received, receivedErr := strconv.ParseInt(row["received"], 10, 64)
				group := canonicalUUID(row["group_id"])
				if seqErr != nil || receivedErr != nil || group == uuid.Nil {
					evidence.broken[key.agent] = true
					return nil
				}
				evidence.add(key, seq, seq, func(int64) seqCopy {
					return seqCopy{group: group, hostname: row["hostname"], received: received}
				})
				return nil
			})
			if err != nil {
				return nil, fmt.Errorf("không đọc được ClickHouse: %w", err)
			}
		}
	}
	return evidence, nil
}

// reconcileOutcome là kết quả đối soát của một Agent.
type reconcileOutcome struct {
	released int // Số đã gỡ chặn.
	pending  int // Hàng chỗ giữ đã dựng lại.
	kept     int // Hàng chặn còn lại.
}

// reconcileDetails là audit_events.details của một Agent sau đối soát.
type reconcileDetails struct {
	Released []holdDetail `json:"released,omitempty"` // Khoảng đã gỡ chặn.
	Pending  []holdDetail `json:"pending,omitempty"`  // Khoảng đã dựng lại chỗ giữ.
	Kept     []holdDetail `json:"kept,omitempty"`     // Khoảng còn chặn trong các hàng đã tách.
}

// newPending là một hàng chỗ giữ dựng lại.
type newPending struct {
	stream uplink.Stream // Luồng của chỗ giữ.
	epoch  []byte        // queue_epoch 16 byte của chỗ giữ.
	seq    int64         // Số được giữ chỗ lại.
	copy   seqCopy       // Nhóm, tên Máy, giờ nhận và fingerprint của lần nhận đầu.
}

// reconcileAgent đối soát các khoảng chặn của một Agent trong một giao dịch:
// khoá epoch, đọc mốc, khoá hàng chặn theo hold_id, đọc chỗ giữ, rồi dựng lại
// chỗ giữ, tách hoặc xoá phần đã xác minh và ghi kiểm toán.
//
// Tham số:
//   - ctx, db:       như ReconcileReceiveHolds.
//   - evidenceAudit: ghi kiểm toán trong giao dịch, cùng request_id với cả lần chạy.
//   - agent:         Agent cần đối soát.
//   - evidence:      bản đọc từ ba kho.
//
// Trả số đã gỡ, chỗ giữ đã dựng và hàng chặn còn lại; lỗi khi SQL hay kiểm
// toán lỗi (đã rollback).
func reconcileAgent(ctx context.Context, db *sql.DB, evidenceAudit recoveryAudit, agent uuid.UUID,
	evidence *reconcileEvidence) (reconcileOutcome, error) {
	var out reconcileOutcome
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return out, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockRecovery(ctx, tx); err != nil {
		return out, err
	}
	states, err := lockEpochStates(ctx, tx, agent)
	if err != nil {
		return out, err
	}
	cursors, err := readReceiveCursors(ctx, tx, agent, false)
	if err != nil {
		return out, err
	}
	stored, err := lockStoredHolds(ctx, tx, agent)
	if err != nil {
		return out, err
	}
	pending, err := readPendingCopies(ctx, tx, agent)
	if err != nil {
		return out, err
	}
	now := time.Now().UTC()
	var details reconcileDetails
	var rebuilt []newPending
	for _, h := range stored {
		if h.epoch == nil || evidence.broken[agent] {
			out.kept++ // Không thu hẹp: khoảng NULL hay kho có bản hỏng.
			continue
		}
		key := holdKey{agent: agent, stream: h.stream}
		copy(key.epoch[:], h.epoch)
		// Phần lần chạy này xét; phần sau cửa sổ giữ chặn tới lần chạy kế tiếp.
		window := evidenceWindow(h.holdRange)
		if !slices.ContainsFunc(evidence.ranges[key], func(r holdRange) bool { return r.covers(window) }) {
			// Khoảng lập sau lúc gom bằng chứng (ví dụ một lần restore chạy
			// chen): chưa đọc kho cho nó, nên "không có bản nào" không có
			// nghĩa là chưa từng nhận. Để lần đối soát sau.
			out.kept++
			continue
		}
		var released, kept []int64
		for seq := window.first; seq <= window.last; seq++ {
			k := seqKey{agent: agent, epoch: key.epoch, stream: h.stream, seq: seq}
			record, rebuild, ok := decideSeq(states[key.epoch], cursors[h.stream], key.epoch, seq,
				evidence.copies[k], pending[k], evidence.complete[h.stream])
			if !ok {
				kept = append(kept, seq)
				continue
			}
			released = append(released, seq)
			if rebuild {
				rebuilt = append(rebuilt, newPending{stream: h.stream, epoch: h.epoch, seq: seq, copy: record})
			}
		}
		if len(released) == 0 {
			out.kept++
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM agent_receive_hold WHERE hold_id = $1`, h.id); err != nil {
			return out, fmt.Errorf("xoá khoảng chặn: %w", err)
		}
		rests := seqRanges(h.stream, h.epoch, kept)
		if window.last < h.last {
			// Phần sau cửa sổ chưa được xét: giữ nguyên, nối vào khoảng giữ cuối
			// khi liền nhau để không tách một khoảng thành hai hàng kề nhau.
			if n := len(rests); n > 0 && rests[n-1].last == window.last {
				rests[n-1].last = h.last
			} else {
				rests = append(rests, holdRange{stream: h.stream, epoch: h.epoch, first: window.last + 1, last: h.last})
			}
		}
		for _, rest := range rests {
			// Phần còn lại giữ giờ lập của khoảng gốc để số đo tuổi không bị đặt lại.
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO agent_receive_hold (agent_id, stream, queue_epoch, first_seq, last_seq, created_at)
				VALUES ($1, $2, $3, $4, $5, $6)`, agent, int32(rest.stream), rest.epoch, rest.first, rest.last, h.createdAt); err != nil {
				return out, fmt.Errorf("tách khoảng chặn: %w", err)
			}
			out.kept++
			details.Kept = append(details.Kept, rest.detail())
		}
		out.released += len(released)
		for _, r := range seqRanges(h.stream, h.epoch, released) {
			details.Released = append(details.Released, r.detail())
		}
	}
	if out.released == 0 {
		return out, nil // Không gỡ gì: không cần commit hay bằng chứng.
	}
	for _, p := range rebuilt {
		// Chỗ giữ mang nhóm, tên Máy và giờ nhận của lần nhận đầu, để lần gửi
		// lại ghi đúng ngữ cảnh gốc và nội dung khác bị SEQ_CONFLICT.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_receive_pending
			  (agent_id, stream, queue_epoch, record_seq, fingerprint, group_id, hostname, received_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			agent, int32(p.stream), p.epoch, p.seq, p.copy.fingerprint, p.copy.group, p.copy.hostname,
			time.UnixMilli(p.copy.received).UTC()); err != nil {
			return out, fmt.Errorf("dựng lại chỗ giữ: %w", err)
		}
	}
	out.pending = len(rebuilt)
	for i := 0; i < len(rebuilt); {
		// Gom số liên tiếp cùng luồng và epoch thành khoảng cho bằng chứng.
		j := i + 1
		for j < len(rebuilt) && rebuilt[j].stream == rebuilt[i].stream && bytes.Equal(rebuilt[j].epoch, rebuilt[i].epoch) &&
			rebuilt[j].seq == rebuilt[j-1].seq+1 {
			j++
		}
		details.Pending = append(details.Pending, holdRange{stream: rebuilt[i].stream, epoch: rebuilt[i].epoch,
			first: rebuilt[i].seq, last: rebuilt[j-1].seq}.detail())
		i = j
	}
	// Thu hẹp phạm vi sau đối soát (bước 5 của Q50): khoảng đã gỡ, đã dựng
	// chỗ giữ, còn giữ.
	if err := evidenceAudit.write(ctx, tx, "receive_hold.reconcile", agent, now, details); err != nil {
		return out, err
	}
	if err := tx.Commit(); err != nil {
		return out, fmt.Errorf("commit đối soát: %w", err)
	}
	return out, nil
}

// decideSeq quyết định một số đang chặn theo 06.1 Q50 bước 4–5.
//
// Tham số:
//   - state:    trạng thái epoch của khoảng (0 khi bản sao không có epoch).
//   - cursor:   mốc của luồng; epoch nil khi chưa có mốc.
//   - epoch:    epoch của khoảng.
//   - seq:      số đang xét.
//   - copies:   bản trong ba kho.
//   - pending:  chỗ giữ trong bản sao, nil khi không có.
//   - complete: topic nguồn của luồng còn giữ từ offset 0.
//
// Trả ok true khi gỡ được; rebuild true khi phải dựng lại chỗ giữ bằng record
// trước khi gỡ.
func decideSeq(state epochState, cursor storedCursor, epoch queueEpoch, seq int64, copies []seqCopy, pending *seqCopy,
	complete bool) (record seqCopy, rebuild, ok bool) {
	all := slices.Clone(copies)
	if pending != nil {
		all = append(all, *pending)
	}
	for _, c := range all[min(1, len(all)):] {
		if !c.same(all[0]) {
			return record, false, false // Bản mâu thuẫn: giữ chặn.
		}
	}
	// Không có bản nào: chỉ coi là chưa từng nhận khi topic nguồn đầy đủ.
	verified := len(all) > 0 || complete
	switch {
	case state == epochRetired:
		// OpenSession từ chối epoch này nên số không thể bị giữ chỗ lại.
		return record, false, verified
	case state != epochCurrent || !bytes.Equal(cursor.epoch, epoch[:]):
		// Epoch chưa xác định, hay luồng chưa có mốc của epoch: chỗ giữ cần
		// mốc nên chỉ dựng lại sau khi Agent mở phiên với epoch đó.
		return record, false, false
	case seq <= cursor.acked:
		// Đã xác nhận: chỉ mở đọc sau xác minh, không tạo chỗ giữ.
		return record, false, verified
	case pending != nil:
		return record, false, true // Chỗ giữ có sẵn và khớp mọi bản.
	case len(all) == 0:
		return record, false, complete // Chưa từng nhận: Agent gửi như số mới.
	}
	for _, c := range all {
		if c.fingerprint != nil {
			record = all[0]
			record.fingerprint = c.fingerprint
			return record, true, true
		}
	}
	return record, false, false // Thiếu byte gốc để tính fingerprint: giữ chặn.
}

// readPendingCopies đọc các chỗ giữ của Agent trong bản sao. Mọi giao dịch
// thêm hay xoá chỗ giữ khoá các hàng epoch trước, nên đọc không khoá vẫn ổn
// định tới hết giao dịch.
//
// Tham số:
//   - ctx:   hạn của lệnh.
//   - tx:    giao dịch đã khoá epoch của Agent.
//   - agent: Agent cần đọc.
//
// Trả map số → bản ở chỗ giữ (có fingerprint); lỗi khi câu lệnh SQL lỗi.
func readPendingCopies(ctx context.Context, tx *sql.Tx, agent uuid.UUID) (map[seqKey]*seqCopy, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT stream, queue_epoch, record_seq, fingerprint, group_id, hostname, received_at
		FROM agent_receive_pending WHERE agent_id = $1`, agent)
	if err != nil {
		return nil, fmt.Errorf("đọc chỗ giữ: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[seqKey]*seqCopy{}
	for rows.Next() {
		var stream int16
		var epoch []byte
		var seq int64
		var c seqCopy
		var received time.Time
		if err := rows.Scan(&stream, &epoch, &seq, &c.fingerprint, &c.group, &c.hostname, &received); err != nil {
			return nil, fmt.Errorf("đọc chỗ giữ: %w", err)
		}
		c.received = received.UnixMilli()
		key := seqKey{agent: agent, stream: uplink.Stream(stream), seq: seq}
		copy(key.epoch[:], epoch)
		out[key] = &c
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc chỗ giữ: %w", err)
	}
	return out, nil
}

// seqRanges gom các số tăng dần thành khoảng liên tục của cùng luồng và epoch.
//
// Tham số:
//   - stream: luồng chung của mọi số.
//   - epoch:  epoch chung của mọi số (chép vào từng khoảng, không sao chép).
//   - seqs:   các số đã sắp tăng dần, không trùng.
//
// Trả các khoảng đóng theo thứ tự; nil khi seqs rỗng.
func seqRanges(stream uplink.Stream, epoch []byte, seqs []int64) []holdRange {
	var out []holdRange
	for _, seq := range seqs {
		if n := len(out); n > 0 && out[n-1].last+1 == seq {
			out[n-1].last = seq
			continue
		}
		out = append(out, holdRange{stream: stream, epoch: epoch, first: seq, last: seq})
	}
	return out
}
