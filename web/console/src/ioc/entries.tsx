import { useInfiniteQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { FormEvent } from "react";
import { showsOldData } from "../alerts/contracts";
import { Severity } from "../alerts/labels";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { machineTime } from "../machines/contracts";
import { entriesPath, entriesSchema, iocErrorMessage, iocKinds, iocStates, kindLabels, nothingToRevoke, stateLabels, type IocEntry, type IocList } from "./contracts";

const selectClass = "min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground";
const columns = ["Giá trị", "Loại", "Tình trạng", "Mức độ", "Danh sách", "Hết hạn", "Khớp gần nhất", "Mô tả"];

// Trang IoC theo bộ lọc trên URL, xếp theo giá trị (06.17 mục 7).
//
// - params:  bộ lọc đang áp dụng.
// - onApply: nhận bộ lọc mới.
// - lists:   để chọn theo danh sách.
// - onStop:  người viết luật bấm thu hồi hoặc loại trừ một dòng; vắng mặt thì không có nút.
export function IocEntries({ params, onApply, lists, onStop }: {
  params: URLSearchParams;
  onApply: (next: URLSearchParams) => void;
  lists: readonly IocList[];
  onStop?: (entry: IocEntry) => void;
}) {
  const { request } = useAuth();
  const view = params.toString();
  const found = useInfiniteQuery({
    queryKey: ["ioc", "entries", view],
    initialPageParam: null as string | null,
    queryFn: async ({ signal, pageParam }) => entriesSchema.parse(await request<unknown>(entriesPath(params, pageParam), { signal })),
    getNextPageParam: (page) => page.next_cursor,
  });
  const items = showsOldData(found.error) ? found.data?.pages.flatMap((page) => page.items) : undefined;

  // Ô tìm kiếm chỉ áp dụng khi gửi form; ô chọn áp dụng ngay. view đổi từ ngoài thì ô tìm theo.
  const [typed, setTyped] = useState({ view, value: params.get("q") ?? "" });
  if (typed.view !== view) setTyped({ view, value: params.get("q") ?? "" });

  function set(name: string, value: string) {
    const next = new URLSearchParams(params);
    if (value) next.set(name, value);
    else next.delete(name);
    onApply(next);
  }
  function search(event: FormEvent) {
    event.preventDefault();
    set("q", typed.value.trim().toLowerCase());
  }
  const select = (name: string, label: string, all: string, options: [string, string][]) =>
    <FormField id={`ioc-filter-${name}`} label={label}>
      <select id={`ioc-filter-${name}`} className={selectClass} value={params.get(name) ?? ""} onChange={(event) => set(name, event.target.value)}>
        <option value="">{all}</option>
        {options.map(([value, text]) => <option key={value} value={value}>{text}</option>)}
      </select>
    </FormField>;

  // Đến từ một cảnh báo: chỉ xem đúng giá trị của nó (06.17 mục 8).
  const exact = params.get("value");
  const empty = !view ? "Chưa có IoC nào."
    : exact && params.size === 1
      ? "IoC này không còn trong danh sách nào: danh sách chứa nó đã bị xoá hoặc được nhập lại mà không có nó, hoặc nó đã hết hạn quá 30 ngày."
      : "Không có IoC nào khớp bộ lọc.";

  return <section aria-labelledby="ioc-entries-title" className="space-y-3">
    <h2 id="ioc-entries-title" className="text-base font-bold">IoC</h2>
    {exact && <div className="flex flex-wrap items-center gap-3 text-sm">
      <p className="wrap-anywhere">Đang xem đúng IoC <code>{exact}</code></p>
      <Button variant="outline" onClick={() => set("value", "")}>Xem mọi IoC</Button>
    </div>}
    <form aria-label="Bộ lọc IoC" onSubmit={search} className="grid items-end gap-3 rounded-lg border border-border bg-card p-4 sm:grid-cols-2 lg:grid-cols-[1fr_1fr_1fr_2fr_auto]">
      {select("list_id", "Trong danh sách", "Mọi danh sách", lists.map((list) => [list.list_id, list.name]))}
      {select("kind", "Loại", "Mọi loại", iocKinds.map((kind) => [kind, kindLabels[kind]]))}
      {select("state", "Tình trạng", "Mọi tình trạng", iocStates.map((state) => [state, stateLabels[state]]))}
      <FormField id="ioc-filter-q" label="Giá trị">
        <Input id="ioc-filter-q" spellCheck={false} autoCapitalize="none" maxLength={64} placeholder="Cả giá trị hoặc phần đầu"
          value={typed.value} onChange={(event) => setTyped({ view, value: event.target.value })} />
      </FormField>
      <Button type="submit" variant="outline" className="min-h-10">Tìm</Button>
    </form>
    {found.isError && <div className="space-y-2">
      <FormAlert>{iocErrorMessage(found.error)}</FormAlert>
      <Button variant="outline" onClick={() => void found.refetch()}>Thử lại</Button>
    </div>}
    {!items ? !found.isError && <p role="status">Đang tải IoC…</p>
      : items.length === 0 ? <p role="status">{empty}</p>
        : <>
          <div role="region" aria-label="Các IoC" tabIndex={0} className="overflow-auto rounded-lg border border-border bg-card">
            <table className="w-full min-w-[76rem] text-left text-sm">
              <caption className="sr-only">IoC theo bộ lọc, xếp theo giá trị</caption>
              <thead className="bg-muted text-muted-foreground">
                <tr>
                  {columns.map((column) => <th key={column} scope="col" className="px-3 py-3 text-xs font-semibold">{column}</th>)}
                  {onStop && <th scope="col" className="px-3 py-3 text-xs font-semibold">Thao tác</th>}
                </tr>
              </thead>
              <tbody>
                {items.map((entry) => <tr key={`${entry.list_id} ${entry.value}`} className="border-t border-border align-top">
                  <td className="max-w-md px-3 py-2.5 wrap-anywhere"><code className="text-xs">{entry.value}</code></td>
                  <td className="px-3 py-2.5">{kindLabels[entry.kind]}</td>
                  <td className="px-3 py-2.5">
                    {stateLabels[entry.state]}
                    {entry.revoked_at && <span className="block text-xs text-muted-foreground">{entry.revoked_by}: {entry.revoke_reason}</span>}
                  </td>
                  <td className="px-3 py-2.5"><Severity id={entry.severity_id} /></td>
                  <td className="px-3 py-2.5 wrap-anywhere">{entry.list_name}</td>
                  <td className="px-3 py-2.5">{machineTime(entry.expires_at)}</td>
                  <td className="px-3 py-2.5">{entry.last_match_at ? machineTime(entry.last_match_at) : "Chưa thấy"}</td>
                  <td className="max-w-80 px-3 py-2.5 wrap-anywhere">{entry.description}</td>
                  {onStop && <td className="px-3 py-2">
                    {entry.state !== "excluded" && <Button variant="outline" className="whitespace-nowrap"
                      aria-label={`${nothingToRevoke(entry) ? "Loại trừ" : "Thu hồi hoặc loại trừ"} ${entry.value} trong ${entry.list_name}`}
                      onClick={() => onStop(entry)}>
                      {nothingToRevoke(entry) ? "Loại trừ" : "Thu hồi hoặc loại trừ"}
                    </Button>}
                  </td>}
                </tr>)}
              </tbody>
            </table>
          </div>
          <p className="text-xs text-muted-foreground">
            Khớp gần nhất là giờ phát sinh của sự kiện, chỉ tính các Máy trong phạm vi của bạn.
          </p>
          {found.hasNextPage && <Button variant="outline" disabled={found.isFetchingNextPage} onClick={() => void found.fetchNextPage()}>
            {found.isFetchingNextPage ? "Đang tải…" : "Tải thêm"}
          </Button>}
        </>}
  </section>;
}
