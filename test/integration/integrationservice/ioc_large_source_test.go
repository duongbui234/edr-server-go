package integrationservice_test

// Nguồn IoC lớn đi qua cả vòng kéo (06.17 mục 21.4, 06.22 mục 37.4; ticket 25 Phase 5): trần của nguồn và thời gian tới
// lúc có hiệu lực. PostgreSQL thật của hai service, Detection engine thật qua mTLS, server TAXII giả lập qua TLS.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/taxiisim"
)

// listCounts là hai số Console hiện cho một nguồn.
type listCounts struct {
	inList  uint32 // "Trong danh sách": giá trị còn hạn của danh sách sau lần giao gần nhất.
	dropped uint32 // "Bỏ vì trần": giá trị nguồn có mà không vào danh sách vì hết chỗ.
}

// overview đọc listCounts của mọi nguồn theo tên, đúng RPC mà thẻ tình trạng của trang Tích hợp dùng.
func (p *pullLab) overview() map[string]listCounts {
	p.t.Helper()
	out, err := p.pages.GetOverview(p.t.Context(), &integrationv1.GetOverviewRequest{Actor: actor(auth.RoleReadOnly)})
	require.NoError(p.t, err)
	counts := map[string]listCounts{}
	for _, source := range out.GetIocSources() {
		counts[source.GetName()] = listCounts{inList: source.GetInList(), dropped: source.GetDropped()}
	}
	return counts
}

// addSource khai, kéo thử và bật thêm một nguồn trên một server TAXII giả riêng, để hai nguồn mang nội dung khác nhau.
//
// Tham số: name là tên nguồn, cũng là tên danh sách; scenario là nội dung server đó trả; max là trần của nguồn.
// Trả ID của nguồn.
func (p *pullLab) addSource(name string, scenario taxiisim.Scenario, max uint32) string {
	p.t.Helper()
	root := serveTAXII(p.t, taxiisim.New(scenario), p.ca.Issue(p.t, "taxii", []string{"localhost"}))
	req := p.request()
	req.Settings.Name, req.Settings.Url, req.Settings.MaxIocs = name, root+taxiisim.CollectionPath, max
	return p.enabled(req)
}

// setCap sửa trần của nguồn id như Administrator. Lưu cấu hình hẹn lượt kéo kế của nguồn đó về ngay.
func (p *pullLab) setCap(id string, max uint32) {
	p.t.Helper()
	out, err := p.sources.ListIocSources(p.t.Context(), &integrationv1.ListIocSourcesRequest{Actor: actor(auth.RoleAdministrator)})
	require.NoError(p.t, err)
	for _, source := range out.GetSources() {
		if source.GetSourceId() == id {
			edited := p.edit(source)
			edited.Settings.MaxIocs = max
			p.save(edited)
			return
		}
	}
	p.t.Fatalf("không có nguồn %s", id)
}

// heldLists trả tên các danh sách mà Detection engine đang giữ phần gỡ.
func (p *pullLab) heldLists() []string {
	p.t.Helper()
	return p.engine.column(`SELECT name FROM ioc_list WHERE held ORDER BY name`)
}

// oldestListed trả giá trị nhỏ nhất đang trong danh sách name. md5Objects cho số lớn hơn là mới hơn, nên giá trị này
// cho biết danh sách đang cắt ở đâu.
func (p *pullLab) oldestListed(name string) string {
	p.t.Helper()
	return p.engine.column(`SELECT coalesce(min(v.value), '') FROM ioc_entry v JOIN ioc_list l USING (list_id)
		WHERE l.name = $1 AND v.revoked_at IS NULL`, name)[0]
}

// md5Value là giá trị MD5 giả số n, đúng cách md5Objects viết.
func md5Value(n int) string { return fmt.Sprintf("%032x", n) }

// md5Objects dựng kịch bản gồm các đối tượng số from tới to (không kể to), mỗi đối tượng 1.000 giá trị MD5.
//
// Tham số:
//   - start: modified của đối tượng số 0; đối tượng số n mới hơn nó n phút, nên số lớn hơn là mới hơn.
//   - from, to: khoảng số đối tượng; giá trị thứ i của đối tượng n là md5Value(n*1000+i).
func md5Objects(start time.Time, from, to int) taxiisim.Scenario {
	scenario := taxiisim.Scenario{PageSize: 100} // Trang 100 đối tượng khoảng 3,6 MiB, dưới trần 10 MiB một phản hồi.
	for object := from; object < to; object++ {
		values := make([]string, 1000)
		for i := range values {
			values[i] = "'" + md5Value(object*1000+i) + "'"
		}
		scenario.Objects = append(scenario.Objects, taxiisim.Indicator(object+1,
			"[file:hashes.MD5 IN ("+strings.Join(values, ",")+")]", start.Add(time.Duration(object)*time.Minute)))
	}
	return scenario
}

