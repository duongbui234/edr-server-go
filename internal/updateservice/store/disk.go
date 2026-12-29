package store

import (
	"io/fs"
	"os"
	"time"
)

// disk là os.Root của kho, với mọi lời gọi sửa đĩa đi qua một điểm quan sát. Nhờ vậy test
// dừng được tiến trình trước từng lần sửa mà không cần một danh sách các bước: mã mới thêm
// một lần sửa thì test tự có thêm một điểm dừng. Đọc thì không qua đây.
type disk struct {
	*os.Root
	step func(op, name string) // Do OnWrite đặt; nil khi chạy thật.
}

// at báo sắp làm op lên name.
func (d disk) at(op, name string) {
	if d.step != nil {
		d.step(op, name)
	}
}

// Các hàm dưới đây có cùng tham số và cùng lỗi với hàm cùng tên của os.Root.

// Rename đổi tên một tệp hay thư mục.
func (d disk) Rename(from, to string) error {
	d.at("rename", from+" -> "+to)
	return d.Root.Rename(from, to)
}

// RemoveAll xoá cả cây thư mục.
func (d disk) RemoveAll(name string) error {
	d.at("remove", name)
	return d.Root.RemoveAll(name)
}

// MkdirAll tạo thư mục cùng các thư mục cha.
func (d disk) MkdirAll(name string, mode fs.FileMode) error {
	d.at("mkdir", name)
	return d.Root.MkdirAll(name, mode)
}

// WriteFile ghi trọn một tệp.
func (d disk) WriteFile(name string, data []byte, mode fs.FileMode) error {
	d.at("write", name)
	return d.Root.WriteFile(name, data, mode)
}

// OpenFile mở một tệp để ghi. Trong gói này chỗ chỉ đọc dùng Open.
func (d disk) OpenFile(name string, flag int, mode fs.FileMode) (*os.File, error) {
	d.at("write", name)
	return d.Root.OpenFile(name, flag, mode)
}

// Chmod đổi quyền.
func (d disk) Chmod(name string, mode fs.FileMode) error {
	d.at("chmod", name)
	return d.Root.Chmod(name, mode)
}

// Chtimes đổi giờ đọc và giờ sửa.
func (d disk) Chtimes(name string, access, modified time.Time) error {
	d.at("chtimes", name)
	return d.Root.Chtimes(name, access, modified)
}
