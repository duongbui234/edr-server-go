package agentsim

import (
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// idBytes đổi mã nội dung của ref về 32 byte.
func idBytes(t *testing.T, ref contentRef) []byte {
	t.Helper()
	id, err := hex.DecodeString(ref.ID)
	require.NoError(t, err)
	return id
}

// Nội dung sai khuôn bị từ chối trọn, để mục policy báo INVALID_CONTENT mà sổ không đổi.
func TestContentTargetIsChecked(t *testing.T) {
	id := make([]byte, 32)
	for name, tc := range map[string]struct {
		sent *uplinkv1.ContentTargetV1
		want string // Đoạn phải có trong lỗi; rỗng là nội dung đúng.
	}{
		"đủ trường": {sent: &uplinkv1.ContentTargetV1{Version: "1.2.0", ManifestSha256: id, Mark: 5}},
		"không giao bản nào mà có lệnh rút": {sent: &uplinkv1.ContentTargetV1{Withdrawals: []*uplinkv1.ContentWithdrawal{{Mark: 5}}}},
		"phiên bản sai dạng":                {sent: &uplinkv1.ContentTargetV1{Version: "1.2", ManifestSha256: id}, want: "1.2"},
		"thiếu mã nội dung":                 {sent: &uplinkv1.ContentTargetV1{Version: "1.2.0"}, want: "32 byte"},
		"lệnh rút sai dạng":                 {sent: &uplinkv1.ContentTargetV1{Withdrawals: []*uplinkv1.ContentWithdrawal{{AboveVersion: "x", Mark: 5}}}, want: "lệnh rút"},
	} {
		t.Run(name, func(t *testing.T) {
			content, err := proto.Marshal(tc.sent)
			require.NoError(t, err)
			_, err = parseContentTarget(content)
			if tc.want == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.want)
		})
	}
	_, err := parseContentTarget([]byte{0xff})
	require.Error(t, err)
}

// Một phép so cho R, P và T (mục 23.3), gồm ví dụ KT-20 của LLD.
func TestWithdrawalComparesVersionAndMark(t *testing.T) {
	l := contentLedger{Withdrawals: []contentWithdrawal{{Above: "2.0.0", Mark: 900}}}
	require.True(t, l.withdrawn("4.0.0", 700), "bản 4 dùng theo dấu 700 bị lệnh dấu 900 rút")
	require.False(t, l.withdrawn("3.0.0", 1200), "bản 3 được giao sau lệnh rút")
	require.False(t, l.withdrawn("3.0.0", 900), "bằng dấu thì chưa bị rút")
	require.False(t, l.withdrawn("2.0.0", 100), "2 không cao hơn 2")
	require.True(t, l.withdrawn("10.0.0", 100), "so từng số, không so chữ")
	require.True(t, contentLedger{Withdrawals: []contentWithdrawal{{Mark: 900}}}.withdrawn("0.0.1", 100), "X rỗng là mọi bản")
}

func TestWithdrawalsAreMerged(t *testing.T) {
	many := func(from, count int) []contentWithdrawal { // Dấu lớn dần, X cao dần: không lệnh nào nói hết ý lệnh khác.
		var out []contentWithdrawal
		for i := from + count - 1; i >= from; i-- {
			out = append(out, contentWithdrawal{Above: fmt.Sprintf("%d.0.0", i), Mark: int64(100 + i)})
		}
		return out
	}
	for name, tc := range map[string]struct{ held, received, want []contentWithdrawal }{
		"lệnh mới rút từ thấp hơn thì lệnh cũ thôi nhớ": {
			held: []contentWithdrawal{{Above: "3.0.0", Mark: 10}}, received: []contentWithdrawal{{Above: "2.0.0", Mark: 20}},
			want: []contentWithdrawal{{Above: "2.0.0", Mark: 20}},
		},
		"lệnh mới cùng X thì thay lệnh cũ": {
			held: []contentWithdrawal{{Above: "2.0.0", Mark: 10}}, received: []contentWithdrawal{{Above: "2.0.0", Mark: 20}},
			want: []contentWithdrawal{{Above: "2.0.0", Mark: 20}},
		},
		"lệnh mới rút từ cao hơn thì giữ cả hai": {
			held: []contentWithdrawal{{Above: "2.0.0", Mark: 10}}, received: []contentWithdrawal{{Above: "3.0.0", Mark: 20}},
			want: []contentWithdrawal{{Above: "3.0.0", Mark: 20}, {Above: "2.0.0", Mark: 10}},
		},
		"mọi bản, mới nhất, phủ hết": {
			held: many(1, 5), received: []contentWithdrawal{{Mark: 500}}, want: []contentWithdrawal{{Mark: 500}},
		},
		"nội dung cũ hơn sổ không xoá lệnh đã nhớ": {
			held: []contentWithdrawal{{Above: "2.0.0", Mark: 20}}, received: []contentWithdrawal{{Above: "2.0.0", Mark: 10}},
			want: []contentWithdrawal{{Above: "2.0.0", Mark: 20}},
		},
		"đầy thì quên lệnh có dấu nhỏ nhất": {held: many(1, 16), received: many(17, 1), want: many(2, 16)},
		"không có gì": {},
	} {
		t.Run(name, func(t *testing.T) {
			got := mergeWithdrawals(tc.held, tc.received)
			require.Equal(t, tc.want, got)
			require.Equal(t, tc.want, mergeWithdrawals(got, tc.received), "gộp lại lần nữa không đổi gì")
		})
	}
}

