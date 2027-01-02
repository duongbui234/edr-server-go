package updateservice_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// fault là việc xảy ra với kết nối PostgreSQL ở một lần commit.
type fault int

const (
	noFault    fault = iota // Bình thường.
	dropBefore              // Kết nối đứt trước khi COMMIT tới PostgreSQL: chưa ghi gì.
	dropAfter               // PostgreSQL đã ghi, nhưng kết nối đứt trước khi trả lời.
)

// watch là hàm được gọi trước mỗi câu sửa database và quanh mỗi lần commit. point mô tả chỗ đó.
// writing là true khi sắp commit một giao dịch có sửa dữ liệu; giao dịch chỉ lấy khoá rồi đọc
// thì false, vì số lần như vậy đổi theo số lượt soát. Kết quả khác noFault chỉ có tác dụng ở
// chỗ sắp commit.
type watch func(point string, writing bool) fault

// watchedDB mở pool tới dsn bằng đúng driver của dịch vụ, với một điểm quan sát ở mỗi lần sửa.
// Nhờ vậy test dừng tiến trình hay làm đứt kết nối ở đúng từng bước mà mã của dịch vụ không
// biết gì.
func watchedDB(dsn string, on watch) (*sql.DB, error) {
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(watchedConnector{Connector: stdlib.GetConnector(*config), on: on}), nil
}

// watchedConnector mở kết nối pgx thật rồi bọc lại.
type watchedConnector struct {
	driver.Connector
	on watch // Điểm quan sát chung của mọi kết nối.
}

// Connect mở một kết nối.
func (c watchedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &watchedConn{Conn: conn.(*stdlib.Conn), on: c.on}, nil
}

// watchedConn là một kết nối. database/sql không dùng một kết nối từ hai goroutine cùng lúc.
type watchedConn struct {
	*stdlib.Conn
	on    watch // Như trên.
	inTx  bool  // Đang trong giao dịch: câu lệnh chưa có hiệu lực tới khi commit.
	wrote bool  // Giao dịch này đã có câu sửa dữ liệu.
}

// BeginTx mở giao dịch.
func (c *watchedConn) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
	tx, err := c.Conn.BeginTx(ctx, options)
	if err != nil {
		return nil, err
	}
	c.inTx, c.wrote = true, false
	return watchedTx{Tx: tx, conn: c}, nil
}

// ExecContext chạy một câu sửa dữ liệu. Ngoài giao dịch thì chính câu đó là một lần commit.
func (c *watchedConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	words := strings.Fields(query)
	name := strings.Join(words[:min(3, len(words))], " ") // Đủ để đọc: "INSERT INTO package".
	if c.inTx {
		c.wrote = c.wrote || words[0] != "SELECT" // SELECT pg_advisory_xact_lock không sửa gì.
		c.on(name, false)
		return c.Conn.ExecContext(ctx, query, args)
	}
	var result driver.Result
	c.wrote = true
	err := c.commit(name, func() error {
		var err error
		result, err = c.Conn.ExecContext(ctx, query, args)
		return err
	})
	return result, err
}

// commit chạy work, là lời gọi làm PostgreSQL ghi hẳn, và làm đứt kết nối khi được bảo.
func (c *watchedConn) commit(name string, work func() error) error {
	wanted := c.on("trước "+name, c.wrote)
	if wanted == dropBefore {
		c.cut() // work ở dưới sẽ gặp lỗi mạng thật.
	}
	err := work()
	if err != nil {
		return err
	}
	if wanted == dropAfter {
		c.cut()
		return io.ErrUnexpectedEOF // Đúng lỗi khi server đóng kết nối lúc đang chờ trả lời.
	}
	c.on("sau "+name, false)
	return nil
}

// cut cắt đường mạng tới PostgreSQL mà không chào, như khi rút dây.
func (c *watchedConn) cut() {
	_ = c.Conn.Conn().PgConn().Conn().Close()     // Đóng socket trước để lời chào của Close ở dưới không tới nơi.
	_ = c.Conn.Conn().Close(context.Background()) // Để pool biết mà bỏ kết nối này.
}

// watchedTx là một giao dịch.
type watchedTx struct {
	driver.Tx
	conn *watchedConn // Kết nối giữ giao dịch này.
}

// Commit kết thúc giao dịch.
func (tx watchedTx) Commit() error {
	tx.conn.inTx = false
	return tx.conn.commit("commit", tx.Tx.Commit)
}

// Rollback bỏ giao dịch.
func (tx watchedTx) Rollback() error {
	tx.conn.inTx = false
	return tx.Tx.Rollback()
}
