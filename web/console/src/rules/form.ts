// Biểu mẫu soạn luật: giá trị người dùng gõ, phép kiểm và cách đổi ra thân yêu cầu (06.16 mục 10). Mọi
// trần ở đây chép của server để báo lỗi ngay cạnh ô nhập; nơi chặn thật vẫn là Detection engine.

import { z } from "zod";
import type { RuleContent } from "./contracts";

export const units = ["s", "m", "h", "d"] as const;
export type Unit = (typeof units)[number];
export const unitLabels: Readonly<Record<Unit, string>> = { s: "giây", m: "phút", h: "giờ", d: "ngày" };
const unitSeconds: Readonly<Record<Unit, number>> = { s: 1, m: 60, h: 3_600, d: 86_400 };

const maxDay = 86_400; // Trần của chu kỳ, cửa sổ đếm và thời gian chờ.
const attackID = /^T[0-9]{4}(\.[0-9]{3})?$/; // Mã kỹ thuật MITRE ATT&CK.

const formShape = z.object({
  name: z.string(),
  description: z.string(),
  query: z.string(),
  every: z.string(), every_unit: z.enum(units),
  window: z.string(), window_unit: z.enum(units), // Để trống: luật lọc.
  group: z.string(), group_unit: z.enum(units),
  cooldown: z.string(), cooldown_unit: z.enum(units),
  severity_id: z.string(), // "0": lấy từ sự kiện.
  risk_score: z.string(),
  attack: z.string(), // Các mã, cách nhau bằng dấu phẩy.
  entity_fields: z.string(), // Các trường, cách nhau bằng dấu phẩy.
  alert_per_event: z.boolean(),
});
export type RuleFormValues = z.infer<typeof formShape>;

// Khoảng thời gian ra ô nhập: số và đơn vị lớn nhất chia hết, để mở rồi lưu không đổi giá trị.
function split(seconds: number): [string, Unit] {
  const unit = [...units].reverse().find((candidate) => seconds > 0 && seconds % unitSeconds[candidate] === 0) ?? "s";
  return [String(seconds / unitSeconds[unit]), unit];
}

// Giá trị ban đầu của biểu mẫu. content vắng là luật mới: mỗi phút, gộp một ngày, cách nhau 5 phút, mức
// Trung bình, điểm 50.
export function ruleFormValues(content?: RuleContent): RuleFormValues {
  const [every, every_unit] = split(content?.every_seconds ?? 60);
  const [window, window_unit] = content?.window_seconds ? split(content.window_seconds) : ["", "m" as const];
  const [group, group_unit] = split(content?.group_seconds ?? maxDay);
  const [cooldown, cooldown_unit] = split(content?.cooldown_seconds ?? 300);
  return {
    name: content?.name ?? "", description: content?.description ?? "", query: content?.query ?? "",
    every, every_unit, window, window_unit, group, group_unit, cooldown, cooldown_unit,
    severity_id: String(content?.severity_id ?? 3), risk_score: String(content?.risk_score ?? 50),
    attack: content?.attack.join(", ") ?? "", entity_fields: content?.entity_fields.join(", ") ?? "",
    alert_per_event: content?.alert_per_event ?? false,
  };
}

// Các phần tử của ô nhập danh sách.
function list(text: string): string[] {
  return text.split(",").map((item) => item.trim()).filter(Boolean);
}

// Đếm ký tự như server (code point), không theo đơn vị UTF-16.
const characters = (text: string) => [...text].length;

