package agentmanagement

// Cho phép một Agent nạp bộ nhận diện (06.20 mục 26.1, ADR 0023). Agent hỏi ngay trước khi thay bản đang chạy; server ghi lần xin
// rồi mới trả lời, nên Máy chết giữa lúc nạp vẫn để lại dấu vết trong database.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// RequestContentLoad ghi lần xin nạp của đúng phiên Gateway đang giữ, commit, rồi mới trả proceed. Không được phép, hoặc yêu cầu
// sai khuôn, thì proceed là false và không phải lỗi: Agent giữ nguyên bản đang chạy.
//
// Lỗi: như ReportPolicy. Khi lỗi thì không gì được ghi, Gateway không trả lời, và Agent tự hỏi lại.
func (s *contentService) RequestContentLoad(ctx context.Context, req *am.RequestContentLoadRequest) (*am.RequestContentLoadResponse, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, s.unavailable(ctx, "mở giao dịch xin nạp", err)
	}
	defer func() { _ = tx.Rollback() }()
	session, err := lockCurrentSession(ctx, tx, req.GetSession(), req.GetGatewayInstanceId())
	if _, denied := status.FromError(err); err != nil && denied {
		return nil, err
	}
	if err != nil {
		return nil, s.unavailable(ctx, "kiểm phiên xin nạp", err)
	}
	// Sau khi kiểm phiên: lần xin của một phiên đã bị thay không được tính vào số đo.
	if _, err := packagecontract.ParseVersion(req.GetVersion()); err != nil || len(req.GetRunId()) != contract.ContentRunIDBytes {
		s.metrics.refuse(contentRefusedInvalid)
		return &am.RequestContentLoadResponse{}, nil
	}
	proceed, refused, err := permitContentLoad(ctx, tx, session, req)
	if err != nil {
		return nil, s.unavailable(ctx, "ghi lần xin nạp", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, s.unavailable(ctx, "commit lần xin nạp", err)
	}
	if refused != "" {
		s.metrics.refuse(refused) // Sau commit: lần xin không ghi được thì chưa có gì để đếm.
	}
	return &am.RequestContentLoadResponse{Proceed: proceed}, nil
}

