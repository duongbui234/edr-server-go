package updateservice

// Xoá gói (06.20 mục 7.2). Một lần xoá đi qua ba chỗ, và chỗ nào chết giữa chừng thì chỗ sau vẫn
// làm nốt được từ dòng trong database:
//
//  1. remove hoặc retireSuperseded ghi trạng thái removing. Agent vẫn tải được gói.
//  2. Vòng báo (catalog_sync.go) hỏi Agent Management. Không có câu trả lời thì gói đứng nguyên ở
//     removing, không bao giờ tự quay về.
//  3. settleRemoval, trong goroutine Run, xoá thư mục hoặc cho gói trở về, theo câu trả lời đó.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

const (
	// removeWait là thời gian yêu cầu xoá chờ kết quả. Hết hạn thì trang ghi "Đang xoá" và việc
	// xoá tự làm tiếp (06.20 mục 7.2).
	removeWait = 5 * time.Second
	// removePoll là nhịp đọc lại dòng của gói trong lúc chờ.
	removePoll = 100 * time.Millisecond
)

// errPackageNotFound: không có gói nào mang mã đó, hoặc gói đã xoá xong.
var errPackageNotFound = errors.New("không tìm thấy gói")

// remover là ai yêu cầu xoá, lưu ở dòng của gói vì kết quả có thể tới sau khi yêu cầu HTTP đã xong,
// kể cả sau khi dịch vụ khởi động lại.
type remover struct {
	By      uuid.NullUUID // Người bấm Xoá; NULL khi hệ thống tự xoá.
	IP      netip.Addr    // IP của người đó; rỗng khi hệ thống tự xoá.
	Request uuid.UUID     // Lượt HTTP; UUID mới khi hệ thống tự xoá, vì cột này bắt buộc.
}

// remove bắt đầu xoá gói id cho người gọi who. request là mã yêu cầu HTTP.
//
// Trả nil khi gói đã sang removing và vòng báo đã được đánh thức. Gói đang removing sẵn thì giữ người
// bấm đầu tiên và chỉ hỏi lại ngay. Gói luật chỉ xoá được từ đây khi còn "Đang chờ Detection engine"
// (mục 7.2); đã giao rồi thì gỡ ở trang Luật. Chữ đó trong dòng có thể đã cũ, nên lượt báo sau còn xét
// lại câu trả lời của Detection engine trước khi xoá thật.
//
// Lỗi: errPackageNotFound; FAILED_PRECONDITION PACKAGE_REMOVE_UNSUPPORTED với gói luật mà Detection
// engine đang giữ, có ghi kiểm toán và không đổi gì; lỗi khác là lỗi PostgreSQL.
func (i *Importer) remove(ctx context.Context, who caller, request, id uuid.UUID) error {
	by := remover{By: uuid.NullUUID{UUID: who.ID, Valid: true}, IP: who.IP, Request: request}
	held := false // Gói luật mà Detection engine đang giữ.
	err := i.inStoreLock(ctx, func(tx *sql.Tx) error {
		live, err := lockLive(ctx, tx, id)
		if err != nil {
			return err
		}
		switch {
		case live == nil:
			return errPackageNotFound
		case live.State == stateRemoving:
			return nil
		case live.Kind == packagecontract.KindRules:
			// Dòng đang bị khoá, nên lượt báo không đổi được rule_review giữa chừng.
			if err := tx.QueryRowContext(ctx, `SELECT rule_review <> 'waiting' FROM package WHERE package_id = $1`, id).Scan(&held); err != nil {
				return fmt.Errorf("đọc tình trạng gói luật: %w", err)
			}
			if held { // Trả nil để bản ghi kiểm toán được commit.
				return i.recorder.Write(ctx, tx, removalAudit(*live, by, contract.ReasonRemoveUnsupported, i.now()))
			}
		}
		return startRemoval(ctx, tx, live.ID, by)
	})
	if err != nil {
		return err
	}
	if held {
		return removeRefused(contract.ReasonRemoveUnsupported)
	}
	i.changed() // Gói đang removing sẵn thì không dòng nào đổi, nhưng vẫn nên hỏi lại ngay.
	return nil
}