// Nạp xong thì R cũ thành P, trừ khi nó bị rút hay hỏng: khi đó giữ P đang có, để Máy không bao giờ về một bản xấu.
func TestLoadedKeepsAUsablePrevious(t *testing.T) {
	start := contentLedger{Running: setOf(v2, 600), Previous: setOf(v1, 500), Quarantined: 9, Quiet: time.Hour}
	for name, tc := range map[string]struct {
		before contentLedger
		load   contentRef
		want   *contentSet
	}{
		"thường": {before: start, load: v3, want: setOf(v2, 600)},
		"R cũ bị rút": {
			before: contentLedger{Running: setOf(v2, 600), Previous: setOf(v1, 500), Withdrawals: []contentWithdrawal{{Above: "1.0.0", Mark: 900}}},
			load:   v3, want: setOf(v1, 500),
		},
		"R cũ từng làm Máy chết ba lần": {
			before: contentLedger{Running: setOf(v2, 600), Previous: setOf(v1, 500), Crashes: diedOf(v2)}, load: v3, want: setOf(v1, 500),
		},
		"bản vừa nạp chính là P": {
			before: contentLedger{Running: setOf(v3, 600), Previous: setOf(v1, 500), Withdrawals: []contentWithdrawal{{Above: "2.0.0", Mark: 900}}},
			load:   v1,
		},
		"lần nạp đầu tiên": {load: v1},
	} {
		t.Run(name, func(t *testing.T) {
			after := tc.before.permitted(tc.load, 800, 950).loaded()
			require.Equal(t, setOf(tc.load, 950), after.Running, "dấu của R là dấu lớn nhất trong nội dung lúc được phép")
			require.Equal(t, tc.want, after.Previous)
			require.Nil(t, after.Loading)
			require.Zero(t, after.Quarantined)
			require.Zero(t, after.Quiet)
		})
	}
}

