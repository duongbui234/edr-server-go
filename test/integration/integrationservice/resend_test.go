package integrationservice_test

// Kiểm việc gửi lại bằng tay (LLD 06.22 mục 6.4) ở biên của dịch vụ: lời gọi gRPC một đầu,
// bộ nhận syslog TLS do test điều khiển đầu kia. Mọi lời khẳng định về việc giao đều so tập
// ID bản tin bộ nhận có với tập ID đã lên topic.

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// resendGap bấm "Gửi lại" ở một khoảng chưa gửi và đòi được nhận; trả ID lần gửi lại.
func (s *sendLab) resendGap(t *testing.T, gap string) string {
	t.Helper()
	out, err := s.client.StartSiemResend(t.Context(), &integrationv1.StartSiemResendRequest{Actor: actor("administrator"), GapId: gap})
	require.NoError(t, err)
	return out.GetId()
}

// resendGapAndWait gửi lại một khoảng và chờ tới khi nó xong.
func (s *sendLab) resendGapAndWait(t *testing.T, gap string) *integrationv1.SiemResend {
	t.Helper()
	return s.waitResend(t, s.resendGap(t, gap), "done")
}

// waitResend chờ tới khi lần gửi lại id có trạng thái state rồi trả nó.
func (s *sendLab) waitResend(t *testing.T, id, state string) *integrationv1.SiemResend {
	t.Helper()
	var resend *integrationv1.SiemResend
	eventually(t, func() bool {
		resend = s.overview().GetResend()
		return resend.GetId() == id && resend.GetState() == state
	}, "lần gửi lại ở trạng thái "+state)
	return resend
}

// auditsOf trả các bản ghi kiểm toán của một hành động.
func (s *sendLab) auditsOf(t *testing.T, action string) []auditRow {
	t.Helper()
	var out []auditRow
	for _, row := range s.audits(t) {
		if row.Action == action {
			out = append(out, row)
		}
	}
	return out
}

// resendRows đếm dòng siem_sent còn giữ của các lần gửi lại.
func (s *sendLab) resendRows(t *testing.T) int {
	t.Helper()
	var rows int
	require.NoError(t, s.admin.QueryRowContext(t.Context(),
		"SELECT count(*) FROM siem_sent WHERE stream <> '00000000-0000-0000-0000-000000000000'").Scan(&rows))
	return rows
}

// gapOf tắt SIEM, để publish ghi các bản lúc đang tắt, bật lại và trả khoảng đã đóng cùng
// version mới.
func (s *sendLab) gapOf(t *testing.T, version uint64, port uint16, publish func()) (*integrationv1.SiemGap, uint64) {
	t.Helper()
	version = s.disable(version, port)
	s.openGap(t)
	publish()
	version = s.enable(version, port, 2)
	return s.closedGap(t), version
}

// TestResendingAGapSendsExactlyTheMissingMessages: nút "Gửi lại" của một khoảng gửi đúng các
// bản của khoảng đó, rồi khoảng được đánh dấu đã gửi lại; một bản ghi kiểm toán.
func TestResendingAGapSendsExactlyTheMissingMessages(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	before := s.publishFindings(t, 2)
	delivered(t, before, receiver)

	var missed []uuid.UUID
	gap, _ := s.gapOf(t, version, receiver.Port, func() { missed = s.publishFindings(t, 120) })
	received := len(receiver.Frames())

	id := s.resendGap(t, gap.GetId())
	done := s.waitResend(t, id, "done")

	// "done" chỉ sau khi bộ nhận đã đóng theo, nên lúc này nó đã đọc mọi dòng.
	got := externalIDs(t, receiver.Frames()[received:])
	require.Len(t, got, len(missed), "lần gửi lại chỉ gồm các bản của khoảng")
	delivered(t, append(append([]uuid.UUID{}, before...), missed...), receiver)
	require.EqualValues(t, len(missed), done.GetSentCount())
	require.NotNil(t, done.GetSentUntil())
	require.Empty(t, done.GetErrorCode())
	require.True(t, s.gaps()[0].GetResent())
	require.Zero(t, s.resendRows(t), "lần đã xong không giữ dòng")

	audits := s.auditsOf(t, "integration.siem.resend")
	require.Len(t, audits, 1)
	require.Equal(t, "success", audits[0].Outcome)
	require.Equal(t, gap.GetId(), audits[0].Details["gap_id"])
	require.NotEmpty(t, audits[0].Details["from"])
	require.NotEmpty(t, audits[0].Details["to"])
}

