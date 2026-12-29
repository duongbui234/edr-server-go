import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { z } from "zod";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField, FormNotice } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import {
  columnName, fileProblemText, importPath, importSchema, iocErrorMessage, isStix, maxIocFileBytes, maxStixFileBytes, removesMostOf,
  skipReasonText, skipSentences, type IocImport, type IocList,
} from "./contracts";

const number = new Intl.NumberFormat("vi-VN");
// Lớp Tailwind của ô chọn, cùng cỡ và viền với Input.
const selectClass = "min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground";

// Form nhập: list rỗng là tạo danh sách mới với tên ở name.
function formSchema(lists: readonly IocList[]) {
  return z.object({
    list: z.string(), // ID danh sách có sẵn, hoặc rỗng.
    name: z.string(),
    files: z.custom<FileList | undefined>(), // Ô chọn tệp.
  }).superRefine(({ list, name, files }, context) => {
    const trimmed = name.trim();
    if (!list) {
      const same = lists.find((other) => other.name.toLowerCase() === trimmed.toLowerCase());
      const problem = !trimmed ? "Đặt tên cho danh sách mới."
        : [...trimmed].length > 100 ? "Tên dài quá 100 ký tự."
          // Danh sách của nguồn không có ở ô chọn, nên không khuyên chọn nó.
          : same?.source_id ? "Tên này là danh sách của một nguồn TAXII. Đặt tên khác."
            : same ? "Đã có danh sách tên này. Chọn nó ở ô “Nhập vào danh sách” để thay nội dung." : "";
      if (problem) context.addIssue({ code: "custom", path: ["name"], message: problem });
    }
    const file = files?.[0];
    const problem = !file ? "Chọn một tệp CSV hoặc STIX."
      : isStix(file.name) && file.size > maxStixFileBytes ? "Tệp STIX lớn hơn 16 MiB."
        : !isStix(file.name) && file.size > maxIocFileBytes ? "Tệp lớn hơn 3 MiB."
          : [...file.name].length > 255 ? "Tên tệp dài quá 255 ký tự." : "";
    if (problem) context.addIssue({ code: "custom", path: ["files"], message: problem });
  });
}
type Form = z.infer<ReturnType<typeof formSchema>>;

// Tệp đã đọc vào bộ nhớ cùng kết quả kiểm: bấm Nhập gửi đúng các byte đã kiểm, với đúng revision đã so.
type Checked = { key: string; list: string; file: string; content: Blob; revision: number; result: IocImport };

// Số của một lần kiểm, viết thành câu người đọc lướt được. stix: tệp đang kiểm là STIX, nên đơn vị đếm
// là giá trị thay cho dòng và có thêm số chỉ dấu, số bỏ qua.
function Summary({ summary, stix }: { summary: IocImport["summary"]; stix: boolean }) {
  const unit = stix ? "giá trị" : "dòng";
  const notes = [
    ...skipSentences(summary.skipped),
    summary.other_objects > 0 && `${number.format(summary.other_objects)} đối tượng không phải chỉ dấu.`,
    summary.revived > 0 && `${number.format(summary.revived)} IoC đã thu hồi sẽ có hiệu lực lại.`,
    summary.duplicated > 0 && `${number.format(summary.duplicated)} ${unit} trùng đã gộp.`,
    summary.expired > 0 && `${number.format(summary.expired)} ${unit} đã hết hạn, sẽ không được đối chiếu.`,
    summary.excluded > 0 && `${number.format(summary.excluded)} giá trị nằm trong danh sách loại trừ, sẽ không được đối chiếu.`,
    summary.ignored_columns.length > 0 && `Cột không đọc: ${summary.ignored_columns.join(", ")}.`,
  ].filter((note): note is string => Boolean(note));
  return <div className="space-y-1 text-sm">
    {stix && <p className="font-semibold">
      Nhận {number.format(summary.added + summary.kept)} giá trị từ {number.format(summary.indicators)} chỉ dấu.
    </p>}
    <p className="font-semibold">
      Thêm {number.format(summary.added)}, giữ {number.format(summary.kept)}, bỏ {number.format(summary.removed)}.
      Sau khi nhập có {number.format(summary.active_total)} IoC đang hiệu lực.
    </p>
    {notes.map((note) => <p key={note} className="text-muted-foreground">{note}</p>)}
  </div>;
}

