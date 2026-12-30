package agentmanagement

// Phát hành bộ nhận diện mã độc (06.20 mục 22, 23.1, 26.5 và 27.1). Mọi thao tác khoá dòng duy nhất của content_rollout trước
// khi đọc gì, nên chúng chạy lần lượt dù có nhiều tiến trình Agent Management. Trong giao dịch đó mọi mốc dùng một giờ
// PostgreSQL, đọc sau khi đã có khoá.
//
// Thứ tự khoá: content_rollout → nhóm thử (FOR KEY SHARE) → dòng danh mục (FOR SHARE) → agent_status_report → content_load.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// auditContentObject là loại đối tượng của mọi bản ghi kiểm toán ở phần này. ID đối tượng là lần phát hành.
const auditContentObject = "content_release"

// contentService phục vụ AgentContentService. Quyền gọi (RequestContentLoad cho Agent Gateway, phần còn lại cho API Gateway)
// nằm ở RPCPolicy trong NewGRPCServer.
type contentService struct {
	am.UnimplementedAgentContentServiceServer
	db      *sql.DB         // Pool role runtime của Agent Management.
	audit   *audit.Recorder // Kiểm toán ghi cùng giao dịch với lần phát hành.
	log     *slog.Logger    // Chi tiết lỗi kho chỉ nằm ở đây.
	notices *PolicyNotices  // Báo mọi Agent sau commit; nil thì chỉ còn lần đối chiếu 60 giây.
	metrics *ContentMetrics // Đếm lần xin nạp bị từ chối; nil thì không đếm.
	jitter  time.Duration   // Khoảng chờ ngẫu nhiên ghi vào nội dung lúc ra mọi Máy.
}

// unavailable ghi lỗi kho vào log rồi trả UNAVAILABLE không kèm chi tiết. doing nói việc đang làm dở.
func (s *contentService) unavailable(ctx context.Context, doing string, err error) error {
	s.log.ErrorContext(ctx, "đường phát hành bộ nhận diện gặp lỗi kho", "doing", doing, "err", err)
	return adminUnavailable()
}

// contentOrder là một lần bấm Phát hành hoặc Phát hành ngay.
type contentOrder struct {
	action     string                  // contract.ContentReleaseAction hoặc ContentReleaseNowAction, cũng là tên trong kiểm toán.
	version    packagecontract.Version // Phiên bản người bấm chọn.
	revision   int64                   // Tình hình trang đang hiện lúc bấm.
	confirmBad bool                    // Người bấm biết bản này từng bị đánh dấu lỗi.
	reason     string                  // Lý do đã kiểm; rỗng khi bấm Phát hành.
	event      audit.Event             // Phần chung của bản ghi kiểm toán: ai bấm, từ đâu, yêu cầu nào.
	username   string                  // Tên đăng nhập lúc bấm, ghi vào dòng phát hành.
}

// now báo đây là lần bấm Phát hành ngay: bỏ qua nhóm thử và bắt buộc có lý do.
func (o contentOrder) now() bool { return o.action == contract.ContentReleaseNowAction }

// contentReleaseDetails là audit_events.details của một lần phát hành (06.20 mục 31). Trường vắng không xuất hiện.
type contentReleaseDetails struct {
	Version      string `json:"version"`                  // Bản vừa phát hành, hoặc bản người bấm chọn khi bị từ chối.
	ContentID    string `json:"content_id,omitempty"`     // SHA-256 của manifest, dạng hex.
	TrialGroupID string `json:"trial_group_id,omitempty"` // Nhóm thử; vắng khi ra thẳng mọi Máy.
	TrialHours   int32  `json:"trial_hours,omitempty"`    // Số giờ thử.
	Reason       string `json:"reason,omitempty"`         // Lý do của Phát hành ngay.
	ConfirmBad   bool   `json:"confirm_bad,omitempty"`    // Người bấm đã xác nhận phát hành một bản từng bị đánh dấu lỗi.
	Replaced     string `json:"replaced,omitempty"`       // Bản đang phát hành trước lần bấm; chỉ khi bản mới ra mọi Máy.
	EndedTrial   string `json:"ended_trial,omitempty"`    // Bản đang thử phải nhường chỗ.
}

