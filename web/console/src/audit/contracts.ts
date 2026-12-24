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

// Phản hồi của GET /api/v1/audit: một trang mới nhất trước, cursor trang sau (null khi hết) và số bản tin
// kho gom đã từ chối, không theo bộ lọc.
export const auditPageSchema = z.object({
  items: z.array(auditRecordSchema),
  next_cursor: z.string().min(1).nullable(),
  rejected_count: z.int().nonnegative(), // Khác 0 là nhật ký đang thiếu bản ghi.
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
  "edr-dlq": "Công cụ DLQ",
};

// Tên tham số bộ lọc mà GET /api/v1/audit nhận. Địa chỉ trang dùng đúng các tên này.
export const auditParamNames = ["actor", "action", "object_type", "object_id", "service", "outcome", "from", "to"] as const;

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