// Bảng lỗi của một tệp bị từ chối. Tệp CSV theo số dòng và cột. Tệp STIX: dòng đầu là lý do cả tệp
// bị từ chối, các dòng sau (nếu có) là chỉ dấu hay giá trị bị bỏ, theo thứ tự đối tượng.
function FileProblems({ error }: { error: ApiError }) {
  const stix = error.fileProblems.some((problem) => problem.code.startsWith("STIX_"));
  return <div className="space-y-2">
    <p className="text-sm font-semibold">
      {number.format(error.fileProblemCount)} lỗi{error.fileProblemCount > error.fileProblems.length
        ? `, hiện ${number.format(error.fileProblems.length)} lỗi đầu` : ""}.
    </p>
    <div role="region" aria-label="Lỗi của tệp" tabIndex={0} className="max-h-96 overflow-auto rounded-lg border border-border">
      <table className="w-full text-left text-sm">
        <caption className="sr-only">{stix ? "Lý do tệp bị từ chối và các chỗ bị bỏ" : "Lỗi của tệp theo số dòng"}</caption>
        <thead className="bg-muted text-muted-foreground">
          <tr>{(stix ? ["Đối tượng", "Lý do", "Mẫu"] : ["Dòng", "Cột", "Lý do", "Giá trị"]).map((column) => <th key={column} scope="col" className="px-3 py-2 text-xs font-semibold">{column}</th>)}</tr>
        </thead>
        <tbody>
          {error.fileProblems.map((problem, index) => <tr key={index} className="border-t border-border align-top">
            <td className="px-3 py-2">{problem.line || "Cả tệp"}</td>
            {!stix && <td className="px-3 py-2">{problem.line ? columnName(problem.column) : "—"}</td>}
            <td className="px-3 py-2 first-letter:uppercase">{fileProblemText(problem.code)}</td>
            <td className="max-w-80 px-3 py-2 wrap-anywhere"><code className="text-xs">{problem.value}</code></td>
          </tr>)}
        </tbody>
      </table>
    </div>
  </div>;
}

// Vài chỗ tệp STIX bị bỏ, để người nhập tìm lại trong tệp mà hỏi đơn vị gửi.
function SkippedExamples({ examples }: { examples: IocImport["skipped_examples"] }) {
  if (examples.length === 0) return null;
  return <div role="region" aria-label="Chỉ dấu và giá trị bị bỏ qua" tabIndex={0} className="max-h-96 overflow-auto rounded-lg border border-border">
    <table className="w-full text-left text-sm">
      <caption className="sr-only">Vài chỗ bị bỏ đầu tiên, theo thứ tự đối tượng trong tệp</caption>
      <thead className="bg-muted text-muted-foreground">
        <tr>{["Đối tượng", "Lý do", "Mẫu"].map((column) => <th key={column} scope="col" className="px-3 py-2 text-xs font-semibold">{column}</th>)}</tr>
      </thead>
      <tbody>
        {examples.map((example, index) => <tr key={index} className="border-t border-border align-top">
          <td className="px-3 py-2">{number.format(example.line)}</td>
          <td className="px-3 py-2 first-letter:uppercase">{skipReasonText(example.code)}</td>
          <td className="max-w-80 px-3 py-2 wrap-anywhere"><code className="text-xs">{example.value}</code></td>
        </tr>)}
      </tbody>
    </table>
  </div>;
}

