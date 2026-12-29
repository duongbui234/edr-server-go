import { describe, expect, it } from "vitest";
import {
  connectionErrorMessages, gapText, integrationsSchema, resendFieldError, resendFormSchema, resendRefusal, resendText,
  siemConfigSchema, siemFieldError, siemFormSchema, siemHeadline, siemStateLabels, siemTestMessage, toResendBody, toSaveBody, toSiemForm,
  type SiemGap, type SiemResend,
} from "./contracts";

// Thân GET /api/v1/integrations khi chưa ai khai SIEM, đúng như test tích hợp của API Gateway đòi
// (test/integration/integrationservice/rest_test.go). Hai bên chép cùng một chuỗi để lệch hợp đồng thì đỏ.
const notConfigured = JSON.parse('{"siem":{"state":"not_configured","last_sent_at":null,"last_error_code":"","last_error_at":null,'
  + '"down_since":null,"pending_messages":0,"oldest_pending_at":null,"updated_at":null,"stale":false,"gaps":[],"resend":null},'
  + '"smtp":{"state":"not_configured","last_success_at":null,"last_error_code":"","last_error_at":null,"failing_since":null,'
  + '"waiting_emails":0,"oldest_waiting_at":null,"failed_24h":0,"stale":false,"updated_at":null},"ioc_sources":[]}') as { siem: object; smtp: object };

describe("hợp đồng tình trạng tích hợp", () => {
  it("đọc được thân khi chưa khai SIEM và gọi đúng tên", () => {
    const { siem } = integrationsSchema.parse(notConfigured);
    expect(siem.state).toBe("not_configured");
    expect(siemStateLabels[siem.state]).toBe("Chưa khai SIEM");
  });

  // Thân thiếu tình trạng hoặc có tình trạng lạ là lỗi, không được vẽ thành một thẻ trống.
  it("từ chối tình trạng không biết", () => {
    expect(integrationsSchema.safeParse({ ...notConfigured, siem: { ...notConfigured.siem, state: "unspecified" } }).success).toBe(false);
    expect(integrationsSchema.safeParse({}).success).toBe(false);
  });
});

