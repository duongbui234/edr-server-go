package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// OpenSession kiểm danh tính khi agent mở phiên (06.11, "Protobuf: Agent
// Gateway ↔ Agent Management"; 06.1 "Hợp đồng gửi và mở lại phiên"): chứng
// chỉ của kết nối là chứng chỉ còn hiệu lực cấp cho Agent hiện hành và
// thông tin bản cài trong Hello khớp hồ sơ. Sai bản cài thì ghi cảnh báo
// trước khi từ chối, để lần gửi cảnh báo sau dùng lại đúng ID phát sinh.
//
// Phiên hợp lệ được ghi cùng giờ mở và lần thấy cuối trước khi trả ID. Mốc
// nhận từng luồng do Agent Management sở hữu (ADR 0010) được đối chiếu với
// epoch và mốc Agent báo trong cùng giao dịch, theo bảng "Mở phiên và đối
// chiếu mốc" của 06.1, rồi trả cho HelloResult. Khoảng mất loại 2 và 3 ghi
// trong giao dịch này gắn phiên vừa mở.
//
// Tham số:
//   - ctx: hạn chờ do Gateway đặt.
//   - req: Agent ID và số sê-ri từ chứng chỉ mTLS; định danh bản cài và dữ
//     liệu quan sát từ Hello; ID tiến trình Gateway từ chính Gateway.
//
// Phiên bản mã gỡ Agent biết kiểm được lưu vào bản cài và phiên theo persistSession
// (LLD 9.7 mục 8.2).
//
// Khả năng nhận lệnh Agent khai ghi đè khả năng đã lưu (LLD 9.3 mục 6.3), và
// tình trạng từng mục policy cũng vậy (mục 21). Việc nâng cấp gần nhất Agent nhớ
// thì cập nhật tiến độ theo 06.21 mục 7.3. Cả ba là lời Agent tự khai: giá
// trị lạ bị làm sạch trước khi mở giao dịch chứ không làm hỏng lần mở phiên, vì
// khi đó Agent nối lại mãi và không gửi được sự kiện.
//
// Trả session_id, nhóm hiện tại của agent, mốc năm luồng, có lệnh gửi được và có
// policy cần gửi hay không. Lỗi (ErrorInfo domain "agentmanagement.edr"):
//   - PERMISSION_DENIED UNENROLLED: bản cài đã kết thúc (huỷ đăng ký, gỡ, bị
//     thay thế), kể cả khi chứng chỉ cũng đã bị thu hồi;
//   - PERMISSION_DENIED CERT_REVOKED: chứng chỉ đã bị thu hồi, bản cài vẫn là
//     Agent hiện hành;
//   - PERMISSION_DENIED NOT_RECOGNIZED: không có hồ sơ của Agent hoặc chứng chỉ,
//     hoặc chứng chỉ ngoài thời hạn theo giờ PostgreSQL;
//   - PERMISSION_DENIED DUPLICATE_SESSION: chứng chỉ hợp lệ, sai bản cài;
//   - PERMISSION_DENIED QUEUE_EPOCH_RETIRED: Hello mang hàng đợi đã nghỉ;
//     rollback, phiên đang mở, mốc, chỗ giữ và khoảng mất giữ nguyên;
//   - INVALID_ARGUMENT: Agent ID, install_id, số sê-ri, ID Gateway sai dạng,
//     queue_epoch không dài 16 byte hoặc last_seen_ack sai khuôn dạng;
//   - INTERNAL: lỗi database; Gateway trả SERVER_UNAVAILABLE cho agent.
func (s *service) OpenSession(ctx context.Context, req *amv1.OpenSessionRequest) (*amv1.OpenSessionResponse, error) {
	agentID, err := uuid.Parse(req.GetAgentId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "agent_id không phải UUID")
	}
	installID, err := uuid.Parse(req.GetInstallId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "install_id không phải UUID")
	}
	serial := req.GetCertificateSerialHex()
	if !agentmanagementcontract.ValidSerialHex(serial) {
		return nil, status.Error(codes.InvalidArgument, "số sê-ri chứng chỉ sai dạng")
	}
	gatewayID := req.GetGatewayInstanceId()
	if !agentpresencecontract.ValidGatewayInstanceID(gatewayID) {
		return nil, status.Error(codes.InvalidArgument, "gateway_instance_id sai dạng")
	}
	// Bắt buộc từ Phase 2: Gateway cũ không gửi epoch thì không mở được
	// phiên, nên không còn nơi thứ hai quyết định mốc (ADR 0010).
	epoch := req.GetQueueEpoch()
	if len(epoch) != uplinkcontract.QueueEpochBytes {
		return nil, status.Error(codes.InvalidArgument, "queue_epoch phải dài 16 byte")
	}
	// Gateway đã kiểm khuôn dạng Hello; kiểm lại vì đây là đầu vào của mốc.
	reported, err := uplinkcontract.ReportedAcks(req.GetLastSeenAck())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	sections := cleanPolicySections(req.GetPolicySections(), s.opts.PolicyMetrics)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		s.opts.Log.ErrorContext(ctx, "mở giao dịch OpenSession", "err", err)
		return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
	}
	defer func() { _ = tx.Rollback() }()

	var (
		ended, revoked, legacyMissingGUID   bool
		groupID, machineID, storedInstallID uuid.UUID
		storedGUID                          string
		notBefore, notAfter, now            time.Time
	)
	// Khoá Agent rồi chứng chỉ để quyết định và cảnh báo cùng thứ tự với
	// mở phiên khác, cập nhật vòng đời và thu hồi chứng chỉ.
	err = tx.QueryRowContext(ctx, `
		WITH locked AS MATERIALIZED (
			SELECT a.lifecycle NOT IN ('active', 'lost'), c.revoked_at IS NOT NULL,
			       a.group_id, a.machine_id, a.install_id, COALESCE(m.guid_key, ''),
			       m.identity_status = 'legacy_missing_guid' AND m.guid_key IS NULL,
			       c.not_before, c.not_after
			FROM agent a
			JOIN agent_certificate c ON c.agent_id = a.agent_id AND c.serial_hex = $2
			JOIN machine m ON m.machine_id = a.machine_id
			WHERE a.agent_id = $1
			FOR NO KEY UPDATE OF a, c
		)
		SELECT locked.*, clock_timestamp() FROM locked`, agentID, serial).
		Scan(&ended, &revoked, &groupID, &machineID, &storedInstallID, &storedGUID, &legacyMissingGUID, &notBefore, &notAfter, &now)
	// Thứ tự: vòng đời, thu hồi, rồi thời hạn (LLD 9.7 mục 3.3). Agent nghe UNENROLLED hay CERT_REVOKED là xoá khoá và hàng
	// đợi, nên chỉ nói khi hồ sơ là bằng chứng. Database vừa lùi về bản sao cũ, hoặc đồng hồ máy chủ sai, thì chỉ bảo nối lại
	// sau: nếu không, một lần nạp nhầm là hàng loạt Máy phải cài lại (Đ10).
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, s.notRecognized(sessionNoRecord, "không có hồ sơ của Agent hoặc chứng chỉ")
	case err != nil:
		s.opts.Log.ErrorContext(ctx, "OpenSession lỗi", "err", err)
		return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
	case ended:
		return nil, agentmanagementcontract.OpenSessionError(codes.PermissionDenied,
			amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_UNENROLLED, "bản cài đã kết thúc")
	case revoked:
		// Kiểm cả ở đây vì danh sách thu hồi của Gateway có thể chưa nạp kịp (06.11).
		return nil, agentmanagementcontract.OpenSessionError(codes.PermissionDenied,
			amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_CERT_REVOKED, "chứng chỉ đã bị thu hồi")
	}
	// clock_timestamp() lấy giờ sau khi đã khoá. Kết nối TLS có thể sống
	// qua hạn chứng chỉ nên mỗi stream phải kiểm lại thời hạn trong hồ sơ.
	if now.Before(notBefore) || !now.Before(notAfter) {
		return nil, s.notRecognized(sessionOutOfValidity, "chứng chỉ ngoài thời hạn theo giờ server")
	}
	// Dùng cùng dạng GUID như Enroll. Hồ sơ cũ thiếu GUID tiếp tục đòi đúng
	// install_id và không được điền GUID từ Hello.
	guid := strings.ToLower(strings.TrimSpace(req.GetMachineGuid()))
	if installID != storedInstallID || (!legacyMissingGUID && guid != storedGUID) {
		// Tối đa một cảnh báo mỗi Agent mỗi giờ, kể cả khi bản sao kết nối lại liên tục.
		err := enqueueCloneSuspectedAlert(ctx, tx, machineID, agentID, now)
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			s.opts.Log.ErrorContext(ctx, "lưu cảnh báo nghi nhân bản", "err", err)
			return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
		}
		return nil, agentmanagementcontract.OpenSessionError(codes.PermissionDenied,
			amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_DUPLICATE_SESSION, "thông tin bản cài không khớp")
	}
	// Nhận hàng đợi trước khi thay phiên (06.1): epoch đã nghỉ thì rollback,
	// phiên đang mở, mốc, chỗ giữ và khoảng mất giữ nguyên.
	err = admitQueueEpoch(ctx, tx, agentID, epoch, now)
	switch {
	case errors.Is(err, errQueueEpochRetired):
		return nil, agentmanagementcontract.OpenSessionError(codes.PermissionDenied,
			amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_QUEUE_EPOCH_RETIRED, "Hello mang hàng đợi đã nghỉ")
	case err != nil:
		s.opts.Log.ErrorContext(ctx, "nhận hàng đợi khi mở phiên", "err", err)
		return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
	}
	sessionID, err := uuid.NewRandom()
	if err != nil {
		return nil, status.Error(codes.Internal, "không sinh được session_id")
	}
	// Giữ khoá Agent khi chụp phiên cũ để báo đúng thay đổi sau commit.
	var replaced bool
	if s.opts.Downlink != nil {
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM agent_session
			               WHERE agent_id = $1 AND is_current AND ended_at IS NULL)`, agentID).Scan(&replaced); err != nil {
			s.opts.Log.ErrorContext(ctx, "đọc phiên sắp bị thay", "err", err)
			return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
		}
	}
	observed := observationTime(req.GetHelloObservedAtUnixMs(), now, s.opts.RejectedObservations)
	kinds := storedCommandKinds(req.GetSupportedCommands())
	if err := persistSession(ctx, tx, agentID, sessionID, serial, gatewayID, req.GetAgentVersion(), now, observed, req.GetSupportsUninstallSecret(), kinds,
		storedCodeVersion(req.UninstallCodeVersion)); err != nil {
		s.opts.Log.ErrorContext(ctx, "lưu OpenSession", "err", err)
		return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
	}
	// Đối chiếu sau khi lưu phiên: khoảng mất phải trỏ tới phiên đã có hàng
	// (khoá ngoại agent_receive_gap.session_id). Cùng giao dịch nên lỗi ở đây
	// cũng bỏ phiên mới.
	received, err := reconcileReceiveCursors(ctx, tx, agentID, sessionID, epoch, reported, now)
	if err != nil {
		s.opts.Log.ErrorContext(ctx, "đối chiếu mốc khi mở phiên", "err", err)
		return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
	}
	// Trước khi tìm lệnh: lệnh khôi phục tệp chỉ gửi được khi Agent đang dùng đúng
	// danh sách ngoại lệ mới nhất, và điều đó nằm trong Hello này (LLD 9.4 mục 6.1).
	policyDue, err := openPolicySections(ctx, tx, agentID, sections)
	if err != nil {
		s.opts.Log.ErrorContext(ctx, "lưu tình trạng policy khi mở phiên", "err", err)
		return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
	}
	// Sau khi persistSession ghi agent_version: "Đã lên" nghĩa là Agent mở phiên với đúng phiên bản đích.
	upgraded, err := openUpgrades(ctx, tx, agentID, openedUpgrades{
		running: req.GetAgentVersion(), // Bản vừa khai, không phải bản cũ còn lưu khi Hello để trống.
		upgrade: req.GetUpgrade(),      // Việc gần nhất Agent nhớ; vắng khi không có hoặc Gateway bản cũ.
		reads:   req.GetReadsUpgrade(), // Gateway bản cũ để false, khi đó vắng upgrade không có nghĩa.
	}, s.opts.UpgradeMetrics, s.opts.Log)
	if err != nil {
		s.opts.Log.ErrorContext(ctx, "cập nhật tiến độ nâng cấp khi mở phiên", "err", err)
		return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
	}
	// Đọc sau khi lưu khả năng mới, trong lúc còn khoá Agent: lệnh tạo trước đó đã
	// nằm trong kết quả, lệnh tạo sau đó sẽ có thông báo riêng. Hạn của lệnh xét
	// bằng đồng hồ Agent Management, không bằng now của PostgreSQL (LLD 9.3 mục 5.3).
	waiting, err := commandsWaiting(ctx, tx, agentID, s.opts.PresenceNow())
	if err != nil {
		s.opts.Log.ErrorContext(ctx, "tìm lệnh khi mở phiên", "err", err)
		return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
	}
	if err := tx.Commit(); err != nil {
		s.opts.Log.ErrorContext(ctx, "commit OpenSession", "err", err)
		return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
	}
	s.opts.UpgradeMetrics.finish(upgraded...)
	if replaced {
		publishAgentDownlink(ctx, s.opts.Downlink, s.opts.Log, agentID, amv1.AgentDownlinkKind_AGENT_DOWNLINK_KIND_SESSION_REPLACED)
	}
	return &amv1.OpenSessionResponse{
		SessionId: sessionID.String(), // ID mới để Gateway nhận ra đúng lần mở.
		GroupId:   groupID.String(),   // Nhóm từ hồ sơ cấp phát, dùng cho dữ liệu của phiên.
		Received:  received,           // Mốc đã commit cùng phiên, Gateway chép vào HelloResult.
		// Gateway gọi FetchCommands sau HelloResult; vắng thì lệnh chờ tới lần đối chiếu 60 giây.
		CommandsWaiting: waiting,
		// Gateway gọi FetchPolicy sau HelloResult, như trên.
		PolicyWaiting: policyDue,
		// Gateway chép vào HelloResult. Bản cũ không có trường này, nên Agent không hỏi và không nâng cấp.
		AcceptsUpgradeReport: true,
		// Như trên, cho việc xin nạp bộ nhận diện: vắng thì Agent không hỏi và giữ nguyên bản đang chạy.
		AcceptsContentLoad: true,
	}, nil
}
