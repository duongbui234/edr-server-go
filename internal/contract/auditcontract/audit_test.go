package auditcontract_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	contract "github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
)

// validBody là thân một bản tin đúng khuôn, như to_jsonb của PostgreSQL dựng:
// giờ kèm độ lệch múi giờ, cột rỗng là null.
const validBody = `{"id":"0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f","occurred_at":"2026-12-24T10:00:00+07:00",
	"service":"agent-management","event_type":"enrollment","actor_type":"operator","actor_id":"1000","actor_ip":null,
	"agent_id":null,"action":"token.create","object_type":"token","object_id":"t-1","outcome":"success",
	"reason_code":null,"operation_reason":null,"request_id":"0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e60","details":null,
	"cot_moi":"ban cu bo qua"}`

// TestDecodeReadsRecord: thân do NewRecord gửi đi đọc lại được đủ trường.
func TestDecodeReadsRecord(t *testing.T) {
	id := uuid.MustParse("0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f")
	message := contract.NewRecord(id, []byte(validBody))
	require.Equal(t, contract.Topic, message.Topic)
	require.Equal(t, id.String(), string(message.Key))

	got, err := contract.Decode(message)
	require.NoError(t, err)
	require.Equal(t, id, got.ID)
	require.True(t, got.OccurredAt.Equal(time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)))
	require.Equal(t, "agent-management", got.Service)
	require.Equal(t, "1000", *got.ActorID)
	require.Nil(t, got.ActorIP)
	require.Nil(t, got.Details, "details null trong JSON phải thành nil")
}

// TestDecodeKeepsDetails: details giữ nguyên JSON.
func TestDecodeKeepsDetails(t *testing.T) {
	body := strings.Replace(validBody, `"details":null`, `"details":{"rows":3}`, 1)
	got, err := contract.Decode(contract.NewRecord(uuid.New(), []byte(body)))
	require.NoError(t, err)
	require.JSONEq(t, `{"rows":3}`, string(got.Details))
}

// TestDecodeRejectsBadMessages: mỗi bản tin sai trả RecordError có mã cố định.
func TestDecodeRejectsBadMessages(t *testing.T) {
	// replaced trả bản tin đúng khuôn sau khi thay old bằng new trong thân.
	replaced := func(old, new string) *kgo.Record {
		require.Contains(t, validBody, old)
		return contract.NewRecord(uuid.New(), []byte(strings.Replace(validBody, old, new, 1)))
	}
	noHeader := contract.NewRecord(uuid.New(), []byte(validBody))
	noHeader.Headers = nil
	wrongKind := contract.NewRecord(uuid.New(), []byte(validBody))
	wrongKind.Headers[0].Value = []byte("khac")
	for _, tt := range []struct {
		name    string
		message *kgo.Record
		code    string
	}{
		{"thiếu header", noHeader, contract.CodeKind},
		{"loại lạ", wrongKind, contract.CodeKind},
		{"JSON hỏng", contract.NewRecord(uuid.New(), []byte(`{"id":`)), contract.CodeJSON},
		{"id không phải UUID", replaced(`"id":"0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f"`, `"id":"x"`), contract.CodeJSON},
		{"thiếu id", replaced(`"id":"0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f",`, ``), contract.CodeField},
		{"thiếu giờ", replaced(`"occurred_at":"2026-12-24T10:00:00+07:00",`, ``), contract.CodeField},
		{"hành động rỗng", replaced(`"action":"token.create"`, `"action":""`), contract.CodeField},
		{"thiếu request_id", replaced(`"request_id":"0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e60",`, ``), contract.CodeField},
		// identity-access không gửi qua topic, nên bản tin mang tên đó là giả.
		{"service giả identity-access", replaced(`"service":"agent-management"`, `"service":"identity-access"`), contract.CodeService},
		{"service lạ", replaced(`"service":"agent-management"`, `"service":"ai-do"`), contract.CodeService},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := contract.Decode(tt.message)
			bad, ok := errors.AsType[*contract.RecordError](err)
			require.Truef(t, ok, "muốn RecordError, có %v", err)
			require.Equal(t, tt.code, bad.Code)
		})
	}
}

// TestDecodeAcceptsEverySender: đúng bảy nơi được gửi qua topic.
func TestDecodeAcceptsEverySender(t *testing.T) {
	for _, service := range []string{"agent-management", "detection-engine", "alert-management", "event-search", "integration-service", "update-service", "edr-dlq"} {
		var body map[string]any
		require.NoError(t, json.Unmarshal([]byte(validBody), &body))
		body["service"] = service
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		_, err = contract.Decode(contract.NewRecord(uuid.New(), raw))
		require.NoError(t, err, service)
	}
}
