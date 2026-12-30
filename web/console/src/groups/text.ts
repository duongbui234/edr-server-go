// Các câu chữ của trang Nhóm (LLD 9.3 mục 26) và phép tính nhịp tự làm mới. Hàm thuần, không đụng tới trang.
import { ApiError, apiErrorMessage, type GroupCounts } from "../api";
import { sizeText } from "../packages/contracts";
import {
  listSections, rootGroupID, type AgentVersionSetting, type EffectiveAgentVersion, type GroupPolicy, type GroupTree, type Impact, type PolicyLoss,
  type PolicyVersion, type Setting, type UpgradeCounts, type UpgradeImpact,
} from "./contracts";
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

// Đích đang có hiệu lực ở nhóm groupID và nơi đặt nó (06.21 mục 4.1). source vắng là chưa nhóm nào đặt, khác với một
// nhóm đặt "Giữ nguyên bản đang chạy": cả hai đều không có version.
export function effectiveVersionText({ version, source }: EffectiveAgentVersion, groupID: string): string {
  if (!source) return "Chưa đặt đích, Máy giữ bản đang chạy.";
  const target = version === null ? "Giữ nguyên bản đang chạy." : `Phiên bản ${version}.`;
  return `${target} ${source.group_id === groupID ? "Đặt riêng cho nhóm này." : `Kế thừa từ ${refName(source)}.`}`;
}

// Nhóm phía trên có đang khoá phiên bản Agent đích không. Nhóm tự khoá thì vẫn sửa được chính nó.
export function isVersionLockedAbove({ effective_agent_version }: GroupPolicy, groupID: string): boolean {
  const locked_by = effective_agent_version?.locked_by;
  return Boolean(locked_by) && locked_by!.group_id !== groupID;
}

// Câu nói ai đang khoá phiên bản Agent đích của nhóm groupID; null khi không khoá.
export function versionLockText(policy: GroupPolicy, groupID: string): string | null {
  const locked_by = policy.effective_agent_version?.locked_by;
  if (!locked_by) return null;
  return isVersionLockedAbove(policy, groupID) ? `${upperFirst(refName(locked_by))} đang khoá phiên bản Agent đích.`
    : "Nhóm này đang khoá phiên bản Agent đích cho các nhóm bên dưới.";
}

// Phần đích của riêng một nhóm ở một phiên bản policy. Nhóm gốc không có nhóm cha để kế thừa.
export function agentVersionText({ mode, version, locked }: AgentVersionSetting, groupID: string): string {
  const target = mode === "version" ? `Phiên bản ${version}`
    : mode === "keep" ? "Giữ nguyên bản đang chạy"
      : groupID === rootGroupID ? "Chưa đặt đích" : "Kế thừa nhóm cha";
  return locked ? `${target}, khoá cho các nhóm bên dưới` : target;
}

// Tổng số Máy có đích của một nhóm: cộng mọi trạng thái nâng cấp.
export function upgradeTotal({ on_target, waiting, downloading, restarting, failed, higher, unsupported }: UpgradeCounts): number {
  return on_target + waiting + downloading + restarting + failed + higher + unsupported;
}

// Tiến độ của một nhóm, gồm nhóm con. Số bằng 0 thì không nhắc.
export function upgradeProgressText(counts: UpgradeCounts): string {
  const { on_target, failed, higher, unsupported } = counts;
  const parts = [`${number.format(on_target)}/${number.format(upgradeTotal(counts))} Máy đã lên đích`];
  if (failed > 0) parts.push(`${number.format(failed)} Máy lỗi`);
  if (higher > 0) parts.push(`${number.format(higher)} Máy đang chạy bản cao hơn đích`);
  if (unsupported > 0) parts.push(`${number.format(unsupported)} Máy có Agent chưa hỗ trợ`);
  return `Gồm nhóm con: ${parts.join(", ")}.`;
}

// Câu trong hộp "Đây là hạ phiên bản": bao nhiêu Máy của các nhóm nhận đích đang chạy bản cao hơn (06.21 mục 15).
export function downgradeText({ downgrade, machines }: UpgradeImpact, version: string): string {
  return `${number.format(downgrade)} trên ${number.format(machines)} Máy đang chạy bản cao hơn ${version}.`;
}

