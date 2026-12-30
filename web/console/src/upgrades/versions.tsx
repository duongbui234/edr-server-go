import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { TriangleAlert } from "lucide-react";
import { useId, useState } from "react";
import { Link } from "react-router";
import { apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormNotice } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { refName } from "../groups/ref-name";
import { machineHostname, shortMoment, upgradeFailureText, upgradeRetryError } from "../machines/contracts";
import {
  haltText, outsideScopeText, resumeErrorText, resumeText, versionFailuresSchema, type VersionFailure, type VersionUpgrade,
} from "./contracts";

const number = new Intl.NumberFormat("vi-VN");
const dateTime = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "short" });

// Nhãn "Đang ngừng" của một phiên bản. Chữ đã đủ nghĩa nên icon ẩn với trình đọc màn hình.
export function HaltedBadge() {
  return <span className="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-xs font-semibold whitespace-nowrap">
    <TriangleAlert aria-hidden="true" className="size-3.5 shrink-0 text-amber-600" />Đang ngừng</span>;
}

// Số Máy đã lên đích và đang lỗi của một phiên bản, cho hai cột của bảng. "—" khi chưa đọc được tình hình nâng cấp.
export function upgradeCountCells(row: VersionUpgrade | undefined): [string, string] {
  if (!row) return ["—", "—"];
  return [number.format(row.counts?.on_target ?? 0), number.format(row.counts?.failed ?? 0)];
}

// Bảng các phiên bản Agent khi kho gói chưa đọc được (06.21 mục 15): Update Service dừng thì phần nâng cấp vẫn chạy, vì dữ
// liệu nằm ở Agent Management.
export function VersionUpgradeTable({ versions, reload }: {
  versions: VersionUpgrade[]; // Cao nhất trước.
  reload: () => Promise<unknown>; // Đọc lại GET /agent-versions.
}) {
  const headingId = useId();
  const [open, setOpen] = useState<string | null>(null); // Phiên bản đang xem.
  const viewed = versions.find((item) => item.version === open);
  return <section aria-labelledby={headingId} className="grid gap-3 rounded-lg border border-border bg-card p-4">
    <h2 id={headingId} className="font-semibold">Nâng cấp Agent</h2>
    {versions.length === 0 ? <p className="text-sm text-muted-foreground">Chưa có phiên bản Agent nào.</p>
      : <DetailTable label="Tình hình nâng cấp theo phiên bản" columns={["Phiên bản", "Đã lên", "Lỗi", "Tình trạng", "Thao tác"]}
        rows={versions.map((item) => ({
          key: item.version,
          cells: [
            item.version, ...upgradeCountCells(item),
            <>{item.halt && <HaltedBadge />}{!item.available && <span className="block">không còn trong kho</span>}
              {!item.halt && item.available && "—"}</>,
            <Button variant="outline" aria-label={`Xem nâng cấp ${item.version}`} onClick={() => setOpen(item.version)}>Xem</Button>,
          ],
        }))} />}
    {viewed && <VersionDialog row={viewed} reload={reload} onClose={() => setOpen(null)} />}
  </section>;
}

// Hộp thoại chỉ có phần nâng cấp, cho phiên bản không còn gói trong kho và cho bảng dự phòng.
export function VersionDialog({ row, reload, onClose }: { row: VersionUpgrade; reload: () => Promise<unknown>; onClose: () => void }) {
  const headingId = useId();
  return <ModalDialog labelledBy={headingId} busy={false} onClose={onClose} className="w-full max-w-4xl">
    <h2 id={headingId} className="mb-3 text-base font-bold wrap-anywhere">Gói Agent {row.version}</h2>
    {!row.available && <p className="mb-3 text-sm">Gói này không còn trong kho.</p>}
    <VersionUpgradePanel row={row} reload={reload} />
    <Button variant="outline" className="mt-4" onClick={onClose}>Đóng</Button>
  </ModalDialog>;
}

