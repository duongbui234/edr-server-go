import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField, FormNotice, PasswordInput } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { maxPEMBytes } from "./contracts";
import { certificateText, Choices, describedBy, PEMField, Radio } from "./form-parts";
import {
  portForMode, recipientError, smtpConfigSchema, smtpFieldError, smtpFormSchema, smtpRefusal, smtpSavedSchema,
  smtpTestFormSchema, smtpTestMessage, smtpTestSchema, toSmtpForm, toSmtpSaveBody,
} from "./smtp-contracts";
import type { SmtpConfig, SmtpForm, SmtpTestForm, TLSMode } from "./smtp-contracts";

// Phần cấu hình máy chủ email trên trang Tích hợp (06.22 mục 26), chỉ dựng cho Administrator. Server kiểm quyền
// lại ở mọi lượt gọi, gồm cả việc phạm vi phải là toàn bộ nhóm.
export function SmtpSettings({ onSaved }: {
  // Gọi sau khi lưu được, để thẻ Email phía trên tải lại.
  onSaved: () => void;
}) {
  const { request } = useAuth();
  const config = useQuery({
    queryKey: ["smtp-config"], // Tách khỏi ["integrations"] để tải lại thẻ tình trạng không kéo theo form.
    queryFn: async ({ signal }) => smtpConfigSchema.parse(await request<unknown>("/integrations/smtp", { signal })),
  });

  // Còn dữ liệu cũ thì giữ form dù lượt tải lại lỗi, để không mất thứ người dùng đang gõ.
  if (config.data) {
    return <SmtpEditor config={config.data} onSaved={onSaved} reload={async () => { await config.refetch(); }} />;
  }
  if (config.isError) {
    return <div className="grid max-w-3xl justify-items-start gap-2">
      <FormAlert>{apiErrorMessage(config.error)}</FormAlert>
      <Button variant="outline" onClick={() => void config.refetch()}>Tải lại cấu hình email</Button>
    </div>;
  }
  return <p role="status" className="text-sm text-muted-foreground">Đang tải cấu hình email…</p>;
}

