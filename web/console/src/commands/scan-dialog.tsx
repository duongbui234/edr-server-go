import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useLayoutEffect, useRef, useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { machineHostname } from "../machines/contracts";
import {
  batchPath, defaultTTL, maxTargets, scanErrorMessage, scanModeLabels, scanOutcome, scanRequestBody, scanResponseSchema, selectionProblem,
  targetRefusal, ttlChoices,
  type CommandTarget, type ScanChoice, type ScanMode,
} from "./contracts";

// Một Máy trong hộp thoại. agentID là bản cài sẽ nhận lệnh, vì lệnh gắn với bản cài chứ không với Máy.
export type ScanMachine = { agentID: string; hostname: string };

const linkClass = "text-primary underline";

// Hộp thoại Quét, dùng chung cho mọi nơi ra lệnh quét (LLD 9.3 mục 9). Gỡ khỏi trang là đóng.
//
// - machines: các Máy mời chọn, chọn sẵn tất cả. Hộp giữ danh sách lúc mở: trang phía sau tự làm mới, và một Máy đổi
//   bản cài giữa chừng không được đổi nội dung người dùng đang xem.
// - alert: cảnh báo dẫn tới lần quét, ghi vào từng lệnh; vắng khi mở từ trang Máy. Máy ở đây do server liệt kê chứ
//   không phải người dùng chọn, nên quá trần thì không chọn sẵn Máy nào. outsideScope là còn Máy người xem không được thấy.
// - onClose: người dùng đóng, hoặc đi theo một liên kết trong hộp.
export function ScanDialog({ machines: offered, alert, onClose }: {
  machines: ScanMachine[];
  alert?: { id: string; outsideScope: boolean };
  onClose: () => void;
}) {
  const { request } = useAuth();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const dialog = useRef<HTMLDialogElement>(null);
  const titleID = useId();
  const [machines] = useState(offered);
  const [choice, setChoice] = useState<ScanChoice>({
    agentIDs: alert && machines.length > maxTargets ? [] : machines.map(({ agentID }) => agentID), mode: "quick", ttlSeconds: defaultTTL,
  });
  // Mã đợt là khoá chống tạo trùng ở server. Giữ nguyên khi gửi lại đúng nội dung cũ, nên mất mạng rồi bấm Thử lại
  // không tạo thêm lệnh. Đổi bất cứ lựa chọn nào thì phải có mã mới, nếu không server coi là dùng lại mã sai chỗ.
  const [batchID, setBatchID] = useState(() => crypto.randomUUID());

  const send = useMutation({
    mutationFn: async () => scanResponseSchema.parse(
      await request<unknown>("/commands", { method: "POST", body: scanRequestBody(batchID, choice, alert?.id ?? null) })),
    onSuccess: ({ targets }) => {
      const outcome = scanOutcome(targets);
      // Trang chi tiết nhận existing để nói vì sao mở một lệnh người dùng không vừa tạo.
      if (outcome.kind === "command") void navigate(`/commands/${outcome.commandID}`, { state: { existing: outcome.existing } });
      if (outcome.kind === "batch") void navigate(batchPath(batchID));
      // Bản cài đã bị thay hoặc không nhận lệnh nghĩa là hồ sơ Máy trên trang đã cũ. Đọc lại ngay, nếu không người
      // dùng bấm Quét ngay lần nữa vẫn gửi đúng bản cài cũ cho tới nhịp tải kế tiếp. machine_id vắng khi ngoài phạm vi.
      for (const { result, machine_id } of targets) {
        if (machine_id && (result === "agent_ended" || result === "unsupported")) {
          void queryClient.invalidateQueries({ queryKey: ["machines", "detail", machine_id] });
        }
      }
    },
  });

  // Layout effect để close() chạy khi hộp còn trên trang: nhờ vậy trình duyệt trả tiêu điểm về nút đã mở hộp.
  useLayoutEffect(() => {
    const node = dialog.current;
    node?.showModal();
    return () => node?.close();
  }, []);

  function change(next: Partial<ScanChoice>) {
    setChoice({ ...choice, ...next });
    setBatchID(crypto.randomUUID());
    send.reset(); // Lời báo lỗi nói về nội dung cũ.
  }

  return <dialog ref={dialog} aria-labelledby={titleID}
    className="m-auto max-h-[90dvh] w-[min(92vw,32rem)] overflow-y-auto rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/45"
    onKeyDown={(event) => {
      // Ngăn chi tiết Máy cũng bắt Escape; phím này chỉ đóng hộp trên cùng.
      if (event.key === "Escape") event.stopPropagation();
    }}
    onCancel={(event) => {
      event.preventDefault(); // Trang tự gỡ hộp, để trạng thái của React khớp với màn hình.
      event.stopPropagation();
      if (!send.isPending) onClose();
    }}
    onClose={(event) => {
      event.stopPropagation();
      // Sự kiện tới sau khi hộp đã đóng một nhịp. Hộp đang mở nghĩa là nó vừa được đóng rồi mở lại ngay: StrictMode
      // dựng hai lần, hoặc ngăn Máy đưa hộp lên trên.
      if (event.currentTarget.open) return;
      // Trình duyệt tự đóng hộp: nó chỉ cho chặn Escape khi vừa có thao tác khác của người dùng, nên bấm vài lần là
      // preventDefault ở trên hết tác dụng. Đang gửi thì mở lại, để còn chỗ báo kết quả và nút Thử lại.
      if (send.isPending) event.currentTarget.showModal();
      else onClose();
    }}>
    <h3 id={titleID} className="text-base font-semibold">Quét Máy</h3>
    {/* Có kết quả rồi thì không còn nút Quét: bấm lần nữa phải là một yêu cầu mới, từ hộp thoại mới. */}
    {send.isSuccess
      ? <ScanReport machines={machines} targets={send.data.targets} batchID={batchID} onClose={onClose} />
      : <ScanForm machines={machines} outsideScope={alert?.outsideScope ?? false} choice={choice} onChange={change} onClose={onClose}
        busy={send.isPending} error={send.error} onSubmit={() => send.mutate()} />}
  </dialog>;
}

