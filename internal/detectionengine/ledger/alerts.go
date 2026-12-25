package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// group là một cảnh báo đang gộp, đã khoá trong giao dịch. Phần chưa gửi nằm
// thẳng trong message: các trường về số lần, giờ, bằng chứng, bản cài và đối
// tượng của nó chỉ tính từ lần gửi trước.
type group struct {
	message   alertcontract.Message
	stored    int64         // Số dòng sổ khớp của cảnh báo.
	sendAfter time.Time     // Giờ được gửi. Rỗng: không có gì chờ.
	lastSent  time.Time     // Lần gửi gần nhất. Rỗng: chưa gửi lần nào.
	cooldown  time.Duration // Khoảng cách tối thiểu giữa hai bản tin.
	now       time.Time     // Giờ PostgreSQL lúc đọc dòng này. Hai giờ trên cũng theo đồng hồ đó.
}

// groupsSQL đọc cảnh báo cùng nội dung luật cần cho bản tin. Phiên bản lấy theo
// lần khớp mới nhất, không theo phiên bản đang chạy của luật.
const groupsSQL = `
SELECT g.alert_id, g.rule_id, g.rule_version, r.source, r.name, v.description, to_json(v.attack), v.risk_score,
  v.group_by, to_json(v.entity_fields), v.cooldown_seconds, g.entity, g.stored_count, g.partial,
  g.pending_count, g.pending_first, g.pending_last, coalesce(g.pending_severity, 0),
  to_json(g.pending_evidence), to_json(g.pending_agents), to_json(g.pending_observables), g.last_sent_at, g.send_after, clock_timestamp(),
  g.ioc
FROM alert_group g JOIN rule r ON r.rule_id = g.rule_id JOIN rule_version v ON v.rule_id = g.rule_id AND v.version = g.rule_version `

// readGroups đọc các cảnh báo thoả phần còn lại của câu truy vấn (rest, luôn là
// hằng trong mã).
func readGroups(ctx context.Context, tx *sql.Tx, rest string, args ...any) ([]group, error) {
	var groups []group
	err := each(ctx, tx, func(rows *sql.Rows) error {
		var (
			g                                        group
			m                                        = &g.message
			id                                       []byte
			source, groupBy                          string
			attacks, fields                          []byte // JSON.
			evidence, agents, observables            []byte // JSON.
			ioc                                      []byte // JSON; nil với cảnh báo không phải của IoC.
			cooldown                                 int64  // Giây.
			firstSeen, lastSeen, lastSent, sendAfter sql.NullTime
		)
		if err := rows.Scan(&id, &m.RuleID, &m.RuleVersion, &source, &m.Title, &m.Description, &attacks, &m.RiskScore,
			&groupBy, &fields, &cooldown, &m.EntityValue, &g.stored, &m.Partial,
			&m.Count, &firstSeen, &lastSeen, &m.Severity,
			&evidence, &agents, &observables, &lastSent, &sendAfter, &g.now, &ioc); err != nil {
			return err
		}
		m.AlertID = alertcontract.AlertID(id)
		m.Update = lastSent.Valid
		m.Source = sourceOf(m.RuleID, source)
		m.FirstSeen, m.LastSeen, g.lastSent, g.sendAfter = firstSeen.Time, lastSeen.Time, lastSent.Time, sendAfter.Time // NULL thành giờ rỗng.
		g.cooldown = time.Duration(cooldown) * time.Second
		for _, part := range []struct {
			data []byte
			into any
		}{{attacks, &m.Attacks}, {fields, &m.EntityFields}, {evidence, &m.Evidence}, {agents, &m.Agents}, {observables, &m.Observables}} {
			if err := json.Unmarshal(part.data, part.into); err != nil {
				return fmt.Errorf("cảnh báo %s: %w", m.AlertID, err)
			}
		}
		switch { // Bản tin phải nêu tên trường của thực thể kể cả khi luật không khai (mục 8.1).
		case groupBy == "event":
			m.EntityFields = []string{"edr.event_id"}
		case len(m.EntityFields) == 0:
			m.EntityFields = []string{"edr.agent_id"}
		}
		if ioc != nil { // Tiêu đề và mô tả nói về IoC đã khớp; tên luật đi ở analytic.
			var about alertIoc
			if err := json.Unmarshal(ioc, &about); err != nil {
				return fmt.Errorf("cảnh báo %s: %w", m.AlertID, err)
			}
			m.AnalyticName, m.Title, m.Description = m.Title, about.title(), about.text()
			m.IoC = &alertcontract.Indicator{Kind: about.Kind, Value: about.Value, Lists: about.Lists}
		}
		groups = append(groups, g)
		return nil
	}, groupsSQL+rest, args...)
	if err != nil {
		return nil, fmt.Errorf("đọc cảnh báo đang gộp: %w", err)
	}
	return groups, nil
}

