// Package packagetool là phần thân của lệnh edr-package, công cụ mà bên phát hành
// dùng để sinh khoá, đóng gói, ký, xem và kiểm gói cập nhật (LLD 06.20 mục 4.5).
//
// Khuôn tệp, luật của manifest và cách kiểm chữ ký số đều lấy từ
// packagecontract, là đúng mã mà Update Service dùng. Gói này chỉ lo phần tệp trên
// đĩa, khoá bí mật và dòng lệnh, nên lỗi của gói lộ ra ở máy của bên phát hành chứ
// không phải lúc nhập vào server.
package packagetool

import (
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// usage là cách dùng in khi lệnh sai.
const usage = `dùng:
  edr-package keygen  --kind LOẠI --out THƯ_MỤC
  edr-package build   --kind LOẠI --version X.Y.Z --min-server X.Y.Z [--released-at GIỜ]
                      [--name TÊN --title TIÊU_ĐỀ] --key KHOÁ [--key KHOÁ]... --out GÓI TỆP...
  edr-package sign    --key KHOÁ GÓI
  edr-package inspect GÓI
  edr-package verify  --keys THƯ_MỤC GÓI
LOẠI: agent, content (bộ nhận diện) hoặc rules (gói luật; chỉ loại này có --name, --title)
GIỜ: RFC 3339, ví dụ 2027-01-11T09:00:00+07:00; bỏ trống thì lấy giờ hiện tại
KHOÁ: tệp khoá bí mật; cờ phải đứng trước tên gói và tên tệp`

// Command chạy một lệnh con:
//
//	keygen   sinh một cặp khoá ký, không ghi đè tệp đã có.
//	build    đóng các tệp thành một gói và ký.
//	sign     thêm một chữ ký số vào gói đã có, khi đổi khoá.
//	inspect  in manifest và mã khoá, KHÔNG kiểm chữ ký số.
//	verify   kiểm gói như server: chữ ký số, luật của manifest, nội dung từng tệp.
//
// Tham số:
//   - args:   os.Args[1:], ví dụ ["verify", "--keys", "keys", "a.edrpkg"].
//   - now:    giờ hiện tại, truyền vào để test điều khiển được. build dùng làm giờ
//     phát hành mặc định; build và verify dùng để từ chối giờ ở tương lai.
//   - stdout: nơi in kết quả, mỗi dòng "khoá=giá trị" để script đọc được.
//   - stderr: nơi in lời nhắc không làm lệnh hỏng.
//
// Trả lỗi khi lệnh hay cờ sai, tệp không đọc ghi được, hoặc gói bị từ chối (lỗi
// chứa packagecontract.RejectError, lời lỗi mở đầu bằng mã như server ghi).
func Command(args []string, now time.Time, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "keygen":
		return keygenCommand(args[1:], stdout)
	case "build":
		return buildCommand(args[1:], now, stdout, stderr)
	case "sign":
		return signCommand(args[1:], stdout, stderr)
	case "inspect":
		return inspectCommand(args[1:], stdout)
	case "verify":
		return verifyCommand(args[1:], now, stdout, stderr)
	default:
		return fmt.Errorf("không có lệnh con %q\n%s", args[0], usage)
	}
}

// newFlags tạo bộ cờ trống cho một lệnh con.
//
// name: tên lệnh con, in trong lỗi cờ. Trả bộ cờ không tự in gì và không tự thoát
// tiến trình: lỗi đi theo giá trị trả về của parseFlags.
func newFlags(name string) *flag.FlagSet {
	fl := flag.NewFlagSet(name, flag.ContinueOnError)
	fl.SetOutput(io.Discard)
	return fl
}

