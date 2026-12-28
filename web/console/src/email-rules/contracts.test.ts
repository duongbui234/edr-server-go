import { describe, expect, test } from "vitest";
import {
  emailRuleFormSchema, recipientsProblem, ruleBanners, ruleFieldError, smtpStateSchema, toRuleBody, toRuleForm, type EmailRuleList,
} from "./contracts";

const addresses = (n: number) => Array.from({ length: n }, (_, i) => `nguoi${i + 1}@example.test`).join("\n");

describe("ô địa chỉ", () => {
  test("nhận 20 địa chỉ, bỏ qua dòng trống và địa chỉ trùng", () => {
    expect(recipientsProblem(`${addresses(20)}\n\nNGUOI1@example.test`)).toBeUndefined();
  });
  test("báo địa chỉ thứ 21 kèm số dòng", () => {
    expect(recipientsProblem(addresses(21))).toBe("Tối đa 20 địa chỉ; dòng 21 là địa chỉ thứ 21.");
  });
  test.each(["khong-phai-dia-chi", "Tên <a@example.test>", "a@example.test, b@example.test", "á@example.test"])(
    "báo đúng dòng khi có %s", (bad) => {
      expect(recipientsProblem(`a@example.test\n\n${bad}`)).toBe("Dòng 3 không phải địa chỉ email hợp lệ.");
    });
  test("đòi ít nhất một địa chỉ", () => {
    expect(recipientsProblem(" \n\n")).toBe("Nhập ít nhất một địa chỉ.");
  });
});

test("quy tắc mới gửi mức Nghiêm trọng của cả bốn nguồn, gom 5 phút, đang bật", () => {
  expect(toRuleForm()).toMatchObject({
    min_severity: 5, group_id: "", sources: ["rule", "ioc", "endpoint", "system"], digest_minutes: 5, enabled: true,
  });
  expect(emailRuleFormSchema.safeParse(toRuleForm()).success).toBe(false); // Còn thiếu tên và địa chỉ.
});

test("thân gửi lên giữ nguyên từng dòng địa chỉ, để lỗi của API chỉ đúng dòng", () => {
  const body = toRuleBody({ ...toRuleForm(), name: "  Trực đêm  ", recipients: "a@example.test\n\nb@example.test" });
  expect(body.name).toBe("Trực đêm");
  expect(body.recipients).toEqual(["a@example.test", "", "b@example.test"]);
  expect(ruleFieldError("recipients.2", "INVALID")).toEqual({
    name: "recipients", message: "Dòng 3 không phải địa chỉ email hợp lệ.",
  });
  expect(ruleFieldError("la", "INVALID")).toBeUndefined();
});

describe("banner", () => {
  const now = Date.parse("2026-12-28T10:00:00Z");
  const list: EmailRuleList = {
    rules: [], max_rules: 100, pending_matches: 0, oldest_pending_at: null, group_synced_at: null,
    changes_pending: false, undelivered_matches: 0, unevaluated_alerts: 0,
  };
  const keys = (change: Partial<EmailRuleList>, smtp?: string, pendingSince?: number) =>
    ruleBanners({ ...list, ...change }, smtp, pendingSince, now, (value) => value).map((banner) => banner.key);

  test("không nói gì khi mọi thứ đang chạy", () => {
    expect(keys({}, "connected")).toEqual([]);
    expect(keys({})).toEqual([]); // Chưa biết tình trạng máy chủ email thì không đoán.
  });
  test("nói máy chủ email chưa khai hoặc đang tắt", () => {
    expect(keys({}, "not_configured")).toEqual(["smtp"]);
    expect(keys({}, "disabled")).toEqual(["smtp"]);
  });
  test("đọc được phản hồi khi API Gateway trả smtp là null", () => {
    expect(smtpStateSchema.parse({ siem: null, smtp: null }).smtp).toBeNull(); // Integration Service bản cũ.
    expect(smtpStateSchema.parse({ siem: null }).smtp).toBeUndefined(); // API Gateway bản cũ.
  });
  test("chỉ nói phần chờ cũ hơn một phút", () => {
    expect(keys({ pending_matches: 3, oldest_pending_at: "2026-12-28T09:59:30Z" })).toEqual([]);
    expect(keys({ pending_matches: 3, oldest_pending_at: "2026-12-28T09:58:00Z" })).toEqual(["pending"]);
  });
  test("chỉ nói thay đổi chưa tới bên gửi sau một phút", () => {
    expect(keys({ changes_pending: true }, undefined, now - 30_000)).toEqual([]);
    expect(keys({ changes_pending: true }, undefined, now - 60_000)).toEqual(["changes"]);
    expect(keys({ changes_pending: false }, undefined, now - 600_000)).toEqual([]);
    const rule = {
      rule_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", name: "a", min_severity: 5, group_id: "", sources: ["rule"],
      recipients: ["a@example.test"], digest_minutes: 5, enabled: true, revision: 1, group_name: "", group_deleted: false,
      updated_at: "2026-12-28T09:00:00Z",
    };
    expect(keys({ changes_pending: true, rules: [rule] })).toEqual(["changes"]); // Vừa mở trang, đã lưu từ lâu.
  });
  test("nói cây nhóm đã cũ khi có quy tắc theo nhóm đang bật", () => {
    const grouped = {
      rule_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", name: "a", min_severity: 5,
      group_id: "7d1c9a52-4a2f-4c5e-9a3b-1f6b5c7d8e90", sources: ["rule"], recipients: ["a@example.test"],
      digest_minutes: 5, enabled: true, revision: 1, group_name: "Kế toán", group_deleted: false,
      updated_at: "2026-12-28T09:00:00Z",
    };
    const old = "2026-12-28T09:58:00Z";
    expect(keys({ rules: [grouped], group_synced_at: "2026-12-28T09:59:30Z" })).toEqual([]);
    expect(keys({ rules: [grouped], group_synced_at: old })).toEqual(["groups"]);
    expect(keys({ rules: [grouped] })).toEqual(["groups"]); // Chưa chép được lần nào.
    // Không quy tắc nào đang dùng cây nhóm thì cây cũ không làm hỏng gì.
    expect(keys({ rules: [{ ...grouped, enabled: false }], group_synced_at: old })).toEqual([]);
    expect(keys({ rules: [{ ...grouped, group_id: "", group_name: "" }], group_synced_at: old })).toEqual([]);
  });
  test("tính tuổi mốc của máy chủ theo giờ máy chủ, không theo đồng hồ trình duyệt", () => {
    // Máy chủ chậm hơn trình duyệt một giờ: mốc vừa ghi không bị coi là cũ.
    const slow = { server_time: "2026-12-28T09:00:00Z", pending_matches: 3, oldest_pending_at: "2026-12-28T08:59:30Z" };
    expect(keys(slow)).toEqual([]);
    expect(keys({ ...slow, oldest_pending_at: "2026-12-28T08:58:00Z" })).toEqual(["pending"]);
    // Máy chủ nhanh hơn trình duyệt: mốc cũ vẫn bị thấy là cũ.
    const fast = { server_time: "2026-12-28T11:00:00Z", pending_matches: 1, oldest_pending_at: "2026-12-28T10:58:00Z" };
    expect(keys(fast)).toEqual(["pending"]);
  });
  test("nói cảnh báo không chuyển đi được và chưa xét được", () => {
    expect(keys({ undelivered_matches: 1, unevaluated_alerts: 2 })).toEqual(["undelivered", "unevaluated"]);
  });
});
