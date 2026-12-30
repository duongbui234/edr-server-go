import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { entityLabels } from "../alerts/contracts";
import { eventIDSchema } from "../events/contracts";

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
  // Tổng thời gian các đoạn chưa xong còn chưa quét, tính bằng giây. Đoạn người dùng yêu cầu quét lại không tính.
  unscanned_seconds: count,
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

// Luật thuộc gói nào (06.16 mục 24.2). Chỉ luật đến từ một gói luật mới có trường này.
const packageLinkSchema = z.object({
  name: z.string(), // Tên gói, giữ nguyên qua mọi phiên bản.
  rule_key: z.string(), // Mã của luật bên trong gói.
  version: z.string(), // Phiên bản gói đã cho nội dung luật đang dùng.
  present: z.boolean(), // false: luật không còn trong gói, vì bản mới bỏ nó hoặc gói đã bị gỡ.
  key_removed: z.boolean(), // Gói đang dùng được ký bằng khoá đã bị gỡ khỏi server.
  paused_by_package: z.boolean(), // Hệ thống đang Tạm dừng luật vì gói: hết chỗ khi present, rời gói khi không.
});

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
  package: packageLinkSchema.optional(), // Vắng với luật không đến từ gói.
  ...contentShape,
});

// Một trang của GET /api/v1/rules: luật đang lỗi, luật chậm lịch, rồi theo tên. Ba số đếm là của cả bộ lọc, không
// riêng trang này.
export const ruleListSchema = z.object({
  items: z.array(ruleSchema),
  next_page_token: z.string(), // Gửi lại ở page_token để đọc trang sau; rỗng ở trang cuối.
  total: count, // Số luật của bộ lọc.
  failing: count, // Số luật đang lỗi trong đó.
  behind: count, // Số luật chậm lịch trong đó.
  package_names: z.array(z.string()), // Mọi tên gói đang có luật, cho ô chọn gói.
  dropped_drafts: count, // Số luật Nháp không còn trong gói đang bị ẩn khỏi bộ lọc này.
});
export const ruleDetailSchema = ruleSchema.extend({
  versions: z.array(z.object({
    version: count, // Tăng từ 1.
    created_by: z.string(), // user_id người tạo, hoặc "system".
    created_at: utc, // Giờ tạo.
    package_version: z.string().optional(), // Phiên bản gói đã tạo bản này; vắng với bản không đến từ gói.
    ...contentShape,
  })), // Mới nhất trước.
});

// Một việc quét có điểm cuối của luật: lượt thử trên dữ liệu cũ (preview), hoặc khoảng trống phát hiện (gap).
const scanSchema = z.object({
  scan_id: z.uuid(), // Dùng để xem kết quả mẫu và huỷ.
  rule_id: ruleIDSchema, // Luật sở hữu.
  kind: z.enum(["preview", "gap"]),
  reason: z.string(), // Lý do của khoảng trống; rỗng với preview.
  state: z.enum(["active", "waiting", "done", "skipped", "lost"]),
  rule_version: count, // Phiên bản được thử; 0 với khoảng trống.
  range_from: utc.nullable(), // Đầu khoảng đã chọn của lượt thử; null với khoảng trống.
  from: utc, // Đầu phần chưa xét, theo giờ ghi kho.
  to: utc, // Cuối khoảng.
  matches: count, // Số lần khớp đã ghi.
  alerts: count, // Số cảnh báo dự kiến trong phần đã xét.
  partial: z.boolean(), // true: kết quả chưa đủ.
  last_error: z.string(), // Mã lỗi; lượt bị bỏ (skipped) mà rỗng là người dùng huỷ.
  // Ba cờ sau mặc định false, nên bản server chưa gửi vẫn đọc được.
  alert_only: z.boolean().default(false), // Khoảng trống chỉ được quét khi luật đang bật cảnh báo.
  scoped: z.boolean().default(false), // matches và alerts chỉ tính các nhóm Máy người xem được thấy.
  counts_hidden: z.boolean().default(false), // Không tính được số theo nhóm: không hiện số.
});
// truncated: còn việc quét không nằm trong items vì quá 200. Server bỏ trường này khi danh sách đủ.
export const scanListSchema = z.object({ items: z.array(scanSchema), truncated: z.boolean().default(false) });

// Vài kết quả mẫu của một lượt thử. Nội dung sự kiện mở ở trang Sự kiện.
export const matchListSchema = z.object({
  items: z.array(z.object({
    rule_id: ruleIDSchema,
    rule_version: count, // Phiên bản lúc khớp.
    event_id: eventIDSchema, // Khoá của trang chi tiết sự kiện.
    agent_id: z.uuid(), // Bản cài gửi sự kiện.
    entity: z.string(), // Thực thể mà cảnh báo dự kiến gộp theo.
    event_time: utc, // Giờ phát sinh trên Máy.
    matched_at: utc, // Giờ luật khớp.
  })),
});

