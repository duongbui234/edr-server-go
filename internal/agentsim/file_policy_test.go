package agentsim

import (
	"bytes"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tên ngắn cho ba mục policy của Đợt 3.
const (
	exclusionSection = uplinkv1.PolicySection_POLICY_SECTION_SCAN_EXCLUSIONS
	blockSection     = uplinkv1.PolicySection_POLICY_SECTION_APP_BLOCKS
	exceptionSection = uplinkv1.PolicySection_POLICY_SECTION_FILE_EXCEPTIONS
)

// hashesOf trả SHA-256 của từng nội dung, xếp tăng dần như hợp đồng buộc.
func hashesOf(contents ...string) [][]byte {
	var out [][]byte
	for _, c := range contents {
		out = append(out, digestOf([]byte(c)))
	}
	slices.SortFunc(out, bytes.Compare)
	return out
}

// encoded mã hoá một nội dung policy như server gửi.
func encoded(t *testing.T, msg proto.Message) []byte {
	t.Helper()
	content, err := proto.MarshalOptions{Deterministic: true}.Marshal(msg)
	require.NoError(t, err)
	return content
}

// Nội dung Agent không hiểu thì mục báo INVALID_CONTENT và giữ bản cũ: đường dẫn không tuyệt đối, mã băm sai độ dài,
// danh sách không tăng dần. Áp rồi mới phát hiện là không khớp gì thì người dùng tưởng đã được bảo vệ.
func TestFileSectionsRejectBadContent(t *testing.T) {
	good := encoded(t, &uplinkv1.AppBlocksV1{Files: []string{`C:\a.exe`}})
	for _, tt := range []struct {
		name    string
		section uplinkv1.PolicySection
		content []byte
	}{
		{"không giải mã được", exclusionSection, []byte{0xff}},
		{"thư mục tương đối", exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Folders: []string{"SaoLuu"}})},
		{"cả ổ đĩa", exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Folders: []string{`C:`}})},
		{"dấu gạch cuối", exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Folders: []string{`C:\a\`}})},
		{"tệp trùng nhau", exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Files: []string{`C:\a`, `C:\a`}})},
		{"mã băm ngắn", exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Sha256: [][]byte{{1}}})},
		{"tệp chặn tương đối", blockSection, encoded(t, &uplinkv1.AppBlocksV1{Files: []string{"psexec.exe"}})},
		{"mã băm không tăng dần", blockSection, encoded(t, &uplinkv1.AppBlocksV1{Sha256: [][]byte{bytes.Repeat([]byte{2}, 32), bytes.Repeat([]byte{1}, 32)}})},
		{"mã ngoại lệ dài", exceptionSection, encoded(t, &uplinkv1.FileExceptionsV1{Sha256: [][]byte{make([]byte, 33)}})},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newFilePolicyLab(t, PolicySupport{})
			l.update(1, sectionOf(blockSection, good))
			report := l.update(2, sectionOf(tt.section, tt.content))
			i := slices.IndexFunc(report.GetSections(), func(s *uplinkv1.PolicySectionStatus) bool { return s.GetSection() == tt.section })
			require.Equal(t, invalidContent, report.GetSections()[i].GetFailure())
			require.Equal(t, digestOf(tt.content), report.GetSections()[i].GetFailedDigest())
			i = slices.IndexFunc(report.GetSections(), func(s *uplinkv1.PolicySectionStatus) bool { return s.GetSection() == blockSection })
			require.Equal(t, digestOf(good), report.GetSections()[i].GetAppliedDigest(), "bản cũ còn nguyên")
		})
	}
}

// newFilePolicyLab là newPolicyLab cho Agent có khu cách ly, tức khai đủ bốn mục.
func newFilePolicyLab(t *testing.T, support PolicySupport) *policyLab {
	t.Helper()
	l := newPolicyLab(t, tempState(t), support)
	cfg := Config{Policy: l.agent.support, Files: &FileSupport{}, Log: l.agent.log}
	l.agent = newPolicyAgent(cfg, l.st, l.agent.time, nil)
	return l
}

// Một trong ba danh sách lỗi: ba mục còn lại, gồm lịch quét, vẫn lên bản mới; báo cáo chỉ đúng mục lỗi (ticket 27, 28).
func TestOneFailingFileSectionLeavesTheOthers(t *testing.T) {
	contents := map[uplinkv1.PolicySection][]byte{
		scheduleSection:  scheduleContent(t, "12:30", weekdays),
		exclusionSection: encoded(t, &uplinkv1.ScanExclusionsV1{Folders: []string{`D:\SaoLuu`}}),
		blockSection:     encoded(t, &uplinkv1.AppBlocksV1{Files: []string{`C:\Tools\psexec.exe`}}),
		exceptionSection: encoded(t, &uplinkv1.FileExceptionsV1{Sha256: hashesOf("x")}),
	}
	order := []uplinkv1.PolicySection{scheduleSection, exclusionSection, blockSection, exceptionSection}
	var update []*uplinkv1.PolicySectionContent
	for _, section := range order {
		update = append(update, sectionOf(section, contents[section]))
	}
	for name, reason := range map[string]uplinkv1.PolicyFailure{"storage": storageFailure, "engine": engineFailure, "invalid_content": invalidContent} {
		for _, bad := range order {
			t.Run(enumWord(bad, "POLICY_SECTION_")+":"+name, func(t *testing.T) {
				t.Parallel()
				var roles PolicyFailures
				require.NoError(t, roles.UnmarshalText([]byte(enumWord(bad, "POLICY_SECTION_")+":"+name)))
				support := PolicySupport{}
				roles.apply(&support)
				l := newFilePolicyLab(t, support)
				report := l.update(1, update...)
				require.Len(t, report.GetSections(), len(order))
				for i, section := range order {
					if section == bad {
						requireStatus(t, report.GetSections()[i], section, nil, digestOf(contents[section]), reason)
					} else {
						requireStatus(t, report.GetSections()[i], section, digestOf(contents[section]), nil, noFailure)
					}
				}
			})
		}
	}
}

// Biến EDR_AGENT_SIM_POLICY_FAIL gõ sai thì báo ngay, không âm thầm thành Agent bình thường.
func TestPolicyFailuresRejectTypos(t *testing.T) {
	var roles PolicyFailures
	require.NoError(t, roles.UnmarshalText([]byte("app_blocks:engine,file_exceptions:storage")))
	require.Equal(t, PolicyFailures{blockSection: engineFailure, exceptionSection: storageFailure}, roles)
	for _, wrong := range []string{"app_block:engine", "app_blocks:disk", "app_blocks", "app_blocks:none", "app_blocks:engine;x"} {
		require.ErrorContains(t, (&PolicyFailures{}).UnmarshalText([]byte(wrong)), "app_block", wrong)
	}
	// Không đặt gì thì vai của EDR_AGENT_SIM_POLICY giữ nguyên.
	support := SimulatedPolicy(PolicyFailEngine, nil, nil, nil)
	PolicyFailures{}.apply(support)
	require.Equal(t, engineFailure, support.Fail(blockSection))
	PolicyFailures{blockSection: storageFailure}.apply(support)
	require.Equal(t, storageFailure, support.Fail(blockSection))
	require.Equal(t, engineFailure, support.Fail(scheduleSection), "mục khác theo vai chung")
}
