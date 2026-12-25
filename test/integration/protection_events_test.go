package integration

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	scan "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
)

// quarantinedItem là mã mục cách ly của tệp mẫu trong publishProtection.
const quarantinedItem = "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90"

// publishProtection ghi lên bus dùng chung những gì một Agent gửi quanh một tệp bị cách ly và một chương trình bị
// chặn (LLD 9.4 mục 8.2), mỗi luồng một lô như Agent Gateway đẩy. Có sáu sự kiện, cùng phát sinh lúc at trừ
// tiến trình cuối:
//
//   - ALERT 1: bộ quét báo phát hiện, đã cách ly tệp.
//   - SCAN 1, 2: cách ly rồi khôi phục tệp đó.
//   - SCAN 3, lô payload_version 2: một phần bản kê.
//   - TELEMETRY 1: chương trình cùng nội dung bị chặn, PID 4120.
//   - TELEMETRY 2: một phút sau, một tiến trình ghi PID 4120 là cha.
//
// hash là SHA-256 của tệp, có ở bốn sự kiện nói tới nội dung. Hàm chờ tới khi cả sáu nằm trong kho dùng chung.
func publishProtection(t *testing.T, agent, group, hash string, at time.Time) {
	t.Helper()
	requireEventNormalize(t)
	store := requireEventSink(t).store
	epoch, err := hex.DecodeString(goldenEpoch)
	require.NoError(t, err)
	// send ghi một lô của một luồng, bắt đầu từ số thứ tự first.
	send := func(topic string, stream uplink.Stream, version uint32, first int64, count uint32, batch proto.Message) {
		t.Helper()
		payload, err := proto.Marshal(batch)
		require.NoError(t, err)
		envelope := rawEnvelope(agent, group, "KT-05", epoch, time.Now().UnixMilli(), first, nil)
		envelope.Batch = &uplink.UplinkBatch{Stream: stream, FirstSeq: first, Count: count, PayloadVersion: version, Payload: payload}
		data, err := proto.Marshal(envelope)
		require.NoError(t, err)
		produceTo(t, eventBrokers, &kgo.Record{Topic: topic, Key: []byte(agent), Value: data})
	}
	ms := at.UnixMilli()
	const path = `C:\KeToan\bin\hoadon.dll`
	event := func(action scan.QuarantineEvent_Action, operation string) *scan.ScanItemV1 {
		return &scan.ScanItemV1{EventTimeUnixMs: ms, Body: &scan.ScanItemV1_QuarantineEvent{QuarantineEvent: &scan.QuarantineEvent{
			ItemId: quarantinedItem, FileName: "hoadon.dll", Action: action, Outcome: scan.QuarantineEvent_OUTCOME_SUCCESS, OperationId: operation,
			Path: path, Sha256: hash, DetectionType: "LabTrojan", Size: proto.Int64(0),
		}}}
	}
	send(rawcontract.Topic, uplink.Stream_STREAM_ALERT, 1, 1, 1, &uplink.AlertBatchV1{Events: []*uplink.AlertItemV1{{
		EventTimeUnixMs: ms, Finding: &uplink.EndpointAlertV1{Uid: "F1", DetectionType: "LabTrojan", SeverityId: 4,
			Action: uplink.EndpointAlertV1_ACTION_QUARANTINED, QuarantineItemId: quarantinedItem, File: &uplink.FileObservationV1{Path: path, Sha256: hash}},
	}}})
	send(rawcontract.ScanTopic, uplink.Stream_STREAM_SCAN, 1, 1, 2, &scan.ScanBatchV1{Events: []*scan.ScanItemV1{
		event(scan.QuarantineEvent_ACTION_ISOLATE, "O1"), event(scan.QuarantineEvent_ACTION_RESTORE, "O2"),
	}})
	send(rawcontract.ScanTopic, uplink.Stream_STREAM_SCAN, 2, 3, 1, &scan.ScanBatchV1{Events: []*scan.ScanItemV1{{
		EventTimeUnixMs: ms, Body: &scan.ScanItemV1_QuarantineInventory{QuarantineInventory: &scan.QuarantineInventoryV1{
			InventoryId: "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17", Part: 1, PartCount: 2,
			Items: []*scan.QuarantineItemV1{{ItemId: quarantinedItem, FileName: "bi-mat.dll", Sha256: hash}},
		}},
	}}})
	send(rawcontract.Topic, uplink.Stream_STREAM_TELEMETRY, 1, 1, 2, &uplink.TelemetryBatchV1{Events: []*uplink.TelemetryItemV1{
		{EventTimeUnixMs: ms, Body: &uplink.TelemetryItemV1_Process{Process: &uplink.ProcessActivityV1{
			Operation: uplink.ProcessActivityV1_OPERATION_LAUNCH_BLOCKED, Pid: 4120, CreatedTimeUnixMs: ms, CmdLine: "psexec.exe -s",
			Image:    &uplink.FileObservationV1{Path: `C:\CongCu\psexec.exe`, Sha256: hash},
			AppBlock: &uplink.AppBlockMatchV1{Kind: "sha256", Value: hash, Attempts: 4},
		}}},
		{EventTimeUnixMs: ms + 60_000, Body: &uplink.TelemetryItemV1_Process{Process: &uplink.ProcessActivityV1{
			Operation: uplink.ProcessActivityV1_OPERATION_LAUNCH, Pid: 5000, ParentPid: 4120, CreatedTimeUnixMs: ms + 60_000,
			Image: &uplink.FileObservationV1{Path: `C:\Windows\splwow64.exe`},
		}}},
	}})
	store.waitPhysicalRows(t, agent, 6, 60*time.Second)
}

