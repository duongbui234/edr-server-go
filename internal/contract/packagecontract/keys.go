package packagecontract

// Khoá công khai kiểm chữ ký số của gói cập nhật (LLD 06.20 mục 4.1 và 5).
// Update Service đọc thư mục khoá lúc khởi động, còn "edr-package verify" đọc
// cùng kiểu thư mục đó, nên luật đọc nằm ở đây để hai bên không lệch nhau.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Kind là loại gói cập nhật. Giá trị cũng là tên thư mục con trong thư mục khoá
// công khai và giá trị của tham số --kind ở công cụ edr-package.
type Kind string

const (
	// KindAgent: phần mềm EDR Agent.
	KindAgent Kind = "agent"
	// KindContent: bộ nhận diện mã độc.
	KindContent Kind = "content"
	// KindRules: gói luật phát hiện; chỉ dùng ở server, không xuống Agent.
	KindRules Kind = "rules"
)

// Kinds trả ba loại gói theo thứ tự cố định, để trang và log liệt kê giống nhau
// ở mọi lần chạy. Mỗi lần gọi trả một slice mới nên bên gọi sửa được tuỳ ý.
func Kinds() []Kind {
	return []Kind{KindAgent, KindContent, KindRules}
}

// KeyIDSize là số byte của mã khoá trong phần đầu của tệp .edrpkg.
const KeyIDSize = 8

// KeyID là mã khoá: 8 byte đầu của SHA-256 trên khoá công khai dạng PKIX DER.
// Mỗi chữ ký số mang mã này để bên kiểm biết phải thử khoá nào.
type KeyID [KeyIDSize]byte

// String trả mã khoá dạng 16 chữ số hex thường, là dạng hiện trên trang, trong
// log và trong tên tệp khoá mà công cụ ký sinh ra.
func (id KeyID) String() string {
	return hex.EncodeToString(id[:])
}

// KeyIDOf tính mã khoá của một khoá công khai.
//
// pub: khoá công khai P-256, lấy từ ParsePublicKeyPEM hoặc từ khoá bí mật của
// bên ký.
//
// Trả mã khoá; lỗi khi pub không mã hoá được thành PKIX DER (khoá rỗng hay
// đường cong mà thư viện không biết).
func KeyIDOf(pub *ecdsa.PublicKey) (KeyID, error) {
	// MarshalPKIXPublicKey luôn ra một dạng chuẩn duy nhất, nên cùng một khoá
	// cho cùng một mã dù tệp PEM gốc được công cụ nào ghi.
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return KeyID{}, fmt.Errorf("mã hoá khoá công khai: %w", err)
	}
	sum := sha256.Sum256(der)
	var id KeyID
	// copy chỉ lấy đủ KeyIDSize byte đầu của mã băm.
	copy(id[:], sum[:])
	return id, nil
}

// ParsePublicKeyPEM đọc nội dung một tệp khoá công khai.
//
// data: toàn bộ byte của tệp. Tệp đúng chứa duy nhất một khối PEM
// "PUBLIC KEY" mang khoá P-256, trước và sau chỉ có khoảng trắng.
//
// Trả khoá công khai; lỗi khi tệp chứa khoá bí mật, không phải PEM, có nhiều
// hơn một khối, khoá hỏng hoặc không phải P-256. Lời lỗi không chép lại nội
// dung tệp, vì tệp đặt nhầm có thể là khoá bí mật.
func ParsePublicKeyPEM(data []byte) (*ecdsa.PublicKey, error) {
	// Xét khoá bí mật trước mọi thứ khác và trên mọi khối: người vận hành cần
	// được báo đúng việc này, kể cả khi tệp còn có một khoá công khai đúng.
	// Tìm chuỗi thô để bắt cả khối PEM bị cắt cụt, pem.Decode không thấy nó.
	if bytes.Contains(data, []byte("PRIVATE KEY-----")) {
		return nil, errors.New("tệp chứa khoá bí mật; server chỉ được giữ khoá công khai")
	}
	trimmed := bytes.TrimSpace(data)
	// pem.Decode bỏ qua rác đứng trước khối, nên phải tự đòi khối đứng đầu.
	if !bytes.HasPrefix(trimmed, []byte("-----BEGIN ")) {
		return nil, errors.New("tệp không phải PEM")
	}
	block, rest := pem.Decode(trimmed)
	if block == nil {
		return nil, errors.New("khối PEM hỏng")
	}
	if len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("mỗi tệp chỉ được chứa một khoá công khai")
	}
	if block.Type != "PUBLIC KEY" {
		return nil, fmt.Errorf("khối PEM phải là PUBLIC KEY, không phải %q", block.Type)
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("khoá công khai hỏng: %w", err)
	}
	pub, ok := parsed.(*ecdsa.PublicKey)
	// Định dạng gói chỉ có ECDSA P-256 (ADR 0021): RSA, Ed25519 hay P-384 đều
	// không kiểm được chữ ký số nào.
	if !ok || pub.Curve != elliptic.P256() {
		return nil, errors.New("khoá công khai phải là ECDSA P-256")
	}
	return pub, nil
}

