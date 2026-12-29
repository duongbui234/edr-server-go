package store

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// releasedAt là giờ phát hành của gói thử, khác hẳn giờ chạy test.
var releasedAt = time.Date(2026, 1, 11, 2, 0, 0, 0, time.UTC)

// openTemp mở một kho trên thư mục tạm. Trả cả đường dẫn thật để test xem bằng os.
func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	files, err := Open(dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = files.Close() })
	return files, dir
}

// describe tính cỡ và mã băm của từng nội dung, như bên phát hành làm khi đóng gói. contents
// xen kẽ tên và nội dung.
func describe(t *testing.T, contents ...string) []packagecontract.File {
	t.Helper()
	var out []packagecontract.File
	for i := 0; i < len(contents); i += 2 {
		file, err := packagecontract.NewFile(contents[i], strings.NewReader(contents[i+1]))
		require.NoError(t, err)
		out = append(out, file)
	}
	return out
}

// TestWriteSplitsPartsIntoFiles: nội dung gói cắt ở bất kỳ chỗ nào, kể cả giữa một tệp hay
// một phần trùm nhiều tệp, vẫn ra đúng từng tệp. Gửi lại một phần không đổi gì.
func TestWriteSplitsPartsIntoFiles(t *testing.T) {
	names := describe(t, "a.bin", "0123", "b.bin", "4", "c.bin", "56789")
	const content = "0123456789"
	for size := 1; size <= len(content); size++ {
		files, root := openTemp(t)
		dir := Staging(uuid.New())
		require.NoError(t, files.Create(dir, []byte("phần đầu"), names))
		for offset := 0; offset < len(content); offset += size {
			part := []byte(content[offset:min(offset+size, len(content))])
			require.NoError(t, files.Write(dir, names, int64(offset), part))
			require.NoError(t, files.Write(dir, names, int64(offset), part), "gửi lại cùng phần")
		}
		require.NoError(t, files.Check(t.Context(), dir, names), "phần %d byte", size)
		got, err := os.ReadFile(filepath.Join(root, string(dir), "c.bin"))
		require.NoError(t, err)
		require.Equal(t, "56789", string(got))
	}
}

// TestWriteReportsLostStaging: chỗ nhận đã mất (volume bị gỡ) thì lỗi nhận ra được, và không
// tự tạo lại một thư mục thiếu phần đã gửi trước đó.
func TestWriteReportsLostStaging(t *testing.T) {
	files, root := openTemp(t)
	names := describe(t, "a.bin", "0123")
	dir := Staging(uuid.New())
	err := files.Write(dir, names, 0, []byte("0123"))
	require.ErrorIs(t, err, fs.ErrNotExist)
	require.False(t, IsFull(err))
	left, err := os.ReadDir(root)
	require.NoError(t, err)
	require.Empty(t, left)
}

// TestCheckNamesTheBadFile: tệp sai nội dung, sai cỡ hay mất đều được nêu tên. Sai nội dung
// là gói sai; mất tệp là lỗi kho, để bên gọi thử lại.
func TestCheckNamesTheBadFile(t *testing.T) {
	files, root := openTemp(t)
	names := describe(t, "a.bin", "0123", "b.bin", "4567")
	dir := Staging(uuid.New())
	require.NoError(t, files.Create(dir, []byte("x"), names))
	require.NoError(t, files.Write(dir, names, 0, []byte("01234567")))
	bad := filepath.Join(root, string(dir), "b.bin")

	require.NoError(t, os.WriteFile(bad, []byte("4568"), 0o600))
	var rejected *packagecontract.RejectError
	require.ErrorAs(t, files.Check(t.Context(), dir, names), &rejected)
	require.Equal(t, packagecontract.ReasonHashMismatch, rejected.Reason)
	require.Equal(t, "b.bin", rejected.Detail)

	require.NoError(t, os.Remove(bad))
	var broken *Error
	err := files.Check(t.Context(), dir, names)
	require.ErrorAs(t, err, &broken)
	require.Equal(t, "b.bin", broken.File)
	require.ErrorIs(t, err, fs.ErrNotExist)

	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, files.Check(stopped, dir, names[:1]), context.Canceled, "dịch vụ dừng không phải là đĩa hỏng")
}

