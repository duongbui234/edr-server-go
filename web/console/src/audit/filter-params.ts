// Bộ lọc của trang Kiểm toán giữa địa chỉ trang và form lọc (06.23 mục 8.7). Địa chỉ trang dùng đúng tên
// tham số của GET /api/v1/audit, nên gửi thẳng được.
import { z } from "zod";
import { filterLocalTime } from "../events/contracts";

// Số ký tự nhiều nhất của một ô lọc, khớp MaxAuditFilterLength của identityaccesscontract.
const maxLength = 256;
const length = (value: string) => [...value].length; // Đếm theo ký tự như server, không theo đơn vị UTF-16.

// Ô chữ tự do: tên đăng nhập hoặc ID.
const text = z.string().trim()
  .refine((value) => length(value) <= maxLength, `Tối đa ${maxLength} ký tự.`)
  .refine((value) => !/\p{Cc}/u.test(value), "Không dùng ký tự điều khiển.");
// Ô mã do server đặt (hành động, loại đối tượng): khuôn giống auditIdentifier của Identity & Access.
const code = (example: string) => z.string().trim()
  .refine((value) => length(value) <= maxLength, `Tối đa ${maxLength} ký tự.`)
  .refine((value) => /^[a-z0-9_.-]*$/.test(value), `Chỉ dùng chữ thường không dấu, số, “_”, “.”, “-”, ví dụ ${example}.`);

// Giá trị đang chọn trên form lọc. Chuỗi rỗng là không lọc theo ô đó.
export const auditFilterSchema = z.object({
  actor: text, // Tên đăng nhập hoặc ID người thực hiện.
  action: code("users.create"), // Hành động.
  objectType: code("user"), // Loại đối tượng.
  objectID: text, // ID đối tượng.
  service: z.string(), // Nơi ghi, chọn từ serviceLabels.
  outcome: z.string(), // "", "success" hoặc "failure".
  from: z.string(), // Giá trị ô datetime-local, giờ của trình duyệt.
  to: z.string(), // Như from.
}).refine((form) => !form.from || !form.to || Date.parse(form.to) > Date.parse(form.from),
  { path: ["to"], message: "Giờ kết thúc phải sau giờ bắt đầu." });
export type AuditFilterForm = z.infer<typeof auditFilterSchema>;

// Đọc địa chỉ trang thành giá trị của form.
export function auditFilterForm(params: URLSearchParams): AuditFilterForm {
  return {
    actor: params.get("actor") ?? "",
    action: params.get("action") ?? "",
    objectType: params.get("object_type") ?? "",
    objectID: params.get("object_id") ?? "",
    service: params.get("service") ?? "",
    outcome: params.get("outcome") ?? "",
    from: filterLocalTime(params.get("from")),
    to: filterLocalTime(params.get("to")),
  };
}

// Đổi giá trị của form, đã qua auditFilterSchema, thành địa chỉ trang. Ô rỗng không lên địa chỉ.
export function auditFilterParams(form: AuditFilterForm): URLSearchParams {
  // Ô datetime-local cho giờ của trình duyệt; API nhận UTC.
  const instant = (local: string) => local ? new Date(local).toISOString() : "";
  const values = {
    actor: form.actor, action: form.action, object_type: form.objectType, object_id: form.objectID,
    service: form.service, outcome: form.outcome, from: instant(form.from), to: instant(form.to),
  };
  return new URLSearchParams(Object.entries(values).filter(([, value]) => value !== ""));
}
