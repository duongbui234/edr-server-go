package updateservice_test

// Báo danh mục cho Agent Management (06.20 mục 8.1, 8.2 và 8.4). Agent Management ở đây là bản thật, có
// database riêng và cổng mTLS riêng, nên test dừng nó, khôi phục database của nó, và làm mất câu trả lời
// của nó như ngoài đời. Chỉ một thứ được giả: phiên bản nào đang được nhóm nào dùng, vì phần đó thuộc
// ticket 09 và phần bộ nhận diện.

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// catalogTemplateDB là database mẫu của Agent Management, như templateDB.
const catalogTemplateDB = "edr_agent_management"

// catalogHost là một Agent Management thật mà test dừng và chạy lại được.
type catalogHost struct {
	database string         // Tên database riêng.
	runtime  *sql.DB        // Role runtime, đúng như dịch vụ.
	admin    *sql.DB        // Superuser trên database này.
	address  catalogAddress // Cách Update Service gọi vào.
	server   *grpc.Server   // Lần chạy hiện tại; nil khi đang dừng.
	identity *mtls.Identity // Chứng chỉ server của Agent Management.

	mu   sync.Mutex
	uses map[agentmanagement.PackageKey]agentmanagement.PackageUsage // Phiên bản nào đang được dùng.
}

// catalogAddress là cách Update Service gọi Agent Management, gửi được sang tiến trình con.
type catalogAddress struct {
	Address  string // host:port; rỗng là không có Agent Management.
	Identity string // Thư mục cặp khoá client/ của Update Service, do CA của Agent Management đó cấp.
}

// dial nối tới Agent Management đúng như dịch vụ làm. Kết nối sống tới khi tiến trình thoát, hoặc tới khi
// Agent Management dừng.
func (a catalogAddress) dial() (am.PackageCatalogServiceClient, error) {
	identity, err := mtls.Load(filepath.Join(a.Identity, "ca.crt"), filepath.Join(a.Identity, "tls.crt"), filepath.Join(a.Identity, "tls.key"), mtls.UpdateService)
	if err != nil {
		return nil, err
	}
	conn, err := identity.Dial(a.Address, mtls.AgentManagement)
	if err != nil {
		return nil, err
	}
	return am.NewPackageCatalogServiceClient(conn), nil
}

// newCatalogHost dựng Agent Management trên một database riêng và chạy nó. Chưa phiên bản nào được dùng.
func newCatalogHost(t *testing.T) *catalogHost {
	t.Helper()
	h := &catalogHost{database: "am_" + strings.ReplaceAll(uuid.NewString(), "-", "")}
	_, err := serverDB.ExecContext(t.Context(), "CREATE DATABASE "+h.database+" TEMPLATE "+catalogTemplateDB+" OWNER agent_management_migration")
	require.NoError(t, err)
	h.runtime = openDB(t, h.database, "agent_management_runtime")
	h.admin = openDB(t, h.database, "postgres")
	dir := identities(t)
	h.address.Identity = filepath.Join(dir, mtls.UpdateService, mtls.ClientPairDir)
	// Mỗi Agent Management một địa chỉ loopback riêng, để lúc nó dừng không test nào khác chiếm mất cổng.
	var host [3]byte
	_, _ = rand.Read(host[:]) // Không bao giờ lỗi.
	h.address.Address = fmt.Sprintf("127.%d.%d.%d:8080", host[0], host[1], host[2]|1)
	h.identity = loadIdentity(t, filepath.Join(dir, mtls.AgentManagement), mtls.AgentManagement)
	h.start(t)
	t.Cleanup(h.stop)
	return h
}

// start chạy Agent Management ở đúng địa chỉ cũ.
func (h *catalogHost) start(t *testing.T) {
	t.Helper()
	listener, err := net.Listen("tcp", h.address.Address)
	require.NoError(t, err)
	// Agent CA là nil: bài này không đăng ký Agent nào.
	h.server = agentmanagement.NewGRPCServer(h.runtime, nil, h.identity, agentmanagement.ServerOptions{Log: logger(t), PackageUses: h.usage})
	go func(server *grpc.Server) { _ = server.Serve(listener) }(h.server)
}

