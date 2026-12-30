package updateservice_test

// Gói luật tự rời kho, và khoá đã gỡ ở phía luật (06.20 mục 7.2, 8.3 và 8.4; ca 16a, 22a và 22d của mục 15). Detection
// engine quyết bản nào đã bị thay hay đã bị gỡ; Update Service chỉ làm theo câu trả lời của lượt báo. Các bài về "ai bị
// thay" chạy với Detection engine thật, các bài cần một câu trả lời định sẵn thì dùng engineDouble.

import (
	"context"
	"crypto/ecdsa"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	engine "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// removedState là câu trả lời "gói này phải rời kho".
const removedState = dev1.RulePackageState_RULE_PACKAGE_STATE_REMOVED

// addRules nhập một gói luật tên name, ký bằng key, có hai luật; severity ngoài 1–6 làm cả hai bị từ chối. Trả mã lần
// nhập.
func (i importer) addRules(t *testing.T, name, version string, severity int, key *ecdsa.PrivateKey) string {
	t.Helper()
	d := rulePackage(t, version, rulesJSON(t, 2, name+" "+version, severity))
	d.manifest.Name = name
	return i.store(t, d.sign(t, key)).GetPackageId()
}

// versionsShown trả phiên bản của mọi gói trang đang hiện, tăng dần theo chữ. Các bài ở đây không đặt hai gói trùng
// phiên bản.
func (i importer) versionsShown(t *testing.T) []string {
	t.Helper()
	return slices.Sorted(maps.Keys(i.states(t)))
}

// stateName trả tình trạng của gói phiên bản version bằng một chữ ngắn, ví dụ "locked".
func (i importer) stateName(t *testing.T, version string) string {
	t.Helper()
	return strings.ToLower(strings.TrimPrefix(i.one(t, version).GetState().String(), "PACKAGE_STATE_"))
}

// requireNoFiles đòi kho không còn tệp nào của các phiên bản versions, kể cả trong .trash sau khi được dọn.
func (l *lab) requireNoFiles(t *testing.T, versions ...string) {
	t.Helper()
	left := func() []string {
		var out []string
		for path := range l.tree(t) {
			if strings.HasPrefix(path, ".trash/") || slices.ContainsFunc(versions, func(v string) bool { return strings.Contains(path, "/"+v+"/") }) {
				out = append(out, path)
			}
		}
		return out
	}
	if !l.eventually(t, func() bool { return len(left()) == 0 }) {
		require.Empty(t, left())
	}
}

// requireSystemRemovals đòi kiểm toán có đúng n lần hệ thống tự xoá, đều thành công.
func (l *lab) requireSystemRemovals(t *testing.T, n int) {
	t.Helper()
	rows := l.audit(t, "package.remove")
	require.Len(t, rows, n)
	for _, row := range rows {
		require.Equal(t, []string{"system", "success", "package"}, []string{row.ActorType, row.Outcome, row.ObjectType}, row.ObjectID)
	}
}

// drop gỡ gói id ở trang Gói luật, như Administrator làm khi đang thấy gói ở tình trạng state. Trả số luật vừa bị
// Tạm dừng.
func (h *engineHost) drop(t *testing.T, id string, state dev1.RulePackageState) uint32 {
	t.Helper()
	got, err := h.console(t).RemoveRulePackage(t.Context(), &dev1.RemoveRulePackageRequest{
		Actor:         actor(auth.RoleAdministrator), // Gỡ đòi Administrator có phạm vi toàn bộ nhóm.
		PackageId:     id,                            // Lần nhập cần gỡ.
		ExpectedState: state,                         // Gói đã đổi tình trạng thì Detection engine từ chối.
	})
	require.NoError(t, err)
	return got.GetPaused()
}

// TestReplacedRulePackagesLeaveTheStore (06.20 mục 15, ca 22a): bản đang áp dụng ở lại trong kho khi bản mới hơn bị từ
// chối. Bản bị từ chối rời kho khi có bản mới hơn nữa. Bản đang dùng rời kho khi bản mới được áp dụng, còn bản vừa được
// áp dụng ngay trước lúc nhập một bản mới hơn thì không.
func TestReplacedRulePackagesLeaveTheStore(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newEngineHost(t)
	key := l.signingKey(t, "rules/k1.pem")
	service := l.start(t, serving{rules: host.store(t), byHand: true})
	i := newImporter(service.client)
	const name = "windows-co-ban"

	first := i.addRules(t, name, "3.0.0", 4, key)
	service.report(t)
	host.apply(t, first)

	i.addRules(t, name, "3.1.0", 9, key) // Mức độ 9 không có, nên cả gói bị từ chối.
	service.report(t)
	require.Equal(t, []string{"3.0.0", "3.1.0"}, i.versionsShown(t), "bản mới bị từ chối thì bản đang áp dụng vẫn còn")
	require.Empty(t, l.audit(t, "package.remove"))

	third := i.addRules(t, name, "3.2.0", 4, key)
	service.report(t)
	require.Equal(t, []string{"3.0.0", "3.2.0"}, i.versionsShown(t), "bản bị từ chối không còn ai dùng được")
	host.apply(t, third)

	i.addRules(t, name, "3.3.0", 4, key) // Trước lượt báo nào, nên Update Service còn tưởng 3.2.0 đang chờ.
	service.report(t)
	require.Equal(t, []string{"3.2.0", "3.3.0"}, i.versionsShown(t))
	require.EqualValues(t, contract.Review(contract.ReviewApplied), i.one(t, "3.2.0").GetRuleReview())
	l.requireNoFiles(t, "3.0.0", "3.1.0")
	l.requireSystemRemovals(t, 2)
}

// TestRemovedPackageFilesLeaveTheStore (06.16 mục 23): gỡ gói ở trang Gói luật thì tệp của nó tự rời kho ở lượt báo kế
// tiếp, với gói đang dùng, gói đang chờ xem trước và gói bị từ chối. Trang Gói cập nhật không xoá được ba loại này (06.20
// mục 7.2), nên đây là đường duy nhất trả chỗ trong kho.
func TestRemovedPackageFilesLeaveTheStore(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newEngineHost(t)
	key := l.signingKey(t, "rules/k1.pem")
	service := l.start(t, serving{rules: host.store(t), byHand: true})
	i := newImporter(service.client)

	inUse := i.addRules(t, "windows-co-ban", "3.0.0", 4, key)
	service.report(t)
	host.apply(t, inUse)
	waiting := i.addRules(t, "linux-co-ban", "4.0.0", 4, key)
	broken := i.addRules(t, "may-chu", "5.0.0", 9, key) // Mức độ 9 không có, nên cả gói bị từ chối.
	service.report(t)
	require.Equal(t, map[string]dev1.RulePackageState{"3.0.0": applied, "4.0.0": pending, "5.0.0": rejected}, host.states(t))

	require.EqualValues(t, 2, host.drop(t, inUse, applied), "hai luật đang chạy của gói bị Tạm dừng")
	require.Zero(t, host.drop(t, waiting, pending))
	require.Zero(t, host.drop(t, broken, rejected))
	service.report(t)

	require.Empty(t, i.livePackages(t))
	l.requireNoFiles(t, "3.0.0", "4.0.0", "5.0.0")
	l.requireSystemRemovals(t, 3)
}

// TestReimportedRulePackageStaysAfterRemoval (06.20 mục 15, ca 22d, phần gỡ): gỡ gói rồi nhập lại đúng tệp đó trước lượt
// báo kế tiếp thì gói còn trong kho, được xem trước và áp dụng lại. Database của Update Service sau đó lùi về trước lúc
// gỡ, tức về mã lần nhập đã gỡ, thì gói đang dùng vẫn không bị xoá, và vẫn gỡ được bằng mã đó.
func TestReimportedRulePackageStaysAfterRemoval(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newEngineHost(t)
	key := l.signingKey(t, "rules/k1.pem")
	how := serving{rules: host.store(t), byHand: true}
	service := l.start(t, how)
	i := newImporter(service.client)
	d := rulePackage(t, "3.0.0", rulesJSON(t, 2, "Bản đầu.", 4))
	file := d.sign(t, key) // Một tệp duy nhất, để lần nhập sau đúng là nhập lại.

	first := i.store(t, file).GetPackageId()
	service.report(t)
	host.apply(t, first)
	service.report(t)
	before := l.snapshot(t) // Bản sao lưu lấy trước lúc gỡ.

	host.drop(t, first, applied)
	second := i.store(t, file).GetPackageId() // Người dùng nhập lại ngay, trước khi vòng báo kịp hỏi.
	require.NotEqual(t, first, second, "nhập lại là một lần nhập mới")
	service.report(t)
	require.Equal(t, []string{"3.0.0"}, i.versionsShown(t))
	require.Equal(t, map[string]dev1.RulePackageState{"3.0.0": pending}, host.states(t), "chờ xem trước lại từ đầu")
	require.Empty(t, l.audit(t, "package.remove"))
	host.apply(t, second)
	service.report(t)
	require.EqualValues(t, contract.Review(contract.ReviewApplied), i.one(t, "3.0.0").GetRuleReview())

	service.stop()
	l.restore(t, before)
	service = l.start(t, how)
	i.client = service.client
	require.Equal(t, first, i.one(t, "3.0.0").GetPackageId(), "database vừa lùi về mã đã gỡ")
	service.report(t)
	require.Equal(t, []string{"3.0.0"}, i.versionsShown(t), "gói đang dùng không bị coi là đã gỡ")
	require.EqualValues(t, contract.Review(contract.ReviewApplied), i.one(t, "3.0.0").GetRuleReview())
	require.Empty(t, l.audit(t, "package.remove"))

	require.EqualValues(t, 2, host.drop(t, first, applied))
	service.report(t)
	require.Empty(t, i.livePackages(t))
	l.requireNoFiles(t, "3.0.0")
}

// TestReimportDuringTheReportKeepsThePackage (06.16 mục 23): nhập lại chen vào giữa lúc vòng báo đã đọc danh sách và lúc
// nhận câu REMOVED của lần nhập cũ. Câu trả lời đó nói về lần nhập đã bị thay, nên tệp vừa nhập lại phải còn.
func TestReimportDuringTheReportKeepsThePackage(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{}
	key := l.signingKey(t, "rules/k1.pem")
	service := l.start(t, serving{rules: double, byHand: true})
	i := newImporter(service.client)
	d := rulePackage(t, "3.0.0", rulesJSON(t, 2, "Bản đầu.", 4))
	file := d.sign(t, key)
	first := i.store(t, file).GetPackageId()
	double.answers("3.0.0", removedState)
	var second string
	double.during = func() {
		double.during = nil // Chỉ chen một lần.
		second = i.store(t, file).GetPackageId()
	}

	service.report(t)

	require.NotEqual(t, first, second)
	require.Equal(t, second, i.one(t, "3.0.0").GetPackageId())
	require.Equal(t, available, i.one(t, "3.0.0").GetState())
	require.Empty(t, l.audit(t, "package.remove"))
}

// TestForgedHighVersionDoesNotBlockTheRealOne (06.20 mục 15, ca 22d, phần khoá đã gỡ): gói giả 999999.0.0 ký bằng khoá
// lộ đã được áp dụng. Gỡ khoá đó rồi thì bản thật có số nhỏ hơn vẫn nhập, giao và áp dụng được. Áp dụng xong, gói giả bị
// thay nên tự rời kho.
func TestForgedHighVersionDoesNotBlockTheRealOne(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newEngineHost(t)
	leaked, genuine := l.signingKey(t, "rules/lo.pem"), l.signingKey(t, "rules/that.pem")
	how := serving{rules: host.store(t), byHand: true}
	service := l.start(t, how)
	i := newImporter(service.client)
	const name = "windows-co-ban"

	forged := i.addRules(t, name, "999999.0.0", 4, leaked)
	service.report(t)
	host.apply(t, forged)

	service.stop()
	l.revoke(t, "rules/lo.pem")
	service = l.start(t, how)
	i.client = service.client
	id := i.addRules(t, name, "3.1.0", 4, genuine)
	service.report(t)
	require.Equal(t, []string{"3.1.0", "999999.0.0"}, i.versionsShown(t), "gói giả còn là bản đang dùng nên còn trong kho")
	require.Equal(t, map[string]dev1.RulePackageState{"999999.0.0": applied, "3.1.0": pending}, host.states(t))

	host.apply(t, id)
	service.report(t)
	require.Equal(t, []string{"3.1.0"}, i.versionsShown(t))
	require.Equal(t, map[string]dev1.RulePackageState{"3.1.0": applied}, host.states(t))
	l.requireNoFiles(t, "999999.0.0")
	l.requireSystemRemovals(t, 1)
}

// TestRemovedAnswerTakesThePackageOut (06.20 mục 7.2): Detection engine trả REMOVED thì gói rời kho dù đang thiếu tệp,
// bị khoá hay dùng được, một lần kiểm toán mỗi gói. Gói đã rời kho không còn nằm trong danh sách ở lượt sau.
func TestRemovedAnswerTakesThePackageOut(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{}
	kept, leaked := l.signingKey(t, "rules/k1.pem"), l.signingKey(t, "rules/k2.pem")
	service := l.start(t, serving{rules: double, byHand: true})
	i := newImporter(service.client)
	const name = "windows-co-ban"
	i.addRules(t, name, "3.0.0", 4, kept)
	i.addRules(t, name, "3.1.0", 4, leaked)
	i.addRules(t, name, "3.2.0", 4, kept)
	i.addRules(t, name, "3.3.0", 4, kept)
	require.NoError(t, os.RemoveAll(l.at("rules/"+name+"/3.0.0")))
	service.stop()
	l.revoke(t, "rules/k2.pem")
	service = l.start(t, serving{rules: double, byHand: true})
	i.client = service.client
	service.sweep(t)
	require.Equal(t, []string{"missing", "locked", "available"}, []string{i.stateName(t, "3.0.0"), i.stateName(t, "3.1.0"), i.stateName(t, "3.2.0")})

	for _, version := range []string{"3.0.0", "3.1.0", "3.2.0"} {
		double.answers(version, removedState)
	}
	double.answers("3.3.0", pending)
	service.report(t)
	require.Equal(t, []string{"3.3.0"}, i.versionsShown(t))
	l.requireNoFiles(t, "3.0.0", "3.1.0", "3.2.0")
	l.requireSystemRemovals(t, 3)
	require.Empty(t, double.versions(), "không gửi nội dung của gói sắp xoá")

	service.report(t)
	require.Len(t, double.lastReport(t).GetPackages(), 1)
	l.requireSystemRemovals(t, 3)
}

// TestRejectedPackageLeavesOnlyWhenATrustedNewerOneExists (06.20 mục 7.2): gói bị từ chối chỉ tự rời kho khi kho đã có
// phiên bản mới hơn của cùng tên mà khoá ký còn được tin. Bản mới hơn của tên khác, hay bản mà khoá đã gỡ, không tính.
func TestRejectedPackageLeavesOnlyWhenATrustedNewerOneExists(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{}
	kept, leaked := l.signingKey(t, "rules/k1.pem"), l.signingKey(t, "rules/k2.pem")
	service := l.start(t, serving{rules: double, byHand: true})
	i := newImporter(service.client)
	restart := func() {
		service.stop()
		service = l.start(t, serving{rules: double, byHand: true})
		i.client = service.client
		service.report(t)
	}
	i.addRules(t, "windows-co-ban", "3.0.0", 4, kept)
	double.answers("3.0.0", rejected)
	service.report(t)
	require.Equal(t, []string{"3.0.0"}, i.versionsShown(t), "chưa có bản nào mới hơn")

	i.addRules(t, "linux-co-ban", "4.0.0", 4, kept)
	i.addRules(t, "windows-co-ban", "3.1.0", 4, leaked)
	l.revoke(t, "rules/k2.pem")
	restart()
	require.Equal(t, []string{"3.0.0", "3.1.0", "4.0.0"}, i.versionsShown(t), "tên khác và khoá đã gỡ đều không thay được")
	require.Empty(t, l.audit(t, "package.remove"))

	l.trust(t, "rules/k2.pem")
	restart()
	require.Equal(t, []string{"3.1.0", "4.0.0"}, i.versionsShown(t))
	l.requireSystemRemovals(t, 1)
}

// TestStuckRuleRemovalIsRetried (06.20 mục 8.4): đĩa không cho dời gói thì gói đứng ở "Đang xoá", gói khác trong cùng
// lượt vẫn được giao, và lượt sau làm nốt.
func TestStuckRuleRemovalIsRetried(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]dev1.RulePackageState{"đã bị thay": removedState, "bị từ chối, đã có bản mới hơn": rejected} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l, double := newLab(t), &engineDouble{}
			key := l.signingKey(t, "rules/k1.pem")
			service := l.start(t, serving{rules: double, byHand: true})
			i := newImporter(service.client)
			i.addRules(t, "windows-co-ban", "3.0.0", 4, key)
			i.addRules(t, "windows-co-ban", "3.1.0", 4, key)
			double.answers("3.0.0", answer)
			double.answers("3.1.0", needed)
			home := l.at("rules/windows-co-ban")
			require.NoError(t, os.Chmod(home, 0o500))       // #nosec G302 -- chặn đổi tên bên trong.
			t.Cleanup(func() { _ = os.Chmod(home, 0o700) }) // #nosec G302 -- để thư mục tạm xoá được.

			service.report(t)
			require.Equal(t, removing, i.one(t, "3.0.0").GetState())
			require.Equal(t, []string{"3.1.0"}, double.versions(), "gói kẹt không làm gói khác phải chờ")
			require.Empty(t, l.audit(t, "package.remove"), "chưa có kết quả thì chưa ghi kiểm toán")

			require.NoError(t, os.Chmod(home, 0o700)) // #nosec G302 -- trả quyền.
			double.answers("3.1.0", pending)
			service.report(t)
			require.Equal(t, []string{"3.1.0"}, i.versionsShown(t))
			l.requireSystemRemovals(t, 1)
		})
	}
}

