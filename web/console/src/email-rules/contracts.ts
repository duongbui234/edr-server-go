import { z } from "zod";
import { sourceLabels } from "../alerts/contracts";

// Hợp đồng của các tuyến /api/v1/email-rules (06.19 mục 22) và của form tạo, sửa quy tắc. Các giới hạn khớp
// internal/contract/alertmanagementcontract; Alert Management vẫn kiểm lại và là nơi quyết định.
export const maxRuleName = 100; // Ký tự.
export const maxRecipients = 20; // Địa chỉ khác nhau.
export const maxAddressLength = 254;
export const defaultDigestMinutes = 5; // Q7: cảnh báo dưới mức Nghiêm trọng gom 5 phút.

// Một quy tắc như API Gateway trả.
export const emailRuleSchema = z.object({
  rule_id: z.uuid(),
  name: z.string(),
  min_severity: z.number().int(), // Mức OCSF thấp nhất được gửi, nhãn ở severityLabels.
  group_id: z.string(), // Rỗng: mọi nhóm.
  sources: z.array(z.string()), // Nguồn cảnh báo được gửi, nhãn ở sourceLabels.
  recipients: z.array(z.string()),
  digest_minutes: z.number().int(),
  enabled: z.boolean(),
  revision: z.number().int().positive(), // Gửi lại khi sửa hay xoá, để không đè bản người khác vừa lưu.
  updated_at: z.string(),
  group_name: z.string(), // Rỗng với mọi nhóm, hoặc khi chưa chép được tên.
  group_deleted: z.boolean(), // true: quy tắc không còn khớp cảnh báo mới.
});
export type EmailRule = z.infer<typeof emailRuleSchema>;

const count = z.number().int().nonnegative();

// Thân GET /api/v1/email-rules: các quy tắc và tình trạng phần cảnh báo đã khớp mà chưa tới bên gửi.
export const emailRuleListSchema = z.object({
  rules: z.array(emailRuleSchema),
  max_rules: count,
  pending_matches: count, // Cảnh báo đã khớp, chưa chuyển sang Integration Service.
  oldest_pending_at: z.string().nullable(),
  group_synced_at: z.string().nullable(),
  changes_pending: z.boolean(), // Thay đổi quy tắc chưa tới bên gửi email.
  undelivered_matches: count, // Đã khớp mà không chuyển đi gửi được.
  unevaluated_alerts: count, // Chưa xét được quy tắc vì lỗi.
  server_time: z.string().nullish(), // Giờ máy chủ lúc đọc; vắng hay null khi API Gateway hay Alert Management là bản cũ.
});
export type EmailRuleList = z.infer<typeof emailRuleListSchema>;

// Phần tình trạng máy chủ email trong GET /api/v1/integrations (06.22 mục 25). Chỉ đọc đúng trường cần cho banner,
// và không bắt buộc: khoá smtp là null khi Integration Service là bản cũ, và không có khi API Gateway là bản cũ;
// cả hai trường hợp trang không nói gì thay vì đoán.
export const smtpStateSchema = z.object({ smtp: z.object({ state: z.string() }).nullish() });

const sourceKeys = Object.keys(sourceLabels);

// recipientLines tách ô nhập thành từng dòng, giữ cả dòng trống: API báo địa chỉ sai theo vị trí trong danh sách
// đã gửi, nên vị trí phải trùng số dòng người dùng thấy.
export function recipientLines(text: string): string[] {
  return text.split("\n");
}

// Địa chỉ trần: phần trước @, rồi tên miền; không khoảng trắng, không dấu dành cho tên hiển thị, chỉ ASCII in được.
const addressPattern = /^[^\s@<>()[\]\\,;:"]+@[^\s@<>()[\]\\,;:"]+$/;

