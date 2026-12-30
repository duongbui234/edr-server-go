package packagecontract

// Manifest của gói cập nhật và các luật của nó (LLD 06.20 mục 4.2). Mọi giá trị
// đọc từ gói phải qua tệp này trước khi thành đường dẫn, dòng database hay chữ
// trên trang.

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	updatepackagev1 "github.com/duongbui234/edr-server-go/gen/edr/lab/updatepackage/v1"
)

const (
	// ManifestFileName là tên mà phần đầu của gói mang trong kho và trên đường
	// tải của Agent (06.20 mục 3 và 9.6). Không tệp nào trong gói được trùng tên
	// này, nếu không nó sẽ đè lên phần đầu.
	ManifestFileName = "package.manifest"
	// RulesFileName là tên của tệp duy nhất trong gói luật.
	RulesFileName = "rules.json"
	// MaxReleaseAhead là mức giờ phát hành được phép đi trước giờ của máy đang
	// kiểm, để đồng hồ lệch nhau giữa máy của bên phát hành và server không làm
	// hỏng việc nhập. Quá mức này thì coi là giờ sai.
	MaxReleaseAhead = 24 * time.Hour

	// maxFiles là số tệp tối đa trong một gói. Cùng với trần độ dài tên tệp, nó
	// giữ manifest luôn dưới MaxManifestBytes.
	maxFiles = 1000
	// maxTitleRunes là số ký tự (không phải byte) tối đa của title, để tiếng
	// Việt có dấu không bị tính gấp đôi.
	maxTitleRunes = 200
)

// minReleasedAtUnix là 01/01/2020 00:00 UTC, giây Unix. Giờ sớm hơn chỉ có thể
// do máy phát hành sai đồng hồ hay quên điền (0 là năm 1970).
var minReleasedAtUnix = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Unix()

// maxContentBytes là tổng cỡ các tệp tối đa của từng loại gói (Q33). Ba khoá của
// map này cũng là ba loại gói hợp lệ.
var maxContentBytes = map[Kind]int64{
	KindAgent:   500 << 20, // 500 MiB.
	KindContent: 1 << 30,   // 1 GiB.
	KindRules:   20 << 20,  // 20 MiB.
}

// MaxContentBytes trả tổng cỡ các tệp tối đa của một loại gói, không tính phần
// đầu; 0 khi kind không phải loại hợp lệ.
func MaxContentBytes(kind Kind) int64 {
	return maxContentBytes[kind]
}

