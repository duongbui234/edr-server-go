package packagetool

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// testNow là giờ của mọi lần chạy trong test: 12/01/2027 09:00 giờ Việt Nam.
var testNow = time.Date(2027, 1, 12, 2, 0, 0, 0, time.UTC)

// run chạy một lệnh con như main, trả stdout, stderr và lỗi.
func run(args ...string) (stdout, stderr string, err error) {
	var out, errOut bytes.Buffer
	err = Command(args, testNow, &out, &errOut)
	return out.String(), errOut.String(), err
}

// mustRun như run nhưng đòi lệnh chạy được, và trả riêng stdout.
func mustRun(t *testing.T, args ...string) string {
	t.Helper()
	out, _, err := run(args...)
	require.NoError(t, err)
	return out
}

// value lấy giá trị của dòng "khoá=giá trị" đầu tiên có khoá key.
func value(t *testing.T, output, key string) string {
	t.Helper()
	match := regexp.MustCompile(`(?m)^` + key + `=(.*)$`).FindStringSubmatch(output)
	require.NotNil(t, match, "không có dòng %s= trong:\n%s", key, output)
	return match[1]
}

// requireReason đòi err chứa RejectError với đúng mã.
func requireReason(t *testing.T, err error, reason packagecontract.Reason) {
	t.Helper()
	require.Error(t, err)
	rejected, ok := errors.AsType[*packagecontract.RejectError](err)
	require.True(t, ok, "phải là RejectError, đang là %v", err)
	require.Equal(t, reason, rejected.Reason, rejected.Message)
}

// publisher là thư mục làm việc của bên phát hành trong một bài test.
type publisher struct {
	t *testing.T
	// dir: thư mục tạm chứa khoá, tệp nguồn và gói.
	dir string
}

// newPublisher tạo thư mục làm việc trống.
func newPublisher(t *testing.T) publisher {
	t.Helper()
	return publisher{t: t, dir: t.TempDir()}
}

// path trả đường dẫn của một tệp trong thư mục làm việc.
func (p publisher) path(name string) string { return filepath.Join(p.dir, name) }

