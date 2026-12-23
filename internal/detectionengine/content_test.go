package detectionengine

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
)

// TestBuiltInRulesCanBeClonedAsSOCRules: luật đi kèm server không sửa được, nên nhân bản
// phải lưu được. Nội dung của mỗi luật mẫu, đúng như seed ghi (chạy tức thời, gộp theo
// thực thể), phải qua phép kiểm của luật SOC mà không sửa gì ngoài tên.
func TestBuiltInRulesCanBeClonedAsSOCRules(t *testing.T) {
	require.NotEmpty(t, sampleRules)
	for _, rule := range sampleRules {
		t.Run(rule.Name, func(t *testing.T) {
			got := checkContent(&dev1.RuleContent{
				Name:            rule.Name + " (bản sao)", // Tên mà Console đặt cho bản sao.
				Description:     rule.Description,
				Query:           rule.Query,
				EverySeconds:    1, // Seed ghi every_seconds = 1.
				GroupSeconds:    uint32(rule.Group / time.Second),
				CooldownSeconds: uint32(rule.Cooldown / time.Second),
				SeverityId:      uint32(rule.Severity),
				RiskScore:       uint32(rule.RiskScore),
				Attack:          rule.Attacks,
			})
			require.True(t, got.ok(), "problems=%v violations=%v", got.problems, got.violations)
		})
	}
}
