package integration

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// Seam của ticket 11 Phase 3: đầu vào là sự kiện trong kho thật và các RPC mà API
// Gateway gọi, đầu ra là tiến độ, số đếm và kết quả mẫu của lượt chạy thử, cùng việc
// topic alert không có bản tin nào.

// previewClient nối vào cổng gRPC của engine trong lab bằng danh tính API Gateway.
// Trả client và người dùng SOC Analyst được xem mọi nhóm, như API Gateway gửi.
func (l *engineLab) previewClient(t *testing.T) (dev1.DetectionEngineServiceClient, *am.AdminActor) {
	t.Helper()
	conn, err := loadInternalIdentity(t, l.identities, mtls.APIGateway).Dial(l.cfg.GRPCAddr, mtls.DetectionEngine)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	actor := &am.AdminActor{UserId: uuid.NewString(), Role: "soc_analyst", Ip: "192.0.2.7", AllGroups: true}
	return dev1.NewDetectionEngineServiceClient(conn), actor
}

// draft tạo một luật nháp qua RPC CreateRule. Nháp không chạy, nên mọi kết quả của
// luật này chỉ có thể tới từ lượt chạy thử.
//
// Tham số: query là câu pipe; window là cửa sổ đếm tính bằng giây, 0 với luật lọc;
// fields là trường thực thể, rỗng là theo bản cài.
func draft(t *testing.T, client dev1.DetectionEngineServiceClient, actor *am.AdminActor, query string, window uint32, fields ...string) string {
	t.Helper()
	every := uint32(1)
	if window > 0 {
		every = 5 // Chu kỳ ngắn nhất của luật đếm.
	}
	var resp *dev1.CreateRuleResponse
	require.Eventually(t, func() bool { // Cổng gRPC vừa mở; lần gọi đầu có thể tới sớm.
		var err error
		resp, err = client.CreateRule(t.Context(), &dev1.CreateRuleRequest{Actor: actor, Content: &dev1.RuleContent{
			Name: "Luật nháp để chạy thử", Query: query, EverySeconds: every, WindowSeconds: window,
			EntityFields: fields, GroupSeconds: 86400, SeverityId: 3, RiskScore: 50,
		}})
		if err != nil {
			t.Log("CreateRule:", err)
		}
		return err == nil
	}, 30*time.Second, 200*time.Millisecond)
	return resp.GetRule().GetRuleId()
}

// indexed chờ tới khi mốc an toàn của kho đi qua mọi dòng ghi trước lời gọi này. Đầu
// cuối của lượt chạy thử là mốc đó làm tròn xuống giây, nên gọi StartPreview sớm hơn
// thì sự kiện vừa ghi nằm ngoài khoảng thử.
func indexed(t *testing.T, store *eventStore) {
	t.Helper()
	written := store.horizon(t).StoreNow
	require.Eventually(t, func() bool { return store.horizon(t).Horizon.Truncate(time.Second).After(written) },
		30*time.Second, 100*time.Millisecond)
}

// scanOf trả lượt quét scan của luật rule, đọc qua ListScans.
func scanOf(ctx context.Context, client dev1.DetectionEngineServiceClient, actor *am.AdminActor, rule, scan string) (*dev1.Scan, error) {
	resp, err := client.ListScans(ctx, &dev1.ListScansRequest{Actor: actor, RuleId: rule})
	if err != nil {
		return nil, err
	}
	for _, s := range resp.GetScans() {
		if s.GetScanId() == scan {
			return s, nil
		}
	}
	return nil, fmt.Errorf("không có lượt %s", scan)
}

// previewDone chạy StartPreview một ngày cho luật rule rồi chờ lượt đó xong.
func previewDone(t *testing.T, client dev1.DetectionEngineServiceClient, actor *am.AdminActor, rule string) *dev1.Scan {
	t.Helper()
	started, err := client.StartPreview(t.Context(), &dev1.StartPreviewRequest{Actor: actor, RuleId: rule, Days: 1})
	require.NoError(t, err)
	var scan *dev1.Scan
	require.Eventually(t, func() bool {
		scan, err = scanOf(t.Context(), client, actor, rule, started.GetScanId())
		return err == nil && scan.GetState() == "done"
	}, 60*time.Second, 100*time.Millisecond)
	return scan
}

