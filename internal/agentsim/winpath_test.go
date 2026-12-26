package agentsim

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// "Kế toán" viết hai cách: dạng dựng sẵn (NFC) và dạng tổ hợp (NFD), nhìn giống hệt nhau.
const (
	ketoanNFC = "K\u1ebf to\u00e1n"
	ketoanNFD = "Ke\u0302\u0301 toa\u0301n"
)

// So đường dẫn theo LLD 9.4 mục 3.1: không phân biệt hoa thường, thư mục gồm mọi tầng bên dưới, và hai
// cách viết Unicode của cùng một tên là một.
func TestPolicyPathMatch(t *testing.T) {
	for _, tt := range []struct {
		name         string
		entry, real  string // Mục trong policy và tên thật của tệp.
		file, folder bool   // Khớp khi mục là tệp, và khi mục là thư mục.
	}{
		{"đúng tệp", `C:\KeToan\bin\a.dll`, `C:\KeToan\bin\a.dll`, true, false},
		{"khác hoa thường", `c:\KETOAN\Bin\A.DLL`, `C:\KeToan\bin\a.dll`, true, false},
		{"chữ có dấu khác hoa thường", `C:\KẾ TOÁN\ĐƠN.EXE`, `C:\kế toán\đơn.exe`, true, false},
		{"dựng sẵn và tổ hợp", `C:\` + ketoanNFC + `\a.exe`, `C:\` + ketoanNFD + `\a.exe`, true, false},
		{"tổ hợp trong policy", `C:\` + ketoanNFD, `C:\` + ketoanNFC + `\a.exe`, false, true},
		{"con trực tiếp", `D:\SaoLuu`, `D:\SaoLuu\a.bak`, false, true},
		{"nhiều tầng", `D:\SaoLuu`, `D:\saoluu\2026\12\a.bak`, false, true},
		{"tên chỉ giống phần đầu", `D:\SaoLuu`, `D:\SaoLuu2\a.bak`, false, false},
		{"ổ đĩa khác", `D:\SaoLuu`, `E:\SaoLuu\a.bak`, false, false},
		{"chữ i không chấm của Thổ Nhĩ Kỳ không phải i", `C:\ı.exe`, `C:\i.exe`, false, false},
		{"byte hỏng khác nhau là hai tên", "C:\\\xff.exe", "C:\\\xfe.exe", false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.file, sameFile(tt.entry, tt.real))
			require.Equal(t, tt.folder, inFolder(tt.entry, tt.real))
		})
	}
}

// Đường dẫn nhận từ policy và từ dòng lệnh phải tuyệt đối và đã gọn, nếu không nó nằm đó mà không khớp gì.
func TestCleanDiskPath(t *testing.T) {
	for given, want := range map[string]string{
		`c:\KeToan\a.dll`: `C:\KeToan\a.dll`,
		`C:/KeToan/`:      `C:\KeToan`,
	} {
		got, err := cleanDiskPath(given)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	for _, wrong := range []string{"", "a.dll", `C:`, `C:\`, `\\may\chung`, `C:a.dll`, `C:\a\\b`, `C:\a\..\b`, `C:\.`, `1:\a`} {
		_, err := cleanDiskPath(wrong)
		require.Error(t, err, wrong)
	}
}
