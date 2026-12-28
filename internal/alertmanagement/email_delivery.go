package alertmanagement

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// Giao dòng khớp quy tắc email sang Integration Service (06.19 mục 21). Hàng chờ là các dòng email_match; mỗi lúc chỉ
// một bản Alert Management giao, giữ khoá tư vấn của PostgreSQL trên một kết nối riêng.

const (
	// deliveryLockKey là số của khoá tư vấn. Database là của riêng Alert Management nên chỉ cần khác số của goose.
	deliveryLockKey int64 = 0x6564725f656d6c
	// deliverySettle: vừa giành được khoá thì chờ, dài hơn hạn của một lời gọi, để lời gọi dở của bản giữ khoá trước
	// đã xong hay đã bị huỷ.
	deliverySettle = 15 * time.Second
	// deliveryTick: vòng chạy ít nhất mỗi giây, cả khi không ai đánh thức.
	deliveryTick = time.Second
	// deliveryCallTimeout: hạn mỗi lời gọi sang Integration Service.
	deliveryCallTimeout = 10 * time.Second
	// deliveryPingTimeout: hạn kiểm kết nối giữ khoá còn sống sau một lỗi.
	deliveryPingTimeout = 5 * time.Second

	maxMatchBatch   = 200     // Số cảnh báo, cập nhật hay quy tắc tối đa một lời gọi (hợp đồng email.proto).
	maxNoticeBatch  = 100     // Số thư báo tối đa một lời gọi.
	maxRequestBytes = 3 << 20 // Trần một lời gọi sau khi tuần tự hoá; trần gRPC là 4 MiB.
	// maxBatchesPerCycle chặn một vòng gửi mãi một loại khi hàng chờ rất dài, để quy tắc, cập nhật và thư báo vẫn đi.
	maxBatchesPerCycle = 50

	rulesResendEvery   = time.Minute      // Ảnh quy tắc được gửi lại ít nhất mỗi phút (Đ32).
	expireEvery        = time.Minute      // Nhịp dọn phần không còn đáng giao.
	reconcileEvery     = 5 * time.Minute  // Nhịp đối soát.
	reconcileWindow    = 24 * time.Hour   // Chỉ đối soát dòng khớp trong khoảng này: cũ hơn giao lại cũng bị bỏ.
	firstDeliveryRetry = time.Second      // Lần giãn đầu sau lỗi.
	maxDeliveryRetry   = 30 * time.Second // Trần giãn.
)

// noticeNamespace là không gian tên UUID v5 của notice_id. Không được đổi: đổi thì một thư báo đã giao được giao lại
// thành thư mới.
var noticeNamespace = uuid.MustParse("5f0a3c52-52a4-4f6e-9d5b-0f5f0c1f7a11")

// DeliveryOptions là cấu hình của vòng giao.
type DeliveryOptions struct {
	// Client gọi Integration Service. nil khi chưa khai địa chỉ: dòng khớp nằm chờ, chỉ việc dọn vẫn chạy.
	Client integrationv1.EmailDeliveryServiceClient
	Log    *slog.Logger  // Log vận hành.
	Settle time.Duration // Chờ sau khi giành khoá. 0: deliverySettle. Test rút ngắn.
	Tick   time.Duration // Nhịp vòng. 0: deliveryTick. Test rút ngắn.
}

// Delivery là vòng giao của một bản Alert Management. Chỉ goroutine của Run đụng tới các trường trạng thái.
type Delivery struct {
	store  *Store                                   // Kho của Alert Management: hàng chờ, đồng hồ và số đo.
	client integrationv1.EmailDeliveryServiceClient // nil: không gọi.
	log    *slog.Logger                             // Log vận hành; không ghi địa chỉ người nhận.
	settle time.Duration                            // Chờ sau khi giành khoá, trước vòng đầu.
	tick   time.Duration                            // Nhịp vòng khi không ai đánh thức.

	batch int // N của mục 21.1: số cảnh báo một lời gọi, giảm một nửa khi quá hạn và tăng lại khi thành công.

	rulesRetry, matchRetry, updateRetry, noticeRetry retryState // Giãn riêng từng loại, để một loại hỏng không chặn loại khác.

	lastRules     time.Time // Lần gần nhất gửi được ảnh quy tắc.
	lastExpire    time.Time // Lần dọn gần nhất.
	lastReconcile time.Time // Lần đối soát gần nhất.
	outage        bool      // Có lời gọi hỏng mà chưa lời nào thành công sau đó.
	callOK        bool      // Vòng này có lời gọi thành công.
	callFailed    bool      // Vòng này có lời gọi hỏng.
}

// retryState là việc giãn của một loại: thử lại sau 1 giây, gấp đôi tới 30 giây.
type retryState struct {
	delay     time.Duration // Lần giãn hiện tại; 0 khi đang khoẻ.
	notBefore time.Time     // Trước giờ này loại đó không được thử.
}

// ready cho biết đã qua lúc giãn chưa ở giờ now.
func (r *retryState) ready(now time.Time) bool { return !now.Before(r.notBefore) }

// fail hẹn lần thử kế sau lỗi lúc now: giãn gấp đôi, từ 1 tới 30 giây.
func (r *retryState) fail(now time.Time) {
	r.delay = min(max(2*r.delay, firstDeliveryRetry), maxDeliveryRetry)
	r.notBefore = now.Add(r.delay)
}

// ok bỏ mọi giãn sau một bước không cần giãn.
func (r *retryState) ok() { *r = retryState{} }

// NewDelivery dựng vòng giao trên store, chưa chạy.
func NewDelivery(store *Store, o DeliveryOptions) *Delivery {
	d := &Delivery{store: store, client: o.Client, log: o.Log, settle: o.Settle, tick: o.Tick, batch: maxMatchBatch}
	if d.settle == 0 {
		d.settle = deliverySettle
	}
	if d.tick == 0 {
		d.tick = deliveryTick
	}
	if d.log == nil {
		d.log = slog.New(slog.DiscardHandler)
	}
	return d
}

