package detectionengine

// Cổng gRPC của gói luật (06.16 mục 20 tới 24). Update Service báo và giao gói qua SyncRulePackages, PutRulePackage; API
// Gateway liệt kê, xem trước, áp dụng và gỡ cho người dùng. Bảng rpcPolicy chặn bên này gọi RPC của bên kia.

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// readerReserve là phần cuối của hạn RPC dành để trả lời. Chờ chỗ đọc tệp tới đúng hạn thì bên gọi tự báo hết hạn trước,
// và không thấy được câu UNAVAILABLE nói rõ server đang bận.
const readerReserve = 500 * time.Millisecond

// fileReader là một chỗ đọc tệp rules.json. Đọc một tệp 20 MiB tốn RAM gấp vài lần cỡ tệp, nên mỗi chỗ chỉ cho một RPC
// một lúc, và giữ tới khi RPC đó xong vì các luật đã đọc vẫn nằm trong bộ nhớ.
type fileReader chan struct{}

// newFileReader trả một chỗ đọc đang trống.
func newFileReader() fileReader { return make(fileReader, 1) } // Một phần tử: một RPC.

// take chờ tới lượt. ctx là ctx của RPC, mang hạn do bên gọi đặt.
//
// Trả hàm nhả chỗ, phải gọi đúng một lần. Trả UNAVAILABLE khi sắp hết hạn mà chưa tới lượt, hoặc lỗi của ctx khi bên gọi
// đã bỏ.
func (r fileReader) take(ctx context.Context) (func(), error) {
	wait := ctx
	if deadline, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		wait, cancel = context.WithDeadline(ctx, deadline.Add(-readerReserve))
		defer cancel()
	}
	select {
	case r <- struct{}{}:
		return func() { <-r }, nil
	case <-wait.Done():
		if ctx.Err() != nil {
			return nil, status.FromContextError(ctx.Err()).Err()
		}
		return nil, status.Error(codes.Unavailable, "đang đọc một gói luật khác")
	}
}

// userTurns giữ những người đang có một lượt xem trước, chạy hay chờ. Giá trị zero dùng được ngay.
type userTurns struct {
	mu   sync.Mutex
	busy map[string]bool // Theo user_id.
}

// start đánh dấu user đang có một lượt. Trả hàm kết thúc lượt, và false khi người đó đã có một lượt khác.
func (t *userTurns) start(user string) (func(), bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.busy[user] {
		return nil, false
	}
	if t.busy == nil {
		t.busy = map[string]bool{}
	}
	t.busy[user] = true
	return func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		delete(t.busy, user) // Xoá hẳn, không thì map lớn dần theo số người từng xem.
	}, true
}

// keyIDPattern là khuôn của một mã khoá: 8 byte đầu của SHA-256, viết hex thường (packagecontract.KeyID).
var keyIDPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// maxPackageKeys là số mã khoá nhiều nhất của một gói, bằng trần chữ ký số ở phần đầu tệp .edrpkg.
const maxPackageKeys = 4

// packageRef đọc và kiểm một gói mà Update Service nói tới.
//
// Trả INVALID_ARGUMENT nêu trường sai. Lỗi này nghĩa là hai dịch vụ lệch bản hoặc có lỗi lập trình, nên gửi lại cũng vô
// ích.
func packageRef(in *dev1.RulePackageRef) (ledger.PackageRef, error) {
	id, err := uuid.Parse(in.GetPackageId())
	if err != nil || id == uuid.Nil {
		return ledger.PackageRef{}, status.Error(codes.InvalidArgument, "package_id không hợp lệ")
	}
	if !packagecontract.ValidPackageName(in.GetName()) {
		return ledger.PackageRef{}, status.Error(codes.InvalidArgument, "tên gói không hợp lệ")
	}
	version, err := packagecontract.ParseVersion(in.GetVersion())
	if err != nil {
		return ledger.PackageRef{}, status.Error(codes.InvalidArgument, "phiên bản gói không hợp lệ")
	}
	if len(in.GetManifestSha256()) != 32 { // Cỡ của SHA-256.
		return ledger.PackageRef{}, status.Error(codes.InvalidArgument, "manifest_sha256 phải dài 32 byte")
	}
	if n := len(in.GetKeyIds()); n < 1 || n > maxPackageKeys || !validKeyIDs(in.GetKeyIds()) {
		return ledger.PackageRef{}, status.Error(codes.InvalidArgument, "mã khoá của gói không hợp lệ")
	}
	// Từng trường như chú thích ở ledger.PackageRef.
	return ledger.PackageRef{ID: id, Name: in.GetName(), Version: version, Manifest: in.GetManifestSha256(), KeyIDs: in.GetKeyIds()}, nil
}

