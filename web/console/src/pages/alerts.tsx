import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { RefreshCw, ShieldCheck } from "lucide-react";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Link, useParams, useSearchParams } from "react-router";
import {
  alertCount, alertEntity, alertErrorMessage, alertListPath, alertListSchema, alertMachine, groupNamesSchema, showsOldData,
  type GroupNames,
} from "../alerts/contracts";
import { AlertDetail } from "../alerts/detail";
import { Severity, Status } from "../alerts/labels";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { machineTime } from "../machines/contracts";

const columns = ["Mức độ", "Điểm", "Cảnh báo", "Thực thể", "Máy", "Số lần", "Lần đầu", "Lần cuối", "Trạng thái"];

// Danh sách cảnh báo chưa đóng, đúng thứ tự API trả: mới nhận trước. Mốc trang nằm trên URL để nút quay
// lại của trình duyệt và đường dẫn từ chi tiết về đúng trang đang xem.
function AlertList({ groups }: { groups: GroupNames }) {
  const { request } = useAuth();
  const [params] = useSearchParams();
  const cursor = params.get("cursor");
  const region = useRef<HTMLDivElement>(null);
  const focusedAlert = useRef<string>(null);
  const shownCursor = useRef(cursor);
  const list = useQuery({
    queryKey: ["alerts", cursor],
    queryFn: async ({ signal }) => alertListSchema.parse(await request<unknown>(alertListPath(cursor), { signal })),
    // Chỉ trang đầu tự làm mới, khi tab đang hiện: ở trang sau, cảnh báo mới đẩy lên đầu nên tải lại
    // không cho thêm gì mà làm các dòng đang đọc đổi chỗ.
    refetchInterval: cursor ? false : 30_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: !cursor,
  });
  const page = showsOldData(list.error) ? list.data : undefined;

  // Sang trang khác thì nút vừa bấm có thể biến mất, nên đưa tiêu điểm về đầu danh sách mới.
  useEffect(() => {
    if (shownCursor.current === cursor) return;
    shownCursor.current = cursor;
    region.current?.scrollTo(0, 0);
    region.current?.focus();
  }, [cursor]);

  // Lúc làm mới, trình duyệt bỏ tiêu điểm của dòng bị chuyển chỗ hoặc bị xoá. Trả lại đúng cảnh báo đó,
  // hoặc khung danh sách khi cảnh báo không còn, mà không cuộn bảng.
  useLayoutEffect(() => {
    if (!focusedAlert.current || document.activeElement !== document.body) return;
    const link = region.current?.querySelector<HTMLElement>(`a[data-alert-id="${focusedAlert.current}"]`);
    (link ?? region.current)?.focus({ preventScroll: true });
  }, [page]);

  function retry() {
    region.current?.focus({ preventScroll: true }); // Nút Thử lại biến mất khi đọc được.
    void list.refetch();
  }

  const updated = list.dataUpdatedAt ? new Date(list.dataUpdatedAt).toISOString() : null;
  return <section aria-labelledby="page-heading" className="space-y-4" onFocus={(event) => {
    focusedAlert.current = (event.target as HTMLElement).dataset.alertId ?? null;
  }} onBlur={(event) => {
    // Không có đích mới là trình duyệt tự bỏ tiêu điểm khi dòng đổi chỗ; giữ ID để trả lại.
    if (event.relatedTarget) focusedAlert.current = null;
  }}>
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Cảnh báo</h1>
      <div className="flex flex-wrap items-center gap-3">
        <p className="text-sm text-muted-foreground">
          Danh sách cập nhật lúc {updated ? <time dateTime={updated}>{machineTime(updated)}</time> : "—"}
        </p>
        <Button variant="outline" onClick={() => void list.refetch()}><RefreshCw aria-hidden="true" />Làm mới</Button>
      </div>
    </div>
    <p className="text-sm">Đang lọc: Chưa đóng <span className="text-muted-foreground">(Mới và Đang xử lý), mới nhận trước</span></p>
    {list.isError && page && <FormAlert>{alertErrorMessage(list.error)} Danh sách bên dưới là lần đọc trước.</FormAlert>}
    <div ref={region} role="region" aria-label="Danh sách cảnh báo" tabIndex={0}
      className="max-h-[min(70dvh,48rem)] overflow-auto rounded-lg border border-border bg-card [overflow-anchor:none]">
      {page && page.items.length > 0 ? <table className="w-full min-w-[68rem] text-left text-sm">
        <caption className="sr-only">Danh sách cảnh báo chưa đóng</caption>
        <thead className="sticky top-0 z-1 bg-muted text-muted-foreground"><tr>
          {columns.map((column) => <th key={column} scope="col" className="px-3 py-3 text-xs font-semibold">{column}</th>)}
        </tr></thead>
        <tbody>
          {page.items.map((item) => {
            const entity = alertEntity(item, groups);
            return <tr key={item.alert_id} className="border-t border-border align-top hover:bg-muted">
              <td className="px-3 py-2.5"><Severity id={item.severity_id} /></td>
              <td className="px-3 py-2.5">{item.risk_score}</td>
              <td className="px-3 py-2.5 wrap-anywhere">
                <Link className="font-semibold text-primary underline" data-alert-id={item.alert_id}
                  to={{ pathname: `/alerts/${item.alert_id}`, search: params.toString() }}>
                  {/* Nhiều cảnh báo có cùng tên luật; thực thể giúp trình đọc màn hình phân biệt các liên kết. */}
                  {item.title}<span className="sr-only"> · {entity.value}</span>
                </Link>
              </td>
              <td className="px-3 py-2.5 wrap-anywhere">{entity.value}<span className="block text-xs text-muted-foreground">{entity.label}</span></td>
              <td className="px-3 py-2.5 wrap-anywhere">{alertMachine(item)}</td>
              <td className="px-3 py-2.5">{alertCount(item.event_count, item.partial)}</td>
              <td className="px-3 py-2.5">{machineTime(item.first_seen_at)}</td>
              <td className="px-3 py-2.5">{machineTime(item.last_seen_at)}</td>
              <td className="px-3 py-2.5"><Status status={item.status} /></td>
            </tr>;
          })}
        </tbody>
      </table> : <div className="flex min-h-44 flex-col items-center justify-center gap-3 px-4 py-6 text-center">
        {page ? <>
          <ShieldCheck aria-hidden="true" className="size-6 text-muted-foreground" />
          <p role="status" className="font-semibold">{cursor ? "Trang này không còn cảnh báo nào chưa đóng." : "Không có cảnh báo nào chưa đóng."}</p>
        </> : list.isError ? <>
          <FormAlert>{alertErrorMessage(list.error)}</FormAlert>
          <Button variant="outline" onClick={retry}>Thử lại</Button>
        </> : <p role="status">Đang tải cảnh báo…</p>}
      </div>}
    </div>
    {(cursor || page?.next_cursor) && <nav aria-label="Trang của danh sách" className="flex flex-wrap gap-2">
      {cursor && <Link className={buttonVariants({ variant: "outline" })} to="/alerts">Về trang đầu</Link>}
      {page?.next_cursor && <Link className={buttonVariants({ variant: "outline" })}
        to={{ pathname: "/alerts", search: new URLSearchParams({ cursor: page.next_cursor }).toString() }}>Trang sau</Link>}
    </nav>}
  </section>;
}

