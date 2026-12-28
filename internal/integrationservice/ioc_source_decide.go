package integrationservice

// RPC DecideIocPull: Administrator áp hoặc bỏ bản kéo đang chờ xác nhận (LLD 06.22 mục 39.5, 41.2). API Gateway đã
// kiểm phiên và quyền; ở đây kiểm lại vai trò.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	detection "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// iocConfirmDeadline là hạn của lời giao khi Administrator xác nhận, ngắn hơn 45 giây API Gateway cho cả lời gọi.
const iocConfirmDeadline = 40 * time.Second

// DecideIocPull áp (accept) hoặc bỏ bản kéo đang chờ của một nguồn, cùng bản ghi kiểm toán. Áp là giao lại bản chép
// cho Detection engine kèm số IoC người bấm đã đồng ý cho mất.
//
// Trả số dòng IoC đã gỡ (0 khi bỏ). Lỗi: PERMISSION_DENIED; NOT_FOUND (IOC_SOURCE_NOT_FOUND); ABORTED (PULL_CHANGED
// khi bản hay số sẽ mất không còn như người bấm thấy, SOURCE_BUSY khi một lượt khác đang giữ nguồn); UNAVAILABLE khi
// Detection engine không trả lời hay kho không ghi được. Lỗi nào cũng không gỡ IoC ngoài số đã đồng ý.
func (s iocSourceAdmin) DecideIocPull(ctx context.Context, req *integrationv1.DecideIocPullRequest) (*integrationv1.DecideIocPullResponse, error) {
	who, err := requireAdmin(req.GetActor())
	if err != nil {
		return nil, err
	}
	id, err := sourceID(req.GetSourceId())
	if err != nil {
		return nil, err
	}
	request, action := requestID(req.GetRequestId()), contract.ActionIocSourcePullDiscard
	if req.GetAccept() {
		action = contract.ActionIocSourcePullAccept
	}
	// pull_id không đúng dạng thì không khớp bản nào: uuid.Nil không bao giờ là một full_id.
	pull, err := uuid.Parse(req.GetPullId())
	if err != nil {
		pull = uuid.Nil
	}
	// refuse ghi lời bị từ chối ngoài giao dịch đã rollback. Tham số thứ hai chỉ để khớp chữ ký iocError cần, nơi gọi luôn
	// truyền nil.
	refuse := func(reason string, _ map[string]any) {
		// Bản và số người bấm gửi lên: không có thì không biết họ đã đồng ý cho gỡ bao nhiêu.
		details := map[string]any{"pull_id": pull, "would_remove": req.GetWouldRemove()}
		s.recordIocRefusal(ctx, iocEvent(who, request, action, id, reason, details))
	}
	var removed uint32
	if req.GetAccept() {
		removed, err = s.applyHeldPull(ctx, req.GetActor(), who, request, id, pull, req.GetWouldRemove())
	} else {
		err = s.discardHeldPull(ctx, who, request, id, pull)
	}
	if delivery, ok := errors.AsType[*deliveryError](err); ok {
		code := iocFailureCode(delivery)
		s.log.WarnContext(ctx, "không giao được bản xác nhận cho Detection engine", "source_id", id, "error_code", code, "err", err)
		refuse(reasonCode(code), nil)
		return nil, unavailable("bộ phát hiện chưa nhận được bản xác nhận")
	}
	if err != nil {
		return nil, s.iocError(ctx, "quyết bản kéo đang chờ", err, refuse)
	}
	return &integrationv1.DecideIocPullResponse{RemovedValues: removed}, nil
}

// discardHeldPull bỏ bản đang chờ và ghi kiểm toán trong một giao dịch. Không gọi Detection engine.
func (s *Server) discardHeldPull(ctx context.Context, who caller, request, id, pull uuid.UUID) error {
	source, err := s.store.IocSource(ctx, id) // Tên, host và cổng cho kiểm toán.
	if err != nil {
		return err
	}
	return s.store.discardIocPull(ctx, id, pull, func(current, wouldRemove int) audit.Event {
		details := iocDetails(source)
		details["current"], details["would_remove"] = current, wouldRemove
		return iocEvent(who, request, contract.ActionIocSourcePullDiscard, id, "", details)
	})
}

