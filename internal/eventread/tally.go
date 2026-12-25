package eventread

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/pipe"
)

// MaxBuckets là số giá trị khác nhau nhiều nhất của một lượt đếm (LLD 9.9 mục 6).
const MaxBuckets = eventsearchcontract.MaxGroupValues

const (
	// firstTallySlice là lát đếm đầu tiên. Đo trên 17,28 triệu sự kiện: 10 phút mất
	// dưới 0,1 giây và khoảng 100 MiB, còn 1 giờ vượt trần 256 MiB.
	firstTallySlice = 10 * time.Minute
	// minTallySlice, maxTallySlice chặn lát co khi kho hết bộ nhớ và giãn khi kho nhanh.
	minTallySlice = time.Minute
	maxTallySlice = 6 * time.Hour
	// tallyFast: lát xong nhanh hơn mốc này thì lát sau dài gấp đôi.
	tallyFast = 500 * time.Millisecond
	// tallyCalm: sau khi kho hết bộ nhớ, phải có từng này lát đạt liền nhau mới thử lát
	// dài gấp đôi. Thử lại ngay thì cứ một câu đạt là một câu hỏng: đếm 24 giờ ở 200 sự
	// kiện mỗi giây mất hơn 30 giây thay vì khoảng 15. Khoảng vắng sự kiện sau đó vẫn
	// được giãn lại, chỉ chậm hơn.
	tallyCalm = 8
	// maxTallyResponse là trần byte của phản hồi một lát đếm: 20.000 giá trị dài 512
	// ký tự vượt trần chung 4 MiB.
	maxTallyResponse = 32 << 20
)

// ErrTooManyBuckets báo trường đếm có hơn MaxBuckets giá trị khác nhau, hoặc giá trị
// dài tới mức phản hồi của kho vượt trần. Người dùng chọn trường khác hoặc lọc thêm.
var ErrTooManyBuckets = errors.New("quá nhiều nhóm")

// TallyParams là một lượt đếm theo một trường (LLD 9.9 mục 6).
type TallyParams struct {
	Filter               // Bản cài, loại và khoảng [From, To). Basis phải là Occurred.
	Where  *pipe.Program // Phần điều kiện của câu, đã dịch. nil là mọi sự kiện trong khoảng.
	Group  pipe.Grouping // Trường sau "stats count by".

	Clock func() time.Time // Đồng hồ cho hạn và cho độ dài lát; nil là time.Now.
	// Cancel: giờ kho phải dừng câu đang chạy. Rỗng là giữ hạn của tài khoản.
	Cancel time.Time
}

// Bucket là một giá trị của trường đếm và số sự kiện có giá trị đó.
type Bucket struct {
	Value string // Giá trị của trường đếm, dạng chữ.
	Count int64  // Số sự kiện khác nhau có giá trị đó.
}

// Tally là kết quả đếm cả khoảng.
type Tally struct {
	Buckets []Bucket // Mọi giá trị, nhiều sự kiện nhất trước, hoà thì theo giá trị.
	Total   int64    // Số sự kiện khớp, gồm cả sự kiện không có trường đếm.
	Missing int64    // Số sự kiện khớp mà không có trường đếm.
}

// BucketFilter chỉ giữ sự kiện của một nhóm của bảng đếm, khi người dùng mở nhóm đó.
type BucketFilter struct {
	By    pipe.Grouping // Trường đã đếm.
	Value *string       // Giá trị của nhóm; nil là "không có trường này".
}

// tallyRow là một dòng kết quả của một lát đếm; value NULL là sự kiện không có trường.
type tallyRow struct {
	Value *string `json:"value"`
	N     int64   `json:"n"`
}

