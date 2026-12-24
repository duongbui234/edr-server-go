package ledger

// Phần đối chiếu của luật "Đối chiếu IoC" (LLD 06.17 mục 5.1, 6): nạp danh sách cho vòng
// quét, và dựng phần của cảnh báo nói về IoC đã khớp.

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// iocEntry là một dòng của một danh sách, phần mà đối chiếu và cảnh báo cần.
type iocEntry struct {
	list        string    // Tên danh sách.
	severity    int       // Mức độ OCSF 2 tới 5.
	expires     time.Time // Sự kiện vào kho sau giờ này không được đối chiếu theo dòng này.
	description string    // Mô tả trong tệp. Rỗng được.
}

// iocValue là một giá trị cùng mọi dòng chưa thu hồi của nó, kể cả dòng đã hết hạn.
type iocValue struct {
	kind    string     // sha256, sha1, md5 hoặc ip.
	entries []iocEntry // Mức độ cao nhất đứng trước, cùng mức thì theo tên danh sách.
}

// iocSet là danh sách đã nạp. Dựng xong thì không sửa nữa, nên nhiều lô dùng chung được.
type iocSet struct {
	values  map[string]iocValue  // Theo giá trị.
	expires map[string]time.Time // Hạn xa nhất của từng giá trị, là thứ vòng đọc kho cần.
}

// iocCache giữ lần nạp gần nhất. Làn IoC và goroutine quét bù cùng đọc nên có khoá; khoá
// chỉ giữ lúc lấy và cất con trỏ, không giữ qua câu truy vấn.
type iocCache struct {
	mu  sync.Mutex
	seq int64   // rule.change_seq của lô đã nạp ra set.
	set *iocSet // nil: chưa nạp lần nào.
}

// alertIoc là phần về IoC của một cảnh báo đang gộp, lưu ở cột alert_group.ioc: IoC có thể
// đã bị xoá khi tới giờ gửi bản tin, nên chép lại lúc khớp.
type alertIoc struct {
	Kind        string   `json:"kind"`                  // sha256, sha1, md5 hoặc ip.
	Value       string   `json:"value"`                 // Giá trị trong danh sách.
	Lists       []string `json:"lists"`                 // Tối đa alertcontract.MaxIndicatorLists tên.
	Description string   `json:"description,omitempty"` // Mô tả của dòng mức độ cao nhất.

	severity int // Không lưu: mức độ đi theo pending_severity như mọi cảnh báo.
}

// IocKinds trả các loại IoC, bằng CHECK cột kind: nhãn kind của số đo chỉ nhận các giá trị
// này, để giá trị IoC không bao giờ thành nhãn (06.17 mục 10).
func IocKinds() []string { return []string{"sha256", "sha1", "md5", "ip"} }

// iocKindNames là tên thuật toán băm ghi ở tiêu đề. Loại không có ở đây không phải mã băm.
var iocKindNames = map[string]string{"sha256": "SHA-256", "sha1": "SHA-1", "md5": "MD5"}

// hashEnds là số ký tự giữ ở mỗi đầu khi rút gọn mã băm trong tiêu đề.
const hashEnds = 8

// title là tiêu đề cảnh báo (06.17 mục 6). Mã băm rút gọn vì 64 ký tự che hết dòng trong
// danh sách cảnh báo; giá trị đầy đủ nằm ở đối tượng tìm kiếm và ở edr.ioc.
func (a alertIoc) title() string {
	name, hash := iocKindNames[a.Kind]
	if !hash || len(a.Value) <= 2*hashEnds {
		return "Phát hiện IoC " + a.Value
	}
	return "Phát hiện IoC " + name + " " + a.Value[:hashEnds] + "…" + a.Value[len(a.Value)-hashEnds:]
}

// text là mô tả của cảnh báo: mô tả trong tệp rồi tên các danh sách.
func (a alertIoc) text() string {
	lists := "Có trong danh sách: " + strings.Join(a.Lists, ", ") + "."
	if a.Description == "" {
		return lists
	}
	return a.Description + "\n" + lists
}

