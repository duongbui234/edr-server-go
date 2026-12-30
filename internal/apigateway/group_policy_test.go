package apigateway_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// protoValue bọc một message để gán vào trường của message khác qua protoreflect.
func protoValue(m proto.Message) protoreflect.Value {
	return protoreflect.ValueOfMessage(m.ProtoReflect())
}

// emptyListsJSON là phần hai danh sách trong phản hồi xem policy khi chưa nhóm nào đặt gì: mảng rỗng, không null.
const emptyListsJSON = `"scan_exclusions":{"entries":[],"locked":false},"app_blocks":{"entries":[],"locked":false},
		"effective_exclusions":{"entries":[],"locked_by":null},"effective_blocks":{"entries":[],"locked_by":null},"lists_over_limit":false,
		"agent_version":null,"effective_agent_version":null`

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
		"saved_at":"2026-12-28T07:32:25Z","saved_by_name":"hoa",`+emptyListsJSON+`}`, get(&am.GetGroupPolicyResponse{
		Version: 3, ScanSchedule: &am.ScanScheduleSetting{}, SavedByName: "hoa",
		Effective: &am.EffectiveSchedule{Value: quick, Source: &am.GroupRef{GroupId: sampleGroup, Name: "Kế toán"}},
		SavedAt:   timestamppb.New(time.Date(2026, 12, 28, 7, 32, 25, 0, time.UTC)),
	}))
	require.JSONEq(t, `{"version":0,"scan_schedule":{"value":null,"locked":false},
		"effective":{"value":{"mode":"off"},"source":{"group_id":null,"name":null,"outside_scope":true},"locked_by":{"group_id":null,"name":null,"outside_scope":true}},
		"saved_at":null,"saved_by_name":null,`+emptyListsJSON+`}`, get(&am.GetGroupPolicyResponse{
		ScanSchedule: &am.ScanScheduleSetting{},
		Effective:    &am.EffectiveSchedule{Value: &am.ScanSchedule{Mode: "off"}, Source: &am.GroupRef{OutsideScope: true}, LockedBy: &am.GroupRef{OutsideScope: true}},
	}))
	require.JSONEq(t, `{"version":0,"scan_schedule":{"value":null,"locked":false},"effective":{"value":null,"source":null,"locked_by":null},
		"saved_at":null,"saved_by_name":null,`+emptyListsJSON+`}`, get(&am.GetGroupPolicyResponse{}))
}

// TestGroupPolicyListsJSON kiểm hai danh sách ở phản hồi xem policy (LLD 9.4 mục 8.4): phần của nhóm giữ thứ tự
// người dùng nhập, phần đang có hiệu lực nói mục nào của nhóm nào. Mục của nhóm ngoài phạm vi vẫn hiện, nhưng
// không lộ tên nhóm và ghi chú.
func TestGroupPolicyListsJSON(t *testing.T) {
	folder := &am.PolicyEntry{Kind: "folder", Value: `D:\SaoLuu`, Note: "sao lưu đêm làm máy chậm"}
	file := &am.PolicyEntry{Kind: "file", Value: `C:\KeToan\a.exe`, Note: "phần mềm kế toán"}
	w := policyDo(t, &policyClient{out: &am.GetGroupPolicyResponse{
		Version:        4,
		ScanExclusions: &am.PolicyListSetting{Entries: []*am.PolicyEntry{folder, file}, Locked: true},
		AppBlocks:      &am.PolicyListSetting{},
		EffectiveExclusions: &am.EffectiveList{LockedBy: &am.GroupRef{GroupId: sampleGroup, Name: "Kế toán"}, Entries: []*am.EffectiveEntry{
			{Entry: folder, Source: &am.GroupRef{GroupId: sampleGroup, Name: "Kế toán"}},
		}},
		EffectiveBlocks: &am.EffectiveList{Entries: []*am.EffectiveEntry{
			{Entry: &am.PolicyEntry{Kind: "sha256", Value: sampleSHA256}, Source: &am.GroupRef{OutsideScope: true}},
		}},
		ListsOverLimit: true,
	}}, http.MethodGet, policyPath, "policies.read", "")
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"version":4,"scan_schedule":{"value":null,"locked":false},"effective":{"value":null,"source":null,"locked_by":null},
		"saved_at":null,"saved_by_name":null,
		"scan_exclusions":{"entries":[{"kind":"folder","value":"D:\\SaoLuu","note":"sao lưu đêm làm máy chậm"},
			{"kind":"file","value":"C:\\KeToan\\a.exe","note":"phần mềm kế toán"}],"locked":true},
		"app_blocks":{"entries":[],"locked":false},
		"effective_exclusions":{"entries":[{"kind":"folder","value":"D:\\SaoLuu","note":"sao lưu đêm làm máy chậm",
			"source":{"group_id":"`+sampleGroup+`","name":"Kế toán","outside_scope":false}}],
			"locked_by":{"group_id":"`+sampleGroup+`","name":"Kế toán","outside_scope":false}},
		"effective_blocks":{"entries":[{"kind":"sha256","value":"`+sampleSHA256+`","note":null,
			"source":{"group_id":null,"name":null,"outside_scope":true}}],"locked_by":null},
		"lists_over_limit":true,"agent_version":null,"effective_agent_version":null}`, w.Body.String())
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
	} {
		t.Run(name, func(t *testing.T) {
			client := &policyClient{}
			w := policyDo(t, client, http.MethodPut, policyPath, "policies.write", bad)
			requireCommandError(t, w, http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.in)
		})
	}
}

