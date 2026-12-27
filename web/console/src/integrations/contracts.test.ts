import { describe, expect, it } from "vitest";
import {
  connectionErrorMessages, integrationsSchema, siemConfigSchema, siemFieldError, siemFormSchema, siemStateLabels, siemTestMessage,
  toSaveBody, toSiemForm,
} from "./contracts";

// Thân GET /api/v1/integrations khi chưa ai khai SIEM, đúng như test tích hợp của API Gateway đòi
// (test/integration/integrationservice/rest_test.go). Hai bên chép cùng một chuỗi để lệch hợp đồng thì đỏ.
const notConfigured = JSON.parse('{"siem":{"state":"not_configured","last_sent_at":null,"last_error_code":"","last_error_at":null,'
  + '"pending_messages":0,"oldest_pending_at":null,"updated_at":null,"gaps":[],"resend":null}}') as { siem: object };

describe("hợp đồng tình trạng tích hợp", () => {
  it("đọc được thân khi chưa khai SIEM và gọi đúng tên", () => {
    const { siem } = integrationsSchema.parse(notConfigured);
    expect(siem.state).toBe("not_configured");
    expect(siemStateLabels[siem.state]).toBe("Chưa khai SIEM");
  });

  // Thân thiếu tình trạng hoặc có tình trạng lạ là lỗi, không được vẽ thành một thẻ trống.
  it("từ chối tình trạng không biết", () => {
    expect(integrationsSchema.safeParse({ siem: { ...notConfigured.siem, state: "unspecified" } }).success).toBe(false);
    expect(integrationsSchema.safeParse({}).success).toBe(false);
  });
});

// Thân GET /api/v1/integrations/siem khi đã khai kèm CA nội bộ và chứng chỉ phía EDR.
const saved = siemConfigSchema.parse({
  version: 3, host: "siem.example", port: 6514, min_severity: 4, enabled: false,
  ca: [{ subject: "CN=Lab Org CA", not_after: "2036-01-01T00:00:00.000Z" }],
  client_certificate: { subject: "CN=edr-client", not_after: "2028-01-01T00:00:00.000Z" }, secret_readable: true,
});

describe("cấu hình SIEM", () => {
  it("điền form từ cấu hình đã lưu, giữ nguyên CA và chứng chỉ, ô PEM để trống", () => {
    expect(toSiemForm(saved)).toEqual({
      host: "siem.example", port: 6514, min_severity: 4, enabled: false,
      ca_mode: "keep", ca_pem: "", client_mode: "keep", cert_pem: "", key_pem: "",
    });
  });

  it("chưa khai thì gợi ý cổng 6514, mức Trung bình, CA hệ thống", () => {
    const empty = siemConfigSchema.parse({
      version: 0, host: "", port: 0, min_severity: 0, enabled: false, ca: [], client_certificate: null, secret_readable: true,
    });
    expect(toSiemForm(empty)).toMatchObject({ port: 6514, min_severity: 3, ca_mode: "system", client_mode: "none" });
  });

  // Giữ nghĩa là không gửi trường đó: gửi chuỗi rỗng hay khối rỗng sẽ xoá thứ đã lưu.
  it("không gửi CA và chứng chỉ khi giữ nguyên", () => {
    const body = toSaveBody(saved, { ...toSiemForm(saved), host: " siem.example " });
    expect(body).toEqual({ version: 3, host: "siem.example", port: 6514, min_severity: 4, enabled: false });
  });

  // Công tắc là thứ người dùng chọn trên form, không phải giá trị đang lưu.
  it("gửi công tắc Bật đúng như trên form", () => {
    expect(toSaveBody(saved, { ...toSiemForm(saved), enabled: true })).toMatchObject({ enabled: true });
    expect(toSiemForm({ ...saved, enabled: true }).enabled).toBe(true);
  });

  it("gửi CA rỗng khi chuyển sang CA hệ thống, và lệnh bỏ khi bỏ chứng chỉ", () => {
    const body = toSaveBody(saved, { ...toSiemForm(saved), ca_mode: "system", client_mode: "none" });
    expect(body).toMatchObject({ ca_pem: "", client_certificate: { remove: true } });
  });

  it("gửi PEM mới khi thay CA và nạp chứng chỉ", () => {
    const body = toSaveBody(saved, {
      ...toSiemForm(saved), ca_mode: "custom", ca_pem: "CA", client_mode: "upload", cert_pem: "CERT", key_pem: "KEY",
    });
    expect(body).toMatchObject({ ca_pem: "CA", client_certificate: { remove: false, cert_pem: "CERT", key_pem: "KEY" } });
  });

  it("đòi nội dung cho ô đã chọn nạp, và không nhận tệp không phải PEM làm khoá", () => {
    const base = toSiemForm(saved);
    const paths = (value: object) => siemFormSchema.safeParse({ ...base, ...value }).error?.issues.map((issue) => issue.path[0]);
    expect(paths({})).toBeUndefined();
    expect(paths({ host: " ", port: Number.NaN })).toEqual(["host", "port"]);
    expect(paths({ ca_mode: "custom", client_mode: "upload" })).toEqual(["ca_pem", "cert_pem", "key_pem"]);
    expect(paths({ client_mode: "upload", cert_pem: "-----BEGIN CERTIFICATE-----", key_pem: "0\u0082\u0001" })).toEqual(["key_pem"]);
  });
});

