package updateservice_test

// Soát kho (06.20 mục 7.1 và 7.4): kho trên đĩa và database lệch nhau thì tự khớp lại, và lượt
// soát không bao giờ động vào thứ nó không biết là của ai. Test nhờ dịch vụ soát ngay bằng
// Sweep thay vì chờ một phút, và điều khiển đồng hồ của dịch vụ.

import (
	"crypto/ecdsa"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Viết ngắn cho các tình trạng dùng nhiều trong tệp này.
const (
	available = updatev1.PackageState_PACKAGE_STATE_AVAILABLE
	missing   = updatev1.PackageState_PACKAGE_STATE_MISSING
	removing  = updatev1.PackageState_PACKAGE_STATE_REMOVING
)

// clock là đồng hồ của dịch vụ mà test tự vặn.
type clock struct{ nanos atomic.Int64 }

// newClock trả đồng hồ đang chỉ giờ thật.
func newClock() *clock {
	c := &clock{}
	c.nanos.Store(time.Now().UnixNano())
	return c
}

// now là giờ mà dịch vụ thấy.
func (c *clock) now() time.Time { return time.Unix(0, c.nanos.Load()) }

// add vặn đồng hồ đi d; âm là vặn lùi.
func (c *clock) add(d time.Duration) { c.nanos.Add(int64(d)) }

// at là đường dẫn thật của name trong kho.
func (l *lab) at(name string) string { return filepath.Join(l.storeDir, name) }

// put ghi các tệp vào thư mục dir của kho như người vận hành chép vào.
func (l *lab) put(t *testing.T, dir string, files ...part) {
	t.Helper()
	require.NoError(t, os.MkdirAll(l.at(dir), 0o755)) // #nosec G301 -- quyền thường thấy của một bản chép tay
	for _, f := range files {
		require.NoError(t, os.WriteFile(filepath.Join(l.at(dir), f.name), f.data, 0o644)) // #nosec G306 -- như trên
	}
}

// unpack trả các tệp mà gói file có trong kho: package.manifest trước, rồi tới từng tệp.
func (d draft) unpack(file []byte) []part {
	header := len(file) - len(d.content)
	out := []part{{packagecontract.ManifestFileName, file[:header]}}
	rest := d.content
	for _, f := range d.manifest.Files {
		out = append(out, part{f.Name, rest[:f.Size]})
		rest = rest[f.Size:]
	}
	return out
}

// agentPackage dựng một gói Agent nhỏ hai tệp, nội dung khác nhau theo seed. Trả gói và tệp
// .edrpkg đã ký.
func agentPackage(t *testing.T, version string, seed byte, key *ecdsa.PrivateKey) (draft, []byte) {
	t.Helper()
	d := newDraft(t, packagecontract.KindAgent, version, part{"edr-agent.msi", noise(seed, 3000)}, part{"edrdrv.sys", noise(seed+100, 500)})
	return d, d.sign(t, key)
}

// states trả tình trạng của mọi gói mà trang thấy, theo "<loại số>/<phiên bản>" rút gọn thành
// phiên bản, vì mỗi test chỉ dùng một loại.
func (i importer) states(t *testing.T) map[string]updatev1.PackageState {
	t.Helper()
	out := map[string]updatev1.PackageState{}
	for _, p := range i.livePackages(t) {
		require.NotContains(t, out, p.GetVersion(), "hai gói sống cùng phiên bản")
		out[p.GetVersion()] = p.GetState()
	}
	return out
}

// TestLostVolumeComesBack (06.20 mục 15, ca 5a và 27): kho mất cả thư mục khi dịch vụ đang chạy
// thì gói thành "Thiếu tệp" ở lượt soát kế tiếp. Gắn lại volume là dùng được ngay; hoặc nhập lại
// đúng tệp cũ, và đang gửi dở thì gói vẫn là "Thiếu tệp".
func TestLostVolumeComesBack(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	service := l.start(t, serving{})
	i := newImporter(service.client)
	big := newDraft(t, packagecontract.KindAgent, "1.0.0", twoParts()...).sign(t, key)
	_, small := agentPackage(t, "1.1.0", 1, key)
	i.store(t, big)
	i.store(t, small)
	before := l.tree(t)

	away := l.at(".mat") // Đổi tên như khi volume bị gỡ; tên này lượt soát không nhìn tới.
	require.NoError(t, os.Rename(l.at("agent"), away))
	service.sweep(t)
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": missing, "1.1.0": missing}, i.states(t))
	rows := l.audit(t, "package.missing")
	require.Len(t, rows, 2)
	require.Equal(t, []string{"system", "update-service", "success", "package"}, []string{rows[0].ActorType, rows[0].ActorID, rows[0].Outcome, rows[0].ObjectType})
	require.Equal(t, "package.manifest", rows[0].Details["detail"])
	service.sweep(t)
	require.Len(t, l.audit(t, "package.missing"), 2, "tình trạng không đổi thì không ghi thêm")

	require.NoError(t, os.Rename(away, l.at("agent")))
	service.sweep(t)
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available, "1.1.0": available}, i.states(t))
	require.Len(t, l.audit(t, "package.recover"), 2)
	require.Equal(t, before, l.tree(t))

	require.NoError(t, os.RemoveAll(l.at("agent")))
	service.sweep(t)
	u := i.begin(t, len(big))
	_, err := i.append(t, u.GetUploadId(), big, 0)
	require.NoError(t, err)
	require.EqualValues(t, partBytes, i.settled(t, u.GetUploadId()).GetReceivedBytes())
	service.sweep(t)
	require.Equal(t, missing, i.states(t)["1.0.0"], "đang gửi dở thì chưa dùng được")
	_, err = i.append(t, u.GetUploadId(), big, partBytes)
	require.NoError(t, err)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, i.settled(t, u.GetUploadId()).GetState())
	i.store(t, small)
	l.requireTree(t, before)
	service.sweep(t)
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available, "1.1.0": available}, i.states(t))
}

