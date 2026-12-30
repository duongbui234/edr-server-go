package agentmanagement

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// TestJoinedContentFragmentsDecodeAsOneMessage (06.20 ca 32): SQL ghép mảnh của bản với mảnh các lệnh rút bằng ||. Agent phải đọc
// ra đúng message như khi mã hoá một lần, với 0 tới 16 lệnh, kể cả khi không có bản nào để giao.
func TestJoinedContentFragmentsDecodeAsOneMessage(t *testing.T) {
	t.Parallel()
	manifest := bytes.Repeat([]byte{7}, 32)
	target, err := contentFragment("1.10.0", manifest, 1_800_000_000_123, 5*time.Minute)
	require.NoError(t, err)
	for _, orders := range []int{0, 1, 2, contract.MaxWithdrawals} {
		withdrawals := []*uplink.ContentWithdrawal{}
		for n := range orders {
			withdrawals = append(withdrawals, &uplink.ContentWithdrawal{AboveVersion: fmt.Sprintf("1.%d.0", n), Mark: int64(1000 - n)})
		}
		rest, err := marshalContent(&uplink.ContentTargetV1{Withdrawals: withdrawals})
		require.NoError(t, err)

		whole := &uplink.ContentTargetV1{Version: "1.10.0", ManifestSha256: manifest, Mark: 1_800_000_000_123, JitterSeconds: 300, Withdrawals: withdrawals}
		got := &uplink.ContentTargetV1{}
		require.NoError(t, proto.Unmarshal(append(bytes.Clone(target), rest...), got))
		require.True(t, proto.Equal(whole, got), "%d lệnh rút: %v", orders, got)
		alone := &uplink.ContentTargetV1{}
		require.NoError(t, proto.Unmarshal(rest, alone))
		require.True(t, proto.Equal(&uplink.ContentTargetV1{Withdrawals: withdrawals}, alone))
	}
}

// TestCleanContentStatus (06.20 mục 26.2): từng giá trị vô lý bị bỏ riêng, phần còn lại của Status vẫn ghi.
func TestCleanContentStatus(t *testing.T) {
	t.Parallel()
	received := time.UnixMilli(1_800_000_000_000)
	const lastMark = 1_800_000_000_000
	twoDays := received.Add(48 * time.Hour).UnixMilli()
	tests := []struct {
		name    string
		content *uplink.ContentStatus
		last    int64
		seen    int64 // Dấu lớn nhất đã thấy phải ghi; -1 là NULL.
		version string
		known   bool // Cột content_version khác NULL.
		ignored []string
	}{
		{"không có phần này", nil, lastMark, -1, "", false, nil},
		{"chưa có bộ nhận diện", &uplink.ContentStatus{}, lastMark, 0, "", true, nil},
		{"đúng giới hạn hai ngày", &uplink.ContentStatus{LoadedVersion: "1.0.0", SeenMark: twoDays}, lastMark, twoDays, "1.0.0", true, []string{contentIgnoredNewer}},
		{"quá hai ngày", &uplink.ContentStatus{LoadedVersion: "1.0.0", SeenMark: twoDays + 1}, lastMark, -1, "1.0.0", true, []string{contentIgnoredFuture}},
		{"dấu cấp lúc đồng hồ chạy nhanh", &uplink.ContentStatus{LoadedVersion: "1.0.0", SeenMark: twoDays + 1}, twoDays + 1, twoDays + 1, "1.0.0", true, nil},
		{"cả hai dấu vô lý", &uplink.ContentStatus{LoadedVersion: "1.0.0", ActedMark: math.MaxInt64, SeenMark: math.MaxInt64}, lastMark, -1, "1.0.0", true,
			[]string{contentIgnoredFuture, contentIgnoredFuture}},
		{"phiên bản sai khuôn", &uplink.ContentStatus{LoadedVersion: "1.0", SeenMark: 5}, lastMark, 5, "", false, []string{contentIgnoredVersion}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ignored := cleanContentStatus(tt.content, received, tt.last)
			require.Equal(t, tt.ignored, ignored)
			require.Equal(t, tt.known, got.version.Valid)
			require.Equal(t, tt.version, got.version.String)
			require.Equal(t, tt.seen >= 0, got.seen.Valid)
			if got.seen.Valid {
				require.Equal(t, tt.seen, got.seen.Int64)
			}
			require.Empty(t, got.failedVersion)
		})
	}
	// Mọi lý do Agent biết đều có mã riêng; lý do của Agent mới hơn thành other và được đếm.
	reasons := map[int32]string{99: "lý do của Agent mới hơn"}
	maps.Copy(reasons, uplink.ContentFailure_name)
	for number, name := range reasons {
		failed, ignored := cleanContentStatus(&uplink.ContentStatus{FailedVersion: "1.0.0", FailedMark: 9, Failure: uplink.ContentFailure(number), Detail: []byte("a\x00b")}, received, lastMark)
		require.Equal(t, []any{"1.0.0", int64(9)}, []any{failed.failedVersion, failed.failedMark}, name)
		require.NotContains(t, failed.detail.String, "\x00")
		unknown := number == 0 || number == 99
		require.Equal(t, unknown, failed.failure == contract.ContentFailureOther, name)
		require.Equal(t, unknown, len(ignored) == 1, name)
	}
}
