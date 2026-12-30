package agentmanagement

import (
	"bytes"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// TestConcatenatedFragmentsDecodeLikeOneMessage (06.21 mục 18, ca 6): SQL nối các mảnh đã mã hoá theo đúng thứ tự của
// agentVersionJoin. Với mọi tổ hợp có và không có đích, xác nhận hạ, lần thử lại, Agent giải ra đúng message như khi
// server mã hoá một lần.
func TestConcatenatedFragmentsDecodeLikeOneMessage(t *testing.T) {
	const jitter = 30 * time.Minute
	decided := time.Date(2027, 1, 12, 2, 0, 0, 123_000_000, time.UTC)
	manifest := bytes.Repeat([]byte{7}, 32)
	tests := []struct {
		name                            string // Tên tổ hợp.
		hasTarget, hasConfirm, hasRetry bool   // Phần nào có mặt; xác nhận và thử lại chỉ đi cùng một đích.
	}{
		{name: "chỉ có lúc quyết định"},
		{name: "có đích", hasTarget: true},
		{name: "đích kèm xác nhận hạ", hasTarget: true, hasConfirm: true},
		{name: "đích kèm lần thử lại", hasTarget: true, hasRetry: true},
		{name: "đích kèm cả hai", hasTarget: true, hasConfirm: true, hasRetry: true},
	}
	// part mã hoá một mảnh như cột đã lưu.
	part := func(t *testing.T, in *uplink.AgentVersionV1) []byte {
		t.Helper()
		out, err := marshalFragment(in)
		require.NoError(t, err)
		return out
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := &uplink.AgentVersionV1{DecidedAtUnixMs: decided.UnixMilli()}
			content, err := decidedFragment(sql.NullTime{Time: decided, Valid: true})
			require.NoError(t, err)
			if tt.hasTarget {
				target, err := targetFragment("1.10.0", jitter)
				require.NoError(t, err)
				want.Version, want.JitterSeconds, want.ManifestSha256 = "1.10.0", 1800, manifest
				content = append(content, target...)
				content = append(content, 0x12, 0x20) // Trường 2, 32 byte: đúng hai byte SQL ghép trước mã nội dung.
				content = append(content, manifest...)
			}
			if tt.hasConfirm {
				want.DowngradeConfirmedAtUnixMs = decided.UnixMilli() + 1
				content = append(content, part(t, &uplink.AgentVersionV1{DowngradeConfirmedAtUnixMs: want.DowngradeConfirmedAtUnixMs})...)
			}
			if tt.hasRetry {
				want.RetryAtUnixMs = decided.UnixMilli() + 2
				content = append(content, part(t, &uplink.AgentVersionV1{RetryAtUnixMs: want.RetryAtUnixMs})...)
			}
			got := &uplink.AgentVersionV1{}
			require.NoError(t, proto.Unmarshal(content, got))
			require.True(t, proto.Equal(want, got), "muốn %v, có %v", want, got)
		})
	}
}

// TestFragmentsAreEmptyWithoutADecision: CHECK của bảng đích đòi mảnh rỗng khi cột gốc rỗng, và cột không nhận NULL.
func TestFragmentsAreEmptyWithoutADecision(t *testing.T) {
	target, err := targetFragment("", time.Hour)
	require.NoError(t, err)
	require.NotNil(t, target)
	require.Empty(t, target)
	decided, err := decidedFragment(sql.NullTime{})
	require.NoError(t, err)
	require.NotNil(t, decided)
	require.Empty(t, decided)
}
