package detectionengine_test

// Kiểm gói luật qua cổng gRPC mTLS thật (06.16 mục 24, 26, các ca G15 và G16 của mục 28): đúng danh tính, đúng quyền, đúng
// mã lỗi, có kiểm toán, và một bên dừng thì chỉ hỏng phần cần tới nó. Tệp rules.json ở đây là tệp thật, đi qua bộ đọc.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// packagesAPI là hai cổng gói luật của Detection engine, mỗi cổng gọi bằng danh tính được phép.
type packagesAPI struct {
	*rulesAPI
	store dev1.RulePackageServiceClient      // Update Service: báo và giao gói.
	admin dev1.RulePackageAdminServiceClient // API Gateway: xem trước và áp dụng.
}

// servePackages mở cổng gRPC trên l và nối vào nó bằng hai danh tính.
func servePackages(t *testing.T, l *lab) *packagesAPI {
	t.Helper()
	api := &packagesAPI{rulesAPI: serveRules(t, l)}
	api.store = dev1.NewRulePackageServiceClient(api.conn(t, mtls.UpdateService, mtls.ClientPairDir))
	api.admin = dev1.NewRulePackageAdminServiceClient(api.conn(t, mtls.APIGateway))
	return api
}

// conn nối tới cổng gRPC bằng danh tính của service; sub là thư mục con của cặp để gọi.
func (a *packagesAPI) conn(t *testing.T, service string, sub ...string) *grpc.ClientConn {
	t.Helper()
	conn, err := a.load(t, service, sub...).Dial(a.address, mtls.DetectionEngine)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	return conn
}

// administrator là người áp dụng được gói: Administrator có phạm vi toàn bộ nhóm.
func administrator() *am.AdminActor {
	return &am.AdminActor{UserId: uuid.NewString(), Role: "administrator", Username: "quantri", Ip: "192.0.2.9", AllGroups: true}
}

// rulesFile dựng tệp rules.json có n luật lọc, mã luật-000 trở đi. note đi vào mô tả, nên đổi note là đổi nội dung.
func rulesFile(t *testing.T, n int, note string) []byte {
	t.Helper()
	rules := make([]map[string]any, n)
	for i := range rules {
		rules[i] = map[string]any{
			"key": fmt.Sprintf("luat-%04d", i), "name": fmt.Sprintf("Luật %04d", i), "query": ruleFilter, "description": note,
			"every_seconds": 1, "window_seconds": 0, "alert_per_event": true, "entity_fields": []string{}, "group_seconds": 86400, "cooldown_seconds": 300, "severity_id": 4, "risk_score": 70, "attack": []string{"T1105"},
		}
	}
	data, err := json.Marshal(map[string]any{"format": 1, "rules": rules})
	require.NoError(t, err)
	return data
}

// parcel dựng yêu cầu giao phiên bản version của gói packName với tệp file.
func parcel(version string, file []byte) *dev1.PutRulePackageRequest {
	content := sha256.Sum256(append([]byte(version), file...))
	return &dev1.PutRulePackageRequest{
		Package: &dev1.RulePackageRef{PackageId: uuid.NewString(), Name: packName, Version: version, ManifestSha256: content[:], KeyIds: []string{rulesKey}},
		Title:   "Bộ luật Windows cơ bản", ReleasedAt: timestamppb.New(mark), ImportedBy: uuid.NewString(), ImportedByName: "nguoinhap", RulesJson: file,
	}
}

// deliver báo khoá đang tin rồi giao gói, và đòi nó vào chờ xem trước.
func (a *packagesAPI) deliver(t *testing.T, p *dev1.PutRulePackageRequest) {
	t.Helper()
	got := a.offer(t, p)
	require.Equal(t, dev1.RulePackageState_RULE_PACKAGE_STATE_PENDING_REVIEW, got.GetState(), "%d luật sai", got.GetProblemCount())
}

// offer báo khoá đang tin rồi giao gói, và trả tình trạng của nó.
func (a *packagesAPI) offer(t *testing.T, p *dev1.PutRulePackageRequest) *dev1.RulePackageStatus {
	t.Helper()
	got, err := a.store.SyncRulePackages(t.Context(), &dev1.SyncRulePackagesRequest{Packages: []*dev1.RulePackageRef{p.GetPackage()}, TrustedKeyIds: []string{rulesKey}})
	require.NoError(t, err)
	require.Len(t, got.GetStatuses(), 1)
	require.Equal(t, dev1.RulePackageState_RULE_PACKAGE_STATE_NEEDED, got.GetStatuses()[0].GetState())
	put, err := a.store.PutRulePackage(t.Context(), p)
	require.NoError(t, err)
	require.Equal(t, p.GetPackage().GetPackageId(), put.GetStatus().GetPackageId())
	return put.GetStatus()
}