// TestUnreadableFileIsReplacedByReimport (06.20 mục 15, ca 5a): một tệp trong kho luôn báo lỗi
// khi đọc, mà cỡ vẫn đúng nên lượt soát không thấy. Nhập lại đúng gói phải lộ ra và thay nó, cả
// với gói vừa một phần.
func TestUnreadableFileIsReplacedByReimport(t *testing.T) {
	t.Parallel()
	for name, size := range map[string]int{"gói nhiều phần": 5 * mib, "gói 300 KB": 300 << 10} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			key := l.signingKey(t, "agent/k1.pem")
			service := l.start(t, serving{})
			i := newImporter(service.client)
			file := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", noise(1, size)}).sign(t, key)
			i.store(t, file)
			before := l.tree(t)
			require.NoError(t, os.Chmod(l.at("agent/1.0.0/a.bin"), 0)) // Mở ra là EACCES, như sector hỏng là EIO.
			service.sweep(t)
			require.Equal(t, available, i.states(t)["1.0.0"])

			i.store(t, file)
			l.requireTree(t, before)
			service.sweep(t)
			require.Equal(t, available, i.states(t)["1.0.0"])
			if size > partBytes { // Gói vừa một phần đã nằm đủ ở server nên thay luôn, không qua "Thiếu tệp".
				require.Equal(t, "a.bin", l.audit(t, "package.missing")[0].Details["detail"])
			}
		})
	}
}

// TestIdleUploadExpires (06.20 mục 15, ca 10): lượt đứng yên 2 giờ tự hết hạn, trả lại chỗ trên
// đĩa, để lại một bản ghi kiểm toán đứng tên người mở, và nhường chỗ cho lượt mới. Người khác
// bấm nhập đúng lúc đó cũng không phải chờ lượt soát.
func TestIdleUploadExpires(t *testing.T) {
	t.Parallel()
	for name, openNew := range map[string]bool{"lượt soát thấy": false, "người khác mở lượt mới": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			file := newDraft(t, packagecontract.KindAgent, "1.0.0", twoParts()...).sign(t, l.signingKey(t, "agent/k1.pem"))
			hands := newClock()
			service := l.start(t, serving{now: hands.now})
			i, other := newImporter(service.client), newImporter(service.client)
			id := i.begin(t, len(file)).GetUploadId()
			hands.add(119 * time.Minute)
			_, err := i.append(t, id, file, 0)
			require.NoError(t, err)
			hands.add(119 * time.Minute) // Tính từ phần gần nhất, không phải từ lúc mở.
			service.sweep(t)
			require.Equal(t, updatev1.UploadState_UPLOAD_STATE_RECEIVING, i.settled(t, id).GetState())
			require.Len(t, l.tree(t), 3, "phần đang nhận không bị dọn")

			hands.add(-24 * time.Hour) // Đồng hồ nhảy lùi không làm gì hết hạn.
			service.sweep(t)
			require.Equal(t, updatev1.UploadState_UPLOAD_STATE_RECEIVING, i.settled(t, id).GetState())
			hands.add(24*time.Hour + 2*time.Minute)
			if openNew {
				other.begin(t, len(file))
			} else {
				service.sweep(t)
			}
			require.Equal(t, updatev1.UploadState_UPLOAD_STATE_EXPIRED, i.settled(t, id).GetState())
			require.Empty(t, l.tree(t), "phần dở phải bị xoá")
			rows := l.audit(t, "package.import")
			require.Len(t, rows, 1)
			require.Equal(t, []string{"failure", "UPLOAD_EXPIRED", i.actor.GetUserId(), id}, []string{rows[0].Outcome, rows[0].Reason, rows[0].ActorID, rows[0].ObjectID})
			_, err = i.append(t, id, file, partBytes)
			require.Equal(t, contract.ReasonUploadClosed, rpcerr.Reason(err))
		})
	}
}

// TestFinishedUploadsAreForgottenAfterThirtyDays (06.20 mục 11.1): dòng của lượt đã kết thúc bị
// xoá sau 30 ngày; gói đã nhập, kiểm toán và lượt đang chạy thì không.
func TestFinishedUploadsAreForgottenAfterThirtyDays(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	_, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
	hands := newClock()
	service := l.start(t, serving{now: hands.now})
	i := newImporter(service.client)
	i.store(t, file)
	count := func() (n int) {
		require.NoError(t, l.admin.QueryRowContext(t.Context(), `SELECT count(*) FROM package_upload`).Scan(&n))
		return n
	}
	hands.add(30*24*time.Hour - time.Minute)
	i.begin(t, 100)
	service.sweep(t)
	require.Equal(t, 2, count())
	hands.add(2 * time.Minute)
	service.sweep(t)
	require.Equal(t, 1, count(), "lượt đang nhận ở lại")
	require.Equal(t, available, i.states(t)["1.0.0"])
	require.Len(t, l.audit(t, "package.import"), 1)
}