// StartContentRelease là nút Phát hành: vào nhóm thử đã chọn, hoặc ra thẳng mọi Máy khi chưa chọn nhóm thử (Q6).
//
// Lỗi: PERMISSION_DENIED khi không phải Administrator có phạm vi toàn bộ; INVALID_ARGUMENT khi phiên bản không phải ba số;
// FAILED_PRECONDITION với ROLLOUT_CHANGED, CONTENT_UNAVAILABLE, RELEASE_NOT_NEWER, RELEASE_MARKED_BAD hoặc TRIAL_GROUP_GONE;
// UNAVAILABLE khi kho lỗi. Lần bị từ chối có một dòng kiểm toán thất bại, trừ khi yêu cầu sai khuôn.
func (s *contentService) StartContentRelease(ctx context.Context, req *am.StartContentReleaseRequest) (*am.StartContentReleaseResponse, error) {
	rollout, err := s.release(ctx, req.GetActor(), req.GetVersion(), contentOrder{
		action: contract.ContentReleaseAction, revision: req.GetRevision(), confirmBad: req.GetConfirmBad(),
	})
	if err != nil {
		return nil, err
	}
	return &am.StartContentReleaseResponse{Rollout: rollout}, nil
}

// ReleaseContentNow là nút Phát hành ngay: ra mọi Máy, bỏ qua nhóm thử, kể cả với chính bản đang thử hay đang bị giữ lại.
//
// Lỗi: như StartContentRelease trừ TRIAL_GROUP_GONE, thêm INVALID_ARGUMENT khi lý do không đủ 10–500 ký tự.
func (s *contentService) ReleaseContentNow(ctx context.Context, req *am.ReleaseContentNowRequest) (*am.ReleaseContentNowResponse, error) {
	reason, ok := contract.CleanContentReason(req.GetReason())
	order := contentOrder{
		action: contract.ContentReleaseNowAction, revision: req.GetRevision(), confirmBad: req.GetConfirmBad(), reason: reason,
	}
	version := req.GetVersion()
	if !ok {
		version = "" // Lý do sai khuôn thì trả cùng mã với phiên bản sai khuôn, sau khi đã kiểm quyền.
	}
	rollout, err := s.release(ctx, req.GetActor(), version, order)
	if err != nil {
		return nil, err
	}
	return &am.ReleaseContentNowResponse{Rollout: rollout}, nil
}