// resendRange gửi lại khoảng giờ [from, to); lỗi của RPC trả nguyên.
func (s *sendLab) resendRange(t *testing.T, from, to time.Time) (string, error) {
	t.Helper()
	out, err := s.client.StartSiemResend(t.Context(), &integrationv1.StartSiemResendRequest{
		Actor: actor(auth.RoleAdministrator), From: timestamppb.New(from), To: timestamppb.New(to),
	})
	return out.GetId(), err
}

// cancel bấm "Huỷ" ở lần gửi lại id.
func (s *sendLab) cancel(t *testing.T, id string) error {
	t.Helper()
	_, err := s.client.CancelSiemResend(t.Context(), &integrationv1.CancelSiemResendRequest{Actor: actor(auth.RoleAdministrator), Id: id})
	return err
}

// deliveries đếm số lần mỗi ID có trong lines.
func deliveries(t *testing.T, lines []string) map[uuid.UUID]int {
	t.Helper()
	got := map[uuid.UUID]int{}
	for _, line := range lines {
		for id := range externalIDs(t, []string{line}) {
			got[id]++
		}
	}
	return got
}

// TestResendingATimeRangeSendsItsMessagesAgainWithTheSameIDs: khoảng giờ tính theo giờ bản
// tin lên topic; chỉ bản trong khoảng và đạt mức tối thiểu hiện tại được gửi, giữ nguyên ID.
func TestResendingATimeRangeSendsItsMessagesAgainWithTheSameIDs(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	now := time.Now().UTC().Truncate(time.Millisecond)

	early := s.publishAt(t, now.Add(-3*time.Hour), 2)
	inside := s.publishAt(t, now.Add(-2*time.Hour), 3)
	low := finding(t, func(m *alertcontract.Message) { m.Severity = alertcontract.SeverityLow })
	lowRecord := record(t, low)
	lowRecord.Timestamp = now.Add(-2 * time.Hour)
	s.publish(t, lowRecord)
	late := s.publishAt(t, now.Add(-time.Hour), 2)
	all := append(append(append(append([]uuid.UUID{}, early...), inside...), late...), low.OccurrenceID)
	delivered(t, all, receiver) // Lần đầu, qua luồng chính (mức tối thiểu 2 nên gồm cả bản Thấp).
	original := externalIDs(t, receiver.Frames())

	// Nâng mức tối thiểu rồi mới gửi lại: lần gửi lại lọc theo mức hiện tại.
	req := s.config(version, receiver.Port)
	req.Enabled, req.MinSeverity = true, alertcontract.SeverityMedium
	s.save(req)

	id, err := s.resendRange(t, now.Add(-150*time.Minute), now.Add(-90*time.Minute))
	require.NoError(t, err)
	done := s.waitResend(t, id, contract.ResendDone)
	require.EqualValues(t, 3, done.GetSentCount())
	require.Equal(t, now.Add(-2*time.Hour), done.GetSentUntil().AsTime())

	count := deliveries(t, receiver.Frames())
	for _, id := range inside {
		require.Equal(t, 2, count[id], "bản trong khoảng tới lần thứ hai")
	}
	for _, id := range append(append(append([]uuid.UUID{}, early...), late...), low.OccurrenceID) {
		require.Equal(t, 1, count[id], "bản ngoài khoảng hay dưới mức không được gửi lại")
	}
	// externalIDs đòi mọi bản trùng giống hệt bản đầu: cùng ID, cùng dòng.
	require.Equal(t, original, externalIDs(t, receiver.Frames()))
}

