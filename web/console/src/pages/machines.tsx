import { keepPreviousData, QueryCache, QueryClient, QueryClientProvider, useInfiniteQuery, useQueryClient, type InfiniteData } from "@tanstack/react-query";
import { flexRender, getCoreRowModel, useReactTable, type ColumnDef } from "@tanstack/react-table";
import { FolderInput, Monitor, RefreshCw, ScanSearch, Search } from "lucide-react";
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type MouseEvent } from "react";
import { flushSync } from "react-dom";
import { useSearchParams } from "react-router";
import { z } from "zod";
import { showsOldData } from "../alerts/contracts";
import { ChangedNotice } from "../alerts/status";
import { ApiError, apiErrorMessage } from "../api";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { useCanSendCommands } from "../commands/access";
import { ScanDialog, type ScanMachine } from "../commands/scan-dialog";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { policyStateLabels } from "../groups/contracts";
import { GroupSelect } from "../groups/group-select";
import { useGroupNames } from "../groups/use-group-names";
import { groupTreeKey } from "../groups/use-group-tree";
import {
  connectionLabels, contentStateLabels, hasCurrentAgent, identityLabels, lifecycleLabels, machineHostname, machineListSchema, machineTime, upgradeStateLabels, type CurrentMachine,
  type Machine,
} from "../machines/contracts";
import { ContentCell } from "../machines/content";
import { MachinePanel } from "../machines/detail";
import { EnrollmentRequests } from "../machines/enrollment-requests";
import { LifecycleDialog } from "../machines/lifecycle-dialogs";
import { stillMarked, type MachineToMove, type MovedMachine } from "../machines/move";
import { MoveDialog, useCanMoveMachines } from "../machines/move-dialog";
import { PolicyBadge } from "../machines/policy";
import { ProtectionBadge } from "../machines/protection";
import { protectionFilterLabels } from "../machines/protection-text";
import type { LifecycleNotice, LifecycleTarget } from "../machines/uninstall";
import { UpgradeBadge } from "../machines/upgrade";
import { RemoveExceptionDialog, type ExceptionTarget, type RemovedNotice } from "../quarantine/exceptions";
import { RestoreDialog, type RestoreTarget } from "../quarantine/restore-dialog";

const emptyFilters = { q: "", group_id: "", connection: "", lifecycle: "", policy_state: "", policy_slow: "", upgrade_state: "", content_state: "", protection_state: "" };
type Filters = typeof emptyFilters;
const filterNames = Object.keys(emptyFilters) as (keyof Filters)[];
// Các ô lọc nằm trên địa chỉ, để trang Nhóm dẫn sang đúng nhóm và trạng thái (LLD 9.3 mục 26). Tên trùng tham số của API.
const addressFilters = ["group_id", "policy_state", "policy_slow", "upgrade_state", "content_state", "protection_state"] as const;
const currentLifecycles = ["active", "lost"] as const;
// Giá trị bộ lọc vòng đời cho Máy không còn Agent hiện hành: đã huỷ đăng ký hoặc đã gỡ (LLD 9.7 Đ5).
const endedLifecycle = "ended";
// Máy đã kết thúc không còn kết nối, policy, việc nâng cấp, bộ nhận diện hay lớp bảo vệ, nên các ô này không lọc được gì khi xem chúng.
const noCurrentFilters = { connection: "", policy_state: "", policy_slow: "", upgrade_state: "", content_state: "", protection_state: "" };
const noLonger = <span className="text-muted-foreground">Không còn</span>;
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

// Phần của một Máy cần giữ lại khi đánh dấu.
const markedMachine = ({ agent_id, hostname, group_id }: CurrentMachine): MachineToMove => ({ agentID: agent_id, hostname, groupID: group_id });

