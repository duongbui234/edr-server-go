package updateservice

// Soát kho (06.20 mục 7.1 và 7.4): làm cho thư mục trên đĩa và dòng trong database khớp lại,
// sau khi mất tệp, khôi phục database, chép volume từ bản sao lưu, hay bị giết giữa chừng.
//
// Tệp này xét các gói có dòng và dọn .staging, .trash; adopt.go xét các thư mục không có dòng.
// Mọi việc chạy trong goroutine Run, mỗi gói hoặc mỗi thư mục một giao dịch có khoá kho, và
// lặp lại bao nhiêu lần cũng ra cùng kết quả. Một gói hỏng chỉ được ghi log, không làm dừng
// lượt soát của các gói khác.

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

// sweep là một lượt soát.
//
// Tham số:
//   - busy: chỗ đích của lượt tải lên chưa kết luận được. Gói ở đó có thể đã đổi chỗ xong mà
//     chưa có dòng, nên để yên cho chính lượt đó làm nốt. Rỗng khi không có lượt nào như vậy.
//   - full: false thì không băm và không nhận lại gì, chỉ làm những việc xong ngay; dùng trước
//     khi mở cổng gRPC.
//
// Trả nil cả khi có gói chưa xử lý được vì lỗi đĩa. Trả lỗi khi PostgreSQL không trả lời, vì
// các gói sau cũng sẽ như vậy, hoặc khi ctx bị huỷ.
func (i *Importer) sweep(ctx context.Context, busy store.Dir, full bool) error {
	live, err := i.packages.live(ctx)
	if err != nil {
		return err
	}
	for _, l := range live {
		if l.home() == busy {
			continue
		}
		if err := i.settlePackage(ctx, l.ID); err != nil {
			if !settledAlone(err) {
				return err
			}
			i.log.WarnContext(ctx, "chưa soát được một gói, giữ nguyên tình trạng của nó", "package_id", l.ID, "err", err)
		}
	}
	if err := i.expireIdle(ctx); err != nil {
		return err
	}
	if err := i.packages.forgetUploads(ctx, i.now().Add(-uploadKept)); err != nil {
		return err
	}
	left := map[store.Dir]string{} // Thư mục còn lại mà không gói nào sở hữu, và vì sao.
	if err := i.clean(ctx, left); err != nil {
		return err
	}
	if err := i.settleUnowned(ctx, busy, full, left); err != nil {
		return err
	}
	if full {
		i.reportUnowned(ctx, left)
	}
	return nil
}

// settledAlone cho biết err chỉ là chuyện của một gói hay một thư mục: đĩa lỗi, hoặc
// PostgreSQL từ chối chính dữ liệu đó. Lượt soát ghi log rồi đi tiếp. Lỗi khác, ví dụ
// PostgreSQL không trả lời, thì dừng lượt soát.
func settledAlone(err error) bool {
	_, disk := errors.AsType[*store.Error](err)
	return disk || rejectedByPostgres(err)
}

// place là một trong các chỗ có thể đang giữ thư mục của một gói.
type place struct {
	Dir     store.Dir               // Thư mục.
	Header  packagecontract.Header  // Phần đầu; rỗng khi không đọc được.
	Package packagecontract.Package // Gói đã kiểm chữ ký số; rỗng khi không khoá nào đang tin đã ký.
	Same    bool                    // package.manifest đúng mã nội dung của gói.
	Trusted bool                    // Có chữ ký số của khoá đang tin, đúng loại gói.
	Missing string                  // Tệp đầu tiên thiếu hay sai cỡ; rỗng khi đủ. Chỉ xét khi Trusted.
}

// usable cho biết Agent tải và cài được gói từ thư mục này.
func (p place) usable() bool { return p.Same && p.Trusted && p.Missing == "" }

