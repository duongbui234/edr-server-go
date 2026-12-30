package agentmanagement

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Tệp này giữ đường policy giữa Agent Management và Agent (LLD 9.3 mục 19, 21): ghi tình trạng Agent khai lúc
// mở phiên, trả policy cần gửi, và nhận báo cáo.
//
// Điều phải luôn đúng: applied_digest hay failed_digest khác NULL nghĩa là Agent đã báo như vậy, VÀ từ lúc ấy
// server chưa đẩy gì thêm. Mọi câu ghi agent_policy đều chạy khi đang giữ khoá dòng agent, nên không chen nhau.

// policyOutdated là định nghĩa duy nhất của "mục cần gửi" (LLD 9.3 mục 19, LLD 9.4 mục 4.3), xét trên từng dòng của
// sendTargets: Agent có khai hỗ trợ, server có nội dung để gửi, và bản đang dùng khác policy đích. OpenSession,
// CheckSessions và FetchPolicy cùng dùng nó; lệch nhau thì Gateway hoặc bỏ sót policy, hoặc hỏi mãi mà không nhận được
// gì. Nhóm vượt trần vẫn được gửi bản cũ đang giữ, để Máy vừa chuyển vào có policy mà dùng.
const policyOutdated = `ap.supported AND pt.digest IS NOT NULL AND ap.applied_digest IS DISTINCT FROM pt.digest`

// policySectionNames nối số của mục trong frame với tên lưu ở PostgreSQL. Mục không có ở đây là mục server chưa
// biết; CHECK của bảng cũng chỉ nhận các tên này.
var policySectionNames = map[uplink.PolicySection]string{
	uplink.PolicySection_POLICY_SECTION_SCAN_SCHEDULE:   contract.PolicySectionScanSchedule,
	uplink.PolicySection_POLICY_SECTION_SCAN_EXCLUSIONS: contract.PolicySectionScanExclusions,
	uplink.PolicySection_POLICY_SECTION_APP_BLOCKS:      contract.PolicySectionAppBlocks,
	uplink.PolicySection_POLICY_SECTION_FILE_EXCEPTIONS: contract.PolicySectionFileExceptions,
	uplink.PolicySection_POLICY_SECTION_AGENT_VERSION:   contract.PolicySectionAgentVersion,
	uplink.PolicySection_POLICY_SECTION_CONTENT:         contract.PolicySectionContent,
}

// policyStatus là tình trạng một mục do Agent báo, đã làm sạch nên ghi thẳng được vào agent_policy.
type policyStatus struct {
	section string         // Tên mục, một giá trị của policySectionNames.
	applied []byte         // Bản đang dùng, 32 byte; nil (NULL) khi chưa áp bản nào.
	failed  []byte         // Bản áp không được, 32 byte; nil khi không lỗi.
	failure sql.NullString // Mã lỗi; có khi và chỉ khi failed có, như CHECK của bảng đòi.
	detail  sql.NullString // Lời giải thích của Agent, là văn bản thường; chỉ có khi failed có.
}

