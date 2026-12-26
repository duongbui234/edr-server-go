package agentcommandcontract

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/recordcontract"
)

// TestClassify kiểm bên đọc chỉ nhận đúng header bên ghi gắn, và mỗi kiểu sai
// ra đúng mã để số đo phân biệt được.
func TestClassify(t *testing.T) {
	t.Parallel()
	pair := func(name, version string) []kgo.RecordHeader {
		return recordcontract.Type{Name: name, Version: version}.Headers()
	}
	for name, tc := range map[string]struct {
		headers []kgo.RecordHeader
		want    string
	}{
		"đúng hợp đồng":       {ResultHeaders(), ""},
		"thiếu cả hai":        {nil, recordcontract.ErrorMissingHeader},
		"thiếu phiên bản":     {ResultHeaders()[:1], recordcontract.ErrorMissingHeader},
		"loại của topic khác": {pair("status", "1"), recordcontract.ErrorUnknownType},
		"phiên bản lạ":        {pair("command-result", "2"), recordcontract.ErrorUnsupportedVersion},
		"lặp header":          {append(ResultHeaders(), ResultHeaders()[0]), recordcontract.ErrorDuplicateHeader},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, Classify(tc.headers))
		})
	}
}

// TestValidate kiểm phần Gateway điền: thiếu hoặc sai một trường là bản tin
// hỏng, còn nội dung Agent gửi thì không bị xét ở đây.
func TestValidate(t *testing.T) {
	t.Parallel()
	valid := &amv1.AgentCommandResult{
		GatewayInstanceId: "gw-1",
		Session: &amv1.SessionRef{
			AgentId:   "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05",
			SessionId: "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17",
		},
		InstallId:        "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90",
		QueueEpoch:       make([]byte, 16),
		RecordSeq:        1,
		ReceivedAtUnixMs: 1,
		Result:           &uplinkv1.CommandResultItemV1{CommandId: "không phải UUID"},
	}
	require.NoError(t, Validate(valid))
	for name, breakIt := range map[string]func(*amv1.AgentCommandResult){
		"gateway trống":  func(r *amv1.AgentCommandResult) { r.GatewayInstanceId = "" },
		"agent chữ hoa":  func(r *amv1.AgentCommandResult) { r.Session.AgentId = "0B9E6C1E-52A0-4C58-8A53-0D3A8F6B1C05" },
		"thiếu phiên":    func(r *amv1.AgentCommandResult) { r.Session.SessionId = "" },
		"thiếu bản cài":  func(r *amv1.AgentCommandResult) { r.InstallId = "" },
		"epoch ngắn":     func(r *amv1.AgentCommandResult) { r.QueueEpoch = r.QueueEpoch[:15] },
		"số bản ghi 0":   func(r *amv1.AgentCommandResult) { r.RecordSeq = 0 },
		"thiếu giờ nhận": func(r *amv1.AgentCommandResult) { r.ReceivedAtUnixMs = 0 },
		"thiếu nội dung": func(r *amv1.AgentCommandResult) { r.Result = nil },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			broken := proto.CloneOf(valid)
			breakIt(broken)
			require.Error(t, Validate(broken))
		})
	}
}