// TestSealAndMovePublishesTheWholeDirectory: gói tới chỗ Agent tải với đủ quyền đọc và giờ
// sửa bằng giờ phát hành, còn chỗ nhận thì hết. Đích đang có gì thì không đè lên.
func TestSealAndMovePublishesTheWholeDirectory(t *testing.T) {
	files, root := openTemp(t)
	names := describe(t, "rules.json", "{}")
	target := PackageDir(packagecontract.KindRules, "windows-co-ban", "1.0.0")
	require.Equal(t, Dir("rules/windows-co-ban/1.0.0"), target)
	require.Equal(t, Dir("agent/1.0.0"), PackageDir(packagecontract.KindAgent, "", "1.0.0"))
	first, second := Staging(uuid.New()), Staging(uuid.New())
	for _, dir := range []Dir{first, second} {
		require.NoError(t, files.Create(dir, []byte("x"), names))
		require.NoError(t, files.Write(dir, names, 0, []byte("{}")))
		require.NoError(t, files.Seal(dir, names, releasedAt))
	}
	require.NoError(t, files.Move(first, target))
	for _, name := range []string{"rules.json", packagecontract.ManifestFileName} {
		info, err := os.Stat(filepath.Join(root, string(target), name))
		require.NoError(t, err)
		require.True(t, info.ModTime().Equal(releasedAt), name)
		require.Equal(t, fs.FileMode(0o644), info.Mode().Perm(), name)
	}
	info, err := os.Stat(filepath.Join(root, string(target)))
	require.NoError(t, err)
	require.Equal(t, fs.FileMode(0o755), info.Mode().Perm())
	exists, err := files.Exists(first)
	require.NoError(t, err)
	require.False(t, exists)

	require.ErrorIs(t, files.Move(second, target), fs.ErrExist)
	exists, err = files.Exists(second)
	require.NoError(t, err)
	require.True(t, exists, "không đổi được chỗ thì gói vẫn ở chỗ cũ")
}

// TestReplaceManifestKeepsReadersOnTheOldFile: Agent đang đọc package.manifest cũ vẫn đọc
// hết bản cũ; người mở sau thấy bản mới, và không còn tệp tạm nào.
func TestReplaceManifestKeepsReadersOnTheOldFile(t *testing.T) {
	files, root := openTemp(t)
	dir := Dir("agent/1.0.0")
	require.NoError(t, files.Create(dir, bytes.Repeat([]byte("cũ"), 10), nil))
	reader, err := os.Open(filepath.Join(root, string(dir), packagecontract.ManifestFileName))
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })

	require.NoError(t, files.ReplaceManifest(dir, []byte("mới"), releasedAt))
	old := make([]byte, 64)
	n, err := reader.Read(old)
	require.NoError(t, err)
	require.Equal(t, strings.Repeat("cũ", 10), string(old[:n]))
	entries, err := os.ReadDir(filepath.Join(root, string(dir)))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	info, err := entries[0].Info()
	require.NoError(t, err)
	require.True(t, info.ModTime().Equal(releasedAt))
	require.EqualValues(t, len("mới"), info.Size())
}

// TestHeaderSeparatesMissingFromBroken: thiếu tệp và tệp hỏng là hai lỗi khác nhau, vì một
// bên đáng thử lại còn một bên thì không.
func TestHeaderSeparatesMissingFromBroken(t *testing.T) {
	files, _ := openTemp(t)
	dir := Staging(uuid.New())
	_, err := files.Header(dir)
	require.ErrorIs(t, err, fs.ErrNotExist)
	require.NoError(t, files.Create(dir, []byte("không phải gói"), nil))
	_, err = files.Header(dir)
	var rejected *packagecontract.RejectError
	require.ErrorAs(t, err, &rejected)
	require.Equal(t, packagecontract.ReasonFormat, rejected.Reason)
}

// TestMoveFileTakesOnlyTheBrokenFile: chỉ tệp hỏng rời gói; gọi lại khi tệp đã đi thì không
// lỗi, vì dịch vụ có thể chết giữa lúc dời và lúc ghi database.
func TestMoveFileTakesOnlyTheBrokenFile(t *testing.T) {
	files, root := openTemp(t)
	dir, trash := Dir("agent/1.0.0"), Trash(uuid.New())
	require.NoError(t, files.Create(dir, []byte("x"), describe(t, "a.bin", "0", "b.bin", "1")))
	require.NoError(t, files.MoveFile(dir, "a.bin", trash))
	require.NoError(t, files.MoveFile(dir, "a.bin", trash))
	require.NoFileExists(t, filepath.Join(root, string(dir), "a.bin"))
	require.FileExists(t, filepath.Join(root, string(dir), "b.bin"))
	require.NoError(t, files.Remove(trash))
	require.NoDirExists(t, filepath.Join(root, string(trash)))
}