// validKeyIDs cho biết mọi mã khoá đúng khuôn. Danh sách rỗng là đúng.
func validKeyIDs(ids []string) bool {
	return !slices.ContainsFunc(ids, func(id string) bool { return !keyIDPattern.MatchString(id) })
}

// SyncRulePackages nhận mọi gói luật còn trong kho của Update Service cùng các khoá đang tin, và trả tình trạng từng gói
// (06.16 mục 20). Trả các mã lỗi ghi ở proto.
func (s *server) SyncRulePackages(ctx context.Context, req *dev1.SyncRulePackagesRequest) (*dev1.SyncRulePackagesResponse, error) {
	if len(req.GetPackages()) > contract.MaxSyncPackages {
		return nil, status.Error(codes.InvalidArgument, "quá nhiều gói luật trong một lần báo")
	}
	if !validKeyIDs(req.GetTrustedKeyIds()) {
		return nil, status.Error(codes.InvalidArgument, "mã khoá đang tin không hợp lệ")
	}
	var refs []ledger.PackageRef
	// Hai dòng trùng thì câu nhận mã lần nhập ghi một dòng hai lần, và không biết dòng nào thắng.
	ids, versions := map[uuid.UUID]bool{}, map[string]bool{}
	for _, in := range req.GetPackages() {
		ref, err := packageRef(in)
		if err != nil {
			return nil, err
		}
		version := in.GetName() + "/" + in.GetVersion() // ParseVersion chỉ nhận một cách viết cho mỗi phiên bản.
		if ids[ref.ID] || versions[version] {
			return nil, status.Error(codes.InvalidArgument, "một gói luật có mặt hai lần")
		}
		ids[ref.ID], versions[version] = true, true
		refs = append(refs, ref)
	}
	statuses, err := s.book.SyncPackages(ctx, refs, req.GetTrustedKeyIds())
	if err != nil {
		return nil, s.deliveryFailure(ctx, "không nhận được danh sách gói luật", err)
	}
	out := &dev1.SyncRulePackagesResponse{}
	for _, st := range statuses {
		out.Statuses = append(out.Statuses, packageStatusMessage(st))
	}
	return out, nil
}