// TestOperatorCopiesAPackageFileByFile (06.20 mục 15, ca 16d): người vận hành chép một gói vào
// kho trong khi dịch vụ đang chạy, và lượt soát chạy sau mỗi tệp, kể cả khi một tệp mới chép
// được một nửa. Không tệp nào bị dời hay xoá; đủ tệp thì gói trở lại.
func TestOperatorCopiesAPackageFileByFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string // Tên ca.
		row  bool   // Gói đang có dòng và thiếu tệp; false là database không biết gói này.
		dir  string // Chỗ chép vào. %s được thay bằng mã gói, hoặc một mã lạ khi không có dòng.
	}{
		{name: "không có dòng, chỗ Agent tải", dir: "agent/1.0.0"},
		{name: "không có dòng, trong .locked", dir: ".locked/%s"},
		{name: "đang thiếu tệp, chỗ Agent tải", row: true, dir: "agent/1.0.0"},
		{name: "đang thiếu tệp, trong .locked", row: true, dir: ".locked/%s"},
	}
	for _, tt := range tests {
		for order, reverse := range map[string]bool{"package.manifest trước": false, "package.manifest sau cùng": true} {
			t.Run(tt.name+", "+order, func(t *testing.T) {
				t.Parallel()
				l := newLab(t)
				d, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
				service := l.start(t, serving{})
				i := newImporter(service.client)
				id := uuid.NewString()
				if tt.row {
					id = i.store(t, file).GetPackageId()
					require.NoError(t, os.RemoveAll(l.at("agent")))
					service.sweep(t)
				}
				dir := tt.dir
				if strings.Contains(dir, "%s") {
					dir = fmt.Sprintf(dir, id)
				}
				files := d.unpack(file)
				if reverse {
					files = []part{files[2], files[1], files[0]}
				}
				copied := map[string]string{} // Những gì người vận hành đã chép xong tới lúc này.
				for n, f := range files {
					half := part{f.name, f.data[:len(f.data)/2]}
					l.put(t, dir, half)
					copied[filepath.Join(dir, f.name)] = hexSum(half.data)
					service.sweep(t)
					require.Equal(t, copied, l.tree(t), "%s mới chép được một nửa", f.name)
					l.put(t, dir, f)
					copied[filepath.Join(dir, f.name)] = hexSum(f.data)
					service.sweep(t)
					if n < len(files)-1 {
						require.Equal(t, copied, l.tree(t), "vừa chép xong %s", f.name)
						require.NotContains(t, []updatev1.PackageState{available}, i.states(t)["1.0.0"])
					}
				}
				require.Equal(t, contents("agent/1.0.0", files[map[bool]int{false: 0, true: 2}[reverse]].data, d.unpack(file)[1:]...), l.tree(t))
				live := i.livePackages(t)
				require.Len(t, live, 1)
				require.Equal(t, available, live[0].GetState())
				info, err := os.Stat(l.at("agent/1.0.0/edr-agent.msi"))
				require.NoError(t, err)
				require.Equal(t, releasedAt, info.ModTime().UTC(), "Last-Modified phải như khi nhập, để Agent tải tiếp được")
				require.Zero(t, service.gauge(t, "edr_update_unowned_dirs"))
				if tt.row {
					require.Equal(t, id, live[0].GetPackageId())
					require.Len(t, l.audit(t, "package.recover"), 1)
					require.Empty(t, l.audit(t, "package.adopt"))
				} else {
					require.Equal(t, "Hệ thống", live[0].GetImportedByName())
					require.Len(t, l.audit(t, "package.adopt"), 1)
				}
			})
		}
	}
}

// TestDamagedCopyWaitsForTheOperator (06.20 mục 7.4): gói chép vào mà một tệp sai nội dung thì
// không được nhận, không bị xoá, và được đếm vào số đo. Người vận hành chép lại tệp đó thì gói
// trở lại.
func TestDamagedCopyWaitsForTheOperator(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	d, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
	service := l.start(t, serving{})
	i := newImporter(service.client)
	files := d.unpack(file)
	l.put(t, "agent/1.0.0", files...)
	l.put(t, "agent/1.0.0", part{"edrdrv.sys", noise(9, 500)}) // Đúng cỡ, sai nội dung.
	before := l.tree(t)
	for range 2 {
		service.sweep(t)
		require.Equal(t, before, l.tree(t))
		require.Empty(t, i.livePackages(t))
		require.InDelta(t, 1, service.gauge(t, "edr_update_unowned_dirs"), 0)
	}
	l.put(t, "agent/1.0.0", files[2])
	service.sweep(t)
	require.Equal(t, available, i.states(t)["1.0.0"])
	require.Zero(t, service.gauge(t, "edr_update_unowned_dirs"))
}

// TestTwoCopiesOfOnePackage (06.20 mục 7.1): volume được chép đè từ một bản cũ nên gói có thư
// mục ở hai chỗ. Bản đủ tệp được giữ và về chỗ Agent tải; không bản nào đủ thì không động vào gì.
// Bản còn thiếu tệp ở .locked luôn được để yên, vì nó có thể đang được chép vào.
func TestTwoCopiesOfOnePackage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string // Tên ca.
		home, locked bool   // Bản ở chỗ Agent tải và bản ở .locked/<package_id> có đủ tệp không.
		want         updatev1.PackageState
	}{
		{name: "cả hai đủ", home: true, locked: true, want: available},
		{name: "chỉ bản ở chỗ Agent tải đủ", home: true, want: available},
		{name: "chỉ bản ở .locked đủ", locked: true, want: available},
		{name: "không bản nào đủ", want: missing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			d, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
			service := l.start(t, serving{})
			i := newImporter(service.client)
			id := i.store(t, file).GetPackageId()
			whole := l.tree(t)
			l.put(t, ".locked/"+id, d.unpack(file)...)
			for dir, full := range map[string]bool{"agent/1.0.0": tt.home, ".locked/" + id: tt.locked} {
				if !full {
					require.NoError(t, os.Remove(filepath.Join(l.at(dir), "edrdrv.sys")))
				}
			}
			if !tt.locked {
				whole = l.tree(t)
			}
			service.sweep(t)
			require.Equal(t, whole, l.tree(t))
			require.Equal(t, tt.want, i.states(t)["1.0.0"])
		})
	}
}

// TestSecondCopyOfAUsablePackageIsLeftUntilWhole (06.20 mục 7.1): volume từ bản sao lưu được chép
// vào khi dịch vụ đang chạy, và lúc sao lưu thì gói đang ở .locked. Không tệp nào bị dời khi còn
// chép dở, để lệnh chép không lỗi; chép xong thì chỉ còn một bản, ở chỗ Agent tải.
func TestSecondCopyOfAUsablePackageIsLeftUntilWhole(t *testing.T) {
	t.Parallel()
	for name, reverse := range map[string]bool{"package.manifest trước": false, "package.manifest sau cùng": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			d, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
			service := l.start(t, serving{})
			i := newImporter(service.client)
			dir := ".locked/" + i.store(t, file).GetPackageId()
			stored := l.tree(t)
			files := d.unpack(file)
			if reverse {
				slices.Reverse(files)
			}
			for n, f := range files {
				l.put(t, dir, f)
				before := l.tree(t)
				service.sweep(t)
				require.Equal(t, available, i.states(t)["1.0.0"])
				if n < len(files)-1 {
					require.Equal(t, before, l.tree(t), "vừa chép xong %s", f.name)
					require.InDelta(t, 1, service.gauge(t, "edr_update_unowned_dirs"), 0, "người vận hành phải thấy bản chép dở")
				}
			}
			require.Equal(t, stored, l.tree(t))
			require.Zero(t, service.gauge(t, "edr_update_unowned_dirs"))
			info, err := os.Stat(l.at("agent/1.0.0/edr-agent.msi"))
			require.NoError(t, err)
			require.Equal(t, releasedAt, info.ModTime().UTC(), "Last-Modified phải như khi nhập, để Agent tải tiếp được")
			require.Empty(t, l.audit(t, "package.recover"), "gói chưa từng bị báo là thiếu tệp")
		})
	}
}