// startRemoval đổi gói id sang removing và ghi ai yêu cầu. tx đang giữ khoá kho và khoá dòng của
// gói, và gói chưa ở removing. Trả lỗi của PostgreSQL.
func startRemoval(ctx context.Context, tx *sql.Tx, id uuid.UUID, by remover) error {
	var ip any // NULL khi hệ thống tự xoá.
	if by.IP.IsValid() {
		ip = by.IP.Unmap().String()
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE package
		SET state = 'removing', state_before = state, remove_error = NULL,
		    removed_by = $2, removed_by_ip = $3, remove_request_id = $4
		WHERE package_id = $1`, id, by.By, ip, by.Request); err != nil {
		return fmt.Errorf("ghi yêu cầu xoá gói: %w", err)
	}
	return nil
}

// awaitRemoval chờ việc xoá gói id có kết quả, tối đa removeWait.
//
// Trả false khi đã xoá xong; true khi còn chờ Agent Management, hoặc không đọc được kết quả: yêu cầu xoá
// đã nằm trong database nên vẫn được làm nốt. Lỗi: FAILED_PRECONDITION với mã ở remove_error khi gói đã
// trở về; lỗi của ctx khi người gọi bỏ đi.
func (i *Importer) awaitRemoval(ctx context.Context, id uuid.UUID) (pending bool, err error) {
	limit, tick := time.NewTimer(removeWait), time.NewTicker(removePoll)
	defer limit.Stop()
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-limit.C:
			return true, nil
		case <-tick.C:
		}
		var state packageState
		var refused string
		if err := i.packages.db.QueryRowContext(ctx, `SELECT state, COALESCE(remove_error, '') FROM package WHERE package_id = $1`, id).
			Scan(&state, &refused); err != nil {
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			i.log.WarnContext(ctx, "chưa đọc được kết quả xoá gói", "package_id", id, "err", err)
			return true, nil
		}
		switch state {
		case stateRemoving:
		case stateRemoved:
			return false, nil
		default:
			return false, removeRefused(refused)
		}
	}
}

// removeRefused là lỗi khi gói không xoá được; reason là mã mà Console đổi thành câu.
func removeRefused(reason string) error {
	return rpcerr.New(codes.FailedPrecondition, contract.Domain, reason, "không xoá được gói này")
}

// removal là câu trả lời của bên nhận cho một gói đang removing.
type removal struct {
	ID      uuid.UUID // Gói đã hỏi.
	Refused string    // Mã lý do khi không được xoá, ví dụ PACKAGE_IN_USE; rỗng là được xoá.
}

// settleRemoval nhờ goroutine Run làm theo câu trả lời r, rồi chờ xong. Chỉ goroutine đó đổi chỗ thư
// mục, nên việc xoá không chen vào giữa lúc một gói đang vào kho.
//
// Trả nil khi đã xoá xong, đã trở về, hoặc gói không còn chờ xoá nữa. Trả lỗi khi chưa làm được: gói
// vẫn removing và lượt báo sau hỏi lại từ đầu.
func (i *Importer) settleRemoval(ctx context.Context, r removal) error {
	return i.ask(ctx, errand{removal: &r})
}

// finishRemoval là phần của settleRemoval chạy trong Run: mục 7.2 bước 3, hoặc đường quay về.
//
// Thư mục rời khỏi chỗ Agent tải trước, dòng đổi thành removed sau, trong cùng giao dịch giữ khoá kho.
// Chết ở giữa thì gói vẫn removing, lượt soát lúc khởi động trả thư mục từ .trash/<package_id> về, rồi
// vòng báo hỏi lại. busy như ở sweep: chỗ đích của một lượt nhập chưa kết luận được; thư mục ở đó có thể
// là của lượt đó.
//
// Trả *store.Error khi không dời được thư mục, lỗi PostgreSQL, hoặc lỗi nói rằng chỗ đó đang bận.
func (i *Importer) finishRemoval(ctx context.Context, r removal, busy store.Dir) error {
	var done *livePackage // Gói vừa có kết quả; nil khi nó không còn chờ xoá.
	var trash []store.Dir // Thư mục của gói, xoá hẳn sau commit.
	err := i.inStoreLock(ctx, func(tx *sql.Tx) error {
		live, err := lockLive(ctx, tx, r.ID)
		if err != nil || live == nil || live.State != stateRemoving {
			return err
		}
		by, err := readRemover(ctx, tx, r.ID)
		if err != nil {
			return err
		}
		if r.Refused != "" {
			// superseded_since về NULL để bộ nhận diện hệ thống tự xoá mà không được thì một giờ sau mới
			// thử lại, không phải mỗi phút một bản ghi kiểm toán. Thư mục còn sót ở .trash thì lượt soát
			// ngay sau đây trả về.
			if _, err := tx.ExecContext(ctx, `
				UPDATE package SET state = state_before, state_before = NULL, remove_error = $2, superseded_since = NULL
				WHERE package_id = $1`, r.ID, r.Refused); err != nil {
				return fmt.Errorf("cho gói trở về: %w", err)
			}
		} else {
			if live.home() == busy {
				return fmt.Errorf("phiên bản %s còn một lượt nhập chưa xét xong", live.Version)
			}
			if trash, err = i.clearOut(ctx, *live); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE package SET state = 'removed', state_before = NULL WHERE package_id = $1`, r.ID); err != nil {
				return fmt.Errorf("ghi gói đã xoá: %w", err)
			}
		}
		done = live
		return i.recorder.Write(ctx, tx, removalAudit(*live, by, r.Refused, i.now()))
	})
	if err != nil || done == nil {
		return err
	}
	if r.Refused != "" {
		i.log.InfoContext(ctx, "không xoá được gói, gói trở về như trước", "package_id", r.ID, "version", done.Version, "reason", r.Refused)
		return nil
	}
	i.discard(ctx, trash...)
	i.log.InfoContext(ctx, "đã xoá gói khỏi kho", "package_id", r.ID, "kind", string(done.Kind), "version", done.Version)
	return nil
}

