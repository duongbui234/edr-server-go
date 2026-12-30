// Các phép tính thuần trên cây nhóm: thứ tự hiện, số Máy gồm nhóm con, câu mô tả lịch.
import type { GroupNode, GroupTree, PolicyCounts, Schedule, UpgradeCounts } from "./contracts";

// Một dòng của cây khi vẽ thành danh sách.
export type TreeRow = {
  node: GroupNode;
  depth: number; // 0 ở nhóm trên cùng, dùng để dựng danh sách lồng (nestRows) và thụt lề trong các ô chọn nhóm.
  machines: number; // Gồm cả nhóm con.
  policy: PolicyCounts; // Gồm cả nhóm con.
  upgrade: UpgradeCounts | null; // Gồm cả nhóm con; null khi cả nhánh không có Máy nào có đích.
};

// flattenTree xếp cây theo thứ tự hiện: cha rồi tới con, các nhóm cùng cha theo tên. Nhóm có parent_id không
// nằm trong danh sách thì hiện ở tầng trên cùng, để dữ liệu lạ không làm mất nhóm nào.
export function flattenTree(groups: readonly GroupNode[]): TreeRow[] {
  const known = new Set(groups.map((group) => group.group_id));
  const children = new Map<string | null, GroupNode[]>();
  for (const group of groups) {
    const parent = group.parent_id !== null && known.has(group.parent_id) ? group.parent_id : null;
    children.set(parent, [...(children.get(parent) ?? []), group]);
  }
  const rows: TreeRow[] = [];
  const visit = (node: GroupNode, depth: number): TreeRow => {
    const row: TreeRow = { node, depth, machines: node.machines, policy: { ...node.policy }, upgrade: node.upgrade && { ...node.upgrade } };
    rows.push(row);
    for (const child of sorted(children.get(node.group_id))) {
      const below = visit(child, depth + 1);
      row.machines += below.machines;
      for (const key of Object.keys(row.policy) as (keyof PolicyCounts)[]) row.policy[key] += below.policy[key];
      row.upgrade = addUpgrades(row.upgrade, below.upgrade);
    }
    return row;
  };
  for (const top of sorted(children.get(null))) visit(top, 0);
  return rows;
}

// Cộng số Máy theo trạng thái nâng cấp của hai nhóm. Bên nào không có Máy nào có đích (null) thì giữ bên kia.
function addUpgrades(a: UpgradeCounts | null, b: UpgradeCounts | null): UpgradeCounts | null {
  if (!a || !b) return a ?? (b && { ...b }); // Chép ra để lần cộng sau không sửa vào dòng của nhóm con.
  const sum = { ...a };
  for (const key of Object.keys(sum) as (keyof UpgradeCounts)[]) sum[key] += b[key];
  return sum;
}

function sorted(groups: GroupNode[] = []): GroupNode[] {
  return [...groups].sort((a, b) => a.name.localeCompare(b.name, "vi") || a.group_id.localeCompare(b.group_id));
}

// Một nhánh của cây khi vẽ thành danh sách lồng.
export type TreeBranch = { row: TreeRow; children: TreeBranch[] };

// nestRows xếp kết quả của flattenTree thành danh sách lồng, giữ nguyên thứ tự.
export function nestRows(rows: readonly TreeRow[]): TreeBranch[] {
  const tops: TreeBranch[] = [];
  const path: TreeBranch[] = []; // Nhánh đang mở ở từng tầng.
  for (const row of rows) {
    const branch: TreeBranch = { row, children: [] };
    path.length = row.depth;
    (path.at(-1)?.children ?? tops).push(branch);
    path.push(branch);
  }
  return tops;
}

// ancestors trả các nhóm phía trên groupID mà người xem thấy được, gần nhất trước.
export function ancestors(rows: readonly TreeRow[], groupID: string): GroupNode[] {
  const found: GroupNode[] = [];
  let index = rows.findIndex(({ node }) => node.group_id === groupID);
  // Đi ngược lên: dòng nông hơn đầu tiên luôn là nhóm cha.
  for (let depth = rows[index]?.depth ?? 0; index-- > 0 && depth > 0;) {
    if (rows[index]!.depth < depth) {
      found.push(rows[index]!.node);
      depth = rows[index]!.depth;
    }
  }
  return found;
}

// moveTargets trả các nhóm có thể làm nhóm cha mới của groupID, theo thứ tự hiện: mọi nhóm trừ chính nhánh đang dời.
// current đánh dấu nhóm cha hiện tại. Trần 5 tầng để server xét, vì cây có thể vừa đổi.
export function moveTargets(rows: readonly TreeRow[], groupID: string): { row: TreeRow; current: boolean }[] {
  const start = rows.findIndex(({ node }) => node.group_id === groupID);
  if (start < 0) return [];
  const { depth, node } = rows[start]!;
  let end = start + 1;
  while (end < rows.length && rows[end]!.depth > depth) end++;
  return [...rows.slice(0, start), ...rows.slice(end)].map((row) => ({ row, current: row.node.group_id === node.parent_id }));
}

// groupNames trả tên theo ID cho những trang chỉ có ID nhóm. Nhóm đã xoá có đuôi "(đã xoá)", vì tên của nó
// có thể đã được dùng lại cho nhóm khác (Đ15).
export function groupNames(tree: GroupTree | undefined): ReadonlyMap<string, string> {
  return new Map([
    ...(tree?.deleted ?? []).map((group) => [group.group_id, `${group.name} (đã xoá)`] as const),
    ...(tree?.groups ?? []).map((group) => [group.group_id, group.name] as const),
  ]);
}

const dayNames = ["thứ Hai", "thứ Ba", "thứ Tư", "thứ Năm", "thứ Sáu", "thứ Bảy", "Chủ nhật"];

// scheduleText mô tả một lịch bằng chữ, ví dụ "Quét nhanh, thứ Hai–thứ Sáu, 12:30". null là chưa nhóm nào đặt.
// Từ ba ngày liền nhau thì gộp bằng gạch nối.
export function scheduleText(schedule: Schedule | null): string {
  if (schedule === null) return "Chưa đặt lịch";
  if (schedule.mode === "off") return "Không quét theo lịch";
  const days = [...schedule.days].sort((a, b) => a - b);
  const parts: string[] = [];
  for (let start = 0; start < days.length;) {
    let end = start;
    while (end + 1 < days.length && days[end + 1] === days[end]! + 1) end++;
    if (end - start >= 2) parts.push(`${dayNames[days[start]! - 1]}–${dayNames[days[end]! - 1]}`);
    else for (let i = start; i <= end; i++) parts.push(dayNames[days[i]! - 1]!);
    start = end + 1;
  }
  const when = days.length === 7 ? "hằng ngày" : parts.join(", ");
  return `${schedule.mode === "quick" ? "Quét nhanh" : "Quét toàn bộ"}, ${when}, ${schedule.time}`;
}
