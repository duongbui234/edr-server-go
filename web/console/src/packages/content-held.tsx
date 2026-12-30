import { useId, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import {
  continueTexts, heldCauseText, numberText, releaseProblemText, rolloutSchema, worseText, type ContentRelease, type ContentRollout, type LoadFilter,
} from "./content-contracts";

// Bản đang thử bị giữ lại (06.20 mục 33): dải cảnh báo, và hai hộp Cho đi tiếp, Bỏ bản này. Đường gọi ở
// internal/apigateway/content_rollout.go, quyền ở internal/identityaccess/routes.go.

// Loại Máy mà lý do giữ trỏ tới; lý do không gắn với Máy nào thì mở cả danh sách.
const causeFilters: Readonly<Record<string, LoadFilter>> = { load_failed: "failed", quarantine: "quarantined", silent: "silent" };

// Dải cảnh báo của bản bị giữ. Hai vai trò chỉ xem thấy lý do và đường dẫn, không thấy nút.
export function HeldBanner({ trial, canWrite, onMachines, onContinue, onDrop, onReleaseNow }: {
  trial: ContentRelease; // Bản đang thử, đã bị giữ.
  canWrite: boolean; // Người xem là Administrator.
  onMachines: (filter: LoadFilter) => void; // Mở danh sách Máy của bản này, lọc sẵn.
  onContinue: () => void;
  onDrop: () => void;
  onReleaseNow: () => void;
}) {
  const headingId = useId();
  const cause = trial.held_reason ? causeFilters[trial.held_reason] ?? "" : "";
  return <section aria-labelledby={headingId} className="grid gap-2 rounded-lg border border-destructive p-3">
    <h3 id={headingId} className="font-semibold wrap-anywhere">{trial.version} đang bị giữ lại</h3>
    <p>Lý do: {heldCauseText(trial)}. Không Máy nào ngoài nhóm thử nhận bản này.</p>
    <div><Button variant="outline" onClick={() => onMachines(cause)}>Xem Máy liên quan</Button></div>
    {trial.unreviewed_lost > 0 && <p>
      {numberText(trial.unreviewed_lost)} Máy đã bị gỡ, cài lại hoặc rời nhóm thử khi chưa ổn.{" "}
      <Button variant="outline" onClick={() => onMachines("lost")}>Xem Máy đã gỡ hoặc rời nhóm</Button>
    </p>}
    {canWrite && <div className="flex flex-wrap gap-2">
      <Button onClick={onContinue}>Cho đi tiếp</Button>
      <Button variant="outline" onClick={onDrop}>Bỏ bản này</Button>
      {trial.available && <Button variant="outline" onClick={onReleaseNow}>Phát hành ngay</Button>}
    </div>}
  </section>;
}

type Common = {
  rollout: ContentRollout; // Tình hình lúc mở hộp.
  reload: () => Promise<ContentRollout | undefined>; // Đọc lại sau một lần bị từ chối.
  onDone: (message: string) => void;
  onClose: () => void;
};

// Phần chung của hai hộp: giữ đúng con số đang hiện (lượt đọc định kỳ không đổi chúng dưới tay người bấm), gửi, và khi bị từ
// chối thì đọc lại rồi hiện số mới.
function useDecision({ rollout, reload, onDone }: Common) {
  const { request } = useAuth();
  const client = useQueryClient();
  const [seen, setSeen] = useState(rollout); // Tình hình người bấm đang đọc trong hộp.
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const trial = seen.trial!; // Hộp chỉ mở từ dải cảnh báo, và chỉ thay seen bằng tình hình còn đúng bản đó.

  async function send(action: "continue" | "drop", body: object, message: string) {
    setBusy(true);
    setProblem("");
    try {
      const after = rolloutSchema.parse(await request<unknown>(`/content-releases/${trial.release_id}/${action}`,
        { method: "POST", body: { revision: seen.revision, ...body } }));
      client.setQueryData(["content-rollout"], after);
      void client.invalidateQueries({ queryKey: ["content-releases"] });
      void client.invalidateQueries({ queryKey: ["packages"] });
      onDone(message);
    } catch (error) {
      const latest = await reload();
      const same = latest?.trial?.release_id === trial.release_id ? latest : undefined;
      if (same) setSeen(same);
      setProblem(same && error instanceof ApiError && error.code === "ROLLOUT_CHANGED"
        ? worseText(trial, same.trial!) : releaseProblemText(error));
      setBusy(false);
    }
  }
  return { seen, trial, busy, problem, send };
}

function Frame({ title, note, busy, onClose, children }: { title: string; note: string; busy: boolean; onClose: () => void; children: ReactNode }) {
  const headingId = useId(), noteId = useId();
  return <ModalDialog labelledBy={headingId} describedBy={noteId} busy={busy} onClose={onClose} className="w-full max-w-md space-y-3 text-sm">
    <h2 id={headingId} className="text-base font-semibold wrap-anywhere">{title}</h2>
    <p id={noteId}>{note}</p>
    {children}
  </ModalDialog>;
}

export function ContinueDialog({ onMachines, ...props }: Common & { onMachines: (filter: LoadFilter) => void }) {
  const { trial, busy, problem, send } = useDecision(props);
  const texts = continueTexts(trial);
  return <Frame title={`Cho ${trial.version} đi tiếp?`} note={texts.accepted} busy={busy} onClose={props.onClose}>
    {texts.lost && <div className="grid justify-items-start gap-1">
      <p>{texts.lost}</p>
      <Button variant="outline" disabled={busy} onClick={() => onMachines("lost")}>Xem {numberText(trial.unreviewed_lost)} Máy đó</Button>
    </div>}
    {texts.notRetrying && <p>{texts.notRetrying}</p>}
    {texts.nobodyLeft && <p>{texts.nobodyLeft}</p>}
    {problem && <FormAlert>{problem}</FormAlert>}
    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={busy} onClick={props.onClose}>Thôi</Button>
      <Button disabled={busy} onClick={() => void send("continue", {
        failures_seen: trial.unreviewed_failures, files_seen: trial.unreviewed_files, lost_seen: trial.unreviewed_lost,
      }, `Đã cho ${trial.version} đi tiếp ở nhóm thử.`)}>{busy ? "Đang gửi…" : "Cho đi tiếp"}</Button>
    </div>
  </Frame>;
}

export function DropDialog(props: Common) {
  const { seen, trial, busy, problem, send } = useDecision(props);
  const noteId = useId();
  const [note, setNote] = useState("");
  const fallback = seen.released ? ` hoặc ${seen.released.version}` : "";
  return <Frame title={`Bỏ bản ${trial.version}?`} busy={busy} onClose={props.onClose}
    note={`${numberText(trial.loaded)} Máy thử đang dùng bản này sẽ rời nó, về bản trước còn trên đĩa của từng Máy${fallback}.`}>
    <FormField id={noteId} label="Lời để lại (không bắt buộc)">
      <Input id={noteId} autoComplete="off" maxLength={500} readOnly={busy} value={note} onChange={(event) => setNote(event.target.value)}
        aria-describedby={`${noteId}-hint`} />
      <p id={`${noteId}-hint`} className="text-muted-foreground">Lời này vào lịch sử phát hành và nhật ký kiểm toán.</p>
    </FormField>
    {problem && <FormAlert>{problem}</FormAlert>}
    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={busy} onClick={props.onClose}>Thôi</Button>
      <Button disabled={busy} onClick={() => void send("drop", note.trim() ? { reason: note.trim() } : {}, `Đã bỏ bản ${trial.version}.`)}>
        {busy ? "Đang gửi…" : "Bỏ bản này"}
      </Button>
    </div>
  </Frame>;
}
