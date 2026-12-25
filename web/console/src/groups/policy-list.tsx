import { Pencil, Trash2, TriangleAlert } from "lucide-react";
import { useCallback, useEffect, useId, useRef, useState, type ReactNode } from "react";
import { ApiError } from "../api";
import { DetailTable } from "../components/detail-table";
import { Button } from "../components/ui/button";
import type { GroupPolicy, ListSection, ListSetting, PolicyEntry } from "./contracts";
import { EntryForm } from "./entry-form";
import { ListChangesView } from "./list-changes";
import {
  activeCountText, entryProblemText, groupedProblems, inheritedEntries, isWideFolder, kindLabels, listLabels, listLockText, listLockedAbove, sameList,
  wideFolderText,
} from "./list-policy";
import { lowerFirst, refName, upperFirst } from "./ref-name";
import { useSectionEditor, type SectionProps } from "./use-section-editor";

// Tệp Windows không bao giờ bị chặn (LLD 9.4 mục 3.2, Đ4).
const protectedFiles = ["smss.exe", "csrss.exe", "wininit.exe", "winlogon.exe", "services.exe", "lsass.exe", "svchost.exe", "LogonUI.exe", "userinit.exe",
  "dwm.exe", "fontdrvhost.exe"];

// Điều người đặt danh sách cần biết trước, luôn hiện.
const reminders: Readonly<Record<ListSection, readonly string[]>> = {
  scan_exclusions: ["Agent bỏ qua các mục này khi quét và cả lúc tệp được mở. Tệp đã bị cách ly từ trước không tự về chỗ cũ."],
  app_blocks: [
    "Chặn lúc chương trình bắt đầu chạy, dù tệp có phần mở rộng gì. Không chặn DLL và script. Chương trình đang chạy không bị dừng.",
    `Không bao giờ bị chặn: ${protectedFiles.join(", ")} trong Windows\\System32, và mọi tệp của EDR Agent.`,
  ],
};

// Một danh sách policy của nhóm trên trang Nhóm (LLD 9.4 mục 10): số mục đang có hiệu lực, bảng của nhóm này sửa được, và
// bảng kế thừa chỉ đọc.
export function PolicyListSection({ section, ...props }: SectionProps & { section: ListSection }) {
  const { groupID, policy, canEdit } = props;
  const id = useId();
  const label = listLabels[section];
  const lock = listLockText(policy, section, groupID);
  const lockedAbove = listLockedAbove(policy, section, groupID);
  const own = policy[section].entries;
  const inherited = inheritedEntries(policy, section, groupID);
  return <section aria-labelledby={id} className="space-y-3 rounded-lg border border-border bg-card p-4">
    <h3 id={id} className="font-bold">{label}</h3>
    <div className="space-y-1 text-sm">
      <p className="font-semibold">{activeCountText(policy)}</p>
      {lock && <p id={`${id}-lock`} className="wrap-anywhere">{lock}</p>}
      {/* Chỉ gặp sau khi lùi bản rồi nâng lại (LLD 9.4 mục 4.4): bình thường khoá ở nhóm trên xoá luôn danh sách này. */}
      {lockedAbove && own.length > 0 && <p>Danh sách của nhóm này: Không áp dụng vì nhóm trên đang khoá. Mở khoá thì có hiệu lực trở lại.</p>}
      {reminders[section].map((text) => <p key={text} className="text-muted-foreground">{text}</p>)}
    </div>
    <h4 className="text-sm font-semibold">Của nhóm này</h4>
    {canEdit ? <ListEditor {...props} section={section} lockID={lockedAbove ? `${id}-lock` : undefined} /> : <OwnTable section={section} rows={own} />}
    <h4 className="text-sm font-semibold">Kế thừa</h4>
    {inherited.length === 0 ? <p className="text-sm">Không có mục nào từ nhóm phía trên.</p>
      : <DetailTable label={`${label} kế thừa`} columns={["Loại", "Giá trị", "Ghi chú", "Nhóm nguồn"]}
        rows={inherited.map(({ kind, value, note, source }) => ({ key: `${kind}:${value}`, cells: [
          <span className="whitespace-nowrap">{kindLabels[kind]}</span>, <EntryValue kind={kind} value={value} />,
          note ?? <span className="text-muted-foreground">Không xem được</span>, upperFirst(refName(source)),
        ] }))} />}
  </section>;
}