// TestPackageReturnsFromTheTrash (06.20 mục 7.1): dịch vụ chết sau khi dời gói sang .trash mà chưa
// commit, và không còn lượt nào để làm nốt. Dòng của gói vẫn sống nên thư mục phải trở về, chứ
// không bị dọn cùng .trash.
func TestPackageReturnsFromTheTrash(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	_, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
	service := l.start(t, serving{})
	i := newImporter(service.client)
	id := i.store(t, file).GetPackageId()
	before := l.tree(t)
	l.put(t, ".trash")
	require.NoError(t, os.Rename(l.at("agent/1.0.0"), l.at(".trash/"+id)))
	service.sweep(t)
	require.Equal(t, before, l.tree(t))
	require.Equal(t, available, i.states(t)["1.0.0"])
	require.Empty(t, l.audit(t, "package.recover"), "gói chưa từng bị báo là thiếu tệp")
}

// TestSweepLearnsSignaturesFromTheFile (06.20 mục 7.4): gói trong kho có thêm một chữ ký số mà
// dòng chưa biết, ví dụ database vừa được khôi phục về trước lúc ký thêm.
func TestSweepLearnsSignaturesFromTheFile(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	k1, k2 := l.signingKey(t, "agent/k1.pem"), l.signingKey(t, "agent/k2.pem")
	service := l.start(t, serving{})
	i := newImporter(service.client)
	d, file := agentPackage(t, "1.0.0", 1, k1)
	i.store(t, file)
	l.put(t, "agent/1.0.0", d.unpack(d.sign(t, k1, k2))[0])
	service.sweep(t)
	require.Len(t, i.livePackages(t)[0].GetKeyIds(), 2)
	require.Empty(t, l.audit(t, "package.recover"), "tình trạng không đổi")
}

// TestStartupTellsTheTruthBeforeServing (06.20 mục 7.4, bước 1): dịch vụ vừa mở cổng là trang
// đã thấy đúng tình trạng, và thư mục không khoá nào đang tin đã ký đã rời chỗ Agent tải.
func TestStartupTellsTheTruthBeforeServing(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	stranger := newLab(t).signingKey(t, "agent/la.pem")
	first := l.start(t, serving{})
	_, file := agentPackage(t, "1.0.0", 1, key)
	newImporter(first.client).store(t, file)
	first.stop()
	require.NoError(t, os.Remove(l.at("agent/1.0.0/edrdrv.sys")))
	fake, signed := agentPackage(t, "1.1.0", 2, stranger)
	l.put(t, "agent/1.1.0", fake.unpack(signed)...)

	second := l.start(t, serving{}) // Không nhờ soát: chỉ có phần chạy trước khi mở cổng.
	require.NoDirExists(t, l.at("agent/1.1.0"))
	i := newImporter(second.client)
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": missing}, i.states(t))
	second.sweep(t)
	require.InDelta(t, 1, second.gauge(t, "edr_update_unowned_dirs"), 0)
	require.Len(t, l.tree(t), 2+3, "gói lạ nằm trong .locked, không bị xoá")
}

// TestOneBadPackageDoesNotStopTheSweep: một gói không đọc được thì giữ nguyên tình trạng, và
// các gói đứng sau nó vẫn được soát.
func TestOneBadPackageDoesNotStopTheSweep(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	service := l.start(t, serving{})
	i := newImporter(service.client)
	for n, version := range []string{"1.0.0", "1.1.0"} {
		_, file := agentPackage(t, version, byte(n), key)
		i.store(t, file)
	}
	require.NoError(t, os.Chmod(l.at("agent/1.0.0"), 0)) // Gói nhập trước nên được soát trước.
	t.Cleanup(func() { _ = os.Chmod(l.at("agent/1.0.0"), 0o700) })
	require.NoError(t, os.RemoveAll(l.at("agent/1.1.0")))
	require.NoError(t, os.MkdirAll(l.at("agent/khong-phai-goi"), 0))
	other, file := agentPackage(t, "1.2.0", 7, key)
	l.put(t, "agent/1.2.0", other.unpack(file)...)
	service.sweep(t)
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available, "1.1.0": missing, "1.2.0": available}, i.states(t))
}

