package agentmanagement

// Nhóm thử của việc phát hành bộ nhận diện (06.20 mục 26.3, 26.4 và 27.1): nút chọn nhóm thử, và ba câu SQL dùng chung cho
// biết bản đang thử đã đủ điều kiện ra mọi Máy chưa. Lượt quét (content_sweep.go) và các trang đọc đúng các câu này, nên con số
// trên trang không thể khác con số server dùng để quyết.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// auditRolloutObject là loại đối tượng kiểm toán của thiết đặt thử: nó thuộc dòng tình hình, không thuộc lần phát hành nào.
const auditRolloutObject = "content_rollout"

// contentTrialMachinesSQL là "từng Máy thử đã nói được gì tốt chưa" (06.20 mục 26.4). Mỗi dòng là một Máy đã được phép nạp bản
// đang thử và chưa báo lỗi. $1 là giờ PostgreSQL. Không lọc theo vòng đời: gỡ hay cài lại một Máy đã chết lặng không làm bản này
// tốt lên. Đây là định nghĩa duy nhất của "chưa ổn".
const contentTrialMachinesSQL = `
	SELECT x.agent_id, x.unsure, x.unsure AND x.gone AS lost, -- lost: chưa ổn, mà cũng không chờ được tin gì nữa.
	       x.content_at, -- Cho dòng Máy trên trang: "Không báo về từ …".
	       CASE WHEN NOT x.unsure THEN '' -- why: vì sao chưa ổn, cho trang; vướng nhiều điều thì lấy điều đầu tiên. Không tham gia kết luận.
	            WHEN x.content_at IS NULL OR x.content_at < $1::timestamptz - interval '5 minutes' THEN 'silent'
	            WHEN x.content_crashes > 0 THEN 'crashed'
	            WHEN NOT x.running THEN 'not_running'
	            WHEN x.content_at >= x.content_steady_from + interval '10 minutes' AND $1::timestamptz < x.allowed_at + interval '30 minutes' THEN 'just_allowed'
	            ELSE 'reconnected' END AS why,
	       x.gone AND x.written_off_at IS NOT NULL AND NOT (x.running AND x.content_at > x.written_off_at) AS written_off, -- Người đã biết và cho qua. Sau đó nó lại báo đang chạy bản này thì xét lại.
	       NOT x.unsure AND x.present AS healthy -- Không vướng điều nào dưới đây, và là bản cài còn dùng.
	FROM (
		SELECT l.agent_id, l.written_off_at, s.content_at, s.content_crashes, s.content_steady_from,
		       GREATEST(l.asked_at, l.loaded_at) AS allowed_at,
		       s.content_version IS NOT DISTINCT FROM ctr.version AS running,
		       a.lifecycle IN ('active', 'lost') AS present, -- Bản cài còn dùng.
		       a.lifecycle NOT IN ('active', 'lost') OR ctg.group_id IS NULL AS gone, -- Đã gỡ, đã cài lại, hoặc đã rời nhóm thử.
		       COALESCE( -- Thiếu một mốc để so thì coi là chưa ổn: không chắc thì không được tự ra.
		           s.content_at < $1::timestamptz - interval '5 minutes' -- 5 phút nay không có tin nào, tức là hụt ít nhất bốn Status liền,
		           OR s.content_at < s.content_steady_from + interval '10 minutes' -- hoặc chưa báo đều đủ 10 phút: tin tốt cũ tới trước tin báo lỗi,
		           OR $1::timestamptz < GREATEST(l.asked_at, l.loaded_at) + interval '30 minutes' -- hoặc vừa được phép hay vừa nạp,
		           OR s.content_version IS DISTINCT FROM ctr.version -- hoặc được phép nạp mà không chạy bản này, kể cả khi chưa từng báo gì,
		           OR s.content_crashes > 0, true) AS unsure -- hoặc đã chết đột ngột vì nó rồi bật lại, và từ đó chưa chạy yên đủ 8 giờ.
		FROM agent a` + contentTargetJoin + `
		JOIN content_load l ON l.release_id = ctr.release_id AND l.agent_id = a.agent_id AND l.state IN ('loading', 'loaded')
		LEFT JOIN agent_status_report s ON s.agent_id = a.agent_id
	) x`

