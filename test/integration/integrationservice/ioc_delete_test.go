package integrationservice_test

// Tắt và xoá nguồn IoC (06.22 mục 39.6, Đ45; ticket 26): PostgreSQL thật của cả hai service, Detection engine thật qua
// mTLS, server TAXII giả lập qua TLS.

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
)

// delete bấm "Xoá" với quyền role ở version của cấu hình.
func (p *pullLab) delete(role string, version uint64) (*integrationv1.DeleteIocSourceResponse, error) {
	return p.sources.DeleteIocSource(p.t.Context(), &integrationv1.DeleteIocSourceRequest{
		Actor: actor(role), RequestId: uuid.NewString(), SourceId: p.source, Version: version,
	})
}

// lists trả tên mọi danh sách IoC ở Detection engine.
func (p *pullLab) lists() []string {
	p.t.Helper()
	return p.engine.column(`SELECT name FROM ioc_list ORDER BY name`)
}

// ageDeletions lùi giờ của mọi lời xoá một phút, để vòng xoá lại không còn chừa chúng cho người bấm.
func (p *pullLab) ageDeletions() {
	p.t.Helper()
	p.exec(`UPDATE ioc_source_deleted SET deleted_at = deleted_at - interval '1 minute'`)
}

// gauge đọc một gauge không nhãn của vòng kéo.
func (p *pullLab) gauge(name string) float64 {
	p.t.Helper()
	families, err := p.registry.Gather()
	require.NoError(p.t, err)
	for _, family := range families {
		if family.GetName() == name {
			return family.GetMetric()[0].GetGauge().GetValue()
		}
	}
	require.FailNow(p.t, "không có số đo", name)
	return 0
}

