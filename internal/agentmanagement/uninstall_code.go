package agentmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uninstallcodecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Lấy mã gỡ và cấp lại bí mật mã gỡ (LLD 9.7 mục 4.4, 6.2). Mã gỡ là chuỗi 16 ký tự tính từ bí mật riêng của một bản cài;
// người ở tại Máy gõ nó để gỡ Agent khi không có mạng. Ai có mã là gỡ được, nên mã được giữ như một mật khẩu có hạn.

// uninstallStanding là tình trạng bí mật mã gỡ của một bản cài, đọc sau khi đã giữ khoá.
type uninstallStanding struct {
	version      int64          // Phiên bản bí mật server đang dùng để tính mã.
	encrypted    []byte         // Bí mật đó, còn mã hoá.
	keyVersion   sql.NullString // Khoá đã mã hoá nó; NULL là hồ sơ cũ chưa được cấp bí mật.
	availability string         // Lấy được mã không, và vì sao không: một trong contract.Code*.
	endedReason  string         // Vì sao bản cài không nối về được nữa; rỗng khi còn nối về được.
}

// codeAvailability xét lấy được mã gỡ của một bản cài không, theo đúng thứ tự bảng ở LLD 9.7 mục 4.4. Trang Máy và lời gọi
// lấy mã cùng dùng nó, để trang không mời bấm một nút chắc chắn bị từ chối.
//
// Tham số:
//   - codeVersion: phiên bản mã gỡ Agent khai biết kiểm ở phiên gần nhất, 0 là chưa biết.
//   - stored:      Agent từng xác nhận đã lưu bí mật.
//   - lost:        Agent đã báo mất bí mật server đang dùng.
func codeAvailability(codeVersion int, stored, lost bool) string {
	switch {
	case codeVersion < uninstallcodecontract.Version:
		return contract.CodeUnsupported
	case !stored:
		return contract.CodeNotStored
	case lost:
		return contract.CodeLost
	default:
		return contract.CodeAvailable
	}
}

// availabilityRefusal đổi lý do chưa lấy được mã thành lỗi FAILED_PRECONDITION; nil khi lấy được.
func availabilityRefusal(availability string) error {
	switch availability {
	case contract.CodeUnsupported:
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.AgentUnsupported, "Agent bản này chưa gỡ được bằng mã.")
	case contract.CodeNotStored:
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.UninstallSecretNotStored, "Agent chưa xác nhận đã lưu bí mật mã gỡ.")
	case contract.CodeLost:
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.UninstallSecretLost, "Agent đã báo mất bí mật mã gỡ.")
	default:
		return nil
	}
}

// readUninstallStanding đọc tình trạng bí mật của bản cài agentID trong tx đã giữ khoá của nó. Câu riêng sau câu khoá: gộp làm
// một thì phần đọc chứng chỉ dùng ảnh chụp từ trước lúc chờ khoá. Trả lỗi database.
func readUninstallStanding(ctx context.Context, tx *sql.Tx, agentID uuid.UUID) (uninstallStanding, error) {
	var (
		s            uninstallStanding
		codeVersion  int
		stored, lost bool
	)
	if err := tx.QueryRowContext(ctx, `
		SELECT a.uninstall_secret_version, a.uninstall_secret_enc, a.uninstall_secret_key_version, a.uninstall_code_version,
		       a.uninstall_secret_stored_at IS NOT NULL, a.uninstall_secret_lost_at IS NOT NULL, `+agentEndedReason+`
		FROM agent a`+agentValidCertificate+` WHERE a.agent_id = $1`, agentID).
		Scan(&s.version, &s.encrypted, &s.keyVersion, &codeVersion, &stored, &lost, &s.endedReason); err != nil {
		return uninstallStanding{}, fmt.Errorf("đọc tình trạng bí mật mã gỡ: %w", err)
	}
	s.availability = codeAvailability(codeVersion, stored, lost)
	return s, nil
}

// uninstallCall là một yêu cầu lấy mã hoặc cấp lại bí mật đã qua bước kiểm vai trò và khuôn dạng.
type uninstallCall struct {
	scope    adminScope      // Phạm vi nhóm của người gọi.
	event    audit.Event     // Bản ghi kiểm toán thành công, đã có người thực hiện, hành động và đối tượng.
	target   lifecycleTarget // Máy và bản cài trong đường dẫn.
	username string          // Tên đăng nhập, lưu cùng hồ sơ để trang không phải hỏi Identity & Access.
	reason   string          // Lý do đã cắt khoảng trắng, một dòng 1–500 ký tự (Đ2).
}