// Bảng lần chết ở mục 24.4: tính cho gói nào, ghi gì.
func TestDeathIsChargedToOnePackage(t *testing.T) {
	next := []byte("mã mới")
	for name, tc := range map[string]struct {
		before  contentLedger
		broke   bool
		crashes []contentCrashes
		failure *contentFailure
	}{
		"đang nạp thì tính cho gói đang nạp, không cho R": {
			before:  contentLedger{Running: setOf(v2, 600), Loading: &contentLoading{contentRef: v3, Mark: 700, LargestMark: 750}},
			crashes: []contentCrashes{{contentRef: v3, Count: 1}},
		},
		"lần thứ ba của gói đang nạp là CRASH, R chạy tiếp": {
			before:  contentLedger{Running: setOf(v2, 600), Loading: &contentLoading{contentRef: v3, Mark: 700, LargestMark: 750}, Crashes: []contentCrashes{{contentRef: v3, Count: 2}}},
			crashes: []contentCrashes{{contentRef: v3, Count: 3}},
			failure: &contentFailure{contentRef: v3, Mark: 700, Reason: contentCrash, Detail: "Máy chết đột ngột 3 lần vì gói này"},
		},
		"không nạp gì thì tính cho R": {
			before: contentLedger{Running: setOf(v3, 700)}, crashes: []contentCrashes{{contentRef: v3, Count: 1}},
		},
		"lần thứ ba của R thì R hỏng": {
			before: contentLedger{Running: setOf(v3, 700), Crashes: []contentCrashes{{contentRef: v3, Count: 2}}}, broke: true,
			crashes: []contentCrashes{{contentRef: v3, Count: 3}},
			failure: &contentFailure{contentRef: v3, Mark: 700, Reason: contentCrash, Detail: "Máy chết đột ngột 3 lần vì gói này"},
		},
		"gói đã chết ba lần được thử lại mà chết thêm một lần là thua ngay": {
			before: contentLedger{Running: setOf(v3, 700), Crashes: diedOf(v3)}, broke: true,
			crashes: []contentCrashes{{contentRef: v3, Count: 4}},
			failure: &contentFailure{contentRef: v3, Mark: 700, Reason: contentCrash, Detail: "Máy chết đột ngột 4 lần vì gói này"},
		},
		"R đã tin được thì không tính cho ai": {
			before: contentLedger{Running: &contentSet{contentRef: v3, Mark: 700, Trusted: true}},
		},
		"không có R thì không tính cho ai": {},
	} {
		t.Run(name, func(t *testing.T) {
			tc.before.RunID, tc.before.Quiet = []byte("mã cũ"), time.Hour
			after, broke := tc.before.died(next)
			require.Equal(t, tc.broke, broke)
			require.Equal(t, tc.crashes, after.Crashes)
			require.Equal(t, tc.failure, after.Failure)
			require.Equal(t, next, after.RunID, "mọi lần chết đều đổi mã, kể cả khi không tính cho gói nào")
			require.Nil(t, after.Loading)
			require.Equal(t, tc.before.Running, after.Running, "khởi động lại thì chạy tiếp R")
		})
	}
}

// Bảng dấu dừng ở mục 24.4.
func TestStopMarkerTellsDeathFromStop(t *testing.T) {
	loading := &contentLoading{contentRef: v3, Mark: 700}
	for name, tc := range map[string]struct {
		stop    stopMarker
		trial   bool
		want    stopMarker
		crashes int
		newID   bool
	}{
		"chưa có sổ": {want: stopRunning, newID: false},
		"dừng sạch":  {stop: stoppedClean, want: stopRunning},
		"dừng sạch rồi chạy thử bản Agent mới":              {stop: stoppedClean, trial: true, want: stopAgentTest},
		"chết đột ngột":                                     {stop: stopRunning, want: stopRunning, crashes: 1, newID: true},
		"chết khi đang chạy thử bản Agent mới":              {stop: stopAgentTest, trial: true, want: stopAgentTest},
		"bộ khởi động vừa quay về ngăn cũ sau khi bản chết": {stop: stopAgentTest, want: stopRunning},
	} {
		t.Run(name, func(t *testing.T) {
			before := contentLedger{Stop: tc.stop, RunID: []byte("cũ"), Loading: loading}
			after, broke := before.started(tc.trial, []byte("mới"))
			require.False(t, broke)
			require.Equal(t, tc.want, after.Stop)
			require.Equal(t, tc.crashes, after.crashes(v3))
			require.Nil(t, after.Loading, "khởi động lại thì không còn lần nạp nào đang làm")
			require.Equal(t, tc.newID, string(after.RunID) == "mới")
		})
	}
	fresh, _ := contentLedger{}.started(false, []byte("mới"))
	require.Equal(t, []byte("mới"), fresh.RunID, "sổ chưa có mã thì đặt mã")

	stopped := contentLedger{Stop: stopRunning, RunID: []byte("cũ"), Loading: loading, Running: setOf(v2, 600)}.stopped()
	require.Equal(t, contentLedger{Stop: stoppedClean, RunID: []byte("cũ"), Running: setOf(v2, 600)}, stopped)
}

// Đủ 8 giờ chạy yên thì tin được: xoá số lần chết và thôi đếm. Chết một lần thì đếm giờ lại từ đầu.
func TestTrustNeedsEightQuietHours(t *testing.T) {
	l := contentLedger{Running: setOf(v3, 700), Crashes: []contentCrashes{{contentRef: v3, Count: 2}, {contentRef: v2, Count: 1}}}
	l = l.quiet(7 * time.Hour)
	require.False(t, l.Running.Trusted)
	died, broke := l.died(nil)
	require.True(t, broke, "chết hai lần, chạy yên 7 giờ, chết lần nữa là CRASH")
	require.Zero(t, died.Quiet)

	l = l.quiet(time.Hour)
	require.True(t, l.Running.Trusted)
	require.Equal(t, []contentCrashes{{contentRef: v2, Count: 1}}, l.Crashes, "chỉ xoá số của đúng gói đó")
	for range 3 {
		l, broke = l.died(nil)
		require.False(t, broke)
	}
	require.Zero(t, l.crashes(v3))
}

