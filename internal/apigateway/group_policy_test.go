package apigateway_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// protoValue bọc một message để gán vào trường của message khác qua protoreflect.
func protoValue(m proto.Message) protoreflect.Value {
	return protoreflect.ValueOfMessage(m.ProtoReflect())
}

// TestGetGroupPolicyJSON kiểm phản hồi mẫu của LLD 9.3 mục 23.3; giá trị vắng là null, và nguồn ngoài
// phạm vi không lộ ID hay tên.
func TestGetGroupPolicyJSON(t *testing.T) {
	quick := &am.ScanSchedule{Mode: "quick", IsoDays: []uint32{1, 2, 3, 4, 5}, MinuteOfDay: 750}
	get := func(out *am.GetGroupPolicyResponse) string {
		w := policyDo(t, &policyClient{out: out}, http.MethodGet, policyPath, "policies.read", "")
		require.Equal(t, http.StatusOK, w.Code)
		return w.Body.String()
	}
	require.JSONEq(t, `{"version":3,"scan_schedule":{"value":null,"locked":false},
		"effective":{"value":{"mode":"quick","days":[1,2,3,4,5],"time":"12:30"},
		"source":{"group_id":"`+sampleGroup+`","name":"Kế toán","outside_scope":false},"locked_by":null},
		"saved_at":"2026-12-28T07:32:25Z","saved_by_name":"hoa"}`, get(&am.GetGroupPolicyResponse{
		Version: 3, ScanSchedule: &am.ScanScheduleSetting{}, SavedByName: "hoa",
		Effective: &am.EffectiveSchedule{Value: quick, Source: &am.GroupRef{GroupId: sampleGroup, Name: "Kế toán"}},
		SavedAt:   timestamppb.New(time.Date(2026, 12, 28, 7, 32, 25, 0, time.UTC)),
	}))
	require.JSONEq(t, `{"version":0,"scan_schedule":{"value":null,"locked":false},
		"effective":{"value":{"mode":"off"},"source":{"group_id":null,"name":null,"outside_scope":true},"locked_by":{"group_id":null,"name":null,"outside_scope":true}},
		"saved_at":null,"saved_by_name":null}`, get(&am.GetGroupPolicyResponse{
		ScanSchedule: &am.ScanScheduleSetting{},
		Effective:    &am.EffectiveSchedule{Value: &am.ScanSchedule{Mode: "off"}, Source: &am.GroupRef{OutsideScope: true}, LockedBy: &am.GroupRef{OutsideScope: true}},
	}))
	require.JSONEq(t, `{"version":0,"scan_schedule":{"value":null,"locked":false},"effective":{"value":null,"source":null,"locked_by":null},
		"saved_at":null,"saved_by_name":null}`, get(&am.GetGroupPolicyResponse{}))
}

