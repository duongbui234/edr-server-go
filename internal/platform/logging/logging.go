// Package logging tạo logger JSON dùng chung cho mọi service.
//
// Log có cấu trúc (JSON, mỗi dòng một bản ghi có trường tên) thay vì chuỗi tự
// do, để hệ thống gom log tìm và lọc được theo trường: service, mức, trace_id…
package logging

import (
	"context"
	"io"
	"log/slog"

	"go.opentelemetry.io/otel/trace" // đọc trace ID của request đang chạy từ context
)

// New tạo logger ghi JSON ra w.
//
// Tham số:
//   - w:       nơi ghi log; service thật truyền os.Stderr để Docker thu.
//   - service: tên service, ghi vào mọi dòng log ở trường "service" để phân
//     biệt khi log của nhiều service gom về một chỗ.
//   - level:   mức tối thiểu, lấy từ config.Base.LogLevel.
func New(w io.Writer, service string, level slog.Level) *slog.Logger {
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{
		// Level: bản ghi dưới mức này bị bỏ, không tốn chi phí ghi.
		Level: level,
	})
	return slog.New(traceHandler{h}).With("service", service)
}

// traceHandler bọc một slog.Handler và thêm trace_id, span_id vào bản ghi
// khi context của lời gọi log có span OpenTelemetry. Nhờ vậy từ một dòng log
// tìm được cả chuỗi xử lý của request đó qua nhiều service.
type traceHandler struct{ slog.Handler }

// Handle thêm trace_id, span_id (nếu có) rồi chuyển cho handler gốc.
// Chỉ có tác dụng khi gọi log kèm context: logger.InfoContext(ctx, …).
func (h traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	return h.Handler.Handle(ctx, r)
}

// WithAttrs trả handler mới có thêm các thuộc tính cố định (logger.With(...)
// gọi hàm này). Phải bọc lại kết quả trong traceHandler, nếu không logger
// tạo bằng With sẽ dùng handler gốc và mất phần thêm trace_id.
//
// Tham số:
//   - as: các thuộc tính gắn vào mọi bản ghi của logger mới.
func (h traceHandler) WithAttrs(as []slog.Attr) slog.Handler {
	return traceHandler{h.Handler.WithAttrs(as)}
}

// WithGroup trả handler mới đặt các thuộc tính sau đó vào một nhóm JSON
// lồng nhau. Bọc lại trong traceHandler vì cùng lý do với WithAttrs.
//
// Tham số:
//   - name: tên nhóm, thành khoá của object JSON lồng nhau.
func (h traceHandler) WithGroup(name string) slog.Handler {
	return traceHandler{h.Handler.WithGroup(name)}
}
