package uplinkcontract

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

// elementField là số trường "events" của TelemetryBatchV1 (06.1): mọi kiểu
// lô của hợp đồng lab đặt từng phần tử ở trường 1, kiểu length-delimited.
const elementField protowire.Number = 1

// FingerprintBytes là độ dài fingerprint một phần tử: SHA-256, 32 byte, đúng
// CHECK octet_length(fingerprint) = 32 của bảng agent_receive_pending (06.1).
const FingerprintBytes = sha256.Size

// SplitElements tách payload của một lô thành byte gốc của từng phần tử, theo
// thứ tự trong lô, mà không giải mã rồi mã hoá lại (06.1 "Trình tự ghi lô"
// bước 1). Gateway dùng kết quả để tính fingerprint (giữ chỗ) và để ghép lại
// payload của từng khoảng khi ghi bus (06.4 mục 2).
//
// Tham số:
//   - payload: UplinkBatch.payload agent gửi; Gateway đã kiểm giới hạn kích
//     thước trước khi gọi.
//
// Trả mỗi phần tử là một slice trỏ vào payload (không chép). Phía gọi không
// được sửa payload khi còn dùng kết quả. Lỗi khi wire format hỏng (tag hoặc
// độ dài cắt giữa chừng) hoặc có trường khác trường 1 kiểu bytes: kiểu lô
// của hợp đồng lab chỉ có trường đó, nên trường lạ là lỗi của agent và cả
// lô bị từ chối (INVALID_BATCH) thay vì bị băm thiếu một phần.
func SplitElements(payload []byte) ([][]byte, error) {
	var elements [][]byte
	for len(payload) > 0 {
		num, typ, n := protowire.ConsumeTag(payload)
		if n < 0 {
			return nil, fmt.Errorf("đọc tag của phần tử %d: %w", len(elements), protowire.ParseError(n))
		}
		if num != elementField || typ != protowire.BytesType {
			return nil, fmt.Errorf("phần tử %d: trường %d kiểu %d, mong đợi trường 1 kiểu bytes", len(elements), num, typ)
		}
		payload = payload[n:]
		value, m := protowire.ConsumeBytes(payload)
		if m < 0 {
			return nil, fmt.Errorf("đọc độ dài phần tử %d: %w", len(elements), protowire.ParseError(m))
		}
		elements = append(elements, value)
		payload = payload[m:]
	}
	if len(elements) == 0 {
		// Lô rỗng không có gì để giữ chỗ; Gateway đã từ chối count = 0, nên
		// tới đây là payload không khớp count.
		return nil, errors.New("payload không có phần tử nào")
	}
	return elements, nil
}

// JoinElements ghép byte gốc của các phần tử thành payload của một lô, mỗi
// phần tử là trường 1 kiểu length-delimited, theo đúng thứ tự truyền vào; là
// chiều ngược của SplitElements. Gateway dùng nó để dựng payload cho từng
// khoảng khi ghi bus (06.4 mục 2: đặt lại first_seq, count, giữ byte và thứ
// tự từng phần tử). Byte của phần tử được chép nguyên văn, không giải mã rồi
// mã hoá lại; chỉ tag và độ dài bao ngoài được viết lại ở dạng chuẩn, như
// agent giả lập và protobuf viết.
//
// Tham số:
//   - elements: byte gốc từng phần tử, thường là một đoạn liên tiếp của kết
//     quả SplitElements.
//
// Trả payload mới (không dùng chung bộ nhớ với elements); rỗng khi không có
// phần tử nào. Không lỗi.
func JoinElements(elements [][]byte) []byte {
	size := 0
	for _, element := range elements {
		size += protowire.SizeTag(elementField) + protowire.SizeBytes(len(element))
	}
	out := make([]byte, 0, size) // Cấp một lần đủ chỗ cho cả payload.
	for _, element := range elements {
		out = protowire.AppendTag(out, elementField, protowire.BytesType)
		out = protowire.AppendBytes(out, element) // Độ dài (varint) rồi byte gốc.
	}
	return out
}

// Fingerprint tính fingerprint một phần tử: SHA-256 của payload_version
// (uint32 big-endian) nối byte gốc của phần tử (06.1 "Trình tự ghi lô" bước
// 1, đề xuất chưa chốt, việc mở 13). Agent Management lưu giá trị này khi
// giữ chỗ và so lại khi agent gửi lại cùng số: khác giá trị là bản ghi đổi
// nội dung (SEQ_CONFLICT). Ghép payload_version để cùng byte của hai kiểu lô
// khác nhau không trùng fingerprint.
//
// Tham số:
//   - payloadVersion: UplinkBatch.payload_version của lô chứa phần tử.
//   - element: byte gốc của phần tử, từ SplitElements.
//
// Trả 32 byte; không lỗi.
func Fingerprint(payloadVersion uint32, element []byte) [FingerprintBytes]byte {
	h := sha256.New()
	var version [4]byte
	binary.BigEndian.PutUint32(version[:], payloadVersion)
	h.Write(version[:]) // hash.Hash.Write không bao giờ trả lỗi.
	h.Write(element)
	var out [FingerprintBytes]byte
	h.Sum(out[:0])
	return out
}

// Fingerprints tính fingerprint mọi phần tử của một lô theo thứ tự số. Agent
// Gateway (lúc giữ chỗ) và công cụ đối soát của Agent Management (khi đọc lại
// envelope trên bus) phải ra cùng byte, nếu không đối soát coi mọi bản là mâu
// thuẫn; nên cả hai gọi hàm này thay vì tự lặp Fingerprint.
//
// Tham số:
//   - payloadVersion: UplinkBatch.payload_version của lô.
//   - elements:       byte gốc từng phần tử, từ SplitElements.
//
// Trả một slice 32 byte cho mỗi phần tử, cùng thứ tự; không lỗi.
func Fingerprints(payloadVersion uint32, elements [][]byte) [][]byte {
	out := make([][]byte, len(elements))
	for i, element := range elements {
		fp := Fingerprint(payloadVersion, element)
		out[i] = fp[:]
	}
	return out
}
