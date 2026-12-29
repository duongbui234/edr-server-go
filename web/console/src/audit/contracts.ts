// Hợp đồng và nhãn của trang Kiểm toán (06.23 mục 8.7).
import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";

const utc = z.iso.datetime(); // Giờ UTC dạng RFC 3339, có thể kèm phần lẻ của giây.
const nullable = z.string().nullable(); // Cột không có giá trị đi ra là null.

// Một dòng của kho gom, đúng khuôn auditRecordJSON của API Gateway.
export const auditRecordSchema = z.object({
  id: z.uuid(), // Khoá của dòng.
  occurred_at: utc, // Giờ thao tác theo nơi ghi.
  service: z.string(), // Nơi ghi, nhãn ở serviceLabels.
  event_type: z.string(), // Nhóm sự kiện của nơi ghi.
  actor_type: z.string(), // user, operator, system, agent hoặc anonymous.
  actor_id: nullable, // null khi chưa xác thực.
  actor_username: nullable, // Chỉ có khi người thực hiện là tài khoản.
  actor_ip: nullable, // IP quan sát được, null khi thao tác không qua kết nối.
  agent_id: nullable, // Chỉ có khi Agent là bên gọi.
  action: z.string(), // Mã của việc đã làm hoặc đã thử, ví dụ users.create.
  object_type: z.string(), // Loại đối tượng.
  object_id: nullable, // ID đối tượng, null nếu không xác định.
  outcome: z.enum(["success", "failure"]), // Kết quả, nhãn ở outcomeLabels.
  reason_code: nullable, // Mã lý do khi thất bại.
  operation_reason: nullable, // Lý do quản trị người làm đã nêu.
  request_id: z.string(), // Nối các dòng của cùng một lần gọi.
  details: z.json(), // Bằng chứng riêng của từng việc, null khi không có.
  received_at: utc, // Giờ dòng vào kho gom.
});
export type AuditRecord = z.infer<typeof auditRecordSchema>;

// Tình trạng một nơi gửi mốc đầy đủ (06.23 mục 8.5).
export const auditSourceSchema = z.object({
  service: z.string(), // Nơi gửi, nhãn ở serviceLabels.
  complete_until: utc.nullable(), // null khi chưa nhận mốc nào của nơi này.
  stale: z.boolean(), // Đang trễ: nhật ký của nơi này có thể thiếu bản ghi mới.
});

// Phản hồi của GET /api/v1/audit: một trang mới nhất trước, cursor trang sau (null khi hết), số bản tin kho
// gom đã từ chối (không theo bộ lọc) và mốc đầy đủ của các nơi gửi.
export const auditPageSchema = z.object({
  items: z.array(auditRecordSchema),
  next_cursor: z.string().min(1).nullable(),
  rejected_count: z.int().nonnegative(), // Khác 0 là nhật ký đang thiếu bản ghi.
  sources: z.array(auditSourceSchema),
  complete_until: utc.nullable(), // Mốc nhỏ nhất của các nơi gửi; null khi còn nơi chưa gửi mốc.
});
export type AuditPage = z.infer<typeof auditPageSchema>;

// Nhãn của outcome.
export const outcomeLabels: Readonly<Record<string, string>> = { success: "Thành công", failure: "Thất bại" };

// Các nơi ghi kiểm toán, theo đúng giá trị của cột service.
export const serviceLabels: Readonly<Record<string, string>> = {
  "identity-access": "Identity & Access",
  "agent-management": "Agent Management",
  "detection-engine": "Detection engine",
  "alert-management": "Alert Management",
  "event-search": "Event Search",
  "integration-service": "Integration Service",
  "update-service": "Update Service",
  "edr-dlq": "Công cụ DLQ",
};

// Tên tham số bộ lọc mà GET /api/v1/audit nhận. Địa chỉ trang dùng đúng các tên này.
export const auditParamNames = ["actor", "action", "object_type", "object_id", "service", "outcome", "from", "to"] as const;

