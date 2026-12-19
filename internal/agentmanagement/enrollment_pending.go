package agentmanagement

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// committedEnrollOutcome mang status nghiệp vụ chỉ được trả sau khi commit
// yêu cầu chờ hoặc quyết định hết hạn. Lỗi ghi DB không dùng kiểu này.
type committedEnrollOutcome struct{ error }

// ClassifyEnrollment tra hồ sơ đang chờ cho Gateway đã xác thực mTLS.
// req mang Enroll nguyên văn. Trả ID nội bộ khi khớp install ID, khoá từ
// CSR đã kiểm chữ ký và token gốc. Không khớp trả rỗng, lỗi DB trả INTERNAL.
func (s *service) ClassifyEnrollment(ctx context.Context, req *amv1.ClassifyEnrollmentRequest) (*amv1.ClassifyEnrollmentResponse, error) {
	result := &amv1.ClassifyEnrollmentResponse{}
	in, err := checkEnrollment(req.GetRequest())
	if err != nil {
		return result, nil // Yêu cầu sai vẫn phải qua hạn mức IP tại Gateway.
	}
	var requestID uuid.UUID
	var keyHash, tokenHash []byte
	err = s.db.QueryRowContext(ctx, `
		SELECT r.request_id, r.public_key_sha256, t.token_hash
		FROM enrollment_request r JOIN enrollment_token t USING (token_id)
		WHERE r.install_id = $1 AND r.status = 'pending' AND r.expires_at > clock_timestamp()`,
		in.installID).Scan(&requestID, &keyHash, &tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "Agent Management không phân loại được Enroll")
	}
	if subtle.ConstantTimeCompare(keyHash, in.pubHash)&subtle.ConstantTimeCompare(tokenHash, in.tokenHash) == 1 {
		result.PendingRequestId = requestID.String() // Chỉ lưu tại Gateway cho lần chuyển Enroll này.
	}
	return result, nil
}