// Lý do bỏ qua một khoảng trống. Server đếm tối đa 500 ký tự và từ chối chuỗi trống.
export const skipSchema = z.object({
  note: z.string().trim().min(1, "Phải ghi lý do.").max(500, "Lý do dài quá 500 ký tự."),
});

// Hai đầu của đoạn quét lại, là chuỗi của ô datetime-local (giờ của máy người dùng, chưa có múi giờ).
export const rescanSchema = z.object({
  from: z.string().min(1, "Chọn giờ đầu."),
  to: z.string().min(1, "Chọn giờ cuối."),
}).refine(({ from, to }) => Date.parse(from) < Date.parse(to), { path: ["to"], message: "Giờ cuối phải sau giờ đầu." });

export type Skip = z.infer<typeof skipSchema>;
export type Rescan = z.infer<typeof rescanSchema>;
export type Scan = z.infer<typeof scanSchema>;
export type Rule = z.infer<typeof ruleSchema>;
export type RuleList = z.infer<typeof ruleListSchema>;
export type RuleHealth = z.infer<typeof healthSchema>;
export type RuleDetail = z.infer<typeof ruleDetailSchema>;
export type RuleContent = Pick<Rule, keyof typeof contentShape>;

export const modeLabels: Readonly<Record<Rule["mode"], string>> = {
  draft: "Nháp", trial: "Chạy thử", alert: "Bật cảnh báo", paused: "Tạm dừng",
};
export const sourceLabels: Readonly<Record<Rule["source"], string>> = { system: "Hệ thống", vendor: "Nhà cung cấp", soc: "SOC" };
// Vì sao có một khoảng trống phát hiện (06.16 mục 7).
export const gapReasonLabels: Readonly<Record<string, string>> = {
  failed: "Luật lỗi", overflow: "Quá nhiều kết quả", released: "Vừa gỡ chặn", paused: "Tạm dừng",
  manual: "Yêu cầu quét lại", expired: "Quá hạn lưu", ioc: "IoC mới",
};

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

// Các nhãn mà một luật của gói cần để người xem biết vì sao nó không chạy như gói định, hoặc không còn nên tin
// (06.16 mục 25). Rỗng với luật không đến từ gói.
export function packageWarnings({ package: link }: Pick<Rule, "package">): string[] {
  if (!link) return [];
  return [
    !link.present && "Không còn trong gói",
    // Luật rời gói cũng bị hệ thống Tạm dừng, nhưng nhãn trên đã nói đủ; câu này chỉ đúng khi luật còn trong gói.
    link.present && link.paused_by_package && "Gói tạm dừng vì hết chỗ",
    link.key_removed && "Khoá ký đã gỡ",
  ].filter((label): label is string => label !== false);
}

// Nhân bản một luật đang chạy thì luật gốc vẫn chạy, nên hai luật cùng bắt một việc.
export const cloningRunningText = "Luật gốc vẫn chạy. Tạm dừng nó nếu không muốn hai cảnh báo cho cùng một việc.";

// Khoảng thời gian bằng đơn vị lớn nhất chia hết.
export function duration(seconds: number): string {
  if (seconds && seconds % 86_400 === 0) return `${seconds / 86_400} ngày`;
  if (seconds && seconds % 3_600 === 0) return `${seconds / 3_600} giờ`;
  if (seconds && seconds % 60 === 0) return `${seconds / 60} phút`;
  return `${seconds} giây`;
}

// Một khoảng thời gian bất kỳ, làm tròn tới phút (từ một ngày thì tới giờ) và đọc bằng hai đơn vị lớn nhất:
// 10.803 giây là "3 giờ".
export function roughly(seconds: number): string {
  if (seconds < 60) return `${Math.round(seconds)} giây`;
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `${minutes} phút`;
  if (minutes < 1_440) return [`${Math.floor(minutes / 60)} giờ`, minutes % 60 ? `${minutes % 60} phút` : ""].join(" ").trim();
  const hours = Math.round(minutes / 60);
  return [`${Math.floor(hours / 24)} ngày`, hours % 24 ? `${hours % 24} giờ` : ""].join(" ").trim();
}

// Cách luật gộp kết quả khớp thành cảnh báo: theo thực thể nào, hay mỗi sự kiện một cảnh báo.
// Luật "Đối chiếu IoC" không có câu truy vấn mà vẫn quét kho: nó so sự kiện với danh sách IoC. Nhận ra bằng
// trường thực thể edr.ioc, trường mà không truy vấn nào dùng được, nên đúng cho cả phiên bản trong lịch sử.
export function usesIocList({ entity_fields }: Pick<RuleContent, "entity_fields">): boolean {
  return entity_fields.includes("edr.ioc");
}