// Kiểm ô địa chỉ. Trả câu lỗi đầu tiên, nêu rõ dòng; undefined khi dùng được.
export function recipientsProblem(text: string): string | undefined {
  const seen = new Set<string>();
  for (const [index, raw] of recipientLines(text).entries()) {
    const address = raw.trim().toLowerCase();
    if (address === "") continue;
    if (address.length > maxAddressLength || !addressPattern.test(address) || !/^[!-~]+$/.test(address)) {
      return `Dòng ${index + 1} không phải địa chỉ email hợp lệ.`;
    }
    seen.add(address);
    if (seen.size > maxRecipients) return `Tối đa ${maxRecipients} địa chỉ; dòng ${index + 1} là địa chỉ thứ ${maxRecipients + 1}.`;
  }
  return seen.size === 0 ? "Nhập ít nhất một địa chỉ." : undefined;
}

export const emailRuleFormSchema = z.object({
  name: z.string()
    .refine((value) => value.trim().length > 0, "Nhập tên quy tắc.")
    .refine((value) => [...value.trim()].length <= maxRuleName, `Tên tối đa ${maxRuleName} ký tự.`),
  // Ô select và ô số trả chuỗi hay số tuỳ cách đăng ký, nên form giữ số và đổi ngay ở ô nhập.
  min_severity: z.number().int().min(2).max(5),
  group_id: z.string(),
  sources: z.array(z.string()).min(1, "Chọn ít nhất một nguồn."),
  recipients: z.string().superRefine((text, context) => {
    const problem = recipientsProblem(text);
    if (problem) context.addIssue({ code: "custom", message: problem });
  }),
  digest_minutes: z.number({ error: "Nhập số phút gom." })
    .int("Số phút gom phải là số nguyên.")
    .min(1, "Giá trị nhỏ nhất là 1.")
    .max(5, "Giá trị lớn nhất là 5."),
  enabled: z.boolean(),
});
export type EmailRuleForm = z.infer<typeof emailRuleFormSchema>;

// Giá trị ban đầu của form: quy tắc đang sửa, hoặc mặc định của quy tắc mới.
export function toRuleForm(rule?: EmailRule): EmailRuleForm {
  if (!rule) {
    return {
      name: "", min_severity: 5, group_id: "", sources: sourceKeys, recipients: "",
      digest_minutes: defaultDigestMinutes, enabled: true,
    };
  }
  return {
    name: rule.name, min_severity: rule.min_severity, group_id: rule.group_id, sources: rule.sources,
    recipients: rule.recipients.join("\n"), digest_minutes: rule.digest_minutes, enabled: rule.enabled,
  };
}

// Thân gửi lên khi tạo; khi sửa thì thêm revision. Địa chỉ đi nguyên từng dòng (kể cả dòng trống) để lỗi của API
// chỉ đúng dòng; Alert Management tự bỏ dòng trống, đổi chữ thường và bỏ trùng.
export function toRuleBody(form: EmailRuleForm) {
  return { ...form, name: form.name.trim(), recipients: recipientLines(form.recipients) };
}

// Đổi một lỗi trường của API (tên ô và mã) thành ô của form và câu cho người dùng. Ô lạ trả undefined để bên gọi
// hiện lỗi chung.
export function ruleFieldError(field: string, code: string): { name: keyof EmailRuleForm; message: string } | undefined {
  const line = /^recipients\.(\d+)$/.exec(field);
  if (line) return { name: "recipients", message: `Dòng ${Number(line[1]) + 1} không phải địa chỉ email hợp lệ.` };
  switch (field) {
    case "name":
      return { name: "name", message: code === "REQUIRED" ? "Nhập tên quy tắc."
        : code === "TOO_LARGE" ? `Tên tối đa ${maxRuleName} ký tự.` : "Tên có ký tự không dùng được, ví dụ xuống dòng." };
    case "recipients":
      return { name: "recipients", message: code === "TOO_LARGE" ? `Tối đa ${maxRecipients} địa chỉ.` : "Nhập ít nhất một địa chỉ." };
    case "sources":
      return { name: "sources", message: "Chọn ít nhất một nguồn." };
    case "min_severity":
      return { name: "min_severity", message: "Chọn một mức độ." };
    case "digest_minutes":
      return { name: "digest_minutes", message: "Số phút gom từ 1 đến 5." };
    case "group_id":
      return { name: "group_id", message: "Chưa chọn được nhóm này." };
    default:
      return undefined;
  }
}