// Tình hình nâng cấp của một phiên bản: số Máy, dải báo đang ngừng kèm nút Cho chạy tiếp, và danh sách Máy lỗi.
export function VersionUpgradePanel({ row, reload }: {
  row: VersionUpgrade; // Theo lần đọc GET /agent-versions gần nhất.
  reload: () => Promise<unknown>; // Đọc lại sau khi cho chạy tiếp hay thử lại.
}) {
  const { session } = useAuth();
  const headingId = useId();
  const [resuming, setResuming] = useState(false); // Hộp xác nhận đang mở.
  const [notice, setNotice] = useState(""); // Kết quả của thao tác vừa rồi.
  const { version, counts, halt, groups } = row;
  const total = counts ? counts.on_target + counts.waiting + counts.downloading + counts.restarting + counts.failed + counts.higher
    + counts.unsupported : 0;
  // Server còn đòi phạm vi toàn bộ: Administrator chỉ được cấp vài nhóm vẫn thấy nút, và hộp nói vì sao bị từ chối.
  const canResume = session?.role === "administrator";
  return <section aria-labelledby={headingId} className="grid gap-3 text-sm">
    <h3 id={headingId} className="font-semibold">Nâng cấp lên {version}</h3>
    <p>Đích của {number.format(groups)} nhóm. {counts ? `${number.format(counts.on_target)}/${number.format(total)} Máy đã lên, `
      + `${number.format(counts.failed)} Máy lỗi.` : "Chưa Máy nào."} Trong 24 giờ: {number.format(row.recent_failed)} trên{" "}
      {number.format(row.recent_tried)} Máy có kết quả bị lỗi.</p>
    {halt && <div className="flex flex-wrap items-start gap-3 rounded-lg border border-amber-600/40 bg-amber-500/10 px-3 py-2.5">
      <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-amber-600" />
      <p className="min-w-0 flex-1 basis-64">{haltText(version, halt, new Date())}</p>
      {canResume && <Button variant="outline" onClick={() => { setNotice(""); setResuming(true); }}>Cho chạy tiếp</Button>}
    </div>}
    {!halt && row.resumed_at && <p className="text-muted-foreground">
      {row.resumed_by_name ?? "Một Administrator"} đã cho chạy tiếp lúc {shortMoment(row.resumed_at, new Date())}.</p>}
    {notice && <FormNotice>{notice}</FormNotice>}
    <Failures version={version} reload={reload} onDone={setNotice} />
    {resuming && halt && <ResumeDialog version={version} haltID={halt.halt_id} failed={counts?.failed ?? 0}
      onClose={() => setResuming(false)} onRefused={reload}
      onDone={() => { setResuming(false); setNotice(`Đã cho ${version} chạy tiếp.`); void reload(); }} />}
  </section>;
}

// Hộp xác nhận cho một phiên bản đang ngừng chạy tiếp (06.21 mục 9.3). haltID là lần ngừng đang xem, để không mở nhầm một lần
// ngừng sau.
function ResumeDialog({ version, haltID, failed, onDone, onRefused, onClose }: {
  version: string;
  haltID: string;
  failed: number; // Số Máy đang lỗi ở phiên bản này.
  onDone: () => void;
  onRefused: () => Promise<unknown>; // Đọc lại khi bị từ chối: trang đang hiện điều đã cũ.
  onClose: () => void;
}) {
  const { request } = useAuth();
  const headingId = useId(), warningId = useId();
  const resume = useMutation({
    mutationFn: () => request(`/agent-versions/${version}/resume`, { method: "POST", body: { halt_id: haltID } }),
    onSuccess: onDone,
    onError: () => void onRefused(),
  });
  return <ModalDialog labelledBy={headingId} describedBy={warningId} busy={resume.isPending} onClose={onClose} className="w-full max-w-md">
    <h2 id={headingId} className="text-base font-semibold">Cho {version} chạy tiếp?</h2>
    <p id={warningId} className="mt-3 text-sm">{resumeText(failed)}</p>
    {resume.isError && <div className="mt-3"><FormAlert>{resumeErrorText(resume.error)}</FormAlert></div>}
    <div className="mt-4 flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={resume.isPending} onClick={onClose}>Chưa</Button>
      <Button disabled={resume.isPending} onClick={() => resume.mutate()}>{resume.isPending ? "Đang gửi…" : "Cho chạy tiếp"}</Button>
    </div>
  </ModalDialog>;
}

