// Package tracing bật trace phân tán OpenTelemetry cho service.
//
// Trace ghi lại một yêu cầu đi qua những service nào, mỗi bước mất bao lâu
// (ví dụ agent gửi lô → Agent Gateway → Agent Management). Package đặt tên
// "tracing", không đặt "telemetry", vì trong EDR Server "telemetry" là dữ liệu
// agent gửi lên (GLOSSARY.md).
package tracing

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc" // gửi trace qua OTLP/gRPC
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0" // tên thuộc tính chuẩn, ví dụ service.name
)

// Setup cấu hình OpenTelemetry cho toàn tiến trình.
//
// Tham số:
//   - ctx:      context lúc khởi động, dùng khi tạo exporter.
//   - service:  tên service, ghi vào thuộc tính service.name của mọi span.
//   - endpoint: địa chỉ bộ thu OTLP (config.Base.OTLPEndpoint). Rỗng thì
//     không gửi trace đi đâu, nhưng vẫn bật truyền trace context giữa các
//     service để log có trace_id khi phía gọi có trace.
//
// Trả về hàm shutdown: gọi lúc tắt để gửi nốt span còn trong bộ đệm.
// Lỗi khi không tạo được exporter.
func Setup(ctx context.Context, service, endpoint string) (shutdown func(context.Context) error, err error) {
	// Propagator: cách trace context đi kèm request qua mạng (header
	// traceparent theo chuẩn W3C), để span của service sau nối được vào
	// trace của service trước.
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{}))

	if endpoint == "" {
		return func(context.Context) error { return nil }, nil
	}
	// otlptracegrpc tự đọc OTEL_EXPORTER_OTLP_ENDPOINT và các biến OTEL_* khác;
	// WithEndpointURL truyền rõ để không phụ thuộc thứ tự đọc biến.
	exp, err := otlptracegrpc.New(ctx, otlptracegrpc.WithEndpointURL(endpoint))
	if err != nil {
		return nil, fmt.Errorf("tạo OTLP exporter: %w", err)
	}
	tp := sdktrace.NewTracerProvider(
		// WithBatcher: gom span thành lô rồi gửi nền, không làm chậm request.
		sdktrace.WithBatcher(exp),
		// Resource: thông tin về tiến trình phát ra span.
		sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(service))),
	)
	otel.SetTracerProvider(tp)
	return tp.Shutdown, nil
}
