package packagecontract

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	updatepackagev1 "github.com/duongbui234/edr-server-go/gen/edr/lab/updatepackage/v1"
)

// testReleasedAt là giờ phát hành của mọi gói mẫu: 11/01/2027 09:00 giờ Việt Nam.
var testReleasedAt = time.Date(2027, 1, 11, 2, 0, 0, 0, time.UTC)

// describe tính File của một tệp mẫu từ nội dung dạng chữ.
func describe(t testing.TB, name, content string) File {
	t.Helper()
	file, err := NewFile(name, strings.NewReader(content))
	require.NoError(t, err)
	return file
}

// agentManifest trả manifest hợp lệ của một gói Agent hai tệp; nội dung tệp là
// agentContent.
func agentManifest(t testing.TB) Manifest {
	t.Helper()
	return Manifest{
		Kind:             KindAgent,
		Version:          Version{1, 1, 0},
		MinServerVersion: Version{0, 6, 0},
		ReleasedAt:       testReleasedAt,
		Files:            []File{describe(t, "edr-agent.msi", "bộ cài"), describe(t, "notes.txt", "ghi chú")},
	}
}

// agentContent là phần nội dung nối liền đi cùng agentManifest.
const agentContent = "bộ cài" + "ghi chú"

// rulesManifest trả manifest hợp lệ của một gói luật.
func rulesManifest(t testing.TB) Manifest {
	t.Helper()
	return Manifest{
		Kind:             KindRules,
		Name:             "windows-co-ban",
		Title:            "Luật Windows cơ bản",
		Version:          Version{3, 0, 0},
		MinServerVersion: Version{0, 6, 0},
		ReleasedAt:       testReleasedAt,
		Files:            []File{describe(t, RulesFileName, "{}")},
	}
}

// requireRejected đòi err là RejectError mang đúng mã và Detail.
func requireRejected(t testing.TB, err error, reason Reason, detail string) {
	t.Helper()
	require.Error(t, err)
	rejected, ok := errors.AsType[*RejectError](err)
	require.True(t, ok, "phải là RejectError, đang là %v", err)
	require.Equal(t, reason, rejected.Reason, rejected.Message)
	require.Equal(t, detail, rejected.Detail, rejected.Message)
}

func TestManifestCheckAcceptsEveryKind(t *testing.T) {
	t.Parallel()
	content := agentManifest(t)
	content.Kind = KindContent
	content.Version = Version{2026, 112, 1}
	largest := agentManifest(t)
	largest.Files[0].Size = MaxContentBytes(KindAgent) - largest.Files[1].Size
	longest := agentManifest(t)
	longest.Files[0].Name = strings.Repeat("a", 128)
	dotted := agentManifest(t)
	// Các tên gần giống tên bị cấm nhưng hợp lệ.
	dotted.Files = []File{
		describe(t, "a..b", "x"), describe(t, "console.dll", "x"), describe(t, "com10.txt", "x"),
		describe(t, "x.con", "x"), describe(t, "package.manifest.bak", "x"),
	}
	title := rulesManifest(t)
	// 200 ký tự có dấu dài hơn 200 byte: trần tính theo ký tự.
	title.Title = strings.Repeat("ộ", 200)
	name := rulesManifest(t)
	name.Name = strings.Repeat("a", 64)
	for label, manifest := range map[string]Manifest{
		"agent": agentManifest(t), "content": content, "rules": rulesManifest(t), "largest agent": largest,
		"longest file name": longest, "odd file names": dotted, "longest title": title, "longest name": name,
	} {
		require.NoError(t, manifest.Check(), label)
	}
}

