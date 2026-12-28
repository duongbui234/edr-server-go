package ledger

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// planNow là "giờ PostgreSQL" cố định của các bài kế hoạch ghi.
var planNow = time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

// planValue là mã băm giả thứ n, đủ khuôn sha256 để đọc test cho dễ.
func planValue(n int) string { return fmt.Sprintf("%064x", n) }

// delivered dựng giá trị thứ n được nguồn giao: hạn còn ttl tính từ planNow, đối tượng sửa lần cuối cách đây age.
// Giá trị còn hạn thì live_version bằng phiên bản; hết hạn thì không có live_version.
func delivered(n int, ttl, age time.Duration) SourceIoc {
	v := SourceIoc{
		IocRow:  IocRow{Value: planValue(n), Kind: "sha256", Severity: 4, ExpiresAt: planNow.Add(ttl), Description: "chỉ dấu"},
		Version: planNow.Add(-age),
	}
	if ttl > 0 {
		v.LiveVersion = v.Version
	}
	return v
}

// batch dựng các giá trị from..to (kể cả hai đầu), cùng hạn 30 ngày, cùng phiên bản cách đây một ngày.
func batch(from, to int) []SourceIoc {
	var out []SourceIoc
	for n := from; n <= to; n++ {
		out = append(out, delivered(n, 30*day, day))
	}
	return out
}

// planList là bản giả của một danh sách nguồn: đủ trạng thái để giao nhiều lần liên tiếp và xem điều gì còn lại.
// deliver làm đúng các bước 4 tới 7 của 06.17 mục 21.1 trên bộ nhớ, dùng đúng hai hàm thuần mà sổ khớp dùng.
type planList struct {
	t         *testing.T
	now       time.Time            // Giờ PostgreSQL của lần giao kế.
	rows      map[string]sourceRow // Dòng ioc_entry của danh sách.
	held      bool                 // Cột ioc_list.held.
	memory    map[string]time.Time // ioc_source_revocation: giá trị và phiên bản đã thu hồi.
	excluded  map[string]bool      // ioc_exclusion.
	elsewhere map[string]bool      // Giá trị đang được đối chiếu ở danh sách khác (O).
	otherRows int                  // Số dòng chưa hết hạn của các danh sách nguồn khác.
	max       int                  // Trần của nguồn.
}

// newPlanList dựng danh sách rỗng với trần 40.000.
func newPlanList(t *testing.T) *planList {
	return &planList{t: t, now: planNow, rows: map[string]sourceRow{}, memory: map[string]time.Time{},
		excluded: map[string]bool{}, elsewhere: map[string]bool{}, max: 40_000}
}

// deliveryKind là loại lần giao (bảng ở 06.17 mục 21.2).
type deliveryKind struct {
	restoreOnly bool
	accept      int
	truncated   bool // Bản giao bị trần cắt bớt giá trị mà nguồn vẫn có.
}

// deliver giao một bản đầy đủ và áp kế hoạch vào danh sách giả.
func (l *planList) deliver(values []SourceIoc, kind deliveryKind) sourcePlan {
	l.t.Helper()
	// Bước 5: xoá trí nhớ của giá trị được phát hành lại (trừ lượt restore_only).
	for _, value := range forgottenRevocations(values, l.memory, kind.restoreOnly) {
		delete(l.memory, value)
	}
	in := sourcePlanInput{
		Delivered: values, Held: l.held, RestoreOnly: kind.restoreOnly, Accept: kind.accept, Truncated: kind.truncated,
		Cap: sourceCap(l.max, l.otherRows), ElsewhereTotal: len(l.elsewhere), Elsewhere: map[string]bool{},
		Excluded: map[string]bool{}, Remembered: map[string]bool{}, Now: l.now,
	}
	for _, row := range l.rows {
		row.Excluded = l.excluded[row.Value]
		row.Unexpired = row.ExpiresAt.After(l.now)
		in.Rows = append(in.Rows, row)
		if l.elsewhere[row.Value] {
			in.Elsewhere[row.Value] = true
		}
	}
	for _, v := range values {
		if l.elsewhere[v.Value] {
			in.Elsewhere[v.Value] = true
		}
		if l.excluded[v.Value] {
			in.Excluded[v.Value] = true
		}
	}
	for value := range l.memory {
		in.Remembered[value] = true
	}

	plan := planSourceApply(in)

	for _, value := range plan.Delete {
		delete(l.rows, value)
	}
	for _, v := range plan.Write {
		_, revoked := l.memory[v.Value]
		l.rows[v.Value] = sourceRow{IocRow: v.IocRow, Version: v.Version, Revoked: revoked}
	}
	for _, v := range plan.Touch {
		row := l.rows[v.Value]
		_, row.Revoked = l.memory[v.Value]
		row.Version = v.Version
		l.rows[v.Value] = row
	}
	l.held = plan.Held
	return plan
}