// sourceOf đổi luật thành nơi phát hiện ghi trong bản tin (mục 3.4). Luật chuyển
// thẳng cảnh báo tại máy chỉ đưa lại điều mà lớp bảo vệ trên máy đã phát hiện; các
// luật đi kèm server khác là server tự báo.
//
// Tham số rule và source là rule_id và nguồn của luật sinh ra cảnh báo.
func sourceOf(rule uuid.UUID, source string) alertcontract.Source {
	switch {
	case rule == IocRuleID:
		return alertcontract.SourceIoC
	case source != "system":
		return alertcontract.SourceRule
	case rule == DeviceAlertRuleID:
		return alertcontract.SourceEndpoint
	default:
		return alertcontract.SourceSystem
	}
}

// severityOf trả mức độ của một kết quả: của luật nếu luật có, không thì của sự
// kiện, quy về bốn mức mà bản tin nhận (mục 3.4).
//
// Giá trị ngoài 0–6, gồm 99 của OCSF ("khác"), thành trung bình: không biết nặng
// hay nhẹ thì không được xếp xuống cuối danh sách.
func severityOf(rule, event int) int {
	switch {
	case rule != 0:
		return rule
	case event < 0 || event > 6:
		return alertcontract.SeverityMedium
	default:
		return min(max(event, alertcontract.SeverityLow), alertcontract.SeverityCritical)
	}
}

// alerts chạy bước 7 và 8 của mục 6.2: cộng kết quả mới vào cảnh báo, rồi chuyển
// cảnh báo tới giờ gửi sang outbox. Không làm gì với kết quả của luật Chạy thử.
func (w *write) alerts(ctx context.Context, fresh []hit) error {
	added := make(map[alertcontract.AlertID][]hit)
	for _, h := range fresh {
		if h.alert != (alertcontract.AlertID{}) {
			added[h.alert] = append(added[h.alert], h)
		}
	}
	if len(added) == 0 {
		return nil
	}
	ids := alertIDs(fresh)
	n := len(ids)
	rules, versions, entities, windows := make([]string, n), make([]int64, n), make([]string, n), make([]time.Time, n)
	iocs := make([]*string, n) // JSON của phần IoC; nil thành NULL.
	for i, id := range ids {
		h := added[alertcontract.AlertID(id)][0]
		r := w.lot.Rules[h.Program]
		rules[i], versions[i], entities[i], windows[i] = r.ID.String(), int64(r.Version), h.entity, h.window
		if h.ioc != nil { // Mọi hit của một cảnh báo cùng một IoC, vì giá trị nằm trong thực thể.
			data, err := json.Marshal(h.ioc)
			if err != nil {
				return fmt.Errorf("đóng gói phần IoC: %w", err)
			}
			text := string(data)
			iocs[i] = &text
		}
	}
	// Câu này khoá mọi cảnh báo của lô theo alert_id tăng dần, kể cả dòng không cần
	// sửa. Khoá theo thứ tự khác nhau thì hai bản ghi cùng lúc sẽ khoá chéo.
	if _, err := w.tx.ExecContext(ctx, `
		INSERT INTO alert_group AS g (alert_id, rule_id, rule_version, entity, window_start, ioc)
		SELECT * FROM unnest($1::bytea[], $2::uuid[], $3::integer[], $4::text[], $5::timestamptz[], $6::jsonb[])
			AS u(alert_id, rule_id, rule_version, entity, window_start, ioc)
		ORDER BY alert_id
		ON CONFLICT (alert_id) DO UPDATE SET rule_version = EXCLUDED.rule_version, ioc = EXCLUDED.ioc
		WHERE g.rule_version <> EXCLUDED.rule_version OR g.ioc IS DISTINCT FROM EXCLUDED.ioc`,
		ids, rules, versions, entities, windows, iocs); err != nil {
		return fmt.Errorf("mở cảnh báo: %w", err)
	}
	groups, err := readGroups(ctx, w.tx, `WHERE g.alert_id = ANY($1::bytea[]) ORDER BY g.alert_id`, ids)
	if err != nil {
		return err
	}
	for i := range groups {
		g := &groups[i]
		hits := added[g.message.AlertID]
		g.add(hits, w.lot.Rules[hits[0].Program].severity)
		g.message.Partial = g.message.Partial || w.slice.Compact
		g.schedule()
	}
	// Bản tin không mã hoá được là lỗi lập trình ở phía cảnh báo. Không trả lỗi ở
	// đây, vì như vậy cả lát của luật bị bỏ; phần chờ còn nguyên và FlushDue sẽ thử
	// lại rồi báo.
	_, _, err = settle(ctx, w.tx, groups)
	return err
}

