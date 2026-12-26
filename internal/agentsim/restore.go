package agentsim

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp này đưa một tệp từ khu cách ly về chỗ cũ (LLD 9.4 mục 7 bước 5–10). Agent chạy với quyền cao nhất của Máy, nên
// nhân viên đổi được thư mục cũ thành liên kết thì không được lợi gì từ việc xin khôi phục: mọi lần ghi đi qua thư mục đã
// mở và đã kiểm, không bao giờ mở lại bằng đường dẫn.

// restoreTempMark nằm trong tên bản tạm, để bài thử và người xem đĩa nhận ra nó.
const restoreTempMark = ".edr-khoi-phuc-"

// restoreError là một lý do Lỗi của lệnh khôi phục. Khác mọi lỗi khác ở chỗ thử lại không giúp gì: lệnh kết thúc.
type restoreError struct {
	reason uplinkv1.CommandResultReason // Lý do báo cho server.
	detail string                       // Lời giải thích cho người trực.
}

// Error trả lời giải thích, cũng là detail của kết quả lệnh.
func (e *restoreError) Error() string { return e.detail }

// Các lý do dùng ở nhiều chỗ.
var (
	errPathChanged = &restoreError{uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_PATH_CHANGED,
		"thư mục cũ nay dẫn tới chỗ khác, không ghi gì"}
	errItemNotFound = &restoreError{uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_ITEM_NOT_FOUND,
		"tệp không còn trong khu cách ly"}
	errPathOccupied = &restoreError{uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_PATH_OCCUPIED,
		"chỗ cũ đã có tệp khác, không ghi đè"}
)

// restore làm một lệnh khôi phục. Chạy lại được sau khi Agent dừng ở bất kỳ bước nào.
//
// Tham số:
//   - c:       lệnh, đã ở RUNNING trong sổ.
//   - resumed: lần chạy trước đã bắt đầu lệnh này. Lúc đó xoá bản tạm dở, và chỗ cũ có đúng nội dung thì chỉ còn việc ghi
//     sổ, kể cả khi ngoại lệ vừa bị gỡ: tệp đã về rồi và hồ sơ phải ghi như vậy (bước 10).
//   - done:    dòng lệnh ở trạng thái Xong, ghi cùng giao dịch với sổ cách ly.
//
// Trả nil khi lệnh đã Xong trong sổ. *restoreError khi lệnh phải thành Lỗi: tệp còn trong khu cách ly và chỗ cũ không có
// gì của Agent. Lỗi khác là lỗi đọc, ghi tệp trạng thái: lệnh vẫn RUNNING, gọi lại với resumed = true.
func (g *fileGuard) restore(ctx context.Context, c commandRecord, resumed bool, done func() commandRecord) error {
	g.moves.Lock()
	defer g.moves.Unlock()
	item, err := scanItem(g.st.db.QueryRowContext(ctx, `SELECT `+itemColumns+` FROM quarantine_item WHERE item_id = ? AND state = ?`, c.itemID, itemHeld))
	if errors.Is(err, sql.ErrNoRows) {
		return errItemNotFound
	}
	if err != nil {
		return fmt.Errorf("đọc sổ cách ly: %w", err)
	}
	folder, temp := parentPath(item.path), item.path+restoreTempMark+c.id
	if resumed {
		returned, err := g.cleanUp(ctx, folder, temp, item.path, c.sha256)
		if err != nil {
			return err
		}
		if returned {
			return g.finishRestore(ctx, item, done())
		}
	}
	content, found, err := storedContent(ctx, g.st.db, item.id)
	if err != nil {
		return err
	}
	if !found {
		return errItemNotFound
	}
	want := hex.EncodeToString(c.sha256)
	if item.sha256 != want || hashOf(content) != want {
		return &restoreError{uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_CONTENT_MISMATCH, "tệp đang giữ có nội dung khác với lệnh"}
	}
	excepted, err := exceptedHash(ctx, g.st.db, want)
	if err != nil {
		return err
	}
	if !excepted {
		return &restoreError{uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_EXCEPTION_MISSING, "tệp không có trong danh sách ngoại lệ đang dùng"}
	}
	if err := g.writeBack(ctx, item, content, folder, temp); err != nil {
		return err
	}
	return g.finishRestore(ctx, item, done())
}