// Form sửa máy chủ email và form gửi thư thử. Hai form riêng: Enter ở ô "Gửi thử tới" không được lưu cấu hình.
function SmtpEditor({ config, onSaved, reload }: {
  config: SmtpConfig; // Cấu hình vừa đọc: giá trị ban đầu và số bản gửi lại khi lưu.
  onSaved: () => void; // Như ở SmtpSettings.
  reload: () => Promise<void>; // Đọc lại cấu hình, sau khi lưu hoặc khi người khác đã sửa.
}) {
  const { request } = useAuth();
  const [notice, setNotice] = useState(""); // Câu báo đã lưu.
  const [conflict, setConflict] = useState(false); // Người khác đã lưu sau bản đang sửa.
  const [result, setResult] = useState<{ accepted: boolean; text: string } | null>(null); // Kết quả thư thử gần nhất.
  const [sending, setSending] = useState(false); // Đang chờ máy chủ thư, có thể tới vài chục giây.
  const noticeRef = useRef<HTMLDivElement>(null);
  const headingId = useId();
  const testHeadingId = useId();
  const {
    register, handleSubmit, reset, setValue, getValues, setError, control, formState: { errors, isSubmitting, isDirty },
  } = useForm<SmtpForm>({
    resolver: zodResolver(smtpFormSchema), // Chỉ kiểm thứ trang tự biết; giá trị do server kiểm và trả 422.
    defaultValues: toSmtpForm(config),
  });
  const test = useForm<SmtpTestForm>({ resolver: zodResolver(smtpTestFormSchema), defaultValues: { recipient: "" } });
  const caMode = useWatch({ control, name: "ca_mode" }); // Chỉ hiện ô PEM của CA khi nạp mới.

  // Cấu hình mới (sau khi lưu hay tải lại) thay toàn bộ form, nên mật khẩu và PEM vừa gõ không còn trong trang.
  useEffect(() => {
    reset(toSmtpForm(config));
    setConflict(false);
  }, [config, reset]);

  // Lưu xong thì nút Lưu bị khoá và mất focus, nên đưa focus về câu báo.
  useEffect(() => {
    if (notice) noticeRef.current?.focus();
  }, [notice]);

  async function save(form: SmtpForm) {
    setNotice("");
    setResult(null); // Kết quả cũ thuộc về cấu hình cũ.
    try {
      smtpSavedSchema.parse(await request<unknown>("/integrations/smtp", { method: "PUT", body: toSmtpSaveBody(config, form) }));
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.status === 409 && error.code === "INTEGRATION_VERSION_CONFLICT") {
          setConflict(true);
          return;
        }
        if (error.status === 422) {
          let first = true; // Focus vào ô sai đầu tiên.
          for (const [field, code] of Object.entries(error.fields)) {
            const problem = smtpFieldError(field, code);
            if (!problem) continue;
            setError(problem.name, { message: problem.message }, { shouldFocus: first });
            first = false;
          }
          if (!first) return;
        }
      }
      const refusal = error instanceof ApiError ? smtpRefusal(error.code) : undefined;
      setError("root.server", { message: refusal ?? apiErrorMessage(error) });
      return;
    }
    await reload(); // Đọc lại để thấy bản mới, và để mật khẩu vừa gõ rời khỏi form.
    setNotice("Đã lưu cấu hình email.");
    onSaved();
  }

  // Gửi một thư thử bằng cấu hình đã lưu. Nút chỉ bấm được khi form cấu hình không có thay đổi.
  async function sendTest({ recipient }: SmtpTestForm) {
    // Nút không bị khoá trong lúc gửi để giữ focus, nên chặn lượt bấm lặp ở đây.
    if (testBlocked || sending) return;
    setSending(true);
    setResult(null);
    try {
      const out = await request<unknown>("/integrations/smtp/test", { method: "POST", body: { recipient: recipient.trim() } });
      setResult(smtpTestMessage(smtpTestSchema.parse(out)));
    } catch (error) {
      if (error instanceof ApiError && error.status === 422 && error.fields.recipient) {
        test.setError("recipient", { message: recipientError(error.fields.recipient) }, { shouldFocus: true });
        return;
      }
      const refusal = error instanceof ApiError ? smtpRefusal(error.code) : undefined;
      setResult({ accepted: false, text: refusal ?? apiErrorMessage(error) });
    } finally {
      setSending(false);
    }
  }

  // Đọc tệp CA người dùng chọn vào ô chữ.
  async function readFile(input: HTMLInputElement) {
    const file = input.files?.[0];
    if (!file) return;
    input.value = ""; // Chọn lại đúng tệp đó (sau khi sửa tệp) vẫn phát sự kiện.
    if (file.size > maxPEMBytes) {
      setError("ca_pem", { message: "Tệp lớn hơn 64 KiB." });
      return;
    }
    setValue("ca_pem", await file.text(), { shouldDirty: true, shouldValidate: true });
  }

  const storedCA = config.ca.length > 0;
  const testBlocked = config.version === 0 || isDirty; // Thư thử dùng cấu hình đã lưu, không dùng form.
  const passwordHint = config.has_password ? "smtp-password-hint" : undefined;

  // Thuộc tính chung của một ô chữ: ID, lỗi và trạng thái khoá lúc đang lưu.
  const textField = (name: "host" | "username" | "from_address", ...hints: (string | undefined)[]) => ({
    id: `smtp-${name}`,
    spellCheck: false,
    autoCapitalize: "none",
    autoComplete: "off", // Không để trình duyệt điền tài khoản đăng nhập Console vào đây.
    readOnly: isSubmitting,
    "aria-invalid": Boolean(errors[name]),
    "aria-describedby": describedBy(errors[name] && `smtp-${name}-error`, ...hints),
    ...register(name),
  });

  return (
    <div className="grid max-w-3xl gap-5 rounded-lg border border-border bg-card p-4 sm:p-5">
      <form noValidate aria-labelledby={headingId} aria-busy={isSubmitting} onSubmit={handleSubmit(save)} className="grid gap-5">
        <h2 id={headingId} className="font-semibold">Cấu hình email</h2>
        {!config.secret_readable && <FormAlert>Không mở được mật khẩu đã lưu, hãy nhập lại.</FormAlert>}
        {errors.root?.server?.message && <FormAlert>{errors.root.server.message}</FormAlert>}
        {conflict && <div className="grid justify-items-start gap-2">
          <FormAlert>Cấu hình đã được người khác lưu. Tải lại để xem bản mới rồi sửa tiếp.</FormAlert>
          <Button variant="outline" onClick={() => { setResult(null); setNotice(""); void reload(); }}>Tải lại cấu hình email</Button>
        </div>}

        <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_8rem]">
          <FormField id="smtp-host" label="Địa chỉ máy chủ" error={errors.host?.message}>
            <Input required {...textField("host")} />
          </FormField>
          <FormField id="smtp-port" label="Cổng" error={errors.port?.message}>
            <Input id="smtp-port" type="number" inputMode="numeric" step={1} readOnly={isSubmitting} required
              aria-invalid={Boolean(errors.port)} aria-describedby={errors.port ? "smtp-port-error" : undefined}
              {...register("port", { valueAsNumber: true })} />
          </FormField>
        </div>

        <Choices legend="Mã hoá" error={errors.tls_mode?.message} errorId="smtp-tls_mode-error">
          {/* Chọn chế độ thì gợi ý cổng thường dùng của chế độ đó. */}
          {([["implicit", "TLS ngay (thường cổng 465)"], ["starttls", "STARTTLS bắt buộc (thường cổng 587)"]] as const)
            .map(([mode, label]) => <Radio key={mode} value={mode} label={label} disabled={isSubmitting}
              {...register("tls_mode", {
                onChange: () => setValue("port", portForMode(getValues("tls_mode") as TLSMode, getValues("port")),
                  { shouldDirty: true }),
              })} />)}
        </Choices>

        <Choices legend="Chứng chỉ CA của máy chủ email" error={errors.ca_mode?.message} errorId="smtp-ca_mode-error">
          {storedCA && <ul className="text-sm text-muted-foreground">
            {config.ca.map((certificate, index) => <li key={index}>Đã lưu: {certificateText(certificate)}</li>)}
          </ul>}
          {storedCA && <Radio value="keep" label="Giữ CA nội bộ đã lưu" {...register("ca_mode")} />}
          <Radio value="system" label="Dùng CA của hệ thống" {...register("ca_mode")} />
          <Radio value="custom" label={storedCA ? "Thay bằng CA khác" : "Dùng CA nội bộ"} {...register("ca_mode")} />
          {caMode === "custom" && <PEMField id="smtp-ca_pem" label="CA dạng PEM" fileLabel="Chọn tệp CA"
            error={errors.ca_pem?.message} busy={isSubmitting} field={register("ca_pem")}
            onFile={(input) => void readFile(input)} />}
        </Choices>

        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="smtp-username" label="Tên đăng nhập" error={errors.username?.message}>
            <Input {...textField("username", "smtp-username-hint")} />
            <p id="smtp-username-hint" className="text-xs text-muted-foreground">Để trống nếu máy chủ không đòi đăng nhập.</p>
          </FormField>
          <FormField id="smtp-password" label="Mật khẩu" error={errors.password?.message}>
            {/* new-password: trình duyệt không tự điền mật khẩu đăng nhập Console. */}
            <PasswordInput id="smtp-password" autoComplete="new-password" readOnly={isSubmitting}
              aria-invalid={Boolean(errors.password)}
              aria-describedby={describedBy(errors.password && "smtp-password-error", passwordHint)}
              {...register("password")} />
            {passwordHint && <p id={passwordHint} className="text-xs text-muted-foreground">
              Đã lưu. Để trống để giữ; đổi địa chỉ, cổng, CA hoặc tên đăng nhập thì phải nhập lại.
            </p>}
          </FormField>
        </div>

        <FormField id="smtp-from_address" label="Địa chỉ gửi" error={errors.from_address?.message}>
          <Input type="email" required {...textField("from_address")} />
        </FormField>

        <div className="grid gap-1">
          {/* role="switch": trình đọc màn hình đọc là công tắc bật, tắt thay vì ô đánh dấu. */}
          <label className="inline-flex min-h-9 items-center gap-2 text-sm font-semibold">
            <input type="checkbox" role="switch" className="size-4 accent-primary" disabled={isSubmitting}
              aria-describedby="smtp-enabled-hint" {...register("enabled")} />
            Bật gửi email
          </label>
          <p id="smtp-enabled-hint" className="text-xs text-muted-foreground">
            Tắt thì không thư nào đi; thư chờ quá 24 giờ bị bỏ.
          </p>
        </div>

        {notice && <div ref={noticeRef} tabIndex={-1}><FormNotice>{notice}</FormNotice></div>}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="outline" disabled={isSubmitting || !isDirty} onClick={() => reset(toSmtpForm(config))}>Hoàn tác</Button>
          <Button type="submit" disabled={isSubmitting || !isDirty}>{isSubmitting ? "Đang lưu…" : "Lưu cấu hình"}</Button>
        </div>
      </form>

      <form noValidate aria-labelledby={testHeadingId} onSubmit={test.handleSubmit(sendTest)}
        className="grid justify-items-start gap-2 border-t border-border pt-4">
        <h3 id={testHeadingId} className="text-sm font-semibold">Gửi thư thử</h3>
        <div className="w-full sm:w-96">
          <FormField id="smtp-recipient" label="Gửi thử tới" error={test.formState.errors.recipient?.message}>
            <Input id="smtp-recipient" type="email" spellCheck={false} autoCapitalize="none" autoComplete="off"
              aria-invalid={Boolean(test.formState.errors.recipient)}
              aria-describedby={describedBy(test.formState.errors.recipient && "smtp-recipient-error", "smtp-test-hint")}
              {...test.register("recipient")} />
          </FormField>
        </div>
        <Button type="submit" variant="outline" disabled={testBlocked || isSubmitting} aria-busy={sending}>
          {sending ? "Đang gửi…" : "Gửi thử"}
        </Button>
        <p id="smtp-test-hint" className="text-xs text-muted-foreground">
          {testBlocked ? "Lưu cấu hình trước rồi mới gửi thử." : "Gửi một thư bằng cấu hình đã lưu, kể cả khi đang tắt."}
        </p>
        {result && (result.accepted ? <FormNotice>{result.text}</FormNotice> : <FormAlert>{result.text}</FormAlert>)}
      </form>
    </div>
  );
}