// start chạy vòng kéo thật trong nền và trả hàm dừng nó, đợi nó nhả hết việc.
func (p *pullLab) start() (stop func()) {
	ctx, cancel := context.WithCancel(p.t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.loop.Run(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

// number đếm một thứ trong database Integration Service.
func (p *pullLab) number(query string, args ...any) int {
	p.t.Helper()
	var n int
	require.NoError(p.t, p.admin.QueryRowContext(p.t.Context(), query, args...).Scan(&n))
	return n
}

// Xoá nguồn: cấu hình, tình trạng, bản chép và danh sách IoC của nó hết; nguồn khác không bị đụng. Kiểm toán ghi người
// bấm ở cả hai service, và tên cũ dùng lại được ngay.
func TestIocDeleteRemovesTheSourceAndItsList(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2, 3))
	p.run()
	other := p.request()
	other.Settings.Name = "Nguồn khác"
	otherID := p.enabled(other)
	p.run()
	require.Equal(t, shas(1, 2, 3), p.engine.values("Nguồn khác"))
	sources, err := p.sources.ListIocSources(t.Context(), &integrationv1.ListIocSourcesRequest{Actor: actor(auth.RoleAdministrator)})
	require.NoError(t, err)
	var version uint64
	for _, source := range sources.GetSources() {
		if source.GetSourceId() == p.source {
			version = source.GetVersion()
		}
	}

	resp, err := p.delete(auth.RoleAdministrator, version)

	require.NoError(t, err)
	require.False(t, resp.GetListRemovalPending())
	require.EqualValues(t, 3, resp.GetRemovedValues())
	require.Equal(t, []string{"Nguồn khác"}, p.lists())
	require.Empty(t, p.engine.values(sourceName))
	require.Equal(t, shas(1, 2, 3), p.engine.values("Nguồn khác"), "nguồn khác giữ nguyên")
	left, err := p.sources.ListIocSources(t.Context(), &integrationv1.ListIocSourcesRequest{Actor: actor(auth.RoleAdministrator)})
	require.NoError(t, err)
	require.Len(t, left.GetSources(), 1)
	require.Equal(t, otherID, left.GetSources()[0].GetSourceId())
	require.Zero(t, p.number(`SELECT count(*) FROM ioc_source_state WHERE source_id = $1`, p.source))
	require.Zero(t, p.number(`SELECT count(*) FROM ioc_source_object WHERE source_id = $1`, p.source))
	require.Equal(t, 1, p.number(`SELECT count(*) FROM ioc_source_deleted WHERE source_id = $1 AND confirmed_at IS NOT NULL`, p.source))

	rows := p.auditsOfAction(contract.ActionIocSourceDelete)
	require.Len(t, rows, 1)
	require.Equal(t, "success", rows[0].Outcome)
	require.Equal(t, sourceName, rows[0].Details["name"])
	require.Equal(t, "localhost", rows[0].Details["host"])
	require.EqualValues(t, 3, rows[0].Details["in_list"])
	require.Equal(t, []string{"user"}, p.engine.column(`SELECT actor_type FROM audit_events WHERE action = 'ioc.source_delete'`),
		"Detection engine ghi đúng người bấm")

	// Xoá lại nguồn đã xoá: không có nguồn đó.
	_, err = p.delete(auth.RoleAdministrator, version)
	refusedWith(t, err, codes.NotFound, contract.ReasonIocSourceNotFound)
	// Khai lại cùng tên được ngay vì danh sách cũ đã gỡ.
	p.source = p.enabled(p.request())
	p.run()
	require.Equal(t, shas(1, 2, 3), p.engine.values(sourceName))
}

// Detection engine không trả lời: nguồn vẫn xoá ngay, lời gỡ được gọi lại tới khi xong. Sau đó một bản Detection engine
// khôi phục đưa danh sách trở lại thì lượt gọi lại cho mọi nguồn đã xoá gỡ tiếp.
func TestIocDeleteKeepsTryingWhenTheEngineDoesNotAnswer(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2, 3))
	p.run()
	// Bản sao của danh sách, để giả cảnh khôi phục Detection engine ở cuối.
	p.engine.exec(`CREATE TABLE saved_list AS SELECT * FROM ioc_list`)
	p.engine.exec(`CREATE TABLE saved_entry AS SELECT * FROM ioc_entry`)
	p.engine.breakWith(status.Error(codes.Unavailable, "dừng"))

	resp, err := p.delete(auth.RoleAdministrator, p.config().GetVersion())

	require.NoError(t, err, "lời xoá vẫn thành công")
	require.True(t, resp.GetListRemovalPending())
	require.Zero(t, resp.GetRemovedValues())
	require.Zero(t, p.number(`SELECT count(*) FROM ioc_source`))
	require.Equal(t, shas(1, 2, 3), p.engine.values(sourceName), "chưa gỡ được thì danh sách vẫn đối chiếu")
	// Nguồn vừa xoá thì vòng xoá lại chưa chen vào lời gọi của người bấm.
	asked := len(p.engine.removed())
	require.NoError(t, p.loop.RemoveDeleted(t.Context(), false))
	require.Len(t, p.engine.removed(), asked)
	// Số đo cho thấy còn một danh sách chờ gỡ.
	require.NoError(t, p.loop.Report(t.Context()))
	require.Equal(t, 1.0, p.gauge("edr_ioc_source_pending_removals"))
	p.ageDeletions()
	require.Error(t, p.loop.RemoveDeleted(t.Context(), false))
	require.Equal(t, 1, p.number(`SELECT count(*) FROM ioc_source_deleted WHERE confirmed_at IS NULL`))

	p.engine.breakWith(nil)
	require.NoError(t, p.loop.RemoveDeleted(t.Context(), false))

	require.Empty(t, p.lists())
	require.Equal(t, 1, p.number(`SELECT count(*) FROM ioc_source_deleted WHERE confirmed_at IS NOT NULL`))
	calls := p.engine.removed()
	retry := calls[len(calls)-1]
	require.Equal(t, p.source, retry.GetSourceId())
	require.Nil(t, retry.GetActor(), "lượt xoá lại không mang tên ai")
	require.NotEmpty(t, retry.GetRequestId())
	require.Equal(t, []string{"system"}, p.engine.column(`SELECT actor_type FROM audit_events WHERE action = 'ioc.source_delete'`))

	// Đã xác nhận thì vòng 60 giây thôi gọi.
	require.NoError(t, p.loop.RemoveDeleted(t.Context(), false))
	require.Len(t, p.engine.removed(), len(calls))
	// Detection engine khôi phục về trước lúc gỡ: không còn dấu đã xoá, danh sách sống lại.
	p.engine.exec(`DELETE FROM ioc_source_tombstone`)
	p.engine.exec(`INSERT INTO ioc_list SELECT * FROM saved_list`)
	p.engine.exec(`INSERT INTO ioc_entry SELECT * FROM saved_entry`)
	require.Equal(t, []string{sourceName}, p.lists())

	require.NoError(t, p.loop.RemoveDeleted(t.Context(), true))

	require.Empty(t, p.lists())
}

