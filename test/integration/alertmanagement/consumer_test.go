package alertmanagement_test

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// sendMessages gửi n bản tin chia đều cho 5 cảnh báo, mỗi bản tin một lần xảy ra,
// lên partition 0.
func (l *lab) sendMessages(t *testing.T, n int) {
	t.Helper()
	records := make([]*kgo.Record, n)
	for i := range records {
		records[i] = newRecord(t, i%5, nil)
	}
	l.send(t, records...)
}

// events trả tổng số lần của mọi cảnh báo trong kho.
func (l *lab) events(t *testing.T) int64 {
	t.Helper()
	return l.number(t, "SELECT coalesce(sum(event_count), 0) FROM alert")
}

// waitForPosition chờ vị trí đọc trong kho tới đúng offset cho trước.
func (l *lab) waitForPosition(t *testing.T, offset int64) {
	t.Helper()
	eventually(t, func() bool { return l.position(t) == offset }, fmt.Sprintf("vị trí đọc tới %d", offset))
}

// TestConsumerResumesWhereItStopped kiểm đường bình thường: đọc hết, dừng, chạy
// lại thì chỉ đọc phần mới. Lúc dừng phải báo offset cho Redpanda.
func TestConsumerResumesWhereItStopped(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.createTopic(t, 1)
	user := uuid.New()
	l.sendMessages(t, 19)
	l.send(t, phase1Lock(uuid.New(), user)) // Bản ghi khuôn Phase 1 nằm lẫn trên topic lúc nâng cấp.

	first := l.startConsumer(t, nil)
	l.waitForPosition(t, 20)
	eventually(t, func() bool { return first.processed(t) == 20 }, "đếm đủ 20 bản ghi")
	first.stop()
	require.Equal(t, 6, first.count(t, "edr_alert_messages_total", "result=created"))
	require.Zero(t, first.count(t, "edr_alert_messages_total", "result=rejected"), "khuôn cũ không phải bản ghi hỏng")
	require.EqualValues(t, 20, l.groupOffset(t))
	require.EqualValues(t, 20, l.events(t))

	l.sendMessages(t, 3)
	second := l.startConsumer(t, nil)
	l.waitForPosition(t, 23)
	eventually(t, func() bool { return second.processed(t) == 3 }, "chỉ đọc ba bản ghi mới")
	require.Zero(t, second.count(t, "edr_alert_messages_total", "result=duplicate"))
	require.Zero(t, second.count(t, "edr_alert_position_gap_total"))
	l.requireLedgerMatches(t)
}

// TestConsumerStartsAtLowerPosition kiểm bảng chọn vị trí bắt đầu ở 06.19 mục
// 3.4: hai nơi nhớ vị trí lệch nhau thì đọc lại phần thừa chứ không bỏ sót.
func TestConsumerStartsAtLowerPosition(t *testing.T) {
	t.Parallel()
	const total = 12
	for _, tt := range []struct {
		name       string
		skew       func(t *testing.T, l *lab) // Làm lệch hai vị trí sau khi đã đọc hết topic.
		duplicates int                        // Số bản tin phải đọc lại.
	}{
		{"dừng sau commit trước khi báo offset", func(t *testing.T, l *lab) { l.commitGroup(t, 5) }, total - 5},
		{"group bị xoá", func(t *testing.T, l *lab) { rpk(t, "group", "delete", l.group) }, total},
		{"kho lùi về vị trí cũ", func(t *testing.T, l *lab) { l.exec(t, "UPDATE alert_position SET next_offset = 4") }, total - 4},
		{"kho mới, group cũ", func(t *testing.T, l *lab) { l.exec(t, "DELETE FROM alert_position") }, total},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			l.createTopic(t, 1)
			l.sendMessages(t, total)
			first := l.startConsumer(t, nil)
			l.waitForPosition(t, total)
			first.stop()
			want := l.snapshot(t)

			tt.skew(t, l)
			second := l.startConsumer(t, nil)
			eventually(t, func() bool { return second.processed(t) == tt.duplicates }, "đọc lại phần bị lệch")
			l.waitForPosition(t, total)
			require.Equal(t, tt.duplicates, second.count(t, "edr_alert_messages_total", "result=duplicate"))
			require.Equal(t, want, l.snapshot(t), "đọc lại không được làm đổi hồ sơ")

			// Không bỏ sót bản tin tới sau.
			l.sendMessages(t, 1)
			l.waitForPosition(t, total+1)
			require.EqualValues(t, total+1, l.events(t))
		})
	}
}

