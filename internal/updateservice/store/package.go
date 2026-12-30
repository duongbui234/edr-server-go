package store

// Thao tác trên thư mục của từng gói (06.20 mục 3 và 6.2): nhận dần vào .staging, kiểm mã
// băm, rồi đổi chỗ sang nơi Agent tải được. Gói này không biết gì về database: thứ tự đổi
// chỗ và ghi dòng, cùng khoá kho, là việc của bên gọi.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sys/unix"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Ba thư mục riêng của Update Service. Tên bắt đầu bằng dấu chấm nên không trùng loại gói
// nào và không khớp tuyến nào của Agent Gateway.
const (
	stagingRoot = ".staging" // Gói đang nhận dở, mỗi lượt tải lên một thư mục.
	lockedRoot  = ".locked"  // Gói mà khoá ký đã gỡ, và thư mục lạ chiếm chỗ đích.
	trashRoot   = ".trash"   // Chờ xoá hẳn.
)

// Quyền của tệp và thư mục trong kho. Phần đang nhận chỉ Update Service đọc được; gói đã
// kiểm thì mọi user trên máy đọc được, vì Agent Gateway chạy bằng user khác.
const (
	privateDirMode  = 0o700
	privateFileMode = 0o600
	publicDirMode   = 0o755
	publicFileMode  = 0o644
)

// manifestDraft là tên tạm của package.manifest trong lúc ghi bản mới. Bắt đầu bằng dấu
// chấm nên không trùng tệp nào của gói và Agent không tải được.
const manifestDraft = "." + packagecontract.ManifestFileName + ".new"

// Dir là thư mục của một gói, đường dẫn tính từ gốc kho. Dựng bằng PackageDir, Staging,
// Locked hoặc Trash.
type Dir string

// PackageDir là chỗ Agent tải gói: <loại>/<phiên bản>, riêng gói luật là
// rules/<tên>/<phiên bản> và Agent Gateway không phục vụ. Đường dẫn lấy từ
// packagecontract.StoreDir, cùng hàm mà Agent Gateway dùng để đọc.
//
// Các tham số lấy từ manifest đã kiểm chữ ký số, hoặc từ dòng database do manifest đó sinh
// ra, nên chỉ có chữ, số, chấm và gạch ngang.
func PackageDir(kind packagecontract.Kind, name, version string) Dir {
	return Dir(packagecontract.StoreDir(kind, name, version))
}

// Staging là chỗ nhận dần của lượt tải lên upload.
func Staging(upload uuid.UUID) Dir { return Dir(path.Join(stagingRoot, upload.String())) }

// Locked là chỗ cất gói id khi không khoá nào đang tin đã ký nó. id là package_id, hoặc một
// UUID ngẫu nhiên cho thư mục không thuộc gói nào.
func Locked(id uuid.UUID) Dir { return Dir(path.Join(lockedRoot, id.String())) }

// Trash là chỗ chờ xoá hẳn. id là package_id của gói cũ (để tìm lại được khi dịch vụ chết
// giữa chừng), hoặc một UUID ngẫu nhiên.
func Trash(id uuid.UUID) Dir { return Dir(path.Join(trashRoot, id.String())) }

// Error là lỗi đọc ghi của kho: đĩa đầy, sector hỏng, volume bị gỡ. Bên gọi tách nó khỏi
// lỗi PostgreSQL và khỏi packagecontract.RejectError bằng errors.AsType, vì lỗi đĩa thì
// đáng thử lại còn gói sai thì không.
type Error struct {
	Op   string // Việc đang làm, để ghi log.
	File string // Tên tệp trong gói khi chỉ một tệp lỗi; rỗng khi lỗi ở cả thư mục.
	Err  error  // Lỗi của hệ điều hành.
}

// Error trả việc đang làm, tệp và lỗi gốc.
func (e *Error) Error() string {
	if e.File == "" {
		return e.Op + ": " + e.Err.Error()
	}
	return fmt.Sprintf("%s %q: %v", e.Op, e.File, e.Err)
}

// Unwrap cho errors.Is nhận ra fs.ErrNotExist hay ENOSPC ở lỗi gốc.
func (e *Error) Unwrap() error { return e.Err }

// IsFull cho biết err là do đĩa hết chỗ hoặc hết hạn mức (quota), tức là dọn đĩa xong thì
// làm lại được.
func IsFull(err error) bool { return errors.Is(err, unix.ENOSPC) || errors.Is(err, unix.EDQUOT) }

