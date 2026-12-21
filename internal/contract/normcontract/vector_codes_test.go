package normcontract_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/sinkcontract"
)

// Tập mã lỗi của hai pipeline Vector được chép tay ở ba chỗ: danh sách
// error_codes trong *-dlq.vrl, các dòng bộ đếm khởi tạo 0 (dlq_counts_baseline)
// trong YAML, và hợp đồng Go mà Event Search, công cụ DLQ đọc. Test này đọc
// thẳng tệp cấu hình Vector và so với hợp đồng, để thêm hay bỏ một mã ở một
// chỗ mà quên chỗ khác thì đỏ ngay ở make test, không đợi lab (review trục
// Standards B, J1).

// vectorFile đọc một tệp trong deploy/vector. Test chạy với thư mục hiện tại
// là thư mục package (internal/contract/normcontract), nên gốc repo ở ba cấp
// trên. Dừng test khi không đọc được tệp.
func vectorFile(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "deploy", "vector", name))
	if err != nil {
		t.Fatalf("đọc deploy/vector/%s: %v", name, err)
	}
	return string(body)
}

// vrlErrorCodes trả các mã trong khối `error_codes = [ ... ]` của tệp VRL
// name, theo thứ tự ghi. Dừng test khi tệp không có khối này.
func vrlErrorCodes(t *testing.T, name string) []string {
	t.Helper()
	block := regexp.MustCompile(`(?s)\nerror_codes = \[(.*?)\]`).FindStringSubmatch(vectorFile(t, name))
	if block == nil {
		t.Fatalf("deploy/vector/%s không có khối error_codes", name)
	}
	var codes []string
	for _, m := range regexp.MustCompile(`"([A-Z_]+)"`).FindAllStringSubmatch(block[1], -1) {
		codes = append(codes, m[1])
	}
	return codes
}

// baselineCodes trả các error_code của bộ đếm metric khởi tạo 0 cho
// source_topic topic trong tệp YAML name, theo thứ tự ghi.
func baselineCodes(t *testing.T, name, metric, topic string) []string {
	t.Helper()
	line := regexp.MustCompile(`name: ` + regexp.QuoteMeta(metric) + `,.*source_topic: ` +
		regexp.QuoteMeta(topic) + `, error_code: ([A-Z_]+)\}`)
	var codes []string
	for _, m := range line.FindAllStringSubmatch(vectorFile(t, name), -1) {
		codes = append(codes, m[1])
	}
	return codes
}

// sameSet so hai tập mã không kể thứ tự; báo lỗi kèm tên nơi chép tay.
func sameSet(t *testing.T, where string, got, want []string) {
	t.Helper()
	got, want = slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, hợp đồng = %v", where, got, want)
	}
}

// TestVectorErrorCodesMatchContracts đối chiếu mọi bản chép tay của tập mã
// lỗi trong cấu hình Vector với normcontract và sinkcontract.
func TestVectorErrorCodesMatchContracts(t *testing.T) {
	sameSet(t, "error_codes của event-normalize-dlq.vrl", vrlErrorCodes(t, "event-normalize-dlq.vrl"), normcontract.ErrorCodes)
	sameSet(t, "error_codes của event-sink-dlq.vrl", vrlErrorCodes(t, "event-sink-dlq.vrl"), sinkcontract.ErrorCodes)
	// Tên bộ đếm trong YAML chưa có tiền tố namespace "edr_" mà Vector thêm khi xuất.
	sameSet(t, "bộ đếm 0 của agent.events.raw (event-normalize.yaml)",
		baselineCodes(t, "event-normalize.yaml", "event_normalize_dlq_records_total", rawcontract.Topic), normcontract.RawErrorCodes)
	sameSet(t, "bộ đếm 0 của agent.scan (event-normalize.yaml)",
		baselineCodes(t, "event-normalize.yaml", "event_normalize_dlq_records_total", rawcontract.ScanTopic), normcontract.ScanErrorCodes)
	sameSet(t, "bộ đếm 0 của events.norm (event-sink.yaml)",
		baselineCodes(t, "event-sink.yaml", "event_sink_dlq_records_total", normcontract.Topic), sinkcontract.ErrorCodes)
}