// contentTrialFactsSQL đếm các Máy thử, bỏ Máy đã mất mà người đã biết và cho qua. $1 là giờ PostgreSQL.
const contentTrialFactsSQL = `
	SELECT count(*) AS total, count(*) FILTER (WHERE unsure) AS unsure, count(*) FILTER (WHERE healthy) AS healthy,
	       count(*) FILTER (WHERE lost) AS lost
	FROM (` + contentTrialMachinesSQL + `) t WHERE NOT (lost AND written_off)`

// contentTrialUnreviewedSQL là định nghĩa duy nhất của "chưa ai cho qua" ở bản đang thử (06.20 mục 26.3), mỗi Máy một dòng. Kết
// luận, con số trên trang và nút Cho đi tiếp đều đọc từ đây. Không lọc theo vòng đời: Máy đã báo lỗi rồi mới bị gỡ thì lỗi đó
// vẫn là chuyện của bản này.
const contentTrialUnreviewedSQL = `
	SELECT agent_id, l.failed_at IS NOT NULL AND NOT l.acknowledged AS new_failure, l.failed_at,
	       -- Tệp cách ly có hai nguồn: sự kiện cách ly, và số Agent tự đếm trong Status. Lấy nguồn lớn hơn chứ không cộng.
	       GREATEST(0, GREATEST(f.n, l.quarantined) - GREATEST(f.ok, l.quarantined_ok)) AS new_files, l.quarantined
	FROM (SELECT agent_id, count(*) AS n, count(*) FILTER (WHERE acknowledged) AS ok FROM content_trial_file
	      WHERE release_id = (SELECT release_id FROM content_release WHERE stage = 'trial') GROUP BY agent_id) f
	FULL JOIN (SELECT agent_id, failed_at, acknowledged, quarantined, quarantined_ok FROM content_load
	      WHERE release_id = (SELECT release_id FROM content_release WHERE stage = 'trial')) l USING (agent_id)`

// contentTrialFreshSQL đếm những gì chưa ai cho qua ở bản đang thử.
const contentTrialFreshSQL = `
	SELECT count(*) FILTER (WHERE new_failure) AS failures, COALESCE(sum(new_files), 0) AS files
	FROM (` + contentTrialUnreviewedSQL + `) n`

// contentTrialReadySQL là điều kiện về Máy để tự ra (Q39): có ít nhất một Máy thử khoẻ, và số Máy chưa ổn dưới 2 hoặc không quá
// 20%. Câu dùng nó đặt tên kết quả của contentTrialFactsSQL là f.
const contentTrialReadySQL = `f.healthy > 0 AND NOT (f.unsure >= 2 AND f.unsure * 5 > f.total)`

// contentTrialCountsSQL đếm Máy của nhóm thử, kể cả khi bản đang thử bị giữ hay tạm dừng: lúc đó server không giao nó cho ai nên
// phép đếm chung (contentReleaseJoin) ra 0, mà trang và hộp Cho đi tiếp vẫn phải biết bao nhiêu Máy đang chạy nó. Kèm số tệp bị
// cách ly trong lúc thử, dừng ở $1. Theo thứ tự: machines, loaded, failed, not_retrying, quarantined_files.
const contentTrialCountsSQL = `
	SELECT count(*), count(*) FILTER (WHERE cs.content_version = ctr.version),
	       count(*) FILTER (WHERE cl.state = 'failed' AND cs.content_version IS DISTINCT FROM ctr.version),
	       count(*) FILTER (WHERE cl.state = 'failed' AND cs.content_version IS DISTINCT FROM ctr.version AND cl.failure IN ('crash', 'no_answer')),
	       (SELECT LEAST($1::bigint, COALESCE(sum(GREATEST(f.n, l.quarantined)), 0))
	        FROM (SELECT agent_id, count(*) AS n FROM content_trial_file
	              WHERE release_id = (SELECT release_id FROM content_release WHERE stage = 'trial') GROUP BY agent_id) f
	        FULL JOIN (SELECT agent_id, quarantined FROM content_load
	              WHERE release_id = (SELECT release_id FROM content_release WHERE stage = 'trial')) l USING (agent_id))
	FROM agent a` + contentTargetJoin + `
	LEFT JOIN agent_status_report cs ON cs.agent_id = a.agent_id
	LEFT JOIN content_load cl ON cl.release_id = ctr.release_id AND cl.agent_id = a.agent_id
	WHERE a.lifecycle IN ('active', 'lost') AND ctg.group_id IS NOT NULL`

