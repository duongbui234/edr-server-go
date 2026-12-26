package agentmanagement

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uninstallcodecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// uninstallDelivery là tình trạng bí mật mã gỡ của một Agent và phiên của nó, đọc khi đã giữ khoá Agent.
type uninstallDelivery struct {
	agentID, sessionID uuid.UUID
	current            deliverable // Bí mật server đang dùng để tính mã.
	storedAt, lostAt   sql.NullTime
	offered            sql.NullInt64 // Phiên này đã được kiểm toán để gửi bản nào.
	now                time.Time     // Giờ PostgreSQL sau khi giữ khoá.

	// codeVersion là phiên bản mã gỡ Agent khai ở chính phiên này, 0 là chưa biết. Chỉ phiên biết kiểm mã mới nhận bí mật thay
	// thế và mới nghe trả lời cho báo cáo của nó; Agent bản cũ giữ nguyên hành vi trước đây.
	codeVersion int
	// waiting là bí mật Administrator vừa cấp lại, đang chờ Agent nhận; nil khi không có hoặc phiên này không nhận được.
	waiting *deliverable
}

// deliverable là một bí mật giao được cho Agent, còn mã hoá.
type deliverable struct {
	version    int64          // Phiên bản nghiệp vụ, dùng cho báo cáo của Agent.
	keyVersion sql.NullString // Tên khoá mã hoá ở Agent Management; NULL là hồ sơ cũ chưa được cấp bí mật.
	encrypted  []byte
}

// knowsCodes báo phiên này biết kiểm mã gỡ, nên nhận được bí mật thay thế.
func (d uninstallDelivery) knowsCodes() bool { return d.codeVersion >= uninstallcodecontract.Version }

// currentVersion trả phiên bản server đang dùng để tính mã, 0 khi chưa có cái nào được Agent xác nhận. Agent bỏ các bí mật cũ
// hơn số này, và báo mất nếu không giữ đúng nó (LLD 9.7 mục 6.1).
func (d uninstallDelivery) currentVersion() uint64 {
	if !d.storedAt.Valid {
		return 0
	}
	return uint64(d.current.version) // #nosec G115 -- DB kiểm version > 0.
}

