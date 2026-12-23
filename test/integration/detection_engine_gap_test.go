package integration

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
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
