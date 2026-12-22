package alertmanagement_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// at trả toạ độ của bản ghi ở offset trên partition 0, với vị trí đang giữ đúng
// bằng offset đó như khi đọc tuần tự.
func (l *lab) at(offset int64) alertmanagement.Position {
	return alertmanagement.Position{Topic: l.topic, Partition: 0, Offset: offset, Held: offset}
}

// apply ghi lần lượt các bản tin như khi đọc tuần tự từ offset đã lưu, và trả
// kết quả của từng bản tin.
func (l *lab) apply(t *testing.T, messages ...alertcontract.Message) []alertmanagement.Result {
	t.Helper()
	next, err := l.store.StoredPosition(t.Context(), l.topic, 0)
	require.NoError(t, err)
	var results []alertmanagement.Result
	for i, m := range messages {
		result, err := l.store.Apply(t.Context(), l.at(next+int64(i)), m)
		require.NoError(t, err)
		results = append(results, result)
	}
	return results
}

// TestApplyCountsEachMessageOnce kiểm bản tin giao lại không được cộng lần hai,
// nhưng vị trí đọc vẫn đi qua nó: không thì vòng đọc kẹt mãi ở bản tin trùng.
func TestApplyCountsEachMessageOnce(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	first, second := newMessage(t, 1, nil), newMessage(t, 1, nil)
	require.Equal(t, []alertmanagement.Result{alertmanagement.Created, alertmanagement.Duplicate, alertmanagement.Updated},
		l.apply(t, first, first, second))
	require.EqualValues(t, 2, l.number(t, "SELECT event_count FROM alert"))
	require.EqualValues(t, 3, l.position(t))
	l.requireLedgerMatches(t)
}

// TestApplySameMessageTwiceAtOnce kiểm hai bản Alert Management cùng nhận một bản
// tin lúc chuyển giao: đúng một bản cộng, bản kia thấy trùng, không bản nào lỗi.
func TestApplySameMessageTwiceAtOnce(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	const messages, copies = 30, 4
	for n := range messages {
		m := newMessage(t, n%3, nil)
		results := make([]alertmanagement.Result, copies)
		errs := make([]error, copies)
		var workers sync.WaitGroup
		for i := range copies {
			// Mỗi bản dùng một partition riêng để vị trí đọc không cản nhau: ở đây chỉ
			// kiểm sổ bản tin.
			at := alertmanagement.Position{Topic: l.topic, Partition: int32(i), Offset: int64(n), Held: int64(n)}
			if n == 0 {
				_, err := l.store.StoredPosition(t.Context(), l.topic, at.Partition)
				require.NoError(t, err)
			}
			workers.Go(func() { results[i], errs[i] = l.store.Apply(t.Context(), at, m) })
		}
		workers.Wait()
		counted := 0
		for i := range copies {
			require.NoError(t, errs[i])
			if results[i] != alertmanagement.Duplicate {
				counted++
			}
		}
		require.Equal(t, 1, counted, "bản tin %d", n)
	}
	require.EqualValues(t, messages, l.number(t, "SELECT sum(event_count) FROM alert"))
	l.requireLedgerMatches(t)
}

// TestApplySameAlertAtOnce kiểm nhiều bản tin khác nhau của một cảnh báo cùng tới
// một lúc từ nhiều partition: không lỗi, không cộng thiếu, không vượt trần 50 sự
// kiện mẫu.
func TestApplySameAlertAtOnce(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	const workers, each = 6, 15
	var messages [workers][]alertcontract.Message
	for w := range workers {
		_, err := l.store.StoredPosition(t.Context(), l.topic, int32(w))
		require.NoError(t, err)
		for i := range each {
			messages[w] = append(messages[w], newMessage(t, 1, func(m *alertcontract.Message) {
				m.Agents[0].ID = agentID(i % 4) // Các tiến trình cùng sửa vài dòng alert_agent.
				m.Evidence = evidence(w*each+i, 1)
			}))
		}
	}
	errs := make([]error, workers)
	var running sync.WaitGroup
	for w := range workers {
		running.Go(func() {
			for i, m := range messages[w] {
				if _, errs[w] = l.store.Apply(t.Context(), alertmanagement.Position{Topic: l.topic, Partition: int32(w), Offset: int64(i), Held: int64(i)}, m); errs[w] != nil {
					return
				}
			}
		})
	}
	running.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	require.EqualValues(t, workers*each, l.number(t, "SELECT event_count FROM alert"))
	require.EqualValues(t, 50, l.number(t, "SELECT count(*) FROM alert_event"))
	l.requireLedgerMatches(t)
}

