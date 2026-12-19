package agentgateway

import (
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
)

// TestDownlinkConsumerReadsWithoutGroup kiểm consumer agent.downlink của
// Gateway đọc thẳng các partition, không vào consumer group. Mỗi tiến trình
// cần mọi bản tin và luôn bắt đầu ở cuối topic, nên group chỉ để lại một
// group mồ côi trong Redpanda sau mỗi lần khởi động.
func TestDownlinkConsumerReadsWithoutGroup(t *testing.T) {
	// Cổng 9 (discard) không có broker; kgo chỉ kết nối khi bắt đầu đọc.
	client, err := NewDownlinkConsumer([]string{"127.0.0.1:9"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if group, _ := client.OptValue(kgo.ConsumerGroup).(string); group != "" {
		t.Fatalf("consumer agent.downlink vào group %q", group)
	}
}
