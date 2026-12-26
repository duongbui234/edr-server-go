package agentmanagement

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Hai mã băm dùng trong các ca: một mã bất kỳ, và mã của tệp rỗng.
const (
	someHash  = "5e884898da28047151d0e56f8dc6292773603d0d6aabbd62a11ef721d1542d88"
	emptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

// Từng bước của bảng ở LLD 9.4 mục 3.1: ca sai ra đúng mã lý do của bước đó chứ không chỉ "sai", và ca hợp lệ
// sát ranh giới ra đúng giá trị đã chuẩn hoá.
func TestNormalizeEntryFollowsTheRuleTable(t *testing.T) {
	const (
		folder = contract.PolicyEntryFolder
		file   = contract.PolicyEntryFile
		hash   = contract.PolicyEntrySHA256
		scan   = contract.PolicySectionScanExclusions
		block  = contract.PolicySectionAppBlocks
	)
	long := func(bytes int) string { return `C:\` + strings.Repeat("a", bytes-3) }
	for _, tc := range []struct {
		name          string
		section, kind string
		value, note   string
		want          string // Giá trị đã chuẩn hoá; rỗng khi reason có.
		reason        string
	}{
		// Bước 0.
		{"loại rỗng", scan, "", `C:\a`, "x", "", contract.EntryBadKind},
		{"loại lạ", scan, "extension", `C:\a`, "x", "", contract.EntryBadKind},
		{"loại viết hoa", scan, "Folder", `C:\a`, "x", "", contract.EntryBadKind},
		{"chặn cả thư mục", block, folder, `C:\a`, "x", "", contract.EntryBadKind},
		{"loại sai xét trước giá trị sai", block, folder, `*`, "", "", contract.EntryBadKind},
		{"loại trừ cả thư mục", scan, folder, `D:\SaoLuu`, "x", `D:\SaoLuu`, ""},
		// Bước 1.
		{"khoảng trắng hai đầu", scan, file, " \t D:\\a b.txt\n", "x", `D:\a b.txt`, ""},
		{"gạch xuôi", scan, folder, `d:/Sao Luu/2026`, "x", `D:\Sao Luu\2026`, ""},
		{"chỉ viết hoa chữ ổ đĩa", scan, folder, `d:\saoluu`, "x", `D:\saoluu`, ""},
		// Bước 2.
		{"đường dẫn mạng", scan, folder, `\\may\chung`, "x", "", contract.EntryNetworkPath},
		{"đường dẫn mạng viết gạch xuôi", scan, folder, `//may/chung`, "x", "", contract.EntryNetworkPath},
		{"đường dẫn thiết bị", scan, file, `\\?\C:\a`, "x", "", contract.EntryNetworkPath},
		{"đường dẫn thiết bị kiểu chấm", scan, file, `\\.\C:\a`, "x", "", contract.EntryNetworkPath},
		// Bước 3.
		{"cả ổ đĩa", scan, folder, `C:\`, "x", "", contract.EntryDriveRoot},
		{"cả ổ đĩa, không gạch", scan, folder, `c:`, "x", "", contract.EntryDriveRoot},
		{"cả ổ đĩa, nhiều gạch", scan, folder, `C:\\//`, "x", "", contract.EntryDriveRoot},
		{"thư mục một chữ dưới ổ đĩa", scan, folder, `C:\\a\\\b\\`, "x", `C:\a\b`, ""},
		// Bước 4.
		{"chỉ tên tệp", block, file, `psexec.exe`, "x", "", contract.EntryNotAbsolute},
		{"đường dẫn tương đối", scan, folder, `SaoLuu\2026`, "x", "", contract.EntryNotAbsolute},
		{"tương đối trên một ổ đĩa", scan, folder, `C:SaoLuu`, "x", "", contract.EntryNotAbsolute},
		{"thiếu ổ đĩa", scan, folder, `\Windows`, "x", "", contract.EntryNotAbsolute},
		{"một gạch xuôi", scan, folder, `/`, "x", "", contract.EntryNotAbsolute},
		{"rỗng", scan, folder, ` `, "x", "", contract.EntryNotAbsolute},
		{"chữ ổ đĩa có dấu", scan, folder, `Đ:\a`, "x", "", contract.EntryNotAbsolute},
		{"còn nháy dán từ Windows", scan, folder, `"C:\a"`, "x", "", contract.EntryNotAbsolute},
		{"biến đứng đầu", scan, folder, `%TEMP%\a`, "x", "", contract.EntryNotAbsolute},
		// Bước 5.
		{"đại diện cả ổ đĩa", scan, folder, `C:\*`, "x", "", contract.EntryWildcard},
		{"đại diện một ký tự", scan, file, `C:\a?.txt`, "x", "", contract.EntryWildcard},
		// Bước 6.
		{"nháy ở giữa", scan, file, `C:\a"b`, "x", "", contract.EntryBadCharacter},
		{"nhỏ hơn", scan, file, `C:\a<b`, "x", "", contract.EntryBadCharacter},
		{"lớn hơn", scan, file, `C:\a>b`, "x", "", contract.EntryBadCharacter},
		{"gạch đứng", scan, file, `C:\a|b`, "x", "", contract.EntryBadCharacter},
		{"luồng phụ NTFS", scan, file, `C:\a.txt:ads`, "x", "", contract.EntryBadCharacter},
		{"byte NUL", scan, file, "C:\\a\x00b", "x", "", contract.EntryBadCharacter},
		{"xuống dòng ở giữa", scan, file, "C:\\a\nb", "x", "", contract.EntryBadCharacter},
		{"ký tự điều khiển C1", scan, file, "C:\\a\u0090b", "x", "", contract.EntryBadCharacter},
		{"sai UTF-8", scan, file, "C:\\a\xffb", "x", "", contract.EntryBadCharacter},
		{"ký tự lạ mà Windows cho dùng", scan, file, `C:\a'(b)[c]{d};e,f=g+h&i^j#k@l!m$n.txt`, "x", `C:\a'(b)[c]{d};e,f=g+h&i^j#k@l!m$n.txt`, ""},
		// Bước 7.
		{"thành phần chấm", scan, folder, `C:\a\.\b`, "x", "", contract.EntryBadSegment},
		{"lên thư mục cha", scan, folder, `C:\a\..\b`, "x", "", contract.EntryBadSegment},
		{"kết thúc bằng dấu chấm", scan, folder, `C:\a.\b`, "x", "", contract.EntryBadSegment},
		{"kết thúc bằng dấu cách", scan, folder, `C:\a \b`, "x", "", contract.EntryBadSegment},
		{"dấu cách trước gạch cuối", scan, folder, `C:\a \`, "x", "", contract.EntryBadSegment},
		{"chấm và cách ở đầu, ở giữa", scan, folder, `C:\.git\ a. b`, "x", `C:\.git\ a. b`, ""},
		// Bước 8.
		{"biến ở giữa", scan, folder, `C:\Users\%USERNAME%\a`, "x", "", contract.EntryEnvironmentVariable},
		{"phần trăm trong tên thật", scan, folder, `C:\100%\%`, "x", `C:\100%\%`, ""},
		// Bước 9.
		{"tên ngắn", scan, folder, `C:\PROGRA~1`, "x", "", contract.EntryShortName},
		{"tên ngắn có phần mở rộng", scan, file, `C:\a\TEXTFI~1.TXT`, "x", "", contract.EntryShortName},
		{"tên ngắn nhiều chữ số", scan, file, `C:\a\TEXT~123`, "x", "", contract.EntryShortName},
		{"tên thật trông như tên ngắn", scan, folder, `C:\backup~1`, "x", "", contract.EntryShortName},
		{"dài quá tên ngắn", scan, folder, `C:\backup~12`, "x", `C:\backup~12`, ""},
		{"phần mở rộng quá dài", scan, file, `C:\TEXT~1.json`, "x", `C:\TEXT~1.json`, ""},
		{"sau dấu ngã không phải số", scan, file, `C:\~$thu.doc`, "x", `C:\~$thu.doc`, ""},
		{"sau số còn chữ", scan, file, `C:\a~1b`, "x", `C:\a~1b`, ""},
		// Bước 10.
		{"1.024 byte", scan, folder, long(1024), "x", long(1024), ""},
		{"1.025 byte", scan, folder, long(1025), "x", "", contract.EntryTooLong},
		{"đếm byte chứ không đếm ký tự", scan, folder, `C:\` + strings.Repeat("ế", 341), "x", "", contract.EntryTooLong}, // 3 + 341 × 3 = 1.026.
		{"đếm sau khi chuẩn hoá", scan, folder, "  " + long(1024) + `\\\`, "x", long(1024), ""},
		// Bước 11.
		{"mã băm viết hoa", scan, hash, " " + strings.ToUpper(someHash) + "\n", "x", someHash, ""},
		{"mã băm 63 ký tự", block, hash, someHash[1:], "x", "", contract.EntryBadSHA256},
		{"mã băm 65 ký tự", block, hash, someHash + "0", "x", "", contract.EntryBadSHA256},
		{"mã băm có chữ ngoài hex", block, hash, "g" + someHash[1:], "x", "", contract.EntryBadSHA256},
		{"mã băm rỗng", block, hash, "", "x", "", contract.EntryBadSHA256},
		{"mã của tệp rỗng", scan, hash, strings.ToUpper(emptyHash), "x", "", contract.EntryEmptyFileHash},
		// Bước 12.
		{"thiếu ghi chú", scan, folder, `C:\a`, " \t", "", contract.EntryNoteRequired},
		{"ghi chú 200 ký tự", scan, folder, `C:\a`, strings.Repeat("ế", 200), `C:\a`, ""},
		{"ghi chú 201 ký tự", scan, folder, `C:\a`, strings.Repeat("a", 201), "", contract.EntryNoteTooLong},
		{"ghi chú có xuống dòng", scan, folder, `C:\a`, "a\nb", "", contract.EntryNoteBadCharacter},
		{"giá trị sai xét trước ghi chú sai", scan, folder, `C:\`, "", "", contract.EntryDriveRoot},
		// Bước 14.
		{"chặn tệp khởi động Windows", block, file, `c:/windows/SYSTEM32/LSASS.exe`, "x", "", contract.EntryProtectedFile},
		{"chặn tệp khởi động ở ổ khác", block, file, `D:\Windows\System32\LogonUI.exe`, "x", "", contract.EntryProtectedFile},
		{"cùng tên ở chỗ khác", block, file, `C:\Temp\lsass.exe`, "x", `C:\Temp\lsass.exe`, ""},
		{"thư mục con của System32", block, file, `C:\Windows\System32\a\lsass.exe`, "x", `C:\Windows\System32\a\lsass.exe`, ""},
		{"chương trình Windows khác", block, file, `C:\Windows\System32\cmd.exe`, "x", `C:\Windows\System32\cmd.exe`, ""},
		{"loại trừ tệp khởi động thì được", scan, file, `C:\Windows\System32\lsass.exe`, "x", `C:\Windows\System32\lsass.exe`, ""},
		{"chặn bằng mã băm thì server không biết là tệp nào", block, hash, someHash, "x", someHash, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, bad := listFromProto(tc.section, &am.PolicyListSetting{Entries: []*am.PolicyEntry{{Kind: tc.kind, Value: tc.value, Note: tc.note}}, Locked: true})
			if tc.reason != "" {
				require.Equal(t, []contract.PolicyEntryError{{Section: tc.section, Index: 0, Reason: tc.reason}}, bad)
				return
			}
			require.Empty(t, bad)
			require.Equal(t, listSetting{entries: []policyEntry{{Kind: tc.kind, Value: tc.want, Note: strings.TrimSpace(tc.note)}}, locked: true}, got)
		})
	}
}

// Đủ mười một tệp của LLD 9.4 mục 3.2, không thừa không thiếu.
func TestProtectedFilesAreExactlyTheListedOnes(t *testing.T) {
	for _, name := range []string{"smss", "csrss", "wininit", "winlogon", "services", "lsass", "svchost", "LogonUI", "userinit", "dwm", "fontdrvhost"} {
		_, bad := listFromProto(contract.PolicySectionAppBlocks, protoList(fileEntry(`C:\Windows\System32\`+name+`.exe`)))
		require.Equal(t, contract.EntryProtectedFile, bad[0].Reason, name)
	}
	require.Len(t, protectedFiles, 11)
}

// Bước 13: trùng tính theo NFC và không phân biệt hoa thường, trong cùng một danh sách và cùng loại. Dòng bị chỉ ra
// là dòng đứng sau.
func TestDuplicateEntries(t *testing.T) {
	composed, decomposed := "D:\\K\u1ebf to\u00e1n", "D:\\Ke\u0302\u0301 toa\u0301n" // Cùng chữ "Kế toán", dựng sẵn và tổ hợp.
	require.NotEqual(t, composed, decomposed)
	for _, tc := range []struct {
		name    string
		entries []*am.PolicyEntry
		want    []contract.PolicyEntryError
	}{
		{"khác nhau", []*am.PolicyEntry{folderEntry(`D:\SaoLuu`), folderEntry(`D:\SaoLuu2`)}, nil},
		{"y hệt", []*am.PolicyEntry{folderEntry(`D:\a`), fileEntry(`D:\b`), folderEntry(`D:\a`)}, []contract.PolicyEntryError{{Index: 2, Reason: contract.EntryDuplicate}}},
		{"khác hoa thường", []*am.PolicyEntry{folderEntry(`D:\KẾ TOÁN`), folderEntry(`d:/kế toán/`)}, []contract.PolicyEntryError{{Index: 1, Reason: contract.EntryDuplicate}}},
		{"khác cách dựng dấu", []*am.PolicyEntry{folderEntry(composed), folderEntry(decomposed)}, []contract.PolicyEntryError{{Index: 1, Reason: contract.EntryDuplicate}}},
		{"cùng chỗ, khác loại", []*am.PolicyEntry{folderEntry(`D:\a`), fileEntry(`D:\a`)}, nil},
		{"mã băm khác hoa thường", []*am.PolicyEntry{hashEntry(someHash), hashEntry(strings.ToUpper(someHash))}, []contract.PolicyEntryError{{Index: 1, Reason: contract.EntryDuplicate}}},
		// "ı" không phải chữ hoa thường của "I" với Windows, nên hai thư mục này khác nhau thật.
		{"i không chấm", []*am.PolicyEntry{folderEntry(`D:\ı`), folderEntry(`D:\I`)}, nil},
		{"ba dòng trùng", []*am.PolicyEntry{folderEntry(`D:\a`), folderEntry(`D:\a`), folderEntry(`D:\a`)},
			[]contract.PolicyEntryError{{Index: 1, Reason: contract.EntryDuplicate}, {Index: 2, Reason: contract.EntryDuplicate}}},
		{"trùng một dòng thiếu ghi chú", []*am.PolicyEntry{{Kind: "folder", Value: `D:\a`}, folderEntry(`D:\a`)},
			[]contract.PolicyEntryError{{Index: 0, Reason: contract.EntryNoteRequired}, {Index: 1, Reason: contract.EntryDuplicate}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := range tc.want {
				tc.want[i].Section = contract.PolicySectionScanExclusions
			}
			_, bad := listFromProto(contract.PolicySectionScanExclusions, protoList(tc.entries...))
			require.Equal(t, tc.want, bad)
		})
	}
}

// Thứ tự người dùng nhập được giữ, và ghi chú không mang khoảng trắng thừa.
func TestListKeepsTheOrderTyped(t *testing.T) {
	got, bad := listFromProto(contract.PolicySectionScanExclusions, protoList(
		&am.PolicyEntry{Kind: "file", Value: `D:\z`, Note: " hai "}, &am.PolicyEntry{Kind: "folder", Value: `D:\a`, Note: "một"}))
	require.Empty(t, bad)
	require.Equal(t, []policyEntry{{Kind: "file", Value: `D:\z`, Note: "hai"}, {Kind: "folder", Value: `D:\a`, Note: "một"}}, got.entries)
	none, bad := listFromProto(contract.PolicySectionAppBlocks, &am.PolicyListSetting{Locked: true})
	require.Empty(t, bad)
	require.Equal(t, listSetting{locked: true}, none)
}

// Lỗi trả về kể đủ mục sai của cả hai danh sách trong metadata, đúng khuôn JSON của LLD 9.4 mục 8.4, và không quá trần.
func TestInvalidEntriesError(t *testing.T) {
	require.NoError(t, entriesInvalid(nil))
	entries := func(err error) string {
		t.Helper()
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		info, ok := status.Convert(err).Details()[0].(*errdetails.ErrorInfo)
		require.True(t, ok)
		require.Equal(t, contract.PolicyEntryInvalid, info.GetReason())
		return info.GetMetadata()[contract.PolicyErrorEntries]
	}
	require.JSONEq(t, `[{"section":"scan_exclusions","index":3,"reason":"drive_root"},{"section":"app_blocks","index":0,"reason":"bad_kind"}]`,
		entries(entriesInvalid([]contract.PolicyEntryError{
			{Section: "scan_exclusions", Index: 3, Reason: "drive_root"}, {Section: "app_blocks", Index: 0, Reason: "bad_kind"}})))
	many := make([]contract.PolicyEntryError, 60)
	require.Equal(t, contract.MaxReportedPolicyErrors, strings.Count(entries(entriesInvalid(many)), `"index"`))
}

// folderEntry, fileEntry, hashEntry là một mục hợp lệ, trừ khi chính value sai.
func folderEntry(value string) *am.PolicyEntry {
	return &am.PolicyEntry{Kind: contract.PolicyEntryFolder, Value: value, Note: "thử"}
}
func fileEntry(value string) *am.PolicyEntry {
	return &am.PolicyEntry{Kind: contract.PolicyEntryFile, Value: value, Note: "thử"}
}
func hashEntry(value string) *am.PolicyEntry {
	return &am.PolicyEntry{Kind: contract.PolicyEntrySHA256, Value: value, Note: "thử"}
}

// protoList gom các mục thành phần cài đặt không khoá.
func protoList(entries ...*am.PolicyEntry) *am.PolicyListSetting {
	return &am.PolicyListSetting{Entries: entries}
}

// numberedFolders dựng n thư mục khác nhau dưới prefix, dùng khi chỉ số lượng là quan trọng.
func numberedFolders(prefix string, n int) []policyEntry {
	out := make([]policyEntry, n)
	for i := range out {
		out[i] = policyEntry{Kind: contract.PolicyEntryFolder, Value: fmt.Sprintf(`%s\%04d`, prefix, i), Note: "thử"}
	}
	return out
}
