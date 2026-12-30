package agentmanagement

// Các RPC đọc của AgentContentService (06.20 mục 25.2 và 31): tình hình phát hành, lịch sử, và Máy của một lần phát hành. Cả ba
// vai trò đọc được mọi con số; tên Máy và tên nhóm thì chỉ trong phạm vi của người xem.

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// contentReleaseColumns là một lần phát hành, theo thứ tự scanContentRelease đọc. Câu dùng nó nối contentReleaseJoin.
//
// Số Máy chưa ổn, những gì chưa ai cho qua và "đang chờ gì" (06.20 mục 26.3, 26.4) chỉ có nghĩa với bản đang thử, nên
// fillContentTrial điền riêng cho dòng đó.
const contentReleaseColumns = `r.release_id, r.version, r.origin, r.stage,
	EXISTS (SELECT 1 FROM package_catalog k WHERE k.kind = 'content' AND k.version = r.version AND k.manifest_sha256 = r.manifest_sha256),
	r.started_at, r.started_by_name, COALESCE(r.reason, ''), r.trial_group_id, COALESCE(g.name, ''), COALESCE(r.trial_hours, 0), r.clock_from,
	CASE WHEN r.stage = 'trial' AND r.held_at IS NULL AND r.paused_at IS NULL THEN r.clock_from + make_interval(hours => r.trial_hours) END,
	COALESCE(r.held_reason, ''), r.held_at, COALESCE(r.paused_reason, ''), r.paused_at, r.released_at,
	COALESCE(r.ended_reason, ''), r.ended_at, r.bad_at IS NOT NULL, COALESCE(r.ended_note, ''),
	COALESCE(n.machines, 0), COALESCE(n.loaded, 0), COALESCE(n.failed, 0), COALESCE(n.not_retrying, 0),
	-- Hạn bị giữ lại, đúng hai mốc 24 giờ của câu kết luận (contentSweepVerdict): chưa Máy nào nạp, hoặc hết giờ thử mà chưa ổn.
	-- Trang không tự tính được vì Cho đi tiếp và lần dịch vụ chạy lại dời mốc. GREATEST bỏ qua NULL.
	CASE WHEN r.stage = 'trial' AND r.held_at IS NULL AND r.paused_at IS NULL THEN
		CASE WHEN r.clock_from IS NULL
		     THEN GREATEST(r.waiting_since + interval '24 hours', (SELECT resumed_at FROM content_rollout) + interval '1 hour')
		     ELSE GREATEST(r.clock_from + make_interval(hours => r.trial_hours), (SELECT resumed_at FROM content_rollout), r.waiting_since)
		          + interval '24 hours' END END`

// contentReleaseJoin nối nhóm thử (kể cả nhóm đã xoá, để lịch sử còn tên) và số Máy của từng lần phát hành r. Số Máy đếm theo
// bản đang được giao lúc này, nên một lần đã kết thúc thì mọi số là 0. Máy đang chạy đúng bản thì không tính là lỗi, dù lần
// nạp trước đó từng lỗi.
const contentReleaseJoin = `
	LEFT JOIN agent_group g ON g.group_id = r.trial_group_id
	LEFT JOIN (
		SELECT cpick.release_id, count(*) AS machines,
		       count(*) FILTER (WHERE cs.content_version = cpick.version) AS loaded,
		       count(*) FILTER (WHERE cl.state = 'failed' AND cs.content_version IS DISTINCT FROM cpick.version) AS failed,
		       count(*) FILTER (WHERE cl.state = 'failed' AND cs.content_version IS DISTINCT FROM cpick.version AND cl.failure IN ('crash', 'no_answer')) AS not_retrying
		FROM agent a` + contentTargetJoin + `
		LEFT JOIN agent_status_report cs ON cs.agent_id = a.agent_id
		LEFT JOIN content_load cl ON cl.release_id = cpick.release_id AND cl.agent_id = a.agent_id
		WHERE a.lifecycle IN ('active', 'lost') AND cpick.release_id IS NOT NULL
		GROUP BY cpick.release_id
	) n ON n.release_id = r.release_id`