// revoke làm đúng việc của thu hồi (ticket 24) trên danh sách giả: đánh dấu dòng và ghi nhớ phiên bản.
func (l *planList) revoke(n int) {
	row := l.rows[planValue(n)]
	row.Revoked = true
	l.rows[row.Value] = row
	l.memory[row.Value] = row.Version
}

// matched trả số hiệu các giá trị đang được đối chiếu của danh sách, xếp tăng.
func (l *planList) matched() []int {
	var out []int
	for _, row := range l.rows {
		if !row.Revoked && !l.excluded[row.Value] && row.ExpiresAt.After(l.now) {
			var n int
			_, err := fmt.Sscanf(row.Value, "%x", &n)
			require.NoError(l.t, err)
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// span trả from..to, để so với matched().
func span(from, to int) []int {
	var out []int
	for n := from; n <= to; n++ {
		out = append(out, n)
	}
	return out
}

func TestPlanSourceApplyNewListTakesEveryLiveValue(t *testing.T) {
	list := newPlanList(t)
	plan := list.deliver(append(batch(1, 3), delivered(4, -time.Hour, day)), deliveryKind{})

	require.False(t, plan.Held)
	require.Equal(t, span(1, 3), list.matched())
	require.Equal(t, 3, plan.Added, "giá trị đã hết hạn chưa có dòng thì không thêm")
	require.True(t, plan.Changed)
	require.Zero(t, plan.Dropped)
}

func TestPlanSourceApplyDeliveringSameContentTwiceWritesNothing(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 3), deliveryKind{})
	plan := list.deliver(batch(1, 3), deliveryKind{})

	require.Empty(t, plan.Write)
	require.Empty(t, plan.Delete)
	require.Empty(t, plan.Touch)
	require.False(t, plan.Changed, "không đổi gì thì không tăng change_seq, không ghi kiểm toán")
}

func TestPlanSourceApplyRewritesVersionWithoutCountingAChange(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 2), deliveryKind{})
	newer := []SourceIoc{delivered(1, 30*day, time.Hour), delivered(2, 30*day, day)}
	newer[0].ExpiresAt = planNow.Add(30 * day)
	plan := list.deliver(newer, deliveryKind{})

	require.Len(t, plan.Write, 1, "phiên bản mới phải được ghi để trí nhớ thu hồi so đúng")
	require.False(t, plan.Changed, "chỉ phiên bản đổi thì thứ được đối chiếu không đổi")
}

func TestPlanSourceApplyHalfGuard(t *testing.T) {
	tests := []struct {
		name string
		keep int // Nguồn còn giao 1..keep trong 1..10.
		held bool
	}{
		{name: "mất đúng một nửa thì áp như thường", keep: 5, held: false},
		{name: "mất quá một nửa thì giữ", keep: 4, held: true},
		{name: "nguồn rỗng mất 100% nên bị giữ", keep: 0, held: true},
		{name: "không mất gì", keep: 10, held: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list := newPlanList(t)
			list.deliver(batch(1, 10), deliveryKind{})
			plan := list.deliver(batch(1, tt.keep), deliveryKind{})

			require.Equal(t, tt.held, plan.Held)
			require.Equal(t, 10, plan.Current)
			require.Equal(t, 10-tt.keep, plan.Lost)
			if tt.held {
				require.Equal(t, span(1, 10), list.matched(), "bị giữ thì không gỡ gì")
			} else {
				require.Equal(t, span(1, tt.keep), list.matched())
			}
		})
	}
}

func TestPlanSourceApplyEmptyListIsNeverHeld(t *testing.T) {
	list := newPlanList(t)
	plan := list.deliver(nil, deliveryKind{})

	require.False(t, plan.Held)
	require.Zero(t, plan.Current)
}

