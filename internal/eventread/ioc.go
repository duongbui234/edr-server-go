package eventread

import (
	"cmp"
	"context"
	"crypto/md5" // #nosec G501 -- halfMD5 của ClickHouse, chỉ là khoá tìm nhanh, không dùng cho bảo mật.
	"encoding/binary"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// Đối chiếu một lát sự kiện với danh sách IoC (LLD 06.17 mục 5). Kho tìm ứng viên bằng
// khoá 64 bit ở cột ioc_keys rồi trả lại giá trị đầy đủ; chỉ giá trị trùng nguyên văn
// mới là khớp.

// iocValuesSQL lấy mọi giá trị có thể là IoC của một dòng, từ cột raw và src_ip. Phải
// giống biểu thức trước halfMD5 của cột ioc_keys (deploy/clickhouse/migrations,
// 00004_doi_chieu_ioc.sql): lệch thì kho tìm ra sự kiện mà ở đây không thấy giá trị.
const iocValuesSQL = `arrayDistinct(arrayFilter(v -> v != '', arrayConcat(
    arrayMap(h -> lower(JSONExtractString(h, 'value')), arrayFlatten(arrayMap(f -> JSONExtractArrayRaw(f, 'hashes'), [
      JSONExtractRaw(raw, 'process', 'file'), JSONExtractRaw(raw, 'module', 'file'), JSONExtractRaw(raw, 'job', 'file'),
      JSONExtractRaw(raw, 'file'), JSONExtractRaw(raw, 'evidences', 1, 'file')]))),
    [ifNull(replaceRegexpOne(toString(src_ip), '^::ffff:([0-9.]+)$', '\\1'), ''),
     ifNull(replaceRegexpOne(toString(toIPv6OrNull(JSONExtractString(raw, 'dst_endpoint', 'ip'))), '^::ffff:([0-9.]+)$', '\\1'), '')])))`

// iocTable là tên bảng tạm mang khoá của danh sách IoC.
const iocTable = "ioc"

// iocKey là halfMD5 của ClickHouse: 8 byte đầu của MD5, đọc theo thứ tự big-endian.
func iocKey(value string) uint64 {
	sum := md5.Sum([]byte(value)) // #nosec G401 -- khoá tìm nhanh; giá trị đầy đủ được so lại.
	return binary.BigEndian.Uint64(sum[:8])
}

// ScanIocs đối chiếu một lát với các IoC (LLD 06.17 mục 5.2). Một cặp (sự kiện, IoC) là
// một kết quả; một sự kiện chỉ tính một mã băm, ưu tiên SHA-256, SHA-1 rồi MD5.
//
// Tham số:
//   - ctx:   hạn của lượt đọc.
//   - iocs:  giá trị đã chuẩn hoá → giờ hết hạn. Sự kiện vào kho từ giờ đó trở đi không
//     khớp giá trị ấy.
//   - slice: lát cần đọc, theo giờ ghi kho.
//   - limit: số kết quả nhiều nhất của lát. Vượt thì Result.TooMany = [0] và không trả
//     kết quả nào.
//
// Mỗi Match có Program 0, Indicator là giá trị đã khớp, Entity là cặp giá trị và bản
// cài, và đối tượng đứng đầu là giá trị đó. Severity là của sự kiện; bên gọi thay bằng
// mức của IoC. Lát rỗng hoặc không IoC nào còn hạn thì không hỏi kho.
//
// Lỗi như Scan.
func (v *View) ScanIocs(ctx context.Context, iocs map[string]time.Time, slice Slice, limit int) (Result, error) {
	if slice.Empty() {
		return Result{}, nil
	}
	var keys []byte // Bảng tạm một cột UInt64 dạng RowBinary: mỗi khoá 8 byte little-endian.
	for value, until := range iocs {
		if until.After(slice.From) { // IoC hết hạn trước lát thì không sự kiện nào của lát khớp được.
			keys = binary.LittleEndian.AppendUint64(keys, iocKey(value))
		}
	}
	if len(keys) == 0 {
		return Result{}, nil
	}
	params := maps.Clone(v.base)
	params["from"], params["to"] = slice.From.UTC().Format(storeTime), slice.To.UTC().Format(storeTime)
	params["max"] = strconv.Itoa(limit + 1) // Dư một dòng để phân biệt đúng trần với bị cắt.
	start := time.Now()
	rows, err := readRowsWithin[scanRow](ctx, v.store, iocSQL(slice, params), params, limit+1, 0, maxStoreResponse,
		externalTable{name: iocTable, structure: "k UInt64", format: "RowBinary", data: keys})
	if err != nil {
		return Result{}, scanFault(err)
	}
	result := Result{Took: time.Since(start)}
	for _, row := range rows {
		m, err := row.match(1)
		if err != nil {
			return Result{}, err
		}
		if row.Total > limit {
			return Result{TooMany: []int{0}, Took: result.Took}, nil
		}
		result.Matches = append(result.Matches, iocMatches(m, row, iocs)...)
	}
	// Một sự kiện khớp được vài IoC, nên số cặp có thể vượt trần dù số sự kiện thì không.
	if len(result.Matches) > limit {
		return Result{TooMany: []int{0}, Took: result.Took}, nil
	}
	return result, nil
}

// iocSQL dựng câu đối chiếu và thêm tham số của nó vào params. Các bước giống câu lọc
// của luật: tìm ứng viên trong lát, lấy lần ghi đầu trên mọi nhóm, rồi xét lại trên
// lần ghi đó.
func iocSQL(slice Slice, params map[string]string) string {
	fresh := "ingest_time >= {from:DateTime64(3, 'UTC')} AND ingest_time < {to:DateTime64(3, 'UTC')}"
	candidate := fresh + " AND arrayExists(k -> k IN " + iocTable + ", ioc_keys)"
	if !slice.Only.Empty() {
		params["only"] = slice.Only.param()
		candidate += " AND " + inReleased
	}
	columns := make([]string, len(carried))
	for i, name := range carried {
		columns[i] = "w." + strconv.Itoa(i+1) + " AS " + name
	}
	return eligibleSelect(append(slices.Clone(searchColumns), "ioc_keys")) + `, cand AS (
    SELECT event_id, time FROM eligible WHERE ` + candidate + `
), winner AS (
    -- Lần ghi đầu trên mọi nhóm, như câu lọc của luật.
    SELECT event_id, argMin(tuple(` + strings.Join(carried, ", ") + `), tuple(received_at, ingest_time, ingest_attempt_id)) AS w
    FROM eligible
    WHERE toStartOfTenMinutes(time) IN (SELECT toStartOfTenMinutes(time) FROM cand)
      AND event_id IN (SELECT event_id FROM cand)
    GROUP BY event_id
), chosen AS (
    SELECT event_id, ` + strings.Join(columns, ", ") + ` FROM winner
), matched AS (
    SELECT *, 1 AS rule_no, arrayFilter(x -> halfMD5(x) IN ` + iocTable + `, ` + iocValuesSQL + `) AS ioc_values
    FROM chosen
    -- Áp lại lát trên lần ghi đầu: bản gửi lại của sự kiện cũ không thành sự kiện mới.
    WHERE ` + inScope + ` AND ` + fresh + ` AND notEmpty(ioc_values)
)` + describeSQL("[toString(agent_id)]", "(SELECT * FROM matched LIMIT {max:UInt32} BY rule_no)",
		", toUnixTimestamp64Milli(ingest_time) AS ingest_ms, ioc_values", false)
}

// iocMatches tách một sự kiện thành các kết quả, mỗi IoC một kết quả. base là kết quả
// đọc từ row; row mang các giá trị của sự kiện.
func iocMatches(base Match, row scanRow, iocs map[string]time.Time) []Match {
	ingest := utcMilli(row.IngestMS)
	var values []string
	hash := "" // Mã băm được chọn: chuỗi dài nhất là thuật toán mạnh nhất.
	for _, value := range row.Values {
		until, known := iocs[value]
		if !known || !ingest.Before(until) {
			continue // Trùng khoá mà không trùng giá trị, hoặc IoC đã hết hạn khi sự kiện vào kho.
		}
		if _, err := netip.ParseAddr(value); err == nil {
			values = append(values, value)
		} else if len(value) > len(hash) {
			hash = value
		}
	}
	if hash != "" {
		values = append(values, hash)
	}
	slices.SortFunc(values, cmp.Compare[string]) // Kết quả của một sự kiện luôn theo một thứ tự.
	matches := make([]Match, 0, len(values))
	for _, value := range values {
		m := base
		m.Indicator = value
		// Lỗi chỉ có khi không có phần nào, mà đây luôn đủ hai phần.
		m.Entity, _ = joinEntity([]string{value, base.AgentID.String()})
		m.Observables = append([]alertcontract.Observable{iocObservable(value, row)}, base.Observables...)
		matches = append(matches, m)
	}
	return matches
}

// iocObservable là đối tượng đứng đầu cảnh báo: chính giá trị đã khớp, để tìm nó ở
// trang Cảnh báo ra cảnh báo này (06.17 mục 6).
func iocObservable(value string, row scanRow) alertcontract.Observable {
	if _, err := netip.ParseAddr(value); err == nil {
		name := "dst_endpoint.ip"
		if value == row.SourceIP {
			name = "src_endpoint.ip"
		}
		return alertcontract.Observable{Name: name, Type: alertcontract.ObservableIP, Value: value}
	}
	name := "file.hash.sha256"
	switch len(value) {
	case 40:
		name = "file.hash.sha1"
	case 32:
		name = "file.hash.md5"
	}
	return alertcontract.Observable{Name: name, Type: alertcontract.ObservableHash, Value: value}
}