// dump sao lưu database của test bằng pg_dump và trả đường dẫn tệp trong container.
func (l *lab) dump(t *testing.T) string {
	t.Helper()
	path := "/tmp/" + l.database + ".dump"
	require.NoError(t, execIn(t.Context(), pgContainer, "pg_dump", "-U", "postgres", "-Fc", "-f", path, l.database))
	return path
}

// restore đưa database của test về bản sao lưu ở path, đúng lệnh của
// scripts/lab-restore.sh.
func (l *lab) restore(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, execIn(t.Context(), pgContainer, "pg_restore", "-U", "postgres", "--clean", "--if-exists",
		"--single-transaction", "--exit-on-error", "-d", l.database, path))
}

// TestConsumerCatchesUpAfterRestore khôi phục PostgreSQL bằng pg_dump và
// pg_restore thật, đúng lệnh của scripts/lab-restore.sh, về một bản sao cũ hơn
// offset của group. Mọi cảnh báo tới sau lúc sao lưu phải xuất hiện lại.
func TestConsumerCatchesUpAfterRestore(t *testing.T) {
	t.Parallel()
	const before, after = 15, 25 // Số bản tin trước và sau lúc sao lưu.
	for _, tt := range []struct {
		name    string
		running bool // Người vận hành quên dừng Alert Management.
		more    int  // Số bản tin tới sau khi khôi phục.
	}{
		{"dịch vụ đã dừng", false, 0},
		{"dịch vụ đang chạy và có bản tin mới", true, 5},
		{"dịch vụ đang chạy, topic yên", true, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			l.createTopic(t, 1)
			quickCheck := func(o *alertmanagement.ConsumerOptions) { o.Check = 200 * time.Millisecond }

			l.sendMessages(t, before)
			c := l.startConsumer(t, quickCheck)
			l.waitForPosition(t, before)
			backup := l.dump(t)
			l.sendMessages(t, after)
			l.waitForPosition(t, before+after)
			want := l.snapshot(t)

			if !tt.running {
				c.stop()
			}
			l.restore(t, backup)
			if tt.running {
				l.sendMessages(t, tt.more)
			} else {
				c = l.startConsumer(t, quickCheck)
			}
			l.waitForPosition(t, int64(before+after+tt.more))
			require.EqualValues(t, before+after+tt.more, l.events(t))
			l.requireLedgerMatches(t)
			require.Zero(t, c.count(t, "edr_alert_position_gap_total"))
			if tt.running {
				require.Positive(t, c.moved(t), "phải phát hiện vị trí bị đổi")
			}
			if tt.more == 0 {
				require.Equal(t, want, l.snapshot(t), "đọc bù phải ra đúng hồ sơ trước khi khôi phục")
			}
		})
	}
}

