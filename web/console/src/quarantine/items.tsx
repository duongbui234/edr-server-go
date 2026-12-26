import { useInfiniteQuery } from "@tanstack/react-query";
import { Undo2 } from "lucide-react";
import { useId, useRef } from "react";
import { Link } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { CommandStateBadge } from "../commands/state";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { machineTime, type MachineDetail } from "../machines/contracts";
import { useCanManageQuarantine } from "./access";
import { incompleteText, inventoryText, missingFields, quarantineSchema, restoreBlock, type QuarantineItem } from "./contracts";
import type { RestoreTarget } from "./restore-dialog";

// Mục "Tệp cách ly" của ngăn chi tiết Máy (LLD 9.4 mục 10): các tệp Agent hiện hành đang giữ, mới cách ly trước. Khoá truy
// vấn nằm dưới "machines" để dùng chung nhịp tải lại và nút Làm mới của trang Máy.
//
// - onRestore: mở hộp khôi phục. Hộp do trang giữ, vì mục này mất theo ngăn chi tiết khi danh sách Máy tải lại.
export function MachineQuarantine({ detail, onRestore }: { detail: MachineDetail; onRestore: (target: RestoreTarget) => void }) {
  const { request } = useAuth();
  const canRestore = useCanManageQuarantine();
  const region = useRef<HTMLDivElement>(null);
  const agentID = detail.agent_id ?? "";
  const list = useInfiniteQuery({
    queryKey: ["machines", "quarantine", agentID],
    enabled: agentID !== "",
    initialPageParam: null as string | null,
    queryFn: async ({ pageParam, signal }) => {
      const query = new URLSearchParams({ agent_id: agentID });
      if (pageParam) query.set("cursor", pageParam);
      return quarantineSchema.parse(await request<unknown>(`/quarantine?${query}`, { signal }));
    },
    getNextPageParam: (page) => page.next_cursor,
  });
  if (!agentID) return <p className="text-sm text-muted-foreground">Server không theo dõi khu cách ly của Máy này nữa.</p>;
  const pages = showsOldData(list.error) ? list.data?.pages : undefined;
  const items = pages?.flatMap((page) => page.items) ?? [];
  const first = pages?.[0];

  // Nút vừa bấm bị khoá rồi có thể biến mất, nên đưa tiêu điểm về cả danh sách.
  function read(more: () => Promise<unknown>) {
    region.current?.focus({ preventScroll: true });
    void more();
  }

  return <div ref={region} role="group" aria-label="Tệp cách ly" tabIndex={-1} className="space-y-2.5 text-sm outline-none">
    {list.isPending && <p role="status" className="text-muted-foreground">Đang tải tệp cách ly…</p>}
    {first && <p className="text-muted-foreground">{inventoryText(first.inventory_at, new Date())}</p>}
    {first?.incomplete && <p className="font-semibold">{incompleteText}</p>}
    {first && items.length === 0 && <p>Không có tệp nào đang bị cách ly.</p>}
    {items.length > 0 && <ul aria-label="Các tệp cách ly" className="space-y-2">
      {items.map((item) => <QuarantineRow key={item.item_id} item={item}
        block={restoreBlock(item, first!.can_restore, detail.certificate, Date.now())}
        onRestore={canRestore ? () => onRestore({
          agentID, hostname: detail.hostname, itemID: item.item_id, item, groupID: detail.group_id, alertID: null,
        }) : undefined} />)}
    </ul>}
    {list.isError && <>
      <FormAlert>Chưa đọc được tệp cách ly. {apiErrorMessage(list.error)}</FormAlert>
      <Button variant="outline" onClick={() => read(list.isFetchNextPageError ? list.fetchNextPage : list.refetch)}>Thử lại tệp cách ly</Button>
    </>}
    {pages && list.hasNextPage && !list.isError && <Button variant="outline" disabled={list.isFetchingNextPage} onClick={() => read(list.fetchNextPage)}>
      {list.isFetchingNextPage ? "Đang tải…" : "Tải thêm tệp cách ly"}</Button>}
  </div>;
}

// Một tệp đang bị giữ. Tên, chỗ cũ và lý do do Agent gửi, chỉ hiện như chữ thường.
//
// - block:     vì sao chưa khôi phục được; null là được.
// - onRestore: vắng với người chỉ được xem.
function QuarantineRow({ item, block, onRestore }: { item: QuarantineItem; block: string | null; onRestore?: () => void }) {
  const reasonID = useId();
  const missing = missingFields(item);
  return <li className="space-y-1.5 rounded border border-border px-2.5 py-2 wrap-anywhere">
    <p className="font-semibold">{item.file_name}</p>
    {item.path && <p><span className="text-muted-foreground">Chỗ cũ:</span> <code>{item.path}</code></p>}
    {item.detection_type && <p><span className="text-muted-foreground">Lý do:</span> {item.detection_type}</p>}
    <p><span className="text-muted-foreground">Cách ly lúc:</span> {machineTime(item.quarantined_at)}</p>
    {item.sha256 && <p><span className="text-muted-foreground">SHA-256:</span> <code>{item.sha256}</code></p>}
    {/* Agent bản cũ không gửi mấy trường này. Phải nói ra, nếu không người trực tưởng trang quên hiện. */}
    {missing.length > 0 && <p className="text-muted-foreground">Agent không gửi: {missing.join(", ")}.</p>}
    {item.command_id && item.command_state && <p className="flex flex-wrap items-center gap-2">
      <Link className="text-primary underline" to={`/commands/${item.command_id}`}>Lần khôi phục gần nhất<span className="sr-only"> của {item.file_name}</span></Link>
      <CommandStateBadge state={item.command_state} />
    </p>}
    {onRestore && <div>
      <Button variant="outline" disabled={block !== null} aria-describedby={block ? reasonID : undefined} onClick={onRestore}>
        <Undo2 aria-hidden="true" />Khôi phục<span className="sr-only"> {item.file_name}</span></Button>
      {/* Nút tắt không nhận tiêu điểm nên lời trong title không ai đọc được. */}
      {block && <p id={reasonID} className="mt-1.5 text-muted-foreground">{block}.</p>}
    </div>}
  </li>;
}
