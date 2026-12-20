package integration

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
)

// TestEventTypesThroughUplink gửi fixture tổng hợp qua mTLS, đối chiếu JSON
// chuẩn hoá với mẫu OCSF v1.4.0 ở ClickHouse và tra theo loại, ID qua Event Search.
func TestEventTypesThroughUplink(t *testing.T) {
	raw, err := os.ReadFile("testdata/event-types.json")
	require.NoError(t, err)
	var fixtures []struct {
		Name  string
		Alert bool
		Input json.RawMessage
		OCSF  map[string]any
	}
	require.NoError(t, json.Unmarshal(raw, &fixtures))

	l := startLab(t)
	id, state := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, state)
	const eventTime = 1764576001000 // Giờ tổng hợp; bộ lọc danh sách dùng giờ nhận mới.
	telemetryBatch := &uplink.TelemetryBatchV1{}
	// Phần tử đầu có đúng cấu trúc protobuf nhưng sai miền severity.
	invalidAlert := &uplink.AlertItemV1{
		EventTimeUnixMs: eventTime,
		Finding:         &uplink.EndpointAlertV1{Uid: "Lab-invalid", DetectionType: "LabDetection", SeverityId: 100, Pid: 81},
	}
	alertBatch := &uplink.AlertBatchV1{Events: []*uplink.AlertItemV1{invalidAlert}}
	for _, fixture := range fixtures {
		if fixture.Alert {
			item := &uplink.AlertItemV1{}
			require.NoError(t, protojson.Unmarshal(fixture.Input, item), fixture.Name)
			item.EventTimeUnixMs = eventTime
			alertBatch.Events = append(alertBatch.Events, item)
		} else {
			item := &uplink.TelemetryItemV1{}
			require.NoError(t, protojson.Unmarshal(fixture.Input, item), fixture.Name)
			item.EventTimeUnixMs = eventTime
			telemetryBatch.Events = append(telemetryBatch.Events, item)
		}
	}

	// Hai luồng cùng bắt đầu ở 1. Gửi sai kiểu ở ALERT trước để kiểm Gateway
	// từ chối phần tử thuộc TELEMETRY mà không lấy số của cảnh báo sắp gửi.
	const alert = uplink.Stream_STREAM_ALERT
	telemetryPayload, err := proto.Marshal(telemetryBatch)
	require.NoError(t, err)
	ack := sendRawBatch(t, session, 1, uint32(len(telemetryBatch.Events)), 1, telemetryPayload)
	require.EqualValues(t, len(telemetryBatch.Events), ack.GetAck().GetReceived().GetAckedSeq(), "Gateway trả %v", ack)

	sendAlert := func(payload []byte, count, version uint32) *uplink.GatewayFrame {
		t.Helper()
		reply, sendErr := session.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_Batch{Batch: &uplink.UplinkBatch{
			Stream: alert, FirstSeq: 1, Count: count, PayloadVersion: version, Payload: payload,
		}}})
		require.NoError(t, sendErr)
		return reply
	}
	rejected := sendAlert(telemetryPayload, uint32(len(telemetryBatch.Events)), 1)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_INVALID_BATCH, rejected.GetReject().GetCode())
	alertPayload, err := proto.Marshal(alertBatch)
	require.NoError(t, err)
	rejected = sendAlert(alertPayload, uint32(len(alertBatch.Events)), 2)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION, rejected.GetReject().GetCode())
	dlqFrom := dlqTopicEnd(t)
	ack = sendAlert(alertPayload, uint32(len(alertBatch.Events)), 1)
	require.Equal(t, alert, ack.GetAck().GetReceived().GetStream(), "Gateway trả %v", ack)
	require.EqualValues(t, len(alertBatch.Events), ack.GetAck().GetReceived().GetAckedSeq())

	rawEnd := rawTopicEndNow(t) // Ack xác nhận cả hai lô đã lên broker.
	requireEventNormalize(t)
	waitNormalizeProcessed(t, rawEnd)
	shared := requireEventSink(t)
	shared.store.waitPhysicalRows(t, id.AgentID, len(fixtures), 45*time.Second)
	rows := shared.store.storedRows(t, id.AgentID)
	require.Len(t, rows, len(fixtures))
	// DLQ giữ số và byte của phần tử lỗi, còn cảnh báo sau nó giữ record_seq 2.
	dead := deadLetters(t, id.AgentID, dlqFrom)
	require.Len(t, dead, 1)
	headers := recordHeaders(t, dead[0])
	require.Equal(t, "INVALID_EVENT_FIELD", headers[normcontract.HeaderErrorCode])
	require.Equal(t, "0", headers[normcontract.HeaderItemIndex])
	require.Equal(t, "1", headers[normcontract.HeaderRecordSeq])
	expected, err := proto.Marshal(invalidAlert)
	require.NoError(t, err)
	require.Equal(t, expected, elementAt(t, dead[0].Value, 0))
	now := time.Now().UTC() // Cùng ngày với TTL vật lý của ClickHouse.
	search, err := eventsearch.NewServer(shared.store.httpURL, shared.store.searchPassword, func() time.Time { return now }, 5*time.Second, nil, nil)
	require.NoError(t, err)
	req := &es.ReadEventsRequest{
		Actor: &am.AdminActor{UserId: uuid.NewString(), Role: "read_only", Ip: "127.0.0.1", GroupIds: []string{rows[0].GroupID}},
		Holds: &am.GetUplinkHoldsResponse{Complete: true},
	}
	idsByClass := make(map[uint32][]string)
	for i, fixture := range fixtures {
		row := rows[i] // storedRows sắp theo luồng rồi record_seq như thứ tự fixture.
		t.Run(fixture.Name, func(t *testing.T) {
			received, err := time.Parse(clickhouseTimeLayout, row.ReceivedAt)
			require.NoError(t, err)
			retention, stream := 7*24*time.Hour, "TELEMETRY"
			if fixture.Alert {
				retention, stream = 90*24*time.Hour, "ALERT"
				require.EqualValues(t, 2, row.RecordSeq)
			}
			require.Equal(t, stream, row.Stream)
			require.Equal(t, formatStoreTime(received.Add(retention)), row.ExpiresAt)
			require.EqualValues(t, fixture.OCSF["class_uid"], row.ClassUID)

			var actual map[string]any
			require.NoError(t, json.Unmarshal([]byte(row.Raw), &actual))
			want := fixture.OCSF
			want["time"] = float64(eventTime)
			metadata, _ := want["metadata"].(map[string]any)
			if metadata == nil {
				metadata = make(map[string]any)
			}
			metadata["version"] = "1.4.0"
			metadata["product"] = map[string]any{"name": "EDR Agent", "vendor_name": "EDR Server"}
			want["metadata"] = metadata
			require.Equal(t, map[string]any{"hostname": row.Hostname, "type_id": float64(0)}, actual["device"])
			delete(actual, "device") // Chi tiết trả hostname riêng.
			provenance, ok := actual["edr"].(map[string]any)
			require.True(t, ok)
			require.Equal(t, row.EventID, provenance["event_id"])
			require.Equal(t, id.AgentID, provenance["agent_id"])
			require.Equal(t, stream, provenance["stream"])
			for _, key := range []string{"event_id", "agent_id", "group_id", "stream", "queue_epoch", "record_seq", "received_at"} {
				delete(provenance, key)
			}
			if _, ok := want["edr"]; !ok {
				want["edr"] = map[string]any{} // Phép chiếu giữ đối tượng rỗng khi không có trường công khai.
			}
			require.Equal(t, want, actual)

			req.Query = &es.ReadEventsRequest_EventId{EventId: row.EventID}
			detail, err := search.ReadEvents(t.Context(), req)
			require.NoError(t, err)
			require.Len(t, detail.GetItems(), 1)
			var projected map[string]any
			require.NoError(t, json.Unmarshal(detail.GetItems()[0].GetOcsfJson(), &projected))
			require.Equal(t, want, projected, "chi tiết chỉ trả những trường OCSF cho phép")
		})
		idsByClass[row.ClassUID] = append(idsByClass[row.ClassUID], row.EventID)
	}

	for class, ids := range idsByClass {
		req.Query = &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{AgentId: id.AgentID, ClassUid: class, TimeBasis: "received"}}
		list, err := search.ReadEvents(t.Context(), req)
		require.NoError(t, err)
		var got []string
		for _, item := range list.GetItems() {
			got = append(got, item.GetEventId())
			require.Equal(t, class, item.GetClassUid())
		}
		require.ElementsMatch(t, ids, got, "lọc theo class_uid %d", class)
	}
}
