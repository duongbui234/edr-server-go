import { QueryClient, QueryClientProvider, useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { Link, useMatch, useParams, useSearchParams } from "react-router";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { Button, buttonVariants } from "../components/ui/button";
import {
  appBlock, eventClasses, eventDetailPath, eventDetailSchema, eventErrorMessage, eventHostname, eventIDSchema, eventSearchSchema, eventStatusText,
  processTreePath, ruleQueryFromSearch, searchBody, slowIngest,
  type EventItem,
} from "../events/contracts";
import { CountTable } from "../events/count-table";
import { ExportDialog, useCanExport } from "../events/export-dialog";
import { EventFilters } from "../events/filters";
import { eventPID } from "../events/process-tree";
import { ProcessTreeView } from "../events/process-tree-view";
import { rangeSeconds, savedFilters, type SavedQuery } from "../events/saved";
import { SavedQueries, SavedQueryDialog, useCanSaveQueries, type SavedAction } from "../events/saved-queries";
import { kindLabels } from "../groups/list-policy";
import { treeOutageMessage, useTreeOutage } from "../groups/use-tree-outage";
import { machineTime } from "../machines/contracts";
import { useSessionActivity } from "../auth/activity";
import { useCanWriteRules } from "../rules/access";

// Dùng chung nhãn và dữ liệu của một dòng logic cho bảng và trang mở theo ID.
function eventFields(item: EventItem): [string, ReactNode][] {
  return [
    ["Tên Máy lúc nhận", eventHostname(item.hostname)],
    ["Loại", eventClasses[item.class_uid] ?? `OCSF ${item.class_uid}`],
    ["Kết quả", eventStatusText(item)],
    ["Giờ phát sinh", machineTime(item.time)],
    ["Giờ nhận", machineTime(item.received_at)],
    ["Giờ ghi kho", <>{machineTime(item.ingest_time)}{slowIngest(item.received_at, item.ingest_time) &&
      <span className="block font-medium text-primary">Ghi kho chậm</span>}</>],
    ["Phiên bản OCSF", item.ocsf_version],
  ];
}

// Hủy truy vấn của bộ lọc đã rời. API giữ cận mặc định và mốc đã tìm tới trong
// cursor; chỉ chuyển cursor đã cấp cho đúng câu và bộ lọc, không tự tính trang kế.
function EventList() {
  const { request } = useAuth();
  const { signalActivity } = useSessionActivity();
  const canWriteRules = useCanWriteRules();
  const canSaveQueries = useCanSaveQueries();
  const canExport = useCanExport();
  const [exporting, setExporting] = useState<URLSearchParams | null>(null);
  const [savedAction, setSavedAction] = useState<SavedAction | null>(null);
  const [savedNotice, setSavedNotice] = useState("");
  const [params, setParams] = useSearchParams();
  const queryClient = useQueryClient();
  const filters = new URLSearchParams();
  for (const key of ["q", "agent_id", "group_id", "class_uid", "time_basis", "from", "to", "group_field"]) {
    const value = params.get(key);
    if (value) filters.set(key, value);
  }
  // Giá trị nhóm rỗng khác với không có giá trị (nhóm thiếu trường), nên giữ cả khi rỗng.
  const groupField = filters.get("group_field");
  const groupValue = params.get("group_value");
  if (groupField && groupValue !== null) filters.set("group_value", groupValue);
  const table = new URLSearchParams(params); // Địa chỉ của bảng đếm khi đang xem một nhóm.
  table.delete("group_field");
  table.delete("group_value");
  const needsInstallation = params.has("machine_id") && !filters.has("agent_id");
  const queryKey = ["events", filters.toString()];
  const list = useInfiniteQuery({
    queryKey,
    enabled: !needsInstallation,
    initialPageParam: null as string | null,
    queryFn: async ({ pageParam, signal }) => eventSearchSchema.parse(
      await request<unknown>("/events/search", { method: "POST", body: searchBody(filters, pageParam), signal })),
    getNextPageParam: (data) => "page" in data ? data.page.next_cursor : null, // Bảng đếm không chia trang.
  });
  // Tìm tiếp mà lỗi thì giữ các dòng đã có; lỗi của lần tìm đầu thì không hiện dòng nào.
  const failed = list.isError && !list.isFetchNextPageError;
  const pages = list.data?.pages.flatMap((data) => "page" in data ? [data.page] : []) ?? [];
  const items = failed ? [] : pages.flatMap((page) => page.items);
  const last = pages.at(-1);
  const first = list.data?.pages[0];
  const counts = first && "counts" in first ? first.counts : null;
  const problems = list.error instanceof ApiError ? list.error.problems : [];
  const treeDown = useTreeOutage(list.error, filters.get("group_id"));
  const listError = treeDown ? treeOutageMessage : eventErrorMessage(list.error);
  // Câu đang xem, đã ghép bộ lọc bản cài và loại: dùng cho Tạo luật và Lưu.
  const mergedQuery = ruleQueryFromSearch(filters);

  // Luật không có điều kiện nhóm, nên phải nói trước khi người dùng rời trang với câu đã mất bộ lọc đó.
  const ruleScopeNote = canWriteRules && !!mergedQuery && !failed && filters.has("group_id");

  // Chỉ xuất được khi đang xem một danh sách: câu đếm và nhóm của bảng đếm có phần stats, không ra tệp.
  const exportable = canExport && !failed && !counts && !groupField && !!last;

  // Mở một truy vấn đã lưu là tìm ngay với câu và khoảng giờ của nó. Chỉ thao tác thật
  // của người dùng mới gia hạn phiên.
  function openSaved(saved: SavedQuery, trusted: boolean) {
    setSavedNotice("");
    signalActivity({ isTrusted: trusted });
    setParams(savedFilters(saved, Date.now()));
  }

  return <section aria-labelledby="page-heading" className="space-y-4">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Sự kiện</h1>
      <div className="flex flex-wrap items-center gap-2">
        {canExport && <Link className="text-sm text-primary underline" to="/events/exports">Tệp xuất</Link>}
        {exportable && <Button variant="outline" onClick={() => setExporting(filters)}>Xuất</Button>}
        {mergedQuery && !failed && <>
          {canSaveQueries && <Button variant="outline" onClick={() => {
            setSavedNotice("");
            setSavedAction({
              kind: "create", query: mergedQuery, range: rangeSeconds(filters, Date.now()),
              basis: filters.get("time_basis") === "received" ? "received" : "event", groupFiltered: filters.has("group_id"),
            });
          }}>Lưu</Button>}
          {canWriteRules &&
            <Link className={buttonVariants({ variant: "outline" })} aria-describedby={ruleScopeNote ? "rule-scope-note" : undefined}
              to={`/rules/new?${new URLSearchParams({ query: mergedQuery })}`}>Tạo luật</Link>}
        </>}
      </div>
    </div>
    {ruleScopeNote && <p id="rule-scope-note" className="text-sm text-muted-foreground">
      Luật tạo từ câu này áp dụng cho mọi Máy, không giữ bộ lọc nhóm.
    </p>}
    <ExportDialog params={exporting} onClose={() => setExporting(null)} />
    <EventFilters key={params.toString()} params={params} problems={problems} onApply={(next) => {
      if (next.toString() === params.toString()) void queryClient.resetQueries({ queryKey });
      else setParams(next);
    }} />
    <SavedQueries onOpen={openSaved} onAction={(action) => { setSavedNotice(""); setSavedAction(action); }} />
    <SavedQueryDialog action={savedAction} onClose={() => setSavedAction(null)} onDone={setSavedNotice} />
    <p role="status" className={savedNotice ? "text-sm text-primary" : "sr-only"}>{savedNotice}</p>
    {groupField && <p className="flex flex-wrap items-center gap-2 text-sm">
      <span>Đang xem nhóm <code>{groupField}</code>: {groupValue === null ? "không có trường này" : <code>{groupValue || "(rỗng)"}</code>}</span>
      <Link className="text-primary underline" to={{ pathname: "/events", search: table.toString() }}>Về bảng đếm</Link>
    </p>}
    {needsInstallation ? <p role="status">Chọn bản cài để tra cứu sự kiện của Máy.</p>
      : list.isPending ? <p role="status">Đang tải sự kiện…</p>
        : !failed && counts ? <CountTable counts={counts} params={filters} />
        : failed || !last ? <div className="space-y-2">
          <FormAlert>{listError}</FormAlert>
          <Button variant="outline" onClick={() => void queryClient.resetQueries({ queryKey })}>Thử lại</Button>
        </div>
          : <>
            {items.length === 0 ? last.complete && <p role="status">Không có sự kiện phù hợp.</p>
              : <div role="region" aria-label="Danh sách sự kiện" tabIndex={0} className="overflow-auto rounded-lg border border-border bg-card">
                <table className="w-full min-w-[60rem] text-left text-sm">
                  <caption className="sr-only">Danh sách sự kiện</caption>
                  <thead className="bg-muted text-muted-foreground">
                    <tr>{[...eventFields(items[0]).map(([label]) => label), "ID sự kiện"].map((label) =>
                      <th key={label} scope="col" className="px-3 py-3 text-xs font-semibold">{label}</th>)}</tr>
                  </thead>
                  <tbody>
                    {items.map((item) => <tr key={item.event_id} className="border-t border-border align-top">
                      {eventFields(item).map(([label, value]) => <td key={label} className="px-3 py-2.5">{value}</td>)}
                      <td className="max-w-48 px-3 py-2.5 wrap-anywhere">
                        <Link className="text-primary underline" to={eventDetailPath(item.event_id, item.time, params)}>
                          <code>{item.event_id}</code>
                        </Link>
                      </td>
                    </tr>)}
                  </tbody>
                </table>
              </div>}
            {!last.complete && <p role="status">
              {items.length === 0 && "Chưa thấy sự kiện phù hợp trong phần đã tìm. "}
              Mới tìm tới {machineTime(last.searched_to)}. Chưa tìm phần cũ hơn.
            </p>}
            {list.isFetchNextPageError && <FormAlert>{listError}</FormAlert>}
            {list.hasNextPage && <Button variant="outline" disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
              {list.isFetchingNextPage ? "Đang tải…" : last.complete ? "Tải thêm" : "Tìm tiếp"}
            </Button>}
          </>}
  </section>;
}

// Mục chặn ứng dụng đã khớp, chỉ có ở lần chạy bị chặn. Giá trị do Agent gửi nên chỉ hiện như chữ.
function BlockedLaunch({ ocsf }: { ocsf: Record<string, unknown> }) {
  const block = appBlock(ocsf);
  return block && <section aria-labelledby="event-block" className="space-y-1.5">
    <h2 id="event-block" className="text-base font-semibold">Chặn ứng dụng</h2>
    <p className="text-sm wrap-anywhere">Chương trình đã bị chặn, không chạy. Khớp mục chặn {kindLabels[block.kind]} <code>{block.value}</code>.</p>
    <p className="text-sm">Số lần thử trong sự kiện này: {block.attempts.toLocaleString("vi-VN")}.</p>
  </section>;
}

// Đọc trực tiếp đường chi tiết theo ID để backend kiểm quyền kể cả khi mở
// từ URL hoặc vừa đổi phạm vi. Chỉ JSON đã chiếu được kết xuất dưới dạng chữ.
function EventDetail({ eventID }: { eventID: string }) {
  const { request } = useAuth();
  const [params] = useSearchParams();
  const valid = eventIDSchema.safeParse(eventID).success;
  // time chỉ thuộc trang chi tiết: gửi cho API, và bỏ khỏi bộ lọc khi quay về danh sách.
  const time = params.get("time");
  const filters = new URLSearchParams(params);
  filters.delete("time");
  const detail = useQuery({
    queryKey: ["event", eventID, time],
    enabled: valid,
    queryFn: async ({ signal }) => {
      const query = time ? `?${new URLSearchParams({ time })}` : "";
      const item = eventDetailSchema.parse(await request<unknown>(`/events/${eventID}${query}`, { signal }));
      if (item.event_id !== eventID) throw new Error("Chi tiết trả về sai ID sự kiện.");
      return item;
    },
  });
  return <section aria-labelledby="page-heading" className="space-y-4">
    <Link className="text-sm text-primary underline" to={{ pathname: "/events", search: filters.toString() }}>Về danh sách sự kiện</Link>
    <h1 id="page-heading" tabIndex={-1} className="page-title">Chi tiết sự kiện</h1>
    {!valid ? <FormAlert>Mã sự kiện không hợp lệ.</FormAlert> : detail.isPending ? <p role="status">Đang tải chi tiết sự kiện…</p>
      : detail.isError ? <div className="space-y-2">
        <FormAlert>{eventErrorMessage(detail.error)}</FormAlert>
        <Button variant="outline" onClick={() => void detail.refetch()}>Thử lại</Button>
      </div> : <>
        <dl className="grid gap-4 rounded-lg border border-border bg-card p-4 sm:grid-cols-2 lg:grid-cols-4">
          {[...eventFields(detail.data), ["ID sự kiện", <code>{detail.data.event_id}</code>]].map(([label, value]) => <div key={String(label)}>
            <dt className="text-xs font-semibold text-muted-foreground">{label}</dt>
            <dd className="mt-1 text-sm wrap-anywhere">{value}</dd>
          </div>)}
        </dl>
        {eventPID(detail.data.class_uid, detail.data.ocsf) !== null &&
          <Link className={buttonVariants({ variant: "outline" })} to={processTreePath(eventID, detail.data.time, filters)}>
            Cây tiến trình
          </Link>}
        <BlockedLaunch ocsf={detail.data.ocsf} />
        <section aria-labelledby="event-rules" className="space-y-2">
          <h2 id="event-rules" className="text-base font-semibold">Luật đã khớp</h2>
          {detail.data.matched_rules === null ? <p className="text-sm">Chưa đọc được các luật đã khớp.</p>
            : detail.data.matched_rules.length === 0 ? <p className="text-sm">Không luật nào khớp sự kiện này.</p>
              : <DetailTable label="Bảng luật đã khớp" columns={["Luật", "Phiên bản", "Khớp lúc", "Cảnh báo"]}
                rows={detail.data.matched_rules.map((match) => ({ key: match.rule_id, cells: [
                  <Link className="text-primary underline" to={`/rules/${match.rule_id}`}>{match.rule_name}</Link>,
                  match.rule_version, machineTime(match.matched_at),
                  match.alert_id ? <Link className="text-primary underline" to={`/alerts/${match.alert_id}`}>Mở cảnh báo</Link> : "Chạy thử",
                ] }))} />}
        </section>
        <div className="space-y-2">
          <h2 id="event-ocsf" className="text-base font-semibold">JSON OCSF</h2>
          <pre role="region" aria-labelledby="event-ocsf" tabIndex={0} className="max-h-[55dvh] overflow-auto rounded-lg border border-border bg-card p-4 text-sm">
            <code>{JSON.stringify(detail.data.ocsf, null, 2)}</code>
          </pre>
        </div>
      </>}
  </section>;
}

// Bộ đệm chỉ sống khi trang có phiên. Thử lại theo yêu cầu để không nhân
// lượt gọi mặc định và đơn vị kiểm toán của API sự kiện.
export function EventsPage() {
  const { eventID } = useParams();
  const tree = useMatch("/events/:eventID/tree") !== null;
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  return <QueryClientProvider client={client}>
    {!eventID ? <EventList /> : tree ? <ProcessTreeView eventID={eventID} /> : <EventDetail eventID={eventID} />}
  </QueryClientProvider>;
}