// TestConsumerReportsExpiredRecords kiểm trường hợp thật sự mất dữ liệu: topic đã
// xoá bản ghi theo hạn trước khi được đọc. Không cứu được, nhưng phải báo.
func TestConsumerReportsExpiredRecords(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		// Vị trí ở Redpanda, ở PostgreSQL, và bản ghi cũ nhất còn trên topic.
		group, stored, oldest int64
		gaps                  int
	}{
		{"xoá cả phần chưa đọc", 10, 3, 6, 1},
		{"chỉ xoá phần đã xử lý mà Redpanda chưa được báo", 3, 6, 6, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			l.createTopic(t, 1)
			l.sendMessages(t, 10)
			first := l.startConsumer(t, nil)
			l.waitForPosition(t, 10)
			first.stop()
			l.exec(t, "TRUNCATE alert CASCADE")
			l.exec(t, "UPDATE alert_position SET next_offset = $1", tt.stored)
			l.commitGroup(t, tt.group)
			rpk(t, "topic", "trim-prefix", l.topic, "--offset", fmt.Sprint(tt.oldest), "--no-confirm")

			second := l.startConsumer(t, nil)
			eventually(t, func() bool { return second.processed(t) == 4 }, "đọc bốn bản ghi còn lại")
			l.waitForPosition(t, 10)
			require.Equal(t, tt.gaps, second.count(t, "edr_alert_position_gap_total"))
			require.EqualValues(t, 4, l.events(t))
		})
	}
	t.Run("PostgreSQL kẹt lâu hơn hạn lưu của topic, dịch vụ vẫn chạy", func(t *testing.T) {
		t.Parallel()
		l := newLab(t)
		l.createTopic(t, 1)
		c := l.startConsumer(t, func(o *alertmanagement.ConsumerOptions) {
			// Mỗi lần lấy về đúng một bản ghi, để phần sau còn nằm trên topic lúc nó bị xoá.
			o.Kafka = append(o.Kafka, kgo.FetchMaxPartitionBytes(1))
		})
		l.sendMessages(t, 1)
		l.waitForPosition(t, 1)
		release := l.blockWrites(t)
		l.sendMessages(t, 1)
		l.waitForBlockedWriter(t)
		for range 10 {
			l.sendMessages(t, 1)
		}
		rpk(t, "topic", "trim-prefix", l.topic, "--offset", "10", "--no-confirm")
		release()
		l.waitForPosition(t, 12)
		require.Less(t, l.events(t), int64(12), "phải có bản ghi bị xoá trước khi đọc thì ca này mới có nghĩa")
		require.Equal(t, 1, c.count(t, "edr_alert_position_gap_total"))
	})
}

// TestConsumerReadsRecreatedTopic kiểm topic bị xoá rồi tạo lại: offset đếm lại
// từ 0, thấp hơn vị trí đã lưu, nhưng bản ghi mới vẫn phải được đọc. Topic mới
// cùng tên có ID khác, và client Kafka đang chạy không tự nhận ID mới. Topic mới
// có nhiều bản ghi hơn vị trí cũ, nên đọc tiếp từ vị trí cũ sẽ thiếu mười bản tin.
func TestConsumerReadsRecreatedTopic(t *testing.T) {
	t.Parallel()
	for name, running := range map[string]bool{"dịch vụ đã dừng": false, "dịch vụ đang chạy": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// franz-go chỉ báo UNKNOWN_TOPIC_ID sau sáu lần đọc hỏng liên tiếp, mặc
			// định chờ tới 2,5 giây giữa hai lần. Rút ngắn để test không phải đợi.
			quickRetry := func(o *alertmanagement.ConsumerOptions) {
				o.Kafka = append(o.Kafka, kgo.MetadataMinAge(100*time.Millisecond),
					kgo.RetryBackoffFn(func(int) time.Duration { return 100 * time.Millisecond }))
			}
			l := newLab(t)
			l.createTopic(t, 1)
			l.sendMessages(t, 10)
			c := l.startConsumer(t, quickRetry)
			l.waitForPosition(t, 10)
			eventually(t, func() bool { return c.processed(t) == 10 }, "đọc topic cũ")
			before := 10
			if !running {
				c.stop()
			}
			l.recreateTopic(t)
			l.sendMessages(t, 14)
			if !running {
				c, before = l.startConsumer(t, quickRetry), 0
			}
			eventually(t, func() bool { return c.processed(t) == before+14 }, "đọc topic mới từ đầu")
			l.waitForPosition(t, 14)
			require.EqualValues(t, 24, l.events(t))
			require.Zero(t, c.count(t, "edr_alert_position_gap_total"), "offset nhỏ hơn không phải là mất bản ghi")
		})
	}
}