// Ba nguồn 37.000, 25.000 và 1.000 giá trị, rồi đổi trần: mỗi nguồn giữ phần mới nhất trong trần của nó, ba danh sách
// cộng lại không quá 40.000, số bỏ hiện ở đúng nguồn, và không lần nào trần làm nguồn bị coi là đã gỡ IoC.
func TestIocLoopCapsEverySourceAndFollowsANewCap(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour)
	const second, third = "Nguồn hai", "Nguồn ba"
	p := newPullLab(t, md5Objects(start, 0, 37))
	p.setCap(p.source, 20000)
	p.addSource(second, md5Objects(start, 100, 125), 20000)
	thirdID := p.addSource(third, md5Objects(start, 200, 201), 20000)
	// pullNow chạy đúng lượt kéo của một nguồn: hẹn riêng nó về ngay rồi nhận việc.
	pullNow := func(id string) {
		t.Helper()
		p.exec(`UPDATE ioc_source_state SET next_pull_at = clock_timestamp() - interval '1 second' WHERE source_id = $1`, id)
		p.run()
	}
	p.run() // Theo thứ tự hẹn: nguồn đầu.
	p.run() // Nguồn hai.
	p.run() // Nguồn ba: hai nguồn trước đã lấp đủ 40.000.
	p.idle()

	require.Equal(t, map[string]listCounts{
		sourceName: {inList: 20000, dropped: 17000},
		second:     {inList: 20000, dropped: 5000},
		third:      {inList: 0, dropped: 1000},
	}, p.overview())
	require.Equal(t, md5Value(17000), p.oldestListed(sourceName), "20.000 giá trị mới nhất là của đối tượng 17 tới 36")
	require.Empty(t, p.heldLists())

	// Hạ trần xuống dưới một nửa số đang có: lượt kéo kế áp ngay, không bị giữ.
	p.setCap(p.source, 5000)
	p.run()
	require.Equal(t, listCounts{inList: 5000, dropped: 32000}, p.overview()[sourceName])
	require.Equal(t, md5Value(32000), p.oldestListed(sourceName))
	require.Empty(t, p.heldLists())

	// Chỗ vừa trống tới nguồn đang thiếu ở lượt kéo của nó.
	pullNow(thirdID)
	require.Equal(t, listCounts{inList: 1000, dropped: 0}, p.overview()[third])

	// Nâng lại: nguồn đầu chỉ lấy được phần còn lại của 40.000, lấy từ bản chép chứ không cần nguồn phát hành lại.
	p.setCap(p.source, 20000)
	p.run()
	require.Equal(t, listCounts{inList: 19000, dropped: 18000}, p.overview()[sourceName])
	require.Equal(t, md5Value(18000), p.oldestListed(sourceName))
	require.Empty(t, p.heldLists())
	require.Equal(t, []string{"40000"}, p.engine.column(`SELECT count(*)::text FROM ioc_entry v JOIN ioc_list l USING (list_id)
		WHERE l.source_id IS NOT NULL AND v.revoked_at IS NULL AND v.expires_at > now()`))
}

// Trần của danh sách cắt mất phần cũ của nguồn, kể cả giá trị đang nằm trong danh sách. Đó không phải là nguồn gỡ IoC:
// lượt đó không bị giữ, và danh sách vẫn là những giá trị mới nhất trong trần (06.17 mục 21.3 và 21.4). Đúng 100.000 giá
// trị là trần của một nguồn; quá một đối tượng thì cả lượt hỏng và danh sách giữ nguyên (06.22 mục 37.4).
func TestIocLoopKeepsTheNewestValuesUpToTheSourceCap(t *testing.T) {
	t.Parallel()
	start := time.Now().Add(-10 * time.Hour) // Mốc modified của đối tượng cũ nhất; đối tượng sau mới hơn một phút.
	p := newPullLab(t, md5Objects(start, 0, 60))
	p.setCap(p.source, 40000)
	p.run()
	require.Equal(t, 40000, p.state().inList)

	// Nguồn chỉ THÊM 40 đối tượng mới hơn, không gỡ gì: 40.000 giá trị đang ở danh sách đều rơi khỏi phần mới nhất.
	p.sim.Set(md5Objects(start, 0, 100))
	p.engine.breakWith(status.Error(codes.Unavailable, "dừng")) // Bản chép đổi mà lần giao chưa tới nơi.
	p.dueFull()
	p.run()
	p.engine.breakWith(nil)
	// Lượt giao lại lúc khởi động mang bản chép mới hơn danh sách: không được bật cờ giữ.
	require.NoError(t, p.loop.Redeliver(t.Context()))
	require.Equal(t, []string{"false"}, p.engine.column(`SELECT held::text FROM ioc_list WHERE name = $1`, sourceName))
	p.dueFull()
	p.run()

	s := p.state()
	require.Empty(t, s.code)
	require.False(t, s.held.Valid, "trần cắt không phải là nguồn gỡ IoC, held_removing = %d", s.held.Int64)
	require.Equal(t, 40000, s.inList)
	require.Equal(t, 100000-40000, s.dropped)
	deliveries := p.engine.deliveries()
	require.EqualValues(t, 100000, deliveries[len(deliveries)-1].GetValueCount(), "lần giao mang trọn bản chép")
	require.Equal(t, md5Value(60000), p.oldestListed(sourceName), "40.000 giá trị mới nhất là của đối tượng 60 tới 99")

	p.sim.Set(md5Objects(start, 0, 101))
	p.dueFull()
	p.run()
	require.Equal(t, "TAXII_TOO_LARGE", p.state().code)
	require.Equal(t, md5Value(60000), p.oldestListed(sourceName))
}