// GetUninstallSecret phục vụ Gateway đã qua kiểm mTLS, lúc mở phiên và khi có bí mật cấp lại giữa phiên. req lấy cặp phiên và
// Gateway từ ngữ cảnh stream.
//
// Trả metadata, chỉ kèm bí mật khi trạng thái là PENDING và đã kiểm toán offer rồi commit. PENDING có hai nghĩa: Agent chưa xác
// nhận bí mật đầu tiên, hoặc có bí mật thay thế đang chờ (LLD 9.7 mục 6.2 bước 3). Sai phiên/quyền hoặc lỗi ghi không trả bí mật.
func (s *service) GetUninstallSecret(ctx context.Context, req *am.GetUninstallSecretRequest) (*am.GetUninstallSecretResponse, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, uninstallUnavailable(ctx, s)
	}
	defer func() { _ = tx.Rollback() }()
	delivery, err := s.lockUninstallDelivery(ctx, tx, req.GetSession(), req.GetGatewayInstanceId())
	if err != nil {
		return nil, err
	}
	meta := &uplink.UninstallSecretSession{
		State:          uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING,
		SecretVersion:  uint64(delivery.current.version), // #nosec G115 -- DB kiểm version > 0.
		CurrentVersion: delivery.currentVersion(),        // Mọi tin về bí mật đều nói server đang dùng bản nào.
	}
	out := &am.GetUninstallSecretResponse{Session: meta}
	switch {
	case delivery.waiting != nil:
		meta.SecretVersion = uint64(delivery.waiting.version) // #nosec G115 -- DB kiểm version > 1.
		out.Secret, err = s.offerSecret(ctx, tx, delivery, *delivery.waiting)
	case delivery.lostAt.Valid:
		meta.State = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_LOST
	case delivery.storedAt.Valid:
		meta.State = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED
	default:
		if !delivery.current.keyVersion.Valid {
			// Cấp bổ sung cho hồ sơ trước nâng cấp trên cùng Agent ID.
			encrypted, keyVersion, err := s.opts.UninstallSecrets.issue(delivery.agentID)
			if err != nil {
				return nil, uninstallUnavailable(ctx, s)
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE agent SET uninstall_secret_enc = $2, uninstall_secret_key_version = $3 WHERE agent_id = $1`,
				delivery.agentID, encrypted, keyVersion); err != nil {
				return nil, uninstallUnavailable(ctx, s)
			}
			delivery.current.encrypted, delivery.current.keyVersion = encrypted, sql.NullString{String: keyVersion, Valid: true}
		}
		out.Secret, err = s.offerSecret(ctx, tx, delivery, delivery.current)
	}
	if err != nil {
		return nil, uninstallUnavailable(ctx, s)
	}
	if err := tx.Commit(); err != nil {
		clear(out.Secret)
		return nil, uninstallUnavailable(ctx, s)
	}
	return out, nil
}

// offerSecret mở secret, đánh dấu phiên của d vừa được giao nó và ghi kiểm toán, trong tx. Giờ giao đi cùng phiên bản để lần
// đối chiếu 60 giây biết khi nào nên giao lại.
//
// Trả bí mật dạng rõ; bên gọi chỉ được chuyển ra RPC sau khi commit, và phải xoá nó nếu commit hỏng. Khi lỗi, bí mật đã được
// xoá khỏi bộ nhớ và bên gọi phải bỏ giao dịch.
func (s *service) offerSecret(ctx context.Context, tx *sql.Tx, d uninstallDelivery, secret deliverable) ([]byte, error) {
	value, err := s.opts.UninstallSecrets.open(d.agentID, secret.keyVersion.String, secret.encrypted)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_session SET uninstall_secret_offered_version = $2, uninstall_secret_offered_at = $3 WHERE session_id = $1`,
		d.sessionID, secret.version, d.now); err != nil {
		clear(value)
		return nil, fmt.Errorf("đánh dấu phiên được giao bí mật: %w", err)
	}
	if err := s.opts.Audit.Write(ctx, tx, d.event("agent.uninstall_secret.offer")); err != nil {
		clear(value)
		return nil, err
	}
	return value, nil
}

// Các câu ghi báo cáo của Agent. $1 là bản cài; câu nào có giờ thì $2 là giờ PostgreSQL.
const (
	markSecretStored = `UPDATE agent SET uninstall_secret_stored_at = $2 WHERE agent_id = $1`
	markSecretLost   = `UPDATE agent SET uninstall_secret_lost_at = $2 WHERE agent_id = $1`
	// promoteSecret đưa bí mật đang chờ lên làm hiện tại (LLD 9.7 mục 6.2 bước 5). $3 là phiên bản Agent báo đã lưu. Từ đây mã
	// mới tính theo nó, và dấu báo mất của bí mật cũ hết ý nghĩa.
	// #nosec G101 -- Câu SQL, không chứa bí mật nào.
	promoteSecret = `
		WITH ready AS (
			DELETE FROM agent_secret_rotation WHERE agent_id = $1 AND secret_version = $3
			RETURNING secret_version, secret_enc, key_version
		)
		UPDATE agent SET uninstall_secret_version = ready.secret_version, uninstall_secret_enc = ready.secret_enc,
			uninstall_secret_key_version = ready.key_version, uninstall_secret_stored_at = $2, uninstall_secret_lost_at = NULL
		FROM ready WHERE agent.agent_id = $1`
)

// ReportUninstallSecret ghi STORED hoặc LOST từ req của phiên hỗ trợ. Báo đã lưu đúng bí mật thay thế vừa được giao thì bí mật
// đó thành bí mật hiện tại.
//
// Trả OK sau commit, hoặc khi báo cáo đã được ghi từ trước: Agent báo lại mỗi 60 giây tới khi nghe trả lời, nên lần gọi quá
// hạn mà đã ghi xong không được thành lỗi. Sai dạng, sai phiên, sai phiên bản hay báo mất trước xác nhận đều bị từ chối; lỗi
// ghi giữ nguyên trạng thái.
func (s *service) ReportUninstallSecret(ctx context.Context, req *am.ReportUninstallSecretRequest) (*am.ReportUninstallSecretResponse, error) {
	report := req.GetReport()
	version := report.GetSecretVersion()
	kind := report.GetKind()
	if version == 0 || version > math.MaxInt64 || kind != uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED &&
		kind != uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_LOST {
		return nil, uninstallDeliveryError(codes.InvalidArgument, agentmanagementcontract.InvalidRequest)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, uninstallUnavailable(ctx, s)
	}
	defer func() { _ = tx.Rollback() }()
	delivery, err := s.lockUninstallDelivery(ctx, tx, req.GetSession(), req.GetGatewayInstanceId())
	if err != nil {
		return nil, err
	}
	stored := kind == uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED
	change, err := delivery.assess(int64(version), stored) // #nosec G115 -- version đã được giới hạn.
	if err != nil {
		return nil, err
	}
	out := &am.ReportUninstallSecretResponse{}
	if change.update == "" {
		return out, nil // Đã ghi từ trước.
	}
	result, err := tx.ExecContext(ctx, change.update, append([]any{delivery.agentID, delivery.now}, change.args...)...)
	if err != nil {
		return nil, uninstallUnavailable(ctx, s)
	}
	// Khoá Agent đang được giữ nên dòng vừa đọc chắc chắn còn. Không đổi được dòng nào mà vẫn trả lời "đã ghi" thì Agent bỏ bí
	// mật cũ trong khi server còn dùng nó.
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return nil, uninstallUnavailable(ctx, s)
	}
	if err := s.opts.Audit.Write(ctx, tx, delivery.event(change.action)); err != nil {
		return nil, uninstallUnavailable(ctx, s)
	}
	if err := tx.Commit(); err != nil {
		return nil, uninstallUnavailable(ctx, s)
	}
	return out, nil
}

