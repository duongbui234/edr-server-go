package agentsim

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Tệp này giữ khuôn trên đĩa của bộ nhận diện (06.20 mục 24.1). Mọi thứ nằm trong một thư mục cạnh tệp trạng thái, ngoài hai
// ngăn chương trình, nên nâng cấp Agent không làm mất bộ nhận diện:
//
//	agent.db-content/
//	  ledger                    sổ (contentLedger)
//	  server                    CA gốc của lần đăng ký gần nhất, do lệnh đăng ký ghi (contentEnrollment)
//	  reserve                   tệp chừa chỗ, xoá đi để ghi được sổ khi đĩa đầy
//	  <phiên bản>-<mã nội dung>/ một gói: R, P, hoặc bản đang dựng

const (
	contentDirSuffix = "-content" // Nối vào đường dẫn tệp trạng thái, nên mỗi Máy giả lập có một thư mục riêng.
	ledgerFile       = "ledger"   // Sổ.
	serverFile       = "server"   // contentEnrollment.
	reserveFile      = "reserve"  // Tệp chừa chỗ.
	// reserveBytes: cỡ tệp chừa chỗ. Sổ đầy nhất (32 gói từng làm Máy chết, 16 lệnh rút) chưa tới 10 KB.
	reserveBytes = 64 << 10
)

// errContentMissing: gói không còn trọn trên đĩa: thiếu tệp, hoặc một tệp sai mã băm.
var errContentMissing = errors.New("bộ nhận diện trên đĩa không còn trọn")

// contentDisk đọc và ghi thư mục bộ nhận diện của một Máy. Mọi đường dẫn mở qua os.Root nên không thoát ra ngoài thư mục.
type contentDisk struct {
	dir  string // Đường dẫn thư mục, để giao cho bên tải gói và bên đo chỗ trống.
	root *os.Root
	// saved: byte của sổ đang nằm trên đĩa, để lần xét không đổi gì thì không ghi lại.
	saved []byte
	// writeFile ghi trọn một tệp và đưa xuống đĩa; bài thử thay để đóng vai đĩa đầy.
	writeFile func(name string, data []byte) error
	// linkUnchanged: tệp không đổi được hard link thay vì chép. Chỉ bài tải "content" đặt, vì 100 Máy giả chung một đĩa và
	// mỗi Máy giữ hai bản 300 MB là 60 GB. Agent thật phải chép (06.20 mục 24.3 bước 3): hỏng một tệp không được hỏng cả hai.
	linkUnchanged bool
}

// openContentDisk mở thư mục bộ nhận diện cạnh stateFile, tạo nếu chưa có. Phía gọi gọi close. Trả lỗi của đĩa.
func openContentDisk(stateFile string) (*contentDisk, error) {
	// 0o700: gói chưa kiểm xong và sổ chỉ tiến trình Agent được đụng tới, như tệp trạng thái.
	if err := os.MkdirAll(stateFile+contentDirSuffix, 0o700); err != nil {
		return nil, fmt.Errorf("tạo thư mục bộ nhận diện: %w", err)
	}
	return viewContentDisk(stateFile)
}

// viewContentDisk mở thư mục bộ nhận diện cạnh stateFile mà không tạo gì. Phía gọi gọi close. Trả lỗi bọc fs.ErrNotExist khi Máy
// chưa có thư mục đó, hoặc lỗi của đĩa.
func viewContentDisk(stateFile string) (*contentDisk, error) {
	dir := stateFile + contentDirSuffix
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("mở thư mục bộ nhận diện: %w", err)
	}
	d := &contentDisk{dir: dir, root: root}
	d.writeFile = d.flush
	return d, nil
}

// close đóng tay cầm thư mục. Không còn gì chờ ghi: mọi tệp đã đóng và báo lỗi riêng.
func (d *contentDisk) close() { _ = d.root.Close() }

