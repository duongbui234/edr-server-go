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

// timeoutCode là mã lỗi TIMEOUT_EXCEEDED của ClickHouse, trả trong header
// X-ClickHouse-Exception-Code khi truy vấn vượt max_execution_time của tài khoản.
const timeoutCode = "159"

// ErrQueryTimeout báo kho tự dừng truy vấn vì vượt giới hạn thời gian của tài
// khoản. Tách riêng để bên gọi trả "quá hạn" thay vì "kho hỏng": người dùng
// thu hẹp khoảng lọc là chạy được, còn kho hỏng thì phải chờ.
var ErrQueryTimeout = errors.New("kho dừng truy vấn quá hạn")

// Store là đường nối tới kho sự kiện bằng một tài khoản ClickHouse chỉ đọc.
// Dùng chung được cho nhiều goroutine; tạo một lần lúc khởi động.
type Store struct {
	endpoint url.URL       // Địa chỉ HTTP của ClickHouse trong mạng dữ liệu, không chứa mật khẩu.
	user     string        // Tài khoản kho của bên gọi; quyền và trần bộ nhớ theo tài khoản này (edr-users.xml).
	password string        // Chỉ đi trong header Authorization, không vào URL hay thông điệp lỗi.
	http     *http.Client  // Do bên gọi dựng: chứa cấu hình TLS và cách xử lý chuyển hướng.
	skew     time.Duration // Dung sai lệch đồng hồ khi so hạn lưu của dòng với giờ của lượt đọc.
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
	return &Store{endpoint: endpoint, user: user, password: password, http: client, skew: skew}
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
}

// query đọc các dòng sự kiện bằng readRows. Tham số và lỗi như hàm đó.
func (s *Store) query(ctx context.Context, sql string, params map[string]string, maxRows int) ([]storeRow, error) {
	return readRows[storeRow](ctx, s, sql, params, maxRows)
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
// Trả ErrQueryTimeout khi kho dừng vì quá hạn, lỗi của ctx hay của mạng, hoặc
// lỗi khi kho từ chối, trả thân hỏng, quá maxStoreResponse hay quá maxRows. Khi
// lỗi không trả dòng nào: trang thiếu mà không báo sẽ bị hiểu là đủ. Thông điệp
// lỗi không chép thân phản hồi của kho, vì nó có thể chứa giá trị của bộ lọc.
func readRows[T any](ctx context.Context, s *Store, sql string, params map[string]string, maxRows int) ([]T, error) {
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
	u := s.endpoint
	// Buộc kho chạy xong mới trả lời, nhờ vậy lỗi giữa chừng nằm ở mã HTTP
	// thay vì lẫn vào sau vài dòng kết quả đã gửi.
	u.RawQuery = url.Values{"wait_end_of_query": {"1"}}.Encode()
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
	if res.Header.Get("X-ClickHouse-Exception-Code") == timeoutCode {
		return nil, ErrQueryTimeout
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ClickHouse trả HTTP %d", res.StatusCode)
	}
	// Đọc chạm trần thì N về 0, và nhánh EOF bên dưới coi đó là lỗi.
	reader := &io.LimitedReader{R: res.Body, N: maxStoreResponse}
	decoder := json.NewDecoder(reader)
	var rows []T
	for {
		var row T
		if err := decoder.Decode(&row); err != nil {
			if errors.Is(err, io.EOF) && reader.N > 0 {
				return rows, nil
			}
			return nil, errors.New("phản hồi ClickHouse lỗi hoặc vượt giới hạn")
		}
		rows = append(rows, row)
		if len(rows) > maxRows {
			return nil, errors.New("phản hồi ClickHouse vượt số dòng")
		}
	}
}

// eligibleSQL loại khoá nguồn đang chặn trước khi xét hạn lưu. Gom khoảng theo
// Agent/luồng để so từng dòng với đúng danh sách khoảng của nó. Mọi bước sau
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