// checkUninstallCall kiểm phần chung của hai lời gọi trước khi mở giao dịch. Lần bị từ chối được ghi kiểm toán, trừ khi chính
// actor sai khuôn: lúc đó không biết ghi cho ai.
//
// Tham số:
//   - actor:              người dùng, vai trò và phạm vi do Identity & Access cấp, API Gateway chuyển sang.
//   - machineID, agentID: hai ID trong đường dẫn, chưa kiểm.
//   - reason:             lý do người dùng nhập, chưa kiểm.
//   - action:             tên hành động kiểm toán, một hằng contract.Audit*.
//
// Trả PERMISSION_DENIED FORBIDDEN khi sai vai trò, INVALID_ARGUMENT INVALID_REQUEST khi ID hay lý do sai khuôn.
func (s *lifecycleService) checkUninstallCall(ctx context.Context, actor *am.AdminActor, machineID, agentID, reason, action string) (uninstallCall, error) {
	scope, event, err := authorizeAgentActor(ctx, actor)
	if err != nil {
		return uninstallCall{}, err
	}
	call := uninstallCall{scope: scope, event: operationEvent(event, action, "agent", ""), username: actor.GetUsername()}
	if id, err := parseMachineID(agentID); err == nil {
		call.event.ObjectID = id.String() // Chỉ ID đúng khuôn mới vào kiểm toán.
	}
	if !slices.Contains(lifecycleWriters, actor.GetRole()) {
		return uninstallCall{}, s.refuse(ctx, call.event, adminForbidden())
	}
	if call.target, err = parseLifecycleTarget(machineID, agentID); err != nil {
		return uninstallCall{}, s.refuse(ctx, call.event, err)
	}
	var ok bool
	if call.reason, ok = contract.CleanLifecycleReason(reason); !ok {
		return uninstallCall{}, s.refuse(ctx, call.event, adminInvalid())
	}
	return call, nil
}

// lockUninstallTarget khoá Máy và bản cài của call rồi kiểm phạm vi nhóm.
//
// Trả tình trạng bí mật và giờ PostgreSQL đọc sau khi có khoá. refusal khác nil khi không có cặp Máy và bản cài đó
// (NOT_FOUND) hoặc nhóm hiện tại của bản cài ngoài phạm vi (FORBIDDEN); err là lỗi database.
func lockUninstallTarget(ctx context.Context, tx *sql.Tx, call uninstallCall) (standing uninstallStanding, now time.Time, refusal, err error) {
	groupID, _, now, err := lockInstallation(ctx, tx, call.target)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return standing, now, adminNotFound(), nil
	case err != nil:
		return standing, now, nil, fmt.Errorf("khoá bản cài: %w", err)
	case !call.scope.contains(groupID):
		return standing, now, adminForbidden(), nil
	}
	standing, err = readUninstallStanding(ctx, tx, call.target.agentID)
	return standing, now, nil, err
}

// writeAudit ghi event kèm details trong tx. Trả lỗi khi kho kiểm toán từ chối; bên gọi phải bỏ cả giao dịch.
func (s *lifecycleService) writeAudit(ctx context.Context, tx *sql.Tx, event audit.Event, details any) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("đóng gói bằng chứng kiểm toán: %w", err)
	}
	event.Details = raw
	return s.audit.Write(ctx, tx, event)
}

// uninstallCodeDetails là phần details của dòng kiểm toán agent.uninstall_code.issue. Không có mã, và cũng không thêm trường
// nào từ đó suy ra được mã.
type uninstallCodeDetails struct {
	Reason    string    `json:"reason"`     // Lý do người lấy mã nhập.
	ExpiresAt time.Time `json:"expires_at"` // Giờ hết hạn ghi trong mã.
}

// secretRotationDetails là phần details của dòng kiểm toán agent.uninstall_secret.rotate.
type secretRotationDetails struct {
	Reason        string `json:"reason"`         // Lý do người cấp lại nhập.
	SecretVersion int64  `json:"secret_version"` // Phiên bản đang chờ Agent nhận.
}