// Phần dùng chung của danh sách và chi tiết: tên nhóm và tín hiệu người dùng đang thao tác.
function Alerts() {
  const { alertID } = useParams();
  const { request } = useAuth();
  const { signalActivity } = useSessionActivity();
  // Hồ sơ chỉ lưu ID nhóm. Không đọc được tên thì trang hiện ID, các phần khác vẫn dùng được.
  const names = useQuery({
    queryKey: ["group-names"],
    staleTime: Infinity, // Tên nhóm hiếm khi đổi; đọc một lần mỗi khi vào trang.
    queryFn: async ({ signal }) => groupNamesSchema.parse(await request<unknown>("/machines?limit=1", { signal })),
  });
  const groups = useMemo(() => new Map(names.data?.groups.map((group) => [group.group_id, group.name])), [names.data]);
  // Bấm bằng chuột hay phím đều phát sự kiện click, nên một chỗ này đủ cho mọi thao tác của hai trang.
  return <div onClick={signalActivity}>
    {alertID ? <AlertDetail key={alertID} alertID={alertID} groups={groups} /> : <AlertList groups={groups} />}
  </div>;
}

// Bộ đệm chỉ sống khi trang có phiên. Không tự thử lại: lỗi phải hiện ngay, và mỗi lần hỏi một ID không
// thấy được đều ghi kiểm toán.
export function AlertsPage() {
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  return <QueryClientProvider client={client}><Alerts /></QueryClientProvider>;
}
