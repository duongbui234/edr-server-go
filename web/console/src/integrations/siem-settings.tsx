import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import type { ComponentProps, ReactNode } from "react";
import { useForm, useWatch } from "react-hook-form";
import { severityLabels } from "../alerts/contracts";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField, FormNotice } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import {
  maxPEMBytes, siemConfigSchema, siemFieldError, siemFormSchema, siemSavedSchema, siemTestMessage, siemTestSchema,
  toSaveBody, toSiemForm,
} from "./contracts";
import type { SiemConfig, SiemForm } from "./contracts";

// Phần cấu hình SIEM trên trang Tích hợp (06.22 mục 11), chỉ dựng cho Administrator. Server kiểm quyền lại ở
// mọi lượt gọi; ẩn form với vai trò khác chỉ để họ không thấy nút bấm không dùng được.
export function SiemSettings({ onSaved }: {
  // Gọi sau khi lưu được, để thẻ tình trạng phía trên tải lại.
  onSaved: () => void;
}) {
  const { request } = useAuth();
  const config = useQuery({
    queryKey: ["siem-config"], // Tách khỏi ["integrations"] để tải lại thẻ tình trạng không kéo theo form.
    queryFn: async ({ signal }) => siemConfigSchema.parse(await request<unknown>("/integrations/siem", { signal })),
  });

  // Còn dữ liệu cũ thì giữ form dù lượt tải lại lỗi, để không mất thứ người dùng đang gõ.
  if (config.data) {
    return <SiemEditor config={config.data} onSaved={onSaved} reload={async () => { await config.refetch(); }} />;
  }
  if (config.isError) {
    return <div className="grid max-w-3xl justify-items-start gap-2">
      <FormAlert>{apiErrorMessage(config.error)}</FormAlert>
      <Button variant="outline" onClick={() => void config.refetch()}>Tải lại cấu hình</Button>
    </div>;
  }
  return <p role="status" className="text-sm text-muted-foreground">Đang tải cấu hình SIEM…</p>;
}

// Ngày hết hạn của chứng chỉ, chỉ cần tới ngày.
const dateFormat = new Intl.DateTimeFormat("vi-VN");

// Một chứng chỉ đã lưu thành một câu: tên và hạn, không có nội dung.
function certificateText({ subject, not_after }: { subject: string; not_after: string | null }) {
  return `${subject}, hết hạn ${not_after ? dateFormat.format(new Date(not_after)) : "không rõ"}`;
}

