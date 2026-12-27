// Kiểm việc xuất cảnh báo ra CEF và STIX (06.19 mục 7) ở cổng gRPC, trên
// PostgreSQL thật với role runtime.
package alertmanagement_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Tên ngắn của hai khuôn tệp.
const (
	formatCEF  = alertsv1.ExportFormat_EXPORT_FORMAT_CEF
	formatSTIX = alertsv1.ExportFormat_EXPORT_FORMAT_STIX
)

// export gọi ExportAlerts cho các cảnh báo alerts với trần nhận mà API Gateway
// đặt, để tệp lớn hơn 4 MiB mặc định của gRPC vẫn về được.
func export(t *testing.T, client alertsv1.AlertManagementServiceClient, actor *am.AdminActor, format alertsv1.ExportFormat, alerts ...string) (*alertsv1.ExportAlertsResponse, error) {
	t.Helper()
	return client.ExportAlerts(t.Context(), &alertsv1.ExportAlertsRequest{Actor: actor, AlertIds: alerts, Format: format},
		grpc.MaxCallRecvMsgSize(contract.MaxExportMessage))
}

// ids trả ID dạng chữ của các cảnh báo thứ numbers.
func ids(numbers ...int) []string {
	var out []string
	for _, n := range numbers {
		out = append(out, alertID(n).String())
	}
	return out
}

// sightings đọc các đối tượng sighting của một bundle STIX và tên của các identity.
func sightings(t *testing.T, content []byte) (found []map[string]any, names map[string]string) {
	t.Helper()
	var bundle struct {
		Objects []map[string]any `json:"objects"`
	}
	require.NoError(t, json.Unmarshal(content, &bundle))
	names = map[string]string{}
	for _, object := range bundle.Objects {
		switch object["type"] {
		case "sighting":
			found = append(found, object)
		case "identity":
			names[object["id"].(string)] = object["name"].(string)
		}
	}
	return found, names
}

