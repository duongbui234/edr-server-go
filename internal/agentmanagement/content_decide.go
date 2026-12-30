package agentmanagement

// Các nút gắn với một lần phát hành (06.20 mục 26.5, 27.1 và 27.2): Cho đi tiếp, Bỏ bản này ở đây; Tạm dừng, Chạy tiếp, Quay lại
// ở content_operate.go. Mọi nút đòi Administrator có phạm vi toàn bộ, khoá content_rollout, và gắn với đúng lần phát hành người
// bấm đang xem.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// contentSeen là ba số trang hiện lúc người bấm Cho đi tiếp (ContentRelease.unreviewed_*).
type contentSeen struct{ failures, files, lost uint32 }

// contentDecisionDetails là audit_events.details của các nút gắn với một lần phát hành (mục 31).
type contentDecisionDetails struct {
	ReleaseID string `json:"release_id"`          // Lần phát hành người bấm đang xem.
	Version   string `json:"version,omitempty"`   // Phiên bản; vắng khi bị từ chối trước lúc đọc được.
	Note      string `json:"note,omitempty"`      // Lời để lại khi Bỏ, hoặc lý do Quay lại.
	Stage     string `json:"stage,omitempty"`     // Trạng thái của bản lúc bấm Tạm dừng hay Chạy tiếp: trial hoặc released.
	ReturnTo  string `json:"return_to,omitempty"` // Bản được quay về; chỉ có ở content.return.
	Reason    string `json:"reason,omitempty"`    // contract.ContentPausedRestored khi database vừa khôi phục làm bản tạm dừng.
	Failures  *int64 `json:"failures,omitempty"`  // Số Máy lỗi vừa được cho qua; chỉ có ở continue thành công.
	Files     *int64 `json:"files,omitempty"`     // Số tệp cách ly vừa được cho qua.
	Lost      *int64 `json:"lost,omitempty"`      // Số Máy đã gỡ hay rời nhóm lúc chưa ổn vừa được cho qua.
}

// contentDecision là một lần bấm ở một lần phát hành đang mở.
type contentDecision struct {
	action   string   // Hành động kiểm toán: contract.ContentContinueAction, ContentDropAction, ContentPauseAction…
	release  string   // release_id người bấm gửi lên, chưa kiểm khuôn.
	revision int64    // Revision của tình hình người bấm đang xem; không dùng khi anyRevision.
	stages   []string // Các trạng thái nhận được nút này. Lần phát hành không nằm ở đó thì RELEASE_ENDED.
	// anyRevision bỏ qua việc so revision. Chỉ Tạm dừng dùng: lúc gấp phải bấm được dù trang đã cũ.
	anyRevision bool
	// run làm phần riêng của nút, sau khi đã khoá tình hình và tìm thấy bản người bấm đang xem. open là mọi bản đang mở theo
	// trạng thái, stage là trạng thái của bản người bấm chọn.
	run func(ctx context.Context, tx *sql.Tx, state contentRolloutState, stage string, open map[string]openRelease, details *contentDecisionDetails) error
}

// ContinueContentTrial là nút Cho đi tiếp (06.20 mục 26.5): ghi nhận đúng những lỗi, tệp và Máy mất mà người bấm đã thấy, cấp
// dấu mới, và cho đồng hồ thử chạy tiếp từ chỗ đã đứng. Server không cho qua gì người bấm chưa thấy.
//
// Lỗi: PERMISSION_DENIED khi không phải Administrator có phạm vi toàn bộ; INVALID_ARGUMENT khi release_id sai khuôn;
// FAILED_PRECONDITION: ROLLOUT_CHANGED khi trang đã cũ hoặc tình hình đã xấu hơn ba số người bấm thấy, RELEASE_ENDED khi bản đó
// không còn đang thử hay không bị giữ; UNAVAILABLE khi kho hoặc kiểm toán lỗi. Mọi lỗi đều không đổi gì.
func (s *contentService) ContinueContentTrial(ctx context.Context, req *am.ContinueContentTrialRequest) (*am.ContinueContentTrialResponse, error) {
	seen := contentSeen{failures: req.GetFailuresSeen(), files: req.GetFilesSeen(), lost: req.GetLostSeen()}
	rollout, err := s.decide(ctx, req.GetActor(), contentDecision{
		action: contract.ContentContinueAction, release: req.GetReleaseId(), revision: req.GetRevision(),
		stages: []string{contract.ContentStageTrial},
		run: func(ctx context.Context, tx *sql.Tx, state contentRolloutState, _ string, open map[string]openRelease, details *contentDecisionDetails) error {
			return s.continueTx(ctx, tx, state, open[contract.ContentStageTrial], seen, details)
		},
	}, "")
	if err != nil {
		return nil, err
	}
	return &am.ContinueContentTrialResponse{Rollout: rollout}, nil
}

