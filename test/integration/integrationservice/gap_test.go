package integrationservice_test

// Kiểm khoảng chưa gửi của lúc SIEM tắt (LLD 06.22 mục 6.1): bật lại thì không tự gửi bù,
// trang Tích hợp nêu đúng khoảng, gồm cả dòng đã ghi mà SIEM chưa xác nhận. Mọi lời khẳng
// định về việc giao đều xem ở bộ nhận, theo ID bản tin.

import (
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
)

// disable lưu cấu hình trỏ tới port với công tắc Bật tắt, như Administrator bấm tắt. Trả
// version mới.
func (s *sendLab) disable(version uint64, port uint16) uint64 {
	s.t.Helper()
	req := s.config(version, port) // Enabled để mặc định false.
	req.MinSeverity = 2            // Cùng mức với lúc bật, để chỉ công tắc đổi.
	return s.save(req)
}

// gaps đọc các khoảng chưa gửi mà trang Tích hợp hiện, mới trước.
func (s *sendLab) gaps() []*integrationv1.SiemGap {
	s.t.Helper()
	return s.overview().GetGaps()
}

// closedGap chờ tới khi khoảng mới nhất đã có điểm cuối (luồng đã áp lần bật lại) rồi trả nó.
func (s *sendLab) closedGap(t *testing.T) *integrationv1.SiemGap {
	t.Helper()
	var gap *integrationv1.SiemGap
	eventually(t, func() bool {
		gaps := s.gaps()
		if len(gaps) == 0 || gaps[0].GetTo() == nil {
			return false
		}
		gap = gaps[0]
		return true
	}, "khoảng chưa gửi đã đóng")
	return gap
}

// openGap chờ tới khi trang Tích hợp thấy khoảng đang mở (SIEM còn tắt) rồi trả nó.
func (s *sendLab) openGap(t *testing.T) *integrationv1.SiemGap {
	t.Helper()
	var gap *integrationv1.SiemGap
	eventually(t, func() bool {
		gaps := s.gaps()
		if len(gaps) == 0 || gaps[0].GetTo() != nil {
			return false
		}
		gap = gaps[0]
		return true
	}, "khoảng chưa gửi đang mở")
	return gap
}

// publishAt ghi count cảnh báo mới mang giờ at trên topic và trả ID bản tin của chúng.
// Topic của test giữ giờ của bên gửi (CreateTime) nên test đặt được giờ trên topic.
func (s *sendLab) publishAt(t *testing.T, at time.Time, count int) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, 0, count)
	records := make([]*kgo.Record, 0, count)
	for range count {
		m := finding(t, nil)
		ids = append(ids, m.OccurrenceID)
		r := record(t, m)
		r.Timestamp = at // Giờ "bản tin lên topic" mà luồng gửi lại lọc theo.
		records = append(records, r)
	}
	s.publish(t, records...)
	return ids
}

// TestMessagesPublishedWhileDisabledAreNotSentAndTheGapIsShown: tắt thì bản tin mới không
// được gửi; bật lại thì không tự gửi bù, và trang nêu đúng khoảng đó.
func TestMessagesPublishedWhileDisabledAreNotSentAndTheGapIsShown(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	before := s.publishFindings(t, 2)
	delivered(t, before, receiver)

	version = s.disable(version, receiver.Port)
	open := s.openGap(t)
	require.False(t, open.GetLost())
	require.False(t, open.GetResent())
	at := time.Now().UTC().Truncate(time.Millisecond) // Topic chỉ giữ tới mili giây.
	s.publishAt(t, at, 3)
	s.enable(version, receiver.Port, 2)

	closed := s.closedGap(t)
	require.Equal(t, open.GetId(), closed.GetId(), "vẫn là khoảng của lần tắt đó")
	require.False(t, closed.GetFrom().AsTime().After(at), "khoảng phải bắt đầu trước bản đầu tiên chưa gửi")
	require.False(t, closed.GetTo().AsTime().Before(at), "khoảng phải kéo tới lúc bật lại")
	require.False(t, closed.GetResent())

	after := s.publishFindings(t, 1)
	// Bộ nhận có đúng các bản trước khi tắt và sau khi bật lại, không có bản nào của lúc tắt.
	delivered(t, append(append([]uuid.UUID{}, before...), after...), receiver)
	require.Len(t, s.gaps(), 1)
}