// Hai khuôn tên. Dấu "$" của Go chỉ khớp ở cuối chuỗi (không khớp trước dấu
// xuống dòng cuối như vài ngôn ngữ khác), nên không lọt ký tự nào.
var (
	// packageNamePattern: tên gói luật, cũng là tên thư mục trong kho.
	packageNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	// fileNamePattern: tên tệp một đoạn. Không có "/" hay "\" nên không thoát
	// được thư mục; không bắt đầu bằng dấu chấm nên không đụng .staging, .trash.
	fileNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// ValidPackageName cho biết name dùng làm tên gói luật được: chữ thường, số và dấu gạch ngang,
// tối đa 64 ký tự. Mã luật trong rules.json cũng theo khuôn này (06.16 mục 18).
func ValidPackageName(name string) bool { return packageNamePattern.MatchString(name) }

// windowsDeviceNames là các tên Windows dành cho thiết bị. Mở "NUL" hay
// "com1.txt" trên Windows là mở thiết bị chứ không phải tệp, nên Agent không ghi
// được tệp mang tên đó. Tên viết hoa; so sau khi đổi hoa và bỏ đuôi.
var windowsDeviceNames = []string{
	"CON", "PRN", "AUX", "NUL",
	"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
	"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9",
}

// File là một tệp trong gói, theo thứ tự nội dung được nối trong .edrpkg.
type File struct {
	// Name: tên một đoạn, không có thư mục.
	Name string
	// Size: cỡ tính bằng byte.
	Size int64
	// SHA256: mã băm của nội dung. Agent dùng để biết tệp nào đã đổi và tệp tải
	// về có đúng không.
	SHA256 [sha256.Size]byte
}

// NewFile đọc hết r để tính cỡ và mã băm của một tệp sắp đóng gói.
//
// name: tên sẽ ghi vào manifest; chưa kiểm ở đây, Manifest.Check kiểm. r: nội
// dung tệp, đọc tới hết; bên gọi tự đóng.
//
// Trả File để đưa vào Manifest.Files; lỗi khi đọc r lỗi.
func NewFile(name string, r io.Reader) (File, error) {
	hash := sha256.New()
	size, err := io.Copy(hash, r)
	if err != nil {
		return File{}, fmt.Errorf("đọc tệp %q: %w", name, err)
	}
	file := File{Name: name, Size: size}
	// Sum(nil) trả một slice 32 byte mới; copy đưa vào mảng cỡ cố định.
	copy(file.SHA256[:], hash.Sum(nil))
	return file, nil
}

// CheckContent đọc hết r và so với cỡ cùng mã băm trong manifest.
//
// r: nội dung của riêng tệp này, từ một tệp trong kho hay một tệp vừa tải. Bên
// gọi muốn chép tệp trong lúc kiểm thì đưa vào một io.TeeReader. Đọc nhiều nhất
// Size+1 byte, nên một nguồn dài vô tận cũng dừng.
//
// Trả nil khi đúng. Trả RejectError với ReasonSizeMismatch khi thừa hoặc thiếu
// byte, ReasonHashMismatch khi nội dung khác; cả hai có Detail là tên tệp. Lỗi
// đọc r được bọc và trả riêng, không phải RejectError, vì thử lại có thể được.
func (f File) CheckContent(r io.Reader) error {
	// Đọc thêm một byte so với cỡ đã ghi để phân biệt "vừa đủ" với "thừa".
	got, err := NewFile(f.Name, io.LimitReader(r, f.Size+1))
	if err != nil {
		return err
	}
	if got.Size < f.Size {
		return reject(ReasonSizeMismatch, f.Name, "tệp %q chỉ có %d byte, manifest ghi %d", f.Name, got.Size, f.Size)
	}
	if got.Size > f.Size {
		return reject(ReasonSizeMismatch, f.Name, "tệp %q dài hơn %d byte ghi trong manifest", f.Name, f.Size)
	}
	// Mã băm không phải bí mật nên so thường là đủ, không cần so theo thời gian
	// cố định.
	if got.SHA256 != f.SHA256 {
		return reject(ReasonHashMismatch, f.Name, "nội dung tệp %q không đúng mã băm trong manifest", f.Name)
	}
	return nil
}

// Manifest là phần được ký của một gói: loại, phiên bản và danh sách tệp. Giá
// trị lấy từ Header.Verify đã qua mọi luật không phụ thuộc đồng hồ và phiên bản
// server; giá trị tự dựng thì phải qua Check.
type Manifest struct {
	// Kind: loại gói, phải trùng loại của khoá đã ký.
	Kind Kind
	// Name: tên gói luật, ví dụ "windows-co-ban". Rỗng ở hai loại kia.
	Name string
	// Title: tên gói luật cho người đọc. Rỗng ở hai loại kia.
	Title string
	// Version: phiên bản của gói, gắn mãi với một nội dung (06.20 Đ4).
	Version Version
	// MinServerVersion: EDR Server cũ hơn số này thì không nhận gói.
	MinServerVersion Version
	// ReleasedAt: giờ phát hành, chính xác tới giây. Kho dùng nó làm giờ sửa của
	// các tệp để Last-Modified không đổi giữa các lần nhập.
	ReleasedAt time.Time
	// Files: các tệp, đúng thứ tự nội dung nối trong .edrpkg.
	Files []File
}

// ContentSize trả tổng cỡ các tệp, không tính phần đầu. Chỉ đúng sau khi Check
// đạt; trước đó tổng có thể tràn số.
func (m Manifest) ContentSize() int64 {
	var total int64
	for _, file := range m.Files {
		total += file.Size
	}
	return total
}

// Check kiểm mọi luật ở 06.20 mục 4.2 mà chỉ cần nhìn manifest là biết. Bên ký
// gọi trước khi ký, bên nhận gọi (qua Header.Verify) sau khi chữ ký số đã đúng,
// nên hai bên không bao giờ hiểu khác nhau.
//
// Hai luật phụ thuộc nơi đang kiểm thì tách riêng: CheckReleaseTime cần đồng hồ,
// CheckServerVersion cần phiên bản server. Nhận lại một gói đã ở trong kho (mục
// 7.4) không được xét hai luật đó.
//
// Trả nil khi đạt; nếu không, RejectError của luật đầu tiên bị sai, với
// ReasonTooLarge khi quá cỡ và ReasonManifest cho mọi luật khác. Detail của
// ReasonManifest là tên trường trong update_package.proto, ví dụ "files[2].name".
func (m Manifest) Check() error {
	limit, ok := maxContentBytes[m.Kind]
	if !ok {
		return reject(ReasonManifest, "kind", "loại gói không hợp lệ")
	}
	if err := m.checkNames(); err != nil {
		return err
	}
	// Version từ ParseVersion luôn đạt; kiểm lại cho giá trị dựng bằng tay.
	if slices.Max(m.Version[:]) > maxVersionNumber {
		return reject(ReasonManifest, "version", "phiên bản %s có số lớn hơn %d", m.Version, maxVersionNumber)
	}
	if slices.Max(m.MinServerVersion[:]) > maxVersionNumber {
		return reject(ReasonManifest, "min_server_version", "phiên bản %s có số lớn hơn %d", m.MinServerVersion, maxVersionNumber)
	}
	if m.ReleasedAt.Unix() < minReleasedAtUnix {
		return reject(ReasonManifest, "released_at_unix", "giờ phát hành sớm hơn 01/01/2020")
	}
	return m.checkFiles(limit)
}

// checkNames kiểm name và title: bắt buộc ở gói luật, phải rỗng ở hai loại kia.
// Trả RejectError nêu trường sai.
func (m Manifest) checkNames() error {
	if m.Kind != KindRules {
		// Gói Agent và bộ nhận diện chỉ có một dòng phiên bản nên không có tên.
		// Có tên mà vẫn nhận thì hai gói cùng phiên bản có thể khác tên.
		if m.Name != "" {
			return reject(ReasonManifest, "name", "chỉ gói luật mới có tên")
		}
		if m.Title != "" {
			return reject(ReasonManifest, "title", "chỉ gói luật mới có tiêu đề")
		}
		return nil
	}
	if !ValidPackageName(m.Name) {
		return reject(ReasonManifest, "name", "tên gói %q phải gồm 1 tới 64 chữ thường, số hoặc dấu gạch ngang, không bắt đầu bằng gạch ngang", m.Name)
	}
	// Byte không phải UTF-8 không ghi được vào manifest và vào PostgreSQL.
	if !utf8.ValidString(m.Title) {
		return reject(ReasonManifest, "title", "tiêu đề không phải UTF-8")
	}
	if n := utf8.RuneCountInString(m.Title); n < 1 || n > maxTitleRunes {
		return reject(ReasonManifest, "title", "tiêu đề dài %d ký tự, phải từ 1 tới %d", n, maxTitleRunes)
	}
	// Ký tự điều khiển (xuống dòng, ESC…) làm hỏng dòng log, và làm terminal của
	// người chạy "edr-package inspect" đổi màu hay xoá chữ.
	if strings.ContainsFunc(m.Title, unicode.IsControl) {
		return reject(ReasonManifest, "title", "tiêu đề %q có ký tự điều khiển", m.Title)
	}
	return nil
}

// checkFiles kiểm số tệp, tên và cỡ từng tệp.
//
// limit: tổng cỡ tối đa của loại gói, lấy từ maxContentBytes.
//
// Trả RejectError nêu trường sai, hoặc ReasonTooLarge khi tổng cỡ vượt limit.
func (m Manifest) checkFiles(limit int64) error {
	if len(m.Files) < 1 || len(m.Files) > maxFiles {
		return reject(ReasonManifest, "files", "gói có %d tệp, phải từ 1 tới %d", len(m.Files), maxFiles)
	}
	if m.Kind == KindRules && (len(m.Files) != 1 || m.Files[0].Name != RulesFileName) {
		return reject(ReasonManifest, "files", "gói luật phải có đúng một tệp tên %s", RulesFileName)
	}
	// seen: tên đã gặp, viết thường. Windows coi A.dll và a.dll là một tệp, nên
	// tệp sau sẽ đè tệp trước trên Máy.
	seen := make(map[string]bool, len(m.Files))
	var total int64
	for i, file := range m.Files {
		if err := checkFileName(i, file.Name); err != nil {
			return err
		}
		lower := strings.ToLower(file.Name)
		if seen[lower] {
			return reject(ReasonManifest, fmt.Sprintf("files[%d].name", i), "tên tệp %q bị trùng (không phân biệt hoa thường)", file.Name)
		}
		seen[lower] = true
		if file.Size < 1 {
			return reject(ReasonManifest, fmt.Sprintf("files[%d].size_bytes", i), "tệp %q rỗng", file.Name)
		}
		// So với phần còn lại thay vì cộng rồi mới so: cỡ do gói khai có thể gần
		// trần của int64 và phép cộng sẽ tràn thành số âm.
		if file.Size > limit-total {
			return reject(ReasonTooLarge, "", "gói loại %s vượt %d byte", m.Kind, limit)
		}
		total += file.Size
	}
	return nil
}

// checkFileName kiểm tên một tệp trong gói. Tên này thành tên tệp trong kho, một
// đoạn URL, và tên tệp trên Máy Windows, nên phải an toàn ở cả ba chỗ.
//
// i: vị trí của tệp trong manifest, để báo đúng trường. name: tên đọc từ gói.
//
// Trả nil khi đạt; RejectError với ReasonManifest khi sai.
func checkFileName(i int, name string) error {
	field := fmt.Sprintf("files[%d].name", i)
	if !fileNamePattern.MatchString(name) {
		return reject(ReasonManifest, field, "tên tệp %q phải gồm 1 tới 128 chữ không dấu, số, dấu chấm, gạch dưới hoặc gạch ngang, và bắt đầu bằng chữ hoặc số", name)
	}
	// Windows bỏ dấu chấm ở cuối tên, nên "a.dll." sẽ đè lên "a.dll".
	if strings.HasSuffix(name, ".") {
		return reject(ReasonManifest, field, "tên tệp %q không được kết thúc bằng dấu chấm", name)
	}
	// EqualFold: trên Windows "Package.Manifest" cũng là package.manifest.
	if strings.EqualFold(name, ManifestFileName) {
		return reject(ReasonManifest, field, "tên tệp %q dành cho phần đầu của gói", name)
	}
	// Windows xét phần trước dấu chấm đầu tiên: "nul.tar.gz" vẫn là thiết bị NUL.
	base, _, _ := strings.Cut(name, ".")
	if slices.Contains(windowsDeviceNames, strings.ToUpper(base)) {
		return reject(ReasonManifest, field, "tên tệp %q là tên Windows dành cho thiết bị", name)
	}
	return nil
}

// CheckReleaseTime từ chối gói có giờ phát hành ở quá xa trong tương lai.
//
// now: giờ của máy đang kiểm, do bên gọi truyền vào để test điều khiển được.
//
// Trả nil khi giờ phát hành không quá now cộng MaxReleaseAhead; nếu không,
// RejectError với ReasonManifest và Detail "released_at_unix".
func (m Manifest) CheckReleaseTime(now time.Time) error {
	// So bằng giây Unix chứ không bằng time.After: giờ do gói khai có thể gần
	// trần của int64, và time.Time tràn ở mức đó.
	if m.ReleasedAt.Unix() > now.Add(MaxReleaseAhead).Unix() {
		return reject(ReasonManifest, "released_at_unix", "giờ phát hành muộn hơn giờ hiện tại quá %s", MaxReleaseAhead)
	}
	return nil
}

// CheckServerVersion từ chối gói cần EDR Server mới hơn (06.20 mục 4.4).
//
// server: phiên bản của server nhận gói; Update Service truyền ServerVersion.
//
// Trả nil khi đủ mới; nếu không, RejectError với ReasonServerTooOld, Detail là
// phiên bản cần có và Message nêu cả hai số.
func (m Manifest) CheckServerVersion(server Version) error {
	if m.MinServerVersion.Compare(server) > 0 {
		return reject(ReasonServerTooOld, m.MinServerVersion.String(), "gói cần EDR Server từ %s, server đang là %s", m.MinServerVersion, server)
	}
	return nil
}

// CheckContent kiểm phần nội dung của tệp .edrpkg: mọi tệp nối liền theo đúng
// thứ tự trong manifest, không có gì ở giữa hay ở cuối.
//
// r: luồng byte bắt đầu ngay sau phần đầu, tức là chỗ ReadHeader vừa dừng.
//
// Trả nil khi mọi tệp đúng; RejectError như File.CheckContent khi một tệp sai;
// ReasonSizeMismatch khi còn thừa byte ở cuối; lỗi đọc r được bọc và trả riêng.
func (m Manifest) CheckContent(r io.Reader) error {
	for _, file := range m.Files {
		// LimitReader cho CheckContent của tệp thấy "hết" đúng ở ranh giới, để nó
		// không đọc lấn một byte sang tệp sau.
		if err := file.CheckContent(io.LimitReader(r, file.Size)); err != nil {
			return err
		}
	}
	// ReadFull vào một byte: io.EOF nghĩa là không còn gì, đúng như mong đợi.
	var extra [1]byte
	_, err := io.ReadFull(r, extra[:])
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("đọc cuối gói: %w", err)
	}
	return reject(ReasonSizeMismatch, "", "gói còn thừa byte sau tệp cuối cùng")
}