// TestRemovingRulePackageFollowsTheAnswer (06.20 mục 8.4): gói đang "Đang xoá" được làm nốt theo câu trả lời. NEEDED và
// REMOVED là được xoá; chờ xem trước và đang dùng thì gói trở về; không trả lời hay giá trị lạ thì đứng nguyên.
func TestRemovingRulePackageFollowsTheAnswer(t *testing.T) {
	t.Parallel()
	const unknown = dev1.RulePackageState(99) // Giá trị của một bản Detection engine mới hơn.
	for name, tt := range map[string]struct {
		answer dev1.RulePackageState // Câu trả lời; unspecified là không trả lời.
		want   string                // Cặp state/state_before sau lượt báo.
		reason string                // Mã lỗi ghi ở dòng; rỗng là không có.
	}{
		"chưa có nội dung": {answer: needed, want: "removed"},
		"đã gỡ":            {answer: removedState, want: "removed"},
		"chờ xem trước":    {answer: pending, want: "available", reason: contract.ReasonRemoveUnsupported},
		"đang dùng":        {answer: applied, want: "available", reason: contract.ReasonRemoveUnsupported},
		"bị từ chối":       {answer: rejected, want: "available", reason: contract.ReasonRemoveUnsupported},
		"giá trị lạ":       {answer: unknown, want: "removing/available"},
		"không trả lời":    {want: "removing/available"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l, double := newLab(t), &engineDouble{}
			key := l.signingKey(t, "rules/k1.pem") // Trước khi chạy dịch vụ: khoá chỉ được đọc lúc khởi động.
			service := l.start(t, serving{rules: double, byHand: true})
			i := newImporter(service.client)
			id := i.addRules(t, "windows-co-ban", "3.0.0", 4, key)
			l.startRemoving(t, id)
			if tt.answer != dev1.RulePackageState_RULE_PACKAGE_STATE_UNSPECIFIED {
				double.answers("3.0.0", tt.answer)
			}
			service.report(t)
			require.Equal(t, tt.want, l.rowState(t, id))
			if tt.want != "removed" {
				require.Equal(t, tt.reason, i.one(t, "3.0.0").GetRemoveError())
			}
			require.Empty(t, double.versions(), "không gửi nội dung của gói đang xoá")
		})
	}
}

