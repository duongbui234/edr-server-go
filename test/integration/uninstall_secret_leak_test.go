package integration

import (
	"encoding/base64"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// TestUninstallSecretNeverLeaksToAuditOrLogs kiểm ticket 23 mục 5: trong
// cấp phát, gửi lại sau lỗi kiểm toán và xác nhận lưu, giá trị bí mật mã
// gỡ không xuất hiện ở bất kỳ cột nào của audit_events, cũng không có trong
// log debug của Agent Gateway và Agent Management.
func TestUninstallSecretNeverLeaksToAuditOrLogs(t *testing.T) {
	logFile, err := os.Create(filepath.Join(t.TempDir(), "lab.log"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = logFile.Close() })
	// Mức debug để cả heartbeat và lỗi tạm thời đều được ghi ra tệp.
	l := startLabWith(t, labOptions{log: slog.New(slog.NewTextHandler(logFile, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	token := l.createToken(t, 1)
	id, st := enrolledAgent(t, l, token)
	items, err := agentsim.KT05Records(kt05Seed)
	require.NoError(t, err)

	// deliver mở phiên có hỗ trợ, nhận offer, báo đã lưu rồi gửi lô để chờ
	// Ack: Gateway xử lý frame theo thứ tự nên báo cáo đã qua Agent
	// Management khi Ack về. first là first_seq của lô. Trả bí mật nhận được.
	deliver := func(first int64) []byte {
		t.Helper()
		stream, hello, cancel := secretStream(t, l, id, st, true)
		defer cancel()
		require.Equal(t, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING, hello.GetUninstallSecretSession().GetState())
		frame, err := stream.Recv()
		require.NoError(t, err)
		offer := frame.GetUninstallSecretOffer()
		require.Len(t, offer.GetSecret(), 32)
		require.NoError(t, stream.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_UninstallSecretReport{UninstallSecretReport: &uplink.UninstallSecretReport{
			Kind: uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED, SecretVersion: offer.GetSecretVersion(),
		}}}))
		require.NoError(t, stream.Send(batchFrame(first, uint32(len(items)), mustPayload(t, items))))
		frame, err = stream.Recv()
		require.NoError(t, err)
		require.NotNil(t, frame.GetAck())
		return offer.GetSecret()
	}

	// Lần đầu: kiểm toán xác nhận bị chặn nên Agent Management ghi log lỗi
	// và phiên sau phải nhận lại cùng bí mật.
	restore := blockUninstallAudit(t, id.AgentID, "agent.uninstall_secret.stored")
	secret := deliver(1)
	restore()
	require.Equal(t, secret, deliver(int64(len(items))+1), "phiên kế tiếp phải nhận lại đúng bí mật")
	_, hello, cancel := secretStream(t, l, id, st, true)
	cancel()
	require.Equal(t, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED, hello.GetUninstallSecretSession().GetState())

	// Các dạng văn bản mà một lỗi lập trình có thể dùng để ghi 32 byte bí mật.
	forms := []string{
		hex.EncodeToString(secret),
		strings.ToUpper(hex.EncodeToString(secret)),
		base64.StdEncoding.EncodeToString(secret),
		base64.RawStdEncoding.EncodeToString(secret),
		base64.URLEncoding.EncodeToString(secret),
		base64.RawURLEncoding.EncodeToString(secret),
	}
	// Có bản ghi cấp phát và xác nhận của chính Agent này, để phép quét dưới
	// đây chạy trên dữ liệu thật chứ không phải bảng rỗng.
	var actions string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT string_agg(DISTINCT action, ',' ORDER BY action) FROM audit_events
		WHERE agent_id = $1 AND action LIKE 'agent.uninstall_secret.%'`, id.AgentID).Scan(&actions))
	require.Contains(t, actions, "agent.uninstall_secret.offer")
	require.Contains(t, actions, "agent.uninstall_secret.stored")
	// to_jsonb(a) gom mọi cột của từng dòng; bytea hiện dạng \x<hex> nên dạng
	// hex thường cũng bắt được giá trị nhị phân. Driver pgx gửi []string
	// thành text[] để unnest thử từng dạng.
	var leaked int
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT count(*) FROM audit_events AS a, unnest($1::text[]) AS form(value)
		WHERE strpos(to_jsonb(a)::text, form.value) > 0`, forms).Scan(&leaked))
	require.Zero(t, leaked, "audit_events chứa bí mật mã gỡ")

	logs, err := os.ReadFile(logFile.Name())
	require.NoError(t, err)
	require.Contains(t, string(logs), "đường cấp bí mật mã gỡ tạm thời không sẵn sàng", "log phải ghi được lỗi kiểm toán để phép quét có ý nghĩa")
	require.Contains(t, string(logs), "mở phiên")
	for _, form := range append(forms, string(secret)) {
		require.NotContains(t, string(logs), form, "log chứa bí mật mã gỡ")
	}
	require.Equal(t, 1, l.tokenUses(t, token))
}
