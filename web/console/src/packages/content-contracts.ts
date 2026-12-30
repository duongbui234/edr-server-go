import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { shortMoment } from "../machines/contracts";
import type { StoredPackage } from "./contracts";

// Phát hành bộ nhận diện mã độc trên trang Gói cập nhật (06.20 mục 25.3 và 33). API Gateway dựng các thân ở
// internal/apigateway/content_rollout.go; đổi bên nào phải đổi bên kia.

const time = z.iso.datetime({ offset: true });
const count = z.number().int().nonnegative();
// Nhóm ngoài phạm vi người xem thì server nói có một nhóm mà không cho mã lẫn tên (outside_scope).
const group = z.object({ group_id: z.string().nullable(), name: z.string().nullable() });
export const groupName = (value: z.infer<typeof group>) => value.name ?? "ngoài phạm vi của bạn";

// Một lần phát hành. stage lạ làm cả phản hồi thành lỗi, thay vì hiện một tình hình sai.
export const releaseSchema = z.object({
  release_id: z.string(), // Khoá của lần phát hành, để hỏi danh sách Máy.
  version: z.string(), // Ba số.
  origin: z.string(), // release, release_now hoặc return; tên ở originText.
  stage: z.enum(["trial", "released", "previous", "ended"]),
  available: z.boolean(), // Gói còn dùng được trong kho; false thì không Máy nào nhận thêm.
  started_at: time.nullable(), // Lúc bấm.
  started_by_name: z.string(), // Người bấm.
  reason: z.string().nullable(), // Lý do người bấm ghi; chỉ hiện như chữ thường.
  trial_group: group.nullable(), // Nhóm thử lúc bấm; null khi không thử.
  trial_hours: count,
  clock_from: time.nullable(), // Mốc tính giờ thử; null khi chưa Máy thử nào nạp.
  release_due_at: time.nullable(), // Lúc sớm nhất tự ra mọi Máy; null khi đồng hồ thử chưa chạy hoặc đang đứng.
  hold_due_at: time.nullable(), // Qua giờ này mà chưa đạt thì bản đang thử bị giữ lại; null khi không chờ.
  held_reason: z.string().nullable(), // Vì sao bị giữ lại; chữ ở heldCauseText. null khi không bị giữ.
  held_at: time.nullable(), // Lúc bị giữ lại; null khi không bị giữ.
  paused_reason: z.string().nullable(), // manual hoặc restored; null khi không tạm dừng.
  paused_at: time.nullable(), // Lúc tạm dừng; null khi không tạm dừng.
  released_at: time.nullable(), // Lúc ra mọi Máy; null khi chưa.
  ended_reason: z.string().nullable(), // Vì sao kết thúc; tên ở endedText.
  ended_at: time.nullable(),
  ended_note: z.string().nullable(), // Lời người kết thúc để lại; chỉ hiện như chữ thường.
  bad: z.boolean(), // Bị đánh dấu lỗi.
  machines: count, // Số Máy đang được giao bản này.
  loaded: count, // Trong đó đã báo đang chạy.
  failed: count, // Trong đó báo không nạp được.
  not_retrying: count, // Trong số lỗi: Máy không tự thử lại bản này nữa.
  quarantined_files: count, // Tệp bị cách ly trên Máy thử trong lúc thử, kể cả phần đã cho qua.
  // Các trường dưới chỉ có giá trị với bản đang thử.
  silent: count, // Số Máy thử chưa ổn.
  waiting_for: z.string().nullable(), // Đủ giờ thử mà chưa ra thì đang chờ: machines hoặc package.
  unreviewed_failures: count, // Số Máy nạp lỗi chưa ai cho qua.
  unreviewed_files: count, // Số tệp bị cách ly chưa ai cho qua.
  unreviewed_lost: count, // Số Máy chưa ổn đã gỡ, cài lại hay rời nhóm thử mà chưa ai cho qua.
});
export type ContentRelease = z.infer<typeof releaseSchema>;

