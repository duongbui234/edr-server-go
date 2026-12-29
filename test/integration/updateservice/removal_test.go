package updateservice_test

// Xoá gói (06.20 mục 7.2): có câu trả lời thì gói rời khỏi đĩa hoặc trở về; không có thì đứng ở "Đang
// xoá" và tự xong về sau, kể cả khi dịch vụ bị giết ở bất kỳ bước nào.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	amcontract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// target là câu trả lời "đang là phiên bản đích".
const target = am.CatalogPackageUse_CATALOG_PACKAGE_USE_TARGET

// remove bấm Xoá gói id và chờ như API Gateway. Trả true khi việc xoá còn chờ, hoặc lỗi gRPC.
func (i importer) remove(t *testing.T, id string) (bool, error) {
	t.Helper()
	got, err := i.client.RemovePackage(t.Context(), &updatev1.RemovePackageRequest{Actor: i.actor, RequestId: uuid.NewString(), PackageId: id})
	return got.GetPending(), err
}

// press bấm Xoá gói id rồi bỏ đi ngay khi yêu cầu đã được ghi, để test tự gọi từng lượt báo. Trả lỗi khi
// yêu cầu chưa được ghi mà dịch vụ đã mất liên lạc.
func (i importer) press(t *testing.T, id string) error {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	answered := make(chan error, 1)
	go func() {
		_, err := i.client.RemovePackage(ctx, &updatev1.RemovePackageRequest{Actor: i.actor, RequestId: uuid.NewString(), PackageId: id})
		answered <- err
	}()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-answered:
			return err
		case <-tick.C:
		}
		got, err := i.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: i.actor})
		if err != nil {
			return err
		}
		for _, p := range got.GetPackages() {
			if p.GetPackageId() == id && p.GetState() == removing {
				return nil
			}
		}
	}
}

// removeNow bấm Xoá gói phiên bản version, chạy một lượt báo và đòi gói đó đã rời kho. Vòng báo của r không
// được đang tự chạy.
func (r *running) removeNow(t *testing.T, i importer, version string) {
	t.Helper()
	id := i.find(t, version).GetPackageId()
	require.NoError(t, i.press(t, id))
	r.round(t)
	for _, p := range i.livePackages(t) {
		require.NotEqual(t, id, p.GetPackageId(), "gói phải đã bị xoá")
	}
}

// find trả gói phiên bản version đang có trên trang.
func (i importer) find(t *testing.T, version string) *updatev1.StoredPackage {
	t.Helper()
	for _, p := range i.livePackages(t) {
		if p.GetVersion() == version {
			return p
		}
	}
	require.Fail(t, "không có gói "+version)
	return nil
}

