package agentmanagement

import (
	"context"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
)

// GetUplinkHolds trả ảnh chụp một câu SELECT của mọi khoảng chặn luồng sự
// kiện (06.1 Q50 bước 2–3): API Gateway gọi trước mỗi lượt đọc kho và
// chuyển ảnh chụp cho Event Search để ẩn các số chưa được đối soát.
//
// Tham số:
//   - ctx: mang hạn từ API Gateway.
//   - _:   yêu cầu rỗng: luôn lấy toàn bộ, không lọc theo nhóm, vì Event
//     Search lọc theo phạm vi của actor sau.
//
// Trả mọi khoảng chặn với complete = true (kể cả tập rỗng), chỉ sau khi đã
// đọc xong cả tập. Lỗi UNAVAILABLE (SERVICE_UNAVAILABLE) khi đọc lỗi hoặc
// khi số khoảng vượt MaxUplinkHolds: lượt đọc kho dừng thay vì trả sự kiện
// lẽ ra phải ẩn.
func (s *administrationService) GetUplinkHolds(ctx context.Context, _ *am.GetUplinkHoldsRequest) (*am.GetUplinkHoldsResponse, error) {
	// Chỉ luồng đi vào kho sự kiện (rawcontract.EventStreams); mảng
	// smallint[] dựng từ hợp đồng để thêm luồng mới không phải sửa SQL.
	streams := make([]int16, len(rawcontract.EventStreams))
	for i, stream := range rawcontract.EventStreams {
		streams[i] = int16(stream) // #nosec G115 -- enum Stream nhỏ hơn 6
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT agent_id, stream, queue_epoch, first_seq, last_seq
		FROM agent_receive_hold WHERE stream = ANY ($2::smallint[])
		ORDER BY hold_id LIMIT $1`, contract.MaxUplinkHolds+1, streams)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = rows.Close() }()
	out := &am.GetUplinkHoldsResponse{}
	for rows.Next() {
		if len(out.Holds) == contract.MaxUplinkHolds {
			return nil, adminUnavailable()
		}
		h := &am.UplinkHold{}
		if err := rows.Scan(&h.AgentId, &h.Stream, &h.QueueEpoch, &h.FirstSeq, &h.LastSeq); err != nil {
			return nil, adminUnavailable()
		}
		out.Holds = append(out.Holds, h)
	}
	if err := rows.Err(); err != nil {
		return nil, adminUnavailable()
	}
	out.Complete = true
	return out, nil
}