// release kiểm quyền, chạy một lần phát hành trong một giao dịch, rồi báo mọi Agent.
//
// Tham số:
//   - actor:   người bấm do API Gateway chuyển sang.
//   - version: phiên bản người bấm chọn, chưa kiểm khuôn.
//   - order:   phần còn lại của lần bấm; version, event và username do hàm này điền.
//
// Trả tình hình ngay sau lần bấm, hoặc lỗi như StartContentRelease.
func (s *contentService) release(ctx context.Context, actor *am.AdminActor, version string, order contentOrder) (*am.ContentRollout, error) {
	scope, event, err := authorizeAgentActor(ctx, actor)
	if err != nil {
		return nil, err // Không biết ai bấm nên không có gì để ghi kiểm toán.
	}
	order.event, order.username = operationEvent(event, order.action, auditContentObject, ""), actor.GetUsername()
	parsed, invalid := packagecontract.ParseVersion(version)
	if actor.GetRole() != iam.RoleAdministrator || !scope.all {
		shown := ""
		if invalid == nil {
			shown = parsed.String() // Chữ sai khuôn là do người gọi viết, không đưa vào bản ghi.
		}
		return nil, s.refused(ctx, order, shown, adminForbidden())
	}
	if invalid != nil {
		return nil, adminInvalid()
	}
	order.version = parsed

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, s.unavailable(ctx, "mở giao dịch phát hành", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	groups, err := s.releaseTx(ctx, tx, order)
	if err != nil {
		_ = tx.Rollback() // Nhả khoá trước khi ghi dòng kiểm toán thất bại bằng giao dịch khác.
		return nil, s.refused(ctx, order, parsed.String(), err)
	}
	rollout, err := readContentRollout(ctx, tx, scope)
	if err != nil {
		return nil, s.unavailable(ctx, "đọc tình hình sau khi phát hành", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, s.unavailable(ctx, "commit lần phát hành", err)
	}
	s.notices.groupsChanged(groups) // Mất thông báo thì lượt đối chiếu 60 giây bù.
	return rollout, nil
}

// refused trả lỗi cho người bấm. Từ chối có lý do thì ghi một dòng kiểm toán thất bại; không ghi được dòng đó thì vẫn từ chối.
// Lỗi kho thì ghi log và trả UNAVAILABLE. version là bản người bấm chọn, rỗng khi sai khuôn.
func (s *contentService) refused(ctx context.Context, order contentOrder, version string, err error) error {
	reason := rpcerr.Reason(err)
	if reason == "" {
		return s.unavailable(ctx, order.action, err)
	}
	event := order.event
	event.Outcome, event.ReasonCode = "failure", reason
	details, marshalErr := json.Marshal(contentReleaseDetails{Version: version, Reason: order.reason, ConfirmBad: order.confirmBad})
	if marshalErr == nil {
		event.Details = details
	}
	_ = s.audit.Record(ctx, s.db, event) // Recorder đã ghi log và số đo; quyết định từ chối giữ nguyên.
	return err
}

// contentRolloutState là dòng content_rollout đã khoá, cùng giờ của quyết định.
type contentRolloutState struct {
	revision   int64
	trialGroup uuid.NullUUID // Nhóm thử cho lần kế tiếp; NULL là chưa chọn.
	trialHours int32         // Số giờ thử cho lần kế tiếp.
	now        time.Time     // Giờ PostgreSQL đọc sau khi có khoá; dùng cho cả giao dịch.
}

// lockContentRollout khoá dòng duy nhất của content_rollout rồi đọc giờ. Phải là hai câu: clock_timestamp() trong cùng câu với
// FOR UPDATE được tính trước khi chờ khoá xong, nên có thể sớm hơn quyết định vừa commit. Trả lỗi database.
func lockContentRollout(ctx context.Context, tx *sql.Tx) (contentRolloutState, error) {
	var state contentRolloutState
	if err := tx.QueryRowContext(ctx, `SELECT revision, trial_group_id, trial_hours FROM content_rollout FOR UPDATE`).
		Scan(&state.revision, &state.trialGroup, &state.trialHours); err != nil {
		return state, fmt.Errorf("khoá tình hình phát hành bộ nhận diện: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&state.now); err != nil {
		return state, fmt.Errorf("đọc giờ của quyết định: %w", err)
	}
	return state, nil
}

// openRelease là một lần phát hành chưa kết thúc.
type openRelease struct {
	id       uuid.UUID
	version  packagecontract.Version
	manifest []byte // Mã nội dung lúc bấm, 32 byte.
}

// readOpenReleases trả các lần phát hành chưa kết thúc theo trạng thái. content_release_open bảo đảm mỗi trạng thái tối đa
// một. tx đang giữ khoá content_rollout. Trả lỗi database.
func readOpenReleases(ctx context.Context, tx *sql.Tx) (map[string]openRelease, error) {
	rows, err := tx.QueryContext(ctx, `SELECT stage, release_id, version, manifest_sha256 FROM content_release WHERE stage <> 'ended'`)
	if err != nil {
		return nil, fmt.Errorf("đọc các bản đang mở: %w", err)
	}
	defer func() { _ = rows.Close() }()
	open := map[string]openRelease{}
	for rows.Next() {
		var stage, version string
		var item openRelease
		if err := rows.Scan(&stage, &item.id, &version, &item.manifest); err != nil {
			return nil, fmt.Errorf("đọc một bản đang mở: %w", err)
		}
		if item.version, err = packagecontract.ParseVersion(version); err != nil {
			return nil, fmt.Errorf("phiên bản trong content_release: %w", err) // CHECK của bảng đã cấm.
		}
		open[stage] = item
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt các bản đang mở: %w", err)
	}
	return open, nil
}

// releaseTx là một lần phát hành: khoá, kiểm điều kiện, cấp dấu, chuyển trạng thái đúng thứ tự của 06.20 mục 26.5, ghi kiểm
// toán. tx là giao dịch của bên gọi; có lỗi thì bên gọi phải huỷ nó.
//
// Trả mọi nhóm đang dùng, để báo Agent của chúng sau commit. Trả lỗi gRPC có reason khi bị từ chối, lỗi thường khi kho hỏng.
func (s *contentService) releaseTx(ctx context.Context, tx *sql.Tx, order contentOrder) ([]uuid.UUID, error) {
	state, err := lockContentRollout(ctx, tx)
	if err != nil {
		return nil, err
	}
	if state.revision != order.revision {
		return nil, groupRefused(contract.RolloutChanged, "Tình hình phát hành vừa đổi. Tải lại trang rồi bấm lại.")
	}
	onTrial := !order.now() && state.trialGroup.Valid // Vào nhóm thử thay vì ra mọi Máy.
	if onTrial {
		if err := holdTrialGroup(ctx, tx, state.trialGroup.UUID); err != nil {
			return nil, err
		}
	}
	version := order.version.String()
	manifest, err := holdContentPackage(ctx, tx, version)
	if err != nil {
		return nil, err
	}
	open, err := readOpenReleases(ctx, tx)
	if err != nil {
		return nil, err
	}
	released, hasReleased := open[contract.ContentStageReleased]
	trial, hasTrial := open[contract.ContentStageTrial]
	// Phát hành ngay nhận cả chính bản đang thử: dòng đó đổi trạng thái chứ không sinh dòng mới.
	promote := order.now() && hasTrial && trial.version == order.version
	if promote && !bytes.Equal(trial.manifest, manifest) {
		return nil, contentUnavailable() // Kho đã có nội dung khác dưới cùng số phiên bản: gói đang thử không còn.
	}
	if hasReleased && order.version.Compare(released.version) <= 0 || hasTrial && !promote && order.version.Compare(trial.version) <= 0 {
		return nil, groupRefused(contract.ReleaseNotNewer, "Phiên bản phải cao hơn bản đang phát hành và bản đang thử.")
	}
	if err := checkMarkedBad(ctx, tx, version, order.confirmBad); err != nil {
		return nil, err
	}

	var mark int64
	if mark, err = nextContentMark(ctx, tx, state.now); err != nil {
		return nil, err
	}
	jitter := s.jitter // Ra mọi Máy thì trải đều lượt tải.
	if onTrial {
		jitter = 0 // Máy thử tải ngay.
	}
	fragment, err := contentFragment(version, manifest, mark, jitter)
	if err != nil {
		return nil, err
	}
	step := releaseStep{
		tx: tx, now: state.now, version: version, manifest: manifest, mark: mark, fragment: fragment,
		by: order.event.ActorID, byName: order.username, reason: sql.NullString{String: order.reason, Valid: order.reason != ""},
	}
	details := contentReleaseDetails{Version: version, ContentID: hex.EncodeToString(manifest), Reason: order.reason, ConfirmBad: order.confirmBad}
	releaseID := trial.id // Chỉ đúng cho Phát hành ngay chính bản đang thử; hai đường kia sinh dòng mới.
	switch {
	case promote:
		if err := step.vacateReleased(ctx); err != nil {
			return nil, err
		}
		if err := step.claimTrial(ctx); err != nil {
			return nil, err
		}
		if err := step.promoteTrial(ctx); err != nil {
			return nil, err
		}
	case onTrial:
		details.TrialGroupID, details.TrialHours = state.trialGroup.UUID.String(), state.trialHours
		if err := step.endTrial(ctx); err != nil {
			return nil, err
		}
		if releaseID, err = step.enterTrial(ctx, state.trialGroup.UUID, state.trialHours); err != nil {
			return nil, err
		}
	default:
		if err := step.endTrial(ctx); err != nil {
			return nil, err
		}
		if err := step.vacateReleased(ctx); err != nil {
			return nil, err
		}
		origin := contract.ContentOriginRelease
		if order.now() {
			origin = contract.ContentOriginReleaseNow
		}
		if releaseID, err = step.releaseToAll(ctx, origin); err != nil {
			return nil, err
		}
	}
	if hasReleased && !onTrial {
		details.Replaced = released.version.String()
	}
	if hasTrial && !promote {
		details.EndedTrial = trial.version.String()
	}
	if err := finishContentChange(ctx, tx, state.now); err != nil {
		return nil, err
	}
	event := order.event
	event.ObjectID = releaseID.String()
	if event.Details, err = json.Marshal(details); err != nil {
		return nil, fmt.Errorf("đóng gói bằng chứng kiểm toán: %w", err)
	}
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return nil, err
	}
	return liveGroups(ctx, tx)
}

// holdTrialGroup giữ dòng của nhóm thử để không ai xoá nó trước khi giao dịch này xong. Trả TRIAL_GROUP_GONE khi nhóm đã bị xoá:
// không lặng lẽ ra thẳng mọi Máy. Trả lỗi thường khi kho hỏng.
func holdTrialGroup(ctx context.Context, tx *sql.Tx, id uuid.UUID) error {
	var held uuid.UUID
	err := tx.QueryRowContext(ctx, `SELECT group_id FROM agent_group WHERE group_id = $1 AND deleted_at IS NULL FOR KEY SHARE`, id).Scan(&held)
	if errors.Is(err, sql.ErrNoRows) {
		return groupRefused(contract.TrialGroupGone, "Nhóm thử vừa bị xoá. Chọn nhóm thử khác trước.")
	}
	if err != nil {
		return fmt.Errorf("giữ nhóm thử: %w", err)
	}
	return nil
}

// holdContentPackage giữ dòng danh mục của bộ nhận diện version và trả mã nội dung của nó. RetirePackage khoá cùng dòng này FOR
// UPDATE, nên phát hành đua với xoá thì đúng một bên thắng (06.20 mục 29). Trả CONTENT_UNAVAILABLE khi gói không còn trong kho,
// lỗi thường khi kho hỏng.
func holdContentPackage(ctx context.Context, tx *sql.Tx, version string) ([]byte, error) {
	var manifest []byte
	err := tx.QueryRowContext(ctx, `SELECT manifest_sha256 FROM package_catalog WHERE kind = 'content' AND version = $1 FOR SHARE`, version).Scan(&manifest)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, contentUnavailable()
	}
	if err != nil {
		return nil, fmt.Errorf("giữ gói bộ nhận diện: %w", err)
	}
	return manifest, nil
}

// contentUnavailable báo gói không còn trong kho đúng nội dung cần phát hành.
func contentUnavailable() error {
	return groupRefused(contract.ContentUnavailable, "Bộ nhận diện này không còn trong kho gói.")
}

// checkMarkedBad trả RELEASE_MARKED_BAD khi lần phát hành gần nhất của version bị đánh dấu lỗi mà người bấm chưa xác nhận.
// Trả lỗi thường khi kho hỏng.
func checkMarkedBad(ctx context.Context, tx *sql.Tx, version string, confirmed bool) error {
	var bad bool
	err := tx.QueryRowContext(ctx, `
		SELECT bad_at IS NOT NULL FROM content_release WHERE version = $1 ORDER BY stage = 'ended', mark DESC LIMIT 1`, version).Scan(&bad)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("đọc lần phát hành trước của phiên bản: %w", err)
	}
	if bad && !confirmed {
		return groupRefused(contract.ReleaseMarkedBad, "Bản này từng bị đánh dấu lỗi.")
	}
	return nil
}

