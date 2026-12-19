import { describe, expect, it } from "vitest";
import { cidrLines, policyFormSchema, toPolicyForm, toSecurityPolicy } from "./policy";
import type { SecurityPolicy } from "./policy";

// Cấu hình mặc định của lab (06.23 mục 3).
const lab: SecurityPolicy = {
  version: 3,
  min_password_length: 12,
  require_uppercase: false,
  require_lowercase: false,
  require_digit: true,
  require_special_character: false,
  max_password_age_days: 0,
  password_history_count: 0,
  failed_login_limit: 5,
  temporary_lock_seconds: 900,
  max_concurrent_sessions: 3,
  idle_timeout_seconds: 1800,
  absolute_timeout_seconds: 43200,
  allowed_admin_cidrs: ["127.0.0.1/32", "172.30.243.1/32"],
};

describe("biểu mẫu cấu hình bảo mật", () => {
  it("đổi giây sang phút khi hiển thị và trả lại nguyên cấu hình khi gửi", () => {
    const form = toPolicyForm(lab);
    expect(form.temporary_lock_minutes).toBe(15);
    expect(form.idle_timeout_minutes).toBe(30);
    expect(form.absolute_timeout_minutes).toBe(720);
    expect(form.allowed_admin_cidrs).toBe("127.0.0.1/32\n172.30.243.1/32");
    expect(toSecurityPolicy(lab.version, policyFormSchema.parse(form))).toEqual(lab);
  });

  it("bỏ dòng trống và khoảng trắng trong danh sách CIDR", () => {
    expect(cidrLines("  10.0.0.0/8 \n\n::1/128\n")).toEqual(["10.0.0.0/8", "::1/128"]);
  });

  it("từ chối giá trị ngoài giới hạn IAM và danh sách IP rỗng", () => {
    const form = toPolicyForm(lab);
    expect(policyFormSchema.safeParse({ ...form, min_password_length: 11 }).success).toBe(false);
    expect(policyFormSchema.safeParse({ ...form, failed_login_limit: 0 }).success).toBe(false);
    expect(policyFormSchema.safeParse({ ...form, idle_timeout_minutes: Number.NaN }).success).toBe(false);
    expect(policyFormSchema.safeParse({ ...form, allowed_admin_cidrs: " \n " }).success).toBe(false);
  });
});
