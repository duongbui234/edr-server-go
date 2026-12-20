package identityaccess_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/identityaccess"
)

// TestReadChecksOfOneSessionRunTogether kiểm Check của các tuyến GET trong
// cùng một phiên không chờ nhau (lượt sửa cuối Phase 2 mục 11). Một trang
// Console gửi cùng lúc vài GET (danh sách, tình trạng thu thập, phiên…), mỗi
// GET là một Check. Trước đây Check khoá hàng phiên bằng FOR UPDATE nên các
// Check đó xếp hàng: Check sau chờ Check trước commit. Khoá hàng ghi WAL nên
// mỗi commit phải chờ đĩa; khi máy nghẽn I/O, tổng thời gian chờ vượt hạn 5
// giây của API Gateway và trang nhận 503 (make check lượt 1 của ticket 14:
// IAM ghi "lỗi hệ thống khi kiểm phiên", lỗi context).
//
// Ca 1: giao dịch khác đang giữ khoá đọc hàng phiên (như một Check GET khác
// của cùng phiên đang chờ commit). Check GET phải xong trong 2 giây.
// Ca 2: tám Check GET song song sau hạn idle đều nhận SESSION_INVALID, không
// lỗi hệ thống (không deadlock khi nhiều giao dịch cùng kết thúc phiên), và
// chỉ một bằng chứng session.expire được ghi.
func TestReadChecksOfOneSessionRunTogether(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Second)
	var offset atomic.Int64
	c := startAdminTestConsoleWithClock(t, func() time.Time {
		return start.Add(time.Duration(offset.Load()))
	})
	ctx := t.Context()
	admin := c.login(t, "primary", "primary-password")
	token, err := base64.RawURLEncoding.DecodeString(admin.cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(token)
	// check gọi Check cho GET danh sách sự kiện, tuyến chỉ đọc.
	check := func(ctx context.Context) (*iam.CheckResponse, error) {
		return c.rpc.Check(ctx, &iam.CheckRequest{Session: &iam.SessionRequest{
			SessionToken: token, Ip: "127.0.0.1", Method: "GET", RouteTemplate: events.EventsPath, RequestId: uuid.NewString(),
		}})
	}

	// Ca 1: owner giữ khoá đọc hàng phiên tới khi test rollback.
	held, err := c.owner.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Rollback() }()
	if _, err := held.ExecContext(ctx, `SELECT 1 FROM iam_sessions WHERE token_digest = $1 FOR SHARE`, digest[:]); err != nil {
		t.Fatal(err)
	}
	callCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	reply, err := check(callCtx)
	cancel()
	if err != nil || reply.GetDecision() != iam.CheckDecision_CHECK_DECISION_ALLOWED {
		t.Fatalf("Check GET phải xong trong 2 giây khi Check đọc khác của cùng phiên đang giữ khoá: %v %v", reply, err)
	}
	if err := held.Rollback(); err != nil {
		t.Fatal(err)
	}

	// Ca 2: qua hạn idle mặc định 30 phút.
	offset.Store(int64(31 * time.Minute))
	type result struct {
		reply *iam.CheckResponse
		err   error
	}
	results := make(chan result, 8)
	for range 8 {
		go func() {
			reply, err := check(ctx)
			results <- result{reply, err}
		}()
	}
	for range 8 {
		got := <-results
		if got.err != nil || got.reply.GetDecision() != iam.CheckDecision_CHECK_DECISION_SESSION_INVALID {
			t.Fatalf("Check sau hạn idle phải trả SESSION_INVALID, không lỗi hệ thống: %v %v", got.reply, got.err)
		}
	}
	var reason string
	if err := c.owner.QueryRowContext(ctx, `SELECT end_reason FROM iam_sessions WHERE token_digest = $1`, digest[:]).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if reason != "idle_timeout" {
		t.Fatalf("end_reason = %q, muốn idle_timeout", reason)
	}
	if n := c.auditCount(t, "session.expire", identityaccess.Name, admin.userID); n != 1 {
		t.Fatalf("có %d bằng chứng session.expire, muốn đúng 1", n)
	}
}