// Sự kiện cách ly, bản kê và lần chạy bị chặn đi từ byte Agent gửi tới người đọc (LLD 9.4 mục 8.2): chi tiết có đủ
// trường mới và không lộ tên tệp trong bản kê, đọc theo ID biết mục cách ly, còn cây tiến trình không nhận lần chạy
// bị chặn làm cha.
func TestProtectionEventsThroughEventSearch(t *testing.T) {
	t.Parallel()
	agent, group, hash := uuid.NewString(), uuid.NewString(), randomSHA256(t)
	at := time.Now().UTC().Truncate(time.Millisecond).Add(-10 * time.Minute)
	publishProtection(t, agent, group, hash, at)

	store := requireEventSink(t).store
	srv, err := eventsearch.NewServer(store.httpURL, store.searchPassword, time.Now, 5*time.Second, nil, nil)
	require.NoError(t, err)
	actor := &am.AdminActor{UserId: uuid.NewString(), Role: "read_only", Ip: "127.0.0.1", GroupIds: []string{group}}
	read := func(query *es.ReadEventsRequest) []*es.EventItem {
		t.Helper()
		query.Actor, query.Holds = actor, noHolds()
		out, err := srv.ReadEvents(t.Context(), query)
		require.NoError(t, err)
		return out.GetItems()
	}
	listed := read(&es.ReadEventsRequest{Query: &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{AgentId: agent}}})
	require.Len(t, listed, 6)
	refs := make([]*es.EventRef, 0, len(listed))
	for _, item := range listed {
		refs = append(refs, &es.EventRef{EventId: item.GetEventId(), Time: item.GetTime()})
	}

	// details gom chi tiết theo "loại/thao tác" để đối chiếu từng sự kiện.
	type detail struct {
		ActivityID int            `json:"activity_id"`
		StatusID   int            `json:"status_id"`
		Action     int            `json:"action_id"`
		Disposal   int            `json:"disposition_id"`
		File       map[string]any `json:"file"`
		EDR        map[string]any `json:"edr"`
	}
	details := map[string]detail{}
	blockedID := ""
	for _, item := range read(&es.ReadEventsRequest{Query: &es.ReadEventsRequest_Refs{Refs: &es.EventRefs{Items: refs}}}) {
		wantItem := ""
		if class := item.GetClassUid(); class == 2004 || class == 7002 {
			wantItem = quarantinedItem
		}
		require.Equal(t, wantItem, item.GetQuarantineItemId(), "loại %d", item.GetClassUid())
		for name, query := range map[string]*es.ReadEventsRequest{
			"theo ID":         {Query: &es.ReadEventsRequest_EventId{EventId: item.GetEventId()}},
			"theo ID kèm giờ": {Query: &es.ReadEventsRequest_EventId{EventId: item.GetEventId()}, EventTime: item.GetTime()},
		} {
			one := read(query)
			require.Len(t, one, 1, name)
			require.Equal(t, wantItem, one[0].GetQuarantineItemId(), name)
			require.NotContains(t, string(one[0].GetOcsfJson()), "bi-mat", "kho không giữ tên tệp của bản kê")
			var d detail
			require.NoError(t, json.Unmarshal(one[0].GetOcsfJson(), &d))
			details[fmt.Sprintf("%d/%d/%d", item.GetClassUid(), d.ActivityID, d.StatusID)] = d
			if d.EDR["app_block"] != nil {
				blockedID = item.GetEventId()
			}
		}
	}
	file := map[string]any{"name": "hoadon.dll", "type_id": 1.0, "path": `C:\KeToan\bin\hoadon.dll`, "size": 0.0,
		"hashes": []any{map[string]any{"algorithm_id": 3.0, "value": hash}}}
	for _, key := range []string{"7002/1/1", "7002/3/1"} { // Cách ly, khôi phục.
		require.Contains(t, details, key)
		require.Equal(t, file, details[key].File, key)
		require.Equal(t, map[string]any{"item_id": quarantinedItem, "detection_type": "LabTrojan"}, details[key].EDR, key)
	}
	require.Equal(t, map[string]any{"inventory": map[string]any{"uid": "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17", "part": 1.0, "part_count": 2.0, "num_items": 1.0}},
		details["5001/2/1"].EDR)
	blocked := details["1007/1/2"]
	require.Equal(t, map[string]any{"app_block": map[string]any{"kind": "sha256", "value": hash, "attempts": 4.0}}, blocked.EDR)
	require.Equal(t, []int{2, 2}, []int{blocked.Action, blocked.Disposal})
	require.Equal(t, map[string]any{"item_id": quarantinedItem}, details["2004/1/0"].EDR)

	// SOC tìm lần chạy bị chặn bằng câu ghi trong LLD.
	found, err := srv.SearchEvents(t.Context(), &es.SearchEventsRequest{Actor: actor, Holds: noHolds(), AgentId: agent, Query: "class_uid=1007 disposition_id=2"})
	require.NoError(t, err)
	require.Len(t, found.GetPage().GetItems(), 1)
	require.Equal(t, blockedID, found.GetPage().GetItems()[0].GetEventId())

	tree := func(event string, moment time.Time) []string {
		t.Helper()
		out, err := srv.GetProcessTree(t.Context(), &es.GetProcessTreeRequest{Actor: actor, Holds: noHolds(), EventId: event, EventTime: timestamppb.New(moment)})
		require.NoError(t, err)
		return shape(out)
	}
	require.Equal(t, []string{"4120 psexec.exe cha=- unspecified bị-chặn xem"}, tree(blockedID, at))
	for _, item := range listed {
		if item.GetClassUid() == 1007 && item.GetEventId() != blockedID {
			require.Equal(t, []string{"4120 ? cha=- unspecified", "5000 splwow64.exe cha=4120 missing xem"}, tree(item.GetEventId(), at.Add(time.Minute)))
		}
	}
}