// Dòng đầu thẻ (phiếu 09): không được đọc là đang gửi bình thường khi cảnh báo có thể không tới SIEM.
describe("dòng đầu của thẻ SIEM", () => {
  // Một SIEM đang gửi và khoẻ; change ghi đè phần cần thử.
  const card = (change: object) => integrationsSchema.parse({ ...notConfigured, siem: {
    ...notConfigured.siem, state: "connected", updated_at: "2026-12-28T03:04:06Z", ...change,
  } }).siem;
  const since = "2026-12-28T03:00:00Z";

  it("đang khoẻ thì nói đang gửi", () => {
    expect(siemHeadline(card({}))).toBe("Đang gửi");
    // Lỗi cũ đã qua không đổi dòng đầu.
    expect(siemHeadline(card({ last_error_code: "CONNECTION_LOST", last_error_at: since }))).toBe("Đang gửi");
  });

  it("nối lại được mà chưa hết đợt hỏng thì chưa nói là đang gửi", () => {
    expect(siemHeadline(card({ down_since: since }))).toBe("Đã nối lại, chưa ổn định");
  });

  it("luồng kẹt thì không nói là lỗi đường nối", () => {
    for (const last_error_code of ["TOPIC_UNREADABLE", "SENDER_STALLED"]) {
      expect(siemHeadline(card({ state: "reconnecting", down_since: since, last_error_code }))).toBe("Không gửi được");
      expect(connectionErrorMessages[last_error_code]).toBeTruthy(); // Mã nào cũng có câu, không hiện mã thô.
    }
    expect(siemHeadline(card({ state: "reconnecting", down_since: since, last_error_code: "CONNECT_FAILED" }))).toBe("Không nối được");
  });

  it("số liệu cũ thì nói không rõ, dù lần ghi cuối là đang gửi", () => {
    expect(siemHeadline(card({ stale: true }))).toBe("Không rõ tình trạng");
    expect(siemHeadline(card({ stale: true, state: "reconnecting", down_since: since }))).toBe("Không rõ tình trạng");
  });

  it("đang tắt hay chưa khai giữ nguyên tên", () => {
    expect(siemHeadline(card({ state: "disabled" }))).toBe("Đang tắt");
    expect(siemHeadline(card({ state: "not_configured" }))).toBe("Chưa khai SIEM");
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

// Mốc giờ giữ nguyên chuỗi của server để câu mong đợi đọc được; trang truyền hàm định dạng của trình duyệt.
const raw = (value: string) => value;

const gap: SiemGap = {
  id: "0b5f3c7e-6a43-4d55-9a55-2a9b8f6f7a11", from: "2026-12-28T01:00:00Z", to: "2026-12-28T02:00:00Z",
  resent: false, lost: false,
};

const resend: SiemResend = {
  id: "3f0d5a1e-9f0c-4d8a-9c41-6b7a3f2c1d90", state: "running", from: "2026-12-28T01:00:00Z", to: "2026-12-28T02:00:00Z",
  sent_count: 120, sent_until: "2026-12-28T01:30:00Z", error_code: "",
};

describe("khoảng chưa gửi", () => {
  // Đúng hai câu của 06.22 mục 11, và chỉ khoảng đã đóng, chưa mất, chưa gửi lại mới có nút "Gửi lại".
  it("nói khoảng nào chưa gửi, khoảng nào đã mất", () => {
    expect(gapText(gap, raw)).toEqual({ text: "Chưa gửi: từ 2026-12-28T01:00:00Z đến 2026-12-28T02:00:00Z", resendable: true });
    expect(gapText({ ...gap, lost: true }, raw)).toEqual({
      text: "Đã mất: từ 2026-12-28T01:00:00Z đến 2026-12-28T02:00:00Z, quá hạn lưu, không gửi lại được", resendable: false,
    });
    expect(gapText({ ...gap, to: null }, raw)).toEqual({ text: "Chưa gửi: từ 2026-12-28T01:00:00Z, SIEM đang tắt", resendable: false });
    expect(gapText({ ...gap, resent: true }, raw)).toEqual({
      text: "Đã gửi lại: từ 2026-12-28T01:00:00Z đến 2026-12-28T02:00:00Z", resendable: false,
    });
    // Khoảng đã mất thắng "đã gửi lại": mất là điều người dùng phải biết.
    expect(gapText({ ...gap, resent: true, lost: true }, raw).text).toMatch(/^Đã mất/);
  });
});

describe("tiến độ gửi lại", () => {
  const range = "2026-12-28T01:00:00Z – 2026-12-28T02:00:00Z";

  it("nói đã gửi bao nhiêu dòng và tới lúc nào khi đang chạy", () => {
    expect(resendText(resend, raw)).toBe(`Đang gửi lại khoảng ${range}, đã gửi 120 dòng, tới 2026-12-28T01:30:00Z.`);
    expect(resendText({ ...resend, sent_count: 0, sent_until: null, error_code: "CONNECT_FAILED" }, raw))
      .toBe(`Đang gửi lại khoảng ${range}, đã gửi 0 dòng. Đang thử lại: Không nối được (bị từ chối hoặc quá hạn 10 giây).`);
  });

  it("chỉ nói xong khi server nói done", () => {
    expect(resendText({ ...resend, state: "done" }, raw)).toBe(`Đã gửi lại xong khoảng ${range}: 120 dòng đã lên kết nối.`);
    expect(resendText({ ...resend, state: "done", sent_count: 0 }, raw))
      .toBe(`Đã gửi lại xong khoảng ${range}: không có cảnh báo nào từ mức tối thiểu đang đặt.`);
  });

  // Huỷ và hỏng không bao giờ được đọc như đã xong.
  it("nói vì sao bị huỷ hay không xong", () => {
    const cases: [Partial<SiemResend>, string][] = [
      [{ state: "cancelled" }, `Đã huỷ lần gửi lại khoảng ${range}, sau 120 dòng.`],
      [{ state: "cancelled", error_code: "SIEM_DISABLED" }, `Đã huỷ lần gửi lại khoảng ${range} vì SIEM bị tắt, sau 120 dòng.`],
      [{ state: "cancelled", error_code: "DESTINATION_CHANGED" }, `Đã huỷ lần gửi lại khoảng ${range} vì đích SIEM đã đổi, sau 120 dòng.`],
      [{ state: "failed", error_code: "RANGE_EXPIRED" },
        `Không gửi lại được hết khoảng ${range}: một phần bản ghi của khoảng đã bị xoá theo hạn lưu. Đã gửi 120 dòng.`],
      [{ state: "failed", error_code: "MA_LA" }, `Không gửi lại được hết khoảng ${range}: mã MA_LA. Đã gửi 120 dòng.`],
    ];
    for (const [change, text] of cases) {
      expect(resendText({ ...resend, ...change }, raw)).toBe(text);
      expect(text).not.toMatch(/xong|thành công|đã nhận/);
    }
  });

  it("đổi lời từ chối của server thành câu", () => {
    expect(resendRefusal("SIEM_DISABLED")).toBe("SIEM đang tắt. Hãy bật rồi gửi lại.");
    expect(resendRefusal("SIEM_RESEND_RUNNING")).toBe("Đang có một lần gửi lại. Hãy chờ nó xong hoặc huỷ nó.");
    expect(resendRefusal("SIEM_RESEND_NOT_RUNNING")).toBe("Lần gửi lại này đã kết thúc.");
    expect(resendRefusal("MA_LA")).toBeUndefined();
  });
});

describe("form gửi lại theo khoảng giờ", () => {
  it("đòi đủ hai mốc và Đến sau Từ", () => {
    const paths = (value: { from: string; to: string }) => resendFormSchema.safeParse(value).error?.issues.map((issue) => issue.path[0]);
    expect(paths({ from: "2026-12-28T01:00", to: "2026-12-28T02:00" })).toBeUndefined();
    expect(paths({ from: "", to: "" })).toEqual(["from", "to"]);
    expect(paths({ from: "2026-12-28T02:00", to: "2026-12-28T02:00" })).toEqual(["to"]);
  });

  // Ô datetime-local cho giờ của trình duyệt; API nhận UTC, mịn tới mili giây.
  it("gửi hai mốc theo UTC", () => {
    expect(toResendBody({ from: "2026-12-28T01:00", to: "2026-12-28T02:00:00.500" })).toEqual({
      from: new Date("2026-12-28T01:00").toISOString(), to: new Date("2026-12-28T02:00:00.500").toISOString(),
    });
  });

  it("đặt lỗi 422 đúng ô", () => {
    expect(resendFieldError("from", "OUT_OF_RANGE"))
      .toEqual({ name: "from", message: "Mốc này phải nằm trong 7 ngày gần nhất." });
    expect(resendFieldError("to", "INVALID")).toEqual({ name: "to", message: "Phải sau mốc Từ." });
    expect(resendFieldError("from", "INVALID")).toEqual({ name: "from", message: "Giá trị không hợp lệ." });
    expect(resendFieldError("to", "REQUIRED")).toEqual({ name: "to", message: "Không được để trống." });
    expect(resendFieldError("gap_id", "INVALID")).toBeUndefined();
  });
});
