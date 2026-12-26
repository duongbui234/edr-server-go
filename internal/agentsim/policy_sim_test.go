package agentsim

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Mỗi vai của EDR_AGENT_SIM_POLICY làm đúng việc nó hứa khi nhận hai lịch liền nhau.
func TestSimulatedPolicyRoles(t *testing.T) {
	first, second := scheduleContent(t, "12:30", weekdays), scheduleContent(t, "02:00", []uint32{7})
	for _, tt := range []struct {
		mode     PolicyMode
		applied  []byte                 // Bản đang dùng sau hai lần nhận.
		failure  uplinkv1.PolicyFailure // Lý do trong báo cáo cuối.
		reported []bool                 // Báo cáo nào tới được server.
	}{
		{PolicyOn, second, noFailure, []bool{true, true}},
		{PolicyFailStorage, nil, storageFailure, []bool{true, true}},
		{PolicyFailEngine, nil, engineFailure, []bool{true, true}},
		{PolicyLoseReport, second, noFailure, []bool{false, true}},
		{PolicyNoReport, second, noFailure, []bool{false, false}},
	} {
		t.Run(string(tt.mode), func(t *testing.T) {
			support := SimulatedPolicy(tt.mode, time.UTC, nil, func() { t.Fatal("vai này không được dừng tiến trình") })
			l := newPolicyLab(t, filepath.Join(t.TempDir(), "agent.db"), *support)
			reports := []*uplinkv1.PolicyReport{l.update(1, sectionOf(scheduleSection, first)), l.update(2, sectionOf(scheduleSection, second))}
			for i, want := range tt.reported {
				require.Equal(t, want, reports[i] != nil, "báo cáo %d", i+1)
			}
			statuses, err := l.agent.statuses(t.Context())
			require.NoError(t, err)
			require.Equal(t, tt.failure, statuses[0].GetFailure())
			if tt.applied == nil {
				require.Empty(t, statuses[0].GetAppliedDigest())
			} else {
				require.Equal(t, digestOf(tt.applied), statuses[0].GetAppliedDigest())
			}
		})
	}
	require.Nil(t, SimulatedPolicy(PolicyOff, time.UTC, nil, nil), "Agent bản cũ")
}

// Hai vai dừng tiến trình dừng đúng một phía của commit: trước thì đĩa còn bản cũ, sau thì đã là bản mới.
func TestSimulatedPolicyCrash(t *testing.T) {
	content := scheduleContent(t, "12:30", weekdays)
	for mode, want := range map[PolicyMode][]byte{PolicyCrashBeforeSave: nil, PolicyCrashAfterSave: digestOf(content)} {
		t.Run(string(mode), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "agent.db")
			killed := make(chan struct{})
			// os.Exit không chạy defer nào; panic có chạy, nhưng Rollback ở defer cho cùng kết quả trên đĩa.
			support := SimulatedPolicy(mode, time.UTC, nil, func() { close(killed); panic("dừng tiến trình") })
			l := newPolicyLab(t, path, *support)
			require.Panics(t, func() { l.update(1, sectionOf(scheduleSection, content)) })
			receive(t, killed)
			require.NoError(t, l.st.Close())
			after := newPolicyLab(t, path, PolicySupport{})
			statuses, err := after.agent.statuses(t.Context())
			require.NoError(t, err)
			require.Equal(t, want, statuses[0].GetAppliedDigest())
		})
	}
}

// Dòng sự kiện là hợp đồng với script của lab: mỗi dòng một sự kiện, dạng khoá=giá trị.
func TestSimulatedPolicyPrintsEvents(t *testing.T) {
	var out bytes.Buffer
	support := SimulatedPolicy(PolicyFailEngine, time.UTC, &out, nil)
	at := time.Date(2026, 12, 29, 12, 30, 1, 5e6, time.UTC)
	support.OnPolicy(PolicyEvent{Section: scheduleSection, Digest: []byte{0xab, 0xcd}, Result: "failed", Failure: engineFailure, UpdateSeq: 3, Reported: true, At: at})
	support.OnSchedule(ScheduleEvent{Day: "2026-12-29", State: "started", Attempt: 1, Mode: uplinkv1.ScanMode_SCAN_MODE_FULL})
	support.OnSchedule(ScheduleEvent{Day: "2026-12-29", State: "finished", Attempt: 1, Mode: uplinkv1.ScanMode_SCAN_MODE_QUICK, ScanID: "S-1"})
	require.Equal(t, strings.Join([]string{
		"policy section=scan_schedule digest=abcd result=failed failure=engine update_seq=3 reported=true at=2026-12-29T12:30:01.005Z",
		"schedule day=2026-12-29 state=started attempt=1 mode=full scan_id=",
		"schedule day=2026-12-29 state=finished attempt=1 mode=quick scan_id=S-1", "",
	}, "\n"), out.String())
}

// Múi giờ của Máy: tên IANA hoặc độ lệch so với UTC. Độ lệch được dài hơn một ngày, để lab đưa Máy sang
// ngày mai, ngay trước giờ hẹn.
func TestMachineZone(t *testing.T) {
	at := time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)
	for value, want := range map[string]string{
		"Asia/Ho_Chi_Minh": "2026-12-29 03:00:00",
		"UTC":              "2026-12-28 20:00:00",
		"7h":               "2026-12-29 03:00:00",
		"-3h30m":           "2026-12-28 16:30:00",
		"59390s":           "2026-12-29 12:29:50",
		"+31h":             "2026-12-30 03:00:00",
	} {
		t.Run(value, func(t *testing.T) {
			var zone MachineZone
			require.NoError(t, zone.UnmarshalText([]byte(value)))
			require.Equal(t, want, at.In(zone.location()).Format(time.DateTime))
		})
	}
	var zone MachineZone
	require.Equal(t, time.Local, zone.location(), "không đặt thì theo hệ thống")
	for _, wrong := range []string{"Asia/Hanoi", "7", "+07:00"} {
		require.ErrorContains(t, zone.UnmarshalText([]byte(wrong)), wrong)
	}
	var mode PolicyMode
	require.ErrorContains(t, mode.UnmarshalText([]byte("fail")), "fail-storage")
}

// Lệnh policy-state in đúng những gì nằm trên đĩa: chưa có gì, một lịch, rồi lịch trống.
func TestPolicyStateLine(t *testing.T) {
	l := newPolicyLab(t, filepath.Join(t.TempDir(), "agent.db"), PolicySupport{Wall: func() time.Time {
		return time.Date(2026, 12, 28, 14, 32, 0, 0, time.UTC)
	}})
	line := func() string {
		got, err := l.st.policyStateLine(t.Context())
		require.NoError(t, err)
		return got
	}
	require.Equal(t, "policy-state none", line())
	content := scheduleContent(t, "02:05", []uint32{1, 7})
	l.update(1, sectionOf(scheduleSection, content))
	require.Equal(t, fmt.Sprintf("policy-state section=scan_schedule digest=%x mode=quick days=1,7 time=02:05 day=2026-12-28 starts=0 done=true", digestOf(content)), line())
	l.update(2, sectionOf(scheduleSection, nil))
	require.Equal(t, fmt.Sprintf("policy-state section=scan_schedule digest=%x mode=off days= time= day=2026-12-28 starts=0 done=true", digestOf(nil)), line())
}