// add cộng các kết quả của một lần ghi vào phần chưa gửi. Kết quả vượt trần chỉ
// cập nhật giờ cuối, mức độ và bản cài: chúng không có trong sổ khớp nên không
// được đếm.
//
// Tham số severity là mức độ của luật, 0 khi lấy từ sự kiện.
func (g *group) add(hits []hit, severity int) {
	m := &g.message
	slices.SortStableFunc(hits, func(a, b hit) int { return a.Time.Compare(b.Time) }) // Sự kiện sớm nhất làm bằng chứng trước: người xem muốn biết nó bắt đầu thế nào.
	for _, h := range hits {
		m.Severity = max(m.Severity, severityOf(severity, h.Severity))
		if h.Time.After(m.LastSeen) {
			m.LastSeen = h.Time
		}
		m.Agents = append(m.Agents, alertcontract.Agent{ID: h.AgentID, GroupID: h.GroupID, Hostname: h.Hostname, LastSeen: h.Time})
		if h.capped {
			m.Partial = true
			continue
		}
		g.stored++
		m.Count++
		if m.FirstSeen.IsZero() || h.Time.Before(m.FirstSeen) {
			m.FirstSeen = h.Time
		}
		m.Evidence = append(m.Evidence, alertcontract.Evidence{
			EventID: h.EventID, AgentID: h.AgentID, GroupID: h.GroupID, Time: h.Time, ExpiresAt: h.ExpiresAt, Disposition: h.Disposition,
		})
		m.Observables = append(m.Observables, h.Observables...)
	}
	var dropped bool
	m.Agents, dropped = alertcontract.MergeAgents(m.Agents)
	m.Partial = m.Partial || dropped // Thiếu bản cài thì hồ sơ phải nói rõ là chưa đủ.
	m.Observables = alertcontract.MergeObservables(m.Observables)
	m.Evidence = pickEvidence(m.Evidence)
}

// pickEvidence giữ tối đa alertcontract.MaxEvidence sự kiện: mỗi bản cài một sự
// kiện trước, còn chỗ mới lấy thêm. Lấy theo thứ tự tới thì một Máy ồn chiếm hết
// chỗ, và người phụ trách Máy khác không có sự kiện nào để mở.
func pickEvidence(all []alertcontract.Evidence) []alertcontract.Evidence {
	var first, rest []alertcontract.Evidence
	seen := make(map[uuid.UUID]bool)
	for _, e := range all {
		if seen[e.AgentID] {
			rest = append(rest, e)
			continue
		}
		seen[e.AgentID] = true
		first = append(first, e)
	}
	picked := slices.Concat(first, rest)
	return picked[:min(len(picked), alertcontract.MaxEvidence)]
}

// schedule đặt giờ gửi cho phần vừa cộng: ngay bây giờ nếu là bản tin đầu hoặc đã
// hết cooldown, không thì lúc hết cooldown.
//
// Giờ đã hẹn thì giữ nguyên. Tính lại mỗi lần cộng thì khi đồng hồ PostgreSQL vừa
// lùi, một cuộc tấn công có kết quả mới mỗi giây sẽ đẩy giờ gửi đi mãi và không
// bản tin nào ra. Giờ hẹn xa hơn một cooldown chỉ có thể do đồng hồ lùi, hoặc do
// phiên bản mới của luật có cooldown ngắn hơn, nên phải tính lại.
func (g *group) schedule() {
	latest := g.now.Add(g.cooldown)
	if !g.sendAfter.IsZero() && !g.sendAfter.After(latest) {
		return
	}
	g.sendAfter = g.lastSent.Add(g.cooldown) // Chưa gửi lần nào thì đây là năm 1, tức là gửi ngay.
	if g.sendAfter.Before(g.now) {
		g.sendAfter = g.now
	}
	if g.sendAfter.After(latest) {
		g.sendAfter = latest
	}
}