// Run giành khoá giao rồi giao tới khi ctx bị huỷ. Mất kết nối giữ khoá thì giành lại từ đầu, kể cả chờ deliverySettle.
func (d *Delivery) Run(ctx context.Context) {
	for ctx.Err() == nil {
		conn, err := d.acquire(ctx)
		if err != nil && ctx.Err() == nil {
			d.log.WarnContext(ctx, "không giành được khoá giao email", "err", err)
		}
		if conn == nil {
			if wait(ctx, d.tick) != nil {
				return
			}
			continue
		}
		d.hold(ctx, conn)
		releaseDeliveryLock(conn)
	}
}

// acquire lấy một kết nối riêng và thử giành khoá tư vấn trên nó. Trả nil, nil khi bản khác đang giữ khoá.
func (d *Delivery) acquire(ctx context.Context) (*sql.Conn, error) {
	conn, err := d.store.db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("lấy kết nối giao: %w", err)
	}
	var locked bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, deliveryLockKey).Scan(&locked); err != nil {
		releaseDeliveryLock(conn)
		return nil, fmt.Errorf("thử khoá giao: %w", err)
	}
	if !locked {
		_ = conn.Close() // Trả kết nối về pool: nó không giữ khoá nào.
		return nil, nil
	}
	return conn, nil
}

// releaseDeliveryLock bỏ hẳn kết nối thay vì trả về pool: khoá tư vấn gắn với phiên PostgreSQL, trả kết nối về pool
// thì khoá vẫn còn và không bản nào khác giao được.
func releaseDeliveryLock(conn *sql.Conn) {
	// Hàm trả driver.ErrBadConn khiến database/sql đóng kết nối vật lý; lỗi của Raw chính là giá trị đó.
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	_ = conn.Close() // Đã đóng ở trên; lời gọi này chỉ trả ErrConnDone.
}