// TestApplyOldFormatThenNew kiểm lúc nâng cấp bên gửi: dòng outbox đã gửi bằng
// khuôn Phase 1, rồi được gửi lại bằng khuôn mới với cùng occurrence_id.
func TestApplyOldFormatThenNew(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	occurrence, user := uuid.New(), uuid.New()
	old, err := alertcontract.Decode(phase1Lock(occurrence, user))
	require.NoError(t, err)
	renewed, err := alertcontract.SystemAlert{
		Kind: alertcontract.KindAccountLocked, OccurrenceID: occurrence, OccurredAt: baseDay, UserID: user, Username: "admin",
	}.Message()
	require.NoError(t, err)
	require.Equal(t, []alertmanagement.Result{alertmanagement.Created, alertmanagement.Duplicate}, l.apply(t, old, renewed))
	require.EqualValues(t, 1, l.number(t, "SELECT event_count FROM alert"))
}

// phase1Lock trả bản ghi khoá tài khoản đúng khuôn mà Identity & Access của
// Phase 1 gửi: không header, key là occurrence_id.
func phase1Lock(occurrence, user uuid.UUID) *kgo.Record {
	return &kgo.Record{Key: []byte(occurrence.String()), Value: fmt.Appendf(nil,
		`{"occurrence_id":%q,"user_id":%q,"kind":"account_temporarily_locked","occurred_at":%q,"locked_until":%q}`,
		occurrence, user, baseDay.Format(time.RFC3339Nano), baseDay.Add(15*time.Minute).Format(time.RFC3339Nano))}
}

// evidence trả n sự kiện mẫu khác nhau, đánh số từ first.
func evidence(first, n int) []alertcontract.Evidence {
	var out []alertcontract.Evidence
	for i := range n {
		id := alertcontract.EventID(alertcontract.NewAlertID(ruleID, baseDay, fmt.Sprintf("sự kiện %d", first+i)))
		out = append(out, alertcontract.Evidence{EventID: id, AgentID: agentID(1), GroupID: groupA, Time: baseDay, ExpiresAt: baseDay.AddDate(0, 3, 0), Disposition: 15})
	}
	return out
}

