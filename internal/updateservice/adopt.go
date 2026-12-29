package updateservice

// Thư mục có trong kho mà không gói nào trong database sở hữu (06.20 mục 7.4, bảng thứ hai).
// Chúng xuất hiện khi database được khôi phục về trước lúc nhập, khi người vận hành chép volume
// từ bản sao lưu, hoặc khi tiến trình chết giữa chừng.
//
// Nguyên tắc: chỉ nhận lại thứ có chữ ký số đúng, đủ tệp, đúng mã băm; chỉ xoá thứ còn một bản y
// hệt đang dùng được; mọi thứ khác để yên cho người vận hành.

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

// judgement là kết luận về một thư mục đã băm mà không nhận lại được.
type judgement struct {
	Stamp string // Dấu của thư mục lúc đó. Dấu đổi thì phải xét lại.
	Why   string // Lý do, để ghi lại ở lượt soát sau mà không phải băm.
}

// partialCopy là lý do của một bản thừa còn thiếu tệp. Người vận hành có thể đang chép nó, nên nó
// được để yên và chỉ được đếm vào số đo.
const partialCopy = "bản thừa của một gói đang dùng được, nhưng chưa đủ tệp"

// leftover là thư mục còn nằm lại sau khi xét. Giá trị zero nghĩa là không còn gì: đã thành thư
// mục của một gói, đã vào .trash, hoặc vốn không có.
type leftover struct {
	Dir store.Dir // Chỗ đang nằm; khác chỗ ban đầu khi vừa bị dời sang .locked.
	Why string    // Vì sao không nhận lại.
}

// settleUnowned xét mọi thư mục không có dòng, ở chỗ của gói trước rồi tới .locked, và ghi
// những thư mục còn lại vào left. Tham số busy và full như sweep.
//
// Trả lỗi khi PostgreSQL không trả lời hoặc ctx bị huỷ.
func (i *Importer) settleUnowned(ctx context.Context, busy store.Dir, full bool, left map[store.Dir]string) error {
	published, err := i.files.Published()
	i.warnDisk(ctx, err)
	shelved, err := i.files.Shelved()
	i.warnDisk(ctx, err)
	live, err := i.packages.live(ctx)
	if err != nil {
		return err
	}
	// Chỗ đích của lượt chưa kết luận được cũng có chủ.
	owned := map[store.Dir]bool{busy: true}
	for _, l := range live {
		owned[store.Locked(l.ID)] = true
		// Gói bị khoá không có gì ở chỗ Agent tải, nên thứ đang nằm ở đó là thư mục lạ.
		owned[l.home()] = owned[l.home()] || l.condition() != stateLocked
		if l.condition() == stateAvailable && slices.Contains(shelved, store.Locked(l.ID)) {
			left[store.Locked(l.ID)] = partialCopy // settlePackage vừa xét và để yên nó.
		}
	}
	for _, dirs := range [][]store.Dir{published, shelved} {
		for _, dir := range dirs {
			if owned[dir] {
				continue
			}
			rest, err := i.settleDir(ctx, dir, full)
			if err != nil {
				return err
			}
			if rest.Dir != "" {
				left[rest.Dir] = rest.Why
			}
		}
	}
	return nil
}

