package updateservice_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const (
	partBytes = contract.PartBytes // Cỡ mỗi phần, để dựng gói dài đúng số phần cần thử.
	mib       = 1 << 20
)

// releasedAt là giờ phát hành của mọi gói trong test, tròn giây như trong manifest.
var releasedAt = time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)

// draft là một gói chưa ký mà test dựng trong vai bên phát hành.
type draft struct {
	manifest packagecontract.Manifest // Thông tin gói, đã có danh sách tệp.
	content  []byte                   // Các tệp nối liền theo thứ tự trong manifest.
}

// newDraft dựng gói loại kind từ các tệp, theo thứ tự tên rồi nội dung của từng cặp trong
// files. Gói luật có tên "windows-co-ban".
func newDraft(t *testing.T, kind packagecontract.Kind, version string, files ...part) draft {
	t.Helper()
	d := draft{manifest: packagecontract.Manifest{
		Kind:             kind,                     // Cũng là loại khoá phải ký.
		Version:          parseVersion(t, version), // Phiên bản của gói.
		MinServerVersion: parseVersion(t, "0.1.0"), // Server nào cũng đủ mới.
		ReleasedAt:       releasedAt,               // Thành giờ sửa của tệp trong kho.
	}}
	if kind == packagecontract.KindRules {
		d.manifest.Name, d.manifest.Title = "windows-co-ban", "Luật Windows cơ bản"
	}
	for _, f := range files {
		file, err := packagecontract.NewFile(f.name, bytes.NewReader(f.data))
		require.NoError(t, err)
		d.manifest.Files = append(d.manifest.Files, file)
		d.content = append(d.content, f.data...)
	}
	return d
}

// part là một tệp trong gói.
type part struct {
	name string // Tên trong gói.
	data []byte // Nội dung.
}

// noise sinh n byte trông ngẫu nhiên nhưng giống nhau ở mọi lần chạy. seed khác nhau cho nội
// dung khác nhau.
func noise(seed byte, n int) []byte {
	out := make([]byte, n)
	_, _ = rand.NewChaCha8([32]byte{seed}).Read(out) // Không bao giờ lỗi.
	return out
}

func parseVersion(t *testing.T, version string) packagecontract.Version {
	t.Helper()
	v, err := packagecontract.ParseVersion(version)
	require.NoError(t, err)
	return v
}

// header ký manifest bằng các khoá đã cho.
func (d draft) header(t *testing.T, keys ...*ecdsa.PrivateKey) packagecontract.Header {
	t.Helper()
	header, err := packagecontract.NewHeader(d.manifest)
	require.NoError(t, err)
	for _, key := range keys {
		require.NoError(t, header.AddSignature(key))
	}
	return header
}

// sign ghi ra cả tệp .edrpkg ký bằng các khoá đã cho.
func (d draft) sign(t *testing.T, keys ...*ecdsa.PrivateKey) []byte {
	t.Helper()
	return d.with(t, d.header(t, keys...))
}

// with ghi ra cả tệp .edrpkg với một phần đầu cho trước, để test sửa phần đầu.
func (d draft) with(t *testing.T, header packagecontract.Header) []byte {
	t.Helper()
	encoded, err := header.Encode()
	require.NoError(t, err)
	return append(encoded, d.content...)
}

// importer gửi gói như Console làm, dưới tên một người.
type importer struct {
	client updatev1.PackageAdminServiceClient // Cổng của Update Service.
	actor  *am.AdminActor                     // Người gửi; mọi phần cùng một người.
}

// newImporter là Administrator có phạm vi toàn bộ nhóm.
func newImporter(client updatev1.PackageAdminServiceClient) importer {
	return importer{client: client, actor: actor(auth.RoleAdministrator)}
}

// begin mở lượt cho một tệp dài size byte.
func (i importer) begin(t *testing.T, size int) *updatev1.PackageUpload {
	t.Helper()
	got, err := i.client.BeginUpload(t.Context(), &updatev1.BeginUploadRequest{Actor: i.actor, RequestId: uuid.NewString(),
		FileName: "goi.edrpkg", SizeBytes: uint64(size)}) // #nosec G115 -- cỡ do test chọn
	require.NoError(t, err)
	require.EqualValues(t, partBytes, got.GetPartBytes())
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_RECEIVING, got.GetUpload().GetState())
	return got.GetUpload()
}

// append gửi phần của file bắt đầu ở offset. Trả lượt sau đó hoặc lỗi gRPC.
func (i importer) append(t *testing.T, id string, file []byte, offset int) (*updatev1.PackageUpload, error) {
	t.Helper()
	got, err := i.client.AppendUpload(t.Context(), &updatev1.AppendUploadRequest{Actor: i.actor, RequestId: uuid.NewString(),
		UploadId: id, Offset: uint64(offset), Data: file[offset:min(offset+partBytes, len(file))]}) // #nosec G115 -- vị trí do test chọn
	return got.GetUpload(), err
}

// settled chờ server kiểm xong rồi trả lượt.
func (i importer) settled(t *testing.T, id string) *updatev1.PackageUpload {
	t.Helper()
	var last *updatev1.PackageUpload
	require.Eventually(t, func() bool {
		got, err := i.client.GetUpload(t.Context(), &updatev1.GetUploadRequest{Actor: i.actor, UploadId: id})
		last = got.GetUpload()
		return err == nil && last.GetState() != updatev1.UploadState_UPLOAD_STATE_VERIFYING
	}, waitLimit, 20*time.Millisecond, "lượt đứng ở đang kiểm")
	return last
}