// TestUnknownDirectoryDoesNotBlockImport: chỗ đích của gói đang có một thứ lạ hoặc không đọc
// được. Gói vẫn vào kho, và thứ lạ được cất đi chứ không bị xoá.
func TestUnknownDirectoryDoesNotBlockImport(t *testing.T) {
	t.Parallel()
	const target = "agent/1.0.0"
	tests := []struct {
		name  string                                                   // Tên ca.
		place func(t *testing.T, l *lab, files []part)                 // Đặt thứ lạ vào chỗ đích; files là các tệp của chính gói sắp nhập.
		keep  func(t *testing.T, l *lab, files []part) map[string]bool // Mã băm phải còn trong kho; nil là không cần giữ gì.
	}{
		{name: "thư mục trống", place: func(t *testing.T, l *lab, _ []part) { l.put(t, target) }},
		{name: "một tệp thay vì thư mục", place: func(t *testing.T, l *lab, _ []part) {
			l.put(t, "agent")
			require.NoError(t, os.WriteFile(l.at(target), []byte("ghi chú"), 0o600))
		}, keep: func(*testing.T, *lab, []part) map[string]bool {
			return map[string]bool{hexSum([]byte("ghi chú")): true}
		}},
		{name: "phần đầu là rác", place: func(t *testing.T, l *lab, _ []part) {
			l.put(t, target, part{packagecontract.ManifestFileName, []byte("rác")}, part{"b.bin", []byte("của ai đó")})
		}, keep: func(*testing.T, *lab, []part) map[string]bool {
			return map[string]bool{hexSum([]byte("rác")): true, hexSum([]byte("của ai đó")): true}
		}},
		{name: "gói ký bằng khoá lạ", place: func(t *testing.T, l *lab, _ []part) {
			d, file := agentPackage(t, "1.0.0", 5, newLab(t).signingKey(t, "agent/la.pem"))
			l.put(t, target, d.unpack(file)...)
		}, keep: func(*testing.T, *lab, []part) map[string]bool { return map[string]bool{hexSum(noise(5, 3000)): true} }},
		{name: "thư mục không vào được", place: func(t *testing.T, l *lab, _ []part) {
			l.put(t, target, part{"b.bin", []byte("của ai đó")})
			require.NoError(t, os.Chmod(l.at(target), 0))
		}, keep: func(*testing.T, *lab, []part) map[string]bool {
			return map[string]bool{hexSum([]byte("của ai đó")): true}
		}},
		{name: "chính gói này mới chép được một nửa", place: func(t *testing.T, l *lab, files []part) { l.put(t, target, files[:2]...) }},
		{name: "chính gói này mà một tệp sai", place: func(t *testing.T, l *lab, files []part) {
			l.put(t, target, files...)
			l.put(t, target, part{"edrdrv.sys", noise(9, 500)})
		}, keep: func(*testing.T, *lab, []part) map[string]bool { return map[string]bool{hexSum(noise(9, 500)): true} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			d, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
			service := l.start(t, serving{})
			i := newImporter(service.client)
			tt.place(t, l, d.unpack(file))
			i.store(t, file)
			require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available}, i.states(t))
			l.verify(t, target)
			left := map[string]bool{}
			for name, sum := range l.tree(t) {
				if !strings.HasPrefix(name, target) {
					left[sum] = true
				}
			}
			if tt.keep != nil {
				for sum := range tt.keep(t, l, d.unpack(file)) {
					require.Contains(t, left, sum, "thứ không phải của dịch vụ thì không được xoá")
				}
			}
			service.sweep(t)
			require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available}, i.states(t))
		})
	}
}

// TestImportOverAnUnknownCopyOfAPackage: chỗ đích đang có một gói đúng, đủ tệp, mà database
// không biết. Nó được nhận lại trước; nhập đúng gói đó thì vẫn chỉ có một gói, còn nhập nội dung
// khác cùng phiên bản thì bị từ chối như thể gói kia chưa từng mất dòng.
func TestImportOverAnUnknownCopyOfAPackage(t *testing.T) {
	t.Parallel()
	for name, same := range map[string]bool{"cùng nội dung": true, "nội dung khác": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			key := l.signingKey(t, "agent/k1.pem")
			d, file := agentPackage(t, "1.0.0", 1, key)
			i := newImporter(l.serve(t, serving{}))
			l.put(t, "agent/1.0.0", d.unpack(file)...)
			before := l.tree(t)
			if same {
				i.store(t, file)
			} else {
				_, other := agentPackage(t, "1.0.0", 2, key)
				i.refuse(t, other, contract.ReasonVersionReused)
			}
			l.requireTree(t, before)
			require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available}, i.states(t))
			require.Len(t, l.audit(t, "package.adopt"), 1)
		})
	}
}

// TestFailedUploadIsNotTakenBack (06.20 mục 15, ca 24b): PostgreSQL từ chối dữ liệu sau khi gói
// đã tới chỗ Agent tải. Lượt đã báo hỏng thì gói phải rời kho, và lượt soát sau không được nhận
// nó lại như một thư mục không có dòng, kể cả khi database đã hết từ chối.
func TestFailedUploadIsNotTakenBack(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	_, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
	service := l.start(t, serving{})
	i := newImporter(service.client)
	_, err := l.admin.ExecContext(t.Context(), `ALTER TABLE package ADD CONSTRAINT chan CHECK (false) NOT VALID`)
	require.NoError(t, err)
	i.refuse(t, file, contract.ReasonStoreFailed)
	_, err = l.admin.ExecContext(t.Context(), `ALTER TABLE package DROP CONSTRAINT chan`)
	require.NoError(t, err)
	service.sweep(t)
	require.Empty(t, l.tree(t))
	require.Empty(t, i.livePackages(t))
	i.store(t, file)
}

// snapshot chép database của lab ra một bản sao lưu và trả tên bản đó. Dịch vụ có thể đang chạy
// nhưng phải đang rảnh.
func (l *lab) snapshot(t *testing.T) string {
	t.Helper()
	return snapshotDatabase(t, l.database, "update_service_migration", l.runtime, l.admin)
}

// restore thay database của lab bằng bản sao lưu name, giữ nguyên tên để dịch vụ đang chạy nối
// lại được.
func (l *lab) restore(t *testing.T, name string) {
	t.Helper()
	restoreDatabase(t, name, l.database, "update_service_migration", l.runtime, l.admin)
}

// snapshotDatabase chép database ra một bản sao lưu và trả tên bản đó. owner là role migration của
// dịch vụ, pools là các pool của test đang nối vào database.
func snapshotDatabase(t *testing.T, database, owner string, pools ...*sql.DB) string {
	t.Helper()
	name := "backup_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	copyDatabase(t, database, name, owner, pools)
	return name
}

// restoreDatabase thay database bằng bản sao lưu backup. Tham số như snapshotDatabase.
func restoreDatabase(t *testing.T, backup, database, owner string, pools ...*sql.DB) {
	t.Helper()
	disconnect(pools)
	_, err := serverDB.ExecContext(t.Context(), "DROP DATABASE "+database+" WITH (FORCE)")
	require.NoError(t, err)
	copyDatabase(t, backup, database, owner, pools)
}

// copyDatabase chép database from thành to. PostgreSQL đòi không ai đang nối vào from.
func copyDatabase(t *testing.T, from, to, owner string, pools []*sql.DB) {
	t.Helper()
	disconnect(pools)
	_, err := serverDB.ExecContext(t.Context(), "CREATE DATABASE "+to+" TEMPLATE "+from+" OWNER "+owner)
	require.NoError(t, err)
}