// Tình hình hiện tại: thân của GET /content-rollout và phản hồi của hai nút phát hành.
export const rolloutSchema = z.object({
  revision: z.number().int(), // Gửi lại khi bấm, để server từ chối khi tình hình đã đổi.
  trial: releaseSchema.nullable(),
  released: releaseSchema.nullable(),
  previous: releaseSchema.nullable(),
  trial_group: group.nullable(), // Nhóm thử cho lần kế tiếp; null là bản mới ra thẳng mọi Máy.
  trial_hours: count,
  trial_group_machines: count, // Số Máy của nhóm thử đã chọn; 0 khi chưa chọn.
  newest_version: z.string().nullable(), // Phiên bản cao nhất còn dùng được; null khi chưa nhập lần nào.
  newest_imported_at: time.nullable(), // Lần nhập gần nhất làm phiên bản đó cao lên.
  import_overdue: z.boolean(), // Đã quá 7 ngày kể từ mốc trên.
});
export type ContentRollout = z.infer<typeof rolloutSchema>;

export const releasePageSchema = z.object({ items: z.array(releaseSchema), next_cursor: z.string().min(1).nullable() });

// Một Máy với một lần phát hành.
const contentLoadSchema = z.object({
  machine_id: z.uuid(),
  hostname: z.string(),
  group: group.nullable(),
  state: z.enum(["loading", "loaded", "failed", "silent", ""]), // Rỗng khi Máy chỉ có tệp bị cách ly, chưa được phép nạp.
  failure: z.string().nullable(), // Mã lý do; chữ ở contentFailureText.
  detail: z.string().nullable(), // Lời của Agent: dữ liệu không tin được, chỉ hiện như chữ thường.
  changed_at: time.nullable(), // Lúc nạp, lỗi, hoặc được phép.
  gone: z.boolean(), // Bản cài này đã gỡ hoặc đã được cài lại.
  crashes: count, // Số lần chết đột ngột khi chạy bản này.
  quarantined_files: count, // Tệp của Máy này bị cách ly trong lúc thử.
  unsure_reason: z.string().nullable(), // Vì sao Máy thử chưa ổn; chữ ở unsureText.
  reported_at: time.nullable(), // Lần báo gần nhất, đi cùng unsure_reason.
});
export type ContentLoad = z.infer<typeof contentLoadSchema>;
export const contentLoadPageSchema = z.object({
  items: z.array(contentLoadSchema), next_cursor: z.string().min(1).nullable(),
  outside_scope: count, // Số Máy cùng loại mà người xem không được thấy tên.
});

export const loadStateLabels: Record<ContentLoad["state"], string> = {
  loading: "Đang nạp", loaded: "Đã nạp", failed: "Lỗi", silent: "Chưa ổn", "": "Chưa được phép nạp",
};

// Các bộ lọc của danh sách Máy, đúng tập server nhận (ContentLoadStates ở internal/contract/agentmanagementcontract).
export const loadFilters = [
  ["", "Mọi Máy"], ["loading", "Đang nạp"], ["loaded", "Đã nạp"], ["failed", "Lỗi"], ["silent", "Chưa ổn"],
  ["lost", "Chưa ổn mà đã gỡ hoặc rời nhóm"], ["quarantined", "Có tệp bị cách ly"],
] as const;
export type LoadFilter = (typeof loadFilters)[number][0];

// Vì sao một Máy thử chưa ổn (06.20 mục 33); null khi Máy không thuộc loại đó.
export function unsureText({ unsure_reason, reported_at, crashes }: ContentLoad, now: Date): string | null {
  switch (unsure_reason) {
    case null: return null;
    case "silent": return reported_at ? `Không báo về từ ${shortMoment(reported_at, now)}` : "Chưa báo về lần nào";
    case "crashed": return `Vừa chết đột ngột ${numberText(crashes)} lần khi chạy bản này, chờ chạy yên đủ 8 giờ`;
    case "not_running": return "Chưa chạy được bản này";
    case "reconnected": return "Vừa nối lại, chờ báo đều 10 phút";
    case "just_allowed": return "Vừa được phép nạp";
    default: return unsure_reason;
  }
}

