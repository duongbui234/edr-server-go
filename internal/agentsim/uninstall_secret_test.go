package agentsim

import (
	"bytes"
	"io/fs"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// secretOf dựng một bí mật 32 byte dễ nhận ra, chỉ dùng trong bài thử.
func secretOf(fill byte) []byte {
	return bytes.Repeat([]byte{fill}, uplinkcontract.UninstallSecretBytes)
}

// openTempState mở một tệp trạng thái trống, tự đóng khi bài thử xong.
func openTempState(t *testing.T) *State {
	t.Helper()
	st, err := OpenState(t.Context(), tempState(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })
	skipSync(t, st)
	return st
}

// installAs ghi vào st một bản cài đã đăng ký tên agentID, thay bản đang có. Khoá và chứng chỉ chỉ là byte giả: các bài
// dùng hàm này không mở phiên.
func installAs(t *testing.T, st *State, agentID string) {
	t.Helper()
	_, err := st.db.ExecContext(t.Context(), `
		INSERT INTO identity (id, install_id, machine_guid, private_key, agent_id, certificate, enrolled_at)
		VALUES (1, ?, ?, x'01', ?, x'02', '2026-12-26T00:00:00Z')
		ON CONFLICT (id) DO UPDATE SET install_id = excluded.install_id, private_key = excluded.private_key, agent_id = excluded.agent_id,
		  certificate = excluded.certificate, ended_at = NULL, ended_reason = 0`,
		uuid.NewString(), uuid.NewString(), agentID)
	require.NoError(t, err)
}

// secretVersions đọc các phiên bản bí mật đang giữ của agentID, tăng dần.
func secretVersions(t *testing.T, st *State, agentID string) []int64 {
	t.Helper()
	rows, err := st.db.QueryContext(t.Context(), `SELECT version FROM uninstall_secret WHERE agent_id = ? ORDER BY version`, agentID)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var out []int64
	for rows.Next() {
		var v int64
		require.NoError(t, rows.Scan(&v))
		out = append(out, v)
	}
	require.NoError(t, rows.Err())
	return out
}

// downTo đưa tệp trạng thái ở path về lược đồ version, chạy change trên lược đồ đó rồi đóng tệp, như tệp do Agent bản cũ
// để lại.
func downTo(t *testing.T, path string, version int64, change func(*State)) {
	t.Helper()
	st, err := OpenState(t.Context(), path)
	require.NoError(t, err)
	migrations, err := fs.Sub(migrationFiles, "migrations")
	require.NoError(t, err)
	p, err := goose.NewProvider(goose.DialectSQLite3, st.db, migrations)
	require.NoError(t, err)
	_, err = p.DownTo(t.Context(), version)
	require.NoError(t, err)
	change(st)
	require.NoError(t, st.Close())
}

// Nâng Agent từ Đợt 3: bí mật đã lưu sang bảng mới nguyên vẹn và gắn đúng bản cài, nên mã lấy trước khi nâng vẫn gỡ được
// Máy. Bản cài đã bị thu hồi từ trước thì mất khoá, chứng chỉ và hàng đợi, còn bí mật.
func TestUpgradeKeepsStoredUninstallSecret(t *testing.T) {
	const agentID = "3f2b8c1e-5d47-4a90-9c1b-7e6a2d4f8b05"
	for _, tt := range []struct {
		name    string
		revoked any // Giá trị cột revoked_at của bản cũ.
	}{
		{name: "đang hoạt động", revoked: nil},
		{name: "đã bị thu hồi", revoked: "2026-12-20T08:00:00Z"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "agent.db")
			downTo(t, path, 11, func(st *State) {
				_, err := st.db.ExecContext(t.Context(), `
					INSERT INTO identity (id, install_id, machine_guid, private_key, agent_id, certificate, enrolled_at, revoked_at, uninstall_secret_version, uninstall_secret)
					VALUES (1, 'cài', 'máy', x'01', ?, x'02', '2026-12-01T00:00:00Z', ?, 7, ?)`, agentID, tt.revoked, secretOf(9))
				require.NoError(t, err)
				enqueueRecords(t, st, 2)
			})

			st, err := OpenState(t.Context(), path)
			require.NoError(t, err)
			t.Cleanup(func() { _ = st.Close() })
			var secret []byte
			require.NoError(t, st.db.QueryRowContext(t.Context(), `SELECT secret FROM uninstall_secret WHERE agent_id = ? AND version = 7`, agentID).Scan(&secret))
			require.Equal(t, secretOf(9), secret)
			got, found, err := st.loadIdentity(t.Context(), currentInstall)
			require.NoError(t, err)
			require.True(t, found)
			require.Equal(t, agentID, got.agentID)
			queued, err := st.QueuedRecords(t.Context(), uplinkv1.Stream_STREAM_TELEMETRY)
			require.NoError(t, err)
			if tt.revoked == nil {
				require.Equal(t, []byte{1}, got.privateKey)
				require.Equal(t, int64(2), queued)
				require.Zero(t, got.ended)
				return
			}
			require.Nil(t, got.privateKey)
			require.Nil(t, got.certificate)
			require.Zero(t, queued)
			require.Equal(t, uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED, got.ended)
		})
	}
}