// IssueUninstallCode cấp một mã gỡ cho một bản cài, kể cả bản đã kết thúc hay bị thu hồi (LLD 9.7 mục 4.4, Q23): phần mềm vẫn
// còn trên Máy đó và vẫn cần mã để gỡ. Mỗi lần gọi thành công là một dòng hồ sơ, không giữ mã.
//
// Lỗi:
//   - PERMISSION_DENIED FORBIDDEN: không phải Administrator, hoặc bản cài ngoài phạm vi nhóm;
//   - INVALID_ARGUMENT INVALID_REQUEST: ID sai dạng, lý do sai khuôn, hạn ngoài 1 giờ–7 ngày;
//   - NOT_FOUND: không có cặp Máy và bản cài này;
//   - FAILED_PRECONDITION AGENT_UNSUPPORTED, UNINSTALL_SECRET_NOT_STORED, UNINSTALL_SECRET_LOST: xem codeAvailability;
//   - UNAVAILABLE: kho hoặc kiểm toán không ghi được, hoặc không mở được bí mật. Khi đó không ai nhận được mã.
func (s *lifecycleService) IssueUninstallCode(ctx context.Context, req *am.IssueUninstallCodeRequest) (*am.IssueUninstallCodeResponse, error) {
	call, err := s.checkUninstallCall(ctx, req.GetActor(), req.GetMachineId(), req.GetAgentId(), req.GetReason(), contract.AuditUninstallCodeIssue)
	if err != nil {
		return nil, err
	}
	// So bằng giây trước khi nhân: một số rất lớn nhân với time.Second bị tràn và có thể rơi vào khoảng hợp lệ.
	seconds := req.GetExpiresInSeconds()
	if seconds < int64(uninstallcodecontract.MinTTL/time.Second) || seconds > int64(uninstallcodecontract.MaxTTL/time.Second) {
		return nil, s.refuse(ctx, call.event, adminInvalid())
	}
	out, refusal, err := s.issueCode(ctx, call, time.Duration(seconds)*time.Second)
	if err != nil {
		return nil, s.unavailable(ctx, "cấp mã gỡ", err)
	}
	if refusal != nil {
		return nil, s.refuse(ctx, call.event, refusal)
	}
	return out, nil
}

