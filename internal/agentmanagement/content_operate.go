package agentmanagement

// Tạm dừng, Chạy tiếp và Quay lại bản trước (06.20 mục 26.5 và 27.2). Đây là ba nút cho lúc một bản đã ra Máy mà bắt nhầm hay
// làm hỏng Máy: Tạm dừng chặn Máy chưa nhận, Quay lại đưa mọi Máy về bản trước, Chạy tiếp mở lại bản đã dừng.

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// PauseContentRelease là nút Tạm dừng ở bản đang thử hoặc đang phát hành (06.20 mục 27.2): từ lúc này mọi lần xin nạp bản đó bị
// từ chối, Máy đã nạp vẫn dùng. Bản đang phát hành bị dừng thì Máy chưa có nó được giao bản trước. Không xét revision, vì lúc
// gấp phải bấm được, và không cấp dấu mới: không bản nào đổi quyết định về phía Máy đã có nó.
//
// Lỗi: PERMISSION_DENIED khi không phải Administrator có phạm vi toàn bộ; INVALID_ARGUMENT khi release_id sai khuôn;
// FAILED_PRECONDITION (RELEASE_ENDED) khi bản đó không còn đang thử hay đang phát hành, hoặc đã tạm dừng; UNAVAILABLE khi kho
// hoặc kiểm toán lỗi. Mọi lỗi đều không đổi gì.
func (s *contentService) PauseContentRelease(ctx context.Context, req *am.PauseContentReleaseRequest) (*am.PauseContentReleaseResponse, error) {
	rollout, err := s.decide(ctx, req.GetActor(), contentDecision{
		action: contract.ContentPauseAction, release: req.GetReleaseId(), anyRevision: true,
		stages: []string{contract.ContentStageTrial, contract.ContentStageReleased},
		run: func(ctx context.Context, tx *sql.Tx, state contentRolloutState, stage string, _ map[string]openRelease, details *contentDecisionDetails) error {
			details.Stage = stage
			// Bản đang bị giữ vẫn tạm dừng được: Cho đi tiếp sau đó gỡ cả hai.
			result, err := tx.ExecContext(ctx,
				`UPDATE content_release SET paused_at = $1, paused_reason = $2 WHERE stage = $3 AND paused_at IS NULL`,
				state.now, contract.ContentPausedManual, stage)
			if err != nil {
				return fmt.Errorf("tạm dừng bản phát hành: %w", err)
			}
			return requireChanged(result, "tạm dừng bản phát hành")
		},
	}, "")
	if err != nil {
		return nil, err
	}
	return &am.PauseContentReleaseResponse{Rollout: rollout}, nil
}

// ResumeContentRelease là nút Chạy tiếp ở một bản đang tạm dừng (06.20 mục 26.5). Bản đang phát hành nhận dấu mới; bản đang thử
// chạy tiếp đồng hồ từ chỗ đã đứng. Không gỡ được việc bị giữ lại.
//
// Hạn 3 ngày của Máy phải đứng lại lúc tạm dừng rồi đếm tiếp (Q47, LLD 9.14 mục 3.5). Mã hiện chưa theo: clate trong
// contentStateJoin còn đếm lại từ effective_from, là lúc bấm nút này. Ticket 26 của Phase 6 thay phép đếm đó.
//
// Lỗi: như PauseContentRelease, thêm ROLLOUT_CHANGED khi trang đã cũ; RELEASE_ENDED khi bản đó không tạm dừng hoặc đang bị giữ.
func (s *contentService) ResumeContentRelease(ctx context.Context, req *am.ResumeContentReleaseRequest) (*am.ResumeContentReleaseResponse, error) {
	rollout, err := s.decide(ctx, req.GetActor(), contentDecision{
		action: contract.ContentResumeAction, release: req.GetReleaseId(), revision: req.GetRevision(),
		stages: []string{contract.ContentStageTrial, contract.ContentStageReleased},
		run:    s.resumeTx,
	}, "")
	if err != nil {
		return nil, err
	}
	return &am.ResumeContentReleaseResponse{Rollout: rollout}, nil
}

// resumeTx là phần riêng của Chạy tiếp. Trả lỗi như decideTx.
func (s *contentService) resumeTx(ctx context.Context, tx *sql.Tx, state contentRolloutState, stage string, open map[string]openRelease,
	details *contentDecisionDetails) error {
	details.Stage = stage
	release := open[stage]
	mark, err := nextContentMark(ctx, tx, state.now) // Dấu mới: Máy lỗi vì gói, đĩa hay công cụ quét thử lại.
	if err != nil {
		return err
	}
	jitter := s.jitter // Ra mọi Máy thì trải đều lượt tải.
	if stage == contract.ContentStageTrial {
		jitter = 0 // Máy thử tải ngay.
	}
	fragment, err := contentFragment(release.version.String(), release.manifest, mark, jitter)
	if err != nil {
		return err
	}
	if stage == contract.ContentStageTrial {
		return resumeTrialTx(ctx, tx, state.now, mark, fragment, false) // false: không gỡ việc giữ lại.
	}
	// Câu (g) của mục 26.5. Cột mark phải đi cùng dấu trong mảnh, nếu không mọi lần xin nạp bị từ chối.
	result, err := tx.ExecContext(ctx, `
		UPDATE content_release SET mark = $2, content = $3, effective_from = $1, paused_at = NULL, paused_reason = NULL
		WHERE stage = 'released' AND paused_at IS NOT NULL`, state.now, mark, fragment)
	if err != nil {
		return fmt.Errorf("chạy tiếp bản đang phát hành: %w", err)
	}
	return requireChanged(result, "chạy tiếp bản đang phát hành")
}

