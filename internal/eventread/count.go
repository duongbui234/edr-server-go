package eventread

import (
	"strconv"
	"strings"
	"time"

	"github.com/duongbui234/edr-server-go/internal/pipe"
)

const (
	// slotLength là độ dài một ô giờ phát sinh, bằng bước của toStartOfTenMinutes. Câu
	// đếm chỉ đọc những ô quanh sự kiện mới thay vì cả khoảng từ sự kiện sớm nhất tới
	// muộn nhất: một Máy sai đồng hồ gửi sự kiện ghi năm cũ sẽ kéo khoảng đó dài ra
	// nhiều năm và câu đếm chậm đi hàng trăm lần (LLD 06.16 mục 4.5).
	slotLength = 10 * time.Minute
	// minCompactContext và compactPerThreshold là trần ngữ cảnh của mỗi thực thể khi
	// đọc gọn: max(200, 4 × số sự kiện ít nhất làm luật khớp) sự kiện ghi kho gần
	// nhất (LLD 06.16 mục 4.2). Đủ để vẫn thấy vượt ngưỡng, và không để một IP dò dồn
	// dập làm câu hết bộ nhớ.
	minCompactContext   = 200
	compactPerThreshold = 4
)

// countSQL dựng câu đếm của một luật đếm (LLD 06.16 mục 4.5) và thêm tham số của nó
// vào params. Câu trả những sự kiện vừa trở thành một phần của cửa sổ vượt ngưỡng,
// với cùng các cột như câu lọc.
//
// Cửa sổ trượt theo giờ phát sinh, nên sự kiện gửi bù cách nhau xa không bị cộng
// dồn. "Mới" tính theo giờ ghi kho, nên sự kiện đến muộn vẫn được xét.
//
// Phần chữ ghép vào câu chỉ gồm hằng trong mã, biểu thức của gói pipe và độ dài cửa
// sổ. Độ dài là số nguyên lấy từ cột window_seconds của luật; nó phải ghép thẳng vì
// ClickHouse không nhận tham số trong khung RANGE. Giá trị do người dùng gõ, kể cả
// ngưỡng, đi qua params.
//
// Tham số:
//   - p:      chương trình đếm; p.Counting cho cửa sổ lớn hơn 0.
//   - slice:  lát đang đọc. From, To, Until, Since theo đồng hồ ClickHouse.
//   - params: tham số đã có phạm vi chặn, nhóm được xem, giờ và max.
func countSQL(p pipe.Program, slice Slice, params map[string]string) string {
	window, moreThan := p.Counting()
	bind := binder(params)
	cond := p.Where(bind)
	key := p.Entity()[0] // Luật đếm gộp theo đúng một trường, là thứ được đếm.
	params["until"] = slice.Until.UTC().Format(storeTime)
	params["since"] = slice.Since.UTC().Format(storeTime)
	params["threshold"] = strconv.Itoa(moreThan)
	// Số ô mỗi phía phải phủ hết một cửa sổ, nên làm tròn lên. Lấy mọi ô ở giữa: chỉ
	// lấy ô hai đầu thì cửa sổ 6 giờ có các lần sai cách nhau 30 phút không bao giờ khớp.
	params["reach"] = strconv.FormatInt(int64((window+slotLength-1)/slotLength), 10)
	width := strconv.FormatInt(window.Milliseconds(), 10)

	const inSlice = "ingest_time >= {from:DateTime64(3, 'UTC')} AND ingest_time < {to:DateTime64(3, 'UTC')}"
	fresh := inSlice + " AND " + cond + " AND " + key + " != ''" // Sự kiện thiếu trường đếm không được đếm.
	if !slice.Only.Empty() {
		params["only"] = slice.Only.param()
		fresh += " AND " + inReleased
	}
	// Đọc gọn: mỗi thực thể giữ sự kiện của lát này trước, rồi tới phần ghi kho gần
	// nhất. Sự kiện được trả là tối đa năm cái mới nhất theo giờ phát sinh, và M kết quả
	// chia đều giữa các thực thể như câu lọc.
	context, picked := "", `), picked AS (
    SELECT event_id FROM marked WHERE hit AND (is_new OR NOT hit_before)
    ORDER BY entity, time_ms, event_id LIMIT {max:UInt32}`
	if slice.Compact {
		params["context"] = strconv.Itoa(max(minCompactContext, compactPerThreshold*(moreThan+1)))
		context = "\n    ORDER BY " + key + ", (" + inSlice + ") DESC, ingest_time DESC LIMIT {context:UInt32} BY " + key
		picked = `), reported AS (
    -- turn: thứ tự của sự kiện trong thực thể của nó, 1 là mới nhất.
    SELECT event_id, time_ms, row_number() OVER (PARTITION BY entity ORDER BY time_ms DESC, event_id) AS turn
    FROM marked WHERE hit AND (is_new OR NOT hit_before)
), picked AS (
    -- Nhiều thực thể hơn M thì mỗi thực thể được giữ một sự kiện: không trả "quá nhiều",
    -- vì sau đọc gọn không còn cách đọc nào khác.
    SELECT event_id FROM reported WHERE turn <= ` + strconv.Itoa(compactPerEntity) + `
    ORDER BY turn, time_ms DESC, event_id LIMIT {keep:UInt32}`
	}
	columns := make([]string, len(carried))
	for i, name := range carried {
		columns[i] = "w." + strconv.Itoa(i+1) + " AS " + name
	}
	const firstWrite = "tuple(received_at, ingest_time, ingest_attempt_id)"
	const inSlots = "toStartOfTenMinutes(time) IN (SELECT s FROM slots)"

	return eligibleSQL + `, fresh AS (
    -- Sự kiện mới khớp bộ lọc: cho biết thực thể nào và khoảng giờ nào cần xét lại.
    SELECT event_id, ` + key + ` AS entity, time FROM eligible WHERE ` + fresh + `
), slots AS (
    -- Mọi ô 10 phút cách sự kiện mới không quá một cửa sổ, về cả hai phía.
    SELECT DISTINCT arrayJoin(arrayMap(i -> slot + toIntervalMinute(10 * i), range(-{reach:Int32}, {reach:Int32} + 1))) AS s
    FROM (SELECT DISTINCT toStartOfTenMinutes(time) AS slot FROM fresh)
), near AS (
    -- Ứng viên: sự kiện mới cộng ngữ cảnh. ingest_time < until: chưa tính phần của lát sau.
    SELECT event_id FROM eligible
    WHERE ` + inSlots + ` AND ingest_time < {until:DateTime64(3, 'UTC')}
      AND ` + cond + ` AND ` + key + ` IN (SELECT entity FROM fresh)` + context + `
), winner AS (
    -- Lần ghi đầu của từng ứng viên trên mọi nhóm. Điều kiện và trường đếm được tính
    -- trên từng bản ghi rồi mới gộp, để JSON của cả cửa sổ không nằm trong bộ nhớ.
    SELECT event_id, argMin(tuple(` + cond + `, ` + key + `, group_id, time, ingest_time), ` + firstWrite + `) AS w
    FROM eligible
    WHERE ` + inSlots + ` AND event_id IN (SELECT event_id FROM near)
    GROUP BY event_id
), counted AS (
    SELECT event_id, w.1 AS matches, w.2 AS entity, w.3 AS group_id, w.4 AS time, w.5 AS ingest_time FROM winner
), scored AS (
    -- Với mỗi sự kiện, xét cửa sổ kết thúc ở nó: n sự kiện, trong đó new_n là mới và
    -- seen_n thuộc các lát trước mà phiên bản luật này đã quét (từ since).
    SELECT event_id, entity, toUnixTimestamp64Milli(time) AS time_ms,
        ` + inSlice + ` AND event_id IN (SELECT event_id FROM fresh) AS is_new,
        count() OVER back AS n,
        countIf(is_new) OVER back AS new_n,
        countIf(ingest_time >= {since:DateTime64(3, 'UTC')} AND ingest_time < {from:DateTime64(3, 'UTC')}) OVER back AS seen_n
    FROM counted
    -- Áp lại bộ lọc của luật trên lần ghi đầu.
    WHERE matches AND entity != '' AND ` + inScope + `
    WINDOW back AS (PARTITION BY entity ORDER BY time_ms RANGE BETWEEN ` + width + ` PRECEDING AND CURRENT ROW)
), marked AS (
    -- hit: sự kiện nằm trong ít nhất một cửa sổ vượt ngưỡng có sự kiện mới.
    -- hit_before: cửa sổ đã vượt ngưỡng ở lát trước, tức sự kiện đã được trả rồi.
    SELECT *,
        max(n > {threshold:UInt64} AND new_n > 0) OVER fwd AS hit,
        max(n - new_n > {threshold:UInt64} AND seen_n > 0) OVER fwd AS hit_before
    FROM scored
    WINDOW fwd AS (PARTITION BY entity ORDER BY time_ms RANGE BETWEEN CURRENT ROW AND ` + width + ` FOLLOWING)
` + picked + `
), chosen AS (
    -- Chỉ sự kiện được trả mới đọc đủ cột, từ cùng lần ghi đầu.
    SELECT event_id, ` + strings.Join(columns, ", ") + ` FROM (
        SELECT event_id, argMin(tuple(` + strings.Join(carried, ", ") + `), ` + firstWrite + `) AS w
        FROM eligible
        WHERE ` + inSlots + ` AND event_id IN (SELECT event_id FROM picked)
        GROUP BY event_id
    )
)` + describeSQL("["+key+"]", "(SELECT *, 1 AS rule_no FROM chosen)", "", slice.Compact)
}
