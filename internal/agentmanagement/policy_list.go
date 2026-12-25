package agentmanagement

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Cộng dồn loại trừ quét và chặn ứng dụng theo cây nhóm, các trần, và ghi policy đích của chúng (LLD 9.4 mục 4.2).
// Khác lịch quét ở chỗ nhóm con thêm vào chứ không thay phần của nhóm cha.

// mergedEntry là một mục có hiệu lực ở một nhóm.
type mergedEntry struct {
	policyEntry           // Mục như nhóm source đã lưu, kể cả ghi chú.
	source      uuid.UUID // Nhóm đã thêm mục này; trùng nhau thì là nhóm gần gốc nhất.
}

// mergedList là danh sách có hiệu lực của một mục ở một nhóm. Nó chỉ giữ phần nhóm đó thêm và trỏ tới danh sách của
// nhóm trên, nên cả cây 1.000 nhóm không phải chép danh sách của nhóm gốc 1.000 lần.
type mergedList struct {
	section string          // Một phần tử của listSections.
	above   *mergedList     // Danh sách của nhóm trên; nil ở trên nhóm gốc.
	added   []mergedEntry   // Mục nhóm này thêm mà các nhóm trên chưa có.
	keys    map[string]bool // Khoá so trùng của added.
	count   int             // Tổng số mục, gồm cả của các nhóm trên.

	digest []byte // SHA-256 của content; nil khi chưa tính. Chỉ fingerprint đọc và ghi.
	size   int    // Độ dài content, byte; có nghĩa khi digest khác nil.
}

// has báo danh sách đã có một mục mang khoá so trùng key.
func (l *mergedList) has(key string) bool {
	for at := l; at != nil; at = at.above {
		if at.keys[key] {
			return true
		}
	}
	return false
}

// with trả danh sách sau khi nhóm id thêm entries. Không thêm được mục mới nào thì trả chính l, để các nhóm giống nhau
// dùng chung một lần tính băm.
func (l *mergedList) with(id uuid.UUID, entries []policyEntry) *mergedList {
	if len(entries) == 0 {
		return l // Đa số nhóm không thêm gì.
	}
	out := &mergedList{section: l.section, above: l, keys: map[string]bool{}, count: l.count}
	for _, entry := range entries {
		if key := entry.key(); !out.has(key) {
			out.keys[key] = true
			out.added = append(out.added, mergedEntry{policyEntry: entry, source: id})
		}
	}
	if len(out.added) == 0 {
		return l
	}
	out.count += len(out.added)
	return out
}

// entryKinds là thứ tự của các loại trong danh sách có hiệu lực, cũng là thứ tự trường trong ScanExclusionsV1.
var entryKinds = []string{contract.PolicyEntryFolder, contract.PolicyEntryFile, contract.PolicyEntrySHA256}

// entries trả mọi mục có hiệu lực theo thứ tự cố định: thư mục, tệp, mã băm; trong mỗi loại tăng dần theo byte.
func (l *mergedList) entries() []mergedEntry {
	out := make([]mergedEntry, 0, l.count)
	for at := l; at != nil; at = at.above {
		out = append(out, at.added...)
	}
	slices.SortFunc(out, func(a, b mergedEntry) int {
		return cmp.Or(cmp.Compare(slices.Index(entryKinds, a.Kind), slices.Index(entryKinds, b.Kind)), strings.Compare(a.Value, b.Value))
	})
	return out
}

// content trả nội dung đẩy xuống Agent, dạng ScanExclusionsV1 hoặc AppBlocksV1. Danh sách trống ra nội dung rỗng, khác
// nil. Cùng tập mục luôn ra cùng nội dung vì các mục đã xếp thứ tự. Trả lỗi khi mã băm đang lưu không phải hex.
func (l *mergedList) content() ([]byte, error) {
	var folders, files []string
	var hashes [][]byte
	for _, entry := range l.entries() {
		switch entry.Kind {
		case contract.PolicyEntryFolder:
			folders = append(folders, entry.Value)
		case contract.PolicyEntryFile:
			files = append(files, entry.Value)
		default:
			hash, err := hex.DecodeString(entry.Value)
			if err != nil {
				return nil, fmt.Errorf("đọc SHA-256 trong danh sách %s: %w", l.section, err)
			}
			hashes = append(hashes, hash)
		}
	}
	var message proto.Message = &uplink.ScanExclusionsV1{Folders: folders, Files: files, Sha256: hashes}
	if l.section == contract.PolicySectionAppBlocks {
		message = &uplink.AppBlocksV1{Files: files, Sha256: hashes} // Không có thư mục: listFromProto đã từ chối.
	}
	// Tất định vì cùng lý do với scanSetting.content.
	out, err := proto.MarshalOptions{Deterministic: true}.Marshal(message)
	if err != nil {
		return nil, fmt.Errorf("tuần tự hoá danh sách %s: %w", l.section, err)
	}
	if out == nil {
		out = []byte{} // Cột content không nhận NULL.
	}
	return out, nil
}

