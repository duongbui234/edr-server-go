package detectionengine_test

// Kiểm việc gỡ gói luật qua cổng gRPC mTLS thật trên PostgreSQL thật (06.16 mục 23; các ca G11, G15 và G16 của mục 28).

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const (
	statePending  = dev1.RulePackageState_RULE_PACKAGE_STATE_PENDING_REVIEW // Gói đang chờ.
	stateRejected = dev1.RulePackageState_RULE_PACKAGE_STATE_REJECTED       // Gói bị từ chối.
	stateApplied  = dev1.RulePackageState_RULE_PACKAGE_STATE_APPLIED        // Gói đang dùng.
	stateRemoved  = dev1.RulePackageState_RULE_PACKAGE_STATE_REMOVED        // Lần nhập đã bị gỡ.
	modeDraft     = dev1.RuleMode_RULE_MODE_DRAFT
	modeTrial     = dev1.RuleMode_RULE_MODE_TRIAL
	modeAlert     = dev1.RuleMode_RULE_MODE_ALERT
	modePaused    = dev1.RuleMode_RULE_MODE_PAUSED
)

// drop gỡ lần nhập id bằng người who, khi người đó thấy gói ở tình trạng state.
func (a *packagesAPI) drop(ctx context.Context, who *am.AdminActor, id string, state dev1.RulePackageState) (uint32, error) {
	resp, err := a.admin.RemoveRulePackage(ctx, &dev1.RemoveRulePackageRequest{Actor: who, PackageId: id, ExpectedState: state})
	return resp.GetPaused(), err
}

// install giao, xem trước rồi áp dụng gói p qua gRPC, và trả mã lần nhập.
func (a *packagesAPI) install(t *testing.T, p *dev1.PutRulePackageRequest) string {
	t.Helper()
	id := p.GetPackage().GetPackageId()
	a.deliver(t, p)
	seen, err := a.look(t.Context(), administrator(), id)
	require.NoError(t, err)
	_, err = a.use(t.Context(), administrator(), id, seen.GetPreviewToken())
	require.NoError(t, err)
	return id
}

// byKey trả các luật của gói packName ở trang Luật, theo mã luật.
func (a *packagesAPI) byKey(t *testing.T) map[string]*dev1.Rule {
	t.Helper()
	out := map[string]*dev1.Rule{}
	for _, r := range a.list(t) {
		if r.GetPackage().GetName() == packName {
			out[r.GetPackage().GetRuleKey()] = r
		}
	}
	return out
}

// reported trả tình trạng Detection engine báo cho Update Service về các lần nhập refs, khi khoá ký còn được tin.
func (a *packagesAPI) reported(t *testing.T, refs ...*dev1.RulePackageRef) []dev1.RulePackageState {
	t.Helper()
	got, err := a.store.SyncRulePackages(t.Context(), &dev1.SyncRulePackagesRequest{Packages: refs, TrustedKeyIds: []string{rulesKey}})
	require.NoError(t, err)
	var out []dev1.RulePackageState
	for _, s := range got.GetStatuses() {
		out = append(out, s.GetState())
	}
	return out
}

// reimported trả cùng nội dung của p dưới một lần nhập mới, như khi người dùng tải lại đúng tệp đó lên.
func reimported(p *dev1.PutRulePackageRequest) *dev1.PutRulePackageRequest {
	ref := p.GetPackage()
	// Dựng lại từng message thay vì sao chép cả yêu cầu, để yêu cầu cũ giữ nguyên mã lần nhập cũ.
	return &dev1.PutRulePackageRequest{
		Package: &dev1.RulePackageRef{PackageId: uuid.NewString(), Name: ref.GetName(), Version: ref.GetVersion(),
			ManifestSha256: ref.GetManifestSha256(), KeyIds: ref.GetKeyIds()},
		Title: p.GetTitle(), ReleasedAt: p.GetReleasedAt(), ImportedBy: p.GetImportedBy(), ImportedByName: p.GetImportedByName(),
		RulesJson: p.GetRulesJson(),
	}
}

