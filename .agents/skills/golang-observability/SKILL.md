---
name: golang-observability
description: Dùng trước khi thêm hoặc sửa metric Prometheus, truy vấn PromQL, trace OpenTelemetry hay cấu hình log trong Go và deploy/prometheus. Tên metric, nhãn ít giá trị, histogram, span.
license: MIT
metadata:
  upstream: samber/cc-skills-golang@545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf
---

# Go Observability Best Practices

## Quy ước của repo này

Phần này thắng khi khác với phần chung bên dưới. `CODING_STANDARDS.md` và ADR thắng cả hai.

- Metric: tên `edr_<miền>_<việc>_<đơn vị>`, bộ đếm kết thúc bằng `_total`. Tạo bằng `prometheus.New…` rồi `MustRegister` vào registry được truyền vào; ví dụ `promauto` bên dưới đăng ký vào registry toàn cục nên không dùng ở đây.
- Nhãn không chứa ID Máy, Agent, tài khoản hay lý do dạng chữ tự do.
- Log: `internal/platform/logging` đã thêm `service`, `trace_id`, `span_id`; truyền `ctx` vào lời gọi log để có hai trường sau. Không gọi `slog` toàn cục.
- Trace: `internal/platform/tracing` dựng TracerProvider một lần cho tiến trình; chưa service nào tự tạo span. Thêm span đầu tiên là quyết định thiết kế (lấy mẫu, chi phí), nêu trong ticket trước.
- Prometheus của lab chỉ giữ metric có trong `metric_relabel_configs` của `deploy/prometheus/prometheus.yaml`; metric mới mà Event Search cần đọc phải thêm vào đó.

## Best Practices Summary

- **Use structured logging** with `log/slog` — production services MUST emit structured logs (JSON), not freeform strings
- **Choose the right log level** — Debug for development, Info for normal operations, Warn for degraded states, Error for failures requiring attention
- **Log with context** — use `slog.InfoContext(ctx, ...)` to correlate logs with traces
- **Prefer Histogram over Summary** for latency metrics — Histograms support server-side aggregation and percentile queries. Every HTTP endpoint MUST have latency and error rate metrics.
- **Keep label cardinality low** in Prometheus — NEVER use unbounded values (user IDs, full URLs) as label values
- **Track percentiles** (P50, P90, P99, P99.9) using Histograms + `histogram_quantile()` in PromQL
- **Add spans to every meaningful operation** — service methods, DB queries, external API calls, message queue operations
- **Propagate context everywhere** — context is the vehicle that carries trace_id, span_id, and deadlines across service boundaries
- **Correlate signals** — inject trace_id into logs, use exemplars to link metrics to traces
- **A feature is not done until it is observable** — declare metrics, add proper logging, create spans

## The Signals

| Signal | Question it answers | Tool | When to use |
| --- | --- | --- | --- |
| **Logs** | What happened? | `log/slog` | Discrete events, errors, audit trails |
| **Metrics** | How much / how fast? | Prometheus client | Aggregated measurements, alerting, SLOs |
| **Traces** | Where did time go? | OpenTelemetry | Request flow across services, latency breakdown |

## Detailed Guides

Each signal has a dedicated guide with full code examples, configuration patterns, and cost analysis:

- **[Structured Logging](references/logging.md)** — Why structured logging matters for log aggregation at scale. Covers `log/slog` setup, log levels (Debug/Info/Warn/Error) and when to use each, request correlation with trace IDs, context propagation with `slog.InfoContext`, request-scoped attributes, the slog ecosystem (handlers, formatters, middleware), and migration strategies from zap/logrus/zerolog.

- **[Metrics Collection](references/metrics.md)** — Prometheus client setup and the four metric types (Counter for rate-of-change, Gauge for snapshots, Histogram for latency aggregation). Deep dive: why Histograms beat Summaries (server-side aggregation, supports `histogram_quantile` PromQL), naming conventions, the PromQL-as-comments convention (write queries above metric declarations for discoverability), production-grade PromQL examples, multi-window SLO burn rate alerting, and the high-cardinality label problem (why unbounded values like user IDs destroy performance).

- **[Distributed Tracing](references/tracing.md)** — When and how to use OpenTelemetry SDK to trace request flows across services. Covers spans (creating, attributes, status recording), `otelhttp` middleware for HTTP instrumentation, error recording with `span.RecordError()`, trace sampling (why you can't collect everything at scale), propagating trace context across service boundaries, and cost optimization.

## Correlating Signals

Signals are most powerful when connected. A trace_id in your logs lets you jump from a log line to the full request trace. An exemplar on a metric links a latency spike to the exact trace that caused it.

### Metrics + Traces: Exemplars

```go
// When recording a histogram observation, attach the trace_id as an exemplar
// so you can jump from a P99 spike directly to the offending trace
obs := histogram.WithLabelValues("POST", "/orders")
if eo, ok := obs.(prometheus.ExemplarObserver); ok {
    eo.ObserveWithExemplar(duration, prometheus.Labels{"trace_id": traceID})
} else {
    obs.Observe(duration)
}
```

## Definition of Done for Observability

A feature is not production-ready until it is observable. Before marking a feature as done, verify:

- [ ] **Metrics declared** — counters for operations/errors, histograms for latencies, gauges for saturation. Each metric var has PromQL queries and alert rules as comments above its declaration.
- [ ] **Logging is proper** — structured key-value pairs with `slog`, context variants used (`slog.InfoContext`), no PII in logs, errors MUST be either logged OR returned (NEVER both).
- [ ] **Spans created** — every service method, DB query, and external API call has a span with relevant attributes, errors recorded with `span.RecordError()`.

## Common Mistakes

```go
// ✗ Bad — log AND return (error gets logged multiple times up the chain)
if err != nil {
    slog.Error("query failed", "error", err)
    return fmt.Errorf("query: %w", err)
}

// ✓ Good — return with context, log once at the top level
if err != nil {
    return fmt.Errorf("querying users: %w", err)
}
```

```go
// ✗ Bad — high-cardinality label (unbounded user IDs)
httpRequests.WithLabelValues(r.Method, r.URL.Path, userID).Inc()

// ✓ Good — bounded label values only
httpRequests.WithLabelValues(r.Method, routePattern).Inc()
```

```go
// ✗ Bad — not passing context (breaks trace propagation)
result, err := db.Query("SELECT ...")

// ✓ Good — context flows through, trace continues
result, err := db.QueryContext(ctx, "SELECT ...")
```

```go
// ✗ Bad — using Summary for latency (can't aggregate across instances)
prometheus.NewSummary(prometheus.SummaryOpts{
    Name:       "http_request_duration_seconds",
    Objectives: map[float64]float64{0.99: 0.001},
})

// ✓ Good — use Histogram (aggregatable, supports histogram_quantile)
prometheus.NewHistogram(prometheus.HistogramOpts{
    Name:    "http_request_duration_seconds",
    Buckets: prometheus.DefBuckets,
})
```
