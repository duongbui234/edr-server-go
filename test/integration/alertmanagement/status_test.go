// Kiểm việc đổi trạng thái cảnh báo (06.19 mục 5) ở cổng gRPC, trên PostgreSQL
// thật với role runtime.
package alertmanagement_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Tên ngắn của bốn trạng thái trong hợp đồng.
const (
	statusNew        = alertsv1.AlertStatus_ALERT_STATUS_NEW
	statusInProgress = alertsv1.AlertStatus_ALERT_STATUS_IN_PROGRESS
	statusResolved   = alertsv1.AlertStatus_ALERT_STATUS_RESOLVED
	statusWrong      = alertsv1.AlertStatus_ALERT_STATUS_FALSE_POSITIVE
)

// operator là người được đổi trạng thái: SOC Analyst có toàn bộ nhóm, kèm tên
// đăng nhập mà Identity & Access trả ở Check.
func operator(name string) *am.AdminActor {
	actor := everyGroup()
	actor.Username = name
	return actor
}

// ref là cảnh báo thứ n kèm số thứ tự trạng thái người dùng đang nhìn thấy.
func ref(n int, seq int64) *alertsv1.AlertRef {
	return &alertsv1.AlertRef{AlertId: alertID(n).String(), StatusSeq: seq}
}