// createPendingEnrollment lưu bản cài in nhắm đúng Agent của Máy đã khoá.
// token đã qua kiểm lượt, giờ tạo lấy sau khoá token. Trả kết quả chờ cần
// commit, hoặc lỗi ghi hồ sơ hay kiểm toán cần rollback.
func (s *service) createPendingEnrollment(ctx context.Context, tx *sql.Tx, in checkedEnroll, token enrollToken, machineID, targetID, targetGroup uuid.UUID) error {
	requestID := uuid.New()
	expires := token.now.Add(24 * time.Hour)
	_, err := tx.ExecContext(ctx, `
		INSERT INTO enrollment_request (
			request_id, machine_id, target_agent_id, target_group_id, incoming_group_id, token_id,
			install_id, public_key_sha256, public_key_der, hostname, os_version, agent_version,
			created_at, expires_at, next_poll_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		requestID, machineID, targetID, targetGroup, token.group, token.id,
		in.installID, in.pubHash, in.pubDER, in.host.GetHostname(), in.host.GetOsVersion(), in.host.GetAgentVersion(),
		token.now, expires, token.now.Add(pendingPollDelay(token.now, token.now)))
	if err != nil {
		return fmt.Errorf("ghi hồ sơ đăng ký: %w", err)
	}
	event := operationEvent(audit.Event{
		OccurredAt: token.now,   // Mốc hồ sơ đã lấy từ PostgreSQL.
		ActorType:  "anonymous", // Enroll chưa có danh tính Agent.
		ActorIP:    in.peerIP,   // IP quan sát tại Gateway.
		RequestID:  uuid.New(),  // ID riêng cho lần tạo yêu cầu.
	}, "enrollment_request.create", "enrollment_request", requestID.String())
	if err := s.opts.Audit.Write(ctx, tx, event); err != nil {
		return err
	}
	return &committedEnrollOutcome{pendingEnrollStatus(token.now, token.now, expires)}
}

// retryPendingEnrollment tìm hồ sơ theo install ID của in đã khoá. Nếu
// pendingID do Gateway phân loại, chỉ chấp nhận đúng hồ sơ đó. Khoá Máy rồi
// khoá hồ sơ để đọc quyết định đã commit hoặc ghi nhịp hỏi. Trả kết quả đã
// cấp, status, lỗi hạ tầng, hoặc nil nếu lượt thường chưa có hồ sơ.
func (s *service) retryPendingEnrollment(ctx context.Context, tx *sql.Tx, in checkedEnroll, pendingID uuid.UUID) (*enroll.EnrollResponse, error) {
	var requestID, machineID uuid.UUID
	err := tx.QueryRowContext(ctx, `
		SELECT request_id, machine_id FROM enrollment_request
		WHERE install_id = $1 AND ($2::uuid IS NULL OR request_id = $2)
		ORDER BY (status = 'pending') DESC, created_at DESC, request_id LIMIT 1`,
		in.installID, uuid.NullUUID{UUID: pendingID, Valid: pendingID != uuid.Nil}).
		Scan(&requestID, &machineID)
	if errors.Is(err, sql.ErrNoRows) {
		if pendingID != uuid.Nil {
			return nil, enrollcontract.Error(codes.FailedPrecondition, enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_STALE, "hồ sơ đăng ký không còn khớp")
		}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tìm hồ sơ đăng ký: %w", err)
	}
	if err := lockMachine(ctx, tx, machineID); err != nil {
		return nil, fmt.Errorf("khoá Máy khi hỏi trạng thái: %w", err)
	}
	var keyHash, tokenHash []byte
	var state string
	var created, expires, nextPoll time.Time
	var issuedAgentID uuid.NullUUID
	var tokenFailure sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT r.public_key_sha256, t.token_hash, r.status, r.created_at, r.expires_at,
		       r.next_poll_at, r.issued_agent_id, r.token_failure_reason
		FROM enrollment_request r JOIN enrollment_token t USING (token_id)
		WHERE r.request_id = $1 FOR UPDATE OF r`, requestID).
		Scan(&keyHash, &tokenHash, &state, &created, &expires, &nextPoll, &issuedAgentID, &tokenFailure)
	if err != nil {
		return nil, fmt.Errorf("đọc hồ sơ đăng ký: %w", err)
	}
	if subtle.ConstantTimeCompare(keyHash, in.pubHash) != 1 {
		return nil, enrollcontract.Error(codes.AlreadyExists, enroll.EnrollErrorReason_ENROLL_ERROR_REASON_INSTALL_ID_CONFLICT, "install_id đã có hồ sơ với khoá khác")
	}
	if subtle.ConstantTimeCompare(tokenHash, in.tokenHash) != 1 {
		return nil, invalidEnrollToken()
	}
	switch state {
	case "approved":
		return readEnrolledAgent(ctx, tx, in, issuedAgentID.UUID, machineID) // Đọc đúng bản cài do hồ sơ này cấp.
	case "token_unusable":
		return nil, pendingTokenError(tokenFailure.String)
	case "rejected":
		return nil, enrollcontract.Error(codes.PermissionDenied, enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_REJECTED, "Administrator đã từ chối yêu cầu đăng ký")
	case "expired":
		return nil, expiredEnrollStatus()
	case "stale":
		return nil, enrollcontract.Error(codes.FailedPrecondition, enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_STALE, "Agent cần thay đã đổi, hãy đăng ký mới")
	case "pending":
		var now time.Time
		if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return nil, fmt.Errorf("đọc giờ hỏi trạng thái: %w", err)
		}
		if !now.Before(expires) {
			if err := expireEnrollmentRequest(ctx, tx, s.opts.Audit, requestID, now); err != nil {
				return nil, err
			}
			return nil, &committedEnrollOutcome{expiredEnrollStatus()}
		}
		if now.Before(nextPoll) {
			return nil, enrollcontract.RetryError(codes.ResourceExhausted, enroll.EnrollErrorReason_ENROLL_ERROR_REASON_RATE_LIMITED,
				"chưa tới lượt hỏi trạng thái đăng ký", nextPoll.Sub(now))
		}
		if _, err := tx.ExecContext(ctx, `UPDATE enrollment_request SET next_poll_at = $2 WHERE request_id = $1`,
			requestID, now.Add(pendingPollDelay(created, now))); err != nil {
			return nil, fmt.Errorf("ghi mốc hỏi hồ sơ đăng ký: %w", err)
		}
		return nil, &committedEnrollOutcome{pendingEnrollStatus(created, now, expires)}
	default:
		return nil, errors.New("trạng thái hồ sơ đăng ký chưa được hỗ trợ")
	}
}

