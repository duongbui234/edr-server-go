import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField, FormNotice } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { machineTime } from "../machines/contracts";
import { useCanWriteRules } from "./access";
import {
  gapReasonLabels, rescanSchema, roughly, ruleErrorMessage, skipSchema, type Rescan, type RuleDetail, type Scan, type Skip,
} from "./contracts";
import { ruleScansKey, useRuleScans } from "./scans";

const dialogClass = "m-auto max-h-[90dvh] w-[min(92vw,28rem)] overflow-y-auto rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/45";

// Đoạn giờ ghi kho của một khoảng trống, theo giờ của máy người xem.
function range({ from, to }: Scan): string {
  return `${machineTime(from)} đến ${machineTime(to)}`;
}

// Tình trạng của một khoảng trống. stopped: luật đang không chạy nên việc quét bù nằm chờ (06.16 mục 7).
function gapState({ state, last_error }: Scan, stopped: boolean): string {
  switch (state) {
    case "waiting": return "Chờ quyết";
    case "done": return "Đã quét";
    case "skipped": return "Đã bỏ qua";
    case "lost": return "Đã mất, không quét được nữa";
    case "active":
      if (stopped) return "Chờ luật chạy lại";
      return last_error ? `Đang thử lại (${last_error})` : "Đang quét bù";
  }
}

// Ghi xong hay bị từ chối đều đọc lại danh sách việc quét và hồ sơ luật (số đoạn, thời gian chưa quét).
// Trả Promise để nút còn khoá tới khi có bản mới.
function useReload(ruleID: string) {
  const client = useQueryClient();
  return () => Promise.all([
    client.invalidateQueries({ queryKey: ruleScansKey(ruleID) }),
    client.invalidateQueries({ queryKey: ["rule", ruleID] }),
  ]);
}

// Quyết định về một khoảng trống đang chờ: scan true là quét bù, false là bỏ qua và phải có note.
function useResolveGap(ruleID: string) {
  const { request } = useAuth();
  const reload = useReload(ruleID);
  return useMutation({
    mutationFn: ({ gapID, scan, note }: { gapID: string; scan: boolean; note: string }) =>
      request<unknown>(`/scans/${gapID}/resolve`, { method: "POST", body: { scan, note } }),
    onSettled: reload,
  });
}

// Hỏi ngay sau khi luật chạy lại: có quét bù đoạn vừa tạm dừng không. Chưa trả lời ("Để sau") thì đoạn vẫn
// chờ ở mục Khoảng trống phát hiện. onClose nhận true khi đã bắt đầu quét bù.
export function BackfillOffer({ ruleID, gap, onClose }: { ruleID: string; gap: Scan; onClose: (started: boolean) => void }) {
  const resolve = useResolveGap(ruleID);
  const dialog = useRef<HTMLDialogElement>(null);
  const titleID = useId();
  const textID = useId();

  useEffect(() => {
    if (!dialog.current?.open) dialog.current?.showModal();
  }, []);

  function close(started: boolean) {
    dialog.current?.close(); // Đóng trước khi gỡ khỏi trang để trang phía sau dùng lại được ngay.
    onClose(started);
  }

  return <dialog ref={dialog} aria-labelledby={titleID} aria-describedby={textID} className={dialogClass}
    onCancel={(event) => {
      event.preventDefault(); // Escape là "Để sau"; đang gửi thì chờ xong.
      if (!resolve.isPending) close(false);
    }}>
    <h3 id={titleID} className="text-base font-semibold">Quét bù đoạn vừa tạm dừng?</h3>
    <p id={textID} className="my-3 text-sm">
      Luật chưa quét sự kiện lưu từ {range(gap)} ({roughly((Date.parse(gap.to) - Date.parse(gap.from)) / 1000)}).
      Quét bù xét đoạn này và tạo cảnh báo còn thiếu, không báo lặp thứ đã báo.
    </p>
    {resolve.isError && <FormAlert>{ruleErrorMessage(resolve.error)}</FormAlert>}
    <div className="mt-3 flex flex-wrap justify-end gap-2">
      {/* Để sau đứng đầu để nhận tiêu điểm khi hộp mở. */}
      <Button variant="outline" disabled={resolve.isPending} onClick={() => close(false)}>Để sau</Button>
      <Button disabled={resolve.isPending}
        onClick={() => resolve.mutate({ gapID: gap.scan_id, scan: true, note: "" }, { onSuccess: () => close(true) })}>
        Quét bù
      </Button>
    </div>
  </dialog>;
}

