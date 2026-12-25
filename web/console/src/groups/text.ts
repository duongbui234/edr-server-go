// Các câu chữ của trang Nhóm (LLD 9.3 mục 26) và phép tính nhịp tự làm mới. Hàm thuần, không đụng tới trang.
import { ApiError, apiErrorMessage, type GroupCounts } from "../api";
import { listSections, rootGroupID, type GroupPolicy, type GroupTree, type Impact, type PolicyLoss, type PolicyVersion, type Setting } from "./contracts";
import { listLabels, listLockedAbove, maxEntries } from "./list-policy";
import { lowerFirst, refName, upperFirst } from "./ref-name";
import { scheduleText } from "./tree";

const number = new Intl.NumberFormat("vi-VN");

// Lịch đang có hiệu lực ở nhóm groupID và nơi đặt nó.
export function effectiveText({ effective: { value, source } }: GroupPolicy, groupID: string): string {
  const schedule = value === null || value.mode === "off" ? `${scheduleText(value)}.` : `${scheduleText(value)}, theo giờ của từng Máy.`;
  if (!source) return schedule;
  return `${schedule} ${source.group_id === groupID ? "Đặt riêng cho nhóm này." : `Kế thừa từ ${refName(source)}.`}`;
}

// Nhóm phía trên có đang khoá lịch quét không. Nhóm tự khoá thì vẫn sửa được chính nó.
export function isLockedAbove({ effective: { locked_by } }: GroupPolicy, groupID: string): boolean {
  return locked_by !== null && locked_by.group_id !== groupID;
}

// Câu nói ai đang khoá lịch quét của nhóm groupID; null khi không khoá.
export function lockText(policy: GroupPolicy, groupID: string): string | null {
  const { locked_by } = policy.effective;
  if (!locked_by) return null;
  return isLockedAbove(policy, groupID) ? `${upperFirst(refName(locked_by))} đang khoá lịch quét.` : "Nhóm này đang khoá lịch quét cho các nhóm bên dưới.";
}

// Những mục policy mà nhóm phía trên đang khoá, cho lần quay về bị từ chối: server không nói mục nào. null khi bản vừa đọc
// không còn mục nào bị khoá.
export function lockedSectionsText(policy: GroupPolicy, groupID: string): string | null {
  const names = [isLockedAbove(policy, groupID) && "lịch quét", ...listSections.map((section) =>
    listLockedAbove(policy, section, groupID) && lowerFirst(listLabels[section]))].filter(Boolean);
  return names.length === 0 ? null : `Nhóm phía trên đang khoá ${names.join(names.length > 2 ? ", " : " và ")}.`;
}

// Phần của riêng một nhóm ở một phiên bản. Nhóm gốc không có nhóm cha để kế thừa.
export function settingText({ value, locked }: Setting, groupID: string): string {
  const schedule = value === null && groupID !== rootGroupID ? "Kế thừa nhóm cha" : scheduleText(value);
  return locked ? `${schedule}, khoá cho các nhóm bên dưới` : schedule;
}

// Câu tóm tắt trong hộp xác nhận. subject là phần sẽ đổi, đặt sau chữ "đổi": "lịch", "loại trừ quét", "policy".
export function impactText({ groups, machines, unsupported_machines }: Impact, subject: string): string {
  if (groups === 0) return `Không nhóm nào đổi ${subject}.`;
  const changed = `${number.format(groups)} nhóm, ${number.format(machines)} Máy sẽ đổi ${subject}.`;
  return unsupported_machines > 0 ? `${changed} ${number.format(unsupported_machines)} Máy có Agent chưa hỗ trợ nên không đổi.` : changed;
}