// TestResendRequestsOutsideTheRulesAreRefused: khoảng cũ hơn 7 ngày và khoảng sai bị từ chối
// kèm ô sai; SIEM tắt và đang có lần khác thì FAILED_PRECONDITION; không lần nào được tạo.
func TestResendRequestsOutsideTheRulesAreRefused(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	now := time.Now()

	_, err := s.resendRange(t, now.Add(-time.Hour), now)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Equal(t, contract.ReasonSIEMDisabled, rpcerr.Reason(err), "chưa khai SIEM")

	siemNetwork := newProxy(t, 1) // Không nối được: lần gửi lại ở lại "đang chạy".
	siemNetwork.setDown(true)
	version := s.enable(0, siemNetwork.Port, 2)
	s.publishFindings(t, 1)

	for name, c := range map[string]struct {
		from, to     time.Time
		field, value string
	}{
		"quá 7 ngày":            {now.Add(-8 * 24 * time.Hour), now, "from", contract.FieldOutOfRange},
		"cuối trước đầu":        {now.Add(-time.Hour), now.Add(-2 * time.Hour), "to", contract.FieldInvalid},
		"khoảng rỗng":           {now.Add(-time.Hour), now.Add(-time.Hour), "to", contract.FieldInvalid},
		"cả khoảng ở tương lai": {now.Add(time.Hour), now.Add(2 * time.Hour), "from", contract.FieldOutOfRange},
	} {
		_, err := s.resendRange(t, c.from, c.to)
		require.Equal(t, map[string]string{c.field: c.value}, refused(t, err), name)
	}
	_, err = s.client.StartSiemResend(t.Context(), &integrationv1.StartSiemResendRequest{Actor: actor(auth.RoleAdministrator)})
	require.Equal(t, map[string]string{"from": contract.FieldRequired, "to": contract.FieldRequired}, refused(t, err))
	for _, gap := range []string{"không phải uuid", uuid.NewString()} {
		_, err = s.client.StartSiemResend(t.Context(), &integrationv1.StartSiemResendRequest{Actor: actor(auth.RoleAdministrator), GapId: gap})
		require.Equal(t, map[string]string{"gap_id": contract.FieldInvalid}, refused(t, err), gap)
	}
	require.Nil(t, s.overview().GetResend(), "lời bị từ chối không tạo lần nào")
	require.Empty(t, s.auditsOf(t, contract.ActionSIEMResend))

	// to quá xa thì được kẹp về gần now, không bị từ chối.
	id, err := s.resendRange(t, now.Add(-7*24*time.Hour+time.Minute), now.Add(48*time.Hour))
	require.NoError(t, err)
	running := s.waitResend(t, id, contract.ResendRunning)
	require.WithinDuration(t, time.Now().Add(time.Minute), running.GetTo().AsTime(), 30*time.Second)

	_, err = s.resendRange(t, now.Add(-time.Hour), now)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Equal(t, contract.ReasonResendRunning, rpcerr.Reason(err))
	require.Len(t, s.auditsOf(t, contract.ActionSIEMResend), 1, "mỗi lần gửi lại đúng một bản ghi")

	s.disable(version, siemNetwork.Port)
	_, err = s.resendRange(t, now.Add(-time.Hour), now)
	require.Equal(t, contract.ReasonSIEMDisabled, rpcerr.Reason(err))
}

// TestOnlyAdministratorStartsAndCancelsResends: SOC Analyst và Read-only bị từ chối.
func TestOnlyAdministratorStartsAndCancelsResends(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	for _, role := range []string{auth.RoleSOCAnalyst, auth.RoleReadOnly, ""} {
		_, err := s.client.StartSiemResend(t.Context(), &integrationv1.StartSiemResendRequest{
			Actor: actor(role), From: timestamppb.New(time.Now().Add(-time.Hour)), To: timestamppb.Now(),
		})
		require.Equal(t, codes.PermissionDenied, status.Code(err), role)
		_, err = s.client.CancelSiemResend(t.Context(), &integrationv1.CancelSiemResendRequest{Actor: actor(role), Id: uuid.NewString()})
		require.Equal(t, codes.PermissionDenied, status.Code(err), role)
	}
}

// slowResend dựng một lab mà lần gửi lại chạy chậm, có một khoảng chưa gửi gồm count bản và
// đang gửi lại khoảng đó, đã tới bộ nhận ít nhất vài dòng.
type slowResend struct {
	*sendLab
	receiver *tlstest.Receiver
	version  uint64
	gap      string      // ID khoảng đang gửi lại.
	id       string      // ID lần gửi lại.
	missed   []uuid.UUID // Các bản của khoảng.
}

// newSlowResend như mô tả ở slowResend; rate là trần dòng mỗi giây.
func newSlowResend(t *testing.T, count, rate int) *slowResend {
	t.Helper()
	s := newSendLab(t, func(o *siem.LoopOptions) { o.ResendRate = rate })
	r := &slowResend{sendLab: s, receiver: tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)}
	version := s.enable(0, r.receiver.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	gap, version := s.gapOf(t, version, r.receiver.Port, func() { r.missed = s.publishFindings(t, count) })
	r.version, r.gap = version, gap.GetId()
	r.id = s.resendGap(t, r.gap)
	eventually(t, func() bool { return len(r.receiver.Frames()) >= 10 }, "đang gửi lại")
	return r
}