// DropContentTrial là nút Bỏ bản này (06.20 mục 27.1): kết thúc bản đang thử, đánh dấu lỗi, và sinh lệnh rút để mọi Máy đang chạy
// nó theo dấu cũ hơn phải rời, kể cả Máy đang tắt và Máy vừa được phép nạp.
//
// Lỗi: như ContinueContentTrial trừ phần ba số; INVALID_ARGUMENT khi lời để lại dài quá 500 ký tự hay có ký tự điều khiển.
func (s *contentService) DropContentTrial(ctx context.Context, req *am.DropContentTrialRequest) (*am.DropContentTrialResponse, error) {
	note, ok := contract.CleanContentNote(req.GetReason())
	release := req.GetReleaseId()
	if !ok {
		release = "" // Lời sai khuôn thì trả cùng mã với release_id sai khuôn, sau khi đã kiểm quyền.
	}
	rollout, err := s.decide(ctx, req.GetActor(), contentDecision{
		action: contract.ContentDropAction, release: release, revision: req.GetRevision(),
		stages: []string{contract.ContentStageTrial},
		run: func(ctx context.Context, tx *sql.Tx, state contentRolloutState, _ string, _ map[string]openRelease, _ *contentDecisionDetails) error {
			return dropTx(ctx, tx, state, note)
		},
	}, note)
	if err != nil {
		return nil, err
	}
	return &am.DropContentTrialResponse{Rollout: rollout}, nil
}

