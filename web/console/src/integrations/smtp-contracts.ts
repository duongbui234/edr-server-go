import { z } from "zod";
import { certificateSchema, connectionErrorMessages, type SmtpStatus } from "./contracts";

// Thẻ Email, form máy chủ email và thư thử của trang Tích hợp (06.22 mục 21.2, 25.3 và 26). API Gateway dựng
// thân ở internal/apigateway/integrations_smtp.go; đổi bên nào phải đổi bên kia.

// Dòng đầu thẻ Email cho từng tình trạng. Kiểu Record buộc thêm câu khi thêm tình trạng.
const headlines: Record<SmtpStatus["state"], string> = {
  not_configured: "Chưa khai máy chủ email",
  disabled: "Đang tắt",
  connected: "Đang gửi được",
  reconnecting: "Không gửi được",
  secret_required: "Không mở được mật khẩu đã lưu, hãy nhập lại",
};

// Dòng đầu của thẻ. Số liệu cũ thì không biết gì về hiện tại, nên nó thắng mọi tình trạng.
export function smtpHeadline(smtp: SmtpStatus): string {
  return smtp.stale ? "Không rõ tình trạng" : headlines[smtp.state];
}

// Câu cho mã lỗi riêng của gửi thư (06.22 mục 21.2). Câu trả lời của máy chủ thư không bao giờ được hiện: nó
// thường chứa địa chỉ và IP.
const mailErrorMessages: Readonly<Record<string, string>> = {
  STARTTLS_UNAVAILABLE: "Máy chủ không hỗ trợ STARTTLS. EDR không gửi mật khẩu hay thư trên kết nối chưa mã hoá",
  SMTP_GREETING_FAILED: "Máy chủ không chào hỏi đúng giao thức SMTP",
  AUTH_UNSUPPORTED: "Máy chủ không nhận cách đăng nhập PLAIN hay LOGIN",
  AUTH_FAILED: "Đăng nhập bị từ chối: kiểm lại tên đăng nhập và mật khẩu",
  SENDER_REJECTED: "Máy chủ từ chối địa chỉ gửi",
  SMTP_TEMPORARY: "Máy chủ báo lỗi tạm thời",
  RELAY_DENIED: "Máy chủ không cho chuyển tiếp thư này",
  RECIPIENT_REJECTED: "Máy chủ từ chối người nhận",
  MESSAGE_REJECTED: "Máy chủ từ chối nội dung thư",
  DELIVERY_UNKNOWN: "Không rõ máy chủ đã nhận thư hay chưa",
  SECRET_UNREADABLE: "Không mở được mật khẩu đã lưu, hãy nhập lại", // Thắng câu cùng mã của SIEM.
};

// Câu cho một mã lỗi: mã riêng của thư trước, rồi mã kết nối dùng chung với SIEM.
export function smtpErrorText(code: string): string {
  return mailErrorMessages[code] ?? connectionErrorMessages[code] ?? `Lỗi gửi (mã ${code})`;
}

// Hai chế độ mã hoá và cổng gợi ý của từng chế độ. Không có chế độ nào gửi trên kết nối chưa mã hoá.
export const tlsModes = ["implicit", "starttls"] as const;
export type TLSMode = (typeof tlsModes)[number];
const suggestedPorts: Record<TLSMode, number> = { implicit: 465, starttls: 587 };

// Cổng khi người dùng chọn chế độ mode: đổi theo gợi ý nếu ô đang để trống hay đang là một cổng gợi ý, còn
// cổng người dùng tự đặt thì giữ.
export function portForMode(mode: TLSMode, current: number): number {
  return !current || Object.values(suggestedPorts).includes(current) ? suggestedPorts[mode] : current;
}

