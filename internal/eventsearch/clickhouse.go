package eventsearch

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	am "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
)

// storeTime là khuôn giờ Go cho tham số DateTime64(3, 'UTC') gửi
// ClickHouse: dạng cơ bản "YYYY-MM-DD hh:mm:ss" mà ClickHouse đọc với cấu
// hình mặc định, không kèm múi giờ vì kiểu tham số đã ghi UTC; ba chữ số sau
// dấu chấm giữ đúng độ phân giải mili giây của cột.
const storeTime = "2006-01-02 15:04:05.000"

// maxStoreResponse là trần byte đọc từ một phản hồi ClickHouse. Bằng giới
// hạn nhận mặc định 4 MiB của client gRPC ở API Gateway (grpc-go
// defaultClientMaxReceiveMessageSize): một trang lớn hơn thì Gateway cũng
// không nhận được, nên Event Search cắt sớm thay vì giữ cả phản hồi trong bộ
// nhớ.
const maxStoreResponse = 4 << 20

// readParameters kiểm toàn bộ ảnh chụp trước khi chạm kho và mã hoá phạm
// vi nhóm, UTC now và skew thành tham số kiểu ClickHouse. Không hoàn tất,
// quá kích thước hoặc có khoảng hỏng đều trả Unavailable, kể cả khi gọi ID.
func readParameters(req *es.ReadEventsRequest, now time.Time, skew time.Duration) (map[string]string, error) {
	snapshot := req.GetHolds()
	unavailable := status.Error(codes.Unavailable, "không áp dụng được ảnh chụp phạm vi chặn")
	if !snapshot.GetComplete() || len(snapshot.GetHolds()) > am.MaxUplinkHolds {
		return nil, unavailable
	}

	var holds strings.Builder
	holds.WriteByte('[')
	for i, h := range snapshot.GetHolds() {
		agent, err := uuid.Parse(h.GetAgentId())
		stream, epoch := h.GetStream(), h.GetQueueEpoch()
		_, knownStream := uplinkv1.Stream_name[int32(stream)] // Luồng 1–5 của 06.1; 0 là UNSPECIFIED.
		if err != nil || agent == uuid.Nil || stream == uplinkv1.Stream_STREAM_UNSPECIFIED || !knownStream ||
			(len(epoch) != 0 && len(epoch) != 16) || h.GetFirstSeq() < 1 || h.GetLastSeq() < h.GetFirstSeq() {
			return nil, unavailable
		}
		if i > 0 {
			holds.WriteByte(',')
		}
		// Chuỗi tuple chỉ gồm UUID và hex đã chuẩn hoá cùng ba số đã kiểm.
		fmt.Fprintf(&holds, "('%s',%d,'%s',%d,%d)", agent, stream, hex.EncodeToString(epoch), h.GetFirstSeq(), h.GetLastSeq())
	}
	holds.WriteByte(']')
	groups := make([]string, 0, len(req.GetActor().GetGroupIds()))
	for _, group := range req.GetActor().GetGroupIds() {
		id, err := uuid.Parse(group)
		if err != nil || id == uuid.Nil {
			return nil, status.Error(codes.PermissionDenied, "phạm vi nhóm không hợp lệ")
		}
		groups = append(groups, "'"+id.String()+"'")
	}
	return map[string]string{
		"holds": holds.String(), // Kể cả tập rỗng phải đến từ ảnh chụp hoàn tất.
		"now":   now.Format(storeTime), "skew_ms": strconv.FormatInt(skew.Milliseconds(), 10),
		"all_groups": strconv.FormatBool(req.GetActor().GetAllGroups()),
		"groups":     "[" + strings.Join(groups, ",") + "]",
	}, nil
}

