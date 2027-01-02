package agentmanagement

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Lõi của cây nhóm và policy (LLD 9.3 mục 20.2, 20.3). Mọi thay đổi cây hoặc policy đi cùng một đường:
//
//	gate.enter → lockGroupTree → loadGroupTree → sửa cây trong bộ nhớ → plan → write → commit
//
// editGroupTree giữ bốn bước đầu và commit; mỗi thao tác chỉ viết phần sửa cây của nó. Xem trước (dry_run)
// dùng đúng đường đó, bỏ gate, khoá và write, nên con số người dùng xác nhận không lệch với lúc lưu thật.

// rootGroupID là nhóm gốc do migration 00025 tạo.
var rootGroupID = uuid.MustParse(contract.RootGroupID)

// treeWait: thời gian tối đa một yêu cầu xếp hàng sau thay đổi cây khác, ở mỗi lớp: gate trong tiến
// trình và khoá dòng trong PostgreSQL. Bằng hạn RPC của API Gateway, nên chờ lâu hơn cũng không ai nhận.
const treeWait = 5 * time.Second

// treeGate cho mỗi lúc một yêu cầu sửa cây trong tiến trình này đi tiếp. Người chờ đứng ngoài, chưa lấy
// kết nối, nên một loạt yêu cầu sửa cây không giữ hết pool dùng chung với đường sự kiện. Các tiến trình
// khác nhau vẫn xếp hàng bằng lockGroupTree.
type treeGate chan struct{}

// newTreeGate dựng cổng một chỗ.
func newTreeGate() treeGate { return make(treeGate, 1) }

// enter chờ tới lượt. Trả hàm nhường chỗ, phải gọi đúng một lần; hoặc lỗi khi ctx bị huỷ hay chờ quá
// treeWait, khi đó không có gì phải nhường.
func (g treeGate) enter(ctx context.Context) (leave func(), err error) {
	ctx, cancel := context.WithTimeout(ctx, treeWait)
	defer cancel()
	select {
	case g <- struct{}{}:
		return func() { <-g }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("chờ lượt sửa cây nhóm: %w", ctx.Err())
	}
}

// lockGroupTree xếp tx sau mọi thay đổi cây và policy đang chạy, kể cả của tiến trình khác. Khoá là dòng
// của nhóm gốc, chế độ không đụng khoá ngoại, nên đăng ký, mở phiên và nhận sự kiện không phải chờ.
// Trả lỗi database, gồm cả khi chờ quá treeWait.
func lockGroupTree(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`SET LOCAL lock_timeout = '%dms'`, treeWait.Milliseconds())); err != nil {
		return fmt.Errorf("đặt hạn chờ khoá cây nhóm: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM agent_group WHERE group_id = $1 FOR NO KEY UPDATE`, rootGroupID); err != nil {
		return fmt.Errorf("khoá cây nhóm: %w", err)
	}
	return nil
}

// editGroupTree chạy work trên cây vừa đọc, trong một giao dịch xếp sau mọi thay đổi cây khác, rồi commit.
//
// Tham số:
//   - db:     pool role runtime.
//   - gate:   hàng chờ của tiến trình; chỉ lấy khi sửa thật.
//   - dryRun: true thì work chạy trên một ảnh chụp chỉ đọc, không xếp hàng, không khoá, không commit.
//   - work:   sửa cây trong bộ nhớ và ghi bằng tx. Trả lỗi thì cả giao dịch bị huỷ.
//
// Trả nguyên lỗi của work, hoặc lỗi kho khi không tới lượt, không khoá, đọc hay commit được.
func editGroupTree(ctx context.Context, db *sql.DB, gate treeGate, dryRun bool, work func(tx *sql.Tx, tree groupTree) error) error {
	if dryRun {
		return readSnapshot(ctx, db, func(tx *sql.Tx) error {
			tree, err := loadGroupTree(ctx, tx)
			if err != nil {
				return err
			}
			return work(tx, tree)
		})
	}
	leave, err := gate.enter(ctx)
	if err != nil {
		return err
	}
	defer leave()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch sửa cây nhóm: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockGroupTree(ctx, tx); err != nil {
		return err
	}
	// Trước khi đọc cây và ghi dòng đích: sửa các mốc nằm quá xa ở tương lai, để dấu xác nhận hạ mới không lấy giờ theo một
	// decided_at sai (06.21 mục 4.1 và 10). Nội dung đổi vì việc này thì Agent nhận ở lần đối chiếu 60 giây.
	if _, err := repairFutureTimes(ctx, tx); err != nil {
		return err
	}
	tree, err := loadGroupTree(ctx, tx)
	if err != nil {
		return err
	}
	if err := work(tx, tree); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit thay đổi cây nhóm: %w", err)
	}
	return nil
}

