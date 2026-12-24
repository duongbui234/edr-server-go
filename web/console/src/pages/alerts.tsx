import { QueryClient, QueryClientProvider, useQuery, useQueryClient } from "@tanstack/react-query";
import { RefreshCw, ShieldCheck } from "lucide-react";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Link, useParams, useSearchParams } from "react-router";
import {
  alertCount, alertEntity, alertErrorMessage, alertListPath, alertListSchema, alertMachine, alertSummarySchema, groupNamesSchema,
  showsOldData, sinceClosed, statusLabels, type GroupNames, type StatusChange,
} from "../alerts/contracts";
import { AlertDetail } from "../alerts/detail";
import { AlertExport } from "../alerts/export";
import { alertFilterSummary } from "../alerts/filter-params";
import { AlertFilters, useMachineName } from "../alerts/filters";
import { Severity, Status } from "../alerts/labels";
import { ChangedNotice, StatusForm, useCanChangeStatus } from "../alerts/status";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { machineTime } from "../machines/contracts";

const columns = ["Mức độ", "Điểm", "Cảnh báo", "Thực thể", "Máy", "Số lần", "Lần đầu", "Lần cuối", "Trạng thái"];
const number = new Intl.NumberFormat("vi-VN");

type AlertPage = ReturnType<typeof alertListSchema.parse>;
// Trang đang được giữ nguyên vì người dùng đang chọn dòng: view là bộ lọc và mốc trang của nó, data là
// lượt đọc đang hiện, ids là các cảnh báo đang chọn, changed là những cảnh báo vừa bị xung đột.
type Held = { view: string; data: AlertPage; ids: string[]; changed: string[] };

// Số cảnh báo đã xử lý còn tiếp diễn, luôn ở đầu trang kể cả khi bằng 0, để khác với lúc chưa đếm được
// (06.19 mục 10). Bấm vào ra đúng danh sách đó.
function StillActiveCount() {
  const { request } = useAuth();
  const summary = useQuery({
    queryKey: ["alert-summary"],
    queryFn: async ({ signal }) => alertSummarySchema.parse(await request<unknown>("/alerts/summary", { signal })),
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
  });
  const value = summary.isError ? "chưa đếm được" : summary.data ? number.format(summary.data.still_active) : "đang đếm…";
  return <Link className="text-sm font-semibold text-primary underline" to="/alerts?still_active=true">
    Đã xử lý còn tiếp diễn: {value}
  </Link>;
}