// eligibleSQL loại khoá nguồn đang chặn trước khi xét hạn lưu. Gom khoảng theo
// Agent/luồng để so từng dòng với đúng danh sách khoảng của nó. Mọi bước dưới
// chỉ dùng eligible, kể cả khi xét lại bản sao ngoài khoảng lọc của ứng viên.
const eligibleSQL = `
WITH held AS (
    SELECT hold.1 AS agent_id, hold.2 AS stream, groupArray((hold.3, hold.4, hold.5)) AS ranges
    FROM (SELECT arrayJoin({holds:Array(Tuple(UUID, UInt8, String, Int64, Int64))}) AS hold)
    GROUP BY agent_id, stream
), eligible AS (
    SELECT e.*
    FROM ` + eventstorecontract.Database + "." + eventstorecontract.Table + ` AS e
    LEFT JOIN held ON e.agent_id = held.agent_id AND toUInt8(e.stream) = held.stream
    WHERE NOT arrayExists(r -> (r.1 = '' OR r.1 = e.queue_epoch)
        AND e.record_seq >= r.2 AND e.record_seq <= r.3, held.ranges)
      AND e.expires_at > {now:DateTime64(3, 'UTC')} + toIntervalMillisecond({skew_ms:Int64})
)`

// readStore tìm ứng viên rồi chọn một bản ghi trên mọi nhóm. Áp lại bộ
// lọc trên bản thắng trước khi giới hạn nhóm, chốt cursor và phân trang.
// ctx giới hạn cả lần đọc; params chứa dữ liệu bind, q là truy vấn đã kiểm.
func (s *Server) readStore(ctx context.Context, params map[string]string, q readQuery) (*es.ReadEventsResponse, error) {
	predicate := []string{"1"}
	if q.AgentID != "" {
		predicate = append(predicate, "agent_id = {agent:UUID}")
		params["agent"] = q.AgentID
	}
	if q.EventID != "" {
		predicate = append(predicate, "event_id = {event:FixedString(64)}")
		params["event"] = q.EventID
	}
	if q.ClassUID != 0 {
		predicate = append(predicate, "class_uid = {class:UInt32}")
		params["class"] = strconv.FormatUint(uint64(q.ClassUID), 10)
	}
	basis := "time" // Tên cột lấy từ hợp đồng, không nội suy giá trị người dùng.
	if q.TimeBasis == "received" {
		basis = "received_at"
	}
	if q.From != nil {
		predicate = append(predicate, basis+" >= {from:DateTime64(3, 'UTC')} AND "+basis+" < {to:DateTime64(3, 'UTC')}")
		params["from"], params["to"] = q.From.Format(storeTime), q.To.Format(storeTime)
	}
	where := strings.Join(predicate, " AND ")

	// Chỉ chi tiết cần đọc cột JSON. Với danh sách, cursor lọc sau chọn bản thắng,
	// để bản sao của dòng ở trang trước không trở lại bằng một giờ khác.
	raw := ""
	if q.EventID != "" {
		raw = ", raw"
	}
	sql := eligibleSQL + `, candidates AS (
    SELECT DISTINCT event_id FROM eligible WHERE ` + where + `
), first_write AS (
    SELECT event_id, argMin(
        tuple(agent_id, group_id, hostname, class_uid, status_id, ocsf_version, time, received_at, ingest_time` + raw + `),
        tuple(received_at, ingest_time, ingest_attempt_id)) AS first
    FROM eligible WHERE event_id IN candidates GROUP BY event_id
), chosen AS (
    SELECT event_id, first.1 AS agent_id, first.2 AS group_id, first.3 AS hostname, first.4 AS class_uid,
           first.5 AS status_id, first.6 AS ocsf_version, first.7 AS time, first.8 AS received_at, first.9 AS ingest_time`
	if q.EventID != "" {
		sql += ", first.10 AS raw"
	}
	sql += ` FROM first_write
) `
	projection := `event_id, agent_id, hostname, class_uid, status_id, ocsf_version,
    toUnixTimestamp64Milli(time) AS time_ms, toUnixTimestamp64Milli(received_at) AS received_at_ms,
    toUnixTimestamp64Milli(ingest_time) AS ingest_time_ms` + raw
	if q.LastIngest {
		// NULL khi tập rỗng, không trả mốc 1970 hoặc số bản ghi ngoài phạm vi.
		projection = "toUnixTimestamp64Milli(maxOrNull(ingest_time)) AS ingest_time_ms"
	}
	sql += "SELECT " + projection + " FROM chosen WHERE " + where + " AND ({all_groups:Bool} OR group_id IN {groups:Array(UUID)})"
	if q.Limit != 0 {
		if q.cursor.EventID != "" {
			sql += " AND (" + basis + ", event_id) < ({cursor_time:DateTime64(3, 'UTC')}, {cursor_id:FixedString(64)})"
			params["cursor_time"] = time.UnixMilli(q.cursor.TimeMS).UTC().Format(storeTime)
			params["cursor_id"] = q.cursor.EventID
		}
		sql += " ORDER BY " + basis + " DESC, event_id DESC LIMIT {limit:UInt32}"
		params["limit"] = strconv.FormatUint(uint64(q.Limit+1), 10) // Dòng dư dùng để báo còn trang.
	}
	rows, err := s.queryStore(ctx, sql+" FORMAT JSONEachRow", params)
	if err != nil {
		return nil, err
	}
	out := &es.ReadEventsResponse{}
	if q.LastIngest {
		if len(rows) == 1 && rows[0].IngestMS != nil {
			out.LastIngestAt = millisecondStamp(*rows[0].IngestMS)
		}
		return out, nil
	}

	for i, row := range rows {
		if !contract.ValidEventID(row.EventID) || row.IngestMS == nil {
			return nil, errors.New("dòng ClickHouse thiếu ID hoặc giờ ghi")
		}
		if q.Limit != 0 && i == int(q.Limit) {
			previous := rows[i-1]
			key := previous.TimeMS
			if basis == "received_at" {
				key = previous.ReceivedMS
			}
			cursor, err := json.Marshal(pageCursor{
				TimeMS: key, EventID: previous.EventID, // Khoá cuối đã trả, không dùng dòng đọc dư.
				Basis: q.TimeBasis, FromMS: q.From.UnixMilli(), ToMS: q.To.UnixMilli(),
			})
			if err != nil {
				return nil, err
			}
			out.NextCursor = base64.RawURLEncoding.EncodeToString(cursor)
			break
		}
		// item chỉ mang cột đã chiếu của lần ghi đầu (06.4 mục 5): định danh,
		// loại, ba mốc giờ; OCSF đầy đủ chỉ thêm ở tuyến chi tiết bên dưới.
		item := &es.EventItem{
			EventId:     row.EventID,                      // ID logic (06.4 mục 2), khoá của tuyến chi tiết.
			AgentId:     row.AgentID,                      // Bản cài gửi sự kiện.
			Hostname:    row.Hostname,                     // Tên máy lúc sự kiện phát sinh, do Agent ghi.
			ClassUid:    row.ClassUID,                     // Loại OCSF, khớp bộ lọc class_uid.
			StatusId:    row.StatusID,                     // Kết quả OCSF (thành công, thất bại...).
			OcsfVersion: row.OCSFVersion,                  // Phiên bản OCSF của bản ghi (1.4.0 ở M1).
			Time:        millisecondStamp(row.TimeMS),     // Giờ phát sinh, theo đồng hồ máy cài Agent.
			ReceivedAt:  millisecondStamp(row.ReceivedMS), // Giờ Agent Gateway nhận lô.
			IngestTime:  millisecondStamp(*row.IngestMS),  // Giờ Event sink ghi kho của lần ghi đầu.
		}
		if q.EventID != "" {
			item.OcsfJson, err = projectOCSF(row.Raw)
			if err != nil {
				return nil, err
			}
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// storeRow chỉ đọc các cột đã chiếu; ingest_time_ms của truy vấn mốc có thể NULL.
// Mỗi dòng JSONEachRow của ClickHouse giải mã vào một storeRow; tên JSON là
// bí danh cột trong SQL cố định ở trên.
type storeRow struct {
	EventID     string `json:"event_id"`       // ID logic của sự kiện (06.4 mục 2).
	AgentID     string `json:"agent_id"`       // UUID bản cài.
	Hostname    string `json:"hostname"`       // Tên máy do Agent ghi.
	ClassUID    uint32 `json:"class_uid"`      // Loại OCSF.
	StatusID    uint32 `json:"status_id"`      // Kết quả OCSF.
	OCSFVersion string `json:"ocsf_version"`   // Phiên bản OCSF.
	TimeMS      int64  `json:"time_ms"`        // Giờ phát sinh, mili giây Unix.
	ReceivedMS  int64  `json:"received_at_ms"` // Giờ Agent Gateway nhận, mili giây Unix.
	IngestMS    *int64 `json:"ingest_time_ms"` // Giờ ghi kho của lần ghi đầu; nil ở truy vấn mốc khi chưa có dòng nào.
	Raw         string `json:"raw"`            // JSON OCSF đầy đủ, chỉ có ở truy vấn chi tiết; projectOCSF chiếu lại.
}

// queryStore gửi SQL cố định và tham số trong thân multipart để snapshot
// lớn không đi qua URL. Trả lỗi an toàn nếu kho từ chối, hết hạn hoặc trả thân lỗi.
func (s *Server) queryStore(ctx context.Context, sql string, params map[string]string) ([]storeRow, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("query", sql); err != nil {
		return nil, err
	}
	for name, value := range params {
		if err := form.WriteField("param_"+name, value); err != nil {
			return nil, err
		}
	}
	if err := form.Close(); err != nil {
		return nil, err
	}
	u := s.store
	// Yêu cầu HTTP báo lỗi sau khi ClickHouse hoàn thành cả truy vấn.
	u.RawQuery = url.Values{"wait_end_of_query": {"1"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.SetBasicAuth(eventstorecontract.EventSearchUser, s.password)
	res, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.Header.Get("X-ClickHouse-Exception-Code") == "159" { // TIMEOUT_EXCEEDED từ giới hạn phía kho.
		return nil, status.Error(codes.DeadlineExceeded, "kho dừng truy vấn quá hạn")
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ClickHouse trả HTTP %d", res.StatusCode)
	}
	// Cắt trước giới hạn thông điệp gRPC; không trả trang nếu kho gửi thừa.
	reader := &io.LimitedReader{R: res.Body, N: maxStoreResponse}
	decoder := json.NewDecoder(reader)
	var rows []storeRow
	for {
		var row storeRow
		if err := decoder.Decode(&row); err != nil {
			if errors.Is(err, io.EOF) && reader.N > 0 {
				return rows, nil
			}
			return nil, errors.New("phản hồi ClickHouse lỗi hoặc vượt giới hạn")
		}
		rows = append(rows, row)
		if len(rows) > contract.MaxPage+1 {
			return nil, errors.New("phản hồi ClickHouse vượt số dòng")
		}
	}
}

// ocsfFields liệt kê các trường công khai của đối tượng OCSF. Giá trị nil
// chỉ cho phép giá trị vô hướng, kể cả khi kho chứa đối tượng ở đường dẫn đó.
// Danh sách theo các trường mapping của 06.4 mục 3 ("Chi tiết chỉ chiếu các
// trường đã định nghĩa cho tra cứu"): khoá nguồn (stream, queue_epoch, seq),
// protobuf gốc và thông tin DLQ không có ở đây nên không ra API.
type ocsfFields map[string]ocsfFields

var (
	// ocsfUser là đối tượng User của OCSF rút gọn: tên và SID.
	ocsfUser = ocsfFields{"name": nil, "uid": nil}
	// ocsfPID là Process chỉ còn PID, dùng khi 06.4 chỉ ánh xạ PID (tiến
	// trình cha, actor, evidences).
	ocsfPID = ocsfFields{"pid": nil}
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
	// Detection Finding, Scan, File Remediation) cùng phần mở rộng edr.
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
			"integrity_id": nil, "parent_process": ocsfPID, "user": ocsfUser, "file": ocsfFile,
		},
		"actor":           {"process": ocsfPID, "user": ocsfUser, "app_name": nil},
		"module":          {"file": ocsfFile, "load_type_id": nil},
		"connection_info": {"direction_id": nil, "protocol_num": nil},
		"file":            ocsfFile,
		"win_service":     {"name": nil, "cmd_line": nil, "service_start_name": nil},
		"job":             {"name": nil, "cmd_line": nil, "file": ocsfFile, "user": ocsfUser},
		"finding_info":    {"uid": nil, "types": nil},
		"scan":            {"uid": nil, "type_id": nil},
		"evidences":       {"file": ocsfFile, "process": ocsfPID},
		"edr": {"windows_event_id": nil, "run_as": nil, "signer_subject": nil,
			"item_id": nil, "tamper_type": nil, "tamper_process_id": nil},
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
