// Hợp đồng, câu chữ và các quyết định thuần của huỷ đăng ký, mã gỡ và cấp lại bí mật (LLD 9.7 mục 8.4 và 10). Hàm thuần, không
// đụng tới trang.
import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { endedLabels } from "../commands/contracts";
import { shortMoment, type InstallationUninstall, type MachineDetail, type MachineInstallation } from "./contracts";

const time = z.iso.datetime({ offset: true });

// Phản hồi của POST …/unenroll. existing: đã huỷ từ trước, và unenrolled_by là người đã huỷ lần đó.
export const unenrolledSchema = z.object({
  unenrolled_at: time, unenrolled_by: z.string(), reason: z.string(), existing: z.boolean(), closed_requests: z.number().int().nonnegative(),
});
export type Unenrolled = z.infer<typeof unenrolledSchema>;

// Phản hồi của POST …/uninstall-codes, nơi duy nhất có mã. Chỉ giữ trong state của hộp thoại: không đưa vào cache của
// react-query, địa chỉ hay kho của trình duyệt. Bảng chữ của mã không có I, L, O, U (LLD 9.7 mục 4.1).
export const issuedSchema = z.object({
  code: z.string().regex(/^[0-9A-HJKMNP-TV-Z]{4}(-[0-9A-HJKMNP-TV-Z]{4}){3}$/), issued_at: time, expires_at: time,
});
export type IssuedCode = z.infer<typeof issuedSchema>;

// Phản hồi của POST …/uninstall-secret/rotate.
export const rotatedSchema = z.object({ requested_at: time, requested_by: z.string(), existing: z.boolean() });

// Lý do của cả ba thao tác, kiểm như CleanLifecycleReason của server. Đếm ký tự Unicode như server, không đếm đơn vị UTF-16.
export const lifecycleReason = z.string().trim().min(1, "Hãy ghi lý do.")
  .refine((text) => [...text].length <= 500, "Lý do dài quá 500 ký tự.")
  .refine((text) => !/[\p{Cc}\u2028\u2029]/u.test(text), "Lý do chỉ được là một dòng chữ.");

// Các hạn của mã gỡ (LLD 9.7 mục 10), tính bằng giây.
export const codeTTLChoices = [
  { seconds: 3_600, label: "1 giờ" },
  { seconds: 14_400, label: "4 giờ" },
  { seconds: 86_400, label: "24 giờ" },
  { seconds: 259_200, label: "3 ngày" },
  { seconds: 604_800, label: "7 ngày" },
] as const;
export const defaultCodeTTL = 86_400;

// Dung sai khi so hạn chứng chỉ (giờ server) với đồng hồ của trình duyệt, như nút Quét ngay.
const expirySkewMs = 5 * 60_000;

type Reach = Pick<MachineInstallation, "lifecycle" | "certificate">;
const isCurrent = ({ lifecycle }: Pick<MachineInstallation, "lifecycle">) => lifecycle === "active" || lifecycle === "lost";
const certificateExpired = ({ certificate }: Reach, now: Date) => certificate !== null && Date.parse(certificate.not_after) <= now.getTime() - expirySkewMs;

// Bản cài còn nối về server được không. Không thì nó không nhận được bí mật mới, và gỡ xong cũng không báo về được.
function canReconnect(item: Reach, now: Date): boolean {
  return isCurrent(item) && !item.certificate?.revoked_at && !certificateExpired(item, now);
}

// Bản cài mà mục Huỷ đăng ký và gỡ của ngăn chi tiết nói tới: Agent hiện hành, hoặc bản cài mới nhất khi Máy chỉ còn lịch sử.
export function shownInstallation({ agent_id, installations }: Pick<MachineDetail, "agent_id" | "installations">): MachineInstallation | undefined {
  return agent_id === null ? installations[0] : installations.find((item) => item.agent_id === agent_id);
}

// Trang sắp đổi mà không cần ai làm gì thêm: Agent đang online thường nhận bí mật mới ngay, nên hỏi lại dày như lúc chờ policy.
export function awaitsSecret(detail: Pick<MachineDetail, "agent_id" | "connection" | "installations">): boolean {
  return detail.connection === "online" && Boolean(shownInstallation(detail)?.uninstall?.rotation);
}

