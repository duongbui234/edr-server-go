import { z } from "zod";

// Khuôn của GET /api/v1/integrations (06.22 mục 9.2). API Gateway dựng thân ở internal/apigateway/integrations.go;
// đổi bên nào phải đổi bên kia.

// Năm tình trạng của kết nối SIEM, đúng tên mà integrationservicecontract.StateName trả về.
const siemStates = ["not_configured", "disabled", "connected", "reconnecting", "secret_required"] as const;
export type SiemState = (typeof siemStates)[number];

// Câu người dùng đọc cho từng tình trạng (06.22 mục 11). Kiểu Record buộc thêm câu khi thêm tình trạng.
export const siemStateLabels: Record<SiemState, string> = {
  not_configured: "Chưa khai SIEM", // Chưa ai lưu cấu hình SIEM.
  disabled: "Đang tắt", // Đã lưu nhưng công tắc Bật đang tắt.
  connected: "Đang gửi", // Đang có kết nối tới SIEM.
  reconnecting: "Không nối được", // Kết nối lỗi, dịch vụ đang thử lại.
  secret_required: "Không mở được khoá đã lưu, hãy nạp lại chứng chỉ và khoá", // Câu của 06.22 mục 11.
};

// Một mốc giờ; null khi chưa có, để trang không hiện năm 1970.
const time = z.iso.datetime().nullable();

// Một khoảng cảnh báo không được gửi vì SIEM tắt hoặc hỏng.
const gapSchema = z.object({
  id: z.string(), // Để gửi lại đúng khoảng này.
  from: time, // Đầu khoảng.
  to: time, // null: SIEM còn đang tắt.
  resent: z.boolean(), // Đã gửi lại xong.
  lost: z.boolean(), // Bản ghi đã bị xoá theo hạn lưu, không gửi lại được.
});

// Lần gửi lại bằng tay gần nhất.
const resendSchema = z.object({
  id: z.string(), // Để huỷ.
  state: z.string(), // running, done, cancelled hoặc failed.
  from: time, // Đầu khoảng gửi lại.
  to: time, // Cuối khoảng gửi lại.
  sent_count: z.number().int().nonnegative(), // Số dòng đã gửi.
  sent_until: time, // Đã gửi tới bản tin lúc nào.
  error_code: z.string(), // Vì sao huỷ hoặc hỏng; rỗng khi không có.
});

// Toàn bộ phản hồi: mỗi kết nối ra ngoài một khoá, nay chỉ có SIEM. Không có địa chỉ hay cấu hình nào,
// vì cả ba vai trò đọc được.
export const integrationsSchema = z.object({
  siem: z.object({
    state: z.enum(siemStates), // Tình trạng kết nối; giá trị lạ làm cả phản hồi thành lỗi.
    last_sent_at: time, // Lần gần nhất ghi được lên kết nối.
    last_error_code: z.string(), // Mã lỗi kết nối; rỗng khi chưa lỗi lần nào.
    last_error_at: time, // Giờ của lỗi trên.
    pending_messages: z.number().int().nonnegative(), // Bản tin cảnh báo chưa gửi.
    oldest_pending_at: time, // Tuổi của phần chờ.
    updated_at: time, // Các số trên cập nhật lúc nào; null khi chưa có luồng gửi.
    gaps: z.array(gapSchema), // Khoảng chưa gửi; [] khi không có.
    resend: resendSchema.nullable(), // null khi chưa gửi lại lần nào.
  }),
});
export type SiemStatus = z.infer<typeof integrationsSchema>["siem"]; // Thứ thẻ tình trạng vẽ.

// ---------------------------------------------------------------------------------------------------
// Cấu hình đích SIEM và bản thử (06.22 mục 9.2 và 11). Chỉ Administrator gọi được. API Gateway dựng thân ở
// internal/apigateway/integrations_siem.go; đổi bên nào phải đổi bên kia.

// Trần của một ô PEM, bằng contract.MaxPEM ở server: tệp lớn hơn thì không đọc.
export const maxPEMBytes = 64 * 1024;

// Một chứng chỉ đã lưu: đủ để người dùng nhận ra, không có nội dung.
const certificateSchema = z.object({
  subject: z.string(), // Tên trong chứng chỉ.
  not_after: time, // Hết hạn lúc nào.
});

// Thân GET /api/v1/integrations/siem. Không trường nào mang khoá hay PEM.
export const siemConfigSchema = z.object({
  version: z.number().int().nonnegative(), // 0 là chưa khai; gửi lại khi lưu để phát hiện người khác đã sửa.
  host: z.string(), // Tên hoặc IP của SIEM.
  port: z.number().int().min(0).max(65535), // 0 khi chưa khai.
  min_severity: z.number().int().min(0).max(5), // Mức cảnh báo thấp nhất được gửi; 0 khi chưa khai.
  enabled: z.boolean(), // Đang bật gửi.
  ca: z.array(certificateSchema), // CA nội bộ; [] là dùng CA hệ thống.
  client_certificate: certificateSchema.nullable(), // null: không dùng chứng chỉ phía EDR.
  secret_readable: z.boolean(), // false: tệp khoá mất hay đổi, phải nạp lại.
});
export type SiemConfig = z.infer<typeof siemConfigSchema>;

