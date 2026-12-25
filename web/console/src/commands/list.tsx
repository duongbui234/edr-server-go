import { useQuery } from "@tanstack/react-query";
import { RefreshCw, SquareTerminal } from "lucide-react";
import { useEffect, useLayoutEffect, useRef } from "react";
import { Link, useSearchParams } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { machineHostname, machineTime } from "../machines/contracts";
import { useGroupNames } from "../machines/groups";
import { useMachineName } from "../machines/picker";
import {
  commandListErrorMessage, commandListSchema, commandOutcome, countStates, isOpen, pollInterval, scanModeLabels, type CommandPage,
} from "./contracts";
import { commandFilterSummary, commandListPath } from "./filter-params";
import { CommandFilters } from "./filters";
import { CommandStateBadge } from "./state";

const columns = ["Lệnh", "Máy", "Trạng thái", "Kết quả", "Người tạo", "Tạo lúc", "Hạn"];
const number = new Intl.NumberFormat("vi-VN");

// Danh sách lệnh theo bộ lọc, mới tạo trước (LLD 9.3 mục 9). Bộ lọc và mốc trang nằm trên URL: tải lại, gửi cho người
// khác hay bấm quay lại đều ra đúng trang đang xem.
export function CommandList() {
  const { request } = useAuth();
  const [params, setParams] = useSearchParams();
  const groups = useGroupNames();
  const cursor = params.get("cursor");
  const filters = new URLSearchParams(params); // Bộ lọc không kèm mốc trang.
  filters.delete("cursor");
  const view = params.toString(); // Đổi bộ lọc hoặc trang thì chuỗi này đổi.
  const region = useRef<HTMLDivElement>(null);
  const focusInside = useRef(false); // Tiêu điểm đang ở trong bảng.
  const shownView = useRef(view);
  const openedAt = useRef(Date.now()); // Mốc của nhịp tự làm mới; tính lại khi đổi bộ lọc hoặc trang.
  const machineName = useMachineName(filters.get("machine_id") ?? "");
  // Chỉ tự hỏi lại khi trang đang hiện lệnh chưa kết thúc. Bị từ chối (4xx) thì ngừng: hỏi nhóm ngoài phạm vi, server
  // ghi kiểm toán mỗi lần.
  const live = ({ state: { data, error } }: { state: { data?: CommandPage; error: unknown } }) =>
    Boolean(data?.items.some(isOpen)) && showsOldData(error);
  const list = useQuery({
    queryKey: ["commands", view],
    queryFn: async ({ signal }) => commandListSchema.parse(await request<unknown>(commandListPath(params), { signal })),
    refetchInterval: (query) => live(query) ? pollInterval(openedAt.current, Date.now()) : false,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: live,
  });
  const page = showsOldData(list.error) ? list.data : undefined;

  // Nút hoặc liên kết vừa bấm có thể biến mất, và người dùng bàn phím cần biết kết quả đã đổi, nên đưa tiêu điểm về đầu
  // danh sách mới.
  useEffect(() => {
    if (shownView.current === view) return;
    shownView.current = view;
    openedAt.current = Date.now();
    region.current?.scrollTo(0, 0);
    region.current?.focus();
  }, [view]);

  // Lượt tự làm mới có thể gỡ dòng đang có tiêu điểm, ví dụ lệnh vừa rời trạng thái đang lọc.
  useLayoutEffect(() => {
    if (focusInside.current && document.activeElement === document.body) region.current?.focus({ preventScroll: true });
  }, [page]);

  // Áp dụng đúng bộ lọc đang xem là muốn đọc lại.
  function apply(next: URLSearchParams) {
    if (next.toString() === view) void list.refetch();
    else setParams(next);
  }

  function retry() {
    region.current?.focus({ preventScroll: true }); // Nút Thử lại biến mất khi đọc được.
    void list.refetch();
  }

  const updated = list.dataUpdatedAt ? new Date(list.dataUpdatedAt).toISOString() : null;
  const summary = commandFilterSummary(filters, groups, machineName);
  const withoutBatch = new URLSearchParams(filters);
  withoutBatch.delete("batch_id");
  return <section aria-labelledby="page-heading" className="space-y-4">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Lệnh</h1>
      <div className="flex flex-wrap items-center gap-3">
        <p className="text-sm text-muted-foreground">Danh sách cập nhật lúc {updated ? <time dateTime={updated}>{machineTime(updated)}</time> : "—"}</p>
        <Button variant="outline" onClick={() => void list.refetch()}><RefreshCw aria-hidden="true" />Làm mới</Button>
      </div>
    </div>
    <CommandFilters params={filters} groups={groups} onApply={apply} />
    <div className="flex flex-wrap items-center justify-between gap-3 text-sm">
      <p className="wrap-anywhere">{summary.length > 0 ? `Đang lọc: ${summary.join(" · ")}` : "Mọi lệnh"}
        <span className="text-muted-foreground">, mới tạo trước</span></p>
      {filters.has("batch_id") && <Link className="text-primary underline" to={{ pathname: "/commands", search: withoutBatch.toString() }}>Bỏ lọc theo đợt</Link>}
    </div>
    {/* Một đợt nằm trọn trong trang, nên các số này là của cả đợt (hoặc của phần còn lại sau khi lọc thêm). */}
    {filters.has("batch_id") && page && page.items.length > 0 && <ul aria-label="Số lệnh theo trạng thái" className="flex flex-wrap gap-x-4 gap-y-2 text-sm">
      {countStates(page.items).map(([state, count]) => <li key={state} className="inline-flex items-center gap-1.5">
        <CommandStateBadge state={state} /> <span className="font-semibold">{number.format(count)}</span>
      </li>)}
    </ul>}
    {list.isError && page && <div className="space-y-2">
      <FormAlert>{commandListErrorMessage(list.error)} Danh sách bên dưới là lần đọc trước.</FormAlert>
      <Button variant="outline" onClick={retry}>Thử lại</Button>
    </div>}
    <div ref={region} role="region" aria-label="Danh sách lệnh" tabIndex={0}
      onFocus={() => { focusInside.current = true; }}
      onBlur={(event) => {
        // Không có đích mới là trình duyệt tự bỏ tiêu điểm khi dòng bị gỡ; giữ lại để trả lại.
        if (event.relatedTarget && !event.currentTarget.contains(event.relatedTarget)) focusInside.current = false;
      }}
      className="max-h-[min(70dvh,48rem)] overflow-auto rounded-lg border border-border bg-card">
      {page && page.items.length > 0 ? <table className="w-full min-w-[60rem] text-left text-sm">
        <caption className="sr-only">Danh sách lệnh, mới tạo trước</caption>
        <thead className="sticky top-0 z-1 bg-muted text-muted-foreground"><tr>
          {columns.map((column) => <th key={column} scope="col" className="px-3 py-3 text-xs font-semibold">{column}</th>)}
        </tr></thead>
        <tbody>
          {page.items.map((command) => {
            const hostname = machineHostname(command.hostname ?? "");
            return <tr key={command.command_id} className="border-t border-border align-top hover:bg-muted">
              <td className="px-3 py-2.5 whitespace-nowrap">
                <Link className="font-semibold text-primary underline" to={{ pathname: `/commands/${command.command_id}`, search: view }}>
                  {/* Nhiều lệnh cùng kiểu quét; tên Máy và giờ giúp trình đọc màn hình phân biệt các liên kết. */}
                  {scanModeLabels[command.scan_mode]}<span className="sr-only"> · {hostname} · {machineTime(command.created_at)}</span>
                </Link>
              </td>
              <td className="px-3 py-2.5 wrap-anywhere">{hostname}
                <span className="block text-xs text-muted-foreground">{groups.get(command.group_id) ?? command.group_id}</span></td>
              <td className="px-3 py-2.5"><CommandStateBadge state={command.state} /></td>
              <td className="px-3 py-2.5 wrap-anywhere">{commandOutcome(command) || "—"}</td>
              <td className="px-3 py-2.5 wrap-anywhere">{command.created_by_name}</td>
              <td className="px-3 py-2.5 whitespace-nowrap">{machineTime(command.created_at)}</td>
              <td className="px-3 py-2.5 whitespace-nowrap">{machineTime(command.expires_at)}</td>
            </tr>;
          })}
        </tbody>
      </table> : <div className="flex min-h-44 flex-col items-center justify-center gap-3 px-4 py-6 text-center">
        {page ? <>
          <SquareTerminal aria-hidden="true" className="size-6 text-muted-foreground" />
          <p role="status" className="font-semibold">{cursor ? "Trang này không còn lệnh nào." : filters.size > 0 ? "Không có lệnh nào khớp bộ lọc." : "Chưa có lệnh nào."}</p>
        </> : list.isError ? <>
          <FormAlert>{commandListErrorMessage(list.error)}</FormAlert>
          <Button variant="outline" onClick={retry}>Thử lại</Button>
        </> : <p role="status">Đang tải danh sách lệnh…</p>}
      </div>}
    </div>
    {(cursor || page?.next_cursor) && <nav aria-label="Trang của danh sách" className="flex flex-wrap gap-2">
      {cursor && <Link className={buttonVariants({ variant: "outline" })} to={{ pathname: "/commands", search: filters.toString() }}>Về trang đầu</Link>}
      {page?.next_cursor && <Link className={buttonVariants({ variant: "outline" })}
        to={{ pathname: "/commands", search: new URLSearchParams([...filters, ["cursor", page.next_cursor]]).toString() }}>Trang sau</Link>}
    </nav>}
  </section>;
}
