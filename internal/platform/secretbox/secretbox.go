// Package secretbox mã hoá bí mật trước khi ghi vào database bằng khoá AES-256 nằm trong tệp ngoài database, để bản
// sao hay bản sao lưu database không đủ để đọc bí mật. Agent Management dùng cho bí mật mã gỡ (LLD 9.7); Integration
// Service dùng cho khoá và mật khẩu của kết nối ra ngoài (06.22 mục 4.4).
//
// Khuôn của bản mã là AES-256-GCM với nonce 96 bit sinh ngẫu nhiên đứng trước: nonce ‖ bản mã ‖ thẻ 16 byte. Khuôn này
// đã nằm trong database đang chạy, nên không đổi được nếu không có bước chuyển dữ liệu.
//
// Gói không biết bản mã thuộc về ai: bên gọi đưa aad, là chuỗi buộc bản mã vào đúng chủ và đích của nó.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// keyBytes là cỡ khoá AES-256: 256 bit ngẫu nhiên.
const keyBytes = 32

// versionName giới hạn tên phiên bản khoá, vì tên này được dùng làm tên tệp trong thư mục khoá: không có dấu "/" hay
// ".." nào đi ra ngoài thư mục được.
var versionName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// Box mã hoá bằng khoá của phiên bản hiện hành và mở được bản mã của các phiên bản cũ còn trong cùng thư mục.
type Box struct {
	dir     string      // Thư mục khoá; giữ cả khoá cũ để mở bản mã đã lưu.
	version string      // Phiên bản ghi cạnh bản mã để lần sau tìm đúng khoá.
	active  cipher.AEAD // AES-256-GCM, tự sinh và ghép nonce cho mỗi lần Seal.
}

// Check kiểm cấu hình khoá mà không đọc tệp, để dịch vụ từ chối khởi động khi biến môi trường viết sai, còn tệp khoá
// thiếu thì vẫn khởi động được.
//
// Tham số:
//   - dir:     thư mục khoá, từ cấu hình.
//   - version: tên tệp khoá hiện hành, từ cấu hình.
//
// Trả lỗi khi dir rỗng hoặc version không phải một tên tệp đơn giản.
func Check(dir, version string) error {
	if dir == "" || !versionName.MatchString(version) {
		return errors.New("cấu hình thư mục hoặc phiên bản khoá mã hoá không hợp lệ")
	}
	return nil
}

// Load nạp khoá phiên bản version trong thư mục dir đã được mount chỉ đọc.
//
// Tham số:
//   - dir:     thư mục khoá.
//   - version: tên tệp khoá, ví dụ "v1".
//
// Trả lỗi khi cấu hình sai, thiếu tệp (errors.Is(err, fs.ErrNotExist)), quyền đọc quá rộng, không phải tệp thường
// hoặc sai kích thước.
func Load(dir, version string) (*Box, error) {
	if err := Check(dir, version); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir) // Mọi đường dẫn sau đây không ra khỏi dir được, kể cả qua liên kết tượng trưng.
	if err != nil {
		return nil, fmt.Errorf("mở thư mục khoá mã hoá: %w", err)
	}
	defer func() { _ = root.Close() }()
	// Kiểm trước khi mở để cấu hình nhầm thành FIFO cũng trả lỗi ngay, không treo lúc mở.
	info, err := root.Stat(version)
	if err != nil {
		return nil, fmt.Errorf("kiểm tệp khoá mã hoá: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("tệp khoá mã hoá phải là tệp thường")
	}
	file, err := root.Open(version)
	if err != nil {
		return nil, fmt.Errorf("mở tệp khoá mã hoá: %w", err)
	}
	defer func() { _ = file.Close() }()
	// Kiểm quyền trên chính tệp sẽ đọc, kể cả khi tên được đổi đồng thời.
	info, err = file.Stat()
	if err != nil {
		return nil, fmt.Errorf("kiểm tệp khoá mã hoá: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() != keyBytes {
		return nil, errors.New("tệp khoá mã hoá phải có đúng 32 byte và chỉ dành cho chủ tệp")
	}
	// Giới hạn đọc nếu tệp thay đổi kích thước sau lần kiểm trên.
	key, err := io.ReadAll(io.LimitReader(file, keyBytes+1))
	defer clear(key) // Khoá dạng rõ chỉ sống tới khi dựng xong bộ mã hoá.
	if err != nil {
		return nil, fmt.Errorf("đọc tệp khoá mã hoá: %w", err)
	}
	if len(key) != keyBytes {
		return nil, errors.New("khoá mã hoá phải có đúng 32 byte")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("dựng AES: %w", err)
	}
	// NewGCMWithRandomNonce tự sinh nonce 96 bit và ghép vào đầu bản mã; mỗi phiên bản khoá phải dùng dưới 2³² lần ghi.
	active, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("dựng GCM: %w", err)
	}
	return &Box{dir: dir, version: version, active: active}, nil
}