// look xem thư mục dir có phải là gói mang mã nội dung content không, và có đủ tệp không. Chỉ
// đọc phần đầu và cỡ tệp.
//
// Trả nil khi không có thư mục. Thiếu tệp hay sai nội dung không phải là lỗi mà nằm trong kết
// quả. Trả thêm *store.Error khi không đọc được đĩa: thư mục có đó, không dùng được lúc này, mà
// cũng chưa kết luận được là thiếu gì.
func (i *Importer) look(dir store.Dir, content []byte) (*place, error) {
	if present, err := i.files.Exists(dir); err != nil || !present {
		return nil, err
	}
	out := &place{Dir: dir, Missing: packagecontract.ManifestFileName}
	header, err := i.files.Header(dir)
	if _, broken := errors.AsType[*packagecontract.RejectError](err); broken || store.IsAbsent(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	id := header.ContentID()
	out.Header, out.Same = header, bytes.Equal(id[:], content)
	if out.Package, err = header.Verify(i.keys); err != nil {
		return out, nil // Không khoá nào đang tin đã ký; Trusted giữ false.
	}
	out.Trusted = true
	missing, err := i.files.Incomplete(dir, out.Package.Manifest.Files)
	if err != nil {
		return out, err // Missing vẫn khác rỗng nên usable là false.
	}
	out.Missing = missing
	return out, nil
}

// settlePackage tính lại tình trạng của gói id và đặt thư mục của nó về đúng chỗ (06.20 mục
// 7.1). Tình trạng là kết quả nhìn đĩa lúc này, không dựa vào lịch sử.
//
// Thư mục được tìm ở cả ba chỗ: .locked/<id>, chỗ Agent tải và .trash/<id>, vì tiến trình có
// thể đã chết giữa lúc đổi chỗ và lúc commit. Chỗ nào đủ tệp thì gói dùng được và thư mục đó về
// chỗ Agent tải. Không chỗ nào đủ thì gói là missing và không thư mục nào bị động tới: có thể
// người vận hành đang chép dở.
//
// Ticket 06 thêm trạng thái locked ở chỗ ghi bên dưới. Trả *store.Error khi đĩa lỗi và chưa kết
// luận được, lúc đó tình trạng giữ nguyên; lỗi khác là lỗi PostgreSQL.
func (i *Importer) settlePackage(ctx context.Context, id uuid.UUID) error {
	for sealed := false; ; sealed = true {
		var arrived *place // Thư mục sắp thành chỗ Agent tải mà chưa được hoàn tất.
		var trash []store.Dir
		err := i.packages.inStoreLock(ctx, func(tx *sql.Tx) error {
			live, err := lockLive(ctx, tx, id)
			if err != nil || live == nil {
				return err
			}
			// .locked trước: khi hai chỗ cùng đủ tệp thì bản ở đó là bản dời đi sau.
			var places []place
			var unread error
			for _, dir := range []store.Dir{store.Locked(id), live.home(), store.Trash(id)} {
				found, err := i.look(dir, live.ManifestSHA256)
				unread = errors.Join(unread, err)
				if found != nil {
					places = append(places, *found)
				}
			}
			// Ticket 06: gói không khoá nào đang tin đã ký phải thành locked và sang .locked/<id>,
			// xét trước mọi nhánh dưới đây. Tới lúc đó thì gói như vậy được để nguyên.
			untrusted := func(p place) bool { return p.Same && !p.Trusted }
			trusted := func(p place) bool { return p.Same && p.Trusted }
			if live.condition() == stateLocked || slices.ContainsFunc(places, untrusted) && !slices.ContainsFunc(places, trusted) {
				return nil
			}
			best := slices.IndexFunc(places, place.usable)
			if best < 0 {
				if unread != nil {
					return unread // Đĩa lỗi khác với không có tệp: chưa nói được là thiếu.
				}
				if live.condition() == stateMissing {
					return nil
				}
				return i.markMissing(ctx, tx, *live, uuid.New(), firstMissing(places, live.home()), i.now())
			}
			chosen := places[best]
			if (live.condition() == stateMissing || chosen.Dir != live.home()) && !sealed {
				arrived = &chosen
				return nil
			}
			if trash, err = i.bringHome(ctx, *live, chosen, places); err != nil {
				return err
			}
			return i.markUsable(ctx, tx, *live, chosen)
		})
		if err != nil {
			return err
		}
		i.discard(ctx, trash...)
		if arrived == nil {
			return nil
		}
		// Có thể người vận hành vừa chép thư mục này vào: đặt quyền, giờ sửa và đẩy xuống đĩa trước
		// khi Agent tải được nó. Có thể mất nhiều giây nên làm khi không giữ khoá kho.
		m := arrived.Package.Manifest
		if err := i.files.Seal(arrived.Dir, m.Files, m.ReleasedAt); err != nil {
			return err
		}
	}
}

// firstMissing trả tên tệp để ghi vào kiểm toán khi gói thiếu tệp: lấy ở chỗ Agent tải, nơi
// người vận hành sẽ xem. Không có thư mục thì tệp đầu tiên thiếu là package.manifest.
func firstMissing(places []place, home store.Dir) string {
	for _, p := range places {
		if p.Dir == home {
			return p.Missing
		}
	}
	return packagecontract.ManifestFileName
}

// bringHome đưa thư mục chosen về chỗ Agent tải của gói live và dọn các thư mục khác của gói đó.
// Bên gọi đang giữ khoá kho.
//
// Bản thừa có cùng nội dung thì vào .trash. Thư mục khác nội dung, hay không đọc được phần đầu,
// thì không biết là của ai nên vào .locked dưới một tên ngẫu nhiên, để người vận hành xem được.
// Riêng .locked/<package_id> mà chưa đủ tệp thì để yên: có thể người vận hành đang chép dở, và nó
// không cản gì. Ticket 06 phải dời nó đi (Evict) khi cần chỗ đó để khoá gói.
//
// Trả các thư mục chờ xoá hẳn sau commit; *store.Error khi không dời được.
func (i *Importer) bringHome(ctx context.Context, live livePackage, chosen place, places []place) ([]store.Dir, error) {
	var trash []store.Dir
	for _, other := range places {
		if other.Dir == chosen.Dir {
			continue
		}
		if other.Dir == store.Locked(live.ID) {
			// Đĩa lỗi thì cũng chưa biết là đủ, nên cũng để yên.
			if whole, err := i.isWholeCopy(other.Dir, other.Header); err != nil || !other.Same || !whole {
				continue
			}
		}
		to := store.Trash(uuid.New())
		if !other.Same {
			to = store.Locked(uuid.New())
		}
		moved, err := i.files.Evict(other.Dir, to)
		if err != nil {
			return nil, err
		}
		i.log.InfoContext(ctx, "dời thư mục thừa của gói", "from", string(other.Dir), "to", string(moved))
		if other.Same {
			trash = append(trash, moved)
		}
	}
	if chosen.Dir == live.home() {
		return trash, nil
	}
	return trash, i.files.Move(chosen.Dir, live.home())
}

// markUsable ghi rằng gói live dùng được, từ thư mục p. tx đang giữ khoá kho và khoá dòng. Chỉ
// ghi khi có đổi: tình trạng, hoặc các chữ ký số trong tệp khác với dòng. Kiểm toán chỉ khi đổi
// tình trạng. Trả lỗi của PostgreSQL.
func (i *Importer) markUsable(ctx context.Context, tx *sql.Tx, live livePackage, p place) error {
	recovered := live.condition() != stateAvailable
	keys := currentKeys(p, live.KeyIDs)
	if !recovered && sameSet(keys, live.KeyIDs) {
		return nil
	}
	live.KeyIDs = keys
	if err := setCondition(ctx, tx, live, stateAvailable, keys); err != nil || !recovered {
		return err
	}
	return i.recorder.Write(ctx, tx, systemAudit(auditRecover, live.ID, uuid.New(), i.now(), live.audit("")))
}

// currentKeys trả mã khoá cho cột key_ids: khoá có chữ ký số trong tệp mà vừa kiểm đúng, hoặc
// đã có trong dòng từ trước. Khoá đã gỡ vì vậy vẫn được nhớ, để biết gói cần khoá nào.
func currentKeys(p place, known []string) []string {
	var out []string
	for _, signature := range p.Header.Signatures {
		id := signature.KeyID.String()
		if !slices.Contains(out, id) && (slices.Contains(known, id) || slices.Contains(p.Package.KeyIDs, signature.KeyID)) {
			out = append(out, id)
		}
	}
	return out
}

// sameSet cho biết hai danh sách không trùng lặp có cùng các phần tử không, không kể thứ tự.
func sameSet(a, b []string) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(id string) bool { return !slices.Contains(b, id) })
}

