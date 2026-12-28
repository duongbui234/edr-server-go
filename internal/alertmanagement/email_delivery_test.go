package alertmanagement

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
)

// TestFitRequestKeepsCallsUnderTheLimit: 200 cảnh báo mà mọi tên ở trần, chữ 4 byte, vượt 3 MiB nên được chia; mỗi lời
// gọi dựng ra nằm dưới trần, kể cả phần quy tắc đi kèm, và không mục nào bị bỏ.
func TestFitRequestKeepsCallsUnderTheLimit(t *testing.T) {
	t.Parallel()
	long := func(n int) string { return strings.Repeat("𐌰", n) } // Mỗi ký tự 4 byte.
	hostnames, groups := make([]string, 10), make([]string, 10)
	for i := range hostnames {
		hostnames[i], groups[i] = long(255), long(100)
	}
	items := make([]pendingMatch, maxMatchBatch)
	rules := map[string]*integrationv1.EmailRuleSnapshot{}
	for i := range items {
		id := fmt.Sprintf("rule-%d", i) // Mỗi cảnh báo một quy tắc riêng: trường hợp nặng nhất.
		recipients := make([]string, 20)
		for j := range recipients {
			recipients[j] = strings.Repeat("a", 242) + "@example.com"
		}
		rules[id] = &integrationv1.EmailRuleSnapshot{RuleId: id, Name: long(100), Recipients: recipients}
		items[i].message = &integrationv1.EmailMatch{
			RuleId: id, AlertId: make([]byte, 32), DetectionName: long(200), Hostnames: hostnames, GroupNames: groups,
		}
	}
	require.Greater(t, proto.Size(matchRequest(items, rules)), maxRequestBytes, "cả lô phải vượt trần thì test mới có nghĩa")
	sent := 0
	for rest := items; len(rest) > 0; {
		n := fitRequest(rest, rules)
		require.Positive(t, n)
		require.LessOrEqual(t, proto.Size(matchRequest(rest[:n], rules)), maxRequestBytes)
		sent, rest = sent+n, rest[n:]
	}
	require.Equal(t, maxMatchBatch, sent)
}