type Availability = InstallationUninstall["code_availability"];
// Vì sao không gỡ được bằng mã, đặt sau dấu hai chấm hoặc chữ "vì".
const noCodeReasons: Readonly<Record<Exclude<Availability, "available">, string>> = {
  unsupported: "Agent bản này chưa biết kiểm mã",
  not_stored: "Agent chưa từng xác nhận đã lưu bí mật",
  lost: "Agent đã báo mất bí mật",
};

// Kết thúc câu bằng dấu chấm; lý do do người dùng nhập có thể đã có sẵn.
const sentence = (text: string) => /[.!?…]$/.test(text) ? text : `${text}.`;
const byWhom = (role: string, name: string, reason: string) => `${role}: ${name}. ${sentence(`Lý do: ${reason}`)}`;

const verdictTexts = {
  valid: " bằng mã server đã cấp",
  expired: " bằng mã đã hết hạn",
  voided: " bằng mã đã bị huỷ",
  unknown: " bằng mã server không có hồ sơ",
} as const;

// Câu "Đã gỡ lúc…" kèm kết luận về mã; null khi chưa có tin gỡ.
function uninstalledText({ lifecycle, uninstall }: MachineInstallation, now: Date): string | null {
  const at = uninstall?.uninstalled_at;
  if (!at) return lifecycle === "uninstalled" ? "Đã gỡ." : null;
  const gone = `Đã gỡ lúc ${shortMoment(at, now)}`;
  if (uninstall.verdict === "unverified") {
    const restored = uninstall.secret_doubtful_since;
    // Chỉ nói giờ khôi phục khi đúng là lần trước lúc gỡ; lần sau đó không liên quan tới kết luận này.
    const since = restored && Date.parse(restored) <= Date.parse(at) ? ` lúc ${shortMoment(restored, now)}` : "";
    return `${gone}, chưa đối chiếu được mã, vì database vừa khôi phục${since}.`;
  }
  // Mã hết hạn bao lâu rồi giúp phân biệt đồng hồ Máy chạy chậm với người cố dùng lại mã cũ.
  const expiry = uninstall.verdict === "expired" && uninstall.used_code_expires_at ? ` từ ${shortMoment(uninstall.used_code_expires_at, now)}` : "";
  return `${gone}${uninstall.verdict ? verdictTexts[uninstall.verdict] : ""}${expiry}.`;
}

// Câu nói vì sao bản cài không còn được quản lý hoặc không nối về được; null khi nó đang hoạt động bình thường.
function endedText(item: MachineInstallation, all: readonly MachineInstallation[], now: Date): string | null {
  const { lifecycle, unenrollment, certificate, replaced_by } = item;
  if (unenrollment) {
    return sentence(`Đã huỷ đăng ký ở server lúc ${shortMoment(unenrollment.unenrolled_at, now)} bởi ${unenrollment.unenrolled_by_name}: ${unenrollment.reason}`);
  }
  if (lifecycle === "unenrolled") return "Đã huỷ đăng ký ở server.";
  if (lifecycle === "replaced") {
    // Bản cài mới vào đúng lúc duyệt thay. Nó nằm ngoài phạm vi của người xem thì không biết giờ.
    const newer = replaced_by && all.find(({ agent_id }) => agent_id === replaced_by);
    return `Đã bị thay bằng bản cài mới${newer ? ` lúc ${shortMoment(newer.enrolled_at, now)}` : ""}.`;
  }
  if (!isCurrent(item) || !certificate) return null;
  if (certificate.revoked_at) return `Chứng chỉ đã bị thu hồi lúc ${shortMoment(certificate.revoked_at, now)}.`;
  return certificateExpired(item, now) ? `Chứng chỉ đã hết hạn lúc ${shortMoment(certificate.not_after, now)}.` : null;
}