// look xem trước gói id bằng người who.
func (a *packagesAPI) look(ctx context.Context, who *am.AdminActor, id string) (*dev1.PreviewRulePackageResponse, error) {
	return a.admin.PreviewRulePackage(ctx, &dev1.PreviewRulePackageRequest{Actor: who, PackageId: id})
}

// use áp dụng gói id với mã xem trước token bằng người who.
func (a *packagesAPI) use(ctx context.Context, who *am.AdminActor, id, token string) (*dev1.RulePackage, error) {
	resp, err := a.admin.ApplyRulePackage(ctx, &dev1.ApplyRulePackageRequest{Actor: who, PackageId: id, PreviewToken: token})
	return resp.GetPackage(), err
}

// TestRulePackageThroughGRPC đi trọn đường của một gói: Update Service giao, người dùng thấy, xem trước rồi áp dụng.
func TestRulePackageThroughGRPC(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	first := parcel("3.0.0", rulesFile(t, 3, "Bản đầu."))
	id := first.GetPackage().GetPackageId()
	api.deliver(t, first)

	listed, err := api.admin.ListRulePackages(t.Context(), &dev1.ListRulePackagesRequest{Actor: actor()})
	require.NoError(t, err)
	require.Len(t, listed.GetPackages(), 1)
	got := listed.GetPackages()[0]
	require.Equal(t, id, got.GetPackageId())
	require.Equal(t, packName, got.GetName())
	require.Equal(t, "Bộ luật Windows cơ bản", got.GetTitle())
	require.Equal(t, "3.0.0", got.GetVersion())
	require.Equal(t, "nguoinhap", got.GetImportedByName())
	require.True(t, mark.Equal(got.GetReleasedAt().AsTime()))
	require.NotNil(t, got.GetReceivedAt())
	require.Nil(t, got.GetAppliedAt(), "chưa áp dụng thì không có giờ, thay vì năm 0001")
	require.Equal(t, uint32(3), got.GetRuleCount())
	require.Equal(t, dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_UNSPECIFIED, got.GetBlocked())

	seen, err := api.look(t.Context(), actor(), id)
	require.NoError(t, err)
	require.Len(t, seen.GetPreviewToken(), 64)
	require.Empty(t, seen.GetReplacesVersion())
	require.Len(t, seen.GetChanges(), 3)
	change := seen.GetChanges()[0]
	require.Equal(t, dev1.RuleChangeKind_RULE_CHANGE_KIND_ADDED, change.GetKind())
	require.Equal(t, "luat-0000", change.GetRuleKey())
	require.Equal(t, "Luật 0000", change.GetName())
	require.Equal(t, dev1.RuleMode_RULE_MODE_UNSPECIFIED, change.GetModeBefore())
	require.Equal(t, dev1.RuleMode_RULE_MODE_TRIAL, change.GetModeAfter())
	require.False(t, change.GetNoSlot())

	who := administrator()
	applied, err := api.use(t.Context(), who, id, seen.GetPreviewToken())
	require.NoError(t, err)
	require.Equal(t, dev1.RulePackageState_RULE_PACKAGE_STATE_APPLIED, applied.GetState())
	require.Equal(t, "quantri", applied.GetAppliedByName())
	require.NotNil(t, applied.GetAppliedAt())
	require.Equal(t, uint32(3), applied.GetRunningCount())
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule_package.apply' AND outcome = 'success' AND object_id = $1
		AND actor_id = $2 AND host(actor_ip) = '192.0.2.9' AND jsonb_array_length(details->'started') = 3 AND details->'paused' = '[]'`, id, who.GetUserId()))
	// Luật của gói hiện ngay ở trang Luật, đúng ID mà bản xem trước đã nói.
	rule, err := api.client.GetRule(t.Context(), &dev1.GetRuleRequest{Actor: actor(), RuleId: change.GetRuleId()})
	require.NoError(t, err)
	require.Equal(t, "vendor", rule.GetRule().GetSource())
	require.Equal(t, "Luật 0000", rule.GetRule().GetContent().GetName())

	// Bản sau bỏ một luật và đổi hai luật kia.
	second := parcel("3.1.0", rulesFile(t, 2, "Bản sau."))
	api.deliver(t, second)
	seen, err = api.look(t.Context(), actor(), second.GetPackage().GetPackageId())
	require.NoError(t, err)
	require.Equal(t, "3.0.0", seen.GetReplacesVersion())
	require.Len(t, seen.GetChanges(), 3)
	require.Equal(t, dev1.RuleChangeKind_RULE_CHANGE_KIND_CHANGED, seen.GetChanges()[0].GetKind())
	require.Equal(t, dev1.RuleChangeKind_RULE_CHANGE_KIND_DROPPED, seen.GetChanges()[2].GetKind())
	require.Equal(t, dev1.RuleMode_RULE_MODE_PAUSED, seen.GetChanges()[2].GetModeAfter())
	_, err = api.use(t.Context(), who, second.GetPackage().GetPackageId(), seen.GetPreviewToken())
	require.NoError(t, err)
	got2, err := api.store.SyncRulePackages(t.Context(), &dev1.SyncRulePackagesRequest{
		Packages: []*dev1.RulePackageRef{first.GetPackage(), second.GetPackage()}, TrustedKeyIds: []string{rulesKey}})
	require.NoError(t, err)
	require.Equal(t, dev1.RulePackageState_RULE_PACKAGE_STATE_REMOVED, got2.GetStatuses()[0].GetState(), "bản cũ rời kho")
	require.Equal(t, dev1.RulePackageState_RULE_PACKAGE_STATE_APPLIED, got2.GetStatuses()[1].GetState())
}

// TestRejectedPackageListsEveryBadRule: gói có luật sai bị từ chối cả gói, liệt kê từng luật kèm lý do, ở cả câu trả lời
// cho Update Service lẫn trang Gói luật. Không luật nào của gói vào sổ, kể cả luật đúng.
func TestRejectedPackageListsEveryBadRule(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	file := bytes.Replace(rulesFile(t, 20, "Bản đầu."), []byte(`"severity_id":4`), []byte(`"severity_id":null`), 1) // Luật đầu tiên.
	file = bytes.Replace(file, []byte(`"key":"luat-0016"`), []byte(`"key":"luat-0016","risk_score":10`), 1)         // Trường viết hai lần.
	p := parcel("3.0.0", file)
	want := []*dev1.RuleProblem{
		{RuleKey: "luat-0000", Code: "FIELD_TYPE", Detail: "severity_id"},
		{RuleKey: "luat-0016", Code: "FIELD_DUPLICATE", Detail: `"risk_score"`},
	}
	check := func(problems []*dev1.RuleProblem, count uint32) {
		t.Helper()
		require.Equal(t, uint32(2), count)
		require.Len(t, problems, 2)
		for i := range want {
			require.Equal(t, want[i].GetRuleKey()+" "+want[i].GetCode()+" "+want[i].GetDetail(), problems[i].GetRuleKey()+" "+problems[i].GetCode()+" "+problems[i].GetDetail())
		}
	}
	got := api.offer(t, p)
	require.Equal(t, dev1.RulePackageState_RULE_PACKAGE_STATE_REJECTED, got.GetState())
	check(got.GetProblems(), got.GetProblemCount())

	listed, err := api.admin.ListRulePackages(t.Context(), &dev1.ListRulePackagesRequest{Actor: actor()})
	require.NoError(t, err)
	require.Len(t, listed.GetPackages(), 1)
	require.Equal(t, uint32(20), listed.GetPackages()[0].GetRuleCount())
	check(listed.GetPackages()[0].GetProblems(), listed.GetPackages()[0].GetProblemCount())
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule WHERE package_name IS NOT NULL`))

	_, err = api.look(t.Context(), actor(), p.GetPackage().GetPackageId())
	require.Equal(t, contract.RulePackageChangedReason, rpcerr.Reason(err), "gói bị từ chối thì không có gì để xem trước")
}

