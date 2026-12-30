package agentmanagement

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// sweepClock chạy các vòng quét của silenceWatch với đồng hồ giả: một đồng hồ của tiến trình, một của PostgreSQL.
type sweepClock struct {
	watch       silenceWatch
	now, stored time.Time
	contact     *GatewayContact
}

// newSweepClock dựng hai đồng hồ lệch nhau 5 phút, như hai máy chỉnh giờ không khớp: phép đo không được so chúng với nhau.
func newSweepClock() *sweepClock {
	c := &sweepClock{now: time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)}
	c.stored = c.now.Add(5 * time.Minute)
	c.contact = NewGatewayContact(func() time.Time { return c.now })
	return c
}

// run cho thời gian trôi thêm d theo từng nhịp quét. asked cho biết Agent Gateway có hỏi được trong lúc đó không. Trả thời
// gian chạy tốt liền ở vòng cuối.
func (c *sweepClock) run(d time.Duration, asked bool) (steady time.Duration) {
	for range int(d / upgradeSweepEvery) {
		c.now, c.stored = c.now.Add(upgradeSweepEvery), c.stored.Add(upgradeSweepEvery)
		steady = c.round(asked)
	}
	return steady
}

// round quét một vòng ở giờ hiện tại của hai đồng hồ.
func (c *sweepClock) round(asked bool) time.Duration {
	if asked {
		c.contact.answered()
	}
	return c.watch.round(c.now, c.stored, c.contact.recent(c.now))
}

// TestSilenceWatchRestartsAfterEachServerFault (06.21 mục 9.1; mục 18, ca 22): sau mỗi loại trục trặc phía server, phải đủ
// 30 phút chạy tốt mới thì mới được tính Máy im lặng.
func TestSilenceWatchRestartsAfterEachServerFault(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault func(c *sweepClock) time.Duration // Gây trục trặc rồi quét; trả thời gian chạy tốt ở vòng cuối của trục trặc.
	}{
		{"tiến trình vừa khởi động", func(c *sweepClock) time.Duration {
			c.watch = silenceWatch{}
			return c.round(true)
		}},
		{"Gateway không hỏi", func(c *sweepClock) time.Duration { return c.run(40*time.Minute, false) }},
		{"Gateway chưa từng hỏi", func(c *sweepClock) time.Duration {
			c.contact.at.Store(nil)
			return c.round(false)
		}},
		{"hai vòng cách nhau 3 phút", func(c *sweepClock) time.Duration {
			c.now, c.stored = c.now.Add(3*time.Minute), c.stored.Add(3*time.Minute)
			return c.round(true)
		}},
		{"đồng hồ PostgreSQL nhảy tới 40 phút", func(c *sweepClock) time.Duration {
			c.stored = c.stored.Add(40 * time.Minute)
			return c.round(true)
		}},
		{"đồng hồ PostgreSQL nhảy lùi 40 phút", func(c *sweepClock) time.Duration {
			c.stored = c.stored.Add(-40 * time.Minute)
			return c.round(true)
		}},
		{"đồng hồ tiến trình nhảy lùi một ngày", func(c *sweepClock) time.Duration {
			c.now = c.now.Add(-24 * time.Hour)
			return c.round(true)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newSweepClock()
			require.Zero(t, c.round(true), "vòng đầu tiên chưa biết gì về trước đó")
			require.Equal(t, time.Hour, c.run(time.Hour, true))
			require.Zero(t, tc.fault(c))
			require.Less(t, c.run(upgradeSteady-upgradeSweepEvery, true), upgradeSteady)
			require.Equal(t, upgradeSteady, c.run(upgradeSweepEvery, true))
		})
	}
}

// TestSilenceWatchToleratesAMissedQuestion: Gateway hỏi chậm vài nhịp, hay hai vòng quét lệch nhau vài giây, chưa phải trục
// trặc. Coi là trục trặc thì vòng quét không bao giờ đủ 30 phút.
func TestSilenceWatchToleratesAMissedQuestion(t *testing.T) {
	c := newSweepClock()
	c.round(true)
	for range 20 {
		c.run(gatewayContactWithin, false)
		c.stored = c.stored.Add(time.Second) // Đồng hồ PostgreSQL trôi nhẹ so với tiến trình.
		c.now = c.now.Add(-time.Second)
		require.NotZero(t, c.round(true))
	}
	require.Greater(t, c.run(upgradeSweepEvery, true), upgradeSteady)
}

// TestGatewayContactIsOptional: server gRPC dựng không kèm vòng quét thì lời gọi của Gateway vẫn trả lời được.
func TestGatewayContactIsOptional(t *testing.T) {
	var contact *GatewayContact
	require.NotPanics(t, contact.answered)
}
