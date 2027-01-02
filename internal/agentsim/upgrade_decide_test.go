package agentsim

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Tên ngắn cho các trạng thái, để bảng ca đọc được trên một dòng.
const (
	stateWaiting     = uplinkv1.UpgradeState_UPGRADE_STATE_WAITING
	stateDownloading = uplinkv1.UpgradeState_UPGRADE_STATE_DOWNLOADING
	stateRestarting  = uplinkv1.UpgradeState_UPGRADE_STATE_RESTARTING
	stateFailed      = uplinkv1.UpgradeState_UPGRADE_STATE_FAILED
	stateHeld        = uplinkv1.UpgradeState_UPGRADE_STATE_HELD
	failedStorage    = uplinkv1.UpgradeFailure_UPGRADE_FAILURE_STORAGE
)

// half là nguồn số ngẫu nhiên cố định: giờ bắt đầu nằm đúng giữa khoảng rải.
func half() float64 { return 0.5 }

// decideNow là giờ của Máy trong các bài thử quyết định.
var decideNow = time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)

// contentOf mã hoá một đích đủ trường; target chỉ cần các trường mà ca quan tâm.
func contentOf(t *testing.T, target *uplinkv1.AgentVersionV1) []byte {
	t.Helper()
	if target.GetVersion() != "" && target.GetManifestSha256() == nil {
		target.ManifestSha256 = make([]byte, 32)
	}
	content, err := proto.Marshal(target)
	require.NoError(t, err)
	return content
}