// Bộ chọn CSS của nút tên Máy (button) hoặc ô chọn (input) ở dòng của một Máy, để trả lại tiêu điểm khi bảng đổi.
const rowControl = (tag: string, machineID: string) => `${tag}[data-machine-id="${machineID}"]`;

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
    // TanStack Query dùng visibilityState để dừng tải theo nhịp và tải lại khi tab hiện. Bị từ chối (4xx) thì ngừng: hỏi
    // lại cũng vậy, và lọc theo nhóm ngoài phạm vi thì mỗi lần hỏi server ghi một dòng kiểm toán thất bại.
    const live = ({ state: { error } }: { state: { error: unknown } }) => showsOldData(error);
    const refresh = {
      refetchInterval: (query: Parameters<typeof live>[0]) => live(query) ? 30_000 : false,
      refetchIntervalInBackground: false,
      refetchOnWindowFocus: live,
    };
    client.setQueryDefaults(["machines", "list"], refresh);
    client.setQueryDefaults(["machines", "detail"], refresh);
    client.setQueryDefaults(["machines", "commands"], refresh);
    client.setQueryDefaults(["machines", "group-policy"], refresh);
    client.setQueryDefaults(["machines", "quarantine"], refresh);
    client.setQueryDefaults(["machines", "file-exceptions"], refresh);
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
  const [params, setParams] = useSearchParams();
  const [typed, setTyped] = useState({ q: "", connection: "", lifecycle: "" }); // Các ô lọc không nằm trên địa chỉ.
  const filters: Filters = {
    ...emptyFilters, ...typed,
    group_id: params.get("group_id") ?? "",
    policy_state: params.get("policy_state") ?? "", // Giá trị lạ đi nguyên, để API báo lỗi thay vì bỏ qua một bộ lọc.
    policy_slow: params.get("policy_slow") === "true" ? "true" : "",
    upgrade_state: params.get("upgrade_state") ?? "",
    content_state: params.get("content_state") ?? "",
    protection_state: params.get("protection_state") ?? "",
  };
  const [pickedID, setPickedID] = useState("");
  const [selectionNotice, setSelectionNotice] = useState("");
  const [activityError, setActivityError] = useState("");
  const [review, setReview] = useState<{ machineID?: string } | null>(null);
  // Các Máy của hộp thoại Quét đang mở, null là đóng. Giữ ở đây chứ không ở ngăn chi tiết: danh sách tải lại có thể
  // đóng ngăn, mà hộp giữ lựa chọn, lỗi vừa nhận và mã đợt để gửi lại không tạo thêm lệnh.
  const [scanning, setScanning] = useState<ScanMachine[] | null>(null);
  const [restoring, setRestoring] = useState<RestoreTarget | null>(null); // Tệp của hộp khôi phục đang mở, giữ ở đây vì cùng lý do.
  const [removing, setRemoving] = useState<ExceptionTarget | null>(null); // Ngoại lệ của hộp gỡ đang mở, giữ ở đây vì cùng lý do.
  const [removed, setRemoved] = useState<RemovedNotice | null>(null); // Lời báo của lần gỡ gần nhất, hiện ở ngăn chi tiết của Máy đó.
  const [acting, setActing] = useState<LifecycleTarget | null>(null); // Hộp Huỷ đăng ký, Lấy mã gỡ hoặc Cấp lại bí mật đang mở.
  const [settled, setSettled] = useState<LifecycleNotice | null>(null); // Lời báo của lần huỷ đăng ký hoặc cấp lại bí mật gần nhất.
  // Máy vừa bị huỷ đăng ký: nó rời danh sách đang xem, nhưng ngăn chi tiết vẫn mở với kết quả (LLD 9.7 mục 10).
  const [keptID, setKeptID] = useState("");
  const [moving, setMoving] = useState<MachineToMove[] | null>(null); // Các Máy của hộp thoại Chuyển nhóm đang mở, null là đóng.
  // Các Máy đã đánh dấu để quét hoặc chuyển nhóm, theo ID Máy. Giữ khi tải thêm, đổi bộ lọc hay danh sách tải lại, để gom
  // được Máy từ nhiều lần tìm; bản cài và nhóm ở đây là của lần cuối thấy Máy trong danh sách.
  const [marked, setMarked] = useState<ReadonlyMap<string, MachineToMove>>(new Map());
  const canScan = useCanSendCommands();
  const canMove = useCanMoveMachines(); // Ai chuyển được Máy thì cũng quét được, nên ô chọn chỉ cần xét canScan.
  const reviewTab = useRef<HTMLButtonElement>(null);
  const canReview = session?.role === "administrator";
  const reviewing = canReview && review !== null;
  const tableRegion = useRef<HTMLDivElement>(null);
  const restoreFocus = useRef<string>(null);
  const focusedRow = useRef<string>(null); // Bộ chọn CSS của nút hoặc ô chọn đang có tiêu điểm trong bảng.
  const q = filters.q.trim();
  // Kiểm dạng trước khi ghép vào đường dẫn API: địa chỉ có thể do người khác gửi tới.
  const wantedID = params.get("machine_id");
  const linkedID = z.uuid().safeParse(wantedID).data?.toLowerCase() ?? "";
  const openID = linkedID || pickedID;

  const listKey = ["machines", "list", q, filters.group_id, filters.connection, filters.lifecycle, filters.policy_state, filters.policy_slow, filters.upgrade_state,
    filters.content_state, filters.protection_state];
  const list = useInfiniteQuery({
    queryKey: listKey,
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
  const markable = useMemo(() => rows.filter(hasCurrentAgent), [rows]); // Máy đã kết thúc không quét, không chuyển nhóm được.
  // Máy cuối trang vừa rời danh sách (huỷ đăng ký, gỡ, đổi tên) thì API không nhận mốc của nó nữa: đọc lại từ trang đầu, vì gửi lại
  // đúng yêu cầu đó thì lần nào cũng bị từ chối.
  const lostPlace = list.isFetchNextPageError && list.error instanceof ApiError && list.error.status === 400;
  useEffect(() => {
    if (!lostPlace) return;
    setSelectionNotice("Danh sách vừa đổi nên đã tải lại từ đầu.");
    void queryClient.resetQueries({ queryKey: listKey, exact: true });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- listKey là mảng mới ở mỗi lần dựng; bộ lọc đổi thì lỗi này cũng mất.
  }, [lostPlace, queryClient]);
  // Máy đã đánh dấu mà nay hiện là đã kết thúc thì bỏ dấu: ô chọn của nó bị khoá nên người dùng không tự bỏ được.
  const endedMarks = rows.some((machine) => marked.has(machine.machine_id) && !hasCurrentAgent(machine));
  useEffect(() => {
    if (!endedMarks) return;
    const ended = new Set(rows.filter((machine) => !hasCurrentAgent(machine)).map(({ machine_id }) => machine_id));
    setMarked((before) => new Map([...before].filter(([id]) => !ended.has(id))));
  }, [endedMarks, rows]);
  const groups = useGroupNames();
  // Danh sách tự tải lại mỗi 30 giây còn cây nhóm thì không. Máy vừa vào một nhóm mới tạo sẽ hiện ID, nên đọc lại cây; mỗi
  // lần danh sách tải xong chỉ đọc một lần, vì có nhóm không bao giờ có tên.
  const unnamed = rows.some(({ group_id }) => !groups.has(group_id));
  useEffect(() => {
    if (unnamed) void queryClient.refetchQueries({ queryKey: groupTreeKey, type: "active" }, { cancelRefetch: false });
  }, [list.dataUpdatedAt, queryClient, unnamed]);
  const columns = useMemo<ColumnDef<Machine>[]>(() => [
    hostnameColumn,
    {
      accessorKey: "group_id", header: "Nhóm",
      cell: ({ row }) => groups.get(row.original.group_id) ?? row.original.group_id,
    },
    {
      accessorKey: "connection", header: "Kết nối", cell: ({ row }) => row.original.connection === null ? noLonger : <span className={`inline-flex items-center gap-1.5 rounded-full px-2 py-1 text-xs font-semibold whitespace-nowrap before:size-1.5 before:shrink-0 before:rounded-full ${connectionColors[row.original.connection]}`}>
        {connectionLabels[row.original.connection]}
      </span>,
    },
    {
      accessorKey: "protection", header: "Lớp bảo vệ",
      cell: ({ row: { original } }) => hasCurrentAgent(original) ? <ProtectionBadge state={original.protection?.state ?? "unknown"} /> : noLonger,
    },
    {
      accessorKey: "policy_state", header: "Policy",
      cell: ({ row }) => row.original.policy_state === null ? noLonger : <PolicyBadge state={row.original.policy_state} slow={row.original.policy_slow} />,
    },
    {
      accessorKey: "lifecycle", header: "Vòng đời Agent",
      cell: ({ row }) => lifecycleLabels[row.original.lifecycle],
    },
    { accessorKey: "agent_version", header: "Phiên bản", cell: ({ row }) => row.original.agent_version || "Chưa có" },
    {
      accessorKey: "upgrade", header: "Nâng cấp", // Nhóm không có đích thì ô để trống (06.21 mục 5.2).
      cell: ({ row: { original } }) => hasCurrentAgent(original) ? original.upgrade && <UpgradeBadge upgrade={original.upgrade} /> : noLonger,
    },
    {
      accessorKey: "content", header: "Bộ nhận diện",
      cell: ({ row: { original } }) => hasCurrentAgent(original) ? original.content && <ContentCell content={original.content} /> : noLonger,
    },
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
  const kept = pickedID !== "" && pickedID === keptID;
  const viewingEnded = filters.lifecycle === endedLifecycle;
  const panelID = selected?.machine_id ?? (linkedID || (kept ? pickedID : ""));

  // Khi đóng ngăn hoặc trình duyệt mất tiêu điểm lúc chuyển hàng, trả lại mà không cuộn bảng.
  useLayoutEffect(() => {
    // Máy mở bằng địa chỉ không cần nằm trong danh sách, nên không tự đóng.
    const left = !selected && pickedID && !linkedID && !kept && !loading;
    if (left) {
      setPickedID("");
      // Hay gặp nhất là Máy vừa gỡ xong trong lúc người trực còn mở ngăn để chờ.
      setSelectionNotice(blocked ? "" : `Máy đã rời kết quả hiện tại.${viewingEnded ? "" : ` Máy vừa gỡ hoặc vừa bị huỷ đăng ký nằm ở bộ lọc "Đã kết thúc".`}`);
      setRemoved(null);
      setSettled(null);
    }
    const target = restoreFocus.current ?? (document.activeElement === document.body ? focusedRow.current : null);
    if (target) {
      const region = tableRegion.current;
      (region?.querySelector<HTMLElement>(target) ?? region)?.focus({ preventScroll: true });
      restoreFocus.current = null;
    } else if (left && document.activeElement === document.body) {
      tableRegion.current?.focus({ preventScroll: true });
    }
  }, [blocked, kept, linkedID, loading, pickedID, rows, selected, viewingEnded]);

  useLayoutEffect(() => {
    if (reviewing) reviewTab.current?.focus({ preventScroll: true });
  }, [reviewing]);

  // Mở ngăn chi tiết của một Máy, hoặc đóng ngăn khi machineID rỗng. Địa chỉ thôi trỏ tới Máy cũ; replace để nút quay
  // lại của trình duyệt không mở lại ngăn vừa đóng.
  function openMachine(machineID: string) {
    setPickedID(machineID);
    setKeptID("");
    setSelectionNotice("");
    setRemoved(null);
    setSettled(null);
    if (wantedID === null) return;
    const next = new URLSearchParams(params);
    next.delete("machine_id");
    setParams(next, { replace: true });
  }

  // Mở mục Chờ xác nhận, chỉ của Máy machineID nếu có. Lời báo của thao tác vừa rồi đã được đọc: để lại thì lúc quay về nó hiện
  // lại và giành tiêu điểm.
  function openReview(machineID?: string) {
    setRemoved(null);
    setSettled(null);
    setReview({ machineID });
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
    const views = ["list", "detail", "commands", "last-ingest", "group-policy", "quarantine", "file-exceptions"];
    await Promise.all([
      queryClient.refetchQueries({
        queryKey: ["machines"], type: "active", predicate: ({ queryKey: [, view] }) => views.includes(String(view)),
      }, { cancelRefetch: false }),
      // Nhóm vừa tạo hoặc đổi tên ở trang khác thì tên của nó cũng phải mới.
      queryClient.refetchQueries({ queryKey: groupTreeKey, type: "active" }, { cancelRefetch: false }),
    ]);
  }

  // Bộ lọc mới bắt đầu từ trang đầu. Ngăn cũ đóng rồi mới đọc kết quả mới.
  function changeFilters(next: Filters) {
    setTyped({ q: next.q, connection: next.connection, lifecycle: next.lifecycle });
    if (next.q.trim() === q && filterNames.every((name) => name === "q" || next[name] === filters[name])) return;
    setPickedID("");
    setKeptID("");
    setSelectionNotice("");
    setRemoved(null);
    setSettled(null);
    const address = new URLSearchParams(params);
    address.delete("machine_id");
    for (const name of addressFilters) {
      if (next[name]) address.set(name, next[name]);
      else address.delete(name);
    }
    // replace như lúc mở ngăn: đổi vài ô lọc rồi bấm quay lại thì về trang trước đó, không phải đi qua từng ô.
    if (address.toString() !== params.toString()) setParams(address, { replace: true });
    tableRegion.current?.scrollTo(0, 0);
  }

  // Ghi lại dòng đang mở để cả nút đóng và Escape cùng trả tiêu điểm về đó.
  function closeDetail() {
    restoreFocus.current = rowControl("button", panelID);
    openMachine("");
  }

  // Đóng hộp thoại đang mở của trang. Trình duyệt trả tiêu điểm về nút đã mở hộp; nút đó đã mất hoặc đã tắt thì đưa
  // về bảng. flushSync gỡ hộp trước, vì khi hộp còn mở thì bảng chưa nhận được tiêu điểm.
  function closeDialog() {
    flushSync(() => {
      setScanning(null);
      setRestoring(null);
      setRemoving(null);
      setActing(null);
      setMoving(null);
    });
    if (document.activeElement === document.body) tableRegion.current?.focus({ preventScroll: true });
  }

  // Nhận lời báo của lần huỷ đăng ký hoặc cấp lại bí mật vừa xong. Máy đã huỷ thì giữ ngăn mở và thôi đánh dấu: không ra lệnh hay
  // chuyển nhóm được nữa.
  function settle({ action, machineID }: LifecycleTarget, notice: LifecycleNotice) {
    closeDialog();
    setSettled(notice);
    if (action !== "unenroll") return;
    setKeptID(machineID);
    setMarked((before) => new Map([...before].filter(([id]) => id !== machineID)));
  }

  // Đánh dấu hoặc bỏ đánh dấu các Máy trong machines.
  function mark(machines: CurrentMachine[], checked: boolean) {
    const next = new Map(marked);
    for (const machine of machines) {
      if (checked) next.set(machine.machine_id, markedMachine(machine));
      else next.delete(machine.machine_id);
    }
    setMarked(next);
  }

  // Các Máy đã đánh dấu, cho hộp thoại sắp mở. Máy đang hiện thì lấy bản cài và nhóm mới nhất: Máy có thể vừa cài lại Agent
  // hoặc vừa sang nhóm khác. Ghi lại luôn vào danh sách đánh dấu, để kết quả theo bản cài khớp được với nó.
  function markedNow(): MachineToMove[] {
    const shown = new Map(markable.map((machine) => [machine.machine_id, markedMachine(machine)]));
    const next = new Map([...marked].map(([id, machine]) => [id, shown.get(id) ?? machine]));
    setMarked(next);
    return [...next.values()];
  }

  // Nhận kết quả từng Máy của một lần chuyển nhóm. Ghi nhóm mới vào bảng ngay, trước khi hộp thoại cho tải lại danh sách:
  // tải lại có thể lỗi, mà markedNow lấy nhóm từ bảng nên lần chuyển tiếp sẽ gửi nhóm cũ và lại bị từ chối. Giữ giờ cập
  // nhật của lần đọc trước, vì đây không phải một lần đọc danh sách.
  function applyMoved(items: MovedMachine[]) {
    setMarked((before) => stillMarked(before, items));
    const groupIDs = new Map(items.map(({ agent_id, group_id }) => [agent_id, group_id]));
    queryClient.setQueriesData<InfiniteData<z.infer<typeof machineListSchema>>>({ queryKey: ["machines", "list"] }, (data) => data && {
      ...data,
      pages: data.pages.map((page) => ({
        ...page, items: page.items.map((machine) => ({ ...machine, group_id: groupIDs.get(machine.agent_id ?? "") ?? machine.group_id })),
      })),
    }, { updatedAt: list.dataUpdatedAt });
  }

  function clearMarked() {
    setMarked(new Map());
    tableRegion.current?.focus({ preventScroll: true }); // Nút Bỏ chọn vừa biến mất.
  }

  const markedShown = markable.filter(({ machine_id }) => marked.has(machine_id)).length;
  const filtered = Boolean(q) || filterNames.some((name) => name !== "q" && filters[name]);
  const lastUpdated = list.dataUpdatedAt ? new Date(list.dataUpdatedAt).toISOString() : null;
  return <section aria-labelledby="page-heading" onClick={signalActivity} onChangeCapture={signalActivity} onFocus={(event) => {
    const { localName, dataset } = event.target as HTMLElement;
    focusedRow.current = dataset.machineId ? rowControl(localName, dataset.machineId) : null;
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
        <button ref={reviewTab} type="button" aria-pressed={reviewing} onClick={() => openReview()}
          className="border-b-2 border-transparent px-0.5 pb-2.5 text-sm font-semibold aria-pressed:border-primary aria-pressed:text-primary">Chờ xác nhận</button>
      </> : <span className="inline-block border-b-2 border-primary px-0.5 pb-2.5 text-sm font-semibold text-primary">Danh sách Máy</span>}
    </nav>
    {reviewing && <EnrollmentRequests key={review.machineID ?? "all"} machineID={review.machineID}
      onDecided={(machineID, decision) => {
        if (decision === "approve") openMachine(machineID);
        setReview(null);
      }} />}
    <div hidden={reviewing} className="mt-4 grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-[minmax(12rem,2fr)_minmax(0,1.7fr)_repeat(5,minmax(0,1.2fr))]">
      <FormField id="machine-search" label="Tìm Máy">
        <div className="relative">
          <Search aria-hidden="true" className="pointer-events-none absolute top-3 left-3 size-4 text-muted-foreground" />
          <Input id="machine-search" type="search" className="pl-9" placeholder="Tên hoặc ID Máy" value={filters.q}
            onChange={(event) => changeFilters({ ...filters, q: event.target.value })} />
        </div>
      </FormField>
      <GroupSelect id="machine-group" filterBy="current" value={filters.group_id}
        onChange={(event) => changeFilters({ ...filters, group_id: event.target.value })} />
      <FormField id="machine-connection" label="Kết nối">
        <select id="machine-connection" className={selectClass} disabled={viewingEnded} value={filters.connection}
          onChange={(event) => changeFilters({ ...filters, connection: event.target.value })}>
          <option value="">Tất cả kết nối</option>
          {Object.entries(connectionLabels).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </FormField>
      <FormField id="machine-lifecycle" label="Vòng đời Agent">
        <select id="machine-lifecycle" className={selectClass} value={filters.lifecycle}
          onChange={(event) => changeFilters({ ...filters, lifecycle: event.target.value, ...(event.target.value === endedLifecycle && noCurrentFilters) })}>
          <option value="">Đang quản lý</option>
          {currentLifecycles.map((id) => <option key={id} value={id}>{lifecycleLabels[id]}</option>)}
          <option value={endedLifecycle}>Đã kết thúc</option>
        </select>
      </FormField>
      <div className="space-y-1">
        <FormField id="machine-policy" label="Policy">
          <select id="machine-policy" className={selectClass} disabled={viewingEnded} value={filters.policy_state}
            onChange={(event) => changeFilters({ ...filters, policy_state: event.target.value })}>
            <option value="">Tất cả trạng thái</option>
            {filters.policy_state && !(filters.policy_state in policyStateLabels) && <option value={filters.policy_state}>{filters.policy_state}</option>}
            {Object.entries(policyStateLabels).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
          </select>
        </FormField>
        <label className="flex min-h-8 items-center gap-2 text-sm">
          <input type="checkbox" disabled={viewingEnded} checked={filters.policy_slow !== ""}
            onChange={(event) => changeFilters({ ...filters, policy_slow: event.target.checked ? "true" : "" })} />
          Chỉ Máy chậm
        </label>
      </div>
      <FormField id="machine-protection" label="Lớp bảo vệ">
        <select id="machine-protection" className={selectClass} disabled={viewingEnded} value={filters.protection_state}
          onChange={(event) => changeFilters({ ...filters, protection_state: event.target.value })}>
          <option value="">Tất cả trạng thái</option>
          {filters.protection_state && !(filters.protection_state in protectionFilterLabels) && <option value={filters.protection_state}>{filters.protection_state}</option>}
          {Object.entries(protectionFilterLabels).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </FormField>
      <FormField id="machine-upgrade" label="Nâng cấp">
        <select id="machine-upgrade" className={selectClass} disabled={viewingEnded} value={filters.upgrade_state}
          onChange={(event) => changeFilters({ ...filters, upgrade_state: event.target.value })}>
          <option value="">Tất cả trạng thái</option>
          {filters.upgrade_state && !(filters.upgrade_state in upgradeStateLabels) && <option value={filters.upgrade_state}>{filters.upgrade_state}</option>}
          {Object.entries(upgradeStateLabels).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </FormField>
      <FormField id="machine-content" label="Bộ nhận diện">
        <select id="machine-content" className={selectClass} disabled={viewingEnded} value={filters.content_state}
          onChange={(event) => changeFilters({ ...filters, content_state: event.target.value })}>
          <option value="">Tất cả trạng thái</option>
          {filters.content_state && !(filters.content_state in contentStateLabels) && <option value={filters.content_state}>{filters.content_state}</option>}
          {Object.entries(contentStateLabels).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </FormField>
    </div>
    <div hidden={reviewing} className={`mt-4 grid items-start gap-4 ${panelID ? "lg:grid-cols-[minmax(0,1fr)_minmax(21rem,27rem)]" : ""}`}>
      <div className="min-w-0">
        {activityError && <div className="mb-2"><FormAlert>{activityError}</FormAlert></div>}
        {wantedID !== null && !linkedID && <div className="mb-2"><FormAlert>Mã Máy trên địa chỉ không hợp lệ.</FormAlert></div>}
        {selectionNotice && <p role="status" className="mb-2 text-sm text-muted-foreground">{selectionNotice}</p>}
        {/* Ngăn chi tiết đã đóng trong lúc hộp gỡ còn mở: kết quả vẫn phải có chỗ hiện. */}
        {removed && !panelID && <div className="mb-2"><ChangedNotice notice={removed} /></div>}
        {settled && !panelID && <div className="mb-2"><ChangedNotice notice={settled} /></div>}
        <div ref={tableRegion} role="region" aria-label="Danh sách Máy" tabIndex={0} className="max-h-[min(65dvh,42rem)] overflow-auto rounded-lg border border-border bg-card [overflow-anchor:none]">
          <table className="w-full min-w-[1180px] border-separate border-spacing-0 text-left text-sm">
            <caption className="sr-only">Danh sách Máy</caption>
            <thead className="sticky top-0 z-1 bg-muted text-muted-foreground">
              {table.getHeaderGroups().map((group) => <tr key={group.id}>
                {canScan && <th scope="col" className="w-10 border-b border-border px-3 py-3">
                  <input type="checkbox" aria-label="Chọn mọi Máy đang hiện" disabled={markable.length === 0}
                    checked={markable.length > 0 && markedShown === markable.length}
                    ref={(box) => { if (box) box.indeterminate = markedShown > 0 && markedShown < markable.length; }}
                    onChange={(event) => mark(markable, event.target.checked)} />
                </th>}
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
                {/* Bấm vào cả ô là đánh dấu, không mở ngăn chi tiết: ô chọn nhỏ, bấm trượt là chuyện thường. */}
                {canScan && <td className="border-border p-0" onClick={(event) => event.stopPropagation()}>
                  <label className="flex cursor-pointer px-3 py-3.5">
                    <input type="checkbox" data-machine-id={row.id} aria-label={`Chọn ${machineHostname(row.original.hostname)} · ID Máy ${row.id}`}
                      disabled={!hasCurrentAgent(row.original)} checked={marked.has(row.id)}
                      onChange={(event) => { if (hasCurrentAgent(row.original)) mark([row.original], event.target.checked); }} />
                  </label>
                </td>}
                {row.getVisibleCells().map((cell) => <td key={cell.id} className="border-border px-3 py-2.5 wrap-anywhere">
                  {flexRender(cell.column.columnDef.cell, cell.getContext())}
                </td>)}
              </tr>)}
              {rows.length === 0 && <tr><td colSpan={columns.length + (canScan ? 1 : 0)} className="p-0">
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
        {/* Dính đáy màn hình để thấy bộ đếm khi đang cuộn danh sách dài. Lời đếm chỉ đọc khi số Máy đổi. */}
        {canScan && marked.size > 0 && <div role="region" aria-label="Máy đã chọn"
          className="sticky bottom-0 z-2 mt-2 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-card px-4 py-3 shadow-md">
          <p role="status" className="text-sm font-semibold">Đã chọn {marked.size.toLocaleString("vi-VN")} Máy</p>
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" onClick={clearMarked}>Bỏ chọn</Button>
            {canMove && <Button variant="outline" onClick={() => setMoving(markedNow())}><FolderInput aria-hidden="true" />Chuyển nhóm</Button>}
            {canScan && <Button onClick={() => setScanning(markedNow())}><ScanSearch aria-hidden="true" />Quét ngay</Button>}
          </div>
        </div>}
      </div>
      {panelID && !reviewing && <MachinePanel machineID={panelID} hostname={selected?.hostname} groups={groups} onClose={closeDetail}
        onScan={(machine) => setScanning([machine])} onRestore={setRestoring} removed={removed} onRemove={(target) => {
          setRemoved(null);
          setRemoving(target);
        }} settled={settled} onLifecycle={(target) => {
          setSettled(null);
          setActing(target);
        }} onRefresh={refresh} activityError={activityError}
        onReview={canReview ? () => openReview(panelID) : undefined} />}
    </div>
    {scanning && <ScanDialog machines={scanning} onClose={closeDialog} />}
    {restoring && <RestoreDialog target={restoring} onClose={closeDialog} />}
    {removing && <RemoveExceptionDialog target={removing} onClose={closeDialog} onDone={(notice) => {
      closeDialog();
      setRemoved(notice);
    }} />}
    {acting && <LifecycleDialog target={acting} onClose={closeDialog} onDone={(notice) => settle(acting, notice)} onReview={() => {
      const { machineID } = acting;
      closeDialog();
      openReview(machineID);
    }} />}
    {moving && <MoveDialog machines={moving} onClose={closeDialog} onMoved={applyMoved} />}
  </section>;
}