// TestTwoConsumersOnOnePartition kiểm hai consumer cùng tin mình giữ một
// partition. Dựng bằng hai group khác nhau, tức là Redpanda không can thiệp: chỉ
// còn sổ bản tin và vị trí trong kho bảo vệ dữ liệu.
func TestTwoConsumersOnOnePartition(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.createTopic(t, 1)
	l.sendMessages(t, 40)
	a := l.startConsumer(t, nil)
	b := l.startConsumer(t, func(o *alertmanagement.ConsumerOptions) { o.Group += "-b" })
	l.waitForPosition(t, 40)
	l.sendMessages(t, 40)
	eventually(t, func() bool { return l.events(t) == 80 }, "đủ 80 lần")
	l.requireLedgerMatches(t)
	require.Positive(t, a.moved(t)+b.moved(t), "hai bản phải thật sự tranh nhau")
}

// quickGroup rút nhịp heartbeat (mặc định 3 giây) để test không phải đợi lâu mới
// biết group có người vào hay ra.
func quickGroup(o *alertmanagement.ConsumerOptions) {
	o.Kafka = append(o.Kafka, kgo.HeartbeatInterval(100*time.Millisecond))
}

// TestConsumerHandover kiểm nâng cấp dịch vụ trong lúc cảnh báo vẫn tới: bản mới
// vào cùng group, hai bản chia nhau ba partition, rồi bản cũ rời đi. Không mất hay
// cộng thừa bản tin nào.
func TestConsumerHandover(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	const partitions = 3
	l.createTopic(t, partitions)
	sent := 0
	send := func() { // Mỗi partition hai bản tin.
		records := make([]*kgo.Record, 2*partitions)
		for i := range records {
			records[i] = newRecord(t, i, nil)
			records[i].Partition = int32(i % partitions)
		}
		l.send(t, records...)
		sent += len(records)
	}
	old := l.startConsumer(t, quickGroup)
	eventually(t, func() bool { send(); return old.processed(t) > 0 }, "bản cũ đang đọc")
	fresh := l.startConsumer(t, quickGroup)
	eventually(t, func() bool { send(); return l.groupMembers(t) == 2 && fresh.processed(t) > 0 }, "bản mới nhận một phần")
	before := old.processed(t)
	eventually(t, func() bool { send(); return old.processed(t) > before }, "bản cũ vẫn đọc phần của mình")

	stopped := make(chan struct{})
	go func() { defer close(stopped); old.stop() }()
	for running := true; running; {
		send()
		select {
		case <-stopped:
			running = false
		case <-time.After(20 * time.Millisecond):
		}
	}
	send()
	eventually(t, func() bool { return l.events(t) == int64(sent) }, "đủ mọi bản tin")
	l.requireLedgerMatches(t)
	require.EqualValues(t, sent, l.number(t, "SELECT sum(next_offset) FROM alert_position"))
	require.Zero(t, old.moved(t)+fresh.moved(t), "chuyển giao êm thì không ai phải vào lại group")
}

// TestIdleCheckAfterPartitionMoved kiểm việc so vị trí lúc topic yên không coi
// partition đã sang bản khác là kho bị khôi phục. Coi nhầm thì hai bản thay nhau
// vào lại group mãi.
func TestIdleCheckAfterPartitionMoved(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.createTopic(t, 2)
	quick := func(o *alertmanagement.ConsumerOptions) {
		quickGroup(o)
		o.Check = 100 * time.Millisecond
	}
	sent := 0
	send := func() {
		for partition := range int32(2) {
			r := newRecord(t, 1, nil)
			r.Partition = partition
			l.send(t, r)
			sent++
		}
	}
	a := l.startConsumer(t, quick)
	send()
	eventually(t, func() bool { return a.processed(t) == sent }, "bản thứ nhất đọc cả hai partition")
	b := l.startConsumer(t, quick)
	eventually(t, func() bool { return l.groupMembers(t) == 2 }, "chia đôi")
	for range 5 {
		send()
		eventually(t, func() bool { return l.events(t) == int64(sent) }, "đủ bản tin")
		time.Sleep(300 * time.Millisecond) // Topic yên qua ít nhất hai lần so.
	}
	require.Positive(t, b.processed(t))
	require.Zero(t, a.moved(t)+b.moved(t))
}