// Dừng Detection engine giữa lượt thử rồi chạy lại: lượt thử làm tiếp từ chỗ đã tới,
// không đọc lại từ đầu, và không có cảnh báo thật nào (ticket 11).
//
// Cách dừng đúng giữa chừng mà không phụ thuộc tốc độ máy: khoá bảng rule_match không
// cho ghi. Các lát rỗng vẫn đi qua vì không ghi gì vào bảng đó; lát cuối, chứa sự kiện
// vừa ghi, đứng lại ở câu INSERT cho tới khi engine bị dừng.
func TestPreviewContinuesAfterTheEngineRestarts(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	// Luật chuyển thẳng đọc phát hiện của mọi Máy trong kho dùng chung. Một phát hiện do test
	// khác ghi làm chúng kẹt ở khoá bên dưới trước lượt thử, và test tưởng lượt thử đã kẹt.
	lab.pauseForwardRules(t)
	stop := lab.start(t)
	client, actor := lab.previewClient(t)
	agent := uuid.NewString()
	rule := draft(t, client, actor, certutilQuery+" edr.agent_id="+agent, 0)
	for seq := range int64(3) {
		store.insertAsSink(t, processRow(agent, seq+1, time.Now(), "certutil -urlcache"))
	}
	indexed(t, store)

	lock, err := lab.db.BeginTx(context.WithoutCancel(t.Context()), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = lock.Rollback() }) // Đã rollback ở dưới thì lời gọi này không làm gì.
	_, err = lock.ExecContext(t.Context(), `LOCK TABLE rule_match IN EXCLUSIVE MODE`)
	require.NoError(t, err)
	started, err := client.StartPreview(t.Context(), &dev1.StartPreviewRequest{Actor: actor, RuleId: rule, Days: 1})
	require.NoError(t, err)

	require.Eventually(t, func() bool { // Engine đang đứng ở câu ghi sổ khớp.
		var waiting int
		return lab.db.QueryRowContext(t.Context(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%INSERT INTO rule_match%'`).Scan(&waiting) == nil && waiting > 0
	}, 60*time.Second, 100*time.Millisecond)
	half, err := scanOf(t.Context(), client, actor, rule, started.GetScanId())
	require.NoError(t, err)
	require.Equal(t, "active", half.GetState())
	require.Zero(t, half.GetMatches())
	read := half.GetFrom().AsTime().Sub(half.GetRangeFrom().AsTime())
	require.Greater(t, read, 12*time.Hour, "tiến độ: phần lớn khoảng một ngày đã đọc xong")
	require.Less(t, read, 24*time.Hour, "phần chứa sự kiện chưa đọc xong")

	stop()
	require.NoError(t, lock.Rollback())
	var saved time.Time
	require.NoError(t, lab.db.QueryRowContext(t.Context(), `SELECT scan_from FROM scan_task WHERE task_id = $1`, started.GetScanId()).Scan(&saved))
	require.WithinDuration(t, half.GetFrom().AsTime(), saved, 0, "dừng giữa chừng không dịch và không lùi mốc của lượt thử")

	lab.start(t) // Registry số đo mới, nên số lát đếm được là của riêng lần chạy này.
	client, actor = lab.previewClient(t)
	var scan *dev1.Scan
	require.Eventually(t, func() bool {
		scan, err = scanOf(t.Context(), client, actor, rule, started.GetScanId())
		return err == nil && scan.GetState() == "done"
	}, 60*time.Second, 100*time.Millisecond)
	require.Equal(t, uint64(3), scan.GetMatches())
	require.Equal(t, uint64(1), scan.GetAlerts())
	require.False(t, scan.GetPartial())
	require.Equal(t, half.GetRangeFrom().AsTime(), scan.GetRangeFrom().AsTime())
	require.Equal(t, scan.GetTo().AsTime(), scan.GetFrom().AsTime(), "đã đọc hết khoảng")
	slices, ok := lab.metric(t, "edr_detection_scan_duration_seconds", map[string]string{"type": "preview"})
	require.True(t, ok)
	require.InDelta(t, 1, slices, 0, "chỉ đọc lát còn thiếu, không đọc lại từ đầu")

	samples, err := client.ListMatches(t.Context(), &dev1.ListMatchesRequest{Actor: actor, By: &dev1.ListMatchesRequest_ScanId{ScanId: started.GetScanId()}})
	require.NoError(t, err)
	var events []string
	for _, m := range samples.GetMatches() {
		require.Empty(t, m.GetAlertId(), "chạy thử không có cảnh báo")
		require.Equal(t, agent, m.GetAgentId())
		events = append(events, m.GetEventId())
	}
	require.ElementsMatch(t, []string{eventIDFor(agent, goldenEpoch, 1, 1), eventIDFor(agent, goldenEpoch, 1, 2), eventIDFor(agent, goldenEpoch, 1, 3)}, events)
	var queued int
	require.NoError(t, lab.db.QueryRowContext(t.Context(), `SELECT (SELECT count(*) FROM alert_outbox) + (SELECT count(*) FROM alert_group)`).Scan(&queued))
	require.Zero(t, queued, "không có cảnh báo thật nào được tạo hay đang chờ gửi")
	require.Empty(t, lab.alerts(t, uuid.MustParse(rule)))
}

// Luật đếm chạy thử trên kho thật: cùng câu đếm với luật đang chạy, gộp theo thực thể
// thành một cảnh báo dự kiến, và không khớp gì thì vẫn là một lượt thử xong.
func TestPreviewOfACountRuleOnTheRealStore(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	lab.start(t)
	client, actor := lab.previewClient(t)
	agent := uuid.NewString()
	query := fmt.Sprintf(`class_uid=3002 status_id=2 edr.agent_id=%s | stats count by user.name | where count >= `, agent)
	guessing := draft(t, client, actor, query+"3", 600, "user.name")
	quiet := draft(t, client, actor, query+"100", 600, "user.name")
	for seq := range int64(4) {
		store.insertAsSink(t, failedLogonRow(agent, seq+1, time.Now(), "preview-user", "203.0.113.77"))
	}
	indexed(t, store)

	found := previewDone(t, client, actor, guessing)
	require.Equal(t, uint64(4), found.GetMatches())
	require.Equal(t, uint64(1), found.GetAlerts())
	require.False(t, found.GetPartial())
	none := previewDone(t, client, actor, quiet)
	require.Zero(t, none.GetMatches())
	require.Zero(t, none.GetAlerts())
	require.Empty(t, lab.alerts(t, uuid.MustParse(guessing)))

	// Đã thử, khớp hay không, thì bật không còn hỏi xác nhận (mục 3.2). Chạy thử không
	// tự bật luật: lượt đổi chế độ dưới đây vẫn đi từ Nháp.
	rules, err := client.ListRules(t.Context(), &dev1.ListRulesRequest{Actor: actor})
	require.NoError(t, err)
	// Các luật đi kèm server do dịch vụ tự tạo, không thuộc ca này.
	own := slices.DeleteFunc(rules.GetRules(), func(r *dev1.Rule) bool { return r.GetSource() == "system" })
	require.Len(t, own, 2)
	for _, r := range own {
		require.Equal(t, dev1.RuleMode_RULE_MODE_DRAFT, r.GetMode(), "chạy thử không bật luật")
		_, err := client.SetRuleMode(t.Context(), &dev1.SetRuleModeRequest{
			Actor: actor, RuleId: r.GetRuleId(), ExpectedChangeSeq: r.GetChangeSeq(), Mode: dev1.RuleMode_RULE_MODE_ALERT,
		})
		require.NoError(t, err, "không gửi confirm_untrialled mà vẫn bật được (%s)", r.GetContent().GetQuery())
	}
}
