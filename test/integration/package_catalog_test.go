package integration

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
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
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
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

// targetTable dựng bảng test_target thay cho bảng đích của ticket 09 và trả hàm đọc nó. Mỗi dòng là một
// phiên bản Agent đang là đích.
func (l *groupTreeLab) targetTable() agentmanagement.PackageUses {
	l.t.Helper()
	l.exec(`CREATE TABLE test_target (version text PRIMARY KEY)`)
	l.exec(`GRANT SELECT, INSERT ON test_target TO agent_management_runtime`)
	return func(ctx context.Context, tx *sql.Tx) (map[agentmanagement.PackageKey]agentmanagement.PackageUsage, error) {
		rows, err := tx.QueryContext(ctx, `SELECT version FROM test_target`)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rows.Close() }()
		out := map[agentmanagement.PackageKey]agentmanagement.PackageUsage{}
		for rows.Next() {
			key := agentmanagement.PackageKey{Kind: packagecontract.KindAgent}
			if err := rows.Scan(&key.Version); err != nil {
				return nil, err
			}
			out[key] = agentmanagement.PackageUsage{Uses: []am.CatalogPackageUse{am.CatalogPackageUse_CATALOG_PACKAGE_USE_TARGET}}
		}
		return out, rows.Err()
	}
}

// TestRetirePackageAsksWhoUsesIt (06.20 mục 8.2 và 8.4): phiên bản đang là đích thì không xoá được và dòng
// còn nguyên, kể cả khi gói đã rời danh mục vì thiếu tệp; phiên bản không ai dùng thì xoá được, gọi lại
// vẫn được. Phiên bản đang dùng mà không có trong danh sách vẫn được trả lời.
func TestRetirePackageAsksWhoUsesIt(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	client, _ := l.catalogClients(l.targetTable(), slog.DiscardHandler)
	l.exec(`INSERT INTO test_target VALUES ('1.1.0'), ('1.0.0')`) // Gói 1.0.0 thiếu tệp nên không được báo.
	out, err := client.SyncPackages(t.Context(), &am.SyncPackagesRequest{Packages: []*am.CatalogPackage{
		catalogPackage(agentKind, "1.1.0", 1, 0), catalogPackage(agentKind, "1.2.0", 2, 0), catalogPackage(contentKind, "1.1.0", 3, 0)}})
	require.NoError(t, err)
	uses := map[string]int{}
	for _, s := range out.GetStatuses() {
		uses[fmt.Sprint(s.GetKind(), " ", s.GetVersion())] = len(s.GetUses())
	}
	require.Equal(t, map[string]int{
		fmt.Sprint(agentKind, " 1.0.0"): 1, fmt.Sprint(agentKind, " 1.1.0"): 1,
		fmt.Sprint(agentKind, " 1.2.0"): 0, fmt.Sprint(contentKind, " 1.1.0"): 0,
	}, uses)

	for _, version := range []string{"1.1.0", "1.0.0"} {
		_, err = client.RetirePackage(t.Context(), &am.RetirePackageRequest{Kind: agentKind, Version: version})
		require.Equal(t, codes.FailedPrecondition, status.Code(err), version)
		require.Equal(t, contract.PackageInUse, rpcerr.Reason(err))
	}
	for range 2 { // Lần hai là câu trả lời đầu bị mất trên đường về.
		_, err = client.RetirePackage(t.Context(), &am.RetirePackageRequest{Kind: agentKind, Version: "1.2.0"})
		require.NoError(t, err)
	}
	require.Equal(t, []string{"agent 1.1.0 1 0", "content 1.1.0 3 0"}, l.catalogRows(), "cùng số phiên bản ở loại khác thì không bị đụng tới")
}

