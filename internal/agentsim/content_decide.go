package agentsim

// Tệp này là bảng ưu tiên của 06.20 mục 24.2: có phải đổi bộ nhận diện không, và đổi thế nào. Hàm thuần trên sổ, nên bài thử đi
// hết các dòng bằng dữ liệu.

// contentAction là việc phải làm sau một lần xét; đúng một trong năm việc ở mục 24.5.
type contentAction int

const (
	contentWait contentAction = iota // Dòng 1: đang có lần nạp chưa xong.
	contentKeep                      // Dòng 3, 7: giữ như đang có.
	contentLoad                      // Dòng 5, 6: tải, xin phép, nạp T.
	contentBack                      // Dòng 2, 4: về P, không hỏi ai.
	contentNone                      // Dòng 2: chạy không có bộ nhận diện.
)

// contentDecision là kết quả một lần xét.
type contentDecision struct {
	Do       contentAction
	NoUsable bool // Với contentLoad: Máy đang không có bản nào dùng được; gửi trong ContentLoadRequest.
	// CrashAgain, với contentKeep: T từng làm Máy này chết đủ số lần mà lần lỗi trong sổ chưa nói về dấu này. Ghi lại để trang
	// không hiện Máy là "đang nạp".
	CrashAgain bool
}

// decide đi từ trên xuống bảng ở mục 24.2; dòng nào đúng trước thì trả việc của dòng đó. Gọi sau khi đã absorb nội dung.
//
// Tham số:
//   - target: T, có thể rỗng.
//   - broke:  R vừa hỏng, trong chính lần ghi sổ này. Là một sự việc, không phải trạng thái: xét "số lần chết đã đủ ba" thì bản
//     vừa được thử lại theo dòng 6 và đang chạy tốt bị đuổi ngay.
func (l contentLedger) decide(target contentTarget, broke bool) contentDecision {
	if l.Loading != nil { // Dòng 1.
		return contentDecision{Do: contentWait}
	}
	if broke { // Dòng 2.
		if l.previousUsable() {
			return contentDecision{Do: contentBack}
		}
		return contentDecision{Do: contentNone}
	}
	assigned := target.Version != ""
	if assigned && l.runs(target.contentRef) { // Dòng 3.
		return contentDecision{Do: contentKeep}
	}
	noUsable := l.noUsable()
	if l.Running != nil && noUsable && l.previousUsable() { // Dòng 4, đứng trên dòng 5: rời bản xấu không được chờ mạng hay đĩa.
		return contentDecision{Do: contentBack}
	}
	if !assigned || l.withdrawn(target.Version, target.Mark) {
		return contentDecision{Do: contentKeep} // Dòng 7.
	}
	broken := l.brokenHere(target)
	// Cùng số mà khác nội dung cũng là phải đổi; cùng cả nội dung thì đã dừng ở dòng 3.
	wanted := noUsable || target.Version == l.Running.Version || higherVersion(target.Version, l.Running.Version)
	if (wanted && !broken) || (noUsable && broken) { // Dòng 5, rồi dòng 6.
		return contentDecision{Do: contentLoad, NoUsable: noUsable}
	}
	return contentDecision{Do: contentKeep, CrashAgain: l.owesCrash(target)} // Dòng 7.
}

// brokenHere cho biết T hỏng trên Máy này: đã làm Máy chết đủ số lần, hoặc công cụ quét đã từ chối đúng gói này ở một dấu không
// nhỏ hơn dấu đang giao. STORAGE và PACKAGE_INVALID không phải là hỏng: đĩa có thể đã dọn, gói có thể đã được nhập lại.
func (l contentLedger) brokenHere(target contentTarget) bool {
	if l.crashedOut(target.contentRef) {
		return true
	}
	f := l.Failure
	return f != nil && f.Reason == contentEngine && f.contentRef == target.contentRef && f.Mark >= target.Mark
}

// owesCrash cho biết phải ghi lại CRASH với dấu của T không: T từng làm Máy chết đủ số lần, và lần lỗi trong sổ chưa nói về T với
// dấu này. Lần lỗi trước đó phải báo xong đã, nếu không server không bao giờ biết nó.
func (l contentLedger) owesCrash(target contentTarget) bool {
	if !l.crashedOut(target.contentRef) || l.owesReport() {
		return false
	}
	f := l.Failure
	return f == nil || f.Reason != contentCrash || f.contentRef != target.contentRef || f.Mark < target.Mark
}

// settle xét nội dung đang giữ rồi làm mọi việc chỉ cần sổ: về P, bỏ R, ghi lại CRASH. Xét lại sau mỗi lần đổi R, vì về P xong
// có thể còn phải nạp T.
//
// broke như decide. Trả sổ mới và việc còn phải làm: contentWait, contentKeep hoặc contentLoad.
func (l contentLedger) settle(broke bool) (contentLedger, contentDecision) {
	target := l.target()
	for {
		l = l.absorb(target)
		decision := l.decide(target, broke)
		broke = false
		switch decision.Do {
		case contentBack:
			back := l.Previous
			l.Previous = nil // P vừa thành R; bản xấu không bao giờ là chỗ để về.
			l = l.running(back)
		case contentNone:
			l.Previous = nil
			l = l.running(nil)
		default:
			if decision.CrashAgain {
				l = l.failedAgain(target)
			}
			return l, decision
		}
	}
}