// parseFlags đọc cờ và đòi mọi cờ bắt buộc đều có giá trị.
//
// fl: bộ cờ đã khai của lệnh con. args: tham số sau tên lệnh con. required: tên
// các cờ bắt buộc.
//
// Trả nil khi đủ; lỗi nêu cờ sai hoặc thiếu, kèm cách dùng.
func parseFlags(fl *flag.FlagSet, args []string, required ...string) error {
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return errors.New(usage)
		}
		return fmt.Errorf("%s: %w\n%s", fl.Name(), err, usage)
	}
	for _, name := range required {
		// Lookup không bao giờ nil: required chỉ gồm cờ vừa khai ở cùng hàm gọi.
		if fl.Lookup(name).Value.String() == "" {
			return fmt.Errorf("%s: thiếu --%s\n%s", fl.Name(), name, usage)
		}
	}
	return nil
}

// onePackage lấy đường dẫn gói từ phần còn lại của dòng lệnh. Lỗi khi không có
// đúng một tham số, thường vì cờ bị đặt sau tên gói.
func onePackage(fl *flag.FlagSet) (string, error) {
	if fl.NArg() != 1 {
		return "", fmt.Errorf("%s: cần đúng một tệp gói, đứng sau mọi cờ\n%s", fl.Name(), usage)
	}
	return fl.Arg(0), nil
}

// parseKind đọc giá trị cờ --kind; lỗi khi không phải một trong ba loại gói.
func parseKind(text string) (packagecontract.Kind, error) {
	kind := packagecontract.Kind(text)
	if !slices.Contains(packagecontract.Kinds(), kind) {
		return "", fmt.Errorf("--kind %q phải là một trong %v", text, packagecontract.Kinds())
	}
	return kind, nil
}

// keygenCommand sinh một cặp khoá và in chỗ đặt từng tệp.
func keygenCommand(args []string, stdout io.Writer) error {
	fl := newFlags("keygen")
	kindText := fl.String("kind", "", "loại gói mà khoá này sẽ ký")
	dir := fl.String("out", "", "thư mục nhận hai tệp khoá")
	if err := parseFlags(fl, args, "kind", "out"); err != nil {
		return err
	}
	if fl.NArg() != 0 {
		return fmt.Errorf("keygen: thừa tham số %q\n%s", fl.Args(), usage)
	}
	kind, err := parseKind(*kindText)
	if err != nil {
		return err
	}
	pair, err := generateKeyPair(kind, *dir)
	if err != nil {
		return err
	}
	return write(stdout, fmt.Sprintf(`key_id=%s
private_key=%s
public_key=%s
Giữ %s ở máy của bên phát hành, không chép lên server.
Đặt %s vào thư mục con %s của thư mục khoá công khai trên server rồi khởi động lại Update Service.
`, pair.id, pair.privatePath, pair.publicPath, pair.privatePath, pair.publicPath, kind))
}