// decide kiểm quyền, chạy một nút của một lần phát hành trong một giao dịch kèm kiểm toán, rồi báo mọi Agent. Trả tình hình ngay sau
// lần bấm, hoặc lỗi như ContinueContentTrial. Lần bị từ chối có mã cũng có một dòng kiểm toán thất bại.
func (s *contentService) decide(ctx context.Context, actor *am.AdminActor, order contentDecision, note string) (*am.ContentRollout, error) {
	scope, event, err := authorizeAgentActor(ctx, actor)
	if err != nil {
		return nil, err // Không biết ai bấm nên không có gì để ghi kiểm toán.
	}
	event = operationEvent(event, order.action, auditContentObject, "")
	details := contentDecisionDetails{Note: note}
	release, invalid := uuid.Parse(order.release)
	if invalid == nil {
		details.ReleaseID, event.ObjectID = release.String(), release.String() // Chữ sai khuôn do người gọi viết, không đưa vào bản ghi.
	}
	// refuse ghi một dòng kiểm toán thất bại cho một lần từ chối có mã, rồi trả lỗi; lỗi kho thì chỉ trả UNAVAILABLE.
	refuse := func(err error) error {
		reason := rpcerr.Reason(err)
		if reason == "" {
			return s.unavailable(ctx, order.action, err)
		}
		failed := event
		failed.Outcome, failed.ReasonCode = "failure", reason
		if raw, marshalErr := json.Marshal(details); marshalErr == nil {
			failed.Details = raw
		}
		_ = s.audit.Record(ctx, s.db, failed) // Recorder đã ghi log và số đo; quyết định từ chối giữ nguyên.
		return err
	}
	if actor.GetRole() != iam.RoleAdministrator || !scope.all {
		return nil, refuse(adminForbidden())
	}
	if invalid != nil {
		return nil, adminInvalid()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, s.unavailable(ctx, "mở giao dịch cho nút phát hành", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	groups, err := decideTx(ctx, tx, order, release, &details)
	if err != nil {
		_ = tx.Rollback() // Nhả khoá trước khi ghi dòng kiểm toán thất bại bằng giao dịch khác.
		return nil, refuse(err)
	}
	if err := writeAuditDetails(ctx, tx, s.audit, event, details); err != nil {
		return nil, s.unavailable(ctx, "ghi kiểm toán cho nút phát hành", err)
	}
	rollout, err := readContentRollout(ctx, tx, scope)
	if err != nil {
		return nil, s.unavailable(ctx, "đọc tình hình sau lần bấm", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, s.unavailable(ctx, "commit lần bấm ở nút phát hành", err)
	}
	s.notices.groupsChanged(groups) // Mất thông báo thì lượt đối chiếu 60 giây bù.
	return rollout, nil
}

// decideTx khoá tình hình, kiểm revision và lần phát hành, chạy phần riêng của nút rồi tăng revision. Trả mọi nhóm đang dùng,
// hoặc lỗi gRPC có reason khi bị từ chối, lỗi thường khi kho hỏng; có lỗi thì bên gọi phải huỷ tx.
func decideTx(ctx context.Context, tx *sql.Tx, order contentDecision, release uuid.UUID, details *contentDecisionDetails) ([]uuid.UUID, error) {
	state, err := lockContentRollout(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !order.anyRevision && state.revision != order.revision {
		return nil, groupRefused(contract.RolloutChanged, "Tình hình phát hành vừa đổi. Tải lại trang rồi bấm lại.")
	}
	open, err := readOpenReleases(ctx, tx)
	if err != nil {
		return nil, err
	}
	stage := ""
	for _, candidate := range order.stages {
		if found, ok := open[candidate]; ok && found.id == release {
			stage = candidate
			details.Version = found.version.String()
		}
	}
	if stage == "" {
		return nil, releaseEnded()
	}
	if err := order.run(ctx, tx, state, stage, open, details); err != nil {
		return nil, err
	}
	if err := finishContentChange(ctx, tx, state.now); err != nil {
		return nil, err
	}
	return liveGroups(ctx, tx)
}

// releaseEnded báo lần phát hành người bấm đang xem không còn ở trạng thái nhận được nút đó.
func releaseEnded() error {
	return groupRefused(contract.ReleaseEnded, "Bản này không còn ở trạng thái đó. Tải lại trang.")
}

// contentContinueSQL ghi nhận đúng những gì người bấm Cho đi tiếp đã thấy (06.20 mục 26.5). $1 giờ PostgreSQL; $2, $3, $4: số
// lỗi, số tệp và số Máy mất mà trang đang hiện. Trả ok và ba số lúc này; ok = false thì chưa ghi gì. Một câu lệnh nên phần được
// ghi nhận đúng bằng phần đã đếm: lỗi tới sau đó vẫn giữ bản lại.
const contentContinueSQL = `
	WITH x AS MATERIALIZED (` + contentTrialUnreviewedSQL + `
	), y AS MATERIALIZED (
		SELECT agent_id FROM (` + contentTrialMachinesSQL + `) t WHERE t.lost AND NOT t.written_off
	), n AS MATERIALIZED (
		SELECT f.failures, f.files, g.lost,
		       f.failures <= $2::bigint AND g.lost <= $4::bigint
		         AND f.files <= $3::bigint + 10 AS ok -- Máy thử vẫn chạy bản này nên số tệp nhích dần; thêm tới 10 tệp thì không bắt xem lại.
		FROM (SELECT count(*) FILTER (WHERE new_failure) AS failures, COALESCE(sum(new_files), 0) AS files FROM x) f
		CROSS JOIN (SELECT count(*) AS lost FROM y) g
	), loads AS (
		UPDATE content_load l SET quarantined_ok = GREATEST(l.quarantined_ok, x.quarantined),
			acknowledged = l.acknowledged OR (x.new_failure AND l.failed_at = x.failed_at), -- Lỗi mới vừa thay lỗi trong ảnh chụp thì chưa ai thấy.
			written_off_at = CASE WHEN y.agent_id IS NOT NULL THEN $1::timestamptz ELSE l.written_off_at END
		FROM x LEFT JOIN y USING (agent_id) CROSS JOIN n
		WHERE n.ok AND l.agent_id = x.agent_id AND l.release_id = (SELECT release_id FROM content_release WHERE stage = 'trial')
		  AND (x.new_failure OR x.quarantined > l.quarantined_ok OR y.agent_id IS NOT NULL)
	), files AS (
		UPDATE content_trial_file q SET acknowledged = true
		FROM n WHERE n.ok AND NOT q.acknowledged AND q.release_id = (SELECT release_id FROM content_release WHERE stage = 'trial')
	)
	SELECT ok, failures, files, lost FROM n`

// contentResumeTrialSQL là câu chung của Cho đi tiếp và Chạy tiếp một bản đang thử (06.20 mục 26.5). $1 giờ PostgreSQL, $2 dấu
// mới, $3 mảnh nội dung mang dấu đó, $4: true là Cho đi tiếp, false là Chạy tiếp. Đồng hồ thử chạy tiếp từ chỗ đã đứng.
const contentResumeTrialSQL = `
	UPDATE content_release SET mark = $2, content = $3,
		waiting_since = $1, -- Hai hạn 24 giờ của mục 26.4 tính lại từ lần bấm.
		-- Dời mốc đúng bằng quãng đã đứng. GREATEST: mốc dừng lỡ nằm ở tương lai thì quãng đứng là 0, không phải số âm.
		clock_from = CASE WHEN clock_from IS NOT NULL THEN LEAST($1, clock_from + GREATEST($1::timestamptz - LEAST(held_at, paused_at), interval '0')) END,
		held_at = NULL, held_reason = NULL, paused_at = NULL, paused_reason = NULL
	WHERE stage = 'trial'
	  AND CASE WHEN $4 THEN held_at IS NOT NULL -- Chỉ Cho đi tiếp mới gỡ được việc giữ lại, vì chỉ nó hỏi người bấm đã thấy những lỗi nào.
	    ELSE held_at IS NULL AND paused_at IS NOT NULL END`

// resumeTrialTx chạy contentResumeTrialSQL trong giao dịch đang giữ khoá content_rollout. reviewed true là Cho đi tiếp (gỡ việc
// giữ lại), false là Chạy tiếp (chỉ gỡ tạm dừng). Trả RELEASE_ENDED khi không đổi dòng nào, lỗi thường khi kho hỏng.
func resumeTrialTx(ctx context.Context, tx *sql.Tx, now time.Time, mark int64, fragment []byte, reviewed bool) error {
	result, err := tx.ExecContext(ctx, contentResumeTrialSQL, now, mark, fragment, reviewed)
	if err != nil {
		return fmt.Errorf("cho bản đang thử chạy tiếp: %w", err)
	}
	return requireChanged(result, "cho bản đang thử chạy tiếp")
}

// requireChanged trả RELEASE_ENDED khi câu chuyển trạng thái không đổi dòng nào, tức là bản đó không còn ở trạng thái nút áp
// dụng được. doing nói việc đang làm, để bọc lỗi database.
func requireChanged(result sql.Result, doing string) error {
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: %w", doing, err)
	}
	if changed == 0 {
		return releaseEnded()
	}
	return nil
}

// continueTx là phần riêng của Cho đi tiếp. Không đụng số lần chết Máy tự báo: Máy đã chết vì bản này vẫn là chưa ổn tới khi chạy
// yên đủ 8 giờ. Trả lỗi như decideTx.
func (s *contentService) continueTx(ctx context.Context, tx *sql.Tx, state contentRolloutState, trial openRelease, seen contentSeen,
	details *contentDecisionDetails) error {
	var (
		ok                    bool
		failures, files, lost int64
	)
	if err := tx.QueryRowContext(ctx, contentContinueSQL, state.now, int64(seen.failures), int64(seen.files), int64(seen.lost)).
		Scan(&ok, &failures, &files, &lost); err != nil {
		return fmt.Errorf("ghi nhận những gì người bấm đã thấy: %w", err)
	}
	if !ok {
		return groupRefused(contract.RolloutChanged, "Vừa có thêm lỗi. Xem lại rồi bấm.")
	}
	mark, err := nextContentMark(ctx, tx, state.now) // Dấu mới: Máy lỗi vì gói, đĩa hay công cụ quét thử lại.
	if err != nil {
		return err
	}
	fragment, err := contentFragment(details.Version, trial.manifest, mark, 0) // Máy thử tải ngay, không chờ ngẫu nhiên.
	if err != nil {
		return err
	}
	// Chỉ gỡ việc giữ lại: bản chỉ đang tạm dừng thì không đổi dòng nào, và cả giao dịch lùi, kể cả phần vừa ghi nhận ở trên.
	if err := resumeTrialTx(ctx, tx, state.now, mark, fragment, true); err != nil {
		return err
	}
	details.Failures, details.Files, details.Lost = &failures, &files, &lost
	return nil
}

// dropTx là phần riêng của Bỏ bản này: cấp dấu rồi kết thúc bản đang thử kèm lệnh rút. note rỗng thì không ghi. Trả lỗi như
// decideTx.
func dropTx(ctx context.Context, tx *sql.Tx, state contentRolloutState, note string) error {
	mark, err := nextContentMark(ctx, tx, state.now)
	if err != nil {
		return err
	}
	// withdraw_above: rời mọi bản cao hơn bản đang phát hành. Chưa phát hành bản nào thì NULL: rời mọi bản.
	result, err := tx.ExecContext(ctx, `
		UPDATE content_release SET stage = 'ended', ended_at = $1, ended_reason = 'dropped', bad_at = $1, ended_note = $3,
			withdraw_mark = $2, withdraw_above = (SELECT version FROM content_release WHERE stage = 'released'),
			held_at = NULL, held_reason = NULL, paused_at = NULL, paused_reason = NULL
		WHERE stage = 'trial'`, state.now, mark, sql.NullString{String: note, Valid: note != ""})
	if err != nil {
		return fmt.Errorf("bỏ bản đang thử: %w", err)
	}
	return requireChanged(result, "bỏ bản đang thử")
}