// settleDir xét một thư mục không có dòng và làm đúng dòng đầu tiên khớp của bảng ở mục 7.4.
// Lượt soát gọi cho từng thư mục; việc nhập gói gọi một lần khi chỗ đích đang bị chiếm.
//
// full là false thì dừng trước bước băm: chỉ dời thư mục không khoá nào tin và bản thừa.
//
// Trả thư mục còn nằm lại. Đĩa lỗi hay thư mục hỏng nằm trong kết quả đó, không phải lỗi; chỉ
// trả lỗi khi PostgreSQL không trả lời hoặc ctx bị huỷ.
func (i *Importer) settleDir(ctx context.Context, dir store.Dir, full bool) (leftover, error) {
	stay := func(why string) (leftover, error) { return leftover{Dir: dir, Why: why}, nil }
	header, err := i.files.Header(dir)
	if err != nil {
		if present, lookErr := i.files.Exists(dir); lookErr == nil && !present {
			return leftover{}, nil // Vừa bị dời đi trong chính lượt này.
		}
		return stay("không đọc được phần đầu của gói: " + err.Error())
	}
	p, err := header.Verify(i.keys)
	rejected, _ := errors.AsType[*packagecontract.RejectError](err)
	trusted := err == nil
	if !trusted && !untrustedSigner(rejected) {
		return stay("phần đầu của gói sai: " + err.Error())
	}

	// Phần đầu tiên không cần băm nên làm trọn trong một giao dịch.
	rest := leftover{Dir: dir} // Kết quả nếu dừng ở đây.
	var heir *livePackage      // Gói thiếu tệp hoặc bị khoá mà thư mục này có thể cứu; nil khi không có.
	var trash []store.Dir      // Bản thừa, xoá hẳn sau commit.
	hash := false              // Còn phải băm mới kết luận được.
	err = i.packages.inStoreLock(ctx, func(tx *sql.Tx) error {
		id := header.ContentID()
		live, err := lockLiveContent(ctx, tx, id[:])
		if err != nil {
			return err
		}
		if live != nil && live.condition() == stateAvailable {
			missing, err := i.firstGap(dir, header)
			if err != nil || missing != "" {
				rest.Why = partialCopy
				return err
			}
			trash = []store.Dir{store.Trash(uuid.New())}
			rest = leftover{}
			return i.files.Move(dir, trash[0])
		}
		if !trusted {
			rest, err = i.shelve(ctx, dir, "không khoá nào đang tin đã ký gói này")
			return err
		}
		if live == nil {
			m := p.Manifest
			other, err := findLive(ctx, tx, m.Kind, m.Name, m.Version.String(), false)
			if err != nil {
				return err
			}
			if other != nil {
				rest, err = i.shelve(ctx, dir, "phiên bản này đang có một gói khác nội dung")
				return err
			}
		}
		heir, hash = live, true
		return nil
	})
	if err != nil {
		if settledAlone(err) {
			return stay("chưa xử lý được: " + err.Error())
		}
		return leftover{}, err
	}
	i.discard(ctx, trash...)
	if !hash || !full {
		return rest, nil
	}

	missing, err := i.files.Incomplete(dir, p.Manifest.Files)
	if err != nil {
		return stay("không đọc được: " + err.Error())
	}
	if missing != "" {
		return stay("chưa đủ tệp") // Không nêu tên tệp, để lúc đang chép dở không ghi log mỗi phút.
	}
	home := store.PackageDir(p.Manifest.Kind, p.Manifest.Name, p.Manifest.Version.String())
	if heir == nil && dir != home {
		if taken, err := i.files.Exists(home); err != nil || taken {
			return stay("chỗ của phiên bản này đang có một thư mục khác")
		}
	}
	return i.adopt(ctx, dir, home, p, heir)
}

// untrustedSigner cho biết gói bị từ chối vì người ký, chứ không phải vì nội dung sai luật.
func untrustedSigner(rejected *packagecontract.RejectError) bool {
	return rejected != nil && (rejected.Reason == packagecontract.ReasonSignature || rejected.Reason == packagecontract.ReasonWrongKey)
}

// firstGap trả tên tệp đầu tiên thiếu hay sai cỡ trong dir, theo manifest của phần đầu header;
// rỗng khi đủ.
//
// Đọc manifest không qua chữ ký số là được ở đây: bên gọi vừa thấy nó trùng mã nội dung với một
// gói đang có dòng, tức là trùng từng byte với manifest đã kiểm lúc nhập gói đó. Trả *store.Error
// khi không đọc được đĩa.
func (i *Importer) firstGap(dir store.Dir, header packagecontract.Header) (string, error) {
	m, err := header.UnverifiedManifest()
	if err != nil {
		return packagecontract.ManifestFileName, nil // Không tới được khi gói kia đã vào kho; coi như chưa đủ để không xoá gì.
	}
	return i.files.Incomplete(dir, m.Files)
}

// shelve cất một thư mục không được để ở chỗ Agent tải vào .locked dưới một tên ngẫu nhiên. Đã
// ở chỗ Agent không thấy thì để yên. Không xoá: khoá được gắn lại, hay gói kia bị xoá đi, thì
// lượt soát sau nhận lại. Trả chỗ mới cùng lý do why; *store.Error khi không dời được.
func (i *Importer) shelve(ctx context.Context, dir store.Dir, why string) (leftover, error) {
	if dir.Hidden() {
		return leftover{Dir: dir, Why: why}, nil
	}
	to, err := i.files.Evict(dir, store.Locked(uuid.New()))
	if err != nil {
		return leftover{}, err
	}
	i.log.WarnContext(ctx, "đã dời thư mục khỏi chỗ Agent tải", "from", string(dir), "to", string(to), "why", why)
	return leftover{Dir: to, Why: why}, nil
}