// Vì sao bản đang thử bị giữ lại (06.20 mục 26.4), không có chữ hoa đầu câu nào ngoài tên riêng.
export function heldCauseText({ held_reason, unreviewed_failures, unreviewed_files, silent, machines }: ContentRelease): string {
  switch (held_reason) {
    case "load_failed": return `${numberText(unreviewed_failures)} Máy thử không nạp được bản này`;
    case "quarantine": return `${numberText(unreviewed_files)} tệp bị cách ly trên Máy thử trong lúc thử`;
    case "not_loaded": return "sau 24 giờ chưa Máy thử nào nạp bản này";
    case "silent": {
      // Số đếm theo lúc này, có thể đã khác lúc giữ: chỉ ghi khi còn nghĩa.
      const who = silent > 0 && silent <= machines ? `${numberText(silent)} trên ${numberText(machines)} Máy thử` : "Máy thử";
      return `đã đợi thêm 24 giờ sau giờ thử mà ${who} chưa ổn: không báo về, vừa chết đột ngột, hoặc chưa chạy được bản này`;
    }
    case "package_missing": return "gói không còn trong kho nên không ra mọi Máy được";
    case "restored": return "database vừa được khôi phục, bản này có thể đã bị bỏ sau đó";
    default: return held_reason ?? "không rõ lý do";
  }
}

// Câu của hộp Cho đi tiếp khi server từ chối vì tình hình đã xấu hơn lúc xem: nói thêm cái gì. seen là số đã hiện.
export function worseText(seen: ContentRelease, now: ContentRelease): string {
  const more = ([
    [now.unreviewed_failures - seen.unreviewed_failures, "Máy lỗi"],
    [now.unreviewed_files - seen.unreviewed_files, "tệp bị cách ly"],
    [now.unreviewed_lost - seen.unreviewed_lost, "Máy đã gỡ hoặc rời nhóm"],
  ] as const).filter(([extra]) => extra > 0).map(([extra, what]) => `${numberText(extra)} ${what}`);
  return more.length ? `Vừa có thêm ${more.join(", ")}. Xem lại rồi bấm.` : "Tình hình vừa đổi, xem lại rồi bấm.";
}

// Các câu của hộp Cho đi tiếp: cái gì được cho qua, và cái gì nút này không làm được.
export function continueTexts(trial: ContentRelease): { accepted: string; lost: string | null; notRetrying: string | null; nobodyLeft: string | null } {
  const accepted = [
    ...(trial.unreviewed_failures > 0 ? [`${numberText(trial.unreviewed_failures)} Máy lỗi`] : []),
    ...(trial.unreviewed_files > 0 ? [`${numberText(trial.unreviewed_files)} tệp bị cách ly`] : []),
  ];
  const lost = numberText(trial.unreviewed_lost);
  return {
    accepted: accepted.length ? `${accepted.join(" và ")} sẽ được cho qua. Các Máy thử còn lại chạy tiếp.` : "Bản này chạy tiếp ở các Máy thử.",
    lost: trial.unreviewed_lost > 0 ? `${lost} Máy đã bị gỡ, cài lại hoặc rời nhóm thử khi chưa ổn. Có thể chính bản này làm hỏng chúng. `
      + `Bấm tiếp là bỏ qua ${lost} Máy đó.` : null,
    notRetrying: trial.not_retrying > 0 ? `${numberText(trial.not_retrying)} Máy đã chết hoặc không trả lời ba lần vì bản này: `
      + "chúng không thử lại, dùng bản cũ tới khi có bản khác." : null,
    nobodyLeft: trial.not_retrying > 0 && trial.not_retrying >= trial.machines
      ? "Không còn Máy thử nào chạy bản này nên nó không tự ra được. Muốn ra thì bấm Phát hành ngay." : null,
  };
}

// Lý do một Máy không nạp được (06.20 mục 33).
const failureTexts: Readonly<Record<string, string>> = {
  package_invalid: "Gói không qua được kiểm tra trên Máy",
  storage: "Máy hết chỗ hoặc không ghi được đĩa",
  engine: "Công cụ quét không nhận bộ nhận diện này, hoặc nạp quá 10 phút chưa xong; Máy vẫn dùng bản cũ",
  crash: "Windows, Agent hoặc công cụ quét chết đột ngột ba lần vì bản này; Máy đã rời nó và không thử lại khi còn bản khác dùng được",
  no_answer: "Máy đã chết ba lần trong lúc nạp mà không lần nào báo được kết quả; server không cho nó nạp bản này nữa khi còn bản khác dùng được",
  other: "Agent báo một lỗi mà server chưa biết",
};