// Quy tắc xoá duy nhất của mục 6.1: chỉ bỏ số nhỏ hơn phiên bản server đang dùng, và chỉ khi đang giữ chính nó. Trần 4
// bỏ số nhỏ nhất, trừ cái server đang dùng và cái vừa nhận.
func TestDroppedSecrets(t *testing.T) {
	for _, tt := range []struct {
		name     string
		held     []int64
		current  int64 // Phiên bản server nói đang dùng; 0 là không nói.
		offered  int64 // Phiên bản vừa lưu; 0 khi chỉ nghe trạng thái.
		wantDrop []int64
	}{
		{name: "gateway cũ không nói đang dùng gì", held: []int64{1, 2}, current: 0, offered: 2},
		{name: "vừa nhận cái mới, server còn dùng cái cũ", held: []int64{1, 2}, current: 1, offered: 2},
		{name: "server đã dùng cái mới", held: []int64{1, 2}, current: 2, wantDrop: []int64{1}},
		{name: "server dùng cái Agent không giữ", held: []int64{1, 2}, current: 3},
		{name: "mất ACKNOWLEDGED rồi cấp lại lần nữa", held: []int64{1, 2, 3}, current: 2, offered: 3, wantDrop: []int64{1}},
		{name: "quá trần thì bỏ số nhỏ nhất", held: []int64{1, 2, 3, 4, 5}, current: 9, offered: 5, wantDrop: []int64{1}},
		{name: "quá trần mà số nhỏ nhất đang được dùng", held: []int64{1, 2, 3, 4, 5}, current: 1, offered: 5, wantDrop: []int64{2}},
		{name: "quá trần mà số nhỏ nhất vừa nhận", held: []int64{1, 2, 3, 4, 5}, current: 9, offered: 1, wantDrop: []int64{2}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.wantDrop, droppedSecrets(tt.held, tt.current, tt.offered))
		})
	}
}

// Lưu bí mật mới không đụng cái cũ; nhận lại đúng cái đang có là thành công; cùng số mà khác giá trị thì từ chối và giữ
// nguyên. Đĩa giữ đúng thứ hàm quy tắc nói, qua nhiều bước ngẫu nhiên.
func TestStateKeepsSecretsByTheRule(t *testing.T) {
	st := openTempState(t)
	agentID := uuid.NewString()
	installAs(t, st, agentID)
	require.NoError(t, st.saveSecret(t.Context(), agentID, 1, 0, secretOf(1)))
	require.NoError(t, st.saveSecret(t.Context(), agentID, 1, 0, secretOf(1)), "nhận lại đúng bản")
	require.ErrorIs(t, st.saveSecret(t.Context(), agentID, 1, 0, secretOf(2)), errSecretChanged)
	require.NoError(t, st.saveSecret(t.Context(), agentID, 2, 1, secretOf(2)))
	require.Equal(t, []int64{1, 2}, secretVersions(t, st, agentID))
	held, err := st.useSecret(t.Context(), agentID, 5)
	require.NoError(t, err)
	require.False(t, held, "server dùng bí mật Agent không giữ")
	held, err = st.useSecret(t.Context(), agentID, 2)
	require.NoError(t, err)
	require.True(t, held)
	require.Equal(t, []int64{2}, secretVersions(t, st, agentID))

	random := rand.New(rand.NewPCG(9, 7)) // #nosec G404 -- hạt giống cố định để lần nào cũng chạy như nhau.
	want := []int64{2}
	for range 200 {
		current, offered := int64(random.IntN(8)), int64(0)
		if random.IntN(2) == 0 {
			offered = 1 + int64(random.IntN(7))
			require.NoError(t, st.saveSecret(t.Context(), agentID, offered, current, secretOf(byte(offered))))
			if !slices.Contains(want, offered) {
				want = append(want, offered)
				slices.Sort(want)
			}
		} else {
			_, err := st.useSecret(t.Context(), agentID, current)
			require.NoError(t, err)
		}
		drop := droppedSecrets(want, current, offered)
		want = slices.DeleteFunc(want, func(v int64) bool { return slices.Contains(drop, v) })
		require.Equal(t, want, secretVersions(t, st, agentID))
	}
}

// Bí mật của bản cài cũ ở lại tới khi bản cài mới lưu xong bí mật của nó (mục 3.4). Tin tới trễ của phiên cũ không được
// ghi vào Máy đã sang bản cài khác.
func TestOldInstallSecretStaysUntilNewOneIsStored(t *testing.T) {
	st := openTempState(t)
	old, next := uuid.NewString(), uuid.NewString()
	installAs(t, st, old)
	require.NoError(t, st.saveSecret(t.Context(), old, 3, 0, secretOf(3)))
	installAs(t, st, next)
	require.Equal(t, []int64{3}, secretVersions(t, st, old))

	require.ErrorIs(t, st.saveSecret(t.Context(), old, 4, 3, secretOf(4)), errOtherInstall)
	_, err := st.useSecret(t.Context(), old, 3)
	require.ErrorIs(t, err, errOtherInstall)
	require.Equal(t, []int64{3}, secretVersions(t, st, old))

	require.NoError(t, st.saveSecret(t.Context(), next, 1, 0, secretOf(1)))
	require.Empty(t, secretVersions(t, st, old))
	require.Equal(t, []int64{1}, secretVersions(t, st, next))
}
