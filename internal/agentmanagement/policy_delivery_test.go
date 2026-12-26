package agentmanagement

import (
	"bytes"
	"database/sql"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tình trạng policy Agent gửi được làm sạch theo đúng danh sách của LLD 9.3 mục 21: phần sai bị bỏ riêng và được
// đếm, phần còn lại vẫn dùng được.
func TestCleanPolicySectionsKeepsWhatIsUsable(t *testing.T) {
	const scan = uplink.PolicySection_POLICY_SECTION_SCAN_SCHEDULE
	one, two := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	text := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
	unknown := make([]*uplink.PolicySectionStatus, 39)
	for i := range unknown {
		unknown[i] = &uplink.PolicySectionStatus{Section: uplink.PolicySection(100 + i)}
	}
	for _, tc := range []struct {
		name     string
		reported []*uplink.PolicySectionStatus
		want     []policyStatus
		skipped  map[string]float64
	}{
		{"Agent bản cũ", nil, nil, nil},
		{"chưa áp bản nào", []*uplink.PolicySectionStatus{{Section: scan}}, []policyStatus{{section: "scan_schedule"}}, nil},
		{"đang dùng một bản", []*uplink.PolicySectionStatus{{Section: scan, AppliedDigest: one}},
			[]policyStatus{{section: "scan_schedule", applied: one}}, nil},
		{"áp không được", []*uplink.PolicySectionStatus{{Section: scan, AppliedDigest: one, FailedDigest: two,
			Failure: uplink.PolicyFailure_POLICY_FAILURE_STORAGE, Detail: []byte("đĩa đầy")}},
			[]policyStatus{{section: "scan_schedule", applied: one, failed: two, failure: text("storage"), detail: text("đĩa đầy")}}, nil},
		{"lý do 0", []*uplink.PolicySectionStatus{{Section: scan, FailedDigest: two}},
			[]policyStatus{{section: "scan_schedule", failed: two, failure: text("other")}}, nil},
		{"lý do lạ, detail có byte NUL và sai UTF-8", []*uplink.PolicySectionStatus{{Section: scan, FailedDigest: two, Failure: 99, Detail: []byte("a\x00b\xffc")}},
			[]policyStatus{{section: "scan_schedule", failed: two, failure: text("other"), detail: text("ab\uFFFDc")}}, nil},
		{"detail quá dài", []*uplink.PolicySectionStatus{{Section: scan, FailedDigest: two, Failure: 1, Detail: []byte(strings.Repeat("ố", 5000))}},
			[]policyStatus{{section: "scan_schedule", failed: two, failure: text("invalid_content"), detail: text(strings.Repeat("ố", 1000))}}, nil},
		{"có lý do mà không có bản lỗi", []*uplink.PolicySectionStatus{{Section: scan, AppliedDigest: one, Failure: 3, Detail: []byte("x")}},
			[]policyStatus{{section: "scan_schedule", applied: one}}, nil},
		{"chuỗi băm 5 byte ở cả hai chỗ", []*uplink.PolicySectionStatus{{Section: scan, AppliedDigest: []byte("12345"), FailedDigest: []byte("12345"), Failure: 2, Detail: []byte("x")}},
			[]policyStatus{{section: "scan_schedule"}}, map[string]float64{policySkipDigest: 2}},
		{"mục lạ và mục 0", []*uplink.PolicySectionStatus{{Section: 77}, {}, {Section: scan, AppliedDigest: one}},
			[]policyStatus{{section: "scan_schedule", applied: one}}, map[string]float64{policySkipSection: 2}},
		{"mục lặp lại lấy phần tử cuối", []*uplink.PolicySectionStatus{{Section: scan, AppliedDigest: one}, {Section: scan, AppliedDigest: two}},
			[]policyStatus{{section: "scan_schedule", applied: two}}, map[string]float64{policySkipDuplicate: 1}},
		{"40 phần tử, mục đúng đứng đầu", append([]*uplink.PolicySectionStatus{{Section: scan, AppliedDigest: one}}, unknown...),
			[]policyStatus{{section: "scan_schedule", applied: one}}, map[string]float64{policySkipTooMany: 24, policySkipSection: 15}},
		{"40 phần tử, mục đúng ở cuối bị cắt", append(append([]*uplink.PolicySectionStatus{}, unknown...), &uplink.PolicySectionStatus{Section: scan}),
			nil, map[string]float64{policySkipTooMany: 24, policySkipSection: 16}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := prometheus.NewRegistry()
			metrics, err := NewPolicyMetrics(registry)
			require.NoError(t, err)
			require.Equal(t, tc.want, cleanPolicySections(tc.reported, metrics))
			skipped := map[string]float64{}
			families, err := registry.Gather()
			require.NoError(t, err)
			for _, family := range families {
				if family.GetName() != "edr_agent_policy_reports_skipped_total" {
					continue
				}
				require.Len(t, family.GetMetric(), 4, "mọi lý do có sẵn từ đầu")
				for _, metric := range family.GetMetric() {
					if value := metric.GetCounter().GetValue(); value > 0 {
						skipped[metric.GetLabel()[0].GetValue()] = value
					}
				}
			}
			if tc.skipped == nil {
				tc.skipped = map[string]float64{}
			}
			require.Equal(t, tc.skipped, skipped)
			require.Equal(t, tc.want, cleanPolicySections(tc.reported, nil), "server dựng không có số đo")
		})
	}
}