// Mỗi luật của mục 8.2 và hai phép so của mục 10, trên Máy đang chạy 1.1.0.
func TestUpgradeDecision(t *testing.T) {
	const jitter = 600 // Giây; số ngẫu nhiên cố định là 0,5 nên lịch mới bắt đầu sau 5 phút.
	later := decideNow.Add(5 * time.Minute).UnixMilli()
	schedule := func(version string, retryAt, startAt int64) *upgradeSchedule {
		return &upgradeSchedule{Version: version, RetryAt: retryAt, StartAt: startAt}
	}
	for name, tc := range map[string]struct {
		before upgradeProgress
		target *uplinkv1.AgentVersionV1
		trial  bool
		want   upgradeProgress // Content được bỏ qua khi so.
		said   []uplinkv1.UpgradeState
	}{
		"đích cao hơn thì chọn giờ ngẫu nhiên trong khoảng rải": {
			target: &uplinkv1.AgentVersionV1{Version: "1.2.0", JitterSeconds: jitter, DecidedAtUnixMs: 7},
			want:   upgradeProgress{SeenAt: 7, Schedule: schedule("1.2.0", 0, later)},
		},
		"nhận lại cùng đích thì giữ giờ cũ": {
			before: upgradeProgress{Schedule: schedule("1.2.0", 0, 123), Task: &upgradeTask{Version: "1.2.0", State: stateDownloading}},
			target: &uplinkv1.AgentVersionV1{Version: "1.2.0", JitterSeconds: jitter},
			want:   upgradeProgress{Schedule: schedule("1.2.0", 0, 123), Task: &upgradeTask{Version: "1.2.0", State: stateDownloading}},
		},
		"đang tải mà đích đổi thì bỏ và báo Đang chờ": {
			before: upgradeProgress{Schedule: schedule("1.2.0", 0, 123), Task: &upgradeTask{Version: "1.2.0", State: stateDownloading}},
			target: &uplinkv1.AgentVersionV1{Version: "1.3.0", JitterSeconds: jitter},
			want:   upgradeProgress{Schedule: schedule("1.3.0", 0, later), Task: &upgradeTask{Version: "1.2.0", State: stateWaiting}},
			said:   []uplinkv1.UpgradeState{stateWaiting},
		},
		"hết đích thì bỏ việc đang làm": {
			before: upgradeProgress{Schedule: schedule("1.2.0", 0, 123)},
			target: &uplinkv1.AgentVersionV1{DecidedAtUnixMs: 9},
			want:   upgradeProgress{SeenAt: 9, Task: &upgradeTask{Version: "1.2.0", State: stateWaiting}},
			said:   []uplinkv1.UpgradeState{stateWaiting},
		},
		"đã ở đích thì coi dấu xác nhận hạ là đã dùng": {
			before: upgradeProgress{Task: &upgradeTask{Version: "1.1.0", State: stateDownloading}},
			target: &uplinkv1.AgentVersionV1{Version: "1.1.0", DowngradeConfirmedAtUnixMs: 40},
			want:   upgradeProgress{UsedConfirmAt: 40},
		},
		"đích thấp hơn mà không có dấu thì giữ bản đang chạy": {
			before: upgradeProgress{Schedule: schedule("1.0.0", 0, 123), Task: &upgradeTask{Version: "1.0.0", State: stateDownloading}},
			target: &uplinkv1.AgentVersionV1{Version: "1.0.0"},
			want:   upgradeProgress{Task: &upgradeTask{Version: "1.0.0", State: stateHeld}},
			said:   []uplinkv1.UpgradeState{stateHeld},
		},
		"dấu xác nhận đã dùng thì không hạ nữa": {
			before: upgradeProgress{Content: []byte{}, UsedConfirmAt: 40},
			target: &uplinkv1.AgentVersionV1{Version: "1.0.0", DowngradeConfirmedAtUnixMs: 40, DecidedAtUnixMs: 40},
			want:   upgradeProgress{SeenAt: 40, UsedConfirmAt: 40, Task: &upgradeTask{Version: "1.0.0", State: stateHeld}},
			said:   []uplinkv1.UpgradeState{stateHeld},
		},
		"đã thấy quyết định mới hơn dấu thì không hạ": {
			before: upgradeProgress{Content: []byte{}, SeenAt: 50},
			target: &uplinkv1.AgentVersionV1{Version: "1.0.0", DowngradeConfirmedAtUnixMs: 40, DecidedAtUnixMs: 30},
			want:   upgradeProgress{SeenAt: 50, Task: &upgradeTask{Version: "1.0.0", State: stateHeld}},
			said:   []uplinkv1.UpgradeState{stateHeld},
		},
		"dấu còn dùng được thì hạ": {
			before: upgradeProgress{Content: []byte{}, SeenAt: 30},
			target: &uplinkv1.AgentVersionV1{Version: "1.0.0", JitterSeconds: jitter, DowngradeConfirmedAtUnixMs: 40, DecidedAtUnixMs: 40},
			want:   upgradeProgress{SeenAt: 40, Schedule: schedule("1.0.0", 0, later)},
		},
		"nội dung đầu tiên mang sẵn dấu thì dấu coi như đã dùng": {
			target: &uplinkv1.AgentVersionV1{Version: "1.0.0", DowngradeConfirmedAtUnixMs: 40, DecidedAtUnixMs: 40},
			want:   upgradeProgress{SeenAt: 40, UsedConfirmAt: 40, Task: &upgradeTask{Version: "1.0.0", State: stateHeld}},
			said:   []uplinkv1.UpgradeState{stateHeld},
		},
		"phiên bản đã lỗi thì báo lại lý do cũ": {
			before: upgradeProgress{Failed: []failedVersion{{Version: "1.2.0", RetryAt: 5, Failure: failedStorage, Detail: "hết chỗ"}}},
			target: &uplinkv1.AgentVersionV1{Version: "1.2.0", RetryAtUnixMs: 5},
			want: upgradeProgress{
				Failed: []failedVersion{{Version: "1.2.0", RetryAt: 5, Failure: failedStorage, Detail: "hết chỗ"}},
				Task:   &upgradeTask{Version: "1.2.0", RetryAt: 5, State: stateFailed, Failure: failedStorage, Detail: "hết chỗ"},
			},
			said: []uplinkv1.UpgradeState{stateFailed},
		},
		"bấm Thử lại thì bắt đầu ngay": {
			before: upgradeProgress{
				Failed: []failedVersion{{Version: "1.2.0", RetryAt: 5, Failure: failedStorage}},
				Task:   &upgradeTask{Version: "1.2.0", RetryAt: 5, State: stateFailed, Failure: failedStorage},
			},
			target: &uplinkv1.AgentVersionV1{Version: "1.2.0", RetryAtUnixMs: 6, JitterSeconds: jitter},
			want: upgradeProgress{
				Failed:   []failedVersion{{Version: "1.2.0", RetryAt: 5, Failure: failedStorage}},
				Schedule: schedule("1.2.0", 6, decideNow.UnixMilli()),
				Task:     &upgradeTask{Version: "1.2.0", RetryAt: 6, State: stateWaiting},
			},
		},
		"đang được phép cài thì chỉ cất nội dung": {
			before: upgradeProgress{Schedule: schedule("1.2.0", 0, 123), Task: &upgradeTask{Version: "1.2.0", State: stateRestarting, InstallAttempts: 1}},
			target: &uplinkv1.AgentVersionV1{Version: "1.3.0", DecidedAtUnixMs: 9},
			want: upgradeProgress{SeenAt: 9, Schedule: schedule("1.2.0", 0, 123),
				Task: &upgradeTask{Version: "1.2.0", State: stateRestarting, InstallAttempts: 1}},
		},
		"đang chạy thử thì chỉ cất nội dung": {
			trial:  true,
			target: &uplinkv1.AgentVersionV1{Version: "1.3.0", DecidedAtUnixMs: 9},
			want:   upgradeProgress{SeenAt: 9},
		},
	} {
		t.Run(name, func(t *testing.T) {
			content := contentOf(t, tc.target)
			got, notices := tc.before.receive(content, tc.target).decide(packagecontract.Version{1, 1, 0}, tc.trial, decideNow, half)
			require.Equal(t, content, got.Content)
			got.Content = nil
			tc.want.Content = nil
			require.Equal(t, tc.want, got)
			var said []uplinkv1.UpgradeState
			for _, status := range notices {
				said = append(said, status.GetState())
			}
			require.Equal(t, tc.said, said)
		})
	}
}