// refusedRetry là thời gian chờ trước khi thử lại một bản tin không mã hoá được.
// Chờ hết cooldown thì có thể tới 24 giờ mới có người thấy lỗi, vì chỉ FlushDue báo
// lỗi này ra ngoài.
const refusedRetry = time.Minute

// settle ghi outbox cho cảnh báo tới giờ gửi, xoá phần chờ của chúng, rồi lưu mọi
// cảnh báo về bảng.
//
// Tham số groups đã được khoá trong tx.
//
// Trả số bản tin đã vào outbox và lỗi của từng bản tin không mã hoá được. Bản tin
// đó giữ nguyên phần chờ và thử lại sau refusedRetry; các cảnh báo khác vẫn đi.
// Lỗi thứ ba là lỗi PostgreSQL, khi đó giao dịch phải huỷ.
func settle(ctx context.Context, tx *sql.Tx, groups []group) (sent int, refused []error, err error) {
	var (
		occurrences      []string
		alerts, payloads [][]byte
		n                = len(groups)
		ids              = make([][]byte, n)
		stored, counts   = make([]int64, n), make([]int64, n)
		severities       = make([]int64, n)
		partials         = make([]bool, n)
		firsts, lasts    = make([]*time.Time, n), make([]*time.Time, n)
		lastSents, dues  = make([]*time.Time, n), make([]*time.Time, n)
		evidence, agents = make([]string, n), make([]string, n)
		observables      = make([]string, n)
	)
	for i := range groups {
		g := &groups[i]
		if !g.sendAfter.After(g.now) || g.sendAfter.After(g.now.Add(g.cooldown)) {
			occurrence, payload, err := g.encode()
			if err != nil {
				refused = append(refused, fmt.Errorf("cảnh báo %s: %w", g.message.AlertID, err))
				g.sendAfter = g.now.Add(min(g.cooldown, refusedRetry))
			} else {
				occurrences, alerts, payloads = append(occurrences, occurrence.String()), append(alerts, g.message.AlertID[:]), append(payloads, payload)
				g.clear()
			}
		}
		m := &g.message
		ids[i], stored[i], counts[i], severities[i], partials[i] = m.AlertID[:], g.stored, m.Count, int64(m.Severity), m.Partial
		firsts[i], lasts[i], lastSents[i], dues[i] = orNull(m.FirstSeen), orNull(m.LastSeen), orNull(g.lastSent), orNull(g.sendAfter)
		var errs [3]error
		evidence[i], errs[0] = jsonArray(m.Evidence)
		agents[i], errs[1] = jsonArray(m.Agents)
		observables[i], errs[2] = jsonArray(m.Observables)
		if err := errors.Join(errs[:]...); err != nil {
			return 0, nil, fmt.Errorf("đóng gói phần chưa gửi: %w", err)
		}
	}
	if len(occurrences) > 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO alert_outbox (occurrence_id, alert_id, payload) SELECT * FROM unnest($1::uuid[], $2::bytea[], $3::bytea[])`,
			occurrences, alerts, payloads); err != nil {
			return 0, nil, fmt.Errorf("ghi outbox: %w", err)
		}
	}
	// unnest không tách được mảng hai chiều, nên mỗi danh sách đi vào dưới dạng một
	// giá trị jsonb rồi tách ra ở đây.
	if _, err := tx.ExecContext(ctx, `
		UPDATE alert_group g SET stored_count = u.stored, partial = u.partial, pending_count = u.count, pending_first = u.first, pending_last = u.last,
		  pending_severity = nullif(u.severity, 0), pending_evidence = ARRAY(SELECT jsonb_array_elements(u.evidence)),
		  pending_agents = ARRAY(SELECT jsonb_array_elements(u.agents)), pending_observables = ARRAY(SELECT jsonb_array_elements(u.observables)),
		  last_sent_at = u.sent, send_after = u.due
		FROM unnest($1::bytea[], $2::bigint[], $3::boolean[], $4::bigint[], $5::timestamptz[], $6::timestamptz[], $7::smallint[],
		  $8::jsonb[], $9::jsonb[], $10::jsonb[], $11::timestamptz[], $12::timestamptz[])
		  AS u(alert_id, stored, partial, count, first, last, severity, evidence, agents, observables, sent, due)
		WHERE g.alert_id = u.alert_id`,
		ids, stored, partials, counts, firsts, lasts, severities, evidence, agents, observables, lastSents, dues); err != nil {
		return 0, nil, fmt.Errorf("lưu cảnh báo đang gộp: %w", err)
	}
	return len(occurrences), refused, nil
}

// encode dựng bản tin từ phần chưa gửi. Trả ID bản tin mới và JSON của nó.
//
// Lỗi khi phần chờ thiếu trường bắt buộc. Độ dài và ký tự lạ thì không gây lỗi.
func (g *group) encode() (uuid.UUID, []byte, error) {
	m := g.message
	m.OccurrenceID, m.CreatedAt = uuid.New(), g.now
	if m.Count == 0 {
		m.FirstSeen = m.LastSeen // Chỉ báo tấn công còn tiếp diễn (mục 8.2).
	}
	payload, err := alertcontract.Encode(m)
	return m.OccurrenceID, payload, err
}

// clear xoá phần vừa gửi và ghi nhớ giờ gửi. Partial giữ nguyên vì nó nói về cả
// cảnh báo, không riêng bản tin này.
func (g *group) clear() {
	m := &g.message
	m.Count, m.Severity, m.FirstSeen, m.LastSeen = 0, 0, time.Time{}, time.Time{}
	m.Evidence, m.Agents, m.Observables = nil, nil, nil
	g.lastSent, g.sendAfter = g.now, time.Time{}
}

// orNull đổi giờ rỗng thành NULL.
func orNull(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// jsonArray đóng gói một danh sách thành mảng JSON. Danh sách rỗng phải là "[]":
// Go ghi slice nil thành null, và jsonb_array_elements báo lỗi với null.
func jsonArray[T any](items []T) (string, error) {
	if len(items) == 0 {
		return "[]", nil
	}
	data, err := json.Marshal(items)
	return string(data), err
}

// dueSQL chọn cảnh báo tới giờ gửi, đứng sau cảnh báo $1, nhiều nhất $2 dòng. Giờ
// hẹn xa hơn một cooldown nghĩa là đồng hồ PostgreSQL vừa lùi, nên cũng là tới
// giờ. SKIP LOCKED bỏ qua cảnh báo đang được cộng thêm: lần cộng đó tự gửi, hoặc
// lượt sau thấy lại.
const dueSQL = `
WHERE g.alert_id > $1 AND g.send_after IS NOT NULL
  AND NOT g.send_after BETWEEN clock_timestamp() AND clock_timestamp() + make_interval(secs => v.cooldown_seconds)
ORDER BY g.alert_id LIMIT $2 FOR UPDATE OF g SKIP LOCKED`

// FlushDue chuyển các cảnh báo hết cooldown sang outbox (LLD 06.16 mục 8.1). Gọi
// mỗi giây. Nhiều bản gọi cùng lúc thì mỗi cảnh báo chỉ đi một lần.
//
// Trả số bản tin đã chuyển. Lỗi có thể đi cùng số khác 0: một phần đã chuyển xong
// trước khi PostgreSQL lỗi, hoặc vài bản tin không mã hoá được.
func (l *Ledger) FlushDue(ctx context.Context) (int, error) {
	var (
		total   int
		refused []error
		after   = []byte{} // Đi theo alert_id tăng dần, mỗi cảnh báo xét một lần. Nhờ vậy một cảnh báo luôn lỗi không làm vòng này chạy mãi.
	)
	for {
		var (
			groups []group
			sent   int
			bad    []error
		)
		if err := l.inTx(ctx, func(tx *sql.Tx) (err error) {
			if groups, err = readGroups(ctx, tx, dueSQL, after, lotSize); err != nil || len(groups) == 0 {
				return err
			}
			sent, bad, err = settle(ctx, tx, groups)
			return err
		}); err != nil {
			return total, errors.Join(append(refused, err)...)
		}
		total, refused = total+sent, append(refused, bad...) // Chỉ tính sau khi đã commit.
		if len(groups) < lotSize {
			return total, errors.Join(refused...)
		}
		last := groups[len(groups)-1].message.AlertID
		after = last[:]
	}
}
