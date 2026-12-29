package store

// Nhìn xem kho đang có gì, cho lượt soát (06.20 mục 7.4). Các hàm ở đây chỉ đọc tên, cỡ và
// giờ của tệp, không đọc nội dung: lượt soát chạy mỗi phút trên kho tới 10 GB.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"syscall"

	"github.com/google/uuid"
	"golang.org/x/sys/unix"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Published liệt kê mọi thứ đang nằm ở chỗ của gói: <loại>/<phiên bản> và
// rules/<tên>/<phiên bản>, kể cả thư mục lạ và thư mục đã đổi sang tên ẩn (xem Evict).
//
// Chỗ nào chưa có thư mục thì coi là trống. Trả *Error của những chỗ không đọc được, kèm
// danh sách của những chỗ đọc được: một thư mục hỏng không che các gói khác.
func (s *Store) Published() ([]Dir, error) {
	var out []Dir
	var failed error
	for _, kind := range packagecontract.Kinds() {
		found, err := s.list(string(kind))
		failed = errors.Join(failed, err)
		if kind != packagecontract.KindRules {
			out = append(out, found...)
			continue
		}
		for _, name := range found { // Gói luật nằm sâu thêm một cấp: tên gói rồi mới tới phiên bản.
			versions, err := s.list(string(name))
			failed = errors.Join(failed, err)
			out = append(out, versions...)
		}
	}
	return out, failed
}

// Staged, Shelved và Trashed liệt kê .staging, .locked và .trash. Chưa có thư mục thì trả
// rỗng. Trả *Error khi không đọc được.
func (s *Store) Staged() ([]Dir, error)  { return s.list(stagingRoot) }
func (s *Store) Shelved() ([]Dir, error) { return s.list(lockedRoot) }
func (s *Store) Trashed() ([]Dir, error) { return s.list(trashRoot) }

// list trả đường dẫn của mọi thứ trong thư mục parent, xếp theo tên. Tệp đứng một mình cũng
// có trong kết quả: nó chiếm chỗ như một thư mục.
func (s *Store) list(parent string) ([]Dir, error) {
	entries, err := fs.ReadDir(s.root.FS(), parent)
	if IsAbsent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, &Error{Op: "liệt kê " + parent, Err: err}
	}
	out := make([]Dir, len(entries))
	for i, entry := range entries {
		out[i] = Dir(path.Join(parent, entry.Name()))
	}
	return out, nil
}

// IsAbsent cho biết err nghĩa là không có tệp hay thư mục đó, khác với đĩa lỗi hay thiếu
// quyền. ENOTDIR cũng vậy: có một tệp nằm ở chỗ phải là thư mục.
func IsAbsent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, unix.ENOTDIR)
}

// ID trả mã ở tên thư mục: upload_id trong .staging, package_id trong .locked và .trash.
// false khi tên không phải UUID, tức là không phải thư mục do dịch vụ này đặt.
func (d Dir) ID() (uuid.UUID, bool) {
	name := path.Base(string(d))
	id, err := uuid.Parse(name)
	return id, err == nil && id.String() == name // Parse còn nhận các cách viết khác.
}

// Hidden cho biết Agent Gateway không bao giờ phục vụ thư mục này: đường dẫn có một tên bắt
// đầu bằng dấu chấm.
func (d Dir) Hidden() bool {
	return slices.ContainsFunc(strings.Split(string(d), "/"), func(name string) bool { return strings.HasPrefix(name, ".") })
}

// Incomplete trả tên tệp đầu tiên của gói bị thiếu, sai cỡ, hoặc không phải tệp thường; rỗng
// khi đủ. Không đọc nội dung, nên tệp hỏng mà đúng cỡ thì không thấy.
//
// files là danh sách tệp trong manifest đã kiểm. Trả *Error khi không hỏi được hệ tệp.
func (s *Store) Incomplete(dir Dir, files []packagecontract.File) (string, error) {
	for _, want := range files {
		info, err := s.root.Lstat(dir.file(want.Name)) // Lstat: liên kết mềm không phải là tệp của gói.
		if IsAbsent(err) {
			return want.Name, nil
		}
		if err != nil {
			return "", &Error{Op: "xem", File: want.Name, Err: err}
		}
		if !info.Mode().IsRegular() || info.Size() != want.Size {
			return want.Name, nil
		}
	}
	return "", nil
}

// Stamp trả dấu của một thư mục gói: tên, cỡ, số inode và giờ đổi (ctime) của từng tệp. Dấu
// không đổi thì nội dung không đổi, vì không ai đặt lùi ctime được như với giờ sửa. Nhờ vậy
// thư mục đã băm mà sai không bị băm lại mỗi phút.
//
// Trả *Error khi không đọc được.
func (s *Store) Stamp(dir Dir) (string, error) {
	entries, err := fs.ReadDir(s.root.FS(), string(dir))
	if err != nil {
		return "", &Error{Op: "liệt kê " + string(dir), Err: err}
	}
	var out strings.Builder
	for _, entry := range entries {
		info, err := s.root.Lstat(dir.file(entry.Name()))
		if err != nil {
			return "", &Error{Op: "xem", File: entry.Name(), Err: err}
		}
		stat, ok := info.Sys().(*syscall.Stat_t) // Luôn đúng trên Linux, nơi duy nhất dịch vụ chạy.
		if !ok {
			return "", &Error{Op: "xem", File: entry.Name(), Err: errors.ErrUnsupported}
		}
		fmt.Fprintf(&out, "%q %d %d %d.%d\n", entry.Name(), stat.Size, stat.Ino, stat.Ctim.Sec, stat.Ctim.Nsec)
	}
	return out.String(), nil
}
