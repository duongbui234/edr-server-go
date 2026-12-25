import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useId, useMemo } from "react";
import { useForm, useWatch } from "react-hook-form";
import { FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import type { EntryKind, ListSection, PolicyEntry } from "./contracts";
import {
  entryFormSchema, entryProblemText, isWideFolder, kindLabels, kindsOf, listLabels, unquote, wideFolderText, type EntryFormValues,
} from "./list-policy";
import { lowerFirst } from "./ref-name";

const valueLabels: Readonly<Record<EntryKind, string>> = { folder: "Đường dẫn thư mục", file: "Đường dẫn tệp", sha256: "Mã SHA-256 của tệp" };

// Câu nhắc cố định dưới ô giá trị (LLD 9.4 mục 3.1 và 10).
function valueHelp(section: ListSection, kind: EntryKind): string {
  const blocks = section === "app_blocks";
  if (kind === "sha256") return blocks ? "64 ký tự. Đổi tên hay dời tệp thì vẫn bị chặn." : "64 ký tự. Không làm quét nhanh hơn.";
  if (kind === "folder") return "Ví dụ D:\\SaoLuu, gồm mọi thư mục con. Ghi đường dẫn thật, không ghi đường dẫn đi qua liên kết.";
  return `Ví dụ ${blocks ? "C:\\CongCu\\psexec.exe" : "C:\\KeToan\\ketoan.exe"}. Ghi đường dẫn thật, không ghi đường dẫn đi qua liên kết.`;
}

// Biểu mẫu thêm một mục, hoặc sửa mục đang có, vào danh sách đang sửa trên trang. Chưa gửi gì lên server. Nơi vẽ đổi key để
// chuyển sang mục khác.
//
// - entry:    mục đang sửa; vắng là thêm mới.
// - problems: mã lý do server vừa từ chối mục đang sửa.
// - lockID:   id của câu nói nhóm nào đang khoá danh sách; vắng thì sửa được.
// - valueID:  id của ô giá trị, để nơi vẽ đưa tiêu điểm tới.
// - onTyping: ô đang có chữ chưa đưa vào danh sách hay không. Phải là hàm ổn định.
// - onSubmit: nhận mục đã chuẩn hoá.
// - onCancel: thôi sửa mục đang có; vắng khi thêm mới.
export function EntryForm({ section, entry, problems, lockID, valueID, onTyping, onSubmit, onCancel }: {
  section: ListSection;
  entry?: PolicyEntry;
  problems: readonly string[];
  lockID?: string;
  valueID: string;
  onTyping: (typing: boolean) => void;
  onSubmit: (entry: PolicyEntry) => void;
  onCancel?: () => void;
}) {
  const kindID = useId();
  const noteID = useId();
  const kinds = kindsOf(section);
  const { register, handleSubmit, control, reset, setError, setValue, formState: { errors, isDirty } } = useForm<EntryFormValues, unknown, PolicyEntry>({
    resolver: useMemo(() => zodResolver(entryFormSchema(section)), [section]),
    defaultValues: entry ?? { kind: kinds[0], value: "", note: "" },
  });
  const { kind, value, note } = useWatch({ control }) as EntryFormValues;
  const typing = entry ? isDirty : Boolean(value.trim() || note.trim());
  useEffect(() => {
    onTyping(typing);
    return () => onTyping(false);
  }, [typing, onTyping]);
  // Mở một mục server vừa từ chối thì lý do hiện ngay dưới ô phải sửa.
  useEffect(() => {
    for (const field of ["value", "note"] as const) {
      const reasons = problems.filter((reason) => reason.startsWith("note_") === (field === "note"));
      if (reasons.length > 0) setError(field, { message: reasons.map((reason) => entryProblemText(section, reason)).join(" ") });
    }
  }, [problems, section, setError]);
  const wide = isWideFolder(kind, value);
  const name = lowerFirst(listLabels[section]);
  const described = (id: string, ...parts: (string | false | undefined)[]) => parts.filter(Boolean).map((part) => `${id}-${part}`).join(" ") || undefined;

  return <form noValidate aria-label={entry ? `Sửa một mục ${name}` : `Thêm mục ${name}`} className="rounded-[7px] border border-border bg-muted p-3"
    onSubmit={handleSubmit((entry) => {
      reset({ kind: entry.kind, value: "", note: "" }); // Giữ loại, để thêm liền nhiều mục cùng loại.
      onSubmit(entry);
    })}>
    <fieldset disabled={lockID !== undefined} aria-describedby={lockID} className="grid items-start gap-3 disabled:opacity-60 sm:grid-cols-[9rem_minmax(0,1fr)]">
      <legend className="mb-2 text-sm font-semibold">{entry ? "Sửa mục" : "Thêm mục"}</legend>
      <FormField id={kindID} label="Loại">
        <select id={kindID} className="min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground" {...register("kind")}>
          {kinds.map((kind) => <option key={kind} value={kind}>{kindLabels[kind]}</option>)}
        </select>
      </FormField>
      <FormField id={valueID} label={valueLabels[kind]} error={errors.value?.message}>
        <Input id={valueID} autoComplete="off" autoCapitalize="none" spellCheck={false} required aria-invalid={Boolean(errors.value)}
          aria-describedby={described(valueID, "help", wide && "wide", errors.value && "error")}
          {...register("value", { onChange: (event) => {
            const shown = unquote(event.target.value); // Dán từ "Copy as path" của Windows thì có dấu nháy bọc ngoài.
            if (shown !== event.target.value) setValue("value", shown, { shouldDirty: true });
          } })} />
        <p id={`${valueID}-help`} className="text-xs text-muted-foreground">{valueHelp(section, kind)}</p>
        <div role="status">{wide && <p id={`${valueID}-wide`} className="text-sm font-semibold wrap-anywhere">{wideFolderText(value)}</p>}</div>
      </FormField>
      <div className="sm:col-span-2">
        <FormField id={noteID} label="Ghi chú" error={errors.note?.message}>
          <Input id={noteID} autoComplete="off" required aria-invalid={Boolean(errors.note)} aria-describedby={described(noteID, "help", errors.note && "error")}
            {...register("note")} />
          <p id={`${noteID}-help`} className="text-xs text-muted-foreground">Vì sao có mục này, tối đa 200 ký tự.</p>
        </FormField>
      </div>
      <div className="flex flex-wrap gap-2 sm:col-span-2">
        <Button type="submit" variant="outline">{entry ? "Cập nhật mục" : "Thêm vào danh sách"}</Button>
        {onCancel && <Button variant="outline" onClick={onCancel}>Thôi sửa</Button>}
      </div>
    </fieldset>
  </form>;
}
