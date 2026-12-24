package agentsim

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// runFilePath là tệp mà kịch bản run-file chạy: cùng tên với tệp certutil tải về trong
// kịch bản certutil, để hai kịch bản kể một chuyện (tải về rồi chạy).
const runFilePath = `C:\Users\Public\update.bin`

// RunFileSHA256 trả SHA-256 dạng hex của tệp giả mà kịch bản run-file chạy. Không có tệp
// thật: nội dung là một chuỗi dựng từ seed, nên cùng seed cho cùng mã và lab biết trước
// mã cần nhập làm IoC.
//
// Tham số:
//   - seed: từ EDR_AGENT_SIM_SEED; mỗi lần smoke dùng một số để mã băm là mới.
func RunFileSHA256(seed uint64) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "tệp thử run-file của EDR Agent giả lập, seed=%d", seed))
	return hex.EncodeToString(sum[:])
}

// RunFileRecords sinh một bản ghi TelemetryItemV1 đã mã hoá protobuf: người dùng chạy
// tệp runFilePath, cảm biến báo kèm SHA-256 của tệp (LLD 06.17 mục 11).
//
// Tham số:
//   - seed: chọn nội dung, nên chọn mã băm, của tệp.
//   - at:   giờ phát sinh. Người gọi truyền giờ hiện tại, không dùng mốc cố định như
//     KT-05: đối chiếu IoC lùi chỉ xét 7 ngày qua.
//
// Trả đúng một bản ghi; lỗi khi mã hoá lỗi.
func RunFileRecords(seed uint64, at time.Time) ([][]byte, error) {
	born := at.UnixMilli()
	item, err := proto.MarshalOptions{Deterministic: true}.Marshal(&uplinkv1.TelemetryItemV1{
		EventTimeUnixMs: born, // Giờ phát sinh theo đồng hồ của Máy.
		Body: &uplinkv1.TelemetryItemV1_Process{Process: &uplinkv1.ProcessActivityV1{
			Operation:         uplinkv1.ProcessActivityV1_OPERATION_LAUNCH, // Khởi chạy tiến trình.
			Pid:               5200,                                        // PID của tiến trình này.
			ParentPid:         4000,                                        // cmd.exe của kịch bản certutil; cha không được gửi lại.
			CreatedTimeUnixMs: born,                                        // Phân biệt hai tiến trình dùng chung một PID.
			// Image mang mã băm: đối chiếu IoC so đúng trường này với danh sách.
			Image:   &uplinkv1.FileObservationV1{Path: runFilePath, Sha256: RunFileSHA256(seed)},
			CmdLine: runFilePath,     // Không chứa "certutil", để luật mẫu không khớp.
			Account: `KT05\ketoan01`, // Người dùng đang đăng nhập.
		}},
	})
	if err != nil {
		return nil, fmt.Errorf("mã hoá bản ghi run-file: %w", err)
	}
	return [][]byte{item}, nil
}

// RunFile chạy kịch bản run-file: đăng ký nếu chưa, xếp bản ghi của RunFileRecords với
// giờ hiện tại vào hàng đợi rồi gửi tới khi nhận Ack. Chạy lại trên cùng tệp trạng thái
// là một lần chạy tệp mới, với event_id mới.
//
// Tham số, báo cáo và lỗi như RunKT05.
func RunFile(ctx context.Context, cfg Config, st *State, seed uint64) (KT05Report, error) {
	items, err := RunFileRecords(seed, time.Now())
	if err != nil {
		return KT05Report{}, err
	}
	return sendTelemetry(ctx, cfg, st, items)
}
