package updateservice_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestNewInstallShowsEmptyStoreToEveryRole: kho vừa dựng, chưa có khoá nào thì cả ba vai trò
// thấy kho trống, chỗ trống thật, và đủ ba loại đều chưa có khoá.
func TestNewInstallShowsEmptyStoreToEveryRole(t *testing.T) {
	t.Parallel()
	client := newLab(t).client(t, mtls.APIGateway)
	for _, role := range []string{auth.RoleAdministrator, auth.RoleSOCAnalyst, auth.RoleReadOnly} {
		got, err := client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: actor(role)})
		require.NoError(t, err, role)
		require.Empty(t, got.GetPackages(), role)
		require.Positive(t, got.GetFreeBytes(), role)
		require.EqualValues(t, minFree, got.GetMinFreeBytes(), role)
		require.Regexp(t, `^\d+\.\d+\.\d+$`, got.GetServerVersion(), role)
		require.Len(t, got.GetTrustedKeys(), 3, role)
		for _, keys := range got.GetTrustedKeys() {
			require.Empty(t, keys.GetKeyIds(), role)
			require.Empty(t, keys.GetRejectedFiles(), role)
		}
	}
}

// TestListPackagesOrderAndRemoved: phiên bản mới đứng trước theo số chứ không theo chữ, đủ
// các tình trạng còn sống, và gói đã xoá không hiện.
func TestListPackagesOrderAndRemoved(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for _, row := range [][2]string{{"1.9.0", "available"}, {"1.10.0", "missing"}, {"2.0.0", "removed"}, {"1.0.0", "locked"}, {"1.1.0", "removing"}} {
		_, err := l.runtime.ExecContext(t.Context(), insertPackage, row[0], row[1])
		require.NoError(t, err, row)
	}
	_, err := l.runtime.ExecContext(t.Context(), `INSERT INTO package
		(package_id, kind, name, title, version, manifest_sha256, key_ids, min_server_version, released_at,
		 file_count, total_bytes, file_name, imported_by_name, imported_at, state, rule_review)
		VALUES (gen_random_uuid(), 'rules', 'windows-co-ban', 'Luật Windows cơ bản', '1.0.0', sha256('luật'), '{aaaaaaaaaaaaaaaa,bbbbbbbbbbbbbbbb}', '0.6.0', now(),
		 1, 10, 'luat.edrpkg', 'quan-tri', now(), 'available', 'waiting')`)
	require.NoError(t, err)

	got, err := l.client(t, mtls.APIGateway).ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: actor(auth.RoleReadOnly)})
	require.NoError(t, err)
	type line struct { // Phần của mỗi gói mà test so.
		version string
		state   updatev1.PackageState
	}
	var lines []line
	for _, p := range got.GetPackages() {
		lines = append(lines, line{p.GetVersion(), p.GetState()})
	}
	require.Equal(t, []line{
		{"1.10.0", updatev1.PackageState_PACKAGE_STATE_MISSING},
		{"1.9.0", updatev1.PackageState_PACKAGE_STATE_AVAILABLE},
		{"1.1.0", updatev1.PackageState_PACKAGE_STATE_REMOVING},
		{"1.0.0", updatev1.PackageState_PACKAGE_STATE_LOCKED},
		{"1.0.0", updatev1.PackageState_PACKAGE_STATE_AVAILABLE}, // Gói luật đứng sau gói Agent.
	}, lines)

	rules := got.GetPackages()[4]
	require.Equal(t, updatev1.StoredPackageKind_STORED_PACKAGE_KIND_RULES, rules.GetKind())
	require.Equal(t, "windows-co-ban", rules.GetName())
	require.Equal(t, "Luật Windows cơ bản", rules.GetTitle())
	require.Equal(t, []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"}, rules.GetKeyIds())
	require.Len(t, rules.GetManifestSha256(), 64)
	require.Equal(t, "quan-tri", rules.GetImportedByName())
	require.EqualValues(t, 10, rules.GetTotalBytes())
}

