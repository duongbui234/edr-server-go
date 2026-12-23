import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { entityLabels } from "../alerts/contracts";

// Khuôn phản hồi của GET /api/v1/rules và /api/v1/rules/{rule_id} (06.16 mục 10).
const utc = z.iso.datetime();
const count = z.number().int().nonnegative();
// ID luật là UUID. Kiểm cả ID lấy từ URL trước khi gọi tuyến chi tiết.
export const ruleIDSchema = z.uuid();

const healthSchema = z.object({
  last_ok_at: utc.nullable(), // Lần chạy xong gần nhất; null khi chưa chạy lần nào.
  scanned_to: utc.nullable(), // Đã xét hết sự kiện ghi kho trước giờ này.
  failures: count, // Số lần lỗi liên tiếp.
  last_error: z.string(), // Lỗi gần nhất, rỗng khi chạy được.
  open_gaps: count, // Số đoạn thời gian chưa quét xong (khoảng trống phát hiện).
  behind: z.boolean(), // true: chậm lịch. Server tự so với đồng hồ kho, console không tính lại.
});

// Nội dung của một phiên bản luật, dùng chung cho luật đang chạy và lịch sử.
const contentShape = {
  name: z.string(), // Tên luật, cũng là tiêu đề cảnh báo.
  description: z.string(), // Giải thích cho người xử lý, có thể rỗng.
  query: z.string(), // Truy vấn pipe; rỗng với luật không quét kho.
  every_seconds: count, // Chu kỳ chạy; 1 là tức thời.
  window_seconds: count, // Cửa sổ đếm của luật đếm; 0 với luật lọc.
  alert_per_event: z.boolean(), // true: mỗi sự kiện một cảnh báo.
  entity_fields: z.array(z.string()), // Trường tạo nên thực thể; rỗng là Máy gửi sự kiện.
  group_seconds: count, // Độ dài cửa sổ gộp.
  cooldown_seconds: count, // Giãn cách tối thiểu giữa hai lần cập nhật một cảnh báo.
  severity_id: count, // Mức độ theo OCSF; 0 là lấy từ sự kiện.
  risk_score: count, // Điểm rủi ro 0 tới 100.
  attack: z.array(z.string()), // Mã MITRE ATT&CK.
};

export const ruleSchema = z.object({
  rule_id: ruleIDSchema, // Ổn định qua mọi phiên bản; cảnh báo dẫn về ID này.
  source: z.enum(["system", "vendor", "soc"]), // Ai sở hữu luật, nhãn ở sourceLabels.
  mode: z.enum(["draft", "trial", "alert", "paused"]), // Chế độ luật, nhãn ở modeLabels.
  // Chỉ có khi mode là paused: chế độ mà “Chạy lại” đưa luật về.
  resume_mode: z.enum(["trial", "alert"]).optional(),
  version: count, // Phiên bản đang chạy.
  change_seq: count, // Số lần đổi; trang sửa luật (ticket 09) gửi lại để phát hiện sửa chồng.
  matches_today: count, // Số lần khớp trong ngày phát hiện, theo chế độ hiện tại.
  health: healthSchema.nullable(), // null: luật không quét kho (Nháp, hoặc không có truy vấn).
  ...contentShape,
});

// Danh sách không phân trang: số luật nhỏ.
export const ruleListSchema = z.object({ items: z.array(ruleSchema) });
export const ruleDetailSchema = ruleSchema.extend({
  versions: z.array(z.object({
    version: count, // Tăng từ 1.
    created_by: z.string(), // user_id người tạo, hoặc "system".
    created_at: utc, // Giờ tạo.
    ...contentShape,
  })), // Mới nhất trước.
});

export type Rule = z.infer<typeof ruleSchema>;
export type RuleHealth = z.infer<typeof healthSchema>;
export type RuleDetail = z.infer<typeof ruleDetailSchema>;
export type RuleContent = Pick<Rule, keyof typeof contentShape>;

export const modeLabels: Readonly<Record<Rule["mode"], string>> = {
  draft: "Nháp", trial: "Chạy thử", alert: "Bật cảnh báo", paused: "Tạm dừng",
};
export const sourceLabels: Readonly<Record<Rule["source"], string>> = { system: "Hệ thống", vendor: "Nhà cung cấp", soc: "SOC" };

