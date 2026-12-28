import { describe, expect, it } from "vitest";
import { integrationsSchema } from "./contracts";
import {
  portForMode, smtpConfigSchema, smtpErrorText, smtpFieldError, smtpFormSchema, smtpHeadline, smtpRefusal,
  smtpTestMessage, toSmtpForm, toSmtpSaveBody,
} from "./smtp-contracts";

// Khoá siem và smtp của GET /api/v1/integrations khi chưa ai khai gì, đúng như test tích hợp của API Gateway đòi
// (test/integration/integrationservice/rest_test.go).
const siem = {
  state: "not_configured", last_sent_at: null, last_error_code: "", last_error_at: null, down_since: null,
  pending_messages: 0, oldest_pending_at: null, updated_at: null, stale: false, gaps: [], resend: null,
};
const smtp = {
  state: "not_configured", last_success_at: null, last_error_code: "", last_error_at: null, failing_since: null,
  waiting_emails: 0, oldest_waiting_at: null, failed_24h: 0, stale: false, updated_at: null,
};

// Thẻ Email của một máy chủ đang gửi được; change ghi đè phần cần thử.
const card = (change: object) => integrationsSchema.parse({ siem, ioc_sources: [], smtp: { ...smtp, state: "connected", ...change } }).smtp!;

describe("tình trạng gửi email", () => {
  it("đọc được cả khi chưa khai và khi Integration Service bản cũ không có", () => {
    expect(integrationsSchema.parse({ siem, smtp, ioc_sources: [] }).smtp?.state).toBe("not_configured");
    expect(integrationsSchema.parse({ siem, smtp: null, ioc_sources: [] }).smtp).toBeNull();
  });

  it("từ chối tình trạng không biết", () => {
    expect(integrationsSchema.safeParse({ siem, ioc_sources: [], smtp: { ...smtp, state: "unspecified" } }).success).toBe(false);
  });

  // Dòng đầu thẻ theo bảng của 06.22 mục 26.
  it("nói đúng từng tình huống", () => {
    expect(smtpHeadline(card({ state: "not_configured" }))).toBe("Chưa khai máy chủ email");
    expect(smtpHeadline(card({ state: "disabled" }))).toBe("Đang tắt");
    expect(smtpHeadline(card({}))).toBe("Đang gửi được");
    expect(smtpHeadline(card({ state: "reconnecting" }))).toBe("Không gửi được");
    expect(smtpHeadline(card({ state: "secret_required" }))).toBe("Không mở được mật khẩu đã lưu, hãy nhập lại");
    expect(smtpHeadline(card({ stale: true }))).toBe("Không rõ tình trạng");
  });

  // Mỗi ca hỏng của ticket 12 có một câu riêng, không hiện mã thô.
  it("mỗi mã lỗi một câu", () => {
    const codes = [
      "STARTTLS_UNAVAILABLE", "TLS_UNKNOWN_CA", "TLS_HOSTNAME_MISMATCH", "TLS_CERT_EXPIRED", "ADDRESS_BLOCKED",
      "SMTP_GREETING_FAILED", "AUTH_UNSUPPORTED", "AUTH_FAILED", "SENDER_REJECTED", "SMTP_TEMPORARY", "RELAY_DENIED",
      "RECIPIENT_REJECTED", "MESSAGE_REJECTED", "CONNECTION_LOST", "SECRET_UNREADABLE", "DELIVERY_UNKNOWN",
    ];
    const texts = codes.map(smtpErrorText);
    expect(new Set(texts).size).toBe(codes.length);
    for (const text of texts) expect(text).not.toMatch(/[A-Z]+_[A-Z]+/);
    expect(smtpErrorText("SECRET_UNREADABLE")).toContain("mật khẩu"); // Không phải "khoá" như câu của SIEM.
    expect(smtpErrorText("SOMETHING_NEW")).toBe("Lỗi gửi (mã SOMETHING_NEW)");
  });

  it("kết quả gửi thử không nói thành công", () => {
    const accepted = smtpTestMessage({ accepted: true, code: "EDR-TEST-7K3Q9F2M", error_code: "" });
    expect(accepted).toEqual({ accepted: true, text: "Máy chủ đã nhận thư mã EDR-TEST-7K3Q9F2M, kiểm hộp thư." });
    expect(smtpTestMessage({ accepted: false, code: "", error_code: "RECIPIENT_REJECTED" }))
      .toEqual({ accepted: false, text: smtpErrorText("RECIPIENT_REJECTED") });
  });
});