// file ghi một tệp nguồn và trả đường dẫn.
func (p publisher) file(name, content string) string {
	p.t.Helper()
	path := p.path(name)
	require.NoError(p.t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(p.t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// key chạy keygen vào thư mục con name và trả đường dẫn khoá bí mật.
func (p publisher) key(kind, name string) string {
	p.t.Helper()
	return value(p.t, mustRun(p.t, "keygen", "--kind", kind, "--out", p.path(name)), "private_key")
}

// trust dựng thư mục khoá công khai của server. entries: "loại gói=thư mục khoá",
// ví dụ "agent=old" đặt khoá công khai trong thư mục old vào thư mục con agent.
func (p publisher) trust(entries ...string) string {
	p.t.Helper()
	root := p.t.TempDir()
	for _, entry := range entries {
		kind, name, _ := strings.Cut(entry, "=")
		require.NoError(p.t, os.MkdirAll(filepath.Join(root, kind), 0o755))
		public, err := filepath.Glob(p.path(name + "/*.pem"))
		require.NoError(p.t, err)
		for _, path := range public {
			if filepath.Base(path) == privateKeyFileName {
				continue
			}
			data, err := os.ReadFile(path)
			require.NoError(p.t, err)
			require.NoError(p.t, os.WriteFile(filepath.Join(root, kind, name+"-"+filepath.Base(path)), data, 0o600))
		}
	}
	return root
}

// agentArgs trả tham số build một gói Agent 1.1.0 hai tệp ký bằng key.
func (p publisher) agentArgs(key, out string) []string {
	return []string{
		"build", "--kind", "agent", "--version", "1.1.0", "--min-server", "0.6.0", "--key", key, "--out", out,
		p.file("src/edr-agent.msi", "bộ cài"), p.file("src/notes.txt", "ghi chú"),
	}
}

func TestBuildThenVerifyEveryKind(t *testing.T) {
	t.Parallel()
	tests := []struct {
		kind  string
		extra []string // Cờ riêng của loại này.
		files []string
	}{
		{kind: "agent", files: []string{"edr-agent.msi", "notes.txt"}},
		{kind: "content", files: []string{"main.db", "daily.db", "whitelist.txt"}},
		{kind: "rules", extra: []string{"--name", "windows-co-ban", "--title", "Luật Windows cơ bản"}, files: []string{"rules.json"}},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			t.Parallel()
			p := newPublisher(t)
			key := p.key(tt.kind, "k")
			out := p.path("goi.edrpkg")
			args := append([]string{"build", "--kind", tt.kind, "--version", "2.0.1", "--min-server", "0.6.0", "--key", key, "--out", out}, tt.extra...)
			for _, name := range tt.files {
				args = append(args, p.file(name, "nội dung của "+name))
			}
			built := mustRun(t, args...)

			verified := mustRun(t, "verify", "--keys", p.trust(tt.kind+"=k"), out)
			require.Equal(t, tt.kind, value(t, verified, "kind"))
			require.Equal(t, "2.0.1", value(t, verified, "version"))
			// Không có --released-at thì lấy giờ hiện tại.
			require.Equal(t, "2027-01-12T02:00:00Z", value(t, verified, "released_at"))
			require.Equal(t, value(t, built, "manifest_sha256"), value(t, verified, "manifest_sha256"))
			require.Equal(t, value(t, verified, "key_id"), value(t, verified, "verified_key_id"))
			for _, name := range tt.files {
				require.Contains(t, verified, "file="+name+" ")
			}
			if tt.kind == "rules" {
				require.Equal(t, "Luật Windows cơ bản", value(t, verified, "title"))
			}
		})
	}
}

// TestBuildRefusesWhatTheServerWouldRefuse: lỗi phải lộ ra ở máy của bên phát hành,
// và không để lại tệp gói.
func TestBuildRefusesWhatTheServerWouldRefuse(t *testing.T) {
	t.Parallel()
	// huge tạo một tệp thưa: cỡ lớn nhưng không chiếm đĩa. Lệnh từ chối theo cỡ
	// trước khi đọc nội dung nên test vẫn nhanh.
	huge := func(name string, size int64) func(p publisher) []string {
		return func(p publisher) []string {
			path := p.file(name, "")
			require.NoError(p.t, os.Truncate(path, size))
			return []string{path}
		}
	}
	// one trả một tệp nguồn nhỏ tên name.
	one := func(name string) func(p publisher) []string {
		return func(p publisher) []string { return []string{p.file(name, "x")} }
	}
	tests := []struct {
		name   string
		flags  map[string]string // Ghi đè cờ của một gói Agent hợp lệ; rỗng là bỏ cờ.
		files  func(p publisher) []string
		reason packagecontract.Reason // Rỗng nghĩa là lỗi dòng lệnh, chỉ so want.
		want   string
	}{
		{name: "device name", files: one("CON.txt"), reason: packagecontract.ReasonManifest, want: "CON.txt"},
		{name: "name with space", files: one("bo cai.msi"), reason: packagecontract.ReasonManifest, want: "bo cai.msi"},
		{name: "name of the header", files: one("package.manifest"), reason: packagecontract.ReasonManifest},
		{name: "same name from two folders", files: func(p publisher) []string {
			return []string{p.file("a/x.dll", "1"), p.file("b/X.dll", "2")}
		}, reason: packagecontract.ReasonManifest, want: "trùng"},
		{name: "empty file", files: func(p publisher) []string { return []string{p.file("rong", "")} }, reason: packagecontract.ReasonManifest, want: "rỗng"},
		{name: "agent package too large", files: huge("a.bin", 500<<20+1), reason: packagecontract.ReasonTooLarge},
		{name: "rule package too large", flags: map[string]string{"kind": "rules", "name": "x", "title": "x"}, files: huge("rules.json", 20<<20+1), reason: packagecontract.ReasonTooLarge},
		{name: "rule package with other file", flags: map[string]string{"kind": "rules", "name": "x", "title": "x"}, files: one("luat.json"), reason: packagecontract.ReasonManifest, want: "rules.json"},
		{name: "rule package without name", flags: map[string]string{"kind": "rules"}, files: one("rules.json"), reason: packagecontract.ReasonManifest, want: "tên gói"},
		{name: "agent package with name", flags: map[string]string{"name": "x"}, files: one("a"), reason: packagecontract.ReasonManifest},
		{name: "released too far ahead", flags: map[string]string{"released-at": "2027-01-13T02:00:01Z"}, files: one("a"), reason: packagecontract.ReasonManifest, want: "giờ phát hành"},
		{name: "released before 2020", flags: map[string]string{"released-at": "2019-12-31T00:00:00Z"}, files: one("a"), reason: packagecontract.ReasonManifest, want: "2020"},
		{name: "key of another kind", flags: map[string]string{"kind": "content"}, files: one("a"), reason: packagecontract.ReasonWrongKey, want: "agent"},
		{name: "malformed version", flags: map[string]string{"version": "1.1"}, files: one("a"), want: "--version"},
		{name: "malformed server version", flags: map[string]string{"min-server": "v1"}, files: one("a"), want: "--min-server"},
		{name: "malformed release time", flags: map[string]string{"released-at": "12/01/2027"}, files: one("a"), want: "RFC 3339"},
		{name: "unknown kind", flags: map[string]string{"kind": "linux"}, files: one("a"), want: "--kind"},
		{name: "missing server version", flags: map[string]string{"min-server": ""}, files: one("a"), want: "thiếu --min-server"},
		{name: "missing key", flags: map[string]string{"key": ""}, files: one("a"), want: "thiếu --key"},
		{name: "no files", files: func(publisher) []string { return nil }, want: "thiếu tệp"},
		{name: "missing file", files: func(p publisher) []string { return []string{p.path("khong-co")} }, want: "khong-co"},
		{name: "folder as file", files: func(p publisher) []string { return []string{p.dir} }, want: "không phải tệp thường"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := newPublisher(t)
			out := p.path("goi.edrpkg")
			flags := map[string]string{
				"kind": "agent", "version": "1.1.0", "min-server": "0.6.0", "key": p.key("agent", "k"), "out": out,
			}
			// Các ca gói luật cần khoá của gói luật, để không vướng luật "khoá loại khác".
			if tt.flags["kind"] == "rules" {
				flags["key"] = p.key("rules", "k-rules")
			}
			for name, text := range tt.flags {
				flags[name] = text
			}
			args := []string{"build"}
			for name, text := range flags {
				if text != "" {
					args = append(args, "--"+name, text)
				}
			}
			_, _, err := run(append(args, tt.files(p)...)...)
			require.ErrorContains(t, err, tt.want)
			if tt.reason != "" {
				requireReason(t, err, tt.reason)
			}
			require.NoFileExists(t, out)
		})
	}
}