// Form sửa đích SIEM và nút gửi bản thử.
function SiemEditor({ config, onSaved, reload }: {
  config: SiemConfig; // Cấu hình vừa đọc: giá trị ban đầu và số bản gửi lại khi lưu.
  onSaved: () => void; // Như ở SiemSettings.
  reload: () => Promise<void>; // Đọc lại cấu hình, sau khi lưu hoặc khi người khác đã sửa.
}) {
  const { request } = useAuth();
  const [notice, setNotice] = useState(""); // Câu báo đã lưu.
  const [conflict, setConflict] = useState(false); // Người khác đã lưu sau bản đang sửa.
  const [test, setTest] = useState<{ sent: boolean; text: string } | null>(null); // Kết quả bản thử gần nhất.
  const [sending, setSending] = useState(false); // Đang chờ bản thử, có thể tới vài chục giây.
  const noticeRef = useRef<HTMLDivElement>(null);
  const headingId = useId();
  const { register, handleSubmit, reset, setValue, setError, control, formState: { errors, isSubmitting, isDirty } } = useForm<SiemForm>({
    resolver: zodResolver(siemFormSchema), // Chỉ kiểm thứ trang tự biết; giá trị do server kiểm và trả 422.
    defaultValues: toSiemForm(config),
  });
  const caMode = useWatch({ control, name: "ca_mode" }); // Chỉ hiện ô PEM của CA khi nạp mới.
  const clientMode = useWatch({ control, name: "client_mode" }); // Như trên, cho chứng chỉ và khoá.

  // Cấu hình mới (sau khi lưu hay tải lại) thay toàn bộ form, nên PEM vừa gõ, gồm khoá, không còn trong trang.
  useEffect(() => {
    reset(toSiemForm(config));
    setConflict(false);
  }, [config, reset]);

  // Lưu xong thì nút Lưu bị khoá và mất focus, nên đưa focus về câu báo.
  useEffect(() => {
    if (notice) noticeRef.current?.focus();
  }, [notice]);

  async function submit(form: SiemForm) {
    setNotice("");
    setTest(null); // Kết quả cũ thuộc về cấu hình cũ.
    try {
      siemSavedSchema.parse(await request<unknown>("/integrations/siem", { method: "PUT", body: toSaveBody(config, form) }));
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.status === 409 && error.code === "INTEGRATION_VERSION_CONFLICT") {
          setConflict(true);
          return;
        }
        if (error.status === 422) {
          let first = true; // Focus vào ô sai đầu tiên.
          for (const [field, code] of Object.entries(error.fields)) {
            const problem = siemFieldError(field, code);
            if (!problem) continue;
            setError(problem.name, { message: problem.message }, { shouldFocus: first });
            first = false;
          }
          if (!first) return;
        }
      }
      setError("root.server", { message: apiErrorMessage(error) });
      return;
    }
    await reload(); // Đọc lại để thấy tên và hạn của chứng chỉ vừa nạp.
    setNotice("Đã lưu cấu hình.");
    onSaved();
  }

  // Gửi một bản thử bằng cấu hình đã lưu. Không gửi gì từ form: nút chỉ bấm được khi form không có thay đổi.
  async function sendTest() {
    if (sending) return; // Nút không bị khoá trong lúc gửi để giữ focus, nên chặn bấm lặp ở đây.
    setSending(true);
    setTest(null);
    try {
      setTest(siemTestMessage(siemTestSchema.parse(await request<unknown>("/integrations/siem/test", { method: "POST" }))));
    } catch (error) {
      const notConfigured = error instanceof ApiError && error.code === "SIEM_NOT_CONFIGURED";
      setTest({ sent: false, text: notConfigured ? "Chưa khai SIEM. Hãy lưu cấu hình trước." : apiErrorMessage(error) });
    } finally {
      setSending(false);
    }
  }

  // Đọc tệp PEM người dùng chọn vào đúng ô chữ, để họ thấy thứ sẽ gửi.
  async function readFile(name: "ca_pem" | "cert_pem" | "key_pem", input: HTMLInputElement) {
    const file = input.files?.[0];
    if (!file) return;
    input.value = ""; // Chọn lại đúng tệp đó (sau khi sửa tệp) vẫn phát sự kiện.
    if (file.size > maxPEMBytes) {
      setError(name, { message: "Tệp lớn hơn 64 KiB." });
      return;
    }
    setValue(name, await file.text(), { shouldDirty: true, shouldValidate: true });
  }

  const storedCA = config.ca.length > 0;
  const storedClient = config.client_certificate;
  const testBlocked = config.version === 0 || isDirty; // Bản thử dùng cấu hình đã lưu, không dùng form.
  const destinationHint = storedClient ? "siem-destination-hint" : undefined; // Nối lời nhắc vào ô địa chỉ, cổng.

  // Thuộc tính chung của một ô PEM.
  const pemField = (name: "ca_pem" | "cert_pem" | "key_pem", label: string, fileLabel: string) => (
    <FormField id={`siem-${name}`} label={label} error={errors[name]?.message}>
      <textarea id={`siem-${name}`} rows={5} spellCheck={false} autoComplete="off" readOnly={isSubmitting} required
        aria-invalid={Boolean(errors[name])} aria-describedby={errors[name] ? `siem-${name}-error` : undefined}
        className="block w-full rounded-[7px] border border-input bg-card px-3 py-2 font-mono text-xs text-foreground aria-invalid:border-destructive"
        {...register(name)} />
      <label htmlFor={`siem-${name}-file`} className="text-xs text-muted-foreground">{fileLabel}</label>
      <Input id={`siem-${name}-file`} type="file" accept=".pem,.crt,.cer,.key" disabled={isSubmitting}
        onChange={(event) => void readFile(name, event.target)} />
    </FormField>
  );

  return (
    <form noValidate aria-labelledby={headingId} aria-busy={isSubmitting} onSubmit={handleSubmit(submit)}
      className="grid max-w-3xl gap-5 rounded-lg border border-border bg-card p-4 sm:p-5">
      <h2 id={headingId} className="font-semibold">Cấu hình SIEM</h2>
      {!config.secret_readable && <FormAlert>Không mở được khoá đã lưu, hãy nạp lại chứng chỉ và khoá.</FormAlert>}
      {errors.root?.server?.message && <FormAlert>{errors.root.server.message}</FormAlert>}
      {conflict && <div className="grid justify-items-start gap-2">
        <FormAlert>Cấu hình đã được người khác lưu. Tải lại để xem bản mới rồi sửa tiếp.</FormAlert>
        <Button variant="outline" onClick={() => { setTest(null); setNotice(""); void reload(); }}>Tải lại cấu hình</Button>
      </div>}

      <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_8rem]">
        <FormField id="siem-host" label="Địa chỉ SIEM" error={errors.host?.message}>
          <Input id="siem-host" spellCheck={false} autoCapitalize="none" autoComplete="off" readOnly={isSubmitting} required
            aria-invalid={Boolean(errors.host)}
            aria-describedby={describedBy(errors.host && "siem-host-error", destinationHint)}
            {...register("host")} />
        </FormField>
        <FormField id="siem-port" label="Cổng" error={errors.port?.message}>
          <Input id="siem-port" type="number" inputMode="numeric" step={1} readOnly={isSubmitting} required
            aria-invalid={Boolean(errors.port)}
            aria-describedby={describedBy(errors.port && "siem-port-error", destinationHint)}
            {...register("port", { valueAsNumber: true })} />
        </FormField>
      </div>
      {storedClient && <p id="siem-destination-hint" className="text-xs text-muted-foreground">
        Đổi địa chỉ, cổng hoặc CA thì phải nạp lại chứng chỉ và khoá phía EDR.
      </p>}

      <FormField id="siem-min-severity" label="Mức độ tối thiểu" error={errors.min_severity?.message}>
        <select id="siem-min-severity" disabled={isSubmitting}
          aria-invalid={Boolean(errors.min_severity)}
          aria-describedby={errors.min_severity ? "siem-min-severity-error" : undefined}
          className="min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground aria-invalid:border-destructive sm:w-60"
          {...register("min_severity", { valueAsNumber: true })}>
          {Object.entries(severityLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select>
      </FormField>

      <div className="grid gap-1">
        {/* role="switch": trình đọc màn hình đọc là công tắc bật, tắt thay vì ô đánh dấu. */}
        <label className="inline-flex min-h-9 items-center gap-2 text-sm font-semibold">
          <input type="checkbox" role="switch" className="size-4 accent-primary" disabled={isSubmitting}
            aria-describedby="siem-enabled-hint" {...register("enabled")} />
          Bật gửi cảnh báo tới SIEM
        </label>
        <p id="siem-enabled-hint" className="text-xs text-muted-foreground">
          Chỉ gửi cảnh báo phát từ lúc bật. Cảnh báo phát trong lúc tắt không tự gửi.
        </p>
      </div>

      <Choices legend="Chứng chỉ CA của SIEM" error={errors.ca_mode?.message} errorId="siem-ca_mode-error">
        {storedCA && <ul className="text-sm text-muted-foreground">
          {config.ca.map((certificate, index) => <li key={index}>Đã lưu: {certificateText(certificate)}</li>)}
        </ul>}
        {storedCA && <Radio value="keep" label="Giữ CA nội bộ đã lưu" {...register("ca_mode")} />}
        <Radio value="system" label="Dùng CA của hệ thống" {...register("ca_mode")} />
        <Radio value="custom" label={storedCA ? "Thay bằng CA khác" : "Dùng CA nội bộ"} {...register("ca_mode")} />
        {caMode === "custom" && pemField("ca_pem", "CA dạng PEM", "Chọn tệp CA")}
      </Choices>

      <Choices legend="Chứng chỉ phía EDR" error={errors.client_mode?.message} errorId="siem-client_mode-error">
        {storedClient && <p className="text-sm text-muted-foreground">Đã lưu: {certificateText(storedClient)}</p>}
        {storedClient && <Radio value="keep" label="Giữ chứng chỉ đã lưu" {...register("client_mode")} />}
        <Radio value="none" label={storedClient ? "Bỏ chứng chỉ phía EDR" : "Không dùng"} {...register("client_mode")} />
        <Radio value="upload" label={storedClient ? "Nạp chứng chỉ và khoá mới" : "Nạp chứng chỉ và khoá"} {...register("client_mode")} />
        {clientMode === "upload" && <>
          {pemField("cert_pem", "Chứng chỉ (PEM)", "Chọn tệp chứng chỉ")}
          {pemField("key_pem", "Khoá riêng (PEM)", "Chọn tệp khoá")}
        </>}
      </Choices>

      {notice && <div ref={noticeRef} tabIndex={-1}><FormNotice>{notice}</FormNotice></div>}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="outline" disabled={isSubmitting || !isDirty} onClick={() => reset(toSiemForm(config))}>Hoàn tác</Button>
        <Button type="submit" disabled={isSubmitting || !isDirty}>{isSubmitting ? "Đang lưu…" : "Lưu cấu hình"}</Button>
      </div>

      <div className="grid justify-items-start gap-2 border-t border-border pt-4">
        <Button variant="outline" disabled={testBlocked || isSubmitting} aria-busy={sending}
          aria-describedby="siem-test-hint" onClick={() => void sendTest()}>
          {sending ? "Đang gửi…" : "Gửi bản thử"}
        </Button>
        <p id="siem-test-hint" className="text-xs text-muted-foreground">
          {testBlocked ? "Lưu cấu hình trước rồi mới gửi bản thử." : "Gửi một dòng thử tới đích đã lưu, kể cả khi đang tắt."}
        </p>
        {test && (test.sent ? <FormNotice>{test.text}</FormNotice> : <FormAlert>{test.text}</FormAlert>)}
      </div>
    </form>
  );
}