// Phần chọn Máy, kiểu quét và hạn.
//
// - outsideScope: cảnh báo còn Máy ngoài phạm vi; chỉ nói là còn, không nêu tên.
// - choice, onChange: lựa chọn hiện tại và nơi báo thay đổi.
// - busy: đang gửi; khoá mọi ô để nội dung không đổi giữa chừng.
// - error: lỗi của lần gửi vừa rồi, null khi chưa gửi hoặc lựa chọn đã đổi.
function ScanForm({ machines, outsideScope, choice, onChange, onClose, busy, error, onSubmit }: {
  machines: ScanMachine[];
  outsideScope: boolean;
  choice: ScanChoice;
  onChange: (next: Partial<ScanChoice>) => void;
  onClose: () => void;
  busy: boolean;
  error: unknown;
  onSubmit: () => void;
}) {
  const ttlID = useId();
  const problemID = useId();
  const alert = useRef<HTMLDivElement>(null);
  const selected = choice.agentIDs.length;
  const problem = selectionProblem(selected);

  // Nút vừa bấm bị khoá trong lúc chờ nên mất tiêu điểm; đưa tiêu điểm tới lời giải thích.
  useEffect(() => {
    if (error) alert.current?.focus();
  }, [error]);

  function submit(event: FormEvent) {
    event.preventDefault();
    if (!busy && !problem) onSubmit();
  }

  function toggle(agentID: string, checked: boolean) {
    // Lọc theo danh sách gốc để thứ tự Máy không phụ thuộc thứ tự bấm.
    onChange({ agentIDs: machines.map((machine) => machine.agentID)
      .filter((id) => id === agentID ? checked : choice.agentIDs.includes(id)) });
  }

  return <form className="mt-4 space-y-4" aria-busy={busy} onSubmit={submit}>
    <fieldset disabled={busy} className="space-y-2">
      <legend className="text-sm font-semibold">Máy</legend>
      <ul className="max-h-60 overflow-y-auto rounded-[7px] border border-input">
        {machines.map(({ agentID, hostname }) => <li key={agentID} className="not-first:border-t not-first:border-border">
          <label className="flex cursor-pointer items-start gap-2 px-3 py-2 text-sm">
            <input type="checkbox" className="mt-1" checked={choice.agentIDs.includes(agentID)}
              onChange={(event) => toggle(agentID, event.target.checked)} />
            {/* Hai Máy có thể trùng tên, nên kèm ID bản cài. */}
            <span className="min-w-0 wrap-anywhere">{machineHostname(hostname)}
              <span className="block text-xs text-muted-foreground">{agentID}</span></span>
          </label>
        </li>)}
      </ul>
      {outsideScope && <p className="text-sm text-muted-foreground">Còn Máy ngoài phạm vi của bạn.</p>}
      <p aria-live="polite" className="text-sm">Đã chọn {selected}/{maxTargets}</p>
      {problem && <p id={problemID} role="alert" className="text-sm text-destructive">{problem}</p>}
    </fieldset>
    <fieldset disabled={busy} className="space-y-1.5">
      <legend className="text-sm font-semibold">Kiểu quét</legend>
      {(Object.keys(scanModeLabels) as ScanMode[]).map((mode) => <label key={mode} className="flex cursor-pointer items-center gap-2 text-sm">
        <input type="radio" name="scan-mode" value={mode} checked={choice.mode === mode} onChange={() => onChange({ mode })} />
        {scanModeLabels[mode]}
      </label>)}
    </fieldset>
    <FormField id={ttlID} label="Hạn của lệnh">
      <select id={ttlID} disabled={busy} value={choice.ttlSeconds} aria-describedby={`${ttlID}-hint`}
        className="min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm"
        onChange={(event) => onChange({ ttlSeconds: Number(event.target.value) })}>
        {ttlChoices.map(({ seconds, label }) => <option key={seconds} value={seconds}>{label}</option>)}
      </select>
      <p id={`${ttlID}-hint`} className="text-sm text-muted-foreground">Máy đang tắt thì lệnh chờ tới hạn này. Quá hạn thì không quét nữa.</p>
    </FormField>
    {Boolean(error) && <div ref={alert} tabIndex={-1}><FormAlert>{scanErrorMessage(error)}</FormAlert></div>}
    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={busy} onClick={onClose}>Huỷ</Button>
      <Button type="submit" disabled={busy || problem !== null} aria-describedby={problem ? problemID : undefined}>
        {busy ? "Đang gửi…" : error ? "Thử lại" : "Quét"}
      </Button>
    </div>
  </form>;
}