// TestConsumerStopsWhenBrokerHangs kiểm dịch vụ vẫn tắt đúng hạn khi Redpanda nhận
// kết nối nhưng không trả lời, trong lúc còn offset chưa báo.
func TestConsumerStopsWhenBrokerHangs(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.createTopic(t, 1)
	l.sendMessages(t, 5)
	var hung atomic.Bool
	c := l.startConsumer(t, func(o *alertmanagement.ConsumerOptions) {
		o.Kafka = append(o.Kafka, kgo.Dialer(func(ctx context.Context, network, host string) (net.Conn, error) {
			conn, err := new(net.Dialer).DialContext(ctx, network, host)
			return &hangingConn{Conn: conn, hung: &hung}, err
		}))
	})
	l.waitForPosition(t, 5)
	hung.Store(true)
	started := time.Now()
	c.stop()
	require.Less(t, time.Since(started), 6*time.Second) // leaveTimeout 3 giây, cộng phần dư cho máy chậm.
	require.EqualValues(t, 5, l.events(t))
}

// hangingConn là kết nối tới broker nuốt mọi yêu cầu khi hung bật: bên gọi tưởng
// đã gửi xong và chờ phản hồi không bao giờ tới.
type hangingConn struct {
	net.Conn
	hung *atomic.Bool
}

// Write gửi như thường, hoặc bỏ dữ liệu mà vẫn báo đã gửi khi hung bật.
func (c *hangingConn) Write(b []byte) (int, error) {
	if c.hung.Load() {
		return len(b), nil
	}
	return c.Conn.Write(b)
}

// TestConsumerKeepsPartitionWhileWriting kiểm partition không bị giao cho bản khác
// khi bản này còn ghi dở một lượt bản ghi. Dựng bằng cách khoá sổ bản tin để lần
// ghi đầu tiên đứng lại, rồi cho bản thứ hai vào group.
func TestConsumerKeepsPartitionWhileWriting(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.createTopic(t, 2)
	release := l.blockWrites(t)
	records := make([]*kgo.Record, 20)
	for i := range records {
		records[i] = newRecord(t, i, nil)
		records[i].Partition = int32(i % 2)
	}
	l.send(t, records...)

	l.startConsumer(t, quickGroup)
	l.waitForBlockedWriter(t)
	require.Equal(t, 1, l.groupMembers(t))
	l.startConsumer(t, quickGroup)
	eventually(t, func() bool { return l.groupMembers(t) == 0 }, "bản thứ hai xin vào group")
	for range 10 { // Hai mươi nhịp heartbeat, thừa để chia lại xong nếu không bị chặn.
		time.Sleep(200 * time.Millisecond)
		require.Zero(t, l.groupMembers(t), "chia lại partition khi còn ghi dở")
	}

	release()
	eventually(t, func() bool { return l.groupMembers(t) == 2 }, "chia lại sau khi ghi xong")
	eventually(t, func() bool { return l.events(t) == 20 }, "đủ mọi bản tin")
	l.requireLedgerMatches(t)
}