// Init tạo khoá ngẫu nhiên cho phiên bản version khi chưa có. Không bao giờ thay khoá đã có, kể cả khi hai job khởi
// tạo cùng chạy, vì thay khoá là mất mọi bí mật đã mã hoá bằng nó.
//
// Tham số: như Load.
//
// Trả lỗi khi cấu hình sai, khoá đã có mà không dùng được, hoặc không sinh hay ghi được khoá mới.
func Init(dir, version string) error {
	if _, err := Load(dir, version); !errors.Is(err, os.ErrNotExist) {
		return err // nil khi khoá đã có và dùng được.
	}
	// Ghi vào tệp tạm (os.CreateTemp tạo quyền 0600) rồi mới đặt tên thật bằng liên kết cứng: tệp đích xuất hiện
	// nguyên vẹn, và hệ điều hành chặn việc ghi đè tệp đã có.
	file, err := os.CreateTemp(dir, ".key-*")
	if err != nil {
		return fmt.Errorf("tạo tệp khoá tạm: %w", err)
	}
	name := file.Name()
	defer func() { _ = os.Remove(name) }() // #nosec G703 -- đường dẫn do os.CreateTemp ở trên tạo.
	var key [keyBytes]byte
	defer clear(key[:])
	_, err = rand.Read(key[:])
	if err == nil {
		_, err = file.Write(key[:])
	}
	if err == nil {
		err = file.Sync() // Khoá phải nằm trên đĩa trước khi có bí mật nào dùng nó.
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return fmt.Errorf("ghi khoá mới: %w", err)
	}
	err = os.Link(name, filepath.Join(dir, version))
	if errors.Is(err, os.ErrExist) {
		_, err = Load(dir, version) // Job khác vừa tạo trước: dùng khoá của job đó.
	}
	if err != nil {
		return fmt.Errorf("đặt tệp khoá: %w", err)
	}
	return nil
}

// Version trả tên phiên bản khoá mà Seal dùng, để ghi cạnh bản mã.
func (b *Box) Version() string { return b.version }

// Seal mã hoá plaintext bằng khoá hiện hành.
//
// Tham số:
//   - plaintext: bí mật dạng rõ; bên gọi vẫn phải clear nó sau khi dùng.
//   - aad:       dữ liệu buộc bản mã vào chủ và đích của nó; không nằm trong bản mã, phải đưa lại đúng khi Open.
//
// Trả nonce ‖ bản mã ‖ thẻ xác thực.
func (b *Box) Seal(plaintext, aad []byte) []byte {
	return b.active.Seal(nil, nil, plaintext, aad) // #nosec G407 -- NewGCMWithRandomNonce yêu cầu nonce rỗng và tự sinh nonce.
}

// Open giải mã sealed bằng khoá phiên bản version, là phiên bản lưu cạnh bản mã.
//
// Tham số:
//   - version: phiên bản khoá đã mã hoá sealed.
//   - sealed:  bản mã của Seal.
//   - aad:     đúng dữ liệu đã đưa cho Seal.
//
// Trả bí mật dạng rõ, bên gọi phải clear. Trả lỗi khi thiếu khoá phiên bản đó, bản mã bị sửa hay cắt, hoặc aad không
// khớp.
func (b *Box) Open(version string, sealed, aad []byte) ([]byte, error) {
	key := b
	if version != b.version {
		var err error
		if key, err = Load(b.dir, version); err != nil {
			return nil, err
		}
	}
	plaintext, err := key.active.Open(nil, nil, sealed, aad)
	if err != nil {
		return nil, fmt.Errorf("mở bản mã: %w", err)
	}
	return plaintext, nil
}