// nextContentMark cấp dấu cho một quyết định của người (06.20 mục 23.1): giờ now tính bằng mili giây, nhưng luôn lớn hơn dấu
// trước và lớn hơn mọi dấu Máy từng thấy. tx đang giữ khoá content_rollout. Trả lỗi database.
func nextContentMark(ctx context.Context, tx *sql.Tx, now time.Time) (int64, error) {
	var mark int64
	if err := tx.QueryRowContext(ctx, `
		UPDATE content_rollout SET last_mark = GREATEST(
			(extract(epoch FROM $1::timestamptz) * 1000)::bigint, -- Giờ hiện tại, mili giây.
			last_mark + 1, -- Đồng hồ lùi thì vẫn lớn hơn dấu trước.
			COALESCE((SELECT max(content_seen) + 1 FROM agent_status_report), 0) -- Database vừa về bản cũ: phải lớn hơn mọi dấu Máy từng thấy, nếu không lệnh rút cũ thắng quyết định này.
		) RETURNING last_mark`, now).Scan(&mark); err != nil {
		return 0, fmt.Errorf("cấp dấu quyết định: %w", err)
	}
	return mark, nil
}

// finishContentChange là phần cuối của mọi giao dịch làm trạng thái phát hành đổi: ghi lại mảnh lệnh rút và tăng revision (06.20
// mục 23.1, 23.3). revision lấy theo giờ chứ không đếm, nếu không thì sau khi khôi phục database số cũ trùng lại và nút trên
// một trang mở từ trước áp vào bản khác. Trả lỗi database.
func finishContentChange(ctx context.Context, tx *sql.Tx, now time.Time) error {
	withdrawals, err := withdrawalsFragment(ctx, tx)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE content_rollout SET withdrawals_content = $2,
			revision = GREATEST(revision + 1, (extract(epoch FROM $1::timestamptz) * 1000)::bigint)`, now, withdrawals); err != nil {
		return fmt.Errorf("tăng số lần đổi của tình hình phát hành: %w", err)
	}
	return nil
}

// liveGroups trả mọi nhóm đang dùng. Trạng thái phát hành đổi thì nội dung của mọi Agent có thể đổi. Trả lỗi database.
func liveGroups(ctx context.Context, tx *sql.Tx) ([]uuid.UUID, error) {
	rows, err := tx.QueryContext(ctx, `SELECT group_id FROM agent_group WHERE deleted_at IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("đọc các nhóm đang dùng: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("đọc một nhóm đang dùng: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt các nhóm đang dùng: %w", err)
	}
	return out, nil
}

