import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField, FormNotice } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { machineTime } from "../machines/contracts";
import { useCanWriteRules } from "./access";
import {
  gapReasonLabels, rescanSchema, roughly, ruleErrorMessage, skipSchema, usesIocList, type Rescan, type RuleDetail, type Scan, type Skip,
} from "./contracts";
import { ruleScansKey, useRuleScans, type ScanList } from "./scans";

const dialogClass = "m-auto max-h-[90dvh] w-[min(92vw,28rem)] overflow-y-auto rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/45";

// Đoạn giờ ghi kho của một khoảng trống, theo giờ của máy người xem.
function range({ from, to }: Scan): string {
  return `${machineTime(from)} đến ${machineTime(to)}`;
}

// Tình trạng của một khoảng trống. mode là chế độ của luật: luật đang không chạy thì việc quét bù nằm chờ, và
// đoạn sinh ra lúc luật đang bật (alert_only) còn chờ cả khi luật đang chạy thử (06.16 mục 7).
function gapState({ state, last_error, alert_only }: Scan, mode: RuleDetail["mode"]): string {
  switch (state) {
    case "waiting": return "Chờ quyết";
    case "done": return "Đã quét";
    case "skipped": return "Đã bỏ qua";
    case "lost": return "Đã mất, không quét được nữa";
    case "active":
      if (mode !== "trial" && mode !== "alert") return "Chờ luật chạy lại";
      if (alert_only && mode === "trial") return "Chờ luật bật cảnh báo";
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

// Quyết định về một khoảng trống đang chờ: scan true là quét bù, false là bỏ qua và phải có note. gap là đoạn
// người quyết đang thấy; from và to của nó gửi kèm để server từ chối khi đoạn đã đổi.
function useResolveGap(ruleID: string) {
  const { request } = useAuth();
  const reload = useReload(ruleID);
  return useMutation({
    mutationFn: ({ gap, scan, note }: { gap: Scan; scan: boolean; note: string }) =>
      request<unknown>(`/scans/${gap.scan_id}/resolve`, { method: "POST", body: { scan, note, from: gap.from, to: gap.to } }),
    onSettled: reload,
  });
}

// Đoạn mà một hộp hỏi đang hiện. Hộp giữ nguyên đoạn lúc mở, để người quyết không quyết thứ đổi ngay dưới tay
// mình. Chỉ khi server từ chối vì đoạn đã đổi (GAP_CHANGED) thì refresh mới thay bằng bản vừa đọc lại, kèm lời báo.
function useSeenGap(ruleID: string, gap: Scan) {
  const client = useQueryClient();
  const [seen, setSeen] = useState(gap);
  function refresh(error: unknown) {
    if (!(error instanceof ApiError) || error.code !== "GAP_CHANGED") return;
    // onSettled của lời gọi đã đọc lại danh sách xong trước khi tới đây.
    const fresh = client.getQueryData<ScanList>(ruleScansKey(ruleID))?.items.find((s) => s.scan_id === gap.scan_id);
    if (fresh) setSeen(fresh);
  }
  return [seen, refresh] as const;
}

// Hỏi ngay sau khi luật chạy lại: có quét bù đoạn vừa tạm dừng không. Chưa trả lời ("Để sau") thì đoạn vẫn
// chờ ở mục Khoảng trống phát hiện. trial: luật vừa chạy lại ở chế độ Chạy thử, nên quét bù không sinh cảnh
// báo (06.16 mục 7). onClose nhận true khi đã bắt đầu quét bù.
export function BackfillOffer({ ruleID, gap, trial, onClose }: {
  ruleID: string;
  gap: Scan;
  trial: boolean;
  onClose: (started: boolean) => void;
}) {
  const resolve = useResolveGap(ruleID);
  const [seen, refresh] = useSeenGap(ruleID, gap);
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
      Luật chưa quét sự kiện lưu từ {range(seen)} ({roughly((Date.parse(seen.to) - Date.parse(seen.from)) / 1000)}).
      {trial
        ? " Luật đang chạy thử: quét bù chỉ đếm kết quả khớp của đoạn này, không tạo cảnh báo, và đoạn được coi là đã quét."
        : " Quét bù xét đoạn này và tạo cảnh báo còn thiếu, không báo lặp thứ đã báo."}
    </p>
    {resolve.isError && <FormAlert>{ruleErrorMessage(resolve.error)}</FormAlert>}
    <div className="mt-3 flex flex-wrap justify-end gap-2">
      {/* Để sau đứng đầu để nhận tiêu điểm khi hộp mở. */}
      <Button variant="outline" disabled={resolve.isPending} onClick={() => close(false)}>Để sau</Button>
      <Button disabled={resolve.isPending}
        onClick={() => resolve.mutate({ gap: seen, scan: true, note: "" }, { onSuccess: () => close(true), onError: refresh })}>
        Quét bù
      </Button>
    </div>
  </dialog>;
}

// Hộp bỏ qua một khoảng trống. Lý do bắt buộc và vào nhật ký kiểm toán. onClose nhận true khi đã bỏ qua.
function SkipDialog({ ruleID, gap, onClose }: { ruleID: string; gap: Scan; onClose: (skipped: boolean) => void }) {
  const resolve = useResolveGap(ruleID);
  const [seen, refresh] = useSeenGap(ruleID, gap);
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
    <p className="my-3 text-sm">Sự kiện lưu từ {range(seen)} sẽ không được luật này quét.</p>
    <form noValidate className="space-y-3"
      onSubmit={handleSubmit(({ note }) => resolve.mutate({ gap: seen, scan: false, note }, { onSuccess: () => close(true), onError: refresh }))}>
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
    const held = gap.alert_only && rule.mode !== "alert"; // Quyết được, nhưng chưa quét ngay.
    resolve.mutate({ gap, scan: true, note: "" }, {
      onSuccess: () => setNotice({ text: held ? "Đã ghi quyết định. Đoạn được quét khi luật bật cảnh báo." : "Đã bắt đầu quét bù." }),
    });
  }
  const undone = gaps.filter((gap) => gap.state === "waiting" || gap.state === "active");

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
              gapState(gap, rule.mode),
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
    {scans.data?.truncated && <p role="status" className="text-sm text-muted-foreground">
      Danh sách chưa đủ: chỉ hiện 200 việc quét, đoạn chưa xong đứng trước. Quyết bớt đoạn đang chờ thì đoạn sau hiện ra.
    </p>}
    {rule.mode === "trial" && undone.some((gap) => !gap.alert_only) && <p className="text-sm text-muted-foreground">
      Luật đang chạy thử: đoạn được quét lúc này chỉ đếm kết quả khớp, không tạo cảnh báo, và không tự quét lại khi bật cảnh báo.
    </p>}
    {rule.mode === "trial" && undone.some((gap) => gap.alert_only) && <p className="text-sm text-muted-foreground">
      Đoạn sinh ra lúc luật đang bật cảnh báo được giữ lại: chỉ quét khi luật bật cảnh báo trở lại.
    </p>}
    {gaps.some((gap) => gap.reason === "overflow" && gap.state === "waiting") && <p className="text-sm text-muted-foreground">
      {/* Luật Đối chiếu IoC không có câu truy vấn để sửa: thứ làm bớt kết quả là danh sách IoC. */}
      Đoạn quá nhiều kết quả: nên {usesIocList(rule) ? "thu hồi hoặc loại trừ IoC gây nhiễu" : "thu hẹp luật"} trước rồi mới quét bù.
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