// fingerprint trả SHA-256 và độ dài của content, tính một lần. Không giữ nội dung: cả cây có thể tới hàng trăm MiB
// trước khi bị trần 32 MiB từ chối.
func (l *mergedList) fingerprint() (digest []byte, size int, err error) {
	if l.digest == nil {
		content, err := l.content()
		if err != nil {
			return nil, 0, err
		}
		sum := sha256.Sum256(content)
		l.digest, l.size = sum[:], len(content)
	}
	return l.digest, l.size, nil
}

// listTarget là policy đích của một nhóm ở một danh sách.
type listTarget struct {
	list   *mergedList // Không bao giờ nil; trống khi chưa nhóm nào thêm.
	locked uuid.UUID   // Nhóm đang khoá mục này, có thể là chính nó; uuid.Nil khi không khoá.
}

// listTargets là policy đích của một nhóm ở cả hai danh sách, theo thứ tự listSections.
type listTargets [listCount]listTarget

// count là số mục tính vào trần contract.MaxPolicyEntries: chung cả hai danh sách (Đ2).
func (t listTargets) count() int {
	total := 0
	for _, target := range t {
		total += target.list.count
	}
	return total
}

// listMerger cộng dồn hai danh sách trên một cây, nhớ kết quả từng nhóm. Cây không được đổi trong lúc dùng.
type listMerger struct {
	tree groupTree                 // Cây cần cộng dồn.
	done map[uuid.UUID]listTargets // Kết quả đã có, để nhóm con không đi lại từ gốc.
	none listTargets               // Của "phía trên nhóm gốc": trống và không khoá.
}

// newListMerger dựng bộ cộng dồn cho tree.
func newListMerger(tree groupTree) *listMerger {
	m := &listMerger{tree: tree, done: make(map[uuid.UUID]listTargets, len(tree))}
	for i, section := range listSections {
		m.none[i].list = &mergedList{section: section}
	}
	return m
}

// at trả policy đích của nhóm id: đi từ nhóm gốc xuống, mỗi nhóm thêm phần của mình, gặp nhóm khoá thì các nhóm dưới nó
// không thêm được gì. Nhóm không có trong cây thì trống.
func (m *listMerger) at(id uuid.UUID) listTargets {
	current := m.none
	for _, node := range m.tree.path(id) {
		if known, ok := m.done[node.id]; ok {
			current = known
			continue
		}
		for i, own := range node.own.lists {
			if current[i].locked != uuid.Nil {
				continue
			}
			current[i].list = current[i].list.with(node.id, own.entries)
			if own.locked {
				current[i].locked = node.id
			}
		}
		m.done[node.id] = current
	}
	return current
}

// contentBytes trả tổng nội dung hai danh sách của mọi nhóm, mỗi nội dung khác nhau tính một lần. Bỏ các nhóm vượt
// contract.MaxPolicyEntries, vì nội dung của chúng không được gửi. Dừng ngay khi quá limit, nên kết quả lớn hơn limit
// chỉ có nghĩa là "quá". Trả lỗi như content.
func (m *listMerger) contentBytes(limit int) (int, error) {
	total, seen := 0, map[string]bool{}
	for _, id := range m.tree.sortedIDs() {
		targets := m.at(id)
		if targets.count() > contract.MaxPolicyEntries {
			continue
		}
		for _, target := range targets {
			digest, size, err := target.list.fingerprint()
			if err != nil {
				return 0, err
			}
			if !seen[string(digest)] {
				seen[string(digest)] = true
				total += size
			}
		}
		if total > limit {
			return total, nil
		}
	}
	return total, nil
}

