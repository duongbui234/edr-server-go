package agentgateway

import (
	"context"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// hasBusWriter cho biết Gateway này có chỗ ghi luồng stream không. Status và kết
// quả lệnh có bộ ghi riêng, có thể vắng; các luồng sự kiện luôn có (NewServer
// bắt buộc RawWriter).
//
// Tham số:
//   - stream: luồng của lô, đã qua checkBatch.
//
// Trả false thì phía gọi từ chối UNSUPPORTED_VERSION trước khi giữ chỗ.
func (s *sessionServer) hasBusWriter(stream uplink.Stream) bool {
	switch stream {
	case uplink.Stream_STREAM_STATUS:
		return s.statuses != nil
	case uplink.Stream_STREAM_COMMAND_RESULT:
		return s.commandResults != nil
	default:
		return true
	}
}

// prepareBusWrite dựng các bản tin cho phần đã giữ chỗ của một lô và chọn nơi
// ghi theo luồng: Status lên agent.status, kết quả lệnh lên agent.cmdresult
// (hai topic của Agent Management), các luồng sự kiện thành envelope lên
// agent.events.raw hoặc agent.scan.
//
// Tham số:
//   - ref:       Agent (từ chứng chỉ) và phiên.
//   - installID: install_id của Hello; chỉ Status và kết quả lệnh mang theo.
//   - epoch:     queue_epoch của Hello.
//   - b:         lô Agent gửi, đã qua checkBatch.
//   - elements:  byte gốc từng phần tử của b.
//   - runs:      các khoảng ReserveUplink trả, theo số tăng dần.
//
// Trả hàm ghi bus, nhận context mang hạn chờ broker, trả nil khi broker đã xác
// nhận đủ. Lỗi khi runs trái hợp đồng: phía gọi đóng phiên, chưa ghi gì.
func (s *sessionServer) prepareBusWrite(ref *am.SessionRef, installID string, epoch []byte, b *uplink.UplinkBatch, elements [][]byte, runs []*am.UplinkRun) (func(context.Context) error, error) {
	switch b.GetStream() {
	case uplink.Stream_STREAM_STATUS:
		statuses, err := agentStatuses(s.instanceID, ref, installID, epoch, b, elements, runs)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context) error { return s.statuses.WriteAgentStatuses(ctx, statuses) }, nil
	case uplink.Stream_STREAM_COMMAND_RESULT:
		results, err := commandResults(s.instanceID, ref, installID, epoch, b, elements, runs)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context) error { return s.commandResults.WriteCommandResults(ctx, results) }, nil
	default:
		envelopes, err := rawEnvelopes(ref, epoch, b, elements, runs)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context) error { return s.raw.WriteRawBatches(ctx, envelopes) }, nil
	}
}
