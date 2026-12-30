import { zodResolver } from "@hookform/resolvers/zod";
import { useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useState, type ReactNode } from "react";
import { useForm } from "react-hook-form";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import {
  groupName, heldCauseText, markedBadText, noTrialGroupText, numberText, releaseActions, releasePageSchema, releaseProblemText, releaseReasonSchema, rolloutLines,
  rolloutSchema, versionStateText, type ContentRelease, type ContentRollout, type LoadFilter,
} from "./content-contracts";
import { ContinueDialog, DropDialog, HeldBanner } from "./content-held";
import { OperateButtons, ReturnDialog } from "./content-operate";
import { TrialDialog } from "./content-trial-dialog";
import { ContentHistoryDialog } from "./content-history";
import { packageUsesText, uploadPackageText, type StoredPackage } from "./contracts";

// Phần phát hành của bảng Bộ nhận diện (06.20 mục 33): khối tình hình trên bảng, ba cột và các nút của mỗi dòng, hộp xác nhận.

const rolloutKey = ["content-rollout"];
const releasesKey = ["content-releases"];

// Đang có Máy chưa lên bản thì đọc lại dày để thấy số tiến; đủ rồi thì thưa.
function rolloutInterval(rollout: ContentRollout | undefined): number {
  const moving = [rollout?.trial, rollout?.released].some((release) => release && release.loaded < release.machines);
  return moving ? 10_000 : 60_000;
}

// Hộp đang mở: hỏi trước khi phát hành (now là Phát hành ngay), lịch sử của một phiên bản (kèm lần và bộ lọc Máy mở sẵn),
// chọn nhóm thử, một trong hai nút của bản bị giữ, hoặc Quay lại bản trước.
type Open = { kind: "release"; version: string; now: boolean } | { kind: "history"; version: string; machines?: { releaseID: string; filter: LoadFilter } }
  | { kind: "trial" } | { kind: "continue" } | { kind: "drop" }
  | { kind: "return" } | null;

// Tên đầy đủ của một bản bộ nhận diện, như cột Tên của bảng.
const contentName = (version: string) => uploadPackageText({ kind: "content", name: "", version });