// Hộp bỏ qua một khoảng trống. Lý do bắt buộc và vào nhật ký kiểm toán. onClose nhận true khi đã bỏ qua.
function SkipDialog({ ruleID, gap, onClose }: { ruleID: string; gap: Scan; onClose: (skipped: boolean) => void }) {
  const resolve = useResolveGap(ruleID);
  const dialog = useRef<HTMLDialogElement>(null);
  const titleID = useId();
  const noteID = useId();
  const { register, handleSubmit, formState: { errors } } = useForm<Skip>({
    resolver: zodResolver(skipSchema), defaultValues: { note: "" },
  });

  useEffect(() => {
    if (!dialog.current?.open) dialog.current?.showModal();
  }, []);

  function close(skipped: boolean) {
    dialog.current?.close();
    onClose(skipped);
  }

  return <dialog ref={dialog} aria-labelledby={titleID} className={dialogClass}
    onCancel={(event) => {
      event.preventDefault();
      if (!resolve.isPending) close(false);
    }}>
    <h3 id={titleID} className="text-base font-semibold">Bỏ qua đoạn này?</h3>
    <p className="my-3 text-sm">Sự kiện lưu từ {range(gap)} sẽ không được luật này quét.</p>
    <form noValidate className="space-y-3"
      onSubmit={handleSubmit(({ note }) => resolve.mutate({ gapID: gap.scan_id, scan: false, note }, { onSuccess: () => close(true) }))}>
      <FormField id={noteID} label="Lý do bỏ qua" error={errors.note?.message}>
        <textarea id={noteID} rows={3} {...register("note")} aria-invalid={Boolean(errors.note)}
          aria-describedby={errors.note ? `${noteID}-error` : undefined}
          className="w-full rounded-[7px] border border-input bg-card px-3 py-2 text-sm" />
      </FormField>
      {resolve.isError && <FormAlert>{ruleErrorMessage(resolve.error)}</FormAlert>}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="outline" disabled={resolve.isPending} onClick={() => close(false)}>Huỷ</Button>
        <Button type="submit" disabled={resolve.isPending}>Bỏ qua đoạn</Button>
      </div>
    </form>
  </dialog>;
}

// Biểu mẫu yêu cầu quét lại một đoạn đã qua. Giờ nhập là giờ của máy người dùng, gửi đi dạng UTC. scannedTo
// là giờ luật đã quét tới: đoạn chọn phải kết thúc trước đó.
function RescanForm({ ruleID, scannedTo, onSend, onCreated }: {
  ruleID: string;
  scannedTo: string | null;
  onSend: () => void; // Báo sắp gửi, để mục dọn lời báo cũ.
  onCreated: () => void;
}) {
  const { request } = useAuth();
  const reload = useReload(ruleID);
  const fromID = useId();
  const toID = useId();
  const create = useMutation({
    mutationFn: ({ from, to }: Rescan) => request<unknown>(`/rules/${ruleID}/rescans`, {
      method: "POST", body: { from: new Date(from).toISOString(), to: new Date(to).toISOString() },
    }),
    onSettled: reload,
  });
  const { register, handleSubmit, formState: { errors } } = useForm<Rescan>({
    resolver: zodResolver(rescanSchema), defaultValues: { from: "", to: "" },
  });
  const failure = useRef<HTMLDivElement>(null);
  // Nút gửi bị khoá trong lúc chờ nên mất tiêu điểm; đưa tiêu điểm tới lời giải thích.
  useEffect(() => {
    if (create.isError) failure.current?.focus();
  }, [create.isError]);

  return <form noValidate aria-label="Quét lại một đoạn" className="space-y-2"
    onSubmit={handleSubmit((values) => {
      onSend();
      create.mutate(values, { onSuccess: onCreated });
    })}>
    <h3 className="text-sm font-semibold">Quét lại một đoạn</h3>
    <p className="text-sm text-muted-foreground">
      Chạy lại luật trên sự kiện đã lưu trong đoạn chọn. Cảnh báo đã báo không báo lại.
      {scannedTo && ` Đoạn phải kết thúc trước ${machineTime(scannedTo)}, giờ luật đã quét tới.`}
    </p>
    <div className="flex flex-wrap items-start gap-3">
      <FormField id={fromID} label="Từ" error={errors.from?.message}>
        <Input id={fromID} type="datetime-local" {...register("from")} aria-invalid={Boolean(errors.from)}
          aria-describedby={errors.from ? `${fromID}-error` : undefined} />
      </FormField>
      <FormField id={toID} label="Đến" error={errors.to?.message}>
        <Input id={toID} type="datetime-local" {...register("to")} aria-invalid={Boolean(errors.to)}
          aria-describedby={errors.to ? `${toID}-error` : undefined} />
      </FormField>
      <Button type="submit" variant="outline" className="self-end" disabled={create.isPending}>Quét lại</Button>
    </div>
    <div ref={failure} tabIndex={-1}>
      {create.isError && <FormAlert>{ruleErrorMessage(create.error)}</FormAlert>}
    </div>
  </form>;
}

