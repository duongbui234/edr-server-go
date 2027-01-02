package integration

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// catalogClients chạy một tiến trình Agent Management trên database của l và trả hai client của
// PackageCatalogService: một bằng cặp khoá gọi đi của Update Service (bên được phép), một bằng danh
// tính API Gateway (bên không được phép). uses là phiên bản nào đang được dùng; nil là không có.
func (l *groupTreeLab) catalogClients(uses agentmanagement.PackageUses, log slog.Handler) (store, gateway am.PackageCatalogServiceClient) {
	l.t.Helper()
	srv := agentmanagement.NewGRPCServer(l.runtime, l.ca, loadInternalIdentity(l.t, l.identities, mtls.AgentManagement), agentmanagement.ServerOptions{
		AgentCertTTL: time.Hour, // Không dùng trong bài này nhưng server đòi.
		Log:          slog.New(log),
		PackageUses:  uses,
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(l.t, err)
	go func() { _ = srv.Serve(listener) }()
	l.t.Cleanup(srv.Stop)
	dial := func(identity *mtls.Identity) am.PackageCatalogServiceClient {
		conn, err := grpc.NewClient(listener.Addr().String(),
			grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
		require.NoError(l.t, err)
		l.t.Cleanup(func() { _ = conn.Close() })
		return am.NewPackageCatalogServiceClient(conn)
	}
	dir := filepath.Join(l.identities, mtls.UpdateService, mtls.ClientPairDir)
	caller, err := mtls.Load(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"), mtls.UpdateService)
	require.NoError(l.t, err)
	return dial(caller), dial(loadInternalIdentity(l.t, l.identities, mtls.APIGateway))
}

// catalogPackage là một gói Update Service báo. content là byte lặp lại trong mã nội dung; imported là
// giờ vào kho, tính bằng phút sau một mốc cố định.
func catalogPackage(kind am.CatalogPackageKind, version string, content byte, imported int) *am.CatalogPackage {
	base := time.Date(2027, 1, 12, 2, 0, 0, 0, time.UTC)
	return &am.CatalogPackage{Kind: kind, Version: version, ManifestSha256: bytes.Repeat([]byte{content}, 32), TotalBytes: 1000,
		ReleasedAt: timestamppb.New(base.Add(-24 * time.Hour)), ImportedAt: timestamppb.New(base.Add(time.Duration(imported) * time.Minute))}
}

const (
	agentKind   = am.CatalogPackageKind_CATALOG_PACKAGE_KIND_AGENT
	contentKind = am.CatalogPackageKind_CATALOG_PACKAGE_KIND_CONTENT
)

// catalogRows đọc cả danh mục, mỗi dòng "loại phiên bản nội dung phút", theo thứ tự.
func (l *groupTreeLab) catalogRows() []string {
	l.t.Helper()
	rows, err := l.super.QueryContext(l.t.Context(), `
		SELECT kind || ' ' || version || ' ' || get_byte(manifest_sha256, 0) || ' ' ||
		       extract(epoch FROM imported_at - '2027-01-12 02:00:00+00')::int / 60
		FROM package_catalog ORDER BY kind, version`)
	require.NoError(l.t, err)
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var row string
		require.NoError(l.t, rows.Scan(&row))
		out = append(out, row)
	}
	require.NoError(l.t, rows.Err())
	return out
}

// TestSyncPackagesReplacesTheWholeCatalog (06.20 mục 8.1): danh mục luôn bằng đúng danh sách vừa gửi, gói
// giữ nguyên nội dung thì giữ giờ vào kho cũ, và phiên bản đổi nội dung thì được thay kèm log cảnh báo.
func TestSyncPackagesReplacesTheWholeCatalog(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	var log bytes.Buffer
	client, gateway := l.catalogClients(nil, slog.NewTextHandler(&log, nil))
	sync := func(packages ...*am.CatalogPackage) []*am.CatalogPackageStatus {
		t.Helper()
		out, err := client.SyncPackages(t.Context(), &am.SyncPackagesRequest{Packages: packages})
		require.NoError(t, err)
		return out.GetStatuses()
	}

	got := sync(catalogPackage(agentKind, "1.1.0", 1, 0), catalogPackage(contentKind, "1.1.0", 2, 0), catalogPackage(agentKind, "1.10.0", 3, 0))
	require.Equal(t, []string{"agent 1.1.0 1 0", "agent 1.10.0 3 0", "content 1.1.0 2 0"}, l.catalogRows())
	require.Len(t, got, 3, "một phần tử cho mỗi gói đã gửi")
	for _, s := range got {
		require.Empty(t, s.GetUses())
		require.False(t, s.GetSuperseded())
	}
	require.Empty(t, log.String())

	// 1.1.0 được nhận lại từ kho: cùng nội dung, giờ vào kho mới. 1.10.0 rời kho. Bộ nhận diện đổi nội dung.
	sync(catalogPackage(agentKind, "1.1.0", 1, 60), catalogPackage(contentKind, "1.1.0", 9, 60))
	require.Equal(t, []string{"agent 1.1.0 1 0", "content 1.1.0 9 60"}, l.catalogRows())
	require.Contains(t, log.String(), "một phiên bản trong danh mục đổi sang nội dung khác")
	require.Contains(t, log.String(), "kind=content")

	sync() // Kho không còn gói nào.
	require.Empty(t, l.catalogRows())

	_, err := gateway.SyncPackages(t.Context(), &am.SyncPackagesRequest{})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = gateway.RetirePackage(t.Context(), &am.RetirePackageRequest{Kind: agentKind, Version: "1.0.0"})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}

// TestSyncPackagesRefusesAMalformedList: một gói sai là cả danh sách bị từ chối và danh mục giữ nguyên;
// nhận một phần thì các gói còn lại bị coi là đã rời kho.
func TestSyncPackagesRefusesAMalformedList(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	client, _ := l.catalogClients(nil, slog.DiscardHandler)
	good := catalogPackage(agentKind, "1.1.0", 1, 0)
	_, err := client.SyncPackages(t.Context(), &am.SyncPackagesRequest{Packages: []*am.CatalogPackage{good}})
	require.NoError(t, err)

	edit := func(change func(p *am.CatalogPackage)) []*am.CatalogPackage {
		p := catalogPackage(agentKind, "1.2.0", 1, 0)
		change(p)
		return []*am.CatalogPackage{p}
	}
	many := make([]*am.CatalogPackage, contract.MaxCatalogPackages+1)
	for n := range many {
		many[n] = catalogPackage(agentKind, fmt.Sprintf("2.0.%d", n), 1, 0)
	}
	tests := []struct {
		name     string               // Tên ca.
		packages []*am.CatalogPackage // Danh sách gửi tới.
	}{
		{"trùng loại và phiên bản", []*am.CatalogPackage{good, good}},
		{"quá 200 gói", many},
		{"không có loại", edit(func(p *am.CatalogPackage) { p.Kind = 0 })},
		{"loại lạ", edit(func(p *am.CatalogPackage) { p.Kind = 9 })},
		{"phiên bản có số 0 thừa", edit(func(p *am.CatalogPackage) { p.Version = "1.02.0" })},
		{"mã nội dung cụt", edit(func(p *am.CatalogPackage) { p.ManifestSha256 = []byte{1} })},
		{"cỡ bằng 0", edit(func(p *am.CatalogPackage) { p.TotalBytes = 0 })},
		{"cỡ quá lớn", edit(func(p *am.CatalogPackage) { p.TotalBytes = 1 << 63 })},
		{"thiếu giờ phát hành", edit(func(p *am.CatalogPackage) { p.ReleasedAt = nil })},
		{"thiếu giờ vào kho", edit(func(p *am.CatalogPackage) { p.ImportedAt = nil })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.SyncPackages(t.Context(), &am.SyncPackagesRequest{Packages: tt.packages})
			require.Equal(t, codes.InvalidArgument, status.Code(err), err)
			require.Equal(t, contract.InvalidRequest, rpcerr.Reason(err))
			require.Equal(t, []string{"agent 1.1.0 1 0"}, l.catalogRows())
		})
	}
	_, err = client.SyncPackages(t.Context(), &am.SyncPackagesRequest{Packages: many[:contract.MaxCatalogPackages]})
	require.NoError(t, err, "đúng 200 gói thì được")
	_, err = client.RetirePackage(t.Context(), &am.RetirePackageRequest{Kind: agentKind, Version: "1.2"})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

// setTarget đặt version làm phiên bản đích của group qua đúng đường Console dùng: SaveGroupPolicy chỉ mang mục phiên
// bản đích, nên các mục khác giữ nguyên. Server khoá cây nhóm, rồi dòng danh mục FOR SHARE, rồi ghi đích
// (06.21 mục 6.1). expected là số phiên bản policy nhóm đang có. Trả lỗi của lời gọi.
func (l *groupTreeLab) setTarget(ctx context.Context, group string, expected int32, version string) error {
	_, err := l.policy.SaveGroupPolicy(ctx, &am.SaveGroupPolicyRequest{
		Actor:           commandActor("administrator"), // Chỉ Administrator đặt được đích.
		GroupId:         group,                         // Nhóm nhận đích.
		ExpectedVersion: expected,                      // Lệch thì server từ chối vì có người vừa lưu.
		AgentVersion:    &am.AgentVersionSetting{Mode: am.AgentVersionMode_AGENT_VERSION_MODE_VERSION, Version: version},
	})
	return err
}

// TestRetirePackageAsksWhoUsesIt (06.20 mục 8.2 và 8.4, 06.21 mục 6.4): phiên bản đang là đích thì không xoá được và
// dòng còn nguyên, kể cả khi gói đã rời danh mục vì thiếu tệp; phiên bản không ai dùng thì xoá được, gọi lại vẫn được.
// Phiên bản đang dùng mà không có trong danh sách vẫn được trả lời. Xoá nhóm thì đích riêng của nó hết được dùng.
func TestRetirePackageAsksWhoUsesIt(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	client, _ := l.catalogClients(nil, slog.DiscardHandler) // nil: đọc bảng đích thật.
	report := func(packages ...*am.CatalogPackage) []*am.CatalogPackageStatus {
		t.Helper()
		out, err := client.SyncPackages(t.Context(), &am.SyncPackagesRequest{Packages: packages})
		require.NoError(t, err)
		return out.GetStatuses()
	}
	kept := []*am.CatalogPackage{
		catalogPackage(agentKind, "1.1.0", 1, 0), catalogPackage(agentKind, "1.2.0", 2, 0), catalogPackage(contentKind, "1.1.0", 3, 0)}
	report(append(kept, catalogPackage(agentKind, "1.0.0", 4, 0))...)
	child := l.group("Kế toán", "")
	require.NoError(t, l.setTarget(t.Context(), contract.RootGroupID, 0, "1.1.0"))
	require.NoError(t, l.setTarget(t.Context(), child, 0, "1.0.0"))

	uses := map[string]int{}
	for _, s := range report(kept...) { // Gói 1.0.0 thiếu tệp nên không được báo nữa.
		uses[fmt.Sprint(s.GetKind(), " ", s.GetVersion())] = len(s.GetUses())
	}
	require.Equal(t, map[string]int{
		fmt.Sprint(agentKind, " 1.0.0"): 1, fmt.Sprint(agentKind, " 1.1.0"): 1,
		fmt.Sprint(agentKind, " 1.2.0"): 0, fmt.Sprint(contentKind, " 1.1.0"): 0,
	}, uses)

	for _, version := range []string{"1.1.0", "1.0.0"} {
		_, err := client.RetirePackage(t.Context(), &am.RetirePackageRequest{Kind: agentKind, Version: version})
		require.Equal(t, codes.FailedPrecondition, status.Code(err), version)
		require.Equal(t, contract.PackageInUse, rpcerr.Reason(err))
	}
	for range 2 { // Lần hai là câu trả lời đầu bị mất trên đường về.
		_, err := client.RetirePackage(t.Context(), &am.RetirePackageRequest{Kind: agentKind, Version: "1.2.0"})
		require.NoError(t, err)
	}
	require.Equal(t, []string{"agent 1.1.0 1 0", "content 1.1.0 3 0"}, l.catalogRows(), "cùng số phiên bản ở loại khác thì không bị đụng tới")

	admin := commandActor("administrator")
	nodes, _ := l.tree(admin)
	require.NoError(t, l.remove(admin, child, nodes[child].GetGroup().GetRevision()))
	_, err := client.RetirePackage(t.Context(), &am.RetirePackageRequest{Kind: agentKind, Version: "1.0.0"})
	require.NoError(t, err, "nhóm đã xoá thì đích của nó không còn giữ gói")
}

// TestRetireRacesWithSettingTheTarget (06.20 mục 15, ca 18): 200 lần xoá đua với việc đặt chính phiên bản đó làm đích,
// trong lúc lượt báo danh mục cũng bỏ nó. Mỗi lần đúng một bên thắng, và không ai bị kẹt.
//
// Đặt đích đi qua gRPC và đọc cả cây nên chậm hơn việc xoá: xuất phát cùng lúc thì gần như lần nào bên xoá cũng thắng.
// lead là độ lệch giờ xuất phát, tự chỉnh sau mỗi lần về phía bên vừa thua, nên cả hai bên đều thắng được trên máy
// nhanh lẫn chậm. Đúng hay sai của mỗi lần không phụ thuộc lead.
func TestRetireRacesWithSettingTheTarget(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	client, _ := l.catalogClients(nil, slog.DiscardHandler)
	const races = 200
	version := func(n int) string { return fmt.Sprintf("1.%d.0", n) }
	all := make([]*am.CatalogPackage, races)
	for n := range all {
		all[n] = catalogPackage(agentKind, version(n), 1, 0)
	}
	_, err := client.SyncPackages(t.Context(), &am.SyncPackagesRequest{Packages: all})
	require.NoError(t, err)

	var lead time.Duration // Dương: hoãn bên xoá và lượt báo. Âm: hoãn bên đặt đích.
	var saved int32        // Số phiên bản policy của nhóm gốc; mỗi lần đặt được thì tăng một.
	current := ""          // Đích mà nhóm gốc phải đang có.
	retired, targeted := 0, 0
	for n := range races {
		var retireErr, targetErr, syncErr error
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second) // Kẹt thì test hỏng ở đây chứ không treo.
		start := make(chan struct{})
		var racers sync.WaitGroup
		// time.Sleep ở đây không chờ điều kiện nào; nó chỉ xê dịch giờ xuất phát, và giá trị âm trả về ngay.
		racers.Go(func() {
			<-start
			time.Sleep(lead)
			_, retireErr = client.RetirePackage(ctx, &am.RetirePackageRequest{Kind: agentKind, Version: version(n)})
		})
		racers.Go(func() {
			<-start
			time.Sleep(-lead)
			targetErr = l.setTarget(ctx, contract.RootGroupID, saved, version(n))
		})
		// Lượt báo không còn phiên bản đang đua, nên nó cũng xoá dòng cùng lúc với hai bên kia. Danh sách không được
		// chứa phiên bản đó: báo lại một gói vừa xoá làm dòng sống lại và cả hai bên cùng "thắng".
		racers.Go(func() {
			<-start
			time.Sleep(lead)
			_, syncErr = client.SyncPackages(ctx, &am.SyncPackagesRequest{Packages: all[n+1:]})
		})
		close(start)
		racers.Wait()
		cancel()
		require.NoError(t, syncErr)
		if targetErr == nil {
			targeted++
			saved++
			current = version(n)
			lead -= time.Millisecond
			require.Equal(t, codes.FailedPrecondition, status.Code(retireErr), "đã là đích thì không được xoá: %v", retireErr)
			require.Equal(t, contract.PackageInUse, rpcerr.Reason(retireErr))
		} else {
			retired++
			lead += time.Millisecond
			require.Equal(t, contract.AgentVersionUnavailable, rpcerr.Reason(targetErr), "thua thì phải thua vì gói đã xoá: %v", targetErr)
			require.NoError(t, retireErr, "không đặt được đích thì việc xoá phải thắng")
		}
	}
	t.Logf("xoá thắng %d lần, đặt đích thắng %d lần", retired, targeted)
	require.Positive(t, retired, "chưa lần nào bên xoá thắng nên cuộc đua chưa được thử")
	require.Positive(t, targeted, "chưa lần nào bên đặt đích thắng nên cuộc đua chưa được thử")
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_group_version_target WHERE target = $1`, current))
	l.requireSoundTree()
}

// TestRetireSeesATargetCommittedWhileItWaits dựng đúng thứ tự khó của ca 18 thay vì chờ may rủi: lượt đặt đích đã giữ
// dòng gói và chưa commit, RetirePackage tới sau và phải chờ, rồi phải thấy đích vừa commit. Chiều ngược lại cũng vậy:
// việc xoá đang giữ dòng thì lượt đặt đích chờ rồi không còn thấy dòng.
func TestRetireSeesATargetCommittedWhileItWaits(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	client, _ := l.catalogClients(nil, slog.DiscardHandler)
	_, err := client.SyncPackages(t.Context(), &am.SyncPackagesRequest{Packages: []*am.CatalogPackage{
		catalogPackage(agentKind, "1.1.0", 1, 0), catalogPackage(agentKind, "1.2.0", 1, 0)}})
	require.NoError(t, err)

	// Khoá bảng kiểm toán để lượt đặt đích đứng lại sau khi đã giữ dòng gói: dòng kiểm toán là một trong các câu cuối
	// của giao dịch đó.
	hold, err := l.super.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = hold.Rollback() }() // Bài hỏng giữa chừng thì vẫn nhả khoá; sau Commit thì không làm gì.
	_, err = hold.ExecContext(t.Context(), `LOCK TABLE audit_events IN EXCLUSIVE MODE`)
	require.NoError(t, err)
	saved := make(chan error, 1)
	go func() { saved <- l.setTarget(t.Context(), contract.RootGroupID, 0, "1.1.0") }()
	l.waitBlocked("audit_events")
	answer := make(chan error, 1)
	go func() {
		_, err := client.RetirePackage(t.Context(), &am.RetirePackageRequest{Kind: agentKind, Version: "1.1.0"})
		answer <- err
	}()
	l.waitBlocked("FOR UPDATE")
	require.NoError(t, hold.Commit())
	require.NoError(t, <-saved)
	require.Equal(t, contract.PackageInUse, rpcerr.Reason(<-answer))

	tx, err := l.runtime.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(t.Context(), `DELETE FROM package_catalog WHERE kind = 'agent' AND version = '1.2.0'`)
	require.NoError(t, err)
	go func() { saved <- l.setTarget(t.Context(), contract.RootGroupID, 1, "1.2.0") }()
	l.waitBlocked("FOR SHARE")
	require.NoError(t, tx.Commit())
	require.Equal(t, contract.AgentVersionUnavailable, rpcerr.Reason(<-saved), "gói vừa bị xoá thì không còn chọn được")
}

// waitBlocked chờ tới khi một câu lệnh chứa part trong database của bài đang đứng chờ khoá.
func (l *groupTreeLab) waitBlocked(part string) {
	l.t.Helper()
	require.Eventually(l.t, func() bool {
		return l.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = $1 AND wait_event_type = 'Lock' AND position($2 IN query) > 0`,
			strings.ToLower(l.name), part) > 0
	}, 10*time.Second, 5*time.Millisecond, "không câu %s nào phải chờ", part)
}