// cleanPolicySections làm sạch tình trạng policy Agent gửi trong Hello hoặc PolicyReport (LLD 9.3 mục 21). Agent
// có thể lỗi hoặc đã bị chiếm quyền: phần sai bị bỏ riêng, phần còn lại vẫn dùng được. Không bao giờ trả lỗi, vì
// một giá trị lạ trong Hello không được làm hỏng lần mở phiên.
//
// Tham số:
//   - reported: các phần tử nguyên văn từ Agent.
//   - metrics:  đếm phần bị bỏ; nil thì không đếm.
//
// Trả mỗi mục nhiều nhất một phần tử.
func cleanPolicySections(reported []*uplink.PolicySectionStatus, metrics *PolicyMetrics) []policyStatus {
	if extra := len(reported) - contract.MaxPolicySections; extra > 0 {
		metrics.skip(policySkipTooMany, extra)
		reported = reported[:contract.MaxPolicySections]
	}
	digest := func(raw []byte) []byte {
		if len(raw) == sha256.Size {
			return raw
		}
		if len(raw) > 0 {
			metrics.skip(policySkipDigest, 1)
		}
		return nil
	}
	var out []policyStatus
	for _, item := range reported {
		name, known := policySectionNames[item.GetSection()]
		if !known {
			metrics.skip(policySkipSection, 1)
			continue
		}
		status := policyStatus{section: name, applied: digest(item.GetAppliedDigest()), failed: digest(item.GetFailedDigest())}
		if status.failed != nil { // Không có bản lỗi thì lý do và lời giải thích không nói về gì cả.
			status.failure = sql.NullString{String: policyFailure(item.GetFailure()), Valid: true}
			status.detail = cleanDetail(item.GetDetail())
		}
		same := func(s policyStatus) bool { return s.section == name }
		if i := slices.IndexFunc(out, same); i >= 0 { // Nói hai lần thì lần cuối là tình trạng mới nhất.
			metrics.skip(policySkipDuplicate, 1)
			out[i] = status
			continue
		}
		out = append(out, status)
	}
	return out
}

// policyFailure đổi lý do Agent báo thành mã lưu ở cột failure. Mục lỗi luôn phải có lý do, nên số 0 và số lạ
// thành other.
func policyFailure(failure uplink.PolicyFailure) string {
	switch failure {
	case uplink.PolicyFailure_POLICY_FAILURE_INVALID_CONTENT:
		return contract.PolicyFailureInvalidContent
	case uplink.PolicyFailure_POLICY_FAILURE_STORAGE:
		return contract.PolicyFailureStorage
	case uplink.PolicyFailure_POLICY_FAILURE_ENGINE:
		return contract.PolicyFailureEngine
	default:
		return contract.PolicyFailureOther
	}
}

// openPolicySections ghi tình trạng policy của phiên vừa mở: mục có trong Hello thì ghi đè, mục trước đây có khai
// mà Hello lần này không có thì thôi hỗ trợ, để Agent lùi về bản cũ không còn bị gửi policy.
//
// Tham số:
//   - tx:       giao dịch mở phiên, đang giữ khoá Agent.
//   - agentID:  bản cài vừa mở phiên.
//   - sections: kết quả của cleanPolicySections; rỗng với Agent bản cũ.
//
// Trả có policy cần gửi hay không, để Gateway gọi FetchPolicy sau HelloResult. Tính cả mục Agent đã báo lỗi với
// đúng bản này, vì Máy vừa khởi động lại có thể đã hết lỗi. Lỗi database thì bên gọi bỏ cả lần mở phiên.
func openPolicySections(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, sections []policyStatus) (waiting bool, err error) {
	names := make([]string, 0, len(sections)) // Khác nil: so với một mảng NULL thì câu dưới không đổi dòng nào.
	for _, section := range sections {
		if err := savePolicyStatus(ctx, tx, agentID, section); err != nil {
			return false, err
		}
		names = append(names, section.section)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_policy SET supported = false WHERE agent_id = $1 AND supported AND section <> ALL($2::text[])`,
		agentID, names); err != nil {
		return false, fmt.Errorf("bỏ các mục policy Agent thôi khai: %w", err)
	}
	if !slices.Contains(names, contract.PolicySectionContent) {
		if err := markContentUnsupported(ctx, tx, agentID); err != nil {
			return false, err
		}
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM agent a`+sendTargets+`
		               WHERE a.agent_id = $1 AND `+policyOutdated+`)`, agentID).Scan(&waiting); err != nil {
		return false, fmt.Errorf("tìm policy cần gửi: %w", err)
	}
	return waiting, nil
}