// Thứ một nhóm bên dưới sẽ mất, đặt ngay sau tên nhóm. Danh sách chỉ nêu số mục (LLD 9.4 mục 4.2).
export function lossText({ scan_schedule, lists }: PolicyLoss): string {
  const parts = lists.map(({ section, entries, locked }) => {
    const name = lowerFirst(listLabels[section]);
    if (entries === 0) return `khoá riêng ở ${name}`;
    return `${locked ? "khoá riêng và " : ""}${number.format(entries)} mục ${name}`;
  });
  if (scan_schedule) {
    const { value, locked } = scan_schedule;
    parts.push([locked && "khoá riêng", value && `lịch riêng: ${lowerFirst(scheduleText(value))}`].filter(Boolean).join(" và "));
  }
  return `sẽ mất ${parts.join("; ")}`;
}

// Vì sao có một phiên bản.
export function originText({ origin, restored_from, cause }: PolicyVersion): string {
  const parent = cause ? refName(cause) : "nhóm phía trên";
  switch (origin) {
    case "save": return "Sửa policy"; // Một phiên bản có cả lịch và hai danh sách; mở ra mới biết phần nào đổi.
    case "restore": return restored_from === null ? "Quay về bản cũ" : `Quay về bản ${restored_from}`;
    case "parent_lock": return `Bị xoá vì ${parent} khoá`;
    case "group_move": return `Bị xoá vì dời nhóm vào dưới ${parent} đang khoá`;
    case "group_delete": return "Bị xoá cùng với nhóm";
  }
}

const hour = new Intl.DateTimeFormat("vi-VN", { hour: "2-digit", minute: "2-digit" });
const day = new Intl.DateTimeFormat("vi-VN", { day: "2-digit", month: "2-digit", year: "numeric" });

// Giờ lưu theo múi giờ của trình duyệt. Cùng ngày với now thì chỉ ghi giờ và phút.
export function savedMoment(value: string, now: Date): string {
  const saved = new Date(value);
  return day.format(saved) === day.format(now) ? hour.format(saved) : `${hour.format(saved)} ${day.format(saved)}`;
}

// "hoa lưu lúc 14:32", dùng sau số phiên bản.
export function savedBy({ saved_by_name, saved_at }: GroupPolicy): string {
  return `${saved_by_name ?? "không rõ ai"} lưu${saved_at ? ` lúc ${savedMoment(saved_at, new Date())}` : ""}`;
}

// Lời báo khi lưu hoặc quay về bị từ chối vì phiên bản cũ, mà bản đang dùng đã đúng nội dung vừa gửi (LLD 9.3 mục 27.1).
export function unchangedText(latest: GroupPolicy): string {
  return `Nhóm đã có đúng nội dung này ở phiên bản ${latest.version}, ${savedBy(latest)}.`;
}

// Khoảng chờ tới lượt đọc lại kế tiếp, mili giây (LLD 9.3 mục 26): 3 giây trong 2 phút sau khi lưu nếu còn Máy đang
// chờ, còn lại 30 giây.
//
// - savedAt: lúc lưu gần nhất trên trang này, null khi chưa lưu gì. Cùng đồng hồ của trình duyệt với now.
// - tree:    cây đọc gần nhất.
export function treePollInterval(savedAt: number | null, now: number, tree: GroupTree | undefined): number {
  const waiting = savedAt !== null && now - savedAt < 120_000 && tree?.groups.some(({ policy }) => policy.pending > 0);
  return waiting ? 3_000 : 30_000;
}