// Sổ nhớ tối đa 32 gói từng làm Máy chết: đầy thì quên gói có phiên bản thấp nhất, trừ R, P và gói vừa chết (ca 94).
func TestCrashListForgetsTheLowestVersion(t *testing.T) {
	low, lower := refOf("0.0.2", "1"), refOf("0.0.1", "2")
	l := contentLedger{Running: setOf(low, 1), Previous: setOf(lower, 1)}
	l = l.addCrash(low).addCrash(lower)
	for i := range 31 {
		l = l.addCrash(refOf(fmt.Sprintf("1.%d.0", i+9), "3")) // 1.9.0 … 1.39.0: so từng số mới thấy 1.9.0 thấp nhất.
	}
	require.Len(t, l.Crashes, maxCrashedPackages)
	require.Zero(t, l.crashes(refOf("1.9.0", "3")))
	require.Equal(t, 1, l.crashes(refOf("1.10.0", "3")))
	require.Equal(t, 1, l.crashes(low))
	require.Equal(t, 1, l.crashes(lower))

	lowest := refOf("0.0.0", "4")
	l = l.addCrash(lowest).addCrash(lowest).addCrash(lowest)
	require.True(t, l.crashedOut(lowest), "gói thấp nhất đang bị đếm thì không bị quên giữa chừng")
	require.Len(t, l.Crashes, maxCrashedPackages)
}

// Đăng ký lại với cùng server thì giữ sổ; với server khác thì mọi dấu là của người khác nên phải bỏ (Đ37, ca 108).
func TestReenrollKeepsOrClearsMarks(t *testing.T) {
	same, other := []byte("CA một"), []byte("CA hai")
	before := contentLedger{
		AgentID: "cũ", CA: same, Content: targetOf(t, v2, 600), Running: setOf(v3, 700), Previous: setOf(v2, 600), SeenMark: 900, Quarantined: 4,
		Withdrawals: []contentWithdrawal{{Above: "3.0.0", Mark: 900}}, Crashes: diedOf(v4),
		Failure: &contentFailure{contentRef: v4, Mark: 800, Reason: contentCrash}, RunID: []byte("mã"), Stop: stoppedClean,
	}
	kept := before
	kept.AgentID, kept.Quarantined = "mới", 0
	require.Equal(t, kept, before.enrolled("mới", same))
	cleared := contentLedger{
		AgentID: "mới", CA: other, Running: setOf(v3, 0), Previous: setOf(v2, 0), Crashes: diedOf(v4), RunID: []byte("mã"), Stop: stoppedClean,
	}
	require.Equal(t, cleared, before.enrolled("mới", other))
	cleared.CA = nil
	require.Equal(t, cleared, before.enrolled("mới", nil), "không biết CA thì coi là server khác: dấu cũ có thể che mất lệnh của server mới")
	require.Equal(t, int64(700), before.Running.Mark)
}

// Status chép đúng từ sổ; chỉ Status mang đúng lần lỗi được Ack mới tính là đã báo (Đ31).
func TestStatusCarriesTheLedger(t *testing.T) {
	require.True(t, proto.Equal(&uplinkv1.ContentStatus{}, contentLedger{}.status()))
	l := contentLedger{
		Running: setOf(v3, 750), Crashes: []contentCrashes{{contentRef: v3, Count: 2}, {contentRef: v4, Count: 3}}, SeenMark: 900, Quarantined: 6,
	}.failed(v4, 800, contentCrash, "vì sao")
	sent := l.status()
	require.True(t, proto.Equal(&uplinkv1.ContentStatus{
		LoadedVersion: "3.0.0", ActedMark: 750, Crashes: 2, SeenMark: 900, Quarantined: 6,
		FailedVersion: "4.0.0", FailedMark: 800, Failure: contentCrash, Detail: []byte("vì sao"),
	}, sent), "%v", sent)
	require.True(t, l.owesReport())
	require.False(t, l.reported(sent).owesReport())
	newer := l.failed(v4, 801, contentCrash, "vì sao")
	require.True(t, newer.reported(sent).owesReport(), "lần lỗi mới hơn vẫn chưa báo")
	require.False(t, contentLedger{}.reported(sent).owesReport())
}