// TestConsumerWaitsForPostgres kiểm PostgreSQL dừng thì vòng đọc chờ chứ không bỏ
// bản tin nào vào alert_reject, /readyz báo lỗi khi kẹt quá một phút, và dịch vụ
// vẫn tắt được trong lúc chờ.
func TestConsumerWaitsForPostgres(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.createTopic(t, 1)
	l.sendMessages(t, 5)
	var skipped atomic.Int64 // Số giây test cho đồng hồ của vòng đọc chạy vượt.
	clock := func(o *alertmanagement.ConsumerOptions) {
		o.Now = func() time.Time { return time.Now().Add(time.Duration(skipped.Load()) * time.Second) }
	}
	c := l.startConsumer(t, clock)
	l.waitForPosition(t, 5)
	require.NoError(t, c.Check(t.Context()))

	l.admin.SetMaxIdleConns(0) // Kết nối của chính test cũng bị ngắt; không giữ lại cái nào để lần đọc sau mở mới.
	allow := func(on bool) {
		_, err := serverDB.ExecContext(t.Context(), fmt.Sprintf("ALTER DATABASE %s ALLOW_CONNECTIONS %t", l.database, on))
		require.NoError(t, err)
		if !on {
			_, err = serverDB.ExecContext(t.Context(), "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1", l.database)
			require.NoError(t, err)
		}
	}
	allow(false)
	l.sendMessages(t, 7)
	eventually(t, func() bool { return c.count(t, "edr_alert_intake_retries_total") > 0 }, "bắt đầu thử lại")
	require.NoError(t, c.Check(t.Context()), "lỗi thoáng qua chưa phải là kẹt")
	skipped.Store(90)
	require.ErrorContains(t, c.Check(t.Context()), "ghi bản ghi")

	// Kho sống lại trong lúc vòng đọc còn chờ: ghi tiếp chính bản ghi đang dở.
	allow(true)
	l.waitForPosition(t, 12)
	require.NoError(t, c.Check(t.Context()))
	require.EqualValues(t, 12, l.events(t))

	// Tắt dịch vụ trong lúc kho dừng. Bản ghi chưa vào PostgreSQL thì Redpanda
	// không được nghe là đã đọc.
	skipped.Store(0)
	retried := c.count(t, "edr_alert_intake_retries_total")
	allow(false)
	l.sendMessages(t, 3)
	eventually(t, func() bool { return c.count(t, "edr_alert_intake_retries_total") > retried }, "thử lại lần nữa")
	started := time.Now()
	c.stop()
	require.Less(t, time.Since(started), 5*time.Second, "tắt dịch vụ không được chờ PostgreSQL")
	require.EqualValues(t, 12, l.groupOffset(t))

	// Khởi động lại khi kho vẫn dừng: kẹt ngay ở bước đọc vị trí, rồi tự chạy tiếp.
	c = l.startConsumer(t, clock)
	eventually(t, func() bool { return c.count(t, "edr_alert_intake_retries_total") > 0 }, "thử đọc vị trí")
	skipped.Store(90)
	require.ErrorContains(t, c.Check(t.Context()), "đọc vị trí")
	allow(true)
	l.waitForPosition(t, 15)
	eventually(t, func() bool { return c.processed(t) == 3 }, "ghi đủ phần bị chờ")
	require.NoError(t, c.Check(t.Context()))
	require.EqualValues(t, 15, l.events(t))
	require.Zero(t, l.number(t, "SELECT count(*) FROM alert_reject"))
}

// TestConsumerWaitsForMissingGrant kiểm lỗi thuộc về cấu hình kho, không phải về
// bản tin (ở đây là thiếu quyền trên một bảng), thì chờ người sửa. Coi nhầm thành
// lỗi dữ liệu là đẩy mọi cảnh báo vào alert_reject.
func TestConsumerWaitsForMissingGrant(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.createTopic(t, 1)
	l.exec(t, "REVOKE INSERT ON alert FROM alert_management_runtime")
	c := l.startConsumer(t, nil)
	l.sendMessages(t, 3)
	eventually(t, func() bool { return c.count(t, "edr_alert_intake_retries_total") > 0 }, "bắt đầu thử lại")
	require.Zero(t, l.position(t))
	l.exec(t, "GRANT INSERT ON alert TO alert_management_runtime")
	l.waitForPosition(t, 3)
	require.EqualValues(t, 3, l.events(t))
	require.Zero(t, l.number(t, "SELECT count(*) FROM alert_reject"))
}