// TestManifestCheckRejectsEveryBrokenRule là ca kiểm thử 3 của 06.20 mục 15: mỗi
// dòng làm sai đúng một luật ở mục 4.2.
func TestManifestCheckRejectsEveryBrokenRule(t *testing.T) {
	t.Parallel()
	// rename đổi tên tệp thứ hai của gói Agent.
	rename := func(name string) func(*Manifest) {
		return func(m *Manifest) { m.Files[1].Name = name }
	}
	tests := []struct {
		name   string
		rules  bool // true: bắt đầu từ gói luật thay vì gói Agent.
		change func(*Manifest)
		reason Reason // Rỗng nghĩa là ReasonManifest.
		detail string
	}{
		{name: "unknown kind", change: func(m *Manifest) { m.Kind = "" }, detail: "kind"},
		{name: "agent package with name", change: func(m *Manifest) { m.Name = "x" }, detail: "name"},
		{name: "agent package with title", change: func(m *Manifest) { m.Title = "x" }, detail: "title"},
		{name: "rule package without name", rules: true, change: func(m *Manifest) { m.Name = "" }, detail: "name"},
		{name: "rule package name in upper case", rules: true, change: func(m *Manifest) { m.Name = "Windows" }, detail: "name"},
		{name: "rule package name starting with dash", rules: true, change: func(m *Manifest) { m.Name = "-a" }, detail: "name"},
		{name: "rule package name leaving the folder", rules: true, change: func(m *Manifest) { m.Name = "../a" }, detail: "name"},
		{name: "rule package name with newline", rules: true, change: func(m *Manifest) { m.Name = "a\n" }, detail: "name"},
		{name: "rule package name too long", rules: true, change: func(m *Manifest) { m.Name = strings.Repeat("a", 65) }, detail: "name"},
		{name: "rule package without title", rules: true, change: func(m *Manifest) { m.Title = "" }, detail: "title"},
		{name: "title too long", rules: true, change: func(m *Manifest) { m.Title = strings.Repeat("a", 201) }, detail: "title"},
		{name: "title with escape character", rules: true, change: func(m *Manifest) { m.Title = "a\x1b[2J" }, detail: "title"},
		{name: "title with C1 control character", rules: true, change: func(m *Manifest) { m.Title = "a\u009b" }, detail: "title"},
		{name: "title not UTF-8", rules: true, change: func(m *Manifest) { m.Title = "\xff" }, detail: "title"},
		{name: "version number too large", change: func(m *Manifest) { m.Version[1] = 1_000_000 }, detail: "version"},
		{name: "server version number too large", change: func(m *Manifest) { m.MinServerVersion[0] = 1_000_000 }, detail: "min_server_version"},
		{name: "released before 2020", change: func(m *Manifest) { m.ReleasedAt = time.Date(2019, 12, 31, 23, 59, 59, 0, time.UTC) }, detail: "released_at_unix"},
		{name: "no files", change: func(m *Manifest) { m.Files = nil }, detail: "files"},
		{name: "too many files", change: func(m *Manifest) {
			m.Files = nil
			for i := range 1001 {
				m.Files = append(m.Files, File{Name: fmt.Sprintf("f%d", i), Size: 1})
			}
		}, detail: "files"},
		{name: "rule package with other file", rules: true, change: func(m *Manifest) { m.Files[0].Name = "Rules.json" }, detail: "files"},
		{name: "rule package with two files", rules: true, change: func(m *Manifest) { m.Files = append(m.Files, File{Name: "a", Size: 1}) }, detail: "files"},
		{name: "file name empty", change: rename(""), detail: "files[1].name"},
		{name: "file name leaving the folder", change: rename("../x"), detail: "files[1].name"},
		{name: "file name with folder", change: rename("a/b"), detail: "files[1].name"},
		{name: "file name with Windows folder", change: rename(`a\b`), detail: "files[1].name"},
		{name: "file name on a drive", change: rename("C:x"), detail: "files[1].name"},
		{name: "file name dot dot", change: rename(".."), detail: "files[1].name"},
		{name: "file name hidden", change: rename(".staging"), detail: "files[1].name"},
		{name: "file name ending with dot", change: rename("a.dll."), detail: "files[1].name"},
		{name: "file name ending with space", change: rename("a.dll "), detail: "files[1].name"},
		{name: "file name with NUL byte", change: rename("a\x00b"), detail: "files[1].name"},
		{name: "file name with newline", change: rename("a\n"), detail: "files[1].name"},
		{name: "file name with accent", change: rename("bộ-cài"), detail: "files[1].name"},
		{name: "file name too long", change: rename(strings.Repeat("a", 129)), detail: "files[1].name"},
		{name: "file name of the header", change: rename("package.manifest"), detail: "files[1].name"},
		{name: "file name of the header in other case", change: rename("Package.Manifest"), detail: "files[1].name"},
		{name: "device name", change: rename("NUL"), detail: "files[1].name"},
		{name: "device name with extension", change: rename("CON.txt"), detail: "files[1].name"},
		{name: "device name in lower case with two extensions", change: rename("com1.tar.gz"), detail: "files[1].name"},
		{name: "printer device name", change: rename("Lpt9.dll"), detail: "files[1].name"},
		{name: "duplicate file name", change: rename("edr-agent.msi"), detail: "files[1].name"},
		{name: "duplicate file name in other case", change: func(m *Manifest) {
			m.Files[0].Name, m.Files[1].Name = "A.dll", "a.dll"
		}, detail: "files[1].name"},
		{name: "empty file", change: func(m *Manifest) { m.Files[1].Size = 0 }, detail: "files[1].size_bytes"},
		{name: "negative size", change: func(m *Manifest) { m.Files[1].Size = -1 }, detail: "files[1].size_bytes"},
		{name: "agent package one byte too large", change: func(m *Manifest) {
			m.Files[0].Size = MaxContentBytes(KindAgent) - m.Files[1].Size + 1
		}, reason: ReasonTooLarge},
		{name: "content package too large", change: func(m *Manifest) {
			m.Kind = KindContent
			m.Files[0].Size = MaxContentBytes(KindContent)
		}, reason: ReasonTooLarge},
		{name: "rule package too large", rules: true, change: func(m *Manifest) { m.Files[0].Size = MaxContentBytes(KindRules) + 1 }, reason: ReasonTooLarge},
		{name: "total size overflowing int64", change: func(m *Manifest) {
			// Tệp đầu cỡ thường: cộng thêm trần của int64 mới ra số âm.
			m.Files[1].Size = math.MaxInt64
		}, reason: ReasonTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			manifest := agentManifest(t)
			if tt.rules {
				manifest = rulesManifest(t)
			}
			tt.change(&manifest)
			reason := tt.reason
			if reason == "" {
				reason = ReasonManifest
			}
			requireRejected(t, manifest.Check(), reason, tt.detail)
			// Bên ký đi qua cùng luật, nên không dựng được gói mà server sẽ từ chối.
			_, err := NewHeader(manifest)
			requireRejected(t, err, reason, tt.detail)
		})
	}
}