// send gửi trọn một tệp như Console: từng phần một, dừng khi server đã kết luận. Trả lượt
// khi đã kết thúc.
func (i importer) send(t *testing.T, file []byte) *updatev1.PackageUpload {
	t.Helper()
	u := i.begin(t, len(file))
	for u.GetState() == updatev1.UploadState_UPLOAD_STATE_RECEIVING {
		_, err := i.append(t, u.GetUploadId(), file, int(u.GetReceivedBytes())) // #nosec G115 -- không quá cỡ tệp
		require.NoError(t, err)
		u = i.settled(t, u.GetUploadId())
	}
	return u
}

// store gửi một gói phải được nhận.
func (i importer) store(t *testing.T, file []byte) *updatev1.PackageUpload {
	t.Helper()
	u := i.send(t, file)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, u.GetState(), "%s %s", u.GetErrorCode(), u.GetErrorDetail())
	return u
}

// refuse gửi một gói phải bị từ chối với mã reason và trả lượt.
func (i importer) refuse(t *testing.T, file []byte, reason packagecontract.Reason) *updatev1.PackageUpload {
	t.Helper()
	u := i.send(t, file)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_FAILED, u.GetState())
	require.Equal(t, string(reason), u.GetErrorCode(), u.GetErrorDetail())
	return u
}

// unreadable thay cho mã băm của tệp không đọc được trong kết quả của tree.
const unreadable = "không đọc được"

// tree trả mã băm của mọi tệp trong kho theo đường dẫn, kể cả chỗ nhận và thùng rác.
//
// Dịch vụ dọn .staging và .trash sau khi lượt đã báo kết thúc, nên một tệp có thể biến mất đúng
// lúc đang duyệt. Tệp như vậy coi như không có; mất cả thư mục gốc thì vẫn là lỗi. Tệp mà test đã
// cố ý bỏ quyền đọc thì mang chữ unreadable thay cho mã băm: nó có thể còn nằm trong .trash, và
// requireTree chờ tới khi nó được dọn.
func (l *lab) tree(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	require.NoError(t, filepath.WalkDir(l.storeDir, func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path != l.storeDir {
			return nil
		}
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path) // #nosec G304 -- thư mục tạm của test
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		name, _ := filepath.Rel(l.storeDir, path) // Luôn nằm dưới storeDir.
		if errors.Is(err, fs.ErrPermission) {
			out[name] = unreadable
			return nil
		}
		sum := sha256.Sum256(data)
		out[name] = hex.EncodeToString(sum[:])
		return err
	}))
	return out
}

// requireTree đòi kho có đúng các tệp want. Chờ một lúc vì chỗ nhận được dọn sau khi lượt đã
// kết thúc.
func (l *lab) requireTree(t *testing.T, want map[string]string) {
	t.Helper()
	if !l.eventually(t, func() bool { return equalTrees(want, l.tree(t)) }) {
		require.Equal(t, want, l.tree(t))
	}
}

// eventually chờ tới khi ok đúng. Trả false khi quá 5 giây.
func (l *lab) eventually(t *testing.T, ok func() bool) bool {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for !ok() {
		select {
		case <-deadline.C:
			return false
		case <-tick.C:
		}
	}
	return true
}

func equalTrees(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for name, sum := range a {
		if b[name] != sum {
			return false
		}
	}
	return true
}

// auditRow là phần của một bản ghi kiểm toán mà test so.
type auditRow struct {
	Action, Outcome, Reason string         // Việc, kết quả và mã lý do.
	ActorType, ActorID      string         // Ai làm.
	ObjectType, ObjectID    string         // Lên cái gì.
	Details                 map[string]any // Bằng chứng riêng.
}

// audit trả mọi bản ghi kiểm toán của một việc, theo mã lý do.
func (l *lab) audit(t *testing.T, action string) []auditRow {
	t.Helper()
	rows, err := l.admin.QueryContext(t.Context(), `SELECT action, outcome, coalesce(reason_code, ''), actor_type, actor_id,
		object_type, coalesce(object_id, ''), coalesce(details, '{}') FROM audit_events WHERE action = $1 ORDER BY reason_code NULLS FIRST, id`, action)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []auditRow
	for rows.Next() {
		var row auditRow
		var details []byte
		require.NoError(t, rows.Scan(&row.Action, &row.Outcome, &row.Reason, &row.ActorType, &row.ActorID, &row.ObjectType, &row.ObjectID, &details))
		require.NoError(t, json.Unmarshal(details, &row.Details))
		out = append(out, row)
	}
	require.NoError(t, rows.Err())
	return out
}

// livePackages trả gói đang có trong kho theo đúng câu trả lời mà trang nhận.
func (i importer) livePackages(t *testing.T) []*updatev1.StoredPackage {
	t.Helper()
	got, err := i.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: i.actor})
	require.NoError(t, err)
	return got.GetPackages()
}

