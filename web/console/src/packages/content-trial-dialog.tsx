import { useId, useState, type FormEvent } from "react";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { GroupSelect } from "../groups/group-select";
import { rolloutSchema, trialProblemText, trialSettingsSchema, type ContentRollout } from "./content-contracts";

// Hộp chọn nhóm thử và số giờ thử cho lần phát hành kế tiếp (06.20 mục 27.1). Lần lưu mang revision của tình hình lúc mở hộp;
// server trả ROLLOUT_CHANGED nếu đã đổi, hộp đọc lại và người bấm xem rồi bấm tiếp.
export function TrialDialog({ rollout, reload, onSaved, onClose }: {
  rollout: ContentRollout;
  reload: () => Promise<ContentRollout | undefined>; // Đọc lại tình hình sau một lần không lưu được.
  onSaved: (after: ContentRollout) => void;
  onClose: () => void;
}) {
  const { request } = useAuth();
  const headingId = useId(), noteId = useId(), groupId = useId(), hoursId = useId();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [hoursError, setHoursError] = useState("");
  const [revision, setRevision] = useState(rollout.revision);
  // Ô có điều khiển: giá trị đang chọn còn nguyên khi cây nhóm chưa tải xong, nên bấm Lưu sớm không xoá mất nhóm thử.
  const [group, setGroup] = useState(rollout.trial_group?.group_id ?? "");
  const [hours, setHours] = useState(String(rollout.trial_hours));

  async function save(event: FormEvent) {
    event.preventDefault();
    const checked = trialSettingsSchema.safeParse({ hours: hours.trim() === "" ? undefined : Number(hours) });
    setHoursError(checked.success ? "" : checked.error.issues[0]!.message);
    if (!checked.success) return;
    setBusy(true);
    setProblem("");
    try {
      onSaved(rolloutSchema.parse(await request<unknown>("/content-rollout/trial", {
        method: "PUT", body: { group_id: group, hours: checked.data.hours, revision },
      })));
    } catch (error) {
      const latest = await reload();
      if (latest) setRevision(latest.revision);
      setProblem(trialProblemText(error));
      setBusy(false);
    }
  }

  return <ModalDialog labelledBy={headingId} describedBy={noteId} busy={busy} onClose={onClose} className="w-full max-w-md space-y-3 text-sm">
    <h2 id={headingId} className="text-base font-semibold">Nhóm thử bộ nhận diện</h2>
    <p id={noteId}>Bản mới tới nhóm thử trước, gồm cả nhóm con, rồi mới ra mọi Máy. Bản đang thử giữ nguyên nhóm và số giờ lúc bấm.</p>
    <form noValidate className="space-y-3" aria-busy={busy} onSubmit={(event) => void save(event)}>
      <GroupSelect id={groupId} label="Nhóm thử" emptyLabel="Không thử, ra thẳng mọi Máy" hideRoot value={group} disabled={busy}
        onChange={(event) => setGroup(event.target.value)} />
      <FormField id={hoursId} label="Số giờ thử" error={hoursError || undefined}>
        <Input id={hoursId} type="number" inputMode="numeric" min={1} max={72} step={1} readOnly={busy} value={hours}
          onChange={(event) => setHours(event.target.value)} aria-invalid={Boolean(hoursError)}
          aria-describedby={hoursError ? `${hoursId}-error` : `${hoursId}-hint`} />
        <p id={`${hoursId}-hint`} className="text-muted-foreground">Từ 1 tới 72, tính từ lúc Máy đầu tiên nạp xong.</p>
      </FormField>
      {problem && <FormAlert>{problem}</FormAlert>}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="outline" disabled={busy} onClick={onClose}>Thôi</Button>
        <Button type="submit" disabled={busy}>{busy ? "Đang lưu…" : "Lưu"}</Button>
      </div>
    </form>
  </ModalDialog>;
}