// Câu của một mã lý do; mã chưa biết, tức server mới hơn trang, hiện nguyên để còn tra được.
export function contentFailureText(code: string): string {
  return failureTexts[code] ?? code;
}

const origins: Readonly<Record<string, string>> = { release: "Phát hành", release_now: "Phát hành ngay", return: "Quay lại bản trước" };
export const originText = (origin: string) => origins[origin] ?? origin;

const endings: Readonly<Record<string, string>> = {
  replaced: "Có bản mới thay", superseded: "Có bản thử khác thay", dropped: "Đã bỏ", returned: "Đã quay lại bản trước", stopped: "Đã dừng thử",
};

// Lần phát hành đang ở đâu, hoặc kết thúc vì sao.
export function releaseStageText({ stage, held_at, paused_at, ended_reason }: ContentRelease): string {
  const paused = paused_at ? ", đang tạm dừng" : "";
  switch (stage) {
    case "trial": return `${held_at ? "Bị giữ lại" : "Đang thử"}${paused}`;
    case "released": return `Đang phát hành${paused}`;
    case "previous": return "Bản trước";
    case "ended": return ended_reason ? endings[ended_reason] ?? ended_reason : "Đã kết thúc";
  }
}

// So hai phiên bản ba số, từng số một. Số dương khi a mới hơn b.
function compareVersions(a: string, b: string): number {
  const left = a.split(".").map(Number), right = b.split(".").map(Number);
  return left.map((part, index) => part - (right[index] ?? 0)).find((difference) => difference !== 0) ?? 0;
}

// Trạng thái của một phiên bản trong kho (06.20 mục 22).
//   history: các lần phát hành đã biết, mới trước; chỉ để biết phiên bản đã kết thúc có bị đánh dấu lỗi không.
export function versionStateText(version: string, rollout: ContentRollout, history: readonly ContentRelease[]): string {
  const open = [rollout.trial, rollout.released, rollout.previous].find((release) => release?.version === version);
  if (open) return releaseStageText(open);
  return history.find((release) => release.version === version)?.bad ? "Đã đánh dấu lỗi" : "Trong kho";
}

// Các nút áp dụng được cho một dòng của bảng (06.20 mục 27.1). Server kiểm lại mọi điều kiện này; đây chỉ để không hiện nút
// bấm vào là bị từ chối.
//   release:    gói dùng được, cao hơn bản đang phát hành và cao hơn bản đang thử.
//   releaseNow: như trên, hoặc là chính bản đang thử.
export function releaseActions(item: Pick<StoredPackage, "version" | "state">, rollout: ContentRollout): { release: boolean; releaseNow: boolean } {
  const above = (other: ContentRelease | null) => other === null || compareVersions(item.version, other.version) > 0;
  const release = item.state === "available" && above(rollout.released) && above(rollout.trial);
  return { release, releaseNow: release || item.state === "available" && rollout.trial?.version === item.version && above(rollout.released) };
}

const numbers = new Intl.NumberFormat("vi-VN");
export const numberText = (value: number) => numbers.format(value);