// TestSaveGroupPolicyBody kiểm các cách viết hợp lệ của thân lưu, và mọi cách viết sai dừng ở Gateway:
// thiếu value không được hiểu thành bỏ lịch.
func TestSaveGroupPolicyBody(t *testing.T) {
	body := func(section string) string { return `{"expected_version":0,"scan_schedule":` + section + `}` }
	for name, tt := range map[string]struct {
		body string
		want *am.ScanScheduleSetting
	}{
		"kế thừa":              {body(`{"value":null,"locked":false}`), &am.ScanScheduleSetting{}},
		"khoá giá trị kế thừa": {body(`{"value":null,"locked":true}`), &am.ScanScheduleSetting{Locked: true}},
		"không quét":           {body(`{"value":{"mode":"off"},"locked":false}`), &am.ScanScheduleSetting{Value: &am.ScanSchedule{Mode: "off"}}},
		"nửa đêm":              {body(`{"value":{"mode":"full","days":[7],"time":"00:00"},"locked":false}`), &am.ScanScheduleSetting{Value: &am.ScanSchedule{Mode: "full", IsoDays: []uint32{7}}}},
		"cuối ngày":            {body(`{"value":{"mode":"full","days":[7],"time":"23:59"},"locked":false}`), &am.ScanScheduleSetting{Value: &am.ScanSchedule{Mode: "full", IsoDays: []uint32{7}, MinuteOfDay: 1439}}},
		"không gửi mục nào":    {`{"expected_version":0}`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			client := &policyClient{}
			w := policyDo(t, client, http.MethodPut, policyPath, "policies.write", tt.body)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			in, ok := client.in.(*am.SaveGroupPolicyRequest)
			require.True(t, ok)
			require.True(t, proto.Equal(tt.want, in.GetScanSchedule()), in)
		})
	}
	for name, bad := range map[string]string{
		"không phải JSON":       "lịch",
		"thiếu phiên bản":       `{"scan_schedule":{"value":null,"locked":false}}`,
		"phiên bản null":        `{"expected_version":null}`,
		"phiên bản âm":          `{"expected_version":-1}`,
		"thiếu value":           body(`{"locked":false}`),
		"thiếu locked":          body(`{"value":null}`),
		"trường lạ ở ngoài":     `{"expected_version":0,"force":true}`,
		"trường lạ trong lịch":  body(`{"value":{"mode":"off","zone":"UTC"},"locked":false}`),
		"thiếu ngày":            body(`{"value":{"mode":"quick","time":"12:30"},"locked":false}`),
		"không ngày nào":        body(`{"value":{"mode":"quick","days":[],"time":"12:30"},"locked":false}`),
		"thiếu giờ":             body(`{"value":{"mode":"quick","days":[1]},"locked":false}`),
		"giờ một chữ số":        body(`{"value":{"mode":"quick","days":[1],"time":"9:30"},"locked":false}`),
		"giờ 24:00":             body(`{"value":{"mode":"quick","days":[1],"time":"24:00"},"locked":false}`),
		"giờ có giây":           body(`{"value":{"mode":"quick","days":[1],"time":"12:30:00"},"locked":false}`),
		"không quét mà có ngày": body(`{"value":{"mode":"off","days":[1]},"locked":false}`),
		"không quét mà có giờ":  body(`{"value":{"mode":"off","time":""},"locked":false}`),
		"ngày âm":               body(`{"value":{"mode":"quick","days":[-1],"time":"12:30"},"locked":false}`),
		"lịch là chuỗi":         body(`{"value":"off","locked":false}`),
		"thân quá 8 KiB":        body(`{"value":null,"locked":false}`) + strings.Repeat(" ", 8<<10),
	} {
		t.Run(name, func(t *testing.T) {
			client := &policyClient{}
			w := policyDo(t, client, http.MethodPut, policyPath, "policies.write", bad)
			requireCommandError(t, w, http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.in)
		})
	}
}

// TestSavedPolicyJSON kiểm phản hồi của lưu và quay về, gồm danh sách nhóm mất giá trị.
func TestSavedPolicyJSON(t *testing.T) {
	impact := &am.PolicyImpact{Groups: 2, Machines: 42, UnsupportedMachines: 3, LossesDigest: "9c1e", Losses: []*am.PolicyLoss{{
		GroupId: sampleGroup, Name: "Kế toán",
		ScanSchedule: &am.ScanScheduleSetting{Locked: true, Value: &am.ScanSchedule{Mode: "full", IsoDays: []uint32{7}, MinuteOfDay: 125}},
	}}}
	want := `{"version":4,"impact":{"groups":2,"machines":42,"unsupported_machines":3,"losses":[
		{"group_id":"` + sampleGroup + `","name":"Kế toán","scan_schedule":{"value":{"mode":"full","days":[7],"time":"02:05"},"locked":true}}],"losses_digest":"9c1e"}}`
	w := policyDo(t, &policyClient{out: &am.SaveGroupPolicyResponse{Version: 4, Impact: impact}}, http.MethodPut, policyPath, "policies.write", `{"expected_version":3}`)
	require.JSONEq(t, want, w.Body.String())
	w = policyDo(t, &policyClient{out: &am.RestorePolicyVersionResponse{Version: 4, Impact: impact}}, http.MethodPost, policyPath+"/versions/2/restore", "policies.write", `{"expected_version":3}`)
	require.JSONEq(t, want, w.Body.String())
}