// TestLargestRulesFileReachesTheReader: tệp đúng 20 MiB phải tới được bộ đọc. Trần thông điệp của gRPC nhỏ hơn thì mọi gói
// lớn nhận RESOURCE_EXHAUSTED mãi, và trang chỉ ghi "Đang chờ Detection engine".
func TestLargestRulesFileReachesTheReader(t *testing.T) {
	t.Parallel()
	api := servePackages(t, newLab(t, limits))
	file := append([]byte(`{"format":1,"rules":[{}`), bytes.Repeat([]byte(",{}"), int(contract.MaxRulesFile()/3)-10)...)
	file = append(file, `]}`...)
	file = append(file, bytes.Repeat([]byte(" "), int(contract.MaxRulesFile())-len(file))...)
	require.Len(t, file, int(contract.MaxRulesFile()))
	got := api.offer(t, parcel("3.0.0", file))
	require.Equal(t, dev1.RulePackageState_RULE_PACKAGE_STATE_REJECTED, got.GetState())
	require.Equal(t, "RULES_TOO_MANY", got.GetProblems()[0].GetCode())
}

// TestRulePackageCallers là phần danh tính của ca G15: Update Service không áp dụng hay sửa luật được, API Gateway không tự
// giao gói được. Một dịch vụ bị chiếm vì vậy chỉ làm được đúng phần của nó.
func TestRulePackageCallers(t *testing.T) {
	t.Parallel()
	api := servePackages(t, newLab(t, limits))
	conns := map[string]*grpc.ClientConn{
		mtls.UpdateService: api.conn(t, mtls.UpdateService, mtls.ClientPairDir), mtls.APIGateway: api.conn(t, mtls.APIGateway),
		mtls.IntegrationService: api.conn(t, mtls.IntegrationService, mtls.ClientPairDir),
	}
	for name, call := range map[string]struct {
		allowed string                                                // Danh tính duy nhất được gọi.
		invoke  func(context.Context, grpc.ClientConnInterface) error // Lời gọi rỗng; qua được bảng quyền thì nhận mã khác.
	}{
		"SyncRulePackages": {mtls.UpdateService, func(ctx context.Context, c grpc.ClientConnInterface) error {
			_, err := dev1.NewRulePackageServiceClient(c).SyncRulePackages(ctx, &dev1.SyncRulePackagesRequest{TrustedKeyIds: []string{"x"}})
			return err
		}},
		"PutRulePackage": {mtls.UpdateService, func(ctx context.Context, c grpc.ClientConnInterface) error {
			_, err := dev1.NewRulePackageServiceClient(c).PutRulePackage(ctx, &dev1.PutRulePackageRequest{})
			return err
		}},
		"ListRulePackages": {mtls.APIGateway, func(ctx context.Context, c grpc.ClientConnInterface) error {
			_, err := dev1.NewRulePackageAdminServiceClient(c).ListRulePackages(ctx, &dev1.ListRulePackagesRequest{Actor: actor()})
			return err
		}},
		"PreviewRulePackage": {mtls.APIGateway, func(ctx context.Context, c grpc.ClientConnInterface) error {
			_, err := dev1.NewRulePackageAdminServiceClient(c).PreviewRulePackage(ctx, &dev1.PreviewRulePackageRequest{Actor: actor()})
			return err
		}},
		"ApplyRulePackage": {mtls.APIGateway, func(ctx context.Context, c grpc.ClientConnInterface) error {
			_, err := dev1.NewRulePackageAdminServiceClient(c).ApplyRulePackage(ctx, &dev1.ApplyRulePackageRequest{Actor: administrator()})
			return err
		}},
		"RemoveRulePackage": {mtls.APIGateway, func(ctx context.Context, c grpc.ClientConnInterface) error {
			_, err := dev1.NewRulePackageAdminServiceClient(c).RemoveRulePackage(ctx, &dev1.RemoveRulePackageRequest{Actor: administrator()})
			return err
		}},
		"ListRules": {mtls.APIGateway, func(ctx context.Context, c grpc.ClientConnInterface) error {
			_, err := dev1.NewDetectionEngineServiceClient(c).ListRules(ctx, &dev1.ListRulesRequest{Actor: actor()})
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			for service, conn := range conns {
				got := status.Code(call.invoke(t.Context(), conn))
				if service == call.allowed {
					require.NotEqual(t, codes.PermissionDenied, got, service)
				} else {
					require.Equal(t, codes.PermissionDenied, got, service)
				}
			}
		})
	}
}

