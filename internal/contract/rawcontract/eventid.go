package rawcontract

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// EventID tính định danh một bản ghi uplink theo 06.4 mục 2: SHA-256 hex
// chữ thường của UTF-8 "edr-uplink-v1:<agent_id>:<queue_epoch>:<stream>:<record_seq>".
// Event normalize tính cùng công thức trong VRL (event-normalize.vrl); phía
// Go dùng hàm này để kiểm một bản ghi phát lại từ DLQ giữ đúng ID trước khi
// ghi lên bus (ticket 07), nên công thức chỉ có một bản viết tay trong Go.
//
// Tham số:
//   - agentID:   UUID của Agent dạng chuẩn chữ thường, lấy từ envelope
//     (RawUplinkBatch.agent_id do Gateway ghi theo chứng chỉ).
//   - epoch:     queue_epoch 16 byte của envelope; viết thành hex chữ thường
//     32 ký tự trong chuỗi băm.
//   - stream:    số enum Stream của lô (TELEMETRY = 1), viết thập phân.
//   - recordSeq: số bản ghi first_seq + index, tính trước khi lọc.
//
// Trả 64 ký tự hex; không lỗi. Bên gọi tự kiểm khuôn dạng đầu vào (UUID,
// độ dài epoch), vì hàm chỉ băm đúng chuỗi được dựng.
func EventID(agentID string, epoch []byte, stream int32, recordSeq int64) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "edr-uplink-v1:%s:%s:%d:%d", agentID, hex.EncodeToString(epoch), stream, recordSeq))
	return hex.EncodeToString(sum[:])
}
