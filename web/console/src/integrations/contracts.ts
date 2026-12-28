import { z } from "zod";

// Khuôn của GET /api/v1/integrations (06.22 mục 9.2). API Gateway dựng thân ở internal/apigateway/integrations.go;
// đổi bên nào phải đổi bên kia.

// Năm tình trạng của kết nối SIEM và của gửi email, đúng tên mà integrationservicecontract.StateName trả về.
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
  state: z.enum(["running", "done", "cancelled", "failed"]), // Giá trị lạ làm cả phản hồi thành lỗi, như state của SIEM.
  from: time, // Đầu khoảng gửi lại.
  to: time, // Cuối khoảng gửi lại.
  sent_count: z.number().int().nonnegative(), // Số dòng đã gửi.
  sent_until: time, // Đã gửi tới bản tin lúc nào.
  error_code: z.string(), // Vì sao huỷ hoặc hỏng; rỗng khi không có.
});

// Tình trạng gửi email (06.22 mục 26). API Gateway dựng ở internal/apigateway/integrations_smtp.go.
const smtpStatusSchema = z.object({
  state: z.enum(siemStates), // Cùng bộ tên với SIEM; giá trị lạ làm cả phản hồi thành lỗi.
  last_success_at: time, // Lần gần nhất máy chủ thư nhận một thư.
  last_error_code: z.string(), // Mã ở 06.22 mục 21.2; rỗng khi chưa lỗi lần nào.
  last_error_at: time, // Giờ của lỗi trên.
  failing_since: time, // Gửi hỏng từ lúc nào; null khi đang khoẻ.
  waiting_emails: z.number().int().nonnegative(), // Thư đang chờ gửi.
  oldest_waiting_at: time, // Thư chờ cũ nhất.
  failed_24h: z.number().int().nonnegative(), // Thư "không gửi được" trong 24 giờ.
  stale: z.boolean(), // Vòng theo dõi không còn ghi nhịp: các số trên đã cũ.
  updated_at: time, // Giờ của các số trên; null khi chưa khai.
});

// Số bị bỏ vì một lý do (06.17 mục 18.2, hoặc EXPIRED).
export const iocSkippedSchema = z.object({ code: z.string(), count: z.number().int().nonnegative() });

// Bản kéo đang chờ xác nhận (06.22 mục 39.5): nguồn trả về bản làm mất quá nửa danh sách.
const iocHeldSchema = z.object({
  pull_id: z.uuid(), // Gửi lại khi áp hay bỏ, để không trả lời nhầm bản khác.
  current: z.number().int().nonnegative(), // Giá trị đang được đối chiếu lúc bị giữ.
  would_remove: z.number().int().nonnegative(), // Số sẽ mất nếu áp.
  since: time, // Bắt đầu chờ lúc nào.
});

// Tình trạng một nguồn IoC (06.22 mục 42). API Gateway dựng ở internal/apigateway/integrations_ioc.go.
const iocSourceStatusSchema = z.object({
  source_id: z.uuid(), // Nối với cấu hình của nguồn.
  name: z.string(),
  state: z.enum(["declared", "tested", "enabled", "disabled"]),
  last_ok_at: time, // Lần gần nhất bộ phát hiện đã nhận.
  last_attempt_at: time, // Lần kéo gần nhất.
  last_error_code: z.string(), // Mã ở 06.22 mục 37.5; rỗng khi lượt gần nhất ổn.
  last_error_at: time,
  failing_since: time, // null khi đang khoẻ.
  indicators: z.number().int().nonnegative(), // Chỉ dấu nguồn đang có.
  accepted: z.number().int().nonnegative(), // Giá trị còn hạn đã nhận.
  in_list: z.number().int().nonnegative(), // Đang trong danh sách.
  dropped: z.number().int().nonnegative(), // Bỏ vì trần.
  skipped: z.array(iocSkippedSchema), // Bỏ qua theo lý do.
  held: iocHeldSchema.nullable(), // null khi không có bản chờ.
});
export type IocSourceStatus = z.infer<typeof iocSourceStatusSchema>;