// Thân GET /api/v1/integrations/smtp. Không trường nào mang mật khẩu.
export const smtpConfigSchema = z.object({
  version: z.number().int().nonnegative(), // 0 là chưa khai; gửi lại khi lưu để phát hiện người khác đã sửa.
  host: z.string(), // Tên hoặc IP của máy chủ thư.
  port: z.number().int().min(0).max(65535), // 0 khi chưa khai.
  tls_mode: z.enum(["", ...tlsModes]), // Rỗng khi chưa khai.
  ca: z.array(certificateSchema), // CA nội bộ; [] là dùng CA hệ thống.
  username: z.string(), // Rỗng: không đăng nhập.
  has_password: z.boolean(), // Đã lưu mật khẩu.
  secret_readable: z.boolean(), // false: tệp khoá mất hay đổi, phải nhập lại.
  from_address: z.string(), // Địa chỉ gửi.
  enabled: z.boolean(), // Đang bật gửi.
});
export type SmtpConfig = z.infer<typeof smtpConfigSchema>;

// Thân trả về của PUT.
export const smtpSavedSchema = z.object({ version: z.number().int().positive() });

// Thân trả về của POST …/smtp/test.
export const smtpTestSchema = z.object({
  accepted: z.boolean(), // Máy chủ đã nhận thư; không nghĩa là thư tới hộp thư.
  code: z.string(), // Mã EDR-TEST-… ghi trong thư; rỗng khi không nhận.
  error_code: z.string(), // Mã lỗi; rỗng khi được nhận.
});

// Câu cho kết quả thư thử. Không nói "thành công": máy chủ nhận thư chưa phải thư tới hộp thư.
export function smtpTestMessage({ accepted, code, error_code }: z.infer<typeof smtpTestSchema>) {
  return accepted
    ? { accepted: true, text: `Máy chủ đã nhận thư mã ${code}, kiểm hộp thư.` }
    : { accepted: false, text: smtpErrorText(error_code) };
}

// Giá trị của form. password rỗng nghĩa là giữ mật khẩu đang lưu; mật khẩu đã lưu không bao giờ quay về đây.
export const smtpFormSchema = z.object({
  host: z.string().trim().min(1, "Nhập địa chỉ máy chủ email."),
  port: z.number("Cổng phải từ 1 đến 65535.").int("Cổng phải là số nguyên.")
    .min(1, "Cổng phải từ 1 đến 65535.").max(65535, "Cổng phải từ 1 đến 65535."),
  tls_mode: z.enum(tlsModes), // Chọn bằng nút nên không có câu lỗi riêng.
  ca_mode: z.enum(["keep", "system", "custom"]), // Giữ CA đã lưu, dùng CA hệ thống, hay nạp CA nội bộ.
  ca_pem: z.string(), // Chỉ dùng khi ca_mode là custom.
  username: z.string(),
  password: z.string(),
  from_address: z.string().trim().min(1, "Nhập địa chỉ gửi."),
  enabled: z.boolean(), // Công tắc Bật: có gửi email cảnh báo hay không.
}).superRefine((form, context) => {
  const issue = (path: string, message: string) => context.addIssue({ code: "custom", path: [path], message });
  if (form.ca_mode === "custom" && !form.ca_pem.trim()) issue("ca_pem", "Dán hoặc chọn tệp CA.");
  if (form.password && !form.username.trim()) issue("username", "Nhập tên đăng nhập, hoặc để trống ô mật khẩu.");
});
export type SmtpForm = z.infer<typeof smtpFormSchema>;

// Giá trị ban đầu của form từ cấu hình đã lưu. Chưa khai thì gợi ý STARTTLS cổng 587.
export function toSmtpForm(config: SmtpConfig): SmtpForm {
  const mode = config.tls_mode || "starttls";
  return {
    host: config.host,
    port: config.version > 0 ? config.port : suggestedPorts[mode],
    tls_mode: mode,
    ca_mode: config.ca.length > 0 ? "keep" : "system",
    ca_pem: "",
    username: config.username,
    password: "",
    from_address: config.from_address,
    enabled: config.enabled,
  };
}

