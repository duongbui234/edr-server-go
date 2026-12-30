package detectionengine_test

// Kiểm danh sách luật theo trang qua cổng gRPC mTLS thật trên PostgreSQL thật (06.16 mục 24.2; ca G17 của mục 28).

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
)

// page gọi ListRules với yêu cầu req của một người chỉ được xem.
func (a *rulesAPI) page(t *testing.T, req *dev1.ListRulesRequest, opts ...grpc.CallOption) *dev1.ListRulesResponse {
	t.Helper()
	req.Actor = actor()
	resp, err := a.client.ListRules(t.Context(), req, opts...)
	require.NoError(t, err)
	return resp
}

// ruleNames trả tên các luật theo đúng thứ tự trong phản hồi.
func ruleNames(resp *dev1.ListRulesResponse) []string {
	var out []string
	for _, r := range resp.GetRules() {
		out = append(out, r.GetContent().GetName())
	}
	return out
}

// TestRulesPageOrdersFiltersAndCounts: trang sắp luật đang lỗi, rồi luật chậm lịch, rồi theo tên; lọc theo gói và theo
// tên; giấu luật Nháp không còn trong gói; và đếm cả bộ lọc chứ không riêng trang.
func TestRulesPageOrdersFiltersAndCounts(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	now := mark.Add(time.Hour) // Đồng hồ kho: luật có mốc ở đây là đúng lịch, ở mark là chậm.
	l.safeAt(now)
	add := func(name string, s spec, changes ...string) {
		id := l.rule(t, s)
		l.exec(t, `UPDATE rule SET name = $2 WHERE rule_id = $1`, id, name)
		l.exec(t, `UPDATE scan_task SET scan_from = $2 WHERE rule_id = $1`, id, now)
		for _, change := range changes {
			l.exec(t, change, id)
		}
	}
	const failing = `UPDATE scan_task SET failures = 2, last_error = 'QUERY_FAILED' WHERE rule_id = $1`
	const stale = `UPDATE scan_task SET scan_from = scan_from - interval '1 hour' WHERE rule_id = $1`
	const paused = `UPDATE rule SET mode = 'paused', resume_mode = 'alert' WHERE rule_id = $1`
	const draft = `DELETE FROM scan_task WHERE rule_id = $1`
	add("L2 lỗi", spec{}, failing)
	add("K0 Đăng nhập lạ", spec{})
	add("C1 chậm", spec{}, stale)
	add("L1 lỗi", spec{}, failing, stale) // Vừa lỗi vừa chậm thì tính là lỗi.
	add("K1 tạm dừng", spec{}, paused, failing, stale)
	add("K2 nháp", spec{mode: "draft"}, draft)
	add("K3 gói đã bỏ", spec{mode: "draft", source: "vendor"}, draft,
		`UPDATE rule SET package_name = 'cu-bo', package_key = 'a', package_version = '1.0.0' WHERE rule_id = $1`)
	add("K4 gói đang dùng", spec{source: "vendor"},
		`UPDATE rule SET package_name = 'windows-co-ban', package_key = 'a', package_version = '3.0.0', package_present = true WHERE rule_id = $1`)

	first := api.page(t, &dev1.ListRulesRequest{PageSize: 3})
	require.Equal(t, []string{"L1 lỗi", "L2 lỗi", "C1 chậm"}, ruleNames(first))
	require.True(t, first.GetRules()[2].GetHealth().GetBehind())
	require.Equal(t, uint32(7), first.GetTotal())
	require.Equal(t, uint32(2), first.GetFailing())
	require.Equal(t, uint32(1), first.GetBehind())
	require.Equal(t, uint32(1), first.GetDroppedDrafts())
	require.Equal(t, []string{"cu-bo", "windows-co-ban"}, first.GetPackageNames())
	require.NotEmpty(t, first.GetNextPageToken())

	// Đồng hồ kho đi thêm mười phút giữa hai lần bấm: các trang sau vẫn xét "chậm" theo giờ của trang đầu.
	l.safeAt(now.Add(10 * time.Minute))
	second := api.page(t, &dev1.ListRulesRequest{PageSize: 3, PageToken: first.GetNextPageToken()})
	require.Equal(t, []string{"K0 Đăng nhập lạ", "K1 tạm dừng", "K2 nháp"}, ruleNames(second))
	require.False(t, second.GetRules()[0].GetHealth().GetBehind())
	require.Equal(t, uint32(1), second.GetBehind(), "số đếm cũng theo giờ của trang đầu")
	require.Equal(t, uint32(7), second.GetTotal())
	third := api.page(t, &dev1.ListRulesRequest{PageSize: 3, PageToken: second.GetNextPageToken()})
	require.Equal(t, []string{"K4 gói đang dùng"}, ruleNames(third))
	require.Empty(t, third.GetNextPageToken())
	l.safeAt(now)

	shown := api.page(t, &dev1.ListRulesRequest{PageSize: 100, WithDroppedDrafts: true})
	require.Equal(t, uint32(8), shown.GetTotal())
	require.Zero(t, shown.GetDroppedDrafts())
	require.Contains(t, ruleNames(shown), "K3 gói đã bỏ")
	require.Empty(t, shown.GetNextPageToken())

	of := api.page(t, &dev1.ListRulesRequest{PageSize: 100, PackageName: "cu-bo"})
	require.Equal(t, []string{"K3 gói đã bỏ"}, ruleNames(of), "lọc theo gói thì luôn liệt kê luật đã bỏ")
	require.Equal(t, uint32(1), of.GetTotal())
	require.Zero(t, of.GetDroppedDrafts())
	require.Equal(t, []string{"cu-bo", "windows-co-ban"}, of.GetPackageNames(), "ô chọn gói không co lại theo bộ lọc")
	require.Empty(t, ruleNames(api.page(t, &dev1.ListRulesRequest{PageSize: 100, PackageName: "linux-co-ban"})))

	require.Equal(t, []string{"K0 Đăng nhập lạ"}, ruleNames(api.page(t, &dev1.ListRulesRequest{PageSize: 100, NameContains: "ĐĂNG NHẬP"})),
		"không phân biệt hoa thường, kể cả chữ có dấu")
	byName := api.page(t, &dev1.ListRulesRequest{PageSize: 100, NameContains: "gói"})
	require.Equal(t, []string{"K4 gói đang dùng"}, ruleNames(byName))
	require.Equal(t, uint32(1), byName.GetDroppedDrafts(), "số luật đang ẩn tính theo ô tìm")
	for _, literal := range []string{"%", "_", `\`} {
		require.Empty(t, ruleNames(api.page(t, &dev1.ListRulesRequest{PageSize: 100, NameContains: literal})), "%q là chữ thường, không phải ký tự đại diện", literal)
	}

	old := api.page(t, &dev1.ListRulesRequest{}) // API Gateway bản cũ.
	require.Equal(t, []string{"C1 chậm", "K0 Đăng nhập lạ", "K1 tạm dừng", "K2 nháp", "K3 gói đã bỏ", "K4 gói đang dùng", "L1 lỗi", "L2 lỗi"}, ruleNames(old))
	require.Empty(t, old.GetNextPageToken())

	for name, req := range map[string]*dev1.ListRulesRequest{
		"trang quá lớn":      {PageSize: 101},
		"mốc lạ":             {PageSize: 3, PageToken: "không phải mốc"},
		"mốc quá dài":        {PageSize: 3, PageToken: strings.Repeat("a", 5000)},
		"mốc khi đọc tất cả": {PageToken: first.GetNextPageToken()},
		"tên gói sai":        {PageSize: 3, PackageName: "Gói Lạ"},
		"đoạn tên quá dài":   {PageSize: 3, NameContains: strings.Repeat("ă", 201)},
		"đoạn tên có byte 0": {PageSize: 3, NameContains: "a\x00"},
	} {
		req.Actor = actor()
		_, err := api.client.ListRules(t.Context(), req)
		require.Equal(t, codes.InvalidArgument, status.Code(err), name)
	}
}

// TestRulesPageStaysFastWithTenThousandRules là ca G17: 10.000 luật dài gần hết cỡ, 3.500 khoảng trống, trong đó 1.800
// luật Nháp không còn trong gói. Mỗi trang dưới 2 giây; lật hết thì không lặp không sót.
func TestRulesPageStaysFastWithTenThousandRules(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	now := mark.Add(time.Hour)
	l.safeAt(now)
	// 1 đến 1.800: Nháp, đã bị bỏ khỏi gói. 1.801 đến 2.000: của gói đang dùng, Chạy thử. 2.001 đến 2.050: SOC, Bật.
	// 2.051 đến 6.000: tạm dừng. Phần còn lại: Nháp.
	l.exec(t, `INSERT INTO rule (rule_id, source, name, mode, resume_mode, version, package_name, package_key, package_version, package_present)
		SELECT md5('r' || n)::uuid, CASE WHEN n <= 2000 THEN 'vendor' ELSE 'soc' END, 'Luật dò ' || lpad(n::text, 5, '0'),
		  CASE WHEN n <= 1800 THEN 'draft' WHEN n <= 2000 THEN 'trial' WHEN n <= 2050 THEN 'alert' WHEN n <= 6000 THEN 'paused' ELSE 'draft' END,
		  CASE WHEN n BETWEEN 2051 AND 6000 THEN 'trial' END, 1,
		  CASE WHEN n <= 1800 THEN 'cu-bo' WHEN n <= 2000 THEN 'windows-co-ban' END,
		  CASE WHEN n <= 2000 THEN 'luat-' || n END, CASE WHEN n <= 2000 THEN '3.0.0' END, n BETWEEN 1801 AND 2000
		FROM generate_series(1, 10000) n`)
	// Truy vấn 8.000 ký tự khó nén, mô tả 1.998 ký tự: gần trần của một luật.
	l.exec(t, `INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, entity_fields, group_seconds,
		cooldown_seconds, severity_id, risk_score, attack, description, created_by)
		SELECT r.rule_id, 1, 'pipe', 'class_uid=1007 process.cmd_line="' || (SELECT string_agg(md5(r.rule_id::text || i), '') FROM generate_series(1, 250) i) || '"',
		  60, 0, 'event', '{}', 86400, 300, 4, 70, '{T1105}', repeat('mô tả ', 333), 'test' FROM rule r`)
	l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, state, scan_from, live_since, version_since)
		SELECT md5('t' || rule_id::text)::uuid, rule_id, 'live', CASE WHEN mode = 'paused' THEN 'stopped' ELSE 'active' END, $1, $1, $1
		FROM rule WHERE mode <> 'draft'`, now)
	l.exec(t, `UPDATE scan_task SET failures = 3, last_error = 'QUERY_FAILED' WHERE rule_id IN (SELECT md5('r' || n)::uuid FROM generate_series(1801, 1810) n)`)
	l.exec(t, `UPDATE scan_task SET scan_from = scan_from - interval '1 hour' WHERE rule_id IN (SELECT md5('r' || n)::uuid FROM generate_series(1991, 2010) n)`)
	l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to)
		SELECT md5('g' || n)::uuid, md5('r' || (1801 + n % 4200))::uuid, 'gap', 'paused', 'waiting',
		  $1::timestamptz - interval '2 hours', $1::timestamptz - interval '1 hour' FROM generate_series(1, 3500) n`, now)
	l.exec(t, `ANALYZE`) // Ngoài lab thì autovacuum đã làm việc này.

	var slowest time.Duration
	timed := func(req *dev1.ListRulesRequest) *dev1.ListRulesResponse {
		start := time.Now()
		resp := api.page(t, req)
		slowest = max(slowest, time.Since(start))
		require.Less(t, time.Since(start), 2*time.Second, "tên=%q gói=%q", req.GetNameContains(), req.GetPackageName())
		return resp
	}

	seen := map[uuid.UUID]bool{}
	var names []string
	req := &dev1.ListRulesRequest{PageSize: 100}
	for pages := 1; ; pages++ {
		resp := timed(req)
		require.Equal(t, uint32(8200), resp.GetTotal())
		require.Equal(t, uint32(10), resp.GetFailing())
		require.Equal(t, uint32(20), resp.GetBehind())
		require.Equal(t, uint32(1800), resp.GetDroppedDrafts())
		for _, r := range resp.GetRules() {
			id := uuid.MustParse(r.GetRuleId())
			require.False(t, seen[id], "luật %s lặp lại", r.GetContent().GetName())
			seen[id] = true
			names = append(names, r.GetContent().GetName())
		}
		if resp.GetNextPageToken() == "" {
			require.Equal(t, 82, pages)
			break
		}
		req = &dev1.ListRulesRequest{PageSize: 100, PageToken: resp.GetNextPageToken()}
	}
	require.Len(t, seen, 8200, "không sót luật nào")
	require.Equal(t, []string{"Luật dò 01801", "Luật dò 01810", "Luật dò 01991", "Luật dò 02010", "Luật dò 01811"},
		[]string{names[0], names[9], names[10], names[29], names[30]}, "10 luật lỗi, 20 luật chậm, rồi theo tên")

	of := timed(&dev1.ListRulesRequest{PageSize: 100, PackageName: "cu-bo"})
	require.Equal(t, uint32(1800), of.GetTotal())
	require.Equal(t, "Luật dò 00001", ruleNames(of)[0])
	found := timed(&dev1.ListRulesRequest{PageSize: 100, NameContains: "DÒ 0000"})
	require.Zero(t, found.GetTotal(), "00001 đến 00009 đều là luật đang ẩn")
	require.Equal(t, uint32(9), found.GetDroppedDrafts())
	require.Equal(t, uint32(100), timed(&dev1.ListRulesRequest{PageSize: 100, NameContains: "dò 020"}).GetTotal())
	t.Logf("trang chậm nhất: %v", slowest)

	// Cách gọi của API Gateway bản cũ vẫn trả mọi luật, kể cả 1.800 luật kia. Nó không có trần thời gian: phản hồi
	// khoảng 100 MiB, và chỉ dùng trong lúc nâng cấp.
	all := api.page(t, &dev1.ListRulesRequest{}, grpc.MaxCallRecvMsgSize(256<<20))
	require.Len(t, all.GetRules(), 10000)
}