// readSnapshot chạy work trên một ảnh chụp chỉ đọc, để nhiều câu đọc của cùng một phản hồi thấy cùng một
// thời điểm. PostgreSQL từ chối mọi câu ghi trong đó, nên xem trước không thể lỡ tay ghi gì.
//
// Trả nguyên lỗi của work, hoặc lỗi khi không mở được giao dịch.
func readSnapshot(ctx context.Context, db *sql.DB, work func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return fmt.Errorf("mở ảnh chụp đọc: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Chỉ đọc nên không có gì để commit.
	return work(tx)
}

// scanSetting là phần của riêng một nhóm ở mục lịch quét. Giá trị rỗng là kế thừa và không khoá.
type scanSetting struct {
	mode   string  // Rỗng: kế thừa. contract.ScanModeOff: không quét. Còn lại là kiểu quét.
	days   []int16 // 1 là thứ Hai … 7 là Chủ nhật, tăng dần; nil khi không có lịch thật.
	minute int16   // Phút trong ngày theo giờ của Máy; 0 khi không có lịch thật.
	locked bool    // Nhóm bên dưới không đặt riêng được.
}

// isSet báo nhóm có giá trị riêng hoặc khoá riêng, tức có gì đó để mất khi nhóm phía trên khoá.
func (s scanSetting) isSet() bool { return s.mode != "" || s.locked }

// equal so hai phần cài đặt theo nội dung.
func (s scanSetting) equal(o scanSetting) bool {
	return s.mode == o.mode && s.minute == o.minute && s.locked == o.locked && slices.Equal(s.days, o.days)
}

// content trả nội dung đẩy xuống Agent, dạng ScanScheduleV1. Kế thừa mà không có gì để kế thừa, và
// "không quét", đều ra nội dung rỗng: Agent xử lý như nhau nên không phải nhận lại.
func (s scanSetting) content() ([]byte, error) {
	if s.mode != contract.ScanModeQuick && s.mode != contract.ScanModeFull {
		return []byte{}, nil
	}
	schedule := &uplink.ScanScheduleV1{Mode: scanModeProto(s.mode), MinuteOfDay: uint32(s.minute)} // #nosec G115 -- CHECK của bảng giữ 0–1439.
	for _, day := range s.days {
		schedule.IsoDays = append(schedule.IsoDays, uint32(day)) // #nosec G115 -- CHECK của bảng giữ 1–7.
	}
	// Tất định để cùng một lịch luôn ra cùng chuỗi băm. Bản thư viện khác có thể tuần tự hoá khác; khi đó
	// Agent chỉ nhận lại đúng lịch đang có, không quét thêm (LLD 9.3 mục 24 bước 8 so theo nội dung).
	out, err := proto.MarshalOptions{Deterministic: true}.Marshal(schedule)
	if err != nil {
		return nil, fmt.Errorf("tuần tự hoá lịch quét: %w", err)
	}
	return out, nil
}

// groupNode là một nhóm đang dùng, kèm phần policy của riêng nó và các dòng policy đích đang lưu.
type groupNode struct {
	id       uuid.UUID
	parent   uuid.UUID    // uuid.Nil ở nhóm gốc.
	name     string       // Để hiện trong danh sách mất giá trị và nguồn của policy.
	created  time.Time    // Giờ tạo.
	revision int32        // Tăng khi đổi tên hoặc dời.
	version  int32        // Phiên bản policy hiện hành; 0 là chưa từng đặt.
	own      groupSetting // Phần của riêng nhóm này.
	target   policyTarget
	digest   []byte                      // SHA-256 của target.content đang lưu; nil khi thiếu dòng policy đích.
	lists    [listCount]storedListTarget // Policy đích đang lưu của hai danh sách, theo thứ tự listSections.
	before   *groupNode                  // Nhóm như lúc đọc từ kho, trước mọi sửa trong bộ nhớ; nil với nhóm vừa tạo hoặc vừa khôi phục.

	versionStored storedVersionTarget // Phiên bản Agent đích đang lưu; rỗng với nhóm chưa có dòng.
}

// policyTarget là policy đích của một nhóm ở mục lịch quét.
type policyTarget struct {
	content []byte    // Protobuf đẩy xuống Agent; rỗng là không có lịch.
	source  uuid.UUID // Nhóm đã đặt giá trị; uuid.Nil khi chưa nhóm nào đặt.
	locked  uuid.UUID // Nhóm đang khoá mục này, có thể là chính nó; uuid.Nil khi không khoá.
}

// equal so hai policy đích theo nội dung, nguồn và nhóm khoá.
func (t policyTarget) equal(o policyTarget) bool {
	return bytes.Equal(t.content, o.content) && t.source == o.source && t.locked == o.locked
}

// groupTree là mọi nhóm đang dùng, theo ID.
type groupTree map[uuid.UUID]*groupNode

// treeReader là phần của *sql.Tx và *sql.DB mà lõi cây cần để đọc.
type treeReader interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// markLoaded ghi trạng thái hiện tại của mọi nhóm làm trạng thái trước thay đổi. Chép nông là đủ: mọi chỗ sửa cây thay
// cả giá trị, không sửa phần tử của slice.
func (t groupTree) markLoaded() {
	for _, node := range t {
		before := *node
		before.before = nil
		node.before = &before
	}
}

// loaded trả cây như lúc đọc từ kho, để biết một thao tác có làm gì tệ hơn trước không: nhóm nào vừa rơi vào dưới khoá,
// nhóm nào vừa vượt trần. Không có các nhóm vừa tạo.
func (t groupTree) loaded() groupTree {
	out := make(groupTree, len(t))
	for id, node := range t {
		if node.before != nil {
			out[id] = node.before
		}
	}
	return out
}

// loadGroupParents đọc cây mà chỉ có ID và nhóm cha, đủ cho path và visibleParent. Danh sách Máy gọi nó ở mỗi trang, nên
// không kéo theo policy của cả cây.
func loadGroupParents(ctx context.Context, db treeReader) (groupTree, error) {
	rows, err := db.QueryContext(ctx, `SELECT group_id, parent_id FROM agent_group WHERE deleted_at IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("đọc nhóm cha: %w", err)
	}
	defer func() { _ = rows.Close() }()
	tree := groupTree{}
	for rows.Next() {
		node := &groupNode{}
		var parent uuid.NullUUID
		if err := rows.Scan(&node.id, &parent); err != nil {
			return nil, fmt.Errorf("đọc một nhóm cha: %w", err)
		}
		node.parent = parent.UUID
		tree[node.id] = node
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt nhóm cha: %w", err)
	}
	return tree, nil
}

// loadGroupTree đọc cả cây cùng giá trị riêng hiện hành và policy đích đang lưu, trong một câu. Gọi sau
// lockGroupTree, bằng câu riêng, để thấy dữ liệu đã commit trong lúc chờ khoá.
//
// Danh sách riêng đọc theo list_version và thiết đặt phiên bản đích đọc theo agent_version_rev chứ không theo
// policy_version: Agent Management bản cũ lưu lịch thì chỉ tăng policy_version (LLD 9.4 mục 4.4, 06.21 mục 14).
func loadGroupTree(ctx context.Context, db treeReader) (groupTree, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT g.group_id, g.parent_id, g.name, g.created_at, g.revision, g.policy_version,
		       COALESCE(p.scan_mode, ''), to_json(p.scan_days), COALESCE(p.scan_minute, 0), COALESCE(p.scan_locked, false),
		       t.content, t.digest, t.source_group_id, t.locked_by,
		       el.entries, COALESCE(el.locked, false), et.digest, COALESCE(et.entries, 0), et.locked_by, COALESCE(et.over_limit, false),
		       bl.entries, COALESCE(bl.locked, false), bt.digest, COALESCE(bt.entries, 0), bt.locked_by, COALESCE(bt.over_limit, false),
		       COALESCE(av.target, ''), COALESCE(av.locked, false),
		       `+versionTargetColumns+`
		FROM agent_group g
		LEFT JOIN agent_group_policy_target t ON t.group_id = g.group_id AND t.section = $1
		LEFT JOIN agent_group_policy p ON p.group_id = g.group_id AND p.version = g.policy_version
		LEFT JOIN agent_group_policy_list el ON el.group_id = g.group_id AND el.version = g.list_version AND el.section = $2
		LEFT JOIN agent_group_list_target et ON et.group_id = g.group_id AND et.section = $2
		LEFT JOIN agent_group_policy_list bl ON bl.group_id = g.group_id AND bl.version = g.list_version AND bl.section = $3
		LEFT JOIN agent_group_list_target bt ON bt.group_id = g.group_id AND bt.section = $3
		LEFT JOIN agent_group_policy_agent_version av ON av.group_id = g.group_id AND av.version = g.agent_version_rev
		LEFT JOIN agent_group_version_target vt ON vt.group_id = g.group_id
		WHERE g.deleted_at IS NULL`, contract.PolicySectionScanSchedule, listSections[0], listSections[1])
	if err != nil {
		return nil, fmt.Errorf("đọc cây nhóm: %w", err)
	}
	defer func() { _ = rows.Close() }()
	tree := groupTree{}
	for rows.Next() {
		node := &groupNode{}
		var parent, source, locked uuid.NullUUID
		var days []byte // JSON, vì database/sql không quét thẳng mảng số của PostgreSQL.
		var entries [listCount][]byte
		var listLocked [listCount]uuid.NullUUID
		var version versionTargetRow
		scan := &node.own.scan
		fields := []any{&node.id, &parent, &node.name, &node.created, &node.revision, &node.version,
			&scan.mode, &days, &scan.minute, &scan.locked,
			&node.target.content, &node.digest, &source, &locked}
		for i := range listSections {
			stored := &node.lists[i]
			fields = append(fields, &entries[i], &node.own.lists[i].locked, &stored.digest, &stored.entries, &listLocked[i], &stored.over)
		}
		fields = append(fields, &node.own.agent.target, &node.own.agent.locked)
		fields = append(fields, version.fields()...)
		if err := rows.Scan(fields...); err != nil {
			return nil, fmt.Errorf("đọc một nhóm: %w", err)
		}
		node.versionStored = version.stored()
		if len(days) > 0 {
			if err := json.Unmarshal(days, &scan.days); err != nil {
				return nil, fmt.Errorf("đọc ngày quét của nhóm %s: %w", node.id, err)
			}
		}
		for i, raw := range entries {
			node.lists[i].locked = listLocked[i].UUID
			if len(raw) > 0 {
				if err := json.Unmarshal(raw, &node.own.lists[i].entries); err != nil {
					return nil, fmt.Errorf("đọc danh sách %s của nhóm %s: %w", listSections[i], node.id, err)
				}
			}
		}
		node.parent, node.target.source, node.target.locked = parent.UUID, source.UUID, locked.UUID
		tree[node.id] = node
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt cây nhóm: %w", err)
	}
	tree.markLoaded()
	return tree, nil
}

// path trả các nhóm từ nhóm gốc xuống id, gồm cả id. Dừng sau số nhóm của cây, nên dữ liệu hỏng có vòng
// cũng không chạy mãi.
func (t groupTree) path(id uuid.UUID) []*groupNode {
	var path []*groupNode
	for node := t[id]; node != nil && len(path) <= len(t); node = t[node.parent] {
		path = append(path, node)
	}
	slices.Reverse(path)
	return path
}

// depth trả tầng của nhóm; nhóm gốc là 1.
func (t groupTree) depth(id uuid.UUID) int { return len(t.path(id)) }

// height trả số tầng của nhánh id, tính cả id; nhóm lá là 1.
func (t groupTree) height(id uuid.UUID) int {
	height := 1
	for below := range t {
		if t.contains(id, below) {
			height = max(height, t.depth(below)-t.depth(id)+1)
		}
	}
	return height
}

// contains báo id nằm trong nhánh của top, kể cả chính top.
func (t groupTree) contains(top, id uuid.UUID) bool {
	return slices.ContainsFunc(t.path(id), func(node *groupNode) bool { return node.id == top })
}

// lockedAbove trả nhóm gần gốc nhất đang khoá mục section ở phía trên id, nil khi không có. Không tính
// khoá của chính id.
func (t groupTree) lockedAbove(id uuid.UUID, section string) *groupNode {
	path := t.path(id)
	for _, node := range path[:max(len(path)-1, 0)] {
		if node.own.isLockedAt(section) {
			return node
		}
	}
	return nil
}

// visibleParent trả nhóm phía trên gần nhất của id mà scope được thấy; uuid.Nil khi không có, kể cả khi id
// không còn trong cây.
func (t groupTree) visibleParent(scope adminScope, id uuid.UUID) uuid.UUID {
	path := t.path(id)
	for i := len(path) - 2; i >= 0; i-- { // Phần tử cuối là chính id.
		if scope.contains(path[i].id) {
			return path[i].id
		}
	}
	return uuid.Nil
}

// effective tính policy đích của id ở mục lịch quét, đi từ nhóm gốc xuống (LLD 9.3 mục 20.3): giá trị gần nhất thắng, và
// các nhóm dưới một nhóm đang khoá không đóng góp gì. Không đọc policy đích đang lưu.
func (t groupTree) effective(id uuid.UUID) (policyTarget, error) {
	target := policyTarget{content: []byte{}}
	for _, node := range t.path(id) {
		if node.own.scan.mode != "" {
			content, err := node.own.scan.content()
			if err != nil {
				return policyTarget{}, err
			}
			target.content, target.source = content, node.id
		}
		if node.own.scan.locked {
			target.locked = node.id
			break
		}
	}
	return target, nil
}

// sortedIDs trả ID mọi nhóm theo thứ tự cố định, để hai lần tính ra cùng danh sách và cùng thứ tự ghi.
func (t groupTree) sortedIDs() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(t))
	for id := range t {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return ids
}

// stale báo lịch quét đang lưu làm policy đích của node khác target về nội dung, tức Agent của nhóm phải nhận bản mới.
func (n *groupNode) stale(target policyTarget) bool {
	sum := sha256.Sum256(target.content)
	return !bytes.Equal(n.digest, sum[:])
}
