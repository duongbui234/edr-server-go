package agentmanagement

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Kiểm và chuẩn hoá một mục của hai danh sách loại trừ quét, chặn ứng dụng (LLD 9.4 mục 3). Toàn hàm thuần: không
// đọc kho, không biết cây nhóm.

// listSections là hai mục policy dạng danh sách. Vị trí trong mảng này cũng là vị trí trong mọi mảng [listCount] của
// gói, nên không đổi thứ tự.
var listSections = [listCount]string{contract.PolicySectionScanExclusions, contract.PolicySectionAppBlocks}

// listCount là số mục policy dạng danh sách.
const listCount = 2

// policyEntry là một mục đã kiểm và chuẩn hoá. Thẻ JSON là khuôn lưu ở agent_group_policy_list.entries.
type policyEntry struct {
	Kind  string `json:"kind"`  // contract.PolicyEntryFolder, PolicyEntryFile hoặc PolicyEntrySHA256.
	Value string `json:"value"` // Đường dẫn như X:\…, không có gạch cuối; hoặc 64 ký tự hex thường.
	Note  string `json:"note"`  // Vì sao có mục này; không gửi xuống Agent.
}

// key là khoá so trùng: cùng khoá là cùng một chỗ, hay cùng một nội dung, theo cách Agent so (LLD 9.4 mục 3.1). Có cả
// loại, vì thư mục D:\a và tệp D:\a khớp những tệp khác nhau.
func (e policyEntry) key() string { return e.Kind + " " + foldPath(e.Value) }

// foldPath đưa một đường dẫn về dạng so được: Unicode NFC rồi chữ hoa từng ký tự, như CompareStringOrdinal của
// Windows. Bỏ bước NFC thì "Kế toán" gõ bằng dấu tổ hợp bị coi là khác "Kế toán" dựng sẵn.
func foldPath(path string) string {
	return strings.Map(func(r rune) rune {
		upper := unicode.ToUpper(r)
		if r > unicode.MaxASCII && upper <= unicode.MaxASCII {
			return r // "ı" và "ſ": Unicode đổi thành I và S, còn Windows giữ nguyên nên coi là chữ khác.
		}
		return upper
	}, norm.NFC.String(path))
}

// listSetting là phần của riêng một nhóm ở một danh sách. Giá trị rỗng là không thêm gì và không khoá.
type listSetting struct {
	entries []policyEntry // Theo thứ tự người dùng nhập. Không sửa tại chỗ: cây trước và sau thay đổi dùng chung slice.
	locked  bool          // Nhóm bên dưới không thêm được.
}

// isSet báo nhóm có mục riêng hoặc khoá riêng, tức có gì đó để mất khi nhóm phía trên khoá.
func (l listSetting) isSet() bool { return len(l.entries) > 0 || l.locked }

// equal so hai phần cài đặt, kể cả ghi chú và thứ tự mục.
func (l listSetting) equal(o listSetting) bool {
	return l.locked == o.locked && slices.Equal(l.entries, o.entries)
}

// proto đổi sang hợp đồng quản trị.
func (l listSetting) proto() *am.PolicyListSetting {
	out := &am.PolicyListSetting{Locked: l.locked}
	for _, entry := range l.entries {
		out.Entries = append(out.Entries, entry.proto())
	}
	return out
}

// proto đổi một mục sang hợp đồng quản trị.
func (e policyEntry) proto() *am.PolicyEntry {
	return &am.PolicyEntry{Kind: e.Kind, Value: e.Value, Note: e.Note}
}