// buildCommand đọc cờ của lệnh build, đóng gói và in thông tin gói vừa ra.
func buildCommand(args []string, now time.Time, stdout, stderr io.Writer) error {
	fl := newFlags("build")
	kindText := fl.String("kind", "", "loại gói")
	versionText := fl.String("version", "", "phiên bản của gói")
	minServerText := fl.String("min-server", "", "EDR Server cũ nhất nhận được gói")
	releasedAtText := fl.String("released-at", "", "giờ phát hành")
	name := fl.String("name", "", "tên gói luật")
	title := fl.String("title", "", "tên gói luật cho người đọc")
	out := fl.String("out", "", "tệp gói sẽ tạo")
	var keyPaths []string
	// Func gọi một lần cho mỗi lần cờ --key xuất hiện, nên ký được bằng nhiều khoá.
	fl.Func("key", "tệp khoá bí mật", func(path string) error {
		keyPaths = append(keyPaths, path)
		return nil
	})
	if err := parseFlags(fl, args, "kind", "version", "min-server", "out"); err != nil {
		return err
	}
	if len(keyPaths) == 0 {
		return fmt.Errorf("build: thiếu --key\n%s", usage)
	}
	if fl.NArg() == 0 {
		return fmt.Errorf("build: thiếu tệp để đóng gói\n%s", usage)
	}
	kind, err := parseKind(*kindText)
	if err != nil {
		return err
	}
	version, err := packagecontract.ParseVersion(*versionText)
	if err != nil {
		return fmt.Errorf("--version: %w", err)
	}
	minServer, err := packagecontract.ParseVersion(*minServerText)
	if err != nil {
		return fmt.Errorf("--min-server: %w", err)
	}
	releasedAt := now
	if *releasedAtText != "" {
		if releasedAt, err = time.Parse(time.RFC3339, *releasedAtText); err != nil {
			return fmt.Errorf("--released-at %q phải theo RFC 3339, ví dụ 2027-01-11T09:00:00+07:00", *releasedAtText)
		}
	}
	manifest := packagecontract.Manifest{
		Kind:             kind,
		Name:             *name,
		Title:            *title,
		Version:          version,
		MinServerVersion: minServer,
		// Manifest chỉ ghi tới giây; cắt ở đây để giờ in ra đúng là giờ đã ký.
		ReleasedAt: releasedAt.UTC().Truncate(time.Second),
	}
	if err := manifest.CheckReleaseTime(now); err != nil {
		return err
	}
	keys, err := loadSigningKeys(keyPaths, kind, stderr)
	if err != nil {
		return err
	}
	header, manifest, err := buildPackage(manifest, fl.Args(), keys, *out)
	if err != nil {
		return err
	}
	return write(stdout, "package="+*out+"\n"+describe(header, manifest))
}

// signCommand thêm một chữ ký số vào gói và in lại thông tin của gói đã ký, để
// người ký thấy mình vừa ký thứ gì.
func signCommand(args []string, stdout, stderr io.Writer) error {
	fl := newFlags("sign")
	keyPath := fl.String("key", "", "tệp khoá bí mật")
	if err := parseFlags(fl, args, "key"); err != nil {
		return err
	}
	path, err := onePackage(fl)
	if err != nil {
		return err
	}
	header, manifest, err := signPackage(path, *keyPath, stderr)
	if err != nil {
		return err
	}
	return write(stdout, describe(header, manifest)+
		"Lệnh này không kiểm các chữ ký số có sẵn; dùng edr-package verify để kiểm.\n")
}

// inspectCommand in manifest của một gói mà không kiểm chữ ký số. Chỉ phần đầu
// của tệp được đọc, nên gói 1 GB cũng xong ngay.
func inspectCommand(args []string, stdout io.Writer) error {
	fl := newFlags("inspect")
	if err := parseFlags(fl, args); err != nil {
		return err
	}
	path, err := onePackage(fl)
	if err != nil {
		return err
	}
	f, err := os.Open(path) // #nosec G304 -- người dùng tự chỉ tệp ở dòng lệnh của mình
	if err != nil {
		return fmt.Errorf("mở gói: %w", err)
	}
	defer func() { _ = f.Close() }() // Tệp chỉ đọc: lỗi lúc đóng không làm sai dữ liệu đã đọc.
	header, err := packagecontract.ReadHeader(f)
	if err != nil {
		return err
	}
	manifest, err := header.UnverifiedManifest()
	if err != nil {
		return err
	}
	return write(stdout, describe(header, manifest)+
		"Chưa kiểm chữ ký số: thông tin trên có thể do bất kỳ ai ghi. Dùng edr-package verify để kiểm.\n")
}

