package agentsim

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Tệp này giữ sổ bộ nhận diện (06.20 mục 24.1) và mọi cách nó đổi (mục 24.4), dưới dạng hàm thuần: không đụng đĩa, mạng hay
// đồng hồ. Bên gọi (contentAgent) ghi kết quả xuống đĩa trong một lần rồi mới làm theo.
//
// Chữ dùng như LLD: R là bản đang chạy, P là bản trước còn trên đĩa, T là bản đang được giao.

const (
	// maxWithdrawals: số lệnh rút Agent nhớ, bằng số server gửi tối đa. Đầy thì quên lệnh có dấu nhỏ nhất.
	maxWithdrawals = 16
	// maxCrashedPackages: số gói mà sổ còn nhớ số lần chết.
	maxCrashedPackages = 32
	// maxContentCrashes: chết đủ chừng này lần vì một gói thì gói đó hỏng trên Máy này.
	maxContentCrashes = 3
	// trustedAfter: chạy yên tổng cộng chừng này thì gói tin được, và thôi đếm lần chết.
	trustedAfter = 8 * time.Hour
)

// Tên ngắn của các lý do, để mã dưới đây đọc được.
const (
	contentInvalid = uplinkv1.ContentFailure_CONTENT_FAILURE_PACKAGE_INVALID
	contentStorage = uplinkv1.ContentFailure_CONTENT_FAILURE_STORAGE
	contentEngine  = uplinkv1.ContentFailure_CONTENT_FAILURE_ENGINE
	contentCrash   = uplinkv1.ContentFailure_CONTENT_FAILURE_CRASH
)

// contentRef chỉ đúng một gói: hai gói cùng phiên bản mà khác nội dung là hai gói. So được bằng ==.
type contentRef struct {
	Version string `json:"version"` // Ba số "1.2.0", đã kiểm khuôn; rỗng là không có gói nào.
	ID      string `json:"id"`      // Mã nội dung (SHA-256 của manifest) viết hex.
}

// dir trả tên thư mục của gói trong contentDisk.
func (r contentRef) dir() string { return r.Version + "-" + r.ID }

// contentSet là một bộ nhận diện nằm trọn trên đĩa: R hoặc P.
type contentSet struct {
	contentRef
	Mark    int64 `json:"mark"`              // Dấu của quyết định mà Máy dùng bản này theo.
	Trusted bool  `json:"trusted,omitempty"` // Đã chạy yên đủ trustedAfter: từ đó Máy chết là vì chuyện khác.
}

// contentWithdrawal là một lệnh rút (mục 23.3): mọi bản cao hơn Above mà Máy dùng theo dấu nhỏ hơn Mark thì phải rời.
type contentWithdrawal struct {
	Above string `json:"above"` // Rỗng là mọi bản.
	Mark  int64  `json:"mark"`
}

// contentCrashes là số lần Máy chết đột ngột vì một gói.
type contentCrashes struct {
	contentRef
	Count int `json:"count"`
}

// contentLoading là lần nạp đang làm, ghi ngay trước khi bảo công cụ quét nạp.
type contentLoading struct {
	contentRef
	Mark int64 `json:"mark"` // Dấu của T lúc xin phép; đi vào lần lỗi nếu lần nạp hỏng.
	// LargestMark: dấu lớn nhất trong nội dung lúc được phép, thành dấu của R khi nạp xong. Lấy dấu lúc nạp xong thì một bản vừa
	// bị bỏ giữa lúc nạp trông như được dùng theo quyết định mới hơn cả lệnh bỏ nó.
	LargestMark int64 `json:"largest_mark"`
}

// contentFailure là lần gần nhất một bản không dùng được.
type contentFailure struct {
	contentRef
	Mark     int64                   `json:"mark"`   // ContentTargetV1.mark lúc đó.
	Reason   uplinkv1.ContentFailure `json:"reason"` // Vì sao.
	Detail   string                  `json:"detail"` // Lời giải thích.
	Reported bool                    `json:"reported,omitempty"`
}

