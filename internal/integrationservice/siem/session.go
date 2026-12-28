package siem

import (
	"context"
	"time"
)

// graceSession bọc phiên giữ khoá để kết nối của nó còn dùng được lúc dịch vụ dừng, khi lần
// đóng sạch cuối còn phải ghi vào kho (06.22 mục 6.3).
//
// Không bọc thì mất kết nối đó: pgx báo "context đã huỷ từ trước" là kết nối hỏng
// (driver.ErrBadConn), nên database/sql đóng luôn kết nối đang giữ khoá; context bị huỷ giữa
// lúc câu đang chạy thì pgx cũng đóng kết nối. Sau đó Confirm hỏng, và mỗi lần triển khai để
// lại dòng "chưa xác nhận" dù SIEM đã nhận đủ.
//
// Vì vậy: ctx đã huỷ thì không chạy câu mới, chỉ trả lỗi của ctx và không đụng kết nối; câu
// đang chạy lúc ctx bị huỷ được thêm tối đa grace rồi mới bị bỏ, nên kho treo không giữ dịch
// vụ lại mãi.
//
// Viết đủ từng phương thức thay vì nhúng Session: thêm phương thức vào Session mà quên ở đây
// thì không biên dịch được, chứ không lặng lẽ đi qua phần bọc.
type graceSession struct {
	inner Session       // Phiên thật của kho, đi trên kết nối đang giữ khoá.
	grace time.Duration // Thời gian thêm cho câu đang chạy; hold lấy một phần tư ngân sách dừng.
}

// run chạy query (một câu hay một giao dịch trên kết nối giữ khoá) theo quy tắc ở trên. ctx
// là context của bên gọi; trả lỗi của ctx khi nó đã huỷ, ngược lại trả lỗi của query.
func (g graceSession) run(ctx context.Context, query func(call context.Context) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	call, cancel := detach(ctx, g.grace)
	defer cancel()
	return query(call)
}

// Unlinked là Session.Unlinked đi qua run.
func (g graceSession) Unlinked(ctx context.Context, at time.Time) error {
	return g.run(ctx, func(call context.Context) error { return g.inner.Unlinked(call, at) })
}

// Load là Session.Load đi qua run.
func (g graceSession) Load(ctx context.Context) (state State, err error) {
	err = g.run(ctx, func(call context.Context) (failed error) {
		state, failed = g.inner.Load(call)
		return failed
	})
	return state, err
}

// Apply là Session.Apply đi qua run.
func (g graceSession) Apply(ctx context.Context, at time.Time, stop Stop) error {
	return g.run(ctx, func(call context.Context) error { return g.inner.Apply(call, at, stop) })
}

// Window là Session.Window đi qua run.
func (g graceSession) Window(ctx context.Context) (window Window, err error) {
	err = g.run(ctx, func(call context.Context) (failed error) {
		window, failed = g.inner.Window(call)
		return failed
	})
	return window, err
}

// Confirm là Session.Confirm đi qua run.
func (g graceSession) Confirm(ctx context.Context, at time.Time, next map[int32]int64, keep time.Duration) error {
	return g.run(ctx, func(call context.Context) error { return g.inner.Confirm(call, at, next, keep) })
}

// Reset là Session.Reset đi qua run.
func (g graceSession) Reset(ctx context.Context, at time.Time, reset Reset) error {
	return g.run(ctx, func(call context.Context) error { return g.inner.Reset(call, at, reset) })
}

// Commit là Session.Commit đi qua run.
func (g graceSession) Commit(ctx context.Context, batch Batch) (moved bool, err error) {
	err = g.run(ctx, func(call context.Context) (failed error) {
		moved, failed = g.inner.Commit(call, batch)
		return failed
	})
	return moved, err
}

// Connected là Session.Connected đi qua run.
func (g graceSession) Connected(ctx context.Context, at time.Time) error {
	return g.run(ctx, func(call context.Context) error { return g.inner.Connected(call, at) })
}

// Disconnected là Session.Disconnected đi qua run.
func (g graceSession) Disconnected(ctx context.Context, at time.Time, code string) error {
	return g.run(ctx, func(call context.Context) error { return g.inner.Disconnected(call, at, code) })
}

// Heartbeat là Session.Heartbeat đi qua run.
func (g graceSession) Heartbeat(ctx context.Context, at time.Time) error {
	return g.run(ctx, func(call context.Context) error { return g.inner.Heartbeat(call, at) })
}

// Close nhả khoá; không có context nên đi thẳng.
func (g graceSession) Close() { g.inner.Close() }
