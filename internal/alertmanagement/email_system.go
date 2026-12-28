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

// RunEmailMaintenance xét lại quy tắc email và kiểm đường sang Integration Service mỗi tick (0: 10 giây) tới khi ctx bị
// huỷ.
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

// MaintainEmail chạy một lượt: xét lại (chưa có cây nhóm nên không có mốc) rồi kiểm đường gọi. Việc này lỗi không
// ngăn việc kia.
func (s *Store) MaintainEmail(ctx context.Context) error {
	return errors.Join(s.RecheckEmail(ctx, sql.NullInt64{}), s.CheckEmailLink(ctx))
}

// CheckEmailLink tạo cảnh báo integration.service_unreachable khi đường sang Integration Service hỏng liền 15 phút:
// lời gọi hỏng, hoặc dòng chờ lâu nhất đã vào hàng quá 15 phút. Mỗi đợt đúng một cảnh báo.
func (s *Store) CheckEmailLink(ctx context.Context) error {
	now := s.now()
	// -- name: link_reset. Cho báo lại sau 5 phút khoẻ liền, nhưng không khi còn dòng chờ quá 15 phút: nếu không, lượt
	// sau lại thấy dòng đó và báo lại mỗi 10 giây. Mốc ở tương lai do đồng hồ lùi bị kéo về bây giờ.
	if _, err := s.db.ExecContext(ctx, `
		UPDATE email_link l SET
		  alerted = l.alerted AND NOT (coalesce(l.healthy_since < $1::timestamptz - interval '5 minutes', false)
		    AND NOT EXISTS (SELECT FROM email_match
		      WHERE delivery = 'pending' AND queued_at < $1::timestamptz - interval '15 minutes')),
		  failing_since = CASE WHEN l.failing_since > $1::timestamptz THEN $1::timestamptz ELSE l.failing_since END,
		  healthy_since = CASE WHEN l.healthy_since > $1::timestamptz THEN $1::timestamptz ELSE l.healthy_since END
		WHERE l.peer = $2`, now, peerIntegrationService); err != nil {
		return fmt.Errorf("đặt lại tình trạng đường gọi: %w", err)
	}
	var alerted bool
	var failingSince sql.NullTime
	// -- name: link_state. failing_since gộp tuổi hàng chờ; least bỏ qua NULL.
	if err := s.db.QueryRowContext(ctx, `
		SELECT l.alerted, least(l.failing_since, (SELECT min(queued_at) FROM email_match WHERE delivery = 'pending'))
		FROM email_link l WHERE l.peer = $1`, peerIntegrationService).Scan(&alerted, &failingSince); err != nil {
		return fmt.Errorf("đọc tình trạng đường gọi: %w", err)
	}
	if alerted || !failingSince.Valid || now.Sub(failingSince.Time) < linkFailingAfter {
		return nil
	}
	var mail emailOutcome
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		// -- name: link_alert. Không đổi dòng nào: bản khác đã tạo cảnh báo.
		result, err := tx.ExecContext(ctx, `UPDATE email_link SET alerted = true WHERE peer = $1 AND NOT alerted`, peerIntegrationService)
		if err != nil {
			return fmt.Errorf("đánh dấu đã báo đường gọi: %w", err)
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return err
		}
		mail, err = s.systemAlert(ctx, tx, alertcontract.KindIntegrationUnreachable, peerIntegrationService, now)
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
