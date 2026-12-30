package updateservice_test

// Gỡ một khoá công khai rồi khởi động lại (06.20 mục 7.3, mục 15 ca 11, 16, 16b, 16c, 16e và 17).
//
// Agent không biết khoá đã bị gỡ và vẫn tin chữ ký số của nó. Vì vậy mọi bài ở đây hỏi thẳng một
// Agent Gateway thật đang đọc cùng thư mục kho, chứ không chỉ xem tình trạng trên trang: gói bị
// khoá là gói mà từng tệp của nó đều trả 404.

import (
	"crypto/ecdsa"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
)

const locked = updatev1.PackageState_PACKAGE_STATE_LOCKED

// parked là chỗ cất tạm một tệp khoá đã gỡ. Dịch vụ chỉ đọc ba thư mục con nên không thấy nó.
func (l *lab) parked(file string) string {
	return filepath.Join(l.keysDir, strings.ReplaceAll(file, "/", "-"))
}

// revoke gỡ các tệp khoá khỏi thư mục khoá như người vận hành làm. Có hiệu lực ở lần chạy sau.
func (l *lab) revoke(t *testing.T, files ...string) {
	t.Helper()
	for _, file := range files {
		require.NoError(t, os.Rename(filepath.Join(l.keysDir, file), l.parked(file)))
	}
}

// trust đặt lại các tệp khoá đã gỡ bằng revoke.
func (l *lab) trust(t *testing.T, files ...string) {
	t.Helper()
	for _, file := range files {
		require.NoError(t, os.Rename(l.parked(file), filepath.Join(l.keysDir, file)))
	}
}

// restart dừng service rồi chạy lại dịch vụ, là lúc duy nhất khoá được đọc lại. Trả lần chạy mới
// ngay khi nó mở cổng, chưa nhờ soát lượt nào.
func (l *lab) restart(t *testing.T, service *running) *running {
	t.Helper()
	service.stop()
	return l.start(t, serving{})
}

// rowState đọc thẳng cặp cột state và state_before của gói id.
func (l *lab) rowState(t *testing.T, id string) string {
	t.Helper()
	var state string
	require.NoError(t, l.admin.QueryRowContext(t.Context(), `SELECT state || COALESCE('/' || state_before, '') FROM package WHERE package_id = $1`, id).Scan(&state))
	return state
}

// startRemoving đóng vai bước đầu của việc xoá gói (ticket 07): dòng thành removing và nhớ tình
// trạng trước đó.
func (l *lab) startRemoving(t *testing.T, id string) {
	t.Helper()
	_, err := l.admin.ExecContext(t.Context(), `UPDATE package SET state = 'removing', state_before = state, remove_request_id = gen_random_uuid() WHERE package_id = $1`, id)
	require.NoError(t, err)
}

// client là HTTP client mang chứng chỉ của Agent, như lúc nó tải gói.
func (d downloader) client() *http.Client {
	certificate := d.id.TLSCertificate()
	return agentsim.PackageClient(d.cfg, &certificate)
}

// status hỏi Gateway một đường dẫn và trả mã HTTP, sau khi đọc hết phần thân.
func (d downloader) status(t *testing.T, client *http.Client, urlPath string) int {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+d.cfg.GatewayAddr+urlPath, nil)
	require.NoError(t, err)
	response, err := client.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	_, err = io.Copy(io.Discard, response.Body)
	require.NoError(t, err)
	return response.StatusCode
}

// requireGone đòi Agent không tải được gì của một phiên bản: cả lượt tải trọn gói, lẫn từng tệp
// khi Agent đã có package.manifest từ trước và chỉ tải nốt phần còn lại.
func (d downloader) requireGone(t *testing.T, version string, files ...string) {
	t.Helper()
	_, err := d.fetch(t, version)
	require.ErrorIs(t, err, agentsim.ErrPackageNotFound, version)
	client := d.client()
	for _, file := range append([]string{packagecontract.ManifestFileName}, files...) {
		require.Equal(t, http.StatusNotFound, d.status(t, client, path.Join("/pkg/agent", version, file)), "%s/%s", version, file)
	}
}

// requireDownloads đòi Agent tải và kiểm được trọn gói.
func (d downloader) requireDownloads(t *testing.T, version string) {
	t.Helper()
	d.dir = t.TempDir() // Tải từ đầu, không dùng tệp của lần trước.
	_, err := d.fetch(t, version)
	require.NoError(t, err, version)
}

// requireNothingRevoked đòi mọi thư mục mà Agent tải được đều có chữ ký số của một khoá đang có
// trong thư mục khoá lúc này.
func (l *lab) requireNothingRevoked(t *testing.T) {
	t.Helper()
	keys, err := packagecontract.LoadTrustedKeys(l.keysDir)
	require.NoError(t, err)
	for _, kind := range packagecontract.ServedKinds() {
		entries, err := os.ReadDir(l.at(string(kind)))
		if err != nil {
			require.ErrorIs(t, err, fs.ErrNotExist)
			continue
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") {
				continue // Gateway không phục vụ tên bắt đầu bằng dấu chấm.
			}
			data, err := os.ReadFile(filepath.Join(l.at(string(kind)), entry.Name(), packagecontract.ManifestFileName)) // #nosec G304 -- thư mục tạm của test
			require.NoError(t, err)
			header, err := packagecontract.ParseHeader(data)
			require.NoError(t, err)
			_, err = header.Verify(keys)
			require.NoError(t, err, "%s/%s ở chỗ Agent tải mà không khoá nào đang tin đã ký", kind, entry.Name())
		}
	}
}

// contentsOf trả số lần xuất hiện của mỗi mã băm trong kho, để so rằng không tệp nào mất đi hay
// sinh thêm dù thư mục đã đổi chỗ.
func contentsOf(tree map[string]string) map[string]int {
	out := map[string]int{}
	for _, sum := range tree {
		out[sum]++
	}
	return out
}

// revokedStore là kho của TestRevokedKeyLocksEveryPackage và các câu chuyện gỡ khoá: mỗi phiên
// bản ở một tình trạng khác nhau. Mọi gói có hai tệp a.bin và b.bin.
//
//	3.0.0  ký bằng k1, dùng được
//	3.1.0  ký bằng k1, thiếu b.bin
//	3.2.0  ký bằng k1, thiếu package.manifest
//	3.3.0  ký bằng k1, mất cả thư mục
//	3.4.0  ký bằng k1, dùng được, đang xoá
//	3.5.0  ký bằng k1, thiếu b.bin, đang xoá
//	3.6.0  ký bằng k1 và k2
//	3.7.0  ký bằng k2
type revokedStore struct {
	ids map[string]string // package_id theo phiên bản.
}

// onlyK1 là các phiên bản mà k1 là khoá duy nhất đã ký.
var onlyK1 = []string{"3.0.0", "3.1.0", "3.2.0", "3.3.0", "3.4.0", "3.5.0"}

