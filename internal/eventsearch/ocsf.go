package eventsearch

import (
	"encoding/json"
	"errors"
)

// ocsfFields liệt kê các trường công khai của đối tượng OCSF. Giá trị nil
// chỉ cho phép giá trị vô hướng, kể cả khi kho chứa đối tượng ở đường dẫn đó.
// Danh sách theo các trường mapping của 06.4 mục 3 ("Chi tiết chỉ chiếu các
// trường đã định nghĩa cho tra cứu"): khoá nguồn (stream, queue_epoch, seq),
// protobuf gốc và thông tin DLQ không có ở đây nên không ra API.
type ocsfFields map[string]ocsfFields

var (
	// ocsfUser là đối tượng User của OCSF rút gọn: tên và SID.
	ocsfUser = ocsfFields{"name": nil, "uid": nil}
	// ocsfPID là Process chỉ còn PID, dùng khi 06.4 chỉ ánh xạ PID (actor,
	// evidences).
	ocsfPID = ocsfFields{"pid": nil}
	// ocsfParent là tiến trình cha: PID và giờ tạo (LLD 9.9 mục 9.1). Thiếu
	// created_time ở đây thì chi tiết sự kiện và tệp JSON bỏ mất nó.
	ocsfParent = ocsfFields{"pid": nil, "created_time": nil}
	// ocsfFile là đối tượng File của OCSF: tên, đường dẫn, loại, cỡ, hash,
	// chủ sở hữu và thuật toán chữ ký.
	ocsfFile = ocsfFields{
		"name": nil, "path": nil, "type_id": nil, "size": nil,
		"hashes":    {"algorithm_id": nil, "value": nil},
		"owner":     {"name": nil},
		"signature": {"algorithm_id": nil},
	}
	// ocsfDetail là gốc của danh sách: trường cấp sự kiện của mọi class 06.4
	// mục 3 (Authentication, Process, Module, Network, File, Service, Job,
	// Detection Finding, Scan, File Remediation, Device Inventory, Application
	// Lifecycle) cùng phần mở rộng edr. Trong edr, detection_type, inventory và
	// app_block là của LLD 9.4 mục 8.2: vì sao tệp bị cách ly, số đếm của một phần
	// bản kê, và mục policy đã chặn một chương trình. app và edr.uninstall là của
	// tin gỡ Agent (LLD 9.7 mục 8.5): phần mềm bị gỡ, và giờ hết hạn của mã đã dùng.
	ocsfDetail = ocsfFields{
		"category_uid": nil, "class_uid": nil, "type_uid": nil, "activity_id": nil,
		"status_id": nil, "severity_id": nil, "time": nil, "logon_type": nil, "logon_type_id": nil,
		"action_id": nil, "disposition_id": nil, "is_alert": nil,
		"num_files": nil, "num_detections": nil, "command_uid": nil,
		"metadata": {
			"version": nil, "product": {"name": nil, "vendor_name": nil},
			"extensions": {"name": nil, "uid": nil, "version": nil}, "profiles": nil,
		},
		"user": ocsfUser, "src_endpoint": {"ip": nil, "port": nil}, "dst_endpoint": {"ip": nil, "port": nil},
		"process": {
			"pid": nil, "name": nil, "cmd_line": nil, "created_time": nil, "terminated_time": nil,
			"integrity_id": nil, "parent_process": ocsfParent, "user": ocsfUser, "file": ocsfFile,
		},
		"actor":           {"process": ocsfPID, "user": ocsfUser, "app_name": nil},
		"module":          {"file": ocsfFile, "load_type_id": nil},
		"connection_info": {"direction_id": nil, "protocol_num": nil},
		"file":            ocsfFile,
		"win_service":     {"name": nil, "cmd_line": nil, "service_start_name": nil},
		"job":             {"name": nil, "cmd_line": nil, "file": ocsfFile, "user": ocsfUser},
		"finding_info":    {"uid": nil, "types": nil},
		"scan":            {"uid": nil, "type_id": nil},
		"app":             {"name": nil, "vendor_name": nil},
		"evidences":       {"file": ocsfFile, "process": ocsfPID},
		"edr": {"windows_event_id": nil, "run_as": nil, "signer_subject": nil,
			"item_id": nil, "tamper_type": nil, "tamper_process_id": nil,
			"detection_type": nil,
			"inventory":      {"uid": nil, "part": nil, "part_count": nil, "num_items": nil},
			"app_block":      {"kind": nil, "value": nil, "attempts": nil},
			"uninstall":      {"code_expires_at": nil}},
	}
)

// projectOCSF chiếu JSON raw từ ClickHouse theo danh sách trường của 06.4.
// Khoá nguồn, protobuf và DLQ không có trong danh sách. Dữ liệu không phải
// đối tượng JSON làm cả lượt đọc chi tiết lỗi.
func projectOCSF(raw string) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil || fields == nil {
		return nil, errors.New("JSON OCSF trong kho không hợp lệ")
	}
	return json.Marshal(ocsfDetail.project(fields))
}

// project giữ đúng trường allowlist từ fields, kể cả từng phần tử trong mảng
// OCSF (ví dụ hashes, evidences). Bỏ giá trị sai hình dạng; không có lỗi.
func (allowed ocsfFields) project(fields map[string]json.RawMessage) map[string]any {
	out := make(map[string]any)
	for name, children := range allowed {
		value := fields[name]
		if len(value) == 0 {
			continue
		}
		if value[0] == '[' {
			var items []json.RawMessage
			if json.Unmarshal(value, &items) == nil {
				clean := make([]any, 0, len(items))
				for _, item := range items {
					if projected := children.projectValue(item); projected != nil {
						clean = append(clean, projected)
					}
				}
				out[name] = clean
			}
		} else if projected := children.projectValue(value); projected != nil {
			out[name] = projected
		}
	}
	return out
}

// projectValue chiếu một đối tượng OCSF hoặc giữ một giá trị vô hướng theo
// allowed. Giá trị sai kiểu, kể cả mảng lồng nhau, trả nil.
func (allowed ocsfFields) projectValue(value json.RawMessage) any {
	if allowed == nil {
		if value[0] != '{' && value[0] != '[' {
			return value
		}
		return nil
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(value, &object) != nil || object == nil {
		return nil
	}
	return allowed.project(object)
}