// TestUnusableKeysAreNamedAndNotTrusted (06.20 mục 15, ca 17): khoá hỏng và khoá nằm ở hai
// loại đều không được tin nhưng được nêu tên tệp; khoá tốt vẫn dùng được.
func TestUnusableKeysAreNamedAndNotTrusted(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	good := l.writeKey(t, "agent/tot.pem")
	l.writeKeyFile(t, "agent/K2.pem", []byte("không phải PEM"))
	l.writeKey(t, "content/chung.pem")
	shared, err := os.ReadFile(filepath.Join(l.keysDir, "content/chung.pem"))
	require.NoError(t, err)
	l.writeKeyFile(t, "rules/ban-chep.pem", shared) // Cùng một khoá ở hai loại.

	got, err := l.client(t, mtls.APIGateway).ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: actor(auth.RoleReadOnly)})
	require.NoError(t, err)
	keys := got.GetTrustedKeys()
	require.Len(t, keys, 3)
	require.Equal(t, []string{good}, keys[0].GetKeyIds())
	require.Equal(t, []string{"agent/K2.pem"}, keys[0].GetRejectedFiles())
	require.Empty(t, keys[1].GetKeyIds())
	require.Equal(t, []string{"content/chung.pem"}, keys[1].GetRejectedFiles())
	require.Empty(t, keys[2].GetKeyIds())
	require.Equal(t, []string{"rules/ban-chep.pem"}, keys[2].GetRejectedFiles())
}

// TestListPackagesRefusesActorTheGatewayDidNotVerify: service tự kiểm lại người gọi, nên yêu
// cầu thiếu hoặc sai danh tính bị từ chối dù đến từ đúng API Gateway.
func TestListPackagesRefusesActorTheGatewayDidNotVerify(t *testing.T) {
	t.Parallel()
	client := newLab(t).client(t, mtls.APIGateway)
	tests := []struct {
		name string                 // Tên ca.
		edit func(a *am.AdminActor) // Làm hỏng một trường của actor hợp lệ; nil nghĩa là không gửi actor.
	}{
		{name: "không có actor"},
		{name: "vai trò lạ", edit: func(a *am.AdminActor) { a.Role = "root" }},
		{name: "không có vai trò", edit: func(a *am.AdminActor) { a.Role = "" }},
		{name: "ID tài khoản sai", edit: func(a *am.AdminActor) { a.UserId = "admin" }},
		{name: "ID tài khoản rỗng", edit: func(a *am.AdminActor) { a.UserId = uuid.Nil.String() }},
		{name: "IP sai", edit: func(a *am.AdminActor) { a.Ip = "localhost" }},
		{name: "IP kèm zone", edit: func(a *am.AdminActor) { a.Ip = "fe80::1%eth0" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var who *am.AdminActor
			if tt.edit != nil {
				who = actor(auth.RoleAdministrator)
				tt.edit(who)
			}
			_, err := client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: who})
			require.Equal(t, codes.PermissionDenied, status.Code(err))
		})
	}
}

// TestOnlyAPIGatewayMayCall (06.20 mục 15, ca 25): mọi dịch vụ nội bộ khác có chứng chỉ để
// gọi, do cùng Internal CA cấp, đều bị từ chối ngay ở bắt tay mTLS.
func TestOnlyAPIGatewayMayCall(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	for _, caller := range []string{mtls.AgentGateway, mtls.DetectionEngine, mtls.EventSearch, mtls.AlertManagement, mtls.IntegrationService} {
		_, err := l.client(t, caller).ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: actor(auth.RoleAdministrator)})
		require.Equal(t, codes.Unavailable, status.Code(err), "%s phải bị từ chối", caller)
	}
}

// TestListPackagesUnavailableWhenAStoreCannotBeRead: database hoặc thư mục kho hỏng thì trả
// UNAVAILABLE để trang nói tạm thời không dùng được, và thông điệp không lộ chi tiết.
func TestListPackagesUnavailableWhenAStoreCannotBeRead(t *testing.T) {
	t.Parallel()
	for name, breakStore := range map[string]func(l *lab) error{
		"PostgreSQL":  func(l *lab) error { return l.runtime.Close() },
		"thư mục kho": func(l *lab) error { return l.files.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			client := l.client(t, mtls.APIGateway)
			require.NoError(t, breakStore(l)) // Mọi lượt đọc từ đây lỗi.
			_, err := client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: actor(auth.RoleReadOnly)})
			require.Equal(t, codes.Unavailable, status.Code(err))
			require.Equal(t, "chưa đọc được kho gói", status.Convert(err).Message())
		})
	}
}