// fillRevokedStore dựng kho nói trên bằng một lần chạy dịch vụ còn tin cả hai khoá, và để lại một
// lượt tải lên gói 4.0.0 ký bằng k1 đang nhận dở. who là người gửi. Trả kho và mã của lượt.
func (l *lab) fillRevokedStore(t *testing.T, who func(updatev1.PackageAdminServiceClient) importer) (revokedStore, string) {
	t.Helper()
	k1, k2 := l.signingKey(t, "agent/k1.pem"), l.signingKey(t, "agent/k2.pem")
	service := l.start(t, serving{})
	defer service.stop()
	i, out := who(service.client), revokedStore{ids: map[string]string{}}
	for n, version := range append(slices.Clone(onlyK1), "3.6.0", "3.7.0") {
		keys := []*ecdsa.PrivateKey{k1}
		switch version {
		case "3.6.0":
			keys = append(keys, k2)
		case "3.7.0":
			keys = []*ecdsa.PrivateKey{k2}
		}
		d := newDraft(t, packagecontract.KindAgent, version, part{"a.bin", noise(byte(n), 100)}, part{"b.bin", noise(byte(n+100), 50)})
		out.ids[version] = i.store(t, d.sign(t, keys...)).GetPackageId()
	}
	for _, name := range []string{"3.1.0/b.bin", "3.2.0/package.manifest", "3.3.0", "3.5.0/b.bin"} {
		require.NoError(t, os.RemoveAll(l.at("agent/"+name)))
	}
	service.sweep(t)
	require.Len(t, l.audit(t, "package.missing"), 4)
	l.startRemoving(t, out.ids["3.4.0"])
	l.startRemoving(t, out.ids["3.5.0"])

	file := newDraft(t, packagecontract.KindAgent, "4.0.0", twoParts()...).sign(t, k1)
	upload := i.begin(t, len(file)).GetUploadId()
	_, err := i.append(t, upload, file, 0)
	require.NoError(t, err)
	return out, upload
}

// TestRevokedKeyLocksEveryPackage (06.20 mục 15, ca 16): gỡ khoá rồi khởi động lại thì trước khi
// dịch vụ mở cổng, mọi gói chỉ ký bằng khoá đó đã rời chỗ Agent tải, dù đang dùng được, thiếu tệp
// hay đang xoá; lượt đang nhận dở đã hỏng. Gói có thêm chữ ký số của khoá khác không bị gì. Đặt
// lại khoá thì mọi thứ trở về như cũ.
func TestRevokedKeyLocksEveryPackage(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	agent := downloader{}
	built, upload := l.fillRevokedStore(t, func(client updatev1.PackageAdminServiceClient) importer {
		agent = l.startDownloader(t) // Agent tin cả hai khoá, và sẽ tin mãi.
		return newImporter(client)
	})
	before := l.tree(t)
	for name := range before {
		if strings.HasPrefix(name, ".staging/") {
			delete(before, name) // Lượt đang nhận dở sẽ bị bỏ cùng phần đã nhận.
		}
	}
	agent.requireDownloads(t, "3.0.0")
	agent.requireDownloads(t, "3.4.0")

	l.revoke(t, "agent/k1.pem")
	service := l.start(t, serving{})
	i := newImporter(service.client)
	// Chưa nhờ soát lượt nào: mọi điều dưới đây phải xong trước khi cổng gRPC mở.
	for _, version := range onlyK1 {
		agent.requireGone(t, version, "a.bin", "b.bin")
	}
	for _, version := range []string{"3.6.0", "3.7.0"} {
		agent.requireDownloads(t, version)
	}
	wantStates := map[string]updatev1.PackageState{"3.0.0": locked, "3.1.0": locked, "3.2.0": locked, "3.3.0": locked,
		"3.4.0": removing, "3.5.0": removing, "3.6.0": available, "3.7.0": available}
	require.Equal(t, wantStates, i.states(t))
	got, err := i.client.GetUpload(t.Context(), &updatev1.GetUploadRequest{Actor: i.actor, UploadId: upload})
	require.NoError(t, err)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_FAILED, got.GetUpload().GetState())
	require.Equal(t, string(packagecontract.ReasonSignature), got.GetUpload().GetErrorCode())

	after := l.tree(t)
	for range 2 { // Soát thêm không được đổi gì hay ghi thêm gì.
		require.Equal(t, contentsOf(before), contentsOf(after), "khoá gói không được làm mất tệp nào")
		for _, version := range []string{"3.4.0", "3.5.0"} {
			require.Equal(t, "removing/locked", l.rowState(t, built.ids[version]), version)
		}
		rows := l.audit(t, "package.lock")
		require.Len(t, rows, len(onlyK1))
		for _, row := range rows {
			require.Equal(t, []string{"system", "update-service", "success", "package"}, []string{row.ActorType, row.ActorID, row.Outcome, row.ObjectType})
			require.Len(t, row.Details["key_ids"], 1, "kiểm toán phải nói gói cần khoá nào")
		}
		failed := l.audit(t, "package.import")
		require.Equal(t, string(packagecontract.ReasonSignature), failed[len(failed)-1].Reason)
		service.sweep(t)
		require.Equal(t, after, l.tree(t))
		require.Equal(t, wantStates, i.states(t))
		require.Zero(t, service.gauge(t, "edr_update_unowned_dirs"), "thư mục của gói bị khoá là của gói đó")
	}
	i.begin(t, 100) // Lượt hỏng không còn chặn ai.

	l.trust(t, "agent/k1.pem")
	service = l.restart(t, service)
	i.client = service.client
	service.sweep(t)
	require.Equal(t, map[string]updatev1.PackageState{"3.0.0": available, "3.1.0": missing, "3.2.0": missing, "3.3.0": missing,
		"3.4.0": removing, "3.5.0": removing, "3.6.0": available, "3.7.0": available}, i.states(t))
	require.Equal(t, "removing/available", l.rowState(t, built.ids["3.4.0"]))
	require.Equal(t, "removing/missing", l.rowState(t, built.ids["3.5.0"]))
	require.Equal(t, contentsOf(before), contentsOf(l.tree(t)))
	require.Len(t, l.audit(t, "package.unlock"), 2, "3.0.0 và 3.4.0")
	require.Empty(t, l.audit(t, "package.recover"))
	require.Len(t, l.audit(t, "package.missing"), 4+4, "bốn gói thiếu tệp trở lại là thiếu tệp")
	for _, version := range []string{"3.0.0", "3.4.0", "3.6.0", "3.7.0"} {
		agent.requireDownloads(t, version)
		require.Equal(t, built.ids[version], i.packageID(t, version), "vẫn là lần nhập cũ")
	}
}

// packageID trả mã của gói đang sống có phiên bản version.
func (i importer) packageID(t *testing.T, version string) string {
	t.Helper()
	for _, p := range i.livePackages(t) {
		if p.GetVersion() == version {
			return p.GetPackageId()
		}
	}
	require.Fail(t, "không có gói "+version)
	return ""
}

