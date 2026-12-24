import { QueryClient, QueryClientProvider, useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { Download, RefreshCw } from "lucide-react";
import { Fragment, useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { useSearchParams } from "react-router";
import { showsOldData } from "../alerts/contracts";
import {
  auditActor, auditErrorMessage, auditExportBody, auditExportErrorMessage, auditListPath, auditPageSchema, outcomeLabels,
  serviceLabels, type AuditPage as AuditData, type AuditRecord,
} from "../audit/contracts";
import { AuditFilters } from "../audit/filters";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";

const columns = ["Thời gian", "Người thực hiện", "Hành động", "Đối tượng", "Kết quả", "Nơi ghi", "Chi tiết"];
const number = new Intl.NumberFormat("vi-VN");
// Giờ tới giây: nhiều thao tác của một người cách nhau chỉ vài giây.
const dateTime = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "medium" });
const formatTime = (value: string) => dateTime.format(new Date(value));

// Vì sao bảng rỗng. Không chọn "Từ giờ" thì API chỉ tra 24 giờ, nên nói ra để người xem biết mở rộng khoảng.
function emptyMessage(params: URLSearchParams): string {
  if (params.has("from")) return "Không có bản ghi nào khớp bộ lọc.";
  if (params.has("to")) return "Không có bản ghi nào khớp bộ lọc trong 24 giờ trước giờ kết thúc.";
  if (params.size > 0) return "Không có bản ghi nào khớp bộ lọc trong 24 giờ gần nhất.";
  return "Không có bản ghi nào trong 24 giờ gần nhất.";
}

// Mọi trường của một dòng mà bảng không đủ chỗ hiện, kèm details nguyên văn.
function RecordDetail({ record }: { record: AuditRecord }) {
  const fields: [string, ReactNode][] = [
    ["Mã bản ghi", record.id],
    ["Loại sự kiện", record.event_type],
    ["ID người thực hiện", record.actor_id],
    ["IP", record.actor_ip],
    ["ID Agent", record.agent_id],
    ["Mã lý do", record.reason_code],
    ["Lý do quản trị", record.operation_reason],
    ["ID yêu cầu", record.request_id],
    ["Vào kho gom lúc", formatTime(record.received_at)],
  ];
  return <div className="space-y-3">
    <dl className="grid gap-x-6 gap-y-1 sm:grid-cols-2">
      {fields.map(([label, value]) => <div key={label} className="flex gap-2">
        <dt className="shrink-0 text-muted-foreground">{label}</dt>
        <dd className="min-w-0 wrap-anywhere">{value ?? "Không có"}</dd>
      </div>)}
    </dl>
    {record.details !== null && <pre className="max-h-80 overflow-auto rounded-lg border border-border bg-card p-3 text-xs whitespace-pre-wrap wrap-anywhere">
      {JSON.stringify(record.details, null, 2)}
    </pre>}
  </div>;
}

const serviceName = (service: string) => serviceLabels[service] ?? service;

// Dữ liệu đầy đủ tới lúc nào và nơi nào đang trễ (06.23 mục 8.5): không thấy bản ghi sau mốc chưa có nghĩa
// là không có. Bản ghi của công cụ DLQ không nằm trong mốc nên nói riêng.
function Completeness({ page }: { page: AuditData }) {
  const late = page.sources.filter((source) => source.stale);
  const missing = page.sources.filter((source) => source.complete_until === null);
  return <div className="space-y-2">
    <p className="text-sm">
      <span className="font-semibold">
        Đầy đủ tới: {page.complete_until
          ? <time dateTime={page.complete_until}>{formatTime(page.complete_until)}</time>
          : "chưa xác định"}
      </span>
      <span className="block text-muted-foreground">Bản ghi của công cụ DLQ tới sau mỗi lần chạy lệnh, không tính trong mốc này.</span>
    </p>
    {(late.length > 0 || missing.length > 0) && <FormAlert>
      {late.length > 0 && <>Đang trễ: {late.map((source) => `${serviceName(source.service)} (đầy đủ tới ${
        source.complete_until ? formatTime(source.complete_until) : "chưa xác định"})`).join(", ")}. </>}
      {missing.length > 0 && <>Chưa nhận mốc: {missing.map((source) => serviceName(source.service)).join(", ")}. </>}
      Nhật ký có thể còn thiếu bản ghi mới của những nơi này.
    </FormAlert>}
  </div>;
}

