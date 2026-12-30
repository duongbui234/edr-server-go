package agentsim

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// refOf dựng một gói của bài thử: cùng phiên bản và cùng chữ content là cùng một gói.
func refOf(version, content string) contentRef {
	return contentRef{Version: version, ID: strings.Repeat(content, 64)}
}

// Bốn gói dùng trong các bài thử về sổ. v3other là gói khác cùng số với v3.
var (
	v1      = refOf("1.0.0", "a")
	v2      = refOf("2.0.0", "b")
	v3      = refOf("3.0.0", "c")
	v3other = refOf("3.0.0", "d")
	v4      = refOf("4.0.0", "e")
)

// setOf dựng một bản trên đĩa, dùng theo dấu mark.
func setOf(ref contentRef, mark int64) *contentSet { return &contentSet{contentRef: ref, Mark: mark} }

// diedOf dựng danh sách gói đã làm Máy chết đủ ba lần.
func diedOf(refs ...contentRef) []contentCrashes {
	var out []contentCrashes
	for _, ref := range refs {
		out = append(out, contentCrashes{contentRef: ref, Count: maxContentCrashes})
	}
	return out
}

// Đi hết các dòng của bảng ở 06.20 mục 24.2, và bảng tình huống ngay dưới nó. Cột before là sổ sau khi đã chép nội dung vào.
func TestContentDecision(t *testing.T) {
	withdrawnAbove2 := []contentWithdrawal{{Above: "2.0.0", Mark: 900}}
	all := []contentWithdrawal{{Mark: 900}}
	target := func(ref contentRef, mark int64) contentTarget { return contentTarget{contentRef: ref, Mark: mark} }
	engineFailure := func(ref contentRef, mark int64) *contentFailure {
		return &contentFailure{contentRef: ref, Mark: mark, Reason: contentEngine, Reported: true}
	}
	for name, tc := range map[string]struct {
		before contentLedger
		target contentTarget
		broke  bool
		want   contentDecision
	}{
		"dòng 1: đang nạp thì chờ, kể cả khi R bị rút": {
			before: contentLedger{Running: setOf(v3, 700), Previous: setOf(v2, 600), Loading: &contentLoading{contentRef: v4}, Withdrawals: withdrawnAbove2},
			target: target(v2, 950),
			want:   contentDecision{Do: contentWait},
		},
		"dòng 2: R vừa hỏng mà P dùng được thì về P": {
			before: contentLedger{Running: setOf(v3, 700), Previous: setOf(v2, 600), Crashes: diedOf(v3)},
			target: target(v3, 700), broke: true,
			want: contentDecision{Do: contentBack},
		},
		"dòng 2: R vừa hỏng mà không có P thì chạy không có gì": {
			before: contentLedger{Running: setOf(v3, 700)},
			target: target(v3, 700), broke: true,
			want: contentDecision{Do: contentNone},
		},
		"dòng 2: R vừa hỏng mà P bị rút thì chạy không có gì": {
			before: contentLedger{Running: setOf(v4, 1200), Previous: setOf(v3, 700), Withdrawals: withdrawnAbove2},
			target: target(v4, 1200), broke: true,
			want: contentDecision{Do: contentNone},
		},
		"dòng 2: R vừa hỏng mà P từng làm Máy chết ba lần thì chạy không có gì": {
			before: contentLedger{Running: setOf(v3, 700), Previous: setOf(v2, 600), Crashes: diedOf(v2)},
			target: target(v3, 700), broke: true,
			want: contentDecision{Do: contentNone},
		},
		"dòng 3: T là R thì giữ": {
			before: contentLedger{Running: setOf(v3, 700)}, target: target(v3, 700),
			want: contentDecision{Do: contentKeep},
		},
		"dòng 3: bản đã chết ba lần mà được thử lại và đang chạy tốt thì không bị đuổi": {
			before: contentLedger{Running: setOf(v3, 700), Previous: setOf(v2, 600), Crashes: diedOf(v3)}, target: target(v3, 700),
			want: contentDecision{Do: contentKeep},
		},
		"dòng 4: R bị rút thì về P ngay, dù T là một bản khác": {
			before: contentLedger{Running: setOf(v3, 700), Previous: setOf(v2, 600), Withdrawals: withdrawnAbove2}, target: target(v4, 1000),
			want: contentDecision{Do: contentBack},
		},
		"dòng 4: R bị rút mà nội dung không giao bản nào thì vẫn về P": {
			before: contentLedger{Running: setOf(v3, 700), Previous: setOf(v2, 600), Withdrawals: withdrawnAbove2},
			want:   contentDecision{Do: contentBack},
		},
		"dòng 5: chưa có bản nào thì nạp T": {
			target: target(v2, 600), want: contentDecision{Do: contentLoad, NoUsable: true},
		},
		"dòng 5: T cao hơn R thì nạp T": {
			before: contentLedger{Running: setOf(v2, 600)}, target: target(v3, 700),
			want: contentDecision{Do: contentLoad},
		},
		"dòng 5: cùng số mà khác nội dung thì nạp T": {
			before: contentLedger{Running: setOf(v3, 700)}, target: target(v3other, 800),
			want: contentDecision{Do: contentLoad},
		},
		"dòng 5: R bị rút mà không có P thì nạp T thấp hơn": {
			before: contentLedger{Running: setOf(v3, 700), Withdrawals: withdrawnAbove2}, target: target(v2, 900),
			want: contentDecision{Do: contentLoad, NoUsable: true},
		},
		"dòng 5: R và P cùng bị rút thì nạp T thấp hơn": {
			before: contentLedger{Running: setOf(v4, 800), Previous: setOf(v3, 700), Withdrawals: withdrawnAbove2}, target: target(v1, 900),
			want: contentDecision{Do: contentLoad, NoUsable: true},
		},
		"dòng 5: hết chỗ hay gói sai không phải là hỏng": {
			before: contentLedger{Running: setOf(v2, 600), Failure: &contentFailure{contentRef: v3, Mark: 700, Reason: contentStorage}},
			target: target(v3, 700),
			want:   contentDecision{Do: contentLoad},
		},
		"dòng 5: công cụ quét từng từ chối, giao lại với dấu lớn hơn thì thử": {
			before: contentLedger{Running: setOf(v2, 600), Failure: engineFailure(v3, 700)}, target: target(v3, 701),
			want: contentDecision{Do: contentLoad},
		},
		"dòng 6: không có bản nào thì xin thử lại bản từng làm Máy chết": {
			before: contentLedger{Crashes: diedOf(v3)}, target: target(v3, 700),
			want: contentDecision{Do: contentLoad, NoUsable: true},
		},
		"dòng 6: không có bản nào thì xin thử lại bản công cụ quét từng từ chối": {
			before: contentLedger{Failure: engineFailure(v3, 700)}, target: target(v3, 700),
			want: contentDecision{Do: contentLoad, NoUsable: true},
		},
		"dòng 6: ca 138, R và P cùng bị rút, T từng làm Máy chết": {
			before: contentLedger{Running: setOf(v4, 800), Previous: setOf(v3, 700), Withdrawals: withdrawnAbove2, Crashes: diedOf(v2)},
			target: target(v2, 900),
			want:   contentDecision{Do: contentLoad, NoUsable: true},
		},
		"dòng 7: chưa được giao gì": {want: contentDecision{Do: contentKeep}},
		"dòng 7: T thấp hơn mà không có lệnh rút thì giữ R": {
			before: contentLedger{Running: setOf(v3, 700), Previous: setOf(v2, 600)}, target: target(v2, 900),
			want: contentDecision{Do: contentKeep},
		},
		"dòng 7: khôi phục database, bản xấu lại được giao, Máy còn nhớ lệnh rút": {
			before: contentLedger{Running: setOf(v2, 900), Withdrawals: withdrawnAbove2}, target: target(v3, 700),
			want: contentDecision{Do: contentKeep},
		},
		"dòng 7: mọi bản bị rút và T cũng vậy thì ở lại R": {
			before: contentLedger{Running: setOf(v2, 600), Withdrawals: all}, target: target(v3, 700),
			want: contentDecision{Do: contentKeep},
		},
		"dòng 7: công cụ quét từng từ chối, cùng dấu thì vẫn là hỏng": {
			before: contentLedger{Running: setOf(v2, 600), Failure: engineFailure(v3, 700)}, target: target(v3, 700),
			want: contentDecision{Do: contentKeep},
		},
		"dòng 7: T từng làm Máy chết mà Máy còn R thì không thử, ghi lại CRASH với dấu mới": {
			before: contentLedger{Running: setOf(v2, 600), Crashes: diedOf(v3), Failure: &contentFailure{contentRef: v3, Mark: 700, Reason: contentCrash, Reported: true}},
			target: target(v3, 950),
			want:   contentDecision{Do: contentKeep, CrashAgain: true},
		},
		"dòng 7: đã ghi CRASH với dấu này rồi thì thôi": {
			before: contentLedger{Running: setOf(v2, 600), Crashes: diedOf(v3), Failure: &contentFailure{contentRef: v3, Mark: 950, Reason: contentCrash, Reported: true}},
			target: target(v3, 950),
			want:   contentDecision{Do: contentKeep},
		},
		"dòng 7: còn lần lỗi khác chưa báo thì chưa ghi đè": {
			before: contentLedger{Running: setOf(v2, 600), Crashes: diedOf(v3), Failure: &contentFailure{contentRef: v4, Mark: 800, Reason: contentStorage}},
			target: target(v3, 950),
			want:   contentDecision{Do: contentKeep},
		},
		"dòng 7: gói khác cùng số với gói từng làm Máy chết thì được thử": {
			before: contentLedger{Running: setOf(v2, 600), Crashes: diedOf(v3)}, target: target(v3other, 950),
			want: contentDecision{Do: contentLoad},
		},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, tc.before.decide(tc.target, tc.broke))
		})
	}
}