// TestAnswerFromBeforeTheRemovalDoesNotCount (06.20 mục 8.4): gói sang "Đang xoá" trong lúc lời gọi đang chạy thì câu
// trả lời của lời gọi đó không tính, vì Detection engine có thể vừa nhận nội dung. Lượt sau mới quyết.
func TestAnswerFromBeforeTheRemovalDoesNotCount(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{}
	key := l.signingKey(t, "rules/k1.pem") // Trước khi chạy dịch vụ: khoá chỉ được đọc lúc khởi động.
	service := l.start(t, serving{rules: double, byHand: true})
	i := newImporter(service.client)
	id := i.addRules(t, "windows-co-ban", "3.0.0", 4, key)
	double.answers("3.0.0", needed)
	double.during = func() {
		double.during = nil
		l.startRemoving(t, id)
	}
	service.report(t)
	require.Equal(t, "removing/available", l.rowState(t, id), "câu trả lời NEEDED này có từ trước lúc bấm")
	service.report(t)
	require.Equal(t, "removed", l.rowState(t, id))
}

// lostAnswer là Detection engine nhận trọn gói rồi mất câu trả lời trên đường về: Update Service không biết bên kia đã
// giữ gói.
type lostAnswer struct{ dev1.RulePackageServiceClient }

func (l lostAnswer) PutRulePackage(ctx context.Context, req *dev1.PutRulePackageRequest, options ...grpc.CallOption) (*dev1.PutRulePackageResponse, error) {
	if _, err := l.RulePackageServiceClient.PutRulePackage(ctx, req, options...); err != nil {
		return nil, err
	}
	return nil, status.Error(codes.Unavailable, "mất kết nối sau khi bên kia đã lưu")
}