// Create dựng chỗ nhận cho một lượt tải lên, ngay sau khi phần đầu của gói đã kiểm đúng:
// package.manifest và mọi tệp của gói, còn rỗng.
//
// Tham số:
//   - dir:    Staging của lượt. Có sẵn từ lần gửi trước bị đứt thì bị thay hẳn.
//   - header: các byte của phần đầu, ghi ra package.manifest.
//   - files:  danh sách tệp trong manifest.
//
// Trả *Error khi không ghi được; lúc đó thư mục có thể còn dở, và lần Create sau thay nó.
func (s *Store) Create(dir Dir, header []byte, files []packagecontract.File) error {
	if err := s.root.RemoveAll(string(dir)); err != nil {
		return &Error{Op: "dọn chỗ nhận gói", Err: err}
	}
	if err := s.root.MkdirAll(string(dir), privateDirMode); err != nil {
		return &Error{Op: "tạo chỗ nhận gói", Err: err}
	}
	if err := s.root.WriteFile(dir.file(packagecontract.ManifestFileName), header, privateFileMode); err != nil {
		return &Error{Op: "ghi", File: packagecontract.ManifestFileName, Err: err}
	}
	for _, file := range files {
		if err := s.root.WriteFile(dir.file(file.Name), nil, privateFileMode); err != nil {
			return &Error{Op: "tạo", File: file.Name, Err: err}
		}
	}
	return nil
}

// Write ghi một phần của lượt tải lên vào đúng các tệp. Nội dung gói là các tệp nối liền
// nhau, nên một phần có thể chạm vào nhiều tệp.
//
// Tham số:
//   - dir:    Staging của lượt, đã có từ Create.
//   - files:  danh sách tệp trong manifest, đúng thứ tự.
//   - offset: vị trí của byte đầu trong phần nội dung, không tính phần đầu của gói.
//   - data:   các byte của phần này.
//
// Ghi theo vị trí tuyệt đối nên gửi lại cùng một phần chỉ ghi đè đúng các byte cũ. Trả
// *Error khi đĩa lỗi; errors.Is(err, fs.ErrNotExist) nghĩa là chỗ nhận đã mất, ví dụ mất
// volume.
func (s *Store) Write(dir Dir, files []packagecontract.File, offset int64, data []byte) error {
	start := int64(0) // Vị trí của tệp đang xét trong phần nội dung.
	for _, file := range files {
		end := start + file.Size
		if len(data) > 0 && offset < end {
			n := min(int64(len(data)), end-offset)
			if err := s.writeAt(dir, file.Name, offset-start, data[:n]); err != nil {
				return &Error{Op: "ghi", File: file.Name, Err: err}
			}
			data, offset = data[n:], offset+n
		}
		start = end
	}
	if len(data) > 0 { // Cỡ gói đã so ở phần đầu tiên, nên chỉ tới đây khi bên gọi tính sai.
		return &Error{Op: "ghi phần thừa ở cuối gói", Err: fs.ErrInvalid}
	}
	return nil
}

// writeAt ghi data vào vị trí offset của một tệp đã có. Trả lỗi của hệ điều hành.
func (s *Store) writeAt(dir Dir, name string, offset int64, data []byte) error {
	file, err := s.root.OpenFile(dir.file(name), os.O_WRONLY, 0) // Không O_CREATE: thiếu tệp là mất chỗ nhận.
	if err != nil {
		return err
	}
	_, err = file.WriteAt(data, offset)
	return errors.Join(err, file.Close())
}

// Header đọc package.manifest của một thư mục gói.
//
// Trả phần đầu, chưa kiểm chữ ký số. Lỗi là *Error khi không đọc được
// (errors.Is(err, fs.ErrNotExist) khi thiếu thư mục hay tệp), hoặc
// *packagecontract.RejectError khi tệp hỏng.
func (s *Store) Header(dir Dir) (packagecontract.Header, error) {
	const name = packagecontract.ManifestFileName
	file, err := s.root.Open(dir.file(name))
	if err != nil {
		return packagecontract.Header{}, &Error{Op: "mở", File: name, Err: err}
	}
	defer func() { _ = file.Close() }() // Chỉ đọc.
	// Đọc thêm một byte so với trần để tệp quá dài bị ParseHeader từ chối thay vì bị cắt.
	data, err := io.ReadAll(io.LimitReader(file, int64(packagecontract.MaxHeaderBytes)+1))
	if err != nil {
		return packagecontract.Header{}, &Error{Op: "đọc", File: name, Err: err}
	}
	return packagecontract.ParseHeader(data)
}