// Thân trả về của PUT.
export const siemSavedSchema = z.object({ version: z.number().int().positive() });

// Thân trả về của POST …/siem/test.
export const siemTestSchema = z.object({
  written: z.boolean(), // Đã ghi lên kết nối; không nghĩa là SIEM đã đọc.
  code: z.string(), // Mã EDR-TEST-… để tìm trên SIEM; rỗng khi chưa ghi được.
  error_code: z.string(), // Mã lỗi nối; rỗng khi trọn vẹn.
});
export type SiemTestResult = z.infer<typeof siemTestSchema>;

// Giá trị của form. PEM chỉ được điền khi người dùng chọn nạp mới; khoá đã lưu không bao giờ quay về đây.
export const siemFormSchema = z.object({
  host: z.string().trim().min(1, "Nhập địa chỉ SIEM."),
  port: z.number("Cổng phải từ 1 đến 65535.").int("Cổng phải là số nguyên.")
    .min(1, "Cổng phải từ 1 đến 65535.").max(65535, "Cổng phải từ 1 đến 65535."),
  min_severity: z.number().int().min(2).max(5), // Chọn từ danh sách nên không có câu lỗi riêng.
  enabled: z.boolean(), // Công tắc Bật: có gửi cảnh báo tới đích này hay không.
  ca_mode: z.enum(["keep", "system", "custom"]), // Giữ CA đã lưu, dùng CA hệ thống, hay nạp CA nội bộ.
  ca_pem: z.string(), // Chỉ dùng khi ca_mode là custom.
  client_mode: z.enum(["keep", "none", "upload"]), // Giữ chứng chỉ đã lưu, không dùng, hay nạp mới.
  cert_pem: z.string(), // Chỉ dùng khi client_mode là upload.
  key_pem: z.string(), // Như trên.
}).superRefine((form, context) => {
  const issue = (path: string, message: string) => context.addIssue({ code: "custom", path: [path], message });
  if (form.ca_mode === "custom" && !form.ca_pem.trim()) issue("ca_pem", "Dán hoặc chọn tệp CA.");
  if (form.client_mode !== "upload") return;
  if (!form.cert_pem.trim()) issue("cert_pem", "Dán hoặc chọn tệp chứng chỉ.");
  if (!form.key_pem.trim()) {
    issue("key_pem", "Dán hoặc chọn tệp khoá.");
  } else if (!form.key_pem.includes("-----BEGIN ") || /[\u0000-\u0008\u000b\u000c\u000e-\u001f]/.test(form.key_pem)) {
    // Chọn nhầm tệp nhị phân (DER, PFX): chặn ở đây để lỗi hiện đúng ô thay vì "yêu cầu không hợp lệ".
    issue("key_pem", "Ô này phải là đúng một khoá riêng dạng PEM.");
  }
});
export type SiemForm = z.infer<typeof siemFormSchema>;

// Giá trị ban đầu của form từ cấu hình đã lưu. Chưa khai thì gợi ý cổng syslog TLS 6514 và mức Trung bình.
export function toSiemForm(config: SiemConfig): SiemForm {
  const saved = config.version > 0;
  return {
    host: config.host,
    port: saved ? config.port : 6514,
    min_severity: saved ? config.min_severity : 3,
    enabled: config.enabled, // Công tắc hiện đúng trạng thái đang lưu.
    ca_mode: config.ca.length > 0 ? "keep" : "system",
    ca_pem: "",
    client_mode: config.client_certificate ? "keep" : "none",
    cert_pem: "",
    key_pem: "",
  };
}

// Thân PUT. Trường muốn giữ nguyên thì không gửi: server hiểu vắng là giữ, chuỗi rỗng là bỏ.
export function toSaveBody(config: SiemConfig, form: SiemForm) {
  return {
    version: config.version, // Bản đang sửa; đã cũ thì server trả 409.
    host: form.host.trim(),
    port: form.port,
    min_severity: form.min_severity,
    enabled: form.enabled, // Trạng thái công tắc người dùng chọn; server ghi nhận mốc bật hoặc tắt.
    ...(form.ca_mode === "keep" ? {} : { ca_pem: form.ca_mode === "custom" ? form.ca_pem : "" }),
    ...(form.client_mode === "upload"
      ? { client_certificate: { remove: false, cert_pem: form.cert_pem, key_pem: form.key_pem } }
      : form.client_mode === "none" && config.client_certificate ? { client_certificate: { remove: true } } : {}),
  };
}

