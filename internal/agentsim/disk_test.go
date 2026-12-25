package agentsim

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// openTestState mở một tệp trạng thái mới, tự đóng khi xong.
func openTestState(t *testing.T) *State {
	t.Helper()
	st, err := OpenState(t.Context(), tempState(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })
	skipSync(t, st)
	return st
}

// putFile đặt một tệp lên đĩa giả của st.
func putFile(t *testing.T, st *State, path, content string) {
	t.Helper()
	_, err := st.PutFile(t.Context(), DiskFile{Path: path, Content: []byte(content)})
	require.NoError(t, err)
}

// diskPaths trả đường dẫn mọi thứ trên đĩa giả, thư mục và liên kết có thêm loại ở sau.
func diskPaths(t *testing.T, st *State) []string {
	t.Helper()
	entries, err := st.Disk(t.Context())
	require.NoError(t, err)
	var out []string
	for _, e := range entries {
		line := e.Path
		if e.Kind != diskFile {
			line += " " + e.Kind
		}
		out = append(out, line)
	}
	return out
}

// Đĩa giả giữ tệp, chủ sở hữu, quyền qua khởi động lại, và so tên không phân biệt hoa thường như Windows.
func TestDiskSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.db")
	st, err := OpenState(t.Context(), path)
	require.NoError(t, err)
	put, err := st.PutFile(t.Context(), DiskFile{Path: `c:\KeToan\bin\a.dll`, Content: []byte("một"), Owner: `KT05\ketoan01`, ACL: "D:P(A;;FA;;;SY)"})
	require.NoError(t, err)
	require.NoError(t, st.Close())

	st, err = OpenState(t.Context(), path)
	require.NoError(t, err)
	defer func() { _ = st.Close() }()
	entries, err := st.Disk(t.Context())
	require.NoError(t, err)
	require.Len(t, entries, 3, "hai thư mục được tạo kèm")
	require.Equal(t, put, entries[2])
	require.Equal(t, DiskEntry{
		Path: `C:\KeToan\bin\a.dll`, Kind: diskFile, Size: 5, Owner: `KT05\ketoan01`, ACL: "D:P(A;;FA;;;SY)",
		SHA256: hashOf([]byte("một")),
	}, put)

	// Ghi đè bằng tên khác hoa thường vẫn là tệp đó.
	putFile(t, st, `C:\KETOAN\BIN\A.DLL`, "hai")
	require.Equal(t, []string{`C:\KeToan folder`, `C:\KeToan\bin folder`, `C:\KeToan\bin\a.dll`}, diskPaths(t, st))
}

// Liên kết đưa người đọc tới tệp thật ở chỗ khác, và tên thật là tên ở chỗ đó.
func TestDiskLinks(t *testing.T) {
	st := openTestState(t)
	putFile(t, st, `E:\Data\sub\a.exe`, "x")
	require.NoError(t, st.LinkFolder(t.Context(), `C:\Data`, `E:\Data`))
	require.NoError(t, st.LinkFolder(t.Context(), `C:\Tat\b`, `C:\Data\sub`))

	node, err := resolvePath(t.Context(), st.db, `c:\tat\B\A.exe`)
	require.NoError(t, err)
	require.Equal(t, `E:\Data\sub\a.exe`, node.path, "đi qua hai liên kết")
	putFile(t, st, `C:\Data\moi\b.exe`, "y")
	require.Contains(t, diskPaths(t, st), `E:\Data\moi\b.exe`, "ghi qua liên kết thì tệp nằm ở đích")

	_, err = resolvePath(t.Context(), st.db, `C:\Data\khong-co`)
	require.ErrorIs(t, err, errFileNotFound)
	_, err = resolvePath(t.Context(), st.db, `E:\Data\sub\a.exe\b`)
	require.ErrorIs(t, err, errFileNotFound, "tệp không phải thư mục")
	require.NoError(t, st.LinkFolder(t.Context(), `C:\Vong`, `C:\Vong\x`))
	_, err = resolvePath(t.Context(), st.db, `C:\Vong\a`)
	require.ErrorContains(t, err, "liên kết")
}

// Đổi thư mục thành liên kết hay xoá nó thì mọi thứ bên trong mất theo, không đụng thư mục có tên gần giống.
func TestDiskReplaceAndRemove(t *testing.T) {
	st := openTestState(t)
	putFile(t, st, `C:\bin\a.dll`, "x")
	putFile(t, st, `C:\bin2\a.dll`, "x")
	require.NoError(t, st.LinkFolder(t.Context(), `C:\bin`, `C:\Windows\System32`))
	require.Equal(t, []string{`C:\bin link`, `C:\bin2 folder`, `C:\bin2\a.dll`}, diskPaths(t, st))
	require.NoError(t, st.RemovePath(t.Context(), `C:\BIN2`))
	require.Equal(t, []string{`C:\bin link`}, diskPaths(t, st))
	require.ErrorIs(t, st.RemovePath(t.Context(), `C:\bin2`), errFileNotFound)

	_, err := st.PutFile(t.Context(), DiskFile{Path: "a.dll"})
	require.Error(t, err)
	putFile(t, st, `C:\tep`, "x")
	_, err = st.PutFile(t.Context(), DiskFile{Path: `C:\tep\con`})
	require.Error(t, err, "không tạo được thư mục trùng tên một tệp")
}