// clearOut dời mọi thư mục của gói live vào .trash, để Agent nhận 404 và chỗ trên đĩa được trả lại.
// Bên gọi đang giữ khoá kho.
//
// Bản chính nhận tên .trash/<package_id>, là chỗ lượt soát tìm khi giao dịch này không commit được.
// Thư mục ở chỗ Agent tải mà đọc được phần đầu và thấy nội dung khác thì không phải của gói này: để
// nguyên cho lượt soát xét. Không đọc được phần đầu thì vẫn dời, vì chỗ đó thuộc về gói này và để lại
// thì không ai dọn; riêng gói bị khoá không có gì ở đó, nên thứ không đọc được là của người khác.
//
// Trả các thư mục chờ xoá hẳn; *store.Error khi không dời được.
func (i *Importer) clearOut(ctx context.Context, live livePackage) ([]store.Dir, error) {
	from, isLocked := []store.Dir{live.home(), store.Locked(live.ID)}, live.condition() == stateLocked
	if isLocked {
		from[0], from[1] = from[1], from[0] // Bản chính nằm ở .locked.
	}
	main := store.Trash(live.ID)
	left, err := i.files.Exists(main) // Còn sót từ lần xoá trước; lượt soát thấy nó không đủ tệp nên để yên.
	if err != nil {
		return nil, err
	}
	var trash []store.Dir
	if left {
		trash = append(trash, main)
	}
	for _, dir := range from {
		present, err := i.files.Exists(dir)
		if err != nil {
			return nil, err
		}
		if !present {
			continue
		}
		if dir == live.home() {
			if header, err := i.files.Header(dir); err == nil && !live.owns(header) || err != nil && isLocked {
				i.log.WarnContext(ctx, "chỗ của gói sắp xoá đang có một thư mục không phải của nó, để lại cho lượt soát", "dir", string(dir))
				continue
			}
		}
		to := main
		if len(trash) > 0 {
			to = store.Trash(uuid.New())
		}
		moved, err := i.files.Evict(dir, to)
		if err != nil {
			return nil, err
		}
		trash = append(trash, moved)
	}
	return trash, nil
}

// readRemover đọc ai đã yêu cầu xoá gói id mà tx đang giữ khoá dòng. Trả lỗi của PostgreSQL.
func readRemover(ctx context.Context, tx *sql.Tx, id uuid.UUID) (remover, error) {
	var by remover
	var ip string
	// host bỏ phần mặt nạ mà kiểu inet có thể in kèm.
	if err := tx.QueryRowContext(ctx, `SELECT removed_by, COALESCE(host(removed_by_ip), ''), remove_request_id FROM package WHERE package_id = $1`, id).
		Scan(&by.By, &ip, &by.Request); err != nil {
		return remover{}, fmt.Errorf("đọc người yêu cầu xoá: %w", err)
	}
	if ip != "" {
		address, err := netip.ParseAddr(ip)
		if err != nil {
			return remover{}, fmt.Errorf("đọc IP của người yêu cầu xoá: %w", err)
		}
		by.IP = address
	}
	return by, nil
}

// removalAudit dựng bản ghi package.remove.
//
// Tham số:
//   - live:    gói.
//   - by:      ai yêu cầu; hệ thống khi By là NULL.
//   - refused: mã lý do khi không xoá được; rỗng là đã xoá.
//   - now:     giờ có kết quả.
func removalAudit(live livePackage, by remover, refused string, now time.Time) audit.Event {
	event := systemAudit(auditRemove, live.ID, by.Request, now, live.audit(""))
	if by.By.Valid {
		event.ActorType, event.ActorID, event.ActorIP = "user", by.By.UUID.String(), by.IP
	}
	if refused != "" {
		event.Outcome, event.ReasonCode = "failure", refused
	}
	return event
}