func TestPlanSourceApplyCapIsNotALoss(t *testing.T) {
	list := newPlanList(t)
	list.max = 10
	list.deliver(batch(1, 10), deliveryKind{})
	// Nguồn thêm 20 giá trị mới hơn: cả 10 cũ vẫn được giao nhưng trần cắt chúng.
	fresh := batch(1, 10)
	for n := 11; n <= 30; n++ {
		fresh = append(fresh, delivered(n, 30*day, time.Hour))
	}
	plan := list.deliver(fresh, deliveryKind{})

	require.False(t, plan.Held)
	require.Zero(t, plan.Lost)
	require.Equal(t, 20, plan.Dropped)
	require.Len(t, list.matched(), 10)
	require.Equal(t, span(11, 20), list.matched(), "phiên bản mới trước, rồi theo giá trị")
}

// ranked dựng các giá trị from..to (kể cả hai đầu), số lớn hơn thì modified mới hơn.
func ranked(from, to int) []SourceIoc {
	var out []SourceIoc
	for n := from; n <= to; n++ {
		out = append(out, delivered(n, 30*day, time.Duration(100-n)*time.Hour))
	}
	return out
}

// Bản giao bị trần cắt: giá trị cũ không còn trong bản giao chỉ được coi là bị cắt, không phải bị nguồn gỡ, khi
// phần được giao vẫn lấp đủ trần và nó không mới hơn giá trị cũ nhất được giao (06.17 mục 21.3).
func TestPlanSourceApplyValuesCutFromTheDeliveryAreNotALoss(t *testing.T) {
	tests := []struct {
		name      string
		delivery  []SourceIoc // Lần giao thứ hai, sau khi danh sách đang giữ 3..6 với trần 4.
		truncated bool
		held      bool
		want      []int // Danh sách sau lần giao.
	}{
		{name: "bị cắt và đủ lấp trần thì danh sách đổi sang phần mới", delivery: ranked(8, 12), truncated: true, want: span(9, 12)},
		{name: "không bị cắt thì vắng mặt là bị gỡ", delivery: ranked(8, 12), held: true, want: span(3, 6)},
		{name: "giá trị mới hơn phần cũ nhất được giao mà vắng là bị gỡ", delivery: append(ranked(2, 2), ranked(8, 10)...), truncated: true, held: true, want: span(3, 6)},
		{name: "bị cắt mà không đủ lấp trần thì vẫn bảo vệ danh sách", delivery: ranked(8, 9), truncated: true, held: true, want: span(3, 6)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list := newPlanList(t)
			list.max = 4
			list.deliver(ranked(1, 6), deliveryKind{})
			require.Equal(t, span(3, 6), list.matched())

			plan := list.deliver(tt.delivery, deliveryKind{truncated: tt.truncated})

			require.Equal(t, tt.held, plan.Held)
			require.Equal(t, tt.want, list.matched())
		})
	}
}

// Đã giữ thì bản giao bị cắt không tự thả: phần mới đẩy giá trị cũ ra khỏi bản giao không phải là lý do để gỡ chúng
// khi chưa ai xác nhận.
func TestPlanSourceApplyTruncationDoesNotReleaseAHeldList(t *testing.T) {
	list := newPlanList(t)
	list.max = 4
	list.deliver(ranked(1, 6), deliveryKind{})
	require.True(t, list.deliver(ranked(3, 3), deliveryKind{}).Held)

	plan := list.deliver(ranked(8, 12), deliveryKind{truncated: true})
	require.True(t, plan.Held)
	require.Equal(t, 4, plan.Lost)
	require.Equal(t, span(3, 6), list.matched())

	require.False(t, list.deliver(ranked(8, 12), deliveryKind{truncated: true, accept: plan.Lost}).Held)
	require.Equal(t, span(9, 12), list.matched())
}

// Lượt giao lại để khôi phục mang bản chép đang bị cắt cũng không bật cờ giữ.
func TestPlanSourceApplyTruncatedRestoreDoesNotRaiseHeld(t *testing.T) {
	list := newPlanList(t)
	list.max = 4
	list.deliver(ranked(1, 6), deliveryKind{})

	plan := list.deliver(ranked(8, 12), deliveryKind{restoreOnly: true, truncated: true})

	require.False(t, plan.Held)
	require.Zero(t, plan.Lost)
}

