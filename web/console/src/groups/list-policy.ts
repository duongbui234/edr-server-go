// Hai danh sách loại trừ quét và chặn ứng dụng của một nhóm (LLD 9.4 mục 3, 4, 10): câu chữ, chuẩn hoá giá trị người dùng
// nhập, và phép so hai danh sách. Hàm thuần, không đụng tới trang.
//
// Trang không kiểm đường dẫn: quy tắc ở LLD 9.4 mục 3.1 chỉ nằm ở server, trang đổi mã lý do thành câu nói cách sửa. Kiểm
// ở cả hai nơi thì hai bên lệch nhau lúc nào không ai biết.
import { z } from "zod";
import type { PolicyEntryProblem } from "../api";
import type { EffectiveEntry, EntryKind, GroupPolicy, ListSection, ListSetting, PolicyEntry } from "./contracts";
import { lowerFirst, refName, upperFirst } from "./ref-name";

// Số mục tối đa của một nhóm, tính chung hai danh sách. Khớp MaxPolicyEntries của agentmanagementcontract; đổi phía backend
// thì sửa cả ở đây.
export const maxEntries = 500;
export const maxNoteLength = 200; // Khớp MaxPolicyNoteRunes, tính bằng điểm mã.

export const listLabels: Readonly<Record<ListSection, string>> = { scan_exclusions: "Loại trừ quét", app_blocks: "Chặn ứng dụng" };
export const kindLabels: Readonly<Record<EntryKind, string>> = { folder: "Thư mục", file: "Tệp", sha256: "SHA-256" };

const number = new Intl.NumberFormat("vi-VN");

// Các loại mục mà một danh sách nhận (Q26).
export function kindsOf(section: ListSection): readonly EntryKind[] {
  return section === "app_blocks" ? ["file", "sha256"] : ["folder", "file", "sha256"];
}

// Danh sách đang có hiệu lực ứng với một mục policy.
export function effectiveList(policy: GroupPolicy, section: ListSection): GroupPolicy["effective_exclusions"] {
  return section === "app_blocks" ? policy.effective_blocks : policy.effective_exclusions;
}

// Bỏ dấu nháy bọc ngoài mà lệnh "Copy as path" của Windows thêm vào. Chuỗi khác trả nguyên.
export function unquote(text: string): string {
  return /^\s*"([^"]+)"\s*$/.exec(text)?.[1] ?? text;
}

// Đổi giá trị người dùng nhập sang dạng server sẽ lưu, cho những bước không thể làm sai nghĩa (LLD 9.4 mục 3.1 bước 1 và 3).
// Nhờ vậy danh sách đang sửa trùng với danh sách server trả lại, và trang nhận ra lần lưu trước đã xong khi mất câu trả
// lời. Giá trị sai thì vẫn sai như cũ, để server nói đúng lý do.
export function cleanValue(kind: EntryKind, typed: string): string {
  const text = unquote(typed).trim();
  if (kind === "sha256") return text.toLowerCase();
  const path = text.replaceAll("/", "\\");
  if (path.startsWith("\\\\")) return path; // Đường dẫn mạng hoặc thiết bị.
  const joined = path.replace(/\\{2,}/g, "\\").replace(/^[a-z]:/, (drive) => drive.toUpperCase());
  return /^[A-Z]:\\$/.test(joined) ? joined : joined.replace(/\\$/, "");
}

// Thư mục rất rộng (LLD 9.4 mục 10): vẫn lưu được, nhưng loại trừ là bỏ qua gần hết ổ đĩa hệ thống.
const wideFolders = ["c:\\windows", "c:\\users", "c:\\programdata", "c:\\program files", "c:\\program files (x86)"];
export function isWideFolder(kind: EntryKind, value: string): boolean {
  return kind === "folder" && wideFolders.includes(cleanValue(kind, value).toLowerCase());
}
export function wideFolderText(value: string): string {
  return `Thư mục rất rộng: mọi tệp bên trong ${cleanValue("folder", value)} sẽ không được kiểm.`;
}