// fillContentTrial điền vào item, lần phát hành đang thử, số Máy của nhóm thử, số Máy chưa ổn, những gì chưa ai cho qua, và đang
// chờ gì khi đã đủ giờ thử mà chưa ra (06.20 mục 25.2). db là ảnh chụp hoặc giao dịch đang đọc item. Trả lỗi database.
func fillContentTrial(ctx context.Context, db treeReader, item *am.ContentRelease) error {
	var now sql.NullTime
	if err := db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return fmt.Errorf("đọc giờ để đếm Máy thử: %w", err)
	}
	var waiting string
	if err := db.QueryRowContext(ctx, `
		WITH f AS (`+contentTrialFactsSQL+`), fresh AS (`+contentTrialFreshSQL+`)
		SELECT f.unsure, f.lost, fresh.failures, fresh.files,
		       CASE WHEN r.held_at IS NULL AND r.paused_at IS NULL AND r.clock_from IS NOT NULL
		             AND $1::timestamptz >= r.clock_from + make_interval(hours => r.trial_hours)
		            THEN CASE WHEN k.version IS NULL THEN $3::text WHEN NOT (`+contentTrialReadySQL+`) THEN $4::text ELSE '' END
		            ELSE '' END
		FROM content_release r CROSS JOIN f CROSS JOIN fresh
		LEFT JOIN package_catalog k ON k.kind = 'content' AND k.version = r.version AND k.manifest_sha256 = r.manifest_sha256
		WHERE r.release_id = $2`, now.Time, item.GetReleaseId(), contract.ContentWaitingPackage, contract.ContentWaitingMachines).
		Scan(&item.Silent, &item.UnreviewedLost, &item.UnreviewedFailures, &item.UnreviewedFiles, &waiting); err != nil {
		return fmt.Errorf("đếm Máy thử của bản đang thử: %w", err)
	}
	item.WaitingFor = waiting
	if err := db.QueryRowContext(ctx, contentTrialCountsSQL, contract.MaxTrialQuarantineFiles).
		Scan(&item.Machines, &item.Loaded, &item.Failed, &item.NotRetrying, &item.QuarantinedFiles); err != nil {
		return fmt.Errorf("đếm Máy của nhóm thử: %w", err)
	}
	return nil
}

// contentTrialSetting là thiết đặt thử ở một thời điểm, như audit_events.details ghi (06.20 mục 31).
type contentTrialSetting struct {
	GroupID string `json:"trial_group_id,omitempty"` // Nhóm thử; vắng là không thử.
	Hours   uint32 `json:"trial_hours"`              // Số giờ thử.
}

// contentTrialDetails là audit_events.details của một lần đổi thiết đặt thử.
type contentTrialDetails struct {
	Before *contentTrialSetting `json:"before,omitempty"` // Vắng khi lần bấm bị từ chối.
	After  contentTrialSetting  `json:"after"`            // Thiết đặt người bấm muốn.
}