// Trạng thái phát hành của bảng Bộ nhận diện. enabled sai với bảng của loại gói khác: không hỏi server và không thêm gì.
//
//   canWrite: người xem là Administrator, nên có nút. Hai vai trò kia thấy mọi con số, không thấy nút.
//   onDone:   một lần phát hành đã được nhận; nhận câu báo cho trang.
export function useContentRollout(enabled: boolean, canWrite: boolean, onDone: (message: string) => void) {
  const { request } = useAuth();
  const client = useQueryClient();
  const [open, setOpen] = useState<Open>(null);
  const rollout = useQuery({
    queryKey: rolloutKey,
    enabled,
    queryFn: async ({ signal }) => rolloutSchema.parse(await request<unknown>("/content-rollout", { signal })),
    refetchInterval: ({ state: { data } }) => rolloutInterval(data),
  });
  // Lịch sử chỉ đổi khi tình hình đổi, nên khoá theo revision thay vì hỏi theo nhịp.
  const releases = useInfiniteQuery({
    queryKey: [...releasesKey, rollout.data?.revision ?? 0],
    enabled: enabled && rollout.isSuccess,
    initialPageParam: null as string | null,
    queryFn: async ({ pageParam, signal }) => releasePageSchema.parse(await request<unknown>(
      `/content-releases?limit=100${pageParam ? `&cursor=${encodeURIComponent(pageParam)}` : ""}`, { signal })),
    getNextPageParam: (page) => page.next_cursor,
  });
  const history = releases.data?.pages.flatMap((page) => page.items) ?? [];
  const data = rollout.data;

  // Ba ô của một dòng: trạng thái, số Máy đã nạp, số Máy lỗi. Chưa đọc được tình hình thì vẫn nói gói đang được dùng vào việc gì.
  function cells(item: StoredPackage): ReactNode[] {
    if (!data) return [packageUsesText(item), "—", "—"];
    const release = [data.trial, data.released, data.previous].find((candidate) => candidate?.version === item.version);
    // Bản trước thường không được giao cho Máy nào, nên "0 trên 0" ở dòng của nó chỉ gây hiểu lầm.
    const counted = release && (release.stage !== "previous" || release.machines > 0);
    return [
      versionStateText(item.version, data, history),
      counted ? `${numberText(release.loaded)}/${numberText(release.machines)}` : "—",
      counted ? numberText(release.failed) : "—",
    ];
  }

  function actions(item: StoredPackage): ReactNode {
    if (!data) return null;
    const name = uploadPackageText(item);
    const can = releaseActions(item, data);
    return <>
      {canWrite && can.release && <Button aria-label={`Phát hành ${name}`} onClick={() => setOpen({ kind: "release", version: item.version, now: false })}>Phát hành</Button>}
      {canWrite && can.releaseNow && <Button variant="outline" aria-label={`Phát hành ngay ${name}`}
        onClick={() => setOpen({ kind: "release", version: item.version, now: true })}>Phát hành ngay</Button>}
      {history.some((release) => release.version === item.version) && <Button variant="outline" aria-label={`Lịch sử phát hành ${name}`}
        onClick={() => setOpen({ kind: "history", version: item.version })}>Lịch sử</Button>}
    </>;
  }

  function showMachines(release: ContentRelease, filter: LoadFilter) {
    setOpen({ kind: "history", version: release.version, machines: { releaseID: release.release_id, filter } });
  }

  // Khối tình hình đứng trên bảng, cả khi kho chưa có bộ nhận diện nào.
  const status = !enabled ? null : <div className="grid gap-1 text-sm">
    {rollout.isPending && <p role="status">Đang tải tình hình phát hành…</p>}
    {rollout.isError && <div className="grid justify-items-start gap-2">
      <FormAlert>Chưa đọc được tình hình phát hành bộ nhận diện. {apiErrorMessage(rollout.error)}</FormAlert>
      <Button variant="outline" aria-busy={rollout.isFetching} onClick={() => void rollout.refetch()}>Thử lại tình hình phát hành</Button>
    </div>}
    {data && rolloutLines(data, new Date()).map((line) => <p key={line}>{line}</p>)}
    {data?.trial?.held_at && <HeldBanner trial={data.trial} canWrite={canWrite}
      onMachines={(filter) => showMachines(data.trial!, filter)} onContinue={() => setOpen({ kind: "continue" })}
      onDrop={() => setOpen({ kind: "drop" })} onReleaseNow={() => setOpen({ kind: "release", version: data.trial!.version, now: true })} />}
    {data && canWrite && <OperateButtons rollout={data} reload={() => rollout.refetch()} onDone={onDone} onReturn={() => setOpen({ kind: "return" })} />}
    {data && canWrite && <div>
      <Button variant="outline" onClick={() => setOpen({ kind: "trial" })}>{data.trial_group ? "Đổi nhóm thử" : "Chọn nhóm thử"}</Button>
    </div>}
  </div>;

  const reload = async () => (await rollout.refetch()).data;
  const decided = (message: string) => { setOpen(null); onDone(message); };
  const dialogs = <>
    {open?.kind === "trial" && data && <TrialDialog rollout={data} onClose={() => setOpen(null)}
      reload={reload}
      onSaved={(after) => {
        client.setQueryData(rolloutKey, after);
        setOpen(null);
        onDone(after.trial_group ? "Đã lưu nhóm thử cho lần phát hành kế tiếp." : "Đã bỏ nhóm thử. Bản mới sẽ ra thẳng mọi Máy.");
      }} />}
    {open?.kind === "continue" && data?.trial && <ContinueDialog rollout={data} reload={reload} onDone={decided} onClose={() => setOpen(null)}
      onMachines={(filter) => showMachines(data.trial!, filter)} />}
    {open?.kind === "drop" && data?.trial && <DropDialog rollout={data} reload={reload} onDone={decided} onClose={() => setOpen(null)} />}
    {open?.kind === "return" && data?.released && data.previous && <ReturnDialog rollout={data} reload={reload} onDone={decided}
      onClose={() => setOpen(null)} onQuarantined={() => showMachines(data.released!, "quarantined")} />}
    {open?.kind === "release" && data && <ReleaseDialog version={open.version} now={open.now} rollout={data} history={history}
      reload={async () => { await Promise.all([rollout.refetch(), releases.refetch()]); }}
      onClose={() => setOpen(null)} onDone={(message) => { setOpen(null); onDone(message); }} />}
    {open?.kind === "history" && <ContentHistoryDialog version={open.version} name={contentName(open.version)} initial={open.machines}
      releases={history.filter((release) => release.version === open.version)}
      more={releases.hasNextPage ? () => void releases.fetchNextPage() : undefined} onClose={() => setOpen(null)} />}
  </>;

  return { columns: ["Trạng thái", "Đã nạp", "Lỗi"], cells, actions, status, dialogs };
}