// TestImportPutsEveryFileInTheStore (06.20 mục 15, ca 4): gói Agent 96 MB gửi theo phần vào
// kho đủ tệp, đúng nội dung, giờ sửa bằng giờ phát hành, và để lại đúng một bản ghi kiểm
// toán. Ngay sau phần đầu tiên đã biết loại gói, phiên bản, giờ phát hành và số tệp.
func TestImportPutsEveryFileInTheStore(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	files := []part{{"edr-agent.msi", noise(1, 60*mib+13)}, {"edrdrv.sys", noise(2, 7)}, {"edr-agent.exe", noise(3, 36*mib)}}
	d := newDraft(t, packagecontract.KindAgent, "1.1.0", files...)
	file := d.sign(t, key)
	i := newImporter(l.serve(t, serving{}))

	u := i.begin(t, len(file))
	u, err := i.append(t, u.GetUploadId(), file, 0)
	require.NoError(t, err)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_RECEIVING, u.GetState())
	require.Equal(t, updatev1.StoredPackageKind_STORED_PACKAGE_KIND_AGENT, u.GetKind())
	require.Equal(t, "1.1.0", u.GetVersion())
	require.Equal(t, releasedAt, u.GetReleasedAt().AsTime())
	require.EqualValues(t, 3, u.GetFileCount())
	require.EqualValues(t, len(file), u.GetSizeBytes())
	require.NoFileExists(t, filepath.Join(l.storeDir, "agent/1.1.0/package.manifest"), "gói gửi dở không được ở chỗ Agent tải")

	for u.GetReceivedBytes() < u.GetSizeBytes() {
		u, err = i.append(t, u.GetUploadId(), file, int(u.GetReceivedBytes())) // #nosec G115 -- không quá cỡ tệp
		require.NoError(t, err)
	}
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_VERIFYING, u.GetState(), "phần cuối tự chuyển sang kiểm")
	u = i.settled(t, u.GetUploadId())
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, u.GetState(), u.GetErrorCode())
	require.False(t, u.GetAlreadyStored())

	want := map[string]string{"agent/1.1.0/package.manifest": hexSum(file[:len(file)-len(d.content)])}
	for _, f := range files {
		want["agent/1.1.0/"+f.name] = hexSum(f.data)
	}
	l.requireTree(t, want) // .staging cũng phải trống.
	for name := range want {
		info, err := os.Stat(filepath.Join(l.storeDir, name))
		require.NoError(t, err)
		require.Equal(t, releasedAt, info.ModTime().UTC(), name)
		require.Equal(t, fs.FileMode(0o644), info.Mode(), "%s: Agent Gateway chạy bằng user khác", name)
	}

	live := i.livePackages(t)
	require.Len(t, live, 1)
	require.Equal(t, u.GetPackageId(), live[0].GetPackageId())
	require.Equal(t, updatev1.PackageState_PACKAGE_STATE_AVAILABLE, live[0].GetState())
	require.EqualValues(t, len(d.content), live[0].GetTotalBytes())
	require.Equal(t, "quan-tri", live[0].GetImportedByName())
	rows := l.audit(t, "package.import")
	require.Len(t, rows, 1)
	require.Equal(t, "success", rows[0].Outcome)
	require.Equal(t, i.actor.GetUserId(), rows[0].ActorID)
	require.Equal(t, []string{"package", u.GetPackageId()}, []string{rows[0].ObjectType, rows[0].ObjectID})
	require.Equal(t, live[0].GetManifestSha256(), rows[0].Details["content_id"])
}

func hexSum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// TestRejectedPackageLeavesTheStoreAlone (06.20 mục 15, ca 5, 6 và 14): mỗi loại gói xấu bị
// từ chối với mã riêng, có một bản ghi kiểm toán, và kho giữ nguyên từng byte.
func TestRejectedPackageLeavesTheStoreAlone(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key, contentKey := l.signingKey(t, "agent/k1.pem"), l.signingKey(t, "content/k2.pem")
	stranger := newLab(t).signingKey(t, "agent/la.pem") // Khoá không nằm trong thư mục khoá của lab này.
	i := newImporter(l.serve(t, serving{}))
	big := []part{{"edr-agent.msi", noise(1, 5*mib)}, {"edrdrv.sys", noise(2, 2*mib)}}
	good := newDraft(t, packagecontract.KindAgent, "1.0.0", big...)
	i.store(t, good.sign(t, key))
	before := l.tree(t)

	next := newDraft(t, packagecontract.KindAgent, "1.1.0", big...)
	flipped := next.sign(t, key)
	flipped[len(flipped)-1] ^= 1 // Byte cuối thuộc tệp thứ hai.
	badHeader := next.sign(t, key)
	badHeader[20] ^= 1         // Một byte trong manifest: chữ ký số không còn khớp.
	whole := next.sign(t, key) // Ký một lần: độ dài chữ ký số thay đổi giữa các lần ký.
	newer := next
	newer.manifest.MinServerVersion = parseVersion(t, "999.0.0")
	future := next
	future.manifest.ReleasedAt = time.Now().Add(48 * time.Hour).Truncate(time.Second)

	tests := []struct {
		name     string                 // Tên ca.
		file     []byte                 // Tệp người dùng chọn.
		reason   packagecontract.Reason // Mã phải nhận.
		detail   string                 // Phần thay đổi của lý do.
		received int                    // Số byte server ghi nhận. 0: hỏng ngay ở phần đầu tiên.
	}{
		{name: "sửa một byte trong tệp thứ hai", file: flipped, reason: packagecontract.ReasonHashMismatch, detail: "edrdrv.sys", received: len(flipped)},
		{name: "sửa một byte trong manifest", file: badHeader, reason: packagecontract.ReasonSignature},
		{name: "khoá lạ", file: next.sign(t, stranger), reason: packagecontract.ReasonSignature},
		{name: "khoá của loại gói khác", file: next.sign(t, contentKey), reason: packagecontract.ReasonWrongKey},
		{name: "không phải gói", file: noise(9, 5*mib), reason: packagecontract.ReasonFormat},
		{name: "thừa một byte", file: append(bytes.Clone(whole), 0), reason: packagecontract.ReasonSizeMismatch},
		{name: "thiếu một byte", file: whole[:len(whole)-1], reason: packagecontract.ReasonSizeMismatch},
		{name: "cần server mới hơn", file: newer.sign(t, key), reason: packagecontract.ReasonServerTooOld, detail: "999.0.0"},
		{name: "giờ phát hành ở tương lai", file: future.sign(t, key), reason: packagecontract.ReasonManifest, detail: "released_at_unix"},
	}
	for _, tt := range tests { // Chạy lần lượt: cả hệ thống chỉ có một lượt mỗi lúc.
		t.Run(tt.name, func(t *testing.T) {
			u := i.refuse(t, tt.file, tt.reason)
			require.Equal(t, tt.detail, u.GetErrorDetail())
			require.EqualValues(t, tt.received, u.GetReceivedBytes(), "mọi lỗi thấy được ở phần đầu phải báo ngay")
			require.Empty(t, u.GetPackageId())
			l.requireTree(t, before)
			require.Len(t, i.livePackages(t), 1)
			var failures []auditRow
			for _, row := range l.audit(t, "package.import") {
				if row.ObjectID == u.GetUploadId() {
					failures = append(failures, row)
				}
			}
			require.Len(t, failures, 1)
			require.Equal(t, []string{"failure", string(tt.reason), "package_upload"}, []string{failures[0].Outcome, failures[0].Reason, failures[0].ObjectType})
			require.Equal(t, "goi.edrpkg", failures[0].Details["file_name"])
		})
	}
}