func TestBuildNeverOverwritesAPackage(t *testing.T) {
	t.Parallel()
	p := newPublisher(t)
	out := p.file("goi.edrpkg", "gói gốc")
	_, _, err := run(p.agentArgs(p.key("agent", "k"), out)...)
	require.ErrorContains(t, err, "không ghi đè")
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	require.Equal(t, "gói gốc", string(data))
}

// TestBuildAgainWithTheSameReleaseTimeGivesTheSamePackage: mất tệp gốc thì đóng
// lại được đúng mã nội dung cũ, bằng giờ mà inspect in ra (06.20 mục 4.5).
func TestBuildAgainWithTheSameReleaseTimeGivesTheSamePackage(t *testing.T) {
	t.Parallel()
	p := newPublisher(t)
	key := p.key("agent", "k")
	mustRun(t, p.agentArgs(key, p.path("goc.edrpkg"))...)
	original := mustRun(t, "inspect", p.path("goc.edrpkg"))

	// Ba mươi phút sau, cùng các tệp: có giờ cũ thì ra gói cũ, không có thì ra gói khác.
	later := testNow.Add(30 * time.Minute)
	rebuild := func(out string, extra ...string) string {
		args := slices.Insert(p.agentArgs(key, p.path(out)), 1, extra...)
		var stdout bytes.Buffer
		require.NoError(t, Command(args, later, &stdout, &bytes.Buffer{}))
		return value(t, stdout.String(), "manifest_sha256")
	}
	want := value(t, original, "manifest_sha256")
	require.Equal(t, want, rebuild("a.edrpkg", "--released-at", value(t, original, "released_at")))
	// Cùng thời điểm nhưng viết theo giờ Việt Nam.
	require.Equal(t, want, rebuild("b.edrpkg", "--released-at", "2027-01-12T09:00:00+07:00"))
	require.NotEqual(t, want, rebuild("c.edrpkg"))
}