// Thân GET /api/v1/integrations/smtp khi đã khai kèm CA nội bộ và mật khẩu.
const saved = smtpConfigSchema.parse({
  version: 3, host: "mail.example", port: 1587, tls_mode: "starttls",
  ca: [{ subject: "CN=Lab Mail CA", not_after: "2036-01-01T00:00:00.000Z" }],
  username: "edr", has_password: true, secret_readable: true, from_address: "edr@corp.example", enabled: true,
});
const unsaved = smtpConfigSchema.parse({
  version: 0, host: "", port: 0, tls_mode: "", ca: [], username: "", has_password: false, secret_readable: true,
  from_address: "", enabled: false,
});

describe("form máy chủ email", () => {
  it("chưa khai thì gợi ý STARTTLS cổng 587", () => {
    expect(toSmtpForm(unsaved)).toEqual({
      host: "", port: 587, tls_mode: "starttls", ca_mode: "system", ca_pem: "", username: "", password: "",
      from_address: "", enabled: false,
    });
  });

  it("đã khai thì hiện bản đang lưu, không bao giờ có mật khẩu", () => {
    expect(toSmtpForm(saved)).toMatchObject({ host: "mail.example", port: 1587, ca_mode: "keep", password: "", enabled: true });
  });

  it("đổi chế độ TLS thì gợi ý cổng, nhưng không đè cổng tự đặt", () => {
    expect(portForMode("implicit", 587)).toBe(465);
    expect(portForMode("starttls", 465)).toBe(587);
    expect(portForMode("implicit", Number.NaN)).toBe(465);
    expect(portForMode("implicit", 1025)).toBe(1025);
  });

  // Vắng là giữ: CA và mật khẩu đang lưu không gửi lại.
  it("chỉ gửi CA và mật khẩu khi người dùng đổi", () => {
    expect(toSmtpSaveBody(saved, toSmtpForm(saved))).toEqual({
      version: 3, host: "mail.example", port: 1587, tls_mode: "starttls", username: "edr",
      from_address: "edr@corp.example", enabled: true,
    });
    const changed = toSmtpSaveBody(saved, {
      ...toSmtpForm(saved), host: " mail2.example ", ca_mode: "system", password: " mật khẩu có cách ",
    });
    // Mật khẩu đi nguyên văn, không cắt khoảng trắng.
    expect(changed).toMatchObject({ host: "mail2.example", ca_pem: "", password: " mật khẩu có cách " });
  });

  it("chặn thứ trang tự biết là sai", () => {
    const form = { ...toSmtpForm(unsaved), host: "mail.example", from_address: "edr@corp.example" };
    expect(smtpFormSchema.safeParse(form).success).toBe(true);
    const paths = (change: object) => smtpFormSchema.safeParse({ ...form, ...change }).error?.issues.map((i) => i.path[0]);
    expect(paths({ host: " " })).toEqual(["host"]);
    expect(paths({ port: 70000 })).toEqual(["port"]);
    expect(paths({ from_address: "" })).toEqual(["from_address"]);
    expect(paths({ ca_mode: "custom" })).toEqual(["ca_pem"]);
    expect(paths({ password: "x" })).toEqual(["username"]); // Mật khẩu không có tên đăng nhập.
  });

  it("đổi lỗi của server thành câu ở đúng ô", () => {
    expect(smtpFieldError("password", "SECRET_REQUIRED")).toEqual({
      name: "password", message: "Đã đổi địa chỉ, cổng, CA hoặc tên đăng nhập: phải nhập lại mật khẩu.",
    });
    expect(smtpFieldError("from_address", "INVALID")?.message).toContain("địa chỉ email");
    expect(smtpFieldError("port", "OUT_OF_RANGE")?.message).toBe("Cổng phải từ 1 đến 65535.");
    expect(smtpFieldError("recipient", "INVALID")).toBeUndefined(); // Ô của form gửi thử.
    expect(smtpRefusal("CONSOLE_ORIGIN_REQUIRED")).toContain("EDR_API_GATEWAY_ORIGIN");
    expect(smtpRefusal("SMTP_NOT_CONFIGURED")).toContain("lưu cấu hình");
    expect(smtpRefusal("OTHER")).toBeUndefined();
  });
});