// PutRulePackage nhận trọn nội dung một gói, kiểm mọi luật và lưu lại (06.16 mục 20). Gói có luật sai vẫn trả OK với tình
// trạng REJECTED. Trả các mã lỗi ghi ở proto.
func (s *server) PutRulePackage(ctx context.Context, req *dev1.PutRulePackageRequest) (*dev1.PutRulePackageResponse, error) {
	ref, err := packageRef(req.GetPackage())
	if err != nil {
		return nil, err
	}
	switch size := int64(len(req.GetRulesJson())); {
	case req.GetTitle() == "":
		return nil, status.Error(codes.InvalidArgument, "gói luật thiếu tiêu đề")
	case !req.GetReleasedAt().IsValid(): // Vắng cũng là không hợp lệ.
		return nil, status.Error(codes.InvalidArgument, "giờ phát hành không hợp lệ")
	case size == 0 || size > contract.MaxRulesFile():
		return nil, status.Error(codes.InvalidArgument, "rules.json rỗng hoặc quá cỡ")
	}
	release, err := s.writeReader.take(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	file := readRulesFile(ref.Name, req.GetRulesJson())
	st, err := s.book.PutPackage(ctx, ledger.PackageContent{
		PackageRef: ref,                               // Gói nào.
		Title:      req.GetTitle(),                    // Tên cho người đọc.
		ReleasedAt: req.GetReleasedAt().AsTime(),      // Giờ phát hành.
		ImportedBy: req.GetImportedByName(),           // Rỗng khi Update Service nhận lại gói từ kho.
		RulesJSON:  req.GetRulesJson(),                // Đọc lại khi xem trước và khi áp dụng.
		RuleCount:  file.count,                        // Hiện trên trang.
		Problems:   file.problems, BadRules: file.bad, // Khác 0: gói bị từ chối.
	})
	if err != nil {
		return nil, s.deliveryFailure(ctx, "không lưu được gói luật", err)
	}
	s.log.InfoContext(ctx, "nhận gói luật", "package_id", ref.ID, "name", ref.Name, "version", req.GetPackage().GetVersion(),
		"state", st.State, "rules", file.count, "bad_rules", file.bad)
	return &dev1.PutRulePackageResponse{Status: packageStatusMessage(st)}, nil
}

// deliveryFailure đổi lỗi của hai RPC phía Update Service sang lỗi gRPC. Dữ liệu mà PostgreSQL không bao giờ nhận thành
// INVALID_ARGUMENT, để Update Service thôi gửi lại; lỗi khác là UNAVAILABLE và chi tiết chỉ nằm trong log.
//
// op là việc đang làm, làm dòng log.
func (s *server) deliveryFailure(ctx context.Context, op string, err error) error {
	if ctx.Err() != nil {
		return status.FromContextError(ctx.Err()).Err()
	}
	s.log.ErrorContext(ctx, op, "err", err)
	if strings.HasPrefix(ledger.FaultCode(err), "SQLSTATE_") {
		return status.Error(codes.InvalidArgument, "gói luật có giá trị không lưu được")
	}
	return status.Error(codes.Unavailable, "chưa lưu được gói luật")
}

// packageStates đổi tình trạng ledger trả cho Update Service sang enum. Ba tình trạng của gói đang giữ lấy ở hợp đồng.
var packageStates = map[string]dev1.RulePackageState{
	ledger.PackageNeeded:  dev1.RulePackageState_RULE_PACKAGE_STATE_NEEDED,  // Update Service phải gửi nội dung.
	ledger.PackageRemoved: dev1.RulePackageState_RULE_PACKAGE_STATE_REMOVED, // Update Service xoá tệp.
}

// packageStatusMessage đổi tình trạng một gói sang thông điệp cho Update Service.
func packageStatusMessage(st ledger.PackageStatus) *dev1.RulePackageStatus {
	state, ok := packageStates[st.State]
	if !ok {
		state = contract.RulePackageState(st.State)
	}
	return &dev1.RulePackageStatus{
		PackageId:    st.ID.String(),               // Gói được hỏi.
		State:        state,                        // Tình trạng.
		Problems:     problemMessages(st.Problems), // Đã cắt theo trần của hợp đồng.
		ProblemCount: st.ProblemCount,              // Tổng số luật sai.
	}
}

// problemMessages đổi danh sách luật sai sang thông điệp.
func problemMessages(problems []ledger.PackageProblem) []*dev1.RuleProblem {
	var out []*dev1.RuleProblem
	for _, p := range problems {
		// Mã luật, mã lỗi, chỗ sai: như chú thích ở ledger.PackageProblem.
		out = append(out, &dev1.RuleProblem{RuleKey: p.RuleKey, Code: p.Code, Detail: p.Detail})
	}
	return out
}

// ListRulePackages trả mọi gói đang giữ. Trả các mã lỗi ghi ở proto.
func (s *server) ListRulePackages(ctx context.Context, req *dev1.ListRulePackagesRequest) (*dev1.ListRulePackagesResponse, error) {
	if _, err := viewerScope(req.GetActor()); err != nil {
		return nil, err
	}
	packages, err := s.book.Packages(ctx)
	if err != nil {
		return nil, s.readFailure(ctx, err)
	}
	out := &dev1.ListRulePackagesResponse{}
	for _, p := range packages {
		out.Packages = append(out.Packages, packageMessage(p))
	}
	return out, nil
}

// PreviewRulePackage tính việc sẽ làm nếu áp dụng gói ngay bây giờ, và không ghi gì (06.16 mục 21). Mỗi người chỉ có một
// lượt xem trước một lúc. Trả các mã lỗi ghi ở proto.
func (s *server) PreviewRulePackage(ctx context.Context, req *dev1.PreviewRulePackageRequest) (*dev1.PreviewRulePackageResponse, error) {
	if _, err := viewerScope(req.GetActor()); err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.GetPackageId())
	if err != nil {
		return nil, packageNotFound()
	}
	// Chặn trước khi xếp hàng: không thì một người bấm liên tục chiếm hết hàng, và không ai khác xem trước được.
	done, ok := s.previewing.start(uuid.MustParse(req.GetActor().GetUserId()).String()) // viewerScope vừa kiểm UUID.
	if !ok {
		return nil, rpcerr.New(codes.ResourceExhausted, contract.Domain, contract.RulePackagePreviewBusyReason, "bạn đang có một lượt xem trước khác")
	}
	defer done()
	release, err := s.previewReader.take(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	stored, rules, err := s.packageRules(ctx, id)
	if err != nil {
		return nil, s.previewFailure(ctx, err)
	}
	preview, err := s.book.PreviewPackage(ctx, stored, rules)
	if err != nil {
		return nil, s.previewFailure(ctx, err)
	}
	return previewMessage(preview), nil
}

// errPackageInvalid báo bản server này không nhận một luật mà bản trước đã nhận.
var errPackageInvalid = errors.New("gói luật có luật mà bản server này không nhận")

// packageRules đọc tệp của gói id đang chờ rồi kiểm lại mọi luật. Gọi khi đang giữ một chỗ đọc tệp.
//
// Trả ledger.ErrPackageNotFound, ledger.ErrPackageChanged, errPackageInvalid hoặc lỗi PostgreSQL.
func (s *server) packageRules(ctx context.Context, id uuid.UUID) (ledger.PackageFile, []ledger.PackageRule, error) {
	stored, err := s.book.PackageFile(ctx, id)
	if err != nil {
		return ledger.PackageFile{}, nil, err
	}
	file := readRulesFile(stored.Name, stored.Data)
	stored.Data = nil // Các luật đã đọc xong; trả lại tới 20 MiB trước phần việc với database.
	if file.bad > 0 {
		return ledger.PackageFile{}, nil, errPackageInvalid
	}
	return stored, file.rules, nil
}

// packageNotFound là lỗi khi không giữ lần nhập được hỏi: đã bị gỡ, bị thay, vừa nhập lại nên đổi mã, hoặc mã sai khuôn.
func packageNotFound() error {
	return rpcerr.New(codes.NotFound, contract.Domain, contract.RulePackageNotFoundReason, "không tìm thấy gói luật")
}

// previewFailure đổi lỗi xem trước sang lỗi gRPC.
func (s *server) previewFailure(ctx context.Context, err error) error {
	if _, refusal := packageRefusal(err); refusal != nil {
		return refusal
	}
	return s.readFailure(ctx, err)
}

// packageRefusal đổi lỗi nghiệp vụ của việc xem trước hay áp dụng sang lý do ghi vào kiểm toán và lỗi gRPC trả cho người
// dùng. Trả rỗng và nil khi err không phải lỗi nghiệp vụ.
func packageRefusal(err error) (string, error) {
	switch {
	case errors.Is(err, ledger.ErrPackageNotFound):
		return "package_not_found", packageNotFound()
	case errors.Is(err, ledger.ErrPackageChanged):
		return "package_changed", rpcerr.New(codes.Aborted, contract.Domain, contract.RulePackageChangedReason, "gói luật không còn chờ áp dụng")
	case errors.Is(err, ledger.ErrPreviewStale):
		return "preview_stale", rpcerr.New(codes.Aborted, contract.Domain, contract.RulePackagePreviewStaleReason, "luật đã đổi từ lúc xem trước")
	case errors.Is(err, ledger.ErrPackageKeyRemoved):
		return "key_removed", rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.RulePackageKeyRemovedReason, "khoá ký gói này đã bị gỡ khỏi server")
	case errors.Is(err, ledger.ErrPackageNotNewer):
		return "not_newer", rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.RulePackageNotNewerReason, "đang dùng phiên bản bằng hoặc mới hơn")
	case errors.Is(err, errPackageInvalid):
		return "package_invalid", rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.RulePackageInvalidReason, "bản server này không nhận một luật trong gói")
	}
	return "", nil
}

