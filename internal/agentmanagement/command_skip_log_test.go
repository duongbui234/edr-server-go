package agentmanagement

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
)

// TestSkipLogGroupsPerAgentAndReason: một Agent gửi dồn bản ghi hỏng chỉ sinh
// một dòng log mỗi phút cho mỗi loại, và dòng sau ghi đủ số đã gộp (LLD 9.3 mục
// 5.2). Agent khác hay loại khác không bị gộp chung.
func TestSkipLogGroupsPerAgentAndReason(t *testing.T) {
	var out bytes.Buffer
	now := time.Date(2026, 12, 25, 14, 0, 0, 0, time.UTC)
	log := newSkipLog(slog.New(slog.NewTextHandler(&out, nil)), func() time.Time { return now })
	// lines trả các dòng log mới từ lần gọi trước.
	lines := func() []string {
		text := strings.TrimSpace(out.String())
		out.Reset()
		if text == "" {
			return nil
		}
		return strings.Split(text, "\n")
	}
	add := func(agentID, reason, commandID string, offset int64) {
		log.add(t.Context(), agentID, reason, commandID, &kgo.Record{Topic: "agent.cmdresult", Offset: offset})
	}

	// Dòng đầu ghi ngay, để người vận hành thấy mà không phải chờ hết phút.
	add("agent-a", "unknown_command", snapshotID, 7)
	got := lines()
	require.Len(t, got, 1)
	require.Contains(t, got[0], "agent_id=agent-a")
	require.Contains(t, got[0], "reason=unknown_command")
	require.Contains(t, got[0], "command_id="+snapshotID)
	require.Contains(t, got[0], "offset=7")
	require.Contains(t, got[0], "records=1")

	// Trong cùng phút: gộp. Loại khác và Agent khác có dòng riêng.
	for offset := range int64(500) {
		add("agent-a", "unknown_command", snapshotID, 8+offset)
	}
	require.Empty(t, lines())
	add("agent-a", "wrong_agent", snapshotID, 600)
	add("agent-b", "unknown_command", "", 601)
	got = lines()
	require.Len(t, got, 2)
	require.Contains(t, got[0], "level=ERROR", "một Agent báo thay Agent khác cần người vận hành xem")
	require.NotContains(t, got[1], "command_id=", "mã không phải UUID thì không ghi")

	// Hết phút: nhóm còn số chưa ghi thì ra một dòng, nhóm trống thì đóng.
	now = now.Add(59 * time.Second)
	log.flush(t.Context(), false)
	require.Empty(t, lines())
	now = now.Add(time.Second)
	log.flush(t.Context(), false)
	got = lines()
	require.Len(t, got, 1)
	require.Contains(t, got[0], "records=500")
	require.Contains(t, got[0], "offset=507", "toạ độ của bản ghi mới nhất")

	// Yên thêm một phút thì nhóm bị quên, để bộ nhớ không giữ mọi Agent từng sai.
	now = now.Add(time.Minute)
	log.flush(t.Context(), false)
	require.Empty(t, lines())
	require.Empty(t, log.groups)

	// Dừng tiến trình giữa phút: phần chưa ghi vẫn ra log.
	add("agent-a", "invalid", "", 700)
	add("agent-a", "invalid", "", 701)
	lines()
	log.flush(t.Context(), true)
	got = lines()
	require.Len(t, got, 1)
	require.Contains(t, got[0], "records=1")
}