// clean xoá thư mục trong .staging mà không lượt nào đang chạy, và trong .trash mà không gói
// đang sống nào nhận. Đây là phần sót lại khi tiến trình chết ngay sau commit.
//
// Tên không phải UUID thì không phải do dịch vụ này đặt, nên không xoá; nó và thư mục xoá không
// được đi vào left. Trả lỗi của PostgreSQL.
func (i *Importer) clean(ctx context.Context, left map[store.Dir]string) error {
	// Liệt kê trước rồi mới đọc dòng: lượt mới commit dòng trước khi tạo thư mục. Làm ngược lại
	// thì lượt mở đúng lúc này bị xoá mất chỗ nhận.
	staged, err := i.files.Staged()
	i.warnDisk(ctx, err)
	trashed, err := i.files.Trashed()
	i.warnDisk(ctx, err)
	if len(staged)+len(trashed) == 0 {
		return nil
	}
	keep, err := i.packages.activeUploads(ctx)
	if err != nil {
		return err
	}
	live, err := i.packages.live(ctx)
	if err != nil {
		return err
	}
	for _, l := range live {
		keep[l.ID] = true // Mã lượt và mã gói đều là UUID ngẫu nhiên nên dùng chung một tập được.
	}
	for _, dir := range slices.Concat(staged, trashed) {
		id, ours := dir.ID()
		if !ours {
			left[dir] = "tên không phải do dịch vụ này đặt"
			continue
		}
		if keep[id] {
			continue
		}
		if err := i.files.Remove(dir); err != nil {
			left[dir] = "không xoá được: " + err.Error()
		}
	}
	return nil
}

// warnDisk ghi log một lỗi đọc đĩa của cả một chỗ trong kho; nil thì không làm gì. Phần còn lại
// của lượt soát vẫn chạy.
func (i *Importer) warnDisk(ctx context.Context, err error) {
	if err != nil {
		i.log.WarnContext(ctx, "không xem được một chỗ trong kho gói, lượt sau xem lại", "err", err)
	}
}

// reportUnowned ghi log một lần cho mỗi thư mục không thuộc gói nào, kèm đường dẫn và lý do,
// rồi đặt số đo. Lý do đổi thì ghi lại. Server không tự xoá các thư mục này; người vận hành đọc
// log rồi xoá tay (06.20 mục 7.4).
func (i *Importer) reportUnowned(ctx context.Context, left map[store.Dir]string) {
	for dir, why := range left {
		if i.unowned[dir] != why {
			i.log.WarnContext(ctx, "thư mục trong kho không thuộc gói nào", "dir", string(dir), "why", why)
		}
	}
	for dir := range i.judged {
		if _, still := left[dir]; !still {
			delete(i.judged, dir)
		}
	}
	i.unowned = left
	i.metrics.unowned.Set(float64(len(left)))
}