// Câu nói cách sửa một mục bị server từ chối. Mã chưa biết (server mới hơn Console) hiện nguyên để không bị che mất.
export function entryProblemText(section: ListSection, reason: string): string {
  const blocks = section === "app_blocks";
  const byHash = blocks ? "chặn bằng SHA-256" : "loại trừ bằng SHA-256";
  const example = blocks ? "C:\\CongCu\\psexec.exe" : "D:\\SaoLuu";
  switch (reason) {
    case "bad_kind": return blocks ? "Chặn ứng dụng chỉ nhận Tệp hoặc SHA-256. Chọn lại loại." : "Chọn loại Thư mục, Tệp hoặc SHA-256.";
    case "network_path": return `Không nhận đường dẫn mạng. Ghi đường dẫn trên ổ đĩa của Máy, như ${example}, hoặc ${byHash}.`;
    case "drive_root": return blocks ? `Không nhận cả ổ đĩa. Ghi đúng một tệp, như ${example}.` : `Không nhận cả ổ đĩa. Ghi một thư mục cụ thể, như ${example}.`;
    case "not_absolute": return `Ghi đường dẫn đầy đủ, như ${example}, hoặc ${byHash}.`;
    case "wildcard": return blocks ? "Không dùng được * và ?. Ghi từng đường dẫn, hoặc chặn bằng SHA-256."
      : "Không dùng được * và ?. Ghi thư mục để gồm mọi tệp bên trong, hoặc ghi từng tệp.";
    case "bad_character": return "Bỏ ký tự không có trong tên tệp Windows: < > \" | và dấu hai chấm ngoài chữ ổ đĩa.";
    case "bad_segment": return "Bỏ phần “.” hoặc “..” trong đường dẫn, và dấu chấm hay dấu cách ở cuối tên.";
    case "environment_variable": return "Thay biến như %TEMP% bằng đường dẫn thật trên Máy.";
    case "short_name": return `Thay tên ngắn như PROGRA~1 bằng tên đầy đủ. Tên thật có dấu ~ và số thì ${blocks ? byHash : "ghi thư mục cha"}.`;
    case "too_long": return `Đường dẫn dài quá 1.024 byte. ${blocks ? "Chặn bằng SHA-256" : "Ghi thư mục cha, hoặc loại trừ bằng SHA-256"}.`;
    case "bad_sha256": return "SHA-256 phải có đúng 64 ký tự, chỉ gồm số và chữ a tới f.";
    case "empty_file_hash": return "Đây là mã của tệp rỗng, trùng với mọi tệp 0 byte. Lấy lại mã từ đúng tệp cần khai.";
    case "note_required": return "Ghi chú vì sao có mục này.";
    case "note_too_long": return `Rút ghi chú còn tối đa ${maxNoteLength} ký tự.`;
    case "note_bad_character": return "Bỏ ký tự điều khiển trong ghi chú, như dấu tab.";
    case "duplicate": return "Trùng một mục khác trong danh sách này. Xoá một trong hai.";
    case "protected_file": return "Windows cần tệp này để khởi động nên không chặn được. Xoá mục này.";
    default: return `Mục này chưa dùng được (${reason}). Sửa hoặc xoá rồi lưu lại.`;
  }
}

// Gom các lý do từ chối của một danh sách theo vị trí của mục trong yêu cầu đã gửi.
export function groupedProblems(problems: readonly PolicyEntryProblem[], section: ListSection): ReadonlyMap<number, string[]> {
  const grouped = new Map<number, string[]>();
  for (const problem of problems) {
    if (problem.section === section) grouped.set(problem.index, [...(grouped.get(problem.index) ?? []), problem.reason]);
  }
  return grouped;
}

// Danh tính của một mục khi so hai danh sách: không kể hoa thường và cách gõ dấu, như server so (LLD 9.4 mục 3.1).
export const entryKey = ({ kind, value }: Pick<PolicyEntry, "kind" | "value">) => `${kind}:${value.normalize("NFC").toLowerCase()}`;

// Hai danh sách có cùng nội dung không. Server không tạo phiên bản khi lưu đúng nội dung đang có.
export function sameList(a: ListSetting, b: ListSetting): boolean {
  const key = ({ entries, locked }: ListSetting) => JSON.stringify([locked, entries.map(({ kind, value, note }) => [kind, value, note])]);
  return key(a) === key(b);
}