func TestPlanSourceApplyExpiryShortenedBelowSevenDaysCountsAsLoss(t *testing.T) {
	tests := []struct {
		name string
		old  time.Duration // Hạn đang giữ.
		next time.Duration // Hạn được giao.
		lost bool
	}{
		{name: "hạn đã qua", old: 30 * day, next: -time.Hour, lost: true},
		{name: "rút còn một giờ", old: 30 * day, next: time.Hour, lost: true},
		{name: "rút còn hơn bảy ngày", old: 30 * day, next: 8 * day, lost: false},
		{name: "sắp hết hạn mà không đổi", old: time.Hour, next: time.Hour, lost: false},
		{name: "gia hạn", old: day, next: 2 * day, lost: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list := newPlanList(t)
			list.deliver([]SourceIoc{delivered(1, tt.old, day)}, deliveryKind{})
			plan := list.deliver([]SourceIoc{delivered(1, tt.next, time.Hour)}, deliveryKind{})

			require.Equal(t, tt.lost, plan.Lost == 1)
			require.Equal(t, tt.lost, plan.Held)
			if tt.lost {
				require.Equal(t, planNow.Add(tt.old), list.rows[planValue(1)].ExpiresAt, "bị giữ thì không rút hạn")
			} else {
				require.Equal(t, planNow.Add(tt.next), list.rows[planValue(1)].ExpiresAt)
			}
		})
	}
}

func TestPlanSourceApplyWholeListShortenedIsHeld(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 10), deliveryKind{})
	var short []SourceIoc
	for n := 1; n <= 10; n++ {
		short = append(short, delivered(n, 25*time.Hour, time.Hour))
	}
	plan := list.deliver(short, deliveryKind{})

	require.True(t, plan.Held)
	require.Equal(t, planNow.Add(30*day), list.rows[planValue(1)].ExpiresAt)
}

func TestPlanSourceApplyNormalDeliveryFixesExpiryOfEndedValueInsteadOfDeleting(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 10), deliveryKind{})
	next := append(batch(1, 9), delivered(10, -time.Hour, time.Hour))
	plan := list.deliver(next, deliveryKind{})

	require.False(t, plan.Held)
	require.Empty(t, plan.Delete)
	require.Contains(t, list.rows, planValue(10))
	require.Equal(t, span(1, 9), list.matched())
}

func TestPlanSourceApplyConfirmRemovesOnlyUpToAccepted(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 10), deliveryKind{})
	require.True(t, list.deliver(batch(1, 3), deliveryKind{}).Held)

	// Người bấm đã thấy 6 mà lúc áp mất 7: vẫn giữ.
	plan := list.deliver(batch(1, 3), deliveryKind{accept: 6})
	require.True(t, plan.Held)
	require.Equal(t, span(1, 10), list.matched())

	plan = list.deliver(batch(1, 3), deliveryKind{accept: 7})
	require.False(t, plan.Held)
	require.Equal(t, span(1, 3), list.matched())
}

// Đã giữ thì chỉ tự thả khi không mất gì: thêm dần, nguồn trả rỗng hay trả bản cũ, giá trị hết hạn, loại trừ hay
// thu hồi đều không làm một giá trị đang được đối chiếu bị gỡ mà không ai xác nhận (06.17 mục 21.3).
func TestPlanSourceApplyHeldListNeverLosesAMatchedValueByItself(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 10), deliveryKind{})
	require.True(t, list.deliver(batch(100, 101), deliveryKind{}).Held)

	for _, values := range [][]SourceIoc{batch(100, 130), nil, batch(1, 9), batch(100, 200)} {
		plan := list.deliver(values, deliveryKind{})
		require.True(t, plan.Held, "bản còn thiếu dù chỉ một giá trị thì vẫn giữ")
		require.Empty(t, plan.Delete)
		require.Subset(t, list.matched(), span(1, 10))
	}

	// Nguồn đưa đủ mọi giá trị đang được đối chiếu thì tự thả.
	all := append(batch(1, 10), batch(100, 200)...)
	plan := list.deliver(all, deliveryKind{})
	require.False(t, plan.Held)
}

func TestPlanSourceApplyHeldListReleasesWhenNothingLeftToLose(t *testing.T) {
	list := newPlanList(t)
	list.deliver([]SourceIoc{delivered(1, day, day), delivered(2, day, day)}, deliveryKind{})
	require.True(t, list.deliver(batch(3, 3), deliveryKind{}).Held)

	list.now = planNow.Add(2 * day) // Hai giá trị cũ đã hết hạn tự nhiên, rời M.
	plan := list.deliver(batch(3, 3), deliveryKind{})
	require.False(t, plan.Held)
}

func TestPlanSourceApplyHeldListStillTakesNewValues(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 10), deliveryKind{})
	plan := list.deliver(batch(100, 102), deliveryKind{})

	require.True(t, plan.Held)
	require.Equal(t, 3, plan.Added)
	require.Equal(t, append(span(1, 10), 100, 101, 102), list.matched())
}

