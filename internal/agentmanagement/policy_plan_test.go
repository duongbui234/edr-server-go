package agentmanagement

import (
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Ba lịch dùng trong các ca; khác nhau ở cả ba trường để nhầm nguồn là thấy ngay.
var (
	weekday = scanSetting{mode: contract.ScanModeQuick, days: []int16{1, 2, 3, 4, 5}, minute: 750}
	sunday  = scanSetting{mode: contract.ScanModeFull, days: []int16{7}, minute: 120}
	off     = scanSetting{mode: contract.ScanModeOff}
)

// locked trả s kèm khoá.
func locked(s scanSetting) scanSetting { s.locked = true; return s }

// scanLevels là các tầng chỉ đặt lịch quét, cho chainTree.
func scanLevels(settings ...scanSetting) []groupSetting {
	out := make([]groupSetting, len(settings))
	for i, setting := range settings {
		out[i].scan = setting
	}
	return out
}

// chainTree dựng một nhánh thẳng từ nhóm gốc xuống, mỗi phần tử của settings là một tầng. Trả ID theo tầng. Không nhóm
// nào có trạng thái trước đó, như thể cả cây vừa được tạo; gọi asLoaded khi bài cần có.
func chainTree(settings ...groupSetting) (groupTree, []uuid.UUID) {
	tree, ids := groupTree{}, []uuid.UUID{}
	parent := uuid.Nil
	for i, setting := range settings {
		id := rootGroupID
		if i > 0 {
			id = uuid.New()
		}
		tree[id] = &groupNode{id: id, parent: parent, name: fmt.Sprint("tầng ", i+1), own: setting}
		ids, parent = append(ids, id), id
	}
	return tree, ids
}

// Policy đích trên cây 5 tầng (ticket 15): kế thừa, thay trọn, "không quét", khoá ở từng tầng và khoá khi
// chưa đặt giá trị (Đ16). want, source, lock là tầng tính từ 1; 0 là không có.
func TestEffectivePolicyOnFiveLevels(t *testing.T) {
	var unset scanSetting
	for _, tc := range []struct {
		name         string
		levels       []scanSetting
		want         scanSetting
		source, lock int
	}{
		{"không nhóm nào đặt", []scanSetting{unset, unset, unset, unset, unset}, unset, 0, 0},
		{"kế thừa từ nhóm gốc", []scanSetting{sunday, unset, unset, unset, unset}, sunday, 1, 0},
		{"nhóm gần nhất thắng", []scanSetting{sunday, unset, weekday, unset, unset}, weekday, 3, 0},
		{"tự đặt ở tầng cuối", []scanSetting{sunday, unset, unset, unset, weekday}, weekday, 5, 0},
		{"không quét thay lịch của cha", []scanSetting{sunday, off, unset, unset, unset}, off, 2, 0},
		{"đặt lại dưới không quét", []scanSetting{sunday, off, unset, weekday, unset}, weekday, 4, 0},
		{"khoá ở nhóm gốc", []scanSetting{locked(sunday), weekday, off, weekday, weekday}, sunday, 1, 1},
		{"khoá ở giữa", []scanSetting{sunday, unset, locked(weekday), off, sunday}, weekday, 3, 3},
		{"khoá giá trị kế thừa", []scanSetting{sunday, locked(unset), weekday, unset, unset}, sunday, 1, 2},
		{"khoá khi chưa có gì", []scanSetting{locked(unset), weekday, unset, unset, unset}, unset, 0, 1},
		{"khoá của chính nhóm", []scanSetting{unset, unset, unset, unset, locked(weekday)}, weekday, 5, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, ids := chainTree(scanLevels(tc.levels...)...)
			got, err := tree.effective(ids[4])
			require.NoError(t, err)
			content, err := tc.want.content()
			require.NoError(t, err)
			require.Equal(t, content, got.content)
			at := func(level int) uuid.UUID {
				if level == 0 {
					return uuid.Nil
				}
				return ids[level-1]
			}
			require.Equal(t, at(tc.source), got.source, "nhóm nguồn")
			require.Equal(t, at(tc.lock), got.locked, "nhóm khoá")
		})
	}
}

// "Không quét" và chưa đặt gì ra cùng nội dung, nên đổi qua lại không bắt Agent nào nhận lại.
func TestScanOffAndUnsetShareContent(t *testing.T) {
	unset, err := scanSetting{}.content()
	require.NoError(t, err)
	none, err := off.content()
	require.NoError(t, err)
	require.Equal(t, sha256.Sum256(unset), sha256.Sum256(none))
	require.NotNil(t, none, "cột content không nhận NULL")
}