// scanContentRelease đọc một dòng contentReleaseColumns. scope quyết định người xem có thấy tên nhóm thử không: ngoài phạm vi thì
// có nhóm mà không có mã lẫn tên. Trả lỗi quét.
func scanContentRelease(rows *sql.Rows, scope adminScope) (*am.ContentRelease, error) {
	item := &am.ContentRelease{}
	var (
		group                                                           uuid.NullUUID
		groupName                                                       string
		started, clockFrom, due, held, paused, released, ended, holdDue sql.NullTime
	)
	if err := rows.Scan(&item.ReleaseId, &item.Version, &item.Origin, &item.Stage, &item.Available,
		&started, &item.StartedByName, &item.Reason, &group, &groupName, &item.TrialHours, &clockFrom, &due,
		&item.HeldReason, &held, &item.PausedReason, &paused, &released,
		&item.EndedReason, &ended, &item.Bad, &item.EndedNote,
		&item.Machines, &item.Loaded, &item.Failed, &item.NotRetrying, &holdDue); err != nil {
		return nil, fmt.Errorf("đọc một lần phát hành bộ nhận diện: %w", err)
	}
	if group.Valid {
		item.TrialGroup = groupRef(scope, group.UUID, groupName)
	}
	item.StartedAt, item.ClockFrom, item.ReleaseDueAt = machineTimestamp(started), machineTimestamp(clockFrom), machineTimestamp(due)
	item.HoldDueAt = machineTimestamp(holdDue)
	item.HeldAt, item.PausedAt, item.ReleasedAt, item.EndedAt = machineTimestamp(held), machineTimestamp(paused), machineTimestamp(released), machineTimestamp(ended)
	return item, nil
}

// GetContentRollout trả tình hình hiện tại: bản đang thử, đang phát hành, bản trước và thiết đặt thử cho lần kế tiếp. Lỗi:
// PERMISSION_DENIED khi không phải một trong ba vai trò, UNAVAILABLE khi không đọc được kho.
func (s *contentService) GetContentRollout(ctx context.Context, req *am.GetContentRolloutRequest) (*am.GetContentRolloutResponse, error) {
	scope, _, err := authorizeCommand(ctx, req.GetActor(), commandReaders) // Ba vai trò, như packages.read.
	if err != nil {
		return nil, err
	}
	var rollout *am.ContentRollout
	err = readSnapshot(ctx, s.db, func(tx *sql.Tx) error {
		rollout, err = readContentRollout(ctx, tx, scope)
		return err
	})
	if err != nil {
		return nil, s.unavailable(ctx, "đọc tình hình phát hành", err)
	}
	return &am.GetContentRolloutResponse{Rollout: rollout}, nil
}