// TestRemovingAnAppliedPackagePausesItsRules: gỡ gói đang dùng thì mọi luật của nó rời gói. Luật đang chạy bị Tạm dừng,
// luật SOC đã tạm dừng giữ nguyên, bản chờ cùng tên ở lại, và lần nhập bị gỡ được báo cho Update Service để xoá tệp.
func TestRemovingAnAppliedPackagePausesItsRules(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	first := parcel("3.0.0", rulesFile(t, 3, "Bản đầu."))
	id := api.install(t, first)
	rules := api.byKey(t)
	_, err := api.setMode(t, analyst(), rules["luat-0001"], modePaused) // SOC tự tạm dừng luật này.
	require.NoError(t, err)
	_, err = api.setMode(t, analyst(), rules["luat-0002"], modeAlert)
	require.NoError(t, err)
	newer := parcel("3.1.0", rulesFile(t, 1, "Bản sau."))
	api.deliver(t, newer) // Bản chờ cùng tên: gỡ bản đang dùng không đụng tới nó.

	who := administrator()
	paused, err := api.drop(t.Context(), who, id, stateApplied)

	require.NoError(t, err)
	require.Equal(t, uint32(2), paused)
	after := api.byKey(t)
	require.Len(t, after, 3, "luật ở lại sổ sau khi gói bị gỡ")
	for key, want := range map[string]struct {
		resume    dev1.RuleMode // Chế độ quay về.
		byPackage bool          // Trang Luật nói gói tạm dừng nó.
	}{"luat-0000": {modeTrial, true}, "luat-0001": {modeTrial, false}, "luat-0002": {modeAlert, true}} {
		got := after[key]
		require.Equal(t, modePaused, got.GetMode(), key)
		require.Equal(t, want.resume, got.GetResumeMode(), key)
		link := got.GetPackage()
		require.False(t, link.GetPresent(), key)
		require.Equal(t, want.byPackage, link.GetPausedByPackage(), key)
		require.Equal(t, "3.0.0", link.GetVersion(), "luật vẫn nói được nó từ bản nào ra")
		require.False(t, link.GetKeyRemoved(), key)
	}
	require.Equal(t, 3, l.number(t, `SELECT count(*) FROM scan_task s JOIN rule r USING (rule_id) WHERE r.package_name = $1 AND s.kind = 'live' AND s.state = 'stopped'`, packName))
	listed, err := api.admin.ListRulePackages(t.Context(), &dev1.ListRulePackagesRequest{Actor: who})
	require.NoError(t, err)
	require.Len(t, listed.GetPackages(), 1)
	require.Equal(t, newer.GetPackage().GetPackageId(), listed.GetPackages()[0].GetPackageId())
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule_package.remove' AND outcome = 'success' AND event_type = 'rule_change'
		AND object_type = 'package' AND object_id = $1 AND actor_id = $2 AND details->>'name' = $3 AND details->>'version' = '3.0.0'
		AND details->>'state' = 'applied' AND jsonb_array_length(details->'paused') = 2`, id, who.GetUserId(), packName))
	require.Equal(t, []dev1.RulePackageState{stateRemoved}, api.reported(t, first.GetPackage()))
	late, err := api.store.PutRulePackage(t.Context(), first) // Lần giao đã gửi đi trước khi gỡ, nay mới tới.
	require.NoError(t, err)
	require.Equal(t, stateRemoved, late.GetStatus().GetState())
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_package`), "lần giao tới muộn không làm sống lại gói")
}