// permitContentLoad quyết định và ghi một lần xin nạp. tx đang giữ khoá Agent của session; req đã kiểm khuôn.
//
// Đếm theo run_id, tức là theo quãng chạy, không theo số lần hỏi: mất câu trả lời rồi hỏi lại vẫn là một quãng, còn Máy chết rồi bật
// lại là quãng mới. Quãng thứ tư với cùng quyết định mà chưa quãng nào báo được kết quả thì từ chối, và Máy này có lỗi no_answer.
//
// Trả proceed; refused là lý do từ chối cho số đo, rỗng khi được phép; hoặc lỗi database.
func permitContentLoad(ctx context.Context, tx *sql.Tx, session lockedSession, req *am.RequestContentLoadRequest) (proceed bool, refused string, err error) {
	err = tx.QueryRowContext(ctx, `
		INSERT INTO content_load AS l (release_id, agent_id, state, mark, run_id, attempts, first_asked_at, asked_at, failure, failed_at)
		SELECT cpick.release_id, a.agent_id, CASE WHEN n.tries > 3 THEN 'failed' ELSE 'loading' END, cpick.mark, $4, n.tries, $5, $5,
		       CASE WHEN n.tries > 3 THEN 'no_answer' END, CASE WHEN n.tries > 3 THEN $5::timestamptz END
		FROM agent a`+contentTargetJoin+`
		LEFT JOIN content_load o ON o.release_id = cpick.release_id AND o.agent_id = a.agent_id -- Lần cho phép trước.
		CROSS JOIN LATERAL (SELECT o.state IS NOT DISTINCT FROM 'failed'
			AND (o.failure IN ('crash', 'no_answer') OR (o.failure = 'engine' AND o.mark >= cpick.mark)) AS broken) b -- Gói này đã hỏng trên Máy này. Dấu mới không xoá chuyện đó, trừ khi công cụ quét chỉ từ chối nạp.
		CROSS JOIN LATERAL (SELECT CASE
			WHEN b.broken THEN 3 -- Thử lại đúng một lần: chết lần nữa là thôi.
			WHEN o.mark IS DISTINCT FROM cpick.mark OR o.attempts = 0 THEN 1 -- Lần đầu, quyết định mới, hoặc lần trước đã có kết quả: đếm lại từ đầu.
			WHEN o.run_id = $4 THEN o.attempts -- Cùng một quãng chạy: hỏi lại vì mất câu trả lời, hay vì Máy vừa tắt bình thường.
			ELSE LEAST(o.attempts + 1, 4) END AS tries) n -- Ba quãng chạy liền chết mà không báo được gì thì thôi cho phép.
		WHERE a.agent_id = $1 AND a.lifecycle IN ('active', 'lost') AND cc.version = $2 AND cpick.mark = $3
		  -- Gói đã hỏng thì chỉ Máy không còn đường nào khác mới được thử lại, 24 giờ một lần. Mốc cũ nằm ở tương lai (đồng hồ vừa được chỉnh lùi) thì cho luôn.
		  AND (NOT b.broken OR ($6 AND NOT ($5::timestamptz >= o.asked_at AND $5::timestamptz < o.asked_at + interval '24 hours')))
		ON CONFLICT (release_id, agent_id) DO UPDATE SET
			state = EXCLUDED.state, mark = EXCLUDED.mark, run_id = EXCLUDED.run_id, attempts = EXCLUDED.attempts, asked_at = EXCLUDED.asked_at,
			failure = COALESCE(EXCLUDED.failure, l.failure), -- Lỗi cũ còn đó tới khi có người cho qua.
			-- Chết lặng mà trước đó chưa lỗi, lỗi vì lý do khác, hay đã chạy được rồi: là lỗi mới, dù lỗi cũ đã được cho qua.
			failed_at = CASE WHEN EXCLUDED.failure IS DISTINCT FROM l.failure OR l.ran_since_failure THEN COALESCE(EXCLUDED.failed_at, l.failed_at) ELSE l.failed_at END,
			acknowledged = l.acknowledged AND (EXCLUDED.failure IS NULL OR (EXCLUDED.failure IS NOT DISTINCT FROM l.failure AND NOT l.ran_since_failure)),
			ran_since_failure = l.ran_since_failure AND EXCLUDED.failure IS NULL
		RETURNING state = 'loading'`,
		session.agentID, req.GetVersion(), req.GetMark(), req.GetRunId(), session.now, req.GetNoUsable()).Scan(&proceed)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, contentRefusedNotDue, nil
	case err != nil:
		return false, "", fmt.Errorf("ghi lần xin nạp bộ nhận diện: %w", err)
	case !proceed:
		return false, contentRefusedNoAnswer, nil
	}
	return true, "", nil
}

// markContentUnsupported ghi "Agent chưa hỗ trợ bộ nhận diện" khi Hello không khai mục đó (06.20 mục 25.4). openPolicySections chỉ
// sửa được dòng đang có, mà Agent cũ chưa từng khai thì không có dòng nào, và trang sẽ ghi "Chưa biết" mãi. tx đang giữ khoá Agent.
// Trả lỗi database.
func markContentUnsupported(ctx context.Context, tx *sql.Tx, agentID uuid.UUID) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_policy AS p (agent_id, section, supported, reported_at) VALUES ($1, 'content', false, statement_timestamp())
		ON CONFLICT (agent_id, section) DO UPDATE SET supported = false WHERE p.supported`, agentID); err != nil {
		return fmt.Errorf("ghi Agent chưa hỗ trợ bộ nhận diện: %w", err)
	}
	return nil
}