// stopMarker nói lần chạy trước đã dừng thế nào. Chỉ Agent đọc và ghi; sổ chạy thử của bộ khởi động (trialLog) là chuyện khác.
type stopMarker string

const (
	stoppedClean  stopMarker = "clean"   // Dừng sạch, hoặc chưa có sổ.
	stopRunning   stopMarker = "running" // Đang chạy: khởi động mà còn thấy dấu này là vừa chết đột ngột.
	stopAgentTest stopMarker = "trial"   // Đang chạy thử bản Agent mới: chết lúc này không tính vào sổ này.
)

// contentLedger là nội dung sổ. Coi như không đổi được: mọi hàm trả bản mới và không sửa các con trỏ, danh sách bản cũ đang
// giữ, để ghi đĩa lỗi thì bản cũ còn nguyên.
type contentLedger struct {
	// Content: ContentTargetV1 gần nhất, đúng byte server gửi, để chuỗi băm khai trong Hello khớp. nil khi chưa nhận lần nào.
	Content []byte `json:"content"`
	// Running là R; nil thì Máy chạy không có bộ nhận diện.
	Running *contentSet `json:"running,omitempty"`
	// Previous là P; nil thì không có gì để về.
	Previous *contentSet `json:"previous,omitempty"`
	// Withdrawals: các lệnh rút đã nhận, mới nhất trước.
	Withdrawals []contentWithdrawal `json:"withdrawals,omitempty"`
	// SeenMark: dấu lớn nhất từng thấy, kể cả của lệnh rút. Chỉ tăng.
	SeenMark int64 `json:"seen_mark"`
	// Crashes: số lần chết của từng gói chưa tin được.
	Crashes []contentCrashes `json:"crashes,omitempty"`
	// Quiet: R đã chạy yên tổng cộng bao lâu, tính bằng nano giây.
	Quiet time.Duration `json:"quiet"`
	// Failure: lần lỗi gần nhất; nil khi không có.
	Failure *contentFailure `json:"failure,omitempty"`
	// Loading: lần nạp đang làm; nil khi không có.
	Loading *contentLoading `json:"loading,omitempty"`
	// RunID: 16 byte ngẫu nhiên, đổi sau mỗi lần chết. Server đếm số RunID đã xin nạp mà không có kết quả.
	RunID []byte `json:"run_id"`
	// Stop: dấu dừng.
	Stop stopMarker `json:"stop"`
	// Quarantined: số tệp đã cách ly từ lúc nạp R.
	Quarantined uint32 `json:"quarantined"`
	// AgentID: bản cài mà sổ này đã theo. Khác danh tính đang dùng nghĩa là Máy vừa đăng ký lại.
	AgentID string `json:"agent_id"`
	// CA: SHA-256 của chứng chỉ CA gốc ở lần đăng ký đó, để biết đăng ký lại có phải với cùng server không. nil là không biết.
	CA []byte `json:"ca,omitempty"`
}

// contentTarget là ContentTargetV1 đã kiểm: T, dấu của nó và các lệnh rút đi kèm.
type contentTarget struct {
	contentRef
	Mark        int64
	Jitter      time.Duration // Khoảng rải giờ bắt đầu tải.
	Withdrawals []contentWithdrawal
}