// savePolicyStatus ghi tình trạng mới nhất của một mục, thay hẳn dòng cũ. tx phải đang giữ khoá Agent. Trả lỗi
// database.
func savePolicyStatus(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, s policyStatus) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_policy (agent_id, section, supported, applied_digest, failed_digest, failure, detail, reported_at)
		VALUES ($1, $2, true, $3, $4, $5, $6, statement_timestamp())
		ON CONFLICT (agent_id, section) DO UPDATE
		SET supported = true, applied_digest = EXCLUDED.applied_digest, failed_digest = EXCLUDED.failed_digest,
		    failure = EXCLUDED.failure, detail = EXCLUDED.detail, reported_at = EXCLUDED.reported_at`,
		agentID, s.section, s.applied, s.failed, s.failure, s.detail); err != nil {
		return fmt.Errorf("ghi tình trạng policy: %w", err)
	}
	return nil
}

// FetchPolicy trả nội dung các mục đang lệch của đúng phiên Gateway đang giữ (LLD 9.3 mục 21), để Gateway đẩy
// trong một PolicyUpdate. Trước khi trả, báo cáo đang lưu của các mục đó bị xoá và commit: từ lúc này server
// không còn biết Agent dùng bản nào, cho tới báo cáo kế tiếp. Thiếu bước xoá thì mất một báo cáo là đủ để trang
// ghi Đã áp dụng trong khi Agent chạy bản khác.
//
// Danh sách rỗng khi không mục nào lệch. Gọi lại khi chưa có báo cáo thì nhận lại đúng các mục đó.
//
// Lỗi: các mã của lockCurrentSession khi phiên không dùng được, UNAVAILABLE khi kho lỗi. Cả hai trường hợp không
// báo cáo nào bị xoá.
func (s *policyService) FetchPolicy(ctx context.Context, req *am.FetchPolicyRequest) (*am.FetchPolicyResponse, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, s.unavailable(ctx, "mở giao dịch lấy policy", err)
	}
	defer func() { _ = tx.Rollback() }()
	session, err := lockCurrentSession(ctx, tx, req.GetSession(), req.GetGatewayInstanceId())
	if _, denied := status.FromError(err); err != nil && denied {
		return nil, err
	}
	if err != nil {
		return nil, s.unavailable(ctx, "kiểm phiên lấy policy", err)
	}
	sections, err := takePolicy(ctx, tx, session.agentID)
	if err != nil {
		return nil, s.unavailable(ctx, "lấy policy", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, s.unavailable(ctx, "commit xoá báo cáo policy cũ", err)
	}
	return &am.FetchPolicyResponse{Sections: sections}, nil
}

// takePolicy xoá báo cáo đang lưu của mọi mục lệch và trả nội dung mới nhất của chúng, theo thứ tự mục. tx phải
// đang giữ khoá Agent. Trả lỗi database.
func takePolicy(ctx context.Context, tx *sql.Tx, agentID uuid.UUID) ([]*uplink.PolicySectionContent, error) {
	rows, err := tx.QueryContext(ctx, `
		WITH due AS (
			SELECT pt.section, pt.digest, COALESCE(pt.content, c.content) AS content -- Khoá ngoại giữ nội dung của mọi danh sách đang trỏ tới.
			FROM agent a`+sendTargets+`
			LEFT JOIN agent_policy_content c ON c.digest = pt.digest
			WHERE a.agent_id = $1 AND `+policyOutdated+`)
		UPDATE agent_policy p SET applied_digest = NULL, failed_digest = NULL, failure = NULL, detail = NULL
		FROM due WHERE p.agent_id = $1 AND p.section = due.section
		RETURNING due.section, due.digest, due.content`, agentID)
	if err != nil {
		return nil, fmt.Errorf("xoá báo cáo của mục cần gửi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*uplink.PolicySectionContent
	for rows.Next() {
		var name string
		item := &uplink.PolicySectionContent{}
		if err := rows.Scan(&name, &item.Digest, &item.Content); err != nil {
			return nil, fmt.Errorf("đọc policy cần gửi: %w", err)
		}
		for number, known := range policySectionNames {
			if known == name {
				item.Section = number
			}
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt policy cần gửi: %w", err)
	}
	slices.SortFunc(out, func(a, b *uplink.PolicySectionContent) int { return cmp.Compare(a.GetSection(), b.GetSection()) })
	return out, nil
}

// ReportPolicy ghi báo cáo của Agent cho đúng phiên Gateway đang giữ. Gateway đã bỏ báo cáo không trả lời
// PolicyUpdate mới nhất, nên ở đây chỉ còn phải chặn phiên cũ. Mục sai khuôn bị bỏ riêng, xem cleanPolicySections;
// không còn mục nào vẫn là thành công.
//
// Trả commands_waiting sau khi đã tính báo cáo này: lệnh khôi phục tệp chỉ gửi được khi Agent báo đã nhận danh sách
// ngoại lệ (LLD 9.4 mục 6.1), nên Gateway hỏi lệnh ngay thay vì đợi lần đối chiếu 60 giây.
//
// Lỗi: như FetchPolicy. Khi lỗi thì không mục nào được ghi, và không cần gửi bù: lần đối chiếu sau còn thấy lệch
// nên gửi lại policy, và Agent luôn trả lời.
func (s *policyService) ReportPolicy(ctx context.Context, req *am.ReportPolicyRequest) (*am.ReportPolicyResponse, error) {
	sections := cleanPolicySections(req.GetSections(), s.metrics)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, s.unavailable(ctx, "mở giao dịch ghi báo cáo policy", err)
	}
	defer func() { _ = tx.Rollback() }()
	session, err := lockCurrentSession(ctx, tx, req.GetSession(), req.GetGatewayInstanceId())
	if _, denied := status.FromError(err); err != nil && denied {
		return nil, err
	}
	if err != nil {
		return nil, s.unavailable(ctx, "kiểm phiên báo cáo policy", err)
	}
	var waits []time.Duration
	for _, section := range sections {
		waited, applied, err := policyApplyWait(ctx, tx, session.agentID, section)
		if err != nil {
			return nil, s.unavailable(ctx, "đo thời gian áp policy", err)
		}
		if applied {
			waits = append(waits, waited)
		}
		if err := savePolicyStatus(ctx, tx, session.agentID, section); err != nil {
			return nil, s.unavailable(ctx, "ghi báo cáo policy", err)
		}
	}
	waiting, err := commandsWaiting(ctx, tx, session.agentID, s.now())
	if err != nil {
		return nil, s.unavailable(ctx, "tìm lệnh sau báo cáo policy", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, s.unavailable(ctx, "commit báo cáo policy", err)
	}
	for _, waited := range waits { // Sau commit: báo cáo không lưu được thì chưa tính là đã áp.
		s.metrics.observeApply(waited)
	}
	return &am.ReportPolicyResponse{CommandsWaiting: waiting}, nil
}

// policyApplyWait đo thời gian từ lúc một mục cần áp tới báo cáo s, trước khi s được ghi. Mốc đầu là mốc muộn nhất
// trong ba mốc của phép tính Máy chậm (LLD 9.3 mục 21), đều là giờ PostgreSQL.
//
// Trả applied = false khi s không báo đã áp policy đích, khi nhóm vượt trần nên policy đích còn là bản cũ, hoặc khi hồ
// sơ đã ghi là áp rồi: báo lại lần hai không phải một lần áp mới. Trả lỗi database.
func policyApplyWait(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, s policyStatus) (waited time.Duration, applied bool, err error) {
	var seconds float64
	err = tx.QueryRowContext(ctx, `
		SELECT EXTRACT(EPOCH FROM statement_timestamp() - GREATEST(pt.changed_at, a.group_changed_at, s.opened_at))
		FROM agent a
		JOIN agent_session s ON s.agent_id = a.agent_id AND s.is_current`+policyTargets+`
		WHERE a.agent_id = $1 AND pt.section = $2 AND NOT pt.over_limit
		  AND pt.digest = $3 AND ap.applied_digest IS DISTINCT FROM pt.digest`,
		agentID, s.section, s.applied).Scan(&seconds)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("đọc mốc áp policy: %w", err)
	}
	return time.Duration(seconds * float64(time.Second)), true, nil
}
