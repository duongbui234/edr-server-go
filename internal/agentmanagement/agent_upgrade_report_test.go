package agentmanagement

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// TestCleanUpgradeReportKeepsOnlyWhatTheTableAccepts (06.21 mục 7.2 dòng đầu; mục 18, ca 15): Agent gửi gì cũng không làm
// lỗi. Phiên bản sai khuôn và trạng thái lạ thì bỏ cả báo cáo; lý do lạ thành "other"; detail được cắt.
func TestCleanUpgradeReportKeepsOnlyWhatTheTableAccepts(t *testing.T) {
	t.Parallel()
	failed := uplink.UpgradeState_UPGRADE_STATE_FAILED
	for _, c := range []struct {
		name    string
		in      *uplink.UpgradeStatus
		ignored string // Rỗng là giữ.
		reason  string // Lý do sau khi làm sạch.
	}{
		{"thiếu cả message", nil, upgradeIgnoredVersion, ""},
		{"thiếu phiên bản", &uplink.UpgradeStatus{State: failed}, upgradeIgnoredVersion, ""},
		{"phiên bản không phải ba số", &uplink.UpgradeStatus{Version: "0.0.0-sim", State: failed}, upgradeIgnoredVersion, ""},
		{"phiên bản có byte NUL", &uplink.UpgradeStatus{Version: "1.0.0\x00", State: failed}, upgradeIgnoredVersion, ""},
		{"số quá sáu chữ số", &uplink.UpgradeStatus{Version: "1.0.1000000", State: failed}, upgradeIgnoredVersion, ""},
		{"trạng thái rỗng", &uplink.UpgradeStatus{Version: "1.1.0"}, upgradeIgnoredState, ""},
		{"trạng thái của Agent mới hơn", &uplink.UpgradeStatus{Version: "1.1.0", State: 99}, upgradeIgnoredState, ""},
		{"lý do biết", &uplink.UpgradeStatus{Version: "1.1.0", State: failed, Failure: uplink.UpgradeFailure_UPGRADE_FAILURE_STORAGE}, "", contract.UpgradeReasonStorage},
		{"lý do vắng", &uplink.UpgradeStatus{Version: "1.1.0", State: failed}, "", contract.UpgradeReasonOther},
		{"lý do lạ", &uplink.UpgradeStatus{Version: "1.1.0", State: failed, Failure: 99}, "", contract.UpgradeReasonOther},
		// Lý do gửi kèm trạng thái khác FAILED không được ghi: CHECK của bảng chỉ cho lý do ở dòng failed.
		{"lý do kèm trạng thái khác", &uplink.UpgradeStatus{Version: "1.1.0", State: uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING,
			Failure: uplink.UpgradeFailure_UPGRADE_FAILURE_STORAGE, Detail: []byte("x")}, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, ignored := cleanUpgradeReport(c.in, true)
			require.Equal(t, c.ignored, ignored)
			require.Equal(t, c.reason, got.reason)
			if ignored != "" {
				require.Zero(t, got, "báo cáo bị bỏ thì không còn gì để ghi")
				return
			}
			require.True(t, got.hello)
			require.Equal(t, got.state == failed && len(c.in.GetDetail()) > 0, got.detail.Valid)
		})
	}

	got, ignored := cleanUpgradeReport(&uplink.UpgradeStatus{Version: "1.1.0", State: failed, Detail: []byte("a\x00" + strings.Repeat("ế", 5000))}, false)
	require.Empty(t, ignored)
	require.LessOrEqual(t, len([]rune(got.detail.String)), 1000, "trần của cột detail")
	require.NotContains(t, got.detail.String, "\x00")
}