// expireEnrollmentRequest đóng hồ sơ requestID đã khoá theo giờ db now.
// Trả lỗi nếu cập nhật hoặc audit không thành công, để bên gọi rollback.
func expireEnrollmentRequest(ctx context.Context, tx *sql.Tx, recorder *audit.Recorder, requestID uuid.UUID, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE enrollment_request SET status = 'expired', decided_at = $2 WHERE request_id = $1`, requestID, now); err != nil {
		return fmt.Errorf("ghi hồ sơ hết hạn: %w", err)
	}
	event := operationEvent(audit.Event{
		OccurredAt: now,                  // Giờ ghi quyết định hệ thống.
		ActorType:  "system",             // Tự hết hạn theo thời gian, không do Administrator.
		ActorID:    mtls.AgentManagement, // Dịch vụ xác định hạn là bên ghi quyết định.
		RequestID:  uuid.New(),           // Nối bằng chứng với lần ghi quyết định.
	}, "enrollment_request.expire", "enrollment_request", requestID.String())
	return recorder.Write(ctx, tx, event)
}

// expiredEnrollStatus yêu cầu bản cài dừng hỏi và bắt đầu đăng ký mới.
func expiredEnrollStatus() error {
	return enrollcontract.Error(codes.FailedPrecondition, enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_EXPIRED, "hồ sơ đăng ký hết hạn, hãy đăng ký mới")
}

// pendingTokenError trả lại kết quả token đã lưu khi Administrator duyệt.
// reason đến từ ràng buộc trong DB và giữ nguyên mã gRPC của token.
func pendingTokenError(reason string) error {
	switch reason {
	case "TOKEN_INVALID":
		return invalidEnrollToken()
	case "TOKEN_EXPIRED":
		return enrollcontract.Error(codes.PermissionDenied, enroll.EnrollErrorReason_ENROLL_ERROR_REASON_TOKEN_EXPIRED, "token đã quá hạn")
	case "TOKEN_EXHAUSTED":
		return enrollcontract.Error(codes.FailedPrecondition, enroll.EnrollErrorReason_ENROLL_ERROR_REASON_TOKEN_EXHAUSTED, "token đã dùng hết lượt")
	default:
		return errors.New("thiếu kết quả token của hồ sơ đăng ký")
	}
}

// pendingPollDelay tính nhịp hỏi từ created đến now theo cùng đồng hồ
// PostgreSQL, dùng cho cả mốc cho phép ở server lẫn RetryInfo gửi Agent.
func pendingPollDelay(created, now time.Time) time.Duration {
	switch age := now.Sub(created); {
	case age >= 5*time.Minute:
		return time.Minute
	case age >= time.Minute:
		return 30 * time.Second
	default:
		return 10 * time.Second
	}
}

// pendingEnrollStatus trả nhịp hỏi tính từ created đến now và hạn expires
// ban đầu theo UTC, để Agent biết khi nào gọi lại và khi nào dừng chờ.
func pendingEnrollStatus(created, now, expires time.Time) error {
	st := status.New(codes.FailedPrecondition, "đăng ký đang chờ Administrator xác nhận")
	withDetails, err := st.WithDetails(
		&errdetails.ErrorInfo{
			Domain:   enrollcontract.Domain, // Phân biệt lỗi từ RPC Enroll.
			Reason:   "APPROVAL_PENDING",    // Mã cố định để Agent tiếp tục hỏi.
			Metadata: map[string]string{"expires_at": expires.UTC().Format(time.RFC3339Nano)},
		},
		&errdetails.RetryInfo{RetryDelay: durationpb.New(pendingPollDelay(created, now))}, // Agent đợi ít nhất khoảng này.
	)
	if err != nil {
		return st.Err()
	}
	return withDetails.Err()
}
