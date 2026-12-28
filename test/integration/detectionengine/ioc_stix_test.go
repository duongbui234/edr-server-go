package detectionengine_test

// Nhập tệp STIX 2.1 qua cổng gRPC trên PostgreSQL thật (LLD 06.17 mục 18, 19, 25). Quy tắc
// đọc từng đối tượng đã kiểm ở internal/iocread; ở đây là việc tệp đi cùng đường với CSV.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
)

// Mã băm MD5 của tệp rỗng, thứ người ta hay chép nhầm vào danh sách.
const emptyMD5 = "d41d8cd98f00b204e9800998ecf8427e"

// stixIndicator dựng một chỉ dấu. extra là các trường thêm, viết dạng JSON.
func stixIndicator(n int, pattern string, extra ...string) string {
	fields := []string{
		`"type":"indicator","spec_version":"2.1","pattern_type":"stix"`,
		fmt.Sprintf(`"id":"indicator--%d","pattern":%q`, n, pattern),
		`"modified":"2026-12-20T00:00:00Z","valid_until":"2030-01-01T00:00:00Z"`,
	}
	return "{" + strings.Join(append(fields, extra...), ",") + "}"
}

// stixBundle gói các đối tượng vào một bundle.
func stixBundle(objects ...string) []byte {
	return []byte(`{"type":"bundle","id":"bundle--1","objects":[` + strings.Join(objects, ",") + `]}`)
}

// importStix nhập (hoặc kiểm, khi dry) tệp STIX content vào danh sách name.
func (a *rulesAPI) importStix(t *testing.T, who *am.AdminActor, name string, revision int32, dry bool, content []byte) (*dev1.ImportIocListResponse, error) {
	t.Helper()
	return a.client.ImportIocList(t.Context(), &dev1.ImportIocListRequest{
		Actor: who, RequestId: uuid.NewString(), ListName: name, FileName: "tin.json", Content: content,
		ExpectedRevision: revision, DryRun: dry, Format: dev1.IocFileFormat_IOC_FILE_FORMAT_STIX,
	})
}

// skipCounts trả số bỏ qua dạng "MÃ n" theo thứ tự server gửi.
func skipCounts(resp *dev1.ImportIocListResponse) []string {
	var out []string
	for _, c := range resp.GetSummary().GetSkipped() {
		out = append(out, fmt.Sprintf("%s %d", c.GetCode(), c.GetCount()))
	}
	return out
}

