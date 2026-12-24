package ledger

// Đọc sổ khớp cho hai chỗ trên Console (06.16 mục 10, 06.19 mục 6.4): mọi sự
// kiện của một cảnh báo, và các luật đã khớp một sự kiện. Chỉ trả ID, giờ và
// tên luật; nội dung sự kiện lấy ở Event Search, nơi kiểm phạm vi nhóm và phạm
// vi đang chặn lần nữa.

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// MatchCursor là vị trí của dòng cuối trang trước, theo đúng thứ tự sắp của
// AlertMatches. Ba trường cùng nhau phân biệt được mọi dòng của một cảnh báo.
type MatchCursor struct {
	MatchedAt time.Time             // Giờ khớp của dòng cuối.
	EventTime time.Time             // Giờ phát sinh, phá hoà các dòng ghi cùng giao dịch.
	Event     alertcontract.EventID // Phá hoà cuối cùng.
}

// matchColumns là các cột mà hai câu đọc dưới đây trả, đúng thứ tự scanMatch đọc.
const matchColumns = `
SELECT m.rule_id, m.rule_version, m.event_id, m.agent_id, m.entity, m.event_time, m.matched_at,
    m.event_expires_at, m.alert_id, r.name
FROM rule_match AS m JOIN rule AS r USING (rule_id)`

// alertMatchesSQL đọc một trang sự kiện của cảnh báo $1, mới khớp trước. $2: được
// xem mọi nhóm, $3: các nhóm được xem, $4: số dòng nhiều nhất, $5-$7: mốc của
// trang trước, $5 NULL ở trang đầu. Dùng chỉ mục rule_match_alert.
const alertMatchesSQL = matchColumns + `
WHERE m.alert_id = $1 AND ($2 OR m.group_id = ANY($3::uuid[]))
  AND ($5::timestamptz IS NULL OR (m.matched_at, m.event_time, m.event_id) < ($5, $6::timestamptz, $7::bytea))
ORDER BY m.matched_at DESC, m.event_time DESC, m.event_id DESC
LIMIT $4`

// eventMatchesSQL đọc các luật đã khớp sự kiện $1. $2: được xem mọi nhóm, $3: các
// nhóm được xem, $4: số dòng nhiều nhất. Chỉ lấy sổ của luật đang chạy (Bật và
// Chạy thử, kể cả sổ theo từng IoC "alert:<giá trị>"), không lấy sổ của các lượt
// thử trên dữ liệu cũ. Dùng chỉ mục rule_match_event.
const eventMatchesSQL = matchColumns + `
WHERE m.event_id = $1 AND (m.scope IN ('alert', 'trial') OR m.scope LIKE 'alert:%') AND ($2 OR m.group_id = ANY($3::uuid[]))
ORDER BY m.matched_at DESC, m.rule_id
LIMIT $4`

// AlertMatches trả nhiều nhất limit sự kiện của cảnh báo alert thuộc phạm vi
// nhóm viewer, mới khớp trước. after là mốc mà lần gọi trước trả, nil cho trang
// đầu. Mốc trả về nil khi đã hết. Cảnh báo không do luật sinh ra, hoặc sự kiện
// đã quá hạn dọn, thì không có dòng nào.
//
// Trả lỗi của PostgreSQL.
func (l *Ledger) AlertMatches(ctx context.Context, alert alertcontract.AlertID, viewer eventread.Scope, after *MatchCursor, limit int) ([]Match, *MatchCursor, error) {
	var at, eventTime sql.NullTime // NULL ở trang đầu làm điều kiện mốc tự bỏ.
	var event []byte
	if after != nil {
		at = sql.NullTime{Time: after.MatchedAt, Valid: true}
		eventTime = sql.NullTime{Time: after.EventTime, Valid: true}
		event = after.Event[:]
	}
	// Đọc dư một dòng để biết còn trang sau hay không.
	matches, err := l.readMatches(ctx, alertMatchesSQL, alert[:], viewer.All, groupIDs(viewer), limit+1, at, eventTime, event)
	if err != nil {
		return nil, nil, fmt.Errorf("đọc sự kiện của cảnh báo: %w", err)
	}
	if len(matches) <= limit {
		return matches, nil, nil
	}
	matches = matches[:limit]
	last := matches[limit-1] // Mốc là dòng cuối đã trả, không phải dòng đọc dư.
	return matches, &MatchCursor{MatchedAt: last.MatchedAt, EventTime: last.EventTime, Event: last.Event}, nil
}

// EventMatches trả nhiều nhất limit lần khớp của sự kiện event thuộc phạm vi
// nhóm viewer. Trả lỗi của PostgreSQL.
func (l *Ledger) EventMatches(ctx context.Context, event alertcontract.EventID, viewer eventread.Scope, limit int) ([]Match, error) {
	matches, err := l.readMatches(ctx, eventMatchesSQL, event[:], viewer.All, groupIDs(viewer), limit)
	if err != nil {
		return nil, fmt.Errorf("đọc các luật đã khớp sự kiện: %w", err)
	}
	return matches, nil
}

// readMatches chạy query, một câu dựng trên matchColumns, và đọc mọi dòng.
func (l *Ledger) readMatches(ctx context.Context, query string, args ...any) ([]Match, error) {
	var out []Match
	err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			m            Match
			rule, agent  uuid.UUID
			event, alert []byte
		)
		if err := rows.Scan(&rule, &m.Version, &event, &agent, &m.Entity, &m.EventTime, &m.MatchedAt,
			&m.ExpiresAt, &alert, &m.RuleName); err != nil {
			return err
		}
		m.Rule, m.Agent = rule, agent
		copy(m.Event[:], event) // Ràng buộc của bảng bảo đảm đúng 32 byte.
		if alert != nil {       // NULL khi luật đang Chạy thử.
			copy(m.Alert[:], alert)
		}
		m.EventTime, m.MatchedAt, m.ExpiresAt = m.EventTime.UTC(), m.MatchedAt.UTC(), m.ExpiresAt.UTC()
		out = append(out, m)
		return nil
	}, query, args...)
	return out, err
}