// parseContentTarget giải mã và kiểm một ContentTargetV1. Trả lỗi khi sai khuôn; mục policy khi đó báo INVALID_CONTENT và sổ
// không đổi.
func parseContentTarget(content []byte) (contentTarget, error) {
	var sent uplinkv1.ContentTargetV1
	if err := proto.Unmarshal(content, &sent); err != nil {
		return contentTarget{}, fmt.Errorf("giải mã bộ nhận diện phải dùng: %w", err)
	}
	target := contentTarget{Mark: sent.GetMark(), Jitter: time.Duration(sent.GetJitterSeconds()) * time.Second}
	if sent.GetVersion() != "" {
		if _, err := packagecontract.ParseVersion(sent.GetVersion()); err != nil {
			return contentTarget{}, err
		}
		if len(sent.GetManifestSha256()) != sha256.Size {
			return contentTarget{}, errors.New("mã nội dung của gói không đủ 32 byte")
		}
		target.contentRef = contentRef{Version: sent.GetVersion(), ID: hex.EncodeToString(sent.GetManifestSha256())}
	}
	for _, w := range sent.GetWithdrawals() {
		if w.GetAboveVersion() != "" {
			if _, err := packagecontract.ParseVersion(w.GetAboveVersion()); err != nil {
				return contentTarget{}, fmt.Errorf("lệnh rút: %w", err)
			}
		}
		target.Withdrawals = append(target.Withdrawals, contentWithdrawal{Above: w.GetAboveVersion(), Mark: w.GetMark()})
	}
	return target, nil
}

// largestMark trả dấu lớn nhất trong nội dung, kể cả của lệnh rút.
func (t contentTarget) largestMark() int64 {
	largest := t.Mark
	for _, w := range t.Withdrawals {
		largest = max(largest, w.Mark)
	}
	return largest
}

// target trả nội dung đang giữ, đã kiểm lúc nhận; giá trị rỗng khi chưa nhận lần nào.
func (l contentLedger) target() contentTarget {
	target, err := parseContentTarget(l.Content)
	if err != nil {
		return contentTarget{} // Lúc mở sổ đã bỏ nội dung sai, nên không tới đây.
	}
	return target
}

// higherVersion cho biết phiên bản a cao hơn b, so từng số. b rỗng thì mọi phiên bản đều cao hơn, như trong lệnh rút.
func higherVersion(a, b string) bool {
	left, err := packagecontract.ParseVersion(a)
	if err != nil {
		return false // a rỗng: không có bản nào để so.
	}
	right, err := packagecontract.ParseVersion(b)
	return err != nil || left.Compare(right) > 0
}

// withdrawn cho biết bản version, dùng theo dấu mark, có bị một lệnh trong sổ rút không: cùng phép so cho R, P và T (mục 23.3).
func (l contentLedger) withdrawn(version string, mark int64) bool {
	return slices.ContainsFunc(l.Withdrawals, func(w contentWithdrawal) bool { return w.Mark > mark && higherVersion(version, w.Above) })
}

// mergeWithdrawals gộp các lệnh mới nhận vào sổ. Lệnh cũ thôi nhớ khi có lệnh mới hơn rút từ chỗ thấp hơn hoặc bằng: Máy phải
// làm theo lệnh cũ thì cũng phải làm theo lệnh mới. Trả danh sách mới nhất trước, tối đa maxWithdrawals.
func mergeWithdrawals(held, received []contentWithdrawal) []contentWithdrawal {
	all := slices.Concat(received, held)
	slices.SortStableFunc(all, func(a, b contentWithdrawal) int {
		switch {
		case a.Mark > b.Mark:
			return -1
		case a.Mark < b.Mark:
			return 1
		}
		return 0
	})
	var kept []contentWithdrawal
	for _, w := range all {
		// Mọi lệnh đã giữ đều mới hơn hoặc cùng dấu với w; lệnh nào không rút từ chỗ cao hơn w thì đã nói hết ý của w.
		covered := slices.ContainsFunc(kept, func(newer contentWithdrawal) bool {
			return newer.Above == w.Above || (newer.Mark > w.Mark && !higherVersion(newer.Above, w.Above))
		})
		if !covered {
			kept = append(kept, w)
		}
	}
	return kept[:min(len(kept), maxWithdrawals)]
}