// load đọc sổ. Trả sổ rỗng khi chưa có tệp; lỗi khi không đọc được, sai khuôn, hoặc nội dung policy trong đó sai.
func (d *contentDisk) load() (contentLedger, error) {
	data, err := d.root.ReadFile(ledgerFile)
	if errors.Is(err, fs.ErrNotExist) {
		return contentLedger{}, nil
	}
	if err != nil {
		return contentLedger{}, fmt.Errorf("đọc sổ bộ nhận diện: %w", err)
	}
	var ledger contentLedger
	if err := json.Unmarshal(data, &ledger); err != nil {
		return contentLedger{}, fmt.Errorf("sổ bộ nhận diện sai khuôn: %w", err)
	}
	if _, err := parseContentTarget(ledger.Content); err != nil {
		return contentLedger{}, fmt.Errorf("sổ bộ nhận diện sai khuôn: %w", err)
	}
	d.saved = data
	return ledger, nil
}

// save thay sổ trong một bước: mất điện lúc nào cũng còn trọn bản cũ hoặc trọn bản mới. Sổ không đổi thì không ghi.
//
// Đĩa hết chỗ thì xoá tệp chừa chỗ rồi ghi lại: không ghi được sổ thì Máy không rời được bản xấu. Trả lỗi của đĩa; khi đó sổ
// cũ còn nguyên.
func (d *contentDisk) save(ledger contentLedger) error {
	data, err := json.Marshal(ledger)
	if err != nil {
		return fmt.Errorf("mã hoá sổ bộ nhận diện: %w", err)
	}
	if bytes.Equal(data, d.saved) {
		return nil
	}
	err = d.replace(ledgerFile, data)
	if noSpace(err) {
		if removeErr := d.root.Remove(reserveFile); removeErr == nil {
			err = d.replace(ledgerFile, data)
		}
	}
	if err != nil {
		return fmt.Errorf("ghi sổ bộ nhận diện: %w", err)
	}
	d.saved = data
	return nil
}

// replace ghi data vào tệp tạm, đưa xuống đĩa rồi đổi tên thành name. Hỏng thì xoá tệp tạm: nó đang chiếm đúng chỗ mà lần sau
// cần. Trả lỗi của đĩa.
func (d *contentDisk) replace(name string, data []byte) error {
	partial := PartialFile(name)
	err := d.writeFile(partial, data)
	if err == nil {
		err = d.root.Rename(partial, name)
	}
	if err != nil {
		_ = d.root.Remove(partial) // Đã có lỗi ghi để trả.
		return err
	}
	return d.syncDir(".")
}

// flush là writeFile thật: ghi trọn data vào name và đưa xuống đĩa trước khi trả về. Thiếu Sync thì mất điện có thể để lại một
// tệp mang tên thật mà rỗng. Trả lỗi của đĩa.
func (d *contentDisk) flush(name string, data []byte) error {
	f, err := d.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Sync(), f.Close())
}