// TestApplyOrderDoesNotMatter là bất biến quan trọng nhất của giao dịch nhận: bản
// tin tới theo thứ tự nào thì hồ sơ và danh sách Máy cũng giống hệt nhau. Nhờ vậy
// đọc lại topic sau khôi phục cho đúng kết quả ban đầu.
func TestApplyOrderDoesNotMatter(t *testing.T) {
	t.Parallel()
	const messages, orders = 60, 8
	random := rand.New(rand.NewPCG(20261222, 1)) // Hạt giống cố định để lỗi lặp lại được.
	content := func(version int) (title, description string, fields, attacks []string) {
		// Mỗi phiên bản luật có đúng một nội dung, như ở Detection engine.
		return fmt.Sprintf("Luật bản %d", version), fmt.Sprintf("Mô tả bản %d", version),
			[]string{fmt.Sprintf("field.v%d", version)}, []string{fmt.Sprintf("T1%03d", version)}
	}
	var set []alertcontract.Message
	for range messages {
		set = append(set, newMessage(t, random.IntN(3), func(m *alertcontract.Message) {
			m.RuleVersion = 1 + random.IntN(3)
			m.Title, m.Description, m.EntityFields, m.Attacks = content(m.RuleVersion)
			m.Severity, m.RiskScore = 2+random.IntN(4), random.IntN(101)
			m.Count, m.Partial = int64(random.IntN(4)), random.IntN(10) == 0
			m.FirstSeen = baseDay.Add(time.Duration(random.IntN(600)) * time.Second)
			m.LastSeen = m.FirstSeen.Add(time.Duration(random.IntN(60)) * time.Second)
			m.Agents = nil
			for n := range 1 + random.IntN(3) {
				m.Agents = append(m.Agents, alertcontract.Agent{
					ID: agentID(n), GroupID: []uuid.UUID{groupA, groupB}[random.IntN(2)],
					// Ít giá trị giờ để có nhiều cặp trùng giờ nhưng khác tên.
					Hostname: fmt.Sprintf("KT-%02d", random.IntN(5)), LastSeen: baseDay.Add(time.Duration(random.IntN(3)) * time.Minute),
				})
			}
		}))
	}
	var want string
	for order := range orders {
		l := newLab(t)
		l.apply(t, set...)
		l.requireLedgerMatches(t)
		if order == 0 {
			want = l.snapshot(t)
		} else {
			require.Equal(t, want, l.snapshot(t), "thứ tự thứ %d", order)
		}
		random.Shuffle(len(set), func(i, j int) { set[i], set[j] = set[j], set[i] })
	}
	require.Contains(t, want, "Luật bản 3")
}