// TestLockedPackageReturnsWhenSignedAgain (06.20 mục 15, ca 16): gói bị khoá được ký thêm bằng
// khoá mới rồi nhập lại thì trở lại đúng phiên bản và nội dung cũ, và .locked trống.
func TestLockedPackageReturnsWhenSignedAgain(t *testing.T) {
	t.Parallel()
	for name, files := range map[string][]part{"gói nhiều phần": twoParts(), "gói vừa một phần": {{"edr-agent.msi", noise(1, 3000)}}} {
		for where, damage := range map[string]func(t *testing.T, l *lab, id string){
			"thư mục còn đủ": func(*testing.T, *lab, string) {},
			"thư mục đã mất": func(t *testing.T, l *lab, id string) { require.NoError(t, os.RemoveAll(l.at(".locked/"+id))) },
			"có thư mục lạ ở chỗ Agent tải": func(t *testing.T, l *lab, id string) {
				require.NoError(t, os.RemoveAll(l.at(".locked/"+id)))
				l.put(t, "agent/1.0.0", part{"ghi-chu.txt", []byte("của người vận hành")})
			},
		} {
			t.Run(name+", "+where, func(t *testing.T) {
				t.Parallel()
				l := newLab(t)
				k1, k2 := l.signingKey(t, "agent/k1.pem"), l.signingKey(t, "agent/k2.pem")
				agent := l.startDownloader(t)
				service := l.start(t, serving{})
				i := newImporter(service.client)
				d := newDraft(t, packagecontract.KindAgent, "1.0.0", files...)
				first := i.store(t, d.sign(t, k1)).GetPackageId()
				content := i.livePackages(t)[0].GetManifestSha256()
				l.revoke(t, "agent/k1.pem")
				service = l.restart(t, service)
				i.client = service.client
				require.Equal(t, locked, i.states(t)["1.0.0"])
				damage(t, l, first)
				service.sweep(t)
				agent.requireGone(t, "1.0.0", files[0].name)
				i.refuse(t, d.sign(t, k1), packagecontract.ReasonSignature) // Tệp cũ thì không cứu được.

				u := i.store(t, d.sign(t, k1, k2))
				require.False(t, u.GetAlreadyStored(), "gói bị khoá không phải là đang có")
				live := i.livePackages(t)
				require.Len(t, live, 1)
				require.Equal(t, available, live[0].GetState())
				require.NotEqual(t, first, live[0].GetPackageId())
				require.Equal(t, content, live[0].GetManifestSha256(), "bên đang dùng gói nhận ra nó theo phiên bản và nội dung")
				service.sweep(t)
				agent.requireDownloads(t, "1.0.0")
				left := []string{} // Thứ còn lại ngoài gói vừa nhập.
				for file, sum := range l.tree(t) {
					if !strings.HasPrefix(file, "agent/1.0.0/") {
						left = append(left, sum)
					}
				}
				if where == "có thư mục lạ ở chỗ Agent tải" {
					require.Equal(t, []string{hexSum([]byte("của người vận hành"))}, left, "thứ không phải của dịch vụ thì không được xoá")
				} else {
					require.Empty(t, left)
				}
			})
		}
	}
}

// TestKeyChangeNeverInterruptsDownloads (06.20 mục 7.3): đổi khoá êm. Gói đang dùng được ký thêm
// bằng khoá mới, nhập lại, rồi khoá cũ mới bị gỡ. Trong suốt thời gian đó nhiều Agent hỏi gói liên
// tục và không lần nào nhận được gì khác 200.
func TestKeyChangeNeverInterruptsDownloads(t *testing.T) {
	t.Parallel()
	for name, files := range map[string][]part{"gói nhiều phần": twoParts(), "gói vừa một phần": {{"edr-agent.msi", noise(1, 3000)}}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			k1, k2 := l.signingKey(t, "agent/k1.pem"), l.signingKey(t, "agent/k2.pem")
			agent := l.startDownloader(t)
			service := l.start(t, serving{})
			i := newImporter(service.client)
			d := newDraft(t, packagecontract.KindAgent, "1.0.0", files...)
			id := i.store(t, d.sign(t, k1)).GetPackageId()

			var asked, refused atomic.Int64
			stop := make(chan struct{})
			var agents sync.WaitGroup
			for range 4 {
				agents.Go(func() {
					client := agent.client()
					for _, file := range slices.Repeat([]string{packagecontract.ManifestFileName, files[0].name}, 1<<20) {
						select {
						case <-stop:
							return
						default:
						}
						request, err := http.NewRequestWithContext(t.Context(), http.MethodHead, "https://"+agent.cfg.GatewayAddr+"/pkg/agent/1.0.0/"+file, nil)
						if err != nil {
							t.Errorf("dựng yêu cầu: %v", err)
							return
						}
						response, err := client.Do(request)
						if err != nil {
							t.Errorf("hỏi Gateway: %v", err)
							return
						}
						_ = response.Body.Close()
						asked.Add(1)
						if response.StatusCode != http.StatusOK {
							refused.Add(1)
						}
					}
				})
			}
			for range 10 { // Ký thêm và nhập lại nhiều lần, để khoảng hở vài mili giây cũng lộ ra.
				u := i.store(t, d.sign(t, k2))
				require.True(t, u.GetAlreadyStored())
			}
			l.revoke(t, "agent/k1.pem")
			service = l.restart(t, service)
			i.client = service.client
			service.sweep(t)
			agent.requireDownloads(t, "1.0.0")
			close(stop)
			agents.Wait()
			require.Positive(t, asked.Load())
			require.Zero(t, refused.Load(), "trong %d lần hỏi", asked.Load())

			live := i.livePackages(t)
			require.Len(t, live, 1)
			require.Equal(t, available, live[0].GetState())
			require.Equal(t, id, live[0].GetPackageId(), "vẫn là lần nhập cũ")
			require.Len(t, live[0].GetKeyIds(), 2)
			require.Empty(t, l.audit(t, "package.lock"))
			require.Zero(t, service.gauge(t, "edr_update_unowned_dirs"))
		})
	}
}

