package packagetool

// Ghi tệp .edrpkg: đóng gói mới và thêm chữ ký số vào gói đã có.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// buildPackage đóng các tệp thành một gói đã ký.
//
// manifest: thông tin gói, chưa có danh sách tệp. paths: các tệp nguồn; thứ tự này
// là thứ tự nối trong gói, và tên trong gói là tên cuối của đường dẫn. keys: khoá
// ký, mỗi khoá một chữ ký số. out: tệp gói sẽ tạo.
//
// Trả phần đầu và manifest đầy đủ của gói vừa ghi. Lỗi khi một tệp nguồn không đọc
// được hay đổi trong lúc đóng gói, khi out đã có, hoặc là RejectError khi gói sai
// luật ở 06.20 mục 4.2. Có lỗi thì không để lại tệp out.
func buildPackage(manifest packagecontract.Manifest, paths []string, keys []signingKey, out string) (packagecontract.Header, packagecontract.Manifest, error) {
	// fail trả lỗi cùng hai giá trị rỗng, để các nhánh lỗi dưới đây ngắn gọn.
	fail := func(err error) (packagecontract.Header, packagecontract.Manifest, error) {
		return packagecontract.Header{}, packagecontract.Manifest{}, err
	}
	// Lượt 1 chỉ hỏi cỡ, để tên sai hay gói quá cỡ lộ ra trước khi băm hàng GB.
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return fail(fmt.Errorf("đọc tệp nguồn: %w", err))
		}
		if !info.Mode().IsRegular() {
			return fail(fmt.Errorf("%s không phải tệp thường", path))
		}
		manifest.Files = append(manifest.Files, packagecontract.File{Name: filepath.Base(path), Size: info.Size()})
	}
	if err := manifest.Check(); err != nil {
		return fail(err)
	}
	// Lượt 2 tính mã băm. Cỡ lấy lại từ số byte thật sự đọc được.
	for i, path := range paths {
		if err := readSource(path, func(r io.Reader) error {
			file, err := packagecontract.NewFile(manifest.Files[i].Name, r)
			manifest.Files[i] = file
			return err
		}); err != nil {
			return fail(err)
		}
	}
	// NewHeader kiểm lại mọi luật, vì tệp có thể đã dài ra từ lượt 1.
	header, err := packagecontract.NewHeader(manifest)
	if err != nil {
		return fail(err)
	}
	for _, key := range keys {
		if err := header.AddSignature(key.private); err != nil {
			return fail(err)
		}
	}
	// 0644: gói không phải bí mật, chữ ký số giữ cho nó không bị sửa.
	err = createFile(out, 0o644, func(w io.Writer) error {
		if err := writeHeader(w, header); err != nil {
			return err
		}
		// Lượt 3 chép nội dung và băm lại đúng các byte vừa ghi. Một tệp nguồn bị
		// sửa sau lượt 2 thì lệnh hỏng ở đây, thay vì ra một gói mà server từ chối.
		for i, path := range paths {
			if err := readSource(path, func(r io.Reader) error {
				return manifest.Files[i].CheckContent(io.TeeReader(r, w))
			}); err != nil {
				// Chỉ RejectError mới là "nội dung khác lúc băm"; lỗi khác là lỗi đĩa.
				if _, changed := errors.AsType[*packagecontract.RejectError](err); changed {
					return fmt.Errorf("%s đổi trong lúc đóng gói: %w", path, err)
				}
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fail(err)
	}
	return header, manifest, nil
}

// readSource mở một tệp nguồn, đưa cho read rồi đóng lại. Mỗi lúc chỉ mở một tệp,
// vì bộ nhận diện có tới 1.000 tệp, gần bằng số tệp một tiến trình được mở.
//
// path: tệp nguồn. read: hàm đọc nội dung.
//
// Trả lỗi mở tệp hoặc lỗi của read.
func readSource(path string, read func(r io.Reader) error) error {
	f, err := os.Open(path) // #nosec G304 -- người dùng tự chỉ tệp ở dòng lệnh của mình
	if err != nil {
		return fmt.Errorf("mở tệp nguồn: %w", err)
	}
	defer func() { _ = f.Close() }() // Tệp chỉ đọc: lỗi lúc đóng không làm sai dữ liệu đã đọc.
	return read(f)
}

// writeHeader ghi phần đầu đã ký vào w; lỗi khi phần đầu chưa đúng khuôn hoặc w
// không ghi được.
func writeHeader(w io.Writer, header packagecontract.Header) error {
	data, err := header.Encode()
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("ghi phần đầu của gói: %w", err)
	}
	return nil
}

// signPackage thêm một chữ ký số vào gói đã có. Phần đầu dài ra nên cả tệp phải
// ghi lại: ghi vào một tệp tạm cạnh gói rồi đổi tên đè lên. Dừng giữa chừng thì
// gói cũ còn nguyên, vì bên phát hành không đóng lại được đúng gói đó nếu đã quên
// giờ phát hành (06.20 mục 4.5).
//
// path: tệp gói. keyPath: tệp khoá bí mật. stderr: nơi nhắc khi khoá không ghi
// loại gói.
//
// Trả phần đầu mới và manifest. Lỗi khi gói hỏng, sai luật, nội dung không đúng mã
// băm, khoá dành cho loại khác, khoá đã ký gói này, hoặc đã đủ bốn chữ ký số.
func signPackage(path, keyPath string, stderr io.Writer) (packagecontract.Header, packagecontract.Manifest, error) {
	// fail trả lỗi cùng hai giá trị rỗng.
	fail := func(err error) (packagecontract.Header, packagecontract.Manifest, error) {
		return packagecontract.Header{}, packagecontract.Manifest{}, err
	}
	// Đi hết liên kết mềm để đổi tên đè lên tệp thật, không phải lên liên kết.
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fail(fmt.Errorf("mở gói: %w", err))
	}
	source, err := os.Open(path) // #nosec G304 -- người dùng tự chỉ tệp ở dòng lệnh của mình
	if err != nil {
		return fail(fmt.Errorf("mở gói: %w", err))
	}
	defer func() { _ = source.Close() }() // Tệp chỉ đọc: lỗi lúc đóng không làm sai dữ liệu đã đọc.
	info, err := source.Stat()
	if err != nil {
		return fail(fmt.Errorf("mở gói: %w", err))
	}
	header, err := packagecontract.ReadHeader(source)
	if err != nil {
		return fail(err)
	}
	// Chưa kiểm được chữ ký số cũ, vì lệnh này không có khoá công khai nào.
	manifest, err := header.UnverifiedManifest()
	if err != nil {
		return fail(err)
	}
	keys, err := loadSigningKeys([]string{keyPath}, manifest.Kind, stderr)
	if err != nil {
		return fail(err)
	}
	if err := header.AddSignature(keys[0].private); err != nil {
		return fail(err)
	}
	// Cùng thư mục với gói, để đổi tên không phải chép sang hệ tệp khác.
	temporary, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return fail(fmt.Errorf("tạo tệp tạm: %w", err))
	}
	err = finishFile(temporary, func(w io.Writer) error {
		if err := writeHeader(w, header); err != nil {
			return err
		}
		// Kiểm nội dung trong lúc chép: không ký thêm cho một gói đã hỏng.
		if err := manifest.CheckContent(io.TeeReader(source, w)); err != nil {
			return err
		}
		// CreateTemp luôn tạo tệp 0600; trả lại đúng quyền của gói cũ.
		return temporary.Chmod(info.Mode().Perm())
	})
	if err == nil {
		err = os.Rename(temporary.Name(), path)
	}
	if err != nil {
		return fail(errors.Join(err, os.Remove(temporary.Name())))
	}
	return header, manifest, nil
}