// readContentRollout đọc tình hình trong ảnh chụp hoặc giao dịch db, cho người xem có phạm vi scope. Phiên bản mới nhất và mốc
// nhập nó do lượt quét tính (mục 30), nên có thể chậm một lượt. Trả lỗi database.
func readContentRollout(ctx context.Context, db treeReader, scope adminScope) (*am.ContentRollout, error) {
	out := &am.ContentRollout{}
	var group uuid.NullUUID
	var groupName string
	var imported sql.NullTime
	if err := db.QueryRowContext(ctx, `
		WITH RECURSIVE sub AS ( -- Nhóm thử đã chọn cho lần kế tiếp và mọi nhóm con đang dùng.
			SELECT cg.group_id FROM content_rollout o JOIN agent_group cg ON cg.group_id = o.trial_group_id WHERE cg.deleted_at IS NULL
			UNION ALL
			SELECT cg.group_id FROM agent_group cg JOIN sub ON cg.parent_id = sub.group_id WHERE cg.deleted_at IS NULL
		)
		SELECT o.revision, o.trial_group_id, COALESCE(g.name, ''), o.trial_hours,
		       (SELECT count(*) FROM agent a JOIN sub USING (group_id) WHERE a.lifecycle IN ('active', 'lost')),
		       COALESCE(o.newest_version, ''), o.newest_imported_at,
		       COALESCE(statement_timestamp() > o.newest_imported_at + interval '7 days', false)
		FROM content_rollout o LEFT JOIN agent_group g ON g.group_id = o.trial_group_id`).
		Scan(&out.Revision, &group, &groupName, &out.TrialHours, &out.TrialGroupMachines,
			&out.NewestVersion, &imported, &out.ImportOverdue); err != nil {
		return nil, fmt.Errorf("đọc dòng tình hình: %w", err)
	}
	out.NewestImportedAt = machineTimestamp(imported)
	if group.Valid {
		out.TrialGroup = groupRef(scope, group.UUID, groupName)
	}
	rows, err := db.QueryContext(ctx, `
		SELECT `+contentReleaseColumns+` FROM content_release r`+contentReleaseJoin+` WHERE r.stage <> 'ended'`)
	if err != nil {
		return nil, fmt.Errorf("đọc các bản đang mở: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		item, err := scanContentRelease(rows, scope)
		if err != nil {
			return nil, err
		}
		switch item.GetStage() {
		case contract.ContentStageTrial:
			out.Trial = item
		case contract.ContentStageReleased:
			out.Released = item
		case contract.ContentStagePrevious:
			out.Previous = item
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt các bản đang mở: %w", err)
	}
	if err := rows.Close(); err != nil { // Trả kết nối của giao dịch trước khi đọc tiếp.
		return nil, fmt.Errorf("đóng danh sách bản đang mở: %w", err)
	}
	if out.Trial != nil {
		if err := fillContentTrial(ctx, db, out.Trial); err != nil {
			return nil, err
		}
	}
	if out.Released.GetPausedAt() != nil {
		if err := fillContentPaused(ctx, db, out.Released); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// contentPausedCountsSQL đếm Máy của bản đang phát hành khi nó bị tạm dừng: server không giao nó cho ai nên phép đếm chung
// (contentReleaseJoin) ra 0, mà trang vẫn phải nói bao nhiêu Máy đã nhận và bao nhiêu Máy chưa. Đếm mọi Máy sẽ được giao bản
// này nếu nó không bị tạm dừng, tức là mọi Máy trừ Máy đang được giao bản thử. Theo thứ tự: machines, loaded, failed,
// not_retrying.
const contentPausedCountsSQL = `
	SELECT count(*), count(*) FILTER (WHERE cs.content_version = cre.version),
	       count(*) FILTER (WHERE cl.state = 'failed' AND cs.content_version IS DISTINCT FROM cre.version),
	       count(*) FILTER (WHERE cl.state = 'failed' AND cs.content_version IS DISTINCT FROM cre.version AND cl.failure IN ('crash', 'no_answer'))
	FROM agent a` + contentTargetJoin + `
	LEFT JOIN agent_status_report cs ON cs.agent_id = a.agent_id
	LEFT JOIN content_load cl ON cl.release_id = cre.release_id AND cl.agent_id = a.agent_id
	WHERE a.lifecycle IN ('active', 'lost')
	  AND NOT COALESCE(ctg.group_id IS NOT NULL AND ctr.held_at IS NULL AND ctr.paused_at IS NULL, false)`

// fillContentPaused điền số Máy của item, bản đang phát hành đang bị tạm dừng. db là ảnh chụp hoặc giao dịch đang đọc item. Trả
// lỗi database.
func fillContentPaused(ctx context.Context, db treeReader, item *am.ContentRelease) error {
	if err := db.QueryRowContext(ctx, contentPausedCountsSQL).Scan(&item.Machines, &item.Loaded, &item.Failed, &item.NotRetrying); err != nil {
		return fmt.Errorf("đếm Máy của bản đang tạm dừng: %w", err)
	}
	return nil
}

// ListContentReleases trả một trang các lần phát hành, mới bấm nhất trước. Lỗi: PERMISSION_DENIED khi không phải một trong ba vai
// trò, INVALID_ARGUMENT khi limit hay cursor sai, UNAVAILABLE khi không đọc được kho.
func (s *contentService) ListContentReleases(ctx context.Context, req *am.ListContentReleasesRequest) (*am.ListContentReleasesResponse, error) {
	scope, _, err := authorizeCommand(ctx, req.GetActor(), commandReaders)
	if err != nil {
		return nil, err
	}
	limit, after, err := adminPage(req.GetLimit(), req.GetCursor(), "")
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+contentReleaseColumns+` FROM content_release r`+contentReleaseJoin+`
		WHERE $1::timestamptz IS NULL OR (r.started_at, r.release_id) < ($1, $2)
		ORDER BY r.started_at DESC, r.release_id DESC LIMIT $3`, after.pageStart(), after.ID, limit+1)
	if err != nil {
		return nil, s.unavailable(ctx, "đọc lịch sử phát hành", err)
	}
	defer func() { _ = rows.Close() }()
	out := &am.ListContentReleasesResponse{}
	for rows.Next() {
		item, err := scanContentRelease(rows, scope)
		if err != nil {
			return nil, s.unavailable(ctx, "đọc lịch sử phát hành", err)
		}
		if len(out.Items) == limit { // Dòng thừa chỉ để biết còn trang sau.
			last := out.Items[limit-1]
			out.NextCursor = nextAdminCursor(last.GetStartedAt().AsTime(), last.GetReleaseId(), "")
			break
		}
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, s.unavailable(ctx, "duyệt lịch sử phát hành", err)
	}
	if err := rows.Close(); err != nil { // Trả kết nối về pool trước khi đọc tiếp.
		return nil, s.unavailable(ctx, "đóng lịch sử phát hành", err)
	}
	for _, item := range out.Items {
		if item.GetStage() == contract.ContentStageTrial { // Nhiều nhất một dòng.
			if err := fillContentTrial(ctx, s.db, item); err != nil {
				return nil, s.unavailable(ctx, "đếm Máy thử trong lịch sử", err)
			}
		}
		if item.GetStage() == contract.ContentStageReleased && item.GetPausedAt() != nil { // Cũng nhiều nhất một.
			if err := fillContentPaused(ctx, s.db, item); err != nil {
				return nil, s.unavailable(ctx, "đếm Máy của bản đang tạm dừng trong lịch sử", err)
			}
		}
	}
	return out, nil
}

// ListContentLoads trả một trang Máy đã được phép nạp một lần phát hành, hoặc có tệp bị cách ly trong lúc thử nó, theo tên Máy,
// chỉ Máy trong phạm vi người xem; Máy ngoài phạm vi chỉ có số. Máy đã gỡ, cài lại hay rời nhóm thử vẫn có mặt, đánh dấu gone:
// lỗi của nó vẫn là chuyện của lần phát hành này.
//
// Lỗi: PERMISSION_DENIED khi không phải một trong ba vai trò; INVALID_ARGUMENT khi ID, bộ lọc, limit hay cursor sai; NOT_FOUND
// khi không có lần phát hành đó; UNAVAILABLE khi không đọc được kho.
func (s *contentService) ListContentLoads(ctx context.Context, req *am.ListContentLoadsRequest) (*am.ListContentLoadsResponse, error) {
	scope, _, err := authorizeCommand(ctx, req.GetActor(), commandReaders)
	if err != nil {
		return nil, err
	}
	release, err := parseMachineID(req.GetReleaseId()) // Cùng dạng UUID với mọi ID nhận từ API.
	if err != nil {
		return nil, err
	}
	limit := req.GetLimit()
	if limit == 0 {
		limit = contract.DefaultAdminLimit
	}
	if limit < 1 || limit > contract.MaxAdminLimit || req.GetState() != "" && !slices.Contains(contract.ContentLoadStates, req.GetState()) {
		return nil, adminInvalid()
	}
	after, err := contentLoadCursor(req.GetCursor())
	if err != nil {
		return nil, err
	}
	var out *am.ListContentLoadsResponse
	err = readSnapshot(ctx, s.db, func(tx *sql.Tx) error {
		out, err = readContentLoads(ctx, tx, scope, release, req.GetState(), after, int(limit))
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, adminNotFound()
	}
	if err != nil {
		return nil, s.unavailable(ctx, "đọc Máy của một lần phát hành", err)
	}
	return out, nil
}

// contentLoadCursor đọc mốc phân trang của ListContentLoads: agent_id của Máy cuối trang trước. Tên Máy không nằm trong mốc,
// server tra lại nó, nên Máy vừa đổi tên chỉ làm trang sau lệch một chút chứ không hỏng. Trả INVALID_REQUEST khi sai dạng.
func contentLoadCursor(cursor string) (uuid.NullUUID, error) {
	if cursor == "" {
		return uuid.NullUUID{}, nil
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(cursor)
	if err != nil || len(raw) != len(uuid.Nil) {
		return uuid.NullUUID{}, adminInvalid()
	}
	return uuid.NullUUID{UUID: uuid.UUID(raw), Valid: true}, nil
}

// readContentLoads đọc một trang và số Máy ngoài phạm vi trong ảnh chụp tx.
//
// Tham số:
//   - release: lần phát hành cần xem.
//   - state:   một trong contract.ContentLoadStates; rỗng là tất cả.
//   - after:   Máy cuối trang trước; NULL là trang đầu.
//   - limit:   số Máy tối đa của trang.
//
// Trả sql.ErrNoRows khi không có lần phát hành đó; lỗi khác là lỗi database.
func readContentLoads(ctx context.Context, tx *sql.Tx, scope adminScope, release uuid.UUID, state string, after uuid.NullUUID, limit int) (*am.ListContentLoadsResponse, error) {
	var known bool
	if err := tx.QueryRowContext(ctx, `SELECT true FROM content_release WHERE release_id = $1`, release).Scan(&known); err != nil {
		return nil, fmt.Errorf("tìm lần phát hành: %w", err)
	}
	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, fmt.Errorf("đọc giờ để xét Máy thử: %w", err)
	}
	out := &am.ListContentLoadsResponse{}
	if err := tx.QueryRowContext(ctx, contentLoadsCTE+`
		SELECT count(*) FROM m WHERE NOT ($4 OR m.group_id = ANY($5::uuid[]))`,
		now, release, state, scope.all, scope.groups).Scan(&out.OutsideScope); err != nil {
		return nil, fmt.Errorf("đếm Máy ngoài phạm vi: %w", err)
	}
	rows, err := tx.QueryContext(ctx, contentLoadsCTE+`
		SELECT m.agent_id, m.machine_id, m.hostname, m.group_id, g.name, m.state, m.failure, m.detail, m.changed_at, m.files, m.gone,
		       m.crashes, m.why, m.reported_at
		FROM m JOIN agent_group g ON g.group_id = m.group_id
		WHERE ($4 OR m.group_id = ANY($5::uuid[]))
		  AND ($6::uuid IS NULL OR (m.sort_name, m.agent_id) >
		       ((SELECT lower(btrim(hostname)) COLLATE "C" FROM agent WHERE agent_id = $6), $6))
		ORDER BY m.sort_name, m.agent_id
		LIMIT $7`, now, release, state, scope.all, scope.groups, after, limit+1)
	if err != nil {
		return nil, fmt.Errorf("đọc Máy của lần phát hành: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var last uuid.UUID // Bản cài của dòng vừa đưa vào trang.
	for rows.Next() {
		item := &am.ContentLoad{}
		var agent, group uuid.UUID
		var groupName string
		var changed, reported sql.NullTime
		if err := rows.Scan(&agent, &item.MachineId, &item.Hostname, &group, &groupName, &item.State, &item.Failure, &item.Detail,
			&changed, &item.QuarantinedFiles, &item.Gone, &item.Crashes, &item.UnsureReason, &reported); err != nil {
			return nil, fmt.Errorf("đọc một Máy của lần phát hành: %w", err)
		}
		if len(out.Items) == limit { // Dòng thừa chỉ để biết còn trang sau.
			out.NextCursor = base64.RawURLEncoding.EncodeToString(last[:])
			break
		}
		if item.GetState() != contract.ContentLoadFailed { // Lỗi của lần thử trước không nói gì về lần đang nạp hay bản đang chạy.
			item.Failure, item.Detail = "", ""
		}
		item.Group = groupRef(scope, group, groupName)
		item.ChangedAt, item.ReportedAt = machineTimestamp(changed), machineTimestamp(reported)
		last = agent
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt Máy của lần phát hành: %w", err)
	}
	return out, nil
}

// contentLoadsCTE là các Máy của một lần phát hành qua bộ lọc: bảng m, mỗi Máy một dòng. $1 giờ PostgreSQL (câu từng Máy thử dùng
// nó), $2 lần phát hành, $3 bộ lọc trong contract.ContentLoadStates hoặc rỗng. Câu chưa ổn chỉ áp cho bản đang thử; lần phát
// hành khác thì t rỗng, nên hai bộ lọc silent và lost không có dòng nào.
const contentLoadsCTE = `
	WITH m AS (
		SELECT a.agent_id, a.machine_id, a.hostname, a.group_id, lower(btrim(a.hostname)) COLLATE "C" AS sort_name,
		       CASE WHEN t.unsure THEN 'silent' ELSE COALESCE(l.state, '') END AS state, -- Rỗng: chỉ có tệp bị cách ly.
		       COALESCE(l.failure, '') AS failure, COALESCE(l.detail, '') AS detail,
		       CASE l.state WHEN 'loaded' THEN l.loaded_at WHEN 'failed' THEN l.failed_at ELSE l.asked_at END AS changed_at,
		       GREATEST(COALESCE(f.n, 0), COALESCE(l.quarantined, 0)) AS files,
		       a.lifecycle NOT IN ('active', 'lost') OR (r.stage = 'trial' AND ctg.group_id IS NULL) AS gone,
		       CASE WHEN cs.content_version = r.version THEN COALESCE(cs.content_crashes, 0) ELSE 0 END AS crashes,
		       CASE WHEN t.unsure THEN t.why ELSE '' END AS why,
		       CASE WHEN t.unsure THEN t.content_at END AS reported_at
		FROM (SELECT * FROM content_load WHERE release_id = $2) l
		FULL JOIN (SELECT agent_id, count(*) AS n FROM content_trial_file WHERE release_id = $2 GROUP BY agent_id) f USING (agent_id)
		JOIN content_release r ON r.release_id = $2
		JOIN agent a ON a.agent_id = COALESCE(l.agent_id, f.agent_id)` + contentTargetJoin + `
		LEFT JOIN agent_status_report cs ON cs.agent_id = a.agent_id
		LEFT JOIN (` + contentTrialMachinesSQL + `) t
			ON t.agent_id = a.agent_id AND r.stage = 'trial' AND NOT (t.lost AND t.written_off) -- Đã có người cho qua thì thôi chưa ổn.
		WHERE $3 = ''
		   OR l.state = $3
		   OR ($3 = 'silent' AND t.unsure)
		   OR ($3 = 'lost' AND t.lost)
		   OR ($3 = 'quarantined' AND GREATEST(COALESCE(f.n, 0), COALESCE(l.quarantined, 0)) > 0)
	)`