// stopsSending chờ một khoảng rồi đòi bộ nhận không có thêm quá extra dòng: lần gửi lại đã dừng.
func (r *slowResend) stopsSending(t *testing.T, extra int) {
	t.Helper()
	before := len(r.receiver.Frames())
	time.Sleep(time.Second) // Không có sự kiện nào để chờ: đang khẳng định là không còn gì xảy ra.
	require.LessOrEqual(t, len(r.receiver.Frames()), before+extra, "lần đã dừng không được gửi tiếp")
	require.Less(t, len(externalIDs(t, r.receiver.Frames())), len(r.missed), "dừng trước khi gửi hết")
}

// TestNewAlertsAreNotSlowerWhileAResendRuns: lần gửi lại chạy trên kết nối riêng, nên bản
// tin mới tới SIEM ngay trong lúc nó còn đang gửi.
func TestNewAlertsAreNotSlowerWhileAResendRuns(t *testing.T) {
	t.Parallel()
	r := newSlowResend(t, 600, 100) // Lần gửi lại mất chừng 6 giây.
	fresh := r.publishFindings(t, 5)
	started := time.Now()
	eventually(t, func() bool {
		got := externalIDs(t, r.receiver.Frames())
		for _, id := range fresh {
			if _, ok := got[id]; !ok {
				return false
			}
		}
		return true
	}, "bản tin mới tới SIEM")
	require.Less(t, time.Since(started), 2*time.Second)
	require.Equal(t, contract.ResendRunning, r.overview().GetResend().GetState(), "lúc đó lần gửi lại còn đang chạy")
	r.waitResend(t, r.id, contract.ResendDone)
	delivered(t, append(r.missed, fresh...), r.receiver)
}

// TestResendKeepsToItsRate: trần dòng mỗi giây được giữ.
func TestResendKeepsToItsRate(t *testing.T) {
	t.Parallel()
	started := time.Now()
	r := newSlowResend(t, 300, 200)
	r.waitResend(t, r.id, contract.ResendDone)
	require.Greater(t, time.Since(started), 1300*time.Millisecond, "300 dòng ở 200 dòng/giây cần chừng 1,5 giây")
	delivered(t, r.missed, r.receiver)
}

// TestCancellingAResendStopsIt: huỷ thì lần đó "cancelled", không gửi tiếp, khoảng chưa được
// coi là đã gửi lại; huỷ lần nữa hay huỷ ID lạ bị từ chối.
func TestCancellingAResendStopsIt(t *testing.T) {
	t.Parallel()
	r := newSlowResend(t, 500, 50)
	require.NoError(t, r.cancel(t, r.id))
	r.waitResend(t, r.id, contract.ResendCancelled)
	r.stopsSending(t, 5)
	require.False(t, r.gaps()[0].GetResent())
	require.Zero(t, r.resendRows(t))
	require.Len(t, r.auditsOf(t, contract.ActionSIEMResend), 1)
	require.Len(t, r.auditsOf(t, contract.ActionSIEMResendCancel), 1)

	err := r.cancel(t, r.id)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Equal(t, contract.ReasonResendNotRunning, rpcerr.Reason(err))
	require.Equal(t, codes.NotFound, status.Code(r.cancel(t, uuid.NewString())))
	require.Equal(t, codes.NotFound, status.Code(r.cancel(t, "không phải uuid")))
	require.Len(t, r.auditsOf(t, contract.ActionSIEMResendCancel), 1, "lần bị từ chối không ghi như đã huỷ")

	r.resendGapAndWait(t, r.gap) // Huỷ rồi vẫn gửi lại được cả khoảng.
	delivered(t, r.missed, r.receiver)
}

// TestDisablingStopsARunningResend: tắt trong lúc gửi lại thì lần đó dừng với SIEM_DISABLED,
// khoảng vẫn gửi lại được và đủ.
func TestDisablingStopsARunningResend(t *testing.T) {
	t.Parallel()
	r := newSlowResend(t, 500, 50)
	version := r.disable(r.version, r.receiver.Port)
	stopped := r.waitResend(t, r.id, contract.ResendCancelled)
	require.Equal(t, contract.CodeSIEMDisabled, stopped.GetErrorCode())
	r.stopsSending(t, 5)
	require.Zero(t, r.resendRows(t))

	r.enable(version, r.receiver.Port, 2)
	r.resendGapAndWait(t, r.gap)
	delivered(t, r.missed, r.receiver)
}

