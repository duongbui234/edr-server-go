package agentmanagement

// Phần bộ nhận diện trong Status của Agent (06.20 mục 26.2). Chạy trong giao dịch của applyStatus, đang giữ khoá dòng agent, và chỉ
// khi Status đó mới hơn Status đã áp. Mọi trường là lời tự khai của Agent, nên làm sạch trước khi tới câu SQL: một giá trị lạ làm
// câu lệnh lỗi thì bên đọc agent.status bỏ cả Status, hoặc tệ hơn là đứng lại và chặn mọi Máy phía sau.

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// contentMarkAhead là phần một dấu được phép vượt giờ server: đồng hồ PostgreSQL có thể vừa được chỉnh lùi.
const contentMarkAhead = 48 * time.Hour

// contentReport là một ContentStatus đã làm sạch, ghi thẳng được vào database. Giá trị rỗng là Status không có phần này, và mọi
// cột content_* về NULL.
type contentReport struct {
	version     sql.NullString // Bản đang chạy; "" là chưa có bản nào, NULL là Agent không báo hoặc báo sai khuôn.
	acted, seen sql.NullInt64  // Dấu của bản đang chạy, và dấu lớn nhất Máy từng thấy; NULL khi vô lý.
	quarantined sql.NullInt64  // Số tệp đã cách ly từ lúc nạp bản đang chạy; câu SQL cắt ở 100.000.
	crashes     sql.NullInt64  // Số lần chết của bản đang chạy; câu SQL cắt ở 100.

	failedVersion string         // Bản không dùng được gần nhất; rỗng khi không có.
	failedMark    int64          // Dấu của quyết định lúc đó.
	failure       string         // Một trong contract.ContentFailure*; chỉ có khi failedVersion có.
	detail        sql.NullString // Lời của Agent, là văn bản thường.
}

// cleanContentStatus làm sạch phần content của một Status.
//
// Tham số:
//   - content:  phần nguyên văn từ Agent; nil khi Agent bản cũ hoặc chưa hỗ trợ.
//   - received: giờ server nhận Status.
//   - lastMark: dấu lớn nhất server từng cấp.
//
// Trả phần ghi được, và lý do của từng chỗ bất thường để đếm sau commit.
func cleanContentStatus(content *uplink.ContentStatus, received time.Time, lastMark int64) (out contentReport, ignored []string) {
	if content == nil {
		return contentReport{}, nil
	}
	// Dấu là giờ tính bằng mili giây. Lớn hơn cả giờ server cộng hai ngày lẫn dấu lớn nhất đã cấp là Agent hỏng; nhận nó thì dấu kế
	// tiếp bị đẩy xa vào tương lai. So cả với lastMark, vì dấu cấp lúc đồng hồ chạy nhanh là dấu thật của server.
	limit := max(received.Add(contentMarkAhead).UnixMilli(), lastMark)
	mark := func(value int64) sql.NullInt64 {
		if value > limit {
			ignored = append(ignored, contentIgnoredFuture)
			return sql.NullInt64{}
		}
		return sql.NullInt64{Int64: value, Valid: true}
	}
	if version := content.GetLoadedVersion(); version == "" || validContentVersion(version) {
		out.version = sql.NullString{String: version, Valid: true}
		out.acted = mark(content.GetActedMark())
		out.quarantined = sql.NullInt64{Int64: int64(content.GetQuarantined()), Valid: true}
		out.crashes = sql.NullInt64{Int64: int64(content.GetCrashes()), Valid: true}
	} else {
		ignored = append(ignored, contentIgnoredVersion)
	}
	out.seen = mark(content.GetSeenMark())
	if out.seen.Valid && out.seen.Int64 > lastMark {
		ignored = append(ignored, contentIgnoredNewer)
	}
	if version := content.GetFailedVersion(); version != "" {
		if !validContentVersion(version) {
			return out, append(ignored, contentIgnoredVersion)
		}
		out.failedVersion, out.failedMark, out.detail = version, content.GetFailedMark(), cleanDetail(content.GetDetail())
		var known bool
		if out.failure, known = contentFailure(content.GetFailure()); !known {
			ignored = append(ignored, contentIgnoredFailure)
		}
	}
	return out, ignored
}

// validContentVersion cho biết version là ba số, như CHECK của các cột nhận nó.
func validContentVersion(version string) bool {
	_, err := packagecontract.ParseVersion(version)
	return err == nil
}

