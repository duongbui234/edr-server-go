package store

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// TestPublishedListsEveryVersionDirectory: gói luật nằm sâu hơn hai loại kia một cấp; thư mục
// lạ và tệp lạ ở chỗ của gói cũng phải có trong danh sách, vì chúng chiếm chỗ. Thư mục riêng của
// dịch vụ và loại gói không biết thì không.
func TestPublishedListsEveryVersionDirectory(t *testing.T) {
	files, root := openTemp(t)
	empty, err := files.Published()
	require.NoError(t, err)
	require.Empty(t, empty, "kho vừa tạo chưa có thư mục nào")
	for _, dir := range []string{"agent/1.0.0", "agent/.an", "content/la", "rules/windows-co-ban/1.0.0", "rules/windows-co-ban/1.1.0", "rules/linux/1.0.0", "khac/1.0.0", ".locked/x"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, dir), 0o700))
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "agent/ghi-chu"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "rules/ghi-chu"), nil, 0o600)) // Không phải thư mục nên không có phiên bản nào.
	got, err := files.Published()
	require.NoError(t, err)
	require.ElementsMatch(t, []Dir{"agent/1.0.0", "agent/.an", "agent/ghi-chu", "content/la", "rules/windows-co-ban/1.0.0", "rules/windows-co-ban/1.1.0", "rules/linux/1.0.0"}, got)
	shelved, err := files.Shelved()
	require.NoError(t, err)
	require.Equal(t, []Dir{".locked/x"}, shelved)
}

// TestPublishedKeepsGoingPastAnUnreadableDirectory: một chỗ không vào được không che các gói
// khác, nhưng phải được báo.
func TestPublishedKeepsGoingPastAnUnreadableDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root đọc được mọi thư mục")
	}
	files, root := openTemp(t)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "content/1.0.0"), 0o700))
	closed := filepath.Join(root, "agent")
	require.NoError(t, os.Mkdir(closed, 0))
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) }) // #nosec G302 -- trả quyền để TempDir dọn được
	got, err := files.Published()
	require.ErrorIs(t, err, fs.ErrPermission)
	require.Equal(t, []Dir{"content/1.0.0"}, got)
}

// TestDirKnowsItsOwner: chỉ tên đúng dạng UUID chuẩn mới là thư mục do dịch vụ đặt; đường dẫn
// có một tên ẩn thì Agent Gateway không phục vụ.
func TestDirKnowsItsOwner(t *testing.T) {
	id := uuid.New()
	got, ours := Trash(id).ID()
	require.True(t, ours)
	require.Equal(t, id, got)
	for _, dir := range []Dir{".trash/ghi-chu", ".trash/{" + Dir(id.String()) + "}", "agent/1.0.0"} {
		_, ours := dir.ID()
		require.False(t, ours, dir)
	}
	require.True(t, Locked(id).Hidden())
	require.True(t, Dir("agent/.an").Hidden())
	require.False(t, Dir("agent/1.0.0").Hidden())
}

// TestIncompleteNamesTheFirstMissingFile: thiếu tệp, sai cỡ, hay một liên kết mềm đứng thay tệp
// đều là chưa đủ; đúng cỡ mà sai nội dung thì không thấy ở đây.
func TestIncompleteNamesTheFirstMissingFile(t *testing.T) {
	names := describe(t, "a.bin", "0123", "b.bin", "4567")
	tests := []struct {
		name string                       // Tên ca.
		edit func(t *testing.T, b string) // Sửa tệp b.bin ở đường dẫn b.
		want string                       // Tệp phải được nêu; rỗng là đủ.
	}{
		{name: "đủ", edit: func(*testing.T, string) {}},
		{name: "sai nội dung mà đúng cỡ", edit: func(t *testing.T, b string) { require.NoError(t, os.WriteFile(b, []byte("xxxx"), 0o600)) }},
		{name: "thiếu", edit: func(t *testing.T, b string) { require.NoError(t, os.Remove(b)) }, want: "b.bin"},
		{name: "mới chép một nửa", edit: func(t *testing.T, b string) { require.NoError(t, os.WriteFile(b, []byte("45"), 0o600)) }, want: "b.bin"},
		{name: "liên kết mềm", edit: func(t *testing.T, b string) {
			require.NoError(t, os.Remove(b))
			require.NoError(t, os.Symlink("a.bin", b))
		}, want: "b.bin"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files, root := openTemp(t)
			dir := Dir("agent/1.0.0")
			require.NoError(t, files.Create(dir, []byte("x"), names))
			require.NoError(t, files.Write(dir, names, 0, []byte("01234567")))
			tt.edit(t, filepath.Join(root, string(dir), "b.bin"))
			got, err := files.Incomplete(dir, names)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
	files, _ := openTemp(t)
	got, err := files.Incomplete("agent/1.0.0", names)
	require.NoError(t, err, "không có thư mục cũng chỉ là thiếu tệp")
	require.Equal(t, "a.bin", got)
}

// TestStampChangesWithTheContent: ghi lại một tệp thì dấu đổi, kể cả khi cỡ và giờ sửa được đặt
// như cũ; chỉ đọc thì dấu giữ nguyên, để thư mục hỏng không bị băm lại mỗi phút.
func TestStampChangesWithTheContent(t *testing.T) {
	files, root := openTemp(t)
	names := describe(t, "a.bin", "0123")
	dir := Dir("agent/1.0.0")
	require.NoError(t, files.Create(dir, []byte("x"), names))
	require.NoError(t, files.Write(dir, names, 0, []byte("0123")))
	require.NoError(t, files.Seal(dir, names, releasedAt))
	before, err := files.Stamp(dir)
	require.NoError(t, err)
	require.NoError(t, files.Check(t.Context(), dir, names))
	again, err := files.Stamp(dir)
	require.NoError(t, err)
	require.Equal(t, before, again)

	path := filepath.Join(root, string(dir), "a.bin")
	require.NoError(t, os.Remove(path)) // Tệp mới có inode khác, nên không phụ thuộc độ mịn của đồng hồ.
	require.NoError(t, os.WriteFile(filepath.Join(root, "giu-inode"), nil, 0o600))
	require.NoError(t, os.WriteFile(path, []byte("0124"), 0o600))
	require.NoError(t, os.Chtimes(path, releasedAt, releasedAt))
	after, err := files.Stamp(dir)
	require.NoError(t, err)
	require.NotEqual(t, before, after)
	_, err = files.Stamp("agent/2.0.0")
	require.True(t, IsAbsent(err))
}

// TestEvictMovesEvenAnUnreadableDirectory: thư mục của chính dịch vụ mà mất quyền vẫn dời được
// sang chỗ khác. Thư mục của user khác được thử trong container, ở test/integration.
func TestEvictMovesEvenAnUnreadableDirectory(t *testing.T) {
	files, root := openTemp(t)
	target := PackageDir(packagecontract.KindAgent, "", "1.0.0")
	require.NoError(t, files.Create(target, []byte("x"), nil))
	require.NoError(t, os.Chmod(filepath.Join(root, string(target)), 0))
	to := Locked(uuid.New())
	moved, err := files.Evict(target, to)
	require.NoError(t, err)
	require.Equal(t, to, moved)
	require.NoDirExists(t, filepath.Join(root, string(target)))
	require.FileExists(t, filepath.Join(root, string(to), packagecontract.ManifestFileName))
	_, err = files.Evict(target, Locked(uuid.New()))
	require.ErrorIs(t, err, fs.ErrNotExist)
}