// stop dừng ngay Agent Management, cắt mọi kết nối. Đang dừng thì không làm gì.
func (h *catalogHost) stop() {
	if h.server != nil {
		h.server.Stop()
		h.server = nil
	}
}

// snapshot và restore như của lab, trên database của Agent Management.
func (h *catalogHost) snapshot(t *testing.T) string {
	t.Helper()
	return snapshotDatabase(t, h.database, "agent_management_migration", h.runtime, h.admin)
}

func (h *catalogHost) restore(t *testing.T, name string) {
	t.Helper()
	restoreDatabase(t, name, h.database, "agent_management_migration", h.runtime, h.admin)
}

// usage là phần trả lời "ai đang dùng", đóng vai câu truy vấn của ticket 09.
func (h *catalogHost) usage(context.Context, *sql.Tx) (map[agentmanagement.PackageKey]agentmanagement.PackageUsage, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return maps.Clone(h.uses), nil
}

// use đặt câu trả lời cho một phiên bản. superseded là bộ nhận diện đã bị thay thế.
func (h *catalogHost) use(kind packagecontract.Kind, version string, superseded bool, uses ...am.CatalogPackageUse) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.uses == nil {
		h.uses = map[agentmanagement.PackageKey]agentmanagement.PackageUsage{}
	}
	h.uses[agentmanagement.PackageKey{Kind: kind, Version: version}] = agentmanagement.PackageUsage{Uses: uses, Superseded: superseded}
}

// client nối tới Agent Management như dịch vụ làm.
func (h *catalogHost) client(t *testing.T) am.PackageCatalogServiceClient {
	t.Helper()
	client, err := h.address.dial()
	require.NoError(t, err)
	return client
}

// catalogued là một dòng danh mục mà test so.
type catalogued struct {
	Content    string    // Mã nội dung, hex.
	TotalBytes int64     // Tổng cỡ.
	ReleasedAt time.Time // Giờ phát hành.
	ImportedAt time.Time // Giờ vào kho.
}