// TestMinServerVersionIsInclusive (06.20 mục 15, ca 14): gói cần đúng phiên bản server đang
// chạy, hoặc cũ hơn, thì được nhận.
func TestMinServerVersionIsInclusive(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	i := newImporter(l.serve(t, serving{}))
	for version, minServer := range map[string]string{"1.0.0": packagecontract.ServerVersion, "1.1.0": "0.0.1"} {
		d := newDraft(t, packagecontract.KindAgent, version, part{"a.bin", []byte(version)})
		d.manifest.MinServerVersion = parseVersion(t, minServer)
		i.store(t, d.sign(t, key))
	}
	require.Len(t, i.livePackages(t), 2)
}

// TestResentPartIsNotWrittenTwice (06.20 mục 6.1): gửi lại phần vừa nhận thì không đổi gì;
// gửi nhảy cóc thì 409 kèm số byte đã nhận; hai yêu cầu giống hệt chạy cùng lúc vẫn ra một
// gói đúng.
func TestResentPartIsNotWrittenTwice(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	d := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", noise(1, 3*partBytes)})
	file := d.sign(t, key)
	i := newImporter(l.serve(t, serving{}))
	id := i.begin(t, len(file)).GetUploadId()
	for range 2 {
		u, err := i.append(t, id, file, 0)
		require.NoError(t, err)
		require.EqualValues(t, partBytes, u.GetReceivedBytes())
	}
	_, err := i.append(t, id, file, 2*partBytes)
	require.Equal(t, codes.Aborted, status.Code(err))
	require.Equal(t, contract.ReasonUploadOffset, rpcerr.Reason(err))
	require.Equal(t, strconv.Itoa(partBytes), rpcerr.Metadata(err)[contract.OffsetMetadata])
	_, err = i.client.AppendUpload(t.Context(), &updatev1.AppendUploadRequest{Actor: i.actor, UploadId: id, Offset: partBytes, Data: file[partBytes : partBytes+10]})
	require.Equal(t, contract.ReasonPartSize, rpcerr.Reason(err))

	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			u, err := i.append(t, id, file, partBytes)
			if err != nil || u.GetReceivedBytes() != 2*partBytes {
				t.Errorf("gửi trùng cùng lúc: %d byte, %v", u.GetReceivedBytes(), err)
			}
		})
	}
	group.Wait()
	for offset := 2 * partBytes; offset < len(file); offset += partBytes {
		_, err := i.append(t, id, file, offset)
		require.NoError(t, err)
	}
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, i.settled(t, id).GetState())
	// Phần cuối gửi lại sau khi đã xong: trả tình trạng, không phải lỗi.
	last := (len(file) - 1) / partBytes * partBytes
	u, err := i.append(t, id, file, last)
	require.NoError(t, err)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, u.GetState())
	require.Len(t, l.audit(t, "package.import"), 1)
}