// releaseStep là các câu dựng sẵn của 06.20 mục 26.5, dùng chung một giờ, một dấu và một mảnh nội dung. Thứ tự gọi là bắt buộc:
// chỉ mục của content_release cấm hai bản cùng một trạng thái ở từng câu, không đợi tới lúc commit. Mỗi hàm trả lỗi database.
type releaseStep struct {
	tx       *sql.Tx        // Giao dịch đang giữ khoá content_rollout.
	now      time.Time      // Giờ của quyết định.
	version  string         // Bản được phát hành.
	manifest []byte         // Mã nội dung của dòng danh mục đã khoá.
	mark     int64          // Dấu mới; phải bằng dấu trong fragment.
	fragment []byte         // Kết quả của contentFragment.
	by       string         // ID người bấm.
	byName   string         // Tên đăng nhập của người bấm.
	reason   sql.NullString // Lý do của Phát hành ngay; NULL khi bấm Phát hành.
}

// exec chạy một câu và bọc lỗi bằng doing.
func (r releaseStep) exec(ctx context.Context, doing, query string, args ...any) error {
	if _, err := r.tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("%s: %w", doing, err)
	}
	return nil
}

// endTrial là câu (a): bản đang thử nhường chỗ cho bản vừa bấm. Không có bản nào đang thử thì không đổi dòng nào.
func (r releaseStep) endTrial(ctx context.Context) error {
	return r.exec(ctx, "kết thúc bản đang thử", `
		UPDATE content_release SET stage = 'ended', ended_at = $1, ended_reason = 'superseded',
			held_at = NULL, held_reason = NULL, paused_at = NULL, paused_reason = NULL -- Chỉ bản đang thử mới được có held_at.
		WHERE stage = 'trial'`, r.now)
}

