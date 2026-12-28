package alertmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// Phần email tự báo khi nó hỏng (06.19 mục 21.3). Một cảnh báo email không đi được mà không ai thấy là lỗi nặng nhất
// của phần này, nên việc kiểm chạy riêng: không phụ thuộc khoá giao, chạy cả khi chưa khai địa chỉ bên gửi.

const (
	// peerIntegrationService là tên đường gọi trong email_link và là thực thể edr.integration của cảnh báo.
	peerIntegrationService = "integration-service"
	// emailMaintenanceTick là nhịp của việc xét lại và kiểm đường gọi.
	emailMaintenanceTick = 10 * time.Second
	// linkFailingAfter: đường gọi hỏng liền chừng này thì báo.
	linkFailingAfter = 15 * time.Minute
)

// RunEmailMaintenance đồng bộ cây nhóm, xét lại quy tắc email và kiểm hai đường gọi mỗi tick (0: 10 giây) tới khi ctx
// bị huỷ.
func (s *Store) RunEmailMaintenance(ctx context.Context, tick time.Duration) {
	if tick == 0 {
		tick = emailMaintenanceTick
	}
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := s.MaintainEmail(ctx); err != nil && ctx.Err() == nil {
			s.log.WarnContext(ctx, "việc định kỳ của email lỗi", slog.Any("err", err))
		}
	}
}

// MaintainEmail chạy một lượt: đồng bộ cây nhóm, xét lại, rồi kiểm đường gọi. Việc này lỗi không ngăn việc kia: Agent
// Management dừng thì dòng lỗi và dòng quá 24 giờ vẫn được xử lý, và cảnh báo hệ thống vẫn được tạo.
//
// Trả mọi lỗi gộp lại.
func (s *Store) MaintainEmail(ctx context.Context) error {
	// Mốc đọc TRƯỚC khi hỏi cây (mục 19.2): dòng ghi sau lúc này có thể mang nhóm mới hơn bản sắp chép.
	mark, markErr := s.RecheckMark(ctx)
	fresh, syncErr := s.SyncGroups(ctx)
	return errors.Join(markErr, syncErr,
		s.RecheckEmail(ctx, sql.NullInt64{Int64: mark, Valid: fresh && markErr == nil}), // Không chép được thì không có mốc.
		s.CheckEmailLink(ctx))
}

// execer là phần chung của *sql.DB, *sql.Conn và *sql.Tx mà linkResult cần.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// linkResult ghi kết quả một lời gọi tới dịch vụ peer, lúc now, vào email_link qua q của bên gọi.
func linkResult(ctx context.Context, q execer, peer string, ok bool, now time.Time) error {
	// -- name: link_failed. Giữ mốc của lần hỏng đầu.
	query := `UPDATE email_link SET failing_since = coalesce(failing_since, $2), healthy_since = NULL WHERE peer = $1`
	if ok {
		// -- name: link_ok
		query = `UPDATE email_link SET failing_since = NULL, healthy_since = coalesce(healthy_since, $2) WHERE peer = $1`
	}
	if _, err := q.ExecContext(ctx, query, peer, now); err != nil {
		return fmt.Errorf("ghi tình trạng đường gọi %s: %w", peer, err)
	}
	return nil
}