// catalog trả danh mục đang có, theo "<loại>/<phiên bản>".
func (h *catalogHost) catalog(t *testing.T) map[string]catalogued {
	t.Helper()
	rows, err := h.admin.QueryContext(t.Context(), `SELECT kind || '/' || version, encode(manifest_sha256, 'hex'), total_bytes, released_at, imported_at FROM package_catalog`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	out := map[string]catalogued{}
	for rows.Next() {
		var name string
		var row catalogued
		require.NoError(t, rows.Scan(&name, &row.Content, &row.TotalBytes, &row.ReleasedAt, &row.ImportedAt))
		out[name] = row
	}
	require.NoError(t, rows.Err())
	return out
}

// has cho biết danh mục có đúng các phiên bản names, dạng "<loại>/<phiên bản>".
func (h *catalogHost) has(t *testing.T, names ...string) bool {
	t.Helper()
	got := h.catalog(t)
	for _, name := range names {
		if _, ok := got[name]; !ok {
			return false
		}
	}
	return len(got) == len(names)
}

// requireCatalog chờ danh mục có đúng các phiên bản names.
func (l *lab) requireCatalog(t *testing.T, h *catalogHost, names ...string) {
	t.Helper()
	if !l.eventually(t, func() bool { return h.has(t, names...) }) {
		require.Fail(t, "danh mục sai", "cần %v, đang có %v", names, h.catalog(t))
	}
}

// tap là đường gọi Agent Management mà test chen vào được. Hàm nào nil thì lời gọi đó đi thẳng.
type tap struct {
	am.PackageCatalogServiceClient
	// retire quyết kết quả của RetirePackage về version; ask gửi lời gọi thật và trả lỗi của nó.
	retire func(ctx context.Context, version string, ask func() error) error
	// sync xem danh sách sắp gửi đi.
	sync func(sent []*am.CatalogPackage)
}

// RetirePackage gọi thật, hoặc giao cho retire.
func (c tap) RetirePackage(ctx context.Context, req *am.RetirePackageRequest, options ...grpc.CallOption) (*am.RetirePackageResponse, error) {
	ask := func() error {
		_, err := c.PackageCatalogServiceClient.RetirePackage(ctx, req, options...)
		return err
	}
	if c.retire == nil {
		return &am.RetirePackageResponse{}, ask()
	}
	return &am.RetirePackageResponse{}, c.retire(ctx, req.GetVersion(), ask)
}

// SyncPackages gọi thật, sau khi cho sync xem danh sách.
func (c tap) SyncPackages(ctx context.Context, req *am.SyncPackagesRequest, options ...grpc.CallOption) (*am.SyncPackagesResponse, error) {
	if c.sync != nil {
		c.sync(req.GetPackages())
	}
	return c.PackageCatalogServiceClient.SyncPackages(ctx, req, options...)
}

// TestCatalogFollowsTheStore (06.20 mục 8.1): gói vừa nhập có trong danh mục ngay, đủ thông tin; gói mất
// tệp thì rời danh mục, có tệp lại thì trở về với đúng giờ nhập cũ. Gói luật không bao giờ vào danh mục
// này.
func TestCatalogFollowsTheStore(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newCatalogHost(t)
	agent := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"edr-agent.msi", noise(1, 3000)})
	content := newDraft(t, packagecontract.KindContent, "2.0.0", part{"nhan-dien.bin", noise(2, 700)})
	rules := newDraft(t, packagecontract.KindRules, "3.0.0", part{packagecontract.RulesFileName, []byte("luật")})
	agentFile := agent.sign(t, l.signingKey(t, "agent/k1.pem"))
	contentFile := content.sign(t, l.signingKey(t, "content/k2.pem"))
	rulesFile := rules.sign(t, l.signingKey(t, "rules/k3.pem"))
	service := l.start(t, serving{catalog: host.client(t)}) // Khoá đọc một lần lúc khởi động.
	i := newImporter(service.client)
	i.store(t, rulesFile)
	i.store(t, agentFile)
	l.requireCatalog(t, host, "agent/1.0.0")
	i.store(t, contentFile)
	l.requireCatalog(t, host, "agent/1.0.0", "content/2.0.0")

	first := host.catalog(t)
	header := agent.header(t).ContentID()
	require.Equal(t, hex.EncodeToString(header[:]), first["agent/1.0.0"].Content)
	require.EqualValues(t, 3000, first["agent/1.0.0"].TotalBytes)
	require.True(t, agent.manifest.ReleasedAt.Equal(first["agent/1.0.0"].ReleasedAt))
	require.WithinDuration(t, time.Now(), first["agent/1.0.0"].ImportedAt, time.Minute)

	require.NoError(t, os.Rename(l.at("agent"), l.at(".mat")))
	service.sweep(t) // Vòng báo tự chạy vì tình trạng gói vừa đổi.
	l.requireCatalog(t, host, "content/2.0.0")
	require.NoError(t, os.Rename(l.at(".mat"), l.at("agent")))
	service.sweep(t)
	l.requireCatalog(t, host, "agent/1.0.0", "content/2.0.0")
	require.Equal(t, first, host.catalog(t))
}

// TestCatalogCatchesUpWhenAgentManagementReturns: Agent Management dừng lúc nhập một gói và lúc bấm Xoá
// một gói khác. Nhập vẫn được, gói bị xoá đứng ở "Đang xoá" và Agent vẫn tải được nó. Agent Management
// chạy lại thì trong vòng một phút gói mới có trong danh mục và gói kia biến mất, không ai phải làm gì.
// Bài này chờ đúng nhịp thật của vòng báo nên mất gần một phút.
func TestCatalogCatchesUpWhenAgentManagementReturns(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newCatalogHost(t)
	key := l.signingKey(t, "agent/k1.pem")
	_, old := agentPackage(t, "1.0.0", 1, key)
	_, fresh := agentPackage(t, "1.1.0", 2, key)
	service := l.start(t, serving{catalog: host.client(t)})
	i := newImporter(service.client)
	id := i.store(t, old).GetPackageId()
	l.requireCatalog(t, host, "agent/1.0.0")
	stored := l.tree(t)

	host.stop()
	i.store(t, fresh)
	pending, err := i.remove(t, id)
	require.NoError(t, err)
	require.True(t, pending, "chưa có câu trả lời nào")
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": removing, "1.1.0": available}, i.states(t))
	for name, sum := range stored {
		require.Equal(t, sum, l.tree(t)[name], "Agent vẫn phải tải được gói đang chờ xoá")
	}
	require.Empty(t, l.audit(t, "package.remove"), "chưa có kết quả thì chưa ghi kiểm toán")

	host.start(t)
	back := time.Now()
	require.Eventually(t, func() bool { return host.has(t, "agent/1.1.0") && len(i.states(t)) == 1 }, 65*time.Second, 100*time.Millisecond)
	require.LessOrEqual(t, time.Since(back), time.Minute+2*time.Second, "tự khớp lại trong vòng một phút")
	require.Len(t, l.audit(t, "package.remove"), 1)
	require.Len(t, l.tree(t), len(stored), "chỉ còn các tệp của gói mới")
}