// Check đọc lại từng tệp từ đĩa và so cỡ cùng mã băm với manifest.
//
// Tham số:
//   - ctx:   huỷ khi dịch vụ dừng; băm 1 GiB mất tới vài giây nên phải dừng được giữa chừng.
//   - dir:   thư mục cần kiểm: Staging của lượt, hoặc gói đang ở trong kho.
//   - files: danh sách tệp trong manifest đã kiểm chữ ký số.
//
// Trả nil khi mọi tệp đúng; *packagecontract.RejectError có Detail là tên tệp khi nội dung
// sai; *Error có File khi không đọc được một tệp; lỗi của ctx khi bị huỷ.
func (s *Store) Check(ctx context.Context, dir Dir, files []packagecontract.File) error {
	for _, want := range files {
		if err := s.checkFile(ctx, dir, want); err != nil {
			return err
		}
	}
	return nil
}

// checkFile là Check cho một tệp.
func (s *Store) checkFile(ctx context.Context, dir Dir, want packagecontract.File) error {
	return s.readFile(ctx, dir, want, io.Discard)
}

// readFile đọc tệp want trong dir, vừa kiểm cỡ và mã băm vừa chép các byte đã đọc vào to. Nội dung ở to chỉ dùng được
// khi hàm trả nil. Lỗi như Check.
func (s *Store) readFile(ctx context.Context, dir Dir, want packagecontract.File, to io.Writer) error {
	file, err := s.root.Open(dir.file(want.Name))
	if err != nil {
		return &Error{Op: "mở", File: want.Name, Err: err}
	}
	defer func() { _ = file.Close() }() // Chỉ đọc.
	err = want.CheckContent(io.TeeReader(contextReader{ctx: ctx, r: file}, to))
	if err == nil {
		return nil
	}
	if _, rejected := errors.AsType[*packagecontract.RejectError](err); rejected {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err() // Dịch vụ đang dừng, không phải đĩa hỏng.
	}
	return &Error{Op: "đọc", File: want.Name, Err: err}
}

// Read đọc trọn một tệp nhỏ của gói và kiểm chính các byte đã đọc, để nội dung đem dùng đúng là nội dung vừa băm.
//
// Tham số:
//   - ctx:  huỷ khi dịch vụ dừng.
//   - dir:  thư mục của gói.
//   - want: tệp cần đọc, lấy từ manifest đã kiểm. Cả tệp nằm trong bộ nhớ, nên chỉ dùng cho rules.json (tối đa 20 MiB).
//
// Trả các byte của tệp. Lỗi như Check.
func (s *Store) Read(ctx context.Context, dir Dir, want packagecontract.File) ([]byte, error) {
	content := bytes.NewBuffer(make([]byte, 0, want.Size)) // Manifest đã chặn cỡ, nên không ai bắt cấp phát quá trần.
	if err := s.readFile(ctx, dir, want, content); err != nil {
		return nil, err
	}
	return content.Bytes(), nil
}

// contextReader dừng việc đọc một tệp dài khi ctx bị huỷ.
type contextReader struct {
	ctx context.Context // Chỉ sống trong một lần gọi readFile.
	r   io.Reader       // Tệp đang băm.
}

// Read trả lỗi của ctx nếu đã huỷ, không thì đọc tiếp.
func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// Seal hoàn tất một thư mục đã kiểm đúng, trước khi đổi chỗ: giờ sửa bằng giờ phát hành,
// quyền cho Agent Gateway đọc, và đẩy mọi thứ xuống đĩa.
//
// Tham số:
//   - releasedAt: giờ phát hành trong manifest. Last-Modified lấy từ giờ sửa, nên Agent
//     đang tải dở vẫn tải tiếp được sau khi gói được nhập lại.
//
// Thư mục do người vận hành chép vào có thể thuộc user khác, và khi đó không đổi được quyền
// hay giờ sửa. Như vậy vẫn được khi mọi user đều đọc được nó.
//
// Trả *Error khi một bước không làm được.
func (s *Store) Seal(dir Dir, files []packagecontract.File, releasedAt time.Time) error {
	for _, file := range files {
		if err := s.sealFile(dir.file(file.Name), releasedAt); err != nil {
			return &Error{Op: "hoàn tất", File: file.Name, Err: err}
		}
	}
	if err := s.sealFile(dir.file(packagecontract.ManifestFileName), releasedAt); err != nil {
		return &Error{Op: "hoàn tất", File: packagecontract.ManifestFileName, Err: err}
	}
	if err := s.owned(string(dir), publicDirMode, s.root.Chmod(string(dir), publicDirMode)); err != nil {
		return &Error{Op: "đặt quyền thư mục gói", Err: err}
	}
	if err := s.sync(string(dir)); err != nil {
		return &Error{Op: "ghi thư mục gói xuống đĩa", Err: err}
	}
	return nil
}

