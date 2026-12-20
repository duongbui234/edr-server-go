package agentmanagement

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// errReceiveHeld là lỗi trả cho Gateway khi phần chưa xác nhận của một lời
// gọi giao khoảng chặn sau khôi phục (06.1 Q50 bước 2). Giao dịch của lời gọi
// đã bị rollback; Gateway trả Reject RETRY_LATER, phiên vẫn mở.
var errReceiveHeld = agentmanagementcontract.UplinkError(codes.FailedPrecondition,
	am.UplinkErrorReason_UPLINK_ERROR_REASON_RECEIVE_HELD, "phần chưa xác nhận nằm trong phạm vi chặn sau khôi phục")

// checkReceiveHold kiểm khoảng from..to của một luồng có giao khoảng chặn
// nào trong agent_receive_hold không (06.1 "Mất dữ liệu giữ chỗ sau khôi phục
// (Q50)" bước 2). ReserveUplink, CommitUplink và khai báo khoảng gọi hàm này
// sau khi đã khoá mốc của luồng (lockUplink), trước khi thêm chỗ giữ, dời mốc
// hay xoá chỗ giữ. Lệnh đối soát khoá epoch và mốc trước khi khoá hàng chặn,
// nên không thu hẹp phạm vi giữa lúc kiểm và lúc ghi. Chỉ đọc: runtime không
// có quyền sửa bảng chặn.
//
// Tham số:
//   - ctx:      hạn chờ của RPC.
//   - tx:       giao dịch đang giữ khoá mốc.
//   - agentID:  Agent của phiên.
//   - stream:   luồng của lời gọi; khoảng chặn luồng khác không áp dụng.
//   - epoch:    queue_epoch của lời gọi; khoảng có epoch NULL áp dụng cho
//     mọi epoch của luồng.
//   - from, to: toàn bộ phần chưa xác nhận, from ≤ to.
//
// Trả errReceiveHeld khi có khoảng giao (đầu mỗi khoảng không vượt cuối
// khoảng kia); UNAVAILABLE khi database lỗi; nil khi không bị chặn. Hai lỗi
// đầu đều để phía gọi rollback cả giao dịch.
func (s *service) checkReceiveHold(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, stream uplink.Stream, epoch []byte, from, to int64) error {
	var held bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM agent_receive_hold
		  WHERE agent_id = $1 AND stream = $2
		    AND (queue_epoch IS NULL OR queue_epoch = $3)
		    AND first_seq <= $5 AND last_seq >= $4)`,
		agentID, int32(stream), epoch, from, to).Scan(&held)
	switch {
	case err != nil:
		return uplinkUnavailable(ctx, s)
	case held:
		return errReceiveHeld
	}
	return nil
}
