package agentmanagement

// Tiến độ nâng cấp do Agent báo (06.21 mục 7). Agent hỏi server trước lần tải đầu tiên và trước khi cài; server ghi
// trạng thái rồi mới trả lời được phép. Báo cáo đến bằng hai đường: UpgradeReport trong phiên (ReportUpgrade) và việc
// gần nhất Agent còn nhớ trong Hello (openUpgrades). Cả hai đi qua recordUpgrade, nên không lệch luật.
//
// Mọi câu ghi agent_upgrade ở đây chạy khi giao dịch đang giữ khoá dòng agent.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Hai trạng thái chỉ có trong cột state của agent_upgrade (06.21 mục 5.1); các trạng thái còn lại trùng chữ với trạng
// thái hiện trên trang ở agentmanagementcontract.
const (
	upgradeStoredUpgraded = "upgraded" // Agent đã mở phiên với đúng phiên bản này.
	upgradeStoredHeld     = "held"     // Agent không chịu hạ vì không có dấu xác nhận dùng được.
)

// upgradeReport là một UpgradeStatus đã làm sạch, ghi thẳng được vào agent_upgrade.
type upgradeReport struct {
	version string              // Ba số, đã kiểm khuôn.
	state   uplink.UpgradeState // Một trạng thái server biết, khác UNSPECIFIED.
	reason  string              // contract.UpgradeReason*; chỉ có khi state là FAILED.
	detail  sql.NullString      // Lời của Agent, là văn bản thường; chỉ có khi state là FAILED.
	retryAt int64               // Lần Thử lại mà báo cáo nói tới, mili giây Unix; 0 là lần đầu. Chỉ để so, không ghi.
	hello   bool                // Lấy từ Hello.upgrade: Agent kể lại, không hỏi, nên không ai được trả lời.
}

// upgradeReasons nối lý do trong frame với cột reason. Lý do không có ở đây, kể cả UNSPECIFIED, thành "other".
var upgradeReasons = map[uplink.UpgradeFailure]string{
	uplink.UpgradeFailure_UPGRADE_FAILURE_PACKAGE_INVALID: contract.UpgradeReasonPackageInvalid,
	uplink.UpgradeFailure_UPGRADE_FAILURE_STORAGE:         contract.UpgradeReasonStorage,
	uplink.UpgradeFailure_UPGRADE_FAILURE_INSTALL:         contract.UpgradeReasonInstallFailed,
	uplink.UpgradeFailure_UPGRADE_FAILURE_START:           contract.UpgradeReasonStartFailed,
}

// cleanUpgradeReport kiểm và làm sạch một UpgradeStatus do Agent gửi. Agent có thể lỗi hoặc đã bị chiếm quyền, nên
// không giá trị nào ở đây được làm hỏng phiên.
//
// Tham số:
//   - in:    message nguyên văn; nil khi Agent gửi UpgradeReport rỗng.
//   - hello: true khi lấy từ Hello.upgrade.
//
// Trả báo cáo sạch, hoặc ignored khác rỗng (nhãn upgradeIgnored*) khi phải bỏ cả báo cáo.
func cleanUpgradeReport(in *uplink.UpgradeStatus, hello bool) (out upgradeReport, ignored string) {
	if _, err := packagecontract.ParseVersion(in.GetVersion()); err != nil {
		return upgradeReport{}, upgradeIgnoredVersion
	}
	out = upgradeReport{version: in.GetVersion(), state: in.GetState(), retryAt: in.GetRetryAtUnixMs(), hello: hello}
	switch out.state {
	case uplink.UpgradeState_UPGRADE_STATE_WAITING, uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING,
		uplink.UpgradeState_UPGRADE_STATE_RESTARTING, uplink.UpgradeState_UPGRADE_STATE_HELD:
		return out, ""
	case uplink.UpgradeState_UPGRADE_STATE_FAILED:
		out.reason = contract.UpgradeReasonOther
		if reason, known := upgradeReasons[in.GetFailure()]; known {
			out.reason = reason
		}
		out.detail = cleanDetail(in.GetDetail()) // Cùng trần 1.000 ký tự với CHECK của bảng.
		return out, ""
	default:
		// Trạng thái mặc định của proto3, hoặc của một Agent mới hơn server.
		return upgradeReport{}, upgradeIgnoredState
	}
}