// TestRemovingNeedsTheStateTheUserSaw: gói chờ và gói bị từ chối gỡ được mà không luật nào đổi; gói không còn ở tình
// trạng người gỡ thấy, hay không còn, thì không gỡ.
func TestRemovingNeedsTheStateTheUserSaw(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	soc := api.draft(t, filterRule())
	who := administrator()
	pending := parcel("3.0.0", rulesFile(t, 2, "Bản đầu."))
	api.deliver(t, pending)
	bad := parcel("3.1.0", []byte(`{"format":1,"rules":[{"key":"hong"}]}`))
	require.Equal(t, stateRejected, api.offer(t, bad).GetState())

	// refused gỡ gói id với tình trạng state và đòi đúng mã, reason và một dòng kiểm toán.
	refused := func(id string, state dev1.RulePackageState, code codes.Code, reason, audited string) {
		t.Helper()
		before := l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule_package.remove' AND outcome = 'failure' AND reason_code = $1`, audited)
		_, err := api.drop(t.Context(), who, id, state)
		require.Equal(t, code, status.Code(err), "%v", err)
		require.Equal(t, reason, rpcerr.Reason(err))
		require.Equal(t, before+1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule_package.remove' AND outcome = 'failure' AND reason_code = $1`, audited))
	}
	refused(pending.GetPackage().GetPackageId(), stateApplied, codes.Aborted, contract.RulePackageChangedReason, "package_changed")
	refused(uuid.NewString(), statePending, codes.NotFound, contract.RulePackageNotFoundReason, "package_not_found")
	refused("không phải UUID", statePending, codes.NotFound, contract.RulePackageNotFoundReason, "package_not_found")
	for _, state := range []dev1.RulePackageState{dev1.RulePackageState_RULE_PACKAGE_STATE_UNSPECIFIED, stateRemoved} {
		_, err := api.drop(t.Context(), who, pending.GetPackage().GetPackageId(), state)
		require.Equal(t, codes.InvalidArgument, status.Code(err), state)
	}
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM rule_package`), "từ chối thì không gói nào mất")

	for _, c := range []struct {
		parcel *dev1.PutRulePackageRequest
		state  dev1.RulePackageState
		audit  string // details->>'state'.
	}{{pending, statePending, "pending"}, {bad, stateRejected, "rejected"}} {
		id := c.parcel.GetPackage().GetPackageId()
		paused, err := api.drop(t.Context(), who, id, c.state)
		require.NoError(t, err)
		require.Zero(t, paused)
		require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule_package.remove' AND outcome = 'success' AND object_id = $1
			AND details->>'state' = $2 AND details->'paused' = '[]'`, id, c.audit))
		require.Equal(t, []dev1.RulePackageState{stateRemoved}, api.reported(t, c.parcel.GetPackage()))
	}
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule_package`))
	require.Equal(t, soc.GetChangeSeq(), api.only(t).GetChangeSeq(), "không luật nào đổi")
}

// TestReimportingARemovedPackagePreviewsItAgain: gỡ rồi nhập lại đúng tệp đó ngay thì gói vẫn còn, được xem trước lại, và
// áp dụng thì luật chạy lại ở Chạy thử với đoạn đã nghỉ ghi là đã bỏ qua.
func TestReimportingARemovedPackagePreviewsItAgain(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	first := parcel("3.0.0", rulesFile(t, 2, "Bản đầu."))
	id := api.install(t, first)
	_, err := api.setMode(t, analyst(), api.byKey(t)["luat-0001"], modeAlert)
	require.NoError(t, err)
	_, err = api.drop(t.Context(), administrator(), id, stateApplied)
	require.NoError(t, err)

	again := reimported(first)
	api.deliver(t, again) // Cùng nội dung, mã lần nhập mới: Detection engine nhận lại và chờ xem trước.
	seen, err := api.look(t.Context(), administrator(), again.GetPackage().GetPackageId())
	require.NoError(t, err)
	require.Len(t, seen.GetChanges(), 2)
	for _, c := range seen.GetChanges() {
		require.Equal(t, modePaused, c.GetModeBefore(), c.GetRuleKey())
		require.Equal(t, modeTrial, c.GetModeAfter(), c.GetRuleKey())
		require.True(t, c.GetRestSkipped(), c.GetRuleKey())
	}
	l.safeAt(l.horizon.Safe.Add(time.Hour))
	_, err = api.use(t.Context(), administrator(), again.GetPackage().GetPackageId(), seen.GetPreviewToken())
	require.NoError(t, err)

	for key, r := range api.byKey(t) {
		require.Equal(t, modeTrial, r.GetMode(), key)
		require.True(t, r.GetPackage().GetPresent(), key)
		require.False(t, r.GetPackage().GetPausedByPackage(), key)
	}
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM rule WHERE package_name = $1`, packName), "luật cũ được nhận lại, không thêm trùng")
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM scan_task s JOIN rule r USING (rule_id) WHERE r.package_name = $1 AND s.reason = 'paused' AND s.state = 'skipped'`, packName))
}

// TestRestedIntervalIsNotReportedAsExpired: gỡ gói, mười ngày sau nhập lại rồi chạy lượt dọn mỗi giờ. Đoạn luật đã nghỉ
// không sinh cảnh báo dữ liệu hết hạn.
func TestRestedIntervalIsNotReportedAsExpired(t *testing.T) {
	t.Parallel()
	l := newHealthLab(t, limits)
	api := servePackages(t, l)
	l.safeAt(mark)
	first := parcel("3.0.0", rulesFile(t, 2, "Bản đầu."))
	id := api.install(t, first)
	_, err := api.drop(t.Context(), administrator(), id, stateApplied)
	require.NoError(t, err)

	l.safeAt(mark.Add(10 * 24 * time.Hour))
	l.horizon.ShortestRetention = 7 * 24 * time.Hour // Mười ngày trước đã quá hạn lưu.
	l.sweep(t)                                       // Lượt dọn chạy lúc luật còn đang nghỉ.
	api.install(t, reimported(first))
	l.sweep(t)

	require.Zero(t, l.number(t, `SELECT count(*) FROM scan_task WHERE reason = 'expired' OR state = 'lost'`))
	require.Empty(t, l.healthTitled(t, "hết hạn"))
}

// TestRemovedPackageSurvivesUpdateServiceRollback: database của Update Service lùi về mã lần nhập đã gỡ, khi gói đang
// dùng là bản nhập lại cùng nội dung. Gói nhận lại mã cũ, và sau đó gỡ hay lên phiên bản đều được.
func TestRemovedPackageSurvivesUpdateServiceRollback(t *testing.T) {
	t.Parallel()
	for name, then := range map[string]func(t *testing.T, api *packagesAPI, oldID string){
		"gỡ": func(t *testing.T, api *packagesAPI, oldID string) {
			paused, err := api.drop(t.Context(), administrator(), oldID, stateApplied)
			require.NoError(t, err)
			require.Equal(t, uint32(1), paused)
		},
		"lên phiên bản": func(t *testing.T, api *packagesAPI, _ string) {
			api.install(t, parcel("3.1.0", rulesFile(t, 1, "Bản sau.")))
			require.Equal(t, "3.1.0", api.byKey(t)["luat-0000"].GetPackage().GetVersion())
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t, limits)
			api := servePackages(t, l)
			first := parcel("3.0.0", rulesFile(t, 1, "Bản đầu."))
			oldID := api.install(t, first)
			_, err := api.drop(t.Context(), administrator(), oldID, stateApplied)
			require.NoError(t, err)
			api.install(t, reimported(first))

			require.Equal(t, []dev1.RulePackageState{stateApplied}, api.reported(t, first.GetPackage()), "gói đang dùng nhận lại mã cũ")

			then(t, api, oldID)
			require.Equal(t, []dev1.RulePackageState{stateRemoved}, api.reported(t, first.GetPackage()))
		})
	}
}

// TestOnlyFullScopeAdministratorsRemove là phần gỡ của ca G15: chỉ Administrator có phạm vi toàn bộ nhóm gỡ được, và lần
// bị từ chối để lại một dòng kiểm toán.
func TestOnlyFullScopeAdministratorsRemove(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	id := api.install(t, parcel("3.0.0", rulesFile(t, 1, "Bản đầu.")))
	oneGroup := administrator()
	oneGroup.AllGroups, oneGroup.GroupIds = false, []string{groupA.String()}
	for name, who := range map[string]*am.AdminActor{"SOC Analyst": analyst(), "Read-only": actor(), "Administrator chỉ có một nhóm": oneGroup} {
		_, err := api.drop(t.Context(), who, id, stateApplied)
		require.Equal(t, codes.PermissionDenied, status.Code(err), name)
		require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule_package.remove' AND outcome = 'failure'
			AND reason_code = 'forbidden' AND object_id = $1 AND actor_id = $2`, id, who.GetUserId()), name)
	}
	noAddress := administrator()
	noAddress.Ip = ""
	for name, who := range map[string]*am.AdminActor{"thiếu IP": noAddress, "thiếu danh tính": nil} {
		_, err := api.drop(t.Context(), who, id, stateApplied)
		require.Equal(t, codes.PermissionDenied, status.Code(err), name)
	}
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule WHERE package_present AND mode = 'trial'`), "không luật nào đổi")
}

// TestRemoveWithoutStoreDatabaseOrAudit là phần gỡ của ca G16: gỡ không cần kho sự kiện; không ghi được kiểm toán hay
// database dừng thì không gì đổi; hai người cùng gỡ thì một người thấy gói không còn.
func TestRemoveWithoutStoreDatabaseOrAudit(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	id := api.install(t, parcel("3.0.0", rulesFile(t, 2, "Bản đầu.")))
	api.storeErr = errors.New("ClickHouse không trả lời")

	l.exec(t, `CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'không ghi được'; END $$`)
	l.exec(t, `CREATE TRIGGER refuse BEFORE INSERT ON audit_events FOR EACH ROW WHEN (NEW.action = 'rule_package.remove') EXECUTE FUNCTION refuse()`)
	_, err := api.drop(t.Context(), administrator(), id, stateApplied)
	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	require.NotContains(t, err.Error(), "không ghi được", "chi tiết của database không ra ngoài")
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM rule WHERE package_present AND mode = 'trial'`), "không ghi được bằng chứng thì không gỡ")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_package`))
	l.exec(t, `DROP TRIGGER refuse ON audit_events`)

	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := api.drop(t.Context(), administrator(), id, stateApplied)
			results <- err
		}()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first, "đúng một người gỡ được, dù kho sự kiện đang dừng")
	require.Equal(t, contract.RulePackageNotFoundReason, rpcerr.Reason(second))

	other := parcel("3.1.0", rulesFile(t, 1, "Bản sau."))
	api.deliver(t, other)
	require.NoError(t, l.runtime.Close()) // PostgreSQL dừng, nhìn từ phía dịch vụ.
	_, err = api.drop(t.Context(), administrator(), other.GetPackage().GetPackageId(), statePending)
	require.Equal(t, codes.Unavailable, status.Code(err))
}

// TestPackageRulesKeepSOCControlOfMode: luật của gói không sửa thẳng được, SOC đổi được chế độ còn Read-only thì không, và
// bản nhân bản của SOC là luật riêng mà lần nhập sau không đụng tới.
func TestPackageRulesKeepSOCControlOfMode(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	api.install(t, parcel("3.0.0", rulesFile(t, 1, "Bản đầu.")))
	rule := api.byKey(t)["luat-0000"]

	_, err := api.client.AddRuleVersion(t.Context(), &dev1.AddRuleVersionRequest{Actor: analyst(), RuleId: rule.GetRuleId(), ExpectedChangeSeq: rule.GetChangeSeq(), Content: rule.GetContent()})
	require.Equal(t, contract.NotEditableReason, rpcerr.Reason(err), "%v", err)
	_, err = api.setMode(t, actor(), rule, modeAlert)
	require.Equal(t, codes.PermissionDenied, status.Code(err), "Read-only không đổi được chế độ")
	rule, err = api.setMode(t, analyst(), rule, modeAlert)
	require.NoError(t, err)
	require.Equal(t, modeAlert, rule.GetMode())

	clone := api.draft(t, rule.GetContent()) // Console nhân bản bằng cách tạo luật SOC từ nội dung đang xem.
	require.Equal(t, "soc", clone.GetSource())
	require.Nil(t, clone.GetPackage(), "bản nhân bản không thuộc gói")
	api.install(t, parcel("3.1.0", rulesFile(t, 1, "Bản sau.")))

	got, err := api.client.GetRule(t.Context(), &dev1.GetRuleRequest{Actor: actor(), RuleId: clone.GetRuleId()})
	require.NoError(t, err)
	require.Equal(t, uint32(1), got.GetRule().GetVersion())
	require.Equal(t, clone.GetChangeSeq(), got.GetRule().GetChangeSeq())
	require.Equal(t, modeDraft, got.GetRule().GetMode())
	require.Equal(t, "Bản đầu.", got.GetRule().GetContent().GetDescription())

	// Lịch sử của luật trong gói ghi bản gói đã mang từng phiên bản tới.
	history, err := api.client.GetRule(t.Context(), &dev1.GetRuleRequest{Actor: actor(), RuleId: rule.GetRuleId()})
	require.NoError(t, err)
	require.Equal(t, modeAlert, history.GetRule().GetMode(), "lần nhập sau giữ chế độ SOC đã đặt")
	require.Equal(t, "3.1.0", history.GetRule().GetPackage().GetVersion())
	require.Len(t, history.GetVersions(), 2)
	require.Equal(t, "3.1.0", history.GetVersions()[0].GetPackageVersion())
	require.Equal(t, "3.0.0", history.GetVersions()[1].GetPackageVersion())
}

// TestRuleShowsWhyItsPackageNeedsAttention: trang Luật biết luật bị tạm dừng vì hết chỗ, và gói đang dùng có khoá ký đã bị
// gỡ.
func TestRuleShowsWhyItsPackageNeedsAttention(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	api.install(t, parcel("3.0.0", rulesFile(t, 2, "Bản đầu.")))
	// Dựng đúng trạng thái mà dòng "đổi loại mà hết chỗ" của lần áp dụng để lại.
	l.exec(t, `UPDATE rule SET mode = 'paused', resume_mode = 'trial', change_seq = change_seq + 1, package_pause = 'no_slot', package_pause_seq = change_seq + 1
		WHERE package_key = 'luat-0000'`)

	rules := api.byKey(t)
	require.True(t, rules["luat-0000"].GetPackage().GetPresent())
	require.True(t, rules["luat-0000"].GetPackage().GetPausedByPackage())
	require.False(t, rules["luat-0001"].GetPackage().GetPausedByPackage())

	// SOC chạy lại rồi tự tạm dừng: từ đó không còn là gói tạm dừng nó.
	rule, err := api.setMode(t, analyst(), rules["luat-0000"], modeTrial)
	require.NoError(t, err)
	rule, err = api.setMode(t, analyst(), rule, modePaused)
	require.NoError(t, err)
	require.False(t, rule.GetPackage().GetPausedByPackage())

	_, err = api.store.SyncRulePackages(t.Context(), &dev1.SyncRulePackagesRequest{}) // Khoá ký cuối cùng bị gỡ.
	require.NoError(t, err)
	rules = api.byKey(t)
	require.True(t, rules["luat-0001"].GetPackage().GetKeyRemoved())
	require.Equal(t, modeTrial, rules["luat-0001"].GetMode(), "gỡ khoá không dừng luật")
}