// TestKeyRevokedDuringAnImport: dịch vụ dừng ở mọi bước có thể của một lượt nhập, khoá ký bị gỡ
// trong lúc đó, rồi dịch vụ chạy lại. Vừa mở cổng là Agent đã không tải được gì của gói, dù gói
// mới nhận một phần, đang chờ kiểm, hay đã tới chỗ Agent tải mà chưa có dòng. Đặt lại khoá rồi gửi
// lại thì gói vào kho đủ tệp, không để lại rác.
func TestKeyRevokedDuringAnImport(t *testing.T) {
	t.Parallel()
	for _, st := range stories() {
		if st.name != "nhập gói mới" && st.name != "thay gói thiếu tệp" {
			continue
		}
		t.Run(st.name, func(t *testing.T) {
			t.Parallel()
			run := func(t *testing.T, kill int) ending {
				t.Helper()
				s := st.newStage(t)
				agent := s.startDownloader(t)
				end := s.runUntil(t, kill, func(i importer) error { return st.drive(t, i, s) })
				s.revoke(t, "agent/k1.pem")
				service := s.start(t, serving{})
				i := s.sender(service.client)
				for range 2 { // Ngay khi mở cổng, rồi sau một lượt soát.
					agent.requireGone(t, "1.0.0", "edr-agent.msi", "edrdrv.sys")
					for _, state := range i.states(t) {
						require.Equal(t, locked, state)
					}
					got, err := i.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: i.actor})
					require.NoError(t, err)
					waiting := false // Còn lượt chưa nhận phần nào.
					for _, u := range got.GetUploads() {
						if u.GetReceivedBytes() > 0 {
							require.False(t, active(u), "lượt của khoá đã gỡ phải kết thúc")
						}
						waiting = waiting || active(u)
					}
					service.sweep(t)
					// Chết trước khi commit phần đầu tiên thì dòng của lượt chưa biết gói ký bằng khoá gì.
					// Tệp đã ghi nằm ở .staging, Agent không tải được, và phần đầu tiên gửi lại sẽ xoá nó.
					if !waiting {
						require.Empty(t, stagedParts(s.tree(t)), "phần đang nhận phải được dọn")
					}
				}

				s.trust(t, "agent/k1.pem")
				service = s.restart(t, service)
				i.client = service.client
				service.sweep(t)
				s.upload = ""
				u, err := i.deliver(t, s)
				require.NoError(t, err)
				require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, u.GetState(), u.GetErrorCode())
				service.sweep(t)
				tree, left := s.tree(t), map[string]bool{} // left là các thư mục còn lại trong .locked.
				for name := range tree {
					if strings.HasPrefix(name, ".locked/") {
						left[path.Dir(name)] = true
						delete(tree, name)
					}
				}
				require.Equal(t, s.want, tree)
				require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available}, i.states(t))
				// Chết giữa lúc đổi chỗ và commit thì gói thiếu tệp có hai thư mục: bản cũ, và bản đủ tệp
				// của lượt hỏng. Bản đủ tệp về chỗ Agent tải; bản cũ thiếu tệp thì soát kho không được tự
				// xoá (mục 7.4), nên nó phải được đếm cho người vận hành thấy.
				require.InDelta(t, len(left), service.gauge(t, "edr_update_unowned_dirs"), 0)
				if st.name == "thay gói thiếu tệp" && kill > 0 {
					require.LessOrEqual(t, len(left), 1)
				} else {
					require.Empty(t, left)
				}
				agent.requireDownloads(t, "1.0.0")
				return end
			}
			whole := run(t, 0)
			require.Greater(t, len(whole.steps), 8, "phải đếm được các bước")
			for n := range len(whole.steps) {
				t.Run(whole.steps[n], func(t *testing.T) {
					t.Parallel()
					require.True(t, run(t, n+1).killed, "dịch vụ phải chết ở bước này")
				})
			}
		})
	}
}

// stagedParts lọc các tệp nằm trong .staging.
func stagedParts(tree map[string]string) []string {
	var out []string
	for name := range tree {
		if strings.HasPrefix(name, ".staging/") {
			out = append(out, name)
		}
	}
	return out
}

// TestOldKeyRevokedWhileTheNewSignatureArrives (06.20 mục 6.3 và mục 15, ca 12b): người vận hành
// gỡ khoá cũ khi lượt nhập bản ký bằng khoá mới còn dở, ở mọi bước. Không lúc nào một bản chỉ có
// chữ ký số của khoá cũ nằm ở chỗ Agent tải, phần nhận dở không vào kho, và gửi tiếp thì gói trở
// lại với chữ ký số mới.
func TestOldKeyRevokedWhileTheNewSignatureArrives(t *testing.T) {
	t.Parallel()
	for _, st := range stories() {
		if st.name != "thêm chữ ký số" {
			continue
		}
		run := func(t *testing.T, kill int) ending {
			t.Helper()
			s := st.newStage(t)
			agent := s.startDownloader(t)
			end := s.runUntil(t, kill, func(i importer) error { return st.drive(t, i, s) })
			s.revoke(t, "agent/k1.pem")
			service := s.start(t, serving{})
			i := s.sender(service.client)
			for range 2 {
				s.requireNothingRevoked(t)
				service.sweep(t)
			}
			u, err := i.deliver(t, s)
			require.NoError(t, err)
			require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, u.GetState(), u.GetErrorCode())
			service.sweep(t)
			require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available}, i.states(t))
			require.Len(t, s.tree(t), 3, "một gói, không rác")
			agent.requireDownloads(t, "1.0.0")
			return end
		}
		whole := run(t, 0)
		require.Greater(t, len(whole.steps), 8, "phải đếm được các bước")
		for n := range len(whole.steps) {
			t.Run(whole.steps[n], func(t *testing.T) {
				t.Parallel()
				require.True(t, run(t, n+1).killed, "dịch vụ phải chết ở bước này")
			})
		}
	}
}

// everyKind nhập một gói mỗi loại, ký bằng khoá k1.pem của loại đó. Trả khoá ký theo loại.
func (l *lab) everyKind(t *testing.T) (map[packagecontract.Kind]*ecdsa.PrivateKey, *running, importer) {
	t.Helper()
	keys := map[packagecontract.Kind]*ecdsa.PrivateKey{}
	for _, kind := range packagecontract.Kinds() {
		keys[kind] = l.signingKey(t, string(kind)+"/k1.pem")
	}
	service := l.start(t, serving{})
	i := newImporter(service.client)
	for n, kind := range packagecontract.Kinds() {
		i.store(t, newDraft(t, kind, "1."+string(rune('0'+n))+".0", part{packagecontract.RulesFileName, []byte("{}")}).sign(t, keys[kind]))
	}
	return keys, service, i
}

// TestWrongKeyDirectoryLocksEverythingUntilFixed (06.20 mục 15, ca 17): gắn nhầm một thư mục khoá
// trống thì mọi gói của cả ba loại bị khoá và trang biết là không có khoá nào; gắn lại đúng thư mục
// thì kho trở về y như trước.
func TestWrongKeyDirectoryLocksEverythingUntilFixed(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	_, service, i := l.everyKind(t)
	before, ids := l.tree(t), map[string]string{}
	for version := range i.states(t) {
		ids[version] = i.packageID(t, version)
	}
	require.Len(t, service.importer.TrustedRuleKeys(), 1)
	files := []string{"agent/k1.pem", "content/k1.pem", "rules/k1.pem"}
	l.revoke(t, files...)
	service = l.restart(t, service)
	i.client = service.client
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": locked, "1.1.0": locked, "1.2.0": locked}, i.states(t))
	require.Empty(t, service.importer.TrustedRuleKeys(), "Detection engine phải được báo là không còn khoá nào")
	got, err := i.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: i.actor})
	require.NoError(t, err)
	for _, keys := range got.GetTrustedKeys() {
		require.Empty(t, keys.GetKeyIds()) // Trang hiện dòng cảnh báo riêng khi cả ba loại đều rỗng.
	}
	for name := range l.tree(t) {
		require.True(t, strings.HasPrefix(name, ".locked/"), name)
	}
	service.sweep(t)
	require.Zero(t, service.gauge(t, "edr_update_unowned_dirs"))

	l.trust(t, files...)
	service = l.restart(t, service)
	i.client = service.client
	require.Equal(t, before, l.tree(t))
	for version, state := range i.states(t) {
		require.Equal(t, available, state, version)
		require.Equal(t, ids[version], i.packageID(t, version))
	}
	require.Len(t, l.audit(t, "package.lock"), 3)
	require.Len(t, l.audit(t, "package.unlock"), 3)
}