// TestSetAlertStatusRecordsWhoChanged kiểm một lần đổi: phản hồi mang trạng thái
// mới, chi tiết kể ai đổi và lúc nào, và có một dòng kiểm toán cho cảnh báo đó.
func TestSetAlertStatusRecordsWhoChanged(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	client := l.client(t)
	soc := operator("soc-an")

	changed, err := client.SetAlertStatus(t.Context(), &alertsv1.SetAlertStatusRequest{
		Actor: soc, Alerts: []*alertsv1.AlertRef{ref(1, 1)}, Status: statusInProgress,
	})
	require.NoError(t, err)
	require.Empty(t, changed.GetProblems())
	require.Len(t, changed.GetAlerts(), 1)
	require.Equal(t, statusInProgress, changed.GetAlerts()[0].GetStatus())
	require.EqualValues(t, 2, changed.GetAlerts()[0].GetStatusSeq())

	detail, err := client.GetAlert(t.Context(), &alertsv1.GetAlertRequest{Actor: everyGroup(), AlertId: alertID(1).String()})
	require.NoError(t, err)
	require.Len(t, detail.GetHistory(), 1)
	entry := detail.GetHistory()[0]
	require.Equal(t, statusNew, entry.GetFrom())
	require.Equal(t, statusInProgress, entry.GetTo())
	require.Equal(t, "soc-an", entry.GetChangedBy())
	require.Empty(t, entry.GetReason())
	require.WithinDuration(t, time.Now(), entry.GetChangedAt().AsTime(), time.Minute)

	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM audit_events
		WHERE action = 'alert.set_status' AND outcome = 'success' AND actor_id = $1 AND object_type = 'alert' AND object_id = $2
			AND details = '{"from": "new", "to": "in_progress", "status_seq": 2}'::jsonb`,
		soc.GetUserId(), alertID(1).String()))
}

// statusClient gói các lời gọi mà bài đổi trạng thái lặp lại.
type statusClient struct {
	alertsv1.AlertManagementServiceClient
}

// set đổi các cảnh báo sang to kèm reason, với người đổi là một SOC Analyst.
func (c statusClient) set(t *testing.T, to alertsv1.AlertStatus, reason string, alerts ...*alertsv1.AlertRef) (*alertsv1.SetAlertStatusResponse, error) {
	t.Helper()
	return c.SetAlertStatus(t.Context(), &alertsv1.SetAlertStatusRequest{
		Actor: operator("soc-an"), Alerts: alerts, Status: to, Reason: reason,
	})
}

// detail đọc hồ sơ cảnh báo thứ n bằng người xem có toàn bộ nhóm.
func (c statusClient) detail(t *testing.T, n int) *alertsv1.GetAlertResponse {
	t.Helper()
	d, err := c.GetAlert(t.Context(), &alertsv1.GetAlertRequest{Actor: everyGroup(), AlertId: alertID(n).String()})
	require.NoError(t, err)
	return d
}

// problems đổi phản hồi thành bảng alert_id → mã, để so cả bảng một lần.
func problems(response *alertsv1.SetAlertStatusResponse) map[string]string {
	out := map[string]string{}
	for _, p := range response.GetProblems() {
		out[p.GetAlertId()] = p.GetReason()
	}
	return out
}

// TestSetAlertStatusAllowsOnlyListedTransitions đi qua đủ 16 cặp trạng thái trước
// và sau (06.19 mục 5.1). Mỗi cặp dùng một cảnh báo riêng, đưa tới trạng thái
// trước bằng chính API.
func TestSetAlertStatusAllowsOnlyListedTransitions(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	client := statusClient{l.client(t)}
	const (
		changes = "đổi được"
		same    = "giữ nguyên, không ghi lịch sử"
		refused = "ALERT_TRANSITION_INVALID"
		invalid = "không có đường về Mới"
	)
	pairs := []struct {
		from, to alertsv1.AlertStatus
		want     string
	}{
		{statusNew, statusNew, invalid},
		{statusNew, statusInProgress, changes},
		{statusNew, statusResolved, changes},
		{statusNew, statusWrong, changes},
		{statusInProgress, statusNew, invalid},
		{statusInProgress, statusInProgress, same},
		{statusInProgress, statusResolved, changes},
		{statusInProgress, statusWrong, changes},
		{statusResolved, statusNew, invalid},
		{statusResolved, statusInProgress, changes},
		{statusResolved, statusResolved, same},
		{statusResolved, statusWrong, refused},
		{statusWrong, statusNew, invalid},
		{statusWrong, statusInProgress, changes},
		{statusWrong, statusResolved, refused},
		{statusWrong, statusWrong, same},
	}
	for n, pair := range pairs {
		t.Run(pair.from.String()+"→"+pair.to.String(), func(t *testing.T) {
			l.apply(t, newMessage(t, n, nil))
			seq, history := int64(1), 0
			if pair.from != statusNew {
				_, err := client.set(t, pair.from, "chuẩn bị", ref(n, seq))
				require.NoError(t, err)
				seq, history = 2, 1
			}

			got, err := client.set(t, pair.to, "vì sao", ref(n, seq))
			want := pair.from
			switch pair.want {
			case invalid:
				require.Equal(t, codes.InvalidArgument, status.Code(err), err)
			case refused:
				require.NoError(t, err)
				require.Equal(t, map[string]string{alertID(n).String(): refused}, problems(got))
				require.Empty(t, got.GetAlerts())
			case same:
				require.NoError(t, err)
				require.Empty(t, got.GetProblems())
				require.Equal(t, pair.from, got.GetAlerts()[0].GetStatus())
			case changes:
				require.NoError(t, err)
				require.Empty(t, got.GetProblems())
				want, seq, history = pair.to, seq+1, history+1
			}

			d := client.detail(t, n)
			require.Equal(t, want, d.GetAlert().GetStatus())
			require.Equal(t, seq, d.GetAlert().GetStatusSeq())
			require.Len(t, d.GetHistory(), history)
			closed := want == statusResolved || want == statusWrong
			require.Equal(t, closed, d.GetAlert().EventsAfterClose != nil, "chỉ cảnh báo đã đóng có số lần sau khi đóng")
		})
	}
}

// TestSetAlertStatusRequiresReasonForFalsePositive kiểm "Cảnh báo sai" không có lý
// do thật thì bị từ chối trước khi ghi gì, còn lý do hợp lệ được cắt khoảng trắng
// rồi giữ ở lịch sử, không chép sang kiểm toán.
func TestSetAlertStatusRequiresReasonForFalsePositive(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	client := statusClient{l.client(t)}

	for name, reason := range map[string]string{
		"rỗng":                 "",
		"dấu cách":             "   ",
		"tab và xuống dòng":    "\t\r\n",
		"khoảng trắng Unicode": "\u00a0\u2003\u3000",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := client.set(t, statusWrong, reason, ref(1, 1))
			require.Equal(t, codes.InvalidArgument, status.Code(err), err)
			require.Equal(t, "ALERT_REASON_REQUIRED", rpcerr.Reason(err))
		})
	}
	for name, reason := range map[string]string{
		"hai dòng":          "dòng một\ndòng hai",
		"ký tự điều khiển":  "có\x00NUL",
		"ngắt dòng Unicode": "trước\u2028sau",
		"quá 500 ký tự":     strings.Repeat("ạ", 501),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := client.set(t, statusResolved, reason, ref(1, 1))
			require.Equal(t, codes.InvalidArgument, status.Code(err), err)
		})
	}
	require.Equal(t, statusNew, client.detail(t, 1).GetAlert().GetStatus())
	require.Zero(t, l.number(t, "SELECT count(*) FROM audit_events"))

	longest := strings.Repeat("ạ", 500)
	got, err := client.set(t, statusWrong, "  "+longest+"\t", ref(1, 1))
	require.NoError(t, err)
	require.Empty(t, got.GetProblems())
	require.Equal(t, longest, client.detail(t, 1).GetHistory()[0].GetReason())
	require.Zero(t, l.number(t, "SELECT count(*) FROM audit_events WHERE details::text LIKE '%ạ%' OR operation_reason IS NOT NULL"))
}

// TestStatusHistoryRefusesBlankReasonInDatabase kiểm ràng buộc của bảng: lỗi ở Go
// cũng không ghi được lịch sử "Cảnh báo sai" thiếu lý do (06.19 mục 4).
func TestStatusHistoryRefusesBlankReasonInDatabase(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	runtime := l.open(t, "alert_management_runtime")
	insert := func(seq int, to, reason string) error {
		_, err := runtime.ExecContext(t.Context(), `
			INSERT INTO alert_status_change (alert_id, status_seq, from_status, to_status, reason, changed_by, changed_by_name, changed_at)
			VALUES ($1, $2, 'new', $3, $4, gen_random_uuid(), 'soc-an', now())`, idBytes(1), seq, to, reason)
		return err
	}
	// Đúng bộ khoảng trắng mà Go cắt (unicode.IsSpace), từng ký tự một.
	spaces := []rune{'\t', '\n', '\v', '\f', '\r', ' ', 0x85, 0xa0, 0x1680, 0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005,
		0x2006, 0x2007, 0x2008, 0x2009, 0x200a, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000}
	for _, space := range spaces {
		require.ErrorContains(t, insert(2, "false_positive", string([]rune{space, space})), "23514", "U+%04X", space)
	}
	require.ErrorContains(t, insert(2, "false_positive", ""), "23514")
	require.NoError(t, insert(2, "false_positive", " luật bắt nhầm "))
	require.NoError(t, insert(3, "resolved", ""), "các bước khác được để trống")
}

// TestSetAlertStatusRefusesStaleViews kiểm hai người cùng sửa: người sau nhận xung
// đột kể cả khi muốn cùng trạng thái, một cảnh báo cũ trong một lô làm cả lô không
// đổi, và bản tin mới tới giữa lúc xem và lúc bấm thì không gây xung đột.
func TestSetAlertStatusRefusesStaleViews(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	const batch = 100
	var alerts []*alertsv1.AlertRef
	for n := range batch {
		l.apply(t, newMessage(t, n, nil))
		alerts = append(alerts, ref(n, 1))
	}
	client := statusClient{l.client(t)}

	// An nhận cảnh báo số 42 trước.
	_, err := client.set(t, statusInProgress, "", ref(42, 1))
	require.NoError(t, err)

	// Bình còn đang nhìn thấy status_seq 1: cả lô 100 bị từ chối.
	got, err := client.set(t, statusResolved, "", alerts...)
	require.NoError(t, err)
	require.Equal(t, map[string]string{alertID(42).String(): "ALERT_CHANGED"}, problems(got))
	require.Empty(t, got.GetAlerts())
	require.EqualValues(t, batch-1, l.number(t, "SELECT count(*) FROM alert WHERE status = 'new' AND status_seq = 1"))
	require.EqualValues(t, 1, l.number(t, "SELECT count(*) FROM alert_status_change"))
	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM audit_events
		WHERE action = 'alert.set_status' AND outcome = 'failure' AND reason_code = 'ALERTS_NOT_UPDATED' AND object_id IS NULL
			AND details = jsonb_build_object($1::text, 'ALERT_CHANGED')`, alertID(42).String()))

	// Muốn đúng trạng thái người khác vừa đặt cũng phải biết là đã có người nhận.
	got, err = client.set(t, statusInProgress, "", ref(42, 1))
	require.NoError(t, err)
	require.Equal(t, map[string]string{alertID(42).String(): "ALERT_CHANGED"}, problems(got))

	// Bản tin mới không tăng status_seq: đọc lại rồi bấm là được.
	l.apply(t, newMessage(t, 7, nil))
	alerts[42] = ref(42, 2)
	got, err = client.set(t, statusResolved, "", alerts...)
	require.NoError(t, err)
	require.Empty(t, got.GetProblems())
	require.Len(t, got.GetAlerts(), batch)
	for i, a := range got.GetAlerts() {
		require.Equal(t, alerts[i].GetAlertId(), a.GetAlertId(), "đúng thứ tự yêu cầu")
		require.Equal(t, statusResolved, a.GetStatus())
	}
}