// TestRemovedPackageFreesTheDisk: xoá xong thì không còn tệp nào trong kho, kể cả ở .trash; Agent tải nhận
// 404; danh mục không còn phiên bản đó; kiểm toán ghi đúng người bấm. Gói đang thiếu tệp cũng xoá được.
// Xoá lần nữa là không tìm thấy, và nhập lại đúng gói đó là một lần nhập mới.
func TestRemovedPackageFreesTheDisk(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newCatalogHost(t)
	key := l.signingKey(t, "agent/k1.pem")
	_, file := agentPackage(t, "1.0.0", 1, key)
	_, broken := agentPackage(t, "1.1.0", 2, key)
	service := l.start(t, serving{catalog: host.client(t)})
	i, agent := newImporter(service.client), l.startDownloader(t)
	id := i.store(t, file).GetPackageId()
	half := i.store(t, broken).GetPackageId()
	l.requireCatalog(t, host, "agent/1.0.0", "agent/1.1.0")
	_, err := agent.fetch(t, "1.0.0")
	require.NoError(t, err)

	pending, err := i.remove(t, id)
	require.NoError(t, err)
	require.False(t, pending)
	require.True(t, host.has(t, "agent/1.1.0"))
	_, err = agent.fetch(t, "1.0.0")
	require.ErrorIs(t, err, agentsim.ErrPackageNotFound)
	rows := l.audit(t, "package.remove")
	require.Len(t, rows, 1)
	require.Equal(t, []string{"user", i.actor.GetUserId(), "success", "package", id},
		[]string{rows[0].ActorType, rows[0].ActorID, rows[0].Outcome, rows[0].ObjectType, rows[0].ObjectID})
	require.Equal(t, "1.0.0", rows[0].Details["version"])
	var ip string
	require.NoError(t, l.admin.QueryRowContext(t.Context(), `SELECT host(actor_ip) FROM audit_events WHERE action = 'package.remove'`).Scan(&ip))
	require.Equal(t, i.actor.GetIp(), ip)

	require.NoError(t, os.Remove(l.at("agent/1.1.0/edrdrv.sys")))
	service.sweep(t)
	pending, err = i.remove(t, half)
	require.NoError(t, err)
	require.False(t, pending)
	l.requireTree(t, map[string]string{}) // Không còn tệp nào, kể cả ở .trash.
	for _, dir := range []string{".trash", ".staging", ".locked", "agent"} {
		left, err := os.ReadDir(l.at(dir))
		if !errors.Is(err, os.ErrNotExist) { // Thư mục riêng chỉ có khi đã cần tới.
			require.NoError(t, err)
		}
		require.Empty(t, left, dir)
	}
	require.Empty(t, i.livePackages(t))

	for _, id := range []string{id, uuid.NewString(), "không phải mã"} {
		_, err = i.remove(t, id)
		require.Equal(t, codes.NotFound, status.Code(err), id)
	}
	require.NotEqual(t, id, i.store(t, file).GetPackageId())
	_, err = agent.fetch(t, "1.0.0")
	require.NoError(t, err)
}

// TestPackageInUseStays: gói đang là phiên bản đích thì không xoá được, và lý do hiện ở dòng của gói. Thôi
// là đích thì xoá được, và lý do cũ mất ngay khi bấm lại.
func TestPackageInUseStays(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newCatalogHost(t)
	_, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
	service := l.start(t, serving{catalog: host.client(t)})
	i := newImporter(service.client)
	id := i.store(t, file).GetPackageId()
	l.requireCatalog(t, host, "agent/1.0.0")
	kept := l.tree(t)

	host.use(packagecontract.KindAgent, "1.0.0", false, target)
	_, err := i.remove(t, id)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.Equal(t, contract.ReasonPackageInUse, rpcerr.Reason(err))
	require.Equal(t, contract.ReasonPackageInUse, i.find(t, "1.0.0").GetRemoveError())
	require.Equal(t, available, i.find(t, "1.0.0").GetState())
	require.Equal(t, kept, l.tree(t))
	require.True(t, host.has(t, "agent/1.0.0"))
	rows := l.audit(t, "package.remove")
	require.Len(t, rows, 1)
	require.Equal(t, []string{"user", "failure", contract.ReasonPackageInUse}, []string{rows[0].ActorType, rows[0].Outcome, rows[0].Reason})

	host.use(packagecontract.KindAgent, "1.0.0", false)
	host.stop()
	require.NoError(t, i.press(t, id))
	require.Empty(t, i.find(t, "1.0.0").GetRemoveError(), "bấm lại thì lý do cũ không còn đúng")
	host.start(t)
	pending, err := i.remove(t, id) // Bấm lần nữa khi đang xoá: hỏi lại ngay và chờ tiếp.
	require.NoError(t, err)
	require.False(t, pending)
	l.requireTree(t, map[string]string{})
}