// TestOneUploadAtATime (06.20 mục 15, ca 8): hai Administrator mở lượt cùng lúc thì chỉ một
// người được; người kia không gửi được vào lượt đó, và lần thử có kiểm toán; nhưng huỷ được
// nó để giải phóng chỗ.
func TestOneUploadAtATime(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	file := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", noise(1, 6*mib)}).sign(t, key)
	client := l.serve(t, serving{})
	people := []importer{newImporter(client), newImporter(client)}
	results := make([]*updatev1.BeginUploadResponse, len(people))
	failures := make([]error, len(people))
	var group sync.WaitGroup
	for n, i := range people {
		group.Go(func() {
			results[n], failures[n] = client.BeginUpload(t.Context(), &updatev1.BeginUploadRequest{Actor: i.actor, FileName: "a.edrpkg", SizeBytes: uint64(len(file))})
		})
	}
	group.Wait()
	winner, loser := 0, 1
	if failures[0] != nil {
		winner, loser = 1, 0
	}
	require.NoError(t, failures[winner])
	require.Equal(t, contract.ReasonUploadActive, rpcerr.Reason(failures[loser]))
	id := results[winner].GetUpload().GetUploadId()

	_, err := people[loser].append(t, id, file, 0)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Equal(t, auth.Forbidden, rpcerr.Reason(err))
	rows := l.audit(t, "package.import")
	require.Len(t, rows, 1)
	require.Equal(t, []string{"failure", auth.Forbidden, people[loser].actor.GetUserId(), id}, []string{rows[0].Outcome, rows[0].Reason, rows[0].ActorID, rows[0].ObjectID})

	_, err = people[winner].append(t, id, file, 0)
	require.NoError(t, err)
	require.NotEmpty(t, l.tree(t), "phần đã nhận nằm ở .staging")
	cancelled, err := client.CancelUpload(t.Context(), &updatev1.CancelUploadRequest{Actor: people[loser].actor, UploadId: id})
	require.NoError(t, err)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_CANCELLED, cancelled.GetUpload().GetState())
	l.requireTree(t, map[string]string{})
	rows = l.audit(t, "package.upload_cancel")
	require.Len(t, rows, 1)
	require.Equal(t, []string{"success", people[loser].actor.GetUserId(), id}, []string{rows[0].Outcome, rows[0].ActorID, rows[0].ObjectID})

	_, err = people[winner].append(t, id, file, partBytes)
	require.Equal(t, contract.ReasonUploadClosed, rpcerr.Reason(err))
	_, err = client.CancelUpload(t.Context(), &updatev1.CancelUploadRequest{Actor: people[winner].actor, UploadId: id})
	require.Equal(t, contract.ReasonUploadClosed, rpcerr.Reason(err))
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, people[loser].store(t, file).GetState(), "huỷ xong thì mở được lượt mới")
}

// removeRow đánh dấu một gói luật đã bị xoá và xoá thư mục của nó, đóng vai việc xoá mà không cần Detection engine.
// Gói Agent và bộ nhận diện thì test xoá thật (removal_test.go).
func (l *lab) removeRow(t *testing.T, packageID, dir string) {
	t.Helper()
	_, err := l.admin.ExecContext(t.Context(), `UPDATE package SET state = 'removed', state_before = NULL, remove_request_id = gen_random_uuid() WHERE package_id = $1`, packageID)
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(filepath.Join(l.storeDir, dir)))
}

// TestVersionBelongsToOneContentForever (06.20 mục 15, ca 11): cùng phiên bản mà nội dung
// khác bị từ chối, cả khi bản cũ còn lẫn khi đã xoá; đúng gói đã xoá thì nhập lại được.
func TestVersionBelongsToOneContentForever(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	service := l.start(t, serving{catalog: newCatalogHost(t).client(t), byHand: true})
	i := newImporter(service.client)
	original := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", []byte("bản gốc")}).sign(t, key)
	other := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", []byte("bản khác")}).sign(t, key)

	first := i.store(t, original)
	before := l.tree(t)
	i.refuse(t, other, contract.ReasonVersionReused)
	l.requireTree(t, before)
	service.removeNow(t, i, "1.0.0")
	i.refuse(t, other, contract.ReasonVersionReused)
	l.requireTree(t, map[string]string{})

	again := i.store(t, original)
	require.NotEqual(t, first.GetPackageId(), again.GetPackageId())
	require.False(t, again.GetAlreadyStored(), "gói đã xoá thì không phải là đang có")
	l.requireTree(t, before)
}

// TestOlderRulePackageIsRefused (06.20 mục 15, ca 11): gói luật cũ hơn bản lớn nhất từng
// nhập bị từ chối, kể cả khi bản đó đã xoá. Bản ký bằng khoá không còn tin thì không tính.
func TestOlderRulePackageIsRefused(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "rules/k3.pem")
	i := newImporter(l.serve(t, serving{}))
	rules := func(version string) []byte {
		return newDraft(t, packagecontract.KindRules, version, part{packagecontract.RulesFileName, []byte(`{"v":"` + version + `"}`)}).sign(t, key)
	}
	newest := i.store(t, rules("2.0.0"))
	require.Equal(t, "windows-co-ban", newest.GetName())
	i.refuse(t, rules("1.9.9"), contract.ReasonNotNewer)
	l.removeRow(t, newest.GetPackageId(), "rules/windows-co-ban/2.0.0")
	i.refuse(t, rules("1.9.9"), contract.ReasonNotNewer)
	// Gói giả ký bằng khoá đã lộ không được chặn mọi bản sau này.
	_, err := l.admin.ExecContext(t.Context(), `INSERT INTO package
		(package_id, kind, name, title, version, manifest_sha256, key_ids, min_server_version, released_at,
		 file_count, total_bytes, file_name, imported_by_name, imported_at, state, rule_review, remove_request_id)
		VALUES (gen_random_uuid(), 'rules', 'windows-co-ban', 'x', '999999.0.0', sha256('x'), '{0123456789abcdef}', '0.6.0', now(),
		 1, 10, 'x', 'x', now(), 'removed', 'waiting', gen_random_uuid())`)
	require.NoError(t, err)
	i.store(t, rules("2.0.1"))

	// Gói luật luôn được nhận lại trọn vẹn: mỗi lần nhập là một package_id mới.
	first := i.livePackages(t)[0].GetPackageId()
	again := i.store(t, rules("2.0.1"))
	require.True(t, again.GetAlreadyStored())
	require.NotEqual(t, first, again.GetPackageId())
	require.Len(t, i.livePackages(t), 1)
}

