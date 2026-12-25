package apigateway_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// TestGetMachineScanFields kiểm hai trường của lệnh quét trong chi tiết Máy (LLD 9.3 mục
// 6.5): có hỗ trợ quét không, và lần quét gần nhất. Agent Management bản cũ không gửi hai
// trường này thì Máy hiện là chưa hỗ trợ và chưa có báo cáo quét.
func TestGetMachineScanFields(t *testing.T) {
	finished := timestamppb.New(time.Date(2026, 12, 25, 7, 41, 52, 0, time.UTC))
	for _, tt := range []struct {
		name     string
		machine  *am.GetMachineResponse
		supports bool
		lastScan string
	}{
		{"quét theo lệnh", &am.GetMachineResponse{Machine: &am.Machine{}, SupportsScan: true, LastScan: &am.LastScan{
			FinishedAt: finished, NumFiles: 48213, NumDetections: 1, Source: "command", CommandId: sampleCommandID,
		}}, true, `{"finished_at":"2026-12-25T07:41:52Z","num_files":48213,"num_detections":1,"source":"command","command_id":"` + sampleCommandID + `"}`},
		{"không có mã lệnh", &am.GetMachineResponse{Machine: &am.Machine{}, SupportsScan: true, LastScan: &am.LastScan{
			FinishedAt: finished, Source: "unknown",
		}}, true, `{"finished_at":"2026-12-25T07:41:52Z","num_files":0,"num_detections":0,"source":"unknown","command_id":null}`},
		{"Agent Management bản cũ", &am.GetMachineResponse{Machine: &am.Machine{}}, false, `null`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := alertGateway(t, "machines.read", nil, &machineClient{machine: tt.machine})("/api/v1/machines/" + sampleMachineID)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var body struct {
				SupportsScan *bool           `json:"supports_scan"`
				LastScan     json.RawMessage `json:"last_scan"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.NotNil(t, body.SupportsScan)
			require.Equal(t, tt.supports, *body.SupportsScan)
			require.JSONEq(t, tt.lastScan, string(body.LastScan))
		})
	}
}