// TestReplacedByABrokenKeyStillRevokes (06.20 mục 15, ca 17): thay một khoá bị lộ mà khoá mới đặt
// sai thì dịch vụ vẫn chạy, và khoá cũ mất hiệu lực ngay chứ không chờ sửa khoá mới. Các loại gói
// khác không bị ảnh hưởng.
func TestReplacedByABrokenKeyStillRevokes(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	_, service, i := l.everyKind(t)
	agent := l.startDownloader(t)
	agent.requireDownloads(t, "1.0.0")
	l.revoke(t, "agent/k1.pem")
	l.writeKeyFile(t, "agent/k2.pem", []byte("không phải PEM"))
	service = l.restart(t, service)
	i.client = service.client
	agent.requireGone(t, "1.0.0", packagecontract.RulesFileName)
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": locked, "1.1.0": available, "1.2.0": available}, i.states(t))
	got, err := i.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: i.actor})
	require.NoError(t, err)
	require.Equal(t, []string{"agent/k2.pem"}, got.GetTrustedKeys()[0].GetRejectedFiles())
	require.Len(t, service.importer.TrustedRuleKeys(), 1)
}

// TestKeyOfAnotherKindDoesNotUnlock (06.20 mục 7.1): khoá còn trên server nhưng bị chuyển sang loại
// khác thì gói cũ cũng bị khoá, vì khoá của bộ nhận diện không được ký gói Agent.
func TestKeyOfAnotherKindDoesNotUnlock(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	_, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
	agent := l.startDownloader(t)
	service := l.start(t, serving{})
	i := newImporter(service.client)
	i.store(t, file)
	require.NoError(t, os.Rename(filepath.Join(l.keysDir, "agent/k1.pem"), filepath.Join(l.keysDir, "content/k1.pem")))
	service = l.restart(t, service)
	i.client = service.client
	require.Equal(t, locked, i.states(t)["1.0.0"])
	agent.requireGone(t, "1.0.0", "edr-agent.msi")
}

// TestStoredFilesDecideTheLock (06.20 mục 15, ca 16e, và mục 7.4): ai sửa tệp trong kho thì chữ ký
// số trong tệp quyết định; tệp mất, hỏng hay không đọc được thì mã khoá trong dòng quyết định. Lượt
// soát không lỗi, và dòng luôn còn nhớ gói cần khoá nào.
func TestStoredFilesDecideTheLock(t *testing.T) {
	t.Parallel()
	const dir = "agent/1.0.0"
	manifest := dir + "/" + packagecontract.ManifestFileName
	tests := []struct {
		name   string                                                    // Tên ca.
		both   bool                                                      // Gói lúc nhập có chữ ký số của cả k1 (sẽ gỡ) và k2; false là chỉ k1.
		damage func(t *testing.T, l *lab, d draft, k1 *ecdsa.PrivateKey) // Sửa kho khi dịch vụ đang dừng, sau khi đã khoá một lần nếu again.
		again  bool                                                      // Sửa sau khi gói đã bị khoá, thay vì trước.
		want   updatev1.PackageState                                     // Tình trạng khi không còn k1.
		gone   bool                                                      // Agent không tải được cả các tệp lẻ.
		keys   int                                                       // Số mã khoá dòng còn giữ.
	}{
		{name: "chỉ còn chữ ký số của khoá đã gỡ", both: true, want: locked, gone: true, keys: 1, damage: func(t *testing.T, l *lab, d draft, k1 *ecdsa.PrivateKey) {
			l.put(t, dir, d.unpack(d.sign(t, k1))[0])
		}},
		{name: "phần đầu hỏng, khoá kia còn", both: true, want: missing, keys: 2, damage: func(t *testing.T, l *lab, _ draft, _ *ecdsa.PrivateKey) {
			require.NoError(t, os.WriteFile(l.at(manifest), []byte("rác"), 0o600))
		}},
		{name: "phần đầu hỏng", want: locked, gone: true, keys: 1, damage: func(t *testing.T, l *lab, _ draft, _ *ecdsa.PrivateKey) {
			require.NoError(t, os.WriteFile(l.at(manifest), []byte("rác"), 0o600))
		}},
		{name: "không đọc được package.manifest", want: locked, gone: true, keys: 1, damage: func(t *testing.T, l *lab, _ draft, _ *ecdsa.PrivateKey) {
			require.NoError(t, os.Chmod(l.at(manifest), 0))
		}},
		{name: "không vào được thư mục", want: locked, gone: true, keys: 1, damage: func(t *testing.T, l *lab, _ draft, _ *ecdsa.PrivateKey) {
			require.NoError(t, os.Chmod(l.at(dir), 0))
		}},
		{name: "mất thư mục trước khi gỡ khoá", want: locked, gone: true, keys: 1, damage: func(t *testing.T, l *lab, _ draft, _ *ecdsa.PrivateKey) {
			require.NoError(t, os.RemoveAll(l.at(dir)))
		}},
		{name: "người vận hành dời hẳn thư mục đã khoá", again: true, want: locked, gone: true, keys: 1, damage: func(t *testing.T, l *lab, _ draft, _ *ecdsa.PrivateKey) {
			require.NoError(t, os.RemoveAll(l.at(".locked")))
		}},
		{name: "chép bản chỉ có khoá đã gỡ về chỗ Agent tải", again: true, want: locked, gone: true, keys: 1, damage: func(t *testing.T, l *lab, d draft, k1 *ecdsa.PrivateKey) {
			l.put(t, dir, d.unpack(d.sign(t, k1))...)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			k1, k2 := l.signingKey(t, "agent/k1.pem"), l.signingKey(t, "agent/k2.pem")
			agent := l.startDownloader(t)
			service := l.start(t, serving{})
			i := newImporter(service.client)
			d := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", noise(1, 300)}, part{"b.bin", noise(2, 200)})
			keys := []*ecdsa.PrivateKey{k1}
			if tt.both {
				keys = append(keys, k2)
			}
			i.store(t, d.sign(t, keys...))
			l.revoke(t, "agent/k1.pem")
			if tt.again {
				service = l.restart(t, service)
			}
			service.stop()
			tt.damage(t, l, d, k1)
			service = l.start(t, serving{})
			i.client = service.client
			for range 2 {
				require.Equal(t, tt.want, i.states(t)["1.0.0"])
				require.Len(t, i.livePackages(t)[0].GetKeyIds(), tt.keys)
				if tt.gone {
					agent.requireGone(t, "1.0.0", "a.bin", "b.bin")
				}
				service.sweep(t)
			}
			// Trả lại quyền đọc để t.TempDir dọn được.
			_ = filepath.WalkDir(l.storeDir, func(name string, entry fs.DirEntry, _ error) error {
				if entry != nil && entry.IsDir() {
					return os.Chmod(name, 0o700) // #nosec G302,G122 -- thư mục tạm của test
				}
				return nil
			})
		})
	}
}