// TestChangingTheDestinationStopsARunningResend: đổi đích trong lúc gửi lại thì lần đó dừng
// với DESTINATION_CHANGED, đích cũ không nhận thêm và đích mới không nhận phần của nó.
func TestChangingTheDestinationStopsARunningResend(t *testing.T) {
	t.Parallel()
	r := newSlowResend(t, 500, 50)
	other := tlstest.NewReceiver(t, serverTLS(r.server), tlstest.CloseCleanly)
	req := r.config(r.version, other.Port)
	req.Enabled, req.MinSeverity = true, 2
	r.save(req)

	stopped := r.waitResend(t, r.id, contract.ResendCancelled)
	require.Equal(t, contract.CodeDestinationChanged, stopped.GetErrorCode())
	r.stopsSending(t, 5)
	require.Empty(t, other.Frames(), "đích mới không tự nhận phần của lần đã dừng")
	require.False(t, r.gaps()[0].GetResent())

	r.resendGapAndWait(t, r.gap)
	delivered(t, r.missed, other)
}

// TestAKilledServiceContinuesTheResend: giết Integration Service giữa một lần gửi lại (không
// đóng sạch, không defer nào chạy) thì bản chạy sau làm tiếp tới xong và không thiếu bản nào.
func TestAKilledServiceContinuesTheResend(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	s.stop() // Luồng trong tiến trình test nhường khoá gửi cho tiến trình con.
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	version := s.enable(0, siemNetwork.Port, 2)
	killService := s.startSender(t)
	eventually(t, func() bool { return s.position(t) == 0 }, "lần bật đã áp")
	var missed []uuid.UUID
	gap, _ := s.gapOf(t, version, siemNetwork.Port, func() { missed = s.publishFindings(t, 2500) })

	id := s.resendGap(t, gap.GetId()) // 500 dòng/giây: chừng 5 giây.
	eventually(t, func() bool { return len(receiver.Frames()) >= 200 }, "đang gửi lại")
	siemNetwork.stall() // Phần ghi từ đây nằm lại trong bộ đệm.
	before := s.overview().GetResend().GetSentCount()
	eventually(t, func() bool { return s.overview().GetResend().GetSentCount() >= before+300 }, "đã ghi quá chỗ SIEM đọc tới")
	siemNetwork.cut()
	killService()
	require.Equal(t, contract.ResendRunning, s.overview().GetResend().GetState(), "giết giữa chừng thì chưa xong")
	require.Less(t, len(externalIDs(t, receiver.Frames())), len(missed))

	siemNetwork.setDown(false)
	s.startSender(t)
	s.waitResend(t, id, contract.ResendDone)
	delivered(t, missed, receiver)
}

// TestACutConnectionDuringAResendIsSentAgain: kết nối gửi lại đứt khi SIEM còn dữ liệu chưa
// đọc thì phần đó được gửi lại; lần gửi lại không "done" khi chưa nối lại được.
func TestACutConnectionDuringAResendIsSentAgain(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, func(o *siem.LoopOptions) { o.ResendRate = 1000 })
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	version := s.enable(0, siemNetwork.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	var missed []uuid.UUID
	gap, _ := s.gapOf(t, version, siemNetwork.Port, func() { missed = s.publishFindings(t, 800) })

	id := s.resendGap(t, gap.GetId())
	eventually(t, func() bool { return len(receiver.Frames()) >= 50 }, "đang gửi lại")
	siemNetwork.stall()
	eventually(t, func() bool { return s.overview().GetResend().GetSentCount() == 800 }, "đã ghi hết lên kết nối")
	require.Less(t, len(externalIDs(t, receiver.Frames())), len(missed))
	siemNetwork.cut()
	eventually(t, func() bool { return s.overview().GetResend().GetErrorCode() != "" }, "lỗi kết nối hiện ở lần gửi lại")
	stuck := s.overview().GetResend()
	require.Equal(t, contract.ResendRunning, stuck.GetState())
	require.False(t, s.gaps()[0].GetResent())

	siemNetwork.setDown(false)
	done := s.waitResend(t, id, contract.ResendDone)
	require.EqualValues(t, 800, done.GetSentCount(), "tiến độ không đếm bản gửi lại sau khi đứt")
	require.Empty(t, done.GetErrorCode())
	delivered(t, missed, receiver)
}