// TestLostAnswerDoesNotLeaveTheTwoSidesApart (06.20 mục 15, ca 20): Agent Management đã đồng ý và đã bỏ
// phiên bản khỏi danh mục, nhưng câu trả lời bị mất. Gói đứng ở "Đang xoá", đủ tệp, và trở lại danh mục vì
// nó còn có thể quay về. Lượt sau hỏi lại: không ai dùng thì xoá nốt; có người vừa chọn nó thì gói trở về.
func TestLostAnswerDoesNotLeaveTheTwoSidesApart(t *testing.T) {
	t.Parallel()
	for name, chosen := range map[string]bool{"không ai dùng": false, "có nhóm vừa chọn nó": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l, host := newLab(t), newCatalogHost(t)
			_, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
			var asked atomic.Int64
			service := l.start(t, serving{byHand: true, catalog: tap{PackageCatalogServiceClient: host.client(t),
				retire: func(_ context.Context, _ string, ask func() error) error {
					err := ask()
					if asked.Add(1) == 1 {
						require.NoError(t, err, "Agent Management phải đã đồng ý")
						require.True(t, host.has(t), "và đã bỏ phiên bản khỏi danh mục")
						return status.Error(codes.Unavailable, "mất kết nối")
					}
					return err
				}}})
			i := newImporter(service.client)
			id := i.store(t, file).GetPackageId()
			service.round(t)
			kept := l.tree(t)
			require.NoError(t, i.press(t, id))
			service.round(t)
			require.Equal(t, removing, i.find(t, "1.0.0").GetState())
			require.Equal(t, kept, l.tree(t))
			require.True(t, host.has(t, "agent/1.0.0"))

			if chosen {
				host.use(packagecontract.KindAgent, "1.0.0", false, target)
			}
			service.round(t)
			rows := l.audit(t, "package.remove")
			require.Len(t, rows, 1)
			if chosen {
				require.Equal(t, available, i.find(t, "1.0.0").GetState())
				require.Equal(t, kept, l.tree(t))
				require.Equal(t, contract.ReasonPackageInUse, rows[0].Reason)
				return
			}
			require.Empty(t, i.livePackages(t))
			require.Empty(t, l.tree(t))
			require.True(t, host.has(t))
			require.Equal(t, "success", rows[0].Outcome)
		})
	}
}

// TestStuckPackageDoesNotDelayOthers (06.20 mục 15, ca 19): một gói không xoá được, vì bất kỳ lý do gì,
// không làm gói mới nhập phải chờ.
func TestStuckPackageDoesNotDelayOthers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string                                                            // Tên ca.
		retire func(ctx context.Context, version string, ask func() error) error // Agent Management trả gì cho gói cũ; nil là đồng ý.
		jam    func(t *testing.T, l *lab)                                        // Làm hỏng đĩa; nil là không.
		state  updatev1.PackageState                                             // Gói cũ còn ở đâu.
		reason string                                                            // Mã lý do trên trang và ở kiểm toán.
	}{
		{name: "Agent Management không hiểu yêu cầu", state: available, reason: contract.ReasonCatalogRejected,
			retire: func(context.Context, string, func() error) error {
				return rpcerr.New(codes.InvalidArgument, amcontract.Domain, amcontract.InvalidRequest, "sai khuôn")
			}},
		{name: "Agent Management luôn quá hạn", state: removing,
			retire: func(ctx context.Context, _ string, _ func() error) error {
				<-ctx.Done()
				return status.FromContextError(ctx.Err()).Err()
			}},
		{name: "đĩa không cho dời gói", state: removing,
			jam: func(t *testing.T, l *lab) {
				require.NoError(t, os.Chmod(l.at("agent"), 0o500))       // #nosec G302 -- chặn đổi tên bên trong
				t.Cleanup(func() { _ = os.Chmod(l.at("agent"), 0o700) }) // #nosec G302 -- để thư mục tạm xoá được
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l, host := newLab(t), newCatalogHost(t)
			_, old := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
			fresh := newDraft(t, packagecontract.KindContent, "2.0.0", part{"nhan-dien.bin", noise(2, 700)}).sign(t, l.signingKey(t, "content/k2.pem"))
			service := l.start(t, serving{catalog: tap{PackageCatalogServiceClient: host.client(t), retire: tt.retire}})
			i := newImporter(service.client)
			id := i.store(t, old).GetPackageId()
			l.requireCatalog(t, host, "agent/1.0.0")
			if tt.jam != nil {
				tt.jam(t, l)
			}
			require.NoError(t, i.press(t, id))
			i.store(t, fresh)
			// Trần là hạn 5 giây của một lời gọi, cộng thời gian chạy của máy đang bận.
			require.Eventually(t, func() bool { _, ok := host.catalog(t)["content/2.0.0"]; return ok }, 15*time.Second, 50*time.Millisecond)
			require.True(t, l.eventually(t, func() bool { return i.find(t, "1.0.0").GetState() == tt.state }))
			require.Equal(t, tt.reason, i.find(t, "1.0.0").GetRemoveError())
			require.Len(t, l.verify(t, "agent/1.0.0").Manifest.Files, 2, "gói chưa xoá được thì vẫn đủ tệp")
			rows := l.audit(t, "package.remove")
			if tt.reason == "" {
				require.Empty(t, rows)
				return
			}
			require.Len(t, rows, 1)
			require.Equal(t, tt.reason, rows[0].Reason)
		})
	}
}