// TestOnlyFullScopeAdministratorsApply là phần vai trò của ca G15: ai cũng xem trước được, chỉ Administrator có phạm vi
// toàn bộ nhóm áp dụng được. Lần bị từ chối để lại một dòng kiểm toán và không luật nào đổi.
func TestOnlyFullScopeAdministratorsApply(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	p := parcel("3.0.0", rulesFile(t, 1, "Bản đầu."))
	id := p.GetPackage().GetPackageId()
	api.deliver(t, p)
	oneGroup := administrator()
	oneGroup.AllGroups, oneGroup.GroupIds = false, []string{groupA.String()}
	noAddress := administrator()
	noAddress.Ip = ""

	var token string
	for name, who := range map[string]*am.AdminActor{"SOC Analyst": analyst(), "Read-only": actor(), "Administrator chỉ có một nhóm": oneGroup} {
		seen, err := api.look(t.Context(), who, id)
		require.NoError(t, err, name)
		token = seen.GetPreviewToken()
		_, err = api.admin.ListRulePackages(t.Context(), &dev1.ListRulePackagesRequest{Actor: who})
		require.NoError(t, err, name)
		_, err = api.use(t.Context(), who, id, token)
		require.Equal(t, codes.PermissionDenied, status.Code(err), name)
		require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule_package.apply' AND outcome = 'failure'
			AND reason_code = 'forbidden' AND object_type = 'package' AND object_id = $1 AND actor_id = $2`, id, who.GetUserId()), name)
	}
	_, err := api.use(t.Context(), noAddress, id, token)
	require.Equal(t, codes.PermissionDenied, status.Code(err), "không biết IP thì kiểm toán thiếu bằng chứng")
	for name, call := range map[string]func() error{
		"liệt kê": func() error {
			_, err := api.admin.ListRulePackages(t.Context(), &dev1.ListRulePackagesRequest{})
			return err
		},
		"xem trước": func() error { _, err := api.look(t.Context(), nil, id); return err },
		"áp dụng":   func() error { _, err := api.use(t.Context(), nil, id, token); return err },
	} {
		require.Equal(t, codes.PermissionDenied, status.Code(call()), "%s khi thiếu danh tính", name)
	}
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule WHERE package_name IS NOT NULL`))

	_, err = api.use(t.Context(), administrator(), id, token)
	require.NoError(t, err)
}

