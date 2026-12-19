package agentmanagement

import (
	"context"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// GetUplinkHolds trả ảnh chụp một câu SELECT của mọi khoảng chặn luồng sự
// kiện. ctx mang hạn từ API Gateway, tham số rỗng vì không lọc theo nhóm.
// Lỗi đọc hoặc vượt ngân sách thông điệp trả Unavailable; chỉ đánh dấu
// complete sau khi đã đọc xong cả tập, kể cả tập rỗng.
func (s *administrationService) GetUplinkHolds(ctx context.Context, _ *am.GetUplinkHoldsRequest) (*am.GetUplinkHoldsResponse, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT agent_id, stream, queue_epoch, first_seq, last_seq
		FROM agent_receive_hold WHERE stream BETWEEN 1 AND 3
		ORDER BY hold_id LIMIT $1`, contract.MaxUplinkHolds+1) // Luồng TELEMETRY/ALERT/SCAN đi vào kho sự kiện.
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
