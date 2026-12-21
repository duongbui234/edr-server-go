// Package receivecursorcontract là định dạng chép mốc nhận Phase 1 từ
// database của Agent Gateway sang Agent Management khi nâng cấp lên Phase 2
// (Q14, ADR 0010). Hai service không đọc chéo database của nhau (ADR 0002):
// lệnh export của Gateway ghi tài liệu này bằng role migration của Gateway,
// lệnh import của Agent Management đọc nó bằng role migration của mình
// (ADR 0009). Người vận hành chuyển tài liệu qua tệp hoặc pipe.
package receivecursorcontract

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/google/uuid"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Format là giá trị trường format của tài liệu. Đổi cấu trúc thì đổi tên
// này, để lệnh import cũ không đọc nhầm tài liệu mới.
const Format = "edr-receive-cursor-v1"

// Document là toàn bộ nội dung chép, một tài liệu JSON.
type Document struct {
	// Format phải bằng Format.
	Format string `json:"format"`
	// Cursors: mọi hàng của bảng mốc cũ, theo agent_id rồi stream.
	Cursors []Cursor `json:"cursors"`
}

// Cursor là một hàng agent_receive_cursor của Gateway Phase 1.
type Cursor struct {
	// AgentID: Agent của mốc, UUID dạng chuỗi.
	AgentID string `json:"agent_id"`
	// Stream: số enum Stream (1–5) của proto uplink.
	Stream int16 `json:"stream"`
	// QueueEpoch: queue_epoch 16 byte dạng hex chữ thường.
	QueueEpoch string `json:"queue_epoch"`
	// AckedSeq: số cuối đã nhận liền mạch, ≥ 0.
	AckedSeq int64 `json:"acked_seq"`
}

// Encode ghi tài liệu của cursors ra w, một dòng JSON kết thúc bằng xuống
// dòng.
//
// Tham số:
//   - w:       stdout của lệnh export.
//   - cursors: các hàng đã đọc, đã sắp theo agent_id rồi stream.
//
// Trả lỗi ghi hoặc lỗi mã hoá.
func Encode(w io.Writer, cursors []Cursor) error {
	if cursors == nil {
		cursors = []Cursor{} // Bảng rỗng vẫn ghi "cursors": [] chứ không phải null.
	}
	return json.NewEncoder(w).Encode(Document{Format: Format, Cursors: cursors})
}

// Decode đọc và kiểm toàn bộ tài liệu từ r trước khi phía gọi ghi gì. Tài
// liệu bị cắt giữa chừng (chép đứt) không giải mã được nên bị từ chối.
//
// Tham số:
//   - r: stdin của lệnh import.
//
// Trả các hàng đã kiểm; lỗi khi JSON hỏng hay bị cắt, có trường lạ hoặc dữ
// liệu thừa sau tài liệu, format khác Format, agent_id hay queue_epoch sai
// dạng, stream ngoài 1–5, acked_seq âm, một cặp Agent và luồng lặp lại, hoặc
// một Agent có hơn một queue_epoch (Phase 1 chỉ có một hàng đợi mỗi Agent).
func Decode(r io.Reader) ([]Cursor, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("đọc tài liệu mốc: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields() // Trường lạ là tài liệu của phiên bản khác.
	var doc Document
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("tài liệu mốc hỏng hoặc bị cắt: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("tài liệu mốc có dữ liệu thừa")
	}
	if doc.Format != Format {
		return nil, fmt.Errorf("format %q, cần %q", doc.Format, Format)
	}
	if doc.Cursors == nil {
		return nil, errors.New("tài liệu mốc thiếu cursors")
	}
	type key struct {
		agent  uuid.UUID
		stream int16
	}
	seen := map[key]bool{}
	epochs := map[uuid.UUID]string{}
	for i, c := range doc.Cursors {
		agent, err := uuid.Parse(c.AgentID)
		if err != nil || agent == uuid.Nil || agent.String() != c.AgentID {
			return nil, fmt.Errorf("hàng %d: agent_id %q sai dạng", i, c.AgentID)
		}
		epoch, err := hex.DecodeString(c.QueueEpoch)
		if err != nil || len(epoch) != uplinkcontract.QueueEpochBytes || hex.EncodeToString(epoch) != c.QueueEpoch {
			return nil, fmt.Errorf("hàng %d: queue_epoch sai dạng", i)
		}
		if !slices.Contains(uplinkcontract.ReceiveStreams, uplinkv1.Stream(c.Stream)) || c.AckedSeq < 0 {
			return nil, fmt.Errorf("hàng %d: stream %d hoặc acked_seq %d ngoài miền", i, c.Stream, c.AckedSeq)
		}
		k := key{agent, c.Stream}
		if seen[k] {
			return nil, fmt.Errorf("hàng %d: Agent %s luồng %d lặp lại", i, c.AgentID, c.Stream)
		}
		seen[k] = true
		if prev, ok := epochs[agent]; ok && prev != c.QueueEpoch {
			return nil, fmt.Errorf("có hơn một queue_epoch cho Agent %s", c.AgentID)
		}
		epochs[agent] = c.QueueEpoch
	}
	return doc.Cursors, nil
}

// Epoch trả queue_epoch dạng byte của c. Chỉ gọi trên hàng Decode đã kiểm.
func (c Cursor) Epoch() []byte {
	epoch, _ := hex.DecodeString(c.QueueEpoch)
	return epoch
}