// TestSignAddsAKeyWithoutRebuilding: chỉ tin một trong hai khoá thì gói vẫn đạt.
func TestSignAddsAKeyWithoutRebuilding(t *testing.T) {
	t.Parallel()
	p := newPublisher(t)
	oldKey, newKey := p.key("agent", "old"), p.key("agent", "new")
	out := p.path("goi.edrpkg")
	mustRun(t, p.agentArgs(oldKey, out)...)
	require.NoError(t, os.Chmod(out, 0o640))
	onlyOld, onlyNew := p.trust("agent=old"), p.trust("agent=new")
	before := mustRun(t, "verify", "--keys", onlyOld, out)
	_, _, err := run("verify", "--keys", onlyNew, out)
	requireReason(t, err, packagecontract.ReasonSignature)

	// Ký qua một liên kết mềm: tệp thật được thay, liên kết vẫn là liên kết.
	link := p.path("moi-nhat.edrpkg")
	require.NoError(t, os.Symlink(out, link))
	signed := mustRun(t, "sign", "--key", newKey, link)
	require.Contains(t, signed, "không kiểm các chữ ký số có sẵn")
	info, err := os.Lstat(link)
	require.NoError(t, err)
	require.Equal(t, os.ModeSymlink, info.Mode().Type())

	for name, keys := range map[string]string{"old": onlyOld, "new": onlyNew} {
		verified := mustRun(t, "verify", "--keys", keys, out)
		require.Equal(t, value(t, before, "manifest_sha256"), value(t, verified, "manifest_sha256"), name)
		require.Equal(t, 1, strings.Count(verified, "verified_key_id="), name)
		require.Equal(t, 2, strings.Count(verified, "\nkey_id="), name)
	}
	require.Equal(t, 2, strings.Count(mustRun(t, "verify", "--keys", p.trust("agent=old", "agent=new"), out), "verified_key_id="))
	info, err = os.Stat(out)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o640), info.Mode().Perm(), "ký thêm không được đổi quyền của tệp")
}

func TestSignLeavesThePackageAloneWhenItFails(t *testing.T) {
	t.Parallel()
	p := newPublisher(t)
	agentKey, otherAgentKey, rulesKey := p.key("agent", "k"), p.key("agent", "k2"), p.key("rules", "k-rules")
	good := p.path("goi.edrpkg")
	mustRun(t, p.agentArgs(agentKey, good)...)
	data, err := os.ReadFile(good)
	require.NoError(t, err)
	// broken: gói có byte cuối của nội dung bị đổi. short: gói bị cắt một byte.
	broken := slices.Clone(data)
	broken[len(broken)-1] ^= 1

	tests := []struct {
		name   string
		data   []byte
		key    string
		reason packagecontract.Reason // Rỗng nghĩa là chỉ so want.
		want   string
	}{
		{name: "key already used", data: data, key: agentKey, want: "đã có chữ ký số"},
		{name: "key of another kind", data: data, key: rulesKey, reason: packagecontract.ReasonWrongKey},
		{name: "broken content", data: broken, key: otherAgentKey, reason: packagecontract.ReasonHashMismatch},
		{name: "cut off content", data: data[:len(data)-1], key: otherAgentKey, reason: packagecontract.ReasonSizeMismatch},
		{name: "not a package", data: []byte("zip"), key: otherAgentKey, reason: packagecontract.ReasonFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "goi.edrpkg")
			require.NoError(t, os.WriteFile(path, tt.data, 0o600))
			_, _, err := run("sign", "--key", tt.key, path)
			require.ErrorContains(t, err, tt.want)
			if tt.reason != "" {
				requireReason(t, err, tt.reason)
			}
			after, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, tt.data, after)
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			require.Len(t, entries, 1, "không được để lại tệp tạm")
		})
	}
}

func TestInspectShowsThePackageButSaysItIsUnchecked(t *testing.T) {
	t.Parallel()
	p := newPublisher(t)
	out := p.path("goi.edrpkg")
	mustRun(t, p.agentArgs(p.key("agent", "k"), out)...)
	shown := mustRun(t, "inspect", out)
	require.Contains(t, shown, "Chưa kiểm chữ ký số")
	require.NotContains(t, shown, "verified_key_id")
	require.Equal(t, "2", value(t, shown, "files"))
	require.Equal(t, "0.6.0", value(t, shown, "min_server_version"))
	// Tên tệp khoá công khai chính là mã khoá, để người ký đối chiếu với trang.
	require.FileExists(t, p.path("k/"+value(t, shown, "key_id")+".pem"))

	_, _, err := run("inspect", p.file("khac.zip", "PK"))
	requireReason(t, err, packagecontract.ReasonFormat)
}

