package eventread

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
)

// ErrTooHeavy báo kho không đọc nổi lát vì quá thời gian hoặc quá bộ nhớ của tài
// khoản, hoặc kết quả dài quá maxStoreResponse. Bên gọi đọc lại lát ngắn hơn, hoặc
// đọc gọn (LLD 06.16 mục 4.2).
var ErrTooHeavy = errors.New("lát đọc quá nặng")

// ProgramError báo câu truy vấn của luật hỏng, ví dụ sai kiểu dữ liệu. Đọc lại
// bao nhiêu lần cũng vẫn lỗi, khác với lỗi mạng hay kho đang dừng.
type ProgramError struct {
	Code string // Mã lỗi của ClickHouse. Không kèm thông điệp, vì thông điệp có thể chép giá trị trong sự kiện.
}

// Error trả lý do kèm mã, để ghi log và cột scan_task.last_error.
func (e *ProgramError) Error() string {
	return "truy vấn của luật hỏng (ClickHouse " + e.Code + ")"
}

// Slice là một lát đọc theo giờ ghi kho, gồm From và không gồm To.
type Slice struct {
	From, To time.Time // Hai đầu lát, theo đồng hồ ClickHouse.
	Until    time.Time // Cận ngữ cảnh của luật đếm. Bằng To, trừ khoảng trống có context_to: đặt bằng To ở đó thì bỏ sót (LLD 06.16 mục 4.6).
	Since    time.Time // Luật đếm coi phần từ Since tới From là đã quét, nên không trả lại.
	Only     Holds     // Khác rỗng: chỉ dòng thuộc các khoảng vừa gỡ chặn được coi là mới.
	Compact  bool      // Đọc gọn (mục 4.2): không hết bộ nhớ, nhưng kết quả có thể thiếu.
}

// Empty cho biết lát không có gì để đọc: mốc an toàn chưa qua mốc của luật.
func (s Slice) Empty() bool { return !s.To.After(s.From) }

// Result là kết quả đọc một lát bằng nhiều chương trình. Chương trình được gọi
// bằng số thứ tự trong lô, tính từ 0.
type Result struct {
	Matches []Match       // Sự kiện khớp của mọi chương trình không vượt trần. Một sự kiện khớp hai luật thì có hai phần tử.
	TooMany []int         // Chương trình khớp quá nhiều sự kiện trong một lát. Kết quả của chúng thiếu nên không nằm trong Matches.
	Took    time.Duration // Thời gian kho chạy truy vấn, để biết lát kế tiếp nên dài hay ngắn.
}

// Match là một sự kiện khớp một luật. Mọi trường lấy từ lần ghi đầu của sự kiện.
type Match struct {
	Program     int                        // Chương trình đã khớp, theo thứ tự trong lô.
	EventID     alertcontract.EventID      // ID logic của sự kiện (06.4 mục 2). Hai bản sao có cùng ID.
	AgentID     uuid.UUID                  // Bản cài gửi sự kiện, từ chứng chỉ mTLS.
	GroupID     uuid.UUID                  // Nhóm lúc nhận, dùng để phân quyền.
	Hostname    string                     // Tên Máy do Agent ghi. Dữ liệu tự khai, có thể là chuỗi bất kỳ.
	Time        time.Time                  // Giờ phát sinh, theo đồng hồ của Máy.
	ExpiresAt   time.Time                  // Hạn lưu của sự kiện.
	Entity      string                     // Thực thể đã chuẩn hoá và ghép (LLD 06.16 mục 8.1). Do kẻ tấn công kiểm soát được.
	Severity    int                        // Mức độ OCSF của sự kiện, 0–6 hoặc 99.
	Disposition int                        // Lớp bảo vệ trên máy đã làm gì, theo OCSF. 0: không có thông tin.
	Observables []alertcontract.Observable // IP, tài khoản, tệp, hash có trong sự kiện.
}

// Horizon là mốc đọc an toàn của kho tại một thời điểm (LLD 06.16 mục 4.1).
type Horizon struct {
	Safe              time.Time     // Mọi dòng có giờ ghi kho nhỏ hơn giờ này đều đã đọc được.
	StoreNow          time.Time     // Giờ của kho lúc trả lời.
	ShortestRetention time.Duration // Hạn lưu của luồng giữ ngắn nhất.
	LongestRetention  time.Duration // Hạn lưu của luồng giữ dài nhất. Cũ hơn mức này thì kho chắc chắn không còn gì.
}

// horizonRow là dòng duy nhất của view ingest_horizon.
type horizonRow struct {
	SafeMS   int64 `json:"safe_ms"`
	NowMS    int64 `json:"now_ms"`
	Shortest int64 `json:"shortest"` // Giây.
	Longest  int64 `json:"longest"`  // Giây.
}

const horizonSQL = `
SELECT toUnixTimestamp64Milli(horizon) AS safe_ms, toUnixTimestamp64Milli(store_now) AS now_ms,
       toInt64(shortest_retention) AS shortest, toInt64(longest_retention) AS longest
FROM ` + eventstorecontract.Database + "." + eventstorecontract.HorizonView + `
FORMAT JSONEachRow`

// Horizon hỏi kho mốc đọc an toàn. Tài khoản của Store phải có quyền đọc view
// ingest_horizon; tài khoản của Event Search không có.
//
//   - ctx: hạn của lượt hỏi.
//
// Trả lỗi khi không đọc được kho, hoặc kho chưa có hạn lưu nào: đoán một mốc thay
// vì báo lỗi sẽ làm luật bỏ qua các dòng chưa hiện ra.
func (s *Store) Horizon(ctx context.Context) (Horizon, error) {
	rows, err := readRows[horizonRow](ctx, s, horizonSQL, nil, 1)
	if err != nil {
		return Horizon{}, fmt.Errorf("đọc mốc an toàn: %w", err)
	}
	if len(rows) != 1 || rows[0].SafeMS <= 0 || rows[0].Shortest <= 0 || rows[0].Longest < rows[0].Shortest {
		return Horizon{}, errors.New("kho trả mốc an toàn không dùng được")
	}
	return Horizon{
		Safe:              utcMilli(rows[0].SafeMS),
		StoreNow:          utcMilli(rows[0].NowMS),
		ShortestRetention: time.Duration(rows[0].Shortest) * time.Second,
		LongestRetention:  time.Duration(rows[0].Longest) * time.Second,
	}, nil
}
