package agentmanagement

import (
	"context"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// GetReceiveGapCounts đếm khoảng thiếu theo nhóm hiện tại của từng bản cài.
// req mang actor do IAM cấp qua Gateway. Sai phạm vi trả 403, lỗi đọc trả 503.
func (s *administrationService) GetReceiveGapCounts(ctx context.Context, req *am.GetReceiveGapCountsRequest) (*am.GetReceiveGapCountsResponse, error) {
	scope, err := authorizeMachineRead(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	// Chỉ đếm các hàng được phép ngay trong SQL. Ép sang numeric trước khi
	// cộng để từng khoảng lớn không làm tràn bigint.
	rows, err := s.db.QueryContext(ctx, `
		SELECT g.kind, count(*),
		       COALESCE(sum(COALESCE(g.dropped_records::numeric, g.last_seq::numeric - g.first_seq + 1)), 0),
		       count(*) FILTER (WHERE g.dropped_records IS NULL AND g.last_seq IS NULL)
		  FROM agent_receive_gap g JOIN agent a USING (agent_id)
		 WHERE $1 OR a.group_id = ANY($2::uuid[])
		 GROUP BY g.kind ORDER BY g.kind`, scope.all, scope.groups)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = rows.Close() }()

	out := &am.GetReceiveGapCountsResponse{}
	for rows.Next() {
		count := &am.ReceiveGapCount{}
		if err := rows.Scan(&count.Kind, &count.Gaps, &count.KnownRecords, &count.UnknownGaps); err != nil {
			return nil, adminUnavailable()
		}
		out.Counts = append(out.Counts, count)
	}
	if rows.Err() != nil {
		return nil, adminUnavailable()
	}
	return out, nil
}