// overLimit trả các nhóm có quá contract.MaxPolicyEntries mục sau khi cộng dồn, và từ chối khi chính thao tác này làm
// vượt thêm một trong ba trần (LLD 9.4 mục 4.2). Nhóm đã vượt từ trước, do Agent Management bản cũ dời nhóm, thì không
// chặn ai: nó chỉ giữ policy đích cũ.
//
// Tham số:
//   - after:  cây sau thay đổi, đã bỏ phần của các nhóm mất giá trị.
//   - before: cây như lúc đọc. Nhóm vừa tạo không có trong đó, nên với nó mọi mục đều là thêm.
//
// Trả POLICY_TOO_MANY_ENTRIES kèm các nhóm vượt, gần gốc trước, rỗng khi chỉ vượt trần của cả cây; POLICY_TOO_LARGE; hoặc
// lỗi như mergedList.content.
func overLimit(after, before *listMerger) (map[uuid.UUID]bool, error) {
	over := map[uuid.UUID]bool{}
	worse := map[uuid.UUID]int{} // Số mục của các nhóm vượt thêm vì thao tác này.
	for id, node := range after.tree {
		count := after.at(id).count()
		grew := false
		if count > contract.MaxPolicyEntries {
			over[id], grew = true, count > before.at(id).count()
		}
		// Bảng lịch sử không nhận danh sách riêng quá trần, kể cả khi phần dài ra trùng với nhóm trên, hay khi nhóm đang
		// vượt nhiều hơn thế.
		for _, own := range node.own.lists {
			if n := len(own.entries); n > contract.MaxPolicyEntries {
				grew, count = true, max(count, n)
			}
		}
		if grew {
			worse[id] = count
		}
	}
	if total := after.tree.ownEntries(); len(worse) > 0 || total > contract.MaxTreePolicyEntries && total > before.tree.ownEntries() {
		return nil, tooManyEntries(after.tree, worse)
	}
	size, err := after.contentBytes(contract.MaxTreePolicyBytes)
	if err != nil || size <= contract.MaxTreePolicyBytes {
		return over, err
	}
	// Quá trần. Hiếm khi tới đây, nên mới tính cây trước đó: nó cũng quá thì chỉ từ chối khi nay còn nặng hơn.
	old, err := before.contentBytes(contract.MaxTreePolicyBytes)
	if err == nil && old > contract.MaxTreePolicyBytes {
		if old, err = before.contentBytes(math.MaxInt); err == nil {
			size, err = after.contentBytes(math.MaxInt)
		}
	}
	if err != nil || size <= old {
		return over, err
	}
	return nil, groupRefused(contract.PolicyTooLarge, "Nội dung gửi xuống của cả cây nhóm quá lớn.")
}

// tooManyEntries dựng lỗi POLICY_TOO_MANY_ENTRIES cho các nhóm trong over, số mục theo ID. Kể nhóm gần gốc nhất trước, vì
// các nhóm dưới nó thường vượt theo; tối đa contract.MaxReportedOverGroups nhóm.
func tooManyEntries(tree groupTree, over map[uuid.UUID]int) error {
	ids := slices.DeleteFunc(tree.sortedIDs(), func(id uuid.UUID) bool { return over[id] == 0 })
	slices.SortStableFunc(ids, func(a, b uuid.UUID) int { return cmp.Compare(tree.depth(a), tree.depth(b)) })
	groups := []contract.PolicyOverGroup{} // Khác nil: nil ra "null".
	for _, id := range ids[:min(len(ids), contract.MaxReportedOverGroups)] {
		groups = append(groups, contract.PolicyOverGroup{GroupID: id.String(), Name: tree[id].name, Entries: over[id]})
	}
	raw, err := json.Marshal(groups)
	if err != nil {
		return fmt.Errorf("đóng gói danh sách nhóm vượt trần: %w", err) // Không xảy ra: chỉ có chữ và số.
	}
	return rpcerr.NewMetadata(codes.FailedPrecondition, contract.Domain, contract.PolicyTooManyEntries,
		"Có nhóm quá số mục cho phép, hoặc cả cây quá số mục cho phép.", map[string]string{contract.PolicyErrorGroups: string(raw)})
}

// ownEntries là tổng số mục riêng của mọi nhóm, gồm cả mục đang nằm dưới khoá.
func (t groupTree) ownEntries() int {
	total := 0
	for _, node := range t {
		for _, own := range node.own.lists {
			total += len(own.entries)
		}
	}
	return total
}

// storedListTarget là một dòng agent_group_list_target đang lưu. digest là nil khi thiếu dòng.
type storedListTarget struct {
	digest  []byte    // SHA-256 của nội dung, 32 byte.
	entries int       // Số mục lúc ghi.
	locked  uuid.UUID // uuid.Nil khi không khoá.
	over    bool      // Nhóm vượt trần nên dòng còn là bản cũ.
}

// listContentBatch là số byte nội dung tối đa một câu ghi (LLD 9.4 mục 4.2), để một lần lưu 32 MiB không dựng một câu
// 32 MiB trong bộ nhớ. Một nội dung lớn nhất chưa tới 1 MiB nên luôn vừa.
const listContentBatch = 8 << 20