// Run nối cả hai đường gọi lại: lúc khởi động nó gỡ danh sách của nguồn đã xoá mà chưa xong.
func TestIocDeletePendingRemovalIsDoneWhenTheServiceStarts(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.run()
	p.engine.loseReplies(true) // Gỡ được mà mất phản hồi: gọi lại phải vẫn đúng.
	resp, err := p.delete(auth.RoleAdministrator, p.config().GetVersion())
	require.NoError(t, err)
	require.True(t, resp.GetListRemovalPending())
	p.engine.loseReplies(false)
	p.ageDeletions()

	defer p.start()()

	require.Eventually(t, func() bool {
		var n int
		err := p.admin.QueryRowContext(t.Context(), `SELECT count(*) FROM ioc_source_deleted WHERE confirmed_at IS NULL`).Scan(&n)
		return err == nil && n == 0
	}, waitLimit, 20*time.Millisecond)
	require.Empty(t, p.lists())
}

// Lượt lúc khởi động gỡ cả nguồn đã gỡ xong: một bản Detection engine vừa khôi phục đưa danh sách trở lại thì không
// còn đường nào khác gỡ nó.
func TestIocDeleteStartupPassRemovesAListARestoreBroughtBack(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.run()
	p.engine.exec(`CREATE TABLE saved_list AS SELECT * FROM ioc_list`)
	p.engine.exec(`CREATE TABLE saved_entry AS SELECT * FROM ioc_entry`)
	resp, err := p.delete(auth.RoleAdministrator, p.config().GetVersion())
	require.NoError(t, err)
	require.False(t, resp.GetListRemovalPending())
	p.ageDeletions()
	p.engine.exec(`DELETE FROM ioc_source_tombstone`)
	p.engine.exec(`INSERT INTO ioc_list SELECT * FROM saved_list`)
	p.engine.exec(`INSERT INTO ioc_entry SELECT * FROM saved_entry`)
	require.Equal(t, []string{sourceName}, p.lists())

	defer p.start()()

	require.Eventually(t, func() bool { return len(p.lists()) == 0 }, waitLimit, 20*time.Millisecond)
}

// Vòng 60 giây (rút ngắn) gỡ được danh sách khi Detection engine trả lời lại, không đợi lượt hằng ngày.
func TestIocDeleteRetriesPendingRemovalsWhileRunning(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1), func(o *integrationservice.IocLoopOptions) {
		o.RemoveEvery = 50 * time.Millisecond
	})
	p.run()
	p.engine.breakWith(status.Error(codes.Unavailable, "dừng"))
	resp, err := p.delete(auth.RoleAdministrator, p.config().GetVersion())
	require.NoError(t, err)
	require.True(t, resp.GetListRemovalPending())
	p.ageDeletions()
	asked := len(p.engine.removed())

	defer p.start()()
	// Cả lượt khởi động đã gọi và hỏng rồi mới cho Detection engine trả lời, nên chỉ nhịp ngắn còn gỡ được.
	require.Eventually(t, func() bool { return len(p.engine.removed()) >= asked+3 }, waitLimit, 20*time.Millisecond)
	p.engine.breakWith(nil)

	require.Eventually(t, func() bool { return len(p.lists()) == 0 }, waitLimit, 20*time.Millisecond)
}