// Hộp xác nhận của hai nút phát hành (06.20 mục 27.1 và 33). Lần bấm mang revision đang hiện; server trả ROLLOUT_CHANGED nếu tình
// hình đã đổi, hộp đọc lại và người bấm xem rồi bấm tiếp.
function ReleaseDialog({ version, now, rollout, history, reload, onDone, onClose }: {
  version: string; // Phiên bản người dùng chọn.
  now: boolean; // Phát hành ngay: ra mọi Máy, bắt buộc ghi lý do.
  rollout: ContentRollout;
  history: ContentRelease[]; // Để nói vì sao bản này từng bị đánh dấu lỗi.
  reload: () => Promise<void>; // Đọc lại tình hình và lịch sử.
  onDone: (message: string) => void;
  onClose: () => void;
}) {
  const { request } = useAuth();
  const client = useQueryClient();
  const headingId = useId(), warningId = useId(), reasonId = useId();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [confirmBad, setConfirmBad] = useState(false); // Server nói bản này từng bị đánh dấu lỗi, người bấm chưa trả lời.
  const { register, handleSubmit, formState: { errors } } = useForm({ resolver: zodResolver(releaseReasonSchema), defaultValues: { reason: "" } });
  const name = contentName(version);
  const held = rollout.trial?.version === version && rollout.trial.held_at !== null ? rollout.trial : null;
  const title = now ? `Phát hành ngay ${name}?` : `Phát hành ${name}?`;
  const warning = now
    ? held ? `Bản này đang bị giữ lại vì ${heldCauseText(held)}. Phát hành ngay đưa nó tới mọi Máy.` : "Bản này chưa qua nhóm thử. Phát hành ngay đưa nó tới mọi Máy."
    : rollout.trial_group
      ? `Bản này vào nhóm thử ${groupName(rollout.trial_group)}, ${numberText(rollout.trial_group_machines)} Máy. Ổn thì tự ra mọi Máy sau ${rollout.trial_hours} giờ, tính từ lúc Máy đầu tiên nạp xong.`
      : noTrialGroupText;

  async function send(reason?: string) {
    setBusy(true);
    setProblem("");
    try {
      const after = rolloutSchema.parse(await request<unknown>(now ? "/content-rollout/release-now" : "/content-rollout/release", {
        method: "POST",
        body: { version, revision: rollout.revision, confirm_bad: confirmBad, ...(reason !== undefined && { reason }) },
      }));
      client.setQueryData(rolloutKey, after); // Bảng đổi ngay, không chờ lượt đọc lại.
      void client.invalidateQueries({ queryKey: releasesKey });
      void client.invalidateQueries({ queryKey: ["packages"] }); // Cột Tình trạng và nút Xoá theo việc gói đang được dùng.
      onDone(after.trial?.version === version ? `Đã đưa ${name} vào nhóm thử.` : `Đã phát hành ${name} tới mọi Máy.`);
    } catch (error) {
      await reload();
      if (error instanceof ApiError && error.code === "RELEASE_MARKED_BAD") setConfirmBad(true);
      else setProblem(releaseProblemText(error));
      setBusy(false);
    }
  }

  const buttons = <div className="flex flex-wrap justify-end gap-2">
    <Button variant="outline" disabled={busy} onClick={onClose}>Thôi</Button>
    <Button type={now ? "submit" : "button"} disabled={busy} onClick={now ? undefined : () => void send()}>
      {busy ? "Đang gửi…" : confirmBad ? "Vẫn phát hành" : now ? "Phát hành ngay" : "Phát hành"}
    </Button>
  </div>;
  const notices = <>
    {confirmBad && <FormAlert>{markedBadText(version, history, new Date())}</FormAlert>}
    {problem && <FormAlert>{problem}</FormAlert>}
  </>;

  return <ModalDialog labelledBy={headingId} describedBy={warningId} busy={busy} onClose={onClose} className="w-full max-w-md space-y-3 text-sm">
    <h2 id={headingId} className="text-base font-semibold wrap-anywhere">{title}</h2>
    <p id={warningId}>{warning}</p>
    {now ? <form noValidate className="space-y-3" aria-busy={busy} onSubmit={handleSubmit(({ reason }) => send(reason))}>
      <FormField id={reasonId} label="Lý do" error={errors.reason?.message}>
        {/* readOnly thay cho disabled: chữ đã gõ còn nguyên và ô không mất tiêu điểm trong lúc gửi. */}
        <Input id={reasonId} autoComplete="off" readOnly={busy} aria-required="true" {...register("reason")}
          aria-invalid={Boolean(errors.reason)} aria-describedby={errors.reason ? `${reasonId}-error` : `${reasonId}-hint`} />
        <p id={`${reasonId}-hint`} className="text-muted-foreground">Lý do vào nhật ký kiểm toán và lịch sử phát hành.</p>
      </FormField>
      {notices}
      {buttons}
    </form> : <>
      {notices}
      {buttons}
    </>}
  </ModalDialog>;
}
