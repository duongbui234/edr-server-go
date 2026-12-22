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
		42: "cf85d403c0a5ab922c603383154e40a9d9e922e60eb572b4e7cbba43c4681eed",
		43: "976bb1acf991d69883cee1be49237a9e3128c55e53858dfeb25e279829a183b7",
		44: "b7ea2c5ff4cfdbf73346f0dea241eef6175dc45dc3fd5533d1c17e9f66a5a887",
	}
	for seq, id := range want {
		if got := EventID("00000000-0000-4000-8000-000000000005", epoch, 1, seq); got != id {
			t.Errorf("EventID(..., %d) = %s, muốn %s", seq, got, id)
		}
	}
}