// Nút tải tệp CSV của mọi bản ghi khớp bộ lọc đang xem, không chỉ phần đã tải. Server kiểm quyền và ghi kiểm
// toán. Trang đặt key theo bộ lọc, nên đổi bộ lọc là lời báo cũ mất theo.
function AuditExport({ params }: { params: URLSearchParams }) {
  const { download } = useAuth();
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<{ ok: boolean; message: string } | null>(null);
  // Không có from lẫn to thì server tính 24 giờ từ lúc bấm, còn danh sách giữ khoảng của lần đọc đầu.
  const movingWindow = !params.has("from") && !params.has("to");

  async function send() {
    setBusy(true);
    setResult(null);
    try {
      await download("/audit/export", { method: "POST", body: auditExportBody(params) });
      setResult({ ok: true, message: "Đã tải tệp CSV." });
    } catch (error) {
      setResult({ ok: false, message: auditExportErrorMessage(error) });
    }
    setBusy(false);
  }

  return <div className="flex flex-wrap items-center gap-3" aria-busy={busy}>
    {/* aria-disabled thay cho disabled: nút vừa bấm không mất tiêu điểm trong lúc chờ. */}
    <Button variant="outline" aria-disabled={busy} aria-describedby={movingWindow ? "audit-export-window" : undefined}
      onClick={() => { if (!busy) void send(); }}>
      <Download aria-hidden="true" />Xuất CSV
    </Button>
    {movingWindow && <p id="audit-export-window" className="text-xs text-muted-foreground">
      Chưa chọn “Từ giờ” hay “Đến giờ”: tệp lấy 24 giờ tính tới lúc bấm.
    </p>}
    {busy && <p role="status" className="text-sm">Đang tạo tệp…</p>}
    {result?.ok && <p role="status" className="text-sm text-primary">{result.message}</p>}
    {result && !result.ok && <FormAlert>{result.message}</FormAlert>}
  </div>;
}