// TestTheGapIncludesLinesWrittenButNotConfirmed: dòng đã ghi và commit mà SIEM chưa nhận,
// rồi người dùng tắt lúc kết nối đang đứt: khoảng phải gồm cả chúng.
func TestTheGapIncludesLinesWrittenButNotConfirmed(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	version := s.enable(0, siemNetwork.Port, 2)
	first := s.publishFindings(t, 1)
	delivered(t, first, receiver)

	siemNetwork.stall()
	buffered := s.publishFindings(t, 200)
	eventually(t, func() bool { return s.position(t) == 201 }, "mọi dòng đã ghi lên kết nối và đã commit")
	require.Less(t, len(externalIDs(t, receiver.Frames())), 201, "SIEM treo thì phải còn dòng chưa tới")
	siemNetwork.cut() // SIEM chết: dữ liệu trong bộ đệm mất.
	version = s.disable(version, siemNetwork.Port)
	s.openGap(t)
	siemNetwork.setDown(false)
	s.enable(version, siemNetwork.Port, 2)

	s.resendGapAndWait(t, s.closedGap(t).GetId())
	delivered(t, append(first, buffered...), receiver)
}

// TestTheGapStartsAtTheFirstUnsentMessageOfABacklog: SIEM đang ngừng và đang tồn thì tắt:
// khoảng chưa gửi bắt đầu từ bản tồn cũ nhất, không phải từ lúc tắt.
func TestTheGapStartsAtTheFirstUnsentMessageOfABacklog(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	siemNetwork.setDown(true) // SIEM ngừng ngay từ đầu: chưa dòng nào được ghi.
	version := s.enable(0, siemNetwork.Port, 2)
	eventually(t, func() bool { return s.position(t) == 0 }, "lần bật đã áp")
	oldest := time.Now().Add(-3 * time.Hour).UTC().Truncate(time.Millisecond)
	backlog := s.publishAt(t, oldest, 4)

	version = s.disable(version, siemNetwork.Port)
	require.Equal(t, oldest, s.openGap(t).GetFrom().AsTime(), "khoảng bắt đầu từ bản tồn cũ nhất")
	siemNetwork.setDown(false)
	s.enable(version, siemNetwork.Port, 2)

	s.resendGapAndWait(t, s.closedGap(t).GetId())
	delivered(t, backlog, receiver)
}

// TestAQuickOffAndOnWhileTheSenderIsStoppedStillRecordsTheGap: tắt rồi bật lại mà luồng gửi
// chưa kịp thấy (dịch vụ đang dừng) thì vẫn có khoảng, và không tự gửi bù.
func TestAQuickOffAndOnWhileTheSenderIsStoppedStillRecordsTheGap(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	first := s.publishFindings(t, 1)
	delivered(t, first, receiver)
	eventually(t, func() bool { return s.position(t) == 1 }, "đã commit")
	s.stop()

	version = s.disable(version, receiver.Port)
	missed := s.publishFindings(t, 3)
	s.enable(version, receiver.Port, 2)
	s.startLoop(t, prometheus.NewRegistry(), nil)

	gap := s.closedGap(t)
	after := s.publishFindings(t, 1)
	delivered(t, append(append([]uuid.UUID{}, first...), after...), receiver)
	s.resendGapAndWait(t, gap.GetId())
	delivered(t, append(append(append([]uuid.UUID{}, first...), after...), missed...), receiver)
}

// TestEnableThenDisableThatTheSenderNeverSawIsStillAGap: bật rồi tắt lại trong lúc luồng gửi
// đang dừng: bản tin lên topic từ lúc bật chưa được gửi, nên phải nằm trong khoảng.
func TestEnableThenDisableThatTheSenderNeverSawIsStillAGap(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	s.stop()
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.publish(t, record(t, finding(t, nil))) // Trước khi bật: không thuộc khoảng nào.
	version := s.enable(0, receiver.Port, 2)
	missed := s.publishFindings(t, 2)
	version = s.disable(version, receiver.Port)
	s.startLoop(t, prometheus.NewRegistry(), nil)

	open := s.openGap(t)
	s.enable(version, receiver.Port, 2)
	gap := s.closedGap(t)
	require.Equal(t, open.GetId(), gap.GetId())
	s.resendGapAndWait(t, gap.GetId())
	delivered(t, missed, receiver)
}

