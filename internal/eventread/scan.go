package eventread

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
	"github.com/duongbui234/edr-server-go/internal/pipe"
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
	TooMany []int         // Chương trình khớp quá nhiều sự kiện trong một lát. Kết quả của chúng thiếu nên không nằm trong Matches. Đọc gọn không bao giờ điền.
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
	Indicator   string                     // IoC đã khớp, dạng chuẩn. Rỗng với luật có câu truy vấn.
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

// horizonQueryTimeout là thời gian nhiều nhất một câu hỏi mốc an toàn giữ lượt của nó.
// Không có hạn riêng thì câu treo giữ lượt theo hạn của bên gọi (việc dọn cho 10 phút),
// và suốt lúc đó không bên nào khác hỏi được mốc. Câu đọc một view nhỏ nên 5 giây là dư,
// và bằng nửa hạn của vòng quét, để lượt quét chờ sau một câu treo vẫn còn giờ hỏi.
const horizonQueryTimeout = 5 * time.Second

// Horizon hỏi kho mốc đọc an toàn. Tài khoản của Store phải có quyền đọc view
// ingest_horizon; tài khoản của Event Search không có.
//
// Mỗi lúc chỉ một câu hỏi mốc của Store chạy ở kho; bên gọi khác chờ tới lượt rồi hỏi
// câu của riêng mình, không dùng chung câu trả lời, nên mốc luôn mới hơn lúc gọi. Vòng
// quét, vòng canh, health check, số đo và mỗi lời gọi của Console đều hỏi mốc; để chúng
// song song thì vượt trần truy vấn đồng thời của tài khoản và chính lượt quét bị từ chối
// (06.16 mục 4.3).
//
//   - ctx: hạn của lượt hỏi, gồm cả lúc chờ tới lượt. Câu đã tới lượt chạy không quá
//     horizonQueryTimeout dù ctx còn dài hơn.
//
// Trả lỗi khi hết hạn lúc chờ, không đọc được kho, hoặc kho chưa có hạn lưu nào: đoán
// một mốc thay vì báo lỗi sẽ làm luật bỏ qua các dòng chưa hiện ra.
func (s *Store) Horizon(ctx context.Context) (Horizon, error) {
	select {
	case s.horizon <- struct{}{}:
		defer func() { <-s.horizon }() // Trả chỗ cho người đang chờ.
	case <-ctx.Done():
		return Horizon{}, fmt.Errorf("chờ tới lượt đọc mốc an toàn: %w", ctx.Err())
	}
	ctx, cancel := context.WithTimeout(ctx, horizonQueryTimeout) // Tính từ lúc tới lượt, không tính lúc chờ.
	defer cancel()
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

const (
	// compactPerEntity là số sự kiện nhiều nhất của mỗi thực thể khi đọc gọn (LLD 06.16
	// mục 4.2).
	compactPerEntity = 5
	// compactBytes là phần của trần phản hồi mà một lần đọc gọn được dùng, chia đều cho
	// các luật. Chừa một phần tư vì độ dài dòng chỉ được ước tính trong kho.
	compactBytes = maxStoreResponse * 3 / 4
	// compactRowOverhead là số byte một dòng kết quả tốn ngoài các chuỗi lấy từ sự kiện:
	// tên cột, ba ID, hai giờ và các số. Thiếu phần này thì hàng nghìn dòng ngắn vượt
	// trần mà ước tính vẫn báo còn chỗ.
	compactRowOverhead = 512
)

// Scan chạy một lô luật trên một lát. Lô hoặc gồm toàn luật lọc (LLD 06.16 mục
// 4.4), chạy chung một câu truy vấn nên 50 luật chỉ đọc kho một lần, hoặc đúng một
// luật đếm (mục 4.5).
//
// Tham số:
//   - ctx:      hạn của lượt đọc.
//   - programs: truy vấn đã dịch của từng luật. Match.Program là vị trí trong đây.
//   - slice:    lát cần đọc, theo giờ ghi kho. Lát rỗng thì không hỏi kho. Luật đếm
//     còn đọc slice.Until và slice.Since.
//   - limit:    M của mục 4.2, số sự kiện nhiều nhất một luật được khớp trong lát.
//
// Lát đọc gọn (slice.Compact) không bao giờ báo luật khớp quá nhiều: đó là đường đọc
// cuối, nên nó trả tối đa limit kết quả và vừa một phản hồi, mỗi thực thể một sự kiện
// trước khi thực thể nào được sự kiện thứ hai. Phần không trả nằm trong đoạn mà bên
// gọi ghi thành khoảng trống.
//
// Trả ErrTooHeavy khi lát vượt thời gian, bộ nhớ của truy vấn hoặc cỡ phản hồi;
// *ProgramError khi câu truy vấn hỏng. Lỗi khác là của ctx hoặc của kho: đọc lại
// đúng lát đó về sau sẽ được.
func (v *View) Scan(ctx context.Context, programs []pipe.Program, slice Slice, limit int) (Result, error) {
	if len(programs) == 0 || slice.Empty() {
		return Result{}, nil
	}
	params := maps.Clone(v.base)
	params["from"], params["to"] = slice.From.UTC().Format(storeTime), slice.To.UTC().Format(storeTime)
	params["max"] = strconv.Itoa(limit + 1) // Dư một dòng để phân biệt đúng trần với bị cắt.
	if slice.Compact {
		params["keep"] = strconv.Itoa(limit)                          // Đọc gọn trả đúng M dòng, không cần dòng dư.
		params["budget"] = strconv.Itoa(compactBytes / len(programs)) // Số byte mỗi luật được dùng trong phản hồi.
	}
	var sql string
	for _, p := range programs {
		window, _ := p.Counting()
		switch {
		case window == 0:
		case len(programs) == 1:
			sql = countSQL(p, slice, params)
		default: // Sổ khớp luôn giao luật đếm một mình; tới đây là lỗi lập trình của bên gọi.
			return Result{}, errors.New("luật đếm không chạy chung lô với luật khác")
		}
	}
	if sql == "" {
		sql = filterSQL(programs, slice, params)
	}
	start := time.Now()
	rows, err := readRows[scanRow](ctx, v.store, sql, params, (limit+1)*len(programs))
	if err != nil {
		return Result{}, scanFault(err)
	}
	result := Result{Took: time.Since(start)}
	for _, row := range rows {
		m, err := row.match(len(programs))
		if err != nil {
			return Result{}, err
		}
		if row.Total > limit {
			result.TooMany = append(result.TooMany, m.Program) // Kho chỉ gửi một dòng cho luật vượt trần.
			continue
		}
		result.Matches = append(result.Matches, m)
	}
	return result, nil
}

// faultCodes là các mã lỗi ClickHouse nghĩa là câu truy vấn hỏng: đọc lại vẫn lỗi.
// Mã không có ở đây được coi là lỗi của kho, nên lát được đọc lại mãi thay vì bị bỏ.
var faultCodes = []string{
	"6", "27", "38", "41", "72", "457", // Không đọc được giá trị hoặc tham số.
	"36", "42", "43", "44", "46", "47", "53", "62", "69", "70", "386", // Sai hàm, sai kiểu, sai cú pháp.
	"167", "168", "306", "427", // Câu quá sâu hoặc quá dài, mẫu so khớp không dịch được.
}

// Broken cho biết lỗi đọc kho mà đọc lại y như cũ vẫn gặp: kho từ chối câu đã dịch,
// một phản hồi đã nhỏ nhất vẫn quá trần cỡ, hoặc kho trả một dòng hỏng. Bên chạy nền dùng nó để bỏ việc
// thay vì thử lại mãi.
func Broken(err error) bool {
	if errors.Is(err, errTooLong) || errors.Is(err, errBadRow) {
		return true
	}
	refused, ok := errors.AsType[*refusal](err)
	return ok && slices.Contains(faultCodes, refused.code)
}

// tooBig cho biết lỗi do một câu đọc quá nhiều một lúc: phản hồi quá trần cỡ, hoặc câu
// vượt trần bộ nhớ của chính nó. Cả kho hết bộ nhớ thì không tính.
func tooBig(err error) bool {
	if errors.Is(err, errTooLong) {
		return true
	}
	refused, ok := errors.AsType[*refusal](err)
	return ok && refused.perQuery
}

// scanFault đổi lỗi đọc kho thành loại mà vòng chạy cần phân biệt (LLD 06.16 mục 6.3).
func scanFault(err error) error {
	if errors.Is(err, ErrQueryTimeout) || errors.Is(err, errTooLong) {
		return fmt.Errorf("%w: %w", ErrTooHeavy, err)
	}
	if refused, ok := errors.AsType[*refusal](err); ok {
		if refused.perQuery {
			return fmt.Errorf("%w: %w", ErrTooHeavy, err)
		}
		if slices.Contains(faultCodes, refused.code) {
			return &ProgramError{Code: refused.code}
		}
	}
	return fmt.Errorf("đọc lát của luật: %w", err)
}

// binder trả hàm đưa một giá trị vào params và cho chỗ giữ của nó trong câu SQL.
func binder(params map[string]string) pipe.Bind {
	return func(typ, value string) string {
		name := "p" + strconv.Itoa(len(params)) // params chỉ thêm, không bớt, nên tên không trùng.
		params[name] = value
		return "{" + name + ":" + typ + "}"
	}
}

// inReleased giữ dòng thuộc các khoảng vừa gỡ chặn, cho quét bù (LLD 06.16 mục 4.6).
const inReleased = `arrayExists(h -> h.1 = agent_id AND h.2 = toUInt8(stream) AND (h.3 = '' OR h.3 = queue_epoch)
      AND record_seq >= h.4 AND record_seq <= h.5, {only:Array(Tuple(UUID, UInt8, String, Int64, Int64))})`

// carried là các cột của lần ghi đầu mà điều kiện luật, thực thể và kết quả dùng.
// Cùng tên cột ở mọi bước, nên một điều kiện chạy được ở cả bước tìm ứng viên lẫn
// bước áp lại.
var carried = append([]string{
	"agent_id", "group_id", "hostname", "stream", "class_uid", "activity_id", "status_id", "severity_id",
	"user_name", "src_ip", "time", "ingest_time", "expires_at", "raw",
}, searchColumns...) // Điều kiện luật và trường đếm được áp lại trên các cột này.

// filterSQL dựng câu lọc cho cả lô và thêm tham số của nó vào params.
//
// Phần chữ ghép vào câu chỉ gồm hằng trong mã, số thứ tự luật và biểu thức của gói
// pipe; giá trị do người dùng gõ luôn đi qua params.
func filterSQL(programs []pipe.Program, slice Slice, params map[string]string) string {
	bind := binder(params)
	conditions, numbers := make([]string, len(programs)), make([]string, len(programs))
	byEntity := make(map[string][]string) // Biểu thức thực thể và các luật dùng nó: các luật gộp giống nhau chung một nhánh.
	for i, p := range programs {
		conditions[i] = p.Where(bind)
		numbers[i] = fmt.Sprintf("if(%s, %d, 0)", conditions[i], i+1)
		entity := "[" + strings.Join(p.Entity(), ", ") + "]"
		byEntity[entity] = append(byEntity[entity], strconv.Itoa(i+1))
	}
	entity := "multiIf("
	for _, expr := range slices.Sorted(maps.Keys(byEntity)) {
		entity += "rule_no IN (" + strings.Join(byEntity[expr], ", ") + "), " + expr + ", "
	}
	entity += "[])"

	fresh := "ingest_time >= {from:DateTime64(3, 'UTC')} AND ingest_time < {to:DateTime64(3, 'UTC')}"
	candidate := fresh
	if !slice.Only.Empty() {
		params["only"] = slice.Only.param()
		candidate += " AND " + inReleased
	}
	if len(programs) == 1 {
		// Một luật thì lọc ngay từ đầu, để lát dài của quét bù ít ứng viên. Với lô nhiều
		// luật, chạy mọi điều kiện hai lần tốn hơn phần tiết kiệm được.
		candidate += " AND " + conditions[0]
	}
	// Cắt trước khi đọc JSON để lấy đối tượng. Không cần sắp: luật bị cắt thì bỏ hết kết quả.
	source := "(SELECT * FROM matched LIMIT {max:UInt32} BY rule_no)"
	if slice.Compact {
		// Phải có thực thể mới cắt được. Giữ những sự kiện phát sinh mới nhất, như câu đếm:
		// cảnh báo lấy "giờ cuối" và Máy mới từ chúng. event_id phân thứ tự khi trùng giờ,
		// để đọc lại cho cùng kết quả. raw không đi theo tới bước sắp.
		source = "matched ORDER BY rule_no, entity, time DESC, event_id LIMIT " + strconv.Itoa(compactPerEntity) + " BY rule_no, entity"
	}
	columns := make([]string, len(carried))
	for i, name := range carried {
		columns[i] = fmt.Sprintf("w.%d AS %s", i+1, name)
	}
	return eligibleSQL + `, cand AS (
    SELECT event_id, time FROM eligible WHERE ` + candidate + `
), winner AS (
    -- Lần ghi đầu trên mọi nhóm. Các bản sao của một sự kiện có cùng giờ phát sinh,
    -- nên chỉ tìm trong những ô 10 phút có ứng viên thay vì cả thời hạn lưu.
    SELECT event_id, argMin(tuple(` + strings.Join(carried, ", ") + `), tuple(received_at, ingest_time, ingest_attempt_id)) AS w
    FROM eligible
    WHERE toStartOfTenMinutes(time) IN (SELECT toStartOfTenMinutes(time) FROM cand)
      AND event_id IN (SELECT event_id FROM cand)
    GROUP BY event_id
), chosen AS (
    SELECT event_id, ` + strings.Join(columns, ", ") + ` FROM winner
), matched AS (
    -- Mỗi luật một phần tử: số thứ tự khi khớp, 0 khi không. arrayJoin tách mỗi luật đã khớp thành một dòng.
    SELECT *, arrayJoin(arrayFilter(r -> r > 0, [` + strings.Join(numbers, ", ") + `])) AS rule_no
    FROM chosen
    -- Áp lại lát trên lần ghi đầu: bản gửi lại của sự kiện cũ không thành sự kiện mới.
    WHERE ` + inScope + ` AND ` + fresh + `
)` + describeSQL(entity, source, "", slice.Compact)
}

// describeSQL là phần cuối chung của câu lọc và câu đếm: từ các dòng đã khớp dựng
// những cột mà một cảnh báo cần (LLD 06.16 mục 4.4), rồi cắt kết quả của luật vượt
// trần.
//
//   - entity: biểu thức mảng String của thực thể, đọc được trên các dòng của source.
//   - source: bảng hoặc câu con có cột rule_no, event_id và các cột của carried.
//   - extra: cột thêm của riêng một loại câu, bắt đầu bằng dấu phẩy, hoặc rỗng.
//   - compact: lát đọc gọn, cắt bằng compactCutSQL thay vì báo luật vượt trần.
func describeSQL(entity, source, extra string, compact bool) string {
	cut := `
SELECT * EXCEPT (file), count() OVER (PARTITION BY rule_no) AS total
FROM (SELECT * FROM described ORDER BY rule_no, event_id LIMIT {max:UInt32} BY rule_no)
-- Luật vượt trần chỉ gửi một dòng để báo. Gửi hết thì phản hồi quá dài, và cả lô phải
-- đọc lại vì một luật quá rộng.
QUALIFY total < {max:UInt32} OR row_number() OVER (PARTITION BY rule_no ORDER BY event_id) = 1
ORDER BY rule_no, event_id
FORMAT JSONEachRow`
	if compact {
		cut = compactCutSQL
	}
	return `, described AS (
    SELECT rule_no, event_id, toString(agent_id) AS agent, toString(group_id) AS agent_group, leftUTF8(hostname, ` + strconv.Itoa(alertcontract.MaxHostname) + `) AS host,
        toUnixTimestamp64Milli(time) AS time_ms, toUnixTimestamp64Milli(expires_at) AS expires_ms,
        severity_id AS severity, JSONExtractInt(raw, 'disposition_id') AS disposition,
        ` + entity + ` AS entity, ` + observableSQL + extra + `
    FROM ` + source + `
)` + cut
}

// compactCutSQL cắt kết quả đọc gọn: tối đa M dòng mỗi luật và vừa phần phản hồi của
// luật đó, chia đều theo lượt giữa các thực thể. Cắt thay vì báo vượt trần, vì sau đọc
// gọn không còn cách đọc nào khác: báo vượt trần thì đợt dò từ hàng nghìn nguồn không
// sinh cảnh báo nào.
var compactCutSQL = `, turns AS (
    -- turn: thứ tự của sự kiện trong thực thể của nó, 1 là sự kiện phát sinh mới nhất.
    SELECT * EXCEPT (file), row_number() OVER (PARTITION BY rule_no, entity ORDER BY time_ms DESC, event_id) AS turn
    FROM described
), shared AS (
    -- Mọi thực thể được sự kiện mới nhất trước, rồi mới tới sự kiện thứ hai.
    SELECT * FROM turns ORDER BY rule_no, turn, time_ms DESC, event_id LIMIT {keep:UInt32} BY rule_no
), sized AS (
    -- used: số byte phản hồi tính tới dòng này. Đo bằng chính cách kho viết JSON, nên
    -- đường dẫn đầy ký tự phải thoát không làm phản hồi dài hơn ước tính.
    SELECT *, sum(length(toJSONString(tuple(host, entity, obs_file_name, obs_file_path, obs_file_sha256, obs_account, obs_source_ip, obs_destination_ip))) + ` + strconv.Itoa(compactRowOverhead) + `)
        OVER (PARTITION BY rule_no ORDER BY turn, time_ms DESC, event_id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS used
    FROM shared
)
SELECT * EXCEPT (turn, used), count() OVER (PARTITION BY rule_no) AS total
FROM sized WHERE used <= {budget:UInt64}
ORDER BY rule_no, event_id
FORMAT JSONEachRow`

// observableSQL lấy các đối tượng của một sự kiện đã khớp. Mỗi lớp OCSF để tệp và
// tài khoản ở một chỗ (LLD 06.16 mục 4.4); lớp không có thì cho chuỗi rỗng. Cắt theo
// trần của bản tin ngay ở kho, để một đường dẫn dài bất thường không làm phản hồi
// vượt giới hạn. Các bí danh mang tiền tố obs_ để không trùng tên cột của kho: trong
// cùng một SELECT, bí danh che cột, nên bí danh file_path từng làm luật gộp theo
// file.path gộp nhầm theo đường dẫn tiến trình.
var observableSQL = func() string {
	cut := func(expr string) string {
		return fmt.Sprintf("leftUTF8(%s, %d)", expr, alertcontract.MaxObservableValue)
	}
	ip := func(expr string) string {
		return `ifNull(replaceRegexpOne(toString(` + expr + `), '^::ffff:([0-9.]+)$', '\\1'), '')` // IPv4 về dạng thường.
	}
	return `multiIf(
            class_uid = 1007, JSONExtractRaw(raw, 'process', 'file'),
            class_uid = 1005, JSONExtractRaw(raw, 'module', 'file'),
            class_uid = 1006, JSONExtractRaw(raw, 'job', 'file'),
            class_uid = 2004, JSONExtractRaw(raw, 'evidences', 1, 'file'),
            JSONExtractRaw(raw, 'file')) AS file,
        ` + cut("JSONExtractString(file, 'name')") + ` AS obs_file_name,
        ` + cut("JSONExtractString(file, 'path')") + ` AS obs_file_path,
        ` + cut("JSONExtractString(arrayFirst(h -> JSONExtractInt(h, 'algorithm_id') = 3, JSONExtractArrayRaw(file, 'hashes')), 'value')") + ` AS obs_file_sha256,
        ` + cut(`multiIf(
            class_uid = 1007, JSONExtractString(raw, 'process', 'user', 'name'),
            class_uid = 1006, JSONExtractString(raw, 'job', 'user', 'name'),
            class_uid = 201004, JSONExtractString(raw, 'win_service', 'service_start_name'),
            ifNull(user_name, ''))`) + ` AS obs_account,
        ` + ip("src_ip") + ` AS obs_source_ip,
        ` + ip("toIPv6OrNull(JSONExtractString(raw, 'dst_endpoint', 'ip'))") + ` AS obs_destination_ip`
}()

// scanRow là một dòng kết quả của filterSQL.
type scanRow struct {
	RuleNo        int      `json:"rule_no"`            // Số thứ tự luật trong lô, từ 1.
	EventID       string   `json:"event_id"`           // ID logic của sự kiện, dạng hex.
	Agent         string   `json:"agent"`              // UUID bản cài gửi sự kiện.
	Group         string   `json:"agent_group"`        // UUID nhóm lúc nhận, dùng để phân quyền.
	Host          string   `json:"host"`               // Tên Máy do Agent tự khai.
	TimeMS        int64    `json:"time_ms"`            // Giờ phát sinh theo đồng hồ của Máy, mili giây từ 1970.
	ExpiresMS     int64    `json:"expires_ms"`         // Hạn lưu của sự kiện, mili giây từ 1970.
	Severity      int      `json:"severity"`           // Mức độ OCSF của sự kiện.
	Disposition   int      `json:"disposition"`        // Lớp bảo vệ trên máy đã làm gì, theo OCSF.
	Entity        []string `json:"entity"`             // Từng phần của thực thể, đã chuẩn hoá.
	FileName      string   `json:"obs_file_name"`      // Tên tệp trong sự kiện; rỗng khi không có. Các trường đối tượng dưới đây cũng vậy.
	FilePath      string   `json:"obs_file_path"`      // Đường dẫn tệp.
	FileSHA256    string   `json:"obs_file_sha256"`    // Hash SHA-256 của tệp.
	Account       string   `json:"obs_account"`        // Tên tài khoản.
	SourceIP      string   `json:"obs_source_ip"`      // IP nguồn của kết nối.
	DestinationIP string   `json:"obs_destination_ip"` // IP đích của kết nối.
	Total         int      `json:"total"`              // Số sự kiện luật này khớp, đếm tới limit + 1.
	IngestMS      int64    `json:"ingest_ms"`          // Giờ ghi kho của lần ghi đầu, mili giây từ 1970. Chỉ câu đối chiếu IoC trả.
	Values        []string `json:"ioc_values"`         // Giá trị của sự kiện có khoá nằm trong danh sách IoC. Chỉ câu đối chiếu IoC trả.
}

// match đổi dòng kho thành Match. programs là số luật của lô. Trả lỗi khi dòng
// không thể do filterSQL sinh ra: đoán tiếp thì cảnh báo dẫn tới sự kiện sai.
func (r scanRow) match(programs int) (Match, error) {
	m := Match{
		Program:     r.RuleNo - 1,          // Kho đếm luật từ 1, bên gọi đếm từ 0; lệch thì cảnh báo mang nhầm luật.
		Hostname:    r.Host,                // Để SOC nhận ra Máy; thiếu thì cảnh báo chỉ có UUID.
		Time:        utcMilli(r.TimeMS),    // Giờ phát sinh, cho "lần đầu, lần cuối" của cảnh báo.
		ExpiresAt:   utcMilli(r.ExpiresMS), // Sổ khớp giữ dòng tới sau hạn này, để đọc lại không đếm hai lần.
		Severity:    r.Severity,            // Mức của chính sự kiện.
		Disposition: r.Disposition,         // Cho biết sự kiện đã bị chặn hay chưa.
	}
	id, badID := hex.DecodeString(r.EventID)
	var badAgent, badGroup, badEntity error
	m.AgentID, badAgent = uuid.Parse(r.Agent)
	m.GroupID, badGroup = uuid.Parse(r.Group)
	m.Entity, badEntity = joinEntity(r.Entity)
	if err := errors.Join(badID, badAgent, badGroup, badEntity); err != nil || len(id) != len(m.EventID) || m.Program < 0 || m.Program >= programs {
		return Match{}, errors.New("dòng kết quả của ClickHouse sai khuôn")
	}
	m.EventID = alertcontract.EventID(id)
	// Name là tên trường OCSF, Type là loại đối tượng để console và bên xuất hiểu giá trị, Value lấy từ dòng kho.
	for _, o := range []alertcontract.Observable{
		{Name: "file.name", Type: alertcontract.ObservableFileName, Value: r.FileName},
		{Name: "file.path", Type: alertcontract.ObservableOther, Value: r.FilePath},
		{Name: "file.hash.sha256", Type: alertcontract.ObservableHash, Value: r.FileSHA256},
		{Name: "user.name", Type: alertcontract.ObservableUser, Value: r.Account},
		{Name: "src_endpoint.ip", Type: alertcontract.ObservableIP, Value: r.SourceIP},
		{Name: "dst_endpoint.ip", Type: alertcontract.ObservableIP, Value: r.DestinationIP},
	} {
		if o.Value != "" {
			m.Observables = append(m.Observables, o)
		}
	}
	return m, nil
}

// joinEntity ghép các phần của thực thể (LLD 06.16 mục 8.1): một phần thì để
// nguyên, nhiều phần thì thành mảng JSON để ["a,b"] không lẫn với ["a","b"].
func joinEntity(parts []string) (string, error) {
	switch len(parts) {
	case 0:
		return "", errors.New("kết quả không có thực thể")
	case 1:
		return parts[0], nil
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false) // SOC đọc giá trị này; < và & giữ nguyên.
	if err := enc.Encode(parts); err != nil {
		return "", err
	}
	return strings.TrimSuffix(out.String(), "\n"), nil
}