// disconnect đóng các kết nối đang rảnh trong pools, là pool của dịch vụ và của test.
func disconnect(pools []*sql.DB) {
	for _, db := range pools {
		db.SetMaxIdleConns(0) // Đóng ngay các kết nối đang rảnh; từ đây mỗi câu mở một kết nối mới.
	}
}

// honest trả hàm kiểm mỗi danh sách sắp gửi cho Agent Management: có đúng các gói Agent đang đủ tệp trong
// kho, không thừa gói thiếu tệp, không sót gói còn tệp. Sót một gói là Agent Management quên một phiên bản
// có thể đang là đích.
func (l *lab) honest(t *testing.T) func([]*am.CatalogPackage) {
	return func(sent []*am.CatalogPackage) {
		t.Helper()
		var names, dirs []string
		for _, p := range sent {
			names = append(names, p.GetVersion())
			l.verify(t, "agent/"+p.GetVersion()) // Băm lại mọi tệp.
		}
		entries, err := os.ReadDir(l.at("agent"))
		if !errors.Is(err, os.ErrNotExist) {
			require.NoError(t, err)
		}
		for _, entry := range entries {
			dirs = append(dirs, entry.Name())
		}
		require.ElementsMatch(t, dirs, names)
	}
}

// TestRestoredDatabaseMatchesTheStore (06.20 mục 15, ca 21): khôi phục database về một lúc
// trước đó, khi dịch vụ đang dừng và khi đang chạy. Không gói nào còn tệp bị mất, không gói nào
// thiếu tệp hiện là dùng được, và danh mục của Agent Management theo đúng kho. Chỉ việc xoá đã có người yêu
// cầu từ trước lúc sao lưu mới được làm nốt.
func TestRestoredDatabaseMatchesTheStore(t *testing.T) {
	t.Parallel()
	type world struct {
		*lab
		importer                   // Người nhập gói, trên lần chạy hiện tại của dịch vụ.
		service  *running          // Lần chạy hiện tại; vòng báo do test gọi từng lượt.
		host     *catalogHost      // Agent Management.
		key      *ecdsa.PrivateKey // Khoá ký gói Agent.
		files    map[string][]byte // Tệp .edrpkg đã ký, theo phiên bản.
	}
	// press bấm Xoá 1.0.0 mà chưa có lượt báo nào chạy, nên gói đứng ở "Đang xoá".
	press := func(t *testing.T, w world) {
		t.Helper()
		w.store(t, w.files["1.0.0"])
		require.NoError(t, w.press(t, w.find(t, "1.0.0").GetPackageId()))
	}
	// again xoá xong 1.0.0 rồi nhập lại đúng gói đó.
	again := func(t *testing.T, w world) {
		t.Helper()
		w.service.removeNow(t, w.importer, "1.0.0")
		w.store(t, w.files["1.0.0"])
	}
	tests := []struct {
		name   string                           // Tên ca.
		before func(t *testing.T, w world)      // Trước lúc sao lưu.
		after  func(t *testing.T, w world)      // Sau lúc sao lưu, trước lúc khôi phục.
		skew   time.Duration                    // Đồng hồ server lệch bấy nhiêu khi khôi phục.
		silent bool                             // Agent Management đang dừng lúc khôi phục.
		gone   bool                             // Khôi phục xong thì kho không còn tệp nào.
		want   map[string]updatev1.PackageState // Tình trạng sau khi khôi phục và soát kho.
		audits map[string]int                   // Số bản ghi mỗi loại trong database đã khôi phục.
		then   func(t *testing.T, w world)      // Việc xảy ra tiếp; nil là không.
	}{
		{
			name:   "về trước lúc nhập",
			before: func(t *testing.T, w world) { w.store(t, w.files["1.0.0"]) },
			after:  func(t *testing.T, w world) { w.store(t, w.files["1.1.0"]) },
			want:   map[string]updatev1.PackageState{"1.0.0": available, "1.1.0": available},
			audits: map[string]int{"package.adopt": 1, "package.missing": 0, "package.remove": 0},
			then: func(t *testing.T, w world) {
				live := w.livePackages(t)
				require.Equal(t, "Hệ thống", live[0].GetImportedByName()) // Phiên bản mới đứng trước.
				require.Equal(t, "quan-tri", live[1].GetImportedByName())
				require.True(t, w.store(t, w.files["1.1.0"]).GetAlreadyStored())
			},
		},
		{
			name:   "về trước lúc nhập, đồng hồ lùi một năm",
			before: func(*testing.T, world) {},
			after:  func(t *testing.T, w world) { w.store(t, w.files["1.0.0"]) },
			skew:   -365 * 24 * time.Hour,
			want:   map[string]updatev1.PackageState{"1.0.0": available},
			audits: map[string]int{"package.adopt": 1, "package.remove": 0},
		},
		{
			name:   "về trước lúc xoá",
			before: func(t *testing.T, w world) { w.store(t, w.files["1.0.0"]); w.store(t, w.files["1.1.0"]) },
			after:  func(t *testing.T, w world) { w.service.removeNow(t, w.importer, "1.0.0") },
			want:   map[string]updatev1.PackageState{"1.0.0": missing, "1.1.0": available},
			audits: map[string]int{"package.adopt": 0, "package.missing": 1, "package.remove": 0},
			then: func(t *testing.T, w world) {
				w.store(t, w.files["1.0.0"])
				require.Equal(t, available, w.states(t)["1.0.0"])
			},
		},
		{
			name:   "về trước lúc xoá rồi nhập lại đúng gói đó, gói đang là đích",
			before: func(t *testing.T, w world) { w.store(t, w.files["1.0.0"]) },
			after: func(t *testing.T, w world) {
				again(t, w)
				w.host.use(packagecontract.KindAgent, "1.0.0", false, target)
			},
			want:   map[string]updatev1.PackageState{"1.0.0": available},
			audits: map[string]int{"package.adopt": 0, "package.missing": 0, "package.recover": 0, "package.remove": 0},
		},
		{
			name:   "phiên bản mà database đã quên",
			before: func(*testing.T, world) {},
			after: func(t *testing.T, w world) {
				w.store(t, w.files["1.0.0"])
				w.service.removeNow(t, w.importer, "1.0.0")
			},
			want:   map[string]updatev1.PackageState{},
			audits: map[string]int{"package.adopt": 0, "package.remove": 0},
			then: func(t *testing.T, w world) {
				_, other := agentPackage(t, "1.0.0", 77, w.key)
				w.store(t, other) // Không còn gì nhắc rằng số này đã dùng.
				w.service.round(t)
				require.True(t, w.host.has(t, "agent/1.0.0"))
			},
		},
		{
			name:   "sao lưu đúng lúc gói đang xoá, rồi gói được nhập lại",
			before: press,
			after:  again,
			// Người dùng đã yêu cầu xoá trước lúc sao lưu, và không ai dùng gói này (06.20 mục 13).
			want:   map[string]updatev1.PackageState{},
			gone:   true,
			audits: map[string]int{"package.adopt": 0, "package.missing": 0, "package.remove": 1},
		},
		{
			name:   "sao lưu đúng lúc gói đang xoá, rồi gói được nhập lại và chọn làm đích",
			before: press,
			after: func(t *testing.T, w world) {
				again(t, w)
				w.host.use(packagecontract.KindAgent, "1.0.0", false, target)
			},
			want:   map[string]updatev1.PackageState{"1.0.0": available},
			audits: map[string]int{"package.adopt": 0, "package.missing": 0, "package.remove": 1},
			then: func(t *testing.T, w world) {
				require.Equal(t, contract.ReasonPackageInUse, w.find(t, "1.0.0").GetRemoveError())
			},
		},
		{
			name:   "gói đang xoá mà mất tệp, Agent Management đang dừng",
			before: press,
			after:  func(t *testing.T, w world) { w.service.removeNow(t, w.importer, "1.0.0") },
			silent: true,
			want:   map[string]updatev1.PackageState{"1.0.0": removing},
			audits: map[string]int{"package.missing": 1, "package.remove": 0},
			then: func(t *testing.T, w world) {
				var before string
				require.NoError(t, w.admin.QueryRowContext(t.Context(), `SELECT state_before FROM package`).Scan(&before))
				require.Equal(t, "missing", before, "bị từ chối xoá thì phải về Thiếu tệp, không về Dùng được")
				w.host.start(t)
				w.service.round(t)
				require.Empty(t, w.livePackages(t))
			},
		},
	}
	for _, tt := range tests {
		for mode, live := range map[string]bool{"dịch vụ đang dừng": false, "dịch vụ đang chạy": true} {
			t.Run(tt.name+", "+mode, func(t *testing.T) {
				t.Parallel()
				l, host, hands := newLab(t), newCatalogHost(t), newClock()
				key := l.signingKey(t, "agent/k1.pem")
				how := serving{now: hands.now, byHand: true, catalog: tap{PackageCatalogServiceClient: host.client(t), sync: l.honest(t)}}
				service := l.start(t, how)
				w := world{lab: l, importer: newImporter(service.client), service: service, host: host, key: key, files: map[string][]byte{}}
				for n, version := range []string{"1.0.0", "1.1.0"} {
					_, w.files[version] = agentPackage(t, version, byte(n), key)
				}
				tt.before(t, w)
				service.sweep(t) // Dịch vụ phải rảnh thì mới sao lưu được. Lượt soát không làm nốt việc xoá.
				backup := l.snapshot(t)
				tt.after(t, w)
				service.round(t)
				kept := l.tree(t)
				if tt.gone {
					kept = map[string]string{}
				}
				if !live {
					service.stop()
				}
				hands.add(tt.skew)
				l.restore(t, backup)
				if tt.silent {
					host.stop()
				}
				if !live {
					w.service = l.start(t, how)
					w.importer.client = w.service.client
				}
				for range 2 { // Lượt thứ hai không được đổi gì.
					if tt.silent {
						require.Error(t, w.service.catalog.Report(t.Context(), w.service.importer))
					} else {
						w.service.round(t)
						var names []string
						for version, state := range tt.want {
							if state == available {
								names = append(names, "agent/"+version)
							}
						}
						require.True(t, host.has(t, names...), "danh mục phải theo đúng kho")
					}
					require.Equal(t, tt.want, w.states(t))
					require.Equal(t, kept, l.tree(t), "khôi phục database không được làm mất hay thêm tệp nào")
					for action, n := range tt.audits {
						require.Len(t, l.audit(t, action), n, action)
					}
				}
				if tt.then != nil {
					tt.then(t, w)
				}
			})
		}
	}
}