// TestWhoMayRemove (06.20 mục 15, ca 24): chỉ Administrator có phạm vi toàn bộ nhóm xoá được. Người thiếu
// phạm vi để lại một bản ghi kiểm toán. Gói luật chưa xoá được từ đây, và gói đang xoá thì không nhập lại
// được; cả hai lần từ chối không đổi gì trong kho.
func TestWhoMayRemove(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newCatalogHost(t)
	_, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
	rules := newDraft(t, packagecontract.KindRules, "3.0.0", part{packagecontract.RulesFileName, []byte("luật")}).sign(t, l.signingKey(t, "rules/k3.pem"))
	service := l.start(t, serving{catalog: host.client(t), byHand: true})
	i := newImporter(service.client)
	id, ruleID := i.store(t, file).GetPackageId(), i.store(t, rules).GetPackageId()
	kept := l.tree(t)

	narrow := actor(auth.RoleAdministrator)
	narrow.AllGroups = false
	for _, who := range []*am.AdminActor{actor(auth.RoleSOCAnalyst), actor(auth.RoleReadOnly), narrow} {
		_, err := importer{client: i.client, actor: who}.remove(t, id)
		require.Equal(t, codes.PermissionDenied, status.Code(err))
		require.Equal(t, auth.Forbidden, rpcerr.Reason(err))
	}
	rows := l.audit(t, "package.remove")
	require.Len(t, rows, 1, "hai vai trò kia đã bị Identity & Access chặn và ghi")
	require.Equal(t, []string{narrow.GetUserId(), "failure", auth.Forbidden, "package", id},
		[]string{rows[0].ActorID, rows[0].Outcome, rows[0].Reason, rows[0].ObjectType, rows[0].ObjectID})

	_, err := i.remove(t, ruleID)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.Equal(t, contract.ReasonRemoveUnsupported, rpcerr.Reason(err))
	rows = l.audit(t, "package.remove")
	require.Equal(t, []string{contract.ReasonRemoveUnsupported, ruleID}, []string{rows[1].Reason, rows[1].ObjectID})
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available, "3.0.0": available}, i.states(t))

	require.NoError(t, i.press(t, id))
	i.refuse(t, file, contract.ReasonRemoving)
	require.Equal(t, kept, l.tree(t))
}