// Giá trị của một mục, kèm cảnh báo khi là thư mục rất rộng. children là phần chỉ có ở bảng sửa được.
function EntryValue({ kind, value, children }: Pick<PolicyEntry, "kind" | "value"> & { children?: ReactNode }) {
  return <>
    <code>{value}</code>
    {isWideFolder(kind, value) && <span className="mt-1 flex items-start gap-1.5">
      <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-amber-600" />{wideFolderText(value)}</span>}
    {children}
  </>;
}

// Bảng các mục của riêng nhóm.
//
// - rows:    các mục theo thứ tự người dùng nhập.
// - extra:   phần hiện thêm dưới giá trị của mục thứ index: chưa lưu, lý do bị từ chối.
// - actions: các nút của mục thứ index; vắng là chỉ đọc.
function OwnTable({ section, rows, extra, actions }: {
  section: ListSection;
  rows: readonly PolicyEntry[];
  extra?: (index: number) => ReactNode;
  actions?: (index: number) => ReactNode;
}) {
  if (rows.length === 0) return <p className="text-sm">Nhóm này chưa có mục riêng nào.</p>;
  return <DetailTable label={`${listLabels[section]} của nhóm này`} columns={["Loại", "Giá trị", "Ghi chú", ...(actions ? ["Thao tác"] : [])]}
    rows={rows.map(({ kind, value, note }, index) => ({ key: `${index}`, cells: [
      <span className="whitespace-nowrap">{kindLabels[kind]}</span>, <EntryValue kind={kind} value={value}>{extra?.(index)}</EntryValue>, note, ...(actions ? [actions(index)] : []),
    ] }))} />;
}

// Một mục trong danh sách đang sửa. key là mã riêng của trang, để nút và lý do bị từ chối đi theo đúng mục khi danh sách đổi.
type Row = PolicyEntry & { key: string };

const entryText = ({ kind, value, note }: PolicyEntry) => JSON.stringify([kind, value, note]);

// Đưa entries lên biểu mẫu. Mục không đổi giữ nguyên key.
function toRows(entries: readonly PolicyEntry[], old: readonly Row[]): Row[] {
  const keys = new Map(old.map((row) => [entryText(row), row.key]));
  return entries.map((entry) => {
    const text = entryText(entry);
    const key = keys.get(text) ?? crypto.randomUUID();
    keys.delete(text);
    return { ...entry, key };
  });
}

// Phần sửa một danh sách: thêm, sửa, xoá mục và khoá trên trang rồi lưu một lần. Server kiểm từng mục lúc lưu; mục bị từ
// chối thì lý do hiện ngay ở dòng của nó.
//
// - lockID: id của câu nói nhóm nào đang khoá, khi nhóm phía trên khoá danh sách này; vắng thì sửa được.
function ListEditor({ section, lockID, ...props }: SectionProps & { section: ListSection; lockID?: string }) {
  const { name, policy } = props;
  const id = useId();
  const label = listLabels[section], lowerLabel = lowerFirst(label);
  const [rows, setRows] = useState(() => toRows(policy[section].entries, []));
  const [locked, setLocked] = useState(policy[section].locked);
  const [problems, setProblems] = useState<ReadonlyMap<string, readonly string[]>>(new Map()); // Lý do theo key của mục.
  const [editingKey, setEditingKey] = useState<string | null>(null); // Mục đang nằm trong biểu mẫu sửa; null là đang thêm mới.
  const [adding, setAdding] = useState(false); // Biểu mẫu thêm mục có chữ chưa đưa vào danh sách.
  const [changing, setChanging] = useState(false); // Biểu mẫu sửa mục cũng vậy.
  const [said, setSaid] = useState(""); // Lời báo sau khi thêm, sửa, xoá một mục.
  const current: ListSetting = { entries: rows.map(({ kind, value, note }) => ({ kind, value, note })), locked };
  // Phần tử cần nhận tiêu điểm sau lần vẽ này: nút vừa bấm có thể đã biến mất cùng dòng của nó.
  const focusNext = useRef<string | null>(null);
  useEffect(() => {
    if (focusNext.current) document.getElementById(focusNext.current)?.focus();
    focusNext.current = null;
  });

  const editing = rows.find(({ key }) => key === editingKey);
  const editor = useSectionEditor({
    ...props, section, label, current, same: sameList, locked: lockID !== undefined, unfinished: adding || changing,
    // Mục đang sửa dở không còn nguyên ở bản mới thì dòng của nó biến mất, và chữ vừa gõ mất theo.
    wouldLose: (next) => changing && editing !== undefined && !next[section].entries.some((entry) => entryText(entry) === entryText(editing)),
    load: useCallback((next: GroupPolicy) => {
      setRows((old) => toRows(next[section].entries, old));
      setLocked(next[section].locked);
      setProblems(new Map());
      setSaid("");
    }, [section]),
    onRefused: (error) => {
      if (!(error instanceof ApiError) || error.code !== "POLICY_ENTRY_INVALID") return;
      const found = groupedProblems(error.policyEntries, section);
      setProblems(new Map([...found].flatMap(([index, reasons]) => rows[index] ? [[rows[index].key, reasons]] : [])));
      const first = rows[Math.min(...found.keys())];
      if (first) focusNext.current = `${id}-edit-${first.key}`;
    },
  });
  const saved = new Set(editor.base[section].entries.map(entryText));

  // Đổi danh sách trên trang. text là lời báo, focus là id của phần tử nhận tiêu điểm.
  function change(next: Row[], text: string, focus: string) {
    editor.edited();
    setRows(next);
    setSaid(text);
    focusNext.current = focus;
  }
  const forget = (key: string) => setProblems(new Map([...problems].filter(([other]) => other !== key)));

  function remove(index: number) {
    const { key, value } = rows[index]!;
    const next = rows.filter((row) => row.key !== key);
    const neighbour = next[Math.min(index, next.length - 1)];
    forget(key);
    if (editingKey === key) setEditingKey(null);
    change(next, `Đã bỏ ${value} khỏi danh sách, chưa lưu.`, neighbour ? `${id}-remove-${neighbour.key}` : `${id}-value`);
  }

  function replace(key: string, entry: PolicyEntry) {
    forget(key);
    setEditingKey(null);
    change(rows.map((row) => row.key === key ? { ...entry, key } : row), `Đã sửa ${entry.value}, chưa lưu.`, `${id}-edit-${key}`);
  }

  return <div ref={editor.area} tabIndex={-1} className="space-y-3 outline-none">
    {editor.messages}
    <OwnTable section={section} rows={rows} extra={(index) => {
      const row = rows[index]!;
      return <>
        {!saved.has(entryText(row)) && <span className="mt-1 block text-xs font-semibold text-primary">Chưa lưu</span>}
        {problems.has(row.key) && <span id={`${id}-problem-${row.key}`} className="mt-1 block text-destructive">
          {problems.get(row.key)!.map((reason) => entryProblemText(section, reason)).join(" ")}</span>}
      </>;
    }} actions={lockID ? undefined : (index) => {
      const { key, value } = rows[index]!;
      return <span className="flex gap-1">
        <Button id={`${id}-edit-${key}`} variant="outline" aria-describedby={problems.has(key) ? `${id}-problem-${key}` : undefined} onClick={() => {
          setEditingKey(key);
          focusNext.current = `${id}-editing`;
        }}><Pencil aria-hidden="true" />Sửa<span className="sr-only"> {value}</span></Button>
        <Button id={`${id}-remove-${key}`} variant="outline" onClick={() => remove(index)}>
          <Trash2 aria-hidden="true" />Xoá<span className="sr-only"> {value}</span></Button>
      </span>;
    }} />
    <p role="status" className="text-sm wrap-anywhere text-muted-foreground empty:hidden">{said}</p>
    {/* Trong lúc sửa một mục, biểu mẫu thêm chỉ ẩn đi: mục mới đang gõ dở còn nguyên khi quay lại. */}
    <div hidden={editing !== undefined}>
      <EntryForm section={section} problems={noProblems} lockID={lockID} valueID={`${id}-value`} onTyping={setAdding} onSubmit={(entry) =>
        change([...rows, { ...entry, key: crypto.randomUUID() }], `Đã thêm ${entry.value} vào danh sách, chưa lưu.`, `${id}-value`)} />
    </div>
    {editing && <EntryForm key={editing.key} section={section} entry={editing} problems={problems.get(editing.key) ?? noProblems} lockID={lockID}
      valueID={`${id}-editing`} onTyping={setChanging} onSubmit={(entry) => replace(editing.key, entry)} onCancel={() => {
        focusNext.current = `${id}-edit-${editing.key}`;
        setEditingKey(null);
      }} />}
    <form noValidate aria-label={`Sửa ${lowerLabel}`} className="space-y-3" onSubmit={(event) => {
      event.preventDefault();
      setSaid("");
      editor.confirm(current);
    }}>
      <fieldset disabled={lockID !== undefined} aria-describedby={lockID} className="disabled:opacity-60">
        <legend className="sr-only">Khoá {lowerLabel}</legend>
        <label className="flex min-h-8 cursor-pointer items-center gap-2 text-sm">
          <input type="checkbox" aria-describedby={`${id}-lock-help`} checked={locked} onChange={(event) => {
            editor.edited();
            setLocked(event.target.checked);
          }} />Khoá {lowerLabel} cho các nhóm bên dưới</label>
        <p id={`${id}-lock-help`} className="pl-5.5 text-xs text-muted-foreground">
          Mọi nhóm bên dưới dùng đúng danh sách đang có hiệu lực ở đây. Danh sách riêng và khoá riêng của chúng ở mục này bị xoá.
        </p>
      </fieldset>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={lockID !== undefined || !editor.changed}>Lưu<span className="sr-only"> {lowerLabel}</span></Button>
        {/* Chỉ gặp sau khi lùi bản rồi nâng lại: danh sách nằm dưới khoá không sửa được từng mục, nhưng bỏ hẳn thì được (LLD 9.4 mục 4.4). */}
        {lockID && editor.base[section].entries.length > 0 && <Button variant="outline" onClick={() => editor.confirm({ entries: [], locked: false })}>
          Bỏ cả danh sách<span className="sr-only"> {lowerLabel} của nhóm này</span></Button>}
      </div>
    </form>
    {editor.dialog(`Lưu ${lowerLabel} của ${name}?`, lowerLabel, (setting) => <ListChangesView section={section} before={editor.base[section]} after={setting} />)}
  </div>;
}

const noProblems: readonly string[] = []; // Một mảng dùng mãi, để biểu mẫu không chạy lại phần hiện lý do ở mỗi lần vẽ.
