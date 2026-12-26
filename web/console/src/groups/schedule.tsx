import { zodResolver } from "@hookform/resolvers/zod";
import { useCallback, useId } from "react";
import { useForm, useWatch } from "react-hook-form";
import { FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { rootGroupID, type GroupPolicy, type Setting } from "./contracts";
import { formSetting, sameSetting, scheduleFormSchema, scheduleFormValues, type ScheduleFormValues } from "./schedule-form";
import { effectiveText, isLockedAbove, lockText, savedMoment, settingText } from "./text";
import { useSectionEditor, type SectionProps } from "./use-section-editor";

const dayLabels = ["Thứ Hai", "Thứ Ba", "Thứ Tư", "Thứ Năm", "Thứ Sáu", "Thứ Bảy", "Chủ nhật"];
const modes = [{ value: "quick", label: "Quét nhanh" }, { value: "full", label: "Quét toàn bộ" }] as const;
const radioClass = "flex min-h-8 cursor-pointer items-center gap-2 text-sm";

// Phần "Lịch quét" của một nhóm (LLD 9.3 mục 26): lịch đang có hiệu lực kèm nguồn, rồi biểu mẫu sửa cho người có quyền.
export function ScheduleSection(props: SectionProps) {
  const { groupID, policy, canEdit } = props;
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
    {canEdit && <ScheduleForm {...props} lockID={isLockedAbove(policy, groupID) ? lockID : undefined} />}
  </section>;
}

// Biểu mẫu sửa lịch.
//
// - lockID: id của câu nói nhóm nào đang khoá, khi nhóm phía trên khoá lịch quét; vắng thì sửa được.
function ScheduleForm({ lockID, ...props }: SectionProps & { lockID?: string }) {
  const { groupID, name, policy } = props;
  const { register, handleSubmit, control, reset, formState: { errors } } = useForm<ScheduleFormValues, unknown, Setting>({
    resolver: zodResolver(scheduleFormSchema), defaultValues: scheduleFormValues(policy),
  });
  const values = useWatch({ control }) as ScheduleFormValues;
  const locked = lockID !== undefined;
  const editor = useSectionEditor({
    ...props, section: "scan_schedule", label: "Lịch quét", current: formSetting(values), same: sameSetting, locked,
    load: useCallback((next: GroupPolicy) => reset(scheduleFormValues(next)), [reset]),
  });
  const isRoot = groupID === rootGroupID;

  return <div ref={editor.area} tabIndex={-1} className="space-y-3 outline-none">
    {editor.messages}
    <form noValidate aria-label="Sửa lịch quét" className="space-y-4 border-t border-border pt-3" onChange={editor.edited} onSubmit={handleSubmit(editor.confirm)}>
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
      <Button type="submit" disabled={locked || !editor.changed}>Lưu</Button>
    </form>
    {editor.dialog(`Lưu lịch quét của ${name}?`, "lịch", (setting) => <p>Phần của nhóm này sẽ là: {settingText(setting, groupID)}.</p>)}
  </div>;
}