// Các câu của khối tình hình trên bảng (06.20 mục 33).
//   now: giờ của trình duyệt, chỉ để quyết có ghi năm vào mốc giờ hay không.
export function rolloutLines(rollout: ContentRollout, now: Date): string[] {
  const { released, trial, previous, trial_group, trial_hours, import_overdue, newest_version, newest_imported_at } = rollout;
  const lines: string[] = [];
  const unavailable = (release: ContentRelease) =>
    `Gói ${release.version} không còn dùng được trong kho nên không Máy nào nhận thêm. Nhập lại tệp.`;
  if (released) {
    const since = released.released_at ? ` từ ${shortMoment(released.released_at, now)}` : "";
    lines.push(`Đang phát hành ${released.version}${since}. ${numberText(released.loaded)} trên ${numberText(released.machines)} Máy đã nạp, `
      + `${numberText(released.failed)} Máy lỗi.`);
    if (!released.available) lines.push(unavailable(released));
  }
  if (trial) {
    lines.push(`Đang thử ${trial.version}${trial.trial_group ? ` ở nhóm ${groupName(trial.trial_group)}` : ""}, `
      + `${numberText(trial.loaded)} trên ${numberText(trial.machines)} Máy đã nạp, ${numberText(trial.failed)} Máy lỗi.`);
    if (!trial.held_at && !trial.paused_at) lines.push(...trialProgressLines(trial, now)); // Bị giữ thì dải cảnh báo nói.
    if (!trial.available) lines.push(unavailable(trial));
  }
  if (previous) lines.push(`Bản trước: ${previous.version}.`);
  if (released?.paused_at) lines.push(pausedReleaseText(released, previous));
  if (trial?.paused_at) lines.push(`${trial.version} đang tạm dừng ở nhóm thử: Máy thử chưa nhận thì không nhận thêm.`);
  // Database vừa khôi phục thì không có hạn nào tự mở bản đó: câu này đứng đầu tới khi có người bấm Chạy tiếp.
  if (released?.paused_reason === "restored") {
    lines.unshift("Database vừa được khôi phục. Kiểm tra bản này có đúng là bản nên dùng không, rồi bấm Chạy tiếp.");
  }
  if (!released && !trial) lines.push("Chưa phát hành bộ nhận diện nào. Máy chưa có bộ nhận diện thì lớp bảo vệ báo lỗi.");
  if (import_overdue && newest_version && newest_imported_at) {
    lines.push(`Đã quá 7 ngày chưa nhập bộ nhận diện mới. Bản mới nhất là ${newest_version}, nhập lúc ${shortMoment(newest_imported_at, now)}.`);
  }
  lines.push(trial_group ? `Nhóm thử cho lần phát hành kế tiếp: ${groupName(trial_group)}, ${trial_hours} giờ.` : noTrialGroupText);
  return lines;
}

// Bản đang phát hành bị tạm dừng thì Máy chưa có nó được giao gì (06.20 mục 33).
function pausedReleaseText(released: ContentRelease, previous: ContentRelease | null): string {
  const waiting = numberText(Math.max(released.machines - released.loaded, 0));
  return previous ? `${released.version} đang tạm dừng: ${waiting} Máy chưa nhận được giao ${previous.version}.`
    : `${released.version} đang tạm dừng: ${waiting} Máy chưa nhận thì giữ nguyên bản đang chạy. Không có bản trước để giao.`;
}

// Vì sao nút Quay lại bản trước đang tắt; null khi bấm được (06.20 mục 27.2).
export function returnBlockedText({ previous }: Pick<ContentRollout, "previous">): string | null {
  if (!previous) return "Chưa có bản trước. Muốn chặn Máy chưa nhận thì bấm Tạm dừng.";
  return previous.available ? null : `Gói ${previous.version} không còn trong kho nên chưa quay lại được. Nhập lại tệp.`;
}

// Đường tới trang Sự kiện đã lọc hoạt động Khắc phục tệp (class_uid 7002, gồm cả cách ly) từ lúc bản này ra mọi Máy.
export function quarantineEventsPath({ released_at }: Pick<ContentRelease, "released_at">): string {
  const params = new URLSearchParams({ class_uid: "7002" });
  if (released_at) params.set("from", new Date(released_at).toISOString());
  return `/events?${params}`;
}

// Bản đang thử bao giờ ra mọi Máy, hoặc vì sao chưa (06.20 mục 26.4 và 33). Một Máy nạp lỗi hay quá 10 tệp bị cách ly thì bản
// không tự ra được nữa: nói thẳng, không hứa giờ. Server vẫn là nơi quyết.
function trialProgressLines(trial: ContentRelease, now: Date): string[] {
  const blockers = [
    ...(trial.unreviewed_failures > 0 ? [`${numberText(trial.unreviewed_failures)} Máy nạp lỗi`] : []),
    ...(trial.unreviewed_files > 10 ? [`${numberText(trial.unreviewed_files)} tệp bị cách ly trên Máy thử`] : []),
  ];
  if (blockers.length > 0) return [`Bản này sắp bị giữ lại: ${blockers.join(", ")}.`]; // Lượt quét kế tiếp giữ nó.
  const holds = (unless: string) => trial.hold_due_at ? ` Quá ${shortMoment(trial.hold_due_at, now)} mà ${unless} thì bản này bị giữ lại.` : "";
  if (!trial.clock_from) return [`Đồng hồ thử chạy khi Máy đầu tiên nạp xong.${holds("chưa có")}`];
  const done = `Đã đủ ${trial.trial_hours} giờ thử`;
  if (trial.waiting_for === "package") return [`${done}, nhưng gói không còn trong kho: nhập lại tệp.${holds("vẫn vậy")}`];
  if (trial.waiting_for === "machines") {
    const unsure = trial.silent <= trial.machines ? `${numberText(trial.silent)} trên ${numberText(trial.machines)}` : numberText(trial.silent);
    return [(trial.silent > 0 ? `${done}, đang chờ Máy thử: ${unsure} Máy chưa ổn, có thể vì đang tắt.`
      : `${done}, đang chờ một Máy thử chạy ổn bản này.`) + holds("vẫn vậy")];
  }
  if (!trial.release_due_at) return [];
  if (new Date(trial.release_due_at) > now) return [`Sớm nhất ${shortMoment(trial.release_due_at, now)} thì ra mọi Máy.`];
  return [`${done}, chờ server đưa ra mọi Máy.`];
}

