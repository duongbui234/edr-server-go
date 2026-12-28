package integrationservice

// Xoá nguồn IoC (LLD 06.22 mục 39.6, Đ45, ticket 26). Đi hai bước: kho này xoá nguồn và ghi việc phải gỡ danh sách
// trong một giao dịch, rồi mới gọi Detection engine. Ghi trước để trang không nói dối: gọi trước rồi mới commit thì
// mất phản hồi làm danh sách đã bị gỡ trong khi trang báo chưa đổi gì. Detection engine không trả lời thì vòng xoá lại
// gọi tiếp; lúc khởi động và mỗi ngày nó gọi lại cho cả nguồn đã gỡ xong, để dọn danh sách mà một bản Detection engine
// vừa khôi phục đưa trở lại.
//
// Cảnh báo đã tạo từ IoC của nguồn không bị đụng: chúng nằm ở Alert Management, còn việc gỡ chỉ xoá danh sách.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	devv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

const (
	// iocRemoveDeadline là hạn của một lời gọi gỡ danh sách (mục 39.6). Cộng với 30 giây chờ khoá vẫn nằm trong 45
	// giây API Gateway cho cả lời xoá.
	iocRemoveDeadline = 10 * time.Second
	// iocRemoveEvery là nhịp gọi lại cho những nguồn Detection engine chưa xác nhận đã gỡ.
	iocRemoveEvery = 60 * time.Second
	// iocRemoveGrace là khoảng vòng xoá lại chừa một nguồn vừa xoá cho lời gọi của chính người bấm. Vòng chen vào thì
	// người bấm nhận "đã gỡ 0 IoC" và Detection engine kiểm toán lần gỡ là system. Bằng hạn của lời gọi đó cộng 5
	// giây lề cho việc commit và ghi xác nhận.
	iocRemoveGrace = iocRemoveDeadline + 5*time.Second
)

// DeleteIocSource xoá một nguồn cùng bản ghi kiểm toán, rồi yêu cầu Detection engine gỡ danh sách của nó. Từ lúc giao
// dịch commit, nguồn không còn và không lượt nào ghi thêm gì cho nó.
//
// Trả số dòng IoC đã xoá ở Detection engine; list_removal_pending=true khi nó chưa trả lời, và vòng xoá lại sẽ gọi
// tiếp: lời xoá vẫn thành công. Lỗi (không xoá gì): PERMISSION_DENIED khi không phải Administrator; NOT_FOUND;
// ABORTED (VERSION_CONFLICT, SOURCE_BUSY khi một lượt giao giữ nguồn quá 30 giây); UNAVAILABLE khi không ghi được kho
// hay kiểm toán.
func (s iocSourceAdmin) DeleteIocSource(ctx context.Context, req *integrationv1.DeleteIocSourceRequest) (*integrationv1.DeleteIocSourceResponse, error) {
	who, err := requireAdmin(req.GetActor())
	if err != nil {
		return nil, err
	}
	id, err := sourceID(req.GetSourceId())
	if err != nil {
		return nil, err
	}
	request := requestID(req.GetRequestId())
	err = s.store.DeleteIocSource(ctx, id, req.GetVersion(), func(source iocSource, inList int) audit.Event {
		details := iocDetails(source)
		details["in_list"] = inList // Số IoC người xoá đã chấp nhận cho mất, theo lần giao gần nhất.
		return iocEvent(who, request, contract.ActionIocSourceDelete, id, "", details)
	})
	if err != nil {
		return nil, s.iocError(ctx, "xoá nguồn IoC", err, func(reason string, details map[string]any) {
			s.recordIocRefusal(ctx, iocEvent(who, request, contract.ActionIocSourceDelete, id, reason, details))
		})
	}
	// Nguồn đã xoá hẳn. Người bấm đóng trang cũng không cắt lời gỡ; service dừng thì chỉ còn một phần tư ngân sách.
	callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), iocRemoveDeadline)
	defer cancel()
	unwatch := context.AfterFunc(s.lifetime, func() {
		sleep(callCtx, s.stop/4) // Trả về sớm khi lời gọi đã xong.
		cancel()
	})
	defer unwatch()
	// Người bấm đi tiếp sang Detection engine để kiểm toán ở đó ghi đúng tên.
	removed, err := removeSourceList(callCtx, s.detection, id, req.GetActor(), request.String())
	if err != nil {
		s.log.WarnContext(ctx, "đã xoá nguồn IoC, chưa gỡ được danh sách; sẽ gọi lại", "source_id", id, "err", err)
		return &integrationv1.DeleteIocSourceResponse{ListRemovalPending: true}, nil
	}
	// Không ghi được xác nhận thì danh sách vẫn đã gỡ: vòng xoá lại gọi thêm một lần, không đổi gì.
	if err := s.store.confirmIocRemoval(callCtx, id); err != nil {
		s.log.WarnContext(ctx, "đã gỡ danh sách của nguồn IoC, chưa ghi được xác nhận", "source_id", id, "err", err)
	}
	return &integrationv1.DeleteIocSourceResponse{RemovedValues: removed}, nil
}