// TrustedKey là một khoá công khai đang được tin cho một loại gói.
type TrustedKey struct {
	// ID: mã khoá, để khớp với mã ghi cạnh chữ ký số trong gói.
	ID KeyID
	// Public: khoá dùng để kiểm chữ ký số.
	Public *ecdsa.PublicKey
	// File: đường dẫn tương đối trong thư mục khoá, ví dụ "agent/ab12.pem", để
	// người vận hành biết khoá đến từ tệp nào.
	File string
}

// IgnoredKeyFile là một tệp trong thư mục khoá mà dịch vụ không tin.
type IgnoredKeyFile struct {
	// File: đường dẫn tương đối trong thư mục khoá; là tên thư mục con khi cả
	// thư mục đó không đọc được.
	File string
	// Reason: lý do, hiện nguyên trong log và trên trang Gói cập nhật.
	Reason string
}

// TrustedKeys là kết quả đọc thư mục khoá. Không đổi sau khi đọc, nên nhiều
// goroutine dùng chung được.
type TrustedKeys struct {
	// byKind: khoá được tin, tách theo loại gói. Khoá của loại này không mở được
	// gói của loại khác (ADR 0018), nên không có danh sách chung.
	byKind map[Kind][]TrustedKey
	// ignored: tệp bị bỏ qua, xếp theo File.
	ignored []IgnoredKeyFile
}

// For trả các khoá đang tin của một loại gói, xếp theo tên tệp; rỗng khi loại
// đó chưa có khoá. Slice trả về là bản sao, sửa nó không đổi danh sách tin cậy.
//
// kind: loại gói cần hỏi.
func (k TrustedKeys) For(kind Kind) []TrustedKey {
	return slices.Clone(k.byKind[kind])
}

// Find tìm khoá đang tin theo loại gói và mã khoá.
//
// kind: loại gói đang kiểm. id: mã khoá đọc từ phần đầu của gói, là dữ liệu
// chưa kiểm.
//
// Trả khoá công khai và true; false khi mã này không được tin cho loại đó.
func (k TrustedKeys) Find(kind Kind, id KeyID) (*ecdsa.PublicKey, bool) {
	for _, key := range k.byKind[kind] {
		if key.ID == id {
			return key.Public, true
		}
	}
	return nil, false
}

// Ignored trả các tệp bị bỏ qua, xếp theo File. Slice trả về là bản sao.
func (k TrustedKeys) Ignored() []IgnoredKeyFile {
	return slices.Clone(k.ignored)
}

const (
	// maxKeyFilesPerKind: số tệp *.pem tối đa được xét trong một thư mục con
	// (06.20 mục 5). Tệp dư bị bỏ qua và được nêu tên.
	maxKeyFilesPerKind = 10
	// maxKeyFileBytes: tệp khoá công khai P-256 dài chưa tới 200 byte; chặn ở
	// đây để một tệp đặt nhầm không bị đọc hết vào bộ nhớ.
	maxKeyFileBytes = 16 << 10
)

// LoadTrustedKeys đọc thư mục khoá công khai, gọi một lần lúc Update Service
// khởi động và mỗi lần "edr-package verify" chạy.
//
// dir: thư mục gốc có ba thư mục con agent, content, rules; lấy từ
// EDR_UPDATE_SERVICE_TRUSTED_KEYS_DIR hoặc tham số --keys.
//
// Trả danh sách khoá tin cậy cùng các tệp bị bỏ qua. Lỗi chỉ khi không đọc được
// thư mục gốc. Tệp hỏng hay thư mục con thiếu không là lỗi (06.20 mục 5): lúc
// thay một khoá bị lộ, khoá mới đặt sai mà dịch vụ không chạy thì việc gỡ khoá
// cũ chưa có tác dụng.
func LoadTrustedKeys(dir string) (TrustedKeys, error) {
	// ReadDir gốc chỉ để biết thư mục có tồn tại và đọc được; danh sách con bỏ
	// đi vì chỉ ba tên cố định được xét.
	if _, err := os.ReadDir(dir); err != nil {
		return TrustedKeys{}, fmt.Errorf("đọc thư mục khoá công khai: %w", err)
	}
	keys := TrustedKeys{byKind: make(map[Kind][]TrustedKey)}
	// kindsByID: mỗi mã khoá xuất hiện ở những loại nào, để loại khoá đặt ở
	// hai loại sau khi đã đọc hết.
	kindsByID := make(map[KeyID][]Kind)
	for _, kind := range Kinds() {
		keys.loadKind(dir, kind)
		for _, key := range keys.byKind[kind] {
			kindsByID[key.ID] = append(kindsByID[key.ID], kind)
		}
	}
	for _, kind := range Kinds() {
		// DeleteFunc xoá tại chỗ mọi khoá đang nằm ở hơn một loại: tin nó thì
		// khoá gói luật ký được gói Agent.
		keys.byKind[kind] = slices.DeleteFunc(keys.byKind[kind], func(key TrustedKey) bool {
			if len(kindsByID[key.ID]) < 2 {
				return false
			}
			keys.ignore(key.File, fmt.Sprintf("khoá %s nằm ở hơn một loại gói nên không được tin ở loại nào", key.ID))
			return true
		})
	}
	// Xếp lại vì các tệp được thêm vào theo thứ tự phát hiện, không theo tên.
	slices.SortFunc(keys.ignored, func(a, b IgnoredKeyFile) int { return strings.Compare(a.File, b.File) })
	return keys, nil
}