// applyHeldPull giao bản chép đang có với số gỡ Administrator đã thấy, trong một giao dịch giữ FOR SHARE dòng nguồn
// như mọi lần giao (mục 39.4), và ghi kết quả.
//
// Tham số:
//   - actor, who:  người bấm; actor đi tiếp sang Detection engine để kiểm toán ở đó ghi đúng tên.
//   - request:     ID của lượt HTTP, nối hai bản ghi kiểm toán.
//   - id, pull:    nguồn và bản người bấm đang thấy.
//   - wouldRemove: số sẽ mất người bấm đã thấy.
//
// Trả số dòng đã gỡ. Lỗi: errSourceNotFound, errPullChanged, errSourceBusy, *deliveryError, lỗi kho.
func (s *Server) applyHeldPull(ctx context.Context, actor *am.AdminActor, who caller, request, id, pull uuid.UUID, wouldRemove uint32) (uint32, error) {
	read, err := s.store.IocSource(ctx, id)
	if err != nil {
		return 0, err
	}
	claim := uuid.New()
	stale, err := s.store.claimIocDecision(ctx, id, claim, pull, wouldRemove)
	if err != nil {
		return 0, err
	}
	// Nhả việc kể cả khi hỏng, không thì nguồn bị chiếm 15 phút (mục 39.4). Ghi xong thì claim đã trống.
	defer func() {
		after, cancel := outlive(s.lifetime, iocCleanupDeadline, s.stop/4)
		defer cancel()
		if err := s.store.releaseIocSource(after, id, claim); err != nil {
			s.log.WarnContext(ctx, "không nhả được việc, chờ hết hạn giữ", "source_id", id, "err", err)
		}
	}()
	// Không theo ctx: người bấm đóng trang lúc Detection engine vừa commit thì vẫn ghi được kết quả. Service dừng thì chỉ
	// còn một nửa ngân sách dừng, để nguồn kịp được nhả trong lúc cổng gRPC còn đợi.
	txCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), iocDeliveryLimit)
	defer cancel()
	unwatch := context.AfterFunc(s.lifetime, func() {
		sleep(txCtx, s.stop/2) // Trả về sớm khi việc áp đã xong.
		cancel()
	})
	defer unwatch()
	tx, err := s.store.iocLoopTx(txCtx, iocDeliveryIdle)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	source, err := lockForIocRun(txCtx, tx, id, claim, read.ContentVersion, true)
	if errors.Is(err, errIocRunDropped) {
		return 0, errPullChanged // Nguồn vừa bị tắt hay đổi URL: bản chờ không còn.
	}
	if err != nil {
		return 0, lockError("khoá nguồn để xác nhận", err)
	}
	values, total, err := iocContent(txCtx, tx, source, detection.MaxSourceDelivery)
	if err != nil {
		return 0, err
	}
	// Như mọi lần giao: phần bị trần cắt không phải phần nguồn đã gỡ.
	truncated, err := iocTruncated(txCtx, tx, id, len(values), total)
	if err != nil {
		return 0, err
	}
	// Bản chép đã đổi sau lần tính số (held_stale): chưa ai thấy tập sẽ mất, nên giao với 0 để chỉ tính lại.
	accept := wouldRemove
	if stale {
		accept = 0
	}
	sendCtx, stop := context.WithTimeout(txCtx, iocConfirmDeadline)
	defer stop()
	resp, err := sendSourceList(sendCtx, s.detection, source, values,
		sourceSend{actor: actor, requestID: request.String(), acceptRemovalUpTo: accept, truncated: truncated})
	if err != nil {
		return 0, &deliveryError{err: err}
	}
	// changed: người bấm chưa được áp đúng thứ đã thấy, phải xem lại.
	changed := stale || resp.GetHeld()
	var event *audit.Event
	if !changed {
		details := iocDetails(source)
		details["current"], details["would_remove"], details["removed"] = resp.GetCurrent(), wouldRemove, resp.GetRemoved()
		applied := iocEvent(who, request, contract.ActionIocSourcePullAccept, id, "", details)
		event = &applied
	}
	if err := s.store.finishIocDecision(txCtx, tx, id, claim, iocDecision{
		held: resp.GetHeld(), current: int(resp.GetCurrent()), wouldRemove: int(resp.GetWouldRemove()),
		accepted: liveValues(values), inList: int(resp.GetInList()),
	}, event); err != nil {
		return 0, err
	}
	if changed {
		return 0, errPullChanged
	}
	return resp.GetRemoved(), nil
}
