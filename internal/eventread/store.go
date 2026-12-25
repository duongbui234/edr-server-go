// Package eventread đọc kho sự kiện ClickHouse theo hợp đồng 06.4 mục 5: bỏ
// phạm vi đang bị chặn, bỏ dòng hết hạn, chọn lần ghi đầu trên mọi nhóm rồi áp
// lại điều kiện. Event Search và Detection engine dùng chung gói này, nên hợp
// đồng chỉ viết một lần: sửa một bên quên bên kia sẽ làm lộ dữ liệu đang bị
// chặn sau khôi phục, hoặc sinh cảnh báo từ nó (ADR 0001, LLD 06.16 mục 9).
//
// Đây là thư viện chỉ đọc, không phải container: không giữ dữ liệu, không ghi
// kho, không biết gRPC hay quyền của người dùng. Trình tự dùng:
//
//	holds, err := eventread.NewHolds(phản hồi GetUplinkHolds, giờ gọi)
//	view, err := eventread.Open(store, holds, scope, now)
//	events, next, err := view.Page(ctx, filter, after, limit)
package eventread

import (
	"bytes"
	"context"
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
// không nhận được, nên cắt sớm thay vì giữ cả phản hồi trong bộ nhớ.
const maxStoreResponse = 4 << 20

// Mã lỗi của ClickHouse, trả trong header X-ClickHouse-Exception-Code.
const (
	timeoutCode = "159" // TIMEOUT_EXCEEDED: truy vấn vượt max_execution_time của tài khoản.
	memoryCode  = "241" // MEMORY_LIMIT_EXCEEDED: vượt trần của truy vấn, hoặc cả kho hết bộ nhớ.
)

// ErrQueryTimeout báo kho tự dừng truy vấn vì vượt giới hạn thời gian của tài
// khoản. Tách riêng để bên gọi trả "quá hạn" thay vì "kho hỏng": người dùng
// thu hẹp khoảng lọc là chạy được, còn kho hỏng thì phải chờ.
var ErrQueryTimeout = errors.New("kho dừng truy vấn quá hạn")

// errTooLong báo phản hồi dài hơn maxStoreResponse.
var errTooLong = errors.New("phản hồi ClickHouse vượt giới hạn")

// refusal là lỗi khi kho nhận truy vấn rồi từ chối hoặc dừng giữa chừng.
type refusal struct {
	status   int    // Mã HTTP.
	code     string // Mã lỗi của ClickHouse; rỗng khi kho không gửi.
	perQuery bool   // Chỉ với memoryCode: truy vấn này vượt trần của chính nó, không phải cả kho hết bộ nhớ.
}

// Error chỉ nêu mã. Thân phản hồi của kho có thể chép giá trị của bộ lọc.
func (e *refusal) Error() string {
	return fmt.Sprintf("ClickHouse trả HTTP %d (mã lỗi %q)", e.status, e.code)
}

// escapeParam viết giá trị theo cách ClickHouse đọc tham số HTTP: dạng văn bản có
// dấu \ thoát. Không thoát thì đường dẫn Windows và mẫu ILIKE bị đọc thành chuỗi khác.
var escapeParam = strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`, "\r", `\r`)

// Store là đường nối tới kho sự kiện bằng một tài khoản ClickHouse chỉ đọc.
// Dùng chung được cho nhiều goroutine; tạo một lần lúc khởi động.
type Store struct {
	endpoint url.URL       // Địa chỉ HTTP của ClickHouse trong mạng dữ liệu, không chứa mật khẩu.
	user     string        // Tài khoản kho của bên gọi; quyền và trần bộ nhớ theo tài khoản này (edr-users.xml).
	password string        // Chỉ đi trong header Authorization, không vào URL hay thông điệp lỗi.
	http     *http.Client  // Do bên gọi dựng: chứa cấu hình TLS và cách xử lý chuyển hướng.
	skew     time.Duration // Dung sai lệch đồng hồ khi so hạn lưu của dòng với giờ của lượt đọc.
	// horizon có đúng một chỗ: mỗi lúc chỉ một câu hỏi mốc an toàn của Store này tới kho
	// (Horizon). Thiếu nó thì số câu đồng thời lớn theo số người mở Console.
	horizon chan struct{}
}

// NewStore giữ thông tin nối kho, chưa mở kết nối nào.
//
//   - endpoint: URL http hoặc https bên gọi đã kiểm, không có thông tin đăng nhập.
//   - user, password: tài khoản chỉ đọc của container (hợp đồng
//     eventstorecontract và cấu hình triển khai).
//   - client: phải có CheckRedirect không đi theo chuyển hướng, nếu không
//     truy vấn và mật khẩu có thể bị chuyển sang máy khác.
//   - skew: dung sai không âm, tròn mili giây, giữa đồng hồ container này và
//     đồng hồ của bên ghi hạn lưu.
func NewStore(endpoint url.URL, user, password string, client *http.Client, skew time.Duration) *Store {
	return &Store{
		endpoint: endpoint,               // Nơi gửi mọi câu truy vấn.
		user:     user,                   // Tài khoản chỉ đọc của container.
		password: password,               // Chỉ đi trong header Authorization.
		http:     client,                 // Cấu hình TLS và chuyển hướng của bên gọi.
		skew:     skew,                   // Dung sai khi so hạn lưu.
		horizon:  make(chan struct{}, 1), // Một chỗ cho câu hỏi mốc an toàn.
	}
}

// storeRow chỉ đọc các cột đã chiếu; cột câu truy vấn không chọn thì giữ giá trị 0.
// Mỗi dòng JSONEachRow của ClickHouse giải mã vào một storeRow; tên JSON là
// bí danh cột trong SQL cố định ở view.go.
type storeRow struct {
	EventID     string `json:"event_id"`       // ID logic của sự kiện (06.4 mục 2).
	AgentID     string `json:"agent_id"`       // UUID bản cài.
	Hostname    string `json:"hostname"`       // Tên máy do Agent ghi.
	ClassUID    uint32 `json:"class_uid"`      // Loại OCSF.
	StatusID    uint32 `json:"status_id"`      // Kết quả OCSF.
	OCSFVersion string `json:"ocsf_version"`   // Phiên bản OCSF.
	TimeMS      int64  `json:"time_ms"`        // Giờ phát sinh, mili giây Unix. Câu tìm mép cửa sổ của readNewest đặt giờ sắp xếp ở đây.
	ReceivedMS  int64  `json:"received_at_ms"` // Giờ Agent Gateway nhận, mili giây Unix.
	IngestMS    int64  `json:"ingest_time_ms"` // Giờ ghi kho của lần ghi đầu, mili giây Unix.
	Raw         string `json:"raw"`            // JSON OCSF đầy đủ, chỉ có ở truy vấn một sự kiện.

	QuarantineItem string `json:"quarantine_item"` // edr.item_id của sự kiện, chỉ có ở truy vấn theo ID.
}

// query đọc các dòng sự kiện bằng readRows. Tham số và lỗi như hàm đó.
func (s *Store) query(ctx context.Context, sql string, params map[string]string, maxRows int) ([]storeRow, error) {
	return readRows[storeRow](ctx, s, sql, params, maxRows)
}

// externalTable là bảng tạm đi kèm một câu (external data của ClickHouse): dữ liệu quá dài
// cho tham số, như 50.000 khoá IoC, đi cùng yêu cầu và chỉ sống trong câu đó. Tài khoản
// chỉ đọc vẫn gửi được.
type externalTable struct {
	name      string // Tên bảng mà câu SQL dùng.
	structure string // Cột và kiểu, ví dụ "k UInt64".
	format    string // Định dạng của data, ví dụ "RowBinary".
	data      []byte // Nội dung bảng theo format.
}

// readRows gửi SQL cố định cùng tham số tới kho và đọc hết kết quả vào bộ nhớ.
// T là khuôn của một dòng JSONEachRow; tên JSON của T là bí danh cột trong sql.
//
//   - s: kho và tài khoản để nối.
//   - sql: câu truy vấn của gói này, không bao giờ ghép giá trị từ ngoài.
//   - params: giá trị cho các chỗ {tên:Kiểu} trong sql. Đi trong thân
//     multipart vì danh sách phạm vi chặn có thể dài hơn giới hạn của URL.
//   - maxRows: số dòng nhiều nhất mà LIMIT trong sql cho phép; kho gửi nhiều hơn là lỗi.
//
// Trả ErrQueryTimeout khi kho dừng vì quá hạn, *refusal khi kho từ chối, errTooLong
// khi phản hồi quá trần byte (maxStoreResponse), lỗi của ctx hay của mạng, hoặc lỗi khi thân
// hỏng hay quá maxRows. Khi lỗi không trả dòng nào: trang thiếu mà không báo sẽ bị
// hiểu là đủ. Thông điệp lỗi không chép thân phản hồi của kho, vì nó có thể chứa
// giá trị của bộ lọc.
func readRows[T any](ctx context.Context, s *Store, sql string, params map[string]string, maxRows int) ([]T, error) {
	return readRowsWithin[T](ctx, s, sql, params, maxRows, 0, maxStoreResponse)
}

// readRowsWithin là readRows với hạn riêng cho một câu: kho tự dừng câu sau seconds
// giây bằng mã 159. seconds bằng 0 thì giữ hạn của tài khoản. Chỉ tài khoản có
// <constraints> cho max_execution_time mới gửi được (edr_event_search, mục 9.9
// của LLD 5.2), và không quá trần của hồ sơ. maxBytes là trần byte của phản hồi.
// tables là các bảng tạm đi kèm câu.
func readRowsWithin[T any](ctx context.Context, s *Store, sql string, params map[string]string, maxRows, seconds int, maxBytes int64, tables ...externalTable) ([]T, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("query", sql); err != nil {
		return nil, err
	}
	for name, value := range params {
		if err := form.WriteField("param_"+name, escapeParam.Replace(value)); err != nil {
			return nil, err
		}
	}
	for _, table := range tables {
		// Phần có tên tệp được kho đọc như bảng tạm mang tên trường của nó.
		part, err := form.CreateFormFile(table.name, table.name)
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(table.data); err != nil {
			return nil, err
		}
	}
	if err := form.Close(); err != nil {
		return nil, err
	}
	u := s.endpoint
	// Buộc kho chạy xong mới trả lời, nhờ vậy lỗi giữa chừng nằm ở mã HTTP
	// thay vì lẫn vào sau vài dòng kết quả đã gửi.
	settings := url.Values{"wait_end_of_query": {"1"}}
	if seconds > 0 {
		// Đóng kết nối HTTPS không huỷ được câu đang chạy trên kho, nên hạn đi cùng câu.
		settings.Set("max_execution_time", strconv.Itoa(seconds))
	}
	for _, table := range tables {
		// Khuôn của bảng tạm chỉ đọc được từ URL.
		settings.Set(table.name+"_structure", table.structure)
		settings.Set(table.name+"_format", table.format)
	}
	u.RawQuery = settings.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.SetBasicAuth(s.user, s.password)
	res, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }() // Chỉ đọc: lỗi đóng thân không đổi kết quả đã kiểm.
	code := res.Header.Get("X-ClickHouse-Exception-Code")
	if code == timeoutCode {
		return nil, ErrQueryTimeout
	}
	if code != "" || res.StatusCode != http.StatusOK {
		// Mã 241 dùng chung cho truy vấn quá nặng và cho cả kho hết bộ nhớ; chỉ câu
		// chữ cho biết là loại nào. Đọc một đoạn đầu là đủ, lỗi đọc thì coi như cả kho.
		head, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
		return nil, &refusal{status: res.StatusCode, code: code, perQuery: code == memoryCode && bytes.Contains(head, []byte("Query memory limit exceeded"))}
	}
	// Đọc chạm trần thì N về 0, và nhánh lỗi bên dưới phân biệt được với thân hỏng.
	reader := &io.LimitedReader{R: res.Body, N: maxBytes}
	decoder := json.NewDecoder(reader)
	var rows []T
	for {
		var row T
		if err := decoder.Decode(&row); err != nil {
			switch {
			case reader.N <= 0:
				return nil, errTooLong
			case errors.Is(err, io.EOF):
				return rows, nil
			case ctx.Err() != nil:
				return nil, ctx.Err() // Bên gọi dừng giữa lúc đọc thân, kho không có lỗi.
			}
			return nil, errors.New("phản hồi ClickHouse hỏng")
		}
		rows = append(rows, row)
		if len(rows) > maxRows {
			return nil, errors.New("phản hồi ClickHouse vượt số dòng")
		}
	}
}

// searchColumns là tám cột MATERIALIZED của migration kho 00003 (LLD 9.9 mục 3) mà
// internal/pipe đọc thay cho JSON. SELECT * không gồm cột MATERIALIZED, và mỗi bước
// sau chỉ thấy cột mà bước trước chọn ra, nên eligibleSQL và carried (scan.go) đều
// phải ghi tên chúng; thiếu thì kho từ chối câu với UNKNOWN_IDENTIFIER.
var searchColumns = []string{
	"process_name", "process_cmd_line", "process_file_path", "file_path",
	"dst_ip", "process_pid", "parent_pid", "actor_pid",
}

// eligibleSQL là eligibleSelect với tám cột tìm kiếm, dùng cho mọi câu trừ câu đối chiếu IoC.
var eligibleSQL = eligibleSelect(searchColumns)

// eligibleSelect loại khoá nguồn đang chặn trước khi xét hạn lưu. Gom khoảng theo
// Agent/luồng để so từng dòng với đúng danh sách khoảng của nó. Mọi bước sau
// chỉ dùng eligible, kể cả khi xét lại bản sao ngoài khoảng lọc của ứng viên. Kho chỉ
// đọc cột nào câu ngoài cùng dùng, nên chọn thêm cột không làm câu khác chậm đi.
// columns là các cột MATERIALIZED cần thêm, là hằng trong mã.
func eligibleSelect(columns []string) string {
	return `
WITH held AS (
    SELECT hold.1 AS agent_id, hold.2 AS stream, groupArray((hold.3, hold.4, hold.5)) AS ranges
    FROM (SELECT arrayJoin({holds:Array(Tuple(UUID, UInt8, String, Int64, Int64))}) AS hold)
    GROUP BY agent_id, stream
), eligible AS (
    SELECT e.*, e.` + strings.Join(columns, ", e.") + `
    FROM ` + eventstorecontract.Database + "." + eventstorecontract.Table + ` AS e
    LEFT JOIN held ON e.agent_id = held.agent_id AND toUInt8(e.stream) = held.stream
    WHERE NOT arrayExists(r -> (r.1 = '' OR r.1 = e.queue_epoch)
        AND e.record_seq >= r.2 AND e.record_seq <= r.3, held.ranges)
      AND e.expires_at > {now:DateTime64(3, 'UTC')} + toIntervalMillisecond({skew_ms:Int64})
)`
}