// absorb chép nội dung đang giữ vào sổ, chạy trước mỗi lần xét (mục 24.2): gộp lệnh rút, nâng dấu lớn nhất từng thấy, và khi T
// chính là R thì nâng dấu của R, vì server vừa xác nhận Máy nên dùng bản này.
func (l contentLedger) absorb(target contentTarget) contentLedger {
	l.Withdrawals = mergeWithdrawals(l.Withdrawals, target.Withdrawals)
	l.SeenMark = max(l.SeenMark, target.largestMark())
	if l.runs(target.contentRef) {
		running := *l.Running
		running.Mark = max(running.Mark, target.largestMark())
		l.Running = &running
	}
	return l
}

// runningRef trả gói R; giá trị rỗng khi không có.
func (l contentLedger) runningRef() contentRef {
	if l.Running == nil {
		return contentRef{}
	}
	return l.Running.contentRef
}

// runs cho biết R là đúng gói ref.
func (l contentLedger) runs(ref contentRef) bool {
	return l.Running != nil && l.Running.contentRef == ref
}

// crashes trả số lần chết đã ghi của gói ref.
func (l contentLedger) crashes(ref contentRef) int {
	for _, c := range l.Crashes {
		if c.contentRef == ref {
			return c.Count
		}
	}
	return 0
}

// crashedOut cho biết gói ref đã làm Máy này chết đủ số lần.
func (l contentLedger) crashedOut(ref contentRef) bool { return l.crashes(ref) >= maxContentCrashes }

// addCrash tăng số lần chết của gói ref. Đầy thì quên gói có phiên bản thấp nhất, trừ R, P và chính ref: quên ref thì nó không
// bao giờ đếm tới ba.
func (l contentLedger) addCrash(ref contentRef) contentLedger {
	count := l.crashes(ref) + 1
	rest := slices.DeleteFunc(slices.Clone(l.Crashes), func(c contentCrashes) bool { return c.contentRef == ref })
	for len(rest) >= maxCrashedPackages {
		lowest := -1
		for i, c := range rest {
			if l.runs(c.contentRef) || (l.Previous != nil && l.Previous.contentRef == c.contentRef) {
				continue
			}
			if lowest < 0 || higherVersion(rest[lowest].Version, c.Version) {
				lowest = i
			}
		}
		rest = slices.Delete(rest, lowest, lowest+1) // R và P chỉ là hai dòng, nên luôn tìm được.
	}
	l.Crashes = append(rest, contentCrashes{contentRef: ref, Count: count})
	return l
}

// failed ghi lần lỗi gần nhất, chưa báo server.
//
// Tham số:
//   - ref, mark: gói và dấu của quyết định đã giao nó.
//   - reason, detail: vì sao.
func (l contentLedger) failed(ref contentRef, mark int64, reason uplinkv1.ContentFailure, detail string) contentLedger {
	l.Failure = &contentFailure{contentRef: ref, Mark: mark, Reason: reason, Detail: detail}
	return l
}

// failedAgain ghi rằng T, gói từng làm Máy chết đủ số lần, vừa được giao lại và Agent không thử (dòng 7 của mục 24.2).
func (l contentLedger) failedAgain(target contentTarget) contentLedger {
	return l.failed(target.contentRef, target.Mark, contentCrash, crashDetail(l.crashes(target.contentRef)))
}

// crashDetail là lời giải thích của lý do CRASH.
func crashDetail(count int) string {
	return fmt.Sprintf("Máy chết đột ngột %d lần vì gói này", count)
}

// permitted ghi "lần nạp đang làm" và xoá lần lỗi, ngay trước khi bảo công cụ quét nạp.
//
// Tham số:
//   - ref, mark: gói được phép nạp và dấu của nó.
//   - largest:   dấu lớn nhất trong nội dung lúc được phép.
func (l contentLedger) permitted(ref contentRef, mark, largest int64) contentLedger {
	l.Loading = &contentLoading{contentRef: ref, Mark: mark, LargestMark: largest}
	l.Failure = nil
	return l
}