// TestApplyMerges kiểm từng quy tắc gộp ở LLD 06.19 mục 3.3 bằng giá trị cụ thể.
func TestApplyMerges(t *testing.T) {
	t.Parallel()

	t.Run("bản tin đầu không có sự kiện mới", func(t *testing.T) {
		t.Parallel()
		l := newLab(t)
		l.apply(t, newMessage(t, 1, func(m *alertcontract.Message) { m.Count = 0 }))
		require.Zero(t, l.number(t, "SELECT event_count FROM alert"))
		require.EqualValues(t, 1, l.number(t, "SELECT message_count FROM alert"))
	})

	t.Run("luật lên phiên bản và đổi trường gộp giữa cửa sổ", func(t *testing.T) {
		t.Parallel()
		l := newLab(t)
		version := func(v int, title, field string) alertcontract.Message {
			return newMessage(t, 1, func(m *alertcontract.Message) {
				m.RuleVersion, m.Title, m.EntityFields = v, title, []string{field}
			})
		}
		l.apply(t, version(2, "tên mới", "actor.user.name"), version(1, "tên cũ", "src_endpoint.ip"))
		require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM alert
			WHERE rule_version = 2 AND title = 'tên mới' AND entity_fields = '{actor.user.name}' AND event_count = 2`))
	})

	t.Run("mức độ tăng rồi giảm, thiếu một lần thì luôn thiếu", func(t *testing.T) {
		t.Parallel()
		l := newLab(t)
		l.apply(t,
			newMessage(t, 1, nil),
			newMessage(t, 1, func(m *alertcontract.Message) {
				m.Severity, m.RiskScore, m.Partial = alertcontract.SeverityCritical, 95, true
				m.FirstSeen, m.LastSeen = baseDay.Add(-time.Hour), baseDay.Add(time.Hour)
			}),
			newMessage(t, 1, func(m *alertcontract.Message) { m.Severity, m.RiskScore = alertcontract.SeverityLow, 5 }))
		require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM alert WHERE severity_id = 5 AND risk_score = 95 AND partial
			AND first_seen_at = $1 AND last_seen_at = $2`, baseDay.Add(-time.Hour), baseDay.Add(time.Hour)))
	})

	t.Run("dừng ở 50 sự kiện và 100 đối tượng", func(t *testing.T) {
		t.Parallel()
		l := newLab(t)
		for i := range 3 {
			l.apply(t, newMessage(t, 1, func(m *alertcontract.Message) {
				m.Evidence = evidence(i*17, 17)
				for n := range alertcontract.MaxObservables {
					m.Observables = append(m.Observables, alertcontract.Observable{Name: "src_endpoint.ip", Type: alertcontract.ObservableIP, Value: fmt.Sprintf("192.0.2.%d", i*50+n)})
				}
			}))
		}
		require.EqualValues(t, 50, l.number(t, "SELECT count(*) FROM alert_event"))
		require.EqualValues(t, 100, l.number(t, "SELECT count(*) FROM alert_observable"))
		require.EqualValues(t, 3, l.number(t, "SELECT event_count FROM alert"), "chạm trần vẫn phải đếm tiếp")
	})

	t.Run("gần chạm trần, phần đã có không chiếm chỗ của phần mới", func(t *testing.T) {
		t.Parallel()
		l := newLab(t)
		observables := func(first, n int) (out []alertcontract.Observable) {
			for i := range n {
				out = append(out, alertcontract.Observable{Name: "src_endpoint.ip", Type: alertcontract.ObservableIP, Value: fmt.Sprintf("192.0.2.%d", first+i)})
			}
			return out
		}
		for _, first := range []int{0, 15, 30} { // 45 sự kiện, 60 đối tượng.
			l.apply(t, newMessage(t, 1, func(m *alertcontract.Message) {
				m.Evidence, m.Observables = evidence(first, 15), observables(first*4/3, 20)
			}))
		}
		l.apply(t, newMessage(t, 1, func(m *alertcontract.Message) { m.Observables = observables(60, 35) })) // 95 đối tượng.
		l.apply(t, newMessage(t, 1, func(m *alertcontract.Message) {                                         // Nửa đầu đã có, nửa sau mới.
			m.Evidence, m.Observables = evidence(40, 10), observables(90, 10)
		}))
		require.EqualValues(t, 50, l.number(t, "SELECT count(*) FROM alert_event"))
		require.EqualValues(t, 100, l.number(t, "SELECT count(*) FROM alert_observable"))
	})

	t.Run("Máy đổi nhóm có một dòng cho mỗi nhóm", func(t *testing.T) {
		t.Parallel()
		l := newLab(t)
		l.apply(t, newMessage(t, 1, nil), newMessage(t, 1, func(m *alertcontract.Message) {
			m.Agents[0].GroupID, m.Agents[0].Hostname, m.Agents[0].LastSeen = groupB, "KT-01-MOI", baseDay.Add(time.Minute)
		}))
		require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM alert_agent WHERE group_id = $1 AND hostname = 'KT-01'", groupA))
		require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM alert_agent WHERE group_id = $1 AND hostname = 'KT-01-MOI'", groupB))
	})

	t.Run("bản tin 1.000 bản cài", func(t *testing.T) {
		t.Parallel()
		l := newLab(t)
		m := newMessage(t, 1, func(m *alertcontract.Message) {
			m.Agents = nil
			for n := range alertcontract.MaxAgents {
				m.Agents = append(m.Agents, alertcontract.Agent{ID: agentID(n), GroupID: groupA, Hostname: strings.Repeat("m", 200), LastSeen: baseDay})
			}
		})
		l.apply(t, m)
		require.EqualValues(t, alertcontract.MaxAgents, l.number(t, "SELECT count(*) FROM alert_agent"))
	})

	t.Run("khuôn Phase 1 không có nhóm thì lưu NULL", func(t *testing.T) {
		t.Parallel()
		l := newLab(t)
		for range 2 { // Hai bản tin của cùng bản cài: NULL phải được coi là trùng, không sinh dòng thứ hai.
			occurrence := uuid.NewString()
			m, err := alertcontract.Decode(&kgo.Record{Key: []byte(occurrence), Value: fmt.Appendf(nil,
				`{"occurrence_id":%q,"kind":"agent.clone_suspected","machine_id":%q,"agent_id":%q,"occurred_at":"2026-12-21T02:15:00Z"}`,
				occurrence, agentID(9), agentID(1))})
			require.NoError(t, err)
			l.apply(t, m)
		}
		require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM alert_agent WHERE group_id IS NULL"))
		require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM alert_agent"))
	})
}