// Nhập một tệp IoC (06.17 mục 8, 19): Kiểm tệp trước, xem số thêm, giữ, bỏ, rồi mới Nhập.
//
// - lists:      các danh sách đang có, để chọn và để biết revision.
// - onImported: gọi sau khi nhập xong hoặc bị từ chối vì danh sách đã đổi, để trang đọc lại.
export function IocImportForm({ lists, onImported }: { lists: readonly IocList[]; onImported: () => Promise<unknown> }) {
  const { request } = useAuth();
  const { register, handleSubmit, reset, control, formState: { errors, isSubmitting } } = useForm<Form>({
    resolver: zodResolver(formSchema(lists)),
    defaultValues: { list: "", name: "", files: undefined },
  });
  const [list, name, files] = useWatch({ control, name: ["list", "name", "files"] });
  const [checked, setChecked] = useState<Checked | null>(null);
  const [failure, setFailure] = useState<unknown>(null);
  const [done, setDone] = useState("");
  const [typed, setTyped] = useState(""); // Tên danh sách gõ lại khi bỏ quá nửa.
  const [importing, setImporting] = useState(false);

  // Đổi danh sách, tên hay tệp thì kết quả kiểm cũ không còn nói về thứ đang chọn.
  const key = JSON.stringify([list, name, files?.[0]?.name, files?.[0]?.size, files?.[0]?.lastModified]);
  const current = checked?.key === key ? checked : null;
  const mustRetype = current !== null && removesMostOf(current.result.summary);
  const blocked = importing || (mustRetype && typed.trim() !== current.list);

  async function send(of: Omit<Checked, "result">, dryRun: boolean) {
    const file = { content: of.content, type: isStix(of.file) ? "application/json" : "text/csv" } as const;
    return importSchema.parse(await request<unknown>(importPath(of.list, of.file, of.revision, dryRun), { method: "POST", file }));
  }

  const check = handleSubmit(async (form) => {
    setFailure(null);
    setDone("");
    setTyped("");
    setChecked(null);
    const chosen = lists.find((other) => other.list_id === form.list);
    const file = form.files![0];
    try {
      const pending = {
        key, list: chosen?.name ?? form.name.trim(), file: file.name, content: new Blob([await file.arrayBuffer()]),
        revision: chosen?.revision ?? 0,
      };
      setChecked({ ...pending, result: await send(pending, true) });
    } catch (error) {
      setFailure(error);
      if (error instanceof ApiError && error.code === "IOC_LIST_CHANGED") await onImported();
    }
  });

  async function confirm(of: Checked) {
    setImporting(true);
    setFailure(null);
    try {
      const result = await send(of, false);
      setDone(`Đã nhập danh sách “${of.list}”: thêm ${number.format(result.summary.added)}, giữ ${number.format(result.summary.kept)}, bỏ ${number.format(result.summary.removed)}.`);
      setChecked(null);
      reset();
      await onImported();
    } catch (error) {
      setFailure(error);
      // Danh sách đã đổi thì kết quả so cũ sai; phải kiểm lại.
      if (error instanceof ApiError && error.code === "IOC_LIST_CHANGED") {
        setChecked(null);
        await onImported();
      }
    }
    setImporting(false);
  }

  const message = (field: "name" | "files") => errors[field]?.message;
  return <section aria-labelledby="ioc-import-title" className="space-y-3 rounded-lg border border-border bg-card p-4">
    <h2 id="ioc-import-title" className="text-base font-bold">Nhập tệp</h2>
    <form noValidate onSubmit={check} aria-label="Nhập tệp IoC" className="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-[1fr_1fr_1fr_auto]">
      <FormField id="ioc-import-list" label="Nhập vào danh sách">
        <select id="ioc-import-list" className={selectClass} {...register("list")}>
          <option value="">Danh sách mới</option>
          {/* Danh sách của nguồn TAXII không nhập đè được (06.17 mục 26). */}
          {lists.filter((other) => !other.source_id).map((other) => <option key={other.list_id} value={other.list_id}>{other.name}</option>)}
        </select>
      </FormField>
      {!list ? <FormField id="ioc-import-name" label="Tên danh sách mới" error={message("name")}>
        <Input id="ioc-import-name" aria-invalid={Boolean(message("name"))} aria-describedby={message("name") ? "ioc-import-name-error" : undefined} {...register("name")} />
      </FormField> : <p className="text-sm text-muted-foreground sm:pt-7">Tệp thay trọn nội dung danh sách này.</p>}
      <FormField id="ioc-import-file" label="Tệp CSV hoặc STIX" error={message("files")}>
        <Input id="ioc-import-file" type="file" accept=".csv,text/csv,.json,application/json" aria-invalid={Boolean(message("files"))}
          aria-describedby={message("files") ? "ioc-import-file-error" : "ioc-import-help"} {...register("files")} />
      </FormField>
      <Button type="submit" variant="outline" className="min-h-10 sm:mt-[26px]" disabled={isSubmitting}>Kiểm tệp</Button>
    </form>
    <p id="ioc-import-help" className="text-xs text-muted-foreground">
      CSV: cột <code>value</code> bắt buộc; <code>type</code>, <code>severity</code>, <code>expires_at</code>, <code>description</code> tuỳ chọn.
      Tối đa 10.000 dòng, 3 MiB. STIX 2.1 (đuôi <code>.json</code>): tối đa 10.000 IoC, 16 MiB; chỉ nhận mã băm tệp và địa chỉ IP,
      thứ khác bị bỏ qua và đếm. Không ghi hạn thì hết hạn sau 90 ngày.
    </p>
    {isSubmitting && <p role="status" className="text-sm">Đang kiểm tệp…</p>}
    {done && <FormNotice>{done}</FormNotice>}
    {failure !== null && <FormAlert>{iocErrorMessage(failure)}</FormAlert>}
    {failure instanceof ApiError && failure.code === "IOC_FILE_INVALID" && <FileProblems error={failure} />}
    {current && <div className="space-y-3 border-t border-border pt-3">
      <Summary summary={current.result.summary} stix={isStix(current.file)} />
      <SkippedExamples examples={current.result.skipped_examples} />
      {mustRetype && <FormField id="ioc-import-confirm" label={`Tệp này bỏ quá nửa danh sách đang có. Gõ lại tên “${current.list}” để nhập`}>
        <Input id="ioc-import-confirm" value={typed} onChange={(event) => setTyped(event.target.value)} />
      </FormField>}
      <Button disabled={blocked} onClick={() => void confirm(current)}>{importing ? "Đang nhập…" : "Nhập"}</Button>
    </div>}
  </section>;
}