// upgradeProgress là dòng agent_upgrade đang có của đúng phiên bản trong báo cáo. Giá trị rỗng là chưa có dòng.
type upgradeProgress struct {
	state   string // Cột state; rỗng khi chưa có dòng.
	reason  string // Cột reason; rỗng khi state không phải failed.
	counted bool   // Kết quả được tính vào tự ngừng.
	retryAt int64  // Lần Thử lại gần nhất, mili giây Unix; 0 khi chưa có.
}

// allowed báo Agent đang làm một bước mà server đã cho phép.
func (p upgradeProgress) allowed() bool {
	return p.state == contract.UpgradeDownloading || p.state == contract.UpgradeRestarting
}

// countedResult trả cột counted cho một kết quả sắp ghi lên dòng này (06.21 mục 5.1): kết quả của một bước đã cho phép
// thì đếm; sửa một kết quả đã có thì giữ nguyên; còn lại, như lỗi cũ Agent kể lại hay bản cài tay, thì không.
func (p upgradeProgress) countedResult() bool {
	return p.allowed() || p.counted // Chỉ dòng đã có kết quả mới có counted, theo CHECK của bảng.
}

// blocksDownload báo dòng lỗi đang chặn việc tải lại: server là lớp thứ hai của luật "không tự thử lại". Lỗi vì im lặng
// thì không chặn chừng nào counted còn đúng, vì Agent nối lại và hỏi tiếp thường là Máy chỉ tắt giữa chừng (06.21 mục 7.2).
func (p upgradeProgress) blocksDownload() bool {
	return p.state == contract.UpgradeFailed && (p.reason != contract.UpgradeReasonSilent || !p.counted)
}

// upgradeSituation là những gì server biết về Agent và phiên bản trong báo cáo, đọc cùng giao dịch.
type upgradeSituation struct {
	running  bool // Agent đang chạy đúng phiên bản đó trong phiên này.
	target   bool // Phiên bản đó là đích của nhóm.
	sendable bool // Nội dung gửi xuống đang có phiên bản: gói còn, không bị ngừng (hoặc Máy này được Thử lại sau đó).
	reach    bool // Agent được đi tới đó: đang chạy bản thấp hơn, hoặc bản cao hơn mà có xác nhận hạ áp dụng cho nó.
}

// upgradeDecision là việc server làm với một báo cáo.
type upgradeDecision struct {
	state   string // Trạng thái phải ghi; rỗng là không ghi gì.
	counted bool   // Cột counted đi cùng; chỉ có nghĩa khi state là failed.
	proceed bool   // Trả lời Agent; chỉ đúng sau khi đã ghi state.
}