// Tình trạng chạy gọn lại một giá trị: "error" đang lỗi, "behind" chậm lịch, "ok" chạy bình thường,
// "gaps" chạy được nhưng còn đoạn chưa quét, "idle" không quét (Nháp, Tạm dừng, luật không có truy vấn).
// Đang lỗi được xét trước chậm lịch, vì luật lỗi thì đương nhiên cũng chậm và phải sửa lỗi trước.
export type RuleState = "error" | "behind" | "gaps" | "ok" | "idle";

export function ruleState({ mode, health }: Pick<Rule, "mode" | "health">): RuleState {
  if (mode === "paused" || !health) return "idle"; // Luật đang dừng không chạy nên không "đang lỗi".
  if (health.failures > 0 || health.last_error) return "error";
  if (health.behind) return "behind";
  return health.open_gaps > 0 ? "gaps" : "ok";
}

// Đang lỗi đứng đầu, rồi chậm lịch, rồi phần còn lại giữ thứ tự của server (theo tên). Trả mảng mới.
export function problemsFirst(rules: Rule[]): Rule[] {
  const rank = (rule: Rule) => ({ error: 0, behind: 1, gaps: 2, ok: 2, idle: 2 })[ruleState(rule)];
  return [...rules].sort((a, b) => rank(a) - rank(b));
}

// Khoảng thời gian bằng đơn vị lớn nhất chia hết.
export function duration(seconds: number): string {
  if (seconds && seconds % 86_400 === 0) return `${seconds / 86_400} ngày`;
  if (seconds && seconds % 3_600 === 0) return `${seconds / 3_600} giờ`;
  if (seconds && seconds % 60 === 0) return `${seconds / 60} phút`;
  return `${seconds} giây`;
}

// Cách luật gộp kết quả khớp thành cảnh báo: theo thực thể nào, hay mỗi sự kiện một cảnh báo.
export function groupedBy({ alert_per_event, entity_fields }: RuleContent): string {
  if (alert_per_event) return "Mỗi sự kiện một cảnh báo";
  const fields = entity_fields.length ? entity_fields : ["edr.agent_id"]; // Rỗng là Máy gửi sự kiện.
  return `Theo ${fields.map((name) => entityLabels[name] ?? name).join(", ")}`;
}

// Lịch chạy và, với luật đếm, cửa sổ đếm.
export function schedule({ query, every_seconds, window_seconds }: RuleContent): string {
  if (!query) return "Không quét kho";
  const every = every_seconds === 1 ? "Tức thời" : `Mỗi ${duration(every_seconds)}`;
  return window_seconds ? `${every} · đếm trong ${duration(window_seconds)}` : every;
}

// Lời cho các mã từ chối khi đổi chế độ (06.16 mục 10). Lưu phiên bản mới làm luật đang chạy vượt trần cũng trả
// các mã RULE_LIMIT_*, nên trang soạn luật dùng chung. Server không gửi câu chữ cho console, chỉ gửi mã.
const refusals: Readonly<Record<string, string>> = {
  RULE_CHANGED: "Luật vừa được đổi ở nơi khác. Xem lại bản mới rồi bấm lại.",
  RULE_MODE_NOT_ALLOWED: "Không đổi được luật sang chế độ này.",
  RULE_NOT_RUNNABLE: "Truy vấn của luật không chạy được. Hãy sửa luật trước khi bật.",
  RULE_LIMIT_FILTER: "Đã đủ 200 luật lọc đang chạy. Tạm dừng một luật lọc khác trước.",
  RULE_LIMIT_COUNTING: "Đã đủ 50 luật đếm đang chạy. Tạm dừng một luật đếm khác trước.",
  RULE_LIMIT_FREQUENT_COUNTING:
    "Đã đủ 10 luật đếm chạy dưới 60 giây một lần. Đặt chu kỳ từ 60 giây, hoặc tạm dừng một luật đếm chạy dày khác.",
};

// Lời báo lỗi của trang Luật. 404 riêng vì luật đã xoá vẫn còn được cảnh báo cũ dẫn tới.
export function ruleErrorMessage(error: unknown): string {
  if (error instanceof ApiError && error.status === 404) return "Không tìm thấy luật. Luật có thể đã bị xoá.";
  if (error instanceof ApiError && Object.hasOwn(refusals, error.code)) return refusals[error.code];
  return apiErrorMessage(error);
}