// TestApplyKeepsStatus kiểm bản tin mới không đụng tới việc SOC đã làm: cảnh báo
// đã đóng vẫn đóng, và số phiên bản trạng thái không đổi nên SOC đang sửa không
// bị báo xung đột oan.
func TestApplyKeepsStatus(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	l.exec(t, `UPDATE alert SET status = 'resolved', status_seq = 2, status_changed_at = now(), events_at_close = 1, messages_at_close = 1`)
	l.apply(t, newMessage(t, 1, func(m *alertcontract.Message) { m.Count = 0 }))
	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM alert
		WHERE status = 'resolved' AND status_seq = 2 AND message_count > messages_at_close AND event_count = events_at_close`))
}

// TestStoreRefusesMovedPosition kiểm vị trí trong kho khác giá trị đang giữ thì
// không gì được ghi, cả bản tin lẫn bản ghi hỏng: ghi đè sẽ làm mất mọi cảnh báo
// nằm giữa hai vị trí.
func TestStoreRefusesMovedPosition(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil), newMessage(t, 1, nil))
	before := l.snapshot(t)
	for _, held := range []int64{0, 1, 3} { // Vị trí đúng là 2.
		at := l.at(5)
		at.Held = held
		_, err := l.store.Apply(t.Context(), at, newMessage(t, 1, nil))
		require.ErrorIs(t, err, alertmanagement.ErrPositionMoved)
		require.ErrorIs(t, l.store.Reject(t.Context(), at, &kgo.Record{Value: []byte("hỏng")}, "INVALID_PAYLOAD"), alertmanagement.ErrPositionMoved)
	}
	require.Equal(t, before, l.snapshot(t))
	require.EqualValues(t, 2, l.position(t))
	require.Zero(t, l.number(t, "SELECT count(*) FROM alert_reject"))
}

// TestRejectKeepsEveryByte kiểm bản ghi hỏng được lưu đủ để dựng lại nguyên vẹn,
// kể cả những thứ PostgreSQL không nhận ở cột chữ.
func TestRejectKeepsEveryByte(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	_, err := l.store.StoredPosition(t.Context(), l.topic, 0)
	require.NoError(t, err)
	require.NoError(t, l.store.Reject(t.Context(), l.at(0), &kgo.Record{
		Key: []byte{0, 0xff}, Value: []byte("a\x00\xffb"),
		Headers: []kgo.RecordHeader{{Key: "edr-type", Value: []byte{0, 0xfe}}, {Key: "l\x00a\xff", Value: nil}},
	}, "UNKNOWN_TYPE"))
	require.NoError(t, l.store.Reject(t.Context(), l.at(1), &kgo.Record{}, "INVALID_PAYLOAD"), "bản ghi xoá: không key, không value")
	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM alert_reject WHERE record_offset = 0 AND record_key = '\x00ff' AND payload = '\x6100ff62'
		AND headers = '[{"key": "edr-type", "value": "AP4="}, {"key": "l\ufffda\ufffd", "value": null}]'`))
	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM alert_reject WHERE record_offset = 1 AND record_key IS NULL AND payload = ''`))

	// Topic bị tạo lại: cùng offset nhưng là bản ghi khác thì phải giữ cả hai; đọc
	// lại đúng bản ghi cũ thì không thêm dòng.
	at := l.at(0)
	at.Held = 2
	require.NoError(t, l.store.Reject(t.Context(), at, &kgo.Record{Value: []byte("bản ghi của topic mới")}, "INVALID_PAYLOAD"))
	at.Held = 1
	require.NoError(t, l.store.Reject(t.Context(), at, &kgo.Record{Value: []byte("bản ghi của topic mới")}, "INVALID_PAYLOAD"))
	require.EqualValues(t, 2, l.number(t, "SELECT count(*) FROM alert_reject WHERE record_offset = 0"))
}

// TestPurge kiểm hạn lưu: chỉ xoá dòng quá hạn, bảng con đi theo, có dòng kiểm
// toán, và không ghi được kiểm toán thì không xoá gì.
func TestPurge(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	const retention = 240 * time.Hour
	for n := range 3 {
		l.apply(t, newMessage(t, n, func(m *alertcontract.Message) {
			m.Evidence = evidence(n, 1)
			m.Observables = []alertcontract.Observable{{Name: "src_endpoint.ip", Type: alertcontract.ObservableIP, Value: "192.0.2.1"}}
		}))
	}
	expired, kept := alertID(0), alertID(1)
	l.exec(t, "UPDATE alert SET last_received_at = now() - interval '241 hours' WHERE alert_id = $1", expired[:])
	l.exec(t, "UPDATE alert SET last_received_at = now() - interval '239 hours' WHERE alert_id = $1", kept[:])
	l.exec(t, `INSERT INTO alert_status_change (alert_id, status_seq, from_status, to_status, reason, changed_by, changed_by_name, changed_at)
		VALUES ($1, 2, 'new', 'in_progress', '', $2, 'soc', now())`, expired[:], uuid.New())
	next := l.position(t)
	for i, age := range []string{"31 days", "29 days"} {
		require.NoError(t, l.store.Reject(t.Context(), l.at(next+int64(i)), &kgo.Record{Value: []byte(age)}, "INVALID_PAYLOAD"))
		l.exec(t, "UPDATE alert_reject SET rejected_at = now() - $1::interval WHERE record_offset = $2", age, next+int64(i))
	}

	l.exec(t, "ALTER TABLE audit_events ADD CONSTRAINT broken CHECK (false) NOT VALID")
	_, err := l.store.Purge(t.Context(), retention)
	require.Error(t, err)
	require.EqualValues(t, 3, l.number(t, "SELECT count(*) FROM alert"), "không có dấu vết thì không được xoá")
	l.exec(t, "ALTER TABLE audit_events DROP CONSTRAINT broken")

	purged, err := l.store.Purge(t.Context(), retention)
	require.NoError(t, err)
	require.Equal(t, alertmanagement.Purged{Alerts: 1, Rejects: 1}, purged)
	for _, table := range []string{"alert_occurrence", "alert_agent", "alert_event", "alert_observable", "alert_status_change"} {
		require.Zero(t, l.number(t, "SELECT count(*) FROM "+table+" WHERE alert_id = $1", expired[:]), table)
	}
	require.EqualValues(t, 2, l.number(t, "SELECT count(*) FROM alert"))
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM alert_reject"))
	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM audit_events
		WHERE service = 'alert-management' AND actor_type = 'system' AND action = 'alert.purge' AND outcome = 'success' AND details = '{"alerts": 1, "rejects": 1}'`))

	purged, err = l.store.Purge(t.Context(), retention)
	require.NoError(t, err)
	require.Equal(t, alertmanagement.Purged{}, purged)
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM audit_events"), "không xoá gì thì không ghi kiểm toán")
}