// TestReimportAnswersAfterTheFirstPart (06.20 mục 15, ca 12): gói đang có trong kho được
// nhận ra sau phần đầu tiên, không sinh bản thứ hai, có kiểm toán. Gói đã ký thêm bằng khoá
// mới thì kho nhận chữ ký số đó trong khi Agent vẫn đọc package.manifest bình thường.
func TestReimportAnswersAfterTheFirstPart(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	k1, k2 := l.signingKey(t, "agent/k1.pem"), l.signingKey(t, "agent/k2.pem")
	keys, err := packagecontract.LoadTrustedKeys(l.keysDir)
	require.NoError(t, err)
	i := newImporter(l.serve(t, serving{}))
	d := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", noise(1, 9*mib)})
	first := i.store(t, d.sign(t, k1))
	before := l.tree(t)

	again := i.store(t, d.sign(t, k1))
	require.EqualValues(t, partBytes, again.GetReceivedBytes(), "không phải gửi phần còn lại")
	require.True(t, again.GetAlreadyStored())
	require.False(t, again.GetSignaturesAdded())
	require.Equal(t, first.GetPackageId(), again.GetPackageId())
	l.requireTree(t, before)
	rows := l.audit(t, "package.import")
	require.Len(t, rows, 2)

	// Agent mở package.manifest trước khi nó bị thay, và nhiều Agent khác đọc liên tục.
	path := filepath.Join(l.storeDir, "agent/1.0.0/package.manifest")
	held, err := os.Open(path) // #nosec G304 -- thư mục tạm của test
	require.NoError(t, err)
	defer func() { _ = held.Close() }()
	stop := make(chan struct{})
	var readers sync.WaitGroup
	for range 4 {
		readers.Go(func() {
			for {
				data, err := os.ReadFile(path) // #nosec G304 -- thư mục tạm của test
				if err == nil {
					var header packagecontract.Header
					if header, err = packagecontract.ParseHeader(data); err == nil {
						_, err = header.Verify(keys)
					}
				}
				if err != nil {
					t.Errorf("Agent đọc package.manifest: %v", err)
					return
				}
				select {
				case <-stop:
					return
				default:
				}
			}
		})
	}
	signed := i.store(t, d.sign(t, k2))
	close(stop)
	readers.Wait()
	require.True(t, signed.GetAlreadyStored())
	require.True(t, signed.GetSignaturesAdded())
	require.Equal(t, first.GetPackageId(), signed.GetPackageId())
	old, err := io.ReadAll(held)
	require.NoError(t, err)
	require.Equal(t, before["agent/1.0.0/package.manifest"], hexSum(old), "tệp đang mở vẫn là bản cũ nguyên vẹn")

	p := l.verify(t, "agent/1.0.0")
	require.Len(t, p.KeyIDs, 2, "cả hai khoá đều kiểm được")
	live := i.livePackages(t)
	require.Len(t, live, 1)
	require.Len(t, live[0].GetKeyIds(), 2)
	// Nhập lại tệp gốc không được làm mất chữ ký số thứ hai.
	require.False(t, i.store(t, d.sign(t, k1)).GetSignaturesAdded())
	require.Len(t, l.verify(t, "agent/1.0.0").KeyIDs, 2)
}

// verify kiểm chữ ký số và mọi tệp của một gói trong kho như Agent làm sau khi tải.
func (l *lab) verify(t *testing.T, dir string) packagecontract.Package {
	t.Helper()
	keys, err := packagecontract.LoadTrustedKeys(l.keysDir)
	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(l.storeDir, dir, packagecontract.ManifestFileName)) // #nosec G304 -- thư mục tạm của test
	require.NoError(t, err)
	header, err := packagecontract.ParseHeader(data)
	require.NoError(t, err)
	p, err := header.Verify(keys)
	require.NoError(t, err)
	for _, want := range p.Manifest.Files {
		f, err := os.Open(filepath.Join(l.storeDir, dir, want.Name)) // #nosec G304 -- thư mục tạm của test
		require.NoError(t, err)
		require.NoError(t, want.CheckContent(f), want.Name)
		require.NoError(t, f.Close())
	}
	return p
}