// Kiểm chỉ đếm; Nhập đưa mọi giá trị dùng được vào danh sách, đối chiếu lùi và kiểm toán như
// CSV. Thứ không đối chiếu được bị bỏ qua, đếm đúng lý do, không làm hỏng phần còn lại.
func TestStixImportTakesWhatItCanMatch(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	content := stixBundle(
		stixIndicator(1, "[file:hashes.'SHA-256' = '"+shaOne+"'] OR [ipv4-addr:value = '"+ipOne+"']", `"name":"Máy chủ điều khiển"`),
		stixIndicator(2, "[ipv4-addr:value = '"+ipTwo+"' AND network-traffic:dst_port = 443]"),
		stixIndicator(3, "[domain-name:value = 'evil.example.com']"),
		stixIndicator(4, "[ipv4-addr:value = '10.0.0.8']"),
		stixIndicator(5, "[file:hashes.MD5 = '"+emptyMD5+"']"),
		stixIndicator(6, "[ipv4-addr:value = "),
		// Thứ PostgreSQL không lưu được chỉ bị đếm, không làm hỏng giao dịch.
		stixIndicator(7, "[ipv4-addr:value = '"+ipThree+"']", `"name":"a\u0000b"`),
		stixIndicator(8, "[ipv4-addr:value = '"+ipTwo+"']", `"created_by_ref":"x"`, `"valid_until":"0000-01-01T00:00:00Z"`),
		`{"type":"identity","id":"identity--1"}`,
	)
	skipped := []string{"BAD_OBJECT 1", "PATTERN_SYNTAX 1", "PATTERN_CONDITION 1", "VALUE_TYPE_UNSUPPORTED 1", "IP_INTERNAL 1", "HASH_EMPTY_FILE 1"}

	check, err := api.importStix(t, analyst(), "Chiến dịch X", 0, true, content)

	require.NoError(t, err)
	require.False(t, check.GetCommitted())
	require.Empty(t, check.GetErrors())
	require.EqualValues(t, 3, check.GetSummary().GetAdded())
	require.EqualValues(t, 8, check.GetSummary().GetIndicators())
	require.EqualValues(t, 1, check.GetSummary().GetOtherObjects())
	require.Equal(t, skipped, skipCounts(check))
	require.Len(t, check.GetSkippedExamples(), 6)
	require.EqualValues(t, 2, check.GetSkippedExamples()[0].GetLine(), "thứ tự đối tượng trong objects")
	require.Empty(t, api.iocLists(t), "lượt kiểm không ghi gì")
	require.Empty(t, l.auditTrail(t)[1:], "dòng đầu là của lệnh seed")

	done, err := api.importStix(t, analyst(), "Chiến dịch X", 0, false, content)

	require.NoError(t, err)
	require.True(t, done.GetCommitted())
	require.NotEmpty(t, done.GetScanId(), "giá trị mới được đối chiếu lùi")
	require.Equal(t, []string{ipThree + " ACTIVE", ipOne + " ACTIVE", shaOne + " ACTIVE"}, values(api.iocEntries(t, &dev1.ListIocEntriesRequest{})))
	entry := api.iocEntries(t, &dev1.ListIocEntriesRequest{Value: ipOne}).GetEntries()[0]
	require.EqualValues(t, 3, entry.GetSeverityId())
	require.Equal(t, "Máy chủ điều khiển", entry.GetDescription())
	require.Equal(t, "a b", api.iocEntries(t, &dev1.ListIocEntriesRequest{Value: ipThree}).GetEntries()[0].GetDescription())
	require.Equal(t, 3, l.number(t, `SELECT count(*) FROM ioc_retro`))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.import' AND outcome = 'success'
		AND details->>'format' = 'stix' AND details->>'added' = '3' AND details->'skipped'->>'PATTERN_CONDITION' = '1'
		AND details->'skipped'->>'IP_INTERNAL' = '1'`))
}

// Danh sách nhập từ tệp STIX theo quy tắc thu hồi của tệp: SOC thu hồi rồi nhập lại tệp còn
// giá trị đó thì nó sống lại. Chỉ dấu bản mới ghi revoked thì không nạp, nên bị bỏ khỏi
// danh sách như mọi giá trị tệp không còn.
func TestStixImportFollowsTheFileRevocationRules(t *testing.T) {
	t.Parallel()
	_, api := iocLab(t)
	first := stixBundle(
		stixIndicator(1, "[ipv4-addr:value = '"+ipOne+"']"),
		stixIndicator(2, "[ipv4-addr:value = '"+ipTwo+"']"),
	)
	admin := analyst()
	admin.Role = "administrator" // Administrator nhập được như SOC Analyst.
	done, err := api.importStix(t, admin, "Chiến dịch X", 0, false, first)
	require.NoError(t, err)
	require.True(t, done.GetCommitted())
	_, err = api.client.RevokeIoc(t.Context(), &dev1.RevokeIocRequest{Actor: analyst(), RequestId: uuid.NewString(), Value: ipOne, Reason: "báo nhầm"})
	require.NoError(t, err)

	again, err := api.importStix(t, analyst(), "Chiến dịch X", 1, false, stixBundle(
		stixIndicator(1, "[ipv4-addr:value = '"+ipOne+"']"),
		stixIndicator(2, "[ipv4-addr:value = '"+ipTwo+"']", `"revoked":true`),
	))

	require.NoError(t, err)
	require.EqualValues(t, 1, again.GetSummary().GetRevived())
	require.EqualValues(t, 1, again.GetSummary().GetRemoved())
	require.Equal(t, []string{"REVOKED 1"}, skipCounts(again))
	require.Equal(t, []string{ipOne + " ACTIVE"}, values(api.iocEntries(t, &dev1.ListIocEntriesRequest{})))

	_, err = api.importStix(t, actor(), "Chiến dịch X", 2, false, first)
	require.Error(t, err, "read_only không nhập được")
}

// Tệp không dùng được bị từ chối cả tệp kèm mã, danh sách đang có còn nguyên. Tệp đúng 16 MiB
// vẫn tới được server.
func TestStixImportRejectsAnUnusableFile(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "Nguồn A", 0, csvFile("value", ipOne))
	good := stixBundle(stixIndicator(1, "[ipv4-addr:value = '"+ipTwo+"']"))
	full := append(good, []byte(strings.Repeat(" ", 16<<20-len(good)))...)

	for _, tc := range []struct {
		name, code string
		content    []byte
	}{
		{"STIX 2.0", "STIX_VERSION", []byte(`{"type":"bundle","spec_version":"2.0","objects":[]}`)},
		{"JSON hỏng", "STIX_NOT_JSON", good[:20]},
		{"không còn giá trị", "STIX_NO_VALUES", stixBundle(stixIndicator(1, "[domain-name:value = 'a.example.com']"))},
		{"quá 16 MiB", "FILE_TOO_LARGE", append(full, ' ')},
	} {
		resp, err := api.importStix(t, analyst(), "Nguồn A", 1, false, tc.content)

		require.NoError(t, err, tc.name)
		require.False(t, resp.GetCommitted(), tc.name)
		require.NotEmpty(t, resp.GetErrors(), tc.name)
		require.Equal(t, tc.code, resp.GetErrors()[0].GetCode(), tc.name)
	}
	require.Equal(t, []string{ipOne + " ACTIVE"}, values(api.iocEntries(t, &dev1.ListIocEntriesRequest{})))
	require.Equal(t, 4, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.import' AND reason_code = 'file_invalid'`))

	resp, err := api.importStix(t, analyst(), "Nguồn A", 1, true, full[:16<<20])
	require.NoError(t, err)
	require.Empty(t, resp.GetErrors())
	require.EqualValues(t, 1, resp.GetSummary().GetAdded())

	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.import' AND details->>'format' = 'csv' AND details->'skipped' IS NULL`))
}