// writeLists ghi policy đích hai danh sách khác với bản đang lưu, thêm dòng còn thiếu, và đánh dấu các nhóm vượt trần.
// changed_at chỉ đổi khi nội dung đổi, như writeSchedules. Trả lỗi database.
func (p policyPlan) writeLists(ctx context.Context, tx *sql.Tx) error {
	var (
		groups, locks []uuid.UUID // Mỗi phần tử là một dòng sẽ ghi, cùng vị trí ở năm mảng.
		sections      []string
		digests       [][]byte
		counts        []int
		over          []uuid.UUID
		contents      [][]byte // Nội dung mới đang gom.
		pending       int      // Tổng độ dài của contents.
	)
	flush := func() error {
		if len(contents) == 0 {
			return nil
		}
		// DO UPDATE để khoá dòng đang có: lượt dọn không xoá được nó trước khi policy đích trỏ tới.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_policy_content (digest, content) SELECT sha256(c), c FROM unnest($1::bytea[]) AS c
			ON CONFLICT (digest) DO UPDATE SET used_at = statement_timestamp()`, contents); err != nil {
			return fmt.Errorf("ghi nội dung danh sách: %w", err)
		}
		contents, pending = nil, 0
		return nil
	}
	written := map[string]bool{} // Nội dung đã ghi trong lần này; nhiều nhóm thường dùng chung một nội dung.
	for _, id := range p.tree.sortedIDs() {
		node := p.tree[id]
		if p.over[id] {
			over = append(over, id)
			continue
		}
		for i, target := range p.lists.at(id) {
			digest, size, err := target.list.fingerprint()
			if err != nil {
				return err
			}
			stored, sameContent := node.lists[i], bytes.Equal(node.lists[i].digest, digest)
			if sameContent && stored.entries == target.list.count && stored.locked == target.locked && !stored.over {
				continue
			}
			groups, locks = append(groups, id), append(locks, target.locked)
			sections, digests, counts = append(sections, listSections[i]), append(digests, digest), append(counts, target.list.count)
			if sameContent || written[string(digest)] {
				continue // Dòng đang lưu đã giữ nội dung này bằng khoá ngoại.
			}
			written[string(digest)] = true
			content, err := target.list.content()
			if err != nil {
				return err
			}
			if pending+size > listContentBatch {
				if err := flush(); err != nil {
					return err
				}
			}
			contents, pending = append(contents, content), pending+size
		}
	}
	if err := flush(); err != nil {
		return err
	}
	if len(groups) > 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_group_list_target AS t (group_id, section, digest, entries, locked_by)
			SELECT group_id, section, digest, entries, NULLIF(locked, $6)
			FROM unnest($1::uuid[], $2::text[], $3::bytea[], $4::integer[], $5::uuid[]) AS new(group_id, section, digest, entries, locked)
			ON CONFLICT (group_id, section) DO UPDATE
			SET digest = EXCLUDED.digest, entries = EXCLUDED.entries, locked_by = EXCLUDED.locked_by, over_limit = false,
			    changed_at = CASE WHEN t.digest = EXCLUDED.digest THEN t.changed_at ELSE statement_timestamp() END`,
			uuidStrings(groups), sections, digests, counts, uuidStrings(locks), uuid.Nil); err != nil { // uuid.Nil là "không khoá" trong bộ nhớ.
			return fmt.Errorf("ghi policy đích của hai danh sách: %w", err)
		}
	}
	if len(over) > 0 {
		// Giữ nội dung cũ. Dòng còn thiếu thì để thiếu: Máy ở đó cũng là Đang chờ.
		if _, err := tx.ExecContext(ctx, `
			UPDATE agent_group_list_target SET over_limit = true WHERE group_id = ANY($1::uuid[]) AND NOT over_limit`, uuidStrings(over)); err != nil {
			return fmt.Errorf("đánh dấu nhóm vượt trần: %w", err)
		}
	}
	return nil
}

// effectiveListProto đổi danh sách có hiệu lực sang phản hồi cho người có phạm vi scope. Mục của nhóm ngoài phạm vi vẫn
// hiện, vì nó quyết định Máy của người xem chạy thế nào, nhưng không lộ tên nhóm và ghi chú (LLD 9.4 mục 9).
func (t groupTree) effectiveListProto(scope adminScope, target listTarget) *am.EffectiveList {
	out := &am.EffectiveList{LockedBy: t.ref(scope, target.locked)}
	for _, entry := range target.list.entries() {
		item := &am.EffectiveEntry{Entry: entry.proto(), Source: t.ref(scope, entry.source)}
		if item.GetSource().GetOutsideScope() {
			item.Entry.Note = ""
		}
		out.Entries = append(out.Entries, item)
	}
	return out
}
