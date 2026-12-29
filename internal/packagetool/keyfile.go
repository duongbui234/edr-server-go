package packagetool

// Tệp khoá ký của bên phát hành: sinh cặp khoá mới và đọc khoá bí mật.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

const (
	// privateKeyFileName là tên tệp khoá bí mật mà keygen ghi ra. Tên cố định để
	// chạy keygen hai lần vào một thư mục thì lần sau bị từ chối.
	privateKeyFileName = "private.pem"
	// kindLabel mở đầu dòng ghi loại gói, đứng trước khối PEM trong private.pem.
	// PEM cho phép chữ ở ngoài khối và OpenSSL bỏ qua nó, nên tệp vẫn dùng được
	// với mọi công cụ.
	kindLabel = "edr-package-kind: "
	// maxPrivateKeyFileBytes: khoá P-256 dài vài trăm byte; chặn ở đây để chỉ nhầm
	// một tệp lớn thì không đọc hết nó vào bộ nhớ.
	maxPrivateKeyFileBytes = 16 << 10
)

// keyPair là kết quả của generateKeyPair, để in cho người dùng.
type keyPair struct {
	// id: mã khoá, cũng là tên tệp khoá công khai.
	id packagecontract.KeyID
	// privatePath, publicPath: đường dẫn hai tệp vừa ghi.
	privatePath, publicPath string
}

// generateKeyPair sinh một cặp khoá P-256 và ghi hai tệp: private.pem chỉ chủ tệp
// đọc được, và <mã khoá>.pem là khoá công khai để đặt lên server.
//
// kind: loại gói mà khoá này sẽ ký, ghi vào private.pem để build từ chối dùng nhầm
// khoá. dir: thư mục nhận hai tệp, được tạo nếu chưa có.
//
// Trả đường dẫn hai tệp và mã khoá. Lỗi khi một trong hai tệp đã có (không bao giờ
// ghi đè: mất khoá bí mật là không ký được bản cập nhật nào nữa), hoặc không ghi
// được. Có lỗi thì không để lại tệp dở.
func generateKeyPair(kind packagecontract.Kind, dir string) (keyPair, error) {
	// 0700: thư mục chứa khoá bí mật không cho người khác vào.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return keyPair{}, fmt.Errorf("tạo thư mục khoá: %w", err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return keyPair{}, fmt.Errorf("sinh khoá: %w", err)
	}
	id, err := packagecontract.KeyIDOf(&key.PublicKey)
	if err != nil {
		return keyPair{}, err
	}
	// Các slice dưới đây chứa khoá bí mật dạng rõ nên được xoá ở mọi nhánh thoát.
	// Bản nằm trong key thì thư viện chuẩn không cho xoá; tiến trình thoát ngay
	// sau lệnh này.
	privateDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return keyPair{}, fmt.Errorf("mã hoá khoá bí mật: %w", err)
	}
	defer clear(privateDER)
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})
	defer clear(privatePEM)
	// Cấp đủ chỗ trước để append không chép khoá sang một vùng nhớ khác mà không
	// ai xoá.
	privateFile := make([]byte, 0, len(kindLabel)+len(kind)+1+len(privatePEM))
	defer func() { clear(privateFile) }()
	privateFile = append(privateFile, kindLabel+string(kind)+"\n"...)
	privateFile = append(privateFile, privatePEM...)

	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return keyPair{}, fmt.Errorf("mã hoá khoá công khai: %w", err)
	}
	pair := keyPair{
		id:          id,
		privatePath: filepath.Join(dir, privateKeyFileName),
		publicPath:  filepath.Join(dir, id.String()+".pem"),
	}
	if err := writeNewFile(pair.privatePath, 0o600, privateFile); err != nil {
		return keyPair{}, err
	}
	// Khoá công khai không có dòng loại gói: server đòi tệp chỉ chứa đúng khối PEM.
	if err := writeNewFile(pair.publicPath, 0o644, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})); err != nil {
		// Bỏ khoá bí mật vừa tạo, để chạy lại được mà không vướng "đã có tệp".
		return keyPair{}, errors.Join(err, os.Remove(pair.privatePath))
	}
	return pair, nil
}