// Luật có đọc kho sự kiện hay không: có khoảng trống, đổi được chế độ.
export function scansStore(content: Pick<RuleContent, "query" | "entity_fields">): boolean {
  return content.query !== "" || usesIocList(content);
}

export function groupedBy({ query, alert_per_event, entity_fields }: RuleContent): string {
  // Luật không quét kho (luật "Tình trạng phát hiện") không có sự kiện nào để gộp theo trường: mỗi cảnh
  // báo của nó gộp theo đối tượng gặp lỗi (06.16 mục 3.4).
  if (!scansStore({ query, entity_fields })) return "Theo đối tượng gặp lỗi";
  if (alert_per_event) return "Mỗi sự kiện một cảnh báo";
  const fields = entity_fields.length ? entity_fields : ["edr.agent_id"]; // Rỗng là Máy gửi sự kiện.
  return `Theo ${fields.map((name) => entityLabels[name] ?? name).join(", ")}`;
}

// Lịch chạy và, với luật đếm, cửa sổ đếm.
export function schedule({ query, entity_fields, every_seconds, window_seconds }: RuleContent): string {
  if (!scansStore({ query, entity_fields })) return "Không quét kho";
  const every = every_seconds === 1 ? "Tức thời" : `Mỗi ${duration(every_seconds)}`;
  return window_seconds ? `${every} · đếm trong ${duration(window_seconds)}` : every;
}

// Lời cho các mã từ chối khi đổi chế độ (06.16 mục 10). Lưu phiên bản mới làm luật đang chạy vượt trần cũng trả
// các mã RULE_LIMIT_*, nên trang soạn luật dùng chung. API Gateway có gửi kèm một câu tiếng Việt, nhưng
// console không đọc câu đó mà tra mã ở bảng này, để lời khớp với nút và hộp thoại của trang. Đổi trần ở server
// (detectionenginecontract) thì sửa cả ba câu RULE_LIMIT_* dưới đây.
const refusals: Readonly<Record<string, string>> = {
  RULE_CHANGED: "Luật vừa được đổi ở nơi khác. Xem lại bản mới rồi bấm lại.",
  RULE_MODE_NOT_ALLOWED: "Không đổi được luật sang chế độ này.",
  RULE_NOT_RUNNABLE: "Truy vấn của luật không chạy được. Hãy sửa luật trước khi bật.",
  RULE_LIMIT_FILTER: "Đã đủ 200 luật lọc đang chạy. Tạm dừng một luật lọc khác trước.",
  RULE_LIMIT_COUNTING: "Đã đủ 50 luật đếm đang chạy. Tạm dừng một luật đếm khác trước.",
  RULE_LIMIT_FREQUENT_COUNTING:
    "Đã đủ 10 luật đếm chạy dưới 60 giây một lần. Đặt chu kỳ từ 60 giây, hoặc tạm dừng một luật đếm chạy dày khác.",
  PREVIEW_RUNNING: "Luật này đang có một lượt thử chưa xong. Chờ nó xong hoặc huỷ trước.",
  PREVIEW_NOT_RUNNING: "Lượt thử đã xong hoặc đã huỷ.",
  SCAN_NOT_FOUND: "Không tìm thấy lượt thử. Hãy tải lại trang.",
  GAP_NOT_FOUND: "Không tìm thấy đoạn này. Hãy tải lại trang.",
  GAP_NOT_WAITING: "Đoạn này không còn chờ quyết. Đóng hộp để xem trạng thái mới.",
  GAP_CHANGED: "Đoạn này vừa đổi so với lúc bạn xem. Xem lại đoạn mới rồi bấm lại.",
  GAP_NOTE_REQUIRED: "Phải ghi lý do khi bỏ qua.",
  RESCAN_RANGE_INVALID:
    "Đoạn không quét lại được. Giờ cuối phải trước giờ luật đã quét tới, và giờ đầu còn trong thời hạn lưu.",
  RULE_NOT_RUNNING: "Luật đang không chạy nên không quét lại được. Bật hoặc chạy thử luật trước.",
};

// Lời báo lỗi của trang Luật. 404 riêng vì luật đã xoá vẫn còn được cảnh báo cũ dẫn tới.
export function ruleErrorMessage(error: unknown): string {
  // Mã được xét trước: SCAN_NOT_FOUND cũng là 404 nhưng không phải luật bị xoá.
  if (error instanceof ApiError && Object.hasOwn(refusals, error.code)) return refusals[error.code];
  if (error instanceof ApiError && error.status === 404) return "Không tìm thấy luật. Luật có thể đã bị xoá.";
  return apiErrorMessage(error);
}