// Thu hồi trong lúc giữ: phiên bản mà dòng mang đã được cập nhật theo bản giao, nên giao lại cùng phiên bản không làm
// giá trị sống lại (06.17 mục 21.3, trái Q10 nếu sai).
func TestPlanSourceApplyRevocationDuringHoldStaysRevoked(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 4), deliveryKind{})
	newer := []SourceIoc{delivered(1, 30*day, time.Hour)}
	require.True(t, list.deliver(newer, deliveryKind{}).Held)
	require.True(t, list.deliver([]SourceIoc{delivered(1, -time.Hour, time.Minute)}, deliveryKind{}).Held)

	list.revoke(1)
	list.deliver(newer, deliveryKind{})
	require.True(t, list.rows[planValue(1)].Revoked)
	require.NotContains(t, list.matched(), 1)
}

func TestPlanSourceApplyRevocationSurvivesEndedNewerVersion(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 4), deliveryKind{})
	list.revoke(1)
	// Nguồn kết thúc chỉ dấu bằng phiên bản mới: không còn hạn thì không phải phát hành lại.
	list.deliver(append(batch(2, 4), delivered(1, -time.Hour, time.Minute)), deliveryKind{})
	require.True(t, list.rows[planValue(1)].Revoked)
}

// Hai chỉ dấu cùng một giá trị, cái mới đã kết thúc, cái cũ còn hạn: live_version là của cái cũ nên vẫn thu hồi.
func TestPlanSourceApplyRevocationUsesLiveVersionOnly(t *testing.T) {
	list := newPlanList(t)
	list.deliver([]SourceIoc{delivered(1, 30*day, day)}, deliveryKind{})
	list.revoke(1)
	mixed := delivered(1, 30*day, time.Minute) // source_version: cái mới đã kết thúc.
	mixed.LiveVersion = planNow.Add(-day)      // live_version: cái cũ còn hạn.
	list.deliver([]SourceIoc{mixed}, deliveryKind{})
	require.True(t, list.rows[planValue(1)].Revoked)

	list.deliver([]SourceIoc{delivered(1, 30*day, 0)}, deliveryKind{}) // Phát hành lại thật.
	require.False(t, list.rows[planValue(1)].Revoked)
	require.Empty(t, list.memory)
}

// Lượt restore_only không xoá trí nhớ và không gỡ dấu bằng việc xoá trí nhớ; lần giao thường sau đó mới gỡ (bước 5
// trừ restore_only; dấu trên dòng được so với trí nhớ ở "khác").
func TestPlanSourceApplyRestoreOnlyKeepsRevocationUntilNormalDelivery(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 2), deliveryKind{})
	list.revoke(1)
	republished := []SourceIoc{delivered(1, 30*day, time.Minute), delivered(2, 30*day, day)}

	list.deliver(republished, deliveryKind{restoreOnly: true})
	require.True(t, list.rows[planValue(1)].Revoked)

	plan := list.deliver(republished, deliveryKind{})
	require.False(t, list.rows[planValue(1)].Revoked)
	require.True(t, plan.Changed)
}

func TestPlanSourceApplyRestoreOnlyAddsAndExtendsButNeverRemoves(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 3), deliveryKind{})
	// Bản chép: thiếu 3, có thêm 4, rút hạn 1, gia hạn 2.
	mirror := []SourceIoc{delivered(1, 10*day, day), delivered(2, 60*day, day), delivered(4, 30*day, day)}
	plan := list.deliver(mirror, deliveryKind{restoreOnly: true})

	require.False(t, plan.Held)
	require.Empty(t, plan.Delete)
	require.Equal(t, span(1, 4), list.matched())
	require.Equal(t, planNow.Add(30*day), list.rows[planValue(1)].ExpiresAt, "không rút hạn")
	require.Equal(t, planNow.Add(60*day), list.rows[planValue(2)].ExpiresAt, "được gia hạn")
}

// Bản chép cũ hơn danh sách (phiên bản của dòng mới hơn) không làm dòng sống lại hay đổi.
func TestPlanSourceApplyRestoreOnlySkipsValuesOlderThanTheRow(t *testing.T) {
	list := newPlanList(t)
	list.deliver([]SourceIoc{delivered(1, 30*day, day), delivered(2, 30*day, day)}, deliveryKind{})
	// Nguồn kết thúc 2 (sửa hạn về quá khứ) ở phiên bản mới.
	list.deliver([]SourceIoc{delivered(1, 30*day, day), delivered(2, -time.Hour, time.Hour)}, deliveryKind{})
	require.Equal(t, []int{1}, list.matched())

	plan := list.deliver([]SourceIoc{delivered(1, 30*day, day), delivered(2, 30*day, day)}, deliveryKind{restoreOnly: true})
	require.Empty(t, plan.Write)
	require.Equal(t, []int{1}, list.matched())
}