// Tắt hay xoá lúc lượt kéo đang đọc server TAXII: lệnh trả lời ngay và lượt đó không ghi gì vào bản chép, không giao
// gì, không tính là hỏng.
func TestIocTurningOffOrDeletingWhileTheSourceIsBeingReadWritesNothing(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		change func(t *testing.T, p *pullLab) // Lệnh chạy trong lúc lượt kéo còn đang đọc.
		check  func(t *testing.T, p *pullLab) // Kiểm sau khi lượt kéo đã kết thúc.
	}{
		"tắt": {
			change: func(t *testing.T, p *pullLab) {
				_, err := p.toggle(p.source, p.config().GetVersion(), false)
				require.NoError(t, err)
			},
			check: func(t *testing.T, p *pullLab) {
				s := p.state()
				require.Equal(t, shas(1, 2), p.engine.values(sourceName), "IoC đang có vẫn đối chiếu")
				require.Equal(t, 2, s.indicators, "bản chép không nhận đối tượng mới")
				require.Empty(t, s.code)
				require.Zero(t, s.failures)
				require.False(t, s.claimed, "lượt bỏ dở vẫn nhả việc")
				require.Equal(t, 2, p.number(`SELECT count(*) FROM ioc_source_object`))
			},
		},
		"xoá": {
			change: func(t *testing.T, p *pullLab) {
				resp, err := p.delete(auth.RoleAdministrator, p.config().GetVersion())
				require.NoError(t, err)
				require.False(t, resp.GetListRemovalPending())
			},
			check: func(t *testing.T, p *pullLab) {
				require.Empty(t, p.lists())
				require.Zero(t, p.number(`SELECT count(*) FROM ioc_source_object`))
				require.Zero(t, p.number(`SELECT count(*) FROM ioc_source_state`))
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2))
			p.run()
			p.sim.Set(hashes(time.Now(), 3))
			p.due()
			reading, held := make(chan struct{}, 1), make(chan struct{})
			release := sync.OnceFunc(func() { close(held) })
			gate := func(_ http.ResponseWriter, r *http.Request) bool {
				if strings.HasSuffix(r.URL.Path, "/objects/") {
					reading <- struct{}{}
					<-held
				}
				return false // Rồi server giả trả lời như thường.
			}
			p.fault.Store(&gate)
			defer release() // Test hỏng giữa chừng thì server giả vẫn đóng được.
			pulled := make(chan error, 1)
			go func() {
				_, err := p.loop.PullOne(t.Context())
				pulled <- err
			}()
			select {
			case <-reading:
			case <-time.After(waitLimit):
				t.Fatal("lượt kéo chưa đọc server")
			}
			p.fault.Store(nil)

			// Lệnh không đợi lượt đang đọc.
			tt.change(t, p)
			release()
			select {
			case err := <-pulled:
				require.NoError(t, err)
			case <-time.After(waitLimit):
				t.Fatal("lượt kéo không kết thúc")
			}

			require.Len(t, p.engine.deliveries(), 1, "chỉ lần giao trước khi tắt hay xoá")
			tt.check(t, p)
		})
	}
}

