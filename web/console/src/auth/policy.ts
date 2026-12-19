import { z } from "zod";

// Lược đồ SecurityPolicy của OpenAPI 06.23 đúng như Gateway trả về. version
// là số phiên bản cấu hình; màn hình gửi lại khi ghi để IAM phát hiện người
// khác đã sửa trước (409 POLICY_VERSION_CONFLICT).
export const securityPolicySchema = z.object({
  version: z.number().int().min(1),
  min_password_length: z.number().int(),
  require_uppercase: z.boolean(),
  require_lowercase: z.boolean(),
  require_digit: z.boolean(),
  require_special_character: z.boolean(),
  max_password_age_days: z.number().int(),
  password_history_count: z.number().int(),
  failed_login_limit: z.number().int(),
  temporary_lock_seconds: z.number().int(),
  max_concurrent_sessions: z.number().int(),
  idle_timeout_seconds: z.number().int(),
  absolute_timeout_seconds: z.number().int(),
  allowed_admin_cidrs: z.array(z.string()).min(1),
});

export type SecurityPolicy = z.infer<typeof securityPolicySchema>;

// Giới hạn từng trường, khớp validatePolicy của Identity & Access. Trình duyệt
// kiểm trước để báo lỗi ngay; IAM vẫn kiểm lại và là nơi quyết định.
const whole = (label: string, min: number, max: number) => z.number({ error: `Nhập ${label}.` })
  .int(`${label[0].toUpperCase()}${label.slice(1)} phải là số nguyên.`)
  .min(min, `Giá trị nhỏ nhất là ${min}.`)
  .max(max, `Giá trị lớn nhất là ${max}.`);

// Biểu mẫu hiển thị thời gian theo phút cho dễ đọc; khi gửi đổi lại sang giây.
export const policyFormSchema = z.object({
  min_password_length: whole("độ dài tối thiểu", 12, 64),
  require_uppercase: z.boolean(),
  require_lowercase: z.boolean(),
  require_digit: z.boolean(),
  require_special_character: z.boolean(),
  max_password_age_days: whole("số ngày", 0, 3650),
  password_history_count: whole("số mật khẩu cũ", 0, 24),
  failed_login_limit: whole("số lần sai", 1, 100),
  temporary_lock_minutes: whole("số phút khoá", 1, 1440),
  max_concurrent_sessions: whole("số phiên", 1, 100),
  idle_timeout_minutes: whole("số phút", 1, 10080),
  absolute_timeout_minutes: whole("số phút", 1, 10080),
  // Mỗi dòng một dải CIDR; dòng trống bị bỏ qua.
  allowed_admin_cidrs: z.string()
    .refine((text) => cidrLines(text).length > 0, "Nhập ít nhất một dải IP.")
    .refine((text) => cidrLines(text).length <= 64, "Tối đa 64 dải IP."),
});

export type PolicyForm = z.infer<typeof policyFormSchema>;

// Tách ô nhập CIDR thành danh sách đã bỏ khoảng trắng và dòng trống.
export function cidrLines(text: string): string[] {
  return text.split("\n").map((line) => line.trim()).filter(Boolean);
}

// Chuyển cấu hình máy chủ sang giá trị biểu mẫu. Thời gian làm tròn lên phút;
// cấu hình do Console ghi luôn chẵn phút.
export function toPolicyForm(policy: SecurityPolicy): PolicyForm {
  return {
    min_password_length: policy.min_password_length,
    require_uppercase: policy.require_uppercase,
    require_lowercase: policy.require_lowercase,
    require_digit: policy.require_digit,
    require_special_character: policy.require_special_character,
    max_password_age_days: policy.max_password_age_days,
    password_history_count: policy.password_history_count,
    failed_login_limit: policy.failed_login_limit,
    temporary_lock_minutes: Math.ceil(policy.temporary_lock_seconds / 60),
    max_concurrent_sessions: policy.max_concurrent_sessions,
    idle_timeout_minutes: Math.ceil(policy.idle_timeout_seconds / 60),
    absolute_timeout_minutes: Math.ceil(policy.absolute_timeout_seconds / 60),
    allowed_admin_cidrs: policy.allowed_admin_cidrs.join("\n"),
  };
}

// Dựng thân PUT đầy đủ từ biểu mẫu và version đã đọc. Gateway yêu cầu đủ mọi
// trường nên không gửi bản vá từng phần.
export function toSecurityPolicy(version: number, form: PolicyForm): SecurityPolicy {
  return {
    version,
    min_password_length: form.min_password_length,
    require_uppercase: form.require_uppercase,
    require_lowercase: form.require_lowercase,
    require_digit: form.require_digit,
    require_special_character: form.require_special_character,
    max_password_age_days: form.max_password_age_days,
    password_history_count: form.password_history_count,
    failed_login_limit: form.failed_login_limit,
    temporary_lock_seconds: form.temporary_lock_minutes * 60,
    max_concurrent_sessions: form.max_concurrent_sessions,
    idle_timeout_seconds: form.idle_timeout_minutes * 60,
    absolute_timeout_seconds: form.absolute_timeout_minutes * 60,
    allowed_admin_cidrs: cidrLines(form.allowed_admin_cidrs),
  };
}

// Ánh xạ tên trường lỗi IAM (theo JSON giây) sang tên trường biểu mẫu (phút).
export const policyFieldNames: Record<string, keyof PolicyForm> = {
  min_password_length: "min_password_length",
  max_password_age_days: "max_password_age_days",
  password_history_count: "password_history_count",
  failed_login_limit: "failed_login_limit",
  temporary_lock_seconds: "temporary_lock_minutes",
  max_concurrent_sessions: "max_concurrent_sessions",
  idle_timeout_seconds: "idle_timeout_minutes",
  absolute_timeout_seconds: "absolute_timeout_minutes",
  allowed_admin_cidrs: "allowed_admin_cidrs",
};

// Lời nhắn cho mã lỗi trường IAM trả về trong 422.
export function policyFieldMessage(code: string): string {
  if (code === "INVALID_CIDR") return "Có dải IP không đúng dạng CIDR, ví dụ 10.0.0.0/24.";
  return "Giá trị nằm ngoài giới hạn cho phép.";
}
