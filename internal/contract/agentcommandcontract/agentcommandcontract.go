// Package agentcommandcontract là hợp đồng của topic agent.cmdresult: Agent
// Gateway ghi mỗi ảnh chụp lệnh của Agent thành một bản tin, Agent Management
// đọc để cập nhật lệnh (LLD 9.3 mục 6.4).
package agentcommandcontract

import (
	"errors"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/recordcontract"
)

const (
	// ResultTopic mang kết quả lệnh, key là agent_id, giữ 7 ngày.
	ResultTopic = "agent.cmdresult"
	// ResultGroup là consumer group của Agent Management trên ResultTopic.
	ResultGroup = "edr-agent-management-cmdresult-v1"
	// ScanGroup là consumer group của Agent Management trên agent.scan, tách
	// với group của Event normalize để hai bên đọc độc lập.
	ScanGroup = "edr-agent-management-scan-v1"

	// typeResult và version1 là giá trị hai header edr-type, edr-version.
	typeResult = "command-result"
	version1   = "1"
)

// ErrorCodes trả các mã lỗi vĩnh viễn mà Classify và bên đọc dùng làm nhãn số
// đo. Mỗi lần gọi trả một slice mới.
func ErrorCodes() []string { return recordcontract.ErrorCodes() }

// ResultHeaders trả hai header Gateway gắn vào mỗi AgentCommandResult.
func ResultHeaders() []kgo.RecordHeader {
	return recordcontract.Type{Name: typeResult, Version: version1}.Headers()
}

// Classify kiểm header của một bản ghi trên ResultTopic trước khi giải mã.
//
// Tham số:
//   - headers: header của bản ghi Kafka; header ngoài hợp đồng bị bỏ qua.
//
// Trả "" khi đúng loại command-result/1. Trả mã lỗi của recordcontract khi
// thiếu hoặc lặp header, loại lạ hay phiên bản lạ; lỗi này vĩnh viễn, đọc lại
// không khác. Topic này không có bản tin Phase 1 nên thiếu cả hai header cũng
// là lỗi.
func Classify(headers []kgo.RecordHeader) string {
	header, found, code := recordcontract.ReadType(headers)
	switch {
	case code != "":
		return code
	case !found:
		return recordcontract.ErrorMissingHeader
	case header.Name != typeResult:
		return recordcontract.ErrorUnknownType
	case header.Version != version1:
		return recordcontract.ErrorUnsupportedVersion
	}
	return ""
}

// Validate kiểm phần do Gateway điền trong một bản tin kết quả lệnh. Nội dung
// Agent gửi (mã lệnh, trạng thái, lý do) không kiểm ở đây: bên đọc đếm riêng
// từng loại sai rồi bỏ qua (LLD 9.3 mục 5.2).
//
// Trả nil khi hợp lệ; lỗi mô tả trường sai, thử lại không bao giờ thành công.
func Validate(result *amv1.AgentCommandResult) error {
	switch {
	case !agentpresencecontract.ValidGatewayInstanceID(result.GetGatewayInstanceId()):
		return errors.New("gateway_instance_id sai dạng")
	case !canonicalID(result.GetSession().GetAgentId()):
		return errors.New("agent_id sai dạng")
	case !canonicalID(result.GetSession().GetSessionId()):
		return errors.New("session_id sai dạng")
	case !canonicalID(result.GetInstallId()):
		return errors.New("install_id sai dạng")
	case len(result.GetQueueEpoch()) != agentpresencecontract.QueueEpochBytes:
		return errors.New("queue_epoch phải dài 16 byte")
	case result.GetRecordSeq() < 1:
		return errors.New("record_seq phải từ 1")
	case result.GetReceivedAtUnixMs() <= 0:
		return errors.New("received_at_unix_ms phải dương")
	case result.GetResult() == nil:
		return errors.New("thiếu nội dung kết quả")
	}
	return nil
}

// canonicalID kiểm id là UUID khác 0 ở dạng 36 ký tự chữ thường có gạch nối,
// đúng dạng Gateway phát. Trả false cho mọi dạng khác mà uuid.Parse còn nhận.
func canonicalID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed != uuid.Nil && parsed.String() == id
}