// issueCode tính mã, ghi hồ sơ và kiểm toán trong một giao dịch. Mã tính trước khi commit, nên bí mật không mở được thì không
// có hồ sơ của một mã chưa ai nhận; và chỉ trả sau khi commit, nên không có mã nào ở ngoài mà thiếu hồ sơ.
//
// Tham số:
//   - call: yêu cầu đã kiểm.
//   - ttl:  hạn dùng, từ uninstallcodecontract.MinTTL tới MaxTTL.
//
// Trả refusal khi không được cấp, err khi kho, kiểm toán hay việc mở bí mật lỗi. Cả hai đều không kèm mã.
func (s *lifecycleService) issueCode(ctx context.Context, call uninstallCall, ttl time.Duration) (out *am.IssueUninstallCodeResponse, refusal, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	standing, now, refusal, err := lockUninstallTarget(ctx, tx, call)
	if refusal != nil || err != nil {
		return nil, refusal, err
	}
	if refusal := availabilityRefusal(standing.availability); refusal != nil {
		return nil, refusal, nil
	}
	expiresAt := uninstallcodecontract.ExpiresAt(now, ttl)
	code, err := s.computeCode(call.target.agentID, standing, expiresAt)
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_uninstall_code (code_id, agent_id, issued_at, expires_at, secret_version, reason, issued_by, issued_by_name)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7)`,
		call.target.agentID, now, expiresAt, standing.version, call.reason, call.event.ActorID, call.username); err != nil {
		return nil, nil, fmt.Errorf("ghi hồ sơ cấp mã: %w", err)
	}
	call.event.OccurredAt = now
	if err := s.writeAudit(ctx, tx, call.event, uninstallCodeDetails{Reason: call.reason, ExpiresAt: expiresAt}); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit hồ sơ cấp mã: %w", err)
	}
	return &am.IssueUninstallCodeResponse{Code: code, Record: &am.UninstallCodeRecord{
		IssuedAt: timestamppb.New(now), ExpiresAt: timestamppb.New(expiresAt),
		IssuedByName: call.username, Reason: call.reason,
		Status: contract.CodeUsable, // Vừa cấp bằng bí mật hiện tại, sau mọi lần Cấp lại đã commit.
	}}, nil, nil
}

// computeCode mở bí mật hiện tại của bản cài agentID rồi tính mã hết hạn lúc expiresAt. Bí mật dạng rõ bị xoá khỏi bộ nhớ ở mọi
// nhánh. Trả lỗi khi thiếu khoá mã hoá hoặc blob không xác thực; lỗi không chứa bí mật.
func (s *lifecycleService) computeCode(agentID uuid.UUID, standing uninstallStanding, expiresAt time.Time) (string, error) {
	secret, err := s.secrets.open(agentID, standing.keyVersion.String, standing.encrypted)
	if err != nil {
		return "", fmt.Errorf("mở bí mật mã gỡ: %w", err)
	}
	defer clear(secret)
	return uninstallcodecontract.New(secret, agentID, expiresAt)
}

// RotateUninstallSecret sinh bí mật mới chờ Agent nhận, và huỷ mọi mã đã cấp của bản cài (LLD 9.7 mục 6.2 bước 1, 2). Mã vẫn
// tính theo bí mật cũ tới khi Agent xác nhận đã lưu cái mới (Đ6).
//
// Lỗi như IssueUninstallCode, trừ hai chỗ: AGENT_ENDED kèm contract.EndedReasonKey khi bản cài không nối về được nữa, vì không
// còn đường nào đưa bí mật mới xuống; và báo mất bí mật không phải lỗi, vì đó chính là lúc cần cấp lại.
func (s *lifecycleService) RotateUninstallSecret(ctx context.Context, req *am.RotateUninstallSecretRequest) (*am.RotateUninstallSecretResponse, error) {
	call, err := s.checkUninstallCall(ctx, req.GetActor(), req.GetMachineId(), req.GetAgentId(), req.GetReason(), contract.AuditUninstallSecretRotate)
	if err != nil {
		return nil, err
	}
	out, refusal, err := s.rotateSecret(ctx, call)
	if err != nil {
		return nil, s.unavailable(ctx, "cấp lại bí mật mã gỡ", err)
	}
	if refusal != nil {
		return nil, s.refuse(ctx, call.event, refusal)
	}
	// Phát cả khi bấm lại: người ta bấm lại vì Máy chưa nhận, nên giao lại ngay thay vì chờ hết một giờ. Mất thông báo thì lần
	// đối chiếu 60 giây của Gateway bù.
	publishAgentDownlink(ctx, s.downlink, s.log, call.target.agentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_UNINSTALL_SECRET_CHANGED)
	return out, nil
}

// rotateRefusal trả lỗi khi bản cài không cấp lại bí mật được, nil khi được.
func rotateRefusal(standing uninstallStanding) error {
	switch {
	case standing.endedReason != "":
		return rpcerr.NewMetadata(codes.FailedPrecondition, contract.Domain, contract.AgentEnded, "Bản cài không nối về được nữa.",
			map[string]string{contract.EndedReasonKey: standing.endedReason})
	case standing.availability == contract.CodeLost:
		return nil
	default:
		return availabilityRefusal(standing.availability)
	}
}

// rotateSecret ghi bí mật chờ giao, dời mốc huỷ mã và ghi kiểm toán trong một giao dịch.
//
// Đang có một lần chờ thì giữ nguyên bí mật đó: Agent có thể đã nhận và sắp báo lưu xong, đổi lúc này là hai bên giữ hai bí mật
// khác nhau dưới cùng một yêu cầu. Mốc huỷ mã vẫn dời, vì người bấm lần hai muốn huỷ cả những mã vừa lấy trong lúc chờ. Ngoại
// lệ: bí mật đang chờ không mở được nữa vì khoá mã hoá đã mất. Nó không bao giờ giao được, nên giữ lại thì bản cài kẹt mãi.
//
// Trả refusal khi không cấp lại được, err khi kho, kiểm toán hay việc sinh bí mật lỗi; khi đó không có gì đổi.
func (s *lifecycleService) rotateSecret(ctx context.Context, call uninstallCall) (out *am.RotateUninstallSecretResponse, refusal, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	standing, now, refusal, err := lockUninstallTarget(ctx, tx, call)
	if refusal != nil || err != nil {
		return nil, refusal, err
	}
	if refusal := rotateRefusal(standing); refusal != nil {
		return nil, refusal, nil
	}
	version, rotation, err := s.waitingRotation(ctx, tx, call.target.agentID)
	if err != nil {
		return nil, nil, err
	}
	existing := rotation != nil
	if !existing {
		// version lúc này là số của bí mật chờ vừa bỏ, hoặc 0.
		if version, err = s.startRotation(ctx, tx, call, version, now); err != nil {
			return nil, nil, err
		}
		rotation = &am.SecretRotation{RequestedAt: timestamppb.New(now), RequestedByName: call.username, Reason: call.reason}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent SET uninstall_codes_valid_from = $2 WHERE agent_id = $1`, call.target.agentID, now); err != nil {
		return nil, nil, fmt.Errorf("dời mốc huỷ mã gỡ: %w", err)
	}
	call.event.OccurredAt = now
	if err := s.writeAudit(ctx, tx, call.event, secretRotationDetails{Reason: call.reason, SecretVersion: version}); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit cấp lại bí mật: %w", err)
	}
	return &am.RotateUninstallSecretResponse{Rotation: rotation, Existing: existing}, nil, nil
}