// TestPackageTheEngineNeverHeldCanBeDeleted (06.20 mục 15, ca 22c): gói luật bị khoá, thiếu tệp, hay bị Detection engine
// không nhận (INVALID_ARGUMENT) trước khi bên đó giữ nó thì vẫn là "Đang chờ" và Administrator xoá được. Không có đường
// này thì gói đó chiếm chỗ mãi.
func TestPackageTheEngineNeverHeldCanBeDeleted(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{put: map[string]putAnswer{"3.2.0": {err: rpcerr.New(codes.InvalidArgument, engine.Domain, "INVALID_PACKAGE", "sai khuôn")}}}
	kept, leaked := l.signingKey(t, "rules/k1.pem"), l.signingKey(t, "rules/k2.pem")
	service := l.start(t, serving{rules: double})
	i := newImporter(service.client)
	const name = "windows-co-ban"
	// Bên kia chưa hỏi nội dung, nên hai gói đầu chưa bao giờ được gửi.
	i.addRules(t, name, "3.0.0", 4, leaked)
	i.addRules(t, name, "3.1.0", 4, kept)
	service.stop()
	l.revoke(t, "rules/k2.pem")
	require.NoError(t, os.Remove(l.at("rules/"+name+"/3.1.0/"+packagecontract.RulesFileName)))
	double.answers("3.0.0", needed)
	double.answers("3.1.0", needed)
	double.answers("3.2.0", needed)
	service = l.start(t, serving{rules: double}) // Vòng báo tự chạy, như bản chạy thật.
	i.client = service.client
	i.addRules(t, name, "3.2.0", 4, kept)
	require.True(t, l.eventually(t, func() bool { return i.one(t, "3.2.0").GetRuleProblemCount() == 1 }), "trang nói Detection engine không nhận gói này")
	require.Equal(t, []string{"locked", "missing", "available"}, []string{i.stateName(t, "3.0.0"), i.stateName(t, "3.1.0"), i.stateName(t, "3.2.0")})

	for _, version := range []string{"3.0.0", "3.1.0", "3.2.0"} {
		id := i.one(t, version).GetPackageId()
		waiting, err := i.remove(t, id)
		require.NoError(t, err, version)
		require.False(t, waiting, version)
	}
	require.Empty(t, i.livePackages(t))
	require.Equal(t, []string{"3.2.0"}, double.versions(), "gói bị từ chối chỉ được gửi một lần; hai gói kia không bao giờ")
	l.requireNoFiles(t, "3.0.0", "3.1.0", "3.2.0")
	rows := l.audit(t, "package.remove")
	require.Len(t, rows, 3)
	for _, row := range rows {
		require.Equal(t, []string{"user", i.actor.GetUserId(), "success"}, []string{row.ActorType, row.ActorID, row.Outcome})
	}
}

