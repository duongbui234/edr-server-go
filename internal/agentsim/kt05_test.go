package agentsim_test

import (
	"bytes"
	"encoding/hex"
	"testing"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Cùng seed thì KT-05 sinh cùng byte, khác seed thì khác; mỗi bản ghi là một
// lần đăng nhập thất bại, event 4625 (spec Phase 0, "Agent giả lập": seed cố
// định cho dữ liệu sinh ra). Unit test vì không cần service nào: chỉ kiểm
// hàm sinh dữ liệu công khai của agent giả lập.
func TestKT05RecordsAreFixedBySeed(t *testing.T) {
	t.Parallel()
	const seed = 5
	a := mustKT05(t, seed)
	b := mustKT05(t, seed)
	other := mustKT05(t, seed+1)
	if len(a) != 3 {
		t.Fatalf("KT-05 có %d bản ghi, mong đợi 3", len(a))
	}
	same, differs := true, false
	for i := range a {
		same = same && bytes.Equal(a[i], b[i])
		differs = differs || !bytes.Equal(a[i], other[i])
		var item uplinkv1.TelemetryItemV1
		if err := proto.Unmarshal(a[i], &item); err != nil {
			t.Fatal(err)
		}
		auth := item.GetAuthentication()
		if auth.GetWindowsEventId() != 4625 || auth.GetOutcome() != uplinkv1.AuthenticationV1_OUTCOME_FAILURE ||
			auth.GetOperation() != uplinkv1.AuthenticationV1_OPERATION_LOGON {
			t.Fatalf("bản ghi %d không phải đăng nhập thất bại 4625: %v", i, auth)
		}
	}
	if !same || !differs {
		t.Fatalf("cùng seed giống nhau = %v (mong đợi true), khác seed khác nhau = %v (mong đợi true)", same, differs)
	}
}

// kt05Seed5Hex là byte của ba bản ghi KT05Records(5). Fixture fingerprint
// trong internal/contract/uplinkcontract (fingerprint_test.go) ghép đúng các
// phần tử này thành lô KT-05; test dưới giữ hai nơi cùng một dữ liệu, vì gói
// contract không import được agentsim (ADR 0001).
var kt05Seed5Hex = []string{
	"0880a6ad85a334522b080110021a0a4b5430355c67756573742207532d312d302d302a0a3139322e302e322e37373091243a0133",
	"08e8adad85a334522b080110021a0a4b5430355c67756573742207532d312d302d302a0a3139322e302e322e37373091243a0133",
	"08f0d4ad85a334522b080110021a0a4b5430355c67756573742207532d312d302d302a0a3139322e302e322e37373091243a0133",
}

// KT-05 seed 5 sinh đúng byte của fixture fingerprint (06.1 việc mở 13), nên
// đổi hàm sinh dữ liệu thì test này báo trước khi fixture lệch lô thật.
func TestKT05RecordsMatchFingerprintFixture(t *testing.T) {
	t.Parallel()
	items := mustKT05(t, 5)
	if len(items) != len(kt05Seed5Hex) {
		t.Fatalf("KT-05 có %d bản ghi, fixture có %d", len(items), len(kt05Seed5Hex))
	}
	for i, item := range items {
		if got := hex.EncodeToString(item); got != kt05Seed5Hex[i] {
			t.Errorf("bản ghi %d = %s, fixture %s", i, got, kt05Seed5Hex[i])
		}
	}
}

// mustKT05 gọi KT05Records và dừng test nếu lỗi.
//
// Tham số:
//   - t:    test đang chạy.
//   - seed: hạt giống truyền cho KT05Records.
//
// Trả ba bản ghi đã mã hoá.
func mustKT05(t *testing.T, seed uint64) [][]byte {
	t.Helper()
	items, err := agentsim.KT05Records(seed)
	if err != nil {
		t.Fatalf("KT05Records(%d): %v", seed, err)
	}
	return items
}