// loadKind đọc thư mục con của một loại gói, thêm khoá đọc được vào byKind và
// tệp không tin được vào ignored.
//
// dir: thư mục khoá gốc, đã đọc được. kind: loại gói, cũng là tên thư mục con.
func (k *TrustedKeys) loadKind(dir string, kind Kind) {
	entries, err := os.ReadDir(filepath.Join(dir, string(kind)))
	if errors.Is(err, fs.ErrNotExist) {
		// Không có thư mục con: loại này chưa có khoá, trang tự nói điều đó.
		return
	}
	if err != nil {
		k.ignore(string(kind), "không đọc được thư mục: "+err.Error())
		return
	}
	// seen đếm tệp *.pem để áp trần; ReadDir đã xếp theo tên nên tệp nào bị bỏ
	// không đổi giữa các lần chạy.
	seen := 0
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".pem") {
			continue
		}
		// path.Join luôn dùng "/", để chữ trên trang không đổi theo hệ điều hành.
		file := path.Join(string(kind), entry.Name())
		seen++
		if seen > maxKeyFilesPerKind {
			k.ignore(file, fmt.Sprintf("thư mục có quá %d khoá", maxKeyFilesPerKind))
			continue
		}
		pub, id, err := readPublicKeyFile(filepath.Join(dir, string(kind), entry.Name()))
		if err != nil {
			k.ignore(file, err.Error())
			continue
		}
		// Cùng một khoá đặt hai lần trong một loại thì tin một lần là đủ.
		if _, ok := k.Find(kind, id); ok {
			continue
		}
		k.byKind[kind] = append(k.byKind[kind], TrustedKey{ID: id, Public: pub, File: file})
	}
}

// ignore ghi một tệp bị bỏ qua cùng lý do.
func (k *TrustedKeys) ignore(file, reason string) {
	k.ignored = append(k.ignored, IgnoredKeyFile{File: file, Reason: reason})
}

// readPublicKeyFile đọc một tệp khoá và tính mã khoá.
//
// name: đường dẫn đầy đủ của tệp, ghép từ thư mục khoá trong cấu hình và tên
// lấy từ ReadDir.
//
// Trả khoá và mã khoá; lỗi khi đó không phải tệp thường, không đọc được, quá
// lớn hoặc nội dung không qua ParsePublicKeyPEM.
func readPublicKeyFile(name string) (*ecdsa.PublicKey, KeyID, error) {
	// Stat đi theo liên kết mềm (khoá gắn vào container thường là liên kết) và
	// loại FIFO trước khi mở: mở một FIFO không ai ghi sẽ treo lúc khởi động.
	info, err := os.Stat(name)
	if err != nil {
		return nil, KeyID{}, fmt.Errorf("không đọc được tệp: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, KeyID{}, errors.New("không phải tệp thường")
	}
	f, err := os.Open(name) // #nosec G304 -- thư mục khoá do người vận hành cấu hình, không nhận từ yêu cầu nào
	if err != nil {
		return nil, KeyID{}, fmt.Errorf("không đọc được tệp: %w", err)
	}
	// Tệp chỉ đọc: lỗi lúc đóng không làm sai dữ liệu đã đọc.
	defer func() { _ = f.Close() }()
	// Đọc thêm một byte so với trần để phân biệt "vừa đúng trần" với "quá trần".
	data, err := io.ReadAll(io.LimitReader(f, maxKeyFileBytes+1))
	if err != nil {
		return nil, KeyID{}, fmt.Errorf("không đọc được tệp: %w", err)
	}
	if len(data) > maxKeyFileBytes {
		return nil, KeyID{}, fmt.Errorf("tệp dài hơn %d byte, không phải khoá công khai", maxKeyFileBytes)
	}
	pub, err := ParsePublicKeyPEM(data)
	if err != nil {
		return nil, KeyID{}, err
	}
	id, err := KeyIDOf(pub)
	if err != nil {
		return nil, KeyID{}, err
	}
	return pub, id, nil
}
