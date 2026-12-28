import { zodResolver } from "@hookform/resolvers/zod";
import { useController, useForm } from "react-hook-form";
import { severityLabels, sourceLabels } from "../alerts/contracts";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { CheckGroup } from "../components/check-group";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { GroupSelect } from "../groups/group-select";
import {
  emailRuleFormSchema, emailRuleSchema, maxRecipients, ruleFieldError, toRuleBody, toRuleForm,
  type EmailRule, type EmailRuleForm,
} from "./contracts";

// Hộp tạo hoặc sửa một quy tắc email (06.19 mục 23). Bật hay tắt một quy tắc đang có làm ở bảng, nơi có hộp xác
// nhận, nên hộp sửa không có ô đó.
export function RuleDialog({ rule, changesPending, onSaved, onStale, onClose }: {
  rule?: EmailRule; // Quy tắc đang sửa; không có là tạo mới.
  changesPending: boolean; // Thay đổi trước đó còn chưa tới bên gửi email.
  onSaved: (saved: EmailRule) => void; // API đã ghi; trang đóng hộp và tải lại.
  onStale: (message: string) => void; // Quy tắc đã đổi hay mất từ lúc mở hộp; trang đóng hộp, báo và tải lại.
  onClose: () => void; // Người dùng huỷ.
}) {
  const { request } = useAuth();
  const { register, handleSubmit, control, setError, formState: { errors, isSubmitting } } = useForm<EmailRuleForm>({
    resolver: zodResolver(emailRuleFormSchema),
    defaultValues: toRuleForm(rule),
  });
  const sources = useController({ control, name: "sources" });
  const severity = useController({ control, name: "min_severity" });
  // useController vì cây nhóm tới sau: giá trị của ô phải theo form, không theo lựa chọn đang có trên trang.
  const group = useController({ control, name: "group_id" });

  async function submit(form: EmailRuleForm) {
    try {
      const body = toRuleBody(form);
      const saved = await request<unknown>(rule ? `/email-rules/${rule.rule_id}` : "/email-rules", rule
        ? { method: "PUT", body: { ...body, revision: rule.revision } }
        : { method: "POST", body });
      onSaved(emailRuleSchema.parse(saved));
    } catch (error) {
      if (!(error instanceof ApiError)) {
        setError("root.server", { message: apiErrorMessage(error) });
        return;
      }
      if (error.code === "VERSION_CONFLICT") {
        onStale("Quy tắc đã được người khác lưu. Danh sách đã tải lại; hãy mở lại quy tắc để sửa.");
        return;
      }
      if (rule && error.status === 404) {
        onStale("Quy tắc không còn tồn tại. Danh sách đã tải lại.");
        return;
      }
      if (error.code === "EMAIL_RULE_NAME") {
        setError("name", { message: "Đã có quy tắc cùng tên." }, { shouldFocus: true });
        return;
      }
      if (error.code === "EMAIL_RULE_LIMIT") {
        setError("root.server", { message: "Đã đủ số quy tắc cho phép. Hãy xoá bớt." });
        return;
      }
      if (error.code === "GROUP_UNKNOWN") {
        // Nhóm vừa bị xoá, hoặc Alert Management chưa chép được cây nhóm có nó.
        setError("group_id", {
          message: "Chưa chọn được nhóm này: nhóm vừa bị xoá, hoặc cây nhóm chưa được cập nhật. Hãy chọn lại hay thử lại sau.",
        }, { shouldFocus: true });
        return;
      }
      if (error.code === "VALIDATION_FAILED") {
        let first = true;
        for (const [field, code] of Object.entries(error.fields)) {
          const problem = ruleFieldError(field, code);
          if (!problem) continue;
          setError(problem.name, { message: problem.message }, { shouldFocus: first });
          first = false;
        }
        if (!first) return;
      }
      setError("root.server", { message: apiErrorMessage(error) });
    }
  }

  const title = rule ? `Sửa quy tắc ${rule.name}` : "Thêm quy tắc email";
  return <ModalDialog labelledBy="rule-dialog-heading" busy={isSubmitting} onClose={onClose} className="w-[min(560px,calc(100vw-2rem))]">
    <h2 id="rule-dialog-heading" className="text-base font-semibold break-all">{title}</h2>
    <form noValidate aria-labelledby="rule-dialog-heading" aria-busy={isSubmitting} onSubmit={handleSubmit(submit)} className="mt-4 grid gap-4">
      {errors.root?.server?.message && <FormAlert>{errors.root.server.message}</FormAlert>}
      <FormField id="rule-name" label="Tên quy tắc" error={errors.name?.message}>
        <Input id="rule-name" autoComplete="off" readOnly={isSubmitting} required
          aria-invalid={Boolean(errors.name)} aria-describedby={errors.name && "rule-name-error"} {...register("name")} />
      </FormField>
      <FormField id="rule-severity" label="Mức độ tối thiểu" error={errors.min_severity?.message}>
        {/* useController vì select trả chuỗi, còn API nhận số. */}
        <select id="rule-severity" disabled={isSubmitting} value={severity.field.value} ref={severity.field.ref}
          onBlur={severity.field.onBlur} onChange={(event) => severity.field.onChange(Number(event.target.value))}
          className="min-h-10 rounded-[7px] border border-input bg-card px-3 text-sm text-foreground disabled:opacity-60">
          {Object.entries(severityLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select>
      </FormField>
      {/* Không khoá ô trong lúc gửi: lỗi GROUP_UNKNOWN về khi form còn đang gửi, và ô bị khoá thì không nhận được
          tiêu điểm. Thân gửi đi đã chốt trước đó nên đổi ô lúc này không đổi gì. */}
      <GroupSelect id="rule-group" emptyLabel="Mọi nhóm" {...group.field} error={errors.group_id?.message}
        hint="Chọn một nhóm thì gồm cả nhóm con. Cảnh báo không gắn Máy nào chỉ khớp “Mọi nhóm”." />
      <div className="grid gap-1.5">
        <CheckGroup legend="Nguồn cảnh báo" labels={sourceLabels} disabled={isSubmitting} field={sources.field} />
        {errors.sources?.message && <p role="alert" className="text-sm text-destructive">{errors.sources.message}</p>}
      </div>
      <FormField id="rule-recipients" label="Người nhận" error={errors.recipients?.message}>
        <textarea id="rule-recipients" rows={5} spellCheck={false} autoCapitalize="none" readOnly={isSubmitting} required
          aria-invalid={Boolean(errors.recipients)}
          aria-describedby={[errors.recipients && "rule-recipients-error", "rule-recipients-hint"].filter(Boolean).join(" ")}
          className="block w-full rounded-[7px] border border-input bg-card px-3 py-2 font-mono text-sm text-foreground aria-invalid:border-destructive"
          {...register("recipients")} />
        <p id="rule-recipients-hint" className="text-xs text-muted-foreground">
          Mỗi dòng một địa chỉ, tối đa {maxRecipients}. Mỗi người nhận một thư riêng.
        </p>
      </FormField>
      <FormField id="rule-digest" label="Gom cảnh báo trong (phút)" error={errors.digest_minutes?.message}>
        <Input id="rule-digest" type="number" inputMode="numeric" min={1} max={5} step={1} readOnly={isSubmitting} required
          aria-invalid={Boolean(errors.digest_minutes)}
          aria-describedby={[errors.digest_minutes && "rule-digest-error", "rule-digest-hint"].filter(Boolean).join(" ")}
          {...register("digest_minutes", { valueAsNumber: true })} />
        <p id="rule-digest-hint" className="text-xs text-muted-foreground">
          Cảnh báo mức Nghiêm trọng được gửi ngay; mức khác gom lại trong khoảng này.
        </p>
      </FormField>
      {!rule && <label className="flex min-h-9 items-center gap-2 text-sm">
        <input type="checkbox" disabled={isSubmitting} className="size-4 accent-primary" {...register("enabled")} />
        Bật quy tắc ngay
      </label>}
      {rule && changesPending && <p className="text-sm text-destructive">
        Gỡ người nhận chưa có hiệu lực cho tới khi đường sang bên gửi email thông.
      </p>}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="outline" disabled={isSubmitting} onClick={onClose}>Huỷ</Button>
        <Button type="submit" disabled={isSubmitting}>{isSubmitting ? "Đang lưu…" : "Lưu quy tắc"}</Button>
      </div>
    </form>
  </ModalDialog>;
}