// Câu của hộp chọn nhóm thử khi không lưu được.
export function trialProblemText(error: unknown): string {
  if (error instanceof ApiError && error.code === "NOT_FOUND") return "Nhóm này vừa bị xoá. Chọn nhóm khác.";
  return releaseProblemText(error);
}

// Thiết đặt thử: nhóm rỗng là không thử; giờ 1–72 như server kiểm.
export const trialSettingsSchema = z.object({
  hours: z.number("Ghi số giờ từ 1 tới 72.").int("Ghi số giờ nguyên.").min(1, "Ít nhất 1 giờ.").max(72, "Nhiều nhất 72 giờ."),
});

export const noTrialGroupText = "Chưa chọn nhóm thử nên bản mới sẽ ra thẳng mọi Máy.";

// Câu hỏi lại khi server trả RELEASE_MARKED_BAD: nói lúc nào và vì sao nếu lịch sử còn nhớ.
export function markedBadText(version: string, history: readonly ContentRelease[], now: Date): string {
  const bad = history.find((release) => release.version === version && release.bad);
  const when = bad?.ended_at ? ` lúc ${shortMoment(bad.ended_at, now)}` : "";
  const why = bad?.ended_note ? `: ${bad.ended_note}` : "";
  return `${version} từng bị đánh dấu lỗi${when}${why}${/[.!?]$/.test(why) ? "" : "."} Vẫn phát hành?`;
}

// Câu của hộp khi bấm phát hành không được, theo mã của server. Mất liên lạc giữa chừng thì server có thể đã nhận lệnh.
export function releaseProblemText(error: unknown): string {
  if (!(error instanceof ApiError) || error.status >= 500) {
    return "Mất liên lạc với EDR Server nên chưa biết lệnh đã được nhận chưa. Xem lại tình hình, rồi bấm lần nữa nếu cần.";
  }
  switch (error.code) {
    case "ROLLOUT_CHANGED": return "Tình hình vừa đổi, xem lại rồi bấm.";
    case "CONTENT_UNAVAILABLE": return "Bộ nhận diện này không còn trong kho gói.";
    case "RELEASE_NOT_NEWER": return "Bản này không cao hơn bản đang phát hành hoặc bản đang thử.";
    case "TRIAL_GROUP_GONE": return "Nhóm thử đã chọn vừa bị xoá.";
    case "RELEASE_ENDED": return "Bản này không còn ở trạng thái bấm nút đó được. Xem lại tình hình.";
    case "NO_PREVIOUS_CONTENT": return "Không còn bản trước để quay lại.";
    case "FORBIDDEN": return "Chỉ Administrator có phạm vi toàn bộ nhóm phát hành được bộ nhận diện.";
    default: return apiErrorMessage(error);
  }
}

// Lý do của Phát hành ngay: 10 tới 500 ký tự trên một dòng, như server kiểm.
export const releaseReasonSchema = z.object({
  reason: z.string().trim().min(10, "Ghi lý do ít nhất 10 ký tự.").max(500, "Lý do dài nhất 500 ký tự.")
    .refine((value) => !/[\p{Cc}\u2028\u2029]/u.test(value), "Lý do không được có ký tự điều khiển."),
});