// Thân của POST /api/v1/audit/export: đúng bộ lọc trên địa chỉ trang đang xem, chỉ tên mà API nhận.
export function auditExportBody(page: URLSearchParams): Record<string, string> {
  const body: Record<string, string> = {};
  for (const name of auditParamNames) {
    const value = page.get(name);
    if (value) body[name] = value;
  }
  return body;
}

// Lời nhắn khi không xuất được, kèm việc nên làm. Máy chủ từ chối cả tệp chứ không cắt bớt.
export function auditExportErrorMessage(error: unknown): string {
  if (error instanceof ApiError && error.code === "EXPORT_TOO_LARGE") {
    return "Bộ lọc khớp quá nhiều bản ghi để xuất thành một tệp. Hãy thu hẹp khoảng thời gian hoặc bộ lọc.";
  }
  if (error instanceof ApiError && error.status < 500) return apiErrorMessage(error);
  return "Chưa xuất được. Vui lòng thử lại.";
}

// Loại đối tượng có liên kết lịch sử: đúng object_type mà Alert Management, Detection engine, Agent Management
// và Identity & Access ghi. agent là một bản cài, nhận theo Agent ID.
export type AuditObjectType = "alert" | "rule" | "agent" | "user";

// Liên kết từ một đối tượng nhìn lại 365 ngày, đúng thời hạn lưu kiểm toán (04.3 mục 12.2).
const historyMilliseconds = 365 * 24 * 60 * 60 * 1000;

// Đường dẫn trang Kiểm toán đã lọc theo một đối tượng (06.23 mục 8.7). Phải gửi from, vì thiếu nó API chỉ tra
// 24 giờ.
//
// - objectType, objectID: đối tượng cần xem.
// - now: giờ hiện tại của trình duyệt, tính bằng mili giây.
export function auditHistoryPath(objectType: AuditObjectType, objectID: string, now: number): `/${string}` {
  const from = new Date(now - historyMilliseconds).toISOString();
  return `/audit?${new URLSearchParams({ object_type: objectType, object_id: objectID, from })}`;
}

// Đường dẫn đọc một trang của kho gom.
//
// - page:   địa chỉ trang đang xem. Chỉ tham số bộ lọc được chuyển đi: API trả 400 cho tham số lạ, lặp
//           hay rỗng, mà liên kết dán từ nơi khác có thể mang những thứ đó.
// - cursor: next_cursor của trang trước, null ở trang đầu.
export function auditListPath(page: URLSearchParams, cursor: string | null): `/${string}` {
  const query = new URLSearchParams();
  for (const name of auditParamNames) {
    const value = page.get(name);
    if (value) query.set(name, value);
  }
  if (cursor) query.set("cursor", cursor);
  return query.size > 0 ? `/audit?${query}` : "/audit";
}

// Tên người thực hiện để hiện trên bảng: tên đăng nhập khi tra được, còn lại là loại kèm ID.
export function auditActor(record: AuditRecord): string {
  if (record.actor_username) return record.actor_username;
  if (record.actor_type === "system") return "Hệ thống";
  if (record.actor_type === "anonymous") return "Chưa xác thực";
  const kind = record.actor_type === "user" ? "Người dùng" : record.actor_type === "operator" ? "Người vận hành"
    : record.actor_type === "agent" ? "Agent" : record.actor_type;
  return record.actor_id ? `${kind} ${record.actor_id}` : kind;
}

// Lời nhắn khi không đọc được kho gom. Máy chủ tạm lỗi, gồm cả không ghi được kiểm toán của lượt xem,
// trả 503.
export function auditErrorMessage(error: unknown): string {
  if (error instanceof ApiError && error.status === 400) {
    return "Bộ lọc trên địa chỉ trang không hợp lệ. Hãy bấm “Đặt lại”.";
  }
  if (error instanceof ApiError && error.status < 500) return apiErrorMessage(error);
  return `Chưa đọc được nhật ký kiểm toán. ${apiErrorMessage(error)}`;
}