// listFromProto kiểm và chuẩn hoá phần cài đặt của một danh sách trong yêu cầu lưu.
//
// Tham số:
//   - section: mục policy, một phần tử của listSections.
//   - in:      phần cài đặt nguyên văn từ yêu cầu.
//
// Trả phần cài đặt đã chuẩn hoá, và mọi mục sai theo thứ tự trong yêu cầu. Có mục sai thì phần cài đặt không dùng
// được. Số mục không xét ở đây: trần tính trên danh sách đã cộng dồn (mục 4.2).
func listFromProto(section string, in *am.PolicyListSetting) (listSetting, []contract.PolicyEntryError) {
	out := listSetting{locked: in.GetLocked()}
	var bad []contract.PolicyEntryError
	seen := map[string]bool{}
	for i, raw := range in.GetEntries() {
		entry := policyEntry{Kind: raw.GetKind(), Note: strings.TrimSpace(raw.GetNote())}
		reason := ""
		if entry.Kind != contract.PolicyEntrySHA256 && entry.Kind != contract.PolicyEntryFile &&
			(entry.Kind != contract.PolicyEntryFolder || section == contract.PolicySectionAppBlocks) {
			reason = contract.EntryBadKind
		} else if entry.Value, reason = normalizeValue(entry.Kind, raw.GetValue()); reason == "" {
			key := entry.key()
			duplicate := seen[key]
			seen[key] = true // Cả khi ghi chú sai: sửa xong ghi chú thì hai dòng vẫn trùng nhau.
			switch reason = checkNote(entry.Note); {
			case reason != "":
			case duplicate:
				reason = contract.EntryDuplicate
			case section == contract.PolicySectionAppBlocks && entry.Kind == contract.PolicyEntryFile && isProtectedFile(entry.Value):
				reason = contract.EntryProtectedFile
			}
		}
		if reason != "" {
			bad = append(bad, contract.PolicyEntryError{Section: section, Index: i, Reason: reason})
			continue
		}
		out.entries = append(out.entries, entry)
	}
	return out, bad
}

// entriesInvalid gộp các mục sai thành lỗi POLICY_ENTRY_INVALID, để trang chỉ đúng dòng. Trả nil khi bad rỗng.
func entriesInvalid(bad []contract.PolicyEntryError) error {
	if len(bad) == 0 {
		return nil
	}
	raw, err := json.Marshal(bad[:min(len(bad), contract.MaxReportedPolicyErrors)])
	if err != nil {
		return fmt.Errorf("đóng gói danh sách mục sai: %w", err) // Không xảy ra: chỉ có chữ và số.
	}
	return rpcerr.NewMetadata(codes.InvalidArgument, contract.Domain, contract.PolicyEntryInvalid,
		"Danh sách có mục sai.", map[string]string{contract.PolicyErrorEntries: string(raw)})
}

// normalizeValue kiểm và chuẩn hoá giá trị của một mục có loại hợp lệ kind. Trả giá trị đã chuẩn hoá, hoặc mã lý do
// của bước sai đầu tiên trong bảng ở LLD 9.4 mục 3.1.
func normalizeValue(kind, raw string) (value, reason string) {
	value = strings.TrimSpace(raw)
	if kind != contract.PolicyEntrySHA256 {
		return normalizePath(value)
	}
	value = strings.ToLower(value)
	switch {
	case !sha256Pattern.MatchString(value):
		return "", contract.EntryBadSHA256
	case value == emptyFileSHA256:
		return "", contract.EntryEmptyFileHash // Mọi tệp rỗng đều có mã này, kể cả tệp chưa tải xong.
	}
	return value, ""
}

var (
	sha256Pattern      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	drivePattern       = regexp.MustCompile(`^[A-Za-z]:`)                     // Chữ ổ đĩa đứng đầu.
	separatorsPattern  = regexp.MustCompile(`\\{2,}`)                         // Dấu gạch lặp.
	environmentPattern = regexp.MustCompile(`^%[^%]+%$`)                      // Một thành phần là biến môi trường.
	shortNamePattern   = regexp.MustCompile(`^([^.]*~[0-9]+)(\.[^.]{1,3})?$`) // Dạng tên ngắn 8.3; còn phải kiểm độ dài phần đầu.
)

