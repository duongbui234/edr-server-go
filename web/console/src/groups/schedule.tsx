import { zodResolver } from "@hookform/resolvers/zod";
import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { ChangedNotice } from "../alerts/status";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { rootGroupID, savedPolicySchema, type GroupPolicy, type Setting } from "./contracts";
import { ImpactDialog } from "./impact-dialog";
import { formSetting, sameSetting, scheduleFormSchema, scheduleFormValues, type ScheduleFormValues } from "./schedule-form";
import { effectiveText, groupErrorMessage, isLockedAbove, lockText, savedBy, savedMoment, settingText, unchangedText } from "./text";

const dayLabels = ["Thứ Hai", "Thứ Ba", "Thứ Tư", "Thứ Năm", "Thứ Sáu", "Thứ Bảy", "Chủ nhật"];
const modes = [{ value: "quick", label: "Quét nhanh" }, { value: "full", label: "Quét toàn bộ" }] as const;
const radioClass = "flex min-h-8 cursor-pointer items-center gap-2 text-sm";

// Phần "Lịch quét" của một nhóm (LLD 9.3 mục 26): lịch đang có hiệu lực kèm nguồn, rồi biểu mẫu sửa cho người có quyền.
//
// - name:      tên nhóm, dùng trong hộp xác nhận.
// - policy:    bản đọc gần nhất; trang tự đọc lại nên có thể đổi trong lúc người dùng đang sửa.
// - canEdit:   người xem sửa được policy.
// - onReload:  đọc lại policy, trả bản vừa đọc; undefined khi đọc lỗi.
// - onSaved:   đã lưu; trang đọc lại cây và policy. Promise xong khi đã có dữ liệu mới.
// - onEditing: phần đang nhập khác bản đã lưu hay không, để trang hỏi trước khi rời nhóm. Phải là hàm ổn định.
export function ScheduleSection({ groupID, name, policy, canEdit, onReload, onSaved, onEditing }: {
  groupID: string;
  name: string;
  policy: GroupPolicy;
  canEdit: boolean;
  onReload: () => Promise<GroupPolicy | undefined>;
  onSaved: () => Promise<void>;
  onEditing: (editing: boolean) => void;
}) {
  const titleID = useId();
  const lockID = useId();
  const lock = lockText(policy, groupID);
  return <section aria-labelledby={titleID} className="space-y-3 rounded-lg border border-border bg-card p-4">
    <h3 id={titleID} className="font-bold">Lịch quét</h3>
    <div className="space-y-1 text-sm">
      <p className="text-base font-semibold wrap-anywhere">{effectiveText(policy, groupID)}</p>
      {lock && <p id={lockID} className="wrap-anywhere">{lock}</p>}
      <p className="text-muted-foreground">{policy.saved_at
        ? `Phiên bản ${policy.version}, ${policy.saved_by_name ?? "không rõ ai"} lưu lúc ${savedMoment(policy.saved_at, new Date())}.`
        : "Nhóm này chưa từng đặt gì riêng."}</p>
    </div>
    {canEdit && <ScheduleForm groupID={groupID} name={name} policy={policy} lockID={isLockedAbove(policy, groupID) ? lockID : undefined}
      onReload={onReload} onSaved={onSaved} onEditing={onEditing} />}
  </section>;
}