// TestRemovalMeetsAnOngoingReimport (06.20 mục 15, ca 12b): đang nhập lại một gói có sẵn thì có người bấm
// Xoá nó. Server thấy phần đầu tiên là đang băm lại bản trong kho; bản đó bị xoá, hoặc hoá ra không xoá
// được. Cả hai kết cục đều phải nhận trọn tệp đang gửi, không đưa phần dở vào kho.
func TestRemovalMeetsAnOngoingReimport(t *testing.T) {
	t.Parallel()
	for name, inUse := range map[string]bool{"gói bị xoá": false, "Agent Management từ chối": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l, host := newLab(t), newCatalogHost(t)
			first, second := l.signingKey(t, "agent/k1.pem"), l.signingKey(t, "agent/k4.pem")
			d := newDraft(t, packagecontract.KindAgent, "1.0.0", twoParts()...)
			service := l.start(t, serving{catalog: host.client(t), byHand: true})
			i := newImporter(service.client)
			id := i.store(t, d.sign(t, first)).GetPackageId()
			service.round(t)
			service.stop()
			// Bản trong kho hỏng một tệp mà cỡ không đổi: chỉ băm lại mới thấy.
			require.NoError(t, os.WriteFile(l.at("agent/1.0.0/edrdrv.sys"), noise(9, 1000), 0o600))

			// Không có goroutine của kho: phần đầu tiên đứng ở "đang kiểm", rồi có người bấm Xoá.
			again := d.sign(t, first, second)
			i.client = l.serve(t, serving{idle: true})
			u := i.begin(t, len(again))
			got, err := i.append(t, u.GetUploadId(), again, 0)
			require.NoError(t, err)
			require.Equal(t, updatev1.UploadState_UPLOAD_STATE_VERIFYING, got.GetState())
			require.NoError(t, i.press(t, id))

			if inUse {
				host.use(packagecontract.KindAgent, "1.0.0", false, target)
			}
			service = l.start(t, serving{catalog: host.client(t), byHand: true})
			i.client = service.client
			require.Equal(t, updatev1.UploadState_UPLOAD_STATE_RECEIVING, i.settled(t, u.GetUploadId()).GetState(), "phải gửi tiếp phần còn lại")
			service.round(t)
			_, err = i.append(t, u.GetUploadId(), again, partBytes)
			require.NoError(t, err)
			require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, i.settled(t, u.GetUploadId()).GetState())
			service.round(t)
			require.Equal(t, available, i.find(t, "1.0.0").GetState())
			stored := l.verify(t, "agent/1.0.0")
			require.Len(t, stored.KeyIDs, 2, "đủ cả hai chữ ký số")
			require.Len(t, l.tree(t), 3, "phần đầu gộp và hai tệp, không còn gì sót lại ở .staging hay .trash")
			require.True(t, host.has(t, "agent/1.0.0"))
		})
	}
}

// TestRemovalPressedBeforeTheSwapIsFinished (06.20 mục 15, ca 12c): dịch vụ chết sau khi đã đổi chỗ gói
// nhập lại nhưng trước khi ghi database; chạy lại thì có người bấm Xoá trước khi lượt đó được làm nốt. Gói
// không được thành "Thiếu tệp".
func TestRemovalPressedBeforeTheSwapIsFinished(t *testing.T) {
	t.Parallel()
	reimport := story{
		name: "nhập lại gói một phần",
		prepare: func(t *testing.T, s *stage) {
			// Gói nằm gọn trong một phần thì server nhận trọn rồi thay bản cũ, thay vì chỉ băm lại.
			_, s.file = agentPackage(t, "1.0.0", 1, s.signingKey(t, "agent/k1.pem"))
			service := s.start(t, serving{})
			s.ids = []string{s.sender(service.client).store(t, s.file).GetPackageId()}
			service.stop()
		},
		drive: deliverAll,
	}
	s := reimport.newStage(t)
	kill := 0
	for n, step := range s.runUntil(t, 0, func(i importer) error { return reimport.drive(t, i, s) }).steps {
		if strings.Contains(step, "-> agent/1.0.0") {
			kill = n + 2 // Bước ngay sau lần đổi chỗ, tính từ 1.
		}
	}
	require.NotZero(t, kill)

	for name, inUse := range map[string]bool{"được xoá": false, "đang có nhóm dùng": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, host := reimport.newStage(t), newCatalogHost(t)
			whole := s.tree(t)
			require.True(t, s.runUntil(t, kill, func(i importer) error { return reimport.drive(t, i, s) }).killed)
			if inUse {
				host.use(packagecontract.KindAgent, "1.0.0", false, target)
			}
			i := s.sender(s.serve(t, serving{idle: true})) // Lượt nhập vẫn đứng ở "đang kiểm".
			require.NoError(t, i.press(t, s.ids[0]))

			service := s.start(t, serving{catalog: host.client(t), byHand: true})
			i = s.sender(service.client)
			service.sweep(t)
			s.requireTree(t, whole)
			require.Equal(t, removing, i.find(t, "1.0.0").GetState())
			service.round(t)
			require.Empty(t, s.audit(t, "package.missing"), "gói chưa bao giờ thiếu tệp")
			if inUse {
				require.Equal(t, available, i.find(t, "1.0.0").GetState())
				s.requireTree(t, whole)
				return
			}
			require.Empty(t, i.livePackages(t))
			s.requireTree(t, map[string]string{})
		})
	}
}

