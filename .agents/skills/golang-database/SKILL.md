---
name: golang-database
description: Dùng trước khi viết hoặc sửa truy vấn PostgreSQL trong Go. Tham số hoá, quét kết quả, transaction, khoá dòng, SQLSTATE, pool, phân trang.
license: MIT
metadata:
  upstream: samber/cc-skills-golang@545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf
---

# Go Database Best Practices

## Quy ước của repo này

Phần này thắng khi khác với phần chung bên dưới. `CODING_STANDARDS.md` và ADR thắng cả hai.

- Thư viện: `database/sql` với driver pgx, mở qua `internal/platform/postgres` (giới hạn pool đặt ở đó). Quét bằng `Scan` tường minh; không thêm sqlx hay ORM.
- Đổi schema theo skill `database-migrations`. Role runtime tách với role migration (ADR 0009): câu truy vấn đụng bảng hay cột mới cần `GRANT` trong migration.
- Mỗi service có database riêng (ADR 0002); lấy dữ liệu của container khác qua gRPC.
- Phân loại lỗi trước khi thử lại: SQLSTATE lớp 22 và 23 là lỗi vĩnh viễn, thử lại không giúp gì (`CODING_STANDARDS.md`, "Thử lại và consumer").
- Giờ lấy từ `clock_timestamp()` là giờ của máy khác: so với giờ tiến trình thì phải có dung sai (`CODING_STANDARDS.md`, "Thời gian giữa nhiều máy").
- Kiểm SQL bằng PostgreSQL thật trong `test/integration/` (testcontainers), không dùng sqlmock.

## Best Practices Summary

- Queries MUST use parameterized placeholders — NEVER concatenate user input into SQL strings
- Context MUST be passed to all database operations — use `*Context` method variants (`QueryContext`, `ExecContext`, `QueryRowContext`)
- `sql.ErrNoRows` MUST be handled explicitly — distinguish "not found" from real errors using `errors.Is`
- Rows MUST be closed after iteration — `defer rows.Close()` immediately after `QueryContext` calls
- NEVER use `db.Query` for statements that don't return rows — `Query` returns `*Rows` which must be closed; if you forget, the connection leaks back to the pool. Use `db.Exec` instead
- **Use transactions for multi-statement operations** — wrap related writes in `BeginTx`/`Commit`
- **Use `SELECT ... FOR UPDATE`** when reading data you intend to modify — prevents race conditions
- **Set custom isolation levels** when default READ COMMITTED is insufficient (e.g., serializable for financial operations)
- **Handle NULLable columns** with pointer fields (`*string`, `*int`) or `sql.NullXxx` types
- Connection pool MUST be bounded — `SetMaxOpenConns`, `SetMaxIdleConns`, `SetConnMaxLifetime`, `SetConnMaxIdleTime`
- **Batch operations in reasonable sizes** — not row-by-row (too many round trips), not millions at once (locks and memory)
- **Avoid hidden SQL features** — do not rely on triggers, views, materialized views, stored procedures, or row-level security in application code

## Parameterized Queries

```go
// ✗ VERY BAD — SQL injection vulnerability
query := fmt.Sprintf("SELECT * FROM users WHERE email = '%s'", email)

// ✓ Good — parameterized (PostgreSQL)
var user User
err := db.QueryRowContext(ctx, "SELECT id, name, email FROM users WHERE email = $1", email).
    Scan(&user.ID, &user.Name, &user.Email)
```

### Dynamic IN clauses

Pass the slice as one array parameter; the pgx driver encodes Go slices as PostgreSQL arrays:

```go
rows, err := db.QueryContext(ctx, "SELECT id, name FROM users WHERE id = ANY($1)", ids)
```

### Dynamic column names

Never interpolate column names from user input. Use an allowlist:

```go
allowed := map[string]bool{"name": true, "email": true, "created_at": true}
if !allowed[sortCol] {
    return fmt.Errorf("invalid sort column: %s", sortCol)
}
query := fmt.Sprintf("SELECT id, name, email FROM users ORDER BY %s", sortCol)
```

## NULLable Columns

Scan NULLable columns into pointers (`*string`, `*time.Time`) or `sql.Null[T]`. Use `COALESCE` in SQL only when the caller treats NULL and the default the same.

## Error Handling

```go
func GetUser(ctx context.Context, db *sql.DB, id string) (*User, error) {
    var user User

    err := db.QueryRowContext(ctx, "SELECT id, name FROM users WHERE id = $1", id).
        Scan(&user.ID, &user.Name)
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            return nil, ErrUserNotFound // translate to domain error
        }
        return nil, fmt.Errorf("querying user %s: %w", id, err)
    }

    return &user, nil
}
```

### Always close rows

```go
rows, err := db.QueryContext(ctx, "SELECT id, name FROM users")
if err != nil {
    return fmt.Errorf("querying users: %w", err)
}
defer rows.Close() // prevents connection leaks

for rows.Next() {
    // ...
}
if err := rows.Err(); err != nil { // always check after iteration
    return fmt.Errorf("iterating users: %w", err)
}
```

### Common database error patterns

| Error | How to detect | Action |
| --- | --- | --- |
| Row not found | `errors.Is(err, sql.ErrNoRows)` | Return domain error |
| Unique constraint | `errors.As` into `*pgconn.PgError`, code `23505` | Return conflict error |
| Connection refused | `err != nil` on `db.PingContext` | Fail fast, log, retry with backoff |
| Serialization failure | PostgreSQL error code `40001` | Retry the entire transaction |
| Context canceled | `errors.Is(err, context.Canceled)` | Stop processing, propagate |

## Context Propagation

Always use the `*Context` method variants to propagate deadlines and cancellation:

```go
// ✗ Bad — no context, query runs until completion even if client disconnects
db.Query("SELECT ...")

// ✓ Good — respects context cancellation and timeouts
db.QueryContext(ctx, "SELECT ...")
```

## Transactions, Isolation Levels, and Locking

For transaction patterns, isolation levels, `SELECT FOR UPDATE`, and locking variants, see [Transactions](./references/transactions.md).

## Deep Dives

- **[Transactions](./references/transactions.md)** — Transaction boundaries, isolation levels, deadlock prevention, `SELECT FOR UPDATE`
- **[Database Performance](./references/performance.md)** — Pool sizing, batches, cursor pagination, indexes, query tips