// Thân PUT. CA và mật khẩu muốn giữ thì không gửi: server hiểu vắng là giữ, chuỗi CA rỗng là dùng CA hệ thống.
export function toSmtpSaveBody(config: SmtpConfig, form: SmtpForm) {
  return {
    version: config.version, // Bản đang sửa; đã cũ thì server trả 409.
    host: form.host.trim(),
    port: form.port,
    tls_mode: form.tls_mode,
    ...(form.ca_mode === "keep" ? {} : { ca_pem: form.ca_mode === "custom" ? form.ca_pem : "" }),
    username: form.username.trim(),
    ...(form.password ? { password: form.password } : {}), // Nguyên văn: khoảng trắng là một phần mật khẩu.
    from_address: form.from_address.trim(),
    enabled: form.enabled,
  };
}

// Ô của form, đúng tên trường của server.
const fieldNames = ["host", "port", "tls_mode", "ca_pem", "username", "password", "from_address"] as const;

// Câu cho từng mã lỗi trường (contract.Field… ở server).
const fieldMessages: Readonly<Record<string, string>> = {
  REQUIRED: "Không được để trống.",
  INVALID: "Giá trị không hợp lệ.",
  OUT_OF_RANGE: "Giá trị ngoài miền cho phép.",
  TOO_LARGE: "Giá trị quá dài.",
  NOT_CERTIFICATE: "Chỉ dán khối CERTIFICATE. Không dán khoá riêng hay chữ khác vào ô này.",
  NOT_CA: "Không có chứng chỉ CA nào trong nội dung này.",
  CERTIFICATE_EXPIRED: "Chứng chỉ đã hết hạn hoặc chưa tới hạn dùng.",
  SECRET_REQUIRED: "Đã đổi địa chỉ, cổng, CA hoặc tên đăng nhập: phải nhập lại mật khẩu.",
};

// Câu cụ thể hơn cho một số cặp "trường mã".
const specificMessages: Readonly<Record<string, string>> = {
  "port OUT_OF_RANGE": "Cổng phải từ 1 đến 65535.",
  "host INVALID": "Nhập tên máy hoặc địa chỉ IP, không kèm cổng hay https://.",
  "from_address INVALID": "Nhập một địa chỉ email, ví dụ edr@corp.example.",
  "ca_pem TOO_LARGE": "Nội dung PEM dài quá 64 KiB.",
  "password REQUIRED": "Nhập mật khẩu.",
};

// Ô của form và câu lỗi cho một cặp (trường, mã) trong phản hồi 422; undefined khi form không có ô đó.
export function smtpFieldError(field: string, code: string): { name: keyof SmtpForm; message: string } | undefined {
  const name = fieldNames.find((known) => known === field);
  if (!name) return undefined;
  return { name, message: specificMessages[`${name} ${code}`] ?? fieldMessages[code] ?? fieldMessages.INVALID };
}

// Câu cho lý do server từ chối lưu hay gửi thử (HTTP 409); undefined khi không phải một trong các lý do đó.
export function smtpRefusal(code: string): string | undefined {
  return ({
    CONSOLE_ORIGIN_REQUIRED: "Máy chủ EDR chưa khai địa chỉ Web Console (EDR_API_GATEWAY_ORIGIN) nên chưa bật gửi email được.",
    SMTP_NOT_CONFIGURED: "Chưa khai máy chủ email. Hãy lưu cấu hình trước.",
  } as Readonly<Record<string, string>>)[code];
}

// Form gửi thư thử: một địa chỉ. Khuôn địa chỉ do server kiểm và trả 422.
export const smtpTestFormSchema = z.object({
  recipient: z.string().trim().min(1, "Nhập địa chỉ nhận thư thử."),
});
export type SmtpTestForm = z.infer<typeof smtpTestFormSchema>;

// Câu lỗi của ô "Gửi thử tới" cho mã server trả.
export function recipientError(code: string): string {
  return code === "REQUIRED" ? "Nhập địa chỉ nhận thư thử." : "Nhập một địa chỉ email, ví dụ truc@corp.example.";
}