// contentFailure đổi lý do Agent báo thành mã lưu ở cột failure. Lý do rỗng hay của một Agent mới hơn thành other, và known là false.
func contentFailure(failure uplink.ContentFailure) (code string, known bool) {
	switch failure {
	case uplink.ContentFailure_CONTENT_FAILURE_PACKAGE_INVALID:
		return contract.ContentFailurePackageInvalid, true
	case uplink.ContentFailure_CONTENT_FAILURE_STORAGE:
		return contract.ContentFailureStorage, true
	case uplink.ContentFailure_CONTENT_FAILURE_ENGINE:
		return contract.ContentFailureEngine, true
	case uplink.ContentFailure_CONTENT_FAILURE_CRASH:
		return contract.ContentFailureCrash, true
	default:
		return contract.ContentFailureOther, false
	}
}

// applyContentStatus ghi phần bộ nhận diện của một Status vừa được áp, và cập nhật lần phát hành mà Máy đang chạy hoặc vừa hỏng.
//
// Tham số:
//   - tx:       giao dịch của applyStatus, đang giữ khoá dòng agent và đã ghi agent_status_report.
//   - agentID:  bản cài gửi Status.
//   - content:  StatusV1.content; nil khi Agent không báo, khi đó mọi cột của phần này về NULL.
//   - received: giờ server nhận Status, không phải giờ xử lý: tin cũ đọc bù không làm Máy trông như vừa báo.
//
// Trả lý do của từng chỗ bất thường để đếm sau commit, hoặc lỗi database.
func applyContentStatus(ctx context.Context, tx *sql.Tx, agentID string, content *uplink.ContentStatus, received time.Time) ([]string, error) {
	var lastMark int64
	if content != nil { // Agent cũ gửi Status mỗi phút: không bắt nó trả thêm một câu đọc.
		if err := tx.QueryRowContext(ctx, `SELECT last_mark FROM content_rollout`).Scan(&lastMark); err != nil {
			return nil, fmt.Errorf("đọc dấu lớn nhất đã cấp: %w", err)
		}
	}
	report, ignored := cleanContentStatus(content, received, lastMark)
	var quarantined int64 // Số tệp cách ly thêm từ Status trước.
	if err := tx.QueryRowContext(ctx, `
		WITH cu AS MATERIALIZED ( -- Trạng thái ngay trước câu này.
			SELECT content_version, content_quarantined, content_at, content_steady_from,
			       (CASE WHEN $4::bigint > 100000 THEN 100000 ELSE $4::bigint END)::int AS quarantined -- Agent gửi uint32, cột là integer: số lớn hơn thì ghi 100.000.
			FROM agent_status_report WHERE agent_id = $1
		)
		UPDATE agent_status_report s SET content_version = $2, content_mark = $3, content_seen = $6, content_quarantined = cu.quarantined,
			content_crashes = (CASE WHEN $7::bigint > 100 THEN 100 ELSE $7::bigint END)::int, -- Chỉ cần biết có lớn hơn 0 không.
			content_at = CASE WHEN $2::text IS NOT NULL THEN $5::timestamptz END,
			content_steady_from = CASE
				WHEN $2::text IS NULL THEN NULL
				WHEN cu.content_version = $2 AND $5::timestamptz - cu.content_at BETWEEN interval '0' AND interval '5 minutes' THEN cu.content_steady_from -- Vẫn cùng bản, không hụt tin: quãng báo đều kéo dài thêm.
				ELSE $5 END -- Đổi bản, vừa mất mạng, hay đồng hồ vừa lùi: tính lại từ đầu.
		FROM cu WHERE s.agent_id = $1
		RETURNING COALESCE(CASE
			WHEN cu.content_version = $2 AND cu.quarantined >= cu.content_quarantined THEN cu.quarantined - cu.content_quarantined
			ELSE cu.quarantined END, 0) -- Số nhỏ đi hoặc bản khác: Agent đã đếm lại từ 0, nên cả số này là mới.`,
		agentID, report.version, report.acted, report.quarantined, received, report.seen, report.crashes).Scan(&quarantined); err != nil {
		return nil, fmt.Errorf("ghi bộ nhận diện đang chạy: %w", err)
	}
	if report.version.String != "" {
		if err := recordContentLoaded(ctx, tx, agentID, report.version.String, received, quarantined); err != nil {
			return nil, err
		}
	}
	if report.failedVersion != "" {
		if err := recordContentFailure(ctx, tx, agentID, report, received); err != nil {
			return nil, err
		}
	}
	return ignored, nil
}