// sealFile đặt quyền và giờ sửa của một tệp rồi fsync. fsync đứng cuối để quyền và giờ sửa
// cũng nằm trên đĩa.
func (s *Store) sealFile(name string, releasedAt time.Time) error {
	if err := s.owned(name, publicFileMode, s.root.Chmod(name, publicFileMode)); err != nil {
		return err
	}
	if err := s.owned(name, publicFileMode, s.root.Chtimes(name, releasedAt, releasedAt)); err != nil {
		return err
	}
	return s.sync(name)
}

// owned bỏ qua err khi nó chỉ nói name thuộc user khác mà mọi user vẫn đọc được name.
//
// want là quyền phải có; chỉ phần dành cho user khác được xét, vì Agent Gateway chạy bằng
// user khác. Trả nil hoặc đúng err.
func (s *Store) owned(name string, want fs.FileMode, err error) error {
	if !errors.Is(err, fs.ErrPermission) {
		return err
	}
	const others = 0o007 // Ba bit quyền của user khác.
	if info, statErr := s.root.Stat(name); statErr != nil || info.Mode()&want&others != want&others {
		return err
	}
	return nil
}

// ReplaceManifest thay package.manifest của một thư mục gói, khi gói được thêm chữ ký số.
// Ghi bản mới ra tệp tạm, fsync, rồi rename đè lên: Agent đang đọc tệp cũ vẫn đọc hết tệp
// cũ, và không lúc nào có một tệp ghi dở.
//
// header là các byte của phần đầu mới, cùng manifest với bản cũ. Trả *Error khi không ghi
// được; lúc đó bản cũ còn nguyên.
func (s *Store) ReplaceManifest(dir Dir, header []byte, releasedAt time.Time) error {
	const name = packagecontract.ManifestFileName
	draft := dir.file(manifestDraft)
	err := s.root.WriteFile(draft, header, privateFileMode)
	if err == nil {
		err = s.sealFile(draft, releasedAt)
	}
	if err == nil {
		err = s.root.Rename(draft, dir.file(name))
	}
	if err == nil {
		err = s.sync(string(dir))
	}
	if err != nil {
		return &Error{Op: "thay", File: name, Err: err}
	}
	return nil
}

// Exists cho biết dir có trong kho không. Trả *Error khi không hỏi được hệ tệp.
func (s *Store) Exists(dir Dir) (bool, error) {
	switch _, err := s.root.Lstat(string(dir)); {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, &Error{Op: "tìm thư mục gói", Err: err}
	}
}

// Move đổi chỗ cả thư mục gói bằng một lần rename, rồi fsync hai thư mục cha. Rename là
// nguyên tử trên cùng một volume, nên Agent chỉ thấy gói đủ tệp hoặc không thấy gì.
//
// from phải có và to phải trống: không bao giờ rename lên một thư mục đang có (06.20 mục
// 7.1). Trả *Error khi không đổi được; errors.Is(err, fs.ErrExist) khi to đang có gì đó.
func (s *Store) Move(from, to Dir) error {
	if err := s.prepareParent(to); err != nil {
		return err
	}
	// rename lên một thư mục rỗng vẫn được Linux cho, nên phải tự kiểm trước. Chỉ một
	// goroutine đổi chỗ thư mục, dưới khoá kho, nên không ai chen vào giữa hai bước.
	switch taken, err := s.Exists(to); {
	case err != nil:
		return err
	case taken:
		return &Error{Op: "đổi chỗ gói sang " + string(to), Err: fs.ErrExist}
	}
	if err := s.root.Rename(string(from), string(to)); err != nil {
		return &Error{Op: "đổi chỗ gói sang " + string(to), Err: err}
	}
	// Chỗ mới trước: mất điện giữa hai lần fsync thì thư mục có ở cả hai chỗ chứ không mất.
	for _, parent := range []string{path.Dir(string(to)), path.Dir(string(from))} {
		if err := s.sync(parent); err != nil {
			return &Error{Op: "ghi thư mục " + parent + " xuống đĩa", Err: err}
		}
	}
	return nil
}