// Số Máy sẽ nâng cấp của một lần đổi đích (06.21 mục 6.2 và 15). target là phiên bản sẽ đặt, null khi trang không biết
// (kế thừa nhóm cha) hoặc không có đích. downgrading là người dùng đã đánh dấu ô hạ; chưa đánh dấu thì Máy đang chạy bản
// cao hơn giữ nguyên, vì hạ phiên bản cần xác nhận riêng.
export function upgradeText({ upgrade, downgrade, download_bytes }: UpgradeImpact, target: string | null, downgrading = false): string {
  const to = target ? ` lên ${target}` : "";
  if (downgrading && downgrade > 0) {
    const sentences = upgrade > 0 ? [`${number.format(upgrade)} Máy sẽ nâng cấp${to}.`] : [];
    // Lượng tải của bản xem trước đã gồm cả Máy sẽ hạ, nên đứng thành một câu chung.
    sentences.push(`${number.format(downgrade)} Máy sẽ hạ${target ? ` về ${target}` : ""}.`, `Tải khoảng ${sizeText(download_bytes)}.`);
    return sentences.join(" ");
  }
  const sentences = [upgrade > 0 ? `${number.format(upgrade)} Máy sẽ nâng cấp${to}, tải khoảng ${sizeText(download_bytes)}.`
    : "Không Máy nào sẽ nâng cấp."];
  if (downgrade > 0) sentences.push(`${number.format(downgrade)} Máy đang chạy bản cao hơn giữ nguyên.`);
  return sentences.join(" ");
}

// Câu ảnh hưởng của mục "Phiên bản Agent đích". Số "Agent chưa hỗ trợ" lấy từ impact.upgrade, không lấy
// unsupported_machines: số sau đếm cả Máy đã ở đích.
export function versionImpactText({ groups, machines, upgrade }: Impact, target: string | null, downgrading = false): string {
  // Xác nhận hạ mà đích không đổi thì không nhóm nào đổi đích, nhưng vẫn có việc xảy ra với Máy.
  if (groups === 0 && !(upgrade && upgrade.downgrade > 0)) return "Không nhóm nào đổi phiên bản Agent đích.";
  const sentences = [groups === 0 ? "Đích không đổi."
    : `${number.format(groups)} nhóm, ${number.format(machines)} Máy sẽ đổi phiên bản Agent đích.`];
  if (upgrade) {
    sentences.push(upgradeText(upgrade, target, downgrading));
    if (upgrade.unsupported > 0) sentences.push(`${number.format(upgrade.unsupported)} Máy có Agent chưa hỗ trợ nên không đổi.`);
  }
  return sentences.join(" ");
}

// Câu ảnh hưởng của lần dời nhóm (06.21 mục 6.2). Mỗi nhóm trong nhánh có thể nhận một đích khác nhau nên câu không nêu
// phiên bản. upgrade vắng là không nhóm nào đổi đích, hoặc Agent Management là bản cũ.
export function moveImpactText(impact: Impact): string {
  const changed = impactText(impact, "policy");
  return impact.upgrade ? `${changed} ${upgradeText(impact.upgrade, null)}` : changed;
}

// Những mục policy mà nhóm phía trên đang khoá, cho lần quay về bị từ chối: server không nói mục nào. null khi bản vừa đọc
// không còn mục nào bị khoá.
export function lockedSectionsText(policy: GroupPolicy, groupID: string): string | null {
  const names = [isLockedAbove(policy, groupID) && "lịch quét", ...listSections.map((section) =>
    listLockedAbove(policy, section, groupID) && lowerFirst(listLabels[section])),
  isVersionLockedAbove(policy, groupID) && "phiên bản Agent đích"].filter(Boolean);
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
export function lossText({ scan_schedule, lists, agent_version }: PolicyLoss): string {
  const parts = lists.map(({ section, entries, locked }) => {
    const name = lowerFirst(listLabels[section]);
    if (entries === 0) return `khoá riêng ở ${name}`;
    return `${locked ? "khoá riêng và " : ""}${number.format(entries)} mục ${name}`;
  });
  if (scan_schedule) {
    const { value, locked } = scan_schedule;
    parts.push([locked && "khoá riêng", value && `lịch riêng: ${lowerFirst(scheduleText(value))}`].filter(Boolean).join(" và "));
  }
  if (agent_version) {
    const { mode, version, locked } = agent_version;
    parts.push(mode === "inherit" ? "khoá riêng ở phiên bản Agent đích"
      : `${locked ? "khoá riêng và " : ""}phiên bản Agent đích riêng: ${mode === "keep" ? "giữ nguyên bản đang chạy" : version}`);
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
  TRIAL_GROUP_IN_USE: "Nhóm này đang dùng để thử bộ nhận diện. Chọn nhóm thử khác trước.",
  POLICY_SECTION_LOCKED: "Nhóm phía trên đang khoá mục policy này.",
  AGENT_VERSION_UNAVAILABLE: "Phiên bản này không còn trong kho gói. Chọn bản khác.",
  AGENT_VERSION_HALTED: "Server đang ngừng phiên bản này nên chưa đặt làm đích được.",
  CONFIRM_DOWNGRADE_NOT_ALLOWED: "Lần lưu này không xác nhận hạ được: phải chọn một số phiên bản.",
  DOWNGRADE_COUNT_CHANGED: "Nhóm vừa có thêm Máy, xem lại trước khi hạ.",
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