// TestPackageTheEngineAlreadyHoldsStays (06.20 mục 15, ca 22c): Detection engine đã lưu gói mà câu trả lời bị mất, nên
// trang còn ghi "Đang chờ" và còn nút Xoá. Bấm Xoá thì lượt báo sau thấy bên kia đang giữ: gói trở về kèm lý do, và
// trang hiện đúng tình trạng.
func TestPackageTheEngineAlreadyHoldsStays(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newEngineHost(t)
	key := l.signingKey(t, "rules/k1.pem")
	service := l.start(t, serving{rules: lostAnswer{host.store(t)}, byHand: true})
	i := newImporter(service.client)
	id := i.addRules(t, "windows-co-ban", "3.0.0", 4, key)
	service.report(t)
	require.Equal(t, map[string]dev1.RulePackageState{"3.0.0": pending}, host.states(t))
	require.EqualValues(t, contract.Review(contract.ReviewWaiting), i.one(t, "3.0.0").GetRuleReview())
	kept := l.tree(t)

	require.NoError(t, i.press(t, id))
	service.report(t)
	got := i.one(t, "3.0.0")
	require.Equal(t, available, got.GetState())
	require.Equal(t, contract.ReasonRemoveUnsupported, got.GetRemoveError())
	require.EqualValues(t, contract.Review(contract.ReviewPending), got.GetRuleReview())
	require.Equal(t, kept, l.tree(t))
	rows := l.audit(t, "package.remove")
	require.Len(t, rows, 1)
	require.Equal(t, []string{"user", "failure", contract.ReasonRemoveUnsupported}, []string{rows[0].ActorType, rows[0].Outcome, rows[0].Reason})

	_, err := i.remove(t, id) // Giờ trang đã biết bên kia đang giữ, nên từ chối ngay.
	require.Equal(t, contract.ReasonRemoveUnsupported, rpcerr.Reason(err))
	require.Len(t, l.audit(t, "package.remove"), 2)
}