// TestRestoredCatalogIsCorrectedByTheNextReport (06.20 mục 15, ca 21): khôi phục database của Agent
// Management về một lúc trước đó, khi nó đang dừng và khi đang chạy. Lượt báo kế tiếp đưa danh mục về đúng
// như trước lúc khôi phục, và kho gói không đổi gì.
func TestRestoredCatalogIsCorrectedByTheNextReport(t *testing.T) {
	t.Parallel()
	type world struct {
		importer                   // Người nhập gói.
		service  *running          // Update Service, chạy suốt.
		files    map[string][]byte // Tệp .edrpkg đã ký, theo phiên bản.
	}
	tests := []struct {
		name   string                      // Tên ca.
		before func(t *testing.T, w world) // Trước lúc sao lưu.
		after  func(t *testing.T, w world) // Sau lúc sao lưu, trước lúc khôi phục.
		// same: bản sao lưu đã đúng phiên bản và nội dung, chỉ khác giờ vào kho. Giờ cũ được giữ, để gói nhập
		// lại không bị tính là vừa có (06.20 mục 8.2).
		same bool
	}{
		{
			name:   "về trước lúc nhập",
			before: func(t *testing.T, w world) { w.store(t, w.files["1.0.0"]) },
			after:  func(t *testing.T, w world) { w.store(t, w.files["1.1.0"]) },
		},
		{
			name:   "về trước lúc xoá",
			before: func(t *testing.T, w world) { w.store(t, w.files["1.0.0"]); w.store(t, w.files["1.1.0"]) },
			after:  func(t *testing.T, w world) { w.service.removeNow(t, w.importer, "1.0.0") },
		},
		{
			name:   "về trước lúc xoá rồi nhập lại",
			before: func(t *testing.T, w world) { w.store(t, w.files["1.0.0"]) },
			after: func(t *testing.T, w world) {
				w.service.removeNow(t, w.importer, "1.0.0")
				w.store(t, w.files["1.0.0"])
			},
			same: true,
		},
		{
			name:   "về lúc chưa có gì",
			before: func(*testing.T, world) {},
			after:  func(t *testing.T, w world) { w.store(t, w.files["1.0.0"]); w.store(t, w.files["1.1.0"]) },
		},
	}
	for _, tt := range tests {
		for mode, live := range map[string]bool{"Agent Management đang dừng": false, "Agent Management đang chạy": true} {
			t.Run(tt.name+", "+mode, func(t *testing.T) {
				t.Parallel()
				l, host := newLab(t), newCatalogHost(t)
				key := l.signingKey(t, "agent/k1.pem")
				service := l.start(t, serving{byHand: true, catalog: tap{PackageCatalogServiceClient: host.client(t), sync: l.honest(t)}})
				w := world{importer: newImporter(service.client), service: service, files: map[string][]byte{}}
				for n, version := range []string{"1.0.0", "1.1.0"} {
					_, w.files[version] = agentPackage(t, version, byte(n), key)
				}
				tt.before(t, w)
				service.round(t)
				backup := host.snapshot(t)
				tt.after(t, w)
				service.round(t)
				wantCatalog, wantStates, wantTree, removals := host.catalog(t), w.states(t), l.tree(t), len(l.audit(t, "package.remove"))
				if !live {
					host.stop()
				}
				host.restore(t, backup)
				require.NotEqual(t, wantCatalog, host.catalog(t), "bản sao lưu phải khác thì bài thử mới có nghĩa")
				if tt.same {
					wantCatalog = host.catalog(t)
				}
				if !live {
					host.start(t)
				}
				for range 2 {
					service.round(t)
					require.Equal(t, wantCatalog, host.catalog(t))
					require.Equal(t, wantStates, w.states(t))
					require.Equal(t, wantTree, l.tree(t))
					require.Len(t, l.audit(t, "package.remove"), removals, "không gói nào bị xoá mà không ai yêu cầu")
				}
			})
		}
	}
}

