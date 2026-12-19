package agentmanagement

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// TestApplyWithRetry kiểm chính sách thử lại của consumer agent.status: lỗi
// tạm được thử lại với thời gian chờ tăng dần, lỗi dữ liệu của PostgreSQL
// (SQLSTATE lớp 22, 23) bỏ ngay, lỗi tạm kéo dài thì bỏ khi đã chờ quá
// SilenceTimeout vì quan sát cũ hơn mốc đó không còn tác dụng.
func TestApplyWithRetry(t *testing.T) {
	transient := errors.New("mất kết nối database")
	// run gọi applyWithRetry với apply trả lần lượt errs (hết danh sách thì
	// trả lỗi cuối), sleep giả ghi lại thời gian chờ thay vì ngủ thật.
	run := func(ctx context.Context, errs ...error) (calls int, sleeps []time.Duration, err error) {
		err = applyWithRetry(ctx, func() error {
			calls++
			return errs[min(calls, len(errs))-1]
		}, func(ctx context.Context, d time.Duration) error {
			sleeps = append(sleeps, d)
			return ctx.Err()
		})
		return calls, sleeps, err
	}

	t.Run("lỗi tạm thử lại tới khi thành công", func(t *testing.T) {
		calls, sleeps, err := run(t.Context(), transient, transient, nil)
		if err != nil || calls != 3 || len(sleeps) != 2 || sleeps[0] != time.Second || sleeps[1] != 2*time.Second {
			t.Fatalf("calls=%d sleeps=%v err=%v", calls, sleeps, err)
		}
	})
	for _, code := range []string{"22P02", "23505"} {
		t.Run("SQLSTATE "+code+" bỏ ngay", func(t *testing.T) {
			permanent := &pgconn.PgError{Code: code}
			calls, sleeps, err := run(t.Context(), permanent)
			if !errors.Is(err, permanent) || calls != 1 || len(sleeps) != 0 {
				t.Fatalf("calls=%d sleeps=%v err=%v", calls, sleeps, err)
			}
		})
	}
	t.Run("lỗi tạm kéo dài thì bỏ sau SilenceTimeout", func(t *testing.T) {
		_, sleeps, err := run(t.Context(), transient)
		if len(sleeps) == 0 {
			t.Fatalf("lỗi tạm không được thử lại, lỗi %v", err)
		}
		var total time.Duration
		for _, d := range sleeps {
			total += d
		}
		last := sleeps[len(sleeps)-1]
		if !errors.Is(err, transient) || total < agentpresencecontract.SilenceTimeout || total-last >= agentpresencecontract.SilenceTimeout {
			t.Fatalf("tổng chờ %v (lần cuối %v), lỗi %v", total, last, err)
		}
		for _, d := range sleeps {
			if d > maxRetryBackoff {
				t.Fatalf("một lần chờ %v vượt trần %v", d, maxRetryBackoff)
			}
		}
	})
	t.Run("huỷ ctx dừng ngay", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		calls, _, err := run(ctx, transient)
		if !errors.Is(err, context.Canceled) || calls != 1 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	})
}