// TestTrustedKeysReachTheEngine (06.20 mục 15, ca 16a): gỡ khoá khi gói đang chờ xem trước, khi đã áp dụng, và khi gói đã
// rời kho. Lần nào bên nhận cũng được đúng danh sách khoá đang tin, để tự chặn gói nó còn giữ.
func TestTrustedKeysReachTheEngine(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{}
	signer, other := l.signingKey(t, "rules/k1.pem"), l.signingKey(t, "rules/k2.pem")
	signerID, err := packagecontract.KeyIDOf(&signer.PublicKey)
	require.NoError(t, err)
	otherID, err := packagecontract.KeyIDOf(&other.PublicKey)
	require.NoError(t, err)
	both := []string{signerID.String(), otherID.String()}
	service := l.start(t, serving{rules: double, byHand: true})
	i := newImporter(service.client)
	i.addRules(t, "windows-co-ban", "3.0.0", 4, signer)
	restart := func() {
		service.stop()
		service = l.start(t, serving{rules: double, byHand: true})
		i.client = service.client
		service.report(t)
	}
	// revoked gỡ khoá ký gói, kiểm danh sách tới bên nhận và số gói kèm theo, rồi đặt khoá lại.
	revoked := func(stage string, listed int) {
		t.Helper()
		service.report(t)
		require.ElementsMatch(t, both, double.lastReport(t).GetTrustedKeyIds(), stage)
		l.revoke(t, "rules/k1.pem")
		restart()
		require.Equal(t, []string{otherID.String()}, double.lastReport(t).GetTrustedKeyIds(), stage)
		require.Len(t, double.lastReport(t).GetPackages(), listed, stage)
		l.trust(t, "rules/k1.pem")
		restart()
	}
	double.answers("3.0.0", pending)
	revoked("đang chờ xem trước", 1)
	double.answers("3.0.0", applied)
	revoked("đã áp dụng", 1)
	double.answers("3.0.0", removedState)
	revoked("đã rời kho", 0)
}