// removalStories là các việc xoá mà dịch vụ có thể bị dừng ở giữa. Agent Management chạy suốt.
func removalStories() []story {
	// stored nhập trước hai gói, 1.0.0 sắp bị xoá và 1.1.0 phải còn nguyên.
	stored := func(t *testing.T, s *stage) {
		t.Helper()
		s.host = newCatalogHost(t)
		key := s.signingKey(t, "agent/k1.pem")
		service := s.start(t, s.serving(t))
		for n, version := range []string{"1.0.0", "1.1.0"} {
			_, file := agentPackage(t, version, byte(n), key)
			s.ids = append(s.ids, s.sender(service.client).store(t, file).GetPackageId())
		}
		service.round(t)
		service.stop()
		s.want = s.tree(t)
	}
	// press bấm Xoá. Đang xoá, hay đã xoá xong ở lần trước, thì không còn gì để bấm.
	press := func(t *testing.T, i importer, s *stage) error {
		t.Helper()
		if len(s.audit(t, "package.remove")) > 0 {
			return nil // Lần chạy trước đã có kết quả; người dùng thấy và không bấm nữa.
		}
		return i.press(t, s.ids[0])
	}
	return []story{
		{
			name: "xoá gói",
			prepare: func(t *testing.T, s *stage) {
				stored(t, s)
				for name := range s.want {
					if strings.HasPrefix(name, "agent/1.0.0/") {
						delete(s.want, name)
					}
				}
			},
			drive: press,
			check: func(t *testing.T, i importer, s *stage) {
				require.Equal(t, map[string]updatev1.PackageState{"1.1.0": available}, i.states(t))
				require.NoDirExists(t, s.at("agent/1.0.0"))
				require.True(t, s.host.has(t, "agent/1.1.0"), "hai bên không được lệch nhau")
				rows := s.audit(t, "package.remove")
				require.Len(t, rows, 1)
				require.Equal(t, []string{"success", s.who.GetUserId()}, []string{rows[0].Outcome, rows[0].ActorID})
			},
		},
		{
			name: "xoá gói đang là đích",
			prepare: func(t *testing.T, s *stage) {
				stored(t, s)
				s.host.use(packagecontract.KindAgent, "1.0.0", false, target)
			},
			drive: press,
			check: func(t *testing.T, i importer, s *stage) {
				require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available, "1.1.0": available}, i.states(t))
				require.True(t, s.host.has(t, "agent/1.0.0", "agent/1.1.0"))
				rows := s.audit(t, "package.remove")
				require.Len(t, rows, 1)
				require.Equal(t, contract.ReasonPackageInUse, rows[0].Reason)
			},
		},
	}
}

// TestRemovalHidesADirectoryItCannotDelete (06.20 mục 7.4): thư mục gói do user khác sở hữu thì dịch vụ chỉ
// giấu được nó tại chỗ. Đủ để Agent nhận 404; tệp thì người vận hành phải tự xoá, và log nói chỗ nào.
func TestRemovalHidesADirectoryItCannotDelete(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newCatalogHost(t)
	_, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
	service := l.start(t, serving{catalog: host.client(t), byHand: true})
	i := newImporter(service.client)
	id := i.store(t, file).GetPackageId()
	service.round(t)
	// Thư mục không cho ghi: đổi tên được, xoá tệp bên trong thì không.
	dir := l.at("agent/1.0.0")
	require.NoError(t, os.Chmod(dir, 0o500)) // #nosec G302 -- xem trên
	t.Cleanup(func() {
		_ = filepath.WalkDir(l.storeDir, func(path string, entry os.DirEntry, err error) error {
			if err == nil && entry.IsDir() {
				return os.Chmod(path, 0o700) // #nosec G302 -- để thư mục tạm xoá được
			}
			return err
		})
	})
	require.NoError(t, i.press(t, id))
	service.round(t)
	require.Empty(t, i.livePackages(t))
	_, err := os.Stat(dir)
	require.ErrorIs(t, err, os.ErrNotExist, "Agent phải nhận 404")
	require.Len(t, l.audit(t, "package.remove"), 1)
}