// TestSetAlertStatusStaysInsideGroupScope là ranh giới bảo mật của việc ghi: cảnh
// báo ngoài phạm vi trả cùng mã như cảnh báo không có, cả yêu cầu không đổi gì, và
// lần thử để lại dấu kiểm toán.
func TestSetAlertStatusStaysInsideGroupScope(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	inGroup := func(group uuid.UUID) func(*alertcontract.Message) {
		return func(m *alertcontract.Message) {
			m.Agents = []alertcontract.Agent{{ID: agentID(1), GroupID: group, LastSeen: baseDay}}
		}
	}
	l.apply(t, newMessage(t, 1, inGroup(groupA)), newMessage(t, 2, inGroup(groupB)))
	client := statusClient{l.client(t)}
	actor := inGroups(groupA)
	actor.Username = "soc-nhom-a"
	set := func(alerts ...*alertsv1.AlertRef) *alertsv1.SetAlertStatusResponse {
		t.Helper()
		got, err := client.SetAlertStatus(t.Context(), &alertsv1.SetAlertStatusRequest{Actor: actor, Alerts: alerts, Status: statusInProgress})
		require.NoError(t, err)
		return got
	}

	got := set(ref(1, 1), ref(2, 1), ref(3, 1))
	require.Equal(t, map[string]string{alertID(2).String(): "ALERT_NOT_FOUND", alertID(3).String(): "ALERT_NOT_FOUND"}, problems(got))
	require.Zero(t, l.number(t, "SELECT count(*) FROM alert WHERE status <> 'new'"))
	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE outcome = 'failure' AND actor_id = $1
		AND details = jsonb_build_object($2::text, 'ALERT_NOT_FOUND', $3::text, 'ALERT_NOT_FOUND')`,
		actor.GetUserId(), alertID(2).String(), alertID(3).String()))

	require.Empty(t, set(ref(1, 1)).GetProblems(), "cảnh báo trong phạm vi vẫn đổi được")
}

// TestSetAlertStatusRefusesReadOnly kiểm Alert Management tự từ chối vai trò chỉ
// xem, không dựa vào việc API Gateway đã chặn, và ghi lại lần thử.
func TestSetAlertStatusRefusesReadOnly(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	client := l.client(t)
	viewer := operator("chi-xem")
	viewer.Role = "read_only"
	request := &alertsv1.SetAlertStatusRequest{Actor: viewer, Alerts: []*alertsv1.AlertRef{ref(1, 1)}, Status: statusInProgress}

	_, err := client.SetAlertStatus(t.Context(), request)
	require.Equal(t, codes.PermissionDenied, status.Code(err), err)
	require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'alert.set_status'
		AND outcome = 'failure' AND reason_code = 'forbidden' AND actor_id = $1`, viewer.GetUserId()))

	// Không ghi được dấu vết thì vẫn từ chối.
	l.exec(t, "REVOKE INSERT ON audit_events FROM alert_management_runtime")
	_, err = client.SetAlertStatus(t.Context(), request)
	require.Equal(t, codes.PermissionDenied, status.Code(err), err)
	require.EqualValues(t, 1, l.number(t, "SELECT status_seq FROM alert"))
}