// writeNewFile ghi một tệp chưa từng có và chờ dữ liệu xuống đĩa.
//
// path: tệp sẽ tạo. mode: quyền của tệp ngay từ lúc tạo, nên không có khoảnh khắc
// nào người khác đọc được khoá bí mật. data: toàn bộ nội dung.
//
// Trả lỗi khi tệp đã có hoặc không ghi được; tệp ghi dở thì bị xoá.
func writeNewFile(path string, mode os.FileMode, data []byte) error {
	return createFile(path, mode, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// createFile tạo một tệp chưa từng có rồi gọi fill để ghi nội dung.
//
// path: tệp sẽ tạo. mode: quyền của tệp. fill: hàm ghi nội dung vào w; trả lỗi thì
// tệp bị xoá.
//
// Trả nil khi nội dung đã xuống đĩa; lỗi nêu đường dẫn khi tệp đã có, và mọi lỗi
// ghi khác. Có lỗi sau khi tạo thì xoá đúng tệp vừa tạo.
func createFile(path string, mode os.FileMode, fill func(w io.Writer) error) error {
	// O_EXCL: hệ điều hành từ chối nếu đường dẫn đã có, kể cả là liên kết mềm, nên
	// không có khe hở giữa lúc kiểm và lúc tạo.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode) // #nosec G304 -- người dùng tự chỉ đường dẫn ở dòng lệnh của mình
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("đã có tệp %s, không ghi đè", path)
	}
	if err != nil {
		return fmt.Errorf("tạo tệp: %w", err)
	}
	if err := finishFile(f, fill); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

// finishFile ghi nội dung, đẩy xuống đĩa rồi đóng f ở mọi nhánh.
//
// f: tệp vừa tạo, đang mở để ghi. fill: hàm ghi nội dung.
//
// Trả lỗi đầu tiên gặp phải. Lỗi của Close cũng tính, vì vài hệ tệp chỉ báo hết
// chỗ ở lúc đó.
func finishFile(f *os.File, fill func(w io.Writer) error) error {
	err := fill(f)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("ghi %s: %w", f.Name(), err)
	}
	return nil
}

// signingKey là một khoá bí mật đã đọc từ tệp.
type signingKey struct {
	// private: khoá dùng để ký.
	private *ecdsa.PrivateKey
	// id: mã khoá, để in cho người dùng.
	id packagecontract.KeyID
	// kind: loại gói ghi trong tệp; rỗng khi khoá do công cụ khác sinh, ví dụ
	// OpenSSL, nên không biết khoá dành cho loại nào.
	kind packagecontract.Kind
}

// loadSigningKeys đọc các khoá bí mật và đòi chúng dành cho đúng loại gói.
//
// paths: giá trị các cờ --key. kind: loại gói sắp ký. stderr: nơi nhắc khi một
// khoá không ghi loại.
//
// Trả các khoá theo thứ tự của paths. Lỗi khi một tệp không đọc được, hoặc là
// RejectError với ReasonWrongKey khi khoá được sinh cho loại khác: server sẽ từ
// chối đúng gói này với đúng mã đó.
func loadSigningKeys(paths []string, kind packagecontract.Kind, stderr io.Writer) ([]signingKey, error) {
	var keys []signingKey
	for _, path := range paths {
		key, err := readPrivateKeyFile(path)
		if err != nil {
			return nil, fmt.Errorf("khoá %s: %w", path, err)
		}
		switch key.kind {
		case kind:
		case "":
			if err := write(stderr, fmt.Sprintf("khoá %s (%s) không ghi loại gói; hãy tự kiểm khoá công khai của nó nằm ở thư mục %s trên server\n", key.id, path, kind)); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("khoá %s: %w", path, &packagecontract.RejectError{
				Reason:  packagecontract.ReasonWrongKey,
				Message: fmt.Sprintf("khoá này sinh cho gói loại %s, không ký được gói loại %s", key.kind, kind),
			})
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// readPrivateKeyFile đọc một tệp khoá bí mật.
//
// path: giá trị cờ --key.
//
// Trả khoá; lỗi khi tệp không đọc được, quá lớn hoặc không qua parsePrivateKey.
func readPrivateKeyFile(path string) (signingKey, error) {
	f, err := os.Open(path) // #nosec G304 -- người dùng tự chỉ tệp ở dòng lệnh của mình
	if err != nil {
		return signingKey{}, fmt.Errorf("mở tệp: %w", err)
	}
	defer func() { _ = f.Close() }() // Tệp chỉ đọc: lỗi lúc đóng không làm sai dữ liệu đã đọc.
	// Đọc vào một vùng cỡ cố định thay vì io.ReadAll: ReadAll nới vùng nhớ dần và
	// để lại các bản chép dở của khoá mà không xoá được.
	data := make([]byte, maxPrivateKeyFileBytes)
	defer clear(data)
	n, err := io.ReadFull(f, data)
	if err == nil {
		return signingKey{}, fmt.Errorf("tệp dài từ %d byte trở lên, không phải khoá", maxPrivateKeyFileBytes)
	}
	// Hết tệp trước khi đầy vùng nhớ là trường hợp bình thường.
	if !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return signingKey{}, fmt.Errorf("đọc tệp: %w", err)
	}
	return parsePrivateKey(data[:n])
}

// parsePrivateKey đọc nội dung một tệp khoá bí mật, do keygen hay do OpenSSL ghi.
//
// data: toàn bộ byte của tệp; bên gọi xoá sau khi dùng. Nhận khối "PRIVATE KEY"
// (PKCS #8) và "EC PRIVATE KEY" (SEC 1, kiểu của "openssl ecparam -genkey", có khối
// "EC PARAMETERS" đứng trước).
//
// Trả khoá cùng mã khoá và loại gói nếu tệp có ghi. Lỗi khi tệp không có đúng một
// khoá bí mật P-256, khi khoá được bảo vệ bằng mật khẩu, hoặc dòng loại gói sai.
// Lời lỗi không chép lại nội dung tệp.
func parsePrivateKey(data []byte) (signingKey, error) {
	var key signingKey
	rest := data
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		// "openssl ecparam -genkey" ghi tham số đường cong thành một khối riêng trước
		// khoá. Khoá tự nó đã nói đường cong nên khối này không cần đọc.
		if block.Type == "EC PARAMETERS" {
			continue
		}
		private, err := parseKeyBlock(block)
		// Khối đã giải mã là một bản chép nữa của khoá.
		clear(block.Bytes)
		if err != nil {
			return signingKey{}, err
		}
		if key.private != nil {
			return signingKey{}, errors.New("tệp chứa hơn một khoá bí mật")
		}
		key.private = private
	}
	if key.private == nil {
		return signingKey{}, errors.New("tệp không chứa khoá bí mật dạng PEM")
	}
	if key.private.Curve != elliptic.P256() {
		return signingKey{}, errors.New("khoá bí mật phải là ECDSA P-256")
	}
	var err error
	if key.id, err = packagecontract.KeyIDOf(&key.private.PublicKey); err != nil {
		return signingKey{}, err
	}
	key.kind, err = readKindLabel(data)
	return key, err
}

// parseKeyBlock đọc một khối PEM trong tệp khoá.
//
// block: khối vừa tách. Trả khoá bí mật ECDSA, chưa xét đường cong; lỗi khi khối
// là thứ khác, có mật khẩu hoặc hỏng.
func parseKeyBlock(block *pem.Block) (*ecdsa.PrivateKey, error) {
	// Khoá SEC 1 có mật khẩu mang các dòng Proc-Type, DEK-Info ở đầu khối.
	if block.Type == "ENCRYPTED PRIVATE KEY" || len(block.Headers) != 0 {
		return nil, errors.New("khoá đang được bảo vệ bằng mật khẩu; hãy bỏ mật khẩu ra một tệp tạm rồi ký")
	}
	switch block.Type {
	case "EC PRIVATE KEY":
		key, err := x509.ParseECPrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("khoá bí mật hỏng: %w", err)
		}
		return key, nil
	case "PRIVATE KEY":
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("khoá bí mật hỏng: %w", err)
		}
		key, ok := parsed.(*ecdsa.PrivateKey)
		if !ok {
			return nil, errors.New("khoá bí mật phải là ECDSA P-256")
		}
		return key, nil
	case "PUBLIC KEY":
		return nil, errors.New("đây là khoá công khai; để ký cần khoá bí mật")
	default:
		return nil, fmt.Errorf("khối PEM %q không phải khoá bí mật", block.Type)
	}
}

// readKindLabel tìm dòng loại gói mà keygen ghi ở đầu tệp khoá.
//
// data: toàn bộ byte của tệp khoá.
//
// Trả loại gói; rỗng khi tệp không mở đầu bằng dòng đó (khoá của OpenSSL); lỗi khi
// dòng ghi một loại không có, vì đoán bừa thì mất tác dụng chặn nhầm khoá.
func readKindLabel(data []byte) (packagecontract.Kind, error) {
	line, found := bytes.CutPrefix(data, []byte(kindLabel))
	if !found {
		return "", nil
	}
	line, _, _ = bytes.Cut(line, []byte("\n"))
	// TrimSpace bỏ "\r" khi tệp được lưu lại bằng trình soạn thảo của Windows.
	kind := packagecontract.Kind(bytes.TrimSpace(line))
	if !slices.Contains(packagecontract.Kinds(), kind) {
		return "", fmt.Errorf("dòng %q trong tệp khoá ghi một loại gói không có", strings.TrimSpace(kindLabel))
	}
	return kind, nil
}
