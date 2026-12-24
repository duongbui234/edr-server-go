import { QueryClient, QueryClientProvider, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { iocErrorMessage, listsSchema, type IocList } from "../ioc/contracts";
import { IocEntries } from "../ioc/entries";
import { IocImportForm } from "../ioc/import";
import { machineTime } from "../machines/contracts";
import { useCanWriteRules } from "../rules/access";

const columns = ["Danh sách", "Đang hiệu lực", "Hết hạn", "Đã thu hồi", "Bị loại trừ", "Tệp", "Người nhập", "Nhập lúc"];
const number = new Intl.NumberFormat("vi-VN");

// Các danh sách đang có. Tên là liên kết lọc bảng IoC bên dưới theo danh sách đó.
function Lists({ lists }: { lists: readonly IocList[] }) {
  if (lists.length === 0) return <p role="status">Chưa có danh sách nào.</p>;
  return <div role="region" aria-label="Các danh sách IoC" tabIndex={0} className="overflow-auto rounded-lg border border-border bg-card">
    <table className="w-full min-w-[56rem] text-left text-sm">
      <caption className="sr-only">Các danh sách IoC và số giá trị theo tình trạng</caption>
      <thead className="bg-muted text-muted-foreground">
        <tr>{columns.map((column) => <th key={column} scope="col" className="px-3 py-3 text-xs font-semibold">{column}</th>)}</tr>
      </thead>
      <tbody>
        {lists.map((list) => <tr key={list.list_id} className="border-t border-border align-top">
          <td className="px-3 py-2.5 wrap-anywhere"><Link className="font-semibold text-primary underline" to={`/ioc?list_id=${list.list_id}`}>{list.name}</Link></td>
          <td className="px-3 py-2.5">{number.format(list.active)}</td>
          <td className="px-3 py-2.5">{number.format(list.expired)}</td>
          <td className="px-3 py-2.5">{number.format(list.revoked)}</td>
          <td className="px-3 py-2.5">{number.format(list.excluded)}</td>
          <td className="max-w-56 px-3 py-2.5 wrap-anywhere">{list.file_name}</td>
          <td className="px-3 py-2.5 wrap-anywhere">{list.imported_by}</td>
          <td className="px-3 py-2.5">{machineTime(list.imported_at)}</td>
        </tr>)}
      </tbody>
    </table>
  </div>;
}

// Trang IoC (06.17 mục 8): mọi vai trò xem, chỉ người được viết luật thấy phần nhập (ioc.write có cùng vai trò
// với rules.write; nơi chặn thật là server).
function Ioc() {
  const { request } = useAuth();
  const canWrite = useCanWriteRules();
  const client = useQueryClient();
  const [params, setParams] = useSearchParams();
  const lists = useQuery({
    queryKey: ["ioc", "lists"],
    queryFn: async ({ signal }) => listsSchema.parse(await request<unknown>("/ioc/lists", { signal })),
  });
  const items = showsOldData(lists.error) ? lists.data?.items : undefined;

  return <section aria-labelledby="page-heading" className="space-y-6">
    <h1 id="page-heading" tabIndex={-1} className="page-title">IoC</h1>
    <section aria-labelledby="ioc-lists-title" className="space-y-3">
      <h2 id="ioc-lists-title" className="text-base font-bold">Các danh sách</h2>
      {lists.isError && <div className="space-y-2">
        <FormAlert>{iocErrorMessage(lists.error)}</FormAlert>
        <Button variant="outline" onClick={() => void lists.refetch()}>Thử lại</Button>
      </div>}
      {!items ? !lists.isError && <p role="status">Đang tải danh sách…</p> : <Lists lists={items} />}
    </section>
    {canWrite && items && <IocImportForm lists={items} onImported={() => client.invalidateQueries({ queryKey: ["ioc"] })} />}
    <IocEntries params={params} onApply={setParams} lists={items ?? []} />
  </section>;
}

// Bộ đệm chỉ sống khi trang có phiên. Không tự thử lại: lỗi phải hiện ngay.
export function IocPage() {
  const { signalActivity } = useSessionActivity();
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  // Bấm bằng chuột hay phím đều phát sự kiện click, nên một chỗ này đủ cho mọi thao tác của trang.
  return <QueryClientProvider client={client}><div onClick={signalActivity}><Ioc /></div></QueryClientProvider>;
}