// TestApplyRefusalsAreNamedAndAudited: mỗi lý do từ chối có đúng mã gRPC, reason cho trang và reason_code trong kiểm toán.
func TestApplyRefusalsAreNamedAndAudited(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	who := administrator()
	// refused áp dụng gói id bằng token và đòi đúng một dòng kiểm toán mới với lý do audited.
	refused := func(id, token string, code codes.Code, reason, audited string) {
		t.Helper()
		_, err := api.use(t.Context(), who, id, token)
		require.Equal(t, code, status.Code(err), "%v", err)
		require.Equal(t, reason, rpcerr.Reason(err))
		require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'rule_package.apply' AND outcome = 'failure' AND reason_code = $1`, audited), audited)
	}
	refused(uuid.NewString(), "", codes.NotFound, contract.RulePackageNotFoundReason, "package_not_found")
	_, err := api.use(t.Context(), who, "không phải UUID", "")
	require.Equal(t, contract.RulePackageNotFoundReason, rpcerr.Reason(err))
	_, err = api.look(t.Context(), who, "không phải UUID")
	require.Equal(t, contract.RulePackageNotFoundReason, rpcerr.Reason(err))

	p := parcel("3.1.0", rulesFile(t, 1, "Bản đầu."))
	id := p.GetPackage().GetPackageId()
	api.deliver(t, p)
	refused(id, "sai", codes.Aborted, contract.RulePackagePreviewStaleReason, "preview_stale")
	seen, err := api.look(t.Context(), who, id)
	require.NoError(t, err)

	// Khoá ký cuối cùng bị gỡ: danh sách khoá đang tin rỗng vẫn phải được lưu.
	_, err = api.store.SyncRulePackages(t.Context(), &dev1.SyncRulePackagesRequest{})
	require.NoError(t, err)
	refused(id, seen.GetPreviewToken(), codes.FailedPrecondition, contract.RulePackageKeyRemovedReason, "key_removed")
	again, err := api.look(t.Context(), who, id)
	require.NoError(t, err, "gói bị chặn vẫn xem được")
	require.Equal(t, dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_KEY_REMOVED, again.GetPackage().GetBlocked())
	_, err = api.store.SyncRulePackages(t.Context(), &dev1.SyncRulePackagesRequest{TrustedKeyIds: []string{rulesKey}})
	require.NoError(t, err)

	// Bản server khác không nhận một luật mà bản lúc nhận gói đã nhận: tệp trong database không còn đọc được.
	l.exec(t, `UPDATE rule_package SET rules_json = '{"format":2}'`)
	refused(id, seen.GetPreviewToken(), codes.FailedPrecondition, contract.RulePackageInvalidReason, "package_invalid")
	_, err = api.look(t.Context(), who, id)
	require.Equal(t, contract.RulePackageInvalidReason, rpcerr.Reason(err))
	l.exec(t, `UPDATE rule_package SET rules_json = $1`, p.GetRulesJson())

	_, err = api.use(t.Context(), who, id, seen.GetPreviewToken())
	require.NoError(t, err)
	refused(id, seen.GetPreviewToken(), codes.Aborted, contract.RulePackageChangedReason, "package_changed")

	older := parcel("3.0.0", rulesFile(t, 1, "Bản cũ."))
	put, err := api.store.PutRulePackage(t.Context(), older)
	require.NoError(t, err)
	require.Equal(t, dev1.RulePackageState_RULE_PACKAGE_STATE_REMOVED, put.GetStatus().GetState(), "bản cũ hơn bản đang dùng thì không nhận")
	twin := parcel("3.1.0", rulesFile(t, 1, "Cùng số, khác nội dung."))
	api.deliver(t, twin)
	seen, err = api.look(t.Context(), who, twin.GetPackage().GetPackageId())
	require.NoError(t, err)
	require.Equal(t, dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_NOT_NEWER, seen.GetPackage().GetBlocked())
	refused(twin.GetPackage().GetPackageId(), seen.GetPreviewToken(), codes.FailedPrecondition, contract.RulePackageNotNewerReason, "not_newer")
}

// TestApplyWithoutStoreOrDatabase là phần dừng phụ thuộc của ca G16.
func TestApplyWithoutStoreOrDatabase(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	p := parcel("3.0.0", rulesFile(t, 1, "Bản đầu."))
	id := p.GetPackage().GetPackageId()
	api.deliver(t, p)
	who := administrator()

	api.storeErr = errors.New("ClickHouse không trả lời")
	seen, err := api.look(t.Context(), who, id)
	require.NoError(t, err, "xem trước không cần kho sự kiện")
	_, err = api.use(t.Context(), who, id, seen.GetPreviewToken())
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Equal(t, []string{"rule_package.apply failure store_unavailable"}, l.auditTrail(t))
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule WHERE package_name IS NOT NULL`))
	api.storeErr = nil

	require.NoError(t, l.runtime.Close()) // PostgreSQL dừng, nhìn từ phía dịch vụ.
	for name, call := range map[string]func() error{
		"báo": func() error {
			_, err := api.store.SyncRulePackages(t.Context(), &dev1.SyncRulePackagesRequest{})
			return err
		},
		"giao": func() error { _, err := api.store.PutRulePackage(t.Context(), p); return err },
		"liệt kê": func() error {
			_, err := api.admin.ListRulePackages(t.Context(), &dev1.ListRulePackagesRequest{Actor: who})
			return err
		},
		"xem trước": func() error { _, err := api.look(t.Context(), who, id); return err },
		"áp dụng":   func() error { _, err := api.use(t.Context(), who, id, seen.GetPreviewToken()); return err },
	} {
		err := call()
		require.Equal(t, codes.Unavailable, status.Code(err), name)
		require.NotContains(t, err.Error(), "sql", "%s: chi tiết của database không ra ngoài", name)
	}
}

