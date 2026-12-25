package agentsim

import (
	"crypto/x509"
	"encoding/csv"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Bài tải đổi policy (ticket 24 Phase 4) trên hai cổng giả: phiên chia đều hai Gateway, mỗi Agent áp và báo cả
// hai lần đổi sát nhau, và tệp kết quả thô nói đúng những gì đã xảy ra. Sự kiện vẫn được Ack đủ trong lúc đó.
func TestRunLoadAppliesPolicyAcrossGateways(t *testing.T) {
	first := encoded(t, &uplinkv1.ScanExclusionsV1{Folders: []string{`C:\Tai\1`}})
	last := encoded(t, &uplinkv1.ScanExclusionsV1{Folders: []string{`C:\Tai\2`}})
	reports := make(chan *uplinkv1.PolicyReport, 16)
	script := func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
		for i, content := range [][]byte{first, last} {
			if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_PolicyUpdate{PolicyUpdate: &uplinkv1.PolicyUpdate{
				UpdateSeq: uint32(i + 1), Sections: []*uplinkv1.PolicySectionContent{sectionOf(exclusionSection, content)}, // #nosec G115 -- hai phần tử.
			}}}); err != nil {
				return err
			}
		}
		return policyReports(stream, reports)
	}
	gateways := []*fakeGateway{newSessionGateway(t, script), newSessionGateway(t, script)}
	roots := x509.NewCertPool()
	addrs := make([]string, 0, len(gateways))
	for _, g := range gateways {
		caPEM, err := os.ReadFile(g.caFile)
		require.NoError(t, err)
		require.True(t, roots.AppendCertsFromPEM(caPEM))
		addrs = append(addrs, g.addr)
	}
	dir := t.TempDir()
	summary, err := RunLoad(t.Context(),
		Config{GatewayAddr: addrs[0], RootCAs: roots, Token: "edrenr_token-test-agentsim", Log: slog.New(slog.DiscardHandler)},
		LoadConfig{Dir: dir, Agents: 4, FirstIndex: 1, Rate: 20, Window: 50 * time.Millisecond, Duration: 600 * time.Millisecond,
			Drain: 30 * time.Second, Seed: 7, GatewayAddrs: addrs, Policy: true})
	require.NoError(t, err)
	require.Equal(t, 8, summary.Policies)
	require.Len(t, reports, 8, "mỗi PolicyUpdate một báo cáo")
	for _, a := range summary.Agents {
		require.Empty(t, a.Error)
		require.Positive(t, a.Generated)
		require.Equal(t, a.Generated, a.AckedSeq, "sự kiện vẫn được nhận lúc đổi policy")
		require.Equal(t, hex.EncodeToString(digestOf(last)), a.PolicyDigest, "dừng ở bản cuối")
	}

	f, err := os.Open(filepath.Join(dir, "policies.csv")) // #nosec G304 -- thư mục của chính bài thử.
	require.NoError(t, err)
	defer func() { require.NoError(t, f.Close()) }()
	rows, err := csv.NewReader(f).ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 9, "một dòng tiêu đề và tám lần áp")
	perGateway := map[string]map[string]bool{addrs[0]: {}, addrs[1]: {}}
	for _, row := range rows[1:] {
		perGateway[row[1]][row[0]] = true
		require.Equal(t, []string{"applied", "true"}, row[3:5])
	}
	require.Len(t, perGateway[addrs[0]], 2)
	require.Len(t, perGateway[addrs[1]], 2)
}
