import { keepPreviousData, QueryCache, QueryClient, QueryClientProvider, useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { flexRender, getCoreRowModel, useReactTable, type ColumnDef } from "@tanstack/react-table";
import { Monitor, RefreshCw, Search } from "lucide-react";
import { useLayoutEffect, useMemo, useRef, useState, type MouseEvent } from "react";
import { flushSync } from "react-dom";
import { useSearchParams } from "react-router";
import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { ScanDialog, type ScanMachine } from "../commands/scan-dialog";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { connectionLabels, identityLabels, lifecycleLabels, machineHostname, machineListSchema, machineTime, type Machine } from "../machines/contracts";
import { MachinePanel } from "../machines/detail";
import { EnrollmentRequests } from "../machines/enrollment-requests";

const emptyFilters = { q: "", group_id: "", connection: "", lifecycle: "" };
const currentLifecycles = ["active", "lost"] as const;
const selectClass = "min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground";
const connectionColors = {
  online: "bg-emerald-500/12 text-foreground before:bg-emerald-500",
  offline: "bg-muted text-muted-foreground before:bg-current",
  awaiting_first_session: "bg-primary/12 text-primary before:bg-current",
};

// Giữ cùng component nút tên Máy khi nhóm hoặc nội dung hàng thay đổi để giữ tiêu điểm.
const hostnameColumn: ColumnDef<Machine> = {
  accessorKey: "hostname", header: "Tên Máy", cell: ({ row }) => <>
    <button
      type="button"
      data-machine-id={row.id}
      title={row.id}
      aria-expanded={row.getIsSelected()}
      aria-controls={row.getIsSelected() ? "machine-detail" : undefined}
      className="inline-flex cursor-pointer items-center gap-2 rounded-sm text-left font-semibold text-primary"
    >
      <Monitor aria-hidden="true" className="size-4 shrink-0" />
      <span className="wrap-anywhere">{machineHostname(row.original.hostname)}<span className="sr-only"> · ID Máy {row.id}</span></span>
    </button>
    {row.original.identity_status !== "verified" && <p className="mt-1 text-xs text-muted-foreground">{identityLabels[row.original.identity_status]}</p>}
  </>,
};

// Bộ nhớ truy vấn theo vòng đời của trang đã đăng nhập, tự bỏ khi rời trang.
export function MachinesPage() {
  const [queryClient] = useState(() => {
    const client = new QueryClient({
      queryCache: new QueryCache({
        // Giữ lỗi và giờ thành công, bỏ dữ liệu cũ để lần thử lại không hiển thị dữ liệu đã bị từ chối.
        onError: (error, query) => {
          if (error instanceof ApiError && error.status === 403) query.setState({ data: undefined });
        },
      }),
      defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false, refetchOnReconnect: false, gcTime: 0 } },
    });
    // TanStack Query dùng visibilityState để dừng tải theo nhịp và tải lại khi tab hiện.
    const refresh = { refetchInterval: 30_000, refetchIntervalInBackground: false, refetchOnWindowFocus: true };
    client.setQueryDefaults(["machines", "list"], refresh);
    client.setQueryDefaults(["machines", "detail"], refresh);
    client.setQueryDefaults(["machines", "commands"], refresh);
    // "Lần ghi kho cuối" không theo nhịp: mỗi lần tải là một lượt đọc kho của Event Search, chiếm
    // ngân sách truy vấn của người dùng và ghi kiểm toán. Chỉ tải khi mở chi tiết và khi bấm "Làm mới".
    return client;
  });
  return <QueryClientProvider client={queryClient}><MachineList /></QueryClientProvider>;
}