// TestApplyRaces là phần đua của ca G16: hai Administrator cùng áp dụng, và SOC Analyst đổi chế độ luật khác lúc đang áp dụng.
func TestApplyRaces(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := servePackages(t, l)
	p := parcel("3.0.0", rulesFile(t, 5, "Bản đầu."))
	id := p.GetPackage().GetPackageId()
	api.deliver(t, p)
	own := api.draft(t, filterRule()) // Luật SOC đang Nháp, tạo trước khi xem trước.
	seen, err := api.look(t.Context(), actor(), id)
	require.NoError(t, err)

	// Lần áp dụng đứng lại ở câu ghi cuối cùng, sau khi đã khoá và ghi mọi luật.
	l.exec(t, `CREATE FUNCTION stop_here() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_advisory_xact_lock(7401); RETURN NEW; END $$`)
	l.exec(t, `CREATE TRIGGER stop_here BEFORE INSERT ON audit_events FOR EACH ROW WHEN (NEW.action = 'rule_package.apply' AND NEW.outcome = 'success') EXECUTE FUNCTION stop_here()`)
	release := l.lock(t, `SELECT pg_advisory_xact_lock(7401)`)
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := api.use(t.Context(), administrator(), id, seen.GetPreviewToken())
			results <- err
		}()
	}
	l.waiting(t, 1)
	changed := make(chan error, 1)
	go func() {
		_, err := api.setMode(t, analyst(), own, dev1.RuleMode_RULE_MODE_TRIAL)
		changed <- err
	}()
	l.waiting(t, 2) // Lần đổi chế độ xếp hàng ở khoá trần, sau lần áp dụng.
	release(2)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first, "đúng một người áp dụng được")
	require.Equal(t, contract.RulePackageChangedReason, rpcerr.Reason(second))
	require.NoError(t, <-changed, "đổi luật khác thì chỉ phải chờ")
	// Hai việc chạy song song ghi kiểm toán trước sau tuỳ lúc, nên không so thứ tự.
	require.ElementsMatch(t, []string{"rule.create success", "rule_package.apply success", "rule_package.apply failure package_changed", "rule.trial success"}, l.auditTrail(t))
}