// effective đọc số mẫu và tổng số giây của edr_ioc_source_effective_seconds cho một loại lượt kéo.
func (p *pullLab) effective(kind string) (samples uint64, seconds float64) {
	p.t.Helper()
	families, err := p.registry.Gather()
	require.NoError(p.t, err)
	for _, family := range families {
		if family.GetName() != "edr_ioc_source_effective_seconds" {
			continue
		}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "kind" && label.GetValue() == kind {
					return metric.GetHistogram().GetSampleCount(), metric.GetHistogram().GetSampleSum()
				}
			}
		}
	}
	return 0, 0
}

// Nguồn 20.000 chỉ dấu, mỗi chỉ dấu một giá trị, trang 1.000: Detection engine đã nhận trọn trong 5 phút tính từ lúc bắt
// đầu kéo (Q40), và số đo của vòng kéo cho biết mất bao lâu. Bộ đối chiếu đọc danh sách mới ở vòng kế, cách một giây;
// phần đó đo ở TestLargeSourceDeliveryDoesNotDelayNewEvents.
func TestIocLoopTakesTwentyThousandIndicatorsInTime(t *testing.T) {
	const indicators = 20_000
	modified := time.Now().Add(-time.Hour)
	scenario := taxiisim.Scenario{PageSize: 1000}
	for n := range indicators {
		scenario.Objects = append(scenario.Objects, hashIndicator(n, modified))
	}
	p := newPullLab(t, scenario)
	p.setCap(p.source, indicators)

	p.run()

	require.Empty(t, p.state().code)
	require.Equal(t, indicators, p.state().inList)
	require.Len(t, p.engine.values(sourceName), indicators)
	samples, seconds := p.effective("full")
	require.EqualValues(t, 1, samples)
	t.Logf("20.000 chỉ dấu: từ lúc bắt đầu kéo tới lúc Detection engine đã nhận là %.2f giây", seconds)
	require.Less(t, seconds, (5 * time.Minute).Seconds())
}

// Nguồn mới ghi mà autovacuum chưa kịp phân tích: thống kê chỉ biết nguồn cũ, nên PostgreSQL tưởng nguồn mới có một dòng
// (06.22 mục 39.4). Một câu ghép hai tập lớn của bản chép khi đó dễ bị chạy lồng, tới vài phút trong lúc dòng nguồn bị
// khoá. Bài này chặn việc thêm một câu như vậy: lượt kéo thứ hai, khi danh sách đã có giá trị, phải xong trong 30 giây.
// Không t.Parallel():bài ghi hơn 100.000 dòng và đo thời gian; chạy cùng bài khác thì số đo lệch theo tải, và làm
// các bài kia chậm theo.
func TestIocLoopStaysFastBeforeStatisticsCatchUp(t *testing.T) {
	const indicators = 20_000
	modified := time.Now().Add(-time.Hour)
	scenario := taxiisim.Scenario{PageSize: 1000}
	for n := range indicators {
		scenario.Objects = append(scenario.Objects, hashIndicator(n, modified))
	}
	p := newPullLab(t, scenario)
	p.setCap(p.source, indicators)
	// Nguồn kia chỉ để có thống kê: tắt, để mỗi run() dưới đây là của nguồn đang xét.
	other := p.addSource("Nguồn cũ", taxiisim.Scenario{}, 1)
	p.exec(`UPDATE ioc_source SET enabled = false WHERE source_id = $1`, other)
	p.exec(`ALTER TABLE ioc_source_object SET (autovacuum_enabled = false)`)
	p.exec(`INSERT INTO ioc_source_object (source_id, object_id, modified, vals)
		SELECT $1, 'indicator--cu-' || n, clock_timestamp(), ARRAY['cu-' || n] FROM generate_series(1, 100000) AS n`, other)
	p.exec(`ANALYZE ioc_source_object`)
	p.run()
	require.Empty(t, p.state().code)

	p.dueFull()
	start := time.Now()
	p.run()

	require.Empty(t, p.state().code)
	require.Equal(t, indicators, p.state().inList)
	t.Logf("lượt kéo thứ hai khi thống kê còn cũ: %s", time.Since(start))
	require.Less(t, time.Since(start), 30*time.Second)
}