// protoKinds nối loại gói trong mã với enum của manifest. Thiếu một dòng ở đây
// thì loại đó không ký và không đọc được.
var protoKinds = map[Kind]updatepackagev1.PackageKind{
	KindAgent:   updatepackagev1.PackageKind_PACKAGE_KIND_AGENT,
	KindContent: updatepackagev1.PackageKind_PACKAGE_KIND_CONTENT,
	KindRules:   updatepackagev1.PackageKind_PACKAGE_KIND_RULES,
}

// kindFromProto đổi enum của manifest thành Kind; rỗng khi là UNSPECIFIED hoặc
// một loại mà bản mã này chưa biết.
func kindFromProto(value updatepackagev1.PackageKind) Kind {
	for kind, candidate := range protoKinds {
		if candidate == value {
			return kind
		}
	}
	return ""
}

// encode kiểm các luật rồi đổi manifest thành đúng dãy byte sẽ được ký.
//
// Trả các byte Protobuf; RejectError khi sai luật; lỗi thường khi Protobuf không
// ghi được. Cùng một manifest luôn ra cùng dãy byte, nên đóng lại gói đã mất từ
// cùng các tệp và cùng giờ phát hành ra đúng mã nội dung cũ (06.20 mục 4.5).
func (m Manifest) encode() ([]byte, error) {
	if err := m.Check(); err != nil {
		return nil, err
	}
	message := &updatepackagev1.PackageManifest{
		Kind:             protoKinds[m.Kind],
		Name:             m.Name,
		Title:            m.Title,
		Version:          m.Version.String(),
		MinServerVersion: m.MinServerVersion.String(),
		ReleasedAtUnix:   m.ReleasedAt.Unix(),
	}
	for _, file := range m.Files {
		message.Files = append(message.Files, &updatepackagev1.PackageFile{
			Name:      file.Name,
			SizeBytes: uint64(file.Size), // #nosec G115 -- Check đã đòi Size từ 1 trở lên
			// Sha256 trỏ vào một bản chép riêng của biến lặp nên không bị vòng sau đổi.
			Sha256: file.SHA256[:],
		})
	}
	// Deterministic: thư viện hứa cùng một bản cho cùng dãy byte. Đổi phiên bản
	// thư viện thì TestManifestBytesStayTheSame giữ cho dãy byte không đổi.
	data, err := proto.MarshalOptions{Deterministic: true}.Marshal(message)
	if err != nil {
		return nil, fmt.Errorf("mã hoá manifest: %w", err)
	}
	return data, nil
}

