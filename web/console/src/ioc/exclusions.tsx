import { useInfiniteQuery } from "@tanstack/react-query";
import { showsOldData } from "../alerts/contracts";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { machineTime } from "../machines/contracts";
import { exclusionsSchema, iocErrorMessage, kindLabels } from "./contracts";

const columns = ["Giá trị", "Loại", "Lý do", "Người loại trừ", "Lúc"];

// Mục "Loại trừ" của trang IoC: những giá trị không bao giờ được đối chiếu, xếp theo giá trị.
//
// - onRemove: người viết luật bấm bỏ loại trừ một giá trị; vắng mặt thì không có nút.
export function IocExclusions({ onRemove }: { onRemove?: (value: string) => void }) {
  const { request } = useAuth();
  const found = useInfiniteQuery({
    queryKey: ["ioc", "exclusions"],
    initialPageParam: null as string | null,
    queryFn: async ({ signal, pageParam }) => exclusionsSchema.parse(await request<unknown>(
      pageParam ? `/ioc/exclusions?${new URLSearchParams({ cursor: pageParam })}` : "/ioc/exclusions", { signal })),
    getNextPageParam: (page) => page.next_cursor,
  });
  const items = showsOldData(found.error) ? found.data?.pages.flatMap((page) => page.items) : undefined;

  return <section aria-labelledby="ioc-exclusions-title" className="space-y-3">
    <h2 id="ioc-exclusions-title" className="text-base font-bold">Loại trừ</h2>
    {found.isError && <div className="space-y-2">
      <FormAlert>{iocErrorMessage(found.error)}</FormAlert>
      <Button variant="outline" onClick={() => void found.refetch()}>Thử lại</Button>
    </div>}
    {!items ? !found.isError && <p role="status">Đang tải danh sách loại trừ…</p>
      : items.length === 0 ? <p role="status">Chưa loại trừ giá trị nào.</p>
        : <>
          <div role="region" aria-label="Các giá trị loại trừ" tabIndex={0} className="overflow-auto rounded-lg border border-border bg-card">
            <table className="w-full min-w-[52rem] text-left text-sm">
              <caption className="sr-only">Các giá trị không bao giờ được đối chiếu, xếp theo giá trị</caption>
              <thead className="bg-muted text-muted-foreground">
                <tr>
                  {columns.map((column) => <th key={column} scope="col" className="px-3 py-3 text-xs font-semibold">{column}</th>)}
                  {onRemove && <th scope="col" className="px-3 py-3 text-xs font-semibold">Thao tác</th>}
                </tr>
              </thead>
              <tbody>
                {items.map((item) => <tr key={item.value} className="border-t border-border align-top">
                  <td className="max-w-md px-3 py-2.5 wrap-anywhere"><code className="text-xs">{item.value}</code></td>
                  <td className="px-3 py-2.5">{kindLabels[item.kind]}</td>
                  <td className="max-w-96 px-3 py-2.5 wrap-anywhere">{item.reason}</td>
                  <td className="px-3 py-2.5 wrap-anywhere">{item.created_by}</td>
                  <td className="px-3 py-2.5">{machineTime(item.created_at)}</td>
                  {onRemove && <td className="px-3 py-2">
                    <Button variant="outline" aria-label={`Bỏ loại trừ ${item.value}`} onClick={() => onRemove(item.value)}>Bỏ loại trừ</Button>
                  </td>}
                </tr>)}
              </tbody>
            </table>
          </div>
          {found.hasNextPage && <Button variant="outline" disabled={found.isFetchingNextPage} onClick={() => void found.fetchNextPage()}>
            {found.isFetchingNextPage ? "Đang tải…" : "Tải thêm"}
          </Button>}
        </>}
  </section>;
}
