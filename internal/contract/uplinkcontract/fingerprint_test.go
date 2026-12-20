package uplinkcontract

import (
	"encoding/hex"
	"testing"
)

// kt05PayloadHex là payload TelemetryBatchV1 của lô KT-05 (seed 5, ba bản
// ghi đăng nhập thất bại): mỗi phần tử là trường 1, độ dài 0x34 byte. Agent
// giả lập kiểm cùng giá trị này trong test của nó, để fixture ở đây luôn là
// lô KT-05 thật mà không phải import agentsim (ADR 0001).
const kt05PayloadHex = "0a340880a6ad85a334522b080110021a0a4b5430355c67756573742207532d312d302d302a0a3139322e302e322e37373091243a0133" +
	"0a3408e8adad85a334522b080110021a0a4b5430355c67756573742207532d312d302d302a0a3139322e302e322e37373091243a0133" +
	"0a3408f0d4ad85a334522b080110021a0a4b5430355c67756573742207532d312d302d302a0a3139322e302e322e37373091243a0133"

// kt05Fingerprints là SHA-256 của 00000001 (payload_version 1, big-endian)
// nối byte gốc từng phần tử. Tính độc lập bằng shell, không bằng code này:
//
//	printf '00000001<phần tử hex>' | xxd -r -p | sha256sum
var kt05Fingerprints = []string{
	"d3ddabb0cddce8a39a62d345aef9a1816c7c98cdb3d33c62886ed4a573cf5247",
	"6499e6332ac71d28bf458da1b38a5536f61518b20fa67c63bfe95ffb00120432",
	"33b00ca25df45e75426acc948bb1268b479464829d2704835a01464d314a8951",
}

// Fingerprint của lô KT-05 khớp giá trị tính độc lập (06.1 "Trình tự ghi lô"
// bước 1): băm từng phần tử, không băm cả lô hay byte đã mã hoá lại.
func TestKT05ElementFingerprints(t *testing.T) {
	payload, err := hex.DecodeString(kt05PayloadHex)
	if err != nil {
		t.Fatal(err)
	}
	elements, err := SplitElements(payload)
	if err != nil {
		t.Fatalf("tách phần tử KT-05: %v", err)
	}
	if len(elements) != len(kt05Fingerprints) {
		t.Fatalf("tách được %d phần tử, mong đợi %d", len(elements), len(kt05Fingerprints))
	}
	for i, element := range elements {
		got := Fingerprint(TelemetryPayloadV1, element)
		if hex.EncodeToString(got[:]) != kt05Fingerprints[i] {
			t.Errorf("fingerprint phần tử %d = %x, mong đợi %s", i, got, kt05Fingerprints[i])
		}
	}
	// Fingerprints (Gateway và công cụ đối soát dùng) ra cùng giá trị vàng.
	for i, got := range Fingerprints(TelemetryPayloadV1, elements) {
		if hex.EncodeToString(got) != kt05Fingerprints[i] {
			t.Errorf("Fingerprints phần tử %d = %x, mong đợi %s", i, got, kt05Fingerprints[i])
		}
	}
}

// Cùng byte phần tử nhưng khác payload_version thì khác fingerprint, để một
// kiểu lô mới không trùng chỗ giữ của kiểu cũ.
func TestFingerprintDependsOnPayloadVersion(t *testing.T) {
	element := []byte{0x08, 0x01}
	if Fingerprint(1, element) == Fingerprint(2, element) {
		t.Fatal("fingerprint không đổi theo payload_version")
	}
}

// Payload sai wire format hoặc có trường khác trường 1 kiểu bytes bị từ
// chối, để Gateway trả INVALID_BATCH thay vì băm một phần payload.
func TestSplitElementsRejectsMalformedPayload(t *testing.T) {
	cases := map[string][]byte{
		"độ dài vượt payload":  {0x0a, 0x05, 0x01},
		"trường số 2":          {0x12, 0x01, 0x00},
		"trường 1 kiểu varint": {0x08, 0x01},
		"tag cắt giữa chừng":   {0x80},
	}
	for name, payload := range cases {
		if _, err := SplitElements(payload); err == nil {
			t.Errorf("%s: SplitElements nhận payload sai", name)
		}
	}
}

// Ghép lại các phần tử đã tách cho đúng payload KT-05 Agent gửi (06.4 mục 2:
// envelope giữ byte và thứ tự từng phần tử), kể cả khi chỉ ghép một phần.
func TestJoinElementsRebuildsKT05Payload(t *testing.T) {
	payload, err := hex.DecodeString(kt05PayloadHex)
	if err != nil {
		t.Fatal(err)
	}
	elements, err := SplitElements(payload)
	if err != nil {
		t.Fatal(err)
	}
	if got := JoinElements(elements); hex.EncodeToString(got) != kt05PayloadHex {
		t.Fatalf("ghép ba phần tử KT-05 = %x, mong đợi payload gốc", got)
	}
	// Phần tử thứ hai và ba (mỗi phần tử KT-05 dài 2 + 0x34 byte trong payload).
	if got, want := JoinElements(elements[1:]), kt05PayloadHex[2*(2+0x34):]; hex.EncodeToString(got) != want {
		t.Fatalf("ghép phần tử 2–3 = %x, mong đợi %s", got, want)
	}
}