// SetContentTrial chọn nhóm thử và số giờ thử cho lần phát hành kế tiếp (06.20 mục 27.1). Bản đang thử giữ nguyên nhóm và số giờ
// lúc bấm, nên không Agent nào phải nhận nội dung mới.
//
// Lỗi: PERMISSION_DENIED khi không phải Administrator có phạm vi toàn bộ; INVALID_ARGUMENT khi ID sai khuôn, chọn nhóm gốc hoặc
// giờ ngoài 1–72; NOT_FOUND khi không có nhóm đó; FAILED_PRECONDITION (ROLLOUT_CHANGED) khi trang đã cũ; UNAVAILABLE khi kho
// lỗi.
func (s *contentService) SetContentTrial(ctx context.Context, req *am.SetContentTrialRequest) (*am.SetContentTrialResponse, error) {
	scope, event, err := authorizeAgentActor(ctx, req.GetActor())
	if err != nil {
		return nil, err // Không biết ai bấm nên không có gì để ghi kiểm toán.
	}
	event = operationEvent(event, contract.ContentTrialAction, auditRolloutObject, "")
	details := contentTrialDetails{After: contentTrialSetting{Hours: req.GetHours()}}
	// refuse ghi một dòng kiểm toán thất bại cho một lần từ chối có mã, rồi trả lỗi; lỗi kho thì chỉ trả UNAVAILABLE.
	refuse := func(err error) error {
		reason := rpcerr.Reason(err)
		if reason == "" {
			return s.unavailable(ctx, contract.ContentTrialAction, err)
		}
		failed := event
		failed.Outcome, failed.ReasonCode = "failure", reason
		if raw, marshalErr := json.Marshal(details); marshalErr == nil {
			failed.Details = raw
		}
		_ = s.audit.Record(ctx, s.db, failed) // Recorder đã ghi log và số đo; quyết định từ chối giữ nguyên.
		return err
	}
	if req.GetActor().GetRole() != iam.RoleAdministrator || !scope.all {
		return nil, refuse(adminForbidden())
	}
	var group uuid.NullUUID // NULL là không thử.
	if raw := req.GetGroupId(); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == rootGroupID { // Nhóm gốc là mọi Máy: thử ở đó không che được Máy nào.
			return nil, adminInvalid()
		}
		group, details.After.GroupID = uuid.NullUUID{UUID: id, Valid: true}, id.String()
	}
	if req.GetHours() < contract.MinTrialHours || req.GetHours() > contract.MaxTrialHours {
		return nil, adminInvalid()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, s.unavailable(ctx, "mở giao dịch chọn nhóm thử", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	if err := s.setContentTrialTx(ctx, tx, req.GetRevision(), group, &details); err != nil {
		_ = tx.Rollback() // Nhả khoá trước khi ghi dòng kiểm toán thất bại bằng giao dịch khác.
		return nil, refuse(err)
	}
	if err := writeAuditDetails(ctx, tx, s.audit, event, details); err != nil {
		return nil, s.unavailable(ctx, "ghi kiểm toán chọn nhóm thử", err)
	}
	rollout, err := readContentRollout(ctx, tx, scope)
	if err != nil {
		return nil, s.unavailable(ctx, "đọc tình hình sau khi chọn nhóm thử", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, s.unavailable(ctx, "commit thiết đặt thử", err)
	}
	return &am.SetContentTrialResponse{Rollout: rollout}, nil
}

// setContentTrialTx khoá tình hình, kiểm revision và nhóm, rồi ghi thiết đặt. details.After đã có; hàm này điền details.Before.
// Trả lỗi gRPC có reason khi bị từ chối, lỗi thường khi kho hỏng.
func (s *contentService) setContentTrialTx(ctx context.Context, tx *sql.Tx, revision int64, group uuid.NullUUID, details *contentTrialDetails) error {
	state, err := lockContentRollout(ctx, tx)
	if err != nil {
		return err
	}
	if state.revision != revision {
		return groupRefused(contract.RolloutChanged, "Tình hình phát hành vừa đổi. Tải lại trang rồi bấm lại.")
	}
	if group.Valid {
		// FOR KEY SHARE để việc xoá nhóm (FOR UPDATE) phải chờ: nó sẽ thấy nhóm đang là nhóm thử và từ chối.
		var held uuid.UUID
		err := tx.QueryRowContext(ctx, `SELECT group_id FROM agent_group WHERE group_id = $1 AND deleted_at IS NULL FOR KEY SHARE`, group.UUID).Scan(&held)
		if errors.Is(err, sql.ErrNoRows) {
			return adminNotFound()
		}
		if err != nil {
			return fmt.Errorf("giữ nhóm thử: %w", err)
		}
	}
	before := &contentTrialSetting{Hours: uint32(state.trialHours)} // #nosec G115 -- CHECK của bảng giữ trong 1–72.
	if state.trialGroup.Valid {
		before.GroupID = state.trialGroup.UUID.String()
	}
	details.Before = before
	if _, err := tx.ExecContext(ctx, `UPDATE content_rollout SET trial_group_id = $1, trial_hours = $2`, group, details.After.Hours); err != nil {
		return fmt.Errorf("ghi thiết đặt thử: %w", err)
	}
	return finishContentChange(ctx, tx, state.now) // Trang đang mở phải thấy câu "vào nhóm thử nào" mới trước khi bấm Phát hành.
}