// Khoá ở trên làm mọi nhóm bên dưới đang có giá trị hoặc khoá riêng bị mất, kể cả nhóm nằm dưới một nhóm
// cũng vừa mất; nguyên nhân là nhóm khoá trên cùng.
func TestPlanListsEveryGroupBelowTheLock(t *testing.T) {
	tree, ids := chainTree(scanLevels(locked(sunday), locked(weekday), scanSetting{}, off, weekday)...)
	plan, err := tree.plan()
	require.NoError(t, err)
	lost := map[uuid.UUID]groupSetting{}
	for _, loss := range plan.losses {
		require.Equal(t, ids[0], loss.cause)
		lost[loss.group] = loss.lost
	}
	require.Equal(t, map[uuid.UUID]groupSetting{ids[1]: {scan: locked(weekday)}, ids[3]: {scan: off}, ids[4]: {scan: weekday}}, lost)
	require.NotEmpty(t, plan.digest)
	for _, id := range ids {
		require.Equal(t, plan.targets[ids[0]], plan.targets[id])
	}

	again, err := tree.plan() // Cây đã được sửa: không còn gì để mất.
	require.NoError(t, err)
	require.Empty(t, again.losses)
	require.Empty(t, again.digest)
}

// Dấu vân tay đổi khi một nhóm sẽ mất đổi lịch sau lúc xem trước, dù danh sách nhóm vẫn vậy.
func TestLossesDigestCoversTheLostValues(t *testing.T) {
	digest := func(second scanSetting) string {
		tree := groupTree{rootGroupID: {id: rootGroupID, own: groupSetting{scan: locked(sunday)}}}
		child := uuid.MustParse("6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11")
		tree[child] = &groupNode{id: child, parent: rootGroupID, own: groupSetting{scan: second}}
		plan, err := tree.plan()
		require.NoError(t, err)
		return plan.digest
	}
	require.Equal(t, digest(weekday), digest(weekday))
	require.NotEqual(t, digest(weekday), digest(off))
}

// Cây ngẫu nhiên qua nhiều lần khoá, đặt và dời: dưới nhóm khoá không còn giá trị riêng, và tính lại từ đầu
// ra đúng kết quả của lần tính trước.
func TestPlanKeepsLockedBranchesClean(t *testing.T) {
	t.Parallel()
	rnd := rand.New(rand.NewPCG(9, 3)) // #nosec G404 -- Hạt giống cố định để ca hỏng lặp lại được.
	tree := groupTree{rootGroupID: {id: rootGroupID}}
	ids := []uuid.UUID{rootGroupID}
	for range 2000 {
		at := ids[rnd.IntN(len(ids))]
		switch rnd.IntN(3) {
		case 0:
			if tree.depth(at) < contract.MaxGroupDepth && len(ids) < 60 {
				id := uuid.New()
				tree[id] = &groupNode{id: id, parent: at}
				ids = append(ids, id)
			}
		case 1:
			if tree.lockedAbove(at, contract.PolicySectionScanSchedule) == nil {
				setting := []scanSetting{{}, off, weekday, sunday}[rnd.IntN(4)]
				setting.locked = rnd.IntN(4) == 0
				tree[at].own.scan = setting
			}
		case 2:
			if to := ids[rnd.IntN(len(ids))]; at != rootGroupID && !tree.contains(at, to) {
				old := tree[at].parent
				tree[at].parent = to
				for id := range tree {
					if tree.depth(id) > contract.MaxGroupDepth {
						tree[at].parent = old
						break
					}
				}
			}
		}
		plan, err := tree.plan()
		require.NoError(t, err)
		for _, id := range ids {
			require.LessOrEqual(t, tree.depth(id), contract.MaxGroupDepth)
			if tree.lockedAbove(id, contract.PolicySectionScanSchedule) != nil {
				require.False(t, tree[id].own.isSet())
			}
		}
		again, err := tree.plan()
		require.NoError(t, err)
		require.Equal(t, plan.targets, again.targets)
	}
}

// Người được cấp A và C trong nhánh A/B/C thì C nằm dưới A; nhóm trên cùng của phạm vi không có nhóm cha.
func TestVisibleParentSkipsHiddenGroups(t *testing.T) {
	tree, ids := chainTree(make([]groupSetting, 4)...)
	scope := adminScope{groups: []string{ids[1].String(), ids[3].String()}}
	require.Equal(t, ids[1], tree.visibleParent(scope, ids[3]))
	require.Equal(t, uuid.Nil, tree.visibleParent(scope, ids[1]))
	require.Equal(t, ids[2], tree.visibleParent(adminScope{all: true}, ids[3]))
	require.Equal(t, uuid.Nil, tree.visibleParent(adminScope{all: true}, ids[0]))
	require.Equal(t, uuid.Nil, tree.visibleParent(scope, uuid.New()), "nhóm không còn trong cây")
}