// TestRestoredVolumeMatchesTheDatabase (06.20 mục 15, ca 21): volume quay về một bản cũ hơn.
// Gói đã xoá mà tệp hiện lại thì được nhận lại; gói mới thiếu tệp thì là "Thiếu tệp". Gói luật
// nằm sâu thêm một cấp thư mục cũng vậy, kể cả bản cũ hơn bản đang có.
func TestRestoredVolumeMatchesTheDatabase(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "rules/k3.pem")
	service := l.start(t, serving{})
	i := newImporter(service.client)
	rules := func(version string) []byte {
		return newDraft(t, packagecontract.KindRules, version, part{packagecontract.RulesFileName, []byte(version)}).sign(t, key)
	}
	old := i.store(t, rules("1.0.0"))
	backup := filepath.Join(t.TempDir(), "rules")
	require.NoError(t, os.CopyFS(backup, os.DirFS(l.at("rules"))))
	l.removeRow(t, old.GetPackageId(), "rules/windows-co-ban/1.0.0")
	i.store(t, rules("2.0.0"))

	require.NoError(t, os.RemoveAll(l.at("rules")))
	require.NoError(t, os.CopyFS(l.at("rules"), os.DirFS(backup)))
	service.sweep(t)
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available, "2.0.0": missing}, i.states(t))
	i.store(t, rules("2.0.0"))
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available, "2.0.0": available}, i.states(t))
}

// TestSweepLeavesOthersNamesAlone: thứ trong .staging và .trash mà tên không phải do dịch vụ đặt
// thì không bị xoá, chỉ được báo; thư mục do dịch vụ đặt mà không ai nhận thì bị xoá.
func TestSweepLeavesOthersNamesAlone(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	service := l.start(t, serving{})
	note := part{"ghi-chu.txt", []byte("của người vận hành")}
	l.put(t, ".trash/de-danh", note)
	l.put(t, ".staging/de-danh", note)
	kept := l.tree(t)
	l.put(t, ".trash/"+uuid.NewString(), note)
	l.put(t, ".staging/"+uuid.NewString(), note)
	service.sweep(t)
	require.Equal(t, kept, l.tree(t))
	require.InDelta(t, 2, service.gauge(t, "edr_update_unowned_dirs"), 0)
}

// TestSweepSurvivesADatabaseOutage: PostgreSQL không trả lời thì lượt soát dừng và báo lỗi, chứ
// không coi mọi gói là không có dòng. Có lại thì lượt sau chạy bình thường.
func TestSweepSurvivesADatabaseOutage(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	_, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
	service := l.start(t, serving{})
	i := newImporter(service.client)
	i.store(t, file)
	before := l.tree(t)
	l.outage(t, true)
	require.Error(t, service.importer.Sweep(t.Context()))
	_, err := i.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: i.actor})
	require.Equal(t, codes.Unavailable, status.Code(err))
	l.outage(t, false)
	service.sweep(t)
	require.Equal(t, before, l.tree(t))
	require.Equal(t, available, i.states(t)["1.0.0"])
}

// outage chặn hoặc mở lại mọi kết nối tới database của lab, trừ superuser: dịch vụ thấy như
// PostgreSQL đã dừng, mà các test khác dùng chung container không bị ảnh hưởng.
func (l *lab) outage(t *testing.T, down bool) {
	t.Helper()
	limit := -1 // Không giới hạn.
	if down {
		limit = 0
	}
	_, err := serverDB.ExecContext(t.Context(), fmt.Sprintf("ALTER DATABASE %s CONNECTION LIMIT %d", l.database, limit))
	require.NoError(t, err)
	if down {
		_, err = serverDB.ExecContext(t.Context(), `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND usename <> 'postgres'`, l.database)
		require.NoError(t, err)
	}
}