// TestPreviewSpamDoesNotBlockOthers là phần cuối của ca G16: một người chỉ được xem bấm xem trước liên tục gói 2.000 luật.
// Người đó nhận 429; người khác vẫn xem trước được, và việc áp dụng không phải chờ.
//
// Không t.Parallel(): bài đo thời gian so với hạn của RPC. Chạy cùng vài chục bài khác thì số đo nói về tải của máy test:
// 18 giây trên CI ngày 30/12/2026.
func TestPreviewSpamDoesNotBlockOthers(t *testing.T) {
	l := newLab(t, limits)
	api := servePackages(t, l)
	p := parcel("3.0.0", rulesFile(t, contract.MaxPackageRules, "Bản đầu."+strings.Repeat(" mô tả", 250)))
	id := p.GetPackage().GetPackageId()
	api.deliver(t, p)

	spammer := actor()
	ctx, stop := context.WithCancel(t.Context())
	var (
		clicks     sync.WaitGroup
		busy, seen atomic.Int64
	)
	for range 4 { // Bốn thẻ trình duyệt của cùng một người, mỗi thẻ bấm 50 lần một giây tới khi test dừng.
		clicks.Go(func() {
			beat := time.NewTicker(20 * time.Millisecond) // Không có nhịp thì vòng lặp chiếm hết CPU của máy chạy test, và số đo nói về máy đó.
			defer beat.Stop()
			for {
				select {
				case <-beat.C:
				case <-ctx.Done():
					return
				}
				switch _, err := api.look(ctx, spammer, id); {
				case err == nil:
					seen.Add(1)
				case rpcerr.Reason(err) == contract.RulePackagePreviewBusyReason:
					busy.Add(1)
				case ctx.Err() == nil:
					t.Errorf("lượt bấm liên tục nhận lỗi lạ: %v", err)
					return
				}
			}
		})
	}
	defer clicks.Wait()
	defer stop()

	start := time.Now()
	preview, err := api.look(t.Context(), actor(), id)
	require.NoError(t, err)
	looked := time.Since(start)
	start = time.Now()
	_, err = api.use(t.Context(), administrator(), id, preview.GetPreviewToken())
	require.NoError(t, err)
	used := time.Since(start)
	stop()
	clicks.Wait()
	t.Logf("trong lúc một người bấm liên tục (%d lượt xong, %d lượt nhận 429): người khác xem trước %v, áp dụng 2.000 luật %v", seen.Load(), busy.Load(), looked, used)
	require.NotZero(t, busy.Load())
	require.Less(t, looked, contract.PreviewRulePackageTimeout)
	require.Less(t, used, 30*time.Second)
}