// Evict dời thư mục from khỏi chỗ mà gói khác cần, hoặc khỏi chỗ Agent tải được. Như Move,
// nhưng thư mục do người vận hành chép vào cũng dời được, kể cả khi dịch vụ không đọc được
// nó: nếu không, một thư mục như vậy chặn mãi việc nhập gói cùng phiên bản.
//
// Linux đòi quyền ghi trên chính thư mục khi nó sang thư mục cha khác, vì phải sửa mục "..".
// Thư mục của mình thì đặt lại quyền rồi dời. Thư mục của user khác thì chỉ đổi tên tại chỗ
// được, thành một tên bắt đầu bằng dấu chấm mà Agent Gateway không phục vụ.
//
// Trả chỗ thật sự của thư mục sau khi dời; *Error khi không cách nào dời được.
func (s *Store) Evict(from, to Dir) (Dir, error) {
	err := s.Move(from, to)
	if !errors.Is(err, fs.ErrPermission) {
		return to, err
	}
	if s.root.Chmod(string(from), privateDirMode) == nil {
		if err = s.Move(from, to); !errors.Is(err, fs.ErrPermission) {
			return to, err
		}
	}
	hidden := Dir(path.Join(path.Dir(string(from)), "."+uuid.NewString()))
	return hidden, s.Move(from, hidden)
}

// MoveFile dời một tệp hỏng ra khỏi gói, vào thư mục to. Đổi tên không đọc nội dung nên tệp
// nằm trên sector hỏng cũng dời được. Tệp đã mất sẵn thì không có gì để dời và không lỗi.
// Trả *Error khi không dời được.
func (s *Store) MoveFile(from Dir, name string, to Dir) error {
	if err := s.root.MkdirAll(string(to), privateDirMode); err != nil {
		return &Error{Op: "tạo chỗ cất tệp hỏng", Err: err}
	}
	err := s.root.Rename(from.file(name), to.file(name))
	if errors.Is(err, fs.ErrNotExist) {
		if _, still := s.root.Lstat(from.file(name)); still != nil {
			return nil
		}
		// Tệp còn đó, vậy chỗ cất vừa bị lượt dọn .trash xoá mất. Báo lỗi để bên gọi không tưởng đã dời xong.
	}
	if err == nil {
		err = s.sync(string(from))
	}
	if err != nil {
		return &Error{Op: "dời", File: name, Err: err}
	}
	return nil
}

// Remove xoá hẳn một thư mục. Không có thì coi như xong. Trả *Error khi không xoá được.
func (s *Store) Remove(dir Dir) error {
	if err := s.root.RemoveAll(string(dir)); err != nil {
		return &Error{Op: "xoá " + string(dir), Err: err}
	}
	return nil
}

// prepareParent tạo các thư mục cha của dir khi chưa có và ghi chúng xuống đĩa. Thư mục
// riêng (tên bắt đầu bằng dấu chấm) chỉ Update Service vào được. Trả *Error khi không tạo
// được.
func (s *Store) prepareParent(dir Dir) error {
	parent := path.Dir(string(dir))
	mode := fs.FileMode(publicDirMode)
	if parent[0] == '.' {
		mode = privateDirMode
	}
	if err := s.root.MkdirAll(parent, mode); err != nil {
		return &Error{Op: "tạo thư mục " + parent, Err: err}
	}
	// Thư mục cha của parent giữ tên của nó. rules/<tên> có hai cấp nên đi tới gốc.
	for up := path.Dir(parent); ; up = path.Dir(up) {
		if err := s.sync(up); err != nil {
			return &Error{Op: "ghi thư mục " + up + " xuống đĩa", Err: err}
		}
		if up == "." {
			return nil
		}
	}
}

// sync đẩy một tệp hoặc thư mục xuống đĩa. Với thư mục, đó là danh sách tên bên trong: không
// có bước này thì mất điện có thể làm rename vừa xong biến mất.
func (s *Store) sync(name string) error {
	file, err := s.root.Open(name)
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}

// file là đường dẫn của một tệp trong thư mục gói.
func (d Dir) file(name string) string { return path.Join(string(d), name) }