// Đổi giá trị đã gõ thành nội dung gửi server, hoặc báo lỗi ở từng ô.
export const ruleFormSchema = formShape.transform((values, ctx): RuleContent => {
  const fail = (field: keyof RuleFormValues, message: string) => ctx.addIssue({ code: "custom", path: [field], message });
  // Số nguyên không âm trong ô nhập; NaN khi bỏ trống hay gõ thứ khác.
  const whole = (text: string) => /^\s*\d+\s*$/.test(text) ? Number(text) : Number.NaN;
  const seconds = (text: string, unit: Unit) => whole(text) * unitSeconds[unit];

  const name = values.name.trim();
  if (!name) fail("name", "Nhập tên luật.");
  else if (characters(name) > 200) fail("name", "Tên dài tối đa 200 ký tự.");
  const description = values.description.trim();
  if (characters(description) > 2_000) fail("description", "Mô tả dài tối đa 2.000 ký tự.");
  if (!values.query.trim()) fail("query", "Nhập truy vấn.");

  const every_seconds = seconds(values.every, values.every_unit);
  const window_seconds = values.window.trim() ? seconds(values.window, values.window_unit) : 0;
  const counting = window_seconds > 0; // Luật đếm: server đòi truy vấn có stats count by.
  if (!(every_seconds === 1 || (every_seconds >= 5 && every_seconds <= maxDay))) fail("every", messages.every);
  else if (counting && every_seconds === 1) fail("every", countingTooFrequent);
  if (!(window_seconds >= 0 && window_seconds <= maxDay)) fail("window", messages.window);
  const group_seconds = seconds(values.group, values.group_unit);
  if (!(group_seconds >= 3_600 && group_seconds <= 604_800)) fail("group", messages.group);
  const cooldown_seconds = seconds(values.cooldown, values.cooldown_unit);
  if (!(cooldown_seconds >= 0 && cooldown_seconds <= maxDay)) fail("cooldown", messages.cooldown);
  const severity_id = Number(values.severity_id);
  if (counting && severity_id === 0) fail("severity_id", countingNeedsSeverity);
  const risk_score = whole(values.risk_score);
  if (!(risk_score <= 100)) fail("risk_score", messages.risk_score);

  const attack = list(values.attack);
  if (attack.length > 20 || attack.some((code) => !attackID.test(code)) || new Set(attack).size !== attack.length) {
    fail("attack", messages.attack);
  }
  // Luật đếm gộp theo trường sau by (server tự điền); mỗi sự kiện một cảnh báo thì không gộp theo gì.
  const alert_per_event = !counting && values.alert_per_event;
  const entity_fields = counting || alert_per_event ? [] : list(values.entity_fields);
  if (entity_fields.length > 8 || new Set(entity_fields).size !== entity_fields.length) fail("entity_fields", messages.entity_fields);

  return {
    name, description, query: values.query, // Truy vấn gửi nguyên văn: vị trí chỗ sai tính trên đúng chuỗi này.
    every_seconds, window_seconds, alert_per_event, entity_fields, group_seconds, cooldown_seconds, severity_id, risk_score, attack,
  };
});

// Lời nhắc khi một ô sai khoảng hay sai dạng.
const messages = {
  name: "Tên không dùng được: một dòng, tối đa 200 ký tự.",
  description: "Mô tả không dùng được: tối đa 2.000 ký tự, không có ký tự điều khiển.",
  every: "Chu kỳ là 1 giây (tức thời) hoặc từ 5 giây tới 24 giờ.",
  window: "Cửa sổ đếm tối đa 24 giờ.",
  group: "Cửa sổ gộp phải từ 1 giờ tới 7 ngày.",
  cooldown: "Giãn cách cập nhật (thời gian chờ) phải từ 0 tới 24 giờ.",
  severity_id: "Chọn một mức độ trong danh sách.",
  risk_score: "Điểm rủi ro từ 0 tới 100.",
  attack: "Mã ATT&CK dạng T1105 hoặc T1059.001, tối đa 20 mã, không lặp.",
  entity_fields: "Tối đa 8 trường, không lặp.",
  query: "Truy vấn không dùng được.",
  alert_per_event: "Chỉ luật lọc được chọn mỗi sự kiện một cảnh báo.",
} as const;
const countingTooFrequent = "Luật đếm chạy theo lịch từ 5 giây trở lên.";
const countingNeedsSeverity = "Luật đếm cần chọn mức độ.";

// Tên trường của server sang ô nhập, khi hai tên khác nhau.
const inputs: Readonly<Record<string, keyof RuleFormValues>> = {
  every_seconds: "every", window_seconds: "window", group_seconds: "group", cooldown_seconds: "cooldown",
};

// Lời nhắc riêng cho các mã mà trang biết rõ nguyên nhân, khoá là "trường:mã" của server.
const causes: Readonly<Record<string, string>> = {
  "name:REQUIRED": "Nhập tên luật.",
  "window_seconds:REQUIRED": "Truy vấn có stats count by là luật đếm: nhập cửa sổ đếm.",
  "window_seconds:NOT_ALLOWED": "Cửa sổ đếm chỉ dùng cho truy vấn có stats count by. Để trống nếu đây là luật lọc.",
  "every_seconds:TOO_FREQUENT": countingTooFrequent,
  "severity_id:REQUIRED": countingNeedsSeverity,
  "entity_fields:NOT_ALLOWED": "Mỗi sự kiện một cảnh báo thì không gộp theo trường nào.",
  "entity_fields:UNKNOWN_FIELD": "Có tên trường không dùng được trong truy vấn.",
  "entity_fields:MUST_BE_COUNT_FIELD": "Luật đếm chỉ gộp theo trường đứng sau by.",
};

// Đổi lỗi từng trường server trả (tên trường sang mã) thành lỗi của ô nhập.
export function serverFieldErrors(fields: Readonly<Record<string, string>>): { field: keyof RuleFormValues; message: string }[] {
  return Object.entries(fields).map(([name, code]) => {
    const field = inputs[name] ?? (name as keyof RuleFormValues);
    const known = code === "OUT_OF_RANGE" || code === "INVALID" || code === "TOO_LONG" || code === "TOO_MANY" || code === "DUPLICATE";
    const message = causes[`${name}:${code}`] ?? (known && field in messages ? messages[field as keyof typeof messages] : `Giá trị không dùng được (${code}).`);
    return { field, message };
  });
}
