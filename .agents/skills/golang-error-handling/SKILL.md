---
name: golang-error-handling
description: Dùng trước khi viết hoặc sửa code Go trả, bọc, so khớp hoặc ghi log lỗi. Bọc bằng %w, errors.Is và As, lỗi sentinel, chỉ xử lý mỗi lỗi một lần.
license: MIT
metadata:
  upstream: samber/cc-skills-golang@545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf
---

# Go Error Handling Best Practices

## Quy ước của repo này

Phần này thắng khi khác với phần chung bên dưới. `CODING_STANDARDS.md` và ADR thắng cả hai.

- Thông điệp lỗi và log viết tiếng Việt, chữ đầu viết thường, không chấm cuối: `fmt.Errorf("mở PostgreSQL: %w", err)`.
- Log lỗi ở khoá `"err"`, qua `*slog.Logger` được truyền vào, dùng bản có context (`log.WarnContext(ctx, …)`) để dòng log có `trace_id`.
- Lỗi đi ra khỏi service qua gRPC tạo bằng `internal/platform/rpcerr`; chi tiết lỗi kho chỉ nằm trong log của service.
- Trước khi trả lỗi cho vòng thử lại, tách lỗi vĩnh viễn khỏi lỗi tạm thời (`CODING_STANDARDS.md`, "Thử lại và consumer").
- `_ =` chỉ dùng khi đã có lỗi khác để trả, kèm chú thích lý do: `_ = db.Close() // đã có lỗi ping để trả`.
- Nhánh lỗi cũng phải `clear` bí mật dạng rõ đã nhận.
- Chỉ dùng thư viện chuẩn; không thêm thư viện lỗi bên ngoài.

## Best Practices Summary

- **Returned errors MUST always be checked** — NEVER discard with `_`
- **Errors MUST be wrapped with context** using `fmt.Errorf("{context}: %w", err)`
- **Error strings MUST be lowercase**, without trailing punctuation
- **Use `%w` internally, `%v` at system boundaries** to control error chain exposure
- **MUST use `errors.Is` for sentinel matching and `errors.As`/`errors.AsType` for typed chain inspection** instead of direct comparison or bare type assertions. Prefer `errors.AsType[T](err)` when `T` implements `error`; use `errors.As(err, &target)` for non-error interface targets.
- **SHOULD use `errors.Join`** (Go 1.20+) to combine independent errors
- **Errors MUST be either logged OR returned**, NEVER both (single handling rule)
- **Use sentinel errors** for expected conditions, custom types for carrying data
- **NEVER use `panic` for expected error conditions** — reserve for truly unrecoverable states
- **SHOULD use `slog`** (Go 1.21+) for structured error logging — not `fmt.Println` or `log.Printf`
- **Log HTTP requests** with structured middleware capturing method, path, status, and duration
- **Use log levels** to indicate error severity
- **Never expose technical errors to users** — translate internal errors to user-friendly messages, log technical details separately
- **Keep log grouping low-cardinality** — at logging/APM boundaries, keep message templates stable and attach IDs, paths, line numbers, and counts as structured attributes. Error values may include useful operational context, but avoid putting high-cardinality data into the stable log message used for grouping.

## Detailed Reference

- **[Error Creation](./references/error-creation.md)** — How to create errors that tell the story: error messages should be lowercase, no punctuation, and describe what happened without prescribing action. Covers sentinel errors (one-time preallocation for performance), custom error types (for carrying rich context), and the decision table for which to use when.

- **[Error Wrapping and Inspection](./references/error-wrapping.md)** — Why `fmt.Errorf("{context}: %w", err)` beats `fmt.Errorf("{context}: %v", err)` (chains vs concatenation). How to inspect chains with `errors.Is`, `errors.As`, and Go 1.26+ `errors.AsType` for type-safe error handling, and `errors.Join` for combining independent errors.

- **[Error Handling Patterns and Logging](./references/error-handling.md)** — The single handling rule: errors are either logged OR returned, NEVER both (prevents duplicate logs cluttering aggregators). Panic/recover design.