// decideUpgrade xét một báo cáo theo đúng thứ tự các dòng của bảng ở 06.21 mục 7.2, dừng ở dòng đúng đầu tiên. Hàm
// thuần, để bảng ca kiểm thử đi hết mọi dòng mà không cần database.
//
// Tham số:
//   - report: báo cáo đã làm sạch.
//   - row:    dòng agent_upgrade của phiên bản đó.
//   - now:    quan hệ giữa Agent, đích và phiên bản đó.
func decideUpgrade(report upgradeReport, row upgradeProgress, now upgradeSituation) upgradeDecision {
	switch {
	case !now.target && row.state == "":
		return upgradeDecision{} // Phiên bản server không hề đưa ra.
	case now.running:
		return upgradeDecision{} // Mở phiên đã ghi "Đã lên".
	case report.retryAt < row.retryAt:
		return upgradeDecision{} // Nói về lần thử trước lần Thử lại gần nhất.
	}
	switch report.state {
	case uplink.UpgradeState_UPGRADE_STATE_WAITING:
		if row.state == contract.UpgradeFailed {
			return upgradeDecision{}
		}
		return upgradeDecision{state: contract.UpgradeWaiting}
	case uplink.UpgradeState_UPGRADE_STATE_HELD:
		// HELD trong Hello có thể là câu trả lời cho lần xác nhận trước, nên không được đè lên dòng đang có.
		if row.state == contract.UpgradeFailed || report.hello && row.state != "" {
			return upgradeDecision{}
		}
		return upgradeDecision{state: upgradeStoredHeld}
	case uplink.UpgradeState_UPGRADE_STATE_FAILED:
		return upgradeDecision{state: contract.UpgradeFailed, counted: row.countedResult()}
	case uplink.UpgradeState_UPGRADE_STATE_RESTARTING:
		if !report.hello {
			break
		}
		// Agent đang cài bằng giấy phép đã nhận và sẽ làm tới cùng, dù đích vừa đổi hay phiên bản vừa bị ngừng. Đưa dòng
		// về "đang chờ" thì Máy hỏng lúc cài sẽ hiện như vậy mãi.
		if row.state == contract.UpgradeRestarting || row.state == contract.UpgradeFailed && row.reason != contract.UpgradeReasonSilent {
			return upgradeDecision{}
		}
		return upgradeDecision{state: contract.UpgradeRestarting}
	}
	// Còn lại: Agent xin tải hoặc xin cài.
	if now.target && now.sendable && now.reach && !row.blocksDownload() {
		if report.state == uplink.UpgradeState_UPGRADE_STATE_RESTARTING {
			return upgradeDecision{state: contract.UpgradeRestarting, proceed: true}
		}
		return upgradeDecision{state: contract.UpgradeDownloading, proceed: true}
	}
	if row.allowed() {
		return upgradeDecision{state: contract.UpgradeWaiting} // Agent còn đang hỏi, nên chưa làm bước đó.
	}
	return upgradeDecision{}
}

// recordUpgrade xét một báo cáo sạch rồi ghi kết quả (06.21 mục 7.2).
//
// Tham số:
//   - tx:      giao dịch đang giữ khoá dòng agent; agent_version là bản khai ở phiên hiện hành.
//   - agentID: bản cài gửi báo cáo.
//
// Trả proceed cho Agent, và result là kết quả vừa có để đếm sau commit (rỗng khi không có). Lỗi là lỗi database.
func recordUpgrade(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, report upgradeReport) (proceed bool, result string, err error) {
	var row upgradeProgress
	// Vòng quét im lặng ghi bảng này mà không khoá dòng agent, nên phải khoá chính dòng tiến độ.
	err = tx.QueryRowContext(ctx, `
		SELECT state, COALESCE(reason, ''), counted, COALESCE(floor(extract(epoch FROM retry_at) * 1000)::bigint, 0)
		FROM agent_upgrade WHERE agent_id = $1 AND version = $2 FOR UPDATE`, agentID, report.version).
		Scan(&row.state, &row.reason, &row.counted, &row.retryAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, "", fmt.Errorf("khoá dòng tiến độ nâng cấp: %w", err)
	}
	var now upgradeSituation
	// Cùng định nghĩa đích với đường gửi policy, nên Agent không được phép làm điều mà nội dung gửi xuống không nói.
	if err := tx.QueryRowContext(ctx, `
		SELECT a.agent_version = $2, COALESCE(vt.target = $2, false), vt.target IS NOT NULL AND va.blocked IS NULL,
		       COALESCE(vv.running < vg.target OR va.confirmed AND vv.running > vg.target, false)
		FROM agent a`+agentVersionJoin+upgradeFacts+`
		CROSS JOIN LATERAL (SELECT string_to_array(vt.target, '.')::int[] AS target) AS vg
		WHERE a.agent_id = $1`, agentID, report.version).
		Scan(&now.running, &now.target, &now.sendable, &now.reach); err != nil {
		return false, "", fmt.Errorf("đọc phiên bản đích của Agent: %w", err)
	}
	decision := decideUpgrade(report, row, now)
	if decision.state == "" {
		return false, "", nil
	}
	if err := saveUpgrade(ctx, tx, agentID, report, decision); err != nil {
		return false, "", err
	}
	if decision.counted && row.state != decision.state {
		result = decision.state
	}
	return decision.proceed, result, nil
}