// Khác nhau giữa hai bản của một danh sách, cho hộp xác nhận và lịch sử.
export type ListChanges = {
  added: PolicyEntry[];
  removed: PolicyEntry[];
  respelled: PolicyEntry[]; // Cùng mục, đổi hoa thường hoặc cách gõ dấu; mang cách viết mới. Máy vẫn nhận nội dung mới.
  renoted: PolicyEntry[]; // Cùng mục, đổi ghi chú; mang ghi chú mới.
  lock: "locked" | "unlocked" | null; // null là khoá không đổi.
};
export function listChanges(before: ListSetting, after: ListSetting): ListChanges {
  const old = new Map(before.entries.map((entry) => [entryKey(entry), entry]));
  const now = new Set(after.entries.map(entryKey));
  return {
    added: after.entries.filter((entry) => !old.has(entryKey(entry))),
    removed: before.entries.filter((entry) => !now.has(entryKey(entry))),
    respelled: after.entries.filter((entry) => (old.get(entryKey(entry))?.value ?? entry.value) !== entry.value),
    renoted: after.entries.filter((entry) => (old.get(entryKey(entry))?.note ?? entry.note) !== entry.note),
    lock: before.locked === after.locked ? null : after.locked ? "locked" : "unlocked",
  };
}

// Các mục do nhóm khác thêm mà nhóm groupID phải theo.
export function inheritedEntries(policy: GroupPolicy, section: ListSection, groupID: string): EffectiveEntry[] {
  return effectiveList(policy, section).entries.filter(({ source }) => source.group_id !== groupID);
}

const activeCount = (policy: GroupPolicy) => policy.effective_exclusions.entries.length + policy.effective_blocks.entries.length;

// Dòng đếm phía trên mỗi danh sách. Nhóm vượt trần thì các mục này chưa có hiệu lực, nên không nói là đang có.
export function activeCountText(policy: GroupPolicy): string {
  return `${number.format(activeCount(policy))}/${maxEntries} mục${policy.lists_over_limit ? "" : " đang có hiệu lực"}, tính chung hai danh sách.`;
}

// Câu báo khi nhóm vượt trần, chỉ xảy ra sau khi lùi bản rồi nâng lại (LLD 9.4 mục 4.4). null khi không vượt. Server có thể
// trả danh sách cũ còn trong trần; khi đó không biết con số nên không ghi.
export function overLimitText(policy: GroupPolicy): string | null {
  if (!policy.lists_over_limit) return null;
  const count = activeCount(policy);
  const size = count > maxEntries ? `${number.format(count)} mục, quá ${maxEntries},` : `quá ${maxEntries} mục`;
  return `Nhóm này có ${size} nên chưa áp dụng được. Bớt mục hoặc dời nhóm.`;
}

// Nhóm phía trên có đang khoá danh sách này không. Nhóm tự khoá thì vẫn sửa được chính nó.
export function listLockedAbove(policy: GroupPolicy, section: ListSection, groupID: string): boolean {
  const { locked_by } = effectiveList(policy, section);
  return locked_by !== null && locked_by.group_id !== groupID;
}

// Câu nói ai đang khoá danh sách này của nhóm groupID; null khi không khoá.
export function listLockText(policy: GroupPolicy, section: ListSection, groupID: string): string | null {
  const { locked_by } = effectiveList(policy, section);
  if (!locked_by) return null;
  const name = lowerFirst(listLabels[section]);
  return listLockedAbove(policy, section, groupID) ? `${upperFirst(refName(locked_by))} đang khoá ${name}.` : `Nhóm này đang khoá ${name} cho các nhóm bên dưới.`;
}

// Kiểm biểu mẫu thêm hoặc sửa một mục, rồi đổi thành mục gửi server. Chỉ bắt ô trống và ghi chú dài: mọi quy tắc về đường
// dẫn và mã băm do server kiểm lúc lưu.
export const entryFormShape = z.object({ kind: z.enum(["folder", "file", "sha256"]), value: z.string(), note: z.string() });
export type EntryFormValues = z.infer<typeof entryFormShape>;
export const entryFormSchema = (section: ListSection) => entryFormShape.superRefine(({ kind, value, note }, ctx) => {
  const problem = (path: "value" | "note", message: string) => ctx.addIssue({ code: "custom", path: [path], message });
  if (!value.trim()) problem("value", kind === "sha256" ? "Nhập SHA-256." : "Nhập đường dẫn.");
  if (!note.trim()) problem("note", entryProblemText(section, "note_required"));
  else if ([...note.trim()].length > maxNoteLength) problem("note", entryProblemText(section, "note_too_long"));
}).transform(({ kind, value, note }): PolicyEntry => ({ kind, value: cleanValue(kind, value), note: note.trim() }));