// Toàn bộ phản hồi: mỗi loại kết nối ra ngoài một khoá. Không có địa chỉ hay cấu hình nào, vì cả ba vai trò đọc được.
export const integrationsSchema = z.object({
  siem: z.object({
    state: z.enum(siemStates), // Tình trạng kết nối; giá trị lạ làm cả phản hồi thành lỗi.
    last_sent_at: time, // Lần gần nhất ghi được lên kết nối.
    last_error_code: z.string(), // Mã lỗi kết nối; rỗng khi chưa lỗi lần nào.
    last_error_at: time, // Giờ của lỗi trên.
    down_since: time, // Việc gửi hỏng từ lúc nào; null khi đang ổn hoặc SIEM tắt.
    pending_messages: z.number().int().nonnegative(), // Bản tin cảnh báo chưa gửi.
    oldest_pending_at: time, // Tuổi của phần chờ.
    updated_at: time, // Các số trên cập nhật lúc nào; null khi chưa có luồng gửi.
    stale: z.boolean(), // Server thấy luồng gửi không còn ghi nhịp: tình trạng và số liệu đã cũ.
    gaps: z.array(gapSchema), // Khoảng chưa gửi; [] khi không có.
    resend: resendSchema.nullable(), // null khi chưa gửi lại lần nào.
  }),
  smtp: smtpStatusSchema.nullable(), // null: Integration Service bản cũ hơn, chưa có gửi email.
  ioc_sources: z.array(iocSourceStatusSchema), // Theo tên; [] khi chưa khai nguồn nào.
});
export type SiemStatus = z.infer<typeof integrationsSchema>["siem"]; // Thứ thẻ tình trạng vẽ.
export type SmtpStatus = z.infer<typeof smtpStatusSchema>; // Thứ thẻ Email vẽ.
export type SiemGap = z.infer<typeof gapSchema>; // Một dòng của danh sách khoảng chưa gửi.
export type SiemResend = z.infer<typeof resendSchema>; // Lần gửi lại gần nhất.

// Mã server đặt khi luồng gửi không tiến được mà không phải do đường nối (06.22 mục 8): tiêu đề "Không nối
// được" sẽ chỉ người đọc đi tìm lỗi sai chỗ.
const stuckCodes: ReadonlySet<string> = new Set(["TOPIC_UNREADABLE", "SENDER_STALLED"]);

// Dòng đầu của thẻ SIEM. Nó không được đọc là đang gửi bình thường khi cảnh báo có thể không tới SIEM: số
// liệu cũ thì không biết gì về hiện tại, còn nối lại được giữa một đợt hỏng thì chưa có gì xác nhận SIEM đã
// đọc (server chỉ xoá down_since sau lần đóng sạch và 5 phút nối liền).
export function siemHeadline(siem: SiemStatus): string {
  if (siem.stale) return "Không rõ tình trạng";
  if (siem.state === "reconnecting" && stuckCodes.has(siem.last_error_code)) return "Không gửi được";
  if (siem.state === "connected" && siem.down_since) return "Đã nối lại, chưa ổn định";
  return siemStateLabels[siem.state];
}

// ---------------------------------------------------------------------------------------------------
// Cấu hình đích SIEM và bản thử (06.22 mục 9.2 và 11). Chỉ Administrator gọi được. API Gateway dựng thân ở
// internal/apigateway/integrations_siem.go; đổi bên nào phải đổi bên kia.

// Trần của một ô PEM, bằng contract.MaxPEM ở server: tệp lớn hơn thì không đọc.
export const maxPEMBytes = 64 * 1024;