func TestPlanSourceApplyRestoreOnlyThatLosesMostRaisesHeld(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 10), deliveryKind{})
	plan := list.deliver(batch(100, 100), deliveryKind{restoreOnly: true})

	require.True(t, plan.Held)
	require.Equal(t, append(span(1, 10), 100), list.matched())
	// Lần giao thường sau đó không gỡ gì.
	require.Empty(t, list.deliver(batch(100, 100), deliveryKind{}).Delete)
}

func TestPlanSourceApplyRestoreOnlyNeverReleasesAHold(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 4), deliveryKind{})
	require.True(t, list.deliver(batch(1, 1), deliveryKind{}).Held)
	plan := list.deliver(batch(1, 4), deliveryKind{restoreOnly: true})
	require.True(t, plan.Held)
}

func TestPlanSourceApplyRestoreOnlyWithNothingChangesNothing(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 4), deliveryKind{})
	plan := list.deliver(nil, deliveryKind{restoreOnly: true})

	require.False(t, plan.Held, "bản rỗng không thêm được gì nên cũng không bật cờ giữ")
	require.Empty(t, plan.Write)
	require.Empty(t, plan.Delete)
	require.False(t, plan.Changed)
}

// fill: giá trị đang được đối chiếu ở danh sách khác không tốn ngân sách 50.000 (06.17 mục 21.4).
func TestPlanSourceApplyOverlapDoesNotConsumeSharedBudget(t *testing.T) {
	list := newPlanList(t)
	list.max = 20_000
	// Danh sách tay 15.000, nguồn khác 20.000 trùng 15.000 với nguồn này: tổng khác nhau 40.000.
	for n := 100_000; n < 115_000; n++ {
		list.elsewhere[planValue(n)] = true
	}
	for n := 1; n <= 15_000; n++ {
		list.elsewhere[planValue(n)] = true
	}
	for n := 200_000; n < 205_000; n++ {
		list.elsewhere[planValue(n)] = true
	}
	list.otherRows = 20_000
	var values []SourceIoc
	for n := 1; n <= 20_000; n++ {
		values = append(values, delivered(n, 30*day, day))
	}
	plan := list.deliver(values, deliveryKind{})

	require.Zero(t, plan.Dropped, "phần trùng không chiếm thêm chỗ, nên nguồn này giữ đủ 20.000")
	require.Len(t, list.rows, 20_000)
}

// Hết ngân sách 50.000 thì bỏ giá trị mới, nhưng vẫn lấy giá trị không tốn ngân sách đứng sau nó.
func TestPlanSourceApplyBudgetSkipsOnlyValuesThatCostBudget(t *testing.T) {
	list := newPlanList(t)
	for n := 1000; n < 1000+49_999; n++ {
		list.elsewhere[planValue(n)] = true
	}
	list.elsewhere[planValue(3)] = true // Đã đủ 50.000: còn 0 ngân sách cho giá trị mới.
	list.excluded[planValue(4)] = true  // Bị loại trừ: không được đối chiếu nên không tốn.
	plan := list.deliver(batch(1, 4), deliveryKind{})

	require.Equal(t, 2, plan.Dropped)
	require.Contains(t, list.rows, planValue(3))
	require.Contains(t, list.rows, planValue(4))
}

func TestSourceCap(t *testing.T) {
	tests := []struct {
		name           string
		max, otherRows int
		want           int
	}{
		{name: "trần của nguồn", max: 20_000, otherRows: 0, want: 20_000},
		{name: "phần còn lại của 40.000", max: 20_000, otherRows: 30_000, want: 10_000},
		{name: "các nguồn khác đã chiếm hết", max: 20_000, otherRows: 45_000, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, sourceCap(tt.max, tt.otherRows))
		})
	}
}

func TestPlanSourceApplyLoweredCapTrimsWithoutGuard(t *testing.T) {
	list := newPlanList(t)
	list.deliver(batch(1, 10), deliveryKind{})
	list.max = 3
	plan := list.deliver(batch(1, 10), deliveryKind{})

	require.False(t, plan.Held)
	require.Equal(t, 7, plan.Dropped)
	require.Len(t, list.matched(), 3)
}