// Khoảng trống phát hiện của một luật (06.16 mục 7): đoạn chưa quét, đang quét bù, đã bỏ qua hay đã mất.
// Ai xem được luật thì xem được; Administrator và SOC Analyst quyết đoạn đang chờ và yêu cầu quét lại.
export function GapSection({ rule }: { rule: RuleDetail }) {
  const canWrite = useCanWriteRules();
  const scans = useRuleScans(rule.rule_id);
  const [skipping, setSkipping] = useState<Scan>(); // Khoảng trống đang mở hộp bỏ qua.
  const [notice, setNotice] = useState<{ text: string }>(); // Đối tượng mới mỗi lần, để lại đưa tiêu điểm tới.
  const outcome = useRef<HTMLDivElement>(null);
  const titleID = useId();
  const resolve = useResolveGap(rule.rule_id);
  const running = rule.mode === "trial" || rule.mode === "alert"; // Chỉ luật đang chạy mới quét.
  const gaps = scans.data?.items.filter((s) => s.kind === "gap") ?? [];

  // Nút vừa bấm biến mất khi đoạn đổi trạng thái, nên đưa tiêu điểm tới lời báo.
  useEffect(() => {
    if (notice || resolve.isError) outcome.current?.focus();
  }, [notice, resolve.isError]);

  // Không có đoạn nào và cũng không yêu cầu quét lại được thì không có gì để hiện.
  if (!gaps.length && !(canWrite && running)) return null;

  function backfill(gap: Scan) {
    setNotice(undefined);
    resolve.mutate({ gapID: gap.scan_id, scan: true, note: "" }, { onSuccess: () => setNotice({ text: "Đã bắt đầu quét bù." }) });
  }

  const columns = ["Lý do", "Phần chưa quét", "Tình trạng", ...(canWrite ? ["Quyết định"] : [])];
  return <section aria-labelledby={titleID} className="space-y-3 rounded-lg border border-border bg-card p-4">
    <h2 id={titleID} className="text-base font-semibold">Khoảng trống phát hiện</h2>
    <div ref={outcome} tabIndex={-1}>
      {resolve.isError ? <FormAlert>{ruleErrorMessage(resolve.error)}</FormAlert> : notice && <FormNotice>{notice.text}</FormNotice>}
    </div>
    {scans.isError ? <FormAlert>{ruleErrorMessage(scans.error)}</FormAlert>
      : !scans.data ? <p className="text-sm">Đang tải khoảng trống…</p>
        : !gaps.length ? <p className="text-sm">Không có đoạn nào.</p>
          : <DetailTable label="Các đoạn" columns={columns} rows={gaps.map((gap) => ({
            key: gap.scan_id,
            cells: [
              gapReasonLabels[gap.reason] ?? gap.reason,
              // Đoạn đã quét xong thì đầu đã đuổi kịp cuối, nên chỉ nói điểm cuối.
              gap.state === "done" ? `Đã quét hết đến ${machineTime(gap.to)}` : range(gap),
              gapState(gap, !running),
              ...(canWrite ? [gap.state === "waiting" && <div className="flex flex-wrap gap-2">
                <Button variant="outline" disabled={resolve.isPending} onClick={() => backfill(gap)}>Quét bù</Button>
                <Button variant="outline" disabled={resolve.isPending} onClick={() => {
                  setNotice(undefined);
                  resolve.reset();
                  setSkipping(gap);
                }}>Bỏ qua…</Button>
              </div>] : []),
            ],
          }))} />}
    {gaps.some((gap) => gap.reason === "overflow" && gap.state === "waiting") && <p className="text-sm text-muted-foreground">
      Đoạn quá nhiều kết quả: nên thu hẹp luật trước rồi mới quét bù.
    </p>}
    {canWrite && running && <RescanForm ruleID={rule.rule_id} scannedTo={rule.health?.scanned_to ?? null}
      onSend={() => {
        setNotice(undefined);
        resolve.reset();
      }}
      onCreated={() => setNotice({ text: "Đã tạo việc quét lại." })} />}
    {skipping && <SkipDialog key={skipping.scan_id} ruleID={rule.rule_id} gap={skipping} onClose={(skipped) => {
      setSkipping(undefined);
      if (skipped) setNotice({ text: "Đã bỏ qua đoạn." });
    }} />}
  </section>;
}