// Phần kết quả khi hộp thoại ở lại: số lệnh đã tạo, và từng Máy không có lệnh mới kèm lý do.
//
// - machines: danh sách lúc mở, để lấy tên Máy khi server không trả tên.
// - targets:  kết quả từng bản cài, đúng thứ tự yêu cầu.
function ScanReport({ machines, targets, batchID, onClose }: {
  machines: ScanMachine[];
  targets: CommandTarget[];
  batchID: string;
  onClose: () => void;
}) {
  const region = useRef<HTMLDivElement>(null);
  const names = new Map(machines.map(({ agentID, hostname }) => [agentID, hostname]));
  const created = targets.filter(({ result }) => result === "created").length;
  const refused = targets.filter(({ result }) => result !== "created");
  // Biểu mẫu vừa biến mất cùng nút đang có tiêu điểm.
  useEffect(() => region.current?.focus(), []);

  return <div ref={region} tabIndex={-1} className="mt-4 space-y-4 text-sm outline-none">
    <p role="status">{created > 0 ? `Đã tạo lệnh cho ${created} Máy.` : "Chưa tạo lệnh nào."}</p>
    {refused.length > 0 && <ul aria-label="Máy không có lệnh mới" className="max-h-72 space-y-2 overflow-y-auto">
      {refused.map((target) => {
        const name = machineHostname(target.hostname ?? names.get(target.agent_id) ?? "");
        return <li key={target.agent_id} className="rounded-[7px] border border-border px-3 py-2 wrap-anywhere">
          <span className="font-semibold">{name}</span>: {targetRefusal(target)}.
          {target.result === "existing" && target.command_id && <Link className={`block ${linkClass}`} to={`/commands/${target.command_id}`}
            onClick={onClose}>Mở lệnh đang có<span className="sr-only"> của {name}</span></Link>}
          {target.ended_reason === "replaced" && target.machine_id && <Link className={`block ${linkClass}`}
            to={`/machines?${new URLSearchParams({ machine_id: target.machine_id })}`} onClick={onClose}>
            Mở trang Máy để quét bản cài hiện hành<span className="sr-only"> của {name}</span></Link>}
        </li>;
      })}
    </ul>}
    <div className="flex flex-wrap justify-end gap-2">
      {created > 0 && <Link className={buttonVariants({ variant: "outline" })} to={batchPath(batchID)} onClick={onClose}>Xem các lệnh đã tạo</Link>}
      <Button onClick={onClose}>Đóng</Button>
    </div>
  </div>;
}
