// Package store là thư mục kho gói của Update Service (06.20 mục 3): volume
// package-store, gắn vào /srv/edr/packages. Mọi thao tác trên tệp của kho nằm ở đây, qua
// một os.Root nên không đường dẫn nào, kể cả qua liên kết mềm, ra khỏi thư mục đó.
//
// Tệp này mở kho và đọc chỗ trống; package.go nhận, kiểm và đổi chỗ từng gói; survey.go nhìn
// xem kho đang có gì để lượt soát khớp lại với database; disk.go là các lời gọi sửa đĩa.
package store

import (
	"errors"
	"fmt"
	"math"
	"os"

	"golang.org/x/sys/unix"
)

// probeName là tệp thử ghi lúc mở kho. Tên bắt đầu bằng dấu chấm nên Agent Gateway không
// phục vụ nó, kể cả khi dịch vụ chết trước lúc xoá.
const probeName = ".write-check"

// Store là kho gói đang mở. Nhiều goroutine dùng chung được.
type Store struct {
	root disk // Gốc của kho; mọi đường dẫn đều tính từ đây.
}

// Open mở kho lúc dịch vụ khởi động và thử ghi một tệp vào đó.
//
// dir: gốc của kho, lấy từ EDR_UPDATE_SERVICE_STORE_DIR.
//
// Trả lỗi khi thư mục không có, hoặc không ghi được: volume gắn chỉ đọc hay thuộc user
// khác. Dịch vụ dừng ngay lúc đó thay vì để lần nhập gói đầu tiên mới lộ ra.
func Open(dir string) (*Store, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("mở kho gói: %w", err)
	}
	if err := probe(root); err != nil {
		return nil, errors.Join(fmt.Errorf("kho gói %s không ghi được: %w", dir, err), root.Close())
	}
	return &Store{root: disk{Root: root}}, nil
}

// OnWrite đặt hàm được gọi ngay trước mỗi lần sửa đĩa, với tên thao tác và đường dẫn. Chỉ
// test dùng, để giết tiến trình ở đúng từng bước (06.20 mục 15, ca 9); bản chạy thật không
// gọi. Phải gọi trước khi kho được dùng.
func (s *Store) OnWrite(step func(op, name string)) { s.root.step = step }

// probe tạo rồi xoá tệp thử. Tệp còn sót từ lần chạy trước được ghi đè. Trả lỗi của bước
// đầu tiên hỏng.
func probe(root *os.Root) error {
	file, err := root.OpenFile(probeName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(file.Close(), root.Remove(probeName))
}

// FreeBytes trả số byte còn ghi được trên volume của kho, theo phần dành cho user thường:
// phần Linux giữ riêng cho root không tính, vì dịch vụ không dùng được. Trang Gói cập nhật
// hiện số này. Trả lỗi khi không đọc được thông tin hệ tệp.
func (s *Store) FreeBytes() (uint64, error) {
	dir, err := s.root.Open(".")
	if err != nil {
		return 0, fmt.Errorf("mở thư mục kho gói: %w", err)
	}
	defer func() { _ = dir.Close() }() // Chỉ đọc: lỗi lúc đóng không làm sai số vừa đọc.
	var stat unix.Statfs_t
	if err := unix.Fstatfs(int(dir.Fd()), &stat); err != nil { // #nosec G115 -- số mô tả tệp luôn vừa int
		return 0, fmt.Errorf("đọc chỗ trống của kho gói: %w", err)
	}
	block := uint64(stat.Bsize) // #nosec G115 -- cỡ khối do kernel trả luôn dương
	// Hệ tệp báo số khối vô lý (một số hệ tệp ảo báo "vô hạn") thì trả số lớn nhất thay vì
	// để phép nhân tràn thành một số nhỏ.
	if block != 0 && stat.Bavail > math.MaxUint64/block {
		return math.MaxUint64, nil
	}
	return stat.Bavail * block, nil
}

// Close đóng kho khi dịch vụ dừng. Trả lỗi của hệ điều hành.
func (s *Store) Close() error { return s.root.Close() }