const refusals: Readonly<Record<string, string>> = {
  GROUP_NAME_CONFLICT: "Tên này đang dùng ở nhóm khác.",
  GROUP_CHANGED: "Nhóm vừa được người khác đổi tên hoặc dời.",
  GROUP_TOO_DEEP: "Cây nhóm chỉ có tối đa 5 tầng, tính cả nhóm gốc.",
  GROUP_CYCLE: "Không dời được nhóm vào chính nhánh của nó.",
  GROUP_LIMIT: "Đã chạm số nhóm tối đa: 1.000 nhóm đang dùng, hoặc 2.000 nhóm tính cả nhóm xoá trong 460 ngày gần nhất.",
  GROUP_ROOT_FIXED: "Không đổi tên, dời hay xoá được nhóm gốc.",
  GROUP_NOT_EMPTY: "Nhóm còn Máy, nhóm con hoặc token còn hiệu lực.",
  POLICY_SECTION_LOCKED: "Nhóm phía trên đang khoá mục policy này.",
  POLICY_VERSION_CONFLICT: "Có người vừa lưu policy của nhóm này.",
  POLICY_TOO_LARGE: "Các danh sách của cả cây nhóm quá 32 MiB khi gửi xuống Máy. Bớt mục, nhất là mục ở nhóm có nhiều nhóm con.",
  INVALID_REQUEST: "Server không nhận nội dung này. Kiểm lại các ô rồi thử lại.",
  FORBIDDEN: "Tài khoản của bạn không được làm việc này. Sửa nhóm và policy cần Administrator có phạm vi mọi nhóm.",
  NOT_FOUND: "Nhóm không còn. Có thể nhóm vừa bị xoá.",
};

// Lời nhắn khi server từ chối, hoặc không trả lời, một thao tác sửa nhóm hay policy (LLD 9.3 mục 23.3).
//
// Lỗi máy chủ hay mất mạng thì không biết đã lưu chưa. Gửi lại vẫn an toàn: mọi thao tác mang số phiên bản, revision
// hoặc tên duy nhất, nên lần hai chỉ bị từ chối.
export function groupErrorMessage(error: unknown): string {
  if (!(error instanceof ApiError) || error.status >= 500) return "Chưa biết thay đổi đã được lưu hay chưa. Thử lại sẽ không lưu hai lần.";
  if (error.code === "POLICY_TOO_MANY_ENTRIES") return tooManyText(error.overLimitGroups);
  if (error.code === "POLICY_ENTRY_INVALID") return invalidEntriesText(error.policyEntries.length);
  return refusals[error.code] ?? apiErrorMessage(error);
}

// Server chỉ kể tối đa chừng này nhóm và mục (MaxReportedOverGroups, MaxReportedPolicyErrors của agentmanagementcontract).
const reportedGroups = 20, reportedEntries = 50;

// Các nhóm sẽ có quá nhiều mục. Rỗng là không nhóm nào vượt mà cả cây vượt (LLD 9.4 mục 4.2).
function tooManyText(groups: ApiError["overLimitGroups"]): string {
  if (groups.length === 0) return "Cả cây nhóm tối đa 10.000 mục riêng. Bớt mục rồi lưu lại.";
  const names = groups.map(({ name, entries }) => `${name} (${number.format(entries)} mục)`).join(", ");
  return `Mỗi nhóm tối đa ${maxEntries} mục, tính chung hai danh sách và phần kế thừa. Sẽ vượt: ${names}${groups.length >= reportedGroups ? ", và có thể còn nhóm khác" : ""}.`;
}

// count là số mục sai server đã kể; lý do của từng mục hiện ở dòng của nó.
function invalidEntriesText(count: number): string {
  if (count === 0) return "Có mục chưa dùng được. Chưa lưu gì.";
  return `Có ${count >= reportedEntries ? `từ ${count} mục trở lên` : `${count} mục`} chưa dùng được, xem cách sửa ở từng dòng. Chưa lưu gì.`;
}

// Những gì còn giữ một nhóm lại, từ lỗi GROUP_NOT_EMPTY. null khi là lỗi khác, hoặc server không biết đủ ba con số.
export type Remaining = Required<GroupCounts>;
export function remainingInGroup(error: unknown): Remaining | null {
  if (!(error instanceof ApiError) || error.code !== "GROUP_NOT_EMPTY") return null;
  const { machines, children, tokens } = error.groupCounts;
  return machines === undefined || children === undefined || tokens === undefined ? null : { machines, children, tokens };
}