describe("kết quả bản thử", () => {
  const code = "EDR-TEST-7K3Q9F2M";

  it("chỉ nói đã gửi lên kết nối", () => {
    expect(siemTestMessage({ written: true, code, error_code: "" }))
      .toEqual({ sent: true, text: `Đã gửi lên kết nối. Tìm mã ${code} trên SIEM.` });
  });

  it("nói EDR sẽ gửi lặp khi SIEM không đóng kết nối", () => {
    const { sent, text } = siemTestMessage({ written: true, code, error_code: "PEER_NOT_CLOSING" });
    expect(sent).toBe(true);
    expect(text).toContain("nhưng SIEM không đóng kết nối khi được yêu cầu; EDR sẽ gửi lặp.");
    expect(text).toContain(code);
  });

  it("đổi mã lỗi thành câu của 06.22 mục 4.3", () => {
    expect(siemTestMessage({ written: false, code: "", error_code: "TLS_CLIENT_CERT_REQUIRED" }))
      .toEqual({ sent: false, text: "Máy chủ đòi chứng chỉ phía EDR" });
    expect(siemTestMessage({ written: false, code: "", error_code: "MA_LA" }).text).toBe("Không gửi được (mã MA_LA)");
  });

  // Phiếu 05: từ chối kết nối phải nói rõ vì sao, ba lỗi chứng chỉ không được nói như nhau.
  it("mỗi lý do từ chối kết nối có một câu riêng", () => {
    const codes = ["ADDRESS_BLOCKED", "POLICY_UNREADY", "TLS_UNKNOWN_CA", "TLS_HOSTNAME_MISMATCH", "TLS_CERT_EXPIRED"];
    const texts = codes.map((error_code) => siemTestMessage({ written: false, code: "", error_code }).text);
    for (const text of texts) expect(text).not.toContain("mã ");
    expect(new Set(texts).size).toBe(codes.length);
  });

  // Phiếu 04: không chữ nào nói thành công hay SIEM đã nhận, vì EDR không biết được điều đó.
  it("không câu nào nói thành công hay SIEM đã nhận", () => {
    const texts = [...Object.values(connectionErrorMessages),
      siemTestMessage({ written: true, code, error_code: "" }).text,
      siemTestMessage({ written: true, code, error_code: "PEER_NOT_CLOSING" }).text];
    for (const text of texts) expect(text.toLowerCase()).not.toMatch(/thành công|đã nhận/);
  });
});

describe("lỗi trường của cấu hình SIEM", () => {
  it("đặt lỗi đúng ô của form", () => {
    expect(siemFieldError("client_certificate.key_pem", "KEY_ENCRYPTED"))
      .toEqual({ name: "key_pem", message: "Khoá riêng còn đặt mật khẩu. Nạp khoá đã bỏ mật khẩu." });
    expect(siemFieldError("client_certificate", "SECRET_REQUIRED"))
      .toEqual({ name: "client_mode", message: "Đã đổi địa chỉ, cổng hoặc CA: phải nạp lại chứng chỉ và khoá phía EDR." });
    expect(siemFieldError("port", "OUT_OF_RANGE")).toEqual({ name: "port", message: "Cổng phải từ 1 đến 65535." });
    expect(siemFieldError("truong_la", "INVALID")).toBeUndefined();
  });
});