// Lần cấp mã gần nhất: hạn, người lấy, lý do, và mã đó còn gỡ được Máy không. gone: đã có tin gỡ nên không nhắc chuyện chờ xác
// nhận hay mã còn dùng được.
function codeNotes(item: MachineInstallation, gone: boolean, now: Date): string[] {
  const code = item.uninstall?.last_code;
  if (!code) return [];
  const notes = [
    `Đã cấp mã gỡ lúc ${shortMoment(code.issued_at, now)}, dùng tới ${shortMoment(code.expires_at, now)}${gone ? "" : ", chưa có xác nhận đã gỡ"}.`,
    byWhom("Người lấy mã", code.issued_by_name, code.reason),
  ];
  const usable = !gone && Date.parse(code.expires_at) > now.getTime();
  if (code.status === "superseded" && !gone) {
    notes.push(`Mã không dùng được nữa: Máy đã nhận bí mật mới${usable ? ", trừ khi Máy mất kết nối đúng lúc đổi" : ""}.`);
  } else if (code.status === "superseded" || code.status === "voided") {
    const voided = `Mã đã bị huỷ${code.voided_at ? ` lúc ${shortMoment(code.voided_at, now)}` : ""}`;
    if (!usable) notes.push(`${voided}.`); // Quá hạn thì Agent từ chối, nên không nói là vẫn gỡ được.
    else if (canReconnect(item, now)) notes.push(`${voided}, nhưng vẫn gỡ được Máy cho tới khi Máy nhận bí mật mới.`);
    else notes.push(`${voided}, nhưng Máy sẽ không nhận được bí mật mới, nên mã vẫn gỡ được Máy tới hết hạn.`);
  }
  return notes;
}

// Các câu về việc huỷ đăng ký và gỡ của một bản cài, theo bảng ở LLD 9.7 mục 10. Rỗng khi chưa có gì xảy ra. Câu lấy được mã
// hay không nằm riêng ở availabilityText, vì nút Lấy mã gỡ dẫn tới nó.
//
// - all:    mọi bản cài của Máy mà người xem được thấy, để biết bản cài thay thế vào lúc nào.
// - online: Agent hiện hành đang online.
export function installationNotes(item: MachineInstallation, all: readonly MachineInstallation[], online: boolean, now: Date): string[] {
  const notes: string[] = [];
  const goneText = uninstalledText(item, now);
  const gone = goneText !== null;
  if (gone) notes.push(goneText);
  const ended = endedText(item, all, now);
  if (ended) {
    notes.push(gone ? ended : `${ended} Việc này không gỡ phần mềm khỏi Máy: chưa ai gỡ thì nó vẫn còn đó, và khi gỡ xong Máy không báo về được.`);
  }
  const rotation = item.uninstall?.rotation;
  if (rotation) {
    const keepsOld = item.uninstall?.code_availability === "lost" ? "" : " Trong lúc chờ, mã gỡ vẫn theo bí mật cũ.";
    notes.push(`Đang chờ Agent nhận bí mật mới từ ${shortMoment(rotation.requested_at, now)}.${keepsOld}`,
      byWhom("Người cấp lại", rotation.requested_by_name, rotation.reason));
  }
  notes.push(...codeNotes(item, gone, now));
  // Server không bao giờ tự suy ra là đã gỡ (LLD 9.7 mục 5.5), nên người trực phải là người kết luận.
  if (item.uninstall?.last_code && !gone && !online && canReconnect(item, now)) {
    notes.push("Nếu biết chắc Agent đã được gỡ lúc Máy mất mạng, hãy huỷ đăng ký để ngừng quản lý Máy.");
  }
  return notes;
}

// Lấy được mã gỡ của bản cài không, và vì sao không; null khi các câu ở installationNotes đã nói đủ.
//
// - newer: Máy đã có bản cài mới hơn bản này.
export function availabilityText(item: MachineInstallation, newer: boolean, now: Date): string | null {
  const { uninstall } = item;
  if (uninstalledText(item, now)) return null;
  if (!uninstall) return "Chưa đọc được trạng thái mã gỡ của bản cài này.";
  const { code_availability: availability, last_code, rotation } = uninstall;
  if (availability === "available") return last_code ? null : "Có thể lấy mã gỡ.";
  if (!canReconnect(item, now)) {
    return `Không gỡ được bằng mã: ${noCodeReasons[availability]}. ${newer ? "Hãy lấy mã của bản cài mới." : "Đăng ký lại Máy bằng token rồi lấy mã của bản cài mới."}`;
  }
  switch (availability) {
    case "unsupported": return "Agent bản này chưa gỡ được bằng mã, hãy nâng cấp Agent.";
    case "not_stored": return "Agent chưa xác nhận đã lưu bí mật, chờ nó nối vào.";
    case "lost": return rotation ? "Agent đã báo mất bí mật cũ, nên chưa lấy được mã gỡ cho tới khi nó nhận bí mật mới."
      : "Cần xử lý: Agent báo mất bí mật, hãy cấp lại.";
  }
}

