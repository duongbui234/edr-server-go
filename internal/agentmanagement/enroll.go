package agentmanagement

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn" // đọc mã lỗi PostgreSQL (unique_violation)
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
)

// ServerOptions là phần cấu hình của gRPC nội bộ Agent Management.
type ServerOptions struct {
	// AgentCertTTL: hạn chứng chỉ agent cấp lúc Enroll. 04.3 mục 9.7: 10 năm;
	// đặt ngắn hơn để thử chứng chỉ hết hạn (06.11, TS-COM-01–03).
	AgentCertTTL time.Duration
	// Log: logger của service. Không ghi token hay khoá vào đây.
	Log *slog.Logger
}

// NewGRPCServer tạo gRPC server nội bộ của Agent Management, chỉ Agent
// Gateway gọi (06.11, "Protobuf: Agent Gateway ↔ Agent Management"). Server
// có thêm dịch vụ health chuẩn grpc.health.v1, để /readyz của Gateway kiểm
// gọi được Agent Management.
//
// Tham số:
//   - db:   database của Agent Management, đã chạy migration.
//   - ca:   CA nội bộ đã mở, dùng để ký chứng chỉ agent.
//   - opts: hạn chứng chỉ, logger.
//
// Trả server chưa lắng nghe; phía gọi gọi Serve(listener) và Stop/GracefulStop.
func NewGRPCServer(db *sql.DB, ca *CA, opts ServerOptions) *grpc.Server {
	srv := grpc.NewServer()
	amv1.RegisterAgentManagementServiceServer(srv, &service{db: db, ca: ca, opts: opts})
	// Health: server chỉ được tạo sau khi database và CA đã sẵn sàng, nên
	// báo SERVING ngay. Khi dừng, GracefulStop đóng cổng và Gateway thấy lỗi kết nối.
	hs := health.NewServer()
	hs.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, hs)
	return srv
}

// service hiện thực AgentManagementService.
type service struct {
	// Nhúng bản "chưa hiện thực" để RPC thêm vào hợp đồng sau mà service chưa
	// hiện thực trả UNIMPLEMENTED, thay vì không biên dịch được.
	amv1.UnimplementedAgentManagementServiceServer

	// db: database của Agent Management (token, agent, chứng chỉ).
	db *sql.DB
	// ca: CA nội bộ, ký chứng chỉ agent trong Enroll.
	ca *CA
	// opts: hạn chứng chỉ và logger (ServerOptions).
	opts ServerOptions
}

// Enroll đăng ký agent mới theo "Trình tự Enroll" của 06.11, bước 4–5:
// kiểm CSR trước giao dịch, rồi trong một giao dịch kiểm token, trừ lượt,
// chọn agent_id, ký chứng chỉ và lưu agent cùng chứng chỉ.
//
// Tham số:
//   - ctx: hạn chờ do Gateway đặt (5 giây); huỷ thì giao dịch rollback.
//   - req: yêu cầu nguyên văn của agent và IP Gateway thấy.
//
// Trả EnrollResponse có agent_id, chứng chỉ, chuỗi CA. Lỗi (gRPC status kèm
// ErrorInfo domain "enroll.edr", bảng "Mã lỗi và hành vi của agent"):
//   - INVALID_ARGUMENT INVALID_CSR: CSR hỏng, chữ ký sai, khoá khác ECDSA P-384;
//   - PERMISSION_DENIED TOKEN_INVALID: token sai khuôn dạng, không có, đã thu hồi;
//   - PERMISSION_DENIED TOKEN_EXPIRED: token quá hạn;
//   - FAILED_PRECONDITION TOKEN_EXHAUSTED: token hết lượt;
//   - ALREADY_EXISTS INSTALL_ID_CONFLICT: install_id đã có agent chưa kết thúc
//     (Phase 0 chưa trả lại kết quả cũ; việc 1.3);
//   - INVALID_ARGUMENT không ErrorInfo: thiếu yêu cầu hoặc install_id không
//     phải UUID (Gateway đã chặn trước; 06.11 việc mở 14);
//   - INTERNAL: lỗi database, ký; Gateway đổi thành SERVER_UNAVAILABLE.
func (s *service) Enroll(ctx context.Context, req *amv1.EnrollRequest) (*amv1.EnrollResponse, error) {
	r := req.GetRequest()
	if r == nil {
		return nil, status.Error(codes.InvalidArgument, "thiếu yêu cầu Enroll của agent")
	}
	installID, err := uuid.Parse(r.GetInstallId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "install_id không phải UUID")
	}

	// Bước 4, trước giao dịch: CSR hỏng không giữ khoá token và không làm
	// mất lượt (06.11 việc mở 11).
	pub, err := parseAgentCSR(r.GetCsrDer())
	if err != nil {
		return nil, enrollcontract.Error(codes.InvalidArgument, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_INVALID_CSR, err.Error())
	}
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, enrollcontract.Error(codes.InvalidArgument, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_INVALID_CSR, "khoá công khai không mã hoá được")
	}
	// SHA-256 của SubjectPublicKeyInfo, để việc 1.3 so khoá khi gọi lại cùng install_id.
	pubHash := sha256.Sum256(pubDER)

	tokenHash, ok := hashToken(r.GetToken())
	if !ok {
		return nil, enrollcontract.Error(codes.PermissionDenied, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_TOKEN_INVALID, "token không hợp lệ")
	}

	resp, agentID, err := s.enrollTx(ctx, checkedEnroll{
		host:      r.GetHost(),
		installID: installID,
		pub:       pub,
		pubHash:   pubHash[:],
		tokenHash: tokenHash,
	})
	if err != nil {
		// Lỗi đã có status (lỗi nghiệp vụ) thì trả nguyên; lỗi khác là lỗi hạ tầng.
		if _, isStatus := status.FromError(err); isStatus {
			return nil, err
		}
		s.opts.Log.ErrorContext(ctx, "Enroll lỗi", "err", err)
		return nil, status.Error(codes.Internal, "Agent Management không xử lý được Enroll")
	}
	// Không ghi token: lộ log thì lộ token (04.3 mục 9.2, quy tắc).
	s.opts.Log.InfoContext(ctx, "agent đăng ký", "agent_id", agentID, "install_id", installID, "peer_ip", req.GetPeerIp())
	return &amv1.EnrollResponse{Response: resp}, nil
}

