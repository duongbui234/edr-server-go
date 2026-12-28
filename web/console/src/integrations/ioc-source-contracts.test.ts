import { describe, expect, it } from "vitest";
import { integrationsSchema } from "./contracts";
import {
  iocFieldError, iocFormSchema, iocRefusal, iocSourceErrorText, iocSourceSchema, iocStateLabels, iocTestSchema,
  iocTestSentences, toIocForm, toIocSaveBody,
  type IocSource,
} from "./ioc-source-contracts";

// Cấu hình một nguồn đúng như GET /api/v1/integrations/ioc-sources trả (internal/apigateway/integrations_ioc.go).
const source: IocSource = iocSourceSchema.parse({
  source_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", version: 3, name: "Nguồn thử",
  url: "https://taxii.lab/api/collections/91a7b528-80eb-42ed-a74d-c6fbd5a26116/", auth_kind: "basic", username: "edr",
  interval_seconds: 3600, validity_days: 90, severity_sha256: 4, severity_sha1: 4, severity_md5: 4, severity_ip: 3,
  max_iocs: 20000, ca: [], has_secret: true, secret_readable: true,
});

describe("tình trạng nguồn IoC", () => {
  // Một mục ioc_sources của GET /api/v1/integrations.
  const status = {
    source_id: source.source_id, name: "Nguồn thử", state: "enabled", last_ok_at: "2026-12-28T03:04:06Z",
    last_attempt_at: null, last_error_code: "", last_error_at: null, failing_since: null,
    indicators: 7, accepted: 5, in_list: 0, dropped: 0, skipped: [{ code: "IP_INTERNAL", count: 1 }], held: null,
  };
  const siem = {
    state: "not_configured", last_sent_at: null, last_error_code: "", last_error_at: null, down_since: null,
    pending_messages: 0, oldest_pending_at: null, updated_at: null, stale: false, gaps: [], resend: null,
  };

  it("đọc được cùng thân của trang Tích hợp và từ chối trạng thái lạ", () => {
    const body = { siem, smtp: null, ioc_sources: [status] };
    expect(integrationsSchema.parse(body).ioc_sources[0].accepted).toBe(5);
    expect(integrationsSchema.safeParse({ ...body, ioc_sources: [{ ...status, state: "unspecified" }] }).success).toBe(false);
    expect(integrationsSchema.safeParse({ siem, smtp: null }).success).toBe(false);
  });

  it("đọc được bản kéo chờ xác nhận, và đòi khoá held", () => {
    const held = { pull_id: source.source_id, current: 1191, would_remove: 1188, since: "2026-12-28T19:00:00Z" };
    const body = { siem, smtp: null, ioc_sources: [{ ...status, held }] };
    expect(integrationsSchema.parse(body).ioc_sources[0].held?.would_remove).toBe(1188);
    // Thiếu khoá held là API Gateway khác bản: không được hiểu thành "không có bản chờ".
    const { held: _, ...missing } = { ...status, held };
    expect(integrationsSchema.safeParse({ ...body, ioc_sources: [missing] }).success).toBe(false);
  });

  it("mỗi trạng thái một nhãn", () => {
    expect(new Set(Object.values(iocStateLabels)).size).toBe(4);
  });

  // Sai mật khẩu, không có collection và không phải TAXII 2.1 phải đọc ra ba câu khác nhau (tiêu chí ticket 21).
  it("mỗi mã lỗi đọc nguồn một câu", () => {
    const codes = [
      "TAXII_AUTH_FAILED", "TAXII_FORBIDDEN", "TAXII_COLLECTION_NOT_FOUND", "TAXII_NOT_SUPPORTED", "TAXII_REDIRECT",
      "TAXII_RATE_LIMITED", "TAXII_SERVER_ERROR", "TAXII_TOO_LARGE", "TAXII_PAGINATION", "TAXII_TIMEOUT",
      "SECRET_REQUIRED", "TLS_UNKNOWN_CA", "TLS_HOSTNAME_MISMATCH", "TLS_CERT_EXPIRED", "TLS_CERT_INVALID",
      "TLS_HANDSHAKE_FAILED", "ADDRESS_BLOCKED", "DNS_FAILED", "CONNECT_FAILED", "CONNECTION_LOST", "POLICY_UNREADY",
      // Mã của vòng kéo: giao cho Detection engine và ghi vào kho.
      "DETECTION_UNAVAILABLE", "DETECTION_REJECTED", "IOC_LIST_NAME_TAKEN", "IOC_SOURCE_DELETED", "STORE_REJECTED",
    ];
    const texts = codes.map(iocSourceErrorText);
    expect(new Set(texts).size).toBe(codes.length);
    for (const text of texts) expect(text).not.toMatch(/[A-Z]+_[A-Z]+/);
    expect(iocSourceErrorText("SOMETHING_NEW")).toBe("Lỗi đọc nguồn (mã SOMETHING_NEW)");
  });

  it("kết quả kéo thử nói số đọc, số nhận, số bỏ theo lý do và việc mới đọc một phần", () => {
    const out = iocTestSchema.parse({
      error_code: "", indicators: 7, accepted: 5, partial: true,
      skipped: [{ code: "IP_INTERNAL", count: 1 }, { code: "EXPIRED", count: 2 }],
      examples: [{ object_id: "indicator--1", code: "IP_INTERNAL" }],
    });
    const sentences = iocTestSentences(out);
    expect(sentences[0]).toBe("Đọc được 7 chỉ dấu, sẽ nhận 5 giá trị.");
    expect(sentences.join(" ")).toContain("đã hết hạn");
    expect(sentences.at(-1)).toBe("Mới đọc phần đầu của nguồn.");
  });
});

