package storetls

import (
	"errors"
	"os"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl/scram"
)

// KafkaOptionsFromEnv đọc tên, mật khẩu SCRAM và đường dẫn CA của service
// hiện tại. Trả tuỳ chọn dùng cho mọi kết nối đến Redpanda, hoặc lỗi nếu
// thiếu danh tính hay CA không đọc được. Lỗi không chứa mật khẩu.
func KafkaOptionsFromEnv() ([]kgo.Opt, error) {
	user, password := os.Getenv("EDR_KAFKA_USER"), os.Getenv("EDR_KAFKA_PASSWORD")
	if user == "" || password == "" {
		return nil, errors.New("cần EDR_KAFKA_USER và EDR_KAFKA_PASSWORD để kết nối Redpanda")
	}
	config, err := ClientConfig(os.Getenv("EDR_KAFKA_CA_FILE"))
	if err != nil {
		return nil, err
	}
	return []kgo.Opt{
		kgo.DialTLSConfig(config), // Kiểm CA và tên từng broker Kafka báo trong metadata.
		kgo.SASL(scram.Auth{User: user, Pass: password}.AsSha256Mechanism()), // ACL dựa trên user SCRAM.
	}, nil
}