// syncDir đưa các lần tạo và đổi tên trong thư mục name xuống đĩa. Trả lỗi của đĩa.
func (d *contentDisk) syncDir(name string) error {
	dir, err := d.root.Open(name)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

// contentEnrollment nói server nào đã cấp danh tính AgentID. Nằm ở tệp riêng, không ở trong sổ: lệnh đăng ký lại chạy ở một tiến trình
// khác trong lúc lệnh session còn giữ sổ, và hai bên cùng ghi một tệp thì bên sau xoá mất phần của bên trước.
type contentEnrollment struct {
	AgentID string `json:"agent_id"`
	CA      []byte `json:"ca"` // SHA-256 của chứng chỉ CA gốc.
}

// recordContentServer ghi server vừa cấp danh tính agentID, trước khi danh tính đó được lưu: chết ở giữa thì tệp này nói về một
// danh tính không ai dùng, và serverOf bỏ qua nó.
//
// Tham số:
//   - stateFile: tệp trạng thái của Máy.
//   - chain:     EnrollResponse.ca_chain_der; chứng chỉ cuối là CA gốc. Rỗng thì ghi là không biết.
//
// Trả lỗi của đĩa.
func recordContentServer(stateFile, agentID string, chain [][]byte) error {
	disk, err := openContentDisk(stateFile)
	if err != nil {
		return err
	}
	defer disk.close()
	server := contentEnrollment{AgentID: agentID}
	if len(chain) > 0 {
		sum := sha256.Sum256(chain[len(chain)-1])
		server.CA = sum[:]
	}
	data, err := json.Marshal(server)
	if err != nil {
		return fmt.Errorf("mã hoá server đã đăng ký: %w", err)
	}
	if err := disk.replace(serverFile, data); err != nil {
		return fmt.Errorf("ghi server đã đăng ký: %w", err)
	}
	return nil
}

// serverOf trả SHA-256 của CA gốc đã cấp danh tính agentID; nil khi không biết: bản cũ của máy giả lập đã đăng ký, hoặc tệp hỏng.
func (d *contentDisk) serverOf(agentID string) []byte {
	data, err := d.root.ReadFile(serverFile)
	if err != nil {
		return nil
	}
	var server contentEnrollment
	if err := json.Unmarshal(data, &server); err != nil || server.AgentID != agentID {
		return nil
	}
	return server.CA
}

// noSpace cho biết err là vì đĩa hết chỗ, hoặc hết hạn mức của người dùng.
func noSpace(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}

// keepReserve tạo tệp chừa chỗ khi chưa có. Đĩa chưa có chỗ thì thôi, phút sau gọi lại. Trả lỗi của đĩa.
func (d *contentDisk) keepReserve() error {
	if info, err := d.root.Lstat(reserveFile); err == nil && info.Size() == reserveBytes {
		return nil
	}
	filler := make([]byte, reserveBytes)
	_, _ = rand.Read(filler) // Byte ngẫu nhiên: hệ tệp có nén sẽ không giữ chỗ cho 64 KB số 0. Không bao giờ trả lỗi từ Go 1.24.
	if err := d.replace(reserveFile, filler); err != nil {
		return fmt.Errorf("tạo tệp chừa chỗ: %w", err)
	}
	return nil
}

// setDir trả đường dẫn thư mục của gói ref, để giao cho bên tải.
func (d *contentDisk) setDir(ref contentRef) string { return filepath.Join(d.dir, ref.dir()) }

// open đọc gói ref trên đĩa và băm lại từng tệp. Thư mục chỉ có package.manifest khi mọi tệp đã đủ, vì bên tải ghi tệp đó sau
// cùng.
//
// Trả phần đầu của gói và manifest trong đó; chữ ký số chưa kiểm ở đây. Lỗi bọc errContentMissing khi gói không còn trọn.
func (d *contentDisk) open(ref contentRef) (packagecontract.Header, packagecontract.Manifest, error) {
	fail := func(err error) (packagecontract.Header, packagecontract.Manifest, error) {
		return packagecontract.Header{}, packagecontract.Manifest{}, fmt.Errorf("%w: %w", errContentMissing, err)
	}
	header, manifest, err := d.manifest(ref)
	if err != nil {
		return fail(err)
	}
	for _, file := range manifest.Files {
		if err := d.check(ref, file); err != nil {
			return fail(err)
		}
	}
	return header, manifest, nil
}

// manifest đọc package.manifest của gói ref và so mã nội dung, chưa đụng tới các tệp khác. Trả lỗi khi thiếu, sai khuôn, hay là
// gói khác.
func (d *contentDisk) manifest(ref contentRef) (packagecontract.Header, packagecontract.Manifest, error) {
	data, err := d.root.ReadFile(filepath.Join(ref.dir(), packagecontract.ManifestFileName))
	if err != nil {
		return packagecontract.Header{}, packagecontract.Manifest{}, err
	}
	header, err := packagecontract.ParseHeader(data)
	if err != nil {
		return packagecontract.Header{}, packagecontract.Manifest{}, err
	}
	if id := header.ContentID(); hex.EncodeToString(id[:]) != ref.ID {
		return packagecontract.Header{}, packagecontract.Manifest{}, errors.New("manifest trên đĩa là của gói khác")
	}
	manifest, err := header.UnverifiedManifest() // Mã nội dung đã khớp với gói được giao, nên đây đúng là manifest của nó.
	return header, manifest, err
}

// check so cỡ và mã băm của một tệp trong gói ref với manifest. Trả lỗi khi lệch hoặc không đọc được.
func (d *contentDisk) check(ref contentRef, file packagecontract.File) error {
	f, err := d.root.Open(filepath.Join(ref.dir(), file.Name))
	if err != nil {
		return err
	}
	return errors.Join(file.CheckContent(f), f.Close())
}

// ready cho biết gói ref đã nằm trọn trên đĩa và có chữ ký số mà keys tin: khi đó chỉ phải băm lại, không tải (mục 24.3 bước 2).
func (d *contentDisk) ready(ref contentRef, keys packagecontract.TrustedKeys) bool {
	header, _, err := d.open(ref)
	if err != nil {
		return false
	}
	pkg, err := header.Verify(keys)
	return err == nil && pkg.Manifest.Kind == packagecontract.KindContent
}

// copyUnchanged chép sang thư mục đang dựng của gói into mọi tệp mà một gói trong from đã có đúng nội dung (mục 24.3 bước 3). Phải
// chép, không dùng chung tệp: hỏng một tệp thì không được hỏng cả hai bản. Bên tải băm lại từng tệp nên ở đây chỉ tin manifest.
//
// Tham số:
//   - ctx:      huỷ thì dừng giữa hai tệp.
//   - manifest: của gói into, đã kiểm chữ ký số.
//
// Trả lỗi khi ghi đĩa lỗi. Gói nguồn thiếu tệp thì bỏ qua: tệp đó sẽ được tải.
func (d *contentDisk) copyUnchanged(ctx context.Context, into contentRef, manifest packagecontract.Manifest, from ...contentRef) error {
	held := map[[32]byte]string{} // Mã băm → đường dẫn của một tệp đang có.
	for _, ref := range from {
		_, source, err := d.manifest(ref)
		if err != nil {
			continue // Gói hỏng thì không chép được gì từ nó.
		}
		for _, file := range source.Files {
			held[file.SHA256] = filepath.Join(ref.dir(), file.Name)
		}
	}
	for _, file := range manifest.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := filepath.Join(into.dir(), file.Name)
		if _, err := d.root.Lstat(name); err == nil {
			continue // Lần trước đã chép hoặc đã tải.
		}
		source, ok := held[file.SHA256]
		if !ok {
			continue
		}
		if err := d.copy(source, name); err != nil {
			return fmt.Errorf("chép tệp không đổi: %w", err)
		}
	}
	return nil
}