// hold chạy các vòng giao trên kết nối giữ khoá, tới khi ctx bị huỷ hoặc kết nối chết.
func (d *Delivery) hold(ctx context.Context, conn *sql.Conn) {
	if wait(ctx, d.settle) != nil {
		return
	}
	ticker := time.NewTicker(d.tick)
	defer ticker.Stop()
	for {
		if err := d.cycle(ctx, conn); err != nil {
			if ctx.Err() != nil {
				return
			}
			d.log.WarnContext(ctx, "vòng giao email lỗi", "err", err)
			ping, cancel := context.WithTimeout(ctx, deliveryPingTimeout)
			dead := conn.PingContext(ping) != nil
			cancel()
			if dead {
				return // PostgreSQL đã nhả khoá cùng kết nối.
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-d.store.wake:
		case <-ticker.C:
		}
	}
}

// cycle là một vòng: dọn, gửi bốn loại, đối soát, ghi tình trạng đường gọi. Trả lỗi của PostgreSQL; lỗi của lời gọi
// được xử lý trong từng bước.
func (d *Delivery) cycle(ctx context.Context, conn *sql.Conn) error {
	now := d.store.now()
	if now.Sub(d.lastExpire) >= expireEvery {
		if err := d.expire(ctx, conn, now); err != nil {
			return err
		}
		d.lastExpire = now
	}
	if d.client == nil {
		return nil
	}
	d.callOK, d.callFailed = false, false
	for _, step := range []struct {
		retry *retryState
		run   func(context.Context, *sql.Conn) error
	}{
		{&d.rulesRetry, d.deliverRules}, // Trước, để bên gửi có quy tắc mới nhất.
		{&d.matchRetry, d.deliverMatches},
		{&d.updateRetry, d.deliverUpdates},
		{&d.noticeRetry, d.deliverNotices},
	} {
		if !step.retry.ready(d.store.now()) {
			continue
		}
		if err := step.run(ctx, conn); err != nil {
			return err
		}
	}
	// Ngay sau lần thành công đầu tiên sau một đợt hỏng thì đối soát: lúc hỏng bên nhận có thể đã mất dữ liệu.
	recovered := d.callOK && d.outage
	if recovered || now.Sub(d.lastReconcile) >= reconcileEvery {
		d.lastReconcile = now
		if err := d.reconcile(ctx, conn, now); err != nil {
			return err
		}
	}
	return d.recordLink(ctx, conn, now)
}

// recordLink ghi kết quả của vòng vào email_link, để việc báo hỏng thấy đường gọi (mục 21.3). Một lời gọi thành công
// trong vòng là đường còn thông: một mục hỏng không làm đường bị coi là đứt.
func (d *Delivery) recordLink(ctx context.Context, conn *sql.Conn, now time.Time) error {
	switch {
	case d.callOK:
		d.outage = false
	case d.callFailed:
		d.outage = true
	default:
		return nil // Vòng này không gọi gì.
	}
	return linkResult(ctx, conn, peerIntegrationService, d.callOK, now)
}

// callResult là cách xử lý một lời gọi (bảng ở mục 21.1).
type callResult int

const (
	callDone      callResult = iota // Bên nhận đã lưu bền.
	callTooSlow                     // Lô quá lớn cho lúc này: giảm lô rồi thử lại như lỗi tạm.
	callTransient                   // Lỗi tạm: giữ nguyên, thử lại sau.
	callRefused                     // Một mục làm hỏng cả lời gọi: tách lô tới đúng mục.
)

// classify đổi lỗi của một lời gọi sang cách xử lý. Lỗi không phải gRPC status là Unknown.
func classify(err error) callResult {
	switch status.Code(err) {
	case codes.OK:
		return callDone
	case codes.DeadlineExceeded, codes.ResourceExhausted:
		return callTooSlow
	case codes.InvalidArgument, codes.Internal, codes.OutOfRange, codes.FailedPrecondition, codes.DataLoss, codes.Unknown:
		return callRefused
	default: // Unavailable, Unimplemented (bên nhận bản cũ), PermissionDenied, Unauthenticated, Canceled, Aborted, …
		return callTransient
	}
}

// call chạy một lời gọi có hạn và ghi nhận kết quả cho vòng này.
func (d *Delivery) call(ctx context.Context, do func(context.Context) error) callResult {
	callCtx, cancel := context.WithTimeout(ctx, deliveryCallTimeout)
	defer cancel()
	err := do(callCtx)
	result := classify(err)
	switch {
	case result == callDone:
		d.callOK = true
	case ctx.Err() == nil: // Dịch vụ đang dừng thì không phải lỗi của đường gọi.
		d.callFailed = true
		d.log.WarnContext(ctx, "Integration Service chưa nhận", "code", status.Code(err).String())
	}
	return result
}

// deliverRules gửi ảnh mọi quy tắc còn dùng và quy tắc xoá trong 25 giờ khi có thay đổi, hoặc đã một phút.
func (d *Delivery) deliverRules(ctx context.Context, conn *sql.Conn) error {
	var version, delivered int64
	var rules []*integrationv1.EmailRuleSnapshot
	now := d.store.now()
	// -- name: rules_snapshot. Một câu nên version và danh sách quy tắc cùng một ảnh chụp.
	err := eachRow(ctx, conn, `
		SELECT s.version, s.delivered_version, r.rule_id, r.name, to_json(r.recipients), r.digest_minutes, r.group_id
		FROM email_rules_state s
		LEFT JOIN email_rule r ON r.deleted_at IS NULL OR r.deleted_at > $1::timestamptz - interval '25 hours'
		ORDER BY r.rule_id`, []any{now}, func(rows *sql.Rows) error {
		var id, group uuid.NullUUID
		var name sql.NullString
		var digest sql.NullInt32
		var recipients []byte
		if err := rows.Scan(&version, &delivered, &id, &name, &recipients, &digest, &group); err != nil {
			return err
		}
		if !id.Valid {
			return nil // Chưa có quy tắc nào: dòng chỉ mang version.
		}
		rule, err := ruleSnapshot(id.UUID, name.String, recipients, digest.Int32, group)
		rules = append(rules, rule)
		return err
	})
	if err != nil {
		return fmt.Errorf("đọc ảnh quy tắc: %w", err)
	}
	if version == delivered && now.Sub(d.lastRules) < rulesResendEvery {
		return nil
	}
	sent := true
	for chunk := range slices.Chunk(rules, maxMatchBatch) {
		ok, stop := d.sendRules(ctx, chunk)
		sent = sent && ok
		if stop {
			break
		}
	}
	if !sent {
		d.rulesRetry.fail(now)
		return nil
	}
	d.rulesRetry.ok()
	d.lastRules = now
	if version != delivered { // Chỉ khi mọi lời thành công mới coi thay đổi đã tới.
		// -- name: ack_rules_version
		if _, err := conn.ExecContext(ctx, `UPDATE email_rules_state SET delivered_version = $1 WHERE id = 1`, version); err != nil {
			return fmt.Errorf("xác nhận phiên bản quy tắc: %w", err)
		}
	}
	return nil
}

// sendRules gửi một lô quy tắc, tách đôi khi bên nhận từ chối. ok cho biết cả lô đã tới; stop là lỗi tạm, dừng lại.
func (d *Delivery) sendRules(ctx context.Context, rules []*integrationv1.EmailRuleSnapshot) (ok, stop bool) {
	switch d.call(ctx, func(ctx context.Context) error {
		_, err := d.client.DeliverEmailMatches(ctx, &integrationv1.DeliverEmailMatchesRequest{Rules: rules})
		return err
	}) {
	case callDone:
		return true, false
	case callRefused:
		if len(rules) == 1 {
			d.store.mail.refused.WithLabelValues(refusedRule).Inc()
			d.log.ErrorContext(ctx, "Integration Service từ chối quy tắc email", "rule_id", rules[0].GetRuleId())
			return false, false
		}
		left, stop := d.sendRules(ctx, rules[:len(rules)/2])
		if stop {
			return false, true
		}
		right, stop := d.sendRules(ctx, rules[len(rules)/2:])
		return left && right, stop
	default:
		return false, true
	}
}

// ruleSnapshot dựng phần của một quy tắc mà việc gửi cần. recipients là JSON của cột mảng.
func ruleSnapshot(id uuid.UUID, name string, recipients []byte, digest int32, group uuid.NullUUID) (*integrationv1.EmailRuleSnapshot, error) {
	out := &integrationv1.EmailRuleSnapshot{RuleId: id.String(), Name: name, DigestMinutes: uint32(digest)} // #nosec G115 -- CHECK 1..5.
	if group.Valid {
		out.GroupId = group.UUID.String()
	}
	if err := json.Unmarshal(recipients, &out.Recipients); err != nil {
		return nil, fmt.Errorf("đọc người nhận: %w", err)
	}
	return out, nil
}

// rulesByID đọc các quy tắc theo ID, kể cả quy tắc đã xoá quá 25 giờ: bên gửi cần dòng quy tắc trước khi nhận cảnh báo.
func rulesByID(ctx context.Context, conn *sql.Conn, ids []uuid.UUID) (map[string]*integrationv1.EmailRuleSnapshot, error) {
	out := map[string]*integrationv1.EmailRuleSnapshot{}
	// -- name: rules_by_id
	err := eachRow(ctx, conn, `SELECT rule_id, name, to_json(recipients), digest_minutes, group_id
		FROM email_rule WHERE rule_id = ANY ($1::uuid[]) ORDER BY rule_id`, []any{ids}, func(rows *sql.Rows) error {
		var id uuid.UUID
		var name string
		var recipients []byte
		var digest int32
		var group uuid.NullUUID
		if err := rows.Scan(&id, &name, &recipients, &digest, &group); err != nil {
			return err
		}
		rule, err := ruleSnapshot(id, name, recipients, digest, group)
		out[id.String()] = rule
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("đọc quy tắc của lô: %w", err)
	}
	return out, nil
}

// matchKey nhận diện một dòng khớp.
type matchKey struct {
	rule  uuid.UUID             // Quy tắc.
	alert alertcontract.AlertID // Cảnh báo.
}

// pendingMatch là một dòng chờ giao đã đọc, kèm message sẽ gửi.
type pendingMatch struct {
	key       matchKey                  // Quy tắc và cảnh báo.
	matchedAt time.Time                 // Đúng giá trị đã đọc: đánh dấu chỉ áp cho lần khớp này.
	message   *integrationv1.EmailMatch // Bản sẽ gửi.
}

// matchKeys tách một lô thành ba mảng song song cho các câu đánh dấu.
func matchKeys(items []pendingMatch) (rules []uuid.UUID, alerts [][]byte, matched []time.Time) {
	for _, item := range items {
		rules = append(rules, item.key.rule)
		alerts = append(alerts, item.key.alert[:])
		matched = append(matched, item.matchedAt)
	}
	return rules, alerts, matched
}

// readPending đọc tối đa maxMatchBatch dòng chờ: chưa lỗi trước, rồi mức cao, cũ trước, để một đợt dồn không chặn
// cảnh báo Nghiêm trọng.
func readPending(ctx context.Context, conn *sql.Conn, now time.Time) ([]pendingMatch, error) {
	var out []pendingMatch
	// -- name: pending_matches. age_seconds: bên nhận tính hạn 24 giờ từ tuổi này, không so giờ của hai máy.
	err := eachRow(ctx, conn, `
		SELECT m.rule_id, m.alert_id, m.matched_at,
		       greatest(extract(epoch FROM $1::timestamptz - m.matched_at), 0)::bigint,
		       m.detection_name, m.severity_id, m.machine_count, to_json(m.hostnames),
		       to_json(ARRAY(SELECT n.name FROM group_node n WHERE n.group_id = ANY (m.group_ids) ORDER BY n.name)),
		       m.event_count, m.first_seen_at, m.last_seen_at, m.closed, m.topic_at, m.too_old, m.redelivery
		FROM email_match m WHERE m.delivery = 'pending'
		ORDER BY m.failed_at NULLS FIRST, m.severity_id DESC, m.matched_at LIMIT 200`, []any{now}, func(rows *sql.Rows) error {
		var (
			item                pendingMatch
			alert               []byte
			age, events         int64
			severity, machines  int32
			hostnames, groups   []byte
			firstSeen, lastSeen time.Time
			topicAt             sql.NullTime
			match               integrationv1.EmailMatch
		)
		if err := rows.Scan(&item.key.rule, &alert, &item.matchedAt, &age, &match.DetectionName, &severity, &machines,
			&hostnames, &groups, &events, &firstSeen, &lastSeen, &match.Closed, &topicAt, &match.TooOld, &match.Redelivery); err != nil {
			return err
		}
		copy(item.key.alert[:], alert) // Khoá ngoại tới alert bảo đảm đúng 32 byte.
		if err := json.Unmarshal(hostnames, &match.Hostnames); err != nil {
			return err
		}
		if err := json.Unmarshal(groups, &match.GroupNames); err != nil {
			return err
		}
		match.RuleId, match.AlertId = item.key.rule.String(), alert
		match.MatchedAt = timestamppb.New(item.matchedAt)
		match.SeverityId, match.MachineCount = uint32(severity), uint32(machines) // #nosec G115 -- CHECK không âm.
		match.EventCount = uint64(events)                                         // #nosec G115 -- CHECK không âm.
		match.FirstSeenAt, match.LastSeenAt = timestamppb.New(firstSeen), timestamppb.New(lastSeen)
		match.Age = durationpb.New(time.Duration(age) * time.Second)
		if topicAt.Valid {
			match.TopicAt = timestamppb.New(topicAt.Time)
		}
		item.message = &match
		out = append(out, item)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc dòng khớp chờ giao: %w", err)
	}
	return out, nil
}

// fitRequest trả số dòng đầu của items vừa trong maxRequestBytes, ít nhất một, tính cả quy tắc đi kèm.
func fitRequest(items []pendingMatch, rules map[string]*integrationv1.EmailRuleSnapshot) int {
	size, counted := 0, map[string]bool{}
	for i, item := range items {
		size += fieldSize(item.message)
		if rule := item.message.GetRuleId(); !counted[rule] {
			counted[rule] = true
			size += fieldSize(rules[rule])
		}
		if size > maxRequestBytes {
			return max(i, 1)
		}
	}
	return len(items)
}

// fieldSize là số byte một message con chiếm trong lời gọi: thẻ trường, độ dài và nội dung.
func fieldSize(m proto.Message) int { return protowire.SizeTag(1) + protowire.SizeBytes(proto.Size(m)) }

// matchRequest dựng lời gọi của một lô cảnh báo, kèm mọi quy tắc của chúng.
func matchRequest(items []pendingMatch, rules map[string]*integrationv1.EmailRuleSnapshot) *integrationv1.DeliverEmailMatchesRequest {
	req := &integrationv1.DeliverEmailMatchesRequest{}
	added := map[string]bool{}
	for _, item := range items {
		req.Matches = append(req.Matches, item.message)
		if rule := item.message.GetRuleId(); !added[rule] {
			added[rule] = true
			req.Rules = append(req.Rules, rules[rule])
		}
	}
	return req
}

// deliverMatches gửi các dòng khớp đang chờ. Dòng lỗi khi đi một mình chỉ bị từ chối hẳn ở cuối vòng, và chỉ khi vòng
// đó có cảnh báo khác đi được: không cảnh báo nào đi được thì lỗi nằm ở bên nhận, không ở mục.
func (d *Delivery) deliverMatches(ctx context.Context, conn *sql.Conn) error {
	failed := map[matchKey]pendingMatch{} // Lỗi khi đi một mình trong vòng này.
	delivered := false
	var witness pendingMatch // Một cảnh báo đã đi được trong vòng, để xác nhận phần lỗi trước khi từ chối hẳn.
	for range maxBatchesPerCycle {
		rows, err := readPending(ctx, conn, d.store.now())
		if err != nil {
			return err
		}
		read := len(rows)
		rows = slices.DeleteFunc(rows, func(m pendingMatch) bool { _, ok := failed[m.key]; return ok })
		if len(rows) == 0 {
			break
		}
		batch := rows[:min(len(rows), d.batch)]
		ids := make([]uuid.UUID, len(batch))
		for i, m := range batch {
			ids[i] = m.key.rule
		}
		rules, err := rulesByID(ctx, conn, ids)
		if err != nil {
			return err
		}
		batch = batch[:fitRequest(batch, rules)]
		sent, stop, err := d.sendMatches(ctx, conn, batch, rules, failed, &witness)
		delivered = delivered || sent > 0
		if err != nil {
			return err
		}
		// Không mục nào đi được thì không đọc tiếp: hoặc bên nhận hỏng, hoặc để vòng sau đọc dòng chưa lỗi trước.
		if stop || sent == 0 || read < maxMatchBatch && len(batch) == len(rows) {
			break
		}
	}
	switch {
	case delivered || !d.callFailed:
		d.matchRetry.ok()
	default:
		d.matchRetry.fail(d.store.now())
	}
	if !delivered || len(failed) == 0 {
		return nil // Không cảnh báo nào đi được thì lỗi nằm ở bên nhận, không ở cảnh báo.
	}
	refused, err := d.confirmRefused(ctx, conn, witness, failed)
	if err != nil || len(refused) == 0 {
		return err
	}
	return d.reject(ctx, conn, refused)
}

// markDelivered đánh dấu các dòng bên nhận vừa lưu (-- name: mark_delivered). Dòng được khớp lại trong lúc gọi có
// matched_at mới nên còn chờ, lần sau mang tiếp.
func markDelivered(ctx context.Context, conn *sql.Conn, items []pendingMatch) error {
	ids, alerts, matched := matchKeys(items)
	if _, err := conn.ExecContext(ctx, `
		UPDATE email_match m SET delivery = 'delivered', redelivery = false, failed_at = NULL
		FROM unnest($1::uuid[], $2::bytea[], $3::timestamptz[]) AS k (rule_id, alert_id, matched_at)
		WHERE m.rule_id = k.rule_id AND m.alert_id = k.alert_id AND m.matched_at = k.matched_at`,
		ids, alerts, matched); err != nil {
		return fmt.Errorf("đánh dấu đã giao: %w", err)
	}
	return nil
}

// sendMatches gửi một lô, tách đôi khi bên nhận từ chối, và đánh dấu phần đã tới. Trả số dòng đã giao; stop là lỗi tạm.
// err chỉ là lỗi của PostgreSQL.
//
// Tham số:
//   - items, rules: lô và quy tắc của nó.
//   - failed:       nhận các dòng lỗi khi đi một mình.
//   - witness:      nhận một dòng đã đi được, dùng cho confirmRefused.
func (d *Delivery) sendMatches(ctx context.Context, conn *sql.Conn, items []pendingMatch,
	rules map[string]*integrationv1.EmailRuleSnapshot, failed map[matchKey]pendingMatch,
	witness *pendingMatch) (sent int, stop bool, err error) {
	switch d.call(ctx, func(ctx context.Context) error {
		_, err := d.client.DeliverEmailMatches(ctx, matchRequest(items, rules))
		return err
	}) {
	case callDone:
		if err := markDelivered(ctx, conn, items); err != nil {
			return 0, true, err
		}
		*witness = items[0]
		d.batch = min(2*d.batch, maxMatchBatch)
		return len(items), false, nil
	case callTooSlow:
		d.batch = max(min(d.batch, len(items))/2, 1)
		return 0, true, nil
	case callRefused:
		if len(items) == 1 {
			ids, alerts, _ := matchKeys(items)
			// -- name: mark_failed. Xuống cuối hàng, để dòng hỏng không chặn dòng sau.
			if _, err := conn.ExecContext(ctx, `
				UPDATE email_match m SET failed_at = $3
				FROM unnest($1::uuid[], $2::bytea[]) AS k (rule_id, alert_id)
				WHERE m.rule_id = k.rule_id AND m.alert_id = k.alert_id`, ids, alerts, d.store.now()); err != nil {
				return 0, true, fmt.Errorf("ghi dòng giao lỗi: %w", err)
			}
			d.log.ErrorContext(ctx, "Integration Service từ chối một cảnh báo đi một mình",
				"rule_id", items[0].key.rule.String(), "alert_id", items[0].key.alert.String())
			failed[items[0].key] = items[0]
			return 0, false, nil
		}
		left, stop, err := d.sendMatches(ctx, conn, items[:len(items)/2], rules, failed, witness)
		if stop || err != nil {
			return left, true, err
		}
		right, stop, err := d.sendMatches(ctx, conn, items[len(items)/2:], rules, failed, witness)
		return left + right, stop, err
	default:
		return 0, true, nil
	}
}

// confirmRefused gửi lại một mình từng cảnh báo đã lỗi trong vòng, mỗi lần lỗi kẹp giữa hai lời mang witness, một
// cảnh báo đã đi được. "Cùng vòng có cảnh báo khác đi được" chưa đủ: bên nhận hỏng hay hồi lại giữa vòng thì cảnh báo
// tốt cũng lỗi cạnh cảnh báo đi được, mà từ chối hẳn là cảnh báo đó mất email. Gửi lại witness vô hại vì bên nhận bỏ
// qua lần khớp đã có.
//
// Trả các cảnh báo lỗi trong lúc bên nhận chứng minh được là đang nhận, cả ngay trước lẫn ngay sau; chỉ chúng được từ
// chối hẳn. Cảnh báo lần này đi được thì đánh dấu đã giao. Gặp một lời không xác nhận được (witness lỗi, lỗi tạm, quá
// chậm) thì dừng, phần còn lại nằm chờ vòng sau. err chỉ là lỗi của PostgreSQL.
func (d *Delivery) confirmRefused(ctx context.Context, conn *sql.Conn, witness pendingMatch,
	failed map[matchKey]pendingMatch) (map[matchKey]pendingMatch, error) {
	ids := []uuid.UUID{witness.key.rule}
	for key := range failed {
		ids = append(ids, key.rule)
	}
	rules, err := rulesByID(ctx, conn, ids)
	if err != nil {
		return nil, err
	}
	send := func(item pendingMatch) callResult {
		return d.call(ctx, func(ctx context.Context) error {
			_, err := d.client.DeliverEmailMatches(ctx, matchRequest([]pendingMatch{item}, rules))
			return err
		})
	}
	refused := map[matchKey]pendingMatch{}
	if send(witness) != callDone {
		return refused, nil
	}
	for key, item := range failed {
		switch send(item) {
		case callDone:
			if err := markDelivered(ctx, conn, []pendingMatch{item}); err != nil {
				return nil, err
			}
		case callRefused:
			if send(witness) != callDone { // Cũng là lời "ngay trước" của cảnh báo kế tiếp.
				return refused, nil
			}
			refused[key] = item
		default:
			return refused, nil
		}
	}
	return refused, nil
}

// reject đánh dấu từ chối hẳn và, cùng giao dịch, tạo cảnh báo hệ thống integration.email_rejected: cảnh báo đó không
// sinh thư và không có dòng lịch sử bên gửi, nên phải có người thấy.
func (d *Delivery) reject(ctx context.Context, conn *sql.Conn, failed map[matchKey]pendingMatch) error {
	items := make([]pendingMatch, 0, len(failed))
	for _, item := range failed {
		items = append(items, item)
	}
	ids, alerts, matched := matchKeys(items)
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch từ chối: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Sau Commit thì không làm gì.
	// -- name: mark_rejected
	result, err := tx.ExecContext(ctx, `
		UPDATE email_match m SET delivery = 'rejected'
		FROM unnest($1::uuid[], $2::bytea[], $3::timestamptz[]) AS k (rule_id, alert_id, matched_at)
		WHERE m.rule_id = k.rule_id AND m.alert_id = k.alert_id AND m.matched_at = k.matched_at`, ids, alerts, matched)
	if err != nil {
		return fmt.Errorf("đánh dấu bị từ chối: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("đánh dấu bị từ chối: %w", err)
	}
	var mail emailOutcome
	if n > 0 {
		if mail, err = d.store.systemAlert(ctx, tx, alertcontract.KindEmailRejected, peerIntegrationService, d.store.now()); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit từ chối: %w", err)
	}
	d.store.mail.matches.WithLabelValues(matchRejected).Add(float64(n))
	d.store.afterEmail(mail)
	return nil
}

// pendingUpdate là một đổi mức hay trạng thái chờ giao.
type pendingUpdate struct {
	key       matchKey                        // Quy tắc và cảnh báo.
	changeSeq int64                           // Để xác nhận không xoá đổi mới hơn.
	message   *integrationv1.EmailMatchUpdate // Mức và cờ đóng sẽ gửi.
}

// deliverUpdates gửi mức và cờ đóng mới của các dòng đã giao. Mục lỗi nằm lại dirty tới khi expire_updates dọn.
func (d *Delivery) deliverUpdates(ctx context.Context, conn *sql.Conn) error {
	failed := map[matchKey]bool{}
	progressed, failures := false, d.callFailed
	d.callFailed = false
	for range maxBatchesPerCycle {
		var rows []pendingUpdate
		// -- name: dirty_matches
		err := eachRow(ctx, conn, `
			SELECT rule_id, alert_id, closed, severity_id, change_seq
			FROM email_match WHERE dirty AND delivery = 'delivered'
			ORDER BY failed_at NULLS FIRST, severity_id DESC, matched_at LIMIT 200`, nil, func(r *sql.Rows) error {
			var u pendingUpdate
			var alert []byte
			var closed bool
			var severity int32
			if err := r.Scan(&u.key.rule, &alert, &closed, &severity, &u.changeSeq); err != nil {
				return err
			}
			copy(u.key.alert[:], alert)
			u.message = &integrationv1.EmailMatchUpdate{
				RuleId: u.key.rule.String(), AlertId: alert, Closed: closed, SeverityId: uint32(severity), // #nosec G115 -- CHECK 2..5.
			}
			rows = append(rows, u)
			return nil
		})
		if err != nil {
			return fmt.Errorf("đọc cập nhật chờ giao: %w", err)
		}
		read := len(rows)
		rows = slices.DeleteFunc(rows, func(u pendingUpdate) bool { return failed[u.key] })
		if len(rows) == 0 {
			break
		}
		sent, stop, err := d.sendUpdates(ctx, conn, rows, failed)
		progressed = progressed || sent > 0
		if err != nil {
			return err
		}
		if stop || sent == 0 || read < maxMatchBatch {
			break
		}
	}
	d.settleRetry(&d.updateRetry, progressed)
	d.callFailed = d.callFailed || failures
	return nil
}

// settleRetry giãn một loại khi bước vừa rồi có lời gọi hỏng mà không mục nào đi được.
func (d *Delivery) settleRetry(retry *retryState, progressed bool) {
	if d.callFailed && !progressed {
		retry.fail(d.store.now())
		return
	}
	retry.ok()
}

// sendUpdates gửi một lô cập nhật, tách đôi khi bị từ chối.
func (d *Delivery) sendUpdates(ctx context.Context, conn *sql.Conn, items []pendingUpdate, failed map[matchKey]bool) (int, bool, error) {
	req := &integrationv1.DeliverEmailMatchesRequest{}
	var rules []uuid.UUID
	var alerts [][]byte
	var seqs []int64
	for _, u := range items {
		req.Updates = append(req.Updates, u.message)
		rules, alerts, seqs = append(rules, u.key.rule), append(alerts, u.key.alert[:]), append(seqs, u.changeSeq)
	}
	switch d.call(ctx, func(ctx context.Context) error {
		_, err := d.client.DeliverEmailMatches(ctx, req)
		return err
	}) {
	case callDone:
		// -- name: mark_updated. Đổi thêm trong lúc gọi thì change_seq khác và dòng còn dirty.
		if _, err := conn.ExecContext(ctx, `
			UPDATE email_match m SET dirty = false, failed_at = NULL
			FROM unnest($1::uuid[], $2::bytea[], $3::bigint[]) AS k (rule_id, alert_id, change_seq)
			WHERE m.rule_id = k.rule_id AND m.alert_id = k.alert_id AND m.change_seq = k.change_seq`, rules, alerts, seqs); err != nil {
			return 0, true, fmt.Errorf("đánh dấu cập nhật đã giao: %w", err)
		}
		return len(items), false, nil
	case callRefused:
		if len(items) == 1 {
			// -- name: mark_failed
			if _, err := conn.ExecContext(ctx, `
				UPDATE email_match m SET failed_at = $3
				FROM unnest($1::uuid[], $2::bytea[]) AS k (rule_id, alert_id)
				WHERE m.rule_id = k.rule_id AND m.alert_id = k.alert_id`, rules, alerts, d.store.now()); err != nil {
				return 0, true, fmt.Errorf("ghi cập nhật lỗi: %w", err)
			}
			d.store.mail.refused.WithLabelValues(refusedUpdate).Inc()
			d.log.ErrorContext(ctx, "Integration Service từ chối một cập nhật",
				"rule_id", items[0].key.rule.String(), "alert_id", items[0].key.alert.String())
			failed[items[0].key] = true
			return 0, false, nil
		}
		left, stop, err := d.sendUpdates(ctx, conn, items[:len(items)/2], failed)
		if stop || err != nil {
			return left, true, err
		}
		right, stop, err := d.sendUpdates(ctx, conn, items[len(items)/2:], failed)
		return left + right, stop, err
	default:
		return 0, true, nil
	}
}

// pendingNotice là một thư báo nhóm không còn chờ giao.
type pendingNotice struct {
	rule    uuid.UUID                      // Quy tắc mất nhóm.
	goneAt  time.Time                      // Lúc thấy nhóm mất, để notice_done chỉ xác nhận đúng lần mất này.
	message *integrationv1.EmailRuleNotice // Bản sẽ gửi.
}

// deliverNotices gửi thư báo nhóm của quy tắc không còn (Đ15). Thư báo sinh khi lượt chép cây nhóm thấy nhóm mất (mục 20).
func (d *Delivery) deliverNotices(ctx context.Context, conn *sql.Conn) error {
	var rows []pendingNotice
	// -- name: pending_notices
	err := eachRow(ctx, conn, `
		SELECT r.rule_id, r.group_id, r.group_gone_at, n.name
		FROM email_rule r JOIN group_node n ON n.group_id = r.group_id
		WHERE r.notice_pending AND r.deleted_at IS NULL
		ORDER BY r.group_gone_at, r.rule_id LIMIT 100`, nil, func(r *sql.Rows) error {
		var n pendingNotice
		var group uuid.UUID
		var name string
		if err := r.Scan(&n.rule, &group, &n.goneAt, &name); err != nil {
			return err
		}
		// notice_id cố định theo quy tắc, nhóm và lúc mất: giao lại không sinh thư thứ hai, nhóm mất lần nữa sinh thư mới.
		seed := append(append(append([]byte{}, n.rule[:]...), group[:]...), n.goneAt.UTC().Format(time.RFC3339Nano)...)
		n.message = &integrationv1.EmailRuleNotice{
			NoticeId: uuid.NewSHA1(noticeNamespace, seed).String(), RuleId: n.rule.String(), GroupName: name,
		}
		rows = append(rows, n)
		return nil
	})
	if err != nil {
		return fmt.Errorf("đọc thư báo chờ giao: %w", err)
	}
	if len(rows) == 0 {
		d.noticeRetry.ok()
		return nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, n := range rows {
		ids[i] = n.rule
	}
	rules, err := rulesByID(ctx, conn, ids)
	if err != nil {
		return err
	}
	failures := d.callFailed
	d.callFailed = false
	sent, err := d.sendNotices(ctx, conn, rows[:min(len(rows), maxNoticeBatch)], rules)
	if err != nil {
		return err
	}
	d.settleRetry(&d.noticeRetry, sent > 0)
	d.callFailed = d.callFailed || failures
	return nil
}

// sendNotices gửi một lô thư báo kèm quy tắc của chúng, tách đôi khi bị từ chối.
func (d *Delivery) sendNotices(ctx context.Context, conn *sql.Conn, items []pendingNotice,
	rules map[string]*integrationv1.EmailRuleSnapshot) (int, error) {
	req := &integrationv1.DeliverEmailMatchesRequest{}
	var ids []uuid.UUID
	var gone []time.Time
	for _, n := range items {
		req.Notices = append(req.Notices, n.message)
		req.Rules = append(req.Rules, rules[n.message.GetRuleId()]) // Mỗi quy tắc nhiều nhất một thư báo.
		ids, gone = append(ids, n.rule), append(gone, n.goneAt)
	}
	switch d.call(ctx, func(ctx context.Context) error {
		_, err := d.client.DeliverEmailMatches(ctx, req)
		return err
	}) {
	case callDone:
		// -- name: notice_done. Nhóm mất lần nữa trong lúc gọi thì thư mới còn chờ.
		if _, err := conn.ExecContext(ctx, `
			UPDATE email_rule r SET notice_pending = false
			FROM unnest($1::uuid[], $2::timestamptz[]) AS k (rule_id, group_gone_at)
			WHERE r.rule_id = k.rule_id AND r.group_gone_at = k.group_gone_at`, ids, gone); err != nil {
			return 0, fmt.Errorf("đánh dấu thư báo đã giao: %w", err)
		}
		return len(items), nil
	case callRefused:
		if len(items) == 1 {
			d.store.mail.refused.WithLabelValues(refusedNotice).Inc()
			d.log.ErrorContext(ctx, "Integration Service từ chối một thư báo", "rule_id", items[0].rule.String())
			return 0, nil // Nằm lại tới khi expire_notices dọn.
		}
		left, err := d.sendNotices(ctx, conn, items[:len(items)/2], rules)
		if err != nil {
			return left, err
		}
		right, err := d.sendNotices(ctx, conn, items[len(items)/2:], rules)
		return left + right, err
	default:
		return 0, nil
	}
}

// expire dọn phần không còn đáng giao (mục 21.1): dòng chờ quá 7 ngày, cập nhật của lần khớp quá 25 giờ, thư báo quá
// 7 ngày.
func (d *Delivery) expire(ctx context.Context, conn *sql.Conn, now time.Time) error {
	// -- name: expire_pending
	result, err := conn.ExecContext(ctx,
		`UPDATE email_match SET delivery = 'expired' WHERE delivery = 'pending' AND matched_at < $1::timestamptz - interval '7 days'`, now)
	if err != nil {
		return fmt.Errorf("dọn dòng chờ quá hạn: %w", err)
	}
	if n, err := result.RowsAffected(); err == nil && n > 0 {
		d.store.mail.matches.WithLabelValues(matchExpired).Add(float64(n))
		d.log.ErrorContext(ctx, "bỏ cảnh báo chờ giao email quá 7 ngày", "matches", n)
	}
	// -- name: expire_updates
	if _, err := conn.ExecContext(ctx, `UPDATE email_match SET dirty = false
		WHERE dirty AND delivery = 'delivered' AND matched_at < $1::timestamptz - interval '25 hours'`, now); err != nil {
		return fmt.Errorf("dọn cập nhật quá hạn: %w", err)
	}
	// -- name: expire_notices
	if _, err := conn.ExecContext(ctx,
		`UPDATE email_rule SET notice_pending = false WHERE notice_pending AND group_gone_at < $1::timestamptz - interval '7 days'`, now); err != nil {
		return fmt.Errorf("dọn thư báo quá hạn: %w", err)
	}
	return nil
}

// reconcile hỏi Integration Service các dòng khớp trong 24 giờ mà Alert Management coi là đã giao; dòng bên nhận không
// có được đưa về hàng chờ (mục 21.2). Lỗi của lời gọi chỉ dừng lượt này.
func (d *Delivery) reconcile(ctx context.Context, conn *sql.Conn, now time.Time) error {
	after := struct {
		matched time.Time // Lúc khớp của dòng cuối trang trước.
		rule    uuid.UUID // Quy tắc của dòng đó.
		alert   []byte    // Cảnh báo của dòng đó.
	}{alert: []byte{}} // Trang đầu: mọi dòng đều lớn hơn (năm 1, UUID 0, rỗng).
	for {
		var keys []*integrationv1.EmailMatchKey
		// -- name: reconcile_page
		err := eachRow(ctx, conn, `
			SELECT matched_at, rule_id, alert_id FROM email_match
			WHERE delivery = 'delivered' AND matched_at > $4
			  AND (matched_at, rule_id, alert_id) > ($1::timestamptz, $2::uuid, $3::bytea)
			ORDER BY matched_at, rule_id, alert_id LIMIT 1000`,
			[]any{after.matched, after.rule, after.alert, now.Add(-reconcileWindow)}, func(rows *sql.Rows) error {
				if err := rows.Scan(&after.matched, &after.rule, &after.alert); err != nil {
					return err
				}
				keys = append(keys, &integrationv1.EmailMatchKey{
					RuleId: after.rule.String(), AlertId: slices.Clone(after.alert), MatchedAt: timestamppb.New(after.matched),
				})
				return nil
			})
		if err != nil {
			return fmt.Errorf("đọc trang đối soát: %w", err)
		}
		if len(keys) == 0 {
			return nil
		}
		var missing []*integrationv1.EmailMatchKey
		if d.call(ctx, func(ctx context.Context) error {
			res, err := d.client.ReconcileEmailMatches(ctx, &integrationv1.ReconcileEmailMatchesRequest{Keys: keys})
			missing = res.GetMissing()
			return err
		}) != callDone {
			return nil
		}
		if err := d.markMissing(ctx, conn, missing, now); err != nil {
			return err
		}
		if len(keys) < 1000 {
			return nil
		}
	}
}

// markMissing đưa các khoá bên nhận báo chưa có về hàng chờ, đánh dấu giao lại.
func (d *Delivery) markMissing(ctx context.Context, conn *sql.Conn, missing []*integrationv1.EmailMatchKey, now time.Time) error {
	var rules []uuid.UUID
	var alerts [][]byte
	var matched []time.Time
	for _, key := range missing {
		rule, err := uuid.Parse(key.GetRuleId())
		if err != nil || key.GetMatchedAt() == nil {
			continue // Khoá sai khuôn không khớp dòng nào.
		}
		rules, alerts, matched = append(rules, rule), append(alerts, key.GetAlertId()), append(matched, key.GetMatchedAt().AsTime())
	}
	if len(rules) == 0 {
		return nil
	}
	// -- name: mark_missing. queued_at mới: dòng cũ quay lại hàng chờ không tính là đã chờ lâu.
	result, err := conn.ExecContext(ctx, `
		UPDATE email_match m SET delivery = 'pending', redelivery = true, queued_at = $4, failed_at = NULL
		FROM unnest($1::uuid[], $2::bytea[], $3::timestamptz[]) AS k (rule_id, alert_id, matched_at)
		WHERE m.rule_id = k.rule_id AND m.alert_id = k.alert_id AND m.matched_at = k.matched_at`, rules, alerts, matched, now)
	if err != nil {
		return fmt.Errorf("đưa dòng thiếu về hàng chờ: %w", err)
	}
	if n, err := result.RowsAffected(); err == nil && n > 0 {
		d.log.WarnContext(ctx, "đối soát: Integration Service thiếu dòng khớp, giao lại", "matches", n)
		d.store.wakeDelivery()
	}
	return nil
}

// emailBacklog là tình trạng hàng chờ cho số đo.
type emailBacklog struct {
	pending       int64        // Số dòng chờ giao.
	oldestSeconds float64      // Tuổi của dòng vào hàng lâu nhất.
	recheck       int64        // Số cảnh báo chờ xét lại.
	groupSyncedAt sql.NullTime // Lần chép cây nhóm gần nhất; không hợp lệ khi chưa lần nào.
}

// emailBacklog đọc tình trạng hàng chờ.
func (s *Store) emailBacklog(ctx context.Context) (emailBacklog, error) {
	var out emailBacklog
	err := s.db.QueryRowContext(ctx, `
		SELECT count(*), coalesce(greatest(extract(epoch FROM $1::timestamptz - min(queued_at)), 0), 0),
		  (SELECT count(*) FROM email_recheck),
		  (SELECT synced_at FROM group_sync WHERE id = 1)
		FROM email_match WHERE delivery = 'pending'`, s.now()).Scan(&out.pending, &out.oldestSeconds, &out.recheck, &out.groupSyncedAt)
	if err != nil {
		return emailBacklog{}, fmt.Errorf("đếm hàng chờ email: %w", err)
	}
	return out, nil
}