// loaded ghi rằng công cụ quét đã nhận gói đang nạp: gói đó thành R, R cũ thành P. R cũ bị rút hay hỏng thì giữ P đang có, để
// Máy không bao giờ về một bản xấu. Gọi khi Loading khác nil.
func (l contentLedger) loaded() contentLedger {
	next := contentSet{contentRef: l.Loading.contentRef, Mark: l.Loading.LargestMark}
	if l.Previous != nil && l.Previous.contentRef == next.contentRef {
		next.Trusted = l.Previous.Trusted
		l.Previous = nil // Bản vừa nạp chính là P: không thể vừa chạy vừa là chỗ để về.
	}
	if old := l.Running; old != nil && !l.withdrawn(old.Version, old.Mark) && !l.crashedOut(old.contentRef) {
		l.Previous = old
	}
	return l.running(&next)
}

// running đổi R, và đưa về 0 mọi số chỉ nói về R cũ.
func (l contentLedger) running(next *contentSet) contentLedger {
	l.Running, l.Loading, l.Quiet, l.Quarantined = next, nil, 0, 0
	return l
}

// loadFailed ghi rằng công cụ quét không nhận gói đang nạp; R không bị đụng tới. Gọi khi Loading khác nil.
func (l contentLedger) loadFailed(detail string) contentLedger {
	loading := *l.Loading
	l.Loading = nil
	return l.failed(loading.contentRef, loading.Mark, contentEngine, detail)
}

// previousUsable cho biết Máy có được tự về P không: còn trên đĩa, không bị rút, chưa làm Máy chết đủ số lần.
func (l contentLedger) previousUsable() bool {
	return l.Previous != nil && !l.withdrawn(l.Previous.Version, l.Previous.Mark) && !l.crashedOut(l.Previous.contentRef)
}

// noUsable cho biết Máy đang không có bản nào dùng được: không có R, hoặc R bị rút theo sổ. Gửi trong ContentLoadRequest.
func (l contentLedger) noUsable() bool {
	return l.Running == nil || l.withdrawn(l.Running.Version, l.Running.Mark)
}

// died ghi một lần chết đột ngột (mục 24.4): tính cho gói đang nạp; không có thì cho R khi R chưa tin được; còn lại không gói nào.
//
// runID là mã mới, luôn được ghi. Trả sổ mới, và true khi R vừa hỏng: đây là sự việc của dòng 2 mục 24.2.
func (l contentLedger) died(runID []byte) (next contentLedger, broke bool) {
	l.RunID = runID
	switch {
	case l.Loading != nil:
		loading := *l.Loading
		l.Loading = nil
		l = l.addCrash(loading.contentRef)
		if l.crashedOut(loading.contentRef) {
			l = l.failed(loading.contentRef, loading.Mark, contentCrash, crashDetail(l.crashes(loading.contentRef)))
		}
	case l.Running != nil && !l.Running.Trusted:
		running := *l.Running
		l = l.addCrash(running.contentRef)
		l.Quiet = 0
		if l.crashedOut(running.contentRef) {
			return l.failed(running.contentRef, running.Mark, contentCrash, crashDetail(l.crashes(running.contentRef))), true
		}
	}
	return l, false
}

// started ghi việc Agent vừa khởi động, trước khi mở công cụ quét: tính lần chết của lần chạy trước nếu có, bỏ "lần nạp đang
// làm", và đặt dấu dừng mới. Tất cả nằm trong một lần ghi: tách làm hai thì mất điện ở giữa là một lần chết bị đếm hai lần.
//
// Tham số:
//   - trial: Agent đang chạy thử bản mới (06.21 mục 8.4).
//   - runID: mã mới, dùng khi vừa chết hoặc sổ chưa có mã.
//
// Trả sổ mới, và true khi R vừa hỏng.
func (l contentLedger) started(trial bool, runID []byte) (next contentLedger, broke bool) {
	if l.Stop == stopRunning {
		l, broke = l.died(runID)
	}
	l.Loading = nil
	if len(l.RunID) == 0 {
		l.RunID = runID
	}
	return l.marked(trial), broke
}