describe("form nguồn IoC", () => {
  it("form thêm mới lấy mặc định của bảng ioc_source", () => {
    expect(toIocForm()).toMatchObject({
      auth_kind: "none", ca_mode: "system", interval_minutes: 60, validity_days: 90, severity_sha256: 4,
      severity_ip: 3, max_iocs: 20000, secret: "",
    });
  });

  // Bí mật và CA muốn giữ thì không nằm trong thân: server hiểu trường vắng là giữ nguyên.
  it("sửa thì giữ bí mật và CA bằng cách không gửi, và gửi bản đang sửa", () => {
    const stored: IocSource = { ...source, ca: [{ subject: "CN=EDR Lab TAXII CA", not_after: null }] };
    expect(toIocForm(stored).ca_mode).toBe("keep");
    const body = toIocSaveBody(stored, toIocForm(stored));
    expect(body).toMatchObject({ version: 3, username: "edr", interval_seconds: 3600 });
    expect(body).not.toHaveProperty("secret");
    expect(body).not.toHaveProperty("ca_pem");
    expect(body).not.toHaveProperty("ca_mode");
    expect(body).not.toHaveProperty("interval_minutes");
  });

  it("thêm mới thì không gửi version; về CA hệ thống thì gửi ca_pem rỗng; bí mật gửi nguyên văn", () => {
    const body = toIocSaveBody(undefined, {
      ...toIocForm(), name: "  Nguồn mới  ", url: " https://taxii.lab/c/ ", auth_kind: "bearer", username: "thừa",
      secret: " tok en ", interval_minutes: 15,
    });
    expect(body).toMatchObject({
      name: "Nguồn mới", url: "https://taxii.lab/c/", username: "", secret: " tok en ", ca_pem: "", interval_seconds: 900,
    });
    expect(body).not.toHaveProperty("version");
  });

  it("không đăng nhập thì không gửi bí mật còn sót trong ô", () => {
    const body = toIocSaveBody(source, { ...toIocForm(source), auth_kind: "none", secret: "sót" });
    expect(body).not.toHaveProperty("secret");
    expect(body.username).toBe("");
  });

  it("chặn ô trống và số ngoài miền trước khi gửi", () => {
    const problems = iocFormSchema.safeParse({
      ...toIocForm(), auth_kind: "basic", ca_mode: "custom", interval_minutes: 14, validity_days: Number.NaN, max_iocs: 40001,
    });
    expect(problems.success).toBe(false);
    const fields = problems.error!.issues.map((issue) => issue.path[0]);
    expect(fields).toEqual(expect.arrayContaining(["name", "url", "interval_minutes", "validity_days", "max_iocs"]));
  });

  it("đổi lỗi trường và lý do từ chối của server thành câu", () => {
    expect(iocFieldError("interval_seconds", "OUT_OF_RANGE")?.name).toBe("interval_minutes");
    expect(iocFieldError("url", "ADDRESS_BLOCKED")?.message).toContain("bị chặn");
    expect(iocFieldError("secret", "SECRET_REQUIRED")?.message).toContain("nhập lại");
    expect(iocFieldError("không_có_ô", "INVALID")).toBeUndefined();
    expect(iocRefusal("IOC_SOURCE_NOT_TESTED")).toContain("kéo thử");
    expect(iocRefusal("SOMETHING_NEW")).toBeUndefined();
  });
});