func TestManifestCheckReleaseTimeAllowsOneDayAhead(t *testing.T) {
	t.Parallel()
	manifest := agentManifest(t)
	require.NoError(t, manifest.CheckReleaseTime(testReleasedAt.Add(-24*time.Hour)))
	requireRejected(t, manifest.CheckReleaseTime(testReleasedAt.Add(-24*time.Hour-time.Second)), ReasonManifest, "released_at_unix")
	// Giờ gần trần của int64 không được tràn thành quá khứ.
	manifest.ReleasedAt = time.Unix(math.MaxInt64, 0)
	requireRejected(t, manifest.CheckReleaseTime(testReleasedAt), ReasonManifest, "released_at_unix")
}

func TestManifestCheckServerVersionNamesBothVersions(t *testing.T) {
	t.Parallel()
	manifest := agentManifest(t)
	manifest.MinServerVersion = Version{0, 10, 0}
	require.NoError(t, manifest.CheckServerVersion(Version{0, 10, 0}))
	require.NoError(t, manifest.CheckServerVersion(Version{1, 0, 0}))
	err := manifest.CheckServerVersion(Version{0, 9, 5})
	requireRejected(t, err, ReasonServerTooOld, "0.10.0")
	require.ErrorContains(t, err, "0.10.0")
	require.ErrorContains(t, err, "0.9.5")
}

