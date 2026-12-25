// Các phép tính thuần trên cây nhóm: thứ tự hiện, số Máy gồm nhóm con, câu mô tả lịch.
import type { GroupNode, GroupTree, PolicyCounts, Schedule } from "./contracts";

// Một dòng của cây khi vẽ thành danh sách.
export type TreeRow = {
  node: GroupNode;
  depth: number; // 0 ở nhóm trên cùng, dùng để thụt lề và aria-level.
  machines: number; // Gồm cả nhóm con.
  policy: PolicyCounts; // Gồm cả nhóm con.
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
    const row: TreeRow = { node, depth, machines: node.machines, policy: { ...node.policy } };
    rows.push(row);
    for (const child of sorted(children.get(node.group_id))) {
      const below = visit(child, depth + 1);
      row.machines += below.machines;
      for (const key of Object.keys(row.policy) as (keyof PolicyCounts)[]) row.policy[key] += below.policy[key];
    }
    return row;
  };
  for (const top of sorted(children.get(null))) visit(top, 0);
  return rows;
}

function sorted(groups: GroupNode[] = []): GroupNode[] {
  return [...groups].sort((a, b) => a.name.localeCompare(b.name, "vi") || a.group_id.localeCompare(b.group_id));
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