// marked đặt dấu dừng của một Agent đang chạy; trial như started.
func (l contentLedger) marked(trial bool) contentLedger {
	l.Stop = stopRunning
	if trial {
		l.Stop = stopAgentTest
	}
	return l
}

// stopped ghi dấu dừng sạch và bỏ "lần nạp đang làm". Không đổi gì khác: tắt mở máy bình thường không phải là một lần chết.
func (l contentLedger) stopped() contentLedger {
	l.Stop, l.Loading = stoppedClean, nil
	return l
}

// quiet cộng thêm một khoảng R chạy yên. Đủ trustedAfter thì R tin được và số lần chết của nó được xoá.
func (l contentLedger) quiet(more time.Duration) contentLedger {
	if l.Running == nil || l.Running.Trusted || more <= 0 {
		return l
	}
	l.Quiet += more
	if l.Quiet < trustedAfter {
		return l
	}
	running := *l.Running
	running.Trusted = true
	l.Running, l.Quiet = &running, 0
	l.Crashes = slices.DeleteFunc(slices.Clone(l.Crashes), func(c contentCrashes) bool { return c.contentRef == running.contentRef })
	return l
}

// enrolled ghi việc Máy vừa có danh tính agentID, do server có CA gốc mang chuỗi băm ca cấp (Đ37). ca nil là không biết.
//
// Cùng server thì giữ nguyên sổ, trừ số tệp đã cách ly: dấu vẫn do server đó cấp nên vẫn so được. Server khác, hoặc sổ chưa
// biết CA của lần trước, thì xoá mọi dấu, các lệnh rút, lần lỗi và nội dung; giữ bộ nhận diện và số lần chết, vì chúng nói về
// gói và về Máy.
func (l contentLedger) enrolled(agentID string, ca []byte) contentLedger {
	l.AgentID, l.Quarantined = agentID, 0
	if len(ca) > 0 && bytes.Equal(l.CA, ca) {
		return l
	}
	l.CA, l.Content, l.Withdrawals, l.SeenMark, l.Failure = ca, nil, nil, 0, nil
	for _, set := range []**contentSet{&l.Running, &l.Previous} {
		if *set != nil {
			unmarked := **set
			unmarked.Mark = 0
			*set = &unmarked
		}
	}
	return l
}

// status đổi sổ thành phần bộ nhận diện của một Status.
func (l contentLedger) status() *uplinkv1.ContentStatus {
	status := &uplinkv1.ContentStatus{SeenMark: l.SeenMark, Quarantined: l.Quarantined}
	if l.Running != nil {
		status.LoadedVersion, status.ActedMark = l.Running.Version, l.Running.Mark
		status.Crashes = uint32(l.crashes(l.Running.contentRef)) // #nosec G115 -- bộ đếm chỉ tăng từng một, không âm
	}
	if l.Failure != nil {
		status.FailedVersion, status.FailedMark = l.Failure.Version, l.Failure.Mark
		status.Failure, status.Detail = l.Failure.Reason, cutRunes(l.Failure.Detail, commandDetailRunes)
	}
	return status
}

// reported ghi rằng một Status mang sent đã được Ack: lần lỗi trong đó coi như đã báo. Lần lỗi mới hơn thì vẫn chưa.
func (l contentLedger) reported(sent *uplinkv1.ContentStatus) contentLedger {
	f := l.Failure
	if f == nil || f.Reported || sent.GetFailedVersion() != f.Version || sent.GetFailedMark() != f.Mark || sent.GetFailure() != f.Reason {
		return l
	}
	told := *f
	told.Reported = true
	l.Failure = &told
	return l
}

// owesReport cho biết còn một lần lỗi chưa Status nào được Ack mang theo. Còn vậy thì Agent chưa được xin nạp gì (Đ31): được phép
// nạp là xoá lần lỗi, và server không bao giờ biết tới nó.
func (l contentLedger) owesReport() bool { return l.Failure != nil && !l.Failure.Reported }
