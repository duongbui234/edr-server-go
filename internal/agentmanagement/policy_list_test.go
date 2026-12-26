package agentmanagement

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Vị trí của hai danh sách trong mảng [listCount].
const (
	exclusions = 0
	blocks     = 1
)

// list dựng phần cài đặt loại trừ từ các giá trị: có chữ "\" cuối là thư mục, 64 ký tự là mã băm, còn lại là tệp.
func list(values ...string) listSetting {
	var out listSetting
	for _, value := range values {
		entry := policyEntry{Kind: contract.PolicyEntryFile, Value: value, Note: "ghi chú của " + value}
		if folder, ok := strings.CutSuffix(value, `\`); ok {
			entry.Kind, entry.Value = contract.PolicyEntryFolder, folder
		} else if len(value) == 64 {
			entry.Kind = contract.PolicyEntrySHA256
		}
		out.entries = append(out.entries, entry)
	}
	return out
}

// lockedList trả l kèm khoá.
func lockedList(l listSetting) listSetting { l.locked = true; return l }

// inSection đặt l vào danh sách ở vị trí i của một nhóm không có gì khác.
func inSection(i int, l listSetting) groupSetting {
	var out groupSetting
	out.lists[i] = l
	return out
}

// asLoaded đánh dấu trạng thái hiện tại của cây là trạng thái vừa đọc từ kho, như loadGroupTree.
func asLoaded(tree groupTree) groupTree { tree.markLoaded(); return tree }

// Danh sách có hiệu lực trên cây 5 tầng: cộng dồn từ gốc xuống, trùng thì giữ mục của nhóm gần gốc nhất, gặp nhóm
// khoá thì dừng (ticket 27; LLD 9.4 mục 4.2). want là "giá trị @ tầng nguồn"; lock là tầng tính từ 1, 0 là không có.
func TestEffectiveListOnFiveLevels(t *testing.T) {
	none := listSetting{}
	for _, tc := range []struct {
		name   string
		levels []listSetting
		want   []string
		lock   int
	}{
		{"không nhóm nào thêm", []listSetting{none, none, none, none, none}, nil, 0},
		{"mỗi tầng thêm một mục", []listSetting{list(`C:\5\`), list(`C:\4\`), list(`C:\3\`), list(`C:\2\`), list(`C:\1\`)},
			[]string{`C:\1 @5`, `C:\2 @4`, `C:\3 @3`, `C:\4 @2`, `C:\5 @1`}, 0},
		{"trùng giữa hai nhóm, khác hoa thường", []listSetting{none, list(`C:\Tạm\`), none, list(`C:\tạm\`, `C:\b\`), none},
			[]string{`C:\Tạm @2`, `C:\b @4`}, 0},
		{"thư mục, tệp rồi mã băm", []listSetting{list(someHash, `C:\z`), list(`C:\y\`), none, none, none},
			[]string{`C:\y @2`, `C:\z @1`, someHash + ` @1`}, 0},
		{"khoá ở nhóm gốc", []listSetting{lockedList(list(`C:\a\`)), list(`C:\b\`), list(`C:\c\`), none, none}, []string{`C:\a @1`}, 1},
		{"khoá ở tầng 2", []listSetting{list(`C:\a\`), lockedList(list(`C:\b\`)), list(`C:\c\`), none, list(`C:\d\`)}, []string{`C:\a @1`, `C:\b @2`}, 2},
		{"khoá ở tầng 3 mà không thêm gì", []listSetting{list(`C:\a\`), none, lockedList(none), list(`C:\c\`), none}, []string{`C:\a @1`}, 3},
		{"khoá ở tầng 4", []listSetting{list(`C:\a\`), none, none, lockedList(list(`C:\c\`)), list(`C:\d\`)}, []string{`C:\a @1`, `C:\c @4`}, 4},
		{"khoá của chính nhóm", []listSetting{list(`C:\a\`), none, none, none, lockedList(list(`C:\d\`))}, []string{`C:\a @1`, `C:\d @5`}, 5},
	} {
		for i, section := range listSections {
			if section == contract.PolicySectionAppBlocks && strings.Contains(fmt.Sprint(tc.levels), contract.PolicyEntryFolder) && tc.name != "không nhóm nào thêm" {
				continue // Chặn ứng dụng không có thư mục; ca của nó nằm ở bài dưới.
			}
			t.Run(tc.name+" "+section, func(t *testing.T) {
				settings := make([]groupSetting, len(tc.levels))
				for level, own := range tc.levels {
					settings[level] = inSection(i, own)
				}
				tree, ids := chainTree(settings...)
				got := newListMerger(tree).at(ids[4])
				var have []string
				for _, entry := range got[i].list.entries() {
					require.Equal(t, "ghi chú của "+entry.Value, strings.TrimSuffix(entry.Note, `\`), "ghi chú của đúng mục được giữ")
					have = append(have, fmt.Sprintf("%s @%d", entry.Value, 1+slices.Index(ids, entry.source)))
				}
				require.Equal(t, tc.want, have)
				require.Equal(t, len(tc.want), got.count(), "mục kia không có gì")
				require.Equal(t, tc.lock, 1+slices.Index(ids, got[i].locked))
				require.Equal(t, uuid.Nil, got[1-i].locked, "khoá một mục không khoá mục kia")
			})
		}
	}
}

// Nội dung gửi xuống Agent chỉ phụ thuộc tập mục: khác thứ tự nhập, khác ghi chú hay khác nhóm nguồn vẫn ra cùng chuỗi
// băm, nên Agent không phải nhận lại.
func TestListContentIsCanonical(t *testing.T) {
	other := strings.Repeat("0", 63) + "1"
	content := func(i int, settings ...listSetting) []byte {
		t.Helper()
		levels := make([]groupSetting, len(settings))
		for level, own := range settings {
			levels[level] = inSection(i, own)
		}
		tree, ids := chainTree(levels...)
		merged := newListMerger(tree).at(ids[len(ids)-1])[i].list
		out, err := merged.content()
		require.NoError(t, err)
		digest, size, err := merged.fingerprint()
		require.NoError(t, err)
		sum := sha256.Sum256(out)
		require.Equal(t, sum[:], digest)
		require.Equal(t, len(out), size)
		return out
	}
	one := content(exclusions, list(`C:\b\`, `C:\a\`, `C:\Z\`, `C:\t`, someHash, other))
	require.Equal(t, one, content(exclusions, list(someHash, `C:\Z\`), list(other, `C:\t`, `C:\a\`), list(`C:\b\`)))
	renamed := list(`C:\a\`, `C:\b\`, `C:\Z\`, `C:\t`, someHash, other)
	for i := range renamed.entries {
		renamed.entries[i].Note = "khác"
	}
	require.Equal(t, one, content(exclusions, renamed))
	require.NotEqual(t, one, content(exclusions, list(`C:\b\`, `C:\a\`, `C:\Z\`, `C:\t`, someHash)))

	var sent uplink.ScanExclusionsV1
	require.NoError(t, proto.Unmarshal(one, &sent))
	low, err := hex.DecodeString(other)
	require.NoError(t, err)
	high, err := hex.DecodeString(someHash)
	require.NoError(t, err)
	require.True(t, proto.Equal(&uplink.ScanExclusionsV1{Folders: []string{`C:\Z`, `C:\a`, `C:\b`}, Files: []string{`C:\t`}, Sha256: [][]byte{low, high}}, &sent),
		"tăng dần theo byte: %v", &sent)

	var blocked uplink.AppBlocksV1
	require.NoError(t, proto.Unmarshal(content(blocks, list(someHash, `C:\b.exe`), list(`C:\a.exe`)), &blocked))
	require.True(t, proto.Equal(&uplink.AppBlocksV1{Files: []string{`C:\a.exe`, `C:\b.exe`}, Sha256: [][]byte{high}}, &blocked), &blocked)

	empty := content(blocks, listSetting{})
	require.NotNil(t, empty, "cột content không nhận NULL")
	require.Empty(t, empty)
}

// Khoá chỉ lấy đúng mục bị khoá: hai mục kia của nhóm bên dưới còn nguyên. Mất hai mục vì hai nhóm khoá khác nhau thì
// nguyên nhân là nhóm gần gốc hơn (LLD 9.4 mục 4.2).
func TestPlanTakesOnlyTheLockedSections(t *testing.T) {
	full := groupSetting{scan: locked(weekday), lists: [listCount]listSetting{list(`C:\a\`), lockedList(list(someHash))}}
	for _, tc := range []struct {
		name       string
		root, mid  groupSetting
		lost, kept groupSetting
		cause      int // Tầng của nhóm khoá.
	}{
		{"khoá lịch", groupSetting{scan: locked(off)}, groupSetting{}, groupSetting{scan: full.scan}, groupSetting{lists: full.lists}, 1},
		{"khoá loại trừ", inSection(exclusions, lockedList(listSetting{})), groupSetting{},
			inSection(exclusions, full.lists[exclusions]), groupSetting{scan: full.scan, lists: [listCount]listSetting{{}, full.lists[blocks]}}, 1},
		{"khoá chặn", inSection(blocks, lockedList(listSetting{})), groupSetting{},
			inSection(blocks, full.lists[blocks]), groupSetting{scan: full.scan, lists: [listCount]listSetting{full.lists[exclusions]}}, 1},
		{"hai nhóm khoá hai mục", inSection(blocks, lockedList(listSetting{})), groupSetting{scan: locked(off)},
			groupSetting{scan: full.scan, lists: [listCount]listSetting{{}, full.lists[blocks]}}, inSection(exclusions, full.lists[exclusions]), 1},
		{"hai nhóm khoá hai mục, đảo tầng", groupSetting{}, groupSetting{scan: locked(off), lists: [listCount]listSetting{lockedList(listSetting{})}},
			groupSetting{scan: full.scan, lists: [listCount]listSetting{full.lists[exclusions]}}, inSection(blocks, full.lists[blocks]), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, ids := chainTree(tc.root, tc.mid, full)
			plan, err := tree.plan()
			require.NoError(t, err)
			require.Equal(t, []policyLoss{{group: ids[2], name: "tầng 3", lost: tc.lost, cause: ids[tc.cause-1]}}, plan.losses)
			require.Equal(t, tc.kept, tree[ids[2]].own)
		})
	}
}

// Nhóm đã nằm dưới khoá từ trước, do bản cũ dời vào, không bị tính là mất: người sửa nhóm khác không phải xác nhận
// thay. Danh sách của nó còn đó mà không có hiệu lực, và có hiệu lực lại khi mở khoá (LLD 9.4 mục 4.4).
func TestPlanIgnoresGroupsAlreadyUnderALock(t *testing.T) {
	tree, ids := chainTree(inSection(blocks, lockedList(list(someHash))), inSection(blocks, list(`C:\a.exe`)), groupSetting{})
	asLoaded(tree)
	beside := uuid.New()
	tree[beside] = &groupNode{id: beside, parent: ids[0], own: groupSetting{scan: weekday}}
	plan, err := tree.plan()
	require.NoError(t, err)
	require.Empty(t, plan.losses)
	require.Empty(t, plan.digest)
	require.Equal(t, 1, plan.lists.at(ids[2]).count(), "mục dưới khoá không có hiệu lực")
	require.True(t, tree[ids[1]].own.isSet(), "mà vẫn còn")

	tree[ids[0]].own.lists[blocks].locked = false
	plan, err = tree.plan()
	require.NoError(t, err)
	require.Empty(t, plan.losses)
	require.Equal(t, 2, plan.lists.at(ids[2]).count())

	// Khoá ở một mục khác thì mục đang nằm dưới khoá cũ vẫn không bị tính.
	tree[ids[0]].own.lists[blocks].locked = true
	tree[ids[0]].own.scan = locked(off)
	plan, err = tree.plan()
	require.NoError(t, err)
	require.Equal(t, []policyLoss{{group: beside, lost: groupSetting{scan: weekday}, cause: ids[0]}}, plan.losses)
}

// Dấu vân tay tính trên nội dung đầy đủ của danh sách sẽ mất, kể cả ghi chú và khoá.
func TestLossesDigestCoversListContent(t *testing.T) {
	digest := func(lost listSetting) string {
		tree := groupTree{rootGroupID: {id: rootGroupID, own: inSection(blocks, lockedList(listSetting{}))}}
		child := uuid.MustParse("6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11")
		tree[child] = &groupNode{id: child, parent: rootGroupID, own: inSection(blocks, lost)}
		plan, err := tree.plan()
		require.NoError(t, err)
		return plan.digest
	}
	one, noted := list(`C:\a.exe`), list(`C:\a.exe`)
	noted.entries[0].Note = "khác"
	seen := map[string]bool{}
	for _, lost := range []listSetting{one, noted, lockedList(one), list(`C:\b.exe`), list(`C:\a.exe`, `C:\b.exe`), lockedList(listSetting{})} {
		seen[digest(lost)] = true
	}
	require.Len(t, seen, 6)
	require.Equal(t, digest(one), digest(list(`C:\a.exe`)))
}

// refusedGroups đọc danh sách nhóm trong lỗi POLICY_TOO_MANY_ENTRIES.
func refusedGroups(t *testing.T, err error) []contract.PolicyOverGroup {
	t.Helper()
	require.Equal(t, contract.PolicyTooManyEntries, rpcerr.Reason(err), err)
	info, ok := status.Convert(err).Details()[0].(*errdetails.ErrorInfo)
	require.True(t, ok)
	var out []contract.PolicyOverGroup
	require.NoError(t, json.Unmarshal([]byte(info.GetMetadata()[contract.PolicyErrorGroups]), &out))
	require.NotNil(t, out, "mảng không bao giờ là null")
	return out
}

// Trần 500 mục tính chung hai danh sách, xét mọi nhóm kể cả nhóm chưa có Máy. Chỉ từ chối khi chính thao tác này làm
// vượt thêm: nhóm vượt từ trước giữ policy đích cũ và không chặn ai (LLD 9.4 mục 4.2).
func TestEntryLimitPerGroup(t *testing.T) {
	entries := func(prefix string, n int) listSetting { return listSetting{entries: numberedFolders(prefix, n)} }
	tree, ids := chainTree(groupSetting{lists: [listCount]listSetting{entries(`C:\a`, 200), entries(`C:\b`, 200)}}, inSection(exclusions, entries(`C:\c`, 50)), groupSetting{})
	asLoaded(tree)
	tree[ids[2]].own = inSection(blocks, entries(`C:\d`, 50))
	plan, err := tree.plan()
	require.NoError(t, err, "đúng 500 mục")
	require.Empty(t, plan.over)

	tree[ids[2]].own = inSection(blocks, entries(`C:\d`, 51))
	_, err = tree.plan()
	require.Equal(t, []contract.PolicyOverGroup{{GroupID: ids[2].String(), Name: "tầng 3", Entries: 501}}, refusedGroups(t, err))
	tree[ids[2]].own = inSection(blocks, listSetting{entries: append(numberedFolders(`C:\d`, 50), numberedFolders(`c:\B`, 9)...)})
	_, err = tree.plan()
	require.NoError(t, err, "mục trùng với nhóm trên không tính thêm")

	// Thêm ở trên làm mọi nhóm dưới vượt: kể từ nhóm gần gốc nhất.
	tree[ids[2]].own = groupSetting{}
	tree[ids[0]].own.lists[exclusions] = entries(`C:\a`, 251)
	_, err = tree.plan()
	require.Equal(t, []contract.PolicyOverGroup{{GroupID: ids[1].String(), Name: "tầng 2", Entries: 501}, {GroupID: ids[2].String(), Name: "tầng 3", Entries: 501}}, refusedGroups(t, err))

	// Bản cũ đã để lại nhóm 600 mục. Sửa nhóm khác được, bớt được dù còn vượt, thêm thì không.
	tree, ids = chainTree(inSection(exclusions, entries(`C:\a`, 300)), inSection(exclusions, entries(`C:\b`, 300)), groupSetting{})
	beside := uuid.New()
	tree[beside] = &groupNode{id: beside, parent: ids[0], name: "bên cạnh"}
	asLoaded(tree)
	tree[beside].own = inSection(blocks, entries(`C:\c`, 1))
	plan, err = tree.plan()
	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]bool{ids[1]: true, ids[2]: true}, plan.over)
	require.NotContains(t, plan.due, dueSection{ids[1], contract.PolicySectionScanExclusions}, "nhóm vượt trần giữ policy đích cũ")
	require.Contains(t, plan.due, dueSection{beside, contract.PolicySectionScanExclusions})
	require.Contains(t, plan.changed, beside)
	tree[ids[1]].own = inSection(exclusions, entries(`C:\b`, 250))
	plan, err = tree.plan()
	require.NoError(t, err, "bớt mà còn 550 mục")
	require.Len(t, plan.over, 2)
	tree[ids[1]].own = inSection(exclusions, entries(`C:\b`, 200))
	plan, err = tree.plan()
	require.NoError(t, err)
	require.Empty(t, plan.over, "vừa đủ 500 thì hết vượt")
	tree[ids[1]].own = inSection(exclusions, entries(`C:\b`, 301))
	_, err = tree.plan()
	require.Len(t, refusedGroups(t, err), 2)

	// Nhóm mới dưới một nhóm đang vượt là thêm một nhóm vượt.
	tree[ids[1]].own = inSection(exclusions, entries(`C:\b`, 300))
	child := uuid.New()
	tree[child] = &groupNode{id: child, parent: ids[1], name: "mới"}
	_, err = tree.plan()
	require.Equal(t, []contract.PolicyOverGroup{{GroupID: child.String(), Name: "mới", Entries: 600}}, refusedGroups(t, err))

	// Một danh sách riêng quá 500 mục không lưu được, kể cả khi nhóm đang vượt nhiều hơn thế.
	tree, ids = chainTree(inSection(exclusions, entries(`C:\a`, 450)), groupSetting{lists: [listCount]listSetting{entries(`C:\b`, 450), entries(`C:\c`, 450)}})
	asLoaded(tree)
	tree[ids[1]].own = inSection(exclusions, entries(`C:\b`, 501))
	_, err = tree.plan()
	require.Equal(t, []contract.PolicyOverGroup{{GroupID: ids[1].String(), Name: "tầng 2", Entries: 951}}, refusedGroups(t, err))
}

// Lỗi chỉ kể tối đa 20 nhóm.
func TestEntryLimitReportsFewGroups(t *testing.T) {
	tree := groupTree{rootGroupID: {id: rootGroupID, name: "gốc", own: inSection(exclusions, listSetting{entries: numberedFolders(`C:\a`, 501)})}}
	for range 30 {
		id := uuid.New()
		tree[id] = &groupNode{id: id, parent: rootGroupID}
	}
	_, err := tree.plan()
	groups := refusedGroups(t, err)
	require.Len(t, groups, contract.MaxReportedOverGroups)
	require.Equal(t, "gốc", groups[0].Name)
}

// wideTree dựng nhóm gốc cùng n nhóm con, mỗi nhóm con có perChild mục riêng.
func wideTree(root groupSetting, n, perChild int) groupTree {
	tree := groupTree{rootGroupID: {id: rootGroupID, own: root}}
	for i := range n {
		id := uuid.New()
		tree[id] = &groupNode{id: id, parent: rootGroupID, own: inSection(exclusions, listSetting{entries: numberedFolders(fmt.Sprintf(`C:\nhom\%04d`, i), perChild)})}
	}
	return tree
}

// Cả cây tối đa 10.000 mục riêng, dù không nhóm nào vượt 500.
func TestEntryLimitForTheWholeTree(t *testing.T) {
	tree := wideTree(groupSetting{}, 25, 400)
	_, err := tree.plan()
	require.NoError(t, err)
	tree[rootGroupID].own = inSection(blocks, listSetting{entries: numberedFolders(`C:\a`, 1)})
	_, err = tree.plan()
	require.Empty(t, refusedGroups(t, err), "không nhóm nào vượt 500")

	asLoaded(tree)
	_, err = tree.plan()
	require.NoError(t, err, "đã vượt từ trước thì không chặn thao tác không thêm mục nào")
	tree[rootGroupID].own.lists[blocks].entries = numberedFolders(`C:\a`, 2)
	_, err = tree.plan()
	require.Empty(t, refusedGroups(t, err))
}

// Tổng nội dung khác nhau tối đa 32 MiB: 490 đường dẫn dài ở nhóm gốc và mỗi nhóm con thêm 9 mục thì mọi trần khác đều
// đạt mà phải ghi mỗi nhóm một nội dung 500 KiB. Ca đủ 1.000 nhóm nằm ở test/integration.
func TestContentLimitForTheWholeTree(t *testing.T) {
	t.Parallel()
	long := listSetting{}
	for i := range 490 {
		long.entries = append(long.entries, policyEntry{Kind: contract.PolicyEntryFile, Value: fmt.Sprintf(`C:\%03d`, i) + strings.Repeat("a", 1018), Note: "x"})
	}
	tree := wideTree(inSection(blocks, long), 99, 9)
	plan, err := tree.plan()
	require.NoError(t, err, "nhóm con không thêm mục chặn nào nên dùng chung một nội dung chặn")
	require.Len(t, plan.changed, 100)

	asLoaded(tree)
	tree[rootGroupID].own.lists[exclusions], tree[rootGroupID].own.lists[blocks] = long, listSetting{}
	_, err = tree.plan()
	require.Equal(t, contract.PolicyTooLarge, rpcerr.Reason(err))

	asLoaded(tree) // Như bản cũ đã dời nhóm để ra cây này: thao tác không làm nặng thêm thì vẫn chạy được.
	_, err = tree.plan()
	require.NoError(t, err)
	tree[rootGroupID].own.lists[blocks] = list(`C:\a.exe`)
	_, err = tree.plan()
	require.Equal(t, contract.PolicyTooLarge, rpcerr.Reason(err))
}

// naiveLists tính lại danh sách có hiệu lực của id bằng cách viết khác hẳn mã thật: đi từ nhóm lên gốc, gộp vào một
// map theo chữ thường, mục ở gần gốc ghi đè mục ở xa.
func naiveLists(tree groupTree, id uuid.UUID, i int) (sent map[string]string, lock uuid.UUID) {
	type stop struct {
		id  uuid.UUID
		own listSetting
	}
	var way []stop
	for at := id; at != uuid.Nil; at = tree[at].parent {
		if tree[at].own.lists[i].locked {
			way, lock = nil, at // Mọi thứ dưới nhóm khoá cao nhất bị bỏ.
		}
		way = append(way, stop{at, tree[at].own.lists[i]})
	}
	sent = map[string]string{}
	for _, s := range way {
		for _, entry := range s.own.entries {
			sent[entry.Kind+strings.ToLower(entry.Value)] = entry.Value + "@" + s.id.String()
		}
	}
	return sent, lock
}

// Cây ngẫu nhiên qua nhiều lần lưu, khoá, dời, thêm nhóm: danh sách có hiệu lực, chuỗi băm, nhóm vượt trần và nhóm mất
// giá trị đều khớp một phép tính lại độc lập.
func TestRandomListsAgreeWithNaiveMerge(t *testing.T) {
	t.Parallel()                       // Hàm thuần và chạy lâu, như hai bài có dòng này.
	rnd := rand.New(rand.NewPCG(9, 4)) // #nosec G404 -- Hạt giống cố định để ca hỏng lặp lại được.
	tree, ids := groupTree{rootGroupID: {id: rootGroupID}}, []uuid.UUID{rootGroupID}
	contents := map[string]string{} // Chuỗi băm theo tập mục: cùng tập thì cùng băm, khác tập thì khác băm.
	random := func(i int) listSetting {
		out := listSetting{locked: rnd.IntN(5) == 0}
		seen := map[string]bool{}
		for range rnd.IntN(4) {
			value := fmt.Sprintf(`C:\%c%d`, "aAbB"[rnd.IntN(4)], rnd.IntN(4)) // Ít giá trị để trùng nhau nhiều, kể cả chỉ khác hoa thường.
			entry := policyEntry{Kind: []string{"file", "folder"}[rnd.IntN(2-i)], Value: value, Note: "x"}
			if !seen[entry.key()] {
				seen[entry.key()] = true
				out.entries = append(out.entries, entry)
			}
		}
		return out
	}
	losses := 0
	for range 800 {
		asLoaded(tree)
		before := map[uuid.UUID]groupSetting{}
		lockedBefore := func(id uuid.UUID, i int) bool {
			_, lock := naiveLists(tree, id, i)
			return lock != uuid.Nil && lock != id
		}
		wasLocked := map[string]bool{}
		for _, id := range ids {
			before[id] = tree[id].own
			for i := range listSections {
				wasLocked[fmt.Sprint(id, i)] = lockedBefore(id, i)
			}
		}
		at := ids[rnd.IntN(len(ids))]
		switch rnd.IntN(3) {
		case 0:
			if tree.depth(at) < contract.MaxGroupDepth && len(ids) < 40 {
				id := uuid.New()
				tree[id] = &groupNode{id: id, parent: at}
				ids = append(ids, id)
			}
		case 1:
			if i := rnd.IntN(listCount); !wasLocked[fmt.Sprint(at, i)] {
				tree[at].own.lists[i] = random(i)
				before[at] = tree[at].own
			}
		case 2:
			if to := ids[rnd.IntN(len(ids))]; at != rootGroupID && !tree.contains(at, to) && tree.depth(to)+tree.height(at) <= contract.MaxGroupDepth {
				tree[at].parent = to
			}
		}
		plan, err := tree.plan()
		require.NoError(t, err)
		require.Empty(t, plan.over)
		lost := map[uuid.UUID]groupSetting{}
		for _, loss := range plan.losses {
			lost[loss.group] = loss.lost
			losses++
		}
		for _, id := range ids {
			merged := plan.lists.at(id)
			for i := range listSections {
				want, lock := naiveLists(tree, id, i)
				require.Equal(t, lock, merged[i].locked)
				got := map[string]string{}
				for _, entry := range merged[i].list.entries() {
					got[entry.Kind+strings.ToLower(entry.Value)] = entry.Value + "@" + entry.source.String()
				}
				require.Equal(t, want, got)
				require.Equal(t, len(want), merged[i].list.count)

				var names []string
				for key, value := range want {
					names = append(names, strings.TrimSuffix(key, strings.ToLower(value[:strings.Index(value, "@")]))+value[:strings.Index(value, "@")])
				}
				slices.Sort(names)
				set := fmt.Sprint(i, names)
				if len(names) == 0 {
					set = "trống" // Hai danh sách trống có chung nội dung rỗng.
				}
				digest, _, err := merged[i].list.fingerprint()
				require.NoError(t, err)
				if known, ok := contents[set]; ok {
					require.Equal(t, known, string(digest), set)
				}
				contents[set] = string(digest)

				// Mất đúng khi có phần riêng, nay nằm dưới khoá, mà trước đó thì không.
				under := lock != uuid.Nil && lock != id
				if gone := under && !wasLocked[fmt.Sprint(id, i)] && before[id].lists[i].isSet(); gone {
					require.Equal(t, before[id].lists[i], lost[id].lists[i])
					require.False(t, tree[id].own.lists[i].isSet())
				} else {
					require.False(t, lost[id].lists[i].isSet())
					require.Equal(t, before[id].lists[i], tree[id].own.lists[i])
				}
			}
		}
	}
	require.Greater(t, losses, 20, "bài thử phải chạm tới ca mất danh sách")
	distinct := map[string]bool{}
	for _, digest := range contents {
		distinct[digest] = true
	}
	// Chặn {tệp X} và loại trừ {thư mục X} cùng một trường Protobuf nên có thể trùng băm; đó là chủ ý của bảng nội dung.
	require.Greater(t, len(distinct), 100)
}
