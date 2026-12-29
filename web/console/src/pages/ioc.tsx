import { QueryClient, QueryClientProvider, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormNotice } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { DeleteListDialog, StopIocDialog, UnexcludeDialog } from "../ioc/change";
import { iocErrorMessage, iocRuleID, listsSchema, type IocEntry, type IocList } from "../ioc/contracts";
import { IocEntries } from "../ioc/entries";
import { IocExclusions } from "../ioc/exclusions";
import { IocImportForm } from "../ioc/import";
import { MatchingStatus } from "../ioc/matching";
import { machineTime } from "../machines/contracts";
import { useCanWriteRules } from "../rules/access";

const columns = ["Danh sách", "Đang hiệu lực", "Hết hạn", "Đã thu hồi", "Bị loại trừ", "Đối chiếu lùi", "Tệp", "Người nhập", "Nhập lúc"];
const number = new Intl.NumberFormat("vi-VN");
// Một IoC mới được đối chiếu lùi 7 ngày (06.17 mục 1); server chỉ trả phần còn lại.
const retroDays = 7;

// Thao tác đang hỏi trong hộp thoại.
type Asking = { kind: "stop"; entry: IocEntry } | { kind: "unexclude"; value: string } | { kind: "delete"; list: IocList };

// Sự kiện vào kho trước lần nhập đã được đối chiếu tới đâu cho IoC của một danh sách (06.17 mục 5). Chỉ khi xong
// mới mời xem cảnh báo: lúc còn đang làm, "chưa có cảnh báo" chưa có nghĩa là không máy nào dính.
function Retro({ list }: { list: IocList }) {
  const remaining = list.retro_remaining_seconds;
  if (remaining === 0 && !list.retro_incomplete) {
    return <>
      <p>Đã tìm hết {retroDays} ngày qua</p>
      <Link className="text-primary underline" to="/alerts?source=ioc&status=all">Xem cảnh báo IoC</Link>
    </>;
  }
  // Làm tròn xuống: chỉ tính ngày đã đọc trọn.
  const done = Math.max(0, Math.floor(retroDays - remaining / 86_400));
  return <>
    {remaining > 0 && <p>Đang tìm trong {retroDays} ngày qua: đã xong {done} ngày</p>}
    {list.retro_incomplete && <Link className="text-primary underline" to={`/rules/${iocRuleID}`}>Có đoạn chờ quyết</Link>}
  </>;
}

