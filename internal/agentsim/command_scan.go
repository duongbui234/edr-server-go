package agentsim

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Số liệu của lần quét giả, cố định để lab so được.
const (
	simScanFiles      = 48213 // Số tệp mỗi lần quét, như ví dụ ở LLD 9.3 mục 2.
	simScanDetections = 1     // Mỗi lần quét thấy đúng một tệp xấu.
)

// CommandMode chọn vai của máy giả lập khi nhận lệnh (EDR_AGENT_SIM_COMMANDS).
type CommandMode string

const (
	CommandsOn   CommandMode = "on"   // Nhận lệnh và quét xong bình thường.
	CommandsOff  CommandMode = "off"  // Agent bản cũ: không khai hỗ trợ lệnh.
	CommandsFail CommandMode = "fail" // Bộ quét luôn báo lỗi.
)

// UnmarshalText đọc giá trị biến môi trường. Trả lỗi khi không phải một trong
// ba vai, để gõ sai không âm thầm thành Agent bản cũ.
func (m *CommandMode) UnmarshalText(text []byte) error {
	switch mode := CommandMode(text); mode {
	case CommandsOn, CommandsOff, CommandsFail:
		*m = mode
		return nil
	default:
		return fmt.Errorf("vai nhận lệnh %q không có, chọn on, off hoặc fail", text)
	}
}

// SimulatedScan dựng cách nhận lệnh cho vai mode. Bộ quét giả chờ duration. Đĩa
// giả (ScanRequest.Disk) chưa có gì thì nó trả số liệu cố định và xếp một cảnh báo
// tại máy cho mỗi phát hiện, như Agent thật báo tệp xấu trong lúc quét. Đĩa giả đã
// có tệp thì nó kiểm từng tệp, và số phát hiện là số thật của đĩa: khôi phục một tệp
// rồi quét lại phải ra 0.
//
// Tham số:
//   - mode:     vai của máy.
//   - duration: một lần quét kéo dài bao lâu.
//   - clock:    đồng hồ để chờ và ghi giờ phát hiện.
//   - st:       hàng đợi nhận cảnh báo.
//
// Trả nil với CommandsOff: Config.Commands nil nghĩa là không hỗ trợ.
func SimulatedScan(mode CommandMode, duration time.Duration, clock Clock, st *State) *CommandSupport {
	if mode == CommandsOff {
		return nil
	}
	return &CommandSupport{Scan: func(ctx context.Context, req ScanRequest) (ScanOutcome, error) {
		// Báo tiến triển mười lần mỗi lần quét, để lần quét giả dài hơn một giờ
		// không bị coi là bộ quét treo.
		for range 10 {
			select {
			case <-ctx.Done():
				return ScanOutcome{}, ctx.Err()
			case <-clock.After(duration / 10):
				req.Progress()
			}
		}
		if mode == CommandsFail {
			return ScanOutcome{}, errors.New("bộ quét giả báo lỗi theo cấu hình")
		}
		outcome := ScanOutcome{ScanID: uuid.NewString(), NumFiles: simScanFiles, NumDetections: simScanDetections}
		if req.Disk != nil {
			disk, err := req.Disk(ctx)
			if err != nil {
				return ScanOutcome{}, fmt.Errorf("quét đĩa giả: %w", err)
			}
			if disk.Used {
				// Tệp của Windows vẫn được tính, để tổng số tệp trông như một Máy thật.
				outcome.NumFiles, outcome.NumDetections = simScanFiles+disk.Files, disk.Detections
				return outcome, nil // Cảnh báo của từng tệp đã được xếp lúc cách ly nó.
			}
		}
		alert, err := proto.Marshal(&uplinkv1.AlertItemV1{
			EventTimeUnixMs: clock.Now().UnixMilli(),
			Finding: &uplinkv1.EndpointAlertV1{
				Uid:           outcome.ScanID + "-1", // Mã phát hiện, riêng cho từng lần quét.
				DetectionType: "LabScanDetection",    // Loại phát hiện, thành finding_info.types.
				SeverityId:    4,                     // Mức OCSF "High".
				File:          &uplinkv1.FileObservationV1{Path: `C:\Lab\scan-sample.txt`},
				Action:        uplinkv1.EndpointAlertV1_ACTION_QUARANTINED,
			},
		})
		if err != nil {
			return ScanOutcome{}, fmt.Errorf("mã hoá phát hiện: %w", err)
		}
		if _, _, err := st.Enqueue(ctx, uplinkv1.Stream_STREAM_ALERT, [][]byte{alert}); err != nil {
			return ScanOutcome{}, fmt.Errorf("xếp phát hiện: %w", err)
		}
		return outcome, nil
	}}
}