// cleanUp xoá bản tạm mà lần chạy trước để lại, và xem tệp đã về chỗ cũ chưa.
//
// Tham số:
//   - folder: thư mục cũ của tệp.
//   - temp:   đường dẫn bản tạm.
//   - path:   chỗ cũ.
//   - sum:    mã băm của nội dung phải có ở chỗ cũ.
//
// Trả true khi chỗ cũ đã có đúng nội dung. Thư mục cũ đã mất hoặc bị tráo thì trả false và không xoá gì: đi theo liên
// kết để xoá cũng nguy hiểm như đi theo để ghi. Lỗi khi đọc, ghi tệp trạng thái lỗi.
func (g *fileGuard) cleanUp(ctx context.Context, folder, temp, path string, sum []byte) (bool, error) {
	chain, err := g.openFolders(ctx, folder, false)
	var refused *restoreError
	if isNotFound(err) || errors.As(err, &refused) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	returned := false
	err = g.st.inTx(ctx, "dọn lần khôi phục dở", func(tx *sql.Tx) error {
		if err := chain.check(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM disk_node WHERE path_key = ? AND kind = ?`, diskKey(temp), diskFile); err != nil {
			return fmt.Errorf("xoá bản tạm: %w", err)
		}
		node, err := nodeAt(ctx, tx, path)
		if isNotFound(err) {
			return nil
		}
		returned = err == nil && node.kind == diskFile && hashOf(node.content) == hex.EncodeToString(sum)
		return err
	})
	if errors.As(err, &refused) {
		return false, nil // Vừa bị tráo: writeBack sẽ gặp lại và báo PATH_CHANGED.
	}
	return returned, err
}

// writeBack ghi nội dung về chỗ cũ qua một bản tạm nằm cạnh (bước 7, 8). Bản tạm có chủ sở hữu và quyền cũ rồi mới
// mang tên cũ, nên không lúc nào ở chỗ cũ có một tệp dở hay ai cũng đọc được.
//
// Trả *restoreError khi thư mục bị tráo (PATH_CHANGED), chỗ cũ đã có thứ khác (PATH_OCCUPIED) hoặc đĩa đầy (STORAGE), sau
// khi đã xoá bản tạm. Lỗi khác khi đọc, ghi tệp trạng thái lỗi.
func (g *fileGuard) writeBack(ctx context.Context, item quarantineItem, content []byte, folder, temp string) (err error) {
	// Thấy chỗ cũ có tệp thì dừng trước khi tạo gì. Lần đổi tên ở cuối vẫn kiểm lại, và mới là chỗ quyết định.
	if _, err := nodeAt(ctx, g.st.db, item.path); err == nil {
		return errPathOccupied
	} else if !isNotFound(err) {
		return err
	}
	if g.support.DiskFull != nil && g.support.DiskFull() {
		return &restoreError{uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_STORAGE, "đĩa không còn chỗ để ghi tệp về"}
	}
	chain, err := g.openFolders(ctx, folder, true)
	if err != nil {
		return err
	}
	g.step(RestoreOpened)
	var tempID int64
	// change chạy một thao tác ghi trong thư mục đang mở; thư mục vừa bị thay thì không ghi gì.
	change := func(what string, do func(tx *sql.Tx) error) error {
		return g.st.inTx(ctx, what, func(tx *sql.Tx) error {
			if err := chain.check(ctx, tx); err != nil {
				return err
			}
			return do(tx)
		})
	}
	defer func() {
		if err == nil || tempID == 0 {
			return
		}
		_, cleanErr := g.st.db.ExecContext(ctx, `DELETE FROM disk_node WHERE id = ? AND path_key = ?`, tempID, diskKey(temp))
		if cleanErr != nil { // Chưa xoá được thì lệnh vẫn RUNNING, lần làm lại xoá tiếp.
			err = fmt.Errorf("xoá bản tạm: %w", cleanErr)
		}
	}()
	if err := change("tạo bản tạm", func(tx *sql.Tx) (err error) {
		// Tên bản tạm có mã lệnh nên chỉ trùng khi có người cố tình đặt sẵn. Thử lại không giúp gì: báo Lỗi.
		if _, err := nodeAt(ctx, tx, temp); err == nil {
			return errPathOccupied
		} else if !isNotFound(err) {
			return err
		}
		tempID, err = insertNode(ctx, tx, diskNode{path: temp, kind: diskFile, content: content[:len(content)/2]})
		return err
	}); err != nil {
		return err
	}
	g.step(RestoreCopying)
	if err := change("ghi bản tạm", func(tx *sql.Tx) error {
		return updateNode(ctx, tx, `UPDATE disk_node SET content = ?, owner = ?, acl = ? WHERE id = ?`, notNil(content), item.owner, item.acl, tempID)
	}); err != nil {
		return err
	}
	g.step(RestoreCopied)
	if err := change("đổi tên bản tạm", func(tx *sql.Tx) error {
		if _, err := nodeAt(ctx, tx, item.path); err == nil {
			return errPathOccupied // Đổi tên kiểu không ghi đè.
		} else if !isNotFound(err) {
			return err
		}
		return updateNode(ctx, tx, `UPDATE disk_node SET path = ?, path_key = ? WHERE id = ?`, item.path, diskKey(item.path), tempID)
	}); err != nil {
		return err
	}
	g.step(RestoreRenamed)
	return nil
}

// updateNode chạy một câu UPDATE trên đúng một dòng của đĩa giả. Dòng không còn nghĩa là thư mục chứa nó vừa bị thay,
// nên trả errPathChanged; lỗi khác khi ghi tệp lỗi.
func updateNode(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("ghi đĩa giả: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(errPathChanged, err)
	}
	return nil
}

// folderChain là các thư mục Agent đang giữ mở, từ thư mục có sẵn gần nhất tới thư mục sẽ nhận tệp.
//
// Trên Windows, giữ mở thì không ai xoá hay thay được thư mục. Đĩa giả không khoá được bên ngoài, nên check so lại mã của
// từng thư mục trong cùng giao dịch với lần ghi: thư mục bị thay thì mã cũ không còn, và lần ghi bị bỏ.
type folderChain []int64

// check trả errPathChanged khi một thư mục trong chuỗi đã bị xoá hoặc thay; lỗi khác khi đọc tệp lỗi.
func (c folderChain) check(ctx context.Context, tx *sql.Tx) error {
	for _, id := range c {
		if _, err := nodeByID(ctx, tx, id); isNotFound(err) {
			return errPathChanged
		} else if err != nil {
			return err
		}
	}
	return nil
}

// openFolders mở thư mục folder mà không để liên kết nào đưa đi chỗ khác (bước 7): thư mục gần nhất còn tồn tại phải có
// tên thật đúng như sổ ghi, rồi từng tầng còn thiếu được tạo và mở mà không đi theo liên kết.
//
// Tham số:
//   - folder: tên thật của thư mục lúc tệp bị cách ly.
//   - create: tạo tầng còn thiếu; false thì trả errFileNotFound khi thiếu.
//
// Trả các thư mục đang giữ mở; rỗng khi folder là gốc ổ đĩa. Lỗi: errPathChanged khi gặp liên kết hay tên thật khác sổ;
// errPathOccupied khi một tầng nay là tệp; lỗi khác khi đọc, ghi tệp trạng thái lỗi.
func (g *fileGuard) openFolders(ctx context.Context, folder string, create bool) (folderChain, error) {
	var (
		chain   folderChain
		at      = folder
		missing []string // Tên các tầng còn thiếu, tầng ngoài trước.
	)
	for {
		node, err := resolvePath(ctx, g.st.db, at)
		if err == nil {
			switch {
			case diskKey(node.path) != diskKey(at):
				return nil, errPathChanged
			case node.kind != diskFolder:
				return nil, errPathOccupied
			case node.id != 0: // Gốc ổ đĩa không có dòng và không ai thay được.
				chain = append(chain, node.id)
			}
			break
		}
		if !isNotFound(err) {
			return nil, err
		}
		missing = append([]string{baseName(at)}, missing...)
		at = parentPath(at) // Gốc ổ đĩa luôn mở được nên vòng lặp luôn dừng.
	}
	if len(missing) > 0 && !create {
		return nil, errFileNotFound
	}
	for _, name := range missing {
		at += `\` + name
		if err := g.st.inTx(ctx, "tạo lại thư mục", func(tx *sql.Tx) error {
			if err := chain.check(ctx, tx); err != nil {
				return err
			}
			if _, err := nodeAt(ctx, tx, at); !isNotFound(err) {
				return err // Đã có thứ gì đó: để lần mở dưới đây xét nó.
			}
			_, err := insertNode(ctx, tx, diskNode{path: at, kind: diskFolder})
			return err
		}); err != nil {
			return nil, err
		}
		g.step(RestoreFolder)
		// Mở không đi theo liên kết: giữa lúc tạo và lúc mở, thư mục có thể vừa bị thay.
		node, err := nodeAt(ctx, g.st.db, at)
		switch {
		case isNotFound(err) || (err == nil && node.kind == diskLink):
			return nil, errPathChanged
		case err != nil:
			return nil, err
		case node.kind == diskFile:
			return nil, errPathOccupied
		}
		chain = append(chain, node.id)
	}
	return chain, nil
}

// finishRestore ghi việc đã trả tệp: mục sang Đã trả, sự kiện khôi phục mang mã lệnh, và lệnh thành Xong, trong một giao
// dịch (bước 9). Rồi dọn khu cách ly; dọn chưa được thì settleReturned làm tiếp sau.
//
// Tham số:
//   - done: dòng lệnh ở trạng thái Xong.
//
// Trả lỗi khi ghi tệp trạng thái lỗi trước khi commit; lúc đó lệnh vẫn RUNNING và lần làm lại thấy tệp đã ở chỗ cũ.
func (g *fileGuard) finishRestore(ctx context.Context, item quarantineItem, done commandRecord) error {
	if err := g.st.changeCommand(ctx, done.id, nil, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE quarantine_item SET state = ? WHERE item_id = ?`, itemReturned, item.id); err != nil {
			return fmt.Errorf("ghi mục đã trả: %w", err)
		}
		if err := g.oweEvent(ctx, tx, item, scanv1.QuarantineEvent_ACTION_RESTORE, done.id); err != nil {
			return err
		}
		if _, err := g.st.moveOwedRecords(ctx, tx); err != nil {
			return err
		}
		return updateCommand(ctx, tx, done)
	}); err != nil {
		return err
	}
	g.st.wakeSender() // changeCommand chỉ đánh thức khi ảnh chụp của lệnh có chỗ; sự kiện vào trước nó.
	g.step(RestoreSaved)
	if err := g.settleReturned(ctx); err != nil && ctx.Err() == nil {
		g.log.WarnContext(ctx, "chưa dọn được bản đã trả trong khu cách ly", "item_id", item.id, "err", err)
	}
	return nil
}

// restoreFailed lấy lý do Lỗi từ err; ok = false khi err là lỗi tạm, phải làm lại.
func restoreFailed(err error) (failed *restoreError, ok bool) {
	ok = errors.As(err, &failed)
	return failed, ok
}