// TestAResendIsNeverDoneWhileTheSIEMDoesNotConfirm: SIEM không đóng theo, hay đóng bằng RST,
// thì không lần đóng nào xác nhận được gì: lần gửi lại ở lại "running" và nêu mã lỗi.
func TestAResendIsNeverDoneWhileTheSIEMDoesNotConfirm(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		behavior tlstest.Behavior
		code     string
	}{
		"không đóng theo": {tlstest.NeverClose, contract.CodePeerNotClosing},
		"đóng bằng RST":   {tlstest.CloseThenReset, contract.CodeConnectionLost},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSendLab(t, func(o *siem.LoopOptions) { o.CloseTimeout = 300 * time.Millisecond })
			good := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
			bad := tlstest.NewReceiver(t, serverTLS(s.server), c.behavior)
			version := s.enable(0, good.Port, 2)
			s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
			gap, version := s.gapOf(t, version, good.Port, func() { s.publishFindings(t, 20) })
			req := s.config(version, bad.Port)
			req.Enabled, req.MinSeverity = true, 2
			s.save(req)

			id := s.resendGap(t, gap.GetId())
			eventually(t, func() bool { return s.overview().GetResend().GetErrorCode() == c.code }, "mã lỗi "+c.code)
			time.Sleep(1500 * time.Millisecond) // Đủ cho vài lượt gửi lại toàn bộ; đang khẳng định nó không bao giờ xong.
			resend := s.overview().GetResend()
			require.Equal(t, id, resend.GetId())
			require.Equal(t, contract.ResendRunning, resend.GetState())
			require.False(t, s.gaps()[0].GetResent())
		})
	}
}

// TestRecordsExpiringDuringAResendFailIt: topic xoá phần còn phải gửi giữa chừng thì lần đó
// "failed" với RANGE_EXPIRED, không bao giờ "done", khoảng không được đánh dấu đã gửi lại.
func TestRecordsExpiringDuringAResendFailIt(t *testing.T) {
	t.Parallel()
	r := newSlowResend(t, 500, 50)
	rpk(t, "topic", "trim-prefix", r.topic, "--offset", "450", "--no-confirm")
	failed := r.waitResend(t, r.id, contract.ResendFailed)
	require.Equal(t, contract.CodeRangeExpired, failed.GetErrorCode())
	require.False(t, r.gaps()[0].GetResent())
	require.Zero(t, r.resendRows(t))
	require.Less(t, len(externalIDs(t, r.receiver.Frames())), len(r.missed))
}

// TestATimeRangeWhoseStartWasDeletedEndsFailed: topic đã xoá phần đầu của khoảng trước khi
// bấm: phần còn lại được gửi, nhưng lần đó kết thúc "failed", không báo xong.
func TestATimeRangeWhoseStartWasDeletedEndsFailed(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	now := time.Now().UTC().Truncate(time.Millisecond)
	gone := s.publishAt(t, now.Add(-2*time.Hour), 3)
	kept := s.publishAt(t, now.Add(-time.Hour), 3)
	delivered(t, append(append([]uuid.UUID{}, gone...), kept...), receiver)
	eventually(t, func() bool { return s.position(t) == 6 }, "đã commit")
	rpk(t, "topic", "trim-prefix", s.topic, "--offset", "3", "--no-confirm")

	id, err := s.resendRange(t, now.Add(-3*time.Hour), now)
	require.NoError(t, err)
	failed := s.waitResend(t, id, contract.ResendFailed)
	require.Equal(t, contract.CodeRangeExpired, failed.GetErrorCode())
	require.EqualValues(t, 3, failed.GetSentCount(), "phần còn trên topic vẫn được gửi")
	count := deliveries(t, receiver.Frames())
	for _, id := range kept {
		require.Equal(t, 2, count[id])
	}

	// Khoảng bắt đầu sau bản cũ nhất còn lại thì không thiếu gì: done.
	id, err = s.resendRange(t, now.Add(-30*time.Minute), now)
	require.NoError(t, err)
	s.waitResend(t, id, contract.ResendDone)
}

