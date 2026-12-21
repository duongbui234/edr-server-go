package receivecursorcontract

import (
	"bytes"
	"strings"
	"testing"
)

// sample là tài liệu hai hàng của một Agent, viết tay theo định dạng v1.
const sample = `{"format":"edr-receive-cursor-v1","cursors":[` +
	`{"agent_id":"6f1c2b9e-3d4a-4f5b-8c6d-7e8f9a0b1c2d","stream":1,"queue_epoch":"00112233445566778899aabbccddeeff","acked_seq":3},` +
	`{"agent_id":"6f1c2b9e-3d4a-4f5b-8c6d-7e8f9a0b1c2d","stream":2,"queue_epoch":"00112233445566778899aabbccddeeff","acked_seq":0}]}`

// Tài liệu đúng đọc ra từng hàng; ghi lại cho đúng chuỗi đã đọc.
func TestDecodeReadsDocument(t *testing.T) {
	cursors, err := Decode(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	if len(cursors) != 2 || cursors[0].AckedSeq != 3 || cursors[1].Stream != 2 || len(cursors[0].Epoch()) != 16 {
		t.Fatalf("đọc sai: %+v", cursors)
	}
	var out bytes.Buffer
	if err := Encode(&out, cursors); err != nil {
		t.Fatal(err)
	}
	if out.String() != sample+"\n" {
		t.Fatalf("ghi lại khác tài liệu gốc:\n%s\n%s", out.String(), sample)
	}
}

// Bảng cũ rỗng vẫn ghi mảng rỗng, và đọc lại được.
func TestEncodeEmptyTable(t *testing.T) {
	var out bytes.Buffer
	if err := Encode(&out, nil); err != nil {
		t.Fatal(err)
	}
	if out.String() != `{"format":"edr-receive-cursor-v1","cursors":[]}`+"\n" {
		t.Fatalf("bảng rỗng: %s", out.String())
	}
	if cursors, err := Decode(&out); err != nil || len(cursors) != 0 {
		t.Fatalf("đọc lại bảng rỗng: %v, %v", cursors, err)
	}
}

// Tài liệu bị cắt (chép đứt giữa chừng) hay sai dữ liệu bị từ chối trước
// khi lệnh import ghi gì.
func TestDecodeRejectsDamagedDocument(t *testing.T) {
	agent := `"agent_id":"6f1c2b9e-3d4a-4f5b-8c6d-7e8f9a0b1c2d"`
	epochA := `"queue_epoch":"00112233445566778899aabbccddeeff"`
	epochB := `"queue_epoch":"ffeeddccbbaa99887766554433221100"`
	doc := func(rows ...string) string {
		return `{"format":"edr-receive-cursor-v1","cursors":[` + strings.Join(rows, ",") + `]}`
	}
	cases := map[string]string{
		"bị cắt":        sample[:len(sample)/2],
		"rỗng":          "",
		"dữ liệu thừa":  sample + `{}`,
		"format khác":   strings.Replace(sample, "v1", "v2", 1),
		"thiếu cursors": `{"format":"edr-receive-cursor-v1"}`,
		"trường lạ":     doc(`{` + agent + `,"stream":1,` + epochA + `,"acked_seq":3,"pending":1}`),
		"agent_id sai":  doc(`{"agent_id":"khong-phai-uuid","stream":1,` + epochA + `,"acked_seq":3}`),
		"agent_id hoa":  doc(`{"agent_id":"6F1C2B9E-3D4A-4F5B-8C6D-7E8F9A0B1C2D","stream":1,` + epochA + `,"acked_seq":3}`),
		"epoch ngắn":    doc(`{` + agent + `,"stream":1,"queue_epoch":"0011","acked_seq":3}`),
		"stream 0":      doc(`{` + agent + `,"stream":0,` + epochA + `,"acked_seq":3}`),
		"mốc âm":        doc(`{` + agent + `,"stream":1,` + epochA + `,"acked_seq":-1}`),
		"cặp lặp":       doc(`{`+agent+`,"stream":1,`+epochA+`,"acked_seq":3}`, `{`+agent+`,"stream":1,`+epochA+`,"acked_seq":4}`),
		"hai epoch":     doc(`{`+agent+`,"stream":1,`+epochA+`,"acked_seq":3}`, `{`+agent+`,"stream":2,`+epochB+`,"acked_seq":0}`),
	}
	for name, input := range cases {
		if _, err := Decode(strings.NewReader(input)); err == nil {
			t.Errorf("%s: Decode nhận, cần từ chối", name)
		}
	}
}