// TestPageWarnsWhenTheCatalogIsOverdue (06.20 mục 15, ca 24c): quá 5 phút chưa báo được thì trang cảnh
// báo kèm giờ của lần báo được gần nhất, và số đo tuổi tăng theo. Báo được thì hết. Tiến trình vừa khởi
// động mà chưa báo được lần nào cũng được tính 5 phút.
func TestPageWarnsWhenTheCatalogIsOverdue(t *testing.T) {
	t.Parallel()
	l, host, hands := newLab(t), newCatalogHost(t), newClock()
	page := func(t *testing.T, r *running) *updatev1.ListPackagesResponse {
		t.Helper()
		got, err := r.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: actor(auth.RoleReadOnly)})
		require.NoError(t, err)
		return got
	}
	service := l.start(t, serving{now: hands.now, catalog: host.client(t), byHand: true})
	require.False(t, page(t, service).GetCatalogOverdue())
	require.Nil(t, page(t, service).GetCatalogSyncedAt(), "chưa lần nào")
	hands.add(5*time.Minute + time.Second)
	require.True(t, page(t, service).GetCatalogOverdue())

	service.round(t)
	synced := hands.now()
	require.False(t, page(t, service).GetCatalogOverdue())
	require.WithinDuration(t, synced, page(t, service).GetCatalogSyncedAt().AsTime(), time.Millisecond)
	require.Zero(t, service.gauge(t, "edr_update_sync_age_seconds"))

	host.stop()
	for range 2 { // Lượt nào cũng hỏng: mốc không được nhích.
		hands.add(3 * time.Minute)
		require.Error(t, service.catalog.Report(t.Context(), service.importer))
	}
	require.True(t, page(t, service).GetCatalogOverdue())
	require.WithinDuration(t, synced, page(t, service).GetCatalogSyncedAt().AsTime(), time.Millisecond)
	require.InDelta(t, 360, service.gauge(t, "edr_update_sync_age_seconds"), 1)
	host.start(t)
	service.round(t)
	require.False(t, page(t, service).GetCatalogOverdue())
}