// indicator trả phần của giá trị value áp cho một lát bắt đầu ở from: mức độ, tên danh sách
// và mô tả chỉ lấy từ các dòng còn hạn ở from (06.17 mục 3.3). Trả false khi không dòng nào
// còn hạn hoặc không có giá trị đó. Gọi trên nil được.
func (s *iocSet) indicator(value string, from time.Time) (alertIoc, bool) {
	if s == nil {
		return alertIoc{}, false
	}
	v := s.values[value]
	out := alertIoc{Kind: v.kind, Value: value}
	for _, e := range v.entries {
		if !e.expires.After(from) {
			continue
		}
		if len(out.Lists) == 0 { // Dòng đầu còn hạn là dòng mức độ cao nhất.
			out.severity, out.Description = e.severity, e.description
		}
		if len(out.Lists) < alertcontract.MaxIndicatorLists && !slices.Contains(out.Lists, e.list) {
			out.Lists = append(out.Lists, e.list)
		}
	}
	return out, len(out.Lists) > 0
}

// loadIocsSQL đọc mọi dòng còn đối chiếu được (chưa thu hồi, không bị loại trừ), kể cả đã
// hết hạn: dịch vụ dừng 2 giờ thì IoC hết hạn trong lúc đó vẫn phải được đối chiếu với sự
// kiện trước hạn (06.17 mục 5.1).
const loadIocsSQL = `
SELECT e.value, e.kind, e.severity_id, e.expires_at, e.description, l.name
FROM ioc_entry AS e JOIN ioc_list AS l USING (list_id)
WHERE e.revoked_at IS NULL AND NOT EXISTS (SELECT 1 FROM ioc_exclusion AS x WHERE x.value = e.value)
ORDER BY e.value, e.severity_id DESC, l.name`

// loadIocs nạp danh sách từ PostgreSQL. Trả lỗi của PostgreSQL.
func (l *Ledger) loadIocs(ctx context.Context) (*iocSet, error) {
	set := &iocSet{values: map[string]iocValue{}, expires: map[string]time.Time{}}
	err := each(ctx, l.db, func(rows *sql.Rows) error {
		var (
			value, kind string
			e           iocEntry
		)
		if err := rows.Scan(&value, &kind, &e.severity, &e.expires, &e.description, &e.list); err != nil {
			return err
		}
		v := set.values[value]
		v.kind, v.entries = kind, append(v.entries, e)
		set.values[value] = v
		if e.expires.After(set.expires[value]) {
			set.expires[value] = e.expires
		}
		return nil
	}, loadIocsSQL)
	if err != nil {
		return nil, fmt.Errorf("nạp danh sách IoC: %w", err)
	}
	return set, nil
}

// Indicators trả các giá trị IoC mà lát của lô phải tìm, kèm hạn xa nhất của mỗi giá trị, và
// giữ phần còn lại trên lô để Commit dựng cảnh báo. Gọi sau Claim, trước khi đọc kho.
//
// Danh sách chỉ đọc lại khi change_seq của luật đổi. Lô mang số đọc trước danh sách, nên danh
// sách đổi ở giữa thì Commit thấy lệch, bỏ kết quả và lát được đọc lại (06.17 mục 5.1).
//
// Việc đối chiếu lùi cho giá trị mới (lý do ioc) trả rỗng ở bản này (ticket 42).
//
// Tham số lot là lô của luật IoC, từ Claim. Map trả về dùng chung, bên gọi không được sửa.
// Trả map rỗng khi không có gì để tìm, hoặc lỗi của PostgreSQL.
func (l *Ledger) Indicators(ctx context.Context, lot *Lot) (map[string]time.Time, error) {
	if lot.reason == "ioc" {
		return nil, nil
	}
	seq := lot.Rules[0].changeSeq // Luật IoC luôn đi một mình: chỉ có một luật loại này.
	l.iocs.mu.Lock()
	set, cached := l.iocs.set, l.iocs.seq
	l.iocs.mu.Unlock()
	if set == nil || cached != seq {
		var err error
		if set, err = l.loadIocs(ctx); err != nil {
			return nil, err
		}
		l.iocs.mu.Lock()
		l.iocs.set, l.iocs.seq = set, seq
		l.iocs.mu.Unlock()
	}
	lot.iocs = set
	return set.expires, nil
}