func TestVerifyGivesTheServerReasons(t *testing.T) {
	t.Parallel()
	p := newPublisher(t)
	key := p.key("agent", "k")
	p.key("agent", "stranger")
	good := p.path("goi.edrpkg")
	mustRun(t, p.agentArgs(key, good)...)
	data, err := os.ReadFile(good)
	require.NoError(t, err)
	flipped := slices.Clone(data)
	flipped[len(flipped)-1] ^= 1

	tests := []struct {
		name   string
		data   []byte
		keys   string
		reason packagecontract.Reason
	}{
		{name: "no keys", data: data, keys: p.trust(), reason: packagecontract.ReasonSignature},
		{name: "unknown key", data: data, keys: p.trust("agent=stranger"), reason: packagecontract.ReasonSignature},
		{name: "key in the folder of another kind", data: data, keys: p.trust("rules=k"), reason: packagecontract.ReasonWrongKey},
		{name: "content changed", data: flipped, keys: p.trust("agent=k"), reason: packagecontract.ReasonHashMismatch},
		{name: "one byte missing", data: data[:len(data)-1], keys: p.trust("agent=k"), reason: packagecontract.ReasonSizeMismatch},
		{name: "one byte left over", data: append(slices.Clone(data), 0), keys: p.trust("agent=k"), reason: packagecontract.ReasonSizeMismatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "goi.edrpkg")
			require.NoError(t, os.WriteFile(path, tt.data, 0o600))
			stdout, _, err := run("verify", "--keys", tt.keys, path)
			requireReason(t, err, tt.reason)
			require.Empty(t, stdout, "gói không đạt thì không in thông tin như thể đã tin")
		})
	}

	// Gói phát hành ở tương lai so với đồng hồ của máy đang kiểm.
	err = Command([]string{"verify", "--keys", p.trust("agent=k"), good}, testNow.Add(-25*time.Hour), &bytes.Buffer{}, &bytes.Buffer{})
	requireReason(t, err, packagecontract.ReasonManifest)
}

func TestVerifyNamesIgnoredKeyFiles(t *testing.T) {
	t.Parallel()
	p := newPublisher(t)
	out := p.path("goi.edrpkg")
	mustRun(t, p.agentArgs(p.key("agent", "k"), out)...)
	keys := p.trust("agent=k")
	require.NoError(t, os.WriteFile(filepath.Join(keys, "agent", "hong.pem"), []byte("x"), 0o600))
	_, stderr, err := run("verify", "--keys", keys, out)
	require.NoError(t, err)
	require.Contains(t, stderr, "agent/hong.pem")
}

func TestCommandExplainsWrongUsage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "nothing", want: "dùng:"},
		{name: "help", args: []string{"build", "-h"}, want: "dùng:"},
		{name: "unknown command", args: []string{"xoa"}, want: `"xoa"`},
		{name: "unknown flag", args: []string{"inspect", "--force", "a"}, want: "force"},
		{name: "flag after the package", args: []string{"sign", "--key", "k", "a.edrpkg", "--key", "k2"}, want: "đứng sau mọi cờ"},
		{name: "no package", args: []string{"inspect"}, want: "đúng một tệp gói"},
		{name: "verify without keys", args: []string{"verify", "a.edrpkg"}, want: "thiếu --keys"},
		{name: "keygen without folder", args: []string{"keygen", "--kind", "agent"}, want: "thiếu --out"},
		{name: "keygen with extra argument", args: []string{"keygen", "--kind", "agent", "--out", "x", "y"}, want: "thừa tham số"},
		{name: "keygen of unknown kind", args: []string{"keygen", "--kind", "linux", "--out", "x"}, want: "--kind"},
		{name: "verify with missing key folder", args: []string{"verify", "--keys", "khong-co", "a.edrpkg"}, want: "khong-co"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := run(tt.args...)
			require.ErrorContains(t, err, tt.want)
		})
	}
}
