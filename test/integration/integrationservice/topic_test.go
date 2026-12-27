package integrationservice_test

// Kiểm việc nhận ra topic cảnh báo bị tạo lại, ngắn lại hay đã xoá theo hạn trong lúc đang
// chạy (LLD 06.22 mục 6.2): phần còn gửi được thì gửi, phần mất thì thành khoảng lost kèm
// một cảnh báo chờ gửi.

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
)

// lostGap là một khoảng đã mất như kho ghi, ở partition 0.
type lostGap struct {
	From, To int64
}

// lostGaps đọc các khoảng lost theo thứ tự ghi.
func (s *sendLab) lostGaps(t *testing.T) []lostGap {
	t.Helper()
	rows, err := s.admin.QueryContext(context.Background(), `SELECT (from_offsets->>'0')::bigint, (to_offsets->>'0')::bigint
		FROM siem_gap WHERE lost ORDER BY to_time`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var gaps []lostGap
	for rows.Next() {
		var gap lostGap
		require.NoError(t, rows.Scan(&gap.From, &gap.To))
		gaps = append(gaps, gap)
	}
	require.NoError(t, rows.Err())
	return gaps
}

// backlogAlerts đếm cảnh báo integration.siem_backlog đã lên topic. Nó chờ bảng chờ
// alert_outbox vơi hết trước: dòng chỉ bị xoá sau khi đã lên topic, nên bảng rỗng nghĩa là
// mọi cảnh báo đã ghi đều đếm được. Đừng gọi nó trong hàm điều kiện của eventually.
func (s *sendLab) backlogAlerts(t *testing.T) int {
	t.Helper()
	eventually(t, func() bool { return s.queuedAlerts(t) == 0 }, "bảng chờ cảnh báo đã vơi")
	return len(s.systemAlerts(t, backlogRule))
}

// TestRecreatedTopicIsNoticedAndTheNewOneIsSentFromTheStart: topic bị xoá rồi tạo lại thì
// luồng tự nhận ra, gửi mọi bản của topic mới và ghi lại rằng topic cũ đã mất.
func TestRecreatedTopicIsNoticedAndTheNewOneIsSentFromTheStart(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	sent := s.publishFindings(t, 2)
	delivered(t, sent, receiver)

	rpk(t, "topic", "delete", s.topic)
	kafka.PurgeTopicsFromClient(s.topic) // Client gửi bản ghi cũng nhớ ID của topic cũ.
	s.createTopic(t)
	sent = append(sent, s.publishFindings(t, 3)...) // Lên topic mới ngay, có thể trước khi luồng nhận ra.
	delivered(t, sent, receiver)

	require.Equal(t, []lostGap{{From: 2, To: 2}}, s.lostGaps(t))
	require.Equal(t, 1, s.backlogAlerts(t))
	// Topic mới có ba bản của test cộng cảnh báo tồn mà Integration Service vừa đưa lên.
	eventually(t, func() bool { return s.position(t) == 4 }, "vị trí theo topic mới")
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
}

// TestRecordsDeletedByRetentionBecomeALostGapAndTheRestIsSent: SIEM ngừng lâu tới mức topic
// xoá bản ghi: phần mất thành khoảng lost kèm cảnh báo và số đo, phần còn lại vẫn tới.
func TestRecordsDeletedByRetentionBecomeALostGapAndTheRestIsSent(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	siemNetwork.setDown(true)
	s.enable(0, siemNetwork.Port, 2)
	eventually(t, func() bool { return s.position(t) == 0 }, "lần bật đã áp")

	sent := s.publishFindings(t, 3)
	rpk(t, "topic", "trim-prefix", s.topic, "--offset", "2", "--no-confirm")
	// Nhận ra ngay khi SIEM còn đang ngừng, không đợi nối lại được.
	eventually(t, func() bool { return len(s.lostGaps(t)) == 1 }, "ghi khoảng đã mất")
	require.Equal(t, []lostGap{{From: 0, To: 2}}, s.lostGaps(t))
	require.Equal(t, 1, s.backlogAlerts(t))
	s.waitForSkipped(t, "expired", 2)

	siemNetwork.setDown(false)
	delivered(t, sent[2:], receiver)
	// Ba bản của test và cảnh báo tồn nối sau chúng.
	eventually(t, func() bool { return s.position(t) == 4 }, "vị trí qua phần đã xoá")
	require.Len(t, s.lostGaps(t), 1, "một lần cắt chỉ ghi một khoảng")
}

// TestUnconfirmedLinesDeletedByRetentionAreALostGap: dòng đã ghi nhưng chưa được xác nhận mà
// topic xoá mất thì không gửi lại được nữa: phải thấy là mất, không được coi là đã gửi.
func TestUnconfirmedLinesDeletedByRetentionAreALostGap(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	s.enable(0, siemNetwork.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	siemNetwork.stall()
	s.publishFindings(t, 4)
	eventually(t, func() bool { return s.position(t) == 4 }, "đã ghi và commit")
	siemNetwork.cut() // Dòng trong bộ đệm mất, và SIEM ngừng hẳn.
	rpk(t, "topic", "trim-prefix", s.topic, "--offset", "3", "--no-confirm")

	eventually(t, func() bool { return len(s.lostGaps(t)) == 1 }, "ghi khoảng đã mất")
	require.Equal(t, []lostGap{{From: 0, To: 3}}, s.lostGaps(t))
	require.Equal(t, 1, s.backlogAlerts(t))
	require.Zero(t, count(t, s.metrics, "edr_integration_siem_skipped_total", "reason=expired"), "các bản này đã từng ghi")
}

// TestConfirmedLinesDeletedByRetentionAreNotALoss: dòng SIEM đã xác nhận bằng đóng sạch mà
// topic xoá thì không mất gì: không khoảng mất, không cảnh báo.
func TestConfirmedLinesDeletedByRetentionAreNotALoss(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	sent := s.publishFindings(t, 3)
	delivered(t, sent, receiver)
	clock.advance(46 * time.Second) // Tới nhịp đóng sạch.
	s.waitForCleanClose(t, time.Time{})

	rpk(t, "topic", "trim-prefix", s.topic, "--offset", "3", "--no-confirm")
	sent = append(sent, s.publishFindings(t, 1)...)
	delivered(t, sent, receiver)
	require.Empty(t, s.lostGaps(t))
	require.Zero(t, s.backlogAlerts(t))
}

// TestShortenedTopicIsReadAgainFromItsStart: topic ngắn lại so với vị trí đã lưu (broker mất
// phần đuôi): bản còn trên topic được gửi lại, phần không còn thành khoảng lost.
func TestShortenedTopicIsReadAgainFromItsStart(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	sent := s.publishFindings(t, 2)
	delivered(t, sent, receiver)
	eventually(t, func() bool { return s.position(t) == 2 }, "đã commit")

	// Redpanda không cho cắt đuôi theo lệnh, nên đẩy vị trí vượt cuối topic để có cùng tình
	// trạng mà luồng nhìn thấy.
	_, err := s.admin.ExecContext(t.Context(), "UPDATE siem_position SET next_offset = 50")
	require.NoError(t, err)
	eventually(t, func() bool { return len(s.lostGaps(t)) == 1 }, "khoảng mất do topic ngắn lại")
	require.Equal(t, 1, s.backlogAlerts(t))
	gaps := s.lostGaps(t)
	require.Len(t, gaps, 1)
	require.EqualValues(t, 50, gaps[0].To)

	sent = append(sent, s.publishFindings(t, 1)...)
	delivered(t, sent, receiver)
	// Hai bản đầu, cảnh báo tồn, rồi bản đưa lên sau.
	eventually(t, func() bool { return s.position(t) == 4 }, "vị trí đặt theo topic")
}