// ApplyRulePackage áp dụng đúng bản đã xem trước, tất cả hoặc không gì cả (06.16 mục 22). Mọi lần bị từ chối để lại một
// dòng kiểm toán. Trả các mã lỗi ghi ở proto.
func (s *server) ApplyRulePackage(ctx context.Context, req *dev1.ApplyRulePackageRequest) (*dev1.ApplyRulePackageResponse, error) {
	id, parseErr := uuid.Parse(req.GetPackageId()) // Sai khuôn thì uuid.Nil, để kiểm toán ghi ô trống.
	by, err := s.packageWriter(ctx, ledger.ActionPackageApply, req.GetActor(), id)
	if err != nil {
		return nil, err
	}
	if parseErr != nil {
		return nil, s.applyFailure(ctx, by, id, ledger.ErrPackageNotFound)
	}
	release, err := s.writeReader.take(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	stored, rules, err := s.packageRules(ctx, id)
	if err != nil {
		return nil, s.applyFailure(ctx, by, id, err)
	}
	started := s.now()
	applied, rewound, err := s.book.ApplyPackage(ctx, s.audit, by, req.GetActor().GetUsername(), req.GetPreviewToken(), stored, rules, s.safeHorizon)
	if _, refusal := packageRefusal(err); refusal == nil {
		// Ghi cả lần không xong: lần chạm hạn 45 giây chính là lần cần thấy. Lần bị từ chối thì dừng sớm nên không tính.
		s.timings.PackageApply.Observe(s.now().Sub(started).Seconds())
	}
	if err != nil {
		return nil, s.applyFailure(ctx, by, id, err)
	}
	if rewound {
		s.log.WarnContext(ctx, clockBackMessage)
	}
	s.log.InfoContext(ctx, "đã áp dụng gói luật", "package_id", id, "name", applied.Name, "version", applied.Version, "running", applied.Running)
	return &dev1.ApplyRulePackageResponse{Package: packageMessage(applied)}, nil
}

// RemoveRulePackage gỡ một gói ở tình trạng bất kỳ (06.16 mục 23). Gói đang dùng thì mọi luật của nó rời gói và luật
// đang chạy bị tạm dừng; gói chờ xem trước hay bị từ chối chỉ rời danh sách. Chỉ Administrator có phạm vi toàn bộ nhóm.
// Mọi lần bị từ chối để lại một dòng kiểm toán. Trả các mã lỗi ghi ở proto.
func (s *server) RemoveRulePackage(ctx context.Context, req *dev1.RemoveRulePackageRequest) (*dev1.RemoveRulePackageResponse, error) {
	id, parseErr := uuid.Parse(req.GetPackageId()) // Sai khuôn thì uuid.Nil, để kiểm toán ghi ô trống.
	by, err := s.packageWriter(ctx, ledger.ActionPackageRemove, req.GetActor(), id)
	if err != nil {
		return nil, err
	}
	// Tình trạng người gỡ đang thấy. Không có nó thì không biết họ định gỡ một gói đang chờ hay gói đang dùng.
	expected := contract.RulePackageStateName(req.GetExpectedState())
	if expected == "" {
		return nil, status.Error(codes.InvalidArgument, "expected_state không hợp lệ")
	}
	if parseErr != nil {
		return nil, s.removeFailure(ctx, by, id, ledger.ErrPackageNotFound)
	}
	removed, err := s.book.RemovePackage(ctx, s.audit, by, id, expected)
	if err != nil {
		return nil, s.removeFailure(ctx, by, id, err)
	}
	s.log.InfoContext(ctx, "đã gỡ gói luật", "package_id", id, "name", removed.Name, "version", removed.Version, "paused", removed.Paused)
	return &dev1.RemoveRulePackageResponse{Paused: uint32(removed.Paused)}, nil // #nosec G115 -- tối đa bằng trần số luật đang chạy.
}

// removeFailure đổi lỗi gỡ sang lỗi gRPC, và ghi kiểm toán khi bị từ chối vì nghiệp vụ. Lỗi hạ tầng chỉ vào log.
func (s *server) removeFailure(ctx context.Context, by ledger.Author, id uuid.UUID, err error) error {
	if errors.Is(err, ledger.ErrPackageChanged) {
		// Cùng reason với lúc áp dụng, nhưng câu khác: ở đây gói có thể đã được áp dụng hoặc chưa.
		s.packageRefused(ctx, by, ledger.ActionPackageRemove, id, "package_changed")
		return rpcerr.New(codes.Aborted, contract.Domain, contract.RulePackageChangedReason, "gói luật không còn ở tình trạng bạn đang thấy")
	}
	if reason, refusal := packageRefusal(err); refusal != nil {
		s.packageRefused(ctx, by, ledger.ActionPackageRemove, id, reason)
		return refusal
	}
	switch {
	case errors.Is(err, audit.ErrWrite):
		return status.Error(codes.Unavailable, "chưa ghi được kiểm toán") // Recorder đã ghi log và số đo.
	case ctx.Err() != nil:
		return status.FromContextError(ctx.Err()).Err()
	}
	s.log.ErrorContext(ctx, "không gỡ được gói luật", "package_id", id, "err", err)
	return status.Error(codes.Unavailable, "chưa gỡ được gói luật")
}

// packageWriter xác nhận actor được áp dụng và gỡ gói, rồi trả người làm. Luật của gói chạy trên mọi nhóm, nên
// Administrator chỉ được cấp vài nhóm không được làm. API Gateway đã kiểm vai trò; ở đây kiểm lại để một lỗi ở đó không
// thành quyền ghi.
//
// action là hành động đang thử và id là gói đang thử, cho dòng kiểm toán. Trả PERMISSION_DENIED khi danh tính thiếu, IP
// sai dạng hoặc thiếu quyền.
func (s *server) packageWriter(ctx context.Context, action string, actor *am.AdminActor, id uuid.UUID) (ledger.Author, error) {
	by, err := author(ctx, actor)
	if err != nil {
		return ledger.Author{}, err
	}
	if actor.GetRole() != auth.RoleAdministrator || !actor.GetAllGroups() {
		s.packageRefused(ctx, by, action, id, "forbidden")
		return ledger.Author{}, rpcerr.New(codes.PermissionDenied, contract.Domain, auth.Forbidden, "áp dụng và gỡ gói luật cần Administrator có phạm vi toàn bộ nhóm")
	}
	return by, nil
}

// packageRefused ghi một lần áp dụng hay gỡ (action) bị từ chối. Không ghi được thì vẫn từ chối: Recorder đã ghi log và
// số đo.
func (s *server) packageRefused(ctx context.Context, by ledger.Author, action string, id uuid.UUID, reason string) {
	_ = s.book.PackageRefused(ctx, s.audit, by, action, id, reason)
}

// applyFailure đổi lỗi áp dụng sang lỗi gRPC, và ghi kiểm toán khi bị từ chối vì nghiệp vụ hay vì kho sự kiện không trả
// lời. Lỗi hạ tầng khác chỉ vào log.
func (s *server) applyFailure(ctx context.Context, by ledger.Author, id uuid.UUID, err error) error {
	if reason, refusal := packageRefusal(err); refusal != nil {
		s.packageRefused(ctx, by, ledger.ActionPackageApply, id, reason)
		return refusal
	}
	switch {
	case errors.Is(err, ledger.ErrHorizonUnknown) && ctx.Err() == nil:
		s.log.WarnContext(ctx, "không đọc được mốc an toàn của kho để áp dụng gói luật", "package_id", id, "err", err)
		s.packageRefused(ctx, by, ledger.ActionPackageApply, id, "store_unavailable")
		return status.Error(codes.Unavailable, "chưa đọc được mốc an toàn của kho sự kiện")
	case errors.Is(err, audit.ErrWrite):
		return status.Error(codes.Unavailable, "chưa ghi được kiểm toán") // Recorder đã ghi log và số đo.
	case ctx.Err() != nil:
		return status.FromContextError(ctx.Err()).Err()
	}
	s.log.ErrorContext(ctx, "không áp dụng được gói luật", "package_id", id, "err", err)
	return status.Error(codes.Unavailable, "chưa áp dụng được gói luật")
}

// packageBlocks đổi lý do gói không áp dụng được sang enum. Không bị chặn thì là UNSPECIFIED.
var packageBlocks = map[string]dev1.RulePackageBlock{
	ledger.BlockKeyRemoved: dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_KEY_REMOVED, // Không khoá nào còn được tin.
	ledger.BlockNotNewer:   dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_NOT_NEWER,   // Đang dùng bản bằng hoặc mới hơn.
}

// packageMessage đổi một gói đang giữ sang thông điệp cho API Gateway.
func packageMessage(p ledger.PackageInfo) *dev1.RulePackage {
	out := &dev1.RulePackage{
		PackageId:      p.ID.String(),                      // Lần nhập hiện tại.
		Name:           p.Name,                             // Tên gói.
		Title:          p.Title,                            // Tên cho người đọc.
		Version:        p.Version,                          // Ba số.
		ReleasedAt:     timestamppb.New(p.ReleasedAt),      // Giờ phát hành.
		ImportedByName: p.ImportedBy,                       // Rỗng khi nhận lại từ kho.
		ReceivedAt:     timestamppb.New(p.ReceivedAt),      // Lúc nhận nội dung.
		State:          contract.RulePackageState(p.State), // Chờ, bị từ chối hay đang dùng.
		RuleCount:      p.RuleCount,                        // Số luật trong tệp.
		Blocked:        packageBlocks[p.Blocked],           // Vì sao không áp dụng được.
		Problems:       problemMessages(p.Problems),        // Khi bị từ chối.
		ProblemCount:   p.ProblemCount,                     // Tổng số luật sai.
		AppliedByName:  p.AppliedBy,                        // Khi đang dùng.
		RunningCount:   p.Running,                          // Khi đang dùng.
	}
	if !p.AppliedAt.IsZero() {
		out.AppliedAt = timestamppb.New(p.AppliedAt)
	}
	return out
}

// changeKinds đổi danh sách của một dòng xem trước sang enum.
var changeKinds = map[string]dev1.RuleChangeKind{
	ledger.ChangeAdded:   dev1.RuleChangeKind_RULE_CHANGE_KIND_ADDED,   // Bản đang dùng không có.
	ledger.ChangeChanged: dev1.RuleChangeKind_RULE_CHANGE_KIND_CHANGED, // Có trong cả hai bản.
	ledger.ChangeDropped: dev1.RuleChangeKind_RULE_CHANGE_KIND_DROPPED, // Bản mới không có.
}

// previewMessage đổi bản xem trước sang phản hồi.
func previewMessage(p ledger.PackagePreview) *dev1.PreviewRulePackageResponse {
	out := &dev1.PreviewRulePackageResponse{
		Package:         packageMessage(p.Package), // Gói đang xem, kể cả lý do bị chặn.
		PreviewToken:    p.Token,                   // Gửi lại khi áp dụng.
		ReplacesVersion: p.Replaces,                // Phiên bản sẽ bị thay.
		Unchanged:       p.Unchanged,               // Số luật không đổi gì.
		DropsVersions:   p.Drops,                   // Các bản nhỏ hơn sẽ rời kho.
	}
	for _, c := range p.Changes {
		out.Changes = append(out.Changes, &dev1.RuleChange{
			Kind:           changeKinds[c.Kind],         // Thêm, Đổi hay Bỏ.
			RuleKey:        c.Key,                       // Mã luật trong gói.
			RuleId:         c.ID.String(),               // Để mở luật.
			Name:           c.Name,                      // Tên hiện trên trang.
			Counting:       c.Counting,                  // Luật đếm hay luật lọc.
			ModeBefore:     contract.Mode(c.Before),     // UNSPECIFIED khi luật chưa có.
			ModeAfter:      contract.Mode(c.After),      // Sau khi áp dụng.
			NoSlot:         c.NoSlot,                    // Thiếu chỗ chạy.
			ModeRemembered: contract.Mode(c.Remembered), // Chế độ trước lúc tạm dừng.
			RestSkipped:    c.RestSkipped,               // Đoạn đã nghỉ được bỏ qua.
		})
	}
	return out
}
