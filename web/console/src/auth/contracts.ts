import { z } from "zod";

export const roleSchema = z.enum(["administrator", "soc_analyst", "read_only"]);
export type Role = z.infer<typeof roleSchema>;

export const roleLabels: Record<Role, string> = {
  administrator: "Administrator",
  soc_analyst: "SOC Analyst",
  read_only: "Read-only",
};

export const sessionSchema = z.object({
  user_id: z.uuid(),
  username: z.string().default(""), // Rỗng khi server là bản chưa trả tên.
  role: roleSchema,
  password_change_required: z.boolean(),
  csrf_token: z.string().regex(/^[A-Za-z0-9_-]{43}$/),
  idle_expires_at: z.iso.datetime({ offset: true }),
  absolute_expires_at: z.iso.datetime({ offset: true }),
});

export type Session = Omit<z.infer<typeof sessionSchema>, "csrf_token">;

// Đếm điểm mã Unicode như OpenAPI. Gửi nguyên mật khẩu để máy chủ kiểm tra.
function passwordField(label: string) {
  return z.string()
    .min(1, `Nhập ${label}.`)
    .refine((value) => [...value].length <= 256, "Mật khẩu tối đa 256 ký tự.");
}

export const loginSchema = z.object({
  username: z.string()
    .refine((value) => value.trim().length > 0, "Nhập tên đăng nhập.")
    .refine((value) => [...value].length <= 128, "Tên đăng nhập tối đa 128 ký tự."),
  password: passwordField("mật khẩu"),
});

export const changePasswordSchema = z.object({
  current_password: passwordField("mật khẩu hiện tại"),
  new_password: passwordField("mật khẩu mới"),
  confirm_password: passwordField("lại mật khẩu mới"),
}).refine(({ new_password, confirm_password }) => new_password === confirm_password, {
  path: ["confirm_password"],
  message: "Hai mật khẩu mới chưa khớp.",
});

export type LoginInput = z.infer<typeof loginSchema>;
export type ChangePasswordInput = Omit<z.infer<typeof changePasswordSchema>, "confirm_password">;

// Hiển thị nguyên nhân IAM từ chối mật khẩu mà không cần đọc cấu hình quản trị.
export function passwordPolicyMessage(code: string): string {
  switch (code) {
    case "PASSWORD_TOO_SHORT": return "Mật khẩu ngắn hơn độ dài tối thiểu của hệ thống.";
    case "PASSWORD_UPPERCASE_REQUIRED": return "Mật khẩu cần có chữ hoa.";
    case "PASSWORD_LOWERCASE_REQUIRED": return "Mật khẩu cần có chữ thường.";
    case "PASSWORD_DIGIT_REQUIRED": return "Mật khẩu cần có chữ số.";
    case "PASSWORD_SPECIAL_REQUIRED": return "Mật khẩu cần có ký tự đặc biệt.";
    case "PASSWORD_TOO_LONG": return "Mật khẩu tối đa 256 ký tự.";
    case "PASSWORD_REUSED": return "Chọn mật khẩu chưa được sử dụng gần đây.";
    default: return "Mật khẩu không đáp ứng chính sách bảo mật.";
  }
}

// Thông báo cho các quyết định nghiệp vụ IAM trả về khi quản trị tài khoản
// (06.23 mục 5). Trả undefined với mã khác để bên gọi dùng thông báo chung.
export function userAdminMessage(code: string): string | undefined {
  switch (code) {
    case "LAST_ADMINISTRATOR": return "Hệ thống cần ít nhất một Administrator đang hoạt động, nên không thể thực hiện thao tác này.";
    case "NOT_FOUND": return "Tài khoản không còn tồn tại. Danh sách đã được tải lại.";
    case "NAME_ALREADY_EXISTS": return "Tên tài khoản đã được sử dụng.";
    default: return undefined;
  }
}
