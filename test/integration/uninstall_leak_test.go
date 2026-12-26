package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uninstallcodecontract"
)

// TestUninstallCodeNeverLeaves đi trọn đường lấy mã, cấp lại bí mật và gỡ trên service chạy đủ worker, rồi tìm mã và bí mật ở
// mọi nơi chúng không được tới: kiểm toán, hồ sơ cấp mã, log debug và mọi topic (LLD 9.7 mục 4.4, ticket 37). Trên đường đi, bài
// này cũng kiểm hai việc chỉ service đầy đủ mới làm: báo Gateway sau khi cấp lại, và gửi cảnh báo gỡ.
//
// Không song song: các worker của service làm việc trên cả database dùng chung.
func TestUninstallCodeNeverLeaves(t *testing.T) {
	broker := enrollmentAlertBroker(t)
	topics := []string{"alert", agentpresencecontract.DownlinkTopic, rawcontract.ScanTopic, agentcommandcontract.ResultTopic, auditcontract.Topic}
	for _, topic := range topics[2:] { // Hai topic đầu do enrollmentAlertBroker tạo.
		createTopic(t, broker, topic)
	}
	logFile, err := os.Create(filepath.Join(t.TempDir(), "agent-management.log"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = logFile.Close() })
	l := startUninstallLab(t)
	a := l.enrollForUninstall(t)
	l.stopAgentManagement()
	config := l.managementConfig
	config.KafkaBrokers = []string{broker}
	stop := startManagementService(t, config, slog.New(slog.NewTextHandler(logFile, &slog.HandlerOptions{Level: slog.LevelDebug})))
	require.Eventually(t, func() bool {
		_, err := a.client.ListRevokedCertificates(t.Context(), &am.ListRevokedCertificatesRequest{})
		return err == nil
	}, 20*time.Second, 50*time.Millisecond)

	bus, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumeTopics(topics...), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	require.NoError(t, err)
	t.Cleanup(bus.Close)
	var (
		records []*kgo.Record
		seen    bytes.Buffer // Mọi byte đã đi qua bus.
	)
	// awaitRecord đọc bus tới khi có bản ghi khớp match, kể cả bản ghi đã đọc ở lần chờ trước.
	awaitRecord := func(what string, match func(*kgo.Record) bool) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); !slices.ContainsFunc(records, match); {
			require.True(t, time.Now().Before(deadline), "không thấy %s trên bus", what)
			poll, cancel := context.WithDeadline(t.Context(), deadline)
			fetches := bus.PollFetches(poll)
			cancel()
			for record := range fetches.RecordsAll() {
				records = append(records, record)
				seen.Write(record.Key)
				seen.Write(record.Value)
				for _, header := range record.Headers {
					seen.Write(header.Value)
				}
			}
		}
	}

	a.connect(t, 1)
	a.receive(t)
	require.NoError(t, a.report(reportStored, 1))
	issued := []string{l.issueCode(t, a, time.Hour).GetCode()}
	next := l.mustRotate(t, a)
	awaitRecord("thông báo bí mật mới", func(record *kgo.Record) bool {
		notice := &am.AgentDownlink{}
		return record.Topic == agentpresencecontract.DownlinkTopic && string(record.Key) == a.id.AgentID && proto.Unmarshal(record.Value, notice) == nil &&
			notice.GetKind() == am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_UNINSTALL_SECRET_CHANGED
	})
	a.receive(t)
	require.NoError(t, a.report(reportStored, next))

	// Hai lần hỏng, để log có dòng lỗi của đúng đường này: kiểm toán không ghi được sau khi mã đã tính xong, rồi thiếu khoá.
	restore := blockAgentAudit(t, managementOwnerDB, a.id.AgentID, "agent.uninstall_code.issue")
	failing := a.codeRequest(commandActor("administrator"))
	started := time.Now()
	_, err = l.lifecycle.IssueUninstallCode(t.Context(), failing)
	requireCommandError(t, err, codes.Unavailable, "SERVICE_UNAVAILABLE")
	restore()
	// Mã của lần hỏng không trả cho ai nhưng đã được tính, nên cũng không được nằm trong log. Tính lại nó cho mọi phút mà
	// PostgreSQL có thể đã dùng.
	ttl := time.Duration(failing.GetExpiresInSeconds()) * time.Second
	for at := started.Add(-time.Minute); at.Before(time.Now().Add(2 * time.Minute)); at = at.Add(time.Minute) {
		code, err := uninstallcodecontract.New(a.secrets[next], uuid.MustParse(a.id.AgentID), uninstallcodecontract.ExpiresAt(at, ttl))
		require.NoError(t, err)
		issued = append(issued, code)
	}
	var keyVersion string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT uninstall_secret_key_version FROM agent WHERE agent_id = $1`, a.id.AgentID).Scan(&keyVersion))
	execOwner(t, `UPDATE agent SET uninstall_secret_key_version = 'khong-co' WHERE agent_id = $1`, a.id.AgentID)
	_, err = l.lifecycle.IssueUninstallCode(t.Context(), a.codeRequest(commandActor("administrator")))
	requireCommandError(t, err, codes.Unavailable, "SERVICE_UNAVAILABLE")
	execOwner(t, `UPDATE agent SET uninstall_secret_key_version = $2 WHERE agent_id = $1`, a.id.AgentID, keyVersion)

	last := l.issueCode(t, a, time.Hour)
	issued = append(issued, last.GetCode())
	now := time.Now()
	require.NoError(t, bus.ProduceSync(t.Context(), scanBatchRecord(t, a.id.AgentID, now, 1, 1, uninstallItem(now, last.GetRecord().GetExpiresAt().AsTime()))).FirstErr())
	awaitRecord("cảnh báo đã gỡ", func(record *kgo.Record) bool {
		return record.Topic == "alert" && bytes.Contains(record.Value, []byte(a.id.AgentID)) && bytes.Contains(record.Value, []byte("Agent đã gỡ bằng mã"))
	})
	awaitRecord("bản sao kiểm toán của tin gỡ", func(record *kgo.Record) bool {
		return record.Topic == auditcontract.Topic && bytes.Contains(record.Value, []byte(a.id.AgentID)) && bytes.Contains(record.Value, []byte(`"agent.uninstall"`))
	})
	got := readUninstall(t, managementOwnerDB, a.id.AgentID)
	require.Equal(t, []string{"uninstalled", "valid"}, []string{got.Lifecycle, got.Verdict})
	stop() // Mọi dòng log đã ghi xong.

	// Các dạng văn bản mà một lỗi lập trình có thể dùng để ghi mã hay 32 byte bí mật.
	var forms []string
	for _, code := range issued {
		plain := strings.ReplaceAll(code, "-", "")
		forms = append(forms, code, plain, strings.ToLower(code), strings.ToLower(plain), plain[6:]) // Phần cuối là phần xác thực.
	}
	require.Len(t, a.secrets, 2)
	for _, secret := range a.secrets {
		forms = append(forms, hex.EncodeToString(secret), strings.ToUpper(hex.EncodeToString(secret)), base64.RawStdEncoding.EncodeToString(secret),
			base64.RawURLEncoding.EncodeToString(secret), fmt.Sprintf("%d", secret))
	}
	logs, err := os.ReadFile(logFile.Name())
	require.NoError(t, err)
	require.Contains(t, string(logs), "cấp mã gỡ", "log phải có lỗi của đường này để phép quét có ý nghĩa")
	require.Contains(t, seen.String(), "agent.uninstall_code.issue")
	require.Contains(t, seen.String(), "agent.uninstall_secret.rotate")
	for _, form := range forms {
		require.NotContains(t, string(logs), form, "log chứa mã hoặc bí mật")
		require.NotContains(t, seen.String(), form, "bus chứa mã hoặc bí mật")
	}
	for _, secret := range a.secrets {
		require.False(t, bytes.Contains(seen.Bytes(), secret), "bus chứa bí mật dạng nhị phân")
	}
	for _, table := range []string{"audit_events", "agent_uninstall_code", "agent_uninstall"} {
		require.Zero(t, countRows(t, managementOwnerDB, `
			SELECT count(*) FROM `+table+` AS r, unnest($1::text[]) AS form(value) WHERE strpos(to_jsonb(r)::text, form.value) > 0`, forms), table)
	}
}
