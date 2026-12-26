package agentsim

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Tệp này gửi bản kê cách ly (LLD 9.4 mục 5.2 và mục 7 bước 2): ảnh chụp đầy đủ khu cách ly, để server sửa lại danh sách
// khi đã mất vài sự kiện.

const (
	// inventoryEvery: nhịp gửi bản kê.
	inventoryEvery = 24 * time.Hour
	// inventoryPartBytes: cỡ tối đa một phần, dưới trần 256 KiB của một lô để còn chỗ cho phần bao ngoài.
	inventoryPartBytes = 200 << 10
	// inventoryHeaderBytes: chỗ dành cho các trường ngoài items của một phần: ba mã, hai số và tag của chúng.
	inventoryHeaderBytes = 1 << 10
)

// stepInventory gửi bản kê khi tới lúc: sau phiên đầu tiên từ khi khởi động, mỗi inventoryEvery, và khi hàng đợi vừa
// được tạo mới. Chỉ commandRunner gọi, trên một goroutine.
//
// Trả thời gian tối đa tới lần gọi kế tiếp, không quá commandTick. Hàng đợi đầy hoặc tệp trạng thái lỗi thì lần gọi sau
// thử lại.
func (g *fileGuard) stepInventory(ctx context.Context) time.Duration {
	session := g.session.Load()
	if session == inventoryNoSession {
		return commandTick // Phiên mở thì bên chạy lệnh được đánh thức.
	}
	now := g.clock.Now()
	if g.st.renewed.Swap(false) {
		g.nextInventory = now
	}
	if left := g.nextInventory.Sub(now); left > 0 {
		return min(left, commandTick)
	}
	if session == inventoryAccepted {
		queued, err := g.st.queueInventory(ctx, now)
		if err != nil && ctx.Err() == nil {
			g.log.WarnContext(ctx, "chưa xếp được bản kê cách ly", "err", err)
		}
		if err != nil || !queued {
			return commandTick
		}
	}
	// Gateway không nhận thì bỏ lần này: bản kê là ảnh chụp nên lần sau vẫn đủ.
	g.nextInventory = now.Add(inventoryEvery)
	return commandTick
}

// queueInventory chụp các mục Đang giữ và xếp mọi phần vào hàng đợi, trong một giao dịch: mọi sự kiện xảy ra sau lúc chụp
// có số lớn hơn, nên server không bao giờ để bản kê ghi đè chúng.
//
// Tham số:
//   - now: giờ chụp.
//
// Trả false khi bản kê trước chưa gửi xong, còn sự kiện nợ, hoặc không đủ chỗ cho trọn bản kê, lúc đó không phần nào
// được xếp; lỗi khi đọc, ghi tệp lỗi.
func (s *State) queueInventory(ctx context.Context, now time.Time) (bool, error) {
	queued := false
	err := s.inTx(ctx, "bản kê cách ly", func(tx *sql.Tx) error {
		// Agent mất mạng vài tháng thì mỗi ngày một ảnh chụp, tới khi nối lại chỉ ảnh cuối có ích mà chúng đã đẩy sự kiện
		// thật ra khỏi hàng đợi. Mỗi lúc một bản kê chờ gửi là đủ.
		var waiting bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM queue_record WHERE stream = ? AND payload_version = ?)`,
			int(uplinkv1.Stream_STREAM_SCAN), uplinkcontract.ScanPayloadV2).Scan(&waiting); err != nil {
			return fmt.Errorf("tìm bản kê đang chờ gửi: %w", err)
		}
		if waiting {
			return nil
		}
		// Sự kiện nợ kể những việc xảy ra trước lúc chụp: xếp sau bản kê thì một tệp đã trả hiện lại ở server.
		if settled, err := s.moveOwedRecords(ctx, tx); err != nil || !settled {
			return err
		}
		held, err := quarantineItems(ctx, tx, `WHERE state = ? ORDER BY item_id`, itemHeld) // SQLite so TEXT theo byte.
		if err != nil {
			return err
		}
		var (
			records [][]byte
			needed  int64
		)
		for _, part := range splitInventory(uuid.NewString(), held) {
			raw, err := proto.Marshal(&scanv1.ScanItemV1{
				EventTimeUnixMs: now.UnixMilli(), Body: &scanv1.ScanItemV1_QuarantineInventory{QuarantineInventory: part},
			})
			if err != nil {
				return fmt.Errorf("mã hoá bản kê cách ly: %w", err)
			}
			records = append(records, raw)
			needed += int64(elementPayloadSize(raw))
		}
		queued, err = whenRoom(ctx, tx, func() error {
			_, _, err := s.enqueueTx(ctx, tx, uplinkv1.Stream_STREAM_SCAN, uplinkcontract.ScanPayloadV2, records, needed)
			return err
		})
		return err
	})
	if err != nil {
		return false, err
	}
	s.wakeSender()
	return queued, nil
}

// splitInventory chia các mục đã xếp theo mã thành từng phần không quá inventoryPartBytes. Mỗi phần đứng một mình được:
// nó kể đủ mọi mục có mã trong khoảng (after, through].
//
// Tham số:
//   - id:   mã chung của bản kê.
//   - held: mục Đang giữ, theo thứ tự byte của mã.
//
// Trả ít nhất một phần; khu cách ly trống thì phần đó phủ mọi mã và không kể mục nào.
func splitInventory(id string, held []quarantineItem) []*scanv1.QuarantineInventoryV1 {
	parts := []*scanv1.QuarantineInventoryV1{{InventoryId: id, Part: 1}}
	size := inventoryHeaderBytes // Cỡ của phần cuối nếu mã hoá lúc này.
	for _, item := range held {
		entry := &scanv1.QuarantineItemV1{
			ItemId: item.id, FileName: wireText(baseName(item.path)), Path: wireText(item.path), Sha256: item.sha256,
			DetectionType: wireText(item.detectionType), Size: &item.size, QuarantinedAtUnixMs: item.quarantinedAtMs,
		}
		added := elementPayloadSize(make([]byte, proto.Size(entry)))
		last := parts[len(parts)-1]
		if len(last.GetItems()) > 0 && size+added > inventoryPartBytes {
			last.ThroughItemId = last.GetItems()[len(last.GetItems())-1].GetItemId()
			last = &scanv1.QuarantineInventoryV1{InventoryId: id, Part: last.GetPart() + 1, AfterItemId: last.GetThroughItemId()}
			parts, size = append(parts, last), inventoryHeaderBytes
		}
		last.Items = append(last.Items, entry)
		size += added
	}
	for _, part := range parts {
		part.PartCount = uint32(len(parts)) // #nosec G115 -- vài chục phần.
	}
	return parts
}