// TestDecideUpgradeFollowsTheTable (06.21 mục 7.2; mục 18, ca 14) đi từng dòng của bảng, cả thứ tự giữa các dòng.
func TestDecideUpgradeFollowsTheTable(t *testing.T) {
	t.Parallel()
	const (
		waiting     = uplink.UpgradeState_UPGRADE_STATE_WAITING
		downloading = uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING
		restarting  = uplink.UpgradeState_UPGRADE_STATE_RESTARTING
		failed      = uplink.UpgradeState_UPGRADE_STATE_FAILED
		held        = uplink.UpgradeState_UPGRADE_STATE_HELD
	)
	ready := upgradeSituation{target: true, sendable: true, reach: true} // Đích gửi được, Agent chạy bản thấp hơn.
	stopped := upgradeSituation{target: true, reach: true}               // Vẫn là đích nhưng bị ngừng, hoặc gói đã mất.
	other := upgradeSituation{sendable: true, reach: true}               // Đích đã đổi sang phiên bản khác.
	row := func(state string) upgradeProgress { return upgradeProgress{state: state} }
	broken := func(reason string, counted bool) upgradeProgress {
		return upgradeProgress{state: contract.UpgradeFailed, reason: reason, counted: counted}
	}
	nothing := upgradeDecision{}
	write := func(state string) upgradeDecision { return upgradeDecision{state: state} }
	allow := func(state string) upgradeDecision { return upgradeDecision{state: state, proceed: true} }
	for _, c := range []struct {
		name   string
		report upgradeReport
		row    upgradeProgress
		now    upgradeSituation
		want   upgradeDecision
	}{
		{"không phải đích, chưa có dòng", upgradeReport{state: downloading}, row(""), other, nothing},
		{"không phải đích, chưa có dòng, báo lỗi", upgradeReport{state: failed}, row(""), other, nothing},
		{"đang chạy đúng bản đó", upgradeReport{state: failed}, row(contract.UpgradeRestarting), upgradeSituation{running: true, target: true, sendable: true}, nothing},
		{"nói về lần thử cũ", upgradeReport{state: failed, retryAt: 4}, upgradeProgress{state: contract.UpgradeWaiting, retryAt: 5}, ready, nothing},
		{"đúng lần thử lại", upgradeReport{state: downloading, retryAt: 5}, upgradeProgress{state: contract.UpgradeWaiting, retryAt: 5}, ready, allow(contract.UpgradeDownloading)},

		{"chờ, chưa có dòng", upgradeReport{state: waiting}, row(""), ready, write(contract.UpgradeWaiting)},
		{"chờ không đè lên lỗi", upgradeReport{state: waiting}, broken(contract.UpgradeReasonStorage, true), ready, nothing},
		{"bỏ việc của đích cũ", upgradeReport{state: waiting}, row(contract.UpgradeDownloading), other, write(contract.UpgradeWaiting)},
		{"không chịu hạ", upgradeReport{state: held}, row(contract.UpgradeDownloading), ready, write(upgradeStoredHeld)},
		{"không chịu hạ không đè lên lỗi", upgradeReport{state: held}, broken(contract.UpgradeReasonOther, false), ready, nothing},
		{"Hello nói không chịu hạ, chưa có dòng", upgradeReport{state: held, hello: true}, row(""), ready, write(upgradeStoredHeld)},
		{"Hello nói không chịu hạ, đã có dòng", upgradeReport{state: held, hello: true}, row(contract.UpgradeWaiting), ready, nothing},

		{"lỗi của bước đã cho phép", upgradeReport{state: failed}, row(contract.UpgradeDownloading), ready, upgradeDecision{state: contract.UpgradeFailed, counted: true}},
		{"lỗi lúc cài khi đích đã đổi", upgradeReport{state: failed}, row(contract.UpgradeRestarting), other, upgradeDecision{state: contract.UpgradeFailed, counted: true}},
		{"lỗi cũ Agent kể lại", upgradeReport{state: failed, hello: true}, row(""), ready, write(contract.UpgradeFailed)},
		{"lỗi khi chưa được phép", upgradeReport{state: failed}, row(contract.UpgradeWaiting), ready, write(contract.UpgradeFailed)},
		{"báo lại lỗi đã đếm", upgradeReport{state: failed}, broken(contract.UpgradeReasonSilent, true), ready, upgradeDecision{state: contract.UpgradeFailed, counted: true}},
		{"báo lại lỗi không đếm", upgradeReport{state: failed}, broken(contract.UpgradeReasonOther, false), ready, write(contract.UpgradeFailed)},
		{"quay về sau khi đã lên", upgradeReport{state: failed, hello: true}, upgradeProgress{state: upgradeStoredUpgraded, counted: true}, ready, upgradeDecision{state: contract.UpgradeFailed, counted: true}},

		{"Hello đang cài, dòng đang cài", upgradeReport{state: restarting, hello: true}, row(contract.UpgradeRestarting), ready, nothing},
		{"Hello đang cài, phiên bản vừa bị ngừng", upgradeReport{state: restarting, hello: true}, row(contract.UpgradeWaiting), stopped, write(contract.UpgradeRestarting)},
		{"Hello đang cài, đích vừa đổi", upgradeReport{state: restarting, hello: true}, row(contract.UpgradeWaiting), other, write(contract.UpgradeRestarting)},
		{"Hello đang cài, từng bị tính im lặng", upgradeReport{state: restarting, hello: true}, broken(contract.UpgradeReasonSilent, true), ready, write(contract.UpgradeRestarting)},
		{"Hello đang cài, dòng lỗi khác", upgradeReport{state: restarting, hello: true}, broken(contract.UpgradeReasonStartFailed, true), ready, nothing},

		{"xin tải, chưa có dòng", upgradeReport{state: downloading}, row(""), ready, allow(contract.UpgradeDownloading)},
		{"xin tải lại sau khi nối lại", upgradeReport{state: downloading}, row(contract.UpgradeRestarting), ready, allow(contract.UpgradeDownloading)},
		{"xin cài", upgradeReport{state: restarting}, row(contract.UpgradeDownloading), ready, allow(contract.UpgradeRestarting)},
		{"xin tải lại sau lỗi thường", upgradeReport{state: downloading}, broken(contract.UpgradeReasonPackageInvalid, true), ready, nothing},
		{"xin tải lại sau im lặng còn đếm", upgradeReport{state: downloading}, broken(contract.UpgradeReasonSilent, true), ready, allow(contract.UpgradeDownloading)},
		{"xin tải lại sau im lặng đã bỏ đếm", upgradeReport{state: downloading}, broken(contract.UpgradeReasonSilent, false), ready, nothing},
		{"xin cài lúc phiên bản bị ngừng", upgradeReport{state: restarting}, row(contract.UpgradeDownloading), stopped, write(contract.UpgradeWaiting)},
		{"xin tải lúc phiên bản bị ngừng, chưa có dòng", upgradeReport{state: downloading}, row(""), stopped, nothing},
		{"xin tải phiên bản không còn là đích", upgradeReport{state: downloading}, row(contract.UpgradeDownloading), other, write(contract.UpgradeWaiting)},
		{"xin hạ mà không có xác nhận", upgradeReport{state: downloading}, row(upgradeStoredHeld), upgradeSituation{target: true, sendable: true}, nothing},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, c.want, decideUpgrade(c.report, c.row, c.now))
		})
	}
}