// Một lời cảnh báo đầu trang. key ổn định để React không dựng lại dòng đã đọc.
export type RuleBanner = { key: string; text: string };

const minute = 60_000;

// Các lời cảnh báo của trang, theo 06.19 mục 23.
//
// - list:          phản hồi GET /email-rules.
// - smtpState:     state của máy chủ email; undefined khi chưa biết.
// - pendingSince:  giờ trang lần đầu thấy changes_pending, undefined khi không chờ.
// - now:           giờ hiện tại của trình duyệt, tính bằng mili giây. Chỉ dùng cho pendingSince, và thay cho giờ máy
//                  chủ khi phản hồi không có server_time: đồng hồ trình duyệt lệch thì tuổi của mốc máy chủ sẽ sai.
// - formatTime:    đổi mốc giờ của server thành chữ.
export function ruleBanners(list: EmailRuleList, smtpState: string | undefined, pendingSince: number | undefined,
  now: number, formatTime: (value: string) => string): RuleBanner[] {
  const banners: RuleBanner[] = [];
  const serverNow = list.server_time ? Date.parse(list.server_time) : now; // Cùng đồng hồ với các mốc của máy chủ.
  if (smtpState === "not_configured" || smtpState === "disabled") {
    banners.push({ key: "smtp", text: smtpState === "disabled"
      ? "Máy chủ email đang tắt. Email đang chờ và bị bỏ sau 24 giờ."
      : "Chưa khai máy chủ email. Email đang chờ và bị bỏ sau 24 giờ." });
  }
  // Quy tắc theo nhóm xét trên bản chép cây nhóm, chép lại mỗi 10 giây. Bản chép cũ hơn một phút thì việc dời hay
  // tạo nhóm gần đây chưa được tính.
  if (list.rules.some((rule) => rule.enabled && rule.group_id !== "")) {
    if (!list.group_synced_at) {
      banners.push({ key: "groups", text: "Chưa chép được cây nhóm, nên quy tắc theo nhóm chưa khớp được." });
    } else if (serverNow - Date.parse(list.group_synced_at) > minute) {
      banners.push({ key: "groups", text: `Cây nhóm cập nhật lúc ${formatTime(list.group_synced_at)}. `
        + "Thay đổi nhóm sau giờ đó chưa được tính cho quy tắc theo nhóm." });
    }
  }
  if (list.pending_matches > 0 && list.oldest_pending_at && serverNow - Date.parse(list.oldest_pending_at) > minute) {
    banners.push({ key: "pending",
      text: `${list.pending_matches} cảnh báo đã khớp đang chờ chuyển đi gửi, cũ nhất lúc ${formatTime(list.oldest_pending_at)}.` });
  }
  // Thay đổi mới nhất đã lưu hơn một phút mà bên gửi vẫn chưa nhận. Biết bằng một trong hai cách: giờ lưu so với
  // giờ máy chủ, hay trang tự thấy nó chờ đủ một phút (đồng hồ trình duyệt so với chính nó).
  const saved = list.rules.reduce((latest, rule) => Math.max(latest, Date.parse(rule.updated_at) || 0), 0);
  if (list.changes_pending
    && ((pendingSince !== undefined && now - pendingSince >= minute) || (saved > 0 && serverNow - saved > minute))) {
    banners.push({ key: "changes",
      text: "Thay đổi chưa tới bên gửi email; người vừa gỡ vẫn có thể nhận thư đang chờ." });
  }
  if (list.undelivered_matches > 0) {
    banners.push({ key: "undelivered", text: `${list.undelivered_matches} cảnh báo đã khớp không chuyển đi gửi được.` });
  }
  if (list.unevaluated_alerts > 0) {
    banners.push({ key: "unevaluated", text: `${list.unevaluated_alerts} cảnh báo chưa xét được quy tắc.` });
  }
  return banners;
}