// Ba quyết định dưới chỉ để không mời bấm việc chắc chắn bị từ chối; server mới là nơi quyết định.

// Còn là Agent hiện hành thì huỷ đăng ký được, kể cả khi chứng chỉ đã bị thu hồi khẩn cấp (LLD 9.7 mục 3.1).
export const canUnenroll = (item: Pick<MachineInstallation, "lifecycle">): boolean => isCurrent(item);

// Cấp lại bí mật được khi Agent còn nối về được và đã từng có bí mật để thay.
export function canRotate(item: MachineInstallation, now: Date): boolean {
  const availability = item.uninstall?.code_availability;
  return canReconnect(item, now) && (availability === "available" || availability === "lost");
}

// Vì sao Agent hiện hành không cấp lại bí mật được dù đã có bí mật; null khi cấp lại được, hoặc các câu khác đã nói đủ.
export function rotateRefusal(item: MachineInstallation, now: Date): string | null {
  const availability = item.uninstall?.code_availability;
  if (!isCurrent(item) || canReconnect(item, now) || availability !== "available" && availability !== "lost") return null;
  return `Không cấp lại được bí mật: chứng chỉ của Agent đã ${item.certificate?.revoked_at ? "bị thu hồi" : "hết hạn"}, nên bí mật mới không tới được Máy.`;
}

const number = new Intl.NumberFormat("vi-VN");

// Những điều hộp Huỷ đăng ký nói trước (LLD 9.7 mục 10). availability vắng khi server chưa cho biết: khi đó không đoán.
export function unenrollWarnings(name: string, availability: Availability | undefined): string[] {
  const warnings = [
    `${name} sẽ thôi gửi dữ liệu và không nhận lệnh, policy nữa. Dữ liệu cũ vẫn tra được.`,
    "Việc này không gỡ phần mềm khỏi Máy. Nếu định gỡ, hãy lấy mã gỡ và gỡ trước: sau khi huỷ, Máy không báo về được là đã gỡ.",
  ];
  if (availability && availability !== "available") {
    warnings.push(`${name} hiện chưa gỡ được bằng mã, vì ${noCodeReasons[availability]}. Huỷ xong thì muốn gỡ phải đăng ký lại Máy bằng token.`);
  }
  return warnings;
}

// Cảnh báo khi Máy có yêu cầu cài lại đang chờ duyệt (LLD 9.7 Đ4). count từ 1 trở lên.
export function pendingRequestsText(count: number): string {
  if (count > 1) {
    return `Có ${number.format(count)} bản cài đang chờ duyệt trên Máy này. Huỷ xong chúng có thể tự vào thẳng mà không cần ai duyệt, `
      + "nếu token của chúng còn dùng được. Nếu không nhận ra bản cài nào, hãy từ chối yêu cầu đó trước.";
  }
  return "Có một bản cài đang chờ duyệt trên Máy này. Huỷ xong nó có thể tự vào thẳng mà không cần ai duyệt, "
    + "nếu token của nó còn dùng được. Nếu không nhận ra nó, hãy từ chối yêu cầu trước.";
}

// Lời báo sau khi huỷ. Yêu cầu cài lại có thể tới sau khi hộp đã mở, nên kết quả nói đã đóng bao nhiêu.
export function unenrolledNotice({ existing, unenrolled_at, unenrolled_by, closed_requests }: Unenrolled, name: string, now: Date): string {
  const done = existing ? `${name} đã được ${unenrolled_by} huỷ đăng ký từ trước, lúc ${shortMoment(unenrolled_at, now)}.` : `Đã huỷ đăng ký ${name}.`;
  return closed_requests > 0 ? `${done} Đã đóng ${number.format(closed_requests)} yêu cầu cài lại.` : done;
}