// removeSourceList gọi Detection engine gỡ danh sách của một nguồn đã xoá. Gọi lại cho nguồn đã gỡ không đổi gì.
//
// Tham số:
//   - ctx:       hạn của lời gọi, do người gọi đặt.
//   - receiver:  client tới Detection engine; nil khi service chưa được khai địa chỉ.
//   - id:        source_id đã xoá.
//   - actor:     người bấm Xoá; nil ở lượt xoá lại, Detection engine ghi system/integration-service.
//   - requestID: nối hai bản ghi kiểm toán.
//
// Trả số dòng IoC đã xoá, hoặc lỗi gRPC của lời gọi.
func removeSourceList(ctx context.Context, receiver SourceListReceiver, id uuid.UUID, actor *am.AdminActor,
	requestID string,
) (uint32, error) {
	if receiver == nil {
		return 0, errors.New("chưa khai EDR_INTEGRATION_SERVICE_DETECTION_ENGINE_ADDR")
	}
	resp, err := receiver.DeleteSourceIocList(ctx, &devv1.DeleteSourceIocListRequest{
		SourceId: id.String(), Actor: actor, RequestId: requestID,
	})
	if err != nil {
		return 0, err
	}
	return resp.GetRemoved(), nil
}

// RemoveDeleted gọi Detection engine gỡ danh sách của các nguồn đã xoá và ghi xác nhận. Một nguồn hỏng không chặn
// nguồn sau. Gọi lặp an toàn, hai bản cùng chạy cũng vậy. Nguồn xoá chưa quá iocRemoveGrace được để lại cho lượt sau.
//
// Tham số:
//   - ctx: huỷ khi service dừng.
//   - all: false chỉ lấy nguồn chưa được xác nhận; true lấy mọi nguồn từng xoá, để dọn danh sách mà một bản Detection
//     engine vừa khôi phục đưa trở lại.
//
// Trả lỗi khi không đọc được kho, hoặc còn nguồn chưa gỡ được; lượt sau làm lại.
func (l *IocLoop) RemoveDeleted(ctx context.Context, all bool) error {
	ids, err := l.store.iocDeletedSources(ctx, all)
	if err != nil {
		return err
	}
	var failed []error
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		callCtx, cancel := context.WithTimeout(ctx, iocRemoveDeadline)
		_, err := removeSourceList(callCtx, l.detection, id, nil, uuid.NewString())
		if err == nil {
			err = l.store.confirmIocRemoval(callCtx, id)
		}
		cancel()
		if err != nil {
			failed = append(failed, err)
		}
	}
	if len(failed) > 0 {
		// Chỉ đưa lỗi đầu vào log: Detection engine dừng thì mọi nguồn cùng một lỗi.
		return fmt.Errorf("%d danh sách của nguồn đã xoá chưa gỡ được, đầu tiên: %w", len(failed), failed[0])
	}
	return nil
}

// DeleteIocSource xoá một nguồn trong một giao dịch: khoá dòng nguồn, ghi việc phải gỡ danh sách, xoá nguồn (tình trạng
// và bản chép đi theo) và kiểm toán. Đợi lượt đang giao xong (tối đa 30 giây) rồi mới xoá, nên sau khi hàm trả nil
// không còn gì của nguồn được ghi.
//
// Tham số:
//   - id, expected: nguồn và version người bấm đang thấy.
//   - event:        dựng bản ghi kiểm toán từ cấu hình vừa khoá và số IoC trong danh sách.
//
// Lỗi: errSourceNotFound, errVersionConflict, errSourceBusy, audit.ErrWrite, lỗi kho. Lỗi nào cũng không xoá gì.
func (s *Store) DeleteIocSource(ctx context.Context, id uuid.UUID, expected uint64, event func(iocSource, int) audit.Event) error {
	tx, err := s.lockingTx(ctx, toggleLockWait)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	source, err := lockIocSource(ctx, tx, id, expected)
	if err != nil {
		return err
	}
	var inList int
	if err := tx.QueryRowContext(ctx, `SELECT in_list FROM ioc_source_state WHERE source_id = $1`, id).Scan(&inList); err != nil {
		return lockError("đọc số IoC của nguồn", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ioc_source_deleted (source_id) VALUES ($1)`, id); err != nil {
		return lockError("ghi việc gỡ danh sách", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ioc_source WHERE source_id = $1`, id); err != nil {
		return lockError("xoá nguồn IoC", err)
	}
	if err := s.audit.Write(ctx, tx, event(source, inList)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("xoá nguồn IoC: %w", err)
	}
	return nil
}

// iocPendingRemovals đếm các nguồn đã xoá mà Detection engine chưa xác nhận đã gỡ danh sách, cho số đo. ctx là của
// lượt đọc số đo. Trả lỗi khi không đọc được kho.
func (s *Store) iocPendingRemovals(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM ioc_source_deleted WHERE confirmed_at IS NULL`).Scan(&n); err != nil {
		return 0, fmt.Errorf("đếm danh sách chờ gỡ: %w", err)
	}
	return n, nil
}

// confirmIocRemoval ghi rằng Detection engine đã trả lời đã gỡ danh sách của nguồn. Giữ giờ của lần đầu.
func (s *Store) confirmIocRemoval(ctx context.Context, id uuid.UUID) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE ioc_source_deleted SET confirmed_at = clock_timestamp()
		WHERE source_id = $1 AND confirmed_at IS NULL`, id); err != nil {
		return fmt.Errorf("ghi xác nhận đã gỡ danh sách: %w", err)
	}
	return nil
}

// iocDeletedSources trả ID các nguồn đã xoá quá iocRemoveGrace, cũ nhất trước: mọi nguồn khi all, còn không thì chỉ
// nguồn chưa xác nhận.
func (s *Store) iocDeletedSources(ctx context.Context, all bool) ([]uuid.UUID, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source_id FROM ioc_source_deleted
		WHERE ($1 OR confirmed_at IS NULL) AND deleted_at <= clock_timestamp() - make_interval(secs => $2)
		ORDER BY deleted_at, source_id`, all, iocRemoveGrace.Seconds())
	if err != nil {
		return nil, fmt.Errorf("đọc các nguồn đã xoá: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("đọc các nguồn đã xoá: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc các nguồn đã xoá: %w", err)
	}
	return out, nil
}