// Nội dung sai khuôn bị từ chối trước khi Agent làm gì với nó.
func TestAgentVersionMustBeWellFormed(t *testing.T) {
	for name, content := range map[string][]byte{
		"không phải protobuf": {0xff},
		"không đủ ba số":      contentOf(t, &uplinkv1.AgentVersionV1{Version: "1.2"}),
		"mã nội dung ngắn":    contentOf(t, &uplinkv1.AgentVersionV1{Version: "1.2.0", ManifestSha256: []byte{1}}),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parseAgentVersion(content)
			require.Error(t, err)
		})
	}
}

// Agent chỉ nhớ một số phiên bản đã lỗi; đầy thì quên bản lỗi lâu nhất.
func TestFailedVersionListIsBounded(t *testing.T) {
	var p upgradeProgress
	for minor := range uint32(maxFailedVersions + 2) {
		p = p.failed(packagecontract.Version{2, minor, 0}.String(), 0, failedStorage, "")
	}
	require.Len(t, p.Failed, maxFailedVersions)
	require.Equal(t, "2.2.0", p.Failed[0].Version)
	require.Equal(t, "2.17.0", p.Failed[maxFailedVersions-1].Version)
}

// Giờ bắt đầu được chọn lại khi đồng hồ của Máy vừa bị chỉnh lùi (ca 31f) hay Máy vừa ngủ qua giờ đó (ca 35), và chỉ khi đó.
func TestScheduleReview(t *testing.T) {
	const jitter = 30 * time.Minute
	for name, tc := range map[string]struct {
		start  time.Duration // Giờ bắt đầu so với hiện tại.
		asked  time.Duration // Lần hỏi kế tiếp đã hẹn so với hiện tại; 0 là chưa hỏi lần nào.
		jitter time.Duration
		want   time.Duration // Giờ bắt đầu sau khi xem lại.
		moved  bool
	}{
		"chưa tới giờ":                               {start: 10 * time.Minute, jitter: jitter, want: 10 * time.Minute},
		"vừa tới giờ":                                {start: -time.Minute, jitter: jitter, want: -time.Minute},
		"đồng hồ từng chạy trước 60 ngày":            {start: 60 * 24 * time.Hour, jitter: jitter, want: 15 * time.Minute, moved: true},
		"ngủ qua giờ":                                {start: -10 * time.Hour, jitter: jitter, want: 150 * time.Second, moved: true},
		"ngủ qua giờ, khoảng rải ngắn hơn 5 phút":    {start: -10 * time.Hour, jitter: 10 * time.Second, want: 5 * time.Second, moved: true},
		"đang chờ hỏi lại sau khi bị từ chối":        {start: -time.Hour, asked: time.Minute, jitter: jitter, want: -time.Hour},
		"ngủ qua cả lần hỏi lại":                     {start: -time.Hour, asked: -30 * time.Minute, jitter: jitter, want: 150 * time.Second, moved: true},
		"server bỏ khoảng rải thì không chờ thêm gì": {start: time.Minute, want: 0, moved: true},
	} {
		t.Run(name, func(t *testing.T) {
			var asked time.Time
			if tc.asked != 0 {
				asked = decideNow.Add(tc.asked)
			}
			s := upgradeSchedule{Version: "1.2.0", RetryAt: 3, StartAt: decideNow.Add(tc.start).UnixMilli()}
			got, moved := s.review(decideNow, asked, tc.jitter, half)
			require.Equal(t, tc.moved, moved)
			require.Equal(t, upgradeSchedule{Version: "1.2.0", RetryAt: 3, StartAt: decideNow.Add(tc.want).UnixMilli()}, got)
		})
	}
}