// TestPackageThatCannotBeHiddenIsNotCalledLocked (06.20 mục 7.3): "Gỡ xong là khi trang ghi Khoá
// đã gỡ". Đĩa không cho dời thư mục thì trang không được ghi như vậy, các gói khác vẫn bị khoá, và
// lượt soát sau làm lại.
func TestPackageThatCannotBeHiddenIsNotCalledLocked(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	_, service, i := l.everyKind(t)
	l.revoke(t, "agent/k1.pem", "rules/k1.pem")
	service.stop()
	require.NoError(t, os.Chmod(l.at("agent"), 0o500))       // #nosec G302 -- không dời được gì ra khỏi đây
	t.Cleanup(func() { _ = os.Chmod(l.at("agent"), 0o700) }) // #nosec G302 -- thư mục tạm của test
	service = l.start(t, serving{})
	i.client = service.client
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available, "1.1.0": available, "1.2.0": locked}, i.states(t))
	require.Len(t, l.audit(t, "package.lock"), 1)
	require.NoError(t, os.Chmod(l.at("agent"), 0o700)) // #nosec G302 -- như trên
	service.sweep(t)
	require.Equal(t, locked, i.states(t)["1.0.0"])
	require.Len(t, l.audit(t, "package.lock"), 2)
}

// TestDatabaseRestoredWhileKeysAreMissing (06.20 mục 15, ca 16b): database quay về trước lúc nhập
// trong khi thư mục khoá trống, nên có gói mất cả dòng lẫn khoá. Không gói nào bị xoá, và gắn lại
// khoá là đủ cả.
func TestDatabaseRestoredWhileKeysAreMissing(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	agent := l.startDownloader(t)
	service := l.start(t, serving{})
	i := newImporter(service.client)
	files := map[string][]byte{}
	for n, version := range []string{"1.0.0", "1.1.0"} {
		_, files[version] = agentPackage(t, version, byte(n), key)
	}
	i.store(t, files["1.0.0"])
	service.sweep(t)
	backup := l.snapshot(t)
	i.store(t, files["1.1.0"])
	service.sweep(t)
	before := l.tree(t)
	service.stop()
	l.restore(t, backup)
	l.revoke(t, "agent/k1.pem")

	service = l.start(t, serving{})
	i.client = service.client
	for range 2 {
		agent.requireGone(t, "1.0.0", "edr-agent.msi", "edrdrv.sys")
		agent.requireGone(t, "1.1.0", "edr-agent.msi", "edrdrv.sys")
		require.Equal(t, map[string]updatev1.PackageState{"1.0.0": locked}, i.states(t))
		require.Equal(t, contentsOf(before), contentsOf(l.tree(t)))
		service.sweep(t)
	}
	require.InDelta(t, 1, service.gauge(t, "edr_update_unowned_dirs"), 0, "1.1.0 chưa thuộc gói nào")

	l.trust(t, "agent/k1.pem")
	service = l.restart(t, service)
	i.client = service.client
	service.sweep(t)
	require.Equal(t, before, l.tree(t))
	require.Equal(t, map[string]updatev1.PackageState{"1.0.0": available, "1.1.0": available}, i.states(t))
	require.Zero(t, service.gauge(t, "edr_update_unowned_dirs"))
	agent.requireDownloads(t, "1.1.0")
}

// TestUnknownDirectoriesAroundARevokedKey (06.20 mục 15, ca 16c): các thư mục không có dòng được xử
// lý đúng bảng ở mục 7.4 khi có khoá bị gỡ. Agent chỉ tải được gói mà trang ghi là dùng được, không
// thư mục nào bị xoá trừ một bản thừa, và không đường dẫn nào dẫn vào .locked.
func TestUnknownDirectoriesAroundARevokedKey(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	old, trusted := l.signingKey(t, "agent/cu.pem"), l.signingKey(t, "agent/moi.pem")
	agent := l.startDownloader(t)
	l.revoke(t, "agent/cu.pem")

	revoked, revokedFile := agentPackage(t, "1.0.0", 1, old)
	l.put(t, "agent/1.0.0", revoked.unpack(revokedFile)...)
	damaged, damagedFile := agentPackage(t, "1.1.0", 2, trusted)
	l.put(t, "agent/1.1.0", damaged.unpack(damagedFile)...)
	l.put(t, "agent/1.1.0", part{"edrdrv.sys", noise(9, 500)}) // Đúng cỡ, sai nội dung.
	l.put(t, "agent/1.2.0", part{packagecontract.ManifestFileName, []byte("rác")})
	twice, twiceFile := agentPackage(t, "1.3.0", 3, trusted)
	l.put(t, "agent/1.3.0", twice.unpack(twiceFile)...)
	l.put(t, ".locked/"+uuid.NewString(), twice.unpack(twiceFile)...)
	first, firstFile := agentPackage(t, "1.4.0", 4, trusted)
	second, secondFile := agentPackage(t, "1.4.0", 5, trusted)
	l.put(t, "agent/1.4.0", first.unpack(firstFile)...)
	l.put(t, ".locked/"+uuid.NewString(), second.unpack(secondFile)...)
	before := l.tree(t)

	service := l.start(t, serving{})
	i := newImporter(service.client)
	agent.requireGone(t, "1.0.0", "edr-agent.msi") // Đã rời chỗ Agent tải trước khi mở cổng.
	for range 2 {
		service.sweep(t)
		require.Equal(t, map[string]updatev1.PackageState{"1.3.0": available, "1.4.0": available}, i.states(t))
		want := contentsOf(before)
		for _, f := range twice.unpack(twiceFile) {
			want[hexSum(f.data)]-- // Chỉ bản thừa của 1.3.0 bị xoá.
		}
		require.Equal(t, want, contentsOf(l.tree(t)))
		require.InDelta(t, 4, service.gauge(t, "edr_update_unowned_dirs"), 0, "1.0.0, 1.1.0, 1.2.0 và bản thứ hai của 1.4.0")
	}
	require.Equal(t, hexSum(first.unpack(firstFile)[1].data), l.tree(t)["agent/1.4.0/edr-agent.msi"], "bản ở chỗ Agent tải được xét trước")
	agent.requireDownloads(t, "1.3.0")

	client := agent.client()
	hidden := 0
	for name := range l.tree(t) {
		if inside, ok := strings.CutPrefix(name, ".locked/"); ok {
			hidden++
			for _, url := range []string{"/pkg/.locked/" + inside, "/pkg/agent/.locked/" + inside, "/pkg/agent/..%2F.locked%2F" + strings.ReplaceAll(inside, "/", "%2F")} {
				require.NotEqual(t, http.StatusOK, agent.status(t, client, url), url)
			}
		}
	}
	require.Positive(t, hidden)
}