// Tally đếm số sự kiện khác nhau theo từng giá trị của một trường, đọc theo lát từ mới
// tới cũ rồi cộng lại (LLD 9.9 mục 6). Bản sao của một sự kiện có cùng giờ phát sinh
// nên luôn nằm cùng lát, vì vậy cộng các lát không đếm hai lần.
//
// Không trả số dở: lỗi nào cũng trả Tally rỗng. ErrQueryTimeout khi hết giờ,
// ErrTooManyBuckets khi quá nhiều giá trị, ErrTooHeavy khi lát ngắn nhất vẫn vượt trần
// bộ nhớ, còn lại là lỗi của kho hoặc của ctx.
func (v *View) Tally(ctx context.Context, p TallyParams) (Tally, error) {
	if p.Basis != Occurred {
		return Tally{}, errors.New("chỉ đếm được theo giờ phát sinh")
	}
	if p.Clock == nil {
		p.Clock = time.Now
	}
	params := maps.Clone(v.base)
	filters := strings.Join(scopeFilters(params, p.Filter), " AND ")
	cond := condition(p.Where, params)
	sql := tallySQL(filters, cond, p.Group.Value())
	params["limit"] = strconv.Itoa(MaxBuckets + 2) // Thêm dòng NULL và một dòng dư để biết đã quá trần.

	var out Tally
	counts := map[string]int64{}
	slice := firstTallySlice
	// ceiling là độ dài lát dài nhất còn đáng thử; calm đếm số lát đạt liền nhau kể từ
	// lần đổi ceiling gần nhất.
	ceiling, calm := maxTallySlice, 0
	for to := p.To; to.After(p.From); {
		now := p.Clock()
		seconds, ok := secondsLeft(p.Cancel, now)
		if !ok {
			return Tally{}, ErrQueryTimeout
		}
		from := to.Add(-slice)
		if from.Before(p.From) {
			from = p.From
		}
		params["slice_from"], params["slice_to"] = from.UTC().Format(storeTime), to.UTC().Format(storeTime)
		rows, err := readRowsWithin[tallyRow](ctx, v.store, sql, params, MaxBuckets+2, seconds, maxTallyResponse)
		if refused, ok := errors.AsType[*refusal](err); ok && refused.perQuery {
			if to.Sub(from) <= minTallySlice {
				return Tally{}, ErrTooHeavy
			}
			slice = max(to.Sub(from)/2, minTallySlice) // Đọc lại đoạn này với lát ngắn hơn.
			ceiling, calm = slice, 0                   // Độ dài vừa hỏng chưa đáng thử lại.
			continue
		}
		if errors.Is(err, errTooLong) {
			return Tally{}, ErrTooManyBuckets
		}
		if err != nil {
			return Tally{}, err
		}
		for _, row := range rows {
			out.Total += row.N
			if row.Value == nil {
				out.Missing += row.N
				continue
			}
			counts[*row.Value] += row.N
		}
		if len(counts) > MaxBuckets {
			return Tally{}, ErrTooManyBuckets
		}
		to = from
		if calm++; calm == tallyCalm {
			ceiling, calm = min(ceiling*2, maxTallySlice), 0
		}
		if p.Clock().Sub(now) < tallyFast {
			slice = min(slice*2, ceiling)
		}
	}
	out.Buckets = make([]Bucket, 0, len(counts))
	for value, n := range counts {
		out.Buckets = append(out.Buckets, Bucket{Value: value, Count: n})
	}
	slices.SortFunc(out.Buckets, func(a, b Bucket) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.Value, b.Value))
	})
	return out, nil
}

// tallySQL trả câu đếm một lát. filters và cond là điều kiện cố định đã dựng từ bộ lọc
// và câu; value là biểu thức của trường đếm.
//
// Điều kiện và giá trị tính trên từng dòng, nên argMin chỉ giữ hai thứ ngắn thay vì cả
// JSON. Chỉ bỏ trùng các sự kiện có ít nhất một dòng khớp (cand): bản thắng nếu khớp
// cũng là một dòng khớp, nên lọc trước không bỏ sót sự kiện nào, còn bỏ trùng mọi sự
// kiện của khoảng thì đếm 7 ngày luôn quá hạn.
func tallySQL(filters, cond, value string) string {
	match := filters + " AND " + cond
	return eligibleSQL + `, cand AS (
    SELECT event_id, time FROM eligible
    WHERE ` + match + ` AND time >= {slice_from:DateTime64(3, 'UTC')} AND time < {slice_to:DateTime64(3, 'UTC')}
), first_write AS (
    SELECT argMin(tuple(` + match + `, ` + value + `), tuple(received_at, ingest_time, ingest_attempt_id)) AS w
    FROM eligible
    WHERE time IN (SELECT time FROM cand) AND event_id IN (SELECT event_id FROM cand)
    GROUP BY event_id
)
SELECT w.2 AS value, count() AS n FROM first_write WHERE w.1
GROUP BY value ORDER BY n DESC, value LIMIT {limit:UInt32} FORMAT JSONEachRow`
}