// TestAddingASignatureKeepsTheGoodOnes (06.20 mục 15, ca 12a): chữ ký số hỏng trong gói gửi
// lên không đè lên chữ ký số đang tốt; đĩa gần đầy vẫn thêm được chữ ký số; đã đủ 4 khoá
// đang tin thì từ chối.
func TestAddingASignatureKeepsTheGoodOnes(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	var keys []*ecdsa.PrivateKey
	for _, name := range []string{"k1", "k2", "k3", "k4", "k5"} {
		keys = append(keys, l.signingKey(t, "agent/"+name+".pem"))
	}
	d := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", noise(1, 6*mib)})
	i := newImporter(l.serve(t, serving{}))
	i.store(t, d.sign(t, keys[0]))

	broken := d.header(t, keys[0], keys[1])
	broken.Signatures[0].DER[len(broken.Signatures[0].DER)-1] ^= 1
	require.True(t, i.store(t, d.with(t, broken)).GetSignaturesAdded())
	require.Len(t, l.verify(t, "agent/1.0.0").KeyIDs, 2)

	// Cùng kho, nhưng dịch vụ đòi còn trống nhiều hơn cả đĩa có.
	full := newImporter(l.serve(t, serving{minFree: 1 << 62}))
	require.True(t, full.store(t, d.sign(t, keys[2], keys[3])).GetSignaturesAdded())
	require.Len(t, l.verify(t, "agent/1.0.0").KeyIDs, packagecontract.MaxSignatures)
	other := newDraft(t, packagecontract.KindAgent, "1.1.0", part{"a.bin", noise(2, 5*mib)}).sign(t, keys[0])
	u := full.begin(t, len(other))
	_, err := full.append(t, u.GetUploadId(), other, 0)
	require.Equal(t, contract.ReasonStoreFull, rpcerr.Reason(err))
	require.EqualValues(t, 0, i.settled(t, u.GetUploadId()).GetReceivedBytes(), "lượt còn nguyên để gửi tiếp")
	_, err = full.client.CancelUpload(t.Context(), &updatev1.CancelUploadRequest{Actor: full.actor, UploadId: u.GetUploadId()})
	require.NoError(t, err)

	before := l.tree(t)
	i.refuse(t, d.sign(t, keys[4]), contract.ReasonSignatureLimit)
	l.requireTree(t, before)
	require.Equal(t, updatev1.PackageState_PACKAGE_STATE_AVAILABLE, i.livePackages(t)[0].GetState())
}

// TestDamagedPackageIsReplacedByReimport (06.20 mục 6.3): tệp trong kho hỏng mà cỡ không đổi
// thì nhập lại đúng gói phải lộ ra và thay nó, thay vì trả lời "đã có".
func TestDamagedPackageIsReplacedByReimport(t *testing.T) {
	t.Parallel()
	for name, size := range map[string]int{"gói nhiều phần": 6 * mib, "gói vừa một phần": 300 << 10} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			key := l.signingKey(t, "agent/k1.pem")
			i := newImporter(l.serve(t, serving{}))
			file := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", noise(1, size)}).sign(t, key)
			first := i.store(t, file)
			before := l.tree(t)
			require.NoError(t, os.WriteFile(filepath.Join(l.storeDir, "agent/1.0.0/a.bin"), noise(2, size), 0o600))

			again := i.store(t, file)
			require.EqualValues(t, len(file), again.GetReceivedBytes(), "phải gửi đủ để thay")
			require.NotEqual(t, first.GetPackageId(), again.GetPackageId())
			l.requireTree(t, before)
			live := i.livePackages(t)
			require.Len(t, live, 1)
			require.Equal(t, updatev1.PackageState_PACKAGE_STATE_AVAILABLE, live[0].GetState())
		})
	}
}

// TestStoreKeepsALimitedNumberOfPackages (06.20 mục 15, ca 13): gói vượt số cho phép của
// loại bị từ chối ngay ở phần đầu tiên. Xoá bớt một gói thì nhập được.
func TestStoreKeepsALimitedNumberOfPackages(t *testing.T) {
	t.Parallel()
	// Lấp kho bằng dòng của database: phép đếm không nhìn tệp. $1 là loại, $2 là số gói, $3 là
	// tên gói luật đầu tiên trong "mỗi tên một gói"; rỗng thì mọi gói cùng tên.
	const fill = `INSERT INTO package
		(package_id, kind, name, title, version, manifest_sha256, key_ids, min_server_version, released_at,
		 file_count, total_bytes, file_name, imported_by_name, imported_at, state, rule_review)
		SELECT gen_random_uuid(), $1::text, CASE WHEN $1::text <> 'rules' THEN '' WHEN $3 THEN 'goi-' || n ELSE 'windows-co-ban' END, '', '1.0.' || n,
		 sha256(n::text::bytea), '{0123456789abcdef}', '0.6.0', now(), 1, 10, 'x', 'x', now(),
		 CASE WHEN n % 2 = 0 THEN 'available' ELSE 'missing' END, CASE WHEN $1::text = 'rules' THEN 'waiting' END
		FROM generate_series(1, $2::int) AS n`
	tests := []struct {
		name  string               // Tên ca.
		kind  packagecontract.Kind // Loại gói.
		count int                  // Số gói đang có, bằng đúng trần.
		names bool                 // Mỗi gói luật một tên khác nhau.
	}{
		{name: "gói Agent thứ 11", kind: packagecontract.KindAgent, count: 10},
		{name: "bộ nhận diện thứ 6", kind: packagecontract.KindContent, count: 5},
		{name: "tên gói luật thứ 21", kind: packagecontract.KindRules, count: 20, names: true},
		{name: "phiên bản thứ 6 của một gói luật", kind: packagecontract.KindRules, count: 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			key := l.signingKey(t, string(tt.kind)+"/k.pem")
			_, err := l.admin.ExecContext(t.Context(), fill, string(tt.kind), tt.count, tt.names)
			require.NoError(t, err)
			i := newImporter(l.serve(t, serving{}))
			file := newDraft(t, tt.kind, "2.0.0", part{packagecontract.RulesFileName, []byte("{}")}).sign(t, key)
			require.Zero(t, i.refuse(t, file, contract.ReasonLimit).GetReceivedBytes())
			require.Empty(t, l.tree(t))
			_, err = l.admin.ExecContext(t.Context(), `UPDATE package SET state = 'removed', remove_request_id = gen_random_uuid() WHERE version = '1.0.1'`)
			require.NoError(t, err)
			i.store(t, file)
		})
	}
}