// setTarget đặt version làm đích đúng thứ tự khoá của 06.21 mục 6.1: khoá cây nhóm, rồi dòng danh mục FOR
// SHARE, rồi ghi đích. Trả false khi phiên bản không còn trong danh mục.
func (l *groupTreeLab) setTarget(version string) (bool, error) {
	ctx := l.t.Context()
	tx, err := l.runtime.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	// Bản chạy thật khoá dòng nhóm gốc trước mọi việc sửa policy; bảng này không ai khác khoá trong bài.
	if _, err := tx.ExecContext(ctx, `SELECT group_id FROM agent_group WHERE parent_id IS NULL FOR UPDATE`); err != nil {
		return false, err
	}
	var content []byte
	switch err := tx.QueryRowContext(ctx, `SELECT manifest_sha256 FROM package_catalog WHERE kind = 'agent' AND version = $1 FOR SHARE`, version).Scan(&content); {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO test_target VALUES ($1)`, version); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// TestRetireRacesWithSettingTheTarget (06.20 mục 15, ca 18): 200 lần xoá đua với việc đặt chính phiên bản đó
// làm đích, trong lúc các lượt báo danh mục vẫn chạy. Mỗi lần đúng một bên thắng, và không ai bị kẹt.
func TestRetireRacesWithSettingTheTarget(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	client, _ := l.catalogClients(l.targetTable(), slog.DiscardHandler)
	const races = 200
	version := func(n int) string { return fmt.Sprintf("1.%d.0", n) }
	all := make([]*am.CatalogPackage, races)
	for n := range all {
		all[n] = catalogPackage(agentKind, version(n), 1, 0)
	}
	_, err := client.SyncPackages(t.Context(), &am.SyncPackagesRequest{Packages: all})
	require.NoError(t, err)

	retired, targeted := 0, 0
	for n := range races {
		var retireErr, targetErr, syncErr error
		var chosen bool
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second) // Kẹt thì test hỏng ở đây chứ không treo.
		start := make(chan struct{})
		var both sync.WaitGroup
		both.Go(func() {
			<-start
			_, retireErr = client.RetirePackage(ctx, &am.RetirePackageRequest{Kind: agentKind, Version: version(n)})
		})
		both.Go(func() { <-start; chosen, targetErr = l.setTarget(version(n)) })
		// Lượt báo bỏ mọi gói đã đua xong, nên nó thật sự xoá dòng cùng lúc với hai bên kia.
		both.Go(func() {
			<-start
			_, syncErr = client.SyncPackages(ctx, &am.SyncPackagesRequest{Packages: all[n:]})
		})
		close(start)
		both.Wait()
		cancel()
		require.NoError(t, targetErr)
		require.NoError(t, syncErr)
		if chosen {
			targeted++
			require.Equal(t, codes.FailedPrecondition, status.Code(retireErr), "đã là đích thì không được xoá: %v", retireErr)
			require.Equal(t, contract.PackageInUse, rpcerr.Reason(retireErr))
		} else {
			retired++
			require.NoError(t, retireErr, "không đặt được đích thì việc xoá phải thắng")
		}
	}
	t.Logf("xoá thắng %d lần, đặt đích thắng %d lần", retired, targeted)
	require.Equal(t, targeted, l.count(`SELECT count(*) FROM test_target`))
}

// TestRetireSeesATargetCommittedWhileItWaits dựng đúng thứ tự khó của ca 18 thay vì chờ may rủi: đích được đặt
// trước và chưa commit, RetirePackage tới sau và phải chờ, rồi phải thấy đích vừa commit. Chiều ngược lại cũng
// vậy: việc xoá đang giữ dòng thì lượt đặt đích chờ rồi không còn thấy dòng.
func TestRetireSeesATargetCommittedWhileItWaits(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	client, _ := l.catalogClients(l.targetTable(), slog.DiscardHandler)
	_, err := client.SyncPackages(t.Context(), &am.SyncPackagesRequest{Packages: []*am.CatalogPackage{
		catalogPackage(agentKind, "1.1.0", 1, 0), catalogPackage(agentKind, "1.2.0", 1, 0)}})
	require.NoError(t, err)

	tx, err := l.runtime.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), `SELECT 1 FROM package_catalog WHERE kind = 'agent' AND version = '1.1.0' FOR SHARE`)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), `INSERT INTO test_target VALUES ('1.1.0')`)
	require.NoError(t, err)
	answer := make(chan error, 1)
	go func() {
		_, err := client.RetirePackage(t.Context(), &am.RetirePackageRequest{Kind: agentKind, Version: "1.1.0"})
		answer <- err
	}()
	l.waitBlocked("FOR UPDATE")
	require.NoError(t, tx.Commit())
	require.Equal(t, contract.PackageInUse, rpcerr.Reason(<-answer))

	tx, err = l.runtime.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), `DELETE FROM package_catalog WHERE kind = 'agent' AND version = '1.2.0'`)
	require.NoError(t, err)
	chosen := make(chan bool, 1)
	go func() {
		ok, err := l.setTarget("1.2.0")
		chosen <- ok || err != nil
	}()
	l.waitBlocked("FOR SHARE")
	require.NoError(t, tx.Commit())
	require.False(t, <-chosen, "gói vừa bị xoá thì không còn chọn được")
}

// waitBlocked chờ tới khi một câu lệnh chứa part trong database của bài đang đứng chờ khoá.
func (l *groupTreeLab) waitBlocked(part string) {
	l.t.Helper()
	require.Eventually(l.t, func() bool {
		return l.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = $1 AND wait_event_type = 'Lock' AND position($2 IN query) > 0`,
			strings.ToLower(l.name), part) > 0
	}, 10*time.Second, 5*time.Millisecond, "không câu %s nào phải chờ", part)
}