func TestManifestCheckContentComparesEveryByte(t *testing.T) {
	t.Parallel()
	manifest := agentManifest(t)
	first := len("bộ cài")
	flipped := []byte(agentContent)
	flipped[first] ^= 1 // Byte đầu của tệp thứ hai.
	tests := []struct {
		name    string
		content string
		reason  Reason // Rỗng nghĩa là đạt.
		detail  string
	}{
		{name: "exact", content: agentContent},
		{name: "one byte changed in the second file", content: string(flipped), reason: ReasonHashMismatch, detail: "notes.txt"},
		{name: "empty", content: "", reason: ReasonSizeMismatch, detail: "edr-agent.msi"},
		{name: "cut inside the second file", content: agentContent[:len(agentContent)-1], reason: ReasonSizeMismatch, detail: "notes.txt"},
		{name: "one byte left over", content: agentContent + "x", reason: ReasonSizeMismatch},
		{name: "files swapped", content: "ghi chú" + "bộ cài", reason: ReasonHashMismatch, detail: "edr-agent.msi"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := manifest.CheckContent(strings.NewReader(tt.content))
			if tt.reason == "" {
				require.NoError(t, err)
				return
			}
			requireRejected(t, err, tt.reason, tt.detail)
		})
	}
}

func TestFileCheckContentSeparatesDiskErrorsFromBadFiles(t *testing.T) {
	t.Parallel()
	file := describe(t, "edr-agent.msi", "bộ cài")
	require.NoError(t, file.CheckContent(strings.NewReader("bộ cài")))
	requireRejected(t, file.CheckContent(strings.NewReader("bộ cài!")), ReasonSizeMismatch, "edr-agent.msi")
	requireRejected(t, file.CheckContent(strings.NewReader("bộ")), ReasonSizeMismatch, "edr-agent.msi")

	diskError := errors.New("đĩa hỏng")
	err := file.CheckContent(io.MultiReader(strings.NewReader("bộ"), iotest.ErrReader(diskError)))
	require.ErrorIs(t, err, diskError)
	_, rejected := errors.AsType[*RejectError](err)
	require.False(t, rejected, "lỗi đĩa thử lại được nên không được tính là gói hỏng")
}

// TestManifestBytesStayTheSame giữ dãy byte của manifest không đổi khi nâng thư
// viện Protobuf: đổi thì đóng lại một gói cũ sẽ ra mã nội dung khác và server từ
// chối vì trùng số phiên bản (06.20 mục 4.5).
func TestManifestBytesStayTheSame(t *testing.T) {
	t.Parallel()
	manifest := rulesManifest(t)
	data, err := manifest.encode()
	require.NoError(t, err)

	// want dựng bằng tay theo update_package.proto, độc lập với thư viện sinh mã.
	content := sha256.Sum256([]byte("{}"))
	var file []byte
	file = protowire.AppendString(protowire.AppendTag(file, 1, protowire.BytesType), "rules.json")
	file = protowire.AppendVarint(protowire.AppendTag(file, 2, protowire.VarintType), 2)
	file = protowire.AppendBytes(protowire.AppendTag(file, 3, protowire.BytesType), content[:])
	var want []byte
	want = protowire.AppendVarint(protowire.AppendTag(want, 1, protowire.VarintType), 3)
	want = protowire.AppendString(protowire.AppendTag(want, 2, protowire.BytesType), "windows-co-ban")
	want = protowire.AppendString(protowire.AppendTag(want, 3, protowire.BytesType), "Luật Windows cơ bản")
	want = protowire.AppendString(protowire.AppendTag(want, 4, protowire.BytesType), "3.0.0")
	want = protowire.AppendString(protowire.AppendTag(want, 5, protowire.BytesType), "0.6.0")
	want = protowire.AppendVarint(protowire.AppendTag(want, 6, protowire.VarintType), uint64(testReleasedAt.Unix()))
	want = protowire.AppendBytes(protowire.AppendTag(want, 7, protowire.BytesType), file)
	require.Equal(t, hex.EncodeToString(want), hex.EncodeToString(data))
}

