package agentsim

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// Tệp này bảo đảm mỗi lúc chỉ một tiến trình gỡ Agent trên một tệp trạng thái. Hai tiến trình gặp nhau là chuyện thường: trình
// quản lý dịch vụ bật lại lệnh session đúng lúc người ở Máy đang gỡ, hoặc họ gõ uninstall lần hai vì tưởng lần đầu bị treo. Cả
// hai cùng mở phiên thì phiên sau thay phiên trước và tin gỡ có thể mất; bên về sau còn có thể xoá tệp của bản cài mới.

// removalSuffix là tệp khoá cạnh tệp trạng thái. Không khoá chính tệp trạng thái: đóng một tệp thì Linux bỏ mọi khoá kiểu fcntl
// mà tiến trình đang có trên nó, gồm cả khoá của SQLite.
const removalSuffix = ".removing"

// claimRemoval chờ tới khi tiến trình này là bên duy nhất được gỡ Agent của u, theo nhịp holderPoll. Không có hạn: bên đang gỡ
// chỉ chờ server tối đa uninstallReportTimeout, và chết thì hệ điều hành tự nhả khoá.
//
// Trả hàm nhả khoá, luôn phải gọi khi err là nil. gone = true khi bên kia đã gỡ xong: tệp ở đường dẫn không còn, hoặc đã là
// tệp của một bản cài mới, nên bên gọi không được đụng tới nó. Lỗi khi ctx bị huỷ hoặc hệ tệp lỗi.
func (u *Uninstaller) claimRemoval(ctx context.Context) (release func(), gone bool, err error) {
	lock, err := os.OpenFile(u.st.path+removalSuffix, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, fmt.Errorf("mở tệp khoá của việc gỡ: %w", err)
	}
	release = func() { _ = lock.Close() } // Đóng tệp là nhả khoá.
	for {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) // #nosec G115 -- số tệp luôn vừa int.
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			release()
			return nil, false, fmt.Errorf("khoá việc gỡ: %w", err)
		}
		select {
		case <-ctx.Done():
			release()
			return nil, false, ctx.Err()
		case <-u.cfg.clock().After(holderPoll):
		}
	}
	// Bên trước xoá cả tệp trạng thái lẫn tệp khoá, rồi mới nhả. Khoá vừa lấy được khi đó là của tệp đã xoá.
	now, err := os.Stat(u.st.path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		release()
		return nil, false, fmt.Errorf("xem tệp trạng thái: %w", err)
	}
	return release, err != nil || !os.SameFile(now, u.st.file), nil
}
