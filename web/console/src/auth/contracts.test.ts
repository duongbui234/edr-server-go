import { describe, expect, it } from "vitest";
import { changePasswordSchema, loginSchema } from "./contracts";

describe("biểu mẫu đăng nhập", () => {
  it("từ chối trường trống và tên dài quá giới hạn OpenAPI", () => {
    expect(loginSchema.safeParse({ username: " ", password: "" }).success).toBe(false);
    expect(loginSchema.safeParse({ username: "a".repeat(129), password: "secret" }).success).toBe(false);
    expect(loginSchema.safeParse({ username: "a", password: "x".repeat(257) }).success).toBe(false);
  });

  it("đếm điểm mã Unicode và giữ nguyên giá trị mật khẩu", () => {
    const input = { username: "𠮷".repeat(128), password: "  mật khẩu có khoảng trắng  " };
    expect(loginSchema.parse(input)).toEqual(input);
  });
});

describe("biểu mẫu đổi mật khẩu", () => {
  it("báo lỗi ở trường xác nhận khi hai giá trị không khớp", () => {
    const result = changePasswordSchema.safeParse({
      current_password: "old",
      new_password: "new",
      confirm_password: "different",
    });
    expect(result.error?.issues[0].path).toEqual(["confirm_password"]);
  });

  it("chấp nhận 64 ký tự và để máy chủ thực thi chính sách", () => {
    const password = "ả".repeat(64);
    expect(changePasswordSchema.safeParse({
      current_password: "old",
      new_password: password,
      confirm_password: password,
    }).success).toBe(true);
  });
});