// TestPurgeDeletesInBatches kiểm một lần gọi không giữ khoá quá 500 cảnh báo, và
// bỏ qua cảnh báo đang bị SOC hay bản tin mới khoá thay vì bắt họ chờ.
func TestPurgeDeletesInBatches(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	l.exec(t, `INSERT INTO alert (alert_id, source, rule_id, rule_version, title, description, attack, severity_id, risk_score, entity_fields, entity_value,
		event_count, message_count, partial, first_seen_at, last_seen_at, created_at, last_received_at)
		SELECT sha256(int4send(i)), source, rule_id, rule_version, title, description, attack, severity_id, risk_score, entity_fields, entity_value,
		event_count, message_count, partial, first_seen_at, last_seen_at, created_at, now() - interval '400 days' FROM alert, generate_series(1, 520) i`)
	busy, err := l.admin.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = busy.Rollback() }()
	_, err = busy.ExecContext(t.Context(), "SELECT FROM alert WHERE alert_id = sha256(int4send(1)) FOR UPDATE")
	require.NoError(t, err)
	for _, want := range []int64{500, 19} { // 520 dòng quá hạn trừ dòng đang bị khoá.
		purged, err := l.store.Purge(t.Context(), 365*24*time.Hour)
		require.NoError(t, err)
		require.Equal(t, want, purged.Alerts)
	}
}