// describedBy ghép các ID mô tả của một ô; không có ID nào thì bỏ hẳn thuộc tính.
function describedBy(...ids: (string | undefined | false)[]) {
  return ids.filter(Boolean).join(" ") || undefined;
}

// Một nhóm lựa chọn có tiêu đề. Lỗi của cả nhóm gắn vào fieldset để trình đọc màn hình đọc cùng tên nhóm.
function Choices({ legend, error, errorId, children }: {
  legend: string; // Tên nhóm.
  error: string | undefined; // Câu lỗi của cả nhóm, ví dụ phải nạp lại khoá.
  errorId: string; // ID của câu lỗi.
  children: ReactNode; // Các nút chọn và ô đi kèm.
}) {
  return <fieldset aria-describedby={error ? errorId : undefined} className="grid gap-2">
    <legend className="mb-2 text-sm font-semibold">{legend}</legend>
    {error && <p id={errorId} role="alert" className="text-sm text-destructive">{error}</p>}
    {children}
  </fieldset>;
}

// Một nút chọn kèm nhãn. Các thuộc tính còn lại (name, ref, onChange) do react-hook-form cấp.
function Radio({ label, ...props }: ComponentProps<"input"> & { label: string }) {
  return <label className="inline-flex min-h-9 items-center gap-2 text-sm">
    <input type="radio" className="size-4 accent-primary" {...props} />
    {label}
  </label>;
}