// Các danh sách đang có. Tên là liên kết lọc bảng IoC bên dưới theo danh sách đó. onDelete vắng mặt với người
// chỉ được xem. Danh sách của nguồn TAXII không có nút xoá: lần giao kế sẽ tạo lại, nên chỗ đổi là trang Tích hợp.
function Lists({ lists, onDelete }: { lists: readonly IocList[]; onDelete?: (list: IocList) => void }) {
  if (lists.length === 0) return <p role="status">Chưa có danh sách nào.</p>;
  return <div role="region" aria-label="Các danh sách IoC" tabIndex={0} className="overflow-auto rounded-lg border border-border bg-card">
    <table className="w-full min-w-[66rem] text-left text-sm">
      <caption className="sr-only">Các danh sách IoC và số giá trị theo tình trạng</caption>
      <thead className="bg-muted text-muted-foreground">
        <tr>
          {columns.map((column) => <th key={column} scope="col" className="px-3 py-3 text-xs font-semibold">{column}</th>)}
          {onDelete && <th scope="col" className="px-3 py-3 text-xs font-semibold">Thao tác</th>}
        </tr>
      </thead>
      <tbody>
        {lists.map((list) => <tr key={list.list_id} className="border-t border-border align-top">
          <td className="px-3 py-2.5 wrap-anywhere">
            <Link className="font-semibold text-primary underline" to={`/ioc?list_id=${list.list_id}`}>{list.name}</Link>
            {list.source_id && <p className="text-xs text-muted-foreground">
              Nguồn TAXII · <Link className="text-primary underline" to="/integrations">Trang Tích hợp</Link>
            </p>}
          </td>
          <td className="px-3 py-2.5">{number.format(list.active)}</td>
          <td className="px-3 py-2.5">{number.format(list.expired)}</td>
          <td className="px-3 py-2.5">{number.format(list.revoked)}</td>
          <td className="px-3 py-2.5">{number.format(list.excluded)}</td>
          <td className="px-3 py-2.5"><Retro list={list} /></td>
          <td className="max-w-56 px-3 py-2.5 wrap-anywhere">{list.file_name || "—"}</td>
          <td className="px-3 py-2.5 wrap-anywhere">{list.imported_by}</td>
          <td className="px-3 py-2.5">{machineTime(list.imported_at)}</td>
          {onDelete && <td className="px-3 py-2">
            {!list.source_id && <Button variant="outline" aria-label={`Xoá danh sách ${list.name}`} onClick={() => onDelete(list)}>Xoá</Button>}
          </td>}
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
    // Còn danh sách đang đối chiếu lùi thì đọc lại để tiến độ tự chạy; hết thì thôi hỏi.
    refetchInterval: (query) => query.state.data?.items.some((list) => list.retro_remaining_seconds > 0) ? 5_000 : false,
    refetchIntervalInBackground: false,
  });
  const items = showsOldData(lists.error) ? lists.data?.items : undefined;

  const [asking, setAsking] = useState<Asking>();
  const [notice, setNotice] = useState("");
  const noticeRef = useRef<HTMLDivElement>(null);
  // Nút vừa bấm có thể không còn sau thao tác, nên đưa tiêu điểm tới lời báo kết quả.
  useEffect(() => {
    if (notice) noticeRef.current?.focus();
  }, [notice]);
  function ask(next: Asking) {
    setNotice("");
    setAsking(next);
  }
  // Một thao tác xong: đóng hộp, báo, rồi đọc lại cả ba phần của trang.
  function done(message: string) {
    setAsking(undefined);
    setNotice(message);
    void client.invalidateQueries({ queryKey: ["ioc"] });
  }
  // Thôi giữa chừng cũng đọc lại: thường là vì server vừa báo dữ liệu đã đổi.
  function dismiss() {
    setAsking(undefined);
    void client.invalidateQueries({ queryKey: ["ioc"] });
  }

  const entries = <IocEntries params={params} onApply={setParams} lists={items ?? []}
    onStop={canWrite ? (entry) => ask({ kind: "stop", entry }) : undefined} />;
  // Đến từ một cảnh báo (?value=) thì thứ cần xem là IoC đó, nên bảng IoC đứng đầu trang.
  const exact = params.has("value");

  return <section aria-labelledby="page-heading" className="space-y-6">
    <h1 id="page-heading" tabIndex={-1} className="page-title">IoC</h1>
    {notice && <div ref={noticeRef} tabIndex={-1} className="wrap-anywhere"><FormNotice>{notice}</FormNotice></div>}
    <MatchingStatus />
    {exact && entries}
    <section aria-labelledby="ioc-lists-title" className="space-y-3">
      <h2 id="ioc-lists-title" className="text-base font-bold">Các danh sách</h2>
      {lists.isError && <div className="space-y-2">
        <FormAlert>{iocErrorMessage(lists.error)}</FormAlert>
        <Button variant="outline" onClick={() => void lists.refetch()}>Thử lại</Button>
      </div>}
      {!items ? !lists.isError && <p role="status">Đang tải danh sách…</p>
        : <Lists lists={items} onDelete={canWrite ? (list) => ask({ kind: "delete", list }) : undefined} />}
    </section>
    {canWrite && items && <IocImportForm lists={items} onImported={() => client.invalidateQueries({ queryKey: ["ioc"] })} />}
    {!exact && entries}
    <IocExclusions onRemove={canWrite ? (value) => ask({ kind: "unexclude", value }) : undefined} />
    {asking?.kind === "stop" && <StopIocDialog value={asking.entry.value} row={asking.entry} onDone={done} onClose={dismiss} />}
    {asking?.kind === "unexclude" && <UnexcludeDialog value={asking.value} onDone={done} onClose={dismiss} />}
    {asking?.kind === "delete" && <DeleteListDialog list={asking.list} onDone={done} onClose={dismiss} />}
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