// recordContentLoaded ghi "Máy đang chạy bản version" vào lần phát hành chưa kết thúc của bản đó, nếu có. quarantined là số tệp cách
// ly thêm từ Status trước. Máy ngoài nhóm thử mà có sẵn bản đang thử thì không ghi, để nó không làm đồng hồ thử chạy. Trả lỗi
// database.
func recordContentLoaded(ctx context.Context, tx *sql.Tx, agentID, version string, received time.Time, quarantined int64) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO content_load AS l (release_id, agent_id, state, mark, first_asked_at, asked_at, loaded_at, ran_since_failure, quarantined)
		SELECT r.release_id, a.agent_id, 'loaded', r.mark, $3, $3, $3, true, $4
		FROM agent a`+contentTargetJoin+`
		JOIN content_release r ON r.stage <> 'ended' AND r.version = $2
		WHERE a.agent_id = $1
		  AND (r.stage <> 'trial' OR ctg.group_id IS NOT NULL
		       OR EXISTS (SELECT 1 FROM content_load x WHERE x.release_id = r.release_id AND x.agent_id = a.agent_id)) -- Máy đã được phép thì luôn tính, kể cả khi vừa rời nhóm.
		ON CONFLICT (release_id, agent_id) DO UPDATE SET
			state = 'loaded', loaded_at = COALESCE(l.loaded_at, EXCLUDED.loaded_at),
			attempts = 0, -- Đã có kết quả nên lần chạy này không phải chết lặng. Chết sau đó thì Agent tự đếm.
			ran_since_failure = true, -- Từ đây, hỏng lần nữa là một lỗi mới.
			quarantined = LEAST(l.quarantined + EXCLUDED.quarantined, 100000) -- Cộng dồn, nên Agent đếm lại từ 0 thì số cũ không mất.
		WHERE l.state <> 'loaded' OR NOT l.ran_since_failure OR l.attempts > 0 OR EXCLUDED.quarantined > 0 -- Không đổi gì thì không ghi.`,
		agentID, version, received, quarantined); err != nil {
		return fmt.Errorf("ghi Máy đã nạp bộ nhận diện: %w", err)
	}
	return nil
}

// recordContentFailure ghi lỗi Máy báo vào lần phát hành chưa kết thúc của bản đó. Nhận mọi lỗi của lần phát hành này, kể cả lỗi mang
// dấu trước lần bấm Chạy tiếp gần nhất: Máy lỗi lúc mất mạng chỉ báo được khi nối lại. Lỗi của lần phát hành khác thì bỏ qua, dù Máy
// vẫn báo lại mỗi phút. Chưa có dòng thì thêm: tải hỏng hay sai chữ ký xảy ra trước khi xin phép nạp. Trả lỗi database.
func recordContentFailure(ctx context.Context, tx *sql.Tx, agentID string, report contentReport, received time.Time) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO content_load AS l (release_id, agent_id, state, mark, first_asked_at, asked_at, failed_at, failure, detail)
		SELECT r.release_id, a.agent_id, 'failed', LEAST($3, r.mark), $6, $6, $6, $4, $5 -- Dấu lớn hơn dấu đang có là của một quyết định mà database đã quên.
		FROM agent a`+contentTargetJoin+`
		JOIN content_release r ON r.stage <> 'ended' AND r.version = $2 AND $3 >= r.first_mark
		WHERE a.agent_id = $1
		  AND (r.stage <> 'trial' OR ctg.group_id IS NOT NULL
		       OR EXISTS (SELECT 1 FROM content_load x WHERE x.release_id = r.release_id AND x.agent_id = a.agent_id))
		ON CONFLICT (release_id, agent_id) DO UPDATE SET
			-- l.mark lớn hơn nghĩa là Máy đã xin nạp lại theo quyết định mới: giữ lần thử đó, chỉ ghi thêm rằng nó từng lỗi.
			state = CASE WHEN l.mark > EXCLUDED.mark THEN l.state ELSE 'failed' END,
			mark = GREATEST(l.mark, EXCLUDED.mark),
			attempts = CASE WHEN l.mark > EXCLUDED.mark THEN l.attempts ELSE 0 END, -- Máy còn nói được thì không phải trường hợp chết lặng.
			failure = EXCLUDED.failure, detail = EXCLUDED.detail,
			-- Lỗi mới: trước đó chưa lỗi, hoặc lỗi vì lý do khác, hoặc đã báo chạy được bản này sau lần lỗi trước. Lỗi mới thì chưa ai cho qua.
			acknowledged = l.acknowledged AND NOT l.ran_since_failure AND l.failure IS NOT DISTINCT FROM EXCLUDED.failure,
			failed_at = CASE WHEN l.ran_since_failure OR l.failure IS DISTINCT FROM EXCLUDED.failure THEN EXCLUDED.failed_at ELSE l.failed_at END,
			ran_since_failure = false
		WHERE l.failure IS DISTINCT FROM EXCLUDED.failure OR l.mark < EXCLUDED.mark OR (l.mark = EXCLUDED.mark AND l.state <> 'failed') -- Đã ghi rồi thì thôi.`,
		agentID, report.failedVersion, report.failedMark, report.failure, report.detail, received); err != nil {
		return fmt.Errorf("ghi lỗi nạp bộ nhận diện: %w", err)
	}
	return nil
}