// TestConsumerKeepsBadRecords gửi mỗi loại bản ghi hỏng một cái xen giữa các bản
// tin tốt: bản hỏng vào alert_reject đúng mã, bản tốt vẫn được xử lý.
func TestConsumerKeepsBadRecords(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.createTopic(t, 1)
	headers := func(pairs ...string) []kgo.RecordHeader {
		var out []kgo.RecordHeader
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, kgo.RecordHeader{Key: pairs[i], Value: []byte(pairs[i+1])})
		}
		return out
	}
	with := func(edit func(r *kgo.Record)) *kgo.Record {
		r := newRecord(t, 1, nil)
		edit(r)
		return r
	}
	bad := []struct {
		code   string
		record *kgo.Record
	}{
		{"MISSING_HEADER", with(func(r *kgo.Record) { r.Headers = headers("edr-type", "ocsf-2004") })},
		{"DUPLICATE_HEADER", with(func(r *kgo.Record) { r.Headers = append(r.Headers, r.Headers[0]) })},
		{"UNKNOWN_TYPE", with(func(r *kgo.Record) { r.Headers = headers("edr-type", "ocsf-2001", "edr-version", "1") })},
		{"UNSUPPORTED_VERSION", with(func(r *kgo.Record) { r.Headers = headers("edr-type", "ocsf-2004", "edr-version", "2") })},
		{"INVALID_KEY", with(func(r *kgo.Record) { r.Key = []byte("khoá khác") })},
		{"INVALID_PAYLOAD", with(func(r *kgo.Record) { r.Value = r.Value[:len(r.Value)/2] })},
		{"INVALID_PAYLOAD", with(func(r *kgo.Record) { // Ký tự NUL: JSON cho phép, PostgreSQL thì không.
			r.Value = bytes.Replace(r.Value, []byte("Mô tả bản 1"), []byte(`Mô tả\u0000`), 1)
		})},
		{"INVALID_PAYLOAD", &kgo.Record{}},                              // Bản ghi xoá của Kafka.
		{"INVALID_PAYLOAD", &kgo.Record{Value: []byte(`{"kind":"?"}`)}}, // Khuôn Phase 1 với loại lạ.
	}
	var records []*kgo.Record
	for _, b := range bad {
		records = append(records, b.record, newRecord(t, 1, nil))
	}
	l.send(t, records...)
	c := l.startConsumer(t, nil)
	l.waitForPosition(t, int64(len(records)))
	eventually(t, func() bool { return c.processed(t) == len(records) }, "đếm đủ")
	require.EqualValues(t, len(bad), l.events(t), "mọi bản tin tốt đều được cộng")
	require.Equal(t, len(bad), c.count(t, "edr_alert_messages_total", "result=rejected"))
	for i, b := range bad {
		require.EqualValues(t, 1, l.number(t, `SELECT count(*) FROM alert_reject WHERE record_offset = $1 AND error_code = $2
			AND payload = $3 AND payload_sha256 = sha256(payload)`, 2*i, b.code, append([]byte{}, b.record.Value...)), "%s ở offset %d", b.code, 2*i)
	}
	require.EqualValues(t, len(bad), l.number(t, "SELECT count(*) FROM alert_reject"))
}