// TestImportOverAnUnknownDirectoryAddsItsSignature (06.20 mục 15, ca 16c): chỗ đích có đúng gói đó
// mà chưa kịp nhận lại, còn gói gửi lên có thêm chữ ký số; hoặc có một thư mục không đọc được. Lượt
// nhập vẫn xong và gói có đủ chữ ký số.
func TestImportOverAnUnknownDirectoryAddsItsSignature(t *testing.T) {
	t.Parallel()
	for name, unreadable := range map[string]bool{"đúng gói đó, chưa nhận lại": false, "thư mục không đọc được": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			k1, k2 := l.signingKey(t, "agent/k1.pem"), l.signingKey(t, "agent/k2.pem")
			agent := l.startDownloader(t)
			i := newImporter(l.serve(t, serving{}))
			d, file := agentPackage(t, "1.0.0", 1, k1)
			l.put(t, "agent/1.0.0", d.unpack(file)...)
			if unreadable {
				require.NoError(t, os.Chmod(l.at("agent/1.0.0"), 0))
			}
			i.store(t, d.sign(t, k2))
			live := i.livePackages(t)
			require.Len(t, live, 1)
			require.Equal(t, available, live[0].GetState())
			require.Len(t, live[0].GetKeyIds(), map[bool]int{false: 2, true: 1}[unreadable])
			agent.requireDownloads(t, "1.0.0")
		})
	}
}

// TestLeakedKeyDoesNotBlockLaterRules (06.20 mục 15, ca 11): kẻ có khoá đã lộ từng nhập một gói luật
// mang số rất lớn. Gỡ khoá đó thì bản thật có số nhỏ hơn lại nhập được.
func TestLeakedKeyDoesNotBlockLaterRules(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	leaked, good := l.signingKey(t, "rules/lo.pem"), l.signingKey(t, "rules/tot.pem")
	service := l.start(t, serving{})
	i := newImporter(service.client)
	rules := func(version string, key *ecdsa.PrivateKey) []byte {
		return newDraft(t, packagecontract.KindRules, version, part{packagecontract.RulesFileName, []byte(version)}).sign(t, key)
	}
	i.store(t, rules("999999.0.0", leaked))
	i.refuse(t, rules("2.0.0", good), contract.ReasonNotNewer)
	require.Len(t, service.importer.TrustedRuleKeys(), 2)

	l.revoke(t, "rules/lo.pem")
	service = l.restart(t, service)
	i.client = service.client
	i.store(t, rules("2.0.0", good))
	require.Equal(t, map[string]updatev1.PackageState{"999999.0.0": locked, "2.0.0": available}, i.states(t))
	require.Len(t, service.importer.TrustedRuleKeys(), 1)
	i.refuse(t, rules("1.0.0", good), contract.ReasonNotNewer)
}

// TestCopiesOfALockedPackage (06.20 mục 7.1 và 7.4): gói bị khoá có nhiều bản trong kho. Bản đủ tệp
// ở .locked/<package_id>, không bản nào bị xoá khi chưa bản nào dùng được, và đặt lại khoá thì chỉ
// còn một bản.
func TestCopiesOfALockedPackage(t *testing.T) {
	t.Parallel()
	type copies struct{ home, cell, trash []int } // Các tệp có ở mỗi chỗ, theo thứ tự của unpack; nil là không có thư mục.
	whole := []int{0, 1, 2}
	tests := []struct {
		name    string // Tên ca.
		have    copies // Kho lúc khoá vừa bị gỡ.
		cell    []int  // .locked/<package_id> sau khi khoá.
		unowned int    // Số thư mục khác còn lại.
	}{
		{name: "đủ ở cả hai chỗ", have: copies{home: whole, cell: whole}, cell: whole, unowned: 1},
		{name: "bản ở .locked chép dở, chưa có phần đầu", have: copies{home: whole, cell: []int{1}}, cell: whole, unowned: 1},
		{name: "bản ở .locked thiếu một tệp", have: copies{home: whole, cell: []int{0, 1}}, cell: whole, unowned: 1},
		{name: "bản ở chỗ Agent tải thiếu tệp", have: copies{home: []int{0, 1}, cell: whole}, cell: whole, unowned: 1},
		{name: "bản duy nhất ở .trash", have: copies{trash: whole}, cell: whole},
		{name: "không bản nào có phần đầu", have: copies{home: []int{1, 2}, cell: []int{1}}, cell: []int{1}, unowned: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			d, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
			agent := l.startDownloader(t)
			service := l.start(t, serving{})
			i := newImporter(service.client)
			id := i.store(t, file).GetPackageId()
			original := l.tree(t)
			service.stop()
			require.NoError(t, os.RemoveAll(l.at("agent/1.0.0")))
			parts := d.unpack(file)
			pick := func(files []int) (out []part) {
				for _, n := range files {
					out = append(out, parts[n])
				}
				return out
			}
			for dir, files := range map[string][]int{"agent/1.0.0": tt.have.home, ".locked/" + id: tt.have.cell, ".trash/" + id: tt.have.trash} {
				if files != nil {
					l.put(t, dir, pick(files)...)
				}
			}
			before := l.tree(t)
			l.revoke(t, "agent/k1.pem")
			service = l.start(t, serving{})
			i.client = service.client
			var settled map[string]string
			for n := range 2 {
				agent.requireGone(t, "1.0.0", "edr-agent.msi", "edrdrv.sys")
				require.Equal(t, locked, i.states(t)["1.0.0"])
				tree := l.tree(t)
				require.Equal(t, contentsOf(before), contentsOf(tree), "chưa bản nào dùng được thì không bản nào bị xoá")
				var cell []string
				for name := range tree {
					if file, ok := strings.CutPrefix(name, ".locked/"+id+"/"); ok {
						cell = append(cell, file)
					}
				}
				var want []string
				for _, f := range pick(tt.cell) {
					want = append(want, f.name)
				}
				require.ElementsMatch(t, want, cell)
				if n > 0 {
					require.Equal(t, settled, tree, "lượt soát thứ hai không đổi gì")
				}
				service.sweep(t)
				settled = l.tree(t)
				require.InDelta(t, tt.unowned, service.gauge(t, "edr_update_unowned_dirs"), 0)
			}

			l.trust(t, "agent/k1.pem")
			service = l.restart(t, service)
			i.client = service.client
			service.sweep(t)
			if len(tt.cell) == len(whole) {
				require.Equal(t, available, i.states(t)["1.0.0"])
				for name, sum := range original {
					require.Equal(t, sum, l.tree(t)[name])
				}
				agent.requireDownloads(t, "1.0.0")
			} else {
				require.Equal(t, missing, i.states(t)["1.0.0"])
			}
		})
	}
}

