// Kiểm ca "Tranh chấp" của 06.19 mục 13: nhận bản tin, đổi trạng thái hàng loạt và
// xoá theo hạn cùng ghi vào một nhóm nhỏ cảnh báo, trên PostgreSQL thật.
package alertmanagement_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// newStore dựng thêm một Store trên pool riêng, như một tiến trình Alert Management
// khác cùng nối vào kho của test.
func (l *lab) newStore(t *testing.T) *alertmanagement.Store {
	t.Helper()
	return alertmanagement.NewStore(l.open(t, "alert_management_runtime"),
		audit.New(alertmanagement.Name, logger(t), prometheus.NewRegistry()))
}

// TestIntakeStatusChangesAndPurgeUnderContention chạy cùng lúc 4 bản nhận, 4 SOC đổi
// trạng thái hàng loạt theo thứ tự ngẫu nhiên và việc xoá theo hạn trên 20 cảnh báo
// (06.19 mục 13). Phải giữ được ba điều: không bên nào gặp deadlock, không bản tin
// nào bị cộng thiếu hay cộng thừa so với sổ bản tin, và lịch sử trạng thái liền mạch.
func TestIntakeStatusChangesAndPurgeUnderContention(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	const (
		alerts   = 20  // Số cảnh báo mọi bên cùng đụng vào.
		expiring = 5   // Số cảnh báo đầu bị đẩy quá hạn để việc xoá theo hạn có việc làm; 15 cái còn lại giữ lịch sử dài.
		intakes  = 4   // Số bản nhận, mỗi bản một partition và một pool riêng.
		each     = 200 // Số bản tin mỗi bản nhận ghi.
		analysts = 4   // Số SOC đổi trạng thái.
	)
	// Xoá một cảnh báo kéo theo sổ bản tin của nó. Chép lại các dòng bị xoá để cuối
	// bài vẫn đếm đủ mọi bản tin đã gửi.
	l.exec(t, "CREATE TABLE purged_occurrence (event_count bigint NOT NULL)")
	l.exec(t, `CREATE FUNCTION keep_purged() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER AS $$
		BEGIN INSERT INTO purged_occurrence VALUES (OLD.event_count); RETURN NULL; END $$`)
	l.exec(t, "CREATE TRIGGER keep_purged AFTER DELETE ON alert_occurrence FOR EACH ROW EXECUTE FUNCTION keep_purged()")

	// Dựng sẵn mọi bản tin ở goroutine của test: newMessage dùng require nên không
	// được gọi từ goroutine khác.
	for n := range alerts {
		l.apply(t, newMessage(t, n, nil)) // Partition 0: để SOC có đủ 20 cảnh báo ngay từ đầu.
	}
	var messages [intakes][]alertcontract.Message
	for w := range intakes {
		_, err := l.store.StoredPosition(t.Context(), l.topic, int32(w+1))
		require.NoError(t, err)
		for i := range each {
			messages[w] = append(messages[w], newMessage(t, rand.IntN(alerts), func(m *alertcontract.Message) {
				m.Agents[0].ID = agentID(i % 4) // Nhiều bản nhận cùng sửa vài dòng alert_agent.
				m.Evidence = evidence(w*each+i, 1)
			}))
		}
	}

	// Mỗi goroutine gửi tối đa một lỗi rồi dừng, nên kênh đủ chỗ cho mọi bên.
	failures := make(chan error, intakes+analysts+1)
	stop := make(chan struct{}) // Đóng khi mọi bản nhận đã xong.
	running := func() bool {
		select {
		case <-stop:
			return false
		default:
			return true
		}
	}

	var changed atomic.Int64 // Số cảnh báo nằm trong các lô đổi được.
	var purged atomic.Int64  // Số cảnh báo việc xoá theo hạn đã xoá.
	// Hạn cho việc chờ ở giữa chừng: SOC hay việc xoá hỏng thì không chờ mãi, để lỗi của
	// chúng hiện ra ở cuối bài.
	overlapBy := time.Now().Add(30 * time.Second)

	var receiving sync.WaitGroup
	for w := range intakes {
		store := l.newStore(t)
		receiving.Go(func() {
			for i, m := range messages[w] {
				// Giữa chừng, chờ tới khi SOC đã đổi được và việc xoá đã xoá được ít nhất một
				// cảnh báo, rồi mới gửi nửa còn lại. Không chờ thì trên máy chậm các bản nhận
				// có thể xong trước khi hai bên kia kịp chạy, và bài không kiểm được gì.
				for i == each/2 && (changed.Load() == 0 || purged.Load() == 0) && time.Now().Before(overlapBy) {
					time.Sleep(10 * time.Millisecond) // Chờ điều kiện, không phải chờ một khoảng cố định.
				}
				at := alertmanagement.Position{Topic: l.topic, Partition: int32(w + 1), Offset: int64(i), Held: int64(i)}
				result, err := store.Apply(t.Context(), at, m)
				if err == nil && result == alertmanagement.Duplicate {
					err = fmt.Errorf("bản tin mới bị coi là trùng")
				}
				if err != nil {
					failures <- fmt.Errorf("bản nhận %d, bản tin %d: %w", w, i, err)
					return
				}
			}
		})
	}

	// Trạng thái trước mà từ đó chuyển sang được trạng thái đích (06.19 mục 5.1). SOC
	// chỉ chọn cảnh báo đi được, để lô bị từ chối là do tranh chấp chứ không do chọn
	// bước chuyển sai.
	from := map[alertsv1.AlertStatus][]alertsv1.AlertStatus{
		statusInProgress: {statusNew, statusResolved, statusWrong},
		statusResolved:   {statusNew, statusInProgress},
		statusWrong:      {statusNew, statusInProgress},
	}
	targets := []alertsv1.AlertStatus{statusInProgress, statusResolved, statusWrong}

	client := l.client(t)
	var others sync.WaitGroup
	for range analysts {
		others.Go(func() {
			for running() {
				page, err := client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup(), Limit: 100})
				if err != nil {
					failures <- fmt.Errorf("SOC đọc danh sách: %w", err)
					return
				}
				to := targets[rand.IntN(len(targets))]
				var refs []*alertsv1.AlertRef
				for _, a := range page.GetAlerts() {
					if slices.Contains(from[to], a.GetStatus()) {
						refs = append(refs, &alertsv1.AlertRef{AlertId: a.GetAlertId(), StatusSeq: a.GetStatusSeq()})
					}
				}
				if len(refs) == 0 {
					continue
				}
				// Xáo thứ tự gửi: thứ tự khoá phải do server quyết, không do yêu cầu.
				rand.Shuffle(len(refs), func(i, j int) { refs[i], refs[j] = refs[j], refs[i] })
				refs = refs[:1+rand.IntN(len(refs))]
				got, err := client.SetAlertStatus(t.Context(), &alertsv1.SetAlertStatusRequest{
					Actor: operator("soc-an"), Alerts: refs, Status: to, Reason: "bài tranh chấp",
				})
				if err != nil {
					failures <- fmt.Errorf("SOC đổi trạng thái: %w", err)
					return
				}
				if len(got.GetProblems()) == 0 {
					changed.Add(int64(len(refs)))
				}
			}
		})
	}

	purger := l.newStore(t)
	others.Go(func() {
		for running() {
			id := alertID(rand.IntN(expiring))
			if _, err := l.admin.ExecContext(t.Context(),
				"UPDATE alert SET last_received_at = now() - interval '400 days' WHERE alert_id = $1", id[:]); err != nil {
				failures <- fmt.Errorf("đẩy cảnh báo quá hạn: %w", err)
				return
			}
			got, err := purger.Purge(t.Context(), 365*24*time.Hour)
			if err != nil {
				failures <- fmt.Errorf("xoá theo hạn: %w", err)
				return
			}
			purged.Add(got.Alerts)
		}
	})

	receiving.Wait()
	close(stop)
	others.Wait()
	close(failures)
	for err := range failures {
		require.NoError(t, err) // Deadlock hiện ra ở đây, SQLSTATE 40P01.
	}
	// Bài chỉ có nghĩa khi cả ba việc thật sự chạy chen nhau.
	require.Positive(t, changed.Load(), "không lô đổi trạng thái nào thành công")
	require.Positive(t, purged.Load(), "việc xoá theo hạn chưa xoá cảnh báo nào")

	// Sổ bản tin: mỗi hồ sơ khớp sổ của nó, và sổ còn lại cộng phần đã xoá theo hạn
	// đúng bằng số bản tin đã gửi. Mỗi bản tin của bài này có count 1.
	l.requireLedgerMatches(t)
	const sent = alerts + intakes*each
	require.EqualValues(t, sent, l.number(t, "SELECT (SELECT count(*) FROM alert_occurrence) + (SELECT count(*) FROM purged_occurrence)"))
	require.EqualValues(t, sent, l.number(t, `SELECT coalesce((SELECT sum(event_count) FROM alert_occurrence), 0)
		+ coalesce((SELECT sum(event_count) FROM purged_occurrence), 0)`))

	// Lịch sử liền mạch: status_seq 2, 3, … tới status_seq của hồ sơ, mỗi lần đổi đi
	// tiếp từ trạng thái lần trước để lại, và lần cuối khớp trạng thái đang có.
	require.Zero(t, l.number(t, `
		SELECT count(*) FROM alert AS a
		LEFT JOIN (
			SELECT alert_id, count(*) AS changes, min(status_seq) AS first, max(status_seq) AS last,
				bool_and(from_status = previous) AS chained,
				(array_agg(to_status ORDER BY status_seq DESC))[1] AS latest
			FROM (SELECT *, coalesce(lag(to_status) OVER (PARTITION BY alert_id ORDER BY status_seq), 'new') AS previous
				FROM alert_status_change) AS c
			GROUP BY alert_id
		) AS h USING (alert_id)
		WHERE coalesce(h.changes, 0) <> a.status_seq - 1
			OR (h.changes IS NULL AND a.status <> 'new')
			OR (h.changes IS NOT NULL AND (h.first <> 2 OR h.last <> a.status_seq OR NOT h.chained OR h.latest <> a.status))`),
		"lịch sử trạng thái đứt đoạn")
}
