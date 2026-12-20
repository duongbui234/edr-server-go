package apigateway

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// receiveGapTimeout là hạn của lời gọi GetReceiveGapCounts khi dựng trang
// Tình trạng thu thập. Quá hạn thì receive_gaps là null (06.23 mục 3: "null
// nếu lỗi đọc") mà các chặng khác vẫn trả, nên Agent Management chậm không
// giữ cả trang. Ngắn hơn chu kỳ làm mới 30 giây của Console. Đề xuất của
// người viết, chưa chốt.
const receiveGapTimeout = 3 * time.Second

// getCollection phục vụ GET thụ động sau khi IAM kiểm phiên và quyền. Chỉ
// nhận URL cố định; lỗi từng nguồn số đo hiện riêng ở phần phụ thuộc nguồn đó.
func (g *gateway) getCollection(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" || r.ContentLength != 0 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	actor := adminActor(identity)
	out := map[string]any{
		"receive_gaps": nil, // null báo chưa đọc được phạm vi thiếu; [] là đã đọc và không có khoảng.
	}
	if g.admin != nil {
		ctx, cancel := context.WithTimeout(r.Context(), receiveGapTimeout)
		gaps, err := g.admin.GetReceiveGapCounts(ctx, &am.GetReceiveGapCountsRequest{Actor: actor})
		cancel()
		if err == nil && gaps != nil {
			counts := make([]json.RawMessage, 0, len(gaps.GetCounts()))
			for _, gap := range gaps.GetCounts() {
				counts = append(counts, collectionJSON(gap))
			}
			out["receive_gaps"] = counts
		}
	}
	// Mọi phiên đọc chặng Agent trong phạm vi nhóm của mình (LLD 9.1 mục
	// 5.2, Q28); Event Search lọc theo actor. Lỗi hay thiếu nguồn là no_data.
	var metrics *es.ReadCollectionResponse
	if g.events != nil {
		metrics, _ = g.events.ReadCollection(r.Context(), &es.ReadCollectionRequest{Actor: actor})
	}
	stages := map[string]*es.CollectionStage{"agent": metrics.GetAgent()}
	// Bỏ hẳn các trường số tổng đối với mọi phiên giới hạn nhóm, kể cả không
	// có nhóm, dù Event Search có trả: số tổng gộp mọi nhóm.
	if actor.GetAllGroups() {
		stages["normalize"], stages["storage"], stages["dlq"] = metrics.GetNormalize(), metrics.GetStorage(), metrics.GetDlq()
	}
	for name, stage := range stages {
		if stage == nil {
			stage = &es.CollectionStage{Status: events.CollectionNoData}
		}
		out[name] = collectionJSON(stage)
	}
	writeJSON(w, http.StatusOK, out)
}

// collectionJSON giữ số nguyên 64 bit dạng chuỗi theo Protobuf JSON, để
// trình duyệt biểu diễn chính xác cả số lớn mà không làm tròn.
func collectionJSON(message proto.Message) json.RawMessage {
	data, err := (protojson.MarshalOptions{UseProtoNames: true, EmitDefaultValues: true}).Marshal(message)
	if err != nil {
		return json.RawMessage("null")
	}
	return data
}