// copy chép tệp source thành name và đưa xuống đĩa; dở dang thì xoá bản chép. Nguồn không mở được thì thôi, không phải lỗi. Trả
// lỗi khi đọc, ghi hỏng.
func (d *contentDisk) copy(source, name string) error {
	if d.linkUnchanged { // Bài tải: xem chú thích của trường.
		if err := d.root.Link(source, name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil // Nguồn vừa mất: bên tải sẽ tải tệp này.
	}
	in, err := d.root.Open(source)
	if err != nil {
		return nil //nolint:nilerr // Nguồn vừa mất: bên tải sẽ tải tệp này.
	}
	defer func() { _ = in.Close() }() // Chỉ đọc.
	out, err := d.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err := errors.Join(err, out.Sync(), out.Close()); err != nil {
		_ = d.root.Remove(name) // Đã có lỗi chép để trả.
		return err
	}
	return nil
}

// keep xoá mọi gói trên đĩa trừ các gói trong refs. Trả lỗi của đĩa.
func (d *contentDisk) keep(refs ...contentRef) error {
	entries, err := fs.ReadDir(d.root.FS(), ".")
	if err != nil {
		return fmt.Errorf("xem các bộ nhận diện trên đĩa: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || slices.ContainsFunc(refs, func(ref contentRef) bool { return ref.dir() == entry.Name() }) {
			continue
		}
		if err := d.root.RemoveAll(entry.Name()); err != nil {
			return fmt.Errorf("xoá bộ nhận diện cũ: %w", err)
		}
	}
	return nil
}