// Tải danh sách theo bộ lọc và cursor của API, giữ lựa chọn bằng machine_id.
//
// Ngăn chi tiết mở theo một trong hai cách: bấm một dòng (pickedID), hoặc địa chỉ có machine_id (linkedID, để trang
// khác dẫn tới được, LLD 9.3 mục 9). Máy mở bằng địa chỉ có thể không nằm trong trang danh sách đang tải, nên ngăn chỉ
// cần ID; bấm dòng thì bỏ machine_id khỏi địa chỉ.
function MachineList() {
  const { request, session } = useAuth();
  const { recordActivity, signalActivity } = useSessionActivity();
  const queryClient = useQueryClient();
  const [filters, setFilters] = useState(emptyFilters);
  const [params, setParams] = useSearchParams();
  const [pickedID, setPickedID] = useState("");
  const [selectionNotice, setSelectionNotice] = useState("");
  const [activityError, setActivityError] = useState("");
  const [review, setReview] = useState<{ machineID?: string } | null>(null);
  // Các Máy của hộp thoại Quét đang mở, null là đóng. Giữ ở đây chứ không ở ngăn chi tiết: danh sách tải lại có thể
  // đóng ngăn, mà hộp giữ lựa chọn, lỗi vừa nhận và mã đợt để gửi lại không tạo thêm lệnh.
  const [scanning, setScanning] = useState<ScanMachine[] | null>(null);
  const reviewTab = useRef<HTMLButtonElement>(null);
  const canReview = session?.role === "administrator";
  const reviewing = canReview && review !== null;
  const tableRegion = useRef<HTMLDivElement>(null);
  const restoreFocus = useRef<string>(null);
  const focusedRow = useRef<string>(null);
  const q = filters.q.trim();
  // Kiểm dạng trước khi ghép vào đường dẫn API: địa chỉ có thể do người khác gửi tới.
  const wantedID = params.get("machine_id");
  const linkedID = z.uuid().safeParse(wantedID).data?.toLowerCase() ?? "";
  const openID = linkedID || pickedID;

  const list = useInfiniteQuery({
    queryKey: ["machines", "list", q, filters.group_id, filters.connection, filters.lifecycle],
    enabled: !reviewing,
    initialPageParam: null as string | null,
    queryFn: async ({ pageParam, signal }) => {
      const params = new URLSearchParams();
      for (const [name, value] of Object.entries({ ...filters, q, cursor: pageParam })) {
        if (value) params.set(name, value);
      }
      // Chuyển cursor mờ nguyên vẹn cho API; signal huỷ bộ lọc đã bỏ.
      const suffix = params.size ? `?${params}` : "";
      return machineListSchema.parse(await request<unknown>(`/machines${suffix}`, { signal }));
    },
    getNextPageParam: (page) => page.next_cursor,
    placeholderData: keepPreviousData,
  });

  const blocked = list.isError && !list.data;
  const loading = list.isPending || list.isPlaceholderData;
  const rows = useMemo(() => blocked || loading ? [] : list.data?.pages.flatMap((page) => page.items) ?? [], [blocked, loading, list.data]);
  // Giữ tên nhóm trong ô lọc lúc đang tải. Hàng của bộ lọc trước được ẩn.
  const groupOptions = list.data?.pages[0]?.groups;
  const groups = useMemo(() => new Map(groupOptions?.map((group) => [group.group_id, group.name])), [groupOptions]);
  const columns = useMemo<ColumnDef<Machine>[]>(() => [
    hostnameColumn,
    {
      accessorKey: "group_id", header: "Nhóm",
      cell: ({ row }) => groups.get(row.original.group_id) ?? row.original.group_id,
    },
    {
      accessorKey: "connection", header: "Kết nối", cell: ({ row }) => <span className={`inline-flex items-center gap-1.5 rounded-full px-2 py-1 text-xs font-semibold before:size-1.5 before:shrink-0 before:rounded-full ${connectionColors[row.original.connection]}`}>
        {connectionLabels[row.original.connection]}
      </span>,
    },
    {
      accessorKey: "lifecycle", header: "Vòng đời Agent",
      cell: ({ row }) => lifecycleLabels[row.original.lifecycle],
    },
    { accessorKey: "agent_version", header: "Phiên bản", cell: ({ row }) => row.original.agent_version || "Chưa có" },
    { accessorKey: "last_seen_at", header: "Lần thấy cuối", cell: ({ row }) => machineTime(row.original.last_seen_at) },
  ], [groups]);

  const table = useReactTable({
    data: rows,
    columns,
    getCoreRowModel: getCoreRowModel(),
    getRowId: (row) => row.machine_id,
    enableMultiRowSelection: false,
    state: { rowSelection: openID ? { [openID]: true } : {} },
  });
  const selected = table.getSelectedRowModel().flatRows[0]?.original;
  const panelID = selected?.machine_id ?? linkedID;

  // Khi đóng ngăn hoặc trình duyệt mất tiêu điểm lúc chuyển hàng, trả lại mà không cuộn bảng.
  useLayoutEffect(() => {
    // Máy mở bằng địa chỉ không cần nằm trong danh sách, nên không tự đóng.
    const left = !selected && pickedID && !linkedID && !loading;
    if (left) {
      setPickedID("");
      setSelectionNotice(blocked ? "" : "Máy đã rời kết quả hiện tại.");
    }
    const id = restoreFocus.current ?? (document.activeElement === document.body ? focusedRow.current : null);
    if (id) {
      const region = tableRegion.current;
      const rowButton = region?.querySelector<HTMLButtonElement>(`button[data-machine-id="${id}"]`);
      (rowButton ?? region)?.focus({ preventScroll: true });
      restoreFocus.current = null;
    } else if (left && document.activeElement === document.body) {
      tableRegion.current?.focus({ preventScroll: true });
    }
  }, [blocked, linkedID, loading, pickedID, rows, selected]);

  useLayoutEffect(() => {
    if (reviewing) reviewTab.current?.focus({ preventScroll: true });
  }, [reviewing]);

  // Mở ngăn chi tiết của một Máy, hoặc đóng ngăn khi machineID rỗng. Địa chỉ thôi trỏ tới Máy cũ; replace để nút quay
  // lại của trình duyệt không mở lại ngăn vừa đóng.
  function openMachine(machineID: string) {
    setPickedID(machineID);
    setSelectionNotice("");
    if (wantedID === null) return;
    const next = new URLSearchParams(params);
    next.delete("machine_id");
    setParams(next, { replace: true });
  }

  // Ghi thao tác bấm trước, rồi làm mới các truy vấn Máy đang mở bằng GET thụ động.
  async function refresh(event: MouseEvent<HTMLButtonElement>) {
    setActivityError("");
    if (event.isTrusted) {
      try {
        await recordActivity(true);
      } catch (error) {
        if (error instanceof ApiError && error.status === 401) return;
        setActivityError(apiErrorMessage(error));
      }
    }
    await queryClient.refetchQueries({
      queryKey: ["machines"],
      type: "active",
      predicate: ({ queryKey: [, view] }) => view === "list" || view === "detail" || view === "commands" || view === "last-ingest",
    }, { cancelRefetch: false });
  }

  // Bộ lọc mới bắt đầu từ trang đầu. Ngăn cũ đóng rồi mới đọc kết quả mới.
  function changeFilters(next: typeof filters) {
    setFilters(next);
    if (next.q.trim() === q && next.group_id === filters.group_id
      && next.connection === filters.connection && next.lifecycle === filters.lifecycle) return;
    openMachine("");
    tableRegion.current?.scrollTo(0, 0);
  }

  // Ghi lại dòng đang mở để cả nút đóng và Escape cùng trả tiêu điểm về đó.
  function closeDetail() {
    restoreFocus.current = panelID;
    openMachine("");
  }

  // Đóng hộp thoại Quét. Trình duyệt trả tiêu điểm về nút Quét ngay; nút đó đã mất hoặc đã tắt thì đưa về bảng.
  // flushSync gỡ hộp trước, vì khi hộp còn mở thì bảng chưa nhận được tiêu điểm.
  function closeScan() {
    flushSync(() => setScanning(null));
    if (document.activeElement === document.body) tableRegion.current?.focus({ preventScroll: true });
  }

  const filtered = Boolean(q || filters.group_id || filters.connection || filters.lifecycle);
  const lastUpdated = list.dataUpdatedAt ? new Date(list.dataUpdatedAt).toISOString() : null;
  return <section aria-labelledby="page-heading" onClick={signalActivity} onChangeCapture={signalActivity} onFocus={(event) => {
    focusedRow.current = (event.target as HTMLElement).dataset.machineId ?? null;
  }} onBlur={(event) => {
    // Khi chuyển hàng trong DOM, trình duyệt có thể bỏ tiêu điểm mà không có đích mới.
    if (event.relatedTarget) focusedRow.current = null;
  }} onKeyDown={(event) => {
    if (event.key === "Escape" && panelID && !reviewing) {
      event.preventDefault();
      signalActivity(event);
      closeDetail();
    }
  }}>
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Máy</h1>
      {!reviewing && <div className="flex flex-wrap items-center gap-3">
        <p className="text-sm text-muted-foreground">
          Danh sách cập nhật lúc {lastUpdated ? <time dateTime={lastUpdated}>{machineTime(lastUpdated)}</time> : "—"}
        </p>
        <Button variant="outline" onClick={refresh}><RefreshCw aria-hidden="true" />Làm mới</Button>
      </div>}
    </div>
    <nav aria-label="Trang Máy" className="mt-5 flex gap-4 border-b border-border">
      {canReview ? <>
        <button type="button" aria-pressed={!reviewing} onClick={() => setReview(null)}
          className="border-b-2 border-transparent px-0.5 pb-2.5 text-sm font-semibold aria-pressed:border-primary aria-pressed:text-primary">Danh sách Máy</button>
        <button ref={reviewTab} type="button" aria-pressed={reviewing} onClick={() => setReview({})}
          className="border-b-2 border-transparent px-0.5 pb-2.5 text-sm font-semibold aria-pressed:border-primary aria-pressed:text-primary">Chờ xác nhận</button>
      </> : <span className="inline-block border-b-2 border-primary px-0.5 pb-2.5 text-sm font-semibold text-primary">Danh sách Máy</span>}
    </nav>
    {reviewing && <EnrollmentRequests key={review.machineID ?? "all"} machineID={review.machineID}
      onDecided={(machineID, decision) => {
        if (decision === "approve") openMachine(machineID);
        setReview(null);
      }} />}
    <div hidden={reviewing} className="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-[minmax(12rem,2fr)_repeat(3,minmax(0,1fr))]">
      <FormField id="machine-search" label="Tìm Máy">
        <div className="relative">
          <Search aria-hidden="true" className="pointer-events-none absolute top-3 left-3 size-4 text-muted-foreground" />
          <Input id="machine-search" type="search" className="pl-9" placeholder="Tên hoặc ID Máy" value={filters.q}
            onChange={(event) => changeFilters({ ...filters, q: event.target.value })} />
        </div>
      </FormField>
      <FormField id="machine-group" label="Nhóm">
        <select id="machine-group" className={selectClass} value={filters.group_id}
          onChange={(event) => changeFilters({ ...filters, group_id: event.target.value })}>
          <option value="">Tất cả nhóm</option>
          {filters.group_id && !groups.has(filters.group_id) && <option value={filters.group_id}>Nhóm đã chọn</option>}
          {[...groups].map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </FormField>
      <FormField id="machine-connection" label="Kết nối">
        <select id="machine-connection" className={selectClass} value={filters.connection}
          onChange={(event) => changeFilters({ ...filters, connection: event.target.value })}>
          <option value="">Tất cả kết nối</option>
          {Object.entries(connectionLabels).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </FormField>
      <FormField id="machine-lifecycle" label="Vòng đời Agent">
        <select id="machine-lifecycle" className={selectClass} value={filters.lifecycle}
          onChange={(event) => changeFilters({ ...filters, lifecycle: event.target.value })}>
          <option value="">Tất cả vòng đời</option>
          {currentLifecycles.map((id) => <option key={id} value={id}>{lifecycleLabels[id]}</option>)}
        </select>
      </FormField>
    </div>
    <div hidden={reviewing} className={`mt-4 grid items-start gap-4 ${panelID ? "lg:grid-cols-[minmax(0,1fr)_minmax(21rem,27rem)]" : ""}`}>
      <div className="min-w-0">
        {activityError && <div className="mb-2"><FormAlert>{activityError}</FormAlert></div>}
        {wantedID !== null && !linkedID && <div className="mb-2"><FormAlert>Mã Máy trên địa chỉ không hợp lệ.</FormAlert></div>}
        {selectionNotice && <p role="status" className="mb-2 text-sm text-muted-foreground">{selectionNotice}</p>}
        <div ref={tableRegion} role="region" aria-label="Danh sách Máy" tabIndex={0} className="max-h-[min(65dvh,42rem)] overflow-auto rounded-lg border border-border bg-card [overflow-anchor:none]">
          <table className="w-full min-w-[650px] border-separate border-spacing-0 text-left text-sm">
            <caption className="sr-only">Danh sách Máy</caption>
            <thead className="sticky top-0 z-1 bg-muted text-muted-foreground">
              {table.getHeaderGroups().map((group) => <tr key={group.id}>
                {group.headers.map((header) => <th key={header.id} scope="col" className="border-b border-border px-3 py-3 text-xs font-semibold">
                  {flexRender(header.column.columnDef.header, header.getContext())}
                </th>)}
              </tr>)}
            </thead>
            <tbody>
              {table.getRowModel().rows.map((row) => <tr key={row.id}
                data-selected={row.getIsSelected()}
                className="cursor-pointer hover:bg-muted data-[selected=true]:bg-primary/10 [&:not(:last-child)>td]:border-b"
                onClick={() => openMachine(row.id)}>
                {row.getVisibleCells().map((cell) => <td key={cell.id} className="border-border px-3 py-2.5 wrap-anywhere">
                  {flexRender(cell.column.columnDef.cell, cell.getContext())}
                </td>)}
              </tr>)}
              {rows.length === 0 && <tr><td colSpan={columns.length} className="p-0">
                <div className="sticky left-0 flex min-h-44 w-[min(100%,calc(100vw-2rem))] flex-col items-center justify-center gap-3 px-4 py-6 text-center">
                  {loading ? <p role="status">Đang tải danh sách Máy…</p> : blocked ? <>
                    <FormAlert>{apiErrorMessage(list.error)}</FormAlert>
                    <Button variant="outline" onClick={refresh}>Thử lại danh sách</Button>
                  </> : <>
                    <Monitor aria-hidden="true" className="size-6 text-muted-foreground" />
                    <p role="status" className="font-semibold">{filtered ? "Không tìm thấy Máy phù hợp." : "Chưa có dữ liệu Máy"}</p>
                    {filtered && <Button variant="outline" onClick={() => changeFilters(emptyFilters)}>Xoá bộ lọc</Button>}
                  </>}
                </div>
              </td></tr>}
            </tbody>
          </table>
        </div>
        {(rows.length > 0 || list.isError && !blocked) && <footer className="mt-2 flex flex-wrap items-center justify-between gap-2 text-sm text-muted-foreground">
          {rows.length > 0 && <p>Hiển thị {rows.length} Máy</p>}
          {list.isError && !blocked && <FormAlert>{apiErrorMessage(list.error)}</FormAlert>}
          {list.hasNextPage && <Button variant="outline" disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
            {list.isFetchingNextPage ? "Đang tải…" : "Tải thêm"}
          </Button>}
        </footer>}
      </div>
      {panelID && !reviewing && <MachinePanel machineID={panelID} hostname={selected?.hostname} groups={groups} onClose={closeDetail}
        onScan={(machine) => setScanning([machine])} onRefresh={refresh} activityError={activityError}
        onReview={canReview ? () => setReview({ machineID: panelID }) : undefined} />}
    </div>
    {scanning && <ScanDialog machines={scanning} onClose={closeScan} />}
  </section>;
}