// TestAPeriodWithNothingToSendLeavesNoGap: tắt rồi bật lại mà không có bản tin nào thì không
// có gì để hiện.
func TestAPeriodWithNothingToSendLeavesNoGap(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)

	version = s.disable(version, receiver.Port)
	s.openGap(t)
	s.enable(version, receiver.Port, 2)
	eventually(t, func() bool { return len(s.gaps()) == 0 }, "khoảng rỗng được bỏ")
}

// TestDisablingWhileTheConnectionIsBrokenCountsTheLastFiveMinutesToo: tắt lúc kết nối đã đứt
// thì khoảng gồm cả dòng đã được xác nhận trong 5 phút trước đó (mục 6.1): SIEM có thể đã
// đọc chúng vào bộ nhớ rồi chết.
func TestDisablingWhileTheConnectionIsBrokenCountsTheLastFiveMinutesToo(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	version := s.enable(0, siemNetwork.Port, 2)
	confirmed := s.publishFindings(t, 2)
	delivered(t, confirmed, receiver)
	eventually(t, func() bool { return s.position(t) == 2 }, "đã commit")
	clock.advance(46 * time.Second) // Tới nhịp đóng sạch: hai dòng được xác nhận.
	s.waitForCleanClose(t, time.Time{})

	siemNetwork.setDown(true)
	siemNetwork.cut()
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING)
	version = s.disable(version, siemNetwork.Port)
	s.openGap(t)
	siemNetwork.setDown(false)
	s.enable(version, siemNetwork.Port, 2)

	s.resendGapAndWait(t, s.closedGap(t).GetId())
	count := deliveries(t, receiver.Frames())
	for _, id := range confirmed {
		require.Equal(t, 2, count[id], "dòng của 5 phút trước lúc đứt được gửi lại")
	}
}

// TestTheFirstEnableIsKeptUntilTheSenderAppliesIt: bật lần đầu, tắt rồi bật lại trước khi luồng
// gửi áp lần nào (nó đang dừng) thì gửi từ lần bật đầu. Chưa lần bật nào được áp nên không có
// khoảng chưa gửi nào ghi lại đoạn ở giữa: lấy chỗ bắt đầu của lần bật sau cùng là mất nó.
func TestTheFirstEnableIsKeptUntilTheSenderAppliesIt(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	s.stop()
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	early := s.publishFindings(t, 2)
	version = s.disable(version, receiver.Port)
	s.enable(version, receiver.Port, 2)
	late := s.publishFindings(t, 1)
	s.startLoop(t, prometheus.NewRegistry(), nil)

	delivered(t, append(append([]uuid.UUID{}, early...), late...), receiver)
}

// TestACleanCloseKeepsConfirmedLinesTheReplayHasNotReached: sau một lần đứt, luồng đang gửi lại
// dở thì đóng sạch (theo nhịp, hay vì người dùng tắt). Dòng đã xác nhận mà lượt gửi lại chưa tới
// phải còn trong kho dù đã cũ hơn cửa sổ 5 phút: bỏ chúng thì tắt lúc đó không ghi chúng vào
// khoảng chưa gửi, và đứt lần nữa cũng không gửi lại chúng.
func TestACleanCloseKeepsConfirmedLinesTheReplayHasNotReached(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	session, held, err := integrationservice.NewSendStore(l.runtime, l.keyDir).Acquire(t.Context())
	require.NoError(t, err)
	require.True(t, held)
	t.Cleanup(session.Close)
	const keep = 5 * time.Minute

	// Hai lô, cách nhau hơn một giây nên là hai dòng siem_sent: [0, 100) và [100, 200).
	start := time.Now().Add(-time.Hour)
	require.NoError(t, session.Reset(t.Context(), start, siem.Reset{Positions: map[int32]int64{0: 0}}))
	for i := range int64(2) {
		at := start.Add(time.Duration(i) * 2 * time.Second)
		moved, err := session.Commit(t.Context(), siem.Batch{Held: i * 100, From: i * 100, Next: (i + 1) * 100, Written: 100, At: at, FirstAt: at})
		require.NoError(t, err)
		require.True(t, moved)
	}
	require.NoError(t, session.Confirm(t.Context(), start.Add(3*time.Second), map[int32]int64{0: 200}, keep))

	// Kết nối đứt, mười phút sau mới gửi lại được tới offset 100 thì đóng sạch.
	require.NoError(t, session.Confirm(t.Context(), start.Add(10*time.Minute), map[int32]int64{0: 100}, keep))
	window, err := session.Window(t.Context())
	require.NoError(t, err)
	require.Contains(t, window.Partitions, int32(0), "phần lượt gửi lại chưa tới phải còn giữ")
	require.EqualValues(t, 100, window.Partitions[0].Oldest)

	// Lượt gửi lại đi hết thì dòng cũ được dọn như thường.
	require.NoError(t, session.Confirm(t.Context(), start.Add(11*time.Minute), map[int32]int64{0: 200}, keep))
	window, err = session.Window(t.Context())
	require.NoError(t, err)
	require.Empty(t, window.Partitions)
}