// verifyCommand kiểm một gói theo đúng thứ tự của Update Service: phần đầu, chữ
// ký số, luật của manifest, giờ phát hành, rồi cỡ và mã băm từng tệp.
//
// Phiên bản server tối thiểu chỉ được in ra chứ không xét: công cụ không biết
// server sẽ nhận gói đang chạy phiên bản nào.
func verifyCommand(args []string, now time.Time, stdout, stderr io.Writer) error {
	fl := newFlags("verify")
	keysDir := fl.String("keys", "", "thư mục khoá công khai, có các thư mục con agent, content, rules")
	if err := parseFlags(fl, args, "keys"); err != nil {
		return err
	}
	path, err := onePackage(fl)
	if err != nil {
		return err
	}
	keys, err := packagecontract.LoadTrustedKeys(*keysDir)
	if err != nil {
		return err
	}
	// Server cũng bỏ qua các tệp này; nói ra để người chạy không tưởng khoá đã
	// được dùng.
	for _, ignored := range keys.Ignored() {
		if err := write(stderr, fmt.Sprintf("bỏ qua tệp khoá %s: %s\n", ignored.File, ignored.Reason)); err != nil {
			return err
		}
	}
	f, err := os.Open(path) // #nosec G304 -- người dùng tự chỉ tệp ở dòng lệnh của mình
	if err != nil {
		return fmt.Errorf("mở gói: %w", err)
	}
	defer func() { _ = f.Close() }() // Tệp chỉ đọc: lỗi lúc đóng không làm sai dữ liệu đã đọc.
	header, err := packagecontract.ReadHeader(f)
	if err != nil {
		return err
	}
	pkg, err := header.Verify(keys)
	if err != nil {
		return err
	}
	if err := pkg.Manifest.CheckReleaseTime(now); err != nil {
		return err
	}
	// ReadHeader dừng đúng ở đầu nội dung, nên đọc tiếp từ f là đọc các tệp.
	if err := pkg.Manifest.CheckContent(f); err != nil {
		return err
	}
	var text strings.Builder
	text.WriteString(describe(header, pkg.Manifest))
	for _, id := range pkg.KeyIDs {
		fmt.Fprintf(&text, "verified_key_id=%s\n", id)
	}
	text.WriteString("Đạt: chữ ký số, thông tin gói và nội dung từng tệp đều đúng.\n")
	return write(stdout, text.String())
}

// describe trả thông tin của một gói, mỗi dòng "khoá=giá trị".
//
// header: phần đầu của gói. manifest: manifest đã qua các luật ở 06.20 mục 4.2,
// nên mọi chữ trong đó in ra terminal là an toàn.
func describe(header packagecontract.Header, manifest packagecontract.Manifest) string {
	var text strings.Builder
	// Ghi vào strings.Builder không bao giờ lỗi.
	fmt.Fprintf(&text, "kind=%s\n", manifest.Kind)
	if manifest.Kind == packagecontract.KindRules {
		fmt.Fprintf(&text, "name=%s\ntitle=%s\n", manifest.Name, manifest.Title)
	}
	contentID := header.ContentID()
	// released_at in theo RFC 3339 để chép thẳng vào --released-at khi phải đóng
	// lại một gói đã mất.
	fmt.Fprintf(&text, "version=%s\nmin_server_version=%s\nreleased_at=%s\nmanifest_sha256=%s\nfiles=%d\ncontent_bytes=%d\n",
		manifest.Version, manifest.MinServerVersion, manifest.ReleasedAt.UTC().Format(time.RFC3339),
		hex.EncodeToString(contentID[:]), len(manifest.Files), manifest.ContentSize())
	for _, file := range manifest.Files {
		fmt.Fprintf(&text, "file=%s bytes=%d sha256=%s\n", file.Name, file.Size, hex.EncodeToString(file.SHA256[:]))
	}
	for _, signature := range header.Signatures {
		fmt.Fprintf(&text, "key_id=%s\n", signature.KeyID)
	}
	return text.String()
}

// write ghi text ra w; lỗi khi không ghi được, ví dụ stdout là ống đã đóng, để
// script không tưởng đã nhận đủ kết quả.
func write(w io.Writer, text string) error {
	if _, err := io.WriteString(w, text); err != nil {
		return fmt.Errorf("in kết quả: %w", err)
	}
	return nil
}