// Danh sách Máy đang lỗi ở một phiên bản, đọc từng trang, mới nhất trước.
function Failures({ version, reload, onDone }: {
  version: string;
  reload: () => Promise<unknown>; // Đọc lại số Máy của trang sau khi thử lại.
  onDone: (notice: string) => void; // Lời báo sau khi thử lại được; dòng của Máy đã rời danh sách nên nói ở ngoài.
}) {
  const { request, session } = useAuth();
  const queryClient = useQueryClient();
  const headingId = useId();
  const failures = useInfiniteQuery({
    queryKey: ["version-failures", version],
    queryFn: async ({ pageParam, signal }) => {
      const query = pageParam ? `?${new URLSearchParams({ cursor: pageParam })}` : "";
      return versionFailuresSchema.parse(await request<unknown>(`/agent-versions/${version}/failures${query}`, { signal }));
    },
    initialPageParam: "",
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
  const retry = useMutation({
    mutationFn: (machine: VersionFailure) => request(`/machines/${machine.machine_id}/agents/${machine.agent_id}/retry-upgrade`,
      { method: "POST", body: { version } }),
    onSuccess: (_, machine) => onDone(`Đã cho ${machineHostname(machine.hostname)} thử lại ${version}. Máy tải lại khi online.`),
    // Được hay không đều đọc lại: bị từ chối nghĩa là danh sách đang hiện điều đã cũ.
    onSettled: () => Promise.all([queryClient.invalidateQueries({ queryKey: ["version-failures", version] }), reload()]),
  });
  const items = failures.data?.pages.flatMap((page) => page.items) ?? [];
  const outside = failures.data?.pages[0]?.outside_scope ?? 0;
  const canRetry = session?.role === "administrator";
  return <section aria-labelledby={headingId} className="grid gap-2">
    <h4 id={headingId} className="font-semibold">Máy lỗi</h4>
    {failures.isPending && <p role="status">Đang tải danh sách Máy lỗi…</p>}
    {failures.isError && <div className="grid justify-items-start gap-2">
      <FormAlert>Chưa đọc được danh sách Máy lỗi. {apiErrorMessage(failures.error)}</FormAlert>
      <Button variant="outline" onClick={() => void failures.refetch()}>Thử lại danh sách Máy lỗi</Button>
    </div>}
    {retry.isError && <FormAlert>{upgradeRetryError(retry.error)}</FormAlert>}
    {failures.isSuccess && items.length === 0 && outside === 0 && <p>Chưa Máy nào lỗi ở bản này.</p>}
    {items.length > 0 && <DetailTable label={`Máy lỗi ở ${version}`}
      columns={["Máy", "Nhóm", "Từ bản", "Lý do", "Agent giải thích", "Lỗi lúc", ...(canRetry ? ["Thao tác"] : [])]}
      rows={items.map((item) => ({
        key: item.agent_id,
        cells: [
          <Link className="text-primary underline" to={`/machines?${new URLSearchParams({ machine_id: item.machine_id })}`}>
            {machineHostname(item.hostname)}</Link>,
          item.group ? refName(item.group) : "—", item.from_version ?? "Chưa biết", upgradeFailureText(item.reason),
          // Lời của Agent là dữ liệu không tin được, chỉ hiện như chữ thường.
          <span className="whitespace-pre-line">{item.detail ?? "—"}</span>,
          <time dateTime={item.failed_at}>{dateTime.format(new Date(item.failed_at))}</time>,
          ...(canRetry ? [item.retryable
            ? <Button variant="outline" disabled={retry.isPending} onClick={() => { onDone(""); retry.mutate(item); }}>
              Thử lại<span className="sr-only"> nâng cấp {machineHostname(item.hostname)} lên {version}</span></Button>
            : "—"] : []),
        ],
      }))} />}
    {failures.hasNextPage && <Button variant="outline" className="justify-self-start" aria-busy={failures.isFetchingNextPage}
      onClick={() => void failures.fetchNextPage()}>Xem thêm Máy lỗi</Button>}
    {outside > 0 && <p className="text-muted-foreground">
      {items.length > 0 ? outsideScopeText(outside) : `${number.format(outside)} Máy lỗi ngoài phạm vi của bạn`}.</p>}
  </section>;
}