// Danh sách cảnh báo theo bộ lọc, đúng thứ tự API trả: mới nhận trước. Mở sẵn "chưa đóng". Bộ lọc và mốc
// trang nằm trên URL để nút quay lại của trình duyệt và đường dẫn từ chi tiết về đúng trang đang xem.
function AlertList({ groups }: { groups: GroupNames }) {
  const { request } = useAuth();
  const client = useQueryClient();
  const canChange = useCanChangeStatus();
  const [params, setParams] = useSearchParams();
  const cursor = params.get("cursor");
  const filters = new URLSearchParams(params); // Bộ lọc không kèm mốc trang.
  filters.delete("cursor");
  const filtered = filters.size > 0;
  const view = params.toString(); // Đổi bộ lọc hoặc trang thì chuỗi này đổi.
  const region = useRef<HTMLDivElement>(null);
  const focused = useRef<string>(null); // data-focus của phần tử trong bảng đang có tiêu điểm.
  const shownView = useRef(view);
  const [held, setHeld] = useState<Held | null>(null);
  const [notice, setNotice] = useState<{ text: string } | null>(null);
  const machineName = useMachineName(filters.get("machine_id") ?? "");
  const list = useQuery({
    queryKey: ["alerts", view],
    queryFn: async ({ signal }) => alertListSchema.parse(await request<unknown>(alertListPath(params), { signal })),
    // Chỉ trang đầu tự làm mới, khi tab đang hiện: ở trang sau, cảnh báo mới đẩy lên đầu nên tải lại
    // không cho thêm gì mà làm các dòng đang đọc đổi chỗ.
    refetchInterval: cursor ? false : 30_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: !cursor,
  });
  // Đang chọn dòng thì trang đứng yên ở lượt đọc lúc bắt đầu chọn; lượt đọc mới chỉ được báo là có.
  const current = held?.view === view ? held : null;
  const page = showsOldData(list.error) ? current?.data ?? list.data : undefined;
  const hasNews = Boolean(page && current && list.data && list.data !== current.data);
  const selected = current && page ? page.items.filter((item) => current.ids.includes(item.alert_id)) : [];
  const allSelected = Boolean(page?.items.length) && selected.length === page?.items.length;

  // Đổi bộ lọc hay sang trang khác thì bỏ lựa chọn. Nút vừa bấm có thể biến mất, và người dùng bàn phím cần
  // biết kết quả đã đổi, nên đưa tiêu điểm về đầu danh sách mới.
  useEffect(() => {
    if (shownView.current === view) return;
    shownView.current = view;
    setHeld(null);
    setNotice(null);
    region.current?.scrollTo(0, 0);
    region.current?.focus();
  }, [view]);

  // Áp dụng đúng bộ lọc đang xem là muốn đọc lại.
  function apply(next: URLSearchParams) {
    if (next.toString() === view) void refresh();
    else setParams(next);
  }

  // Lúc làm mới, trình duyệt bỏ tiêu điểm của dòng bị chuyển chỗ hoặc bị xoá. Trả lại đúng phần tử đó,
  // hoặc khung danh sách khi cảnh báo không còn, mà không cuộn bảng.
  useLayoutEffect(() => {
    if (!focused.current || document.activeElement !== document.body) return;
    const element = region.current?.querySelector<HTMLElement>(`[data-focus="${focused.current}"]`);
    (element ?? region.current)?.focus({ preventScroll: true });
  }, [page]);

  // Chọn đúng các cảnh báo ids trên trang đang hiện. Chọn dòng đầu tiên là lúc trang đứng lại.
  function choose(ids: string[]) {
    if (!page) return;
    setNotice(null);
    setHeld(ids.length ? { view, data: page, ids, changed: current?.changed ?? [] } : null);
  }

  // Thay trang đang giữ bằng lượt đọc mới, chỉ giữ lựa chọn của cảnh báo còn trên trang. changed thay dấu
  // "vừa bị đổi" khi có.
  function adopt(data: AlertPage, changed?: string[]) {
    setHeld((before) => {
      if (!before) return null;
      const ids = before.ids.filter((id) => data.items.some((item) => item.alert_id === id));
      return ids.length ? { ...before, data, ids, changed: changed ?? before.changed } : null;
    });
  }

  async function refresh(changed?: string[]) {
    const result = await list.refetch();
    if (result.data && !result.isError) adopt(result.data, changed);
  }

  function retry() {
    region.current?.focus({ preventScroll: true }); // Nút Thử lại biến mất khi đọc được.
    void list.refetch();
  }

  function onChanged(count: number, status: StatusChange["status"]) {
    setHeld(null);
    setNotice({ text: `Đã chuyển ${number.format(count)} cảnh báo sang ${statusLabels[status]}.` });
    void client.invalidateQueries({ queryKey: ["alerts"] });
    void client.invalidateQueries({ queryKey: ["alert-summary"] });
  }

  // Giờ này chỉ hiện khi bảng khớp lượt đọc mới nhất, nên luôn là giờ của dữ liệu đang xem.
  const updated = list.dataUpdatedAt ? new Date(list.dataUpdatedAt).toISOString() : null;
  return <section aria-labelledby="page-heading" className="space-y-4" onFocus={(event) => {
    focused.current = (event.target as HTMLElement).dataset.focus ?? null;
  }} onBlur={(event) => {
    // Không có đích mới là trình duyệt tự bỏ tiêu điểm khi dòng đổi chỗ; giữ lại để trả lại.
    if (event.relatedTarget) focused.current = null;
  }}>
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Cảnh báo</h1>
      {/* Lời "có dữ liệu mới" đứng đúng chỗ giờ cập nhật, để các dòng bên dưới không bị đẩy xuống. */}
      <div className="flex flex-wrap items-center gap-3">
        {hasNews ? <>
          <p role="status" className="text-sm font-semibold">Có dữ liệu mới.</p>
          <Button variant="outline" onClick={() => list.data && adopt(list.data)}>Hiện dữ liệu mới</Button>
        </> : <p className="text-sm text-muted-foreground">
          Danh sách cập nhật lúc {updated ? <time dateTime={updated}>{machineTime(updated)}</time> : "—"}
        </p>}
        <Button variant="outline" onClick={() => void refresh()}><RefreshCw aria-hidden="true" />Làm mới</Button>
      </div>
    </div>
    <AlertFilters params={filters} groups={groups} onApply={apply} />
    <div className="flex flex-wrap items-center justify-between gap-3">
      <p className="text-sm wrap-anywhere">Đang lọc: {alertFilterSummary(filters, groups, machineName).join(" · ")}
        <span className="text-muted-foreground">, mới nhận trước</span></p>
      <StillActiveCount />
    </div>
    {notice && <ChangedNotice notice={notice} />}
    {list.isError && page && <FormAlert>{alertErrorMessage(list.error)} Danh sách bên dưới là lần đọc trước.</FormAlert>}
    <div ref={region} role="region" aria-label="Danh sách cảnh báo" tabIndex={0}
      className="max-h-[min(70dvh,48rem)] overflow-auto rounded-lg border border-border bg-card [overflow-anchor:none]">
      {page && page.items.length > 0 ? <table className="w-full min-w-[68rem] text-left text-sm">
        <caption className="sr-only">{filtered ? "Danh sách cảnh báo theo bộ lọc" : "Danh sách cảnh báo chưa đóng"}</caption>
        <thead className="sticky top-0 z-1 bg-muted text-muted-foreground"><tr>
          {canChange && <th scope="col" className="w-10 px-3 py-3">
            <input type="checkbox" aria-label="Chọn tất cả cảnh báo trong trang" data-focus="all" checked={allSelected}
              ref={(box) => { if (box) box.indeterminate = selected.length > 0 && !allSelected; }}
              onChange={(event) => choose(event.target.checked ? page.items.map((item) => item.alert_id) : [])} />
          </th>}
          {columns.map((column) => <th key={column} scope="col" className="px-3 py-3 text-xs font-semibold">{column}</th>)}
        </tr></thead>
        <tbody>
          {page.items.map((item) => {
            const entity = alertEntity(item, groups);
            const closed = sinceClosed(item);
            const checked = selected.includes(item);
            return <tr key={item.alert_id} className="border-t border-border align-top hover:bg-muted">
              {canChange && <td className="px-3 py-2.5">
                <input type="checkbox" aria-label={`Chọn ${item.title} · ${entity.value}`} data-focus={`box-${item.alert_id}`} checked={checked}
                  onChange={(event) => {
                    const rest = selected.map((other) => other.alert_id).filter((id) => id !== item.alert_id);
                    choose(event.target.checked ? [...rest, item.alert_id] : rest);
                  }} />
              </td>}
              <td className="px-3 py-2.5"><Severity id={item.severity_id} /></td>
              <td className="px-3 py-2.5">{item.risk_score}</td>
              <td className="px-3 py-2.5 wrap-anywhere">
                <Link className="font-semibold text-primary underline" data-focus={`link-${item.alert_id}`}
                  to={{ pathname: `/alerts/${item.alert_id}`, search: params.toString() }}>
                  {/* Nhiều cảnh báo có cùng tên luật; thực thể giúp trình đọc màn hình phân biệt các liên kết. */}
                  {item.title}<span className="sr-only"> · {entity.value}</span>
                </Link>
              </td>
              <td className="px-3 py-2.5 wrap-anywhere">{entity.value}<span className="block text-xs text-muted-foreground">{entity.label}</span></td>
              <td className="px-3 py-2.5 wrap-anywhere">{alertMachine(item)}</td>
              <td className="px-3 py-2.5">{alertCount(item.event_count, item.partial)}{closed && <span className="block text-xs font-semibold">{closed}</span>}</td>
              <td className="px-3 py-2.5">{machineTime(item.first_seen_at)}</td>
              <td className="px-3 py-2.5">{machineTime(item.last_seen_at)}</td>
              <td className="px-3 py-2.5">
                <Status status={item.status} />
                {current?.changed.includes(item.alert_id) && <span className="mt-1 block text-xs font-semibold text-destructive">Vừa bị đổi</span>}
              </td>
            </tr>;
          })}
        </tbody>
      </table> : <div className="flex min-h-44 flex-col items-center justify-center gap-3 px-4 py-6 text-center">
        {page ? <>
          <ShieldCheck aria-hidden="true" className="size-6 text-muted-foreground" />
          <p role="status" className="font-semibold">
            {cursor ? "Trang này không còn" : "Không có"} cảnh báo nào {filtered ? "khớp bộ lọc." : "chưa đóng."}
          </p>
        </> : list.isError ? <>
          <FormAlert>{alertErrorMessage(list.error)}</FormAlert>
          <Button variant="outline" onClick={retry}>Thử lại</Button>
        </> : <p role="status">Đang tải cảnh báo…</p>}
      </div>}
    </div>
    {/* Dưới bảng và dính đáy màn hình: hiện ra không đẩy dòng nào đi. key bỏ lời báo lỗi khi đổi trang. */}
    {canChange && <div className="sticky bottom-0 z-2 space-y-2 empty:hidden">
      {/* Đổi lựa chọn thì bỏ lời báo của lần xuất trước, vì nó nói về danh sách khác. */}
      {selected.length > 0 && <AlertExport key={selected.map((item) => item.alert_id).join()} ids={selected.map((item) => item.alert_id)} />}
      <StatusForm key={view}
      heading={`Đã chọn ${number.format(selected.length)} cảnh báo`}
      targets={selected.map((item) => ({
        alert_id: item.alert_id, status_seq: item.status_seq, label: `${item.title} · ${alertEntity(item, groups).value}`,
      }))}
      options={["in_progress", "resolved", "false_positive"]}
      onSend={() => setNotice(null)}
      onChanged={onChanged}
      onRefused={(changed) => {
        void refresh(changed);
        void client.invalidateQueries({ queryKey: ["alert-summary"] });
      }}
      onClear={() => choose([])} />
    </div>}
    {(cursor || page?.next_cursor) && <nav aria-label="Trang của danh sách" className="flex flex-wrap gap-2">
      {cursor && <Link className={buttonVariants({ variant: "outline" })}
        to={{ pathname: "/alerts", search: filters.toString() }}>Về trang đầu</Link>}
      {page?.next_cursor && <Link className={buttonVariants({ variant: "outline" })}
        to={{ pathname: "/alerts", search: new URLSearchParams([...filters, ["cursor", page.next_cursor]]).toString() }}>Trang sau</Link>}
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
