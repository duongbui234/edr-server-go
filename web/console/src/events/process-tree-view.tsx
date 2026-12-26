import { useQuery } from "@tanstack/react-query";
import { Ban } from "lucide-react";
import { useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { machineTime } from "../machines/contracts";
import { eventDetailPath, eventErrorMessage, eventIDSchema } from "./contracts";
import { buildProcessTree, nodeTitle, processTreeSchema, treeKey, type ProcessNode, notSearched } from "./process-tree";

type Tree = ReturnType<typeof processTreeSchema.parse>;

// Cây có vai trò tree theo WAI-ARIA: một nút nhận focus, phím mũi tên đi giữa các nút, Enter mở sự kiện khởi
// chạy. filters là bộ lọc của danh sách, giữ trên địa chỉ khi mở sự kiện.
function ProcessTreeList({ data, filters }: { data: Tree; filters: URLSearchParams }) {
  const navigate = useNavigate();
  const tree = useMemo(() => buildProcessTree(data.nodes), [data]);
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set());
  const [active, setActive] = useState(data.focus_node_id);
  const items = useRef(new Map<string, HTMLLIElement>());
  const detailOf = (node: ProcessNode) =>
    node.event_id && node.event_time ? eventDetailPath(node.event_id, node.event_time, filters) : null;

  function onKeyDown(event: KeyboardEvent) {
    // Phím gõ trên liên kết bên trong nút thì để liên kết xử lý.
    if (event.altKey || event.ctrlKey || event.metaKey || (event.target as HTMLElement).getAttribute("role") !== "treeitem") return;
    if (event.key === "Enter") {
      const node = tree.byID.get(active);
      const path = node && detailOf(node);
      if (path) void navigate(path);
      return;
    }
    const next = treeKey(tree, event.key, active, collapsed);
    if (!next) return;
    event.preventDefault(); // Mũi tên đi trong cây, không cuộn trang.
    setCollapsed(next.collapsed);
    setActive(next.focus);
    items.current.get(next.focus)?.focus();
  }

  function item(id: string, level: number, position: number, size: number): ReactNode {
    const node = tree.byID.get(id)!;
    const children = tree.children.get(id) ?? [];
    const open = children.length > 0 && !collapsed.has(id);
    const path = detailOf(node);
    return <li key={id} role="treeitem" aria-level={level} aria-posinset={position} aria-setsize={size}
      aria-expanded={children.length > 0 ? open : undefined} aria-current={id === data.focus_node_id ? "true" : undefined}
      aria-labelledby={`tree-${id}-name`} aria-describedby={node.event_id ? `tree-${id}-info` : undefined}
      tabIndex={id === active ? 0 : -1} className="outline-none [&:focus-visible>div]:ring-2 [&:focus-visible>div]:ring-ring"
      ref={(element) => { if (element) items.current.set(id, element); else items.current.delete(id); }}
      onFocus={(event) => { if (event.target === event.currentTarget) setActive(id); }}>
      <div className={`rounded-md border p-2 ${id === data.focus_node_id ? "border-primary" : "border-border"}`}>
        {node.blocked && <Ban aria-hidden="true" className="mr-1.5 inline size-4 align-text-bottom text-destructive" />}
        <span id={`tree-${id}-name`} className="text-sm font-medium wrap-anywhere">{nodeTitle(node, data.focus_node_id, tree)}</span>
        {node.event_id && <div id={`tree-${id}-info`} className="text-xs text-muted-foreground wrap-anywhere">
          {node.started_at && <span>{node.blocked ? "Thử chạy" : "Chạy"} lúc {machineTime(node.started_at)}. </span>}
          {node.ended_at && <span>Kết thúc lúc {machineTime(node.ended_at)}. </span>}
          {node.user_name && <span>Tài khoản {node.user_name}. </span>}
          {node.cmd_line && <code className="block">{node.cmd_line}</code>}
        </div>}
        {path && <Link className="text-xs text-primary underline" to={path} tabIndex={id === active ? 0 : -1}>Mở sự kiện khởi chạy</Link>}
      </div>
      {open && <ul role="group" className="mt-2 space-y-2 border-l border-border pl-4">
        {children.map((child, index) => item(child, level + 1, index + 1, children.length))}
      </ul>}
    </li>;
  }

  return <ul role="tree" aria-label="Cây tiến trình" className="space-y-2 overflow-auto rounded-lg border border-border bg-card p-4"
    onKeyDown={onKeyDown}>
    {tree.roots.map((id, index) => item(id, 1, index + 1, tree.roots.length))}
  </ul>;
}

// Trang cây tiến trình của một sự kiện. time trên địa chỉ là giờ phát sinh của sự kiện đó, API cần để tìm đúng
// chỗ. Mỗi lượt đọc được ghi kiểm toán, nên trang không tự đọc lại.
export function ProcessTreeView({ eventID }: { eventID: string }) {
  const { request } = useAuth();
  const [params] = useSearchParams();
  const time = params.get("time") ?? "";
  const filters = new URLSearchParams(params);
  filters.delete("time");
  const valid = eventIDSchema.safeParse(eventID).success && time !== "";
  const tree = useQuery({
    queryKey: ["process-tree", eventID, time],
    enabled: valid,
    queryFn: async ({ signal }) => processTreeSchema.parse(await request<unknown>(
      `/events/${eventID}/process-tree?${new URLSearchParams({ event_time: time })}`, { signal })),
  });
  // Lý do thiếu chỉ nói khi có nút đã tìm mà không thấy sự kiện khởi chạy.
  const missing = tree.data?.nodes.some((node) => !node.event_id && !notSearched(node.node_id, tree.data.nodes));
  return <section aria-labelledby="page-heading" className="space-y-4">
    <Link className="text-sm text-primary underline" to={eventDetailPath(eventID, time, filters)}>Về chi tiết sự kiện</Link>
    <h1 id="page-heading" tabIndex={-1} className="page-title">Cây tiến trình</h1>
    {!valid ? <FormAlert>Địa chỉ thiếu mã hoặc giờ của sự kiện. Mở cây từ trang chi tiết sự kiện.</FormAlert>
      : tree.isPending ? <p role="status">Đang dựng cây tiến trình…</p>
        : tree.isError ? <div className="space-y-2">
          <FormAlert>{eventErrorMessage(tree.error)}</FormAlert>
          <Button variant="outline" onClick={() => void tree.refetch()}>Thử lại</Button>
        </div> : <>
          <p className="text-sm text-muted-foreground">Đi bằng phím mũi tên; Enter mở sự kiện khởi chạy.</p>
          <ProcessTreeList data={tree.data} filters={filters} />
          {tree.data.truncated && <p role="status">Còn tiến trình con chưa hiện.</p>}
          {!tree.data.complete && <p role="status">Hết giờ nên còn tầng chưa tìm. Đang hiện phần đã dựng được.</p>}
          {missing && <p className="text-sm">Thiếu sự kiện khởi chạy có thể vì tiến trình chạy trước khi cài Agent, sự kiện
            quá hạn lưu, hoặc Agent mất bản ghi.</p>}
        </>}
  </section>;
}