// secretChange là thay đổi mà một báo cáo gây ra; giá trị rỗng là báo cáo lặp, không đổi gì.
type secretChange struct {
	action string // Hành động kiểm toán.
	update string // Câu ghi; $1 là bản cài, $2 là giờ.
	args   []any  // Tham số từ $3 trở đi.
}

// assess xét một báo cáo của Agent với trạng thái đang có.
//
// Gateway trả lời Agent chỉ dựa vào việc báo cáo có được nhận không, nên nhận nghĩa là đúng như báo cáo nói: đã lưu thì phiên
// bản đó vừa thành, hoặc đang là, bí mật server dùng và chưa bị báo mất; đã mất thì đó là bí mật server đang dùng. Nhận nhầm
// thì Agent bỏ bí mật mà server còn dùng, và không mã nào gỡ được Máy nữa. Mọi trường hợp khác là lỗi, kể cả báo cáo muộn về
// một bí mật đã bị thay.
//
// Tham số:
//   - version: phiên bản bí mật Agent nói tới, lớn hơn 0.
//   - stored:  true là báo đã lưu, false là báo mất.
//
// Trả thay đổi cần ghi, rỗng khi đã ghi từ trước. Lỗi là FAILED_PRECONDITION: SECRET_VERSION_MISMATCH khi phiên bản đó không
// phải cái đang dùng hay đang chờ, SECRET_NOT_OFFERED khi phiên này chưa từng được giao nó, SECRET_NOT_STORED khi báo mất một
// bí mật chưa từng xác nhận, SECRET_LOST khi báo đã lưu một bí mật đã báo mất.
func (d uninstallDelivery) assess(version int64, stored bool) (secretChange, error) {
	offered := d.offered.Valid && d.offered.Int64 == version
	switch {
	case d.waiting != nil && version == d.waiting.version:
		switch {
		case !stored:
			return secretChange{}, uninstallDeliveryError(codes.FailedPrecondition, "SECRET_NOT_STORED")
		case !offered:
			return secretChange{}, uninstallDeliveryError(codes.FailedPrecondition, "SECRET_NOT_OFFERED")
		}
		return secretChange{action: "agent.uninstall_secret.stored", update: promoteSecret, args: []any{version}}, nil
	case version != d.current.version:
		return secretChange{}, uninstallDeliveryError(codes.FailedPrecondition, "SECRET_VERSION_MISMATCH")
	case stored:
		// Agent bản cũ không nghe trả lời giữa phiên, nên với nó báo đã lưu sau khi báo mất vẫn là một báo cáo lặp như trước.
		if d.lostAt.Valid && d.knowsCodes() {
			return secretChange{}, uninstallDeliveryError(codes.FailedPrecondition, "SECRET_LOST")
		}
		// STORED lặp không ghi đè thời điểm cũ, kể cả sau khi đã báo LOST.
		if d.storedAt.Valid {
			return secretChange{}, nil
		}
		if !offered {
			return secretChange{}, uninstallDeliveryError(codes.FailedPrecondition, "SECRET_NOT_OFFERED")
		}
		return secretChange{action: "agent.uninstall_secret.stored", update: markSecretStored}, nil
	case d.lostAt.Valid:
		return secretChange{}, nil
	case !d.storedAt.Valid:
		return secretChange{}, uninstallDeliveryError(codes.FailedPrecondition, "SECRET_NOT_STORED")
	default:
		return secretChange{action: "agent.uninstall_secret.lost", update: markSecretLost}, nil
	}
}