// unmarshalManifest đọc các byte manifest thành message Protobuf, chưa xét luật.
//
// data: đúng các byte đã được kiểm chữ ký số (hoặc chưa, ở UnverifiedManifest).
//
// Trả message; RejectError với ReasonManifest khi không phải Protobuf hợp lệ, kể
// cả chuỗi không phải UTF-8. Trường lạ được bỏ qua (06.20 mục 4.2).
func unmarshalManifest(data []byte) (*updatepackagev1.PackageManifest, error) {
	var message updatepackagev1.PackageManifest
	if err := proto.Unmarshal(data, &message); err != nil {
		return nil, reject(ReasonManifest, "", "manifest không phải Protobuf hợp lệ: %v", err)
	}
	return &message, nil
}

// manifestFromProto đổi message thành Manifest và kiểm mọi luật của Check.
//
// message: kết quả của unmarshalManifest; mọi trường là dữ liệu chưa kiểm.
//
// Trả Manifest dùng được; RejectError nêu trường sai đầu tiên.
func manifestFromProto(message *updatepackagev1.PackageManifest) (Manifest, error) {
	version, err := ParseVersion(message.GetVersion())
	if err != nil {
		return Manifest{}, reject(ReasonManifest, "version", "%v", err)
	}
	minServer, err := ParseVersion(message.GetMinServerVersion())
	if err != nil {
		return Manifest{}, reject(ReasonManifest, "min_server_version", "%v", err)
	}
	manifest := Manifest{
		Kind:             kindFromProto(message.GetKind()),
		Name:             message.GetName(),
		Title:            message.GetTitle(),
		Version:          version,
		MinServerVersion: minServer,
		ReleasedAt:       time.Unix(message.GetReleasedAtUnix(), 0).UTC(),
	}
	for i, raw := range message.GetFiles() {
		file := File{
			Name: raw.GetName(),
			// uint64 không vừa int64 thì ghim ở trần của int64: checkFiles vẫn thấy
			// nó vượt cỡ, thay vì thấy một số âm.
			Size: int64(min(raw.GetSizeBytes(), math.MaxInt64)), // #nosec G115 -- đã ghim ở MaxInt64
		}
		if len(raw.GetSha256()) != sha256.Size {
			return Manifest{}, reject(ReasonManifest, fmt.Sprintf("files[%d].sha256", i), "mã băm dài %d byte, phải là %d", len(raw.GetSha256()), sha256.Size)
		}
		copy(file.SHA256[:], raw.GetSha256())
		manifest.Files = append(manifest.Files, file)
	}
	if err := manifest.Check(); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}