func TestManifestFromProtoRejectsValuesGoCannotHold(t *testing.T) {
	t.Parallel()
	hash := bytes.Repeat([]byte{1}, sha256.Size)
	// message trả một manifest đúng luật để mỗi ca làm sai một chỗ.
	message := func() *updatepackagev1.PackageManifest {
		return &updatepackagev1.PackageManifest{
			Kind:             updatepackagev1.PackageKind_PACKAGE_KIND_AGENT,
			Version:          "1.1.0",
			MinServerVersion: "0.6.0",
			ReleasedAtUnix:   testReleasedAt.Unix(),
			Files:            []*updatepackagev1.PackageFile{{Name: "a", SizeBytes: 1, Sha256: hash}},
		}
	}
	_, err := manifestFromProto(message())
	require.NoError(t, err)

	tests := []struct {
		name   string
		change func(*updatepackagev1.PackageManifest)
		reason Reason
		detail string
	}{
		{name: "version", change: func(m *updatepackagev1.PackageManifest) { m.Version = "1.01.0" }, reason: ReasonManifest, detail: "version"},
		{name: "server version missing", change: func(m *updatepackagev1.PackageManifest) { m.MinServerVersion = "" }, reason: ReasonManifest, detail: "min_server_version"},
		{name: "kind from a newer tool", change: func(m *updatepackagev1.PackageManifest) { m.Kind = 99 }, reason: ReasonManifest, detail: "kind"},
		{name: "short hash", change: func(m *updatepackagev1.PackageManifest) { m.Files[0].Sha256 = hash[:31] }, reason: ReasonManifest, detail: "files[0].sha256"},
		{name: "size over int64", change: func(m *updatepackagev1.PackageManifest) { m.Files[0].SizeBytes = math.MaxUint64 }, reason: ReasonTooLarge},
		{name: "release time missing", change: func(m *updatepackagev1.PackageManifest) { m.ReleasedAtUnix = 0 }, reason: ReasonManifest, detail: "released_at_unix"},
		{name: "release time negative", change: func(m *updatepackagev1.PackageManifest) { m.ReleasedAtUnix = math.MinInt64 }, reason: ReasonManifest, detail: "released_at_unix"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := message()
			tt.change(m)
			_, err := manifestFromProto(m)
			requireRejected(t, err, tt.reason, tt.detail)
		})
	}
}

// FuzzManifest đưa byte bất kỳ vào bước đọc manifest, như thể chúng đã có chữ ký
// số đúng. Manifest nào được nhận thì mọi tên tệp phải an toàn và ghi ra đọc lại
// phải ra cùng giá trị.
func FuzzManifest(f *testing.F) {
	for _, manifest := range []Manifest{agentManifest(f), rulesManifest(f)} {
		data, err := manifest.encode()
		require.NoError(f, err)
		f.Add(data)
	}
	broken, err := proto.Marshal(&updatepackagev1.PackageManifest{
		Kind: updatepackagev1.PackageKind_PACKAGE_KIND_AGENT, Version: "1.1.0", MinServerVersion: "0.6.0",
		ReleasedAtUnix: math.MaxInt64,
		Files:          []*updatepackagev1.PackageFile{{Name: "../x", SizeBytes: math.MaxUint64, Sha256: make([]byte, sha256.Size)}},
	})
	require.NoError(f, err)
	f.Add(broken)
	f.Fuzz(func(t *testing.T, data []byte) {
		manifest, err := Header{Manifest: data}.UnverifiedManifest()
		if err != nil {
			_, ok := errors.AsType[*RejectError](err)
			require.True(t, ok, "mọi lỗi phải là RejectError: %v", err)
			return
		}
		// Không được panic với mọi giờ phát hành.
		_ = manifest.CheckReleaseTime(testReleasedAt)
		require.LessOrEqual(t, manifest.ContentSize(), MaxContentBytes(manifest.Kind))
		for _, file := range manifest.Files {
			require.NotContains(t, file.Name, "/")
			require.NotContains(t, file.Name, `\`)
			require.NotEqual(t, byte('.'), file.Name[0])
			require.Positive(t, file.Size)
		}
		encoded, err := manifest.encode()
		require.NoError(t, err)
		again, err := Header{Manifest: encoded}.UnverifiedManifest()
		require.NoError(t, err)
		require.Equal(t, manifest, again)
	})
}