// lockUninstallDelivery khoá Agent, xác nhận ref là phiên hiện hành của
// gatewayID rồi đọc trạng thái bí mật. tx giữ các khoá tới commit hoặc rollback.
// Trả trạng thái cấp phát, hoặc lý do đã xác nhận khiến phiên không được
// cấp/báo cáo: các mã của lockCurrentSession, rồi FAILED_PRECONDITION
// UNSUPPORTED khi Agent chưa hỗ trợ mã gỡ. Lỗi database trả UNAVAILABLE.
func (s *service) lockUninstallDelivery(ctx context.Context, tx *sql.Tx, ref *am.SessionRef, gatewayID string) (uninstallDelivery, error) {
	session, err := lockCurrentSession(ctx, tx, ref, gatewayID)
	d := uninstallDelivery{agentID: session.agentID, sessionID: session.sessionID, now: session.now}
	if _, denied := status.FromError(err); err != nil && denied {
		return d, err // Đã có mã và reason cho Gateway.
	}
	if err != nil {
		return d, uninstallUnavailable(ctx, s)
	}
	var (
		supports       bool
		waitingVersion sql.NullInt64 // NULL khi không có lần cấp lại nào đang chờ.
		waiting        deliverable
	)
	// Agent đang bị khoá và phiên còn hiện hành, nên hai dòng đầu chắc chắn có. Cấp lại bí mật cũng khoá Agent, nên dòng thứ ba
	// không đổi được trong lúc này.
	if err := tx.QueryRowContext(ctx, `
		SELECT a.uninstall_secret_version, a.uninstall_secret_enc, a.uninstall_secret_key_version,
		       a.uninstall_secret_stored_at, a.uninstall_secret_lost_at,
		       s.supports_uninstall_secret, s.uninstall_secret_offered_version, s.uninstall_code_version,
		       r.secret_version, r.secret_enc, r.key_version
		FROM agent a JOIN agent_session s USING (agent_id) LEFT JOIN agent_secret_rotation r USING (agent_id)
		WHERE a.agent_id = $1 AND s.session_id = $2`, session.agentID, session.sessionID).
		Scan(&d.current.version, &d.current.encrypted, &d.current.keyVersion, &d.storedAt, &d.lostAt, &supports, &d.offered, &d.codeVersion,
			&waitingVersion, &waiting.encrypted, &waiting.keyVersion); err != nil {
		return d, uninstallUnavailable(ctx, s)
	}
	if !supports {
		return d, uninstallDeliveryError(codes.FailedPrecondition, "UNSUPPORTED")
	}
	if waitingVersion.Valid && d.knowsCodes() {
		waiting.version = waitingVersion.Int64
		d.waiting = &waiting
	}
	return d, nil
}

// event tạo kiểm toán từ Agent đã kiểm, giờ DB và action cố định, không
// mang giá trị bí mật hay dữ liệu tự khai của frame.
func (d uninstallDelivery) event(action string) audit.Event {
	return audit.Event{
		OccurredAt: d.now, EventType: action, Action: action, ActorType: "agent",
		ActorID: d.agentID.String(), AgentID: d.agentID, ObjectType: "agent",
		ObjectID: d.agentID.String(), Outcome: "success", RequestID: uuid.New(),
	}
}

// uninstallDeliveryError trả reason cấu trúc để Gateway nhận biết được phiên
// đã bị thay hoặc thu hồi. Mã và reason đều do Agent Management chọn.
func uninstallDeliveryError(code codes.Code, reason string) error {
	return rpcerr.New(code, agentmanagementcontract.Domain, reason, "không xử lý được trạng thái mã gỡ")
}

// uninstallUnavailable báo lỗi vận hành đã lọc. Không in lỗi SQL vì lỗi
// PostgreSQL có thể mang các cột từ hàng cấp phát.
func uninstallUnavailable(ctx context.Context, s *service) error {
	s.opts.Log.ErrorContext(ctx, "đường cấp bí mật mã gỡ tạm thời không sẵn sàng")
	return uninstallDeliveryError(codes.Unavailable, agentmanagementcontract.ServiceUnavailable)
}
