package agentsim

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Khi nào vòng gửi chen một Status vào giữa việc gửi sự kiện (LLD 9.4 mục 21.1; ticket 20 Phase 6). Status xếp sau một giờ
// telemetry dồn lại thì server không biết gì về Máy suốt giờ đó.

// statusEvery là chu kỳ Status của phiên giữ lâu: Config.StatusEvery, hoặc holdStatusEvery khi chưa đặt.
func (c Config) statusEvery() time.Duration {
	if c.StatusEvery > 0 {
		return c.StatusEvery
	}
	return holdStatusEvery
}

// reportStatus gửi một Status trên phiên đang mở và nhớ giờ gửi. Gateway chưa đọc được Status (nâng bên đọc trước bên phát,
// 06.1 Q19) thì ghi log rồi bỏ qua: Status không được chặn việc gửi sự kiện.
//
// Trả nil khi đã gửi hoặc đã bỏ qua; lỗi như Session.ReportStatus với các trường hợp còn lại.
func (u *uplinkSender) reportStatus(ctx context.Context) error {
	_, err := u.session.ReportStatus(ctx)
	if isStatusStopped(err) {
		u.cfg.logger().WarnContext(ctx, "Gateway không nhận Status, bỏ qua", "agent_id", u.id.AgentID, "err", err)
		err = nil
	}
	if err == nil {
		u.lastStatus, u.statusOwed = u.cfg.clock().Now(), false
	}
	return err
}

// beforeTelemetry là Session.beforeTelemetry của vòng gửi: chạy trước mỗi lô telemetry. Gửi kết quả lệnh đang chờ (Hold), rồi
// một Status khi phần còn phải gửi không lọt trong một lô và đã tới lượt: phiên vừa mở, hoặc quá một chu kỳ từ Status trước.
//
// Trả lỗi gửi của hai việc đó; *QueueFullError của Status thì bỏ qua, vì telemetry phải đi trước để lấy chỗ.
func (u *uplinkSender) beforeTelemetry(ctx context.Context) error {
	if slices.ContainsFunc(u.extra, isCommandResults) {
		if err := u.sendResultsFirst(ctx); err != nil {
			return err
		}
	}
	due := u.lastStatus.IsZero() || u.cfg.clock().Now().Sub(u.lastStatus) >= u.cfg.statusEvery()
	if !u.statusWanted || !due {
		return nil
	}
	long, err := u.st.longBacklog(ctx)
	if err != nil || !long {
		return err // Hàng đợi ngắn: Status đi ngay sau sự kiện, không cần chen.
	}
	var full *QueueFullError
	if err := u.reportStatus(ctx); !errors.As(err, &full) {
		return err
	}
	return nil
}

// longBacklog cho biết telemetry đang chờ có quá một lô không, theo trần số bản ghi và byte của 06.1. Trả lỗi khi đọc tệp
// lỗi.
func (s *State) longBacklog(ctx context.Context) (bool, error) {
	var records, bytes int64
	if err := s.db.QueryRowContext(ctx, `SELECT count(*), COALESCE(sum(length(item)), 0) FROM queue_record WHERE stream = ?`,
		int32(uplinkv1.Stream_STREAM_TELEMETRY)).Scan(&records, &bytes); err != nil {
		return false, fmt.Errorf("đọc hàng đợi telemetry: %w", err)
	}
	return records > uplinkcontract.MaxBatchRecords || bytes > uplinkcontract.MaxBatchPayloadBytes, nil
}