// TestARecreatedTopicFailsTheResendAndLosesItsGaps: topic bị tạo lại thì offset của lần gửi
// lại và của khoảng vô nghĩa: lần đó "failed", khoảng hiện là đã mất.
func TestARecreatedTopicFailsTheResendAndLosesItsGaps(t *testing.T) {
	t.Parallel()
	r := newSlowResend(t, 500, 50)
	rpk(t, "topic", "delete", r.topic)
	kafka.PurgeTopicsFromClient(r.topic) // Client gửi bản ghi cũng nhớ ID của topic cũ.
	r.createTopic(t)
	failed := r.waitResend(t, r.id, contract.ResendFailed)
	require.Equal(t, contract.CodeRangeExpired, failed.GetErrorCode())
	eventually(t, func() bool {
		for _, gap := range r.gaps() {
			if gap.GetId() == r.gap {
				return gap.GetLost() && !gap.GetResent()
			}
		}
		return false
	}, "khoảng của topic cũ hiện là đã mất")
	_, err := r.client.StartSiemResend(t.Context(), &integrationv1.StartSiemResendRequest{Actor: actor(auth.RoleAdministrator), GapId: r.gap})
	require.Equal(t, map[string]string{"gap_id": contract.FieldInvalid}, refused(t, err))
}

// TestResendingAGapWhoseRecordsExpiredFailsAndShowsItLost: khoảng mà topic đã xoá hết thì gửi
// lại "failed", và khoảng hiện là đã mất chứ không còn nút gửi lại.
func TestResendingAGapWhoseRecordsExpiredFailsAndShowsItLost(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	gap, _ := s.gapOf(t, version, receiver.Port, func() { s.publishFindings(t, 4) })
	rpk(t, "topic", "trim-prefix", s.topic, "--offset", "4", "--no-confirm")

	failed := s.waitResend(t, s.resendGap(t, gap.GetId()), contract.ResendFailed)
	require.Equal(t, contract.CodeRangeExpired, failed.GetErrorCode())
	require.Zero(t, failed.GetSentCount())
	require.True(t, s.gaps()[0].GetLost())
	require.False(t, s.gaps()[0].GetResent())
}

// TestARestoreUnderARunningResendLosesNothing: PostgreSQL được khôi phục về bản chụp cũ hơn
// trong lúc lần gửi lại đang chạy (06.22 mục 6.6). Chỗ đọc trong bộ nhớ khi đó đi trước kho.
// Nếu luồng ghi tiếp từ đó thì next_offsets nhảy qua phần vừa khôi phục, lần đứt sau gửi lại
// quá muộn và lần gửi lại báo "done" trong khi SIEM thiếu bản tin.
func TestARestoreUnderARunningResendLosesNothing(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, func(o *siem.LoopOptions) { o.ResendRate = 500 })
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	version := s.enable(0, siemNetwork.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	var missed []uuid.UUID
	gap, _ := s.gapOf(t, version, siemNetwork.Port, func() { missed = s.publishFindings(t, 2000) })

	id := s.resendGap(t, gap.GetId())
	eventually(t, func() bool { return len(receiver.Frames()) >= 50 }, "đang gửi lại")
	siemNetwork.stall() // Từ đây dòng ghi ra nằm trong bộ đệm, chưa tới nơi.
	written := s.overview().GetResend().GetSentCount()
	eventually(t, func() bool { return s.overview().GetResend().GetSentCount() >= written+300 }, "đã ghi quá chỗ SIEM đọc tới")

	// Bản sao lưu chụp lúc lần gửi lại vừa tạo: chưa xử lý gì, chưa có dòng nào.
	_, err := s.admin.ExecContext(t.Context(), "UPDATE siem_resend SET next_offsets = start_offsets, sent_count = 0 WHERE id = $1", id)
	require.NoError(t, err)
	_, err = s.admin.ExecContext(t.Context(), "DELETE FROM siem_sent WHERE stream = $1", id)
	require.NoError(t, err)
	// Cho luồng một lúc để ghi tiếp, là lúc code thiếu phép so sẽ ghi đè lên phần vừa khôi
	// phục. Không đòi: bộ đệm của máy chạy test có thể đã đầy, khi đó lệnh ghi chỉ nằm chờ.
	for until := time.Now().Add(2 * time.Second); s.overview().GetResend().GetSentCount() == 0 && time.Now().Before(until); {
		time.Sleep(pollEvery)
	}
	siemNetwork.cut() // Phần trong bộ đệm mất.
	siemNetwork.setDown(false)

	s.waitResend(t, id, contract.ResendDone)
	delivered(t, missed, receiver)
}