// TestRetryRejects đi hết vòng đời một bản ghi hỏng qua đúng lệnh người vận hành
// gõ: bị từ chối, liệt kê, thử lại khi chưa sửa, sửa rồi thử lại. Lệnh không được
// đụng tới vị trí đọc của consumer đang chạy.
func TestRetryRejects(t *testing.T) {
	// Không chạy song song: lệnh đọc chuỗi kết nối từ biến môi trường của tiến trình.
	l := newLab(t)
	l.createTopic(t, 1)
	t.Setenv(alertmanagement.DatabaseEnv, dsnFor(l.database, "alert_management_runtime"))
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := alertmanagement.Command(t.Context(), append([]string{"rejects"}, args...), &out)
		return out.String(), err
	}
	out, err := run("retry")
	require.NoError(t, err)
	require.Equal(t, "total=0\n", out)
	require.Zero(t, l.number(t, "SELECT count(*) FROM audit_events"))

	// Ràng buộc này đóng vai một lỗi trong mã hoặc schema, sau đó được sửa.
	l.exec(t, "ALTER TABLE alert ADD CONSTRAINT bug CHECK (title <> 'Tên gây lỗi')")
	title := func(m *alertcontract.Message) { m.Title = "Tên gây lỗi" }
	l.send(t, newRecord(t, 1, title), newRecord(t, 1, title), &kgo.Record{Value: []byte("rác\x1b[2J")}, newRecord(t, 2, nil))
	l.startConsumer(t, nil)
	l.waitForPosition(t, 4)
	require.EqualValues(t, 2, l.number(t, "SELECT count(*) FROM alert_reject WHERE error_code = 'DATABASE_REJECTED'"))
	require.EqualValues(t, 1, l.events(t))

	out, err = run("list")
	require.NoError(t, err)
	require.Contains(t, out, "total=3\n")
	require.Contains(t, out, "error_code=INVALID_PAYLOAD bytes=")
	require.NotContains(t, out, "\x1b", "không in nội dung bản ghi ra terminal")

	out, err = run("retry")
	require.ErrorContains(t, err, "3 bản ghi")
	require.Contains(t, out, "total=3 failed=3\n")
	require.EqualValues(t, 3, l.number(t, "SELECT count(*) FROM alert_reject"), "chưa xử lý được thì phải còn nguyên")

	l.exec(t, "ALTER TABLE alert DROP CONSTRAINT bug")
	out, err = run("retry")
	require.ErrorContains(t, err, "1 bản ghi")
	require.Contains(t, out, "result=created")
	require.Contains(t, out, "result=updated")
	require.Contains(t, out, "total=3 failed=1\n")
	require.EqualValues(t, 3, l.events(t))
	require.EqualValues(t, 4, l.position(t), "lệnh thử lại không được đổi vị trí đọc")
	require.EqualValues(t, 2, l.number(t, `SELECT count(*) FROM audit_events
		WHERE actor_type = 'operator' AND actor_id LIKE 'cli:%' AND action = 'alert.retry_rejects' AND details = '{"records": 3}'`))
	l.requireLedgerMatches(t)

	// Consumer vẫn chạy tiếp bình thường sau khi lệnh ghi vào cùng kho.
	l.sendMessages(t, 1)
	l.waitForPosition(t, 5)

	// Không ghi được kiểm toán thì không xử lý lại.
	l.exec(t, "ALTER TABLE audit_events ADD CONSTRAINT broken CHECK (false) NOT VALID")
	out, err = run("retry")
	require.Error(t, err)
	require.Empty(t, out)
}

// TestRetryRejectsAtOnce kiểm hai người cùng chạy lệnh: mỗi bản ghi chỉ được cộng
// một lần, người đến sau thấy bản ghi không còn chứ không thấy lỗi.
func TestRetryRejectsAtOnce(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	const rejects = 20
	_, err := l.store.StoredPosition(t.Context(), l.topic, 0)
	require.NoError(t, err)
	for i := range rejects {
		require.NoError(t, l.store.Reject(t.Context(), l.at(int64(i)), newRecord(t, i%2, nil), "UNSUPPORTED_VERSION"))
	}
	type outcome struct {
		text string
		err  error
	}
	done := make(chan outcome, 2)
	for i := range cap(done) {
		go func() {
			var out strings.Builder
			err := alertmanagement.RetryRejects(context.WithoutCancel(t.Context()), l.store, fmt.Sprintf("cli:%d", i), &out)
			done <- outcome{out.String(), err}
		}()
	}
	text := ""
	for range cap(done) {
		o := <-done
		require.NoError(t, o.err, o.text)
		text += o.text
	}
	require.Equal(t, rejects, strings.Count(text, "result=created")+strings.Count(text, "result=updated"))
	require.EqualValues(t, rejects, l.events(t))
	require.Zero(t, l.number(t, "SELECT count(*) FROM alert_reject"))
}