// TestOperatorCopiesTheResignedPackage: người vận hành cứu một gói bị khoá bằng cách chép bản đã ký
// thêm vào kho, từng tệp một, trong khi soát kho chạy sau mỗi tệp. Không tệp nào của họ bị dời khi
// đang chép; chép xong thì gói trở lại và chỉ còn một bản.
func TestOperatorCopiesTheResignedPackage(t *testing.T) {
	t.Parallel()
	for where, dir := range map[string]string{"chỗ Agent tải": "agent/1.0.0", ".locked dưới tên lạ": ".locked/" + uuid.NewString()} {
		for order, reverse := range map[string]bool{"package.manifest trước": false, "package.manifest sau cùng": true} {
			t.Run(where+", "+order, func(t *testing.T) {
				t.Parallel()
				l := newLab(t)
				k1, k2 := l.signingKey(t, "agent/k1.pem"), l.signingKey(t, "agent/k2.pem")
				agent := l.startDownloader(t)
				service := l.start(t, serving{})
				i := newImporter(service.client)
				d, file := agentPackage(t, "1.0.0", 1, k1)
				id := i.store(t, file).GetPackageId()
				l.revoke(t, "agent/k1.pem")
				service = l.restart(t, service)
				i.client = service.client
				files := d.unpack(d.sign(t, k1, k2))
				if reverse {
					slices.Reverse(files)
				}
				for n, f := range files {
					l.put(t, dir, f)
					before := l.tree(t)
					service.sweep(t)
					if n < len(files)-1 {
						require.Equal(t, before, l.tree(t), "vừa chép xong %s", f.name)
						require.NotEqual(t, available, i.states(t)["1.0.0"])
					}
				}
				require.Equal(t, available, i.states(t)["1.0.0"])
				require.Equal(t, id, i.packageID(t, "1.0.0"))
				service.sweep(t)
				require.Len(t, l.tree(t), 3)
				require.Zero(t, service.gauge(t, "edr_update_unowned_dirs"))
				agent.requireDownloads(t, "1.0.0")
			})
		}
	}
}

// revocationStories là hai việc của lúc khởi động mà dịch vụ có thể bị dừng ở giữa: khoá các gói
// của một khoá vừa gỡ, và mở khoá chúng khi khoá trở lại.
func revocationStories() []story {
	idle := func(*testing.T, importer, *stage) error { return nil } // Không ai bấm gì.
	prepare := func(t *testing.T, s *stage) revokedStore {
		t.Helper()
		var built revokedStore
		built, s.upload = s.fillRevokedStore(t, s.sender)
		for _, version := range onlyK1 {
			s.ids = append(s.ids, built.ids[version])
		}
		s.want = map[string]string{}
		for name, sum := range s.tree(t) {
			parts := strings.SplitN(name, "/", 3) // Loại gói, phiên bản, tên tệp.
			switch {
			case parts[0] == ".staging": // Lượt nhận dở bị bỏ.
			case slices.Contains(onlyK1, parts[1]):
				s.want[path.Join(".locked", built.ids[parts[1]], parts[2])] = sum
			default:
				s.want[name] = sum
			}
		}
		s.revoke(t, "agent/k1.pem")
		return built
	}
	return []story{
		{
			name:    "gỡ khoá",
			prepare: func(t *testing.T, s *stage) { prepare(t, s) },
			drive:   idle,
			check: func(t *testing.T, i importer, s *stage) {
				for version, state := range i.states(t) {
					want := locked
					switch version {
					case "3.4.0", "3.5.0":
						want = removing
					case "3.6.0", "3.7.0":
						want = available
					}
					require.Equal(t, want, state, version)
				}
				for _, id := range s.ids {
					require.Contains(t, s.rowState(t, id), "locked")
				}
				s.requireNothingRevoked(t)
				require.Len(t, s.audit(t, "package.lock"), len(onlyK1))
				rows := s.audit(t, "package.import")
				require.Equal(t, string(packagecontract.ReasonSignature), rows[len(rows)-1].Reason)
				require.Len(t, rows, 8+1, "tám lần nhập và một lượt hỏng")
			},
		},
		{
			name: "đặt lại khoá",
			prepare: func(t *testing.T, s *stage) {
				built := prepare(t, s)
				s.start(t, serving{}).stop() // Khoá xong mọi gói.
				s.trust(t, "agent/k1.pem")
				for name, sum := range s.want {
					for _, version := range []string{"3.0.0", "3.4.0"} { // Hai gói đủ tệp trở về chỗ cũ.
						if file, ok := strings.CutPrefix(name, ".locked/"+built.ids[version]+"/"); ok {
							delete(s.want, name)
							s.want[path.Join("agent", version, file)] = sum
						}
					}
				}
			},
			drive: idle,
			check: func(t *testing.T, i importer, s *stage) {
				var states []string
				for _, id := range s.ids {
					states = append(states, s.rowState(t, id))
				}
				require.Equal(t, []string{"available", "missing", "missing", "missing", "removing/available", "removing/missing"}, states)
				require.Len(t, s.audit(t, "package.unlock"), 2)
				require.Len(t, s.audit(t, "package.missing"), 4+4)
			},
		},
	}
}

// TestRevokingWaitsForTheDatabase (06.20 mục 7.4): PostgreSQL chưa trả lời lúc khởi động thì dịch vụ
// vẫn mở cổng, và việc khoá gói được làm ngay ở lượt soát đầu tiên khi có lại database.
func TestRevokingWaitsForTheDatabase(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	d := newDraft(t, packagecontract.KindAgent, "2.0.0", twoParts()...)
	key := l.signingKey(t, "agent/k1.pem")
	_, file := agentPackage(t, "1.0.0", 1, key)
	agent := l.startDownloader(t)
	service := l.start(t, serving{})
	i := newImporter(service.client)
	i.store(t, file)
	half := d.sign(t, key)
	upload := i.begin(t, len(half)).GetUploadId()
	_, err := i.append(t, upload, half, 0)
	require.NoError(t, err)
	l.revoke(t, "agent/k1.pem")
	service.stop()
	l.outage(t, true)
	service = l.start(t, serving{})
	i.client = service.client
	_, err = i.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: i.actor})
	require.Equal(t, codes.Unavailable, status.Code(err))
	l.outage(t, false)
	service.sweep(t)
	agent.requireGone(t, "1.0.0", "edr-agent.msi")
	require.Equal(t, locked, i.states(t)["1.0.0"])
	require.Equal(t, string(packagecontract.ReasonSignature), i.settled(t, upload).GetErrorCode())
}

// TestReadOnlyRoleSeesTheLock: tình trạng "Khoá đã gỡ" hiện với cả vai trò chỉ xem,
// vì đó là cách mọi người biết việc gỡ khoá đã xong.
func TestReadOnlyRoleSeesTheLock(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	_, file := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k1.pem"))
	service := l.start(t, serving{})
	newImporter(service.client).store(t, file)
	l.revoke(t, "agent/k1.pem")
	service = l.restart(t, service)
	got, err := service.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: actor(auth.RoleReadOnly)})
	require.NoError(t, err)
	require.Equal(t, locked, got.GetPackages()[0].GetState())
	require.Len(t, got.GetPackages()[0].GetKeyIds(), 1)
}