// TestPolicyVersionsJSON kiểm trang lịch sử và chi tiết một phiên bản.
func TestPolicyVersionsJSON(t *testing.T) {
	at := timestamppb.New(time.Date(2026, 12, 28, 7, 32, 25, 0, time.UTC))
	cleared := &am.PolicyVersion{Version: 3, CreatedAt: at, CreatedByName: "hoa", Origin: "parent_lock", Cause: &am.GroupRef{GroupId: sampleRoot, Name: "Toàn tổ chức"}}
	restored := &am.PolicyVersion{Version: 2, CreatedAt: at, CreatedByName: "lan", Origin: "restore", RestoredFrom: 1}
	w := policyDo(t, &policyClient{out: &am.ListPolicyVersionsResponse{Items: []*am.PolicyVersion{cleared, restored}, HasMore: true}}, http.MethodGet, policyPath+"/versions", "policies.read", "")
	require.Equal(t, http.StatusOK, w.Code)
	clearedBody := `"version":3,"created_at":"2026-12-28T07:32:25Z","created_by_name":"hoa","origin":"parent_lock","restored_from":null,
		"cause":{"group_id":"` + sampleRoot + `","name":"Toàn tổ chức","outside_scope":false}`
	require.JSONEq(t, `{"items":[{`+clearedBody+`},
		{"version":2,"created_at":"2026-12-28T07:32:25Z","created_by_name":"lan","origin":"restore","restored_from":1,"cause":null}],"has_more":true}`, w.Body.String())
	w = policyDo(t, &policyClient{}, http.MethodGet, policyPath+"/versions", "policies.read", "")
	require.JSONEq(t, `{"items":[],"has_more":false}`, w.Body.String())

	detail := &am.GetPolicyVersionResponse{Version: cleared, ScanSchedule: &am.ScanScheduleSetting{}, PreviousScanSchedule: &am.ScanScheduleSetting{Value: &am.ScanSchedule{Mode: "off"}}}
	w = policyDo(t, &policyClient{out: detail}, http.MethodGet, policyPath+"/versions/3", "policies.read", "")
	require.JSONEq(t, `{`+clearedBody+`,"scan_schedule":{"value":null,"locked":false},"previous_scan_schedule":{"value":{"mode":"off"},"locked":false}}`, w.Body.String())
	detail.PreviousScanSchedule = nil
	w = policyDo(t, &policyClient{out: detail}, http.MethodGet, policyPath+"/versions/3", "policies.read", "")
	require.Contains(t, w.Body.String(), `"previous_scan_schedule":null`)
}

// TestPolicyVersionRoutesRefuseBadInput kiểm số phiên bản, trang và phiên bản đang xem sai khuôn đều dừng
// ở Gateway.
func TestPolicyVersionRoutesRefuseBadInput(t *testing.T) {
	for _, tt := range []struct{ name, method, path, action, body string }{
		{"phiên bản 0", http.MethodGet, policyPath + "/versions/0", "policies.read", ""},
		{"phiên bản có số 0 ở đầu", http.MethodGet, policyPath + "/versions/03", "policies.read", ""},
		{"phiên bản là chữ", http.MethodGet, policyPath + "/versions/moi", "policies.read", ""},
		{"phiên bản quá int32", http.MethodGet, policyPath + "/versions/4294967297", "policies.read", ""},
		{"limit 0", http.MethodGet, policyPath + "/versions?limit=0", "policies.read", ""},
		{"limit 101", http.MethodGet, policyPath + "/versions?limit=101", "policies.read", ""},
		{"limit lặp", http.MethodGet, policyPath + "/versions?limit=1&limit=2", "policies.read", ""},
		{"before_version rỗng", http.MethodGet, policyPath + "/versions?before_version=", "policies.read", ""},
		{"tham số lạ", http.MethodGet, policyPath + "/versions?cursor=x", "policies.read", ""},
		{"nhóm sai dạng", http.MethodGet, groupsPath + "/KT/policy", "policies.read", ""},
		{"quay về thiếu phiên bản đang xem", http.MethodPost, policyPath + "/versions/1/restore", "policies.write", `{}`},
		{"quay về phiên bản sai", http.MethodPost, policyPath + "/versions/x/restore", "policies.write", `{"expected_version":1}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &policyClient{}
			requireCommandError(t, policyDo(t, client, tt.method, tt.path, tt.action, tt.body), http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.in)
		})
	}
}
