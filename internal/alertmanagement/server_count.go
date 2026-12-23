package alertmanagement

import (
	"context"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
)

// CountAlerts đếm cảnh báo trong phạm vi của actor theo trạng thái và mức độ,
// cùng số đã xử lý mà còn tiếp diễn (06.19 mục 6.3). Trả các mã lỗi như ListAlerts.
func (s *Server) CountAlerts(ctx context.Context, req *alertsv1.CountAlertsRequest) (*alertsv1.CountAlertsResponse, error) {
	who, err := newViewer(req.GetActor())
	if err != nil {
		return nil, err
	}
	filter, err := listFilter(req.GetFilter())
	if err != nil {
		return nil, err
	}
	counts, err := s.store.Count(ctx, who.scope, filter)
	if err != nil {
		return nil, s.readFailure(ctx, err)
	}
	out := &alertsv1.CountAlertsResponse{StillActive: counts.StillActive}
	for _, t := range counts.Tallies {
		out.Tallies = append(out.Tallies, &alertsv1.AlertTally{
			Status: contract.ParseStatus(t.Status), SeverityId: t.Severity, Count: t.Count,
		})
	}
	return out, nil
}