// waitingRotation đọc lần cấp lại đang chờ Agent của bản cài agentID, và bỏ nó nếu bí mật không mở được nữa.
//
// Trả rotation nil khi không còn lần nào đang chờ; version khi đó là số của bí mật vừa bỏ, hoặc 0 khi vốn không có. Lỗi là lỗi
// database.
func (s *lifecycleService) waitingRotation(ctx context.Context, tx *sql.Tx, agentID uuid.UUID) (version int64, rotation *am.SecretRotation, err error) {
	var requestedAt time.Time
	var encrypted []byte
	var keyVersion string
	rotation = &am.SecretRotation{}
	err = tx.QueryRowContext(ctx, `
		SELECT secret_version, secret_enc, key_version, requested_at, requested_by_name, reason FROM agent_secret_rotation WHERE agent_id = $1`, agentID).
		Scan(&version, &encrypted, &keyVersion, &requestedAt, &rotation.RequestedByName, &rotation.Reason)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, fmt.Errorf("đọc bí mật đang chờ giao: %w", err)
	}
	secret, err := s.secrets.open(agentID, keyVersion, encrypted)
	clear(secret) // Chỉ cần biết có mở được không.
	if err != nil {
		s.log.WarnContext(ctx, "bí mật mã gỡ đang chờ không mở được, thay bằng bí mật mới", "agent_id", agentID, "key_version", keyVersion, "err", err)
		if _, err := tx.ExecContext(ctx, `DELETE FROM agent_secret_rotation WHERE agent_id = $1`, agentID); err != nil {
			return 0, nil, fmt.Errorf("bỏ bí mật đang chờ không mở được: %w", err)
		}
		return version, nil, nil
	}
	rotation.RequestedAt = timestamppb.New(requestedAt)
	return version, rotation, nil
}

// startRotation sinh bí mật mới, mã hoá và lưu cạnh bí mật đang dùng.
//
// Tham số:
//   - dropped: số của bí mật chờ vừa bỏ, hoặc 0. Agent có thể đã lưu nó mà chưa kịp báo, nên số đó không được dùng lại.
//   - now:     giờ PostgreSQL đọc sau khi có khoá.
//
// Trả phiên bản của nó: số lớn hơn giữa "số đã dùng cộng 1" và giờ PostgreSQL tính bằng mili giây. Chỉ cộng 1 thì sau một lần
// khôi phục database, server cấp lại đúng số đã dùng cho một bí mật khác; Agent chỉ so số khi mở phiên, nên hai bên giữ hai bí
// mật khác nhau mà không ai biết. Lỗi là lỗi sinh bí mật hoặc database.
func (s *lifecycleService) startRotation(ctx context.Context, tx *sql.Tx, call uninstallCall, dropped int64, now time.Time) (version int64, err error) {
	encrypted, keyVersion, err := s.secrets.issue(call.target.agentID)
	if err != nil {
		return 0, err
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO agent_secret_rotation (agent_id, secret_version, secret_enc, key_version, reason, requested_at, requested_by, requested_by_name)
		SELECT agent_id, GREATEST(uninstall_secret_version + 1, $8::bigint + 1, floor(extract(epoch FROM $2::timestamptz) * 1000)::bigint),
		       $3::bytea, $4::text, $5::text, $2::timestamptz, $6::uuid, $7::text
		FROM agent WHERE agent_id = $1 RETURNING secret_version`,
		call.target.agentID, now, encrypted, keyVersion, call.reason, call.event.ActorID, call.username, dropped).Scan(&version); err != nil {
		return 0, fmt.Errorf("lưu bí mật chờ giao: %w", err)
	}
	return version, nil
}