// TestSaveGroupPolicyLists kiểm hai danh sách trong thân lưu: vắng cả mục là giữ nguyên, có mục thì phải đủ hai
// trường, và mọi giá trị đi nguyên sang Agent Management để nó chỉ đúng mục sai (LLD 9.4 mục 3.1).
func TestSaveGroupPolicyLists(t *testing.T) {
	save := func(body string) (*policyClient, *httptest.ResponseRecorder) {
		client := &policyClient{}
		return client, policyDo(t, client, http.MethodPut, policyPath, "policies.write", body)
	}
	// Đúng mẫu LLD 9.4 mục 8.4, thêm danh sách chặn có mục mà Agent Management sẽ từ chối.
	client, w := save(`{"expected_version":4,"scan_exclusions":{"entries":[{"kind":"folder","value":"D:\\SaoLuu","note":"sao lưu đêm làm máy chậm"}],"locked":false},
		"app_blocks":{"entries":[{"kind":"lạ","value":" psexec.exe ","note":""}],"locked":true},"dry_run":true}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.True(t, proto.Equal(&am.SaveGroupPolicyRequest{Actor: policyActor(), GroupId: sampleGroup, ExpectedVersion: 4, DryRun: true,
		ScanExclusions: &am.PolicyListSetting{Entries: []*am.PolicyEntry{{Kind: "folder", Value: `D:\SaoLuu`, Note: "sao lưu đêm làm máy chậm"}}},
		AppBlocks:      &am.PolicyListSetting{Entries: []*am.PolicyEntry{{Kind: "lạ", Value: " psexec.exe "}}, Locked: true},
	}, client.in), client.in)

	// Danh sách trống là xoá hết mục, khác với vắng mục là giữ nguyên.
	client, w = save(`{"expected_version":4,"app_blocks":{"entries":[],"locked":false}}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	in, ok := client.in.(*am.SaveGroupPolicyRequest)
	require.True(t, ok)
	require.Nil(t, in.GetScanExclusions())
	require.NotNil(t, in.GetAppBlocks())

	// 500 đường dẫn dài kèm ghi chú vượt xa trần chung 8 KiB mà vẫn phải lưu được.
	long := `{"kind":"file","value":"C:\\` + strings.Repeat("a", 1021) + `","note":"` + strings.Repeat("ế", 200) + `"}`
	client, w = save(`{"expected_version":4,"scan_exclusions":{"entries":[` + strings.TrimSuffix(strings.Repeat(long+",", 500), ",") + `],"locked":false}}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Len(t, client.in.(*am.SaveGroupPolicyRequest).GetScanExclusions().GetEntries(), 500)

	entry := func(fields string) string {
		return `{"expected_version":4,"scan_exclusions":{"entries":[{` + fields + `}],"locked":false}}`
	}
	for name, bad := range map[string]string{
		"mục là null":              `{"expected_version":4,"scan_exclusions":null}`,
		"chặn là null":             `{"expected_version":4,"app_blocks":null}`,
		"mục là mảng":              `{"expected_version":4,"app_blocks":[]}`,
		"thiếu entries":            `{"expected_version":4,"app_blocks":{"locked":false}}`,
		"entries null":             `{"expected_version":4,"app_blocks":{"entries":null,"locked":false}}`,
		"thiếu locked":             `{"expected_version":4,"app_blocks":{"entries":[]}}`,
		"locked null":              `{"expected_version":4,"app_blocks":{"entries":[],"locked":null}}`,
		"trường lạ trong mục":      `{"expected_version":4,"app_blocks":{"entries":[],"locked":false,"value":[]}}`,
		"một dòng là null":         `{"expected_version":4,"app_blocks":{"entries":[null],"locked":false}}`,
		"dòng thiếu kind":          entry(`"value":"D:\\a","note":"x"`),
		"dòng thiếu value":         entry(`"kind":"folder","note":"x"`),
		"dòng thiếu note":          entry(`"kind":"folder","value":"D:\\a"`),
		"dòng có note null":        entry(`"kind":"folder","value":"D:\\a","note":null`),
		"dòng có trường lạ":        entry(`"kind":"folder","value":"D:\\a","note":"x","source":null`),
		"dòng có value là số":      entry(`"kind":"folder","value":5,"note":"x"`),
		"thân quá 2 MiB":           `{"expected_version":4}` + strings.Repeat(" ", 2<<20),
		"ngoại lệ không thuộc đây": `{"expected_version":4,"file_exceptions":{"entries":[],"locked":false}}`,
	} {
		t.Run(name, func(t *testing.T) {
			client, w := save(bad)
			requireCommandError(t, w, http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.in)
		})
	}
	// Chỉ tuyến lưu có trần lớn; quay về vẫn giữ mức chung.
	restore := policyDo(t, &policyClient{}, http.MethodPost, policyPath+"/versions/1/restore", "policies.write", `{"expected_version":4}`+strings.Repeat(" ", 8<<10))
	requireCommandError(t, restore, http.StatusBadRequest, "INVALID_REQUEST")
}

// TestPolicyListRefusals kiểm chi tiết lỗi của hai danh sách: entries và groups nằm ngay ở thân lỗi (LLD 9.4 mục
// 8.4). Chi tiết hỏng hoặc vắng thì vẫn trả đúng mã, với mảng rỗng.
func TestPolicyListRefusals(t *testing.T) {
	refuse := func(route policyRoute, code codes.Code, reason string, metadata map[string]string) (*httptest.ResponseRecorder, map[string]any) {
		client := &policyClient{err: rpcerr.NewMetadata(code, "agentmanagement.edr", reason, "bí mật", metadata)}
		w := policyDo(t, client, route.method, route.path, route.action, route.body)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.NotEmpty(t, body["message"])
		require.NotEmpty(t, body["request_id"])
		return w, body
	}
	save := policyRoute{method: http.MethodPut, path: policyPath, action: "policies.write", body: `{"expected_version":4}`}

	w, body := refuse(save, codes.InvalidArgument, "POLICY_ENTRY_INVALID", map[string]string{
		"entries": `[{"section":"app_blocks","index":0,"reason":"not_absolute"},{"section":"scan_exclusions","index":3,"reason":"drive_root"}]`})
	requireCommandError(t, w, http.StatusBadRequest, "POLICY_ENTRY_INVALID")
	require.Equal(t, []any{
		map[string]any{"section": "app_blocks", "index": 0.0, "reason": "not_absolute"},
		map[string]any{"section": "scan_exclusions", "index": 3.0, "reason": "drive_root"},
	}, body["entries"])
	require.NotContains(t, body, "groups")

	// Quá trần gặp ở cả lưu, quay về và dời nhóm.
	for _, route := range []policyRoute{save,
		{method: http.MethodPost, path: policyPath + "/versions/3/restore", action: "policies.write", body: `{"expected_version":4}`},
		{method: http.MethodPost, path: groupPath + "/move", action: "groups.write", body: `{"new_parent_id":"` + sampleRoot + `","expected_revision":2}`},
	} {
		w, body = refuse(route, codes.FailedPrecondition, "POLICY_TOO_MANY_ENTRIES", map[string]string{"groups": `[{"group_id":"` + sampleGroup + `","name":"Kế toán","entries":501}]`})
		requireCommandError(t, w, http.StatusConflict, "POLICY_TOO_MANY_ENTRIES")
		require.Equal(t, []any{map[string]any{"group_id": sampleGroup, "name": "Kế toán", "entries": 501.0}}, body["groups"])
		require.NotContains(t, body, "entries")
	}
	w, body = refuse(save, codes.FailedPrecondition, "POLICY_TOO_LARGE", nil)
	requireCommandError(t, w, http.StatusConflict, "POLICY_TOO_LARGE")
	require.NotContains(t, body, "groups")

	for name, raw := range map[string]map[string]string{
		"vắng": nil, "không phải JSON": {"entries": "[{", "groups": "x"}, "null": {"entries": "null", "groups": "null"},
		"sai kiểu giữa chừng": {"entries": `[{"section":"app_blocks","index":0,"reason":"wildcard"},{"index":"một"}]`, "groups": `[{"entries":501},{"entries":"nhiều"}]`},
		"là đối tượng":        {"entries": `{}`, "groups": `{}`},
	} {
		t.Run(name, func(t *testing.T) {
			w, body := refuse(save, codes.InvalidArgument, "POLICY_ENTRY_INVALID", raw)
			requireCommandError(t, w, http.StatusBadRequest, "POLICY_ENTRY_INVALID")
			require.Equal(t, []any{}, body["entries"])
			w, body = refuse(save, codes.FailedPrecondition, "POLICY_TOO_MANY_ENTRIES", raw)
			requireCommandError(t, w, http.StatusConflict, "POLICY_TOO_MANY_ENTRIES")
			require.Equal(t, []any{}, body["groups"])
		})
	}
}

// TestSavedPolicyJSON kiểm phản hồi của lưu và quay về, gồm danh sách nhóm mất giá trị.
func TestSavedPolicyJSON(t *testing.T) {
	impact := &am.PolicyImpact{Groups: 2, Machines: 42, UnsupportedMachines: 3, LossesDigest: "9c1e", Losses: []*am.PolicyLoss{{
		GroupId: sampleGroup, Name: "Kế toán",
		ScanSchedule: &am.ScanScheduleSetting{Locked: true, Value: &am.ScanSchedule{Mode: "full", IsoDays: []uint32{7}, MinuteOfDay: 125}},
	}, {
		// Khoá riêng một danh sách thì nhóm con không mất lịch: scan_schedule là null, khác với mất một lịch kế thừa.
		GroupId: sampleMachineID, Name: "Kho",
		Lists: []*am.PolicyListLoss{{Section: "scan_exclusions", Entries: 12}, {Section: "app_blocks", Locked: true}},
	}}}
	want := `{"version":4,"impact":{"groups":2,"machines":42,"unsupported_machines":3,"losses":[
		{"group_id":"` + sampleGroup + `","name":"Kế toán","scan_schedule":{"value":{"mode":"full","days":[7],"time":"02:05"},"locked":true},"lists":[],"agent_version":null},
		{"group_id":"` + sampleMachineID + `","name":"Kho","scan_schedule":null,"lists":[
			{"section":"scan_exclusions","entries":12,"locked":false},{"section":"app_blocks","entries":0,"locked":true}],"agent_version":null}],"losses_digest":"9c1e",
		"upgrade":null}}`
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
	require.JSONEq(t, `{`+clearedBody+`,"scan_schedule":{"value":null,"locked":false},"previous_scan_schedule":{"value":{"mode":"off"},"locked":false},
		"scan_exclusions":null,"app_blocks":null,"previous_scan_exclusions":null,"previous_app_blocks":null,
		"agent_version":null,"previous_agent_version":null}`, w.Body.String(),
		"phiên bản do Agent Management bản cũ lưu không nói gì về danh sách, khác với danh sách trống")
	detail.PreviousScanSchedule = nil
	w = policyDo(t, &policyClient{out: detail}, http.MethodGet, policyPath+"/versions/3", "policies.read", "")
	require.Contains(t, w.Body.String(), `"previous_scan_schedule":null`)

	blocked := &am.PolicyEntry{Kind: "sha256", Value: sampleSHA256, Note: "cấm công cụ quản trị từ xa"}
	detail.ScanExclusions, detail.AppBlocks = &am.PolicyListSetting{}, &am.PolicyListSetting{Entries: []*am.PolicyEntry{blocked}, Locked: true}
	detail.PreviousAppBlocks = &am.PolicyListSetting{}
	w = policyDo(t, &policyClient{out: detail}, http.MethodGet, policyPath+"/versions/3", "policies.read", "")
	require.JSONEq(t, `{`+clearedBody+`,"scan_schedule":{"value":null,"locked":false},"previous_scan_schedule":null,
		"scan_exclusions":{"entries":[],"locked":false},"previous_scan_exclusions":null,
		"app_blocks":{"entries":[{"kind":"sha256","value":"`+sampleSHA256+`","note":"cấm công cụ quản trị từ xa"}],"locked":true},
		"previous_app_blocks":{"entries":[],"locked":false},"agent_version":null,"previous_agent_version":null}`, w.Body.String())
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