// auditExports đếm dòng kiểm toán xuất theo kết quả, mã và danh sách cảnh báo.
func (l *lab) auditExports(t *testing.T, outcome, code, format string, alerts []string) int64 {
	t.Helper()
	details, err := json.Marshal(map[string]any{"format": format, "count": len(alerts), "alert_ids": alerts})
	require.NoError(t, err)
	return l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'alert.export' AND object_type = 'alert'
		AND object_id IS NULL AND outcome = $1 AND coalesce(reason_code, '') = $2 AND details = $3::jsonb`, outcome, code, string(details))
}

// TestExportAlertsBuildsFilesAndAudits kiểm hai khuôn tệp theo đúng thứ tự yêu cầu,
// và mỗi lần xuất để lại một dòng kiểm toán ghi khuôn, số lượng và cảnh báo nào.
func TestExportAlertsBuildsFilesAndAudits(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t,
		newMessage(t, 1, func(m *alertcontract.Message) {
			m.Observables = []alertcontract.Observable{
				{Name: "src_endpoint.ip", Type: alertcontract.ObservableIP, Value: "192.0.2.10"},
				{Name: "user.name", Type: alertcontract.ObservableUser, Value: "nva"},
			}
		}),
		newMessage(t, 2, nil),
		newMessage(t, 3, func(m *alertcontract.Message) {
			m.Source = alertcontract.SourceEndpoint
			m.Evidence = []alertcontract.Evidence{
				{EventID: alertcontract.EventID{1}, AgentID: agentID(1), GroupID: groupA, Time: baseDay, ExpiresAt: baseDay.Add(time.Hour), Disposition: 15},
				{EventID: alertcontract.EventID{2}, AgentID: agentID(1), GroupID: groupA, Time: baseDay.Add(time.Second), ExpiresAt: baseDay.Add(time.Hour), Disposition: 3},
				{EventID: alertcontract.EventID{3}, AgentID: agentID(1), GroupID: groupA, Time: baseDay.Add(time.Minute), ExpiresAt: baseDay.Add(time.Hour)},
			}
		}),
	)
	client := l.client(t)
	actor := everyGroup()

	got, err := export(t, client, actor, formatCEF, ids(3, 1)...)
	require.NoError(t, err)
	require.Equal(t, "text/plain; charset=utf-8", got.GetContentType())
	lines := strings.Split(strings.TrimSuffix(string(got.GetContent()), "\n"), "\n")
	require.Len(t, lines, 2)
	require.Contains(t, lines[0], "cs1="+alertID(3).String()+" ")
	require.Contains(t, lines[0], " dhost=KT-01 cn1Label=HostCount cn1=1 cs4Label=Hosts cs4=KT-01 cat=endpoint act=3 cs2Label=Status cs2=new ", "kết quả của sự kiện muộn nhất có giá trị")
	require.Contains(t, lines[1], "cs1="+alertID(1).String()+" ")
	require.Contains(t, lines[1], " src=192.0.2.10 suser=nva dhost=KT-01 cn1Label=HostCount cn1=1 cs4Label=Hosts cs4=KT-01 cat=rule ")
	require.EqualValues(t, 1, l.auditExports(t, "success", "", "cef", ids(3, 1)))
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM audit_events WHERE actor_id = $1 AND actor_ip = '192.0.2.7'", actor.GetUserId()))

	_, err = l.client(t).SetAlertStatus(t.Context(), &alertsv1.SetAlertStatusRequest{
		Actor: operator("soc-an"), Alerts: []*alertsv1.AlertRef{ref(1, 1)}, Status: statusInProgress,
	})
	require.NoError(t, err)
	got, err = export(t, client, actor, formatSTIX, ids(1, 2)...)
	require.NoError(t, err)
	require.Equal(t, "application/stix+json;version=2.1", got.GetContentType())
	found, _ := sightings(t, got.GetContent())
	require.Len(t, found, 2)
	require.Contains(t, found[0]["labels"], "status:in_progress")
	require.Greater(t, found[0]["modified"].(string), found[0]["created"].(string), "đổi trạng thái làm mới modified")
	require.EqualValues(t, 1, l.auditExports(t, "success", "", "stix", ids(1, 2)))

	again, err := export(t, client, actor, formatSTIX, ids(1, 2)...)
	require.NoError(t, err)
	require.Equal(t, got.GetContent(), again.GetContent(), "xuất hai lần ra cùng tệp")
}

// TestExportAlertsStaysInsideGroupScope là ranh giới bảo mật của việc xuất: một
// cảnh báo ngoài phạm vi từ chối cả yêu cầu như cảnh báo không có, và tệp của cảnh
// báo dùng chung không mang tên Máy của nhóm khác.
func TestExportAlertsStaysInsideGroupScope(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.scopeAlerts(t)
	client := l.client(t)
	actor := inGroups(groupA)

	for _, outside := range [][]string{ids(1, 2), ids(1, 99)} {
		got, err := export(t, client, actor, formatCEF, outside...)
		require.Equal(t, codes.NotFound, status.Code(err), err)
		require.Equal(t, "ALERT_NOT_FOUND", rpcerr.Reason(err))
		require.Nil(t, got)
		require.EqualValues(t, 1, l.auditExports(t, "failure", "ALERT_NOT_FOUND", "cef", outside))
	}
	require.Zero(t, l.number(t, "SELECT count(*) FROM audit_events WHERE action = 'alert.export' AND outcome = 'success'"))

	got, err := export(t, client, actor, formatCEF, ids(3)...)
	require.NoError(t, err)
	require.Contains(t, string(got.GetContent()), " dhost=KT-01 ", "Máy nhóm B thấy muộn hơn nhưng không được hiện")
	got, err = export(t, client, actor, formatSTIX, ids(3)...)
	require.NoError(t, err)
	_, names := sightings(t, got.GetContent())
	require.Len(t, names, 1)
	require.NotContains(t, string(got.GetContent()), "KT-02")
}

// TestExportAlertsCEFNamesMachinesInScope kiểm tệp CEF nêu số Máy, tối đa 10 tên
// Máy (mới thấy trước) và giá trị IoC đầy đủ, và người bị giới hạn nhóm chỉ thấy số
// và tên của Máy trong nhóm mình.
func TestExportAlertsCEFNamesMachinesInScope(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	// machines gắn các bản cài 1 tới n vào bản tin. Số lớn hơn được thấy muộn hơn;
	// bản cài trên lastOfA thuộc nhóm B, tức là các Máy mới nhất nằm ngoài nhóm A.
	machines := func(n, lastOfA int) func(*alertcontract.Message) {
		return func(m *alertcontract.Message) {
			m.Agents, m.LastSeen = nil, baseDay.Add(time.Hour)
			for i := 1; i <= n; i++ {
				group := groupA
				if i > lastOfA {
					group = groupB
				}
				m.Agents = append(m.Agents, alertcontract.Agent{
					ID: agentID(i), GroupID: group, Hostname: fmt.Sprintf("KT-%02d", i), LastSeen: baseDay.Add(time.Duration(i) * time.Second),
				})
			}
		}
	}
	const hash = "275a021bbfb6489e54d471899f7db9d1663fc695ec2fe2a2c4538aabf651fd0f" // SHA-256 của tệp thử EICAR, 64 ký tự.
	l.apply(t,
		newMessage(t, 1, machines(15, 12)),
		newMessage(t, 2, machines(3, 3)),
		newMessage(t, 3, func(m *alertcontract.Message) {
			m.Source = alertcontract.SourceIoC
			m.IoC = &alertcontract.Indicator{Kind: "sha256", Value: hash}
		}),
	)
	client := l.client(t)
	// line xuất một cảnh báo và trả dòng CEF của nó.
	line := func(actor *am.AdminActor, n int) string {
		got, err := export(t, client, actor, formatCEF, ids(n)...)
		require.NoError(t, err)
		return string(got.GetContent())
	}

	require.Contains(t, line(everyGroup(), 1),
		" dhost=KT-15 cn1Label=HostCount cn1=15 cs4Label=Hosts cs4=KT-15,KT-14,KT-13,KT-12,KT-11,KT-10,KT-09,KT-08,KT-07,KT-06 cat=rule ")
	limited := line(inGroups(groupA), 1)
	require.Contains(t, limited,
		" dhost=KT-12 cn1Label=HostCount cn1=12 cs4Label=Hosts cs4=KT-12,KT-11,KT-10,KT-09,KT-08,KT-07,KT-06,KT-05,KT-04,KT-03 cat=rule ")
	for _, outside := range []string{"KT-13", "KT-14", "KT-15"} {
		require.NotContains(t, limited, outside, "Máy của nhóm B")
	}
	require.Contains(t, line(everyGroup(), 2), " cn1Label=HostCount cn1=3 cs4Label=Hosts cs4=KT-03,KT-02,KT-01 cat=rule ")
	require.Contains(t, line(everyGroup(), 3), " cs5Label=IoC cs5="+hash+" cat=ioc ")
	require.NotContains(t, line(everyGroup(), 2), "cs5", "cảnh báo không phải IoC")
}

// TestExportAlertsRefusesReadOnly kiểm Read-only không xuất được, kể cả cảnh báo họ
// xem được, và lần thử để lại dấu vết.
func TestExportAlertsRefusesReadOnly(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	client := l.client(t)
	viewer := everyGroup()
	viewer.Role = "read_only"

	_, err := export(t, client, viewer, formatCEF, ids(1)...)
	require.Equal(t, codes.PermissionDenied, status.Code(err), err)
	require.EqualValues(t, 1, l.auditExports(t, "failure", "forbidden", "cef", ids(1)))

	// Không ghi được dấu vết thì vẫn từ chối.
	l.exec(t, "REVOKE INSERT ON audit_events FROM alert_management_runtime")
	_, err = export(t, client, viewer, formatCEF, ids(1)...)
	require.Equal(t, codes.PermissionDenied, status.Code(err), err)
}

// TestExportAlertsNeedsAuditEvidence kiểm không ghi được kiểm toán thì không trả
// tệp: tệp xuất là dữ liệu rời khỏi hệ thống.
func TestExportAlertsNeedsAuditEvidence(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	client := l.client(t)
	l.exec(t, "ALTER TABLE audit_events ADD CONSTRAINT broken CHECK (false) NOT VALID")

	for _, alerts := range [][]string{ids(1), ids(99)} {
		got, err := export(t, client, everyGroup(), formatCEF, alerts...)
		require.Equal(t, codes.Unavailable, status.Code(err), err)
		require.Nil(t, got)
	}
}

// TestExportAlertsRefusesBadRequests kiểm yêu cầu sai khuôn bị từ chối trước khi đọc
// kho.
func TestExportAlertsRefusesBadRequests(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	client := l.client(t)
	var tooMany []string
	for n := range 101 {
		tooMany = append(tooMany, alertID(n).String())
	}
	for name, request := range map[string]struct {
		format alertsv1.ExportFormat
		alerts []string
	}{
		"không có cảnh báo": {formatCEF, nil},
		"quá 100":           {formatCEF, tooMany},
		"trùng":             {formatCEF, ids(1, 1)},
		"ID sai":            {formatCEF, []string{strings.ToUpper(alertID(1).String())}},
		"thiếu khuôn":       {alertsv1.ExportFormat_EXPORT_FORMAT_UNSPECIFIED, ids(1)},
		"khuôn lạ":          {alertsv1.ExportFormat(9), ids(1)},
	} {
		_, err := export(t, client, everyGroup(), request.format, request.alerts...)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "%s: %v", name, err)
	}
	require.Zero(t, l.number(t, "SELECT count(*) FROM audit_events"))
}

// TestExportAlertsCapsMachinesAndSize kiểm hai giới hạn: 100 cảnh báo, mỗi cảnh báo
// 1.000 Máy, vẫn xuất được và chỉ mang 100 Máy thấy gần nhất của mỗi cảnh báo; tệp
// quá 8 MiB thì bị từ chối bằng reason để Console đề nghị chọn ít hơn.
func TestExportAlertsCapsMachinesAndSize(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	var alerts []string
	var messages []alertcontract.Message
	for n := range contract.MaxExportBatch {
		messages = append(messages, newMessage(t, n, nil))
		alerts = append(alerts, alertID(n).String())
	}
	l.apply(t, messages...)
	// Thêm thẳng 999 Máy cho mỗi cảnh báo; Máy số càng lớn thấy càng muộn.
	l.exec(t, `INSERT INTO alert_agent (alert_id, agent_id, group_id, hostname, last_seen_at)
		SELECT a.alert_id, md5(encode(a.alert_id, 'hex') || n)::uuid, $1, 'PC-' || n, $2::timestamptz + n * interval '1 second'
		FROM alert AS a CROSS JOIN generate_series(1, 999) AS n`, groupA, baseDay)
	client := l.client(t)

	got, err := export(t, client, everyGroup(), formatSTIX, alerts...)
	require.NoError(t, err)
	require.LessOrEqual(t, len(got.GetContent()), contract.MaxExportBytes)
	found, names := sightings(t, got.GetContent())
	require.Len(t, found, contract.MaxExportBatch)
	require.Len(t, names, contract.MaxExportBatch*100)
	first := found[0]["where_sighted_refs"].([]any)
	require.Len(t, first, 100)
	require.Equal(t, "PC-999", names[first[0].(string)])
	require.Equal(t, "PC-900", names[first[99].(string)])

	got, err = export(t, client, everyGroup(), formatCEF, alerts...)
	require.NoError(t, err)
	require.Equal(t, contract.MaxExportBatch, strings.Count(string(got.GetContent()), " dhost=PC-999 "))

	// Mỗi cảnh báo 50 tài khoản khác nhau toàn ký tự điều khiển: JSON viết mỗi ký tự
	// thành sáu byte, nên 30 cảnh báo còn dưới 8 MiB mà hơn 4 MiB, 100 cảnh báo thì quá.
	l.exec(t, `INSERT INTO alert_observable (alert_id, name, type_id, value)
		SELECT a.alert_id, 'user.name', 4, encode(a.alert_id, 'hex') || n || repeat(chr(1), 400)
		FROM alert AS a CROSS JOIN generate_series(1, 50) AS n`)

	got, err = export(t, client, everyGroup(), formatSTIX, alerts[:30]...)
	require.NoError(t, err)
	require.Greater(t, len(got.GetContent()), 4<<20, "phải vượt trần nhận mặc định của gRPC thì phép kiểm trần mới có nghĩa")

	got, err = export(t, client, everyGroup(), formatSTIX, alerts...)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), err)
	require.Equal(t, "EXPORT_TOO_LARGE", rpcerr.Reason(err))
	require.Nil(t, got)
	require.EqualValues(t, 1, l.auditExports(t, "failure", "EXPORT_TOO_LARGE", "stix", alerts))

	// Đúng 100 cảnh báo đó ở CEF chỉ lấy tài khoản đầu tiên nên vẫn vừa.
	got, err = export(t, client, everyGroup(), formatCEF, alerts...)
	require.NoError(t, err)
	require.Equal(t, contract.MaxExportBatch, strings.Count(string(got.GetContent()), "\n"))
}