// TestPurgeAndRetryDoNotDeadlock kiểm việc xoá theo hạn chạy đúng lúc người vận
// hành xử lý lại bản ghi hỏng của một cảnh báo cũng quá hạn. Trigger làm chậm hai
// câu xoá để hai giao dịch chắc chắn chồng nhau.
func TestPurgeAndRetryDoNotDeadlock(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	require.NoError(t, l.store.Reject(t.Context(), l.at(l.position(t)), newRecord(t, 1, nil), "UNSUPPORTED_VERSION"))
	l.exec(t, "UPDATE alert SET last_received_at = now() - interval '400 days'")
	l.exec(t, "UPDATE alert_reject SET rejected_at = now() - interval '31 days'")
	l.exec(t, "CREATE FUNCTION slow() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(0.3); RETURN NULL; END $$")
	for _, table := range []string{"alert", "alert_reject"} {
		l.exec(t, "CREATE TRIGGER slow AFTER DELETE ON "+table+" FOR EACH STATEMENT EXECUTE FUNCTION slow()")
	}
	rejects, err := l.store.ListRejects(t.Context())
	require.NoError(t, err)
	require.Len(t, rejects, 1)
	var purgeErr, retryErr error
	var both sync.WaitGroup
	both.Go(func() { _, purgeErr = l.store.Purge(t.Context(), 365*24*time.Hour) })
	both.Go(func() { _, retryErr = l.store.RetryReject(t.Context(), rejects[0].RejectID) })
	both.Wait()
	require.NoError(t, purgeErr)
	if !errors.Is(retryErr, alertmanagement.ErrRejectGone) { // Purge tới trước thì bản ghi đã bị xoá theo hạn.
		require.NoError(t, retryErr)
	}
}

// TestRuntimeRoleCannotRewriteHistory kiểm quyền database của dịch vụ: dù tiến
// trình bị chiếm, sổ bản tin, lịch sử trạng thái, bản ghi hỏng và kiểm toán cũng
// không sửa được.
func TestRuntimeRoleCannotRewriteHistory(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for _, query := range []string{
		"UPDATE alert_occurrence SET event_count = 0", "DELETE FROM alert_occurrence",
		"UPDATE alert_status_change SET reason = ''", "DELETE FROM alert_status_change",
		"UPDATE alert_event SET agent_id = gen_random_uuid()", "DELETE FROM alert_event",
		"UPDATE alert_observable SET value = ''", "DELETE FROM alert_observable",
		"UPDATE alert_reject SET payload = ''", "DELETE FROM alert_agent", "DELETE FROM alert_position",
		"SELECT FROM audit_events", "UPDATE audit_events SET action = ''", "DELETE FROM audit_events",
		"TRUNCATE alert CASCADE", "DROP TABLE alert", "CREATE TABLE extra ()", "SELECT FROM goose_db_version",
	} {
		_, err := l.runtime.ExecContext(t.Context(), query)
		require.ErrorContains(t, err, "SQLSTATE 42501", query) // 42501: thiếu quyền.
	}
}