// CheckEmailLink tạo cảnh báo hệ thống khi một đường gọi hỏng liền 15 phút, mỗi đợt đúng một cảnh báo:
// integration.service_unreachable khi lời gọi sang Integration Service hỏng hay dòng chờ lâu nhất đã vào hàng quá 15
// phút; integration.group_sync_failed khi không đồng bộ được cây nhóm mà đang có quy tắc theo nhóm bật.
func (s *Store) CheckEmailLink(ctx context.Context) error {
	now := s.now()
	for _, peer := range []string{peerIntegrationService, peerAgentManagement} {
		// -- name: link_reset. Cho báo lại sau 5 phút khoẻ liền; mốc ở tương lai do đồng hồ lùi bị kéo về bây giờ. Đường
		// tới Integration Service còn dòng chờ quá 15 phút thì đợt hỏng chưa hết dù lời gọi thăm vẫn được: không kiểm điều
		// này thì cờ hạ rồi bật lại ở mỗi vòng, mỗi lần thêm một lần cảnh báo.
		if _, err := s.db.ExecContext(ctx, `
			UPDATE email_link l SET
			  alerted = l.alerted AND NOT (coalesce(l.healthy_since < $1::timestamptz - interval '5 minutes', false)
			    AND (l.peer <> 'integration-service' OR NOT EXISTS (SELECT FROM email_match
			      WHERE delivery = 'pending' AND queued_at < $1::timestamptz - interval '15 minutes'))),
			  failing_since = CASE WHEN l.failing_since > $1::timestamptz THEN $1::timestamptz ELSE l.failing_since END,
			  healthy_since = CASE WHEN l.healthy_since > $1::timestamptz THEN $1::timestamptz ELSE l.healthy_since END
			WHERE l.peer = $2`, now, peer); err != nil {
			return fmt.Errorf("đặt lại tình trạng đường gọi %s: %w", peer, err)
		}
	}
	var due []string // Đường cần báo ở lượt này.
	// -- name: link_state. failing_since của đường giao gộp tuổi hàng chờ; least bỏ qua NULL.
	if err := eachRow(ctx, s.db, `
		SELECT l.peer, l.alerted,
		  CASE WHEN l.peer = 'integration-service'
		    THEN least(l.failing_since, (SELECT min(queued_at) FROM email_match WHERE delivery = 'pending'))
		    ELSE l.failing_since END,
		  EXISTS (SELECT FROM email_rule WHERE enabled AND deleted_at IS NULL AND group_id IS NOT NULL)
		FROM email_link l ORDER BY l.peer`, nil, func(rows *sql.Rows) error {
		var (
			peer                   string
			alerted, hasGroupRules bool
			failingSince           sql.NullTime
		)
		if err := rows.Scan(&peer, &alerted, &failingSince, &hasGroupRules); err != nil {
			return err
		}
		// Không quy tắc theo nhóm nào đang bật thì cây nhóm không đồng bộ được cũng không làm mất email nào.
		if !alerted && failingSince.Valid && now.Sub(failingSince.Time) >= linkFailingAfter &&
			(peer != peerAgentManagement || hasGroupRules) {
			due = append(due, peer)
		}
		return nil
	}); err != nil {
		return fmt.Errorf("đọc tình trạng đường gọi: %w", err)
	}
	for _, peer := range due {
		if err := s.alertLink(ctx, peer, now); err != nil {
			return err
		}
	}
	return nil
}

// alertLink tạo cảnh báo hệ thống của đường gọi tới peer và đánh dấu đã báo, trong một giao dịch. Bản Alert Management
// khác vừa báo thì không làm gì.
func (s *Store) alertLink(ctx context.Context, peer string, now time.Time) error {
	kind := alertcontract.KindIntegrationUnreachable
	if peer == peerAgentManagement {
		kind = alertcontract.KindGroupSyncFailed
	}
	var mail emailOutcome
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		// -- name: link_alert. Không đổi dòng nào: bản khác đã tạo cảnh báo.
		result, err := tx.ExecContext(ctx, `UPDATE email_link SET alerted = true WHERE peer = $1 AND NOT alerted`, peer)
		if err != nil {
			return fmt.Errorf("đánh dấu đã báo đường gọi %s: %w", peer, err)
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return err
		}
		mail, err = s.systemAlert(ctx, tx, kind, peer, now)
		return err
	})
	if err != nil {
		return err
	}
	s.afterEmail(mail)
	return nil
}

// systemAlert đưa một cảnh báo hệ thống của chính Alert Management thẳng vào giao dịch nhận, không qua topic và không
// dời vị trí đọc. Đi cùng đường với mọi bản tin nên nó hiện trên Console và được xét quy tắc email như thường.
//
// Tham số:
//   - ctx, tx:    giao dịch của bên gọi; cảnh báo commit cùng lý do sinh ra nó.
//   - kind:       một trong các hằng alertcontract.Kind….
//   - connection: thực thể edr.integration của cảnh báo.
//   - now:        lúc ra quyết định theo đồng hồ của service.
func (s *Store) systemAlert(ctx context.Context, tx *sql.Tx, kind, connection string, now time.Time) (emailOutcome, error) {
	record, err := alertcontract.SystemAlert{Kind: kind, Connection: connection, OccurrenceID: uuid.New(), OccurredAt: now}.Record()
	if err != nil {
		return emailOutcome{}, fmt.Errorf("dựng cảnh báo hệ thống: %w", err)
	}
	// Đọc lại đúng bản ghi sẽ được gửi: bản tin qua cùng phép kiểm và chuẩn hoá như bản tin từ topic.
	m, err := alertcontract.Decode(record)
	if err != nil {
		return emailOutcome{}, fmt.Errorf("đọc cảnh báo hệ thống: %w", err)
	}
	_, mail, err := s.merge(ctx, tx, m, time.Time{})
	if err != nil {
		return emailOutcome{}, fmt.Errorf("ghi cảnh báo hệ thống: %w", err)
	}
	return mail, nil
}