// enterTrial là câu (b): bản mới vào nhóm thử group trong hours giờ. Trả ID lần phát hành.
func (r releaseStep) enterTrial(ctx context.Context, group uuid.UUID, hours int32) (id uuid.UUID, err error) {
	if err := r.tx.QueryRowContext(ctx, `
		INSERT INTO content_release (version, manifest_sha256, origin, stage, first_mark, mark, content, started_at, started_by, started_by_name,
			trial_group_id, trial_hours, waiting_since)
		VALUES ($1, $2, 'release', 'trial', $3, $3, $4, $5, $6, $7, $8, $9, $5) RETURNING release_id`,
		r.version, r.manifest, r.mark, r.fragment, r.now, r.by, r.byName, group, hours).Scan(&id); err != nil {
		return uuid.Nil, fmt.Errorf("đưa bản mới vào nhóm thử: %w", err)
	}
	return id, nil
}

// vacateReleased là câu (c): bản đang phát hành nhường chỗ. Đây là nơi duy nhất quyết định bản nào thành bản trước: bản đang phát
// hành mà đang bị tạm dừng thì có người đã nghi ngờ nó, nên nó kết thúc và bản trước cũ giữ nguyên chỗ (Đ28). Hai câu riêng,
// đúng thứ tự này, vì chỉ mục content_release_open không cho hai bản cùng một trạng thái.
func (r releaseStep) vacateReleased(ctx context.Context) error {
	if err := r.exec(ctx, "kết thúc bản nhường chỗ", `
		UPDATE content_release SET stage = 'ended', ended_at = $1, ended_reason = 'replaced'
		WHERE stage = CASE WHEN EXISTS (SELECT 1 FROM content_release WHERE stage = 'released' AND paused_at IS NOT NULL) THEN 'released' ELSE 'previous' END`,
		r.now); err != nil {
		return err
	}
	return r.exec(ctx, "chuyển bản đang phát hành thành bản trước", `UPDATE content_release SET stage = 'previous' WHERE stage = 'released'`)
}