// TestACleanCloseForgetsAnErrorTimeAheadOfTheClock: đồng hồ bị chỉnh lùi sau một lần lỗi thì giờ
// lỗi nằm ở tương lai. Để nguyên thì SIEM đã chạy lại vẫn bị coi là chưa từng đóng sạch sau lỗi,
// và quá 15 phút là một cảnh báo sai (mục 8).
func TestACleanCloseForgetsAnErrorTimeAheadOfTheClock(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	session, held, err := integrationservice.NewSendStore(l.runtime, l.keyDir).Acquire(t.Context())
	require.NoError(t, err)
	require.True(t, held)
	t.Cleanup(session.Close)
	now := time.Now().Truncate(time.Microsecond) // PostgreSQL giữ tới micro giây.
	_, err = l.admin.ExecContext(t.Context(), `INSERT INTO siem_status (id, applied_enable_seq, active, updated_at) VALUES (1, 1, true, $1)`, now)
	require.NoError(t, err)
	errorAt := func() sql.NullTime {
		var at sql.NullTime
		require.NoError(t, l.admin.QueryRowContext(t.Context(), "SELECT last_error_at FROM siem_status").Scan(&at))
		return at
	}

	// Chưa lỗi lần nào thì đóng sạch không được tự đặt ra một giờ lỗi.
	require.NoError(t, session.Confirm(t.Context(), now, nil, time.Minute))
	require.False(t, errorAt().Valid)

	require.NoError(t, session.Disconnected(t.Context(), now.Add(time.Hour), "CONNECTION_LOST"))
	require.NoError(t, session.Confirm(t.Context(), now, nil, time.Minute))
	require.False(t, errorAt().Time.After(now), "giờ lỗi ở tương lai phải được kéo về giờ đóng sạch")
}

// TestAGapSurvivesATopicThatLostItsTailWhileDisabled: broker mất phần đuôi topic trong lúc SIEM
// tắt (ID topic giữ nguyên), bản mới ghi vào đúng các offset đó, nên lúc bật lại cuối topic
// không vượt quá chỗ đã tắt. Khoảng đó không được coi là rỗng rồi bị xoá: nó thành "đã mất" và
// phần đang có trên topic thành một khoảng gửi lại được.
func TestAGapSurvivesATopicThatLostItsTailWhileDisabled(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	before := s.publishFindings(t, 2)
	delivered(t, before, receiver)
	version = s.disable(version, receiver.Port)
	s.openGap(t)

	// Không cắt được đuôi topic qua giao thức Kafka: đẩy điểm đầu của khoảng lên quá cuối
	// topic, đúng là trạng thái của kho sau khi topic mất đuôi.
	_, err := s.admin.ExecContext(t.Context(), `UPDATE siem_gap SET from_offsets = '{"0": 100}' WHERE to_offsets IS NULL`)
	require.NoError(t, err)
	missed := s.publishFindings(t, 5)
	// Topic thật còn xoá phần đầu theo hạn: khoảng mới phải bắt đầu ở bản cũ nhất còn lại.
	rpk(t, "topic", "trim-prefix", s.topic, "--offset", "2", "--no-confirm")
	s.enable(version, receiver.Port, 2)

	var usable *integrationv1.SiemGap
	eventually(t, func() bool {
		var lost int
		usable = nil
		for _, gap := range s.gaps() {
			switch {
			case gap.GetLost():
				lost++
			case gap.GetTo() != nil:
				usable = gap
			}
		}
		return lost == 1 && usable != nil
	}, "một khoảng đã mất và một khoảng gửi lại được")

	s.resendGapAndWait(t, usable.GetId())
	delivered(t, append(append([]uuid.UUID{}, before...), missed...), receiver)
}