// Câu người dùng đọc cho từng mã lỗi kết nối (06.22 mục 4.3). Không hiện chuỗi lỗi gốc.
export const connectionErrorMessages: Readonly<Record<string, string>> = {
  DNS_FAILED: "Không phân giải được tên máy",
  ADDRESS_BLOCKED: "Địa chỉ bị chặn: loopback, link-local hoặc trỏ vào EDR Server",
  // Dịch vụ chưa tìm ra mạng nội bộ của EDR nên không nối đi đâu; lỗi ở phía máy chủ, không ở ô nào.
  POLICY_UNREADY: "Chưa nhận ra mạng nội bộ của EDR, chưa được nối ra ngoài",
  CONNECT_FAILED: "Không nối được (bị từ chối hoặc quá hạn 10 giây)",
  TLS_UNKNOWN_CA: "Chứng chỉ của máy chủ không do CA đã khai ký",
  TLS_HOSTNAME_MISMATCH: "Chứng chỉ của máy chủ không khớp tên máy đã khai",
  TLS_CERT_EXPIRED: "Chứng chỉ của máy chủ hết hạn hoặc chưa tới hạn",
  TLS_CERT_INVALID: "Chứng chỉ của máy chủ không hợp lệ",
  TLS_CLIENT_CERT_REQUIRED: "Máy chủ đòi chứng chỉ phía EDR",
  TLS_CLIENT_CERT_REJECTED: "Máy chủ không chấp nhận chứng chỉ phía EDR",
  TLS_HANDSHAKE_FAILED: "Bắt tay TLS thất bại",
  CONNECTION_LOST: "Kết nối bị đứt",
  PEER_NOT_CLOSING: "Máy chủ không đóng kết nối khi được yêu cầu, EDR sẽ gửi lại",
  SECRET_UNREADABLE: "Không mở được khoá đã lưu, hãy nạp lại",
};

// Câu cho kết quả của bản thử (06.22 mục 7.4). sent là dòng đã lên kết nối; câu nào cũng không nói SIEM đã
// đọc được, vì syslog không có lời xác nhận.
export function siemTestMessage({ written, code, error_code }: SiemTestResult): { sent: boolean; text: string } {
  if (written && !error_code) return { sent: true, text: `Đã gửi lên kết nối. Tìm mã ${code} trên SIEM.` };
  if (written && error_code === "PEER_NOT_CLOSING") {
    return {
      sent: true,
      text: `Đã gửi lên kết nối, nhưng SIEM không đóng kết nối khi được yêu cầu; EDR sẽ gửi lặp. Mã bản thử: ${code}.`,
    };
  }
  return { sent: false, text: connectionErrorMessages[error_code] ?? `Không gửi được (mã ${error_code})` };
}

// Tên trường của server → ô của form.
const siemFieldNames: Readonly<Record<string, keyof SiemForm>> = {
  host: "host",
  port: "port",
  min_severity: "min_severity",
  ca_pem: "ca_pem",
  client_certificate: "client_mode", // Lỗi của cả nhóm chứng chỉ, gồm SECRET_REQUIRED.
  "client_certificate.cert_pem": "cert_pem",
  "client_certificate.key_pem": "key_pem",
};

// Câu cho từng mã lỗi trường (contract.Field… ở server).
const siemFieldMessages: Readonly<Record<string, string>> = {
  REQUIRED: "Không được để trống.",
  INVALID: "Giá trị không hợp lệ.",
  OUT_OF_RANGE: "Giá trị ngoài miền cho phép.",
  TOO_LARGE: "Nội dung PEM dài quá 64 KiB.",
  NOT_CERTIFICATE: "Chỉ dán khối CERTIFICATE. Không dán khoá riêng hay chữ khác vào ô này.",
  NOT_CA: "Không có chứng chỉ CA nào trong nội dung này.",
  NOT_PRIVATE_KEY: "Ô này phải là đúng một khoá riêng dạng PEM.",
  KEY_ENCRYPTED: "Khoá riêng còn đặt mật khẩu. Nạp khoá đã bỏ mật khẩu.",
  KEY_MISMATCH: "Khoá không khớp với chứng chỉ.",
  CERTIFICATE_EXPIRED: "Chứng chỉ đã hết hạn hoặc chưa tới hạn dùng.",
  SECRET_REQUIRED: "Đã đổi địa chỉ, cổng hoặc CA: phải nạp lại chứng chỉ và khoá phía EDR.",
};

// Ô của form và câu lỗi cho một cặp (trường, mã) trong phản hồi 422; undefined khi form không có ô đó.
export function siemFieldError(field: string, code: string): { name: keyof SiemForm; message: string } | undefined {
  const name = siemFieldNames[field];
  if (!name) return undefined;
  let message = siemFieldMessages[code] ?? siemFieldMessages.INVALID;
  if (name === "port" && code === "OUT_OF_RANGE") message = "Cổng phải từ 1 đến 65535.";
  if (name === "host" && code === "INVALID") message = "Nhập tên máy hoặc địa chỉ IP, không kèm cổng hay https://.";
  return { name, message };
}