// saveUpgrade ghi trạng thái decision vào dòng (Agent, phiên bản) của report. Chuyển sang trạng thái không phải kết quả
// thì xoá finished_at, counted, reason và detail; báo lại cùng một kết quả thì giữ giờ có kết quả đầu tiên. Dấu Thử lại
// của dòng không bao giờ lấy từ Agent. Trả lỗi database.
func saveUpgrade(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, report upgradeReport, decision upgradeDecision) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_upgrade AS u (agent_id, version, state, reason, detail, counted, finished_at, from_version)
		SELECT a.agent_id, $2, $3, NULLIF($4, ''), $5::text, $6::boolean, CASE WHEN $3 = 'failed' THEN statement_timestamp() END,
		       -- Bản đang chạy lúc được phép tải hay cài, để trang nói "từ 1.0.0". Chữ do Agent khai nên phải cắt.
		       CASE WHEN $3 IN ('downloading', 'restarting') THEN left(a.agent_version, 64) END
		FROM agent a WHERE a.agent_id = $1
		ON CONFLICT (agent_id, version) DO UPDATE
		SET state = EXCLUDED.state, reason = EXCLUDED.reason, detail = EXCLUDED.detail, counted = EXCLUDED.counted,
		    finished_at = CASE WHEN u.state = EXCLUDED.state THEN u.finished_at ELSE EXCLUDED.finished_at END,
		    from_version = COALESCE(EXCLUDED.from_version, u.from_version),
		    reported_at = statement_timestamp(),
		    changed_at = CASE WHEN u.state = EXCLUDED.state THEN u.changed_at ELSE statement_timestamp() END`,
		agentID, report.version, decision.state, report.reason, report.detail, decision.counted); err != nil {
		return fmt.Errorf("ghi tiến độ nâng cấp: %w", err)
	}
	return nil
}

// ReportUpgrade ghi báo cáo của Agent cho đúng phiên Gateway đang giữ, commit, rồi mới trả proceed (06.21 mục 7.1). Thứ
// tự đó bảo đảm Máy hỏng lúc cài hay lúc khởi động lại đã có dòng "restarting" trong database. Báo cáo sai khuôn bị bỏ và
// đếm, không phải lỗi: Agent nhận proceed = false và giữ bản đang chạy.
//
// Lỗi: như ReportPolicy. Khi lỗi thì không gì được ghi, Gateway không trả lời, và Agent tự hỏi lại.
func (s *agentUpgradeService) ReportUpgrade(ctx context.Context, req *am.ReportUpgradeRequest) (*am.ReportUpgradeResponse, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, s.unavailable(ctx, "mở giao dịch ghi báo cáo nâng cấp", err)
	}
	defer func() { _ = tx.Rollback() }()
	session, err := lockCurrentSession(ctx, tx, req.GetSession(), req.GetGatewayInstanceId())
	if _, denied := status.FromError(err); err != nil && denied {
		return nil, err
	}
	if err != nil {
		return nil, s.unavailable(ctx, "kiểm phiên báo cáo nâng cấp", err)
	}
	// Sau khi kiểm phiên: báo cáo của một phiên đã bị thay không được tính vào số đo.
	report, ignored := cleanUpgradeReport(req.GetStatus(), false)
	if ignored != "" {
		s.metrics.ignore(ignored)
		return &am.ReportUpgradeResponse{}, nil
	}
	proceed, result, err := recordUpgrade(ctx, tx, session.agentID, report)
	if err != nil {
		return nil, s.unavailable(ctx, "ghi báo cáo nâng cấp", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, s.unavailable(ctx, "commit báo cáo nâng cấp", err)
	}
	s.metrics.finish(result) // Sau commit: kết quả không lưu được thì chưa có.
	return &am.ReportUpgradeResponse{Proceed: proceed}, nil
}

// unavailable ghi lỗi kho vào log rồi trả UNAVAILABLE không kèm chi tiết. doing nói việc đang làm dở.
func (s *agentUpgradeService) unavailable(ctx context.Context, doing string, err error) error {
	s.log.ErrorContext(ctx, "đường nâng cấp Agent gặp lỗi kho", "doing", doing, "err", err)
	return adminUnavailable()
}

// openedUpgrades là phần nâng cấp của một lần mở phiên.
type openedUpgrades struct {
	running string                // Hello.agent_version của phiên này; rỗng khi Agent không khai.
	upgrade *uplink.UpgradeStatus // Hello.upgrade; nil khi Agent không nhớ việc nào.
	reads   bool                  // OpenSessionRequest.reads_upgrade: Gateway có chép Hello.upgrade.
}

// openUpgrades cập nhật tiến độ theo Hello của phiên vừa lưu (06.21 mục 7.3), trong một SAVEPOINT: dữ liệu mà PostgreSQL
// từ chối (SQLSTATE lớp 22 hay 23) chỉ làm mất phần này, phiên vẫn mở. Phiên hỏng nghĩa là Máy ngừng gửi sự kiện, nặng
// hơn nhiều so với sai một trạng thái.
//
// Tham số:
//   - tx:      giao dịch mở phiên, đang giữ khoá Agent và đã ghi agent_version.
//   - agentID: bản cài vừa mở phiên.
//   - opened:  phần nâng cấp của Hello.
//   - metrics: số đo; nil thì không đếm.
//   - log:     ghi lần PostgreSQL từ chối, không kèm giá trị Agent gửi.
//
// Trả các kết quả vừa có để đếm sau commit. Lỗi là lỗi database không phải do dữ liệu; bên gọi bỏ cả lần mở phiên.
func openUpgrades(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, opened openedUpgrades, metrics *UpgradeMetrics, log *slog.Logger) ([]string, error) {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT agent_upgrade`); err != nil {
		return nil, fmt.Errorf("đặt mốc trước phần nâng cấp: %w", err)
	}
	results, err := applyOpenedUpgrades(ctx, tx, agentID, opened, metrics)
	if err == nil {
		return results, nil
	}
	if !permanentError(err) {
		return nil, err
	}
	log.ErrorContext(ctx, "bỏ phần nâng cấp của lần mở phiên vì PostgreSQL từ chối dữ liệu", "agent_id", agentID, "err", withoutValues(err))
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT agent_upgrade`); err != nil {
		return nil, fmt.Errorf("bỏ phần nâng cấp hỏng của lần mở phiên: %w", err)
	}
	return nil, nil
}

// applyOpenedUpgrades là ba bước của 06.21 mục 7.3, theo đúng thứ tự. Tham số và kết quả như openUpgrades.
func applyOpenedUpgrades(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, opened openedUpgrades, metrics *UpgradeMetrics) ([]string, error) {
	var results []string
	// Bước 1. Nơi duy nhất ghi "Đã lên", và là nơi sửa Máy từng bị tính im lặng. Dòng đã "upgraded" thì không đụng: nếu
	// không, mỗi lần nối lại thành một lần thành công mới và che mất các Máy lỗi.
	var counted bool
	err := tx.QueryRowContext(ctx, `
		UPDATE agent_upgrade
		SET counted = counted OR state IN ('downloading', 'restarting'), state = 'upgraded', reason = NULL, detail = NULL,
		    finished_at = statement_timestamp(), reported_at = statement_timestamp(), changed_at = statement_timestamp()
		WHERE agent_id = $1 AND version = $2 AND state <> 'upgraded'
		RETURNING counted`, agentID, opened.running).Scan(&counted)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, fmt.Errorf("ghi Máy đã lên phiên bản: %w", err)
	case counted:
		results = append(results, upgradeStoredUpgraded)
	}

	// Bước 2. Việc gần nhất Agent nhớ, xử lý như một báo cáo nhưng không ai trả lời.
	mentioned, readable := "", opened.reads // Phiên bản Agent nhắc tới, và có kết luận được là Agent đã quên việc khác không.
	if opened.upgrade != nil {
		report, ignored := cleanUpgradeReport(opened.upgrade, true)
		switch ignored {
		case "":
			mentioned = report.version
			_, result, err := recordUpgrade(ctx, tx, agentID, report)
			if err != nil {
				return nil, err
			}
			if result != "" {
				results = append(results, result)
			}
		default:
			// Agent có nhớ một việc mà server không đọc được, nên không được kết luận là nó đã quên.
			metrics.ignore(ignored)
			readable = false
		}
	}

	// Bước 3. Dòng khác mà Agent không nhắc. Phiên cũ đã đứt nên không còn đang tải; Agent sẽ hỏi lại từ đầu.
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_upgrade SET state = 'waiting', reported_at = statement_timestamp(), changed_at = statement_timestamp()
		WHERE agent_id = $1 AND state = 'downloading' AND version <> $2`, agentID, mentioned); err != nil {
		return nil, fmt.Errorf("đưa việc đang tải về đang chờ: %w", err)
	}
	if !readable {
		return results, nil // Gateway bản cũ không chép Hello.upgrade: vắng nó không nói lên điều gì.
	}
	// Tới đây thì Agent đã quên lần đó: đĩa của Máy bị trả về trạng thái cũ sau mỗi lần bật. Không ghi lỗi thì Máy như vậy
	// tải và cài lại sau mỗi lần bật.
	//   - restarting mà vẫn là đích: kết quả của một lần đã cho phép, có đếm;
	//   - restarting không còn là đích: chỉ về đang chờ;
	//   - upgraded của đích đang có mà bản vừa khai thấp hơn: không đếm, vì bản đó đã chạy được trên Máy. Mốc phải tính cả
	//     lúc vào nhóm: lên ở nhóm này, bị hạ ở nhóm khác rồi quay về là một lần nâng mới.
	rows, err := tx.QueryContext(ctx, `
		UPDATE agent_upgrade u
		SET state = f.next, reason = CASE WHEN f.next = 'failed' THEN 'other' END, detail = NULL,
		    counted = u.state = 'restarting' AND f.next = 'failed',
		    finished_at = CASE WHEN f.next = 'failed' THEN statement_timestamp() END,
		    reported_at = statement_timestamp(), changed_at = statement_timestamp()
		FROM (
			SELECT p.version, CASE WHEN p.state = 'restarting' AND p.version IS DISTINCT FROM vt.target THEN 'waiting' ELSE 'failed' END AS next
			FROM agent a JOIN agent_upgrade p ON p.agent_id = a.agent_id`+agentVersionJoin+upgradeFacts+`
			CROSS JOIN LATERAL (SELECT string_to_array(vt.target, '.')::int[] AS target) AS vg
			WHERE a.agent_id = $1 AND p.version <> $2
			  AND (p.state = 'restarting' OR p.state = 'upgraded' AND p.version = vt.target AND vv.running < vg.target
			       AND p.finished_at > GREATEST(vt.decided_at, COALESCE(a.group_changed_at, a.enrolled_at)))
		) f
		WHERE u.agent_id = $1 AND u.version = f.version
		RETURNING u.counted`, agentID, mentioned)
	if err != nil {
		return nil, fmt.Errorf("ghi việc nâng cấp Agent đã quên: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := rows.Scan(&counted); err != nil {
			return nil, fmt.Errorf("đọc việc nâng cấp Agent đã quên: %w", err)
		}
		if counted {
			results = append(results, contract.UpgradeFailed)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt việc nâng cấp Agent đã quên: %w", err)
	}
	return results, nil
}