// Bảng nhật ký theo bộ lọc trên URL, mới nhất trước. Mỗi lượt đọc được ghi kiểm toán, nên trang không tự làm
// mới: chỉ đọc khi mở, khi đổi bộ lọc và khi người dùng bấm.
function AuditLog() {
  const { request } = useAuth();
  const client = useQueryClient();
  const [params, setParams] = useSearchParams();
  const view = params.toString(); // Đổi bộ lọc thì chuỗi này đổi.
  const region = useRef<HTMLDivElement>(null);
  const shownView = useRef(view);
  const [opened, setOpened] = useState<ReadonlySet<string>>(new Set()); // ID các dòng đang mở chi tiết.
  const list = useInfiniteQuery({
    queryKey: ["audit", view],
    initialPageParam: null as string | null,
    queryFn: async ({ signal, pageParam }) =>
      auditPageSchema.parse(await request<unknown>(auditListPath(params, pageParam), { signal })),
    getNextPageParam: (page) => page.next_cursor,
    staleTime: Infinity,
  });
  // Bị từ chối (4xx) thì bỏ phần đã đọc: quyền có thể vừa bị rút.
  const items = showsOldData(list.error) ? list.data?.pages.flatMap((page) => page.items) : undefined;
  const rejected = items ? (list.data?.pages.at(-1)?.rejected_count ?? 0) : 0; // Số mới nhất đã đọc.
  // Mốc của trang đầu: các dòng mới nhất đang hiện được đọc lúc đó, tải thêm trang cũ hơn không làm chúng mới hơn.
  const newest = items ? list.data?.pages[0] : undefined;

  // Đổi bộ lọc thì đưa tiêu điểm về đầu danh sách mới cho người dùng bàn phím.
  useEffect(() => {
    if (shownView.current === view) return;
    shownView.current = view;
    setOpened(new Set());
    region.current?.scrollTo(0, 0);
    region.current?.focus();
  }, [view]);

  // Đọc lại từ trang đầu. Đọc lại từng trang đã tải sẽ ghi thêm một bản ghi kiểm toán cho mỗi trang.
  function refresh() {
    region.current?.focus({ preventScroll: true }); // Nút Thử lại biến mất khi đọc được.
    void client.resetQueries({ queryKey: ["audit", view] });
  }

  // Áp dụng đúng bộ lọc đang xem là muốn đọc lại.
  function apply(next: URLSearchParams) {
    if (next.toString() === view) refresh();
    else setParams(next);
  }

  async function loadMore() {
    const result = await list.fetchNextPage();
    // Hết trang thì nút Tải thêm biến mất; giữ tiêu điểm ở danh sách.
    if (!result.hasNextPage) region.current?.focus({ preventScroll: true });
  }

  function toggle(id: string) {
    setOpened((before) => {
      const next = new Set(before);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  }

  return <section aria-labelledby="page-heading" className="space-y-4">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Kiểm toán</h1>
      <Button variant="outline" onClick={refresh}><RefreshCw aria-hidden="true" />Làm mới</Button>
    </div>
    <AuditFilters params={params} onApply={apply} />
    {newest && <Completeness page={newest} />}
    <AuditExport key={view} params={params} />
    {rejected > 0 && <FormAlert>
      Kho gom đã từ chối {number.format(rejected)} bản tin kiểm toán, nên nhật ký có thể thiếu bản ghi. Cần người vận hành kiểm tra.
    </FormAlert>}
    {items && <p role="status" className="text-sm text-muted-foreground">Đang hiện {number.format(items.length)} bản ghi, mới nhất trước.</p>}
    {list.isError && items && <FormAlert>{auditErrorMessage(list.error)} Danh sách bên dưới là phần đã tải.</FormAlert>}
    <div ref={region} role="region" aria-label="Bản ghi kiểm toán" tabIndex={0}
      className="max-h-[min(70dvh,48rem)] overflow-auto rounded-lg border border-border bg-card">
      {items && items.length > 0 ? <table className="w-full min-w-[60rem] text-left text-sm">
        <caption className="sr-only">Bản ghi kiểm toán, mới nhất trước</caption>
        <thead className="sticky top-0 z-1 bg-muted text-muted-foreground"><tr>
          {columns.map((column) => <th key={column} scope="col" className="px-3 py-3 text-xs font-semibold">{column}</th>)}
        </tr></thead>
        <tbody>
          {items.map((item) => {
            const open = opened.has(item.id);
            const time = formatTime(item.occurred_at);
            return <Fragment key={item.id}>
              <tr className="border-t border-border align-top hover:bg-muted">
                <td className="px-3 py-2.5 whitespace-nowrap"><time dateTime={item.occurred_at}>{time}</time></td>
                <td className="px-3 py-2.5 wrap-anywhere">{auditActor(item)}</td>
                <td className="px-3 py-2.5 font-mono text-xs wrap-anywhere">{item.action}</td>
                <td className="px-3 py-2.5 wrap-anywhere">{item.object_type}
                  {item.object_id && <span className="block text-xs text-muted-foreground">{item.object_id}</span>}</td>
                <td className="px-3 py-2.5">
                  <span className={item.outcome === "failure" ? "font-semibold text-destructive" : undefined}>{outcomeLabels[item.outcome]}</span>
                  {item.reason_code && <span className="block text-xs text-muted-foreground wrap-anywhere">{item.reason_code}</span>}
                </td>
                <td className="px-3 py-2.5">{serviceName(item.service)}</td>
                <td className="px-3 py-2.5">
                  <Button variant="outline" aria-expanded={open} aria-controls={open ? `audit-${item.id}` : undefined} onClick={() => toggle(item.id)}>
                    {/* Tên đủ để trình đọc màn hình phân biệt các nút giống nhau. */}
                    Chi tiết<span className="sr-only"> {item.action} lúc {time}</span>
                  </Button>
                </td>
              </tr>
              {open && <tr id={`audit-${item.id}`} className="bg-muted/50">
                <td colSpan={columns.length} className="px-3 py-3"><RecordDetail record={item} /></td>
              </tr>}
            </Fragment>;
          })}
        </tbody>
      </table> : <div className="flex min-h-44 flex-col items-center justify-center gap-3 px-4 py-6 text-center">
        {items ? <p className="font-semibold">{emptyMessage(params)}</p> : list.isError ? <>
          <FormAlert>{auditErrorMessage(list.error)}</FormAlert>
          <Button variant="outline" onClick={refresh}>Thử lại</Button>
        </> : <p role="status">Đang tải nhật ký kiểm toán…</p>}
      </div>}
    </div>
    {items && list.hasNextPage && <Button variant="outline" disabled={list.isFetchingNextPage} onClick={() => void loadMore()}>
      {list.isFetchingNextPage ? "Đang tải…" : "Tải thêm"}
    </Button>}
  </section>;
}

function Audit() {
  const { signalActivity } = useSessionActivity();
  // Bấm bằng chuột hay phím đều phát sự kiện click, nên một chỗ này đủ cho mọi thao tác của trang.
  return <div onClick={signalActivity}><AuditLog /></div>;
}

// Bộ đệm chỉ sống khi trang đang mở. Không tự thử lại: lỗi phải hiện ngay, và mỗi lượt đọc đều ghi kiểm toán.
export function AuditPage() {
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  return <QueryClientProvider client={client}><Audit /></QueryClientProvider>;
}