// ReturnToPreviousContent là nút Quay lại bản trước (06.20 mục 27.2). Trong một giao dịch: bản đang phát hành bị đánh dấu lỗi kèm
// lệnh rút "mọi bản cao hơn bản trước", bản trước được phát hành lại bằng một dòng mới, bản đang thử thôi thử (không bị đánh
// dấu). Từ đó không còn bản trước, nên bấm lần nữa thì bị từ chối.
//
// Lỗi: PERMISSION_DENIED, UNAVAILABLE như PauseContentRelease; INVALID_ARGUMENT khi release_id sai khuôn hay lý do không đủ
// 10–500 ký tự; FAILED_PRECONDITION: ROLLOUT_CHANGED, RELEASE_ENDED khi bản đó không còn đang phát hành, NO_PREVIOUS_CONTENT khi
// không có bản trước, CONTENT_UNAVAILABLE khi gói của bản trước không còn đúng nội dung trong kho.
func (s *contentService) ReturnToPreviousContent(ctx context.Context, req *am.ReturnToPreviousContentRequest) (*am.ReturnToPreviousContentResponse, error) {
	reason, ok := contract.CleanContentReason(req.GetReason())
	release := req.GetReleaseId()
	if !ok {
		release = "" // Lý do sai khuôn thì trả cùng mã với release_id sai khuôn, sau khi đã kiểm quyền.
	}
	rollout, err := s.decide(ctx, req.GetActor(), contentDecision{
		action: contract.ContentReturnAction, release: release, revision: req.GetRevision(),
		stages: []string{contract.ContentStageReleased},
		run: func(ctx context.Context, tx *sql.Tx, state contentRolloutState, _ string, open map[string]openRelease, details *contentDecisionDetails) error {
			return returnTx(ctx, tx, req.GetActor(), state, open, reason, details)
		},
	}, reason)
	if err != nil {
		return nil, err
	}
	return &am.ReturnToPreviousContentResponse{Rollout: rollout}, nil
}

// returnTx là phần riêng của Quay lại. actor là người bấm, ghi vào dòng phát hành mới; reason đã kiểm khuôn. Trả lỗi như decideTx.
func returnTx(ctx context.Context, tx *sql.Tx, actor *am.AdminActor, state contentRolloutState, open map[string]openRelease,
	reason string, details *contentDecisionDetails) error {
	previous, ok := open[contract.ContentStagePrevious]
	if !ok {
		return groupRefused(contract.NoPreviousContent, "Không còn bản trước để quay lại.")
	}
	version := previous.version.String()
	// Giữ dòng danh mục trước khi đổi gì: gói mất giữa chừng thì không được đánh dấu lỗi bản đang dùng.
	manifest, err := holdContentPackage(ctx, tx, version)
	if err != nil {
		return err
	}
	if !bytes.Equal(manifest, previous.manifest) {
		return contentUnavailable() // Cùng số phiên bản nhưng nội dung khác: không phải bản trước.
	}
	details.ReturnTo = version
	mark, err := nextContentMark(ctx, tx, state.now)
	if err != nil {
		return err
	}
	// Kết thúc cả ba dòng đang mở, kể cả dòng của bản trước: nó được phát hành lại bằng một dòng mới, và một phiên bản không
	// được có hai dòng chưa kết thúc. Chỉ bản đang phát hành bị đánh dấu lỗi và sinh lệnh rút; bản đang thử chỉ dừng.
	if _, err := tx.ExecContext(ctx, `
		UPDATE content_release SET stage = 'ended', ended_at = $1,
			ended_reason = CASE stage WHEN 'released' THEN 'returned' WHEN 'previous' THEN 'replaced' ELSE 'stopped' END,
			bad_at = CASE WHEN stage = 'released' THEN $1::timestamptz END,
			ended_note = CASE WHEN stage = 'released' THEN $3::text END,
			withdraw_mark = CASE WHEN stage = 'released' THEN $2::bigint END,
			withdraw_above = CASE WHEN stage = 'released' THEN (SELECT version FROM content_release WHERE stage = 'previous') END,
			held_at = NULL, held_reason = NULL, paused_at = NULL, paused_reason = NULL
		WHERE stage <> 'ended'`, state.now, mark, reason); err != nil {
		return fmt.Errorf("rời bản đang phát hành: %w", err)
	}
	fragment, err := contentFragment(version, manifest, mark, 0) // Quay lại là việc gấp: không chờ ngẫu nhiên.
	if err != nil {
		return err
	}
	step := releaseStep{
		tx: tx, now: state.now, version: version, manifest: manifest, mark: mark, fragment: fragment,
		by: actor.GetUserId(), byName: actor.GetUsername(), reason: sql.NullString{String: reason, Valid: true},
	}
	_, err = step.releaseToAll(ctx, contract.ContentOriginReturn)
	return err
}