// TestDatabaseRefusalAfterTheSwapWithdrawsThePackage: gói đã được đổi sang chỗ Agent tải mà
// PostgreSQL không nhận dòng của nó thì lượt hỏng và gói phải rời khỏi chỗ đó. Agent không
// bao giờ tải được một gói mà kho không biết.
func TestDatabaseRefusalAfterTheSwapWithdrawsThePackage(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/k1.pem")
	service := l.start(t, serving{})
	i := newImporter(service.client)
	// Gói đang có thiếu một tệp nên lần nhập lại phải thay nó, tức là cũng phải trả nó về chỗ cũ.
	file := newDraft(t, packagecontract.KindAgent, "1.0.0", part{"a.bin", []byte("nội dung")}, part{"b.bin", []byte("tệp mất")}).sign(t, key)
	i.store(t, file)
	require.NoError(t, os.Remove(l.at("agent/1.0.0/b.bin")))
	service.sweep(t)
	require.Equal(t, missing, i.states(t)["1.0.0"])
	before := l.tree(t)
	_, err := l.admin.ExecContext(t.Context(), `ALTER TABLE package ADD CONSTRAINT chan CHECK (imported_at < '2000-01-01') NOT VALID`)
	require.NoError(t, err)

	i.refuse(t, file, contract.ReasonStoreFailed)
	l.requireTree(t, before) // Gói cũ trở về, vì dòng của nó vẫn sống.
	i.refuse(t, newDraft(t, packagecontract.KindAgent, "1.1.0", part{"a.bin", []byte("mới")}).sign(t, key), contract.ReasonStoreFailed)
	l.requireTree(t, before)
	require.Len(t, i.livePackages(t), 1)
}

// TestUploadsAreShownOnlyToWhoCanImport: danh sách lượt tải lên có tên người và tên tệp nên
// chỉ Administrator có phạm vi toàn bộ nhóm thấy; lượt mới nhất đứng trước.
func TestUploadsAreShownOnlyToWhoCanImport(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.signingKey(t, "agent/k1.pem")
	client := l.serve(t, serving{})
	i := newImporter(client)
	for range 12 {
		i.refuse(t, []byte("không phải gói"), packagecontract.ReasonFormat)
	}
	active := i.begin(t, 100)
	limited := actor(auth.RoleAdministrator)
	limited.AllGroups, limited.GroupIds = false, []string{uuid.NewString()}
	for name, tt := range map[string]struct {
		who  *am.AdminActor // Người xem.
		want int            // Số lượt phải thấy.
	}{
		"Administrator":                 {i.actor, 11}, // Lượt đang chạy và 10 lượt đã xong.
		"Administrator chỉ có một nhóm": {limited, 0},
		"SOC Analyst":                   {actor(auth.RoleSOCAnalyst), 0},
		"Read-only":                     {actor(auth.RoleReadOnly), 0},
	} {
		got, err := client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: tt.who})
		require.NoError(t, err, name)
		require.Len(t, got.GetUploads(), tt.want, name)
	}
	got, err := client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: i.actor})
	require.NoError(t, err)
	require.Equal(t, active.GetUploadId(), got.GetUploads()[0].GetUploadId())
}

// TestBeginUploadChecksWhatTheBrowserDeclares: tên tệp và cỡ do trình duyệt khai, nên phải
// đúng khuôn trước khi thành dòng trong database và trong log.
func TestBeginUploadChecksWhatTheBrowserDeclares(t *testing.T) {
	t.Parallel()
	client := newLab(t).serve(t, serving{})
	tests := []struct {
		name string // Tên ca.
		file string // Tên tệp khai.
		size uint64 // Cỡ khai.
	}{
		{name: "không tên", size: 10},
		{name: "tên quá dài", file: strings.Repeat("ă", contract.MaxFileNameRunes+1), size: 10},
		{name: "ký tự điều khiển", file: "a\nb.edrpkg", size: 10},
		{name: "tệp rỗng", file: "a.edrpkg"},
		{name: "quá cỡ", file: "a.edrpkg", size: uint64(contract.MaxUploadBytes) + 1},
		{name: "cỡ tràn số có dấu", file: "a.edrpkg", size: 1 << 63},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.BeginUpload(t.Context(), &updatev1.BeginUploadRequest{Actor: actor(auth.RoleAdministrator), FileName: tt.file, SizeBytes: tt.size})
			require.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}
	_, err := client.BeginUpload(t.Context(), &updatev1.BeginUploadRequest{Actor: actor(auth.RoleAdministrator), FileName: strings.Repeat("ă", contract.MaxFileNameRunes), SizeBytes: uint64(contract.MaxUploadBytes)})
	require.NoError(t, err)
}