// targetOf mã hoá nội dung giao gói ref với dấu mark và các lệnh rút.
func targetOf(t *testing.T, ref contentRef, mark int64, withdrawals ...contentWithdrawal) []byte {
	t.Helper()
	sent := &uplinkv1.ContentTargetV1{Version: ref.Version, Mark: mark}
	if ref.Version != "" {
		sent.ManifestSha256 = idBytes(t, ref)
	}
	for _, w := range withdrawals {
		sent.Withdrawals = append(sent.Withdrawals, &uplinkv1.ContentWithdrawal{AboveVersion: w.Above, Mark: w.Mark})
	}
	content, err := proto.Marshal(sent)
	require.NoError(t, err)
	return content
}

// Xét nội dung là làm luôn mọi việc chỉ cần sổ: sau khi về P thì xét tiếp, nên một lần ghi đưa Máy tới chỗ phải tới.
func TestSettleActsOnTheLedgerInOneStep(t *testing.T) {
	t.Run("Quay lại: về P, dấu của P nâng lên dấu lần bấm", func(t *testing.T) {
		before := contentLedger{Running: setOf(v3, 700), Previous: setOf(v2, 600), Quarantined: 5, Quiet: 7, SeenMark: 700}
		before.Content = targetOf(t, v2, 900, contentWithdrawal{Above: "2.0.0", Mark: 900})
		after, decision := before.settle(false)
		require.Equal(t, contentDecision{Do: contentKeep}, decision)
		require.Equal(t, setOf(v2, 900), after.Running)
		require.Nil(t, after.Previous, "bản vừa rời không được là chỗ để về")
		require.Equal(t, int64(900), after.SeenMark)
		require.Zero(t, after.Quarantined)
		require.Zero(t, after.Quiet)
		require.Equal(t, setOf(v3, 700), before.Running, "sổ cũ còn nguyên, để ghi đĩa lỗi thì chưa đổi gì")
	})
	t.Run("P không phải T: về P rồi còn phải nạp T", func(t *testing.T) {
		before := contentLedger{Running: setOf(v3, 700), Previous: setOf(v1, 500)}
		before.Content = targetOf(t, v2, 900, contentWithdrawal{Above: "2.0.0", Mark: 900})
		after, decision := before.settle(false)
		require.Equal(t, contentDecision{Do: contentLoad}, decision)
		require.Equal(t, v1, after.Running.contentRef)
	})
	t.Run("ca 87: vừa Quay lại xong mà bản quay lại cũng hỏng", func(t *testing.T) {
		before := contentLedger{Running: setOf(v2, 900), Crashes: diedOf(v2), Withdrawals: []contentWithdrawal{{Above: "2.0.0", Mark: 900}}}
		before.Content = targetOf(t, v2, 900, contentWithdrawal{Above: "2.0.0", Mark: 900})
		after, decision := before.settle(true)
		require.Nil(t, after.Running)
		require.Equal(t, contentDecision{Do: contentLoad, NoUsable: true}, decision, "xin thử lại, server cho 24 giờ một lần")
	})
	t.Run("dòng 7 ghi lại CRASH với dấu mới", func(t *testing.T) {
		before := contentLedger{Running: setOf(v2, 600), Crashes: diedOf(v3), Content: targetOf(t, v3, 950)}
		after, decision := before.settle(false)
		require.Equal(t, contentDecision{Do: contentKeep, CrashAgain: true}, decision)
		require.Equal(t, &contentFailure{contentRef: v3, Mark: 950, Reason: contentCrash, Detail: "Máy chết đột ngột 3 lần vì gói này"}, after.Failure)
		again, decision := after.settle(false)
		require.Equal(t, contentDecision{Do: contentKeep}, decision)
		require.Equal(t, after, again, "xét lại mỗi phút không ghi thêm gì")
	})
	t.Run("ca 94: rời bản 3, rồi bản 4, rồi database quay về lúc bản 3 còn phát hành", func(t *testing.T) {
		l := contentLedger{Running: setOf(v3, 700), Previous: setOf(v2, 600)}
		l.Content = targetOf(t, v2, 900, contentWithdrawal{Above: "2.0.0", Mark: 900})
		l, _ = l.settle(false)
		l = l.permitted(v4, 1000, 1000).loaded()
		l.Content = targetOf(t, v2, 1100, contentWithdrawal{Above: "2.0.0", Mark: 1100})
		l, _ = l.settle(false)
		require.Equal(t, v2, l.Running.contentRef)
		l.Content = targetOf(t, v3, 700)
		l, decision := l.settle(false)
		require.Equal(t, contentDecision{Do: contentKeep}, decision)
		require.Equal(t, v2, l.Running.contentRef)
	})
	t.Run("người chủ động phát hành lại bản từng bị rút", func(t *testing.T) {
		l := contentLedger{Running: setOf(v2, 900), Withdrawals: []contentWithdrawal{{Above: "2.0.0", Mark: 900}}, Content: targetOf(t, v3, 1200)}
		_, decision := l.settle(false)
		require.Equal(t, contentDecision{Do: contentLoad}, decision)
	})
}
