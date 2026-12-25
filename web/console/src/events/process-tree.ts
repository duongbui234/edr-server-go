import { z } from "zod";

// Cây tiến trình quanh một sự kiện (LLD 9.9 mục 9), phản hồi của
// GET /api/v1/events/{event_id}/process-tree.
const utc = z.iso.datetime();
const nodeSchema = z.object({
  node_id: z.string().min(1), // Chỉ có nghĩa trong phản hồi này.
  parent_node_id: z.string(), // Rỗng ở nút trên cùng.
  parent_link: z.enum(["none", "exact", "inferred", "missing", "not_searched"]), // Cách nối với nút cha.
  pid: z.number().int().positive(),
  started_at: utc.nullable(), // null khi không có sự kiện khởi chạy.
  ended_at: utc.nullable(), // null khi chưa thấy kết thúc.
  name: z.string(),
  path: z.string(),
  cmd_line: z.string(),
  user_name: z.string(),
  event_id: z.string(), // Sự kiện khởi chạy; rỗng khi chỉ biết PID.
  event_time: utc.nullable(),
  blocked: z.boolean(), // Chặn ứng dụng không cho chạy (LLD 9.4 mục 8.2); nút này không bao giờ có con.
});
export const processTreeSchema = z.object({
  focus_node_id: z.string().min(1), // Nút của sự kiện đang xem.
  truncated: z.boolean(), // Còn tiến trình con chưa hiện.
  complete: z.boolean(), // false: hết giờ, còn tầng chưa tìm.
  nodes: z.array(nodeSchema).min(1), // Cha trước con.
});
export type ProcessNode = z.infer<typeof nodeSchema>;

// Cây đã nối: nút theo ID, con của mỗi nút theo thứ tự API trả.
export type BuiltTree = { roots: string[]; byID: ReadonlyMap<string, ProcessNode>; children: ReadonlyMap<string, string[]> };

export function buildProcessTree(nodes: ProcessNode[]): BuiltTree {
  const byID = new Map(nodes.map((node) => [node.node_id, node]));
  const roots: string[] = [];
  const children = new Map<string, string[]>();
  for (const node of nodes) {
    if (!byID.has(node.parent_node_id)) roots.push(node.node_id);
    else children.set(node.parent_node_id, [...(children.get(node.parent_node_id) ?? []), node.node_id]);
  }
  return { roots, byID, children };
}

// Tiến trình mà sự kiện gắn với, cùng quy tắc với server: class 1007 là process, loại khác là tiến trình đã
// gây ra sự kiện. null thì sự kiện không có cây, trang không hiện nút.
export function eventPID(classUID: number, ocsf: Record<string, unknown>): number | null {
  const parsed = z.object({
    process: z.object({ pid: z.number().int() }).partial().optional(),
    actor: z.object({ process: z.object({ pid: z.number().int() }).partial().optional() }).optional(),
  }).safeParse(ocsf);
  if (!parsed.success) return null;
  const pid = classUID === 1007 ? parsed.data.process?.pid : parsed.data.actor?.process?.pid;
  return pid !== undefined && pid > 0 ? pid : null;
}

// Nút chỉ biết PID nằm trên một liên kết "chưa tìm": server dừng trước khi tìm nó, chứ không phải tìm mà không
// thấy.
export function notSearched(nodeID: string, nodes: Iterable<ProcessNode>): boolean {
  return Array.from(nodes).some((node) => node.parent_node_id === nodeID && node.parent_link === "not_searched");
}

// Dòng chữ gọi tên một nút. Loại liên kết và nút đang xem đều ghi bằng chữ, không chỉ bằng màu.
export function nodeTitle(node: ProcessNode, focusID: string, tree: BuiltTree): string {
  let title: string;
  if (node.event_id) {
    title = `${node.name || "Không rõ tên"} · PID ${node.pid}${node.parent_link === "inferred" ? " (suy đoán theo PID)" : ""}`
      + (node.blocked ? ", đã bị chặn, không chạy" : "");
  } else {
    // Nút chỉ biết PID: con ghi rõ là chưa tìm, hay đã tìm mà không có.
    title = notSearched(node.node_id, tree.byID.values()) ? `Chưa tìm tiến trình cha PID ${node.pid}` : `Không có sự kiện khởi chạy của PID ${node.pid}`;
  }
  return node.node_id === focusID ? `${title}, đang xem` : title;
}

// Các nút đang hiện, theo thứ tự trên màn hình.
export function visibleNodes(tree: BuiltTree, collapsed: ReadonlySet<string>): string[] {
  const order: string[] = [];
  const walk = (id: string) => {
    order.push(id);
    if (!collapsed.has(id)) (tree.children.get(id) ?? []).forEach(walk);
  };
  tree.roots.forEach(walk);
  return order;
}

// Phím của cây theo mẫu WAI-ARIA: lên, xuống, Home, End đi giữa các nút đang hiện; trái thu nhánh hay lên
// cha; phải mở nhánh hay xuống con đầu. Trả null khi phím không thuộc cây, để trình duyệt xử lý như thường.
export function treeKey(tree: BuiltTree, key: string, current: string, collapsed: ReadonlySet<string>):
  { focus: string; collapsed: ReadonlySet<string> } | null {
  const order = visibleNodes(tree, collapsed);
  const at = order.indexOf(current);
  const open = (tree.children.get(current)?.length ?? 0) > 0 && !collapsed.has(current);
  const moved = (focus: string | undefined) => ({ focus: focus ?? current, collapsed });
  switch (key) {
    case "ArrowDown": return moved(order[at + 1]);
    case "ArrowUp": return moved(order[at - 1]);
    case "Home": return moved(order[0]);
    case "End": return moved(order.at(-1));
    case "ArrowLeft": {
      if (open) return { focus: current, collapsed: new Set([...collapsed, current]) };
      const parent = tree.byID.get(current)?.parent_node_id;
      return moved(parent && tree.byID.has(parent) ? parent : undefined);
    }
    case "ArrowRight": {
      if (collapsed.has(current)) return { focus: current, collapsed: new Set([...collapsed].filter((id) => id !== current)) };
      return moved(tree.children.get(current)?.[0]);
    }
    default: return null;
  }
}