// releaseToAll là câu (d): dòng mới ra thẳng mọi Máy. origin là nút đã bấm. Trả ID lần phát hành.
func (r releaseStep) releaseToAll(ctx context.Context, origin string) (id uuid.UUID, err error) {
	if err := r.tx.QueryRowContext(ctx, `
		INSERT INTO content_release (version, manifest_sha256, origin, stage, first_mark, mark, content, started_at, started_by, started_by_name,
			reason, released_at, effective_from)
		VALUES ($1, $2, $8, 'released', $3, $3, $4, $5, $6, $7, $9, $5, $5) RETURNING release_id`,
		r.version, r.manifest, r.mark, r.fragment, r.now, r.by, r.byName, origin, r.reason).Scan(&id); err != nil {
		return uuid.Nil, fmt.Errorf("đưa bản mới ra mọi Máy: %w", err)
	}
	return id, nil
}

// claimTrial là câu (e): từ nay dòng đang thử là do lần bấm Phát hành ngay này. Ai bấm cho thử, lúc nào thì còn trong kiểm toán.
// Chạy trước promoteTrial, lúc dòng còn là trial.
func (r releaseStep) claimTrial(ctx context.Context) error {
	return r.exec(ctx, "ghi người bấm Phát hành ngay", `
		UPDATE content_release SET origin = 'release_now', reason = $2, started_at = $1, started_by = $3, started_by_name = $4
		WHERE stage = 'trial'`, r.now, r.reason, r.by, r.byName)
}

// promoteTrial là câu (f): bản đang thử ra mọi Máy. mark phải là đúng dấu trong mảnh, vì Máy xin nạp bằng dấu của mảnh và server
// so nó với cột này; first_mark giữ nguyên để lỗi của lúc thử vẫn được ghi.
func (r releaseStep) promoteTrial(ctx context.Context) error {
	return r.exec(ctx, "đưa bản đang thử ra mọi Máy", `
		UPDATE content_release SET stage = 'released', content = $2, released_at = $1, effective_from = $1, mark = $3,
			held_at = NULL, held_reason = NULL, paused_at = NULL, paused_reason = NULL
		WHERE stage = 'trial'`, r.now, r.fragment, r.mark)
}