// TestSetAlertStatusNeedsAuditEvidence kiểm lịch sử, trạng thái và kiểm toán ghi
// cùng nhau: kiểm toán hỏng thì không đổi gì.
func TestSetAlertStatusNeedsAuditEvidence(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil), newMessage(t, 2, nil))
	client := statusClient{l.client(t)}
	l.exec(t, "ALTER TABLE audit_events ADD CONSTRAINT broken CHECK (false) NOT VALID")

	_, err := client.set(t, statusWrong, "luật bắt nhầm", ref(1, 1), ref(2, 1))
	require.Equal(t, codes.Unavailable, status.Code(err), err)
	require.Zero(t, l.number(t, "SELECT count(*) FROM alert WHERE status <> 'new' OR status_seq <> 1"))
	require.Zero(t, l.number(t, "SELECT count(*) FROM alert_status_change"))

	// Từ chối nghiệp vụ vẫn trả đủ lý do dù dòng kiểm toán thất bại không ghi được.
	got, err := client.set(t, statusInProgress, "", ref(1, 9))
	require.NoError(t, err)
	require.Equal(t, map[string]string{alertID(1).String(): "ALERT_CHANGED"}, problems(got))
}

// TestSetAlertStatusRefusesBadRequests kiểm yêu cầu sai khuôn bị từ chối trước khi
// đọc kho.
func TestSetAlertStatusRefusesBadRequests(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.apply(t, newMessage(t, 1, nil))
	client := l.client(t)
	tooMany := make([]*alertsv1.AlertRef, 101)
	for n := range tooMany {
		tooMany[n] = ref(n, 1)
	}
	for _, tt := range []struct {
		name string
		edit func(*alertsv1.SetAlertStatusRequest)
		want codes.Code
	}{
		{"thiếu người gọi", func(r *alertsv1.SetAlertStatusRequest) { r.Actor = nil }, codes.PermissionDenied},
		{"thiếu tên đăng nhập", func(r *alertsv1.SetAlertStatusRequest) { r.Actor.Username = "" }, codes.InvalidArgument},
		{"không cảnh báo nào", func(r *alertsv1.SetAlertStatusRequest) { r.Alerts = nil }, codes.InvalidArgument},
		{"101 cảnh báo", func(r *alertsv1.SetAlertStatusRequest) { r.Alerts = tooMany }, codes.InvalidArgument},
		{"trùng ID", func(r *alertsv1.SetAlertStatusRequest) { r.Alerts = []*alertsv1.AlertRef{ref(1, 1), ref(1, 1)} }, codes.InvalidArgument},
		{"ID sai khuôn", func(r *alertsv1.SetAlertStatusRequest) { r.Alerts[0].AlertId = "abc" }, codes.InvalidArgument},
		{"thiếu trạng thái", func(r *alertsv1.SetAlertStatusRequest) { r.Status = 0 }, codes.InvalidArgument},
		{"trạng thái lạ", func(r *alertsv1.SetAlertStatusRequest) { r.Status = 99 }, codes.InvalidArgument},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := &alertsv1.SetAlertStatusRequest{Actor: operator("soc-an"), Alerts: []*alertsv1.AlertRef{ref(1, 1)}, Status: statusInProgress}
			tt.edit(request)
			_, err := client.SetAlertStatus(t.Context(), request)
			require.Equal(t, tt.want, status.Code(err), err)
		})
	}
	require.Zero(t, l.number(t, "SELECT count(*) FROM audit_events"))
	require.EqualValues(t, 1, l.number(t, "SELECT status_seq FROM alert"))
}

