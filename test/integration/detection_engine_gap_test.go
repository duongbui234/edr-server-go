package integration

import (
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Seam của ticket 12 Phase 3: đầu vào là sự kiện trong kho thật, phạm vi chặn và việc
// quét trong PostgreSQL, đầu ra là bản tin trên topic alert. Engine chạy nguyên vẹn,
// nên bài nào cũng đi qua đúng goroutine mà dịch vụ chạy.

// gap ghi một khoảng trống phát hiện của luật rule, từ from tới mốc hiện tại của luật,
// đúng khuôn sổ khớp ghi. Trả ID của khoảng trống.
//
// Tham số: reason và state là lý do và trạng thái của mục 7; from theo đồng hồ kho.
func (l *engineLab) gap(t *testing.T, rule uuid.UUID, reason, state string, from time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := l.db.ExecContext(t.Context(), `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to)
		SELECT $1, rule_id, 'gap', $3, $4, $5, scan_from FROM scan_task WHERE rule_id = $2 AND kind = 'live'`, id, rule, reason, state, from)
	require.NoError(t, err)
	return id
}

// Khoảng trống đã được quyết quét bù thì engine tự đọc nó và báo, dù luật đang chạy
// không bao giờ nhìn lại đoạn đó (ticket 12).
func TestEngineBackfillsAGap(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	agent := uuid.NewString()
	began := store.horizon(t).Horizon.Truncate(time.Second) // Trước mọi dòng ghi ở dưới.
	for seq := range int64(3) {
		store.insertAsSink(t, processRow(agent, seq+1, time.Now(), "certutil -urlcache"))
	}
	indexed(t, store)
	rule := lab.rule(t, certutilQuery+" edr.agent_id="+agent) // Mốc nằm sau ba sự kiện.
	lab.gap(t, rule, "manual", "active", began)

	lab.start(t)

	lab.waitCount(t, rule, 3)
}

// Gỡ chặn sau khôi phục thì phần vừa gỡ tự được quét, và luật đếm thấy đủ ngữ cảnh: hai
// lần sai bị chặn cộng một lần không bị chặn là ba lần, đủ ngưỡng (ticket 12, 06.16 mục
// 4.6). Không ai phải bấm gì.
func TestEngineBackfillsReleasedRecordsWithTheirContext(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	held, free, marker := uuid.NewString(), uuid.NewString(), uuid.NewString()
	rule := lab.countRule(t, fmt.Sprintf(`class_uid=3002 status_id=2 edr.agent_id IN (%s, %s, %s) | stats count by src_endpoint.ip | where count >= 3`,
		held, free, marker), "src_endpoint.ip")
	const ip = "198.51.100.77"
	at := time.Now().Add(-time.Minute)
	blocked := []eventStoreRow{failedLogonRow(held, 1, at, "admin", ip), failedLogonRow(held, 2, at.Add(time.Second), "admin", ip)}
	epoch, err := hex.DecodeString(blocked[0].QueueEpoch)
	require.NoError(t, err)
	lab.agents.set(&am.UplinkHold{AgentId: held, Stream: uplinkv1.Stream_STREAM_TELEMETRY, QueueEpoch: epoch, FirstSeq: 1, LastSeq: 10})
	lab.start(t)
	store.insertAsSink(t, blocked...)
	store.insertAsSink(t, failedLogonRow(free, 1, at.Add(2*time.Second), "admin", ip))
	// Cuộc dò đánh dấu từ IP khác, ghi kho sau: thành cảnh báo nghĩa là luật đã xét qua
	// lần sai không bị chặn ở trên, và một mình nó thì chưa đủ ngưỡng.
	for seq := range int64(3) {
		store.insertAsSink(t, failedLogonRow(marker, seq+1, at, "marker", "203.0.113.201"))
	}
	lab.waitCount(t, rule, 3)
	require.Empty(t, aboutAgent(lab.alerts(t, rule), free), "phần bị chặn chưa được đếm")

	lab.agents.set()

	messages := lab.waitCount(t, rule, 6)
	about := aboutAgent(messages, held)
	require.Len(t, about, 1)
	require.Equal(t, int64(3), about[0].Count, "hai lần vừa gỡ và một lần làm ngữ cảnh")
	require.Len(t, about[0].Agents, 2)
}

// Luật lỗi 10 lần để lại khoảng trống; người viết sửa luật qua API thì engine tự quét
// lại đoạn đó bằng bản mới, không ai phải bấm gì và không chờ hết giờ thử lại (06.16
// mục 13, ticket 12). Trạng thái "đã lỗi 10 lần" được ghi thẳng vào sổ, vì chờ đủ 10
// lần thật mất nhiều phút; TestRuleIsSkippedAfterTenFailures kiểm chính bước đó.
func TestEngineBackfillsAFixedRule(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	agent := uuid.NewString()
	began := store.horizon(t).Horizon.Truncate(time.Second) // Trước mọi dòng ghi ở dưới.
	for seq := range int64(3) {
		store.insertAsSink(t, processRow(agent, seq+1, time.Now(), "certutil -urlcache"))
	}
	indexed(t, store)
	rule := lab.rule(t, `process.cmd_line="*certutil`) // Thiếu dấu nháy đóng: không dịch được.
	gap := lab.gap(t, rule, "failed", "active", began)
	_, err := lab.db.ExecContext(t.Context(), `UPDATE scan_task SET failures = 10, last_error = 'QUERY_INVALID',
		next_run_at = clock_timestamp() + interval '59 minutes' WHERE task_id = $1`, gap)
	require.NoError(t, err)
	lab.start(t)
	client, actor := lab.previewClient(t) // Cùng cổng gRPC mà API Gateway gọi.
	var seq int64                         // change_seq người sửa đang thấy.
	require.NoError(t, lab.db.QueryRowContext(t.Context(), `SELECT change_seq FROM rule WHERE rule_id = $1`, rule).Scan(&seq))

	require.EventuallyWithT(t, func(c *assert.CollectT) { // Cổng gRPC mở sau khi engine khởi động.
		_, err := client.AddRuleVersion(t.Context(), &dev1.AddRuleVersionRequest{
			Actor: actor, RuleId: rule.String(), ExpectedChangeSeq: seq,
			Content: &dev1.RuleContent{
				Name: "Luật thử", Query: certutilQuery + " edr.agent_id=" + agent, EverySeconds: 1,
				GroupSeconds: 86_400, SeverityId: 3, RiskScore: 50,
			},
		})
		assert.NoError(c, err)
	}, 30*time.Second, 200*time.Millisecond)

	lab.waitCount(t, rule, 3)
}