// checkedEnroll là yêu cầu Enroll sau các bước kiểm trước giao dịch (06.11,
// "Trình tự Enroll" bước 4): mọi trường đã đúng khuôn dạng, giao dịch chỉ
// còn đối chiếu với database.
type checkedEnroll struct {
	// host: thông tin máy agent tự khai, ghi vào bảng agent để hiển thị.
	host *enrollv1.HostInfo
	// installID: install_id đã kiểm là UUID.
	installID uuid.UUID
	// pub: khoá công khai trong CSR, đã kiểm chữ ký và là ECDSA P-384.
	pub *ecdsa.PublicKey
	// pubHash: SHA-256 của SubjectPublicKeyInfo, để việc 1.3 so khoá khi gọi
	// lại cùng install_id.
	pubHash []byte
	// tokenHash: SHA-256 của token, khoá tra enrollment_token.
	tokenHash []byte
}

// enrollTx là "Giao dịch đăng ký" của 06.11, phần làm ở Phase 0 (bước 3–6,
// 9). Bước 1–2 (khoá và trả lại kết quả theo install_id), 7 (đánh dấu agent
// cũ "đã thay thế") và 8 (kiểm toán) thuộc việc 1.3.
//
// Tham số:
//   - ctx: hạn chờ của lời gọi.
//   - in:  yêu cầu đã kiểm trước giao dịch.
//
// Trả EnrollResponse đã lưu và agent_id. Lỗi nghiệp vụ là gRPC status; lỗi
// database, ký là lỗi thường để Enroll ghi log và che chi tiết.
func (s *service) enrollTx(ctx context.Context, in checkedEnroll) (*enrollv1.EnrollResponse, uuid.UUID, error) {
	// READ COMMITTED (mặc định của PostgreSQL) đủ, vì khoá dòng token bằng
	// FOR UPDATE tuần tự hoá các lần dùng cùng token.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	// Mọi nhánh trả lỗi đều rollback: token không bị trừ lượt, khoá dòng được nhả.
	defer func() { _ = tx.Rollback() }()

	// Bước 3: khoá dòng token. Hai Enroll khác install_id cùng token chờ nhau
	// ở đây, nên không cùng dùng được lượt cuối (04.3 mục 10.2). Hạn so bằng
	// now() của PostgreSQL, cùng đồng hồ lúc tạo token.
	var (
		tokenID, groupID   uuid.UUID
		maxUses, usedCount int
		revoked, expired   bool
	)
	err = tx.QueryRowContext(ctx, `
		SELECT token_id, group_id, max_uses, used_count,
		       revoked_at IS NOT NULL, expires_at <= now()
		FROM enrollment_token WHERE token_hash = $1
		FOR UPDATE`, in.tokenHash).Scan(&tokenID, &groupID, &maxUses, &usedCount, &revoked, &expired)
	switch {
	case errors.Is(err, sql.ErrNoRows) || (err == nil && revoked):
		return nil, uuid.Nil, enrollcontract.Error(codes.PermissionDenied, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_TOKEN_INVALID, "token không hợp lệ")
	case err != nil:
		return nil, uuid.Nil, fmt.Errorf("đọc token: %w", err)
	case expired:
		return nil, uuid.Nil, enrollcontract.Error(codes.PermissionDenied, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_TOKEN_EXPIRED, "token đã quá hạn")
	case usedCount >= maxUses:
		return nil, uuid.Nil, enrollcontract.Error(codes.FailedPrecondition, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_TOKEN_EXHAUSTED, "token đã dùng hết lượt")
	}

	// Bước 4: trừ lượt. CHECK (used_count <= max_uses) của bảng chặn thêm
	// một lớp nếu code trên sai.
	if _, err := tx.ExecContext(ctx, `UPDATE enrollment_token SET used_count = used_count + 1 WHERE token_id = $1`, tokenID); err != nil {
		return nil, uuid.Nil, fmt.Errorf("trừ lượt token: %w", err)
	}

	// Bước 5: chọn agent_id và ký chứng chỉ, trong tiến trình (khoá CA không
	// rời Agent Management).
	agentID, err := uuid.NewRandom()
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("sinh agent_id: %w", err)
	}
	serial, err := newSerial()
	if err != nil {
		return nil, uuid.Nil, err
	}
	// Làm tròn xuống giây: X.509 chỉ ghi thời gian tới giây, nên hiệu lực
	// lưu vào agent_certificate phải cùng độ chính xác mới khớp chứng chỉ
	// (console và bước tìm chứng chỉ sắp hết hạn đọc từ bảng).
	now := time.Now().Truncate(time.Second)
	certDER, err := s.ca.signAgentCert(in.pub, agentID.String(), serial, now, s.opts.AgentCertTTL)
	if err != nil {
		return nil, uuid.Nil, err
	}
	resp := &enrollv1.EnrollResponse{
		AgentId:        agentID.String(),
		CertificateDer: certDER,
		// Chuỗi CA: Phase 0 chỉ có CA gốc, không có CA trung gian.
		CaChainDer: [][]byte{s.ca.cert.Raw},
		// uninstall_secret, gateway_addresses: rỗng ở Phase 0 (06.11, "Phạm vi
		// Phase 0 và việc 1.3").
	}
	// Deterministic: cùng message luôn ra cùng byte, để việc 1.3 trả lại
	// "giống hệt từng byte" (06.11, ca kiểm thử gọi lại cùng install_id).
	stored, err := proto.MarshalOptions{Deterministic: true}.Marshal(resp)
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("tuần tự hoá EnrollResponse: %w", err)
	}

	// Bước 6: ghi agent và chứng chỉ.
	host := in.host
	_, err = tx.ExecContext(ctx, `
		INSERT INTO agent (agent_id, install_id, public_key_sha256, group_id, enrolled_with_token_id,
		                   machine_guid, hostname, os_version, agent_version, enroll_response)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		agentID, in.installID, in.pubHash, groupID, tokenID,
		host.GetMachineGuid(), host.GetHostname(), host.GetOsVersion(), host.GetAgentVersion(), stored)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "agent_install_id_live" {
		// 23505 = unique_violation. install_id đã có agent chưa kết thúc: Phase
		// 0 chưa trả lại kết quả cũ (06.11, "Phạm vi Phase 0 và việc 1.3").
		return nil, uuid.Nil, enrollcontract.Error(codes.AlreadyExists, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_INSTALL_ID_CONFLICT, "install_id đã đăng ký")
	}
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("ghi agent: %w", err)
	}
	// serial_hex: dạng của hợp đồng (SerialHex), Gateway tính lại đúng dạng
	// này từ chứng chỉ để tra danh sách thu hồi.
	_, err = tx.ExecContext(ctx, `
		INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after)
		VALUES ($1, $2, $3, $4)`,
		agentmanagementcontract.SerialHex(serial), agentID, now.Add(-backdate), now.Add(s.opts.AgentCertTTL))
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("ghi chứng chỉ: %w", err)
	}

	// Bước 9.
	if err := tx.Commit(); err != nil {
		return nil, uuid.Nil, fmt.Errorf("commit đăng ký: %w", err)
	}
	return resp, agentID, nil
}

// parseAgentCSR đọc CSR agent gửi và kiểm theo 06.11: chữ ký đúng (chứng
// minh agent giữ khoá riêng) và khoá là ECDSA P-384.
//
// Tham số:
//   - der: EnrollRequest.csr_der.
//
// Trả khoá công khai trong CSR. Lỗi mô tả chỗ sai; phía gọi đổi thành INVALID_CSR.
func parseAgentCSR(der []byte) (*ecdsa.PublicKey, error) {
	csr, err := x509.ParseCertificateRequest(der)
	if err != nil {
		return nil, errors.New("CSR không đọc được")
	}
	// Chữ ký của CSR do khoá riêng tương ứng tạo; sai thì người gửi không
	// giữ khoá riêng của khoá công khai trong CSR.
	if err := csr.CheckSignature(); err != nil {
		return nil, errors.New("chữ ký CSR sai")
	}
	pub, ok := csr.PublicKey.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P384() {
		return nil, errors.New("khoá trong CSR phải là ECDSA P-384")
	}
	return pub, nil
}
