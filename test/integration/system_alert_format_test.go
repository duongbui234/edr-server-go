package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc/codes"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// TestAgentAlertsCarryMachineNameAndGroup đi ba việc quản trị thật: đăng ký
// mới, mở phiên mang GUID khác (nghi nhân bản) và duyệt cho bản cài mới thay
// bản cũ. Sau đó đọc topic alert. Cả ba bản tin phải ở khuôn chung, mang tên
// Máy và nhóm của token, để người của nhóm đó thấy được cảnh báo (06.19 mục
// 3.2, 14 bước 5).
//
// Bài cũng chèn một dòng outbox đúng như bản Agent Management cũ ghi (không
// có nhóm và tên Máy): dòng đó còn chờ gửi lúc nâng cấp và phải đi theo khuôn
// cũ.
//
// Và một dòng mà bản đang chạy không dựng được bản tin (loại cảnh báo lạ, như
// dòng do bản mới hơn ghi rồi lùi phiên bản). Nó cũ nhất nên được lấy trước,
// không được chặn các cảnh báo sau nó.
//
// Không chạy song song: worker gửi lấy mọi dòng chưa gửi trong database dùng
// chung, kể cả dòng của ca khác đang kiểm "chưa gửi".
func TestAgentAlertsCarryMachineNameAndGroup(t *testing.T) {
	ctx := t.Context()
	l := startLab(t)
	admin, actor := pendingAdmin(t, l)
	guid := uuid.NewString() // Cùng một Máy cho cả ba việc.

	// Việc 1: đăng ký mới.
	old, request := enrollIdentity(t, l, guid)
	// Nhóm của token mà enrollIdentity dùng. Helper createToken đặt tên nhóm
	// theo tên ca thử.
	var groupID uuid.UUID
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx,
		`SELECT group_id FROM agent_group WHERE name = $1`, "test-"+t.Name()).Scan(&groupID))

	// Việc 2: chứng chỉ thật nhưng GUID khác hồ sơ.
	require.NoError(t, ticket19Hello(t, ticket19Dial(t, l, old), old, openState(t),
		old.InstallID, uuid.NewString(), uplink.CloseReason_CLOSE_REASON_DUPLICATE_SESSION))

	// Việc 3: cài lại trên cùng Máy rồi Administrator duyệt cho thay.
	_, err := l.enrollRaw(t, pendingEnrollInput(t, l.createToken(t, 1), guid))
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
	pending := listApprovalRequests(t, admin, actor, old.AgentID)
	require.Len(t, pending, 1)
	approved, err := admin.ApproveEnrollmentRequest(ctx, approvalRequest(actor, pending[0]))
	require.NoError(t, err)
	newAgent := approved.GetRequest().GetIssuedAgentId()
	machineID := machineOf(t, newAgent)

	// Một dòng như bản cũ ghi: không có group_id, hostname.
	legacy := uuid.New()
	_, err = managementOwnerDB.ExecContext(ctx, `
		INSERT INTO agent_alert_outbox (occurrence_id, kind, machine_id, agent_id, occurred_at)
		VALUES ($1, 'agent.clone_suspected', $2, $3, clock_timestamp())`, legacy, machineID, newAgent)
	require.NoError(t, err)

	// Dòng hỏng, cũ hơn mọi dòng còn lại nên worker lấy nó đầu tiên.
	broken := uuid.New()
	_, err = managementOwnerDB.ExecContext(ctx, `
		INSERT INTO agent_alert_outbox (occurrence_id, kind, machine_id, agent_id, occurred_at, group_id, hostname)
		VALUES ($1, 'agent.unknown_kind', $2, $3, clock_timestamp() - interval '1 hour', $4, 'KT-05')`,
		broken, machineID, newAgent, groupID)
	require.NoError(t, err)
	t.Cleanup(func() { // Database dùng chung: không để dòng hỏng lại cho ca khác.
		_, err := managementOwnerDB.ExecContext(context.Background(), `DELETE FROM agent_alert_outbox WHERE occurrence_id = $1`, broken)
		require.NoError(t, err)
	})

	// Lab chỉ chạy gRPC. Khởi động service đầy đủ để worker gửi outbox.
	l.stopAgentManagement()
	broker := enrollmentAlertBroker(t)
	cfg := l.managementConfig
	cfg.KafkaBrokers = []string{broker}
	startEnrollmentAlertService(t, cfg)
	consumer, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		alertcontract.Topic: {0: kgo.NewOffset().AtStart()},
	}))
	require.NoError(t, err)
	t.Cleanup(consumer.Close)

	// Đọc tới khi đủ bốn bản tin của ca này; bỏ qua dòng tồn của ca khác.
	type sent struct {
		record  *kgo.Record
		message alertcontract.Message
	}
	byKind := map[string]sent{} // Khoá là tên cảnh báo; "cũ" cho dòng khuôn cũ.
	readCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for len(byKind) < 4 {
		batch := consumer.PollFetches(readCtx)
		require.NoError(t, batch.Err(), "mới đọc được %d trong 4 bản tin", len(byKind))
		for _, record := range batch.Records() {
			message, err := alertcontract.Decode(record)
			require.NoError(t, err)
			if message.OccurrenceID == legacy {
				byKind["cũ"] = sent{record, message}
				continue
			}
			for _, a := range message.Agents {
				if id := a.ID.String(); id == old.AgentID || id == newAgent {
					byKind[message.Title] = sent{record, message}
				}
			}
		}
	}

	for _, tc := range []struct {
		title  string // Tên cảnh báo hiện cho SOC (bảng ở 06.19 mục 3.2).
		agent  string // Bản cài phát sinh.
		field  string // Trường gộp.
		entity string // Giá trị của trường gộp.
	}{
		{"Agent mới đăng ký", old.AgentID, "edr.group_id", groupID.String()},
		{"Nghi Agent bị nhân bản", old.AgentID, "edr.agent_id", old.AgentID},
		{"Agent bị thay bằng bản cài mới", newAgent, "edr.machine_id", machineID},
	} {
		t.Run(tc.title, func(t *testing.T) {
			got, ok := byKind[tc.title]
			require.True(t, ok, "không thấy bản tin")
			require.NotEmpty(t, got.record.Headers, "phải là khuôn chung")
			require.Equal(t, got.message.AlertID.String(), string(got.record.Key))
			require.Equal(t, alertcontract.SourceSystem, got.message.Source)
			require.Len(t, got.message.Agents, 1)
			require.Equal(t, tc.agent, got.message.Agents[0].ID.String())
			require.Equal(t, groupID, got.message.Agents[0].GroupID)
			require.Equal(t, request.GetHost().GetHostname(), got.message.Agents[0].Hostname)
			require.Equal(t, []string{tc.field}, got.message.EntityFields)
			require.Equal(t, tc.entity, got.message.EntityValue)
		})
	}

	// Dòng của bản cũ đi theo khuôn cũ: không header, key là ID bản tin.
	got := byKind["cũ"]
	require.Empty(t, got.record.Headers)
	require.Equal(t, legacy.String(), string(got.record.Key))
	require.Len(t, got.message.Agents, 1)
	require.Equal(t, uuid.Nil, got.message.Agents[0].GroupID)

	// Dòng hỏng được bỏ qua chứ không bị đánh dấu đã gửi: người vận hành còn thấy nó.
	var published bool
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx,
		`SELECT published_at IS NOT NULL FROM agent_alert_outbox WHERE occurrence_id = $1`, broken).Scan(&published))
	require.False(t, published)
}