// Tắt hay xoá lúc đang giao: lệnh đợi lần giao đó xong rồi mới trả lời, nên sau câu trả lời không còn gì được ghi. Xoá
// thì danh sách vừa nhận cũng bị gỡ.
func TestIocTurningOffOrDeletingWaitsForTheDeliveryInProgress(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		change func(p *pullLab, version uint64) error
		after  []string // Giá trị đang đối chiếu khi mọi việc xong.
	}{
		"tắt": {change: func(p *pullLab, version uint64) error {
			_, err := p.toggle(p.source, version, false)
			return err
		}, after: shas(1, 2)},
		"xoá": {change: func(p *pullLab, version uint64) error {
			_, err := p.delete(auth.RoleAdministrator, version)
			return err
		}, after: []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2))
			version := p.config().GetVersion()
			entered, release := p.engine.hold()
			defer release()
			pulled, changed := make(chan error, 1), make(chan error, 1)
			go func() {
				_, err := p.loop.PullOne(t.Context())
				pulled <- err
			}()
			select {
			case <-entered:
			case <-time.After(waitLimit):
				t.Fatal("lượt kéo chưa giao")
			}
			go func() { changed <- tt.change(p, version) }()
			// Lệnh đứng ở khoá dòng nguồn mà lần giao đang giữ.
			require.Eventually(t, func() bool {
				var n int
				err := p.admin.QueryRowContext(t.Context(), `SELECT count(*) FROM pg_stat_activity
					WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n)
				return err == nil && n > 0
			}, waitLimit, 20*time.Millisecond)
			require.Empty(t, changed, "lệnh chưa được trả lời khi lần giao còn chạy")

			release()
			for what, done := range map[string]chan error{"lượt kéo": pulled, "lệnh": changed} {
				select {
				case err := <-done:
					require.NoError(t, err, what)
				case <-time.After(waitLimit):
					t.Fatalf("%s không kết thúc", what)
				}
			}
			require.Equal(t, tt.after, p.engine.values(sourceName))
		})
	}
}

// Tắt giữ IoC tới hạn và thôi kéo; bật lại kéo tiếp ngay mà không phải kéo thử lại.
func TestIocDisabledSourceStopsPullingAndKeepsItsIocsUntilEnabledAgain(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2))
	p.run()
	expiry := p.engine.column(`SELECT expires_at::text FROM ioc_entry ORDER BY value`)

	version, err := p.toggle(p.source, p.config().GetVersion(), false)
	require.NoError(t, err)
	p.sim.Set(hashes(time.Now(), 3))
	p.due()
	p.dueFull()
	p.idle() // Không kéo, dù đã tới giờ hẹn.
	require.NoError(t, p.loop.Redeliver(t.Context()))
	require.Empty(t, p.sim.Requests(), "không gọi server TAXII")
	require.Equal(t, shas(1, 2), p.engine.values(sourceName))
	require.Equal(t, expiry, p.engine.column(`SELECT expires_at::text FROM ioc_entry ORDER BY value`), "hạn không đổi")

	_, err = p.toggle(p.source, version, true)
	require.NoError(t, err, "cấu hình không đổi thì bật ngay")
	p.run()
	require.Contains(t, p.engine.values(sourceName), sha(3))
}

// Chỉ Administrator xoá được; lời bị từ chối vì bản cũ hay không có nguồn được ghi kiểm toán và không xoá gì.
func TestIocDeleteRefusals(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	p.run()
	version := p.config().GetVersion()
	for _, role := range []string{auth.RoleReadOnly, auth.RoleSOCAnalyst} {
		_, err := p.delete(role, version)
		require.Equal(t, codes.PermissionDenied, status.Code(err), role)
	}

	_, err := p.delete(auth.RoleAdministrator, version-1)
	refusedWith(t, err, codes.Aborted, contract.ReasonVersionConflict)

	require.Equal(t, []string{sourceName}, p.lists())
	require.Equal(t, 1, p.number(`SELECT count(*) FROM ioc_source`))
	require.Zero(t, p.number(`SELECT count(*) FROM ioc_source_deleted`))
	require.Empty(t, p.engine.removed())
	rows := p.auditsOfAction(contract.ActionIocSourceDelete)
	require.Len(t, rows, 1)
	require.Equal(t, "failure", rows[0].Outcome)
	require.Equal(t, "version_conflict", rows[0].Reason)
}