// TestPageShowsWhoUsesAPackage (06.20 mục 8.1 và 12): trang ghi gói đang được dùng vào việc gì, kể cả gói
// đang thiếu tệp mà vẫn là phiên bản đích. Không còn ai dùng thì hết.
func TestPageShowsWhoUsesAPackage(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newCatalogHost(t)
	key := l.signingKey(t, "agent/k1.pem")
	service := l.start(t, serving{catalog: host.client(t), byHand: true})
	i := newImporter(service.client)
	for n, version := range []string{"1.0.0", "1.1.0"} {
		_, file := agentPackage(t, version, byte(n), key)
		i.store(t, file)
	}
	require.NoError(t, os.RemoveAll(l.at("agent/1.0.0")))
	host.use(packagecontract.KindAgent, "1.0.0", false, am.CatalogPackageUse_CATALOG_PACKAGE_USE_TARGET)
	host.use(packagecontract.KindAgent, "1.1.0", false, am.CatalogPackageUse_CATALOG_PACKAGE_USE_PREVIOUS, am.CatalogPackageUse_CATALOG_PACKAGE_USE_TARGET, 99)
	service.round(t)
	uses := func() map[string][]updatev1.PackageUseKind {
		out := map[string][]updatev1.PackageUseKind{}
		for _, p := range i.livePackages(t) {
			out[p.GetVersion()] = p.GetUses()
		}
		return out
	}
	require.Equal(t, missing, i.states(t)["1.0.0"])
	require.Equal(t, map[string][]updatev1.PackageUseKind{
		"1.0.0": {updatev1.PackageUseKind_PACKAGE_USE_KIND_TARGET},
		"1.1.0": {updatev1.PackageUseKind_PACKAGE_USE_KIND_PREVIOUS, updatev1.PackageUseKind_PACKAGE_USE_KIND_TARGET,
			updatev1.PackageUseKind_PACKAGE_USE_KIND_UNSPECIFIED}, // Việc mà bản này chưa biết vẫn là đang dùng.
	}, uses())
	require.True(t, host.has(t, "agent/1.1.0"), "gói thiếu tệp không có trong danh mục")

	host.use(packagecontract.KindAgent, "1.0.0", false)
	host.use(packagecontract.KindAgent, "1.1.0", false)
	service.round(t)
	require.Equal(t, map[string][]updatev1.PackageUseKind{"1.0.0": nil, "1.1.0": nil}, uses())
}

// supersededWorld là một bộ nhận diện 1.0.0 từng được phát hành, nay đã bị thay thế.
type supersededWorld struct {
	*lab
	importer              // Người nhập gói, trên lần chạy hiện tại.
	host     *catalogHost // Agent Management, luôn trả lời là bản này đã bị thay thế.
	hands    *clock       // Đồng hồ của dịch vụ.
	service  *running     // Lần chạy hiện tại; vòng báo do test gọi từng lượt.
	file     []byte       // Tệp .edrpkg của bộ nhận diện.
	first    string       // package_id của lần nhập đầu.
}

// restart dừng dịch vụ rồi chạy lại.
func (w *supersededWorld) restart(t *testing.T) {
	t.Helper()
	w.service.stop()
	w.service = w.start(t, serving{now: w.hands.now, catalog: w.host.client(t), byHand: true})
	w.importer.client = w.service.client
}

// minutes chạy n lượt báo, mỗi lượt cách nhau một phút.
func (w *supersededWorld) minutes(t *testing.T, n int) {
	t.Helper()
	for range n {
		w.hands.add(time.Minute)
		w.service.round(t)
	}
}