// adopt băm lại một thư mục đủ tệp có chữ ký số của khoá đang tin, rồi nhận nó về.
//
// Tham số:
//   - dir:  thư mục.
//   - home: chỗ Agent tải của gói này.
//   - p:    gói, đã kiểm chữ ký số.
//   - heir: gói thiếu tệp hoặc bị khoá có cùng nội dung; nil thì thêm một dòng mới.
//
// Không kiểm giờ phát hành và phiên bản server, và không tính trần số gói: đồng hồ lùi, server
// hạ phiên bản hay kho đầy không được làm mất một gói đã từng nhập. Trả như settleDir.
func (i *Importer) adopt(ctx context.Context, dir, home store.Dir, p packagecontract.Package, heir *livePackage) (leftover, error) {
	stay := func(why string) (leftover, error) { return leftover{Dir: dir, Why: why}, nil }
	stamp, err := i.files.Stamp(dir)
	if err != nil {
		return stay("không đọc được: " + err.Error())
	}
	if before, ok := i.judged[dir]; ok && before.Stamp == stamp {
		return stay(before.Why) // Chưa ai sửa gì từ lần băm trước.
	}
	// refuse ghi nhớ một kết luận sẽ không đổi khi chưa ai sửa thư mục.
	refuse := func(stamp, why string) (leftover, error) {
		i.judged[dir] = judgement{Stamp: stamp, Why: why}
		return stay(why)
	}
	started := i.now()
	if err := i.files.Check(ctx, dir, p.Manifest.Files); err != nil {
		if ctx.Err() != nil {
			return leftover{}, ctx.Err()
		}
		if rejected, ok := errors.AsType[*packagecontract.RejectError](err); ok {
			return refuse(stamp, "sai mã băm ở tệp "+rejected.Detail)
		}
		return stay("không đọc được: " + err.Error())
	}
	i.metrics.verify.Observe(i.now().Sub(started).Seconds())
	if err := i.files.Seal(dir, p.Manifest.Files, p.Manifest.ReleasedAt); err != nil {
		return stay("không hoàn tất được: " + err.Error())
	}
	if heir != nil {
		err = i.handOver(ctx, dir, heir.ID)
	} else {
		err = i.insertAdopted(ctx, dir, home, p)
	}
	if err == nil {
		return leftover{}, nil
	}
	if !settledAlone(err) {
		return leftover{}, err
	}
	if sealed, stampErr := i.files.Stamp(dir); stampErr == nil && rejectedByPostgres(err) {
		return refuse(sealed, "database không nhận gói này: "+err.Error()) // Seal vừa đổi dấu của thư mục.
	}
	return stay("chưa nhận lại được: " + err.Error())
}

// handOver giao thư mục dir, vừa kiểm đúng, cho gói id đang thiếu tệp hoặc bị khoá: đặt nó vào một trong ba
// chỗ của gói rồi để settlePackage chọn và ghi như mọi khi. Chết giữa hai bước thì lượt soát sau
// thấy thư mục đã có chủ và làm nốt. Trả *store.Error hoặc lỗi PostgreSQL.
func (i *Importer) handOver(ctx context.Context, dir store.Dir, id uuid.UUID) error {
	err := i.packages.inStoreLock(ctx, func(tx *sql.Tx) error {
		live, err := lockLive(ctx, tx, id)
		if err != nil || live == nil {
			return err
		}
		for _, to := range []store.Dir{live.home(), store.Locked(id), store.Trash(id)} {
			taken, err := i.files.Exists(to)
			if err != nil {
				return err
			}
			if !taken {
				return i.files.Move(dir, to)
			}
		}
		return nil // Cả ba chỗ đều có thư mục; để yên và lượt sau xét lại.
	})
	if err != nil {
		return err
	}
	return i.settlePackage(ctx, id, false)
}

// insertAdopted thêm dòng cho gói p đang nằm ở dir, đưa nó tới home khi chưa ở đó, và ghi kiểm
// toán package.adopt. Trả *store.Error hoặc lỗi PostgreSQL.
func (i *Importer) insertAdopted(ctx context.Context, dir, home store.Dir, p packagecontract.Package) error {
	id, content := uuid.New(), p.Header.ContentID()
	err := i.packages.inStoreLock(ctx, func(tx *sql.Tx) error {
		if dir != home {
			if err := i.files.Move(dir, home); err != nil {
				return err
			}
		}
		now := i.now()
		if err := insertPackage(ctx, tx, arrival{
			ID:      id,               // Mã mới: mã cũ đã mất cùng dòng cũ.
			Package: p,                // Gói vừa kiểm.
			ByName:  importedBySystem, // Không ai bấm gì; ImportedBy giữ NULL.
			At:      now,              // Lúc nhận lại, không phải lúc nhập lần đầu.
		}); err != nil {
			return err
		}
		details := livePackage{Kind: p.Manifest.Kind, Name: p.Manifest.Name, Version: p.Manifest.Version.String(),
			ManifestSHA256: content[:], KeyIDs: keyNames(p.KeyIDs)}.audit(string(dir))
		details.SizeBytes = p.Header.Size() + p.Manifest.ContentSize()
		return i.recorder.Write(ctx, tx, systemAudit(auditAdopt, id, uuid.New(), now, details))
	})
	if err != nil {
		return err
	}
	i.log.InfoContext(ctx, "đã nhận lại gói có sẵn trong kho", "package_id", id, "from", string(dir), "dir", string(home))
	return nil
}
