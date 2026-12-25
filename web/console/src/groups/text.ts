// Các câu chữ của trang Nhóm (LLD 9.3 mục 26) và phép tính nhịp tự làm mới. Hàm thuần, không đụng tới trang.
import { ApiError, apiErrorMessage, type GroupCounts } from "../api";
import { rootGroupID, type GroupPolicy, type GroupRef, type GroupTree, type Impact, type PolicyVersion, type Setting } from "./contracts";
import { scheduleText } from "./tree";

const number = new Intl.NumberFormat("vi-VN");
const lowerFirst = (text: string) => text.charAt(0).toLocaleLowerCase("vi") + text.slice(1);
const upperFirst = (text: string) => text.charAt(0).toLocaleUpperCase("vi") + text.slice(1);

// Tên của một nhóm được dẫn tới, dùng giữa câu. Nhóm ngoài phạm vi người xem thì không lộ tên (Đ13).
function refName(ref: GroupRef): string {
  return (ref.outside_scope ? null : ref.name) ?? "một nhóm phía trên ngoài phạm vi của bạn";
}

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

// Phần của riêng một nhóm ở một phiên bản. Nhóm gốc không có nhóm cha để kế thừa.
export function settingText({ value, locked }: Setting, groupID: string): string {
  const schedule = value === null && groupID !== rootGroupID ? "Kế thừa nhóm cha" : scheduleText(value);
  return locked ? `${schedule}, khoá cho các nhóm bên dưới` : schedule;
}

// Câu tóm tắt trong hộp xác nhận.
export function impactText({ groups, machines, unsupported_machines }: Impact): string {
  if (groups === 0) return "Không nhóm nào đổi lịch.";
  const changed = `${number.format(groups)} nhóm, ${number.format(machines)} Máy sẽ đổi lịch.`;
  return unsupported_machines > 0 ? `${changed} ${number.format(unsupported_machines)} Máy có Agent chưa hỗ trợ nên không đổi.` : changed;
}

// Thứ một nhóm bên dưới sẽ mất, đặt ngay sau tên nhóm.
export function lossText({ value, locked }: Setting): string {
  const schedule = value === null ? "" : `lịch riêng: ${lowerFirst(scheduleText(value))}`;
  return `sẽ mất ${[locked && "khoá riêng", schedule].filter(Boolean).join(" và ")}`;
}

// Vì sao có một phiên bản.
export function originText({ origin, restored_from, cause }: PolicyVersion): string {
  const parent = cause ? refName(cause) : "nhóm phía trên";
  switch (origin) {
    case "save": return "Sửa lịch quét";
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
  GROUP_LIMIT: "Đã chạm số nhóm tối đa: 1.000 nhóm đang dùng, hoặc 2.000 nhóm tính cả nhóm xoá trong 400 ngày gần nhất.",
  GROUP_ROOT_FIXED: "Không đổi tên, dời hay xoá được nhóm gốc.",
  GROUP_NOT_EMPTY: "Nhóm còn Máy, nhóm con hoặc token còn hiệu lực.",
  POLICY_SECTION_LOCKED: "Nhóm phía trên đang khoá lịch quét.",
  POLICY_VERSION_CONFLICT: "Có người vừa lưu lịch quét của nhóm này.",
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
  return refusals[error.code] ?? apiErrorMessage(error);
}

// Những gì còn giữ một nhóm lại, từ lỗi GROUP_NOT_EMPTY. null khi là lỗi khác, hoặc server không biết đủ ba con số.
export type Remaining = Required<GroupCounts>;
export function remainingInGroup(error: unknown): Remaining | null {
  if (!(error instanceof ApiError) || error.code !== "GROUP_NOT_EMPTY") return null;
  const { machines, children, tokens } = error.groupCounts;
  return machines === undefined || children === undefined || tokens === undefined ? null : { machines, children, tokens };
}