// TestStillActiveAlerts kiểm lần khớp mới không mở lại cảnh báo đã đóng, và cảnh
// báo "Đã xử lý" mà còn tiếp diễn được đếm và lọc riêng (06.19 mục 5.3). "Cảnh
// báo sai" không vào số này: luật còn khớp tiếp là điều đã biết trước.
func TestStillActiveAlerts(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	inGroup := func(group uuid.UUID, severity int) func(*alertcontract.Message) {
		return func(m *alertcontract.Message) {
			m.Severity = severity
			m.Agents = []alertcontract.Agent{{ID: agentID(1), GroupID: group, LastSeen: baseDay}}
		}
	}
	l.apply(t,
		newMessage(t, 1, inGroup(groupA, 3)), newMessage(t, 2, inGroup(groupB, 4)),
		newMessage(t, 3, inGroup(groupA, 3)), newMessage(t, 4, inGroup(groupA, 3)))
	client := statusClient{l.client(t)}
	_, err := client.set(t, statusResolved, "", ref(1, 1), ref(2, 1))
	require.NoError(t, err)
	_, err = client.set(t, statusWrong, "công cụ quản trị", ref(3, 1))
	require.NoError(t, err)

	count := func(actor *am.AdminActor) *alertsv1.CountAlertsResponse {
		t.Helper()
		got, err := client.CountAlerts(t.Context(), &alertsv1.CountAlertsRequest{Actor: actor})
		require.NoError(t, err)
		return got
	}
	listStillActive := func() []int {
		t.Helper()
		page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{
			Actor: everyGroup(), Filter: &alertsv1.AlertFilter{StillActive: true},
		})
		require.NoError(t, err)
		return alertNumbers(page.GetAlerts())
	}
	require.Zero(t, count(everyGroup()).GetStillActive())
	require.Empty(t, listStillActive())

	l.apply(t,
		newMessage(t, 1, func(m *alertcontract.Message) { inGroup(groupA, 3)(m); m.Count = 3 }),
		// count = 0: tấn công còn tiếp diễn nhưng cảnh báo đã chạm trần.
		newMessage(t, 2, func(m *alertcontract.Message) { inGroup(groupB, 4)(m); m.Count, m.Partial = 0, true }),
		newMessage(t, 3, inGroup(groupA, 3)), newMessage(t, 4, inGroup(groupA, 3)))

	for n, want := range map[int]alertsv1.AlertStatus{1: statusResolved, 2: statusResolved, 3: statusWrong, 4: statusNew} {
		require.Equal(t, want, client.detail(t, n).GetAlert().GetStatus(), "lần khớp mới không đổi trạng thái của cảnh báo %d", n)
	}
	require.EqualValues(t, 3, client.detail(t, 1).GetAlert().GetEventsAfterClose())
	require.ElementsMatch(t, []int{1, 2}, listStillActive())

	// Cờ still_active đi cùng từng cảnh báo, để trang nói ra ở mọi danh sách và ở chi
	// tiết. Cảnh báo 2 đã chạm trần: số lần sau khi đóng vẫn bằng 0 nhưng vẫn còn
	// tiếp diễn.
	want := map[int]bool{1: true, 2: true, 3: false, 4: false}
	page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup()})
	require.NoError(t, err)
	listed := map[int]bool{}
	for i, n := range alertNumbers(page.GetAlerts()) {
		listed[n] = page.GetAlerts()[i].GetStillActive()
	}
	require.Equal(t, want, listed)
	for n, active := range want {
		require.Equal(t, active, client.detail(t, n).GetAlert().GetStillActive(), "chi tiết cảnh báo %d", n)
	}
	require.Zero(t, client.detail(t, 2).GetAlert().GetEventsAfterClose())

	all := count(everyGroup())
	require.EqualValues(t, 2, all.GetStillActive())
	var tallies []string
	for _, tally := range all.GetTallies() {
		tallies = append(tallies, fmt.Sprintf("%d/%d=%d", tally.GetStatus(), tally.GetSeverityId(), tally.GetCount()))
	}
	require.ElementsMatch(t, []string{"1/3=1", "3/3=1", "3/4=1", "4/3=1"}, tallies)
	require.EqualValues(t, 1, count(inGroups(groupA)).GetStillActive(), "chỉ đếm trong phạm vi nhóm")
	require.Zero(t, count(inGroups()).GetStillActive())

	_, err = client.set(t, statusInProgress, "", ref(1, 2))
	require.NoError(t, err)
	require.EqualValues(t, 1, count(everyGroup()).GetStillActive(), "mở lại thì thôi đếm")
	require.Nil(t, client.detail(t, 1).GetAlert().EventsAfterClose)

	_, err = client.CountAlerts(t.Context(), &alertsv1.CountAlertsRequest{})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}