// TestSupersededContentLeavesTheStore (06.20 mục 15, ca 23): bộ nhận diện từng được dùng mà bị thay thế
// liên tục một giờ thì tự xoá. Mọi chuyện làm đứt "liên tục", hay một lần nhập mới, đều phải giữ nó lại.
func TestSupersededContentLeavesTheStore(t *testing.T) {
	t.Parallel()
	const hours = 3 * 60 // Ba giờ, tính bằng phút.
	tests := []struct {
		name string                                 // Tên ca.
		do   func(t *testing.T, w *supersededWorld) // Việc xảy ra từ lúc bản này bắt đầu bị thay thế.
		gone bool                                   // Cuối cùng gói có bị xoá không.
	}{
		{"59 phút", func(t *testing.T, w *supersededWorld) { w.minutes(t, 60) }, false},
		{"62 phút", func(t *testing.T, w *supersededWorld) { w.minutes(t, 63) }, true},
		{"nhập lại khi đã bị xoá", func(t *testing.T, w *supersededWorld) {
			w.minutes(t, 63)
			require.Empty(t, w.livePackages(t))
			require.NotEqual(t, w.first, w.store(t, w.file).GetPackageId())
			w.minutes(t, hours)
		}, false},
		{"nhập lại khi còn trong kho", func(t *testing.T, w *supersededWorld) {
			w.minutes(t, 30)
			require.True(t, w.store(t, w.file).GetAlreadyStored())
			w.minutes(t, hours)
		}, false},
		{"nhập lại khi còn trong kho mà dịch vụ dừng giữa chừng", func(t *testing.T, w *supersededWorld) {
			w.minutes(t, 30)
			w.service.stop()
			// Không có goroutine của kho: gói gửi xong thì đứng ở "đang kiểm", như khi dịch vụ chết ngay sau đó.
			w.service = w.start(t, serving{now: w.hands.now, idle: true})
			w.importer.client = w.service.client
			_, err := w.append(t, w.begin(t, len(w.file)).GetUploadId(), w.file, 0)
			require.NoError(t, err)
			w.restart(t)
			w.service.sweep(t)
			w.minutes(t, hours)
		}, false},
		{"dịch vụ dừng ba giờ", func(t *testing.T, w *supersededWorld) {
			w.minutes(t, 30)
			w.service.stop()
			w.hands.add(3 * time.Hour)
			w.restart(t)
			w.minutes(t, 59)
		}, false},
		{"dịch vụ dừng ba giờ rồi chạy thêm hơn một giờ", func(t *testing.T, w *supersededWorld) {
			w.minutes(t, 30)
			w.hands.add(3 * time.Hour)
			w.minutes(t, 63)
		}, true},
		{"đồng hồ nhảy tới một ngày rồi lùi về", func(t *testing.T, w *supersededWorld) {
			w.minutes(t, 30)
			w.hands.add(24 * time.Hour)
			w.minutes(t, 30)
			w.hands.add(-24 * time.Hour)
			w.minutes(t, 59)
		}, false},
		{"đồng hồ lùi một ngày", func(t *testing.T, w *supersededWorld) {
			w.minutes(t, 30)
			w.hands.add(-24 * time.Hour)
			w.minutes(t, 59)
		}, false},
		{"có lúc được dùng lại", func(t *testing.T, w *supersededWorld) {
			w.minutes(t, 59)
			w.host.use(packagecontract.KindContent, "1.0.0", false, am.CatalogPackageUse_CATALOG_PACKAGE_USE_TRIAL)
			w.minutes(t, 1)
			w.host.use(packagecontract.KindContent, "1.0.0", true)
			w.minutes(t, 59)
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := &supersededWorld{lab: newLab(t), host: newCatalogHost(t), hands: newClock()}
			w.file = newDraft(t, packagecontract.KindContent, "1.0.0", part{"nhan-dien.bin", noise(1, 500)}).sign(t, w.signingKey(t, "content/k2.pem"))
			w.service = w.start(t, serving{now: w.hands.now, catalog: w.host.client(t), byHand: true})
			w.importer = newImporter(w.service.client)
			w.first = w.store(t, w.file).GetPackageId()
			w.host.use(packagecontract.KindContent, "1.0.0", false, am.CatalogPackageUse_CATALOG_PACKAGE_USE_RELEASED)
			w.service.round(t) // Lần nhập này được thấy là đang dùng.
			w.host.use(packagecontract.KindContent, "1.0.0", true)
			tt.do(t, w)
			if !tt.gone {
				require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available}, w.states(t))
				return
			}
			require.Empty(t, w.livePackages(t))
			require.Empty(t, w.tree(t))
			rows := w.audit(t, "package.remove")
			require.Len(t, rows, 1)
			require.Equal(t, []string{"system", "update-service", "success", w.first}, []string{rows[0].ActorType, rows[0].ActorID, rows[0].Outcome, rows[0].ObjectID})
		})
	}
}

// TestUnusedContentIsNeverRemovedByTheSystem: bộ nhận diện chưa từng được thấy là đang dùng thì không tự
// xoá, dù Agent Management nói bản đó đã bị thay thế: có thể người dùng vừa nhập lại nó để phát hành.
func TestUnusedContentIsNeverRemovedByTheSystem(t *testing.T) {
	t.Parallel()
	w := &supersededWorld{lab: newLab(t), host: newCatalogHost(t), hands: newClock()}
	file := newDraft(t, packagecontract.KindContent, "1.0.0", part{"nhan-dien.bin", noise(1, 500)}).sign(t, w.signingKey(t, "content/k2.pem"))
	w.service = w.start(t, serving{now: w.hands.now, catalog: w.host.client(t), byHand: true})
	w.importer = newImporter(w.service.client)
	w.store(t, file)
	w.host.use(packagecontract.KindContent, "1.0.0", true)
	w.minutes(t, 90)
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available}, w.states(t))
}
