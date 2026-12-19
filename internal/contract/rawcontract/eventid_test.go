package rawcontract

import (
	"encoding/hex"
	"testing"
)

// Fixture vàng của 06.4 mục 2: lô first_seq = 42, count = 3 của luồng
// TELEMETRY (số 1), Agent và epoch cố định. Ba ID chép nguyên từ 06.4 (nguồn
// độc lập với mã), không tính lại trong test.
func TestEventIDMatchesGoldenFixture(t *testing.T) {
	epoch, err := hex.DecodeString("00112233445566778899aabbccddeeff")
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]string{
		42: "5d30a582d58671901763ffc1fe07e35059668694053547262ebcd5430f635970",
		43: "7054b2588dd6d1c790d678176c40429e519fb5d41c13f0e7331dd3689aacb5bc",
		44: "ff4e9727fe42670defd548034cf87c1dd8e90a8dae5c0147ce2cdc3c585c33ed",
	}
	for seq, id := range want {
		if got := EventID("00000000-0000-4000-8000-000000000005", epoch, 1, seq); got != id {
			t.Errorf("EventID(..., %d) = %s, muốn %s", seq, got, id)
		}
	}
}