// Biểu mẫu sửa lịch. Biểu mẫu nhớ bản mà người dùng đang sửa dựa trên đó (base) và gửi phiên bản của nó, nên có người
// lưu chen vào thì server từ chối. Bản mới tới lúc chưa sửa gì thì biểu mẫu theo bản mới; đang sửa dở thì giữ nguyên
// phần đang nhập và hỏi. Server chỉ tăng số phiên bản, nên policy có số nhỏ hơn base là bản đọc cũ.
//
// - lockID: id của câu nói nhóm nào đang khoá, khi nhóm phía trên khoá lịch quét; vắng thì sửa được.
function ScheduleForm({ groupID, name, policy, lockID, onReload, onSaved, onEditing }: {
  groupID: string;
  name: string;
  policy: GroupPolicy;
  lockID?: string;
  onReload: () => Promise<GroupPolicy | undefined>;
  onSaved: () => Promise<void>;
  onEditing: (editing: boolean) => void;
}) {
  const { request } = useAuth();
  const [base, setBase] = useState(policy);
  const [confirming, setConfirming] = useState<{ setting: Setting; version: number } | null>(null);
  const [refusal, setRefusal] = useState<unknown>(null); // Lỗi của lần lưu vừa bị từ chối.
  const [notice, setNotice] = useState<{ text: string } | null>(null);
  const { register, handleSubmit, control, reset, formState: { errors } } = useForm<ScheduleFormValues, unknown, Setting>({
    resolver: zodResolver(scheduleFormSchema), defaultValues: scheduleFormValues(policy),
  });
  const values = useWatch({ control }) as ScheduleFormValues;
  const setting = formSetting(values);
  const changed = !sameSetting(setting, base.scan_schedule);
  const newer = policy.version > base.version;
  useEffect(() => {
    onEditing(changed);
    return () => onEditing(false); // Biểu mẫu rời trang thì không còn gì để mất.
  }, [changed, onEditing]);
  // Cùng phiên bản mà vẫn khác base là lịch kế thừa vừa đổi (dời nhóm, hoặc nhóm cha đổi lịch). Khi đó cũng phải theo, vì
  // lịch này được điền sẵn cho lựa chọn Đặt lịch riêng.
  const adopt = policy !== base && policy.version >= base.version && (!changed || newer && sameSetting(setting, policy.scan_schedule));
  const conflicted = refusal instanceof ApiError && refusal.code === "POLICY_VERSION_CONFLICT";
  const isRoot = groupID === rootGroupID;
  const locked = lockID !== undefined;

  const follow = useCallback((next: GroupPolicy) => {
    setBase(next);
    reset(scheduleFormValues(next));
    setRefusal(null);
  }, [reset]);

  // Không có gì để mất: chưa sửa, hoặc bản mới đúng bằng phần đang nhập. Ca sau gặp khi lần lưu trước đã xong mà câu trả
  // lời bị mất, rồi người dùng bấm lưu lại (LLD 9.3 mục 27.1).
  useEffect(() => {
    if (!adopt || confirming) return;
    if (conflicted) setNotice({ text: unchangedText(policy) });
    follow(policy);
  }, [adopt, confirming, conflicted, policy, follow]);

  // Nhóm phía trên vừa khoá thì mọi ô và nút Lưu tắt, nên phần tử đang có tiêu điểm mất nó. Đưa tới lời giải thích, hoặc
  // cả biểu mẫu khi chưa sửa gì. Chạy ngay sau khi vẽ, lúc trình duyệt chưa kịp bỏ tiêu điểm.
  const form = useRef<HTMLFormElement>(null);
  const problemBox = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (locked && form.current?.contains(document.activeElement)) (problemBox.current ?? form.current).focus();
  }, [locked]);

  const send = ({ setting, version }: { setting: Setting; version: number }) => async (options: object, signal?: AbortSignal) =>
    savedPolicySchema.parse(await request<unknown>(`/agent-groups/${groupID}/policy`, {
      method: "PUT", body: { expected_version: version, scan_schedule: setting, ...options }, signal,
    }));

  const refused = useCallback((error: unknown) => {
    setConfirming(null);
    setRefusal(error);
    void onReload(); // Để nói được ai vừa lưu, hoặc nhóm nào vừa khoá.
  }, [onReload]);

  // Bỏ phần đang nhập và hiện bản mới nhất.
  async function showLatest() {
    const latest = await onReload();
    if (!latest) {
      setNotice({ text: "Chưa đọc được bản mới. Phần đang nhập vẫn còn nguyên." });
      return;
    }
    follow(latest);
    setNotice({ text: latest.version > 0 ? `Đang hiện phiên bản ${latest.version}, ${savedBy(latest)}.` : "Đang hiện bản mới nhất." });
  }

  const conflict = !adopt && changed && (newer || conflicted);
  const conflictCause = newer
    ? `${policy.saved_by_name ?? "Có người"} vừa lưu phiên bản ${policy.version}${policy.saved_at ? ` lúc ${savedMoment(policy.saved_at, new Date())}` : ""}.`
    : groupErrorMessage(refusal);
  const problem = locked && changed ? "Lịch quét vừa bị nhóm phía trên khoá. Thay đổi của bạn chưa được lưu."
    : conflict ? `${conflictCause} Thay đổi của bạn chưa được lưu.`
      : refusal && !conflicted ? groupErrorMessage(refusal) : "";

  return <>
    {notice && <ChangedNotice notice={notice} />}
    {problem && <div ref={problemBox} tabIndex={-1} className="space-y-2">
      <FormAlert>{problem}</FormAlert>
      {(conflict || locked && changed) && <div className="flex flex-wrap items-center gap-2 text-sm">
        <Button variant="outline" onClick={() => void showLatest()}>Xem bản mới</Button>
        <span className="text-muted-foreground">Phần đang nhập sẽ được thay bằng bản mới.</span>
      </div>}
    </div>}
    <form ref={form} tabIndex={-1} noValidate aria-label="Sửa lịch quét" className="space-y-4 border-t border-border pt-3" onChange={() => { setNotice(null); setRefusal(null); }}
      onSubmit={handleSubmit((setting) => {
        setNotice(null);
        setRefusal(null);
        setConfirming({ setting, version: base.version });
      })}>
      <fieldset disabled={locked} aria-describedby={lockID} className="space-y-4 disabled:opacity-60">
        <legend className="sr-only">Lịch của riêng nhóm này</legend>
        <div>
          <label className={radioClass}><input type="radio" value="inherit" {...register("choice")} />{isRoot ? "Chưa đặt lịch" : "Kế thừa nhóm cha"}</label>
          <label className={radioClass}><input type="radio" value="off" {...register("choice")} />Không quét theo lịch</label>
          <label className={radioClass}><input type="radio" value="own" {...register("choice")} />Đặt lịch riêng</label>
        </div>
        {values.choice === "own" && <div className="space-y-4 border-l-2 border-border pl-4">
          <fieldset>
            <legend className="text-sm font-semibold">Kiểu quét</legend>
            <div className="flex flex-wrap gap-x-5">
              {modes.map(({ value, label }) => <label key={value} className={radioClass}>
                <input type="radio" value={value} {...register("mode")} />{label}</label>)}
            </div>
          </fieldset>
          <fieldset aria-describedby={errors.days && "schedule-days-error"}>
            <legend className="text-sm font-semibold">Ngày trong tuần</legend>
            <div className="flex flex-wrap gap-x-5">
              {dayLabels.map((label, index) => <label key={label} className={radioClass}>
                <input type="checkbox" value={index + 1} {...register("days")} />{label}</label>)}
            </div>
            {errors.days && <p id="schedule-days-error" className="text-sm text-destructive">{errors.days.message}</p>}
          </fieldset>
          <FormField id="schedule-time" label="Giờ quét" error={errors.time?.message}>
            <Input id="schedule-time" type="time" required className="w-36" aria-invalid={Boolean(errors.time)}
              aria-describedby={["schedule-time-help", errors.time && "schedule-time-error"].filter(Boolean).join(" ")} {...register("time")} />
            <p id="schedule-time-help" className="text-xs text-muted-foreground">Giờ địa phương của từng Máy.</p>
          </FormField>
        </div>}
        <div>
          <label className={radioClass}><input type="checkbox" aria-describedby="schedule-lock-help" {...register("locked")} />Khoá cho các nhóm bên dưới</label>
          <p id="schedule-lock-help" className="pl-5.5 text-xs text-muted-foreground">
            Mọi nhóm bên dưới dùng đúng lịch đang có hiệu lực ở đây. Lịch riêng và khoá riêng của chúng bị xoá.
          </p>
        </div>
      </fieldset>
      <Button type="submit" disabled={locked || !changed}>Lưu</Button>
    </form>
    {confirming && <ImpactDialog title={`Lưu lịch quét của ${name}?`} submit="Lưu" send={send(confirming)} onRefused={refused}
      onDone={async ({ version }) => {
        // Đọc lại có thể lỗi. Phần vừa lưu là bản đang dùng rồi, nên không được coi là chưa lưu khi người dùng rời trang.
        setBase({ ...base, version, scan_schedule: confirming.setting });
        await onSaved();
        setConfirming(null);
        setNotice({ text: `Đã lưu phiên bản ${version}.` });
      }}
      onClose={() => setConfirming(null)}>
      <p>Phần của nhóm này sẽ là: {settingText(confirming.setting, groupID)}.</p>
    </ImpactDialog>}
  </>;
}
