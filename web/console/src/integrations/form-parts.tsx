import type { ComponentProps, ReactNode } from "react";
import { FormField } from "../components/auth-form";
import { Input } from "../components/ui/input";

// Các mảnh form dùng chung cho cấu hình SIEM và máy chủ email trên trang Tích hợp.

// describedBy ghép các ID mô tả của một ô; không có ID nào thì bỏ hẳn thuộc tính.
export function describedBy(...ids: (string | undefined | false)[]) {
  return ids.filter(Boolean).join(" ") || undefined;
}

// Ngày hết hạn của chứng chỉ, chỉ cần tới ngày.
const dateFormat = new Intl.DateTimeFormat("vi-VN");

// Một chứng chỉ đã lưu thành một câu: tên và hạn, không có nội dung.
export function certificateText({ subject, not_after }: { subject: string; not_after: string | null }) {
  return `${subject}, hết hạn ${not_after ? dateFormat.format(new Date(not_after)) : "không rõ"}`;
}

// Một ô dán PEM kèm nút chọn tệp. Chọn tệp thì form đổ nội dung vào ô, để người dùng thấy đúng thứ sẽ gửi.
export function PEMField({ id, label, fileLabel, error, busy, field, onFile }: {
  id: string; // ID của ô; nhãn và câu lỗi nối theo nó.
  label: string; // Tên ô.
  fileLabel: string; // Tên nút chọn tệp.
  error: string | undefined; // Câu lỗi của ô.
  busy: boolean; // Đang lưu: không sửa được.
  field: ComponentProps<"textarea">; // name, ref, onChange, onBlur do react-hook-form cấp.
  onFile: (input: HTMLInputElement) => void; // Người dùng vừa chọn tệp.
}) {
  return <FormField id={id} label={label} error={error}>
    <textarea id={id} rows={5} spellCheck={false} autoComplete="off" readOnly={busy} required
      aria-invalid={Boolean(error)} aria-describedby={error ? `${id}-error` : undefined}
      className="block w-full rounded-[7px] border border-input bg-card px-3 py-2 font-mono text-xs text-foreground aria-invalid:border-destructive"
      {...field} />
    <label htmlFor={`${id}-file`} className="text-xs text-muted-foreground">{fileLabel}</label>
    <Input id={`${id}-file`} type="file" accept=".pem,.crt,.cer,.key" disabled={busy}
      onChange={(event) => onFile(event.target)} />
  </FormField>;
}

// Một nhóm lựa chọn có tiêu đề. Lỗi của cả nhóm gắn vào fieldset để trình đọc màn hình đọc cùng tên nhóm.
export function Choices({ legend, error, errorId, children }: {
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
export function Radio({ label, ...props }: ComponentProps<"input"> & { label: string }) {
  return <label className="inline-flex min-h-9 items-center gap-2 text-sm">
    <input type="radio" className="size-4 accent-primary" {...props} />
    {label}
  </label>;
}