// Một chứng chỉ đã lưu: đủ để người dùng nhận ra, không có nội dung.
export const certificateSchema = z.object({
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
  // Hai mã của vòng theo dõi: đường nối có thể vẫn mở mà cảnh báo không đi.
  TOPIC_UNREADABLE: "Không đọc được hàng đợi cảnh báo",
  SENDER_STALLED: "Luồng gửi bị kẹt, cảnh báo chưa tới SIEM",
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

// ---------------------------------------------------------------------------------------------------
// Khoảng chưa gửi và gửi lại bằng tay (06.22 mục 6.4 và 11). Không câu nào ở đây nói SIEM đã nhận: syslog không
// có lời xác nhận, EDR chỉ biết dòng đã lên kết nối và SIEM đóng kết nối được.

// Câu cho một khoảng và khoảng đó có nút "Gửi lại" hay không. format đổi mốc của server thành chữ theo múi giờ
// trình duyệt. from, to vắng (không xảy ra với khoảng đã đóng) hiện là "không rõ".
export function gapText({ from, to, resent, lost }: SiemGap, format: (value: string) => string) {
  const at = (value: string | null) => value ? format(value) : "không rõ";
  const span = `từ ${at(from)} đến ${at(to)}`;
  // Đã mất xét trước: bản ghi không còn thì không gì khác đáng nói hơn.
  if (lost) return { text: `Đã mất: ${span}, quá hạn lưu, không gửi lại được`, resendable: false };
  if (!to) return { text: `Chưa gửi: từ ${at(from)}, SIEM đang tắt`, resendable: false }; // Khoảng còn mở.
  if (resent) return { text: `Đã gửi lại: ${span}`, resendable: false };
  return { text: `Chưa gửi: ${span}`, resendable: true };
}

// Vì sao một lần gửi lại bị huỷ hay không xong (error_code ở 06.22 mục 9.1).
const resendReasons: Readonly<Record<string, string>> = {
  SIEM_DISABLED: "SIEM bị tắt",
  DESTINATION_CHANGED: "đích SIEM đã đổi",
  RANGE_EXPIRED: "một phần bản ghi của khoảng đã bị xoá theo hạn lưu",
};

// Lần gửi lại gần nhất thành một câu. Chỉ state done mới được đọc là xong. format như ở gapText.
export function resendText(resend: SiemResend, format: (value: string) => string): string {
  const { state, from, to, sent_count: count, sent_until: until, error_code: code } = resend;
  const at = (value: string | null) => value ? format(value) : "không rõ";
  const range = `${at(from)} – ${at(to)}`;
  switch (state) {
    case "running": {
      const progress = `Đang gửi lại khoảng ${range}, đã gửi ${count} dòng${until ? `, tới ${format(until)}` : ""}.`;
      // Đang chạy mà có mã lỗi thì đó là lỗi của lần nối gần nhất, dịch vụ còn đang thử lại.
      return code ? `${progress} Đang thử lại: ${connectionErrorMessages[code] ?? `lỗi kết nối (mã ${code})`}.` : progress;
    }
    case "done":
      return count === 0
        ? `Đã gửi lại xong khoảng ${range}: không có cảnh báo nào từ mức tối thiểu đang đặt.`
        : `Đã gửi lại xong khoảng ${range}: ${count} dòng đã lên kết nối.`;
    case "cancelled": {
      const reason = code ? ` vì ${resendReasons[code] ?? `mã ${code}`}` : ""; // Không mã: Administrator bấm Huỷ.
      return `Đã huỷ lần gửi lại khoảng ${range}${reason}, sau ${count} dòng.`;
    }
    case "failed":
      return `Không gửi lại được hết khoảng ${range}: ${resendReasons[code] ?? `mã ${code}`}. Đã gửi ${count} dòng.`;
  }
}

// Câu cho lý do server từ chối tạo hay huỷ (HTTP 409); undefined khi không phải một trong các lý do đó.
export function resendRefusal(code: string): string | undefined {
  return ({
    SIEM_DISABLED: "SIEM đang tắt. Hãy bật rồi gửi lại.",
    SIEM_RESEND_RUNNING: "Đang có một lần gửi lại. Hãy chờ nó xong hoặc huỷ nó.",
    SIEM_RESEND_NOT_RUNNING: "Lần gửi lại này đã kết thúc.",
  } as Readonly<Record<string, string>>)[code];
}

// Thân trả về 202 của POST …/siem/resends.
export const resendCreatedSchema = z.object({ id: z.string() });

// Form gửi lại theo khoảng giờ: giá trị của hai ô datetime-local. Hạn 7 ngày do server kiểm, vì so với đồng hồ
// trình duyệt thì máy lệch giờ sẽ bị chặn oan.
export const resendFormSchema = z.object({
  from: z.string().min(1, "Không được để trống."), // Đầu khoảng, giờ của trình duyệt.
  to: z.string().min(1, "Không được để trống."), // Cuối khoảng, giờ của trình duyệt.
}).refine((form) => !form.from || !form.to || new Date(form.from) < new Date(form.to), {
  path: ["to"], message: "Phải sau mốc Từ.",
});
export type ResendForm = z.infer<typeof resendFormSchema>;

// Thân POST theo khoảng giờ. toISOString đổi giờ trình duyệt sang UTC, mịn tới mili giây như API đòi.
export function toResendBody(form: ResendForm) {
  return { from: new Date(form.from).toISOString(), to: new Date(form.to).toISOString() };
}

// Ô của form và câu lỗi cho một cặp (trường, mã) trong phản hồi 422; undefined khi form không có ô đó.
export function resendFieldError(field: string, code: string): { name: keyof ResendForm; message: string } | undefined {
  if (field !== "from" && field !== "to") return undefined;
  let message = code === "REQUIRED" ? "Không được để trống." : "Giá trị không hợp lệ.";
  if (code === "OUT_OF_RANGE") message = "Mốc này phải nằm trong 7 ngày gần nhất."; // Quá hạn lưu, hoặc cả khoảng ở tương lai.
  if (field === "to" && code === "INVALID") message = "Phải sau mốc Từ.";
  return { name: field, message };
}