// Gỡ Agent xoá luôn khu cách ly (LLD 9.7 Đ9). null khi Máy không giữ tệp nào.
export function quarantineWarning(name: string, { quarantined_files, quarantine_incomplete }: InstallationUninstall): string | null {
  if (quarantined_files > 0) {
    return `${name} đang giữ ${quarantine_incomplete ? "ít nhất " : ""}${number.format(quarantined_files)} tệp cách ly. Gỡ Agent sẽ xoá chúng.`;
  }
  return quarantine_incomplete ? `${name} có thể đang giữ tệp cách ly mà server chưa biết. Gỡ Agent sẽ xoá chúng.` : null;
}

// Bí mật server đang giữ có thể cũ hơn bí mật trên Máy sau một lần khôi phục database (LLD 9.7 mục 11).
export function doubtText(name: string, since: string, now: Date): string {
  return `Database được khôi phục lúc ${shortMoment(since, now)} và ${name} chưa nối lại từ đó. `
    + "Nếu bí mật của Máy đã được cấp lại sau bản sao lưu thì mã này sẽ không đúng.";
}

// Những điều hộp Cấp lại bí mật nói trước.
export function rotateWarnings(name: string, { usable_codes, rotation }: InstallationUninstall, now: Date): string[] {
  return [
    usable_codes > 0 ? `${number.format(usable_codes)} mã còn hạn của ${name} bị huỷ. Tới khi Máy nhận bí mật mới, chúng vẫn có thể gỡ được Máy, và SOC sẽ có cảnh báo mức Cao.`
      : `${name} không có mã nào còn hạn để huỷ.`,
    rotation ? `${name} đang chờ nhận bí mật mới từ ${shortMoment(rotation.requested_at, now)}. Cấp lại lần nữa vẫn giữ bí mật đó, chỉ huỷ thêm các mã đã cấp từ lúc ấy.`
      : "Bí mật mới có hiệu lực khi Agent xác nhận đã lưu. Máy đang tắt thì chờ tới lần nối sau.",
  ];
}

export type LifecycleAction = "unenroll" | "issue" | "rotate";

// Mất mạng hoặc 5xx: server có thể đã làm xong. Ba câu nói bấm lại thì chuyện gì xảy ra, để người dùng dám bấm.
const unknownOutcome: Readonly<Record<LifecycleAction, string>> = {
  unenroll: "Chưa biết đã huỷ đăng ký hay chưa. Bấm Thử lại vẫn an toàn.",
  issue: "Chưa nhận được mã. Bấm Thử lại sẽ cấp một mã mới.",
  rotate: "Chưa biết bí mật đã được cấp lại hay chưa. Bấm Thử lại vẫn an toàn.",
};
const refusals: Readonly<Record<string, string>> = {
  AGENT_UNSUPPORTED: "Agent bản này chưa biết kiểm mã. Hãy nâng cấp Agent.",
  UNINSTALL_SECRET_NOT_STORED: "Agent chưa từng xác nhận đã lưu bí mật.",
  UNINSTALL_SECRET_LOST: "Agent đã báo mất bí mật, nên chưa lấy được mã gỡ.",
  NOT_FOUND: "Không tìm thấy bản cài này, hoặc Máy nằm ngoài phạm vi của bạn.",
  INVALID_REQUEST: "Lý do hoặc hạn không hợp lệ. Ghi lý do trong một dòng, tối đa 500 ký tự.",
};

// Lời nhắn khi một thao tác không xong.
export function lifecycleErrorMessage(error: unknown, action: LifecycleAction): string {
  if (!(error instanceof ApiError) || error.status >= 500) return unknownOutcome[action];
  if (error.code === "AGENT_ENDED") {
    const why = endedLabels[error.endedReason ?? ""] ?? "Bản cài này đã kết thúc";
    return `${why}, nên ${action === "unenroll" ? "không cần huỷ đăng ký nữa" : "bí mật mới không tới được Máy"}.`;
  }
  return refusals[error.code] ?? apiErrorMessage(error);
}

// Server đã trả lời là không được, nên gửi lại đúng yêu cầu này cũng vậy. Thân sai (400) thì người dùng sửa rồi gửi lại được.
export const isFinalRefusal = (error: unknown): boolean => error instanceof ApiError && error.status < 500 && error.status !== 400;