// emptyFileSHA256 là SHA-256 của tệp rỗng.
const emptyFileSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// normalizePath là các bước 1–10 của bảng ở LLD 9.4 mục 3.1, đúng thứ tự: mã lý do nói bước sai đầu tiên. path đã bỏ
// khoảng trắng hai đầu.
func normalizePath(path string) (value, reason string) {
	path = strings.ReplaceAll(path, "/", `\`)
	if strings.HasPrefix(path, `\\`) { // Trước khi gộp gạch, nếu không đường dẫn mạng bị báo nhầm là thiếu ổ đĩa.
		return "", contract.EntryNetworkPath
	}
	path = strings.TrimRight(separatorsPattern.ReplaceAllString(path, `\`), `\`)
	drive := drivePattern.FindString(path)
	rest := path[len(drive):]
	switch {
	case drive != "" && rest == "":
		return "", contract.EntryDriveRoot
	case drive == "" || rest[0] != '\\': // C:SaoLuu tính từ thư mục hiện tại của ổ C, nên cũng là tương đối.
		return "", contract.EntryNotAbsolute
	case strings.ContainsAny(rest, "*?"):
		return "", contract.EntryWildcard
	case strings.ContainsAny(rest, `<>"|:`) || strings.ContainsFunc(rest, unicode.IsControl) || !utf8.ValidString(rest):
		return "", contract.EntryBadCharacter
	}
	// Ba lượt chứ không phải một: mã lý do theo thứ tự bước, không theo thứ tự thành phần.
	segments := strings.Split(rest[1:], `\`)
	for _, rule := range []struct {
		matches func(segment string) bool
		reason  string
	}{
		{func(s string) bool { return strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") }, contract.EntryBadSegment}, // Gồm cả "." và "..".
		{environmentPattern.MatchString, contract.EntryEnvironmentVariable},
		{isShortName, contract.EntryShortName},
	} {
		if slices.ContainsFunc(segments, rule.matches) {
			return "", rule.reason
		}
	}
	value = strings.ToUpper(drive) + rest
	if len(value) > contract.MaxPolicyPathBytes {
		return "", contract.EntryTooLong
	}
	return value, ""
}

// isShortName báo một thành phần có dạng tên ngắn 8.3 như PROGRA~1. Agent so bằng tên dài, nên mục viết như vậy không
// bao giờ khớp.
func isShortName(segment string) bool {
	parts := shortNamePattern.FindStringSubmatch(segment)
	return parts != nil && utf8.RuneCountInString(parts[1]) <= 8
}

// checkNote kiểm ghi chú đã bỏ khoảng trắng hai đầu. Trả mã lý do, rỗng khi hợp lệ.
func checkNote(note string) string {
	switch {
	case note == "":
		return contract.EntryNoteRequired
	case utf8.RuneCountInString(note) > contract.MaxPolicyNoteRunes:
		return contract.EntryNoteTooLong
	case strings.ContainsFunc(note, unicode.IsControl) || !utf8.ValidString(note):
		return contract.EntryNoteBadCharacter
	}
	return ""
}

// protectedFiles là các chương trình Windows cần để khởi động (Đ4; LLD 9.4 mục 3.2), tên viết hoa để so.
var protectedFiles = []string{
	"SMSS.EXE", "CSRSS.EXE", "WININIT.EXE", "WINLOGON.EXE", "SERVICES.EXE", "LSASS.EXE",
	"SVCHOST.EXE", "LOGONUI.EXE", "USERINIT.EXE", "DWM.EXE", "FONTDRVHOST.EXE",
}

// isProtectedFile báo path là một tệp trong protectedFiles, ở Windows\System32 của ổ đĩa bất kỳ. Chỉ chặn được người
// ghi bằng đường dẫn; ghi bằng SHA-256 thì Agent tự bỏ qua mục đó.
func isProtectedFile(path string) bool {
	name, inSystem := strings.CutPrefix(foldPath(path)[2:], `\WINDOWS\SYSTEM32\`) // Bỏ "X:".
	return inSystem && slices.Contains(protectedFiles, name)
}
