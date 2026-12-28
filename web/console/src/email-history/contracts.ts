import { z } from "zod";
import { alertIDSchema } from "../alerts/contracts";
import { recipientsProblem } from "../email-rules/contracts";
import { smtpErrorText } from "../integrations/smtp-contracts";

// Hợp đồng của ba tuyến /api/v1/email-history (06.22 mục 25.3) và của ô lọc trang Lịch sử email. API Gateway
// dựng thân ở internal/apigateway/email_history.go; đổi bên nào phải đổi bên kia.

// Kết quả của một dòng và câu cho người dùng. Khoá khớp các hằng Result… của
// internal/contract/integrationservicecontract.
export const resultLabels = {
  waiting: "Đang chờ",
  sent: "Đã gửi",
  possibly_duplicate: "Đã gửi, có thể trùng",
  failed: "Không gửi được",
  too_old: "Bỏ vì quá cũ",
  closed: "Bỏ vì cảnh báo đã đóng",
  removed: "Đã gỡ người nhận",
} as const;
export type HistoryResult = keyof typeof resultLabels;
export const historyResults = Object.keys(resultLabels) as HistoryResult[];

const count = z.number().int().nonnegative();

// Một dòng lịch sử: một thư tới một người.
export const historyEntrySchema = z.object({
  entry_id: z.number().int().positive(), // Mã dòng, để mở chi tiết.
  created_at: z.string(), // Lúc Integration Service xếp mục cũ nhất của thư.
  rule_id: z.uuid(),
  rule_name: z.string(), // Tên lúc xếp thư; đổi tên hay xoá quy tắc không đổi lịch sử.
  recipient: z.string(),
  alert_count: count, // 0 ở thư báo nhóm không còn.
  result: z.enum(historyResults as [HistoryResult, ...HistoryResult[]]),
  notice: z.boolean(), // true: thư báo quy tắc đã mất nhóm, không mang cảnh báo nào.
  error_code: z.string(), // Lý do; dòng đang chờ mang lỗi của lượt gần nhất.
  finished_at: z.string().nullable(), // null khi còn chờ.
  top_severity: z.number().int().min(0).max(5), // Mức OCSF cao nhất; 0 ở thư báo.
});
export type HistoryEntry = z.infer<typeof historyEntrySchema>;

// Thân POST /api/v1/email-history/search.
export const historyPageSchema = z.object({
  entries: z.array(historyEntrySchema), // Dòng đang chờ (chỉ trang đầu), rồi dòng đã kết thúc; mới trước.
  next_page_token: z.string(), // Rỗng: hết.
  waiting_truncated: z.boolean(), // Còn dòng đang chờ ngoài số server trả.
});

// Một mục của dòng đang mở: một cảnh báo, hay một lời báo nhóm không còn.
const historyAlertSchema = z.object({
  alert_id: z.union([alertIDSchema, z.literal("")]), // Rỗng ở thư báo: không có cảnh báo để mở.
  detection_name: z.string(), // Tên luật.
  severity_id: z.number().int(),
  hostnames: z.array(z.string()), // Tối đa 10 tên Máy lúc khớp.
  closed: z.boolean(), // Cảnh báo đã đóng.
  matched_at: z.string(), // Lúc cảnh báo khớp quy tắc.
  unknown_attempts: count, // Số lượt không rõ máy chủ thư đã nhận chưa.
  error_code: z.string(), // Lý do không gửi của riêng mục.
  notice_group: z.string(), // Tên nhóm không còn, ở thư báo.
});
export type HistoryAlert = z.infer<typeof historyAlertSchema>;

// Thân GET /api/v1/email-history/{entry_id}.
export const historyItemSchema = z.object({
  entry: historyEntrySchema, // Tóm tắt cả dòng, lấy lại lúc mở.
  alerts: z.array(historyAlertSchema), // Một trang, tối đa 100 mục.
  next_page_token: z.string(),
  smtp_code: count, // Mã ba chữ số của máy chủ thư; 0 khi không có.
  attempts: count, // Dòng đang chờ: số lượt hỏng liền nhau.
});

// Tình trạng gửi 24 giờ qua của từng quy tắc, GET /api/v1/email-history/rule-health. Quy tắc không có thư nào
// trong lịch sử thì không có phần tử.
export const ruleHealthSchema = z.object({
  rules: z.array(z.object({
    rule_id: z.uuid(),
    waiting: count, // Thư đang chờ.
    failed_24h: count, // Thư không gửi được.
    rejected_recipients_24h: count, // Địa chỉ bị máy chủ thư từ chối hẳn.
    last_sent_at: z.string().nullable(),
  })),
});

// Lý do do chính EDR Server đặt; mã còn lại là mã gửi thư, dùng chung câu với trang Tích hợp.
const reasonMessages: Readonly<Record<string, string>> = {
  EXPIRED: "Chờ quá 24 giờ mà chưa gửi được",
  ALERT_CLOSED: "Cảnh báo đã đóng trước khi gửi",
  RECIPIENT_REMOVED: "Địa chỉ đã được gỡ khỏi quy tắc",
  STORE_REJECTED: "EDR Server không ghi được trạng thái gửi, sẽ thử lại",
};

// Câu cho một mã lý do trong lịch sử. code rỗng thì bên gọi không hiện gì.
export function historyReason(code: string): string {
  return reasonMessages[code] ?? smtpErrorText(code);
}

// Ô lọc của trang. recipient bỏ trống được; nhập thì phải là một địa chỉ đầy đủ, vì server chỉ tìm khớp cả địa
// chỉ. Nhiều dòng không tới được đây: ô nhập một dòng.
export const historyFilterSchema = z.object({
  recipient: z.string().trim().refine((value) => value === "" || recipientsProblem(value) === undefined,
    "Nhập đầy đủ một địa chỉ email."),
  rule_id: z.string(), // Rỗng: mọi quy tắc.
  result: z.union([z.literal(""), z.enum(historyResults as [HistoryResult, ...HistoryResult[]])]), // Rỗng: mọi kết quả.
});
export type HistoryFilter = z.infer<typeof historyFilterSchema>;

export const noFilter: HistoryFilter = { recipient: "", rule_id: "", result: "" };

// Một lựa chọn của ô "Quy tắc".
export type RuleOption = { id: string; name: string };

// Các lựa chọn của ô "Quy tắc": quy tắc đang có theo tên hiện tại, rồi quy tắc đã xoá còn thấy trong lịch sử.
//
// - current: quy tắc đang có, từ GET /email-rules; undefined khi chưa đọc được, lúc đó không đoán quy tắc nào
//            đã xoá.
// - entries: các dòng đã tải.
export function ruleOptions(current: RuleOption[] | undefined, entries: Pick<HistoryEntry, "rule_id" | "rule_name">[]): RuleOption[] {
  const known = new Set(current?.map((rule) => rule.id));
  const options = [...(current ?? [])];
  for (const entry of entries) {
    if (known.has(entry.rule_id)) continue;
    known.add(entry.rule_id);
    options.push({ id: entry.rule_id, name: current ? `${entry.rule_name} (đã xoá)` : entry.rule_name });
  }
  return options;
}
